package congestion

import (
	"sync/atomic"
	"testing"

	"github.com/quic-go/quic-go/internal/protocol"
	"github.com/quic-go/quic-go/internal/utils"
)

// croc-quic patch: an ensemble of n flows cuts the window by (n-1+0.7)/n.
func TestRenoFlowsBackoff(t *testing.T) {
	for _, tc := range []struct {
		flows int
		want  float64
	}{{0, 0.7}, {1, 0.7}, {4, 0.925}} {
		var rtt utils.RTTStats
		var flows atomic.Int32
		c := NewRenoSender(&rtt, protocol.InitialPacketSize, &flows, nil)
		flows.Store(int32(tc.flows)) // after the start, as Conn.SetCongestionFlows does
		before := c.GetCongestionWindow()
		c.OnPacketSent(0, 1, protocol.InitialPacketSize, true)
		c.OnCongestionEvent(1)
		got := float64(c.GetCongestionWindow()) / float64(before)
		if got < tc.want-0.001 || got > tc.want+0.001 {
			t.Fatalf("flows %d: window x%.3f, want x%.3f", tc.flows, got, tc.want)
		}
	}
}
