package studioapp

import (
	"encoding/json"
	"reflect"
	"testing"
)

func stateMachineFixtureProject() GameProject {
	project := authoringProject()
	project.Version = 13
	project.Levels[0].Scene.Version = 12
	boolAction := func(id string) LogicAction {
		return LogicAction{Type: "set", Variable: "level:" + id, Value: json.RawMessage("{\"kind\":\"literal\",\"value\":true}")}
	}
	project.Levels[0].Scene.Logic = &GameplayLogic{
		Version: 9, Signals: []LogicSignal{}, Functions: []LogicFunction{},
		Variables: []LogicVariable{
			{ID: "state", Name: "Door state", Scope: "level", Type: "string", Initial: json.RawMessage("\"closed\""), Options: []string{"closed", "open", "done"}},
			{ID: "allowed", Name: "Transition allowed", Scope: "level", Type: "boolean", Initial: json.RawMessage("true")},
			{ID: "rootEntered", Name: "Root entered", Scope: "level", Type: "boolean", Initial: json.RawMessage("false")},
			{ID: "closedEntered", Name: "Closed entered", Scope: "level", Type: "boolean", Initial: json.RawMessage("false")},
			{ID: "closedExited", Name: "Closed exited", Scope: "level", Type: "boolean", Initial: json.RawMessage("false")},
			{ID: "openEntered", Name: "Open entered", Scope: "level", Type: "boolean", Initial: json.RawMessage("false")},
			{ID: "doneEntered", Name: "Done entered", Scope: "level", Type: "boolean", Initial: json.RawMessage("false")},
			{ID: "transitionRan", Name: "Transition ran", Scope: "level", Type: "boolean", Initial: json.RawMessage("false")},
			{ID: "lowerPriorityRan", Name: "Lower priority ran", Scope: "level", Type: "boolean", Initial: json.RawMessage("false")},
		},
		StateMachines: []LogicStateMachine{{
			ID: "door", Name: "Door", Variable: "level:state", Initial: "closed",
			States: []LogicState{
				{ID: "door", Name: "Door composite", OnEnter: []LogicAction{boolAction("rootEntered")}, OnExit: []LogicAction{}},
				{ID: "closed", Name: "Closed", Parent: "door", OnEnter: []LogicAction{boolAction("closedEntered")}, OnExit: []LogicAction{boolAction("closedExited")}},
				{ID: "open", Name: "Open", Parent: "door", OnEnter: []LogicAction{boolAction("openEntered")}, OnExit: []LogicAction{}},
				{ID: "done", Name: "Done", Parent: "door", OnEnter: []LogicAction{boolAction("doneEntered")}, OnExit: []LogicAction{}},
			},
			Transitions: []LogicStateTransition{
				{ID: "open", Name: "Open door", From: "door", To: "open", Priority: 200, Event: LogicEvent{Type: "start"}, Conditions: []LogicCondition{{Variable: "level:allowed", Op: "eq", Value: json.RawMessage("{\"kind\":\"literal\",\"value\":true}")}}, Actions: []LogicAction{boolAction("transitionRan")}},
				{ID: "done", Name: "Finish from closed", From: "closed", To: "done", Priority: 100, Event: LogicEvent{Type: "start"}, Conditions: []LogicCondition{}, Actions: []LogicAction{boolAction("lowerPriorityRan")}},
			},
		}},
		Rules: []LogicRule{},
	}
	return project
}

func TestLogicStateMachineRulesPreserveHierarchyAndPriority(t *testing.T) {
	project := stateMachineFixtureProject()
	logic := project.Levels[0].Scene.Logic
	variables := make(map[string]LogicVariable, len(logic.Variables))
	for _, variable := range logic.Variables {
		variables[variable.key()] = variable
	}
	rules, err := compileStateMachineRules(logic.StateMachines, variables)
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 5 {
		t.Fatalf("expected one initial rule and four leaf-expanded transition rules, got %d", len(rules))
	}
	if rules[0].Event.Type != "start" || len(rules[0].Actions) != 2 {
		t.Fatalf("initial path did not enter the composite and leaf: %#v", rules[0])
	}
	if rules[1].ID != stateMachineRuleID("door", "open", "closed") {
		t.Fatalf("highest priority transition was not emitted first: %s", rules[1].ID)
	}
	if rules[0].Name != "Door · Closed" || rules[1].Name != "Door · Open door" {
		t.Fatalf("compiled rules must retain the authored state/transition names for debugging: %q / %q", rules[0].Name, rules[1].Name)
	}
	want := []string{"set", "set", "set", "set"}
	got := make([]string, len(rules[1].Actions))
	for i, action := range rules[1].Actions {
		got[i] = action.Type
	}
	if !reflect.DeepEqual(got, want) || rules[1].Actions[0].Variable != "level:closedExited" ||
		rules[1].Actions[2].Variable != "level:state" || rules[1].Actions[3].Variable != "level:openEntered" {
		t.Fatalf("hierarchical transition order is wrong: %#v", rules[1].Actions)
	}
}

