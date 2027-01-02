package api

import (
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"io"
	"maps"
	"net/http"
	"strings"
	"unicode/utf8"

	"tsdo/internal/core"
	"tsdo/internal/model"
)

var (
	errInvalidRequest    = errors.New("invalid_request")
	errMissingAssignment = errors.New("assignment required")
	errRequestSize       = errors.New("oversized or incomplete request (2 MiB)")
	errBusinessSize      = errors.New("business request exceeds 1 MiB")
)

func normalizeDue(s string) (string, bool) { return model.NormalizeDue(s) }

// Both typed writes and submission envelopes count the bytes on the wire,
// including whitespace, escape sequences and binding data.
func readLocalBody(r *http.Request) ([]byte, error) {
	defer r.Body.Close()
	data, err := io.ReadAll(io.LimitReader(r.Body, maxCompleteRequest+1))
	if err != nil || len(data) > maxCompleteRequest {
		return nil, errRequestSize
	}
	return data, nil
}

// The business budget counts normalized, explicitly supplied fields only.
// No defaults or service-generated values participate.
func readRequest(r *http.Request, kind model.OpKind) (core.Mutation, error) {
	m := core.Mutation{Kind: kind, Target: r.PathValue("id"), Fields: make(map[string]any)}
	data, err := readLocalBody(r)
	if err != nil {
		return m, err
	}
	if !utf8.Valid(data) {
		return m, errInvalidRequest
	}
	if len(data) == 0 && (r.Method == http.MethodDelete || kind == model.KindTodoRestore) {
		data = []byte("{}")
	}
	// JSON v2 rejects duplicate keys, malformed Unicode and trailing input.
	var raw map[string]jsontext.Value
	if jsonv2.Unmarshal(data, &raw) != nil || raw == nil {
		return m, errInvalidRequest
	}
	for key, value := range raw {
		if value.Kind() == 'n' {
			return m, errInvalidRequest
		}
		switch key {
		case "selection":
			var v string
			if jsonv2.Unmarshal(value, &v) != nil || v != "name" && v != "id" {
				return m, errInvalidRequest
			}
			m.Input = map[string]any{"selection": v}
		case "entity_version", "list_version", "assignment", "delete_operation":
			var v string
			if jsonv2.Unmarshal(value, &v) != nil || strings.TrimSpace(v) != v || strings.ContainsAny(v, "\r\n\x00") {
				return m, errInvalidRequest
			}
			switch key {
			case "entity_version":
				if v == "" {
					return m, errMissingEntityVersion
				}
				m.Expected = v
			case "list_version":
				if v == "" {
					return m, core.ErrListVersionRequired
				}
				m.ListVersion = v
			case "assignment":
				if v != "active" && v != "missing" && v != "deleted" && v != "empty" {
					return m, errInvalidRequest
				}
				m.Assignment = v
			case "delete_operation":
				if v == "" {
					return m, errInvalidRequest
				}
				m.DeleteOperation = v
			}
		default:
			v, err := businessField(kind, key, value)
			if err != nil {
				return m, err
			}
			m.Fields[key] = v
		}
	}
	if err := checkConditions(&m, r.Header.Values("If-Match")); err != nil {
		return m, err
	}
	business, err := jsonv2.Marshal(m.Fields, jsonv2.Deterministic(true))
	if err != nil {
		return m, errInvalidRequest
	}
	if len(business) > maxBusinessPayload {
		return m, errBusinessSize
	}

	m.OriginalTarget = m.Target
	input := maps.Clone(m.Fields)
	if m.Input != nil {
		if id, _ := input["list_id"].(string); id == "" {
			return m, errInvalidRequest
		}
		maps.Copy(input, m.Input)
	}
	for key, v := range map[string]string{"entity_version": m.Expected, "list_version": m.ListVersion, "assignment": m.Assignment, "delete_operation": m.DeleteOperation} {
		if v != "" {
			input[key] = v
		}
	}
	m.Input = input
	if name, ok := m.Fields["new_list"].(string); ok {
		m.NewList = name
		delete(m.Fields, "new_list")
	}
	if kind == model.KindListCreate || kind == model.KindTodoCreate {
		m.Target = core.NewEntityID()
		m.Fields["created_at"] = model.NowRFC3339()
	}
	if kind == model.KindTodoCreate {
		for k, v := range map[string]any{"notes": "", "priority": 2, "due": "", "done": false, "deleted": false} {
			if _, present := m.Fields[k]; !present {
				m.Fields[k] = v
			}
		}
	}
	return m, nil
}

