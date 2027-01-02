package update

import "os"

// Never overwrite an unrelated .old file. Keep the original in this
// transaction's unique slot if Windows still has an open image handle.
func swapBinary(dest, tmp string) error {
	old := tmp + ".previous"
	if _, err := os.Lstat(old); !os.IsNotExist(err) {
		return os.ErrExist
	}
	if err := os.Rename(dest, old); err != nil {
		return err
	}
	if err := os.Rename(tmp, dest); err != nil {
		// Preserve both the old image and the pending record. A different
		// program that appeared at dest is never overwritten for rollback.
		if _, e := os.Lstat(dest); os.IsNotExist(e) {
			_ = os.Rename(old, dest)
		}
		return err
	}
	_ = os.Remove(old)
	return nil
}
