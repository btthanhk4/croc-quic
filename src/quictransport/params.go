// Package quictransport carries croc's relay protocol over QUIC v1
// (RFC 9000/9001/9002) using quic-go.
//
// Each client opens exactly one QUIC connection to the relay's single UDP port.
// Every connection that croc v11 opened over TCP (the control connection and
// data channel j) becomes one client-initiated bidirectional stream on that
// QUIC connection. The relay accepts streams, runs croc's unchanged relay
// handshake on each of them and pairs the streams of the two peers by room
// name ("<room>" for control, "<room>-<j>" for data channel j), never by QUIC
// stream ID. The relay copies bytes and never decrypts the end-to-end layer.
package quictransport

import (
	"os"
	"strconv"
	"time"

	"github.com/quic-go/quic-go"
)

// ALPN is the application protocol negotiated during the TLS 1.3 handshake
// (RFC 9001 §8.1). A peer that does not offer it is refused.
const ALPN = "croc-quic/1"

// Code is an application error code carried in RESET_STREAM, STOP_SENDING and
// CONNECTION_CLOSE frames (RFC 9000 §20.2). Closing a stream never closes the
// connection.
type Code uint64

const (
	CodeCompleted     Code = 0
	CodeUserCancel    Code = 1
	CodeAuthFailed    Code = 2
	CodeProtocolError Code = 3
	CodePeerLeft      Code = 4
	CodeTimeout       Code = 5
	CodeInternal      Code = 6
)

// String gives the meaning of a code for logs and error messages.
func (c Code) String() string {
	switch c {
	case CodeCompleted:
		return "completed"
	case CodeUserCancel:
		return "cancelled by user"
	case CodeAuthFailed:
		return "authentication failed"
	case CodeProtocolError:
		return "protocol error"
	case CodePeerLeft:
		return "peer left"
	case CodeTimeout:
		return "timeout"
	case CodeInternal:
		return "internal error"
	default:
		return "unknown"
	}
}

const (
	// DefaultStreams is the default number of data streams per transfer.
	DefaultStreams = 4
	// MaxStreams is the largest accepted --streams value.
	MaxStreams = 32

	// HandshakeIdleTimeout bounds the handshake. quic-go aborts a handshake
	// that receives nothing for this long, and any handshake that has not
	// completed after twice this duration, so a relay whose UDP port is
	// unreachable is reported within 10 s (requirement QO-2: at most 15 s).
	HandshakeIdleTimeout = 5 * time.Second
	// MaxIdleTimeout closes a connection after this much silence
	// (RFC 9000 §10.1). Clients send keep-alives while they wait in a room.
	MaxIdleTimeout = 30 * time.Second
	// KeepAlivePeriod keeps a waiting client's connection and NAT binding
	// alive. It is below MaxIdleTimeout/2.
	KeepAlivePeriod = 10 * time.Second

	// Flow-control windows (RFC 9000 §4). The maxima cover the bandwidth-delay
	// product of the largest lab paths: 100 Mbit/s x 300 ms = 3.75 MB and
	// 1 Gbit/s x 100 ms = 12.5 MB. A single stream must be able to fill the
	// path on its own (--streams 1), so the stream maximum is above 12.5 MB,
	// and the connection maximum leaves room for several streams. quic-go
	// starts from the initial values and auto-tunes up to the maxima.
	InitialStreamReceiveWindow     = 512 << 10
	MaxStreamReceiveWindow         = 16 << 20
	InitialConnectionReceiveWindow = 512 << 10
	MaxConnectionReceiveWindow     = 32 << 20

	// ClientInitialReceiveWindow replaces both initial windows at a client of
	// a file transfer. The sender's first data arrives while the user still
	// reads the question whether to accept it, and stays in these windows
	// until the answer (src/croc/pipeline.go, earlyCredit). Data that does not
	// fit waits at the relay: it costs a round trip or more after the answer,
	// and it would use up the window of the sender's connection to the relay,
	// which the control stream shares. The relay keeps the small windows, so
	// its memory per client does not grow.
	ClientInitialReceiveWindow = 9 << 20

	// RelayMaxIncomingStreams bounds concurrent bidirectional streams per
	// client connection at the relay: 1 control stream and MaxStreams data
	// streams, with headroom for a reconnect that overlaps old streams.
	RelayMaxIncomingStreams = 2 * (1 + MaxStreams)

	// CongestionFlows is the number of Reno flows that the congestion
	// controller of a file-transfer connection emulates (Config.CongestionFlows
	// of the patched quic-go in third_party/quic-go). croc v11 sent its data on
	// DefaultStreams TCP connections, each with its own window, so one loss
	// slowed one of them; croc-quic carries those streams on one connection.
	// Emulating as many flows makes up for that. How it then shares a
	// bottleneck with other TCP flows is measured by experiment OPT3
	// (benchmark/harness/coexist.py).
	CongestionFlows = DefaultStreams
	// CongestionFlowsEnv overrides CongestionFlows, for experiments only
	// (1 gives the plain Reno of quic-go).
	CongestionFlowsEnv = "CROC_CONGESTION_FLOWS"

	// LossGateEnv set to 0 makes every lost packet a sign of congestion again,
	// as in Reno, for experiments only. Otherwise a connection keeps its window
	// when a packet is lost although the round-trip time shows no queue
	// (Config.TolerateRandomLoss of the patched quic-go).
	LossGateEnv = "CROC_LOSS_GATE"
)

