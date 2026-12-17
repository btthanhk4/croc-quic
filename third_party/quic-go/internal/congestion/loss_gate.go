package congestion

import (
	"time"

	"github.com/quic-go/quic-go/internal/protocol"
)

const (
	// A queue below an eighth of the round trip, within these limits, never
	// counts as congestion: timers and busy hosts change the RTT by as much.
	// HyStart takes the same share for the sign of a queue.
	lossGateMinQueue     = 2 * time.Millisecond
	lossGateMinQueueHigh = 16 * time.Millisecond
	lossGateShare        = 8
	// More lost packets than this share are congestion even without a queue:
	// policers and very short buffers drop packets without delaying others.
	lossGateCeiling = 0.10
	// The share is taken from at least this many packets, and the RTT from at
	// least this many samples: one lost packet out of the first five, or one late
	// acknowledgment from a busy host, says nothing.
	lossGateSample     = 100
	lossGateRTTSamples = 4
	// The largest queue is remembered for one to two times this many rounds.
	lossGateRounds = 100
)

// LossGate tells random loss from congestion loss for a window-based
// controller (croc-quic patch). A full bottleneck shows in the RTT. A packet
// lost while the RTT is in the lower half of its recent range was damaged on
// the way, and Reno need not slow down for it.
type LossGate struct {
	roundEnd protocol.PacketNumber // the round ends when this packet is acknowledged
	acked    int                   // packets since lossRate was taken
	lost     int
	lossRate float64

	rtt     time.Duration // smallest sample of this round
	samples int
	lastRTT time.Duration // smallest sample of the last round

	maxQueue [2]time.Duration // at the time of a loss
	rounds   int
}

// OnRTT reports an RTT sample.
func (g *LossGate) OnRTT(rtt time.Duration) {
	if g.samples == 0 || rtt < g.rtt {
		g.rtt = rtt
	}
	g.samples++
}

// OnPacketAcked reports an acknowledged packet and the last packet sent so far.
func (g *LossGate) OnPacketAcked(pn, largestSent protocol.PacketNumber) {
	g.acked++
	if pn < g.roundEnd {
		return
	}
	g.roundEnd = largestSent
	if n := g.acked + g.lost; n >= lossGateSample {
		g.lossRate = float64(g.lost) / float64(n)
		g.acked, g.lost = 0, 0
	}
	if g.samples >= lossGateRTTSamples {
		g.lastRTT, g.samples = g.rtt, 0
	}
	g.rounds++
	if g.rounds == lossGateRounds {
		g.maxQueue[0], g.maxQueue[1], g.rounds = g.maxQueue[1], 0, 0
	}
}

// RandomLoss reports a lost packet. It returns true if the loss is no sign of
// congestion.
func (g *LossGate) RandomLoss(minRTT time.Duration) bool {
	g.lost++
	rtt := g.rtt
	if g.samples < lossGateRTTSamples { // too few to judge this round
		rtt = g.lastRTT
	}
	queue := max(0, rtt-minRTT)
	g.maxQueue[1] = max(g.maxQueue[1], queue)
	noise := max(lossGateMinQueue, min(minRTT/lossGateShare, lossGateMinQueueHigh))
	if queue > max(noise, max(g.maxQueue[0], g.maxQueue[1])/2) {
		return false
	}
	rate := g.lossRate
	if n := g.acked + g.lost; n >= lossGateSample {
		rate = max(rate, float64(g.lost)/float64(n))
	}
	return rate <= lossGateCeiling
}
