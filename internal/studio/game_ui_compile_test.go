package studioapp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"vibereal.studio/editor/internal/enginewire"
)

func uiCompileProject(t *testing.T) GameProject {
	t.Helper()
	p := authoringProject()
	p.Version = 13
	p.Levels[0].Scene.Logic = nil
	p.UI = cloneGameUI(gameUITestProject(t).UI)
	p.UI.Version = 2
	p.UI.Screens = p.UI.Screens[:1]
	s := &p.UI.Screens[0]
	s.Levels = []string{}
	for i := range s.Nodes {
		s.Nodes[i].Bindings = nil
	}
	uiActionButton(t, s).OnClick = &GameUIOnClick{Kind: "actions", Actions: []LogicAction{{Type: "spawn", PrefabID: "enemy", Bindings: authoringBindings()}}}
	return p
}

type uiCompileEnvelope struct {
	Version          int
	Logic            json.RawMessage
	ProjectFunctions json.RawMessage
	Programs         []compiledPrefabProgram
	UIActions        struct {
		Version, ActionVersion int
		Entries                []compiledUIActionEntry
	}
}

func uiCompileRead(t *testing.T, p GameProject, level string) (*compiledRuntimeLevel, uiCompileEnvelope) {
	t.Helper()
	if err := p.validate(); err != nil {
		t.Fatal("fixture", err)
	}
	c, err := p.compileRuntimeLevel(level)
	if err != nil {
		t.Fatal(err)
	}
	var e uiCompileEnvelope
	if err := json.Unmarshal(c.Behavior, &e); err != nil {
		t.Fatal(err)
	}
	return c, e
}

func TestGameUICompileWorldVersionsAndEmptyUI(t *testing.T) {
	for _, version := range []int{0, 1, 2, 3, 6, 7} {
		t.Run(fmt.Sprint(version), func(t *testing.T) {
			p := uiCompileProject(t)
			if version != 0 {
				logic := &GameplayLogic{Version: version, Variables: []LogicVariable{}, Rules: []LogicRule{authoringRule("end", LogicAction{Type: "win", Text: json.RawMessage(`"won"`)}, LogicAction{Type: "message", Text: json.RawMessage(`"after"`)})}}
				if version >= 2 {
					logic.Signals = []LogicSignal{}
				}
				if version >= 3 {
					logic.Functions = []LogicFunction{}
				}
				p.Levels[0].Scene.Logic = logic
			}
			before := gameUITestJSON(t, p)
			c, e := uiCompileRead(t, p, "a")
			if e.Version != 3 || e.UIActions.Version != 1 || e.UIActions.ActionVersion != 7 || len(e.UIActions.Entries) != 1 || len(e.Programs) != 1 || c.Scene.Logic != nil || len(c.Shared) != 0 {
				t.Fatal("compiled3 boundary", string(c.Behavior))
			}
			var world GameplayLogic
			if err := json.Unmarshal(e.Logic, &world); err != nil {
				t.Fatal(err)
			}
			if version == 0 {
				if world.Version != 1 || string(e.Logic) != `{"rules":[],"variables":[],"version":1}` {
					t.Fatal("nil world not explicit internal empty1", string(e.Logic))
				}
			} else if version < 3 {
				canonical, err := enginewire.PayloadJSON(p.Levels[0].Scene.Logic)
				if err != nil || !bytes.Equal(e.Logic, canonical) {
					t.Fatal("legacy world grammar/version changed", string(e.Logic))
				}
			} else if world.Version != 7 {
				t.Fatal("existing modern lowering changed")
			}
			again, _ := p.compileRuntimeLevel("a")
			if !reflect.DeepEqual(c, again) || !bytes.Equal(before, gameUITestJSON(t, p)) {
				t.Fatal("non-determinism or source mutation")
			}
		})
	}
	for _, kind := range []string{"ui1", "intent", "empty"} {
		t.Run(kind, func(t *testing.T) {
			p := uiCompileProject(t)
			button := uiActionButton(t, &p.UI.Screens[0])
			switch kind {
			case "ui1":
				p.UI.Version, button.OnClick = 1, nil
			case "intent":
				button.OnClick = &GameUIOnClick{Kind: "intent", Intent: "pause"}
			case "empty":
				p.UI.Screens = []GameUIScreen{}
			}
			c, e := uiCompileRead(t, p, "a")
			if e.Version != 3 || e.UIActions.Entries == nil || len(e.UIActions.Entries) != 0 || bytes.Contains(c.Behavior, []byte(`"png"`)) {
				t.Fatal("UI mode or separate visual catalog lost", string(c.Behavior))
			}
		})
	}
}

