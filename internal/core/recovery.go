package core

import (
	"path/filepath"

	"tsdo/internal/control"
	"tsdo/internal/opstore"
)

// The regular opener must refuse pending evidence. Maintenance independently
// verifies identity, authorization, business sequence and both journals.
func ReviewRecovery(dir string) (control.Recovery, error) {
	var zero control.Recovery
	st, err := ReadState(filepath.Join(dir, "state.json"))
	if err != nil || st.Format != 2 {
		return zero, ErrInvalidState
	}
	g, err := loadGenerations(dir, st, false)
	if err != nil {
		return zero, err
	}
	lg, err := opstore.OpenReadOnly(filepath.Join(dir, "ops"))
	if err != nil || lg.Protected() {
		return zero, opstore.ErrProtected
	}
	proofs, check, err := g.proofs(dir, st, lg)
	if err != nil {
		return zero, err
	}
	return control.ReviewRecovery(g.home, g.scope, proofs, check)
}
