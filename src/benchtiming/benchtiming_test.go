package benchtiming

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// The package reads CROC_BENCH_TIMING once per process, so one test covers
// marks, series and Flush in order.
func TestMarksAndSeriesReachTheFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "timing.jsonl")
	t.Setenv(envVar, path)
	if !Enabled() {
		t.Fatal("not enabled with the variable set")
	}
	Mark("first")
	Mark("first") // only the first occurrence counts
	MarkEach("each")
	MarkEach("each")
	for i := 0; i < 3; i++ {
		Record("chunk")
	}
	Flush()
	Flush() // nothing left to write

	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	marks := map[string]int{}
	var chunk []int64
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 1<<16), 1<<20)
	for scanner.Scan() {
		var line struct {
			Mark   string `json:"mark"`
			Series string `json:"series"`
			TNs    any    `json:"t_ns"`
			Clock  string `json:"clock"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &line); err != nil {
			t.Fatalf("bad line %q: %v", scanner.Text(), err)
		}
		if line.Clock != clockName() {
			t.Fatalf("line %q names clock %q, want %q", scanner.Text(), line.Clock, clockName())
		}
		if line.Mark != "" {
			marks[line.Mark]++
		}
		if line.Series == "chunk" {
			var rec seriesRecord
			if err := json.Unmarshal(scanner.Bytes(), &rec); err != nil {
				t.Fatal(err)
			}
			chunk = append(chunk, rec.TNs...)
		}
	}
	if marks["first"] != 1 || marks["each"] != 2 {
		t.Fatalf("marks = %v, want first once and each twice", marks)
	}
	if len(chunk) != 3 {
		t.Fatalf("series has %d entries, want 3", len(chunk))
	}
	for i := 1; i < len(chunk); i++ {
		if chunk[i] < chunk[i-1] {
			t.Fatalf("series not in time order: %v", chunk)
		}
	}
}
