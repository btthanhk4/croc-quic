package croc

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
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
	"github.com/schollz/croc/v11/src/receivefs"
	"github.com/schollz/croc/v11/src/utils"
)

const (
	// packWriters is how many small files are written at once. Creating and
	// closing a file takes longer than writing it, above all where a virus
	// scanner looks at each new file.
	packWriters = 8
	// lookAheadFiles is for how many files the destination is examined ahead
	// of the planning; lookers is how many at once.
	lookAheadFiles = 128
	lookers        = 8
	// planningSlice is how long the planning may go on before the sender gets
	// what has been planned.
	planningSlice = 2 * time.Millisecond
	// hashReadSize is how much is read back at once to hash chunks that came
	// before their turn.
	hashReadSize = 256 << 10
)

var errContentMismatch = errors.New("the received data does not match the sender's hash")

// partialFile is a file that a lost connection left incomplete. With it, the
// next attempt of the same run neither reads the file nor asks about it again.
type partialFile struct {
	folder   string
	name     string    // at the destination
	modified time.Time // of the incomplete file
	size     int64     // of it; not the final one as long as nothing is stored
	created  bool      // there was no such file before
	stored   bitset
	digest   *xxhash.Digest
	hashed   int64
}

// partialKey identifies a file of the sender across attempts, when its index in
// the list and even its hash may not be known.
func partialKey(file FileInfo) string {
	return fmt.Sprintf("%s\x00%d\x00%d\x00%d", path.Join(file.FolderRemote, file.Name), file.Size, file.Mode, file.ModTime.UnixNano())
}

// receiveUnit is a unit on the receiver.
type receiveUnit struct {
	p       *receivePipeline
	id      uint32
	indexes []int
	offsets []int64
	size    int64
	files   []FileInfo // copies of the list's entries; a missing hash comes later
	exists  []bool     // of each: there is a file, which croc may overwrite
	key     string     // partialKey of a single file
	resumed bool       // only missing chunks of the file were asked for

	mu      sync.Mutex
	waiting int    // for the data, and for each missing hash
	left    int64  // chunks still to come
	taken   bitset // chunks that a worker has received, or that were not asked for
	data    []byte // of a pack

	// A file that is written as it arrives.
	file    *os.File
	openErr error
	created bool   // by this run
	resize  bool   // the file that was there has another size, and is still whole
	stored  bitset // chunks on the disk
	digest  *xxhash.Digest
	hashed  int64 // how much of the file, from its start, is in digest
	hashing bool  // some goroutine is adding to digest
	scratch []byte

	// Results, for the control loop.
	placed []bool // of each file: it is complete at its destination
	err    error
}

func (u *receiveUnit) contents(i int) []byte {
	return u.data[u.offsets[i]:][:u.files[i].Size]
}

func (u *receiveUnit) destination(i int) string {
	return path.Join(u.files[i].FolderRemote, u.files[i].Name)
}

type earlyState int

const (
	earlyUndecided earlyState = iota
	earlyWanted
	earlyUnwanted
	earlyNone // the sender has not announced any
)

// receivePipeline receives the units of one attempt. The control loop plans and
// records (step); one worker for each data stream decrypts and stores chunks;
// short-lived goroutines check complete units and put them in place.
type receivePipeline struct {
	c       *Client
	attempt *transferAttemptState
	wake    chan struct{} // tells the control loop to call step
	slice   time.Duration // planningSlice, or more in tests

	mu       sync.Mutex
	changed  *sync.Cond // early has been decided, or the attempt is over
	early    earlyState
	units    map[uint32]*receiveUnit
	finished []*receiveUnit // checked, for the control loop
	closed   bool

	// outstanding is what has been asked for and not yet arrived, plus the
	// packs in memory.
	outstanding atomic.Int64
	writers     chan struct{}
	lookers     chan struct{}
	background  sync.WaitGroup

	// The rest belongs to the control loop.
	offered    []int // the files of the sender's first unit, until it is answered
	planned    map[int]bool
	nextFile   int
	nextID     uint32
	active     map[*receiveUnit]struct{}
	decisions  map[int]receiveDecision
	states     map[int]destinationState
	looks      map[int]chan destinationState
	looked     int
	newDirs    map[string]bool
	again      []int // files to ask for once more, whole
	askedAgain map[int]bool
	buffers    [][]byte
	introduced bool
	shown      bool
	ended      bool
}

func newReceivePipeline(c *Client, attempt *transferAttemptState) *receivePipeline {
	p := &receivePipeline{
		c: c, attempt: attempt,
		wake:       make(chan struct{}, 1),
		slice:      planningSlice,
		units:      make(map[uint32]*receiveUnit),
		writers:    make(chan struct{}, packWriters),
		lookers:    make(chan struct{}, lookers),
		planned:    make(map[int]bool),
		nextID:     earlyUnitID + 1,
		active:     make(map[*receiveUnit]struct{}),
		decisions:  make(map[int]receiveDecision),
		states:     make(map[int]destinationState),
		looks:      make(map[int]chan destinationState),
		newDirs:    make(map[string]bool),
		askedAgain: make(map[int]bool),
	}
	p.changed = sync.NewCond(&p.mu)
	return p
}

// signal makes the control loop call step.
func (p *receivePipeline) signal() {
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

func (p *receivePipeline) close() {
	p.mu.Lock()
	p.closed = true
	p.changed.Broadcast()
	p.mu.Unlock()
}

func (p *receivePipeline) isClosed() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.closed
}

