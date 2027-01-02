package apiclient

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadUTF8FilePreservesBytesAndRejectsInvalidUTF8(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "notes.txt")
	want := "\ufefffirst\r\nsecond\n"
	if err := os.WriteFile(path, []byte(want), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := ReadUTF8File(path)
	if err != nil || got != want {
		t.Fatalf("got %q, err=%v, want %q", got, err, want)
	}
	bad := filepath.Join(dir, "bad.txt")
	if err := os.WriteFile(bad, []byte{0xff, 0xfe}, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadUTF8File(bad); err == nil {
		t.Fatal("invalid UTF-8 was accepted")
	}
}
