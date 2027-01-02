// Package update checks candidate metadata before downloading or stopping
// anything. A metadata check grants no authority for a subsequent install.
package update

import (
	"context"
	jsonv2 "encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"time"

	"tsdo/internal/candidate"
	"tsdo/internal/i18n"
	"tsdo/internal/proc"
	"tsdo/internal/reminder"
)

type Options struct {
	executable               os.FileInfo
	Repo                     string // built-in fallback
	Source                   string // explicit repository override
	Current, Tag, Dest       string
	Force, CheckOnly         bool
	StateDir, Base, Original string
	Resume, Adopt, Refetch   bool
	ConfirmAdoption          func() bool
	ChangeSource             func(old, next string) bool
	BeforeSwap               func() error
	Logf                     func(string, ...any)
}

type Result struct {
	Tag, Asset, Repo                     string
	Direction                            int
	Known, Available, Managed, Installed bool
	CleanupOnly                          bool
}

type release struct {
	Tag        string `json:"tag_name"`
	Draft      *bool  `json:"draft"`
	Prerelease *bool  `json:"prerelease"`
	Assets     []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

func problem(k string) error  { return errors.New(i18n.T("cli.update." + k)) }
func AssetName() string       { return candidate.AssetName() }
func Compare(a, b string) int { return candidate.Compare(a, b) }

func get(ctx context.Context, url string, limit int64, metadata bool) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, problem("fetch")
	}
	client := http.Client{Timeout: 5 * time.Minute, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if metadata || len(via) > 4 || r.URL.Scheme != "https" {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	if metadata {
		req.Header.Set("Accept", "application/vnd.github+json")
		client.Timeout = 30 * time.Second
	}
	req.Header.Set("User-Agent", "tsdo-updater")
	resp, err := client.Do(req)
	if err != nil {
		return nil, problem("fetch")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, problem("fetch")
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || int64(len(b)) > limit || len(b) == 0 {
		return nil, problem("fetch")
	}
	return b, nil
}

func assetBase(repo, tag string) string {
	return "https://github.com/" + repo + "/releases/download/" + tag + "/"
}

func getRelease(ctx context.Context, repo, tag string) (release, error) {
	var rel release
	path := "latest"
	pinned := tag != "" && tag != "latest"
	if !candidate.Repository(repo) || pinned && !candidate.Target(tag) {
		return rel, problem("selection")
	}
	if pinned {
		path = "tags/" + tag
	}
	data, err := get(ctx, "https://api.github.com/repos/"+repo+"/releases/"+path, 4<<20, true)
	if err != nil {
		return rel, err
	}
	if jsonv2.Unmarshal(data, &rel) != nil || !candidate.Target(rel.Tag) ||
		rel.Draft == nil || *rel.Draft || rel.Prerelease == nil || *rel.Prerelease != candidate.RC(rel.Tag) ||
		pinned && rel.Tag != tag || !pinned && *rel.Prerelease {
		return rel, problem("metadata")
	}
	expected := candidate.Files()
	if len(rel.Assets) != len(expected) {
		return rel, problem("assets")
	}
	for _, a := range rel.Assets {
		i := slices.Index(expected, a.Name)
		if i < 0 || a.URL != assetBase(repo, rel.Tag)+a.Name {
			return rel, problem("assets")
		}
		expected = slices.Delete(expected, i, i+1)
	}
	return rel, nil
}

// Run binds an explicit tag exactly. A force request grants no authority
// to change repository, install an unknown version or downgrade by default.
func Run(ctx context.Context, opt Options) (Result, error) {
	res := Result{Asset: AssetName(), Repo: opt.Repo}
	if !slices.Contains(candidate.Programs, res.Asset) {
		return res, problem("assets")
	}
	if opt.Dest == "" {
		path, err := RunningPath()
		if err != nil {
			return res, problem("manual")
		}
		opt.Dest = path
	}
	dest, err := filepath.Abs(opt.Dest)
	if err != nil {
		return res, problem("manual")
	}
	opt.Dest = dest
	opt.executable, err = os.Lstat(dest)
	if err != nil || !opt.executable.Mode().IsRegular() {
		return res, problem("manual")
	}
	r, managed, err := readInstallation(dest)
	if err != nil {
		return res, err
	}
	res.Managed = managed
	if opt.Resume {
		if !managed || opt.Refetch && opt.Original != "" || opt.CheckOnly || opt.Force || opt.Adopt || opt.Tag != "" || (r.Pending == nil && r.Cleanup == "") {
			return res, problem("selection")
		}
		start, err := r.lock(true, true)
		if err != nil {
			return res, err
		}
		defer start.Close()
		if !r.unchanged() {
			return res, problem("record")
		}
		if r.Pending == nil {
			res.Repo, res.Tag = r.Current.Repo, r.Current.Program.Tag
			res.CleanupOnly = true
			err = r.cleanup()
		} else {
			res.Repo, res.Tag = r.Pending.Next.Repo, r.Pending.Next.Program.Tag
			if opt.Logf != nil {
				opt.Logf("%s", i18n.T("cli.update.source", res.Repo))
			}
			selected, err := proc.BindReplacement(ctx, opt.StateDir, opt.Base)
			if err != nil {
				return res, err
			}
			if !selected.Stopped() {
				return res, problem("locked")
			}
			if err = r.finish(ctx, opt, selected); err != nil {
				return res, err
			}
		}
		res.Installed = err == nil
		return res, err
	}
	if opt.Refetch || opt.Original != "" || opt.Adopt && (managed || opt.CheckOnly) || opt.Source != "" && !candidate.Repository(opt.Source) {
		return res, problem("selection")
	}
	if managed {
		if r.Pending != nil || r.Cleanup != "" {
			return res, problem("interrupted")
		}
		b, err := program(dest)
		if err != nil || !r.Current.verify(b) || r.Current.Program.Tag != opt.Current {
			return res, problem("record")
		}
		res.Repo = r.Current.Repo
	}
	if opt.Source != "" {
		if managed && opt.Source != res.Repo && (opt.ChangeSource == nil || !opt.ChangeSource(res.Repo, opt.Source) || !r.unchanged()) {
			return res, problem("changed")
		}
		res.Repo = opt.Source
	}
	if !candidate.Repository(res.Repo) {
		return res, problem("selection")
	}
	if opt.Logf != nil {
		opt.Logf("%s", i18n.T("cli.update.source", res.Repo))
	}
	rel, err := getRelease(ctx, res.Repo, opt.Tag)
	if err != nil {
		return res, err
	}
	res.Tag = rel.Tag
	res.Known = candidate.Known(opt.Current)
	if res.Known {
		res.Direction = Compare(res.Tag, opt.Current)
		res.Available = res.Direction > 0
	}
	if opt.CheckOnly {
		return res, nil
	}
	if !res.Known {
		return res, problem("manual")
	}
	if !res.Available && !(opt.Tag != "" && opt.Tag != "latest" && opt.Force) {
		return res, problem("pin")
	}
	if !managed && !opt.Adopt {
		return res, problem("manual")
	}
	if !filepath.IsAbs(opt.StateDir) || reminder.Overlap(opt.StateDir, dest) || reminder.Overlap(opt.StateDir, dest+".install") {
		return res, problem("selection")
	}
	selected, err := proc.BindReplacement(ctx, opt.StateDir, opt.Base)
	if err != nil {
		return res, err
	}
	if opt.Adopt {
		if opt.ConfirmAdoption == nil || !opt.ConfirmAdoption() || !selected.Stopped() {
			return res, problem("manual")
		}
		data, err := program(dest)
		if err != nil {
			return res, err
		}
		d, err := candidate.Verify(data, opt.Current, res.Asset)
		if err != nil {
			return res, problem("capability")
		}
		r.Current = installed{res.Repo, candidate.Sum(data), d}
	}
	base := assetBase(res.Repo, res.Tag)
	manifest, err := get(ctx, base+candidate.Checksums, 1<<20, false)
	if err != nil {
		return res, err
	}
	sums, err := candidate.Manifest(manifest)
	if err != nil {
		return res, problem("checksum")
	}
	data, err := get(ctx, base+res.Asset, 512<<20, false)
	if err != nil {
		return res, err
	}
	if candidate.Sum(data) != sums[res.Asset] {
		return res, problem("checksum")
	}
	d, err := candidate.Verify(data, res.Tag, res.Asset)
	if err != nil || !d.Supports(r.Current.Program.Capabilities) {
		return res, problem("capability")
	}
	p := newTransition(installed{res.Repo, sums[res.Asset], d}, selected, manifest)
	now, err := proc.BindReplacement(ctx, opt.StateDir, opt.Base)
	if err != nil || now != selected {
		return res, problem("changed")
	}
	present, err := program(dest)
	if err != nil || !r.Current.verify(present) || !opt.sameProgram(dest) {
		return res, problem("record")
	}
	if opt.Adopt {
		r, err = publishInstallation(dest, r.Current, p, data)
		if err != nil {
			return res, err
		}
		res.Managed = true
	}
	start, err := r.lock(true, true)
	if err != nil {
		return res, err
	}
	defer start.Close()
	if !opt.Adopt {
		r, err = r.stage(p, data)
		if err != nil {
			return res, err
		}
	}
	if err := r.finish(ctx, opt, selected); err != nil {
		return res, err
	}
	res.Installed = true
	return res, nil
}
