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
	"sync"
	"testing"
	"time"

	"tsdo/internal/apiclient"
	"tsdo/internal/config"
	"tsdo/internal/core"
	"tsdo/internal/group"
	"tsdo/internal/model"
	"tsdo/internal/netx"
	"tsdo/internal/proc"
	"tsdo/internal/testrelay"
)

// Exercise the actual daemon, including directory ownership and shutdown.
func startLocal(t *testing.T, dir string) (*apiclient.Client, config.Config, func()) {
	t.Helper()
	return startReplica(t, dir, testrelay.New(t), 5*time.Second, 8421)
}

func startReplica(t *testing.T, dir, relay string, interval time.Duration, syncPort int) (*apiclient.Client, config.Config, func()) {
	t.Helper()
	return startReplicaWithInfo(t, dir, relay, interval, syncPort, func() model.NodeInfo {
		return model.NodeInfo{Hostname: "test-device", Platform: "linux", Username: "sample-user",
			IPs: []string{"192.168.1.7/24", "203.0.113.8/24"}, Candidates: []string{"203.0.113.8:4567", "[2001:db8::2]:1234"}}
	})
}

func startReplicaWithInfo(t *testing.T, dir, relay string, interval time.Duration, syncPort int, localInfo func() model.NodeInfo) (*apiclient.Client, config.Config, func()) {
	t.Helper()
	return startReplicaWithNetwork(t, dir, relay, interval, syncPort, localInfo, netx.NewTailcat)
}

