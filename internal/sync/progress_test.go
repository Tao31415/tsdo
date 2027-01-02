package sync

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"tsdo/internal/core"
	"tsdo/internal/model"
	"tsdo/internal/netx"
	"tsdo/internal/opstore"
)

type testWire func(*http.Request) (*http.Response, error)

func (wire testWire) RoundTrip(r *http.Request) (*http.Response, error) { return wire(r) }

func syncOperation(node string, seq uint64, lead int64) model.Op {
	return model.Op{ID: fmt.Sprintf("%s:%d", node, seq), Node: node, Seq: seq, Kind: model.KindTodoUpdate, Target: "item", Fields: map[string]any{"title": "sample"}, HLC: model.HLC{Node: node, Wall: time.Now().UnixMilli() + lead}}
}

func progressEngine(t *testing.T, ops ...model.Op) *Engine {
	t.Helper()
	dir := t.TempDir()
	if _, err := core.Open(dir); err != nil {
		t.Fatal("create replica")
	}
	// Build legacy history before opening the real engine. No modification
	// to the system clock or to the receiver's write checks.
	lg, err := opstore.Open(filepath.Join(dir, "ops"), false)
	if err != nil {
		t.Fatal("open fixture")
	}
	for _, op := range ops {
		if lg.Append(op) != nil {
			t.Fatal("history fixture")
		}
	}
	c, err := core.Open(dir)
	if err != nil {
		t.Fatal("replay fixture")
	}
	return New(c, nil, time.Second, nil)
}

func connectProgress(t *testing.T, local, other *Engine, intercept func(*http.Request, *httptest.ResponseRecorder)) netx.Peer {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /sync/pull", other.HandlePull)
	mux.HandleFunc("POST /sync/push", other.HandlePush)
	mux.HandleFunc("POST /sync/range", other.HandleRange)
	local.httpc = &http.Client{Transport: testWire(func(r *http.Request) (*http.Response, error) {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if intercept != nil {
			intercept(r, w)
		}
		if r.ContentLength > 8<<20 || w.Body.Len() > 8<<20 {
			t.Error("complete message exceeded 8 MiB")
		}
		return w.Result(), nil
	})}
	return netx.Peer{URL: "http://replica.invalid", Node: other.core.NodeID()}
}

func TestProgressDuplex(t *testing.T) {
	for _, n := range []int{499, 500, 501} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var ops []model.Op
				for i := 1; i <= n; i++ {
					ops = append(ops, syncOperation("ahead", uint64(i), 300001))
				}
				ops = append(ops, syncOperation("later", 1, 0))
				remote := progressEngine(t, ops...)
				local := progressEngine(t, syncOperation("reverse", 1, 0))
				reads := 0
				p := connectProgress(t, local, remote, func(r *http.Request, w *httptest.ResponseRecorder) {
					if r.URL.Path != "/sync/push" {
						reads++
					}
				})
				if err := local.syncPeerAddr(t.Context(), p); err != nil {
					t.Fatalf("reachable source reported unavailable: %v", err)
				}
				if local.core.Vector()["later"] != 1 || local.core.Vector()["ahead"] != 0 || remote.core.Vector()["reverse"] != 1 || reads > maxRounds {
					t.Fatal("blocked source starved another direction or exceeded read budget")
				}
				delays := local.Status().Peers[0].Delays
				if len(delays) != 1 || delays[0].Source != "ahead" || delays[0].Reason != "clock_skew" || delays[0].From != 1 || delays[0].To != uint64(n) {
					t.Fatal("missing clock delay")
				}
				if len(local.core.Warnings()) != 1 {
					t.Fatal("clock warning was not aggregated")
				}
				time.Sleep(time.Millisecond)
				if err := local.syncPeerAddr(t.Context(), p); err != nil || local.core.Vector()["ahead"] != uint64(n) || len(local.core.Warnings()) != 0 || len(local.Status().Peers[0].Delays) != 0 {
					t.Fatal("failed to recover at inclusive boundary")
				}
			})
		})
	}
}

