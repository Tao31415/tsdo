package candidate

import (
	"strings"
	"testing"
)

func TestManifest(t *testing.T) {
	var lines []string
	for _, name := range Programs {
		lines = append(lines, Sum([]byte(name))+"  "+name)
	}
	valid := strings.Join(lines, "\n") + "\n"
	for i, s := range []string{valid, valid + lines[0], strings.Join(lines[1:], "\n"), strings.Replace(valid, Programs[1], Programs[2], 1), strings.Replace(valid, "tsdo-", "../tsdo-", 1), valid + "\n", valid[1:], strings.Replace(valid, "  ", " extra ", 1)} {
		_, err := Manifest([]byte(s))
		if (err == nil) != (i == 0) {
			t.Errorf("manifest case %d", i)
		}
	}
}
func TestCapabilityFloor(t *testing.T) {
	d := Descriptor{Tag: "v0.2.0-rc.1", Asset: Programs[0], Commit: strings.Repeat("a", 40), Capabilities: Capabilities}
	future := d
	future.Capabilities += ",conversion2"
	if d.Supports(future.Capabilities) || !future.Supports(d.Capabilities) {
		t.Fatal("capability shrink")
	}
	raw := d.Encode()
	for i, s := range []string{raw, "", raw + raw, strings.Replace(raw, "|rc|", "|stable|", 1), strings.Replace(raw, "|full|", "|lite|", 1), strings.Replace(raw, d.Asset, Programs[1], 1), strings.Replace(raw, d.Tag, "v1.0.0-rc.1", 1), strings.Replace(raw, ",generations1", "", 1), strings.Replace(raw, "control1", "", 1), strings.Replace(raw, "history1", "control1", 1)} {
		_, err := Inspect([]byte("header"+s+"tail"), d.Tag, d.Asset)
		if (err == nil) != (i == 0) {
			t.Errorf("descriptor case %d", i)
		}
	}
}
