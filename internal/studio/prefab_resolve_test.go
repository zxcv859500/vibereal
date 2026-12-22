package studioapp

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func prefabCoreProject(t *testing.T) GameProject {
	t.Helper()
	var d PrefabDefinition
	raw := `{"id":"door-kit","name":"문과 감지기","rootId":"door","objects":[{"id":"door","name":"문","type":"gate","x":0,"y":0,"z":0,"scale":1,"color":"#ff0000","portal":{"levelId":"binding:exit"}},{"id":"sensor","name":"감지 표시","type":"entity","x":0,"y":1,"z":0,"scale":0.5,"parentId":"door","components":{"render":{"shape":"box"},"trigger":{"shape":"box","size":[1,1,1],"offset":[0,0,0]}}}],"inputs":{"actors":[{"id":"hero","name":"플레이어","requires":["controller"]}],"variables":[{"id":"score","name":"게임 점수","type":"number"}],"signals":[{"id":"notify","name":"외부 신호","type":"number"}],"portals":[{"id":"exit","name":"도착 문"}]},"logic":{"version":6,"variables":[{"id":"count","name":"개별 횟수","scope":"level","type":"number","initial":0},{"id":"state","name":"개별 상태","scope":"entity","owner":"door","type":"string","initial":"closed","options":["closed","open"]}],"signals":[{"name":"typed","type":"number"}],"functions":[{"id":"animate","name":"문 애니메이션","parameters":[],"locals":[],"returnType":"void","actions":[{"type":"wait","seconds":0.1},{"type":"tweenMove","target":"sensor","value":[0,2,0],"seconds":0.2,"easing":"linear"},{"type":"emit","name":"pulse"},{"type":"call","scope":"project","function":"shared","arguments":[{"parameter":"who","value":{"kind":"actor","actor":"sensor"}}]}]}],"rules":[{"id":"enter","name":"입장","event":{"type":"enter","source":"sensor"},"conditions":[],"actions":[{"type":"add","variable":"level:count","value":1},{"type":"set","variable":"binding:score","value":{"kind":"variable","variable":"level:count"}},{"type":"visible","target":{"kind":"actor","actor":"binding:hero"},"enabled":true},{"type":"emit","name":"binding:notify","payload":{"kind":"variable","variable":"level:count"}},{"type":"startTask","target":"door","name":"binding:task-name-is-literal","function":"animate","arguments":[]}],"once":false},{"id":"pulse","name":"개별 신호","event":{"type":"signal","name":"pulse"},"conditions":[],"actions":[{"type":"set","variable":"entity:door:state","value":"open"},{"type":"message","text":"sensor"}],"once":false}]}}`
	if err := json.Unmarshal([]byte(raw), &d); err != nil {
		t.Fatal(err)
	}
	var shared LogicFunction
	if err := json.Unmarshal([]byte(`{"id":"shared","name":"공용 안내","parameters":[{"id":"who","name":"대상","type":"actor","requires":["tween"]}],"locals":[],"returnType":"void","actions":[{"type":"message","text":{"kind":"property","property":"actor.name","target":{"kind":"parameter","parameter":"who"}}}]}`), &shared); err != nil {
		t.Fatal(err)
	}
	p := GameProject{Version: 11, PrefabRuleOrders: map[string][]PrefabRuleSlot{}, Name: "프리팹 테스트", StartLevelID: "a", ActiveLevelID: "a", Prefabs: []PrefabDefinition{d}, PrefabInstances: []PrefabInstance{}, ProjectFunctions: []LogicFunction{shared}, Levels: []Level{}}
	for _, id := range []string{"a", "b"} {
		s := Scene{Version: 10, Name: id, Theme: "grove", Speed: 4, Rules: &Rules{Mode: "custom", Seconds: 60}, Objects: []Object{{ID: "player", Name: "플레이어", Type: "entity", Scale: 1, Components: &Components{Controller: &ControllerComponent{Speed: 4, Jump: 7}}}, {ID: "arrival", Name: "도착 문", Type: "gate", Scale: 1, X: 10}}, Logic: &GameplayLogic{Version: 6, Variables: []LogicVariable{{ID: "score", Name: "점수", Scope: "game", Type: "number", Initial: json.RawMessage(`0`)}}, Signals: []LogicSignal{{Name: "external", Type: "number"}}, Functions: []LogicFunction{}, Rules: []LogicRule{}}}
		p.Levels = append(p.Levels, Level{ID: id, Scene: s})
	}
	for _, id := range []string{"a", "b"} {
		target := "a"
		if id == "a" {
			target = "b"
		}
		for j := range 2 {
			prefix := id + string(rune('0'+j))
			ids, err := prefabIdentityIDs(d)
			if err != nil {
				t.Fatal(err)
			}
			for source := range ids.Objects {
				ids.Objects[source] = prefix + "_" + source
			}
			for source := range ids.Rules {
				ids.Rules[source] = prefix + "_" + source
			}
			for source := range ids.Functions {
				ids.Functions[source] = prefix + "_" + source
			}
			for source := range ids.Signals {
				ids.Signals[source] = prefix + "_" + source
			}
			ids.Variables["level:count"] = "level:" + prefix + "_count"
			ids.Variables["entity:door:state"] = "entity:" + prefix + "_door:state"
			p.PrefabInstances = append(p.PrefabInstances, PrefabInstance{ID: prefix, LevelID: id, PrefabID: d.ID, Placement: PrefabPlacement{X: float64(j * 3), Scale: 1}, IDs: ids, Bindings: PrefabBindings{Actors: map[string]string{"hero": "player"}, Variables: map[string]string{"score": "game:score"}, Signals: map[string]string{"notify": "external"}, Portals: map[string]Portal{"exit": {LevelID: target, ActorID: "arrival"}}}, Overrides: []PrefabOverride{}})
		}
	}
	return p
}

func TestPrefabValidationAcceptsCurrentNavigationProjectVersion(t *testing.T) {
	project := prefabCoreProject(t)
	project.Version = gameProjectNavigationVersion
	project.ComponentTypes = []ComponentTypeDefinition{}
	if err := project.validate(); err != nil {
		t.Fatalf("current project format with prefab data was rejected: %v", err)
	}
}

