package studioapp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"vibereal.studio/editor/internal/enginewire"
)

func sharedFunctionProject(t *testing.T) GameProject {
	t.Helper()
	s := functionScene(t)
	s.Version, s.Logic.Version = 8, 4
	s.Logic.Rules[0].Actions[0].Scope = "project"
	p := singleLevel(s)
	p.ProjectFunctions = cloneFunctions(s.Logic.Functions)
	other := functionScene(t)
	other.Version, other.Logic.Version, other.Name = 8, 4, "다른 레벨"
	other.Objects[2].ID = "otherDoor"
	other.Logic.Rules[0].Actions[0].Scope = "project"
	other.Logic.Rules[0].Actions[0].Arguments[0].Value = json.RawMessage(`{"kind":"actor","actor":"otherDoor"}`)
	p.Levels = append(p.Levels, Level{ID: "other", Scene: other})
	if err := p.validate(); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestProjectFunctionsCentralRoundTripAndScope(t *testing.T) {
	p := sharedFunctionProject(t)
	raw, err := p.portable()
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Count(raw, []byte(`"projectFunctions"`)) != 1 {
		t.Fatal("library was copied into scenes")
	}
	got, err := parseProject(raw)
	if err != nil || !reflect.DeepEqual(p, got) {
		t.Fatal("roundtrip", err)
	}
	if err := mustProjectView(t, p, p.ActiveLevelID).validate(); err == nil {
		t.Fatal("standalone shared call accepted without library")
	}
	// A local function with the same ID remains a separate binding.
	p.Levels[0].Scene.Logic.Rules[0].Actions[0].Scope = ""
	p.ProjectFunctions[0].Parameters[1].Type = "string"
	p.ProjectFunctions[0].Actions = []LogicAction{{Type: "return", Value: json.RawMessage(`1`)}}
	p.Levels[1].Scene.Logic.Rules[0].Actions[0].Arguments[1].Value = json.RawMessage(`"angle"`)
	if err := p.validate(); err != nil {
		t.Fatal("scope collision", err)
	}
	p.Levels[0].Scene.Logic.Rules[0].Actions[0].Scope = "project"
	if err := p.validate(); err == nil {
		t.Fatal("shared signature was resolved as local")
	}
}

func TestProjectFunctionsRejectImplicitLevelDependencies(t *testing.T) {
	mutations := map[string]func(*LogicFunction){
		"actor literal": func(f *LogicFunction) { f.Actions[1].Target = json.RawMessage(`{"kind":"actor","actor":"door"}`) },
		"actor string":  func(f *LogicFunction) { f.Actions[1].Target = json.RawMessage(`"door"`) },
		"global write":  func(f *LogicFunction) { f.Actions[0].Variable = "level:result" },
		"global read": func(f *LogicFunction) {
			f.Actions[0].Value = json.RawMessage(`{"kind":"variable","variable":"level:result"}`)
		},
		"event read": func(f *LogicFunction) { f.Actions[0].Value = json.RawMessage(`{"kind":"event","field":"old"}`) },
		"signal":     func(f *LogicFunction) { f.Actions[0] = LogicAction{Type: "emit", Name: "signal"} },
		"portal":     func(f *LogicFunction) { f.Actions[0] = LogicAction{Type: "portal", LevelID: "other"} },
		"bare call": func(f *LogicFunction) {
			f.Actions[0] = LogicAction{Type: "call", Function: "open", Arguments: []LogicArgument{}}
		},
		"collision constraint": func(f *LogicFunction) { f.Parameters[0].RequiresCollision = nil },
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			p := sharedFunctionProject(t)
			// Remove every call: invalid unused definitions must still be rejected.
			for i := range p.Levels {
				p.Levels[i].Scene.Logic.Rules = []LogicRule{}
			}
			mutate(&p.ProjectFunctions[0])
			if err := p.validate(); err == nil {
				t.Fatal("accepted implicit dependency")
			}
		})
	}
	for _, scope := range []string{`""`, `"level"`, `"unknown"`, `null`} {
		var action LogicAction
		if err := json.Unmarshal([]byte(`{"type":"call","scope":`+scope+`,"function":"open","arguments":[]}`), &action); err == nil {
			t.Fatal("scope accepted", scope)
		}
	}
	p := sharedFunctionProject(t)
	p.Levels[0].Scene.Logic.Version = 3
	if p.validate() == nil {
		t.Fatal("shared call in logic 3")
	}
}