func checkConditions(m *core.Mutation, headers []string) error {
	if len(headers) > 1 {
		return errInvalidRequest
	}
	if len(headers) == 1 {
		v := strings.TrimSpace(headers[0])
		if strings.HasPrefix(v, "\"") && strings.HasSuffix(v, "\"") && len(v) > 1 {
			v = v[1 : len(v)-1]
		}
		if v == "" || strings.ContainsAny(v, "\" ,*\t") || m.Expected != "" && v != m.Expected {
			return errInvalidRequest
		}
		m.Expected = v
	}
	switch m.Kind {
	case model.KindTodoCreate, model.KindListCreate:
		if m.Expected != "" {
			return errInvalidRequest
		}
		required := "title"
		if m.Kind == model.KindListCreate {
			required = "name"
		}
		if _, ok := m.Fields[required]; !ok {
			return errInvalidRequest
		}
	default:
		if m.Expected == "" {
			return errMissingEntityVersion
		}
		if (m.Kind == model.KindListUpdate || m.Kind == model.KindTodoUpdate) && len(m.Fields) == 0 {
			return errInvalidRequest
		}
	}
	id, byID := m.Fields["list_id"]
	_, newList := m.Fields["new_list"]
	move := m.Kind == model.KindTodoUpdate && (byID || newList)
	if newList && (byID || m.ListVersion != "") || m.DeleteOperation != "" && m.Kind != model.KindTodoRestore {
		return errInvalidRequest
	}
	if m.ListVersion != "" && m.Kind != model.KindTodoCreate && m.Kind != model.KindTodoRestore && !move {
		return errInvalidRequest
	}
	if byID && id != "" && m.ListVersion == "" {
		return core.ErrListVersionRequired
	}
	if move && m.Assignment == "" {
		return errMissingAssignment
	}
	if !move && m.Assignment != "" && m.Kind != model.KindTodoRestore && m.Kind != model.KindTodoUpdate && m.Kind != model.KindTodoDelete {
		return errInvalidRequest
	}
	return nil
}

func businessField(kind model.OpKind, key string, raw jsontext.Value) (any, error) {
	todo := kind == model.KindTodoCreate || kind == model.KindTodoUpdate
	switch key {
	case "name":
		if kind != model.KindListCreate && kind != model.KindListUpdate {
			return nil, errInvalidRequest
		}
	case "title", "notes", "list_id", "due", "new_list":
		if !todo && !(kind == model.KindTodoRestore && (key == "new_list" || key == "list_id")) {
			return nil, errInvalidRequest
		}
	case "priority", "order":
		var n int
		if jsonv2.Unmarshal(raw, &n) != nil {
			return nil, errInvalidRequest
		}
		if key == "priority" && (!todo || n < 0 || n > 3) || key == "order" && (kind != model.KindListUpdate || n < -(1<<53-1) || n > 1<<53-1) {
			return nil, errInvalidRequest
		}
		return n, nil
	case "done":
		var done bool
		if kind != model.KindTodoUpdate || jsonv2.Unmarshal(raw, &done) != nil {
			return nil, errInvalidRequest
		}
		return done, nil
	default:
		return nil, errInvalidRequest
	}
	var text string
	if jsonv2.Unmarshal(raw, &text) != nil {
		return nil, errInvalidRequest
	}
	switch key {
	case "name", "title", "new_list":
		text = strings.TrimSpace(text)
		if text == "" {
			return nil, errInvalidRequest
		}
	case "due":
		due, ok := normalizeDue(text)
		if !ok {
			return nil, errors.New("invalid_due")
		}
		text = due
	case "list_id":
		if text != strings.TrimSpace(text) || strings.ContainsAny(text, "\x00\r\n") {
			return nil, errInvalidRequest
		}
	}
	return text, nil
}