// release records what the attempt has finished and keeps what the next one can
// go on with. No worker is left.
func (p *receivePipeline) release() {
	p.background.Wait()
	for _, unit := range p.takeFinished() {
		delete(p.active, unit)
		p.record(unit)
		if p.c.Options.Stdout && unit.err == nil {
			// The next attempt will not ask for it again.
			if err := p.print(unit); err != nil {
				log.Errorf("write to the standard output: %v", err)
			}
		}
	}
	for unit := range p.active {
		if unit.file != nil {
			p.keepPartial(unit)
		}
	}
	clear(p.active)
}

func (p *receivePipeline) keepPartial(unit *receiveUnit) {
	c := p.c
	if err := unit.file.Close(); err != nil {
		return
	}
	root, err := c.receiveFilesystem()
	if err != nil {
		return
	}
	info, err := root.Lstat(unit.destination(0))
	if err != nil {
		return
	}
	if c.partialFiles == nil {
		c.partialFiles = make(map[string]*partialFile)
	}
	c.partialFiles[unit.key] = &partialFile{
		folder: unit.files[0].FolderRemote, name: unit.files[0].Name,
		modified: info.ModTime(), size: info.Size(), created: unit.created,
		stored: unit.stored, digest: unit.digest, hashed: unit.hashed,
	}
}

func (p *receivePipeline) takeFinished() []*receiveUnit {
	p.mu.Lock()
	defer p.mu.Unlock()
	finished := p.finished
	p.finished = nil
	return finished
}

// offer takes the first unit from the file list. step answers it.
func (p *receivePipeline) offer(early *dataUnit) error {
	if early == nil {
		p.answer(earlyNone)
		return nil
	}
	files := p.c.FilesToTransfer
	indexes, err := expandRuns(early.Files, len(files), maxPackFiles)
	if err == nil {
		_, _, err = layoutUnit(files, indexes)
	}
	if err != nil {
		return fmt.Errorf("invalid first unit: %w", err)
	}
	if early.ID != earlyUnitID || len(early.Ranges) != 0 {
		return errors.New("invalid first unit")
	}
	p.offered = indexes
	return nil
}

func (p *receivePipeline) answer(state earlyState) {
	p.mu.Lock()
	p.early = state
	p.changed.Broadcast()
	p.mu.Unlock()
}

// addHashes takes hashes that the file list lacked.
func (p *receivePipeline) addHashes(m message.Message) error {
	c := p.c
	var hashes fileHashes
	if err := json.Unmarshal(m.Bytes, &hashes); err != nil {
		return fmt.Errorf("decode file hashes: %w", err)
	}
	indexes, err := expandRuns(hashes.Files, len(c.FilesToTransfer), len(c.FilesToTransfer))
	if err != nil {
		return err
	}
	if len(hashes.Hashes) != hashSize*len(indexes) {
		return errors.New("wrong number of file hashes")
	}
	known := make(map[int][]byte, len(indexes))
	for i, index := range indexes {
		file := &c.FilesToTransfer[index]
		if file.Prepared {
			return fmt.Errorf("second hash for file %d", index)
		}
		file.Hash, file.Prepared = hashes.Hashes[i*hashSize:][:hashSize:hashSize], true
		known[index] = file.Hash
		if index < len(c.bundles.identities) {
			c.bundles.identities[index] = identityWithHash(c.bundles.identities[index], file.Hash)
		}
	}
	for unit := range p.active {
		for i, index := range unit.indexes {
			if hash, ok := known[index]; ok && unit.files[i].Size > 0 {
				unit.mu.Lock()
				unit.files[i].Hash, unit.files[i].Prepared = hash, true
				unit.mu.Unlock()
				unit.settle()
			}
		}
	}
	p.signal()
	return nil
}

// step is the receiver's part of the control loop: it records what has been
// finished, asks for more, and ends the transfer when there is nothing left.
func (p *receivePipeline) step() (done bool, err error) {
	c := p.c
	if p.ended || !c.lifecycleSnapshot().FileInfoTransferred {
		return false, nil
	}
	for _, unit := range p.takeFinished() {
		if err = p.collect(unit); err != nil {
			return false, err
		}
	}
	if err = p.plan(); err != nil {
		return false, err
	}
	if p.offered != nil || p.nextFile < len(c.FilesToTransfer) || len(p.again) > 0 || len(p.active) > 0 {
		return false, nil
	}
	p.ended = true
	// Every requested file is complete and its hash checked.
	benchtiming.Mark("transfer-verified")
	err = message.Send(c.connection(0), c.Key, message.Message{Type: message.TypeFinished})
	benchtiming.Flush()
	if err != nil {
		return false, p.sendError(err)
	}
	// The sender ends the transfer now, and the data streams with it.
	p.close()
	c.updateLifecycle(func(state *transferLifecycle) { state.Successful = true })
	c.tailcat.terminal.Store(true)
	if c.Options.SendingText {
		fmt.Fprint(os.Stderr, "\n")
	}
	return true, nil
}

func (p *receivePipeline) sendError(err error) error {
	if ctxErr := p.c.bundleContextErr(); ctxErr != nil {
		return ctxErr
	}
	return transferDisconnectError{err: err}
}

