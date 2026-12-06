package studioapp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// Test-owned wire views keep these assertions independent of the projector's
// private Go structs. The separate actual-Goja tests exercise the JS consumers.
type savegameBasisTestPrototype struct {
	ID         string `json:"id"`
	Controller bool   `json:"controller"`
}
type savegameBasisTestSeed struct {
	ID          string `json:"id"`
	PrototypeID string `json:"prototypeId"`
	ParentID    string `json:"parentId,omitempty"`
	Active      bool   `json:"active"`
}
type savegameBasisTestNode struct {
	ID          string `json:"id"`
	PrototypeID string `json:"prototypeId"`
	ParentIndex *int   `json:"parentIndex,omitempty"`
}
type savegameBasisTestProgram struct {
	ID    string                  `json:"id"`
	Nodes []savegameBasisTestNode `json:"nodes"`
}
type savegameBasisTestIdentityLevel struct {
	LevelID     string                       `json:"levelId"`
	CatalogHash string                       `json:"catalogHash"`
	Prototypes  []savegameBasisTestPrototype `json:"prototypes"`
	Seeds       []savegameBasisTestSeed      `json:"seeds"`
	Programs    []savegameBasisTestProgram   `json:"programs"`
}
type savegameBasisTestVariable struct {
	ID      string   `json:"id"`
	Scope   string   `json:"scope"`
	Type    string   `json:"type"`
	Owner   string   `json:"owner,omitempty"`
	Options []string `json:"options,omitempty"`
}
type savegameBasisTestInput struct {
	ID      string   `json:"id"`
	Type    string   `json:"type"`
	Options []string `json:"options,omitempty"`
}
type savegameBasisTestContext struct {
	Variables       []savegameBasisTestVariable `json:"variables"`
	Signals         []LogicSignal               `json:"signals"`
	ImplicitSignals []string                    `json:"implicitSignals"`
}
type savegameBasisTestDeclarationProgram struct {
	ID string `json:"id"`
	savegameBasisTestContext
	Inputs struct {
		Variables []savegameBasisTestInput `json:"variables"`
		Signals   []savegameBasisTestInput `json:"signals"`
	} `json:"inputs"`
}
type savegameBasisTestDeclarationLevel struct {
	LevelID     string                                `json:"levelId"`
	CatalogHash string                                `json:"catalogHash"`
	World       savegameBasisTestContext              `json:"world"`
	Programs    []savegameBasisTestDeclarationProgram `json:"programs"`
}
type savegameBasisTestDocument struct {
	Version  int `json:"version"`
	Identity struct {
		ContentHash string                           `json:"contentHash"`
		Levels      []savegameBasisTestIdentityLevel `json:"levels"`
	} `json:"identity"`
	Declarations struct {
		Version     int                                 `json:"version"`
		ContentHash string                              `json:"contentHash"`
		Levels      []savegameBasisTestDeclarationLevel `json:"levels"`
	} `json:"declarations"`
}

