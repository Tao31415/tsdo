package proc

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"tsdo/internal/i18n"
)

// A lock lasts until the state writer has finished shutting down. The file
// stays in place: removing an active lock would allow a second writer to
// lock a different inode. A copied or stale file alone proves nothing.
const lockName = "server.lock"

type Lease struct {
	file *os.File
	ID   string
}

func (l *Lease) Close() error {
	if l.file == nil {
		return nil
	}
	err := l.file.Close()
	l.file = nil
	return err
}

func openLock(dir string, create bool) (*os.File, error) {
	path := filepath.Join(dir, lockName)
	flags := os.O_RDWR
	if create {
		flags |= os.O_CREATE
	}
	if fi, err := os.Lstat(path); err == nil && !fi.Mode().IsRegular() {
		return nil, errors.New(i18n.T("cli.err.replica"))
	}
	f, err := os.OpenFile(path, flags, 0600)
	if err != nil {
		return nil, err
	}
	return f, nil
}

// Acquire reserves the directory before opening the log, even for foreground
// servers started with different ports. IDs are non-secret routing labels,
// unrelated to node IDs, invitations or group credentials.
func Acquire(dir string) (*Lease, error) {
	f, err := openLock(dir, true)
	if err != nil {
		return nil, err
	}
	if err = tryLock(f, true); err != nil {
		f.Close()
		return nil, err
	}
	if _, e := os.Lstat(filepath.Join(dir, removing)); !os.IsNotExist(e) {
		f.Close()
		return nil, errors.New(i18n.T("cli.err.removing"))
	}
	var id [16]byte
	rand.Read(id[:])
	s := hex.EncodeToString(id[:])
	if err = f.Truncate(0); err == nil {
		_, err = f.WriteString(s)
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return &Lease{file: f, ID: s}, nil
}

var errBusy = errors.New("state directory is in use")

// heldID returns an empty string only when no server holds the directory.
func heldID(dir string) (string, error) {
	f, err := openLock(dir, false)
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer f.Close()
	if err = tryLock(f, false); err == nil {
		return "", nil
	}
	if !errors.Is(err, errBusy) {
		return "", err
	}
	data, err := io.ReadAll(io.LimitReader(f, 33))
	if err != nil || len(data) != 32 {
		return "", errors.New(i18n.T("cli.err.replica"))
	}
	if _, err = hex.DecodeString(string(data)); err != nil {
		return "", errors.New(i18n.T("cli.err.replica"))
	}
	return string(data), nil
}

func noRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

var probeClient = &http.Client{Timeout: 500 * time.Millisecond, CheckRedirect: noRedirect}

// Probe verifies both ends of the binding. Only connection refusal with
// no active writer means stopped. A timeout, redirect or old server is
// inconclusive and must never allow shutdown, updates or deletion.
func Probe(ctx context.Context, dir, base string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/local/instance", nil)
	if err != nil {
		return "", err
	}
	resp, err := probeClient.Do(req)
	if err == nil {
		defer resp.Body.Close()
	}
	id, readErr := heldID(dir)
	if readErr != nil {
		return "", fmt.Errorf("%s: %w", i18n.T("cli.err.replica"), readErr)
	}
	if err != nil {
		if errors.Is(err, connectionRefused) {
			if id == "" {
				return "", nil
			}
			return "", fmt.Errorf("%s: %w", i18n.T("cli.err.busy"), errBusy)
		}
		return "", fmt.Errorf("%s: %w", i18n.T("cli.err.replica"), err)
	}
	if id != "" && resp.StatusCode == http.StatusOK {
		data, e := io.ReadAll(io.LimitReader(resp.Body, 33))
		if e == nil && string(data) == id {
			return base + "/local/" + id, nil
		}
	}
	return "", errors.New(i18n.T("cli.err.replica"))
}

// Stop does not trust an HTTP acknowledgement alone. The port must stop
// accepting connections and the writer must release its directory lock.
func Stop(dir, base string, required bool, wait time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	bound, err := Probe(ctx, dir, base)
	if err != nil {
		return err
	}
	if bound == "" {
		if required {
			return errors.New(i18n.T("cli.server.notRunningAt", base))
		}
		return nil
	}
	return stopBound(ctx, dir, base, bound, wait)
}

func stopBound(ctx context.Context, dir, base, bound string, wait time.Duration) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, bound+"/shutdown", nil)
	if err != nil {
		return err
	}
	resp, err := (&http.Client{CheckRedirect: noRedirect}).Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return errors.New(i18n.T("cli.err.stopTimeout", wait))
		}
		return errors.New(i18n.T("cli.err.stopFailed"))
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s (HTTP %d)", i18n.T("cli.err.stopFailed"), resp.StatusCode)
	}
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return errors.New(i18n.T("cli.err.stopTimeout", wait))
		case <-tick.C:
			current, err := Probe(ctx, dir, base)
			if ctx.Err() != nil {
				return errors.New(i18n.T("cli.err.stopTimeout", wait))
			}
			if errors.Is(err, errBusy) {
				continue
			}
			if err != nil {
				return err
			}
			if current == "" {
				return nil
			}
			if current != bound {
				return errors.New(i18n.T("cli.err.replica"))
			}
		}
	}
}
