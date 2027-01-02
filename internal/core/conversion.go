package core

import (
	"encoding/json"

	"os"
	"path/filepath"
	"time"

	"tsdo/internal/control"
	"tsdo/internal/opstore"
	"tsdo/internal/persist"
)

const upgradeDir = "upgrade"

// These fields survive every phase. The target file is made before
// publication and moved, never regenerated, so even a crash immediately
// after replacing the identity leaves a verifiable filesystem identity.
type authority struct {
	Format                                                          int
	ID, Generation, Root, Directory                                 string
	Node, Created, OriginalFile, OriginalSum, TargetFile, TargetSum string
	Original                                                        opstore.History
	At                                                              time.Time
}

type adjustment struct {
	ID, Maintenance, Conversion, Previous string
	History                               opstore.History
	At                                    time.Time
}
type phaseRecord struct {
	Phase, Authority string
	Changes          []adjustment
}
type completion struct {
	ID, Generation, Authority, Head, Target string
	Boundary                                uint64
}

// FormatReview is an ephemeral consent snapshot. Only the atomic directory
// publication creates durable authorization. An adjustment is a separate
// decision and never advances a conversion phase.
type FormatReview struct {
	authority
	Phase              string
	History            opstore.History
	Changes            []adjustment
	Head               string
	Switched, Complete bool
}

func conversionPath(dir, name string) string { return filepath.Join(dir, upgradeDir, name) }

func formatPresent(dir string) bool {
	for _, name := range []string{upgradeDir, "conversion.first", "upgrade.json"} {
		if _, err := os.Lstat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			return true
		}
	}
	return false
}

func (r FormatReview) Boundary() uint64 { return r.History.Sources[r.Node].Seq }
func (r FormatReview) approval() string { return control.Fingerprint(r.authority) }
func (r FormatReview) result() completion {
	return completion{r.ID, r.Generation, r.approval(), r.Head, r.TargetFile, r.Boundary()}
}
func (r FormatReview) setPhase(dir, phase string) error {
	return persist.WriteRecord(conversionPath(dir, "phase.json"), phaseRecord{phase, r.approval(), r.Changes}, true)
}
func (r FormatReview) finishRecord(dir string) error {
	return persist.WriteRecord(conversionPath(dir, "complete.json"), r.result(), false)
}

func stateProof(dir string) (State, string, string, error) {
	path := filepath.Join(dir, "state.json")
	raw, fi, err := persist.ReadRegular(path, 65536)
	var st State
	if err != nil || st.UnmarshalJSON(raw) != nil {
		return st, "", "", ErrInvalidState
	}
	id, err := persist.Identity(path)
	now, e := os.Lstat(path)
	if err != nil || e != nil || !os.SameFile(fi, now) {
		return st, "", "", ErrInvalidState
	}
	return st, id, control.Sum(raw), nil
}

func initialReview(dir string) (FormatReview, error) {
	var r FormatReview
	st, file, sum, err := stateProof(dir)
	if err != nil || st.Format != 1 || formatPresent(dir) || !control.Absent(dir) {
		return r, ErrConversion
	}
	x, e := readIndex(dir)
	if e != nil || x.Pending != nil || len(x.Links) != 0 {
		return r, ErrConversion
	}
	root, err := persist.Identity(dir)
	if err != nil {
		return r, ErrConversion
	}
	h, err := opstore.ReadHistory(dir)
	if err != nil {
		return r, err
	}
	r.authority = authority{Format: 1, Root: root, Node: st.NodeID, Created: st.CreatedAt.UTC().Format(time.RFC3339Nano), OriginalFile: file, OriginalSum: sum, Original: h}
	r.History = h
	return r, nil
}

func (r FormatReview) prepare(dir string) error {
	if r.Phase != "" {
		return ErrConversion
	}
	before := control.Fingerprint(r)
	now, err := initialReview(dir)
	if err != nil || control.Fingerprint(now) != before {
		return ErrConversion
	}
	st, _, _, err := stateProof(dir)
	if err != nil {
		return err
	}
	st.Format = 2
	next, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	r.ID, r.Generation, r.At = newID(16), newID(16), time.Now().UTC()
	return persist.PublishDir(filepath.Join(dir, upgradeDir), func(tmp string) error {
		var err error
		if r.Directory, err = persist.Identity(tmp); err != nil {
			return err
		}
		target := filepath.Join(tmp, "next.json")
		if err = persist.Publish(target, next, false, true); err != nil {
			return err
		}
		r.TargetSum = control.Sum(next)
		if r.TargetFile, err = persist.Identity(target); err != nil {
			return err
		}
		if err = persist.WriteRecord(filepath.Join(tmp, "authorization.json"), r.authority, false); err != nil {
			return err
		}
		if err = persist.WriteRecord(filepath.Join(tmp, "phase.json"), phaseRecord{"prepared", r.approval(), nil}, false); err != nil {
			return err
		}
		if err = control.Initialize(tmp); err != nil {
			return err
		}
		j, err := control.Open(tmp, false)
		if err != nil || !j.Initialized() || !j.Empty() {
			return ErrConversion
		}
		verify, err := initialReview(dir)
		if err != nil || control.Fingerprint(verify) != before {
			return ErrConversion
		}
		return nil
	})
}

