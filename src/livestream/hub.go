package livestream

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"

	log "github.com/schollz/croc/v11/src/logger"
	"github.com/schollz/croc/v11/src/quictransport"
)

// HubOptions configure the live side of a relay.
type HubOptions struct {
	MaxViewersPerRoom int // 0: DefaultMaxViewersPerRoom
	MaxJoinRate       int // joins per second and room; 0: DefaultMaxJoinRate
	MaxRooms          int // 0: DefaultMaxRooms
}

// Hub holds the live rooms of a relay. It implements tcp.LiveServer.
type Hub struct {
	opts  HubOptions
	grace time.Duration // GraceWindow; tests shorten it
	// tap, if set, sees every packet the relay forwards and may change it.
	// Only the security tests use it, to play a malicious relay.
	tap func(kind string, payload []byte) []byte

	mu    sync.Mutex
	rooms map[string]*room
}

// NewHub creates the live side of a relay.
func NewHub(opts HubOptions) *Hub {
	if opts.MaxViewersPerRoom <= 0 {
		opts.MaxViewersPerRoom = DefaultMaxViewersPerRoom
	}
	if opts.MaxJoinRate <= 0 {
		opts.MaxJoinRate = DefaultMaxJoinRate
	}
	if opts.MaxRooms <= 0 {
		opts.MaxRooms = DefaultMaxRooms
	}
	return &Hub{opts: opts, grace: GraceWindow, rooms: make(map[string]*room)}
}

// ServesLive reports whether a relay room name selects the SFU.
func (h *Hub) ServesLive(name string) bool { return strings.HasPrefix(name, RoomPrefix) }

// closeReason ends a client's connection with a code and a text.
type closeReason struct {
	code   quictransport.Code
	reason string
}

func (c *closeReason) Error() string { return fmt.Sprintf("%s (code %d)", c.reason, c.code) }

func refuse(code quictransport.Code, format string, args ...any) error {
	return &closeReason{code: code, reason: fmt.Sprintf(format, args...)}
}

// Reasons shared by several paths.
var (
	errNoRoom    = refuse(quictransport.CodePeerLeft, "no such live room")
	errHostGone  = refuse(quictransport.CodePeerLeft, "the streamer is gone")
	errEnded     = refuse(quictransport.CodeCompleted, "the live stream ended")
	errKicked    = refuse(quictransport.CodeUserCancel, "kicked by the streamer")
	errTooSlow   = refuse(quictransport.CodeTimeout, "client does not read its control stream")
	errRateLimit = refuse(quictransport.CodeTimeout, "too many viewers are joining, try again")
	errReplaced  = refuse(quictransport.CodePeerLeft, "the streamer connected again")
)

// ServeLive runs one client of a live room until it leaves.
func (h *Hub) ServeLive(ctx context.Context, name string, stream *quictransport.StreamConn) {
	if conn := stream.QUICConn(); conn != nil {
		conn.SetCongestionFlows(quictransport.LiveCongestionFlows)
	}
	c := newClient(ctx, stream)
	defer c.cancel(nil)
	kind, roomID, _ := strings.Cut(strings.TrimPrefix(name, RoomPrefix), ":")
	var err error
	switch {
	case !validRoomID(roomID):
		err = refuse(quictransport.CodeProtocolError, "invalid live room name")
	case kind == "host":
		err = h.serveHost(c, roomID, false)
	case kind == "resume":
		err = h.serveHost(c, roomID, true)
	case kind == "view":
		err = h.serveViewer(c, roomID)
	default:
		err = refuse(quictransport.CodeProtocolError, "unknown live role %q", kind)
	}
	// The reason given to cancel wins over the read error it caused.
	if cause := context.Cause(c.ctx); cause != nil {
		var reason *closeReason
		if errors.As(cause, &reason) {
			err = cause
		}
	}
	// Say why in an error message first: CONNECTION_CLOSE may overtake the
	// "ok" of the relay handshake, and the client would only see a reset.
	var reason *closeReason
	if errors.As(err, &reason) && reason.code != quictransport.CodeCompleted && c.ctx.Err() == nil {
		if frame, encodeErr := EncodeControl(OpError, &ErrorBody{Base: Base{MsgSeq: 1}, Code: int(reason.code), Reason: reason.reason}, nil); encodeErr == nil {
			c.send(frame)
		}
		c.finish(err)
		<-c.written
	}
	c.close(err)
}