func TestProjectFunctionsRejectRespawnOfCallerActor(t *testing.T) {
	p := sharedFunctionProject(t)
	for i := range p.Levels {
		p.Levels[i].Scene.Logic.Rules = []LogicRule{}
	}
	p.ProjectFunctions[0].Actions = []LogicAction{{Type: "respawn", Target: json.RawMessage(`{"kind":"parameter","parameter":"door"}`)}}
	if err := p.validate(); err == nil || !strings.Contains(err.Error(), "프로젝트 공용 함수에서는 액터 리스폰 지점을 변경할 수 없습니다") {
		t.Fatalf("project function accepted respawn or failed for the wrong boundary: %v", err)
	}
	p.Levels[0].Scene.Logic.Version = 16
	p.Version = 13
	p.Prefabs = []PrefabDefinition{}
	p.PrefabInstances = []PrefabInstance{}
	p.PrefabRuleOrders = map[string][]PrefabRuleSlot{}
	for i := range p.Levels {
		p.Levels[i].Scene.Version = 12
		p.Levels[i].Scene.Logic.Version = 16
	}
	p.ProjectFunctions[0].Actions = []LogicAction{{Type: "setRespawnPoint", Target: json.RawMessage(`{"kind":"parameter","parameter":"door"}`)}}
	if err := p.validate(); err == nil || !strings.Contains(err.Error(), "프로젝트 공용 함수에서는 액터 리스폰 지점을 변경할 수 없습니다") {
		t.Fatalf("project function accepted setRespawnPoint or failed for the wrong boundary: %v", err)
	}
}

func TestProjectFunctionsUsageAndIndependentDrafts(t *testing.T) {
	p := sharedFunctionProject(t)
	f := cloneFunctions(p.ProjectFunctions)[0]
	f.ID, f.Name = "wrapper", "공용 연결"
	f.Actions = []LogicAction{{Type: "call", Scope: "project", Function: "open", Arguments: []LogicArgument{
		{Parameter: "door", Value: json.RawMessage(`{"kind":"parameter","parameter":"door"}`)},
		{Parameter: "angle", Value: json.RawMessage(`{"kind":"parameter","parameter":"angle"}`)},
		{Parameter: "label", Value: json.RawMessage(`{"kind":"parameter","parameter":"label"}`)},
	}, Result: "local:angle"}, {Type: "return", Value: json.RawMessage(`{"kind":"variable","variable":"local:angle"}`)}}
	p.ProjectFunctions = append(p.ProjectFunctions, f)
	p.Levels[1].Scene.Logic.Rules[0].Actions[0].Function = "wrapper"
	if p.validate() != nil {
		t.Fatal("valid wrapper rejected")
	}
	usage := mustProjectFunctionUsage(t, p)
	if len(usage[0].Levels) != 2 || len(usage[1].Levels) != 1 || usage[1].Levels[0].ID != "other" || usage[0].References[1].Scope != "project" {
		t.Fatalf("usage: %+v", usage)
	}
	before, _ := p.portable()
	copy := p.editable()
	copy.ProjectFunctions[0].Actions[0].Value[0] = 'x'
	*copy.ProjectFunctions[0].Parameters[0].RequiresCollision = false
	copy.Levels[0].Scene.Logic.Functions[0].Actions[0].Value[0] = 'x'
	after, _ := p.portable()
	if !bytes.Equal(before, after) {
		t.Fatal("draft mutated original")
	}
}

func projectFunctionDesktop(t *testing.T, p GameProject) *desktop {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // No child work in this persistence-focused test.
	app := &studio{dir: t.TempDir(), settings: &preferences{}}
	wire := newDesktopWriter(io.Discard)
	d := &desktop{ctx: ctx, app: app, wire: wire, project: p, projectRevision: "initial", storedRevision: "initial", results: make(chan taskResult, 16)}
	d.document, _ = p.portable()
	d.scene, _ = json.Marshal(mustProjectView(t, p, p.ActiveLevelID))
	saved := projectFile{Revision: "initial"}
	if p.Version >= 3 {
		saved.Game = &p
	} else {
		scene, err := p.view(p.ActiveLevelID)
		if err != nil {
			t.Fatal(err)
		}
		saved.Scene = &scene
	}
	if err := writeJSONFile(filepath.Join(app.dir, "project.json"), saved); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { app.closeJobs(); _ = wire.finish(time.Second) })
	return d
}

