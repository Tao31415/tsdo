package tui

import (
	"strings"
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

func TestBannerEnabled(t *testing.T) {
	t.Setenv("TSDO_BANNER", "0")
	if bannerEnabled() {
		t.Fatal("TSDO_BANNER=0 should disable the banner")
	}
	t.Setenv("TSDO_BANNER", "1")
	if !bannerEnabled() {
		t.Fatal("TSDO_BANNER=1 should enable the banner")
	}
}

func TestViewBanner(t *testing.T) {
	a := app{width: 100, height: 32, showBanner: true}
	if !strings.Contains(a.View().Content, "████████") {
		t.Fatal("banner missing from TUI view")
	}
	a.showBanner = false
	if strings.Contains(a.View().Content, "████████") {
		t.Fatal("banner should be hidden after dismissal")
	}
	a = app{width: 20, height: 32, showBanner: true}
	if strings.Contains(a.View().Content, "████████") {
		t.Fatal("banner should be skipped on narrow terminals")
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
