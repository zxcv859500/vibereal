package studioapp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// These tests replace RoundTrip itself: no listener, provider, credentials or
// network request is used. The production request builder, response decoder,
// full-project validator and desktop result/commit paths are exercised.
func projectFunctionAIJSON(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func projectFunctionAIResponse(t *testing.T, provider, text string) *http.Response {
	t.Helper()
	var body any = fields{"message": fields{"role": "assistant", "content": text}}
	if provider == "openai" {
		body = fields{"output": []any{fields{"content": []any{fields{"type": "output_text", "text": text}}}}}
	}
	return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(projectFunctionAIJSON(t, body)))}
}

func projectFunctionAIPatch(t *testing.T, logic *GameplayLogic, library []LogicFunction) string {
	t.Helper()
	// Match the strict structured-output shape, including explicit unchanged keys.
	return string(projectFunctionAIJSON(t, fields{
		"summary": "현재 규칙과 프로젝트 공용 함수를 함께 수정했습니다.", "logic": logic, "projectFunctions": library,
		"name": nil, "theme": nil, "goal": nil, "speed": nil, "gravity": nil, "mode": nil, "seconds": nil,
		"removeIds": []string{}, "upsert": []Object{}, "clearBodies": []string{}, "componentEdits": []ComponentEdit{}, "transformEdits": []TransformEdit{},
	}))
}

func projectFunctionAIChanges(t *testing.T, p GameProject) (string, string, *GameplayLogic, []LogicFunction) {
	t.Helper()
	logic := cloneLogic(mustProjectView(t, p, p.ActiveLevelID).Logic)
	logic.Rules[0].Name = "현재 레벨의 변경된 호출"
	logic.Rules[0].Actions[0].Arguments[1].Value = json.RawMessage(`30`)
	library := cloneFunctions(p.ProjectFunctions)
	library[0].Name = "공용 본문 수정"
	library[0].Actions[0].Value = json.RawMessage(`{"kind":"operation","op":"multiply","args":[{"kind":"parameter","parameter":"angle"},3]}`)
	valid := projectFunctionAIPatch(t, logic, library)

	invalidLogic, invalidLibrary := cloneLogic(logic), cloneFunctions(library)
	invalidLogic.Rules[0].Actions[0].Arguments[1].Value = json.RawMessage(`"current-level-only"`)
	invalidLibrary[0].Parameters[1].Type = "string"
	invalidLibrary[0].Actions = []LogicAction{{Type: "return", Value: json.RawMessage(`1`)}}
	invalid := projectFunctionAIPatch(t, invalidLogic, invalidLibrary)
	// Confirm the retry fixture passes the current-scene validator and fails only
	// when the other level's unchanged argument is checked with the new signature.
	plan, err := decodePlan(mustProjectView(t, p, p.ActiveLevelID), invalid, p.ProjectFunctions)
	if err != nil {
		t.Fatal("fixture must be valid for the current level", err)
	}
	if err = p.validatePlan(plan); err == nil || !strings.Contains(err.Error(), "다른 레벨") {
		t.Fatal("fixture must fail at the other level", err)
	}
	return valid, invalid, logic, library
}

