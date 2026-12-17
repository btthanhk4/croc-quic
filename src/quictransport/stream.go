package quictransport

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"sync"
	"time"

	"github.com/quic-go/quic-go"
)

// closeDrainTimeout bounds how long a client keeps reading a stream after
// closing it, waiting for the relay to finish the stream in turn.
const closeDrainTimeout = 3 * time.Second

// StreamConn adapts one bidirectional QUIC stream to net.Conn so that croc's
// framing (comm.Comm) and relay code run unchanged on top of it. Close ends
// only this stream; the QUIC connection stays open for the other streams.
type StreamConn struct {
	conn   *quic.Conn
	stream *quic.Stream

	// drainOnClose makes Close keep reading until the peer finishes the
	// stream. Clients use it so that a final message written just before
	// Close reaches the relay before the connection is closed.
	drainOnClose bool

	mu     sync.Mutex
	closed bool
	// reads counts Read calls in progress; readsDone is signalled (on mu)
	// when it drops to zero. Close uses them to interrupt a blocked Read
	// before it starts draining the stream.
	reads      int
	readsDone  *sync.Cond
	drained    chan struct{}
	finishOnce sync.Once
	onDone     func(*StreamConn)

	// abortCode, if set, is consulted by Close: when it reports a code the
	// stream is aborted with it instead of being finished.
	abortCode func() (Code, bool)
}

func newStreamConn(conn *quic.Conn, stream *quic.Stream, drainOnClose bool, onDone func(*StreamConn)) *StreamConn {
	s := &StreamConn{
		conn:         conn,
		stream:       stream,
		drainOnClose: drainOnClose,
		drained:      make(chan struct{}),
		onDone:       onDone,
	}
	s.readsDone = sync.NewCond(&s.mu)
	return s
}

// StreamID returns the QUIC stream ID (for logs only; pairing never uses it).
func (s *StreamConn) StreamID() int64 { return int64(s.stream.StreamID()) }

// QUICConn returns the connection that carries the stream.
func (s *StreamConn) QUICConn() *quic.Conn { return s.conn }

func (s *StreamConn) isClosed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closed
}

// Read reads stream data. A stream reset or connection close is reported as
// *ClosedError, which keeps the QUIC error reachable with errors.As. A Read
// blocked when Close is called returns net.ErrClosed, as net.Conn requires.
func (s *StreamConn) Read(p []byte) (int, error) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return 0, net.ErrClosed
	}
	s.reads++
	s.mu.Unlock()

	n, err := s.stream.Read(p)

	s.mu.Lock()
	s.reads--
	if s.reads == 0 {
		s.readsDone.Broadcast()
	}
	closed := s.closed
	s.mu.Unlock()
	if closed && errors.Is(err, os.ErrDeadlineExceeded) {
		// Close expired the read deadline to interrupt this call.
		return n, net.ErrClosed
	}
	return n, wrapStreamError(err)
}

// Write writes stream data.
func (s *StreamConn) Write(p []byte) (int, error) {
	if s.isClosed() {
		return 0, net.ErrClosed
	}
	n, err := s.stream.Write(p)
	return n, wrapStreamError(err)
}

// Close finishes the stream gracefully: data already written is still
// delivered and followed by FIN (RFC 9000 §3.1). The connection is untouched.
// After the user cancelled (Dialer.CancelWith), Close aborts the stream with
// CodeUserCancel instead, and after a failed attempt (Dialer.FailWith) with
// that attempt's code.
func (s *StreamConn) Close() error {
	if s.isClosed() {
		return nil
	}
	if s.abortCode != nil {
		if code, abort := s.abortCode(); abort {
			s.CloseWithError(code)
			return nil
		}
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.setClosed()
	s.mu.Unlock()
	_ = s.stream.Close()
	if !s.drainOnClose {
		// CancelRead also ends a pending Read.
		s.stream.CancelRead(quic.StreamErrorCode(CodeCompleted))
		s.finish()
		return nil
	}
	s.drain(CodeCompleted)
	return nil
}

// setClosed marks the stream as closed. The caller holds mu.
func (s *StreamConn) setClosed() {
	s.closed = true
	if s.drainOnClose && s.reads > 0 {
		// net.Conn: Close unblocks a pending Read. CancelRead would also
		// stop the drain that follows, so expire the read deadline instead.
		// It is set under mu, so a concurrent SetReadDeadline cannot undo it.
		_ = s.stream.SetReadDeadline(time.Now())
	}
}

// drain reads on until the relay has ended the stream in its turn, which shows
// that it has seen how this side ended it.
func (s *StreamConn) drain(code Code) {
	go func() {
		// quic-go runs one Read at a time: wait until the interrupted Read
		// has returned before reading on with the drain deadline.
		s.mu.Lock()
		for s.reads > 0 {
			s.readsDone.Wait()
		}
		s.mu.Unlock()
		_ = s.stream.SetReadDeadline(time.Now().Add(closeDrainTimeout))
		_, _ = io.Copy(io.Discard, s.stream)
		s.stream.CancelRead(quic.StreamErrorCode(code))
		s.finish()
	}()
}

// CloseGracefully delivers data already written followed by FIN, and asks
// the peer to stop sending with STOP_SENDING carrying code.
func (s *StreamConn) CloseGracefully(code Code) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	s.mu.Unlock()
	_ = s.stream.Close()
	s.stream.CancelRead(quic.StreamErrorCode(code))
	s.finish()
}