func TestNestedPrefabCompositionExpandsWithStableIdentityAndUpdates(t *testing.T) {
	p := prefabCoreProject(t)
	child := clonePrefabs(p.Prefabs)[0]
	child.ID, child.Name = "child-kit", "하위 장치"
	child.Inputs = PrefabInputs{Actors: []PrefabActorInput{}, Variables: []PrefabVariableInput{}, Signals: []PrefabSignalInput{}, Portals: []PrefabPortalInput{}}
	child.Objects[0].Portal = nil
	child.Logic = &GameplayLogic{Version: 9, Variables: []LogicVariable{{ID: "count", Name: "횟수", Scope: "level", Type: "number", Initial: json.RawMessage(`0`)}, {ID: "mode", Name: "상태", Scope: "entity", Owner: child.RootID, Type: "string", Initial: json.RawMessage(`"idle"`), Options: []string{"idle", "active"}}}, Rules: []LogicRule{{ID: "activate", Name: "활성화", Event: LogicEvent{Type: "enter", Source: "sensor"}, Conditions: []LogicCondition{}, Actions: []LogicAction{{Type: "add", Variable: "level:count", Value: json.RawMessage(`1`)}}, Once: false}}, Functions: []LogicFunction{}, Signals: []LogicSignal{}, StateMachines: []LogicStateMachine{{ID: "door_fsm", Name: "문 상태", Variable: "entity:" + child.RootID + ":mode", Initial: "idle", States: []LogicState{{ID: "idle", Name: "대기", OnEnter: []LogicAction{}, OnExit: []LogicAction{}}, {ID: "active", Name: "활성", OnEnter: []LogicAction{}, OnExit: []LogicAction{}}}, Transitions: []LogicStateTransition{}}}}
	parent := PrefabDefinition{ID: "parent-kit", Name: "조립체", RootID: "frame", Objects: []Object{{ID: "frame", Name: "틀", Type: "entity", Scale: 1, Components: &Components{Render: &RenderComponent{Shape: "box"}}}}, Inputs: PrefabInputs{Actors: []PrefabActorInput{}, Variables: []PrefabVariableInput{}, Signals: []PrefabSignalInput{}, Portals: []PrefabPortalInput{}}, Nested: []PrefabNestedInstance{{ID: "child-one", PrefabID: child.ID, ParentID: "frame", Placement: PrefabPlacement{X: 2, Scale: 1}}}}
	p.Prefabs = []PrefabDefinition{child, parent}
	p.Version = 13
	p.PrefabInstances = []PrefabInstance{}
	placed, root := prefabAuthorCommand(t, p, PrefabCommand{Type: "prefabPlace", PrefabID: parent.ID, Placement: &PrefabPlacement{X: 5, Scale: 1}, Bindings: ptrPrefabBindings(prefabEmptyBindings())})
	placed, _ = prefabAuthorCommand(t, placed, PrefabCommand{Type: "prefabPlace", LevelID: "b", PrefabID: parent.ID, Placement: &PrefabPlacement{X: -3, Scale: 1}, Bindings: ptrPrefabBindings(prefabEmptyBindings())})
	instance := placed.PrefabInstances[0]
	childRootSource := prefabNestedMemberID("child-one", "object", child.RootID)
	childActorID := instance.IDs.Objects[childRootSource]
	if childActorID == "" {
		t.Fatal("nested source identity was not allocated")
	}
	view, err := placed.resolvePrefabLevel("a")
	if err != nil {
		t.Fatal(err)
	}
	childObject := prefabCoreObject(t, view.Scene, childActorID)
	if childObject.ParentID != root || childObject.X != 2 || childObject.Y != 0 {
		t.Fatalf("nested placement/parent not composed: %+v", childObject)
	}
	if childObject.Color != child.Objects[0].Color {
		t.Fatalf("nested source values were not inherited: %+v", childObject)
	}
	nestedVariable, err := prefabNestedVariableKey("child-one", child.Logic.Variables[0], map[string]string{child.RootID: childActorID})
	if err != nil {
		t.Fatal(err)
	}
	if instance.IDs.Variables[nestedVariable] == "" || len(view.Scene.Logic.Rules) != 1 || view.Scene.Logic.Rules[0].ID != instance.IDs.Rules[prefabNestedMemberID("child-one", "rule", "activate")] {
		t.Fatalf("nested behavior identities were not allocated and remapped: variable=%q rules=%+v ids=%+v", instance.IDs.Variables[nestedVariable], view.Scene.Logic.Rules, instance.IDs.Rules)
	}
	modeKey, err := prefabNestedVariableKey("child-one", child.Logic.Variables[1], map[string]string{child.RootID: prefabNestedMemberID("child-one", "object", child.RootID), "sensor": prefabNestedMemberID("child-one", "object", "sensor")})
	if err != nil || len(view.Scene.Logic.StateMachines) != 1 || view.Scene.Logic.StateMachines[0].ID != instance.IDs.StateMachines[prefabNestedStateMachineID("child-one", "door_fsm")] || view.Scene.Logic.StateMachines[0].Variable != instance.IDs.Variables[modeKey] {
		t.Fatalf("nested state-machine identity or variable reference was not remapped: machines=%+v ids=%+v err=%v", view.Scene.Logic.StateMachines, instance.IDs.StateMachines, err)
	}
	compiled, _, err := placed.resolvePrefabProject()
	if err != nil {
		t.Fatal(err)
	}
	if len(compiled.Prefabs) != 0 || len(compiled.PrefabInstances) != 0 || prefabCoreObject(t, compiled.Levels[0].Scene, childActorID).ParentID != root {
		t.Fatal("nested source composition was not flattened for export")
	}
	updated := clonePrefabs(placed.Prefabs)[1]
	updated.Objects[0].Color = "#00ff00"
	next, _ := prefabAuthorCommand(t, placed, PrefabCommand{Type: "prefabUpdate", Definition: &updated})
	if next.PrefabInstances[0].IDs.Objects[childRootSource] != childActorID {
		t.Fatal("parent update changed stable nested identity")
	}
	updatedChild := clonePrefabs(next.Prefabs)[0]
	updatedChild.Objects[0].Color = "#0000ff"
	updatedChild.Objects = append(updatedChild.Objects, Object{ID: "label", Name: "표식", Type: "entity", ParentID: child.RootID, Scale: 1, Components: &Components{Render: &RenderComponent{Shape: "sphere"}}})
	next, _ = prefabAuthorCommand(t, next, PrefabCommand{Type: "prefabUpdate", Definition: &updatedChild})
	newNestedSourceID := prefabNestedMemberID("child-one", "object", "label")
	if len(next.PrefabInstances) != 2 || next.PrefabInstances[0].IDs.Objects[newNestedSourceID] == "" || next.PrefabInstances[1].IDs.Objects[newNestedSourceID] == "" || next.PrefabInstances[0].IDs.Objects[childRootSource] != childActorID {
		t.Fatal("nested source update did not retain stable IDs and allocate new IDs in every parent instance")
	}
	view, err = next.resolvePrefabLevel("a")
	if err != nil {
		t.Fatal(err)
	}
	if got := prefabCoreObject(t, view.Scene, childActorID).Color; got != "#0000ff" {
		t.Fatalf("editing a nested source did not propagate: color=%s", got)
	}
	if got := prefabCoreObject(t, view.Scene, next.PrefabInstances[0].IDs.Objects[newNestedSourceID]).ParentID; got != childActorID {
		t.Fatalf("new nested source member was not expanded under its source parent: %s", got)
	}
	viewB, err := next.resolvePrefabLevel("b")
	if err != nil {
		t.Fatal(err)
	}
	if got := prefabCoreObject(t, viewB.Scene, next.PrefabInstances[1].IDs.Objects[newNestedSourceID]).ParentID; got != next.PrefabInstances[1].IDs.Objects[childRootSource] {
		t.Fatalf("nested source update was not propagated to the second parent instance: parent=%s", got)
	}
	rootIDs := []string{next.PrefabInstances[0].IDs.Objects["frame"], next.PrefabInstances[1].IDs.Objects["frame"]}
	childActorIDs := []string{next.PrefabInstances[0].IDs.Objects[childRootSource], next.PrefabInstances[1].IDs.Objects[childRootSource]}
	unlinkedDefinition := clonePrefabs(next.Prefabs)[1]
	unlinkedDefinition.Nested = nil
	unlinked, _ := prefabAuthorCommand(t, next, PrefabCommand{Type: "prefabUpdate", Definition: &unlinkedDefinition})
	for i, levelID := range []string{"a", "b"} {
		view, err := unlinked.resolvePrefabLevel(levelID)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := view.Objects[childActorIDs[i]]; ok || unlinked.PrefabInstances[i].IDs.Objects["frame"] != rootIDs[i] {
			t.Fatalf("removing a nested link removed the parent identity or left child members in level %s", levelID)
		}
	}
	if err := unlinked.deletePrefabDefinition(child.ID, false); err != nil {
		t.Fatalf("unlinked child source could not be removed from the library: %v", err)
	}
}

