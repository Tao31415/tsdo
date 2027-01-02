//go:build s50 && arm64

package e2e_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"tsdo/internal/candidate"
	"tsdo/internal/core"
	"tsdo/internal/persist"
	"tsdo/internal/update"
)

const (
	s50Next      = "v0.2.0-rc.2"
	s50Source    = "sample/project"
	s50NewSource = "sample/alternative"
)

// The driver substitutes release responses during preparation and explicit
// refetch. Service probes and shutdown use the real loopback instance.
// Candidate CLI processes run with external networking denied.
type s50Release struct {
	t                 *testing.T
	local             http.RoundTripper
	base, repo        string
	program, manifest []byte
	calls             []string
}

func (f *s50Release) RoundTrip(r *http.Request) (*http.Response, error) {
	f.t.Helper()
	url := r.URL.String()
	if strings.HasPrefix(url, f.base+"/local/") {
		return f.local.RoundTrip(r)
	}
	base := "https://github.com/" + f.repo + "/releases/download/" + s50Next + "/"
	var data []byte
	switch url {
	case "https://api.github.com/repos/" + f.repo + "/releases/tags/" + s50Next:
		var assets []map[string]string
		for _, name := range candidate.Files() {
			assets = append(assets, map[string]string{"name": name, "browser_download_url": base + name})
		}
		data, _ = json.Marshal(map[string]any{"tag_name": s50Next, "draft": false, "prerelease": true, "assets": assets})
		f.calls = append(f.calls, "metadata")
	case base + candidate.Checksums:
		data = f.manifest
		f.calls = append(f.calls, "manifest")
	case base + candidate.AssetName():
		data = f.program
		f.calls = append(f.calls, "program")
	default:
		f.t.Fatal("unexpected release source or request")
	}
	return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(data))}, nil
}

func (f *s50Release) run(r *s50Replica, opt update.Options, expected string) (update.Result, error) {
	f.t.Helper()
	f.calls = nil
	f.local = http.DefaultTransport
	http.DefaultTransport = f
	defer func() { http.DefaultTransport = f.local }()
	f.base = "http://127.0.0.1:" + r.port
	opt.Dest, opt.StateDir, opt.Base = r.exe, r.dir, f.base
	opt.Current, opt.Repo = s50Tag, "sample/fallback"
	if !opt.Resume {
		opt.Tag = s50Next
	}
	result, err := update.Run(f.t.Context(), opt)
	s50Require(f.t, strings.Join(f.calls, ",") == expected, "wrong download sequence")
	return result, err
}

// Inspect the on-disk result independently of the updater. Do not print
// paths, identifiers, raw records or requests on a mismatch.
type s50Install struct {
	Current struct {
		Repo    string
		Program candidate.Descriptor
	}
	Pending *struct {
		Saved string
		Next  struct {
			Repo    string
			Program candidate.Descriptor
		}
	}
	Cleanup, SavedID string
}

func (r *s50Replica) installation(t *testing.T) s50Install {
	t.Helper()
	var e struct{ Record s50Install }
	raw := s50Read(t, filepath.Join(r.exe+".install", "record.json"))
	s50Require(t, json.Unmarshal(raw, &e) == nil, "unreadable installation")
	return e.Record
}

func (r *s50Replica) interruptInstall(t *testing.T, lang, file, en, zh string) {
	t.Helper()
	pending := r.installation(t).Pending != nil
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	rule := "(deny file-write-unlink (literal " + strconv.Quote(file) + "))"
	cmd := r.sandboxWithRules(ctx, true, rule, r.exe, "update", "--resume", "--state-dir", r.dir, "--local-port", r.port, "--lang", lang)
	cmd.Env = append(cmd.Env, "TSDO_UPDATE_REPO=sample/ignored")
	out, err := cmd.CombinedOutput()
	want := en
	if lang == "zh" {
		want = zh
	}
	s50Require(t, ctx.Err() == nil && err != nil && cmd.ProcessState.ExitCode() == 1 && bytes.Contains(out, []byte(want)), "wrong interrupted update result")
	s50Require(t, !bytes.Contains(out, []byte("sample/ignored")) && (!pending || bytes.Contains(out, []byte(s50NewSource))), "resume switched release source")
	r.checkStopped(t)
}

