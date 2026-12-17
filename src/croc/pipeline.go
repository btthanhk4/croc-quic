package croc

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"sort"

	"github.com/schollz/croc/v11/src/quictransport"
	"github.com/schollz/croc/v11/src/utils"
)

// Transfer pipeline (croc-quic).
//
// croc moves one unit of data at a time, a large file or a bundle of small
// ones: the receiver asks for it, the sender announces it, the receiver says
// that it is ready, the data flows, and both confirm the end. The path is idle
// for two or three round trips per unit, so a folder of many files waits
// longer than it transfers, and the first byte waits for all of that after the
// key exchange.
//
// Between two peers that announce pipelineFeature the data streams stay busy
// from the file list to the last byte:
//
//   - Both sides open the data streams during the key exchange.
//   - The sender starts the first unit right behind the file list, up to
//     earlyCredit. The receiver leaves that data unread until the user has
//     accepted the transfer and the destination has been checked, and then
//     tells the sender to go on with the unit or to drop it.
//   - The receiver asks for further units ahead of the data (TypePull), up to
//     pipelineWindowBytes, and for more as data arrives. Every data frame names
//     its unit, so that units need neither announcement nor confirmation.
//   - The file list does not wait for the hashes of the files: those still
//     missing follow it (TypeFileHashes). The receiver hashes each file while
//     it arrives and puts nothing under its final name as complete, records
//     nothing and prints nothing before the hash is right.
//   - The receiver's TypeFinished is the last message. Nobody answers it.
//
// Everything else is as in croc: one room per stream, AES-256-GCM on every
// frame with the key of the PAKE, the same file list, prompts and rules for
// destinations, and the same resume of a partial file by its missing chunks.
// A peer without the feature gets croc's protocol.
const (
	pipelineFeature = "croc-quic-pipeline-1"
	// noPipelineEnv set to 1 makes a client transfer as croc does, for
	// experiments that compare the two.
	noPipelineEnv = "CROC_NO_PIPELINE"

	// Files up to maxPackedFile travel in packs. A pack is kept in memory,
	// checked as a whole and then written, so it must stay small; it must also
	// be large compared with what the path holds per file.
	maxPackedFile = 1 << 20
	maxPackBytes  = 2 << 20
	maxPackFiles  = 1024

	// What the receiver asks for before the data arrives: enough for 1 Gbit/s
	// and a round trip of 250 ms. It also bounds the receiver's memory.
	pipelineWindowBytes = 32 << 20
	pipelineWindowUnits = 64

	// earlyUnitID is the unit that the sender starts by itself; earlyCredit
	// is how much of it goes out before the receiver's answer, which may take
	// as long as a user needs to read a question. All of it has to fit into
	// the receiver's QUIC windows with room to spare: the streams share the
	// window of the connection, and data that nobody reads yet must not hold
	// up the file list and the hashes on the control stream.
	earlyUnitID   = 1
	earlyCredit   = 8 << 20
	earlyAccepted = "go"
	earlyRefused  = "drop"

	// A data frame is, inside its encryption, a header and up to one chunk of
	// data: the unit's ID shifted left by one, with bit 0 set when the data is
	// compressed (4 bytes), and the position of the data in the unit (8
	// bytes), both little-endian.
	unitHeaderSize = 12

	hashSize = 8 // of xxhash, the only hash of the pipeline

	_ = uint(quictransport.ClientInitialReceiveWindow - earlyCredit - 1<<20) // see earlyCredit

	// maxUnitSize keeps the receiver's record of the chunks of a file below
	// 1 GiB, whatever size the sender claims.
	maxUnitSize = 1 << 47
)

// dataUnit names the files of a unit: one file, or a pack of small files whose
// contents follow one another.
type dataUnit struct {
	ID uint32 `json:"i"`
	// Files holds runs of file indexes: first index, count, first index, ...
	Files []int `json:"f"`
	// Ranges are the chunks wanted of a single file that is partly there, in
	// the format of RemoteFileRequest. Empty means all of it.
	Ranges []int64 `json:"r,omitempty"`
}

// pullRequest is the body of TypePull, from the receiver.
type pullRequest struct {
	// Early answers the unit that the sender has started: earlyAccepted or
	// earlyRefused. It comes before or with the first unit.
	Early string     `json:"e,omitempty"`
	Units []dataUnit `json:"u,omitempty"`
	// The first request also tells what croc's first file request does.
	ExternalIP       string `json:"ip,omitempty"`
	ReconnectVersion int    `json:"rv,omitempty"`
}

// fileHashes is the body of TypeFileHashes, from the sender.
type fileHashes struct {
	Files  []int  `json:"f"` // runs, as in dataUnit
	Hashes []byte `json:"h"` // hashSize bytes for each of the files
}

