package studioapp

import (
	"encoding/json"
	"testing"
)

func TestVersionEightMapIterationActualCompiledGoja(t *testing.T) {
	mapType, err := ParseLogicTypeDescriptor([]byte(`{"version":1,"root":{"kind":"map","values":{"kind":"array","items":{"kind":"number"}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	rowType, err := ParseLogicTypeDescriptor([]byte(`{"version":1,"root":{"kind":"array","items":{"kind":"number"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	matrixType, err := ParseLogicTypeDescriptor([]byte(`{"version":1,"root":{"kind":"array","items":{"kind":"array","items":{"kind":"number"}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	project := authoringProject()
	project.Version = 13
	project.Levels[0].Scene.Logic = &GameplayLogic{
		Version: 8, Signals: []LogicSignal{}, Functions: []LogicFunction{},
		Variables: []LogicVariable{
			{ID: "scores", Name: "Scores", Scope: "level", Type: "map", TypeSchema: &mapType, Initial: json.RawMessage(`{"z":[3,30],"a":[1,10],"m":[2,20]}`)},
			{ID: "matrix", Name: "Matrix", Scope: "level", Type: "array", TypeSchema: &matrixType, Initial: json.RawMessage(`[[4,9],[2]]`)},
			{ID: "key", Name: "Key", Scope: "level", Type: "string", Initial: json.RawMessage(`""`)},
			{ID: "item", Name: "Value", Scope: "level", Type: "array", TypeSchema: &rowType, Initial: json.RawMessage(`[]`)},
			{ID: "index", Name: "Index", Scope: "level", Type: "number", Initial: json.RawMessage(`0`)},
			{ID: "first", Name: "First", Scope: "level", Type: "number", Initial: json.RawMessage(`0`)},
			{ID: "rowLength", Name: "Row Length", Scope: "level", Type: "number", Initial: json.RawMessage(`0`)},
			{ID: "nestedValue", Name: "Nested Value", Scope: "level", Type: "number", Initial: json.RawMessage(`0`)},
			{ID: "sum", Name: "Sum", Scope: "level", Type: "number", Initial: json.RawMessage(`0`)},
		},
		Rules: []LogicRule{authoringRule("mapIteration", LogicAction{Type: "forEach", Variable: "level:scores", KeyVariable: "level:key",
			ItemVariable: "level:item", IndexVariable: "level:index", Actions: []LogicAction{
				{Type: "set", Variable: "level:first", Value: json.RawMessage(`{"kind":"operation","op":"get","args":[{"kind":"variable","variable":"level:item"},0]}`)},
				{Type: "add", Variable: "level:sum", Value: json.RawMessage(`{"kind":"variable","variable":"level:first"}`)},
			}},
			LogicAction{Type: "set", Variable: "level:rowLength", Value: json.RawMessage(`{"kind":"operation","op":"length","args":[{"kind":"operation","op":"get","args":[{"kind":"variable","variable":"level:matrix"},0]}]}`)},
			LogicAction{Type: "set", Variable: "level:nestedValue", Value: json.RawMessage(`{"kind":"operation","op":"get","args":[{"kind":"operation","op":"get","args":[{"kind":"variable","variable":"level:matrix"},0]},1]}`)},
		)},
	}
	raw := contentProjectBytes(t, project)
	compiled, err := compileSavegameRuntime(raw, "a")
	if err != nil {
		t.Fatal("compile map iteration project:", err)
	}
	scene, err := json.Marshal(compiled.Compiled.Scene)
	if err != nil {
		t.Fatal(err)
	}
	visit, err := seedRuntimeVisit(scene, json.RawMessage(`[]`), "map_iteration", "a", compiled.Compiled)
	if err != nil {
		t.Fatal("seed map iteration visit:", err)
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
		t.Fatal("decode compiled runtime variables:", err)
	}
	if got["level:sum"] != float64(6) || got["level:key"] != "z" || got["level:first"] != float64(3) || got["level:index"] != float64(2) || got["level:rowLength"] != float64(2) || got["level:nestedValue"] != float64(9) {
		t.Fatalf("compiled map iteration did not snapshot sorted entries: %s", gotJSON)
	}
	row, ok := got["level:item"].([]any)
	if !ok || len(row) != 2 || row[0] != float64(3) || row[1] != float64(30) {
		t.Fatalf("compiled map iteration did not bind its nested descriptor value: %s", gotJSON)
	}
}
