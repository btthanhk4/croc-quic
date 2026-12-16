package livestream

import (
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/schollz/croc/v11/src/crypt"
)

// KeySize is the size of every symmetric key.
const KeySize = 32

// SessionID identifies one broadcast for its whole life. It salts every key
// derivation; the RoomID only finds the room at the relay.
type SessionID [16]byte

// String returns the hex form used as room_id in control messages.
func (s SessionID) String() string { return hex.EncodeToString(s[:]) }

// ParseSessionID reads the hex form.
func ParseSessionID(value string) (SessionID, error) {
	var s SessionID
	raw, err := hex.DecodeString(value)
	if err != nil || len(raw) != len(s) {
		return SessionID{}, fmt.Errorf("invalid session ID %q", value)
	}
	copy(s[:], raw)
	return s, nil
}

func newSessionID() (s SessionID) {
	_, _ = rand.Read(s[:])
	return s
}

func newKey() []byte {
	key := make([]byte, KeySize)
	_, _ = rand.Read(key)
	return key
}

func epochSalt(session SessionID, epoch uint32) []byte {
	return binary.BigEndian.AppendUint32(append(make([]byte, 0, 20), session[:]...), epoch)
}

func deriveKey(secret, salt []byte, info string) []byte {
	key, err := hkdf.Key(sha256.New, secret, salt, info, KeySize)
	if err != nil { // only for key lengths above 255 hashes
		panic(err)
	}
	return key
}

// TrackKey derives the key of one track. Separate keys let every track count
// its own nonces from 1.
func TrackKey(media []byte, session SessionID, epoch uint32, track uint8) []byte {
	return deriveKey(media, epochSalt(session, epoch), "croc-live-track:"+string([]byte{track}))
}

// ChatKey derives the key one sender uses for chat.
func ChatKey(room []byte, session SessionID, epoch uint32, sender ed25519.PublicKey) []byte {
	return deriveKey(room, epochSalt(session, epoch), string(sender))
}

// WrapKey turns the SPAKE2 session key shared by the streamer and one viewer
// into the key that wraps the session secrets for that viewer.
func WrapKey(pakeKey []byte) []byte { return deriveKey(pakeKey, nil, "croc-live-wrap") }

// Pin is the part of the invite code that names the streamer's public key:
// the first 16 hex digits of its SHA-256.
func Pin(streamer ed25519.PublicKey) string {
	digest := sha256.Sum256(streamer)
	return hex.EncodeToString(digest[:8])
}

// Secrets are what a viewer needs to take part in an epoch.
type Secrets struct {
	MediaKey       []byte `json:"media_key_b64"`
	ChatRoomKey    []byte `json:"chat_room_key_b64"`
	ChatTicket     []byte `json:"chat_ticket_b64"`
	StreamOriginMs int64  `json:"stream_origin_ms,omitempty"`
	Layers         []int  `json:"layers,omitempty"`
}

// wrapAAD binds wrapped secrets to the session, the viewer and the epoch. The
// viewer's public key is included so that a relay that replaces the key in
// join_req only makes the unwrapping fail.
func wrapAAD(session SessionID, viewer uint32, epoch uint32, pub ed25519.PublicKey) []byte {
	aad := append(make([]byte, 0, 24+PublicKeySize), session[:]...)
	aad = binary.BigEndian.AppendUint32(aad, viewer)
	aad = binary.BigEndian.AppendUint32(aad, epoch)
	return append(aad, pub...)
}

// WrapSecrets encrypts secrets for one viewer.
func WrapSecrets(wrapKey []byte, s Secrets, session SessionID, viewer, epoch uint32, pub ed25519.PublicKey) (nonce, sealed []byte, err error) {
	plain, err := json.Marshal(s)
	if err != nil {
		return nil, nil, err
	}
	aead, err := crypt.NewAESGCM(wrapKey)
	if err != nil {
		return nil, nil, err
	}
	nonce = make([]byte, NonceSize)
	if _, err = rand.Read(nonce); err != nil {
		return nil, nil, err
	}
	return nonce, aead.Seal(nil, nonce, plain, wrapAAD(session, viewer, epoch, pub)), nil
}

var errUnwrap = errors.New("cannot open the session secrets (wrong code?)")

// UnwrapSecrets is the viewer's side of WrapSecrets. It fails when the code's
// password was wrong, because the SPAKE2 keys then differ.
func UnwrapSecrets(wrapKey, nonce, sealed []byte, session SessionID, viewer, epoch uint32, pub ed25519.PublicKey) (Secrets, error) {
	aead, err := crypt.NewAESGCM(wrapKey)
	if err != nil {
		return Secrets{}, err
	}
	if len(nonce) != NonceSize {
		return Secrets{}, errUnwrap
	}
	plain, err := aead.Open(nil, nonce, sealed, wrapAAD(session, viewer, epoch, pub))
	if err != nil {
		return Secrets{}, errUnwrap
	}
	var s Secrets
	if err := json.Unmarshal(plain, &s); err != nil {
		return Secrets{}, fmt.Errorf("session secrets: %w", err)
	}
	if len(s.MediaKey) != KeySize || len(s.ChatRoomKey) != KeySize || len(s.ChatTicket) != TicketSize {
		return Secrets{}, errors.New("session secrets have the wrong size")
	}
	return s, nil
}

func ticketMessage(session SessionID, epoch, viewer uint32, pub ed25519.PublicKey) []byte {
	m := append([]byte("croc-live-chat-ticket-v1"), session[:]...)
	m = binary.BigEndian.AppendUint32(m, epoch)
	m = binary.BigEndian.AppendUint32(m, viewer)
	return append(m, pub...)
}

// SignTicket is the streamer's statement that pub is viewer in epoch.
func SignTicket(streamer ed25519.PrivateKey, session SessionID, epoch, viewer uint32, pub ed25519.PublicKey) []byte {
	return ed25519.Sign(streamer, ticketMessage(session, epoch, viewer, pub))
}

// VerifyTicket checks a chat ticket.
func VerifyTicket(streamer ed25519.PublicKey, ticket []byte, session SessionID, epoch, viewer uint32, pub ed25519.PublicKey) bool {
	return len(ticket) == TicketSize && ed25519.Verify(streamer, ticketMessage(session, epoch, viewer, pub), ticket)
}

// epochKeys holds the ciphers of one epoch.
type epochKeys struct {
	epoch    uint32
	media    []byte
	chatRoom []byte
	tracks   [3]cipher.AEAD
}

func newEpochKeys(session SessionID, epoch uint32, media, chatRoom []byte) (*epochKeys, error) {
	k := &epochKeys{epoch: epoch, media: media, chatRoom: chatRoom}
	for track := range k.tracks {
		aead, err := crypt.NewAESGCM(TrackKey(media, session, epoch, uint8(track)))
		if err != nil {
			return nil, err
		}
		k.tracks[track] = aead
	}
	return k, nil
}

func (k *epochKeys) chat(session SessionID, sender ed25519.PublicKey) (cipher.AEAD, error) {
	return crypt.NewAESGCM(ChatKey(k.chatRoom, session, k.epoch, sender))
}
