package tcp

import (
	"bytes"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/schollz/croc/v11/src/comm"
	log "github.com/schollz/croc/v11/src/logger"
	"github.com/schollz/croc/v11/src/quictransport"
)

// Direct relay admission (croc-quic).
//
// croc v11 runs a PAKE with the relay before it sends the relay password,
// because its TCP connections were not encrypted. Every croc-quic stream is
// inside TLS 1.3 with a relay whose certificate the client has checked, so
// that PAKE only costs a round trip. A client on QUIC sends the password and
// the room in its first frame instead, and the relay answers with the banner
// and the admission in clear text inside TLS. The relay keeps accepting the
// PAKE handshake of older clients.
const (
	directAdmissionPrefix = "croc-quic-direct/1\n"
	// LegacyRelayHandshakeEnv set to 1 makes clients run the PAKE handshake
	// of croc v11, for experiments that compare the two.
	LegacyRelayHandshakeEnv = "CROC_LEGACY_RELAY_HANDSHAKE"
)

// ErrDirectAdmissionUnsupported: the relay did not answer the direct
// admission request, as a croc-quic relay older than it does. The caller can
// retry with HandshakeTCPServerLegacy on a new connection.
var ErrDirectAdmissionUnsupported = errors.New("the relay does not support direct admission")

type directAdmissionRequest struct {
	Password string `json:"password"`
	Room     string `json:"room"`
}

func encodeDirectAdmissionRequest(password, room string) ([]byte, error) {
	payload, err := json.Marshal(directAdmissionRequest{Password: password, Room: room})
	if err != nil {
		return nil, err
	}
	return append([]byte(directAdmissionPrefix), payload...), nil
}

func decodeDirectAdmissionRequest(payload []byte) (directAdmissionRequest, bool) {
	if !bytes.HasPrefix(payload, []byte(directAdmissionPrefix)) {
		return directAdmissionRequest{}, false
	}
	var request directAdmissionRequest
	err := json.Unmarshal(payload[len(directAdmissionPrefix):], &request)
	return request, err == nil && request.Room != "" && len(request.Room) <= maxHandshakeRoomSize
}

// overTLS tells whether a connection is a QUIC stream, hence inside TLS.
func overTLS(c *comm.Comm) bool {
	_, ok := c.Connection().(*quictransport.StreamConn)
	return ok
}

func useDirectAdmission(c *comm.Comm) bool {
	return overTLS(c) && os.Getenv(LegacyRelayHandshakeEnv) != "1"
}

// directHandshake is the relay side: it checks the password and answers with
// the banner, as the PAKE handshake does after its two round trips.
func (s *server) directHandshake(c *comm.Comm, request directAdmissionRequest, send func([]byte) error) (handshakeResult, error) {
	// Only a client on QUIC sends this request (useDirectAdmission), and the
	// relay of croc-quic listens on QUIC only.
	given, want := []byte(strings.TrimSpace(request.Password)), []byte(strings.TrimSpace(s.password))
	if subtle.ConstantTimeCompare(given, want) != 1 {
		if err := send([]byte(ErrBadPassword.Error())); err != nil {
			return handshakeResult{}, fmt.Errorf("send error: %w", err)
		}
		return handshakeResult{}, ErrBadPassword
	}
	banner := s.banner
	if len(banner) == 0 {
		banner = "ok"
	}
	response := banner + "|||" + c.Connection().RemoteAddr().String()
	if s.fastAdmission != nil && s.banner != "" {
		if capability, err := s.fastAdmission.issue(canonicalSource(c.Connection().RemoteAddr()), request.Room); err == nil {
			response += "|||" + capability
		}
	}
	if err := send([]byte(response)); err != nil {
		return handshakeResult{}, err
	}
	return handshakeResult{room: request.Room, plain: true}, nil
}

// handshakeDirect is the client side of direct admission.
func handshakeDirect(c *comm.Comm, password, room string) (banner, ipaddr, capability string, err error) {
	request, err := encodeDirectAdmissionRequest(password, room)
	if err != nil {
		return
	}
	log.Debug("sending direct relay admission")
	if err = c.Send(request); err != nil {
		return
	}
	data, err := c.Receive()
	if err != nil {
		// An older relay reads the request as the start of its PAKE, fails
		// and closes the stream.
		err = fmt.Errorf("%w: %v", ErrDirectAdmissionUnsupported, err)
		return
	}
	if !strings.Contains(string(data), "|||") {
		if bytes.Equal(data, []byte(ErrBadPassword.Error())) {
			err = ErrBadPassword
		} else {
			// Not an older relay, which would have closed the stream:
			// no retry.
			err = errors.New("invalid relay response")
		}
		return
	}
	parts := strings.Split(string(data), "|||")
	banner, ipaddr = parts[0], parts[1]
	if len(parts) > 2 {
		capability = parts[2]
	}
	data, err = c.Receive()
	if err != nil {
		return
	}
	switch {
	case bytes.Equal(data, []byte("ok")):
	case bytes.Equal(data, []byte("rate limited")):
		err = ErrAdmissionLimited
	default:
		err = errors.New("relay admission rejected")
	}
	return
}
