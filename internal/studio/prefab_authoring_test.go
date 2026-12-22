package studioapp

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func prefabAuthorCommand(t *testing.T, p GameProject, req PrefabCommand) (GameProject, string) {
	t.Helper()
	if req.LevelID == "" {
		req.LevelID = "a"
	}
	next, selection, err := p.editPrefab(req)
	if err != nil {
		t.Fatal(err)
	}
	return next, selection
}
func prefabAuthorReject(t *testing.T, p GameProject, req PrefabCommand) {
	t.Helper()
	if req.LevelID == "" {
		req.LevelID = "a"
	}
	before, _ := json.Marshal(p)
	if _, _, err := p.editPrefab(req); err == nil {
		t.Fatalf("invalid command accepted: %+v", req)
	}
	after, _ := json.Marshal(p)
	if string(before) != string(after) {
		t.Fatal("rejected command mutated its source")
	}
}
func prefabAuthorEffective(t *testing.T, p GameProject) GameProject {
	t.Helper()
	next, _, err := p.resolvePrefabProject()
	if err != nil {
		t.Fatal(err)
	}
	for i := range next.Levels {
		s := &next.Levels[i].Scene
		slices.SortFunc(s.Objects, func(a, b Object) int { return strings.Compare(a.ID, b.ID) })
		if s.Logic != nil {
			slices.SortFunc(s.Logic.Variables, func(a, b LogicVariable) int { return strings.Compare(a.key(), b.key()) })
			slices.SortFunc(s.Logic.Signals, func(a, b LogicSignal) int { return strings.Compare(a.Name, b.Name) })
			slices.SortFunc(s.Logic.Functions, func(a, b LogicFunction) int { return strings.Compare(a.ID, b.ID) })
		}
	}
	return next
}
func TestPrefabAuthorPlaceUpdateBindAndStableIDs(t *testing.T) {
	p := prefabCoreProject(t)
	before, _ := json.Marshal(p)
	bindings := clonePrefabInstances(p.PrefabInstances[:1])[0].Bindings
	next, selection := prefabAuthorCommand(t, p, PrefabCommand{Type: "prefabPlace", PrefabID: "door-kit", Placement: &PrefabPlacement{X: 7, Z: 2, Scale: 1}, Bindings: &bindings})
	if len(next.PrefabInstances) != 5 || selection == "" || next.PrefabInstances[4].IDs.Objects["door"] != selection {
		t.Fatal("placement or selection missing")
	}
	after, _ := json.Marshal(p)
	if string(before) != string(after) {
		t.Fatal("place mutated source")
	}
	in := next.PrefabInstances[4]
	if in.IDs.Objects["door"] == "a0_door" || len(in.ID) > 64 || len(selection) > 64 {
		t.Fatal("identities collide or exceed grammar")
	}
	view, err := next.resolvePrefabLevel("a")
	if err != nil {
		t.Fatal(err)
	}
	if prefabCoreObject(t, view.Scene, selection).X != 7 {
		t.Fatal("placement ignored")
	}
	d := clonePrefabs(next.Prefabs)[0]
	d.Objects[0].Color = "#0000ff"
	d.Objects = append(d.Objects, Object{ID: "ornament", Name: "새 표시", Type: "lamp", ParentID: "door", Scale: 1, Y: 2})
	next2, _ := prefabAuthorCommand(t, next, PrefabCommand{Type: "prefabUpdate", Definition: &d})
	for i, old := range next.PrefabInstances {
		current := next2.PrefabInstances[i]
		if current.IDs.Objects["door"] != old.IDs.Objects["door"] || current.IDs.Objects["ornament"] == "" || current.Placement != old.Placement {
			t.Fatal("source update changed stable placement/IDs")
		}
	}
	oldID := next2.PrefabInstances[4].IDs.Objects["ornament"]
	d = clonePrefabs(next2.Prefabs)[0]
	slices.Reverse(d.Objects)
	next3, _ := prefabAuthorCommand(t, next2, PrefabCommand{Type: "prefabUpdate", Definition: &d})
	if next3.PrefabInstances[4].IDs.Objects["ornament"] != oldID {
		t.Fatal("source array reorder allocated new identities")
	}
	bindings.Portals["exit"] = Portal{LevelID: "b", ActorID: "b0_door"}
	bound, _ := prefabAuthorCommand(t, next3, PrefabCommand{Type: "prefabBind", InstanceID: in.ID, Bindings: &bindings})
	view, err = bound.resolvePrefabLevel("a")
	if err != nil {
		t.Fatal(err)
	}
	if prefabCoreObject(t, view.Scene, selection).Portal.ActorID != "b0_door" {
		t.Fatal("binding did not target resolved prefab gate")
	}
	bindings.Actors["hero"] = "arrival"
	prefabAuthorReject(t, bound, PrefabCommand{Type: "prefabBind", InstanceID: in.ID, Bindings: &bindings})
}

