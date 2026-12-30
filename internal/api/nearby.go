package api

import (
	"context"
	"net/http"
	"time"

	"tsdo/internal/group"
)

func (a *API) nearbyLocal(mux *http.ServeMux) {
	mux.HandleFunc("POST /group/nearby/browse", func(w http.ResponseWriter, r *http.Request) {
		if !groupRequest(w, r, nil) {
			return
		}
		if a.pairing == nil {
			a.groupError(w, group.ErrDiscovery)
			return
		}
		ids, err := a.pairing.Browse(r.Context())
		if err != nil {
			a.groupError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, ids)
	})
	mux.HandleFunc("POST /group/nearby/open", func(w http.ResponseWriter, r *http.Request) {
		var id string
		var version uint64
		if !groupRequest(w, r, map[string]any{"id": &id, "version": &version}) {
			return
		}
		g := a.groups.Status()
		if !g.CanInvite() {
			a.groupError(w, group.ErrNotAdmin)
			return
		}
		if id != g.ID || version != g.Version {
			a.groupError(w, group.ErrChanged)
			return
		}
		if a.pairing == nil {
			a.groupError(w, group.ErrDiscovery)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
		defer cancel()
		err := a.pairing.OpenNearby(ctx, g, a.serveWindow, a.groupChanged)
		a.groupResult(w, http.StatusCreated, a.groups.Status(), err)
	})
	mux.HandleFunc("POST /group/nearby/apply", func(w http.ResponseWriter, r *http.Request) {
		var id string
		var confirm bool
		if !groupRequest(w, r, map[string]any{"id": &id, "confirm": &confirm}) {
			return
		}
		if !confirm {
			a.groupError(w, group.ErrConfirm)
			return
		}
		if a.pairing == nil {
			a.groupError(w, group.ErrDiscovery)
			return
		}
		v := a.groups.Status()
		if v.State == group.Unavailable {
			a.groupError(w, group.ErrUnavailable)
			return
		}
		if v.RejoinBlocked {
			a.groupError(w, group.ErrSourceConflict)
			return
		}
		if v.PendingJoin != "" || v.Nearby != nil && v.State != group.Active {
			a.groupError(w, group.ErrWindowBusy)
			return
		}
		if !v.CanPair() {
			a.groupError(w, group.ErrAlreadyGrouped)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
		defer cancel()
		err := a.applyNearby(ctx, id)
		a.groupResult(w, http.StatusAccepted, a.groups.Status(), err)
	})
	mux.HandleFunc("POST /group/nearby/cancel", func(w http.ResponseWriter, r *http.Request) {
		var id, request string
		if !groupRequest(w, r, map[string]any{"id": &id, "request": &request}) {
			return
		}
		err := a.groups.CancelWindow(id, request)
		a.groupResult(w, http.StatusOK, a.groups.Status(), err)
	})
	mux.HandleFunc("POST /group/approve", a.approveNearby(false))
	mux.HandleFunc("POST /group/approve-replacement", a.approveNearby(true))
}

func (a *API) approveNearby(replace bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var id, request, code, target string
		var confirm bool
		fields := map[string]any{"id": &id, "request": &request, "code": &code, "confirm": &confirm}
		if replace {
			fields["target"] = &target
		}
		if !groupRequest(w, r, fields) {
			return
		}
		var err error
		if replace {
			err = a.groups.ApproveReplacement(id, request, code, target, confirm)
		} else {
			err = a.groups.ApproveWindow(id, request, code, confirm)
		}
		a.groupResult(w, http.StatusAccepted, a.groups.Status(), err)
	}
}

type checkRequest struct {
	ID      string `json:"id"`
	Request string `json:"request"`
	Digest  string `json:"digest"`
	Cancel  bool   `json:"cancel"`
}
type checkReply struct {
	Proposal *group.Proposal `json:"proposal,omitempty"`
}

// No other HTTP handler is mounted on the public, disposable endpoint.
// peer always comes from the transport, never from a header or the body.
func (a *API) serveWindow(peer string, w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	switch r.URL.Path {
	case "/nearby/request":
		var id, commit string
		if !groupRequest(w, r, map[string]any{"id": &id, "commit": &commit}) {
			return
		}
		reply, err := a.groups.RequestWindow(id, peer, commit)
		if err != nil {
			a.groupError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, reply)
	case "/nearby/check":
		var q checkRequest
		if !groupRequest(w, r, map[string]any{"id": &q.ID, "request": &q.Request, "digest": &q.Digest, "cancel": &q.Cancel}) {
			return
		}
		proposal, changed, err := a.groups.CheckWindow(q.ID, q.Request, peer, q.Digest, q.Cancel)
		if err != nil {
			a.groupError(w, err)
			return
		}
		if changed {
			a.groupChanged()
		}
		writeJSON(w, http.StatusOK, checkReply{proposal})
	default:
		http.NotFound(w, r)
	}
}

type nearbyRedemption struct {
	ID      string            `json:"id"`
	Request string            `json:"request"`
	Join    group.JoinRequest `json:"join"`
}

// This last step is only available on the private pairing service.
func (a *API) redeemNearby(w http.ResponseWriter, r *http.Request) {
	var body nearbyRedemption
	if !groupRequest(w, r, map[string]any{"id": &body.ID, "request": &body.Request, "join": &body.Join}) {
		return
	}
	result, err := a.groups.RedeemWindow(body.ID, body.Request, body.Join)
	if err != nil {
		a.groupError(w, err)
		return
	}
	a.groupChanged()
	writeJSON(w, http.StatusOK, result)
}

func (a *API) applyNearby(ctx context.Context, id string) error {
	client, peer, stop, err := a.pairing.NearbyClient(ctx, id)
	if err != nil {
		return err
	}
	attempt, done, err := a.groups.StartNearby(id, peer)
	if err != nil {
		stop()
		return err
	}
	var reply group.ChallengeReply
	body := map[string]string{"id": id, "commit": attempt.Commitment()}
	if err = callback(ctx, client, "http://window/nearby/request", body, &reply); err == nil {
		err = a.groups.ShowCode(attempt, reply)
	}
	if err == nil {
		q := checkRequest{id, reply.Request, attempt.Digest(), false}
		var result checkReply
		err = callback(ctx, client, "http://window/nearby/check", q, &result)
		if err == nil && result.Proposal == nil && a.pairing.RunNearby(func(lifetime context.Context) {
			defer stop()
			defer a.groupChanged()
			// Never let a remote endpoint extend the local comparison lease.
			deadline := reply.ExpiresAt
			if limit := time.Now().Add(group.WindowTTL); deadline.After(limit) {
				deadline = limit
			}
			err := a.awaitApproval(lifetime, client, attempt, q, done, deadline)
			a.groups.FinishNearby(attempt, err)
		}) {
			return nil
		}
	}
	a.groups.FinishNearby(attempt, nil)
	stop()
	if err == group.ErrWindowBusy {
		return err
	}
	return group.ErrWindow
}

func (a *API) awaitApproval(ctx context.Context, client *http.Client, attempt *group.JoinAttempt, q checkRequest, done <-chan struct{}, deadline time.Time) error {
	poll, cancelPoll := context.WithDeadline(ctx, deadline)
	defer cancelPoll()
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	// Cancellation is local first. Only the original tunnel can withdraw the
	// matching request, and a lost withdrawal cannot trigger a redemption.
	withdraw := func() {
		q.Cancel = true
		ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		_ = callback(ctx, client, "http://window/nearby/check", q, &checkReply{})
	}
	for {
		select {
		case <-poll.Done():
			return group.ErrWindow
		case <-done:
			withdraw()
			return nil
		case <-tick.C:
		}
		var result checkReply
		if err := callback(poll, client, "http://window/nearby/check", q, &result); err != nil {
			return group.ErrWindow
		}
		if result.Proposal == nil {
			continue
		}
		if !a.pairing.NearbyIssuer(client, result.Proposal.Issuer) {
			withdraw()
			return group.ErrResultProof
		}
		if err := a.groups.PrepareNearby(attempt, *result.Proposal); err != nil {
			withdraw()
			return err
		}
		// After persistence, a lost response is recovered by the normal result
		// protocol, even after both daemons have restarted.
		ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
		defer cancel()
		_, err := a.exchange(ctx, attempt, "")
		return err
	}
}