func TestProjectFunctionsAtomicApplyStaleUndoAndAutosave(t *testing.T) {
	d := projectFunctionDesktop(t, sharedFunctionProject(t))
	op := desktopInput{Type: "logicSet", Logic: cloneLogic(d.project.Levels[0].Scene.Logic), LevelID: d.project.ActiveLevelID, BaseProjectRevision: d.projectRevision}
	functions := cloneFunctions(d.project.ProjectFunctions)
	functions[0].Parameters[1].Type = "string"
	functions[0].Actions = []LogicAction{{Type: "return", Value: json.RawMessage(`1`)}}
	op.ProjectFunctions, _ = json.Marshal(functions)
	op.Logic.Rules[0].Actions[0].Arguments[1].Value = json.RawMessage(`"valid here"`)
	file := filepath.Join(d.app.dir, "project.json")
	before, _ := os.ReadFile(file)
	if err := d.editObject(op); err == nil || !strings.Contains(err.Error(), "다른 레벨") {
		t.Fatal("expected other-level rejection", err)
	}
	after, _ := os.ReadFile(file)
	if !bytes.Equal(before, after) || len(d.undo) != 0 || d.projectRevision != "initial" {
		t.Fatal("failed transaction published")
	}
	// A body-only change applies once to every user and creates one undo item.
	op.Logic = cloneLogic(d.project.Levels[0].Scene.Logic)
	functions = cloneFunctions(d.project.ProjectFunctions)
	functions[0].Name = "공용으로 수정"
	op.ProjectFunctions, _ = json.Marshal(functions)
	if err := d.editObject(op); err != nil {
		t.Fatal(err)
	}
	if len(d.undo) != 1 || d.projectRevision == "initial" || d.project.ProjectFunctions[0].Name != "공용으로 수정" {
		t.Fatal("commit missing")
	}
	loaded, err := d.app.readProject()
	if err != nil || loaded.Game == nil || loaded.Game.ProjectFunctions[0].Name != "공용으로 수정" {
		t.Fatal("autosave", err)
	}
	revision := d.projectRevision
	d.stop()
	d.state("표시 변경")
	if d.projectRevision != revision {
		t.Fatal("presentation invalidated authoring token")
	}
	if d.editObject(op) == nil {
		t.Fatal("stale token accepted")
	}
	if err := d.change(d.undo[len(d.undo)-1], "되돌리기", "undo"); err != nil {
		t.Fatal(err)
	}
	if d.project.ProjectFunctions[0].Name == "공용으로 수정" || d.projectRevision == revision {
		t.Fatal("undo did not restore/refresh")
	}
	if err := d.change(d.redo[len(d.redo)-1], "다시 실행", "redo"); err != nil {
		t.Fatal(err)
	}
	if d.project.ProjectFunctions[0].Name != "공용으로 수정" {
		t.Fatal("redo lost library")
	}
}

func TestProjectFunctionsLegacyEmptyNoPromotionAndRequiredArray(t *testing.T) {
	standalone := functionScene(t)
	standalone.Version, standalone.Logic.Version = 8, 4
	standaloneRaw, _ := json.Marshal(standalone)
	if _, err := parseProject(standaloneRaw); err != nil {
		t.Fatal("standalone v8 with only local calls", err)
	}
	d := projectFunctionDesktop(t, singleLevel(functionScene(t)))
	op := desktopInput{Type: "logicSet", Logic: cloneLogic(d.project.Levels[0].Scene.Logic), ProjectFunctions: json.RawMessage(`[]`), LevelID: d.project.ActiveLevelID, BaseProjectRevision: d.projectRevision}
	if err := d.editObject(op); err != nil {
		t.Fatal(err)
	}
	if d.project.Version != 7 || d.project.ProjectFunctions != nil || bytes.Contains(d.document, []byte(`"projectFunctions"`)) {
		t.Fatal("empty draft promoted old file")
	}
	p := sharedFunctionProject(t)
	p.ProjectFunctions = []LogicFunction{}
	for i := range p.Levels {
		p.Levels[i].Scene.Logic.Rules = []LogicRule{}
	}
	raw, _ := p.portable()
	if !bytes.Contains(raw, []byte(`"projectFunctions":[]`)) {
		t.Fatal("required empty array omitted")
	}
	if _, err := parseProject(raw); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range [][]byte{bytes.Replace(raw, []byte(`,"projectFunctions":[]`), nil, 1), bytes.Replace(raw, []byte(`"projectFunctions":[]`), []byte(`"projectFunctions":null`), 1), bytes.Replace(raw, []byte(`"version":8`), []byte(`"version":7`), 1)} {
		if _, err := parseProject(invalid); err == nil {
			t.Fatal("invalid project library contract accepted")
		}
	}
	op.BaseProjectRevision = d.projectRevision
	op.ProjectFunctions = json.RawMessage(`null`)
	if d.editObject(op) == nil {
		t.Fatal("null draft accepted")
	}
	op.ProjectFunctions = nil
	if d.editObject(op) == nil {
		t.Fatal("partial context accepted")
	}
}