func startReplicaWithNetwork(t *testing.T, dir, relay string, interval time.Duration, syncPort int, localInfo func() model.NodeInfo, newNetwork networkFactory) (*apiclient.Client, config.Config, func()) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("local listener failed: %T", err)
	}
	cfg := testConfig(t, dir, "http://"+ln.Addr().String())
	cfg.Hostname = localInfo().Hostname
	cfg.DiscoveryInterface = os.Getenv("TSDO_MDNS_INTERFACE")
	cfg.DERPMapURL = relay
	cfg.SyncInterval = interval
	cfg.SyncPort = syncPort
	ln.Close()
	done := make(chan error, 1)
	go func() {
		done <- serveReplicaWithInfo(cfg, localInfo, newNetwork)
	}()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	for {
		select {
		case err := <-done:
			t.Fatalf("local startup failed: %T", err)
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
				// The uninstall command can already have stopped this
				// instance. Never stop its replacement during cleanup.
				select {
				case err := <-done:
					stopped = true
					if err != nil {
						t.Fatalf("replica shutdown failed: %T", err)
					}
					return
				default:
				}
				if err := stopServer(cfg, true, 5*time.Second); err != nil {
					t.Fatalf("replica shutdown failed: %T", err)
				}
				stopped = true
				if err := <-done; err != nil {
					t.Fatalf("replica shutdown failed: %T", err)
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
		t.Fatalf("snapshot request failed: %T", err)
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
		run(cfg, lang, "join", "", false, tr("invalid", "无效"))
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
	invitation, err := cl.CreateInvitation()
	if err != nil || invitation.Token == "" {
		t.Fatalf("could not create privacy fixture: %v", err)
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
	checkNoInvitation := func(label string, b []byte) {
		t.Helper()
		if bytes.Contains(b, []byte(invitation.Token)) {
			t.Fatalf("invitation leaked via %s", label)
		}
	}
	for _, route := range []string{"/health", "/nodes", "/origins", "/group", "/sync/status", "/todos"} {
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
		checkNoInvitation(route, data)
	}
	for _, action := range []string{"status", "doctor", "devices", "origins"} {
		cmd := NewRootCmd()
		cmd.SetArgs([]string{action, "--state-dir", dir, "--local-port", strconv.Itoa(cfg.LocalPort)})
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&out)
		if err := cmd.Execute(); err != nil || out.Len() == 0 {
			t.Fatalf("could not verify %s output", action)
		}
		check(action, out.Bytes())
		checkNoInvitation(action, out.Bytes())
	}
	view := groupStatus(t, cl)
	check("state", read("state.json"))
	check("ops", read(filepath.Join("ops", view.Members[0].Node+".jsonl")))
	checkNoInvitation("group", read("group.json"))
	if _, err := os.Stat(filepath.Join(dir, "invitations.json")); !os.IsNotExist(err) {
		t.Fatal("unused invitations must stay in memory")
	}
	if groupAction(cl, "end", endRequest(view, true)) != http.StatusOK {
		t.Fatal("end failed")
	}
	stop()
	if bytes.Contains(read("group.json"), []byte(base64.StdEncoding.EncodeToString(r.Seed))) {
		t.Fatal("authority retained after end")
	}
	check("logs", logs.Bytes())
	checkNoInvitation("logs", logs.Bytes())
}

func TestOrdinaryInvitation(t *testing.T) {
	a, _, stopA := startLocal(t, t.TempDir())
	b, _, stopB := startLocal(t, t.TempDir())
	defer stopA()
	defer stopB()
	if _, err := a.CreateGroup(); err != nil {
		t.Fatal(err)
	}
	if _, err := a.CreateTodo("", "from-admin", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := b.CreateTodo("", "from-joiner", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	beforeJoinTodos, err := b.GetTodos("", true)
	if err != nil {
		t.Fatal(err)
	}
	invite, err := a.CreateInvitation()
	if err != nil || invite.Token == "" || invite.Warning == "" {
		t.Fatalf("invite failed: %v", err)
	}
	joined, err := b.JoinGroup(invite.Token)
	if err != nil {
		t.Fatal(err)
	}
	if joined.State != group.Active || joined.Role != "member" || joined.Version != 2 || len(joined.Members) != 2 {
		t.Fatalf("unexpected join status: %+v", joined)
	}
	afterJoinTodos, err := b.GetTodos("", true)
	if err != nil || len(afterJoinTodos) < len(beforeJoinTodos) || len(afterJoinTodos) > 2 {
		t.Fatalf("joining changed local history: before=%d after=%d err=%v", len(beforeJoinTodos), len(afterJoinTodos), err)
	}
	if _, err := b.CreateInvitation(); err == nil {
		t.Fatal("ordinary member was allowed to issue an invitation")
	}
	admin, err := a.GetGroup()
	if err != nil || admin.Role != "admin" || admin.Version != 2 || len(admin.Members) != 2 {
		t.Fatalf("unexpected admin status: %+v %v", admin, err)
	}
	if _, err := b.JoinGroup(invite.Token); err == nil {
		t.Fatal("joined replica was allowed to join again")
	}
	c, _, stopC := startLocal(t, t.TempDir())
	defer stopC()
	if _, err := c.JoinGroup(invite.Token); err == nil {
		t.Fatal("used invitation was redeemed twice")
	}
	if got, err := a.GetGroup(); err != nil || got.Version != 2 || len(got.Members) != 2 {
		t.Fatalf("failed redemption changed roster: %+v %v", got, err)
	}
	other, _, stopOther := startLocal(t, t.TempDir())
	defer stopOther()
	if _, err := other.CreateGroup(); err != nil {
		t.Fatal(err)
	}
	different, err := a.CreateInvitation()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := other.JoinGroup(different.Token); err == nil {
		t.Fatal("replica already in another group was allowed to join")
	}
	if got, err := other.GetGroup(); err != nil || got.State != group.Active || got.Version != 1 || len(got.Members) != 1 {
		t.Fatalf("failed cross-group join changed the old group: %+v %v", got, err)
	}
	cancelled, err := a.CreateInvitation()
	if err != nil {
		t.Fatal(err)
	}
	if err := a.CancelInvitations(); err != nil {
		t.Fatal(err)
	}
	d, _, stopD := startLocal(t, t.TempDir())
	defer stopD()
	// The cancelled token is not accepted and does not change the third replica.
	if _, err := d.JoinGroup(cancelled.Token); err == nil {
		t.Fatal("cancelled invitation was accepted")
	}
	if got, err := d.GetGroup(); err != nil || got.State != group.Independent {
		t.Fatalf("failed join changed local group: %+v %v", got, err)
	}
	concurrent, err := a.CreateInvitation()
	if err != nil {
		t.Fatal(err)
	}
	e, _, stopE := startLocal(t, t.TempDir())
	defer stopE()
	f, _, stopF := startLocal(t, t.TempDir())
	defer stopF()
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for _, cl := range []*apiclient.Client{e, f} {
		wg.Add(1)
		go func(cl *apiclient.Client) {
			defer wg.Done()
			_, err := cl.JoinGroup(concurrent.Token)
			results <- err
		}(cl)
	}
	wg.Wait()
	close(results)
	successes := 0
	for err := range results {
		if err == nil {
			successes++
		}
	}
	if successes != 1 {
		t.Fatalf("concurrent redemption successes = %d", successes)
	}
	if got, err := a.GetGroup(); err != nil || got.Version != 3 || len(got.Members) != 3 {
		t.Fatalf("concurrent redemption changed roster incorrectly: %+v %v", got, err)
	}
	multi, err := a.GetGroup()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.EndGroup(multi); err == nil {
		t.Fatal("administrator directly left a multi-member group")
	}
	if got, err := a.GetGroup(); err != nil || got.Version != multi.Version || len(got.Members) != 3 {
		t.Fatalf("failed leave changed multi-member roster: %+v %v", got, err)
	}
	ended, _, stopEnded := startLocal(t, t.TempDir())
	defer stopEnded()
	if _, err := ended.CreateGroup(); err != nil {
		t.Fatal(err)
	}
	endedView, err := ended.GetGroup()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ended.EndGroup(endedView); err != nil {
		t.Fatal(err)
	}
	endedInvite, err := a.CreateInvitation()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ended.JoinGroup(endedInvite.Token); err == nil {
		t.Fatal("replica with ended-group history was allowed to join")
	}
	if got, err := ended.GetGroup(); err != nil || got.State != group.Independent || !got.PreviousGroup {
		t.Fatalf("failed historical join changed the old affiliation: %+v %v", got, err)
	}
	offline, _, stopOffline := startLocal(t, t.TempDir())
	defer stopOffline()
	offlineInvite, err := a.CreateInvitation()
	if err != nil {
		t.Fatal(err)
	}
	stopA()
	if _, err := offline.JoinGroup(offlineInvite.Token); err == nil {
		t.Fatal("offline issuer accepted an invitation")
	}
	if got, err := offline.GetGroup(); err != nil || got.State != group.Independent {
		t.Fatalf("offline join changed local group: %+v %v", got, err)
	}
}

func TestRecoveryCLI(t *testing.T) {
	for _, lang := range []string{"en", "zh"} {
		t.Run(lang, func(t *testing.T) {
			a, _, _ := startLocal(t, t.TempDir())
			if _, err := a.CreateGroup(); err != nil {
				t.Fatal(err)
			}
			invite, err := a.CreateInvitation()
			if err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			c, err := core.Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			// Simulate a process exit after sending the request and before
			// reading its successful response. Restart with the real daemon.
			store := group.New(dir, c.NodeID())
			network := netx.NewTailcat(t.Context(), netx.TailcatConfig{StateDir: dir, Groups: store, DERPMapURL: testrelay.New(t)})
			network.Bind(http.NotFoundHandler(), http.NotFoundHandler())
			defer network.Close()
			if _, err := network.Pairing(t.Context()); err != nil {
				t.Fatal(err)
			}
			attempt, err := store.PrepareJoin(invite.Token)
			if err != nil {
				t.Fatal(err)
			}
			body, _ := json.Marshal(map[string]any{"invitation": invite.Token, "join": attempt.Request()})
			hc, closeClient := network.PairClient(strings.TrimPrefix(attempt.Issuer(), "tailcat:"))
			defer closeClient()
			resp, err := hc.Post("http://pairing/group/redeem", "application/json", bytes.NewReader(body))
			if err != nil || resp.StatusCode != http.StatusOK {
				t.Fatal("fixture did not reach issuer commit")
			}
			resp.Body.Close()
			closeClient()
			network.Close()
			b, cfg, stop := startLocal(t, dir)
			cli := func(input string, args ...string) (string, error) {
				t.Helper()
				root := NewRootCmd()
				var out bytes.Buffer
				root.SetOut(&out)
				root.SetErr(&out)
				root.SetIn(strings.NewReader(input))
				root.SetArgs(append([]string{"--state-dir", dir, "--local-port", strconv.Itoa(cfg.LocalPort), "--lang", lang}, args...))
				err := root.Execute()
				if strings.Contains(out.String(), invite.Token) || strings.Contains(out.String(), a.Base) {
					t.Fatal("CLI leaked invitation or callback")
				}
				return out.String(), err
			}
			if out, err := cli("", "devices"); err != nil || !strings.Contains(out, "devices recover") {
				t.Fatal("missing recovery command")
			}
			if _, err := cli("n\n", "devices", "cancel-join"); err != nil {
				t.Fatal(err)
			}
			stop()
			if _, err := cli("", "uninstall", "--yes"); err == nil {
				t.Fatal("uninstall discarded the only recoverable proof")
			}
			b, cfg, _ = startLocal(t, dir)
			if _, err := b.CreateTodo("", "while waiting", "", 2, ""); err != nil {
				t.Fatal(err)
			}
			beforeA, beforeB := snapshot(t, a), snapshot(t, b)
			if _, err := cli("", "devices", "recover", "extra"); err == nil {
				t.Fatal("recovery accepted positional arguments")
			}
			if out, err := cli("", "devices", "recover"); err != nil ||
				!strings.Contains(out, map[string]string{"en": "recovered", "zh": "已取回"}[lang]) {
				t.Fatal("missing localized recovery confirmation")
			}
			if got := groupStatus(t, b); got.MemberID != attempt.Request().MemberID || got.Version != 2 || got.Role != "member" {
				t.Fatal("CLI recovery did not restore this application")
			}
			if _, err := cli("", "devices", "recover"); err == nil || groupStatus(t, a).Version != 2 {
				t.Fatal("repeated recovery was accepted or changed the roster")
			}
			afterA, afterB := snapshot(t, a), snapshot(t, b)
			if beforeA.Node != afterA.Node || beforeB.Node != afterB.Node ||
				afterA.Vector[beforeA.Node] != beforeA.Vector[beforeA.Node] ||
				!reflect.DeepEqual(beforeB.Vector, afterB.Vector) || !reflect.DeepEqual(beforeB.Todos, afterB.Todos) {
				t.Fatal("recovery changed the original local operations")
			}
		})
	}
}
