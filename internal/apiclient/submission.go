package apiclient

import (
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"tsdo/internal/control"
	"tsdo/internal/i18n"
	"tsdo/internal/model"
	"tsdo/internal/reminder"
)

type Progress struct {
	control.Record
	Running  bool `json:"running"`
	ReadOnly bool `json:"read_only,omitempty"`
}

func subError(k string) error { return errors.New(i18n.T("sub." + k)) }

func (c *Client) Scope() (control.Scope, error) {
	var s control.Scope
	err := c.do("GET", "/submissions/context", nil, &s)
	if err != nil {
		return s, err
	}
	if !control.IsHex(s.Replica, 64) || !control.IsHex(s.Generation, 32) {
		return s, subError("changed")
	}
	return s, nil
}

func (c *Client) Pending() ([]reminder.Item, error) {
	if c.Reminders == nil {
		return nil, subError("storage")
	}
	xs, err := c.Reminders.List()
	if err != nil {
		return nil, subError("storage")
	}
	return xs, nil
}

type actionSpec struct {
	binding reminder.Binding
	kind    string
	version control.Version
	shown   *reminder.Item
}

func (c *Client) prepare(spec actionSpec) (reminder.Item, error) {
	if c.Reminders == nil {
		return reminder.Item{}, subError("storage")
	}
	var item reminder.Item
	var err error
	if spec.shown != nil {
		item, err = c.Reminders.PrepareEnd(*spec.shown)
	} else {
		item, err = c.Reminders.Prepare(spec.binding, spec.kind, spec.version)
	}
	if err == nil {
		item, err = c.Reminders.Mark(item)
	}
	if errors.Is(err, reminder.ErrChanged) {
		return item, subError("changed")
	}
	if err != nil {
		return item, subError("storage")
	}
	return item, nil
}
func (c *Client) observe(x reminder.Item, r control.Record) {
	if err := c.Reminders.Observe(x, r); err != nil {
		fmt.Fprintln(os.Stderr, i18n.T("sub.residual"))
	}
}
func (c *Client) observedHeader(x reminder.Item, h http.Header) {
	if h.Get("X-Tsdo-Digest") != x.Digest || h.Get("X-Tsdo-Submission-ID") != x.ID {
		return
	}
	v, err := strconv.ParseUint(h.Get("X-Tsdo-Version"), 10, 64)
	if err != nil || h.Get("X-Tsdo-Completed") != "0" && h.Get("X-Tsdo-Result") == control.StateNotExecuted {
		return
	}
	c.observe(x, control.Record{ID: x.ID, Replica: x.Replica, Generation: x.Generation, Digest: x.Digest, Version: control.Version(v), State: h.Get("X-Tsdo-Result")})
}

func normalize(fields map[string]any) (map[string]any, error) {
	out := make(map[string]any, len(fields))
	business := make(map[string]any)
	for k, v := range fields {
		switch k {
		case "name", "new_list", "title":
			str, ok := v.(string)
			if !ok || strings.TrimSpace(str) == "" {
				return nil, errors.New(i18n.T("api.invalid_request"))
			}
			v = strings.TrimSpace(str)
		case "due":
			s, ok := v.(string)
			date, valid := model.NormalizeDue(s)
			if !ok || !valid {
				return nil, errors.New(i18n.T("api.invalid_due"))
			}
			v = date
		case "entity_version", "list_version", "assignment", "delete_operation", "selection":
			out[k] = v
			continue
		}
		business[k], out[k] = v, v
	}
	data, err := jsonv2.Marshal(business, jsonv2.Deterministic(true))
	if err != nil {
		return nil, errors.New(i18n.T("api.invalid_request"))
	}
	if len(data) > 1<<20 {
		return nil, LocalSizeError{}
	}
	return out, nil
}
func (c *Client) prepareMutation(req *http.Request, path string, input any) (reminder.Item, error) {
	fields, ok := input.(map[string]any)
	if !ok {
		return reminder.Item{}, errors.New(i18n.T("api.invalid_request"))
	}
	normalized, err := normalize(fields)
	if err != nil {
		return reminder.Item{}, err
	}
	if req.ContentLength > 2<<20 {
		return reminder.Item{}, LocalSizeError{}
	}
	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
	target := ""
	if len(parts) > 1 {
		target, _ = url.PathUnescape(parts[1])
	}
	action := map[string]string{"POST": "create", "DELETE": "delete", "PATCH": "update"}[req.Method]
	if len(parts) == 3 {
		action = "restore"
	}
	kind := model.OpKind(strings.TrimSuffix(parts[0], "s") + "." + action)
	digest, err := control.RequestDigest(kind, target, "", normalized)
	if err != nil {
		return reminder.Item{}, errors.New(i18n.T("api.invalid_request"))
	}
	scope, err := c.Scope()
	if err != nil {
		return reminder.Item{}, err
	}
	b := reminder.Binding{Scope: scope, ID: req.Header.Get("X-Tsdo-Submission-ID"), Digest: digest}
	req.Header.Set("X-Tsdo-Replica", b.Replica)
	req.Header.Set("X-Tsdo-Generation", b.Generation)
	req.Header.Set("X-Tsdo-Digest", digest)
	return c.prepare(actionSpec{binding: b, kind: "send"})
}

