package ackhandler

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/quic-go/quic-go/internal/monotime"
	"github.com/quic-go/quic-go/internal/protocol"
	"github.com/quic-go/quic-go/internal/utils"
	"github.com/quic-go/quic-go/internal/wire"
)

type crocHandler struct {
	*sentPacketHandler
	now monotime.Time
}

func newCrocHandler(flows int32, tolerate bool) *crocHandler {
	var n atomic.Int32
	n.Store(flows)
	h := NewSentPacketHandler(0, protocol.InitialPacketSize, &utils.RTTStats{}, &utils.ConnectionStats{}, true, false,
		func(protocol.PacketNumber) {}, protocol.PerspectiveServer, nil, utils.DefaultLogger, &n, tolerate)
	return &crocHandler{h.(*sentPacketHandler), monotime.Now()}
}

// exchange sends a window of packets, loses the first lost of them and
// acknowledges the rest one round trip later.
func (h *crocHandler) exchange(t *testing.T, packets, lost int, rtt time.Duration) {
	t.Helper()
	var first, last protocol.PacketNumber
	for i := range packets {
		last = h.PopPacketNumber(protocol.PacketNumberSpaceAppData)
		if i == 0 {
			first = last
		}
		h.SentPacket(h.now, last, protocol.InvalidPacketNumber, nil, []Frame{{Frame: &wire.PingFrame{}, Handler: ignoreFrames{}}},
			protocol.Encryption1RTT, protocol.ECNNon, protocol.InitialPacketSize, false, false)
	}
	h.now = h.now.Add(rtt)
	ack := &wire.AckFrame{AckRanges: []wire.AckRange{{Smallest: first + protocol.PacketNumber(lost), Largest: last}}}
	if _, err := h.ReceivedAck(ack, protocol.Encryption1RTT, h.now); err != nil {
		t.Fatal(err)
	}
}

type ignoreFrames struct{}

func (ignoreFrames) OnAcked(wire.Frame) {}
func (ignoreFrames) OnLost(wire.Frame)  {}

// TestRandomLossKeepsWindow: with TolerateRandomLoss a lost packet costs no
// window while the round trip shows no queue, and does when it shows one.
func TestRandomLossKeepsWindow(t *testing.T) {
	const rtt = 50 * time.Millisecond
	for _, tc := range []struct {
		tolerate, queue, smaller bool
	}{
		{false, false, true},
		{true, false, false},
		{true, true, true},
	} {
		h := newCrocHandler(4, tc.tolerate)
		for range 3 {
			h.exchange(t, 20, 0, rtt)
		}
		later := rtt
		if tc.queue {
			later += 30 * time.Millisecond
			for range 4 { // the RTT of a round needs several samples
				h.exchange(t, 20, 0, later)
			}
		}
		before := h.congestion.GetCongestionWindow()
		h.exchange(t, 20, 2, later)
		if after := h.congestion.GetCongestionWindow(); (after < before) != tc.smaller {
			t.Errorf("tolerate %v, queue %v: window %d, then %d", tc.tolerate, tc.queue, before, after)
		}
	}
}

// TestFirstWindowFollowsRTT: file transfers start with a window for the path,
// live video (one flow) with the fixed one.
func TestFirstWindowFollowsRTT(t *testing.T) {
	long, short := 200*time.Millisecond, 5*time.Millisecond
	first := newCrocHandler(4, true).congestion.GetCongestionWindow()
	window := func(flows int32, rtt time.Duration) protocol.ByteCount {
		h := newCrocHandler(flows, true)
		h.exchange(t, 2, 0, rtt)
		return h.congestion.GetCongestionWindow()
	}
	if got := window(4, long); got < 5*first {
		t.Errorf("window %d after the first round trip of %v, was %d", got, long, first)
	}
	if got := window(4, short); got > first+2*protocol.InitialPacketSize {
		t.Errorf("window %d after the first round trip of %v, was %d", got, short, first)
	}
	if got := window(1, long); got > first+2*protocol.InitialPacketSize {
		t.Errorf("live: window %d after the first round trip, was %d", got, first)
	}
}
