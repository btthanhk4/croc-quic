package croc

// Acceptance tests of the spec's §8 that run in one process:
//
//   - AC-6 (F-1, F-6, F-7, F-8, S-8): content survives every shape of
//     transfer; an interrupted transfer resumes; Ctrl-C, a leaving receiver
//     and a stopping relay end both sides; 10 concurrent sessions succeed; a
//     join over the relay's limit is refused.
//   - AC-8 (F-5): a session leaves no goroutine and no file descriptor.
//   - RFC 9000 §8.1.2: a relay started with --retry completes transfers.
//
// The 5 GiB transfer, the RAM ratio of AC-8 and the kill -9 variants of
// AC-6 need real processes; they run in the lab
// (benchmark/acceptance/acceptance.py).

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"go.uber.org/goleak"

	"github.com/schollz/croc/v11/src/quictransport"
	"github.com/schollz/croc/v11/src/tcp"
)

// ac6Secret returns a code whose legacy room selector (its first four
// characters) is unique to tag, so concurrent sessions never share a room.
func ac6Secret(tag int, name string) string {
	return fmt.Sprintf("r%03d-%s-%d", tag%1000, name, time.Now().UnixNano())
}

func ac6Random(t *testing.T, n int) []byte {
	t.Helper()
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return b
}

func ac6Write(t *testing.T, path string, content []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}
}

// ac6Relay runs a relay on 127.0.0.1:port until ctx ends. run must block
// until the relay stops. ac6Relay returns once the relay answers a ping; the
// returned channel is closed when run has returned.
func ac6Relay(t *testing.T, port string, run func() error) <-chan struct{} {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = run()
	}()
	waitForRelayPorts(t, []string{port})
	return done
}

// ac6RelayHandle is a running relay configured like `croc relay`.
type ac6RelayHandle struct {
	address string
	stop    context.CancelFunc
	stopped <-chan struct{}
}

// ac6StartRelay runs a relay with the options `croc relay` uses
// (src/cli/cli.go: banner "quic", fast admission of data streams with a
// relay capability, the default limits) on 127.0.0.1:port, or on a free
// port if port is "", until the test ends. sourceJoinLimit > 0 replaces the
// per-source join limit; retry requires address validation with Retry.
// tcp.RunCtx, which the older tests use, has no fast admission: each data
// stream would then count against the per-source limit of 30 joins a minute.
func ac6StartRelay(t *testing.T, port string, sourceJoinLimit int, retry bool) *ac6RelayHandle {
	t.Helper()
	if port == "" {
		port = freeUDPTestPort(t)
	}
	limit := tcp.DEFAULT_SOURCE_JOIN_LIMIT
	if sourceJoinLimit > 0 {
		limit = sourceJoinLimit
	}
	capabilities, err := tcp.NewRelayCapabilitySet(quictransport.MaxStreams)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	stopped := ac6Relay(t, port, func() error {
		return tcp.RunWithOptionsAsync("127.0.0.1", port, "pass123",
			tcp.WithBanner("quic"),
			tcp.WithLogLevel("warn"),
			tcp.WithRequireRetry(retry),
			tcp.WithAdmissionLimits(limit, tcp.DEFAULT_ROOM_JOIN_LIMIT, tcp.DEFAULT_JOIN_LIMIT_WINDOW),
			tcp.WithFastAdmission(capabilities),
			tcp.WithCtx(ctx))
	})
	t.Cleanup(func() { cancel(); <-stopped })
	return &ac6RelayHandle{address: net.JoinHostPort("127.0.0.1", port), stop: cancel, stopped: stopped}
}

func ac6WaitStopped(t *testing.T, stopped <-chan struct{}) {
	t.Helper()
	select {
	case <-stopped:
	case <-time.After(10 * time.Second):
		t.Fatal("relay did not stop within 10 s")
	}
}