func s50Successor(t *testing.T) ([]byte, []byte) {
	t.Helper()
	old := os.Getenv("TSDO_S50_LEGACY")
	s50Require(t, filepath.IsAbs(old), "run test/testdata/s50.sh")
	dist := filepath.Join(old, "successor")
	asset := candidate.AssetName()
	next := s50Read(t, filepath.Join(dist, asset))
	manifest := s50Read(t, filepath.Join(dist, candidate.Checksums))
	sums, err := candidate.Manifest(manifest)
	s50Require(t, err == nil && candidate.Sum(next) == sums[asset], "successor manifest")
	_, err = candidate.Verify(next, s50Next, asset)
	s50Require(t, err == nil, "successor metadata")
	return next, manifest
}

func TestS50ManagedReplacement(t *testing.T) {
	next, manifest := s50Successor(t)
	for _, lang := range []string{"en", "zh"} {
		t.Run(lang, func(t *testing.T) {
			a, b := s50LegacyReplicas(t)
			current := s50Read(t, a.exe)
			first := filepath.Join(os.Getenv("TSDO_TEST_CANDIDATE"), candidate.Checksums)
			a.cli(t, lang, "", true, "register-install", s50Source, first)
			side := a.exe + ".install"
			record := filepath.Join(side, "record.json")
			initial := s50Read(t, record)
			for _, r := range []*s50Replica{a, b} {
				r.cli(t, lang, "yes\n", true, "upgrade-format")
				r.start(t, false)
			}
			// The actual CLI must request separate consent, even with --force.
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			cmd := a.sandbox(ctx, true, a.exe, "update", "--check", "--force", "--lang", lang, "--version", s50Next)
			cmd.Env = append(cmd.Env, "TSDO_UPDATE_REPO="+s50NewSource)
			cmd.Stdin = strings.NewReader("n\n")
			out, err := cmd.CombinedOutput()
			prompt := "Change the release source"
			if lang == "zh" {
				prompt = "发布来源从"
			}
			s50Require(t, err != nil && ctx.Err() == nil && cmd.ProcessState.ExitCode() == 1 && bytes.Contains(out, []byte(prompt)) && bytes.Contains(out, []byte(s50Source)) && bytes.Contains(out, []byte(s50NewSource)), "missing separate source consent")
			f := s50Release{t: t, repo: s50NewSource, program: next, manifest: manifest}
			allow := false
			confirmed := 0
			opts := update.Options{Source: f.repo, Force: true, ChangeSource: func(from, to string) bool {
				s50Require(t, len(f.calls) == 0 && from == s50Source && to == s50NewSource, "source contacted before consent")
				confirmed++
				return allow
			}}
			_, err = f.run(a, opts, "")
			s50Require(t, err != nil && confirmed == 1, "force approved source change")
			allow, opts.CheckOnly = true, true
			res, err := f.run(a, opts, "metadata")
			s50Require(t, err == nil && res.Available && !res.Installed && res.Managed && confirmed == 2, "metadata-only check")
			opts.CheckOnly = false
			// Correct checksum, wrong embedded version. No service may stop.
			f.program, f.manifest = current, s50Read(t, first)
			const download = "metadata,manifest,program"
			_, err = f.run(a, opts, download)
			s50Require(t, err != nil && confirmed == 3 && bytes.Equal(initial, s50Read(t, record)), "invalid successor changed installation")
			_, err = a.client.CreateList("before")
			s50Require(t, err == nil, "failed check stopped A")
			f.program, f.manifest = next, manifest
			_, err = f.run(a, opts, download)
			s50Require(t, err != nil && confirmed == 4 && bytes.Equal(current, s50Read(t, a.exe)), "replaced shared program")
			a.stop(t, true)
			a.checkStopped(t)
			p := a.installation(t)
			s50Require(t, p.Pending != nil && p.Current.Repo == s50Source && p.Pending.Next.Repo == s50NewSource && p.Pending.Next.Program.Tag == s50Next, "missing source transition")
			saved := filepath.Join(side, p.Pending.Saved)
			id, err := persist.Identity(saved)
			s50Require(t, err == nil && id == p.SavedID && bytes.Equal(next, s50Read(t, saved)), "missing saved program binding")
			pending := s50Read(t, record)
			_, err = b.client.CreateList("during")
			s50Require(t, err == nil, "shared update stopped B")
			a.cli(t, lang, "", false, "update", "--resume")
			b.stop(t, false)
			b.cli(t, lang, "", false, "update", "--resume")
			a.cli(t, lang, "", false, "server", "--foreground")
			s50Require(t, bytes.Equal(pending, s50Read(t, record)) && bytes.Equal(current, s50Read(t, a.exe)), "wrong selection advanced installation")
			a.interruptInstall(t, lang, a.exe, "Unfinished installation", "安装尚未完成")
			s50Require(t, bytes.Equal(current, s50Read(t, a.exe)) && bytes.Equal(pending, s50Read(t, record)), "swap denial advanced installation")
			a.interruptInstall(t, lang, record, "Unfinished installation", "安装尚未完成")
			s50Require(t, bytes.Equal(next, s50Read(t, a.exe)) && bytes.Equal(pending, s50Read(t, record)), "expected pending record after swap")
			swapped, err := persist.Identity(a.exe)
			s50Require(t, err == nil, "installed program identity")
			a.cli(t, lang, "", false, "server", "--foreground")
			a.interruptInstall(t, lang, saved, "Installation complete", "安装已完成")
			c := a.installation(t)
			s50Require(t, c.Pending == nil && c.Current.Repo == s50NewSource && c.Current.Program.Tag == s50Next && c.Cleanup == p.Pending.Saved && c.SavedID == id, "wrong cleanup binding")
			marker := s50Read(t, record)
			// A byte-identical user file at that path cannot be removed.
			kept := filepath.Join(a.root, "saved-original")
			s50Require(t, os.Rename(saved, kept) == nil && os.WriteFile(saved, next, 0600) == nil, "substitution fixture")
			a.cli(t, lang, "", false, "update", "--resume")
			s50Require(t, bytes.Equal(next, s50Read(t, saved)) && bytes.Equal(marker, s50Read(t, record)), "deleted unrelated copy")
			userFile := filepath.Join(a.root, "user-file")
			s50Require(t, os.Rename(saved, userFile) == nil && os.Rename(kept, saved) == nil, "restore original")
			// The unlink succeeds but the cleanup marker cannot be cleared.
			// Retrying must finish locally without asking for a new copy.
			a.interruptInstall(t, lang, record, "Installation complete", "安装已完成")
			_, err = os.Lstat(saved)
			s50Require(t, os.IsNotExist(err) && bytes.Equal(marker, s50Read(t, record)), "expected cleanup marker after unlink")
			afterUnlink, err := persist.Identity(a.exe)
			s50Require(t, err == nil && afterUnlink == swapped && bytes.Equal(next, s50Read(t, userFile)), "cleanup changed program or user file")
			msg := a.cli(t, lang, "", true, "update", "--resume")
			want := "Installation cleanup complete"
			if lang == "zh" {
				want = "已完成安装清理"
			}
			s50Require(t, strings.Contains(msg, want) && strings.Contains(msg, s50Next), "cleanup reported a new installation")
			final := a.installation(t)
			_, err = os.Lstat(saved)
			s50Require(t, os.IsNotExist(err) && final.Cleanup == "" && final.SavedID == "" && final.Pending == nil && final.Current == c.Current, "cleanup incomplete")
			a.cli(t, lang, "", false, "update", "--resume")
			now, err := persist.Identity(a.exe)
			s50Require(t, err == nil && now == swapped && bytes.Equal(next, s50Read(t, userFile)) && bytes.Equal(next, s50Read(t, a.exe)), "cleanup reinstalled or changed user copy")
			for i, r := range []*s50Replica{a, b} {
				r.checkStopped(t)
				r.startVersion(t, s50Next, "")
				_, err = r.client.CreateList("after")
				s50Require(t, err == nil, "updated program not writable")
				r.stop(t, false)
				r.checkOriginal(t, 2, true)
				opened, err := core.Open(r.dir)
				s50Require(t, err == nil && opened.Protection() == "", "reopen after installation")
				ops := opened.Log.All()[r.legacy.NodeID]
				history, err := opened.History()
				s50Require(t, err == nil && len(history) == 2 && len(ops) == 5 && ops[3].Fields["name"] == []string{"before", "during"}[i] && ops[4].Fields["name"] == "after", "writes changed across replacement")
			}
		})
	}
}

