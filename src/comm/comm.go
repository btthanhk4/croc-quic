package comm

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"time"

	"github.com/schollz/croc/v11/src/benchtiming"
	log "github.com/schollz/croc/v11/src/logger"
	"github.com/schollz/croc/v11/src/models"
	"github.com/schollz/croc/v11/src/quictransport"
)

var MAGIC_BYTES = []byte("croc")

const maxReadMessageSize = 64 * 1024 * 1024

// ErrMessageTooLarge indicates that a framed message exceeds the allocation
// limit accepted by croc peers.
var ErrMessageTooLarge = errors.New("message too large")

// Large resume requests can contain hundreds of thousands of missing chunk
// ranges. Keep the guard against malformed streams, but give legitimate large
// control messages enough time to arrive through a relay.
const messageBodyReadTimeout = 10 * time.Minute

// Comm frames croc messages on one relay stream (a QUIC stream in croc-quic)
type Comm struct {
	connection net.Conn
	writeMu    sync.Mutex
}

// NewConnection opens a new relay stream (see NewConnectionContext).
func NewConnection(address string, timelimit ...time.Duration) (c *Comm, err error) {
	return NewConnectionContext(context.Background(), address, timelimit...)
}

// NewConnectionContext opens a new bidirectional QUIC stream to the relay at
// address. The stream is opened on the QUIC connection that the dialer
// attached to ctx (quictransport.WithDialer) keeps for that relay, so all
// streams of one client share one connection and one handshake. There is no
// TCP path and no proxy path: croc-quic speaks only QUIC over UDP.
func NewConnectionContext(ctx context.Context, address string, timelimit ...time.Duration) (c *Comm, err error) {
	if ctx == nil {
		return nil, errors.New("comm connection context is required")
	}
	tlimit := 30 * time.Second
	if len(timelimit) > 0 {
		tlimit = timelimit[0]
	}
	dialCtx := ctx
	cancel := func() {}
	if tlimit > 0 {
		dialCtx, cancel = context.WithTimeout(ctx, tlimit)
	}
	defer cancel()
	dialer, err := quictransport.DialerFrom(ctx)
	if err != nil {
		return nil, fmt.Errorf("comm.NewConnection failed: %w", err)
	}
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return nil, fmt.Errorf("comm.NewConnection failed: bad relay address %q: %w", address, err)
	}
	log.Debugf("opening QUIC stream to %s with timelimit %s", address, tlimit)
	benchtiming.Mark("dial-start")
	directAddress, err := models.ResolveRelayAddress(dialCtx, address)
	if err != nil {
		err = fmt.Errorf("comm.NewConnection failed: %w", err)
		log.Debug(err)
		return nil, err
	}
	connection, err := dialer.DialStream(dialCtx, directAddress, host)
	if err != nil {
		err = fmt.Errorf("comm.NewConnection failed: %w", err)
		log.Debug(err)
		return nil, err
	}
	c = New(connection)
	log.Debugf("opened QUIC stream %d to '%s'", connection.StreamID(), address)
	return c, nil
}

// New returns a new comm
func New(c net.Conn) *Comm {
	if err := c.SetReadDeadline(time.Now().Add(3 * time.Hour)); err != nil {
		log.Warnf("error setting read deadline: %v", err)
	}
	if err := c.SetDeadline(time.Now().Add(3 * time.Hour)); err != nil {
		log.Warnf("error setting overall deadline: %v", err)
	}
	if err := c.SetWriteDeadline(time.Now().Add(3 * time.Hour)); err != nil {
		log.Errorf("error setting write deadline: %v", err)
	}
	comm := new(Comm)
	comm.connection = c
	return comm
}

// Connection returns the net.Conn connection
func (c *Comm) Connection() net.Conn {
	return c.connection
}

// Close closes the connection
func (c *Comm) Close() {
	if err := c.connection.Close(); err != nil {
		if errors.Is(err, net.ErrClosed) {
			return
		}
		log.Warnf("error closing connection: %v", err)
	}
}

func (c *Comm) Write(b []byte) (n int, err error) {
	return c.writeWithLimit(b, maxReadMessageSize)
}

