package proc

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// EnsureServer returns once a tsdo server answers on localURL, spawning a
// detached one if necessary. Concurrent starts are coordinated with a lock
// file; health checks, not pid files, are the source of truth.
func EnsureServer(stateDir, localURL string, args []string, logf func(string, ...any)) error {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	if Healthy(localURL) {
		return nil
	}
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		return err
	}
	lockPath := filepath.Join(stateDir, "start.lock")
	deadline := time.Now().Add(15 * time.Second)

	acquired := false
	for !acquired {
		f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			fmt.Fprintf(f, "%d\n", os.Getpid())
			f.Close()
			acquired = true
			break
		}
		if fi, statErr := os.Stat(lockPath); statErr == nil && time.Since(fi.ModTime()) > 5*time.Second {
			os.Remove(lockPath)
			continue
		}
		if Healthy(localURL) {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("timeout waiting for another tsdo start")
		}
		time.Sleep(200 * time.Millisecond)
	}
	defer os.Remove(lockPath)

	if Healthy(localURL) {
		return nil
	}
	logf("starting tsdo server …")
	if err := spawn(stateDir, args); err != nil {
		return fmt.Errorf("spawn server: %w", err)
	}
	for time.Now().Before(deadline) {
		if Healthy(localURL) {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	tail := tailFile(filepath.Join(stateDir, "logs", "server.log"), 25)
	if tail != "" {
		return fmt.Errorf("server failed to start; log tail:\n%s", tail)
	}
	return fmt.Errorf("server failed to start (see %s)", filepath.Join(stateDir, "logs", "server.log"))
}

func spawn(stateDir string, args []string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	logPath := filepath.Join(stateDir, "logs", "server.log")
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		return err
	}
	lf, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer lf.Close()
	cmd := exec.Command(exe, args...)
	cmd.Stdin = nil
	cmd.Stdout = lf
	cmd.Stderr = lf
	setDetach(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// Healthy reports whether a tsdo server is answering on localURL.
func Healthy(localURL string) bool {
	c := http.Client{Timeout: 400 * time.Millisecond}
	resp, err := c.Get(localURL + "/health")
	if err != nil {
		return false
	}
	io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func tailFile(path string, lines int) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	all := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if len(all) > lines {
		all = all[len(all)-lines:]
	}
	return strings.Join(all, "\n")
}
