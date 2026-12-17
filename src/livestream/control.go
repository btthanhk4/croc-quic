package livestream

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// Control operations on stream 0. ping and pong are one entry of the 16 in
// the specification.
const (
	OpCreateRoom   = "create_room"
	OpChallenge    = "challenge"
	OpResumeRoom   = "resume_room"
	OpJoined       = "joined"
	OpJoinReq      = "join_req"
	OpJoinEarly    = "join_early"
	OpJoinFor      = "join_for"
	OpJoinWelcome  = "join_welcome"
	OpReadyMedia   = "ready_media"
	OpViewerStats  = "viewer_stats"
	OpViewerLeft   = "viewer_left"
	OpPLI          = "pli_req"
	OpKickViewer   = "kick_viewer"
	OpRekey        = "rekey"
	OpRotateInvite = "rotate_invite"
	OpPing         = "ping"
	OpPong         = "pong"
	OpStreamState  = "stream_state"
	OpError        = "error"
)

// States of stream_state.
const (
	StateLive           = "live"
	StatePaused         = "paused"
	StateSourceSwitched = "source_switched"
	StateEnd            = "end_live"
)

// Base is in the body of every control message. RoomID is the hex SessionID.
// MsgSeq grows strictly per sender for the whole session: neither a new epoch
// nor resume_room resets it.
type Base struct {
	RoomID string `json:"room_id"`
	Epoch  uint32 `json:"epoch"`
	MsgSeq uint64 `json:"msg_seq"`
}

func (b *Base) base() *Base { return b }

// controlBody is implemented by every body through its embedded Base.
type controlBody interface{ base() *Base }

// CreateRoom opens a room (streamer, signed).
type CreateRoom struct {
	Base
	StreamerPub []byte `json:"s_pub_b64"`
	// ReconnectSecretHash is the hex SHA-256 of the secret that
	// resume_room reveals.
	ReconnectSecretHash string `json:"reconnect_secret_hash"`
	// JoinFor: the streamer answers join_for.
	JoinFor bool `json:"join_for,omitempty"`
}

// Challenge asks a returning streamer for a fresh signature (relay).
type Challenge struct {
	Base
	Nonce []byte `json:"challenge_nonce_b64"`
}

// ResumeRoom answers a challenge (streamer, signed).
type ResumeRoom struct {
	Base
	ReconnectSecret string `json:"reconnect_secret"`
	Nonce           []byte `json:"challenge_nonce_b64"`
	JoinFor         bool   `json:"join_for,omitempty"` // as in create_room
}

// Joined gives a viewer its ID. The relay also sends it to the streamer, with
// ViewerID 0, to confirm create_room, resume_room and rotate_invite.
type Joined struct {
	Base
	ViewerID  uint32 `json:"viewer_id"`
	SessionID string `json:"session_id"`
	// Early tells a viewer that its join_early, which crosses this message,
	// is forwarded to the streamer. Without it the viewer sends join_req.
	Early bool `json:"early,omitempty"`
}

// JoinReq asks the streamer for the session keys (viewer, signed with the key
// it announces).
type JoinReq struct {
	Base
	ViewerID  uint32 `json:"viewer_id"`
	ViewerPub []byte `json:"viewer_pub_b64"`
	PakeA     []byte `json:"pake_a_b64"`
}

// JoinEarly is join_req and ready_media in one message, sent together with the
// relay admission: it saves the viewer two round trips to the relay. The
// viewer knows neither its ID nor the SessionID yet, so RoomID is the RoomID of
// the invite code here. (Viewer, signed with the key it announces.)
type JoinEarly struct {
	Base
	ViewerPub        []byte `json:"viewer_pub_b64"`
	PakeA            []byte `json:"pake_a_b64"`
	SupportsDatagram bool   `json:"supports_datagram"`
	PreferredLayer   uint8  `json:"preferred_layer"`
}

// JoinFor forwards a join_early, as the viewer signed it, with the ID that the
// relay gave the viewer (relay).
type JoinFor struct {
	Base
	ViewerID uint32 `json:"viewer_id"`
	Request  []byte `json:"request_b64"`
}

