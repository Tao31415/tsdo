// Package persist provides file checks shared by local append-only stores.
package persist

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
)

var ErrChanged = errors.New("persistent file changed or is not regular")

// ReadRegular rejects links (including dangling ones) and checks the opened
// file against the directory entry both before and after reading it.
func ReadRegular(path string, limit int64) ([]byte, os.FileInfo, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, nil, err
	}
	if !info.Mode().IsRegular() || limit > 0 && info.Size() > limit {
		return nil, nil, ErrChanged
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !Unchanged(info, opened) {
		return nil, nil, ErrChanged
	}
	b, err := io.ReadAll(io.LimitReader(f, info.Size()+1))
	if err != nil {
		return nil, nil, err
	}
	after, err := os.Lstat(path)
	if err != nil || !Unchanged(info, after) || int64(len(b)) != info.Size() {
		return nil, nil, ErrChanged
	}
	return b, info, nil
}

func Unchanged(a, b os.FileInfo) bool {
	return a != nil && b != nil && os.SameFile(a, b) && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}

// SyncDir follows the same platform convention as the membership store.
func SyncDir(dir string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	f, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}

// Publish writes and closes a private file before publishing its name.
// The create-only path must never replace a concurrent creator's identity.
func Publish(path string, data []byte, replace, durable bool) error {
	return publish(path, data, replace, durable, nil)
}

// PublishIdentified binds the new name to the file we wrote. Taking its
// identity only after publication could adopt a concurrent replacement.
func PublishIdentified(path string, data []byte) (string, error) {
	var id string
	if err := publish(path, data, false, true, &id); err != nil {
		return "", err
	}
	return id, nil
}

func publish(path string, data []byte, replace, durable bool, id *string) error {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".tsdo-write-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err == nil && durable {
		err = f.Sync()
	}
	if err == nil && id != nil {
		*id, err = fileIdentity(f)
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if replace {
		err = os.Rename(f.Name(), path)
	} else {
		err = os.Link(f.Name(), path)
	}
	if err != nil || !durable {
		return err
	}
	if err := SyncDir(dir); err != nil {
		return err
	}
	if id != nil {
		if got, err := Identity(path); err != nil || got != *id {
			return ErrChanged
		}
	}
	return nil
}

// Append publishes no in-memory result until the entire write, requested
// sync, close and file identity checks have succeeded. A nil prior requires
// exclusive creation. The caller owns the directory writer lease.
func Append(path string, prior os.FileInfo, data []byte, durable bool) (os.FileInfo, error) {
	flags := os.O_WRONLY | os.O_APPEND
	var size int64
	if prior == nil {
		flags |= os.O_CREATE | os.O_EXCL
	} else {
		cur, err := os.Lstat(path)
		if err != nil || !Unchanged(prior, cur) {
			return nil, ErrChanged
		}
		size = prior.Size()
	}
	f, err := os.OpenFile(path, flags, 0600)
	if err != nil {
		return nil, err
	}
	opened, err := f.Stat()
	if err != nil || !opened.Mode().IsRegular() || prior != nil && !Unchanged(prior, opened) {
		f.Close()
		return nil, ErrChanged
	}
	_, err = f.Write(data)
	if err == nil && durable {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return nil, err
	}
	if closeErr != nil {
		return nil, closeErr
	}
	if prior == nil && durable {
		if err = SyncDir(filepath.Dir(path)); err != nil {
			return nil, err
		}
	}
	after, err := os.Lstat(path)
	if err != nil || !os.SameFile(opened, after) || after.Size() != size+int64(len(data)) {
		return nil, ErrChanged
	}
	return after, nil
}
