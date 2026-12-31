package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"tsdo/internal/group"
)

func (a *API) migrationLocal(mux *http.ServeMux) {
	mux.HandleFunc("POST /group/migration/open", func(w http.ResponseWriter, r *http.Request) {
		var g group.Status
		if !groupRequest(w, r, map[string]any{"id": &g.ID, "version": &g.Version}) {
			return
		}
		shown := a.groups.Status()
		if a.pairing == nil || shown.ID != g.ID || shown.Version != g.Version || !shown.CanHostMigration {
			a.groupError(w, group.ErrMigration)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
		defer cancel()
		entry, err := a.pairing.OpenMigration(ctx, shown, a.migrationMux(), a.groupChanged)
		if err != nil {
			a.groupError(w, err)
			return
		}
		a.groupChanged()
		writeJSON(w, http.StatusCreated, entry)
	})
	mux.HandleFunc("POST /group/migration/apply", func(w http.ResponseWriter, r *http.Request) {
		var input string
		var shown group.Status
		if !groupRequest(w, r, map[string]any{"entry": &input, "id": &shown.ID, "version": &shown.Version, "member_id": &shown.MemberID}) {
			return
		}
		e, err := a.groups.ParseMigration(strings.TrimSpace(input))
		if err != nil || a.pairing == nil {
			a.groupError(w, group.ErrMigration)
			return
		}
		attempt, err := a.groups.StartMigration(e, shown)
		if err != nil {
			a.groupError(w, err)
			return
		}
		client, closeClient := a.pairing.MigrationClient(e.Address)
		var proposal group.MigrationProposal
		err = callback(r.Context(), client, "http://migration/migration/apply", attempt.Claim(), &proposal)
		if err == nil {
			err = a.groups.ShowMigration(attempt, proposal)
		} else if err != group.ErrMigrationProof && err != group.ErrMigrationRetained {
			err = group.ErrMigration
		}
		if err == nil && a.pairing.RunNearby(func(ctx context.Context) {
			defer closeClient()
			a.watchMigration(ctx, client, attempt)
		}) {
			a.groupResult(w, http.StatusAccepted, a.groups.Status(), nil)
			return
		}
		closeClient()
		if err == nil {
			a.groups.ExpireMigration(attempt.Done())
			err = group.ErrMigration
		}
		a.groupError(w, err)
	})
	for _, action := range []string{"approve", "confirm", "cancel"} {
		mux.HandleFunc("POST /group/migration/"+action, func(w http.ResponseWriter, r *http.Request) {
			var id, request, target, expected string
			var confirm bool
			fields := map[string]any{"id": &id, "request": &request}
			if action != "cancel" {
				fields["confirm"] = &confirm
				if m := a.groups.Status().Migration; m != nil && m.Replace != "" {
					expected = m.Replace
					fields["replace"] = &target
				}
			}
			if !groupRequest(w, r, fields) {
				return
			}
			if expected != target {
				a.groupError(w, group.ErrMigration)
				return
			}
			if action == "approve" {
				err := a.groups.ApproveMigrationTarget(id, request, target, confirm)
				a.groupResult(w, http.StatusAccepted, a.groups.Status(), err)
				return
			}
			if action == "confirm" && !confirm {
				a.groupError(w, group.ErrConfirm)
				return
			}
			if a.pairing == nil {
				a.groupError(w, group.ErrMigration)
				return
			}
			addr, q, err := a.groups.MigrationQuery(id, request, action == "cancel")
			if err != nil {
				a.groupError(w, err)
				return
			}
			if addr == "" {
				a.groupResult(w, http.StatusOK, a.groups.Status(), nil)
				return
			}
			client, closeClient := a.pairing.PairClient(addr)
			timeout := 8 * time.Second
			if q.Cancel {
				timeout = 2 * time.Second
			}
			ctx, cancel := context.WithTimeout(r.Context(), timeout)
			defer cancel()
			var g group.MigrationGrant
			err = callback(ctx, client, "http://migration/migration/grant", q, &g)
			closeClient()
			if q.Cancel {
				a.groupResult(w, http.StatusOK, a.groups.Status(), nil)
				return
			}
			if err == group.ErrMigrationWaiting {
				a.groupError(w, err)
				return
			}
			if err != nil || g.ID != id || g.Request != request || g.Replace != target || ctx.Err() != nil {
				if err == group.ErrMigration || err == group.ErrMigrationProof {
					_, _, _ = a.groups.MigrationQuery(id, request, true)
					a.groupChanged()
				}
				a.groupError(w, group.ErrMigration)
				return
			}
			view, err := a.finishMigration(ctx, g)
			a.groupChanged()
			if err != nil {
				a.groupError(w, err)
				return
			}
			writeJSON(w, http.StatusCreated, view)
		})
	}
}

// Keep the verification tunnel separate from the eventual pairing client.
// Learn the exact grant and its deadline without requiring a second paste.
// Only a local confirmation can initiate a fresh check and cutover.
func (a *API) watchMigration(ctx context.Context, client *http.Client, attempt *group.MigrationAttempt) {
	defer a.groupChanged()
	defer a.groups.ExpireMigration(attempt.Done())
	defer func() {
		if q, ok := attempt.Withdrawal(); ok {
			ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
			defer cancel()
			_ = callback(ctx, client, "http://migration/migration/grant", q, &group.MigrationGrant{})
		}
	}()
	claim := attempt.Claim()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	var deadline <-chan time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-attempt.Done():
			return
		case <-deadline:
			return
		case <-tick.C:
		}
		_, q, err := a.groups.MigrationQuery(claim.ID, claim.Request, false)
		if err != nil {
			return
		}
		var g group.MigrationGrant
		err = callback(ctx, client, "http://migration/migration/grant", q, &g)
		if err == group.ErrMigrationProof || err == group.ErrMigration {
			return
		}
		if err != nil {
			continue
		}
		if a.groups.ReceiveMigration(g) != nil {
			return
		}
		tick.Stop()
		deadline = time.After(a.groups.MigrationRemaining(attempt.Done()))
		a.groupChanged()
	}
}

