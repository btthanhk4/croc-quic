package ackhandler

import (
	"github.com/quic-go/quic-go/internal/congestion"
	"github.com/quic-go/quic-go/internal/protocol"
)

// croc-quic patch: what croc-quic adds to the Reno controller of upstream.

// newController starts congestion control from scratch, for a new connection or
// a new path. A connection that stands for several flows transfers files, and
// its first window follows the round trip; live video starts small.
func (h *sentPacketHandler) newController(maxDatagramSize protocol.ByteCount) {
	reno := congestion.NewRenoSender(h.rttStats, maxDatagramSize, h.congestionFlows, h.qlogger)
	if h.congestionFlows != nil && h.congestionFlows.Load() > 1 {
		reno.SetInitialWindowFromRTT()
	}
	h.congestion = reno
	h.lossGate = nil
	if h.tolerateRandomLoss {
		h.lossGate = &congestion.LossGate{}
	}
}

// onPacketLost tells the controller about a lost packet, unless the loss is no
// sign of congestion.
func (h *sentPacketHandler) onPacketLost(pn protocol.PacketNumber) {
	if h.lossGate != nil && h.lossGate.RandomLoss(h.rttStats.MinRTT()) {
		return
	}
	h.congestion.OnCongestionEvent(pn)
}