// collect takes a checked unit back.
func (p *receivePipeline) collect(unit *receiveUnit) error {
	c := p.c
	delete(p.active, unit)
	p.mu.Lock()
	delete(p.units, unit.id)
	p.mu.Unlock()
	p.record(unit)
	if unit.err != nil {
		if index := unit.indexes[0]; errors.Is(unit.err, errContentMismatch) && unit.resumed && !p.askedAgain[index] {
			// What was there of the file belongs to another version of it.
			p.askedAgain[index] = true
			p.again = append(p.again, index)
			return nil
		}
		return unit.err
	}
	if c.Options.Stdout {
		if err := p.print(unit); err != nil {
			return err
		}
	}
	if unit.data != nil {
		p.outstanding.Add(-unit.size)
		p.buffers = append(p.buffers, unit.data)
		unit.data = nil
	}
	return nil
}

func (p *receivePipeline) print(unit *receiveUnit) error {
	if unit.data != nil {
		_, err := os.Stdout.Write(unit.data)
		return err
	}
	root, err := p.c.receiveFilesystem()
	if err != nil {
		return err
	}
	for i := range unit.indexes {
		file, err := root.Open(unit.destination(i))
		if err != nil {
			return err
		}
		_, err = io.Copy(os.Stdout, file)
		if closeErr := file.Close(); err == nil {
			err = closeErr
		}
		if removeErr := root.Remove(unit.destination(i)); removeErr != nil {
			log.Warnf("error removing %s: %v", unit.destination(i), removeErr)
		}
		if err != nil {
			return err
		}
	}
	if unit.key != "" {
		if p.c.printed == nil {
			p.c.printed = make(map[string]bool)
		}
		p.c.printed[unit.key] = true
	}
	return nil
}

// dropPartialFiles removes what a failed transfer to the standard output has
// left on the disk. Files that were there before it stay.
func (c *Client) dropPartialFiles() {
	for _, partial := range c.partialFiles {
		if !partial.created {
			continue
		}
		root, err := c.receiveFilesystem()
		if err != nil {
			return
		}
		if err = root.Remove(path.Join(partial.folder, partial.name)); err != nil {
			log.Warnf("error removing %s: %v", partial.name, err)
		}
	}
	c.partialFiles = nil
}

// record notes the files of a unit that are complete at their destination.
func (p *receivePipeline) record(unit *receiveUnit) {
	for i, index := range unit.indexes {
		if unit.placed[i] {
			p.recordFile(index)
			if display := p.c.progressDisplaySnapshot(); display != nil {
				if unit.files[i].Size <= 0 {
					display.transferred(unit.files[i].Name, index+1, 1) // as in its total
				}
				p.c.fmtPrintUpdate()
			}
		}
	}
}

func (p *receivePipeline) recordFile(index int) {
	c := p.c
	c.FilesHasFinished[index] = struct{}{}
	c.numberOfTransferredFiles++
	if c.Options.SendingText {
		return
	}
	c.markFileWrittenByReceiver(index)
	if index < len(c.bundles.identities) {
		if c.bundleCommitted == nil {
			c.bundleCommitted = make(map[string]FileInfo)
		}
		c.bundleCommitted[c.bundles.identities[index]] = c.FilesToTransfer[index]
	}
}

// room tells whether more may be asked for, on top of a pack being put
// together.
func (p *receivePipeline) room(packed int, packBytes int64) bool {
	units := pipelineWindowUnits
	if p.c.Options.Stdout {
		units = 1 // the output must be in order
	}
	if packed > 0 {
		units--
	}
	return len(p.active) < units && p.outstanding.Load()+packBytes < pipelineWindowBytes
}

// plan asks for the next files, as far as the window allows.
func (p *receivePipeline) plan() error {
	c := p.c
	var request pullRequest
	started := time.Now()
	send := func() error {
		if request.Early == "" && len(request.Units) == 0 {
			return nil
		}
		err := p.request(request)
		request, started = pullRequest{}, time.Now()
		return err
	}
	ask := func(unit *receiveUnit, ranges []int64) {
		unit.id = p.nextID
		p.nextID++
		p.activate(unit, ranges)
		request.Units = append(request.Units, dataUnit{ID: unit.id, Files: indexRuns(unit.indexes), Ranges: ranges})
	}

	if p.offered != nil {
		answer, err := p.answerOffer()
		if err != nil {
			return err
		}
		// The sender is waiting for this.
		request.Early = answer
		if err = send(); err != nil {
			return err
		}
	}

	var pack, empty []int
	var packExists, emptyExists []bool
	var packBytes int64
	askPack := func() {
		if len(pack) > 0 {
			ask(p.newPack(pack, packExists), nil)
			pack, packExists, packBytes = nil, nil, 0
		}
	}
	askFile := func(index int, decision receiveDecision, whole bool) error {
		unit, ranges, err := p.newFile(index, decision, whole)
		if err != nil {
			return err
		}
		if unit.left == 0 {
			// Everything is on the disk; only the hash is missing.
			p.active[unit] = struct{}{}
		} else {
			ask(unit, ranges)
		}
		unit.catchUp()
		return nil
	}
	for len(p.again) > 0 && p.room(0, 0) {
		index := p.again[0]
		p.again = p.again[1:]
		if err := askFile(index, receiveDecision{key: partialKey(c.FilesToTransfer[index])}, true); err != nil {
			return err
		}
	}
	for p.nextFile < len(c.FilesToTransfer) && p.room(len(pack), packBytes) {
		index := p.nextFile
		if p.planned[index] {
			p.nextFile++
			continue
		}
		// A question needs the terminal, which the progress bar occupies as
		// long as data flows.
		quiet := len(p.active) == 0 && len(pack) == 0 && len(empty) == 0
		decision, err := p.decide(index, quiet)
		if err != nil {
			return err
		}
		if decision.pending || decision.ask {
			break
		}
		p.nextFile++
		if !decision.requested {
			continue
		}
		file := c.FilesToTransfer[index]
		switch {
		case file.Symlink != "", file.Size <= 0 && len(c.FilesToTransfer) == 1:
			if err = c.createEmptyFileAndFinish(file, index); err != nil {
				return err
			}
			c.FilesHasFinished[index] = struct{}{}
			c.numberOfTransferredFiles++
		case file.Size <= 0:
			empty, emptyExists = append(empty, index), append(emptyExists, !decision.fresh)
			if len(empty) == maxPackFiles {
				p.placeEmpty(empty, emptyExists)
				empty, emptyExists = nil, nil
			}
		case p.inPack(file):
			if packBytes+file.Size > maxPackBytes || len(pack) == maxPackFiles {
				askPack()
			}
			pack, packExists = append(pack, index), append(packExists, !decision.fresh)
			packBytes += file.Size
		case file.Size > maxUnitSize:
			return fmt.Errorf("%s is too large", file.Name)
		default:
			askPack()
			if err = askFile(index, decision, false); err != nil {
				return err
			}
		}
		if time.Since(started) > p.slice {
			askPack()
			if err = send(); err != nil {
				return err
			}
		}
	}
	askPack()
	if len(empty) > 0 {
		p.placeEmpty(empty, emptyExists)
	}
	return send()
}

