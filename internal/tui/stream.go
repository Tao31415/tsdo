package tui

import (
	"bufio"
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
	sc   *bufio.Scanner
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
		s.sc = bufio.NewScanner(resp.Body)
		s.sc.Buffer(make([]byte, 32*1024), 1<<20)
	}
	evType := ""
	for s.sc.Scan() {
		line := s.sc.Text()
		switch {
		case strings.HasPrefix(line, "event:"):
			evType = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		case line == "":
			if evType != "" {
				t := evType
				evType = ""
				return t, nil
			}
		}
	}
	err := s.sc.Err()
	if err == nil {
		err = io.EOF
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
