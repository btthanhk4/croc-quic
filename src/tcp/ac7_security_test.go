package tcp_test

// AC-7 security tests (spec §8, S-1, S-2, S-3, S-6): a wrong code writes no
// file byte; a relay whose certificate does not match the pin is refused; a
// ciphertext byte flipped by the relay makes the receiver fail; the relay
// never sees the plaintext, and the logs hold neither the code nor the key.
// The relay runs in this process; tcp.SetRelayTap (export_test.go) lets a
// test read or alter the bytes it forwards.

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/schollz/croc/v11/src/comm"
	"github.com/schollz/croc/v11/src/croc"
	log "github.com/schollz/croc/v11/src/logger"
	"github.com/schollz/croc/v11/src/quictransport"
	"github.com/schollz/croc/v11/src/tcp"
)

const ac7RelayPassword = "pass123"

// ac7Relay runs a relay configured like `croc relay` (src/cli/cli.go: banner
// "quic", fast admission of data streams, default limits) on a free UDP port
// of 127.0.0.1 until the test ends and returns its address.
func ac7Relay(t *testing.T, level string) string {
	t.Helper()
	return ac7RelayLike(t, level, false)
}

// ac7RelayLike is ac7Relay, or with old a relay that knows only the PAKE
// handshake (tcp.WithoutDirectAdmission).
func ac7RelayLike(t *testing.T, level string, old bool) string {
	t.Helper()
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	port := strconv.Itoa(conn.LocalAddr().(*net.UDPAddr).Port)
	_ = conn.Close()
	capabilities, err := tcp.NewRelayCapabilitySet(quictransport.MaxStreams)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		admission := tcp.WithBanner("quic")
		if old {
			admission = tcp.WithoutDirectAdmission(admission)
		}
		_ = tcp.RunWithOptionsAsync("127.0.0.1", port, ac7RelayPassword,
			admission, tcp.WithLogLevel(level), tcp.WithFastAdmission(capabilities), tcp.WithCtx(ctx))
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("relay did not stop")
		}
	})
	address := net.JoinHostPort("127.0.0.1", port)
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := tcp.MeasureServerLatency(address, 500*time.Millisecond); err == nil {
			return address
		}
		if time.Now().After(deadline) {
			t.Fatalf("relay %s did not become ready", address)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func ac7RandomBytes(t *testing.T, n int) []byte {
	t.Helper()
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return b
}

type ac7Result struct {
	recvDir          string
	sendErr, recvErr error
	sender, receiver *croc.Client
	elapsed          time.Duration
}

// ac7Transfer sends files (name → content) from a fresh directory to a fresh
// receive directory through relay. secrets gives the sender's and the
// receiver's code; tweak may change either side's options.
func ac7Transfer(t *testing.T, relay string, files map[string][]byte, sendSecret, recvSecret string,
	timeout time.Duration, tweak func(sender, receiver *croc.Options)) ac7Result {
	t.Helper()
	source := t.TempDir()
	var paths []string
	for name, content := range files {
		path := filepath.Join(source, name)
		if err := os.WriteFile(path, content, 0o600); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, path)
	}
	filesInfo, emptyFolders, totalFolders, err := croc.GetFilesInfo(paths, false, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	recvDir := t.TempDir()
	t.Chdir(recvDir)

	_, port, _ := net.SplitHostPort(relay)
	base := croc.Options{
		RelayAddress:     relay,
		RelayPassword:    ac7RelayPassword,
		NoPrompt:         true,
		DisableLocal:     true,
		DisableClipboard: true,
		Curve:            "p256",
		Overwrite:        true,
	}
	senderOpts, receiverOpts := base, base
	senderOpts.IsSender, senderOpts.SharedSecret = true, sendSecret
	senderOpts.Transport, senderOpts.RelayPorts = croc.TransportRelay, []string{port}
	receiverOpts.SharedSecret = recvSecret
	if tweak != nil {
		tweak(&senderOpts, &receiverOpts)
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	sender, err := croc.NewCtx(ctx, senderOpts)
	if err != nil {
		t.Fatal(err)
	}
	receiver, err := croc.NewCtx(ctx, receiverOpts)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	sendDone, recvDone := make(chan error, 1), make(chan error, 1)
	go func() { sendDone <- sender.Send(filesInfo, emptyFolders, totalFolders) }()
	go func() { recvDone <- receiver.Receive() }()
	res := ac7Result{recvDir: recvDir, sender: sender, receiver: receiver}
	res.sendErr, res.recvErr = <-sendDone, <-recvDone
	res.elapsed = time.Since(start)
	if ctx.Err() == context.DeadlineExceeded {
		t.Fatalf("transfer did not end within %s (send: %v, receive: %v)", timeout, res.sendErr, res.recvErr)
	}
	return res
}

// ac7Files lists every regular file under dir.
func ac7Files(t *testing.T, dir string) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// TestAC7WrongCodeWritesNoFileByte: the receiver's code shares the sender's
// room prefix ("k7q2") but not its PAKE passphrase, so both reach the same
// room and the PAKE fails. No file, not even an empty one, may be created.
func TestAC7WrongCodeWritesNoFileByte(t *testing.T) {
	relay := ac7Relay(t, "warn")
	files := map[string][]byte{"secret.bin": ac7RandomBytes(t, 256<<10)}
	res := ac7Transfer(t, relay, files, "k7q2-right-correct-horse", "k7q2-wrong-battery-staple", 30*time.Second, nil)
	if res.sendErr == nil || res.recvErr == nil {
		t.Fatalf("transfer with a wrong code did not fail on both sides: send %v, receive %v", res.sendErr, res.recvErr)
	}
	if written := ac7Files(t, res.recvDir); len(written) != 0 {
		t.Fatalf("a wrong code wrote %d file(s): %v", len(written), written)
	}
	// D7: the side that detects the mismatch closes with code 2
	// (authentication failed), and the relay forwards it to the other side.
	for side, err := range map[string]error{"sender": res.sendErr, "receiver": res.recvErr} {
		var closed *quictransport.ClosedError
		fromPeer := errors.As(err, &closed) && closed.HasCode && closed.Remote && closed.Code == quictransport.CodeAuthFailed
		if !fromPeer && !strings.Contains(err.Error(), "password mismatch") {
			t.Errorf("%s error = %v, want a password mismatch or the peer's code 2", side, err)
		}
	}
	t.Logf("failed after %s; send: %v; receive: %v", res.elapsed.Round(time.Millisecond), res.sendErr, res.recvErr)
}

// TestAC7RelayPinMismatchIsRejected: a relay whose certificate does not match
// --relay-cert-sha256 is refused during the QUIC handshake, before any croc
// message is sent, and nothing is written.
func TestAC7RelayPinMismatchIsRejected(t *testing.T) {
	relay := ac7Relay(t, "warn")
	wrong := sha256.Sum256([]byte("not the relay's certificate"))
	files := map[string][]byte{"secret.bin": ac7RandomBytes(t, 64<<10)}
	secret := fmt.Sprintf("p%03d-pin-mismatch-%d", time.Now().UnixNano()%1000, time.Now().UnixNano())
	res := ac7Transfer(t, relay, files, secret, secret, 30*time.Second, func(s, r *croc.Options) {
		s.RelayCertSHA256 = hex.EncodeToString(wrong[:])
		r.RelayCertSHA256 = hex.EncodeToString(wrong[:])
	})
	for side, err := range map[string]error{"sender": res.sendErr, "receiver": res.recvErr} {
		if err == nil || !strings.Contains(err.Error(), "does not match the configured --relay-cert-sha256") {
			t.Errorf("%s error = %v, want the pin mismatch", side, err)
		}
	}
	if written := ac7Files(t, res.recvDir); len(written) != 0 {
		t.Fatalf("a refused relay led to %d written file(s): %v", len(written), written)
	}
	if res.elapsed > 10*time.Second {
		t.Fatalf("pin mismatch took %s to report", res.elapsed)
	}
}

// frameFlipper flips one bit in the middle of the payload of the first comm
// frame (4-byte magic, 4-byte little-endian length, payload) whose payload is
// at least minPayload bytes, in whichever relayed direction carries it first.
// Only file chunks are that large, and a chunk's frame payload is
// nonce || ciphertext || tag, so the flipped byte is ciphertext.
type frameFlipper struct {
	minPayload int
	flipped    atomic.Bool
	frameLen   atomic.Int64
}

func (f *frameFlipper) wrap(dst io.Writer) io.Writer { return &flipWriter{dst: dst, f: f} }

type flipWriter struct {
	dst        io.Writer
	f          *frameFlipper
	header     [8]byte
	headerLen  int
	payloadLen int
	pos        int
	flipAt     int
	unframed   bool
}

func (w *flipWriter) Write(p []byte) (int, error) {
	out := p
	for i := 0; i < len(p) && !w.unframed; {
		if w.headerLen < 8 {
			n := copy(w.header[w.headerLen:], p[i:])
			w.headerLen += n
			i += n
			if w.headerLen < 8 {
				break
			}
			if !bytes.Equal(w.header[:4], comm.MAGIC_BYTES) {
				w.unframed = true
				break
			}
			w.payloadLen = int(binary.LittleEndian.Uint32(w.header[4:]))
			w.pos, w.flipAt = 0, -1
			if w.payloadLen >= w.f.minPayload && w.f.flipped.CompareAndSwap(false, true) {
				w.flipAt = w.payloadLen / 2
				w.f.frameLen.Store(int64(w.payloadLen))
			}
			if w.payloadLen == 0 {
				w.headerLen = 0
			}
			continue
		}
		n := min(w.payloadLen-w.pos, len(p)-i)
		if w.flipAt >= w.pos && w.flipAt < w.pos+n {
			if &out[0] == &p[0] {
				out = bytes.Clone(p) // io.Writer must not modify p
			}
			out[i+w.flipAt-w.pos] ^= 0x01
		}
		w.pos += n
		i += n
		if w.pos == w.payloadLen {
			w.headerLen = 0
		}
	}
	n, err := w.dst.Write(out)
	return n, err
}

// TestAC7TamperedCiphertextFailsTheTransfer: the relay flips one ciphertext
// byte of a file chunk. The receiver's AEAD must reject the chunk, Receive
// must return an error, and the received file must not equal the source.
func TestAC7TamperedCiphertextFailsTheTransfer(t *testing.T) {
	flipper := &frameFlipper{minPayload: 16 << 10}
	tcp.SetRelayTap(t, flipper.wrap)
	relay := ac7Relay(t, "warn")
	content := ac7RandomBytes(t, 4<<20)
	secret := fmt.Sprintf("f%03d-tamper-%d", time.Now().UnixNano()%1000, time.Now().UnixNano())
	res := ac7Transfer(t, relay, map[string][]byte{"chunks.bin": content}, secret, secret, 60*time.Second,
		func(s, r *croc.Options) { s.NoCompress, r.NoCompress = true, true })
	if !flipper.flipped.Load() {
		t.Fatal("the relay tap never saw a file chunk frame to flip")
	}
	t.Logf("flipped the middle byte of a %d-byte frame payload; send: %v; receive: %v",
		flipper.frameLen.Load(), res.sendErr, res.recvErr)
	if res.recvErr == nil {
		t.Fatal("receiver reported success although the relay altered a ciphertext byte")
	}
	if !strings.Contains(res.recvErr.Error(), "message authentication failed") {
		t.Fatalf("receiver error = %v, want the AEAD authentication failure", res.recvErr)
	}
	got, err := os.ReadFile(filepath.Join(res.recvDir, "chunks.bin"))
	if err == nil && bytes.Equal(got, content) {
		t.Fatal("the received file equals the source although the transfer failed")
	}
}

// markerScanner records whether any relayed direction carried one of the
// patterns, across write boundaries, and counts the relayed bytes.
type markerScanner struct {
	patterns [][]byte
	mu       sync.Mutex
	seen     map[string]bool
	bytes    atomic.Int64
}

func (m *markerScanner) wrap(dst io.Writer) io.Writer { return &scanWriter{dst: dst, m: m} }

type scanWriter struct {
	dst  io.Writer
	m    *markerScanner
	tail []byte
}

func (w *scanWriter) Write(p []byte) (int, error) {
	window := append(bytes.Clone(w.tail), p...)
	longest := 0
	for _, pattern := range w.m.patterns {
		if bytes.Contains(window, pattern) {
			w.m.mu.Lock()
			w.m.seen[string(pattern)] = true
			w.m.mu.Unlock()
		}
		longest = max(longest, len(pattern))
	}
	keep := min(len(window), longest-1)
	w.tail = append(w.tail[:0], window[len(window)-keep:]...)
	w.m.bytes.Add(int64(len(p)))
	return w.dst.Write(p)
}

// lockedBuffer collects log output written from many goroutines.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// TestAC7RelaySeesNoPlaintextAndLogsHoldNoSecrets transfers an uncompressed
// file whose content repeats a marker string and whose name holds a second
// marker. The relay must forward neither marker; the debug logs of the relay
// and both clients must hold no marker, no code, no PAKE passphrase, no relay
// password and no session key.
func TestAC7RelaySeesNoPlaintextAndLogsHoldNoSecrets(t *testing.T) {
	contentMarker := []byte("AC7-CONTENT-MARKER-" + hex.EncodeToString(ac7RandomBytes(t, 8)))
	nameMarker := "ac7-name-marker-" + hex.EncodeToString(ac7RandomBytes(t, 8))
	scanner := &markerScanner{patterns: [][]byte{contentMarker, []byte(nameMarker)}, seen: map[string]bool{}}
	tcp.SetRelayTap(t, scanner.wrap)

	logs := &lockedBuffer{}
	level := log.GetLevel()
	log.SetOutput(logs)
	t.Cleanup(func() {
		log.SetOutput(os.Stdout) // the logger's default output
		log.SetLevel(level)
	})
	relay := ac7Relay(t, "debug")

	var content bytes.Buffer
	for content.Len() < 2<<20 {
		content.Write(contentMarker)
		content.Write(ac7RandomBytes(t, 61))
	}
	secret := fmt.Sprintf("m%03d-marker-code-%d", time.Now().UnixNano()%1000, time.Now().UnixNano())
	res := ac7Transfer(t, relay, map[string][]byte{nameMarker + ".txt": content.Bytes()}, secret, secret, 60*time.Second,
		func(s, r *croc.Options) {
			s.NoCompress, r.NoCompress = true, true
			s.Debug, r.Debug = true, true
		})
	if res.sendErr != nil || res.recvErr != nil {
		t.Fatalf("transfer failed: send %v, receive %v", res.sendErr, res.recvErr)
	}
	got, err := os.ReadFile(filepath.Join(res.recvDir, nameMarker+".txt"))
	if err != nil || !bytes.Equal(got, content.Bytes()) {
		t.Fatalf("received file differs from the source (%v)", err)
	}
	if relayed := scanner.bytes.Load(); relayed < int64(content.Len()) {
		t.Fatalf("the relay tap saw %d bytes, fewer than the %d-byte file", relayed, content.Len())
	}
	for _, pattern := range scanner.patterns {
		if scanner.seen[string(pattern)] {
			t.Errorf("the relay forwarded the plaintext marker %q", pattern)
		}
	}

	text := logs.String()
	if !strings.Contains(text, "[debug]") {
		t.Fatalf("no debug log was captured (%d bytes)", len(text))
	}
	key := res.sender.Key
	if len(key) == 0 {
		t.Fatal("the sender has no session key after the transfer")
	}
	forbidden := map[string]string{
		"code":                 secret,
		"PAKE passphrase":      secret[5:],
		"relay password":       ac7RelayPassword,
		"content marker":       string(contentMarker),
		"session key (hex)":    hex.EncodeToString(key),
		"session key (base64)": base64.StdEncoding.EncodeToString(key),
		"session key (raw)":    string(key),
	}
	for what, value := range forbidden {
		if strings.Contains(text, value) {
			t.Errorf("the debug log contains the %s", what)
		}
	}
	t.Logf("relay forwarded %d bytes; %d bytes of debug log checked", scanner.bytes.Load(), len(text))
}