func savegameBasisTestJSON(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func savegameBasisReadForTest(t *testing.T, p GameProject, levelID string) (*savegameBasisInputs, savegameBasisTestDocument, *savegameRuntime) {
	t.Helper()
	raw := contentProjectBytes(t, p)
	before := bytes.Clone(raw)
	got, err := compileSavegameBasisInputs(raw, levelID)
	if err != nil {
		t.Fatal(err)
	}
	prepared, err := compileSavegameRuntime(raw, levelID)
	if err != nil {
		t.Fatal(err)
	}
	var doc savegameBasisTestDocument
	encoded := savegameBasisTestJSON(t, got)
	if err := json.Unmarshal(encoded, &doc); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(raw, before) || doc.Version != 1 || doc.Declarations.Version != 1 || len(doc.Identity.Levels) != 1 || len(doc.Declarations.Levels) != 1 {
		t.Fatal("input mutation, version or selected-level cardinality", string(encoded))
	}
	if doc.Identity.ContentHash != contentHashForTest(t, raw) || doc.Identity.ContentHash != prepared.ContentHash || doc.Declarations.ContentHash != doc.Identity.ContentHash {
		t.Fatal("projection lost original raw content association")
	}
	if doc.Identity.Levels[0].LevelID != levelID || doc.Declarations.Levels[0].LevelID != levelID || doc.Identity.Levels[0].CatalogHash != prepared.Origins.CatalogHash || doc.Declarations.Levels[0].CatalogHash != prepared.Origins.CatalogHash {
		t.Fatal("projection lost actual selected compiler catalog association")
	}
	savegameBasisArraysForTest(t, doc)
	var generic any
	if err := json.Unmarshal(encoded, &generic); err != nil {
		t.Fatal(err)
	}
	var walk func(any)
	walk = func(value any) {
		switch v := value.(type) {
		case map[string]any:
			for key, child := range v {
				switch key {
				case "initial", "portal", "actors", "portals", "requires", "logic", "rules", "functions", "projectFunctions", "uiActions", "session", "visitEpoch":
					t.Fatalf("non-basis field leaked: %s", key)
				}
				if key == "name" {
					if _, hasID := v["id"]; hasID {
						t.Fatal("display name leaked into a declaration")
					}
				}
				walk(child)
			}
		case []any:
			for _, child := range v {
				walk(child)
			}
		}
	}
	walk(generic)
	return got, doc, prepared
}

func TestCompileSavegameWorldBasisInputsKeepsCheckpointLevelOrder(t *testing.T) {
	p := authoringProject()
	p.Levels = append(p.Levels, Level{ID: "b", Scene: clonePrefabScene(p.Levels[0].Scene)})
	raw := contentProjectBytes(t, p)
	before := bytes.Clone(raw)
	got, err := compileSavegameWorldBasisInputs(raw, []string{"b", "a"})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(raw, before) || got.Version != 1 || got.Identity.ContentHash != contentHashForTest(t, raw) || got.Identity.ContentHash != got.Declarations.ContentHash ||
		got.Declarations.Version != 1 || len(got.Identity.Levels) != 2 || len(got.Declarations.Levels) != 2 {
		t.Fatalf("whole-world basis changed input or lost levels: %+v", got)
	}
	for i, want := range []string{"b", "a"} {
		identity, declarations := got.Identity.Levels[i], got.Declarations.Levels[i]
		if identity.LevelID != want || declarations.LevelID != want || identity.CatalogHash == "" || identity.CatalogHash != declarations.CatalogHash {
			t.Fatalf("level %d lost requested order or source catalog association: identity=%+v declarations=%+v", i, identity, declarations)
		}
		individual, err := compileSavegameBasisInputs(raw, want)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(identity, individual.Identity.Levels[0]) || !reflect.DeepEqual(declarations, individual.Declarations.Levels[0]) {
			t.Fatalf("whole-world basis differs from individual source compile for %s", want)
		}
	}
	for _, levels := range [][]string{nil, {}, {"a", "a"}, {"bad/id"}, {"missing"}, make([]string, 257)} {
		if basis, err := compileSavegameWorldBasisInputs(raw, levels); err == nil || basis != nil {
			t.Fatalf("accepted malformed whole-world level list %v", levels)
		}
	}
}

func savegameBasisArraysForTest(t *testing.T, d savegameBasisTestDocument) {
	t.Helper()
	for _, level := range d.Identity.Levels {
		if level.Prototypes == nil || level.Seeds == nil || level.Programs == nil {
			t.Fatal("identity array encoded as null")
		}
		for _, p := range level.Programs {
			if p.Nodes == nil {
				t.Fatal("program nodes encoded as null")
			}
		}
	}
	check := func(c savegameBasisTestContext) {
		if c.Variables == nil || c.Signals == nil || c.ImplicitSignals == nil {
			t.Fatal("declaration array encoded as null")
		}
	}
	for _, level := range d.Declarations.Levels {
		check(level.World)
		if level.Programs == nil {
			t.Fatal("declaration programs encoded as null")
		}
		for _, p := range level.Programs {
			check(p.savegameBasisTestContext)
			if p.Inputs.Variables == nil || p.Inputs.Signals == nil {
				t.Fatal("private input array encoded as null")
			}
		}
	}
}

func savegameBasisVariableForTest(t *testing.T, c savegameBasisTestContext, key string) savegameBasisTestVariable {
	t.Helper()
	for _, v := range c.Variables {
		got := v.Scope + ":" + v.ID
		if v.Scope == "entity" {
			got = "entity:" + v.Owner + ":" + v.ID
		}
		if got == key {
			return v
		}
	}
	t.Fatalf("missing effective declaration %q", key)
	return savegameBasisTestVariable{}
}

func savegameBasisNodeProject(t *testing.T) GameProject {
	t.Helper()
	p := authoringProject()
	p.Levels[0].Scene.Objects = append(p.Levels[0].Scene.Objects, Object{ID: "seedAnchor", Name: "anchor", Type: "entity", Scale: 1, Components: &Components{Render: &RenderComponent{Shape: "box"}}}, Object{ID: "seedChild", Name: "child", Type: "entity", Scale: 1, ParentID: "seedAnchor", Components: &Components{Render: &RenderComponent{Shape: "box"}}})
	d := &p.Prefabs[0]
	root := d.Objects[0]
	root.Type, root.Components, root.Portal = "gate", nil, &Portal{LevelID: "binding:exit"}
	d.Objects = []Object{{ID: "leaf", Name: "leaf", Type: "entity", Scale: 1, ParentID: "branch", Components: &Components{Render: &RenderComponent{Shape: "box"}}}, {ID: "branch", Name: "branch", Type: "entity", Scale: 1, ParentID: root.ID, Components: &Components{Render: &RenderComponent{Shape: "box"}}}, root}
	d.Inputs.Portals = []PrefabPortalInput{{ID: "exit", Name: "display-only-exit"}}
	destination := clonePrefabScene(p.Levels[0].Scene)
	destination.Logic = nil
	p.Levels = append(p.Levels, Level{ID: "b", Scene: destination})
	p.Levels[0].Scene.Logic.Rules[0].Actions[0].Bindings.Portals["exit"] = Portal{LevelID: "b"}
	unused := clonePrefabs(p.Prefabs)[0]
	unused.ID, unused.Name = "unused", "unused"
	p.Prefabs = append([]PrefabDefinition{unused}, p.Prefabs...)
	return p
}

func TestSavegameBasisInputsSeedsPrototypesAndEmittedNodeOrder(t *testing.T) {
	for _, tc := range []struct {
		name    string
		project GameProject
	}{{"player and forward nodes", savegameBasisNodeProject(t)}, {"component controller and placed parents", savegameRuntimePlacementProject(t)}} {
		t.Run(tc.name, func(t *testing.T) {
			_, doc, prepared := savegameBasisReadForTest(t, tc.project, "a")
			visit, err := seedRuntimeVisit(savegameBasisTestJSON(t, prepared.Compiled.Scene), savegameBasisTestJSON(t, prepared.Compiled.Shared), "basis-test", "a", prepared.Compiled)
			if err != nil {
				t.Fatal(err)
			}
			var config struct {
				Catalog []savegameBasisTestPrototype `json:"catalog"`
				Actors  []savegameBasisTestSeed      `json:"actors"`
			}
			if err := json.Unmarshal(visit.config, &config); err != nil {
				t.Fatal(err)
			}
			level := doc.Identity.Levels[0]
			if !reflect.DeepEqual(level.Prototypes, config.Catalog) || !reflect.DeepEqual(level.Seeds, config.Actors) {
				t.Fatal("identity differs from actual seedRuntimeVisit config")
			}
			controllers, parented := 0, false
			for _, p := range level.Prototypes {
				if p.Controller {
					controllers++
				}
			}
			for _, s := range level.Seeds {
				if !s.Active {
					t.Fatal("authored seed not initially active")
				}
				parented = parented || s.ParentID != ""
			}
			if controllers != 1 || !parented {
				t.Fatal("controller or seed-parent fixture was not exercised")
			}
			var envelope struct{ Programs []compiledPrefabProgram }
			if err := json.Unmarshal(prepared.Compiled.Behavior, &envelope); err != nil {
				t.Fatal(err)
			}
			if len(level.Programs) != len(envelope.Programs) {
				t.Fatal("emitted program set changed")
			}
			for i, p := range envelope.Programs {
				want := savegameBasisTestProgram{ID: p.ID, Nodes: []savegameBasisTestNode{}}
				for _, n := range p.Nodes {
					want.Nodes = append(want.Nodes, savegameBasisTestNode{n.ID, n.PrototypeID, n.ParentIndex})
				}
				if !reflect.DeepEqual(level.Programs[i], want) {
					t.Fatal("actual emitted node identity changed")
				}
			}
			if tc.name == "player and forward nodes" {
				if len(level.Programs) != 1 || level.Programs[0].ID != "program_1" || len(level.Prototypes) != len(level.Seeds)+3 {
					t.Fatal("unreachable prefab changed compiler ordinal/catalog coverage")
				}
				n := level.Programs[0].Nodes
				if n[0].ID != "enemyRoot" || n[0].ParentIndex != nil || n[1].ID != "leaf" || n[1].ParentIndex == nil || *n[1].ParentIndex != 2 || n[2].ParentIndex == nil || *n[2].ParentIndex != 0 {
					t.Fatal("root-first, forward parent or zero parent was lost", n)
				}
				if envelope.Programs[0].Nodes[0].Portal == nil {
					t.Fatal("portal-omission fixture did not contain a portal")
				}
			}
		})
	}
}

func savegameBasisSignalProject(t *testing.T) GameProject {
	t.Helper()
	p := authoringProject()
	world := p.Levels[0].Scene.Logic
	world.Variables = append(world.Variables, LogicVariable{ID: "choice", Name: "display-only-choice", Scope: "level", Type: "string", Initial: json.RawMessage(`"red"`), Options: []string{"red", "blue"}}, LogicVariable{ID: "state", Name: "state", Scope: "entity", Owner: p.Levels[0].Scene.Objects[0].ID, Type: "number", Initial: json.RawMessage(`0`)})
	world.Signals = []LogicSignal{{Name: "declared", Type: "number"}, {Name: "unused_declaration", Type: "boolean"}}
	bindings := world.Rules[0].Actions[0].Bindings
	bindings.Variables["state"], bindings.Signals["done"], bindings.Signals["typed"] = "level:choice", "from_spawn", "declared"
	world.Rules[0].Actions = append(world.Rules[0].Actions, LogicAction{Type: "if", Condition: json.RawMessage(`true`), Then: []LogicAction{{Type: "emit", Name: "nested"}, {Type: "emit", Name: "binding:worldliteral"}, {Type: "emit", Name: "declared", Payload: json.RawMessage(`1`)}}, Else: []LogicAction{{Type: "emit", Name: "nested"}}})
	world.Rules = append(world.Rules, LogicRule{ID: "subscription", Name: "subscription", Event: LogicEvent{Type: "signal", Name: "subscription"}, Conditions: []LogicCondition{}, Actions: []LogicAction{{Type: "message", Text: json.RawMessage(`"ordinary text"`)}}})
	world.Functions = []LogicFunction{{ID: "unused", Name: "display-only-function", Parameters: []LogicParameter{}, Locals: []LogicLocal{}, ReturnType: "void", Actions: []LogicAction{{Type: "emit", Name: "unused_function"}}}}
	d := &p.Prefabs[0]
	d.Inputs.Variables = []PrefabVariableInput{{ID: "state", Name: "display-only-variable-input", Type: "string", Options: []string{"red", "blue"}}}
	d.Inputs.Signals = []PrefabSignalInput{{ID: "done", Name: "display-only-signal-input", Type: "none"}, {ID: "typed", Name: "typed", Type: "number"}}
	d.Logic.Variables = append(d.Logic.Variables, LogicVariable{ID: "state", Name: "display-only-private", Scope: "entity", Owner: d.RootID, Type: "string", Initial: json.RawMessage(`"red"`), Options: []string{"red", "blue"}})
	d.Logic.Rules[0].Actions = append(d.Logic.Rules[0].Actions, LogicAction{Type: "emit", Name: "binding:done"}, LogicAction{Type: "emit", Name: "binding:typed", Payload: json.RawMessage(`1`)})
	childBindings := authoringBindings()
	childBindings.Signals["channel"] = "binding:done"
	d.Logic.Functions = []LogicFunction{{ID: "unused", Name: "unused", Parameters: []LogicParameter{}, Locals: []LogicLocal{}, ReturnType: "void", Actions: []LogicAction{{Type: "if", Condition: json.RawMessage(`true`), Then: []LogicAction{{Type: "spawn", PrefabID: "listener", Bindings: childBindings}}, Else: []LogicAction{{Type: "emit", Name: "private_unused"}}}}}}
	listener := authoringProject().Prefabs[0]
	listener.ID, listener.Name, listener.Logic = "listener", "listener", emptyRuntimeLogic()
	listener.Inputs.Signals = []PrefabSignalInput{{ID: "channel", Name: "channel", Type: "none"}}
	p.Prefabs = append(p.Prefabs, listener)
	// Shared functions cannot emit or capture signal inputs. Exercise exclusion
	// with a valid shared body; the UI root below does contain a real signal use.
	p.ProjectFunctions = []LogicFunction{{ID: "shared", Name: "display-only-shared", Parameters: []LogicParameter{}, Locals: []LogicLocal{}, ReturnType: "void", Actions: []LogicAction{{Type: "message", Text: json.RawMessage(`"shared_only"`)}}}}
	p.Version = 13
	p.UI = cloneGameUI(uiCompileProject(t).UI)
	p.UI.Screens[0].Levels = []string{"a"}
	world.Signals = append(world.Signals, LogicSignal{Name: "ui_only", Type: "number"})
	uiActionButton(t, &p.UI.Screens[0]).OnClick = &GameUIOnClick{Kind: "actions", Actions: []LogicAction{{Type: "emit", Name: "ui_only", Payload: json.RawMessage(`1`)}}}
	return p
}

func TestSavegameBasisInputsEffectiveDeclarationsAndImplicitNamespaces(t *testing.T) {
	p := savegameBasisSignalProject(t)
	_, doc, compiled := savegameBasisReadForTest(t, p, "a")
	if compiled.Compiled.Scene.Logic != nil {
		t.Fatal("fixture must read private behavior rather than scene logic")
	}
	var roots struct {
		ProjectFunctions json.RawMessage `json:"projectFunctions"`
		UIActions        json.RawMessage `json:"uiActions"`
	}
	if err := json.Unmarshal(compiled.Compiled.Behavior, &roots); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(roots.ProjectFunctions, []byte("shared_only")) || !bytes.Contains(roots.UIActions, []byte("ui_only")) {
		t.Fatal("shared/UI exclusion fixture was not emitted in the real compiled envelope")
	}
	world := doc.Declarations.Levels[0].World
	want := []string{"binding:worldliteral", "declared", "from_spawn", "nested", "subscription", "unused_function"}
	if !slices.Equal(world.ImplicitSignals, want) || !reflect.DeepEqual(world.Signals, p.Levels[0].Scene.Logic.Signals) {
		t.Fatal("implicit/explicit namespace changed", world)
	}
	choice := savegameBasisVariableForTest(t, world, "level:choice")
	if choice.Type != "string" || !slices.Equal(choice.Options, []string{"red", "blue"}) {
		t.Fatal("ordered options lost", choice)
	}
	entity := savegameBasisVariableForTest(t, world, "entity:"+p.Levels[0].Scene.Objects[0].ID+":state")
	if entity.Scope != "entity" || entity.Type != "number" {
		t.Fatal("world entity owner lost")
	}
	programs := doc.Declarations.Levels[0].Programs
	if len(programs) != 2 || programs[0].ID != "program_0" || programs[1].ID != "program_1" {
		t.Fatal("nested unused-function program reachability changed", programs)
	}
	if !slices.Equal(programs[0].ImplicitSignals, []string{"binding:done", "binding:typed", "private_unused"}) {
		t.Fatal("program aliases or nested spawn signal values lost", programs[0].ImplicitSignals)
	}
	if !reflect.DeepEqual(programs[0].Inputs.Variables, []savegameBasisTestInput{{ID: "state", Type: "string", Options: []string{"red", "blue"}}}) || !reflect.DeepEqual(programs[0].Inputs.Signals, []savegameBasisTestInput{{ID: "done", Type: "none"}, {ID: "typed", Type: "number"}}) {
		t.Fatal("private signature projection changed")
	}
	private := savegameBasisVariableForTest(t, programs[0].savegameBasisTestContext, "entity:enemyRoot:state")
	if private.Owner != "enemyRoot" || !slices.Equal(private.Options, []string{"red", "blue"}) {
		t.Fatal("program entity declaration lost its authored owner/options")
	}
	if slices.Contains(world.ImplicitSignals, "shared_only") || slices.Contains(world.ImplicitSignals, "ui_only") || slices.Contains(world.ImplicitSignals, "unused_declaration") {
		t.Fatal("unrelated roots or unused explicit declaration invented an implicit use")
	}
	projected := savegameBasisTestJSON(t, doc)
	if bytes.Contains(projected, []byte("display-only-")) || bytes.Contains(projected, []byte("shared_only")) {
		t.Fatal("display-only strings or excluded shared/UI body payload leaked")
	}
}

func TestSavegameBasisInputsStaticOverridesAndSelectedLevelNamespaces(t *testing.T) {
	p := savegameRuntimePlacementProject(t)
	p.PrefabInstances[0].Overrides = append(p.PrefabInstances[0].Overrides, PrefabOverride{Kind: "variable", SourceID: "entity:door:state", Path: []string{"options"}, Value: json.RawMessage(`["closed","ajar"]`)})
	_, a, _ := savegameBasisReadForTest(t, p, "a")
	_, b, _ := savegameBasisReadForTest(t, p, "b")
	if a.Identity.ContentHash != b.Identity.ContentHash || a.Identity.Levels[0].CatalogHash == b.Identity.Levels[0].CatalogHash {
		t.Fatal("same original content/different selected catalog association lost")
	}
	state := savegameBasisVariableForTest(t, a.Declarations.Levels[0].World, "entity:a0_door:state")
	if !slices.Equal(state.Options, []string{"closed", "ajar"}) {
		t.Fatal("base options used instead of effective override")
	}
	if !slices.Equal(savegameBasisVariableForTest(t, b.Declarations.Levels[0].World, "entity:b0_door:state").Options, []string{"closed", "open"}) {
		t.Fatal("override crossed level namespace")
	}
	ids := map[string]bool{}
	for _, s := range a.Identity.Levels[0].Seeds {
		ids[s.ID] = true
	}
	if !ids["a0_decoration"] || ids["a1_decoration"] || ids["b0_door"] {
		t.Fatal("removed/static object identities were reconstructed from base definitions", ids)
	}
	if !slices.Contains(a.Declarations.Levels[0].World.ImplicitSignals, "external") || slices.Contains(a.Declarations.Levels[0].World.ImplicitSignals, "binding:notify") {
		t.Fatal("effective static signal binding not lowered")
	}
	if savegameBasisVariableForTest(t, a.Declarations.Levels[0].World, "level:a1_count").ID != "a1_count" {
		t.Fatal("placed variable ID not remapped")
	}
}

func TestSavegameBasisInputsNilLegacyAndEmptySupportedEnvelopes(t *testing.T) {
	for _, version := range []int{0, 1, 2, 3, 6, 7} {
		t.Run(fmt.Sprint(version), func(t *testing.T) {
			p := uiCompileProject(t)
			if version != 0 {
				logic := &GameplayLogic{Version: version, Variables: []LogicVariable{{ID: "n", Name: "n", Scope: "level", Type: "number", Initial: json.RawMessage(`2`)}}, Rules: []LogicRule{authoringRule("message", LogicAction{Type: "message", Text: json.RawMessage(`"ok"`)})}}
				if version >= 2 {
					logic.Signals = []LogicSignal{}
				}
				if version >= 3 {
					logic.Functions = []LogicFunction{}
				}
				p.Levels[0].Scene.Logic = logic
			}
			_, doc, runtime := savegameBasisReadForTest(t, p, "a")
			var envelope struct {
				Version int
				Logic   struct{ Version int }
			}
			if err := json.Unmarshal(runtime.Compiled.Behavior, &envelope); err != nil {
				t.Fatal(err)
			}
			want := version
			if want == 0 {
				want = 1
			} else if want >= 3 {
				want = 7
			}
			if envelope.Version != 3 || envelope.Logic.Version != want {
				t.Fatal("projection changed original legacy dialect")
			}
			if version == 0 {
				if len(doc.Declarations.Levels[0].World.Variables) != 0 {
					t.Fatal("nil world invented variables")
				}
			} else if savegameBasisVariableForTest(t, doc.Declarations.Levels[0].World, "level:n").Type != "number" {
				t.Fatal("legacy declaration missing")
			}
		})
	}
	p := uiCompileProject(t)
	p.UI.Screens = []GameUIScreen{}
	_, doc, _ := savegameBasisReadForTest(t, p, "a")
	if len(doc.Identity.Levels[0].Programs) != 0 || len(doc.Declarations.Levels[0].Programs) != 0 {
		t.Fatal("unreachable program invented for empty UI/world")
	}
	_, _, envelope2 := savegameBasisReadForTest(t, authoringProject(), "a")
	var body struct{ Version int }
	if err := json.Unmarshal(envelope2.Compiled.Behavior, &body); err != nil || body.Version != 2 {
		t.Fatal("program envelope2 fixture changed", err)
	}
}

func TestSavegameBasisInputsDeterministicOwnedResults(t *testing.T) {
	p := savegameBasisSignalProject(t)
	raw := contentProjectBytes(t, p)
	before := bytes.Clone(raw)
	first, err := compileSavegameBasisInputs(raw, "a")
	if err != nil {
		t.Fatal(err)
	}
	second, err := compileSavegameBasisInputs(raw, "a")
	if err != nil {
		t.Fatal(err)
	}
	baseline := savegameBasisTestJSON(t, second)
	if !bytes.Equal(savegameBasisTestJSON(t, first), baseline) || !bytes.Equal(raw, before) {
		t.Fatal("projection is nondeterministic or mutates raw source")
	}
	raw[0] = '!'
	if !bytes.Equal(savegameBasisTestJSON(t, first), baseline) {
		t.Fatal("result retains caller byte buffer")
	}
	first.Identity.Levels[0].Programs[0].Nodes[0].ID = "changed"
	first.Declarations.Levels[0].World.Variables[1].Options[0] = "changed"
	first.Declarations.Levels[0].Programs[0].Inputs.Variables[0].Options[0] = "changed"
	first.Declarations.Levels[0].World.ImplicitSignals[0] = "changed"
	if !bytes.Equal(savegameBasisTestJSON(t, second), baseline) {
		t.Fatal("independent preparations share mutable options/slices")
	}
	again, err := compileSavegameBasisInputs(before, "a")
	if err != nil || !bytes.Equal(savegameBasisTestJSON(t, again), baseline) {
		t.Fatal("caller mutation poisoned later preparation", err)
	}
	nodesProject := savegameBasisNodeProject(t)
	a, _, _ := savegameBasisReadForTest(t, nodesProject, "a")
	b, _, _ := savegameBasisReadForTest(t, nodesProject, "a")
	*a.Identity.Levels[0].Programs[0].Nodes[1].ParentIndex = 0
	if *b.Identity.Levels[0].Programs[0].Nodes[1].ParentIndex != 2 {
		t.Fatal("parent-index pointer aliases another preparation")
	}
}

func TestSavegameBasisInputsOriginalRawFingerprintAndUnusedContent(t *testing.T) {
	p := authoringProject()
	p.Prefabs = []PrefabDefinition{}
	p.Levels[0].Scene.Version = 7
	p.Levels[0].Scene.Logic = &GameplayLogic{Version: 3, Variables: []LogicVariable{}, Signals: []LogicSignal{}, Functions: []LogicFunction{}, Rules: []LogicRule{authoringRule("message", LogicAction{Type: "message", Text: json.RawMessage(`"hello"`)})}}
	raw := contentProjectBytes(t, p)
	old := bytes.Replace(raw, []byte(`"version":7,"name"`), []byte(`"version":1,"name"`), 1)
	if bytes.Equal(raw, old) {
		t.Fatal("old source-schema mutation did not apply")
	}
	a, err := compileSavegameBasisInputs(raw, "a")
	if err != nil {
		t.Fatal(err)
	}
	b, err := compileSavegameBasisInputs(old, "a")
	if err != nil {
		t.Fatal(err)
	}
	if a.Identity.ContentHash == b.Identity.ContentHash || !reflect.DeepEqual(a.Identity.Levels, b.Identity.Levels) || !reflect.DeepEqual(a.Declarations.Levels, b.Declarations.Levels) {
		t.Fatal("original schema fingerprint was replaced by promoted compile identity")
	}
	project := savegameBasisNodeProject(t)
	_, before, _ := savegameBasisReadForTest(t, project, "a")
	project.Prefabs[0].Objects[0].X++
	_, after, _ := savegameBasisReadForTest(t, project, "a")
	if before.Identity.ContentHash == after.Identity.ContentHash || !reflect.DeepEqual(before.Identity.Levels, after.Identity.Levels) {
		t.Fatal("unused authored content must change original hash without changing selected catalog")
	}
}

func TestSavegameBasisInputsConsumerUnicodeBoundaries(t *testing.T) {
	for _, kind := range []string{"explicit signal", "implicit signal", "option"} {
		t.Run(kind, func(t *testing.T) {
			p := authoringProject()
			switch kind {
			case "explicit signal":
				p.Levels[0].Scene.Logic.Signals = []LogicSignal{{Name: "\ufeff", Type: "number"}}
			case "implicit signal":
				p.Levels[0].Scene.Logic.Rules[0].Actions = append(p.Levels[0].Scene.Logic.Rules[0].Actions, LogicAction{Type: "emit", Name: "\ufeff"})
			case "option":
				p.Levels[0].Scene.Logic.Variables = append(p.Levels[0].Scene.Logic.Variables, LogicVariable{ID: "choice", Name: "choice", Scope: "level", Type: "string", Initial: json.RawMessage(`"\ufeff"`), Options: []string{"\ufeff"}})
			}
			raw := contentProjectBytes(t, p)
			if _, err := compileSavegameRuntime(raw, "a"); err != nil {
				t.Fatal("fixture must be accepted at original compile boundary", err)
			}
			before := bytes.Clone(raw)
			if result, err := compileSavegameBasisInputs(raw, "a"); result != nil || err == nil || !bytes.Equal(raw, before) {
				t.Fatal("Go-valid but JS-blank projected name/options published", err)
			}
		})
	}
	p := authoringProject()
	name, option := strings.Repeat("😀", 80), strings.Repeat("😀", 160)
	p.Levels[0].Scene.Logic.Signals = []LogicSignal{{Name: name, Type: "number"}, {Name: "x\ufeff", Type: "boolean"}}
	p.Levels[0].Scene.Logic.Variables = append(p.Levels[0].Scene.Logic.Variables, LogicVariable{ID: "choice", Name: "choice", Scope: "level", Type: "string", Initial: savegameBasisTestJSON(t, option), Options: []string{option}})
	_, doc, _ := savegameBasisReadForTest(t, p, "a")
	if doc.Declarations.Levels[0].World.Signals[0].Name != name || doc.Declarations.Levels[0].World.Signals[1].Name != "x\ufeff" || savegameBasisVariableForTest(t, doc.Declarations.Levels[0].World, "level:choice").Options[0] != option {
		t.Fatal("Unicode code-point bounds or exact spelling changed")
	}
}

func TestSavegameBasisInputsStrictFailuresAndUnchangedAdmission(t *testing.T) {
	raw := contentProjectBytes(t, authoringProject())
	for name, bad := range map[string][]byte{
		"empty":     nil,
		"duplicate": bytes.Replace(raw, []byte(`"version":12`), []byte(`"version":12,"version":12`), 1),
		"unknown":   bytes.Replace(raw, []byte(`"version":12`), []byte(`"version":12,"unknown":0`), 1),
		"future":    bytes.Replace(raw, []byte(`"version":12`), []byte(`"version":16`), 1),
		"trailing":  append(bytes.Clone(raw), []byte(`{}`)...),
		"too large": bytes.Repeat([]byte{' '}, maxGameFileBytes+1),
	} {
		t.Run(name, func(t *testing.T) {
			before := bytes.Clone(bad)
			if result, err := compileSavegameBasisInputs(bad, "a"); result != nil || err == nil || !bytes.Equal(bad, before) {
				t.Fatal("invalid raw returned partial result or mutated input", err)
			}
		})
	}
	if result, err := compileSavegameBasisInputs(raw, "missing"); result != nil || err == nil {
		t.Fatal("missing level accepted")
	}
	for _, version := range []int{0, 1, 2} {
		p := authoringProject()
		p.Levels[0].Scene.Logic = nil
		if version != 0 {
			p.Levels[0].Scene.Logic = &GameplayLogic{Version: version, Variables: []LogicVariable{}, Rules: []LogicRule{}}
			if version == 2 {
				p.Levels[0].Scene.Logic.Signals = []LogicSignal{}
			}
		}
		if result, err := compileSavegameBasisInputs(contentProjectBytes(t, p), "a"); result != nil || !errors.Is(err, errSavegameRuntimeOriginsUnsupported) {
			t.Fatal("legacy non-private compile silently promoted", err)
		}
	}
	p := uiCompileProject(t)
	p.Identity = saveIdentityFixture(t)
	_, _, prepared := savegameBasisReadForTest(t, p, "a")
	if prepared.Project.checkSavegameRuntime() != nil || prepared.Project.checkGameUIRuntime() == nil || prepared.Project.checkSavegameTemplateRuntime() == nil || prepared.Project.projectSaveState()["runtimeSupported"] != false {
		t.Fatal("metadata preparation granted file15/UI13 runtime admission")
	}
}
