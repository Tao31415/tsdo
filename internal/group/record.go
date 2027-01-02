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

// Roster is the signed public membership record. Proof is a public key used
// only to identify the local replica. It is separate from member ID, which is
// the authorization key.
type Roster struct {
	Transfers []succession   `json:"transfers,omitempty"`
	Removals  []Removal      `json:"removals,omitempty"`
	ID        string         `json:"id"`
	Version   uint64         `json:"version"`
	Node      string         `json:"node"`
	Admin     string         `json:"admin"`
	Proof     string         `json:"proof,omitempty"` // format 1 founding proof
	Members   []RosterMember `json:"members,omitempty"`
}

type RosterMember struct {
	Connection string `json:"connection,omitempty"`
	ID         string `json:"id"`
	Node       string `json:"node"`
	Role       string `json:"role"`
	Proof      string `json:"proof,omitempty"`
}

type roster = Roster

func (v Roster) message() []byte {
	b, _ := json.Marshal(v)
	return append([]byte("tsdo/roster/v1\x00"), b...)
}

type record struct {
	MigrationReturn    *migrationReturn      `json:"migration_return,omitempty"`
	Prior              *priorGroup           `json:"prior_group,omitempty"`
	Abandoned          *registration         `json:"abandoned,omitempty"`
	SuccessionPending  map[string]succession `json:"succession_pending,omitempty"`
	SuccessionConflict *successionFork       `json:"succession_conflict,omitempty"`
	TransferSeq        map[string]uint64     `json:"transfer_seq,omitempty"`
	Transfer           *succession           `json:"transfer,omitempty"`
	Previous           *record               `json:"previous,omitempty"`
	Conflicts          []string              `json:"conflicts,omitempty"`
	ConflictSignature  []byte                `json:"conflict_signature,omitempty"`
	Acks               []removalAck          `json:"removal_acks,omitempty"`
	LeaveSignature     []byte                `json:"leave_signature,omitempty"`
	Revocation         *Removal              `json:"revocation,omitempty"`
	Pause              *pauseSettings        `json:"pause,omitempty"`
	Format             int                   `json:"format"`
	Roster             roster                `json:"roster"`
	Signature          []byte                `json:"signature"`
	proofSeed          []byte                // loaded separately, never serialized with membership
	MemberSeed         []byte                `json:"member_seed,omitempty"`
	EndSignature       []byte                `json:"end_signature,omitempty"`
	Results            []JoinResult          `json:"results,omitempty"`
	Sync               map[string]SyncInfo   `json:"sync,omitempty"`
	Delivery           *delivery             `json:"delivery,omitempty"`
	LocalSignature     []byte                `json:"local_signature,omitempty"`
}

func (r *record) endMessage() []byte {
	return append([]byte("tsdo/end/v1\x00"), r.Signature...)
}

func (r *record) valid(node string) bool {
	if len(r.proofSeed) != ed25519.SeedSize || !r.validPrior(node) || !r.validMigrationReturn(node) {
		return false
	}
	if r.Format == detached {
		return r.validDetached(node)
	}
	if !r.validPrevious(node) ||
		!r.validConflicts() || !r.validPause() || !r.validLocal(node) || !r.validSuccessionEvidence() {
		return false
	}
	if !r.validTransferState() {
		return false
	}
	if r.Format != 2 && (len(r.Acks) != 0 || len(r.Sync) != 0 || r.Revocation != nil || len(r.LeaveSignature) != 0) {
		return false
	}
	if r.Format == standalone {
		return true
	}
	v := r.Roster
	id, err := hex.DecodeString(v.ID)
	if (r.Format != 1 && r.Format != 2) || err != nil || len(id) != 16 {
		return false
	}
	proof := ed25519.NewKeyFromSeed(r.proofSeed).Public().(ed25519.PublicKey)
	admin, err := hex.DecodeString(v.Admin)
	if err != nil || len(admin) != ed25519.PublicKeySize ||
		!ed25519.Verify(admin, v.message(), r.Signature) {
		return false
	}
	for _, result := range r.Results {
		if result.Removed != nil || result.Roster.ID != v.ID || result.Roster.Version > v.Version || !result.valid(v.adminAt(result.Roster.Version)) {
			return false
		}
	}
	if r.Format == 1 {
		if len(v.Transfers) != 0 || len(v.Removals) != 0 || v.Version != 1 || v.Node != node || v.Admin == v.Proof || v.Proof != hex.EncodeToString(proof) {
			return false
		}
	} else {
		joined := v.checkedAdmissions()
		if v.Version < 2 || joined == nil || !r.validAcks(joined) {
			return false
		}
		local := ""
		for _, m := range v.Members {
			if m.Proof == hex.EncodeToString(proof) && m.Node == node {
				local = m.ID
			}
		}
		if local == "" {
			return false
		}
		if x := r.Revocation; x != nil {
			if x.MemberID != local || x.Proof != keyID(r.proofSeed) || x.Node != node || x.Version <= v.Version || joined[local] != x.Joined || !x.valid(v) {
				return false
			}
		}
		if len(r.LeaveSignature) != 0 {
			return (local != v.Admin || r.Revocation != nil) && len(r.MemberSeed) == 0 && len(r.EndSignature) == 0 &&
				len(r.Sync) == 0 && len(r.Results) == 0 && r.Delivery == nil &&
				verify(local, r.leaveMessage(), r.LeaveSignature)
		}
		if r.Revocation != nil || len(r.EndSignature) != 0 {
			if len(r.Sync) != 0 {
				return false
			}
		} else if !validDirectory(v, r.Sync) {
			return false
		}
	}
	if len(r.EndSignature) != 0 {
		return len(r.MemberSeed) == 0 && ed25519.Verify(admin, r.endMessage(), r.EndSignature)
	}
	if len(r.MemberSeed) != ed25519.SeedSize {
		return false
	}
	member := ed25519.NewKeyFromSeed(r.MemberSeed).Public().(ed25519.PublicKey)
	if r.Format == 1 {
		return member.Equal(ed25519.PublicKey(admin))
	}
	for _, m := range v.Members {
		if m.ID == hex.EncodeToString(member) && m.Node == node && m.Proof == hex.EncodeToString(proof) {
			return true
		}
	}
	return false
}