func TestProgressBytes(t *testing.T) {
	for _, direction := range []string{"pull", "push", "range"} {
		t.Run(direction, func(t *testing.T) {
			var ops []model.Op
			for i := 1; i <= 9; i++ {
				op := syncOperation("large", uint64(i), 0)
				op.Fields["title"] = strings.Repeat("a", 1000000)
				ops = append(ops, op)
			}
			src, dst := progressEngine(t, ops...), progressEngine(t)
			if direction == "range" {
				w := requestProgress(t, src.HandleRange, RangeRequest{Node: "large", From: 1, To: 9})
				var res RangeResponse
				if w.Code != 200 || w.Body.Len() > 8<<20 || json.Unmarshal(w.Body.Bytes(), &res) != nil || len(res.Ops) != 8 {
					t.Fatal("range did not stop at eighth complete operation")
				}
				return
			}
			local, remote := dst, src
			if direction == "push" {
				local, remote = src, dst
			}
			var counts []int
			p := connectProgress(t, local, remote, func(r *http.Request, w *httptest.ResponseRecorder) {
				if r.URL.Path != "/sync/"+direction {
					return
				}
				var batch struct{ Ops []json.RawMessage }
				if direction == "push" {
					body, _ := r.GetBody()
					defer body.Close()
					json.NewDecoder(body).Decode(&batch)
				} else {
					json.Unmarshal(w.Body.Bytes(), &batch)
				}
				counts = append(counts, len(batch.Ops))
			})
			if err := local.syncPeerAddr(t.Context(), p); err != nil || dst.core.Vector()["large"] != 9 || fmt.Sprint(counts) != "[8 1]" {
				t.Fatal("8-plus-1 delivery failed")
			}
		})
	}
}

func requestProgress(t *testing.T, handle http.HandlerFunc, input any) *httptest.ResponseRecorder {
	t.Helper()
	data, err := json.Marshal(input)
	if err != nil {
		t.Fatal("encode fixture")
	}
	w := httptest.NewRecorder()
	handle(w, httptest.NewRequestWithContext(context.Background(), "POST", "/", bytes.NewReader(data)))
	return w
}

func TestProgressPushLimits(t *testing.T) {
	for _, count := range []int{500, 501} {
		dst := progressEngine(t)
		var ops []model.Op
		for i := 1; i <= count; i++ {
			ops = append(ops, syncOperation("src", uint64(i), 0))
		}
		w := requestProgress(t, dst.HandlePush, PushRequest{Node: "peer", Ops: ops})
		if count == 500 && (w.Code != 200 || dst.core.Vector()["src"] != 500) || count == 501 && (w.Code < 400 || len(dst.core.Vector()) != 0) {
			t.Error("invalid operation-count boundary")
		}
	}
	for _, extra := range []int{0, 1} {
		dst := progressEngine(t)
		req := PushRequest{Node: "peer", Ops: []model.Op{syncOperation("src", 1, 0)}}
		req.Ops[0].Fields["title"] = ""
		b, _ := json.Marshal(req)
		req.Ops[0].Fields["title"] = strings.Repeat("b", (8<<20)-len(b)+extra)
		w := requestProgress(t, dst.HandlePush, req)
		if extra == 0 && (w.Code != 200 || dst.core.Vector()["src"] != 1) || extra == 1 && (w.Code < 400 || len(dst.core.Vector()) != 0) {
			t.Error("invalid byte boundary")
		}
	}
}

func TestProgressRangeGuards(t *testing.T) {
	for _, fault := range []string{"peer", "source", "sequence", "tip", "prefix", "range vector", "cancel", "missing proof", "revoked before range"} {
		t.Run(fault, func(t *testing.T) {
			local := progressEngine(t, syncOperation("reverse", 1, 0))
			remote := progressEngine(t, syncOperation("ahead", 1, 600000), syncOperation("later", 1, 0))
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			pushed, ranged := false, false
			p := connectProgress(t, local, remote, func(r *http.Request, w *httptest.ResponseRecorder) {
				switch r.URL.Path {
				case "/sync/push":
					pushed = true
				case "/sync/pull":
					var pull PullResponse
					json.Unmarshal(w.Body.Bytes(), &pull)
					pull.Ops = pull.Ops[:1]
					pull.Truncated = true
					if fault == "missing proof" {
						delete(pull.Prefixes, "later")
					}
					if fault == "prefix" {
						pull.Prefixes["later"] = strings.Repeat("f", 64)
					}
					if fault == "revoked before range" {
						cancel()
					}
					w.Body.Reset()
					json.NewEncoder(w.Body).Encode(pull)
				case "/sync/range":
					ranged = true
					var page RangeResponse
					json.Unmarshal(w.Body.Bytes(), &page)
					switch fault {
					case "peer":
						page.Node = "different"
					case "source":
						page.Ops[0] = syncOperation("wrong", 1, 0)
					case "sequence":
						page.Ops[0].Seq++
					case "tip":
						page.Ops[0].Target = "different"
					case "range vector":
						page.Vector["later"] = 0
					case "cancel":
						cancel()
					}
					w.Body.Reset()
					json.NewEncoder(w.Body).Encode(page)
				}
			})
			if err := local.syncPeerAddr(ctx, p); err == nil || pushed || local.core.Vector()["later"] != 0 || local.core.Vector()["wrong"] != 0 {
				t.Fatal("unverified range merged or authorized reverse push")
			}
			if (fault == "missing proof" || fault == "revoked before range") == ranged {
				t.Fatal("incorrect range admission")
			}
		})
	}
}

