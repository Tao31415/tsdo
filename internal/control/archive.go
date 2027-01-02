package control

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"tsdo/internal/persist"
)

// JournalStamp binds every original file (including a damaged intent)
// without moving it or putting its contents in a second record.
func JournalStamp(dir string) (string, error) {
	var parts []string
	for _, n := range []string{logName, headName, firstName, intentName} {
		path := filepath.Join(dir, n)
		b, fi, err := persist.ReadRegular(path, 0)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return "", ErrProtected
		}
		id, err := persist.Identity(path)
		now, e := os.Lstat(path)
		if err != nil || e != nil || !persist.Unchanged(fi, now) {
			return "", ErrProtected
		}
		parts = append(parts, n, id, Sum(b))
	}
	return Fingerprint(parts), nil
}

// Retire projects the trusted prefix of an abnormal journal, plus individual
// successful steps proven by the business rows. Unverified bytes never become
// executable plans. A first-line witness can still prove an old refusal.
func Retire(dir string, scope Scope, rows [][]byte) ([]Record, Gap, error) {
	gap := Gap{Generation: scope.Generation}
	bad := func() ([]Record, Gap, error) { return nil, gap, ErrProtected }
	read := func(n string) []byte { b, _, _ := persist.ReadRegular(filepath.Join(dir, n), 0); return b }
	data, head, first := read(logName), read(headName), read(firstName)
	records := map[string]Record{}
	var prefix *Store
	var cp checkpoint
	if json.Unmarshal(head, &cp) == nil && cp.Sequence != 0 && bytes.Equal(head, canonicalJSON(cp)) && cp.First != "" && string(first) == cp.First {
		prefix, _, _ = replayPrefix(data, cp)
	}
	if prefix == nil {
		// A pending independent head authenticates only its previous endpoint.
		if p, e := persist.Decode[intent](head); e == nil && p.Before.Sequence != 0 && p.Before.First != "" && string(first) == p.Before.First {
			prefix, _, _ = replayPrefix(data, p.Before)
		}
	}
	if prefix == nil && len(first) == 64 {
		if line, _, ok := bytes.Cut(data, []byte{'\n'}); ok && Sum(data[:len(line)+1]) == string(first) {
			cp = checkpoint{Sequence: 1, Digest: string(first), First: string(first)}
			prefix, _, _ = replayPrefix(data, cp)
		}
	}
	if prefix != nil {
		if prefix.scope != scope {
			return bad()
		}
		// Results claiming a business write require the same ordered receipts.
		if len(prefix.receipts) > len(rows) {
			return bad()
		}
		for i, p := range prefix.receipts {
			if p.Receipt != Sum(rows[i]) {
				return bad()
			}
		}
		gap.After = prefix.head.Sequence
		for id, r := range prefix.records {
			if r.Replica != scope.Replica || r.Generation != scope.Generation {
				return bad()
			}
			if !r.Terminal() {
				r.State = StateUnknown
			}
			records[id] = r
		}
	}
	var previous Version
	for i, raw := range rows {
		var e entry
		if json.Unmarshal(raw, &e) != nil || e.Decision == nil || e.Decision.Result == nil || e.Sequence <= previous || !bytes.Equal(raw, canonicalJSON(e)) {
			return bad()
		}
		previous = e.Sequence
		d := e.Decision
		q, z := d.Request, *d.Result
		if q.Replica != scope.Replica || q.Generation != scope.Generation || e.ID != q.ID || !IsHex(e.ID, 32) || !IsHex(q.Digest, 64) || e.Version == 0 || d.Base != e.Version-1 || d.End != nil || d.Rejected != "" || z.Outcome != StateCompleted || z.At.IsZero() || z.Reason != "" || z.AttemptID != "" || z.Index == 0 {
			return bad()
		}
		if e.Sequence <= gap.After {
			if prefix == nil || i >= len(prefix.receipts) || prefix.receipts[i].Receipt != Sum(raw) {
				return bad()
			}
			continue
		}
		r, found := records[e.ID]
		if !found {
			if q.CreatedAt.IsZero() {
				return bad()
			}
			r = Record{Replica: q.Replica, Generation: q.Generation, ID: q.ID, Digest: q.Digest, CreatedAt: q.CreatedAt, Plan: Plan{NoPlan: true}, State: StateUnknown}
			if validateRequest(q, false) == nil && validServerPlan(q.Plan) && Fingerprint(q.Plan) == d.PlanDigest {
				r.Plan, r.PlanDigest = q.Plan, d.PlanDigest
			}
		}
		if r.Digest != q.Digest || r.Terminal() || r.Version >= e.Version || z.Index != r.Completed()+1 {
			return bad()
		}
		if !r.Plan.NoPlan && (!sameJSON(q, r.Request()) || d.PlanDigest != r.PlanDigest || z.Index > uint64(len(r.Plan.Steps)) || !validReceipt(r, z)) {
			return bad()
		}
		r.Version, r.State, r.UpdatedAt = e.Version, StateUnknown, z.At
		r.Results = append(r.Results, z)
		records[e.ID] = r
	}
	out := make([]Record, 0, len(records))
	for _, r := range records {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, gap, nil
}
func canonicalJSON(v any) []byte { b, _ := json.Marshal(v); return b }
