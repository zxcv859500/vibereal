package studioapp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"
)

func savegameRuntimeForTest(t *testing.T, p GameProject, level string) *savegameRuntime {
	t.Helper()
	raw := contentProjectBytes(t, p)
	before := bytes.Clone(raw)
	got, err := compileSavegameRuntime(raw, level)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := parseProject(raw)
	if err != nil {
		t.Fatal(err)
	}
	want, err := plain.compileRuntimeLevel(level)
	if err != nil || !reflect.DeepEqual(got.Compiled, want) {
		t.Fatal("optional collection changed compiler output", err)
	}
	if !bytes.Equal(raw, before) || got.ContentHash != contentHashForTest(t, raw) || !got.Origins.matchesRuntime(got) {
		t.Fatal("source ownership/fingerprint/catalog binding changed")
	}
	return got
}

func savegameRuntimeAddressForTest(level, container, containerID, kind, id string) savegameRuntimeAddress {
	return savegameRuntimeAddress{LevelID: level, Container: container, ContainerID: containerID, Kind: kind, ID: id}
}

func savegameRuntimeBodyForTest(t *testing.T, got *savegameRuntime, container, containerID, kind, id string) savegameRuntimeBody {
	t.Helper()
	address := savegameRuntimeAddressForTest(got.LevelID, container, containerID, kind, id)
	for _, body := range got.Origins.Bodies {
		if body.Address == address {
			return body
		}
	}
	t.Fatalf("missing body %+v", address)
	return savegameRuntimeBody{}
}

func TestSavegameRuntimeNamespaceAndEffectiveBlocks(t *testing.T) {
	p := authoringProject()
	fn := LogicFunction{ID: "same", Name: "same", Parameters: []LogicParameter{}, Locals: []LogicLocal{}, ReturnType: "void", Actions: []LogicAction{{Type: "message", Text: json.RawMessage(`"shared"`)}}}
	p.ProjectFunctions = []LogicFunction{fn}
	p.Levels[0].Scene.Logic.Functions = []LogicFunction{fn}
	p.Prefabs[0].Logic.Functions = []LogicFunction{fn}
	p.Levels[0].Scene.Logic.Rules[0].ID = "same"
	p.Prefabs[0].Logic.Rules[0].ID = "same"
	p.Levels[0].Scene.Logic.Functions[0].Actions = []LogicAction{{Type: "if", Condition: json.RawMessage(`true`),
		Then: []LogicAction{{Type: "wait", Seconds: json.RawMessage(`0.1`)}, {Type: "if", Condition: json.RawMessage(`false`),
			Then: []LogicAction{{Type: "call", Scope: "project", Function: "same", Arguments: []LogicArgument{}}},
			Else: []LogicAction{{Type: "message", Text: json.RawMessage(`"else"`)}}}},
		Else: []LogicAction{{Type: "message", Text: json.RawMessage(`"root else"`)}}}}
	got := savegameRuntimeForTest(t, p, "a")
	for _, tc := range []struct{ container, containerID, kind, scope string }{
		{"world", "", "rule", "level"}, {"world", "", "function", "level"},
		{"project", "", "function", "project"}, {"program", "program_0", "rule", "prefab"}, {"program", "program_0", "function", "prefab"},
	} {
		body := savegameRuntimeBodyForTest(t, got, tc.container, tc.containerID, tc.kind, "same")
		if body.Source.Scope != tc.scope || body.Source.Kind != tc.kind || body.Source.ID != "same" || body.GrammarVersion != 7 {
			t.Fatalf("namespace lost: %+v", body)
		}
	}
	body := savegameRuntimeBodyForTest(t, got, "world", "", "function", "same")
	want := []savegameRuntimeBlock{
		{Path: []savegameRuntimeBranch{}, Length: 1},
		{Path: []savegameRuntimeBranch{{0, "then"}}, Length: 2},
		{Path: []savegameRuntimeBranch{{0, "then"}, {1, "then"}}, Length: 1},
		{Path: []savegameRuntimeBranch{{0, "then"}, {1, "else"}}, Length: 1},
		{Path: []savegameRuntimeBranch{{0, "else"}}, Length: 1},
	}
	if !reflect.DeepEqual(body.Blocks, want) {
		t.Fatalf("effective branch topology: %+v", body.Blocks)
	}
	for _, block := range want {
		if !body.validPosition(block.Path, 0) || !body.validPosition(block.Path, block.Length) || body.validPosition(block.Path, -1) || body.validPosition(block.Path, block.Length+1) {
			t.Fatal("nextIndex boundary changed", block)
		}
	}
	for _, path := range [][]savegameRuntimeBranch{{{0, "invalid"}}, {{1, "then"}}, {{0, "then"}, {0, "then"}}, {{-1, "else"}}} {
		if body.validPosition(path, 0) {
			t.Fatal("nonexistent branch accepted", path)
		}
	}
	projectBody := savegameRuntimeBodyForTest(t, got, "project", "", "function", "same")
	if !projectBody.validPosition(nil, 0) || !projectBody.validPosition(nil, 1) || projectBody.validPosition(nil, 2) {
		t.Fatal("function body cursor changed")
	}
}

