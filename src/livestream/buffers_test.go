package livestream

import (
	"testing"
	"time"

	"github.com/schollz/croc/v11/src/codephrase"
)

func vf(track uint8, seq uint64, key bool) VideoFrame {
	return VideoFrame{Track: track, Seq: seq, Key: key}
}

func seqs(frames []VideoFrame) []uint64 {
	out := make([]uint64, len(frames))
	for i, f := range frames {
		out[i] = f.Seq
	}
	return out
}

func TestJitterReorders(t *testing.T) {
	b := newJitterBuffer()
	now := time.Now()
	if got := b.add(vf(1, 2, false), now); len(got) != 0 {
		t.Fatal("released a P-frame before any keyframe")
	}
	if got := seqs(b.add(vf(1, 1, true), now)); len(got) != 2 || got[0] != 1 || got[1] != 2 {
		t.Fatalf("keyframe and the frame that overtook it: %v", got)
	}
	b.add(vf(1, 4, false), now)
	if got := seqs(b.add(vf(1, 3, false), now)); len(got) != 2 || got[0] != 3 || got[1] != 4 {
		t.Fatalf("reordered: %v", got)
	}
	if got := b.add(vf(1, 3, false), now); len(got) != 0 {
		t.Fatal("released a duplicate")
	}
}

func TestJitterGapSkipsToKeyframe(t *testing.T) {
	b := newJitterBuffer()
	now := time.Now()
	b.add(vf(1, 1, true), now)
	b.add(vf(1, 3, false), now) // 2 is missing
	b.add(vf(1, 4, true), now)
	b.add(vf(1, 5, false), now)
	if got, _ := b.expire(now.Add(ms(39)), ms(40)); len(got) != 0 {
		t.Fatal("gave up a gap before the window")
	}
	got, pli := b.expire(now.Add(ms(41)), ms(40))
	if pli || len(got) != 2 || got[0].Seq != 4 || got[1].Seq != 5 {
		t.Fatalf("after the window: %v pli %t", seqs(got), pli)
	}
	if b.skipped != 2 {
		t.Fatalf("skipped = %d, want 2 (frames 2 and 3)", b.skipped)
	}
}

func TestJitterGapWithoutKeyframeAsksForOne(t *testing.T) {
	b := newJitterBuffer()
	now := time.Now()
	b.add(vf(1, 1, true), now)
	b.add(vf(1, 3, false), now)
	_, pli := b.expire(now.Add(ms(100)), ms(40))
	if !pli {
		t.Fatal("no keyframe request")
	}
	if got := b.add(vf(1, 4, false), now); len(got) != 0 {
		t.Fatal("released a P-frame of a broken group")
	}
	if got := seqs(b.add(vf(1, 5, true), now)); len(got) != 1 || got[0] != 5 {
		t.Fatalf("next keyframe: %v", got)
	}
}

func TestJitterLayerSwitch(t *testing.T) {
	b := newJitterBuffer()
	now := time.Now()
	b.add(vf(1, 1, true), now)
	b.add(vf(1, 2, false), now)
	if got := b.add(vf(2, 1, false), now); len(got) != 0 {
		t.Fatal("switched on a P-frame")
	}
	if got := b.add(vf(2, 7, true), now); len(got) != 1 || got[0].Track != 2 {
		t.Fatalf("switch at keyframe: %v", got)
	}
	if got := b.add(vf(1, 3, false), now); len(got) != 0 {
		t.Fatal("released a frame of the old layer")
	}
}

func pk(track uint8, group uint32, seq uint64, key bool, size int) *packet {
	h := Header{Track: track, Group: group, Seq: seq}
	if key {
		h.Flags = FlagKey
	}
	return &packet{Header: h, wire: make([]byte, size)}
}

func TestSendQueueDropsBrokenGroup(t *testing.T) {
	q := newSendQueue()
	now := time.Now()
	q.push(pk(1, 1, 1, true, 100), now)
	for seq := uint64(2); seq <= QueueFrames+5; seq++ {
		q.push(pk(1, 1, seq, false, 100), now)
	}
	if len(q.items) != QueueFrames || !q.broken[1] {
		t.Fatalf("queue holds %d frames, broken %t", len(q.items), q.broken[1])
	}
	// The next keyframe ends the broken group and is always accepted.
	q.push(pk(1, 2, 100, true, 100), now)
	q.push(pk(1, 2, 101, false, 100), now)
	if q.broken[1] || q.items[len(q.items)-1].Seq != 101 {
		t.Fatal("the new group was not accepted")
	}
}

