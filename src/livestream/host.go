package livestream

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/time/rate"

	"github.com/schollz/croc/v11/src/codephrase"
	log "github.com/schollz/croc/v11/src/logger"
	"github.com/schollz/croc/v11/src/pakekey"
	"github.com/schollz/croc/v11/src/quictransport"
)

// HostConfig configures a broadcast.
type HostConfig struct {
	Relay  RelayConfig
	Events HostEvents
}

// Host is the streamer: it owns the session keys, admits viewers and
// publishes encoded media.
type Host struct {
	cfg     HostConfig
	session SessionID
	public  ed25519.PublicKey
	private ed25519.PrivateKey
	secret  []byte // proves at resume_room that this process made the room
	origin  time.Time
	uploads *sendQueue
	chats   *rate.Limiter
	done    chan struct{}

	mu      sync.Mutex
	conn    *connection // nil while reconnecting
	started bool
	ended   bool
	err     *CloseError
	code    string
	invite  codephrase.LiveComponents
	pending *pendingInvite // sent in rotate_invite, not confirmed yet
	keys    *epochKeys
	msgSeq  uint64
	seq     [3]uint64 // per track
	group   uint32
	keyTs   uint32    // capture time of the keyframes of group
	tracks  [3]uint32 // group of the latest keyframe, per track
	keyed   [3]bool
	chatSeq uint64
	viewers map[uint32]*hostViewer
	revoked map[string]struct{}
	stats   HostStats
	rtt     time.Duration
	bitrate int // index in UploadBitrates
	calm    time.Time
	seen    map[uint32]uint64 // highest chat counter per sender
}

// hostViewer is a viewer that asked for the session keys.
type hostViewer struct {
	pub   ed25519.PublicKey
	wrap  []byte // K_wrap, kept for rekey
	layer uint8
}

type pendingInvite struct {
	code   string
	invite codephrase.LiveComponents
}

// NewHost creates the identity, the session and the first invite code of a
// broadcast. Start connects it.
func NewHost(cfg HostConfig) (*Host, error) {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	h := &Host{
		cfg: cfg, session: newSessionID(), public: public, private: private, secret: newKey(),
		origin: time.Now(), uploads: newSendQueue(), chats: rate.NewLimiter(ChatPerSecond, ChatPerSecond),
		done: make(chan struct{}), viewers: make(map[uint32]*hostViewer), revoked: make(map[string]struct{}),
		seen: make(map[uint32]uint64),
	}
	if h.code, h.invite, err = h.newInvite(); err != nil {
		return nil, err
	}
	h.keys, err = newEpochKeys(h.session, 1, newKey(), newKey())
	return h, err
}

func (h *Host) newInvite() (string, codephrase.LiveComponents, error) {
	code, err := codephrase.GenerateLive(Pin(h.public))
	if err != nil {
		return "", codephrase.LiveComponents{}, err
	}
	invite, err := codephrase.ParseLive(code)
	return code, invite, err
}

// Code returns the current invite code.
func (h *Host) Code() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.code
}

// Session returns the session ID in hex.
func (h *Host) Session() string { return h.session.String() }

// Origin is the wall-clock time of capture timestamp 0. Set it once, before
// the first frame, to the moment the capturing side starts its clock.
func (h *Host) SetOrigin(origin time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.origin = origin
}

// Done is closed when the broadcast has ended; Err then says why.
func (h *Host) Done() <-chan struct{} { return h.done }

// Err returns the reason the broadcast ended.
func (h *Host) Err() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.err == nil {
		return nil
	}
	return h.err
}

