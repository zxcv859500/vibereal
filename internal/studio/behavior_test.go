package studioapp

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"vibereal.studio/editor/internal/enginewire"
)

func behaviorScene(t *testing.T) Scene {
	t.Helper()
	raw := `{"version":5,"name":"열쇠와 문","theme":"grove","goal":0,"speed":4,"rules":{"mode":"custom","seconds":60},"objects":[{"id":"player","type":"entity","name":"탐험가","x":0,"y":0,"z":3,"scale":1,"components":{"render":{"shape":"player"},"controller":{"speed":4,"jump":7.35}}},{"id":"key","type":"entity","name":"열쇠","x":0,"y":0,"z":1,"scale":1,"components":{"render":{"shape":"sphere"},"trigger":{"shape":"box","size":[2,2,2],"offset":[0,1,0]}}},{"id":"door","type":"entity","name":"문","x":0,"y":0,"z":-1,"scale":1,"components":{"render":{"shape":"box"},"collider":{"kind":"static","shape":"box","mass":1,"friction":0.5,"bounce":0,"size":[2,3,0.5],"offset":[0,1.5,0]}}}],"logic":{"version":1,"variables":[{"id":"has-key","name":"열쇠 있음","scope":"game","type":"boolean","initial":false},{"id":"state","name":"문 상태","scope":"entity","owner":"door","type":"string","initial":"closed","options":["closed","open"]}],"rules":[{"id":"pickup","name":"열쇠 획득","event":{"type":"enter","source":"key"},"conditions":[],"actions":[{"type":"set","variable":"game:has-key","value":true},{"type":"visible","target":"key","enabled":false}],"once":true},{"id":"open","name":"문 열기","event":{"type":"change","variable":"game:has-key"},"conditions":[{"variable":"game:has-key","op":"eq","value":true}],"actions":[{"type":"set","variable":"entity:door:state","value":"open"},{"type":"collision","target":"door","enabled":false},{"type":"rotate","target":"door","value":[0,90,0]}],"once":false}]}}`
	var s Scene
	if err := json.Unmarshal([]byte(raw), &s); err != nil {
		t.Fatal(err)
	}
	return s
}
func TestBehaviorDataRoundTripAndVersion(t *testing.T) {
	s := behaviorScene(t)
	if err := s.validate(); err != nil {
		t.Fatal(err)
	}
	s.Version = 1
	p := singleLevel(s)
	p.promoteVersion()
	if p.Version != 5 {
		t.Fatal("behavior failed to promote format")
	}
	raw, err := p.portable()
	if err != nil {
		t.Fatal(err)
	}
	restored, err := parseProject(raw)
	if err != nil {
		t.Fatal(err)
	}
	if restored.Levels[0].Scene.Logic.Rules[1].Actions[2].Type != "rotate" {
		t.Fatal("actions lost")
	}
	s.Objects = s.Objects[:1]
	s.Logic = nil
	if err := s.validate(); err != nil {
		t.Fatalf("one controller custom scene: %v", err)
	}
}
func TestBehaviorRejectsInvalidRulesAndComponents(t *testing.T) {
	tests := map[string]func(*Scene){
		"missing source":      func(s *Scene) { s.Logic.Rules[0].Event.Source = "missing" },
		"missing trigger":     func(s *Scene) { s.Logic.Rules[0].Event.Source = "door" },
		"wrong variable type": func(s *Scene) { s.Logic.Rules[0].Actions[0].Value = json.RawMessage(`42`) },
		"unknown state":       func(s *Scene) { s.Logic.Rules[1].Actions[0].Value = json.RawMessage(`"broken"`) },
		"unknown target":      func(s *Scene) { s.Logic.Rules[1].Actions[1].Target = json.RawMessage(`"missing"`) },
		"ordered boolean":     func(s *Scene) { s.Logic.Rules[1].Conditions[0].Op = "lt" },
		"timer budget":        func(s *Scene) { s.Logic.Rules[0].Event = LogicEvent{Type: "timer", Seconds: .001} },
		"controller conflict": func(s *Scene) { s.Objects[1].Components.Controller = &ControllerComponent{Speed: 4, Jump: 7} },
		"nonentity component": func(s *Scene) { s.Objects[1].Type = "rock" },
		"bad collider":        func(s *Scene) { s.Objects[2].Components.Collider.Size[0] = 0 },
		"static controller": func(s *Scene) {
			s.Objects[2].Components.Controller = &ControllerComponent{Speed: 4, Jump: 7}
			s.Objects[0].Components.Controller = nil
		},
	}
	for name, edit := range tests {
		t.Run(name, func(t *testing.T) {
			s := behaviorScene(t)
			edit(&s)
			if s.validate() == nil {
				t.Fatal("invalid behavior accepted")
			}
		})
	}
}
func TestBehaviorStrictJSONAndSourcePreservation(t *testing.T) {
	raw, _ := json.Marshal(behaviorScene(t))
	for _, bad := range []string{
		strings.Replace(string(raw), `"logic":{`, `"logic":{"unknown":true,`, 1),
		strings.Replace(string(raw), `"shape":"box"`, `"shape":"box","uv":[]`, 1),
		strings.Replace(string(raw), `"version":1,"variables"`, `"version":1,"version":2,"variables"`, 1),
		strings.Replace(string(raw), `"size":[2,2,2]`, `"size":[null,2,2]`, 1),
		strings.Replace(string(raw), `"initial":false`, `"initial":null`, 1),
		strings.Replace(string(raw), `"type":"set"`, `"type":"set","target":"door"`, 1),
		strings.Replace(string(raw), `"source":"key"`, `"source":"key","seconds":1`, 1),
	} {
		if _, err := parseProject(json.RawMessage(bad)); err == nil {
			t.Fatalf("invalid field accepted: %s", bad)
		}
	}
}

func TestColliderCollisionFiltersAreOptionalSignedIntegers(t *testing.T) {
	base := `{"kind":"static","shape":"box","mass":1,"friction":0.5,"bounce":0,"size":[1,1,1],"offset":[0,0.5,0]}`
	for _, test := range []struct {
		name  string
		json  string
		valid bool
	}{
		{name: "legacy without filters", json: base, valid: true},
		{name: "zero group and signed mask", json: strings.Replace(base, `"bounce":0`, `"bounce":0,"collisionGroup":0,"collisionMask":-2147483648`, 1), valid: true},
		{name: "fractional", json: strings.Replace(base, `"bounce":0`, `"bounce":0,"collisionGroup":1.5`, 1)},
		{name: "above int32", json: strings.Replace(base, `"bounce":0`, `"bounce":0,"collisionMask":2147483648`, 1)},
		{name: "below int32", json: strings.Replace(base, `"bounce":0`, `"bounce":0,"collisionGroup":-2147483649`, 1)},
	} {
		t.Run(test.name, func(t *testing.T) {
			var collider ColliderComponent
			if err := json.Unmarshal([]byte(test.json), &collider); err != nil {
				t.Fatalf("decode filter values: %v", err)
			}
			o := Object{ID: "body", Type: "entity", Components: &Components{Collider: &collider}}
			err := o.validateComponents(nil, 17)
			if (err == nil) != test.valid {
				t.Fatalf("validation result=%v; want valid=%v", err, test.valid)
			}
			if test.name == "legacy without filters" && (collider.CollisionGroup != nil || collider.CollisionMask != nil) {
				t.Fatal("legacy collider acquired explicit filters")
			}
		})
	}
}

func TestHingeComponentVersionReferencesAndDynamicEndpoint(t *testing.T) {
	base := func(id, kind string) Object {
		return Object{ID: id, Name: id, Type: "entity", Scale: 1, Components: &Components{Collider: &ColliderComponent{
			Kind: kind, Shape: "box", Mass: 1, Friction: .5, Size: Vector3{1, 1, 1}, Offset: Vector3{},
		}}}
	}
	owner := base("door", "dynamic")
	owner.Components.Hinge = &HingeComponent{ConnectedTo: "frame", Anchor: Vector3{.5, 0, 0}, ConnectedAnchor: Vector3{-.5, 0, 0},
		Axis: Vector3{0, 1, 0}, ConnectedAxis: Vector3{0, 1, 0}, LowerLimit: -35, UpperLimit: 80, MaxForce: 2000}
	frame := base("frame", "static")
	scene := Scene{Objects: []Object{owner, frame}, authoring: &AuthoringContext{ProjectVersion: gameProjectHingeVersion - 1}}
	if err := scene.validateLogicWithLimits(128, 32); err == nil || !strings.Contains(err.Error(), "형식 37") {
		t.Fatalf("format 36 accepted a hinge: %v", err)
	}
	scene.authoring.ProjectVersion = gameProjectHingeVersion
	if err := scene.validateLogicWithLimits(128, 32); err != nil {
		t.Fatalf("valid dynamic-to-static hinge rejected: %v", err)
	}

	for name, mutate := range map[string]func(*Scene){
		"missing target":    func(value *Scene) { value.Objects[0].Components.Hinge.ConnectedTo = "absent" },
		"same actor":        func(value *Scene) { value.Objects[0].Components.Hinge.ConnectedTo = "door" },
		"two fixed bodies":  func(value *Scene) { value.Objects[0].Components.Collider.Kind = "static" },
		"controlled target": func(value *Scene) { value.Objects[1].Components.Controller = &ControllerComponent{Speed: 4, Jump: 7} },
		"zero axis":         func(value *Scene) { value.Objects[0].Components.Hinge.Axis = Vector3{} },
		"reversed limits":   func(value *Scene) { value.Objects[0].Components.Hinge.LowerLimit = 81 },
		"force over limit":  func(value *Scene) { value.Objects[0].Components.Hinge.MaxForce = 1000001 },
	} {
		t.Run(name, func(t *testing.T) {
			candidate := Scene{Objects: []Object{owner, frame}, authoring: &AuthoringContext{ProjectVersion: gameProjectHingeVersion}}
			candidate.Objects = []Object{candidate.Objects[0], candidate.Objects[1]}
			candidate.Objects[0].Components = cloneComponents(owner.Components)
			candidate.Objects[1].Components = cloneComponents(frame.Components)
			mutate(&candidate)
			if err := candidate.validateLogicWithLimits(128, 32); err == nil {
				t.Fatal("invalid hinge source accepted")
			}
		})
	}
}

