package core

import (
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"tsdo/internal/opstore"
	"tsdo/internal/persist"
)

var (
	ErrUpgradeRequired = errors.New("legacy identity requires explicit format upgrade")
	ErrInvalidState    = errors.New("invalid or missing replica identity")
)

type State struct {
	Format    int
	NodeID    string
	CreatedAt time.Time
}

type nodeID struct {
	Value string `json:"value"`
}

func (s State) MarshalJSON() ([]byte, error) {
	if s.Format == 1 {
		return nil, ErrUpgradeRequired
	}
	if s.Format != 0 && s.Format != 2 || !opstore.ValidNode(s.NodeID) || s.CreatedAt.IsZero() {
		return nil, ErrInvalidState
	}
	return json.Marshal(struct {
		Format    int       `json:"format"`
		NodeID    nodeID    `json:"node_id"`
		CreatedAt time.Time `json:"created_at"`
	}{2, nodeID{s.NodeID}, s.CreatedAt})
}

// The original format had no format member. An explicit null, zero or
// unknown version must never be interpreted as permission to convert it.
func (s *State) UnmarshalJSON(data []byte) error {
	var raw struct {
		Format    jsontext.Value `json:"format"`
		NodeID    jsontext.Value `json:"node_id"`
		CreatedAt time.Time      `json:"created_at"`
	}
	strict := jsonv2.RejectUnknownMembers(true)
	if jsonv2.Unmarshal(data, &raw, strict) != nil || raw.CreatedAt.IsZero() {
		return ErrInvalidState
	}
	var id nodeID
	var format int
	switch string(raw.Format) {
	case "":
		format = 1
		if jsonv2.Unmarshal(raw.NodeID, &id.Value) != nil {
			return ErrInvalidState
		}
	case "2":
		format = 2
		if jsonv2.Unmarshal(raw.NodeID, &id, strict) != nil {
			return ErrInvalidState
		}
	default:
		return ErrInvalidState
	}
	if !opstore.ValidNode(id.Value) {
		return ErrInvalidState
	}
	*s = State{Format: format, NodeID: id.Value, CreatedAt: raw.CreatedAt}
	return nil
}

// ReadState inspects either supported format without creating or upgrading it.
func ReadState(path string) (State, error) {
	data, _, err := persist.ReadRegular(path, 65536)
	if err != nil {
		return State{}, err
	}
	var st State
	if err := st.UnmarshalJSON(data); err != nil {
		return State{}, err
	}
	return st, nil
}

func openState(dir string) (State, error) {
	if strings.TrimSpace(dir) == "" {
		return State{}, ErrInvalidState
	}
	fi, err := os.Lstat(dir)
	if err != nil || !fi.IsDir() {
		return State{}, ErrInvalidState
	}
	path := filepath.Join(dir, "state.json")
	st, err := ReadState(path)
	if err == nil {
		if st.Format != 2 {
			return State{}, ErrUpgradeRequired
		}
		return st, nil
	}
	if errors.Is(err, persist.ErrChanged) {
		return State{}, ErrInvalidState
	}
	if !os.IsNotExist(err) {
		return State{}, err
	}
	// A first start may have acquired its runtime locks, opened a log and
	// created an empty ops directory. Nothing else is a fresh replica.
	entries, err := os.ReadDir(dir)
	if err != nil {
		return State{}, err
	}
	for _, e := range entries {
		switch e.Name() {
		case "start.lock", "server.lock":
			if !e.Type().IsRegular() {
				return State{}, ErrInvalidState
			}
		case "logs":
			if !e.IsDir() {
				return State{}, ErrInvalidState
			}
		case "ops":
			if !e.IsDir() {
				return State{}, ErrInvalidState
			}
			files, err := os.ReadDir(filepath.Join(dir, e.Name()))
			if err != nil || len(files) > 0 {
				return State{}, ErrInvalidState
			}
		default:
			return State{}, ErrInvalidState
		}
	}
	st = State{Format: 2, NodeID: newID(4), CreatedAt: time.Now().UTC()}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return State{}, err
	}
	if err := persist.Publish(path, data, false, true); err != nil {
		return State{}, err
	}
	return st, nil
}
