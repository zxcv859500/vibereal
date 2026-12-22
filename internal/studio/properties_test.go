package studioapp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/dop251/goja"
)

func propertyValue(id, target string) json.RawMessage {
	return json.RawMessage(fmt.Sprintf(`{"kind":"property","property":%q,"target":%s}`, id, target))
}

func propertyScene(t *testing.T) Scene {
	t.Helper()
	s := functionScene(t)
	s.Version, s.Logic.Version = 9, 5
	f := &s.Logic.Functions[0]
	f.Parameters[0].RequiresCollision = nil
	f.Parameters[0].Requires = []string{"collider"}
	f.Actions = []LogicAction{{Type: "return", Value: propertyValue("physics.mass", `{"kind":"parameter","parameter":"door"}`)}}
	if err := s.validate(); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestPropertiesExampleProjectAndCallerVersions(t *testing.T) {
	raw, err := os.ReadFile("../../examples/Property-Lab.vibereal.json")
	if err != nil {
		t.Fatal(err)
	}
	p, err := parseProject(raw)
	if err != nil {
		t.Fatal("editor must accept the runtime example", err)
	}
	if p.Version != 9 || p.ActiveLevelID != "lab" || p.StartLevelID != "lab" || len(p.Levels) != 2 {
		t.Fatal("example project metadata")
	}
	if p.level("lab").Scene.Version != 9 || p.level("lab").Scene.Logic.Version != 5 || p.level("report").Scene.Version != 8 || p.level("report").Scene.Logic.Version != 4 {
		t.Fatal("example caller versions")
	}
	encoded, err := p.portable()
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := parseProject(encoded)
	if err != nil {
		t.Fatal("example roundtrip", err)
	}
	encodedAgain, err := loaded.portable()
	if err != nil || !bytes.Equal(encoded, encodedAgain) {
		t.Fatal("example canonical save changed", err)
	}
}

func TestPropertiesCatalogMatchesRuntimeAndTypedReads(t *testing.T) {
	vm := goja.New()
	raw, err := os.ReadFile("../../web/scene/components.js")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = vm.RunString(string(raw)); err != nil {
		t.Fatal(err)
	}
	value, err := vm.RunString(`JSON.stringify(VibeComponents.properties)`)
	if err != nil {
		t.Fatal(err)
	}
	var runtime []struct{ ID, Type, Requires string }
	if err = json.Unmarshal([]byte(value.String()), &runtime); err != nil {
		t.Fatal(err)
	}
	if len(runtime) != 59 || len(actorProperties) != 59 {
		t.Fatal("closed registry must have 59 entries", len(runtime), len(actorProperties))
	}
	byID := map[string]actorProperty{}
	for _, p := range actorProperties {
		if _, exists := byID[p.ID]; exists || p.Label == "" || p.Description == "" {
			t.Fatal("invalid catalog", p)
		}
		byID[p.ID] = p
	}
	for _, p := range runtime {
		other, ok := byID[p.ID]
		if !ok || other.Type != p.Type || other.Requires != p.Requires {
			t.Fatal("Go/JS property mismatch", p, other)
		}
		delete(byID, p.ID)
	}
	if len(byID) != 0 {
		t.Fatal("missing runtime properties", byID)
	}
	o := Object{ID: "all", Type: "entity", Components: &Components{Render: &RenderComponent{}, Collider: &ColliderComponent{}, Trigger: &TriggerComponent{}, Controller: &ControllerComponent{}}}
	ctx := expressionContext{Version: 18, Objects: map[string]Object{o.ID: o}}
	for _, p := range actorProperties {
		got, err := ctx.infer(propertyValue(p.ID, `{"kind":"actor","actor":"all"}`))
		if err != nil || got.Kind != p.Type || got.Literal != nil {
			t.Fatal("typed property", p.ID, got, err)
		}
	}
	legacy := ctx
	legacy.Version = 17
	if _, err := legacy.infer(propertyValue("navigation.status", `{"kind":"actor","actor":"all"}`)); err == nil {
		t.Fatal("navigation status was accepted before behavior format 18")
	}
	var status fields
	for _, candidate := range propertyCatalog() {
		if candidate["id"] == "navigation.status" {
			status = candidate
		}
	}
	if status["minimumVersion"] != 18 {
		t.Fatal("navigation status catalog version", status)
	}
	catalog := componentCatalog()
	expressions := catalog["expressions"].(fields)
	if catalog["version"] != 18 || expressions["version"] != 6 || len(expressions["properties"].([]fields)) != 59 || len(expressions["safeProperties"].([]fields)) != 2 || len(expressions["actorRequirements"].([]fields)) != 6 {
		t.Fatal("catalog negotiation metadata")
	}
}

func TestComponentCatalogDefaultsAreAcceptedByRuntime(t *testing.T) {
	vm := goja.New()
	raw, err := os.ReadFile("../../web/scene/components.js")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = vm.RunString(string(raw)); err != nil {
		t.Fatal("load runtime component validator:", err)
	}
	components, ok := componentCatalog()["components"].([]fields)
	if !ok || len(components) != 7 {
		t.Fatalf("expected seven shared component descriptors, got %#v", components)
	}
	for _, component := range components {
		id, _ := component["id"].(string)
		fieldList, ok := component["fields"].([]fields)
		if id == "" || !ok || len(fieldList) == 0 {
			t.Fatalf("invalid component descriptor: %#v", component)
		}
		defaults := map[string]any{}
		for _, field := range fieldList {
			key, keyOK := field["key"].(string)
			value, hasDefault := field["default"]
			if !keyOK || key == "" || !hasDefault {
				t.Fatalf("component %s field must provide a key and runtime default: %#v", id, field)
			}
			defaults[key] = value
		}
		if id == "hinge" {
			defaults["connectedTo"] = "target"
		}
		if id == "animation" {
			delete(defaults, "upperBodyRoot")
			delete(defaults, "rootMotionNode")
			delete(defaults, "events")
		}
		componentCandidate := map[string]any{id: defaults}
		if id == "hinge" {
			componentCandidate["collider"] = map[string]any{"kind": "dynamic", "shape": "box", "mass": 1.0, "friction": .5, "bounce": 0.0, "size": []any{1.0, 1.0, 1.0}, "offset": []any{0.0, 0.0, 0.0}}
		}
		if id == "animation" {
			componentCandidate["controller"] = map[string]any{"speed": 4.0, "jump": 7.35}
		}
		candidateBytes, err := json.Marshal(componentCandidate)
		if err != nil {
			t.Fatalf("marshal %s defaults: %v", id, err)
		}
		var candidate map[string]any
		if err := json.Unmarshal(candidateBytes, &candidate); err != nil {
			t.Fatalf("decode %s defaults: %v", id, err)
		}
		actor := map[string]any{"type": "entity", "components": candidate}
		if id == "animation" {
			actor["assetId"] = "skeletal"
		}
		if err := vm.Set("candidate", candidate); err != nil {
			t.Fatalf("set %s defaults: %v", id, err)
		}
		if err := vm.Set("actor", actor); err != nil {
			t.Fatalf("set %s runtime actor: %v", id, err)
		}
		value, err := vm.RunString(`JSON.stringify(VibeComponents.components(candidate,actor,{projectVersion:37,componentTypes:new Map()}))`)
		if err != nil {
			t.Fatalf("runtime rejected %s catalog defaults: %v", id, err)
		}
		var normalized map[string]map[string]any
		if err := json.Unmarshal([]byte(value.String()), &normalized); err != nil {
			t.Fatalf("decode normalized %s component: %v", id, err)
		}
		if _, ok := normalized[id]; !ok {
			t.Fatalf("runtime omitted component %s after applying its catalog defaults: %#v", id, normalized)
		}
		expected := candidate[id].(map[string]any)
		if !reflect.DeepEqual(expected, normalized[id]) {
			t.Fatalf("runtime changed %s catalog defaults: got %#v, want %#v", id, normalized[id], expected)
		}
		if id == "collider" {
			for key, want := range map[string]int{"collisionGroup": 1, "collisionMask": -1} {
				var descriptor fields
				for _, field := range fieldList {
					if field["key"] == key {
						descriptor = field
						break
					}
				}
				if descriptor["default"] != want || descriptor["integer"] != true || descriptor["min"] != -2147483648 || descriptor["max"] != 2147483647 {
					t.Fatalf("invalid %s bit-mask metadata: %#v", key, descriptor)
				}
			}
		}
	}
}

func TestGenericEntityComponentCompositionRoundTripsAndMatchesRuntime(t *testing.T) {
	s := sample()
	// Replace the seeded player actor with a generic entity. The scene still
	// has exactly one controller, now supplied by its custom component set.
	s.Objects[0].Type = "entity"
	group, mask := 4.0, 2.0
	s.Objects[0].Components = &Components{
		Render:     &RenderComponent{Shape: "sphere"},
		Collider:   &ColliderComponent{Kind: "dynamic", Shape: "box", Mass: 2.5, Friction: .25, Bounce: .6, Size: Vector3{2.4, .6, 1.1}, Offset: Vector3{.2, .7, -.3}, CollisionGroup: &group, CollisionMask: &mask},
		Trigger:    &TriggerComponent{Shape: "sphere", Size: Vector3{1.5, 2, .75}, Offset: Vector3{0, .8, 0}},
		Controller: &ControllerComponent{Speed: 6.25, Jump: 9.5},
	}
	project := singleLevel(s)
	project.promoteVersion()
	if err := project.validate(); err != nil {
		t.Fatal("validate composed entity:", err)
	}
	raw, err := project.portable()
	if err != nil {
		t.Fatal("save composed entity:", err)
	}
	loaded, err := parseProject(raw)
	if err != nil {
		t.Fatal("reopen composed entity:", err)
	}
	if loaded.Levels[0].Scene.Version < 5 || len(loaded.Levels[0].Scene.Objects) != 2 {
		t.Fatal("component composition did not preserve format or object count")
	}
	if loaded.Levels[0].Scene.Objects[0].Type != "entity" {
		t.Fatal("generic entity type changed during save/reopen")
	}
	components := loaded.Levels[0].Scene.Objects[0].Components
	if components == nil || components.Render == nil || components.Collider == nil || components.Trigger == nil || components.Controller == nil ||
		components.Render.Shape != "sphere" || components.Collider.Kind != "dynamic" || components.Collider.Size != (Vector3{2.4, .6, 1.1}) ||
		components.Collider.CollisionGroup == nil || *components.Collider.CollisionGroup != 4 || components.Collider.CollisionMask == nil || *components.Collider.CollisionMask != 2 ||
		components.Trigger.Shape != "sphere" || components.Trigger.Offset != (Vector3{0, .8, 0}) || components.Controller.Speed != 6.25 || components.Controller.Jump != 9.5 {
		t.Fatalf("saved component composition changed: %#v", components)
	}

	vm := goja.New()
	runtimeSource, err := os.ReadFile("../../web/scene/components.js")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := vm.RunString(string(runtimeSource)); err != nil {
		t.Fatal("load runtime component validator:", err)
	}
	candidateBytes, err := json.Marshal(components)
	if err != nil {
		t.Fatal(err)
	}
	var candidate map[string]any
	if err := json.Unmarshal(candidateBytes, &candidate); err != nil {
		t.Fatal(err)
	}
	if err := vm.Set("candidate", candidate); err != nil {
		t.Fatal(err)
	}
	value, err := vm.RunString(`JSON.stringify(VibeComponents.components(candidate,{type:'entity'}))`)
	if err != nil {
		t.Fatal("runtime rejected saved component composition:", err)
	}
	var normalized, expected map[string]any
	if err := json.Unmarshal([]byte(value.String()), &normalized); err != nil {
		t.Fatal("decode runtime components:", err)
	}
	if err := json.Unmarshal(candidateBytes, &expected); err != nil {
		t.Fatal("decode saved components:", err)
	}
	if !reflect.DeepEqual(normalized, expected) {
		t.Fatalf("Go save/reopen and JavaScript component normalization differ: runtime=%#v saved=%#v", normalized, expected)
	}
}

func TestPropertiesStrictASTContextAndBudgets(t *testing.T) {
	ctx := expressionContext{Version: 5, Objects: map[string]Object{"rock": {ID: "rock", Type: "rock"}, "empty": {ID: "empty", Type: "entity"}}}
	good := string(propertyValue("transform.world.position.x", `{"kind":"actor","actor":"rock"}`))
	for _, raw := range []string{
		strings.Replace(good, `"property":"transform.world.position.x"`, `"property":"unknown"`, 1),
		strings.Replace(good, `"property":"transform.world.position.x"`, `"property":null`, 1),
		strings.Replace(good, `"property":"transform.world.position.x"`, `"property":3`, 1),
		strings.Replace(good, `"kind":"property"`, `"kind":"property","kind":"literal"`, 1),
		strings.Replace(good, `"target":`, `"Target":`, 1),
		strings.Replace(good, `"target":`, `"extra":true,"target":`, 1),
		string(propertyValue("visible", `null`)), string(propertyValue("visible", `"rock"`)),
		string(propertyValue("visible", `{"kind":"literal","value":"rock"}`)),
		string(propertyValue("visible", `{"kind":"actor","actor":"missing"}`)),
		string(propertyValue("visible", `{"kind":"event","field":"actor"}`)),
		string(propertyValue("physics.speed", `{"kind":"actor","actor":"empty"}`)),
		string(propertyValue("collider.mass", `{"kind":"actor","actor":"rock"}`)),
		string(propertyValue("visible", `{"kind":"parameter","parameter":"missing"}`)),
	} {
		if _, err := ctx.infer(json.RawMessage(raw)); err == nil {
			t.Fatal("invalid property accepted", raw)
		}
	}
	if _, err := ctx.infer(propertyValue("physics.speed", `{"kind":"actor","actor":"rock"}`)); err != nil {
		t.Fatal("implicit body", err)
	}
	for _, version := range []int{1, 2, 3, 4} {
		old := ctx
		old.Version = version
		if _, err := old.infer(json.RawMessage(good)); err == nil {
			t.Fatal("old grammar accepted property", version)
		}
	}
	ctx.Event = LogicEvent{Type: "contactBegin", Source: "rock"}
	if _, err := ctx.infer(propertyValue("physics.speed", `{"kind":"event","field":"actor"}`)); err != nil {
		t.Fatal("typed event target", err)
	}
	ctx.Project, ctx.FunctionID = true, "shared"
	ctx.Parameters = map[string]LogicParameter{"a": {ID: "a", Type: "actor", Requires: []string{"body"}}}
	if _, err := ctx.infer(propertyValue("physics.speed", `{"kind":"parameter","parameter":"a"}`)); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{`{"kind":"actor","actor":"rock"}`, `{"kind":"event","field":"actor"}`} {
		if _, err := ctx.infer(propertyValue("visible", target)); err == nil {
			t.Fatal("shared property captured level context")
		}
	}
	ctx.Project, ctx.FunctionID = false, ""
	wrap := func(x string) string { return `{"kind":"operation","op":"abs","args":[` + x + `]}` }
	deep := good
	for range 6 {
		deep = wrap(deep)
	}
	if _, err := ctx.infer(json.RawMessage(deep)); err != nil {
		t.Fatal("depth8 target", err)
	}
	if _, err := ctx.infer(json.RawMessage(wrap(deep))); err == nil {
		t.Fatal("depth9 target omitted from budget")
	}
	var tree func(int, *int) string
	tree = func(depth int, properties *int) string {
		if depth == 0 {
			if *properties > 0 {
				*properties--
				return good
			}
			return "1"
		}
		return `{"kind":"operation","op":"add","args":[` + tree(depth-1, properties) + `,` + tree(depth-1, properties) + `]}`
	}
	for _, count := range []int{1, 2} {
		remaining := count
		if _, err := ctx.infer(json.RawMessage(tree(5, &remaining))); (err == nil) != (count == 1) {
			t.Fatal("64/65 nodes including target", count, err)
		}
	}
}

func TestPropertiesParameterRequirementsAndTransitiveCalls(t *testing.T) {
	for _, requires := range [][]string{{}, {"unknown"}, {"body", "body"}, {"body", "render", "collider", "trigger", "controller", "extra"}} {
		s := propertyScene(t)
		s.Logic.Functions[0].Parameters[0].Requires = requires
		if err := s.validate(); err == nil {
			t.Fatal("invalid requirements accepted", requires)
		}
	}
	s := propertyScene(t)
	raw, _ := json.Marshal(s)
	for _, bad := range []string{
		strings.Replace(string(raw), `"requires":["collider"]`, `"requires":null`, 1),
		strings.Replace(string(raw), `"requires":["collider"]`, `"requires":[null]`, 1),
		strings.Replace(string(raw), `"requires":["collider"]`, `"requires":["collider"],"requires":[]`, 1),
		strings.Replace(string(raw), `"requires":["collider"]`, `"Requires":["collider"]`, 1),
		strings.Replace(string(raw), `"requires":["collider"]`, `"requires":[]`, 1),
	} {
		if _, err := parseProject([]byte(bad)); err == nil {
			t.Fatal("invalid requirement wire", bad)
		}
	}
	for _, version := range []int{3, 4} {
		s := propertyScene(t)
		s.Logic.Version = version
		s.Logic.Functions[0].Actions = []LogicAction{{Type: "return", Value: json.RawMessage(`1`)}}
		if err := s.validate(); err == nil {
			t.Fatal("requires only must require logic5")
		}
	}
	for _, kind := range []string{"number", "string", "boolean"} {
		p := LogicParameter{Type: kind, Requires: []string{"body"}}
		if p.validateRequirements(5) == nil {
			t.Fatal("scalar requirement", kind)
		}
	}
	callee := s.Logic.Functions[0]
	callee.ID = "read"
	callee.Parameters = callee.Parameters[:1]
	wrapper := cloneFunctions([]LogicFunction{callee})[0]
	wrapper.ID = "wrapper"
	wrapper.Actions = []LogicAction{{Type: "call", Function: "read", Arguments: []LogicArgument{{Parameter: "door", Value: json.RawMessage(`{"kind":"parameter","parameter":"door"}`)}}}, {Type: "return", Value: json.RawMessage(`0`)}}
	s.Logic.Functions, s.Logic.Rules = []LogicFunction{callee, wrapper}, []LogicRule{}
	if err := s.validate(); err != nil {
		t.Fatal("declared transitive capabilities", err)
	}
	s.Logic.Functions[1].Parameters[0].Requires = []string{"body"}
	if err := s.validate(); err == nil {
		t.Fatal("body alone satisfied collider requirement")
	}
	s.Logic.Functions[1].Parameters[0].Requires = nil
	s.Logic.Functions[1].Actions = []LogicAction{{Type: "if", Condition: propertyValue("has.body", `{"kind":"parameter","parameter":"door"}`), Then: callee.Actions, Else: []LogicAction{{Type: "return", Value: json.RawMessage(`0`)}}}}
	if err := s.validate(); err == nil {
		t.Fatal("presence branch silently narrowed actor signature")
	}
	for _, requires := range [][]string{{"body"}, {"collider"}, {"controller"}} {
		p := LogicParameter{Type: "actor", Requires: requires}
		typ := parameterActorType(p)
		if !typ.Capabilities["body"] || typ.Collision != (requires[0] != "body") {
			t.Fatal("body/collision implication", requires, typ)
		}
	}
}

func propertyLibrary(t *testing.T, p GameProject) []LogicFunction {
	t.Helper()
	library := cloneFunctions(p.ProjectFunctions)
	library[0].Parameters[0].RequiresCollision = nil
	library[0].Parameters[0].Requires = []string{"collider"}
	library[0].Actions = []LogicAction{{Type: "return", Value: propertyValue("physics.mass", `{"kind":"parameter","parameter":"door"}`)}}
	return library
}

func TestPropertiesVersionsPersistenceAndAtomicProjectValidation(t *testing.T) {
	p := sharedFunctionProject(t)
	before, _ := p.portable()
	p.promoteVersion()
	after, _ := p.portable()
	if !bytes.Equal(before, after) {
		t.Fatal("old project changed")
	}
	p.ProjectFunctions = propertyLibrary(t, p)
	if p.validate() == nil {
		t.Fatal("project8 validated new shared grammar")
	}
	invalid, _ := p.portable()
	if _, err := parseProject(invalid); err == nil {
		t.Fatal("project8 file promoted forbidden grammar")
	}
	p.promoteVersion()
	if p.Version != 9 || p.Levels[0].Scene.Version != 8 || p.Levels[0].Scene.Logic.Version != 4 {
		t.Fatal("shared-only promotion altered caller")
	}
	if err := p.validate(); err != nil {
		t.Fatal(err)
	}
	raw, _ := p.portable()
	loaded, err := parseProject(raw)
	if err != nil || !reflect.DeepEqual(p, loaded) {
		t.Fatal("property roundtrip", err)
	}
	copy := loaded.editable()
	copy.ProjectFunctions[0].Parameters[0].Requires[0] = "trigger"
	if loaded.ProjectFunctions[0].Parameters[0].Requires[0] != "collider" {
		t.Fatal("history shares mutable requires list")
	}
	loaded.ProjectFunctions = []LogicFunction{}
	for i := range loaded.Levels {
		loaded.Levels[i].Scene.Logic.Rules = []LogicRule{}
	}
	loaded.promoteVersion()
	if loaded.Version != 9 {
		t.Fatal("version downgraded")
	}
	empty, _ := loaded.portable()
	if !bytes.Contains(empty, []byte(`"projectFunctions":[]`)) {
		t.Fatal("required array omitted")
	}
	for _, bad := range [][]byte{bytes.Replace(empty, []byte(`,"projectFunctions":[]`), nil, 1), bytes.Replace(empty, []byte(`"projectFunctions":[]`), []byte(`"projectFunctions":null`), 1)} {
		if _, err := parseProject(bad); err == nil {
			t.Fatal("project9 library array missing")
		}
	}
	local := singleLevel(propertyScene(t))
	local.Version, local.Levels[0].Scene.Version = 8, 8
	local.promoteVersion()
	if local.Version != 9 || local.Levels[0].Scene.Version != 9 {
		t.Fatal("local property did not promote")
	}
	local.Levels[0].Scene.Logic.Version = 4
	if local.validate() == nil {
		t.Fatal("logic4 accepted property")
	}

	d := projectFunctionDesktop(t, sharedFunctionProject(t))
	original := bytes.Clone(d.document)
	library := propertyLibrary(t, d.project)
	encoded, _ := json.Marshal(library)
	op := desktopInput{Type: "logicSet", Logic: cloneLogic(d.project.Levels[0].Scene.Logic), ProjectFunctions: encoded, LevelID: d.project.ActiveLevelID, BaseProjectRevision: d.projectRevision}
	if err := d.editObject(op); err != nil {
		t.Fatal("atomic upgrade", err)
	}
	if d.project.Version != 9 || d.project.Levels[1].Scene.Version != 8 {
		t.Fatal("transaction promotion")
	}
	committed := bytes.Clone(d.document)
	loadedState, err := d.app.readProject()
	if err != nil || loadedState.Game == nil || loadedState.Game.Version != 9 {
		t.Fatal("autosave9", err)
	}
	autosaveBefore, err := os.ReadFile(filepath.Join(d.app.dir, "project.json"))
	if err != nil {
		t.Fatal(err)
	}
	next := d.project.editable()
	components := *next.Levels[1].Scene.Objects[2].Components
	components.Collider = nil
	next.Levels[1].Scene.Objects[2].Components = &components
	if err := d.commit(next, "remove collider", "test"); err == nil || !strings.Contains(err.Error(), "다른 레벨") {
		t.Fatal("invalid other-level dependency committed", err)
	}
	autosave, _ := os.ReadFile(filepath.Join(d.app.dir, "project.json"))
	if !bytes.Equal(d.document, committed) || !bytes.Equal(autosave, autosaveBefore) || len(d.undo) != 1 {
		t.Fatal("failed transaction changed document/history")
	}
	if err := d.change(d.undo[0], "undo", "undo"); err != nil || !bytes.Equal(d.document, original) {
		t.Fatal("property undo", err)
	}
	if err := d.change(d.redo[0], "redo", "redo"); err != nil || !bytes.Equal(d.document, committed) {
		t.Fatal("property redo", err)
	}
}

func TestPropertiesProviderGrammarAndValidatedSharedUpgrade(t *testing.T) {
	for _, provider := range []string{"openai", "ollama"} {
		t.Run(provider, func(t *testing.T) {
			p := sharedFunctionProject(t)
			before, _ := p.portable()
			library := propertyLibrary(t, p)
			valid := projectFunctionAIPatch(t, p.Levels[0].Scene.Logic, library)
			invalid := strings.Replace(valid, `"requires":["collider"]`, `"requires":["trigger"]`, 1)
			calls := 0
			remote := &remoteAI{client: &http.Client{Transport: expressionTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.URL.Host != "fixture.invalid" || r.Header.Get("Authorization") != "" {
					t.Fatal("unexpected live request/credential")
				}
				var request map[string]any
				if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
					t.Fatal(err)
				}
				var format map[string]any
				if provider == "openai" {
					format = request["text"].(map[string]any)["format"].(map[string]any)["schema"].(map[string]any)
				} else {
					format = request["format"].(map[string]any)
				}
				defs := format["$defs"].(map[string]any)
				for _, key := range []string{"action5", "propertyValue", "propertyNode"} {
					if defs[key] == nil {
						t.Fatal("new schema missing", key)
					}
				}
				for _, key := range []string{"functionValue", "functionNode", "action3", "action4"} {
					encoded, _ := json.Marshal(defs[key])
					if bytes.Contains(encoded, []byte(`"property"`)) || bytes.Contains(encoded, []byte("propertyValue")) || bytes.Contains(encoded, []byte("propertyNode")) {
						t.Fatal("old grammar expanded", key)
					}
				}
				response := valid
				if provider == "ollama" && calls == 1 {
					response = invalid
				}
				return projectFunctionAIResponse(t, provider, response), nil
			})}}
			plan, err := remote.plan(context.Background(), Settings{Provider: provider, Model: "fixture", Endpoint: "https://fixture.invalid"}, "", PlanRequest{Prompt: "공용 함수에서 현재 물리 질량을 읽어 줘", Scene: mustProjectView(t, p, p.ActiveLevelID), ProjectFunctions: p.ProjectFunctions, ProjectFunctionUsage: mustProjectFunctionUsage(t, p), Project: &p})
			wantCalls := 1
			if provider == "ollama" {
				wantCalls = 2
			}
			if err != nil || calls != wantCalls || plan.ProjectFunctions == nil || plan.Scene.Version != 8 || plan.Scene.Logic.Version != 4 {
				t.Fatal("shared upgrade/provider retry", calls, err)
			}
			d := projectFunctionDesktop(t, p.editable())
			d.finish(taskResult{kind: "plan", version: d.version, raw: projectFunctionAIJSON(t, plan.Scene), projectFunctions: plan.ProjectFunctions, message: plan.Summary})
			if d.project.Version != 9 || d.project.Levels[0].Scene.Version != 8 {
				t.Fatal("AI transaction failed to promote only project")
			}
			after, _ := p.portable()
			if !bytes.Equal(before, after) {
				t.Fatal("AI altered original project")
			}
		})
	}
}
