package croc

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/cespare/xxhash/v2"

	"github.com/schollz/croc/v11/src/benchtiming"
	"github.com/schollz/croc/v11/src/comm"
	"github.com/schollz/croc/v11/src/compress"
	"github.com/schollz/croc/v11/src/crypt"
	log "github.com/schollz/croc/v11/src/logger"
	"github.com/schollz/croc/v11/src/message"
	"github.com/schollz/croc/v11/src/quictransport"
)

const (
	// unitsAhead is how many units the sender reads or opens before their
	// turn. Packs are in memory while they wait.
	unitsAhead = 4
	// packReaders is how many files of a pack are read at once. Opening a file
	// takes longer than reading it, above all where a virus scanner looks at it
	// first.
	packReaders = 8
	// finishedGrace is how long the sender waits for TypeFinished after the
	// receiver has closed a data stream without an error.
	finishedGrace = 3 * time.Second
)

// sendUnit is a unit on the sender.
type sendUnit struct {
	id      uint32
	indexes []int
	offsets []int64
	size    int64
	chunks  *requestedChunkQueue

	// Guarded by sendPipeline.mu.
	loading, ready, dropped bool

	// Set before ready.
	compressed bool
	data       []byte      // of a pack
	file       *os.File    // of a larger file
	opened     os.FileInfo // what file was like
}

// release gives up what the unit holds. The caller makes sure that no worker
// reads from it any more.
func (u *sendUnit) release() {
	if u.file != nil {
		_ = u.file.Close()
	}
	u.data = nil
}

// sendPipeline sends the units of one attempt. Workers, one for each data
// stream, take chunks from the units in order.
type sendPipeline struct {
	c       *Client
	attempt *transferAttemptState

	mu      sync.Mutex
	changed *sync.Cond  // a chunk may be available, or the attempt is over
	units   []*sendUnit // with chunks that no worker has taken
	ahead   int         // of units: loading or ready
	open    map[*sendUnit]struct{}
	early   *sendUnit // the first unit, until the receiver has answered it
	credit  int64     // what may go out of early until then
	nextID  uint32
	pulled  bool // the receiver has asked for something
	closed  bool

	// The progress appears with the receiver's first request. What was sent
	// before is counted here.
	shown     bool
	heldBytes int64
	heldFiles int

	background sync.WaitGroup
}

func newSendPipeline(c *Client, attempt *transferAttemptState) *sendPipeline {
	p := &sendPipeline{c: c, attempt: attempt, nextID: earlyUnitID + 1, open: make(map[*sendUnit]struct{})}
	p.changed = sync.NewCond(&p.mu)
	return p
}

func (p *sendPipeline) close() {
	p.mu.Lock()
	p.closed = true
	p.changed.Broadcast()
	p.mu.Unlock()
}

func (p *sendPipeline) release() {
	p.background.Wait()
	for unit := range p.open {
		unit.release()
	}
	clear(p.open)
	p.units = nil
}

// start sends the first unit, announced in the file list, and the hashes that
// the list lacks.
func (p *sendPipeline) start(early *dataUnit, missing []int) {
	if early != nil {
		unit, err := p.newUnit(*early)
		if err != nil {
			p.attempt.fail(err)
			return
		}
		p.mu.Lock()
		p.early, p.credit = unit, earlyCredit
		p.units = append(p.units, unit)
		p.loadAhead()
		p.mu.Unlock()
	}
	if len(missing) > 0 {
		p.background.Go(func() { p.sendHashes(missing) })
	}
}

func (p *sendPipeline) newUnit(wanted dataUnit) (*sendUnit, error) {
	c := p.c
	indexes, err := expandRuns(wanted.Files, len(c.FilesToTransfer), maxPackFiles)
	if err != nil {
		return nil, err
	}
	offsets, size, err := layoutUnit(c.FilesToTransfer, indexes)
	if err != nil {
		return nil, err
	}
	chunk := int64(c.chunkSize())
	if len(wanted.Ranges) > 0 && len(indexes) != 1 {
		return nil, errors.New("chunk ranges for a pack of files")
	}
	if err = validateRanges(wanted.Ranges, size, chunk); err != nil {
		return nil, err
	}
	unit := &sendUnit{id: wanted.ID, indexes: indexes, offsets: offsets, size: size}
	unit.chunks = newRequestedChunkQueue(wanted.Ranges, size, chunk, func() { p.sent(unit) })
	return unit, nil
}