// CloseWithError aborts the stream with an application error code. The relay
// aborts both directions at once (RESET_STREAM and STOP_SENDING, RFC 9000 §3.5).
// A client sends RESET_STREAM alone: the relay answers it by aborting both
// streams of the pair, and waiting for that answer (Done) is the only way to
// know that the code has arrived.
func (s *StreamConn) CloseWithError(code Code) {
	s.mu.Lock()
	alreadyClosed := s.closed
	s.setClosed()
	s.mu.Unlock()
	s.stream.CancelWrite(quic.StreamErrorCode(code))
	if s.drainOnClose && !alreadyClosed {
		s.drain(code)
		return
	}
	s.stream.CancelRead(quic.StreamErrorCode(code))
	if !s.drainOnClose {
		s.finish()
	}
}

func (s *StreamConn) finish() {
	s.finishOnce.Do(func() {
		close(s.drained)
		if s.onDone != nil {
			s.onDone(s)
		}
	})
}

// Done is closed once the stream is closed and, for client streams, drained.
func (s *StreamConn) Done() <-chan struct{} { return s.drained }

func (s *StreamConn) LocalAddr() net.Addr  { return s.conn.LocalAddr() }
func (s *StreamConn) RemoteAddr() net.Addr { return s.conn.RemoteAddr() }

// SetDeadline, SetReadDeadline and SetWriteDeadline set the stream's
// deadlines. After Close they do nothing: the stream's deadlines then belong
// to Close, which uses them to interrupt a Read and to bound the drain.
func (s *StreamConn) SetDeadline(t time.Time) error {
	return s.setDeadline(func() error { return s.stream.SetDeadline(t) })
}

func (s *StreamConn) SetReadDeadline(t time.Time) error {
	return s.setDeadline(func() error { return s.stream.SetReadDeadline(t) })
}

func (s *StreamConn) SetWriteDeadline(t time.Time) error {
	return s.setDeadline(func() error { return s.stream.SetWriteDeadline(t) })
}

func (s *StreamConn) setDeadline(set func() error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	return set()
}

// ClosedError reports that the peer reset the stream or that the QUIC
// connection closed, with the application error code when there is one.
type ClosedError struct {
	Code   Code
	Remote bool
	// HasCode is false when the connection ended without an application
	// code (idle timeout, stateless reset, transport error).
	HasCode bool
	Err     error
}

func (e *ClosedError) Error() string {
	who := "locally"
	if e.Remote {
		who = "by the peer"
	}
	if !e.HasCode {
		return fmt.Sprintf("QUIC connection closed: %v", e.Err)
	}
	return fmt.Sprintf("QUIC stream closed %s: %s (code %d)", who, e.Code, uint64(e.Code))
}

func (e *ClosedError) Unwrap() error { return e.Err }

// Timeout reports idle timeouts as timeouts, matching net.Error.
func (e *ClosedError) Timeout() bool {
	var idle *quic.IdleTimeoutError
	var hs *quic.HandshakeTimeoutError
	return errors.As(e.Err, &idle) || errors.As(e.Err, &hs)
}

// Temporary is required by net.Error; QUIC closures are permanent.
func (e *ClosedError) Temporary() bool { return false }

func wrapStreamError(err error) error {
	if err == nil || errors.Is(err, io.EOF) {
		return err
	}
	var streamErr *quic.StreamError
	if errors.As(err, &streamErr) {
		return &ClosedError{Code: Code(streamErr.ErrorCode), Remote: streamErr.Remote, HasCode: true, Err: err}
	}
	var appErr *quic.ApplicationError
	if errors.As(err, &appErr) {
		return &ClosedError{Code: Code(appErr.ErrorCode), Remote: appErr.Remote, HasCode: true, Err: err}
	}
	var idle *quic.IdleTimeoutError
	if errors.As(err, &idle) {
		return &ClosedError{Code: CodeTimeout, Err: err}
	}
	return err
}

// CodeFromError maps an error that ended a stream to the code that should be
// forwarded to the other side of a relayed pair.
func CodeFromError(err error) (Code, bool) {
	if err == nil || errors.Is(err, io.EOF) {
		return CodeCompleted, false
	}
	var closed *ClosedError
	if errors.As(err, &closed) {
		if closed.HasCode {
			// Code 0 (STOP_SENDING or CONNECTION_CLOSE after completion)
			// is a normal end, forwarded as FIN rather than as a reset.
			return closed.Code, closed.Code != CodeCompleted
		}
		if closed.Timeout() {
			return CodeTimeout, true
		}
		return CodePeerLeft, true
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return CodeTimeout, true
	}
	return CodePeerLeft, true
}
