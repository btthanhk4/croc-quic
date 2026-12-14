package tcp

import "time"

const (
	DEFAULT_LOG_LEVEL = "debug"
	// One croc-quic client opens 1 control stream and up to 32 data streams
	// at once, all from the same source address, and both peers of a lab or
	// test transfer may share an address: 2 x (1 + 32) = 66 handshakes.
	DEFAULT_MAX_PENDING_HANDSHAKES            = 256
	DEFAULT_MAX_PENDING_HANDSHAKES_PER_SOURCE = 72
	// QUIC connections, rather than stream handshakes: one per client, or
	// 1 + 32 with --experiment-conn-per-stream, so the same bound applies
	// (requirement S-8).
	DEFAULT_MAX_CONNECTIONS_PER_SOURCE = 72
	// Clients must answer a QUIC Retry while this many QUIC handshakes are
	// in progress (requirement S-9; RFC 9000 §8.1.2). A handshake takes one
	// round trip, so normal load stays far below it.
	DEFAULT_RETRY_ABOVE_HANDSHAKES = 128
	DEFAULT_FIRST_MESSAGE_TIMEOUT  = time.Minute
	DEFAULT_HANDSHAKE_TIMEOUT      = 5 * time.Minute
	DEFAULT_MAX_ROOMS_OPEN         = 128
	DEFAULT_ROOM_CLEANUP_INTERVAL  = 10 * time.Minute
	DEFAULT_ROOM_TTL               = 3 * time.Hour
	DEFAULT_SOURCE_JOIN_LIMIT      = 30
	DEFAULT_ROOM_JOIN_LIMIT        = 30
	DEFAULT_JOIN_LIMIT_WINDOW      = time.Minute
)