func TestProjectFunctionsAbsentLogicDraftPreservesLevel(t *testing.T) {
	for _, shared := range []bool{false, true} {
		t.Run(fmt.Sprintf("shared=%t", shared), func(t *testing.T) {
			s := sample()
			if s.Version != 1 || s.Logic != nil {
				t.Fatal("fixture must start without logic in format 1")
			}
			d := projectFunctionDesktop(t, singleLevel(s))
			original := bytes.Clone(d.document)
			library := []LogicFunction{}
			if shared {
				library = []LogicFunction{{ID: "unused", Name: "공용", Parameters: []LogicParameter{}, Locals: []LogicLocal{}, ReturnType: "void", Actions: []LogicAction{{Type: "return"}}}}
			}
			raw, _ := json.Marshal(library)
			op := desktopInput{Type: "logicSet", Logic: &GameplayLogic{Version: 1, Variables: []LogicVariable{}, Rules: []LogicRule{}}, ProjectFunctions: raw, LevelID: d.project.ActiveLevelID, BaseProjectRevision: d.projectRevision}
			if err := d.editObject(op); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(d.project.Levels[0].Scene, s) || d.projectRevision == "initial" || len(d.undo) != 1 {
				t.Fatal("empty native draft changed the authored level or omitted its acknowledgement")
			}
			if !shared && !bytes.Equal(d.document, original) || shared && d.project.Version != 8 {
				t.Fatal("wrong project promotion")
			}
			loaded, err := d.app.readProject()
			if err != nil || loaded.Scene != nil && !reflect.DeepEqual(*loaded.Scene, s) || loaded.Game != nil && !reflect.DeepEqual(loaded.Game.Levels[0].Scene, s) {
				t.Fatal("autosave introduced logic", err)
			}
			if err := d.change(d.undo[0], "undo", "undo"); err != nil || !bytes.Equal(d.document, original) {
				t.Fatal("undo changed the original", err)
			}
		})
	}
	// An already authored empty logic block remains present, and a deliberate
	// newer logic version is not silently downgraded by the normalization.
	for _, version := range []int{1, 4} {
		s := sample()
		logic := &GameplayLogic{Version: version, Variables: []LogicVariable{}, Rules: []LogicRule{}}
		if version == 1 {
			s.Logic, s.Version = cloneLogic(logic), 5
		} else {
			logic.Signals, logic.Functions = []LogicSignal{}, []LogicFunction{}
		}
		d := projectFunctionDesktop(t, singleLevel(s))
		if err := d.editObject(desktopInput{Type: "logicSet", Logic: logic, ProjectFunctions: json.RawMessage(`[]`), LevelID: d.project.ActiveLevelID, BaseProjectRevision: d.projectRevision}); err != nil || !reflect.DeepEqual(d.project.Levels[0].Scene.Logic, logic) {
			t.Fatal("authored logic was erased or downgraded", version, err)
		}
	}
}

