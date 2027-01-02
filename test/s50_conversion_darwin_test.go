//go:build s50 && arm64

package e2e_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"tsdo/internal/core"
	"tsdo/internal/persist"
	"tsdo/internal/proc"
)

// Restrict only the selected candidate command. A failed operation must leave
// the expected records on disk, regardless of what the CLI reported.
func (r *s50Replica) interruptConversion(t *testing.T, lang, op, name string, kill bool, args ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	rule := "(deny file-write-" + op + " (literal " + strconv.Quote(filepath.Join(r.dir, name)) + ")"
	if kill {
		rule += " (with send-signal SIGKILL)"
	}
	flags := []string{"--state-dir", r.dir, "--local-port", r.port, "--lang", lang}
	cmd := r.sandboxWithRules(ctx, true, rule+")", r.exe, append(flags, args...)...)
	cmd.Stdin = strings.NewReader("yes\n")
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	s50Require(t, ctx.Err() == nil && errors.As(err, &exit), "conversion fault not reached: "+name)
	if kill {
		s50Require(t, exit.ProcessState.Sys().(syscall.WaitStatus).Signal() == syscall.SIGKILL, "expected conversion process termination")
		return
	}
	msg := "Cannot verify format conversion"
	if lang == "zh" {
		msg = "无法核验格式转换"
	}
	s50Require(t, exit.ExitCode() == 1 && bytes.Contains(out, []byte(msg)), "wrong conversion failure")
}

// Compare names, physical identities and complete bytes. The server lease
// and other runtime files are deliberately outside this snapshot.
func (r *s50Replica) conversionFiles(t *testing.T) map[string]string {
	t.Helper()
	files := map[string]string{}
	for _, name := range []string{"state.json", "ops", "upgrade", "conversion.first", "maintenance"} {
		base := filepath.Join(r.dir, name)
		if _, err := os.Lstat(base); os.IsNotExist(err) {
			continue
		}
		err := filepath.WalkDir(base, func(path string, entry os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			id, err := persist.Identity(path)
			if err != nil {
				return err
			}
			files[path] = id
			if !entry.IsDir() {
				files[path] += "\x00" + string(s50Read(t, path))
			}
			return nil
		})
		s50Require(t, err == nil, "inspect conversion evidence")
	}
	return files
}

func (r *s50Replica) checkConversionDiagnostics(t *testing.T, lang string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cmd := r.sandbox(ctx, true, r.exe, "doctor", "--state-dir", r.dir, "--local-port", r.port, "--lang", lang)
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	s50Require(t, errors.As(err, &exit) && exit.ExitCode() == 2, "wrong offline diagnostic status")
	phase, err := core.FormatStatus(r.dir)
	label := "Format conversion phase "
	if lang == "zh" {
		label = "格式转换阶段 "
	}
	info := r.cli(t, lang, "", true, "info")
	for _, result := range []struct{ command, text string }{{"doctor", string(out)}, {"info", info}} {
		s50Require(t, strings.Count(result.text, "upgrade-format") == 1 && strings.Contains(result.text, "upgrade-format --resume"), result.command+" gave wrong conversion advice")
		if err != nil {
			s50Require(t, !strings.Contains(result.text, label), result.command+" trusted a damaged phase")
		} else {
			s50Require(t, phase != "" && strings.Contains(result.text, label+phase), result.command+" missing offline conversion phase")
		}
	}
}

func (r *s50Replica) checkProtectedConversion(t *testing.T, lang string) {
	t.Helper()
	before := r.conversionFiles(t)
	r.checkConversionDiagnostics(t, lang)
	r.start(t, false)
	h, err := r.client.GetHealth()
	s50Require(t, err == nil && h.Protection == "conversion" && h.Net.State == "offline", "startup lost conversion protection")
	s, err := r.client.Snapshot()
	s50Require(t, err == nil && len(s.Todos) == 4, "cannot inspect old history")
	_, err = r.client.CreateGroup()
	s50Require(t, err != nil, "group creation during conversion")
	r.cli(t, lang, "", false, "add", "blocked", "--list", r.side)
	r.stop(t, false)
	out := r.cli(t, lang, "yes\n", false, "upgrade-format")
	s50Require(t, !strings.Contains(out, "[y/N]") && strings.Contains(out, "upgrade-format --resume"), "offered another conversion")
	s50Require(t, reflect.DeepEqual(before, r.conversionFiles(t)), "ordinary startup or fresh upgrade changed evidence")
}

