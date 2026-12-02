package studioapp

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
)

func prefabCaptureProject(t *testing.T) GameProject {
	t.Helper()
	p, _, err := prefabCoreProject(t).resolvePrefabProject()
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func prefabTestRuleIDs(scene Scene) []string {
	ids := []string{}
	if scene.Logic != nil {
		for _, r := range scene.Logic.Rules {
			ids = append(ids, r.ID)
		}
	}
	return ids
}

func TestPrefabCapturePreservesInitialIdentityAndPortableSource(t *testing.T) {
	p := prefabCaptureProject(t)
	before, _ := p.portable()
	old := mustProjectView(t, p, "a")
	next, selection, err := p.editPrefab(PrefabCommand{Type: "prefabCreate", LevelID: "a", Selection: "a0_door", Name: "문 재사용", RuleIDs: []string{"a0_pulse", "a0_enter"}})
	if err != nil {
		t.Fatal(err)
	}
	if selection != "a0_door" || len(next.Prefabs) != 1 || len(next.PrefabInstances) != 1 {
		t.Fatal("capture result", selection)
	}
	got := mustProjectView(t, next, "a")
	if !slices.Equal(prefabTestRuleIDs(old), prefabTestRuleIDs(got)) {
		t.Fatal("capture changed rule order")
	}
	left, _ := prefabSceneGroups(old)
	right, _ := prefabSceneGroups(got)
	for kind, entries := range left {
		for id, raw := range entries {
			if !prefabJSONEqual(raw, right[kind][id]) {
				t.Fatalf("capture changed %s %s", kind, id)
			}
		}
	}
	for _, o := range next.Levels[0].Scene.Objects {
		if o.ID == "a0_door" || o.ID == "a0_sensor" {
			t.Fatal("flattened objects stored twice")
		}
	}
	serialized, err := next.portable()
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := parseProject(serialized)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, mustProjectView(t, loaded, "a")) {
		t.Fatal("reopen changed view")
	}
	after, _ := p.portable()
	if !bytes.Equal(before, after) {
		t.Fatal("capture mutated input")
	}
}

func TestPrefabGenericDeleteAndRestorePreservesInterleaving(t *testing.T) {
	for _, removed := range []string{"a0_enter", "a0_pulse"} {
		t.Run(removed, func(t *testing.T) {
			p := prefabCoreProject(t)
			p.Levels[0].Scene.Logic.Rules = append(p.Levels[0].Scene.Logic.Rules, LogicRule{ID: "between", Name: "사이", Event: LogicEvent{Type: "start"}, Conditions: []LogicCondition{}, Actions: []LogicAction{{Type: "message", Text: json.RawMessage(`"between"`)}}})
			p.PrefabRuleOrders["a"] = []PrefabRuleSlot{{InstanceID: "a0"}, {RuleID: "between"}, {InstanceID: "a0"}, {InstanceID: "a1"}, {InstanceID: "a1"}}
			view := mustProjectView(t, p, "a")
			original := prefabTestRuleIDs(view)
			view.Logic.Rules = slices.DeleteFunc(view.Logic.Rules, func(r LogicRule) bool { return r.ID == removed })
			next, err := p.reconcilePrefabLevelEdit("a", view)
			if err != nil {
				t.Fatal(err)
			}
			if err = next.validate(); err != nil {
				t.Fatal(err)
			}
			expected := slices.DeleteFunc(slices.Clone(original), func(id string) bool { return id == removed })
			if actual := prefabTestRuleIDs(mustProjectView(t, next, "a")); !slices.Equal(expected, actual) {
				t.Fatal("delete reordered rules", actual)
			}
			index := -1
			for i, o := range next.PrefabInstances[0].Overrides {
				if o.Kind == "rule" && o.Remove {
					index = i
				}
			}
			restored, _, err := next.editPrefab(PrefabCommand{Type: "prefabRevert", LevelID: "a", InstanceID: "a0", OverrideIndices: []int{index}})
			if err != nil {
				t.Fatal(err)
			}
			if actual := prefabTestRuleIDs(mustProjectView(t, restored, "a")); !slices.Equal(original, actual) {
				t.Fatal("restore reordered rules", actual)
			}
		})
	}
}

