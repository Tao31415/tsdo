//go:build !windows

package update

import "os"

// swapBinary atomically replaces dest on Unix, where an open executable can
// be unlinked.
func swapBinary(dest, tmp string) error {
	return os.Rename(tmp, dest)
}