// readFormat verifies permanent records without comparing today's complete
// history to a past endpoint. Partial conversions do that in ReviewFormat.
func readFormat(dir string) (FormatReview, error) {
	var r FormatReview
	bad := func() (FormatReview, error) { return FormatReview{}, ErrConversion }
	root, e := persist.Identity(dir)
	u := filepath.Join(dir, upgradeDir)
	fi, err := os.Lstat(u)
	if e != nil || err != nil || !fi.IsDir() || !control.Absent(dir) {
		return bad()
	}
	if _, e := os.Lstat(filepath.Join(dir, "upgrade.json")); !os.IsNotExist(e) {
		return bad()
	}
	id, e := persist.Identity(u)
	a, err := persist.ReadRecord[authority](conversionPath(dir, "authorization.json"))
	if e != nil || err != nil || a.Format != 1 || a.Directory != id || a.Root != root || !control.IsHex(a.ID, 32) || !control.IsHex(a.Generation, 32) || a.At.IsZero() {
		return bad()
	}
	r.authority = a
	ph, err := persist.ReadRecord[phaseRecord](conversionPath(dir, "phase.json"))
	if err != nil || ph.Authority != r.approval() {
		return bad()
	}
	r.Phase, r.Head, r.History, r.Changes = ph.Phase, ph.Authority, a.Original, ph.Changes
	for _, change := range ph.Changes {
		if change.Previous != r.Head || change.Conversion != a.ID || change.Maintenance == "" || !control.IsHex(change.ID, 32) || change.At.IsZero() {
			return bad()
		}
		r.Head, r.History = control.Fingerprint(change), change.History
	}
	st, file, sum, err := stateProof(dir)
	if err != nil || st.NodeID != a.Node || st.CreatedAt.UTC().Format(time.RFC3339Nano) != a.Created {
		return bad()
	}
	r.Switched = st.Format == 2
	target := conversionPath(dir, "next.json")
	if r.Switched {
		if file != a.TargetFile || sum != a.TargetSum {
			return bad()
		}
		if _, e := os.Lstat(target); !os.IsNotExist(e) {
			return bad()
		}
	} else {
		if file != a.OriginalFile || sum != a.OriginalSum {
			return bad()
		}
		b, _, err := persist.ReadRegular(target, 65536)
		actual, e := persist.Identity(target)
		if err != nil || e != nil || actual != a.TargetFile || control.Sum(b) != a.TargetSum {
			return bad()
		}
	}
	done, err := persist.ReadRecord[completion](conversionPath(dir, "complete.json"))
	r.Complete = err == nil
	if r.Complete && done != r.result() || err != nil && !os.IsNotExist(err) {
		return bad()
	}
	switch r.Phase {
	case "prepared":
		if r.Switched || r.Complete {
			return bad()
		}
	case "sealed":
		if r.Complete {
			return bad()
		}
	case "identity-switched":
		if !r.Switched {
			return bad()
		}
	case "active":
		if !r.Switched || !r.Complete {
			return bad()
		}
	default:
		return bad()
	}
	// An independent create-only witness prevents a lost conversion directory
	// from making the switched identity look like a fresh native replica.
	bound, e := persist.ReadRecord[completion](filepath.Join(dir, "conversion.first"))
	if e == nil {
		if bound != r.result() || r.Phase == "prepared" {
			return bad()
		}
	} else if !os.IsNotExist(e) || r.Switched {
		return bad()
	}
	return r, nil
}

func (r FormatReview) verifyHistory(dir string) error {
	// Independently replay every prior range, including byte-identical
	// duplicates. No adjustment may discard a source or move its boundary back.
	old := r.Original
	for _, change := range r.Changes {
		if !old.Extends(change.History) || old.CheckPrefix(dir) != nil {
			return ErrConversion
		}
		old = change.History
	}
	return old.CheckPrefix(dir)
}

