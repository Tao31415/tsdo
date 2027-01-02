package sync

import "tsdo/internal/model"

type PullRequest struct {
	Prefixes map[string]string `json:"prefixes,omitempty"`
	Node     string            `json:"node"`
	Vector   model.VectorClock `json:"vector"`
}

type PullResponse struct {
	Prefixes  map[string]string `json:"prefixes,omitempty"`
	Node      string            `json:"node"`
	Vector    model.VectorClock `json:"vector"`
	Ops       []model.Op        `json:"ops"`
	Truncated bool              `json:"truncated"`
}

type PushRequest struct {
	Prefixes map[string]string `json:"prefixes,omitempty"`
	Node     string            `json:"node"`
	Ops      []model.Op        `json:"ops"`
}

type PushResponse struct {
	Node    string               `json:"node"`
	Vector  model.VectorClock    `json:"vector"`
	Applied int                  `json:"applied"`
	Gaps    map[string][2]uint64 `json:"gaps,omitempty"`
}

type RangeRequest struct {
	Node string `json:"node"`
	From uint64 `json:"from"`
	To   uint64 `json:"to"`
}

type RangeResponse struct {
	Node   string            `json:"node"`
	Vector model.VectorClock `json:"vector"`
	Ops    []model.Op        `json:"ops"`
}

type PeerStatus struct {
	Delays   []model.SyncDelay `json:"delays,omitempty"`
	Paused   bool              `json:"paused,omitempty"`
	MemberID string            `json:"member_id,omitempty"`
	Node     string            `json:"node"`
	Hostname string            `json:"hostname"`
	Online   bool              `json:"online"`
	LastOK   string            `json:"last_ok,omitempty"`
	LastErr  string            `json:"last_error,omitempty"`
	RTTMS    int64             `json:"rtt_ms,omitempty"`
	RTTUS    int64             `json:"rtt_us,omitempty"`
}

type Status struct {
	MembershipUnconfirmed bool         `json:"membership_unconfirmed,omitempty"`
	PausedAll             bool         `json:"paused_all,omitempty"`
	Node                  string       `json:"node"`
	Interval              string       `json:"interval"`
	Peers                 []PeerStatus `json:"peers"`
}