func ac6Options(relayAddress, secret string, sender bool) Options {
	o := Options{
		SharedSecret:     secret,
		RelayAddress:     relayAddress,
		RelayPassword:    "pass123",
		NoPrompt:         true,
		DisableLocal:     true,
		DisableClipboard: true,
		Curve:            "p256",
		Overwrite:        true,
	}
	if sender {
		_, port, _ := net.SplitHostPort(relayAddress)
		o.IsSender, o.Transport, o.RelayPorts = true, TransportRelay, []string{port}
	}
	return o
}

// ac6Session is one sender and one receiver, each with its own context so
// that a test can cancel one side as Ctrl-C would.
type ac6Session struct {
	sender, receiver             *Client
	cancelSender, cancelReceiver context.CancelFunc
	sendDone, recvDone           chan error
}

func ac6Start(t *testing.T, relayAddress, secret string, sources []string, tweak func(s, r *Options)) *ac6Session {
	t.Helper()
	filesInfo, emptyFolders, totalFolders, err := GetFilesInfo(sources, false, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	so, ro := ac6Options(relayAddress, secret, true), ac6Options(relayAddress, secret, false)
	if tweak != nil {
		tweak(&so, &ro)
	}
	sctx, scancel := context.WithCancel(context.Background())
	rctx, rcancel := context.WithCancel(context.Background())
	s := &ac6Session{cancelSender: scancel, cancelReceiver: rcancel, sendDone: make(chan error, 1), recvDone: make(chan error, 1)}
	t.Cleanup(func() { scancel(); rcancel() })
	if s.sender, err = NewCtx(sctx, so); err != nil {
		t.Fatal(err)
	}
	if s.receiver, err = NewCtx(rctx, ro); err != nil {
		t.Fatal(err)
	}
	go func() { s.sendDone <- s.sender.Send(filesInfo, emptyFolders, totalFolders) }()
	go func() { s.recvDone <- s.receiver.Receive() }()
	return s
}

// ac6Wait returns the result of done, or fails the test after timeout.
func ac6Wait(t *testing.T, what string, done <-chan error, timeout time.Duration) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(timeout):
		t.Fatalf("%s did not end within %s", what, timeout)
		return nil
	}
}

