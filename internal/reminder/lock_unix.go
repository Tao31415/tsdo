//go:build !windows

package reminder

import (
	"os"
	"syscall"
)

func exclusive(f *os.File) error { return syscall.Flock(int(f.Fd()), syscall.LOCK_EX) }
func private(fi os.FileInfo) bool {
	stat, ok := fi.Sys().(*syscall.Stat_t)
	return ok && int(stat.Uid) == os.Geteuid() && fi.Mode().Perm()&0077 == 0
}
