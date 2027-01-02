package cmd

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"tsdo/internal/apiclient"
	"tsdo/internal/config"
	"tsdo/internal/group"
	"tsdo/internal/i18n"
	"tsdo/internal/testrelay"
)

func waitAdminPhase(t *testing.T, c *apiclient.Client, phase string) group.Status {
	t.Helper()
	for start := time.Now(); time.Since(start) < 15*time.Second; {
		g, err := c.GetGroup()
		if err == nil && (phase == "" && g.Transfer == nil || g.Transfer != nil && g.Transfer.Phase == phase) {
			return g
		}
		time.Sleep(40 * time.Millisecond)
	}
	t.Fatal("handoff phase not reached", phase)
	return group.Status{}
}

func TestTailcatHandoff(t *testing.T) {
	loopbackDiscovery(t)
	relay := testrelay.New(t)
	start := func(dir string, port int) (*apiclient.Client, config.Config, func()) {
		return startReplica(t, dir, relay, 200*time.Millisecond, port)
	}
	a, cfgA, stopA := start(t.TempDir(), 8521)
	b, _, _ := start(t.TempDir(), 8621)
	dirC := t.TempDir()
	c, _, stopC := start(dirC, 8721)
	if _, err := a.CreateGroup(); err != nil {
		t.Fatal(err)
	}
	gb := addMember(t, a, b)
	gc := addMember(t, a, c)
	ga := nearbyState(t, a)
	waitRoster(t, b, 3)
	stopC()
	if _, err := b.ChangeAdmin(nearbyState(t, b), "start", ga.MemberID); err == nil {
		t.Fatal("member started transfer")
	}
	if _, err := a.ChangeAdmin(ga, "start", gc.MemberID); err == nil || nearbyState(t, a).Transfer != nil {
		t.Fatal("offline member selected")
	}
	inv := newInvitation(t, a)
	if _, err := a.OpenNearby(ga); err != nil {
		t.Fatal(err)
	}
	first, err := a.ChangeAdmin(ga, "start", gb.MemberID)
	if err != nil || first.Transfer == nil || first.Nearby != nil {
		t.Fatal("failed to prepare", err)
	}
	offered := waitAdminPhase(t, b, "offered")
	if _, err = a.CreateInvitation(); err == nil {
		t.Fatal("ordinary invitation not frozen")
	}
	if _, err = a.CreateReplacement(ga, gc.MemberID); err == nil {
		t.Fatal("replacement not frozen")
	}
	if _, err = a.OpenNearby(ga); err == nil {
		t.Fatal("reopened during transfer")
	}
	if _, err = a.RemoveMember(ga, gc.MemberID); err == nil {
		t.Fatal("removal during transfer")
	}
	if _, err = b.ChangeAdmin(offered, "decline", ga.MemberID); err != nil {
		t.Fatal(err)
	}
	waitAdminPhase(t, a, "")
	waitAdminPhase(t, b, "")
	d, _, _ := start(t.TempDir(), 8821)
	if _, err = d.JoinGroup(inv.Token); err == nil {
		t.Fatal("unused invitation revived")
	}
	if _, err = a.SetPause(ga, "all", true); err != nil {
		t.Fatal(err)
	}
	if _, err = a.ChangeAdmin(ga, "start", gb.MemberID); err != nil {
		t.Fatal(err)
	}
	waitAdminPhase(t, b, "offered")
	if _, err = b.ChangeAdmin(offered, "accept", ga.MemberID); err == nil {
		t.Fatal("old prompt accepted")
	}
	if _, err = a.ChangeAdmin(first, "cancel", gb.MemberID); err == nil {
		t.Fatal("old prompt canceled")
	}
	stopA()
	a, _, _ = start(cfgA.StateDir, 8521)
	if _, err = a.ChangeAdmin(nearbyState(t, a), "cancel", gb.MemberID); err != nil {
		t.Fatal(err)
	}
	waitAdminPhase(t, b, "")
	if _, err = a.SetPause(ga, "all", false); err != nil {
		t.Fatal(err)
	}
	if _, err = a.CreateTodo("", "before", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	waitSync(t, a, b, 1)
	if _, err = a.ChangeAdmin(ga, "start", gb.MemberID); err != nil {
		t.Fatal(err)
	}
	req := waitAdminPhase(t, b, "offered")
	if _, err = b.ChangeAdmin(req, "accept", ga.MemberID); err != nil {
		t.Fatal(err)
	}
	av, bv := waitRoster(t, a, 4), waitRoster(t, b, 4)
	if av.Transfer != nil || bv.Transfer != nil || !bv.CanInvite() || av.CanInvite() || !av.CanLeave() || av.ID != ga.ID {
		t.Fatal("incorrect administrator")
	}
	if _, err = a.CreateInvitation(); err == nil {
		t.Fatal("old administrator issued invitation")
	}
	if _, err = a.RemoveMember(av, gc.MemberID); err == nil {
		t.Fatal("old administrator removed member")
	}
	if _, err = b.CreateTodo("", "after", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	waitSync(t, a, b, 2)
	gd := addMember(t, b, d)
	waitRoster(t, a, 5)
	c, _, _ = start(dirC, 8721)
	cv := waitRoster(t, c, 5)
	if cv.ID != ga.ID || cv.MemberID != gc.MemberID || cv.Members[1].Role != group.Admin {
		t.Fatal("offline member lost group")
	}
	waitSync(t, c, b, 2)
	if _, err = b.RemoveMember(nearbyState(t, b), gd.MemberID); err != nil {
		t.Fatal(err)
	}
	waitRoster(t, c, 6)
	waitRoster(t, a, 6)
}

func runAdminCLI(t *testing.T, cfg config.Config, lang, input string, args ...string) string {
	t.Helper()
	output, err := executeDeviceCLI(cfg, lang, input, args...)
	if err != nil {
		t.Fatal("device command failed")
	}
	return output
}

func executeDeviceCLI(cfg config.Config, lang, input string, args ...string) (string, error) {
	root := NewRootCmd()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetIn(strings.NewReader(input))
	root.SetArgs(append([]string{"--state-dir", cfg.StateDir, "--local-port", strconv.Itoa(cfg.LocalPort), "--lang", lang, "devices"}, args...))
	err := root.Execute()
	return out.String(), err
}

func TestHandoffCLI(t *testing.T) {
	for _, lang := range []string{"en", "zh"} {
		t.Run(lang, func(t *testing.T) {
			relay := testrelay.New(t)
			a, ca, _ := startReplica(t, t.TempDir(), relay, 200*time.Millisecond, 8521)
			b, cb, _ := startReplica(t, t.TempDir(), relay, 200*time.Millisecond, 8621)
			if _, err := a.CreateGroup(); err != nil {
				t.Fatal(err)
			}
			v := addMember(t, a, b)
			target := v.MemberID[:8]
			runAdminCLI(t, ca, lang, "n\n", "transfer", target)
			if nearbyState(t, a).Transfer != nil {
				t.Fatal("CLI denial ignored")
			}
			runAdminCLI(t, ca, lang, "y\n", "transfer", target)
			waitAdminPhase(t, b, "offered")
			if out := runAdminCLI(t, cb, lang, ""); !strings.Contains(out, "accept-transfer") || !strings.Contains(out, "decline-transfer") {
				t.Fatal("missing decision")
			}
			runAdminCLI(t, ca, lang, "y\n", "cancel-transfer")
			waitAdminPhase(t, b, "")
			runAdminCLI(t, ca, lang, "y\n", "transfer", target)
			waitAdminPhase(t, b, "offered")
			runAdminCLI(t, cb, lang, "y\n", "accept-transfer")
			if !waitRoster(t, b, 3).CanInvite() || !waitRoster(t, a, 3).CanLeave() {
				t.Fatal("CLI handoff failed")
			}
		})
	}
}

func TestTailcatHandoffNearby(t *testing.T) {
	loopbackDiscovery(t)
	relay := testrelay.New(t)
	start := func(port int) *apiclient.Client {
		c, _, _ := startReplica(t, t.TempDir(), relay, 250*time.Millisecond, port)
		return c
	}
	a, b, c, d := start(8521), start(8621), start(8721), start(8821)
	if _, err := a.CreateGroup(); err != nil {
		t.Fatal(err)
	}
	gb := addMember(t, a, b)
	gc := addMember(t, a, c)
	if _, err := c.LeaveGroup(gc); err != nil {
		t.Fatal(err)
	}
	ga := nearbyState(t, a)
	waitRoster(t, b, ga.Version)
	request := func(admin, applicant *apiclient.Client) group.Nearby {
		t.Helper()
		win, err := admin.OpenNearby(nearbyState(t, admin))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := applicant.BrowseNearby(); err != nil {
			t.Fatal(err)
		}
		got, err := applicant.ApplyNearby(win.Nearby.ID)
		w := nearbyState(t, admin).Nearby
		if err != nil || w == nil || w.Code == "" || got.Nearby == nil || w.Code != got.Nearby.Code {
			t.Fatal("nearby comparison failed", err)
		}
		return *w
	}
	for _, peer := range []*apiclient.Client{d, c} {
		w := request(a, peer)
		ordinary := newInvitation(t, a)
		replace, err := a.CreateReplacement(ga, gc.MemberID)
		if err != nil {
			t.Fatal(err)
		}
		prep, err := a.ChangeAdmin(ga, "start", gb.MemberID)
		if err != nil || prep.Nearby != nil || prep.Version != 3 {
			t.Fatal("open window survived preparation", err)
		}
		stale := func() {
			t.Helper()
			if _, err := a.ApproveNearby(w, w.Code); err == nil {
				t.Fatal("approved stale request")
			}
			if _, err := a.ApproveReplacement(w, w.Code, gc.MemberID); err == nil {
				t.Fatal("approved stale replacement")
			}
		}
		stale()
		if _, err := a.ChangeAdmin(prep, "cancel", gb.MemberID); err != nil {
			t.Fatal(err)
		}
		waitAdminPhase(t, b, "")
		if g := waitClosed(t, peer); g.State != group.Independent || !g.CanPair() {
			t.Fatal("pending applicant joined")
		}
		stale()
		if _, err := d.JoinGroup(ordinary.Token); err == nil {
			t.Fatal("ordinary invitation revived")
		}
		if _, err := c.JoinGroup(replace.Token); err == nil {
			t.Fatal("replacement invitation revived")
		}
		if g := nearbyState(t, a); !g.CanInvite() || g.Version != ga.Version || len(g.Members) != 3 || !g.CanRemove(gc.MemberID) {
			t.Fatal("cancellation changed the roster")
		}
	}
	if _, err := a.ChangeAdmin(ga, "start", gb.MemberID); err != nil {
		t.Fatal(err)
	}
	if _, err := b.ChangeAdmin(waitAdminPhase(t, b, "offered"), "accept", ga.MemberID); err != nil {
		t.Fatal(err)
	}
	av := waitRoster(t, a, 4)
	waitRoster(t, b, 4)
	if _, err := a.OpenNearby(av); err == nil {
		t.Fatal("former admin opened nearby window")
	}
	w := request(b, d)
	if _, err := a.ApproveNearby(w, w.Code); err == nil {
		t.Fatal("former admin approved request")
	}
	if _, err := b.ApproveNearby(w, w.Code); err != nil {
		t.Fatal(err)
	}
	if v := waitClosed(t, d); v.State != group.Active || v.Version != 5 || v.ID != ga.ID {
		t.Fatal("successor failed to admit member")
	}
	if _, err := a.CreateTodo("", "former admin", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	before := waitSync(t, a, b, 1)
	if _, err := a.LeaveGroup(waitRoster(t, a, 5)); err != nil {
		t.Fatal(err)
	}
	if _, err := a.CreateTodo("", "away", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	w = request(b, a)
	if _, err := b.ApproveReplacement(w, w.Code, ga.MemberID); err != nil {
		t.Fatal(err)
	}
	after := waitClosed(t, a)
	if after.State != group.Active || after.Version != 6 || after.MemberID == ga.MemberID ||
		after.ID != ga.ID || after.Role != "member" || len(after.Members) != 4 || !nearbyState(t, b).CanInvite() {
		t.Fatal("failed to replace founding member", after.NearbyError)
	}
	got := waitSync(t, a, b, 2)
	if got.Node != before.Node || got.Vector[got.Node] != before.Vector[got.Node]+1 {
		t.Fatal("replacement lost original operation sequence")
	}
	waitSync(t, b, d, 2)
}

func TestSuccessionDeviceOutput(t *testing.T) {
	defer i18n.Init(string(i18n.Current()))
	for _, lang := range []string{"en", "zh"} {
		i18n.Init(lang)
		for _, kind := range []string{"pending", "conflict"} {
			t.Run(lang+"/"+kind, func(t *testing.T) {
				id, peer := strings.Repeat("a", 64), strings.Repeat("b", 64)
				g := group.Status{State: group.Active, Role: group.Admin, ID: "group", Version: 7, MemberID: id,
					SuccessionConflict: kind == "conflict", SuccessionPending: kind == "pending",
					Members: []group.Member{{ID: id, Role: group.Admin, Node: "a"}, {ID: peer, Role: "member", Node: "b", SuccessionPending: kind == "pending"}}}
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Path == "/sync/now" {
						http.Error(w, "group_succession_"+kind, http.StatusConflict)
						return
					}
					if r.URL.Path != "/nodes" && r.URL.Path != "/sync/status" {
						t.Error("unexpected request")
					}
					_, _ = w.Write([]byte("{}"))
				}))
				defer srv.Close()
				cl := apiclient.New(srv.URL)
				var out bytes.Buffer
				if err := printDevices(&out, cl, g); err != nil {
					t.Fatal(err)
				}
				text := out.String()
				want := i18n.T("api.group_succession_" + kind)
				badge := "group.missingHistory"
				if kind == "conflict" {
					badge = "group.handoffBlocked"
				}
				if !strings.Contains(text, want) || !strings.Contains(text, i18n.T(badge)) || strings.Contains(text, "group_succession") ||
					strings.Contains(text, i18n.T("group.waiting")) || strings.Contains(text, i18n.T("transfer.usage")) {
					t.Fatal("incorrect status or command hints")
				}
				if err := cl.SyncNow(); err == nil || err.Error() != want {
					t.Fatal("untranslated retry")
				}
			})
		}
	}
}
