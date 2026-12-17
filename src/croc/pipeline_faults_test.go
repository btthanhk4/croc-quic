package croc

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/schollz/croc/v11/src/utils"
	"golang.org/x/text/unicode/norm"
)

// What the pipeline leaves behind when a transfer goes wrong, and file names and
// folders that are out of the ordinary.

// receivedMore waits until the receiver has more than n bytes of file data.
func receivedMore(r *Client, n int64) bool {
	return waitForReconnectCondition(20*time.Second, func() bool {
		r.receiveMutex.Lock()
		defer r.receiveMutex.Unlock()
		return r.TotalSent > n
	})
}

func reconnected(c *Client) bool { return c.Options.RoomName != c.baseRoomName }

// TestPipelineCancelledOverwrite: a transfer that is cancelled near its start
// leaves the files alone that it was going to overwrite later. Only those whose
// data was arriving are lost.
func TestPipelineCancelledOverwrite(t *testing.T) {
	const size = 1_200_000
	for _, delta := range []int{100_000, -100_000} {
		t.Run(fmt.Sprintf("%+d bytes", delta), func(t *testing.T) {
			files, existing := map[string][]byte{}, map[string][]byte{}
			for i := range 40 {
				name := fmt.Sprintf("set/photo%02d.jpg", i)
				files[name] = pipelineBytes(uint64(i), size)
				existing[name] = pipelineBytes(uint64(1000+i), size+delta)
			}
			result := runPipelineCase(t, pipelineCase{
				files: files, existing: existing,
				sender:   Options{NoCompress: true, ThrottleUpload: "1M"},
				receiver: Options{Overwrite: true},
				during: func(s, r *Client) {
					receivedMore(r, 100_000)
					time.Sleep(200 * time.Millisecond)
					r.stop.Cancel()
				},
			})
			damaged := 0
			for name, got := range readPipelineTree(t, result.dir) {
				if !strings.HasSuffix(name, "/") && !bytes.Equal(got, existing[name]) && !bytes.Equal(got, files[name]) {
					damaged++
				}
			}
			if streams := result.sender.dataStreamCount(); damaged > streams {
				t.Errorf("%d files are neither the old nor the new ones; %d streams were sending", damaged, streams)
			}
		})
	}
}

// TestPipelineAcceptedOverwriteAsksOnce: a file of another size that the user
// has agreed to overwrite is not asked about again after a reconnect, whether
// its turn had come or not.
func TestPipelineAcceptedOverwriteAsksOnce(t *testing.T) {
	files, existing := map[string][]byte{}, map[string][]byte{}
	for i, size := range []int{3 << 20, 3 << 20, 300_000, 3 << 20} {
		name := fmt.Sprintf("set/f%d.bin", i)
		files[name] = pipelineBytes(uint64(i), size)
		existing[name] = pipelineBytes(uint64(100+i), size+50_000)
	}
	result := runPipelineCase(t, pipelineCase{
		files: files, existing: existing,
		sender: Options{NoCompress: true, ThrottleUpload: "6M"},
		during: func(s, r *Client) {
			if receivedMore(r, 1<<20) {
				r.connection(1).Close()
			}
		},
	})
	if result.sendErr != nil || result.recvErr != nil {
		t.Fatalf("send: %v; receive: %v", result.sendErr, result.recvErr)
	}
	comparePipelineTrees(t, withFolders(files), readPipelineTree(t, result.dir))
	if !reconnected(result.receiver) {
		t.Fatal("no reconnect")
	}
	if asked := slices.Compact(slices.Clone(result.overwrite)); len(asked) != len(result.overwrite) {
		t.Errorf("asked more than once: %v", result.overwrite)
	}
}

