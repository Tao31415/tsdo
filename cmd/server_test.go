package cmd

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"testing"
	"testing/synctest"
	"time"

	"tsdo/internal/api"
	"tsdo/internal/core"
)

// Use the real HTTP server with synchronous connections. Wait can then
// distinguish a blocked header read from a blocked response write without
// guessing when a client has reached either state.
type localTestListener chan net.Conn

func (l localTestListener) Accept() (net.Conn, error) {
	c, ok := <-l
	if !ok {
		return nil, net.ErrClosed
	}
	return c, nil
}

func (l localTestListener) Close() error   { close(l); return nil }
func (l localTestListener) Addr() net.Addr { return &net.TCPAddr{} }

// A connection can already be accepted when Shutdown closes the listener
// but reach the server's StateNew hook only after the shutdown callback.
type lateLocalListener struct {
	localTestListener
	accepted net.Conn
	resume   chan struct{}
}

func (l *lateLocalListener) Accept() (net.Conn, error) {
	if l.accepted == nil {
		return l.localTestListener.Accept()
	}
	c := l.accepted
	l.accepted = nil
	<-l.resume
	return c, nil
}

func TestLocalShutdownLateAccept(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		server, client := net.Pipe()
		defer client.Close()
		ln := &lateLocalListener{make(localTestListener), server, make(chan struct{})}
		ctx, stop := context.WithCancel(t.Context())
		defer stop()
		done := make(chan error, 1)
		go func() {
			done <- serveLocal(ctx, stop, ln, api.New(nil, nil, "test", nil), "sample", func(string, ...any) {})
		}()
		synctest.Wait() // Accept has a connection but has not returned it.
		stop()
		synctest.Wait() // Shutdown has closed the listener and run its hooks.
		close(ln.resume)
		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("late accept: %v", err)
			}
		case <-time.After(4 * time.Second):
			t.Fatal("shutdown blocked on late accept")
		}
	})
}

func TestLocalShutdown(t *testing.T) {
	for _, tc := range []string{"no-request", "partial-header", "active-response", "stalled-response"} {
		t.Run(tc, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				c, err := core.Open(t.TempDir())
				if err != nil {
					t.Fatal("open replica")
				}
				ctx, stop := context.WithCancel(t.Context())
				defer stop()
				ln := make(localTestListener)
				done := make(chan error, 1)
				go func() {
					done <- serveLocal(ctx, stop, ln, api.New(c, nil, "test", nil), "sample", func(string, ...any) {})
				}()
				connect := func() net.Conn {
					server, client := net.Pipe()
					t.Cleanup(func() { client.Close() })
					ln <- server
					return client
				}
				pending := connect()
				if tc == "partial-header" {
					if _, err := io.WriteString(pending, "GET /local/instance HTTP/1.1\r\n"); err != nil {
						t.Fatal("write partial request")
					}
				}
				var active net.Conn
				if tc == "active-response" || tc == "stalled-response" {
					active = connect()
					if _, err := io.WriteString(active, "GET /local/instance HTTP/1.1\r\nHost: localhost\r\nConnection: close\r\n\r\n"); err != nil {
						t.Fatal("write request")
					}
				}
				synctest.Wait()
				start := time.Now()
				stop()
				synctest.Wait()
				if tc == "active-response" {
					select {
					case <-done:
						t.Fatal("shutdown returned before the response was drained")
					default:
					}
					resp, err := http.ReadResponse(bufio.NewReader(active), nil)
					if err != nil {
						t.Fatal("interrupted active response")
					}
					body, err := io.ReadAll(resp.Body)
					resp.Body.Close()
					if err != nil || resp.StatusCode != 200 || string(body) != "sample" {
						t.Fatal("incomplete response")
					}
				}
				select {
				case err := <-done:
					if tc == "stalled-response" {
						if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) != 3*time.Second {
							t.Fatal("lost active response deadline")
						}
					} else if err != nil {
						t.Fatalf("shutdown: %v", err)
					}
				case <-time.After(4 * time.Second):
					t.Fatal("server did not exit")
				}
				pending.SetReadDeadline(time.Now().Add(time.Second))
				if _, err := pending.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
					t.Error("connection still waiting for its first request")
				}
			})
		})
	}
}