func savegameRuntimePlacementProject(t *testing.T) GameProject {
	t.Helper()
	p := prefabCoreProject(t)
	p.Version = 12
	for i := range p.Levels {
		p.Levels[i].Scene.Version = 12
		p.Levels[i].Scene.Logic.Version = 7
	}
	p.Prefabs = append(p.Prefabs, authoringProject().Prefabs[0])
	p.Prefabs[0].Objects = append(p.Prefabs[0].Objects, Object{ID: "decoration", Name: "장식", Type: "entity", Scale: 1, ParentID: "door", Components: &Components{Render: &RenderComponent{Shape: "box"}}})
	for i := range p.PrefabInstances {
		p.PrefabInstances[i].IDs.Objects["decoration"] = p.PrefabInstances[i].ID + "_decoration"
	}
	p.PrefabInstances[0].Overrides = []PrefabOverride{{Kind: "rule", SourceID: "pulse", Path: []string{"actions"}, Value: json.RawMessage(`[{"type":"if","condition":true,"then":[{"type":"spawn","prefabId":"enemy","bindings":{"actors":{},"variables":{},"signals":{},"portals":{}}}],"else":[{"type":"wait","seconds":0.2}]}]`)}}
	p.PrefabInstances[0].RuleOrder = []string{"pulse", "enter"}
	p.PrefabInstances[1].Overrides = []PrefabOverride{{Kind: "rule", SourceID: "pulse", Path: []string{}, Remove: true}, {Kind: "object", SourceID: "decoration", Path: []string{}, Remove: true}}
	p.PrefabRuleOrders["a"] = []PrefabRuleSlot{{InstanceID: "a0"}, {InstanceID: "a1"}, {InstanceID: "a0"}, {InstanceID: "a1"}}
	return p
}

