package studioapp

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

type logicTypeFixture struct {
	Name   string          `json:"name"`
	Schema json.RawMessage `json:"schema"`
	Value  json.RawMessage `json:"value"`
}

func TestLogicTypeDescriptorsAndValuesShareContractFixtures(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/logic-type-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixtures struct {
		Valid          []logicTypeFixture `json:"valid"`
		InvalidSchemas []logicTypeFixture `json:"invalidSchemas"`
		InvalidValues  []logicTypeFixture `json:"invalidValues"`
	}
	if err := json.Unmarshal(raw, &fixtures); err != nil {
		t.Fatal(err)
	}
	for _, fixture := range fixtures.Valid {
		t.Run("valid/"+fixture.Name, func(t *testing.T) {
			descriptor, err := ParseLogicTypeDescriptor(fixture.Schema)
			if err != nil {
				t.Fatal("parse descriptor:", err)
			}
			if err := descriptor.ValidateValue(fixture.Value); err != nil {
				t.Fatal("validate value:", err)
			}
		})
	}
	for _, fixture := range fixtures.InvalidSchemas {
		t.Run("invalid-schema/"+fixture.Name, func(t *testing.T) {
			if _, err := ParseLogicTypeDescriptor(fixture.Schema); err == nil {
				t.Fatal("invalid type descriptor was accepted")
			}
		})
	}
	for _, fixture := range fixtures.InvalidValues {
		t.Run("invalid-value/"+fixture.Name, func(t *testing.T) {
			descriptor, err := ParseLogicTypeDescriptor(fixture.Schema)
			if err != nil {
				t.Fatal("parse descriptor:", err)
			}
			if err := descriptor.ValidateValue(fixture.Value); err == nil {
				t.Fatal("value outside the descriptor was accepted")
			}
		})
	}
}

