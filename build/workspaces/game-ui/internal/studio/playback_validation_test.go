package studioapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"sync/atomic"
	"testing"

	"vibereal.studio/editor/internal/enginehost"
	"vibereal.studio/editor/internal/enginewire"
)

func playbackJSON(t *testing.T, value any) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func playbackMap(t *testing.T, raw json.RawMessage) map[string]any {
	t.Helper()
	var result map[string]any
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatal(err)
	}
	return result
}

// Construct a restored generated instance from the public compiler's output.
// The long real-child round-trip test separately proves that production runtime
// emits and restores this state, rather than merely accepting synthetic input.
func playbackRestoreFixture(t *testing.T) enginewire.Start {
	t.Helper()
	p := authoringProject()
	p.Levels[0].Scene.Logic.Variables = append(p.Levels[0].Scene.Logic.Variables,
		LogicVariable{ID: "tracked", Name: "Game actor", Scope: "game", Type: "actor", Initial: json.RawMessage(`null`)},
		LogicVariable{ID: "phase", Name: "Game phase", Scope: "game", Type: "number", Initial: json.RawMessage(`0`)})
	compiled, err := p.compileRuntimeLevel("a")
	if err != nil {
		t.Fatal(err)
	}
	visit, err := seedRuntimeVisit(playbackJSON(t, compiled.Scene), playbackJSON(t, compiled.Shared), "game", "a", compiled)
	if err != nil {
		t.Fatal(err)
	}
	config, err := enginewire.ParseActorRegistryContext(visit.config)
	if err != nil {
		t.Fatal(err)
	}
	var behavior struct{ Programs []compiledPrefabProgram }
	if err := json.Unmarshal(compiled.Behavior, &behavior); err != nil || len(behavior.Programs) != 1 {
		t.Fatal("fixture compiler did not retain the generated program", err)
	}
	program := behavior.Programs[0]
	root := enginewire.ActorRef{Session: "game", LevelID: "a", ActorID: "rt_1_0", Generation: 1}
	actors := []enginewire.ActorRegistryActor{}
	placements := []any{}
	for _, seed := range config.Seed() {
		actors = append(actors, enginewire.ActorRegistryActor{ID: seed.ID, PrototypeID: seed.PrototypeID, ParentID: seed.ParentID, Active: seed.Active})
		placements = append(placements, fields{"id": seed.ID, "position": []int{0, 0, 0}, "rotation": []int{0, 0, 0}, "scale": 1, "scale3": []int{1, 1, 1}})
	}
	actors = append(actors, enginewire.ActorRegistryActor{ID: root.ActorID, Generation: 1, PrototypeID: program.Nodes[0].PrototypeID, Active: true})
	placements = append(placements, fields{"id": root.ActorID, "position": []int{0, 0, 0}, "rotation": []int{0, 0, 0}, "scale": 1, "scale3": []int{1, 1, 1}})
	registry := enginewire.ActorRegistrySnapshot{Session: "game", LevelID: "a", Revision: 1, NextGeneration: 3, Actors: actors}
	state := fields{"variables": fields{"level:last": root, "game:tracked": root, "game:phase": 1}, "once": []string{},
		"visible": fields{}, "collision": fields{}, "transforms": fields{}, "instances": []any{fields{
			"programId": program.ID, "root": root, "nodes": []any{fields{"id": program.Nodes[0].ID, "ref": root}},
			"bindings": fields{"actors": fields{}, "variables": fields{}, "signals": fields{}, "portals": fields{}},
			"started":  true, "variables": fields{"level:health": 9}, "once": []string{},
		}}}
	context := fields{"config": json.RawMessage(visit.config), "prototypes": compiled.Prototypes, "behavior": compiled.Behavior,
		"visit": fields{"registry": registry, "placements": placements, "collected": 0,
			"camera": fields{"controller": enginewire.ActorRef{Session: "game", LevelID: "a", ActorID: "player", Generation: 0}, "focus": []int{0, 0, 0}}}}
	scene := playbackMap(t, visit.scene)
	scene["arrivalGateId"] = "exit"
	scene["gameState"] = fields{"game:tracked": root, "game:phase": 1}
	scene["visit"] = fields{"hidden": []string{}, "remaining": nil, "logic": state}
	start := enginewire.Start{Version: enginewire.Version, Type: "start", Scene: playbackJSON(t, scene), ProjectFunctions: visit.library,
		Colliders: []enginewire.Collider{}, Lifecycle: playbackJSON(t, context), VisitEpoch: "restored", ResourceRevision: 2}
	if err := validatePlaybackLifecycle(playbackJSON(t, start)); err != nil {
		t.Fatal("valid restore fixture rejected", err)
	}
	return start
}