func TestHingeProjectPromotionAndDeploymentPreserveRuntimeJoint(t *testing.T) {
	project, err := parseProject(projectBundleFixture(t))
	if err != nil {
		t.Fatal("parse hinge project fixture:", err)
	}
	owner := Object{ID: "door", Name: "door", Type: "entity", X: 2, Y: 2, Scale: 1, Components: &Components{
		Collider: &ColliderComponent{Kind: "dynamic", Shape: "box", Mass: 1, Friction: .5, Size: Vector3{1, 1, 1}},
		Hinge:    &HingeComponent{ConnectedTo: "frame", Anchor: Vector3{-.5, 0, 0}, ConnectedAnchor: Vector3{.5, 0, 0}, Axis: Vector3{0, 1, 0}, ConnectedAxis: Vector3{0, 1, 0}, LowerLimit: -20, UpperLimit: 20, MaxForce: 1000},
	}}
	frame := Object{ID: "frame", Name: "frame", Type: "entity", X: 1, Y: 2, Scale: 1, Components: &Components{Collider: &ColliderComponent{Kind: "static", Shape: "box", Mass: 1, Friction: .5, Size: Vector3{1, 1, 1}}}}
	project.Levels[0].Scene.Objects = append(project.Levels[0].Scene.Objects, owner, frame)
	project.Version = gameProjectNavigationVersion
	project.promoteVersion()
	if project.Version != gameProjectHingeVersion {
		t.Fatalf("project promotion = %d, want hinge format %d", project.Version, gameProjectHingeVersion)
	}
	if err := project.validate(); err != nil {
		t.Fatal("validate hinge project:", err)
	}
	deployed, err := project.nativeDeploymentProject()
	if err != nil {
		t.Fatal("compile hinge deployment:", err)
	}
	if deployed.Version != gameProjectHingeVersion || !projectHasHinges(deployed) {
		t.Fatalf("deployment dropped joint semantics: version=%d hasHinges=%t", deployed.Version, projectHasHinges(deployed))
	}
	sceneRaw, err := json.Marshal(project.Levels[0].Scene)
	if err != nil {
		t.Fatal("marshal hinge runtime scene:", err)
	}
	visit, err := seedRuntimeVisit(sceneRaw, json.RawMessage(`[]`), "hinge-runtime", "a", &compiledRuntimeLevel{ProjectVersion: project.Version})
	if err != nil {
		t.Fatal("prepare hinge lifecycle context:", err)
	}
	var config map[string]any
	if err := json.Unmarshal(visit.config, &config); err != nil || config["projectVersion"] != float64(gameProjectHingeVersion) {
		t.Fatalf("runtime context lost authoring project version: config=%v err=%v", config, err)
	}
}

func TestHingePrefabMembersAreRejectedUntilReferencesCanBeRemapped(t *testing.T) {
	object := Object{ID: "door", Name: "Door", Type: "entity", Scale: 1, Components: &Components{
		Collider: &ColliderComponent{Kind: "dynamic", Shape: "box", Mass: 1, Friction: .5, Size: Vector3{1, 1, 1}, Offset: Vector3{0, .5, 0}},
		Hinge:    &HingeComponent{ConnectedTo: "frame", Axis: Vector3{0, 1, 0}, ConnectedAxis: Vector3{0, 1, 0}, MaxForce: 500},
	}}
	err := validatePrefabObject(object, assetCatalog{byID: map[string]*Asset{}}, &AuthoringContext{ProjectVersion: gameProjectHingeVersion})
	if err == nil || !strings.Contains(err.Error(), "프리팹 멤버 참조") {
		t.Fatalf("hinge prefab member was not rejected with the supported-scope explanation: %v", err)
	}
}

func TestBehaviorGameDefinitionsAndRuntimeState(t *testing.T) {
	s := behaviorScene(t)
	p := singleLevel(s)
	other := behaviorScene(t)
	p.Levels = append(p.Levels, Level{ID: "other", Scene: other})
	if err := p.validate(); err != nil {
		t.Fatal(err)
	}
	p.Levels[1].Scene.Logic.Variables[0].Initial = json.RawMessage(`true`)
	if p.validate() == nil {
		t.Fatal("conflicting shared variable accepted")
	}
	var state BehaviorState
	if err := json.Unmarshal([]byte(`{"variables":{"game:has-key":true,"entity:door:state":"open"},"once":["pickup"],"visible":{"key":false},"collision":{"door":false},"transforms":{"door":{"rotation":[0,90,0]}}}`), &state); err != nil {
		t.Fatal(err)
	}
	if err := state.validate(s); err != nil {
		t.Fatal(err)
	}
	state.Once = append(state.Once, "open")
	if state.validate(s) == nil {
		t.Fatal("non-once rule consumed")
	}
	d := &desktop{}
	d.receiveInput(desktopInput{Keys: []string{"KeyE"}})
	d.receiveInput(desktopInput{Keys: []string{}})
	if d.held.Interact != 1 {
		t.Fatal("short E press lost before engine state delivery")
	}
	d.receiveInput(desktopInput{Keys: []string{"KeyE"}, Paused: true})
	if d.held.Interact != 1 {
		t.Fatal("paused E press replayed")
	}
}

func TestPointerInteractionCounterIsDeliveredOnceAndNotReplayedAcrossPause(t *testing.T) {
	d := &desktop{app: &studio{}}
	firstClick := int64(1)
	d.receiveInput(desktopInput{Interact: &firstClick})
	if d.held.Interact != 1 {
		t.Fatal("pointer interaction pulse was not retained")
	}
	d.receiveInput(desktopInput{Interact: &firstClick})
	if d.held.Interact != 1 {
		t.Fatal("pointer interaction counter replayed a prior click")
	}
	pausedClick := int64(2)
	d.receiveInput(desktopInput{Interact: &pausedClick, Paused: true})
	if d.held.Interact != 1 || d.lastPointerInteract != 2 {
		t.Fatal("paused pointer interaction was replayed after unpausing")
	}
	resumedClick := int64(3)
	d.receiveInput(desktopInput{Interact: &resumedClick})
	if d.held.Interact != 2 {
		t.Fatal("resumed pointer interaction pulse was not retained exactly once")
	}

	d.lastPointerInteract = 3
	regressed := int64(2)
	if err := d.handle(desktopInput{Type: "input", Interact: &regressed}); err == nil {
		t.Fatal("regressed pointer interaction counter accepted")
	}
}

func TestDebuggerCommandsAreValidatedAndRetainedBeforePlay(t *testing.T) {
	d := &desktop{app: &studio{}, scene: json.RawMessage(`{}`)}
	breakpoint := "world/rule/openDoor#action:0"
	if err := d.handle(desktopInput{Type: "input", Debugger: &enginewire.DebuggerCommand{Sequence: 1, Command: "breakpoints", Breakpoints: []string{breakpoint}}}); err != nil {
		t.Fatal(err)
	}
	if d.debuggerCommandSequence != 1 || len(d.debuggerStart.Breakpoints) != 1 || d.debuggerStart.Breakpoints[0] != breakpoint || d.held.Debugger == nil {
		t.Fatal("breakpoints were not retained for the next play start")
	}
	if err := d.handle(desktopInput{Type: "input", Debugger: &enginewire.DebuggerCommand{Sequence: 1, Command: "pause", Breakpoints: []string{breakpoint}}}); err == nil {
		t.Fatal("replayed debugger command sequence accepted")
	}
	if err := d.handle(desktopInput{Type: "input", Debugger: &enginewire.DebuggerCommand{Sequence: 2, Command: "pause", Breakpoints: []string{breakpoint}}}); err != nil || !d.debuggerStart.Paused {
		t.Fatal("pause command not retained", err)
	}
	if err := d.handle(desktopInput{Type: "input", Debugger: &enginewire.DebuggerCommand{Sequence: 3, Command: "resume", Breakpoints: []string{breakpoint}}}); err != nil || d.debuggerStart.Paused {
		t.Fatal("resume command not retained", err)
	}
	if err := d.handle(desktopInput{Type: "input", Debugger: &enginewire.DebuggerCommand{Sequence: 4, Command: "step", Breakpoints: []string{"bad key"}}}); err == nil {
		t.Fatal("invalid breakpoint accepted")
	}
	if d.debuggerCommandSequence != 3 {
		t.Fatal("invalid debugger command advanced the accepted sequence")
	}
}

