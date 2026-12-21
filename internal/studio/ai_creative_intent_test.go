package studioapp

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestRemoteAIRequestIncludesSelectedObjectsIntentAndOptedInProjectContext(t *testing.T) {
	project := aiCreativeIntentProjectWithUI(t)
	scene := mustProjectView(t, project, project.ActiveLevelID)
	if len(scene.Objects) < 2 || len(scene.Logic.Rules) == 0 {
		t.Fatal("fixture needs two selectable objects and an editable rule")
	}
	selected := []string{scene.Objects[0].ID, scene.Objects[1].ID}
	logic := cloneLogic(scene.Logic)
	logic.Rules[0].Name = "AI current-level edit"
	response := projectFunctionAIPatch(t, logic, project.ProjectFunctions)
	screen, node := project.UI.Screens[0], project.UI.Screens[0].Nodes[0]
	uiSelection := &AIRequestUISelection{ScreenID: screen.ID, ScreenName: screen.Name, ScreenRole: screen.Role, NodeID: node.ID, NodeName: node.Name}
	calls := 0
	remote := &remoteAI{client: &http.Client{Transport: expressionTransport(func(request *http.Request) (*http.Response, error) {
		calls++
		var body map[string]any
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		text, ok := body["input"].(string)
		if !ok {
			t.Fatal("provider input missing")
		}
		for _, want := range append(append([]string(nil), selected...), "persistent-creative-intent", "project-context-private-marker", screen.ID, screen.Name, node.ID, node.Name) {
			if !strings.Contains(text, want) {
				t.Fatalf("provider input omitted selected object, intent or project context %q", want)
			}
		}
		return projectFunctionAIResponse(t, "openai", response), nil
	})}}
	plan, err := remote.plan(context.Background(), Settings{Provider: "openai", Model: "fixture", Endpoint: "https://fixture.invalid", ContextScope: aiContextScopeProject}, "", PlanRequest{
		Prompt: "현재 규칙을 바꿔 줘", Scene: scene, SelectedID: selected[0], SelectedIDs: selected,
		CreativeIntent: "persistent-creative-intent", ProjectContext: &project,
		UISelection:      uiSelection,
		ProjectFunctions: project.ProjectFunctions, ProjectFunctionUsage: mustProjectFunctionUsage(t, project),
	})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 || plan.Scene.Logic.Rules[0].Name != "AI current-level edit" {
		t.Fatal("request context did not produce a current-scene plan", calls, plan.Summary)
	}
}

