package studioapp

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestPrefabVariantSavePreservesInstanceAndInheritsParentUpdates(t *testing.T) {
	p := prefabCoreProject(t)
	in := &p.PrefabInstances[0]
	in.Overrides = []PrefabOverride{{Kind: "object", SourceID: "door", Path: []string{"color"}, Value: json.RawMessage(`"#00ff00"`)}}
	in.RuleOrder = []string{"pulse", "enter"}
	before, err := p.resolvePrefabLevel(in.LevelID)
	if err != nil {
		t.Fatal(err)
	}
	identity := clonePrefabInstances([]PrefabInstance{*in})[0]
	selected := identity.IDs.Objects["door"]

	variantProject, selection, err := p.editPrefab(PrefabCommand{Type: "prefabVariantCreate", LevelID: "a", InstanceID: in.ID, Name: "초록 문"})
	if err != nil {
		t.Fatal(err)
	}
	if selection != selected {
		t.Fatal("saving a variant changed the selected root", selection, selected)
	}
	created := variantProject.prefabDefinition(variantProject.prefabInstance(in.ID).PrefabID)
	if created == nil || created.VariantOf != "door-kit" || len(created.Objects) != 0 || created.Logic != nil || len(created.Overrides) != 1 {
		t.Fatalf("variant did not store only parent and instance changes: %+v", created)
	}
	if got := variantProject.prefabInstance(in.ID); !reflect.DeepEqual(got.IDs, identity.IDs) || got.Placement != identity.Placement || len(got.Overrides) != 0 || got.RuleOrder != nil {
		t.Fatal("variant conversion changed identity/placement or retained local overrides", got)
	}
	after, err := variantProject.resolvePrefabLevel("a")
	if err != nil {
		t.Fatal(err)
	}
	if got := prefabCoreObject(t, after.Scene, selected); got.Color != "#00ff00" {
		t.Fatalf("saved variant changed the instance appearance: %+v", got)
	}
	if !slices.Equal(prefabTestRuleIDs(before.Scene), prefabTestRuleIDs(after.Scene)) {
		t.Fatal("saved variant changed effective rule order", prefabTestRuleIDs(before.Scene), prefabTestRuleIDs(after.Scene))
	}
	if got := prefabCoreObject(t, after.Scene, identity.IDs.Objects["sensor"]); got.Color != "" {
		t.Fatalf("unmodified inherited child was changed: %+v", got)
	}
	if got := prefabCoreObject(t, after.Scene, variantProject.PrefabInstances[1].IDs.Objects["door"]); got.Color != "#ff0000" {
		t.Fatalf("base instance changed while saving variant: %+v", got)
	}

	parent := clonePrefabs(variantProject.Prefabs)[0]
	parent.Objects[0].Name = "개량 문"
	parent.Objects[0].Color = "#0000ff"
	updated, _ := prefabAuthorCommand(t, variantProject, PrefabCommand{Type: "prefabUpdate", Definition: &parent})
	updatedView, err := updated.resolvePrefabLevel("a")
	if err != nil {
		t.Fatal(err)
	}
	if got := prefabCoreObject(t, updatedView.Scene, selected); got.Name != "개량 문" || got.Color != "#00ff00" {
		t.Fatalf("parent edit did not propagate around variant override: %+v", got)
	}
	if got := prefabCoreObject(t, updatedView.Scene, updated.PrefabInstances[1].IDs.Objects["door"]); got.Color != "#0000ff" {
		t.Fatalf("parent edit did not reach an ordinary instance: %+v", got)
	}
	if updated.PrefabInstances[0].IDs.Objects["door"] != identity.IDs.Objects["door"] || updated.PrefabInstances[0].Placement != identity.Placement {
		t.Fatal("parent propagation changed stable ID or placement")
	}

	raw, err := updated.portable()
	if err != nil {
		t.Fatal(err)
	}
	reopened, err := parseProject(raw)
	if err != nil {
		t.Fatal(err)
	}
	reopenedView, err := reopened.resolvePrefabLevel("a")
	if err != nil || !reflect.DeepEqual(updatedView, reopenedView) {
		t.Fatal("variant changed after save and reopen", err)
	}

	bindings := clonePrefabInstances(updated.PrefabInstances[2:3])[0].Bindings
	placed, root := prefabAuthorCommand(t, updated, PrefabCommand{Type: "prefabPlace", LevelID: "b", PrefabID: created.ID, Placement: &PrefabPlacement{X: 4, Scale: 1}, Bindings: &bindings})
	placedView, err := placed.resolvePrefabLevel("b")
	if err != nil {
		t.Fatal(err)
	}
	if got := prefabCoreObject(t, placedView.Scene, root); got.Color != "#00ff00" || got.X != 4 {
		t.Fatalf("variant placement lost source override or placement: %+v", got)
	}
	if _, _, err := placed.editPrefab(PrefabCommand{Type: "prefabApply", LevelID: "a", InstanceID: in.ID}); err == nil {
		t.Fatal("apply-to-parent accepted a derived variant instance")
	}
	editCopy := placed.editable()
	if err := editCopy.updatePrefabDefinition(*editCopy.prefabDefinition(created.ID), nil, nil); err == nil {
		t.Fatal("direct edit of a derived variant accepted")
	}
}