func TestBehaviorBoundaryRegressions(t *testing.T) {
	s := behaviorScene(t)
	raw, _ := json.Marshal(s)
	if _, err := parseProject(json.RawMessage(strings.Replace(string(raw), `"version":5`, `"version":3`, 1))); err == nil {
		t.Fatal("invalid single-scene format 3 was silently promoted to 5")
	}
	for _, field := range []string{"visible", "collision"} {
		value := `{"variables":{},"once":[],"visible":{},"collision":{},"transforms":{}}`
		value = strings.Replace(value, `"`+field+`":{}`, `"`+field+`":{"door":null}`, 1)
		var state BehaviorState
		if json.Unmarshal([]byte(value), &state) == nil {
			t.Fatalf("null %s state silently became false", field)
		}
	}
	original, _ := json.Marshal(s)
	copy := s
	copy.setMovementSpeed(8)
	if copy.Speed != 8 || copy.Objects[0].Components.Controller.Speed != 8 {
		t.Fatal("world speed did not update controller")
	}
	unchanged, _ := json.Marshal(s)
	if string(original) != string(unchanged) {
		t.Fatal("controller speed update mutated undo history")
	}
	copy.Objects[0].Components.Controller.Speed = 6
	copy.syncMovementSpeed()
	if copy.Speed != 6 {
		t.Fatal("controller speed did not update world value")
	}
}

func TestBehaviorAutosaveReloadAndSharedDefinitionHistory(t *testing.T) {
	s := behaviorScene(t)
	p := singleLevel(s)
	p.Levels = append(p.Levels, Level{ID: "other", Scene: behaviorScene(t)})
	original, _ := json.Marshal(p)
	next := p.editable()
	updated := behaviorScene(t)
	updated.Logic.Variables[0].Initial = json.RawMessage(`true`)
	next.level(next.ActiveLevelID).Scene = updated
	next.syncGameDefinitions(updated.Logic)
	if err := next.validate(); err != nil {
		t.Fatal(err)
	}
	if string(next.Levels[1].Scene.Logic.Variables[0].Initial) != "true" {
		t.Fatal("shared definition was not updated")
	}
	unchanged, _ := json.Marshal(p)
	if string(original) != string(unchanged) {
		t.Fatal("history was mutated while changing shared definition")
	}
	dir := t.TempDir()
	if err := writeJSONFile(filepath.Join(dir, "project.json"), projectFile{Game: &next, Revision: "test"}); err != nil {
		t.Fatal(err)
	}
	app := &studio{dir: dir}
	loaded, err := app.readProject()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Game == nil || loaded.Game.Version != 5 || loaded.Scene.Logic == nil {
		t.Fatal("saved v5 project did not reopen")
	}
}

func TestBehaviorAIPatchAndSchema(t *testing.T) {
	s := behaviorScene(t)
	before, _ := json.Marshal(s)
	patch := `{"summary":"문을 움직이고 표시 구성을 바꿨습니다.","componentEdits":[{"id":"door","components":[{"type":"render","shape":"box"},{"type":"collider","kind":"static","shape":"box","mass":1,"friction":0.5,"bounce":0,"size":[2,3,0.5],"offset":[0,1.5,0]}]}],"transformEdits":[{"id":"door","rotation":[0,30,0],"scale3":[1,2,1],"parentId":""}]}`
	plan, err := decodePlan(s, patch)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Scene.Objects[2].Rotation[1] != 30 || plan.Scene.Objects[2].Components.Collider == nil || plan.Scene.Logic == nil {
		t.Fatal("AI patch dropped gameplay data")
	}
	after, _ := json.Marshal(s)
	if string(before) != string(after) {
		t.Fatal("AI patch mutated original scene")
	}
	if _, err := decodePlan(s, strings.Replace(patch, `"shape":"box"`, `"shape":"unsupported"`, 1)); err == nil {
		t.Fatal("invalid generated component applied")
	}
	if _, err := decodePlan(s, `{"summary":"unchanged","futureLogic":{}}`); err == nil {
		t.Fatal("unknown generated instruction silently ignored")
	}
	format, _, _ := editFormat("openai", "열쇠와 문을 만들어 줘")
	var walk func(any)
	walk = func(value any) {
		switch v := value.(type) {
		case map[string]any:
			if v["type"] == "object" {
				props := v["properties"].(map[string]any)
				required := v["required"].([]string)
				if len(props) != len(required) || v["additionalProperties"] != false {
					t.Fatal("structured output object is not closed/fully required")
				}
				for _, key := range required {
					if _, ok := props[key]; !ok {
						t.Fatalf("missing property %s", key)
					}
				}
			}
			for _, child := range v {
				walk(child)
			}
		case []schema:
			for _, child := range v {
				walk(child)
			}
		}
	}
	walk(format)
}