func TestGameUICompileActionTableIncludedInBehaviorBudget(t *testing.T) {
	for _, count := range []int{1, 112} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			p := uiCompileProject(t)
			screen := &p.UI.Screens[0]
			button := *uiActionButton(t, screen)
			var root GameUINode
			for _, node := range screen.Nodes {
				if node.ID == screen.Root {
					root = node
				}
			}
			button.Parent = root.ID
			text, _ := json.Marshal(strings.Repeat("가", 160))
			branch := make([]LogicAction, 5)
			for i := range branch {
				branch[i] = LogicAction{Type: "message", Text: text}
			}
			actions := make([]LogicAction, 16)
			for i := range actions {
				actions[i] = LogicAction{Type: "if", Condition: json.RawMessage(`true`), Then: cloneActions(branch), Else: []LogicAction{}}
			}
			button.OnClick = &GameUIOnClick{Kind: "actions", Actions: actions}
			screen.Nodes = []GameUINode{root}
			for i := 0; i < count; i++ {
				node := button
				node.ID = fmt.Sprintf("heavy_%d", i)
				screen.Nodes = append(screen.Nodes, node)
			}
			if err := p.validate(); err != nil {
				t.Fatal("within public per-button/project budget", err)
			}
			before := gameUITestJSON(t, p)
			compiled, err := p.compileRuntimeLevel("a")
			if count == 1 {
				if err != nil || compiled == nil {
					t.Fatal("small action table rejected", err)
				}
			} else if err == nil || compiled != nil || !strings.Contains(err.Error(), "4 MiB") {
				t.Fatal("aggregate action table bypassed existing behavior budget", err)
			}
			if !bytes.Equal(before, gameUITestJSON(t, p)) {
				t.Fatal("budget result mutated authoring")
			}
		})
	}
}

