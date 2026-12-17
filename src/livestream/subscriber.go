package livestream

import (
	"context"
	"crypto/ed25519"
	"errors"
	"time"

	"golang.org/x/time/rate"

	log "github.com/schollz/croc/v11/src/logger"
	"github.com/schollz/croc/v11/src/quictransport"
)

const (
	// audioQueue holds 200 ms of audio per viewer; the oldest packet goes
	// first when it is full.
	audioQueue = 10
	// adaptPeriod is the interval of the simulcast decision.
	adaptPeriod = 500 * time.Millisecond
	// probeAfter replaces DowngradeAfter during the probation that follows
	// an upgrade: a failed attempt should cost one second, not three.
	probeAfter = time.Second
	// settledAfter resets the upgrade back-off.
	settledAfter = time.Minute
)

// subscriber is a viewer as the relay sees it.
type subscriber struct {
	*client
	room  *room
	id    uint32
	queue *sendQueue
	audio chan []byte
	chats *rate.Limiter
	seq   seqGuard
	// early: joined has told the viewer that its join_early is forwarded.
	early   bool
	joining *time.Timer // ends a viewer that does not finish joining

	// Guarded by room.mu.
	pub       ed25519.PublicKey // from join_req or join_early
	start     *ReadyMedia       // from join_early, until the streamer answers
	streaming bool
	datagrams bool
	slow      bool
	preferred uint8 // 0: automatic
	layer     uint8 // track being sent
	want      uint8 // track to switch to at its next keyframe
	simulcast simulcast
}

// serveViewer serves one viewer's connection.
func (h *Hub) serveViewer(c *client, roomID string) error {
	r := h.lookup(roomID)
	if r == nil {
		return errNoRoom
	}
	if !r.joins.Allow() {
		return errRateLimit
	}
	v, err := r.admit(c, h.opts.MaxViewersPerRoom)
	if err != nil {
		return err
	}
	reason := "disconnected"
	defer func() { r.drop(v, reason) }()

	v.joining = time.AfterFunc(JoinTimeout, func() {
		v.cancel(refuse(quictransport.CodeTimeout, "the viewer did not finish joining within %s", JoinTimeout))
	})
	defer v.joining.Stop()
	for {
		payload, err := v.read()
		if err != nil {
			reason = v.leaveReason(err)
			return err
		}
		if isChatFrame(payload) {
			if v.receives() && v.chats.Allow() {
				r.chatFrom(payload, v.id, v.pub)
			}
			continue
		}
		if err := v.message(payload, roomID); err != nil {
			return err
		}
	}
}

func (v *subscriber) leaveReason(err error) string {
	if cause := context.Cause(v.ctx); cause != nil {
		err = cause
	}
	switch code, _ := closeCode(err); {
	case errors.Is(err, errKicked):
		return "kicked"
	case code == quictransport.CodeTimeout || sessionError(err).Code == quictransport.CodeTimeout:
		return "timeout"
	default:
		return "disconnected"
	}
}

// admit gives the viewer its ID.
func (r *room) admit(c *client, limit int) (*subscriber, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	switch {
	case r.ended:
		return nil, errNoRoom
	case len(r.viewers) >= limit:
		return nil, refuse(quictransport.CodeInternal, "the live room is full (%d viewers)", limit)
	}
	r.nextID++
	v := &subscriber{
		client: c, room: r, id: r.nextID, queue: newSendQueue(), audio: make(chan []byte, audioQueue),
		chats: rate.NewLimiter(ChatPerSecond, ChatPerSecond), early: r.joinFor,
	}
	r.viewers[v.id] = v
	v.send(r.message(OpJoined, &Joined{ViewerID: v.id, SessionID: r.session.String(), Early: v.early}))
	return v, nil
}

// receives tells whether the viewer has joined and receives the media.
func (v *subscriber) receives() bool {
	v.room.mu.Lock()
	defer v.room.mu.Unlock()
	return v.pub != nil && v.streaming
}

func (r *room) drop(v *subscriber, reason string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.viewers, v.id)
	r.gone += v.conn.ConnectionStats().BytesSent
	if v.pub != nil && r.host != nil {
		r.host.send(r.message(OpViewerLeft, &ViewerLeft{ViewerID: v.id, Reason: reason}))
	}
}