func (r *s50Replica) checkStopped(t *testing.T) {
	t.Helper()
	bound, err := proc.Probe(t.Context(), r.dir, "http://127.0.0.1:"+r.port)
	s50Require(t, err == nil && bound == "", "service restarted or lease held")
}

// Walk all six resumable combinations on one original replica. Repeated
// destinations (phase.json) are reached from different prior checkpoints.
func TestS50LegacyConversion(t *testing.T) {
	for _, lang := range []string{"en", "zh"} {
		t.Run(lang, func(t *testing.T) {
			r, other := s50LegacyReplicas(t)
			r.interruptConversion(t, lang, "create", "upgrade", false, "upgrade-format")
			r.checkOriginal(t, 1, false)
			status, err := core.FormatStatus(r.dir)
			s50Require(t, err == nil && status == "", "partial preparation published")
			r.cli(t, lang, "", false, "upgrade-format", "--resume")
			var first core.FormatReview
			var auth, head []byte
			for i, step := range []struct {
				op, name, phase         string
				format                  int
				witness, complete, kill bool
			}{
				{op: "unlink", name: "upgrade/phase.json", phase: "prepared", format: 1},
				{op: "create", name: "conversion.first", phase: "sealed", format: 1},
				{op: "unlink", name: "state.json", phase: "sealed", format: 1, witness: true, kill: true},
				{op: "unlink", name: "upgrade/phase.json", phase: "sealed", format: 2, witness: true},
				{op: "create", name: "upgrade/complete.json", phase: "identity-switched", format: 2, witness: true},
				{op: "unlink", name: "upgrade/phase.json", phase: "identity-switched", format: 2, witness: true, complete: true},
			} {
				t.Logf("checkpoint %d: %s format=%d complete=%t", i, step.phase, step.format, step.complete)
				args := []string{"upgrade-format"}
				if i > 0 {
					args = append(args, "--resume")
				}
				r.interruptConversion(t, lang, step.op, step.name, step.kill, args...)
				r.checkStopped(t)
				r.checkOriginal(t, step.format, false)
				review, err := core.ReviewFormat(r.dir, true)
				s50Require(t, err == nil && review.Phase == step.phase && review.Switched == (step.format == 2) && review.Complete == step.complete, "unexpected conversion checkpoint")
				_, err = os.Lstat(filepath.Join(r.dir, "conversion.first"))
				s50Require(t, step.witness && err == nil || !step.witness && os.IsNotExist(err), "wrong witness boundary")
				read := func(name string) []byte { return s50Read(t, filepath.Join(r.dir, "upgrade", name)) }
				if i == 0 {
					first, auth, head = review, read("authorization.json"), read("submissions.head")
					s50Require(t, first.ID != "" && first.Generation != "" && first.Boundary() == 3 && len(first.History.Sources) == 2 && first.History.Sources[other.legacy.NodeID].Seq == 3, "initial authorization")
				}
				s50Require(t, bytes.Equal(auth, read("authorization.json")) && bytes.Equal(head, read("submissions.head")) && len(read("submissions.jsonl")) == 0 &&
					review.Head == first.Head && review.Generation == first.Generation && review.ID == first.ID && review.Boundary() == first.Boundary(), "lost original authorization")
				r.checkProtectedConversion(t, lang)
			}
			witness := s50Read(t, filepath.Join(r.dir, "conversion.first"))
			complete := s50Read(t, filepath.Join(r.dir, "upgrade", "complete.json"))
			s50Require(t, bytes.Equal(witness, complete), "completion differs from pre-switch witness")
			r.cli(t, lang, "", true, "upgrade-format", "--resume")
			r.checkStopped(t)
			last, err := core.ReviewFormat(r.dir, true)
			s50Require(t, err == nil && last.Phase == "active" && last.ID == first.ID && last.Generation == first.Generation && last.Head == first.Head && last.Boundary() == 3, "activated a different task")
			s50Require(t, bytes.Equal(complete, s50Read(t, filepath.Join(r.dir, "upgrade", "complete.json"))), "replaced completion")
			r.checkOriginal(t, 2, false)
			r.start(t, false)
			r.cli(t, lang, "", true, "add", "after-resume", "--list", r.side)
			before := r.conversionFiles(t)
			out := r.cli(t, lang, "", true, "upgrade-format", "--resume")
			h, err := r.client.GetHealth()
			s50Require(t, err == nil && h.Protection == "" && strings.Contains(out, "active"), "active resume disrupted service")
			r.stop(t, false)
			s50Require(t, reflect.DeepEqual(before, r.conversionFiles(t)), "active resume rewrote evidence")
			c, err := core.Open(r.dir)
			s50Require(t, err == nil && c.Scope().Generation == first.Generation && c.Vector()[r.legacy.NodeID] == 4 && c.Vector()[other.legacy.NodeID] == 3, "wrong post-resume generation or history")
			history, err := c.History()
			s50Require(t, err == nil && len(history) == 1 && history[0].Completed() == 1, "wrong first post-conversion receipt")
			r.checkOriginal(t, 2, true)
		})
	}
}

