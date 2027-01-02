package cmd

import (
	"bufio"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"tsdo/internal/apiclient"
	"tsdo/internal/i18n"
	"tsdo/internal/model"
)

// Collect duplicate flags instead of letting pflag silently use the last
// value. In particular an explicit empty string is still a supplied value.
type textInput struct {
	key           string
	direct, files []string
	raw           string
}

func (f *textInput) register(cmd *cobra.Command, key, short, help string, direct bool) {
	f.key = key
	if direct {
		cmd.Flags().StringArrayVarP(&f.direct, key, short, nil, help)
	}
	cmd.Flags().StringArrayVar(&f.files, key+"-file", nil, "read "+key+" from a UTF-8 file")
}

func (f *textInput) supplied() bool { return len(f.direct)+len(f.files) > 0 }

func (f *textInput) read() error {
	if len(f.direct)+len(f.files) > 1 {
		return errors.New(i18n.T("input.conflict", f.key))
	}
	if len(f.files) > 0 {
		value, err := apiclient.ReadUTF8File(f.files[0])
		if err != nil {
			return err
		}
		f.raw = value
	} else if len(f.direct) > 0 {
		f.raw = f.direct[0]
	}
	if !utf8.ValidString(f.raw) {
		return errors.New(i18n.T("api.invalid_request"))
	}
	return nil
}

func previewFlags(cmd *cobra.Command) {
	cmd.Flags().Bool("preview", false, "show the normalized request and digest without submitting")
	cmd.Flags().StringArray("expect-digest", nil, "submit only if the preview digest still matches")
}

// review runs after resolving the target, before generating a submission ID.
// The digest binds supplied fields, including empty ones, and the actual
// entity and list versions. A changed file or list requires a new preview.
func review(cmd *cobra.Command, b apiclient.BoundTarget, inputs ...*textInput) (bool, error) {
	preview, _ := cmd.Flags().GetBool("preview")
	expected, _ := cmd.Flags().GetStringArray("expect-digest")
	file := slices.ContainsFunc(inputs, func(i *textInput) bool { return len(i.files) > 0 })
	if !file && !preview && len(expected) == 0 {
		return true, nil
	}
	digest, err := b.Digest()
	if err != nil {
		return false, err
	}
	if len(expected) > 1 || len(expected) == 1 && (preview || expected[0] != digest) {
		return false, errors.New(i18n.T("input.digest"))
	}
	if len(expected) > 0 {
		return true, nil
	}
	w := cmd.OutOrStdout()
	fmt.Fprintln(w, i18n.T("input.preview", digest))
	if b.ID != "" {
		fmt.Fprintln(w, i18n.T("input.target", b.ID))
	}
	if name, ok := b.Fields["new_list"].(string); ok {
		fmt.Fprintln(w, i18n.T("input.create", strconv.Quote(name)))
	} else if id, ok := b.Fields["list_id"].(string); ok && id != "" {
		fmt.Fprintln(w, i18n.T("input.target", id))
	} else if b.Selection == "default" {
		fmt.Fprintln(w, i18n.T("input.target", "Inbox"))
	}
	for _, i := range inputs {
		if i.supplied() {
			fmt.Fprintf(w, "%s  %s\n", i.key, apiclient.PreviewText(i.raw, i.key != "notes"))
		}
	}
	for _, key := range []string{"due", "priority", "done"} {
		if value, ok := b.Fields[key]; ok {
			fmt.Fprintf(w, "%s  %v\n", key, value)
		}
	}
	if preview {
		return false, nil
	}
	fmt.Fprint(w, i18n.T("input.confirm"))
	reply, _ := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
	if !strings.EqualFold(strings.TrimSpace(reply), "y") {
		return false, errors.New(i18n.T("input.cancel"))
	}
	return true, nil
}

func bindList(b *apiclient.BoundTarget, target apiclient.ListTarget, ref string) {
	switch {
	case target.NewName != "":
		b.Selection = "new"
	case ref == "":
		b.Selection = "default"
	case target.ID == strings.TrimSpace(ref):
		b.Selection = "id"
	default:
		b.Selection = "name"
		b.Fields["selection"] = "name"
	}
	if ref == "" && b.Kind == model.KindTodoCreate {
		if target.Version != "" {
			b.Fields["list_version"] = target.Version
		}
		return
	}
	target.Bind(b.Fields)
}

func assignmentLabel(t *model.Entity) string {
	switch t.Assignment {
	case "deleted":
		return i18n.T("input.deleted")
	case "missing":
		return i18n.T("input.missingList")
	case "empty":
		return i18n.T("input.empty")
	}
	return ""
}

func safeText(s string) string {
	// Keep terminal control sequences and line breaks inert, including
	// those introduced through files or by a remote writer.
	q := strconv.Quote(s)
	return q[1 : len(q)-1]
}
