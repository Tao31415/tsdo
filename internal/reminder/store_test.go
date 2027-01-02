package reminder

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"tsdo/internal/control"
)

func fixture(t *testing.T) (Store, Binding) {
	t.Helper()
	return Store{Dir: filepath.Join(t.TempDir(), "reminders"), ReplicaDir: t.TempDir()}, Binding{Scope: control.Scope{Replica: strings.Repeat("1", 64), Generation: strings.Repeat("2", 32)}, ID: strings.Repeat("3", 32), Digest: strings.Repeat("4", 64)}
}

func TestTwoWindows(t *testing.T) {
	s, key := fixture(t)
	other := s
	retry, err := s.Prepare(key, "retry", 1)
	if err != nil {
		t.Fatal("cannot prepare")
	}
	sent, err := s.Mark(retry)
	if err != nil || sent.Attempt.Phase != "maybe_sent" {
		t.Fatal("send not marked")
	}
	if other.Forget(retry) == nil {
		t.Fatal("stale cleanup succeeded")
	}
	old := control.Record{ID: key.ID, Digest: key.Digest, Replica: key.Replica, Generation: key.Generation, State: control.StateNotExecuted, Version: 1}
	if err = s.Observe(sent, old); err != nil {
		t.Fatal("late observation failed")
	}
	pending, err := other.List()
	if err != nil || len(pending) != 1 {
		t.Fatal("same-version reply cleared a retry")
	}
	end, err := other.Prepare(key, "end", 1)
	if err != nil {
		t.Fatal("end blocked")
	}
	end, err = other.Mark(end)
	if err != nil || end.Attempt == nil || end.End == nil {
		t.Fatal("lost independent execution")
	}
	old.Version = 2
	if err = s.Observe(sent, old); err != nil {
		t.Fatal("stale acknowledgement")
	}
	if err = s.Observe(end, old); err != nil {
		t.Fatal("new clock refusal")
	}
	pending, _ = other.List()
	if len(pending) != 1 || pending[0].End == nil {
		t.Fatal("lost pending end")
	}
	if _, err = s.Prepare(key, "retry", 2); err == nil {
		t.Fatal("retry overtook pending end")
	}
	old.State = control.StateEnded
	old.Version = 3
	old.Generation = strings.Repeat("5", 32)
	if err = s.Observe(end, old); err == nil {
		t.Fatal("old generation accepted")
	}
	pending, _ = other.List()
	if len(pending) != 1 {
		t.Fatal("old generation cleared reminder")
	}
	old.Generation = key.Generation
	if err = other.Observe(pending[0], old); err != nil {
		t.Fatal("verified end not accepted")
	}
	_ = s.Observe(sent, old)
	pending, _ = other.List()
	if len(pending) != 0 {
		t.Fatal("late response recreated a record")
	}
}

func TestCleanBeforeMarkAndIsolation(t *testing.T) {
	s, key := fixture(t)
	if pending, err := s.List(); err != nil || len(pending) != 0 {
		t.Fatal("offline read")
	}
	if _, err := os.Stat(s.Dir); !os.IsNotExist(err) {
		t.Fatal("offline read created directory")
	}
	first, err := s.Prepare(key, "send", 0)
	if err != nil || s.Forget(first) != nil {
		t.Fatal("initial cleanup")
	}
	if _, err := s.Mark(first); err == nil {
		t.Fatal("sender ignored cleanup")
	}
	for _, dir := range []string{s.ReplicaDir, filepath.Join(s.ReplicaDir, "child"), filepath.Dir(s.ReplicaDir)} {
		bad := s
		bad.Dir = dir
		if _, err := bad.Prepare(key, "send", 0); err == nil {
			t.Fatal("accepted nested store")
		}
	}
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			b := key
			b.ID = strings.Repeat(string(rune('0'+i)), 32)
			if _, err := s.Prepare(b, "send", 0); err != nil {
				t.Error("shared store lost update")
			}
		})
	}
	wg.Wait()
	got, err := s.List()
	if err != nil || len(got) != 8 {
		t.Fatal("missing actions")
	}
}

