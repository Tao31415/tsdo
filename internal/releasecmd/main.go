// Command releasecmd assembles or independently verifies the local candidate.
// The record stays outside the four-file release directory.
package main

import (
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"tsdo/internal/candidate"
	"tsdo/internal/persist"
)

type file struct {
	Length int
	SHA256 string
}
type acceptance struct {
	Tag, Commit, CandidateSHA256 string
	Scenarios                    map[string]struct{ Result, Environment, Command, Evidence string }
}

type record struct {
	Tag, Commit, Repo, Date, Toolchain string
	Dirty                              bool
	Build                              map[string][]string
	Files                              map[string]file
}

func must(ok bool, message string) {
	if !ok {
		fmt.Fprintln(os.Stderr, message)
		os.Exit(1)
	}
}
func git(args ...string) string {
	b, err := exec.Command("git", args...).Output()
	must(err == nil, "source revision unavailable")
	return strings.TrimSpace(string(b))
}

func main() {
	dist := flag.String("dist", "dist", "empty output directory")
	tag := flag.String("tag", "v0.2.0-rc.1", "exact tag")
	repo := flag.String("repo", "Tao31415/tsdo", "repository")
	verify := flag.Bool("verify", false, "check existing candidate")
	approved := flag.String("approved", "", "require a reviewed clean candidate record digest")
	flag.Parse()
	must(candidate.Target(*tag) && candidate.Repository(*repo) && flag.NArg() == 0, "invalid release selection")
	*dist = filepath.Clean(*dist)
	evidence := *dist + ".candidate.json"
	rev := git("rev-parse", "HEAD")
	wd, err := os.Getwd()
	must(err == nil, "unknown working directory")
	status := []string{"status", "--porcelain", "--untracked-files=normal", "--", "."}
	for _, path := range []string{*dist, evidence} {
		abs, err := filepath.Abs(path)
		rel, e := filepath.Rel(wd, abs)
		if err == nil && e == nil && filepath.IsLocal(rel) {
			status = append(status, ":(exclude,literal)"+filepath.ToSlash(rel))
		}
	}
	r := record{Tag: *tag, Commit: rev, Repo: *repo, Date: git("show", "-s", "--format=%cI", "HEAD"), Toolchain: runtime.Version(),
		Dirty: git(status...) != "",
		Files: map[string]file{}, Build: map[string][]string{}}
	if !*verify {
		must(*approved == "", "build cannot grant approval")
		_, err := os.Lstat(evidence)
		must(os.IsNotExist(err), "choose a fresh candidate location")
		must(os.MkdirAll(*dist, 0700) == nil, "cannot create output directory")
	}
	info, err := os.Lstat(*dist)
	must(err == nil && info.IsDir(), "invalid output directory")
	files, err := os.ReadDir(*dist)
	must(err == nil && (*verify && len(files) == 4 || !*verify && len(files) == 0), "expected an empty build directory or exactly four verification files")
	read := func(path string) []byte {
		b, _, err := persist.ReadRegular(path, 512<<20)
		must(err == nil && len(b) > 0, "invalid candidate input")
		r.Files[filepath.Base(path)] = file{len(b), candidate.Sum(b)}
		return b
	}
	read("install.sh")
	var sums strings.Builder
	for i, name := range candidate.Programs {
		target := []string{"linux/amd64", "darwin/arm64", "windows/amd64"}[i]
		goos, arch, _ := strings.Cut(target, "/")
		d := candidate.Descriptor{Tag: *tag, Asset: name, Commit: rev, Capabilities: candidate.Capabilities}
		ld := "-s -w -X tsdo/internal/buildinfo.Descriptor=" + d.Encode() + " -X tsdo/internal/buildinfo.Date=" + r.Date + " -X tsdo/internal/buildinfo.Repo=" + r.Repo
		args := []string{"build", "-buildvcs=false", "-trimpath", "-ldflags", ld}
		env := []string{"GOOS=" + goos, "GOARCH=" + arch, "CGO_ENABLED=0", "GOFLAGS=-mod=readonly", "GOAMD64=v1", "GOARM64=v8.0"}
		r.Build[name] = append(slices.Clone(env), args...)
		path := filepath.Join(*dist, name)
		if !*verify {
			cmd := exec.Command("go", append(args, "-o", path, ".")...)
			cmd.Env = append(os.Environ(), env...)
			cmd.Stderr = os.Stderr
			must(cmd.Run() == nil, "cross build failed")
		}
		actual, err := candidate.Verify(read(path), *tag, name)
		must(err == nil && actual == d, "binary metadata mismatch for "+name)
		fmt.Fprintf(&sums, "%s  %s\n", r.Files[name].SHA256, name)
		fmt.Println("verified", name)
	}
	path := filepath.Join(*dist, candidate.Checksums)
	if !*verify {
		must(persist.Publish(path, []byte(sums.String()), false, true) == nil, "cannot publish checksums")
	}
	data := read(path)
	_, err = candidate.Manifest(data)
	must(err == nil && string(data) == sums.String(), "checksum manifest changed")
	if !*verify {
		b, err := json.MarshalIndent(r, "", "  ")
		must(err == nil && persist.Publish(evidence, append(b, '\n'), false, true) == nil, "cannot publish candidate record")
	}
	b, _, err := persist.ReadRegular(evidence, 1<<20)
	var got record
	must(err == nil && jsonv2.Unmarshal(b, &got, jsonv2.RejectUnknownMembers(true)) == nil, "missing or malformed record")
	want, _ := json.Marshal(r)
	have, _ := json.Marshal(got)
	must(string(want) == string(have), "candidate no longer matches the source, script, build or files")
	if *approved != "" {
		raw, _, err := persist.ReadRegular(filepath.Join(filepath.Dir(*dist), "acceptance.json"), 8<<20)
		var a acceptance
		must(*verify && !r.Dirty && err == nil && candidate.Sum(raw) == *approved &&
			jsonv2.Unmarshal(raw, &a, jsonv2.RejectUnknownMembers(true)) == nil && a.Tag == r.Tag && a.Commit == r.Commit &&
			a.CandidateSHA256 == candidate.Sum(b) && len(a.Scenarios) == 53, "reviewed candidate mismatch")
		for i := 1; i <= 53; i++ {
			e := a.Scenarios[fmt.Sprintf("S%02d", i)]
			must(e.Result == "通过" && strings.TrimSpace(e.Environment) != "" && strings.TrimSpace(e.Command) != "" && strings.TrimSpace(e.Evidence) != "", "missing or incomplete scenario evidence")
		}
	}
	fmt.Println("candidate verified; uncommitted source:", r.Dirty)
}
