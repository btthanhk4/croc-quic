package livestream

import (
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"fmt"
)

// WireVersion is the first byte of every binary packet.
const WireVersion = 0x02

// Packet types.
const (
	TypeVideo = 0x01
	TypeAudio = 0x02
	TypeChat  = 0x03
	// TypeState (0x05) is reserved; version 1 uses the stream_state message.
	TypeState = 0x05
)

// Track identifiers.
const (
	TrackAudio = 0 // Opus, datagrams
	TrackHigh  = 1 // H.264 720p
	TrackLow   = 2 // H.264 360p
	TrackChat  = 3 // chat and reactions, stream 0
)

// Header flags. FlagSAuth is reserved and must be zero in version 1.
const (
	FlagKey   = 1 << 0
	FlagDrop  = 1 << 1
	FlagSAuth = 1 << 2
)

// Sizes of the packet parts in bytes.
const (
	StreamHeaderSize   = 32
	DatagramHeaderSize = 24
	NonceSize          = 12
	TagSize            = 16
	SignatureSize      = ed25519.SignatureSize
	PublicKeySize      = ed25519.PublicKeySize
	TicketSize         = ed25519.SignatureSize

	VideoOverhead = StreamHeaderSize + NonceSize + TagSize + SignatureSize   // 124
	AudioOverhead = DatagramHeaderSize + NonceSize + TagSize + SignatureSize // 116
	ChatOverhead  = StreamHeaderSize + PublicKeySize + TicketSize + NonceSize + TagSize + SignatureSize

	// MaxAudioPayload is the largest Opus packet that fits a datagram.
	MaxAudioPayload = MaxDatagramSize - AudioOverhead // 1084
)

// Errors of the packet codec. A receiver drops the packet on any of them.
var (
	ErrMalformed = errors.New("malformed live packet")
	ErrNonce     = errors.New("live packet nonce does not match its header")
	ErrSignature = errors.New("live packet signature is invalid")
	ErrDecrypt   = errors.New("live packet failed authentication")
)

// Header is the clear part of a packet. Audio datagrams carry neither GroupID
// nor PayloadLen.
type Header struct {
	Type       uint8
	Track      uint8
	Flags      uint8
	Epoch      uint32
	Group      uint32
	Seq        uint64
	TsMs       uint32
	Sender     uint32
	PayloadLen uint32 // length of ciphertext and tag
}

// Key reports whether the packet is a keyframe.
func (h Header) Key() bool { return h.Flags&FlagKey != 0 }

func appendStreamHeader(b []byte, h Header) []byte {
	b = append(b, WireVersion, h.Type, h.Track, h.Flags)
	b = binary.BigEndian.AppendUint32(b, h.Epoch)
	b = binary.BigEndian.AppendUint32(b, h.Group)
	b = binary.BigEndian.AppendUint64(b, h.Seq)
	b = binary.BigEndian.AppendUint32(b, h.TsMs)
	b = binary.BigEndian.AppendUint32(b, h.Sender)
	return binary.BigEndian.AppendUint32(b, h.PayloadLen)
}

func appendDatagramHeader(b []byte, h Header) []byte {
	b = append(b, WireVersion, h.Type, h.Track, h.Flags)
	b = binary.BigEndian.AppendUint32(b, h.Epoch)
	b = binary.BigEndian.AppendUint64(b, h.Seq)
	b = binary.BigEndian.AppendUint32(b, h.TsMs)
	return binary.BigEndian.AppendUint32(b, h.Sender)
}

// ParseVideoHeader checks the clear part of a video packet. The relay uses
// it to route a frame it cannot decrypt.
func ParseVideoHeader(packet []byte) (Header, error) {
	h, err := parseStreamHeader(packet)
	if err != nil {
		return Header{}, err
	}
	if h.Type != TypeVideo || (h.Track != TrackHigh && h.Track != TrackLow) ||
		h.Flags&^(FlagKey|FlagDrop) != 0 || h.Sender != 0 || h.Seq == 0 {
		return Header{}, fmt.Errorf("%w: not a video header", ErrMalformed)
	}
	if len(packet) > MaxFrameSize || len(packet) != StreamHeaderSize+NonceSize+int(h.PayloadLen)+SignatureSize {
		return Header{}, fmt.Errorf("%w: video packet of %d bytes declares a payload of %d", ErrMalformed, len(packet), h.PayloadLen)
	}
	return h, nil
}

