package update

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"tsdo/internal/candidate"
	"tsdo/internal/core"
	"tsdo/internal/proc"
)

// Build a tiny, genuine Go executable for the host without downloading a
// release, running the candidate, or using the developer's installation.
func testProgram(t *testing.T, tag, caps string) (installed, []byte, []byte) {
	t.Helper()
	d := candidate.Descriptor{Tag: tag, Asset: AssetName(), Capabilities: caps, Commit: strings.Repeat("b", 40)}
	dir := t.TempDir()
	if os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module tsdo\n\ngo 1.27\n"), 0600) != nil ||
		os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\nvar descriptor string\nfunc main(){println(descriptor)}\n"), 0600) != nil {
		t.Fatal("fixture source")
	}
	cmd := exec.Command("go", "build", "-trimpath", "-buildvcs=false", "-ldflags", "-s -w -X main.descriptor="+d.Encode(), "-o", "fixture", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOPROXY=off", "GOTOOLCHAIN=local", "GOWORK=off")
	if cmd.Run() != nil {
		t.Fatal("fixture build")
	}
	b, err := os.ReadFile(filepath.Join(dir, "fixture"))
	if err != nil {
		t.Fatal("fixture program")
	}
	p := installed{fixtureRepo, candidate.Sum(b), d}
	if !p.verify(b) {
		t.Fatal("fixture metadata")
	}
	var sums strings.Builder
	for _, name := range candidate.Programs {
		fmt.Fprintf(&sums, "%s  %s\n", p.Sum, name)
	}
	return p, b, []byte(sums.String())
}

