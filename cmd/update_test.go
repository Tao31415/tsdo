package cmd

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"tsdo/internal/candidate"
	"tsdo/internal/i18n"
)

type metadataOnly func(*http.Request) (*http.Response, error)

func (f metadataOnly) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestUpdateCommand(t *testing.T) {
	prev := i18n.Current()
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old; i18n.Init(string(prev)) })
	t.Setenv("TSDO_UPDATE_REPO", "sample/release")
	t.Setenv("TSDO_VERSION", "v0.2.0-rc.1")
	n := 0
	http.DefaultTransport = metadataOnly(func(r *http.Request) (*http.Response, error) {
		if !strings.HasSuffix(r.URL.Path, "/releases/latest") {
			t.Fatal("unexpected request")
		}
		n++
		var a []map[string]string
		for _, name := range candidate.Files() {
			a = append(a, map[string]string{"name": name, "browser_download_url": "https://github.com/sample/release/releases/download/v0.2.0/" + name})
		}
		b, _ := json.Marshal(map[string]any{"tag_name": "v0.2.0", "draft": false, "prerelease": false, "assets": a})
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(b))}, nil
	})
	for _, lang := range []string{"en", "zh"} {
		run := func(args ...string) (string, error) {
			cmd := NewRootCmd()
			var out bytes.Buffer
			cmd.SetOut(&out)
			cmd.SetErr(&out)
			cmd.SetArgs(append([]string{"--lang", lang}, args...))
			err := cmd.Execute()
			return out.String(), err
		}
		before := n
		for _, args := range [][]string{{"update", "--version=", "--check"}, {"update", "--version", "latest", "--version", "latest", "--check"}, {"update", "--force"}, {"update", "--check", "--state-dir=a", "--state-dir=b"}, {"uninstall", "--local-port", "12", "--local-port", "13"}, {"uninstall", "--state-dir="}, {"update", "--check", "--version", "v0.1.0"}} {
			if _, err := run(args...); err == nil || n != before {
				t.Fatal("invalid flag reached release source")
			}
		}
		text, err := run("update", "--check", "--force")
		if err != nil || !strings.Contains(text, "v0.2.0") || !strings.Contains(text, "sample/release") || !strings.Contains(text, i18n.T("cli.update.unverified")) || !strings.Contains(text, i18n.T("cli.update.unknown")) || strings.Contains(text, "cli.update.") || n != before+1 {
			t.Fatal("misleading check")
		}
	}
}
