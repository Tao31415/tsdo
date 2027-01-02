package persist

import (
	"fmt"
	"os"

	"golang.org/x/sys/windows"
)

func Identity(path string) (string, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return "", ErrChanged
	}
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		// The entry existed at Lstat. Losing it now is a change, not
		// evidence that an optional lock never existed.
		return "", ErrChanged
	}
	if err != nil {
		return "", err
	}
	defer f.Close()
	return fileIdentity(f)
}

func fileIdentity(f *os.File) (string, error) {
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(windows.Handle(f.Fd()), &info); err != nil {
		return "", err
	}
	return fmt.Sprintf("%d/%d/%d", info.VolumeSerialNumber, info.FileIndexHigh, info.FileIndexLow), nil
}