func TestGameUICompileApplicableClosureDeploymentAndIsolation(t *testing.T) {
	p := uiCompileProject(t)
	p.Version = gameProjectAudioAssetsVersion
	p.ComponentTypes = []ComponentTypeDefinition{}
	p.UI.Version = gameUIActionsVersion
	wav := projectWAVFixture(8000, 1, 8, bytes.Repeat([]byte{128}, 8))
	p.Assets = []Asset{
		{ID: "spawnModel", Name: "생성 모델", Model: triangleAsset()},
		{ID: "unusedModel", Name: "미사용", Model: triangleAsset()},
		audioAssetFixture("audio_ui", "버튼 효과음", wav),
		audioAssetFixture("audio_unused", "미사용 WAV", wav),
	}
	p.Prefabs[0].Objects[0].AssetID = "spawnModel"
	p.Prefabs[0].Objects[0].Components.Render.Shape = "model"
	child := clonePrefabs(p.Prefabs)[0]
	child.ID, child.Name = "drop", "드롭"
	child.Objects[0].AssetID = ""
	child.Objects[0].Components.Render.Shape = "box"
	child.Logic = emptyRuntimeLogic()
	child.Logic.Functions = []LogicFunction{{ID: "cycle", Name: "순환", Parameters: []LogicParameter{}, Locals: []LogicLocal{}, ReturnType: "void", Actions: []LogicAction{{Type: "spawn", PrefabID: "enemy", Bindings: authoringBindings()}}}}
	p.Prefabs[0].Logic.Functions = []LogicFunction{{ID: "dormant", Name: "휴면", Parameters: []LogicParameter{}, Locals: []LogicLocal{}, ReturnType: "void", Actions: []LogicAction{{Type: "spawn", PrefabID: "drop", Bindings: authoringBindings()}}}}
	p.Prefabs = append(p.Prefabs, child)
	unused := clonePrefabs([]PrefabDefinition{child})[0]
	unused.ID, unused.Logic = "unused", emptyRuntimeLogic()
	p.Prefabs = append(p.Prefabs, unused)
	b := clonePrefabScene(p.Levels[0].Scene)
	p.Levels = append(p.Levels, Level{ID: "b", Scene: b})
	s := &p.UI.Screens[0]
	s.Levels = []string{"a"}
	button := uiActionButton(t, s)
	button.Visible, button.Enabled = false, false
	button.OnClick.Actions = []LogicAction{{Type: "if", Condition: json.RawMessage(`false`), Then: cloneActions(button.OnClick.Actions), Else: []LogicAction{
		{Type: "message", Text: json.RawMessage(`"prefabId enemy program_0"`)},
		{Type: "playAudio", AudioAssetID: "audio_ui", Bus: "effects"},
	}}}
	before := gameUITestJSON(t, p)
	a, ae := uiCompileRead(t, p, "a")
	other, be := uiCompileRead(t, p, "b")
	if len(ae.Programs) != 2 || len(a.Scene.Assets) != 2 || a.Scene.Assets[0].ID != "spawnModel" || a.Scene.Assets[1].ID != "audio_ui" || len(ae.UIActions.Entries) != 1 || len(be.Programs) != 0 || len(be.UIActions.Entries) != 0 || len(other.Scene.Assets) != 0 {
		t.Fatal("UI applicability or recursive dormant closure lost")
	}
	if bytes.Contains(ae.UIActions.Entries[0].Actions, []byte(`"prefabId"`)) || !bytes.Contains(ae.UIActions.Entries[0].Actions, []byte(`"spawnProgram"`)) || !bytes.Contains(ae.UIActions.Entries[0].Actions, []byte(`"prefabId enemy program_0"`)) {
		t.Fatal("lowering changed strings or missed action")
	}
	deployment, err := p.nativeDeploymentProject()
	if err != nil || len(deployment.Prefabs) != 2 || len(deployment.Assets) != 2 || deployment.Assets[0].ID != "spawnModel" || deployment.Assets[1].ID != "audio_ui" || !bytes.Equal(gameUITestJSON(t, deployment.UI), gameUITestJSON(t, p.UI)) {
		t.Fatal("UI-only deployment dependencies/UI lost", err)
	}
	uiActionButton(t, &deployment.UI.Screens[0]).OnClick.Actions[0].Then[0].PrefabID = "changed"
	a.Prototypes[0].Object.Name = "changed"
	a.Behavior[0] = 'x'
	if !bytes.Equal(before, gameUITestJSON(t, p)) {
		t.Fatal("compiled/deployment result aliases authored UI")
	}
	bad := p.editable()
	uiActionButton(t, &bad.UI.Screens[0]).OnClick.Actions[0].Then[0].PrefabID = "missing"
	badBefore := gameUITestJSON(t, bad)
	if result, err := bad.compileRuntimeLevel("a"); err == nil || result != nil || !bytes.Equal(badBefore, gameUITestJSON(t, bad)) {
		t.Fatal("failed compile published a partial result or mutated source")
	}
	p.Identity = saveIdentityFixture(t)
	packaged, err := marshalGameRuntimeProject(p)
	if err != nil {
		t.Fatal("marshal UI WAV runtime project:", err)
	}
	packagedProject, err := unmarshalGameRuntimeProject(packaged)
	if err != nil || len(packagedProject.Assets) != 3 || packagedProject.Assets[2].ID != "audio_ui" {
		t.Fatalf("packaged runtime must retain only UI-referenced WAV assets: assets=%+v err=%v", packagedProject.Assets, err)
	}
}

func TestGameUICompileNonUICompatibility(t *testing.T) {
	for _, version := range []int{1, 2, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13} {
		t.Run(fmt.Sprint(version), func(t *testing.T) {
			p := singleLevel(sample())
			p.Version = version
			if version >= 8 {
				p.ProjectFunctions = []LogicFunction{}
			}
			if version >= 11 {
				p.Prefabs, p.PrefabInstances, p.PrefabRuleOrders = []PrefabDefinition{}, []PrefabInstance{}, map[string][]PrefabRuleSlot{}
			}
			before := gameUITestJSON(t, p)
			c, err := p.compileRuntimeLevel(p.ActiveLevelID)
			if err != nil || c.Behavior != nil || c.Prototypes != nil || !bytes.Equal(before, gameUITestJSON(t, p)) {
				t.Fatal("no-UI empty legacy route changed", err)
			}
		})
	}
	p := authoringProject()
	c, err := p.compileRuntimeLevel("a")
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(c.Behavior, &fields)
	if string(fields["version"]) != "2" || len(fields) != 4 || fields["uiActions"] != nil {
		t.Fatal("existing compiled2 envelope changed")
	}
	for _, version := range []int{1, 2} {
		p.Levels[0].Scene.Logic = &GameplayLogic{Version: version, Variables: []LogicVariable{}, Rules: []LogicRule{}}
		if version == 2 {
			p.Levels[0].Scene.Logic.Signals = []LogicSignal{}
		}
		c, err := p.compileRuntimeLevel("a")
		if err != nil || c.Behavior != nil || c.Scene.Logic.Version != version {
			t.Fatal("no-UI legacy early return changed", err)
		}
	}
}