func TestPrefabVariantUnpackRetainsInheritedLogicAndNestedUse(t *testing.T) {
	p := prefabCoreProject(t)
	in := &p.PrefabInstances[0]
	in.Overrides = []PrefabOverride{{Kind: "object", SourceID: "door", Path: []string{"color"}, Value: json.RawMessage(`"#00ff00"`)}}
	variantProject, _ := prefabAuthorCommand(t, p, PrefabCommand{Type: "prefabVariantCreate", LevelID: "a", InstanceID: in.ID, Name: "변형 문"})
	unpacked, _ := prefabAuthorCommand(t, variantProject, PrefabCommand{Type: "prefabUnpack", LevelID: "a", InstanceID: in.ID})
	if unpacked.prefabInstance(in.ID) != nil {
		t.Fatal("unpack kept the variant instance")
	}
	if !slices.Contains(prefabTestRuleIDs(unpacked.Levels[0].Scene), "a0_enter") || !slices.Contains(prefabTestRuleIDs(unpacked.Levels[0].Scene), "a0_pulse") {
		t.Fatal("unpacking a logic-bearing variant lost inherited rules", prefabTestRuleIDs(unpacked.Levels[0].Scene))
	}
	if got := prefabCoreObject(t, unpacked.Levels[0].Scene, "a0_door"); got.Color != "#00ff00" {
		t.Fatalf("unpacking a variant lost inherited override: %+v", got)
	}

	child := clonePrefabs(p.Prefabs)[0]
	child.ID, child.Name = "child-kit", "하위 문"
	child.Inputs = prefabEmptyInputs()
	child.Logic = nil
	child.Objects[0].Portal = nil
	variant := PrefabDefinition{ID: "child-variant", Name: "초록 하위 문", RootID: child.RootID, Objects: []Object{}, Inputs: prefabEmptyInputs(), VariantOf: child.ID, Overrides: []PrefabOverride{{Kind: "object", SourceID: child.RootID, Path: []string{"color"}, Value: json.RawMessage(`"#00ff00"`)}}}
	parent := PrefabDefinition{ID: "parent-kit", Name: "조립체", RootID: "frame", Objects: []Object{{ID: "frame", Name: "틀", Type: "entity", Scale: 1, Components: &Components{Render: &RenderComponent{Shape: "box"}}}}, Inputs: prefabEmptyInputs(), Nested: []PrefabNestedInstance{{ID: "nested-green-door", PrefabID: variant.ID, ParentID: "frame", Placement: PrefabPlacement{X: 2, Scale: 1}}}}
	p.Prefabs, p.PrefabInstances = []PrefabDefinition{child, variant, parent}, []PrefabInstance{}
	if err := p.validate(); err != nil {
		t.Fatalf("nested variant project did not validate: %v", err)
	}
	placed, root := prefabAuthorCommand(t, p, PrefabCommand{Type: "prefabPlace", PrefabID: parent.ID, Placement: &PrefabPlacement{Scale: 1}, Bindings: ptrPrefabBindings(prefabEmptyBindings())})
	nestedID := placed.PrefabInstances[0].IDs.Objects[prefabNestedMemberID("nested-green-door", "object", child.RootID)]
	view, err := placed.resolvePrefabLevel("a")
	if err != nil {
		t.Fatal(err)
	}
	if got := prefabCoreObject(t, view.Scene, nestedID); got.Color != "#00ff00" || got.ParentID != root || got.X != 2 {
		t.Fatalf("nested variant did not expand with its override and placement: %+v", got)
	}
	compiled, _, err := placed.resolvePrefabProject()
	if err != nil || len(compiled.Prefabs) != 0 || len(compiled.PrefabInstances) != 0 {
		t.Fatalf("nested variant did not flatten for export: %v", err)
	}
	editCopy := placed.editable()
	if err := editCopy.deletePrefabDefinition(child.ID, false); err == nil {
		t.Fatal("parent source with a derived variant was deleted")
	}
}

