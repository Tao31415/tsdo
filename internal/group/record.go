package group

import (
	"bytes"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"

	"tsdo/internal/opstore"
)

// Format 1 represents only the founding, single-member roster. Never
// interpret an unknown or incomplete roster as permission to manage it.
type roster struct {
	ID      string `json:"id"`
	Version uint64 `json:"version"`
	Node    string `json:"node"`
	Admin   string `json:"admin"`
	Proof   string `json:"proof"`
}

func (v roster) message() []byte {
	b, _ := json.Marshal(v)
	return append([]byte("tsdo/roster/v1\x00"), b...)
}

type record struct {
	Format       int    `json:"format"`
	Roster       roster `json:"roster"`
	Signature    []byte `json:"signature"`
	proofSeed    []byte // loaded separately, never serialized with membership
	MemberSeed   []byte `json:"member_seed,omitempty"`
	EndSignature []byte `json:"end_signature,omitempty"`
}

func (r *record) endMessage() []byte {
	return append([]byte("tsdo/end/v1\x00"), r.Signature...)
}

func (r *record) valid(node string) bool {
	v := r.Roster
	id, err := hex.DecodeString(v.ID)
	if r.Format != 1 || err != nil || len(id) != 16 || v.Node != node || v.Version != 1 ||
		v.Admin == v.Proof || len(r.proofSeed) != ed25519.SeedSize {
		return false
	}
	proof := ed25519.NewKeyFromSeed(r.proofSeed).Public().(ed25519.PublicKey)
	admin, err := hex.DecodeString(v.Admin)
	if err != nil || len(admin) != ed25519.PublicKeySize || v.Proof != hex.EncodeToString(proof) ||
		!ed25519.Verify(admin, v.message(), r.Signature) {
		return false
	}
	if len(r.EndSignature) != 0 {
		return len(r.MemberSeed) == 0 && ed25519.Verify(admin, r.endMessage(), r.EndSignature)
	}
	return len(r.MemberSeed) == ed25519.SeedSize &&
		ed25519.NewKeyFromSeed(r.MemberSeed).Public().(ed25519.PublicKey).Equal(ed25519.PublicKey(admin))
}

// Keep the proof and the signed group record in distinct locations. Losing
// either must not make a previously grouped directory look like an upgrade.
const recordName = "group.json"
const proofName = "replica.key"

func (s *Store) read() (*record, error) {
	if !opstore.ValidNode(s.node) {
		return nil, ErrUnavailable
	}
	dir := filepath.Join(s.dir, "group")
	path := filepath.Join(s.dir, recordName)
	dirInfo, dirErr := os.Lstat(dir)
	info, err := os.Lstat(path)
	if os.IsNotExist(dirErr) && os.IsNotExist(err) {
		return nil, nil
	}
	if dirErr != nil || !dirInfo.IsDir() || err != nil || !info.Mode().IsRegular() || info.Size() > 65536 {
		return nil, ErrUnavailable
	}
	keyPath := filepath.Join(dir, proofName)
	keyInfo, err := os.Lstat(keyPath)
	if err != nil || !keyInfo.Mode().IsRegular() || keyInfo.Size() != ed25519.SeedSize {
		return nil, ErrUnavailable
	}
	var r record
	r.proofSeed, err = os.ReadFile(keyPath)
	if err != nil {
		return nil, ErrUnavailable
	}
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &r) != nil || !r.valid(s.node) {
		return nil, ErrUnavailable
	}
	// Only accept the exact versioned encoding we write. In particular a
	// duplicate field or a future extension must not silently change meaning.
	canonical, _ := json.Marshal(r)
	if !bytes.Equal(data, canonical) {
		return nil, ErrUnavailable
	}
	return &r, nil
}

func syncDir(dir string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	f, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}

func writePrivate(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	return closeErr
}

// Publish the signed record last. If the first creation is interrupted
// after installing the proof, read fails closed. All later transitions
// replace one file and never rewrite the original replica proof.
func (s *Store) write(r *record, first bool) error {
	staging, err := os.MkdirTemp(s.dir, ".tsdo-group-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(staging)
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	path := filepath.Join(staging, recordName)
	if err := writePrivate(path, data); err != nil {
		return err
	}
	dir := filepath.Join(s.dir, "group")
	if first {
		tmp := filepath.Join(staging, "group")
		if err := os.Mkdir(tmp, 0700); err != nil {
			return err
		}
		if err := writePrivate(filepath.Join(tmp, proofName), r.proofSeed); err != nil {
			return err
		}
		if err := syncDir(tmp); err != nil {
			return err
		}
		if err := os.Rename(tmp, dir); err != nil {
			return err
		}
		if err := syncDir(s.dir); err != nil {
			return err
		}
	}
	if err := os.Rename(path, filepath.Join(s.dir, recordName)); err != nil {
		return err
	}
	return syncDir(s.dir)
}
