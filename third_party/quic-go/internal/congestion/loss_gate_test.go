package congestion

import (
	"testing"
	"time"

	"github.com/quic-go/quic-go/internal/protocol"
)

// gateRun feeds a LossGate with rounds of 100 packets, as many as
// lossGateSample asks for.
type gateRun struct {
	gate   LossGate
	minRTT time.Duration
	next   protocol.PacketNumber
}

// round acknowledges a window of packets after the given round trips, of which
// lost are lost at its end, and returns how many of them counted as random.
func (r *gateRun) round(packets, lost int, rtts ...time.Duration) (random int) {
	first := r.next
	r.next += protocol.PacketNumber(packets)
	for _, rtt := range rtts {
		r.gate.OnRTT(rtt)
	}
	for i := range packets - lost {
		// All packets of the next window are on their way by now.
		r.gate.OnPacketAcked(first+protocol.PacketNumber(i), r.next+protocol.PacketNumber(packets)-1)
	}
	for range lost {
		if r.gate.RandomLoss(r.minRTT) {
			random++
		}
	}
	return random
}

func same(rtt time.Duration, n int) []time.Duration {
	rtts := make([]time.Duration, n)
	for i := range rtts {
		rtts[i] = rtt
	}
	return rtts
}

func TestLossGate(t *testing.T) {
	const minRTT = 100 * time.Millisecond
	quiet, full := same(minRTT+time.Millisecond, 10), same(minRTT+50*time.Millisecond, 10)

	t.Run("random loss", func(t *testing.T) {
		r := gateRun{minRTT: minRTT}
		for i := range 20 {
			if got := r.round(100, 5, quiet...); got != 5 {
				t.Fatalf("round %d: %d of 5 losses are random", i, got)
			}
		}
	})
	t.Run("full queue", func(t *testing.T) {
		r := gateRun{minRTT: minRTT}
		for i := range 20 {
			if got := r.round(100, 1, full...); got != 0 {
				t.Fatalf("round %d: a loss behind a full queue counts as random", i)
			}
		}
		// The queue is empty again, but not its memory.
		if got := r.round(100, 1, same(minRTT+20*time.Millisecond, 10)...); got != 1 {
			t.Fatal("a loss in the lower half of the queue's range counts as congestion")
		}
		if got := r.round(100, 1, same(minRTT+30*time.Millisecond, 10)...); got != 0 {
			t.Fatal("a loss in the upper half of the queue's range counts as random")
		}
	})
	t.Run("policer", func(t *testing.T) {
		// 20 % loss without any delay is not noise.
		r := gateRun{minRTT: minRTT}
		r.round(100, 20, quiet...)
		if got := r.round(100, 20, quiet...); got != 0 {
			t.Fatalf("%d of 20 losses are random at 20 %% loss", got)
		}
	})
	t.Run("small windows", func(t *testing.T) {
		// One lost packet out of five is 20 %, but says nothing.
		r := gateRun{minRTT: minRTT}
		for i := range 4 {
			if got := r.round(5, 1, same(minRTT, 4)...); got != 1 {
				t.Fatalf("round %d: one loss in a small window counts as congestion", i)
			}
		}
	})
	t.Run("one late sample", func(t *testing.T) {
		// A busy host answers once 50 ms late, and that is all this round has.
		r := gateRun{minRTT: minRTT}
		r.round(100, 0, quiet...)
		if got := r.round(100, 1, minRTT+50*time.Millisecond); got != 1 {
			t.Fatal("a loss next to one late sample counts as congestion")
		}
	})
	t.Run("jitter", func(t *testing.T) {
		// An eighth of the round trip is noise, on a long path at most 16 ms.
		for _, path := range []struct{ rtt, noise time.Duration }{
			{10 * time.Millisecond, 2 * time.Millisecond},
			{80 * time.Millisecond, 10 * time.Millisecond},
			{300 * time.Millisecond, 16 * time.Millisecond},
		} {
			r := gateRun{minRTT: path.rtt}
			if got := r.round(100, 1, same(path.rtt+path.noise, 4)...); got != 1 {
				t.Errorf("%v: %v of jitter is taken for a queue", path.rtt, path.noise)
			}
			r = gateRun{minRTT: path.rtt}
			if got := r.round(100, 1, same(path.rtt+path.noise+time.Millisecond, 4)...); got != 0 {
				t.Errorf("%v: a queue of %v is taken for jitter", path.rtt, path.noise+time.Millisecond)
			}
		}
	})
}

func TestInitialWindow(t *testing.T) {
	const size = protocol.ByteCount(1250)
	for _, tc := range []struct {
		rtt     time.Duration
		packets protocol.ByteCount
	}{
		{0, initialCongestionWindow},
		{10 * time.Millisecond, initialCongestionWindow},
		{100 * time.Millisecond, 100},
		{time.Second, maxInitialWindowPackets},
	} {
		if got := initialWindow(tc.rtt, size) / size; got != tc.packets {
			t.Errorf("%v: %d packets, want %d", tc.rtt, got, tc.packets)
		}
	}
}