func validRoomID(id string) bool {
	raw, err := hex.DecodeString(id)
	return err == nil && len(raw) == 16 && strings.ToLower(id) == id
}

func (h *Hub) lookup(roomID string) *room {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.rooms[roomID]
}

// register adds r under its RoomID.
func (h *Hub) register(r *room) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.rooms[r.id] != nil {
		return refuse(quictransport.CodeProtocolError, "live room is already in use")
	}
	if len(h.rooms) >= h.opts.MaxRooms {
		return refuse(quictransport.CodeInternal, "the relay has too many live rooms")
	}
	h.rooms[r.id] = r
	return nil
}

// rename moves a room to a new RoomID. The old invite code then leads nowhere.
func (h *Hub) rename(r *room, newID string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.rooms[newID] != nil {
		return refuse(quictransport.CodeProtocolError, "live room is already in use")
	}
	delete(h.rooms, r.id)
	r.id = newID // guarded by h.mu
	h.rooms[newID] = r
	return nil
}

func (h *Hub) remove(r *room) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.rooms[r.id] == r {
		delete(h.rooms, r.id)
	}
}

// Rooms returns the number of open live rooms.
func (h *Hub) Rooms() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.rooms)
}

// room is one broadcast.
type room struct {
	hub     *Hub
	id      string // RoomID, guarded by hub.mu
	session SessionID
	hostPub ed25519.PublicKey
	secret  [sha256.Size]byte // hash of the reconnect secret
	joins   *rate.Limiter
	done    chan struct{} // closed when the room ends

	mu      sync.Mutex
	epoch   uint32
	host    *client // nil while the streamer is away
	hostSeq seqGuard
	outSeq  uint64 // msg_seq of the relay's own messages
	paused  bool
	expiry  *time.Timer // ends the room when the grace window is over
	ended   bool
	viewers map[uint32]*subscriber
	nextID  uint32
	revoked map[string]struct{} // viewer public keys that were kicked
	cache   [3]gopCache         // per track
	lastPLI time.Time
	lastOut uint64 // bytes sent to all viewers at the previous report
	gone    uint64 // bytes sent to viewers that have left
}

// message encodes a message of the relay itself. Callers hold r.mu.
func (r *room) message(op string, body controlBody) []byte {
	r.outSeq++
	*body.base() = Base{RoomID: r.session.String(), Epoch: r.epoch, MsgSeq: r.outSeq}
	frame, err := EncodeControl(op, body, nil)
	if err != nil { // only for a body that is too large
		log.Errorf("live: %v", err)
	}
	return frame
}

// serveHost serves the streamer's connection.
func (h *Hub) serveHost(c *client, roomID string, resume bool) error {
	var r *room
	var err error
	if resume {
		r, err = h.resumeRoom(c, roomID)
	} else {
		r, err = h.createRoom(c, roomID)
	}
	if err != nil {
		return err
	}
	log.Debugf("live room %.8s: streamer connected (resume %t)", r.session, resume)
	defer r.hostLost(c)

	go r.receiveVideo(c)
	go r.receiveAudio(c)
	go r.reportStats(c)
	go r.watchHost(c)
	for {
		payload, err := c.read()
		if err != nil {
			return err
		}
		if isChatFrame(payload) {
			r.chatFrom(payload, 0, r.hostPub)
			continue
		}
		if err := r.hostMessage(c, payload); err != nil {
			return err
		}
		if r.over() {
			return errEnded
		}
	}
}

func (h *Hub) createRoom(c *client, roomID string) (*room, error) {
	if h.lookup(roomID) != nil {
		return nil, refuse(quictransport.CodeProtocolError, "live room is already in use")
	}
	m, err := c.expect(OpCreateRoom, JoinTimeout)
	if err != nil {
		return nil, err
	}
	var body CreateRoom
	if err := m.Into(&body, SessionID{}); err != nil {
		return nil, err
	}
	session, err := ParseSessionID(body.RoomID)
	if err != nil {
		return nil, refuse(quictransport.CodeProtocolError, "%v", err)
	}
	secret, err := hex.DecodeString(body.ReconnectSecretHash)
	if err != nil || len(secret) != sha256.Size || body.Epoch == 0 {
		return nil, refuse(quictransport.CodeProtocolError, "invalid create_room")
	}
	if err := m.Verify(body.StreamerPub); err != nil {
		return nil, refuse(quictransport.CodeAuthFailed, "create_room signature is invalid")
	}
	r := &room{
		hub: h, id: roomID, session: session, hostPub: body.StreamerPub, epoch: body.Epoch,
		joins: rate.NewLimiter(rate.Limit(h.opts.MaxJoinRate), h.opts.MaxJoinRate),
		done:  make(chan struct{}), viewers: make(map[uint32]*subscriber), revoked: make(map[string]struct{}),
	}
	copy(r.secret[:], secret)
	r.hostSeq.last = body.MsgSeq
	r.host = c
	if err := h.register(r); err != nil {
		return nil, err
	}
	r.confirmHost(c)
	return r, nil
}

