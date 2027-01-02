// Package candidate defines the offline contract shared by the builder,
// installer and updater. The executable is never run to inspect a candidate.
package candidate

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"debug/buildinfo"
	"encoding/hex"
	"errors"
	"regexp"
	"runtime"
	"slices"
	"strings"
)

var (
	ErrPackage = errors.New("invalid release package")
	version    = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-rc\.[1-9][0-9]*)?$`)
	commit     = regexp.MustCompile(`^[0-9a-f]{40}$`)
	repo       = regexp.MustCompile(`^[a-zA-Z0-9_-][a-zA-Z0-9_.-]*/[a-zA-Z0-9_-][a-zA-Z0-9_.-]*$`)
)

var Programs = []string{"tsdo-linux-x86_64", "tsdo-macos-arm64", "tsdo-windows-x86_64.exe"}

const Checksums = "checksums.txt"

func Files() []string          { return append(slices.Clone(Programs), Checksums) }
func Repository(s string) bool { return repo.MatchString(s) }
func Known(s string) bool      { return version.MatchString("v" + strings.TrimPrefix(s, "v")) }
func Target(s string) bool     { return version.MatchString(s) && Compare(s, "v0.2.0-rc.1") >= 0 }
func RC(s string) bool         { return strings.Contains(s, "-rc.") }

// Digits are compared by length and then lexically. Never narrow a release
// component to a machine-sized integer. Syntax is checked before selection.
func Compare(a, b string) int {
	split := func(s string) []string { return strings.Split(strings.TrimPrefix(s, "v"), ".") }
	x, y := split(a), split(b)
	for i := 0; i < min(len(x), len(y)); i++ {
		digits := func(p string) (string, string) {
			n := 0
			for n < len(p) && p[n] >= '0' && p[n] <= '9' {
				n++
			}
			return strings.TrimLeft(p[:n], "0"), p[n:]
		}
		m, u := digits(x[i])
		n, v := digits(y[i])
		if c := cmp.Compare(len(m), len(n)); c != 0 {
			return c
		}
		if c := strings.Compare(m, n); c != 0 {
			return c
		}
		if u != v {
			if u == "" {
				return 1
			}
			if v == "" {
				return -1
			}
			return strings.Compare(u, v)
		}
	}
	return cmp.Compare(len(x), len(y))
}

func Sum(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

func Manifest(b []byte) (map[string]string, error) {
	sums := map[string]string{}
	lines := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	if len(lines) != len(Programs) {
		return nil, ErrPackage
	}
	for _, line := range lines {
		fields := strings.Fields(line)
		if len(fields) != 2 || len(fields[0]) != 64 {
			return nil, ErrPackage
		}
		name := strings.TrimPrefix(fields[1], "*")
		if _, err := hex.DecodeString(fields[0]); err != nil || !slices.Contains(Programs, name) || sums[name] != "" {
			return nil, ErrPackage
		}
		sums[name] = strings.ToLower(fields[0])
	}
	return sums, nil
}

// The sole version and commit source for a release build is this linked
// string. No trailer is appended to a signed macOS binary.
const (
	Prefix       = "TSDO-RELEASE-V1["
	Suffix       = "]END-TSDO-RELEASE"
	Capabilities = "identity1,identity2,control1,history1,maintenance1,conversion1,generations1"
)

type Descriptor struct {
	Tag, Asset, Commit, Capabilities string
}

func (d Descriptor) Encode() string {
	kind := "stable"
	if RC(d.Tag) {
		kind = "rc"
	}
	return Prefix + strings.Join([]string{d.Tag, d.Asset, kind, "full", d.Commit, d.Capabilities}, "|") + Suffix
}

func Decode(s string) (Descriptor, error) {
	x := strings.Split(strings.TrimSuffix(strings.TrimPrefix(s, Prefix), Suffix), "|")
	if len(x) != 6 {
		return Descriptor{}, ErrPackage
	}
	d := Descriptor{x[0], x[1], x[4], x[5]}
	if !Target(d.Tag) || !slices.Contains(Programs, d.Asset) || !commit.MatchString(d.Commit) || d.Encode() != s || !d.Supports(Capabilities) {
		return Descriptor{}, ErrPackage
	}
	return d, nil
}

// Capabilities are explicit format identifiers, never a semantic-version
// guess. A successor must understand every declared predecessor format.
func (d Descriptor) Supports(required string) bool {
	names := strings.Split(d.Capabilities, ",")
	seen := map[string]bool{}
	for _, name := range names {
		if name == "" || seen[name] || strings.Trim(name, "abcdefghijklmnopqrstuvwxyz0123456789-") != "" {
			return false
		}
		seen[name] = true
	}
	for _, name := range strings.Split(required, ",") {
		if !seen[name] {
			return false
		}
	}
	return true
}

func Inspect(data []byte, tag, asset string) (Descriptor, error) {
	// Include the leading 'v' when finding descriptors, so inspection
	// constants in the updater itself cannot be taken for declarations.
	var found Descriptor
	for {
		i := bytes.Index(data, []byte(Prefix))
		if i < 0 {
			break
		}
		data = data[i+len(Prefix):]
		if len(data) < 2 || data[0] != 'v' || data[1] < '0' || data[1] > '9' {
			continue
		}
		n := bytes.Index(data[:min(len(data), 1024)], []byte(Suffix))
		if n < 0 || found.Tag != "" {
			return Descriptor{}, ErrPackage
		}
		d, err := Decode(Prefix + string(data[:n]) + Suffix)
		if err != nil || d.Tag != tag || d.Asset != asset {
			return Descriptor{}, ErrPackage
		}
		found = d
	}
	if found.Tag == "" {
		return Descriptor{}, ErrPackage
	}
	return found, nil
}

func AssetName() string {
	return platform(runtime.GOOS, runtime.GOARCH)
}

func platform(goos, goarch string) string {
	if goos == "darwin" {
		goos = "macos"
	}
	if goarch == "amd64" {
		goarch = "x86_64"
	}
	name := "tsdo-" + goos + "-" + goarch
	if goos == "windows" {
		name += ".exe"
	}
	return name
}

// Verify checks the platform recorded by the Go linker as well as the
// application descriptor. It never loads code from the inspected file.
func Verify(b []byte, tag, asset string) (Descriptor, error) {
	d, err := Inspect(b, tag, asset)
	if err != nil {
		return Descriptor{}, err
	}
	info, err := buildinfo.Read(bytes.NewReader(b))
	if err != nil || info.Path != "tsdo" || info.Main.Path != "tsdo" {
		return Descriptor{}, ErrPackage
	}
	settings := map[string]string{}
	for _, v := range info.Settings {
		settings[v.Key] = v.Value
	}
	if platform(settings["GOOS"], settings["GOARCH"]) != asset || settings["CGO_ENABLED"] != "0" {
		return Descriptor{}, ErrPackage
	}
	return d, nil
}
