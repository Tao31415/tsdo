// Package update installs newer tsdo binaries from GitHub releases.
package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

type Options struct {
	Repo       string // owner/repo
	Current    string // currently running version
	Variant    string // "full" or "lite"
	Tag        string // target release tag, "" = latest
	Force      bool
	CheckOnly  bool
	Dest       string // executable to replace; "" = os.Executable()
	BeforeSwap func() error
	Logf       func(string, ...any)
}

type Result struct {
	Tag       string
	Asset     string
	Available bool
	Installed bool
}

type release struct {
	Tag    string `json:"tag_name"`
	Assets []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

var repoPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)

// Run checks GitHub for a release and optionally replaces the running binary.
func Run(ctx context.Context, opt Options) (Result, error) {
	var res Result
	if !repoPattern.MatchString(opt.Repo) {
		return res, fmt.Errorf("invalid GitHub repo %q (want owner/repo); set TSDO_UPDATE_REPO or build with -ldflags", opt.Repo)
	}
	rel, err := getRelease(ctx, opt.Repo, opt.Tag)
	if err != nil {
		return res, err
	}
	res.Tag = rel.Tag
	asset := AssetName(opt.Variant)
	res.Asset = asset
	url := assetURL(rel, asset)
	if url == "" {
		names := make([]string, 0, len(rel.Assets))
		for _, a := range rel.Assets {
			names = append(names, a.Name)
		}
		return res, fmt.Errorf("release %s has no asset %q (available: %s)", rel.Tag, asset, strings.Join(names, ", "))
	}

	cmp := Compare(rel.Tag, opt.Current)
	res.Available = cmp > 0 || opt.Force
	if opt.CheckOnly {
		return res, nil
	}
	if !res.Available {
		return res, nil
	}

	dest := opt.Dest
	if dest == "" {
		dest, err = os.Executable()
		if err != nil {
			return res, err
		}
	}
	logf := opt.Logf
	if logf == nil {
		logf = func(string, ...any) {}
	}

	logf("downloading %s …", asset)
	client := &http.Client{Timeout: 5 * time.Minute}
	tmp, err := download(ctx, client, url, filepath.Dir(dest))
	if err != nil {
		return res, err
	}
	defer os.Remove(tmp)

	if sumURL := assetURL(rel, "checksums.txt"); sumURL != "" {
		if err := verify(ctx, client, sumURL, tmp, asset, logf); err != nil {
			return res, err
		}
	} else {
		logf("warning: release has no checksums.txt; skipping checksum verification")
	}

	if opt.BeforeSwap != nil {
		if err := opt.BeforeSwap(); err != nil {
			return res, fmt.Errorf("stop server before update: %w", err)
		}
	}
	if err := installBinary(dest, tmp); err != nil {
		return res, err
	}
	res.Installed = true
	return res, nil
}

func getRelease(ctx context.Context, repo, tag string) (release, error) {
	var rel release
	path := "latest"
	if tag != "" {
		if !regexp.MustCompile(`^[\w.+-]+$`).MatchString(tag) {
			return rel, fmt.Errorf("invalid release tag %q", tag)
		}
		path = "tags/" + tag
	}
	url := "https://api.github.com/repos/" + repo + "/releases/" + path
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return rel, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "tsdo-updater")
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return rel, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return rel, fmt.Errorf("GitHub %s: %s", resp.Status, strings.TrimSpace(string(body)))
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&rel); err != nil {
		return rel, fmt.Errorf("parse release: %w", err)
	}
	if rel.Tag == "" {
		return rel, fmt.Errorf("release has no tag name")
	}
	return rel, nil
}

func assetURL(rel release, name string) string {
	for _, a := range rel.Assets {
		if a.Name == name {
			return a.URL
		}
	}
	return ""
}

// AssetName returns the release asset for this platform and build variant.
func AssetName(variant string) string {
	goos, goarch := runtime.GOOS, runtime.GOARCH
	if goos == "darwin" {
		goos = "macos"
	}
	if goarch == "amd64" {
		goarch = "x86_64"
	}
	name := "tsdo-" + goos + "-" + goarch
	if variant == "lite" {
		name += "-lite"
	}
	if goos == "windows" {
		name += ".exe"
	}
	return name
}

func download(ctx context.Context, client *http.Client, url, dir string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "tsdo-updater")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download %s: %s", url, resp.Status)
	}
	f, err := os.CreateTemp(dir, ".tsdo-update-*")
	if err != nil {
		return "", err
	}
	path := f.Name()
	if _, err := io.Copy(f, io.LimitReader(resp.Body, 512<<20)); err != nil {
		f.Close()
		os.Remove(path)
		return "", err
	}
	if err := f.Close(); err != nil {
		os.Remove(path)
		return "", err
	}
	return path, nil
}

func verify(ctx context.Context, client *http.Client, sumURL, path, asset string, logf func(string, ...any)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, sumURL, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		logf("warning: checksums.txt unavailable (%s); skipping verification", resp.Status)
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	want := ""
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && strings.TrimPrefix(fields[1], "*") == asset {
			want = strings.ToLower(fields[0])
			break
		}
	}
	if want == "" {
		logf("warning: %s not listed in checksums.txt; skipping verification", asset)
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	got := hex.EncodeToString(h.Sum(nil))
	if got != want {
		return fmt.Errorf("checksum mismatch for %s: want %s, got %s", asset, want, got)
	}
	logf("checksum ok (%s)", got[:16])
	return nil
}

func installBinary(dest, tmp string) error {
	info, err := os.Stat(dest)
	if err == nil {
		if err := os.Chmod(tmp, info.Mode().Perm()|0o111); err != nil {
			return err
		}
	} else if err := os.Chmod(tmp, 0o755); err != nil {
		return err
	}
	return swapBinary(dest, tmp)
}

// Compare compares two version strings (with optional leading "v" and a
// numeric core such as "1.2.3" plus an optional suffix). It returns >0 when a
// is newer than b.
func Compare(a, b string) int {
	pa, pb := parseVersion(a), parseVersion(b)
	n := len(pa)
	if len(pb) > n {
		n = len(pb)
	}
	for i := 0; i < n; i++ {
		var x, y versionPart
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		if x.num != y.num {
			if x.num < y.num {
				return -1
			}
			return 1
		}
		if x.suffix == y.suffix {
			continue
		}
		if x.suffix == "" {
			return 1 // release > prerelease
		}
		if y.suffix == "" {
			return -1
		}
		if c := strings.Compare(x.suffix, y.suffix); c != 0 {
			return c
		}
	}
	return 0
}

type versionPart struct {
	num    int64
	suffix string
}

func parseVersion(s string) []versionPart {
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	fields := strings.Split(s, ".")
	parts := make([]versionPart, 0, len(fields))
	for _, f := range fields {
		i := 0
		for i < len(f) && f[i] >= '0' && f[i] <= '9' {
			i++
		}
		num, _ := strconv.ParseInt(f[:i], 10, 64)
		parts = append(parts, versionPart{num: num, suffix: f[i:]})
	}
	return parts
}
