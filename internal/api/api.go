package api

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"strings"
	"time"

	"tsdo/internal/core"
	"tsdo/internal/model"
	"tsdo/internal/netx"
)

//go:embed web
var webFS embed.FS

// Syncer is implemented by sync.Engine. Keeping it as an interface avoids an
// import cycle and keeps the API decoupled from the transport.
type Syncer interface {
	HandlePush(w http.ResponseWriter, r *http.Request)
	HandlePull(w http.ResponseWriter, r *http.Request)
	HandleRange(w http.ResponseWriter, r *http.Request)
	StatusView() any
	SyncNow()
}

type API struct {
	core     *core.Core
	sync     Syncer
	version  string
	net      netx.Net
	shutdown func()
}

func New(c *core.Core, s Syncer, version string, n netx.Net) *API {
	return &API{core: c, sync: s, version: version, net: n}
}

// SetShutdown installs the callback used by POST /shutdown so that clients
// (update / uninstall / stop) can ask the daemon to exit cleanly.
func (a *API) SetShutdown(fn func()) { a.shutdown = fn }

// LocalMux serves the loopback API used by CLI, TUI and the browser on this
// machine. Sync protocol endpoints are not exposed here.
func (a *API) LocalMux() http.Handler { return a.mux(false) }

// TailnetMux additionally exposes the peer sync protocol; it is only served
// on the tailnet listener.
func (a *API) TailnetMux() http.Handler { return a.mux(true) }

func (a *API) mux(tailnet bool) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", a.handleHealth)
	mux.HandleFunc("GET /nodes", a.handleNodes)
	mux.HandleFunc("GET /lists", a.handleLists)
	mux.HandleFunc("POST /lists", a.handleCreateList)
	mux.HandleFunc("PATCH /lists/{id}", a.handlePatchList)
	mux.HandleFunc("DELETE /lists/{id}", a.handleDeleteList)
	mux.HandleFunc("GET /todos", a.handleTodos)
	mux.HandleFunc("POST /todos", a.handleCreateTodo)
	mux.HandleFunc("PATCH /todos/{id}", a.handlePatchTodo)
	mux.HandleFunc("DELETE /todos/{id}", a.handleDeleteTodo)
	mux.HandleFunc("POST /todos/{id}/restore", a.handleRestoreTodo)
	mux.HandleFunc("GET /events", a.handleEvents)
	mux.HandleFunc("GET /sync/status", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, a.sync.StatusView())
	})
	mux.HandleFunc("POST /sync/now", func(w http.ResponseWriter, r *http.Request) {
		a.sync.SyncNow()
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})
	if !tailnet {
		mux.HandleFunc("POST /shutdown", func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
			if a.shutdown != nil {
				go a.shutdown()
			}
		})
	}
	if tailnet {
		mux.HandleFunc("POST /sync/push", a.sync.HandlePush)
		mux.HandleFunc("POST /sync/pull", a.sync.HandlePull)
		mux.HandleFunc("POST /sync/range", a.sync.HandleRange)
	}
	if sub, err := fs.Sub(webFS, "web"); err == nil {
		mux.Handle("GET /web/", http.StripPrefix("/web/", http.FileServerFS(sub)))
	}
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/web/", http.StatusFound)
	})
	return mux
}

func (a *API) handleHealth(w http.ResponseWriter, r *http.Request) {
	netInfo := netx.Status{BackendState: "disabled"}
	mode := "none"
	if a.net != nil {
		mode = a.net.Mode()
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		if st, err := a.net.Status(ctx); err == nil {
			netInfo = st
		} else {
			netInfo.BackendState = "error: " + err.Error()
		}
		cancel()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"node":    a.core.NodeID(),
		"version": a.version,
		"net": map[string]any{
			"mode":     mode,
			"state":    netInfo.BackendState,
			"auth_url": netInfo.AuthURL,
			"hostname": netInfo.SelfHost,
			"ips":      netInfo.SelfIPs,
		},
		"warnings": a.core.Warnings(),
	})
}

