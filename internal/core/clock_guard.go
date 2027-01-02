package core

import (
	"time"

	"tsdo/internal/clock"
	"tsdo/internal/control"
	"tsdo/internal/model"
)

// This is a bounded conflict check, never a clock observation, receipt or
// progress vector. An evicted or pre-restart skip has no durable evidence.
const maxSkippedSources = 256

type skippedOp struct {
	seq    uint64
	digest string
	order  uint64
}

func (c *Core) deferAhead(op model.Op, res *ReceiveResult) bool {
	if op.HLC.Wall <= time.Now().Add(clock.MaxSkew).UnixMilli() {
		return false
	}
	if res.Deferred == nil {
		res.Deferred = make(map[string]uint64)
	}
	if seq := res.Deferred[op.Node]; seq == 0 || op.Seq < seq {
		res.Deferred[op.Node] = op.Seq
	}
	if old, ok := c.skipped[op.Node]; ok {
		if old.seq <= op.Seq {
			return true
		}
	} else if len(c.skipped) >= maxSkippedSources {
		var oldest string
		for node, item := range c.skipped {
			if oldest == "" || item.order < c.skipped[oldest].order {
				oldest = node
			}
		}
		delete(c.skipped, oldest)
	}
	c.skipOrder++
	c.skipped[op.Node] = skippedOp{op.Seq, control.Fingerprint(op), c.skipOrder}
	return true
}

func (c *Core) warnOnce(msg string) {
	for _, s := range c.warnings {
		if msg == s {
			return
		}
	}
	if len(c.warnings) < 16 {
		c.warnings = append(c.warnings, msg)
	}
}
