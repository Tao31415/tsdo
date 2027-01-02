package api

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/json"
	"errors"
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

//go:embed web/index.html web/app.js web/input.js web/submission.js web/history.js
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
	undoKey  [32]byte
	shutdown func()
}

const (
	maxCompleteRequest = 2 << 20
	maxBusinessPayload = 1 << 20
)

var errMissingEntityVersion = errors.New("entity_version required")

func New(c *core.Core, s Syncer, version string, groups *group.Store) *API {
	a := &API{core: c, sync: s, version: version, groups: groups}
	rand.Read(a.undoKey[:])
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
		case strings.HasPrefix(r.URL.Path, "/local/") || strings.HasPrefix(r.URL.Path, "/group") || strings.HasPrefix(r.URL.Path, "/submissions") || strings.HasPrefix(r.URL.Path, "/deleted") || r.URL.Path == "/origins" || r.URL.Path == "/snapshot" || strings.HasPrefix(r.URL.Path, "/lists/") || strings.HasPrefix(r.URL.Path, "/todos/") || (r.Method != http.MethodGet && r.Method != http.MethodHead):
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
	a.submissionRoutes(mux)
	mux.HandleFunc("GET /health", a.handleHealth)
	mux.HandleFunc("GET /nodes", a.handleNodes)
	mux.HandleFunc("GET /origins", a.handleOrigins)
	mux.HandleFunc("GET /snapshot", func(w http.ResponseWriter, r *http.Request) {
		snap := a.core.Snapshot()
		writeJSON(w, http.StatusOK, map[string]any{"lists": snap.Lists, "todos": snap.Todos, "replica": a.replicaRef(), "scope": a.core.Scope()})
	})
	mux.HandleFunc("GET /lists/{id}", func(w http.ResponseWriter, r *http.Request) {
		list := a.core.Store.GetListAny(r.PathValue("id"))
		if list == nil {
			http.Error(w, "list_not_found", http.StatusNotFound)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"list": list})
	})
	mux.HandleFunc("GET /lists", a.handleLists)
	mux.HandleFunc("POST /lists", a.handleCreateList)
	mux.HandleFunc("PATCH /lists/{id}", a.handlePatchList)
	mux.HandleFunc("DELETE /lists/{id}", a.handleDeleteList)
	mux.HandleFunc("GET /todos", a.handleTodos)
	mux.HandleFunc("GET /todos/{id}", a.handleTodoDetail)
	mux.HandleFunc("POST /todos", a.handleCreateTodo)
	mux.HandleFunc("PATCH /todos/{id}", a.handlePatchTodo)
	mux.HandleFunc("DELETE /todos/{id}", a.handleDeleteTodo)
	mux.HandleFunc("POST /todos/{id}/restore", a.handleRestoreTodo)
	mux.HandleFunc("GET /events", a.handleEvents)
	mux.HandleFunc("GET /sync/status", func(w http.ResponseWriter, r *http.Request) {
		if a.sync == nil || a.core.Protection() != "" {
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
	// A protected service has no worker, no transport and no grant to
	// resume a group action. Even GET on pairing helpers can change state.
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		read := r.Method == http.MethodGet || r.Method == http.MethodHead
		if !read && !(r.Method == http.MethodPost && r.URL.Path == "/shutdown") || strings.HasPrefix(r.URL.Path, "/group/") {
			if reason := a.core.Protection(); reason != "" {
				http.Error(w, "protected_"+reason, http.StatusConflict)
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
}

func (a *API) handleHealth(w http.ResponseWriter, r *http.Request) {
	mode, state := "local", "offline"
	reason := a.core.Protection()
	if reason == "" && a.pairing != nil && a.groups.Status().State == group.Active {
		mode = "tailcat"
		if ready, ok := a.sync.(interface{ Ready() bool }); ok && ready.Ready() {
			state = "ready"
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"protection": reason,
		"node":       a.core.NodeID(),
		"version":    a.version,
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

func (a *API) handleTodos(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	done := q.Get("include_done")
	writeJSON(w, http.StatusOK, map[string]any{"todos": a.core.Store.Todos(q.Get("list_id"), done == "1" || done == "true")})
}

func (a *API) handleTodoDetail(w http.ResponseWriter, r *http.Request) {
	todo, deletion := a.core.TodoDetail(r.PathValue("id"))
	if todo == nil {
		http.Error(w, "todo_not_found", http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"todo": todo, "delete_operation": deletion})
}

func (a *API) handleCreateList(w http.ResponseWriter, r *http.Request) {
	a.mutate(w, r, model.KindListCreate)
}

func (a *API) handlePatchList(w http.ResponseWriter, r *http.Request) {
	a.mutate(w, r, model.KindListUpdate)
}

func (a *API) handleDeleteList(w http.ResponseWriter, r *http.Request) {
	a.mutate(w, r, model.KindListDelete)
}

func (a *API) handleCreateTodo(w http.ResponseWriter, r *http.Request) {
	a.mutate(w, r, model.KindTodoCreate)
}

func (a *API) handlePatchTodo(w http.ResponseWriter, r *http.Request) {
	a.mutate(w, r, model.KindTodoUpdate)
}

func (a *API) handleDeleteTodo(w http.ResponseWriter, r *http.Request) {
	a.mutate(w, r, model.KindTodoDelete)
}

func (a *API) handleRestoreTodo(w http.ResponseWriter, r *http.Request) {
	a.mutate(w, r, model.KindTodoRestore)
}

func (a *API) mutate(w http.ResponseWriter, r *http.Request, kind model.OpKind) {
	m, err := readRequest(r, kind)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, errMissingEntityVersion) || errors.Is(err, core.ErrListVersionRequired) || errors.Is(err, errMissingAssignment) {
			status = http.StatusPreconditionRequired
		}
		http.Error(w, err.Error(), status)
		return
	}
	if !a.checkBinding(r, m) {
		http.Error(w, "target_changed", http.StatusConflict)
		return
	}
	if r.Header.Get(submissionHeader) == "" {
		http.Error(w, "submission_id required", http.StatusPreconditionRequired)
		return
	}
	a.boundMutation(w, r, m)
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

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}
