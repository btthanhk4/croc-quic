//go:build linux

package croc

import (
	"fmt"
	"os"
	"syscall"
	"testing"
)

// TestPipelineManyFolders: a pack may go to more folders than the process may
// have files open.
func TestPipelineManyFolders(t *testing.T) {
	open, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		t.Skip(err)
	}
	var old syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_NOFILE, &old); err != nil {
		t.Fatal(err)
	}
	limit := old
	limit.Cur = uint64(len(open) + 150)
	files := make(map[string][]byte)
	for i := range 600 {
		files[fmt.Sprintf("set/%03d/a.txt", i)] = fmt.Appendf(nil, "file %d", i)
		files[fmt.Sprintf("set/%03d/empty", i)] = nil
	}
	if err := syscall.Setrlimit(syscall.RLIMIT_NOFILE, &limit); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = syscall.Setrlimit(syscall.RLIMIT_NOFILE, &old) })
	result := runPipelineCase(t, pipelineCase{files: files})
	if result.sendErr != nil || result.recvErr != nil {
		t.Fatalf("send: %v; receive: %v", result.sendErr, result.recvErr)
	}
	comparePipelineTrees(t, withFolders(files), readPipelineTree(t, result.dir))
}
