package enginechild

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"vibereal.studio/editor/internal/enginewire"
)

// This same compiled-data fixture is used by enginehost's real subprocess test.
// It is not an authored project: the public scene has no unvalidated logic, and
// the separate logic-7 program must pass runtimeLogic before ready is emitted.
func lifecycleStartFixture(t *testing.T) enginewire.Start {
	t.Helper()
	data, err := os.ReadFile("testdata/lifecycle_start.json")
	if err != nil {
		t.Fatal(err)
	}
	var start enginewire.Start
	if err := json.Unmarshal(data, &start); err != nil {
		t.Fatal(err)
	}
	start.Version = Version
	return start
}

func lifecycleDocument(t *testing.T, raw json.RawMessage) map[string]any {
	t.Helper()
	var value map[string]any
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	return value
}

func lifecycleJSON(t *testing.T, value any) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

type lifecyclePipe struct {
	t     *testing.T
	lines chan []byte
	done  chan error
}

func startLifecyclePipe(t *testing.T, start enginewire.Start) *lifecyclePipe {
	t.Helper()
	in, send := io.Pipe()
	receive, out := io.Pipe()
	pipe := &lifecyclePipe{t: t, lines: make(chan []byte, 8), done: make(chan error, 1)}
	stop := make(chan struct{})
	go func() {
		pipe.done <- Run(os.DirFS("../../web"), in, out)
		_ = out.Close()
	}()
	go func() {
		defer close(pipe.lines)
		reader := bufio.NewReader(receive)
		for {
			line, err := enginewire.ReadLine(reader, enginewire.MaxFrameBytes)
			if err != nil {
				return
			}
			select {
			case pipe.lines <- line:
			case <-stop:
				return
			}
		}
	}()
	t.Cleanup(func() {
		close(stop)
		_ = send.Close()
		_ = receive.Close()
		select {
		case <-pipe.done:
		case <-time.After(5 * time.Second):
			t.Error("lifecycle child did not stop after EOF")
		}
	})
	if err := enginewire.Write(send, start, enginewire.MaxStartBytes); err != nil {
		t.Fatal(err)
	}
	return pipe
}

func (p *lifecyclePipe) next() []byte {
	p.t.Helper()
	select {
	case line, ok := <-p.lines:
		if !ok {
			p.t.Fatal("child closed before expected output")
		}
		return line
	case <-time.After(45 * time.Second):
		p.t.Fatal("child output timeout")
		return nil
	}
}

func (p *lifecyclePipe) ready() {
	p.t.Helper()
	line := p.next()
	if err := enginewire.ValidateReady(line); err != nil {
		p.t.Fatalf("expected ready, got %s: %v", line, err)
	}
}

type lifecycleWireFrame struct {
	Registry         json.RawMessage `json:"registry"`
	Camera           json.RawMessage `json:"camera"`
	VisitEpoch       string          `json:"visitEpoch"`
	ResourceRevision uint64          `json:"resourceRevision"`
	Logic            struct {
		Variables map[string]json.RawMessage `json:"variables"`
	} `json:"logic"`
}

func lifecycleFrame(t *testing.T, pipe *lifecyclePipe, validator *enginewire.FrameValidator) (json.RawMessage, lifecycleWireFrame) {
	t.Helper()
	line := pipe.next()
	packet, err := enginewire.ParsePacket(line)
	if err != nil || packet.Type != "frame" {
		t.Fatalf("expected frame, got %s: %v", line, err)
	}
	if err := validator.Validate(packet.Frame); err != nil {
		t.Fatal("independent receiver rejected child frame:", err)
	}
	var frame lifecycleWireFrame
	if err := json.Unmarshal(packet.Frame, &frame); err != nil {
		t.Fatal(err)
	}
	return packet.Frame, frame
}