// TestPipelineRenameAfterReconnect: empty files and links that have gone next to
// the user's own files of the same name do not replace those after a reconnect.
func TestPipelineRenameAfterReconnect(t *testing.T) {
	files := map[string][]byte{"set/z-empty": {}}
	for i := range 9 {
		files[fmt.Sprintf("set/a%d.bin", i)] = pipelineBytes(uint64(i), 3<<20)
	}
	existing := map[string][]byte{"set/z-empty": []byte("my own notes"), "set/zlink": []byte("my own file")}
	result := runPipelineCase(t, pipelineCase{
		files: files, existing: existing, links: map[string]string{"set/zlink": "a0.bin"},
		sender:   Options{NoCompress: true, ThrottleUpload: "8M"},
		receiver: Options{Rename: true},
		tweak: func(s, r *Client) {
			// The first list comes without hashes, the second one with them.
			s.stop.hash = func(name, algorithm string, _ ...bool) ([]byte, error) {
				time.Sleep(1500 * time.Millisecond)
				return utils.HashFile(name, algorithm)
			}
		},
		during: func(s, r *Client) {
			_ = s.waitForFilesReady(context.Background())
			there := waitForReconnectCondition(20*time.Second, func() bool {
				_, err := os.Lstat(filepath.Join(r.Options.OutDir, "set", "zlink (1)"))
				_, err2 := os.Lstat(filepath.Join(r.Options.OutDir, "set", "z-empty (1)"))
				return err == nil && err2 == nil
			})
			if there && receivedMore(r, 1<<20) {
				r.connection(1).Close()
			}
		},
	})
	if result.sendErr != nil || result.recvErr != nil {
		t.Fatalf("send: %v; receive: %v", result.sendErr, result.recvErr)
	}
	if !reconnected(result.receiver) {
		t.Fatal("no reconnect")
	}
	want := map[string][]byte{"set/z-empty (1)": {}, "set/zlink (1)": files["set/a0.bin"]}
	for name, data := range files {
		want[name] = data
	}
	for name, data := range existing {
		want[name] = data
	}
	comparePipelineTrees(t, withFolders(want), readPipelineTree(t, result.dir))
}

// TestPipelineDecomposedNames: macOS gives names with combining marks. croc
// writes them composed, and finds them again when they are sent once more.
func TestPipelineDecomposedNames(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("the file system does not tell the forms apart")
	}
	name := "Khóa luận/Trần Thị Bình.txt"
	if norm.NFD.String(name) == name || norm.NFC.String(name) != name {
		t.Fatal("wrong test data")
	}
	files := map[string][]byte{name: []byte("one"), "Khóa luận/lớn.bin": pipelineBytes(1, 2<<20)}
	sent := map[string][]byte{}
	for name, data := range files {
		sent[norm.NFD.String(name)] = data
	}
	for what, existing := range map[string]map[string][]byte{
		"new":       nil,
		"unchanged": files,
		"changed":   {name: []byte("older"), "Khóa luận/lớn.bin": pipelineBytes(2, 2<<20)},
	} {
		t.Run(what, func(t *testing.T) {
			result := runPipelineCase(t, pipelineCase{files: sent, existing: existing, receiver: Options{Overwrite: true}})
			if result.sendErr != nil || result.recvErr != nil {
				t.Fatalf("send: %v; receive: %v", result.sendErr, result.recvErr)
			}
			comparePipelineTrees(t, withFolders(files), readPipelineTree(t, result.dir))
		})
	}
}

// TestPipelineSaysWhy: the peer learns why a transfer ends from croc's message,
// although its data streams are aborted at the same time.
func TestPipelineSaysWhy(t *testing.T) {
	for run := range 8 {
		result := runPipelineCase(t, pipelineCase{
			files:  map[string][]byte{"a.bin": pipelineBytes(uint64(run), 20<<20)},
			sender: Options{NoCompress: true},
			tweak: func(s, r *Client) {
				r.Options.NoPrompt = false
				r.Options.Prompt = func(_ context.Context, q Question) (bool, error) { return false, nil }
			},
		})
		if result.recvErr == nil || !strings.Contains(result.recvErr.Error(), "refused files") {
			t.Fatalf("receive: %v", result.recvErr)
		}
		if result.sendErr == nil || !strings.Contains(result.sendErr.Error(), "refusing files") {
			t.Fatalf("run %d: the sender is told %v", run, result.sendErr)
		}
	}
}

