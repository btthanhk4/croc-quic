package livestream

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/quic-go/quic-go"
	"github.com/schollz/pake/v3"
	"golang.org/x/time/rate"

	"github.com/schollz/croc/v11/src/codephrase"
	log "github.com/schollz/croc/v11/src/logger"
	"github.com/schollz/croc/v11/src/pakekey"
	"github.com/schollz/croc/v11/src/quictransport"
)

// ViewerConfig configures a viewer.
type ViewerConfig struct {
	Relay RelayConfig
	Code  string
	// PreferredLayer: 0 lets the relay choose, TrackHigh or TrackLow fix it.
	PreferredLayer uint8
	// NoDatagrams declines audio, for a viewer that cannot play it.
	NoDatagrams bool
	Events      ViewerEvents
}

// Viewer is one viewer's session.
type Viewer struct {
	cfg      ViewerConfig
	conn     *connection
	invite   codephrase.LiveComponents
	session  SessionID
	id       uint32
	public   ed25519.PublicKey
	private  ed25519.PrivateKey
	streamer ed25519.PublicKey
	wrap     []byte
	origin   time.Time
	chats    *rate.Limiter
	done     chan struct{}

	// order is held from the moment frames leave the jitter buffer until
	// Events.Video has them: frames arrive on streams read by goroutines of
	// their own, and would overtake one another in between. Locked before mu.
	order    sync.Mutex
	mu       sync.Mutex
	keys     *epochKeys
	previous *epochKeys // for frames of the last epoch still in flight
	ticket   []byte     // the streamer's chat ticket for this epoch
	early    []*packet  // frames of an epoch whose keys have not arrived
	msgSeq   uint64
	hostSeq  seqGuard // messages the streamer signed
	relaySeq seqGuard // messages of the relay
	jitter   *jitterBuffer
	audioWin replayWindow
	rtt      time.Duration
	hostRTT  time.Duration
	layer    uint8
	chatSeq  uint64
	seen     map[uint32]uint64
	lastPLI  time.Time
	fps      []time.Time // release times within the last second
	rejected uint64
	err      *CloseError

	// stall stops reading video streams (tests only: a viewer whose
	// application cannot keep up).
	stall atomic.Bool
	// discard counts media from its clear headers without authenticating
	// or decrypting it. Only load-test builds can set it (benchhook.go),
	// so that one host can play hundreds of viewers.
	discard atomic.Bool
}

// Join enters the room of an invite code. It returns once the viewer holds the
// session keys and the media flow has started; the session then runs until
// Close, the end of the broadcast or an error.
func Join(ctx context.Context, cfg ViewerConfig) (*Viewer, error) {
	invite, err := codephrase.ParseLive(cfg.Code)
	if err != nil {
		return nil, err
	}
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	v := &Viewer{
		cfg: cfg, invite: invite, public: public, private: private,
		chats: rate.NewLimiter(ChatPerSecond, ChatPerSecond), done: make(chan struct{}),
		jitter: newJitterBuffer(), seen: make(map[uint32]uint64),
	}
	p, err := pakekey.Init([]byte(invite.PAKEPassphrase), 0, pakekey.DefaultCurve, pakekey.PurposeLive, invite.RoomID)
	if err != nil {
		return nil, err
	}
	early := v.sign(OpJoinEarly, &JoinEarly{
		ViewerPub: public, PakeA: p.Bytes(), SupportsDatagram: !cfg.NoDatagrams, PreferredLayer: cfg.PreferredLayer,
	}, invite.RoomID, 0)
	if v.conn, err = dialRoom(ctx, cfg.Relay, RoomPrefixView+invite.RoomID, early, JoinDialTimeout); err != nil {
		return nil, err
	}
	if err := v.join(p); err != nil {
		return nil, v.conn.close(err)
	}
	go v.run()
	return v, nil
}

