package e2e_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tsdo/internal/candidate"
)

func TestInstallerRejectsSelections(t *testing.T) {
	t.Setenv("TSDO_INSTALL_DIR", filepath.Join(t.TempDir(), "bin"))
	t.Setenv("TSDO_UPDATE_REPO", "invalid")
	for _, args := range [][]string{{"--version", ""}, {"--version", "v1.0.0", "--version", "v1.0.0"}, {"--version", "v0.1.4"}, {"--version", "v1.0.0-rc.0"}, {"--version", "v01.0.0"}, {"--version", "1.2.3"}} {
		if out, err := runInstaller(t, args...); err == nil || !strings.Contains(out, "Invalid or repeated option") {
			t.Error("invalid selection accepted")
		}
	}
}

// The optional path must be a fresh local release-local directory. Neither
// the download shim nor the installed process can select a daily replica.
func TestReleaseCandidate(t *testing.T) {
	dist := os.Getenv("TSDO_TEST_CANDIDATE")
	if dist == "" {
		t.Skip("needs isolated local candidate")
	}
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture requires POSIX")
	}
	check := func(ok bool) {
		t.Helper()
		if !ok {
			t.Fatal("candidate check failed")
		}
	}
	read := func(path string) []byte { t.Helper(); b, err := os.ReadFile(path); check(err == nil); return b }
	tag := "v0.2.0-rc.1"
	sums, err := candidate.Manifest(read(filepath.Join(dist, candidate.Checksums)))
	check(err == nil)
	for _, name := range candidate.Programs {
		b := read(filepath.Join(dist, name))
		d, err := candidate.Verify(b, tag, name)
		check(err == nil && d.Asset == name && candidate.Sum(b) == sums[name])
	}
	for _, kind := range []string{"default-rc", "draft", "flag", "duplicate", "wrong-url", "extra", "checksum", "program", "ok"} {
		t.Run(kind, func(t *testing.T) {
			root := t.TempDir()
			dest := filepath.Join(root, "bin")
			repo := "sample/project"
			base := "https://github.com/" + repo + "/releases/download/" + tag + "/"
			var assets []map[string]string
			for _, name := range candidate.Files() {
				assets = append(assets, map[string]string{"name": name, "browser_download_url": base + name})
			}
			if kind == "duplicate" {
				assets[2] = assets[1]
			}
			if kind == "wrong-url" {
				assets[0]["browser_download_url"] = "https://example.invalid/program"
			}
			if kind == "extra" {
				assets = append(assets, map[string]string{"name": "install.sh", "browser_download_url": base + "install.sh"})
			}
			data, _ := json.Marshal(map[string]any{"assets": assets, "prerelease": kind != "flag", "draft": kind == "draft", "tag_name": tag})
			if os.WriteFile(filepath.Join(root, "release"), data, 0600) != nil {
				t.Fatal("fixture")
			}
			shim := `#!/bin/sh
set -eu
while [ "$#" -gt 0 ]; do
 case "$1" in
  https://api.github.com/repos/sample/project/releases/*) file="$HOME/release";;
  https://github.com/sample/project/releases/download/v0.2.0-rc.1/*) file="$TSDO_TEST_CANDIDATE/${1##*/}";;
  -o) shift; cp "$file" "$1"
      case "$CASE/${file##*/}" in checksum/checksums.txt|program/tsdo-*) printf x >> "$1";; esac
      exit 0;;
 esac
 shift
done
exit 1
`
			if os.WriteFile(filepath.Join(root, "curl"), []byte(shim), 0700) != nil {
				t.Fatal("download shim")
			}
			args := []string{filepath.Join(repositoryRoot(t), "install.sh")}
			if kind != "default-rc" {
				args = append(args, "--version", tag)
			}
			cmd := exec.Command("sh", args...)
			cmd.Env = []string{"HOME=" + root, "PATH=" + root + string(os.PathListSeparator) + os.Getenv("PATH"), "TSDO_TEST_CANDIDATE=" + dist, "CASE=" + kind, "TSDO_INSTALL_DIR=" + dest, "TSDO_UPDATE_REPO=" + repo, "TSDO_STATE_DIR=" + filepath.Join(root, "state"), "TSDO_REMINDER_DIR=" + filepath.Join(root, "client")}
			out, err := cmd.CombinedOutput()
			exe := filepath.Join(dest, "tsdo")
			if kind != "ok" {
				if _, e := os.Stat(exe); err == nil || !os.IsNotExist(e) {
					t.Fatal("invalid package installed")
				}
				return
			}
			if err != nil || !strings.Contains(string(out), "Installed") {
				t.Fatal("first installation failed")
			}
			if _, err := os.Stat(exe + ".install/record.json"); err != nil {
				t.Fatal("management record missing")
			}
			ver := exec.Command(exe, "version")
			ver.Env = cmd.Env
			out, err = ver.Output()
			if err != nil || !strings.Contains(string(out), "tsdo "+tag) {
				t.Fatal("wrong installed build")
			}
			if _, err := os.Stat(filepath.Join(root, "state")); !os.IsNotExist(err) {
				t.Fatal("unexpected replica creation")
			}
		})
	}
}
