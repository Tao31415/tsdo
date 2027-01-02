//go:build !windows

package persist

import (
	"fmt"
	"os"
	"syscall"
)

// Identity is stable across renames on the same filesystem.
func Identity(path string) (string, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	return entryIdentity(fi)
}

func fileIdentity(f *os.File) (string, error) {
	fi, err := f.Stat()
	if err != nil {
		return "", err
	}
	return entryIdentity(fi)
}

func entryIdentity(fi os.FileInfo) (string, error) {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok || fi.Mode()&os.ModeSymlink != 0 {
		return "", ErrChanged
	}
	return fmt.Sprintf("%d/%d", st.Dev, st.Ino), nil
}
