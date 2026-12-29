package opstore

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"tsdo/internal/model"
)

// Log is the append-only operation log. One JSONL file per originating node:
// ops/<node>.jsonl. In-memory indexes are rebuilt from the files on Open.
type Log struct {
	dir      string
	fsync    bool
	mu       sync.Mutex
	seqs     map[string]uint64
	ops      map[string][]model.Op
	warnings []string
	prefixes map[string][]digest
}

func Open(dir string, fsync bool) (*Log, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	l := &Log{dir: dir, fsync: fsync, seqs: map[string]uint64{}, ops: map[string][]model.Op{}, prefixes: map[string][]digest{}}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, ent := range entries {
		name := ent.Name()
		if ent.IsDir() || !strings.HasSuffix(name, ".jsonl") {
			continue
		}
		node := strings.TrimSuffix(name, ".jsonl")
		if err := l.loadFile(node, filepath.Join(dir, name)); err != nil {
			return nil, err
		}
	}
	return l, nil
}

func (l *Log) loadFile(node, path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	for i, line := range bytes.Split(data, []byte("\n")) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			continue
		}
		var op model.Op
		if err := json.Unmarshal(line, &op); err != nil {
			l.warnings = append(l.warnings, fmt.Sprintf("%s line %d: corrupt json (%v)", filepath.Base(path), i+1, err))
			continue
		}
		if op.Node != node {
			l.warnings = append(l.warnings, fmt.Sprintf("%s line %d: node mismatch %q", filepath.Base(path), i+1, op.Node))
			continue
		}
		if op.Seq == 0 {
			l.warnings = append(l.warnings, fmt.Sprintf("%s line %d: missing seq", filepath.Base(path), i+1))
			continue
		}
		if op.ID == "" {
			op.ID = fmt.Sprintf("%s:%d", op.Node, op.Seq)
		}
		l.ops[node] = append(l.ops[node], op)
		if op.Seq > l.seqs[node] {
			l.seqs[node] = op.Seq
		}
	}
	sort.Slice(l.ops[node], func(a, b int) bool { return l.ops[node][a].Seq < l.ops[node][b].Seq })
	for _, op := range l.ops[node] {
		l.indexPrefix(op)
	}
	return nil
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

// Append persists op and updates in-memory indexes. Writes are idempotent:
// an op at or below the known max seq for its node is ignored.
func (l *Log) Append(op model.Op) error {
	if !ValidNode(op.Node) || op.Seq == 0 {
		return fmt.Errorf("invalid op %q", op.ID)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if op.Seq <= l.seqs[op.Node] {
		return nil
	}
	if op.ID == "" {
		op.ID = fmt.Sprintf("%s:%d", op.Node, op.Seq)
	}
	path := filepath.Join(l.dir, op.Node+".jsonl")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	b, err := json.Marshal(op)
	if err != nil {
		f.Close()
		return err
	}
	b = append(b, '\n')
	_, werr := f.Write(b)
	if werr == nil && l.fsync {
		werr = f.Sync()
	}
	cerr := f.Close()
	if werr != nil {
		return werr
	}
	if cerr != nil {
		return cerr
	}
	l.ops[op.Node] = append(l.ops[op.Node], op)
	l.indexPrefix(op)
	l.seqs[op.Node] = op.Seq
	return nil
}

func (l *Log) LastSeq(node string) uint64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.seqs[node]
}

func (l *Log) Vector() model.VectorClock {
	l.mu.Lock()
	defer l.mu.Unlock()
	vc := make(model.VectorClock, len(l.seqs))
	for k, v := range l.seqs {
		vc[k] = v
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
	l.mu.Lock()
	defer l.mu.Unlock()
	nodes := make([]string, 0, len(l.ops))
	for n := range l.ops {
		nodes = append(nodes, n)
	}
	sort.Strings(nodes)
	var out []model.Op
	for _, n := range nodes {
		after := vc[n]
		for _, op := range l.ops[n] {
			if op.Seq <= after {
				continue
			}
			if len(out) >= limit {
				return out, true
			}
			out = append(out, op)
		}
	}
	return out, false
}

func (l *Log) Range(node string, from, to uint64, limit int) []model.Op {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []model.Op
	for _, op := range l.ops[node] {
		if op.Seq < from {
			continue
		}
		if op.Seq > to {
			break
		}
		if len(out) >= limit {
			break
		}
		out = append(out, op)
	}
	return out
}

func (l *Log) All() map[string][]model.Op {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make(map[string][]model.Op, len(l.ops))
	for n, ops := range l.ops {
		out[n] = append([]model.Op{}, ops...)
	}
	return out
}

func (l *Log) Warnings() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string{}, l.warnings...)
}

func (l *Log) Dir() string { return l.dir }

// SeqGaps reports, per node, missing seq ranges in the persisted log.
func (l *Log) SeqGaps() map[string][][2]uint64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := map[string][][2]uint64{}
	for n, ops := range l.ops {
		var want uint64 = 1
		var start uint64
		inGap := false
		for _, op := range ops {
			if op.Seq == want {
				if inGap {
					out[n] = append(out[n], [2]uint64{start, want - 1})
					inGap = false
				}
				want++
				continue
			}
			if op.Seq > want {
				if !inGap {
					start = want
					inGap = true
				}
				want = op.Seq + 1
			}
		}
		if inGap {
			out[n] = append(out[n], [2]uint64{start, want - 1})
		}
	}
	return out
}