func TestSavegameRuntimePlacementOverridesAndLevelNamespaces(t *testing.T) {
	p := savegameRuntimePlacementProject(t)
	got := savegameRuntimeForTest(t, p, "a")
	for _, tc := range []struct{ id, placement, kind, source string }{
		{"a0_door", "a0", "actor", "door"}, {"a1_door", "a1", "actor", "door"},
		{"a0_decoration", "a0", "actor", "decoration"},
		{"a0_pulse", "a0", "rule", "pulse"}, {"a1_enter", "a1", "rule", "enter"},
		{"a0_animate", "a0", "function", "animate"}, {"level:a1_count", "a1", "variable", "level:count"},
		{"entity:a0_door:state", "a0", "variable", "entity:door:state"}, {"a0_typed", "a0", "signal", "typed"},
	} {
		address := savegameRuntimeAddressForTest("a", "world", "", tc.kind, tc.id)
		source, ok := got.Origins.originFor(address)
		kind := tc.kind
		if kind == "actor" {
			kind = "object"
		}
		want := savegameRuntimeSource{Scope: "placement", LevelID: "a", PlacementID: tc.placement, PrefabID: "door-kit", Kind: kind, ID: tc.source}
		if !ok || source != want {
			t.Fatalf("placed origin %+v: got %+v", address, source)
		}
	}
	for _, absent := range []savegameRuntimeAddress{
		savegameRuntimeAddressForTest("a", "world", "", "rule", "a1_pulse"),
		savegameRuntimeAddressForTest("a", "world", "", "actor", "a1_decoration"),
		savegameRuntimeAddressForTest("a", "world", "", "signal", "a0_pulse"), // implicit reference is not a declaration
	} {
		if _, exists := got.Origins.originFor(absent); exists {
			t.Fatal("removed/implicit declaration invented", absent)
		}
	}
	body := savegameRuntimeBodyForTest(t, got, "world", "", "rule", "a0_pulse")
	if len(body.Blocks) != 3 || body.Blocks[0].Length != 1 || body.Blocks[1].Length != 1 || body.Blocks[2].Length != 1 {
		t.Fatal("body described base definition instead of effective override", body)
	}
	var envelope struct {
		Logic struct{ Rules []savegameRuntimeEmittedBody }
	}
	if err := json.Unmarshal(got.Compiled.Behavior, &envelope); err != nil {
		t.Fatal(err)
	}
	ids := []string{}
	for _, rule := range envelope.Logic.Rules {
		ids = append(ids, rule.ID)
	}
	if !slices.Equal(ids, []string{"a0_pulse", "a1_enter", "a0_enter"}) || !bytes.Contains(envelope.Logic.Rules[0].Actions, []byte(`"programId":"program_1"`)) {
		t.Fatal("override lowering/rule order changed", string(got.Compiled.Behavior))
	}
	other := savegameRuntimeForTest(t, p, "b")
	otherBody := savegameRuntimeBodyForTest(t, other, "world", "", "rule", "b0_pulse")
	if len(otherBody.Blocks) != 1 || otherBody.Blocks[0].Length != 2 || otherBody.Source.LevelID != "b" || otherBody.Source.PlacementID != "b0" {
		t.Fatal("override leaked to another level", otherBody)
	}
	for _, level := range []*savegameRuntime{got, other} {
		source, ok := level.Origins.originFor(savegameRuntimeAddressForTest(level.LevelID, "world", "", "actor", "player"))
		if !ok || source.Scope != "level" || source.LevelID != level.LevelID || len(level.Origins.addressesFor(source)) != 2 {
			t.Fatal("ordinary actor/prototype lost level namespace", source)
		}
	}
	if got.Origins.matchesRuntime(other) {
		t.Fatal("same document's different level accepted")
	}
}

func TestSavegameRuntimeDynamicNodesAndCatalogChanges(t *testing.T) {
	p := authoringProject()
	root := p.Prefabs[0].Objects[0]
	child := clonePrefabObject(root)
	child.ID, child.ParentID = "child", root.ID
	p.Prefabs[0].Objects = []Object{child, root} // compiler must still put root first
	unreached := p.Prefabs[0]
	unreached.ID, unreached.Logic = "unused", emptyRuntimeLogic()
	p.Prefabs = append([]PrefabDefinition{unreached}, p.Prefabs...)
	got := savegameRuntimeForTest(t, p, "a")
	var envelope struct{ Programs []compiledPrefabProgram }
	if err := json.Unmarshal(got.Compiled.Behavior, &envelope); err != nil {
		t.Fatal(err)
	}
	if len(envelope.Programs) != 1 || envelope.Programs[0].ID != "program_1" {
		t.Fatal("unreachable definition changed allocation convention")
	}
	nodes := envelope.Programs[0].Nodes
	if nodes[0].ID != root.ID || nodes[1].ID != child.ID || nodes[0].ParentIndex != nil || nodes[1].ParentIndex == nil || *nodes[1].ParentIndex != 0 {
		t.Fatal("root-first topology changed", nodes)
	}
	for _, node := range nodes {
		want := prefabRuntimeSource("enemy", "object", node.ID)
		for _, address := range []savegameRuntimeAddress{
			savegameRuntimeAddressForTest("a", "program", "program_1", "node", node.ID),
			savegameRuntimeAddressForTest("a", "catalog", "", "prototype", node.PrototypeID),
		} {
			if source, ok := got.Origins.originFor(address); !ok || source != want {
				t.Fatal("template/node/prototype mapping lost", address, source)
			}
		}
	}
	deployment, err := p.nativeDeploymentProject()
	if err != nil {
		t.Fatal(err)
	}
	deployed := savegameRuntimeForTest(t, deployment, "a")
	if got.Origins.matchesRuntime(deployed) || got.Origins.CatalogHash == deployed.Origins.CatalogHash {
		t.Fatal("filtered deployment catalog reused editor ordinals")
	}
	for _, manifest := range []savegameRuntimeOrigins{got.Origins, deployed.Origins} {
		addresses := manifest.addressesFor(prefabRuntimeSource("enemy", "prefab", "enemy"))
		if len(addresses) != 1 {
			t.Fatal("prefab ownership missing", addresses)
		}
	}
	p.Prefabs[0].Name = "different unused content"
	other := savegameRuntimeForTest(t, p, "a")
	if !reflect.DeepEqual(got.Compiled, other.Compiled) || got.ContentHash == other.ContentHash || got.Origins.matchesRuntime(other) {
		t.Fatal("same catalog's different source identity was accepted")
	}
}

