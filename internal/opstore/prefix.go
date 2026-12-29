package opstore

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"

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
	// Old logs can omit the HLC origin. ReceiveOps fills it on forwarding.
	if op.HLC.Node == "" {
		op.HLC.Node = op.Node
	}
	data, _ := json.Marshal(op)
	l.prefixes[op.Node] = append(chain, sha256.Sum256(append(prev[:], data...)))
}

func (l *Log) position(node string, seq uint64) (int, bool) {
	ops := l.ops[node]
	i := sort.Search(len(ops), func(i int) bool { return ops[i].Seq >= seq })
	return i, i < len(ops) && ops[i].Seq == seq
}

// At returns an immutable record, including for older logs with gaps.
func (l *Log) At(node string, seq uint64) (model.Op, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	i, ok := l.position(node, seq)
	if !ok {
		return model.Op{}, false
	}
	return l.ops[node][i], true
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
