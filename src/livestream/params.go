// Package livestream turns the croc-quic relay into a selective forwarding
// unit (SFU) for live video: one streamer publishes H.264 and Opus once, and
// the relay fans the ciphertext out to every viewer of the room.
//
// The relay never sees a media key. The streamer encrypts every frame with a
// key per track (AES-256-GCM) and signs it with the Ed25519 key of the
// session, whose hash is part of the invite code; viewers obtain the media
// key through a SPAKE2 exchange whose password is also in the code.
//
// On the wire (docs/livestream/design.md):
//
//   - stream 0 of each client carries control messages (signed JSON) and
//     binary chat frames, each with a 4-byte big-endian length;
//   - every video frame is one unidirectional QUIC stream;
//   - every Opus packet is one QUIC DATAGRAM frame (RFC 9221).
package livestream

import "time"

// Room names that select the SFU at the relay. The 32 hex digits of the
// RoomID follow the prefix.
const (
	RoomPrefix       = "live-sfu-v2:"
	RoomPrefixHost   = RoomPrefix + "host:"
	RoomPrefixResume = RoomPrefix + "resume:"
	RoomPrefixView   = RoomPrefix + "view:"
)

// Limits of the wire format.
const (
	// MaxFrameSize bounds one media packet (header, ciphertext, signature).
	MaxFrameSize = 2 << 20
	// MaxControlFrame bounds one length-prefixed message on stream 0.
	MaxControlFrame = 64 << 10
	// MaxDatagramSize is the largest audio packet croc sends. The path may
	// allow less; quic-go then refuses the datagram and it is dropped.
	MaxDatagramSize = 1200
	// MaxChatText bounds the text of one chat message in UTF-8 bytes.
	MaxChatText = 500
)

// Forwarding policy. The values marked (*) are starting points that the
// LS-AC tests may move; see docs/livestream/design.md.
const (
	// Per-receiver send queue.
	QueueFrames = 32
	QueueBytes  = 1 << 20
	// MaxQueueAge drops a P-frame that waited longer than this in a
	// receiver's queue, counted from when it entered that queue.
	MaxQueueAge = 350 * time.Millisecond
	// FrameDeadline aborts a P-frame that could not be handed to the
	// congestion controller in time.
	FrameDeadline = 500 * time.Millisecond
	// KeyframeDeadline is the same bound for keyframes. A 360p keyframe of
	// 12 kB needs about 0.9 s on a 200 kbit/s path that also carries audio,
	// so the P-frame bound would cancel every keyframe and leave such a
	// viewer with a black picture.
	KeyframeDeadline = 2 * time.Second
	// GOPCacheBytes bounds the cached GOPs of one room (both layers).
	GOPCacheBytes = 1 << 20
	// PLIWindow merges the keyframe requests of all viewers.
	PLIWindow = 1500 * time.Millisecond
	// ChatPerSecond bounds chat messages and reactions per sender.
	ChatPerSecond = 5

	// Simulcast (*): leave the high layer when more than DowngradeLoss of
	// the frames were dropped or the queue delay stayed above
	// DowngradeDelay for DowngradeAfter; return after UpgradeAfter without
	// a drop. Each return that fails within UpgradeProbation doubles the
	// wait up to UpgradeAfterMax, otherwise a viewer whose path sits
	// between the two layers would freeze every ten seconds.
	DowngradeLoss    = 0.15
	DowngradeDelay   = 200 * time.Millisecond
	DowngradeAfter   = 3 * time.Second
	UpgradeAfter     = 10 * time.Second
	UpgradeAfterMax  = 160 * time.Second
	UpgradeProbation = 15 * time.Second

	// Upload adaptation of the streamer (*).
	UploadBacklog      = 400 * time.Millisecond
	UploadRecoverAfter = 15 * time.Second
)

// UploadBitrates are the steps of the streamer's 720p encoder, best first.
var UploadBitrates = []int{2_000_000, 1_000_000, 500_000}

// Session life cycle.
const (
	// GraceWindow keeps the room of a streamer that lost its connection.
	GraceWindow = 15 * time.Second
	// HostSilence is how long the relay waits for any packet of the
	// streamer before it calls the stream paused. It must be shorter than
	// the QUIC idle timeout, which only then would report the loss.
	HostSilence = 6 * time.Second
	// PingPeriod is the interval of the ping on stream 0.
	PingPeriod = 2 * time.Second
	// JoinTimeout bounds the time from admission to ready_media, so that a
	// client with a wrong code cannot hold a viewer slot.
	JoinTimeout = 15 * time.Second
	// StatsPeriod is the interval of viewer_stats.
	StatsPeriod = time.Second
	// HostStallTimeout: a streamer that has heard nothing from the relay for
	// this long (no pong, no viewer_stats, which come every StatsPeriod)
	// gives up the connection and resumes the room on a new one, instead of
	// waiting for the QUIC idle timeout. A short outage otherwise ended on a
	// connection whose retransmission timer had backed off for seconds.
	HostStallTimeout = 3 * time.Second
	// ResumeDialStep bounds the first dial of a resume attempt; each attempt
	// gets one more step, up to ResumeDialMax. Short dials notice a network
	// that came back without waiting for a backed-off handshake timer.
	ResumeDialStep = 1500 * time.Millisecond
	ResumeDialMax  = 5 * time.Second
	// JoinDialTimeout bounds the dial of a new streamer or viewer.
	JoinDialTimeout = 15 * time.Second

	// Defaults of --max-viewers-per-room and --live-max-join-rate.
	DefaultMaxViewersPerRoom = 1000
	DefaultMaxJoinRate       = 30
	// DefaultMaxRooms bounds the live rooms of one relay.
	DefaultMaxRooms = 128
)

// Jitter window (*): clamp(1.25*RTT+20ms, 40ms, 300ms). One lost packet is
// repaired after about 9/8 RTT (RFC 9002 §6.1.2), so the window covers one
// retransmission on a path of up to 224 ms RTT.
const (
	JitterMin = 40 * time.Millisecond
	JitterMax = 300 * time.Millisecond
)

// JitterWindow is the reorder and playout window for a round-trip time.
func JitterWindow(rtt time.Duration) time.Duration {
	return min(max(rtt*5/4+20*time.Millisecond, JitterMin), JitterMax)
}