func TestSavegameRuntimeModernEnvelopeAndLegacyWorldBoundaries(t *testing.T) {
	for _, version := range []int{0, 1, 2, 3, 6, 7} {
		t.Run(fmt.Sprint(version), func(t *testing.T) {
			p := uiCompileProject(t)
			if version != 0 {
				p.Levels[0].Scene.Logic = &GameplayLogic{Version: version, Variables: []LogicVariable{}, Rules: []LogicRule{authoringRule("end", LogicAction{Type: "win", Text: json.RawMessage(`"won"`)}, LogicAction{Type: "message", Text: json.RawMessage(`"after"`)})}}
				if version >= 2 {
					p.Levels[0].Scene.Logic.Signals = []LogicSignal{}
				}
				if version >= 3 {
					p.Levels[0].Scene.Logic.Functions = []LogicFunction{}
				}
			}
			got := savegameRuntimeForTest(t, p, "a")
			if version != 0 {
				body := savegameRuntimeBodyForTest(t, got, "world", "", "rule", "end")
				want := version
				if want >= 3 {
					want = 7
				}
				if body.GrammarVersion != want || body.Blocks[0].Length != 2 {
					t.Fatal("legacy grammar/terminal semantics were upgraded", body)
				}
			} else {
				for _, body := range got.Origins.Bodies {
					if body.Address.Container == "world" {
						t.Fatal("nil world invented a body", body)
					}
				}
			}
		})
	}
	for _, kind := range []string{"ui1", "intent", "empty"} {
		t.Run(kind, func(t *testing.T) {
			p := uiCompileProject(t)
			switch kind {
			case "ui1":
				p.UI.Version, uiActionButton(t, &p.UI.Screens[0]).OnClick = 1, nil
			case "intent":
				uiActionButton(t, &p.UI.Screens[0]).OnClick = &GameUIOnClick{Kind: "intent", Intent: "pause"}
			case "empty":
				p.UI.Screens = []GameUIScreen{}
			}
			got := savegameRuntimeForTest(t, p, "a")
			if len(got.Origins.Bodies) != 0 {
				t.Fatal("empty UI/world invented roots")
			}
		})
	}
	for _, version := range []int{0, 1, 2} {
		t.Run(fmt.Sprintf("legacy%d", version), func(t *testing.T) {
			p := authoringProject()
			p.Levels[0].Scene.Logic = nil
			if version != 0 {
				p.Levels[0].Scene.Logic = &GameplayLogic{Version: version, Variables: []LogicVariable{}, Rules: []LogicRule{}}
				if version >= 2 {
					p.Levels[0].Scene.Logic.Signals = []LogicSignal{}
				}
			}
			raw := contentProjectBytes(t, p)
			got, err := compileSavegameRuntime(raw, "a")
			if got != nil || !errors.Is(err, errSavegameRuntimeOriginsUnsupported) {
				t.Fatal("legacy optional entry was not explicitly unsupported", err)
			}
			if compiled, err := p.compileRuntimeLevel("a"); err != nil || len(compiled.Behavior) != 0 {
				t.Fatal("legacy existing compiler changed", err)
			}
		})
	}
	if got, err := compileSavegameRuntime([]byte(savegameContentFixture), "a"); got != nil || !errors.Is(err, errSavegameRuntimeOriginsUnsupported) {
		t.Fatal("old project entry support changed", err)
	}
	// Resolution contributes static logic; scope cannot be inferred from a raw
	// project version or from the absence of ordinary authored rules.
	p := prefabCoreProject(t)
	p.Version = 12
	for i := range p.Levels {
		p.Levels[i].Scene.Logic.Rules = []LogicRule{}
	}
	got := savegameRuntimeForTest(t, p, "a")
	if len(got.Origins.Bodies) == 0 {
		t.Fatal("resolved modern static logic omitted")
	}
}

