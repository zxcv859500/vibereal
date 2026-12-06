package enginehost

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"sync/atomic"
	"testing"
	"time"

	"vibereal.studio/editor/internal/enginechild"
	"vibereal.studio/editor/internal/enginewire"
)

// Run the real bundled simulation in a separate OS process. The environment
// switch belongs only to this test executable, never to the Start grammar.
func TestLifecycleEngineSubprocess(t *testing.T) {
	mode := os.Getenv("VIBEREAL_TEST_LIFECYCLE_CHILD")
	if mode == "" {
		return
	}
	var output io.Writer = os.Stdout
	if mode == "stale-epoch" {
		output = lifecycleStaleWriter{os.Stdout}
	}
	if enginechild.Run(os.DirFS("../../web"), os.Stdin, output) != nil {
		os.Exit(1)
	}
	os.Exit(0)
}

type lifecycleStaleWriter struct{ io.Writer }

func (w lifecycleStaleWriter) Write(raw []byte) (int, error) {
	var packet map[string]json.RawMessage
	if json.Unmarshal(raw, &packet) == nil && packet["frame"] != nil {
		var frame map[string]json.RawMessage
		if err := json.Unmarshal(packet["frame"], &frame); err != nil {
			return 0, err
		}
		frame["visitEpoch"] = json.RawMessage(`"previous_visit"`)
		packet["frame"], _ = json.Marshal(frame)
		modified, _ := json.Marshal(packet)
		if _, err := w.Writer.Write(append(modified, '\n')); err != nil {
			return 0, err
		}
		return len(raw), nil
	}
	return w.Writer.Write(raw)
}

func lifecycleFixture(t *testing.T) enginewire.Start {
	t.Helper()
	raw, err := os.ReadFile("../enginechild/testdata/lifecycle_start.json")
	if err != nil {
		t.Fatal(err)
	}
	start, err := enginewire.ValidateStart(raw)
	if err != nil {
		t.Fatal(err)
	}
	return start
}

func lifecycleHost(t *testing.T, mode string) *Host {
	t.Helper()
	h := New(Config{
		Command: func(ctx context.Context) (*exec.Cmd, error) {
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestLifecycleEngineSubprocess$")
			cmd.Env = append(os.Environ(), "VIBEREAL_TEST_LIFECYCLE_CHILD="+mode)
			return cmd, nil
		},
		StartupTimeout: 15 * time.Second, FrameTimeout: 10 * time.Second,
		ReconnectGrace: 5 * time.Second, MaxSessions: 2,
	})
	t.Cleanup(h.Close)
	return h
}

func startLifecycle(t *testing.T, h *Host, start enginewire.Start) (string, *Stream) {
	t.Helper()
	id, err := h.StartLifecycle(start.Scene, start.Colliders, start.ProjectFunctions, LifecycleOptions{
		Context: start.Lifecycle, VisitEpoch: start.VisitEpoch, ResourceRevision: start.ResourceRevision,
	})
	if err != nil {
		t.Fatal(err)
	}
	stream, err := h.Subscribe(id)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stream.Close)
	return id, stream
}