func TestPrefabVariantWithoutOverridesRoundTripsAndValidatesParents(t *testing.T) {
	p := prefabCoreProject(t)
	variantProject, _ := prefabAuthorCommand(t, p, PrefabCommand{Type: "prefabVariantCreate", LevelID: "a", InstanceID: "a0", Name: "기본 문 파생"})
	variant := variantProject.prefabDefinition(variantProject.prefabInstance("a0").PrefabID)
	if variant == nil || variant.VariantOf != "door-kit" || len(variant.Overrides) != 0 {
		t.Fatalf("empty variant was not created: %+v", variant)
	}
	raw, err := variantProject.portable()
	if err != nil {
		t.Fatal(err)
	}
	reopened, err := parseProject(raw)
	if err != nil || reopened.validate() != nil {
		t.Fatalf("empty variant failed save/reopen: %v", err)
	}

	for name, edit := range map[string]func(*GameProject){
		"missing parent": func(p *GameProject) { p.Prefabs[1].VariantOf = "missing" },
		"self parent":    func(p *GameProject) { p.Prefabs[1].VariantOf = p.Prefabs[1].ID },
		"direct objects": func(p *GameProject) {
			p.Prefabs[1].Objects = []Object{{ID: "duplicate", Name: "중복", Type: "entity", Scale: 1, Components: &Components{}}}
		},
		"orphan patch": func(p *GameProject) {
			p.Prefabs[1].Overrides = []PrefabOverride{{Kind: "object", SourceID: "missing", Path: []string{"color"}, Value: json.RawMessage(`"#00ff00"`)}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			candidate := clonePrefabProject(variantProject)
			edit(&candidate)
			if candidate.validate() == nil {
				t.Fatal("invalid variant was accepted")
			}
		})
	}
}