func TestSavegameRuntimeUIRootsAndReachability(t *testing.T) {
	p := uiCompileProject(t)
	p.Levels = append(p.Levels, Level{ID: "b", Scene: clonePrefabScene(p.Levels[0].Scene)})
	first := &p.UI.Screens[0]
	first.Levels = []string{"a"}
	button := uiActionButton(t, first)
	button.Visible, button.Enabled = false, false
	button.OnClick.Actions = []LogicAction{{Type: "if", Condition: json.RawMessage(`false`), Then: cloneActions(button.OnClick.Actions), Else: []LogicAction{}}}
	second := cloneGameUI(p.UI).Screens[0]
	second.ID, second.Role, second.Levels = "other", "overlay", []string{}
	uiActionButton(t, &second).OnClick.Actions = []LogicAction{{Type: "message", Text: json.RawMessage(`"all levels"`)}}
	p.UI.Screens = append(p.UI.Screens, second)
	child := clonePrefabs(p.Prefabs)[0]
	child.ID, child.Logic = "drop", emptyRuntimeLogic()
	child.Logic.Functions = []LogicFunction{{ID: "cycle", Name: "cycle", Parameters: []LogicParameter{}, Locals: []LogicLocal{}, ReturnType: "void", Actions: []LogicAction{{Type: "spawn", PrefabID: "enemy", Bindings: authoringBindings()}}}}
	p.Prefabs[0].Logic.Functions = []LogicFunction{{ID: "dormant", Name: "dormant", Parameters: []LogicParameter{}, Locals: []LogicLocal{}, ReturnType: "void", Actions: []LogicAction{{Type: "spawn", PrefabID: "drop", Bindings: authoringBindings()}}}}
	p.Prefabs = append(p.Prefabs, child)
	got := savegameRuntimeForTest(t, p, "a")
	for _, screen := range p.UI.Screens {
		button := uiActionButton(t, &screen)
		body := savegameRuntimeBodyForTest(t, got, "ui", screen.ID, "uiAction", button.ID)
		if body.Source.Scope != "ui" || body.Source.ScreenID != screen.ID || body.Source.ID != button.ID || body.GrammarVersion != 7 {
			t.Fatal("UI screen/node namespace lost", body)
		}
	}
	for _, prefab := range []string{"enemy", "drop"} {
		if len(got.Origins.addressesFor(prefabRuntimeSource(prefab, "prefab", prefab))) != 1 {
			t.Fatal("UI-only recursive/dormant spawn origin omitted", prefab)
		}
	}
	other := savegameRuntimeForTest(t, p, "b")
	if len(other.Origins.Bodies) != 1 || other.Origins.Bodies[0].Source.ScreenID != "other" {
		t.Fatal("scoped UI leaked or all-level root omitted", other.Origins.Bodies)
	}
	if len(other.Origins.addressesFor(prefabRuntimeSource("enemy", "prefab", "enemy"))) != 0 {
		t.Fatal("unreachable program acquired an origin")
	}
	// Shared functions are compiler roots even when not called by a world rule.
	shared := authoringProject()
	shared.ProjectFunctions = []LogicFunction{{ID: "uncalled", Name: "uncalled", Parameters: []LogicParameter{}, Locals: []LogicLocal{}, ReturnType: "void", Actions: cloneActions(shared.Levels[0].Scene.Logic.Rules[0].Actions)}}
	shared.ProjectFunctions[0].Actions[0].Result = ""
	shared.Levels[0].Scene.Logic.Rules = []LogicRule{}
	got = savegameRuntimeForTest(t, shared, "a")
	if len(got.Origins.addressesFor(prefabRuntimeSource("enemy", "prefab", "enemy"))) != 1 {
		t.Fatal("shared-only spawn omitted")
	}
}

