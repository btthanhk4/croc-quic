package croc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cespare/xxhash/v2"

	"github.com/schollz/croc/v11/src/comm"
	"github.com/schollz/croc/v11/src/message"
	"github.com/schollz/croc/v11/src/utils"
)

// Transfers through a relay.

// pipelineCase is one transfer: what is sent, what is there before, and how
// the two sides are set up.
type pipelineCase struct {
	// files maps slash-separated paths to contents. A path ending in "/" is an
	// empty folder.
	files, existing  map[string][]byte
	sender, receiver Options
	// tweak changes the clients before they start; during runs while they work.
	tweak  func(s, r *Client)
	during func(s, r *Client)
	// links are symbolic links to send: name and target.
	links map[string]string
	// refuse lists the destinations whose overwriting the user refuses.
	refuse  []string
	timeout time.Duration
}

type pipelineResult struct {
	dir                string
	sendErr, recvErr   error
	sender, receiver   *Client
	accepts, overwrite []string // questions asked
}

func pipelineBytes(seed uint64, size int) []byte {
	source := rand.New(rand.NewPCG(seed, 7))
	data := make([]byte, size)
	for i := 0; i+8 <= size; i += 8 {
		value := source.Uint64()
		for j := range 8 {
			data[i+j] = byte(value >> (8 * j))
		}
	}
	for i := size &^ 7; i < size; i++ {
		data[i] = byte(source.Uint32())
	}
	return data
}

func writePipelineTree(t *testing.T, root string, entries map[string][]byte) {
	t.Helper()
	modified := time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)
	for name, data := range entries {
		file := filepath.Join(root, filepath.FromSlash(name))
		if strings.HasSuffix(name, "/") {
			if err := os.MkdirAll(file, 0o755); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, data, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(file, modified, modified); err != nil {
			t.Fatal(err)
		}
		modified = modified.Add(time.Second)
	}
}