// pull handles a request of the receiver.
func (p *sendPipeline) pull(m message.Message) error {
	c := p.c
	var request pullRequest
	if err := json.Unmarshal(m.Bytes, &request); err != nil {
		return fmt.Errorf("decode pull request: %w", err)
	}
	tooMany := errors.New("the receiver asks for too many units at once")
	if len(request.Units) > 4*pipelineWindowUnits {
		return tooMany
	}
	var units []*sendUnit
	for _, wanted := range request.Units {
		unit, err := p.newUnit(wanted)
		if err != nil {
			return err
		}
		units = append(units, unit)
	}

	p.mu.Lock()
	if !p.pulled {
		p.pulled = true
		c.peerReconnectVersion = request.ReconnectVersion
		c.ExternalIPConnected = preferredPeerIP(c.ExternalIPConnected, request.ExternalIP)
	}
	var first *sendUnit // of those that now go out
	switch {
	case request.Early == "" && (p.early == nil || len(units) == 0):
	case request.Early == earlyAccepted && p.early != nil:
		first, p.early = p.early, nil
	case request.Early == earlyRefused && p.early != nil:
		p.drop(p.early)
		p.early, p.heldBytes, p.heldFiles = nil, 0, 0
	default:
		p.mu.Unlock()
		return fmt.Errorf("unexpected answer %q to the first unit", request.Early)
	}
	for _, unit := range units {
		if unit.id != p.nextID {
			p.mu.Unlock()
			return fmt.Errorf("unexpected unit %d; wanted %d", unit.id, p.nextID)
		}
		p.nextID++
		if first == nil {
			first = unit
		}
	}
	if len(p.units)+len(units) > 4*pipelineWindowUnits {
		p.mu.Unlock()
		return tooMany
	}
	p.units = append(p.units, units...)
	p.loadAhead()
	p.changed.Broadcast()
	p.mu.Unlock()

	c.markTransferStarted()
	c.updateLifecycle(func(state *transferLifecycle) { state.RecipientRequested, state.FileTransferred = true, true })
	if first != nil {
		p.show(first)
	}
	return nil
}

// drop takes a unit that the receiver does not want out of the queue. Chunks
// that workers have already taken still go out, and the receiver ignores them;
// what the unit holds is given up with the attempt.
func (p *sendPipeline) drop(unit *sendUnit) {
	unit.dropped = true
	if i := slices.Index(p.units, unit); i >= 0 {
		p.units = slices.Delete(p.units, i, i+1)
		if unit.loading {
			p.ahead--
		}
	}
}

// show brings up the progress output at the receiver's first request.
func (p *sendPipeline) show(first *sendUnit) {
	p.mu.Lock()
	shown := p.shown
	p.mu.Unlock()
	single := len(p.c.FilesToTransfer) == 1
	if shown && !single {
		return
	}
	p.c.startSendProgress()
	// A single file that is asked for once more starts a new bar.
	p.c.showPipelineProgress(first.indexes[0], first.chunks.requested)
	p.mu.Lock()
	p.shown = true
	held, files := p.heldBytes, p.heldFiles
	p.heldBytes, p.heldFiles = 0, 0
	p.mu.Unlock()
	if held > 0 {
		p.c.unitProgress(first.indexes, first.offsets, first.size-1, int(held))
	}
	p.countFiles(files)
}

func (p *sendPipeline) progress(unit *sendUnit, position int64, n int) {
	p.mu.Lock()
	shown, dropped := p.shown, unit.dropped
	if !shown && !dropped {
		p.heldBytes += int64(n)
	}
	p.mu.Unlock()
	if shown && !dropped {
		p.c.unitProgress(unit.indexes, unit.offsets, position, n)
	}
}

// countFiles counts finished files in the common bar. The bar of a single file
// counts by itself when it is full.
func (p *sendPipeline) countFiles(n int) {
	if n == 0 || p.c.progressDisplaySnapshot() == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for range n {
		p.c.fmtPrintUpdate()
	}
}

// sent runs once every chunk of the unit has been given to QUIC.
func (p *sendPipeline) sent(unit *sendUnit) {
	if unit.file != nil {
		// The hash in the file list, or the one that follows it, is of the
		// file as it was when croc read it.
		now, err := unit.file.Stat()
		if err == nil && (now.Size() != unit.opened.Size() || !now.ModTime().Equal(unit.opened.ModTime())) {
			p.attempt.fail(fmt.Errorf("source changed during transfer: %s", unit.file.Name()))
		}
	}
	unit.release()
	p.mu.Lock()
	delete(p.open, unit)
	dropped := unit.dropped
	count := p.shown
	if !count && !dropped {
		p.heldFiles += len(unit.indexes)
	}
	p.mu.Unlock()
	if count && !dropped {
		p.countFiles(len(unit.indexes))
	}
}

