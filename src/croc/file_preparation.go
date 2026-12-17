package croc

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/cespare/xxhash/v2"

	"github.com/schollz/croc/v11/src/compress"
	log "github.com/schollz/croc/v11/src/logger"
	"github.com/schollz/croc/v11/src/message"
	"github.com/schollz/croc/v11/src/utils"
)

type filePrepared struct {
	Index        int    `json:"i"`
	Hash         []byte `json:"h"`
	IsCompressed bool   `json:"c"`
}

type filePreparationScratch struct {
	compressionSample []byte
	compressionOutput []byte
	contents          []byte
}

const (
	// preparationWorkers is how many files are read at once. With small files
	// most of the time goes into opening them.
	preparationWorkers = 8
	// Reading a file of this size shows its progress.
	largeFileSize = 1e7
)

// filePreparation follows the reading of the files to send. A pipelined
// transfer starts before it has finished.
type filePreparation struct {
	// mu guards what the reading finds out: Hash, IsCompressed and Prepared in
	// Client.FilesToTransfer, and Client.sourceSnapshots.
	mu      sync.Mutex
	ready   []int         // files read so far, in the order of their completion
	changed chan struct{} // closed when ready grows
	large   sync.Mutex    // held for a file that shows its progress
}

// done records what reading the file has found out.
func (p *filePreparation) done(c *Client, index int, hash []byte, compressible bool, snapshot os.FileInfo) {
	p.mu.Lock()
	defer p.mu.Unlock()
	file := &c.FilesToTransfer[index]
	file.Hash, file.IsCompressed, file.Prepared = hash, compressible, true
	c.sourceSnapshots[index] = snapshot
	p.ready = append(p.ready, index)
	if p.changed != nil {
		close(p.changed)
		p.changed = nil
	}
}

// since returns the files read after the first n, and a channel that is closed
// when there are more.
func (p *filePreparation) since(n int) ([]int, <-chan struct{}) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.changed == nil {
		p.changed = make(chan struct{})
	}
	return slices.Clone(p.ready[min(n, len(p.ready)):]), p.changed
}

// snapshot returns copies of the entries of the given files.
func (p *filePreparation) snapshot(c *Client, indexes []int) ([]FileInfo, []os.FileInfo) {
	p.mu.Lock()
	defer p.mu.Unlock()
	files := make([]FileInfo, len(indexes))
	snapshots := make([]os.FileInfo, len(indexes))
	for i, index := range indexes {
		files[i], snapshots[i] = c.FilesToTransfer[index], c.sourceSnapshots[index]
	}
	return files, snapshots
}

// list returns a copy of the file list as it is now, and the files with data
// in it that have not been read. The hashes of links and empty files are of no
// use to the receiver.
func (p *filePreparation) list(c *Client) (files []FileInfo, missing []int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	files = slices.Clone(c.FilesToTransfer)
	for i := range files {
		if !files[i].Prepared && files[i].Size > 0 && files[i].Symlink == "" {
			missing = append(missing, i)
		}
	}
	return files, missing
}

type preparationFailure struct{ err error }

func (c *Client) recordPreparationFailure(err error) {
	c.preparationErr.Store(preparationFailure{err: err})
	c.stop.Cancel()
}

// hashSourceFile hashes a file to send. Its progress bar gives way to the one of
// the transfer, which may start before the hash is there.
func (c *Client) hashSourceFile(name, algorithm string, showProgress ...bool) ([]byte, error) {
	ctx := utils.WithHiddenProgress(c.clientContext(), c.activeTransferStarted)
	return utils.HashFileCtx(ctx, name, algorithm, showProgress...)
}

func sourceFilePath(fileInfo FileInfo) string {
	return filepath.Clean(fileInfo.FolderSource + string(os.PathSeparator) + fileInfo.Name)
}

func sourceInfoMatches(expected FileInfo, before, after os.FileInfo) bool {
	if before == nil || after == nil {
		return false
	}
	return expected.Size == before.Size() && expected.ModTime.Equal(before.ModTime()) &&
		expected.Mode == before.Mode() && before.Size() == after.Size() &&
		before.ModTime().Equal(after.ModTime()) && before.Mode() == after.Mode() &&
		os.SameFile(before, after)
}

func (c *Client) prepareFile(index int, algorithm string, scratch *filePreparationScratch) error {
	if index < 0 || index >= len(c.FilesToTransfer) {
		return fmt.Errorf("invalid file preparation index %d", index)
	}
	entries, _ := c.preparation.snapshot(c, []int{index})
	fileInfo := entries[0]
	fullPath := sourceFilePath(fileInfo)
	if algorithm == defaultHashAlgorithm && fileInfo.Mode.IsRegular() && fileInfo.Size <= maxPackedFile {
		return c.prepareSmallFile(index, fileInfo, fullPath, scratch)
	}
	if fileInfo.Size > largeFileSize {
		c.preparation.large.Lock()
		defer c.preparation.large.Unlock()
	}
	before, err := os.Lstat(fullPath)
	if err != nil {
		return err
	}

	compressible := fileInfo.IsCompressed
	if !c.Options.NoCompress && fileInfo.Mode.IsRegular() && fileInfo.Size > 0 {
		if scratch.compressionSample == nil {
			scratch.compressionSample = make([]byte, compressionSampleSize)
		}
		compressible, scratch.compressionOutput = shouldCompressFile(
			fullPath,
			scratch.compressionSample,
			scratch.compressionOutput,
		)
	}
	hash, err := c.stop.hash(fullPath, algorithm, fileInfo.Size > largeFileSize)
	if err != nil {
		return err
	}
	after, err := os.Lstat(fullPath)
	if err != nil {
		return err
	}
	if !sourceInfoMatches(fileInfo, before, after) {
		return fmt.Errorf("source changed while preparing %s", fullPath)
	}
	if fileInfo.Mode&os.ModeSymlink != 0 {
		target, readErr := os.Readlink(fullPath)
		if readErr != nil {
			return fmt.Errorf("read symlink %q: %w", fullPath, readErr)
		}
		if target != fileInfo.Symlink {
			return fmt.Errorf("symlink target changed while preparing %q", fullPath)
		}
	}
	c.preparation.done(c, index, hash, compressible, after)
	log.Debugf("hashed %s to %x using %s", fullPath, hash, algorithm)
	return nil
}