func pagePath(path, token string) string {
	if token != "" {
		return path + "?cursor=" + url.QueryEscape(token)
	}
	return path
}
func (c *Client) History(token string) (control.Page[control.Summary], error) {
	var p control.Page[control.Summary]
	err := c.do("GET", pagePath("/submissions/history", token), nil, &p)
	return p, err
}
func (c *Client) Deleted(token string) (control.Page[control.Deleted], error) {
	var p control.Page[control.Deleted]
	err := c.do("GET", pagePath("/deleted/todos", token), nil, &p)
	return p, err
}
func (c *Client) Submission(id string) (Progress, error) {
	return c.SubmissionAt(id, "")
}
func (c *Client) SubmissionAt(id, generation string) (Progress, error) {
	var p Progress
	if !control.IsHex(id, 32) {
		return p, subError("id")
	}
	// Only reconcile the local snapshot from before the query.
	pending, _ := c.Pending()
	path := "/submissions/" + id
	if generation != "" {
		if !control.IsHex(generation, 32) {
			return p, subError("generation")
		}
		path += "?generation=" + generation
	}
	if err := c.do("GET", path, nil, &p); err != nil {
		return p, err
	}
	if p.ID != id || generation != "" && p.Generation != generation || !control.IsHex(p.Digest, 64) {
		return Progress{}, errors.New(i18n.T("api.write_unverified"))
	}
	for _, x := range pending {
		if x.Replica == p.Replica && x.Generation == p.Generation && x.ID == id && x.Digest == p.Digest {
			c.observe(x, p.Record)
		}
	}
	return p, nil
}

func (p Progress) CanRetry() bool {
	return !p.ReadOnly && !p.Running && p.Plan.Version == 1 && p.Plan.Normalization == 1 && !p.Terminal() && (p.State == control.StateNotExecuted || p.State == control.StateNotFound || p.State == control.StateAccepted)
}

// Combine explicit, individually supplied inputs with only the original
// target conditions. Never infer absent fields from current entity values.
func ResumeFields(r control.Record, input map[string]string) (map[string]any, error) {
	mismatch := subError("mismatch")
	if len(input) != len(r.Plan.Fields) {
		return nil, mismatch
	}
	fields := map[string]any{}
	for k, v := range r.Plan.Conditions {
		if k != "submission_id" {
			fields[k] = v
		}
	}
	for k, raw := range input {
		if !r.Plan.Fields[k] {
			return nil, mismatch
		}
		switch k {
		case "priority", "order":
			n, err := strconv.Atoi(raw)
			if err != nil || strconv.Itoa(n) != raw {
				return nil, mismatch
			}
			fields[k] = n
		case "done":
			if raw != "true" && raw != "false" {
				return nil, mismatch
			}
			fields[k] = raw == "true"
		default:
			fields[k] = raw
		}
	}
	fields, err := normalize(fields)
	if err != nil {
		return nil, err
	}
	digest, err := control.RequestDigest(model.OpKind(r.Plan.Kind), r.Plan.Target, r.Plan.Conditions["submission_id"], fields)
	if err != nil || r.Digest != digest {
		return nil, mismatch
	}
	return fields, nil
}
func (c *Client) Retry(p Progress, input map[string]string) (control.Record, error) {
	if !p.CanRetry() {
		return control.Record{}, subError("changed")
	}
	fields, err := ResumeFields(p.Record, input)
	if err != nil {
		return control.Record{}, err
	}
	return c.perform(p.Record, "retry", fields, nil)
}
func (c *Client) End(r control.Record) (control.Record, error) { return c.perform(r, "end", nil, nil) }

// EndPending preserves the local action identity across the confirmation.
func (c *Client) EndPending(x reminder.Item) (control.Record, error) {
	r := control.Record{ID: x.ID, Replica: x.Replica, Generation: x.Generation, Digest: x.Digest}
	return c.perform(r, "end", nil, &x)
}

func (c *Client) perform(r control.Record, action string, fields map[string]any, shown *reminder.Item) (control.Record, error) {
	scope, err := c.Scope()
	if err != nil {
		return control.Record{}, err
	}
	if scope.Replica != r.Replica || scope.Generation != r.Generation || !control.IsHex(r.ID, 32) {
		return control.Record{}, subError("changed")
	}
	body := map[string]any{"replica": r.Replica, "generation": r.Generation, "digest": r.Digest, "version": r.Version, "plan_digest": r.PlanDigest, "confirm": true}
	if fields != nil {
		body["fields"] = fields
	}
	b := reminder.Binding{Scope: scope, ID: r.ID, Digest: r.Digest}
	var reply struct {
		control.Record
		Submission *control.Record `json:"submission"`
	}
	err = c.doAction("POST", "/submissions/"+r.ID+"/"+action, body, &reply, &actionSpec{binding: b, kind: action, version: r.Version, shown: shown})
	if err != nil {
		return control.Record{}, err
	}
	if reply.Submission != nil {
		reply.Record = *reply.Submission
	}
	if reply.ID != r.ID || reply.Digest != r.Digest || reply.Replica != r.Replica || reply.Generation != r.Generation {
		return control.Record{}, errors.New(i18n.T("api.write_unverified"))
	}
	return reply.Record, nil
}
func (c *Client) RestoreFields(id string, fields map[string]any) (*model.Entity, error) {
	var result struct {
		Todo *model.Entity `json:"todo"`
	}
	err := c.do("POST", "/todos/"+url.PathEscape(id)+"/restore", fields, &result)
	return result.Todo, err
}
