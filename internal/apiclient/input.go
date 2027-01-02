package apiclient

import (
	"crypto/sha256"
	"encoding/hex"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"

	"tsdo/internal/i18n"
	"tsdo/internal/model"
)

// LocalSizeError means validation stopped before preparing a reminder or
// sending a write. A size error received from the server is not this type.
type LocalSizeError struct{}

func (LocalSizeError) Error() string { return i18n.T("api.request_size") }

// ReadUTF8File reads one local field without newline conversion or BOM
// removal. Surface neither the path nor the OS error in user-facing errors.
func ReadUTF8File(path string) (string, error) {
	fail := func() (string, error) { return "", errors.New(i18n.T("input.file")) }
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return fail()
	}
	f, err := os.Open(path)
	if err != nil {
		return fail()
	}
	defer f.Close()
	current, err := f.Stat()
	if err != nil || !current.Mode().IsRegular() || !os.SameFile(info, current) {
		return fail()
	}
	data, err := io.ReadAll(io.LimitReader(f, (2<<20)+1))
	if err != nil || !utf8.Valid(data) {
		return fail()
	}
	if len(data) > 2<<20 {
		return "", LocalSizeError{}
	}
	return string(data), nil
}

// PreviewText uses Go escapes for control characters and nonprinting
// whitespace. Quoting also distinguishes literal escapes from actual bytes.
func PreviewText(raw string, trim bool) string {
	shown := strconv.Quote(raw)
	if trim {
		if normalized := strings.TrimSpace(raw); normalized != raw {
			shown += " → " + strconv.Quote(normalized)
		}
	}
	return shown
}

// BoundTarget is a single in-memory intent. Fields contain only explicitly
// supplied values and the versions the user saw, never file names.
type BoundTarget struct {
	Kind      model.OpKind   `json:"kind"`
	ID        string         `json:"id"`
	Selection string         `json:"selection,omitempty"`
	Fields    map[string]any `json:"fields"`
}

// Digest binds a preview to its normalized fields and target. This does
// not constitute a receipt or permission to retry an earlier submission.
func (b BoundTarget) Digest() (string, error) {
	data, err := jsonv2.Marshal(b, jsonv2.Deterministic(true))
	if err != nil {
		return "", errors.New(i18n.T("api.invalid_request"))
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

type Snapshot struct {
	Lists []*model.Entity `json:"lists"`
	Todos []*model.Entity `json:"todos"`
}

func (c *Client) Snapshot() (Snapshot, error) {
	var s Snapshot
	err := c.do("GET", "/snapshot", nil, &s)
	return s, err
}

func ListChoices(matches []*model.Entity) string {
	var b strings.Builder
	b.WriteString(i18n.T("api.list_ambiguous"))
	for _, l := range matches {
		fmt.Fprintf(&b, "\n  %s  %s", l.ID, PreviewText(l.Str("name"), false))
	}
	return b.String()
}

func (c *Client) CreateWithFields(fields map[string]any) (*model.Entity, error) {
	var resp struct {
		Todo *model.Entity `json:"todo"`
	}
	err := c.do("POST", "/todos", fields, &resp)
	return resp.Todo, err
}
