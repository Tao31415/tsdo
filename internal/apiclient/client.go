package apiclient

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"tsdo/internal/model"
)

// Client talks to a local tsdo server. Shared by the CLI and the TUI.
type Client struct {
	Base string
	HC   *http.Client
}

func New(base string) *Client {
	return &Client{Base: strings.TrimRight(base, "/"), HC: &http.Client{Timeout: 10 * time.Second}}
}

type Health struct {
	OK      bool   `json:"ok"`
	Node    string `json:"node"`
	Version string `json:"version"`
	Net     struct {
		Mode     string   `json:"mode"`
		State    string   `json:"state"`
		AuthURL  string   `json:"auth_url"`
		Hostname string   `json:"hostname"`
		IPs      []string `json:"ips"`
	} `json:"net"`
	Warnings []string `json:"warnings"`
}

type PeerStatus struct {
	Hostname string `json:"hostname"`
	Online   bool   `json:"online"`
	LastOK   string `json:"last_ok"`
	LastErr  string `json:"last_error"`
	RTTMS    int64  `json:"rtt_ms"`
	RTTUS    int64  `json:"rtt_us"`
}

type SyncStatus struct {
	Node     string       `json:"node"`
	Interval string       `json:"interval"`
	Peers    []PeerStatus `json:"peers"`
}

type NodeInfo struct {
	Node     string   `json:"node"`
	IPs      []string `json:"ips"`
	Hostname string   `json:"hostname"`
	Account  string   `json:"account"`
	Platform string   `json:"platform"`
	Username string   `json:"username"`
}

type Nodes struct {
	Self    NodeInfo          `json:"self"`
	Nodes   []NodeInfo        `json:"nodes"`
	Targets map[string]string `json:"targets"`
}

func (c *Client) do(method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		data, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, c.Base+path, body)
	if err != nil {
		return err
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.HC.Do(req)
	if err != nil {
		return fmt.Errorf("connect to tsdo server: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return fmt.Errorf("%s %s: %s", method, path, strings.TrimSpace(string(b)))
	}
	if out != nil {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	return nil
}

func (c *Client) GetHealth() (Health, error) {
	var h Health
	err := c.do(http.MethodGet, "/health", nil, &h)
	return h, err
}

func (c *Client) GetLists() ([]*model.Entity, error) {
	var resp struct {
		Lists []*model.Entity `json:"lists"`
	}
	err := c.do(http.MethodGet, "/lists", nil, &resp)
	return resp.Lists, err
}

func (c *Client) GetTodos(listID string, includeDone bool) ([]*model.Entity, error) {
	q := url.Values{}
	if listID != "" {
		q.Set("list_id", listID)
	}
	if includeDone {
		q.Set("include_done", "1")
	}
	path := "/todos"
	if enc := q.Encode(); enc != "" {
		path += "?" + enc
	}
	var resp struct {
		Todos []*model.Entity `json:"todos"`
	}
	err := c.do(http.MethodGet, path, nil, &resp)
	return resp.Todos, err
}

func (c *Client) CreateList(name string) (*model.Entity, error) {
	var resp struct {
		List *model.Entity `json:"list"`
	}
	err := c.do(http.MethodPost, "/lists", map[string]any{"name": name}, &resp)
	return resp.List, err
}

func (c *Client) RenameList(id, name string) (*model.Entity, error) {
	var resp struct {
		List *model.Entity `json:"list"`
	}
	err := c.do(http.MethodPatch, "/lists/"+id, map[string]any{"name": name}, &resp)
	return resp.List, err
}

func (c *Client) DeleteList(id string) error {
	return c.do(http.MethodDelete, "/lists/"+id, nil, nil)
}

func (c *Client) CreateTodo(listID, title, notes string, priority int, due string) (*model.Entity, error) {
	body := map[string]any{"title": title, "priority": priority}
	if listID != "" {
		body["list_id"] = listID
	}
	if notes != "" {
		body["notes"] = notes
	}
	if due != "" {
		body["due"] = due
	}
	var resp struct {
		Todo *model.Entity `json:"todo"`
	}
	err := c.do(http.MethodPost, "/todos", body, &resp)
	return resp.Todo, err
}

func (c *Client) PatchTodo(id string, fields map[string]any) (*model.Entity, error) {
	var resp struct {
		Todo *model.Entity `json:"todo"`
	}
	err := c.do(http.MethodPatch, "/todos/"+id, fields, &resp)
	return resp.Todo, err
}

func (c *Client) DeleteTodo(id string) error {
	return c.do(http.MethodDelete, "/todos/"+id, nil, nil)
}

func (c *Client) RestoreTodo(id string) (*model.Entity, error) {
	var resp struct {
		Todo *model.Entity `json:"todo"`
	}
	err := c.do(http.MethodPost, "/todos/"+id+"/restore", nil, &resp)
	return resp.Todo, err
}

func (c *Client) GetSyncStatus() (SyncStatus, error) {
	var st SyncStatus
	err := c.do(http.MethodGet, "/sync/status", nil, &st)
	return st, err
}

func (c *Client) GetNodes() (Nodes, error) {
	var n Nodes
	err := c.do(http.MethodGet, "/nodes", nil, &n)
	return n, err
}

func (c *Client) SyncNow() error {
	return c.do(http.MethodPost, "/sync/now", map[string]bool{"ok": true}, nil)
}

// Shutdown asks a local daemon to exit cleanly (stop/update/uninstall).
func (c *Client) Shutdown() error {
	return c.do(http.MethodPost, "/shutdown", nil, nil)
}

func (c *Client) EventURL() string { return c.Base + "/events" }
