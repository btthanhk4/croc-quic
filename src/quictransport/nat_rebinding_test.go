package quictransport

import (
	"errors"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// rebindingNAT forwards UDP between one client and the relay, like a NAT.
// rebind() moves the relay-facing side to a new local port, as a NAT that
// drops its binding does: the relay then sees the client at a new address.
type rebindingNAT struct {
	t      *testing.T
	inside *net.UDPConn // the client sends here
	relay  *net.UDPAddr
	lose   atomic.Int64 // of the packets to the relay, the next ones

	mu      sync.Mutex
	client  *net.UDPAddr
	outside *net.UDPConn // current relay-facing socket
	all     []*net.UDPConn
}

func newRebindingNAT(t *testing.T, relayAddress string) *rebindingNAT {
	t.Helper()
	relay, err := net.ResolveUDPAddr("udp", relayAddress)
	if err != nil {
		t.Fatal(err)
	}
	inside, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	n := &rebindingNAT{t: t, inside: inside, relay: relay}
	n.rebind()
	go n.clientToRelay()
	t.Cleanup(func() {
		_ = inside.Close()
		n.mu.Lock()
		defer n.mu.Unlock()
		for _, c := range n.all {
			_ = c.Close()
		}
	})
	return n
}

func (n *rebindingNAT) addr() string { return n.inside.LocalAddr().String() }

// rebind opens a new relay-facing socket and returns its local address.
func (n *rebindingNAT) rebind() *net.UDPAddr {
	n.t.Helper()
	outside, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		n.t.Fatal(err)
	}
	n.mu.Lock()
	n.outside = outside
	n.all = append(n.all, outside)
	n.mu.Unlock()
	go n.relayToClient(outside)
	return outside.LocalAddr().(*net.UDPAddr)
}

func (n *rebindingNAT) loseNext(packets int64) { n.lose.Store(packets) }

func (n *rebindingNAT) clientToRelay() {
	buf := make([]byte, 65536)
	for {
		size, from, err := n.inside.ReadFromUDP(buf)
		if err != nil {
			return
		}
		n.mu.Lock()
		n.client = from
		outside := n.outside
		n.mu.Unlock()
		if n.lose.Load() > 0 {
			n.lose.Add(-1)
			continue
		}
		_, _ = outside.WriteToUDP(buf[:size], n.relay)
	}
}

// relayToClient forwards what the relay sends to one relay-facing socket,
// old or new, back to the client.
func (n *rebindingNAT) relayToClient(outside *net.UDPConn) {
	buf := make([]byte, 65536)
	for {
		size, _, err := outside.ReadFromUDP(buf)
		if err != nil {
			return
		}
		n.mu.Lock()
		client := n.client
		n.mu.Unlock()
		if client != nil {
			_, _ = n.inside.WriteToUDP(buf[:size], client)
		}
	}
}

// TestNATRebindingKeepsTheStream checks RFC 9000 §9.3 as croc-quic uses it
// (docs/rfc-compliance.md, row 17): when a NAT between client and relay
// changes the client's source port in the middle of a stream, the same
// stream goes on, and quic-go at the relay, once it has validated the new
// path (PATH_CHALLENGE/PATH_RESPONSE), reports the new client address.
func TestNATRebindingKeepsTheStream(t *testing.T) {
	cert := mustSelfSigned(t)
	l := startListener(t, cert)
	accepted := make(chan net.Conn, 1)
	go func() {
		c, err := l.Accept()
		if err != nil {
			return
		}
		accepted <- c
		_, _ = io.Copy(c, c) // echo until the client finishes the stream
		_ = c.Close()
	}()

	nat := newRebindingNAT(t, l.Addr().String())
	d := newTestDialer(t, Trust{Pins: []string{pinOf(cert)}})
	c, err := d.DialStream(testContext(t), nat.addr(), "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	echo(t, c, "before rebinding")
	relaySide := <-accepted
	before := relaySide.RemoteAddr().String()

	newAddr := nat.rebind()
	echo(t, c, "after rebinding")
	// The relay switches its path after the PATH_RESPONSE, which may come
	// just after the echo: wait for it.
	deadline := time.Now().Add(3 * time.Second)
	for relaySide.RemoteAddr().String() != newAddr.String() {
		if time.Now().After(deadline) {
			t.Fatalf("relay reports %s 3 s after the NAT moved from %s to %s", relaySide.RemoteAddr(), before, newAddr)
		}
		time.Sleep(10 * time.Millisecond)
	}
	echo(t, c, "on the new path")
	t.Logf("relay saw the client at %s, then at %s", before, relaySide.RemoteAddr())
}

// TestCancelSurvivesLostPackets: the relay learns that the user has cancelled
// even if the packets that say so get lost, as they do at a bottleneck whose
// queue is full. Nobody repeats a CONNECTION_CLOSE.
func TestCancelSurvivesLostPackets(t *testing.T) {
	cert := mustSelfSigned(t)
	l := startListener(t, cert)
	ended := make(chan error, 1)
	go func() {
		c, err := l.Accept()
		if err != nil {
			ended <- err
			return
		}
		_, err = io.Copy(c, c)
		if code, abort := CodeFromError(err); abort {
			c.(*StreamConn).CloseWithError(code) // as the relay does
		}
		ended <- err
	}()
	nat := newRebindingNAT(t, l.Addr().String())
	d := newTestDialer(t, Trust{Pins: []string{pinOf(cert)}})
	c, err := d.DialStream(testContext(t), nat.addr(), "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	echo(t, c, "before")
	nat.loseNext(3)
	started := time.Now()
	d.Close(CodeUserCancel, "cancelled by user")
	if took := time.Since(started); took > 1500*time.Millisecond {
		t.Errorf("closing took %s", took)
	}
	select {
	case err := <-ended:
		var closed *ClosedError
		if !errors.As(err, &closed) || closed.Code != CodeUserCancel {
			t.Fatalf("the relay saw %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the relay was not told")
	}
	if lost := nat.lose.Load(); lost > 0 {
		t.Fatalf("%d packets fewer than expected", lost)
	}
}
