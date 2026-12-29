package proc

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"

	"tsdo/internal/core"
	"tsdo/internal/group"
	"tsdo/internal/i18n"
	"tsdo/internal/opstore"
)

const removing = "remove.lock"

// Only a recognized, ungrouped state directory can be deleted by this
// version. Do not use core.Open: it can create or repair missing state.
func checkRemovable(dir string) error {
	invalid := errors.New(i18n.T("cli.err.state"))
	fi, err := os.Lstat(dir)
	if err != nil || !fi.IsDir() || filepath.Dir(dir) == dir {
		return invalid
	}
	path := filepath.Join(dir, "state.json")
	fi, err = os.Lstat(path)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > 65536 {
		return invalid
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return invalid
	}
	var st core.State
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if dec.Decode(&st) != nil || dec.Decode(new(any)) != io.EOF || !opstore.ValidNode(st.NodeID) || st.CreatedAt.IsZero() {
		return invalid
	}
	status := group.New(dir, st.NodeID).Status()
	if status.PendingJoin != "" {
		return errors.New(i18n.T("api.group_join_pending"))
	}
	switch status.State {
	case group.Independent:
		return nil
	case group.Active:
		return errors.New(i18n.T("group.endFirst"))
	default:
		return errors.New(i18n.T("cli.err.group"))
	}
}

// RemoveStopped is called only after a verified Stop. Reserve both the port
// and directory again: a new writer may have arrived in between. Detach the
// checked directory before traversal so a subsequent start cannot be removed.
func RemoveStopped(dir, base string) error {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	if err = checkRemovable(abs); err != nil {
		return err
	}
	ln, err := net.Listen("tcp", strings.TrimPrefix(base, "http://"))
	if err != nil {
		return errors.New(i18n.T("cli.err.replica"))
	}
	defer ln.Close()
	lease, err := Acquire(abs)
	if err != nil {
		return errors.New(i18n.T("cli.err.busy"))
	}
	defer lease.Close()
	if err = checkRemovable(abs); err != nil {
		return err
	}
	if _, e := os.Lstat(filepath.Join(abs, "start.lock")); !os.IsNotExist(e) {
		return errors.New(i18n.T("cli.err.busy"))
	}
	tmp, err := os.MkdirTemp(filepath.Dir(abs), ".tsdo-uninstall-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	dst := filepath.Join(tmp, "replica")
	// Windows cannot move the directory with the lock file open. Prevent a
	// new writer from starting during the close/rename interval on all OSes.
	marker := filepath.Join(abs, removing)
	if err = os.Mkdir(marker, 0700); err != nil {
		return err
	}
	if err = lease.Close(); err != nil {
		os.Remove(marker)
		return err
	}
	if err = os.Rename(abs, dst); err != nil {
		os.Remove(marker)
		return err
	}
	return os.RemoveAll(dst)
}
