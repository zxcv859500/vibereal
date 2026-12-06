package studioapp

import (
	"encoding/json"
	"testing"
)

func TestVersionEightCompositeFunctionActualCompiledGoja(t *testing.T) {
	matrixType, err := ParseLogicTypeDescriptor([]byte(`{"version":1,"root":{"kind":"array","items":{"kind":"array","items":{"kind":"number"}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	rowType, err := ParseLogicTypeDescriptor([]byte(`{"version":1,"root":{"kind":"array","items":{"kind":"number"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	project := authoringProject()
	project.Version = 13
	project.Levels[0].Scene.Logic = &GameplayLogic{
		Version: 8, Signals: []LogicSignal{}, Functions: []LogicFunction{
			{
				ID: "read-row", Name: "Read Row", ReturnType: "array", ReturnSchema: &rowType,
				Parameters: []LogicParameter{{ID: "matrix", Name: "Matrix", Type: "array", TypeSchema: &matrixType}},
				Locals:     []LogicLocal{{ID: "row", Name: "Row", Type: "array", TypeSchema: &rowType, Initial: json.RawMessage(`[]`)}},
				Actions: []LogicAction{
					{Type: "set", Variable: "local:row", Value: json.RawMessage(`{"kind":"operation","op":"get","args":[{"kind":"parameter","parameter":"matrix"},0]}`)},
					{Type: "return", Value: json.RawMessage(`{"kind":"variable","variable":"local:row"}`)},
				},
			},
		},
		Variables: []LogicVariable{
			{ID: "matrix", Name: "Matrix", Scope: "level", Type: "array", TypeSchema: &matrixType, Initial: json.RawMessage(`[[4,9],[2]]`)},
			{ID: "row", Name: "Row", Scope: "level", Type: "array", TypeSchema: &rowType, Initial: json.RawMessage(`[]`)},
		},
		Rules: []LogicRule{authoringRule("start", LogicAction{
			Type: "call", Function: "read-row", Result: "level:row",
			Arguments: []LogicArgument{{Parameter: "matrix", Value: json.RawMessage(`{"kind":"variable","variable":"level:matrix"}`)}},
		})},
	}
	raw := contentProjectBytes(t, project)
	compiled, err := compileSavegameRuntime(raw, "a")
	if err != nil {
		t.Fatal("compile composite function project:", err)
	}
	scene, err := json.Marshal(compiled.Compiled.Scene)
	if err != nil {
		t.Fatal(err)
	}
	visit, err := seedRuntimeVisit(scene, json.RawMessage(`[]`), "composite_function", "a", compiled.Compiled)
	if err != nil {
		t.Fatal("seed composite function visit:", err)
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
		t.Fatal("decode composite function variables:", err)
	}
	row, ok := got["level:row"].([]any)
	if !ok || len(row) != 2 || row[0] != float64(4) || row[1] != float64(9) {
		t.Fatalf("composite function parameter/local/return did not preserve the array descriptor: %s", gotJSON)
	}

	wrongResult := project
	wrongResult.Levels = append([]Level(nil), project.Levels...)
	wrongResult.Levels[0].Scene.Logic = cloneLogic(project.Levels[0].Scene.Logic)
	wrongResult.Levels[0].Scene.Logic.Variables[1].TypeSchema = &matrixType
	if _, err := compileSavegameRuntime(contentProjectBytes(t, wrongResult), "a"); err == nil {
		t.Fatal("function result with a different collection descriptor was accepted")
	}
}