// Start creates the room at the relay and keeps the broadcast connected until
// ctx ends, End is called or the grace window passes.
func (h *Host) Start(ctx context.Context) error {
	h.mu.Lock()
	if h.started {
		h.mu.Unlock()
		return errors.New("the broadcast was started already")
	}
	h.started = true
	room := h.invite.RoomID
	h.mu.Unlock()

	digest := sha256.Sum256(h.secret)
	h.mu.Lock()
	create := h.signLocked(OpCreateRoom, &CreateRoom{StreamerPub: h.public, ReconnectSecretHash: hex.EncodeToString(digest[:]), JoinFor: true})
	h.mu.Unlock()
	c, err := dialRoom(ctx, h.cfg.Relay, RoomPrefixHost+room, create, JoinDialTimeout)
	if err != nil {
		return err
	}
	h.mu.Lock()
	h.conn = c
	if !c.early {
		c.send(create)
	}
	h.mu.Unlock()
	if _, err := c.expect(OpJoined, JoinTimeout); err != nil {
		return awaitRelay(c.close(err), OpJoined)
	}
	h.state("live", "")
	go h.run(ctx, c)
	return nil
}

func (h *Host) state(state, reason string) {
	if h.cfg.Events.State != nil {
		h.cfg.Events.State(state, reason)
	}
}

// sendLocked signs a message with the next msg_seq and queues it. Callers hold
// h.mu. While reconnecting, the message is dropped.
func (h *Host) sendLocked(op string, body controlBody) {
	if frame := h.signLocked(op, body); h.conn != nil {
		h.conn.send(frame)
	}
}

// signLocked encodes a message with the next msg_seq. Callers hold h.mu.
func (h *Host) signLocked(op string, body controlBody) []byte {
	h.msgSeq++
	*body.base() = Base{RoomID: h.session.String(), Epoch: h.keys.epoch, MsgSeq: h.msgSeq}
	var key ed25519.PrivateKey
	if op != OpPing {
		key = h.private
	}
	frame, err := EncodeControl(op, body, key)
	if err != nil {
		log.Errorf("live: %v", err)
	}
	return frame
}

// run serves one connection after the other.
func (h *Host) run(ctx context.Context, c *connection) {
	for {
		reason := h.serve(c)
		h.mu.Lock()
		h.conn = nil
		over := h.ended || ctx.Err() != nil || (reason.Remote && reason.Code != quictransport.CodePeerLeft && reason.Code != quictransport.CodeTimeout)
		h.mu.Unlock()
		if !over {
			h.state("reconnecting", reason.Reason)
			var err error
			if c, err = h.reconnect(ctx); err == nil {
				h.state("live", "")
				continue
			}
			reason = sessionError(err)
		}
		h.mu.Lock()
		h.ended = true
		h.err = reason
		h.mu.Unlock()
		close(h.done)
		h.state("ended", reason.Reason)
		return
	}
}

// reconnect tries to resume the room until the relay's grace window must be
// over.
func (h *Host) reconnect(ctx context.Context) (*connection, error) {
	deadline := time.Now().Add(GraceWindow + HostSilence)
	for attempt := 0; ; attempt++ {
		c, err := h.resume(ctx, min(time.Duration(attempt+1)*ResumeDialStep, ResumeDialMax))
		if err == nil {
			return c, nil
		}
		log.Debugf("live: resume attempt %d: %v", attempt+1, err)
		var done *CloseError
		final := errors.As(err, &done) && done.Remote // the relay said no
		if final || time.Now().After(deadline) {
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(min(time.Duration(attempt+1)*250*time.Millisecond, 2*time.Second)):
		}
	}
}

func (h *Host) resume(ctx context.Context, dial time.Duration) (*connection, error) {
	h.mu.Lock()
	room := h.invite.RoomID
	h.mu.Unlock()
	c, err := dialRoom(ctx, h.cfg.Relay, RoomPrefixResume+room, nil, dial)
	if err != nil {
		return nil, err
	}
	fail := func(err error) (*connection, error) { return nil, c.close(err) }
	m, err := c.expect(OpChallenge, JoinTimeout)
	if err != nil {
		return fail(err)
	}
	var challenge Challenge
	if err := m.Into(&challenge, h.session); err != nil {
		return fail(err)
	}
	// A new epoch, so that nothing of the interrupted one can be confused
	// with what follows.
	h.mu.Lock()
	defer h.mu.Unlock()
	h.conn = c
	if err := h.newEpochLocked(); err != nil {
		h.conn = nil
		return fail(err)
	}
	h.sendLocked(OpResumeRoom, &ResumeRoom{ReconnectSecret: hex.EncodeToString(h.secret), Nonce: challenge.Nonce, JoinFor: true})
	h.mu.Unlock()
	_, err = c.expect(OpJoined, JoinTimeout)
	h.mu.Lock()
	if err != nil {
		h.conn = nil
		return fail(err)
	}
	h.rekeyLocked()
	h.forceKeyframe()
	return c, nil
}

