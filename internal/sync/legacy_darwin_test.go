//go:build s50 && arm64

package sync

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"tsdo/internal/core"
	"tsdo/internal/model"
	"tsdo/internal/netx"
)

// The pinned module has no Tailcat membership protocol. Feed only synthetic
// HTTP bodies through pipes to its original TailnetMux. Neither process
// opens a listener or grants membership. Each old request reopens the log.
func TestS50LegacyWire(t *testing.T) {
	for _, name := range []string{"driver", "driver-lite"} {
		t.Run(name, func(t *testing.T) {
			old := os.Getenv("TSDO_S50_LEGACY")
			if !filepath.IsAbs(old) {
				t.Fatal("run test/testdata/s50.sh")
			}
			dir := t.TempDir()
			invoke := func(mode string, input io.Reader) []byte {
				t.Helper()
				cmd := exec.CommandContext(t.Context(), "/usr/bin/sandbox-exec", "-p",
					"(version 1)(allow default)(deny network*)", filepath.Join(old, name), "sync-"+mode)
				cmd.Dir, cmd.Stdin = dir, input
				cmd.Env = []string{"HOME=" + dir, "PATH=/usr/bin:/bin"}
				raw, err := cmd.Output()
				if err != nil {
					t.Fatalf("legacy %s handler failed", mode)
				}
				return raw
			}
			invoke("seed", nil)
			st, err := core.ReadState(filepath.Join(dir, "state", "state.json"))
			if err != nil || st.Format != 1 {
				t.Fatal("missing old replica")
			}
			peer := netx.Peer{Node: st.NodeID, URL: "http://legacy.invalid"}
			var reverse []model.Op
			for i := uint64(1); i <= 9; i++ {
				op := syncOperation("reverse", i, 0)
				op.Fields["title"] = strings.Repeat("b", 1000000)
				reverse = append(reverse, op)
			}
			local := progressEngine(t, reverse...)
			request := func(mode string, input io.Reader) *http.Response {
				t.Helper()
				raw := invoke(mode, input)
				resp, err := http.ReadResponse(bufio.NewReader(bytes.NewReader(raw)), nil)
				if err != nil {
					t.Fatal("legacy response framing")
				}
				return resp
			}
			// A count-only push would exceed even the original request cap.
			big, err := json.Marshal(PushRequest{Node: local.core.NodeID(), Ops: reverse})
			if err != nil || len(big) <= maxMessageBytes {
				t.Fatal("push fixture")
			}
			bad := request("push", bytes.NewReader(big))
			bad.Body.Close()
			if bad.StatusCode != http.StatusBadRequest {
				t.Fatal("legacy request limit not exercised")
			}

			var pushed []int
			var pulls, ranges int
			local.httpc = &http.Client{Transport: testWire(func(r *http.Request) (*http.Response, error) {
				defer r.Body.Close()
				mode := strings.TrimPrefix(r.URL.Path, "/sync/")
				if r.Method != http.MethodPost || r.ContentLength <= 0 || r.ContentLength > maxMessageBytes {
					t.Fatal("invalid outgoing request")
				}
				resp := request(mode, r.Body)
				if resp.StatusCode != http.StatusOK {
					t.Fatal("legacy handler refused bounded request")
				}
				switch mode {
				case "pull", "range":
					// ResponseRecorder does not supply a Content-Length.
					// Measure the complete body independently of HTTP framing.
					raw, err := io.ReadAll(resp.Body)
					resp.Body.Close()
					if err != nil || len(raw) <= maxMessageBytes {
						t.Fatalf("legacy %s: expected oversized response, got %d bytes", mode, len(raw))
					}
					resp.Body = io.NopCloser(bytes.NewReader(raw))
					if mode == "pull" {
						pulls++
					} else {
						ranges++
					}
					t.Logf("legacy %s response: %d bytes", mode, len(raw))
				case "push":
					body, err := r.GetBody()
					if err != nil {
						t.Fatal("missing sent body")
					}
					defer body.Close()
					var sent PushRequest
					if json.NewDecoder(body).Decode(&sent) != nil || len(sent.Ops) == 0 {
						t.Fatal("invalid push")
					}
					pushed = append(pushed, len(sent.Ops))
					t.Logf("new push: %d ops, %d bytes", len(sent.Ops), r.ContentLength)
				default:
					t.Fatal("unexpected endpoint")
				}
				return resp, nil
			})}
			ctx := t.Context()
			// Old range bytes can be decoded. They cannot authorize a repair
			// without a verified prefix from the corresponding ordinary pull.
			base, err := local.normalPull(ctx, peer, local.core.Vector())
			if err != nil || len(base.Prefixes) != 0 || base.Truncated || len(base.Ops) != 9 ||
				base.Vector["reverse"] != 0 || base.Vector["later"] != 9 {
				t.Fatal("legacy pull or failed push changed progress")
			}
			if _, err := local.pullRange(ctx, peer, base, "later", 1); err != errPage || ranges != 0 {
				t.Fatal("missing prefix allowed range repair")
			}
			read := func(node string, want []model.Op) {
				t.Helper()
				var reply RangeResponse
				err := local.post(ctx, peer.URL+"/sync/range", RangeRequest{Node: node, From: 1, To: 9}, &reply)
				if err != nil || reply.Node != peer.Node || reply.Vector[node] != 9 || !reflect.DeepEqual(reply.Ops, want) {
					t.Fatal("legacy range did not preserve full operations")
				}
			}
			read("later", base.Ops)
			if local.core.Vector()["later"] != 0 {
				t.Fatal("mere decoding advanced the log")
			}
			if err := local.syncPeerAddr(ctx, peer); err != nil || pulls != 2 || !slices.Equal(pushed, []int{8, 1}) ||
				!reflect.DeepEqual(local.core.Log.All()["later"], base.Ops) {
				t.Fatal("old pull and bounded reverse push did not converge")
			}
			read("reverse", reverse)
			// Serve the exact old operations from the current handler. Account
			// for vector and proof overhead, including the pre-existing origin.
			for _, route := range []string{"pull", "range"} {
				var got []model.Op
				for _, count := range []int{8, 1} {
					at := uint64(len(got))
					var ops []model.Op
					var size int
					if route == "pull" {
						w := requestProgress(t, local.HandlePull, PullRequest{Node: "reader", Vector: model.VectorClock{"later": at, "reverse": 9}})
						var page PullResponse
						if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &page) != nil || page.Truncated != (at == 0) ||
							page.Vector["later"] != 9 || len(page.Prefixes["later"]) != 64 {
							t.Fatal("invalid new pull")
						}
						ops, size = page.Ops, w.Body.Len()
					} else {
						w := requestProgress(t, local.HandleRange, RangeRequest{Node: "later", From: at + 1, To: 9})
						var page RangeResponse
						if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &page) != nil || page.Vector["later"] != 9 {
							t.Fatal("invalid new range")
						}
						ops, size = page.Ops, w.Body.Len()
					}
					if len(ops) != count || size > maxMessageBytes {
						t.Fatal("new handler exceeded the complete-message budget")
					}
					t.Logf("new %s: %d ops, %d bytes", route, count, size)
					got = append(got, ops...)
				}
				if !reflect.DeepEqual(got, base.Ops) {
					t.Fatal("rebatching lost or changed old operations")
				}
			}
		})
	}
}
