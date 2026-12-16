package livestream

import (
	"context"
	"slices"
	"sync"
	"time"
)

// packet is one sealed video frame with its parsed header. It is shared
// between all receivers and never modified.
type packet struct {
	Header
	wire []byte
}

type queued struct {
	*packet
	at time.Time // when it entered this queue
}

// sendQueue holds the video frames waiting for one receiver. Frames of a
// group that lost a frame are useless until the next keyframe, so the queue
// drops the rest of that group at once instead of sending data the decoder
// cannot use. One slow receiver only ever affects its own queue.
type sendQueue struct {
	mu     sync.Mutex
	wake   chan struct{}
	items  []queued
	bytes  int
	credit int // extra frames allowed while a GOP cache drains

	broken   [3]bool   // per track: group brokenAt lost a frame
	brokenAt [3]uint32 // per track

	total   queueCounters // since the queue was created
	blocked time.Time     // when the writer took the frame it is sending
}

type queueCounters struct {
	offered, dropped uint64
	// maxDelay is the longest time a frame sent since the last sample
	// spent in the queue.
	maxDelay time.Duration
}

func newSendQueue() *sendQueue { return &sendQueue{wake: make(chan struct{}, 1)} }

func (q *sendQueue) signal() {
	select {
	case q.wake <- struct{}{}:
	default:
	}
}

// push offers a live frame.
func (q *sendQueue) push(p *packet, now time.Time) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.total.offered++
	if !p.Key() && q.broken[p.Track] && q.brokenAt[p.Track] == p.Group {
		q.total.dropped++
		return
	}
	if len(q.items) == 0 {
		q.credit = 0
	}
	if len(q.items) >= QueueFrames+q.credit || q.bytes+len(p.wire) > QueueBytes && len(q.items) > 0 {
		if !p.Key() {
			q.total.dropped++
			q.breakGroup(p.Track, p.Group)
			return
		}
		// A keyframe replaces everything older on its track.
		q.dropWhere(func(old *packet) bool { return old.Track == p.Track })
	}
	q.append(p, now)
}

// pushCached queues the frames of a GOP cache for a new viewer. They are older
// than the live edge by design, so their age counts from now.
func (q *sendQueue) pushCached(frames []*packet, now time.Time) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, p := range frames {
		q.total.offered++
		q.append(p, now)
	}
	q.credit = len(frames)
}

func (q *sendQueue) append(p *packet, now time.Time) {
	if p.Key() && q.broken[p.Track] && p.Group > q.brokenAt[p.Track] {
		q.broken[p.Track] = false
	}
	q.items = append(q.items, queued{packet: p, at: now})
	q.bytes += len(p.wire)
	q.signal()
}

// breakGroup gives up the rest of group on track. Frames that precede the
// missing one can still be decoded and stay queued.
func (q *sendQueue) breakGroup(track uint8, group uint32) {
	if !q.broken[track] || group > q.brokenAt[track] {
		q.broken[track], q.brokenAt[track] = true, group
	}
}

func (q *sendQueue) dropWhere(drop func(*packet) bool) {
	q.items = slices.DeleteFunc(q.items, func(old queued) bool {
		if !drop(old.packet) {
			return false
		}
		q.total.dropped++
		q.bytes -= len(old.wire)
		return true
	})
}

// failed reports that the writer had to abort p.
func (q *sendQueue) failed(p *packet) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.total.dropped++
	q.breakGroup(p.Track, p.Group)
	q.dropWhere(func(old *packet) bool { return old.Track == p.Track && old.Group == p.Group && !old.Key() })
}

// pop waits for the next frame worth sending.
func (q *sendQueue) pop(ctx context.Context) (*packet, error) {
	for {
		q.mu.Lock()
		if p := q.next(time.Now()); p != nil {
			q.mu.Unlock()
			return p, nil
		}
		q.blocked = time.Time{}
		q.mu.Unlock()
		select {
		case <-q.wake:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// next takes the first frame that is not stale. A P-frame older than
// MaxQueueAge breaks its group; a keyframe is skipped only when a newer one is
// waiting behind it.
func (q *sendQueue) next(now time.Time) *packet {
	for len(q.items) > 0 {
		head := q.items[0]
		q.items[0] = queued{}
		q.items = q.items[1:]
		q.bytes -= len(head.wire)
		age := now.Sub(head.at)
		q.total.maxDelay = max(q.total.maxDelay, age)
		stale := age > MaxQueueAge
		if head.Key() {
			stale = stale && slices.ContainsFunc(q.items, func(later queued) bool {
				return later.Track == head.Track && later.Key()
			})
		}
		if stale {
			q.total.dropped++
			q.breakGroup(head.Track, head.Group)
			q.dropWhere(func(old *packet) bool {
				return old.Track == head.Track && old.Group == head.Group
			})
			continue
		}
		q.blocked = now
		return head.packet
	}
	return nil
}

// sample returns the counters since the previous sample. The delay includes
// the frame at the head of a queue whose writer is blocked.
func (q *sendQueue) sample(now time.Time, last *queueCounters) (offered, dropped uint64, delay time.Duration) {
	q.mu.Lock()
	defer q.mu.Unlock()
	offered, dropped = q.total.offered-last.offered, q.total.dropped-last.dropped
	delay = q.total.maxDelay
	if len(q.items) > 0 {
		delay = max(delay, now.Sub(q.items[0].at))
	}
	q.total.maxDelay = 0
	*last = q.total
	return offered, dropped, delay
}

// backlog is the age of the oldest frame that is waiting or being sent.
func (q *sendQueue) backlog(now time.Time) time.Duration {
	q.mu.Lock()
	defer q.mu.Unlock()
	var age time.Duration
	if len(q.items) > 0 {
		age = now.Sub(q.items[0].at)
	}
	if !q.blocked.IsZero() {
		age = max(age, now.Sub(q.blocked))
	}
	return age
}

// clear empties the queue, for a new epoch or layer.
func (q *sendQueue) clear() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.items, q.bytes, q.credit = nil, 0, 0
}

// gopCache keeps the current group of pictures of one track, so that a new
// viewer gets a picture without waiting for the next keyframe.
type gopCache struct {
	group uint32
	valid bool // a keyframe of group was seen
	full  bool // the group outgrew the cache; later frames are missing
	// frames are in sequence order and start with the keyframe. early holds
	// frames of the next group that overtook its keyframe.
	frames []*packet
	early  []*packet
	bytes  int
	last   time.Time // arrival of the latest frame
}

// add stores p. limit bounds the bytes of this cache.
func (c *gopCache) add(p *packet, limit int, now time.Time) {
	c.last = now
	switch {
	case p.Key() && (!c.valid || p.Group > c.group):
		early := c.early
		*c = gopCache{group: p.Group, valid: true, last: now}
		c.insert(p, limit)
		for _, e := range early {
			if e.Group == p.Group {
				c.insert(e, limit)
			}
		}
	case c.valid && p.Group == c.group:
		c.insert(p, limit)
	case !c.valid || p.Group > c.group:
		if len(c.early) < QueueFrames {
			c.early = append(c.early, p)
		}
	}
}

func (c *gopCache) insert(p *packet, limit int) {
	if c.full || c.bytes+len(p.wire) > limit {
		c.full = true
		return
	}
	at := len(c.frames)
	for at > 0 && c.frames[at-1].Seq > p.Seq {
		at--
	}
	c.frames = slices.Insert(c.frames, at, p)
	c.bytes += len(p.wire)
}

// clear forgets everything (new epoch, or the streamer is gone).
func (c *gopCache) clear() { *c = gopCache{last: c.last} }