func (c *Comm) writeWithLimit(b []byte, maxMessageSize int) (n int, err error) {
	if err = validateMessageSize(len(b), maxMessageSize); err != nil {
		return 0, err
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	var header [8]byte
	copy(header[:4], MAGIC_BYTES)
	binary.LittleEndian.PutUint32(header[4:], uint32(len(b)))
	buffers := net.Buffers{header[:], b}
	written, err := buffers.WriteTo(c.connection)
	if err != nil {
		err = fmt.Errorf("connection write failed: %w", err)
		return
	}
	n = int(written)
	if written != int64(len(header)+len(b)) {
		err = fmt.Errorf("wanted to write %d but wrote %d", len(header)+len(b), written)
		return
	}
	return
}

// FrameHeaderSize is the room that SendFrame needs in front of a message.
const FrameHeaderSize = 8

// SendFrame sends frame[FrameHeaderSize:] as one message, like Send. The
// caller leaves the first FrameHeaderSize bytes free for the header, so that
// header and message reach the stream in one write: with two, a QUIC sender
// that wakes up in between puts the 8-byte header in a packet of its own.
func (c *Comm) SendFrame(frame []byte) error {
	if len(frame) < FrameHeaderSize {
		return errors.New("frame without room for its header")
	}
	size := len(frame) - FrameHeaderSize
	if err := validateMessageSize(size, maxReadMessageSize); err != nil {
		return err
	}
	copy(frame[:4], MAGIC_BYTES)
	binary.LittleEndian.PutUint32(frame[4:FrameHeaderSize], uint32(size))
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	n, err := c.connection.Write(frame)
	if err != nil {
		return fmt.Errorf("connection write failed: %w", err)
	}
	if n != len(frame) {
		return fmt.Errorf("wanted to write %d but wrote %d", len(frame), n)
	}
	return nil
}

func validateMessageSize(size, maxMessageSize int) error {
	if size > maxMessageSize {
		return fmt.Errorf("%w: %d > %d", ErrMessageTooLarge, size, maxMessageSize)
	}
	return nil
}

func (c *Comm) Read() (buf []byte, numBytes int, bs []byte, err error) {
	return c.readWithDeadlineInto(nil, time.Now().Add(3*time.Hour), maxReadMessageSize)
}

func (c *Comm) readWithDeadline(readDeadline time.Time) (buf []byte, numBytes int, bs []byte, err error) {
	return c.readWithDeadlineInto(nil, readDeadline, maxReadMessageSize)
}

func (c *Comm) readWithDeadlineInto(dst []byte, readDeadline time.Time, maxMessageSize int) (buf []byte, numBytes int, bs []byte, err error) {
	return c.readFrameInto(dst, readDeadline, maxMessageSize, nil)
}

// readFrameInto reads one frame; onHeader, if set, sees the frame length as
// soon as the header has arrived.
func (c *Comm) readFrameInto(dst []byte, readDeadline time.Time, maxMessageSize int, onHeader func(int)) (buf []byte, numBytes int, bs []byte, err error) {
	if maxMessageSize < 0 || uint64(maxMessageSize) > uint64(^uint32(0)) {
		return nil, 0, nil, fmt.Errorf("invalid maximum message size %d", maxMessageSize)
	}
	// Clear stale connection deadlines before applying the deadline for this
	// read. The previous ordering cleared the read deadline immediately after
	// setting it, leaving header reads unbounded.
	if err = c.connection.SetDeadline(time.Time{}); err != nil {
		err = fmt.Errorf("failed to clear deadline: %w", err)
		return
	}
	if err = c.connection.SetReadDeadline(readDeadline); err != nil {
		err = fmt.Errorf("error setting read deadline: %w", err)
		return
	}

	var header [8]byte
	_, err = io.ReadFull(c.connection, header[:])
	if err != nil {
		log.Debugf("initial read error: %v", err)
		return
	}
	if !bytes.Equal(header[:4], MAGIC_BYTES) {
		err = fmt.Errorf("initial bytes are not magic: %x", header[:4])
		return
	}

	numBytesUint32 := binary.LittleEndian.Uint32(header[4:])
	if numBytesUint32 > uint32(maxMessageSize) {
		err = fmt.Errorf("%w: %d > %d", ErrMessageTooLarge, numBytesUint32, maxMessageSize)
		log.Debug(err.Error())
		return
	}
	numBytes = int(numBytesUint32)
	if onHeader != nil {
		onHeader(numBytes)
	}

	// Shorten the reading deadline in case getting weird data, while still
	// allowing large resume-control messages to cross slower relays.
	bodyReadDeadline := time.Now().Add(messageBodyReadTimeout)
	if !readDeadline.IsZero() && readDeadline.Before(bodyReadDeadline) {
		bodyReadDeadline = readDeadline
	}
	if err = c.connection.SetReadDeadline(bodyReadDeadline); err != nil {
		err = fmt.Errorf("error setting message body read deadline: %w", err)
		return
	}
	if cap(dst) < numBytes {
		buf = make([]byte, numBytes)
	} else {
		buf = dst[:numBytes]
	}
	_, err = io.ReadFull(c.connection, buf)
	if err != nil {
		log.Debugf("consecutive read error: %v", err)
		return
	}
	return
}

// Send a message
func (c *Comm) Send(message []byte) (err error) {
	_, err = c.Write(message)
	return
}

// Receive a message
func (c *Comm) Receive() (b []byte, err error) {
	b, _, _, err = c.Read()
	return
}

// ReceiveInto receives a framed message, reusing dst when it has enough
// capacity. Callers must finish using the returned bytes before the next call.
func (c *Comm) ReceiveInto(dst []byte) (b []byte, err error) {
	b, _, _, err = c.readFrameInto(dst, time.Now().Add(3*time.Hour), maxReadMessageSize, markDataFrameHeader)
	return
}

// markDataFrameHeader records T4 of the benchmark, the first data byte at
// the receiver: the header of the first frame longer than croc's one-byte
// keep-alive ping. Only the receiver's data connections call ReceiveInto.
func markDataFrameHeader(numBytes int) {
	if numBytes > 1 {
		benchtiming.Mark("first-data-frame-received")
	}
}

// ReceiveWithDeadline receives one framed message without allowing any part
// of the read to extend beyond the supplied absolute deadline.
func (c *Comm) ReceiveWithDeadline(deadline time.Time) (b []byte, err error) {
	b, _, _, err = c.readWithDeadline(deadline)
	return
}

// ReceiveWithDeadlineLimit receives one framed message without allowing any
// part of the read to extend beyond deadline or allocating more than maxSize
// bytes for the message body.
func (c *Comm) ReceiveWithDeadlineLimit(deadline time.Time, maxSize int) (b []byte, err error) {
	b, _, _, err = c.readWithDeadlineInto(nil, deadline, maxSize)
	return
}