// handleNodes exposes the origin metadata carried by ops (IP, hostname,
// Tailscale account, platform, local username) plus the last writer of each
// entity. Self info is refreshed on each call so a just-logged-in node gets
// its tailnet IP without a restart.
func (a *API) handleNodes(w http.ResponseWriter, r *http.Request) {
	view := a.core.Nodes()
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	self := netx.CurrentNodeInfo(ctx, a.net, view.Self.Hostname)
	self.Node = a.core.NodeID()
	view.Self = self
	a.core.SetNodeInfo(self)
	writeJSON(w, http.StatusOK, view)
}

func (a *API) handleLists(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"lists": a.core.Store.Lists()})
}

func (a *API) handleCreateList(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" {
		http.Error(w, "name required", http.StatusBadRequest)
		return
	}
	order := 0
	for _, l := range a.core.Store.Lists() {
		if l.Int("order") >= order {
			order = l.Int("order") + 1
		}
	}
	id := core.NewEntityID()
	if _, err := a.core.Mutate(model.KindListCreate, id, map[string]any{
		"name": name, "order": order, "created_at": model.NowRFC3339(),
	}); err != nil {
		httpError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"list": a.core.Store.GetList(id)})
}

func (a *API) handlePatchList(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if a.core.Store.GetList(id) == nil {
		http.Error(w, "list not found", http.StatusNotFound)
		return
	}
	var body map[string]any
	if !readJSON(w, r, &body) {
		return
	}
	fields := map[string]any{}
	for _, k := range []string{"name", "order"} {
		if v, ok := body[k]; ok {
			fields[k] = v
		}
	}
	if len(fields) == 0 {
		http.Error(w, "no updatable fields", http.StatusBadRequest)
		return
	}
	if _, err := a.core.Mutate(model.KindListUpdate, id, fields); err != nil {
		httpError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"list": a.core.Store.GetList(id)})
}