// inPack tells whether a file is kept in memory until it is complete. The
// output of --stdout goes through a file, as in croc, unless it is a text.
func (p *receivePipeline) inPack(file FileInfo) bool {
	return file.Size <= maxPackedFile && (!p.c.Options.Stdout || p.c.Options.SendingText)
}

// request sends a pull request.
func (p *receivePipeline) request(request pullRequest) error {
	c := p.c
	if !p.introduced {
		p.introduced = true
		request.ReconnectVersion = c.reconnectVersion
		if c.peerInlineMetadata {
			request.ExternalIP = c.advertisedExternalIP()
		}
	}
	body, err := json.Marshal(request)
	if err != nil {
		return err
	}
	c.markStartup("recipient-ready")
	c.markTransferStarted()
	c.updateLifecycle(func(state *transferLifecycle) { state.RecipientRequested = true })
	if err = message.Send(c.connection(0), c.Key, message.Message{Type: message.TypePull, Bytes: body}); err != nil {
		return p.sendError(err)
	}
	return nil
}

// answerOffer decides about the unit that the sender has started.
func (p *receivePipeline) answerOffer() (string, error) {
	c := p.c
	single := len(p.offered) == 1
	wanted := single || !c.Options.Stdout
	exists := make([]bool, len(p.offered))
	for i, index := range p.offered {
		decision, err := p.decide(index, true)
		if err != nil {
			return "", err
		}
		if decision.pending {
			// The decision needs a hash that has not arrived. Until it is made
			// nobody reads the data streams, and what has been sent on them may
			// fill the connection's flow control window, which the message with
			// the hash needs too. So there must be no waiting here.
			wanted = false
			break
		}
		p.decisions[index] = decision
		exists[i] = !decision.fresh
		// Of a file that is partly there, only the rest is needed.
		wanted = wanted && decision.requested &&
			(decision.fresh || decision.replaced || p.inPack(c.FilesToTransfer[index]))
	}
	files := p.offered
	p.offered = nil
	if !wanted {
		p.answer(earlyUnwanted)
		return earlyRefused, nil
	}
	var unit *receiveUnit
	if single && !p.inPack(c.FilesToTransfer[files[0]]) {
		var err error
		if unit, _, err = p.newFile(files[0], p.decisions[files[0]], false); err != nil {
			return "", err
		}
	} else {
		unit = p.newPack(files, exists)
	}
	for _, index := range files {
		delete(p.decisions, index)
		p.planned[index] = true
	}
	unit.id = earlyUnitID
	p.activate(unit, nil)
	p.answer(earlyWanted)
	return earlyAccepted, nil
}

func (p *receivePipeline) newUnit(indexes []int) *receiveUnit {
	c := p.c
	unit := &receiveUnit{
		p: p, indexes: indexes,
		offsets: make([]int64, len(indexes)),
		files:   make([]FileInfo, len(indexes)),
		placed:  make([]bool, len(indexes)),
		waiting: 1,
	}
	for i, index := range indexes {
		unit.files[i] = c.FilesToTransfer[index]
		unit.offsets[i] = unit.size
		unit.size += unit.files[i].Size
		if !unit.files[i].Prepared && unit.files[i].Size > 0 {
			unit.waiting++
		}
	}
	unit.left = chunksOf(unit.size, int64(c.chunkSize()))
	unit.taken = newBitset(unit.left)
	return unit
}

func (p *receivePipeline) newPack(indexes []int, exists []bool) *receiveUnit {
	unit := p.newUnit(indexes)
	unit.exists = exists
	for i, buffer := range p.buffers {
		if int64(cap(buffer)) >= unit.size {
			p.buffers = slices.Delete(p.buffers, i, i+1)
			unit.data = buffer[:unit.size]
			return unit
		}
	}
	size := unit.size
	if size > maxPackBytes/2 {
		size = maxPackBytes // can be used again
	}
	unit.data = make([]byte, unit.size, size)
	return unit
}

