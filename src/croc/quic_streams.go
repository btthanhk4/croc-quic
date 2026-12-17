package croc

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"

	log "github.com/schollz/croc/v11/src/logger"
	"github.com/schollz/croc/v11/src/models"
	"github.com/schollz/croc/v11/src/quictransport"
	"github.com/schollz/croc/v11/src/tcp"
)

// dataStreamsFeaturePrefix announces the sender's data stream count in its
// PAKE features, e.g. "croc-quic-streams=4".
const dataStreamsFeaturePrefix = "croc-quic-streams="

func dataStreamsFeature(n int) string {
	return dataStreamsFeaturePrefix + strconv.Itoa(n)
}

// parseDataStreamsFeature returns the announced stream count, or 0 when the
// peer announced none or an invalid value.
func parseDataStreamsFeature(features []string) int {
	for _, feature := range features {
		value, ok := strings.CutPrefix(feature, dataStreamsFeaturePrefix)
		if !ok {
			continue
		}
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 || n > quictransport.MaxStreams {
			return 0
		}
		return n
	}
	return 0
}

// chunkSizeFeaturePrefix announces the sender's chunk size in its PAKE
// features, e.g. "croc-quic-chunk=1048576".
const chunkSizeFeaturePrefix = "croc-quic-chunk="

// Chunk sizes. DefaultChunkSize is croc v11's (models.TCP_BUFFER_SIZE/2), so
// that an unchanged croc-quic transfer frames file data exactly like croc.
const (
	DefaultChunkSize = models.TCP_BUFFER_SIZE / 2
	MinChunkSize     = 4 << 10
	MaxChunkSize     = 16 << 20
)

func chunkSizeFeature(n int) string {
	return chunkSizeFeaturePrefix + strconv.Itoa(n)
}

// parseChunkSizeFeature returns the announced chunk size, or 0 when the peer
// announced none or an invalid value.
func parseChunkSizeFeature(features []string) int {
	for _, feature := range features {
		value, ok := strings.CutPrefix(feature, chunkSizeFeaturePrefix)
		if !ok {
			continue
		}
		n, err := strconv.Atoi(value)
		if err != nil || n < MinChunkSize || n > MaxChunkSize {
			return 0
		}
		return n
	}
	return 0
}

// chunkSize is the chunk size of this transfer: the sender's --chunk-size,
// which the receiver learns from the sender's features.
func (c *Client) chunkSize() int {
	if !c.Options.IsSender && c.peerChunkSize > 0 {
		return c.peerChunkSize
	}
	if c.Options.ChunkSize > 0 {
		return c.Options.ChunkSize
	}
	return DefaultChunkSize
}

// configureQUIC validates the croc-quic options and creates the client's
// QUIC dialer. Features that would open non-QUIC traffic are refused here.
// --transport derp is not refused: as in croc's relay-only builds, it is
// downgraded to the relay (newClient), which here means QUIC.
func (c *Client) configureQUIC() error {
	if c.Options.OnlyLocal || c.Options.IP != "" {
		return errors.New("--local and --ip are not available in croc-quic: every transfer goes through a QUIC relay")
	}
	// No local relay and no multicast discovery: croc-quic only talks QUIC
	// to the configured relay.
	c.Options.DisableLocal = true
	if c.Options.Streams == 0 {
		c.Options.Streams = quictransport.DefaultStreams
	}
	if c.Options.NoMultiplexing {
		c.Options.Streams = 1
	}
	if c.Options.Streams < 1 || c.Options.Streams > quictransport.MaxStreams {
		return fmt.Errorf("--streams must be between 1 and %d", quictransport.MaxStreams)
	}
	if c.Options.ChunkSize != 0 && (c.Options.ChunkSize < MinChunkSize || c.Options.ChunkSize > MaxChunkSize) {
		return fmt.Errorf("--chunk-size must be between %d and %d bytes", MinChunkSize, MaxChunkSize)
	}
	pins, err := quictransport.ParsePins(c.Options.RelayCertSHA256)
	if err != nil {
		return err
	}
	c.quic, err = quictransport.NewDialer(quictransport.Trust{
		CAFile:     c.Options.RelayCACert,
		Pins:       pins,
		KeyLogFile: c.Options.TLSKeyLogFile,
	}, quictransport.DialerOptions{QlogDir: c.Options.QlogDir, ConnPerStream: c.Options.ConnPerStream})
	return err
}

