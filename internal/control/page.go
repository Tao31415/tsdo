package control

import "time"

type Summary struct {
	ReadOnly   bool      `json:"read_only,omitempty"`
	ID         string    `json:"id"`
	Generation string    `json:"generation"`
	State      string    `json:"state"`
	Version    Version   `json:"version"`
	Completed  uint64    `json:"completed"`
	Total      int       `json:"total"`
	Kind       string    `json:"kind,omitempty"`
	UpdatedAt  time.Time `json:"updated_at"`
	Running    bool      `json:"running,omitempty"`
}

type Deleted struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	ListID     string `json:"list_id,omitempty"`
	Assignment string `json:"assignment"`
	DeletedAt  *int64 `json:"deleted_at,omitempty"`
}

// Gap starts after the last independently verifiable control prefix.
// No upper bound is inferred from business sequence numbers.
type Gap struct {
	Generation string  `json:"generation"`
	After      Version `json:"after"`
}
type Page[T any] struct {
	Gaps    []Gap  `json:"gaps,omitempty"`
	Entries []T    `json:"entries"`
	Next    string `json:"next,omitempty"`
}
