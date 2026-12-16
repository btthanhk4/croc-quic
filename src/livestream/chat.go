package livestream

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// Kinds of chat messages.
const (
	ChatText     = "chat"
	ChatReaction = "reaction"
)

// Reactions are the emoji a viewer may send.
var Reactions = []string{"❤️", "🔥", "👏", "🎉"}

// ChatMessage is the plaintext of a chat frame.
type ChatMessage struct {
	Kind  string `json:"kind"`
	Text  string `json:"text,omitempty"`
	Emoji string `json:"emoji,omitempty"`
	TsMs  int64  `json:"ts_ms"`
}

// Validate checks the limits that both the sender and every receiver apply.
func (m ChatMessage) Validate() error {
	switch m.Kind {
	case ChatText:
		if strings.TrimSpace(m.Text) == "" || len(m.Text) > MaxChatText || !utf8.ValidString(m.Text) || m.Emoji != "" {
			return fmt.Errorf("chat text must be 1 to %d bytes of UTF-8", MaxChatText)
		}
	case ChatReaction:
		if !slices.Contains(Reactions, m.Emoji) || m.Text != "" {
			return fmt.Errorf("unknown reaction %q", m.Emoji)
		}
	default:
		return fmt.Errorf("unknown chat kind %q", m.Kind)
	}
	return nil
}

func decodeChat(plain []byte) (ChatMessage, error) {
	var m ChatMessage
	if err := json.Unmarshal(plain, &m); err != nil {
		return ChatMessage{}, fmt.Errorf("%w: chat body: %v", ErrMalformed, err)
	}
	return m, m.Validate()
}
