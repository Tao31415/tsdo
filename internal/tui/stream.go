package tui

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
)

// eventStream reads the server's SSE stream. Next() blocks until one event
// is complete and transparently reconnects on the next call after an error.
type eventStream struct {
	url  string
	mu   sync.Mutex
	resp *http.Response
	sc   *bufio.Reader
}

func newEventStream(url string) *eventStream { return &eventStream{url: url} }

func (s *eventStream) Next() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.resp == nil {
		client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		resp, err := client.Get(s.url)
		if err != nil {
			return "", err
		}
		if resp.StatusCode != http.StatusOK {
			io.Copy(io.Discard, io.LimitReader(resp.Body, 512))
			resp.Body.Close()
			return "", fmt.Errorf("events endpoint: %s", resp.Status)
		}
		s.resp = resp
		s.sc = bufio.NewReaderSize(resp.Body, 32*1024)
	}
	// Only event names are needed. Discard arbitrarily long data lines in
	// bounded chunks, including a snapshot containing many 1 MiB todos.
	evType := ""
	var err error
	for {
		var line []byte
		var more bool
		line, more, err = s.sc.ReadLine()
		if err != nil {
			break
		}
		if more {
			for more && err == nil {
				_, more, err = s.sc.ReadLine()
			}
			if err != nil {
				break
			}
			continue
		}
		if len(line) == 0 && evType != "" {
			return evType, nil
		}
		if value, ok := bytes.CutPrefix(line, []byte("event:")); ok {
			evType = strings.TrimSpace(string(value))
		}
	}
	s.closeLocked()
	return "", err
}

func (s *eventStream) closeLocked() {
	if s.resp != nil {
		s.resp.Body.Close()
		s.resp = nil
		s.sc = nil
	}
}