// resumeRoom lets the streamer of an existing room return. The relay may not
// have noticed yet that the old connection is dead, so a room that still looks
// live is challenged as well, and a valid answer replaces the old connection.
func (h *Hub) resumeRoom(c *client, roomID string) (*room, error) {
	r := h.lookup(roomID)
	if r == nil {
		return nil, errNoRoom
	}
	nonce := make([]byte, 32)
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	r.mu.Lock()
	c.send(r.message(OpChallenge, &Challenge{Nonce: nonce}))
	r.mu.Unlock()
	m, err := c.expect(OpResumeRoom, JoinTimeout)
	if err != nil {
		return nil, err
	}
	var body ResumeRoom
	if err := m.Into(&body, r.session); err != nil {
		return nil, err
	}
	if err := m.Verify(r.hostPub); err != nil {
		return nil, refuse(quictransport.CodeAuthFailed, "resume_room signature is invalid")
	}
	secret, err := hex.DecodeString(body.ReconnectSecret)
	digest := sha256.Sum256(secret)
	if err != nil || subtle.ConstantTimeCompare(digest[:], r.secret[:]) != 1 || subtle.ConstantTimeCompare(body.Nonce, nonce) != 1 {
		return nil, refuse(quictransport.CodeAuthFailed, "resume_room does not answer the challenge")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ended {
		return nil, errNoRoom
	}
	if err := r.hostSeq.accept(body.MsgSeq); err != nil {
		return nil, err
	}
	if body.Epoch <= r.epoch {
		return nil, refuse(quictransport.CodeProtocolError, "resume_room must start a new epoch")
	}
	if r.host != nil {
		r.host.cancel(errReplaced)
	}
	r.host = c
	r.paused = false
	if r.expiry != nil {
		r.expiry.Stop()
		r.expiry = nil
	}
	r.setEpoch(body.Epoch)
	r.confirmLocked(c)
	return r, nil
}

func (r *room) confirmHost(c *client) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.confirmLocked(c)
}

func (r *room) confirmLocked(c *client) {
	c.send(r.message(OpJoined, &Joined{SessionID: r.session.String()}))
}

// setEpoch drops the cached ciphertext of the previous epoch: a new viewer
// cannot decrypt it. Callers hold r.mu.
func (r *room) setEpoch(epoch uint32) {
	if epoch <= r.epoch {
		return
	}
	r.epoch = epoch
	for track := range r.cache {
		r.cache[track].clear()
	}
}

func (r *room) over() bool {
	select {
	case <-r.done:
		return true
	default:
		return false
	}
}