func TestLifecycleChildCompiledStartContactAndRestore(t *testing.T) {
	start := lifecycleStartFixture(t)
	before := lifecycleJSON(t, start)
	validator, err := enginewire.NewFrameValidator(start)
	if err != nil {
		t.Fatal(err)
	}
	pipe := startLifecyclePipe(t, start)
	pipe.ready()
	var final json.RawMessage
	var frame lifecycleWireFrame
	sawLiveSpawn := false
	for i := 0; i < 120; i++ {
		final, frame = lifecycleFrame(t, pipe, validator)
		if frame.VisitEpoch != start.VisitEpoch || frame.ResourceRevision != start.ResourceRevision {
			t.Fatal("frame lost prepared visit/resource tokens")
		}
		var snap enginewire.ActorRegistrySnapshot
		if err := json.Unmarshal(frame.Registry, &snap); err != nil {
			t.Fatal(err)
		}
		spawned, err := enginewire.ParseActorRef(frame.Logic.Variables["level:spawned"])
		if err != nil || spawned == nil {
			t.Fatal("spawn result is not a typed actor reference", err)
		}
		for _, actor := range snap.Actors {
			if actor.ID == spawned.ActorID {
				sawLiveSpawn = true
			}
		}
		if string(frame.Logic.Variables["level:complete"]) == "true" {
			break
		}
	}
	if !sawLiveSpawn || string(frame.Logic.Variables["level:complete"]) != "true" || string(frame.Logic.Variables["level:after"]) != "0" {
		t.Fatal("spawn/wait/destroy or self-owner cancellation was not observed")
	}
	context := lifecycleDocument(t, start.Lifecycle)
	config, err := enginewire.ParseActorRegistryContext(lifecycleJSON(t, context["config"]))
	if err != nil {
		t.Fatal(err)
	}
	registry, err := enginewire.ParseActorRegistrySnapshot(frame.Registry, config)
	if err != nil {
		t.Fatal(err)
	}
	drop, err := enginewire.ParseActorRef(frame.Logic.Variables["level:drop"])
	if err != nil || drop == nil || !registry.Exists(drop) || len(registry.Snapshot().Actors) != 1 {
		t.Fatal("contact did not remove bullet/enemy and create one surviving item", err)
	}
	for _, key := range []string{"level:spawned", "level:victim"} {
		ref, err := enginewire.ParseActorRef(frame.Logic.Variables[key])
		if err != nil || ref == nil || registry.Exists(ref) {
			t.Fatal("deleted reference was erased or rebound:", key, err)
		}
	}
	if camera := lifecycleDocument(t, frame.Camera); camera["controller"] != nil {
		t.Fatal("removed controller still drives the camera")
	}
	if !bytes.Equal(before, lifecycleJSON(t, start)) {
		t.Fatal("child request buffers were mutated")
	}

	// The logical session/generation survive a new pipe visit; transport epoch
	// changes. Full physics-savegame restoration is not claimed by placements.
	context["visit"] = map[string]any{"registry": json.RawMessage(frame.Registry), "placements": []any{map[string]any{
		"id": drop.ActorID, "position": []int{8, 0, 0}, "rotation": []int{0, 0, 0}, "scale": 1, "scale3": []int{1, 1, 1},
	}}, "camera": json.RawMessage(frame.Camera), "collected": 0}
	scene := lifecycleDocument(t, start.Scene)
	state := lifecycleDocument(t, final)
	scene["visit"] = map[string]any{"hidden": []any{}, "remaining": 60, "logic": state["logic"]}
	start.Scene, start.Lifecycle, start.VisitEpoch = lifecycleJSON(t, scene), lifecycleJSON(t, context), "visit_return"
	restoredValidator, err := enginewire.NewFrameValidator(start)
	if err != nil {
		t.Fatal(err)
	}
	restored := startLifecyclePipe(t, start)
	restored.ready()
	_, next := lifecycleFrame(t, restored, restoredValidator)
	if !bytes.Equal(frame.Registry, next.Registry) || next.VisitEpoch != "visit_return" {
		t.Fatal("revisit recreated a deleted seed or changed the surviving dynamic generation")
	}
	restoredDrop, err := enginewire.ParseActorRef(next.Logic.Variables["level:drop"])
	if err != nil || restoredDrop == nil || *drop != *restoredDrop {
		t.Fatal("revisit lost the weak reference value")
	}
}

func TestLifecycleChildSeedOnlyAndEmptyRestore(t *testing.T) {
	for _, empty := range []bool{false, true} {
		t.Run(map[bool]string{false: "seed-only", true: "empty-restore"}[empty], func(t *testing.T) {
			start := lifecycleStartFixture(t)
			context := lifecycleDocument(t, start.Lifecycle)
			delete(context, "behavior")
			if empty {
				context["visit"] = map[string]any{"registry": map[string]any{"session": "logical_game", "levelId": "arena", "revision": 1, "nextGeneration": 1, "actors": []any{}}, "placements": []any{}, "camera": map[string]any{"controller": nil, "focus": []int{4, 3, 2}}, "collected": 0}
			}
			start.Lifecycle = lifecycleJSON(t, context)
			validator, err := enginewire.NewFrameValidator(start)
			if err != nil {
				t.Fatal(err)
			}
			pipe := startLifecyclePipe(t, start)
			pipe.ready()
			_, frame := lifecycleFrame(t, pipe, validator)
			var registry enginewire.ActorRegistrySnapshot
			if err := json.Unmarshal(frame.Registry, &registry); err != nil {
				t.Fatal(err)
			}
			if (!empty && len(registry.Actors) != 3) || (empty && len(registry.Actors) != 0) {
				t.Fatal("seed/empty restored membership differs")
			}
			if empty && !strings.Contains(string(frame.Camera), `"focus":[4,3,2]`) {
				t.Fatal("empty restore did not retain no-controller camera")
			}
		})
	}
}

