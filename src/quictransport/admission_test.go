package quictransport

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/quic-go/quic-go"
)

// waitFor polls cond until it holds or two seconds pass: quic-go releases a
// connection's admission counters from context.AfterFunc, in a goroutine of
// its own.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestAdmissionCountsAndReleases(t *testing.T) {
	a := newAdmission(2, 2, false)
	v4 := &net.UDPAddr{IP: net.ParseIP("192.0.2.1"), Port: 1000}
	mapped := &net.UDPAddr{IP: net.ParseIP("::ffff:192.0.2.1"), Port: 1001}
	other := &net.UDPAddr{IP: net.ParseIP("198.51.100.7"), Port: 1002}
	source := netip.MustParseAddr("192.0.2.1")
	if a.verifySourceAddress(v4) {
		t.Fatal("Retry requested with no handshake in progress")
	}

	admit := func(addr net.Addr) (context.Context, context.CancelFunc, error) {
		parent, cancel := context.WithCancel(context.Background())
		ctx, err := a.connContext(parent, &quic.ClientInfo{RemoteAddr: addr})
		if err != nil {
			cancel()
		}
		return ctx, cancel, err
	}
	ctx1, cancel1, err := admit(v4)
	if err != nil {
		t.Fatal(err)
	}
	defer cancel1()
	// The IPv4-mapped form is the same source.
	_, cancel2, err := admit(mapped)
	if err != nil {
		t.Fatal(err)
	}
	defer cancel2()
	if _, _, err := admit(v4); !errors.Is(err, ErrTooManyConnections) {
		t.Fatalf("third connection from one source: err = %v, want ErrTooManyConnections", err)
	}
	ctx4, cancel4, err := admit(other)
	if err != nil {
		t.Fatalf("another source was refused: %v", err)
	}
	defer cancel4()
	if hs, conns := a.counts(source); hs != 3 || conns != 2 {
		t.Fatalf("counts = %d handshakes, %d connections; want 3 and 2", hs, conns)
	}
	if !a.verifySourceAddress(v4) {
		t.Fatal("no Retry with 3 handshakes in progress and a threshold of 2")
	}

	// Two handshakes complete: one is left, under the threshold.
	ctx1.Value(admissionKey{}).(*admitted).endHandshake()
	ctx4.Value(admissionKey{}).(*admitted).endHandshake()
	ctx4.Value(admissionKey{}).(*admitted).endHandshake() // counted once
	if hs, _ := a.counts(source); hs != 1 {
		t.Fatalf("%d handshakes in progress, want 1", hs)
	}
	if a.verifySourceAddress(v4) {
		t.Fatal("Retry requested under the threshold")
	}

	// Closing a connection frees its place, and a connection that closes
	// during its handshake ends that handshake too.
	cancel1()
	cancel2()
	waitFor(t, "the closed connections to be released", func() bool {
		hs, conns := a.counts(source)
		return hs == 0 && conns == 0
	})
	if _, cancel, err := admit(v4); err != nil {
		t.Fatalf("source refused after its connections closed: %v", err)
	} else {
		cancel()
	}
	if !newAdmission(0, 0, true).verifySourceAddress(v4) {
		t.Fatal("RequireRetry did not ask for a Retry")
	}
	if newAdmission(0, 0, false).verifySourceAddress(v4) {
		t.Fatal("Retry requested with Retry off")
	}
}

func dialRaw(ctx context.Context, t *testing.T, conn net.PacketConn, address string, tlsConf *tls.Config) (*quic.Conn, error) {
	t.Helper()
	tr := &quic.Transport{Conn: conn}
	t.Cleanup(func() { _ = tr.Close() })
	udp, err := net.ResolveUDPAddr("udp", address)
	if err != nil {
		t.Fatal(err)
	}
	return tr.Dial(ctx, udp, tlsConf, ClientConfig())
}