// These additions simulate a stray old writer on the disposable old identity.
// In particular, no real device, pairing or upgrade permission is involved.
func (r *s50Replica) changeHistory(t *testing.T, kind string) {
	t.Helper()
	switch kind {
	case "local", "remote", "new":
		old := filepath.Join(os.Getenv("TSDO_S50_LEGACY"), "driver")
		cmd := r.sandbox(t.Context(), false, old, "extend-"+kind)
		s50Require(t, cmd.Run() == nil, "old history extension: "+kind)
	case "duplicate", "rewrite", "replace":
		path := filepath.Join(r.dir, "ops", r.legacy.NodeID+".jsonl")
		raw := s50Read(t, path)
		switch kind {
		case "duplicate":
			line, _, ok := bytes.Cut(raw, []byte{'\n'})
			s50Require(t, ok, "missing old row")
			f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
			s50Require(t, err == nil, "open duplicate fixture")
			_, err = f.Write(raw[:len(line)+1])
			s50Require(t, f.Close() == nil && err == nil, "append identical row")
		case "rewrite":
			s50Require(t, os.WriteFile(path, append([]byte{' '}, raw...), 0600) == nil, "rewrite old row")
		case "replace":
			s50Require(t, os.Rename(path, filepath.Join(r.root, "saved")) == nil && os.WriteFile(path, raw, 0600) == nil, "replace history file")
		}
	default:
		t.Fatal("unknown history fixture")
	}
}

