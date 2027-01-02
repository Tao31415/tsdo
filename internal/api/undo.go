package api

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"

	"tsdo/internal/core"
	"tsdo/internal/model"
)

// A short-lived Web undo is specific to one LocalMux and its open replica.
// The browser only sees an opaque reference, never a local filesystem path.
// This binding is not a durable receipt. Ordinary cross-replica restore
// still uses the separately verified deletion evidence in Core.
const submissionHeader = "X-Tsdo-Submission-ID"

func (a *API) binding(parts ...string) string {
	mac := hmac.New(sha256.New, a.undoKey[:])
	_ = json.NewEncoder(mac).Encode(parts)
	return hex.EncodeToString(mac.Sum(nil))
}

func (a *API) replicaRef() string { return a.binding("replica", a.instance, a.core.NodeID()) }

func (a *API) undoProof(id, submission, operation, entityVersion, listVersion string) string {
	return a.binding("undo", a.replicaRef(), id, submission, operation, entityVersion, listVersion)
}

func validSubmission(id string) bool {
	if len(id) != 32 || strings.ToLower(id) != id {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil
}

func (a *API) checkBinding(r *http.Request, m core.Mutation) bool {
	ids := r.Header.Values(submissionHeader)
	if len(ids) > 0 && (len(ids) != 1 || !validSubmission(ids[0])) {
		return false
	}
	deletes := r.Header.Values("X-Tsdo-Delete-ID")
	proofs := r.Header.Values("X-Tsdo-Undo")
	if len(deletes) == 0 && len(proofs) == 0 {
		return true
	}
	if m.Kind != model.KindTodoRestore || len(ids) != 1 || len(deletes) != 1 || len(proofs) != 1 ||
		!validSubmission(deletes[0]) || deletes[0] == ids[0] || m.DeleteOperation == "" || m.ListVersion == "" {
		return false
	}
	want := a.undoProof(m.Target, deletes[0], m.DeleteOperation, m.Expected, m.ListVersion)
	return hmac.Equal([]byte(proofs[0]), []byte(want))
}