func TestPlaybackLifecycleAcceptsCompiledRestoreAndWeakGameActors(t *testing.T) {
	start := playbackRestoreFixture(t)
	before := bytes.Clone(playbackJSON(t, start))
	// The legacy validator must stay strict: it cannot read compiled instances.
	if err := validatePlaybackContext(start.Scene, start.ProjectFunctions); err == nil {
		t.Fatal("legacy validator silently accepted private compiled state")
	}
	for _, value := range []any{nil, enginewire.ActorRef{Session: "game", LevelID: "a", ActorID: "rt_2_0", Generation: 2}} {
		scene := playbackMap(t, start.Scene)
		scene["gameState"].(map[string]any)["game:tracked"] = value
		changed := start
		changed.Scene = playbackJSON(t, scene)
		if err := validatePlaybackLifecycle(playbackJSON(t, changed)); err != nil {
			t.Fatal("nullable or dead weak game actor was rejected", value, err)
		}
	}
	if !bytes.Equal(before, playbackJSON(t, start)) {
		t.Fatal("playback validation mutated authored/restore inputs")
	}
}

func TestPlaybackLifecycleRejectsMalformedRestoreBeforeChild(t *testing.T) {
	start := playbackRestoreFixture(t)
	for name, mutate := range map[string]func(map[string]any, map[string]any){
		"unknown game variable": func(s, c map[string]any) { s["gameState"].(map[string]any)["game:missing"] = true },
		"actor used as number": func(s, c map[string]any) {
			s["gameState"].(map[string]any)["game:phase"] = s["gameState"].(map[string]any)["game:tracked"]
		},
		"scalar used as actor": func(s, c map[string]any) { s["gameState"].(map[string]any)["game:tracked"] = 1 },
		"malformed actor reference": func(s, c map[string]any) {
			s["gameState"].(map[string]any)["game:tracked"].(map[string]any)["generation"] = -1
		},
		"missing paired lifecycle visit": func(s, c map[string]any) { delete(c, "visit") },
		"missing paired behavior visit":  func(s, c map[string]any) { delete(s, "visit") },
		"foreign restored registry": func(s, c map[string]any) {
			c["visit"].(map[string]any)["registry"].(map[string]any)["session"] = "other"
		},
		"missing instances field": func(s, c map[string]any) {
			delete(s["visit"].(map[string]any)["logic"].(map[string]any), "instances")
		},
		"instance without live root": func(s, c map[string]any) {
			s["visit"].(map[string]any)["logic"].(map[string]any)["instances"].([]any)[0].(map[string]any)["root"].(map[string]any)["actorId"] = "rt_2_0"
		},
		"wrong private variable type": func(s, c map[string]any) {
			s["visit"].(map[string]any)["logic"].(map[string]any)["instances"].([]any)[0].(map[string]any)["variables"].(map[string]any)["level:health"] = "wrong"
		},
		"unknown authored field": func(s, c map[string]any) { s["unexpected"] = true },
		"wrong arrival gate":     func(s, c map[string]any) { s["arrivalGateId"] = "player" },
	} {
		t.Run(name, func(t *testing.T) {
			scene, lifecycle := playbackMap(t, start.Scene), playbackMap(t, start.Lifecycle)
			mutate(scene, lifecycle)
			var commands atomic.Int32
			config := playbackEngineConfig()
			config.Command = func(context.Context) (*exec.Cmd, error) {
				commands.Add(1)
				return nil, errors.New("rejected restore must not launch")
			}
			host := enginehost.New(config)
			defer host.Close()
			id, err := host.StartLifecycle(playbackJSON(t, scene), start.Colliders, start.ProjectFunctions,
				enginehost.LifecycleOptions{Context: playbackJSON(t, lifecycle), VisitEpoch: start.VisitEpoch, ResourceRevision: start.ResourceRevision})
			if err == nil || id != "" {
				t.Fatal("malformed state reached child startup", id, err)
			}
			host.Close()
			if commands.Load() != 0 {
				t.Fatal("malformed restore launched a child")
			}
		})
	}
}

func TestPlaybackLifecycleWithoutCompiledBehaviorKeepsLegacyValidation(t *testing.T) {
	scene := sample()
	scene.Version = 4
	visit, err := seedRuntimeVisit(playbackJSON(t, scene), json.RawMessage(`[]`), "legacy", "room")
	if err != nil {
		t.Fatal(err)
	}
	start := enginewire.Start{Version: enginewire.Version, Type: "start", Scene: visit.scene, Colliders: []enginewire.Collider{},
		ProjectFunctions: visit.library, Lifecycle: playbackJSON(t, fields{"config": json.RawMessage(visit.config), "prototypes": visit.prototypes}),
		VisitEpoch: "legacy_visit", ResourceRevision: 1}
	if err := validatePlaybackLifecycle(playbackJSON(t, start)); err != nil {
		t.Fatal("legacy lifecycle rejected", err)
	}
	for _, name := range []string{"unknown authored field", "unknown actor game value", "wrong gate"} {
		bad := start
		s := playbackMap(t, start.Scene)
		switch name {
		case "unknown authored field":
			s["unexpected"] = true
		case "unknown actor game value":
			s["gameState"] = fields{"game:unknown": enginewire.ActorRef{Session: "legacy", LevelID: "room", ActorID: "player", Generation: 0}}
		case "wrong gate":
			s["arrivalGateId"] = "player"
		}
		bad.Scene = playbackJSON(t, s)
		if err := validatePlaybackLifecycle(playbackJSON(t, bad)); err == nil {
			t.Fatal("legacy validation was bypassed", name)
		}
	}
}
