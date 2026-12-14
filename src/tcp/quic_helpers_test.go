package tcp

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"testing"
	"time"

	"github.com/schollz/croc/v11/src/quictransport"
)

// listenTestStreams stands in for net.Listen("tcp", ...) in the relay tests:
// it accepts the QUIC streams that clients open, one net.Conn per stream.
func listenTestStreams(t testing.TB) (net.Listener, error) {
	t.Helper()
	cert, _, err := quictransport.DefaultServerCertificate()
	if err != nil {
		return nil, err
	}
	listener, err := quictransport.Listen("udp", "127.0.0.1:0", cert, quictransport.ListenOptions{})
	if err != nil {
		return nil, err
	}
	t.Cleanup(func() { _ = listener.Close() })
	return listener, nil
}

// dialTestStream stands in for net.DialTimeout("tcp", ...) in the relay tests:
// it opens one raw bidirectional stream on a new QUIC connection. The relay
// only sees the stream once its first byte arrives (RFC 9000 §2.1: a stream
// is created by the first frame that references it), so a test that needs the
// relay to count the stream must write first; see primeStream.
func dialTestStream(t testing.TB, address string, timeout time.Duration) (net.Conn, error) {
	t.Helper()
	dialer, err := quictransport.NewDialer(quictransport.Trust{}, quictransport.DialerOptions{})
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	conn, err := dialer.DialStream(ctx, address, "127.0.0.1")
	if err != nil {
		return nil, err
	}
	t.Cleanup(func() { dialer.Close(quictransport.CodeInternal, "test cleanup") })
	return conn, nil
}

// primeStream writes prefix, the first bytes the test scenario is about to
// send anyway, so that the relay accepts the stream and counts it as a pending
// handshake before the scenario starts. Under TCP the relay counted a
// connection as soon as it was accepted; a QUIC stream does not exist at the
// relay until data arrives. The returned conn drops prefix from the first
// write, so the bytes on the wire are exactly the scenario's.
func primeStream(t testing.TB, conn net.Conn, prefix []byte) net.Conn {
	t.Helper()
	if _, err := conn.Write(prefix); err != nil {
		t.Fatalf("prime stream: %v", err)
	}
	return &primedConn{Conn: conn, sent: append([]byte(nil), prefix...)}
}

type primedConn struct {
	net.Conn
	sent []byte
}

func (c *primedConn) Write(p []byte) (int, error) {
	if len(c.sent) == 0 {
		return c.Conn.Write(p)
	}
	if !bytes.HasPrefix(p, c.sent) {
		return 0, fmt.Errorf("primed stream: first write %q does not start with primed bytes %q", p, c.sent)
	}
	skip := len(c.sent)
	c.sent = nil
	n, err := c.Conn.Write(p[skip:])
	return n + skip, err
}