// hostMessage handles one signed message of the streamer.
func (r *room) hostMessage(c *client, payload []byte) error {
	m, err := DecodeControl(payload)
	if err != nil {
		return err
	}
	if m.Op == OpPing {
		return r.answerPing(c, m)
	}
	if err := m.Verify(r.hostPub); err != nil {
		return refuse(quictransport.CodeAuthFailed, "%s: invalid signature", m.Op)
	}
	// Every body the streamer sends fits one of these fields.
	var body struct {
		Base
		Target    uint32 `json:"target_viewer_id"`
		NewRoomID string `json:"new_room_id"`
		State     string `json:"state"`
	}
	if err := m.Into(&body, r.session); err != nil {
		return err
	}
	if m.Op == OpRotateInvite {
		return r.rotate(c, body.Base, body.NewRoomID)
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.hostSeq.accept(body.MsgSeq); err != nil {
		return err
	}
	switch m.Op {
	case OpJoinWelcome, OpError, OpRekey:
		if m.Op == OpRekey {
			r.setEpoch(body.Epoch)
		}
		if v := r.viewers[body.Target]; v != nil {
			v.send(payload)
		}
	case OpKickViewer:
		v := r.viewers[body.Target]
		r.setEpoch(body.Epoch)
		if v != nil {
			r.revoked[string(v.pub)] = struct{}{}
			v.cancel(errKicked)
		}
	case OpStreamState:
		for _, v := range r.viewers {
			v.send(payload)
		}
		if body.State == StateEnd {
			r.endLocked(errEnded)
		}
	default:
		return refuse(quictransport.CodeProtocolError, "unexpected message %q from the streamer", m.Op)
	}
	return nil
}

func (r *room) rotate(c *client, base Base, newID string) error {
	if !validRoomID(newID) {
		return refuse(quictransport.CodeProtocolError, "invalid new_room_id")
	}
	r.mu.Lock()
	err := r.hostSeq.accept(base.MsgSeq)
	r.mu.Unlock()
	if err != nil {
		return err
	}
	if err := r.hub.rename(r, newID); err != nil {
		// Not fatal: the streamer draws another code.
		r.mu.Lock()
		c.send(r.message(OpError, &ErrorBody{Code: int(quictransport.CodeProtocolError), Reason: "rotate_invite: room in use"}))
		r.mu.Unlock()
		return nil
	}
	r.confirmHost(c)
	return nil
}

func (r *room) answerPing(c *client, m Control) error {
	var ping Ping
	if err := m.Into(&ping, r.session); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	pong := &Ping{TsMs: ping.TsMs}
	if r.host != nil && r.host != c {
		pong.HostRTTMs = int(r.host.conn.ConnectionStats().SmoothedRTT.Milliseconds())
	}
	c.send(r.message(OpPong, pong))
	return nil
}

// hostLost pauses the room when the streamer's connection c ends without
// end_live.
func (r *room) hostLost(c *client) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ended || r.host != c {
		return
	}
	r.host = nil
	r.pauseLocked()
}

// pauseLocked tells the viewers that the stream stopped and starts the grace
// window. Callers hold r.mu.
func (r *room) pauseLocked() {
	if r.paused || r.ended {
		return
	}
	r.paused = true
	log.Debugf("live room %.8s: paused for %s", r.session, r.hub.grace)
	state := r.message(OpStreamState, &StreamState{State: StatePaused, Reason: "streamer disconnected"})
	for _, v := range r.viewers {
		v.send(state)
	}
	r.expiry = time.AfterFunc(r.hub.grace, func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.paused {
			r.endLocked(errHostGone)
		}
	})
}

// endLocked closes the room and every connection in it. Callers hold r.mu.
func (r *room) endLocked(reason error) {
	if r.ended {
		return
	}
	r.ended = true
	if r.expiry != nil {
		r.expiry.Stop()
	}
	close(r.done)
	for _, v := range r.viewers {
		v.finish(reason)
	}
	if r.host != nil {
		r.host.finish(reason)
	}
	// hub.mu is never held while r.mu is wanted, so this order is safe.
	r.hub.remove(r)
	log.Debugf("live room %.8s: ended: %v", r.session, reason)
}

// watchHost notices a silent streamer before QUIC's idle timeout does. If
// packets arrive again on the same connection, the room continues.
func (r *room) watchHost(c *client) {
	ticker := time.NewTicker(StatsPeriod)
	defer ticker.Stop()
	last, since := uint64(0), time.Now()
	for {
		select {
		case <-c.ctx.Done():
			return
		case <-ticker.C:
		}
		received := c.conn.ConnectionStats().PacketsReceived
		r.mu.Lock()
		switch {
		case received != last:
			last, since = received, time.Now()
			if r.paused && r.host == c && !r.ended {
				r.paused = false
				r.expiry.Stop()
				r.expiry = nil
			}
		case time.Since(since) > HostSilence && r.host == c:
			r.pauseLocked()
		}
		r.mu.Unlock()
	}
}

// receiveVideo accepts one frame per unidirectional stream.
func (r *room) receiveVideo(c *client) {
	for {
		stream, err := c.conn.AcceptUniStream(c.ctx)
		if err != nil {
			c.cancel(err)
			return
		}
		go func() {
			p, err := readPacket(stream)
			if err != nil {
				log.Tracef("live room %.8s: video frame lost: %v", r.session, err)
				return
			}
			r.video(p)
		}()
	}
}

