package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStartCPUProfileWritesAProfile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cpu.pprof")
	stop := startCPUProfile(path)
	sum := 0
	for i := 0; i < 1_000_000; i++ {
		sum += i
	}
	_ = sum
	stop()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("profile not written: %v", err)
	}
	if info.Size() == 0 {
		t.Fatal("profile is empty")
	}
}

func TestStartCPUProfileIsInertWithoutPath(t *testing.T) {
	stop := startCPUProfile("")
	stop()
}
