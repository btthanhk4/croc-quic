//go:build !windows

package croc

import (
	"os"
	"time"
)

// setFileTimes would set the modification time through the open file. Here that
// has to go by name (os.Root.Chtimes), which costs one system call: futimes
// takes microseconds only.
func setFileTimes(*os.File, time.Time) (done bool, err error) { return false, nil }

// needsChmod tells whether a file that croc has just created still needs its
// permissions set. The umask has changed those given to open.
func needsChmod(os.FileMode) bool { return true }
