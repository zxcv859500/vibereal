package studioapp

import (
	"encoding/json"
	"strings"
	"testing"
)

func componentTypeFixture() ComponentTypeDefinition {
	return ComponentTypeDefinition{
		ID:   "health",
		Name: "체력",
		TypeSchema: LogicTypeDescriptor{Version: 1, Root: LogicValueType{Kind: "record", Fields: []LogicValueField{
			{Name: "current", Type: LogicValueType{Kind: "number"}},
			{Name: "tags", Type: LogicValueType{Kind: "array", Items: &LogicValueType{Kind: "string"}}},
		}}},
		Initial: json.RawMessage(`{"current":100,"tags":["enemy"]}`),
	}
}

func TestComponentTypeDefinitionsValidateBoundedDataRecords(t *testing.T) {
	if err := validateComponentTypeDefinitions([]ComponentTypeDefinition{componentTypeFixture()}); err != nil {
		t.Fatal("valid data component rejected:", err)
	}

	invalid := []struct {
		name  string
		edit  func(*ComponentTypeDefinition)
		match string
	}{
		{"reserved ID", func(v *ComponentTypeDefinition) { v.ID = "Render" }, "예약"},
		{"gameplay component ID", func(v *ComponentTypeDefinition) { v.ID = "Gameplay" }, "예약"},
		{"bad default", func(v *ComponentTypeDefinition) { v.Initial = json.RawMessage(`{"current":"many","tags":[]}`) }, "기본값"},
		{"missing record field", func(v *ComponentTypeDefinition) { v.Initial = json.RawMessage(`{"current":100}`) }, "기본값"},
		{"actor leaf", func(v *ComponentTypeDefinition) {
			v.TypeSchema.Root.Fields[0].Type = LogicValueType{Kind: "actor"}
			v.Initial = json.RawMessage(`{"current":null,"tags":["enemy"]}`)
		}, "actor"},
		{"non-record root", func(v *ComponentTypeDefinition) {
			v.TypeSchema.Root = LogicValueType{Kind: "array", Items: &LogicValueType{Kind: "number"}}
			v.Initial = json.RawMessage(`[1]`)
		}, "record"},
	}
	for _, test := range invalid {
		t.Run(test.name, func(t *testing.T) {
			candidate := componentTypeFixture()
			test.edit(&candidate)
			if err := validateComponentTypeDefinitions([]ComponentTypeDefinition{candidate}); err == nil || !strings.Contains(err.Error(), test.match) {
				t.Fatalf("invalid definition was accepted or returned the wrong error: %v", err)
			}
		})
	}
}

func TestComponentTypeDefinitionsRejectDuplicateIDsAndExcessCount(t *testing.T) {
	first := componentTypeFixture()
	second := componentTypeFixture()
	second.Name = "다른 이름"
	if err := validateComponentTypeDefinitions([]ComponentTypeDefinition{first, second}); err == nil || !strings.Contains(err.Error(), "중복") {
		t.Fatalf("duplicate component type accepted: %v", err)
	}
	tooMany := make([]ComponentTypeDefinition, maxComponentTypeDefinitions+1)
	if err := validateComponentTypeDefinitions(tooMany); err == nil || !strings.Contains(err.Error(), "32개") {
		t.Fatalf("component type count was not bounded: %v", err)
	}
}

func TestComponentTypeDefinitionJSONIsStrict(t *testing.T) {
	valid := `{"id":"health","name":"체력","typeSchema":{"version":1,"root":{"kind":"record","fields":[{"name":"current","type":{"kind":"number"}}]}},"initial":{"current":100}}`
	var definition ComponentTypeDefinition
	if err := json.Unmarshal([]byte(valid), &definition); err != nil {
		t.Fatal("valid definition did not decode:", err)
	}
	if err := validateComponentTypeDefinitions([]ComponentTypeDefinition{definition}); err != nil {
		t.Fatal("decoded definition did not validate:", err)
	}
	for _, raw := range []string{
		strings.Replace(valid, `"name":"체력"`, `"name":"체력","script":"return true"`, 1),
		strings.Replace(valid, `"name":"체력"`, `"name":"체력","name":"다른 이름"`, 1),
		strings.Replace(valid, `"initial":{"current":100}`, `"initial":null`, 1),
	} {
		if err := json.Unmarshal([]byte(raw), &definition); err == nil {
			t.Fatalf("invalid definition JSON accepted: %s", raw)
		}
	}
}