func TestProgressSingleOversize(t *testing.T) {
	huge := syncOperation("big", 1, 0)
	huge.Fields["title"] = strings.Repeat("x", 8<<20)
	for _, direction := range []string{"push", "pull"} {
		src := progressEngine(t, huge, syncOperation("small", 1, 0))
		dst := progressEngine(t, syncOperation("reverse", 1, 0))
		local, other := dst, src
		if direction == "push" {
			local, other = src, dst
		}
		p := connectProgress(t, local, other, nil)
		if err := local.syncPeerAddr(t.Context(), p); err != nil {
			t.Fatalf("%s oversize: conflict=%v,invalid=%v,tooLarge=%v", direction, err == errConflict, err == errPage, err == errTooLarge)
		}
		if dst.core.Vector()["big"] != 0 || dst.core.Vector()["small"] != 1 || src.core.Vector()["reverse"] != 1 {
			t.Fatal("oversize suppressed safe origin or moved missing vector")
		}
		peers := local.Status().Peers
		if len(peers) != 1 || len(peers[0].Delays) != 1 || peers[0].Delays[0] != (model.SyncDelay{Direction: direction, Source: "big", From: 1, To: 1, Reason: "size"}) {
			t.Fatal("oversized position not reported")
		}
	}
}

func TestProgressExactEncoding(t *testing.T) {
	src := progressEngine(t, syncOperation("a", 1, 0), syncOperation("b", 1, 0))
	for _, mode := range []string{"push", "pull", "range"} {
		t.Run(mode, func(t *testing.T) {
			ops := []model.Op{syncOperation("a", 2, 0), syncOperation("b", 2, 0)}
			ops[0].Fields["title"] = "\u2028<&>"
			ops[1].Fields["title"] = ""
			var msg any
			switch mode {
			case "push":
				msg = PushRequest{Node: src.core.NodeID(), Ops: ops, Prefixes: src.core.Log.Prefixes(beforeBatch(ops))}
			case "range":
				msg = RangeResponse{Node: "peer", Vector: model.VectorClock{"a": 2, "b": 2}, Ops: ops}
			case "pull":
				msg = PullResponse{Node: "peer", Vector: model.VectorClock{"a": 2, "b": 2}, Prefixes: map[string]string{"a": "sample"}, Ops: ops}
			}
			raw, _ := json.Marshal(msg)
			for _, extra := range []int{0, 1} {
				ops[1].Fields["title"] = strings.Repeat("q", (8<<20)-len(raw)+extra)
				var result any
				var n int
				var err error
				switch v := msg.(type) {
				case PushRequest:
					var out PushRequest
					out, err = src.pushBatch(v.Ops)
					n, result = len(out.Ops), out
				case RangeResponse:
					err = fitRange(&v)
					n, result = len(v.Ops), v
				case PullResponse:
					err = fitPull(&v)
					n, result = len(v.Ops), v
					if v.Truncated != (extra == 1) {
						t.Fatal("wrong truncation flag")
					}
				}
				data, _ := json.Marshal(result)
				if err != nil || n != 2-extra || len(data) > 8<<20 || extra == 0 && len(data) != 8<<20 {
					t.Fatalf("wrong complete-message limit (%d entries, %d bytes)", n, len(data))
				}
			}
		})
	}
	tooBig := PullResponse{Prefixes: map[string]string{"source": strings.Repeat("x", 8<<20)}}
	if fitPull(&tooBig) != errTooLarge {
		t.Fatal("metadata limit ignored")
	}
}

func TestProgressReverseBlocked(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var ops []model.Op
		for i := 1; i <= 500; i++ {
			ops = append(ops, syncOperation("ahead", uint64(i), 300001))
		}
		local := progressEngine(t, append(ops, syncOperation("ok", 1, 0))...)
		remote := progressEngine(t)
		p := connectProgress(t, local, remote, nil)
		if err := local.syncPeerAddr(t.Context(), p); err != nil || remote.core.Vector()["ahead"] != 0 || remote.core.Vector()["ok"] != 1 {
			t.Fatal("blocked reverse prefix starved later source")
		}
		local.contactForTest(p)
		st := local.Status().Peers[0]
		if !st.Online || st.LastErr != "" || len(st.Delays) != 1 || st.Delays[0].Reason != "pending" {
			t.Fatal("reachable with unknown remote cause misreported")
		}
		time.Sleep(time.Millisecond)
		if err := local.syncPeerAddr(t.Context(), p); err != nil || remote.core.Vector()["ahead"] != 500 || len(local.Status().Peers[0].Delays) != 0 {
			t.Fatal("reverse progress not cleared")
		}
	})
}

func (e *Engine) contactForTest(p netx.Peer) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.recordLocked(e.stateLocked(p), nil)
}

