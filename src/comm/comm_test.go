package comm

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"testing"
	"time"

	log "github.com/schollz/croc/v11/src/logger"
	"github.com/schollz/croc/v11/src/quictransport"
	"github.com/stretchr/testify/assert"
)

func TestComm(t *testing.T) {
	token := make([]byte, 3000)
	if _, err := rand.Read(token); err != nil {
		t.Fatal(err)
	}
	listener, dialer := startTestRelay(t)

	serverDone := make(chan error, 1)
	go func() {
		serverDone <- func() error {
			connection, err := listener.Accept()
			if err != nil {
				return err
			}
			defer connection.Close()
			log.Debugf("client %s connected", connection.RemoteAddr().String())
			c := New(connection)
			// A QUIC stream reaches the relay with the client's first
			// frame, so the client speaks first.
			data, err := c.Receive()
			if err != nil {
				return err
			}
			if !bytes.Equal([]byte("hello, relay"), data) {
				return fmt.Errorf("received %q, want %q", data, "hello, relay")
			}
			if err := c.Send([]byte("hello, world")); err != nil {
				return err
			}
			for _, want := range [][]byte{[]byte("hello, computer"), {'\x00'}, token} {
				data, err := c.Receive()
				if err != nil {
					return err
				}
				if !bytes.Equal(want, data) {
					return fmt.Errorf("received %d bytes, want %d", len(data), len(want))
				}
			}
			return nil
		}()
	}()

	ctx := quictransport.WithDialer(context.Background(), dialer)
	a, err := NewConnectionContext(ctx, listener.Addr().String(), 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	assert.Nil(t, a.Send([]byte("hello, relay")))
	data, err := a.Receive()
	assert.Equal(t, []byte("hello, world"), data)
	assert.Nil(t, err)
	assert.Nil(t, a.Send([]byte("hello, computer")))
	assert.Nil(t, a.Send([]byte{'\x00'}))
	assert.Nil(t, a.Send(token))
	assert.NoError(t, <-serverDone)

	_ = a.Connection()
	a.Close()
	assert.NotNil(t, a.Send(token))
	_, err = a.Write(token)
	assert.NotNil(t, err)
}

// startTestRelay starts a QUIC listener with a fresh self-signed certificate
// on a free UDP port of 127.0.0.1 and returns it with a dialer that pins the
// certificate. Both are closed when the test ends.
func startTestRelay(tb testing.TB) (*quictransport.StreamListener, *quictransport.Dialer) {
	tb.Helper()
	cert, err := quictransport.GenerateSelfSigned("127.0.0.1")
	if err != nil {
		tb.Fatal(err)
	}
	listener, err := quictransport.Listen("udp", "127.0.0.1:0", cert, quictransport.ListenOptions{})
	if err != nil {
		tb.Fatal(err)
	}
	dialer, err := quictransport.NewDialer(quictransport.Trust{
		Pins: []string{quictransport.Fingerprint(cert.Certificate[0])},
	}, quictransport.DialerOptions{})
	if err != nil {
		_ = listener.Close()
		tb.Fatal(err)
	}
	tb.Cleanup(func() {
		dialer.Close(quictransport.CodeCompleted, "test finished")
		_ = listener.Close()
	})
	return listener, dialer
}

func TestReceiveRejectsOversizedMessage(t *testing.T) {
	clientConn, serverConn := net.Pipe()
	defer clientConn.Close()
	defer serverConn.Close()

	c := New(clientConn)

	writeErr := make(chan error, 1)
	go func() {
		header := new(bytes.Buffer)
		header.Write(MAGIC_BYTES)
		if err := binary.Write(header, binary.LittleEndian, uint32(maxReadMessageSize+1)); err != nil {
			writeErr <- err
			return
		}
		_, err := serverConn.Write(header.Bytes())
		writeErr <- err
	}()

	_, err := c.Receive()
	assert.NotNil(t, err)
	assert.Contains(t, err.Error(), "message too large")
	assert.Nil(t, <-writeErr)
}

func TestReceiveWithDeadlineLimitRejectsCallerLimit(t *testing.T) {
	clientConn, serverConn := net.Pipe()
	defer clientConn.Close()
	defer serverConn.Close()
	c := New(clientConn)

	writeErr := make(chan error, 1)
	go func() {
		var header [8]byte
		copy(header[:4], MAGIC_BYTES)
		binary.LittleEndian.PutUint32(header[4:], 9)
		_, err := serverConn.Write(header[:])
		writeErr <- err
	}()
	_, err := c.ReceiveWithDeadlineLimit(time.Now().Add(time.Second), 8)
	assert.ErrorIs(t, err, ErrMessageTooLarge)
	assert.NoError(t, <-writeErr)
}

func TestNewConnectionContextHonorsCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := NewConnectionContext(ctx, "127.0.0.1:1")
	assert.ErrorIs(t, err, context.Canceled)
}

