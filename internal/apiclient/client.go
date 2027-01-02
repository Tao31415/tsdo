package apiclient

import (
	"bytes"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"tsdo/internal/reminder"

	"tsdo/internal/group"
	"tsdo/internal/i18n"
	"tsdo/internal/model"
)

// Client talks to a local tsdo server. Shared by the CLI and the TUI.
type Client struct {
	Protection string
	Reminders  *reminder.Store
	Base       string
	HC         *http.Client
}

func New(base string) *Client {
	return &Client{Base: strings.TrimRight(base, "/"), HC: &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

type Health struct {
	Protection string `json:"protection,omitempty"`
	OK         bool   `json:"ok"`
	Node       string `json:"node"`
	Version    string `json:"version"`
	Net        struct {
		Mode     string   `json:"mode"`
		State    string   `json:"state"`
		Hostname string   `json:"hostname"`
		IPs      []string `json:"ips"`
	} `json:"net"`
	Warnings []string `json:"warnings"`
}

type PeerStatus struct {
	Delays   []model.SyncDelay `json:"delays,omitempty"`
	Paused   bool              `json:"paused,omitempty"`
	MemberID string            `json:"member_id,omitempty"`
	Node     string            `json:"node"`
	Hostname string            `json:"hostname"`
	Online   bool              `json:"online"`
	LastOK   string            `json:"last_ok"`
	LastErr  string            `json:"last_error"`
	RTTMS    int64             `json:"rtt_ms"`
	RTTUS    int64             `json:"rtt_us"`
}

type SyncStatus struct {
	MembershipUnconfirmed bool         `json:"membership_unconfirmed,omitempty"`
	PausedAll             bool         `json:"paused_all,omitempty"`
	Node                  string       `json:"node"`
	Interval              string       `json:"interval"`
	Peers                 []PeerStatus `json:"peers"`
}

func (s SyncStatus) Online() int {
	n := 0
	for _, p := range s.Peers {
		if p.Online {
			n++
		}
	}
	return n
}

type NodeInfo model.NodeInfo

type Nodes struct {
	Self        NodeInfo          `json:"self"`
	Nodes       []NodeInfo        `json:"nodes"`
	Targets     map[string]string `json:"targets"`
	TargetHosts map[string]string `json:"target_hosts"`
}

func (c *Client) do(method, path string, in, out any) error {
	return c.doAction(method, path, in, out, nil)
}
func (c *Client) doAction(method, path string, in, out any, action *actionSpec) error {
	if c.Protection != "" && method != "GET" {
		return errors.New(i18n.T("cli.err." + c.Protection))
	}
	var pending reminder.Item
	var body io.Reader
	if in != nil {
		var data []byte
		var err error
		if action != nil || strings.HasPrefix(path, "/todos") || strings.HasPrefix(path, "/lists") {
			// v2 rejects malformed UTF-8 and leaves Unicode separators unescaped.
			data, err = jsonv2.Marshal(in, jsonv2.Deterministic(true))
		} else {
			// Preserve the existing wire representation for group operations.
			var buf bytes.Buffer
			enc := json.NewEncoder(&buf)
			enc.SetEscapeHTML(false)
			err = enc.Encode(in)
			data = bytes.TrimSuffix(buf.Bytes(), []byte("\n"))
		}
		if err != nil {
			return fmt.Errorf("%s", i18n.T("api.invalid_request"))
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, c.Base+path, body)
	if err != nil {
		return err
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
		if strings.HasPrefix(path, "/todos") || strings.HasPrefix(path, "/lists") {
			req.Header.Set("X-Tsdo-Submission-ID", reminder.NewID())
			if c.Reminders != nil {
				pending, err = c.prepareMutation(req, path, in)
			}
		} else if action != nil {
			if req.ContentLength > 2<<20 {
				return LocalSizeError{}
			}
			pending, err = c.prepare(*action)
		}
		if err != nil {
			return err
		}
	}
	resp, err := c.HC.Do(req)
	if err != nil {
		if pending.ID != "" {
			return errors.New(i18n.T("sub.unknown", pending.ID))
		}
		return fmt.Errorf("connect to tsdo server: %w", err)
	}
	defer resp.Body.Close()
	if pending.ID != "" {
		c.observedHeader(pending, resp.Header)
	}
	if resp.StatusCode == http.StatusPreconditionFailed {
		return fmt.Errorf("%s", i18n.T("cli.err.changed"))
	}
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		msg := strings.TrimSpace(string(b))
		if ms, ok := strings.CutPrefix(msg, "clock_skew "); ok {
			return fmt.Errorf("%s", i18n.T("api.clock_skew", ms))
		}
		switch msg {
		case "submission_changed", "submission_conflict":
			return subError("changed")
		case "submission_request", "submission_digest":
			if strings.HasPrefix(path, "/submissions/history") {
				return subError("refresh")
			}
			return subError("mismatch")
		case "submission_generation":
			return subError("generation")
		case "submission_unknown":
			return subError("unverified")
		case "submission_not_found":
			return subError("notFound")
		case "submission_view_changed", "deleted_view_changed", "deleted_request":
			return subError("refresh")
		case "clock_skew":
			return subError("skew")

		case "target_changed", "list_ambiguous", "invalid_due", "invalid_request", "clock_exhausted", "write_unverified", "todo_not_found":
			return fmt.Errorf("%s", i18n.T("api."+msg))
		case "business request exceeds 1 MiB", "oversized or incomplete request (2 MiB)":
			return fmt.Errorf("%s", i18n.T("api.request_size"))
		case "entity_version required", "list_version required", "assignment required":
			return fmt.Errorf("%s", i18n.T("api.target_changed"))
		case "group_unavailable":
			return fmt.Errorf("%s", i18n.T("cli.err.group"))
		case "group_migration_retained", "group_migration", "group_migration_proof", "group_migration_waiting", "group_transfer_offline", "sync_paused", "origin_request", "nearby_closed", "nearby_busy", "nearby_mismatch", "nearby_unavailable", "source_conflict", "group_succession_pending", "group_succession_conflict", "group_request", "group_save", "group_exists", "group_confirm", "group_changed", "sync_unavailable",
			"group_invitation", "group_invitation_used", "group_invitation_expired", "group_invitation_cancelled",
			"group_wrong_group", "group_replace_required", "group_replace_target", "group_replica_proof",
			"group_invitation_offline", "group_already_grouped", "group_not_admin",
			"group_join_pending", "group_join_changed", "group_result_gone", "group_result_proof":
			return fmt.Errorf("%s", i18n.T("api."+msg))
		}
		return fmt.Errorf("%s %s: %s", method, path, msg)
	}
	if out != nil {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	return nil
}

func (c *Client) GetHealth() (Health, error) {
	var h Health
	err := c.do(http.MethodGet, "/health", nil, &h)
	for i, w := range h.Warnings {
		if w == "clock_skew" {
			h.Warnings[i] = i18n.T("sync.clock_skew")
		}
	}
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

// ListTarget carries a selected list or a name confirmed absent. An empty
// ID and a version select the unique default Inbox by its original version.
type ListTarget struct {
	ID      string
	Version string
	NewName string
}

func (l ListTarget) Bind(body map[string]any) {
	if l.NewName != "" {
		body["new_list"] = l.NewName
		return
	}
	body["list_id"] = l.ID
	if l.Version != "" {
		body["list_version"] = l.Version
	}
}

func (c *Client) SelectList(id string) (ListTarget, error) {
	lists, err := c.GetLists()
	if err != nil {
		return ListTarget{}, err
	}
	if id == "" {
		return DefaultList(lists)
	}
	for _, l := range lists {
		if l.ID == id {
			return ListTarget{ID: id, Version: l.EntityVersion}, nil
		}
	}
	return ListTarget{}, fmt.Errorf("%s", i18n.T("api.target_changed"))
}

func DefaultList(lists []*model.Entity) (ListTarget, error) {
	var matches []*model.Entity
	for _, l := range lists {
		if strings.EqualFold(l.Str("name"), "Inbox") {
			matches = append(matches, l)
		}
	}
	if len(matches) == 0 {
		return ListTarget{}, nil
	}
	if len(matches) != 1 || matches[0].Str("name") != "Inbox" {
		return ListTarget{}, fmt.Errorf("%s", ListChoices(matches))
	}
	return ListTarget{Version: matches[0].EntityVersion}, nil
}

type TodoDetail struct {
	Todo     *model.Entity `json:"todo"`
	Deletion string        `json:"delete_operation"`
}

func (c *Client) GetTodo(id string) (TodoDetail, error) {
	var detail TodoDetail
	if err := c.do(http.MethodGet, "/todos/"+url.PathEscape(id), nil, &detail); err != nil {
		return TodoDetail{}, err
	}
	if detail.Todo == nil || detail.Todo.ID != id || detail.Todo.EntityVersion == "" {
		return TodoDetail{}, fmt.Errorf("%s", i18n.T("api.target_changed"))
	}
	return detail, nil
}

func (c *Client) CreateList(name string) (*model.Entity, error) {
	var resp struct {
		List *model.Entity `json:"list"`
	}
	err := c.do(http.MethodPost, "/lists", map[string]any{"name": name}, &resp)
	return resp.List, err
}

func (c *Client) RenameList(id, name string) (*model.Entity, error) {
	target, err := c.SelectList(id)
	if err != nil {
		return nil, err
	}
	return c.RenameListAt(target, name)
}

func (c *Client) RenameListAt(target ListTarget, name string) (*model.Entity, error) {
	var resp struct {
		List *model.Entity `json:"list"`
	}
	err := c.do(http.MethodPatch, "/lists/"+url.PathEscape(target.ID), map[string]any{"name": name, "entity_version": target.Version}, &resp)
	return resp.List, err
}

func (c *Client) DeleteList(id string) error {
	target, err := c.SelectList(id)
	if err != nil {
		return err
	}
	return c.DeleteListAt(target)
}

func (c *Client) DeleteListAt(target ListTarget) error {
	return c.do(http.MethodDelete, "/lists/"+url.PathEscape(target.ID), map[string]any{"entity_version": target.Version}, nil)
}

func (c *Client) CreateTodo(listID, title, notes string, priority int, due string) (*model.Entity, error) {
	target, err := c.SelectList(listID)
	if err != nil {
		return nil, err
	}
	return c.CreateTodoIn(target, title, notes, priority, due)
}

func (c *Client) CreateTodoIn(target ListTarget, title, notes string, priority int, due string) (*model.Entity, error) {
	body := map[string]any{"title": title, "priority": priority}
	if target.ID != "" || target.NewName != "" {
		target.Bind(body)
	} else if target.Version != "" {
		body["list_version"] = target.Version
	}
	if notes != "" {
		body["notes"] = notes
	}
	if due != "" {
		body["due"] = due
	}
	return c.CreateWithFields(body)
}

// PatchTodo never replaces a supplied version with a newly fetched value.
func (c *Client) PatchTodo(id string, fields map[string]any) (*model.Entity, error) {
	body := make(map[string]any, len(fields)+3)
	for k, v := range fields {
		body[k] = v
	}
	if _, bound := body["entity_version"]; !bound {
		detail, err := c.GetTodo(id)
		if err != nil {
			return nil, err
		}
		body["entity_version"] = detail.Todo.EntityVersion
		if listID, move := body["list_id"].(string); move {
			if _, ok := body["assignment"]; !ok {
				body["assignment"] = detail.Todo.Assignment
			}
			if _, ok := body["list_version"]; !ok {
				target, err := c.SelectList(listID)
				if err != nil {
					return nil, err
				}
				target.Bind(body)
			}
		}
	}
	var resp struct {
		Todo *model.Entity `json:"todo"`
	}
	err := c.do(http.MethodPatch, "/todos/"+url.PathEscape(id), body, &resp)
	return resp.Todo, err
}

func (c *Client) DeleteTodo(id string) error {
	detail, err := c.GetTodo(id)
	if err != nil {
		return err
	}
	return c.DeleteTodoAt(id, detail.Todo.EntityVersion)
}

func (c *Client) DeleteShown(t *model.Entity) error {
	return c.do(http.MethodDelete, "/todos/"+url.PathEscape(t.ID), map[string]any{"entity_version": t.EntityVersion, "assignment": t.Assignment}, nil)
}

func (c *Client) DeleteTodoAt(id, version string) error {
	return c.do(http.MethodDelete, "/todos/"+url.PathEscape(id), map[string]any{"entity_version": version}, nil)
}

func (c *Client) RestoreTodo(id string) (*model.Entity, error) {
	detail, err := c.GetTodo(id)
	if err != nil {
		return nil, err
	}
	return c.RestoreTodoAt(detail)
}

func (c *Client) RestoreTodoAt(detail TodoDetail) (*model.Entity, error) {
	t := detail.Todo
	if t == nil || t.ID == "" || t.EntityVersion == "" || !t.Bool("deleted") || detail.Deletion == "" || t.ListVersion == "" {
		return nil, fmt.Errorf("%s", i18n.T("api.target_changed"))
	}
	var resp struct {
		Todo *model.Entity `json:"todo"`
	}
	err := c.do(http.MethodPost, "/todos/"+url.PathEscape(t.ID)+"/restore", map[string]any{
		"entity_version": t.EntityVersion, "list_version": t.ListVersion, "delete_operation": detail.Deletion,
	}, &resp)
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

func (c *Client) GetOrigins(target, before string) (model.OriginPage, error) {
	q := url.Values{}
	if target != "" {
		q.Set("target", target)
	}
	if before != "" {
		q.Set("before", before)
	}
	var page model.OriginPage
	err := c.do(http.MethodGet, "/origins?"+q.Encode(), nil, &page)
	return page, err
}

func (c *Client) SyncNow() error {
	return c.do(http.MethodPost, "/sync/now", map[string]bool{"ok": true}, nil)
}

func (c *Client) EventURL() string { return c.Base + "/events" }

func (c *Client) GetGroup() (group.Status, error) {
	var g group.Status
	err := c.do(http.MethodGet, "/group", nil, &g)
	return g, err
}

func (c *Client) CreateGroup() (group.Status, error) {
	var g group.Status
	err := c.do(http.MethodPost, "/group/create", struct{}{}, &g)
	return g, err
}

// EndGroup is called only after confirmation. Use the displayed snapshot,
// never fetch a new target for an earlier confirmation.
func (c *Client) EndGroup(shown group.Status) (group.Status, error) {
	var g group.Status
	err := c.do(http.MethodPost, "/group/end", map[string]any{
		"id": shown.ID, "version": shown.Version, "confirm": true,
	}, &g)
	return g, err
}

func (c *Client) RebuildGroup(shown group.Status) (group.Status, error) {
	var g group.Status
	err := c.do(http.MethodPost, "/group/rebuild", map[string]any{
		"id": shown.ID, "version": shown.Version, "member_id": shown.MemberID,
		"rebuild_revision": shown.RebuildRevision, "confirm": true,
	}, &g)
	return g, err
}

func (c *Client) LeaveGroup(shown group.Status) (group.Status, error) {
	var g group.Status
	err := c.do(http.MethodPost, "/group/leave", map[string]any{
		"id": shown.ID, "version": shown.Version, "member_id": shown.MemberID, "confirm": true,
	}, &g)
	return g, err
}

func (c *Client) ChangeAdmin(shown group.Status, action, target string) (group.Status, error) {
	request := ""
	if shown.Transfer != nil {
		request = shown.Transfer.ID
	}
	var v group.Status
	err := c.do("POST", "/group/transfer", map[string]any{"id": shown.ID, "version": shown.Version, "action": action, "target": target, "request": request, "confirm": true}, &v)
	return v, err
}

func (c *Client) RemoveMember(shown group.Status, target string) (group.Status, error) {
	var g group.Status
	err := c.do(http.MethodPost, "/group/remove", map[string]any{
		"id": shown.ID, "version": shown.Version, "target": target, "confirm": true,
	}, &g)
	return g, err
}

func (c *Client) CreateReplacement(shown group.Status, target string) (group.Invitation, error) {
	var invite group.Invitation
	err := c.do(http.MethodPost, "/group/replace", map[string]any{
		"id": shown.ID, "version": shown.Version, "target": target, "confirm": true,
	}, &invite)
	return invite, err
}

func (c *Client) CreateInvitation() (group.Invitation, error) {
	var invite group.Invitation
	err := c.do(http.MethodPost, "/group/invite", struct{}{}, &invite)
	return invite, err
}

func (c *Client) CancelInvitations() error {
	return c.do(http.MethodPost, "/group/invite/cancel", struct{}{}, nil)
}

func (c *Client) JoinGroup(token string) (group.Status, error) {
	var g group.Status
	err := c.do(http.MethodPost, "/group/join", map[string]string{"invitation": token}, &g)
	return g, err
}

func (c *Client) RecoverJoin() (group.Status, error) {
	var g group.Status
	err := c.do(http.MethodPost, "/group/recover", struct{}{}, &g)
	return g, err
}

// CancelJoin discards only the attempt the user confirmed.
func (c *Client) CancelJoin(shown group.Status) (group.Status, error) {
	var g group.Status
	err := c.do(http.MethodPost, "/group/join/cancel", map[string]any{
		"pending_join": shown.PendingJoin, "confirm": true,
	}, &g)
	return g, err
}
