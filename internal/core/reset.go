package core

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"tsdo/internal/control"
	"tsdo/internal/opstore"
	"tsdo/internal/persist"
)

var ErrGeneration = errors.New("submission_generation")
var ErrUnknownResult = errors.New("submission_unknown")

const chainName = "generations.json"
const generationPrefix = "generation-"

// The first generation stays at its original location. Each subsequent
// directory contains an immutable authorization and completion witness plus
// its own mutable journal. Only the root index grants write authority.
type retirement struct {
	Scope                     control.Scope
	State, Original, Previous string
	History                   opstore.History
	Gap                       control.Gap
	Projection                string
}
type resetIntent struct {
	Format                      int
	ID, Maintenance, Generation string
	At                          time.Time
	Prior                       retirement
}
type generationLink struct {
	Generation, Directory, Authorization string
}
type generationIndex struct {
	Format  int
	Links   []generationLink
	Pending *resetIntent
}
type generations struct {
	index    generationIndex
	scope    control.Scope
	home     string
	cut      uint64
	sealed   bool
	previous string
	archived []control.Record
	gaps     []control.Gap
}

func generationPath(dir, gen string) string { return filepath.Join(dir, generationPrefix+gen) }
func (g generations) active() bool          { return len(g.index.Links) > 0 }
func (g generations) pending() bool         { return g.index.Pending != nil }

