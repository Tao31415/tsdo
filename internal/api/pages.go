package api

import (
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"

	"tsdo/internal/control"
	"tsdo/internal/core"
)

const pageSize = 20

func (a *API) history(w http.ResponseWriter, r *http.Request) {
	records, err := a.core.History()
	if err != nil {
		http.Error(w, "write_unverified", 503)
		return
	}
	a.historyPage(w, r, records)
}

func (a *API) historyPage(w http.ResponseWriter, r *http.Request, records []core.Progress) {
	rows := make([]control.Summary, 0, len(records))
	for _, p := range records {
		rows = append(rows, control.Summary{ReadOnly: p.ReadOnly, ID: p.ID, Generation: p.Generation, Version: p.Version, State: p.State, Kind: p.Plan.Kind, Completed: p.Completed(), Total: len(p.Plan.Steps), UpdatedAt: p.UpdatedAt, Running: p.Running})
	}
	sort.Slice(rows, func(i, j int) bool {
		x, y := rows[i], rows[j]
		if x.UpdatedAt.IsZero() != y.UpdatedAt.IsZero() {
			return !x.UpdatedAt.IsZero()
		}
		if !x.UpdatedAt.Equal(y.UpdatedAt) {
			return x.UpdatedAt.After(y.UpdatedAt)
		}
		if x.Generation != y.Generation {
			return x.Generation < y.Generation
		}
		return x.ID < y.ID
	})
	gaps := a.core.Gaps()
	sendPage(a, w, r, "submission", rows, control.Fingerprint([]any{rows, gaps}), gaps...)
}

func (a *API) deleted(w http.ResponseWriter, r *http.Request) {
	view := a.core.DeletedView()
	slices.SortFunc(view, func(x, y core.DeletedView) int {
		if (x.DeletedAt == nil) != (y.DeletedAt == nil) {
			if x.DeletedAt == nil {
				return 1
			}
			return -1
		}
		if x.DeletedAt != nil {
			if n := y.Stamp.Compare(x.Stamp); n != 0 {
				return n
			}
		}
		return strings.Compare(x.ID, y.ID)
	})
	rows := make([]control.Deleted, 0, len(view))
	for _, v := range view {
		rows = append(rows, v.Deleted)
	}
	sendPage(a, w, r, "deleted", rows, control.Fingerprint(view))
}

// The signed position is meaningful only in this exact ordered projection.
// An unrelated note change cannot invalidate a deleted-title page.
func sendPage[T any](a *API, w http.ResponseWriter, r *http.Request, kind string, rows []T, view string, gaps ...control.Gap) {
	invalid := func() { http.Error(w, kind+"_request", 400) }
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || r.URL.ForceQuery || len(q) > 0 && (len(q) != 1 || len(q["cursor"]) != 1 || q.Get("cursor") == "") || r.URL.RawQuery != "" && len(q) == 0 {
		invalid()
		return
	}
	start := 0
	sign := func(v, pos string) string { return a.binding("page", a.instance, kind, v, pos) }
	if token := q.Get("cursor"); token != "" {
		parts := strings.Split(token, ".")
		if len(parts) != 3 || parts[2] != sign(parts[0], parts[1]) {
			invalid()
			return
		}
		n, err := strconv.Atoi(parts[1])
		if err != nil || n <= 0 || n%pageSize != 0 {
			invalid()
			return
		}
		if parts[0] != view {
			http.Error(w, kind+"_view_changed", 409)
			return
		}
		if n >= len(rows) {
			invalid()
			return
		}
		start = n
	}
	end := min(start+pageSize, len(rows))
	page := control.Page[T]{Gaps: gaps, Entries: rows[start:end]}
	if end < len(rows) {
		pos := strconv.Itoa(end)
		page.Next = view + "." + pos + "." + sign(view, pos)
	}
	writeJSON(w, 200, page)
}
