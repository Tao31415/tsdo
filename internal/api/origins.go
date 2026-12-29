package api

import (
	"net/http"
	"net/url"
)

// A malformed filter must not silently expand to all local history.
func (a *API) handleOrigins(w http.ResponseWriter, r *http.Request) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		http.Error(w, "origin_request", http.StatusBadRequest)
		return
	}
	for k, values := range q {
		if (k != "target" && k != "before") || len(values) != 1 || values[0] == "" {
			http.Error(w, "origin_request", http.StatusBadRequest)
			return
		}
	}
	page, ok := a.core.Origins(q.Get("target"), q.Get("before"))
	if !ok {
		http.Error(w, "origin_request", http.StatusBadRequest)
		return
	}
	writeJSON(w, http.StatusOK, page)
}