func TestLifecycleHostRealProcessAndLatestSnapshot(t *testing.T) {
	start := lifecycleFixture(t)
	var lifecycle struct{ Config json.RawMessage }
	if err := json.Unmarshal(start.Lifecycle, &lifecycle); err != nil {
		t.Fatal(err)
	}
	config, err := enginewire.ParseActorRegistryContext(lifecycle.Config)
	if err != nil {
		t.Fatal(err)
	}
	h := lifecycleHost(t, "run")
	id, stream := startLifecycle(t, h, start)
	// Ownership transfers by copying: caller buffer reuse cannot change the child.
	start.Scene[0], start.Lifecycle[0], start.ProjectFunctions[0] = '!', '!', '!'
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	var last enginewire.Packet
	var frame struct {
		Registry         json.RawMessage
		VisitEpoch       string
		ResourceRevision int64
		Camera           struct{ Controller *enginewire.ActorRef }
		Poses            []struct{ ID string }
		Logic            struct{ Variables map[string]json.RawMessage }
	}
	for {
		raw, err := stream.Next(ctx)
		if err != nil {
			t.Fatal(err)
		}
		last, err = enginewire.ParsePacket(raw)
		if err != nil || last.Type != "frame" {
			t.Fatal(string(raw), err)
		}
		if err = json.Unmarshal(last.Frame, &frame); err != nil {
			t.Fatal(err)
		}
		if bytes.Equal(frame.Logic.Variables["level:complete"], []byte("true")) {
			break
		}
	}
	registry, err := enginewire.ParseActorRegistrySnapshot(frame.Registry, config)
	if err != nil {
		t.Fatal(err)
	}
	if frame.VisitEpoch != "visit_first" || frame.ResourceRevision != 1 || frame.Camera.Controller != nil ||
		len(registry.Snapshot().Actors) != 1 || len(frame.Poses) != 1 ||
		!bytes.Equal(frame.Logic.Variables["level:after"], []byte("0")) {
		t.Fatalf("incorrect final real-engine world: %s", last.Frame)
	}
	for _, key := range []string{"level:spawned", "level:victim", "level:drop"} {
		ref, err := enginewire.ParseActorRef(frame.Logic.Variables[key])
		if err != nil || ref == nil || registry.Exists(ref) != (key == "level:drop") {
			t.Fatalf("weak reference %s: %s (%v)", key, frame.Logic.Variables[key], err)
		}
	}
	// A replacement subscriber can reconstruct the world from one complete frame.
	reconnected, err := h.Subscribe(id)
	if err != nil {
		t.Fatal(err)
	}
	defer reconnected.Close()
	raw, err := reconnected.Next(ctx)
	if err != nil {
		t.Fatal(err)
	}
	latest, err := enginewire.ParsePacket(raw)
	if err != nil || latest.Seq < last.Seq || latest.Type != "frame" {
		t.Fatal(string(raw), err)
	}
	if err = json.Unmarshal(latest.Frame, &frame); err != nil || len(frame.Poses) != 1 || frame.Camera.Controller != nil {
		t.Fatal("latest frame lost the complete live world", err)
	}
	if _, err := stream.Next(ctx); !errors.Is(err, io.EOF) {
		t.Fatal("replaced subscriber survived", err)
	}
	h.Stop(id)
	if _, err := reconnected.Next(ctx); !errors.Is(err, io.EOF) {
		t.Fatal("stopped process stream survived", err)
	}
}

func TestLifecycleHostRejectsStaleEpochFromRealChild(t *testing.T) {
	h := lifecycleHost(t, "stale-epoch")
	_, stream := startLifecycle(t, h, lifecycleFixture(t))
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	raw, err := stream.Next(ctx)
	if err != nil {
		t.Fatal(err)
	}
	packet, err := enginewire.ParsePacket(raw)
	if err != nil || packet.Type != "error" || packet.Message == "" {
		t.Fatalf("host accepted stale delivery stream: %s (%v)", raw, err)
	}
}

func TestLifecycleHostRejectsInvalidStartBeforeProcess(t *testing.T) {
	var launched atomic.Int32
	h := New(Config{Command: func(ctx context.Context) (*exec.Cmd, error) {
		launched.Add(1)
		return nil, errors.New("invalid Start must not launch")
	}})
	defer h.Close()
	start := lifecycleFixture(t)
	valid := LifecycleOptions{Context: start.Lifecycle, VisitEpoch: start.VisitEpoch, ResourceRevision: start.ResourceRevision}
	for _, name := range []string{"missing context", "null context", "missing epoch", "zero resource", "duplicate context key", "legacy colliders"} {
		t.Run(name, func(t *testing.T) {
			options, colliders := valid, start.Colliders
			switch name {
			case "missing context":
				options.Context = nil
			case "null context":
				options.Context = json.RawMessage(`null`)
			case "missing epoch":
				options.VisitEpoch = ""
			case "zero resource":
				options.ResourceRevision = 0
			case "duplicate context key":
				options.Context = append([]byte(`{"config":{},`), start.Lifecycle[1:]...)
			case "legacy colliders":
				colliders = []Collider{{ID: "hero", Half: []float64{1, 1, 1}, Offset: []float64{0, 0, 0}}}
			}
			if id, err := h.StartLifecycle(start.Scene, colliders, start.ProjectFunctions, options); err == nil || id != "" {
				t.Fatalf("invalid start accepted: %s %v", id, err)
			}
		})
	}
	if launched.Load() != 0 {
		t.Fatal("invalid start launched a process")
	}
}
