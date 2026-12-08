package studioapp

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func aiProjectContextFixture(t *testing.T) GameProject {
	t.Helper()
	p := sharedFunctionProject(t)
	p.Levels[1].Scene.Logic.Rules = append(p.Levels[1].Scene.Logic.Rules, LogicRule{
		ID: "context-marker", Name: "project-context-private-marker", Event: LogicEvent{Type: "start"},
		Conditions: []LogicCondition{}, Actions: []LogicAction{{Type: "message", Text: json.RawMessage(`"marker-body"`)}}, Once: false,
	})
	p.Assets = []Asset{{ID: "shared_mesh", Name: "나무 모델", Model: triangleAsset()}}
	for i := range p.Levels {
		for j := range p.Levels[i].Scene.Objects {
			object := &p.Levels[i].Scene.Objects[j]
			if object.ID == "door" || object.ID == "otherDoor" {
				object.AssetID = "shared_mesh"
			}
		}
	}
	if err := p.validate(); err != nil {
		t.Fatal("AI project context fixture", err)
	}
	return p
}

func TestAIProjectContextDistinguishesLevelsIndexesAssetsAndStripsGeometry(t *testing.T) {
	p := aiProjectContextFixture(t)
	before := projectFunctionAIJSON(t, p)
	ctx, err := aiProjectContext(&p)
	if err != nil {
		t.Fatal(err)
	}
	encoded := projectFunctionAIJSON(t, ctx)
	text := string(encoded)
	for _, want := range []string{
		`"id":"level-1"`, `"id":"other"`, `"name":"project-context-private-marker"`,
		`"id":"shared_mesh"`, `"name":"나무 모델"`, `"levelId":"level-1"`, `"levelId":"other"`,
		`"objectId":"door"`, `"objectId":"otherDoor"`,
	} {
		if !strings.Contains(text, want) {
			t.Fatal("whole-project context omitted a level, target or asset dependency", want)
		}
	}
	if bytes.Contains(encoded, []byte(`"vertices"`)) || bytes.Contains(encoded, []byte(`"indices"`)) || bytes.Contains(encoded, []byte(`0,0,0,1,0,0,0,1,0`)) {
		t.Fatal("model geometry entered AI project context")
	}
	if !bytes.Equal(before, projectFunctionAIJSON(t, p)) {
		t.Fatal("building the remote context mutated the project")
	}

	prefabProject := prefabCoreProject(t)
	prefabProject.Prefabs[0].Objects[0].Model = &Mesh{Name: "door mesh", Vertices: triangleAsset().Vertices, Indices: triangleAsset().Indices}
	prefabBefore := projectFunctionAIJSON(t, prefabProject)
	prefabContext, err := aiProjectContext(&prefabProject)
	if err != nil {
		t.Fatal(err)
	}
	prefabEncoded := projectFunctionAIJSON(t, prefabContext)
	if bytes.Contains(prefabEncoded, []byte(`"vertices"`)) || bytes.Contains(prefabEncoded, []byte(`0,0,0,1,0,0,0,1,0`)) || !bytes.Equal(prefabBefore, projectFunctionAIJSON(t, prefabProject)) {
		t.Fatal("prefab geometry entered context or was stripped from the authored project")
	}

	large := sharedFunctionProject(t)
	large.Levels[0].Scene.Objects = aiContextLargeSceneObjects(large.Levels[0].Scene.Objects)
	large.Levels[1].Scene.Objects = aiContextLargeSceneObjects(large.Levels[1].Scene.Objects)
	for i := range 16 {
		level := large.Levels[0]
		level.ID = fmt.Sprintf("large-%02d", i)
		level.Scene.Name = fmt.Sprintf("large-level-%02d", i)
		large.Levels = append(large.Levels, level)
	}
	if _, err := aiProjectContext(&large); err == nil || !strings.Contains(err.Error(), "512 KiB") {
		t.Fatal("oversize project context was not rejected", err)
	}
}

