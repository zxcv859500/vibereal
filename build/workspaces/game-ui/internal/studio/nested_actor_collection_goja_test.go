package studioapp

import (
	"encoding/json"
	"testing"
)

func TestVersionEightNestedActorCollectionsActualCompiledGoja(t *testing.T) {
	arrayType, err := ParseLogicTypeDescriptor([]byte(`{"version":1,"root":{"kind":"array","items":{"kind":"actor"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	mapType, err := ParseLogicTypeDescriptor([]byte(`{"version":1,"root":{"kind":"map","values":{"kind":"actor"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	project := authoringProject()
	project.Version = 13
	project.Levels[0].Scene.Version = 12
	project.Levels[0].Scene.Logic = &GameplayLogic{
		Version: 8, Signals: []LogicSignal{}, Functions: []LogicFunction{},
		Variables: []LogicVariable{
			{ID: "targets", Name: "Targets", Scope: "level", Type: "array", TypeSchema: &arrayType, Initial: json.RawMessage(`[null]`)},
			{ID: "selected", Name: "Selected", Scope: "level", Type: "actor", Initial: json.RawMessage(`null`)},
			{ID: "containsPlayer", Name: "Contains player", Scope: "level", Type: "boolean", Initial: json.RawMessage(`false`)},
			{ID: "actors", Name: "Actors", Scope: "level", Type: "map", TypeSchema: &mapType, Initial: json.RawMessage(`{}`)},
			{ID: "mapSelected", Name: "Map selected", Scope: "level", Type: "actor", Initial: json.RawMessage(`null`)},
			{ID: "item", Name: "Item", Scope: "level", Type: "actor", Initial: json.RawMessage(`null`)},
			{ID: "index", Name: "Index", Scope: "level", Type: "number", Initial: json.RawMessage(`0`)},
			{ID: "last", Name: "Last", Scope: "level", Type: "actor", Initial: json.RawMessage(`null`)},
		},
		Rules: []LogicRule{authoringRule("start",
			LogicAction{Type: "set", Variable: "level:targets", Value: json.RawMessage(`{"kind":"operation","op":"append","args":[{"kind":"variable","variable":"level:targets"},{"kind":"actor","actor":"player"}]}`)},
			LogicAction{Type: "set", Variable: "level:selected", Value: json.RawMessage(`{"kind":"operation","op":"get","args":[{"kind":"variable","variable":"level:targets"},1]}`)},
			LogicAction{Type: "set", Variable: "level:containsPlayer", Value: json.RawMessage(`{"kind":"operation","op":"contains","args":[{"kind":"variable","variable":"level:targets"},{"kind":"actor","actor":"player"}]}`)},
			LogicAction{Type: "set", Variable: "level:actors", Value: json.RawMessage(`{"kind":"operation","op":"put","args":[{"kind":"variable","variable":"level:actors"},"hero",{"kind":"actor","actor":"player"}]}`)},
			LogicAction{Type: "set", Variable: "level:mapSelected", Value: json.RawMessage(`{"kind":"operation","op":"get","args":[{"kind":"variable","variable":"level:actors"},"hero"]}`)},
			LogicAction{Type: "forEach", Variable: "level:targets", ItemVariable: "level:item", IndexVariable: "level:index", Actions: []LogicAction{{Type: "set", Variable: "level:last", Value: json.RawMessage(`{"kind":"variable","variable":"level:item"}`)}}},
		)},
	}
	raw := contentProjectBytes(t, project)
	compiled, err := compileSavegameRuntime(raw, "a")
	if err != nil {
		t.Fatal("compile nested actor collection project:", err)
	}
	scene, err := json.Marshal(compiled.Compiled.Scene)
	if err != nil {
		t.Fatal(err)
	}
	visit, err := seedRuntimeVisit(scene, json.RawMessage(`[]`), "nested_actor_collection", "a", compiled.Compiled)
	if err != nil {
		t.Fatal("seed nested actor collection visit:", err)
	}
	input, err := json.Marshal(fields{
		"scene": compiled.Compiled.Scene, "behavior": compiled.Compiled.Behavior,
		"prototypes": compiled.Compiled.Prototypes, "config": visit.config,
	})
	if err != nil {
		t.Fatal(err)
	}
	vm := savegameWorldVM(t, string(input), true)
	gotJSON := savegameWorldRun(t, vm, `JSON.stringify(world.snapshot().logic.variables)`).String()
	var got map[string]any
	if err := json.Unmarshal([]byte(gotJSON), &got); err != nil {
		t.Fatal("decode nested actor collection variables:", err)
	}
	actor := func(value any) map[string]any {
		result, ok := value.(map[string]any)
		if !ok || result["actorId"] != "player" || result["session"] != "nested_actor_collection" {
			t.Fatalf("expected the live player actor reference, got %#v in %s", value, gotJSON)
		}
		return result
	}
	targets, ok := got["level:targets"].([]any)
	if !ok || len(targets) != 2 || targets[0] != nil {
		t.Fatalf("actor append did not preserve null and live references: %s", gotJSON)
	}
	actor(targets[1])
	actor(got["level:selected"])
	if got["level:containsPlayer"] != true {
		t.Fatalf("actor contains did not compare live identities: %s", gotJSON)
	}
	actors, ok := got["level:actors"].(map[string]any)
	if !ok {
		t.Fatalf("actor map put did not produce a map: %s", gotJSON)
	}
	actor(actors["hero"])
	actor(got["level:mapSelected"])
	actor(got["level:last"])
}