// ac6Tree maps every file and directory under root, by slash-separated
// relative path, to the SHA-256 of its content ("dir" for a directory).
func ac6Tree(t *testing.T, root string) map[string]string {
	t.Helper()
	tree := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || path == root {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if d.IsDir() {
			tree[filepath.ToSlash(rel)] = "dir"
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(content)
		tree[filepath.ToSlash(rel)] = hex.EncodeToString(sum[:])
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return tree
}

func ac6SameTree(t *testing.T, want, got map[string]string) {
	t.Helper()
	var problems []string
	for path, sum := range want {
		if got[path] != sum {
			problems = append(problems, fmt.Sprintf("%s: want %.12s, got %.12s", path, sum, got[path]))
		}
	}
	for path := range got {
		if _, ok := want[path]; !ok {
			problems = append(problems, path+": not sent")
		}
	}
	sort.Strings(problems)
	if len(problems) > 0 {
		t.Fatalf("%d of %d entries differ, first: %s", len(problems), len(want), strings.Join(problems[:min(5, len(problems))], "; "))
	}
}

// TestAC6EveryShapeArrivesIntact: an empty file, a 1-byte file, a folder
// tree with an empty folder, Unicode names and 1,000 files arrive with the
// same SHA-256 and the same tree. (5 GiB: lab, acceptance.py.)
func TestAC6EveryShapeArrivesIntact(t *testing.T) {
	relay := ac6StartRelay(t, "", 0, false)
	shapes := []struct {
		name  string
		build func(t *testing.T, dir string) []string
	}{
		{"empty file", func(t *testing.T, dir string) []string {
			ac6Write(t, filepath.Join(dir, "empty.bin"), nil)
			return []string{filepath.Join(dir, "empty.bin")}
		}},
		{"one byte", func(t *testing.T, dir string) []string {
			ac6Write(t, filepath.Join(dir, "one.bin"), ac6Random(t, 1))
			return []string{filepath.Join(dir, "one.bin")}
		}},
		{"folder", func(t *testing.T, dir string) []string {
			root := filepath.Join(dir, "folder")
			ac6Write(t, filepath.Join(root, "a.txt"), []byte("plain text\n"))
			ac6Write(t, filepath.Join(root, "sub", "b.bin"), ac6Random(t, 300<<10))
			ac6Write(t, filepath.Join(root, "sub", "deeper", "c.bin"), ac6Random(t, 70<<10+3))
			if err := os.MkdirAll(filepath.Join(root, "empty-folder"), 0o755); err != nil {
				t.Fatal(err)
			}
			return []string{root}
		}},
		{"unicode names", func(t *testing.T, dir string) []string {
			names := []string{"Tiếng Việt — tệp.txt", "日本語のファイル.bin", "emoji 🚀.dat"}
			var paths []string
			for i, name := range names {
				ac6Write(t, filepath.Join(dir, name), ac6Random(t, 1000*(i+1)))
				paths = append(paths, filepath.Join(dir, name))
			}
			ac6Write(t, filepath.Join(dir, "Ελληνικά", "κείμενο.txt"), []byte("γεια σου\n"))
			return append(paths, filepath.Join(dir, "Ελληνικά"))
		}},
		{"1000 files", func(t *testing.T, dir string) []string {
			root := filepath.Join(dir, "many")
			for i := range 1000 {
				ac6Write(t, filepath.Join(root, fmt.Sprintf("f%04d.bin", i)), ac6Random(t, 1+(i*37)%4096))
			}
			return []string{root}
		}},
	}
	for i, shape := range shapes {
		t.Run(shape.name, func(t *testing.T) {
			source, recvDir := t.TempDir(), t.TempDir()
			sources := shape.build(t, source)
			t.Chdir(recvDir)
			s := ac6Start(t, relay.address, ac6Secret(i, "shape"), sources, nil)
			if err := ac6Wait(t, "receiver", s.recvDone, 120*time.Second); err != nil {
				t.Fatalf("receive: %v", err)
			}
			if err := ac6Wait(t, "sender", s.sendDone, 30*time.Second); err != nil {
				t.Fatalf("send: %v", err)
			}
			ac6SameTree(t, ac6Tree(t, source), ac6Tree(t, recvDir))
		})
	}
}

// ac6Received is the number of file bytes the receiver has written in this
// session.
func ac6Received(c *Client) int64 {
	c.receiveMutex.Lock()
	defer c.receiveMutex.Unlock()
	return c.TotalSent
}

// TestAC6InterruptedTransferResumes interrupts a transfer once the receiver
// holds half of the file, in three ways, then runs croc again with the same
// receive folder:
//
//   - "Ctrl-C on both sides": both contexts are cancelled;
//   - "receiver leaves": only the receiver's context is cancelled (Ctrl-C);
//   - "relay stops": the relay shuts down and is started again on the same
//     port before the rerun.
//
// Both sides must end with an error (the cancelling side within 5 s, as
// AC-6 requires for Ctrl-C), the partial file must stay, and the rerun must
// complete the file while receiving at most 60 % of it.
func TestAC6InterruptedTransferResumes(t *testing.T) {
	const size = 6 << 20
	for i, interrupt := range []string{"Ctrl-C on both sides", "receiver leaves", "relay stops"} {
		t.Run(interrupt, func(t *testing.T) {
			port := freeUDPTestPort(t)
			relay := ac6StartRelay(t, port, 0, false)
			address := relay.address

			source, recvDir := t.TempDir(), t.TempDir()
			content := ac6Random(t, size)
			sourcePath := filepath.Join(source, "resume.bin")
			ac6Write(t, sourcePath, content)
			t.Chdir(recvDir)

			first := ac6Start(t, address, ac6Secret(i, "first"), []string{sourcePath}, func(s, _ *Options) {
				s.ThrottleUpload = "1m"
			})
			deadline := time.Now().Add(30 * time.Second)
			for ac6Received(first.receiver) < size/2 {
				if time.Now().After(deadline) {
					t.Fatalf("receiver reached only %d of %d bytes in 30 s", ac6Received(first.receiver), size)
				}
				time.Sleep(5 * time.Millisecond)
			}
			atInterrupt := ac6Received(first.receiver)
			interrupted := time.Now()
			switch interrupt {
			case "Ctrl-C on both sides":
				first.cancelSender()
				first.cancelReceiver()
			case "receiver leaves":
				first.cancelReceiver()
			case "relay stops":
				relay.stop()
			}
			limit := 5 * time.Second
			if interrupt == "relay stops" {
				limit = 60 * time.Second // FAILED has no deadline in AC-6; measured and reported
			}
			recvErr := ac6Wait(t, "interrupted receiver", first.recvDone, limit)
			recvAfter := time.Since(interrupted)
			sendErr := ac6Wait(t, "interrupted sender", first.sendDone, limit)
			sendAfter := time.Since(interrupted)
			t.Logf("interrupted at %d of %d bytes; receiver ended after %s (%v); sender after %s (%v)",
				atInterrupt, size, recvAfter.Round(time.Millisecond), recvErr, sendAfter.Round(time.Millisecond), sendErr)
			if recvErr == nil || sendErr == nil {
				t.Fatalf("an interrupted side reported success: receive %v, send %v", recvErr, sendErr)
			}
			if interrupt != "relay stops" && (recvAfter > 5*time.Second || sendAfter > 5*time.Second) {
				t.Fatalf("Ctrl-C took longer than 5 s to end both sides")
			}
			partial, err := os.ReadFile(filepath.Join(recvDir, "resume.bin"))
			if err != nil {
				t.Fatalf("the partial file was not kept: %v", err)
			}
			if bytes.Equal(partial, content) {
				t.Fatal("the file was complete before the rerun")
			}

			if interrupt == "relay stops" {
				ac6WaitStopped(t, relay.stopped)
				ac6StartRelay(t, port, 0, false) // the same port, as a restarted relay would use
			}
			second := ac6Start(t, address, ac6Secret(i, "rerun"), []string{sourcePath}, nil)
			if err := ac6Wait(t, "rerun receiver", second.recvDone, 60*time.Second); err != nil {
				t.Fatalf("rerun receive: %v", err)
			}
			if err := ac6Wait(t, "rerun sender", second.sendDone, 30*time.Second); err != nil {
				t.Fatalf("rerun send: %v", err)
			}
			got, err := os.ReadFile(filepath.Join(recvDir, "resume.bin"))
			if err != nil || !bytes.Equal(got, content) {
				t.Fatalf("the resumed file differs from the source (%v)", err)
			}
			resumed := ac6Received(second.receiver)
			t.Logf("rerun received %d of %d bytes (%.1f %%)", resumed, size, 100*float64(resumed)/size)
			if resumed <= 0 || resumed > size*6/10 {
				t.Fatalf("rerun received %d of %d bytes: not a resume of the first %d", resumed, size, atInterrupt)
			}
		})
	}
}

// TestAC6TenConcurrentSessionsSucceed runs 10 sender/receiver pairs at once
// through one relay.
func TestAC6TenConcurrentSessionsSucceed(t *testing.T) {
	relay := ac6StartRelay(t, "", 0, false)
	recvDir := t.TempDir()
	t.Chdir(recvDir)
	const sessions = 10
	contents := make([][]byte, sessions)
	running := make([]*ac6Session, sessions)
	for i := range sessions {
		source := t.TempDir()
		contents[i] = ac6Random(t, 1<<20)
		path := filepath.Join(source, fmt.Sprintf("session-%02d.bin", i))
		ac6Write(t, path, contents[i])
		running[i] = ac6Start(t, relay.address, ac6Secret(100+i, "concurrent"), []string{path}, nil)
	}
	// t.Fatal may not be called from these goroutines: a timeout is an error.
	waitNoFatal := func(done <-chan error) error {
		select {
		case err := <-done:
			return err
		case <-time.After(120 * time.Second):
			return errors.New("did not end within 120 s")
		}
	}
	var wg sync.WaitGroup
	errs := make([]error, 2*sessions)
	for i, s := range running {
		wg.Go(func() { errs[2*i] = waitNoFatal(s.recvDone) })
		wg.Go(func() { errs[2*i+1] = waitNoFatal(s.sendDone) })
	}
	wg.Wait()
	for i := range sessions {
		if errs[2*i] != nil || errs[2*i+1] != nil {
			t.Errorf("session %d failed: receive %v, send %v", i, errs[2*i], errs[2*i+1])
			continue
		}
		got, err := os.ReadFile(filepath.Join(recvDir, fmt.Sprintf("session-%02d.bin", i)))
		if err != nil || !bytes.Equal(got, contents[i]) {
			t.Errorf("session %d: received file differs (%v)", i, err)
		}
	}
}

// TestAC6JoinOverTheRelayLimitIsRefused: with a per-source limit of two room
// joins a minute, the first session (two joins) succeeds and the next
// client is refused at once with the relay's "rate limited" answer; the relay
// closes the refused stream with code 3 (docs/design/protocol.md §3.6).
func TestAC6JoinOverTheRelayLimitIsRefused(t *testing.T) {
	address := ac6StartRelay(t, "", 2, false).address

	source, recvDir := t.TempDir(), t.TempDir()
	path := filepath.Join(source, "within-limit.bin")
	ac6Write(t, path, ac6Random(t, 64<<10))
	t.Chdir(recvDir)
	ok := ac6Start(t, address, ac6Secret(1, "limit"), []string{path}, nil)
	if err := ac6Wait(t, "receiver", ok.recvDone, 30*time.Second); err != nil {
		t.Fatalf("session within the limit failed: %v", err)
	}
	if err := ac6Wait(t, "sender", ok.sendDone, 30*time.Second); err != nil {
		t.Fatalf("session within the limit failed: %v", err)
	}

	over := ac6Start(t, address, ac6Secret(2, "limit"), []string{path}, nil)
	start := time.Now()
	err := ac6Wait(t, "sender over the limit", over.sendDone, 30*time.Second)
	if !errors.Is(err, tcp.ErrAdmissionLimited) {
		t.Fatalf("sender over the limit: error %v, want %v", err, tcp.ErrAdmissionLimited)
	}
	t.Logf("refused after %s: %v", time.Since(start).Round(time.Millisecond), err)
	over.cancelReceiver()
	<-over.recvDone
}

// ac8FDs counts this process's open file descriptors (Linux only).
func ac8FDs(t *testing.T) int {
	t.Helper()
	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		t.Fatal(err)
	}
	return len(entries)
}

// ac8WaitFDs waits up to 10 s for the descriptor count to fall back to want.
func ac8WaitFDs(t *testing.T, want int, when string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		got := ac8FDs(t)
		if got <= want {
			return
		}
		if time.Now().After(deadline) {
			entries, _ := os.ReadDir("/proc/self/fd")
			var targets []string
			for _, e := range entries {
				target, _ := os.Readlink(filepath.Join("/proc/self/fd", e.Name()))
				targets = append(targets, e.Name()+"→"+target)
			}
			t.Fatalf("%s: %d file descriptors open, %d before: %v", when, got, want, targets)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// ac8NoLeak fails the test if goroutines other than those opts ignore are
// still running 10 s from now. goleak.Find itself retries for about 2 s;
// QUIC connections may take a little longer to finish closing.
func ac8NoLeak(t *testing.T, when string, opts ...goleak.Option) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		err := goleak.Find(opts...)
		if err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s: %v", when, err)
		}
	}
}

