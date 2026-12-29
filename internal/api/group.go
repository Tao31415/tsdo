package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"tsdo/internal/events"
	"tsdo/internal/group"
)

func (a *API) groupRoutes(mux *http.ServeMux) {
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
}

// Read one flat object. Each named field is required exactly once, so two
// conflicting confirmations cannot be resolved by JSON's last-value rule.
// Never echo supplied values, unrecognized fields or decoder errors.
func groupRequest(w http.ResponseWriter, r *http.Request, fields map[string]any) bool {
	bad := func() bool {
		http.Error(w, "group_request", http.StatusBadRequest)
		return false
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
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

func (a *API) groupResult(w http.ResponseWriter, code int, v group.Status, err error) {
	if err != nil {
		status := http.StatusConflict
		if errors.Is(err, group.ErrSave) || errors.Is(err, group.ErrUnavailable) {
			status = http.StatusServiceUnavailable
		}
		http.Error(w, err.Error(), status)
		return
	}
	a.core.Hub.Publish(events.Event{Type: "group", Data: []byte("{}")})
	writeJSON(w, code, v)
}
