package compress

import (
	"bytes"
	"compress/flate"
	"errors"
	"fmt"
	"io"
	"sync"

	log "github.com/schollz/croc/v11/src/logger"
)

// ErrDecompressedSizeExceeded indicates that decompressed data exceeded the
// caller-provided output limit.
var ErrDecompressedSizeExceeded = errors.New("decompressed data exceeds maximum size")

type resettableReadCloser interface {
	io.ReadCloser
	flate.Resetter
}

// croc compresses with Huffman coding alone, which leaves 62-72 % of program
// text, JSON or executables. Level 1 also removes repetitions and leaves
// 20-51 %, at two to three times the sender's work and half of the receiver's.
// Every DEFLATE reader reads both, so nothing changes for older peers.
var (
	fastWriterPool    = writerPool(flate.BestSpeed)
	huffmanWriterPool = writerPool(flate.HuffmanOnly)
)

func writerPool(level int) *sync.Pool {
	return &sync.Pool{
		New: func() any {
			writer, err := flate.NewWriter(io.Discard, level)
			if err != nil {
				panic(err)
			}
			return writer
		},
	}
}

var readerPool = sync.Pool{
	New: func() any {
		return flate.NewReader(bytes.NewReader(nil)).(resettableReadCloser)
	},
}

// CompressWithOption returns compressed data using the specified level
func CompressWithOption(src []byte, level int) []byte {
	compressedData := new(bytes.Buffer)
	compress(src, compressedData, level)
	return compressedData.Bytes()
}

// Compress returns a compressed byte slice.
func Compress(src []byte) []byte {
	return CompressTo(nil, src)
}

// CompressTo compresses src while reusing dst's backing array when possible.
func CompressTo(dst, src []byte) []byte {
	compressed := compressWith(fastWriterPool, dst, src)
	if len(compressed)*10 < len(src)*9 {
		return compressed
	}
	// Level 1 stores blocks without repetitions as they are, but coding alone
	// still saves a quarter of base64 and half of hexadecimal text.
	if coded := compressWith(huffmanWriterPool, nil, src); len(coded) < len(compressed) {
		return append(compressed[:0], coded...)
	}
	return compressed
}

func compressWith(pool *sync.Pool, dst, src []byte) []byte {
	compressedData := bytes.NewBuffer(dst[:0])
	if cap(dst) < len(src) {
		compressedData.Grow(len(src) - cap(dst))
	}
	compressor := pool.Get().(*flate.Writer)
	compressor.Reset(compressedData)
	if _, err := compressor.Write(src); err != nil {
		log.Debugf("error writing data: %v", err)
	}
	if err := compressor.Close(); err != nil {
		log.Debugf("error closing compressor: %v", err)
	}
	compressor.Reset(io.Discard)
	pool.Put(compressor)
	return compressedData.Bytes()
}

// Decompress returns a decompressed byte slice no larger than maxOutputSize.
func Decompress(src []byte, maxOutputSize int64) ([]byte, error) {
	return DecompressTo(nil, src, maxOutputSize)
}

// DecompressTo decompresses src while reusing dst's backing array when
// possible. The returned data is always bounded by maxOutputSize.
func DecompressTo(dst, src []byte, maxOutputSize int64) ([]byte, error) {
	if maxOutputSize < 0 {
		return nil, fmt.Errorf("maximum decompressed size must be non-negative: %d", maxOutputSize)
	}

	decompressedData := bytes.NewBuffer(dst[:0])
	if err := decompress(bytes.NewReader(src), decompressedData, maxOutputSize); err != nil {
		return nil, err
	}
	return decompressedData.Bytes(), nil
}

// compress uses flate to compress a byte slice to a corresponding level
func compress(src []byte, dest io.Writer, level int) {
	compressor, err := flate.NewWriter(dest, level)
	if err != nil {
		log.Debugf("error level data: %v", err)
		return
	}
	if _, err := compressor.Write(src); err != nil {
		log.Debugf("error writing data: %v", err)
	}
	compressor.Close()
}

// decompress uses flate to decompress an io.Reader while bounding the number
// of bytes written to dest.
func decompress(src io.Reader, dest io.Writer, maxOutputSize int64) (err error) {
	decompressor := readerPool.Get().(resettableReadCloser)
	if err := decompressor.Reset(src, nil); err != nil {
		readerPool.Put(decompressor)
		return fmt.Errorf("reset decompressor: %w", err)
	}
	defer func() {
		if closeErr := decompressor.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("close decompressor: %w", closeErr))
		}
		// Avoid retaining the caller's compressed byte slice while pooled.
		if resetErr := decompressor.Reset(bytes.NewReader(nil), nil); resetErr == nil {
			readerPool.Put(decompressor)
		}
	}()

	limited := &io.LimitedReader{R: decompressor, N: maxOutputSize}
	if _, err := io.Copy(dest, limited); err != nil {
		return fmt.Errorf("decompress data: %w", err)
	}

	// Probe the decompressor without writing another byte to distinguish output
	// that exactly matched the limit from output that would exceed it.
	var probe [1]byte
	n, readErr := io.ReadFull(decompressor, probe[:])
	if n > 0 {
		return ErrDecompressedSizeExceeded
	}
	if readErr != nil && !errors.Is(readErr, io.EOF) {
		return fmt.Errorf("decompress data: %w", readErr)
	}
	return nil
}
