package update

import (
	"os"
	"runtime"

	"tsdo/internal/persist"
)

// Capture the executable before any selection, download or confirmation.
// A path and embedded release descriptor cannot distinguish an identical
// replacement from the file whose process is already running.
var processPath, processFile = initialProgram()

func initialProgram() (string, os.FileInfo) {
	path, err := os.Executable()
	if err != nil {
		return "", nil
	}
	fi, err := os.Lstat(path)
	if err != nil || !fi.Mode().IsRegular() {
		return "", nil
	}
	if runtime.GOOS == "linux" {
		image, err := os.Stat("/proc/self/exe")
		if err != nil || !os.SameFile(fi, image) {
			return "", nil
		}
	}
	return path, fi
}

func RunningPath() (string, error) {
	path, err := os.Executable()
	if err != nil || path != processPath || !(Options{executable: processFile}).sameProgram(path) {
		return "", problem("record")
	}
	return path, nil
}

func (o Options) sameProgram(path string) bool {
	now, err := os.Lstat(path)
	return err == nil && persist.Unchanged(o.executable, now)
}