func (a *API) handleDeleteList(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if a.core.Store.GetList(id) == nil {
		http.Error(w, "list not found", http.StatusNotFound)
		return
	}
	if _, err := a.core.Mutate(model.KindListDelete, id, nil); err != nil {
		httpError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *API) handleTodos(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	list := q.Get("list_id")
	includeDone := q.Get("include_done") == "1" || q.Get("include_done") == "true"
	writeJSON(w, http.StatusOK, map[string]any{"todos": a.core.Store.Todos(list, includeDone)})
}

func (a *API) ensureList(listID string) (string, error) {
	if listID != "" {
		if a.core.Store.GetList(listID) == nil {
			return "", fmt.Errorf("unknown list %q", listID)
		}
		return listID, nil
	}
	for _, l := range a.core.Store.Lists() {
		if strings.EqualFold(l.Str("name"), "Inbox") {
			return l.ID, nil
		}
	}
	id := core.NewEntityID()
	if _, err := a.core.Mutate(model.KindListCreate, id, map[string]any{
		"name": "Inbox", "order": 0, "created_at": model.NowRFC3339(),
	}); err != nil {
		return "", err
	}
	return id, nil
}

func (a *API) handleCreateTodo(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ListID   string `json:"list_id"`
		Title    string `json:"title"`
		Notes    string `json:"notes"`
		Priority *int   `json:"priority"`
		Due      string `json:"due"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	title := strings.TrimSpace(body.Title)
	if title == "" {
		http.Error(w, "title required", http.StatusBadRequest)
		return
	}
	listID, err := a.ensureList(body.ListID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	priority := 2
	if body.Priority != nil {
		priority = *body.Priority
	}
	if priority < 0 || priority > 3 {
		http.Error(w, "priority must be 0..3", http.StatusBadRequest)
		return
	}
	due, ok := normalizeDue(body.Due)
	if !ok {
		http.Error(w, "due must be YYYY-MM-DD (UTC midnight) or RFC3339; stored in UTC", http.StatusBadRequest)
		return
	}
	id := core.NewEntityID()
	if _, err := a.core.Mutate(model.KindTodoCreate, id, map[string]any{
		"list_id":    listID,
		"title":      title,
		"notes":      body.Notes,
		"priority":   priority,
		"due":        due,
		"done":       false,
		"deleted":    false,
		"created_at": model.NowRFC3339(),
	}); err != nil {
		httpError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"todo": a.core.Store.GetTodo(id)})
}

func (a *API) handlePatchTodo(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if a.core.Store.GetTodo(id) == nil {
		http.Error(w, "todo not found", http.StatusNotFound)
		return
	}
	var body map[string]any
	if !readJSON(w, r, &body) {
		return
	}
	fields := map[string]any{}
	for _, k := range []string{"title", "notes", "due", "done", "list_id"} {
		if v, ok := body[k]; ok {
			fields[k] = v
		}
	}
	if v, ok := body["priority"]; ok {
		p := model.AsInt(v)
		if p < 0 || p > 3 {
			http.Error(w, "priority must be 0..3", http.StatusBadRequest)
			return
		}
		fields["priority"] = p
	}
	if v, ok := body["title"]; ok && strings.TrimSpace(model.AsString(v)) == "" {
		http.Error(w, "title cannot be empty", http.StatusBadRequest)
		return
	}
	if v, ok := body["list_id"]; ok {
		if _, err := a.ensureList(model.AsString(v)); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}
	if v, ok := body["due"]; ok {
		due, valid := normalizeDue(model.AsString(v))
		if !valid {
			http.Error(w, "due must be YYYY-MM-DD (UTC midnight) or RFC3339; stored in UTC", http.StatusBadRequest)
			return
		}
		fields["due"] = due
	}
	if len(fields) == 0 {
		http.Error(w, "no updatable fields", http.StatusBadRequest)
		return
	}
	if _, err := a.core.Mutate(model.KindTodoUpdate, id, fields); err != nil {
		httpError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"todo": a.core.Store.GetTodo(id)})
}

func (a *API) handleDeleteTodo(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if a.core.Store.GetTodo(id) == nil {
		http.Error(w, "todo not found", http.StatusNotFound)
		return
	}
	if _, err := a.core.Mutate(model.KindTodoDelete, id, nil); err != nil {
		httpError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *API) handleRestoreTodo(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, err := a.core.Mutate(model.KindTodoRestore, id, nil); err != nil {
		httpError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"todo": a.core.Store.GetTodo(id)})
}

func (a *API) handleEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("Connection", "keep-alive")
	h.Set("X-Accel-Buffering", "no")

	sub := a.core.Hub.Subscribe()
	defer a.core.Hub.Unsubscribe(sub)

	if data, err := json.Marshal(a.core.Snapshot()); err == nil {
		fmt.Fprintf(w, "event: snapshot\ndata: %s\n\n", data)
		flusher.Flush()
	}
	keep := time.NewTicker(25 * time.Second)
	defer keep.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case ev, ok := <-sub:
			if !ok {
				return
			}
			fmt.Fprintf(w, "event: %s\nid: %s\ndata: %s\n\n", ev.Type, ev.ID, ev.Data)
			flusher.Flush()
		case <-keep.C:
			fmt.Fprint(w, ": keepalive\n\n")
			flusher.Flush()
		}
	}
}

func normalizeDue(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", true
	}
	if len(s) == 10 {
		// Date-only input is treated as midnight UTC, so every device stores
		// the same absolute instant regardless of its local timezone.
		if t, err := time.Parse("2006-01-02", s); err == nil {
			return t.UTC().Format(time.RFC3339), true
		}
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.UTC().Format(time.RFC3339), true
	}
	return "", false
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	defer r.Body.Close()
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(v); err != nil {
		http.Error(w, "bad json: "+err.Error(), http.StatusBadRequest)
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func httpError(w http.ResponseWriter, err error) {
	http.Error(w, err.Error(), http.StatusInternalServerError)
}
