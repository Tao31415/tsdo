// Package buildinfo holds release metadata injected at build time with
// -ldflags "-X tsdo/internal/buildinfo.Version=...".
package buildinfo

import (
	"fmt"
	"runtime"
)

var (
	Version = "0.1.0"
	Commit  = "none"
	Date    = "unknown"
	Repo    = "Tao31415/tsdo"
)

// Short is a one-line description of the current build.
func Short() string {
	return fmt.Sprintf("tsdo %s (commit %s, built %s, %s/%s)",
		Version, Commit, Date, runtime.GOOS, runtime.GOARCH)
}