func TestNestedPrefabCompositionRejectsOverDepthAndExpandedObjectLimit(t *testing.T) {
	makeDefinition := func(id string) PrefabDefinition {
		return PrefabDefinition{ID: id, Name: id, RootID: "root", Objects: []Object{{ID: "root", Name: "root", Type: "entity", Scale: 1, Components: &Components{}}}, Inputs: PrefabInputs{Actors: []PrefabActorInput{}, Variables: []PrefabVariableInput{}, Signals: []PrefabSignalInput{}, Portals: []PrefabPortalInput{}}}
	}
	p := prefabCoreProject(t)
	p.PrefabInstances = []PrefabInstance{}
	p.Prefabs = []PrefabDefinition{makeDefinition("depth-0")}
	for depth := 1; depth < 9; depth++ {
		definition := makeDefinition(fmt.Sprintf("depth-%d", depth))
		definition.Nested = []PrefabNestedInstance{{ID: "nested", PrefabID: fmt.Sprintf("depth-%d", depth-1), ParentID: "root", Placement: PrefabPlacement{Scale: 1}}}
		p.Prefabs = append(p.Prefabs, definition)
	}
	if p.validate() == nil {
		t.Fatal("nine-level nested composition was accepted")
	}

	child := makeDefinition("child-large")
	for i := 0; i < 63; i++ {
		child.Objects = append(child.Objects, Object{ID: fmt.Sprintf("child-%d", i), Name: "child", Type: "entity", ParentID: "root", Scale: 1, Components: &Components{}})
	}
	parent := makeDefinition("parent-large")
	parent.Nested = []PrefabNestedInstance{{ID: "nested", PrefabID: child.ID, ParentID: "root", Placement: PrefabPlacement{Scale: 1}}}
	p.Prefabs = []PrefabDefinition{child, parent}
	if p.validate() == nil {
		t.Fatal("expanded composition with 65 objects was accepted")
	}
}

func TestNestedPrefabExpansionStopsAtSharedObjectBudget(t *testing.T) {
	makeDefinition := func(id string) PrefabDefinition {
		return PrefabDefinition{ID: id, Name: id, RootID: "root", Objects: []Object{{ID: "root", Name: "root", Type: "entity", Scale: 1, Components: &Components{}}}, Inputs: PrefabInputs{Actors: []PrefabActorInput{}, Variables: []PrefabVariableInput{}, Signals: []PrefabSignalInput{}, Portals: []PrefabPortalInput{}}}
	}
	definitions := make([]PrefabDefinition, 8)
	for depth := range definitions {
		definitions[depth] = makeDefinition(fmt.Sprintf("wide-%d", depth))
		if depth == 0 {
			continue
		}
		for ref := 0; ref < maxPrefabObjects; ref++ {
			definitions[depth].Nested = append(definitions[depth].Nested, PrefabNestedInstance{
				ID: fmt.Sprintf("nested-%d-%d", depth, ref), PrefabID: definitions[depth-1].ID, ParentID: "root", Placement: PrefabPlacement{Scale: 1},
			})
		}
	}
	// Put the deepest definition first so validation must reject the most
	// expensive root expansion before checking smaller definitions individually.
	for left, right := 0, len(definitions)-1; left < right; left, right = left+1, right-1 {
		definitions[left], definitions[right] = definitions[right], definitions[left]
	}
	p := prefabCoreProject(t)
	p.Prefabs = definitions
	p.PrefabInstances = []PrefabInstance{}
	p.PrefabRuleOrders = map[string][]PrefabRuleSlot{}
	if err := p.validate(); err == nil || !strings.Contains(err.Error(), "전체 액터는") {
		t.Fatalf("oversized repeated-reference composition was not rejected at expansion: %v", err)
	}
}

func TestNestedPrefabWireRejectsParentIDInsidePlacement(t *testing.T) {
	for _, raw := range []string{
		`{"id":"nested","prefabId":"child","parentId":"assembly","placement":{"x":0,"y":0,"z":0,"scale":1,"parentId":""}}`,
		`{"id":"nested","prefabId":"child","parentId":"assembly","placement":{"x":0,"y":0,"z":0,"scale":1,"parentId":"assembly"}}`,
	} {
		var nested PrefabNestedInstance
		if err := json.Unmarshal([]byte(raw), &nested); err == nil || !strings.Contains(err.Error(), "parentId") {
			t.Fatalf("nested placement with forbidden parentId was accepted: %s (%v)", raw, err)
		}
	}
}

func ptrPrefabBindings(value PrefabBindings) *PrefabBindings { return &value }