// loadAhead reads or opens the next units. The caller holds mu.
func (p *sendPipeline) loadAhead() {
	for _, unit := range p.units {
		if p.closed || p.ahead >= unitsAhead {
			return
		}
		if !unit.loading {
			unit.loading = true
			p.open[unit] = struct{}{}
			p.ahead++
			p.background.Go(func() { p.load(unit) })
		}
	}
}

func (p *sendPipeline) load(unit *sendUnit) {
	err := p.read(unit)
	p.mu.Lock()
	defer p.mu.Unlock()
	if err != nil && !p.closed && !unit.dropped {
		p.attempt.fail(err)
	}
	if err != nil {
		return
	}
	unit.ready = true
	p.changed.Broadcast()
}

// read opens the file of a unit, or reads all files of a pack.
func (p *sendPipeline) read(unit *sendUnit) error {
	c := p.c
	files, snapshots := c.preparation.snapshot(c, unit.indexes)
	if unit.size > maxPackedFile && len(files) == 1 {
		file, info, err := openSource(files[0], snapshots[0])
		if err != nil {
			return err
		}
		unit.file, unit.opened = file, info
		switch {
		case c.Options.NoCompress:
		case files[0].Prepared:
			unit.compressed = files[0].IsCompressed
		default:
			unit.compressed, _ = shouldCompressFile(file.Name(), make([]byte, compressionSampleSize), nil)
		}
		return nil
	}

	unit.data = make([]byte, unit.size)
	errs := make([]error, len(files))
	var next atomic.Int64
	var failed atomic.Bool
	var group sync.WaitGroup
	for range min(packReaders, len(files)) {
		group.Go(func() {
			for !failed.Load() {
				i := int(next.Add(1) - 1)
				if i >= len(files) {
					return
				}
				data := unit.data[unit.offsets[i]:][:files[i].Size]
				if errs[i] = readSource(files[i], snapshots[i], data); errs[i] != nil {
					failed.Store(true)
				}
			}
		})
	}
	group.Wait()
	if err := errors.Join(errs...); err != nil {
		return err
	}
	if !c.Options.NoCompress {
		sample := unit.data[:min(len(unit.data), compressionSampleSize)]
		unit.compressed = len(compress.Compress(sample))*100 < len(sample)*98
	}
	return nil
}

// openSource opens a file to send and checks that it is still the one in the
// file list, and the one that was hashed if it has been.
func openSource(info FileInfo, snapshot os.FileInfo) (*os.File, os.FileInfo, error) {
	path := sourceFilePath(info)
	file, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	opened, err := file.Stat()
	now := opened
	if err == nil && !info.Mode.IsRegular() {
		// The list describes the entry itself, such as a reparse point of
		// Windows, and not what opening it leads to.
		now, err = os.Lstat(path)
	}
	if err != nil {
		file.Close()
		return nil, nil, err
	}
	if snapshot == nil {
		snapshot = now
	}
	if !sourceInfoMatches(info, snapshot, now) {
		file.Close()
		return nil, nil, fmt.Errorf("source changed before transfer: %s", path)
	}
	return file, opened, nil
}

func readSource(info FileInfo, snapshot os.FileInfo, data []byte) error {
	file, _, err := openSource(info, snapshot)
	if err != nil {
		return err
	}
	defer file.Close()
	if _, err = io.ReadFull(file, data); err != nil {
		return fmt.Errorf("read %s: %w", file.Name(), err)
	}
	if info.Prepared {
		if hash := xxhash.New(); !bytes.Equal(sumOf(hash, data), info.Hash) {
			return fmt.Errorf("source changed before transfer: %s", file.Name())
		}
	}
	return nil
}

func sumOf(hash *xxhash.Digest, data []byte) []byte {
	_, _ = hash.Write(data)
	return hash.Sum(nil)
}

// claim hands out the next chunk, and waits for one if there is none. Units go
// out in the order in which the receiver asked for them, except that a unit
// still being read lets those behind it pass.
func (p *sendPipeline) claim() (unit *sendUnit, position int64, n int, ok bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for !p.closed {
		for i := 0; i < len(p.units); {
			unit := p.units[i]
			if !unit.ready || (unit == p.early && p.credit <= 0) {
				i++
				continue
			}
			position, ok := unit.chunks.claim()
			if !ok {
				p.units = slices.Delete(p.units, i, i+1)
				p.ahead--
				p.loadAhead()
				continue
			}
			n := int(min(unit.chunks.chunkSize(), unit.size-position))
			if unit == p.early {
				p.credit -= int64(n)
			}
			return unit, position, n, true
		}
		p.changed.Wait()
	}
	return nil, 0, 0, false
}

