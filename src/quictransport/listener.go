package quictransport

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"os"
	"sync"

	"github.com/quic-go/quic-go"
	"github.com/quic-go/quic-go/qlog"
	log "github.com/schollz/croc/v11/src/logger"
)

// ListenOptions configure a relay listener.
type ListenOptions struct {
	// RequireRetry makes the relay validate every client address with a
	// Retry packet before creating connection state (RFC 9000 §8.1). It costs
	// the client one extra round trip.
	RequireRetry bool
	// RetryAbove makes the relay validate client addresses with a Retry
	// packet while at least this many QUIC handshakes are in progress
	// (requirement S-9). 0 leaves Retry to RequireRetry.
	RetryAbove int
	// MaxConnsPerSource caps the QUIC connections one source IP address may
	// hold open at the same time (requirement S-8); a connection over the
	// cap is refused with CONNECTION_REFUSED. 0 means no cap.
	MaxConnsPerSource int
	// QlogDir, if set, writes one qlog file per QUIC connection into the
	// directory (debugging only; only an explicit flag sets it).
	QlogDir string
	// EnableLive uses LiveRelayConfig, for a relay that serves live rooms.
	EnableLive bool
}

// StreamListener is a net.Listener whose Accept returns the streams that
// clients open on their QUIC connections, in arrival order. It lets croc's
// relay serve loop, written for TCP connections, run unchanged on streams.
type StreamListener struct {
	transport *quic.Transport
	listener  *quic.Listener
	admission *admission
	ctx       context.Context
	cancel    context.CancelFunc
	streams   chan *StreamConn
	wg        sync.WaitGroup
	closeOnce sync.Once
	// acceptDone is closed when acceptConnections has returned.
	acceptDone chan struct{}

	mu    sync.Mutex
	conns map[*quic.Conn]struct{}
}

// shutdownReason is sent in CONNECTION_CLOSE when the relay stops.
const shutdownReason = "relay shutting down"

// Listen binds one UDP socket on address and accepts QUIC connections on it.
// network is "udp", "udp4" or "udp6".
func Listen(network, address string, cert tls.Certificate, opts ListenOptions) (*StreamListener, error) {
	udpAddr, err := net.ResolveUDPAddr(network, address)
	if err != nil {
		return nil, fmt.Errorf("resolve relay UDP address %s: %w", address, err)
	}
	if opts.RetryAbove < 0 || opts.MaxConnsPerSource < 0 {
		return nil, fmt.Errorf("relay admission limits must not be negative")
	}
	packetConn, err := net.ListenUDP(network, udpAddr)
	if err != nil {
		return nil, fmt.Errorf("listen on UDP %s: %w", address, err)
	}
	adm := newAdmission(opts.MaxConnsPerSource, opts.RetryAbove, opts.RequireRetry)
	transport := &quic.Transport{Conn: packetConn, ConnContext: adm.connContext}
	if opts.RequireRetry || opts.RetryAbove > 0 {
		transport.VerifySourceAddress = adm.verifySourceAddress
	}
	conf := RelayConfig()
	if opts.EnableLive {
		conf = LiveRelayConfig()
	}
	if opts.QlogDir != "" {
		if err := os.MkdirAll(opts.QlogDir, 0o700); err != nil {
			_ = packetConn.Close()
			return nil, fmt.Errorf("create qlog directory: %w", err)
		}
		// quic-go's qlog writer reads the directory from QLOGDIR.
		if err := os.Setenv("QLOGDIR", opts.QlogDir); err != nil {
			_ = packetConn.Close()
			return nil, err
		}
		conf.Tracer = qlog.DefaultConnectionTracer
	}
	listener, err := transport.Listen(ServerTLSConfig(cert), conf)
	if err != nil {
		_ = transport.Close()
		_ = packetConn.Close()
		return nil, fmt.Errorf("start QUIC listener on %s: %w", address, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	l := &StreamListener{
		transport:  transport,
		listener:   listener,
		admission:  adm,
		ctx:        ctx,
		cancel:     cancel,
		streams:    make(chan *StreamConn),
		conns:      make(map[*quic.Conn]struct{}),
		acceptDone: make(chan struct{}),
	}
	l.wg.Go(l.acceptConnections)
	return l, nil
}

func (l *StreamListener) acceptConnections() {
	defer close(l.acceptDone)
	for {
		// Not l.ctx: after quic.Listener.Close, Accept first hands out the
		// connections whose handshake already completed and only then
		// returns ErrServerClosed. Close relies on that to close them too.
		conn, err := l.listener.Accept(context.Background())
		if err != nil {
			if !errors.Is(err, quic.ErrServerClosed) {
				log.Debugf("QUIC accept stopped: %v", err)
			}
			return
		}
		// quic-go hands out a connection once its handshake has completed.
		handshakeDone(conn)
		state := conn.ConnectionState()
		log.Debugf("QUIC connection from %s (ALPN %s, GSO %t)", conn.RemoteAddr(), state.TLS.NegotiatedProtocol, state.GSO)
		l.mu.Lock()
		if l.conns == nil { // the listener is closing
			l.mu.Unlock()
			_ = conn.CloseWithError(quic.ApplicationErrorCode(CodePeerLeft), shutdownReason)
			continue
		}
		l.conns[conn] = struct{}{}
		l.mu.Unlock()
		l.wg.Go(func() { l.acceptStreams(conn) })
	}
}

func (l *StreamListener) acceptStreams(conn *quic.Conn) {
	defer func() {
		l.mu.Lock()
		if l.conns != nil {
			delete(l.conns, conn)
		}
		l.mu.Unlock()
	}()
	for {
		stream, err := conn.AcceptStream(l.ctx)
		if err != nil {
			log.Tracef("QUIC connection from %s ended: %v", conn.RemoteAddr(), err)
			return
		}
		sc := newStreamConn(conn, stream, false, nil)
		select {
		case l.streams <- sc:
		case <-l.ctx.Done():
			sc.CloseWithError(CodePeerLeft)
			return
		}
	}
}

// Accept returns the next stream opened by any client.
func (l *StreamListener) Accept() (net.Conn, error) {
	select {
	case sc := <-l.streams:
		return sc, nil
	case <-l.ctx.Done():
		return nil, net.ErrClosed
	}
}

// Close stops accepting and closes every QUIC connection of the listener
// with CONNECTION_CLOSE (code CodePeerLeft), so that clients learn at once
// that the relay is gone. quic.Transport.Close alone would drop the
// connections silently and leave clients waiting for their idle timeout.
func (l *StreamListener) Close() error {
	l.closeOnce.Do(func() {
		// Take the connections before cancelling: cancellation ends the
		// acceptStreams goroutines, which unregister their connection.
		l.mu.Lock()
		conns := l.conns
		l.conns = nil
		l.mu.Unlock()
		// Refuse new handshakes, then let acceptConnections take the
		// connections still in quic-go's accept queue: with l.conns nil it
		// closes each of them with CodePeerLeft.
		_ = l.listener.Close()
		<-l.acceptDone
		l.cancel()
		var wg sync.WaitGroup
		for conn := range conns {
			wg.Go(func() {
				_ = conn.CloseWithError(quic.ApplicationErrorCode(CodePeerLeft), shutdownReason)
			})
		}
		wg.Wait()
		_ = l.transport.Close()
		_ = l.transport.Conn.Close()
	})
	return nil
}

// Addr returns the UDP address of the listener.
func (l *StreamListener) Addr() net.Addr { return l.listener.Addr() }

// Wait blocks until the accept goroutines have stopped (after Close).
func (l *StreamListener) Wait() { l.wg.Wait() }