// newEpochLocked draws new keys. Sequence numbers go on counting.
func (h *Host) newEpochLocked() error {
	keys, err := newEpochKeys(h.session, h.keys.epoch+1, newKey(), newKey())
	if err != nil {
		return err
	}
	h.keys = keys
	h.uploads.clear() // sealed with the old keys
	return nil
}

// rekeyLocked sends the keys of the current epoch to every viewer.
func (h *Host) rekeyLocked() {
	for id, v := range h.viewers {
		nonce, sealed, err := WrapSecrets(v.wrap, h.secretsLocked(id, v.pub, false), h.session, id, h.keys.epoch, v.pub)
		if err != nil {
			log.Errorf("live: rekey viewer %d: %v", id, err)
			continue
		}
		h.sendLocked(OpRekey, &Rekey{Target: id, Nonce: nonce, EncNewKeys: sealed})
	}
}

func (h *Host) secretsLocked(id uint32, pub ed25519.PublicKey, welcome bool) Secrets {
	s := Secrets{
		MediaKey: h.keys.media, ChatRoomKey: h.keys.chatRoom,
		ChatTicket: SignTicket(h.private, h.session, h.keys.epoch, id, pub),
	}
	if welcome {
		s.StreamOriginMs = h.origin.UnixMilli()
		for track := TrackHigh; track <= TrackLow; track++ {
			if h.keyed[track] {
				s.Layers = append(s.Layers, track)
			}
		}
	}
	return s
}

func (h *Host) forceKeyframe() {
	if h.cfg.Events.ForceKeyframe != nil {
		h.cfg.Events.ForceKeyframe()
	}
}

// serve runs one connection until it fails.
func (h *Host) serve(c *connection) *CloseError {
	var heard atomic.Int64 // when the relay last sent something (Unix ns)
	heard.Store(time.Now().UnixNano())
	go sendVideo(c.ctx, c.conn, h.uploads)
	go h.tick(c, &heard)
	var relay seqGuard // the relay counts its own messages per room
	for {
		payload, err := c.read()
		if err == nil {
			heard.Store(time.Now().UnixNano())
			if isChatFrame(payload) {
				h.receiveChat(payload)
				continue
			}
			err = h.message(payload, &relay)
		}
		if err != nil {
			return c.close(err)
		}
	}
}

// tick pings the relay, adapts the upload bitrate, and gives the connection
// up when the relay has been silent for HostStallTimeout.
func (h *Host) tick(c *connection, heard *atomic.Int64) {
	ticker := time.NewTicker(adaptPeriod)
	defer ticker.Stop()
	var lastPing time.Time
	for {
		select {
		case <-c.ctx.Done():
			return
		case now := <-ticker.C:
			if silent := now.Sub(time.Unix(0, heard.Load())); silent > HostStallTimeout {
				c.cancel(refuse(quictransport.CodeTimeout, "no answer from the relay for %s", silent.Round(100*time.Millisecond)))
				return
			}
			h.mu.Lock()
			if now.Sub(lastPing) >= PingPeriod {
				lastPing = now
				h.sendLocked(OpPing, &Ping{TsMs: now.UnixMilli()})
			}
			bitrate := h.adaptLocked(now)
			h.mu.Unlock()
			if bitrate > 0 && h.cfg.Events.Bitrate != nil {
				h.cfg.Events.Bitrate(bitrate)
			}
		}
	}
}

