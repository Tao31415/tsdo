package cmd

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

func TestOriginsCLIShowsPerOperationSource(t *testing.T) {
	dir := t.TempDir()
	cl, cfg, stop := startLocal(t, dir)
	defer stop()
	if _, err := cl.CreateTodo("", "history item", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	cmd := NewRootCmd()
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"origins", "--state-dir", dir, "--local-port", fmt.Sprint(cfg.LocalPort)})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Operation origins") && !strings.Contains(out.String(), "操作来源") {
		t.Fatalf("missing origins heading: %s", out.String())
	}
	if !strings.Contains(out.String(), cfg.Hostname) {
		t.Fatalf("missing source hostname: %s", out.String())
	}
	if strings.Contains(out.String(), "history item") || strings.Contains(out.String(), "fields") {
		t.Fatal("CLI leaked operation fields")
	}
	if strings.Contains(out.String(), "tailcat:") {
		t.Fatal("CLI leaked a connection string")
	}
}
