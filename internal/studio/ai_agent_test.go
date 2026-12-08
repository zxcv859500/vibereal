package studioapp

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"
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

func aiAgentEditWithProjectFunctions(summary string, theme any, speed any, functions []LogicFunction) string {
	var edit map[string]any
	_ = json.Unmarshal([]byte(aiAgentEdit(summary, theme, speed)), &edit)
	edit["projectFunctions"] = functions
	return aiAgentTextNoFail(edit)
}

func aiAgentTextNoFail(v any) string {
	raw, _ := json.Marshal(v)
	return string(raw)
}

func aiAgentSteps(levelID string, instructions ...string) []aiAgentStep {
	steps := make([]aiAgentStep, len(instructions))
	for i, instruction := range instructions {
		steps[i] = aiAgentStep{LevelID: levelID, Instruction: instruction}
	}
	return steps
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
			return aiUsageResponse(t, "openai", aiAgentText(t, aiAgentOutline{Summary: "환경과 속도를 정리합니다.", Steps: aiAgentSteps(p.ActiveLevelID, "테마를 노을로 바꾸기", "이동 속도를 8로 바꾸기")}), 10, 2), nil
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

func TestRemoteAIAgentStagesCrossLevelChangesIntoOnePreviewAndUndo(t *testing.T) {
	p := sharedFunctionProject(t)
	activeID, otherID := p.Levels[0].ID, p.Levels[1].ID
	p.Levels[0].Scene.Name, p.Levels[0].Scene.Theme = "지상", "dusk"
	p.Levels[1].Scene.Name, p.Levels[1].Scene.Theme = "지하", "frost"
	p.ActiveLevelID = activeID
	if err := p.validate(); err != nil {
		t.Fatal(err)
	}
	original, err := p.portable()
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	remote := &remoteAI{client: &http.Client{Transport: expressionTransport(func(request *http.Request) (*http.Response, error) {
		calls++
		var body map[string]any
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if calls == 1 {
			format := body["text"].(map[string]any)["format"].(map[string]any)
			encoded, _ := json.Marshal(format)
			if format["name"] != "agent_plan" || !bytes.Contains(encoded, []byte(activeID)) || !bytes.Contains(encoded, []byte(otherID)) {
				t.Fatal("project-scoped outline did not expose only the two valid level choices", string(encoded))
			}
			input := body["input"].(string)
			if !strings.Contains(input, "지상") || !strings.Contains(input, "지하") || !strings.Contains(input, activeID) || !strings.Contains(input, otherID) {
				t.Fatal("project-scoped outline lacked level names and stable IDs", input)
			}
			outline := aiAgentOutline{Summary: "두 레벨과 공용 함수를 변경합니다.", Steps: []aiAgentStep{{LevelID: otherID, Instruction: "테마를 숲으로 바꾸기"}, {LevelID: activeID, Instruction: "이동 속도를 8로 바꾸고 요청된 공용 함수 이름도 변경하기"}}}
			return projectFunctionAIResponse(t, "openai", aiAgentText(t, outline)), nil
		}
		if body["text"].(map[string]any)["format"].(map[string]any)["name"] != "scene_edit" {
			t.Fatal("targeted level edit did not use the validated scene editor")
		}
		input := body["input"].(string)
		start := strings.Index(input, "현재 장면 데이터\n")
		if start < 0 {
			t.Fatal("targeted step did not include its active scene")
		}
		start += len("현재 장면 데이터\n")
		end := strings.Index(input[start:], "\n공유 속성 카탈로그")
		if end < 0 {
			t.Fatal("targeted scene context was not delimited")
		}
		var scene Scene
		if err := json.Unmarshal([]byte(input[start:start+end]), &scene); err != nil {
			t.Fatal(err)
		}
		switch calls {
		case 2:
			if scene.Name != "지하" || scene.Theme != "frost" {
				t.Fatal("first step did not target the requested non-active level", scene.Name, scene.Theme)
			}
			return projectFunctionAIResponse(t, "openai", aiAgentEdit("지하 테마를 숲으로 변경했습니다.", "grove", nil)), nil
		case 3:
			if scene.Name != "지상" || scene.Theme != "dusk" {
				t.Fatal("second step did not return to the original active level", scene.Name, scene.Theme)
			}
			functions := cloneFunctions(p.ProjectFunctions)
			functions[0].Name = "함께 변경한 공용 함수"
			return projectFunctionAIResponse(t, "openai", aiAgentEditWithProjectFunctions("지상 속도와 공용 함수를 변경했습니다.", nil, 8, functions)), nil
		default:
			t.Fatalf("unexpected provider call %d", calls)
			return nil, nil
		}
	})}}
	plan, err := remote.plan(context.Background(), Settings{Provider: "openai", Model: "fixture", Endpoint: "https://fixture.invalid", AgentMode: true, ContextScope: aiContextScopeProject}, "", PlanRequest{
		Prompt: "지하 테마를 숲으로, 지상 속도를 8로 바꾸고 공용 함수 이름을 함께 바꿔 줘", Scene: mustProjectView(t, p, activeID), ProjectFunctions: p.ProjectFunctions, Project: &p,
	})
	if err != nil || calls != 3 || plan.projectCandidate == nil {
		t.Fatal("agent did not stage one full project candidate", calls, err)
	}
	if plan.projectCandidate.ActiveLevelID != activeID || plan.projectCandidate.Levels[0].Scene.Speed != 8 || plan.projectCandidate.Levels[0].Scene.Theme != "dusk" || plan.projectCandidate.Levels[1].Scene.Theme != "grove" || plan.projectCandidate.ProjectFunctions[0].Name != "함께 변경한 공용 함수" {
		t.Fatal("agent candidate did not preserve targeted edits and the original active level", plan.projectCandidate.Levels)
	}
	if err := p.validatePlan(plan); err != nil {
		t.Fatal("multi-level candidate failed full project validation", err)
	}
	current, err := p.portable()
	if err != nil || !bytes.Equal(original, current) {
		t.Fatal("agent changed the source project before approval", err)
	}

	d := projectFunctionDesktop(t, p)
	var previewOutput bytes.Buffer
	d.wire = newDesktopWriter(&previewOutput)
	activeScene, _ := json.Marshal(plan.Scene)
	d.finish(taskResult{kind: "plan", version: d.version, raw: activeScene, projectCandidate: plan.projectCandidate, message: plan.Summary, prompt: "지하와 지상 편집", preview: true})
	if err := d.wire.finish(time.Second); err != nil {
		t.Fatal(err)
	}
	var packet struct {
		Type    string              `json:"type"`
		Changes []planPreviewChange `json:"changes"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(previewOutput.Bytes()), &packet); err != nil || packet.Type != "planPreview" {
		t.Fatal("multi-level review did not stage a single project preview", packet, err)
	}
	levelGroups := map[string]bool{}
	var sharedFunctionGroup bool
	for _, change := range packet.Changes {
		if strings.Contains(change.Name, "테마") || strings.Contains(change.Name, "이동 속도") {
			levelGroups[change.Group] = true
		}
		if change.Group == "공용 함수" {
			sharedFunctionGroup = true
		}
	}
	if !levelGroups["레벨 · 지하"] || !levelGroups["레벨 · 지상"] || !sharedFunctionGroup || d.project.Levels[1].Scene.Theme != "frost" || d.project.ProjectFunctions[0].Name == "함께 변경한 공용 함수" || len(d.undo) != 0 {
		t.Fatal("preview did not distinguish both levels and the shared function while keeping the saved project untouched", packet.Changes)
	}

	var applyOutput bytes.Buffer
	d.wire = newDesktopWriter(&applyOutput)
	if err := d.handle(desktopInput{Type: "applyPlan", PlanToken: d.pendingPlan.Token, BaseProjectRevision: d.pendingPlan.BaseProjectRevision}); err != nil {
		t.Fatal(err)
	}
	if err := d.wire.finish(time.Second); err != nil {
		t.Fatal(err)
	}
	if len(d.undo) != 1 || d.project.Levels[0].Scene.Speed != 8 || d.project.Levels[1].Scene.Theme != "grove" || d.project.ProjectFunctions[0].Name != "함께 변경한 공용 함수" {
		t.Fatal("approval did not atomically commit all level changes as one undo item", len(d.undo), d.project.Levels)
	}
	saved, err := d.app.readProject()
	if err != nil || saved.Game == nil || saved.Game.Levels[1].Scene.Theme != "grove" || saved.Game.Levels[0].Scene.Speed != 8 || saved.Game.ProjectFunctions[0].Name != "함께 변경한 공용 함수" {
		t.Fatal("restart source did not contain the complete multi-level transaction", err)
	}
	var undoOutput bytes.Buffer
	d.wire = newDesktopWriter(&undoOutput)
	if err := d.handle(desktopInput{Type: "undo"}); err != nil || d.project.Levels[0].Scene.Speed != p.Levels[0].Scene.Speed || d.project.Levels[1].Scene.Theme != "frost" || d.project.ProjectFunctions[0].Name != p.ProjectFunctions[0].Name {
		t.Fatal("one undo did not restore every level and the shared function", err)
	}
	if err := d.wire.finish(time.Second); err != nil {
		t.Fatal(err)
	}
	var redoOutput bytes.Buffer
	d.wire = newDesktopWriter(&redoOutput)
	if err := d.handle(desktopInput{Type: "redo"}); err != nil || d.project.Levels[0].Scene.Speed != 8 || d.project.Levels[1].Scene.Theme != "grove" || d.project.ProjectFunctions[0].Name != "함께 변경한 공용 함수" {
		t.Fatal("one redo did not restore every level and the shared function", err)
	}
	if err := d.wire.finish(time.Second); err != nil {
		t.Fatal(err)
	}
}

func TestRemoteAIAgentCurrentContextCannotTargetAnotherLevel(t *testing.T) {
	p := sharedFunctionProject(t)
	otherID := p.Levels[1].ID
	p.Levels[1].Scene.Name = "비공개 레벨 이름"
	if err := p.validate(); err != nil {
		t.Fatal(err)
	}
	calls := 0
	remote := &remoteAI{client: &http.Client{Transport: expressionTransport(func(request *http.Request) (*http.Response, error) {
		calls++
		var body map[string]any
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if calls != 1 {
			t.Fatalf("out-of-scope level plan reached a scene editing call: %d", calls)
		}
		format := body["text"].(map[string]any)["format"].(map[string]any)
		encoded, _ := json.Marshal(format)
		input := body["input"].(string)
		if bytes.Contains(encoded, []byte(otherID)) || strings.Contains(input, otherID) || strings.Contains(input, "비공개 레벨 이름") {
			t.Fatal("current-level scope disclosed another level", string(encoded), input)
		}
		outline := aiAgentOutline{Summary: "다른 레벨 변경", Steps: []aiAgentStep{{LevelID: otherID, Instruction: "테마 변경"}}}
		return projectFunctionAIResponse(t, "openai", aiAgentText(t, outline)), nil
	})}}
	before, err := p.portable()
	if err != nil {
		t.Fatal(err)
	}
	_, err = remote.plan(context.Background(), Settings{Provider: "openai", Model: "fixture", Endpoint: "https://fixture.invalid", AgentMode: true, ContextScope: aiContextScopeCurrent}, "", PlanRequest{
		Prompt: "다른 레벨의 색을 바꿔 줘", Scene: mustProjectView(t, p, p.ActiveLevelID), ProjectFunctions: p.ProjectFunctions, Project: &p,
	})
	if err == nil || !strings.Contains(err.Error(), "단계의 레벨을 확인") || calls != 1 {
		t.Fatal("agent accepted a target outside the user's current-level context", calls, err)
	}
	after, marshalErr := p.portable()
	if marshalErr != nil || !bytes.Equal(before, after) {
		t.Fatal("rejected current-scope plan changed the project", marshalErr)
	}
}

func TestRemoteAIAgentFailureAndCancellationDiscardStagedEdits(t *testing.T) {
	t.Run("later step failure", func(t *testing.T) {
		p := sharedFunctionProject(t)
		activeID := p.ActiveLevelID
		otherID := p.Levels[0].ID
		if otherID == activeID {
			otherID = p.Levels[1].ID
		}
		if active := p.level(activeID); active != nil {
			active.Scene.Name, active.Scene.Theme = "지상", "dusk"
		}
		if other := p.level(otherID); other != nil {
			other.Scene.Name, other.Scene.Theme = "지하", "frost"
		}
		if err := p.validate(); err != nil {
			t.Fatal(err)
		}
		original := projectFunctionAIJSON(t, p)
		calls := 0
		remote := &remoteAI{client: &http.Client{Transport: expressionTransport(func(request *http.Request) (*http.Response, error) {
			calls++
			if calls == 1 {
				return projectFunctionAIResponse(t, "openai", aiAgentText(t, aiAgentOutline{Summary: "두 레벨 편집", Steps: []aiAgentStep{{LevelID: otherID, Instruction: "지하 테마 변경"}, {LevelID: activeID, Instruction: "지상 속도 변경"}}})), nil
			}
			if calls == 2 {
				var body map[string]any
				if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
					t.Fatal(err)
				}
				input, _ := body["input"].(string)
				if !strings.Contains(input, "\"theme\":\"frost\"") {
					t.Fatal("first staged edit did not target the other level")
				}
				return projectFunctionAIResponse(t, "openai", aiAgentEdit("테마 변경", "dusk", nil)), nil
			}
			return projectFunctionAIResponse(t, "openai", `{"summary":"잘못된 속도","speed":999}`), nil
		})}}
		_, err := remote.plan(context.Background(), Settings{Provider: "openai", Model: "fixture", Endpoint: "https://fixture.invalid", AgentMode: true, ContextScope: aiContextScopeProject}, "", PlanRequest{
			Prompt: "테마와 속도를 바꿔 줘", Scene: mustProjectView(t, p, p.ActiveLevelID), ProjectFunctions: p.ProjectFunctions, Project: &p,
		})
		if err == nil || !strings.Contains(err.Error(), "2/2단계 실패") || !strings.Contains(err.Error(), "레벨 \"지상\"") || !strings.Contains(err.Error(), "저장되지 않았고") || calls != 4 {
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
			return projectFunctionAIResponse(t, "openai", aiAgentText(t, aiAgentOutline{Summary: "두 단계", Steps: aiAgentSteps(p.ActiveLevelID, "첫 번째", "두 번째")})), nil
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
			return projectFunctionAIResponse(t, "openai", aiAgentText(t, aiAgentOutline{Summary: "속도 조정", Steps: aiAgentSteps(p.ActiveLevelID, "이동 속도를 바꿔 줘")})), nil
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
			return projectFunctionAIResponse(t, "openai", aiAgentText(t, aiAgentOutline{Summary: "함수 수정", Steps: aiAgentSteps(singleLevel(sample()).ActiveLevelID, "공용 함수를 변경")})), nil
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
	if err := (aiAgentOutline{Summary: "", Steps: aiAgentSteps("a", "one")}).validate(map[string]bool{"a": true}); err == nil {
		t.Fatal("empty outline summary accepted")
	}
	if err := (aiAgentOutline{Summary: "too many", Steps: aiAgentSteps("a", "a", "b", "c", "d", "e")}).validate(map[string]bool{"a": true}); err == nil {
		t.Fatal("outline beyond four steps accepted")
	}
	if err := (aiAgentOutline{Summary: "외부 레벨", Steps: aiAgentSteps("missing", "바꾸기")}).validate(map[string]bool{"a": true}); err == nil {
		t.Fatal("outline accepted a level outside the explicitly allowed set")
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
