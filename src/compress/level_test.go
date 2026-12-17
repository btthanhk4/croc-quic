package compress

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"math/rand/v2"
	"testing"
)

// TestCompressToRatio: text with repetitions shrinks much more than by Huffman
// coding alone, and data without any never ends up larger than coding makes it.
func TestCompressToRatio(t *testing.T) {
	const size = 32 << 10
	random := make([]byte, size)
	for i := range random {
		random[i] = byte(rand.Uint32())
	}
	var lines bytes.Buffer
	for i := 0; lines.Len() < size; i++ {
		fmt.Fprintf(&lines, `{"time":"2026-12-17T%02d:%02d:%02dZ","level":"info","user":%d,"path":"/api/items/%d"}`+"\n", i/3600%24, i/60%60, i%60, rand.IntN(1e6), rand.IntN(1e4))
	}
	for _, tc := range []struct {
		name string
		data []byte
		most int // percent of the input
	}{
		{"json lines", lines.Bytes()[:size], 35},
		{"base64", []byte(base64.StdEncoding.EncodeToString(random))[:size], 78},
		{"hex", []byte(hex.EncodeToString(random))[:size], 55},
		{"random", random, 101},
		{"empty", nil, 0},
	} {
		compressed := CompressTo(make([]byte, 0, 100), tc.data)
		coded := compressWith(huffmanWriterPool, nil, tc.data)
		if len(compressed) > len(coded) {
			t.Errorf("%s: %d bytes, Huffman coding alone gives %d", tc.name, len(compressed), len(coded))
		}
		if len(tc.data) > 0 && len(compressed)*100 > len(tc.data)*tc.most {
			t.Errorf("%s: %d bytes of %d, want at most %d %%", tc.name, len(compressed), len(tc.data), tc.most)
		}
		back, err := Decompress(compressed, int64(len(tc.data)))
		if err != nil || !bytes.Equal(back, tc.data) {
			t.Errorf("%s: does not come back: %v", tc.name, err)
		}
		t.Logf("%-10s %5.1f %% (coding alone %5.1f %%)", tc.name, float64(len(compressed))/size*100, float64(len(coded))/size*100)
	}
}