func TestPrefabDesktopEditsPersistOverridesAndHistory(t *testing.T) {
	d := projectFunctionDesktop(t, prefabCaptureProject(t))
	op := desktopInput{Type: "prefabCreate", LevelID: "a", Selection: "a0_door", Name: "문", PrefabRuleIDs: []string{"a0_enter", "a0_pulse"}, BaseProjectRevision: d.projectRevision, PrefabRequestID: "capture-1"}
	before := bytes.Clone(d.document)
	if err := d.handle(op); err != nil {
		t.Fatal(err)
	}
	if len(d.project.PrefabInstances) != 1 || len(d.undo) != 1 {
		t.Fatal("capture history")
	}
	object := prefabCoreObject(t, mustProjectView(t, d.project, "a"), "a0_door")
	object.Color = "#00ff00"
	object.X = 7
	if err := d.editObject(desktopInput{Type: "update", Object: &object}); err != nil {
		t.Fatal(err)
	}
	instance := d.project.PrefabInstances[0]
	if instance.Placement.X != 7 || len(instance.Overrides) != 1 || !slices.Equal(instance.Overrides[0].Path, []string{"color"}) {
		t.Fatal("placement or color override", instance)
	}
	stored, err := d.app.readProject()
	if err != nil || stored.Game == nil || len(stored.Game.PrefabInstances) != 1 {
		t.Fatal("autosave", err)
	}
	committed := bytes.Clone(d.document)
	saved, _ := os.ReadFile(filepath.Join(d.app.dir, "project.json"))
	if err := d.handle(op); err == nil {
		t.Fatal("accepted stale capture")
	}
	after, _ := os.ReadFile(filepath.Join(d.app.dir, "project.json"))
	if !bytes.Equal(saved, after) || !bytes.Equal(committed, d.document) {
		t.Fatal("failed edit changed saved source")
	}
	if err := d.handle(desktopInput{Type: "undo"}); err != nil {
		t.Fatal(err)
	}
	if err := d.handle(desktopInput{Type: "undo"}); err != nil || !bytes.Equal(d.document, before) {
		t.Fatal("undo capture", err)
	}
	if err := d.handle(desktopInput{Type: "redo"}); err != nil {
		t.Fatal(err)
	}
	if err := d.handle(desktopInput{Type: "redo"}); err != nil || !bytes.Equal(d.document, committed) {
		t.Fatal("redo", err)
	}
	revision, history := d.projectRevision, len(d.undo)
	bindings := d.project.PrefabInstances[0].Bindings
	if err := d.handle(desktopInput{Type: "prefabBind", LevelID: "a", InstanceID: instance.ID, PrefabBindings: &bindings, BaseProjectRevision: revision, PrefabRequestID: "same-bind"}); err != nil {
		t.Fatal(err)
	}
	if d.projectRevision != revision || len(d.undo) != history {
		t.Fatal("no-op changed revision/history")
	}
}

func TestPrefabDeleteSharedAssetPreservesAllModels(t *testing.T) {
	p := prefabCoreProject(t)
	mesh := triangleAsset()
	other := triangleAsset()
	other.Name = "other.obj"
	other.Vertices[3] = 2
	p.Assets = []Asset{{ID: "shared", Name: "공용", Model: mesh}, {ID: "other", Name: "다른 모델", Model: other}}
	p.Prefabs[0].Objects[0].AssetID = "shared"
	p.PrefabInstances[1].Overrides = []PrefabOverride{{Kind: "object", SourceID: "door", Path: []string{"assetId"}, Value: json.RawMessage(`"other"`)}}
	p.PrefabInstances[2].Overrides = []PrefabOverride{{Kind: "object", SourceID: "door", Path: []string{"assetId"}, Value: json.RawMessage(`"shared"`)}}
	d := projectFunctionDesktop(t, p)
	if err := d.editObject(desktopInput{Type: "assetDelete", AssetID: "shared"}); err != nil {
		t.Fatal(err)
	}
	if len(d.project.Assets) != 1 || d.project.Assets[0].ID != "other" {
		t.Fatal("asset not removed")
	}
	for _, id := range []string{"a", "b"} {
		view := mustProjectView(t, d.project, id)
		for _, object := range view.Objects {
			if object.ID == "a1_door" {
				if object.AssetID != "other" || object.Model != nil {
					t.Fatal("overridden model changed", object)
				}
			} else if object.ID == id+"0_door" || object.ID == id+"1_door" {
				if object.AssetID != "" || object.Model == nil || !reflect.DeepEqual(*object.Model, mesh) {
					t.Fatal("shared model lost", object)
				}
			}
		}
	}
	if err := d.handle(desktopInput{Type: "undo"}); err != nil {
		t.Fatal(err)
	}
	want, _ := p.portable()
	if !bytes.Equal(want, d.document) {
		t.Fatal("asset undo lost links")
	}
}

func TestPrefabLevelDuplicateAndUnplacedFunctionUsage(t *testing.T) {
	p := prefabCoreProject(t)
	next := p.editable()
	if _, err := next.editLevel(desktopInput{Type: "levelDuplicate", LevelID: "a"}); err != nil {
		t.Fatal(err)
	}
	if err := next.validate(); err != nil {
		t.Fatal(err)
	}
	if len(next.PrefabInstances) != 6 || next.PrefabInstances[4].ID == p.PrefabInstances[0].ID {
		t.Fatal("duplicate omitted instances")
	}
	original := mustProjectView(t, p, "a")
	duplicate := mustProjectView(t, next, next.ActiveLevelID)
	duplicate.Name = original.Name
	if !reflect.DeepEqual(original, duplicate) {
		t.Fatal("duplicate changed scene")
	}
	for i := range p.Levels {
		p.Levels[i].Scene.Objects = slices.Clone(p.Levels[i].Scene.Objects)
	}
	p.PrefabInstances = []PrefabInstance{}
	usage := mustProjectFunctionUsage(t, p)
	if len(usage) != 1 || len(usage[0].References) != 1 || usage[0].References[0].Scope != "prefab" || usage[0].References[0].PrefabID != "door-kit" || len(usage[0].Levels) != 0 {
		t.Fatal("unplaced usage missing", usage)
	}
}
