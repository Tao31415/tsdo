package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"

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
