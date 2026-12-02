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

func lifecycleAISchemaJSON(t *testing.T, value any) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(projectFunctionAIJSON(t, value), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestLifecycleAISchemaClosedReferencesAndTypedTargets(t *testing.T) {
	p := prefabCoreProject(t)
	format, _, _ := editFormat("openai", "프리팹 생성 행동을 추가해 줘", p.Prefabs)
	s := lifecycleAISchemaJSON(t, format)
	defs := s["$defs"].(map[string]any)
	var walk func(any)
	walk = func(value any) {
		switch node := value.(type) {
		case []any:
			for _, child := range node {
				walk(child)
			}
		case map[string]any:
			if ref, ok := node["$ref"].(string); ok && (!strings.HasPrefix(ref, "#/$defs/") || defs[strings.TrimPrefix(ref, "#/$defs/")] == nil) {
				t.Fatalf("unresolved schema ref %q", ref)
			}
			if node["type"] == "object" {
				props := node["properties"].(map[string]any)
				required := map[string]bool{}
				for _, key := range node["required"].([]any) {
					required[key.(string)] = true
				}
				if node["additionalProperties"] != false || len(required) != len(props) {
					t.Fatal("open or partially required object", node)
				}
				for key := range props {
					if !required[key] {
						t.Fatal("optional property escaped closed variants", key)
					}
				}
			}
			for _, child := range node {
				walk(child)
			}
		}
	}
	walk(s)
	counts := map[string]int{}
	for _, raw := range defs["action7"].(map[string]any)["anyOf"].([]any) {
		props := raw.(map[string]any)["properties"].(map[string]any)
		kind := props["type"].(map[string]any)["enum"].([]any)[0].(string)
		counts[kind]++
		if kind == "spawn" && !reflect.DeepEqual(props["prefabId"].(map[string]any)["enum"], []any{"door-kit"}) {
			t.Fatal("invented prefab identity")
		}
		if kind == "destroy" || kind == "active" {
			for _, target := range props["target"].(map[string]any)["anyOf"].([]any) {
				if target.(map[string]any)["type"] == "string" {
					t.Fatal("new action accepts legacy raw ID", kind)
				}
			}
		}
	}
	if counts["spawn"] != 16 || counts["destroy"] != 1 || counts["active"] != 1 {
		t.Fatal("missing lifecycle variants", counts)
	}
	bindings := defs["spawnBindings"].(map[string]any)["anyOf"].([]any)[0].(map[string]any)["properties"].(map[string]any)
	for group, key := range map[string]string{"actors": "hero", "variables": "score", "signals": "notify", "portals": "exit"} {
		props := bindings[group].(map[string]any)["properties"].(map[string]any)
		if len(props) != 1 || props[key] == nil {
			t.Fatal("prefab input signature lost", group)
		}
	}
	for version := 1; version <= 6; version++ {
		raw := projectFunctionAIJSON(t, behaviorVariantsForVersion(componentCatalog()["actions"].([]fields), version))
		for _, action := range []string{`"spawn"`, `"destroy"`, `"active"`} {
			if bytes.Contains(raw, []byte(action)) {
				t.Fatalf("new action entered version%d schema", version)
			}
		}
	}
}

func TestLifecycleAIMetadataDoesNotTransmitPrefabBodies(t *testing.T) {
	p := prefabCoreProject(t)
	metadata := lifecycleAIContext(p.authoringContext(), &p)
	rows := metadata["prefabs"].([]fields)
	if len(rows) != 1 || len(rows[0]) != 5 || rows[0]["inputs"] == nil || rows[0]["spawnable"] != true {
		t.Fatal("wrong authoring signature metadata", rows)
	}
	for _, key := range []string{"objects", "logic", "model", "vertices", "prototypeId", "programId"} {
		if rows[0][key] != nil {
			t.Fatal("private prefab body leaked", key)
		}
	}
	if metadata["projectVersion"] != 11 || metadata["currentLevelId"] != "a" || len(metadata["levels"].([]fields)) != 2 {
		t.Fatal("existing project context missing")
	}
	for _, typ := range componentCatalog()["signalTypes"].([]fields) {
		if typ["value"] == "actor" {
			t.Fatal("actor signal offered")
		}
	}
}

func lifecycleAIEdit(t *testing.T, p GameProject) *GameplayLogic {
	t.Helper()
	logic := cloneLogic(mustProjectView(t, p, p.ActiveLevelID).Logic)
	logic.Version = 7
	logic.Variables = append(logic.Variables, LogicVariable{ID: "born", Name: "생성 결과", Scope: "level", Type: "actor", Initial: json.RawMessage(`null`)})
	var rule LogicRule
	if err := json.Unmarshal([]byte(`{"id":"create_door","name":"새 문 생성","event":{"type":"start"},"conditions":[],"actions":[{"type":"spawn","prefabId":"door-kit","bindings":{"actors":{"hero":{"kind":"actor","actor":"player"}},"variables":{"score":"game:score"},"signals":{"notify":"external"},"portals":{"exit":{"levelId":"b","actorId":"arrival"}}},"result":"level:born"}],"once":true}`), &rule); err != nil {
		t.Fatal(err)
	}
	logic.Rules = append(logic.Rules, rule)
	return logic
}

func TestLifecycleAIProject11FirstSpawnUsesRealRequestAndStrictValidation(t *testing.T) {
	for _, provider := range []string{"openai", "ollama"} {
		t.Run(provider, func(t *testing.T) {
			p := prefabCoreProject(t)
			if err := p.validate(); err != nil {
				t.Fatal("fixture", err)
			}
			before := projectFunctionAIJSON(t, p)
			logic := lifecycleAIEdit(t, p)
			response := projectFunctionAIPatch(t, logic, p.ProjectFunctions)
			calls := 0
			remote := &remoteAI{client: &http.Client{Transport: expressionTransport(func(request *http.Request) (*http.Response, error) {
				calls++
				if request.URL.Host != "fixture.invalid" || request.Header.Get("Authorization") != "" {
					t.Fatal("unexpected destination or credentials")
				}
				var input map[string]any
				if err := json.NewDecoder(request.Body).Decode(&input); err != nil {
					t.Fatal(err)
				}
				encoded := projectFunctionAIJSON(t, input)
				if !bytes.Contains(encoded, []byte("spawnBindings")) || !bytes.Contains(encoded, []byte("door-kit")) {
					t.Fatal("request omitted project authoring context")
				}
				return projectFunctionAIResponse(t, provider, response), nil
			})}}
			plan, err := remote.plan(context.Background(), Settings{Provider: provider, Model: "fixture", Endpoint: "https://fixture.invalid"}, "", PlanRequest{Prompt: "플레이를 시작하면 입력을 연결한 문을 하나 더 생성해 줘", Scene: mustProjectView(t, p, p.ActiveLevelID), ProjectFunctions: p.ProjectFunctions, Project: &p})
			if err != nil {
				t.Fatal(err)
			}
			if calls != 1 || plan.Scene.Version != 12 || plan.Scene.Logic.Version != 7 {
				t.Fatal("first edit was not promoted once", calls, plan.Scene.Version)
			}
			if err := p.validatePlan(plan); err != nil {
				t.Fatal("full project validation", err)
			}
			if !bytes.Equal(before, projectFunctionAIJSON(t, p)) {
				t.Fatal("generation mutated original project")
			}
			// The same new AST cannot be loaded under an understated file version.
			wrong := p
			wrong.Levels = append([]Level(nil), p.Levels...)
			wrong.Levels[0].Scene.Logic = logic
			if err := wrong.validate(); err == nil {
				t.Fatal("strict old-version file accepted lifecycle edit")
			}
			invalid := strings.Replace(response, `"hero":{"kind":"actor","actor":"player"}`, `"hero":{"kind":"actor","actor":"arrival"}`, 1)
			if _, err := decodePlanAuthoring(mustProjectView(t, p, p.ActiveLevelID), invalid, p.ProjectFunctions, p.authoringContext()); err == nil {
				t.Fatal("spawn capability mismatch accepted")
			}
			invalid = strings.Replace(response, `"prefabId":"door-kit"`, `"prefabId":"door-kit","prototypeId":"internal"`, 1)
			if _, err := decodePlanAuthoring(mustProjectView(t, p, p.ActiveLevelID), invalid, p.ProjectFunctions, p.authoringContext()); err == nil {
				t.Fatal("internal compiled identity accepted as authoring")
			}
		})
	}
}