func TestSavegameRuntimeOwnershipAndMatching(t *testing.T) {
	p := savegameRuntimePlacementProject(t)
	raw := contentProjectBytes(t, p)
	input := bytes.Clone(raw)
	base := savegameRuntimeForTest(t, p, "a")
	baselineProject, _ := json.Marshal(base.Project)
	baselineCompiled, _ := json.Marshal(base.Compiled)
	baselineOrigins, _ := json.Marshal(base.Origins)
	for name, mutate := range map[string]func(*savegameRuntime){
		"source entry": func(next *savegameRuntime) { next.Origins.Entries[0].Source.ID = "changed" },
		"body length":  func(next *savegameRuntime) { next.Origins.Bodies[0].Blocks[0].Length++ },
		"body source":  func(next *savegameRuntime) { next.Origins.Bodies[0].Source.PlacementID = "changed" },
		"hash":         func(next *savegameRuntime) { next.Origins.ContentHash = "changed" },
		"level":        func(next *savegameRuntime) { next.Origins.LevelID = "b" },
		"version":      func(next *savegameRuntime) { next.Origins.Version++ },
	} {
		t.Run(name, func(t *testing.T) {
			next := savegameRuntimeForTest(t, p, "a")
			mutate(next)
			if next.Origins.matchesRuntime(base) {
				t.Fatal("modified origins accepted against trusted current compilation")
			}
			project, _ := json.Marshal(next.Project)
			compiled, _ := json.Marshal(next.Compiled)
			if !bytes.Equal(project, baselineProject) || !bytes.Equal(compiled, baselineCompiled) {
				t.Fatal("manifest mutation changed authored/compiled storage")
			}
		})
	}
	for name, mutate := range map[string]func(*compiledRuntimeLevel){
		"behavior bytes": func(c *compiledRuntimeLevel) { c.Behavior = append(c.Behavior, ' ') },
		"prototype":      func(c *compiledRuntimeLevel) { c.Prototypes[0].Object.Name = "changed" },
		"scene":          func(c *compiledRuntimeLevel) { c.Scene.Objects[0].Name = "changed" },
		"shared nil":     func(c *compiledRuntimeLevel) { c.Shared = nil },
	} {
		t.Run(name, func(t *testing.T) {
			next := savegameRuntimeForTest(t, p, "a")
			mutate(next.Compiled)
			if base.Origins.matchesRuntime(next) {
				t.Fatal("different current compiled output accepted")
			}
			project, _ := json.Marshal(next.Project)
			origins, _ := json.Marshal(next.Origins)
			if !bytes.Equal(project, baselineProject) || !bytes.Equal(origins, baselineOrigins) {
				t.Fatal("compiled mutation changed authored/manifest storage")
			}
		})
	}
	next := savegameRuntimeForTest(t, p, "a")
	next.Project.PrefabInstances[0].Overrides[0].Value[0] = '!'
	next.Project.Levels[0].Scene.Objects[0].Name = "changed"
	compiled, _ := json.Marshal(next.Compiled)
	origins, _ := json.Marshal(next.Origins)
	if !bytes.Equal(compiled, baselineCompiled) || !bytes.Equal(origins, baselineOrigins) || !bytes.Equal(raw, input) {
		t.Fatal("authored project aliases compiled/manifest/input")
	}
	if !reflect.DeepEqual(base, savegameRuntimeForTest(t, p, "a")) || base.Origins.matchesRuntime(nil) {
		t.Fatal("determinism or absent current compilation check failed")
	}
	address := base.Origins.Entries[0].Address
	for _, mutate := range []func(*savegameRuntimeAddress){
		func(a *savegameRuntimeAddress) { a.Container = "unknown" }, func(a *savegameRuntimeAddress) { a.Kind = "unknown" },
		func(a *savegameRuntimeAddress) { a.ContainerID = "missing" }, func(a *savegameRuntimeAddress) { a.LevelID = "missing" },
	} {
		bad := address
		mutate(&bad)
		if _, ok := base.Origins.originFor(bad); ok {
			t.Fatal("partial address matched", bad)
		}
	}
}