func TestLogicStateMachinesRejectInvalidGraphsAndVariableBindings(t *testing.T) {
	tests := map[string]func(*GameProject){
		"parent cycle": func(project *GameProject) {
			project.Levels[0].Scene.Logic.StateMachines[0].States[0].Parent = "closed"
		},
		"unknown parent": func(project *GameProject) {
			project.Levels[0].Scene.Logic.StateMachines[0].States[1].Parent = "missing"
		},
		"composite target": func(project *GameProject) {
			project.Levels[0].Scene.Logic.StateMachines[0].Transitions[0].To = "door"
		},
		"wrong initial": func(project *GameProject) {
			project.Levels[0].Scene.Logic.StateMachines[0].Initial = "open"
		},
		"wrong options": func(project *GameProject) {
			project.Levels[0].Scene.Logic.Variables[0].Options = []string{"closed", "open"}
		},
		"duplicate binding": func(project *GameProject) {
			project.Levels[0].Scene.Logic.StateMachines = append(project.Levels[0].Scene.Logic.StateMachines, project.Levels[0].Scene.Logic.StateMachines[0])
		},
		"overlapping rule budget": func(project *GameProject) {
			for len(project.Levels[0].Scene.Logic.Rules) < 124 {
				n := len(project.Levels[0].Scene.Logic.Rules)
				id := "rule_" + string(rune('a'+n%26)) + string(rune('A'+n/26))
				project.Levels[0].Scene.Logic.Rules = append(project.Levels[0].Scene.Logic.Rules, LogicRule{ID: id, Name: id, Event: LogicEvent{Type: "start"}, Conditions: []LogicCondition{}, Actions: []LogicAction{{Type: "message", Text: json.RawMessage("{\"kind\":\"literal\",\"value\":\"ok\"}")}}})
			}
		},
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			project := stateMachineFixtureProject()
			mutate(&project)
			if err := project.validate(); err == nil {
				t.Fatal("invalid state machine was accepted")
			}
		})
	}
}

func TestVersionNineStateMachineRunsThroughCompiledGoja(t *testing.T) {
	project := stateMachineFixtureProject()
	raw := contentProjectBytes(t, project)
	compiled, err := compileSavegameRuntime(raw, "a")
	if err != nil {
		t.Fatal("compile state machine project:", err)
	}
	if compiled.Compiled.Scene.Logic != nil && len(compiled.Compiled.Scene.Logic.StateMachines) != 0 {
		t.Fatal("runtime scene retained authoring state machines")
	}
	var runtimeBehavior map[string]any
	if err := json.Unmarshal(compiled.Compiled.Behavior, &runtimeBehavior); err != nil {
		t.Fatal(err)
	}
	compiledLogic := runtimeBehavior["logic"].(map[string]any)
	if compiledLogic["version"] != float64(7) || compiledLogic["stateMachines"] != nil {
		t.Fatalf("runtime logic did not lower state machines to internal rules: %#v", compiledLogic)
	}
	scene, err := json.Marshal(compiled.Compiled.Scene)
	if err != nil {
		t.Fatal(err)
	}
	visit, err := seedRuntimeVisit(scene, json.RawMessage("[]"), "state_machine_goja", "a", compiled.Compiled)
	if err != nil {
		t.Fatal("seed state machine visit:", err)
	}
	input, err := json.Marshal(fields{"scene": compiled.Compiled.Scene, "behavior": compiled.Compiled.Behavior, "prototypes": compiled.Compiled.Prototypes, "config": visit.config})
	if err != nil {
		t.Fatal(err)
	}
	vm := savegameWorldVM(t, string(input), true)
	savegameWorldRun(t, vm, "world.start()")
	got := savegameWorldRun(t, vm, "JSON.stringify(world.snapshot().logic.variables)").String()
	var values map[string]any
	if err := json.Unmarshal([]byte(got), &values); err != nil {
		t.Fatal("decode state machine variables:", err)
	}
	for key, want := range map[string]any{
		"level:state": "open", "level:rootEntered": true, "level:closedEntered": true,
		"level:closedExited": true, "level:openEntered": true, "level:doneEntered": false,
		"level:transitionRan": true, "level:lowerPriorityRan": false,
	} {
		if values[key] != want {
			t.Fatalf("%s = %#v, want %#v (all values: %s)", key, values[key], want, got)
		}
	}
}