// Accept only the canonical protocol objects, including nested evidence.
// No decoder error or private input is reflected to the caller.
func migrationBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err == nil && json.Unmarshal(data, dst) == nil {
		canonical, _ := json.Marshal(dst)
		if bytes.Equal(data, canonical) {
			return true
		}
	}
	http.Error(w, "group_request", http.StatusBadRequest)
	return false
}

func (a *API) migrationMux() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /migration/apply", func(w http.ResponseWriter, r *http.Request) {
		var c group.MigrationClaim
		if !migrationBody(w, r, &c) {
			return
		}
		p, err := a.groups.CheckMigration(c)
		if err != nil {
			a.groupError(w, err)
			return
		}
		a.groupChanged()
		writeJSON(w, http.StatusOK, p)
	})
	mux.HandleFunc("POST /migration/grant", func(w http.ResponseWriter, r *http.Request) {
		var q group.MigrationQuery
		if !migrationBody(w, r, &q) {
			return
		}
		g, err := a.groups.GrantMigration(q)
		if err != nil {
			a.groupError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, g)
	})
	return mux
}

// Only the private pairing service can publish a new roster.
func (a *API) redeemMigration(w http.ResponseWriter, r *http.Request) {
	var x group.MigrationRedemption
	if !migrationBody(w, r, &x) {
		return
	}
	result, err := a.groups.RedeemMigration(x)
	if err != nil {
		a.groupError(w, err)
		return
	}
	a.groupChanged()
	writeJSON(w, http.StatusOK, result)
}

func (a *API) finishMigration(ctx context.Context, g group.MigrationGrant) (group.Status, error) {
	attempt, err := a.groups.DetachMigration(g, true)
	if err != nil {
		return group.Status{}, err
	}
	defer a.groups.Release(attempt)
	return a.exchange(ctx, attempt, "")
}

// Only a challenge verified against the original administrator can trigger
// a send after binding. A missing or truncated HTTP response cannot.
func (a *API) exchangeMigration(ctx context.Context, client *http.Client, attempt *group.JoinAttempt, result *group.JoinResult) error {
	bound := attempt.Bound()
	if bound {
		err := a.retrieve(ctx, client, "http://pairing", attempt, result)
		if err != errMigrationAbsent {
			return err
		}
	}
	x, err := a.groups.BindMigration(attempt)
	if err != nil {
		return err
	}
	err = callback(ctx, client, "http://pairing/migration/redeem", x, result)
	if err == nil {
		return nil
	}
	if err == group.ErrMigration || err == group.ErrMigrationProof || err == group.ErrInviteExpired {
		// A previous send could still have succeeded. Never discard its
		// keys based on rejection of a retry.
		if !bound {
			if saveErr := a.groups.RejectJoin(attempt); saveErr != nil {
				return saveErr
			}
		}
		return err
	}
	return group.ErrJoinPending
}
