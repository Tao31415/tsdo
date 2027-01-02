package api

import "testing"

func TestNormalizeDueUTC(t *testing.T) {
	cases := []struct {
		in     string
		want   string
		wantOK bool
	}{
		{"", "", true},
		{"   ", "", true},
		{"2026-12-20", "2026-12-20T00:00:00Z", true},
		{"2026-12-20T09:30:00+08:00", "2026-12-20T01:30:00Z", true},
		{"2026-12-20T01:30:00Z", "2026-12-20T01:30:00Z", true},
		{"2026-12-20T01:30:00-05:00", "2026-12-20T06:30:00Z", true},
		{"  2024-02-29  ", "2024-02-29T00:00:00Z", true},
		{"2026-01-01T00:00:00.000000000000+01:00", "2025-12-31T23:00:00Z", true},
		{"2026-01-01T00:00:00.0000000000001-06:30", "", false},
		{"2026-01-01T1:00:00Z", "", false},
		{"2026-01-01T01:00:00+24:00", "", false},
		{"2026-01-01T01:00:00+01:60", "", false},
		{"9999-12-31T23:59:59-01:00", "", false},
		{"0000-01-01T00:00:00+01:00", "", false},
		{"2026-02-29", "", false},
		{"not-a-date", "", false},
		{"12/20/2026", "", false},
		{"2026-2-3", "", false},
		{"2026-13-01", "", false},
	}
	for _, c := range cases {
		got, ok := normalizeDue(c.in)
		if ok != c.wantOK {
			t.Fatalf("normalizeDue(%q) ok = %v, want %v", c.in, ok, c.wantOK)
		}
		if got != c.want {
			t.Fatalf("normalizeDue(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