func TestNestedPrefabCompositionRejectsCyclesInputsAndMissingParents(t *testing.T) {
	p := prefabCoreProject(t)
	p.PrefabInstances = []PrefabInstance{}
	child := clonePrefabs(p.Prefabs)[0]
	child.ID = "child-kit"
	child.Inputs = PrefabInputs{Actors: []PrefabActorInput{}, Variables: []PrefabVariableInput{}, Signals: []PrefabSignalInput{}, Portals: []PrefabPortalInput{}}
	child.Objects[0].Portal = nil
	child.Logic = nil
	parent := PrefabDefinition{ID: "parent-kit", Name: "조립체", RootID: "frame", Objects: []Object{{ID: "frame", Name: "틀", Type: "entity", Scale: 1, Components: &Components{}}}, Inputs: PrefabInputs{Actors: []PrefabActorInput{}, Variables: []PrefabVariableInput{}, Signals: []PrefabSignalInput{}, Portals: []PrefabPortalInput{}}, Nested: []PrefabNestedInstance{{ID: "child-one", PrefabID: child.ID, ParentID: "missing", Placement: PrefabPlacement{Scale: 1}}}}
	p.Prefabs = []PrefabDefinition{child, parent}
	if p.validate() == nil {
		t.Fatal("missing parent object was accepted")
	}
	parent.Nested[0].ParentID = "frame"
	parent.ID = "frame"
	p.Prefabs = []PrefabDefinition{child, parent}
	if err := p.validate(); err != nil {
		t.Fatalf("a legal object ID matching its definition ID was rejected: %v", err)
	}
	deleteAttempt := p.editable()
	if err := deleteAttempt.deletePrefabDefinition(child.ID, false); err == nil {
		t.Fatal("a child prefab referenced by a parent was deleted")
	}
	child.Nested = []PrefabNestedInstance{{ID: "back", PrefabID: parent.ID, ParentID: child.RootID, Placement: PrefabPlacement{Scale: 1}}}
	p.Prefabs = []PrefabDefinition{child, parent}
	if p.validate() == nil {
		t.Fatal("recursive nested prefab graph was accepted")
	}
	child.Nested = nil
	for _, inputs := range []PrefabInputs{
		{Actors: []PrefabActorInput{{ID: "external", Name: "외부 액터"}}, Variables: []PrefabVariableInput{}, Signals: []PrefabSignalInput{}, Portals: []PrefabPortalInput{}},
		{Actors: []PrefabActorInput{}, Variables: []PrefabVariableInput{{ID: "external", Name: "외부 변수", Type: "number"}}, Signals: []PrefabSignalInput{}, Portals: []PrefabPortalInput{}},
		{Actors: []PrefabActorInput{}, Variables: []PrefabVariableInput{}, Signals: []PrefabSignalInput{{ID: "external", Name: "외부 신호", Type: "none"}}, Portals: []PrefabPortalInput{}},
		{Actors: []PrefabActorInput{}, Variables: []PrefabVariableInput{}, Signals: []PrefabSignalInput{}, Portals: []PrefabPortalInput{{ID: "external", Name: "외부 포탈"}}},
	} {
		child.Inputs = inputs
		p.Prefabs = []PrefabDefinition{child, parent}
		if p.validate() == nil {
			t.Fatalf("nested prefab with external input was accepted: %+v", inputs)
		}
	}
	child.Inputs = PrefabInputs{Actors: []PrefabActorInput{}, Variables: []PrefabVariableInput{}, Signals: []PrefabSignalInput{}, Portals: []PrefabPortalInput{}}
	zeroScale3 := Vector3{0, 1, 1}
	for _, placement := range []PrefabPlacement{{X: 65, Scale: 1}, {Scale: .1}, {Scale: 1, Scale3: &zeroScale3}} {
		parent.Nested[0].Placement = placement
		p.Prefabs = []PrefabDefinition{child, parent}
		if p.validate() == nil {
			t.Fatalf("invalid nested prefab placement was accepted: %+v", placement)
		}
	}
}

func prefabCoreObject(t *testing.T, s Scene, id string) Object {
	t.Helper()
	for _, o := range s.Objects {
		if o.ID == id {
			return o
		}
	}
	t.Fatalf("missing object %s", id)
	return Object{}
}
func prefabCoreRule(t *testing.T, s Scene, id string) LogicRule {
	t.Helper()
	if s.Logic != nil {
		for _, r := range s.Logic.Rules {
			if r.ID == id {
				return r
			}
		}
	}
	t.Fatalf("missing rule %s", id)
	return LogicRule{}
}

func TestPrefabCoreResolveSharedDefinitionsAndReferences(t *testing.T) {
	p := prefabCoreProject(t)
	before, _ := json.Marshal(p)
	result, views, err := p.resolvePrefabProject()
	if err != nil {
		t.Fatal(err)
	}
	if result.Version != 10 || result.Prefabs != nil || result.PrefabInstances != nil {
		t.Fatal("compiler leaked authored prefabs")
	}
	if len(result.Levels) != 2 || len(views["a"].Scene.Objects) != 6 || len(views["b"].Scene.Objects) != 6 {
		t.Fatal("wrong expansion")
	}
	for _, in := range p.PrefabInstances {
		s := views[in.LevelID].Scene
		root := prefabCoreObject(t, s, in.ID+"_door")
		child := prefabCoreObject(t, s, in.ID+"_sensor")
		if root.X != in.Placement.X || child.ParentID != root.ID || root.Portal.ActorID != "arrival" {
			t.Fatal("placement/hierarchy/portal not reconnected")
		}
		rule := prefabCoreRule(t, s, in.ID+"_enter")
		if rule.Event.Source != child.ID || rule.Actions[0].Variable != "level:"+in.ID+"_count" || rule.Actions[1].Variable != "game:score" || rule.Actions[3].Name != "external" || rule.Actions[4].Function != in.ID+"_animate" {
			t.Fatal("typed references not reconnected")
		}
		if rule.Actions[4].Name != "binding:task-name-is-literal" {
			t.Fatal("task name was rewritten")
		}
		pulse := prefabCoreRule(t, s, in.ID+"_pulse")
		if pulse.Event.Name != in.ID+"_pulse" || pulse.Actions[0].Variable != "entity:"+in.ID+"_door:state" || string(pulse.Actions[1].Text) != `"sensor"` {
			t.Fatal("private signal/entity refs/literal changed")
		}
		owner := views[in.LevelID].Objects[root.ID]
		if owner.InstanceID != in.ID || owner.SourceID != "door" || owner.Kind != "object" {
			t.Fatal("ownership index missing")
		}
	}
	after, _ := json.Marshal(p)
	if string(before) != string(after) {
		t.Fatal("resolver mutated source")
	}
	again, _, err := p.resolvePrefabProject()
	if err != nil {
		t.Fatal(err)
	}
	a, _ := json.Marshal(result)
	b, _ := json.Marshal(again)
	if string(a) != string(b) {
		t.Fatal("resolution is not deterministic")
	}
	if err := result.validate(); err != nil {
		t.Fatalf("compiled project invalid: %v", err)
	}
}

