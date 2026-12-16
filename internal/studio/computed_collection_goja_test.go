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
	recordType, err := ParseLogicTypeDescriptor([]byte(`{"version":1,"root":{"kind":"record","fields":[{"name":"label","type":{"kind":"string"}},{"name":"levels","type":{"kind":"array","items":{"kind":"number"}}}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	recordArrayType, err := ParseLogicTypeDescriptor([]byte(`{"version":1,"root":{"kind":"array","items":{"kind":"record","fields":[{"name":"label","type":{"kind":"string"}},{"name":"levels","type":{"kind":"array","items":{"kind":"number"}}}]}}}`))
	if err != nil {
		t.Fatal(err)
	}
	recordMapType, err := ParseLogicTypeDescriptor([]byte(`{"version":1,"root":{"kind":"map","values":{"kind":"record","fields":[{"name":"label","type":{"kind":"string"}},{"name":"levels","type":{"kind":"array","items":{"kind":"number"}}}]}}}`))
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
			{ID: "records", Name: "Records", Scope: "level", Type: "array", TypeSchema: &recordArrayType, Initial: json.RawMessage(`[{"label":"apple","levels":[1]}]`)},
			{ID: "sourceRecord", Name: "Source Record", Scope: "level", Type: "record", TypeSchema: &recordType, Initial: json.RawMessage(`{"label":"herb","levels":[2,3]}`)},
			{ID: "removedRecords", Name: "Removed Records", Scope: "level", Type: "array", TypeSchema: &recordArrayType, Initial: json.RawMessage(`[]`)},
			{ID: "recordIndex", Name: "Record Index", Scope: "level", Type: "number", Initial: json.RawMessage(`0`)},
			{ID: "recordInventory", Name: "Record Inventory", Scope: "level", Type: "map", TypeSchema: &recordMapType, Initial: json.RawMessage(`{}`)},
			{ID: "selectedRecord", Name: "Selected Record", Scope: "level", Type: "record", TypeSchema: &recordType, Initial: json.RawMessage(`{"label":"","levels":[]}`)},
		},
		Rules: []LogicRule{authoringRule("start",
			LogicAction{Type: "set", Variable: "level:row", Value: json.RawMessage(`{"kind":"operation","op":"removeAt","args":[{"kind":"operation","op":"append","args":[{"kind":"operation","op":"sort","args":[{"kind":"operation","op":"get","args":[{"kind":"variable","variable":"level:matrix"},0]}]},9]},0]}`)},
			LogicAction{Type: "set", Variable: "level:updatedScores", Value: json.RawMessage(`{"kind":"operation","op":"put","args":[{"kind":"variable","variable":"level:scores"},"three",3]}`)},
			LogicAction{Type: "set", Variable: "level:found", Value: json.RawMessage(`{"kind":"operation","op":"contains","args":[{"kind":"operation","op":"sort","args":[{"kind":"operation","op":"get","args":[{"kind":"variable","variable":"level:matrix"},0]}]},6]}`)},
			LogicAction{Type: "set", Variable: "level:hasThree", Value: json.RawMessage(`{"kind":"operation","op":"hasKey","args":[{"kind":"operation","op":"put","args":[{"kind":"variable","variable":"level:scores"},"three",3]},"three"]}`)},
			LogicAction{Type: "set", Variable: "level:records", Value: json.RawMessage(`{"kind":"operation","op":"append","args":[{"kind":"variable","variable":"level:records"},{"kind":"variable","variable":"level:sourceRecord"}]}`)},
			LogicAction{Type: "set", Variable: "level:removedRecords", Value: json.RawMessage(`{"kind":"operation","op":"removeAt","args":[{"kind":"variable","variable":"level:records"},0]}`)},
			LogicAction{Type: "set", Variable: "level:recordInventory", Value: json.RawMessage(`{"kind":"operation","op":"put","args":[{"kind":"variable","variable":"level:recordInventory"},"selected",{"kind":"operation","op":"get","args":[{"kind":"variable","variable":"level:removedRecords"},0]}]}`)},
			LogicAction{Type: "set", Variable: "level:selectedRecord", Value: json.RawMessage(`{"kind":"operation","op":"get","args":[{"kind":"variable","variable":"level:recordInventory"},"selected"]}`)},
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
	records, ok := got["level:records"].([]any)
	if !ok || len(records) != 2 || records[1].(map[string]any)["label"] != "herb" {
		t.Fatalf("composite append did not preserve record array values: %s", gotJSON)
	}
	removedRecords, ok := got["level:removedRecords"].([]any)
	if !ok || len(removedRecords) != 1 || removedRecords[0].(map[string]any)["label"] != "herb" {
		t.Fatalf("composite removeAt did not preserve its descriptor and values: %s", gotJSON)
	}
	recordInventory, ok := got["level:recordInventory"].(map[string]any)
	if !ok || recordInventory["selected"].(map[string]any)["label"] != "herb" || got["level:selectedRecord"].(map[string]any)["levels"].([]any)[1] != float64(3) {
		t.Fatalf("composite map put/get did not preserve nested record values: %s", gotJSON)
	}
}