func TestProgressRangeBudgetAndFairness(t *testing.T) {
	ops := make([]model.Op, 0, 600)
	for i := 1; i <= 500; i++ {
		ops = append(ops, syncOperation("ahead", uint64(i), 600000))
	}
	for i := range 45 {
		ops = append(ops, syncOperation(fmt.Sprintf("healthy%02d", i), 1, 0))
	}
	local, remote := progressEngine(t), progressEngine(t, ops...)
	reads := 0
	p := connectProgress(t, local, remote, func(r *http.Request, _ *httptest.ResponseRecorder) {
		if r.URL.Path != "/sync/push" {
			reads++
		}
	})
	for range 2 {
		reads = 0
		if err := local.syncPeerAddr(t.Context(), p); err != nil || reads > maxRounds {
			t.Fatal("range reads exceeded cycle budget")
		}
	}
	if len(local.core.Vector()) != 45 || local.core.Vector()["ahead"] != 0 {
		t.Fatal("healthy origins starved across bounded cycles")
	}
}

func TestProgressCompleteBody(t *testing.T) {
	e := progressEngine(t)
	for _, tail := range []string{"{}", strings.Repeat(" ", 8<<20)} {
		raw, _ := json.Marshal(PushRequest{Node: "sender", Ops: []model.Op{syncOperation("src", 1, 0)}})
		w := httptest.NewRecorder()
		e.HandlePush(w, httptest.NewRequest("POST", "/", strings.NewReader(string(raw)+tail)))
		if w.Code != 400 || len(e.core.Vector()) != 0 {
			t.Fatal("trailing bytes escaped body budget")
		}
	}
}

func TestProgressMetadataNoContact(t *testing.T) {
	e := progressEngine(t)
	e.httpc = &http.Client{Transport: testWire(func(*http.Request) (*http.Response, error) { t.Fatal("oversized request sent"); return nil, nil })}
	err := e.post(t.Context(), "http://replica.invalid/sync/pull", PullRequest{Prefixes: map[string]string{"origin": strings.Repeat("x", 8<<20)}}, nil)
	if err != errLocalSize {
		t.Fatal("local cap did not stop request")
	}
	e.mu.Lock()
	e.recordLocked(e.stateLocked(netx.Peer{Node: "peer"}), err)
	e.mu.Unlock()
	st := e.Status().Peers[0]
	if st.Online || st.LastOK != "" || st.LastErr != "" {
		t.Fatal("invented network result")
	}
}

func TestProgressLegacyLargePull(t *testing.T) {
	// Older senders bounded the operation count only. Retain the existing
	// response decoder for compatibility, while enforcing our own send cap.
	op := syncOperation("legacy", 1, 0)
	op.Fields["title"] = strings.Repeat("v", 8<<20)
	remote := progressEngine(t, op)
	dst := progressEngine(t)
	p := connectProgress(t, dst, remote, nil)
	dst.httpc.Transport = testWire(func(r *http.Request) (*http.Response, error) {
		w := httptest.NewRecorder()
		vc := remote.core.Vector()
		json.NewEncoder(w).Encode(PullResponse{Node: p.Node, Vector: vc, Prefixes: remote.core.Log.Prefixes(vc), Ops: []model.Op{op}})
		return w.Result(), nil
	})
	if err := dst.syncPeerAddr(t.Context(), p); err != nil || dst.core.Vector()["legacy"] != 1 {
		t.Fatal("legacy complete row was lost")
	}
	newPage := requestProgress(t, dst.HandlePull, PullRequest{Node: "reader"})
	var page PullResponse
	if newPage.Code != 200 || newPage.Body.Len() > maxMessageBytes || json.Unmarshal(newPage.Body.Bytes(), &page) != nil || !page.Truncated || len(page.Ops) != 0 || page.Vector["legacy"] != 1 {
		t.Fatal("oversized legacy record truncated or advertised as delivered")
	}
}

func TestProgressEmptyPullBudget(t *testing.T) {
	// An up-to-date peer still needs the full vector and the longer
	// "false" flag. The last byte cannot be borrowed from "true".
	for _, extra := range []int{0, 1} {
		page := PullResponse{Ops: []model.Op{}, Prefixes: map[string]string{"source": ""}}
		raw, err := json.Marshal(page)
		if err != nil {
			t.Fatal(err)
		}
		page.Prefixes["source"] = strings.Repeat("a", maxMessageBytes-len(raw)+extra)
		err = fitPull(&page)
		if extra == 1 {
			if err != errTooLarge {
				t.Fatal("over-budget empty pull accepted")
			}
			continue
		}
		raw, marshalErr := json.Marshal(page)
		if err != nil || marshalErr != nil || len(raw) != maxMessageBytes || page.Truncated {
			t.Fatal("exact empty pull was not preserved")
		}
	}
}
