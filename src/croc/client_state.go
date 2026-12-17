package croc

import (
	"context"
	"net"
	"time"

	"github.com/schollz/croc/v11/src/comm"
	"github.com/schollz/croc/v11/src/message"
	"github.com/schollz/progressbar/v3"
)

type transferLifecycle struct {
	ChannelSecured      bool
	FileInfoTransferred bool
	RecipientRequested  bool
	FileTransferred     bool
	CloseChannels       bool
	Successful          bool
}

func (c *Client) lifecycleSnapshot() transferLifecycle {
	c.lifecycleMu.RLock()
	defer c.lifecycleMu.RUnlock()
	return transferLifecycle{
		ChannelSecured:      c.Step1ChannelSecured,
		FileInfoTransferred: c.Step2FileInfoTransferred,
		RecipientRequested:  c.Step3RecipientRequestFile,
		FileTransferred:     c.Step4FileTransferred,
		CloseChannels:       c.Step5CloseChannels,
		Successful:          c.SuccessfulTransfer,
	}
}

func (c *Client) updateLifecycle(update func(*transferLifecycle)) {
	c.lifecycleMu.Lock()
	defer c.lifecycleMu.Unlock()
	state := transferLifecycle{
		ChannelSecured:      c.Step1ChannelSecured,
		FileInfoTransferred: c.Step2FileInfoTransferred,
		RecipientRequested:  c.Step3RecipientRequestFile,
		FileTransferred:     c.Step4FileTransferred,
		CloseChannels:       c.Step5CloseChannels,
		Successful:          c.SuccessfulTransfer,
	}
	update(&state)
	c.Step1ChannelSecured = state.ChannelSecured
	c.Step2FileInfoTransferred = state.FileInfoTransferred
	c.Step3RecipientRequestFile = state.RecipientRequested
	c.Step4FileTransferred = state.FileTransferred
	c.Step5CloseChannels = state.CloseChannels
	c.SuccessfulTransfer = state.Successful
}

func (c *Client) resetLifecycle() {
	c.updateLifecycle(func(state *transferLifecycle) {
		*state = transferLifecycle{}
	})
}

func (c *Client) waitForFilesReady(ctx context.Context) error {
	select {
	case <-c.filesReady:
		return c.filesReadyErr
	case <-ctx.Done():
		return ctx.Err()
	}
}