// JoinWelcome carries the wrapped secrets to one viewer (streamer, signed).
type JoinWelcome struct {
	Base
	Target      uint32 `json:"target_viewer_id"`
	StreamerPub []byte `json:"s_pub_b64"`
	PakeB       []byte `json:"pake_b_b64"`
	Nonce       []byte `json:"nonce_b64"`
	EncSecrets  []byte `json:"enc_secrets_b64"`
}

// ReadyMedia starts the media flow (viewer, signed). Sent again, it only
// changes the preferred layer.
type ReadyMedia struct {
	Base
	ViewerID         uint32 `json:"viewer_id"`
	SupportsDatagram bool   `json:"supports_datagram"`
	PreferredLayer   uint8  `json:"preferred_layer"`
}

// ViewerStats is the relay's report to the streamer.
type ViewerStats struct {
	Base
	ViewerCount   int              `json:"viewer_count"`
	ServerOutKbps int              `json:"server_out_kbps"`
	SlowViewers   int              `json:"slow_viewers"`
	LayerCounts   map[string]int   `json:"layer_counts"`
	ViewerLayers  map[string]uint8 `json:"viewer_layers,omitempty"`
}

// ViewerLeft tells the streamer that a viewer is gone (relay).
type ViewerLeft struct {
	Base
	ViewerID uint32 `json:"viewer_id"`
	Reason   string `json:"reason"`
}

// PLI asks for a keyframe (viewer, signed). The relay merges the requests and
// forwards one; ViewerID tells the streamer which key signed it.
type PLI struct {
	Base
	ViewerID    uint32 `json:"viewer_id"`
	BrokenGroup uint32 `json:"broken_group_id"`
	Track       uint8  `json:"track_id"`
}

// KickViewer removes a viewer (streamer, signed).
type KickViewer struct {
	Base
	Target uint32 `json:"target_viewer_id"`
}

// Rekey carries the secrets of a new epoch to one viewer (streamer, signed).
type Rekey struct {
	Base
	Target     uint32 `json:"target_viewer_id"`
	Nonce      []byte `json:"nonce_b64"`
	EncNewKeys []byte `json:"enc_new_keys_b64"`
}

// RotateInvite moves the room to a new RoomID (streamer, signed).
type RotateInvite struct {
	Base
	NewRoomID string `json:"new_room_id"`
}

// Ping measures the round trip. The relay's pong repeats TsMs and adds the
// streamer's own round-trip time, so that a viewer can size its jitter window
// for the worse of the two legs.
type Ping struct {
	Base
	TsMs      int64 `json:"ts_ms"`
	HostRTTMs int   `json:"host_rtt_ms,omitempty"`
}

// StreamState announces the state of the broadcast. The streamer signs it;
// the relay may send it unsigned only with state "paused", when it has lost
// the streamer.
type StreamState struct {
	Base
	State  string `json:"state"`
	Reason string `json:"reason,omitempty"`
}

// ErrorBody reports a failure with one of the seven codes of quictransport.
// Target is set when the streamer rejects one viewer.
type ErrorBody struct {
	Base
	Code   int    `json:"code"`
	Reason string `json:"reason"`
	Target uint32 `json:"target_viewer_id,omitempty"`
}

// envelope is the JSON form of every control message.
type envelope struct {
	Op   string `json:"op"`
	Body string `json:"body_b64"`
	Sig  string `json:"sig_b64"`
}

// Control is a decoded control message whose signature was not checked yet.
type Control struct {
	Op   string
	Body []byte // raw JSON, exactly as signed
	Sig  []byte // empty when unsigned
}

func signedControl(op string, body []byte) []byte {
	m := append([]byte("croc-live-ctl-v1"), op...)
	m = append(m, 0)
	return append(m, body...)
}