func readPipelineTree(t *testing.T, root string) map[string][]byte {
	t.Helper()
	tree := make(map[string][]byte)
	err := filepath.WalkDir(root, func(file string, entry fs.DirEntry, err error) error {
		if err != nil || file == root {
			return err
		}
		name, err := filepath.Rel(root, file)
		if err != nil {
			return err
		}
		name = filepath.ToSlash(name)
		if entry.IsDir() {
			tree[name+"/"] = nil
			return nil
		}
		data, err := os.ReadFile(file)
		tree[name] = data
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return tree
}

func comparePipelineTrees(t *testing.T, want, got map[string][]byte) {
	t.Helper()
	for name, data := range want {
		other, ok := got[name]
		if !ok {
			t.Errorf("%s is missing", name)
		} else if !bytes.Equal(data, other) {
			t.Errorf("%s: %d bytes differ from the %d wanted", name, len(other), len(data))
		}
	}
	for name := range got {
		if _, ok := want[name]; !ok {
			t.Errorf("%s should not be there", name)
		}
	}
}

// withFolders adds the folders above each entry, as readPipelineTree has them.
func withFolders(tree map[string][]byte) map[string][]byte {
	all := make(map[string][]byte)
	for name, data := range tree {
		all[name] = data
		for dir := filepath.ToSlash(filepath.Dir(strings.TrimSuffix(name, "/"))); dir != "."; dir = filepath.ToSlash(filepath.Dir(dir)) {
			all[dir+"/"] = nil
		}
	}
	return all
}

func runPipelineCase(t *testing.T, test pipelineCase) pipelineResult {
	t.Helper()
	t.Setenv(noPipelineEnv, "")
	relay := ac6StartRelay(t, "", 0, false)
	source, destination := t.TempDir(), t.TempDir()
	writePipelineTree(t, source, test.files)
	writePipelineTree(t, destination, test.existing)
	for name, target := range test.links {
		if err := os.Symlink(target, filepath.Join(source, filepath.FromSlash(name))); err != nil {
			t.Skip("cannot make symbolic links: ", err)
		}
	}

	// The entries at the top of the tree are what the user names.
	entries, err := os.ReadDir(source)
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, entry := range entries {
		paths = append(paths, filepath.Join(source, entry.Name()))
	}
	files, folders, totalFolders, err := GetFilesInfo(paths, false, false, nil)
	if err != nil {
		t.Fatal(err)
	}

	var result pipelineResult
	var mu sync.Mutex
	result.dir = destination
	sender, receiver := test.sender, test.receiver
	for _, options := range []*Options{&sender, &receiver} {
		options.SharedSecret = fmt.Sprintf("pipeline-%d", time.Now().UnixNano())
		options.RelayAddress, options.RelayPassword = relay.address, "pass123"
		options.DisableLocal, options.DisableClipboard, options.NoPrompt, options.Curve = true, true, true, "p256"
	}
	receiver.SharedSecret = sender.SharedSecret
	sender.IsSender, sender.Transport = true, TransportRelay
	receiver.OutDir = destination
	receiver.Prompt = func(_ context.Context, q Question) (bool, error) {
		mu.Lock()
		defer mu.Unlock()
		if q.Kind == QuestionAccept {
			result.accepts = append(result.accepts, q.Name)
			return true, nil
		}
		result.overwrite = append(result.overwrite, q.Name)
		return !slices.Contains(test.refuse, filepath.ToSlash(q.Name)), nil
	}
	if result.sender, err = newTestClient(sender); err != nil {
		t.Fatal(err)
	}
	if result.receiver, err = newTestClient(receiver); err != nil {
		t.Fatal(err)
	}
	if test.tweak != nil {
		test.tweak(result.sender, result.receiver)
	}
	sent, received := make(chan error, 1), make(chan error, 1)
	go func() { sent <- result.sender.Send(files, folders, totalFolders) }()
	go func() { received <- result.receiver.Receive() }()
	during := make(chan struct{})
	go func() {
		defer close(during)
		if test.during != nil {
			test.during(result.sender, result.receiver)
		}
	}()
	timeout := test.timeout
	if timeout == 0 {
		timeout = 60 * time.Second
	}
	limit := time.After(timeout)
	for done := 0; done < 2; done++ {
		select {
		case result.sendErr = <-sent:
		case result.recvErr = <-received:
		case <-limit:
			stacks := make([]byte, 1<<20)
			stacks = stacks[:runtime.Stack(stacks, true)]
			cancelClients(result.sender, result.receiver)
			t.Fatalf("transfer did not end within %s\n%s", timeout, stacks)
		}
	}
	<-during
	result.receiver.closeReceiveFilesystem()
	slices.Sort(result.overwrite)
	return result
}

// pipelineModes are the combinations of peers with and without the pipeline.
var pipelineModes = []struct {
	name             string
	sender, receiver bool
}{
	{"pipeline", true, true},
	{"croc receiver", true, false},
	{"croc sender", false, true},
}

// usedPipeline tells which protocol a client has used.
func usedPipeline(c *Client) bool { return c.peerPipeline && c.pipelineAllowed }

// TestPipelineSameOutcomeAsCroc runs the same transfers with the pipeline and
// with croc's protocol, also against a peer that has only the latter. The
// destination, the questions and the errors must be the same.
func TestPipelineSameOutcomeAsCroc(t *testing.T) {
	const chunk = DefaultChunkSize
	many := make(map[string][]byte)
	for i := range 300 {
		many[fmt.Sprintf("many/%d/f%03d.bin", i%7, i)] = pipelineBytes(uint64(i), 1+(i*977)%20000)
	}
	sizes := make(map[string][]byte)
	for i, size := range []int{0, 1, chunk - 1, chunk, chunk + 1, maxPackedFile - 1, maxPackedFile, maxPackedFile + 1, maxPackBytes, 3<<20 + 17} {
		sizes[fmt.Sprintf("sizes/%02d-%d.bin", i, size)] = pipelineBytes(uint64(i+1), size)
	}
	old := pipelineBytes(1000, 5<<20)
	partial := slices.Clone(old)
	clear(partial[2<<20 : 4<<20]) // chunks that have not arrived yet
	changed := slices.Clone(old)
	changed[0] ^= 1
	small := pipelineBytes(1001, 50000)
	otherSmall := pipelineBytes(1002, 50000)

	tests := []struct {
		name string
		pipelineCase
		want      map[string][]byte // after the transfer
		overwrite int               // questions
		fails     bool
	}{
		{name: "sizes", pipelineCase: pipelineCase{files: sizes}, want: sizes},
		{name: "many small files", pipelineCase: pipelineCase{files: many}, want: many},
		{name: "no compression", pipelineCase: pipelineCase{files: sizes, sender: Options{NoCompress: true}}, want: sizes},
		{name: "compressible", pipelineCase: pipelineCase{files: map[string][]byte{
			"text.log": bytes.Repeat([]byte("the same line again\n"), 200000), "small.log": bytes.Repeat([]byte("x"), 70000),
		}}, want: map[string][]byte{
			"text.log": bytes.Repeat([]byte("the same line again\n"), 200000), "small.log": bytes.Repeat([]byte("x"), 70000),
		}},
		{name: "one empty file", pipelineCase: pipelineCase{files: map[string][]byte{"empty": {}}}, want: map[string][]byte{"empty": {}}},
		{name: "empty folders", pipelineCase: pipelineCase{files: map[string][]byte{"top/e1/": nil, "top/sub/e2/": nil, "top/a": small}},
			want: map[string][]byte{"top/e1/": nil, "top/sub/e2/": nil, "top/a": small}},
		{name: "only empty folders", pipelineCase: pipelineCase{files: map[string][]byte{"top/e1/": nil}}, want: map[string][]byte{"top/e1/": nil}},
		{name: "unchanged", pipelineCase: pipelineCase{
			files:    map[string][]byte{"big.bin": old, "small.bin": small, "new.bin": otherSmall},
			existing: map[string][]byte{"big.bin": old, "small.bin": small},
		}, want: map[string][]byte{"big.bin": old, "small.bin": small, "new.bin": otherSmall}},
		{name: "overwrite", pipelineCase: pipelineCase{
			files:    map[string][]byte{"big.bin": old, "same-size.bin": small, "shorter.bin": small, "longer.bin": small, "big-shorter.bin": old},
			existing: map[string][]byte{"big.bin": changed, "same-size.bin": otherSmall, "shorter.bin": small[:100], "longer.bin": old, "big-shorter.bin": old[:3<<20]},
			receiver: Options{Overwrite: true},
		}, want: map[string][]byte{"big.bin": old, "same-size.bin": small, "shorter.bin": small, "longer.bin": small, "big-shorter.bin": old}},
		{name: "resume", pipelineCase: pipelineCase{
			files: map[string][]byte{"big.bin": old}, existing: map[string][]byte{"big.bin": partial},
		}, want: map[string][]byte{"big.bin": old}, overwrite: 1},
		{name: "ask for each", pipelineCase: pipelineCase{
			files:    map[string][]byte{"a": small, "b": small, "c": old, "d": old, "e": small},
			existing: map[string][]byte{"a": otherSmall, "b": otherSmall[:7], "c": changed, "d": changed},
			refuse:   []string{"b", "c"},
		}, want: map[string][]byte{"a": small, "b": otherSmall[:7], "c": changed, "d": old, "e": small}, overwrite: 4},
		{name: "refuse all", pipelineCase: pipelineCase{
			files: map[string][]byte{"a": small}, existing: map[string][]byte{"a": otherSmall}, refuse: []string{"a"},
		}, want: map[string][]byte{"a": otherSmall}, overwrite: 1},
		{name: "rename", pipelineCase: pipelineCase{
			files:    map[string][]byte{"a.bin": small, "big.bin": old, "new.bin": small},
			existing: map[string][]byte{"a.bin": otherSmall, "big.bin": changed},
			receiver: Options{Rename: true},
		}, want: map[string][]byte{"a.bin": otherSmall, "a (1).bin": small, "big.bin": changed, "big (1).bin": old, "new.bin": small}},
		{name: "folder in the way", pipelineCase: pipelineCase{
			files: map[string][]byte{"a": small}, existing: map[string][]byte{"a/b": small}, receiver: Options{Overwrite: true},
		}, want: map[string][]byte{"a/b": small}, fails: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			for _, mode := range pipelineModes {
				t.Run(mode.name, func(t *testing.T) {
					run := test.pipelineCase
					run.tweak = func(s, r *Client) { s.pipelineAllowed, r.pipelineAllowed = mode.sender, mode.receiver }
					result := runPipelineCase(t, run)
					if failed := result.recvErr != nil; failed != test.fails {
						t.Fatalf("send: %v; receive: %v", result.sendErr, result.recvErr)
					}
					if !test.fails && result.sendErr != nil {
						t.Fatal("send:", result.sendErr)
					}
					if used := usedPipeline(result.receiver); used != (mode.sender && mode.receiver) || used != usedPipeline(result.sender) {
						t.Fatalf("pipeline used: %v", used)
					}
					comparePipelineTrees(t, withFolders(test.want), readPipelineTree(t, result.dir))
					if len(result.overwrite) != test.overwrite {
						t.Errorf("questions about %v; want %d", result.overwrite, test.overwrite)
					}
				})
			}
		})
	}
}

// TestPipelineKeepsTimesAndModes: the received files carry the sender's
// modification times, and their permissions where there are any.
func TestPipelineKeepsTimesAndModes(t *testing.T) {
	files := map[string][]byte{"d/small.bin": pipelineBytes(1, 1000), "d/big.bin": pipelineBytes(2, 2<<20), "d/empty": {}, "old.bin": pipelineBytes(3, 500)}
	source := make(map[string]FileInfo)
	result := runPipelineCase(t, pipelineCase{
		files: files, existing: map[string][]byte{"old.bin": pipelineBytes(4, 900)}, receiver: Options{Overwrite: true},
		tweak: func(s, r *Client) {
			r.Options.Prompt = func(_ context.Context, q Question) (bool, error) {
				for _, file := range q.Files {
					source[strings.TrimPrefix(file.FolderRemote+"/"+file.Name, "./")] = file
				}
				return true, nil
			}
		},
	})
	if result.sendErr != nil || result.recvErr != nil {
		t.Fatal(result.sendErr, result.recvErr)
	}
	for name := range files {
		info, err := os.Stat(filepath.Join(result.dir, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		if want := source[name].ModTime; !info.ModTime().Equal(want) {
			t.Errorf("%s was modified %v, want %v", name, info.ModTime(), want)
		}
		if runtime.GOOS != "windows" && info.Mode().Perm() != source[name].Mode.Perm() {
			t.Errorf("%s has mode %v, want %v", name, info.Mode(), source[name].Mode)
		}
	}
}

// TestPipelineReconnects drops the connection at random points of a transfer.
// The clients reconnect by themselves, and what had arrived is not sent again.
func TestPipelineReconnects(t *testing.T) {
	files := make(map[string][]byte)
	total := 0
	for i := range 60 {
		files[fmt.Sprintf("set/s%02d.bin", i)] = pipelineBytes(uint64(i), 20000+i*1000)
	}
	for i := range 4 {
		files[fmt.Sprintf("set/big%d.bin", i)] = pipelineBytes(uint64(100+i), 3<<20+i*100000)
	}
	for _, data := range files {
		total += len(data)
	}
	for run := range 12 {
		rename := run%3 == 0
		t.Run(fmt.Sprintf("%d rename=%v", run, rename), func(t *testing.T) {
			source := rand.New(rand.NewPCG(uint64(run), 99))
			at := int64(source.IntN(total * 9 / 10))
			stream := source.IntN(3)
			var received int64 // before the drop
			existing := map[string][]byte{"set/s07.bin": []byte("mine")}
			result := runPipelineCase(t, pipelineCase{
				files: files, existing: existing,
				sender:   Options{NoCompress: true, ThrottleUpload: "12M"},
				receiver: Options{Overwrite: !rename, Rename: rename},
				during: func(s, r *Client) {
					if !waitForReconnectCondition(20*time.Second, func() bool {
						r.receiveMutex.Lock()
						defer r.receiveMutex.Unlock()
						received = r.TotalSent
						return received > at
					}) {
						return
					}
					for _, client := range []*Client{s, r}[run%2:][:1] {
						if conn := client.connection(stream); conn != nil {
							conn.Close()
						}
					}
				},
			})
			if result.sendErr != nil || result.recvErr != nil {
				t.Fatalf("send: %v; receive: %v", result.sendErr, result.recvErr)
			}
			want := make(map[string][]byte)
			for name, data := range files {
				want[name] = data
			}
			if rename {
				want["set/s07 (1).bin"] = files["set/s07.bin"]
				want["set/s07.bin"] = existing["set/s07.bin"]
			}
			comparePipelineTrees(t, withFolders(want), readPipelineTree(t, result.dir))
			if result.receiver.Options.RoomName == result.receiver.baseRoomName {
				t.Fatalf("no reconnect: dropped stream %d at %d of %d bytes", stream, at, total)
			}
			// TotalSent starts again with each attempt. Units that were still
			// in memory or on their way are sent twice.
			result.receiver.receiveMutex.Lock()
			again := result.receiver.TotalSent
			result.receiver.receiveMutex.Unlock()
			if slack := int64(8 << 20); received+again > int64(total)+slack {
				t.Errorf("received %d bytes before and %d after the drop of %d", received, again, total)
			}
		})
	}
}

// TestPipelineLateHash: a transfer overtakes the hashing of its file. Neither
// side ends before the hash has arrived, and a wrong hash fails the transfer.
func TestPipelineLateHash(t *testing.T) {
	content := pipelineBytes(1, 6<<20)
	other := pipelineBytes(2, 6<<20)
	for _, test := range []struct {
		name     string
		existing map[string][]byte
		wrong    bool
	}{
		{name: "new file"},
		{name: "new file, wrong hash", wrong: true},
		// The receiver cannot decide about this file before it knows the hash,
		// while the first data already waits in the connection.
		{name: "same size exists", existing: map[string][]byte{"big.bin": other}},
		{name: "same content exists", existing: map[string][]byte{"big.bin": content}},
	} {
		t.Run(test.name, func(t *testing.T) {
			var hashed time.Time
			result := runPipelineCase(t, pipelineCase{
				files: map[string][]byte{"big.bin": content}, existing: test.existing,
				sender: Options{NoCompress: true}, receiver: Options{Overwrite: true},
				tweak: func(s, r *Client) {
					s.stop.hash = func(name, algorithm string, _ ...bool) ([]byte, error) {
						deadline := time.Now().Add(1500 * time.Millisecond)
						for time.Now().Before(deadline) {
							time.Sleep(time.Millisecond)
						}
						hashed = time.Now()
						if test.wrong {
							return make([]byte, hashSize), nil
						}
						return utils.HashFile(name, algorithm)
					}
				},
			})
			ended := time.Now()
			if test.wrong {
				if !errors.Is(result.recvErr, errContentMismatch) || result.sendErr == nil {
					t.Fatalf("send: %v; receive: %v", result.sendErr, result.recvErr)
				}
				return
			}
			if result.sendErr != nil || result.recvErr != nil {
				t.Fatalf("send: %v; receive: %v", result.sendErr, result.recvErr)
			}
			if !ended.After(hashed) {
				t.Fatal("the transfer ended before the file was hashed")
			}
			comparePipelineTrees(t, map[string][]byte{"big.bin": content}, readPipelineTree(t, result.dir))
		})
	}
}

// TestPipelineLinks: symbolic links and empty files go with the file list, also
// when it is sent before anything has been hashed.
func TestPipelineLinks(t *testing.T) {
	files := map[string][]byte{"d/a.bin": pipelineBytes(1, 2<<20), "d/b.bin": pipelineBytes(2, 3000), "d/empty": {}}
	for _, mode := range pipelineModes {
		t.Run(mode.name, func(t *testing.T) {
			result := runPipelineCase(t, pipelineCase{
				files: files, links: map[string]string{"d/link": "b.bin", "d/z": "a.bin"},
				tweak: func(s, r *Client) {
					s.pipelineAllowed, r.pipelineAllowed = mode.sender, mode.receiver
					s.stop.hash = func(name, algorithm string, _ ...bool) ([]byte, error) {
						time.Sleep(300 * time.Millisecond)
						return utils.HashFile(name, algorithm)
					}
				},
			})
			if result.sendErr != nil || result.recvErr != nil {
				t.Fatalf("send: %v; receive: %v", result.sendErr, result.recvErr)
			}
			for name, want := range map[string]string{"d/link": "b.bin", "d/z": "a.bin"} {
				if target, err := os.Readlink(filepath.Join(result.dir, filepath.FromSlash(name))); err != nil || target != want {
					t.Errorf("%s leads to %q (%v)", name, target, err)
				}
			}
			tree := readPipelineTree(t, result.dir)
			delete(tree, "d/link")
			delete(tree, "d/z")
			comparePipelineTrees(t, withFolders(files), tree)
		})
	}
}

// TestPipelineEarlyDataWaitsAtTheReceiver: while the user thinks, all of the
// early data reaches the receiver's QUIC buffers. Data that stayed at the relay
// would use up the window that the control stream shares with it.
func TestPipelineEarlyDataWaitsAtTheReceiver(t *testing.T) {
	files := map[string][]byte{"big": pipelineBytes(1, earlyCredit+1<<20)}
	var asked bool
	result := runPipelineCase(t, pipelineCase{files: files, tweak: func(_, r *Client) {
		r.Options.NoPrompt = false
		r.Options.Prompt = func(context.Context, Question) (bool, error) {
			asked = true
			limit := time.Now().Add(40 * time.Second)
			for {
				var arrived uint64
				for _, conn := range r.quic.Stats() {
					arrived += conn.BytesReceived
				}
				if arrived >= earlyCredit {
					return true, nil
				}
				if time.Now().After(limit) {
					t.Errorf("only %d bytes have arrived before the answer", arrived)
					return false, nil
				}
				time.Sleep(5 * time.Millisecond)
			}
		}
	}})
	if result.sendErr != nil || result.recvErr != nil {
		t.Fatalf("sender: %v, receiver: %v", result.sendErr, result.recvErr)
	}
	if !asked || !usedPipeline(result.sender) {
		t.Fatal("the pipeline or the question was skipped")
	}
	comparePipelineTrees(t, files, readPipelineTree(t, result.dir))
}

// TestPipelineSourceChanges: a file that changes while it is sent ends the
// transfer with an error on both sides.
func TestPipelineSourceChanges(t *testing.T) {
	for _, when := range []string{"before", "during"} {
		t.Run(when, func(t *testing.T) {
			result := runPipelineCase(t, pipelineCase{
				files:  map[string][]byte{"a.bin": pipelineBytes(1, 4<<20), "b.bin": pipelineBytes(2, 4<<20), "c.bin": pipelineBytes(3, 40000)},
				sender: Options{ThrottleUpload: "8M", NoCompress: true},
				during: func(s, r *Client) {
					if when == "during" && !waitForReconnectCondition(20*time.Second, func() bool {
						r.receiveMutex.Lock()
						defer r.receiveMutex.Unlock()
						return r.TotalSent > 1<<20
					}) {
						return
					}
					_ = s.waitForFilesReady(context.Background())
					for i := range s.FilesToTransfer {
						file := sourceFilePath(s.FilesToTransfer[i])
						if err := os.WriteFile(file, []byte("something else"), 0o644); err != nil {
							panic(err)
						}
					}
				},
			})
			if result.sendErr == nil || result.recvErr == nil {
				t.Fatalf("send: %v; receive: %v", result.sendErr, result.recvErr)
			}
			if r := result.receiver; r.Options.RoomName != r.baseRoomName {
				t.Fatalf("the receiver took it for a lost connection: %v", result.recvErr)
			}
		})
	}
}

// TestPipelineCannotWrite: an error of the receiver's disk ends both sides and
// is not taken for a lost connection.
func TestPipelineCannotWrite(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("needs a folder without write permission")
	}
	for _, size := range []int{1000, 3 << 20} {
		result := runPipelineCase(t, pipelineCase{
			files:    map[string][]byte{"d/a.bin": pipelineBytes(1, size)},
			existing: map[string][]byte{"d/": nil},
			tweak: func(s, r *Client) {
				dir := filepath.Join(r.Options.OutDir, "d")
				if err := os.Chmod(dir, 0o555); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
			},
		})
		if !errors.Is(result.recvErr, fs.ErrPermission) || result.sendErr == nil {
			t.Fatalf("send: %v; receive: %v", result.sendErr, result.recvErr)
		}
	}
}

// Pieces.

func TestPipelineIndexRuns(t *testing.T) {
	source := rand.New(rand.NewPCG(1, 2))
	for range 200 {
		files := 1 + source.IntN(50)
		var indexes []int
		for i := range files {
			if source.IntN(3) > 0 {
				indexes = append(indexes, i)
			}
		}
		if len(indexes) == 0 {
			continue
		}
		got, err := expandRuns(indexRuns(indexes), files, files)
		if err != nil || !slices.Equal(got, indexes) {
			t.Fatalf("%v became %v (%v)", indexes, got, err)
		}
	}
	for _, runs := range [][]int{
		nil, {0}, {0, 0}, {0, -1}, {-1, 1}, {3, 1, 2, 1}, {0, 2, 1, 1}, {0, 11}, {10, 1}, {0, 1, 5}, {9, 2},
		{0, 1 << 62}, {1, 1<<63 - 1},
	} {
		if got, err := expandRuns(runs, 10, 8); err == nil {
			t.Errorf("accepted %v as %v", runs, got)
		}
	}
	if _, err := expandRuns([]int{0, 9}, 10, 8); err == nil {
		t.Error("accepted more files than the limit")
	}
}

func TestPipelineRanges(t *testing.T) {
	const chunk = 100
	source := rand.New(rand.NewPCG(3, 4))
	for range 300 {
		size := int64(1 + source.IntN(6400))
		chunks := chunksOf(size, chunk)
		have := newBitset(chunks)
		missing := int64(0)
		for i := range chunks {
			if source.IntN(2) == 0 {
				have.set(i)
			} else {
				missing += min(chunk, size-i*chunk)
			}
		}
		ranges := have.missingRanges(chunks, chunk)
		if missing == 0 {
			if ranges != nil {
				t.Fatalf("ranges %v of a complete file", ranges)
			}
			continue
		}
		if err := validateRanges(ranges, size, chunk); err != nil {
			t.Fatalf("%v of %d bytes: %v", ranges, size, err)
		}
		if got := utils.ChunkRangesBytes(ranges, size, chunk); got != missing {
			t.Fatalf("%v of %d bytes have %d bytes, want %d", ranges, size, got, missing)
		}
		queue := newRequestedChunkQueue(ranges, size, chunk, nil)
		for {
			position, ok := queue.claim()
			if !ok {
				break
			}
			if number := position / chunk; have.has(number) {
				t.Fatalf("chunk %d was not missing", number)
			} else {
				have.set(number)
			}
		}
		if have.missingRanges(chunks, chunk) != nil {
			t.Fatal("the sender's queue leaves chunks out")
		}
	}
	for _, ranges := range [][]int64{
		{chunk}, {chunk, 0}, {99, 0, 1}, {chunk, 50, 1}, {chunk, -100, 1}, {chunk, 0, 0}, {chunk, 0, 11},
		{chunk, 1000, 1}, {chunk, 200, 1, 100, 1}, {chunk, 0, 2, 100, 1}, {chunk, 0, 1 << 62},
	} {
		if err := validateRanges(ranges, 1000, chunk); err == nil {
			t.Errorf("accepted %v", ranges)
		}
	}
}

func TestPipelineUnitHeader(t *testing.T) {
	for _, id := range []uint32{0, 1, 1 << 20, 1<<31 - 1} {
		for _, compressed := range []bool{false, true} {
			for _, position := range []int64{0, 32768, 1<<47 - 1} {
				header := make([]byte, unitHeaderSize)
				putUnitHeader(header, id, compressed, position)
				gotID, gotCompressed, gotPosition := parseUnitHeader(header)
				if gotID != id || gotCompressed != compressed || gotPosition != uint64(position) {
					t.Fatalf("%d %v %d became %d %v %d", id, compressed, position, gotID, gotCompressed, gotPosition)
				}
			}
		}
	}
}

func TestPipelineFirstUnit(t *testing.T) {
	file := func(size int64) FileInfo { return FileInfo{Size: size, Mode: 0o644} }
	link := FileInfo{Size: 5, Mode: os.ModeSymlink | 0o777, Symlink: "x"}
	for _, test := range []struct {
		files []FileInfo
		want  []int // runs
	}{
		{nil, nil},
		{[]FileInfo{file(0), link}, nil},
		{[]FileInfo{file(10)}, []int{0, 1}},
		{[]FileInfo{file(0), file(10), link, file(20), file(30)}, []int{1, 1, 3, 2}},
		{[]FileInfo{file(5 << 20), file(10)}, []int{0, 1}},
		{[]FileInfo{file(10), file(5 << 20), file(10)}, []int{0, 1}},
		{[]FileInfo{file(1 << 20), file(1 << 20), file(1)}, []int{0, 2}},
	} {
		unit := firstUnit(test.files)
		if unit == nil {
			if test.want != nil {
				t.Errorf("no unit for %v", test.files)
			}
			continue
		}
		if !slices.Equal(unit.Files, test.want) {
			t.Errorf("unit %v, want %v", unit.Files, test.want)
		}
		indexes, err := expandRuns(unit.Files, len(test.files), maxPackFiles)
		if err == nil {
			_, _, err = layoutUnit(test.files, indexes)
		}
		if err != nil {
			t.Errorf("the receiver would refuse %v: %v", unit.Files, err)
		}
	}
}

func TestIdentityWithHash(t *testing.T) {
	info := FileInfo{Name: "a \"quoted\" é.bin", FolderRemote: "d/e", Size: 77, Mode: 0o640, ModTime: time.Date(2026, 1, 2, 3, 4, 5, 678901234, time.FixedZone("x", 3600))}
	before := bundleFileIdentity(info)
	info.Hash = []byte{1, 2, 3, 4, 5, 6, 7, 8}
	if got, want := identityWithHash(before, info.Hash), bundleFileIdentity(info); got != want || got == before {
		t.Fatalf("%s\nwant %s", got, want)
	}
}

// pipelinePeer is a receiver without a network: the test plays the sender.
type pipelinePeer struct {
	t       *testing.T
	client  *Client
	attempt *transferAttemptState
	p       *receivePipeline
	sent    chan message.Message // by the receiver
	source  map[int][]byte
}

// newPipelinePeer gives the receiver a list of files with the given contents.
// Files in late have no hash in it.
func newPipelinePeer(t *testing.T, files map[string][]byte, late ...string) *pipelinePeer {
	t.Helper()
	ctx, cancel := context.WithCancelCause(context.Background())
	c := &Client{
		Options: Options{OutDir: t.TempDir(), HashAlgorithm: defaultHashAlgorithm, NoPrompt: true, Overwrite: true},
		stop:    newStop(context.Background()), mutex: new(sync.Mutex), receiveMutex: new(sync.Mutex),
		conn: make([]*comm.Comm, 4), Key: make([]byte, 32),
	}
	local, remote := net.Pipe()
	c.setConnection(0, comm.New(local))
	peer := &pipelinePeer{t: t, client: c, sent: make(chan message.Message, 100), source: make(map[int][]byte)}
	go func() {
		conn := comm.New(remote)
		for {
			data, err := conn.Receive()
			if err != nil {
				return
			}
			m, err := message.Decode(c.Key, data)
			if err != nil {
				panic(err)
			}
			peer.sent <- m
		}
	}()
	var names []string
	for name := range files {
		names = append(names, name)
	}
	slices.Sort(names)
	for i, name := range names {
		dir, base := filepath.Split(filepath.FromSlash(name))
		info := FileInfo{Name: base, FolderRemote: filepath.ToSlash(filepath.Clean("./" + dir)), Size: int64(len(files[name])), Mode: 0o644, ModTime: time.Unix(1700000000, 0)}
		if !slices.Contains(late, name) {
			info.Hash, info.Prepared = sumOf(xxhash.New(), files[name]), true
		}
		c.FilesToTransfer = append(c.FilesToTransfer, info)
		peer.source[i] = files[name]
	}
	c.TotalNumberOfContents = len(names)
	if err := c.restoreBundleDestinations(); err != nil {
		t.Fatal(err)
	}
	attempt := &transferAttemptState{ctx: ctx, cancel: cancel, failures: make(chan error, 1), secured: make(chan struct{})}
	attempt.receiving = newReceivePipeline(c, attempt)
	peer.attempt, peer.p = attempt, attempt.receiving
	// However slow the machine is, each step asks for all it can at once.
	peer.p.slice = time.Hour
	c.updateLifecycle(func(state *transferLifecycle) { state.ChannelSecured, state.FileInfoTransferred = true, true })
	t.Cleanup(func() {
		peer.p.close()
		peer.p.release()
		c.closeReceiveFilesystem()
		cancel(nil)
		local.Close()
		remote.Close()
	})
	return peer
}

// pull returns the next request of the receiver.
func (p *pipelinePeer) pull() pullRequest {
	p.t.Helper()
	select {
	case m := <-p.sent:
		if m.Type != message.TypePull {
			p.t.Fatalf("got %s, want a request", m.Type)
		}
		var request pullRequest
		if err := json.Unmarshal(m.Bytes, &request); err != nil {
			p.t.Fatal(err)
		}
		return request
	case <-time.After(5 * time.Second):
		p.t.Fatal("no request")
	}
	return pullRequest{}
}

func (p *pipelinePeer) step() (done bool) {
	p.t.Helper()
	done, err := p.p.step()
	if err != nil {
		p.t.Fatal(err)
	}
	return done
}

// wait runs steps until the receiver has nothing more to do at the moment.
func (p *pipelinePeer) wait() (done bool, err error) {
	p.t.Helper()
	p.p.background.Wait()
	return p.p.step()
}

type pipelineChunk struct {
	id       uint32
	position int64
	data     []byte
}

// chunks cuts the data of a unit as the sender does.
func (p *pipelinePeer) chunks(unit dataUnit) (chunks []pipelineChunk) {
	p.t.Helper()
	indexes, err := expandRuns(unit.Files, len(p.client.FilesToTransfer), maxPackFiles)
	if err != nil {
		p.t.Fatal(err)
	}
	var content []byte
	for _, index := range indexes {
		content = append(content, p.source[index]...)
	}
	chunk := int64(p.client.chunkSize())
	queue := newRequestedChunkQueue(unit.Ranges, int64(len(content)), chunk, nil)
	for {
		position, ok := queue.claim()
		if !ok {
			return chunks
		}
		chunks = append(chunks, pipelineChunk{unit.ID, position, content[position:min(position+chunk, int64(len(content)))]})
	}
}

func (p *pipelinePeer) deliver(chunk pipelineChunk) error {
	unit, err := p.p.unit(chunk.id)
	if err != nil || unit == nil {
		return err
	}
	return unit.accept(uint64(chunk.position), slices.Clone(chunk.data))
}

func (p *pipelinePeer) hashes(indexes ...int) message.Message {
	var hashes []byte
	for _, index := range indexes {
		hashes = append(hashes, sumOf(xxhash.New(), p.source[index])...)
	}
	body, _ := json.Marshal(fileHashes{Files: indexRuns(indexes), Hashes: hashes})
	return message.Message{Type: message.TypeFileHashes, Bytes: body}
}

func (p *pipelinePeer) compare(want map[string][]byte) {
	p.t.Helper()
	comparePipelineTrees(p.t, withFolders(want), readPipelineTree(p.t, p.client.Options.OutDir))
}

// TestPipelineChunksInAnyOrder delivers the chunks of all units at once, in
// random order and from several goroutines.
func TestPipelineChunksInAnyOrder(t *testing.T) {
	files := map[string][]byte{
		"big1.bin": pipelineBytes(1, 3<<20+5), "big2.bin": pipelineBytes(2, 2<<20), "d/empty": {},
		"d/s1": pipelineBytes(3, 10), "d/s2": pipelineBytes(4, 40000), "d/s3": pipelineBytes(5, 1<<20),
	}
	for seed := range uint64(10) {
		peer := newPipelinePeer(t, files, "big2.bin", "d/s2")
		if err := peer.p.offer(nil); err != nil {
			t.Fatal(err)
		}
		if peer.step() {
			t.Fatal("ended before any data")
		}
		request := peer.pull()
		var chunks []pipelineChunk
		for _, unit := range request.Units {
			chunks = append(chunks, peer.chunks(unit)...)
		}
		source := rand.New(rand.NewPCG(seed, 1))
		source.Shuffle(len(chunks), func(i, j int) { chunks[i], chunks[j] = chunks[j], chunks[i] })
		late := int(source.IntN(len(chunks)))
		var group sync.WaitGroup
		work := make(chan pipelineChunk)
		for range 4 {
			group.Go(func() {
				for chunk := range work {
					if err := peer.deliver(chunk); err != nil {
						t.Error(err)
					}
				}
			})
		}
		for i, chunk := range chunks {
			if i == late {
				if err := peer.p.addHashes(peer.hashes(1, 4)); err != nil {
					t.Fatal(err)
				}
			}
			work <- chunk
		}
		close(work)
		group.Wait()
		done, err := peer.wait()
		if err != nil || !done {
			t.Fatalf("done %v, %v", done, err)
		}
		if m := <-peer.sent; m.Type != message.TypeFinished {
			t.Fatalf("the receiver ended with %s", m.Type)
		}
		peer.compare(files)
		if n := peer.client.numberOfTransferredFiles; n != len(files) {
			t.Fatalf("%d files counted", n)
		}
	}
}

// TestPipelineNothingBeforeItsHash: without its hash, a file is neither
// complete nor, if it is small, on the disk at all.
func TestPipelineNothingBeforeItsHash(t *testing.T) {
	files := map[string][]byte{"big.bin": pipelineBytes(1, 2<<20+1), "small.bin": pipelineBytes(2, 5000)}
	peer := newPipelinePeer(t, files, "big.bin", "small.bin")
	if err := peer.p.offer(nil); err != nil {
		t.Fatal(err)
	}
	peer.step()
	for _, unit := range peer.pull().Units {
		for _, chunk := range peer.chunks(unit) {
			if err := peer.deliver(chunk); err != nil {
				t.Fatal(err)
			}
		}
	}
	if done, err := peer.wait(); done || err != nil || len(peer.client.FilesHasFinished) != 0 {
		t.Fatalf("done %v, %v, finished %v", done, err, peer.client.FilesHasFinished)
	}
	if _, err := os.Stat(filepath.Join(peer.client.Options.OutDir, "small.bin")); !os.IsNotExist(err) {
		t.Fatal("an unchecked file is on the disk")
	}
	if err := peer.p.addHashes(peer.hashes(0, 1)); err != nil {
		t.Fatal(err)
	}
	if done, err := peer.wait(); !done || err != nil {
		t.Fatalf("done %v, %v", done, err)
	}
	peer.compare(files)
}

// TestPipelineFirstUnitAnswers: the receiver takes the unit that the sender has
// started if it needs all of it, and tells the sender so before anything else.
func TestPipelineFirstUnitAnswers(t *testing.T) {
	small, big, changed := pipelineBytes(1, 5000), pipelineBytes(2, 3<<20), pipelineBytes(3, 3<<20)
	partial := slices.Clone(big)
	clear(partial[1<<20 : 2<<20])
	for _, test := range []struct {
		name            string
		files, existing map[string][]byte
		late            []string
		early           []int
		want            string
	}{
		{"new pack", map[string][]byte{"a": small, "b": small}, nil, nil, []int{0, 2}, earlyAccepted},
		{"new file", map[string][]byte{"a": big, "b": small}, nil, nil, []int{0, 1}, earlyAccepted},
		{"new file without hash", map[string][]byte{"a": big}, nil, []string{"a"}, []int{0, 1}, earlyAccepted},
		{"one of the pack is there", map[string][]byte{"a": small, "b": small}, map[string][]byte{"b": small}, nil, []int{0, 2}, earlyRefused},
		{"pack replaces", map[string][]byte{"a": small, "b": small}, map[string][]byte{"b": small[:9]}, nil, []int{0, 2}, earlyAccepted},
		{"file replaces", map[string][]byte{"a": big}, map[string][]byte{"a": small}, nil, []int{0, 1}, earlyAccepted},
		{"file is partly there", map[string][]byte{"a": big}, map[string][]byte{"a": partial}, nil, []int{0, 1}, earlyRefused},
		{"undecided", map[string][]byte{"a": big}, map[string][]byte{"a": changed}, []string{"a"}, []int{0, 1}, earlyRefused},
		{"undecided pack", map[string][]byte{"a": small, "b": small}, map[string][]byte{"b": small}, []string{"b"}, []int{0, 2}, earlyRefused},
	} {
		t.Run(test.name, func(t *testing.T) {
			peer := newPipelinePeer(t, test.files, test.late...)
			writePipelineTree(t, peer.client.Options.OutDir, test.existing)
			early := dataUnit{ID: earlyUnitID, Files: test.early}
			if err := peer.p.offer(&early); err != nil {
				t.Fatal(err)
			}
			// Data may arrive before the decision.
			first := peer.chunks(early)
			waiting := make(chan error, 1)
			go func() { waiting <- peer.deliver(first[0]) }()
			if peer.step() {
				t.Fatal("ended before any data")
			}
			request := peer.pull()
			if request.Early != test.want {
				t.Fatalf("answered %q, want %q", request.Early, test.want)
			}
			if err := <-waiting; err != nil {
				t.Fatal(err)
			}
			rest := first[1:]
			var late []int
			for i, info := range peer.client.FilesToTransfer {
				if slices.Contains(test.late, info.Name) {
					late = append(late, i)
				}
			}
			if late != nil {
				if err := peer.p.addHashes(peer.hashes(late...)); err != nil {
					t.Fatal(err)
				}
			}
			for {
				for _, unit := range request.Units {
					rest = append(rest, peer.chunks(unit)...)
				}
				for _, chunk := range rest {
					if err := peer.deliver(chunk); err != nil {
						t.Fatal(err)
					}
				}
				rest = nil
				done, err := peer.wait()
				if err != nil {
					t.Fatal(err)
				}
				if done {
					break
				}
				request = peer.pull()
				if request.Early != "" {
					t.Fatal("answered twice")
				}
			}
			peer.compare(test.files)
		})
	}
}

// TestPipelineRefusesBadData: whoever knows the code may still send nonsense.
func TestPipelineRefusesBadData(t *testing.T) {
	files := map[string][]byte{"big.bin": pipelineBytes(1, 2<<20+100), "small.bin": pipelineBytes(2, 50000)}
	start := func(t *testing.T) (*pipelinePeer, []pipelineChunk) {
		peer := newPipelinePeer(t, files)
		if err := peer.p.offer(nil); err != nil {
			t.Fatal(err)
		}
		peer.step()
		var chunks []pipelineChunk
		for _, unit := range peer.pull().Units {
			chunks = append(chunks, peer.chunks(unit)...)
		}
		return peer, chunks
	}
	for name, spoil := range map[string]func(*pipelineChunk){
		"unknown unit":         func(c *pipelineChunk) { c.id = 77 },
		"first unit":           func(c *pipelineChunk) { c.id = earlyUnitID },
		"between chunks":       func(c *pipelineChunk) { c.position++ },
		"behind the end":       func(c *pipelineChunk) { c.position = 1 << 40 },
		"negative position":    func(c *pipelineChunk) { c.position = -32768 },
		"too short":            func(c *pipelineChunk) { c.data = c.data[1:] },
		"too long":             func(c *pipelineChunk) { c.data = append(slices.Clone(c.data), 0) },
		"nothing":              func(c *pipelineChunk) { c.data = nil },
		"last chunk too large": func(c *pipelineChunk) { c.position = 2 << 20; c.data = make([]byte, DefaultChunkSize) },
	} {
		t.Run(name, func(t *testing.T) {
			peer, chunks := start(t)
			chunk := chunks[0]
			spoil(&chunk)
			if err := peer.deliver(chunk); err == nil {
				t.Fatal("accepted")
			}
		})
	}
	t.Run("twice", func(t *testing.T) {
		peer, chunks := start(t)
		if err := peer.deliver(chunks[0]); err != nil {
			t.Fatal(err)
		}
		if err := peer.deliver(chunks[0]); err == nil {
			t.Fatal("accepted")
		}
	})
	t.Run("wrong content", func(t *testing.T) {
		for _, spoiled := range []int{0, -1} { // of the large file and of the pack
			peer, chunks := start(t)
			if spoiled < 0 {
				spoiled = len(chunks) - 1
			}
			for i, chunk := range chunks {
				if i == spoiled {
					chunk.data = slices.Clone(chunk.data)
					chunk.data[0] ^= 1
				}
				if err := peer.deliver(chunk); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := peer.wait(); !errors.Is(err, errContentMismatch) {
				t.Fatalf("got %v", err)
			}
		}
	})
	t.Run("hashes", func(t *testing.T) {
		peer := newPipelinePeer(t, files, "big.bin")
		if err := peer.p.addHashes(peer.hashes(1)); err == nil {
			t.Error("replaced the hash of the file list")
		}
		short := peer.hashes(0)
		short.Bytes, _ = json.Marshal(fileHashes{Files: []int{0, 1}, Hashes: []byte{1, 2, 3}})
		if err := peer.p.addHashes(short); err == nil {
			t.Error("accepted a short hash")
		}
		short.Bytes, _ = json.Marshal(fileHashes{Files: []int{5, 1}, Hashes: make([]byte, 8)})
		if err := peer.p.addHashes(short); err == nil {
			t.Error("accepted a hash for no file")
		}
	})
	t.Run("offers", func(t *testing.T) {
		for _, early := range []dataUnit{
			{ID: 2, Files: []int{0, 1}}, {ID: 1, Files: []int{0, 2}}, {ID: 1, Files: []int{0, 1}, Ranges: []int64{32768, 0, 1}}, {ID: 1}, {ID: 1, Files: []int{2, 1}},
		} {
			if err := newPipelinePeer(t, files).p.offer(&early); err == nil {
				t.Errorf("accepted %+v", early)
			}
		}
	})
}

// TestPipelineSenderRefusesBadRequests is the other direction.
func TestPipelineSenderRefusesBadRequests(t *testing.T) {
	sender := func() *sendPipeline {
		c := bundleTestClient(t)
		attempt := &transferAttemptState{ctx: context.Background(), failures: make(chan error, 1)}
		attempt.sending = newSendPipeline(c, attempt)
		t.Cleanup(func() { attempt.sending.close(); attempt.sending.release() })
		return attempt.sending
	}
	request := func(r pullRequest) message.Message {
		body, _ := json.Marshal(r)
		return message.Message{Type: message.TypePull, Bytes: body}
	}
	for name, r := range map[string]pullRequest{
		"no early unit":    {Early: earlyAccepted},
		"nonsense":         {Early: "maybe"},
		"first unit again": {Units: []dataUnit{{ID: 1, Files: []int{0, 1}}}},
		"skipped unit":     {Units: []dataUnit{{ID: 3, Files: []int{0, 1}}}},
		"unknown file":     {Units: []dataUnit{{ID: 2, Files: []int{4, 1}}}},
		"no file":          {Units: []dataUnit{{ID: 2}}},
		"ranges of a pack": {Units: []dataUnit{{ID: 2, Files: []int{0, 2}, Ranges: []int64{int64(DefaultChunkSize), 0, 1}}}},
		"bad ranges":       {Units: []dataUnit{{ID: 2, Files: []int{1, 1}, Ranges: []int64{int64(DefaultChunkSize), 5, 1}}}},
	} {
		if err := sender().pull(request(r)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	p := sender()
	var units []dataUnit
	for i := range 4*pipelineWindowUnits + 1 {
		units = append(units, dataUnit{ID: uint32(i + 2), Files: []int{0, 1}})
	}
	if err := p.pull(request(pullRequest{Units: units})); err == nil {
		t.Error("accepted any number of units")
	}
	early := sender()
	early.start(&dataUnit{ID: 1, Files: []int{0, 4}}, nil)
	if err := early.pull(request(pullRequest{Units: []dataUnit{{ID: 2, Files: []int{0, 1}}}})); err == nil {
		t.Error("accepted a request without an answer to the first unit")
	}
}

// TestPipelineWindow: the receiver asks ahead, but not for more than it can
// take in, and for more as soon as there is room.
func TestPipelineWindow(t *testing.T) {
	files := make(map[string][]byte)
	for i := range 400 {
		files[fmt.Sprintf("f%03d", i)] = pipelineBytes(uint64(i), 200000)
	}
	peer := newPipelinePeer(t, files)
	if err := peer.p.offer(nil); err != nil {
		t.Fatal(err)
	}
	asked, arrived, requests := int64(0), int64(0), 0
	var queue []dataUnit
	for {
		done, err := peer.wait()
		if err != nil {
			t.Fatal(err)
		}
		if done {
			break
		}
		for len(peer.sent) > 0 || len(queue) == 0 {
			request := peer.pull()
			requests++
			for _, unit := range request.Units {
				queue = append(queue, unit)
				for _, chunk := range peer.chunks(unit) {
					asked += int64(len(chunk.data))
				}
			}
		}
		if ahead := asked - arrived; ahead > pipelineWindowBytes+maxPackBytes {
			t.Fatalf("asked for %d bytes ahead", ahead)
		}
		for _, chunk := range peer.chunks(queue[0]) {
			if err := peer.deliver(chunk); err != nil {
				t.Fatal(err)
			}
			arrived += int64(len(chunk.data))
		}
		queue = queue[1:]
	}
	peer.compare(files)
	if requests < 2 {
		t.Fatalf("%d requests for %d bytes", requests, asked)
	}
}