func newUDP(t *testing.T) net.PacketConn {
	t.Helper()
	c, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func TestRelayRefusesConnectionsOverThePerSourceCap(t *testing.T) {
	cert := mustSelfSigned(t)
	l, err := Listen("udp", "127.0.0.1:0", cert, ListenOptions{MaxConnsPerSource: 2})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = l.Close()
		l.Wait()
	})
	address := l.Addr().String()
	tlsConf, err := Trust{Pins: []string{pinOf(cert)}}.clientTLSConfig("127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	ctx := testContext(t)
	var open []*quic.Conn
	for i := range 2 {
		c, err := dialRaw(ctx, t, newUDP(t), address, tlsConf)
		if err != nil {
			t.Fatalf("connection %d: %v", i, err)
		}
		open = append(open, c)
	}
	_, err = dialRaw(ctx, t, newUDP(t), address, tlsConf)
	var te *quic.TransportError
	if !errors.As(err, &te) || te.ErrorCode != quic.ConnectionRefused || !te.Remote {
		t.Fatalf("third connection from 127.0.0.1: err = %v, want CONNECTION_REFUSED from the relay", err)
	}
	if msg := describeDialError(address, err).Error(); !strings.Contains(msg, "refused the QUIC connection") {
		t.Fatalf("dial error does not say the relay refused: %s", msg)
	}

	// Once a connection closes, the source may connect again.
	_ = open[0].CloseWithError(quic.ApplicationErrorCode(CodeCompleted), "done")
	source := netip.MustParseAddr("127.0.0.1")
	waitFor(t, "the relay to release the closed connection", func() bool {
		_, conns := l.admission.counts(source)
		return conns == 1
	})
	c, err := dialRaw(ctx, t, newUDP(t), address, tlsConf)
	if err != nil {
		t.Fatalf("connection after one closed: %v", err)
	}
	_ = c.CloseWithError(quic.ApplicationErrorCode(CodeCompleted), "done")
	_ = open[1].CloseWithError(quic.ApplicationErrorCode(CodeCompleted), "done")
}

// retryCounter counts the Retry packets a client receives: long header
// (bit 0x80) of type 3 (bits 0x30) in QUIC version 1 (RFC 9000 §17.2.5).
type retryCounter struct {
	net.PacketConn
	retries atomic.Int32
}

func (c *retryCounter) ReadFrom(b []byte) (int, net.Addr, error) {
	n, addr, err := c.PacketConn.ReadFrom(b)
	if n > 0 && b[0]&0x80 != 0 && (b[0]&0x30)>>4 == 3 {
		c.retries.Add(1)
	}
	return n, addr, err
}

func TestRetryOnlyAboveTheHandshakeThreshold(t *testing.T) {
	cert := mustSelfSigned(t)
	l, err := Listen("udp", "127.0.0.1:0", cert, ListenOptions{RetryAbove: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = l.Close()
		l.Wait()
	})
	address := l.Addr().String()
	source := netip.MustParseAddr("127.0.0.1")
	tlsConf, err := Trust{Pins: []string{pinOf(cert)}}.clientTLSConfig("127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	ctx := testContext(t)

	// Client A stops before its Finished, so its handshake stays in
	// progress at the relay until released. The deferred release runs before
	// the cleanups close A's transport, which waits for A's handshake: a
	// failing test ends instead of hanging.
	release := make(chan struct{})
	var releaseOnce sync.Once
	releaseA := func() { releaseOnce.Do(func() { close(release) }) }
	defer releaseA()
	slow := tlsConf.Clone()
	verify := slow.VerifyConnection
	slow.VerifyConnection = func(cs tls.ConnectionState) error {
		<-release
		if verify != nil {
			return verify(cs)
		}
		return nil
	}
	aConn := &retryCounter{PacketConn: newUDP(t)}
	aDone := make(chan error, 1)
	go func() {
		c, err := dialRaw(ctx, t, aConn, address, slow)
		if err == nil {
			_ = c.CloseWithError(quic.ApplicationErrorCode(CodeCompleted), "done")
		}
		aDone <- err
	}()
	waitFor(t, "client A's handshake to start at the relay", func() bool {
		hs, _ := l.admission.counts(source)
		return hs == 1
	})

	// At the threshold: client B must answer a Retry, then connects. The
	// relay answers every Initial packet without a token with a Retry, and
	// a ClientHello with the default X25519MLKEM768 key share fills two
	// Initial packets, so B may receive two; it acts on the first only (RFC
	// 9000 §17.2.5.2).
	bConn := &retryCounter{PacketConn: newUDP(t)}
	b, err := dialRaw(ctx, t, bConn, address, tlsConf)
	if err != nil {
		t.Fatalf("client B: %v", err)
	}
	n := bConn.retries.Load()
	t.Logf("client B received %d Retry packets", n)
	if n < 1 {
		t.Fatal("client B connected without a Retry at the threshold")
	}
	_ = b.CloseWithError(quic.ApplicationErrorCode(CodeCompleted), "done")

	releaseA()
	if err := <-aDone; err != nil {
		t.Fatalf("client A: %v", err)
	}
	if n := aConn.retries.Load(); n != 0 {
		t.Fatalf("client A received %d Retry packets, want 0", n)
	}
	waitFor(t, "no handshake in progress", func() bool {
		hs, _ := l.admission.counts(source)
		return hs == 0
	})

	// Under the threshold again: no Retry.
	cConn := &retryCounter{PacketConn: newUDP(t)}
	c, err := dialRaw(ctx, t, cConn, address, tlsConf)
	if err != nil {
		t.Fatalf("client C: %v", err)
	}
	if n := cConn.retries.Load(); n != 0 {
		t.Fatalf("client C received %d Retry packets, want 0", n)
	}
	_ = c.CloseWithError(quic.ApplicationErrorCode(CodeCompleted), "done")
}