func TestProjectFunctionsAIReplacementAndFullProjectValidation(t *testing.T) {
	p := sharedFunctionProject(t)
	scene := mustProjectView(t, p, p.ActiveLevelID)
	plan, err := decodePlan(scene, `{"summary":"유지"}`, p.ProjectFunctions)
	if err != nil || plan.ProjectFunctions != nil || p.validatePlan(plan) != nil {
		t.Fatal("omission changed library", err)
	}
	for _, raw := range []string{`{"summary":"잘못된 초기화","projectFunctions":null}`, `{"summary":"사용 중 삭제","projectFunctions":[]}`} {
		if _, err := decodePlan(scene, raw, p.ProjectFunctions); err == nil {
			t.Fatal("invalid replacement accepted")
		}
	}
	defs := cloneFunctions(p.ProjectFunctions)
	defs[0].Parameters[1].Type = "string"
	defs[0].Actions = []LogicAction{{Type: "return", Value: json.RawMessage(`1`)}}
	logic := cloneLogic(scene.Logic)
	logic.Rules[0].Actions[0].Arguments[1].Value = json.RawMessage(`"current"`)
	raw, _ := json.Marshal(Patch{Summary: "현재와 공용", Logic: logic, ProjectFunctions: &defs})
	plan, err = decodePlan(scene, string(raw), p.ProjectFunctions)
	if err != nil {
		t.Fatal(err)
	}
	if err = p.validatePlan(plan); err == nil || !strings.Contains(err.Error(), "다른 레벨") {
		t.Fatal("other-level AI conflict missed", err)
	}
	format := extendBehaviorSchema(patchSchema())
	if format["$defs"].(schema)["action4"] == nil || format["properties"].(schema)["projectFunctions"] == nil {
		t.Fatal("AI schema missing scoped functions")
	}
}

func TestProjectFunctionsUTF8BudgetAndCount(t *testing.T) {
	functions := make([]LogicFunction, 32)
	for i := range functions {
		functions[i] = LogicFunction{ID: fmt.Sprintf("shared%d", i), Name: "공용", Parameters: []LogicParameter{}, Locals: []LogicLocal{}, ReturnType: "void", Actions: make([]LogicAction, 32)}
		for j := range functions[i].Actions {
			text, _ := json.Marshal(strings.Repeat("가", 150))
			functions[i].Actions[j] = LogicAction{Type: "message", Text: text}
		}
	}
	raw, err := enginewire.PayloadJSON(functions)
	if err != nil {
		t.Fatal(err)
	}
	remaining := maxProjectFunctionsBytes - len(raw)
	if remaining <= 0 {
		t.Fatal("fixture needs space", remaining)
	}
	for i := range functions {
		for j := range functions[i].Actions {
			var text string
			_ = json.Unmarshal(functions[i].Actions[j].Text, &text)
			added := min(remaining, 240-utf8.RuneCountInString(text))
			text += strings.Repeat(">", added)
			remaining -= added
			functions[i].Actions[j].Text, _ = json.Marshal(text)
		}
	}
	if remaining != 0 {
		t.Fatal("fixture capacity", remaining)
	}
	raw, _ = enginewire.PayloadJSON(functions)
	if len(raw) != maxProjectFunctionsBytes {
		t.Fatal("wrong canonical boundary", len(raw))
	}
	if _, err := validateProjectFunctions(functions); err != nil {
		t.Fatal("exact UTF-8 boundary", err)
	}
	// HTML escaping must not reject the same authored characters at a lower limit.
	escaped, _ := json.Marshal(functions)
	if len(escaped) <= len(raw) {
		t.Fatal("fixture did not exercise escaping")
	}
	if err := enginewire.ValidateSceneContext(json.RawMessage(`{}`), escaped); err != nil {
		t.Fatal("wire normalized size", err)
	}
	last := &functions[len(functions)-1].Actions[31]
	var text string
	_ = json.Unmarshal(last.Text, &text)
	last.Text, _ = json.Marshal(text + ">")
	if _, err := validateProjectFunctions(functions); err == nil {
		t.Fatal("512 KiB plus one accepted")
	}
	functions = make([]LogicFunction, 33)
	for i := range functions {
		functions[i] = LogicFunction{ID: fmt.Sprintf("f%d", i), Name: "함수", Parameters: []LogicParameter{}, Locals: []LogicLocal{}, ReturnType: "void", Actions: []LogicAction{{Type: "return"}}}
	}
	if _, err := validateProjectFunctions(functions); err == nil {
		t.Fatal("33 shared functions accepted")
	}
}
