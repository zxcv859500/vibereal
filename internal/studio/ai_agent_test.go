package studioapp

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func aiAgentText(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func aiAgentEdit(summary string, theme any, speed any) string {
	return aiAgentTextNoFail(map[string]any{
		"summary": summary, "theme": theme, "speed": speed, "name": nil, "goal": nil,
		"logic": nil, "gravity": nil, "mode": nil, "seconds": nil, "removeIds": []string{},
		"upsert": []Object{}, "clearBodies": []string{}, "componentEdits": []ComponentEdit{},
		"transformEdits": []TransformEdit{},
	})
}

func aiAgentTextNoFail(v any) string {
	raw, _ := json.Marshal(v)
	return string(raw)
}

func TestRemoteAIAgentStagesValidPlansAndReturnsOneAtomicCandidate(t *testing.T) {
	p := sharedFunctionProject(t)
	original := projectFunctionAIJSON(t, p)
	calls := 0
	remote := &remoteAI{client: &http.Client{Transport: expressionTransport(func(request *http.Request) (*http.Response, error) {
		calls++
		if request.Header.Get("Authorization") != "Bearer agent-key" {
			t.Fatal("agent API credential was not confined to the authorization header")
		}
		var body map[string]any
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		format := body["text"].(map[string]any)["format"].(map[string]any)
		if calls == 1 {
			if format["name"] != "agent_plan" || !strings.Contains(body["instructions"].(string), "실제 플레이 검사") {
				t.Fatal("agent did not request a bounded, tool-safe outline")
			}
			return aiUsageResponse(t, "openai", aiAgentText(t, aiAgentOutline{Summary: "환경과 속도를 정리합니다.", Steps: []string{"테마를 노을로 바꾸기", "이동 속도를 8로 바꾸기"}}), 10, 2), nil
		}
		if format["name"] != "scene_edit" {
			t.Fatal("agent step was not sent to the existing scene-edit tool", format["name"])
		}
		input := body["input"].(string)
		if strings.Contains(input, "agent-key") {
			t.Fatal("agent API credential entered request content")
		}
		switch calls {
		case 2:
			if !strings.Contains(input, `"theme":"grove"`) {
				t.Fatal("first tool did not use the original staged scene")
			}
			return aiUsageResponse(t, "openai", aiAgentEdit("테마를 노을로 변경했습니다.", "dusk", nil), 10, 2), nil
		case 3:
			if !strings.Contains(input, `"theme":"dusk"`) {
				t.Fatal("second tool did not receive the first validated candidate")
			}
			return aiUsageResponse(t, "openai", aiAgentEdit("이동 속도를 변경했습니다.", nil, 8), 10, 2), nil
		default:
			t.Fatalf("unexpected provider call %d", calls)
			return nil, nil
		}
	})}}
	plan, err := remote.plan(context.Background(), Settings{Provider: "openai", Model: "fixture", Endpoint: "https://fixture.invalid", AgentMode: true}, "agent-key", PlanRequest{
		Prompt: "문을 열 수 있는 열쇠 규칙을 만들고 달리기 속도를 8로 설정해 줘", Scene: mustProjectView(t, p, p.ActiveLevelID),
		ProjectFunctions: p.ProjectFunctions, Project: &p,
	})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 3 || plan.Scene.Theme != "dusk" || plan.Scene.Speed != 8 || !strings.Contains(plan.Summary, "2단계 완료") {
		t.Fatal("agent did not integrate both staged edits", calls, plan.Scene.Theme, plan.Scene.Speed, plan.Summary)
	}
	if plan.Usage == nil || plan.Usage.Calls != 3 || plan.Usage.TokenStatus != "reported" || plan.Usage.InputTokens == nil || *plan.Usage.InputTokens != 30 || plan.Usage.OutputTokens == nil || *plan.Usage.OutputTokens != 6 {
		t.Fatalf("agent did not aggregate the outline and staged tool usage: %+v", plan.Usage)
	}
	if err := p.validatePlan(plan); err != nil {
		t.Fatal("integrated candidate failed final project validation", err)
	}
	if string(original) != string(projectFunctionAIJSON(t, p)) {
		t.Fatal("agent modified its source project before the caller committed")
	}
	d := projectFunctionDesktop(t, p.editable())
	before := bytes.Clone(d.document)
	d.finish(taskResult{kind: "plan", version: d.version, raw: projectFunctionAIJSON(t, plan.Scene), projectFunctions: plan.ProjectFunctions, gameUIEdits: plan.GameUIEdits, message: plan.Summary, prompt: "여러 변경을 한 번에 적용"})
	if len(d.undo) != 1 || !bytes.Equal(d.undo[0], before) || d.project.Levels[0].Scene.Theme != "dusk" || d.project.Levels[0].Scene.Speed != 8 {
		t.Fatal("integrated agent result was not committed as one undoable change", len(d.undo))
	}
}

func TestRemoteAIAgentFailureAndCancellationDiscardStagedEdits(t *testing.T) {
	t.Run("later step failure", func(t *testing.T) {
		p := sharedFunctionProject(t)
		original := projectFunctionAIJSON(t, p)
		calls := 0
		remote := &remoteAI{client: &http.Client{Transport: expressionTransport(func(request *http.Request) (*http.Response, error) {
			calls++
			if calls == 1 {
				return projectFunctionAIResponse(t, "openai", aiAgentText(t, aiAgentOutline{Summary: "두 단계", Steps: []string{"테마 변경", "속도 변경"}})), nil
			}
			if calls == 2 {
				return projectFunctionAIResponse(t, "openai", aiAgentEdit("테마 변경", "dusk", nil)), nil
			}
			return projectFunctionAIResponse(t, "openai", `{"summary":"잘못된 속도","speed":999}`), nil
		})}}
		_, err := remote.plan(context.Background(), Settings{Provider: "openai", Model: "fixture", Endpoint: "https://fixture.invalid", AgentMode: true}, "", PlanRequest{
			Prompt: "테마와 속도를 바꿔 줘", Scene: mustProjectView(t, p, p.ActiveLevelID), ProjectFunctions: p.ProjectFunctions, Project: &p,
		})
		if err == nil || !strings.Contains(err.Error(), "2/2단계 실패") || !strings.Contains(err.Error(), "저장되지 않았고") || calls != 4 {
			t.Fatal("later failure did not provide status and one bounded repair", calls, err)
		}
		if string(original) != string(projectFunctionAIJSON(t, p)) {
			t.Fatal("failed agent run changed its source project")
		}
	})
	t.Run("cancel after outline", func(t *testing.T) {
		p := sharedFunctionProject(t)
		ctx, cancel := context.WithCancel(context.Background())
		remote := &remoteAI{client: &http.Client{Transport: expressionTransport(func(*http.Request) (*http.Response, error) {
			cancel()
			return projectFunctionAIResponse(t, "openai", aiAgentText(t, aiAgentOutline{Summary: "두 단계", Steps: []string{"첫 번째", "두 번째"}})), nil
		})}}
		_, err := remote.plan(ctx, Settings{Provider: "openai", Model: "fixture", Endpoint: "https://fixture.invalid", AgentMode: true}, "", PlanRequest{
			Prompt: "두 단계로 변경", Scene: mustProjectView(t, p, p.ActiveLevelID), ProjectFunctions: p.ProjectFunctions, Project: &p,
		})
		if err == nil || !strings.Contains(err.Error(), "1/2단계 실패") || !strings.Contains(err.Error(), "저장되지 않았고") {
			t.Fatal("cancellation did not discard staged work", err)
		}
	})
}

func TestRemoteAIAgentRepairsOneInvalidOpenAIStage(t *testing.T) {
	p := sharedFunctionProject(t)
	calls := 0
	remote := &remoteAI{client: &http.Client{Transport: expressionTransport(func(request *http.Request) (*http.Response, error) {
		calls++
		if calls == 1 {
			return projectFunctionAIResponse(t, "openai", aiAgentText(t, aiAgentOutline{Summary: "속도 조정", Steps: []string{"이동 속도를 바꿔 줘"}})), nil
		}
		var body map[string]any
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if calls == 2 {
			return projectFunctionAIResponse(t, "openai", aiAgentEdit("잘못된 변경", nil, 999)), nil
		}
		if !strings.Contains(body["input"].(string), "자동 검증 오류") || !strings.Contains(body["input"].(string), "속도") {
			t.Fatal("validation failure was not sent back for the bounded correction")
		}
		return projectFunctionAIResponse(t, "openai", aiAgentEdit("속도를 8로 설정했습니다.", nil, 8)), nil
	})}}
	plan, err := remote.plan(context.Background(), Settings{Provider: "openai", Model: "fixture", Endpoint: "https://fixture.invalid", AgentMode: true}, "", PlanRequest{
		Prompt: "속도를 8로 바꿔 줘", Scene: mustProjectView(t, p, p.ActiveLevelID), ProjectFunctions: p.ProjectFunctions, Project: &p,
	})
	if err != nil || calls != 3 || plan.Scene.Speed != 8 {
		t.Fatal("single correction did not produce a valid staged plan", calls, plan.Scene.Speed, err)
	}
}

func TestRemoteAIAgentProjectlessEditorRejectsUncommittableWork(t *testing.T) {
	calls := 0
	remote := &remoteAI{client: &http.Client{Transport: expressionTransport(func(*http.Request) (*http.Response, error) {
		calls++
		if calls == 1 {
			return projectFunctionAIResponse(t, "openai", aiAgentText(t, aiAgentOutline{Summary: "함수 수정", Steps: []string{"공용 함수를 변경"}})), nil
		}
		return projectFunctionAIResponse(t, "openai", aiAgentTextNoFail(map[string]any{
			"summary": "공용 함수 변경", "theme": nil, "speed": nil, "name": nil, "goal": nil,
			"logic": nil, "gravity": nil, "mode": nil, "seconds": nil, "removeIds": []string{},
			"upsert": []Object{}, "clearBodies": []string{}, "componentEdits": []ComponentEdit{},
			"transformEdits": []TransformEdit{}, "projectFunctions": []LogicFunction{},
		})), nil
	})}}
	_, err := remote.plan(context.Background(), Settings{Provider: "openai", Model: "fixture", Endpoint: "https://fixture.invalid", AgentMode: true}, "", PlanRequest{
		Prompt: "공용 함수와 현재 장면을 바꿔 줘", Scene: sample(),
	})
	if err == nil || !strings.Contains(err.Error(), "현재 장면만 저장") || calls != 2 {
		t.Fatal("projectless editor returned a result it cannot persist", calls, err)
	}
}

func TestAIAgentOutlineAndGameUIDiffBounds(t *testing.T) {
	if err := (aiAgentOutline{Summary: "", Steps: []string{"one"}}).validate(); err == nil {
		t.Fatal("empty outline summary accepted")
	}
	if err := (aiAgentOutline{Summary: "too many", Steps: []string{"a", "b", "c", "d", "e"}}).validate(); err == nil {
		t.Fatal("outline beyond four steps accepted")
	}
	p := gameUITestProject(t)
	before := cloneGameUI(p.UI)
	after := cloneGameUI(p.UI)
	changed := after.Screens[0]
	changed.Name = "Changed screen"
	after.Screens[0] = changed
	patch, err := aiAgentGameUIDiff(before, after)
	if err != nil || patch == nil || len(patch.Operations) != 1 || patch.Operations[0].Type != "screenReplace" {
		t.Fatal("staged UI edits could not be normalized to an atomic replacement", patch, err)
	}
	plan := Plan{Scene: mustProjectView(t, p, p.ActiveLevelID), GameUIEdits: patch}
	candidate, err := p.projectForPlan(plan)
	if err != nil || !reflect.DeepEqual(candidate.UI, after) {
		t.Fatal("normalized UI patch did not reproduce the staged project", err)
	}
	if _, err := aiAgentGameUIDiff(before, nil); err == nil {
		t.Fatal("unsupported full UI deletion was not rejected")
	}
}
