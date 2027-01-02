// Package control stores local submission and recovery state. Its journal
// and verification files are never included in operation prefixes or sync.
package control

import (
	"bytes"
	"encoding/json"
	"errors"
	"strconv"
	"time"
)

const (
	StateCompleted   = "completed"
	StateUnchanged   = "unchanged"
	StatePrepared    = "prepared"
	StateMaybeSent   = "maybe_sent"
	StateAccepted    = "accepted"
	StateUnknown     = "unknown"
	StateNotFound    = "recovered_absent"
	StateNotExecuted = "not_executed"
	StateRejected    = "rejected_before_acceptance"
	StateEnded       = "ended"
	StateCleared     = "cleared"
)

// Version is a canonical decimal JSON string even beyond JavaScript's
// precise integer range. Zero is reserved for an unaccepted request.
type Version uint64

func (v Version) MarshalJSON() ([]byte, error) {
	return json.Marshal(strconv.FormatUint(uint64(v), 10))
}

func (v *Version) UnmarshalJSON(b []byte) error {
	if v == nil || len(b) < 3 || b[0] != '"' || b[len(b)-1] != '"' {
		return errors.New("version must be a decimal string")
	}
	raw := string(b[1 : len(b)-1])
	n, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || strconv.FormatUint(n, 10) != raw {
		return errors.New("noncanonical version")
	}
	*v = Version(n)
	return nil
}

type Plan struct {
	// Input preserves presence and conditions, never the original business text.
	Kind          string            `json:"kind,omitempty"`
	Target        string            `json:"target,omitempty"`
	Fields        map[string]bool   `json:"fields,omitempty"`
	Conditions    map[string]string `json:"conditions,omitempty"`
	Version       Version           `json:"version"`
	Normalization Version           `json:"normalization"`
	NoPlan        bool              `json:"no_plan,omitempty"`
	Steps         []PlanStep        `json:"steps,omitempty"`
}

// Fields stores presence, never titles, notes, file paths or other input.
// Ordered steps plus the immutable request digest determine the plan.
type PlanStep struct {
	Index         uint64            `json:"index"`
	Kind          string            `json:"kind"`
	Target        string            `json:"target,omitempty"`
	EntityID      string            `json:"entity_id,omitempty"`
	ListID        string            `json:"list_id,omitempty"`
	Selection     string            `json:"selection,omitempty"`
	Fields        map[string]bool   `json:"fields,omitempty"`
	Preconditions map[string]string `json:"preconditions,omitempty"`
}

type Request struct {
	ID         string    `json:"id"`
	Replica    string    `json:"replica"`
	Generation string    `json:"generation"`
	Digest     string    `json:"digest"`
	CreatedAt  time.Time `json:"created_at"`
	Plan       Plan      `json:"plan"`
}

type Attempt struct {
	ID          string    `json:"id"`
	At          time.Time `json:"at"`
	Action      string    `json:"action,omitempty"`
	BaseVersion Version   `json:"base_version"`
}

type StepResult struct {
	Reason          string    `json:"reason,omitempty"`
	OperationDigest string    `json:"operation_digest,omitempty"`
	Index           uint64    `json:"index"`
	Outcome         string    `json:"outcome"`
	At              time.Time `json:"at"`
	AttemptID       string    `json:"attempt_id,omitempty"`
	Kind            string    `json:"kind,omitempty"`
	Operation       string    `json:"operation,omitempty"`
	EntityID        string    `json:"entity_id,omitempty"`
	EntityVersion   string    `json:"entity_version,omitempty"`
	ListID          string    `json:"list_id,omitempty"`
	ListVersion     string    `json:"list_version,omitempty"`
	DeleteOperation string    `json:"delete_operation,omitempty"`
}

type EndIntent struct {
	Reason string    `json:"reason"`
	At     time.Time `json:"at"`
}

type ClearProof struct {
	Reason      string    `json:"reason"`
	At          time.Time `json:"at"`
	BaseVersion Version   `json:"base_version"`
}

type Record struct {
	ID         string       `json:"id"`
	Replica    string       `json:"replica"`
	Generation string       `json:"generation"`
	Digest     string       `json:"digest"`
	Version    Version      `json:"version"`
	State      string       `json:"state"`
	Plan       Plan         `json:"plan"`
	PlanDigest string       `json:"plan_digest,omitempty"`
	Attempts   []Attempt    `json:"attempts,omitempty"`
	Results    []StepResult `json:"results,omitempty"`
	EndPending bool         `json:"end_pending,omitempty"`
	End        *EndIntent   `json:"end,omitempty"`
	Cleared    bool         `json:"cleared,omitempty"`
	Clear      *ClearProof  `json:"clear,omitempty"`
	CreatedAt  time.Time    `json:"created_at"`
	UpdatedAt  time.Time    `json:"updated_at"`
}

// Each line carries exactly one event. Sequence is global to this file,
// Version is local to one submission, and neither is a business sequence.
type entry struct {
	Decision *Decision   `json:"decision,omitempty"`
	Sequence Version     `json:"sequence"`
	ID       string      `json:"id"`
	Version  Version     `json:"version"`
	Begin    *Request    `json:"begin,omitempty"`
	Attempt  *Attempt    `json:"attempt,omitempty"`
	Result   *StepResult `json:"result,omitempty"`
	End      *EndIntent  `json:"end,omitempty"`
	Clear    *ClearProof `json:"clear,omitempty"`
	Rejected bool        `json:"rejected_before_acceptance,omitempty"`
}

func sameJSON(a, b any) bool {
	x, err := json.Marshal(a)
	y, other := json.Marshal(b)
	return err == nil && other == nil && bytes.Equal(x, y)
}