// TestAC8SessionLeavesNoGoroutineOrDescriptor (F-5): after a 4-stream
// session, the goroutines and file descriptors of the process are back to
// what they were with the relay running idle; after the relay stops, back to
// what they were before it started.
func TestAC8SessionLeavesNoGoroutineOrDescriptor(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("counts file descriptors in /proc/self/fd")
	}
	// t.Chdir keeps the previous directory open until the test ends, so it
	// comes before the baselines.
	source, recvDir := t.TempDir(), t.TempDir()
	content := ac6Random(t, 4<<20)
	path := filepath.Join(source, "leak.bin")
	ac6Write(t, path, content)
	t.Chdir(recvDir)

	beforeRelay := goleak.IgnoreCurrent()
	fdsBeforeRelay := ac8FDs(t)
	relay := ac6StartRelay(t, "", 0, false)
	idleRelay := goleak.IgnoreCurrent()
	fdsIdleRelay := ac8FDs(t)

	s := ac6Start(t, relay.address, ac6Secret(7, "leak"), []string{path}, nil)
	if err := ac6Wait(t, "receiver", s.recvDone, 60*time.Second); err != nil {
		t.Fatalf("receive: %v", err)
	}
	if err := ac6Wait(t, "sender", s.sendDone, 30*time.Second); err != nil {
		t.Fatalf("send: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(recvDir, "leak.bin"))
	if err != nil || !bytes.Equal(got, content) {
		t.Fatalf("received file differs (%v)", err)
	}
	s.cancelSender()
	s.cancelReceiver()

	ac8NoLeak(t, "after the session, relay running", idleRelay)
	ac8WaitFDs(t, fdsIdleRelay, "after the session, relay running")

	relay.stop()
	ac6WaitStopped(t, relay.stopped)
	ac8NoLeak(t, "after the relay stopped", beforeRelay)
	ac8WaitFDs(t, fdsBeforeRelay, "after the relay stopped")
}

// TestRetryRelayCompletesTransfer (RFC 9000 §8.1.2, docs/rfc-compliance.md
// row 16): a relay started with --retry answers every first Initial with a
// Retry packet; the transfer must still complete, and the clients' qlog
// must show that a Retry was received.
func TestRetryRelayCompletesTransfer(t *testing.T) {
	address := ac6StartRelay(t, "", 0, true).address

	qlogDir := t.TempDir()
	t.Setenv("QLOGDIR", qlogDir) // restored after the test; the dialer sets it too
	source, recvDir := t.TempDir(), t.TempDir()
	content := ac6Random(t, 1<<20)
	path := filepath.Join(source, "retry.bin")
	ac6Write(t, path, content)
	t.Chdir(recvDir)
	s := ac6Start(t, address, ac6Secret(3, "retry"), []string{path}, func(so, ro *Options) {
		so.QlogDir, ro.QlogDir = qlogDir, qlogDir
	})
	if err := ac6Wait(t, "receiver", s.recvDone, 60*time.Second); err != nil {
		t.Fatalf("receive: %v", err)
	}
	if err := ac6Wait(t, "sender", s.sendDone, 30*time.Second); err != nil {
		t.Fatalf("send: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(recvDir, "retry.bin"))
	if err != nil || !bytes.Equal(got, content) {
		t.Fatalf("received file differs (%v)", err)
	}
	s.cancelSender()
	s.cancelReceiver()

	traces, err := filepath.Glob(filepath.Join(qlogDir, "*qlog*"))
	if err != nil || len(traces) == 0 {
		t.Fatalf("no qlog written to %s (%v)", qlogDir, err)
	}
	retries := 0
	for _, trace := range traces {
		data, err := os.ReadFile(trace)
		if err != nil {
			t.Fatal(err)
		}
		retries += bytes.Count(data, []byte(`"packet_type":"retry"`))
	}
	t.Logf("%d qlog file(s), %d Retry packet event(s)", len(traces), retries)
	if retries == 0 {
		t.Fatal("no qlog shows a Retry packet: the relay did not require address validation")
	}
}