func TestRemoteAIAgentCarriesCreatorContextIntoOutlineAndEditStep(t *testing.T) {
	project := aiCreativeIntentProjectWithUI(t)
	scene := mustProjectView(t, project, project.ActiveLevelID)
	selected := []string{scene.Objects[0].ID, scene.Objects[1].ID}
	screen, node := project.UI.Screens[0], project.UI.Screens[0].Nodes[0]
	uiSelection := &AIRequestUISelection{ScreenID: screen.ID, ScreenName: screen.Name, ScreenRole: screen.Role, NodeID: node.ID, NodeName: node.Name}
	calls := 0
	remote := &remoteAI{client: &http.Client{Transport: expressionTransport(func(request *http.Request) (*http.Response, error) {
		calls++
		var body map[string]any
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		input, _ := body["input"].(string)
		for _, want := range []string{"agent-creative-intent", screen.Name, node.Name} {
			if !strings.Contains(input, want) {
				t.Fatalf("agent provider call %d omitted request context %q", calls, want)
			}
		}
		if calls == 1 {
			for _, id := range selected {
				if !strings.Contains(input, id) {
					t.Fatalf("agent outline omitted selected object %q", id)
				}
			}
			return projectFunctionAIResponse(t, "openai", aiAgentText(t, aiAgentOutline{Summary: "속도를 두 단계로 바꿉니다.", Steps: aiAgentSteps("level-1", "속도를 8로 변경하기", "속도를 9로 최종 조정하기")})), nil
		}
		if calls == 2 {
			for _, id := range selected {
				if !strings.Contains(input, id) {
					t.Fatalf("first edit step omitted selected object %q", id)
				}
			}
			var edit map[string]any
			if err := json.Unmarshal([]byte(aiAgentEdit("첫 단계에서 선택한 오브젝트를 제거했습니다.", nil, 8)), &edit); err != nil {
				t.Fatal(err)
			}
			edit["removeIds"] = []string{selected[0]}
			return projectFunctionAIResponse(t, "openai", aiAgentText(t, edit)), nil
		}
		selectionContext := "현재 요청에서 선택한 오브젝트 ID(현재 장면에 있는 항목만): "
		selectionStart := strings.Index(input, selectionContext)
		if selectionStart < 0 {
			t.Fatal("second edit step omitted surviving valid selection context")
		}
		selectionLine := strings.SplitN(input[selectionStart:], "\n", 2)[0]
		if strings.Contains(selectionLine, selected[0]) || !strings.Contains(selectionLine, selected[1]) {
			t.Fatalf("second edit step must omit the removed selection and retain the surviving one: %q", selectionLine)
		}
		return projectFunctionAIResponse(t, "openai", aiAgentEdit("두 번째 단계에서 속도를 9로 변경했습니다.", nil, 9)), nil
	})}}
	plan, err := remote.plan(context.Background(), Settings{Provider: "openai", Model: "fixture", Endpoint: "https://fixture.invalid", AgentMode: true, ContextScope: aiContextScopeProject}, "", PlanRequest{
		Prompt: "선택한 대상에 맞춰 속도를 조정해 줘", Scene: scene, SelectedID: selected[0], SelectedIDs: selected,
		CreativeIntent: "agent-creative-intent", UISelection: uiSelection, ProjectContext: &project,
		ProjectFunctions: project.ProjectFunctions, ProjectFunctionUsage: mustProjectFunctionUsage(t, project),
	})
	if err != nil || calls != 3 || plan.Scene.Speed != 9 {
		t.Fatal("agent did not preserve request context through a validated edit", calls, plan.Summary, err)
	}
}

func aiCreativeIntentProjectWithUI(t *testing.T) GameProject {
	t.Helper()
	project := aiProjectContextFixture(t)
	project.Levels[0].ID = "intent-level-a"
	project.StartLevelID = "intent-level-a"
	project.ActiveLevelID = "intent-level-a"
	uiProject := gameUITestProject(t)
	project.UI = cloneGameUI(uiProject.UI)
	active := project.level(project.ActiveLevelID)
	for _, variable := range uiProject.level(uiProject.ActiveLevelID).Scene.Logic.Variables {
		found := false
		for _, existing := range active.Scene.Logic.Variables {
			if existing.ID == variable.ID {
				found = true
				break
			}
		}
		if !found {
			active.Scene.Logic.Variables = append(active.Scene.Logic.Variables, variable)
		}
	}
	for i := range project.UI.Screens {
		project.UI.Screens[i].Levels = []string{project.ActiveLevelID}
	}
	project.promoteVersion()
	if err := project.validate(); err != nil {
		t.Fatal("Game UI context fixture", err)
	}
	return project
}

func TestPlanRequestContextRejectsOversizedIntentUnknownSelectionAndMismatchedProject(t *testing.T) {
	project := aiProjectContextFixture(t)
	scene := mustProjectView(t, project, project.ActiveLevelID)
	tests := []struct {
		name string
		edit func(*PlanRequest)
	}{
		{name: "intent limit", edit: func(request *PlanRequest) { request.CreativeIntent = strings.Repeat("한", maxAICreativeIntentRunes+1) }},
		{name: "unknown selection", edit: func(request *PlanRequest) { request.SelectedIDs = []string{"missing-object"} }},
		{name: "project scene mismatch", edit: func(request *PlanRequest) { request.ProjectContext = &project; request.Scene.Name = "stale scene" }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := PlanRequest{Scene: scene}
			test.edit(&request)
			if err := validatePlanRequestContext(&request); err == nil {
				t.Fatal("invalid request context was accepted")
			}
		})
	}
}
