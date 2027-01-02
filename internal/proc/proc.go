package proc

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"tsdo/internal/core"
	"tsdo/internal/i18n"
)

// EnsureServer returns the URL of this specific local server instance.
// Concurrent starters coordinate with start.lock. The server itself also
// holds a kernel lock for its entire lifetime, independent of the port.
func EnsureServer(stateDir, localURL string, args []string, runningPath func() (string, error), logf func(string, ...any)) (string, error) {
	if core.MaintenanceBlocked(stateDir) {
		return "", errors.New(i18n.T("cli.err.maintenance"))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if bound, err := Probe(ctx, stateDir, localURL); bound != "" || (err != nil && !errors.Is(err, errBusy)) {
		return bound, err
	}
	if err := os.MkdirAll(stateDir, 0755); err != nil {
		return "", err
	}
	lockPath := filepath.Join(stateDir, "start.lock")
	spawned := false
	for {
		if core.MaintenanceBlocked(stateDir) {
			return "", errors.New(i18n.T("cli.err.maintenance"))
		}
		if ctx.Err() != nil {
			return "", fmt.Errorf("%s (%s)", i18n.T("cli.err.start"), filepath.Join(stateDir, "logs", "server.log"))
		}
		if !spawned {
			f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if err == nil {
				f.Close()
				defer os.Remove(lockPath)
				bound, err := Probe(ctx, stateDir, localURL)
				if bound != "" || err != nil {
					return bound, err
				}
				if logf != nil {
					logf("starting tsdo server …")
				}
				if err := spawn(stateDir, args, runningPath); err != nil {
					return "", fmt.Errorf("spawn server: %w", err)
				}
				spawned = true
			} else if !os.IsExist(err) {
				return "", err
			} else if fi, e := os.Stat(lockPath); e == nil && time.Since(fi.ModTime()) > 15*time.Second {
				if e = os.Remove(lockPath); e != nil && !os.IsNotExist(e) {
					return "", e
				}
				continue
			}
		}
		time.Sleep(50 * time.Millisecond)
		bound, err := Probe(ctx, stateDir, localURL)
		if bound != "" || (err != nil && !errors.Is(err, errBusy)) {
			return bound, err
		}
	}
}

func spawn(stateDir string, args []string, runningPath func() (string, error)) error {
	logPath := filepath.Join(stateDir, "logs", "server.log")
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		return err
	}
	lf, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer lf.Close()
	// Probe, the start lock and even opening the log may block. Recheck
	// the running image after those waits, while still holding the lease.
	exe, err := runningPath()
	if err != nil {
		return err
	}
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