// work sends chunks on one data stream until the attempt ends.
func (p *sendPipeline) work(conn *comm.Comm) {
	c, attempt := p.c, p.attempt
	defer func() {
		if r := recover(); r != nil {
			attempt.report(fmt.Errorf("send data panic: %v", r))
		}
	}()
	// A frame is laid out as it leaves: the length prefix of comm, the nonce,
	// then the unit header and the data, which are encrypted in place. File
	// data is read straight into it.
	const nonceSize, tagSize = 12, 16
	const headerAt = comm.FrameHeaderSize + nonceSize
	const dataAt = headerAt + unitHeaderSize
	frame := make([]byte, dataAt+c.chunkSize()+tagSize)
	var packed []byte
	for {
		unit, position, n, ok := p.claim()
		if !ok {
			return
		}
		if unit.data != nil {
			copy(frame[dataAt:], unit.data[position:][:n])
		} else if got, err := unit.file.ReadAt(frame[dataAt:][:n], position); got < n {
			if err == nil || errors.Is(err, io.EOF) {
				err = fmt.Errorf("source changed during transfer: %s", unit.file.Name())
			}
			attempt.fail(err)
			return
		}
		if !p.throttle(n) {
			return
		}
		length := n
		if unit.compressed {
			packed = compress.CompressTo(packed, frame[dataAt:][:n])
			if len(packed) < n {
				length = copy(frame[dataAt:], packed)
			}
		}
		putUnitHeader(frame[headerAt:], unit.id, length < n, position)
		sealed, err := crypt.EncryptAEADTo(frame[comm.FrameHeaderSize:comm.FrameHeaderSize], frame[headerAt:dataAt+length], c.dataAEAD)
		if err != nil {
			attempt.fail(err)
			return
		}
		// T4 of the benchmark: the first data byte leaves the sender.
		benchtiming.Mark("first-data-send")
		if err = conn.SendFrame(frame[:comm.FrameHeaderSize+len(sealed)]); err != nil {
			p.lost(err)
			return
		}
		p.progress(unit, position, n)
		unit.chunks.complete()
	}
}

// lost handles a data stream that takes no more data. The receiver closes its
// streams right after its last message; that one is on the control stream, so
// the control loop may be about to read it.
func (p *sendPipeline) lost(err error) {
	var closed *quictransport.ClosedError
	if errors.As(err, &closed) && closed.Remote && closed.HasCode && closed.Code == quictransport.CodeCompleted {
		timer := time.NewTimer(finishedGrace)
		defer timer.Stop()
		select {
		case <-p.attempt.ctx.Done():
			return
		case <-timer.C:
		}
	}
	if p.c.ctxErr() == nil {
		p.attempt.reportUnlessFinished(transferDisconnectError{err: err})
	}
}

// throttle waits until --throttleUpload lets n more bytes pass.
func (p *sendPipeline) throttle(n int) bool {
	limiter := p.c.limiter
	if limiter == nil {
		return true
	}
	reservation := limiter.ReserveN(time.Now(), n)
	timer := time.NewTimer(reservation.Delay())
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-p.c.stop.ctx.Done():
	case <-p.attempt.ctx.Done():
	}
	reservation.Cancel()
	return false
}

// sendHashes sends the hashes that the file list lacks as the files are read.
func (p *sendPipeline) sendHashes(missing []int) {
	c := p.c
	wanted := make(map[int]bool, len(missing))
	for _, index := range missing {
		wanted[index] = true
	}
	seen := 0
	for len(wanted) > 0 {
		prepared, changed := c.preparation.since(seen)
		seen += len(prepared)
		batch := prepared[:0:0]
		for _, index := range prepared {
			if wanted[index] {
				delete(wanted, index)
				batch = append(batch, index)
			}
		}
		if len(batch) > 0 {
			slices.Sort(batch)
			files, _ := c.preparation.snapshot(c, batch)
			hashes := make([]byte, 0, hashSize*len(files))
			for i := range files {
				hashes = append(hashes, files[i].Hash...)
			}
			body, err := json.Marshal(fileHashes{Files: indexRuns(batch), Hashes: hashes})
			if err == nil {
				err = message.Send(p.attempt.control, c.Key, message.Message{Type: message.TypeFileHashes, Bytes: body})
			}
			if err != nil {
				// The control loop sees a lost connection by itself.
				log.Debugf("sending file hashes: %v", err)
				return
			}
			continue
		}
		select {
		case <-changed:
		case <-c.filesReady:
			if c.filesReadyErr != nil {
				p.attempt.fail(c.filesReadyErr)
				return
			}
			if prepared, _ := c.preparation.since(seen); len(prepared) == 0 {
				return
			}
		case <-p.attempt.ctx.Done():
			return
		}
	}
}
