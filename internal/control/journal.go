package control

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"tsdo/internal/persist"
)

const (
	logName    = "submissions.jsonl"
	headName   = "submissions.head"
	intentName = "submissions.pending"
	firstName  = "submissions.first"
)

// A separate durable head detects tail deletion and reordering even when
// each individual submission would still have contiguous versions.
type checkpoint struct {
	Sequence Version `json:"sequence"`
	Digest   string  `json:"digest"`
	First    string  `json:"first,omitempty"`
}

type intent struct {
	Local  *BusinessPosition `json:"local,omitempty"`
	Before checkpoint        `json:"before"`
	Event  entry             `json:"event"`
	After  checkpoint        `json:"after"`
}

type journal struct {
	position                     func() (BusinessPosition, error)
	dir                          string
	dirInfo                      os.FileInfo
	fsync                        bool
	failed                       bool
	head                         checkpoint
	firstDigest                  string
	headInfo, logInfo, firstInfo os.FileInfo
}

func (j *journal) Path() string { return filepath.Join(j.dir, logName) }

func (c checkpoint) next(line []byte) checkpoint {
	h := sha256.New()
	h.Write([]byte(c.Digest))
	h.Write(line)
	return checkpoint{Sequence: c.Sequence + 1, Digest: hex.EncodeToString(h.Sum(nil)), First: c.First}
}

func match(path string, prev os.FileInfo) bool {
	fi, err := os.Lstat(path)
	if prev == nil {
		return os.IsNotExist(err)
	}
	return err == nil && persist.Unchanged(prev, fi)
}

func (j *journal) unchanged() bool {
	fi, err := os.Lstat(j.dir)
	return !j.failed && err == nil && os.SameFile(j.dirInfo, fi) &&
		match(j.Path(), j.logInfo) && match(filepath.Join(j.dir, headName), j.headInfo) &&
		match(filepath.Join(j.dir, firstName), j.firstInfo)
}

func (j *journal) current() bool {
	return j.unchanged() && match(filepath.Join(j.dir, intentName), nil)
}

func (s *Store) replay() error {
	// A pending or damaged intent requires explicit maintenance. Startup
	// does not parse individual fields to guess a result or repair a log.
	if !match(filepath.Join(s.dir, intentName), nil) {
		return ErrProtected
	}
	raw, info, err := persist.ReadRegular(filepath.Join(s.dir, headName), 4096)
	if os.IsNotExist(err) && s.current() {
		return nil
	}
	var want checkpoint
	if err != nil || jsonv2.Unmarshal(raw, &want, jsonv2.RejectUnknownMembers(true)) != nil || want.Sequence == 0 && (want != (checkpoint{}) || !hasInitialization(s.dir)) {
		return ErrProtected
	}
	encoded, _ := json.Marshal(want)
	if !bytes.Equal(raw, encoded) {
		return ErrProtected
	}
	s.headInfo = info
	data, info, err := persist.ReadRegular(s.Path(), 0)
	if err != nil {
		return ErrProtected
	}
	s.logInfo = info
	for len(data) > 0 {
		line, rest, complete := bytes.Cut(data, []byte{'\n'})
		var e entry
		if !complete || jsonv2.Unmarshal(line, &e, jsonv2.RejectUnknownMembers(true)) != nil ||
			e.Sequence == 0 || e.Sequence != s.head.Sequence+1 {
			return fmt.Errorf("%w at control line %d", ErrProtected, s.head.Sequence+1)
		}
		canonical, err := json.Marshal(e)
		if err != nil || !bytes.Equal(canonical, line) {
			return ErrProtected
		}
		r, advance, err := s.transition(e)
		if err != nil || !advance || r.Version != e.Version {
			return ErrProtected
		}
		s.head = s.head.next(data[:len(line)+1])
		if s.head.Sequence == 1 {
			s.firstDigest = s.head.Digest
			// Earlier verified journals have no first-entry file. Leave
			// them untouched on read and bind it on the next real write.
			if want.First != "" {
				b, fi, err := persist.ReadRegular(filepath.Join(s.dir, firstName), 64)
				if err != nil || string(b) != s.firstDigest {
					return ErrProtected
				}
				s.head.First, s.firstInfo = s.firstDigest, fi
			}
		}
		s.publish(e, r)
		data = rest
	}
	if s.head != want || !s.current() {
		return ErrProtected
	}
	return nil
}

