package croc

import (
	"os"
	"time"

	"golang.org/x/sys/windows"
)

// setFileTimes sets the modification time through the open file. By name,
// Windows opens the file once more, and a virus scanner may inspect every
// file that is opened after it was written, which takes milliseconds.
func setFileTimes(f *os.File, modified time.Time) (done bool, err error) {
	t := windows.NsecToFiletime(modified.UnixNano())
	return true, windows.SetFileTime(windows.Handle(f.Fd()), nil, &t, &t)
}

// needsChmod tells whether a file that croc has just created still needs its
// permissions set: Windows only has the read-only attribute.
func needsChmod(mode os.FileMode) bool { return mode&0o200 == 0 }