func TestVersionNineRaycastRunsThroughCompiledGoja(t *testing.T) {
	project := authoringProject()
	project.Version = 13
	scene := &project.Levels[0].Scene
	scene.Version = 12
	scene.Rules = &Rules{Mode: "custom", Seconds: 60}
	collider := func(group, mask float64) *Components {
		return &Components{Collider: &ColliderComponent{
			Kind: "static", Shape: "box", Mass: 1, Friction: .5, Bounce: 0,
			Size: Vector3{1, 1, 1}, Offset: Vector3{0, 0, 0},
			CollisionGroup: &group, CollisionMask: &mask,
		}}
	}
	scene.Objects = []Object{
		{ID: "source", Name: "Source", Type: "entity", X: -5, Y: 3, Scale: 1, Components: collider(2, 4)},
		{ID: "excluded", Name: "Excluded", Type: "entity", X: -1, Y: 3, Scale: 1, Components: collider(8, 2)},
		{ID: "allowed", Name: "Allowed", Type: "entity", X: 2, Y: 3, Scale: 1, Components: collider(4, 2)},
		{ID: "farther", Name: "Farther", Type: "entity", X: 5, Y: 3, Scale: 1, Components: collider(4, 2)},
	}
	scene.Logic = &GameplayLogic{
		Version: 9, Signals: []LogicSignal{}, Functions: []LogicFunction{}, StateMachines: []LogicStateMachine{},
		Variables: []LogicVariable{{ID: "hit", Name: "Hit", Scope: "level", Type: "actor", Initial: json.RawMessage(`null`)}},
		Rules: []LogicRule{{ID: "scan", Name: "Scan", Event: LogicEvent{Type: "start"}, Conditions: []LogicCondition{}, Actions: []LogicAction{{
			Type: "set", Variable: "level:hit", Value: json.RawMessage(`{"kind":"operation","op":"raycast","args":[{"kind":"actor","actor":"source"},1,0,0,12]}`),
		}}}},
	}
	raw := contentProjectBytes(t, project)
	compiled, err := compileSavegameRuntime(raw, "a")
	if err != nil {
		t.Fatal("compile raycast project:", err)
	}
	sceneJSON, err := json.Marshal(compiled.Compiled.Scene)
	if err != nil {
		t.Fatal(err)
	}
	visit, err := seedRuntimeVisit(sceneJSON, json.RawMessage("[]"), "raycast_goja", "a", compiled.Compiled)
	if err != nil {
		t.Fatal("seed raycast visit:", err)
	}
	input, err := json.Marshal(fields{"scene": compiled.Compiled.Scene, "behavior": compiled.Compiled.Behavior, "prototypes": compiled.Compiled.Prototypes, "config": visit.config})
	if err != nil {
		t.Fatal(err)
	}
	vm := savegameWorldVM(t, string(input), true)
	defer savegameWorldRun(t, vm, "world.dispose()")
	encoded := savegameWorldRun(t, vm, `JSON.stringify(world.snapshot().logic.variables["level:hit"])`).String()
	var hit map[string]any
	if err := json.Unmarshal([]byte(encoded), &hit); err != nil {
		t.Fatal("decode raycast result:", err)
	}
	if hit["actorId"] != "allowed" {
		t.Fatalf("raycast selected %#v, want closest allowed actor", hit)
	}
}