// pipelineAllowed tells whether this client offers the pipeline. A sender that
// asks before it sends needs the receiver's request first, and the pipeline
// hashes with xxhash only.
func pipelineAllowed(options Options) bool {
	if options.Ask || os.Getenv(noPipelineEnv) == "1" {
		return false
	}
	return !options.IsSender || options.HashAlgorithm == "" || options.HashAlgorithm == defaultHashAlgorithm
}

// offersPipeline is pipelineAllowed for this transfer. Tailcat connections
// replace the relay's streams in the middle of the negotiation, which the
// pipeline does not do; croc-quic's builds have no Tailcat.
func (c *Client) offersPipeline() bool {
	return c.pipelineAllowed && !c.dataTransport().Available()
}

// openPipeline runs as soon as the peer's key exchange message shows that the
// peer uses the pipeline too. It opens the data streams while the key exchange
// goes on: the relay already knows the room, and nothing is sent or read on
// them before the peer has proved that it knows the code.
func (c *Client) openPipeline(attempt *transferAttemptState) {
	if attempt == nil || attempt.ctx == nil || attempt.pipelined() || !c.peerPipeline || !c.offersPipeline() {
		return
	}
	attempt.secured = make(chan struct{})
	attempt.failures = make(chan error, 1)
	if c.Options.IsSender {
		attempt.sending = newSendPipeline(c, attempt)
	} else {
		attempt.receiving = newReceivePipeline(c, attempt)
	}
	c.startRelayDataChannels(attempt)
}

func (a *transferAttemptState) pipelined() bool {
	return a != nil && (a.sending != nil || a.receiving != nil)
}

// pipelined tells whether the current attempt uses the pipeline.
func (c *Client) pipelined() bool { return c.bundleState().attempt.pipelined() }

// fail ends the attempt with an error that has its cause on this side, such as
// an unreadable file or a full disk. The control loop picks it up and tells the
// peer, who would otherwise take the lost streams for a network failure and
// try to reconnect.
func (a *transferAttemptState) fail(err error) {
	if err == nil {
		return
	}
	select {
	case a.failures <- err:
	default:
	}
}

// pipelineWake is where the control loop waits for work of the pipeline.
func (a *transferAttemptState) pipelineWake() <-chan struct{} {
	if a.receiving == nil {
		return nil
	}
	return a.receiving.wake
}

// closePipeline wakes everything that waits inside the pipeline of an attempt
// that has ended. Connections are closed by the caller.
func (a *transferAttemptState) closePipeline() {
	if a.sending != nil {
		a.sending.close()
	}
	if a.receiving != nil {
		a.receiving.close()
	}
}

// releasePipeline gives up the files of an ended attempt. Its data workers
// have returned.
func (a *transferAttemptState) releasePipeline() {
	if a.sending != nil {
		a.sending.release()
	}
	if a.receiving != nil {
		a.receiving.release()
	}
}

// indexRuns writes ascending indexes as runs: first, count, first, count, ...
func indexRuns(indexes []int) []int {
	var runs []int
	for _, index := range indexes {
		if n := len(runs); n > 0 && runs[n-2]+runs[n-1] == index {
			runs[n-1]++
		} else {
			runs = append(runs, index, 1)
		}
	}
	return runs
}

// expandRuns undoes indexRuns for runs from the peer: the indexes must ascend
// and lie below files, and there may be at most limit of them.
func expandRuns(runs []int, files, limit int) ([]int, error) {
	if len(runs) == 0 || len(runs)%2 != 0 {
		return nil, errors.New("invalid list of file indexes")
	}
	var indexes []int
	end := 0
	for i := 0; i < len(runs); i += 2 {
		first, count := runs[i], runs[i+1]
		if first < end || count < 1 || first >= files || count > files-first || count > limit-len(indexes) {
			return nil, fmt.Errorf("invalid run of %d files from index %d", count, first)
		}
		for j := range count {
			indexes = append(indexes, first+j)
		}
		end = first + count
	}
	return indexes, nil
}

// layoutUnit checks that files may form a unit, and returns where each of them
// starts in it and how long it is.
func layoutUnit(files []FileInfo, indexes []int) (offsets []int64, size int64, err error) {
	offsets = make([]int64, len(indexes))
	for i, index := range indexes {
		length := files[index].Size
		if files[index].Symlink != "" || length <= 0 {
			return nil, 0, fmt.Errorf("file %d has no data to transfer", index)
		}
		if length > maxUnitSize {
			return nil, 0, fmt.Errorf("file %d is too large", index)
		}
		if len(indexes) > 1 && (length > maxPackedFile || size+length > maxPackBytes) {
			return nil, 0, errors.New("pack of files is too large")
		}
		offsets[i] = size
		size += length
	}
	return offsets, size, nil
}

