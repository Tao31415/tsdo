package persist

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"os"
	"path/filepath"
)

// Record files are local, canonical and self-checking. A checksum detects
// corruption. It does not establish ownership, which callers check separately.
type record[T any] struct {
	Data T
	Sum  string
}

func Encode[T any](v T) ([]byte, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(b)
	return json.Marshal(record[T]{v, hex.EncodeToString(sum[:])})
}

func Decode[T any](b []byte) (T, error) {
	var r record[T]
	var zero T
	if jsonv2.Unmarshal(b, &r, jsonv2.RejectUnknownMembers(true)) != nil {
		return zero, ErrChanged
	}
	canonical, err := Encode(r.Data)
	if err != nil || !bytes.Equal(b, canonical) {
		return zero, ErrChanged
	}
	return r.Data, nil
}

func ReadRecord[T any](path string) (T, error) {
	b, _, err := ReadRegular(path, 16<<20)
	if err != nil {
		var zero T
		return zero, err
	}
	return Decode[T](b)
}

func WriteRecord[T any](path string, v T, replace bool) error {
	data, err := Encode(v)
	if err != nil {
		return err
	}
	if err = Publish(path, data, replace, true); err != nil {
		return err
	}
	b, _, err := ReadRegular(path, 16<<20)
	if err != nil || !bytes.Equal(b, data) {
		return ErrChanged
	}
	return nil
}

// A prepared directory becomes authoritative in one rename. Never remove a
// published directory on a later sync error: its state may already be durable.
func PublishDir(path string, prepare func(string) error) error {
	root := filepath.Dir(path)
	dir, err := os.MkdirTemp(root, ".tsdo-prepare-*")
	if err != nil {
		return err
	}
	defer func() {
		if dir != "" {
			os.RemoveAll(dir)
		}
	}()
	if err = prepare(dir); err != nil {
		return err
	}
	if err = SyncDir(dir); err != nil {
		return err
	}
	if _, err = os.Lstat(path); !os.IsNotExist(err) {
		return ErrChanged
	}
	if err = os.Rename(dir, path); err != nil {
		return err
	}
	dir = ""
	return SyncDir(root)
}
