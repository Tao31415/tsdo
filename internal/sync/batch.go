package sync

import (
	"encoding/json"
	"errors"

	"tsdo/internal/model"
)

const maxMessageBytes = 8 << 20

var errLocalSize = errors.New("local sync request exceeds 8 MiB")
var errTooLarge = errors.New("sync message exceeds 8 MiB")

// Measure the exact compact JSON representation used on the wire. The
// envelope contains [] already. Each complete operation contributes its
// encoded bytes, a separator after the first, and any new metadata.
func fitOps(ops []model.Op, empty any, extra func(int) int) (int, error) {
	raw, err := json.Marshal(empty)
	if err != nil {
		return 0, err
	}
	left := maxMessageBytes - len(raw)
	if left < 0 {
		return 0, errTooLarge
	}
	for i, op := range ops {
		if i == maxOpsPerRound {
			return i, nil
		}
		b, err := json.Marshal(op)
		if err != nil {
			return 0, err
		}
		if i > 0 {
			left--
		}
		if extra != nil {
			left -= extra(i)
		}
		left -= len(b)
		if left < 0 {
			return i, nil
		}
	}
	return len(ops), nil
}

func fitPull(reply *PullResponse) error {
	ops, more := reply.Ops, reply.Truncated
	reply.Ops = []model.Op{}
	// Only a nonempty input can become truncated by the byte budget.
	reply.Truncated = more || len(ops) > 0
	n, err := fitOps(ops, *reply, func(i int) int {
		if !more && i == len(ops)-1 {
			return 1
		} // false has one more byte than true
		return 0
	})
	if err != nil {
		return err
	}
	if n > 0 {
		reply.Ops = ops[:n]
	}
	// An empty truncated page still advertises the real vector and prefixes.
	// A range then identifies the specific entry that cannot fit.
	reply.Truncated = more || n < len(ops)
	return nil
}

func fitRange(reply *RangeResponse) error {
	ops := reply.Ops
	reply.Ops = []model.Op{}
	n, err := fitOps(ops, *reply, nil)
	if err != nil {
		return err
	}
	if n == 0 && len(ops) > 0 {
		return errTooLarge
	}
	if n > 0 {
		reply.Ops = ops[:n]
	}
	return nil
}

func (e *Engine) pushBatch(ops []model.Op) (PushRequest, error) {
	req := PushRequest{Node: e.core.NodeID(), Ops: []model.Op{}}
	all := e.core.Log.Prefixes(beforeBatch(ops))
	included := make(map[string]string)
	n, err := fitOps(ops, req, func(i int) int {
		node := ops[i].Node
		prefix, ok := all[node]
		if !ok || included[node] != "" {
			return 0
		}
		// Origin names and hexadecimal prefixes do not need JSON escapes.
		cost := len(node) + len(prefix) + len(`"":""`)
		if len(included) == 0 {
			cost += len(`,"prefixes":{}`)
		} else {
			cost++
		}
		included[node] = prefix
		return cost
	})
	if err != nil {
		return req, err
	}
	if n == 0 && len(ops) > 0 {
		return req, errTooLarge
	}
	req.Ops = ops[:n]
	// The first excluded operation may have introduced another origin.
	req.Prefixes = e.core.Log.Prefixes(beforeBatch(req.Ops))
	return req, nil
}