// placeEmpty creates empty files. They need no data from the sender.
func (p *receivePipeline) placeEmpty(indexes []int, exists []bool) {
	unit := p.newUnit(indexes)
	unit.exists = exists
	p.active[unit] = struct{}{}
	p.show(unit, nil)
	unit.settle()
}

// newFile prepares to write a file as it arrives, and returns the chunks that
// are needed of it; nil stands for all.
func (p *receivePipeline) newFile(index int, decision receiveDecision, whole bool) (*receiveUnit, []int64, error) {
	c := p.c
	unit := p.newUnit([]int{index})
	unit.key = decision.key
	chunk, chunks := int64(c.chunkSize()), unit.left
	unit.stored = newBitset(chunks)
	unit.digest = xxhash.New()
	if decision.fresh {
		return unit, nil, nil // created with its first chunk
	}
	root, err := c.receiveFilesystem()
	if err != nil {
		return nil, nil, err
	}
	file, err := root.OpenFile(unit.destination(0), os.O_RDWR, 0o666)
	if os.IsNotExist(err) {
		return unit, nil, nil // it has disappeared
	}
	if err != nil {
		return nil, nil, fmt.Errorf("could not open %s: %w", unit.destination(0), err)
	}
	unit.file = file
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, nil, err
	}
	part := decision.partial
	unit.created = part != nil && part.created
	if info.Size() != unit.size {
		// It may be long until its turn comes, and until then the file that is
		// there is of use, should the transfer end early.
		unit.resize = true
		return unit, nil, nil
	}
	if whole {
		return unit, nil, nil
	}
	if part != nil {
		unit.stored, unit.digest, unit.hashed = part.stored, part.digest, part.hashed
	} else if missing := utils.MissingChunksFile(file, unit.size, int(chunk)); len(missing) > 0 {
		wanted := newBitset(chunks)
		for i := 1; i < len(missing); i += 2 {
			for j := range missing[i+1] {
				wanted.set(missing[i]/chunk + j)
			}
		}
		for i := range chunks {
			if !wanted.has(i) {
				unit.stored.set(i)
			}
		}
	}
	unit.taken = slices.Clone(unit.stored)
	unit.left = 0
	for i := range chunks {
		if !unit.stored.has(i) {
			unit.left++
		}
	}
	if unit.left == chunks {
		return unit, nil, nil
	}
	unit.resumed = true
	return unit, unit.stored.missingRanges(chunks, chunk), nil
}

// activate makes a unit known to the workers.
func (p *receivePipeline) activate(unit *receiveUnit, ranges []int64) {
	p.active[unit] = struct{}{}
	p.show(unit, ranges)
	p.outstanding.Add(utils.ChunkRangesBytes(ranges, unit.size, int64(p.c.chunkSize())))
	p.mu.Lock()
	p.units[unit.id] = unit
	p.mu.Unlock()
}

// show brings up the progress output with the first unit. A single file that
// is asked for once more starts a new bar.
func (p *receivePipeline) show(unit *receiveUnit, ranges []int64) {
	if !p.shown || len(p.c.FilesToTransfer) == 1 {
		p.shown = true
		p.c.showPipelineProgress(unit.indexes[0], ranges)
	}
}

// decide tells what to do with a file. Without mayAsk it does not ask the user
// but reports that it would have to.
func (p *receivePipeline) decide(index int, mayAsk bool) (receiveDecision, error) {
	c := p.c
	if decision, ok := p.decisions[index]; ok {
		return decision, nil
	}
	file := &c.FilesToTransfer[index]
	if c.receivesNothing(index) {
		return receiveDecision{}, nil
	}
	if c.Options.SendingText {
		return receiveDecision{requested: true, fresh: true}, nil
	}
	key := partialKey(*file)
	if c.printed[key] {
		return receiveDecision{}, nil
	}
	if partial := p.partial(key, file); partial != nil {
		return receiveDecision{requested: true, key: key, partial: partial}, nil
	}
	isNew, err := p.newDirectory(file.FolderRemote)
	if err != nil {
		return receiveDecision{}, err
	}
	if isNew {
		return receiveDecision{requested: true, fresh: true, key: key}, nil
	}
	state, ok := p.states[index]
	if !ok {
		state = p.inspect(index)
	}
	if state.err != nil {
		return receiveDecision{}, state.err
	}
	if len(state.hash) > 0 && !file.Prepared {
		p.states[index] = state
		return receiveDecision{pending: true}, nil
	}
	if c.overwriteAccepted[key] && !c.receiveChoices[index] {
		// An earlier attempt of this run has asked.
		if c.receiveChoices == nil {
			c.receiveChoices = make(map[int]bool)
		}
		c.receiveChoices[index] = true
	}
	decision, err := c.decideReceiveFile(index, state, mayAsk)
	decision.key = key
	if decision.ask {
		p.states[index] = state
		return decision, err
	}
	delete(p.states, index)
	if c.receiveChoices[index] {
		if c.overwriteAccepted == nil {
			c.overwriteAccepted = make(map[string]bool)
		}
		c.overwriteAccepted[key] = true
	}
	return decision, err
}

