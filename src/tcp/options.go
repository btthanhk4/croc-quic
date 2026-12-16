package tcp

import (
	"context"
	"crypto/tls"
	"fmt"
	"slices"
	"time"

	"github.com/schollz/croc/v11/src/quictransport"
)

// TODO: maybe export from logger library?
var availableLogLevels = []string{"info", "error", "warn", "debug", "trace"}

// RoomProtocol identifies an application protocol that a relay can recognize
// from fixed metadata without inspecting encrypted application data.
type RoomProtocol string

const (
	// RoomProtocolSSH is croc's shared SSH terminal rendezvous protocol.
	RoomProtocolSSH RoomProtocol = "ssh"
)

type serverOptsFunc func(s *server) error

func WithBanner(banner ...string) serverOptsFunc {
	return func(s *server) error {
		if len(banner) > 0 {
			s.banner = banner[0]
		}
		return nil
	}
}

func WithLogLevel(level string) serverOptsFunc {
	return func(s *server) error {
		if !containsSlice(availableLogLevels, level) {
			return fmt.Errorf("invalid log level specified: %s", level)
		}
		s.debugLevel = level
		return nil
	}
}

// WithMaxRoomsOpen sets the maximum number of single-occupant rooms that may
// wait for a peer at the same time.
func WithMaxRoomsOpen(maxRoomsOpen int) serverOptsFunc {
	return func(s *server) error {
		if maxRoomsOpen <= 0 {
			return fmt.Errorf("max rooms open must be positive")
		}
		s.maxRoomsOpen = maxRoomsOpen
		return nil
	}
}

// WithMaxPendingHandshakes sets the maximum number of connections that may be
// performing the initial relay handshake at the same time.
func WithMaxPendingHandshakes(maxPendingHandshakes int) serverOptsFunc {
	return func(s *server) error {
		if maxPendingHandshakes <= 0 {
			return fmt.Errorf("max pending handshakes must be positive")
		}
		s.maxPendingHandshakes = maxPendingHandshakes
		return nil
	}
}

// WithMaxPendingHandshakesPerSource limits incomplete handshakes from one
// source IP on this relay port. The total pending limit still applies.
func WithMaxPendingHandshakesPerSource(limit int) serverOptsFunc {
	return func(s *server) error {
		if limit <= 0 {
			return fmt.Errorf("max pending handshakes per source must be positive")
		}
		s.maxPendingHandshakesPerSource = limit
		return nil
	}
}

// WithFirstMessageTimeout sets the absolute time from acceptance to receive
// the first complete protocol frame. The overall handshake timeout still applies.
func WithFirstMessageTimeout(timeout time.Duration) serverOptsFunc {
	return func(s *server) error {
		if timeout <= 0 {
			return fmt.Errorf("first message timeout must be positive")
		}
		s.firstMessageTimeout = timeout
		return nil
	}
}

// WithHandshakeTimeout sets the absolute time allowed for the initial relay
// handshake to complete.
func WithHandshakeTimeout(timeout time.Duration) serverOptsFunc {
	return func(s *server) error {
		if timeout <= 0 {
			return fmt.Errorf("handshake timeout must be positive")
		}
		s.handshakeTimeout = timeout
		return nil
	}
}

// WithAdmissionLimits sets sliding-window room admission limits per source IP
// and per room on this relay port.
func WithAdmissionLimits(sourceLimit, roomLimit int, window time.Duration) serverOptsFunc {
	return func(s *server) error {
		if sourceLimit <= 0 {
			return fmt.Errorf("source join limit must be positive")
		}
		if roomLimit <= 0 {
			return fmt.Errorf("room join limit must be positive")
		}
		if window <= 0 {
			return fmt.Errorf("join limit window must be positive")
		}
		s.joinLimitWindow = window
		s.sourceJoinLimit = sourceLimit
		s.roomJoinLimit = roomLimit
		return nil
	}
}

// WithRoomPairedCallback sets a callback invoked after a room's second peer
// has joined and received confirmation. The callback must not block.
func WithRoomPairedCallback(callback func()) serverOptsFunc {
	return func(s *server) error {
		s.roomPaired = callback
		return nil
	}
}

