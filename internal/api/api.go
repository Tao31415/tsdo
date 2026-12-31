package api

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"
	"time"

	"tsdo/internal/core"
	"tsdo/internal/group"
	"tsdo/internal/model"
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
	groups   *group.Store
	pairing  Pairing
	instance string
	shutdown func()
}

func New(c *core.Core, s Syncer, version string, groups *group.Store) *API {
	a := &API{core: c, sync: s, version: version, groups: groups}
	if groups != nil {
		groups.OnAdvance(a.groupChanged)
	}
	return a
}

// Pairing is separate from the replication transport. Only a dedicated
// client can address the issuer, and the URL used by HTTP is non-secret.
type Pairing interface {
	OpenMigration(context.Context, group.Status, http.Handler, func()) (group.Invitation, error)
	MigrationClient(string) (*http.Client, func())
	Pairing(context.Context) (string, error)
	PairClient(string) (*http.Client, func())
	Browse(context.Context) ([]string, error)
	OpenNearby(context.Context, group.Status, func(string, http.ResponseWriter, *http.Request), func()) error
	NearbyClient(context.Context, string) (*http.Client, string, func(), error)
	NearbyIssuer(*http.Client, string) bool
	RunNearby(func(context.Context)) bool
}

func (a *API) SetPairing(p Pairing) { a.pairing = p }

// SetShutdown installs the callback used by POST /shutdown so that clients
// (update / uninstall / stop) can ask the daemon to exit cleanly.
func (a *API) SetShutdown(fn func()) { a.shutdown = fn }

// LocalMux serves the loopback API used by CLI, TUI and the browser on this
// machine. Sync protocol endpoints are not exposed here.
// The instance prefix pins requests (including EventSource reconnects) to
// the writer selected at launch. It is a routing label, not a credential.
func (a *API) LocalMux(instance string) http.Handler {
	a.instance = instance
	local := a.localRoutes()
	prefix := "/local/" + instance
	pinned := http.NewCrossOriginProtection().Handler(http.StripPrefix(prefix, local))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		switch {
		case instance == "":
			http.Error(w, "missing local instance", http.StatusServiceUnavailable)
		case r.Method == http.MethodGet && r.URL.Path == "/local/instance":
			w.Header().Set("Content-Type", "text/plain")
			io.WriteString(w, instance)
		case strings.HasPrefix(r.URL.Path, prefix+"/"):
			pinned.ServeHTTP(w, r)
		case strings.HasPrefix(r.URL.Path, "/local/") || strings.HasPrefix(r.URL.Path, "/group") || r.URL.Path == "/origins" || (r.Method != http.MethodGet && r.Method != http.MethodHead):
			http.Error(w, "local instance changed", http.StatusPreconditionFailed)
		case r.URL.Path == "/" || r.URL.Path == "/web" || strings.HasPrefix(r.URL.Path, "/web/"):
			http.Redirect(w, r, prefix+"/web/", http.StatusFound)
		default:
			// Keep read-only probes such as GET /health available to local tools.
			local.ServeHTTP(w, r)
		}
	})
}

// SyncMux contains only the replication protocol. Its listener authenticates
// the client key against the current signed roster on every request.
func (a *API) SyncMux() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /sync/push", a.sync.HandlePush)
	mux.HandleFunc("POST /sync/pull", a.sync.HandlePull)
	mux.HandleFunc("POST /sync/range", a.sync.HandleRange)
	return mux
}

func (a *API) localRoutes() http.Handler {
	mux := http.NewServeMux()
	if a.groups != nil {
		a.groupRoutes(mux)
	}
	mux.HandleFunc("GET /health", a.handleHealth)
	mux.HandleFunc("GET /nodes", a.handleNodes)
	mux.HandleFunc("GET /origins", a.handleOrigins)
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
		if a.sync == nil {
			writeJSON(w, http.StatusOK, map[string]any{"node": a.core.NodeID(), "peers": []any{}})
			return
		}
		writeJSON(w, http.StatusOK, a.sync.StatusView())
	})
	mux.HandleFunc("POST /sync/now", func(w http.ResponseWriter, r *http.Request) {
		if a.sync == nil {
			http.Error(w, "sync_unavailable", http.StatusServiceUnavailable)
			return
		}
		if a.groups != nil {
			g := a.groups.Status()
			if g.SuccessionConflict {
				a.groupError(w, group.ErrSuccessionConflict)
				return
			}
			if g.SyncPaused() {
				a.groupError(w, group.ErrPaused)
				return
			}
			if g.SuccessionPending {
				// A manual retry also asks peers for the missing history.
				a.sync.SyncNow()
				a.groupError(w, group.ErrSuccessionPending)
				return
			}
		}
		if blocked, ok := a.sync.(interface{ SourceConflict() bool }); ok && blocked.SourceConflict() {
			a.groupError(w, group.ErrSourceConflict)
			return
		}
		if ready, ok := a.sync.(interface{ Ready() bool }); ok && !ready.Ready() || a.groups != nil && a.groups.Status().State != group.Active {
			http.Error(w, "sync_unavailable", http.StatusServiceUnavailable)
			return
		}
		a.sync.SyncNow()
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /shutdown", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		if a.shutdown != nil {
			go a.shutdown()
		}
	})
	if sub, err := fs.Sub(webFS, "web"); err == nil {
		mux.Handle("GET /web/", http.StripPrefix("/web/", http.FileServerFS(sub)))
	}
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/web/", http.StatusFound)
	})
	return mux
}

func (a *API) handleHealth(w http.ResponseWriter, r *http.Request) {
	mode, state := "local", "offline"
	if a.pairing != nil && a.groups.Status().State == group.Active {
		mode = "tailcat"
		if ready, ok := a.sync.(interface{ Ready() bool }); ok && ready.Ready() {
			state = "ready"
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"node":    a.core.NodeID(),
		"version": a.version,
		"net": map[string]any{
			"mode":     mode,
			"state":    state,
			"hostname": a.core.NodeInfo().Hostname,
		},
		"warnings": a.core.Warnings(),
	})
}

// Operation origins include historical machine metadata, never membership.
func (a *API) handleNodes(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, a.core.Nodes())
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
