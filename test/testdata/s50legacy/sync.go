// Compiled inside the pinned legacy archive. Exercise its original writer,
// routes, decoder and encoder with no listener, login or external transport.
package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"time"

	"tsdo/internal/api"
	"tsdo/internal/core"
	"tsdo/internal/model"
	replication "tsdo/internal/sync"
)

func syncFixture(mode string) {
	const dir = "state"
	check(os.MkdirAll(dir, 0700) == nil)
	c, err := core.Open(dir)
	check(err == nil)
	switch mode {
	case "sync-seed", "sync-blocked":
		check(len(c.Log.Vector()) == 0)
		add := func(node string, seq uint64, size int) {
			id := fmt.Sprintf("%s:%d", node, seq)
			op := model.Op{ID: id, Node: node, Seq: seq, Target: id, Kind: model.KindTodoCreate,
				HLC:    model.HLC{Node: node, Wall: time.Now().UnixMilli()},
				Fields: map[string]any{"title": id, "notes": strings.Repeat("a", size)}}
			check(c.ReceiveOps([]model.Op{op}).Applied == 1)
		}
		if mode == "sync-blocked" {
			add("blocked", 1, 1)
			add("blocked", 2, 8<<20)
			add("blocked", 3, 1)
		}
		for i := uint64(1); i <= 9; i++ {
			add("later", i, 1000000)
		}
	case "sync-pull", "sync-push", "sync-range":
		engine := replication.New(c, nil, 0, time.Second, nil)
		a := api.New(c, engine, "v0.1.4", nil)
		path := "/sync/" + strings.TrimPrefix(mode, "sync-")
		// The loopback API must not accidentally expose these routes.
		local := httptest.NewRecorder()
		a.LocalMux().ServeHTTP(local, httptest.NewRequest(http.MethodPost, path, nil))
		check(local.Code == http.StatusMethodNotAllowed || local.Code == http.StatusNotFound)
		req := httptest.NewRequest(http.MethodPost, path, os.Stdin)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		a.TailnetMux().ServeHTTP(w, req)
		check(w.Result().Write(os.Stdout) == nil)
	default:
		os.Exit(2)
	}
}