// WithRelayEventCallback reports admission and capacity events without peer or
// room identifiers. The callback may run concurrently and must not block.
func WithRelayEventCallback(callback func(string)) serverOptsFunc {
	return func(s *server) error {
		s.relayEvent = callback
		return nil
	}
}

func (s *server) reportRelayEvent(event string) {
	if s.relayEvent != nil {
		s.relayEvent(event)
	}
}

// WithRoomProtocolCallback sets a callback invoked once when a paired room
// advertises a recognized application protocol. The callback must not block.
func WithRoomProtocolCallback(callback func(RoomProtocol)) serverOptsFunc {
	return func(s *server) error {
		s.roomProtocol = callback
		return nil
	}
}

// WithFastAdmission gives the relay the capability key and replay set used to
// admit a client's data streams without repeating the relay PAKE.
func WithFastAdmission(capabilities *RelayCapabilitySet) serverOptsFunc {
	return func(s *server) error {
		if capabilities == nil {
			return fmt.Errorf("fast admission capability set is required")
		}
		s.fastAdmission = capabilities
		capabilities.registerPort()
		return nil
	}
}

// WithTLSCertificate sets the certificate the relay presents in the QUIC/TLS
// handshake. Without it the relay uses quictransport.DefaultServerCertificate.
func WithTLSCertificate(cert tls.Certificate) serverOptsFunc {
	return func(s *server) error {
		if len(cert.Certificate) == 0 {
			return fmt.Errorf("relay TLS certificate is empty")
		}
		s.tlsCert = &cert
		return nil
	}
}

// WithRequireRetry makes the relay validate each client address with a QUIC
// Retry packet before keeping any connection state (RFC 9000 §8.1).
func WithRequireRetry(require bool) serverOptsFunc {
	return func(s *server) error {
		s.requireRetry = require
		return nil
	}
}

// WithRetryAbove makes the relay validate client addresses with a QUIC Retry
// while at least limit QUIC handshakes are in progress (0: only
// WithRequireRetry decides).
func WithRetryAbove(limit int) serverOptsFunc {
	return func(s *server) error {
		if limit < 0 {
			return fmt.Errorf("retry threshold must not be negative")
		}
		s.retryAbove = limit
		return nil
	}
}

// WithMaxConnectionsPerSource caps the QUIC connections one source IP
// address may hold open at the same time (0: no cap).
func WithMaxConnectionsPerSource(limit int) serverOptsFunc {
	return func(s *server) error {
		if limit < 0 {
			return fmt.Errorf("max connections per source must not be negative")
		}
		s.maxConnsPerSource = limit
		return nil
	}
}

// WithQlogDir makes the relay write a qlog trace of every QUIC connection
// into dir (debugging only).
func WithQlogDir(dir string) serverOptsFunc {
	return func(s *server) error {
		s.qlogDir = dir
		return nil
	}
}

// LiveServer serves the clients of live rooms.
type LiveServer interface {
	// ServesLive reports whether room names a live room.
	ServesLive(room string) bool
	// ServeLive owns the stream and its QUIC connection until it returns.
	// The relay handshake is complete and the client has its "ok".
	ServeLive(ctx context.Context, room string, stream *quictransport.StreamConn)
}

// WithLive lets the relay serve live rooms next to file transfers. Their
// clients skip the pairing and the admission limits of file transfers: live
// has limits of its own.
func WithLive(live LiveServer) serverOptsFunc {
	return func(s *server) error {
		s.live = live
		return nil
	}
}

func WithRoomCleanupInterval(interval time.Duration) serverOptsFunc {
	return func(s *server) error {
		s.roomCleanupInterval = interval
		return nil
	}
}

func WithRoomTTL(ttl time.Duration) serverOptsFunc {
	return func(s *server) error {
		s.roomTTL = ttl
		return nil
	}
}

func containsSlice(s []string, e string) bool {
	return slices.Contains(s, e)
}
