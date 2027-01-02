package netx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"

	"github.com/tailscale/tailcat"
	"tailscale.com/tailcfg"
	"tailscale.com/types/key"
	"tsdo/internal/group"
)

const keyFile = "tailcat.json"

var errIdentity = errors.New("tailcat identity unavailable")

type serviceKey struct {
	Key key.NodePrivate
	PSK tailcat.PresharedKey
}

type clientKeys struct {
	Verify, Sync key.NodePrivate
}

// A DERP registration is per node key. Sharing a key between listeners,
// or between clients dialing different servers, displaces another endpoint.
type diskState struct {
	Format             int
	Port               uint16
	Region             *tailcfg.DERPRegion
	Pair, Verify, Sync serviceKey
	Clients            map[string]clientKeys
}

func newServiceKey() serviceKey {
	return serviceKey{key.NewNode(), tailcat.NewPresharedKey()}
}

func (d *diskState) valid() bool {
	if d.Format != 1 || d.Port == 0 || d.Region == nil || d.Region.RegionID <= 0 || len(d.Region.Nodes) == 0 || d.Clients == nil {
		return false
	}
	for _, node := range d.Region.Nodes {
		if node == nil {
			return false
		}
	}
	seen := map[key.NodePublic]bool{}
	unique := func(k key.NodePrivate) bool {
		if k.IsZero() || seen[k.Public()] {
			return false
		}
		seen[k.Public()] = true
		return true
	}
	for _, s := range []serviceKey{d.Pair, d.Verify, d.Sync} {
		if !unique(s.Key) || s.PSK.IsZero() {
			return false
		}
	}
	if d.Pair.PSK.Equal(d.Verify.PSK) || d.Pair.PSK.Equal(d.Sync.PSK) || d.Sync.PSK.Equal(d.Verify.PSK) {
		return false
	}
	for _, c := range d.Clients {
		if !unique(c.Sync) || !unique(c.Verify) {
			return false
		}
	}
	return true
}

func readIdentity(dir string) (*diskState, error) {
	path := filepath.Join(dir, keyFile)
	f, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, errIdentity
	}
	if !f.Mode().IsRegular() || f.Size() > 1<<20 || runtime.GOOS != "windows" && f.Mode().Perm()&0077 != 0 {
		return nil, errIdentity
	}
	b, err := os.ReadFile(path)
	var d diskState
	if err != nil || json.Unmarshal(b, &d) != nil || !d.valid() {
		return nil, errIdentity
	}
	canonical, _ := json.Marshal(&d)
	if !bytes.Equal(b, canonical) {
		return nil, errIdentity
	}
	return &d, nil
}

// Run while the group is durably detached. Use only the saved region
// and port. Even the first pairing endpoint must be fresh. A crash can
// safely repeat this step since no new group has been published yet.
func (n *TailcatNet) rotateIdentity() error {
	n.mu.Lock()
	defer n.mu.Unlock()
	d, err := readIdentity(n.cfg.StateDir)
	if err != nil {
		return err
	}
	if d != nil {
		d.Pair, d.Verify, d.Sync = newServiceKey(), newServiceKey(), newServiceKey()
		d.Clients = make(map[string]clientKeys)
		if err := n.cfg.saveIdentity(d); err != nil {
			return err
		}
	}
	n.state = d
	return nil
}

func loadIdentity(ctx context.Context, cfg TailcatConfig) (*diskState, error) {
	d, err := readIdentity(cfg.StateDir)
	if err != nil || d != nil {
		return d, err
	}
	// Missing credentials of an enrolled replica cannot be silently rotated.
	v := cfg.Groups.Status()
	if v.State == group.Unavailable || len(v.Members) > 1 || v.PendingJoin != "" {
		return nil, errIdentity
	}
	ci := tailcat.ConnInfo{RegionID: -1}
	opts := []any{tailcat.ExpandForServer}
	if cfg.DERPMapURL != "" {
		opts = append(opts, tailcat.DERPMapURL(cfg.DERPMapURL))
	}
	if err := ci.Expand(ctx, opts...); err != nil || len(ci.Region) != 1 {
		return nil, group.ErrInviteOffline
	}
	d = &diskState{Format: 1, Port: uint16(cfg.SyncPort), Region: ci.Region[0], Pair: newServiceKey(), Verify: newServiceKey(), Sync: newServiceKey(), Clients: map[string]clientKeys{}}
	if !d.valid() || cfg.saveIdentity(d) != nil {
		return nil, errIdentity
	}
	return d, nil
}

func (cfg TailcatConfig) saveIdentity(d *diskState) error {
	release, err := cfg.Groups.ReserveWrite()
	if err != nil {
		return errIdentity
	}
	return d.saveGuarded(cfg.StateDir, release)
}

func (d *diskState) save(dir string) error { return d.saveGuarded(dir, func(bool) {}) }

func (d *diskState) saveGuarded(dir string, release func(bool)) (ret error) {
	published := false
	defer func() { release(published && ret != nil) }()
	data, err := json.Marshal(d)
	if err != nil || len(data) > 1<<20 {
		return errIdentity
	}
	f, err := os.CreateTemp(dir, ".tsdo-tailcat-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	err = os.Rename(f.Name(), filepath.Join(dir, keyFile))
	published = err == nil
	if err != nil || runtime.GOOS == "windows" {
		return err
	}
	parent, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer parent.Close()
	return parent.Sync()
}
