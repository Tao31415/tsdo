package cmd

import (
	"bytes"
	"encoding/json"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"tsdo/internal/config"
	"tsdo/internal/i18n"
	"tsdo/internal/testrelay"
)

func TestRebuildCLI(t *testing.T) {
	defer i18n.Init(string(i18n.Current()))
	for _, lang := range []string{"en", "zh"} {
		t.Run(lang, func(t *testing.T) {
			relay := testrelay.New(t)
			a, cfgA, stopA := startReplica(t, t.TempDir(), relay, time.Hour, 8421)
			b, cfgB, stopB := startReplica(t, t.TempDir(), relay, time.Hour, 8521)
			if _, err := a.CreateGroup(); err != nil {
				t.Fatal(err)
			}
			gb := addMember(t, a, b)
			i18n.Init(lang)
			run := func(cfg config.Config, action, input string, success bool, want ...string) {
				t.Helper()
				root := NewRootCmd()
				var out bytes.Buffer
				root.SetIn(strings.NewReader(input))
				root.SetOut(&out)
				root.SetErr(&out)
				args := []string{"devices", "--lang", lang, "--state-dir", cfg.StateDir, "--local-port", strconv.Itoa(cfg.LocalPort)}
				if action != "" {
					args = append(args, action)
				}
				root.SetArgs(args)
				err := root.Execute()
				if (err == nil) != success {
					t.Fatal("wrong command result", err)
				}
				if err != nil {
					out.WriteString(err.Error())
				}
				for _, message := range want {
					if !strings.Contains(out.String(), message) {
						t.Fatal("missing localized rebuild feedback")
					}
				}
			}
			run(cfgA, "rebuild", "y\n", false, i18n.T("group.rebuildUnavailable"))
			stopA()
			wrong := cfgB
			wrong.StateDir = t.TempDir()
			run(wrong, "rebuild", "y\n", false, "--state-dir")
			run(cfgB, "", "", true, "tsdo devices rebuild")
			for _, answer := range []string{"", "n\n", "no\n"} {
				run(cfgB, "rebuild", answer, true, i18n.T("group.confirmRebuild", gb.ID), i18n.T("group.cancelled"))
			}
			payload, _ := json.Marshal(map[string]any{"id": gb.ID, "member_id": gb.MemberID, "version": gb.Version,
				"rebuild_revision": gb.RebuildRevision, "confirm": true})
			for _, body := range []string{"{}", strings.Replace(string(payload), "{", `{"confirm":false,`, 1),
				strings.Replace(string(payload), `"confirm":true,`, "", 1), string(payload) + "{}"} {
				if groupAction(b, "rebuild", body) != http.StatusBadRequest {
					t.Fatal("accepted ambiguous confirmation")
				}
			}
			if got, err := b.GetGroup(); err != nil || !reflect.DeepEqual(got, gb) {
				t.Fatal("cancellation, wrong replica or invalid request changed state")
			}
			if _, err := b.CreateTodo("", "offline", "", 1, ""); err != nil {
				t.Fatal(err)
			}
			before := snapshot(t, b)
			run(cfgB, "rebuild", "y\n", true, i18n.T("group.rebuilt"))
			fresh, err := b.GetGroup()
			if err != nil || !fresh.CanEnd() || !fresh.Rebuilt || fresh.ID == gb.ID {
				t.Fatal("expected sole administrator")
			}
			stopB()
			b, _, _ = startReplica(t, cfgB.StateDir, relay, time.Hour, 8521)
			after := snapshot(t, b)
			if got, err := b.GetGroup(); err != nil || !reflect.DeepEqual(fresh, got) ||
				!reflect.DeepEqual(before.Todos, after.Todos) || !reflect.DeepEqual(before.Vector, after.Vector) {
				t.Fatal("daemon restart changed the rebuilt replica")
			}
		})
	}
}
