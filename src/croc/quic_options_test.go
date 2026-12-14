package croc

import (
	"bytes"
	"crypto/rand"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestParseChunkSizeFeature(t *testing.T) {
	for features, want := range map[string]int{
		"":                         0,
		"croc-quic-chunk=1048576":  1 << 20,
		"croc-quic-chunk=4096":     MinChunkSize,
		"croc-quic-chunk=16777216": MaxChunkSize,
		"croc-quic-chunk=4095":     0, // below the minimum
		"croc-quic-chunk=16777217": 0, // above the maximum
		"croc-quic-chunk=abc":      0,
		"croc-quic-chunk=-1":       0,
	} {
		list := []string{"other-feature"}
		if features != "" {
			list = append(list, features)
		}
		if got := parseChunkSizeFeature(list); got != want {
			t.Errorf("parseChunkSizeFeature(%q) = %d, want %d", features, got, want)
		}
	}
	if DefaultChunkSize != 32<<10 {
		t.Fatalf("DefaultChunkSize = %d, want croc v11's 32 KiB", DefaultChunkSize)
	}
}

func TestChunkSizeOptionIsValidated(t *testing.T) {
	for size, valid := range map[int]bool{
		0:                true, // croc v11's default
		MinChunkSize:     true,
		1 << 20:          true,
		MaxChunkSize:     true,
		1:                false,
		MinChunkSize - 1: false,
		MaxChunkSize + 1: false,
	} {
		c := &Client{Options: Options{ChunkSize: size}}
		err := c.configureQUIC()
		if valid && err != nil {
			t.Errorf("ChunkSize %d rejected: %v", size, err)
		}
		if !valid && err == nil {
			t.Errorf("ChunkSize %d was accepted", size)
		}
	}
}

// TestReceiverFollowsSenderChunkSizeAndStreams sends a file whose size is
// not a multiple of the chunk size with a non-default chunk size, three
// streams and one QUIC connection per stream (the E5 and E6 settings). The
// receiver runs with defaults and must adopt the sender's values.
func TestReceiverFollowsSenderChunkSizeAndStreams(t *testing.T) {
	relay := startTestRelay(t, 1)
	content := make([]byte, 3<<20+123)
	if _, err := rand.Read(content); err != nil {
		t.Fatal(err)
	}
	testDir := t.TempDir()
	sourceDir := filepath.Join(testDir, "source")
	receiveDir := filepath.Join(testDir, "receive")
	for _, dir := range []string{sourceDir, receiveDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	sourcePath := filepath.Join(sourceDir, "chunks.bin")
	if err := os.WriteFile(sourcePath, content, 0o600); err != nil {
		t.Fatal(err)
	}
	filesInfo, emptyFolders, totalNumberFolders, err := GetFilesInfo([]string{sourcePath}, false, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(receiveDir)

	secret := "chunks-" + strconv.FormatInt(time.Now().UnixNano(), 36) + "-check"
	options := Options{
		SharedSecret:  secret,
		RelayAddress:  relay.address,
		RelayPassword: "pass123",
		NoPrompt:      true,
		DisableLocal:  true,
		NoCompress:    true,
		Curve:         "siec",
		Overwrite:     true,
	}
	senderOptions := options
	senderOptions.IsSender = true
	senderOptions.ChunkSize = 1 << 20
	senderOptions.Streams = 3
	senderOptions.ConnPerStream = true
	sender, err := newTestClient(senderOptions)
	if err != nil {
		t.Fatal(err)
	}
	receiver, err := newTestClient(options)
	if err != nil {
		t.Fatal(err)
	}
	errCh := make(chan error, 2)
	go func() { errCh <- sender.Send(filesInfo, emptyFolders, totalNumberFolders) }()
	time.Sleep(100 * time.Millisecond)
	go func() { errCh <- receiver.Receive() }()
	for range 2 {
		select {
		case err := <-errCh:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(60 * time.Second):
			t.Fatal("transfer did not finish")
		}
	}
	got, err := os.ReadFile(filepath.Join(receiveDir, "chunks.bin"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, content) {
		t.Fatalf("received %d bytes that differ from the %d sent", len(got), len(content))
	}
	if size := receiver.chunkSize(); size != 1<<20 {
		t.Fatalf("receiver chunk size = %d, want the sender's %d", size, 1<<20)
	}
	if streams := receiver.dataStreamCount(); streams != 3 {
		t.Fatalf("receiver data streams = %d, want the sender's 3", streams)
	}
}
