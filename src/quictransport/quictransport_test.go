package quictransport

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"io"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/quic-go/quic-go"
)

// noApplicationProtocol is the QUIC error code of the TLS alert
// no_application_protocol (120): 0x0100 + 120 (RFC 9001 §4.8 and §8.1).
const noApplicationProtocol = quic.TransportErrorCode(0x0100 + 120)

func mustSelfSigned(t *testing.T) tls.Certificate {
	t.Helper()
	cert, err := GenerateSelfSigned()
	if err != nil {
		t.Fatal(err)
	}
	return cert
}

func pinOf(cert tls.Certificate) string { return Fingerprint(cert.Certificate[0]) }

type testCA struct {
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
	file string
}

// newTestCA creates a private CA and writes its certificate to a PEM file,
// as the lab's dev CA script does.
func newTestCA(t *testing.T) testCA {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "croc-quic test CA"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(file, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	return testCA{cert: cert, key: key, file: file}
}

// issue signs a relay certificate valid for one IP address.
func (ca testCA) issue(t *testing.T, ip string) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject:      pkix.Name{CommonName: "croc-quic test relay"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses:  []net.IP{net.ParseIP(ip)},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, ca.cert, &key.PublicKey, ca.key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

func startListener(t *testing.T, cert tls.Certificate) *StreamListener {
	t.Helper()
	l, err := Listen("udp", "127.0.0.1:0", cert, ListenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = l.Close()
		l.Wait()
	})
	return l
}

// startEchoRelay listens like a relay and echoes every stream back to its
// sender until the sender finishes the stream.
func startEchoRelay(t *testing.T, cert tls.Certificate) string {
	t.Helper()
	l := startListener(t, cert)
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				_, _ = io.Copy(c, c)
				_ = c.Close()
			}()
		}
	}()
	return l.Addr().String()
}

func newTestDialer(t *testing.T, trust Trust) *Dialer {
	t.Helper()
	d, err := NewDialer(trust, DialerOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close(CodeInternal, "test cleanup") })
	return d
}

func testContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func echo(t *testing.T, c net.Conn, msg string) {
	t.Helper()
	if _, err := c.Write([]byte(msg)); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := c.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, len(msg))
	if _, err := io.ReadFull(c, got); err != nil {
		t.Fatalf("read echo: %v", err)
	}
	if string(got) != msg {
		t.Fatalf("echo = %q, want %q", got, msg)
	}
}

func requireCryptoError(t *testing.T, err error) *quic.TransportError {
	t.Helper()
	if err == nil {
		t.Fatal("handshake succeeded, want a TLS failure")
	}
	var te *quic.TransportError
	if !errors.As(err, &te) || !te.ErrorCode.IsCryptoError() {
		t.Fatalf("want a TLS failure (CRYPTO_ERROR), got %v", err)
	}
	return te
}

