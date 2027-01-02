//go:build s39switch

package e2e_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestS39Switch builds a local fault-injection fixture. The UDP gate exists
// only in this private copy of the dependency. It drops outbound datagrams
// below route selection and never changes the status reported by Tailcat.
func TestS39Switch(t *testing.T) {
	t.Setenv("GOPROXY", "off")
	t.Setenv("GOFLAGS", "-mod=readonly")
	t.Setenv("GOWORK", "off")
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal("cannot locate the source tree")
	}
	goCmd := func(args ...string) *exec.Cmd {
		cmd := exec.CommandContext(t.Context(), "go", args...)
		cmd.Dir = root
		return cmd
	}
	// Review both send functions again before using a different version.
	info, err := goCmd("list", "-m", "-f", "{{if not .Replace}}{{.Version}} {{.Dir}}{{end}}", "tailscale.com").Output()
	version, src, ok := strings.Cut(strings.TrimSpace(string(info)), " ")
	if err != nil || !ok || version != "v1.106.4" || !filepath.IsAbs(src) {
		t.Fatal("expected the cached, unmodified tailscale.com v1.106.4 module")
	}
	dir := t.TempDir()
	dep := filepath.Join(dir, "tailscale")
	if err := os.CopyFS(dep, os.DirFS(src)); err != nil {
		t.Fatal("cannot prepare private dependency copy")
	}
	socket := filepath.Join(dep, "wgengine", "magicsock", "magicsock.go")
	data, err := os.ReadFile(socket)
	if err != nil {
		t.Fatal("cannot read the test copy of magicsock")
	}
	code := string(data)
	for _, name := range []string{"sendUDPBatch", "sendUDP"} {
		fn := regexp.MustCompile(`(?m)^func \(c \*Conn\) ` + name + `\(.*\) \(sent bool, err error\) \{$`)
		if len(fn.FindAllStringIndex(code, -1)) != 1 {
			t.Fatal("unexpected UDP send boundary")
		}
		code = fn.ReplaceAllString(code, "$0\n if S39DropUDP.Load() { S39Drops.Add(1); return true, nil }")
	}
	code += "\nvar S39DropUDP atomic.Bool\nvar S39Drops atomic.Int64\n"
	if os.WriteFile(socket, []byte(code), 0600) != nil {
		t.Fatal("cannot install the private UDP gate")
	}

	for _, name := range []string{"go.mod", "go.sum"} {
		b, err := os.ReadFile(filepath.Join(root, name))
		if err != nil || os.WriteFile(filepath.Join(dir, name), b, 0600) != nil {
			t.Fatal("cannot prepare private module files")
		}
	}
	mod := "-modfile=" + filepath.Join(dir, "go.mod")
	if goCmd("mod", "edit", mod, "-replace=tailscale.com="+dep).Run() != nil {
		t.Fatal("cannot select private test dependency")
	}
	// Add the switch test to cmd only for this build. No production or
	// ordinary test source is replaced by the overlay.
	test := "s39_switch_test.go"
	overlay := filepath.Join(dir, "overlay.json")
	b, err := json.Marshal(map[string]map[string]string{"Replace": {
		filepath.Join(root, "cmd", test): filepath.Join(root, "test", "testdata", test),
	}})
	if err != nil || os.WriteFile(overlay, b, 0600) != nil {
		t.Fatal("cannot add the loopback switch test")
	}
	bin := filepath.Join(dir, "switch.test")
	if goCmd("test", "-c", "-race", "-tags", "s39", mod, "-overlay="+overlay, "-o", bin, "./cmd").Run() != nil {
		t.Fatal("cannot build the loopback switch test with the race detector")
	}
	out, err := exec.CommandContext(t.Context(), bin, "-test.run=^TestS39LoopbackSwitch$", "-test.v", "-test.timeout=300s").Output()
	// Only report the stage, elapsed times and aggregate packet count.
	safe := regexp.MustCompile(`(?m)^\s*\w+\.go:\d+: (sync path sample=(?:direct|relay) after [\d.msµ]+, both listeners exchanged traffic, identical content and origins in [\d.msµ]+|local relay sent \d+ packets during the write and convergence interval)$`)
	for _, match := range safe.FindAllSubmatch(out, -1) {
		t.Log(string(match[1]))
	}
	if err != nil || !strings.Contains(string(out), "--- PASS: TestS39LoopbackSwitch ") {
		t.Fatal("loopback path switch did not complete")
	}
}
