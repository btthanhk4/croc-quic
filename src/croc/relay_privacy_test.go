package croc

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/schollz/croc/v11/src/quictransport"
	"github.com/schollz/croc/v11/src/tcp"
)

// relayRecorder keeps, per relay stream, every byte the relay read after
// QUIC decryption: exactly what a curious relay operator could see.
type relayRecorder struct {
	mu      sync.Mutex
	streams []*bytes.Buffer
}

func (r *relayRecorder) newStream() *bytes.Buffer {
	r.mu.Lock()
	defer r.mu.Unlock()
	b := new(bytes.Buffer)
	r.streams = append(r.streams, b)
	return b
}

// find reports whether needle occurs in any stream and how many bytes the
// relay read in total.
func (r *relayRecorder) find(needle []byte) (found bool, total int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, b := range r.streams {
		total += b.Len()
		if bytes.Contains(b.Bytes(), needle) {
			found = true
		}
	}
	return found, total
}

type recordingListener struct {
	net.Listener
	recorder *relayRecorder
}

func (l *recordingListener) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return &recordingConn{Conn: conn, buf: l.recorder.newStream(), mu: &l.recorder.mu}, nil
}

type recordingConn struct {
	net.Conn
	mu  *sync.Mutex
	buf *bytes.Buffer
}

func (c *recordingConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	if n > 0 {
		c.mu.Lock()
		c.buf.Write(p[:n])
		c.mu.Unlock()
	}
	return n, err
}

// The relay closes streams with QUIC codes; keep that behavior.
func (c *recordingConn) CloseWithError(code quictransport.Code) {
	if closer, ok := c.Conn.(interface{ CloseWithError(quictransport.Code) }); ok {
		closer.CloseWithError(code)
		return
	}
	_ = c.Conn.Close()
}

func (c *recordingConn) CloseGracefully(code quictransport.Code) {
	if closer, ok := c.Conn.(interface{ CloseGracefully(quictransport.Code) }); ok {
		closer.CloseGracefully(code)
		return
	}
	_ = c.Conn.Close()
}

func startRecordingRelay(t *testing.T) (string, *relayRecorder) {
	t.Helper()
	cert, _, err := quictransport.DefaultServerCertificate()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := quictransport.Listen("udp", "127.0.0.1:0", cert, quictransport.ListenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	recorder := &relayRecorder{}
	address := raw.Addr().String()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		done <- tcp.RunWithListener(&recordingListener{Listener: raw, recorder: recorder}, "pass123",
			tcp.WithCtx(ctx), tcp.WithLogLevel("warn"), tcp.WithBanner("quic"))
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("recording relay did not stop")
		}
	})
	_, port, err := net.SplitHostPort(address)
	if err != nil {
		t.Fatal(err)
	}
	waitForRelayPorts(t, []string{port})
	return address, recorder
}

func randomHex(t *testing.T, n int) string {
	t.Helper()
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(b)
}

// TestRelaySeesOnlyCiphertext checks requirement S-2. The relay terminates
// QUIC, so it reads every byte the peers put on their streams in the clear
// as far as QUIC is concerned; croc's end-to-end encryption must keep the file
// contents, the file name and the code phrase out of what it reads.
func TestRelaySeesOnlyCiphertext(t *testing.T) {
	address, recorder := startRecordingRelay(t)

	// Control: plaintext sent between two raw relay clients is caught, so a
	// miss below means encryption hid the marker, not a blind recorder.
	controlMarker := []byte("plaintext-control-" + randomHex(t, 8))
	room := "privacy-control-" + randomHex(t, 4)
	first, _, _, err := tcp.ConnectToTCPServer(address, "pass123", room, 5*time.Second)
	if err != nil {
		t.Fatalf("connect first control client: %v", err)
	}
	second, _, _, err := tcp.ConnectToTCPServer(address, "pass123", room, 5*time.Second)
	if err != nil {
		t.Fatalf("connect second control client: %v", err)
	}
	if err := first.Send(controlMarker); err != nil {
		t.Fatal(err)
	}
	for {
		got, err := second.Receive()
		if err != nil {
			t.Fatalf("receive control marker: %v", err)
		}
		if bytes.Equal(got, []byte{1}) { // relay keep-alive
			continue
		}
		break
	}
	first.Close()
	second.Close()
	if found, _ := recorder.find(controlMarker); !found {
		t.Fatal("the recorder did not see plaintext relayed between raw clients")
	}

	// The transfer: incompressible data with a marker repeated through it,
	// compression off, so that only encryption can hide the marker.
	contentMarker := []byte("croc-quic-content-marker-" + randomHex(t, 8))
	nameMarker := "secret-name-" + randomHex(t, 6)
	var content []byte
	for len(content) < 4<<20 {
		content = append(content, []byte(randomHex(t, 2048))...)
		content = append(content, contentMarker...)
	}
	testDir := t.TempDir()
	sourceDir := filepath.Join(testDir, "source")
	receiveDir := filepath.Join(testDir, "receive")
	for _, dir := range []string{sourceDir, receiveDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	sourcePath := filepath.Join(sourceDir, nameMarker+".bin")
	if err := os.WriteFile(sourcePath, content, 0o600); err != nil {
		t.Fatal(err)
	}
	filesInfo, emptyFolders, totalNumberFolders, err := GetFilesInfo([]string{sourcePath}, false, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(receiveDir)

	secret := "privacy-" + randomHex(t, 6) + "-check"
	options := Options{
		SharedSecret:  secret,
		RelayAddress:  address,
		RelayPassword: "pass123",
		NoPrompt:      true,
		DisableLocal:  true,
		NoCompress:    true,
		Curve:         "siec",
		Overwrite:     true,
	}
	senderOptions := options
	senderOptions.IsSender = true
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
				t.Fatalf("transfer failed: %v", err)
			}
		case <-time.After(60 * time.Second):
			cancelClients(sender, receiver)
			t.Fatal("transfer did not finish")
		}
	}
	got, err := os.ReadFile(filepath.Join(receiveDir, nameMarker+".bin"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, content) {
		t.Fatal("received file differs from the source")
	}

	_, total := recorder.find(nil)
	if total < len(content) {
		t.Fatalf("the relay read %d bytes, less than the %d-byte file: the transfer bypassed it", total, len(content))
	}
	for what, needle := range map[string][]byte{
		"file contents": contentMarker,
		"file name":     []byte(nameMarker),
		"code phrase":   []byte(secret),
	} {
		if found, _ := recorder.find(needle); found {
			t.Errorf("the relay read the %s in plaintext", what)
		}
	}
	t.Logf("relay read %d bytes for a %d-byte file and never saw the markers", total, len(content))
}