func TestLifecycleChildSharedNullableReturnAndControllerReplacement(t *testing.T) {
	start := lifecycleStartFixture(t)
	context := lifecycleDocument(t, start.Lifecycle)
	program := context["behavior"].(map[string]any)
	logic := program["logic"].(map[string]any)
	program["projectFunctions"] = []any{map[string]any{
		"id": "identity", "name": "identity", "parameters": []any{map[string]any{"id": "who", "name": "who", "type": "actor"}},
		"locals": []any{}, "returnType": "actor", "actions": []any{map[string]any{"type": "return", "value": map[string]any{"kind": "parameter", "parameter": "who"}}},
	}}
	actor := func(id string) map[string]any { return map[string]any{"kind": "actor", "actor": id} }
	logic["rules"] = []any{map[string]any{"id": "replacement", "name": "replacement", "event": map[string]any{"type": "start"}, "conditions": []any{}, "once": true, "actions": []any{
		map[string]any{"type": "call", "scope": "project", "function": "identity", "arguments": []any{map[string]any{"parameter": "who", "value": nil}}, "result": "level:victim"},
		map[string]any{"type": "set", "variable": "level:complete", "value": map[string]any{"kind": "property", "property": "actor.exists", "target": map[string]any{"kind": "variable", "variable": "level:victim"}}},
		map[string]any{"type": "active", "target": actor("hero"), "enabled": false},
		map[string]any{"type": "set", "variable": "level:after", "value": 1},
		map[string]any{"type": "wait", "seconds": .1},
		map[string]any{"type": "active", "target": actor("hero"), "enabled": true},
		map[string]any{"type": "set", "variable": "level:after", "value": 2},
		map[string]any{"type": "wait", "seconds": .1},
		map[string]any{"type": "destroy", "target": actor("hero")},
		map[string]any{"type": "spawn", "nodes": []any{map[string]any{"prototypeId": "p_hero"}}, "parent": nil, "result": "level:drop"},
		map[string]any{"type": "set", "variable": "level:after", "value": 3},
	}}}
	start.Lifecycle = lifecycleJSON(t, context)
	validator, err := enginewire.NewFrameValidator(start)
	if err != nil {
		t.Fatal(err)
	}
	pipe := startLifecyclePipe(t, start)
	pipe.ready()
	observed := map[string]bool{}
	for i := 0; i < 120; i++ {
		_, frame := lifecycleFrame(t, pipe, validator)
		stage := string(frame.Logic.Variables["level:after"])
		observed[stage] = true
		if string(frame.Logic.Variables["level:victim"]) != "null" || string(frame.Logic.Variables["level:complete"]) != "false" {
			t.Fatal("shared actor null return or safe existence query changed")
		}
		if stage == "3" {
			var camera struct{ Controller *enginewire.ActorRef }
			if err := json.Unmarshal(frame.Camera, &camera); err != nil {
				t.Fatal(err)
			}
			created, err := enginewire.ParseActorRef(frame.Logic.Variables["level:drop"])
			if err != nil || created == nil || camera.Controller == nil || *created != *camera.Controller || created.Generation == 0 {
				t.Fatal("new dynamic controller did not replace the removed authored controller")
			}
			break
		}
	}
	if !observed["1"] || !observed["2"] || !observed["3"] {
		t.Fatal("disable/reactivate/replacement stages were not all observed", observed)
	}
}

func TestLifecycleChildRejectsUnvalidatedProgramBeforeReady(t *testing.T) {
	for _, kind := range []string{"unknown-prototype", "bad-action", "wrong-result-type", "public-scene-invalid"} {
		t.Run(kind, func(t *testing.T) {
			start := lifecycleStartFixture(t)
			context := lifecycleDocument(t, start.Lifecycle)
			logic := context["behavior"].(map[string]any)["logic"].(map[string]any)
			actions := logic["rules"].([]any)[0].(map[string]any)["actions"].([]any)
			switch kind {
			case "unknown-prototype":
				actions[0].(map[string]any)["nodes"].([]any)[0].(map[string]any)["prototypeId"] = "missing"
			case "bad-action":
				actions[0].(map[string]any)["type"] = "unchecked-action"
			case "wrong-result-type":
				actions[0].(map[string]any)["result"] = "level:after"
			case "public-scene-invalid":
				scene := lifecycleDocument(t, start.Scene)
				scene["objects"].([]any)[0].(map[string]any)["scale"] = 0
				start.Scene = lifecycleJSON(t, scene)
			}
			start.Lifecycle = lifecycleJSON(t, context)
			pipe := startLifecyclePipe(t, start)
			line := pipe.next()
			packet, err := enginewire.ParsePacket(line)
			if err != nil || packet.Type != "error" || packet.Message == "" {
				t.Fatalf("invalid start produced ready/frame instead of an error: %s (%v)", line, err)
			}
		})
	}
}