// TestSenderDeclines: a sender that is asked with --ask and answers no tells
// the receiver so. The receiver must not take the end of the data streams for a
// lost connection and wait for the sender to come back.
func TestSenderDeclines(t *testing.T) {
	for run := range 20 {
		result := runPipelineCase(t, pipelineCase{
			files:  map[string][]byte{"a.txt": pipelineBytes(uint64(run), 5000)},
			sender: Options{Ask: true},
			tweak: func(s, r *Client) {
				s.Options.Prompt = func(_ context.Context, q Question) (bool, error) { return q.Kind != QuestionSend, nil }
			},
		})
		if result.recvErr == nil || !strings.Contains(result.recvErr.Error(), "refusing files") || reconnected(result.receiver) {
			t.Fatalf("run %d: the receiver is told %v", run, result.recvErr)
		}
	}
}

// captureStdout runs f while os.Stdout is a file and returns what was written.
func captureStdout(t *testing.T, f func()) []byte {
	t.Helper()
	name := filepath.Join(t.TempDir(), "stdout")
	out, err := os.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	old := os.Stdout
	os.Stdout = out
	defer func() { os.Stdout = old }()
	f()
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// TestPipelineStdoutReconnects: with --stdout, each file comes out once and
// nothing stays on the disk, wherever the connection is lost.
func TestPipelineStdoutReconnects(t *testing.T) {
	files := map[string][]byte{"a.bin": pipelineBytes(1, 1<<20), "b.bin": pipelineBytes(2, 1<<20), "c.bin": pipelineBytes(3, 1<<19)}
	want := slices.Concat(files["a.bin"], files["b.bin"], files["c.bin"])
	again := 0
	for _, at := range []int64{1 << 18, 1<<20 - 1, 3 << 19, 2<<20 + 5, 5<<19 - 1} {
		for stream := range 2 {
			var result pipelineResult
			got := captureStdout(t, func() {
				result = runPipelineCase(t, pipelineCase{
					files:    files,
					sender:   Options{NoCompress: true, ThrottleUpload: "1M"},
					receiver: Options{Stdout: true, Overwrite: true},
					during: func(s, r *Client) {
						if receivedMore(r, at) {
							r.connection(stream).Close()
						}
					},
				})
			})
			if reconnected(result.receiver) {
				again++
			}
			if result.recvErr != nil {
				t.Errorf("stream %d lost at %d: send: %v; receive: %v", stream, at, result.sendErr, result.recvErr)
			} else if !bytes.Equal(got, want) {
				t.Errorf("stream %d lost at %d: %d bytes came out, %d were sent", stream, at, len(got), len(want))
			}
			comparePipelineTrees(t, nil, readPipelineTree(t, result.dir))
		}
	}
	if again == 0 {
		t.Error("no reconnect in any run")
	}
}

// TestPipelineStdoutCancelled: what had arrived of a file for --stdout goes when
// the transfer is cancelled, and the user's own file of that name stays.
func TestPipelineStdoutCancelled(t *testing.T) {
	user, cancel := context.WithCancel(context.Background())
	defer cancel()
	result := runPipelineCase(t, pipelineCase{
		files:    map[string][]byte{"a.bin": pipelineBytes(1, 6<<20)},
		existing: map[string][]byte{"mine.bin": []byte("mine")},
		sender:   Options{NoCompress: true, ThrottleUpload: "2M"},
		receiver: Options{Stdout: true, Overwrite: true},
		tweak:    func(s, r *Client) { s.quic.CancelWith(user) },
		during: func(s, r *Client) {
			receivedMore(r, 2<<20)
			cancel()
			s.stop.Cancel()
		},
	})
	if result.recvErr == nil {
		t.Error("the receiver reports success")
	}
	comparePipelineTrees(t, map[string][]byte{"mine.bin": []byte("mine")}, readPipelineTree(t, result.dir))
}
