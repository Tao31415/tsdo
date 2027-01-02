package opstore

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"tsdo/internal/model"
)

// Prefixes are a consistency check for two copies of the same history,
// never evidence of membership. Rebuild them from the log at startup.
type digest = [sha256.Size]byte

func (l *Log) indexPrefix(op model.Op) {
	chain := l.prefixes[op.Node]
	var prev digest
	if len(chain) > 0 {
		prev = chain[len(chain)-1]
	}
	l.prefixes[op.Node] = append(chain, nextDigest(prev, op))
}

func nextDigest(prev digest, op model.Op) digest {
	// Both append and replay validate and normalize before indexing.
	data, _ := json.Marshal(op)
	return sha256.Sum256(append(prev[:], data...))
}

func (l *Log) position(node string, seq uint64) (int, bool) {
	if seq == 0 || seq > uint64(len(l.ops[node])) {
		return 0, false
	}
	return int(seq - 1), true
}

// At returns a detached copy inside the verified prefix.
func (l *Log) At(node string, seq uint64) (model.Op, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	i, ok := l.position(node, seq)
	if !ok {
		return model.Op{}, false
	}
	return l.ops[node][i].Clone(), true
}

// Prefixes returns a digest per origin at the exact advertised sequence.
// Either side can compare the shorter of two overlapping histories.
func (l *Log) Prefixes(v model.VectorClock) map[string]string {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make(map[string]string, len(v))
	for node, seq := range v {
		if i, ok := l.position(node, seq); ok {
			out[node] = hex.EncodeToString(l.prefixes[node][i][:])
		}
	}
	return out
}

// CheckExtension compares a range that reaches a previously advertised
// tip against that exact tip. No history is published by this check.
func (l *Log) CheckExtension(node string, after uint64, ops []model.Op, want string) bool {
	var prev digest
	if after != 0 {
		l.mu.Lock()
		i, ok := l.position(node, after)
		if ok {
			prev = l.prefixes[node][i]
		}
		l.mu.Unlock()
		if !ok {
			return false
		}
	}
	for _, raw := range ops {
		op, ok := normalize(raw)
		if !ok || op.Node != node || op.Seq != after+1 {
			return false
		}
		prev = nextDigest(prev, op)
		after++
	}
	return hex.EncodeToString(prev[:]) == want
}
