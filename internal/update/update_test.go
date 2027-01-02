package update

import (
	"runtime"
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
	asset := AssetName()
	if asset == "" || strings.Contains(asset, "-lite") {
		t.Fatalf("invalid single release asset: %q", asset)
	}
	if !strings.HasPrefix(asset, "tsdo-") {
		t.Fatalf("asset %q lacks tsdo prefix", asset)
	}
	if runtime.GOOS == "windows" && !strings.HasSuffix(asset, ".exe") {
		t.Fatalf("windows asset %q lacks executable suffix", asset)
	}
}
