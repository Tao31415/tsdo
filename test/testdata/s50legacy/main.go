// Compiled only inside a temporary archive of the unmodified v0.1.4 module.
// Use the old writer for two synthetic origins and the old updater against
// a closed set of local responses. Never use the host configuration.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"tsdo/cmd"
	"tsdo/internal/core"
	"tsdo/internal/model"
	"tsdo/internal/update"
)

const tag = "v0.2.0-rc.1"

func check(ok bool) {
	if !ok {
		os.Exit(1)
	}
}

func seed() {
	var replicas []*core.Core
	var histories [][]model.Op
	for i, side := range []string{"full", "lite"} {
		dir := filepath.Join(side, "state")
		check(os.MkdirAll(filepath.Join(dir, "ops"), 0700) == nil)
		c, err := core.Open(dir)
		check(err == nil)
		c.SetNodeInfo(model.NodeInfo{Hostname: side, Account: side + "@example.invalid", IPs: []string{[]string{"192.0.2.1", "192.0.2.2"}[i]}})
		list := "list-" + side
		_, err = c.Mutate(model.KindListCreate, list, map[string]any{"name": side})
		check(err == nil)
		for _, prefix := range []string{"keep-", "remove-"} {
			_, err = c.Mutate(model.KindTodoCreate, prefix+side, map[string]any{"list_id": list, "title": prefix + side, "notes": "old\r\n", "priority": 1, "done": false, "deleted": false})
			check(err == nil)
		}
		replicas = append(replicas, c)
		histories = append(histories, c.Log.All()[c.NodeID()])
	}
	for i, c := range replicas {
		check(c.ReceiveOps(histories[1-i]).Applied == 3)
	}
}

// Model a legacy writer that did not see the new conversion barrier.
// Both local writes and receipt-free remote appends use the old Core.
func extendHistory(mode string) {
	local, err := core.Open(filepath.Join("full", "state"))
	check(err == nil)
	writer := local
	switch mode {
	case "extend-local":
	case "extend-remote":
		writer, err = core.Open(filepath.Join("lite", "state"))
		check(err == nil)
	case "extend-new":
		check(os.Mkdir("third", 0700) == nil)
		writer, err = core.Open("third")
		check(err == nil)
	default:
		os.Exit(1)
	}
	op, err := writer.Mutate(model.KindListCreate, mode, map[string]any{"name": mode})
	check(err == nil)
	if writer != local {
		check(local.ReceiveOps([]model.Op{op}).Applied == 1)
	}
}

type files struct {
	dir, mode string
	calls     []string
}

func (f *files) RoundTrip(r *http.Request) (*http.Response, error) {
	check(r.Method == http.MethodGet)
	// The old CLI checks for an existing server before replacing itself.
	if f.mode == "cli" && r.URL.String() == "http://127.0.0.1:"+os.Getenv("TSDO_LOCAL_PORT")+"/health" {
		return nil, os.ErrNotExist
	}
	const base = "https://github.com/sample/project/releases/download/" + tag + "/"
	names := []string{"tsdo-macos-arm64", "tsdo-linux-x86_64", "tsdo-windows-x86_64.exe", "checksums.txt"}
	var body []byte
	switch r.URL.String() {
	case "https://api.github.com/repos/sample/project/releases/tags/" + tag:
		f.calls = append(f.calls, "metadata")
		var assets []map[string]string
		for _, name := range names {
			assets = append(assets, map[string]string{"name": name, "browser_download_url": base + name})
		}
		body, _ = json.Marshal(map[string]any{"tag_name": tag, "prerelease": true, "assets": assets})
	case base + names[0], base + names[3]:
		name := filepath.Base(r.URL.Path)
		f.calls = append(f.calls, name)
		b, err := os.ReadFile(filepath.Join(f.dir, name))
		check(err == nil)
		body = b
		if f.mode == "damaged" && name == names[0] {
			body[len(body)-1] ^= 1
		}
	default:
		os.Exit(2)
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(body)), ContentLength: int64(len(body)), Header: make(http.Header), Request: r}, nil
}

func main() {
	if len(os.Args) == 4 && os.Args[1] == "update" && os.Args[2] == "--version" && os.Args[3] == tag {
		http.DefaultTransport = &files{dir: os.Getenv("TSDO_TEST_CANDIDATE"), mode: "cli"}
		if err := cmd.NewRootCmd().Execute(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	check(len(os.Args) == 2)
	mode := os.Args[1]
	if strings.HasPrefix(mode, "sync-") {
		syncFixture(mode)
		return
	}
	if mode == "seed" {
		seed()
		return
	}
	if strings.HasPrefix(mode, "extend-") {
		extendHistory(mode)
		return
	}
	check(mode == "damaged" || mode == "full" || mode == "lite" || mode == "check")
	f := &files{dir: os.Getenv("TSDO_TEST_CANDIDATE"), mode: mode}
	http.DefaultTransport = f
	variant := "full"
	if mode == "lite" {
		variant = mode
	}
	ready := false
	res, err := update.Run(context.Background(), update.Options{
		Repo: "sample/project", Current: "v0.1.4", Variant: variant, Tag: tag, CheckOnly: mode == "check",
		Dest:       filepath.Join(variant, "tsdo"),
		BeforeSwap: func() error { check(mode == "full" && !ready); ready = true; return nil },
	})
	check(res.Tag == tag)
	if mode == "lite" {
		check(err != nil && strings.Contains(err.Error(), "has no asset") && res.Asset == "tsdo-macos-arm64-lite" && !ready && len(f.calls) == 1)
		return
	}
	check(res.Asset == "tsdo-macos-arm64" && res.Available)
	if mode == "check" {
		check(err == nil && !res.Installed && !ready && len(f.calls) == 1)
		return
	}
	check(strings.Join(f.calls, ",") == "metadata,tsdo-macos-arm64,checksums.txt")
	if mode == "damaged" {
		check(err != nil && strings.Contains(strings.ToLower(err.Error()), "mismatch") && !ready && !res.Installed)
		return
	}
	check(err == nil && ready && res.Installed)
}
