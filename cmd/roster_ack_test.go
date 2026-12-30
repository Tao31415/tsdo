package cmd

import (
	"bufio"
	"bytes"
	"reflect"
	"strings"
	"testing"
	"time"

	"tsdo/internal/apiclient"
	"tsdo/internal/group"
	"tsdo/internal/i18n"
	"tsdo/internal/testrelay"
)

func waitConfirmation(t *testing.T, a *apiclient.Client, removal uint64, member string, version uint64) group.Status {
	t.Helper()
	for end := time.Now().Add(15 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		g, err := a.GetGroup()
		if err != nil {
			t.Fatal(err)
		}
		for _, event := range g.Removals {
			if event.Version != removal {
				continue
			}
			for _, c := range event.Confirmations {
				if c.MemberID == member && c.Version != 0 {
					if c.Version != version {
						t.Fatalf("removal v%d acknowledged at v%d, want v%d", removal, c.Version, version)
					}
					return g
				}
			}
		}
	}
	t.Fatalf("missing receipt for removal v%d", removal)
	return group.Status{}
}

// A, B and D start and stop independently. After the removals A and B
// never run at the same time. The only way back is through D's disk.
func TestTailcatRosterAckRestart(t *testing.T) {
	relay := testrelay.New(t)
	dirA, dirB, dirD := t.TempDir(), t.TempDir(), t.TempDir()
	const tick = 200 * time.Millisecond
	start := func(dir string, port int) (*apiclient.Client, func()) {
		cl, _, stop := startReplica(t, dir, relay, tick, port)
		return cl, stop
	}
	a, stopA := start(dirA, 8521)
	b, stopB := start(dirB, 8621)
	c, stopC := start(t.TempDir(), 8721)
	d, stopD := start(dirD, 8821)
	if _, err := a.CreateGroup(); err != nil {
		t.Fatal(err)
	}
	gb := addMember(t, a, b)
	gc := addMember(t, a, c)
	gd := addMember(t, a, d)
	item, err := c.CreateTodo("", "retained origin", "", 1, "")
	if err != nil {
		t.Fatal(err)
	}
	waitSync(t, a, c, 1)
	waitSync(t, b, c, 1)
	waitSync(t, d, c, 1)
	before := snapshot(t, a)
	stopC()
	if _, err = b.SetPause(waitRoster(t, b, 4), "all", true); err != nil {
		t.Fatal(err)
	}
	stopB()
	stopD()

	// Two short-lived test directories exercise later admissions. They
	// must not be counted as witnesses to earlier changes.
	e, stopE := start(t.TempDir(), 8921)
	ge := addMember(t, a, e)
	stopE()
	if _, err := a.RemoveMember(waitRoster(t, a, 5), gc.MemberID); err != nil {
		t.Fatal(err)
	}
	if _, err := a.RemoveMember(waitRoster(t, a, 6), ge.MemberID); err != nil {
		t.Fatal(err)
	}
	f, stopF := start(t.TempDir(), 9021)
	addMember(t, a, f)
	stopF()
	d, stopD = start(dirD, 8821)
	waitRoster(t, d, 8)
	check := func(g group.Status, version uint64) {
		t.Helper()
		if g.Version != 8 || len(g.Removals) != 2 || g.LastRemoval != 7 {
			t.Fatal("lost removal history")
		}
		for i, target := range []string{gc.MemberID, ge.MemberID} {
			x := g.Removals[i]
			want := []group.Confirmation{{MemberID: gb.MemberID, Version: version}, {MemberID: gd.MemberID, Version: 8}}
			if x.Version != uint64(6+i) || x.MemberID != target || !reflect.DeepEqual(x.Confirmations, want) {
				t.Fatalf("incorrect progress for v%d", 6+i)
			}
		}
	}
	check(waitConfirmation(t, a, 6, gd.MemberID, 8), 0)
	checkDevices := func(pending bool) {
		t.Helper()
		defer i18n.Init(string(i18n.Current()))
		for _, lang := range []string{"zh", "en"} {
			i18n.Init(lang)
			var output bytes.Buffer
			if err := printDevices(&output, a, waitRoster(t, a, 8)); err != nil {
				t.Fatal(err)
			}
			bState := i18n.T("ack.received", 8)
			if pending {
				bState = i18n.T("ack.waiting")
			}
			for _, s := range []string{i18n.T("ack.title"), i18n.T("ack.hint"), i18n.T("ack.event", gc.MemberID[:8], 6), i18n.T("ack.event", ge.MemberID[:8], 7)} {
				if !strings.Contains(output.String(), s) {
					t.Fatal("missing removal in device output", lang)
				}
			}
			if strings.Count(output.String(), gb.MemberID[:8]+" · "+bState) != 2 || strings.Count(output.String(), gd.MemberID[:8]+" · "+i18n.T("ack.received", 8)) != 2 {
				t.Fatal("wrong member version in device output", lang)
			}
		}
	}
	checkDevices(true)
	stopA()

	// D already has v8 and its own receipts. The next group event at
	// this same version signals new evidence from B, without inspecting
	// any private state or asking D for the administrator's view.
	stream, err := d.HC.Get(d.EventURL())
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Body.Close()
	b, stopB = start(dirB, 8621)
	if g := waitRoster(t, b, 8); !g.PausedAll || len(g.Removals) != 0 {
		t.Fatal("paused member failed to adopt or saw administrator progress")
	}
	// Reopen B to exercise receipt recovery. Wait until D has the
	// original signed receipts before taking both peers offline.
	stopB()
	b, stopB = start(dirB, 8621)
	waitRoster(t, b, 8)
	scanner := bufio.NewScanner(stream.Body)
	for scanner.Scan() && scanner.Text() != "event: group" {
	}
	stream.Body.Close()
	if scanner.Text() != "event: group" {
		t.Fatal("relay never notified of a receipt update")
	}
	stopB()
	stopD()
	a, stopA = start(dirA, 8521)
	check(waitRoster(t, a, 8), 0)
	d, stopD = start(dirD, 8821)
	check(waitConfirmation(t, a, 6, gb.MemberID, 8), 8)
	stopD()
	stopA()
	a, _ = start(dirA, 8521)
	check(waitRoster(t, a, 8), 8)
	checkDevices(false)
	after := snapshot(t, a)
	if !reflect.DeepEqual(before.Vector, after.Vector) || !reflect.DeepEqual(before.Todos, after.Todos) {
		t.Fatal("receipts changed todo history")
	}
	origins, err := a.GetOrigins(item.ID, "")
	if err != nil || len(origins.Entries) != 1 || origins.Entries[0].Node != gc.Members[2].Node {
		t.Fatal("removed source lost")
	}
}