func ReviewFormat(dir string, resume bool) (FormatReview, error) {
	if !resume {
		return initialReview(dir)
	}
	r, err := readFormat(dir)
	if err != nil || r.verifyHistory(dir) != nil {
		return r, ErrConversion
	}
	if r.Phase == "active" {
		v := Inspect(dir)
		if v.Code() != 0 {
			return r, ErrConversion
		}
		return r, nil
	}
	x, e := readIndex(dir)
	if e != nil || x.Pending != nil || len(x.Links) != 0 {
		return r, ErrConversion
	}
	j, err := control.Open(filepath.Join(dir, upgradeDir), false)
	if err != nil || !j.Initialized() {
		return r, control.ErrProtected
	}
	if !j.Empty() {
		return r, ErrConversion
	}
	h, err := opstore.ReadHistory(dir)
	if err != nil || control.Fingerprint(h) != control.Fingerprint(r.History) {
		return r, ErrConversion
	}
	return r, nil
}

func (r FormatReview) Run(dir string) error {
	now, err := ReviewFormat(dir, r.Phase != "")
	if err != nil || control.Fingerprint(now) != control.Fingerprint(r) {
		return ErrConversion
	}
	if r.Phase == "" {
		if err = r.prepare(dir); err != nil {
			return err
		}
	}
	for {
		step, err := ReviewFormat(dir, true)
		if err != nil {
			return err
		}
		if r.ID != "" && (step.ID != r.ID || step.Head != r.Head) {
			return ErrConversion
		}
		if r.ID == "" && (step.OriginalSum != r.OriginalSum || step.Root != r.Root || control.Fingerprint(step.History) != control.Fingerprint(r.History)) {
			return ErrConversion
		}
		r = step
		switch r.Phase {
		case "prepared":
			err = r.setPhase(dir, "sealed")
		case "sealed":
			if !r.Switched {
				anchor := filepath.Join(dir, "conversion.first")
				if _, e := os.Lstat(anchor); os.IsNotExist(e) {
					if err = persist.WriteRecord(anchor, r.result(), false); err != nil {
						return err
					}
					continue
				}
				if err = os.Rename(conversionPath(dir, "next.json"), filepath.Join(dir, "state.json")); err != nil {
					return err
				}
				if err = persist.SyncDir(dir); err != nil {
					return err
				}
				err = persist.SyncDir(filepath.Join(dir, upgradeDir))
			} else {
				err = r.setPhase(dir, "identity-switched")
			}
		case "identity-switched":
			if r.Complete {
				err = r.setPhase(dir, "active")
			} else {
				err = r.finishRecord(dir)
			}
		case "active":
			return nil
		default:
			return ErrConversion
		}
		if err != nil {
			return err
		}
	}
}

type AdjustmentReview struct {
	Previous FormatReview
	Current  opstore.History
}

func ReviewAdjustment(dir string) (AdjustmentReview, error) {
	var out AdjustmentReview
	x, e := readIndex(dir)
	if e != nil || x.Pending != nil || len(x.Links) != 0 {
		return out, ErrConversion
	}
	r, err := readFormat(dir)
	if err != nil || r.Phase != "prepared" || r.verifyHistory(dir) != nil {
		return out, ErrConversion
	}
	j, err := control.Open(filepath.Join(dir, upgradeDir), false)
	if err != nil || !j.Initialized() || !j.Empty() {
		return out, ErrConversion
	}
	h, err := opstore.ReadHistory(dir)
	if err != nil || !r.History.Allows(dir, h) {
		return out, ErrConversion
	}
	return AdjustmentReview{r, h}, nil
}
func (a AdjustmentReview) Accept(dir, maintenance string) error {
	current, err := ReviewAdjustment(dir)
	if err != nil || maintenance == "" || control.Fingerprint(current) != control.Fingerprint(a) {
		return ErrConversion
	}
	r := a.Previous
	// The entire immutable chain, including the old endpoint, is referenced
	// by a single atomic phase file. Never overwrite the original authority.
	r.Changes = append(r.Changes, adjustment{newID(16), maintenance, r.ID, r.Head, a.Current, time.Now().UTC()})
	if err = r.setPhase(dir, "prepared"); err != nil {
		return err
	}
	after, err := ReviewFormat(dir, true)
	if err != nil || after.Head != control.Fingerprint(r.Changes[len(r.Changes)-1]) {
		return ErrConversion
	}
	return nil
}

func FormatStatus(dir string) (string, error) {
	if !formatPresent(dir) {
		return "", nil
	}
	r, err := readFormat(dir)
	return r.Phase, err
}

func OpenJournal(dir string, durable bool) (*control.Store, error) {
	st, e := ReadState(filepath.Join(dir, "state.json"))
	if e != nil {
		return nil, e
	}
	g, e := loadGenerations(dir, st, false)
	if e != nil {
		return nil, e
	}
	j, e := control.Open(g.home, durable)
	if e != nil || g.sealed && !j.Initialized() {
		return nil, control.ErrProtected
	}
	return j, nil
}