func projectFunctionAIRequest(t *testing.T, r *http.Request, provider string, p GameProject, retry bool) map[string]any {
	t.Helper()
	wantPath := "/responses"
	if provider == "ollama" {
		wantPath = "/api/chat"
	}
	if r.Method != http.MethodPost || r.URL.Host != "fixture.invalid" || r.URL.Path != wantPath || r.Header.Get("Authorization") != "" {
		t.Fatal("unexpected provider endpoint or credential", r.Method, r.URL)
	}
	var input map[string]any
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		t.Fatal(err)
	}
	var format map[string]any
	var contextText, instructions string
	if provider == "openai" {
		output := input["text"].(map[string]any)["format"].(map[string]any)
		if output["strict"] != true || output["type"] != "json_schema" || input["store"] != false {
			t.Fatal("OpenAI structured-output/privacy contract changed")
		}
		format = output["schema"].(map[string]any)
		contextText, instructions = input["input"].(string), input["instructions"].(string)
	} else {
		format = input["format"].(map[string]any)
		messages := input["messages"].([]any)
		contextText = messages[1].(map[string]any)["content"].(string)
		instructions = messages[0].(map[string]any)["content"].(string)
		if retry {
			if len(messages) != 4 || messages[2].(map[string]any)["role"] != "assistant" || !strings.Contains(messages[3].(map[string]any)["content"].(string), "다른 레벨") {
				t.Fatal("full-project failure was not included in the retry", messages)
			}
		} else if len(messages) != 2 {
			t.Fatal("unexpected first-attempt conversation", messages)
		}
	}
	for _, snippet := range []string{
		"프로젝트 공용 함수(현재 장면과 별도)\n" + string(projectFunctionAIJSON(t, p.ProjectFunctions)),
		"저장된 사용처\n" + string(projectFunctionAIJSON(t, mustProjectFunctionUsage(t, p))),
		"현재 장면 데이터\n" + string(projectFunctionAIJSON(t, mustProjectView(t, p, p.ActiveLevelID))),
	} {
		if !strings.Contains(contextText, snippet) {
			t.Fatal("provider did not receive separate original scene/library/usage context")
		}
	}
	for _, snippet := range []string{"scope:project", "game/level/entity", "emit/portal", "공용 함수32개"} {
		if !strings.Contains(instructions, snippet) {
			t.Fatal("shared-function instruction missing", snippet)
		}
	}
	props, defs := format["properties"].(map[string]any), format["$defs"].(map[string]any)
	shared := props["projectFunctions"].(map[string]any)
	if shared["type"] != "array" || shared["maxItems"] != float64(32) {
		t.Fatal("shared library schema missing or nullable", shared)
	}
	sharedActions := shared["items"].(map[string]any)["properties"].(map[string]any)["actions"].(map[string]any)
	if sharedActions["items"].(map[string]any)["$ref"] != "#/$defs/action6" || defs["action6"] == nil {
		t.Fatal("shared body schema is not latest action6")
	}
	found4 := false
	for _, variant := range props["logic"].(map[string]any)["anyOf"].([]any) {
		if fields, ok := variant.(map[string]any)["properties"].(map[string]any); ok {
			version := fields["version"].(map[string]any)["enum"].([]any)[0]
			found4 = found4 || version == float64(4)
		}
	}
	if !found4 {
		t.Fatal("provider schema cannot produce logic4")
	}
	scopes := 0
	for _, variant := range defs["action4"].(map[string]any)["anyOf"].([]any) {
		fields := variant.(map[string]any)["properties"].(map[string]any)
		if scope, ok := fields["scope"].(map[string]any); ok {
			if !reflect.DeepEqual(scope["enum"], []any{"project"}) || fields["type"].(map[string]any)["enum"].([]any)[0] != "call" {
				t.Fatal("wrong call scope schema", fields)
			}
			scopes++
		}
	}
	if scopes != 2 { // With a result variable, and with a discarded result.
		t.Fatal("missing scoped call variants", scopes)
	}
	return input
}

func projectFunctionAIUnchanged(t *testing.T, d *desktop, original, autosave []byte) {
	t.Helper()
	actual, err := os.ReadFile(filepath.Join(d.app.dir, "project.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(d.document, original) || !bytes.Equal(actual, autosave) || len(d.undo) != 0 || len(d.redo) != 0 || d.projectRevision != "initial" {
		t.Fatal("provider generation/rejection published partial changes")
	}
}

func TestProjectFunctionsProviderContextRetryAndAtomicCommit(t *testing.T) {
	for _, provider := range []string{"openai", "ollama"} {
		t.Run(provider, func(t *testing.T) {
			p := sharedFunctionProject(t)
			d := projectFunctionDesktop(t, p.editable())
			original := bytes.Clone(d.document)
			autosave, err := os.ReadFile(filepath.Join(d.app.dir, "project.json"))
			if err != nil {
				t.Fatal(err)
			}
			valid, invalid, wantLogic, wantLibrary := projectFunctionAIChanges(t, p)
			calls := 0
			remote := &remoteAI{client: &http.Client{Transport: expressionTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				projectFunctionAIRequest(t, r, provider, p, calls > 1)
				projectFunctionAIUnchanged(t, d, original, autosave)
				response := valid
				if provider == "ollama" && calls == 1 {
					response = invalid
				}
				return projectFunctionAIResponse(t, provider, response), nil
			})}}
			plan, err := remote.plan(context.Background(), Settings{Provider: provider, Model: "fixture", Endpoint: "https://fixture.invalid"}, "", PlanRequest{
				Prompt: "문 각도와 프로젝트 공용 함수를 함께 바꿔 줘", Scene: mustProjectView(t, p, p.ActiveLevelID), ProjectFunctions: p.ProjectFunctions, ProjectFunctionUsage: mustProjectFunctionUsage(t, p), Project: &p,
			})
			if err != nil {
				t.Fatal(err)
			}
			wantCalls := 1
			if provider == "ollama" {
				wantCalls = 2
			}
			if calls != wantCalls || !reflect.DeepEqual(plan.Scene.Logic, wantLogic) || plan.ProjectFunctions == nil || !reflect.DeepEqual(*plan.ProjectFunctions, wantLibrary) {
				t.Fatal("provider returned wrong plan or retry count", calls)
			}
			projectFunctionAIUnchanged(t, d, original, autosave)
			// Feed the real desktop asynchronous-result boundary. One commit carries
			// both updates; the other level is preserved and reads the central body.
			d.finish(taskResult{kind: "plan", version: d.version, raw: projectFunctionAIJSON(t, plan.Scene), projectFunctions: plan.ProjectFunctions, message: plan.Summary, prompt: "공용 함수 수정"})
			if len(d.undo) != 1 || !bytes.Equal(d.undo[0], original) || d.projectRevision == "initial" || !reflect.DeepEqual(d.project.ProjectFunctions, wantLibrary) || !reflect.DeepEqual(d.project.Levels[0].Scene.Logic, wantLogic) || !reflect.DeepEqual(d.project.Levels[1], p.Levels[1]) {
				t.Fatal("scene and library did not commit together once")
			}
			loaded, err := d.app.readProject()
			if err != nil || loaded.Game == nil {
				t.Fatal("atomic autosave differs from current project", err)
			}
			loadedDocument, err := loaded.Game.portable()
			if err != nil || !bytes.Equal(loadedDocument, d.document) {
				t.Fatal("autosave roundtrip changed authored data", err)
			}
			committed := bytes.Clone(d.document)
			if err := d.change(d.undo[0], "undo", "undo"); err != nil || !bytes.Equal(d.document, original) {
				t.Fatal("one undo did not restore both changes", err)
			}
			if err := d.change(d.redo[0], "redo", "redo"); err != nil || !bytes.Equal(d.document, committed) {
				t.Fatal("one redo did not restore both changes", err)
			}
			current, err := p.portable()
			if err != nil || !bytes.Equal(current, original) {
				t.Fatal("planning mutated its original snapshot", err)
			}
		})
	}
}

