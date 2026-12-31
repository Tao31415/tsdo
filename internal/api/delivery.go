package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"tsdo/internal/group"
)

// These two callbacks never accept an invitation, change a roster or open
// a sync channel. The signed challenge determines whether to fetch or ack.
func (a *API) deliveryRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /group/result/challenge", func(w http.ResponseWriter, r *http.Request) {
		var q group.ResultQuery
		if !groupRequest(w, r, map[string]any{
			"group_id": &q.GroupID, "invitation_id": &q.InvitationID, "member_id": &q.MemberID,
			"action": &q.Action, "client_nonce": &q.ClientNonce,
		}) {
			return
		}
		c, err := a.groups.Challenge(q)
		if err != nil {
			a.groupError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, c)
	})
	mux.HandleFunc("POST /group/result", func(w http.ResponseWriter, r *http.Request) {
		var p group.ResultProof
		if !groupRequest(w, r, map[string]any{"nonce": &p.Nonce, "member": &p.Member, "replica": &p.Replica}) {
			return
		}
		result, err := a.groups.Deliver(p)
		if err != nil {
			a.groupError(w, err)
			return
		}
		if result == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		writeJSON(w, http.StatusOK, result)
	})
}

func (a *API) completeJoin(w http.ResponseWriter, r *http.Request, attempt *group.JoinAttempt, token string) {
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	view, err := a.exchange(ctx, attempt, token)
	a.groups.Release(attempt)
	a.groupChanged()
	if err != nil {
		a.groupError(w, err)
		return
	}
	code := http.StatusOK
	if token != "" {
		code = http.StatusCreated
	}
	writeJSON(w, code, view)
}

func (a *API) exchange(ctx context.Context, attempt *group.JoinAttempt, token string) (group.Status, error) {
	var view group.Status
	var err error
	if attempt.Migrating() {
		if a.pairing == nil {
			return view, group.ErrMigration
		}
		var cancel context.CancelFunc
		ctx, cancel = context.WithCancel(ctx)
		defer cancel()
		if err := a.groups.WatchMigrationJoin(attempt, cancel); err != nil {
			return view, err
		}
	}
	client, base := pairingClient, attempt.Issuer()
	if a.pairing != nil {
		addr, ok := strings.CutPrefix(base, "tailcat:")
		if !ok {
			return view, group.ErrResultProof
		}
		if _, err = a.pairing.Pairing(ctx); err != nil {
			return view, err
		}
		var closeClient func()
		client, closeClient = a.pairing.PairClient(addr)
		defer closeClient()
		base = "http://pairing"
	}
	joining := attempt.NeedsResult()
	if joining {
		var result group.JoinResult
		joinRequest := attempt.Request()
		if attempt.Migrating() {
			if err := a.exchangeMigration(ctx, client, attempt, &result); err != nil {
				return view, err
			}
		} else if token != "" || attempt.WindowID() != "" {
			if attempt.WindowID() != "" {
				body := nearbyRedemption{attempt.WindowID(), attempt.RequestID(), joinRequest}
				err = callback(ctx, client, base+"/nearby/redeem", body, &result)
			} else {
				body := struct {
					Invitation string            `json:"invitation"`
					Join       group.JoinRequest `json:"join"`
				}{token, joinRequest}
				err = callback(ctx, client, base+"/group/redeem", body, &result)
			}
			// Only a definite rejection or a failed dial proves we can
			// discard this attempt. A truncated 200 can follow a commit.
			switch err {
			case nil:
			case group.ErrWindow, group.ErrSourceConflict, group.ErrWrongGroup, group.ErrReplaceRequired, group.ErrReplaceTarget, group.ErrReplicaProof, group.ErrInvite, group.ErrInviteCancelled, group.ErrInviteUsed, group.ErrInviteExpired, group.ErrInviteOffline:
				if saveErr := a.groups.RejectJoin(attempt); saveErr != nil {
					return view, saveErr
				}
				return view, err
			default:
				return view, group.ErrJoinPending
			}
		} else if err = a.retrieve(ctx, client, base, attempt, &result); err != nil {
			return view, err
		}
		view, err = a.groups.CommitJoin(attempt, result)
		if err != nil {
			return view, err
		}
	}
	// Do not acknowledge until local membership is durable. If the final
	// exchange is lost, show the saved membership and offer an ack-only retry.
	if err = a.retrieve(ctx, client, base, attempt, nil); err != nil {
		if joining {
			return a.groups.Status(), nil
		}
		return view, err
	}
	return a.groups.FinishAck(attempt)
}

