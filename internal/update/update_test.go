package update

import (
	"strings"
	"testing"
)

func TestCompare(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"v1.2.3", "1.2.3", 0},
		{"v1.3.0", "v1.2.9", 1},
		{"0.9.9", "v1.0.0", -1},
		{"v1.2.3", "v1.2", 1},
		{"v1.2.3", "v1.2.3-dev", 1},
		{"v1.2.3-rc1", "v1.2.3-rc2", -1},
	}
	for _, tc := range cases {
		if got := Compare(tc.a, tc.b); got != tc.want {
			t.Errorf("Compare(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestAssetName(t *testing.T) {
	full, lite := AssetName("full"), AssetName("lite")
	if full == "" || lite == "" || full == lite {
		t.Fatalf("invalid asset names: full=%q lite=%q", full, lite)
	}
	if !strings.Contains(lite, "-lite") {
		t.Fatalf("lite asset %q lacks -lite suffix", lite)
	}
}
