package livestream

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/schollz/croc/v11/src/quictransport"
	"github.com/schollz/croc/v11/src/tcp"
)

// RelayConfig says how to reach the relay.
type RelayConfig struct {
	Address  string // host:port
	Password string
	Trust    quictransport.Trust
	QlogDir  string // debugging only
}

// connection is a client's own QUIC connection to the relay. Live sessions
// never share a connection with file transfers.
type connection struct {
	*client
	dialer *quictransport.Dialer
	early  bool // the first message has gone out with the admission request

	audioOnce sync.Once
	audio     chan []byte
}

// dialRoom connects to the relay, passes its handshake and enters a live
// room with the given role prefix. first, when set, is the client's first
// control message: it travels with the admission request, so that it does not
// wait a round trip for the relay's answer. connection.early is false when the
// relay runs the older PAKE handshake; the caller then goes on without it.
func dialRoom(ctx context.Context, cfg RelayConfig, room string, first []byte, timeout time.Duration) (*connection, error) {
	var data bytes.Buffer
	if len(first) > 0 {
		if err := writeFrame(&data, first); err != nil {
			return nil, err
		}
	}
	dialer, err := quictransport.NewDialer(cfg.Trust, quictransport.DialerOptions{EnableLive: true, QlogDir: cfg.QlogDir})
	if err != nil {
		return nil, err
	}
	comm, early, err := tcp.ConnectToTCPServerEarlyData(
		quictransport.WithDialer(ctx, dialer), cfg.Address, cfg.Password, room, data.Bytes(), timeout)
	if err != nil {
		dialer.Close(quictransport.CodeUserCancel, "live dial failed")
		var closed *quictransport.ClosedError
		if errors.As(err, &closed) && closed.HasCode && closed.Remote {
			// The relay refused the room right after its handshake.
			return nil, &CloseError{Code: closed.Code, Reason: "the relay refused the live room (" + closed.Code.String() + ")", Remote: true, Err: err}
		}
		return nil, fmt.Errorf("connect to the live relay: %w", err)
	}
	stream, ok := comm.Connection().(*quictransport.StreamConn)
	if !ok {
		dialer.Close(quictransport.CodeInternal, "")
		return nil, errors.New("live streaming needs a QUIC relay")
	}
	_ = stream.SetDeadline(time.Time{})
	return &connection{client: newClient(ctx, stream), dialer: dialer, early: early}, nil
}

// close ends the connection and returns why it ended.
func (c *connection) close(err error) *CloseError {
	if cause := context.Cause(c.ctx); cause != nil {
		err = cause
	}
	result := sessionError(err)
	c.client.close(err)
	c.dialer.Close(quictransport.CodeUserCancel, "")
	return result
}

// awaitRelay turns the first failure after admission into a clear message: a
// relay without live support pairs the stream like a file transfer and stays
// silent.
func awaitRelay(err error, op string) error {
	done := sessionError(err)
	if strings.HasPrefix(done.Reason, "no "+op) {
		return errors.New("the relay does not answer live requests; it needs croc-quic with live support")
	}
	return done
}

// audioQueueLen bounds the audio datagrams waiting for the uplink: 100 ms.
const audioQueueLen = 5

// audioOut returns the queue of audio datagrams to send. A goroutine sends
// them because quic-go blocks SendDatagram while its own queue is full.
func (c *connection) audioOut() chan<- []byte {
	c.audioOnce.Do(func() {
		c.audio = make(chan []byte, audioQueueLen)
		go func() {
			for {
				select {
				case <-c.ctx.Done():
					return
				case datagram := <-c.audio:
					_ = c.conn.SendDatagram(datagram)
				}
			}
		}()
	})
	return c.audio
}
