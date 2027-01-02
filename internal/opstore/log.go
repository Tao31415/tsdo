package opstore

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"tsdo/internal/control"
	"tsdo/internal/model"
	"tsdo/internal/persist"
)

// Log is the append-only operation log. One JSONL file per originating node:
// ops/<node>.jsonl. In-memory indexes are rebuilt from the files on Open.
type Log struct {
	dir       string
	fsync     bool
	mu        sync.Mutex
	dirInfo   os.FileInfo
	readOnly  bool
	protected bool
	receipts  map[string][]control.Proof
	proofs    map[string]fileProof
	gaps      map[string][][2]uint64
	ops       map[string][]model.Op
	warnings  []string
	prefixes  map[string][]digest
}

var ErrProtected = errors.New("operation history requires inspection")

func Open(dir string, fsync bool) (*Log, error) {
	return open(dir, fsync, false)
}

// OpenReadOnly never creates the directory. Damaged histories retain only
// their verified prefixes for local diagnosis, even when the writer refuses
// startup.
func OpenReadOnly(dir string) (*Log, error) {
	return open(dir, false, true)
}

func open(dir string, fsync, readOnly bool) (*Log, error) {
	if !readOnly {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return nil, err
		}
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, ErrProtected
	}
	l := &Log{receipts: map[string][]control.Proof{}, dir: dir, dirInfo: info, fsync: fsync, readOnly: readOnly, ops: map[string][]model.Op{}, prefixes: map[string][]digest{}, proofs: map[string]fileProof{}, gaps: map[string][][2]uint64{}}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, ent := range entries {
		node, ok := strings.CutSuffix(ent.Name(), ".jsonl")
		if !ok {
			continue
		}
		if !ValidNode(node) {
			l.protected = true
			l.warnings = append(l.warnings, "invalid origin filename")
			continue
		}
		o, err := l.readOrigin(node)
		if err != nil {
			return nil, err
		}
		if o.State != FileStable {
			l.protected = true
			l.warnings = append(l.warnings, fmt.Sprintf("%s: %s %s", node, o.State, o.Reason))
			if o.gap[0] != 0 {
				l.gaps[node] = [][2]uint64{o.gap}
			}
		}
		if o.Duplicates > 0 {
			l.warnings = append(l.warnings, fmt.Sprintf("%s: %d duplicate records", node, o.Duplicates))
		}
		if o.Identity != nil {
			l.proofs[node] = o.proof
		}
		if len(o.ops) > 0 {
			l.ops[node] = o.ops
			l.receipts[node] = o.receipts
			for _, op := range o.ops {
				l.indexPrefix(op)
			}
		}
	}
	if !l.sameDirectory() {
		return nil, ErrProtected
	}
	return l, nil
}

func (l *Log) sameDirectory() bool {
	fi, err := os.Lstat(l.dir)
	return err == nil && os.SameFile(l.dirInfo, fi)
}

func (l *Log) Protected() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.protected
}

// Protect stops all further appends if a durable operation and the
// materialized result disagree. Only a fresh inspection can clear it.
func (l *Log) Protect() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.protected = true
	l.warnings = append(l.warnings, "operation result could not be verified")
}

// EntityOps returns only the verified history for one exact typed target.
// Recovery checks must consider all origins, not just the latest entry.
func (l *Log) EntityOps(kind, id string) []model.Op {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []model.Op
	for _, ops := range l.ops {
		for _, op := range ops {
			if op.Target == id && op.EntityKind() == kind {
				out = append(out, op.Clone())
			}
		}
	}
	return out
}

// ValidNode reports whether node is safe to use as a log file name. Node IDs
// arrive from the network, so they must be restricted to a safe charset
// before touching the filesystem.
func ValidNode(node string) bool {
	if node == "" || len(node) > 64 {
		return false
	}
	for _, r := range node {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
		default:
			return false
		}
	}
	return true
}

// Append accepts only the next position or an exact replay. Any uncertain
// disk outcome disables subsequent appends across all origins.
func (l *Log) Append(op model.Op) error {
	return l.AppendWithReceipt(op, nil, nil)
}

func (l *Log) VerifyLocal(node string, journal *control.Store, scope control.Scope) error {
	l.mu.Lock()
	proofs := append([]control.Proof(nil), l.receipts[node]...)
	for source, rows := range l.receipts {
		if source != node && len(rows) > 0 {
			l.mu.Unlock()
			return control.ErrProtected
		}
	}
	l.mu.Unlock()
	return journal.Verify(scope, proofs)
}

// CheckFiles detects replacement, truncation and unexpected origin files
// before a live writer exposes its earlier snapshot to another peer.
func (l *Log) CheckFiles() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	fail := func() error { l.protected = true; return ErrProtected }
	if l.protected || !l.sameDirectory() {
		return fail()
	}
	entries, err := os.ReadDir(l.dir)
	if err != nil {
		return fail()
	}
	seen := 0
	for _, entry := range entries {
		node, ok := strings.CutSuffix(entry.Name(), ".jsonl")
		if !ok {
			continue
		}
		prior := l.proofs[node].info
		fi, err := entry.Info()
		if err != nil || !persist.Unchanged(prior, fi) {
			return fail()
		}
		seen++
	}
	if seen != len(l.proofs) {
		return fail()
	}
	return nil
}