func (r *record) members() []RosterMember {
	if r == nil {
		return nil
	}
	if len(r.Roster.Members) != 0 {
		return append([]RosterMember(nil), r.Roster.Members...)
	}
	return []RosterMember{{ID: r.Roster.Admin, Node: r.Roster.Node, Role: Admin, Proof: r.Roster.Proof}}
}

// Keep the proof and the signed group record in distinct locations. Losing
// either must not make a previously grouped directory look like an upgrade.
// The issuer can retain several different signed roster snapshots until
// delivery. Enforce the same bound before writing and before reading.
const maxRecordBytes = 4 << 20
const recordName = "group.json"
const proofName = "replica.key"

func (s *Store) read() (*record, error) {
	r, err := s.load()
	if r != nil && r.Format == detached {
		return nil, ErrUnavailable
	}
	return r, err
}

func (s *Store) load() (*record, error) {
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
	if dirErr != nil || !dirInfo.IsDir() || err != nil || !info.Mode().IsRegular() || info.Size() > maxRecordBytes {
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
func (s *Store) write(r *record, first bool) (ret error) {
	release, err := s.ReserveWrite()
	if err != nil {
		return ErrSave
	}
	published := false
	defer func() { release(published && ret != nil) }()
	staging, err := os.MkdirTemp(s.dir, ".tsdo-group-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(staging)
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if len(data) > maxRecordBytes {
		return ErrSave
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
		published = true
		if err := syncDir(s.dir); err != nil {
			return err
		}
	}
	if err := os.Rename(path, filepath.Join(s.dir, recordName)); err != nil {
		return err
	}
	published = true
	s.currentMigration(r)
	return syncDir(s.dir)
}

// checkedAdmissions also works without a private peer directory. A signed
// roster supplied for migration must meet the same identity, role and
// history checks as an installed roster.
func (v Roster) checkedAdmissions() map[string]uint64 {
	if !validID(v.ID) || v.Version == 0 || !opstore.ValidNode(v.Node) || !validPublic(v.Proof) {
		return nil
	}
	ids, nodes, proofs := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, m := range v.Members {
		if !validPublic(m.ID) || !validPublic(m.Proof) || m.ID == m.Proof ||
			!opstore.ValidNode(m.Node) || (m.Role != Admin && m.Role != "member") ||
			(m.Role == Admin) != (m.ID == v.Admin) ||
			ids[m.ID] || nodes[m.Node] || proofs[m.Proof] ||
			m.Connection != "" && !validPublic(m.Connection) {
			return nil
		}
		ids[m.ID], nodes[m.Node], proofs[m.Proof] = true, true, true
	}
	if !ids[v.Admin] {
		return nil
	}
	joined := v.admissions()
	if joined == nil {
		return nil
	}
	founder := v.adminAt(1)
	if x := v.removal(founder); x != nil {
		if x.Node != v.Node || x.Proof != v.Proof {
			return nil
		}
	} else if v.Members[0].Node != v.Node || v.Members[0].Proof != v.Proof {
		return nil
	}
	return joined
}
