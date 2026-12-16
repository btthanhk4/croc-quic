package livestream

import "time"

// VideoFrame is one encoded H.264 access unit (Annex B).
type VideoFrame struct {
	Track   uint8 // TrackHigh or TrackLow
	Key     bool
	Group   uint32
	Seq     uint64
	TsMs    uint32 // capture time since the stream origin
	Payload []byte
}

// AudioFrame is one 20 ms Opus packet.
type AudioFrame struct {
	Seq     uint64
	TsMs    uint32
	Payload []byte
}

// ChatEvent is a verified chat message or reaction. SenderID 0 is the
// streamer.
type ChatEvent struct {
	SenderID uint32
	PubShort string // first 8 hex digits of the sender's public key
	Message  ChatMessage
}

// ViewerInfo is one admitted viewer as the streamer sees it.
type ViewerInfo struct {
	ID       uint32 `json:"id"`
	PubShort string `json:"pub_short"`
	Layer    uint8  `json:"layer"` // 0 until it receives video
}

// HostStats is what the Studio shows.
type HostStats struct {
	ViewerCount   int
	SlowViewers   int
	ServerOutKbps int
	RTT           time.Duration
	Viewers       []ViewerInfo
}

// HostEvents are called by a Host. Nil callbacks are skipped. They run on the
// Host's own goroutines and must not block.
type HostEvents struct {
	// ForceKeyframe asks both encoders for a keyframe of the next frame.
	ForceKeyframe func()
	// Bitrate sets the target of the 720p encoder in bit/s.
	Bitrate func(highBps int)
	Chat    func(ChatEvent)
	Stats   func(HostStats)
	// State reports "live", "reconnecting" or "ended" with a reason.
	State func(state, reason string)
	// Invite reports a new invite code after RotateInvite or Kick.
	Invite func(code string)
}

// ViewerStatsEvent is what the Player shows.
type ViewerStatsEvent struct {
	RTT          time.Duration
	JitterWindow time.Duration
	ActiveLayer  uint8
	FPS          float64 // frames released to the decoder in the last second
	Received     uint64  // video frames accepted so far
	Skipped      uint64  // video frames given up (lost, late or dropped by the relay)
	Rejected     uint64  // packets that failed authentication or replay checks
}

// ViewerEvents are called by a Viewer. Video frames arrive in decoding order,
// starting with a keyframe; after a gap the next frame is again a keyframe.
type ViewerEvents struct {
	Video func(VideoFrame)
	Audio func(AudioFrame)
	Chat  func(ChatEvent)
	Stats func(ViewerStatsEvent)
	// State reports "live", "paused", "source_switched" or "ended".
	State func(state, reason string)
}