func TestPinnedSelfSignedRelayIsAccepted(t *testing.T) {
	cert := mustSelfSigned(t)
	address := startEchoRelay(t, cert)
	// The colon form is what `croc relay` prints.
	d := newTestDialer(t, Trust{Pins: []string{FormatFingerprint(pinOf(cert))}})
	s, err := d.DialStream(testContext(t), address, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	echo(t, s, "hello over QUIC")
	state := s.QUICConn().ConnectionState()
	if state.Version != quic.Version1 {
		t.Errorf("QUIC version = %s, want v1", state.Version)
	}
	if state.TLS.Version != tls.VersionTLS13 {
		t.Errorf("TLS version = %#x, want TLS 1.3", state.TLS.Version)
	}
	if state.TLS.NegotiatedProtocol != ALPN {
		t.Errorf("ALPN = %q, want %q", state.TLS.NegotiatedProtocol, ALPN)
	}
	if state.Used0RTT {
		t.Error("0-RTT was used")
	}
}

func TestWrongPinIsRejected(t *testing.T) {
	cert := mustSelfSigned(t)
	address := startEchoRelay(t, cert)
	d := newTestDialer(t, Trust{Pins: []string{pinOf(mustSelfSigned(t))}})
	_, err := d.DialStream(testContext(t), address, "127.0.0.1")
	requireCryptoError(t, err)
	if !strings.Contains(err.Error(), "does not match") {
		t.Errorf("error does not explain the pin mismatch: %v", err)
	}
}

func TestSelfSignedRelayIsRejectedWithoutTrustOption(t *testing.T) {
	// No CA file and no pin: the system roots apply, so a self-signed relay
	// certificate must fail. There is no option that skips verification.
	address := startEchoRelay(t, mustSelfSigned(t))
	d := newTestDialer(t, Trust{})
	_, err := d.DialStream(testContext(t), address, "127.0.0.1")
	requireCryptoError(t, err)
}

func TestPrivateCATrust(t *testing.T) {
	ca := newTestCA(t)
	leaf := ca.issue(t, "127.0.0.1")
	address := startEchoRelay(t, leaf)

	t.Run("chain to the CA file is accepted", func(t *testing.T) {
		d := newTestDialer(t, Trust{CAFile: ca.file})
		s, err := d.DialStream(testContext(t), address, "127.0.0.1")
		if err != nil {
			t.Fatal(err)
		}
		echo(t, s, "private CA")
	})
	t.Run("name mismatch is rejected", func(t *testing.T) {
		d := newTestDialer(t, Trust{CAFile: ca.file})
		_, err := d.DialStream(testContext(t), address, "relay.example")
		requireCryptoError(t, err)
	})
	t.Run("another CA is rejected", func(t *testing.T) {
		d := newTestDialer(t, Trust{CAFile: newTestCA(t).file})
		_, err := d.DialStream(testContext(t), address, "127.0.0.1")
		requireCryptoError(t, err)
	})
	t.Run("CA and pin must both match", func(t *testing.T) {
		d := newTestDialer(t, Trust{CAFile: ca.file, Pins: []string{pinOf(mustSelfSigned(t))}})
		_, err := d.DialStream(testContext(t), address, "127.0.0.1")
		requireCryptoError(t, err)

		d = newTestDialer(t, Trust{CAFile: ca.file, Pins: []string{pinOf(leaf)}})
		s, err := d.DialStream(testContext(t), address, "127.0.0.1")
		if err != nil {
			t.Fatal(err)
		}
		echo(t, s, "CA and pin")
	})
	t.Run("pin with the wrong name still fails the CA check", func(t *testing.T) {
		d := newTestDialer(t, Trust{CAFile: ca.file, Pins: []string{pinOf(leaf)}})
		_, err := d.DialStream(testContext(t), address, "relay.example")
		requireCryptoError(t, err)
	})
}

func TestALPNMismatchIsRejected(t *testing.T) {
	cert := mustSelfSigned(t)

	t.Run("relay refuses a client without croc-quic/1", func(t *testing.T) {
		address := startEchoRelay(t, cert)
		conf := &tls.Config{
			MinVersion: tls.VersionTLS13,
			NextProtos: []string{"h3"},
			ServerName: "127.0.0.1",
			RootCAs:    x509.NewCertPool(),
		}
		leaf, err := x509.ParseCertificate(cert.Certificate[0])
		if err != nil {
			t.Fatal(err)
		}
		conf.RootCAs.AddCert(leaf)
		conn, err := quic.DialAddr(testContext(t), address, conf, ClientConfig())
		if err == nil {
			_ = conn.CloseWithError(0, "")
		}
		if te := requireCryptoError(t, err); te.ErrorCode != noApplicationProtocol {
			t.Fatalf("error code = %s, want no_application_protocol (0x178)", te.ErrorCode)
		}
	})
	t.Run("client refuses a server without croc-quic/1", func(t *testing.T) {
		conf := ServerTLSConfig(cert)
		conf.NextProtos = []string{"h3"}
		ln, err := quic.ListenAddr("127.0.0.1:0", conf, RelayConfig())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = ln.Close() })
		go func() {
			for {
				if _, err := ln.Accept(context.Background()); err != nil {
					return
				}
			}
		}()
		d := newTestDialer(t, Trust{Pins: []string{pinOf(cert)}})
		_, err = d.DialStream(testContext(t), ln.Addr().String(), "127.0.0.1")
		if te := requireCryptoError(t, err); te.ErrorCode != noApplicationProtocol {
			t.Fatalf("error code = %s, want no_application_protocol (0x178)", te.ErrorCode)
		}
	})
}

