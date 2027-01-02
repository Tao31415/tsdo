package e2e_test

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func repositoryRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("could not locate the release test")
	}
	return filepath.Dir(filepath.Dir(file))
}

func runInstaller(t *testing.T, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command("sh", append([]string{filepath.Join(repositoryRoot(t), "install.sh")}, args...)...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestInstallerHelpIsSingleRelease(t *testing.T) {
	out, err := runInstaller(t, "--help")
	if err != nil {
		t.Fatalf("installer help failed: %v", err)
	}
	if !strings.Contains(out, "usage: install.sh [--version") || !strings.Contains(out, "用法：install.sh") {
		t.Fatalf("installer help is missing bilingual single-release usage: %q", out)
	}
	if strings.Contains(out, "--lite") || strings.Contains(out, "--full") {
		t.Fatalf("installer help exposes a retired variant flag: %q", out)
	}
}

func TestInstallerRejectsLegacyLite(t *testing.T) {
	out, err := runInstaller(t, "--lite")
	if err == nil {
		t.Fatalf("legacy lite installer flag unexpectedly succeeded: %q", out)
	}
	if !strings.Contains(out, "legacy lite") || !strings.Contains(out, "旧 lite") || !strings.Contains(out, "same state directory") {
		t.Fatalf("legacy lite guidance is incomplete: %q", out)
	}
}