func TestPrefabCapturePreservesWholeChildInstanceAsNestedSource(t *testing.T) {
	p := prefabCoreProject(t)
	child := PrefabDefinition{ID: "static-child", Name: "장식 묶음", RootID: "piece", Objects: []Object{{ID: "piece", Name: "장식", Type: "entity", Scale: 1, Components: &Components{Render: &RenderComponent{Shape: "box"}}}}, Inputs: PrefabInputs{Actors: []PrefabActorInput{}, Variables: []PrefabVariableInput{}, Signals: []PrefabSignalInput{}, Portals: []PrefabPortalInput{}}, Logic: &GameplayLogic{Version: 6, Variables: []LogicVariable{{ID: "count", Name: "횟수", Scope: "level", Type: "number", Initial: json.RawMessage(`0`)}}, Signals: []LogicSignal{}, Functions: []LogicFunction{}, Rules: []LogicRule{{ID: "activate", Name: "활성화", Event: LogicEvent{Type: "start"}, Conditions: []LogicCondition{}, Actions: []LogicAction{{Type: "add", Variable: "level:count", Value: json.RawMessage(`1`)}}, Once: false}}}}
	p.Prefabs = []PrefabDefinition{child}
	p.PrefabInstances = []PrefabInstance{}
	p.Levels[0].Scene.Objects = append(p.Levels[0].Scene.Objects, Object{ID: "assembly", Name: "조립체", Type: "entity", Scale: 1, Components: &Components{}})
	bindings := prefabEmptyBindings()
	placed, childRoot := prefabAuthorCommand(t, p, PrefabCommand{Type: "prefabPlace", PrefabID: child.ID, Placement: &PrefabPlacement{X: 2, Scale: 1, ParentID: "assembly"}, Bindings: &bindings})
	childInstance := placed.PrefabInstances[0]
	oldChildRuleID := childInstance.IDs.Rules["activate"]
	oldChildVariableID := childInstance.IDs.Variables["level:count"]
	wrapped, root := prefabAuthorCommand(t, placed, PrefabCommand{Type: "prefabCreate", LevelID: "a", Selection: "assembly", Name: "완성 조립체"})
	if root != "assembly" || len(wrapped.PrefabInstances) != 1 || len(wrapped.Prefabs) != 2 {
		t.Fatal("capturing the parent did not replace its child instance")
	}
	definition := wrapped.prefabDefinition(wrapped.PrefabInstances[0].PrefabID)
	if definition == nil || len(definition.Nested) != 1 || definition.Nested[0].PrefabID != child.ID || definition.Nested[0].ParentID != "assembly" {
		t.Fatalf("captured prefab did not retain its child source: %+v", definition)
	}
	if definition.Nested[0].Placement.ParentID != "" {
		t.Fatalf("nested placement duplicated its containing parent ID: %+v", definition.Nested[0].Placement)
	}
	capturedWire, err := json.Marshal(definition.Nested[0])
	if err != nil {
		t.Fatal(err)
	}
	fixtureRaw, err := os.ReadFile("../../testdata/prefab_nested_instance_capture.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture PrefabNestedInstance
	if err := json.Unmarshal(fixtureRaw, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.ParentID != definition.Nested[0].ParentID || fixture.PrefabID != definition.Nested[0].PrefabID || !reflect.DeepEqual(fixture.Placement, definition.Nested[0].Placement) {
		t.Fatalf("shared Go/JS nested-capture fixture does not match Go output: got=%s fixture=%s", capturedWire, fixtureRaw)
	}
	placementJSON, err := json.Marshal(definition.Nested[0].Placement)
	if err != nil {
		t.Fatal(err)
	}
	var placementFields map[string]json.RawMessage
	if err := json.Unmarshal(placementJSON, &placementFields); err != nil {
		t.Fatal(err)
	}
	if _, exists := placementFields["parentId"]; exists {
		t.Fatalf("captured nested placement has a field rejected by the browser schema: %s", placementJSON)
	}
	view, err := wrapped.resolvePrefabLevel("a")
	if err != nil {
		t.Fatal(err)
	}
	nestedRoot := wrapped.PrefabInstances[0].IDs.Objects[prefabNestedMemberID(definition.Nested[0].ID, "object", "piece")]
	if nestedRoot == "" || nestedRoot != childRoot {
		t.Fatalf("nested capture changed the first child's actor identity: got=%q want=%q", nestedRoot, childRoot)
	}
	nestedRuleID := prefabNestedMemberID(definition.Nested[0].ID, "rule", "activate")
	nestedVariableID, err := prefabNestedVariableKey(definition.Nested[0].ID, child.Logic.Variables[0], map[string]string{child.RootID: prefabNestedMemberID(definition.Nested[0].ID, "object", child.RootID)})
	if err != nil || wrapped.PrefabInstances[0].IDs.Rules[nestedRuleID] != oldChildRuleID || wrapped.PrefabInstances[0].IDs.Variables[nestedVariableID] != oldChildVariableID {
		t.Fatalf("nested capture changed child behavior identities: rule=%q/%q variable=%q/%q err=%v", wrapped.PrefabInstances[0].IDs.Rules[nestedRuleID], oldChildRuleID, wrapped.PrefabInstances[0].IDs.Variables[nestedVariableID], oldChildVariableID, err)
	}
	if got := prefabCoreObject(t, view.Scene, nestedRoot); got.ParentID != "assembly" || got.X != 2 {
		t.Fatalf("nested placement changed during capture: %+v", got)
	}
	if owner := view.Objects[nestedRoot]; owner.InstanceID != wrapped.PrefabInstances[0].ID {
		t.Fatal("nested child ownership was not recorded under the wrapper")
	}
	if owner := view.Rules[oldChildRuleID]; owner.InstanceID != wrapped.PrefabInstances[0].ID || owner.SourceID != nestedRuleID {
		t.Fatalf("nested behavior ownership was not moved under the wrapper: %+v", owner)
	}
	raw, err := json.Marshal(wrapped)
	if err != nil {
		t.Fatal(err)
	}
	var reopened GameProject
	if err := json.Unmarshal(raw, &reopened); err != nil {
		t.Fatal(err)
	}
	if err := reopened.validate(); err != nil {
		t.Fatalf("nested composition failed project save/reopen validation: %v", err)
	}
	reopenedView, err := reopened.resolvePrefabLevel("a")
	if err != nil {
		t.Fatal(err)
	}
	if got := prefabCoreObject(t, reopenedView.Scene, nestedRoot).ParentID; got != root {
		t.Fatalf("nested relationship changed after save/reopen: parent=%q want=%q", got, root)
	}
}
func TestPrefabAuthorUpdateInputsIsAtomicAcrossAllInstances(t *testing.T) {
	p := prefabCoreProject(t)
	d := clonePrefabs(p.Prefabs)[0]
	d.Inputs.Actors = append(d.Inputs.Actors, PrefabActorInput{ID: "extra", Name: "추가 연결"})
	prefabAuthorReject(t, p, PrefabCommand{Type: "prefabUpdate", Definition: &d})
	updates := []PrefabInstanceBindings{}
	for _, in := range p.PrefabInstances {
		b := clonePrefabInstances([]PrefabInstance{in})[0].Bindings
		b.Actors["extra"] = "arrival"
		updates = append(updates, PrefabInstanceBindings{InstanceID: in.ID, Bindings: b})
	}
	next, _ := prefabAuthorCommand(t, p, PrefabCommand{Type: "prefabUpdate", Definition: &d, InstanceBindings: updates})
	for _, in := range next.PrefabInstances {
		if in.Bindings.Actors["extra"] != "arrival" {
			t.Fatal("binding update incomplete")
		}
	}
	duplicate := append(append([]PrefabInstanceBindings{}, updates...), updates[0])
	prefabAuthorReject(t, p, PrefabCommand{Type: "prefabUpdate", Definition: &d, InstanceBindings: duplicate})
	updates[0].Bindings.Actors["extra"] = "missing"
	prefabAuthorReject(t, p, PrefabCommand{Type: "prefabUpdate", Definition: &d, InstanceBindings: updates})
}
func TestPrefabAuthorRevertApplyAndExactUnpack(t *testing.T) {
	p := prefabCoreProject(t)
	p.PrefabInstances[0].Placement.X = 5
	p.PrefabInstances[0].Overrides = []PrefabOverride{{Kind: "object", SourceID: "door", Path: []string{"color"}, Value: json.RawMessage(`"#00ff00"`)}, {Kind: "variable", SourceID: "level:count", Path: []string{"initial"}, Value: json.RawMessage(`7`)}, {Kind: "rule", SourceID: "pulse", Path: []string{"actions"}, Value: json.RawMessage(`[{"type":"visible","target":"a0_sensor","enabled":false}]`)}}
	p.PrefabInstances[0].RuleOrder = []string{"pulse", "enter"}
	reverted, _ := prefabAuthorCommand(t, p, PrefabCommand{Type: "prefabRevert", InstanceID: "a0", OverrideIndices: []int{0, 3}})
	if len(reverted.PrefabInstances[0].Overrides) != 2 || reverted.PrefabInstances[0].RuleOrder != nil || reverted.PrefabInstances[0].Placement.X != 5 {
		t.Fatal("selective revert changed unrelated overrides/placement")
	}
	prefabAuthorReject(t, p, PrefabCommand{Type: "prefabRevert", InstanceID: "a0", OverrideIndices: []int{0, 0}})
	applied, _ := prefabAuthorCommand(t, p, PrefabCommand{Type: "prefabApply", InstanceID: "a0"})
	if len(applied.PrefabInstances[0].Overrides) != 0 || applied.PrefabInstances[0].RuleOrder != nil || applied.Prefabs[0].Objects[0].Color != "#00ff00" || applied.Prefabs[0].Logic.Rules[0].ID != "pulse" {
		t.Fatal("source promotion incomplete")
	}
	views, err := applied.resolvePrefabLevel("b")
	if err != nil {
		t.Fatal(err)
	}
	r := prefabCoreRule(t, views.Scene, "b0_pulse")
	if string(r.Actions[0].Target) != `"b0_sensor"` {
		t.Fatal("promoted actor reference tied other instances to selected instance")
	}
	before := prefabAuthorEffective(t, applied)
	unpacked, selection := prefabAuthorCommand(t, applied, PrefabCommand{Type: "prefabUnpack", InstanceID: "a1"})
	if selection != "a1_door" || unpacked.prefabInstance("a1") != nil {
		t.Fatal("unpack selection/metadata wrong")
	}
	after := prefabAuthorEffective(t, unpacked)
	a, _ := json.Marshal(before)
	b, _ := json.Marshal(after)
	if string(a) != string(b) {
		t.Fatal("unpack changed effective values, identities or execution order")
	}
	d := clonePrefabs(unpacked.Prefabs)[0]
	d.Objects[0].Color = "#0000ff"
	changed, _ := prefabAuthorCommand(t, unpacked, PrefabCommand{Type: "prefabUpdate", Definition: &d})
	view, err := changed.resolvePrefabLevel("a")
	if err != nil {
		t.Fatal(err)
	}
	if prefabCoreObject(t, view.Scene, "a1_door").Color != "#00ff00" || prefabCoreObject(t, view.Scene, "a0_door").Color != "#0000ff" {
		t.Fatal("unpacked instance still inherits source")
	}
}
func TestPrefabAuthorApplyExternalReferencesRequiresDeclaredUnambiguousInput(t *testing.T) {
	p := prefabCoreProject(t)
	p.PrefabInstances[0].Overrides = []PrefabOverride{{Kind: "rule", SourceID: "pulse", Path: []string{"actions"}, Value: json.RawMessage(`[{"type":"visible","target":"player","enabled":true},{"type":"portal","levelId":"b","actorId":"arrival"}]`)}}
	next, _ := prefabAuthorCommand(t, p, PrefabCommand{Type: "prefabApply", InstanceID: "a0"})
	actions := next.Prefabs[0].Logic.Rules[1].Actions
	if string(actions[0].Target) != `"binding:hero"` || actions[1].LevelID != "binding:exit" || actions[1].ActorID != "" {
		t.Fatal("external refs were not promoted through typed inputs")
	}
	p.PrefabInstances[0].Overrides[0].Value = json.RawMessage(`[{"type":"visible","target":"arrival","enabled":true}]`)
	prefabAuthorReject(t, p, PrefabCommand{Type: "prefabApply", InstanceID: "a0"})
	p = prefabCoreProject(t)
	p.Prefabs[0].Inputs.Actors = append(p.Prefabs[0].Inputs.Actors, PrefabActorInput{ID: "heroAlias", Name: "같은 대상"})
	for i := range p.PrefabInstances {
		p.PrefabInstances[i].Bindings.Actors["heroAlias"] = "player"
	}
	p.PrefabInstances[0].Overrides = []PrefabOverride{{Kind: "object", SourceID: "door", Path: []string{"color"}, Value: json.RawMessage(`"#00ff00"`)}}
	next, _ = prefabAuthorCommand(t, p, PrefabCommand{Type: "prefabApply", InstanceID: "a0"})
	if string(next.Prefabs[0].Logic.Rules[0].Actions[2].Target) != `{"kind":"actor","actor":"binding:hero"}` {
		t.Fatal("unrelated source binding was reconstructed ambiguously")
	}
	p.PrefabInstances[0].Overrides = []PrefabOverride{{Kind: "rule", SourceID: "pulse", Path: []string{"actions"}, Value: json.RawMessage(`[{"type":"visible","target":"player","enabled":false}]`)}}
	prefabAuthorReject(t, p, PrefabCommand{Type: "prefabApply", InstanceID: "a0"})
}
func TestPrefabAuthorDeletionRejectsDanglingReferencesAndCanUnpackAll(t *testing.T) {
	p := prefabCoreProject(t)
	prefabAuthorReject(t, p, PrefabCommand{Type: "prefabDelete", PrefabID: "door-kit"})
	before := prefabAuthorEffective(t, p)
	deleted, _ := prefabAuthorCommand(t, p, PrefabCommand{Type: "prefabDelete", PrefabID: "door-kit", UnpackInstances: true})
	if deleted.Version != 11 || len(deleted.Prefabs) != 0 || len(deleted.PrefabInstances) != 0 {
		t.Fatal("delete did not unpack or downgraded source")
	}
	after := prefabAuthorEffective(t, deleted)
	a, _ := json.Marshal(before)
	b, _ := json.Marshal(after)
	if string(a) != string(b) {
		t.Fatal("unpack-all deletion changed effective gameplay")
	}
	d := clonePrefabs(p.Prefabs)[0]
	d.Logic.Rules = slices.DeleteFunc(d.Logic.Rules, func(r LogicRule) bool { return r.ID == "pulse" })
	p.PrefabInstances[0].Overrides = []PrefabOverride{{Kind: "rule", SourceID: "pulse", Path: []string{"name"}, Value: json.RawMessage(`"local"`)}}
	prefabAuthorReject(t, p, PrefabCommand{Type: "prefabUpdate", Definition: &d})
	p = prefabCoreProject(t)
	d = clonePrefabs(p.Prefabs)[0]
	d.Objects = append(d.Objects, Object{ID: "extra", Name: "장식", Type: "gate", ParentID: "door", Scale: 1})
	p, _ = prefabAuthorCommand(t, p, PrefabCommand{Type: "prefabUpdate", Definition: &d})
	id := p.PrefabInstances[0].IDs.Objects["extra"]
	p.Levels[0].Scene.Logic.Rules = append(p.Levels[0].Scene.Logic.Rules, LogicRule{ID: "external", Name: "외부", Event: LogicEvent{Type: "start"}, Conditions: []LogicCondition{}, Actions: []LogicAction{{Type: "visible", Target: json.RawMessage(fmt.Sprintf("%q", id)), Enabled: json.RawMessage(`true`)}}})
	d = clonePrefabs(p.Prefabs)[0]
	d.Objects = d.Objects[:len(d.Objects)-1]
	prefabAuthorReject(t, p, PrefabCommand{Type: "prefabUpdate", Definition: &d})
}
func TestPrefabAuthorLegacyUpgradeIsExplicitAndPreservesValues(t *testing.T) {
	p := prefabCoreProject(t)
	p.PrefabInstances = []PrefabInstance{}
	p.Levels[0].Scene.Logic.Version = 1
	p.Levels[0].Scene.Logic.Signals = nil
	p.Levels[0].Scene.Logic.Functions = nil
	p.Levels[0].Scene.Logic.Rules = []LogicRule{{ID: "old", Name: "old", Event: LogicEvent{Type: "start"}, Conditions: []LogicCondition{}, Actions: []LogicAction{{Type: "emit", Name: "old-untyped"}, {Type: "message", Text: json.RawMessage(`"after"`)}}}}
	// Use a definition with no external typed-signal requirement in this old level.
	p.Prefabs[0].Inputs.Signals = []PrefabSignalInput{}
	p.Prefabs[0].Logic.Rules[0].Actions = slices.DeleteFunc(p.Prefabs[0].Logic.Rules[0].Actions, func(a LogicAction) bool { return a.Type == "emit" })
	bindings := prefabEmptyBindings()
	bindings.Actors["hero"] = "player"
	bindings.Variables["score"] = "game:score"
	bindings.Portals["exit"] = Portal{LevelID: "b", ActorID: "arrival"}
	req := PrefabCommand{Type: "prefabPlace", PrefabID: "door-kit", Placement: &PrefabPlacement{Scale: 1}, Bindings: &bindings}
	prefabAuthorReject(t, p, req)
	req.UpgradeLegacyLevels = []string{"a"}
	next, _ := prefabAuthorCommand(t, p, req)
	l := next.Levels[0].Scene.Logic
	if l.Version != 6 || len(l.Signals) != 0 || len(l.Functions) != 0 || !reflect.DeepEqual(l.Rules, p.Levels[0].Scene.Logic.Rules) || string(l.Variables[0].Initial) != `0` {
		t.Fatal("legacy upgrade changed values/order or invented typed signals")
	}
	req.UpgradeLegacyLevels = []string{"a", "b"}
	prefabAuthorReject(t, p, req)
}
func TestPrefabAuthorWitnessContextDoesNotConsumeLevelLimits(t *testing.T) {
	p := prefabCoreProject(t)
	p.PrefabInstances = p.PrefabInstances[:1]
	d := &p.Prefabs[0]
	d.Logic = &GameplayLogic{Version: 6, Variables: []LogicVariable{}, Signals: []LogicSignal{}, Rules: []LogicRule{}, Functions: []LogicFunction{}}
	for i := range 127 {
		d.Logic.Variables = append(d.Logic.Variables, LogicVariable{ID: fmt.Sprintf("v%d", i), Name: "개별", Scope: "level", Type: "number", Initial: json.RawMessage(`0`)})
	}
	for i := range 31 {
		d.Logic.Signals = append(d.Logic.Signals, LogicSignal{Name: fmt.Sprintf("signal%d", i), Type: "number"})
	}
	d.Inputs.Variables = append(d.Inputs.Variables, PrefabVariableInput{ID: "alias", Name: "같은 점수", Type: "number"})
	d.Inputs.Signals = append(d.Inputs.Signals, PrefabSignalInput{ID: "notifyAlias", Name: "같은 신호", Type: "number"})
	in := &p.PrefabInstances[0]
	in.Bindings.Variables["alias"] = "game:score"
	in.Bindings.Signals["notifyAlias"] = "external"
	ids, err := p.allocatePrefabIDs(*d, "a", prefabEmptyIDs())
	if err != nil {
		t.Fatal(err)
	}
	in.IDs = ids
	if err := p.validate(); err != nil {
		t.Fatalf("127 owned + one aliased game variable /31 private + one aliased signal should fit: %v", err)
	}
	tooMany := clonePrefabProject(p)
	tooMany.Levels[0].Scene.Logic.Variables = append(tooMany.Levels[0].Scene.Logic.Variables, LogicVariable{ID: "other", Name: "other", Scope: "game", Type: "number", Initial: json.RawMessage(`0`)})
	tooMany.PrefabInstances[0].Bindings.Variables["alias"] = "game:other"
	if tooMany.validate() == nil {
		t.Fatal("actual 129 variables accepted")
	}
	tooMany = clonePrefabProject(p)
	tooMany.Levels[0].Scene.Logic.Signals = append(tooMany.Levels[0].Scene.Logic.Signals, LogicSignal{Name: "other", Type: "number"})
	tooMany.PrefabInstances[0].Bindings.Signals["notifyAlias"] = "other"
	if tooMany.validate() == nil {
		t.Fatal("actual 33 typed signals accepted")
	}
	tooMany = clonePrefabProject(p)
	tooMany.Prefabs[0].Logic.Variables = append(tooMany.Prefabs[0].Logic.Variables, LogicVariable{ID: "v127", Name: "last", Scope: "level", Type: "number", Initial: json.RawMessage(`0`)})
	tooMany.Prefabs[0].Logic.Variables = append(tooMany.Prefabs[0].Logic.Variables, LogicVariable{ID: "v128", Name: "excess", Scope: "level", Type: "number", Initial: json.RawMessage(`0`)})
	if tooMany.validatePrefabDefinitions() == nil {
		t.Fatal("definition-owned variable limit bypassed")
	}
}

func TestPrefabAuthorRemovalSlotsRevertApplyAndUnpack(t *testing.T) {
	p := prefabCoreProject(t)
	message := func(id string) LogicRule {
		return LogicRule{ID: id, Name: id, Event: LogicEvent{Type: "start"}, Conditions: []LogicCondition{}, Actions: []LogicAction{{Type: "message", Text: json.RawMessage(`"ok"`)}}}
	}
	p.Prefabs[0].Logic.Rules = append(p.Prefabs[0].Logic.Rules, message("third"))
	for i := range p.PrefabInstances {
		in := &p.PrefabInstances[i]
		ids, err := p.allocatePrefabIDs(p.Prefabs[0], in.LevelID, in.IDs)
		if err != nil {
			t.Fatal(err)
		}
		in.IDs = ids
	}
	p.Levels[0].Scene.Logic.Rules = []LogicRule{message("x"), message("y")}
	p.PrefabRuleOrders["a"] = []PrefabRuleSlot{{InstanceID: "a0"}, {RuleID: "x"}, {InstanceID: "a0"}, {RuleID: "y"}, {InstanceID: "a0"}, {InstanceID: "a1"}}
	ids := func(p GameProject) []string {
		view, err := p.resolvePrefabLevel("a")
		if err != nil {
			t.Fatal(err)
		}
		result := []string{}
		for _, r := range view.Scene.Logic.Rules {
			result = append(result, r.ID)
		}
		return result
	}
	original := ids(p)
	for _, source := range []string{"enter", "pulse", "third"} {
		t.Run(source, func(t *testing.T) {
			removed := clonePrefabProject(p)
			removed.PrefabInstances[0].Overrides = []PrefabOverride{{Kind: "rule", SourceID: source, Path: []string{}, Remove: true}}
			wanted := slices.DeleteFunc(slices.Clone(original), func(id string) bool { return id == removed.PrefabInstances[0].IDs.Rules[source] })
			if !reflect.DeepEqual(ids(removed), wanted) {
				t.Fatal("removal shifted later rules across ordinary anchors", ids(removed), wanted)
			}
			reverted, _ := prefabAuthorCommand(t, removed, PrefabCommand{Type: "prefabRevert", InstanceID: "a0", OverrideIndices: []int{0}})
			if !reflect.DeepEqual(ids(reverted), original) {
				t.Fatal("revert lost original rule position")
			}
			unpacked, _ := prefabAuthorCommand(t, removed, PrefabCommand{Type: "prefabUnpack", InstanceID: "a0"})
			if !reflect.DeepEqual(ids(unpacked), wanted) {
				t.Fatal("unpack shifted removal holes")
			}
			applied, _ := prefabAuthorCommand(t, removed, PrefabCommand{Type: "prefabApply", InstanceID: "a0"})
			wantApply := slices.DeleteFunc(slices.Clone(wanted), func(id string) bool { return id == p.PrefabInstances[1].IDs.Rules[source] })
			if !reflect.DeepEqual(ids(applied), wantApply) {
				t.Fatal("apply changed selected instance interleaving", ids(applied), wantApply)
			}
		})
	}
}
func TestPrefabAuthorBehaviorTargetParentIsCheckedAfterBinding(t *testing.T) {
	for _, target := range []string{"binding:hero", "door"} {
		t.Run(target, func(t *testing.T) {
			p := prefabCoreProject(t)
			d := &p.Prefabs[0]
			d.Logic.Rules[1].Actions = []LogicAction{{Type: "move", Target: json.RawMessage(fmt.Sprintf("%q", target)), Value: json.RawMessage(`[0,-1,0]`)}}
			if target == "binding:hero" {
				d.Inputs.Actors[0].Requires = nil
				for i := range p.Levels {
					p.Levels[i].Scene.Objects = append(p.Levels[i].Scene.Objects, Object{ID: "external-child", Name: "외부 자식", Type: "gate", ParentID: "arrival", Scale: 1})
				}
				for i := range p.PrefabInstances {
					p.PrefabInstances[i].Bindings.Actors["hero"] = "external-child"
				}
			} else {
				for i := range p.PrefabInstances {
					p.PrefabInstances[i].Placement.ParentID = "arrival"
				}
			}
			if err := p.validate(); err != nil {
				t.Fatalf("valid child-local behavior rejected by unplaced witness: %v", err)
			}
			if target == "binding:hero" {
				p.PrefabInstances[0].Bindings.Actors["hero"] = "arrival"
			} else {
				p.PrefabInstances[0].Placement.ParentID = ""
			}
			if p.validate() == nil {
				t.Fatal("parentless root accepted child-only negative Y move")
			}
		})
	}
}
func TestPrefabAuthorActionKindReplacementDoesNotRetainUnionFields(t *testing.T) {
	p := prefabCoreProject(t)
	p.PrefabInstances[0].Overrides = []PrefabOverride{{Kind: "rule", SourceID: "pulse", Path: []string{"actions"}, Value: json.RawMessage(`[{"type":"visible","target":"a0_sensor","enabled":false}]`)}}
	compiled, _, err := p.resolvePrefabProject()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := compiled.portable()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parseProject(raw); err != nil {
		t.Fatalf("resolved set→visible retained stale action fields: %v", err)
	}
	view, err := p.resolvePrefabLevel("a")
	if err != nil {
		t.Fatal(err)
	}
	action := prefabCoreRule(t, view.Scene, "a0_pulse").Actions[0]
	if action.Variable != "" || action.Value != nil {
		t.Fatal("tagged union retained old fields")
	}
}

func TestPrefabAuthorNoOpApplyKeepsAuthoredBytes(t *testing.T) {
	p := prefabCoreProject(t)
	before, _ := p.portable()
	next, selection := prefabAuthorCommand(t, p, PrefabCommand{Type: "prefabApply", InstanceID: "a0"})
	after, _ := next.portable()
	if selection != "a0_door" || string(before) != string(after) {
		t.Fatal("no-op apply rewrote source order or identities")
	}
}

func TestPrefabStateMachinesExpandWithPerInstanceIdentityAndSource(t *testing.T) {
	p := prefabCoreProject(t)
	bindings := clonePrefabInstances(p.PrefabInstances[:1])[0].Bindings
	d := clonePrefabs(p.Prefabs)[0]
	d.Logic.Version = 9
	d.Logic.StateMachines = []LogicStateMachine{{
		ID: "door", Name: "문", Variable: "entity:door:state", Initial: "closed",
		States: []LogicState{
			{ID: "closed", Name: "닫힘", Parent: "", OnEnter: []LogicAction{{Type: "emit", Name: "pulse"}}, OnExit: []LogicAction{}},
			{ID: "open", Name: "열림", Parent: "", OnEnter: []LogicAction{}, OnExit: []LogicAction{}},
		},
		Transitions: []LogicStateTransition{{ID: "open", Name: "열기", From: "closed", To: "open", Priority: 1, Event: LogicEvent{Type: "start"}, Conditions: []LogicCondition{}, Actions: []LogicAction{{Type: "add", Variable: "level:count", Value: json.RawMessage(`1`)}}}},
	}}
	p.Version = 13
	p.Prefabs[0] = d
	p.PrefabInstances = []PrefabInstance{}
	p.PrefabRuleOrders = map[string][]PrefabRuleSlot{}
	for i := range p.Levels {
		p.Levels[i].Scene.Version = 12
	}
	for i := range 2 {
		ids, err := p.allocatePrefabIDs(d, "a", prefabEmptyIDs())
		if err != nil {
			t.Fatal(err)
		}
		p.PrefabInstances = append(p.PrefabInstances, PrefabInstance{ID: fmt.Sprintf("fsm%d", i), LevelID: "a", PrefabID: d.ID, Placement: PrefabPlacement{Scale: 1}, IDs: ids, Bindings: bindings, Overrides: []PrefabOverride{}})
	}
	viewsProject, views, err := p.resolvePrefabProject()
	if err != nil {
		t.Fatalf("prefab state machine expansion failed: %v", err)
	}
	if len(viewsProject.Levels) != len(p.Levels) {
		t.Fatalf("resolved project lost levels: %d", len(viewsProject.Levels))
	}
	view := views["a"]
	machines := view.Scene.Logic.StateMachines
	if len(machines) != 2 {
		t.Fatalf("expanded %d state machines, want 2", len(machines))
	}
	if machines[0].ID == machines[1].ID || machines[0].ID == "door" || machines[1].ID == "door" {
		t.Fatalf("instance IDs were not isolated: %#v", machines)
	}
	if machines[0].Variable == machines[1].Variable || machines[0].Variable == "entity:door:state" || machines[1].Variable == "entity:door:state" {
		t.Fatalf("instance state variables were not remapped: %#v", machines)
	}
	for i, machine := range machines {
		instance := p.PrefabInstances[i]
		if machine.States[0].OnEnter[0].Name != instance.IDs.Signals["pulse"] {
			t.Fatalf("state action signal was not instance-scoped: %#v", machine.States[0].OnEnter)
		}
		if machine.Transitions[0].Actions[0].Variable != instance.IDs.Variables["level:count"] {
			t.Fatalf("transition action variable was not remapped: %#v", machine.Transitions[0].Actions)
		}
	}
	variables := map[string]LogicVariable{}
	for _, variable := range view.Scene.Logic.Variables {
		variables[variable.key()] = variable
	}
	rules, err := compileStateMachineRules(machines, variables)
	if err != nil {
		t.Fatal(err)
	}
	seenRuleIDs := map[string]bool{}
	for _, rule := range rules {
		if seenRuleIDs[rule.ID] {
			t.Fatalf("generated transition rule ID collision: %s", rule.ID)
		}
		seenRuleIDs[rule.ID] = true
	}
	collector := savegameRuntimeOriginCollector{project: p, levelID: "a", view: view}
	for _, rule := range rules {
		if _, _, _, ok := parseStateMachineRuleID(rule.ID); !ok {
			continue
		}
		source, err := collector.worldSource("rule", rule.ID)
		if err != nil {
			t.Fatal(err)
		}
		if source.Scope != "placement" || source.Kind != "stateMachine" || source.ID != "door" {
			t.Fatalf("generated rule lost prefab machine origin: %+v", source)
		}
	}
	if p.Prefabs[0].Logic.StateMachines[0].ID != "door" || p.Prefabs[0].Logic.StateMachines[0].Variable != "entity:door:state" {
		t.Fatal("resolving prefab state machines mutated the stored source")
	}
	encoded, err := p.portable()
	if err != nil {
		t.Fatalf("state-machine ID map failed to serialize: %v", err)
	}
	reloaded, err := parseProject(encoded)
	if err != nil {
		t.Fatalf("serialized state-machine prefab failed to decode: %v", err)
	}
	if reloaded.PrefabInstances[0].IDs.StateMachines["door"] != p.PrefabInstances[0].IDs.StateMachines["door"] {
		t.Fatal("state-machine per-instance identity changed across save/reopen")
	}
	edited := clonePrefabProject(p)
	edited.PrefabInstances[0].Overrides = []PrefabOverride{{Kind: "stateMachine", SourceID: "door", Path: []string{"name"}, Value: json.RawMessage(`"문 원본 변경"`)}}
	updated, _ := prefabAuthorCommand(t, edited, PrefabCommand{Type: "prefabApply", InstanceID: "fsm0"})
	if updated.Prefabs[0].Logic.StateMachines[0].Name != "문 원본 변경" || updated.Prefabs[0].Logic.StateMachines[0].ID != "door" {
		t.Fatal("applying a remapped state-machine override lost its source identity")
	}
	d.Logic.StateMachines[0].Variable = "binding:score"
	if err := validatePrefabDefinition(d, assetCatalog{byID: map[string]*Asset{}}, p.ProjectFunctions, &AuthoringContext{ProjectVersion: 13}); err == nil || !strings.Contains(err.Error(), "독립 변수") {
		t.Fatalf("state machine accepted a shared external binding: %v", err)
	}
}

func TestPrefabCaptureDoesNotDropUnselectedStateMachineVariable(t *testing.T) {
	p := prefabCoreProject(t)
	p.Version = 13
	level := p.level("a")
	level.Scene.Version = 12
	level.Scene.Logic.Version = 9
	level.Scene.Logic.Variables = append(level.Scene.Logic.Variables, LogicVariable{ID: "player_state", Name: "플레이어 상태", Scope: "entity", Owner: "player", Type: "string", Initial: json.RawMessage(`"idle"`), Options: []string{"idle", "walk"}})
	level.Scene.Logic.StateMachines = []LogicStateMachine{{ID: "player_fsm", Name: "플레이어", Variable: "entity:player:player_state", Initial: "idle", States: []LogicState{{ID: "idle", Name: "대기", Parent: "", OnEnter: []LogicAction{}, OnExit: []LogicAction{}}, {ID: "walk", Name: "걷기", Parent: "", OnEnter: []LogicAction{}, OnExit: []LogicAction{}}}, Transitions: []LogicStateTransition{}}}
	_, _, err := p.capturePrefab(PrefabCommand{LevelID: "a", Selection: "player", Name: "플레이어 프리팹", RuleIDs: []string{}})
	if err == nil || !strings.Contains(err.Error(), "엔티티 변수") || !strings.Contains(err.Error(), "상태 머신") {
		t.Fatalf("capture moved a variable still used by an unselected state machine: %v", err)
	}
}

func TestPrefabCaptureMovesSelectedStateMachineAndPrivateVariable(t *testing.T) {
	p := prefabCoreProject(t)
	p.Version = 13
	level := p.level("a")
	level.Scene.Version = 12
	level.Scene.Logic.Version = 9
	level.Scene.Logic.Variables = append(level.Scene.Logic.Variables, LogicVariable{
		ID: "arrival_state", Name: "문 상태", Scope: "entity", Owner: "arrival", Type: "string",
		Initial: json.RawMessage(`"idle"`), Options: []string{"idle", "walk"},
	})
	level.Scene.Logic.StateMachines = []LogicStateMachine{{
		ID: "arrival_fsm", Name: "문 상태", Variable: "entity:arrival:arrival_state", Initial: "idle",
		States: []LogicState{
			{ID: "idle", Name: "대기", Parent: "", OnEnter: []LogicAction{}, OnExit: []LogicAction{}},
			{ID: "walk", Name: "걷기", Parent: "", OnEnter: []LogicAction{}, OnExit: []LogicAction{}},
		},
		Transitions: []LogicStateTransition{{ID: "start-walk", Name: "걷기 시작", From: "idle", To: "walk", Priority: 3, Event: LogicEvent{Type: "start"}, Conditions: []LogicCondition{}, Actions: []LogicAction{}}},
	}}
	if err := p.validate(); err != nil {
		t.Fatalf("state-machine capture fixture is invalid: %v", err)
	}
	prefabAuthorReject(t, p, PrefabCommand{
		Type: "prefabCreate", LevelID: "a", Selection: "arrival", Name: "문 동작", StateMachineIDs: []string{"missing"},
	})
	prefabAuthorReject(t, p, PrefabCommand{
		Type: "prefabCreate", LevelID: "a", Selection: "arrival", Name: "문 동작", StateMachineIDs: []string{"arrival_fsm", "arrival_fsm"},
	})

	next, selection, err := p.editPrefab(PrefabCommand{
		Type: "prefabCreate", LevelID: "a", Selection: "arrival", Name: "문 동작", StateMachineIDs: []string{"arrival_fsm"},
	})
	if err != nil {
		t.Fatal("capture selected state machine", err)
	}
	definition := next.Prefabs[len(next.Prefabs)-1]
	if definition.Logic == nil || len(definition.Logic.StateMachines) != 1 || definition.Logic.StateMachines[0].ID != "arrival_fsm" {
		t.Fatalf("captured state graph missing from prefab: %#v", definition.Logic)
	}
	if len(definition.Logic.Variables) != 1 || definition.Logic.StateMachines[0].Variable != "entity:arrival:arrival_state" {
		t.Fatalf("private state variable was not moved with the graph: %#v", definition.Logic)
	}
	if len(next.Levels[0].Scene.Logic.StateMachines) != 0 {
		t.Fatal("captured machine remains authored on the source level")
	}
	if selection != "arrival" || next.PrefabInstances[len(next.PrefabInstances)-1].IDs.StateMachines["arrival_fsm"] == "" {
		t.Fatal("captured instance lost selection or machine identity")
	}
	view := mustProjectView(t, next, "a")
	if len(view.Logic.StateMachines) != 1 || view.Logic.StateMachines[0].Transitions[0].Priority != 3 {
		t.Fatalf("resolved prefab lost its transition: %#v", view.Logic.StateMachines)
	}

	bindings := prefabEmptyBindings()
	placement := &PrefabPlacement{Scale: 1, X: 4}
	second, _, err := next.editPrefab(PrefabCommand{Type: "prefabPlace", LevelID: "a", PrefabID: definition.ID, Placement: placement, Bindings: &bindings})
	if err != nil {
		t.Fatal("place a second state-machine prefab", err)
	}
	view = mustProjectView(t, second, "a")
	if len(view.Logic.StateMachines) != 2 {
		t.Fatalf("second instance did not expand its machine: %#v", view.Logic.StateMachines)
	}
	first, secondMachine := view.Logic.StateMachines[0], view.Logic.StateMachines[1]
	if first.ID == secondMachine.ID || first.Variable == secondMachine.Variable {
		t.Fatalf("instances share state identity: first=%#v second=%#v", first, secondMachine)
	}
	if err := second.validate(); err != nil {
		t.Fatalf("captured and placed state-machine prefab failed project validation: %v", err)
	}
}

func TestPrefabCaptureBindsExternalHingeTargetAsBodyInput(t *testing.T) {
	p := prefabCoreProject(t)
	p.Version = gameProjectHingeVersion
	p.ComponentTypes = []ComponentTypeDefinition{}
	level := p.level("a")
	door := Object{ID: "hinged_door", Name: "경첩 문", Type: "entity", Scale: 1, Components: &Components{
		Collider: &ColliderComponent{Kind: "dynamic", Shape: "box", Mass: 1, Friction: .5, Size: Vector3{1, 1, 1}},
		Hinge:    &HingeComponent{ConnectedTo: "hinge_frame", Axis: Vector3{0, 1, 0}, ConnectedAxis: Vector3{0, 1, 0}, MaxForce: 500},
	}}
	frame := Object{ID: "hinge_frame", Name: "경첩 문틀", Type: "entity", Scale: 1, Components: &Components{
		Collider: &ColliderComponent{Kind: "static", Shape: "box", Mass: 1, Friction: .5, Size: Vector3{1, 1, 1}},
	}}
	level.Scene.Objects = append(level.Scene.Objects, door, frame)
	if err := p.validate(); err != nil {
		t.Fatalf("hinged scene fixture is invalid: %v", err)
	}

	next, selection, err := p.capturePrefab(PrefabCommand{LevelID: "a", Selection: door.ID, Name: "경첩 문", RuleIDs: []string{}})
	if err != nil {
		t.Fatalf("capture hinged door: %v", err)
	}
	if selection == "" || len(next.Prefabs) != len(p.Prefabs)+1 || len(next.PrefabInstances) != len(p.PrefabInstances)+1 {
		t.Fatal("capture did not create and place the hinged prefab")
	}
	definition := next.Prefabs[len(next.Prefabs)-1]
	if len(definition.Inputs.Actors) != 1 || !slices.Contains(definition.Inputs.Actors[0].Requires, "body") {
		t.Fatalf("external hinge target did not declare a body actor input: %+v", definition.Inputs.Actors)
	}
	if got := definition.Objects[0].Components.Hinge.ConnectedTo; got != "binding:"+definition.Inputs.Actors[0].ID {
		t.Fatalf("captured hinge points at %q, want actor binding %q", got, definition.Inputs.Actors[0].ID)
	}
	view, err := next.resolvePrefabLevel("a")
	if err != nil {
		t.Fatalf("resolve captured hinge: %v", err)
	}
	resolved := prefabCoreObject(t, view.Scene, selection)
	if got := resolved.Components.Hinge.ConnectedTo; got != frame.ID {
		t.Fatalf("resolved hinge targets %q, want external frame %q", got, frame.ID)
	}
	compiled, err := next.compileRuntimeLevel("a")
	if err != nil {
		t.Fatalf("compile captured hinge runtime: %v", err)
	}
	if got := prefabCoreObject(t, compiled.Scene, selection).Components.Hinge.ConnectedTo; got != frame.ID {
		t.Fatalf("compiled captured hinge targets %q, want external frame %q", got, frame.ID)
	}
}

func TestPrefabAuthorApplyCannotInventPrivateSignalsFromInvalidExternalReferences(t *testing.T) {
	t.Run("unbound external untyped signal", func(t *testing.T) {
		p := prefabCoreProject(t)
		p.Levels[0].Scene.Logic.Rules = []LogicRule{{ID: "outside", Name: "외부 채널", Event: LogicEvent{Type: "start"}, Conditions: []LogicCondition{}, Actions: []LogicAction{{Type: "emit", Name: "outside-channel"}}}}
		p.PrefabInstances[0].Overrides = []PrefabOverride{{Kind: "rule", SourceID: "pulse", Path: []string{"actions"}, Value: json.RawMessage(`[{"type":"emit","name":"outside-channel"}]`)}}
		if err := p.validate(); err != nil {
			t.Fatalf("effective external signal edit should be valid: %v", err)
		}
		prefabAuthorReject(t, p, PrefabCommand{Type: "prefabApply", InstanceID: "a0"})
	})
	t.Run("ambiguous declared signal binding", func(t *testing.T) {
		p := prefabCoreProject(t)
		p.Prefabs[0].Inputs.Signals = append(p.Prefabs[0].Inputs.Signals, PrefabSignalInput{ID: "alias", Name: "중복 외부 채널", Type: "number"})
		for i := range p.PrefabInstances {
			p.PrefabInstances[i].Bindings.Signals["alias"] = "external"
		}
		p.PrefabInstances[0].Overrides = []PrefabOverride{{Kind: "rule", SourceID: "pulse", Path: []string{"actions"}, Value: json.RawMessage(`[{"type":"emit","name":"external","payload":1}]`)}}
		if err := p.validate(); err != nil {
			t.Fatalf("effective aliased signal edit should be valid: %v", err)
		}
		prefabAuthorReject(t, p, PrefabCommand{Type: "prefabApply", InstanceID: "a0"})
	})
}