// dataStreamCount is the number of data streams of this transfer: the
// sender's --streams, which the receiver learns from the sender's features.
func (c *Client) dataStreamCount() int {
	if !c.Options.IsSender && c.peerDataStreams > 0 {
		if c.Options.Streams != c.peerDataStreams {
			log.Debugf("using the sender's %d data streams instead of --streams %d", c.peerDataStreams, c.Options.Streams)
		}
		return c.peerDataStreams
	}
	// New sets Streams to 1..MaxStreams. A Client built by hand (unit tests)
	// has 0, like croc v11's empty RelayPorts list: no data streams.
	return c.Options.Streams
}

// closeQUIC closes the client's QUIC connection at the end of Send or
// Receive. A completed transfer first lets its streams finish; a failed one
// closes at once with the application error code that explains why. The
// reason strings are fixed so that no secret reaches the relay or a log.
func (c *Client) closeQUIC(err error) {
	if c == nil || c.quic == nil {
		return
	}
	code := quicCodeForError(err)
	if err != nil && c.quic.Cancelled() {
		// The user cancelled (F-7). The error Send or Receive returns on the
		// way out is often a consequence of the cancellation (a closed
		// stream, a failed read) rather than context.Canceled itself; the
		// peer must still learn code 1, not a generic failure.
		code = quictransport.CodeUserCancel
	}
	reason := "transfer finished"
	if code != quictransport.CodeCompleted {
		reason = code.String()
	}
	c.quic.Close(code, reason)
}

// setStreamCloseCode decides how the streams of a transfer attempt end when
// they are closed from now on. After a failure they abort with err's code
// (Dialer.FailWith): the relay pipes a FIN through as a clean end, so with a
// FIN the peer would see only EOF, and the reason (D7), sent later in
// CONNECTION_CLOSE, would no longer reach it. After a success they end with
// FIN, even if a worker error that came too late to count had set a code
// (attempt.report).
func (c *Client) setStreamCloseCode(err error) {
	if c == nil || c.quic == nil {
		return
	}
	if err != nil {
		c.quic.FailWith(quicCodeForError(err))
	} else {
		c.quic.ClearFailure()
	}
}

// peerEndedTransfer reports whether err says that the other side ended the
// transfer by itself: a stream or connection closed with application code
// 1 (cancelled by user), 2 (authentication failed), 3 (protocol error) or
// 6 (internal), forwarded by the relay. Such an end is final (requirement
// F-7): croc's reconnect logic must not wait for a peer that has gone. Code 6
// only comes from a peer that gave up over an error of its own, such as a full
// disk or a file that changed while it was sent; its message that says so may
// be lost when it resets the stream. Codes 4 and 5 (peer left, timeout) may
// come from a network failure and stay eligible for a reconnect.
func peerEndedTransfer(err error) (quictransport.Code, bool) {
	var closed *quictransport.ClosedError
	if !errors.As(err, &closed) || !closed.HasCode || !closed.Remote {
		return 0, false
	}
	switch closed.Code {
	case quictransport.CodeUserCancel, quictransport.CodeAuthFailed, quictransport.CodeProtocolError, quictransport.CodeInternal:
		return closed.Code, true
	}
	return 0, false
}

func quicCodeForError(err error) quictransport.Code {
	if err == nil {
		return quictransport.CodeCompleted
	}
	var closed *quictransport.ClosedError
	var pakeErr pakeHandshakeError
	var netErr net.Error
	switch {
	case errors.Is(err, context.Canceled):
		return quictransport.CodeUserCancel
	case errors.Is(err, tcp.ErrBadPassword), errors.Is(err, errPasswordMismatch), errors.As(err, &pakeErr),
		strings.Contains(err.Error(), "bad password"):
		return quictransport.CodeAuthFailed
	case strings.Contains(err.Error(), "message authentication failed"):
		// A chunk failed its AEAD check: the data was altered on the way
		// (AC-7). Code 3 is final for the peer, which then does not wait for
		// a reconnect (peerEndedTransfer).
		return quictransport.CodeProtocolError
	case errors.As(err, &closed):
		return quictransport.CodePeerLeft
	case isTransferDisconnectError(err):
		return quictransport.CodePeerLeft
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &netErr) && netErr.Timeout():
		return quictransport.CodeTimeout
	default:
		return quictransport.CodeInternal
	}
}
