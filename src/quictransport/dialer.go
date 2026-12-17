package quictransport

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"os"
	"sync"
	"time"

	"github.com/quic-go/quic-go"
	"github.com/quic-go/quic-go/qlog"
	"github.com/schollz/croc/v11/src/benchtiming"
	log "github.com/schollz/croc/v11/src/logger"
)

// DialerOptions are optional settings of a Dialer.
type DialerOptions struct {
	// QlogDir, if set, writes one qlog file per QUIC connection into the
	// directory. Only an explicit flag sets it.
	QlogDir string
	// ConnPerStream opens every stream on a QUIC connection of its own, as
	// croc v11 opens one TCP connection per channel. It exists only for
	// experiment E5 (N connections x 1 stream); the normal mode shares one
	// connection per relay (design decision D1).
	ConnPerStream bool
	// EnableLive uses LiveClientConfig: unidirectional streams from the
	// relay and datagrams, for live streaming.
	EnableLive bool
}

// Dialer opens streams to relays. It keeps one QUIC connection per relay
// address and opens every stream of a transfer on that connection, so one
// transfer costs one QUIC handshake per relay.
type Dialer struct {
	trust    Trust
	quicConf *quic.Config
	// connPerStream: see DialerOptions.ConnPerStream. connSeq numbers the
	// connections so that each gets its own pool key.
	connPerStream bool
	connSeq       int

	// closing makes a second Close wait for the first.
	closing sync.Mutex

	mu      sync.Mutex
	conns   map[string]*dialEntry
	streams map[*StreamConn]struct{}
	tlsConf []*tls.Config

	// cancelCtx, once done, turns every graceful stream close into an abort
	// with CodeUserCancel (see CancelWith).
	cancelCtx context.Context
	// failCode, while failed is set, turns every graceful stream close into
	// an abort with that code (see FailWith).
	failed   bool
	failCode Code
}

type dialEntry struct {
	done chan struct{}
	conn *quic.Conn
	err  error
}

// NewDialer creates a dialer. A zero trust uses DefaultTrust().
func NewDialer(trust Trust, opts DialerOptions) (*Dialer, error) {
	if trust.IsZero() {
		trust = DefaultTrust()
	}
	for _, pin := range trust.Pins {
		if _, err := NormalizePin(pin); err != nil {
			return nil, err
		}
	}
	conf := ClientConfig()
	if opts.EnableLive {
		conf = LiveClientConfig()
	}
	if opts.QlogDir != "" {
		if err := os.MkdirAll(opts.QlogDir, 0o700); err != nil {
			return nil, fmt.Errorf("create qlog directory: %w", err)
		}
		// quic-go's qlog writer reads the directory from QLOGDIR.
		if err := os.Setenv("QLOGDIR", opts.QlogDir); err != nil {
			return nil, err
		}
		conf.Tracer = qlog.DefaultConnectionTracer
	}
	return &Dialer{
		trust:         trust,
		quicConf:      conf,
		connPerStream: opts.ConnPerStream,
		conns:         make(map[string]*dialEntry),
		streams:       make(map[*StreamConn]struct{}),
	}, nil
}

type dialerContextKey struct{}

// WithDialer attaches a dialer to ctx. Every relay stream dialed with ctx (or
// a context derived from it) uses that dialer's connections.
func WithDialer(ctx context.Context, d *Dialer) context.Context {
	if d == nil {
		return ctx
	}
	return context.WithValue(ctx, dialerContextKey{}, d)
}

var (
	defaultDialerOnce sync.Once
	defaultDialer     *Dialer
	defaultDialerErr  error
)

// DialerFrom returns the dialer attached to ctx, or the process default dialer.
func DialerFrom(ctx context.Context) (*Dialer, error) {
	if ctx != nil {
		if d, ok := ctx.Value(dialerContextKey{}).(*Dialer); ok && d != nil {
			return d, nil
		}
	}
	defaultDialerOnce.Do(func() {
		defaultDialer, defaultDialerErr = NewDialer(Trust{}, DialerOptions{})
	})
	return defaultDialer, defaultDialerErr
}

// DialStream opens a new bidirectional stream to the relay at address (an
// IP:port), reusing the dialer's connection to it when one is open.
// serverName is the name the relay certificate must match.
func (d *Dialer) DialStream(ctx context.Context, address, serverName string) (*StreamConn, error) {
	for attempt := 0; attempt < 2; attempt++ {
		key := d.poolKey(address, serverName)
		conn, fresh, err := d.connection(ctx, key, address, serverName)
		if err != nil {
			return nil, err
		}
		stream, err := conn.OpenStreamSync(ctx)
		if err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return nil, ctxErr
			}
			// A pooled connection may have died since it was last used:
			// forget it and dial once more.
			d.forget(key, conn)
			if !fresh {
				continue
			}
			return nil, fmt.Errorf("open QUIC stream to relay %s: %w", address, wrapStreamError(err))
		}
		sc := newStreamConn(conn, stream, true, d.streamDone)
		sc.abortCode = d.abortCode
		d.mu.Lock()
		d.streams[sc] = struct{}{}
		d.mu.Unlock()
		return sc, nil
	}
	return nil, fmt.Errorf("open QUIC stream to relay %s: connection closed", address)
}

