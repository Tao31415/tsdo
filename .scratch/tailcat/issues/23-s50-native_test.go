//go:build s50

// Run via a test-only Go overlay in internal/update. The input directory is
// read-only to the test. All installations live under testing.T.TempDir.
// Old programs only report their versions. No use of system Tailscale.
package update

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"tsdo/internal/candidate"
	"tsdo/internal/core"
	"tsdo/internal/proc"
)

const acceptedTag = "v0.2.0-rc.1"
const fixtureTag = "v0.2.0-rc.2"

type nativeReplica struct {
	t                                    *testing.T
	root, dir, port, base, program, lang string
	done                                 chan error
}

func ensure(t *testing.T, ok bool, action string) {
	t.Helper()
	if !ok {
		t.Fatal(action)
	}
}
func readNative(t *testing.T, path string) []byte {
	t.Helper()
	b, e := os.ReadFile(path)
	ensure(t, e == nil, "read input")
	return b
}
func (r *nativeReplica) command(ctx context.Context, path string, args ...string) *exec.Cmd {
	flags := []string{"--local-port", r.port, "--state-dir", r.dir, "--lang", r.lang}
	c := exec.CommandContext(ctx, path, append(flags, args...)...)
	c.Dir = r.root
	c.Env = []string{"HOME=" + r.root, "USERPROFILE=" + r.root, "APPDATA=" + r.root, "LOCALAPPDATA=" + r.root,
		"TEMP=" + r.root, "TMP=" + r.root, "TMPDIR=" + r.root, "TSDO_HOSTNAME=sample", "TSDO_REMINDER_DIR=" + filepath.Join(r.root, "reminders"),
		"TSDO_STATE_DIR=" + r.dir, "TSDO_LOCAL_PORT=" + r.port}
	if runtime.GOOS == "windows" {
		c.Env = append(c.Env, "SystemRoot="+os.Getenv("SystemRoot"))
	}
	return c
}
func (r *nativeReplica) cli(path, answer string, success bool, args ...string) string {
	r.t.Helper()
	ctx, cancel := context.WithTimeout(r.t.Context(), 30*time.Second)
	defer cancel()
	c := r.command(ctx, path, args...)
	c.Stdin = strings.NewReader(answer)
	b, e := c.CombinedOutput()
	var failed *exec.ExitError
	ensure(r.t, ctx.Err() == nil && ((success && e == nil) || (!success && errors.As(e, &failed) && failed.ExitCode() > 0)), "unexpected exit for "+args[0])
	return string(b)
}
func (r *nativeReplica) startReadOnly() {
	t := r.t
	t.Helper()
	state, e := core.ReadState(filepath.Join(r.dir, "state.json"))
	ensure(t, e == nil && state.Format == 1, "require old identity before server start")
	c := r.command(t.Context(), r.program, "server", "--foreground")
	ensure(t, c.Start() == nil, "start read-only service")
	done := make(chan error, 1)
	r.done = done
	go func() { done <- c.Wait() }()
	t.Cleanup(func() {
		if r.done == done {
			_ = c.Process.Kill()
			<-done
			r.done = nil
		}
	})
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	for {
		select {
		case <-ctx.Done():
			t.Fatal("service readiness")
		case <-done:
			r.done = nil
			t.Fatal("early service exit")
		case <-time.After(40 * time.Millisecond):
		}
		if b, e := proc.Probe(ctx, r.dir, r.base); e == nil && b != "" {
			break
		}
	}
	out := r.cli(r.program, "", true, "ls", "--all")
	label := "Offline, read-only"
	if r.lang == "zh" {
		label = "离网只读"
	}
	ensure(t, strings.Contains(out, label) && strings.Contains(out, "sample-"+r.lang), "read-only history")
	r.cli(r.program, "", false, "add", "blocked")
}
func (r *nativeReplica) waitStopped() {
	r.t.Helper()
	select {
	case e := <-r.done:
		r.done = nil
		ensure(r.t, e == nil, "nonzero service exit")
	case <-time.After(12 * time.Second):
		r.t.Fatal("service shutdown")
	}
}
func TestS50Native(t *testing.T) {
	in := os.Getenv("TSDO_S50_INPUT")
	ensure(t, filepath.IsAbs(in), "absolute verified inputs required")
	root, e := filepath.EvalSymlinks(t.TempDir())
	ensure(t, e == nil, "test directory")
	file := func(k string) []byte { return readNative(t, filepath.Join(in, k)) }
	write := func(path string, b []byte) {
		t.Helper()
		ensure(t, os.WriteFile(path, b, 0700) == nil, "write fixture")
	}
	asset := AssetName()
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	// Pin the two macOS, Linux or Windows legacy binaries and the accepted
	// candidate independently of the staged package's own checksum list.
	pins := map[string][3]string{
		"tsdo-macos-arm64":        {"892f1cb708a193c165e4dcf844eeb128c3a6554271bd8b6db9c14ca5a1969bdf", "4bcf575ed416ea8e295aab080d4e5c75876acac826312401e9c7612562ffd7aa", "163c6db26561ec498ffbb02827a90374bf77ddfa91076734e5bdf1fc80740a3c"},
		"tsdo-linux-x86_64":       {"beade4de61856495ab4d7264efb23121c1f7880c54ec107d052f939952a30441", "a199177a33a5130e14e727f190951da44e6b2f4fa04b789596fce8ec613e1352", "fce7f69e34fc2eead2508f53eb4758bd6f7ecd5b1efba76cd41648de5912080f"},
		"tsdo-windows-x86_64.exe": {"702a5287115e9d4a979cf032ea9473d6929ec95acfd40941ad7c908eff1abed4", "bc89a871da98c8f0b0644a953d152273d6613ef03a929d58497ba8975362499f", "85352e3fa59c75c06642bd729f4c070fb9c55b68d7b7115d7ff2d30b0f7ac9ca"},
	}
	cur, next := file("candidate"), file("fixture")
	for i, b := range [][]byte{cur, next} {
		manifest := file([]string{"checksums.txt", "fixture.txt"}[i])
		sums, e := candidate.Manifest(manifest)
		ensure(t, e == nil && sums[asset] == candidate.Sum(b), "target manifest")
		d, e := candidate.Verify(b, []string{acceptedTag, fixtureTag}[i], asset)
		ensure(t, e == nil && d.Commit == "5361f5f13c271d06c059d1c3b10f1856b55196a0", "target descriptor")
	}
	ensure(t, candidate.Sum(cur) == pins[asset][2] && candidate.Sum(file("checksums.txt")) == "998acdf8666387119baf448f45e4de65453830e7a1ac8d3db68ef2cebf99063b", "candidate batch")
	exe := filepath.Join(root, "tsdo"+suffix)
	write(exe, cur)
	sample := func(lang string) *nativeReplica {
		ln, e := net.Listen("tcp", "127.0.0.1:0")
		ensure(t, e == nil, "reserve local port")
		port := strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)
		ensure(t, ln.Close() == nil, "release local port")
		dir := filepath.Join(root, lang)
		ensure(t, os.MkdirAll(filepath.Join(dir, "ops"), 0700) == nil && os.Mkdir(filepath.Join(dir, "tsnet"), 0700) == nil, "sample directories")
		state := filepath.Join(dir, "state.json")
		row := filepath.Join(dir, "ops", lang+".jsonl")
		marker := filepath.Join(dir, "tsnet", "marker")
		write(state, []byte(`{"node_id":"`+lang+`","created_at":"2020-01-01T00:00:00.000000001Z"}`))
		write(row, []byte(`{"node":"`+lang+`","seq":1,"hlc":{"wall":1,"counter":1},"kind":"todo.create","target":"original","fields":{"title":"sample-`+lang+`"}}`+"\n"))
		write(marker, []byte("synthetic"))
		orig, err := core.ReadState(state)
		ensure(t, err == nil && orig.Format == 1, "legacy identity")
		prefix := readNative(t, row)
		before, err := os.Stat(dir)
		ensure(t, err == nil, "original directory")
		t.Cleanup(func() {
			now, err := os.Stat(dir)
			ensure(t, err == nil && os.SameFile(before, now), "directory changed")
			ensure(t, bytes.Equal(prefix, readNative(t, row)) && string(readNative(t, marker)) == "synthetic", "legacy material changed")
			st, err := core.ReadState(state)
			ensure(t, err == nil && st.NodeID == orig.NodeID && st.CreatedAt.Equal(orig.CreatedAt), "original identity changed")
		})
		return &nativeReplica{t: t, root: root, dir: dir, program: exe, port: port, lang: lang, base: "http://127.0.0.1:" + port}
	}
	a, b := sample("en"), sample("zh")
	ensure(t, a.port != b.port, "different ports")
	for i, v := range []string{"full", "lite"} {
		raw := file(v)
		ensure(t, candidate.Sum(raw) == pins[asset][i], "legacy pin")
		name := filepath.Join(root, "old-"+v+suffix)
		write(name, raw)
		info := a.cli(name, "", true, "version")
		ensure(t, strings.Contains(info, "v0.1.4") && strings.Contains(info, "variant: "+v), "legacy version")
		t.Cleanup(func() { ensure(t, candidate.Sum(readNative(t, name)) == pins[asset][i], "old exe changed") })
	}
	t.Log("verified original programs")
	a.cli(exe, "", true, "register-install", fixtureRepo, filepath.Join(in, "checksums.txt"))
	installed, ok, e := readInstallation(exe)
	ensure(t, e == nil && ok && installed.Current.Program.Tag == acceptedTag, "managed installation")
	a.startReadOnly()
	b.startReadOnly()
	wrong := *a
	wrong.port = b.port
	wrong.cli(exe, "yes\n", false, "upgrade-format")
	for _, r := range []*nativeReplica{a, b} {
		r.cli(exe, "no\n", false, "upgrade-format")
		_, err := os.Lstat(filepath.Join(r.dir, "upgrade"))
		ensure(t, os.IsNotExist(err), "published upgrade after decline")
		r.cli(exe, "", true, "ls", "--all")
	}
	t.Log("verified read-only selection and declined conversion")
	// Only the release response is a fixture. A is stopped by its own CLI,
	// while B still owns a shared program lock across processes.
	a.cli(exe, "", true, "stop")
	a.waitStopped()
	n := 0
	meta, _ := json.Marshal(releaseFixture(fixtureTag))
	originalTransport := http.DefaultTransport
	mockSource(t, func(req *http.Request) string {
		n++
		base := assetBase(fixtureRepo, fixtureTag)
		switch req.URL.String() {
		case "https://api.github.com/repos/" + fixtureRepo + "/releases/tags/" + fixtureTag:
			return string(meta)
		case base + candidate.Checksums:
			return string(file("fixture.txt"))
		case base + asset:
			return string(next)
		default:
			t.Fatal("unexpected release request")
			return ""
		}
	})
	opt := Options{Repo: fixtureRepo, Current: acceptedTag, Tag: fixtureTag, Dest: exe, StateDir: a.dir, Base: a.base}
	_, e = Run(t.Context(), opt)
	http.DefaultTransport = originalTransport
	ensure(t, n == 3 && e != nil && e.Error() == problem("locked").Error() && bytes.Equal(readNative(t, exe), cur), "missing shared program exclusion")
	pending, ok, e := readInstallation(exe)
	ensure(t, e == nil && ok && pending.Pending != nil && pending.Pending.Next.Program.Tag == fixtureTag, "missing transition")
	saved := pending.path(pending.Pending.Saved)
	ensure(t, pending.owns(saved) && bytes.Equal(readNative(t, saved), next), "saved program mismatch")
	a.cli(exe, "", false, "update", "--resume")
	ensure(t, pending.unchanged(), "resume while shared")
	bound, err := proc.Probe(t.Context(), b.dir, b.base)
	ensure(t, err == nil && bound != "", "wrong service stopped")
	ensure(t, proc.Stop(b.dir, b.base, true, 8*time.Second) == nil, "stop other replica")
	b.waitStopped()
	b.cli(exe, "", false, "update", "--resume")
	ensure(t, pending.unchanged() && bytes.Equal(readNative(t, exe), cur), "wrong replica advanced transition")
	t.Log("verified running lock and wrong replica resume")
	preserved := filepath.Join(root, "preserved")
	ensure(t, os.Rename(saved, preserved) == nil, "preserve private copy")
	write(saved, next)
	a.cli(exe, "", false, "update", "--resume", "--original", filepath.Join(in, "fixture"))
	ensure(t, pending.unchanged() && !pending.owns(saved) && bytes.Equal(next, readNative(t, saved)) && bytes.Equal(cur, readNative(t, exe)), "substitution not preserved")
	spare := filepath.Join(root, "substitute")
	ensure(t, os.Rename(saved, spare) == nil && os.Rename(preserved, saved) == nil && pending.owns(saved), "restore exact private file")
	a.cli(exe, "", true, "update", "--resume")
	finished, ok, e := readInstallation(exe)
	ensure(t, e == nil && ok && finished.Current.Program.Tag == fixtureTag && finished.Pending == nil && finished.Cleanup == "" && finished.SavedID == "", "unfinished replacement")
	_, e = os.Lstat(saved)
	ensure(t, os.IsNotExist(e) && bytes.Equal(readNative(t, exe), next) && bytes.Equal(readNative(t, spare), next), "cleanup boundary")
	a.cli(exe, "", false, "update", "--resume")
	ensure(t, finished.unchanged() && bytes.Equal(readNative(t, exe), next), "repeated resume changed installation")
	t.Log("verified offline replacement and saved file ownership")
	for _, r := range []*nativeReplica{a, b} {
		ensure(t, strings.Contains(r.cli(exe, "", true, "version"), fixtureTag), "post-update version")
		r.cli(exe, "", true, "doctor")
		r.cli(exe, "yes\n", true, "upgrade-format")
		st, e := core.ReadState(filepath.Join(r.dir, "state.json"))
		ensure(t, e == nil && st.Format == 2, "explicit conversion")
		r.cli(exe, "", true, "upgrade-format", "--resume")
		r.cli(exe, "", true, "doctor")
	}
	t.Log("verified conversion on same directories after replacement")
}
