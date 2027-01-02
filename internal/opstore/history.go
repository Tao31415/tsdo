package opstore

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"tsdo/internal/control"
	"tsdo/internal/persist"
)

// A logical vector cannot distinguish a replaced file, a byte-equivalent
// rewrite or a duplicate. Conversion binds both representations.
type Source struct {
	File, Raw, Prefix string
	Bytes             int64
	Seq               uint64
	Duplicates        int
}
type History struct {
	Directory string
	Sources   map[string]Source
}

func ReadHistory(dir string) (History, error) {
	return readHistory(dir, "")
}

// ReadGenerationHistory permits companion receipts only in the local file.
// Conversion continues to require a completely receipt-free legacy history.
func ReadGenerationHistory(dir, node string) (History, error) {
	if !ValidNode(node) {
		return History{}, ErrProtected
	}
	return readHistory(dir, node)
}

func readHistory(dir, local string) (History, error) {
	path := filepath.Join(dir, "ops")
	h := History{Sources: map[string]Source{}}
	l, err := OpenReadOnly(path)
	if os.IsNotExist(err) {
		return h, nil
	}
	if err != nil || l.Protected() {
		return History{}, ErrProtected
	}
	h.Directory, err = persist.Identity(path)
	if err != nil {
		return History{}, ErrProtected
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return History{}, ErrProtected
	}
	for _, f := range entries {
		node, ok := strings.CutSuffix(f.Name(), ".jsonl")
		if !ok || !ValidNode(node) || node != local && len(l.receipts[node]) != 0 {
			return History{}, ErrProtected
		}
		r, err := l.Inspect(node)
		if err != nil || r.State != FileStable {
			return History{}, ErrProtected
		}
		id, err := persist.Identity(r.Path)
		if err != nil {
			return History{}, ErrProtected
		}
		h.Sources[node] = Source{id, r.SHA256, r.Prefix, r.Bytes, r.ContinuousSeq, r.Duplicates}
	}
	return h, nil
}

// CheckPrefix verifies the whole old raw range as well as the normalized
// operation digest. After activation, normal growth is outside that range.
func (h History) CheckPrefix(dir string) error {
	return h.checkPrefix(dir, "")
}

func (h History) checkPrefix(dir, local string) error {
	path := filepath.Join(dir, "ops")
	if h.Directory != "" {
		id, e := persist.Identity(path)
		if e != nil || id != h.Directory {
			return ErrProtected
		}
	}
	for node, old := range h.Sources {
		if !ValidNode(node) || old.Bytes < 0 {
			return ErrProtected
		}
		file := filepath.Join(path, node+".jsonl")
		id, err := persist.Identity(file)
		if err != nil || id != old.File {
			return ErrProtected
		}
		raw, _, err := persist.ReadRegular(file, 0)
		if err != nil || int64(len(raw)) < old.Bytes || control.Sum(raw[:old.Bytes]) != old.Raw {
			return ErrProtected
		}
		o := origin{FileReport: FileReport{Node: node, State: FileStable}}
		o.scan(raw[:old.Bytes])
		if o.State != FileStable || node != local && len(o.receipts) != 0 || uint64(len(o.ops)) != old.Seq || o.Duplicates != old.Duplicates {
			return ErrProtected
		}
		if len(o.ops) == 0 {
			if old.Prefix != "" {
				return ErrProtected
			}
			continue
		}
		var d digest
		for _, op := range o.ops {
			d = nextDigest(d, op)
		}
		if hex.EncodeToString(d[:]) != old.Prefix {
			return ErrProtected
		}
	}
	return nil
}

// GenerationReceipts independently verifies the frozen range and extracts
// only local evidence from that range. No receipt enters model.Op or sync.
func (h History) GenerationReceipts(dir, node string, after uint64) ([][]byte, error) {
	if !ValidNode(node) || h.checkPrefix(dir, node) != nil {
		return nil, ErrProtected
	}
	src := h.Sources[node]
	if src.Seq < after {
		return nil, ErrProtected
	}
	if src.Bytes == 0 {
		return nil, nil
	}
	raw, _, err := persist.ReadRegular(filepath.Join(dir, "ops", node+".jsonl"), 0)
	if err != nil || int64(len(raw)) < src.Bytes || control.Sum(raw[:src.Bytes]) != src.Raw {
		return nil, ErrProtected
	}
	var rows [][]byte
	for line := range bytes.SplitSeq(raw[:src.Bytes], []byte{'\n'}) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		op, receipt, ok := decodeOp(line)
		if !ok {
			return nil, ErrProtected
		}
		if op.Seq > after && len(receipt) > 0 {
			rows = append(rows, receipt)
		}
	}
	return rows, nil
}