func TestGameUICompileFunctionUsageDirectAndSpawnClosure(t *testing.T) {
	p := uiCompileProject(t)
	fn := func(id string, actions ...LogicAction) LogicFunction {
		return LogicFunction{ID: id, Name: id, Parameters: []LogicParameter{}, Locals: []LogicLocal{}, ReturnType: "void", Actions: actions}
	}
	call := func(id string) LogicAction {
		return LogicAction{Type: "call", Scope: "project", Function: id, Arguments: []LogicArgument{}}
	}
	p.ProjectFunctions = []LogicFunction{fn("start", LogicAction{Type: "spawn", PrefabID: "enemy", Bindings: authoringBindings()}), fn("indirect", call("end")), fn("end", call("indirect")), fn("unused", LogicAction{Type: "message", Text: json.RawMessage(`"unused"`)})}
	p.Prefabs[0].Logic.Functions = []LogicFunction{fn("dormant", call("indirect"))}
	p.Levels = append(p.Levels, Level{ID: "b", Scene: clonePrefabScene(p.Levels[0].Scene)})
	p.UI.Screens[0].Levels = []string{"a"}
	button := uiActionButton(t, &p.UI.Screens[0])
	button.OnClick.Actions = []LogicAction{{Type: "if", Condition: json.RawMessage(`true`), Then: []LogicAction{call("start")}, Else: []LogicAction{}}}
	second := cloneGameUI(p.UI).Screens[0]
	second.ID, second.Levels = "second", []string{"b"}
	uiActionButton(t, &second).OnClick.Actions = []LogicAction{{Type: "startTask", Scope: "project", Function: "end", Arguments: []LogicArgument{}, Name: "ui_task", Target: json.RawMessage(`"player"`)}}
	p.UI.Screens = append(p.UI.Screens, second)
	if err := p.validate(); err != nil {
		t.Fatal(err)
	}
	before := gameUITestJSON(t, p)
	usage, err := p.functionUsage()
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range usage {
		ids := []string{}
		for _, l := range u.Levels {
			ids = append(ids, l.ID)
		}
		want := []string{"a", "b"}
		if u.FunctionID == "start" {
			want = []string{"a"}
		}
		if u.FunctionID == "unused" {
			want = []string{}
		}
		if !slices.Equal(ids, want) {
			t.Fatal("UI function level closure", u.FunctionID, ids, want)
		}
	}
	first := usage[0].References[0]
	if first.Scope != "ui" || first.LevelID != "a" || first.ScreenID != p.UI.Screens[0].ID || first.NodeID != button.ID || first.OwnerKind != "uiButton" || !strings.Contains(first.OwnerName, p.UI.Screens[0].Name) || !strings.HasSuffix(first.Path, ".onClick.actions[0].then[0]") {
		t.Fatal("UI reference identity/path absent", first)
	}
	secondRef := usage[2].References[0]
	if secondRef.ScreenID != "second" || secondRef.NodeID != button.ID || secondRef.LevelID != "b" {
		t.Fatal("same node ID across screens conflated", secondRef)
	}
	if !bytes.Equal(before, gameUITestJSON(t, p)) {
		t.Fatal("usage mutated source")
	}
	// UI directly spawning the same prefab must mark its dormant shared uses,
	// even when no project function call appears in the button itself.
	uiActionButton(t, &p.UI.Screens[0]).OnClick.Actions = []LogicAction{{Type: "spawn", PrefabID: "enemy", Bindings: authoringBindings()}}
	usage, err = p.functionUsage()
	if err != nil || len(usage[0].Levels) != 0 || len(usage[1].Levels) != 2 {
		t.Fatal("direct UI spawn usage missing", err, usage)
	}
}