func TestS50LegacyConversionAdjustment(t *testing.T) {
	for _, lang := range []string{"en", "zh"} {
		t.Run(lang, func(t *testing.T) {
			r, remote := s50LegacyReplicas(t)
			r.interruptConversion(t, lang, "unlink", "upgrade/phase.json", false, "upgrade-format")
			first, err := core.ReviewFormat(r.dir, true)
			s50Require(t, err == nil && first.Phase == "prepared", "not prepared")
			authPath := filepath.Join(r.dir, "upgrade", "authorization.json")
			auth := s50Read(t, authPath)
			r.changeHistory(t, "remote")
			r.cli(t, lang, "yes\n", false, "maintenance", "accept-history")
			r.cli(t, lang, "yes\n", true, "maintenance", "enter")
			sel, err := proc.Select(t.Context(), r.dir, "http://127.0.0.1:"+r.port)
			s50Require(t, err == nil && sel.Phase == "active" && sel.MaintenanceID != "", "missing maintenance authority")
			r.confirmUpgrade(t, lang, false, func() {
				r.changeHistory(t, "new")
			}, "maintenance", "accept-history")
			prev := first
			for i, step := range []struct {
				appendKind string
				cut        uint64
				duplicates int
			}{
				{"", 3, 0}, // Both remote additions are already on disk.
				{"duplicate", 3, 1},
				{"local", 4, 1},
			} {
				if step.appendKind != "" {
					r.changeHistory(t, step.appendKind)
				}
				before := r.conversionFiles(t)
				r.cli(t, lang, "", false, "upgrade-format", "--resume")
				r.cli(t, lang, "no\n", false, "maintenance", "accept-history")
				r.interruptConversion(t, lang, "unlink", "upgrade/phase.json", false, "maintenance", "accept-history")
				s50Require(t, reflect.DeepEqual(before, r.conversionFiles(t)), "changed history accepted without durable consent")
				a, err := core.ReviewAdjustment(r.dir)
				s50Require(t, err == nil && a.Previous.Head == prev.Head, "stale or failed approval took effect")
				out := r.cli(t, lang, "yes\n", true, "maintenance", "accept-history")
				next, err := core.ReviewFormat(r.dir, true)
				s50Require(t, err == nil && next.Phase == "prepared" && !next.Switched && !next.Complete && next.ID == first.ID && next.Generation == first.Generation &&
					bytes.Equal(auth, s50Read(t, authPath)) && len(next.Changes) == i+1 && reflect.DeepEqual(a.Current, next.History), "wrong adjusted history")
				change := next.Changes[i]
				s50Require(t, change.Maintenance == sel.MaintenanceID && change.Conversion == first.ID && change.Previous == prev.Head &&
					len(next.History.Sources) == 3 && next.History.Sources[remote.legacy.NodeID].Seq == 4, "adjustment lost task or source binding")
				local := next.History.Sources[r.legacy.NodeID]
				s50Require(t, next.Boundary() == step.cut && local.Duplicates == step.duplicates && strings.Contains(out, "upgrade-format --resume"), "wrong boundary or continuation")
				cut := strconv.FormatUint(step.cut, 10)
				notice, duplicate := "changes from 3 to "+cut, "duplicates 1"
				if lang == "zh" {
					notice, duplicate = "分界从 3 调整至 "+cut, "重复 1"
				}
				s50Require(t, strings.Contains(out, notice), "wrong boundary in consent")
				if step.appendKind == "duplicate" {
					s50Require(t, strings.Contains(out, duplicate), "unreported duplicate")
				}
				r.cli(t, lang, "yes\n", false, "maintenance", "accept-history")
				r.cli(t, lang, "", false, "maintenance", "exit")
				prev = next
			}
			r.interruptConversion(t, lang, "unlink", "state.json", false, "upgrade-format", "--resume")
			sealed, err := core.ReviewFormat(r.dir, true)
			s50Require(t, err == nil && sealed.Phase == "sealed" && !sealed.Switched && sealed.Head == prev.Head, "adjustments lost at seal")
			r.cli(t, lang, "", true, "upgrade-format", "--resume")
			last, err := core.ReviewFormat(r.dir, true)
			s50Require(t, err == nil && last.Phase == "active" && last.ID == first.ID && last.Generation == first.Generation && last.Boundary() == 4 &&
				last.Head == prev.Head && reflect.DeepEqual(last.Changes, prev.Changes) && bytes.Equal(auth, s50Read(t, authPath)), "lost adjustment chain")
			phase, err := proc.MaintenanceStatus(r.dir)
			s50Require(t, err == nil && phase == "active", "conversion cleared maintenance")
			r.checkStopped(t)
			r.cli(t, lang, "", true, "maintenance", "exit")
			r.checkStopped(t)
			r.checkOriginal(t, 2, true)
			r.start(t, false)
			g, err := r.client.GetGroup()
			s50Require(t, err == nil && len(g.Members) == 0 && g.ID == "", "accepted history granted membership")
			r.cli(t, lang, "", true, "add", "after-adjustment", "--list", r.side)
			r.stop(t, false)
			c, err := core.Open(r.dir)
			s50Require(t, err == nil && c.Scope().Generation == first.Generation && len(c.Vector()) == 3 && c.Vector()[r.legacy.NodeID] == 5 && c.Vector()[remote.legacy.NodeID] == 4, "wrong history after adjusted boundary")
			history, err := c.History()
			s50Require(t, err == nil && len(history) == 1 && history[0].Completed() == 1, "extra or missing post-adjustment receipt")
		})
	}
}

func (r *s50Replica) rejectConversionChanges(t *testing.T, lang string) {
	t.Helper()
	r.checkProtectedConversion(t, lang)
	r.cli(t, lang, "yes\n", true, "maintenance", "enter")
	before := r.conversionFiles(t)
	for _, args := range [][]string{
		{"upgrade-format"}, {"upgrade-format", "--resume"},
		{"maintenance", "accept-history"}, {"maintenance", "reset-submissions"},
		{"maintenance", "recover-submissions"}, {"maintenance", "exit"},
	} {
		out := r.cli(t, lang, "yes\n", false, args...)
		s50Require(t, !strings.Contains(out, "[y/N]"), "invalid evidence offered for confirmation: "+args[0])
		s50Require(t, reflect.DeepEqual(before, r.conversionFiles(t)), "altered conversion evidence: "+args[0])
	}
	r.checkStopped(t)
}

