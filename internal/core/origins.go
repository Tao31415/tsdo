package core

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"tsdo/internal/model"
	"tsdo/internal/opstore"
)

const originPageSize = 20

// HLC order, with a stable tie-breaker for old logs with incomplete clocks.
func compareOrigins(a, b *model.Op) int {
	return cmp.Or(a.HLC.Compare(b.HLC), cmp.Compare(a.Node, b.Node), cmp.Compare(a.Seq, b.Seq))
}

// Origins reads the requested snapshot directly from each operation. In
// particular, never join an old op to the latest machine with the same ID.
// Use the last shown position as the cursor so newer writes don't shift pages.
func (c *Core) Origins(target, before string) (model.OriginPage, bool) {
	var anchor model.Op
	if before != "" {
		node, raw, _ := strings.Cut(before, ":")
		seq, err := strconv.ParseUint(raw, 10, 64)
		if !opstore.ValidNode(node) || err != nil || seq == 0 {
			return model.OriginPage{}, false
		}
		var ok bool
		anchor, ok = c.Log.At(node, seq)
		if !ok || target != "" && anchor.Target != target {
			return model.OriginPage{}, false
		}
	}
	var matches []*model.Op
	for _, ops := range c.Log.All() {
		for i := range ops {
			op := &ops[i]
			if target != "" && target != op.Target || before != "" && compareOrigins(op, &anchor) >= 0 {
				continue
			}
			matches = append(matches, op)
		}
	}
	slices.SortFunc(matches, func(a, b *model.Op) int { return compareOrigins(b, a) })
	page := model.OriginPage{Entries: make([]model.OriginEntry, 0, min(originPageSize, len(matches)))}
	for _, op := range matches {
		if len(page.Entries) == originPageSize {
			page.Next = page.Entries[originPageSize-1].ID
			break
		}
		page.Entries = append(page.Entries, model.OriginEntry{
			ID: fmt.Sprintf("%s:%d", op.Node, op.Seq), Kind: op.Kind, Target: op.Target, Wall: op.HLC.Wall, NodeInfo: op.Origin(),
		})
	}
	return page, true
}
