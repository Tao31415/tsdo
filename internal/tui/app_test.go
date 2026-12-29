package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	appmodel "tsdo/internal/model"
)

func TestListSwitchKeys(t *testing.T) {
	a := app{
		lists: []*appmodel.Entity{
			{ID: "list-a", Fields: map[string]any{"name": "Inbox"}},
			{ID: "list-b", Fields: map[string]any{"name": "工作"}},
		},
	}
	if a.listIdx != 0 {
		t.Fatalf("initial listIdx = %d", a.listIdx)
	}
	m, _ := a.handleKey(tea.KeyPressMsg{Code: 'l', Text: "l"})
	a = m.(app)
	if a.listIdx != 1 {
		t.Fatalf("after l: listIdx = %d, want 1", a.listIdx)
	}
	m, _ = a.handleKey(tea.KeyPressMsg{Code: 'h', Text: "h"})
	a = m.(app)
	if a.listIdx != 0 {
		t.Fatalf("after h: listIdx = %d, want 0", a.listIdx)
	}
}

func TestViewFitsTerminal(t *testing.T) {
	for _, tc := range []struct{ w, h int }{{100, 24}, {60, 18}, {120, 40}} {
		for _, nodes := range []bool{false, true} {
			a := app{width: tc.w, height: tc.h, showNodes: nodes}
			content := a.View().Content
			if got := lipgloss.Height(content); got > tc.h {
				t.Errorf("w=%d h=%d nodes=%v: view height %d exceeds terminal", tc.w, tc.h, nodes, got)
			}
			if !strings.Contains(content, "╭") {
				t.Errorf("w=%d h=%d nodes=%v: panel border missing", tc.w, tc.h, nodes)
			}
		}
	}
}

func TestRTTLabel(t *testing.T) {
	cases := []struct {
		ms, us int64
		want   string
	}{
		{0, 0, ""},
		{0, 620, "620µs"},
		{1, 1628, "1ms"},
		{0, 4800, "4ms"},
	}
	for _, tc := range cases {
		if got := rttLabel(tc.ms, tc.us); got != tc.want {
			t.Errorf("rttLabel(%d, %d) = %q, want %q", tc.ms, tc.us, got, tc.want)
		}
	}
}

func TestOriginsPanelFitsTerminal(t *testing.T) {
	a := app{width: 60, height: 18, showOrigins: true, origins: []appmodel.OriginEntry{{
		ID: "origin:1", Target: "todo", Kind: appmodel.KindTodoCreate, Wall: 1,
		NodeInfo: appmodel.NodeInfo{Node: "origin", Hostname: "device", Account: "old@example.invalid", IPs: []string{"192.0.2.1"}, SyncIP: "fd7a::1", VerifyIP: "fd7a::2", Candidates: []string{"203.0.113.8"}},
	}}}
	if got := lipgloss.Height(a.View().Content); got > 18 {
		t.Fatalf("origins view height %d exceeds terminal", got)
	}
	if !strings.Contains(a.View().Content, "device") {
		t.Fatal("origins view omitted source machine")
	}
}
