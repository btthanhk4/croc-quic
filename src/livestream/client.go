package livestream

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/quic-go/quic-go"

	log "github.com/schollz/croc/v11/src/logger"
	"github.com/schollz/croc/v11/src/quictransport"
)

const (
	// controlQueue bounds the messages waiting for one slow reader of
	// stream 0.
	controlQueue = 512
	// closeGrace lets the last control message arrive before
	// CONNECTION_CLOSE, which may overtake stream data.
	closeGrace = 300 * time.Millisecond
)

// client is one peer of a live connection: stream 0 and the QUIC connection
// under it. The relay and both kinds of clients use it.
type client struct {
	conn   *quic.Conn
	stream *quictransport.StreamConn
	reader *bufio.Reader
	ctx    context.Context
	cancel context.CancelCauseFunc

	out        chan []byte
	finishing  chan struct{}
	finishOnce sync.Once
	finishErr  error
	written    chan struct{} // closed when the writer has stopped
}

func newClient(ctx context.Context, stream *quictransport.StreamConn) *client {
	c := &client{
		conn: stream.QUICConn(), stream: stream, reader: bufio.NewReader(stream),
		out: make(chan []byte, controlQueue), finishing: make(chan struct{}), written: make(chan struct{}),
	}
	c.ctx, c.cancel = context.WithCancelCause(ctx)
	// The connection's end ends everything that uses ctx; the end of ctx
	// interrupts a blocked read of stream 0.
	context.AfterFunc(c.conn.Context(), func() { c.cancel(context.Cause(c.conn.Context())) })
	context.AfterFunc(c.ctx, func() { _ = stream.SetReadDeadline(time.Now()) })
	go c.write()
	return c
}

func (c *client) write() {
	defer close(c.written)
	for {
		select {
		case payload := <-c.out:
			if err := writeFrame(c.stream, payload); err != nil {
				c.cancel(err)
				return
			}
		case <-c.finishing:
			for {
				select {
				case payload := <-c.out:
					_ = c.stream.SetWriteDeadline(time.Now().Add(closeGrace))
					if err := writeFrame(c.stream, payload); err != nil {
						c.cancel(c.finishErr)
						return
					}
					continue
				default:
				}
				break
			}
			select { // let the peer read it, or close first
			case <-c.conn.Context().Done():
			case <-time.After(closeGrace):
			}
			c.cancel(c.finishErr)
			return
		case <-c.ctx.Done():
			return
		}
	}
}

// send queues a message for stream 0. A peer that lets the queue fill up is
// disconnected, so that it cannot hold memory or block the room.
func (c *client) send(payload []byte) {
	if len(payload) == 0 {
		return
	}
	select {
	case c.out <- payload:
	default:
		c.cancel(errTooSlow)
	}
}

// finish delivers what is queued and then ends the client with reason.
func (c *client) finish(reason error) {
	c.finishOnce.Do(func() {
		c.finishErr = reason
		close(c.finishing)
	})
}

// read returns the next message of stream 0.
func (c *client) read() ([]byte, error) { return readFrame(c.reader) }

// expect reads one control message, which must be op.
func (c *client) expect(op string, timeout time.Duration) (Control, error) {
	timer := time.AfterFunc(timeout, func() {
		c.cancel(refuse(quictransport.CodeTimeout, "no %s within %s", op, timeout))
	})
	defer timer.Stop()
	payload, err := c.read()
	if err != nil {
		return Control{}, err
	}
	m, err := DecodeControl(payload)
	if err != nil {
		return Control{}, err
	}
	if m.Op == OpError && op != OpError {
		var e ErrorBody
		if err := json.Unmarshal(m.Body, &e); err != nil || e.Code < 0 || e.Code > int(quictransport.CodeInternal) {
			return Control{}, refuse(quictransport.CodeProtocolError, "invalid error message")
		}
		return Control{}, &CloseError{Code: quictransport.Code(e.Code), Reason: e.Reason, Remote: true}
	}
	if m.Op != op {
		return Control{}, refuse(quictransport.CodeProtocolError, "expected %s, got %q", op, m.Op)
	}
	return m, nil
}

// close ends the connection with the code that err stands for.
func (c *client) close(err error) {
	code, reason := closeCode(err)
	log.Debugf("live: closing the connection to %s: %s (code %d)", c.conn.RemoteAddr(), reason, code)
	c.cancel(err)
	<-c.written
	_ = c.conn.CloseWithError(quic.ApplicationErrorCode(code), reason)
}