// adaptLocked lowers the 720p bitrate while frames wait too long for the
// uplink and raises it again after a calm period. It returns a new bitrate or
// 0.
func (h *Host) adaptLocked(now time.Time) int {
	if h.uploads.backlog(now) > UploadBacklog {
		settling := now.Sub(h.calm) < time.Second // the last step needs time to show
		h.calm = now
		if h.bitrate+1 < len(UploadBitrates) && !settling {
			h.bitrate++
			return UploadBitrates[h.bitrate]
		}
		return 0
	}
	if h.bitrate > 0 && now.Sub(h.calm) >= UploadRecoverAfter {
		h.bitrate--
		h.calm = now
		return UploadBitrates[h.bitrate]
	}
	return 0
}

// message handles one control message that the relay sent or forwarded.
func (h *Host) message(payload []byte, relay *seqGuard) error {
	m, err := DecodeControl(payload)
	if err != nil {
		return err
	}
	fromRelay := func(body controlBody) error {
		if err := m.Into(body, h.session); err != nil {
			return err
		}
		return relay.accept(body.base().MsgSeq)
	}
	switch m.Op {
	case OpJoinReq:
		// Nothing a viewer sends may end the broadcast.
		var req JoinReq
		err := m.Into(&req, h.session)
		if err == nil {
			err = h.admit(m, req.ViewerID, req.ViewerPub, req.PakeA)
		}
		if err != nil {
			log.Debugf("live: join_req refused: %v", err)
		}
	case OpJoinFor:
		var forwarded JoinFor
		if err := fromRelay(&forwarded); err != nil {
			return err
		}
		if err := h.admitEarly(forwarded); err != nil {
			log.Debugf("live: join_early refused: %v", err)
		}
	case OpPLI:
		h.receivePLI(m)
	case OpPong:
		var pong Ping
		if err := fromRelay(&pong); err != nil {
			return err
		}
		h.mu.Lock()
		h.rtt = time.Since(time.UnixMilli(pong.TsMs))
		h.mu.Unlock()
	case OpViewerStats:
		var stats ViewerStats
		if err := fromRelay(&stats); err != nil {
			return err
		}
		h.receiveStats(stats)
	case OpViewerLeft:
		var left ViewerLeft
		if err := fromRelay(&left); err != nil {
			return err
		}
		h.mu.Lock()
		delete(h.viewers, left.ViewerID)
		delete(h.seen, left.ViewerID)
		h.mu.Unlock()
	case OpJoined: // rotate_invite was accepted
		if err := fromRelay(&Joined{}); err != nil {
			return err
		}
		h.inviteConfirmed()
	case OpError:
		var body ErrorBody
		if err := fromRelay(&body); err != nil {
			return err
		}
		log.Debugf("live: relay: %s (code %d)", body.Reason, body.Code)
		h.mu.Lock()
		retry := h.pending != nil
		h.mu.Unlock()
		if retry { // the new room was taken: draw another code
			return h.RotateInvite()
		}
	default:
		log.Debugf("live: ignored message %q", m.Op)
	}
	return nil
}

// admitEarly answers the join_early inside a join_for. The relay has checked
// that its RoomID is the room the viewer entered; the PAKE, whose context is
// the RoomID, fails for any other.
func (h *Host) admitEarly(forwarded JoinFor) error {
	m, err := DecodeControl(forwarded.Request)
	if err != nil {
		return err
	}
	if m.Op != OpJoinEarly {
		return fmt.Errorf("%w: join_for carries %q", ErrMalformed, m.Op)
	}
	var req JoinEarly
	if err := m.Into(&req, SessionID{}); err != nil {
		return err
	}
	return h.admit(m, forwarded.ViewerID, req.ViewerPub, req.PakeA)
}