// partial returns what an earlier attempt of this run has received of a file,
// if the file has not changed since.
func (p *receivePipeline) partial(key string, file *FileInfo) *partialFile {
	partial := p.c.partialFiles[key]
	if partial == nil {
		return nil
	}
	delete(p.c.partialFiles, key)
	root, err := p.c.receiveFilesystem()
	if err != nil {
		return nil
	}
	info, err := root.Lstat(path.Join(file.FolderRemote, partial.name))
	if err != nil || !info.Mode().IsRegular() || info.Size() != partial.size || !info.ModTime().Equal(partial.modified) ||
		len(partial.stored) != len(newBitset(chunksOf(file.Size, int64(p.c.chunkSize())))) {
		return nil
	}
	file.Name = partial.name
	return partial
}

// newDirectory tells whether a folder was missing when this attempt first came
// across it or one above it, so that nothing can be in the way of the files
// that go there. It stays true while croc fills the folder.
func (p *receivePipeline) newDirectory(dir string) (bool, error) {
	if isNew, ok := p.newDirs[dir]; ok {
		return isNew, nil
	}
	if dir != "." {
		isNew, err := p.newDirectory(path.Dir(dir))
		if err != nil || isNew {
			p.newDirs[dir] = isNew
			return isNew, err
		}
	}
	root, err := p.c.receiveFilesystem()
	if err != nil {
		return false, err
	}
	if err = root.RejectSymlinkPath(dir); err != nil {
		return false, err
	}
	_, err = root.Lstat(dir)
	p.newDirs[dir] = os.IsNotExist(err)
	return p.newDirs[dir], nil
}

// noteFolders runs before croc creates the empty folders of the list, which
// also creates those above them.
func (p *receivePipeline) noteFolders(folders []FileInfo) error {
	for i := range folders {
		if _, err := p.newDirectory(folders[i].FolderRemote); err != nil {
			return err
		}
	}
	return nil
}

// inspect looks at the destination of a file, and starts looking at those of
// the files behind it: reading many small files that are there already takes
// long one by one.
func (p *receivePipeline) inspect(index int) destinationState {
	c := p.c
	p.looked = max(p.looked, index)
	for ; p.looked < min(len(c.FilesToTransfer), index+lookAheadFiles); p.looked++ {
		next := p.looked
		file := c.FilesToTransfer[next]
		if p.planned[next] || c.receivesNothing(next) || !file.Mode.IsRegular() || file.Size > maxPackedFile {
			continue
		}
		if isNew, err := p.newDirectory(file.FolderRemote); err != nil || isNew {
			continue
		}
		verified := c.verifiedHash(next)
		look := make(chan destinationState, 1)
		p.looks[next] = look
		p.background.Go(func() {
			p.lookers <- struct{}{}
			look <- c.inspectDestination(file, verified)
			<-p.lookers
		})
	}
	if look, ok := p.looks[index]; ok {
		delete(p.looks, index)
		return <-look
	}
	return c.inspectDestination(c.FilesToTransfer[index], c.verifiedHash(index))
}

// unit finds the unit of a data frame. It waits for the decision about the
// first one. No unit and no error means that the data is not wanted.
func (p *receivePipeline) unit(id uint32) (*receiveUnit, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for id == earlyUnitID && p.early == earlyUndecided && !p.closed {
		p.changed.Wait()
	}
	if p.closed || (id == earlyUnitID && p.early == earlyUnwanted) {
		return nil, nil
	}
	unit := p.units[id]
	if unit == nil {
		return nil, fmt.Errorf("data for unit %d, which was not asked for", id)
	}
	return unit, nil
}

// work receives chunks on one data stream.
func (p *receivePipeline) work(conn *comm.Comm) {
	c, attempt := p.c, p.attempt
	defer func() {
		if r := recover(); r != nil {
			attempt.report(fmt.Errorf("receive data panic: %v", r))
		}
	}()
	var frame, unpacked []byte
	started := false
	for {
		data, err := conn.ReceiveInto(frame)
		if err != nil {
			if !p.isClosed() && c.ctxErr() == nil && c.activeTransferStarted() {
				attempt.reportUnlessFinished(transferDisconnectError{err: err})
			}
			return
		}
		frame = data
		if len(data) == 1 && data[0] == 1 {
			continue // keep-alive
		}
		// The data streams open before the key exchange has ended.
		select {
		case <-attempt.secured:
		case <-attempt.ctx.Done():
			return
		}
		data, err = crypt.DecryptAEADInPlace(data, c.dataAEAD)
		if err != nil {
			attempt.report(err)
			return
		}
		if !started {
			started = true
			c.markStartup("first-decrypted-data-byte")
		}
		if len(data) < unitHeaderSize {
			attempt.fail(errors.New("data frame is too short"))
			return
		}
		id, compressed, position := parseUnitHeader(data)
		data = data[unitHeaderSize:]
		unit, err := p.unit(id)
		if err == nil && unit != nil {
			if compressed {
				data, err = compress.DecompressTo(unpacked, data, int64(c.chunkSize()))
				unpacked = data
			}
			if err == nil {
				err = unit.accept(position, data)
			}
		}
		if err != nil {
			attempt.fail(err)
			return
		}
	}
}