// closeCode maps an error to the code and reason sent in CONNECTION_CLOSE.
func closeCode(err error) (quictransport.Code, string) {
	var reason *closeReason
	switch {
	case err == nil:
		return quictransport.CodeCompleted, ""
	case errors.As(err, &reason):
		return reason.code, reason.reason
	case errors.Is(err, ErrSignature), errors.Is(err, ErrDecrypt):
		return quictransport.CodeAuthFailed, err.Error()
	case errors.Is(err, ErrMalformed), errors.Is(err, ErrReplay):
		return quictransport.CodeProtocolError, err.Error()
	case errors.Is(err, context.Canceled):
		return quictransport.CodePeerLeft, "shutting down"
	case errors.Is(err, io.EOF):
		return quictransport.CodeCompleted, "peer closed the control stream"
	default:
		return quictransport.CodeInternal, "connection failed"
	}
}

// CloseError says why a live session ended.
type CloseError struct {
	Code   quictransport.Code
	Reason string
	// Remote is true when the relay or the streamer ended it.
	Remote bool
	Err    error
}

func (e *CloseError) Error() string {
	if e.Reason == "" {
		return fmt.Sprintf("live session closed: %s (code %d)", e.Code, e.Code)
	}
	return fmt.Sprintf("live session closed: %s (code %d)", e.Reason, e.Code)
}

func (e *CloseError) Unwrap() error { return e.Err }

// sessionError turns the error that ended a client into a CloseError.
func sessionError(err error) *CloseError {
	var done *CloseError
	if errors.As(err, &done) {
		return done
	}
	var app *quic.ApplicationError
	if errors.As(err, &app) {
		return &CloseError{Code: quictransport.Code(app.ErrorCode), Reason: app.ErrorMessage, Remote: app.Remote, Err: err}
	}
	var idle *quic.IdleTimeoutError
	if errors.As(err, &idle) {
		return &CloseError{Code: quictransport.CodeTimeout, Reason: "no packets from the relay", Err: err}
	}
	code, reason := closeCode(err)
	return &CloseError{Code: code, Reason: reason, Err: err}
}

// sendVideo writes the frames of a queue, one unidirectional stream each,
// until ctx ends.
func sendVideo(ctx context.Context, conn *quic.Conn, queue *sendQueue) {
	for {
		p, err := queue.pop(ctx)
		if err != nil {
			return
		}
		if !sendPacket(ctx, conn, p) {
			queue.failed(p)
		}
	}
}

// sendPacket blocks until the congestion controller has accepted the frame.
// Waiting here, and not in QUIC's buffers, keeps the backlog in the queue,
// where it can be measured and dropped.
func sendPacket(ctx context.Context, conn *quic.Conn, p *packet) bool {
	budget := FrameDeadline
	if p.Key() {
		budget = KeyframeDeadline
	}
	deadline := time.Now().Add(budget)
	openCtx, cancel := context.WithDeadline(ctx, deadline)
	stream, err := conn.OpenUniStreamSync(openCtx)
	cancel()
	if err != nil {
		return false
	}
	_ = stream.SetWriteDeadline(deadline)
	if _, err := stream.Write(p.wire); err != nil {
		stream.CancelWrite(quic.StreamErrorCode(quictransport.CodeCompleted))
		return false
	}
	_ = stream.Close()
	// Lost packets are retransmitted, but not past the deadline: by then the
	// viewer has skipped the frame. Cancelling a delivered stream is a no-op.
	time.AfterFunc(time.Until(deadline), func() {
		stream.CancelWrite(quic.StreamErrorCode(quictransport.CodeCompleted))
	})
	return true
}

// readPacket reads the one video packet a unidirectional stream carries.
func readPacket(stream *quic.ReceiveStream) (*packet, error) {
	_ = stream.SetReadDeadline(time.Now().Add(KeyframeDeadline + time.Second))
	p, err := decodePacket(stream)
	if err != nil {
		stream.CancelRead(quic.StreamErrorCode(quictransport.CodeProtocolError))
	}
	return p, err
}

func decodePacket(r io.Reader) (*packet, error) {
	head := make([]byte, StreamHeaderSize+NonceSize+TagSize+SignatureSize)
	if _, err := io.ReadFull(r, head); err != nil {
		return nil, err
	}
	h, err := parseStreamHeader(head)
	if err != nil {
		return nil, err
	}
	size := StreamHeaderSize + NonceSize + int(h.PayloadLen) + SignatureSize
	if size > MaxFrameSize {
		return nil, fmt.Errorf("%w: video packet of %d bytes", ErrMalformed, size)
	}
	wire := make([]byte, size)
	copy(wire, head)
	if _, err := io.ReadFull(r, wire[len(head):]); err != nil {
		return nil, err
	}
	var extra [1]byte
	if n, err := r.Read(extra[:]); n != 0 || !errors.Is(err, io.EOF) {
		if n == 0 && err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("%w: data after the video packet", ErrMalformed)
	}
	if h, err = ParseVideoHeader(wire); err != nil {
		return nil, err
	}
	return &packet{Header: h, wire: wire}, nil
}
