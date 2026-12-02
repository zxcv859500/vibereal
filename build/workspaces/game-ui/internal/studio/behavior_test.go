package studioapp

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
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