var pairingClient = &http.Client{
	Timeout:       5 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

var errMigrationAbsent = errors.New("signed absence of migration result")

// The original instance prefix is never rebound for redemption. Only the
// result protocol may contact a restarted issuer at the saved loopback port.
// Authenticate the new instance's challenge with the original roster key.
func (api *API) retrieve(ctx context.Context, client *http.Client, base string, a *group.JoinAttempt, out *group.JoinResult) error {
	if client == pairingClient {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.Origin()+"/local/instance", nil)
		if err != nil {
			return group.ErrResultProof
		}
		resp, err := client.Do(req)
		if err != nil {
			return group.ErrInviteOffline
		}
		defer resp.Body.Close()
		id, err := io.ReadAll(io.LimitReader(resp.Body, 65))
		if err != nil || resp.StatusCode != http.StatusOK {
			return group.ErrResultProof
		}
		base, err = a.Callback(string(id))
		if err != nil {
			return err
		}
	}
	q := a.Query()
	var err error
	var c group.ResultChallenge
	if err = callback(ctx, client, base+"/group/result/challenge", q, &c); err != nil {
		return err
	}
	proof, err := a.Prove(q, c)
	if err != nil {
		// The issuer signed that it no longer holds the result, e.g. the
		// previous ack arrived but its response was lost.
		if err == group.ErrResultGone && out != nil && a.Migrating() {
			return errMigrationAbsent
		}
		if err == group.ErrResultGone && out == nil {
			return nil
		}
		return err
	}
	// The signed challenge binds whether a removal was already known.
	// A removal between challenge and delivery can also be included.
	if out == nil {
		var ack resultAck
		if err := callback(ctx, client, base+"/group/result", proof, &ack); err != nil {
			return err
		}
		if ack.Removed != nil {
			return api.groups.AcceptRemoval(*ack.Removed)
		}
		if c.Revoked {
			return group.ErrResultProof
		}
		return nil
	}
	if err := callback(ctx, client, base+"/group/result", proof, out); err != nil {
		return err
	}
	if c.Revoked && out.Removed == nil {
		return group.ErrResultProof
	}
	return nil
}

type resultAck struct {
	Removed *group.Removal `json:"removed"`
}

func callback(ctx context.Context, client *http.Client, url string, body, out any) error {
	b, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(b))
	if err != nil {
		return group.ErrResultProof
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		var op *net.OpError
		if errors.As(err, &op) && op.Op == "dial" {
			return group.ErrInviteOffline
		}
		return group.ErrJoinPending
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusPreconditionFailed {
		return group.ErrInvite
	}
	if resp.StatusCode == http.StatusConflict {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 128))
		for _, known := range []error{group.ErrMigration, group.ErrMigrationProof, group.ErrMigrationWaiting, group.ErrMigrationRetained, group.ErrWindow, group.ErrWindowBusy, group.ErrSourceConflict, group.ErrWrongGroup, group.ErrReplaceRequired, group.ErrReplaceTarget, group.ErrReplicaProof, group.ErrInvite, group.ErrInviteUsed, group.ErrInviteExpired,
			group.ErrInviteCancelled, group.ErrResultGone, group.ErrResultProof} {
			if strings.TrimSpace(string(b)) == known.Error() {
				return known
			}
		}
	}
	ack, isAck := out.(*resultAck)
	if resp.StatusCode == http.StatusNoContent && isAck {
		return nil
	}
	if out != nil && resp.StatusCode == http.StatusOK {
		data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		if err == nil && json.Unmarshal(data, out) == nil && (!isAck || ack.Removed != nil) {
			return nil
		}
	}
	return group.ErrJoinPending
}
