//go:build s50 && arm64

package e2e_test

import (
	"bufio"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A FIFO in this disposable replica holds the CLI between its initial
// program check and starting the background service. Even the same bytes
// in a new file must not inherit that check. Remove execute permission on
// the replacement so a regression cannot leave a daemon behind.
func TestS50StartReplacement(t *testing.T) {
	for _, lang := range []string{"en", "zh"} {
		t.Run(lang, func(t *testing.T) {
			r := s50CandidateReplica(t)
			log := filepath.Join(r.dir, "logs", "server.log")
			s50Require(t, os.MkdirAll(filepath.Dir(log), 0700) == nil && syscall.Mkfifo(log, 0600) == nil, "startup barrier")
			other := r.exe + ".replacement"
			s50Require(t, os.WriteFile(other, s50Read(t, r.exe), 0600) == nil, "replacement fixture")
			ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
			defer cancel()
			cmd := r.sandbox(ctx, true, r.exe, "--lang", lang, "ls")
			pipe, err := cmd.StderrPipe()
			s50Require(t, err == nil && cmd.Start() == nil, "isolated launcher")
			reader := bufio.NewReader(pipe)
			line, err := reader.ReadString('\n')
			if err != nil || !strings.Contains(line, "starting tsdo server") {
				cancel()
				_ = cmd.Wait()
				t.Fatal("launch barrier not reached")
			}
			rename := os.Rename(other, r.exe)
			f, err := os.OpenFile(log, os.O_RDONLY|syscall.O_NONBLOCK, 0)
			if err != nil || rename != nil {
				cancel()
				_ = cmd.Wait()
				t.Fatal("startup fixture")
			}
			defer f.Close()
			msg, readErr := io.ReadAll(reader)
			err = cmd.Wait()
			s50Require(t, ctx.Err() == nil && readErr == nil && err != nil && cmd.ProcessState.ExitCode() > 0, "replacement was allowed")
			notice := "Cannot verify installation records"
			if lang == "zh" {
				notice = "无法核实安装记录"
			}
			s50Require(t, strings.Contains(string(msg), notice) && !strings.Contains(string(msg), "permission denied"), "launcher reached exec with replacement")
			for _, name := range []string{"state.json", "start.lock"} {
				_, err = os.Lstat(filepath.Join(r.dir, name))
				s50Require(t, os.IsNotExist(err), "launcher changed replica or left start lock")
			}
		})
	}
}
