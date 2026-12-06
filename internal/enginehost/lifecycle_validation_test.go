package enginehost

import (
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"sync/atomic"
	"testing"
	"time"

	"vibereal.studio/editor/internal/enginewire"
)

func TestLifecycleValidationCallbackRunsAfterWireBeforeChild(t *testing.T) {
	start := lifecycleFixture(t)
	want := errors.New("application rejected lifecycle")
	var callbacks, commands atomic.Int32
	h := New(Config{
		ValidateContext: func(json.RawMessage, json.RawMessage) error {
			t.Fatal("explicit lifecycle validator fell through to legacy callback")
			return nil
		},
		ValidateLifecycle: func(raw json.RawMessage) error {
			callbacks.Add(1)
			checked, err := enginewire.ValidateStart(raw)
			if err != nil || checked.VisitEpoch != start.VisitEpoch || checked.ResourceRevision != start.ResourceRevision {
				t.Fatal("callback did not receive the complete validated Start", err)
			}
			return want
		},
		Command: func(context.Context) (*exec.Cmd, error) {
			commands.Add(1)
			return nil, errors.New("rejected input must not launch")
		},
	})
	defer h.Close()
	options := LifecycleOptions{Context: start.Lifecycle, VisitEpoch: start.VisitEpoch, ResourceRevision: start.ResourceRevision}
	bad := options
	bad.ResourceRevision = 0
	if id, err := h.StartLifecycle(start.Scene, start.Colliders, start.ProjectFunctions, bad); err == nil || id != "" || callbacks.Load() != 0 {
		t.Fatal("wire-invalid Start reached application callback", id, err, callbacks.Load())
	}
	if id, err := h.StartLifecycle(start.Scene, start.Colliders, start.ProjectFunctions, options); !errors.Is(err, want) || id != "" || callbacks.Load() != 1 {
		t.Fatal("application rejection was lost", id, err, callbacks.Load())
	}
	h.Close()
	if commands.Load() != 0 {
		t.Fatal("rejected Start launched a child")
	}
}

func TestLifecycleValidationPreservesLegacyAndOrdinaryCallbacks(t *testing.T) {
	start := lifecycleFixture(t)
	for _, kind := range []string{"context fallback", "scene fallback", "ordinary Start"} {
		t.Run(kind, func(t *testing.T) {
			want := errors.New("legacy application rejection")
			var calls, commands atomic.Int32
			config := Config{Command: func(context.Context) (*exec.Cmd, error) {
				commands.Add(1)
				return nil, errors.New("legacy rejection must not launch")
			}}
			if kind == "scene fallback" {
				config.ValidateScene = func(json.RawMessage) error { calls.Add(1); return want }
			} else {
				config.ValidateContext = func(json.RawMessage, json.RawMessage) error { calls.Add(1); return want }
			}
			if kind == "ordinary Start" {
				config.ValidateLifecycle = func(json.RawMessage) error {
					t.Fatal("ordinary Start selected the lifecycle callback")
					return nil
				}
			}
			h := New(config)
			defer h.Close()
			var id string
			var err error
			if kind == "ordinary Start" {
				id, err = h.Start(fixture("ordinary"), nil)
			} else {
				id, err = h.StartLifecycle(start.Scene, start.Colliders, start.ProjectFunctions, LifecycleOptions{
					Context: start.Lifecycle, VisitEpoch: start.VisitEpoch, ResourceRevision: start.ResourceRevision,
				})
			}
			if !errors.Is(err, want) || id != "" || calls.Load() != 1 {
				t.Fatal("existing application validation bypassed", id, err, calls.Load())
			}
			h.Close()
			if commands.Load() != 0 {
				t.Fatal("legacy rejection launched a child")
			}
		})
	}
}

func TestLifecycleValidationCallbackCannotMutateChildStart(t *testing.T) {
	start := lifecycleFixture(t)
	h := lifecycleHost(t, "run")
	var calls atomic.Int32
	h.config.ValidateLifecycle = func(raw json.RawMessage) error {
		calls.Add(1)
		if _, err := enginewire.ValidateStart(raw); err != nil {
			return err
		}
		for i := range raw {
			raw[i] = '!'
		}
		return nil
	}
	id, stream := startLifecycle(t, h, start)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	raw, err := stream.Next(ctx)
	if err != nil {
		t.Fatal(err)
	}
	packet, err := enginewire.ParsePacket(raw)
	if err != nil || packet.Type != "frame" || calls.Load() != 1 {
		t.Fatal("callback buffer reuse changed the real child Start", string(raw), err, calls.Load())
	}
	h.Stop(id)
}