// join runs joined → join_welcome after the join_early that went out with the
// relay admission: the relay starts the media as it forwards join_welcome.
// When the relay or the streamer is older, it runs joined → join_req →
// join_welcome → ready_media.
func (v *Viewer) join(p *pake.Pake) error {
	m, err := v.conn.expect(OpJoined, JoinTimeout)
	if err != nil {
		return awaitRelay(err, OpJoined)
	}
	var joined Joined
	if err := m.Into(&joined, SessionID{}); err != nil {
		return err
	}
	if v.session, err = ParseSessionID(joined.SessionID); err != nil || joined.RoomID != joined.SessionID {
		return refuse(quictransport.CodeProtocolError, "invalid joined message")
	}
	v.id = joined.ViewerID
	_ = v.relaySeq.accept(joined.MsgSeq)

	early := v.conn.early && joined.Early
	if !early {
		v.mu.Lock()
		v.sendLocked(OpJoinReq, &JoinReq{ViewerID: v.id, ViewerPub: v.public, PakeA: p.Bytes()}, joined.Epoch)
		v.mu.Unlock()
	}

	welcome, err := v.awaitWelcome()
	if err != nil {
		return err
	}
	if err := p.Update(welcome.PakeB); err != nil {
		return refuse(quictransport.CodeAuthFailed, "invalid PAKE answer")
	}
	shared, err := p.SessionKey()
	if err != nil {
		return refuse(quictransport.CodeAuthFailed, "invalid PAKE answer")
	}
	v.wrap = WrapKey(shared)
	secrets, err := UnwrapSecrets(v.wrap, welcome.Nonce, welcome.EncSecrets, v.session, v.id, welcome.Epoch, v.public)
	if err != nil {
		return refuse(quictransport.CodeAuthFailed, "wrong invite code: %v", err)
	}
	if v.keys, err = newEpochKeys(v.session, welcome.Epoch, secrets.MediaKey, secrets.ChatRoomKey); err != nil {
		return err
	}
	v.ticket = secrets.ChatTicket
	v.origin = time.UnixMilli(secrets.StreamOriginMs)
	if early {
		return nil
	}
	v.mu.Lock()
	v.sendLocked(OpReadyMedia, &ReadyMedia{ViewerID: v.id, SupportsDatagram: !v.cfg.NoDatagrams, PreferredLayer: v.cfg.PreferredLayer}, 0)
	v.mu.Unlock()
	return nil
}

// awaitWelcome waits for the streamer's answer and checks, in this order, the
// key pin of the invite code and the signature. Only then is the PAKE run.
func (v *Viewer) awaitWelcome() (JoinWelcome, error) {
	timer := time.AfterFunc(JoinTimeout, func() {
		v.conn.cancel(refuse(quictransport.CodeTimeout, "the streamer did not answer within %s", JoinTimeout))
	})
	defer timer.Stop()
	for {
		payload, err := v.conn.read()
		if err != nil {
			return JoinWelcome{}, err
		}
		if isChatFrame(payload) {
			continue
		}
		m, err := DecodeControl(payload)
		if err != nil {
			return JoinWelcome{}, err
		}
		switch m.Op {
		case OpJoinWelcome:
			var w JoinWelcome
			if err := m.Into(&w, v.session); err != nil {
				return JoinWelcome{}, err
			}
			if w.Target != v.id {
				return JoinWelcome{}, refuse(quictransport.CodeProtocolError, "join_welcome for another viewer")
			}
			if len(w.StreamerPub) != PublicKeySize || subtle.ConstantTimeCompare([]byte(Pin(w.StreamerPub)), []byte(v.invite.StreamerPin)) != 1 {
				return JoinWelcome{}, refuse(quictransport.CodeAuthFailed, "the streamer's key does not match the invite code")
			}
			if err := m.Verify(w.StreamerPub); err != nil {
				return JoinWelcome{}, refuse(quictransport.CodeAuthFailed, "join_welcome signature is invalid")
			}
			v.streamer = w.StreamerPub
			_ = v.hostSeq.accept(w.MsgSeq)
			return w, nil
		case OpError:
			var e ErrorBody
			if err := m.Into(&e, v.session); err != nil {
				return JoinWelcome{}, err
			}
			return JoinWelcome{}, refuse(quictransport.Code(e.Code), "%s", e.Reason)
		}
	}
}