func (j *journal) append(e entry, write WriteReceipt) error {
	line, err := json.Marshal(e)
	if err != nil {
		return ErrInvalid
	}
	line = append(line, '\n')
	next := j.head.next(line)
	next.First = j.firstDigest
	if next.Sequence == 1 {
		next.First = next.Digest
	}
	pending := filepath.Join(j.dir, intentName)
	head := filepath.Join(j.dir, headName)
	proposal := intent{Before: j.head, Event: e, After: next}
	if write != nil && j.position != nil {
		position, err := j.position()
		if err != nil {
			return ErrProtected
		}
		proposal.Local = &position
	}
	payload, err := persist.Encode(proposal)
	if err != nil {
		return ErrInvalid
	}
	// Exclusive publication also serializes independent handles. After
	// acquiring it, recheck the exact log and head from which we started.
	if err := persist.Publish(pending, payload, false, j.fsync); err != nil {
		return errors.Join(ErrProtected, err)
	}
	if !j.unchanged() {
		// This handle lost the race before it touched the log.
		j.failed = true
		return errors.Join(ErrProtected, os.Remove(pending))
	}
	j.failed = true
	// The head itself is now pending. Loss of the create-only intent cannot
	// make an interrupted append look like a previously stable journal.
	if err := persist.Publish(head, payload, j.headInfo != nil, j.fsync); err != nil {
		return errors.Join(ErrProtected, err)
	}
	finish := func() error {
		// A refusal or end can be the only record on a replica. Keep an
		// independent, create-only witness so loss of both mutable files
		// cannot make that replica look unused. The intent protects this
		// publication too. Never infer a missing witness from a new head.
		first := filepath.Join(j.dir, firstName)
		if j.firstInfo == nil {
			if err := persist.Publish(first, []byte(next.First), false, j.fsync); err != nil {
				return errors.Join(ErrProtected, err)
			}
			b, fi, err := persist.ReadRegular(first, 64)
			if err != nil || string(b) != next.First {
				return ErrProtected
			}
			j.firstInfo, j.firstDigest = fi, next.First
		}
		// A business row stays private to the log until its matching
		// journal transition and checkpoint are durable and verified.

		info, err := persist.Append(j.Path(), j.logInfo, line, j.fsync)
		if err != nil {
			return errors.Join(ErrProtected, err)
		}
		encoded, err := json.Marshal(next)
		if err != nil {
			return ErrProtected
		}
		if err := persist.Publish(head, encoded, true, j.fsync); err != nil {
			return errors.Join(ErrProtected, err)
		}
		actual, hi, err := persist.ReadRegular(head, 4096)
		if err != nil || !bytes.Equal(actual, encoded) || !match(j.Path(), info) || !match(first, j.firstInfo) {
			return ErrProtected
		}
		if err := os.Remove(pending); err != nil {
			return errors.Join(ErrProtected, err)
		}
		if j.fsync {
			if err := persist.SyncDir(j.dir); err != nil {
				return errors.Join(ErrProtected, err)
			}
		}
		j.logInfo, j.headInfo, j.head = info, hi, next
		j.failed = false
		return nil

	}
	if write != nil {
		return write(line[:len(line)-1], finish)
	}
	return finish()
}

// Initialize creates a real empty journal inside a yet-unpublished
// conversion directory. Its absence can never mean "no submissions".
func Initialize(dir string) error {
	raw, err := json.Marshal(checkpoint{})
	if err != nil {
		return err
	}
	if err = persist.Publish(filepath.Join(dir, logName), nil, false, true); err != nil {
		return err
	}
	return persist.Publish(filepath.Join(dir, headName), raw, false, true)
}

func (s *Store) Empty() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.head.Sequence == 0 && s.current()
}

func (s *Store) Initialized() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.headInfo != nil && s.logInfo != nil && s.current()
}

func Absent(dir string) bool {
	for _, name := range []string{logName, headName, firstName, intentName} {
		if !match(filepath.Join(dir, name), nil) {
			return false
		}
	}
	return true
}

func hasInitialization(dir string) bool {
	fi, err := os.Lstat(filepath.Join(dir, "authorization.json"))
	return err == nil && fi.Mode().IsRegular()
}
