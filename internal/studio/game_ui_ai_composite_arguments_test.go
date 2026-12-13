package studioapp

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func compositeGameUIAIPatch(t *testing.T, p *GameProject) Patch {
	t.Helper()
	record := LogicValueType{Kind: "record", Fields: []LogicValueField{
		{Name: "id", Type: LogicValueType{Kind: "string"}},
		{Name: "count", Type: LogicValueType{Kind: "number"}},
	}}
	array := LogicValueType{Kind: "array", Items: &record}
	arraySchema := &LogicTypeDescriptor{Version: 1, Root: array}
	inner := LogicValueType{Kind: "map", Values: &array}
	outer := LogicValueType{Kind: "map", Values: &inner}
	level := &p.Levels[0]
	level.Scene.Logic.Version = 8
	level.Scene.Logic.Variables = append(level.Scene.Logic.Variables, LogicVariable{
		ID: "questsByChapter", Name: "장별 퀘스트", Scope: "level", Type: "map",
		TypeSchema: &LogicTypeDescriptor{Version: 1, Root: outer},
		Initial:    json.RawMessage(`{"campaign":{"active":[{"id":"key","count":1}]}}`),
	})
	function := LogicFunction{
		ID: "syncQuestRecords", Name: "퀘스트 목록 동기화",
		Parameters: []LogicParameter{{ID: "records", Name: "퀘스트 기록", Type: "array", TypeSchema: arraySchema}},
		Locals:     []LogicLocal{}, ReturnType: "void", Actions: []LogicAction{{Type: "message", Text: json.RawMessage(`"목록을 받았습니다"`)}},
	}
	p.ProjectFunctions = []LogicFunction{function}
	screen := &p.UI.Screens[0]
	screen.Levels = []string{level.ID}
	button := uiActionButton(t, screen)
	value := `{"kind":"operation","op":"get","args":[{"kind":"operation","op":"get","args":[{"kind":"variable","variable":"level:questsByChapter"},{"kind":"literal","value":"campaign"}]},{"kind":"literal","value":"active"}]}`
	logic := cloneLogic(level.Scene.Logic)
	return Patch{
		Summary: "활성 퀘스트를 공용 함수로 전달합니다.", Logic: logic,
		ProjectFunctions: &p.ProjectFunctions,
		GameUIEdits: &GameUIEditPatch{UIVersion: gameUITestPointer(2), Operations: []GameUIEdit{{
			Type: "buttonSet", ScreenID: screen.ID, NodeID: button.ID,
			OnClick: &GameUIOnClick{Kind: "actions", Actions: []LogicAction{{Type: "call", Scope: "project", Function: function.ID,
				Arguments: []LogicArgument{{Parameter: "records", Value: json.RawMessage(value)}},
			}}},
		}}},
	}
}

func TestGameUIAIAuthorsNestedCompositeProjectFunctionArgument(t *testing.T) {
	for _, provider := range []string{"openai", "ollama"} {
		t.Run(provider, func(t *testing.T) {
			p := gameUITestProject(t)
			patch := compositeGameUIAIPatch(t, &p)
			calls := 0
			remote := &remoteAI{client: &http.Client{Transport: expressionTransport(func(request *http.Request) (*http.Response, error) {
				calls++
				var prompt string
				if provider == "openai" {
					var body map[string]any
					if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
						t.Fatal(err)
					}
					prompt = body["instructions"].(string) + "\n" + body["input"].(string)
				} else {
					var body map[string]any
					if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
						t.Fatal(err)
					}
					messages := body["messages"].([]any)
					prompt = messages[0].(map[string]any)["content"].(string) + "\n" + messages[1].(map[string]any)["content"].(string)
				}
				for _, want := range []string{"UI 버튼에서 array/map/record 프로젝트 함수 매개변수", "map→map→array", "questsByChapter", `"typeSchema"`} {
					if !strings.Contains(prompt, want) {
						t.Fatalf("provider prompt omitted composite Game UI guidance/context %q (len=%d ui=%d nested=%d descriptor=%d)", want, len(prompt), strings.Index(prompt, "UI 버튼"), strings.Index(prompt, "map→map→array"), strings.Index(prompt, `"typeSchema"`))
					}
				}
				return projectFunctionAIResponse(t, provider, string(gameUITestJSON(t, patch))), nil
			})}}
			plan, err := remote.plan(context.Background(), Settings{Provider: provider, Model: "fixture", Endpoint: "https://fixture.invalid"}, "", PlanRequest{
				Prompt: "활성 퀘스트 목록을 버튼으로 공용 함수에 전달해 줘",
				Scene:  mustProjectView(t, p, p.ActiveLevelID), ProjectFunctions: p.ProjectFunctions, Project: &p,
			})
			if err != nil || calls != 1 || plan.GameUIEdits == nil {
				t.Fatalf("composite Game UI plan failed: calls=%d err=%v", calls, err)
			}
			d := projectFunctionDesktop(t, p)
			before := bytes.Clone(d.document)
			d.finish(taskResult{kind: "plan", version: d.version, raw: gameUITestJSON(t, plan.Scene), projectFunctions: plan.ProjectFunctions, gameUIEdits: plan.GameUIEdits, message: plan.Summary, prompt: "복합 Game UI 인자"})
			if len(d.undo) != 1 || !bytes.Equal(d.undo[0], before) {
				t.Fatal("AI Game UI and function argument were not committed as one undoable change")
			}
			action := uiActionButton(t, &d.project.UI.Screens[0]).OnClick.Actions[0]
			if action.Scope != "project" || action.Function != "syncQuestRecords" || len(action.Arguments) != 1 || string(action.Arguments[0].Value) != string(patch.GameUIEdits.Operations[0].OnClick.Actions[0].Arguments[0].Value) {
				t.Fatal("AI candidate changed the nested get call", action)
			}
			loaded, err := d.app.readProject()
			if err != nil || loaded.Game == nil || !bytes.Equal(gameUITestJSON(t, loaded.Game.UI), gameUITestJSON(t, d.project.UI)) {
				t.Fatal("saved AI composite action did not reopen", err)
			}
			committed := bytes.Clone(d.document)
			if err := d.change(d.undo[0], "undo", "undo"); err != nil || !bytes.Equal(d.document, before) {
				t.Fatal("one undo did not remove the composite Game UI change", err)
			}
			if err := d.change(d.redo[0], "redo", "redo"); err != nil || !bytes.Equal(d.document, committed) {
				t.Fatal("one redo did not restore the composite Game UI change", err)
			}
		})
	}
}

