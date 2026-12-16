package livestream

import (
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

var errChatRate = fmt.Errorf("at most %d chat messages or reactions per second", ChatPerSecond)

// sealChat builds the chat frame of sender with its next counter.
func sealChat(m ChatMessage, session SessionID, keys *epochKeys, private ed25519.PrivateKey, public ed25519.PublicKey,
	ticket []byte, sender uint32, seq uint64) ([]byte, error) {
	if m.TsMs == 0 {
		m.TsMs = time.Now().UnixMilli()
	}
	plain, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	aead, err := keys.chat(session, public)
	if err != nil {
		return nil, err
	}
	return SealChat(ChatPacket{Header: Header{Epoch: keys.epoch, Seq: seq, Sender: sender}, Pub: public, Ticket: ticket},
		aead, private, plain)
}

// openChat verifies and decrypts a chat frame. seen holds the highest counter
// of every sender and makes a replayed frame fail.
func openChat(payload []byte, session SessionID, streamer ed25519.PublicKey, keys *epochKeys, seen map[uint32]uint64) (ChatEvent, error) {
	c, err := ParseChat(payload)
	if err != nil {
		return ChatEvent{}, err
	}
	if c.Header.Epoch != keys.epoch {
		return ChatEvent{}, errors.New("chat frame of another epoch")
	}
	if c.Header.Sender == 0 && !c.Pub.Equal(streamer) {
		return ChatEvent{}, fmt.Errorf("%w: chat as the streamer with another key", ErrSignature)
	}
	if c.Header.Seq <= seen[c.Header.Sender] {
		return ChatEvent{}, ErrReplay
	}
	aead, err := keys.chat(session, c.Pub)
	if err != nil {
		return ChatEvent{}, err
	}
	plain, err := OpenChat(payload, c, aead, streamer, session)
	if err != nil {
		return ChatEvent{}, err
	}
	m, err := decodeChat(plain)
	if err != nil {
		return ChatEvent{}, err
	}
	seen[c.Header.Sender] = c.Header.Seq
	return ChatEvent{SenderID: c.Header.Sender, PubShort: shortKey(c.Pub), Message: m}, nil
}
