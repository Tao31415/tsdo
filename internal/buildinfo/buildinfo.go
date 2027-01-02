// Package buildinfo holds release metadata injected at build time with
// a single linker-injected release descriptor.
package buildinfo

import (
	"fmt"
	"runtime"

	"tsdo/internal/candidate"
)

var (
	Descriptor string
	Version    = "dev"
	Commit     = "none"
	Date       = "unknown"
	Repo       = "Tao31415/tsdo"
)

// Short is a one-line description of the current build.
func Short() string {
	return fmt.Sprintf("tsdo %s (commit %s, built %s, %s/%s)",
		Version, Commit, Date, runtime.GOOS, runtime.GOARCH)
}

func init() {
	if d, err := candidate.Decode(Descriptor); err == nil && d.Asset == candidate.AssetName() {
		Version, Commit = d.Tag, d.Commit
	}
}