func TestSavegameRuntimeStrictRawAndAdmissionBoundary(t *testing.T) {
	p := uiCompileProject(t)
	p.Identity = saveIdentityFixture(t)
	got := savegameRuntimeForTest(t, p, "a")
	if got.Project.checkSavegameRuntime() != nil || got.Project.checkGameUIRuntime() == nil || got.Project.checkSavegameTemplateRuntime() == nil || got.Project.projectSaveState()["runtimeSupported"] != false {
		t.Fatal("metadata preparation granted runtime admission")
	}
	raw := contentProjectBytes(t, authoringProject())
	for name, bad := range map[string][]byte{
		"duplicate":                bytes.Replace(raw, []byte(`"version":12`), []byte(`"version":12,"version":12`), 1),
		"nested escaped duplicate": bytes.Replace(raw, []byte(`"scale":1`), []byte(`"scale":1,"s\u0063ale":1`), 1),
		"unknown":                  bytes.Replace(raw, []byte(`"version":12`), []byte(`"version":12,"unknown":0`), 1),
		"unicode":                  bytes.Replace(raw, []byte(`"name":`), []byte{'"', 'n', 'a', 'm', 'e', '"', ':', '"', 0xff, '"', ',', '"', 'o', 't', 'h', 'e', 'r', '"', ':'}, 1),
		"future schema":            bytes.Replace(raw, []byte(`"version":12`), []byte(`"version":16`), 1),
		"trailing":                 append(bytes.Clone(raw), []byte(`{}`)...),
		"too large":                bytes.Repeat([]byte{' '}, maxGameFileBytes+1),
	} {
		t.Run(name, func(t *testing.T) {
			before := bytes.Clone(bad)
			result, err := compileSavegameRuntime(bad, "a")
			if err == nil || result != nil || !bytes.Equal(bad, before) {
				t.Fatal("strict raw failure returned partial data or mutated input", err)
			}
		})
	}
	before := bytes.Clone(raw)
	if result, err := compileSavegameRuntime(raw, "missing"); result != nil || err == nil || !bytes.Equal(before, raw) {
		t.Fatal("missing level returned partial data or mutated source")
	}
}

func TestSavegameRuntimeCollectorRejectsMissingOrAmbiguousSources(t *testing.T) {
	p := authoringProject()
	c := savegameRuntimeOriginCollector{project: p, levelID: "a", view: newPrefabLevelView(p.Levels[0].Scene)}
	if _, err := c.worldSource("object", "not-an-authored-member"); err == nil {
		t.Fatal("missing resolver origin silently became ordinary source")
	}
	c.view.Objects["fake"] = PrefabOrigin{InstanceID: "absent", Kind: "object", SourceID: "root"}
	if _, err := c.worldSource("object", "fake"); err == nil {
		t.Fatal("missing placement was ignored")
	}
	source := prefabRuntimeSource("enemy", "rule", "same")
	address := c.add("program", "program_0", "rule", "same", source)
	if err := c.addBody(address, source, 7, json.RawMessage(`[{"type":"if","then":[],"else":[{"type":"message"}]}]`)); err != nil {
		t.Fatal(err)
	}
	body := c.manifest.Bodies[0]
	if !body.validPosition([]savegameRuntimeBranch{{0, "then"}}, 0) || body.validPosition([]savegameRuntimeBranch{{0, "then"}}, 1) || !body.validPosition([]savegameRuntimeBranch{{0, "else"}}, 1) {
		t.Fatal("explicit empty branch lost")
	}
	c.add("program", "program_0", "rule", "same", source)
	if c.validate() == nil {
		t.Fatal("duplicate address accepted")
	}
	c.manifest.Entries = c.manifest.Entries[:1]
	c.manifest.Bodies[0].Source.ID = "changed"
	if c.validate() == nil {
		t.Fatal("body source mismatch accepted")
	}
}