func TestBehaviorAICollectionSchemaAndRuntimeValidation(t *testing.T) {
	format, instructions, _ := editFormat("openai", "배열과 맵으로 인벤토리를 만들어 줘")
	props := format["properties"].(schema)
	var logic8 schema
	for _, candidate := range props["logic"].(schema)["anyOf"].([]schema) {
		candidateProps, ok := candidate["properties"].(schema)
		if !ok {
			continue
		}
		if candidateProps["version"].(schema)["enum"].([]int)[0] == 8 {
			logic8 = candidate
			break
		}
	}
	if logic8 == nil {
		t.Fatal("AI schema has no behavior format eight variant")
	}
	variables := logic8["properties"].(schema)["variables"].(schema)["items"].(schema)["anyOf"].([]schema)
	foundArray, foundMap := false, false
	for _, variable := range variables {
		typ := variable["properties"].(schema)["type"].(schema)["enum"].([]string)[0]
		if typ == "array" {
			foundArray = true
		}
		if typ == "map" {
			foundMap = true
		}
	}
	if !foundArray || !foundMap {
		t.Fatal("AI schema does not expose typed array and map declarations")
	}
	defs := format["$defs"].(schema)
	for _, op := range []string{"length", "get", "contains", "hasKey", "sort", "append", "removeAt", "put", "delete"} {
		found := false
		for _, expression := range defs["collectionValue"].(schema)["anyOf"].([]schema) {
			fields, ok := expression["properties"].(schema)
			if !ok {
				continue
			}
			operation, ok := fields["op"].(schema)
			if ok && operation["enum"].([]string)[0] == op {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("AI collection value schema lacks %q", op)
		}
	}
	loopFound := false
	for _, action := range defs["action8"].(schema)["anyOf"].([]schema) {
		fields, ok := action["properties"].(schema)
		if !ok {
			continue
		}
		kind, ok := fields["type"].(schema)
		enumFirst := ""
		if ok {
			switch values := kind["enum"].(type) {
			case []string:
				if len(values) > 0 {
					enumFirst = values[0]
				}
			case []any:
				if len(values) > 0 {
					enumFirst, _ = values[0].(string)
				}
			}
		}
		if enumFirst == "forEach" {
			loopFound = fields["actions"].(schema)["items"].(schema)["$ref"] == "#/$defs/action8"
		}
	}
	if !loopFound || !strings.Contains(instructions, "행동 형식 8") || !strings.Contains(instructions, "keyVariable") {
		t.Fatal("AI schema or instructions do not describe bounded collection iteration")
	}

	arrayType := LogicTypeDescriptor{Version: 1, Root: LogicValueType{Kind: "array", Items: &LogicValueType{Kind: "number"}}}
	logic := &GameplayLogic{
		Version: 8, Signals: []LogicSignal{}, Functions: []LogicFunction{},
		Variables: []LogicVariable{
			{ID: "items", Name: "아이템", Scope: "level", Type: "array", TypeSchema: &arrayType, Initial: json.RawMessage(`[1,2]`)},
			{ID: "item", Name: "항목", Scope: "level", Type: "number", Initial: json.RawMessage(`0`)},
			{ID: "index", Name: "순번", Scope: "level", Type: "number", Initial: json.RawMessage(`0`)},
			{ID: "sum", Name: "합계", Scope: "level", Type: "number", Initial: json.RawMessage(`0`)},
		},
		Rules: []LogicRule{{
			ID: "sumItems", Name: "아이템 합계", Event: LogicEvent{Type: "start"}, Conditions: []LogicCondition{},
			Actions: []LogicAction{{Type: "forEach", Variable: "level:items", ItemVariable: "level:item", IndexVariable: "level:index", Actions: []LogicAction{{Type: "add", Variable: "level:sum", Value: json.RawMessage(`{"kind":"variable","variable":"level:item"}`)}}}},
		}},
	}
	ctx := &AuthoringContext{ProjectVersion: 12, Prefabs: []PrefabDefinition{}}
	plan, err := applyPatchAuthoring(behaviorScene(t), Patch{Logic: logic, Summary: "컬렉션을 연결했습니다."}, []LogicFunction{}, ctx)
	if err != nil {
		t.Fatalf("AI-schema collection example was rejected by authoring validation: %v", err)
	}
	if plan.Scene.Version != 12 {
		t.Fatalf("AI collection patch did not promote the scene to format 12: %d", plan.Scene.Version)
	}
	if candidate := candidateAuthoringContext(plan.Scene, nil, ctx); candidate.ProjectVersion != 13 {
		t.Fatalf("collection authoring did not select project format 13: %d", candidate.ProjectVersion)
	}
	project := singleLevel(plan.Scene)
	project.Version = 12
	project.promoteVersion()
	if project.Version != 13 {
		t.Fatalf("project with collection logic did not promote to format 13: %d", project.Version)
	}
}

func TestBehaviorAIVersionTenPhysicsActionSchema(t *testing.T) {
	format, _, _ := editFormatForProject("openai", "두 물체의 겹침을 검사해 줘", 13)
	defs := format["$defs"].(schema)
	actions := defs["action10"].(schema)["anyOf"].([]schema)
	var loopRecursive, setUsesPhysicsValue bool
	for _, action := range actions {
		props, ok := action["properties"].(schema)
		if !ok {
			continue
		}
		values, ok := props["type"].(schema)["enum"].([]any)
		if !ok || len(values) != 1 {
			continue
		}
		switch values[0] {
		case "forEach":
			loopRecursive = props["actions"].(schema)["items"].(schema)["$ref"] == "#/$defs/action10"
		case "set":
			setUsesPhysicsValue = props["value"].(schema)["$ref"] == "#/$defs/physicsValue"
		}
	}
	if !loopRecursive || !setUsesPhysicsValue {
		t.Fatalf("version ten actions do not expose physics expressions recursively: loop=%v set=%v", loopRecursive, setUsesPhysicsValue)
	}
	var logic10 schema
	for _, candidate := range format["properties"].(schema)["logic"].(schema)["anyOf"].([]schema) {
		props, ok := candidate["properties"].(schema)
		if !ok {
			continue
		}
		if props["version"].(schema)["enum"].([]int)[0] == 10 {
			logic10 = candidate
			break
		}
	}
	if logic10 == nil {
		t.Fatal("project 13 AI schema lacks behavior format ten")
	}
	logicProps := logic10["properties"].(schema)
	if logicProps["rules"].(schema)["items"].(schema)["properties"].(schema)["actions"].(schema)["items"].(schema)["$ref"] != "#/$defs/action10" {
		t.Fatal("version ten rule actions do not reference action10")
	}
	stateMachines := logicProps["stateMachines"].(schema)["items"].(schema)
	stateActions := stateMachines["properties"].(schema)["states"].(schema)["items"].(schema)["properties"].(schema)["onEnter"].(schema)["items"].(schema)
	if stateActions["$ref"] != "#/$defs/action10" {
		t.Fatal("version ten state-machine actions do not reference action10")
	}
}

func TestBehaviorImpulseRequiresVersionElevenAndDynamicCollider(t *testing.T) {
	newScene := func(version int, kind string, value string) Scene {
		s := behaviorScene(t)
		s.Version = 12
		s.authoring = &AuthoringContext{ProjectVersion: 13}
		s.Objects[2].Components.Collider.Kind = kind
		s.Logic.Version = version
		s.Logic.Signals = []LogicSignal{}
		s.Logic.Functions = []LogicFunction{}
		s.Logic.StateMachines = []LogicStateMachine{}
		s.Logic.Rules[0].Actions = []LogicAction{{
			Type: "impulse", Target: json.RawMessage("{\"kind\":\"actor\",\"actor\":\"door\"}"), Value: json.RawMessage(value),
		}}
		return s
	}
	if err := newScene(11, "dynamic", "[0,10,0]").validate(); err != nil {
		t.Fatalf("valid world impulse rejected: %v", err)
	}
	legacy := newScene(11, "dynamic", "[0,10,0]")
	legacy.Objects[2].Type = "rock"
	legacy.Objects[2].Components = nil
	legacy.Objects[2].Body = &RigidBody{Kind: "dynamic", Shape: "sphere", Mass: 1, Friction: .5}
	legacy.Logic.Rules[0].Actions[0].Target = json.RawMessage(`"door"`)
	if err := legacy.validate(); err != nil {
		t.Fatalf("legacy Object.Body impulse target rejected: %v", err)
	}
	if err := newScene(10, "dynamic", "[0,10,0]").validate(); err == nil {
		t.Fatal("behavior version ten accepted impulse")
	}
	if err := newScene(11, "static", "[0,10,0]").validate(); err == nil {
		t.Fatal("static body accepted impulse")
	}
	if err := newScene(11, "dynamic", "[0,101,0]").validate(); err == nil {
		t.Fatal("out-of-range impulse accepted")
	}
	requiresCollision := true
	shared := LogicFunction{
		ID: "throw", Name: "충격량", Parameters: []LogicParameter{{ID: "target", Name: "대상", Type: "actor", RequiresCollision: &requiresCollision}},
		Locals: []LogicLocal{}, ReturnType: "void", Actions: []LogicAction{{
			Type: "impulse", Target: json.RawMessage(`{"kind":"parameter","parameter":"target"}`), Value: json.RawMessage(`[1,0,0]`),
		}},
	}
	if _, err := validateProjectFunctionsWith([]LogicFunction{shared}, &AuthoringContext{ProjectVersion: 13}); err == nil {
		t.Fatal("project function accepted impulse")
	}
}

func TestBehaviorAIVersionElevenIncludesImpulseAction(t *testing.T) {
	format, _, _ := editFormatForProject("openai", "동적 상자에 충격량을 적용해 줘", 13)
	defs := format["$defs"].(schema)
	actions := defs["action11"].(schema)["anyOf"].([]schema)
	var impulse, recursive bool
	for _, action := range actions {
		props, ok := action["properties"].(schema)
		if !ok {
			continue
		}
		values, _ := props["type"].(schema)["enum"].([]any)
		if len(values) != 1 {
			continue
		}
		if values[0] == "impulse" {
			impulse = props["target"] != nil && props["value"] != nil
		}
		if values[0] == "forEach" {
			recursive = props["actions"].(schema)["items"].(schema)["$ref"] == "#/$defs/action11"
		}
	}
	if !impulse || !recursive {
		t.Fatalf("action11 schema impulse=%v recursive forEach=%v", impulse, recursive)
	}
	if functionActionRef(11) != "#/$defs/action11" {
		t.Fatal("behavior 11 local functions do not use action11")
	}
	for _, candidate := range format["properties"].(schema)["logic"].(schema)["anyOf"].([]schema) {
		props, ok := candidate["properties"].(schema)
		if !ok || props["version"].(schema)["enum"].([]int)[0] != 11 {
			continue
		}
		ref := props["rules"].(schema)["items"].(schema)["properties"].(schema)["actions"].(schema)["items"].(schema)["$ref"]
		if ref != "#/$defs/action11" {
			t.Fatalf("behavior 11 rules reference %v", ref)
		}
		return
	}
	t.Fatal("project 13 AI schema lacks behavior format eleven")
}

func TestBehaviorSetVelocityRequiresVersionTwelveAndDynamicCollider(t *testing.T) {
	newScene := func(version int, kind string, value string) Scene {
		s := behaviorScene(t)
		s.Version = 12
		s.authoring = &AuthoringContext{ProjectVersion: 13}
		s.Objects[2].Components.Collider.Kind = kind
		s.Logic.Version = version
		s.Logic.Signals = []LogicSignal{}
		s.Logic.Functions = []LogicFunction{}
		s.Logic.StateMachines = []LogicStateMachine{}
		s.Logic.Rules[0].Actions = []LogicAction{{
			Type: "setVelocity", Target: json.RawMessage(`{"kind":"actor","actor":"door"}`), Value: json.RawMessage(value),
		}}
		return s
	}
	if err := newScene(12, "dynamic", "[3,0,-2]").validate(); err != nil {
		t.Fatalf("valid world velocity rejected: %v", err)
	}
	if err := newScene(11, "dynamic", "[3,0,-2]").validate(); err == nil {
		t.Fatal("behavior version eleven accepted setVelocity")
	}
	if err := newScene(12, "static", "[3,0,-2]").validate(); err == nil {
		t.Fatal("static body accepted setVelocity")
	}
	if err := newScene(12, "dynamic", "[101,0,0]").validate(); err == nil {
		t.Fatal("out-of-range velocity accepted")
	}
	controller := newScene(12, "dynamic", "[3,0,-2]")
	controller.Objects[2].Components.Controller = &ControllerComponent{Speed: 4, Jump: 7}
	if err := controller.validate(); err == nil {
		t.Fatal("controller body accepted setVelocity")
	}
	requiresCollision := true
	shared := LogicFunction{
		ID: "drive", Name: "속도 설정", Parameters: []LogicParameter{{ID: "target", Name: "대상", Type: "actor", RequiresCollision: &requiresCollision}},
		Locals: []LogicLocal{}, ReturnType: "void", Actions: []LogicAction{{
			Type: "setVelocity", Target: json.RawMessage(`{"kind":"parameter","parameter":"target"}`), Value: json.RawMessage(`[1,0,0]`),
		}},
	}
	if _, err := validateProjectFunctionsWith([]LogicFunction{shared}, &AuthoringContext{ProjectVersion: 13}); err == nil {
		t.Fatal("project function accepted setVelocity")
	}
}

func TestBehaviorAIVersionTwelveIncludesSetVelocityAction(t *testing.T) {
	format, instructions, _ := editFormatForProject("openai", "동적 상자 선속도를 설정해 줘", 13)
	defs := format["$defs"].(schema)
	actions := defs["action12"].(schema)["anyOf"].([]schema)
	var velocity, recursive bool
	for _, action := range actions {
		props, ok := action["properties"].(schema)
		if !ok {
			continue
		}
		values, _ := props["type"].(schema)["enum"].([]any)
		if len(values) != 1 {
			continue
		}
		if values[0] == "setVelocity" {
			velocity = props["target"] != nil && props["value"] != nil
		}
		if values[0] == "forEach" {
			recursive = props["actions"].(schema)["items"].(schema)["$ref"] == "#/$defs/action12"
		}
	}
	if !velocity || !recursive || !strings.Contains(instructions, "행동 형식 12의 setVelocity") {
		t.Fatalf("action12 schema setVelocity=%v recursive forEach=%v; instructions=%v", velocity, recursive, strings.Contains(instructions, "행동 형식 12의 setVelocity"))
	}
	if functionActionRef(12) != "#/$defs/action12" {
		t.Fatal("behavior 12 local functions do not use action12")
	}
}

func TestBehaviorSetAngularVelocityRequiresVersionThirteenAndDynamicBody(t *testing.T) {
	newScene := func(version int, kind string, value string) Scene {
		s := behaviorScene(t)
		s.Version = 12
		s.authoring = &AuthoringContext{ProjectVersion: 13}
		s.Objects[2].Components.Collider.Kind = kind
		s.Logic.Version = version
		s.Logic.Signals = []LogicSignal{}
		s.Logic.Functions = []LogicFunction{}
		s.Logic.StateMachines = []LogicStateMachine{}
		s.Logic.Rules[0].Actions = []LogicAction{{
			Type: "setAngularVelocity", Target: json.RawMessage(`{"kind":"actor","actor":"door"}`), Value: json.RawMessage(value),
		}}
		return s
	}
	if err := newScene(13, "dynamic", "[0,90,-180]").validate(); err != nil {
		t.Fatalf("valid world angular velocity rejected: %v", err)
	}
	underVersioned := newScene(13, "dynamic", "[0,90,-180]")
	underVersioned.Version = 11
	underVersioned.promoteVersion()
	if underVersioned.Version != 12 {
		t.Fatalf("behavior 13 did not promote the public scene format to 12: %d", underVersioned.Version)
	}
	if err := newScene(12, "dynamic", "[0,90,-180]").validate(); err == nil {
		t.Fatal("behavior version twelve accepted setAngularVelocity")
	}
	if err := newScene(13, "static", "[0,90,-180]").validate(); err == nil {
		t.Fatal("static body accepted setAngularVelocity")
	}
	if err := newScene(13, "dynamic", "[0,721,0]").validate(); err == nil {
		t.Fatal("out-of-range angular velocity accepted")
	}
	controller := newScene(13, "dynamic", "[0,90,0]")
	controller.Objects[2].Components.Controller = &ControllerComponent{Speed: 4, Jump: 7}
	if err := controller.validate(); err == nil {
		t.Fatal("controller body accepted setAngularVelocity")
	}
	requiresCollision := true
	shared := LogicFunction{
		ID: "spin", Name: "각속도 설정", Parameters: []LogicParameter{{ID: "target", Name: "대상", Type: "actor", RequiresCollision: &requiresCollision}}, Locals: []LogicLocal{}, ReturnType: "void", Actions: []LogicAction{{
			Type: "setAngularVelocity", Target: json.RawMessage(`{"kind":"parameter","parameter":"target"}`), Value: json.RawMessage(`[0,90,0]`),
		}},
	}
	if _, err := validateProjectFunctionsWith([]LogicFunction{shared}, &AuthoringContext{ProjectVersion: 13}); err == nil {
		t.Fatal("project function accepted setAngularVelocity")
	}
}

func TestBehaviorAIVersionThirteenIncludesSetAngularVelocity(t *testing.T) {
	format, instructions, _ := editFormatForProject("openai", "동적 상자의 각속도를 설정해 줘", 13)
	defs := format["$defs"].(schema)
	actions := defs["action13"].(schema)["anyOf"].([]schema)
	var angular, recursive bool
	for _, action := range actions {
		props, ok := action["properties"].(schema)
		if !ok {
			continue
		}
		values, _ := props["type"].(schema)["enum"].([]any)
		if len(values) != 1 {
			continue
		}
		if values[0] == "setAngularVelocity" {
			value := props["value"].(schema)
			axis := value["items"].(schema)["anyOf"].([]schema)[0]
			angular = props["target"] != nil && value != nil && axis["minimum"] == -720 && axis["maximum"] == 720
		}
		if values[0] == "forEach" {
			recursive = props["actions"].(schema)["items"].(schema)["$ref"] == "#/$defs/action13"
		}
	}
	if !angular || !recursive {
		t.Fatalf("action13 schema setAngularVelocity=%v recursive forEach=%v", angular, recursive)
	}
	if functionActionRef(13) != "#/$defs/action13" || !strings.Contains(instructions, "행동 형식 13의 setAngularVelocity") {
		t.Fatal("behavior 13 function schema or instructions omit setAngularVelocity")
	}
}

func TestBehaviorApplyForceRequiresVersionFourteenAndUpdateEvent(t *testing.T) {
	newScene := func(version int, eventType, kind, value string) Scene {
		s := behaviorScene(t)
		s.Version = 12
		s.authoring = &AuthoringContext{ProjectVersion: 13}
		s.Objects[2].Components.Collider.Kind = kind
		s.Logic.Version = version
		s.Logic.Signals = []LogicSignal{}
		s.Logic.Functions = []LogicFunction{}
		s.Logic.StateMachines = []LogicStateMachine{}
		s.Logic.Rules[0].Event = LogicEvent{Type: eventType}
		s.Logic.Rules[0].Actions = []LogicAction{{
			Type: "applyForce", Target: json.RawMessage(`{"kind":"actor","actor":"door"}`), Value: json.RawMessage(value),
		}}
		return s
	}
	if err := newScene(14, "update", "dynamic", "[4,0,-2]").validate(); err != nil {
		t.Fatalf("valid update force rejected: %v", err)
	}
	stateMachine := newScene(14, "start", "dynamic", "[4,0,0]")
	stateMachine.Logic.Rules = []LogicRule{}
	stateMachine.Logic.Variables = append(stateMachine.Logic.Variables, LogicVariable{
		ID: "state", Name: "상태", Scope: "level", Type: "string", Initial: json.RawMessage(`"idle"`), Options: []string{"idle", "active"},
	})
	stateMachine.Logic.StateMachines = []LogicStateMachine{{
		ID: "force", Name: "지속 힘", Variable: "level:state", Initial: "idle",
		States: []LogicState{
			{ID: "idle", Name: "대기", OnEnter: []LogicAction{}, OnExit: []LogicAction{}},
			{ID: "active", Name: "활성", OnEnter: []LogicAction{}, OnExit: []LogicAction{}},
		},
		Transitions: []LogicStateTransition{{
			ID: "apply", Name: "힘 적용", From: "idle", To: "idle", Priority: 1,
			Event: LogicEvent{Type: "update"}, Conditions: []LogicCondition{},
			Actions: []LogicAction{{Type: "applyForce", Target: json.RawMessage(`{"kind":"actor","actor":"door"}`), Value: json.RawMessage(`[4,0,0]`)}},
		}},
	}}
	if err := stateMachine.validate(); err != nil {
		t.Fatalf("valid state-machine update force rejected: %v", err)
	}

	underVersionedEvent := newScene(13, "update", "dynamic", "[4,0,-2]")
	underVersionedEvent.Logic.Rules[0].Actions = []LogicAction{{Type: "message", Text: json.RawMessage(`"tick"`)}}
	if err := underVersionedEvent.validate(); err == nil {
		t.Fatal("behavior version thirteen accepted update event")
	}
	if err := newScene(13, "start", "dynamic", "[4,0,-2]").validate(); err == nil {
		t.Fatal("behavior version thirteen accepted applyForce")
	}
	if err := newScene(14, "start", "static", "[4,0,-2]").validate(); err == nil {
		t.Fatal("static body accepted applyForce")
	}
	if err := newScene(14, "start", "dynamic", "[101,0,0]").validate(); err == nil {
		t.Fatal("out-of-range force accepted")
	}
	controller := newScene(14, "start", "dynamic", "[4,0,-2]")
	controller.Objects[2].Components.Controller = &ControllerComponent{Speed: 4, Jump: 7}
	if err := controller.validate(); err == nil {
		t.Fatal("controller body accepted applyForce")
	}
	oldProject := newScene(14, "update", "dynamic", "[4,0,-2]")
	oldProject.authoring = &AuthoringContext{ProjectVersion: 12}
	if err := oldProject.validate(); err == nil {
		t.Fatal("project version twelve accepted behavior fourteen")
	}
	underVersionedScene := newScene(14, "update", "dynamic", "[4,0,-2]")
	underVersionedScene.Version = 11
	underVersionedScene.promoteVersion()
	if underVersionedScene.Version != 12 {
		t.Fatalf("behavior fourteen did not promote scene to format 12: %d", underVersionedScene.Version)
	}

	requiresCollision := true
	shared := LogicFunction{
		ID: "push", Name: "힘 적용", Parameters: []LogicParameter{{ID: "target", Name: "대상", Type: "actor", RequiresCollision: &requiresCollision}}, Locals: []LogicLocal{}, ReturnType: "void", Actions: []LogicAction{{
			Type: "applyForce", Target: json.RawMessage(`{"kind":"parameter","parameter":"target"}`), Value: json.RawMessage(`[4,0,0]`),
		}},
	}
	if _, err := validateProjectFunctionsWith([]LogicFunction{shared}, &AuthoringContext{ProjectVersion: 13}); err == nil {
		t.Fatal("project function accepted applyForce")
	}
}

func TestNavigationActionAcceptsDynamicNPCAndFormat34(t *testing.T) {
	validScene := func() Scene {
		s := behaviorScene(t)
		s.Objects = append(s.Objects, Object{ID: "guard", Name: "경비병", Type: "entity", X: 0, Y: 0, Z: 0, Scale: 1,
			Components: &Components{Collider: &ColliderComponent{Kind: "dynamic", Shape: "box", Mass: 1, Friction: .5, Bounce: 0, Size: Vector3{.5, 1.2, .5}, Offset: Vector3{0, .6, 0}}}})
		s.Version = 12
		s.authoring = &AuthoringContext{ProjectVersion: gameProjectNavigationVersion}
		s.Logic.Version = 18
		s.Logic.Variables = []LogicVariable{}
		s.Logic.Signals = []LogicSignal{}
		s.Logic.Functions = []LogicFunction{}
		s.Logic.StateMachines = []LogicStateMachine{}
		s.Logic.Rules = []LogicRule{{ID: "navigate", Name: "이동", Event: LogicEvent{Type: "start"}, Conditions: []LogicCondition{}, Actions: []LogicAction{{
			Type: "navigate", Target: json.RawMessage(`{"kind":"actor","actor":"guard"}`), Value: json.RawMessage(`[4,0,-2]`),
		}}, Once: true}}
		return s
	}
	if err := validScene().validate(); err != nil {
		t.Fatalf("valid dynamic NPC route rejected: %v", err)
	}
	oldProject := validScene()
	oldProject.authoring.ProjectVersion = 33
	if err := oldProject.validate(); err == nil {
		t.Fatal("navigation accepted in project format 33")
	}
	oldScene := validScene()
	oldScene.Version = 11
	if err := oldScene.validate(); err == nil {
		t.Fatal("navigation accepted in scene format 11")
	}
	wrongTarget := validScene()
	wrongTarget.Logic.Rules[0].Actions[0].Target = json.RawMessage(`{"kind":"actor","actor":"door"}`)
	if err := wrongTarget.validate(); err == nil {
		t.Fatal("static collider target accepted")
	}
	badDestination := validScene()
	badDestination.Logic.Rules[0].Actions[0].Value = json.RawMessage(`[65,0,0]`)
	if err := badDestination.validate(); err == nil {
		t.Fatal("out-of-range destination accepted")
	}
}

func TestBehaviorSchemaIncludesRecursiveNavigationAction18(t *testing.T) {
	base := schema{"properties": schema{}, "required": []string{}}
	format := extendBehaviorSchemaForProject(base, gameProjectNavigationVersion)
	definitions := format["$defs"].(schema)
	actions := definitions["action18"].(schema)["anyOf"].([]schema)
	var navigate, recursive bool
	for _, action := range actions {
		props := action["properties"].(schema)
		values, _ := props["type"].(schema)["enum"].([]any)
		if len(values) != 1 {
			continue
		}
		if values[0] == "navigate" {
			required := action["required"].([]string)
			value := props["value"].(schema)
			navigate = slices.Contains(required, "target") && slices.Contains(required, "value") && value["minItems"] == 3 && value["maxItems"] == 3
		}
		if values[0] == "forEach" {
			recursive = props["actions"].(schema)["items"].(schema)["$ref"] == "#/$defs/action18"
		}
	}
	if !navigate || !recursive || functionActionRef(18) != "#/$defs/action18" {
		t.Fatalf("navigation schema=%v recursive forEach=%v functionRef=%q", navigate, recursive, functionActionRef(18))
	}
}

func TestBehaviorAIInstructionsDescribeGuardStateAndNavigationDiagnostics(t *testing.T) {
	_, instructions, _ := editFormatForProject("openai", "순찰하고 플레이어를 추적하는 경비병을 만들어 줘", gameProjectNavigationVersion)
	for _, expected := range []string{"navigation.status", "idle/moving/arrived/blocked/stopped/cancelled", "raycast", "0.05m", "patrolA/patrolB/chase/attack/return", "home waypoint", "전환 조건"} {
		if !strings.Contains(instructions, expected) {
			t.Fatalf("AI guard instructions omit %q", expected)
		}
	}
}

func TestBehaviorAIVersionFourteenIncludesUpdateAndApplyForce(t *testing.T) {
	format, instructions, _ := editFormatForProject("openai", "매 틱 동적 상자에 힘을 적용해 줘", 13)
	defs := format["$defs"].(schema)
	actions := defs["action14"].(schema)["anyOf"].([]schema)
	var force, recursive bool
	for _, action := range actions {
		props, ok := action["properties"].(schema)
		if !ok {
			continue
		}
		values, _ := props["type"].(schema)["enum"].([]any)
		if len(values) != 1 {
			continue
		}
		if values[0] == "applyForce" {
			value := props["value"].(schema)
			axis := value["items"].(schema)["anyOf"].([]schema)[0]
			force = props["target"] != nil && axis["minimum"] == -100 && axis["maximum"] == 100
		}
		if values[0] == "forEach" {
			recursive = props["actions"].(schema)["items"].(schema)["$ref"] == "#/$defs/action14"
		}
	}
	hasEvent := func(version int, expected string) bool {
		variants := behaviorVariantsForVersion(componentCatalog()["events"].([]fields), version)["anyOf"].([]schema)
		for _, event := range variants {
			props, ok := event["properties"].(schema)
			if !ok {
				continue
			}
			values, _ := props["type"].(schema)["enum"].([]any)
			if len(values) == 1 && values[0] == expected {
				return true
			}
		}
		return false
	}
	if !force || !recursive || hasEvent(13, "update") || !hasEvent(14, "update") {
		t.Fatalf("action14 applyForce=%v recursive forEach=%v, event13=%v event14=%v", force, recursive, hasEvent(13, "update"), hasEvent(14, "update"))
	}
	if functionActionRef(14) != "#/$defs/action14" || !strings.Contains(instructions, "행동 형식 14의 update") || !strings.Contains(instructions, "applyForce") {
		t.Fatal("behavior 14 function schema or instructions omit update/applyForce")
	}
}

func TestBehaviorRespawnRequiresVersionFifteenAndLiveActorReference(t *testing.T) {
	newScene := func(version int, target string) Scene {
		s := behaviorScene(t)
		s.Version = 12
		s.authoring = &AuthoringContext{ProjectVersion: 13}
		s.Logic.Version = version
		s.Logic.StateMachines = []LogicStateMachine{}
		s.Logic.Signals = []LogicSignal{}
		s.Logic.Functions = []LogicFunction{}
		s.Logic.Rules = []LogicRule{authoringRule("respawn", LogicAction{Type: "respawn", Target: json.RawMessage(target)})}
		return s
	}
	if err := newScene(14, `{"kind":"actor","actor":"door"}`).validate(); err == nil {
		t.Fatal("behavior version fourteen accepted respawn")
	}
	if err := newScene(15, `{"kind":"actor","actor":"door"}`).validate(); err != nil {
		t.Fatalf("valid respawn of a static actor rejected: %v", err)
	}
	for name, target := range map[string]string{
		"null":    `{"kind":"literal","value":null}`,
		"unknown": `{"kind":"actor","actor":"missing"}`,
	} {
		t.Run(name, func(t *testing.T) {
			if err := newScene(15, target).validate(); err == nil {
				t.Fatalf("respawn accepted %s target", name)
			}
		})
	}
}

func TestBehaviorAIVersionFifteenIncludesRespawnAction(t *testing.T) {
	format, instructions, _ := editFormatForProject("openai", "시작 지점으로 되돌리는 규칙을 만들어 줘", 13)
	defs := format["$defs"].(schema)
	actions := defs["action15"].(schema)["anyOf"].([]schema)
	var respawn, recursive bool
	for _, action := range actions {
		props, ok := action["properties"].(schema)
		if !ok {
			continue
		}
		values, _ := props["type"].(schema)["enum"].([]any)
		if len(values) != 1 {
			continue
		}
		if values[0] == "respawn" {
			respawn = props["target"] != nil && len(action["required"].([]string)) == 2
		}
		if values[0] == "forEach" {
			recursive = props["actions"].(schema)["items"].(schema)["$ref"] == "#/$defs/action15"
		}
	}
	if !respawn || !recursive || functionActionRef(15) != "#/$defs/action15" || !strings.Contains(instructions, "respawn") {
		t.Fatalf("action15 respawn=%v recursive forEach=%v function ref=%q", respawn, recursive, functionActionRef(15))
	}
}

func TestBehaviorSetRespawnPointRequiresVersionSixteenAndLiveActorReference(t *testing.T) {
	newScene := func(version int, target string) Scene {
		s := behaviorScene(t)
		s.Version = 12
		s.authoring = &AuthoringContext{ProjectVersion: 13}
		s.Logic.Version = version
		s.Logic.StateMachines = []LogicStateMachine{}
		s.Logic.Signals = []LogicSignal{}
		s.Logic.Functions = []LogicFunction{}
		s.Logic.Rules = []LogicRule{authoringRule("checkpoint", LogicAction{Type: "setRespawnPoint", Target: json.RawMessage(target)})}
		return s
	}
	if err := newScene(15, `{"kind":"actor","actor":"door"}`).validate(); err == nil {
		t.Fatal("behavior version fifteen accepted setRespawnPoint")
	}
	if err := newScene(16, `{"kind":"actor","actor":"door"}`).validate(); err != nil {
		t.Fatalf("valid setRespawnPoint target rejected: %v", err)
	}
	for name, target := range map[string]string{
		"null":    `{"kind":"literal","value":null}`,
		"unknown": `{"kind":"actor","actor":"missing"}`,
	} {
		t.Run(name, func(t *testing.T) {
			if err := newScene(16, target).validate(); err == nil {
				t.Fatalf("setRespawnPoint accepted %s target", name)
			}
		})
	}
}

func TestBehaviorAIVersionSixteenIncludesSetRespawnPoint(t *testing.T) {
	format, instructions, _ := editFormatForProject("openai", "체크포인트에 들어가면 시작 지점을 바꿔 줘", 13)
	defs := format["$defs"].(schema)
	actions := defs["action16"].(schema)["anyOf"].([]schema)
	var setpoint, recursive bool
	for _, action := range actions {
		props, ok := action["properties"].(schema)
		if !ok {
			continue
		}
		values, _ := props["type"].(schema)["enum"].([]any)
		if len(values) != 1 {
			continue
		}
		if values[0] == "setRespawnPoint" {
			setpoint = props["target"] != nil && len(action["required"].([]string)) == 2
		}
		if values[0] == "forEach" {
			recursive = props["actions"].(schema)["items"].(schema)["$ref"] == "#/$defs/action16"
		}
	}
	logic := format["properties"].(schema)["logic"].(schema)["anyOf"].([]schema)
	var version16 bool
	for _, candidate := range logic {
		properties, ok := candidate["properties"].(schema)
		versionSchema, versionOK := properties["version"].(schema)
		versions, versionsOK := versionSchema["enum"].([]int)
		if ok && versionOK && versionsOK && len(versions) == 1 && versions[0] == 16 {
			version16 = true
		}
	}
	if !setpoint || !recursive || !version16 || functionActionRef(16) != "#/$defs/action16" || !strings.Contains(instructions, "setRespawnPoint") || !strings.Contains(instructions, "setRespawnPoint와 함께 쓰면 16으로") {
		t.Fatalf("action16 setRespawnPoint=%v recursive forEach=%v behavior schema v16=%v function ref=%q", setpoint, recursive, version16, functionActionRef(16))
	}
}

func TestBehaviorAIVersionSeventeenIncludesAudioActions(t *testing.T) {
	format, instructions, _ := editFormatForProject("openai", "WAV 효과음을 반복 재생해 줘", gameProjectAudioAssetsVersion)
	defs := format["$defs"].(schema)
	actions := defs["action17"].(schema)["anyOf"].([]schema)
	var play, stop, recursive, bus bool
	for _, action := range actions {
		props, ok := action["properties"].(schema)
		if !ok {
			continue
		}
		values, _ := props["type"].(schema)["enum"].([]any)
		if len(values) != 1 {
			continue
		}
		switch values[0] {
		case "playAudio":
			play = play || props["audioAssetId"] != nil && len(action["required"].([]string)) == 2
			bus = bus || props["bus"] != nil
		case "stopAudio":
			stop = len(action["required"].([]string)) == 1
		case "forEach":
			recursive = props["actions"].(schema)["items"].(schema)["$ref"] == "#/$defs/action17"
		}
	}
	logic := format["properties"].(schema)["logic"].(schema)["anyOf"].([]schema)
	var version17 bool
	for _, candidate := range logic {
		properties, ok := candidate["properties"].(schema)
		if !ok {
			continue
		}
		version, ok := properties["version"].(schema)
		versions, valid := version["enum"].([]int)
		version17 = version17 || ok && valid && len(versions) == 1 && versions[0] == 17
	}
	if !play || !bus || !stop || !recursive || !version17 || functionActionRef(17) != "#/$defs/action17" || !strings.Contains(instructions, "playAudio") || !strings.Contains(instructions, "stopAudio") || !strings.Contains(instructions, "music") || !strings.Contains(instructions, "native 플레이어는 선형 거리 음량 감쇠를 적용합니다") {
		t.Fatalf("action17 play=%v bus=%v stop=%v recursive forEach=%v behavior schema v17=%v function ref=%q", play, bus, stop, recursive, version17, functionActionRef(17))
	}
}

func TestAudioBusCatalogLabelsPlayerScope(t *testing.T) {
	entries := componentCatalog()["actions"].([]fields)
	for _, action := range entries {
		if action["id"] != "playAudio" {
			continue
		}
		for _, property := range action["fields"].([]fields) {
			if property["key"] == "bus" {
				if property["label"] != "플레이어 믹서 버스" {
					t.Fatalf("audio bus label must identify the player mixer setting: %#v", property)
				}
				return
			}
		}
		t.Fatal("playAudio catalog omitted its bus field")
	}
	t.Fatal("playAudio catalog entry is missing")
}

func TestProjectThirteenAICompositeVariableSchemasAndInitialJSON(t *testing.T) {
	format, instructions, _ := editFormatForProject("openai", "복합 인벤토리 상태를 만들어 줘", 13)
	var checkStrict func(any)
	checkStrict = func(value any) {
		switch item := value.(type) {
		case map[string]any:
			if item["type"] == "object" {
				properties, ok := item["properties"].(map[string]any)
				required, requiredOK := item["required"].([]string)
				if !ok || !requiredOK || len(properties) != len(required) || item["additionalProperties"] != false {
					t.Fatalf("project 13 structured output object is not closed/fully required: %#v", item)
				}
				for _, key := range required {
					if _, ok := properties[key]; !ok {
						t.Fatalf("project 13 structured output schema is missing property %s", key)
					}
				}
			}
			for _, child := range item {
				checkStrict(child)
			}
		case []schema:
			for _, child := range item {
				checkStrict(child)
			}
		case []any:
			for _, child := range item {
				checkStrict(child)
			}
		}
	}
	checkStrict(format)
	logicVariants := format["properties"].(schema)["logic"].(schema)["anyOf"].([]schema)
	var logic8, logic9, logic9Root schema
	for _, candidate := range logicVariants {
		props, ok := candidate["properties"].(schema)
		if !ok {
			continue
		}
		switch props["version"].(schema)["enum"].([]int)[0] {
		case 8:
			logic8 = props
		case 9:
			logic9 = props
			logic9Root = candidate
		}
	}
	if logic8 == nil || logic9 == nil {
		t.Fatal("project 13 AI schema lacks behavior format eight")
	}
	stateMachines := logic9["stateMachines"].(schema)
	if stateMachines["maxItems"] != 16 || !slices.Contains(logic9Root["required"].([]string), "stateMachines") {
		t.Fatalf("project 13 AI schema omits bounded state machine declarations: %#v", logic9)
	}
	machine := stateMachines["items"].(schema)
	state := machine["properties"].(schema)["states"].(schema)["items"].(schema)
	transition := machine["properties"].(schema)["transitions"].(schema)["items"].(schema)
	if state["additionalProperties"] != false || transition["additionalProperties"] != false || transition["required"].([]string)[0] != "id" {
		t.Fatal("state and transition schemas are not closed and required")
	}
	variableSchemas := logic8["variables"].(schema)["items"].(schema)["anyOf"].([]schema)
	seen := map[string]bool{}
	for _, variable := range variableSchemas {
		props := variable["properties"].(schema)
		typeSchema, ok := props["type"].(schema)
		if !ok {
			continue
		}
		kind := typeSchema["enum"].([]string)[0]
		if !logicCompositeType(kind) || props["typeSchema"].(schema)["$ref"] != functionDescriptorSchemaRef(kind) {
			continue
		}
		initial := props["initial"].(schema)
		if initial["type"] != "string" || initial["maxLength"].(int) < logicTypeMaxValueBytes {
			t.Fatalf("%s variable initial is not encoded as bounded JSON text: %#v", kind, initial)
		}
		seen[kind] = true
	}
	for _, kind := range []string{"array", "map", "record"} {
		if !seen[kind] {
			t.Fatalf("AI schema does not expose composite %s state variables", kind)
		}
	}
	actorSchema := format["$defs"].(schema)["logicValueType"].(schema)["anyOf"].([]schema)
	actorLeaf := false
	for _, variant := range actorSchema {
		props := variant["properties"].(schema)
		if props["kind"].(schema)["enum"].([]string)[0] == "actor" {
			actorLeaf = true
		}
	}
	if !actorLeaf || !strings.Contains(instructions, "모든 actor leaf는 null") {
		t.Fatal("AI schema or instructions omit remappable nested actor leaves")
	}
	if !strings.Contains(instructions, "initial은 JSON 값 전체를 문자열") || !strings.Contains(instructions, "다음 계산 입력") {
		t.Fatal("AI instructions omit composite initial encoding or computed collection chaining")
	}
	if !strings.Contains(instructions, "행동 형식 9의 stateMachines") || !strings.Contains(instructions, "우선순위가 높은 전이") || !strings.Contains(instructions, "parentId로 최대 8단계") {
		t.Fatal("AI instructions omit state-machine authoring and transition ordering")
	}
	if !strings.Contains(instructions, "overlaps(actorA, actorB)") || !strings.Contains(instructions, "행동 형식 10") || !strings.Contains(instructions, "메시 쌍은 삼각형 표면 교차") {
		t.Fatal("AI instructions omit format-10 physical overlap queries")
	}

	makeResult := func(initial string) string {
		wire := map[string]any{
			"summary": "복합 인벤토리를 만들었습니다.",
			"logic": map[string]any{
				"version": 8, "signals": []any{}, "functions": []any{}, "rules": []any{},
				"variables": []any{map[string]any{
					"id": "inventory", "name": "인벤토리", "scope": "level", "type": "record",
					"typeSchema": map[string]any{"version": 1, "root": map[string]any{"kind": "record", "fields": []any{
						map[string]any{"name": "slots", "type": map[string]any{"kind": "array", "items": map[string]any{"kind": "string"}}},
					}}},
					"initial": initial,
				}},
			},
		}
		raw, err := json.Marshal(wire)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	context := &AuthoringContext{ProjectVersion: 13, Prefabs: []PrefabDefinition{}}
	plan, err := decodePlanAuthoring(behaviorScene(t), makeResult(`{"slots":["key"]}`), []LogicFunction{}, context)
	if err != nil {
		t.Fatalf("JSON-encoded composite initial was not normalized and validated: %v", err)
	}
	if got := string(plan.Scene.Logic.Variables[0].Initial); got != `{"slots":["key"]}` {
		t.Fatalf("normalized initial=%s", got)
	}
	for _, bad := range []string{`{"slots":[false]}`, `{"slots":["key"],"slots":["duplicate"]}`, `not-json`} {
		if _, err := decodePlanAuthoring(behaviorScene(t), makeResult(bad), []LogicFunction{}, context); err == nil {
			t.Fatalf("invalid composite initial was accepted: %s", bad)
		}
	}

	function := map[string]any{
		"id": "copy", "name": "Copy", "parameters": []any{}, "returnType": "void", "actions": []any{},
		"locals": []any{map[string]any{
			"id": "items", "name": "Items", "type": "array",
			"typeSchema": map[string]any{"version": 1, "root": map[string]any{"kind": "array", "items": map[string]any{"kind": "number"}}},
			"initial":    `[1,2]`,
		}},
	}
	wire := map[string]any{"summary": "functions", "logic": map[string]any{"variables": []any{}, "functions": []any{function}}, "projectFunctions": []any{function}}
	raw, err := json.Marshal(wire)
	if err != nil {
		t.Fatal(err)
	}
	normalized, err := normalizeAICompositeInitials(raw)
	if err != nil {
		t.Fatalf("composite function local initial normalization failed: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(normalized, &decoded); err != nil {
		t.Fatal(err)
	}
	assertLocal := func(raw any, label string) {
		function := raw.(map[string]any)
		locals := function["locals"].([]any)
		if _, ok := locals[0].(map[string]any)["initial"].([]any); !ok {
			t.Fatalf("%s local initial was not restored to ordinary JSON", label)
		}
	}
	logicFunctions := decoded["logic"].(map[string]any)["functions"].([]any)
	projectFunctions := decoded["projectFunctions"].([]any)
	assertLocal(logicFunctions[0], "level")
	assertLocal(projectFunctions[0], "project")
}

func TestProjectThirteenAICompositeFunctionSchemas(t *testing.T) {
	format, instructions, _ := editFormatForProject("openai", "복합 함수를 만들어 줘", 13)
	defs := format["$defs"].(schema)
	if defs["logicTypeDescriptor"] == nil || defs["logicValueType"] == nil || defs["logicArrayTypeDescriptor"] == nil || defs["logicMapTypeDescriptor"] == nil || defs["logicRecordTypeDescriptor"] == nil {
		t.Fatal("recursive type descriptor schema is missing")
	}
	logicVariants := format["properties"].(schema)["logic"].(schema)["anyOf"].([]schema)
	var logic8 schema
	for _, candidate := range logicVariants {
		props, ok := candidate["properties"].(schema)
		if !ok || props["version"].(schema)["enum"].([]int)[0] != 8 {
			continue
		}
		logic8 = props
		break
	}
	if logic8 == nil {
		t.Fatal("format eight logic schema is missing")
	}
	functionItems := logic8["functions"].(schema)["items"].(schema)["anyOf"].([]schema)
	seenCompositeReturn := map[string]bool{}
	seenCompositeParameter := map[string]bool{}
	seenCompositeLocal := map[string]bool{}
	for _, function := range functionItems {
		props := function["properties"].(schema)
		parameters := props["parameters"].(schema)["items"].(schema)["anyOf"].([]schema)
		for _, parameter := range parameters {
			parameterProps := parameter["properties"].(schema)
			typ := parameterProps["type"].(schema)["enum"].([]string)[0]
			if logicCompositeType(typ) && parameterProps["typeSchema"].(schema)["$ref"] == functionDescriptorSchemaRef(typ) {
				seenCompositeParameter[typ] = true
			}
		}
		locals := props["locals"].(schema)["items"].(schema)["anyOf"].([]schema)
		for _, local := range locals {
			localProps := local["properties"].(schema)
			typ := localProps["type"].(schema)["enum"].([]string)[0]
			if logicCompositeType(typ) && localProps["typeSchema"].(schema)["$ref"] == functionDescriptorSchemaRef(typ) {
				if localProps["initial"].(schema)["type"] != "string" {
					t.Fatalf("composite %s local initial must use the bounded JSON string schema", typ)
				}
				seenCompositeLocal[typ] = true
			}
		}
		returnType := props["returnType"].(schema)["enum"].([]string)
		if len(returnType) == 1 && logicCompositeType(returnType[0]) {
			if props["returnSchema"].(schema)["$ref"] != functionDescriptorSchemaRef(returnType[0]) {
				t.Fatalf("composite return %q has no descriptor reference", returnType[0])
			}
			required := function["required"].([]string)
			if !slices.Contains(required, "returnSchema") {
				t.Fatalf("composite return %q does not require returnSchema", returnType[0])
			}
			seenCompositeReturn[returnType[0]] = true
		}
	}
	for _, kind := range []string{"array", "map", "record"} {
		if !seenCompositeParameter[kind] || !seenCompositeLocal[kind] || !seenCompositeReturn[kind] {
			t.Fatalf("AI function schema lacks %s signature coverage: params=%v locals=%v returns=%v", kind, seenCompositeParameter, seenCompositeLocal, seenCompositeReturn)
		}
	}
	projectFunctions := format["properties"].(schema)["projectFunctions"].(schema)["items"].(schema)["anyOf"].([]schema)
	var projectComposite bool
	for _, parameter := range projectFunctions[0]["properties"].(schema)["parameters"].(schema)["items"].(schema)["anyOf"].([]schema) {
		parameterProps := parameter["properties"].(schema)
		if parameterProps["type"].(schema)["enum"].([]string)[0] == "array" && parameterProps["typeSchema"] != nil {
			projectComposite = true
			break
		}
	}
	if !projectComposite {
		t.Fatal("project 13 shared function schema lacks composite parameters")
	}
	if !strings.Contains(instructions, "returnSchema") || !strings.Contains(instructions, "descriptor v1") {
		t.Fatal("project 13 composite function instructions are missing")
	}

	legacy, _, _ := editFormatForProject("openai", "복합 함수를 만들어 줘", 12)
	legacyProjects := legacy["properties"].(schema)["projectFunctions"].(schema)["items"].(schema)
	if _, hasUnion := legacyProjects["anyOf"]; hasUnion {
		t.Fatal("project 12 exposes format eight shared function signatures")
	}
}

func TestExpressionOperatorsAreAvailableToNativeEditors(t *testing.T) {
	catalog := expressionCatalog()
	operators, ok := catalog["operators"].([]fields)
	if !ok {
		t.Fatal("expression catalog operators have an unexpected shape")
	}
	if len(operators) != 32 {
		t.Fatalf("expression catalog has %d operators, want 32", len(operators))
	}
	want := map[string]struct {
		inputs []string
		result string
	}{
		"length":   {[]string{"collection"}, "number"},
		"get":      {[]string{"collection", "collectionKey"}, "scalar"},
		"contains": {[]string{"array", "scalar"}, "boolean"},
		"hasKey":   {[]string{"map", "string"}, "boolean"},
		"sort":     {[]string{"array"}, "array"},
		"append":   {[]string{"array", "typedValue"}, "array"},
		"removeAt": {[]string{"array", "number"}, "array"},
		"put":      {[]string{"map", "string", "typedValue"}, "map"},
		"delete":   {[]string{"map", "string"}, "map"},
		"raycast":  {[]string{"actor", "number", "number", "number", "number"}, "actor"},
		"overlaps": {[]string{"actor", "actor"}, "boolean"},
		"hypot":    {[]string{"number", "number"}, "number"},
	}
	for _, operator := range operators {
		id, _ := operator["id"].(string)
		spec, found := want[id]
		if !found {
			continue
		}
		inputs, _ := operator["inputs"].([]string)
		result, _ := operator["result"].(string)
		if strings.Join(inputs, "\x00") != strings.Join(spec.inputs, "\x00") || result != spec.result {
			t.Errorf("operator %s has incompatible native editor signature: %v -> %s", id, inputs, result)
		}
		if id == "overlaps" && operator["minimumVersion"] != 10 {
			t.Errorf("overlaps must promote behavior to version 10, got %v", operator["minimumVersion"])
		}
		if id == "hypot" && operator["minimumVersion"] != 16 {
			t.Errorf("hypot must promote behavior to version 16, got %v", operator["minimumVersion"])
		}
		delete(want, id)
	}
	for id := range want {
		t.Errorf("collection operator %q is missing from the expression catalog", id)
	}
	for _, version := range []int{9, 10} {
		raw, err := json.Marshal(expressionSchemaVersion(version, false))
		if err != nil {
			t.Fatal(err)
		}
		contains := strings.Contains(string(raw), `"overlaps"`)
		if contains != (version == 10) {
			t.Errorf("behavior %d overlap schema availability = %t", version, contains)
		}
	}
	for _, version := range []int{15, 16} {
		raw, err := json.Marshal(expressionSchemaVersion(version, false))
		if err != nil {
			t.Fatal(err)
		}
		available := strings.Contains(string(raw), `"hypot"`)
		if available != (version == 16) {
			t.Errorf("behavior %d hypot schema availability = %t", version, available)
		}
	}
	format, _, _ := editFormatForProject("openai", "형상 겹침을 만들어 줘", 13)
	definitions := format["$defs"].(schema)
	physicsValue, err := json.Marshal(definitions["physicsValue"])
	if err != nil || !strings.Contains(string(physicsValue), `"overlaps"`) {
		t.Errorf("project 13 AI schema does not expose behavior 10 overlaps: %v", err)
	}
}
