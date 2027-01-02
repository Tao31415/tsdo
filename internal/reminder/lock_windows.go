package reminder

import (
	"golang.org/x/sys/windows"
	"os"
)

func exclusive(f *os.File) error {
	return windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK, 0, 1, 0, &windows.Overlapped{})
}
func private(fi os.FileInfo) bool { return fi.Mode()&os.ModeSymlink == 0 }