// accept stores a chunk.
func (u *receiveUnit) accept(position uint64, data []byte) error {
	chunk := int64(u.p.c.chunkSize())
	at := int64(position)
	if position >= uint64(u.size) || at%chunk != 0 || int64(len(data)) != min(chunk, u.size-at) {
		return fmt.Errorf("invalid data chunk: %d bytes at %d of %d", len(data), position, u.size)
	}
	number := at / chunk
	u.mu.Lock()
	if u.taken.has(number) {
		u.mu.Unlock()
		return fmt.Errorf("data chunk at %d was not asked for or came twice", at)
	}
	u.taken.set(number)
	var file *os.File
	if u.data == nil {
		if file = u.openNew(); file == nil {
			defer u.mu.Unlock()
			return u.openErr
		}
	}
	u.mu.Unlock()

	// Storing needs no lock: no two workers have the same chunk.
	if file == nil {
		copy(u.data[at:], data)
	} else if _, err := file.WriteAt(data, at); err != nil {
		return err
	}

	u.mu.Lock()
	u.left--
	last := u.left == 0
	hash := false
	if file != nil {
		u.stored.set(number)
		hash = !u.hashing && u.hashed == at
		u.hashing = u.hashing || hash
	}
	u.mu.Unlock()
	// H4 of the benchmark: the time between consecutive chunk completions.
	benchtiming.Record("chunk-done")
	if last {
		benchtiming.MarkEach("last-byte-written")
	}
	u.p.arrived(u, at, len(data))
	if file == nil {
		if last {
			u.settle()
		}
		return nil
	}
	if hash {
		_, _ = u.digest.Write(data)
		return u.hashFrom(at + int64(len(data)))
	}
	return nil
}

// arrived counts stored data, and asks for more when the window has room again.
func (p *receivePipeline) arrived(unit *receiveUnit, position int64, n int) {
	p.c.unitProgress(unit.indexes, unit.offsets, position, n)
	if unit.file == nil {
		return // a pack stays in memory until it is in place
	}
	if left := p.outstanding.Add(-int64(n)); left < pipelineWindowBytes && left+int64(n) >= pipelineWindowBytes {
		p.signal()
	}
}

// openNew returns the file of the unit. With the first chunk it creates it, or
// gives the one that is there its new size. The caller holds mu.
func (u *receiveUnit) openNew() *os.File {
	if u.openErr != nil {
		return nil
	}
	if u.resize {
		u.resize = false
		if err := u.file.Truncate(u.size); err != nil {
			u.openErr = fmt.Errorf("could not truncate %s: %w", u.destination(0), err)
			return nil
		}
	}
	if u.file != nil {
		return u.file
	}
	file, err := func() (*os.File, error) {
		root, err := u.p.c.receiveFilesystem()
		if err != nil {
			return nil, err
		}
		if err = root.MkdirAll(u.files[0].FolderRemote, os.ModePerm); err != nil {
			return nil, err
		}
		file, err := root.OpenFile(u.destination(0), os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o666)
		if err != nil {
			return nil, err
		}
		setCreatedMode(file, u.files[0].Mode)
		if err = file.Truncate(u.size); err != nil {
			file.Close()
			return nil, err
		}
		return file, nil
	}()
	if err != nil {
		u.openErr = fmt.Errorf("could not create %s: %w", u.destination(0), err)
		return nil
	}
	u.file, u.created = file, true
	return file
}

func setCreatedMode(file *os.File, mode os.FileMode) {
	if needsChmod(mode) {
		if err := file.Chmod(mode.Perm()); err != nil {
			log.Error(err)
		}
	}
}

// catchUp starts hashing what is already on the disk.
func (u *receiveUnit) catchUp() {
	if u.file == nil {
		return
	}
	u.mu.Lock()
	start := !u.hashing && (u.hashed == u.size || u.stored.has(u.hashed/int64(u.p.c.chunkSize())))
	from := u.hashed
	u.hashing = u.hashing || start
	u.mu.Unlock()
	if start {
		u.p.background.Go(func() {
			if err := u.hashFrom(from); err != nil {
				u.p.attempt.fail(err)
			}
		})
	}
}

// hashFrom goes on with the hash of the file: everything before from is in it.
// It reads back the chunks that came early, as far as there is no gap. The
// caller has set hashing, so there is only one at a time.
func (u *receiveUnit) hashFrom(from int64) error {
	chunk := int64(u.p.c.chunkSize())
	for {
		stop := u.p.isClosed()
		u.mu.Lock()
		u.hashed = from
		to := from
		for !stop && to < u.size && to-from < hashReadSize && u.stored.has(to/chunk) {
			to = min(to+chunk, u.size)
		}
		if to == from {
			u.hashing = false
			u.mu.Unlock()
			if from == u.size {
				u.settle()
			}
			return nil
		}
		u.mu.Unlock()
		if int64(len(u.scratch)) < to-from {
			u.scratch = make([]byte, max(to-from, hashReadSize))
		}
		if _, err := u.file.ReadAt(u.scratch[:to-from], from); err != nil {
			return fmt.Errorf("read back %s: %w", u.destination(0), err)
		}
		_, _ = u.digest.Write(u.scratch[:to-from])
		from = to
	}
}

// settle takes away one thing that the unit waits for. After the last one it is
// checked and put in place.
func (u *receiveUnit) settle() {
	u.mu.Lock()
	u.waiting--
	ready := u.waiting == 0
	u.mu.Unlock()
	if ready {
		u.p.background.Go(u.finish)
	}
}

func (u *receiveUnit) finish() {
	if u.file != nil {
		u.err = u.finishFile()
	} else {
		u.err = u.placeFiles()
	}
	p := u.p
	p.mu.Lock()
	p.finished = append(p.finished, u)
	p.mu.Unlock()
	p.signal()
}

func (u *receiveUnit) mismatch(i int) error {
	return fmt.Errorf("%w: %s", errContentMismatch, u.destination(i))
}