// video stores a frame in the GOP cache and offers it to every viewer. Both
// happen under the room lock, and so does the copy of the cache for a new
// viewer: each frame reaches a viewer either through the cache or live, never
// twice and never not at all.
func (r *room) video(p *packet) {
	if r.hub.tap != nil {
		wire := r.hub.tap("video", append([]byte(nil), p.wire...))
		h, err := ParseVideoHeader(wire)
		if err != nil {
			return
		}
		p = &packet{Header: h, wire: wire}
	}
	now := time.Now()
	r.mu.Lock()
	defer r.mu.Unlock()
	if p.Epoch < r.epoch || r.ended {
		return
	}
	// The stream of a frame may overtake the rekey message on stream 0.
	r.setEpoch(p.Epoch)
	other := TrackHigh + TrackLow - p.Track
	r.cache[p.Track].add(p, GOPCacheBytes-r.cache[other].bytes, now)
	for _, v := range r.viewers {
		v.offer(p, now)
	}
}

func (r *room) receiveAudio(c *client) {
	for {
		datagram, err := c.conn.ReceiveDatagram(c.ctx)
		if err != nil {
			return
		}
		if r.hub.tap != nil {
			datagram = r.hub.tap("audio", append([]byte(nil), datagram...))
		}
		h, err := ParseAudioHeader(datagram)
		if err != nil {
			continue
		}
		r.mu.Lock()
		if h.Epoch >= r.epoch && !r.ended {
			for _, v := range r.viewers {
				v.offerAudio(datagram)
			}
		}
		r.mu.Unlock()
	}
}

// chatFrom checks a chat frame of sender and forwards it to everyone else.
func (r *room) chatFrom(payload []byte, sender uint32, pub ed25519.PublicKey) {
	chat, err := ParseChat(payload)
	if err != nil || chat.Header.Sender != sender || !chat.Pub.Equal(pub) ||
		VerifyChat(payload, chat, r.hostPub, r.session) != nil {
		log.Debugf("live room %.8s: dropped a chat frame of viewer %d", r.session, sender)
		return
	}
	if r.hub.tap != nil {
		payload = r.hub.tap("chat", append([]byte(nil), payload...))
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.host != nil {
		r.host.send(payload)
	}
	for _, v := range r.viewers {
		if v.streaming {
			v.send(payload)
		}
	}
}

// pli forwards the first keyframe request of each PLIWindow.
func (r *room) pli(payload []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.host == nil || time.Since(r.lastPLI) < PLIWindow {
		return
	}
	r.lastPLI = time.Now()
	r.host.send(payload)
}

// reportStats sends viewer_stats to the streamer.
func (r *room) reportStats(c *client) {
	ticker := time.NewTicker(StatsPeriod)
	defer ticker.Stop()
	last := time.Now()
	for {
		select {
		case <-c.ctx.Done():
			return
		case <-ticker.C:
		}
		r.mu.Lock()
		now := time.Now()
		out := r.gone
		stats := &ViewerStats{LayerCounts: make(map[string]int), ViewerLayers: make(map[string]uint8)}
		for id, v := range r.viewers {
			out += v.conn.ConnectionStats().BytesSent
			if !v.streaming {
				continue
			}
			stats.ViewerCount++
			stats.LayerCounts[strconv.Itoa(int(v.layer))]++
			if len(r.viewers) <= 200 { // keep the message small
				stats.ViewerLayers[strconv.Itoa(int(id))] = v.layer
			}
			if v.slow {
				stats.SlowViewers++
			}
		}
		if elapsed := now.Sub(last).Seconds(); elapsed > 0 && out >= r.lastOut {
			stats.ServerOutKbps = int(float64(out-r.lastOut) * 8 / 1000 / elapsed)
		}
		r.lastOut, last = out, now
		if r.host == c {
			c.send(r.message(OpViewerStats, stats))
		}
		r.mu.Unlock()
	}
}

// snapshot copies the cached GOP of a track. Callers hold r.mu.
func (r *room) snapshot(track uint8) []*packet {
	cache := &r.cache[track]
	if !cache.valid {
		return nil
	}
	return append([]*packet(nil), cache.frames...)
}

// live reports whether track carried a frame lately. Callers hold r.mu.
func (r *room) live(track uint8, now time.Time) bool {
	return !r.cache[track].last.IsZero() && now.Sub(r.cache[track].last) < 2*time.Second
}

// viewerIDs lists the viewers of a room, for tests.
func (h *Hub) viewerIDs(roomID string) []uint32 {
	r := h.lookup(roomID)
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	ids := make([]uint32, 0, len(r.viewers))
	for id := range r.viewers {
		ids = append(ids, id)
	}
	return ids
}