// sendLocked signs and queues a message. epoch 0 means the current one.
// Callers hold v.mu.
func (v *Viewer) sendLocked(op string, body controlBody, epoch uint32) {
	if epoch == 0 && v.keys != nil {
		epoch = v.keys.epoch
	}
	v.conn.send(v.sign(op, body, v.session.String(), epoch))
}

// sign encodes a message with the next msg_seq. Once the session runs, callers
// hold v.mu.
func (v *Viewer) sign(op string, body controlBody, room string, epoch uint32) []byte {
	v.msgSeq++
	*body.base() = Base{RoomID: room, Epoch: epoch, MsgSeq: v.msgSeq}
	var key ed25519.PrivateKey
	if op != OpPing {
		key = v.private
	}
	frame, err := EncodeControl(op, body, key)
	if err != nil {
		log.Errorf("live: %v", err)
	}
	return frame
}

// ID returns the viewer ID the relay assigned.
func (v *Viewer) ID() uint32 { return v.id }

// StreamOrigin is the wall-clock time of capture timestamp 0 at the streamer.
func (v *Viewer) StreamOrigin() time.Time { return v.origin }

// Done is closed when the session has ended; Err says why.
func (v *Viewer) Done() <-chan struct{} { return v.done }

// Err returns why the session ended, or nil while it runs.
func (v *Viewer) Err() *CloseError {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.err
}

// Close leaves the room.
func (v *Viewer) Close() { v.conn.cancel(refuse(quictransport.CodeCompleted, "viewer left")) }

func (v *Viewer) run() {
	go v.receiveVideo()
	go v.receiveAudio()
	go v.tick()
	err := v.control()
	result := v.conn.close(err)
	v.mu.Lock()
	v.err = result
	v.mu.Unlock()
	close(v.done)
	state := "ended"
	if v.cfg.Events.State != nil {
		v.cfg.Events.State(state, result.Reason)
	}
}

// control handles stream 0 until it fails.
func (v *Viewer) control() error {
	for {
		payload, err := v.conn.read()
		if err != nil {
			return err
		}
		if isChatFrame(payload) {
			v.receiveChat(payload)
			continue
		}
		if err := v.message(payload); err != nil {
			return err
		}
	}
}

func (v *Viewer) message(payload []byte) error {
	m, err := DecodeControl(payload)
	if err != nil {
		return err
	}
	signed := len(m.Sig) > 0
	if signed {
		// Every signed message a viewer receives comes from the streamer.
		if err := m.Verify(v.streamer); err != nil {
			v.reject()
			return nil
		}
	}
	accept := func(body controlBody) error {
		if err := m.Into(body, v.session); err != nil {
			return err
		}
		v.mu.Lock()
		defer v.mu.Unlock()
		guard := &v.relaySeq
		if signed {
			guard = &v.hostSeq
		}
		return guard.accept(body.base().MsgSeq)
	}
	switch m.Op {
	case OpPong:
		var pong Ping
		if signed || accept(&pong) != nil {
			return nil
		}
		v.mu.Lock()
		v.rtt = time.Since(time.UnixMilli(pong.TsMs))
		v.hostRTT = time.Duration(pong.HostRTTMs) * time.Millisecond
		v.mu.Unlock()
	case OpRekey:
		var rekey Rekey
		if !signed || accept(&rekey) != nil || rekey.Target != v.id {
			v.reject()
			return nil
		}
		v.rekey(rekey)
	case OpStreamState:
		var state StreamState
		if accept(&state) != nil || !signed && state.State != StatePaused {
			v.reject()
			return nil
		}
		if v.cfg.Events.State != nil && state.State != StateEnd {
			v.cfg.Events.State(state.State, state.Reason)
		}
	case OpError:
		var e ErrorBody
		if accept(&e) == nil {
			return refuse(quictransport.Code(e.Code), "%s", e.Reason)
		}
	}
	return nil
}

func (v *Viewer) reject() {
	v.mu.Lock()
	v.rejected++
	v.mu.Unlock()
}