// message handles one control message of the viewer, which entered the room
// as roomID.
func (v *subscriber) message(payload []byte, roomID string) error {
	m, err := DecodeControl(payload)
	if err != nil {
		return err
	}
	r := v.room
	switch m.Op {
	case OpPing:
		return r.answerPing(v.client, m)

	case OpJoinReq:
		var body JoinReq
		if err := m.Into(&body, r.session); err != nil {
			return err
		}
		if v.pub != nil || body.ViewerID != v.id {
			return refuse(quictransport.CodeProtocolError, "unexpected join_req")
		}
		if err := m.Verify(body.ViewerPub); err != nil {
			return err
		}
		if err := v.seq.accept(body.MsgSeq); err != nil {
			return err
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		if err := v.announceLocked(body.ViewerPub); err != nil {
			return err
		}
		r.host.send(payload)
		return nil

	case OpJoinEarly:
		if !v.early {
			return nil // an older streamer; joined makes the viewer send join_req
		}
		var body JoinEarly
		if err := m.Into(&body, SessionID{}); err != nil {
			return err
		}
		if v.pub != nil || body.RoomID != roomID || body.PreferredLayer > TrackLow {
			return refuse(quictransport.CodeProtocolError, "unexpected join_early")
		}
		if err := m.Verify(body.ViewerPub); err != nil {
			return err
		}
		if err := v.seq.accept(body.MsgSeq); err != nil {
			return err
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		if err := v.announceLocked(body.ViewerPub); err != nil {
			return err
		}
		v.start = &ReadyMedia{SupportsDatagram: body.SupportsDatagram, PreferredLayer: body.PreferredLayer}
		r.host.send(r.message(OpJoinFor, &JoinFor{ViewerID: v.id, Request: payload}))
		return nil

	case OpReadyMedia:
		var body ReadyMedia
		if err := v.signed(m, &body); err != nil {
			return err
		}
		if body.ViewerID != v.id || body.PreferredLayer > TrackLow {
			return refuse(quictransport.CodeProtocolError, "invalid ready_media")
		}
		v.joining.Stop()
		r.mu.Lock()
		defer r.mu.Unlock()
		v.readyLocked(body)
		return nil

	case OpPLI:
		var body PLI
		if err := v.signed(m, &body); err != nil {
			return err
		}
		if body.ViewerID != v.id {
			return refuse(quictransport.CodeProtocolError, "invalid pli_req")
		}
		r.pli(payload)
		return nil

	default:
		return refuse(quictransport.CodeProtocolError, "unexpected message %q from a viewer", m.Op)
	}
}

// announceLocked takes the key of a viewer that asks the streamer for the
// session keys. Callers hold room.mu.
func (v *subscriber) announceLocked(pub ed25519.PublicKey) error {
	if _, kicked := v.room.revoked[string(pub)]; kicked {
		return refuse(quictransport.CodeAuthFailed, "this viewer was removed by the streamer")
	}
	if v.room.host == nil {
		return refuse(quictransport.CodeTimeout, "the streamer is reconnecting, try again")
	}
	v.pub = pub
	return nil
}

func (v *subscriber) signed(m Control, body controlBody) error {
	if v.pub == nil {
		return refuse(quictransport.CodeProtocolError, "%s before join_req", m.Op)
	}
	if err := m.Verify(v.pub); err != nil {
		return err
	}
	if err := m.Into(body, v.room.session); err != nil {
		return err
	}
	return v.seq.accept(body.base().MsgSeq)
}

// readyLocked starts the media flow, or changes the preferred layer of a
// viewer that already receives it. Callers hold room.mu.
func (v *subscriber) readyLocked(body ReadyMedia) {
	r := v.room
	now := time.Now()
	v.preferred = body.PreferredLayer
	target := v.preferred
	if target == 0 {
		target = TrackHigh
	}
	if !r.live(target, now) && r.live(TrackHigh+TrackLow-target, now) {
		target = TrackHigh + TrackLow - target
	}
	if v.streaming {
		v.want = target
		v.simulcast = newSimulcast(now)
		return
	}
	v.streaming, v.datagrams = true, body.SupportsDatagram
	v.layer, v.want = target, target
	v.simulcast = newSimulcast(now)
	// No frame can arrive between this copy and the first live frame: both
	// need r.mu.
	v.queue.pushCached(r.snapshot(target), now)
	if r.cache[target].full {
		// The cache lacks the end of this group, so the live frames that
		// follow cannot be decoded either.
		v.queue.breakGroup(target, r.cache[target].group)
	}
	go sendVideo(v.ctx, v.conn, v.queue)
	go v.sendAudio()
	go v.adapt()
	log.Debugf("live room %.8s: viewer %d receives track %d", r.session, v.id, target)
}

// offer queues a live frame if the viewer is on its layer, and switches layers
// at a keyframe. Callers hold room.mu.
func (v *subscriber) offer(p *packet, now time.Time) {
	if !v.streaming {
		return
	}
	if p.Track != v.layer {
		if p.Track != v.want || !p.Key() {
			return
		}
		if p.Track == TrackLow {
			// The old layer's backlog is why the viewer changes: skip it.
			v.queue.clear()
		}
		v.layer = p.Track
		v.simulcast.switched(p.Track, now)
	}
	v.queue.push(p, now)
}

// offerAudio queues one datagram. Callers hold room.mu.
func (v *subscriber) offerAudio(datagram []byte) {
	if !v.streaming || !v.datagrams {
		return
	}
	for {
		select {
		case v.audio <- datagram:
			return
		default:
		}
		select { // drop the oldest
		case <-v.audio:
		default:
		}
	}
}

// sendAudio has its own goroutine because quic-go blocks SendDatagram while
// its queue is full.
func (v *subscriber) sendAudio() {
	for {
		select {
		case <-v.ctx.Done():
			return
		case datagram := <-v.audio:
			_ = v.conn.SendDatagram(datagram)
		}
	}
}

// adapt runs the layer decision until the viewer leaves.
func (v *subscriber) adapt() {
	ticker := time.NewTicker(adaptPeriod)
	defer ticker.Stop()
	for {
		select {
		case <-v.ctx.Done():
			return
		case <-ticker.C:
		}
		r := v.room
		r.mu.Lock()
		now := time.Now()
		offered, dropped, delay := v.queue.sample(now, &v.simulcast.counters)
		decision := v.simulcast.decide(v.layer, offered, dropped, delay, now)
		v.slow = v.simulcast.bad
		other := TrackHigh + TrackLow - v.layer
		switch {
		case !r.live(v.layer, now) && r.live(other, now):
			v.want = other // the streamer turned this layer off
		case v.preferred != 0:
			if r.live(v.preferred, now) {
				v.want = v.preferred
			}
		case decision != 0 && r.live(decision, now):
			v.want = decision
		}
		r.mu.Unlock()
	}
}

// simulcast decides between the two layers from what happens in the viewer's
// send queue. The round-trip time is not an input: a distant viewer is not a
// slow one.
type simulcast struct {
	counters queueCounters
	window   [2]struct{ offered, dropped uint64 } // the last second
	next     int
	bad      bool
	badSince time.Time
	goodFrom time.Time
	upgraded time.Time     // when the viewer last returned to the high layer
	wait     time.Duration // without trouble before the next return
}

func newSimulcast(now time.Time) simulcast {
	return simulcast{goodFrom: now, wait: UpgradeAfter}
}

// decide returns the layer to move to, or 0.
func (s *simulcast) decide(layer uint8, offered, dropped uint64, delay time.Duration, now time.Time) uint8 {
	s.window[s.next].offered, s.window[s.next].dropped = offered, dropped
	s.next = (s.next + 1) % len(s.window)
	var sent, lost uint64
	for _, w := range s.window {
		sent += w.offered
		lost += w.dropped
	}
	bad := delay > DowngradeDelay || lost > 0 && float64(lost) > DowngradeLoss*float64(sent)
	if bad && !s.bad {
		s.badSince = now
	}
	if bad || lost > 0 {
		s.goodFrom = now
	}
	s.bad = bad

	switch layer {
	case TrackHigh:
		probation := !s.upgraded.IsZero() && now.Sub(s.upgraded) < UpgradeProbation
		after := DowngradeAfter
		if probation {
			after = probeAfter
		}
		if bad && now.Sub(s.badSince) >= after {
			if probation {
				s.wait = min(2*s.wait, UpgradeAfterMax)
			}
			s.upgraded = time.Time{}
			return TrackLow
		}
		if now.Sub(s.goodFrom) >= settledAfter {
			s.wait = UpgradeAfter
		}
	case TrackLow:
		if now.Sub(s.goodFrom) >= s.wait {
			return TrackHigh
		}
	}
	return 0
}

// switched notes a completed layer change.
func (s *simulcast) switched(layer uint8, now time.Time) {
	s.bad, s.badSince, s.goodFrom = false, time.Time{}, now
	s.window = [2]struct{ offered, dropped uint64 }{}
	if layer == TrackHigh {
		s.upgraded = now
	}
}