// finishFile checks a file that was written as it arrived.
func (u *receiveUnit) finishFile() error {
	file, info := u.file, &u.files[0]
	if !bytes.Equal(u.digest.Sum(nil), info.Hash) {
		file.Close()
		return u.mismatch(0)
	}
	root, err := u.p.c.receiveFilesystem()
	if err != nil {
		file.Close()
		return err
	}
	if err = closeWithTime(file, info.ModTime, func() error {
		return root.Chtimes(u.destination(0), info.ModTime, info.ModTime)
	}); err != nil {
		return err
	}
	u.placed[0] = true
	return nil
}

// closeWithTime closes a complete file and gives it the sender's modification
// time, by name where that is not possible through the open file.
func closeWithTime(file *os.File, modified time.Time, byName func() error) error {
	done, err := modified.IsZero(), error(nil)
	if !done {
		done, err = setFileTimes(file, modified)
	}
	if closeErr := file.Close(); closeErr != nil {
		return closeErr
	}
	if !done {
		err = byName()
	}
	if err != nil {
		log.Warnf("set modification time of %s: %v", file.Name(), err)
	}
	return nil
}

// placeFiles checks the files of a pack and writes them. Nothing is on the disk
// before all of them are right.
func (u *receiveUnit) placeFiles() error {
	p := u.p
	for i := range u.files {
		if u.files[i].Size > 0 && !bytes.Equal(sumOf(xxhash.New(), u.contents(i)), u.files[i].Hash) {
			return u.mismatch(i)
		}
	}
	if p.c.Options.SendingText {
		u.placed[0] = true
		return nil
	}
	root, err := p.c.receiveFilesystem()
	if err != nil {
		return err
	}
	// The files of a folder come one after another, so that only a few folders
	// are open at a time.
	dirs := make(map[string]*packDir)
	places := make([]packPlace, len(u.files))
	for i := range u.files {
		name, err := receivefs.Normalize(u.destination(i), false)
		if err != nil {
			return err
		}
		folder := path.Dir(name)
		dir := dirs[folder]
		if dir == nil {
			dir = &packDir{name: folder, order: len(dirs)}
			dirs[folder] = dir
		}
		dir.files++
		places[i] = packPlace{file: i, dir: dir, name: path.Base(name)}
	}
	slices.SortStableFunc(places, func(a, b packPlace) int { return a.dir.order - b.dir.order })
	defer func() {
		for _, dir := range dirs {
			dir.close()
		}
	}()
	errs := make([]error, len(u.files))
	var next atomic.Int64
	var failed atomic.Bool
	var group sync.WaitGroup
	for range min(packWriters, len(u.files)) {
		group.Go(func() {
			for !failed.Load() {
				n := int(next.Add(1) - 1)
				if n >= len(places) {
					return
				}
				place := places[n]
				i := place.file
				p.writers <- struct{}{}
				errs[i] = u.placeFile(root, place)
				<-p.writers
				u.placed[i] = errs[i] == nil
				if errs[i] != nil {
					failed.Store(true)
				}
			}
		})
	}
	group.Wait()
	return errors.Join(errs...)
}

// packPlace is where a file of a pack goes: the file's number in the pack and
// its name in the folder, in the form in which receivefs writes names.
type packPlace struct {
	file int
	dir  *packDir
	name string
}

// packDir is a folder that files of a pack go to. It is open from its first file
// to its last one.
type packDir struct {
	name  string
	order int

	mu    sync.Mutex
	files int // still to come
	root  *os.Root
}

func (d *packDir) open(root *receivefs.Root) (*os.Root, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.root != nil {
		return d.root, nil
	}
	if err := root.MkdirAll(d.name, os.ModePerm); err != nil {
		return nil, err
	}
	dir, err := root.OpenDir(d.name)
	if err != nil {
		return nil, err
	}
	d.root = dir
	return dir, nil
}

// done tells that one more file is in place.
func (d *packDir) done() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.files--; d.files == 0 && d.root != nil {
		d.root.Close()
		d.root = nil
	}
}

func (d *packDir) close() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.root != nil {
		d.root.Close()
		d.root = nil
	}
}

// placeFile writes one file of a pack.
func (u *receiveUnit) placeFile(root *receivefs.Root, place packPlace) error {
	i := place.file
	info := &u.files[i]
	dir, err := place.dir.open(root)
	if err != nil {
		return err
	}
	defer place.dir.done()
	var file *os.File
	if u.exists[i] {
		file, err = root.OpenFile(u.destination(i), os.O_RDWR, 0o666)
		if err == nil {
			err = file.Truncate(info.Size)
		}
		if err != nil && !os.IsNotExist(err) {
			if file != nil {
				file.Close()
			}
			return fmt.Errorf("could not open %s: %w", u.destination(i), err)
		}
	}
	created := file == nil
	if created {
		file, err = dir.OpenFile(place.name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
		if err != nil {
			return fmt.Errorf("could not create %s: %w", u.destination(i), err)
		}
		setCreatedMode(file, info.Mode)
	}
	if info.Size > 0 {
		_, err = file.Write(u.contents(i))
	}
	if err != nil {
		file.Close()
	} else {
		err = closeWithTime(file, info.ModTime, func() error { return dir.Chtimes(place.name, info.ModTime, info.ModTime) })
	}
	if err != nil && created {
		_ = dir.Remove(place.name)
	}
	return err
}