// admit answers a join request m with the wrapped session secrets. A viewer
// with a wrong password gets them too, but under a key it cannot compute; it
// learns nothing except that this one guess was wrong.
func (h *Host) admit(m Control, id uint32, pub ed25519.PublicKey, pakeA []byte) error {
	if err := m.Verify(pub); err != nil {
		return err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, kicked := h.revoked[string(pub)]; kicked {
		h.sendLocked(OpError, &ErrorBody{Code: int(quictransport.CodeAuthFailed), Reason: "removed by the streamer", Target: id})
		return errors.New("viewer was kicked")
	}
	if _, known := h.viewers[id]; known {
		return fmt.Errorf("viewer %d already joined", id)
	}
	p, err := pakekey.Init([]byte(h.invite.PAKEPassphrase), 1, pakekey.DefaultCurve, pakekey.PurposeLive, h.invite.RoomID)
	if err != nil {
		return err
	}
	if err := p.Update(pakeA); err != nil {
		return fmt.Errorf("%w: pake_a: %v", ErrMalformed, err)
	}
	shared, err := p.SessionKey()
	if err != nil {
		return err
	}
	v := &hostViewer{pub: pub, wrap: WrapKey(shared)}
	nonce, sealed, err := WrapSecrets(v.wrap, h.secretsLocked(id, v.pub, true), h.session, id, h.keys.epoch, v.pub)
	if err != nil {
		return err
	}
	h.viewers[id] = v
	h.sendLocked(OpJoinWelcome, &JoinWelcome{Target: id, StreamerPub: h.public, PakeB: p.Bytes(), Nonce: nonce, EncSecrets: sealed})
	return nil
}

func (h *Host) receivePLI(m Control) {
	var pli PLI
	if err := m.Into(&pli, h.session); err != nil {
		return
	}
	h.mu.Lock()
	v := h.viewers[pli.ViewerID]
	h.mu.Unlock()
	if v == nil || m.Verify(v.pub) != nil {
		return
	}
	h.forceKeyframe()
}

func (h *Host) receiveStats(stats ViewerStats) {
	h.mu.Lock()
	for id, v := range h.viewers {
		v.layer = stats.ViewerLayers[strconv.FormatUint(uint64(id), 10)]
	}
	s := HostStats{
		ViewerCount: stats.ViewerCount, SlowViewers: stats.SlowViewers, ServerOutKbps: stats.ServerOutKbps,
		RTT: h.rtt, Viewers: h.viewersLocked(),
	}
	h.stats = s
	h.mu.Unlock()
	if h.cfg.Events.Stats != nil {
		h.cfg.Events.Stats(s)
	}
}

func (h *Host) viewersLocked() []ViewerInfo {
	list := make([]ViewerInfo, 0, len(h.viewers))
	for id, v := range h.viewers {
		list = append(list, ViewerInfo{ID: id, PubShort: shortKey(v.pub), Layer: v.layer})
	}
	slices.SortFunc(list, func(a, b ViewerInfo) int { return int(a.ID) - int(b.ID) })
	return list
}

func shortKey(key ed25519.PublicKey) string { return hex.EncodeToString(key[:4]) }

// PublishVideo seals one encoded frame and queues it for the relay. The
// keyframes of both layers made from the same captured picture carry the same
// tsMs and so share a group: the relay can change a viewer's layer there
// without a visible jump. Frames published while reconnecting are dropped.
func (h *Host) PublishVideo(track uint8, key bool, tsMs uint32, frame []byte) error {
	if track != TrackHigh && track != TrackLow {
		return fmt.Errorf("invalid video track %d", track)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.ended {
		return errors.New("the broadcast has ended")
	}
	if key {
		if h.group == 0 || tsMs != h.keyTs {
			h.group++
			h.keyTs = tsMs
		}
		h.tracks[track], h.keyed[track] = h.group, true
	} else if !h.keyed[track] {
		return nil // nothing to predict from yet
	}
	if h.conn == nil {
		return nil
	}
	h.seq[track]++
	hdr := Header{Track: track, Epoch: h.keys.epoch, Group: h.tracks[track], Seq: h.seq[track], TsMs: tsMs}
	if key {
		hdr.Flags = FlagKey
	}
	wire, err := SealVideo(hdr, h.keys.tracks[track], h.private, frame)
	if err != nil {
		return err
	}
	hdr.Type, hdr.PayloadLen = TypeVideo, uint32(len(frame)+TagSize)
	h.uploads.push(&packet{Header: hdr, wire: wire}, time.Now())
	return nil
}

// PublishAudio seals one Opus packet and sends it as a datagram.
func (h *Host) PublishAudio(tsMs uint32, opus []byte) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.ended {
		return errors.New("the broadcast has ended")
	}
	if h.conn == nil {
		return nil
	}
	h.seq[TrackAudio]++
	wire, err := SealAudio(Header{Epoch: h.keys.epoch, Seq: h.seq[TrackAudio], TsMs: tsMs}, h.keys.tracks[TrackAudio], h.private, opus)
	if err != nil {
		return err
	}
	select {
	case h.conn.audioOut() <- wire:
	default: // the uplink is full; late audio is worthless
	}
	return nil
}

// Chat sends a message or reaction as sender 0, with a ticket the streamer
// signs for itself.
func (h *Host) Chat(message ChatMessage) error {
	if err := message.Validate(); err != nil {
		return err
	}
	if !h.chats.Allow() {
		return errChatRate
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.conn == nil {
		return errors.New("not connected")
	}
	h.chatSeq++
	frame, err := sealChat(message, h.session, h.keys, h.private, h.public,
		SignTicket(h.private, h.session, h.keys.epoch, 0, h.public), 0, h.chatSeq)
	if err != nil {
		return err
	}
	h.conn.send(frame)
	return nil
}

func (h *Host) receiveChat(payload []byte) {
	h.mu.Lock()
	event, err := openChat(payload, h.session, h.public, h.keys, h.seen)
	h.mu.Unlock()
	if err != nil {
		log.Debugf("live: chat frame rejected: %v", err)
		return
	}
	if h.cfg.Events.Chat != nil {
		h.cfg.Events.Chat(event)
	}
}

// Kick removes a viewer for the rest of the session: the relay closes its
// connection, the others get new keys and the invite code changes.
func (h *Host) Kick(id uint32) error {
	h.mu.Lock()
	v := h.viewers[id]
	if v == nil {
		h.mu.Unlock()
		return fmt.Errorf("no viewer %d", id)
	}
	h.revoked[string(v.pub)] = struct{}{}
	delete(h.viewers, id)
	if err := h.newEpochLocked(); err != nil {
		h.mu.Unlock()
		return err
	}
	h.sendLocked(OpKickViewer, &KickViewer{Target: id})
	h.rekeyLocked()
	h.mu.Unlock()
	h.forceKeyframe()
	return h.RotateInvite()
}

// RotateInvite replaces the invite code. The old one is dead from this call
// on: the streamer no longer answers its password, and the relay no longer
// finds its room. Events.Invite reports the new code once the relay confirms.
func (h *Host) RotateInvite() error {
	code, invite, err := h.newInvite()
	if err != nil {
		return err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.conn == nil {
		return errors.New("not connected")
	}
	h.pending = &pendingInvite{code: code, invite: invite}
	// The password changes now; the room name only when the relay agrees,
	// because resume needs the name the relay knows.
	h.invite.PAKEPassphrase = invite.PAKEPassphrase
	h.sendLocked(OpRotateInvite, &RotateInvite{NewRoomID: invite.RoomID})
	return nil
}

func (h *Host) inviteConfirmed() {
	h.mu.Lock()
	if h.pending == nil {
		h.mu.Unlock()
		return
	}
	h.code, h.invite, h.pending = h.pending.code, h.pending.invite, nil
	code := h.code
	h.mu.Unlock()
	if h.cfg.Events.Invite != nil {
		h.cfg.Events.Invite(code)
	}
}

// SourceSwitched tells the viewers that the picture now comes from another
// source and asks the encoders for keyframes.
func (h *Host) SourceSwitched() {
	h.mu.Lock()
	h.sendLocked(OpStreamState, &StreamState{State: StateSourceSwitched})
	h.mu.Unlock()
	h.forceKeyframe()
}

// End closes the broadcast for everyone.
func (h *Host) End(reason string) {
	h.mu.Lock()
	if h.ended {
		h.mu.Unlock()
		return
	}
	h.ended = true
	conn := h.conn
	h.sendLocked(OpStreamState, &StreamState{State: StateEnd, Reason: reason})
	h.mu.Unlock()
	if conn != nil {
		// The relay closes the connection once it has told the viewers.
		time.AfterFunc(time.Second, func() { conn.cancel(errEnded) })
	}
}