func TestSubmissionMutedEndIgnoresOlderObservation(t *testing.T) {
	s, b := fixture(t)
	x, err := s.Prepare(b, "retry", 2)
	if err != nil {
		t.Fatal("prepare")
	}
	sent, err := s.Mark(x)
	if err != nil {
		t.Fatal("mark")
	}
	end, err := s.Prepare(b, "end", 2)
	if err != nil {
		t.Fatal("end")
	}
	end, err = s.Mark(end)
	if err != nil || s.Mute(end, true) != nil {
		t.Fatal("mute")
	}
	r := control.Record{ID: b.ID, Replica: b.Replica, Generation: b.Generation, Digest: b.Digest, Version: 3, State: control.StateCompleted}
	if s.Observe(sent, r) != nil {
		t.Fatal("stale observer")
	}
	r.State = control.StateNotExecuted
	if s.Observe(end, r) != nil {
		t.Fatal("late refusal")
	}
	got, err := s.List()
	if err != nil || len(got) != 1 || !got[0].Muted || !got[0].same(end) {
		t.Fatal("changed muted end")
	}
	if s.Mute(got[0], false) != nil {
		t.Fatal("unmute")
	}
	r.State = control.StateEnded
	r.Version++
	if s.Observe(end, r) != nil {
		t.Fatal("end not observed")
	}
	if got, err := s.List(); err != nil || len(got) != 0 {
		t.Fatal("verified terminal reminder remains")
	}
}

func TestSubmissionRemovalBarrier(t *testing.T) {
	s, b := fixture(t)
	x, err := s.Prepare(b, "send", 0)
	if err != nil || os.Mkdir(filepath.Join(s.ReplicaDir, "remove.lock"), 0700) != nil {
		t.Fatal("prepare")
	}
	if _, err := s.Mark(x); err == nil {
		t.Fatal("sent during removal")
	}
	if _, err := s.Prepare(b, "end", 0); err == nil {
		t.Fatal("new action during removal")
	}
	if err := s.Mute(x, true); err != nil {
		t.Fatal("lost offline controls")
	}
	if os.Rename(s.ReplicaDir, filepath.Join(t.TempDir(), "detached")) != nil {
		t.Fatal("detach")
	}
	if _, err := s.Mark(x); err == nil {
		t.Fatal("sent after removal")
	}
}

func TestSubmissionEndRequiresDisplayedReminder(t *testing.T) {
	s, b := fixture(t)
	shown, err := s.Prepare(b, "send", 0)
	if err != nil || s.Forget(shown) != nil {
		t.Fatal("fixture")
	}
	if _, err = s.PrepareEnd(shown); err != ErrChanged {
		t.Fatal("cleared reminder recreated")
	}
	fresh, err := s.Prepare(b, "send", 0)
	if err != nil {
		t.Fatal("new reminder")
	}
	if _, err = s.PrepareEnd(shown); err != ErrChanged {
		t.Fatal("another action inherited confirmation")
	}
	sent, err := s.Mark(fresh)
	if err != nil {
		t.Fatal("mark")
	}
	if _, err = s.PrepareEnd(fresh); err != ErrChanged {
		t.Fatal("stage changed during confirmation")
	}
	if s.Mute(sent, true) != nil {
		t.Fatal("mute")
	}
	end, err := s.PrepareEnd(sent)
	if err != nil || !end.Muted || end.Attempt == nil || end.End == nil {
		t.Fatal("end lost current mute or attempt")
	}
	if _, err = s.PrepareEnd(sent); err != ErrChanged {
		t.Fatal("another end inherited confirmation")
	}
	if _, err = s.Mark(end); err != nil {
		t.Fatal("new end could not be sent")
	}
}
