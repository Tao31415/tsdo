//go:build windows

package update

import "os"

// swapBinary replaces dest on Windows, where a running executable cannot be
// deleted but can be renamed. The old binary becomes dest+".old".
func swapBinary(dest, tmp string) error {
	old := dest + ".old"
	_ = os.Remove(old) // leftover from a previous update
	if err := os.Rename(dest, old); err != nil {
		return err
	}
	if err := os.Rename(tmp, dest); err != nil {
		_ = os.Rename(old, dest) // rollback
		return err
	}
	_ = os.Remove(old) // best effort; may still be in use by this process
	return nil
}
