package congestion

import (
	"time"

	"github.com/quic-go/quic-go/internal/protocol"
)

// croc-quic patch: 32 packets per round trip is 2.3 Mbit/s on a path with
// 144 ms, so a transfer between continents spends its first second in slow
// start. The handshake has measured the round trip by the time data flows, so
// the first window can be what initialRate sends in it.
const (
	initialRate             = 10e6 / 8 // bytes per second
	maxInitialWindowPackets = 256
)

// initialWindow returns the initial congestion window for a path with this
// round trip: at least initialCongestionWindow packets.
func initialWindow(rtt time.Duration, maxDatagramSize protocol.ByteCount) protocol.ByteCount {
	w := protocol.ByteCount(initialRate * rtt.Seconds())
	return min(max(w, initialCongestionWindow*maxDatagramSize), maxInitialWindowPackets*maxDatagramSize)
}
