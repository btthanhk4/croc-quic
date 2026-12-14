package quictransport

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"

	"github.com/quic-go/quic-go"
)

// admission is the relay's admission control at the QUIC layer, in front of
// the limits of croc's own relay handshake (src/tcp: pending handshakes,
// first-message timeout, rooms, joins):
//
//   - a cap on the QUIC connections one source IP address may hold open at
//     the same time (requirement S-8);
//   - address validation with a Retry packet while at least retryAbove QUIC
//     handshakes are in progress, or always with requireRetry (S-9; RFC 9000
//     §8.1.2).
//
// quic-go calls verifySourceAddress for every Initial packet that carries no
// valid token, before it keeps any state for it (server.go, handleInitialImpl),
// and connContext for every connection it is about to create. A refusal from
// connContext reaches the client as the transport error CONNECTION_REFUSED.
//
// quic-go cancels the context it passes to connContext when the connection
// closes or its handshake fails (Transport.ConnContext), and the counters of
// a connection are released then. Two paths of quic-go v0.66.0 create no
// running connection after connContext and so never cancel it: a failure of
// the connection ID generator, and a connection ID that is already in use
// when the connection is registered. The first needs crypto/rand to fail;
// the second cannot happen while the server handles Initial packets one at
// a time and looks the ID up first, as it does. Each would leave one count
// behind.
type admission struct {
	maxPerSource int   // 0: no cap
	retryAbove   int64 // 0: Retry only with requireRetry
	requireRetry bool

	handshaking atomic.Int64 // handshakes in progress

	mu        sync.Mutex
	perSource map[netip.Addr]int
}

// ErrTooManyConnections is why the relay refuses a connection from a source
// address that already holds its maximum number of connections.
var ErrTooManyConnections = errors.New("too many QUIC connections from this address")

type admissionKey struct{}

// admitted is one connection's share of the admission counters.
type admitted struct {
	a              *admission
	source         netip.Addr
	handshakeEnded atomic.Bool
}

func newAdmission(maxPerSource, retryAbove int, requireRetry bool) *admission {
	return &admission{
		maxPerSource: maxPerSource,
		retryAbove:   int64(retryAbove),
		requireRetry: requireRetry,
		perSource:    make(map[netip.Addr]int),
	}
}

// verifySourceAddress tells quic-go whether to answer an Initial packet
// without a token with a Retry. The count it reads is the number of
// handshakes in progress when the packet arrives; it can be passed by the
// handshakes that start at the same moment, which only delays Retry by a few
// connections.
func (a *admission) verifySourceAddress(net.Addr) bool {
	return a.requireRetry || (a.retryAbove > 0 && a.handshaking.Load() >= a.retryAbove)
}

// connContext admits a connection, or refuses it when its source address
// already holds maxPerSource connections. Before a Retry the source address
// is not validated and may be spoofed: spoofed connections never complete
// their handshake and are released after the handshake timeout, and while
// many are in progress verifySourceAddress asks for a Retry that a spoofing
// sender cannot answer.
func (a *admission) connContext(ctx context.Context, info *quic.ClientInfo) (context.Context, error) {
	source := sourceAddr(info.RemoteAddr)
	a.mu.Lock()
	if a.maxPerSource > 0 && a.perSource[source] >= a.maxPerSource {
		a.mu.Unlock()
		return nil, fmt.Errorf("%w: %s already holds %d", ErrTooManyConnections, source, a.maxPerSource)
	}
	a.perSource[source]++
	a.mu.Unlock()
	a.handshaking.Add(1)
	c := &admitted{a: a, source: source}
	context.AfterFunc(ctx, c.release)
	return context.WithValue(ctx, admissionKey{}, c), nil
}

// handshakeDone is called for every connection the listener hands out, that
// is once its handshake has completed.
func handshakeDone(conn *quic.Conn) {
	if c, ok := conn.Context().Value(admissionKey{}).(*admitted); ok {
		c.endHandshake()
	}
}

func (c *admitted) endHandshake() {
	if c.handshakeEnded.CompareAndSwap(false, true) {
		c.a.handshaking.Add(-1)
	}
}

func (c *admitted) release() {
	c.endHandshake()
	c.a.mu.Lock()
	defer c.a.mu.Unlock()
	if n := c.a.perSource[c.source]; n > 1 {
		c.a.perSource[c.source] = n - 1
	} else {
		delete(c.a.perSource, c.source)
	}
}

// counts returns the handshakes in progress and the connections held by
// source (for tests).
func (a *admission) counts(source netip.Addr) (handshaking int64, connections int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.handshaking.Load(), a.perSource[source]
}

// sourceAddr is the IP address of addr; an IPv4 address mapped into IPv6
// counts as the IPv4 address.
func sourceAddr(addr net.Addr) netip.Addr {
	if u, ok := addr.(*net.UDPAddr); ok {
		return u.AddrPort().Addr().Unmap()
	}
	if ap, err := netip.ParseAddrPort(addr.String()); err == nil {
		return ap.Addr().Unmap()
	}
	return netip.Addr{}
}