// Valid legacy appends still cannot enlarge a sealed conversion, even
// while the old identity remains in place and there are no control rows.
func TestS50LegacyConversionSealed(t *testing.T) {
	for _, lang := range []string{"en", "zh"} {
		for _, position := range []string{"before-witness", "after-witness"} {
			for _, kind := range []string{"local", "remote", "new", "duplicate", "rewrite", "replace"} {
				t.Run(lang+"/"+position+"/"+kind, func(t *testing.T) {
					r, _ := s50LegacyReplicas(t)
					if position == "before-witness" {
						r.interruptConversion(t, lang, "create", "conversion.first", false, "upgrade-format")
					} else {
						r.interruptConversion(t, lang, "unlink", "state.json", false, "upgrade-format")
					}
					before, err := core.ReviewFormat(r.dir, true)
					s50Require(t, err == nil && before.Phase == "sealed" && !before.Switched && before.Boundary() == 3, "wrong sealed fixture")
					_, err = os.Lstat(filepath.Join(r.dir, "conversion.first"))
					s50Require(t, (position == "before-witness" && os.IsNotExist(err)) || (position == "after-witness" && err == nil), "wrong sealed witness")
					r.changeHistory(t, kind)
					phase, err := core.FormatStatus(r.dir)
					s50Require(t, err == nil && phase == "sealed", "fixture changed the conversion")
					_, err = core.ReviewFormat(r.dir, true)
					s50Require(t, err != nil, "resumed changed history")
					r.rejectConversionChanges(t, lang)
				})
			}
		}
	}
}

// After the identity move even a duplicate that changes neither the vector
// nor the logical prefix is a change. A completion record alone cannot
// authorize startup or turn a changed file into normal post-upgrade growth.
func TestS50LegacyConversionSwitched(t *testing.T) {
	for _, lang := range []string{"en", "zh"} {
		for _, stage := range []string{"sealed", "identity-switched", "completed"} {
			t.Run(lang+"/"+stage, func(t *testing.T) {
				r, _ := s50LegacyReplicas(t)
				if stage == "sealed" {
					r.interruptConversion(t, lang, "unlink", "state.json", false, "upgrade-format")
				} else {
					r.interruptConversion(t, lang, "create", "upgrade/complete.json", false, "upgrade-format")
				}
				if stage != "identity-switched" {
					r.interruptConversion(t, lang, "unlink", "upgrade/phase.json", false, "upgrade-format", "--resume")
				}
				review, err := core.ReviewFormat(r.dir, true)
				want := stage
				if stage == "completed" {
					want = "identity-switched"
				}
				s50Require(t, err == nil && review.Switched && review.Phase == want && review.Complete == (stage == "completed"), "wrong switched fixture")
				r.changeHistory(t, "duplicate")
				r.rejectConversionChanges(t, lang)
			})
		}
	}
}

// Keep the exact displaced file outside the replica. Recovery is tested by
// moving that original back under maintenance, never by generating a grant.
func TestS50LegacyConversionLoss(t *testing.T) {
	for _, lang := range []string{"en", "zh"} {
		for _, fault := range []struct{ file, damage string }{
			{"state.json", "replace"},
			{"upgrade/next.json", "replace"},
			{"upgrade/authorization.json", "torn"},
			{"upgrade/authorization.json", "foreign"},
			{"upgrade/phase.json", "missing"},
			{"upgrade/submissions.head", "torn"},
			{"upgrade/submissions.jsonl", "missing"},
			{"conversion.first", "missing"},
			{"upgrade/complete.json", "torn"},
		} {
			t.Run(lang+"/"+fault.file+"/"+fault.damage, func(t *testing.T) {
				r, other := s50LegacyReplicas(t)
				switch fault.file {
				case "conversion.first", "upgrade/complete.json":
					r.interruptConversion(t, lang, "create", "upgrade/complete.json", false, "upgrade-format")
					if fault.file == "upgrade/complete.json" {
						r.interruptConversion(t, lang, "unlink", "upgrade/phase.json", false, "upgrade-format", "--resume")
					}
				default:
					r.interruptConversion(t, lang, "unlink", "upgrade/phase.json", false, "upgrade-format")
				}
				first, err := core.ReviewFormat(r.dir, true)
				s50Require(t, err == nil && first.Phase != "active", "invalid original fixture")
				path := filepath.Join(r.dir, fault.file)
				original := filepath.Join(r.root, "original")
				s50Require(t, os.Rename(path, original) == nil, "preserve original file")
				if fault.damage != "missing" {
					raw := s50Read(t, original)
					switch fault.damage {
					case "torn":
						raw = raw[:len(raw)/2]
					case "foreign":
						other.interruptConversion(t, lang, "unlink", "upgrade/phase.json", false, "upgrade-format")
						raw = s50Read(t, filepath.Join(other.dir, fault.file))
					}
					s50Require(t, os.WriteFile(path, raw, 0600) == nil, "insert damaged file")
				}
				r.rejectConversionChanges(t, lang)
				if fault.damage != "missing" {
					s50Require(t, os.Rename(path, filepath.Join(r.root, "rejected")) == nil, "preserve rejected file")
				}
				s50Require(t, os.Rename(original, path) == nil, "restore exact original")
				restored, err := core.ReviewFormat(r.dir, true)
				s50Require(t, err == nil && reflect.DeepEqual(restored, first), "original task not restored")
				r.cli(t, lang, "", true, "upgrade-format", "--resume")
				r.cli(t, lang, "", true, "maintenance", "exit")
				r.checkStopped(t)
				last, err := core.ReviewFormat(r.dir, true)
				s50Require(t, err == nil && last.Phase == "active" && last.ID == first.ID && last.Generation == first.Generation && last.Head == first.Head && last.Boundary() == 3, "recovery changed original task")
				r.checkOriginal(t, 2, false)
			})
		}
	}
}

