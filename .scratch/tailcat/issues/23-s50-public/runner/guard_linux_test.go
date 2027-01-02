//go:build s50public && linux && amd64

package e2e_test

import (
	"golang.org/x/sys/unix"
	"os"
	"path/filepath"
	"testing"
)

// Control the watcher with one real read, drain that event, then require
// no file open, access or modification in either test login directory.
func guardLogin(t *testing.T, path string) func() {
	t.Helper()
	fd, e := unix.InotifyInit1(unix.IN_CLOEXEC | unix.IN_NONBLOCK)
	s50Require(t, e == nil, "create login watch")
	t.Cleanup(func() { _ = unix.Close(fd) })
	_, e = unix.InotifyAddWatch(fd, filepath.Dir(path), unix.IN_OPEN|unix.IN_ACCESS|unix.IN_ATTRIB|unix.IN_MODIFY|unix.IN_CREATE|unix.IN_DELETE|unix.IN_MOVE|unix.IN_DELETE_SELF|unix.IN_MOVE_SELF)
	s50Require(t, e == nil, "watch login directory")
	_, e = os.ReadFile(path)
	s50Require(t, e == nil, "read positive control")
	var buf [8192]byte
	n, e := unix.Read(fd, buf[:])
	s50Require(t, e == nil && n > 0, "login watcher missed read")
	return func() {
		_, e := unix.Read(fd, buf[:])
		s50Require(t, e == unix.EAGAIN, "unexpected login directory event")
	}
}