func TestUpdateManaged(t *testing.T) {
	old, a, _ := testProgram(t, "v0.2.0", candidate.Capabilities)
	next, b, manifest := testProgram(t, "v0.3.0-rc.1", candidate.Capabilities)
	for _, tc := range []string{"standard", "decline", "check", "interrupted", "damaged", "missing", "conflict", "refetch", "shared", "adopt", "source", "unknown", "replaced-lock", "bad-manifest", "bad-program", "capability", "replaced-service"} {
		t.Run(tc, func(t *testing.T) {
			dest := filepath.Join(t.TempDir(), "program")
			dir := t.TempDir()
			if _, err := core.Open(dir); err != nil {
				t.Fatal("fixture replica")
			}
			ln, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal("loopback")
			}
			base := "http://" + ln.Addr().String()
			ln.Close()
			cur, body := old, a
			if tc == "capability" {
				cur, body, _ = testProgram(t, old.Program.Tag, candidate.Capabilities+",conversion2")
			}
			if os.WriteFile(dest, body, 0700) != nil {
				t.Fatal("program")
			}
			var initial installation
			if tc != "adopt" {
				initial, err = publishInstallation(dest, cur, nil, nil)
				if err != nil {
					t.Fatal("registration")
				}
			}
			requests, stops, confirm := 0, 0, 0
			opt := Options{Dest: dest, Repo: "other/default", Current: old.Program.Tag, Tag: next.Program.Tag, StateDir: dir, Base: base, BeforeSwap: func() error {
				stops++
				if tc == "interrupted" || tc == "missing" || tc == "conflict" || tc == "damaged" || tc == "refetch" {
					return errors.New("injected stop")
				}
				return nil
			}}
			repo := fixtureRepo
			switch tc {
			case "decline", "check", "source":
				repo = "another/project"
				opt.CheckOnly = tc == "check"
				opt.Source = repo
				opt.Force = true
				opt.ChangeSource = func(from, to string) bool {
					if requests != 0 || from != fixtureRepo || to != repo {
						t.Fatal("unbound confirmation")
					}
					confirm++
					return tc != "decline"
				}
			case "shared":
				release, err := HoldProgram(dest, cur.Program.Encode())
				if err != nil {
					t.Fatal("shared holder")
				}
				defer release()
			case "unknown":
				opt.Current = "dev"
			case "adopt":
				opt.Repo = fixtureRepo
				opt.Adopt = true
				opt.ConfirmAdoption = func() bool { confirm++; return true }
			case "replaced-lock":
				if os.Rename(initial.path("run.lock"), initial.path("old")) != nil || os.WriteFile(initial.path("run.lock"), nil, 0600) != nil {
					t.Fatal("lock fixture")
				}
			}
			mockSource(t, func(r *http.Request) string {
				requests++
				if !strings.Contains(r.URL.Path, "/"+repo+"/") {
					t.Fatal("wrong repository")
				}
				if r.URL.Host == "api.github.com" {
					raw, _ := json.Marshal(releaseFixture(next.Program.Tag))
					return strings.ReplaceAll(string(raw), fixtureRepo, repo)
				}
				if strings.HasSuffix(r.URL.Path, "/"+candidate.Checksums) {
					if tc == "conflict" && requests > 3 {
						return string(manifest) + "extra"
					}
					if tc == "bad-manifest" {
						return string(manifest) + string(manifest)
					}
					return string(manifest)
				}
				if tc == "bad-program" {
					return string(b) + "x"
				}
				if tc == "replaced-service" {
					if os.Mkdir(filepath.Join(dir, "start.lock"), 0700) != nil {
						t.Fatal("start control")
					}
				}
				return string(b)
			})
			r, err := Run(t.Context(), opt)
			if (tc == "decline" || tc == "check" || tc == "source" || tc == "adopt") && confirm != 1 {
				t.Fatal("confirmation count")
			}
			switch tc {
			case "decline", "unknown", "replaced-lock":
				if err == nil || requests != 0 || stops != 0 {
					t.Fatal("unapproved access")
				}
			case "check":
				if err != nil || !r.Available || !r.Managed || requests != 1 || stops != 0 || !initial.unchanged() {
					t.Fatal("check mutated state")
				}
			case "bad-manifest", "bad-program", "capability", "replaced-service":
				if err == nil || stops != 0 || !initial.unchanged() {
					t.Fatal("failed verification reached stop")
				}
			case "shared":
				if err == nil || stops != 1 {
					t.Fatal("shared lease ignored")
				}
			case "interrupted", "damaged", "missing", "conflict", "refetch":
				if err == nil || requests != 3 || stops != 1 {
					t.Fatal("interruption")
				}
				p, ok, e := readInstallation(dest)
				if e != nil || !ok || p.Pending == nil {
					t.Fatal("lost plan")
				}
				if release, err := HoldProgram(dest, cur.Program.Encode()); err == nil {
					release()
					t.Fatal("started while interrupted")
				}
				resume := Options{Dest: dest, Resume: true, Source: "wrong/repo", Base: base, StateDir: dir}
				if tc == "missing" || tc == "conflict" {
					if os.Remove(p.path(p.Pending.Saved)) != nil {
						t.Fatal("remove saved fixture")
					}
					if _, err := Run(t.Context(), resume); err == nil || err.Error() != problem("missingOriginal").Error() {
						t.Fatal("missing misreported")
					}
					if tc == "conflict" {
						resume.Refetch = true
						if _, err := Run(t.Context(), resume); err == nil || err.Error() != problem("checksum").Error() || requests != 5 || !p.unchanged() {
							t.Fatal("refetch conflict")
						}
						return
					}
					resume.Original = filepath.Join(t.TempDir(), "user-original")
					if os.WriteFile(resume.Original, b, 0600) != nil {
						t.Fatal("fixture")
					}
				}
				if tc == "damaged" || tc == "refetch" {
					if os.WriteFile(p.path(p.Pending.Saved), []byte("damaged"), 0600) != nil {
						t.Fatal("corrupt copy")
					}
					if _, err := Run(t.Context(), resume); err == nil {
						t.Fatal("corrupt cache accepted")
					}
					resume.Original = filepath.Join(t.TempDir(), "original")
					if os.WriteFile(resume.Original, b, 0600) != nil {
						t.Fatal("original")
					}
				}
				original := resume.Original
				if tc == "refetch" {
					resume.Original = ""
					resume.Refetch = true
				}
				r, err = Run(t.Context(), resume)
				if tc != "refetch" && requests != 3 || tc == "refetch" && requests != 6 {
					t.Fatal("offline resume made a request")
				}
				if tc == "damaged" || tc == "refetch" {
					if err == nil || err.Error() != problem("retained").Error() {
						t.Fatal("missing residual warning")
					}
					if _, err := os.Stat(original); err != nil {
						t.Fatal("deleted user original")
					}
					if _, err := os.Stat(p.path(p.Pending.Saved)); err != nil {
						t.Fatal("deleted damaged copy")
					}
				} else if err != nil || !r.Installed {
					t.Fatal("offline resume failed")
				}
			default:
				if err != nil || !r.Installed || stops != 1 {
					t.Fatal("install failed")
				}
			}
			got, e := program(dest)
			if e != nil {
				t.Fatal("lost executable")
			}
			switch tc {
			case "adopt", "source", "standard", "interrupted", "damaged", "missing", "conflict", "refetch":
				rec, ok, err := readInstallation(dest)
				if err != nil || !ok || rec.Pending != nil || rec.Current.Repo != repo || !next.verify(got) {
					t.Fatal("wrong final binding")
				}
				release, err := HoldProgram(dest, next.Program.Encode())
				if err != nil {
					t.Fatal("new instance blocked")
				}
				release()
			default:
				if !cur.verify(got) {
					t.Fatal("unexpected replacement")
				}
			}
		})
	}
}