func TestPrefabHingeReferencesRemapPerInstance(t *testing.T) {
	p := prefabCoreProject(t)
	p.Version = gameProjectHingeVersion
	p.ComponentTypes = []ComponentTypeDefinition{}
	d := &p.Prefabs[0]
	d.Objects = append(d.Objects, Object{ID: "leaf", Name: "문짝", Type: "entity", ParentID: "door", Scale: 1, Components: &Components{
		Collider: &ColliderComponent{Kind: "dynamic", Shape: "box", Mass: 1, Friction: .5, Size: Vector3{1, 1, 1}},
		Hinge:    &HingeComponent{ConnectedTo: "frame", Axis: Vector3{0, 1, 0}, ConnectedAxis: Vector3{0, 1, 0}, MaxForce: 500},
	}})
	d.Objects = append(d.Objects, Object{ID: "frame", Name: "문틀", Type: "entity", ParentID: "door", Scale: 1, Components: &Components{
		Collider: &ColliderComponent{Kind: "static", Shape: "box", Mass: 1, Friction: .5, Size: Vector3{1, 1, 1}},
	}})
	for i := range p.PrefabInstances {
		p.PrefabInstances[i].IDs.Objects["leaf"] = p.PrefabInstances[i].ID + "_leaf"
		p.PrefabInstances[i].IDs.Objects["frame"] = p.PrefabInstances[i].ID + "_frame"
	}

	_, views, err := p.resolvePrefabProject()
	if err != nil {
		t.Fatalf("resolve prefab hinges: %v", err)
	}
	for _, in := range p.PrefabInstances {
		door := prefabCoreObject(t, views[in.LevelID].Scene, in.ID+"_leaf")
		if got, want := door.Components.Hinge.ConnectedTo, in.ID+"_frame"; got != want {
			t.Fatalf("instance %s hinge targets %q, want its own member %q", in.ID, got, want)
		}
	}
	compiled, err := p.compileRuntimeLevel("a")
	if err != nil {
		t.Fatalf("compile prefab hinge runtime: %v", err)
	}
	for _, in := range p.PrefabInstances {
		if in.LevelID != "a" {
			continue
		}
		leaf := prefabCoreObject(t, compiled.Scene, in.ID+"_leaf")
		if got, want := leaf.Components.Hinge.ConnectedTo, in.ID+"_frame"; got != want {
			t.Fatalf("compiled instance %s hinge targets %q, want %q", in.ID, got, want)
		}
	}

	edit := clonePrefabProject(p)
	edit.PrefabInstances[0].Overrides = []PrefabOverride{{Kind: "object", SourceID: "leaf", Path: []string{"components", "hinge", "connectedTo"}, Value: json.RawMessage(`"a0_frame"`)}}
	applied, _, err := edit.editPrefab(PrefabCommand{Type: "prefabApply", LevelID: "a", InstanceID: edit.PrefabInstances[0].ID})
	if err != nil {
		t.Fatalf("apply remapped hinge override: %v", err)
	}
	if got := prefabCoreObject(t, Scene{Objects: applied.Prefabs[0].Objects}, "leaf").Components.Hinge.ConnectedTo; got != "frame" {
		t.Fatalf("applied hinge override stored %q, want source member ID frame", got)
	}
}

func TestPrefabHingeExternalInputRequiresBodyCapability(t *testing.T) {
	p := prefabCoreProject(t)
	p.Version = gameProjectHingeVersion
	p.ComponentTypes = []ComponentTypeDefinition{}
	d := clonePrefabs(p.Prefabs)[0]
	d.Inputs.Actors = append(d.Inputs.Actors, PrefabActorInput{ID: "frame", Name: "문틀 입력", Requires: []string{"collider"}})
	d.Objects = append(d.Objects, Object{ID: "leaf", Name: "문짝", Type: "entity", ParentID: "door", Scale: 1, Components: &Components{
		Collider: &ColliderComponent{Kind: "dynamic", Shape: "box", Mass: 1, Friction: .5, Size: Vector3{1, 1, 1}},
		Hinge:    &HingeComponent{ConnectedTo: "binding:frame", Axis: Vector3{0, 1, 0}, ConnectedAxis: Vector3{0, 1, 0}, MaxForce: 500},
	}})
	err := validatePrefabDefinition(d, assetCatalog{byID: map[string]*Asset{}}, p.ProjectFunctions, &AuthoringContext{ProjectVersion: p.Version, ComponentTypes: p.ComponentTypes})
	if err == nil || !strings.Contains(err.Error(), "body 기능이 필요합니다") {
		t.Fatalf("collider-only external hinge input was not rejected consistently: %v", err)
	}
}