// rekey installs the keys of a new epoch.
func (v *Viewer) rekey(r Rekey) {
	secrets, err := UnwrapSecrets(v.wrap, r.Nonce, r.EncNewKeys, v.session, v.id, r.Epoch, v.public)
	if err != nil {
		v.reject()
		return
	}
	keys, err := newEpochKeys(v.session, r.Epoch, secrets.MediaKey, secrets.ChatRoomKey)
	if err != nil {
		return
	}
	v.mu.Lock()
	if r.Epoch <= v.keys.epoch {
		v.mu.Unlock()
		return
	}
	v.previous, v.keys, v.ticket = v.keys, keys, secrets.ChatTicket
	early := v.early
	v.early = nil
	v.mu.Unlock()
	for _, p := range early {
		v.video(p)
	}
}

func (v *Viewer) receiveVideo() {
	for {
		for v.stall.Load() && v.conn.ctx.Err() == nil {
			time.Sleep(10 * time.Millisecond)
		}
		stream, err := v.conn.conn.AcceptUniStream(v.conn.ctx)
		if err != nil {
			return
		}
		go func(stream *quic.ReceiveStream) {
			p, err := readPacket(stream)
			if err != nil {
				return
			}
			v.video(p)
		}(stream)
	}
}

// video authenticates a frame and passes it through the jitter buffer.
func (v *Viewer) video(p *packet) {
	v.mu.Lock()
	keys := v.keys
	switch {
	case p.Epoch == keys.epoch:
	case v.previous != nil && p.Epoch == v.previous.epoch:
		keys = v.previous
	case p.Epoch > keys.epoch:
		if len(v.early) < maxPending {
			v.early = append(v.early, p)
		}
		v.mu.Unlock()
		return
	default:
		v.mu.Unlock()
		return
	}
	v.mu.Unlock()
	var h Header
	var plain []byte
	var err error
	if v.discard.Load() {
		h = p.Header
	} else {
		h, plain, err = OpenVideo(p.wire, keys.tracks[p.Track], v.streamer)
	}
	now := time.Now()
	v.order.Lock()
	defer v.order.Unlock()
	v.mu.Lock()
	if err != nil {
		v.rejected++
		v.mu.Unlock()
		return
	}
	ready := v.jitter.add(VideoFrame{Track: h.Track, Key: h.Key(), Group: h.Group, Seq: h.Seq, TsMs: h.TsMs, Payload: plain}, now)
	v.deliverLocked(ready, now)
	v.mu.Unlock()
	v.emit(ready)
}

func (v *Viewer) deliverLocked(ready []VideoFrame, now time.Time) {
	for _, f := range ready {
		v.layer = f.Track
		v.fps = append(v.fps, now)
	}
}

func (v *Viewer) emit(ready []VideoFrame) {
	if v.cfg.Events.Video == nil {
		return
	}
	for _, f := range ready {
		v.cfg.Events.Video(f)
	}
}

func (v *Viewer) receiveAudio() {
	for {
		datagram, err := v.conn.conn.ReceiveDatagram(v.conn.ctx)
		if err != nil {
			return
		}
		v.mu.Lock()
		keys := v.keys
		h, err := ParseAudioHeader(datagram)
		if err == nil && v.previous != nil && h.Epoch == v.previous.epoch {
			keys = v.previous
		}
		v.mu.Unlock()
		if err != nil || h.Epoch != keys.epoch || v.discard.Load() {
			continue
		}
		h, opus, err := OpenAudio(datagram, keys.tracks[TrackAudio], v.streamer)
		v.mu.Lock()
		fresh := err == nil && v.audioWin.accept(h.Epoch, h.Seq)
		if err != nil {
			v.rejected++
		}
		v.mu.Unlock()
		if fresh && v.cfg.Events.Audio != nil {
			v.cfg.Events.Audio(AudioFrame{Seq: h.Seq, TsMs: h.TsMs, Payload: opus})
		}
	}
}