func TestSendQueueStaleFrames(t *testing.T) {
	q := newSendQueue()
	start := time.Now()
	q.push(pk(1, 1, 1, true, 10), start)
	q.push(pk(1, 1, 2, false, 10), start)
	q.push(pk(1, 1, 3, false, 10), start)
	q.push(pk(1, 2, 4, true, 10), start.Add(ms(300)))
	q.push(pk(1, 2, 5, false, 10), start.Add(ms(300)))
	// At 400 ms the first group is stale: the old keyframe and its P-frames
	// go, the newer group stays.
	p := q.next(start.Add(ms(400)))
	if p == nil || p.Seq != 4 {
		t.Fatalf("next = %+v, want the keyframe of group 2", p)
	}
	if p = q.next(start.Add(ms(400))); p == nil || p.Seq != 5 {
		t.Fatalf("next = %+v, want seq 5", p)
	}
	// A lone keyframe is sent even when late.
	q.push(pk(1, 3, 6, true, 10), start)
	if p = q.next(start.Add(time.Second)); p == nil || p.Seq != 6 {
		t.Fatal("a late keyframe without a newer one was dropped")
	}
}

func TestGOPCache(t *testing.T) {
	var c gopCache
	now := time.Now()
	c.add(pk(1, 1, 2, false, 10), 1000, now) // P-frame of a group not started yet
	c.add(pk(1, 1, 1, true, 10), 1000, now)
	c.add(pk(1, 1, 3, false, 10), 1000, now)
	if len(c.frames) != 3 || c.frames[0].Seq != 1 || c.frames[1].Seq != 2 {
		t.Fatalf("cache = %v", c.frames)
	}
	c.add(pk(1, 2, 4, true, 10), 1000, now)
	if len(c.frames) != 1 || c.group != 2 {
		t.Fatal("a new keyframe did not replace the group")
	}
	for seq := uint64(5); seq < 200; seq++ {
		c.add(pk(1, 2, seq, false, 10), 100, now)
	}
	if c.bytes > 100 || !c.full {
		t.Fatalf("cache holds %d bytes, full %t", c.bytes, c.full)
	}
}

func TestSimulcastDecision(t *testing.T) {
	start := time.Now()
	s := newSimulcast(start)
	now := start
	// 20% loss for 3 s moves the viewer down.
	var got uint8
	for i := 0; i < 8 && got == 0; i++ {
		now = now.Add(adaptPeriod)
		got = s.decide(TrackHigh, 15, 3, ms(50), now)
	}
	if got != TrackLow || now.Sub(start) < DowngradeAfter {
		t.Fatalf("decision %d after %s", got, now.Sub(start))
	}
	s.switched(TrackLow, now)
	down := now
	// 10 s without a drop moves it up.
	for got = 0; got == 0; {
		now = now.Add(adaptPeriod)
		got = s.decide(TrackLow, 12, 0, ms(20), now)
	}
	if got != TrackHigh || now.Sub(down) < UpgradeAfter {
		t.Fatalf("upgrade %d after %s", got, now.Sub(down))
	}
	s.switched(TrackHigh, now)
	// Trouble right after the return moves it down after one second and
	// doubles the wait.
	up := now
	for got = 0; got == 0; {
		now = now.Add(adaptPeriod)
		got = s.decide(TrackHigh, 15, 5, ms(300), now)
	}
	if now.Sub(up) > 2*time.Second || s.wait != 2*UpgradeAfter {
		t.Fatalf("probation downgrade after %s, wait %s", now.Sub(up), s.wait)
	}
	// Queue delay alone counts too, but RTT is not an input at all.
	s2 := newSimulcast(start)
	now = start
	for got = 0; got == 0 && now.Sub(start) < 10*time.Second; {
		now = now.Add(adaptPeriod)
		got = s2.decide(TrackHigh, 30, 0, ms(250), now)
	}
	if got != TrackLow {
		t.Fatal("a queue delay of 250 ms did not move the viewer down")
	}
}

func TestReplayWindow(t *testing.T) {
	var w replayWindow
	for _, seq := range []uint64{1, 3, 2, 100} {
		if !w.accept(1, seq) {
			t.Fatalf("seq %d refused", seq)
		}
	}
	for _, seq := range []uint64{3, 100, 30} {
		if w.accept(1, seq) {
			t.Fatalf("seq %d accepted twice or too old", seq)
		}
	}
	if !w.accept(2, 1) || w.accept(1, 101) {
		t.Fatal("epoch handling")
	}
}

func TestLiveCode(t *testing.T) {
	code, err := codephrase.GenerateLive(pinVector)
	if err != nil {
		t.Fatal(err)
	}
	c, err := codephrase.ParseLive(code)
	if err != nil || c.StreamerPin != pinVector || len(c.RoomID) != 32 {
		t.Fatalf("parse %q: %+v %v", code, c, err)
	}
	again, _ := codephrase.ParseLive(code)
	if again.RoomID != c.RoomID {
		t.Fatal("room ID is not stable")
	}
	for _, bad := range []string{"", "a-b-c", code[:len(code)-1], code + "0", "x" + code} {
		if _, err := codephrase.ParseLive(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}