// EncodeControl builds the envelope of body. A nil key leaves it unsigned.
func EncodeControl(op string, body any, key ed25519.PrivateKey) ([]byte, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	e := envelope{Op: op, Body: base64.StdEncoding.EncodeToString(raw)}
	if key != nil {
		e.Sig = base64.StdEncoding.EncodeToString(ed25519.Sign(key, signedControl(op, raw)))
	}
	frame, err := json.Marshal(e)
	if err != nil {
		return nil, err
	}
	if len(frame) > MaxControlFrame {
		return nil, fmt.Errorf("control message %s of %d bytes is too large", op, len(frame))
	}
	return frame, nil
}

// DecodeControl parses an envelope. It does not verify the signature.
func DecodeControl(frame []byte) (Control, error) {
	var e envelope
	if err := json.Unmarshal(frame, &e); err != nil {
		return Control{}, fmt.Errorf("%w: control envelope: %v", ErrMalformed, err)
	}
	body, err := base64.StdEncoding.Strict().DecodeString(e.Body)
	if err != nil {
		return Control{}, fmt.Errorf("%w: control body: %v", ErrMalformed, err)
	}
	sig, err := base64.StdEncoding.Strict().DecodeString(e.Sig)
	if err != nil || (len(sig) != 0 && len(sig) != SignatureSize) {
		return Control{}, fmt.Errorf("%w: control signature encoding", ErrMalformed)
	}
	return Control{Op: e.Op, Body: body, Sig: sig}, nil
}

// Verify checks the signature of the message against key.
func (c Control) Verify(key ed25519.PublicKey) error {
	if len(key) != PublicKeySize || len(c.Sig) != SignatureSize || !ed25519.Verify(key, signedControl(c.Op, c.Body), c.Sig) {
		return fmt.Errorf("%w: control message %s", ErrSignature, c.Op)
	}
	return nil
}

// Into decodes the body and checks that it belongs to session. A zero session
// skips that check (the relay learns the session from create_room).
func (c Control) Into(body controlBody, session SessionID) error {
	if err := json.Unmarshal(c.Body, body); err != nil {
		return fmt.Errorf("%w: body of %s: %v", ErrMalformed, c.Op, err)
	}
	if session != (SessionID{}) && body.base().RoomID != session.String() {
		return fmt.Errorf("%w: %s names another session", ErrMalformed, c.Op)
	}
	if body.base().MsgSeq == 0 {
		return fmt.Errorf("%w: %s has no msg_seq", ErrMalformed, c.Op)
	}
	return nil
}

// ErrReplay is returned for a msg_seq that does not grow.
var ErrReplay = errors.New("control message replayed or out of order")

// seqGuard accepts strictly increasing sequence numbers from one sender.
type seqGuard struct{ last uint64 }

func (g *seqGuard) accept(seq uint64) error {
	if seq <= g.last {
		return fmt.Errorf("%w: msg_seq %d after %d", ErrReplay, seq, g.last)
	}
	g.last = seq
	return nil
}

// isChatFrame tells the two kinds of stream 0 payload apart by their first
// byte: '{' starts JSON, the wire version starts a binary chat frame.
func isChatFrame(payload []byte) bool { return len(payload) > 0 && payload[0] == WireVersion }

func writeFrame(w io.Writer, payload []byte) error {
	if len(payload) == 0 || len(payload) > MaxControlFrame {
		return fmt.Errorf("control frame of %d bytes is outside the limit", len(payload))
	}
	frame := binary.BigEndian.AppendUint32(make([]byte, 0, 4+len(payload)), uint32(len(payload)))
	_, err := w.Write(append(frame, payload...))
	return err
}

func readFrame(r io.Reader) ([]byte, error) {
	var header [4]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return nil, err
	}
	size := binary.BigEndian.Uint32(header[:])
	if size == 0 || size > MaxControlFrame {
		return nil, fmt.Errorf("%w: control frame of %d bytes", ErrMalformed, size)
	}
	payload := make([]byte, size)
	if _, err := io.ReadFull(r, payload); err != nil {
		return nil, err
	}
	return payload, nil
}