// Connect opens the connection to a relay that DialStream will use. A
// DialStream that comes while it is opening waits for it.
func (d *Dialer) Connect(ctx context.Context, address, serverName string) error {
	_, _, err := d.connection(ctx, d.poolKey(address, serverName), address, serverName)
	return err
}

func dialKey(address, serverName string) string { return address + "|" + serverName }

// poolKey is the key of the pooled connection a new stream should use. In
// connection-per-stream mode every stream gets a fresh key, hence a fresh
// connection.
func (d *Dialer) poolKey(address, serverName string) string {
	key := dialKey(address, serverName)
	if !d.connPerStream {
		return key
	}
	d.mu.Lock()
	d.connSeq++
	seq := d.connSeq
	d.mu.Unlock()
	return fmt.Sprintf("%s#%d", key, seq)
}

func (d *Dialer) connection(ctx context.Context, key, address, serverName string) (*quic.Conn, bool, error) {
	for {
		d.mu.Lock()
		entry, ok := d.conns[key]
		if !ok {
			entry = &dialEntry{done: make(chan struct{})}
			d.conns[key] = entry
			d.mu.Unlock()
			entry.conn, entry.err = d.dial(ctx, address, serverName)
			if entry.err != nil {
				d.mu.Lock()
				if d.conns[key] == entry {
					delete(d.conns, key)
				}
				d.mu.Unlock()
			}
			close(entry.done)
			return entry.conn, true, entry.err
		}
		d.mu.Unlock()
		select {
		case <-entry.done:
		case <-ctx.Done():
			err := ctx.Err()
			if errors.Is(err, context.DeadlineExceeded) {
				err = describeDialError(address, err)
			}
			return nil, false, err
		}
		if entry.err != nil {
			return nil, false, entry.err
		}
		if entry.conn.Context().Err() == nil {
			return entry.conn, false, nil
		}
		d.forget(key, entry.conn)
	}
}

func (d *Dialer) forget(key string, conn *quic.Conn) {
	d.mu.Lock()
	if entry, ok := d.conns[key]; ok && entry.conn == conn {
		delete(d.conns, key)
	}
	d.mu.Unlock()
}

func (d *Dialer) dial(ctx context.Context, address, serverName string) (*quic.Conn, error) {
	tlsConf, err := d.trust.clientTLSConfig(serverName)
	if err != nil {
		return nil, err
	}
	d.mu.Lock()
	d.tlsConf = append(d.tlsConf, tlsConf)
	d.mu.Unlock()
	benchtiming.Mark("transport-dial-start")
	started := time.Now()
	conn, err := quic.DialAddr(ctx, address, tlsConf, d.quicConf)
	if err != nil {
		return nil, describeDialError(address, err)
	}
	benchtiming.Mark("transport-connected")
	state := conn.ConnectionState()
	log.Debugf("QUIC connection to %s established in %s (version %s, ALPN %s, GSO %t)",
		address, time.Since(started).Round(time.Microsecond), state.Version, state.TLS.NegotiatedProtocol, state.GSO)
	return conn, nil
}

// describeDialError turns a failed QUIC handshake into an error that names
// UDP, since croc-quic has no TCP fallback (requirement QO-2).
func describeDialError(address string, err error) error {
	var hsTimeout *quic.HandshakeTimeoutError
	var idle *quic.IdleTimeoutError
	var transportErr *quic.TransportError
	var opErr *net.OpError
	switch {
	case errors.As(err, &hsTimeout), errors.As(err, &idle):
		return fmt.Errorf("no QUIC response from relay %s over UDP (is UDP to this port blocked or the relay down? croc-quic does not fall back to TCP): %w", address, err)
	case errors.As(err, &transportErr) && transportErr.Remote && transportErr.ErrorCode == quic.ConnectionRefused:
		return fmt.Errorf("relay %s refused the QUIC connection (too many connections from this address, or the relay is overloaded or shutting down): %w", address, err)
	case errors.As(err, &transportErr):
		return fmt.Errorf("QUIC handshake with relay %s failed (TLS certificate, ALPN %q or QUIC version rejected): %w", address, ALPN, err)
	case errors.As(err, &opErr):
		return fmt.Errorf("cannot send UDP to relay %s: %w", address, err)
	case errors.Is(err, context.DeadlineExceeded):
		return fmt.Errorf("no QUIC response from relay %s over UDP before the deadline (croc-quic does not fall back to TCP): %w", address, err)
	default:
		return fmt.Errorf("QUIC connection to relay %s failed: %w", address, err)
	}
}

