package cmd

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"tsdo/internal/apiclient"
	"tsdo/internal/config"
	"tsdo/internal/core"
	"tsdo/internal/model"
	"tsdo/internal/proc"
)

// Exercise the actual daemon, including directory ownership and shutdown.
func startLocal(t *testing.T, dir string) (*apiclient.Client, config.Config, func()) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	cfg := testConfig(t, dir, "http://"+ln.Addr().String())
	cfg.Hostname = "test-device"
	ln.Close()
	done := make(chan error, 1)
	go func() { done <- runServer(cfg) }()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	for {
		select {
		case err := <-done:
			t.Fatalf("local startup failed: %v", err)
		case <-ctx.Done():
			t.Fatal("timed out starting local server")
		case <-time.After(10 * time.Millisecond):
			base, err := proc.Probe(ctx, dir, cfg.LocalURL())
			if err != nil || base == "" {
				continue
			}
			stopped := false
			stop := func() {
				if stopped {
					return
				}
				if err := stopServer(cfg, true, 5*time.Second); err != nil {
					t.Fatal(err)
				}
				stopped = true
				if err := <-done; err != nil {
					t.Fatal(err)
				}
			}
			t.Cleanup(stop)
			return apiclient.New(base), cfg, stop
		}
	}
}

func TestOfflineStartup(t *testing.T) {
	for _, tc := range []string{"upgrade", "empty"} {
		t.Run(tc, func(t *testing.T) {
			dir := t.TempDir()
			legacy := filepath.Join(dir, "tsnet")
			var origin string
			if tc == "upgrade" {
				c, err := core.Open(dir)
				if err != nil {
					t.Fatal(err)
				}
				origin = c.NodeID()
				if _, err = c.Mutate(model.KindTodoCreate, "old", map[string]any{"title": "offline"}); err != nil {
					t.Fatal(err)
				}
				// A non-directory here would break any attempt to initialize tsnet.
				if err = os.WriteFile(legacy, []byte("untouched"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			cl, _, _ := startLocal(t, dir)
			h, err := cl.GetHealth()
			if err != nil || !h.OK || h.Net.Mode != "local" || h.Net.State != "offline" || h.Node == "" || (origin != "" && h.Node != origin) {
				t.Fatal("unexpected offline health or changed origin", err)
			}
			if _, err = cl.CreateTodo("", "new", "", 2, ""); err != nil {
				t.Fatal(err)
			}
			for range 2 {
				status := groupStatus(t, cl)
				if status.State != "independent" || status.Role != "" || status.ID != "" || len(status.Members) != 0 {
					t.Fatal("browsing must show an independent replica")
				}
			}
			if err = cl.SyncNow(); err == nil {
				t.Fatal("offline sync reported success")
			}
			todos, err := cl.GetTodos("", true)
			if err != nil {
				t.Fatal(err)
			}
			if tc == "upgrade" {
				if b, err := os.ReadFile(legacy); err != nil || string(b) != "untouched" || len(todos) != 2 {
					t.Fatal("lost legacy data", err)
				}
			} else if _, err := os.Lstat(legacy); !os.IsNotExist(err) || len(todos) != 1 {
				t.Fatal("created legacy state or lost new todo")
			}
		})
	}
}

type groupView struct {
	PreviousGroup bool   `json:"previous_group"`
	State         string `json:"state"`
	ID            string `json:"id"`
	Role          string `json:"role"`
	Version       uint64 `json:"version"`
	MemberID      string `json:"member_id"`
	Members       []struct {
		ID   string `json:"id"`
		Node string `json:"node"`
		Role string `json:"role"`
	} `json:"members"`
}

func groupStatus(t *testing.T, cl *apiclient.Client) groupView {
	t.Helper()
	res, err := cl.HC.Get(cl.Base + "/group")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var v groupView
	if res.StatusCode != http.StatusOK || json.NewDecoder(res.Body).Decode(&v) != nil {
		t.Fatal("could not read group status", res.StatusCode)
	}
	return v
}

func groupAction(cl *apiclient.Client, path, body string) int {
	res, err := cl.HC.Post(cl.Base+"/group/"+path, "application/json", strings.NewReader(body))
	if err != nil {
		return 0
	}
	defer res.Body.Close()
	io.Copy(io.Discard, res.Body)
	return res.StatusCode
}

func snapshot(t *testing.T, cl *apiclient.Client) core.Snapshot {
	t.Helper()
	res, err := cl.HC.Get(cl.EventURL())
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	s := bufio.NewScanner(res.Body)
	var snap core.Snapshot
	if !s.Scan() || s.Text() != "event: snapshot" || !s.Scan() || json.Unmarshal([]byte(strings.TrimPrefix(s.Text(), "data: ")), &snap) != nil {
		t.Fatal("missing snapshot")
	}
	return snap
}

func TestCreateGroupOnce(t *testing.T) {
	dir := t.TempDir()
	cl, cfg, stop := startLocal(t, dir)
	todo, err := cl.CreateTodo("", "before", "", 2, "")
	if err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, cl)
	for _, invalid := range []string{`{"node":"` + before.Node + `","role":"admin"}`, "null", "[]", "{}{}", ""} {
		if groupAction(cl, "create", invalid) != http.StatusBadRequest {
			t.Fatal("group creation must take only an empty object")
		}
	}
	if res, err := cl.HC.Post(cfg.LocalURL()+"/group/create", "application/json", strings.NewReader("{}")); err != nil {
		t.Fatal(err)
	} else {
		res.Body.Close()
		if res.StatusCode != http.StatusPreconditionFailed {
			t.Fatal("unbound create was not refused")
		}
	}
	req, err := http.NewRequest(http.MethodPost, cl.Base+"/group/create", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	resp, err := cl.HC.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatal("cross-origin browser request accepted")
	}
	ready := make(chan struct{})
	results := make(chan int, 12)
	for range cap(results) {
		go func() { <-ready; results <- groupAction(cl, "create", "{}") }()
	}
	close(ready)
	created := 0
	for range cap(results) {
		switch code := <-results; code {
		case http.StatusCreated:
			created++
		case http.StatusConflict:
		default:
			t.Errorf("create returned %d", code)
		}
	}
	if created != 1 {
		t.Fatal("successful creates", created)
	}
	g := groupStatus(t, cl)
	if g.State != "active" || g.Role != "admin" || g.Version != 1 || g.ID == "" ||
		g.MemberID == "" || g.MemberID == before.Node || g.MemberID == g.ID ||
		len(g.Members) != 1 || g.Members[0].Node != before.Node ||
		g.Members[0].ID != g.MemberID || g.Members[0].Role != "admin" {
		t.Fatal("expected the local replica as sole administrator of version 1")
	}
	stop()
	cl, _, _ = startLocal(t, dir)
	if groupAction(cl, "create", "{}") != http.StatusConflict || !reflect.DeepEqual(g, groupStatus(t, cl)) {
		t.Fatal("restart or repeat create changed membership")
	}
	if _, err = cl.PatchTodo(todo.ID, map[string]any{"title": "after"}); err != nil {
		t.Fatal(err)
	}
	after := snapshot(t, cl)
	if before.Node != after.Node || after.Vector[before.Node] != before.Vector[before.Node]+1 || len(after.Todos) != 1 || after.Todos[0].Str("title") != "after" {
		t.Fatal("group management changed history or consumed an operation number")
	}
}

func endRequest(g groupView, confirm bool) string {
	b, _ := json.Marshal(map[string]any{"id": g.ID, "version": g.Version, "confirm": confirm})
	return string(b)
}

func TestEndGroup(t *testing.T) {
	for _, tc := range []string{"empty", "upgrade"} {
		t.Run(tc, func(t *testing.T) {
			dir := t.TempDir()
			if tc == "upgrade" {
				old, err := core.Open(dir)
				if err != nil {
					t.Fatal(err)
				}
				old.SetNodeInfo(model.NodeInfo{Hostname: "legacy", Account: "sample@example.invalid", IPs: []string{"192.0.2.7"}})
				if _, err = old.Mutate(model.KindTodoCreate, "old", map[string]any{"title": "legacy"}); err != nil {
					t.Fatal(err)
				}
				if err = os.Mkdir(filepath.Join(dir, "tsnet"), 0700); err != nil {
					t.Fatal(err)
				}
				if err = os.WriteFile(filepath.Join(dir, "tsnet", "tailscaled.state"), []byte("test-only"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			cl, _, stop := startLocal(t, dir)
			if _, err := cl.CreateTodo("", "local", "", 1, ""); err != nil {
				t.Fatal(err)
			}
			before := snapshot(t, cl)
			if groupAction(cl, "create", "{}") != 201 {
				t.Fatal("create failed")
			}
			g := groupStatus(t, cl)
			stop()
			cl, _, stop = startLocal(t, dir)
			if !reflect.DeepEqual(g, groupStatus(t, cl)) {
				t.Fatal("membership lost")
			}
			wrong := g
			wrong.ID = before.Node
			stale := g
			stale.Version++
			for _, invalid := range []string{"{}", endRequest(g, false), endRequest(wrong, true), endRequest(stale, true), endRequest(g, true) + "{}", strings.Replace(endRequest(g, true), `"confirm":true`, `"confirm":false,"confirm":true`, 1)} {
				if code := groupAction(cl, "end", invalid); (code != 400 && code != 409) || !reflect.DeepEqual(g, groupStatus(t, cl)) {
					t.Fatal("invalid or unconfirmed end must not change the group", code)
				}
			}
			if groupAction(cl, "end", endRequest(g, true)) != 200 {
				t.Fatal("confirmed end failed")
			}
			stop()
			cl, _, _ = startLocal(t, dir)
			status := groupStatus(t, cl)
			if status.State != "independent" || status.Role != "" || status.MemberID != "" || len(status.Members) != 0 || !status.PreviousGroup {
				t.Fatal("ending must drop membership and preserve group history")
			}
			if _, err := cl.CreateTodo("", "still offline", "", 1, ""); err != nil {
				t.Fatal(err)
			}
			after := snapshot(t, cl)
			if after.Node != before.Node || after.Vector[after.Node] != before.Vector[before.Node]+1 || len(after.Todos) != len(before.Todos)+1 {
				t.Fatal("ending changed local history or numbering")
			}
			if groupAction(cl, "create", "{}") != 201 {
				t.Fatal("could not create a new group")
			}
			next := groupStatus(t, cl)
			if next.ID == g.ID || next.MemberID == g.MemberID || groupAction(cl, "end", endRequest(g, true)) != 409 || !reflect.DeepEqual(next, groupStatus(t, cl)) {
				t.Fatal("stale confirmation affected a different group")
			}
		})
	}
}

func TestGroupRemoval(t *testing.T) {
	for _, tc := range []string{"active", "ended", "missing", "lost-directory", "lost-proof", "wrong-proof", "truncated", "wrong-origin", "bad-signature", "lost-membership", "bad-end", "link"} {
		t.Run(tc, func(t *testing.T) {
			dir := t.TempDir()
			cl, cfg, stop := startLocal(t, dir)
			if _, err := cl.CreateTodo("", "unsynced", "", 1, ""); err != nil {
				t.Fatal(err)
			}
			if groupAction(cl, "create", "{}") != 201 {
				t.Fatal("create failed")
			}
			g := groupStatus(t, cl)
			if tc == "ended" || tc == "bad-end" {
				if groupAction(cl, "end", endRequest(g, true)) != 200 {
					t.Fatal("end failed")
				}
			}
			stop()
			path := filepath.Join(dir, "group.json")
			record, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			// Fault injection uses the persisted sample. Observe all results
			// through the daemon and the actual uninstall command.
			switch tc {
			case "lost-proof":
				if err = os.Remove(filepath.Join(dir, "group", "replica.key")); err != nil {
					t.Fatal(err)
				}
			case "wrong-proof":
				if err = os.WriteFile(filepath.Join(dir, "group", "replica.key"), make([]byte, 32), 0600); err != nil {
					t.Fatal(err)
				}
			case "lost-directory":
				if err = os.RemoveAll(filepath.Join(dir, "group")); err != nil {
					t.Fatal(err)
				}
			case "missing", "link":
				if err = os.Remove(path); err != nil {
					t.Fatal(err)
				}
				if tc == "link" {
					target := filepath.Join(t.TempDir(), "external")
					if err = os.WriteFile(target, record, 0600); err != nil {
						t.Fatal(err)
					}
					if err = os.Symlink(target, path); err != nil {
						t.Skip("symlinks unavailable")
					}
				}
			case "active", "ended":
			default:
				var fields map[string]json.RawMessage
				if json.Unmarshal(record, &fields) != nil {
					t.Fatal("bad fixture")
				}
				switch tc {
				case "truncated":
					record = record[:len(record)/2]
				case "wrong-origin":
					record = bytes.Replace(record, []byte(g.Members[0].Node), []byte("other"), 1)
				case "lost-membership", "bad-signature", "bad-end":
					key := map[string]string{"lost-membership": "member_seed", "bad-signature": "signature", "bad-end": "end_signature"}[tc]
					value := fields[key]
					if len(value) < 3 {
						t.Fatal("missing fault target")
					}
					mutated := bytes.Clone(value)
					mutated[1] = 'A'
					if value[1] == 'A' {
						mutated[1] = 'B'
					}
					record = bytes.Replace(record, value, mutated, 1)
				}
				if err = os.WriteFile(path, record, 0600); err != nil {
					t.Fatal(err)
				}
			}
			if tc != "active" && tc != "ended" {
				cl, cfg, stop = startLocal(t, dir)
				v := groupStatus(t, cl)
				if v.State != "unavailable" || v.Role != "" || groupAction(cl, "create", "{}") != 503 || groupAction(cl, "end", endRequest(g, true)) != 503 {
					t.Fatal("unverifiable group allowed changes")
				}
				if _, err = cl.CreateTodo("", "recoverable", "", 1, ""); err != nil {
					t.Fatal(err)
				}
				stop()
			}
			root := NewRootCmd()
			root.SetArgs([]string{"uninstall", "--yes", "--lang", "en", "--state-dir", dir, "--local-port", strconv.Itoa(cfg.LocalPort)})
			err = root.Execute()
			if tc == "ended" {
				if err != nil {
					t.Fatal(err)
				}
				if _, err = os.Stat(dir); !os.IsNotExist(err) {
					t.Fatal("ended replica was not removed")
				}
				return
			}
			if err == nil {
				t.Fatal("uninstall bypassed group check")
			}
			if tc == "active" && !strings.Contains(err.Error(), "devices end") {
				t.Fatal("expected actionable end-group guidance")
			}
			cl, _, _ = startLocal(t, dir)
			todos, err := cl.GetTodos("", true)
			want := 2
			if tc == "active" {
				want = 1
			}
			if err != nil || len(todos) != want {
				t.Fatal("lost edits on refused uninstall")
			}
		})
	}
}

func TestDevicesCLI(t *testing.T) {
	cl, cfg, _ := startLocal(t, t.TempDir())
	run := func(cfg config.Config, lang, action, input string, success bool, expected string) {
		t.Helper()
		root := NewRootCmd()
		var output bytes.Buffer
		root.SetOut(&output)
		root.SetErr(&output)
		root.SetIn(strings.NewReader(input))
		args := []string{"devices", "--lang", lang, "--state-dir", cfg.StateDir, "--local-port", strconv.Itoa(cfg.LocalPort)}
		if action != "" {
			args = append(args, action)
		}
		root.SetArgs(args)
		err := root.Execute()
		if err != nil {
			output.WriteString(err.Error())
		}
		if (err == nil) != success || !strings.Contains(output.String(), expected) {
			t.Fatalf("%s devices %s: expected success=%v and %q", lang, action, success, expected)
		}
	}
	for _, lang := range []string{"en", "zh"} {
		tr := func(en, zh string) string {
			if lang == "zh" {
				return zh
			}
			return en
		}
		run(cfg, lang, "", "", true, tr("Add device", "添加设备"))
		run(cfg, lang, "join", "", false, tr("unavailable", "尚未开放"))
		wrong := cfg
		wrong.StateDir = t.TempDir()
		run(wrong, lang, "create", "", false, "--state-dir")
		if groupStatus(t, cl).State != "independent" {
			t.Fatal("view, join or wrong directory created a group")
		}
		run(cfg, lang, "create", "", true, tr("Administrator", "管理设备"))
		g := groupStatus(t, cl)
		run(cfg, lang, "create", "", false, tr("already", "已在"))
		run(wrong, lang, "end", "y\n", false, "--state-dir")
		run(cfg, lang, "end", "n\n", true, tr("Cancelled", "已取消"))
		run(cfg, lang, "end", "", true, tr("Cancelled", "已取消"))
		if !reflect.DeepEqual(g, groupStatus(t, cl)) {
			t.Fatal("cancellation changed membership")
		}
		run(cfg, lang, "end", "y\n", true, tr("ended", "已结束"))
		if groupStatus(t, cl).State != "independent" {
			t.Fatal("confirmation missing")
		}
	}
}

// Test public outputs with keys generated solely for this temporary replica.
// Check for their presence in memory, never include response bodies or keys
// in test failure messages.
func TestGroupPrivacy(t *testing.T) {
	dir := t.TempDir()
	var logs bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&logs)
	defer log.SetOutput(prev)
	cl, cfg, stop := startLocal(t, dir)
	if groupAction(cl, "create", "{}") != http.StatusCreated {
		t.Fatal("create failed")
	}
	if _, err := cl.CreateTodo("", "local", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	read := func(path string) []byte {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, path))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	var r struct {
		Seed []byte `json:"member_seed"`
	}
	if json.Unmarshal(read("group.json"), &r) != nil || len(r.Seed) == 0 {
		t.Fatal("missing sample")
	}
	proof := read("group/replica.key")
	if bytes.Equal(proof, r.Seed) || len(proof) == 0 {
		t.Fatal("proof and member must be distinct")
	}
	check := func(label string, b []byte) {
		t.Helper()
		for _, private := range [][]byte{proof, r.Seed} {
			if bytes.Contains(b, private) || bytes.Contains(b, []byte(base64.StdEncoding.EncodeToString(private))) || bytes.Contains(b, []byte(hex.EncodeToString(private))) {
				t.Fatalf("private data leaked via %s", label)
			}
		}
	}
	for _, route := range []string{"/health", "/nodes", "/group", "/sync/status", "/todos"} {
		resp, err := cl.HC.Get(cl.Base + route)
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil || resp.StatusCode != 200 {
			t.Fatal("status read failed", route)
		}
		check(route, data)
	}
	for _, action := range []string{"status", "doctor", "devices"} {
		cmd := NewRootCmd()
		cmd.SetArgs([]string{action, "--state-dir", dir, "--local-port", strconv.Itoa(cfg.LocalPort)})
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&out)
		if err := cmd.Execute(); err != nil || out.Len() == 0 {
			t.Fatalf("could not verify %s output", action)
		}
		check(action, out.Bytes())
	}
	view := groupStatus(t, cl)
	check("state", read("state.json"))
	check("ops", read(filepath.Join("ops", view.Members[0].Node+".jsonl")))
	if groupAction(cl, "end", endRequest(view, true)) != http.StatusOK {
		t.Fatal("end failed")
	}
	stop()
	if bytes.Contains(read("group.json"), []byte(base64.StdEncoding.EncodeToString(r.Seed))) {
		t.Fatal("authority retained after end")
	}
	check("logs", logs.Bytes())
}