func aiContextLargeSceneObjects(objects []Object) []Object {
	result := append([]Object(nil), objects...)
	for len(result) < 256 {
		n := len(result)
		result = append(result, Object{ID: fmt.Sprintf("context-%03d", n), Type: "entity", Name: strings.Repeat("x", 80), Scale: 1, Components: &Components{Render: &RenderComponent{Shape: "box"}}})
	}
	return result
}

func TestRemoteAIProjectScopeIsOptInAndReadOnlyAcrossLevels(t *testing.T) {
	for _, scope := range []string{aiContextScopeCurrent, aiContextScopeProject} {
		t.Run(scope, func(t *testing.T) {
			p := aiProjectContextFixture(t)
			pngBytes := gameUITestPNG(t, 2, 2)
			pngPayload := base64.StdEncoding.EncodeToString(pngBytes)
			p.Assets = append(p.Assets, imageAssetFixture(t, "비공개 이미지", "image_private", pngBytes))
			p.promoteVersion()
			if err := p.validate(); err != nil {
				t.Fatal("AI image context fixture", err)
			}
			logic := cloneLogic(mustProjectView(t, p, p.ActiveLevelID).Logic)
			logic.Rules[0].Name = "AI current-level edit"
			response := projectFunctionAIPatch(t, logic, p.ProjectFunctions)
			calls := 0
			remote := &remoteAI{client: &http.Client{Transport: expressionTransport(func(request *http.Request) (*http.Response, error) {
				calls++
				if request.Header.Get("Authorization") != "Bearer scope-key" {
					t.Fatal("provider authorization header missing")
				}
				var body map[string]any
				if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
					t.Fatal(err)
				}
				requestText := body["input"].(string)
				if scope == aiContextScopeProject && !strings.Contains(requestText, "project-context-private-marker") {
					t.Fatal("explicit full-project scope omitted other-level rules")
				}
				if scope == aiContextScopeCurrent && strings.Contains(requestText, "project-context-private-marker") {
					t.Fatal("default scope sent another level's authored rules")
				}
				if !strings.Contains(requestText, `선택 ID "door"`) {
					t.Fatal("selected ID was omitted from provider request")
				}
				if strings.Contains(requestText, "scope-key") || strings.Contains(requestText, `0,0,0,1,0,0,0,1,0`) {
					t.Fatal("provider credential or model geometry entered request body")
				}
				if strings.Contains(requestText, pngPayload) {
					t.Fatal("provider request included project image PNG bytes")
				}
				return projectFunctionAIResponse(t, "openai", response), nil
			})}}
			before := projectFunctionAIJSON(t, p)
			plan, err := remote.plan(context.Background(), Settings{Provider: "openai", Model: "fixture", Endpoint: "https://fixture.invalid", ContextScope: scope}, "scope-key", PlanRequest{
				Prompt: "현재 레벨의 문 규칙을 바꿔 줘", Scene: mustProjectView(t, p, p.ActiveLevelID), SelectedID: "door", ProjectFunctions: p.ProjectFunctions, ProjectFunctionUsage: mustProjectFunctionUsage(t, p), Project: &p,
			})
			if err != nil {
				t.Fatal(err)
			}
			if calls != 1 || plan.Scene.Logic.Rules[0].Name != "AI current-level edit" || !bytes.Equal(before, projectFunctionAIJSON(t, p)) {
				t.Fatal("AI edit did not stay limited to the active-level proposal", calls)
			}
			if err := p.validatePlan(plan); err != nil {
				t.Fatal("cross-level project validation", err)
			}
		})
	}

	calls := 0
	remote := &remoteAI{client: &http.Client{Transport: expressionTransport(func(*http.Request) (*http.Response, error) {
		calls++
		return nil, nil
	})}}
	p := aiProjectContextFixture(t)
	if _, err := remote.plan(context.Background(), Settings{Provider: "openai", Model: "fixture", Endpoint: "https://fixture.invalid", ContextScope: aiContextScopeProject}, "scope-key", PlanRequest{
		Prompt: "현재 레벨 수정", Scene: mustProjectView(t, p, p.ActiveLevelID), ProjectFunctions: p.ProjectFunctions,
	}); err == nil || calls != 0 {
		t.Fatal("full-project scope without a project reached the provider", err, calls)
	}
}