func TestPrefabBehaviorElevenCompilesWorldImpulse(t *testing.T) {
	p := prefabCoreProject(t)
	p.Version = gameProjectFormatVersion
	p.Prefabs[0].Logic.Version = 11
	p.Prefabs[0].Logic.StateMachines = []LogicStateMachine{}
	p.Prefabs[0].Objects = append(p.Prefabs[0].Objects, Object{ID: "ball", Name: "공", Type: "entity", Scale: 1, ParentID: "door", Components: &Components{
		Render:   &RenderComponent{Shape: "sphere"},
		Collider: &ColliderComponent{Kind: "dynamic", Shape: "sphere", Mass: 1, Friction: .5, Bounce: 0, Size: Vector3{1, 1, 1}},
	}})
	for i := range p.PrefabInstances {
		p.PrefabInstances[i].IDs.Objects["ball"] = p.PrefabInstances[i].ID + "_ball"
	}
	p.Prefabs[0].Logic.Rules[0].Actions = append(p.Prefabs[0].Logic.Rules[0].Actions,
		LogicAction{Type: "impulse", Target: json.RawMessage(`{"kind":"actor","actor":"ball"}`), Value: json.RawMessage(`[4,0,0]`)})
	compiled, err := p.compileRuntimeLevel("a")
	if err != nil {
		t.Fatalf("compile v11 prefab impulse: %v", err)
	}
	var envelope struct {
		Logic json.RawMessage `json:"logic"`
	}
	if err := json.Unmarshal(compiled.Behavior, &envelope); err != nil {
		t.Fatal(err)
	}
	var logic GameplayLogic
	if err := json.Unmarshal(envelope.Logic, &logic); err != nil {
		t.Fatal(err)
	}
	found := false
	if err := walkLogicActions(&logic, func(action LogicAction) error {
		found = found || action.Type == "impulse"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if logic.Version != 7 || !found {
		t.Fatalf("runtime prefab lost impulse action (version %d, found %t)", logic.Version, found)
	}
}

func TestPrefabBehaviorTwelveCompilesWorldLinearVelocity(t *testing.T) {
	p := prefabCoreProject(t)
	p.Version = gameProjectFormatVersion
	p.Prefabs[0].Logic.Version = 12
	p.Prefabs[0].Logic.StateMachines = []LogicStateMachine{}
	p.Prefabs[0].Objects = append(p.Prefabs[0].Objects, Object{ID: "ball", Name: "공", Type: "entity", Scale: 1, ParentID: "door", Components: &Components{
		Render:   &RenderComponent{Shape: "sphere"},
		Collider: &ColliderComponent{Kind: "dynamic", Shape: "sphere", Mass: 1, Friction: .5, Bounce: 0, Size: Vector3{1, 1, 1}},
	}})
	for i := range p.PrefabInstances {
		p.PrefabInstances[i].IDs.Objects["ball"] = p.PrefabInstances[i].ID + "_ball"
	}
	p.Prefabs[0].Logic.Rules[0].Actions = append(p.Prefabs[0].Logic.Rules[0].Actions,
		LogicAction{Type: "setVelocity", Target: json.RawMessage(`{"kind":"actor","actor":"ball"}`), Value: json.RawMessage(`[3,0,0]`)})
	compiled, err := p.compileRuntimeLevel("a")
	if err != nil {
		t.Fatalf("compile v12 prefab setVelocity: %v", err)
	}
	var envelope struct {
		Logic json.RawMessage `json:"logic"`
	}
	if err := json.Unmarshal(compiled.Behavior, &envelope); err != nil {
		t.Fatal(err)
	}
	var logic GameplayLogic
	if err := json.Unmarshal(envelope.Logic, &logic); err != nil {
		t.Fatal(err)
	}
	found := false
	if err := walkLogicActions(&logic, func(action LogicAction) error {
		found = found || action.Type == "setVelocity"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if logic.Version != 7 || !found {
		t.Fatalf("runtime prefab lost setVelocity action (version %d, found %t)", logic.Version, found)
	}
}

func TestPrefabBehaviorThirteenCompilesWorldAngularVelocity(t *testing.T) {
	p := prefabCoreProject(t)
	p.Version = gameProjectFormatVersion
	p.Prefabs[0].Logic.Version = 13
	p.Prefabs[0].Logic.StateMachines = []LogicStateMachine{}
	p.Prefabs[0].Objects = append(p.Prefabs[0].Objects, Object{ID: "ball", Name: "공", Type: "entity", Scale: 1, ParentID: "door", Components: &Components{
		Render:   &RenderComponent{Shape: "sphere"},
		Collider: &ColliderComponent{Kind: "dynamic", Shape: "sphere", Mass: 1, Friction: .5, Bounce: 0, Size: Vector3{1, 1, 1}},
	}})
	for i := range p.PrefabInstances {
		p.PrefabInstances[i].IDs.Objects["ball"] = p.PrefabInstances[i].ID + "_ball"
	}
	p.Prefabs[0].Logic.Rules[0].Actions = append(p.Prefabs[0].Logic.Rules[0].Actions,
		LogicAction{Type: "setAngularVelocity", Target: json.RawMessage(`{"kind":"actor","actor":"ball"}`), Value: json.RawMessage(`[0,90,0]`)})
	compiled, err := p.compileRuntimeLevel("a")
	if err != nil {
		t.Fatalf("compile v13 prefab setAngularVelocity: %v", err)
	}
	var envelope struct {
		Logic json.RawMessage `json:"logic"`
	}
	if err := json.Unmarshal(compiled.Behavior, &envelope); err != nil {
		t.Fatal(err)
	}
	var logic GameplayLogic
	if err := json.Unmarshal(envelope.Logic, &logic); err != nil {
		t.Fatal(err)
	}
	found := false
	if err := walkLogicActions(&logic, func(action LogicAction) error {
		found = found || action.Type == "setAngularVelocity"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if logic.Version != 7 || !found {
		t.Fatalf("runtime prefab lost setAngularVelocity action (version %d, found %t)", logic.Version, found)
	}
}

func TestPrefabBehaviorFourteenCompilesUpdateForce(t *testing.T) {
	p := prefabCoreProject(t)
	p.Version = gameProjectFormatVersion
	p.Prefabs[0].Logic.Version = 14
	p.Prefabs[0].Logic.StateMachines = []LogicStateMachine{}
	p.Prefabs[0].Logic.Rules[0].Event = LogicEvent{Type: "update"}
	p.Prefabs[0].Objects = append(p.Prefabs[0].Objects, Object{ID: "ball", Name: "공", Type: "entity", Scale: 1, ParentID: "door", Components: &Components{
		Render:   &RenderComponent{Shape: "sphere"},
		Collider: &ColliderComponent{Kind: "dynamic", Shape: "sphere", Mass: 1, Friction: .5, Bounce: 0, Size: Vector3{1, 1, 1}},
	}})
	for i := range p.PrefabInstances {
		p.PrefabInstances[i].IDs.Objects["ball"] = p.PrefabInstances[i].ID + "_ball"
	}
	p.Prefabs[0].Logic.Rules[0].Actions = append(p.Prefabs[0].Logic.Rules[0].Actions,
		LogicAction{Type: "applyForce", Target: json.RawMessage(`{"kind":"actor","actor":"ball"}`), Value: json.RawMessage(`[4,0,0]`)})
	compiled, err := p.compileRuntimeLevel("a")
	if err != nil {
		t.Fatalf("compile v14 prefab update force: %v", err)
	}
	var envelope struct {
		Logic json.RawMessage `json:"logic"`
	}
	if err := json.Unmarshal(compiled.Behavior, &envelope); err != nil {
		t.Fatal(err)
	}
	var logic GameplayLogic
	if err := json.Unmarshal(envelope.Logic, &logic); err != nil {
		t.Fatal(err)
	}
	found := false
	if err := walkLogicActions(&logic, func(action LogicAction) error {
		found = found || action.Type == "applyForce"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	eventType := ""
	if len(logic.Rules) > 0 {
		eventType = logic.Rules[0].Event.Type
	}
	if logic.Version != 7 || !found || eventType != "update" {
		t.Fatalf("runtime prefab lost update/applyForce (version %d, event %q, found %t)", logic.Version, eventType, found)
	}
}

func TestPrefabBehaviorSixteenCompilesRespawnActions(t *testing.T) {
	p := prefabCoreProject(t)
	p.Version = gameProjectFormatVersion
	p.Prefabs[0].Logic.Version = 16
	p.Prefabs[0].Logic.StateMachines = []LogicStateMachine{}
	p.Prefabs[0].Logic.Rules[0].Actions = append(p.Prefabs[0].Logic.Rules[0].Actions,
		LogicAction{Type: "respawn", Target: json.RawMessage(`{"kind":"actor","actor":"sensor"}`)},
		LogicAction{Type: "setRespawnPoint", Target: json.RawMessage(`{"kind":"actor","actor":"sensor"}`)})
	compiled, err := p.compileRuntimeLevel("a")
	if err != nil {
		t.Fatalf("compile v16 prefab respawn actions: %v", err)
	}
	var envelope struct {
		Logic json.RawMessage `json:"logic"`
	}
	if err := json.Unmarshal(compiled.Behavior, &envelope); err != nil {
		t.Fatal(err)
	}
	var logic GameplayLogic
	if err := json.Unmarshal(envelope.Logic, &logic); err != nil {
		t.Fatal(err)
	}
	var target struct {
		Kind  string `json:"kind"`
		Actor string `json:"actor"`
	}
	targets := map[string]bool{}
	if err := walkLogicActions(&logic, func(action LogicAction) error {
		if action.Type == "respawn" || action.Type == "setRespawnPoint" {
			if err := json.Unmarshal(action.Target, &target); err != nil {
				return err
			}
			targets[target.Actor] = target.Kind == "actor"
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if logic.Version != 7 || len(targets) != 2 || !targets["a0_sensor"] || !targets["a1_sensor"] {
		t.Fatalf("runtime prefab lost respawn action target mapping (version %d, targets %+v)", logic.Version, targets)
	}
}

func TestPrefabImpulseInputsRequireBodyAndRejectControllers(t *testing.T) {
	p := prefabCoreProject(t)
	d := p.Prefabs[0]
	d.Logic.Version = 11
	d.Logic.StateMachines = []LogicStateMachine{}
	d.Logic.Rules[0].Actions = []LogicAction{{
		Type: "impulse", Target: json.RawMessage(`"binding:hero"`), Value: json.RawMessage(`[1,0,0]`),
	}}
	context := &AuthoringContext{ProjectVersion: 13}
	catalog := assetCatalog{byID: map[string]*Asset{}}
	d.Inputs.Actors[0].Requires = []string{"body"}
	if err := validatePrefabDefinition(d, catalog, p.ProjectFunctions, context); err != nil {
		t.Fatalf("body-only impulse input rejected: %v", err)
	}
	d.Inputs.Actors[0].Requires = []string{"collider"}
	if err := validatePrefabDefinition(d, catalog, p.ProjectFunctions, context); err != nil {
		t.Fatalf("collider impulse input rejected: %v", err)
	}
	for _, requirements := range [][]string{nil, {"controller"}, {"collider", "controller"}} {
		d.Inputs.Actors[0].Requires = requirements
		if err := validatePrefabDefinition(d, catalog, p.ProjectFunctions, context); err == nil {
			t.Fatalf("impulse input with requirements %v was accepted", requirements)
		}
	}
}

func TestPrefabCoreLeafOverridesInheritAndRemainLocal(t *testing.T) {
	p := prefabCoreProject(t)
	p.PrefabInstances[0].Overrides = []PrefabOverride{{Kind: "object", SourceID: "door", Path: []string{"color"}, Value: json.RawMessage(`"#00ff00"`)}, {Kind: "object", SourceID: "sensor", Path: []string{"components", "render", "shape"}, Value: json.RawMessage(`"sphere"`)}, {Kind: "variable", SourceID: "level:count", Path: []string{"initial"}, Value: json.RawMessage(`9`)}, {Kind: "rule", SourceID: "pulse", Path: []string{"actions"}, Value: json.RawMessage(`[{"type":"message","text":"local"}]`)}}
	p.Prefabs[0].Objects[0].Name = "원본 변경"
	p.Prefabs[0].Objects[0].Color = "#0000ff"
	p.Prefabs[0].Objects[1].Components.Trigger.Size = Vector3{2, 2, 2}
	p.Prefabs[0].Logic.Variables[0].Initial = json.RawMessage(`3`)
	_, views, err := p.resolvePrefabProject()
	if err != nil {
		t.Fatal(err)
	}
	a := prefabCoreObject(t, views["a"].Scene, "a0_door")
	b := prefabCoreObject(t, views["b"].Scene, "b0_door")
	if a.Color != "#00ff00" || b.Color != "#0000ff" || a.Name != "원본 변경" || a.X != 0 {
		t.Fatal("source inheritance/local override failed")
	}
	child := prefabCoreObject(t, views["a"].Scene, "a0_sensor")
	if child.Components.Render.Shape != "sphere" || child.Components.Trigger.Size[0] != 2 {
		t.Fatal("leaf override shadowed unrelated source field")
	}
	if views["a"].Scene.Logic.Variables[1].Initial[0] != '9' || views["b"].Scene.Logic.Variables[1].Initial[0] != '3' {
		t.Fatal("variable override propagation failed")
	}
	if string(prefabCoreRule(t, views["a"].Scene, "a0_pulse").Actions[0].Text) != `"local"` || prefabCoreRule(t, views["b"].Scene, "b0_pulse").Actions[0].Type != "set" {
		t.Fatal("rule override was not local")
	}
	p.PrefabInstances[0].Overrides = []PrefabOverride{}
	_, views, err = p.resolvePrefabProject()
	if err != nil {
		t.Fatal(err)
	}
	if prefabCoreObject(t, views["a"].Scene, "a0_door").Color != "#0000ff" {
		t.Fatal("revert did not inherit source")
	}
}
func TestPrefabCoreRejectsInvalidIDsBindingsOverridesAndLegacy(t *testing.T) {
	cases := map[string]func(*GameProject){
		"missing object map":       func(p *GameProject) { delete(p.PrefabInstances[0].IDs.Objects, "sensor") },
		"extra map":                func(p *GameProject) { p.PrefabInstances[0].IDs.Objects["phantom"] = "phantom" },
		"duplicate effective IDs":  func(p *GameProject) { p.PrefabInstances[1].IDs.Objects["door"] = "a0_door" },
		"wrong variable owner":     func(p *GameProject) { p.PrefabInstances[0].IDs.Variables["entity:door:state"] = "entity:a1_door:state" },
		"untyped signal collision": func(p *GameProject) { p.PrefabInstances[1].IDs.Signals["pulse"] = "a0_pulse" },
		"missing binding":          func(p *GameProject) { delete(p.PrefabInstances[0].Bindings.Variables, "score") },
		"extra binding":            func(p *GameProject) { p.PrefabInstances[0].Bindings.Actors["phantom"] = "player" },
		"wrong actor capability":   func(p *GameProject) { p.PrefabInstances[0].Bindings.Actors["hero"] = "arrival" },
		"wrong variable type":      func(p *GameProject) { p.Prefabs[0].Inputs.Variables[0].Type = "string" },
		"wrong signal type":        func(p *GameProject) { p.Prefabs[0].Inputs.Signals[0].Type = "string" },
		"missing destination":      func(p *GameProject) { p.PrefabInstances[0].Bindings.Portals["exit"] = Portal{LevelID: "missing"} },
		"destination nongate": func(p *GameProject) {
			p.PrefabInstances[0].Bindings.Portals["exit"] = Portal{LevelID: "b", ActorID: "player"}
		},
		"legacy semantics": func(p *GameProject) { p.Levels[0].Scene.Logic.Version = 2; p.Levels[0].Scene.Logic.Functions = nil },
		"unknown field": func(p *GameProject) {
			p.PrefabInstances[0].Overrides = []PrefabOverride{{Kind: "object", SourceID: "sensor", Path: []string{"extra"}, Value: json.RawMessage(`1`)}}
		},
		"array index": func(p *GameProject) {
			p.PrefabInstances[0].Overrides = []PrefabOverride{{Kind: "rule", SourceID: "pulse", Path: []string{"actions", "0", "type"}, Value: json.RawMessage(`"message"`)}}
		},
		"null value": func(p *GameProject) {
			p.PrefabInstances[0].Overrides = []PrefabOverride{{Kind: "object", SourceID: "sensor", Path: []string{"components"}, Value: json.RawMessage(`null`)}}
		},
		"nested null": func(p *GameProject) {
			p.PrefabInstances[0].Overrides = []PrefabOverride{{Kind: "object", SourceID: "sensor", Path: []string{"components"}, Value: json.RawMessage(`{"render":null}`)}}
		},
		"duplicate field": func(p *GameProject) {
			p.PrefabInstances[0].Overrides = []PrefabOverride{{Kind: "object", SourceID: "sensor", Path: []string{"components"}, Value: json.RawMessage(`{"render":{"shape":"box","shape":"sphere"}}`)}}
		},
		"id edit": func(p *GameProject) {
			p.PrefabInstances[0].Overrides = []PrefabOverride{{Kind: "object", SourceID: "sensor", Path: []string{"id"}, Value: json.RawMessage(`"new"`)}}
		},
		"variable scope edit": func(p *GameProject) {
			p.PrefabInstances[0].Overrides = []PrefabOverride{{Kind: "variable", SourceID: "level:count", Path: []string{"scope"}, Value: json.RawMessage(`"game"`)}}
		},
		"root placement edit": func(p *GameProject) {
			p.PrefabInstances[0].Overrides = []PrefabOverride{{Kind: "object", SourceID: "door", Path: []string{"x"}, Value: json.RawMessage(`1`)}}
		},
		"root remove": func(p *GameProject) {
			p.PrefabInstances[0].Overrides = []PrefabOverride{{Kind: "object", SourceID: "door", Path: []string{}, Remove: true}}
		},
		"dangling child remove": func(p *GameProject) {
			p.PrefabInstances[0].Overrides = []PrefabOverride{{Kind: "object", SourceID: "sensor", Path: []string{}, Remove: true}}
		},
		"overlapping paths reverse": func(p *GameProject) {
			p.PrefabInstances[0].Overrides = []PrefabOverride{{Kind: "object", SourceID: "sensor", Path: []string{"components", "render", "shape"}, Value: json.RawMessage(`"sphere"`)}, {Kind: "object", SourceID: "sensor", Path: []string{"components", "render"}, Remove: true}}
		},
		"stale override source": func(p *GameProject) {
			p.PrefabInstances[0].Overrides = []PrefabOverride{{Kind: "rule", SourceID: "deleted", Path: []string{"name"}, Value: json.RawMessage(`"orphan"`)}}
		},
		"ordinary reference not binding": func(p *GameProject) { p.Prefabs[0].Logic.Rules[0].Actions[1].Variable = "game:score" },
		"invalid source union":           func(p *GameProject) { p.Prefabs[0].Logic.Rules[0].Event.Seconds = 1 },
	}
	for name, edit := range cases {
		t.Run(name, func(t *testing.T) {
			p := prefabCoreProject(t)
			edit(&p)
			before, _ := json.Marshal(p)
			if _, _, err := p.resolvePrefabProject(); err == nil {
				t.Fatal("invalid source accepted")
			}
			after, _ := json.Marshal(p)
			if string(before) != string(after) {
				t.Fatal("failed resolve changed source")
			}
		})
	}
}
func TestPrefabCorePreservesOldFormatsAndCloneIsolation(t *testing.T) {
	p := prefabCoreProject(t)
	p.Version = 10
	p.Prefabs = nil
	p.PrefabInstances = nil
	p.PrefabRuleOrders = nil
	result, views, err := p.resolvePrefabProject()
	if err != nil {
		t.Fatal(err)
	}
	if result.Version != 10 || len(views["a"].Objects) != 0 {
		t.Fatal("legacy project changed")
	}
	p = prefabCoreProject(t)
	defs := clonePrefabs(p.Prefabs)
	instances := clonePrefabInstances(p.PrefabInstances)
	defs[0].Objects[1].Components.Trigger.Size[0] = 9
	defs[0].Logic.Rules[0].Actions[0].Value[0] = '9'
	defs[0].Inputs.Actors[0].Requires[0] = "body"
	instances[0].IDs.Objects["door"] = "mutated"
	instances[0].Bindings.Portals["exit"] = Portal{}
	if p.Prefabs[0].Objects[1].Components.Trigger.Size[0] != 1 || p.Prefabs[0].Logic.Rules[0].Actions[0].Value[0] != '1' || p.Prefabs[0].Inputs.Actors[0].Requires[0] != "controller" || p.PrefabInstances[0].IDs.Objects["door"] != "a0_door" || p.PrefabInstances[0].Bindings.Portals["exit"].LevelID != "b" {
		t.Fatal("deep clone aliases source")
	}
	_, views, err = p.resolvePrefabProject()
	if err != nil {
		t.Fatal(err)
	}
	views["a"].Scene.Objects[3].Components.Trigger.Size[0] = 8
	if p.Prefabs[0].Objects[1].Components.Trigger.Size[0] != 1 {
		t.Fatal("resolved object aliases definition")
	}
}
func TestPrefabCoreDefinitionReorderKeepsEffectiveIDs(t *testing.T) {
	p := prefabCoreProject(t)
	_, old, err := p.resolvePrefabProject()
	if err != nil {
		t.Fatal(err)
	}
	p.Prefabs[0].Objects[0], p.Prefabs[0].Objects[1] = p.Prefabs[0].Objects[1], p.Prefabs[0].Objects[0]
	_, next, err := p.resolvePrefabProject()
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"a0_door", "a0_sensor", "a1_door", "a1_sensor"} {
		if !reflect.DeepEqual(prefabCoreObject(t, old["a"].Scene, id), prefabCoreObject(t, next["a"].Scene, id)) {
			t.Fatal("reorder changed stable object", id)
		}
	}
}
func TestPrefabCoreRoundTripPortable(t *testing.T) {
	p := prefabCoreProject(t)
	raw, err := p.portable()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"prefabInstances"`) {
		t.Fatal("source metadata missing")
	}
	loaded, err := parseProject(raw)
	if err != nil {
		t.Fatal(err)
	}
	a, _, err := p.resolvePrefabProject()
	if err != nil {
		t.Fatal(err)
	}
	b, _, err := loaded.resolvePrefabProject()
	if err != nil {
		t.Fatal(err)
	}
	aa, _ := json.Marshal(a)
	bb, _ := json.Marshal(b)
	if string(aa) != string(bb) {
		t.Fatal("save/reopen changed effective project")
	}
}

func TestPrefabCoreLimitsAndExternalPrivateReferences(t *testing.T) {
	for name, edit := range map[string]func(*GameProject){
		"definition count": func(p *GameProject) { p.Prefabs = make([]PrefabDefinition, maxPrefabDefinitions+1) },
		"instance count":   func(p *GameProject) { p.PrefabInstances = make([]PrefabInstance, maxPrefabInstances+1) },
		"definition object count": func(p *GameProject) {
			for len(p.Prefabs[0].Objects) <= maxPrefabObjects {
				p.Prefabs[0].Objects = append(p.Prefabs[0].Objects, p.Prefabs[0].Objects[1])
			}
		},
		"input count":    func(p *GameProject) { p.Prefabs[0].Inputs.Actors = make([]PrefabActorInput, maxPrefabInputs+1) },
		"override count": func(p *GameProject) { p.PrefabInstances[0].Overrides = make([]PrefabOverride, maxPrefabOverrides+1) },
		"expanded object count": func(p *GameProject) {
			for n := len(p.Levels[0].Scene.Objects); n < 254; n++ {
				p.Levels[0].Scene.Objects = append(p.Levels[0].Scene.Objects, Object{ID: fmt.Sprintf("ordinary-%d", n), Name: "ordinary", Type: "gate", Scale: 1})
			}
		},
		"source embeds level assets": func(p *GameProject) { p.Levels[0].Scene.Assets = []Asset{{ID: "inline"}} },
	} {
		t.Run(name, func(t *testing.T) {
			p := prefabCoreProject(t)
			edit(&p)
			if _, _, err := p.resolvePrefabProject(); err == nil {
				t.Fatal("limit or ownership bypass accepted")
			}
		})
	}
	p := prefabCoreProject(t)
	p.Levels[0].Scene.Logic.Rules = append(p.Levels[0].Scene.Logic.Rules, LogicRule{ID: "external-listener", Name: "외부 참조", Event: LogicEvent{Type: "signal", Name: "a0_pulse"}, Conditions: []LogicCondition{}, Actions: []LogicAction{{Type: "visible", Target: json.RawMessage(`"a0_sensor"`), Enabled: json.RawMessage(`true`)}}})
	if _, _, err := p.resolvePrefabProject(); err != nil {
		t.Fatalf("ordinary references to instance members rejected: %v", err)
	}
}