// firstUnit is the unit that the sender starts before the receiver asks: the
// first files that have data, as if the receiver had none of them.
func firstUnit(files []FileInfo) *dataUnit {
	var pack []int
	var size int64
	for i := range files {
		length := files[i].Size
		if !files[i].Mode.IsRegular() || files[i].Symlink != "" || length <= 0 {
			continue // the receiver makes these from the file list
		}
		if length > maxPackedFile {
			if len(pack) == 0 {
				pack = []int{i}
			}
			break
		}
		if size+length > maxPackBytes || len(pack) == maxPackFiles {
			break
		}
		pack = append(pack, i)
		size += length
	}
	if len(pack) == 0 {
		return nil
	}
	return &dataUnit{ID: earlyUnitID, Files: indexRuns(pack)}
}

// validateRanges checks chunk ranges from the peer: ascending runs of whole
// chunks of the transfer's chunk size inside the file.
func validateRanges(ranges []int64, size, chunk int64) error {
	if len(ranges) == 0 {
		return nil
	}
	if len(ranges)%2 != 1 || len(ranges) < 3 || ranges[0] != chunk {
		return errors.New("invalid chunk ranges")
	}
	end := int64(0)
	for i := 1; i < len(ranges); i += 2 {
		start, count := ranges[i], ranges[i+1]
		if start < end || start%chunk != 0 || start >= size || count < 1 || count > (size-start+chunk-1)/chunk {
			return fmt.Errorf("invalid range of %d chunks at %d", count, start)
		}
		end = start + count*chunk
	}
	return nil
}

func putUnitHeader(header []byte, id uint32, compressed bool, position int64) {
	word := id << 1
	if compressed {
		word |= 1
	}
	binary.LittleEndian.PutUint32(header, word)
	binary.LittleEndian.PutUint64(header[4:], uint64(position))
}

func parseUnitHeader(header []byte) (id uint32, compressed bool, position uint64) {
	word := binary.LittleEndian.Uint32(header)
	return word >> 1, word&1 != 0, binary.LittleEndian.Uint64(header[4:])
}

// memberAt returns the index in offsets of the file that holds position.
func memberAt(offsets []int64, position int64) int {
	return max(0, sort.Search(len(offsets), func(i int) bool { return offsets[i] > position })-1)
}

// showPipelineProgress prepares the progress output: one bar for a single
// file, as croc shows it, or one for all files together.
func (c *Client) showPipelineProgress(index int, ranges []int64) {
	if len(c.FilesToTransfer) > 1 {
		c.ensureProgressDisplay(true)
		c.setProgressBar(nil)
		return
	}
	c.FilesToTransferCurrentNum = index
	c.CurrentFileChunkRanges = ranges
	c.setBar()
}

// unitProgress reports n transferred bytes at position of a unit.
func (c *Client) unitProgress(indexes []int, offsets []int64, position int64, n int) {
	counters := c.receiveMutex
	if c.Options.IsSender {
		counters = c.mutex
	}
	counters.Lock()
	c.TotalSent += int64(n)
	c.TotalChunksTransferred++
	counters.Unlock()
	display := c.progressDisplaySnapshot()
	if display == nil {
		c.addProgress(int64(n))
		return
	}
	index := indexes[memberAt(offsets, position)]
	display.transferred(c.FilesToTransfer[index].Name, index+1, int64(n))
}

// bitset is a set of chunk numbers.
type bitset []uint64

func newBitset(n int64) bitset { return make(bitset, (n+63)/64) }

func (b bitset) has(i int64) bool { return b[i/64]&(1<<(i%64)) != 0 }
func (b bitset) set(i int64)      { b[i/64] |= 1 << (i % 64) }

// missingRanges lists the first n chunks that are not in b, in the format of
// RemoteFileRequest.
func (b bitset) missingRanges(n, chunk int64) []int64 {
	var ranges []int64
	for i := int64(0); i < n; i++ {
		switch {
		case b.has(i):
		case len(ranges) > 0 && ranges[len(ranges)-2]+ranges[len(ranges)-1]*chunk == i*chunk:
			ranges[len(ranges)-1]++
		case len(ranges) == 0:
			ranges = append(ranges, chunk, 0, 0)
			ranges[1], ranges[2] = i*chunk, 1
		default:
			ranges = append(ranges, i*chunk, 1)
		}
	}
	return ranges
}

// chunksOf counts the chunks of a unit of the given size.
func chunksOf(size, chunk int64) int64 { return int64(utils.ChunkRangesCount(nil, size, chunk)) }