func parseStreamHeader(b []byte) (Header, error) {
	if len(b) < StreamHeaderSize+NonceSize+TagSize+SignatureSize {
		return Header{}, fmt.Errorf("%w: %d bytes", ErrMalformed, len(b))
	}
	if b[0] != WireVersion {
		return Header{}, fmt.Errorf("%w: version %#02x", ErrMalformed, b[0])
	}
	h := Header{
		Type: b[1], Track: b[2], Flags: b[3],
		Epoch:      binary.BigEndian.Uint32(b[4:]),
		Group:      binary.BigEndian.Uint32(b[8:]),
		Seq:        binary.BigEndian.Uint64(b[12:]),
		TsMs:       binary.BigEndian.Uint32(b[20:]),
		Sender:     binary.BigEndian.Uint32(b[24:]),
		PayloadLen: binary.BigEndian.Uint32(b[28:]),
	}
	if h.PayloadLen < TagSize || h.PayloadLen > MaxFrameSize {
		return Header{}, fmt.Errorf("%w: payload length %d", ErrMalformed, h.PayloadLen)
	}
	return h, nil
}

// ParseAudioHeader checks the clear part of an audio datagram.
func ParseAudioHeader(packet []byte) (Header, error) {
	if len(packet) < AudioOverhead || len(packet) > MaxDatagramSize {
		return Header{}, fmt.Errorf("%w: audio datagram of %d bytes", ErrMalformed, len(packet))
	}
	h := Header{
		Type: packet[1], Track: packet[2], Flags: packet[3],
		Epoch:  binary.BigEndian.Uint32(packet[4:]),
		Seq:    binary.BigEndian.Uint64(packet[8:]),
		TsMs:   binary.BigEndian.Uint32(packet[16:]),
		Sender: binary.BigEndian.Uint32(packet[20:]),
	}
	h.PayloadLen = uint32(len(packet) - DatagramHeaderSize - NonceSize - SignatureSize)
	if packet[0] != WireVersion || h.Type != TypeAudio || h.Track != TrackAudio || h.Flags != 0 || h.Sender != 0 || h.Seq == 0 {
		return Header{}, fmt.Errorf("%w: not an audio header", ErrMalformed)
	}
	return h, nil
}

// appendNonce appends the 96-bit nonce: a 32-bit prefix (the epoch, or the
// viewer ID for chat) and the 64-bit sequence number of the track. Every
// track has a key of its own, so a (key, nonce) pair never repeats.
func appendNonce(b []byte, prefix uint32, seq uint64) []byte {
	b = binary.BigEndian.AppendUint32(b, prefix)
	return binary.BigEndian.AppendUint64(b, seq)
}

func checkNonce(wire []byte, prefix uint32, seq uint64) error {
	var want [NonceSize]byte
	appendNonce(want[:0], prefix, seq)
	if subtle.ConstantTimeCompare(wire, want[:]) != 1 {
		return ErrNonce
	}
	return nil
}

// seal appends nonce, ciphertext, tag and signature to packet, which holds
// the clear part that becomes the associated data.
func seal(packet []byte, prefix uint32, seq uint64, aead cipher.AEAD, sign ed25519.PrivateKey, plain []byte) []byte {
	clear := len(packet)
	packet = appendNonce(packet, prefix, seq)
	nonce := packet[clear:]
	packet = aead.Seal(packet, nonce, plain, packet[:clear])
	return append(packet, ed25519.Sign(sign, packet)...)
}

// open checks the nonce, then the signature, then decrypts. clear is the
// length of the associated data in front of the nonce.
func open(packet []byte, clear int, prefix uint32, seq uint64, aead cipher.AEAD, verify ed25519.PublicKey) ([]byte, error) {
	nonce := packet[clear : clear+NonceSize]
	if err := checkNonce(nonce, prefix, seq); err != nil {
		return nil, err
	}
	signed := packet[:len(packet)-SignatureSize]
	if !ed25519.Verify(verify, signed, packet[len(signed):]) {
		return nil, ErrSignature
	}
	plain, err := aead.Open(nil, nonce, signed[clear+NonceSize:], packet[:clear])
	if err != nil {
		return nil, ErrDecrypt
	}
	return plain, nil
}

// SealVideo encrypts and signs one encoded video frame. Type, Sender and
// PayloadLen of h are set here.
func SealVideo(h Header, aead cipher.AEAD, sign ed25519.PrivateKey, frame []byte) ([]byte, error) {
	if len(frame) == 0 || len(frame) > MaxFrameSize-VideoOverhead {
		return nil, fmt.Errorf("video frame of %d bytes is outside the limit", len(frame))
	}
	h.Type, h.Sender, h.PayloadLen = TypeVideo, 0, uint32(len(frame)+TagSize)
	packet := appendStreamHeader(make([]byte, 0, len(frame)+VideoOverhead), h)
	return seal(packet, h.Epoch, h.Seq, aead, sign, frame), nil
}

// OpenVideo authenticates and decrypts a video packet.
func OpenVideo(packet []byte, aead cipher.AEAD, verify ed25519.PublicKey) (Header, []byte, error) {
	h, err := ParseVideoHeader(packet)
	if err != nil {
		return Header{}, nil, err
	}
	plain, err := open(packet, StreamHeaderSize, h.Epoch, h.Seq, aead, verify)
	return h, plain, err
}

