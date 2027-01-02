package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"tsdo/internal/events"
	"tsdo/internal/group"
)

func (a *API) groupRoutes(mux *http.ServeMux) {
	a.nearbyLocal(mux)
	a.migrationLocal(mux)
	mux.HandleFunc("POST /group/transfer", a.changeAdmin)
	mux.HandleFunc("POST /group/rebuild", func(w http.ResponseWriter, r *http.Request) {
		var id, member, revision string
		var version uint64
		var confirm bool
		if !groupRequest(w, r, map[string]any{"id": &id, "version": &version, "member_id": &member, "rebuild_revision": &revision, "confirm": &confirm}) {
			return
		}
		view, err := a.groups.Rebuild(id, version, member, revision, confirm)
		a.groupResult(w, http.StatusCreated, view, err)
	})
	mux.HandleFunc("POST /group/leave", func(w http.ResponseWriter, r *http.Request) {
		var id, member string
		var version uint64
		var confirm bool
		if !groupRequest(w, r, map[string]any{"id": &id, "version": &version, "member_id": &member, "confirm": &confirm}) {
			return
		}
		view, err := a.groups.Leave(id, version, member, confirm)
		a.groupResult(w, http.StatusOK, view, err)
	})
	mux.HandleFunc("POST /group/remove", func(w http.ResponseWriter, r *http.Request) {
		var id, target string
		var version uint64
		var confirm bool
		if !groupRequest(w, r, map[string]any{"id": &id, "version": &version, "target": &target, "confirm": &confirm}) {
			return
		}
		view, err := a.groups.Remove(id, version, target, confirm)
		a.groupResult(w, http.StatusOK, view, err)
	})
	mux.HandleFunc("GET /group", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, a.groups.Status())
	})
	mux.HandleFunc("POST /group/create", func(w http.ResponseWriter, r *http.Request) {
		if !groupRequest(w, r, nil) {
			return
		}
		view, err := a.groups.Create()
		a.groupResult(w, http.StatusCreated, view, err)
	})
	mux.HandleFunc("POST /group/pause", func(w http.ResponseWriter, r *http.Request) {
		var id, target string
		var version uint64
		var paused *bool
		if !groupRequest(w, r, map[string]any{"id": &id, "version": &version, "target": &target, "paused": &paused}) {
			return
		}
		if paused == nil {
			http.Error(w, "group_request", http.StatusBadRequest)
			return
		}
		view, err := a.groups.SetPause(id, version, target, *paused)
		a.groupResult(w, http.StatusOK, view, err)
	})
	mux.HandleFunc("POST /group/end", func(w http.ResponseWriter, r *http.Request) {
		var id string
		var version uint64
		var confirm bool
		if !groupRequest(w, r, map[string]any{"id": &id, "version": &version, "confirm": &confirm}) {
			return
		}
		view, err := a.groups.End(id, version, confirm)
		a.groupResult(w, http.StatusOK, view, err)
	})
	mux.HandleFunc("POST /group/invite", a.issueInvitation(false))
	mux.HandleFunc("POST /group/replace", a.issueInvitation(true))
	mux.HandleFunc("POST /group/invite/cancel", func(w http.ResponseWriter, r *http.Request) {
		if !groupRequest(w, r, nil) {
			return
		}
		if err := a.groups.CancelInvitations(); err != nil {
			a.groupError(w, err)
			return
		}
		a.groupChanged()
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /group/join", func(w http.ResponseWriter, r *http.Request) {
		var token string
		if !groupRequest(w, r, map[string]any{"invitation": &token}) {
			return
		}
		token = strings.TrimSpace(token)
		if token == "" || len(token) > 16384 {
			a.groupError(w, group.ErrInvite)
			return
		}
		if a.pairing != nil {
			if err := a.groups.CheckInvitation(token); err != nil {
				a.groupError(w, err)
				return
			}
			if _, err := a.pairing.Pairing(r.Context()); err != nil {
				a.groupError(w, err)
				return
			}
		}
		attempt, err := a.groups.PrepareJoin(token)
		if err != nil {
			a.groupError(w, err)
			return
		}
		a.completeJoin(w, r, attempt, token)
	})
	mux.HandleFunc("POST /group/recover", func(w http.ResponseWriter, r *http.Request) {
		if !groupRequest(w, r, nil) {
			return
		}
		attempt, err := a.groups.ResumeJoin()
		if err != nil {
			a.groupError(w, err)
			return
		}
		a.completeJoin(w, r, attempt, "")
	})
	mux.HandleFunc("POST /group/join/cancel", func(w http.ResponseWriter, r *http.Request) {
		var id string
		var confirm bool
		if !groupRequest(w, r, map[string]any{"pending_join": &id, "confirm": &confirm}) {
			return
		}
		view, err := a.groups.CancelJoin(id, confirm)
		a.groupResult(w, http.StatusOK, view, err)
	})
	// Local-only API fixtures do not have a transport. Production never
	// installs redemption or result callbacks on LocalMux.
	if a.pairing == nil {
		a.pairingRoutes(mux)
	}
}