func TestStreamsShareOneConnectionAndCloseIndependently(t *testing.T) {
	cert := mustSelfSigned(t)
	address := startEchoRelay(t, cert)
	d := newTestDialer(t, Trust{Pins: []string{pinOf(cert)}})
	ctx := testContext(t)
	a, err := d.DialStream(ctx, address, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	b, err := d.DialStream(ctx, address, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	if a.QUICConn() != b.QUICConn() {
		t.Fatal("two streams to one relay used two QUIC connections")
	}
	echo(t, a, "stream a")
	echo(t, b, "stream b")

	// Aborting one stream (RESET_STREAM + STOP_SENDING) must not close the
	// connection or the other streams (requirement D7).
	a.CloseWithError(CodeUserCancel)
	echo(t, b, "b is still open")
	if err := b.QUICConn().Context().Err(); err != nil {
		t.Fatalf("closing one stream closed the connection: %v", context.Cause(b.QUICConn().Context()))
	}
	c, err := d.DialStream(ctx, address, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	if c.QUICConn() != b.QUICConn() {
		t.Fatal("a new stream did not reuse the open connection")
	}
	echo(t, c, "stream c")
	if _, err := a.Write([]byte("x")); err == nil {
		t.Fatal("write on a closed stream succeeded")
	}
}

// Experiment E5 compares one connection with N streams against N
// connections with one stream each; the latter is ConnPerStream.
func TestConnPerStreamUsesSeparateConnections(t *testing.T) {
	cert := mustSelfSigned(t)
	address := startEchoRelay(t, cert)
	d, err := NewDialer(Trust{Pins: []string{pinOf(cert)}}, DialerOptions{ConnPerStream: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close(CodeCompleted, "test finished") })
	ctx := testContext(t)
	seen := make(map[*quic.Conn]bool)
	for i := range 3 {
		s, err := d.DialStream(ctx, address, "127.0.0.1")
		if err != nil {
			t.Fatal(err)
		}
		echo(t, s, "stream "+strconv.Itoa(i))
		if seen[s.QUICConn()] {
			t.Fatalf("stream %d reused a connection in connection-per-stream mode", i)
		}
		seen[s.QUICConn()] = true
	}
	if n := len(d.Stats()); n != 3 {
		t.Fatalf("dialer holds %d connections, want 3", n)
	}
}

func TestStreamResetCarriesApplicationCode(t *testing.T) {
	cert := mustSelfSigned(t)
	l := startListener(t, cert)
	go func() {
		c, err := l.Accept()
		if err != nil {
			return
		}
		_, _ = io.ReadFull(c, make([]byte, 1))
		c.(*StreamConn).CloseWithError(CodeAuthFailed)
	}()
	d := newTestDialer(t, Trust{Pins: []string{pinOf(cert)}})
	s, err := d.DialStream(testContext(t), l.Addr().String(), "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Write([]byte("x")); err != nil {
		t.Fatal(err)
	}
	if err := s.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	_, err = s.Read(make([]byte, 1))
	var closed *ClosedError
	if !errors.As(err, &closed) || !closed.HasCode || !closed.Remote || closed.Code != CodeAuthFailed {
		t.Fatalf("read error = %v, want a remote reset with code %d", err, CodeAuthFailed)
	}
	if code, abort := CodeFromError(err); code != CodeAuthFailed || !abort {
		t.Fatalf("CodeFromError = (%d, %t), want (%d, true)", code, abort, CodeAuthFailed)
	}
	if err := s.QUICConn().Context().Err(); err != nil {
		t.Fatal("a stream reset closed the connection")
	}
}

func TestDialerCloseSendsConnectionCloseCode(t *testing.T) {
	cert := mustSelfSigned(t)
	l := startListener(t, cert)
	cause := make(chan error, 1)
	go func() {
		c, err := l.Accept()
		if err != nil {
			cause <- err
			return
		}
		if _, err := c.Write([]byte("y")); err != nil {
			cause <- err
			return
		}
		ctx := c.(*StreamConn).QUICConn().Context()
		<-ctx.Done()
		cause <- context.Cause(ctx)
	}()
	d := newTestDialer(t, Trust{Pins: []string{pinOf(cert)}})
	s, err := d.DialStream(testContext(t), l.Addr().String(), "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Write([]byte("x")); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadFull(s, make([]byte, 1)); err != nil {
		t.Fatal(err)
	}
	d.Close(CodeUserCancel, "cancelled by user")
	select {
	case err := <-cause:
		var appErr *quic.ApplicationError
		if !errors.As(err, &appErr) || !appErr.Remote || appErr.ErrorCode != quic.ApplicationErrorCode(CodeUserCancel) {
			t.Fatalf("relay saw %v, want CONNECTION_CLOSE with application code %d", err, CodeUserCancel)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the relay did not see the connection close")
	}
}

func TestListenerCloseTellsClientsAtOnce(t *testing.T) {
	cert := mustSelfSigned(t)
	l, err := Listen("udp", "127.0.0.1:0", cert, ListenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	accepted := make(chan net.Conn, 1)
	go func() {
		c, err := l.Accept()
		if err == nil {
			accepted <- c
		}
	}()
	d := newTestDialer(t, Trust{Pins: []string{pinOf(cert)}})
	s, err := d.DialStream(testContext(t), l.Addr().String(), "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Write([]byte("x")); err != nil {
		t.Fatal(err)
	}
	select {
	case <-accepted:
	case <-time.After(5 * time.Second):
		t.Fatal("relay did not accept the stream")
	}
	started := time.Now()
	_ = l.Close()
	l.Wait()
	if err := s.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	_, err = s.Read(make([]byte, 1))
	var closed *ClosedError
	if !errors.As(err, &closed) || !closed.Remote || closed.Code != CodePeerLeft {
		t.Fatalf("read after relay shutdown = %v, want CONNECTION_CLOSE with code %d", err, CodePeerLeft)
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("client learned of the shutdown after %s", elapsed)
	}
}

func TestGracefulCloseDeliversTheLastMessage(t *testing.T) {
	cert := mustSelfSigned(t)
	l := startListener(t, cert)
	received := make(chan []byte, 1)
	go func() {
		c, err := l.Accept()
		if err != nil {
			return
		}
		b, _ := io.ReadAll(c) // until FIN
		received <- b
		_ = c.Close()
	}()
	d := newTestDialer(t, Trust{Pins: []string{pinOf(cert)}})
	s, err := d.DialStream(testContext(t), l.Addr().String(), "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	want := bytes.Repeat([]byte("last message "), 10000)
	if _, err := s.Write(want); err != nil {
		t.Fatal(err)
	}
	// Close the stream and, right away, the whole connection: the dialer
	// must deliver the queued data and FIN before CONNECTION_CLOSE.
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	d.Close(CodeCompleted, "done")
	select {
	case got := <-received:
		if !bytes.Equal(got, want) {
			t.Fatalf("relay received %d bytes, want %d", len(got), len(want))
		}
	case <-time.After(5 * time.Second):
		t.Fatal("relay did not receive the stream's FIN")
	}
	select {
	case <-s.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("client stream did not finish")
	}
}

// net.Conn requires Close to unblock a pending Read. croc relies on it: it
// aborts a relay handshake by closing the stream when the user cancels.
func TestCloseInterruptsABlockedRead(t *testing.T) {
	cert := mustSelfSigned(t)
	l := startListener(t, cert)
	relayDone := make(chan []byte, 1)
	go func() {
		c, err := l.Accept()
		if err != nil {
			return
		}
		// Read everything until FIN without ever answering, then finish.
		b, _ := io.ReadAll(c)
		relayDone <- b
		_ = c.Close()
	}()
	d := newTestDialer(t, Trust{Pins: []string{pinOf(cert)}})
	s, err := d.DialStream(testContext(t), l.Addr().String(), "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	readErr := make(chan error, 1)
	go func() {
		_, err := s.Read(make([]byte, 1))
		readErr <- err
	}()
	time.Sleep(100 * time.Millisecond) // let the Read block
	started := time.Now()
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-readErr:
		if !errors.Is(err, net.ErrClosed) {
			t.Fatalf("blocked Read returned %v, want net.ErrClosed", err)
		}
		if elapsed := time.Since(started); elapsed > 500*time.Millisecond {
			t.Fatalf("blocked Read returned %s after Close", elapsed)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Close did not unblock a pending Read")
	}
	// The stream is still finished gracefully: the relay gets the data and
	// FIN, answers with its own FIN, and the client stream drains.
	select {
	case got := <-relayDone:
		if string(got) != "hello" {
			t.Fatalf("relay received %q, want %q", got, "hello")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("relay did not receive FIN")
	}
	select {
	case <-s.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("client stream did not finish draining")
	}
	// Deadlines set after Close cannot undo the drain or reopen the stream.
	if err := s.SetDeadline(time.Time{}); err != nil {
		t.Fatalf("SetDeadline after Close = %v", err)
	}
	if _, err := s.Read(make([]byte, 1)); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("Read after Close = %v, want net.ErrClosed", err)
	}
}

func TestUnreachableRelayErrorNamesUDP(t *testing.T) {
	// A UDP socket that never answers stands in for a relay behind a
	// firewall that drops UDP.
	silent, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer silent.Close()
	d := newTestDialer(t, Trust{Pins: []string{strings.Repeat("ab", 32)}})

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	_, err = d.DialStream(ctx, silent.LocalAddr().String(), "127.0.0.1")
	if err == nil || !strings.Contains(err.Error(), "UDP") || !strings.Contains(err.Error(), "does not fall back to TCP") {
		t.Fatalf("error = %v, want one that names UDP and rules out a TCP fallback", err)
	}

	// The same holds for a stream that waits for a connection opened ahead.
	ahead, stop := context.WithCancel(context.Background())
	opened := make(chan struct{})
	go func() {
		defer close(opened)
		_ = d.Connect(ahead, silent.LocalAddr().String(), "127.0.0.1")
	}()
	for waiting := false; !waiting; time.Sleep(time.Millisecond) {
		d.mu.Lock()
		waiting = len(d.conns) > 0
		d.mu.Unlock()
	}
	ctx, cancel = context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	_, err = d.DialStream(ctx, silent.LocalAddr().String(), "127.0.0.1")
	if err == nil || !strings.Contains(err.Error(), "UDP") || !strings.Contains(err.Error(), "does not fall back to TCP") {
		t.Fatalf("error while the connection opens = %v, want one that names UDP and rules out a TCP fallback", err)
	}
	stop()
	<-opened

	if testing.Short() {
		t.Skip("the handshake timeout check takes HandshakeIdleTimeout")
	}
	// Without a caller deadline the QUIC handshake timeout must end the
	// attempt within 15 s (requirement QO-2).
	started := time.Now()
	_, err = d.DialStream(context.Background(), silent.LocalAddr().String(), "127.0.0.1")
	elapsed := time.Since(started)
	if err == nil || !strings.Contains(err.Error(), "UDP") {
		t.Fatalf("error = %v, want one that names UDP", err)
	}
	if elapsed > 15*time.Second {
		t.Fatalf("unreachable relay reported after %s, want at most 15 s", elapsed)
	}
	t.Logf("unreachable relay reported after %s: %v", elapsed.Round(time.Millisecond), err)
}

func TestKeyLogIsWrittenOnlyWhenRequested(t *testing.T) {
	cert := mustSelfSigned(t)
	address := startEchoRelay(t, cert)

	conf, err := Trust{Pins: []string{pinOf(cert)}}.clientTLSConfig("127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	if conf.KeyLogWriter != nil {
		t.Fatal("a key log writer was set without --tls-keylog")
	}

	path := filepath.Join(t.TempDir(), "keys.log")
	d := newTestDialer(t, Trust{Pins: []string{pinOf(cert)}, KeyLogFile: path})
	s, err := d.DialStream(testContext(t), address, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	echo(t, s, "keylog")
	d.Close(CodeCompleted, "done")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(b, []byte("CLIENT_HANDSHAKE_TRAFFIC_SECRET")) {
		t.Fatal("key log has no TLS 1.3 secrets")
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if perm := info.Mode().Perm(); perm != 0o600 {
			t.Fatalf("key log permissions = %o, want 600", perm)
		}
	}
}

func TestClientTLSConfigNeverSkipsVerification(t *testing.T) {
	conf, err := Trust{}.clientTLSConfig("relay.example")
	if err != nil {
		t.Fatal(err)
	}
	if conf.InsecureSkipVerify {
		t.Fatal("default trust skips certificate verification")
	}
	if conf.MinVersion != tls.VersionTLS13 {
		t.Fatalf("MinVersion = %#x, want TLS 1.3", conf.MinVersion)
	}
	if conf.ClientSessionCache != nil {
		t.Fatal("a session cache enables resumption and 0-RTT")
	}
	if len(conf.NextProtos) != 1 || conf.NextProtos[0] != ALPN {
		t.Fatalf("NextProtos = %v, want [%s]", conf.NextProtos, ALPN)
	}
	// Pin mode replaces chain verification with the pin check; it must never
	// turn verification off without installing that check.
	pinned, err := Trust{Pins: []string{strings.Repeat("ab", 32)}}.clientTLSConfig("relay.example")
	if err != nil {
		t.Fatal(err)
	}
	if pinned.VerifyConnection == nil {
		t.Fatal("pin mode has no VerifyConnection check")
	}
	if _, err := (Trust{Pins: []string{"not-a-pin"}}).clientTLSConfig("relay.example"); err == nil {
		t.Fatal("an invalid pin was accepted")
	}
}

func TestQUICConfigs(t *testing.T) {
	relay, client := RelayConfig(), ClientConfig()
	if relay.Allow0RTT {
		t.Fatal("the relay accepts 0-RTT")
	}
	for name, conf := range map[string]*quic.Config{"client": client, "relay": relay} {
		if len(conf.Versions) != 1 || conf.Versions[0] != quic.Version1 {
			t.Errorf("%s versions = %v, want only QUIC v1", name, conf.Versions)
		}
		// Requirement D9: windows at least the largest lab BDP (12.5 MB).
		if conf.MaxStreamReceiveWindow < 12_500_000 || conf.MaxConnectionReceiveWindow < 12_500_000 {
			t.Errorf("%s receive windows below the 12.5 MB BDP", name)
		}
		if conf.HandshakeIdleTimeout*2 > 15*time.Second {
			t.Errorf("%s handshake may outlast the 15 s of QO-2", name)
		}
	}
	if client.MaxIncomingStreams >= 0 || client.MaxIncomingUniStreams >= 0 {
		t.Error("clients must not accept streams from the relay")
	}
	if relay.MaxIncomingStreams < 1+MaxStreams {
		t.Errorf("relay allows %d streams per connection, want at least %d", relay.MaxIncomingStreams, 1+MaxStreams)
	}
}

func TestNormalizePin(t *testing.T) {
	digest := strings.Repeat("0a", 32)
	for _, in := range []string{
		digest,
		strings.ToUpper(digest),
		"sha256:" + digest,
		FormatFingerprint(digest),
		" SHA256 Fingerprint=" + FormatFingerprint(digest) + "\n",
	} {
		got, err := NormalizePin(in)
		if err != nil || got != digest {
			t.Errorf("NormalizePin(%q) = %q, %v", in, got, err)
		}
	}
	for _, in := range []string{"", "abcd", strings.Repeat("zz", 32), digest + "00"} {
		if _, err := NormalizePin(in); err == nil {
			t.Errorf("NormalizePin(%q) accepted an invalid pin", in)
		}
	}
	pins, err := ParsePins(digest + ", " + FormatFingerprint(strings.Repeat("ff", 32)) + ",")
	if err != nil || len(pins) != 2 || pins[1] != strings.Repeat("ff", 32) {
		t.Fatalf("ParsePins = %v, %v", pins, err)
	}
}

func TestCodeFromError(t *testing.T) {
	for _, tc := range []struct {
		name  string
		err   error
		code  Code
		abort bool
	}{
		{"finished", nil, CodeCompleted, false},
		{"FIN", io.EOF, CodeCompleted, false},
		{"peer reset", &ClosedError{Code: CodeAuthFailed, HasCode: true, Remote: true}, CodeAuthFailed, true},
		{"stop sending after completion", &ClosedError{Code: CodeCompleted, HasCode: true}, CodeCompleted, false},
		{"idle timeout", &ClosedError{Code: CodeTimeout, Err: &quic.IdleTimeoutError{}}, CodeTimeout, true},
		{"read deadline", os.ErrDeadlineExceeded, CodeTimeout, true},
		{"anything else", errors.New("boom"), CodePeerLeft, true},
	} {
		code, abort := CodeFromError(tc.err)
		if code != tc.code || abort != tc.abort {
			t.Errorf("%s: CodeFromError = (%d, %t), want (%d, %t)", tc.name, code, abort, tc.code, tc.abort)
		}
	}
	if CodeAuthFailed.String() != "authentication failed" || Code(99).String() != "unknown" {
		t.Error("unexpected code names")
	}
}

// TestInitialReceiveWindows: only a client of a file transfer opens large
// windows at once. At the relay they would multiply with the clients.
func TestInitialReceiveWindows(t *testing.T) {
	for _, tc := range []struct {
		name string
		conf *quic.Config
		want uint64
	}{
		{"client", ClientConfig(), ClientInitialReceiveWindow},
		{"live client", LiveClientConfig(), InitialConnectionReceiveWindow},
		{"relay", RelayConfig(), InitialConnectionReceiveWindow},
		{"live relay", LiveRelayConfig(), InitialConnectionReceiveWindow},
	} {
		if tc.conf.InitialStreamReceiveWindow != tc.want || tc.conf.InitialConnectionReceiveWindow != tc.want {
			t.Errorf("%s: initial windows %d and %d, want %d", tc.name,
				tc.conf.InitialStreamReceiveWindow, tc.conf.InitialConnectionReceiveWindow, tc.want)
		}
	}
}

func TestCongestionFlows(t *testing.T) {
	t.Setenv(CongestionFlowsEnv, "")
	if c := ClientConfig().CongestionFlows; c != CongestionFlows {
		t.Fatalf("client emulates %d flows, want %d", c, CongestionFlows)
	}
	if c := LiveRelayConfig().CongestionFlows; c != CongestionFlows {
		t.Fatalf("live relay emulates %d flows, want %d", c, CongestionFlows)
	}
	if c := LiveClientConfig().CongestionFlows; c != 1 {
		t.Fatalf("live client emulates %d flows, want 1", c)
	}
	t.Setenv(CongestionFlowsEnv, "1")
	if c := RelayConfig().CongestionFlows; c != 1 {
		t.Fatalf("override ignored: %d", c)
	}
	t.Setenv(CongestionFlowsEnv, "99")
	if c := RelayConfig().CongestionFlows; c != CongestionFlows {
		t.Fatalf("out-of-range override accepted: %d", c)
	}
}