// Every generation directory must be referenced. Losing or rolling back
// the root record cannot silently resurrect a still-present older journal.
func readIndex(dir string) (generationIndex, error) {
	var zero generationIndex
	fail := func() (generationIndex, error) { return zero, control.ErrProtected }
	path := filepath.Join(dir, chainName)
	x, err := persist.ReadRecord[generationIndex](path)
	if os.IsNotExist(err) {
		x.Format = 1
	} else if err != nil || x.Format != 1 || len(x.Links) == 0 && x.Pending == nil {
		return fail()
	}
	expected := map[string]bool{}
	for _, link := range x.Links {
		if !control.IsHex(link.Generation, 32) || expected[link.Generation] || !control.IsHex(link.Authorization, 64) {
			return fail()
		}
		expected[link.Generation] = true
	}
	if p := x.Pending; p != nil {
		if !control.IsHex(p.Generation, 32) || expected[p.Generation] {
			return fail()
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fail()
	}
	for _, entry := range entries {
		gen, ok := strings.CutPrefix(entry.Name(), generationPrefix)
		if !ok {
			continue
		}
		if !entry.IsDir() || !expected[gen] && (x.Pending == nil || gen != x.Pending.Generation) {
			return fail()
		}
		delete(expected, gen)
	}
	if len(expected) > 0 {
		return fail()
	}
	return x, nil
}

func stateStamp(dir string, expected State) (string, error) {
	st, file, sum, e := stateProof(dir)
	if e != nil || st.Format != 2 || st.NodeID != expected.NodeID || !st.CreatedAt.Equal(expected.CreatedAt) {
		return "", ErrInvalidState
	}
	return control.Fingerprint([]string{file, sum}), nil
}

func (g generations) retirement(dir string, st State, h opstore.History) (retirement, []control.Record, error) {
	var a retirement
	bad := func() (retirement, []control.Record, error) { return retirement{}, nil, control.ErrProtected }
	if st.Format != 2 || h.Sources[st.NodeID].Seq < g.cut {
		return bad()
	}
	stamp, err := stateStamp(dir, st)
	if err != nil {
		return bad()
	}
	rows, err := h.GenerationReceipts(dir, st.NodeID, g.cut)
	if err != nil || g.sealed && uint64(len(rows)) != h.Sources[st.NodeID].Seq-g.cut {
		return bad()
	}
	original, err := control.JournalStamp(g.home)
	if err != nil {
		return bad()
	}
	records, gap, err := control.Retire(g.home, g.scope, rows)
	// A native format number alone proves neither activation nor ownership.
	// A completed conversion or a prior completion link witnesses activation.
	if err != nil || !g.sealed && len(records) == 0 {
		return bad()
	}
	after, err := control.JournalStamp(g.home)
	if err != nil || original != after {
		return bad()
	}
	a = retirement{g.scope, stamp, original, g.previous, h, gap, control.Fingerprint(records)}
	return a, records, nil
}

func validIntent(p resetIntent, scope control.Scope) bool {
	return p.Format == 1 && control.IsHex(p.Maintenance, 32) && control.IsHex(p.ID, 32) && !p.At.IsZero() && p.Prior.Scope == scope && control.IsHex(p.Generation, 32) && p.Generation != scope.Generation
}

// Verify the whole chain from the native identity or the original conversion.
// A break, unknown directory, changed original or unreferenced tail is fatal.
func loadGenerations(dir string, st State, resume bool) (generations, error) {
	var g generations
	bad := func() (generations, error) { return generations{}, control.ErrProtected }
	var err error
	g.scope, err = initialScope(dir, st)
	if err != nil {
		return g, err
	}
	g.home = dir
	if formatPresent(dir) {
		r, e := readFormat(dir)
		if e != nil || r.Phase != "active" {
			return g, ErrConversion
		}
		g.home, g.cut, g.sealed, g.previous = filepath.Join(dir, upgradeDir), r.Boundary(), true, control.Fingerprint(r.result())
	}
	x, err := readIndex(dir)
	if err != nil || x.Pending != nil && !resume {
		return bad()
	}
	g.index = x
	if !g.active() && !g.pending() {
		return g, nil
	}
	if st.Format != 2 {
		return bad()
	}
	seen := map[string]bool{g.scope.Generation: true}
	var last opstore.History
	for _, link := range x.Links {
		path := generationPath(dir, link.Generation)
		id, e := persist.Identity(path)
		if e != nil || link.Directory != id || seen[link.Generation] {
			return bad()
		}
		p, e := persist.ReadRecord[resetIntent](filepath.Join(path, "authorization.json"))
		if e != nil || !validIntent(p, g.scope) || p.Generation != link.Generation || control.Fingerprint(p) != link.Authorization {
			return bad()
		}
		done, e := persist.ReadRecord[generationLink](filepath.Join(path, "complete.json"))
		if e != nil || done != link || !last.Extends(p.Prior.History) {
			return bad()
		}
		a, rows, e := g.retirement(dir, st, p.Prior.History)
		if e != nil || control.Fingerprint(a) != control.Fingerprint(p.Prior) {
			return bad()
		}
		g.archived = append(g.archived, rows...)
		g.gaps = append(g.gaps, a.Gap)
		g.scope.Generation = link.Generation
		g.home, g.cut, g.sealed, g.previous = path, a.History.Sources[st.NodeID].Seq, true, control.Fingerprint(link)
		last = a.History
		seen[link.Generation] = true
	}
	if p := x.Pending; p != nil && (!validIntent(*p, g.scope) || seen[p.Generation] || !last.Extends(p.Prior.History)) {
		return bad()
	}
	return g, nil
}

func (g generations) proofs(dir string, st State, lg *opstore.Log) ([]control.Proof, control.CheckPosition, error) {
	if formatPresent(dir) {
		r, err := readFormat(dir)
		if err != nil || r.verifyHistory(dir) != nil || lg.CheckBoundary(st.NodeID, r.Boundary()) != nil {
			return nil, nil, ErrConversion
		}
	}
	if g.sealed && lg.CheckSuffix(st.NodeID, g.cut) != nil {
		return nil, nil, control.ErrProtected
	}
	return lg.ProofsSince(st.NodeID, g.cut)
}

// ResetReview is an in-memory preview. Preparing the root intent is the
// first durable change. A later process may resume only that exact request.
type ResetReview struct {
	Prior       retirement
	Maintenance string
	Phase       string
	Pending     *resetIntent
	Link        generationLink
	index       generationIndex
}

func (r ResetReview) stamp() string { return control.Fingerprint([]any{r, r.index}) }

func ReviewReset(dir, maintenance string, resume bool) (ResetReview, error) {
	bad := func() (ResetReview, error) { return ResetReview{}, control.ErrProtected }
	if !control.IsHex(maintenance, 32) {
		return bad()
	}
	st, _, _, err := stateProof(dir)
	if err != nil || st.Format != 2 {
		return bad()
	}
	g, err := loadGenerations(dir, st, true)
	if err != nil || g.pending() && !resume {
		return bad()
	}
	if formatPresent(dir) {
		r, e := readFormat(dir)
		if e != nil || r.verifyHistory(dir) != nil {
			return bad()
		}
	}
	out := ResetReview{Maintenance: maintenance, index: g.index}
	if resume && !g.pending() {
		if !g.active() || Inspect(dir).Code() != 0 {
			return bad()
		}
		p, e := persist.ReadRecord[resetIntent](filepath.Join(g.home, "authorization.json"))
		if e != nil || p.Maintenance != maintenance {
			return bad()
		}
		out.Prior, out.Phase, out.Pending = p.Prior, "active", &p
		return out, nil
	}
	// A healthy journal or an exactly recoverable intent does not need a reset.
	if Inspect(dir).Integrity == nil {
		return bad()
	}
	if _, e := ReviewRecovery(dir); e == nil {
		return bad()
	}
	h, err := opstore.ReadGenerationHistory(dir, st.NodeID)
	if err != nil {
		return bad()
	}
	prior, _, err := g.retirement(dir, st, h)
	if err != nil {
		return bad()
	}
	out.Prior = prior
	if !resume {
		return out, nil
	}
	p := g.index.Pending
	if p.Maintenance != maintenance || control.Fingerprint(p.Prior) != control.Fingerprint(prior) {
		return bad()
	}
	out.Pending, out.Phase = p, "intent"
	path := generationPath(dir, p.Generation)
	fi, e := os.Lstat(path)
	if os.IsNotExist(e) {
		return out, nil
	}
	if e != nil || !fi.IsDir() {
		return bad()
	}
	id, e := persist.Identity(path)
	if e != nil {
		return bad()
	}
	auth, e := persist.ReadRecord[resetIntent](filepath.Join(path, "authorization.json"))
	if e != nil || control.Fingerprint(auth) != control.Fingerprint(p) {
		return bad()
	}
	j, e := control.Open(path, false)
	if e != nil || !j.Initialized() || !j.Empty() {
		return bad()
	}
	out.Link = generationLink{p.Generation, id, control.Fingerprint(p)}
	out.Phase = "prepared"
	done, e := persist.ReadRecord[generationLink](filepath.Join(path, "complete.json"))
	if os.IsNotExist(e) {
		return out, nil
	}
	if e != nil || done != out.Link {
		return bad()
	}
	out.Phase = "complete"
	return out, nil
}

func (r ResetReview) advance(dir string) error {
	x := r.index
	path := filepath.Join(dir, chainName)
	switch r.Phase {
	case "":
		x.Pending = &resetIntent{1, newID(16), r.Maintenance, newID(16), time.Now().UTC(), r.Prior}
		return persist.WriteRecord(path, x, len(x.Links) > 0)
	case "intent":
		return persist.PublishDir(generationPath(dir, r.Pending.Generation), func(tmp string) error {
			if err := persist.WriteRecord(filepath.Join(tmp, "authorization.json"), *r.Pending, false); err != nil {
				return err
			}
			if err := control.Initialize(tmp); err != nil {
				return err
			}
			j, err := control.Open(tmp, false)
			if err != nil || !j.Initialized() || !j.Empty() {
				return control.ErrProtected
			}
			return nil
		})
	case "prepared":
		return persist.WriteRecord(filepath.Join(generationPath(dir, r.Link.Generation), "complete.json"), r.Link, false)
	case "complete":
		x.Links = append(x.Links, r.Link)
		x.Pending = nil
		return persist.WriteRecord(path, x, true)
	}
	return control.ErrProtected
}

func (r ResetReview) Run(dir, maintenance string) error {
	return r.RunChecked(dir, maintenance, func() error { return nil })
}

// RunChecked rechecks the live maintenance witness and program identity
// before every publication, while the caller owns the exclusive lease.
func (r ResetReview) RunChecked(dir, maintenance string, validate func() error) error {
	now, err := ReviewReset(dir, maintenance, r.Phase != "")
	if err != nil || now.stamp() != r.stamp() {
		return control.ErrProtected
	}
	for now.Phase != "active" {
		if err = validate(); err != nil {
			return err
		}
		if err = now.advance(dir); err != nil {
			return err
		}
		next, e := ReviewReset(dir, maintenance, true)
		if e != nil || control.Fingerprint(next.Prior) != control.Fingerprint(r.Prior) || now.Pending != nil && control.Fingerprint(next.Pending) != control.Fingerprint(now.Pending) {
			return control.ErrProtected
		}
		now = next
	}
	return nil
}
