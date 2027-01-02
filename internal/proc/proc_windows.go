//go:build windows

package proc

import (
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

const (
	createNewProcessGroup = 0x00000200
	detachedProcess       = 0x00000008
	createNoWindow        = 0x08000000
)

// setDetach makes the child survive the parent console/window closing and
// run without spawning a visible console window.
func setDetach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNewProcessGroup | detachedProcess | createNoWindow,
	}
}

func tryLock(f *os.File, exclusive bool) error {
	flags := uint32(windows.LOCKFILE_FAIL_IMMEDIATELY)
	if exclusive {
		flags |= windows.LOCKFILE_EXCLUSIVE_LOCK
	}
	// Windows byte-range locks also prevent reads. Lock beyond the ID.
	err := windows.LockFileEx(windows.Handle(f.Fd()), flags, 0, 1, 0, &windows.Overlapped{Offset: 64})
	if err == windows.ERROR_LOCK_VIOLATION {
		return errBusy
	}
	return err
}

const connectionRefused = windows.WSAECONNREFUSED

// Junctions and other reparse points can redirect traversal even when the
// directory bit is set.
func localEntry(_ os.FileInfo, entry os.FileInfo) bool {
	data, ok := entry.Sys().(*syscall.Win32FileAttributeData)
	return ok && data.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT == 0
}
