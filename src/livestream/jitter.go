package livestream

import "time"

// jitterBuffer puts the video frames of the layer being received back in
// order. Each frame travels on a stream of its own, so frames overtake one
// another, and a frame lost to the network or dropped by the relay leaves a
// gap. The buffer releases frames as soon as they are in sequence. A gap that
// is still open after the jitter window gives up the rest of the group and
// waits for the next keyframe, because the P-frames after a missing one cannot
// be decoded.
type jitterBuffer struct {
	track   uint8 // 0 before the first keyframe
	next    uint64
	needKey bool
	pending map[uint64]VideoFrame
	gapAt   time.Time // when the current gap opened

	released uint64
	// skipped counts the sequence numbers of the track that were passed over
	// without a frame being released.
	skipped uint64
}

// maxPending bounds the frames held while a gap is open: two seconds of 720p30.
const maxPending = 64

func newJitterBuffer() *jitterBuffer {
	return &jitterBuffer{needKey: true, pending: make(map[uint64]VideoFrame)}
}

// advance moves the next expected frame to seq, forgetting what is before it.
func (b *jitterBuffer) advance(seq uint64) {
	for s := range b.pending {
		if s < seq {
			delete(b.pending, s)
		}
	}
	if seq > b.next {
		b.skipped += seq - b.next
	}
	b.next, b.needKey = seq, false
}

// add stores a frame and returns the frames now ready, in decoding order.
func (b *jitterBuffer) add(f VideoFrame, now time.Time) []VideoFrame {
	switch {
	case b.track != f.Track:
		// The first keyframe, or the relay changed the layer, which it
		// does at a keyframe of the new layer.
		if !f.Key {
			if b.track == 0 && len(b.pending) < maxPending {
				// It overtook the first keyframe and may follow it.
				b.pending[f.Seq] = f
			}
			return nil
		}
		for seq, p := range b.pending {
			if b.track != 0 || p.Track != f.Track || seq < f.Seq {
				delete(b.pending, seq)
				if b.track != 0 {
					b.skipped++
				}
			}
		}
		b.track, b.next, b.needKey, b.gapAt = f.Track, f.Seq, false, time.Time{}
	case f.Seq < b.next:
		return nil // late or repeated
	case b.needKey && f.Key:
		b.advance(f.Seq)
	}
	b.pending[f.Seq] = f
	for len(b.pending) > maxPending { // keep the newest
		oldest := ^uint64(0)
		for seq := range b.pending {
			oldest = min(oldest, seq)
		}
		delete(b.pending, oldest)
		if oldest >= b.next {
			b.needKey = true
		}
	}
	return b.release(now)
}

// release returns the frames that follow without a gap.
func (b *jitterBuffer) release(now time.Time) []VideoFrame {
	var ready []VideoFrame
	for !b.needKey {
		f, ok := b.pending[b.next]
		if !ok {
			break
		}
		delete(b.pending, b.next)
		b.next++
		ready = append(ready, f)
	}
	b.released += uint64(len(ready))
	switch {
	case len(b.pending) == 0 || b.needKey && b.keyAfter() == 0:
		b.gapAt = time.Time{}
	case b.gapAt.IsZero() || len(ready) > 0:
		b.gapAt = now
	}
	return ready
}

// keyAfter returns the oldest waiting keyframe at or after next, or 0.
func (b *jitterBuffer) keyAfter() uint64 {
	key := uint64(0)
	for seq, f := range b.pending {
		if f.Key && seq >= b.next && (key == 0 || seq < key) {
			key = seq
		}
	}
	return key
}

// expire gives up a gap that has been open for window. It returns the frames
// that become ready, and whether the streamer should send a keyframe.
func (b *jitterBuffer) expire(now time.Time, window time.Duration) ([]VideoFrame, bool) {
	if b.gapAt.IsZero() || now.Sub(b.gapAt) < window {
		return nil, false
	}
	b.gapAt = time.Time{}
	if key := b.keyAfter(); key != 0 {
		b.advance(key)
		return b.release(now), false
	}
	// No keyframe is waiting: what is buffered cannot be decoded.
	clear(b.pending)
	b.needKey = true
	return nil, true
}
