//go:build !windows

package proc

import (
	"os"
	"os/exec"
	"syscall"
)

func setDetach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}

func tryLock(f *os.File, exclusive bool) error {
	mode := syscall.LOCK_SH
	if exclusive {
		mode = syscall.LOCK_EX
	}
	err := syscall.Flock(int(f.Fd()), mode|syscall.LOCK_NB)
	if err == syscall.EWOULDBLOCK {
		return errBusy
	}
	return err
}

const connectionRefused = syscall.ECONNREFUSED

// Reject mount points, hard-linked files and links before opening entries.
func localEntry(root, entry os.FileInfo) bool {
	a, ok := root.Sys().(*syscall.Stat_t)
	b, valid := entry.Sys().(*syscall.Stat_t)
	return ok && valid && a.Dev == b.Dev && (entry.IsDir() || b.Nlink == 1) && entry.Mode()&os.ModeSymlink == 0
}