func TestUpdateManagedProgramIdentity(t *testing.T) {
	if _, e := RunningPath(); e != nil {
		t.Fatal("current program")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "program")
	data := []byte("local-test")
	if os.WriteFile(path, data, 0700) != nil {
		t.Fatal("fixture")
	}
	before, _ := os.Lstat(path)
	opt := Options{executable: before}
	if !opt.sameProgram(path) {
		t.Fatal("original")
	}
	if os.Rename(path, path+".old") != nil || os.WriteFile(path, data, 0700) != nil {
		t.Fatal("replace")
	}
	if opt.sameProgram(path) {
		t.Fatal("same bytes inherited executable identity")
	}
}

// Neither a matching checksum on another file nor a completed transition
// gives permission to remove someone else's copy of the program.
func TestUpdateManagedSavedOwnership(t *testing.T) {
	old, a, _ := testProgram(t, "v0.2.0", candidate.Capabilities)
	next, b, manifest := testProgram(t, "v0.3.0", candidate.Capabilities)
	for _, tc := range []string{"pending", "during-stop", "cleanup", "changed-program", "missing", "ordinary"} {
		t.Run(tc, func(t *testing.T) {
			dest := filepath.Join(t.TempDir(), "program")
			dir := t.TempDir()
			if _, err := core.Open(dir); err != nil || os.WriteFile(dest, a, 0700) != nil {
				t.Fatal("replica or program")
			}
			ln, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal("loopback")
			}
			base := "http://" + ln.Addr().String()
			ln.Close()
			selection, err := proc.BindReplacement(t.Context(), dir, base)
			if err != nil {
				t.Fatal("selection")
			}
			record, err := publishInstallation(dest, old, nil, nil)
			if err != nil {
				t.Fatal("register program")
			}
			p := newTransition(next, selection, manifest)
			record, err = record.stage(p, b)
			if err != nil {
				t.Fatal("stage")
			}
			saved := record.path(p.Saved)
			var substituted os.FileInfo
			replace := func() {
				t.Helper()
				if os.Rename(saved, saved+".kept") != nil || os.WriteFile(saved, b, 0600) != nil {
					t.Fatal("substitute saved file")
				}
				substituted, _ = os.Lstat(saved)
			}
			opt := Options{Dest: dest, StateDir: dir, Base: base, Resume: true}
			switch tc {
			case "pending":
				replace()
			case "during-stop":
				opt.BeforeSwap = func() error { replace(); return nil }
			default:
				// Simulate an interruption after publishing the new installation,
				// before removing its verified private file.
				if record.swap(b) != nil {
					t.Fatal("publish next program")
				}
				record.Current, record.Pending, record.Cleanup = next, nil, p.Saved
				if record.write(record.dir(), true) != nil {
					t.Fatal("publish cleanup")
				}
				switch tc {
				case "cleanup":
					replace()
				case "changed-program":
					if os.WriteFile(dest, a, 0700) != nil {
						t.Fatal("replace installed program")
					}
				case "missing":
					if os.Remove(saved) != nil {
						t.Fatal("simulate completed unlink")
					}
				}
			}
			before, _ := os.Lstat(dest)
			beforeSaved, _ := os.Lstat(saved)
			mockSource(t, func(*http.Request) string { t.Fatal("resume contacted release source"); return "" })
			r, err := Run(t.Context(), opt)
			after, _ := os.Lstat(dest)
			afterSaved, statErr := os.Lstat(saved)
			if tc == "ordinary" || tc == "missing" {
				got, ok, readErr := readInstallation(dest)
				if err != nil || !r.Installed || !r.CleanupOnly || !ok || readErr != nil || got.Cleanup != "" || !os.IsNotExist(statErr) || !os.SameFile(before, after) {
					t.Fatal("cleanup should finish without reinstalling")
				}
				return
			}
			if substituted != nil {
				beforeSaved = substituted
			}
			if statErr != nil || !os.SameFile(beforeSaved, afterSaved) {
				t.Fatal("removed saved file after ownership changed")
			}
			if err == nil || r.Installed || !record.unchanged() || !os.SameFile(before, after) {
				t.Fatal("continued after installation changed")
			}
		})
	}
}