// All files in these impossible combinations came from one candidate task.
// Stage a conflicting subset on its original volume, without inventing a
// checksum, conversion ID, completion or either physical identity.
func TestS50LegacyConversionContradictions(t *testing.T) {
	for _, lang := range []string{"en", "zh"} {
		for _, tc := range []struct {
			phase    string
			format   int
			complete bool
		}{
			{"prepared", 1, true},
			{"prepared", 2, false},
			{"prepared", 2, true},
			{"sealed", 1, true},
			{"sealed", 2, true},
			{"identity-switched", 1, false},
			{"identity-switched", 1, true},
			{"active", 1, false},
			{"active", 1, true},
			{"active", 2, false},
		} {
			name := lang + "/" + tc.phase + "/format-" + strconv.Itoa(tc.format) + "/complete-" + strconv.FormatBool(tc.complete)
			t.Run(name, func(t *testing.T) {
				r, _ := s50LegacyReplicas(t)
				state := filepath.Join(r.dir, "state.json")
				phase := filepath.Join(r.dir, "upgrade", "phase.json")
				savedState := filepath.Join(r.root, "legacy-state")
				savedPhase := filepath.Join(r.root, "earlier-phase")
				if tc.format == 1 {
					s50Require(t, os.Link(state, savedState) == nil, "retain legacy identity")
				}
				// Keep the requested phase before a subsequent resume replaces it.
				switch tc.phase {
				case "prepared":
					r.interruptConversion(t, lang, "unlink", "upgrade/phase.json", false, "upgrade-format")
				case "sealed":
					r.interruptConversion(t, lang, "unlink", "state.json", false, "upgrade-format")
				case "identity-switched":
					r.interruptConversion(t, lang, "create", "upgrade/complete.json", false, "upgrade-format")
				case "active":
					r.cli(t, lang, "yes\n", true, "upgrade-format")
				}
				first, err := core.ReviewFormat(r.dir, true)
				s50Require(t, err == nil && first.Phase == tc.phase, "missing original checkpoint")
				if tc.phase != "active" {
					s50Require(t, os.Link(phase, savedPhase) == nil, "retain phase")
					r.cli(t, lang, "", true, "upgrade-format", "--resume")
				}
				last, err := core.ReviewFormat(r.dir, true)
				s50Require(t, err == nil && last.Phase == "active" && first.Head == last.Head && first.Generation == last.Generation, "inconsistent fixture")
				move := func(from, to string) {
					t.Helper()
					s50Require(t, os.Rename(from, to) == nil, "stage conflicting checkpoint")
				}
				if tc.phase != "active" {
					move(savedPhase, phase)
				}
				if tc.format == 1 {
					move(state, filepath.Join(r.dir, "upgrade", "next.json"))
					move(savedState, state)
					move(filepath.Join(r.dir, "conversion.first"), filepath.Join(r.root, "witness"))
				}
				if !tc.complete {
					move(filepath.Join(r.dir, "upgrade", "complete.json"), filepath.Join(r.root, "completion"))
				}
				r.checkOriginal(t, tc.format, false)
				_, err = core.FormatStatus(r.dir)
				s50Require(t, errors.Is(err, core.ErrConversion), "contradictory checkpoint trusted")
				r.rejectConversionChanges(t, lang)
			})
		}
	}
}
