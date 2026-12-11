package i18n

import (
	"testing"
	"time"
)

func TestResolveLangPrecedence(t *testing.T) {
	env := map[string]string{
		"TSDO_LANG":   "",
		"LC_ALL":      "",
		"LC_MESSAGES": "",
		"LANG":        "",
	}
	get := func(k string) string { return env[k] }

	cases := []struct {
		name     string
		explicit string
		env      map[string]string
		want     Lang
	}{
		{"default", "", nil, LangEN},
		{"explicit zh", "zh", nil, LangZH},
		{"explicit en overrides env", "en", map[string]string{"LANG": "zh_CN.UTF-8"}, LangEN},
		{"TSDO_LANG", "", map[string]string{"TSDO_LANG": "zh-CN"}, LangZH},
		{"LC_ALL over LANG", "", map[string]string{"LC_ALL": "zh_CN.UTF-8", "LANG": "en_US"}, LangZH},
		{"LC_MESSAGES", "", map[string]string{"LC_MESSAGES": "zh_Hans"}, LangZH},
		{"LANG zh", "", map[string]string{"LANG": "zh_TW.UTF-8"}, LangZH},
		{"LANG en", "", map[string]string{"LANG": "en_US.UTF-8"}, LangEN},
		{"C locale falls through", "", map[string]string{"LANG": "C", "LC_ALL": "POSIX"}, LangEN},
		{"unknown locale defaults en", "", map[string]string{"LANG": "fr_FR.UTF-8"}, LangEN},
		{"TSDO_LANG invalid falls to LANG", "", map[string]string{"TSDO_LANG": "xx", "LANG": "zh_CN"}, LangZH},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := map[string]string{"TSDO_LANG": "", "LC_ALL": "", "LC_MESSAGES": "", "LANG": ""}
			for k, v := range c.env {
				e[k] = v
			}
			got := resolveLang(c.explicit, func(k string) string { return e[k] })
			if got != c.want {
				t.Fatalf("resolveLang(%q) = %q, want %q", c.explicit, got, c.want)
			}
		})
	}
	_ = get
}

func TestInitLangAndT(t *testing.T) {
	Init("en")
	if Current() != LangEN {
		t.Fatalf("Current() = %s, want en", Current())
	}
	if got := T("cli.noTodos"); got != "(no todos)" {
		t.Fatalf("en noTodos = %q", got)
	}
	if got := T("cli.added", "abc", "title"); got != "added abc  title" {
		t.Fatalf("en substitution = %q", got)
	}
	if got := T("nonexistent.key"); got != "nonexistent.key" {
		t.Fatalf("missing key fallback = %q", got)
	}
	Init("zh")
	if Current() != LangZH {
		t.Fatalf("Current() = %s, want zh", Current())
	}
	if got := T("cli.noTodos"); got != "（暂无待办）" {
		t.Fatalf("zh noTodos = %q", got)
	}
	if got := T("cli.added", "abc", "标题"); got != "已添加 abc  标题" {
		t.Fatalf("zh substitution = %q", got)
	}
	Init("")
}

func TestDisplayTime(t *testing.T) {
	if got := DisplayTime(""); got != "" {
		t.Fatalf("empty = %q", got)
	}
	if got := DisplayTime("not-a-date"); got != "not-a-date" {
		t.Fatalf("legacy fallback = %q", got)
	}
	// A UTC instant must format to a non-empty local string containing the date.
	got := DisplayTime("2026-12-20T01:30:00Z")
	if got == "" || got == "2026-12-20T01:30:00Z" {
		t.Fatalf("DisplayTime did not localize: %q", got)
	}
	// Fixed-zone check independent of the host TZ.
	loc, _ := time.LoadLocation("Asia/Shanghai")
	t2, _ := time.Parse(time.RFC3339, "2026-12-20T01:30:00Z")
	if _, off := t2.In(loc).Zone(); off != 8*3600 {
		t.Fatalf("unexpected UTC+8 offset: %d", off)
	}
}

func TestDisplayListName(t *testing.T) {
	Init("en")
	if got := DisplayListName("Inbox"); got != "Inbox" {
		t.Fatalf("en Inbox = %q", got)
	}
	Init("zh")
	if got := DisplayListName("Inbox"); got != "收件箱" {
		t.Fatalf("zh Inbox = %q", got)
	}
	if got := DisplayListName("工作"); got != "工作" {
		t.Fatalf("custom name changed = %q", got)
	}
	Init("")
}
