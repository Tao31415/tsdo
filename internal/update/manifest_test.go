package update

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

const fixtureRepo = "sample/project"

func releaseFixture(tag string) map[string]any {
	var assets []map[string]string
	for _, name := range []string{"tsdo-linux-x86_64", "tsdo-macos-arm64", "tsdo-windows-x86_64.exe", "checksums.txt"} {
		assets = append(assets, map[string]string{"name": name, "browser_download_url": "https://github.com/" + fixtureRepo + "/releases/download/" + tag + "/" + name})
	}
	return map[string]any{"assets": assets, "tag_name": tag, "draft": false, "prerelease": strings.Contains(tag, "-rc.")}
}

func mockSource(t *testing.T, reply func(*http.Request) string) {
	t.Helper()
	old := http.DefaultTransport
	http.DefaultTransport = transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Hostname() == "127.0.0.1" && r.URL.Path == "/local/instance" {
			return old.RoundTrip(r)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(reply(r))), Header: make(http.Header)}, nil
	})
	t.Cleanup(func() { http.DefaultTransport = old })
}

func TestUpdateMetadata(t *testing.T) {
	for _, tc := range []struct {
		name, tag, returned string
		valid, available    bool
	}{
		{"default", "", "v0.2.0", true, true}, {"latest", "latest", "v0.2.0", true, true},
		{"explicit", "v0.2.0-rc.10", "v0.2.0-rc.10", true, true},
		{"force-same", "v0.2.0-rc.2", "v0.2.0-rc.2", true, false},
		{"force-lower", "v0.2.0-rc.1", "v0.2.0-rc.1", true, false},
		{"alias", "v0.2.0-rc1", "v0.2.0-rc1", false, false}, {"rc-zero", "v1.0.0-rc.0", "v1.0.0-rc.0", false, false},
		{"leading-zero", "v1.00.0", "v1.00.0", false, false}, {"no-v", "1.0.0", "1.0.0", false, false},
		{"build", "v1.0.0+abc", "v1.0.0+abc", false, false}, {"mismatch", "v1.0.0", "v1.0.1", false, false},
		{"default-rc", "", "v2.0.0-rc.2", false, false}, {"login", "", "v0.1.9", false, false},
		{"explicit-login", "v0.1.4", "v0.1.4", false, false},
		{"draft", "", "v1.0.0", false, false}, {"flag", "", "v1.0.0", false, false},
		{"missing-flag", "", "v1.0.0", false, false}, {"missing-checksums", "", "v1.0.0", false, false},
		{"duplicate", "", "v1.0.0", false, false}, {"external", "", "v1.0.0", false, false},
		{"script", "", "v1.0.0", false, false}, {"trailing", "", "v1.0.0", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			dest := filepath.Join(dir, "tsdo")
			if os.WriteFile(dest, []byte("fixture"), 0700) != nil {
				t.Fatal("fixture")
			}
			meta := releaseFixture(tc.returned)
			a := meta["assets"].([]map[string]string)
			switch tc.name {
			case "draft":
				meta["draft"] = true
			case "flag":
				meta["prerelease"] = true
			case "missing-flag":
				delete(meta, "draft")
			case "missing-checksums":
				meta["assets"] = a[:3]
			case "duplicate":
				a[1] = a[0]
			case "external":
				a[2]["browser_download_url"] = "https://example.invalid/asset"
			case "script":
				meta["assets"] = append(a, map[string]string{"name": "install.sh", "browser_download_url": "https://example.invalid/script"})
			}
			data, _ := json.Marshal(meta)
			n := 0
			mockSource(t, func(r *http.Request) string {
				n++
				if n > 1 || r.URL.Host != "api.github.com" || tc.name == "latest" && !strings.HasSuffix(r.URL.Path, "/latest") {
					t.Error("unexpected download or release lookup")
				}
				if tc.name == "trailing" {
					return string(data) + "{}"
				}
				return string(data)
			})
			r, err := Run(context.Background(), Options{CheckOnly: true, Current: "0.2.0-rc.2", Repo: fixtureRepo, Dest: dest, Tag: tc.tag, Force: true, BeforeSwap: func() error { t.Fatal("unexpected stop"); return nil }})
			if (err == nil) != tc.valid || tc.valid && (n != 1 || r.Tag != tc.returned || r.Available != tc.available || r.Installed) {
				t.Error("wrong release decision")
			}
			files, e := os.ReadDir(dir)
			body, _ := os.ReadFile(dest)
			if e != nil || len(files) != 1 || string(body) != "fixture" {
				t.Fatal("check changed installation")
			}
		})
	}
}

func TestUpdateLargeVersions(t *testing.T) {
	for i := range 4 {
		a := []string{"1", "2", "3", "1"}
		b := slices.Clone(a)
		a[i] = "9223372036854775807"
		b[i] = "9223372036854775808"
		tag := func(s []string) string { return "v" + strings.Join(s[:3], ".") + "-rc." + s[3] }
		if Compare(tag(a), tag(b)) >= 0 || Compare(tag(b), tag(a)) <= 0 {
			t.Errorf("overflow in component %d", i)
		}
	}
}
