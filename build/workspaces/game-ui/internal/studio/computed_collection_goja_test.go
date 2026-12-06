package studioapp

import (
	"encoding/json"
	"testing"
)

func TestVersionEightComputedCollectionCompositionActualCompiledGoja(t *testing.T) {
	matrixType, err := ParseLogicTypeDescriptor([]byte(`{"version":1,"root":{"kind":"array","items":{"kind":"array","items":{"kind":"number"}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	rowType, err := ParseLogicTypeDescriptor([]byte(`{"version":1,"root":{"kind":"array","items":{"kind":"number"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	mapType, err := ParseLogicTypeDescriptor([]byte(`{"version":1,"root":{"kind":"map","values":{"kind":"number"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	project := authoringProject()
	project.Version = 13
	project.Levels[0].Scene.Logic = &GameplayLogic{
		Version: 8, Signals: []LogicSignal{}, Functions: []LogicFunction{},
		Variables: []LogicVariable{
			{ID: "matrix", Name: "Matrix", Scope: "level", Type: "array", TypeSchema: &matrixType, Initial: json.RawMessage(`[[4,2,6]]`)},
			{ID: "row", Name: "Row", Scope: "level", Type: "array", TypeSchema: &rowType, Initial: json.RawMessage(`[]`)},
			{ID: "scores", Name: "Scores", Scope: "level", Type: "map", TypeSchema: &mapType, Initial: json.RawMessage(`{"one":1}`)},
			{ID: "updatedScores", Name: "Updated Scores", Scope: "level", Type: "map", TypeSchema: &mapType, Initial: json.RawMessage(`{}`)},
			{ID: "found", Name: "Found", Scope: "level", Type: "boolean", Initial: json.RawMessage(`false`)},
			{ID: "hasThree", Name: "Has Three", Scope: "level", Type: "boolean", Initial: json.RawMessage(`false`)},
		},
		Rules: []LogicRule{authoringRule("start",
			LogicAction{Type: "set", Variable: "level:row", Value: json.RawMessage(`{"kind":"operation","op":"removeAt","args":[{"kind":"operation","op":"append","args":[{"kind":"operation","op":"sort","args":[{"kind":"operation","op":"get","args":[{"kind":"variable","variable":"level:matrix"},0]}]},9]},0]}`)},
			LogicAction{Type: "set", Variable: "level:updatedScores", Value: json.RawMessage(`{"kind":"operation","op":"put","args":[{"kind":"variable","variable":"level:scores"},"three",3]}`)},
			LogicAction{Type: "set", Variable: "level:found", Value: json.RawMessage(`{"kind":"operation","op":"contains","args":[{"kind":"operation","op":"sort","args":[{"kind":"operation","op":"get","args":[{"kind":"variable","variable":"level:matrix"},0]}]},6]}`)},
			LogicAction{Type: "set", Variable: "level:hasThree", Value: json.RawMessage(`{"kind":"operation","op":"hasKey","args":[{"kind":"operation","op":"put","args":[{"kind":"variable","variable":"level:scores"},"three",3]},"three"]}`)},
		)},
	}
	raw := contentProjectBytes(t, project)
	compiled, err := compileSavegameRuntime(raw, "a")
	if err != nil {
		t.Fatal("compile computed collection project:", err)
	}
	scene, err := json.Marshal(compiled.Compiled.Scene)
	if err != nil {
		t.Fatal(err)
	}
	visit, err := seedRuntimeVisit(scene, json.RawMessage(`[]`), "computed_collection", "a", compiled.Compiled)
	if err != nil {
		t.Fatal("seed computed collection visit:", err)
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
		t.Fatal("decode computed collection variables:", err)
	}
	row, ok := got["level:row"].([]any)
	if !ok || len(row) != 3 || row[0] != float64(4) || row[1] != float64(6) || row[2] != float64(9) {
		t.Fatalf("computed array operations did not preserve descriptor and values: %s", gotJSON)
	}
	if got["level:found"] != true || got["level:hasThree"] != true {
		t.Fatalf("computed search/mutation composition failed: %s", gotJSON)
	}
	updatedScores, ok := got["level:updatedScores"].(map[string]any)
	if !ok || updatedScores["one"] != float64(1) || updatedScores["three"] != float64(3) {
		t.Fatalf("computed map result did not preserve its descriptor: %s", gotJSON)
	}
}
