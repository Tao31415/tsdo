package proc

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestSpawnRechecksProgramAfterLogOpen(t *testing.T) {
	dir := t.TempDir()
	changed := errors.New("program changed")
	checked := false
	err := spawn(dir, []string{"server"}, func() (string, error) {
		if _, err := os.Stat(filepath.Join(dir, "logs", "server.log")); err != nil {
			t.Fatal("checked before log setup")
		}
		checked = true
		return "", changed
	})
	if !checked || !errors.Is(err, changed) {
		t.Fatal("spawn ignored program change")
	}
}