func TestSavegameRuntimeUnicodeKeysAndOriginalSchema(t *testing.T) {
	p := authoringProject()
	p.Levels[0].Scene.Logic.Signals = []LogicSignal{{Name: "신호: α", Type: "number"}}
	p.Levels[0].Scene.Logic.Variables = append(p.Levels[0].Scene.Logic.Variables, LogicVariable{ID: "state", Name: "state", Scope: "entity", Owner: p.Levels[0].Scene.Objects[0].ID, Type: "number", Initial: json.RawMessage(`0`)})
	raw := contentProjectBytes(t, p)
	escaped := bytes.ReplaceAll(raw, []byte("신호: α"), []byte(`\uc2e0\ud638: \u03b1`))
	got := savegameRuntimeForTest(t, p, "a")
	again, err := compileSavegameRuntime(escaped, "a")
	if err != nil || !reflect.DeepEqual(got, again) {
		t.Fatal("escaped Unicode changed source keys", err)
	}
	for kind, id := range map[string]string{"signal": "신호: α", "variable": "entity:" + p.Levels[0].Scene.Objects[0].ID + ":state"} {
		source, ok := got.Origins.originFor(savegameRuntimeAddressForTest("a", "world", "", kind, id))
		if !ok || source.ID != id || source.Kind != kind || source.Scope != "level" {
			t.Fatal("typed key was split or restricted to ID grammar", source)
		}
	}
	// The existing parser promotes an old scene spelling. Keep its source
	// version in ContentHash even when the resulting modern catalog is identical.
	p.Prefabs = []PrefabDefinition{}
	p.Levels[0].Scene.Version = 7
	p.Levels[0].Scene.Logic = &GameplayLogic{Version: 3, Variables: []LogicVariable{}, Signals: []LogicSignal{}, Functions: []LogicFunction{}, Rules: []LogicRule{authoringRule("message", LogicAction{Type: "message", Text: json.RawMessage(`"hello"`)})}}
	raw = contentProjectBytes(t, p)
	oldScene := bytes.Replace(raw, []byte(`"version":7,"name"`), []byte(`"version":1,"name"`), 1)
	if bytes.Equal(raw, oldScene) {
		t.Fatal("source-schema fixture did not replace the scene version")
	}
	canonical := savegameRuntimeForTest(t, p, "a")
	promoted, err := compileSavegameRuntime(oldScene, "a")
	if err != nil || !reflect.DeepEqual(canonical.Compiled, promoted.Compiled) || canonical.ContentHash == promoted.ContentHash || canonical.Origins.matchesRuntime(promoted) {
		t.Fatal("source schema was lost at the parse/compile boundary", err)
	}
}

func TestSavegameRuntimeAssetOwnership(t *testing.T) {
	p := authoringProject()
	p.Assets = []Asset{{ID: "mesh", Name: "mesh", Model: triangleAsset()}}
	p.Prefabs[0].Objects[0].AssetID = "mesh"
	p.Prefabs[0].Objects[0].Components.Render.Shape = "model"
	for _, direction := range []string{"project to compiled", "compiled to project"} {
		for _, buffer := range []string{"vertices", "indices"} {
			t.Run(direction+"/"+buffer, func(t *testing.T) {
				got := savegameRuntimeForTest(t, p, "a")
				var source, target *Asset
				if direction == "project to compiled" {
					source, target = &got.Project.Assets[0], &got.Compiled.Scene.Assets[0]
				} else {
					source, target = &got.Compiled.Scene.Assets[0], &got.Project.Assets[0]
				}
				before, _ := json.Marshal(target)
				if buffer == "vertices" {
					source.Model.Vertices[0]++
				} else {
					source.Model.Indices[0] = (source.Model.Indices[0] + 1) % 3
				}
				after, _ := json.Marshal(target)
				if !bytes.Equal(before, after) {
					t.Fatal("returned authored/compiled mesh buffers alias")
				}
			})
		}
	}
}