func TestPrefabVariantCanBeDerivedAgainAndTracksParentRuleChanges(t *testing.T) {
	p := prefabCoreProject(t)
	baseInstance := &p.PrefabInstances[0]
	baseInstance.RuleOrder = []string{"pulse", "enter"}
	first, _ := prefabAuthorCommand(t, p, PrefabCommand{Type: "prefabVariantCreate", LevelID: "a", InstanceID: baseInstance.ID, Name: "첫 번째 문"})
	firstInstance := first.prefabInstance(baseInstance.ID)
	firstInstance.Overrides = []PrefabOverride{{Kind: "object", SourceID: "door", Path: []string{"color"}, Value: json.RawMessage(`"#00ff00"`)}}
	second, _ := prefabAuthorCommand(t, first, PrefabCommand{Type: "prefabVariantCreate", LevelID: "a", InstanceID: baseInstance.ID, Name: "초록 문"})
	secondInstance := second.prefabInstance(baseInstance.ID)
	derived := second.prefabDefinition(secondInstance.PrefabID)
	if derived == nil || derived.VariantOf != first.prefabInstance(baseInstance.ID).PrefabID {
		t.Fatalf("second variant did not derive from the selected variant: %+v", derived)
	}
	view, err := second.resolvePrefabLevel("a")
	if err != nil {
		t.Fatal(err)
	}
	if got := prefabCoreObject(t, view.Scene, secondInstance.IDs.Objects["door"]); got.Color != "#00ff00" {
		t.Fatalf("derived variant lost its saved value: %+v", got)
	}
	if !slices.Equal(prefabTestRuleIDs(view.Scene), []string{"a0_pulse", "a0_enter", "a1_enter", "a1_pulse"}) {
		t.Fatalf("derived variant lost its parent's rule order: %v", prefabTestRuleIDs(view.Scene))
	}

	parent := clonePrefabs(second.Prefabs)[0]
	parent.Objects[0].Name = "개량 문"
	parent.Logic.Rules = append(parent.Logic.Rules, LogicRule{ID: "arrive", Name: "도착", Event: LogicEvent{Type: "start"}, Conditions: []LogicCondition{}, Actions: []LogicAction{{Type: "message", Text: json.RawMessage(`"도착"`)}}})
	updated, _ := prefabAuthorCommand(t, second, PrefabCommand{Type: "prefabUpdate", Definition: &parent})
	updatedView, err := updated.resolvePrefabLevel("a")
	if err != nil {
		t.Fatal(err)
	}
	if got := prefabCoreObject(t, updatedView.Scene, secondInstance.IDs.Objects["door"]); got.Name != "개량 문" || got.Color != "#00ff00" {
		t.Fatalf("chained variant did not inherit parent changes around its local value: %+v", got)
	}
	firstArrive := updated.PrefabInstances[0].IDs.Rules["arrive"]
	secondArrive := updated.PrefabInstances[1].IDs.Rules["arrive"]
	wantOrder := []string{"a0_pulse", firstArrive, "a0_enter", "a1_enter", "a1_pulse", secondArrive}
	if !slices.Equal(prefabTestRuleIDs(updatedView.Scene), wantOrder) {
		t.Fatalf("parent rule addition was not reconciled after derived order: %v", prefabTestRuleIDs(updatedView.Scene))
	}
}

func TestPrefabVariantParentInputChangeUpdatesBindingsAcrossInheritance(t *testing.T) {
	p := prefabCoreProject(t)
	variantProject, _ := prefabAuthorCommand(t, p, PrefabCommand{Type: "prefabVariantCreate", LevelID: "a", InstanceID: "a0", Name: "입력 상속 문"})
	parent := clonePrefabs(variantProject.Prefabs)[0]
	parent.Inputs.Variables = append(parent.Inputs.Variables, PrefabVariableInput{ID: "secondary_score", Name: "추가 점수", Type: "number"})
	if _, _, err := variantProject.editPrefab(PrefabCommand{Type: "prefabUpdate", LevelID: "a", Definition: &parent}); err == nil {
		t.Fatal("parent input update silently left variant and ordinary instances unbound")
	}

	updates := make([]PrefabInstanceBindings, 0, len(variantProject.PrefabInstances))
	for _, instance := range variantProject.PrefabInstances {
		bindings := clonePrefabInstances([]PrefabInstance{instance})[0].Bindings
		bindings.Variables["secondary_score"] = "game:score"
		updates = append(updates, PrefabInstanceBindings{InstanceID: instance.ID, Bindings: bindings})
	}
	updated, _, err := variantProject.editPrefab(PrefabCommand{Type: "prefabUpdate", LevelID: "a", Definition: &parent, InstanceBindings: updates})
	if err != nil {
		t.Fatalf("parent input change could not atomically update inherited instance bindings: %v", err)
	}
	variant := updated.prefabDefinition(updated.prefabInstance("a0").PrefabID)
	if variant == nil || !slices.ContainsFunc(variant.Inputs.Variables, func(input PrefabVariableInput) bool { return input.ID == "secondary_score" }) {
		t.Fatalf("variant input header did not follow its parent: %+v", variant)
	}
	for _, instance := range updated.PrefabInstances {
		if instance.Bindings.Variables["secondary_score"] != "game:score" {
			t.Fatalf("instance %s did not get the new inherited input binding", instance.ID)
		}
	}
}

