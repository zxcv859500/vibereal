package studioapp

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func prefabPortalAction(t *testing.T, raw string) LogicAction {
	t.Helper()
	var action LogicAction
	if err := json.Unmarshal([]byte(raw), &action); err != nil {
		t.Fatal(err)
	}
	return action
}

func prefabPortalFixture(t *testing.T) GameProject {
	t.Helper()
	p := prefabCoreProject(t)
	for i := range p.Levels {
		p.Levels[i].Scene.Objects = append(p.Levels[i].Scene.Objects, Object{ID: "spare", Name: "다른 도착점", Type: "gate", Scale: 1, X: 15})
	}
	portal := prefabPortalAction(t, `{"type":"portal","levelId":"binding:exit"}`)
	p.Prefabs[0].Logic.Rules[0].Actions = append(p.Prefabs[0].Logic.Rules[0].Actions, portal)
	p.Prefabs[0].Logic.Functions[0].Actions = append(p.Prefabs[0].Logic.Functions[0].Actions, portal)
	if err := p.validate(); err != nil {
		t.Fatal(err)
	}
	return p
}

func prefabPortalBytes(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestPrefabPortalGateDeleteRepairsBindings(t *testing.T) {
	p := prefabPortalFixture(t)
	p.ActiveLevelID = "b"
	p.PrefabInstances[1].Bindings.Portals["exit"] = Portal{LevelID: "b", ActorID: "spare"}
	original := prefabPortalBytes(t, p)
	d := projectFunctionDesktop(t, p)
	before := bytes.Clone(d.document)
	if err := d.editObject(desktopInput{Type: "delete", Selection: "arrival"}); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(original, prefabPortalBytes(t, p)) || !reflect.DeepEqual(d.project.Prefabs, p.Prefabs) {
		t.Fatal("gate repair mutated input project or shared source")
	}
	for i, in := range d.project.PrefabInstances {
		if i == 0 {
			if in.Bindings.Portals["exit"] != (Portal{LevelID: "b"}) || len(in.Overrides) != 0 {
				t.Fatal("inherited destinations must follow repaired binding without new overrides", in)
			}
		} else if !reflect.DeepEqual(in, p.PrefabInstances[i]) {
			t.Fatal("unrelated instance changed", in.ID)
		}
	}
	view, err := d.project.view("a")
	if err != nil {
		t.Fatal(err)
	}
	if portal := prefabCoreObject(t, view, "a0_door").Portal; portal == nil || *portal != (Portal{LevelID: "b"}) {
		t.Fatal("object portal did not inherit spawn")
	}
	for _, kind := range []string{"rule", "function"} {
		var actions []LogicAction
		if kind == "rule" {
			actions = prefabCoreRule(t, view, "a0_enter").Actions
		} else {
			for _, fn := range view.Logic.Functions {
				if fn.ID == "a0_animate" {
					actions = fn.Actions
				}
			}
		}
		last := actions[len(actions)-1]
		if last.Type != "portal" || last.LevelID != "b" || last.ActorID != "" {
			t.Fatal(kind, "portal did not inherit repaired binding")
		}
	}
	if _, err := parseProject(d.document); err != nil {
		t.Fatal("repaired source cannot reopen", err)
	}
	if err := d.handle(desktopInput{Type: "undo"}); err != nil || !bytes.Equal(d.document, before) {
		t.Fatal("undo did not restore binding and gate together", err)
	}
	if err := d.handle(desktopInput{Type: "redo"}); err != nil || d.project.PrefabInstances[0].Bindings.Portals["exit"].ActorID != "" {
		t.Fatal("redo lost repair", err)
	}
}

func TestPrefabPortalGateDeleteRepairsOnlyExplicitReferences(t *testing.T) {
	for _, objectPath := range [][]string{{"portal"}, {"portal", "actorId"}} {
		t.Run(strings.Join(objectPath, "."), func(t *testing.T) {
			p := prefabPortalFixture(t)
			p.ActiveLevelID = "b"
			for i := 0; i < 2; i++ {
				p.PrefabInstances[i].Bindings.Portals["exit"] = Portal{LevelID: "b", ActorID: "spare"}
			}
			value := json.RawMessage(`"arrival"`)
			if len(objectPath) == 1 {
				value = json.RawMessage(`{"levelId":"b","actorId":"arrival"}`)
			}
			in := &p.PrefabInstances[0]
			in.Overrides = []PrefabOverride{{Kind: "object", SourceID: "door", Path: objectPath, Value: value}, {Kind: "object", SourceID: "door", Path: []string{"color"}, Value: json.RawMessage(`"#00ff00"`)}}
			view, err := p.view("a")
			if err != nil {
				t.Fatal(err)
			}
			nested := prefabPortalAction(t, `{"type":"if","condition":true,"then":[{"type":"portal","levelId":"b","actorId":"arrival"}],"else":[{"type":"portal","levelId":"b","actorId":"spare"},{"type":"message","text":"arrival"}]}`)
			rule := prefabCoreRule(t, view, "a0_enter")
			rule.Actions = append(rule.Actions, nested)
			in.Overrides = append(in.Overrides, PrefabOverride{Kind: "rule", SourceID: "enter", Path: []string{"actions"}, Value: prefabPortalBytes(t, rule.Actions)})
			for _, fn := range view.Logic.Functions {
				if fn.ID == "a0_animate" {
					fn.Actions = append(fn.Actions, nested)
					in.Overrides = append(in.Overrides, PrefabOverride{Kind: "function", SourceID: "animate", Path: []string{"actions"}, Value: prefabPortalBytes(t, fn.Actions)})
				}
			}
			before := prefabPortalBytes(t, p)
			d := projectFunctionDesktop(t, p)
			if err := d.editObject(desktopInput{Type: "delete", Selection: "arrival"}); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(before, prefabPortalBytes(t, p)) || !reflect.DeepEqual(p.Prefabs, d.project.Prefabs) {
				t.Fatal("repair changed original or source")
			}
			for i, instance := range d.project.PrefabInstances {
				if !reflect.DeepEqual(instance.Bindings, p.PrefabInstances[i].Bindings) || i > 0 && !reflect.DeepEqual(instance, p.PrefabInstances[i]) {
					t.Fatal("repair altered another instance or an unaffected binding")
				}
			}
			view, err = d.project.view("a")
			if err != nil {
				t.Fatal(err)
			}
			object := prefabCoreObject(t, view, "a0_door")
			if object.Portal == nil || *object.Portal != (Portal{LevelID: "b"}) || object.Color != "#00ff00" {
				t.Fatal("object override repair lost destination or unrelated color")
			}
			check := func(actions []LogicAction) {
				t.Helper()
				branch := actions[len(actions)-1]
				if branch.Then[0].ActorID != "" || branch.Else[0].ActorID != "spare" || string(branch.Else[1].Text) != `"arrival"` {
					t.Fatal("repair failed nested action or rewrote unrelated typed/literal data")
				}
			}
			check(prefabCoreRule(t, view, "a0_enter").Actions)
			for _, fn := range view.Logic.Functions {
				if fn.ID == "a0_animate" {
					check(fn.Actions)
				}
			}
			if len(d.project.PrefabInstances[0].Overrides) != 4 {
				t.Fatal("repair discarded or introduced unrelated overrides")
			}
		})
	}
}

func TestPrefabPortalSourceGateRemovalAndStrictNewBindings(t *testing.T) {
	p := prefabPortalFixture(t)
	source := clonePrefabs(p.Prefabs)[0]
	source.Objects = append(source.Objects, Object{ID: "landing", Name: "자식 도착점", Type: "gate", ParentID: "door", Scale: 1})
	p, _ = prefabAuthorCommand(t, p, PrefabCommand{Type: "prefabUpdate", Definition: &source})
	for i := 0; i < 2; i++ {
		p.PrefabInstances[i].Bindings.Portals["exit"] = Portal{LevelID: "b", ActorID: p.PrefabInstances[i+2].IDs.Objects["landing"]}
	}
	if err := p.validate(); err != nil {
		t.Fatal(err)
	}
	before := prefabPortalBytes(t, p)
	source.Objects = slices.DeleteFunc(source.Objects, func(o Object) bool { return o.ID == "landing" })
	next, _ := prefabAuthorCommand(t, p, PrefabCommand{Type: "prefabUpdate", Definition: &source})
	for i := 0; i < 2; i++ {
		if next.PrefabInstances[i].Bindings.Portals["exit"].ActorID != "" {
			t.Fatal("shared source gate deletion did not repair other instance")
		}
	}
	if !bytes.Equal(before, prefabPortalBytes(t, p)) {
		t.Fatal("source update mutated input")
	}
	bad := clonePrefabInstances(p.PrefabInstances[:1])[0].Bindings
	bad.Portals["exit"] = Portal{LevelID: "b", ActorID: "never-existed"}
	prefabAuthorReject(t, p, PrefabCommand{Type: "prefabUpdate", Definition: &source, InstanceBindings: []PrefabInstanceBindings{{InstanceID: "a0", Bindings: bad}}})
	prefabAuthorReject(t, p, PrefabCommand{Type: "prefabBind", InstanceID: "a0", Bindings: &bad})
	prefabAuthorReject(t, p, PrefabCommand{Type: "prefabPlace", PrefabID: "door-kit", Placement: &PrefabPlacement{Scale: 1}, Bindings: &bad})
	bad.Portals["exit"] = Portal{LevelID: "b", ActorID: p.PrefabInstances[3].IDs.Objects["landing"]}
	prefabAuthorReject(t, p, PrefabCommand{Type: "prefabUpdate", Definition: &source, InstanceBindings: []PrefabInstanceBindings{{InstanceID: "a0", Bindings: bad}}})
	// Applying one instance's child removal must repair destinations in other
	// instances too, while deleting a source via unpack keeps its gates alive.
	p.ActiveLevelID = "b"
	d := projectFunctionDesktop(t, p)
	if err := d.editObject(desktopInput{Type: "delete", Selection: p.PrefabInstances[2].IDs.Objects["landing"]}); err != nil {
		t.Fatal(err)
	}
	applied, _, err := d.project.editPrefab(PrefabCommand{Type: "prefabApply", LevelID: "b", InstanceID: "b0"})
	if err != nil || applied.PrefabInstances[1].Bindings.Portals["exit"].ActorID != "" {
		t.Fatal("apply of source removal did not repair remaining arrival", err)
	}
	unpacked, _, err := p.editPrefab(PrefabCommand{Type: "prefabDelete", LevelID: "b", PrefabID: "door-kit", UnpackInstances: true})
	if err != nil {
		t.Fatal(err)
	}
	view, err := unpacked.view("a")
	if err != nil || prefabCoreObject(t, view, "a0_door").Portal.ActorID != p.PrefabInstances[2].IDs.Objects["landing"] {
		t.Fatal("unpack/delete repaired a surviving gate", err)
	}
}

func TestPrefabPortalRequiredLevelDeletionIsAtomic(t *testing.T) {
	p := prefabCoreProject(t)
	before := prefabPortalBytes(t, p)
	if _, err := p.editLevel(desktopInput{Type: "levelDelete", LevelID: "b"}); err == nil || !strings.Contains(err.Error(), "필수 포탈") {
		t.Fatal("missing explicit required-destination error", err)
	}
	if !bytes.Equal(before, prefabPortalBytes(t, p)) {
		t.Fatal("failed level deletion changed input")
	}
	d := projectFunctionDesktop(t, p)
	disk, err := os.ReadFile(filepath.Join(d.app.dir, "project.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := d.changeLevel(desktopInput{Type: "levelDelete", LevelID: "b"}); err == nil {
		t.Fatal("required destination deletion accepted")
	}
	afterDisk, _ := os.ReadFile(filepath.Join(d.app.dir, "project.json"))
	if d.projectRevision != "initial" || len(d.undo) != 0 || !bytes.Equal(d.document, before) || !bytes.Equal(disk, afterDisk) {
		t.Fatal("rejected deletion changed persisted editor state")
	}
	// Explicitly unpacking the two surviving source-level instances converts
	// their object portals to ordinary optional links, so deletion can proceed.
	for _, id := range []string{"a0", "a1"} {
		p, _ = prefabAuthorCommand(t, p, PrefabCommand{Type: "prefabUnpack", InstanceID: id})
	}
	if _, err := p.editLevel(desktopInput{Type: "levelDelete", LevelID: "b"}); err != nil {
		t.Fatal(err)
	}
	if err := p.validate(); err != nil {
		t.Fatal("unpacked destination deletion invalid", err)
	}
	for _, o := range p.Levels[0].Scene.Objects {
		if o.Portal != nil {
			t.Fatal("ordinary portal to deleted level survived")
		}
	}
}

func TestPrefabPortalRepairKeepsOrdinaryActionPolicy(t *testing.T) {
	p := prefabCoreProject(t)
	p.ActiveLevelID = "b"
	p.Levels[0].Scene.Logic.Rules = append(p.Levels[0].Scene.Logic.Rules, LogicRule{ID: "ordinary", Name: "일반 이동", Event: LogicEvent{Type: "start"}, Conditions: []LogicCondition{}, Actions: []LogicAction{{Type: "portal", LevelID: "b", ActorID: "arrival"}}})
	d := projectFunctionDesktop(t, p)
	before := bytes.Clone(d.document)
	if err := d.editObject(desktopInput{Type: "delete", Selection: "arrival"}); err == nil {
		t.Fatal("ordinary behavior's dangling-portal rejection policy changed")
	}
	if !bytes.Equal(d.document, before) || d.projectRevision != "initial" || len(d.undo) != 0 {
		t.Fatal("ordinary action rejection partially repaired prefab binding")
	}
}

func TestPrefabPortalNewInvalidReferencesAreNotRepaired(t *testing.T) {
	for _, kind := range []string{"object", "rule", "function"} {
		t.Run(kind, func(t *testing.T) {
			p := prefabPortalFixture(t)
			d := projectFunctionDesktop(t, p)
			before := bytes.Clone(d.document)
			path := filepath.Join(d.app.dir, "project.json")
			disk, _ := os.ReadFile(path)
			view, err := p.view("a")
			if err != nil {
				t.Fatal(err)
			}
			switch kind {
			case "object":
				for i := range view.Objects {
					if view.Objects[i].ID == "a0_door" {
						view.Objects[i].Portal.ActorID = "never-existing"
						if err := d.changeLevel(desktopInput{Type: "portalSet", Selection: "a0_door", TargetLevelID: "b", TargetActorID: "never-existing"}); err == nil || !strings.Contains(err.Error(), "도착 관문") {
							t.Fatal("portal form did not reject the invalid destination", err)
						}
					}
				}
			case "rule":
				for i := range view.Logic.Rules {
					if view.Logic.Rules[i].ID == "a0_enter" {
						actions := view.Logic.Rules[i].Actions
						actions[len(actions)-1].ActorID = "never-existing"
					}
				}
			case "function":
				for i := range view.Logic.Functions {
					if view.Logic.Functions[i].ID == "a0_animate" {
						actions := view.Logic.Functions[i].Actions
						actions[len(actions)-1].ActorID = "never-existing"
					}
				}
			}
			if kind != "object" {
				if err := d.editObject(desktopInput{Type: "logicSet", Logic: view.Logic, ProjectFunctions: prefabPortalBytes(t, p.ProjectFunctions), LevelID: "a", BaseProjectRevision: d.projectRevision}); err == nil || !strings.Contains(err.Error(), "도착 관문") {
					t.Fatal("logicSet did not reach invalid destination validation", err)
				}
			}
			if err := p.validatePlan(Plan{Scene: view}); err == nil || !strings.Contains(err.Error(), "도착 관문") {
				t.Fatal("AI validation did not reject the invalid destination", err)
			}
			if err := d.changeWithFunctions(prefabPortalBytes(t, view), "AI 변경", "plan", nil); err == nil || !strings.Contains(err.Error(), "도착 관문") {
				t.Fatal("generic edit did not reject the invalid destination", err)
			}
			afterDisk, _ := os.ReadFile(path)
			if !bytes.Equal(before, d.document) || !bytes.Equal(before, prefabPortalBytes(t, p)) || !bytes.Equal(disk, afterDisk) || d.projectRevision != "initial" || len(d.undo) != 0 {
				t.Fatal("rejected reference edit changed project, autosave or history")
			}
		})
	}
}

func TestPrefabPortalOptionalOverrideLevelDeletion(t *testing.T) {
	p := prefabCoreProject(t)
	if err := p.create(clonePrefabScene(p.Levels[1].Scene), "선택적 목적지"); err != nil {
		t.Fatal(err)
	}
	target := p.ActiveLevelID
	p.ActiveLevelID = "a"
	p.PrefabInstances[0].Overrides = []PrefabOverride{{Kind: "object", SourceID: "door", Path: []string{"portal"}, Value: prefabPortalBytes(t, Portal{LevelID: target, ActorID: "arrival"})}}
	before := prefabPortalBytes(t, p)
	d := projectFunctionDesktop(t, p)
	if err := d.changeLevel(desktopInput{Type: "levelDelete", LevelID: target}); err != nil {
		t.Fatal("optional explicit object portal should clear when its level is deleted", err)
	}
	view, err := d.project.view("a")
	if err != nil || prefabCoreObject(t, view, "a0_door").Portal != nil {
		t.Fatal("explicit object portal to removed level survived", err)
	}
	if !reflect.DeepEqual(p.PrefabInstances[0].Bindings, d.project.PrefabInstances[0].Bindings) || !reflect.DeepEqual(p.PrefabInstances[1:], d.project.PrefabInstances[1:]) || !reflect.DeepEqual(p.Prefabs, d.project.Prefabs) || !bytes.Equal(before, prefabPortalBytes(t, p)) {
		t.Fatal("optional override cleanup changed source, bindings or unrelated instances")
	}
	if err := d.handle(desktopInput{Type: "undo"}); err != nil || !bytes.Equal(d.document, before) {
		t.Fatal("undo did not restore optional destination and override", err)
	}
}

func TestPrefabRuleOrdersRejectDuplicateLevelKeysAtomically(t *testing.T) {
	p := prefabCoreProject(t)
	before := prefabPortalBytes(t, p)
	for _, value := range []string{
		`{"a":[{"instanceId":"a0"},{"instanceId":"a1"}],"a":[{"instanceId":"a1"},{"instanceId":"a0"}]}`,
		`{"a":[{"instanceId":"a0"},{"instanceId":"a1"}],"\u0061":[{"instanceId":"a1"},{"instanceId":"a0"}]}`,
	} {
		raw := []byte(strings.Replace(string(before), `"prefabRuleOrders":{}`, `"prefabRuleOrders":`+value, 1))
		if !bytes.Contains(raw, []byte(value)) {
			t.Fatal("duplicate key was not injected")
		}
		if _, err := parseProject(raw); err == nil || !strings.Contains(err.Error(), "중복") {
			t.Fatal("duplicate rule-order key accepted", err)
		}
		if err := json.Unmarshal(raw, &p); err == nil || !bytes.Equal(before, prefabPortalBytes(t, p)) {
			t.Fatal("failed strict decode replaced an existing project", err)
		}
	}
	if _, err := parseProject(before); err != nil {
		t.Fatal("empty unique order map no longer opens", err)
	}
}