func TestGameUIAICompositeGetSchemaIsLimitedToProjectCalls(t *testing.T) {
	openAISchema, projectInstructions, _ := editFormatForProject("openai", "활성 퀘스트 목록 전달", 13)
	defs := openAISchema["$defs"].(schema)
	if !strings.Contains(projectInstructions, "descriptor와 일치하는 복합값 get") {
		t.Fatal("project 13 AI instructions omitted composite get guidance")
	}
	if defs["uiCompositeGet"] == nil || defs["uiAction7"] == nil {
		t.Fatal("project 13 UI response schema omitted composite-get definitions")
	}
	uiClick := defs["uiOnClick"].(schema)
	clickVariants := uiClick["anyOf"].([]schema)
	var uiActionRef string
	for _, variant := range clickVariants {
		props := variant["properties"].(schema)
		if schemaStringEnumContains(props["kind"], "actions") {
			uiActionRef = props["actions"].(schema)["items"].(schema)["$ref"].(string)
		}
	}
	if uiActionRef != "#/$defs/uiAction7" {
		t.Fatalf("project 13 UI actions use %q instead of the composite-aware UI action schema", uiActionRef)
	}

	uiActions := defs["uiAction7"].(schema)["anyOf"].([]schema)
	projectCalls, localCalls, conditionalActions := 0, 0, 0
	for _, action := range uiActions {
		props := action["properties"].(schema)
		if schemaStringEnumContains(props["type"], "if") {
			conditionalActions++
			for _, branchName := range []string{"then", "else"} {
				branch := props[branchName].(schema)
				items := branch["items"].(schema)
				if items["$ref"] != "#/$defs/uiAction7" {
					t.Fatalf("conditional %s branch references %v instead of the composite-aware UI action schema", branchName, items["$ref"])
				}
			}
		}
		if !schemaStringEnumContains(props["type"], "call") {
			continue
		}
		argument := props["arguments"].(schema)["items"].(schema)["properties"].(schema)["value"].(schema)
		containsCompositeGet := false
		if argument["$ref"] == "#/$defs/uiCompositeGet" {
			containsCompositeGet = true
		} else if refs, ok := argument["anyOf"].([]schema); ok {
			for _, ref := range refs {
				if ref["$ref"] == "#/$defs/uiCompositeGet" {
					containsCompositeGet = true
				}
			}
		}
		if _, scoped := props["scope"]; scoped {
			projectCalls++
			if !containsCompositeGet {
				t.Fatal("project call argument schema rejects the composite get expression")
			}
		} else {
			localCalls++
			if containsCompositeGet {
				t.Fatal("level-function call schema unexpectedly accepts the UI composite get expression")
			}
		}
	}
	if projectCalls != 2 || localCalls != 2 || conditionalActions != 1 {
		t.Fatalf("unexpected scoped/unscoped call or conditional schema variants: project=%d local=%d if=%d", projectCalls, localCalls, conditionalActions)
	}
	baseActions := defs["action7"].(schema)["anyOf"].([]schema)
	for _, action := range baseActions {
		props := action["properties"].(schema)
		if !schemaStringEnumContains(props["type"], "if") {
			continue
		}
		for _, branchName := range []string{"then", "else"} {
			branch := props[branchName].(schema)
			if branch["items"].(schema)["$ref"] != "#/$defs/action7" {
				t.Fatalf("ordinary action7 %s branch was changed by the UI schema", branchName)
			}
		}
	}

	get := defs["uiCompositeGet"].(schema)
	getProps := get["properties"].(schema)
	op := getProps["op"].(schema)["enum"].([]string)
	if len(op) != 1 || op[0] != "get" {
		t.Fatalf("composite UI get schema permits unsupported operators: %v", op)
	}
	getArgs := getProps["args"].(schema)
	if getArgs["minItems"] != 2 || getArgs["maxItems"] != 2 {
		t.Fatal("composite UI get schema does not require exactly a source and key/index")
	}
	leaf := getArgs["items"].(schema)
	leafVariants := leaf["anyOf"].([]schema)
	containsNestedGet := false
	for _, variant := range leafVariants {
		if variant["$ref"] == "#/$defs/uiCompositeGet" {
			containsNestedGet = true
		}
	}
	if !containsNestedGet {
		t.Fatal("composite UI get schema cannot express nested get paths")
	}

	legacySchema, legacyInstructions, _ := editFormatForProject("openai", "활성 퀘스트 목록 전달", 12)
	legacyDefs := legacySchema["$defs"].(schema)
	if legacyDefs["uiCompositeGet"] != nil || strings.Contains(legacyInstructions, "descriptor와 일치하는 복합값 get") {
		t.Fatal("project 12 schema or prompt exposed project 13 composite-function instructions")
	}
}