// Hold the log lock until the independent checkpoint is durable. Only the
// disk representation has a receipt. Every in-memory index uses model.Op.
func (l *Log) AppendWithReceipt(op model.Op, receipt []byte, finish func() error) error {
	var local control.Proof
	if receipt != nil {
		var err error
		local, err = control.DecodeProof(receipt, op)
		if err != nil || finish == nil {
			return ErrProtected
		}
	}
	op, ok := normalize(op)
	if !ok {
		return fmt.Errorf("invalid operation")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.protected || l.readOnly {
		return ErrProtected
	}
	if !l.sameDirectory() {
		l.protected = true
		return ErrProtected
	}
	if i, ok := l.position(op.Node, op.Seq); ok {
		if receipt == nil && sameOperation(l.ops[op.Node][i], op) {
			return nil
		}
		return fmt.Errorf("conflicting operation")
	}
	if op.Seq != uint64(len(l.ops[op.Node]))+1 {
		return fmt.Errorf("operation sequence gap")
	}
	b, err := json.Marshal(op)
	if err != nil {
		return err
	}
	if receipt != nil {
		b = append(b[:len(b)-1], []byte(`,"local_receipt":`)...)
		b = append(b, receipt...)
		b = append(b, '}')
	}
	b = append(b, '\n')
	path := filepath.Join(l.dir, op.Node+".jsonl")
	proof := l.proofs[op.Node]
	info, err := persist.Append(path, proof.info, b, l.fsync)
	if err != nil {
		l.protected = true
		l.warnings = append(l.warnings, "operation append could not be verified")
		return errors.Join(ErrProtected, err)
	}
	if finish != nil {
		if err := finish(); err != nil {
			l.protected = true
			return errors.Join(ErrProtected, err)
		}
		l.receipts[op.Node] = append(l.receipts[op.Node], local)
	}
	if proof.raw == nil {
		proof.raw = sha256.New()
	}
	proof.raw.Write(b)
	proof.info = info
	l.proofs[op.Node] = proof
	l.ops[op.Node] = append(l.ops[op.Node], op.Clone())
	l.indexPrefix(op)
	return nil
}

func (l *Log) LastSeq(node string) uint64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	return uint64(len(l.ops[node]))
}

func (l *Log) Vector() model.VectorClock {
	l.mu.Lock()
	defer l.mu.Unlock()
	vc := make(model.VectorClock, len(l.ops))
	for k, v := range l.ops {
		vc[k] = uint64(len(v))
	}
	return vc
}

func (l *Log) Nodes() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]string, 0, len(l.ops))
	for n := range l.ops {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// OpsSince returns ops missing from vc, ordered by node then seq, capped at
// limit. truncated reports whether more ops remain.
func (l *Log) OpsSince(vc model.VectorClock, limit int) ([]model.Op, bool) {
	ops, more, _ := l.BatchSince(vc, limit)
	return ops, more
}

// BatchSince takes the advertised vector and page under one read lock.
// A concurrent append cannot turn an end-of-history page into a gap.
func (l *Log) BatchSince(vc model.VectorClock, limit int) ([]model.Op, bool, model.VectorClock) {
	l.mu.Lock()
	defer l.mu.Unlock()
	view := make(model.VectorClock, len(l.ops))
	for n, ops := range l.ops {
		if len(ops) > 0 {
			view[n] = uint64(len(ops))
		}
	}
	nodes := make([]string, 0, len(l.ops))
	for n := range l.ops {
		nodes = append(nodes, n)
	}
	sort.Strings(nodes)
	var out []model.Op
	for _, n := range nodes {
		after := vc[n]
		if after >= uint64(len(l.ops[n])) {
			continue
		}
		for _, op := range l.ops[n][after:] {
			if len(out) >= limit {
				return out, true, view
			}
			out = append(out, op.Clone())
		}
	}
	return out, false, view
}

func (l *Log) Range(node string, from, to uint64, limit int) []model.Op {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []model.Op
	start := max(from, 1) - 1
	if start >= uint64(len(l.ops[node])) {
		return nil
	}
	for _, op := range l.ops[node][start:] {
		if op.Seq > to {
			break
		}
		if len(out) >= limit {
			break
		}
		out = append(out, op.Clone())
	}
	return out
}

func (l *Log) All() map[string][]model.Op {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make(map[string][]model.Op, len(l.ops))
	for n, ops := range l.ops {
		out[n] = make([]model.Op, len(ops))
		for i, op := range ops {
			out[n][i] = op.Clone()
		}
	}
	return out
}

func (l *Log) Warnings() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string{}, l.warnings...)
}

func (l *Log) Dir() string { return l.dir }

// SeqGaps reports the first gap per origin. Nothing past that boundary
// contributes to the vector, prefixes or further diagnostic claims.
func (l *Log) SeqGaps() map[string][][2]uint64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make(map[string][][2]uint64, len(l.gaps))
	for n, gaps := range l.gaps {
		out[n] = append([][2]uint64(nil), gaps...)
	}
	return out
}

// EmptyReadOnly represents an initialized identity with no operations on
// disk yet. Unlike Open it cannot create the operations directory.
func EmptyReadOnly(dir string) *Log {
	return &Log{dir: dir, readOnly: true, ops: map[string][]model.Op{}}
}