// tick pings, expires gaps of the jitter buffer and reports statistics.
func (v *Viewer) tick() {
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	var lastPing, lastStats time.Time
	for {
		select {
		case <-v.conn.ctx.Done():
			return
		case now := <-ticker.C:
			v.order.Lock()
			v.mu.Lock()
			if now.Sub(lastPing) >= PingPeriod {
				lastPing = now
				v.sendLocked(OpPing, &Ping{TsMs: now.UnixMilli()}, 0)
			}
			ready, needKey := v.jitter.expire(now, v.windowLocked())
			v.deliverLocked(ready, now)
			if needKey && now.Sub(v.lastPLI) >= PLIWindow {
				v.lastPLI = now
				v.sendLocked(OpPLI, &PLI{ViewerID: v.id, Track: v.jitter.track}, 0)
			}
			var stats *ViewerStatsEvent
			if now.Sub(lastStats) >= StatsPeriod {
				lastStats = now
				s := v.statsLocked(now)
				stats = &s
			}
			v.mu.Unlock()
			v.emit(ready)
			v.order.Unlock()
			if stats != nil && v.cfg.Events.Stats != nil {
				v.cfg.Events.Stats(*stats)
			}
		}
	}
}

// windowLocked sizes the jitter window for the worse of the two legs: a frame
// lost between the streamer and the relay is repaired on that leg.
func (v *Viewer) windowLocked() time.Duration {
	rtt := max(v.rtt, v.hostRTT, v.conn.conn.ConnectionStats().SmoothedRTT)
	return JitterWindow(rtt)
}

func (v *Viewer) statsLocked(now time.Time) ViewerStatsEvent {
	cut := 0
	for cut < len(v.fps) && now.Sub(v.fps[cut]) > time.Second {
		cut++
	}
	v.fps = v.fps[cut:]
	return ViewerStatsEvent{
		RTT: max(v.rtt, v.conn.conn.ConnectionStats().SmoothedRTT), JitterWindow: v.windowLocked(),
		ActiveLayer: v.layer, FPS: float64(len(v.fps)), Received: v.jitter.released,
		Skipped: v.jitter.skipped, Rejected: v.rejected,
	}
}

// Stats returns the current statistics.
func (v *Viewer) Stats() ViewerStatsEvent {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.statsLocked(time.Now())
}

// ConnectionStats returns the QUIC statistics of the viewer's connection.
func (v *Viewer) ConnectionStats() quic.ConnectionStats { return v.conn.conn.ConnectionStats() }

// SetLayer changes the preferred layer (0: automatic).
func (v *Viewer) SetLayer(layer uint8) error {
	if layer > TrackLow {
		return fmt.Errorf("invalid layer %d", layer)
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	v.sendLocked(OpReadyMedia, &ReadyMedia{ViewerID: v.id, SupportsDatagram: !v.cfg.NoDatagrams, PreferredLayer: layer}, 0)
	return nil
}

// Chat sends a chat message or a reaction.
func (v *Viewer) Chat(message ChatMessage) error {
	if err := message.Validate(); err != nil {
		return err
	}
	if !v.chats.Allow() {
		return errChatRate
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	v.chatSeq++
	frame, err := sealChat(message, v.session, v.keys, v.private, v.public, v.ticket, v.id, v.chatSeq)
	if err != nil {
		return err
	}
	v.conn.send(frame)
	return nil
}

func (v *Viewer) receiveChat(payload []byte) {
	v.mu.Lock()
	event, err := openChat(payload, v.session, v.streamer, v.keys, v.seen)
	if err != nil && !errors.Is(err, ErrReplay) {
		v.rejected++
	}
	v.mu.Unlock()
	if err == nil && v.cfg.Events.Chat != nil {
		v.cfg.Events.Chat(event)
	}
}

// replayWindow accepts each (epoch, seq) of the audio track once, within the
// last 64 sequence numbers.
type replayWindow struct {
	epoch uint32
	top   uint64
	bits  uint64 // bit i: top-i was seen
}

func (w *replayWindow) accept(epoch uint32, seq uint64) bool {
	if epoch != w.epoch {
		if epoch < w.epoch {
			return false
		}
		*w = replayWindow{epoch: epoch}
	}
	switch {
	case seq > w.top:
		shift := seq - w.top
		if shift >= 64 {
			w.bits = 0
		} else {
			w.bits <<= shift
		}
		w.bits |= 1
		w.top = seq
		return true
	case w.top-seq >= 64:
		return false
	default:
		bit := uint64(1) << (w.top - seq)
		if w.bits&bit != 0 {
			return false
		}
		w.bits |= bit
		return true
	}
}