func (a *API) changeAdmin(w http.ResponseWriter, r *http.Request) {
	var id, action, target, request string
	var version uint64
	var confirm bool
	if !groupRequest(w, r, map[string]any{"id": &id, "version": &version, "action": &action, "target": &target, "request": &request, "confirm": &confirm}) {
		return
	}
	v := a.groups.Status()
	if !confirm {
		a.groupError(w, group.ErrConfirm)
		return
	}
	if v.ID != id || v.Version != version || !v.CanTransfer(action, target, request) {
		a.groupError(w, group.ErrChanged)
		return
	}
	if action == "start" || action == "accept" {
		verifier, ok := a.pairing.(interface {
			VerifyMember(context.Context, string) bool
		})
		ctx, cancel := context.WithTimeout(r.Context(), 7*time.Second)
		defer cancel()
		if !ok || !verifier.VerifyMember(ctx, target) || ctx.Err() != nil {
			a.groupError(w, group.ErrTransferOffline)
			return
		}
	}
	view, err := a.groups.ChangeAdmin(id, version, action, target, request, confirm)
	a.groupResult(w, http.StatusOK, view, err)
}

func (a *API) PairingMux() http.Handler {
	mux := http.NewServeMux()
	a.pairingRoutes(mux)
	mux.HandleFunc("POST /nearby/redeem", a.redeemNearby)
	mux.HandleFunc("POST /migration/redeem", a.redeemMigration)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Context().Err() != nil || a.core.Protection() != "" {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func (a *API) pairingRoutes(mux *http.ServeMux) {
	a.deliveryRoutes(mux)
	mux.HandleFunc("POST /group/redeem", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Token string            `json:"invitation"`
			Join  group.JoinRequest `json:"join"`
		}
		if !groupRequest(w, r, map[string]any{"invitation": &body.Token, "join": &body.Join}) {
			return
		}
		result, err := a.groups.RedeemInvitation(body.Token, body.Join)
		if err != nil {
			a.groupError(w, err)
			return
		}
		a.groupChanged()
		writeJSON(w, http.StatusOK, result)
	})
}

// Read one flat object. Each named field is required exactly once, so two
// conflicting confirmations cannot be resolved by JSON's last-value rule.
// Never echo supplied values, unrecognized fields or decoder errors.
func groupRequest(w http.ResponseWriter, r *http.Request, fields map[string]any) bool {
	bad := func() bool {
		http.Error(w, "group_request", http.StatusBadRequest)
		return false
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 40*1024))
	if first, err := dec.Token(); err != nil || first != json.Delim('{') {
		return bad()
	}
	for dec.More() {
		token, err := dec.Token()
		key, ok := token.(string)
		if err != nil || !ok || fields[key] == nil || dec.Decode(fields[key]) != nil {
			return bad()
		}
		delete(fields, key)
	}
	if last, err := dec.Token(); err != nil || last != json.Delim('}') || len(fields) != 0 || dec.Decode(new(any)) != io.EOF {
		return bad()
	}
	return true
}

func (a *API) groupChanged() {
	if a.sync != nil {
		a.sync.SyncNow()
	}
	a.core.Hub.Publish(events.Event{Type: "group", Data: []byte("{}")})
}

func (a *API) groupResult(w http.ResponseWriter, code int, v group.Status, err error) {
	if err != nil {
		a.groupError(w, err)
		return
	}
	a.groupChanged()
	writeJSON(w, code, v)
}

func (a *API) groupError(w http.ResponseWriter, err error) {
	status := http.StatusConflict
	if errors.Is(err, group.ErrSave) || errors.Is(err, group.ErrUnavailable) || errors.Is(err, group.ErrInviteOffline) || errors.Is(err, group.ErrJoinPending) {
		status = http.StatusServiceUnavailable
	}
	// Error tokens are stable protocol values. Never echo the invitation or
	// request body, since either can contain a bearer credential.
	http.Error(w, err.Error(), status)
}

func (a *API) issueInvitation(replace bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var id, target string
		var version uint64
		var confirm bool
		var fields map[string]any
		if replace {
			fields = map[string]any{"id": &id, "version": &version, "target": &target, "confirm": &confirm}
		}
		if !groupRequest(w, r, fields) {
			return
		}
		if replace && !confirm {
			a.groupError(w, group.ErrConfirm)
			return
		}
		issuer := "http://" + r.Host + "/local/" + a.instance
		if a.pairing != nil {
			if !a.groups.Status().CanInvite() {
				a.groupError(w, group.ErrNotAdmin)
				return
			}
			var err error
			if issuer, err = a.pairing.Pairing(r.Context()); err != nil {
				a.groupError(w, err)
				return
			}
		}
		var invite group.Invitation
		var err error
		if replace {
			invite, err = a.groups.IssueReplacement(issuer, id, version, target, confirm)
		} else {
			invite, err = a.groups.IssueInvitation(issuer)
		}
		if err != nil {
			a.groupError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, invite)
	}
}