// CancelWith ties the dialer to the user's context (requirement F-7). Once
// ctx is cancelled, which happens on Ctrl-C, closing a stream no longer
// finishes it with FIN: it aborts the stream with CodeUserCancel, so that the
// relay, and through it the peer, learns that the transfer was cancelled.
// Without this, cleanup code that closes streams as soon as it sees the
// cancellation would race the CONNECTION_CLOSE that carries the code.
func (d *Dialer) CancelWith(ctx context.Context) {
	d.mu.Lock()
	d.cancelCtx = ctx
	d.mu.Unlock()
}

// Cancelled reports whether the context given to CancelWith is done, that
// is, whether the user has cancelled the transfer.
func (d *Dialer) Cancelled() bool {
	d.mu.Lock()
	ctx := d.cancelCtx
	d.mu.Unlock()
	return ctx != nil && ctx.Err() != nil
}

// FailWith makes every stream closed from now on, until ClearFailure, abort
// with code (RESET_STREAM and STOP_SENDING) instead of finishing with FIN.
// croc calls it when a transfer attempt ends with an error, before its
// cleanup closes the attempt's streams: the relay pipes a FIN through as a
// clean end, so with FIN the peer would see EOF and the reason (D7), sent
// later in CONNECTION_CLOSE, would no longer reach it.
func (d *Dialer) FailWith(code Code) {
	d.mu.Lock()
	d.failed, d.failCode = true, code
	d.mu.Unlock()
}

// ClearFailure undoes FailWith, for the streams of a new attempt.
func (d *Dialer) ClearFailure() {
	d.mu.Lock()
	d.failed, d.failCode = false, CodeCompleted
	d.mu.Unlock()
}

// abortCode tells StreamConn.Close whether to abort, and with which code: 1
// once the user has cancelled (CancelWith), else the code given to FailWith.
func (d *Dialer) abortCode() (Code, bool) {
	if d.Cancelled() {
		return CodeUserCancel, true
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.failed {
		return d.failCode, true
	}
	return CodeCompleted, false
}

func (d *Dialer) streamDone(sc *StreamConn) {
	d.mu.Lock()
	delete(d.streams, sc)
	d.mu.Unlock()
}

// Stats returns the statistics of every open connection, keyed by address.
func (d *Dialer) Stats() map[string]quic.ConnectionStats {
	d.mu.Lock()
	defer d.mu.Unlock()
	stats := make(map[string]quic.ConnectionStats, len(d.conns))
	for key, entry := range d.conns {
		select {
		case <-entry.done:
			if entry.conn != nil {
				stats[key] = entry.conn.ConnectionStats()
			}
		default:
		}
	}
	return stats
}

// Close closes every connection of the dialer. With CodeCompleted it first
// closes all streams gracefully and waits (at most closeDrainTimeout) until
// the relay has finished them, so the last message of a transfer is delivered
// before CONNECTION_CLOSE. Any other code aborts the streams that are still open
// and waits a few round trips at most (answerTimeout) until the relay has ended
// them in its turn: nobody repeats a CONNECTION_CLOSE that gets lost, and the
// peer would then wait for a transfer that is over.
func (d *Dialer) Close(code Code, reason string) {
	d.closing.Lock()
	defer d.closing.Unlock()
	d.mu.Lock()
	entries := d.conns
	d.conns = make(map[string]*dialEntry)
	streams := make([]*StreamConn, 0, len(d.streams))
	for sc := range d.streams {
		streams = append(streams, sc)
	}
	tlsConfs := d.tlsConf
	d.tlsConf = nil
	d.mu.Unlock()

	limit := closeDrainTimeout
	if code == CodeCompleted {
		for _, sc := range streams {
			_ = sc.Close()
		}
	} else {
		limit = 0
		for _, sc := range streams {
			limit = max(limit, answerTimeout(sc.conn.ConnectionStats()))
			if !sc.isClosed() {
				sc.CloseWithError(code)
			}
		}
	}
	deadline := time.NewTimer(limit)
	defer deadline.Stop()
wait:
	for _, sc := range streams {
		select {
		case <-sc.Done():
		case <-sc.conn.Context().Done():
		case <-deadline.C:
			break wait
		}
	}
	for _, entry := range entries {
		select {
		case <-entry.done:
			if entry.conn != nil {
				_ = entry.conn.CloseWithError(quic.ApplicationErrorCode(code), reason)
			}
		default:
			go func(entry *dialEntry) {
				<-entry.done
				if entry.conn != nil {
					_ = entry.conn.CloseWithError(quic.ApplicationErrorCode(code), reason)
				}
			}(entry)
		}
	}
	for _, conf := range tlsConfs {
		closeKeyLog(conf)
	}
}

// answerTimeout is how long the relay's answer to an aborted stream may take if
// the first packet with it gets lost: the probe timeout of RFC 9002 §6.2.1 until
// it is sent again, as much for the answer, and a round trip.
func answerTimeout(stats quic.ConnectionStats) time.Duration {
	const maxAckDelay, limit = 25 * time.Millisecond, time.Second
	probe := stats.SmoothedRTT + 4*stats.MeanDeviation + maxAckDelay
	return min(2*probe+stats.SmoothedRTT, limit)
}