// Adoption has no prior installation directory. Interrupt just after the
// record, locks and saved copy have been published together.
func TestS50ManagedOriginal(t *testing.T) {
	next, manifest := s50Successor(t)
	for _, lang := range []string{"en", "zh"} {
		for _, kind := range []string{"missing", "damaged", "substituted", "refetch"} {
			t.Run(lang+"/"+kind, func(t *testing.T) {
				r, _ := s50LegacyReplicas(t)
				r.cli(t, lang, "yes\n", true, "upgrade-format")
				current := s50Read(t, r.exe)
				f := s50Release{t: t, repo: s50Source, program: next, manifest: manifest}
				opt := update.Options{Adopt: true, Source: s50Source, ConfirmAdoption: func() bool { return true }, BeforeSwap: func() error { return context.Canceled }}
				_, err := f.run(r, opt, "metadata,manifest,program")
				s50Require(t, err == context.Canceled, "adoption interruption")
				side := r.exe + ".install"
				record := filepath.Join(side, "record.json")
				bound := s50Read(t, record)
				p := r.installation(t)
				s50Require(t, p.Pending != nil && p.Pending.Next.Program.Tag == s50Next, "no adoption record")
				saved := filepath.Join(side, p.Pending.Saved)
				userFile := filepath.Join(r.root, "user-copy")
				s50Require(t, os.WriteFile(userFile, next, 0600) == nil, "candidate copy")
				want := "--original"
				switch kind {
				case "missing", "refetch":
					s50Require(t, os.Remove(saved) == nil, "simulate loss")
				case "damaged":
					s50Require(t, os.WriteFile(saved, []byte("damaged"), 0600) == nil, "simulate damage")
				case "substituted":
					s50Require(t, os.Rename(saved, saved+".kept") == nil && os.WriteFile(saved, next, 0600) == nil, "replace saved file")
					want = "Cannot verify installation"
					if lang == "zh" {
						want = "无法核实安装记录"
					}
				}
				msg := r.cli(t, lang, "", false, "update", "--resume")
				s50Require(t, strings.Contains(msg, want), "wrong private-copy diagnosis")
				r.cli(t, lang, "", false, "update", "--resume", "--original", r.exe)
				s50Require(t, bytes.Equal(bound, s50Read(t, record)) && bytes.Equal(current, s50Read(t, r.exe)), "changed plan after invalid original")
				if kind == "substituted" {
					r.cli(t, lang, "", false, "update", "--resume", "--original", userFile)
					_, err := f.run(r, update.Options{Resume: true, Refetch: true}, "")
					s50Require(t, err != nil && bytes.Equal(bound, s50Read(t, record)) && bytes.Equal(next, s50Read(t, saved)) && bytes.Equal(current, s50Read(t, r.exe)), "alternate source overrode conflicting ownership")
					r.checkStopped(t)
					return
				}
				if kind == "missing" {
					// Same tag and platform bytes, but a changed manifest for a
					// different platform still cannot authorize this refetch.
					f.manifest = bytes.Clone(manifest)
					f.manifest[0] = 'a'
					if manifest[0] == 'a' {
						f.manifest[0] = 'b'
					}
					_, err = f.run(r, update.Options{Resume: true, Refetch: true, Source: "sample/ignored"}, "metadata,manifest")
					s50Require(t, err != nil && bytes.Equal(bound, s50Read(t, record)) && bytes.Equal(current, s50Read(t, r.exe)), "conflicting manifest accepted")
				}
				if kind == "refetch" {
					// A matching manifest alone is insufficient. The driver
					// accepts requests only for the recorded source and tag.
					resume := update.Options{Resume: true, Refetch: true, Source: "sample/ignored"}
					f.program = current
					_, err = f.run(r, resume, "metadata,manifest,program")
					s50Require(t, err != nil && bytes.Equal(bound, s50Read(t, record)) && bytes.Equal(current, s50Read(t, r.exe)), "refetch accepted different program bytes")
					f.program = next
					res, err := f.run(r, resume, "metadata,manifest,program")
					s50Require(t, err == nil && res.Installed && !res.CleanupOnly && res.Tag == s50Next && res.Repo == s50Source, "exact refetch failed")
				} else {
					msg = r.cli(t, lang, "", kind == "missing", "update", "--resume", "--original", userFile)
				}
				if kind == "damaged" {
					want := "Installation complete"
					if lang == "zh" {
						want = "安装已完成"
					}
					s50Require(t, strings.Contains(msg, want) && string(s50Read(t, saved)) == "damaged", "damaged file removed or unreported")
				}
				final := r.installation(t)
				s50Require(t, final.Pending == nil && final.Cleanup == "" && final.SavedID == "" && final.Current.Repo == s50Source && final.Current.Program.Tag == s50Next, "wrong resumed adoption")
				s50Require(t, bytes.Equal(next, s50Read(t, userFile)) && bytes.Equal(next, s50Read(t, r.exe)), "wrong installed bytes or changed user file")
				r.checkStopped(t)
				r.startVersion(t, s50Next, "")
				r.stop(t, false)
				r.checkOriginal(t, 2, false)
			})
		}
	}
}
