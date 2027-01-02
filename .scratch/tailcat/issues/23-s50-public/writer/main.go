// Copy only into a temporary v0.1.4 source archive. This fixture seeds
// synthetic histories and serves the legacy local API without a transport.
// It has no updater, credentials, sync engine or connection to tailscaled.
package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"tsdo/internal/api"
	"tsdo/internal/core"
	"tsdo/internal/model"
)

func check(ok bool) {
	if !ok {
		os.Exit(1)
	}
}

func main() {
	check(len(os.Args) == 3 && os.Getenv("TSDO_S50_WRITER") == "disposable")
	var pair []*core.Core
	var initial [][]model.Op
	var listeners []net.Listener
	for i, side := range []string{"full", "lite"} {
		dir := filepath.Join(side, "state")
		check(os.Mkdir(filepath.Join(dir, "ops"), 0700) == nil)
		_, err := os.Lstat(filepath.Join(dir, "state.json"))
		check(os.IsNotExist(err))
		c, err := core.Open(dir)
		check(err == nil)
		c.SetNodeInfo(model.NodeInfo{Hostname: side, Account: side + "@example.invalid", IPs: []string{fmt.Sprintf("192.0.2.%d", i+1)}})
		list := "list-" + side
		_, err = c.Mutate(model.KindListCreate, list, map[string]any{"name": side})
		check(err == nil)
		for _, prefix := range []string{"keep-", "remove-"} {
			_, err = c.Mutate(model.KindTodoCreate, prefix+side, map[string]any{"list_id": list, "title": prefix + side, "notes": "old\r\n", "priority": 1, "done": false, "deleted": false})
			check(err == nil)
		}
		pair = append(pair, c)
		initial = append(initial, c.Log.All()[c.NodeID()])
		ln, err := net.Listen("tcp4", "127.0.0.1:"+os.Args[i+1])
		check(err == nil)
		listeners = append(listeners, ln)
	}
	closed := make(chan bool, 2)
	for i, c := range pair {
		check(c.ReceiveOps(initial[1-i]).Applied == 3)
		h := api.New(c, nil, "v0.1.4", nil).LocalMux()
		srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/health", "/lists", "/todos", "/todos/keep-full", "/todos/keep-lite", "/todos/remove-full", "/todos/remove-lite":
				h.ServeHTTP(w, r)
			default:
				http.NotFound(w, r)
			}
		})}
		go func() { closed <- srv.Serve(listeners[i]) == http.ErrServerClosed }()
		defer func() {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			check(srv.Shutdown(ctx) == nil && <-closed)
		}()
	}
	// EOF also releases both listeners if the test process is interrupted.
	var b [1]byte
	_, _ = os.Stdin.Read(b[:])
}
