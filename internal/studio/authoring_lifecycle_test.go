package studioapp

import (
	"bytes"
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"vibereal.studio/editor/internal/enginechild"
)

// Exercise the same isolated job/engine entrypoints used by studio and player.
// This test binary never opens a native window or executes a GPU backend.
func TestMain(m *testing.M) {
	if len(os.Args) == 2 {
		if os.Args[1] == "--engine-job" {
			switch os.Getenv("VIBEREAL_QA03_ENGINE_JOB_FIXTURE") {
			case "crash", "hang":
				_, _ = io.Copy(io.Discard, os.Stdin)
				if started := os.Getenv("VIBEREAL_QA03_ENGINE_JOB_STARTED_FILE"); started != "" {
					_ = os.WriteFile(started, []byte("started"), 0600)
				}
				if os.Getenv("VIBEREAL_QA03_ENGINE_JOB_FIXTURE") == "crash" {
					os.Exit(23)
				}
				time.Sleep(time.Hour)
			}
		}
		files := fs.FS(os.DirFS("../../web"))
		if os.Args[1] == "--engine-job" && os.Getenv("VIBEREAL_QA03_ENGINE_JOB_FIXTURE") == "obj-parser-fault" {
			var err error
			files, err = qa03OBJParserFaultFiles()
			if err != nil {
				_, _ = os.Stderr.WriteString(err.Error())
				os.Exit(2)
			}
		}
		var err error
		switch os.Args[1] {
		case "--engine-job":
			err = enginechild.Job(files, os.Stdin, os.Stdout)
		case "--engine-child":
			err = enginechild.Run(files, os.Stdin, os.Stdout)
		default:
			os.Exit(m.Run())
		}
		if err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func qa03OBJParserFaultFiles() (fs.FS, error) {
	base := os.DirFS("../../web")
	files := fstest.MapFS{}
	for _, name := range []string{"scene/transforms.js", "scene/value_types.js", "scene/components.js", "scene/format.js", "vendor/three.min.js"} {
		data, err := fs.ReadFile(base, name)
		if err != nil {
			return nil, err
		}
		if name == "vendor/three.min.js" {
			data = append(data, []byte(`
window.THREE.ShapeUtils.triangulateShape=function(){throw new Error("QA-03 injected OBJ parser fault")};`)...)
		}
		files[name] = &fstest.MapFile{Data: data}
	}
	return files, nil
}

func authoringInputs() PrefabInputs {
	return PrefabInputs{Actors: []PrefabActorInput{}, Variables: []PrefabVariableInput{}, Signals: []PrefabSignalInput{}, Portals: []PrefabPortalInput{}}
}
func authoringBindings() *SpawnBindings {
	return &SpawnBindings{Actors: map[string]json.RawMessage{}, Variables: map[string]string{}, Signals: map[string]string{}, Portals: map[string]Portal{}}
}
func authoringRule(id string, actions ...LogicAction) LogicRule {
	return LogicRule{ID: id, Name: id, Event: LogicEvent{Type: "start"}, Conditions: []LogicCondition{}, Actions: actions}
}
func authoringProject() GameProject {
	s := sample()
	s.Version = 12
	s.Rules = &Rules{Mode: "custom", Seconds: 60}
	s.Logic = emptyRuntimeLogic()
	s.Logic.Variables = []LogicVariable{{ID: "last", Name: "마지막 액터", Scope: "level", Type: "actor", Initial: json.RawMessage(`null`)}}
	s.Logic.Rules = []LogicRule{authoringRule("spawn", LogicAction{Type: "spawn", PrefabID: "enemy", Bindings: authoringBindings(), Result: "level:last"})}
	d := PrefabDefinition{ID: "enemy", Name: "적", RootID: "enemyRoot", Objects: []Object{{ID: "enemyRoot", Name: "적 본체", Type: "entity", Scale: 1, Components: &Components{Render: &RenderComponent{Shape: "box"}}}}, Inputs: authoringInputs(), Logic: emptyRuntimeLogic()}
	d.Logic.Variables = []LogicVariable{{ID: "health", Name: "체력", Scope: "level", Type: "number", Initial: json.RawMessage(`10`)}}
	d.Logic.Rules = []LogicRule{authoringRule("start", LogicAction{Type: "add", Variable: "level:health", Value: json.RawMessage(`-1`)})}
	return GameProject{Version: 12, Name: "생성 테스트", StartLevelID: "a", ActiveLevelID: "a", Levels: []Level{{ID: "a", Scene: s}}, ProjectFunctions: []LogicFunction{}, Prefabs: []PrefabDefinition{d}, PrefabInstances: []PrefabInstance{}, PrefabRuleOrders: map[string][]PrefabRuleSlot{}}
}

func TestAuthoringLifecycleStrictVersionsNullAndRoundTrip(t *testing.T) {
	p := authoringProject()
	if err := p.validate(); err != nil {
		t.Fatal(err)
	}
	raw, err := p.portable()
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := parseProject(raw)
	if err != nil {
		t.Fatal(err)
	}
	again, _ := loaded.portable()
	if !bytes.Equal(raw, again) {
		t.Fatal("nullable/default omission changed on reopen")
	}
	if bytes.Contains(raw, []byte(`"active":true`)) || bytes.Contains(raw, []byte(`"parent":null`)) {
		t.Fatal("authored defaults were inserted")
	}
	for name, mutate := range map[string]func(*GameProject){
		"old project": func(p *GameProject) { p.Version = 11 }, "old behavior": func(p *GameProject) { p.Levels[0].Scene.Logic.Version = 6 },
		"non-null initial": func(p *GameProject) {
			p.Levels[0].Scene.Logic.Variables[0].Initial = json.RawMessage(`{"session":"s","levelId":"a","actorId":"x","generation":1}`)
		},
		"scalar null": func(p *GameProject) { p.Levels[0].Scene.Logic.Variables[0].Type = "number" },
		"missing map": func(p *GameProject) { p.Levels[0].Scene.Logic.Rules[0].Actions[0].Bindings.Signals = nil },
		"wrong slot":  func(p *GameProject) { p.Levels[0].Scene.Logic.Rules[0].Actions[0].Result = "level:missing" },
	} {
		t.Run(name, func(t *testing.T) {
			bad := p.editable()
			mutate(&bad)
			if err := bad.validate(); err == nil {
				t.Fatal("invalid authored input accepted")
			}
		})
	}
	for _, bad := range []string{`{"type":"spawn","nodes":[]}`, `{"type":"spawnProgram","programId":"private","bindings":{}}`, `{"type":"destroy"}`, `{"id":"a","name":"a","type":"actor"}`, `{"type":"set","variable":"level:last"}`} {
		var value any
		if strings.Contains(bad, `"type":"actor"`) {
			value = &LogicLocal{}
		} else {
			value = &LogicAction{}
		}
		if json.Unmarshal([]byte(bad), value) == nil {
			t.Fatalf("accepted missing/private fields: %s", bad)
		}
	}
	oldScene := bytes.Replace(raw, []byte(`"version":12`), []byte(`"version":11`), 1)
	if _, err := parseProject(oldScene); err == nil {
		t.Fatal("explicit low project version was silently promoted")
	}
	standalone := clonePrefabScene(p.Levels[0].Scene)
	standalone.Logic.Rules = []LogicRule{authoringRule("delete", LogicAction{Type: "destroy", Target: json.RawMessage(`null`)})}
	if err := standalone.validate(); err != nil {
		t.Fatal("standalone nullable actor scene", err)
	}
	standalone.Logic = p.Levels[0].Scene.Logic
	if err := standalone.validate(); err == nil {
		t.Fatal("spawn accepted without library")
	}
}

func TestAuthoringLifecycleTypedCapabilitiesAndSharedFunctions(t *testing.T) {
	p := authoringProject()
	s := &p.Levels[0].Scene
	s.Logic.Rules[0].Actions = append(s.Logic.Rules[0].Actions, LogicAction{Type: "set", Variable: "level:last", Value: json.RawMessage(`null`)}, LogicAction{Type: "move", Target: json.RawMessage(`{"kind":"variable","variable":"level:last"}`), Value: json.RawMessage(`[1,2,3]`)})
	f := LogicFunction{ID: "identity", Name: "액터 반환", Parameters: []LogicParameter{{ID: "who", Name: "대상", Type: "actor"}}, Locals: []LogicLocal{}, ReturnType: "actor", Actions: []LogicAction{{Type: "return", Value: json.RawMessage(`{"kind":"parameter","parameter":"who"}`)}}}
	p.ProjectFunctions = []LogicFunction{f}
	if err := p.validate(); err != nil {
		t.Fatal(err)
	}
	ctx := expressionContext{Version: 7, Variables: map[string]LogicVariable{"level:last": s.Logic.Variables[0]}, Objects: map[string]Object{}, FunctionID: "f", Parameters: map[string]LogicParameter{"a": {ID: "a", Type: "actor"}, "b": {ID: "b", Type: "actor"}}}
	for _, raw := range []string{`{"kind":"operation","op":"eq","args":[{"kind":"parameter","parameter":"a"},{"kind":"parameter","parameter":"b"}]}`, `{"kind":"property","property":"actor.exists","target":null}`, `{"kind":"property","property":"physics.mass","target":{"kind":"variable","variable":"level:last"}}`} {
		if _, err := ctx.infer(json.RawMessage(raw)); err != nil {
			t.Fatal(raw, err)
		}
	}
	if _, err := ctx.infer(propertyValue("physics.mass", `{"kind":"parameter","parameter":"a"}`)); err == nil {
		t.Fatal("existing parameter capability guarantee weakened")
	}
	ctx.Version = 6
	if _, err := ctx.infer(json.RawMessage(`{"kind":"operation","op":"eq","args":[{"kind":"parameter","parameter":"a"},{"kind":"parameter","parameter":"b"}]}`)); err == nil {
		t.Fatal("actor equality leaked to behavior6")
	}
	shared := f
	shared.ReturnType = "void"
	shared.Actions = []LogicAction{{Type: "spawn", PrefabID: "enemy", Bindings: authoringBindings()}}
	p.ProjectFunctions = []LogicFunction{shared}
	if err := p.validate(); err != nil {
		t.Fatal("shared no-input spawn", err)
	}
	p.Prefabs[0].Inputs.Variables = []PrefabVariableInput{{ID: "state", Name: "상태", Type: "actor"}}
	p.ProjectFunctions[0].Actions[0].Bindings.Variables["state"] = "local:x"
	if err := p.validate(); err == nil {
		t.Fatal("shared spawn captured durable/local variable")
	}
}

func TestAuthoringLifecycleCompilerReachabilityAndAssets(t *testing.T) {
	p := authoringProject()
	p.Assets = []Asset{{ID: "spawnModel", Name: "생성 전용 모델", Model: triangleAsset()}, {ID: "unusedModel", Name: "미사용 모델", Model: triangleAsset()}}
	p.Prefabs[0].Objects[0].AssetID = "spawnModel"
	p.Prefabs[0].Objects[0].Components.Render.Shape = "model"
	child := p.Prefabs[0]
	child.ID = "drop"
	child.Name = "드롭"
	child.Objects = []Object{{ID: "dropRoot", Name: "드롭", Type: "entity", Scale: 1, Components: &Components{}}}
	child.RootID = "dropRoot"
	child.Logic = emptyRuntimeLogic()
	child.Logic.Functions = []LogicFunction{{ID: "cycle", Name: "재귀 생성", Parameters: []LogicParameter{}, Locals: []LogicLocal{}, ReturnType: "void", Actions: []LogicAction{{Type: "spawn", PrefabID: "enemy", Bindings: authoringBindings()}}}}
	p.Prefabs[0].Logic.Functions = []LogicFunction{{ID: "dormant", Name: "휴면 함수", Parameters: []LogicParameter{}, Locals: []LogicLocal{}, ReturnType: "void", Actions: []LogicAction{{Type: "spawn", PrefabID: "drop", Bindings: authoringBindings()}}}}
	p.Prefabs = append(p.Prefabs, child)
	unused := child
	unused.ID = "unused"
	unused.Logic = emptyRuntimeLogic()
	p.Prefabs = append(p.Prefabs, unused)
	if err := p.validate(); err != nil {
		t.Fatal(err)
	}
	before, _ := p.portable()
	compiled, err := p.compileRuntimeLevel("a")
	if err != nil {
		t.Fatal(err)
	}
	again, err := p.compileRuntimeLevel("a")
	if err != nil || !bytes.Equal(compiled.Behavior, again.Behavior) || !reflect.DeepEqual(compiled.Prototypes, again.Prototypes) {
		t.Fatal("non-deterministic compiler", err)
	}
	var behavior struct{ Programs []compiledPrefabProgram }
	if err = json.Unmarshal(compiled.Behavior, &behavior); err != nil {
		t.Fatal(err)
	}
	if len(behavior.Programs) != 2 || len(compiled.Prototypes) != len(p.Levels[0].Scene.Objects)+2 || len(compiled.Scene.Assets) != 1 || compiled.Scene.Assets[0].ID != "spawnModel" || compiled.Scene.Logic != nil || len(compiled.Shared) != 0 {
		t.Fatal("reachable templates/assets or private boundary lost", compiled)
	}
	if bytes.Contains(compiled.Behavior, []byte(`"prefabId"`)) || !bytes.Contains(compiled.Behavior, []byte(`"spawnProgram"`)) {
		t.Fatal("public spawn not lowered")
	}
	after, _ := p.portable()
	if !bytes.Equal(before, after) {
		t.Fatal("compiler mutated authoring")
	}
	deployment, err := p.nativeDeploymentProject()
	if err != nil {
		t.Fatal(err)
	}
	if len(deployment.Prefabs) != 2 || len(deployment.PrefabInstances) != 0 || deployment.PrefabRuleOrders == nil || len(deployment.Assets) != 1 {
		t.Fatal("deployment lost reachable programs")
	}
	if _, err = (&studio{files: os.DirFS("../../web")}).exportGame(p); err == nil || !strings.Contains(err.Error(), "네이티브") {
		t.Fatal("HTML silently accepted project12", err)
	}
	if err = p.deletePrefabDefinition("drop", true); err == nil {
		t.Fatal("deleted dormant spawn target")
	}
}

func TestAuthoringLifecycleFirstEditSaveUndoAndDefaultOmission(t *testing.T) {
	p := authoringProject()
	p.Version = 11
	p.Levels[0].Scene.Version = 10
	p.Levels[0].Scene.Logic = &GameplayLogic{Version: 6, Variables: []LogicVariable{}, Signals: []LogicSignal{}, Functions: []LogicFunction{}, Rules: []LogicRule{}}
	p.Prefabs[0].Logic.Version = 6
	d := projectFunctionDesktop(t, p)
	before := bytes.Clone(d.document)
	logic := authoringProject().Levels[0].Scene.Logic
	err := d.setProjectLogic(desktopInput{Type: "logicSet", Logic: logic, ProjectFunctions: json.RawMessage(`[]`), BaseProjectRevision: d.projectRevision, LevelID: "a"})
	if err != nil {
		t.Fatal(err)
	}
	if d.project.Version != 12 || d.project.Levels[0].Scene.Version != 12 || len(d.undo) != 1 {
		t.Fatal("first lifecycle edit not promoted atomically")
	}
	if bytes.Contains(d.document, []byte(`"parent":null`)) || bytes.Contains(d.document, []byte(`"active":true`)) {
		t.Fatal("default omission changed")
	}
	saved, err := os.ReadFile(filepath.Join(d.app.dir, "project.json"))
	if err != nil || !bytes.Contains(saved, []byte(`"prefabId": "enemy"`)) && !bytes.Contains(saved, []byte(`"prefabId":"enemy"`)) {
		t.Fatal("autosave lost spawn", err)
	}
	if !bytes.Equal(d.undo[0], before) {
		t.Fatal("undo did not retain old format")
	}
	// Actor null is copied independently, including nested binding maps.
	copy := d.project.editable()
	copy.Levels[0].Scene.Logic.Rules[0].Actions[0].Bindings.Actors["new"] = json.RawMessage(`null`)
	if len(d.project.Levels[0].Scene.Logic.Rules[0].Actions[0].Bindings.Actors) != 0 {
		t.Fatal("edit clone aliases source")
	}
}

func TestAuthoringLifecycleTypedOperationTargets(t *testing.T) {
	for name, action := range map[string]LogicAction{
		"destroy string":      {Type: "destroy", Target: json.RawMessage(`"player"`)},
		"active null":         {Type: "active", Target: json.RawMessage(`null`), Enabled: json.RawMessage(`true`)},
		"active literal null": {Type: "active", Target: json.RawMessage(`{"kind":"literal","value":null}`), Enabled: json.RawMessage(`true`)},
		"ordinary query null": {Type: "message", Text: json.RawMessage(`{"kind":"property","property":"actor.name","target":null}`)},
		"visible null":        {Type: "visible", Target: json.RawMessage(`null`), Enabled: json.RawMessage(`true`)},
	} {
		t.Run(name, func(t *testing.T) {
			p := authoringProject()
			p.Levels[0].Scene.Logic.Rules[0].Actions = []LogicAction{action}
			if err := p.validate(); err == nil {
				t.Fatal("accepted non-typed or statically absent operation target")
			}
		})
	}
}

func TestAuthoringLifecycleStateCatalogAndUsage(t *testing.T) {
	p := authoringProject()
	var output bytes.Buffer
	wire := newDesktopWriter(&output)
	d := &desktop{app: &studio{dir: t.TempDir(), settings: &preferences{}}, wire: wire, project: p, projectRevision: "catalog"}
	d.scene, _ = json.Marshal(p.Levels[0].Scene)
	d.state("테스트 준비")
	if err := wire.finish(time.Second); err != nil || d.writeErr != nil {
		t.Fatal(err, d.writeErr)
	}
	var state struct {
		Type                string
		ProjectFormat       int
		HTMLExportSupported *bool
		Prefabs             []PrefabDefinition
		PrefabSpawnUsage    []fields
		ComponentCatalog    struct {
			Version       int
			ActorProfiles []actorProfile
			ModePresets   []BuiltinModePreset
			Expressions   struct {
				Version                    int
				Properties, SafeProperties []fields
			}
		}
	}
	if err := json.Unmarshal(bytes.TrimSpace(output.Bytes()), &state); err != nil {
		t.Fatal(err)
	}
	catalogVersion, ok := componentCatalog()["version"].(int)
	if !ok {
		t.Fatal("component catalog version is not an integer")
	}
	if state.HTMLExportSupported == nil || *state.HTMLExportSupported || state.Type != "state" || state.ProjectFormat != p.Version || state.ComponentCatalog.Version != catalogVersion || !reflect.DeepEqual(state.ComponentCatalog.ActorProfiles, actorProfiles) || !reflect.DeepEqual(state.ComponentCatalog.ModePresets, builtinModePresets) || state.ComponentCatalog.Expressions.Version != 5 || len(state.ComponentCatalog.Expressions.Properties) != 58 || len(state.ComponentCatalog.Expressions.SafeProperties) != 2 || len(state.Prefabs) != 1 || len(state.PrefabSpawnUsage) != 1 || state.PrefabSpawnUsage[0]["prefabId"] != "enemy" {
		t.Fatal("host authoring state omitted current catalog or dynamic use", string(output.Bytes()))
	}
	if destination := os.Getenv("VIBEREAL_AUTHORING_STATE_OUTPUT"); destination != "" {
		f, err := os.OpenFile(destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if err != nil {
			t.Fatal(err)
		}
		_, err = f.Write(output.Bytes())
		closeErr := f.Close()
		if err != nil || closeErr != nil {
			t.Fatal(err, closeErr)
		}
	}
}

func TestAuthoringLifecycleStaticSpawnRemapAndPortalReachability(t *testing.T) {
	p := prefabCoreProject(t)
	p.Version = 12
	p.Prefabs[0].Logic.Version = 7
	drop := PrefabDefinition{ID: "drop", Name: "드롭", RootID: "drop", Objects: []Object{{ID: "drop", Name: "드롭", Type: "entity", Scale: 1, Components: &Components{}}}, Inputs: authoringInputs(), Logic: emptyRuntimeLogic()}
	drop.Inputs.Actors = []PrefabActorInput{{ID: "who", Name: "대상", Requires: []string{"controller"}}}
	drop.Inputs.Variables = []PrefabVariableInput{{ID: "score", Name: "점수", Type: "number"}}
	drop.Inputs.Signals = []PrefabSignalInput{{ID: "notify", Name: "알림", Type: "number"}}
	drop.Inputs.Portals = []PrefabPortalInput{{ID: "exit", Name: "출구"}}
	bindings := authoringBindings()
	bindings.Actors["who"] = json.RawMessage(`{"kind":"actor","actor":"binding:hero"}`)
	bindings.Variables["score"] = "binding:score"
	bindings.Signals["notify"] = "binding:notify"
	bindings.Portals["exit"] = Portal{LevelID: "binding:exit"}
	p.Prefabs[0].Logic.Rules[0].Actions = append(p.Prefabs[0].Logic.Rules[0].Actions, LogicAction{Type: "spawn", PrefabID: "drop", Bindings: bindings, Parent: json.RawMessage(`{"kind":"actor","actor":"door"}`), Active: json.RawMessage(`{"kind":"operation","op":"eq","args":[{"kind":"variable","variable":"level:count"},0]}`), Transform: &SpawnTransform{Position: json.RawMessage(`[{"kind":"property","property":"transform.local.position.x","target":{"kind":"actor","actor":"sensor"}},0,0]`)}})
	p.Prefabs = append(p.Prefabs, drop)
	p.promoteVersion()
	before, _ := p.portable()
	if err := p.validate(); err != nil {
		t.Fatal(err)
	}
	after, _ := p.portable()
	if !bytes.Equal(before, after) {
		t.Fatal("read-only validation mutated a transform expression")
	}
	view, err := p.view("a")
	if err != nil {
		t.Fatal(err)
	}
	a := prefabCoreRule(t, view, "a0_enter").Actions[5]
	if a.Bindings.Variables["score"] != "game:score" || a.Bindings.Signals["notify"] != "external" || a.Bindings.Portals["exit"].LevelID != "b" || !bytes.Contains(a.Parent, []byte(`a0_door`)) || !bytes.Contains(a.Transform.Position, []byte(`a0_sensor`)) || !bytes.Contains(a.Active, []byte(`level:a0_count`)) {
		t.Fatal("static prefab spawn typed edges not remapped", a)
	}
	refs, err := collectPrefabReferences(nil, view.Logic)
	if err != nil || !refs.Prefabs["drop"] || !refs.Actors["a0_sensor"] {
		t.Fatal("spawn reference collection lost edges", refs, err)
	}
	p.PrefabInstances[0].Bindings.Portals["exit"] = Portal{LevelID: "missing"}
	if err := p.validate(); err == nil {
		t.Fatal("nested portal destination not checked")
	}
}

func TestAuthoringLifecycleNullablePrefabOverridesAndInputWitness(t *testing.T) {
	t.Run("placed nullable action", func(t *testing.T) {
		p := prefabCoreProject(t)
		p.Version = 12
		p.Prefabs[0].Logic.Version = 7
		p.Prefabs[0].Logic.Variables = append(p.Prefabs[0].Logic.Variables, LogicVariable{ID: "ref", Name: "대상", Scope: "level", Type: "actor", Initial: json.RawMessage(`null`)})
		for i := range p.PrefabInstances {
			p.PrefabInstances[i].IDs.Variables["level:ref"] = "level:" + p.PrefabInstances[i].ID + "_ref"
		}
		p.PrefabInstances[0].Overrides = []PrefabOverride{{Kind: "rule", SourceID: "pulse", Path: []string{"actions"}, Value: json.RawMessage(`[{"type":"destroy","target":null}]`)}}
		p.PrefabInstances[0].Overrides = append(p.PrefabInstances[0].Overrides, PrefabOverride{Kind: "variable", SourceID: "level:ref", Path: []string{"initial"}, Value: json.RawMessage(`null`)})
		p.promoteVersion()
		if err := p.validate(); err != nil {
			t.Fatal(err)
		}
		raw, err := p.portable()
		if err != nil {
			t.Fatal(err)
		}
		loaded, err := parseProject(raw)
		if err != nil {
			t.Fatal(err)
		}
		again, _ := loaded.portable()
		if !bytes.Equal(raw, again) {
			t.Fatal("nullable override changed on reopen")
		}
		// New null support must remain restricted by the fully patched type.
		for name, patch := range map[string]PrefabOverride{
			"number":    {Kind: "variable", SourceID: "level:count", Path: []string{"initial"}, Value: json.RawMessage(`null`)},
			"string":    {Kind: "rule", SourceID: "pulse", Path: []string{"actions"}, Value: json.RawMessage(`[{"type":"message","text":null}]`)},
			"transform": {Kind: "object", SourceID: "sensor", Path: []string{"scale3"}, Value: json.RawMessage(`null`)},
			"unknown":   {Kind: "rule", SourceID: "pulse", Path: []string{"actions"}, Value: json.RawMessage(`[{"type":"destroy","target":null,"extra":true}]`)},
		} {
			t.Run(name, func(t *testing.T) {
				bad := p.editable()
				bad.PrefabInstances[0].Overrides = []PrefabOverride{patch}
				if err := bad.validate(); err == nil {
					t.Fatal("invalid nullable override accepted")
				}
				current, _ := p.portable()
				if !bytes.Equal(current, raw) {
					t.Fatal("failed validation mutated source")
				}
			})
		}
		p.Prefabs[0].Logic.Version = 6
		p.PrefabInstances[0].Overrides[0].Value = json.RawMessage(`[{"type":"message","text":null}]`)
		if err := p.validate(); err == nil {
			t.Fatal("legacy scalar null override accepted")
		}
	})
	t.Run("unused actor variable input without logic", func(t *testing.T) {
		p := authoringProject()
		p.Prefabs[0].Logic = nil
		p.Prefabs[0].Inputs.Variables = []PrefabVariableInput{{ID: "actor", Name: "대상", Type: "actor"}}
		p.Levels[0].Scene.Logic.Rules[0].Actions[0].Bindings.Variables["actor"] = "level:last"
		if err := p.validate(); err != nil {
			t.Fatal(err)
		}
		if _, err := p.compileRuntimeLevel("a"); err != nil {
			t.Fatal(err)
		}
		low := p.editable()
		low.Version = 11
		raw, _ := json.Marshal(low)
		if _, err := parseProject(raw); err == nil {
			t.Fatal("project11 accepted actor input witness")
		}
		p.Prefabs[0].Logic = &GameplayLogic{Version: 6, Variables: []LogicVariable{}, Signals: []LogicSignal{}, Functions: []LogicFunction{}, Rules: []LogicRule{}}
		if err := p.validate(); err == nil {
			t.Fatal("explicit behavior6 accepted actor variable input")
		}
	})
}

func TestAuthoringLifecyclePlacedNullableEditAtomicity(t *testing.T) {
	p := prefabCoreProject(t)
	d := projectFunctionDesktop(t, p)
	before := bytes.Clone(d.document)
	source, _ := json.Marshal(p.Prefabs)
	view, err := p.view("a")
	if err != nil {
		t.Fatal(err)
	}
	view.Logic.Version = 7
	for i := range view.Logic.Rules {
		if view.Logic.Rules[i].ID == "a0_pulse" {
			view.Logic.Rules[i].Actions = []LogicAction{{Type: "destroy", Target: json.RawMessage(`null`)}}
		}
	}
	shared, _ := json.Marshal(p.ProjectFunctions)
	if err = d.setProjectLogic(desktopInput{Type: "logicSet", Logic: view.Logic, ProjectFunctions: shared, BaseProjectRevision: d.projectRevision, LevelID: "a"}); err != nil {
		t.Fatal(err)
	}
	if d.project.Version != 12 || len(d.undo) != 1 || !bytes.Equal(d.undo[0], before) {
		t.Fatal("placed edit promotion/undo lost")
	}
	currentSource, _ := json.Marshal(d.project.Prefabs)
	if !bytes.Equal(source, currentSource) {
		t.Fatal("placed override mutated source")
	}
	document := bytes.Clone(d.document)
	saved, err := os.ReadFile(filepath.Join(d.app.dir, "project.json"))
	if err != nil {
		t.Fatal(err)
	}
	valid, err := d.project.view("a")
	if err != nil {
		t.Fatal(err)
	}
	for i := range valid.Logic.Rules {
		if valid.Logic.Rules[i].ID == "a0_pulse" {
			valid.Logic.Rules[i].Actions = []LogicAction{{Type: "set", Variable: "game:score", Value: json.RawMessage(`null`)}}
		}
	}
	if err = d.setProjectLogic(desktopInput{Type: "logicSet", Logic: valid.Logic, ProjectFunctions: shared, BaseProjectRevision: d.projectRevision, LevelID: "a"}); err == nil {
		t.Fatal("scalar null edit accepted")
	}
	again, _ := os.ReadFile(filepath.Join(d.app.dir, "project.json"))
	if len(d.undo) != 1 || !bytes.Equal(d.document, document) || !bytes.Equal(saved, again) {
		t.Fatal("failed edit changed document/autosave/undo")
	}
	applied := d.project.editable()
	if err = applied.applyPrefabInstance("a0", nil); err != nil {
		t.Fatal("apply behavior7 override to source", err)
	}
	if applied.Prefabs[0].Logic.Version != 7 {
		t.Fatal("applied nullable source not promoted")
	}
	if _, err = applied.portable(); err != nil {
		t.Fatal(err)
	}
	colorOnly := prefabCoreProject(t)
	colorOnly.Version = 12
	colorOnly.Levels[0].Scene.Logic.Version = 7
	colorOnly.Levels[0].Scene.Version = 12
	colorOnly.PrefabInstances[0].Overrides = []PrefabOverride{{Kind: "object", SourceID: "door", Path: []string{"color"}, Value: json.RawMessage(`"#00ff00"`)}}
	if err = colorOnly.applyPrefabInstance("a0", nil); err != nil {
		t.Fatal(err)
	}
	if colorOnly.Prefabs[0].Logic.Version != 6 {
		t.Fatal("color-only Apply unnecessarily promoted source behavior")
	}
}

func TestAuthoringLifecycleGameStateStrictAtomicMerge(t *testing.T) {
	p := authoringProject()
	p.Levels[0].Scene.Logic.Variables = []LogicVariable{{ID: "ref", Name: "대상", Scope: "game", Type: "actor", Initial: json.RawMessage(`null`)}, {ID: "score", Name: "점수", Scope: "game", Type: "number", Initial: json.RawMessage(`0`)}}
	d := &desktop{project: p, gameState: map[string]json.RawMessage{"game:ref": json.RawMessage(`null`), "game:score": json.RawMessage(`5`)}}
	original, _ := json.Marshal(d.gameState)
	for _, raw := range []string{`{"logic":{"variables":{"game:score":6,"game:unknown":1}}}`, `{"logic":{"variables":{"game:ref":"fake","game:score":6}}}`, `{"logic":{"variables":{"game:ref":{"session":"s","levelId":"a","actorId":"x","generation":-1},"game:score":6}}}`, `{"logic":{"variables":{"game:score":null}}}`} {
		if err := d.captureGameState(json.RawMessage(raw)); err == nil {
			t.Fatal("invalid game state accepted", raw)
		}
		after, _ := json.Marshal(d.gameState)
		if !bytes.Equal(original, after) {
			t.Fatal("invalid state partially merged")
		}
	}
	if err := d.captureGameState(json.RawMessage(`{"logic":{"variables":{"game:ref":{"session":"s","levelId":"a","actorId":"destroyed","generation":2}}}}`)); err != nil {
		t.Fatal(err)
	}
	if string(d.gameState["game:score"]) != "5" {
		t.Fatal("partial visit erased other game state")
	}
	child, err := d.gameStateForLevel("a")
	if err != nil || !bytes.Equal(child["game:ref"], d.gameState["game:ref"]) {
		t.Fatal("typed weak reference not preserved", err)
	}
	d.gameState["game:unknown"] = json.RawMessage(`1`)
	if _, err = d.gameStateForLevel("a"); err == nil {
		t.Fatal("unknown host key sent to child")
	}
}

func TestAuthoringLifecyclePlacedSpawnUsageBlocksDeletion(t *testing.T) {
	p := prefabCoreProject(t)
	p.Version = 12
	p.Levels[0].Scene.Version = 12
	p.Levels[0].Scene.Logic.Version = 7
	d := authoringProject().Prefabs[0]
	p.Prefabs = append(p.Prefabs, d)
	p.PrefabInstances[0].Overrides = []PrefabOverride{{Kind: "rule", SourceID: "pulse", Path: []string{"actions"}, Value: json.RawMessage(`[{"type":"spawn","prefabId":"enemy","bindings":{"actors":{},"variables":{},"signals":{},"portals":{}}}]`)}}
	if err := p.validate(); err != nil {
		t.Fatal(err)
	}
	uses := p.prefabSpawnUsage()
	found := false
	for _, u := range uses {
		if u["scope"] == "level" && u["levelId"] == "a" && u["ownerId"] == "a0_pulse" && u["prefabId"] == "enemy" && u["instanceId"] == "a0" && u["sourceId"] == "pulse" {
			found = true
		}
	}
	if !found || len(uses) != 1 {
		t.Fatal("placed spawn override omitted or inherited usage duplicated", uses)
	}
	raw, _ := p.portable()
	if err := p.deletePrefabDefinition("enemy", true); err == nil {
		t.Fatal("deleted target used only by placed override")
	}
	again, _ := p.portable()
	if !bytes.Equal(raw, again) {
		t.Fatal("rejected deletion mutated source")
	}
}

func TestAuthoringLifecycleSpawnSelfReferenceDeletion(t *testing.T) {
	p := authoringProject()
	p.Levels[0].Scene.Logic.Rules = []LogicRule{}
	p.Prefabs[0].Logic.Rules[0].Actions = []LogicAction{{Type: "spawn", PrefabID: "enemy", Bindings: authoringBindings()}}
	if err := p.validate(); err != nil {
		t.Fatal(err)
	}
	unplaced := p.editable()
	if err := unplaced.deletePrefabDefinition("enemy", true); err != nil {
		t.Fatal("self-only unplaced source cannot be removed", err)
	}
	ids, err := prefabIdentityIDs(p.Prefabs[0])
	if err != nil {
		t.Fatal(err)
	}
	ids.Objects["enemyRoot"] = "placed"
	ids.Variables["level:health"] = "level:placed_health"
	ids.Rules["start"] = "placed_start"
	p.PrefabInstances = []PrefabInstance{{ID: "instance", LevelID: "a", PrefabID: "enemy", IDs: ids, Placement: PrefabPlacement{Scale: 1}, Bindings: prefabEmptyBindings(), Overrides: []PrefabOverride{}}}
	if err := p.validate(); err != nil {
		t.Fatal(err)
	}
	uses := p.prefabSpawnUsage()
	if len(uses) != 1 || uses[0]["scope"] != "prefab" {
		t.Fatal("inherited self-use duplicated", uses)
	}
	raw, _ := p.portable()
	if err := p.deletePrefabDefinition("enemy", true); err == nil {
		t.Fatal("unpack deletion left missing self-spawn target")
	}
	again, _ := p.portable()
	if !bytes.Equal(raw, again) {
		t.Fatal("failed unpack deletion mutated source")
	}
}