// congestionFlows returns CongestionFlows, or the value of CongestionFlowsEnv
// when it holds an integer from 1 to MaxStreams.
func congestionFlows() int {
	if v, err := strconv.Atoi(os.Getenv(CongestionFlowsEnv)); err == nil && v >= 1 && v <= MaxStreams {
		return v
	}
	return CongestionFlows
}

// ClientConfig returns the QUIC configuration used by croc clients. Clients
// never accept streams from the relay, so incoming stream credit is zero.
func ClientConfig() *quic.Config {
	return &quic.Config{
		Versions:                       []quic.Version{quic.Version1},
		HandshakeIdleTimeout:           HandshakeIdleTimeout,
		MaxIdleTimeout:                 MaxIdleTimeout,
		KeepAlivePeriod:                KeepAlivePeriod,
		InitialStreamReceiveWindow:     ClientInitialReceiveWindow,
		MaxStreamReceiveWindow:         MaxStreamReceiveWindow,
		InitialConnectionReceiveWindow: ClientInitialReceiveWindow,
		MaxConnectionReceiveWindow:     MaxConnectionReceiveWindow,
		MaxIncomingStreams:             -1,
		MaxIncomingUniStreams:          -1,
		CongestionFlows:                congestionFlows(),
		TolerateRandomLoss:             os.Getenv(LossGateEnv) != "0",
	}
}

// RelayConfig returns the QUIC configuration of the relay. 0-RTT stays off
// (Allow0RTT is false and the relay listens with Listen, not ListenEarly).
func RelayConfig() *quic.Config {
	return &quic.Config{
		Versions:                       []quic.Version{quic.Version1},
		HandshakeIdleTimeout:           HandshakeIdleTimeout,
		MaxIdleTimeout:                 MaxIdleTimeout,
		InitialStreamReceiveWindow:     InitialStreamReceiveWindow,
		MaxStreamReceiveWindow:         MaxStreamReceiveWindow,
		InitialConnectionReceiveWindow: InitialConnectionReceiveWindow,
		MaxConnectionReceiveWindow:     MaxConnectionReceiveWindow,
		MaxIncomingStreams:             RelayMaxIncomingStreams,
		MaxIncomingUniStreams:          -1,
		Allow0RTT:                      false,
		CongestionFlows:                congestionFlows(),
		TolerateRandomLoss:             os.Getenv(LossGateEnv) != "0",
	}
}

// Live streaming (src/livestream) adds unidirectional streams, one per video
// frame, and DATAGRAM frames (RFC 9221) for audio.
const (
	// LiveClientUniStreams bounds the video frames in flight to a client,
	// LiveRelayUniStreams those from one client to the relay.
	LiveClientUniStreams = 256
	LiveRelayUniStreams  = 128
	// LiveMaxIdleTimeout is the idle timeout a live client asks for. The
	// connection uses the smaller value of the two peers (RFC 9000 §10.1),
	// so the relay keeps MaxIdleTimeout for file transfers.
	LiveMaxIdleTimeout = 10 * time.Second
	// LiveKeepAlivePeriod keeps the path busy below that timeout.
	LiveKeepAlivePeriod = 3 * time.Second
	// LiveCongestionFlows is CongestionFlows for every connection of a live
	// room. Media has a fixed bitrate: when a path is too slow for it, pushing
	// harder only adds queueing delay and drops more frames.
	LiveCongestionFlows = 1
)

// LiveClientConfig is ClientConfig for a streamer or viewer of a live room.
func LiveClientConfig() *quic.Config {
	conf := ClientConfig()
	conf.EnableDatagrams = true
	conf.MaxIncomingUniStreams = LiveClientUniStreams
	conf.MaxIdleTimeout = LiveMaxIdleTimeout
	conf.KeepAlivePeriod = LiveKeepAlivePeriod
	conf.InitialStreamReceiveWindow = InitialStreamReceiveWindow
	conf.InitialConnectionReceiveWindow = InitialConnectionReceiveWindow
	conf.CongestionFlows = LiveCongestionFlows
	return conf
}

// LiveRelayConfig is RelayConfig for a relay that also serves live rooms. The
// relay cannot tell a live client from a file transfer before its first
// stream, so the configuration covers both kinds of client. The relay sets
// LiveCongestionFlows once a client has entered a live room.
func LiveRelayConfig() *quic.Config {
	conf := RelayConfig()
	conf.EnableDatagrams = true
	conf.MaxIncomingUniStreams = LiveRelayUniStreams
	return conf
}