// SealAudio encrypts and signs one Opus packet.
func SealAudio(h Header, aead cipher.AEAD, sign ed25519.PrivateKey, opus []byte) ([]byte, error) {
	if len(opus) == 0 || len(opus) > MaxAudioPayload {
		return nil, fmt.Errorf("audio packet of %d bytes is outside the limit of %d", len(opus), MaxAudioPayload)
	}
	h.Type, h.Track, h.Flags, h.Sender = TypeAudio, TrackAudio, 0, 0
	packet := appendDatagramHeader(make([]byte, 0, len(opus)+AudioOverhead), h)
	return seal(packet, h.Epoch, h.Seq, aead, sign, opus), nil
}

// OpenAudio authenticates and decrypts an audio datagram.
func OpenAudio(packet []byte, aead cipher.AEAD, verify ed25519.PublicKey) (Header, []byte, error) {
	h, err := ParseAudioHeader(packet)
	if err != nil {
		return Header{}, nil, err
	}
	plain, err := open(packet, DatagramHeaderSize, h.Epoch, h.Seq, aead, verify)
	return h, plain, err
}

// ChatPacket is the clear part of a chat frame: who wrote it, and the
// streamer's proof that this key belongs to an admitted viewer.
type ChatPacket struct {
	Header Header // Sender is the viewer ID, Seq the sender's chat counter
	Pub    ed25519.PublicKey
	Ticket []byte
}

const chatClear = StreamHeaderSize + PublicKeySize + TicketSize

// SealChat encrypts plain with the sender's chat key and signs the frame with
// the sender's own key.
func SealChat(c ChatPacket, aead cipher.AEAD, sign ed25519.PrivateKey, plain []byte) ([]byte, error) {
	if len(c.Pub) != PublicKeySize || len(c.Ticket) != TicketSize {
		return nil, fmt.Errorf("%w: chat key or ticket size", ErrMalformed)
	}
	if len(plain) == 0 || len(plain)+ChatOverhead > MaxControlFrame {
		return nil, fmt.Errorf("chat message of %d bytes is outside the limit", len(plain))
	}
	h := c.Header
	h.Type, h.Track, h.Flags, h.Group, h.TsMs = TypeChat, TrackChat, 0, 0, 0
	h.PayloadLen = uint32(len(plain) + TagSize)
	packet := appendStreamHeader(make([]byte, 0, len(plain)+ChatOverhead), h)
	packet = append(packet, c.Pub...)
	packet = append(packet, c.Ticket...)
	return seal(packet, h.Sender, h.Seq, aead, sign, plain), nil
}

// ParseChat reads the clear part of a chat frame, from which the receiver
// derives the sender's chat key. It verifies nothing.
func ParseChat(packet []byte) (ChatPacket, error) {
	if len(packet) < ChatOverhead || len(packet) > MaxControlFrame {
		return ChatPacket{}, fmt.Errorf("%w: chat frame of %d bytes", ErrMalformed, len(packet))
	}
	h, err := parseStreamHeader(packet)
	if err != nil {
		return ChatPacket{}, err
	}
	if h.Type != TypeChat || h.Track != TrackChat || h.Flags != 0 || h.Group != 0 || h.TsMs != 0 || h.Seq == 0 ||
		len(packet) != chatClear+NonceSize+int(h.PayloadLen)+SignatureSize {
		return ChatPacket{}, fmt.Errorf("%w: not a chat frame", ErrMalformed)
	}
	return ChatPacket{
		Header: h,
		Pub:    ed25519.PublicKey(packet[StreamHeaderSize : StreamHeaderSize+PublicKeySize]),
		Ticket: packet[StreamHeaderSize+PublicKeySize : chatClear],
	}, nil
}

// VerifyChat checks the streamer's ticket and the sender's signature of a
// chat frame. The relay can do this too: neither needs a secret.
func VerifyChat(packet []byte, c ChatPacket, streamer ed25519.PublicKey, session SessionID) error {
	if !VerifyTicket(streamer, c.Ticket, session, c.Header.Epoch, c.Header.Sender, c.Pub) {
		return fmt.Errorf("%w: chat ticket", ErrSignature)
	}
	signed := packet[:len(packet)-SignatureSize]
	if !ed25519.Verify(c.Pub, signed, packet[len(signed):]) {
		return ErrSignature
	}
	return nil
}

// OpenChat verifies (ticket, signature, nonce) and decrypts a chat frame.
func OpenChat(packet []byte, c ChatPacket, aead cipher.AEAD, streamer ed25519.PublicKey, session SessionID) ([]byte, error) {
	if !VerifyTicket(streamer, c.Ticket, session, c.Header.Epoch, c.Header.Sender, c.Pub) {
		return nil, fmt.Errorf("%w: chat ticket", ErrSignature)
	}
	return open(packet, chatClear, c.Header.Sender, c.Header.Seq, aead, c.Pub)
}