func TestPrefabVariantRuntimeProgramsAndSpawnUsageUseExpandedLogic(t *testing.T) {
	p := authoringProject()
	asset := Asset{ID: "dynamic-variant-model", Name: "변형 기본 메시", Model: triangleAsset()}
	p.Assets = []Asset{asset}
	p.Prefabs[0].Objects[0].AssetID = asset.ID
	drop := PrefabDefinition{ID: "drop", Name: "생성 조각", RootID: "drop_root", Objects: []Object{{ID: "drop_root", Name: "생성 조각", Type: "entity", Scale: 1, Components: &Components{Render: &RenderComponent{Shape: "box"}}}}, Inputs: authoringInputs(), Logic: emptyRuntimeLogic()}
	nested := PrefabDefinition{ID: "nested", Name: "중첩 조각", RootID: "nested_root", Objects: []Object{{ID: "nested_root", Name: "중첩 조각", Type: "entity", Scale: 1, Components: &Components{Render: &RenderComponent{Shape: "box"}}}}, Inputs: prefabEmptyInputs(), Logic: emptyRuntimeLogic()}
	p.Prefabs = append(p.Prefabs, drop)
	p.Prefabs = append(p.Prefabs, nested)
	p.Prefabs[0].Nested = []PrefabNestedInstance{{ID: "nested-piece", PrefabID: nested.ID, ParentID: "enemyRoot", Placement: PrefabPlacement{Scale: 1}}}
	bindings := authoringBindings()
	planned, _, err := p.editPrefab(PrefabCommand{Type: "prefabPlace", LevelID: "a", PrefabID: "enemy", Placement: &PrefabPlacement{Scale: 1}, Bindings: ptrPrefabBindings(prefabEmptyBindings())})
	if err != nil {
		t.Fatal("place source prefab:", err)
	}
	spawnDrop, err := json.Marshal([]LogicAction{{Type: "spawn", PrefabID: drop.ID, Bindings: bindings}})
	if err != nil {
		t.Fatal(err)
	}
	planned.PrefabInstances[0].Overrides = []PrefabOverride{{Kind: "rule", SourceID: "start", Path: []string{"actions"}, Value: spawnDrop}}
	variantProject, _, err := planned.editPrefab(PrefabCommand{Type: "prefabVariantCreate", LevelID: "a", InstanceID: planned.PrefabInstances[0].ID, Name: "생성 변형"})
	if err != nil {
		t.Fatal("save variant with a spawn action:", err)
	}
	variantID := variantProject.PrefabInstances[0].PrefabID
	variantProject.Levels[0].Scene.Logic.Rules[0].Actions[0].PrefabID = variantID
	if err := variantProject.validate(); err != nil {
		t.Fatal("variant spawn project did not validate:", err)
	}

	uses := variantProject.prefabSpawnUsage()
	foundVariantUse := false
	for _, use := range uses {
		if use["scope"] == "prefab" && use["ownerPrefabId"] == variantID && use["prefabId"] == drop.ID {
			foundVariantUse = true
		}
	}
	if !foundVariantUse {
		t.Fatalf("variant definition action override is missing from spawn usage: %+v", uses)
	}
	owners := variantProject.spawnReferenceOwners(drop.ID)
	if !slices.Contains(owners, "프리팹 생성 변형") {
		t.Fatalf("variant spawn reference is missing from deletion guard: %+v", owners)
	}

	compiled, err := variantProject.compileRuntimeLevel("a")
	if err != nil {
		t.Fatal("compile a dynamically spawned variant:", err)
	}
	var behavior struct {
		Programs []compiledPrefabProgram `json:"programs"`
	}
	if err := json.Unmarshal(compiled.Behavior, &behavior); err != nil {
		t.Fatal("decode compiled prefab programs:", err)
	}
	byID := map[string]compiledPrefabProgram{}
	for _, program := range behavior.Programs {
		byID[program.ID] = program
	}
	variantProgramID := ""
	for _, program := range behavior.Programs {
		if strings.Contains(string(program.Logic), `"spawnProgram"`) {
			variantProgramID = program.ID
		}
	}
	variantProgram, ok := byID[variantProgramID]
	if !ok || variantProgramID == "" || len(variantProgram.Nodes) != 2 || !strings.Contains(string(variantProgram.Logic), `"programId":"program_1"`) || len(behavior.Programs) != 2 {
		t.Fatalf("runtime did not compile the variant's effective object and recursively spawned child program: variant=%+v programs=%+v", variantProgram, behavior.Programs)
	}

	deploymentSource := variantProject.editable()
	deploymentSource.PrefabInstances = []PrefabInstance{}
	deployment, err := deploymentSource.nativeDeploymentProject()
	if err != nil {
		t.Fatal("export a project whose dynamic rule spawns only a variant:", err)
	}
	retainedDefinitions := map[string]bool{}
	for _, definition := range deployment.Prefabs {
		retainedDefinitions[definition.ID] = true
	}
	if !retainedDefinitions[variantID] || !retainedDefinitions["enemy"] || !retainedDefinitions[drop.ID] || !retainedDefinitions[nested.ID] {
		t.Fatalf("deployment omitted a dynamic variant, its parent chain, spawned child, or static nested dependency: %+v", deployment.Prefabs)
	}
	if len(deployment.Assets) != 1 || deployment.Assets[0].ID != asset.ID {
		t.Fatalf("deployment omitted inherited assets used only by the dynamically spawned variant: %+v", deployment.Assets)
	}
}