// Accept only additional complete records. In particular a whitespace
// rewrite and a new empty source do not authorize a new initial boundary.
func (h History) Allows(dir string, next History) bool {
	if h.CheckPrefix(dir) != nil {
		return false
	}
	changed := false
	for node, now := range next.Sources {
		old, exists := h.Sources[node]
		if exists && old == now {
			continue
		}
		if now.Bytes <= old.Bytes || now.Seq < old.Seq || now.Duplicates < old.Duplicates || now.Seq == old.Seq && now.Duplicates == old.Duplicates {
			return false
		}
		if exists && now.File != old.File {
			return false
		}
		b, _, err := persist.ReadRegular(filepath.Join(dir, "ops", node+".jsonl"), 0)
		if err != nil || old.Bytes < 0 || int64(len(b)) != now.Bytes || control.Sum(b) != now.Raw {
			return false
		}
		for _, line := range bytes.Split(b[old.Bytes:len(b)-1], []byte{'\n'}) {
			if len(bytes.TrimSpace(line)) == 0 {
				return false
			}
		}
		changed = true
	}
	for node := range h.Sources {
		if _, ok := next.Sources[node]; !ok {
			return false
		}
	}
	return changed
}

// Every operation after the selected cut has a receipt. Older receipts
// are checked separately against the immutable generation that owns them.
func (l *Log) CheckBoundary(node string, cut uint64) error {
	l.mu.Lock()
	count := len(l.receipts[node])
	size := len(l.ops[node])
	l.mu.Unlock()
	if uint64(size-count) != cut {
		return control.ErrProtected
	}
	return l.CheckSuffix(node, cut)
}

func (l *Log) CheckSuffix(node string, cut uint64) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if cut > uint64(len(l.ops[node])) {
		return control.ErrProtected
	}
	count := len(l.ops[node]) - int(cut)
	if count > len(l.receipts[node]) {
		return control.ErrProtected
	}
	for i, p := range l.receipts[node][len(l.receipts[node])-count:] {
		if l.ops[node][int(cut)+i].ID != p.Operation {
			return control.ErrProtected
		}
	}
	return nil
}

func (h History) Extends(next History) bool {
	if h.Directory != "" && next.Directory != h.Directory {
		return false
	}
	for node, old := range h.Sources {
		cur, ok := next.Sources[node]
		if !ok || cur.File != old.File || cur.Bytes < old.Bytes || cur.Seq < old.Seq || cur.Duplicates < old.Duplicates {
			return false
		}
	}
	return true
}

func (l *Log) Position(node string) (control.BusinessPosition, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	var p control.BusinessPosition
	if l.protected || !ValidNode(node) || !l.sameDirectory() {
		return p, ErrProtected
	}
	p.Node = node
	p.Sequence = uint64(len(l.ops[node]))
	var err error
	if p.Directory, err = persist.Identity(l.dir); err != nil {
		return p, ErrProtected
	}
	prev := l.proofs[node]
	path := filepath.Join(l.dir, node+".jsonl")
	fi, err := os.Lstat(path)
	if prev.info == nil {
		if !os.IsNotExist(err) {
			return p, ErrProtected
		}
		p.Sum = control.Sum(nil)
		return p, nil
	}
	if err != nil || !persist.Unchanged(prev.info, fi) {
		return p, ErrProtected
	}
	if p.File, err = persist.Identity(path); err != nil {
		return p, ErrProtected
	}
	p.Sum = hex.EncodeToString(prev.raw.Sum(nil))
	p.Size = prev.info.Size()
	return p, nil
}

// A business record may be absent or it must be the only complete
// additional line with the exact pending receipt. Never guess from the ID.
func (l *Log) RecoveryProofs(node string) ([]control.Proof, control.CheckPosition, error) {
	return l.ProofsSince(node, 0)
}

func (l *Log) ProofsSince(node string, cut uint64) ([]control.Proof, control.CheckPosition, error) {
	if l.Protected() {
		return nil, nil, ErrProtected
	}
	for origin, rows := range l.receipts {
		if origin != node && len(rows) != 0 {
			return nil, nil, ErrProtected
		}
	}
	var proofs []control.Proof
	if cut != 0 {
		if err := l.CheckSuffix(node, cut); err != nil {
			return nil, nil, err
		}
	}
	n := len(l.receipts[node])
	if cut != 0 {
		n = len(l.ops[node]) - int(cut)
	}
	proofs = append(proofs, l.receipts[node][len(l.receipts[node])-n:]...)
	return proofs, func(p control.BusinessPosition, want control.Proof) (bool, error) {
		now, e := l.Position(node)
		if e != nil || p.Node != node || p.Directory != now.Directory || p.Size < 0 || p.Size > now.Size ||
			p.File != "" && p.File != now.File || p.Sequence == ^uint64(0) || want.Operation != fmt.Sprintf("%s:%d", node, p.Sequence+1) {
			return false, ErrProtected
		}
		if p == now {
			return false, nil
		}
		if now.Sequence != p.Sequence+1 || len(proofs) == 0 || proofs[len(proofs)-1] != want {
			return false, ErrProtected
		}
		b, _, err := persist.ReadRegular(filepath.Join(l.dir, node+".jsonl"), 0)
		if err != nil || int64(len(b)) != now.Size || control.Sum(b) != now.Sum || control.Sum(b[:p.Size]) != p.Sum || bytes.Count(b[p.Size:], []byte{'\n'}) != 1 {
			return false, ErrProtected
		}
		return true, nil
	}, nil
}