func TestWriteRejectsOversizedMessage(t *testing.T) {
	clientConn, serverConn := net.Pipe()
	defer clientConn.Close()
	defer serverConn.Close()

	c := New(clientConn)
	_, err := c.writeWithLimit([]byte("too large"), len("too large")-1)
	assert.ErrorIs(t, err, ErrMessageTooLarge)
	assert.Contains(t, err.Error(), "message too large")
	assert.NoError(t, validateMessageSize(maxReadMessageSize, maxReadMessageSize))

	assert.NoError(t, serverConn.SetReadDeadline(time.Now().Add(20*time.Millisecond)))
	_, err = serverConn.Read(make([]byte, 1))
	assertTimeoutError(t, err)
}

func TestReceiveAllowsLargeMessage(t *testing.T) {
	clientConn, serverConn := net.Pipe()
	defer clientConn.Close()
	defer serverConn.Close()

	c := New(clientConn)
	payload := bytes.Repeat([]byte("a"), 2*1024*1024)

	writeErr := make(chan error, 1)
	go func() {
		_, err := New(serverConn).Write(payload)
		writeErr <- err
	}()

	data, err := c.Receive()
	assert.Nil(t, err)
	assert.Equal(t, payload, data)
	assert.Nil(t, <-writeErr)
	assert.GreaterOrEqual(t, messageBodyReadTimeout, time.Minute)
}

func TestReceiveWithDeadlineTimesOutWhileReadingHeader(t *testing.T) {
	clientConn, serverConn := net.Pipe()
	defer clientConn.Close()
	defer serverConn.Close()

	c := New(clientConn)
	_, err := c.ReceiveWithDeadline(time.Now().Add(50 * time.Millisecond))
	assertTimeoutError(t, err)
}

func TestReceiveWithDeadlineClampsMessageBodyRead(t *testing.T) {
	clientConn, serverConn := net.Pipe()
	defer clientConn.Close()
	defer serverConn.Close()

	c := New(clientConn)
	writeErr := make(chan error, 1)
	go func() {
		header := new(bytes.Buffer)
		header.Write(MAGIC_BYTES)
		if err := binary.Write(header, binary.LittleEndian, uint32(4)); err != nil {
			writeErr <- err
			return
		}
		header.WriteByte('a')
		_, err := serverConn.Write(header.Bytes())
		writeErr <- err
	}()

	_, err := c.ReceiveWithDeadline(time.Now().Add(50 * time.Millisecond))
	assertTimeoutError(t, err)
	assert.Nil(t, <-writeErr)
}

func TestReceiveWithDeadlineRemainsAbsoluteAcrossMessages(t *testing.T) {
	clientConn, serverConn := net.Pipe()
	defer clientConn.Close()
	defer serverConn.Close()

	c := New(clientConn)
	deadline := time.Now().Add(250 * time.Millisecond)
	writeErr := make(chan error, 1)
	go func() {
		_, err := New(serverConn).Write([]byte("first"))
		writeErr <- err
	}()

	data, err := c.ReceiveWithDeadline(deadline)
	assert.NoError(t, err)
	assert.Equal(t, []byte("first"), data)
	assert.NoError(t, <-writeErr)

	time.Sleep(150 * time.Millisecond)
	started := time.Now()
	_, err = c.ReceiveWithDeadline(deadline)
	assertTimeoutError(t, err)
	assert.Less(t, time.Since(started), 175*time.Millisecond)
}

func assertTimeoutError(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("expected a timeout error")
	}
	netErr, ok := err.(net.Error)
	if !ok || !netErr.Timeout() {
		t.Fatalf("expected a network timeout, got %T: %v", err, err)
	}
}

func BenchmarkFrameWrite(b *testing.B) {
	payload := bytes.Repeat([]byte("croc"), 8*1024)
	b.ReportAllocs()
	b.SetBytes(int64(len(payload)))
	b.Run("legacy-concatenate", func(b *testing.B) {
		benchmarkFrameWriter(b, len(payload), func(connection net.Conn) error {
			frame := bytes.NewBuffer(make([]byte, 0, len(payload)+8))
			frame.Write(MAGIC_BYTES)
			if err := binary.Write(frame, binary.LittleEndian, uint32(len(payload))); err != nil {
				return err
			}
			frame.Write(payload)
			_, err := connection.Write(frame.Bytes())
			return err
		})
	})
	b.Run("vectored-header-payload", func(b *testing.B) {
		benchmarkFrameWriter(b, len(payload), func(connection net.Conn) error {
			_, err := (&Comm{connection: connection}).Write(payload)
			return err
		})
	})
}

func benchmarkFrameWriter(b *testing.B, payloadSize int, write func(net.Conn) error) {
	listener, dialer := startTestRelay(b)
	ctx := quictransport.WithDialer(context.Background(), dialer)
	connection, err := dialer.DialStream(ctx, listener.Addr().String(), "127.0.0.1")
	if err != nil {
		b.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		// The relay sees the stream once the first frame arrives.
		server, acceptErr := listener.Accept()
		if acceptErr != nil {
			done <- acceptErr
			return
		}
		defer server.Close()
		frame := make([]byte, payloadSize+8)
		for range b.N {
			if _, readErr := io.ReadFull(server, frame); readErr != nil {
				done <- readErr
				return
			}
		}
		done <- nil
	}()
	b.ResetTimer()
	for range b.N {
		if err = write(connection); err != nil {
			b.Fatal(err)
		}
	}
	b.StopTimer()
	if err = <-done; err != nil {
		b.Fatal(err)
	}
	connection.Close()
}