func TestVersionTenShapeOverlapRunsThroughCompiledGoja(t *testing.T) {
	project := authoringProject()
	project.Version = 13
	scene := &project.Levels[0].Scene
	scene.Version = 12
	scene.Rules = &Rules{Mode: "custom", Seconds: 60}
	collider := func(group, mask float64, shape ...string) *Components {
		shapeName := "box"
		if len(shape) > 0 {
			shapeName = shape[0]
		}
		return &Components{Collider: &ColliderComponent{
			Kind: "static", Shape: shapeName, Mass: 1, Friction: .5, Bounce: 0,
			Size: Vector3{1, 1, 1}, Offset: Vector3{}, CollisionGroup: &group, CollisionMask: &mask,
		}}
	}
	meshCollider := func() *Components {
		return &Components{Collider: &ColliderComponent{
			Kind: "static", Shape: "mesh", Mass: 1, Friction: .5, Bounce: 0, Size: Vector3{1, 1, 1}, Offset: Vector3{},
		}}
	}
	horizontalMesh := &Mesh{Name: "Horizontal", Vertices: []float64{-1, 0, -1, 1, 0, -1, 1, 0, 1, -1, 0, 1}, Indices: []int{0, 2, 1, 0, 3, 2}}
	verticalMesh := &Mesh{Name: "Vertical", Vertices: []float64{0, -1, -1, 0, 1, -1, 0, 1, 1, 0, -1, 1}, Indices: []int{0, 2, 1, 0, 3, 2}}
	scene.Objects = []Object{
		{ID: "first", Name: "First", Type: "entity", X: 0, Y: 3, Scale: 1, Components: collider(2, 4)},
		{ID: "touching", Name: "Touching", Type: "entity", X: .75, Y: 3, Scale: 1, Components: collider(4, 2, "sphere")},
		{ID: "separate", Name: "Separate", Type: "entity", X: 4, Y: 3, Scale: 1, Components: collider(4, 2)},
		{ID: "filtered", Name: "Filtered", Type: "entity", X: 0, Y: 3, Scale: 1, Components: collider(8, 2)},
		{ID: "mesh-horizontal", Name: "Horizontal surface", Type: "entity", X: 8, Y: 3, Scale: 1, Model: horizontalMesh, Components: meshCollider()},
		{ID: "mesh-vertical", Name: "Vertical surface", Type: "entity", X: 8, Y: 3, Scale: 1, Model: verticalMesh, Components: meshCollider()},
	}
	query := func(first, second string) json.RawMessage {
		value, err := json.Marshal(fields{"kind": "operation", "op": "overlaps", "args": []any{
			fields{"kind": "actor", "actor": first}, fields{"kind": "actor", "actor": second},
		}})
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	scene.Logic = &GameplayLogic{
		Version: 10, Signals: []LogicSignal{}, Functions: []LogicFunction{}, StateMachines: []LogicStateMachine{},
		Variables: []LogicVariable{
			{ID: "touching", Name: "Touching", Scope: "level", Type: "boolean", Initial: json.RawMessage(`false`)},
			{ID: "separate", Name: "Separate", Scope: "level", Type: "boolean", Initial: json.RawMessage(`true`)},
			{ID: "filtered", Name: "Filtered", Scope: "level", Type: "boolean", Initial: json.RawMessage(`true`)},
			{ID: "self", Name: "Self", Scope: "level", Type: "boolean", Initial: json.RawMessage(`false`)},
			{ID: "mesh", Name: "Mesh surfaces intersect", Scope: "level", Type: "boolean", Initial: json.RawMessage(`false`)},
		},
		Rules: []LogicRule{{ID: "query", Name: "Query", Event: LogicEvent{Type: "start"}, Conditions: []LogicCondition{}, Actions: []LogicAction{
			{Type: "set", Variable: "level:touching", Value: query("first", "touching")},
			{Type: "set", Variable: "level:separate", Value: query("first", "separate")},
			{Type: "set", Variable: "level:filtered", Value: query("first", "filtered")},
			{Type: "set", Variable: "level:self", Value: query("first", "first")},
			{Type: "set", Variable: "level:mesh", Value: query("mesh-horizontal", "mesh-vertical")},
		}, Once: false}},
	}
	raw := contentProjectBytes(t, project)
	compiled, err := compileSavegameRuntime(raw, "a")
	if err != nil {
		t.Fatal("compile shape overlap project:", err)
	}
	sceneJSON, err := json.Marshal(compiled.Compiled.Scene)
	if err != nil {
		t.Fatal(err)
	}
	visit, err := seedRuntimeVisit(sceneJSON, json.RawMessage("[]"), "overlap_goja", "a", compiled.Compiled)
	if err != nil {
		t.Fatal("seed overlap visit:", err)
	}
	input, err := json.Marshal(fields{"scene": compiled.Compiled.Scene, "behavior": compiled.Compiled.Behavior, "prototypes": compiled.Compiled.Prototypes, "config": visit.config})
	if err != nil {
		t.Fatal(err)
	}
	vm := savegameWorldVM(t, string(input), true)
	defer savegameWorldRun(t, vm, "world.dispose()")
	encoded := savegameWorldRun(t, vm, `JSON.stringify(world.snapshot().logic.variables)`).String()
	var values map[string]any
	if err := json.Unmarshal([]byte(encoded), &values); err != nil {
		t.Fatal("decode overlap results:", err)
	}
	for key, want := range map[string]bool{"level:touching": true, "level:separate": false, "level:filtered": false, "level:self": true, "level:mesh": true} {
		if values[key] != want {
			t.Errorf("overlaps result %s = %v, want %v", key, values[key], want)
		}
	}
}