func TestProjectFunctionsProviderInvalidPlanNeverCommits(t *testing.T) {
	for _, provider := range []string{"openai", "ollama"} {
		t.Run(provider, func(t *testing.T) {
			p := sharedFunctionProject(t)
			d := projectFunctionDesktop(t, p.editable())
			original := bytes.Clone(d.document)
			autosave, err := os.ReadFile(filepath.Join(d.app.dir, "project.json"))
			if err != nil {
				t.Fatal(err)
			}
			_, invalid, _, _ := projectFunctionAIChanges(t, p)
			calls := 0
			remote := &remoteAI{client: &http.Client{Transport: expressionTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				projectFunctionAIRequest(t, r, provider, p, calls > 1)
				projectFunctionAIUnchanged(t, d, original, autosave)
				return projectFunctionAIResponse(t, provider, invalid), nil
			})}}
			_, err = remote.plan(context.Background(), Settings{Provider: provider, Model: "fixture", Endpoint: "https://fixture.invalid"}, "", PlanRequest{Prompt: "공용 함수 서명 수정", Scene: mustProjectView(t, p, p.ActiveLevelID), ProjectFunctions: p.ProjectFunctions, ProjectFunctionUsage: mustProjectFunctionUsage(t, p), Project: &p})
			want := 1
			if provider == "ollama" {
				want = 2
			}
			if calls != want || err == nil || !strings.Contains(err.Error(), "다른 레벨") {
				t.Fatal("invalid complete-project plan accepted or retried without a bound", calls, err)
			}
			d.finish(taskResult{kind: "plan", version: d.version, err: err})
			projectFunctionAIUnchanged(t, d, original, autosave)
		})
	}
}

func TestProjectFunctionsProviderThemeOnlyPreservesLibrary(t *testing.T) {
	for _, provider := range []string{"openai", "ollama"} {
		t.Run(provider, func(t *testing.T) {
			p := sharedFunctionProject(t)
			d := projectFunctionDesktop(t, p.editable())
			original := mustProjectView(t, p, p.ActiveLevelID)
			calls := 0
			remote := &remoteAI{client: &http.Client{Transport: expressionTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				var input map[string]any
				if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
					return nil, err
				}
				var format map[string]any
				if provider == "openai" {
					format = input["text"].(map[string]any)["format"].(map[string]any)["schema"].(map[string]any)
				} else {
					format = input["format"].(map[string]any)
				}
				props := format["properties"].(map[string]any)
				if len(props) != 2 || props["summary"] == nil || props["theme"] == nil || props["projectFunctions"] != nil {
					return nil, fmt.Errorf("theme-only schema expanded to shared functions")
				}
				return projectFunctionAIResponse(t, provider, `{"summary":"테마만 변경했습니다.","theme":"dusk"}`), nil
			})}}
			plan, err := remote.plan(context.Background(), Settings{Provider: provider, Model: "fixture", Endpoint: "https://fixture.invalid"}, "", PlanRequest{Prompt: "only change the scene theme to dusk", Scene: original, ProjectFunctions: p.ProjectFunctions, ProjectFunctionUsage: mustProjectFunctionUsage(t, p), Project: &p})
			want := original
			want.Theme = "dusk"
			if err != nil || calls != 1 || plan.ProjectFunctions != nil || !reflect.DeepEqual(plan.Scene, want) {
				t.Fatal("theme-only plan changed scene/library scope", calls, err)
			}
			d.finish(taskResult{kind: "plan", version: d.version, raw: projectFunctionAIJSON(t, plan.Scene), projectFunctions: plan.ProjectFunctions, message: plan.Summary})
			if len(d.undo) != 1 || !reflect.DeepEqual(d.project.ProjectFunctions, p.ProjectFunctions) || !reflect.DeepEqual(d.project.Levels[1], p.Levels[1]) || !reflect.DeepEqual(mustProjectView(t, d.project, d.project.ActiveLevelID), want) {
				t.Fatal("theme-only commit lost library or changed another level")
			}
		})
	}
}