func TestNestedActorReferencesValidateAndAuthoredInitialsRemainNull(t *testing.T) {
	descriptor, err := ParseLogicTypeDescriptor([]byte(`{"version":1,"root":{"kind":"record","fields":[{"name":"targets","type":{"kind":"array","items":{"kind":"actor"}}},{"name":"byName","type":{"kind":"map","values":{"kind":"actor"}}}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	valid := json.RawMessage(`{"targets":[null,{"session":"run","levelId":"room","actorId":"door","generation":0}],"byName":{"door":{"session":"run","levelId":"room","actorId":"door","generation":0}}}`)
	if err := descriptor.ValidateValue(valid); err != nil {
		t.Fatalf("valid nested actor references: %v", err)
	}
	if err := descriptor.ValidateInitialValue(json.RawMessage(`{"targets":[null,null],"byName":{}}`)); err != nil {
		t.Fatalf("null authored actor defaults: %v", err)
	}
	if err := descriptor.ValidateInitialValue(valid); err == nil {
		t.Fatal("persisted session reference was accepted as an authored initial")
	}
	for _, bad := range []string{
		`{"targets":[{"session":"run","levelId":"room","actorId":"door","generation":0,"extra":true}],"byName":{}}`,
		`{"targets":[{"session":"run","levelId":"room","actorId":"door","generation":-1}],"byName":{}}`,
	} {
		if err := descriptor.ValidateValue(json.RawMessage(bad)); err == nil {
			t.Fatalf("malformed nested actor reference was accepted: %s", bad)
		}
	}
}

func TestGameCollectionVariableDescriptorMustMatchAcrossLevels(t *testing.T) {
	numberMap := LogicTypeDescriptor{Version: 1, Root: LogicValueType{Kind: "map", Values: &LogicValueType{Kind: "number"}}}
	stringMap := LogicTypeDescriptor{Version: 1, Root: LogicValueType{Kind: "map", Values: &LogicValueType{Kind: "string"}}}
	first := behaviorScene(t)
	first.Version = 12
	first.Logic.Version = 8
	first.Logic.Signals = []LogicSignal{}
	first.Logic.Functions = []LogicFunction{}
	first.Logic.Variables = append(first.Logic.Variables, LogicVariable{ID: "shared-map", Name: "공유 맵", Scope: "game", Type: "map", TypeSchema: &numberMap, Initial: json.RawMessage(`{}`)})
	second := first
	second.Logic = cloneLogic(first.Logic)
	for index := range second.Logic.Variables {
		if second.Logic.Variables[index].ID == "shared-map" {
			second.Logic.Variables[index].TypeSchema = &stringMap
		}
	}
	project := singleLevel(first)
	project.Version = 13
	project.Levels = append(project.Levels, Level{ID: "other", Scene: second})
	if err := project.validate(); err == nil {
		t.Fatal("game-scoped maps with different value descriptors were accepted across levels")
	}
}

func TestLogicTypeDescriptorAndValuesEnforceBudgetsAndStrictJSON(t *testing.T) {
	if _, err := ParseLogicTypeDescriptor([]byte(`{"version":1,"version":1,"root":{"kind":"number"}}`)); err == nil {
		t.Fatal("duplicate descriptor field was accepted")
	}
	if _, err := ParseLogicTypeDescriptor([]byte(`{"version":1,"root":{"kind":"number"}} {}`)); err == nil {
		t.Fatal("trailing descriptor JSON was accepted")
	}
	deep := LogicValueType{Kind: "number"}
	for i := 0; i < logicTypeMaxDepth; i++ {
		deep = LogicValueType{Kind: "array", Items: &deep}
	}
	if err := (LogicTypeDescriptor{Version: 1, Root: deep}).Validate(); err == nil {
		t.Fatal("descriptor deeper than the bounded schema depth was accepted")
	}
	descriptor, err := ParseLogicTypeDescriptor([]byte(`{"version":1,"root":{"kind":"array","items":{"kind":"number"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	tooMany := make([]string, logicTypeMaxElements+1)
	for i := range tooMany {
		tooMany[i] = "0"
	}
	if err := descriptor.ValidateValue(json.RawMessage("[" + strings.Join(tooMany, ",") + "]")); err == nil {
		t.Fatal("array larger than the element limit was accepted")
	}
	if err := descriptor.ValidateValue(json.RawMessage(`[0] true`)); err == nil {
		t.Fatal("trailing value JSON was accepted")
	}
	mapDescriptor, err := ParseLogicTypeDescriptor([]byte(`{"version":1,"root":{"kind":"map","values":{"kind":"number"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := mapDescriptor.ValidateValue(json.RawMessage(`{"score":1,"score":2}`)); err == nil {
		t.Fatal("duplicate nested value key was accepted")
	}
}

func TestCompositeVariablesValidateInVersionEightAndPreserveDescriptorOnCheckpointProjection(t *testing.T) {
	descriptor, err := ParseLogicTypeDescriptor([]byte(`{"version":1,"root":{"kind":"record","fields":[{"name":"slots","type":{"kind":"array","items":{"kind":"string"}}}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	s := behaviorScene(t)
	s.Version = 12
	s.Logic.Version = 8
	s.Logic.Signals = []LogicSignal{}
	s.Logic.Functions = []LogicFunction{}
	s.Logic.Variables = append(s.Logic.Variables, LogicVariable{
		ID: "inventory", Name: "인벤토리", Scope: "level", Type: "record", TypeSchema: &descriptor,
		Initial: json.RawMessage(`{"slots":[]}`),
	})
	s.Logic.Rules[0].Actions = []LogicAction{{Type: "set", Variable: "level:inventory", Value: json.RawMessage(`{"kind":"literal","value":{"slots":["key"]}}`)}}
	ctx := &AuthoringContext{ProjectVersion: 13, Prefabs: []PrefabDefinition{}}
	if err := s.validateWithAuthoring([]LogicFunction{}, ctx); err != nil {
		t.Fatalf("valid version-eight composite variable: %v", err)
	}

	badValue := s
	badValue.Logic = cloneLogic(s.Logic)
	badValue.Logic.Rules[0].Actions[0].Value = json.RawMessage(`{"kind":"literal","value":{"slots":[false]}}`)
	if err := badValue.validateWithAuthoring([]LogicFunction{}, ctx); err == nil {
		t.Fatal("composite literal outside the declared element type was accepted")
	}
	compositeCondition := s
	compositeCondition.Logic = cloneLogic(s.Logic)
	compositeCondition.Logic.Rules[0].Conditions = []LogicCondition{{
		Variable: "level:inventory", Op: "eq", Value: json.RawMessage(`{"kind":"literal","value":{"slots":[]}}`),
	}}
	if err := compositeCondition.validateWithAuthoring([]LogicFunction{}, ctx); err != nil {
		t.Fatalf("valid composite literal condition: %v", err)
	}

	badCondition := compositeCondition
	badCondition.Logic = cloneLogic(compositeCondition.Logic)
	otherDescriptor, err := ParseLogicTypeDescriptor([]byte(`{"version":1,"root":{"kind":"record","fields":[{"name":"slots","type":{"kind":"array","items":{"kind":"number"}}}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	badCondition.Logic.Variables = append(badCondition.Logic.Variables, LogicVariable{
		ID: "otherInventory", Name: "다른 인벤토리", Scope: "level", Type: "record", TypeSchema: &otherDescriptor,
		Initial: json.RawMessage(`{"slots":[1]}`),
	})
	badCondition.Logic.Rules[0].Conditions[0].Value = json.RawMessage(`{"kind":"variable","variable":"level:otherInventory"}`)
	if err := badCondition.validateWithAuthoring([]LogicFunction{}, ctx); err == nil {
		t.Fatal("composite condition with a mismatched descriptor was accepted")
	}

	oldProject := s
	oldProject.Logic = cloneLogic(s.Logic)
	if err := oldProject.validateWithAuthoring([]LogicFunction{}, &AuthoringContext{ProjectVersion: 12, Prefabs: []PrefabDefinition{}}); err == nil {
		t.Fatal("version-eight composite variables were accepted by project twelve")
	}

	project := singleLevel(s)
	project.Version = 13
	project.Levels[0].Scene.Version = 12
	project.Levels[0].Scene.Logic = cloneLogic(s.Logic)
	projectBytes, err := project.portable()
	if err != nil {
		t.Fatalf("serialize project thirteen composite variable: %v", err)
	}
	reopened, err := parseProject(projectBytes)
	if err != nil {
		t.Fatalf("reopen project thirteen composite variable: %v", err)
	}
	if reopened.Levels[0].Scene.Logic.Variables[len(reopened.Levels[0].Scene.Logic.Variables)-1].TypeSchema == nil {
		t.Fatal("project round trip dropped typeSchema")
	}
	resolved, err := project.resolvePrefabLevel(project.StartLevelID)
	if err != nil {
		t.Fatalf("resolve composite checkpoint project: %v", err)
	}
	prepared, err := compileSavegameRuntimeFromResolved(project, "content", project.StartLevelID, resolved)
	if err != nil {
		t.Fatalf("compile composite checkpoint declarations: %v", err)
	}
	basis, err := compileSavegameBasisInputsFromRuntime(prepared)
	if err != nil {
		t.Fatalf("project composite checkpoint declarations: %v", err)
	}
	declarations := basis.Declarations.Levels[0].World.Variables
	var found *savegameVariableDeclarationInput
	for i := range declarations {
		if declarations[i].ID == "inventory" {
			found = &declarations[i]
			break
		}
	}
	if found == nil || found.TypeSchema == nil || found.TypeSchema.Root.Kind != "record" {
		t.Fatal("checkpoint declaration projection dropped the composite descriptor")
	}
	page, err := (&studio{files: os.DirFS("../../web")}).playerHTML("복합 변수", map[string]any{})
	if err != nil {
		t.Fatalf("build standalone runtime template: %v", err)
	}
	if strings.Contains(page, "@@VALUE_TYPES@@") || strings.Count(page, "globalThis.VibeValueTypes=api") != 2 {
		t.Fatal("standalone runtime worker/main omitted the composite value validator")
	}
}

func TestVersionEightLengthExpressionAcceptsOnlyTypedArrayAndMapVariables(t *testing.T) {
	array, err := ParseLogicTypeDescriptor([]byte(`{"version":1,"root":{"kind":"array","items":{"kind":"string"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	mapType, err := ParseLogicTypeDescriptor([]byte(`{"version":1,"root":{"kind":"map","values":{"kind":"number"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	record, err := ParseLogicTypeDescriptor([]byte(`{"version":1,"root":{"kind":"record","fields":[{"name":"items","type":{"kind":"array","items":{"kind":"string"}}}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	variables := map[string]LogicVariable{
		"level:items":    {ID: "items", Name: "아이템", Scope: "level", Type: "array", TypeSchema: &array},
		"level:counts":   {ID: "counts", Name: "개수", Scope: "level", Type: "map", TypeSchema: &mapType},
		"level:record":   {ID: "record", Name: "기록", Scope: "level", Type: "record", TypeSchema: &record},
		"level:untyped":  {ID: "untyped", Name: "설명 없는 배열", Scope: "level", Type: "array"},
		"level:quantity": {ID: "quantity", Name: "수량", Scope: "level", Type: "number"},
	}
	ctx := expressionContext{Version: 8, Variables: variables}
	for _, key := range []string{"level:items", "level:counts"} {
		raw := json.RawMessage(`{"kind":"operation","op":"length","args":[{"kind":"variable","variable":"` + key + `"}]}`)
		got, err := ctx.infer(raw)
		if err != nil || got.Kind != "number" {
			t.Fatalf("length(%s) = %#v, %v", key, got, err)
		}
		if err := ctx.check(raw, variables["level:quantity"], false); err != nil {
			t.Fatalf("length(%s) did not assign to number: %v", key, err)
		}
	}
	s := behaviorScene(t)
	s.Version = 12
	s.Logic.Version = 8
	s.Logic.Signals = []LogicSignal{}
	s.Logic.Functions = []LogicFunction{}
	s.Logic.Variables = append(s.Logic.Variables,
		LogicVariable{ID: "items", Name: "아이템", Scope: "level", Type: "array", TypeSchema: &array, Initial: json.RawMessage(`["key","map"]`)},
		LogicVariable{ID: "scores", Name: "점수", Scope: "level", Type: "map", TypeSchema: &mapType, Initial: json.RawMessage(`{"one":1,"two":2}`)},
		LogicVariable{ID: "length", Name: "길이", Scope: "level", Type: "number", Initial: json.RawMessage(`0`)},
	)
	s.Logic.Rules[0].Actions = []LogicAction{{Type: "set", Variable: "level:length", Value: json.RawMessage(`{"kind":"operation","op":"length","args":[{"kind":"variable","variable":"level:items"}]}`)}}
	authoring := &AuthoringContext{ProjectVersion: 13, Prefabs: []PrefabDefinition{}}
	if err := s.validateWithAuthoring([]LogicFunction{}, authoring); err != nil {
		t.Fatalf("valid version-eight scene length expression: %v", err)
	}
	for _, tc := range []struct {
		name    string
		version int
		value   string
	}{
		{"old-version", 7, `{"kind":"operation","op":"length","args":[{"kind":"variable","variable":"level:items"}]}`},
		{"record", 8, `{"kind":"operation","op":"length","args":[{"kind":"variable","variable":"level:record"}]}`},
		{"scalar", 8, `{"kind":"operation","op":"length","args":[{"kind":"variable","variable":"level:quantity"}]}`},
		{"missing-variable", 8, `{"kind":"operation","op":"length","args":[{"kind":"variable","variable":"level:missing"}]}`},
		{"missing-descriptor", 8, `{"kind":"operation","op":"length","args":[{"kind":"variable","variable":"level:untyped"}]}`},
		{"literal", 8, `{"kind":"operation","op":"length","args":[{"kind":"literal","value":1}]}`},
		{"nested-expression", 8, `{"kind":"operation","op":"length","args":[{"kind":"operation","op":"concat","args":["a","b"]}]}`},
		{"wrong-arity", 8, `{"kind":"operation","op":"length","args":[]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			candidate := ctx
			candidate.Version = tc.version
			if _, err := candidate.infer(json.RawMessage(tc.value)); err == nil {
				t.Fatalf("invalid length expression accepted: %s", tc.value)
			}
		})
	}
}

func TestVersionEightGetExpressionReadsTypedArrayAndMapEntries(t *testing.T) {
	array, err := ParseLogicTypeDescriptor([]byte(`{"version":1,"root":{"kind":"array","items":{"kind":"string"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	mapType, err := ParseLogicTypeDescriptor([]byte(`{"version":1,"root":{"kind":"map","values":{"kind":"number"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	nested, err := ParseLogicTypeDescriptor([]byte(`{"version":1,"root":{"kind":"array","items":{"kind":"array","items":{"kind":"number"}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	row, err := ParseLogicTypeDescriptor([]byte(`{"version":1,"root":{"kind":"array","items":{"kind":"number"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	record, err := ParseLogicTypeDescriptor([]byte(`{"version":1,"root":{"kind":"record","fields":[{"name":"items","type":{"kind":"array","items":{"kind":"string"}}}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	variables := map[string]LogicVariable{
		"level:items":    {ID: "items", Name: "아이템", Scope: "level", Type: "array", TypeSchema: &array},
		"level:scores":   {ID: "scores", Name: "점수", Scope: "level", Type: "map", TypeSchema: &mapType},
		"level:nested":   {ID: "nested", Name: "중첩", Scope: "level", Type: "array", TypeSchema: &nested},
		"level:row":      {ID: "row", Name: "행", Scope: "level", Type: "array", TypeSchema: &row},
		"level:record":   {ID: "record", Name: "기록", Scope: "level", Type: "record", TypeSchema: &record},
		"level:quantity": {ID: "quantity", Name: "수량", Scope: "level", Type: "number"},
		"level:label":    {ID: "label", Name: "표시", Scope: "level", Type: "string"},
	}
	ctx := expressionContext{Version: 8, Variables: variables}
	for _, tc := range []struct {
		value, result string
	}{
		{`{"kind":"operation","op":"get","args":[{"kind":"variable","variable":"level:items"},0]}`, "string"},
		{`{"kind":"operation","op":"get","args":[{"kind":"variable","variable":"level:scores"},"coins"]}`, "number"},
		{`{"kind":"operation","op":"get","args":[{"kind":"variable","variable":"level:nested"},0]}`, "array"},
		{`{"kind":"operation","op":"get","args":[{"kind":"operation","op":"get","args":[{"kind":"variable","variable":"level:nested"},0]},0]}`, "number"},
	} {
		got, err := ctx.infer(json.RawMessage(tc.value))
		if err != nil || got.Kind != tc.result {
			t.Fatalf("get expression = %#v, %v; expected %s", got, err, tc.result)
		}
		destination := variables["level:label"]
		if tc.result == "number" {
			destination = variables["level:quantity"]
		} else if tc.result == "array" {
			destination = variables["level:row"]
		}
		if err := ctx.check(json.RawMessage(tc.value), destination, false); err != nil {
			t.Fatalf("get result did not assign to %s: %v", tc.result, err)
		}
	}
	computedLength := json.RawMessage(`{"kind":"operation","op":"length","args":[{"kind":"operation","op":"get","args":[{"kind":"variable","variable":"level:nested"},0]}]}`)
	if got, err := ctx.infer(computedLength); err != nil || got.Kind != "number" {
		t.Fatalf("length(get(nested, 0)) = %#v, %v", got, err)
	}
	for _, tc := range []struct {
		name    string
		version int
		value   string
	}{
		{"old-version", 7, `{"kind":"operation","op":"get","args":[{"kind":"variable","variable":"level:items"},0]}`},
		{"record", 8, `{"kind":"operation","op":"get","args":[{"kind":"variable","variable":"level:record"},0]}`},
		{"array-key-type", 8, `{"kind":"operation","op":"get","args":[{"kind":"variable","variable":"level:items"},"zero"]}`},
		{"map-index-type", 8, `{"kind":"operation","op":"get","args":[{"kind":"variable","variable":"level:scores"},0]}`},
		{"computed-collection", 8, `{"kind":"operation","op":"get","args":[{"kind":"operation","op":"length","args":[{"kind":"variable","variable":"level:items"}]},0]}`},
		{"wrong-arity", 8, `{"kind":"operation","op":"get","args":[{"kind":"variable","variable":"level:items"}]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			candidate := ctx
			candidate.Version = tc.version
			if _, err := candidate.infer(json.RawMessage(tc.value)); err == nil {
				t.Fatalf("invalid get expression accepted: %s", tc.value)
			}
		})
	}
}

func TestVersionEightArrayMutationExpressionsPreserveTheirDescriptor(t *testing.T) {
	array, err := ParseLogicTypeDescriptor([]byte(`{"version":1,"root":{"kind":"array","items":{"kind":"string"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	mapType, err := ParseLogicTypeDescriptor([]byte(`{"version":1,"root":{"kind":"map","values":{"kind":"string"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	nested, err := ParseLogicTypeDescriptor([]byte(`{"version":1,"root":{"kind":"array","items":{"kind":"array","items":{"kind":"number"}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	variables := map[string]LogicVariable{
		"level:items":  {ID: "items", Name: "아이템", Scope: "level", Type: "array", TypeSchema: &array},
		"level:lookup": {ID: "lookup", Name: "조회", Scope: "level", Type: "map", TypeSchema: &mapType},
		"level:nested": {ID: "nested", Name: "중첩", Scope: "level", Type: "array", TypeSchema: &nested},
		"level:row":    {ID: "row", Name: "행", Scope: "level", Type: "array", TypeSchema: &LogicTypeDescriptor{Version: 1, Root: LogicValueType{Kind: "array", Items: &LogicValueType{Kind: "number"}}}},
		"level:label":  {ID: "label", Name: "표시", Scope: "level", Type: "string"},
	}
	ctx := expressionContext{Version: 8, Variables: variables}
	for _, raw := range []string{
		`{"kind":"operation","op":"append","args":[{"kind":"variable","variable":"level:items"},"new"]}`,
		`{"kind":"operation","op":"removeAt","args":[{"kind":"variable","variable":"level:items"},0]}`,
	} {
		got, err := ctx.infer(json.RawMessage(raw))
		if err != nil || got.Kind != "array" || !reflect.DeepEqual(got.TypeSchema, &array) {
			t.Fatalf("array mutation inferred %#v, %v", got, err)
		}
		if err := ctx.check(json.RawMessage(raw), variables["level:items"], false); err != nil {
			t.Fatalf("valid array mutation did not preserve descriptor: %v", err)
		}
	}
	for _, raw := range []string{
		`{"kind":"operation","op":"append","args":[{"kind":"variable","variable":"level:nested"},{"kind":"operation","op":"get","args":[{"kind":"variable","variable":"level:nested"},0]}]}`,
		`{"kind":"operation","op":"removeAt","args":[{"kind":"variable","variable":"level:nested"},0]}`,
	} {
		got, err := ctx.infer(json.RawMessage(raw))
		if err != nil || got.Kind != "array" || !reflect.DeepEqual(got.TypeSchema, &nested) {
			t.Fatalf("composite array mutation inferred %#v, %v", got, err)
		}
		if err := ctx.check(json.RawMessage(raw), variables["level:nested"], false); err != nil {
			t.Fatalf("valid composite array mutation did not preserve descriptor: %v", err)
		}
	}
	for _, tc := range []struct {
		name    string
		version int
		value   string
	}{
		{"old-version", 7, `{"kind":"operation","op":"append","args":[{"kind":"variable","variable":"level:items"},"new"]}`},
		{"map", 8, `{"kind":"operation","op":"append","args":[{"kind":"variable","variable":"level:lookup"},"new"]}`},
		{"nested-element-wrong-descriptor", 8, `{"kind":"operation","op":"append","args":[{"kind":"variable","variable":"level:nested"},{"kind":"variable","variable":"level:items"}]}`},
		{"wrong-append-type", 8, `{"kind":"operation","op":"append","args":[{"kind":"variable","variable":"level:items"},1]}`},
		{"wrong-remove-index", 8, `{"kind":"operation","op":"removeAt","args":[{"kind":"variable","variable":"level:items"},"zero"]}`},
		{"computed-collection", 8, `{"kind":"operation","op":"append","args":[{"kind":"variable","variable":"level:items"},"new"]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			candidate := ctx
			candidate.Version = tc.version
			value := tc.value
			if tc.name == "computed-collection" {
				value = `{"kind":"operation","op":"append","args":[{"kind":"operation","op":"length","args":[{"kind":"variable","variable":"level:items"}]},"new"]}`
			}
			if _, err := candidate.infer(json.RawMessage(value)); err == nil {
				t.Fatalf("invalid array mutation accepted: %s", value)
			}
		})
	}
}

func TestVersionEightMapMutationExpressionsPreserveTheirDescriptor(t *testing.T) {
	mapType, err := ParseLogicTypeDescriptor([]byte(`{"version":1,"root":{"kind":"map","values":{"kind":"number"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	array, err := ParseLogicTypeDescriptor([]byte(`{"version":1,"root":{"kind":"array","items":{"kind":"number"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	textArray, err := ParseLogicTypeDescriptor([]byte(`{"version":1,"root":{"kind":"array","items":{"kind":"string"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	nested, err := ParseLogicTypeDescriptor([]byte(`{"version":1,"root":{"kind":"map","values":{"kind":"array","items":{"kind":"number"}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	variables := map[string]LogicVariable{
		"level:scores":   {ID: "scores", Name: "점수", Scope: "level", Type: "map", TypeSchema: &mapType},
		"level:items":    {ID: "items", Name: "아이템", Scope: "level", Type: "array", TypeSchema: &array},
		"level:nested":   {ID: "nested", Name: "중첩", Scope: "level", Type: "map", TypeSchema: &nested},
		"level:row":      {ID: "row", Name: "행", Scope: "level", Type: "array", TypeSchema: &LogicTypeDescriptor{Version: 1, Root: LogicValueType{Kind: "array", Items: &LogicValueType{Kind: "number"}}}},
		"level:labels":   {ID: "labels", Name: "표시들", Scope: "level", Type: "array", TypeSchema: &textArray},
		"level:quantity": {ID: "quantity", Name: "수량", Scope: "level", Type: "number"},
	}
	ctx := expressionContext{Version: 8, Variables: variables}
	for _, raw := range []string{
		`{"kind":"operation","op":"put","args":[{"kind":"variable","variable":"level:scores"},"coins",3]}`,
		`{"kind":"operation","op":"delete","args":[{"kind":"variable","variable":"level:scores"},"coins"]}`,
	} {
		got, err := ctx.infer(json.RawMessage(raw))
		if err != nil || got.Kind != "map" || !reflect.DeepEqual(got.TypeSchema, &mapType) {
			t.Fatalf("map mutation inferred %#v, %v", got, err)
		}
		if err := ctx.check(json.RawMessage(raw), variables["level:scores"], false); err != nil {
			t.Fatalf("valid map mutation did not preserve descriptor: %v", err)
		}
	}
	for _, raw := range []string{
		`{"kind":"operation","op":"put","args":[{"kind":"variable","variable":"level:nested"},"coins",{"kind":"variable","variable":"level:row"}]}`,
	} {
		got, err := ctx.infer(json.RawMessage(raw))
		if err != nil || got.Kind != "map" || !reflect.DeepEqual(got.TypeSchema, &nested) {
			t.Fatalf("composite map mutation inferred %#v, %v", got, err)
		}
		if err := ctx.check(json.RawMessage(raw), variables["level:nested"], false); err != nil {
			t.Fatalf("valid composite map mutation did not preserve descriptor: %v", err)
		}
	}
	for _, tc := range []struct {
		name    string
		version int
		value   string
	}{
		{"old-version", 7, `{"kind":"operation","op":"put","args":[{"kind":"variable","variable":"level:scores"},"coins",3]}`},
		{"array", 8, `{"kind":"operation","op":"put","args":[{"kind":"variable","variable":"level:items"},"coins",3]}`},
		{"nested-value-wrong-descriptor", 8, `{"kind":"operation","op":"put","args":[{"kind":"variable","variable":"level:nested"},"coins",{"kind":"variable","variable":"level:labels"}]}`},
		{"wrong-key-type", 8, `{"kind":"operation","op":"delete","args":[{"kind":"variable","variable":"level:scores"},1]}`},
		{"wrong-value-type", 8, `{"kind":"operation","op":"put","args":[{"kind":"variable","variable":"level:scores"},"coins","three"]}`},
		{"wrong-arity", 8, `{"kind":"operation","op":"put","args":[{"kind":"variable","variable":"level:scores"},"coins"]}`},
		{"computed-map", 8, `{"kind":"operation","op":"put","args":[{"kind":"operation","op":"length","args":[{"kind":"variable","variable":"level:scores"}]},"coins",3]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			candidate := ctx
			candidate.Version = tc.version
			if _, err := candidate.infer(json.RawMessage(tc.value)); err == nil {
				t.Fatalf("invalid map mutation accepted: %s", tc.value)
			}
		})
	}
}

func TestVersionEightCollectionSearchExpressionsRequireTypedInputs(t *testing.T) {
	array, err := ParseLogicTypeDescriptor([]byte(`{"version":1,"root":{"kind":"array","items":{"kind":"string"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	mapType, err := ParseLogicTypeDescriptor([]byte(`{"version":1,"root":{"kind":"map","values":{"kind":"array","items":{"kind":"number"}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	nested, err := ParseLogicTypeDescriptor([]byte(`{"version":1,"root":{"kind":"array","items":{"kind":"array","items":{"kind":"number"}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	variables := map[string]LogicVariable{
		"level:items":  {ID: "items", Name: "아이템", Scope: "level", Type: "array", TypeSchema: &array},
		"level:map":    {ID: "map", Name: "사전", Scope: "level", Type: "map", TypeSchema: &mapType},
		"level:nested": {ID: "nested", Name: "중첩", Scope: "level", Type: "array", TypeSchema: &nested},
		"level:found":  {ID: "found", Name: "검색 결과", Scope: "level", Type: "boolean"},
	}
	ctx := expressionContext{Version: 8, Variables: variables}
	valid := []string{
		`{"kind":"operation","op":"contains","args":[{"kind":"variable","variable":"level:items"},"key"]}`,
		`{"kind":"operation","op":"hasKey","args":[{"kind":"variable","variable":"level:map"},"key"]}`,
	}
	for _, raw := range valid {
		got, err := ctx.infer(json.RawMessage(raw))
		if err != nil || got.Kind != "boolean" {
			t.Fatalf("collection search inferred %#v, %v", got, err)
		}
		if err := ctx.check(json.RawMessage(raw), variables["level:found"], false); err != nil {
			t.Fatalf("valid collection search did not assign to boolean: %v", err)
		}
	}
	for _, tc := range []struct {
		name    string
		version int
		value   string
	}{
		{"old-version", 7, valid[0]},
		{"array-has-key", 8, `{"kind":"operation","op":"hasKey","args":[{"kind":"variable","variable":"level:items"},"key"]}`},
		{"map-contains", 8, `{"kind":"operation","op":"contains","args":[{"kind":"variable","variable":"level:map"},1]}`},
		{"nested-contains", 8, `{"kind":"operation","op":"contains","args":[{"kind":"variable","variable":"level:nested"},1]}`},
		{"wrong-element-type", 8, `{"kind":"operation","op":"contains","args":[{"kind":"variable","variable":"level:items"},1]}`},
		{"wrong-key-type", 8, `{"kind":"operation","op":"hasKey","args":[{"kind":"variable","variable":"level:map"},1]}`},
		{"computed-collection", 8, `{"kind":"operation","op":"contains","args":[{"kind":"operation","op":"length","args":[{"kind":"variable","variable":"level:items"}]},"key"]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			candidate := ctx
			candidate.Version = tc.version
			if _, err := candidate.infer(json.RawMessage(tc.value)); err == nil {
				t.Fatalf("invalid collection search accepted: %s", tc.value)
			}
		})
	}
}

func TestVersionEightComputedCollectionExpressionsPreserveDescriptors(t *testing.T) {
	matrix, err := ParseLogicTypeDescriptor([]byte(`{"version":1,"root":{"kind":"array","items":{"kind":"array","items":{"kind":"number"}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	row, err := ParseLogicTypeDescriptor([]byte(`{"version":1,"root":{"kind":"array","items":{"kind":"number"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	mapType, err := ParseLogicTypeDescriptor([]byte(`{"version":1,"root":{"kind":"map","values":{"kind":"number"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	variables := map[string]LogicVariable{
		"level:matrix": {ID: "matrix", Name: "행렬", Scope: "level", Type: "array", TypeSchema: &matrix},
		"level:row":    {ID: "row", Name: "행", Scope: "level", Type: "array", TypeSchema: &row},
		"level:scores": {ID: "scores", Name: "점수", Scope: "level", Type: "map", TypeSchema: &mapType},
		"level:found":  {ID: "found", Name: "발견", Scope: "level", Type: "boolean"},
	}
	ctx := expressionContext{Version: 8, Variables: variables}
	for _, tc := range []struct{ name, value, destination string }{
		{"nested-get-sort-mutate", `{"kind":"operation","op":"removeAt","args":[{"kind":"operation","op":"append","args":[{"kind":"operation","op":"sort","args":[{"kind":"operation","op":"get","args":[{"kind":"variable","variable":"level:matrix"},0]}]},9]},0]}`, "level:row"},
		{"contains-computed-sort", `{"kind":"operation","op":"contains","args":[{"kind":"operation","op":"sort","args":[{"kind":"operation","op":"get","args":[{"kind":"variable","variable":"level:matrix"},0]}]},9]}`, "level:found"},
		{"has-key-computed-put", `{"kind":"operation","op":"hasKey","args":[{"kind":"operation","op":"put","args":[{"kind":"variable","variable":"level:scores"},"three",3]},"three"]}`, "level:found"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := json.RawMessage(tc.value)
			got, err := ctx.infer(raw)
			if err != nil {
				t.Fatalf("computed collection expression inferred with error: %v", err)
			}
			if err := ctx.check(raw, variables[tc.destination], false); err != nil {
				t.Fatalf("computed result was not assignable to %s: %v", tc.destination, err)
			}
			if tc.destination == "level:row" && !reflect.DeepEqual(got.TypeSchema, &row) {
				t.Fatalf("computed mutation lost row descriptor: %#v", got.TypeSchema)
			}
		})
	}
	wrongDestination := json.RawMessage(`{"kind":"operation","op":"append","args":[{"kind":"operation","op":"get","args":[{"kind":"variable","variable":"level:matrix"},0]},9]}`)
	if err := ctx.check(wrongDestination, variables["level:matrix"], false); err == nil {
		t.Fatal("computed array result with a different descriptor was assignable")
	}
}

func TestVersionEightSortExpressionPreservesPrimitiveArrayDescriptor(t *testing.T) {
	array, err := ParseLogicTypeDescriptor([]byte(`{"version":1,"root":{"kind":"array","items":{"kind":"number"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	mapType, err := ParseLogicTypeDescriptor([]byte(`{"version":1,"root":{"kind":"map","values":{"kind":"number"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	nested, err := ParseLogicTypeDescriptor([]byte(`{"version":1,"root":{"kind":"array","items":{"kind":"array","items":{"kind":"number"}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	variables := map[string]LogicVariable{
		"level:numbers": {ID: "numbers", Name: "숫자", Scope: "level", Type: "array", TypeSchema: &array},
		"level:map":     {ID: "map", Name: "사전", Scope: "level", Type: "map", TypeSchema: &mapType},
		"level:nested":  {ID: "nested", Name: "중첩", Scope: "level", Type: "array", TypeSchema: &nested},
		"level:sorted":  {ID: "sorted", Name: "정렬", Scope: "level", Type: "array", TypeSchema: &array},
	}
	ctx := expressionContext{Version: 8, Variables: variables}
	valid := json.RawMessage(`{"kind":"operation","op":"sort","args":[{"kind":"variable","variable":"level:numbers"}]}`)
	got, err := ctx.infer(valid)
	if err != nil || got.Kind != "array" || !reflect.DeepEqual(got.TypeSchema, &array) {
		t.Fatalf("sort inferred %#v, %v", got, err)
	}
	if err := ctx.check(valid, variables["level:sorted"], false); err != nil {
		t.Fatalf("sort did not preserve the array descriptor: %v", err)
	}
	for _, tc := range []struct {
		name    string
		version int
		value   string
	}{
		{"old-version", 7, string(valid)},
		{"map", 8, `{"kind":"operation","op":"sort","args":[{"kind":"variable","variable":"level:map"}]}`},
		{"nested-element", 8, `{"kind":"operation","op":"sort","args":[{"kind":"variable","variable":"level:nested"}]}`},
		{"computed-array", 8, `{"kind":"operation","op":"sort","args":[{"kind":"operation","op":"get","args":[{"kind":"variable","variable":"level:numbers"},0]}]}`},
		{"extra-argument", 8, `{"kind":"operation","op":"sort","args":[{"kind":"variable","variable":"level:numbers"},0]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			candidate := ctx
			candidate.Version = tc.version
			if _, err := candidate.infer(json.RawMessage(tc.value)); err == nil {
				t.Fatalf("invalid sort expression accepted: %s", tc.value)
			}
		})
	}
}

func TestVersionEightForEachActionRequiresTypedSynchronousBindings(t *testing.T) {
	array, err := ParseLogicTypeDescriptor([]byte(`{"version":1,"root":{"kind":"array","items":{"kind":"number"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	mapDescriptor, err := ParseLogicTypeDescriptor([]byte(`{"version":1,"root":{"kind":"map","values":{"kind":"number"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	arrayValues, err := ParseLogicTypeDescriptor([]byte(`{"version":1,"root":{"kind":"array","items":{"kind":"number"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	mapArrayDescriptor, err := ParseLogicTypeDescriptor([]byte(`{"version":1,"root":{"kind":"map","values":{"kind":"array","items":{"kind":"number"}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	variables := map[string]LogicVariable{
		"level:items":      {ID: "items", Name: "Items", Scope: "level", Type: "array", TypeSchema: &array},
		"level:scores":     {ID: "scores", Name: "Scores", Scope: "level", Type: "map", TypeSchema: &mapDescriptor},
		"level:scoreRows":  {ID: "scoreRows", Name: "Score Rows", Scope: "level", Type: "map", TypeSchema: &mapArrayDescriptor},
		"level:item":       {ID: "item", Name: "Item", Scope: "level", Type: "number"},
		"level:row":        {ID: "row", Name: "Row", Scope: "level", Type: "array", TypeSchema: &arrayValues},
		"level:index":      {ID: "index", Name: "Index", Scope: "level", Type: "number"},
		"level:sum":        {ID: "sum", Name: "Sum", Scope: "level", Type: "number"},
		"level:firstValue": {ID: "firstValue", Name: "First Value", Scope: "level", Type: "number"},
		"level:key":        {ID: "key", Name: "Key", Scope: "level", Type: "string"},
		"level:other":      {ID: "other", Name: "Other", Scope: "level", Type: "number"},
	}
	context := func(version int) behaviorValidationContext {
		return behaviorValidationContext{Values: expressionContext{Version: version, Variables: variables}}
	}
	var loop LogicAction
	if err := json.Unmarshal([]byte(`{"type":"forEach","variable":"level:items","itemVariable":"level:item","indexVariable":"level:index","actions":[{"type":"add","variable":"level:sum","value":{"kind":"variable","variable":"level:item"}}]}`), &loop); err != nil {
		t.Fatalf("strict action union did not accept forEach: %v", err)
	}
	if _, err := validateBehaviorActions([]LogicAction{loop}, context(8), false); err != nil {
		t.Fatalf("valid bounded synchronous array iteration was rejected: %v", err)
	}
	mapLoop := LogicAction{Type: "forEach", Variable: "level:scores", KeyVariable: "level:key", ItemVariable: "level:item", IndexVariable: "level:index",
		Actions: []LogicAction{{Type: "add", Variable: "level:sum", Value: json.RawMessage(`{"kind":"variable","variable":"level:item"}`)}}}
	if _, err := validateBehaviorActions([]LogicAction{mapLoop}, context(8), false); err != nil {
		t.Fatalf("valid bounded synchronous map iteration was rejected: %v", err)
	}
	compositeLoop := LogicAction{Type: "forEach", Variable: "level:scoreRows", KeyVariable: "level:key", ItemVariable: "level:row", IndexVariable: "level:index",
		Actions: []LogicAction{{Type: "set", Variable: "level:firstValue", Value: json.RawMessage(`{"kind":"operation","op":"get","args":[{"kind":"variable","variable":"level:row"},0]}`)}}}
	if _, err := validateBehaviorActions([]LogicAction{compositeLoop}, context(8), false); err != nil {
		t.Fatalf("valid nested-composite map iteration was rejected: %v", err)
	}

	invalid := []struct {
		name    string
		version int
		action  LogicAction
	}{
		{"old-version", 7, loop},
		{"wrong-source-type", 8, func() LogicAction { a := loop; a.Variable = "level:sum"; return a }()},
		{"array-with-key-binding", 8, func() LogicAction { a := loop; a.KeyVariable = "level:key"; return a }()},
		{"wrong-index-type", 8, func() LogicAction { a := loop; a.IndexVariable = "level:item"; return a }()},
		{"map-missing-key-binding", 8, func() LogicAction { a := mapLoop; a.KeyVariable = ""; return a }()},
		{"map-key-type-mismatch", 8, func() LogicAction { a := mapLoop; a.KeyVariable = "level:item"; return a }()},
		{"map-composite-descriptor-mismatch", 8, func() LogicAction { a := compositeLoop; a.ItemVariable = "level:item"; return a }()},
		{"suspending-body", 8, func() LogicAction {
			a := loop
			a.Actions = []LogicAction{{Type: "wait", Seconds: json.RawMessage(`1`)}}
			return a
		}()},
		{"nested-variable-reuse", 8, func() LogicAction {
			a := loop
			a.Actions = append(a.Actions, LogicAction{Type: "forEach", Variable: "level:items", ItemVariable: "level:other", IndexVariable: "level:index", Actions: []LogicAction{{Type: "message", Text: json.RawMessage(`"x"`)}}})
			return a
		}()},
		{"map-reuses-outer-key", 8, func() LogicAction {
			a := mapLoop
			a.Actions = append(a.Actions, LogicAction{Type: "forEach", Variable: "level:items", ItemVariable: "level:other", IndexVariable: "level:index", KeyVariable: "level:key", Actions: []LogicAction{{Type: "message", Text: json.RawMessage(`"x"`)}}})
			return a
		}()},
	}
	for _, test := range invalid {
		t.Run(test.name, func(t *testing.T) {
			if _, err := validateBehaviorActions([]LogicAction{test.action}, context(test.version), false); err == nil {
				t.Fatal("invalid array iteration was accepted")
			}
		})
	}
}

func TestActionWireBudgetCountsForEachBodiesBeforeDecode(t *testing.T) {
	child := `{"type":"message","text":"bounded"}`
	var loop func(int) string
	loop = func(depth int) string {
		children := make([]string, 32)
		for i := range children {
			children[i] = child
		}
		if depth > 0 {
			children[len(children)-1] = loop(depth - 1)
		}
		return `{"type":"forEach","variable":"level:items","itemVariable":"level:item","indexVariable":"level:index","actions":[` + strings.Join(children, ",") + `]}`
	}
	raw := loop(3)
	var action LogicAction
	if err := json.Unmarshal([]byte(raw), &action); err == nil || !strings.Contains(err.Error(), "행동 블록 깊이 8·전체 행동 128 한도") {
		t.Fatalf("oversized forEach body was not rejected before decoding: %v", err)
	}
}