func TestPrefabVariantAssetOverridesAreInlinedBeforeAssetDeletion(t *testing.T) {
	p := authoringProject()
	asset := Asset{ID: "variant-model", Name: "변형 메시", Model: triangleAsset()}
	p.Assets = []Asset{asset}
	placed, _, err := p.editPrefab(PrefabCommand{Type: "prefabPlace", LevelID: "a", PrefabID: "enemy", Placement: &PrefabPlacement{Scale: 1}, Bindings: ptrPrefabBindings(prefabEmptyBindings())})
	if err != nil {
		t.Fatal("place source prefab:", err)
	}
	placed.PrefabInstances[0].Overrides = []PrefabOverride{{Kind: "object", SourceID: "enemyRoot", Path: []string{"assetId"}, Value: json.RawMessage(`"variant-model"`)}}
	variantProject, _, err := placed.editPrefab(PrefabCommand{Type: "prefabVariantCreate", LevelID: "a", InstanceID: placed.PrefabInstances[0].ID, Name: "메시 변형"})
	if err != nil {
		t.Fatal("save a variant that uses an asset:", err)
	}
	variantID := variantProject.PrefabInstances[0].PrefabID

	bindings := prefabEmptyBindings()
	variantProject, _, err = variantProject.editPrefab(PrefabCommand{Type: "prefabPlace", LevelID: "a", PrefabID: variantID, Placement: &PrefabPlacement{X: 4, Scale: 1}, Bindings: &bindings})
	if err != nil {
		t.Fatal("place the asset-backed variant:", err)
	}
	variantProject.PrefabInstances[1].Overrides = []PrefabOverride{{Kind: "object", SourceID: "enemyRoot", Path: []string{"assetId"}, Value: json.RawMessage(`"variant-model"`)}}
	variantProject, _, err = variantProject.editPrefab(PrefabCommand{Type: "prefabVariantCreate", LevelID: "a", InstanceID: variantProject.PrefabInstances[1].ID, Name: "메시 하위 변형"})
	if err != nil {
		t.Fatal("save a child variant with no additional asset change:", err)
	}
	childVariantID := variantProject.PrefabInstances[1].PrefabID
	if childVariantID == variantID {
		t.Fatal("saving a child variant did not create a distinct definition")
	}
	// Definition order is not part of the inheritance contract: put the child
	// before its parent to exercise topological asset inlining.
	base := variantProject.Prefabs[0]
	parent := *variantProject.prefabDefinition(variantID)
	child := *variantProject.prefabDefinition(childVariantID)
	variantProject.Prefabs = []PrefabDefinition{base, child, parent}
	if err := variantProject.validate(); err != nil {
		t.Fatal("asset-backed variant project did not validate:", err)
	}
	if err := variantProject.inlinePrefabAsset(asset); err != nil {
		t.Fatal("inline variant definition and instance asset references:", err)
	}
	variantProject.Assets = slices.DeleteFunc(variantProject.Assets, func(existing Asset) bool { return existing.ID == asset.ID })
	if err := variantProject.validate(); err != nil {
		t.Fatal("deleting the inlined asset invalidated a variant:", err)
	}
	view, err := variantProject.resolvePrefabLevel("a")
	if err != nil {
		t.Fatal("resolve inlined variants:", err)
	}
	for _, instance := range variantProject.PrefabInstances {
		if instance.PrefabID != variantID && instance.PrefabID != childVariantID {
			continue
		}
		object := prefabCoreObject(t, view.Scene, instance.IDs.Objects["enemyRoot"])
		if object.AssetID != "" || object.Model == nil || !reflect.DeepEqual(*object.Model, asset.Model) {
			t.Fatalf("inlining did not preserve the displayed variant model for instance %s: %+v", instance.ID, object)
		}
	}
	changedModel := asset.Model
	changedModel.Vertices[0] += 0.5
	changedValue, err := json.Marshal(changedModel)
	if err != nil {
		t.Fatal("encode changed parent model:", err)
	}
	parent = *variantProject.prefabDefinition(variantID)
	keptOverrides := make([]PrefabOverride, 0, len(parent.Overrides)+1)
	for i := range parent.Overrides {
		patch := &parent.Overrides[i]
		if patch.Kind == "object" && patch.SourceID == "enemyRoot" && len(patch.Path) > 0 && patch.Path[0] == "model" {
			continue
		}
		keptOverrides = append(keptOverrides, *patch)
	}
	if len(keptOverrides) == len(parent.Overrides) {
		t.Fatal("parent variant has no model override after asset inlining")
	}
	keptOverrides = append(keptOverrides, PrefabOverride{Kind: "object", SourceID: "enemyRoot", Path: []string{"model"}, Value: changedValue})
	parent.Overrides = keptOverrides
	for i := range variantProject.Prefabs {
		if variantProject.Prefabs[i].ID == variantID {
			variantProject.Prefabs[i] = parent
		}
	}
	childEffective, err := variantProject.expandedPrefabDefinition(childVariantID)
	if err != nil {
		t.Fatal("expand child variant after parent model change:", err)
	}
	var childRoot Object
	foundRoot := false
	for _, object := range childEffective.Objects {
		if object.ID == "enemyRoot" {
			childRoot, foundRoot = object, true
			break
		}
	}
	if !foundRoot || childRoot.Model == nil || !reflect.DeepEqual(*childRoot.Model, changedModel) {
		t.Fatalf("inlining froze the child variant instead of inheriting its parent's later model edit: %+v", childRoot)
	}
}

func prefabEmptyInputs() PrefabInputs {
	return PrefabInputs{Actors: []PrefabActorInput{}, Variables: []PrefabVariableInput{}, Signals: []PrefabSignalInput{}, Portals: []PrefabPortalInput{}}
}