// prepareSmallFile is prepareFile for a regular file that fits in memory: it
// opens and reads the file once.
func (c *Client) prepareSmallFile(index int, info FileInfo, path string, scratch *filePreparationScratch) error {
	file, before, err := openSource(info, nil)
	if err != nil {
		return err
	}
	defer file.Close()
	if int64(cap(scratch.contents)) < info.Size {
		scratch.contents = make([]byte, maxPackedFile)
	}
	data := scratch.contents[:info.Size]
	if _, err = io.ReadFull(file, data); err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	after, err := file.Stat()
	if err != nil {
		return err
	}
	if !sourceInfoMatches(info, before, after) {
		return fmt.Errorf("source changed while preparing %s", path)
	}
	compressible := false
	if !c.Options.NoCompress && len(data) > 0 {
		sample := data[:min(len(data), compressionSampleSize)]
		scratch.compressionOutput = compress.CompressTo(scratch.compressionOutput, sample)
		compressible = len(scratch.compressionOutput)*100 < len(sample)*98
	}
	c.preparation.done(c, index, sumOf(xxhash.New(), data), compressible, after)
	return nil
}

func (c *Client) prepareAllFiles(algorithm string, force bool) error {
	var indexes []int
	for i := range c.FilesToTransfer {
		if force || !c.FilesToTransfer[i].Prepared {
			indexes = append(indexes, i)
		}
	}
	return c.prepareFiles(indexes, algorithm, nil)
}

// prepareFiles reads files in parallel. It starts them in order and calls
// started, if set, with each, from one goroutine at a time.
func (c *Client) prepareFiles(indexes []int, algorithm string, started func(int)) error {
	errs := make([]error, len(indexes))
	var mu sync.Mutex
	var next int
	var failed bool
	var group sync.WaitGroup
	for range min(preparationWorkers, len(indexes)) {
		group.Go(func() {
			var scratch filePreparationScratch
			for {
				mu.Lock()
				i := next
				if failed || i >= len(indexes) {
					mu.Unlock()
					return
				}
				next++
				if started != nil {
					started(indexes[i])
				}
				mu.Unlock()
				err := c.ctxErr()
				if err == nil {
					err = c.prepareFile(indexes[i], algorithm, &scratch)
				}
				if err != nil {
					errs[i] = err
					mu.Lock()
					failed = true
					mu.Unlock()
				}
			}
		})
	}
	group.Wait()
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

func (c *Client) finalizeHashNegotiation() error {
	requested := c.Options.HashAlgorithm
	if requested == "" {
		requested = defaultHashAlgorithm
	}
	if c.preparedHashAlgorithm == progressiveHashAlgorithm && c.peerProgressiveHash {
		c.Options.HashAlgorithm = progressiveHashAlgorithm
		return nil
	}
	if c.preparedHashAlgorithm == progressiveHashAlgorithm {
		// Peers without progressive hash support, including v11.3 and current
		// browser receivers, only accept the eager xxhash wire format.
		c.Options.HashAlgorithm = defaultHashAlgorithm
		c.preparedHashAlgorithm = defaultHashAlgorithm
		return c.prepareAllFiles(defaultHashAlgorithm, true)
	}
	c.Options.HashAlgorithm = requested
	return c.prepareAllFiles(requested, false)
}

func (c *Client) startRemainingFilePreparation() {
	c.remainingPreparationOnce.Do(func() {
		go func() {
			var scratch filePreparationScratch
			for i := range c.FilesToTransfer {
				if c.FilesToTransfer[i].Prepared {
					continue
				}
				if err := c.prepareFile(i, c.preparedHashAlgorithm, &scratch); err != nil {
					_ = message.Send(c.connection(0), c.Key, message.Message{Type: message.TypeError, Message: "file preparation failed"})
					c.recordPreparationFailure(err)
					return
				}
				prepared, err := json.Marshal(filePrepared{
					Index:        i,
					Hash:         c.FilesToTransfer[i].Hash,
					IsCompressed: c.FilesToTransfer[i].IsCompressed,
				})
				if err != nil {
					c.recordPreparationFailure(err)
					return
				}
				if err = message.Send(c.connection(0), c.Key, message.Message{Type: message.TypeFilePrepared, Bytes: prepared}); err != nil {
					c.recordPreparationFailure(err)
					return
				}
			}
		}()
	})
}

func (c *Client) validateSourceUnchanged(index int) error {
	if index < 0 || index >= len(c.FilesToTransfer) || index >= len(c.sourceSnapshots) {
		return fmt.Errorf("invalid source index %d", index)
	}
	expected := c.sourceSnapshots[index]
	current, err := os.Lstat(sourceFilePath(c.FilesToTransfer[index]))
	if err != nil {
		return err
	}
	if expected == nil || !sourceInfoMatches(c.FilesToTransfer[index], expected, current) {
		return fmt.Errorf("source changed before transfer: %s", sourceFilePath(c.FilesToTransfer[index]))
	}
	return nil
}
