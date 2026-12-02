package studioapp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"vibereal.studio/editor/internal/enginewire"
)

func TestBoundedJobProcess(t *testing.T) {
	mode := os.Getenv("VIBEREAL_JOB_FIXTURE")
	if mode == "" {
		return
	}
	_, _ = io.Copy(io.Discard, os.Stdin)
	if mode == "flood" {
		for i := 0; i < enginewire.MaxJobResponseBytes/1024+2; i++ {
			_, _ = io.WriteString(os.Stdout, strings.Repeat("x", 1024))
		}
	}
	time.Sleep(time.Hour)
}

func TestJobOutputOverflowAndCancellationReapChild(t *testing.T) {
	for _, mode := range []string{"flood", "hang"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestBoundedJobProcess$")
			cmd.Env = append(os.Environ(), "VIBEREAL_JOB_FIXTURE="+mode)
			if mode == "hang" {
				time.AfterFunc(60*time.Millisecond, cancel)
			}
			_, err := runEngineJob(ctx, cancel, cmd, []byte(`{}`))
			if err == nil || cmd.ProcessState == nil {
				t.Fatal("job was not rejected and reaped", err)
			}
			if mode == "flood" && !strings.Contains(err.Error(), "크기") {
				t.Fatal(err)
			}
			if mode == "hang" && !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
		})
	}
}

func TestJobShutdownCancelsQueuedWorkAndRejectsNewAdmission(t *testing.T) {
	a := &studio{jobSlots: make(chan struct{}, 1)}
	a.jobSlots <- struct{}{}
	done := make(chan error, 1)
	go func() { var result json.RawMessage; done <- a.job(t.Context(), fields{"kind": "starter"}, &result) }()
	deadline := time.Now().Add(time.Second)
	for {
		a.jobs.mu.Lock()
		count := len(a.jobs.cancel)
		a.jobs.mu.Unlock()
		if count == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("job not registered")
		}
		time.Sleep(time.Millisecond)
	}
	a.closeJobs()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, _, err := a.jobs.begin(t.Context()); err == nil {
		t.Fatal("new job admitted after shutdown")
	}
}
