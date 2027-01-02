//go:build s50public && windows && amd64

package e2e_test

import (
	"errors"
	"syscall"
	"testing"

	"golang.org/x/sys/windows"
)

// Retain a non-inheritable handle with no sharing, including across
// conversion and restart. Check that a second read is actually refused.
func guardLogin(t *testing.T, path string) func() {
	t.Helper()
	p, e := windows.UTF16PtrFromString(path)
	s50Require(t, e == nil, "marker path")
	h, e := windows.CreateFile(p, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	s50Require(t, e == nil, "exclusive login marker")
	active := true
	t.Cleanup(func() {
		if active {
			_ = windows.CloseHandle(h)
		}
	})
	denied := func() {
		other, err := windows.CreateFile(p, windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
		if err == nil {
			_ = windows.CloseHandle(other)
			t.Fatal("exclusive marker read succeeded")
		}
		var code syscall.Errno
		if !errors.As(err, &code) || code != windows.ERROR_SHARING_VIOLATION {
			t.Fatalf("unexpected marker failure code %d", code)
		}
		t.Logf("exclusive login marker denied code %d", code)
	}
	denied()
	return func() {
		denied()
		s50Require(t, windows.CloseHandle(h) == nil, "release test marker")
		active = false
	}
}