// waitForFilesListed waits until the file list lacks at most hashes.
func (c *Client) waitForFilesListed(ctx context.Context) error {
	select {
	case <-c.filesListed:
		return nil
	case <-c.filesReady:
		return c.filesReadyErr
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (c *Client) finishFilePreparation(err error) {
	c.filesReadyOnce.Do(func() {
		c.filesReadyErr = err
		if err == nil {
			c.markStartup("file-metadata-ready")
		}
		close(c.filesReady)
	})
}

func (c *Client) connection(index int) *comm.Comm {
	c.connectionsMu.RLock()
	defer c.connectionsMu.RUnlock()
	if index < 0 || index >= len(c.conn) {
		return nil
	}
	return c.conn[index]
}

func (c *Client) setConnection(index int, connection *comm.Comm) {
	c.connectionsMu.Lock()
	if index >= len(c.conn) {
		connections := make([]*comm.Comm, index+1)
		copy(connections, c.conn)
		c.conn = connections
	}
	c.conn[index] = connection
	c.connectionsMu.Unlock()
	if index == 0 && connection != nil {
		c.markStartup("relay-control-ready")
	}
}

func (c *Client) installRelayDataConnection(index int, connection *comm.Comm) bool {
	if connection == nil {
		return false
	}
	c.connectionsMu.Lock()
	defer c.connectionsMu.Unlock()
	if c.selectedDataTransport.Load() == selectedTransportTailcat {
		connection.Close()
		return false
	}
	if index >= len(c.conn) {
		connections := make([]*comm.Comm, index+1)
		copy(connections, c.conn)
		c.conn = connections
	}
	if c.conn[index] != nil {
		c.conn[index].Close()
	}
	c.conn[index] = connection
	return true
}

// dropDataConnections forgets the (closed) data streams of an ended attempt,
// so that the next one, which starts before its own streams are open, does
// not write to them.
func (c *Client) dropDataConnections() {
	c.connectionsMu.Lock()
	defer c.connectionsMu.Unlock()
	for i := 1; i < len(c.conn); i++ {
		c.conn[i] = nil
	}
}

func (c *Client) connectionsSnapshot() []*comm.Comm {
	c.connectionsMu.RLock()
	defer c.connectionsMu.RUnlock()
	connections := make([]*comm.Comm, len(c.conn))
	copy(connections, c.conn)
	return connections
}

func (c *Client) replaceDataConnections(raw []net.Conn) {
	c.connectionsMu.Lock()
	defer c.connectionsMu.Unlock()
	need := len(raw) + 1
	if len(c.conn) < need {
		connections := make([]*comm.Comm, need)
		copy(connections, c.conn)
		c.conn = connections
	}
	for i := 1; i < len(c.conn); i++ {
		if c.conn[i] != nil {
			c.conn[i].Close()
			c.conn[i] = nil
		}
	}
	for i, connection := range raw {
		c.conn[i+1] = comm.New(connection)
	}
}

type controlFrame struct {
	data []byte
	err  error
}

// controlReader reads the control stream for the control loop, one frame per
// request, so that the loop can also wait for its workers. A frame that the
// loop gave up waiting for stays pending and is the next one it gets. Only the
// control owner calls request and receive.
type controlReader struct {
	frames     chan controlFrame
	requests   chan struct{}
	pending    bool
	stop, done chan struct{}
}

func newControlReader(control *comm.Comm, onError func(error)) *controlReader {
	r := &controlReader{
		frames:   make(chan controlFrame),
		requests: make(chan struct{}),
		stop:     make(chan struct{}),
		done:     make(chan struct{}),
	}
	go func() {
		defer close(r.done)
		for {
			select {
			case <-r.requests:
			case <-r.stop:
				return
			}
			data, err := control.Receive()
			if err != nil {
				onError(err)
			}
			select {
			case r.frames <- controlFrame{data, err}:
			case <-r.stop:
				return
			}
			if err != nil {
				return
			}
		}
	}()
	return r
}

// request starts reading the next frame unless a read is already pending.
func (r *controlReader) request() {
	if !r.pending {
		r.requests <- struct{}{}
		r.pending = true
	}
}

// receive waits for the next frame until deadline.
func (r *controlReader) receive(deadline time.Time) ([]byte, error) {
	r.request()
	timer := time.NewTimer(time.Until(deadline))
	defer timer.Stop()
	select {
	case frame := <-r.frames:
		r.pending = false
		return frame.data, frame.err
	case <-timer.C:
		return nil, context.DeadlineExceeded
	}
}

// lastWords waits for a TypeError message among the frames that are still to be
// read, until the stream has ended or the time is up. It returns nil if there
// is none.
func (r *controlReader) lastWords(key []byte, wait time.Duration) []byte {
	timer := time.NewTimer(wait)
	defer timer.Stop()
	for {
		if !r.pending {
			select {
			case r.requests <- struct{}{}:
				r.pending = true
			case <-r.done:
				return nil
			case <-timer.C:
				return nil
			}
		}
		select {
		case frame := <-r.frames:
			r.pending = false
			if frame.err != nil {
				return nil
			}
			if m, err := message.Decode(key, frame.data); err == nil && m.Type == message.TypeError {
				return frame.data
			}
		case <-timer.C:
			return nil
		}
	}
}

func (c *Client) setProgressBar(bar *progressbar.ProgressBar) {
	c.barMu.Lock()
	c.bar = bar
	c.barMu.Unlock()
}

func (c *Client) addProgress(delta int64) {
	if display := c.progressDisplaySnapshot(); display != nil {
		display.advance("", 0, delta)
	}
	c.barMu.RLock()
	bar := c.bar
	c.barMu.RUnlock()
	if bar != nil {
		_ = bar.Add64(delta)
	}
}

func (c *Client) finishProgress() {
	if display := c.progressDisplaySnapshot(); display != nil {
		display.finishUnit()
	}
	c.barMu.RLock()
	bar := c.bar
	c.barMu.RUnlock()
	if bar != nil {
		_ = bar.Finish()
	}
}
