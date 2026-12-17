package studioapp

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"
)

func uiActionButton(t *testing.T, screen *GameUIScreen) *GameUINode {
	t.Helper()
	for i := range screen.Nodes {
		if screen.Nodes[i].Type == "button" {
			return &screen.Nodes[i]
		}
	}
	t.Fatal("fixture has no button")
	return nil
}

func uiActionProject(t *testing.T, actions ...LogicAction) GameProject {
	t.Helper()
	p := gameUITestProject(t)
	p.UI.Version = gameUIActionsVersion
	p.UI.Screens[0].Levels = []string{"a"}
	uiActionButton(t, &p.UI.Screens[0]).OnClick = &GameUIOnClick{Kind: "actions", Actions: actions}
	return p
}

func TestGameUIActionsStrictShapeAndVersionRoundTrip(t *testing.T) {
	for _, intent := range []string{"newGame", "pause", "resume", "restart", "returnToTitle"} {
		p := gameUITestProject(t)
		p.UI.Version = 2
		uiActionButton(t, &p.UI.Screens[0]).OnClick = &GameUIOnClick{Kind: "intent", Intent: intent}
		raw := gameUITestJSON(t, p)
		read, err := parseProject(raw)
		if err != nil || read.Version != 13 || !bytes.Equal(raw, gameUITestJSON(t, read)) {
			t.Fatal("intent round trip", intent, err)
		}
		p.UI.Version = 1
		if _, err := parseProject(gameUITestJSON(t, p)); err == nil {
			t.Fatal("UI1 silently upgraded for intent")
		}
		if err := p.validate(); err == nil {
			t.Fatal("programmatic UI1 accepted intent")
		}
	}
	legacy := gameUITestProject(t)
	before := gameUITestJSON(t, legacy)
	if err := legacy.validate(); err != nil || !bytes.Equal(before, gameUITestJSON(t, legacy)) || bytes.Contains(before, []byte("onClick")) {
		t.Fatal("UI1 changed", err)
	}
	legacy.UI.Version = 2
	if _, err := parseProject(gameUITestJSON(t, legacy)); err != nil {
		t.Fatal("UI2 without actions should preserve explicit version", err)
	}
	for _, raw := range []string{
		`null`, `{}`, `{"kind":"intent"}`, `{"kind":"intent","intent":"quit"}`, `{"kind":"intent","intent":null}`,
		`{"kind":"screen"}`, `{"kind":"screen","screenId":"!invalid"}`, `{"kind":"screen","screenId":"dialogue","intent":"pause"}`,
		`{"kind":"branch"}`, `{"kind":"branch","variable":"game:flag","trueScreenId":"a","falseScreenId":"b","extra":true}`,
		`{"kind":"branch","variable":"game:flag","trueScreenId":"a","falseScreenId":"a"}`,
		`{"kind":"branch","variable":"game:flag","trueScreenId":"a","falseScreenId":"b","actions":[]}`,
		`{"kind":"intent","intent":"pause","actions":[]}`, `{"kind":"actions","actions":[]}`, `{"kind":"actions","actions":null}`,
		`{"kind":"actions","actions":[{"type":"message","text":"ok"}],"intent":"pause"}`,
		`{"kind":"actions","actions":[{"type":"spawnProgram","programId":"private"}]}`,
		`{"kind":"actions","actions":[{"type":"set","variable":"game:coins","value":1,"extra":1}]}`,
		`{"kind":"intent","kind":"intent","intent":"pause"}`, `{"Kind":"intent","intent":"pause"}`,
		`{"kind":"intent","intent":"pa\ud800use"}`, `{"kind":"intent","intent":"pause","unknown":true}`,
	} {
		p := gameUITestProject(t)
		node := uiActionButton(t, &p.UI.Screens[0])
		nodeRaw := gameUITestJSON(t, node)
		nodeRaw = append([]byte(`{"onClick":`+raw+`,`), nodeRaw[1:]...)
		var got GameUINode
		if json.Unmarshal(nodeRaw, &got) == nil {
			t.Fatal("invalid click accepted", raw)
		}
	}
	p := uiActionProject(t, LogicAction{Type: "message", Text: json.RawMessage(`"ok"`)})
	click := uiActionButton(t, &p.UI.Screens[0]).OnClick
	p.UI.Screens[0].Nodes[1].OnClick = click
	if p.validate() == nil {
		t.Fatal("non-button accepted onClick")
	}
	p.UI.Screens[0].Nodes[1].OnClick = nil
	click.Kind, click.Intent, click.Actions = "intent", "pause", []LogicAction{}
	if p.validate() == nil {
		t.Fatal("programmatic mixed union lost empty actions")
	}
}

func TestGameUIButtonActionsAllowOnlyOneShotEffectsWAVs(t *testing.T) {
	p := uiActionProject(t, LogicAction{Type: "playAudio", AudioAssetID: "audio_click", Bus: "effects"})
	p.Version = gameProjectAudioAssetsVersion
	p.ComponentTypes = []ComponentTypeDefinition{}
	p.Assets = append(p.Assets, audioAssetFixture("audio_click", "Click", projectWAVFixture(8000, 1, 8, []byte{128, 128, 128, 128, 128, 128, 128, 128})))
	if err := p.validate(); err != nil {
		t.Fatalf("valid one-shot effects button rejected: %v", err)
	}

	for name, action := range map[string]LogicAction{
		"missing asset": {Type: "playAudio", AudioAssetID: "audio_missing", Bus: "effects"},
		"loop":          {Type: "playAudio", AudioAssetID: "audio_click", Loop: true, Bus: "effects"},
		"music bus":     {Type: "playAudio", AudioAssetID: "audio_click", Bus: "music"},
		"stop":          {Type: "stopAudio"},
	} {
		t.Run(name, func(t *testing.T) {
			candidate := uiActionProject(t, action)
			candidate.Version = gameProjectAudioAssetsVersion
			candidate.ComponentTypes = []ComponentTypeDefinition{}
			candidate.Assets = append(candidate.Assets, p.Assets...)
			if err := candidate.validate(); err == nil {
				t.Fatalf("unsupported UI audio action accepted: %+v", action)
			}
		})
	}
}

func TestGameUIConditionalDialogueNavigationRequiresUI5AndApplicableBooleanPages(t *testing.T) {
	newProject := func() GameProject {
		p := gameUITestProject(t)
		p.UI.Version = gameUIConditionalNavigationVersion
		p.UI.Screens[0].Levels = []string{"a"}
		for _, level := range p.Levels {
			level.Scene.Logic.Variables = append(level.Scene.Logic.Variables, LogicVariable{
				ID: "questAccepted", Name: "questAccepted", Scope: "game", Type: "boolean", Initial: json.RawMessage(`false`),
			})
		}
		for _, id := range []string{"quest-accepted", "quest-declined"} {
			target := cloneGameUI(p.UI).Screens[0]
			target.ID, target.Name, target.Role, target.Modal = id, id, "pause", true
			target.Levels = []string{"a"}
			p.UI.Screens = append(p.UI.Screens, target)
		}
		uiActionButton(t, &p.UI.Screens[0]).OnClick = &GameUIOnClick{
			Kind: "branch", Variable: "game:questAccepted", TrueScreenID: "quest-accepted", FalseScreenID: "quest-declined",
		}
		return p
	}
	p := newProject()
	if err := validateGameUI(p); err != nil {
		t.Fatal("valid boolean dialogue branch rejected", err)
	}
	raw := gameUITestJSON(t, p)
	parsed, err := parseProject(raw)
	if err != nil || !bytes.Equal(raw, gameUITestJSON(t, parsed)) {
		t.Fatal("UI5 branch round trip changed", err)
	}

	cases := map[string]func(*GameProject){
		"UI4 must not infer branch support": func(p *GameProject) { p.UI.Version = gameUIScreenNavigationVersion },
		"missing condition variable":        func(p *GameProject) { uiActionButton(t, &p.UI.Screens[0]).OnClick.Variable = "game:missing" },
		"non-boolean condition": func(p *GameProject) {
			for i := range p.Levels {
				for j := range p.Levels[i].Scene.Logic.Variables {
					if p.Levels[i].Scene.Logic.Variables[j].ID == "questAccepted" {
						p.Levels[i].Scene.Logic.Variables[j].Type = "number"
						p.Levels[i].Scene.Logic.Variables[j].Initial = json.RawMessage(`0`)
					}
				}
			}
		},
		"missing true screen":  func(p *GameProject) { uiActionButton(t, &p.UI.Screens[0]).OnClick.TrueScreenID = "missing" },
		"missing false screen": func(p *GameProject) { uiActionButton(t, &p.UI.Screens[0]).OnClick.FalseScreenID = "missing" },
		"non-modal branch target": func(p *GameProject) {
			p.UI.Screens[2].Modal = false
		},
		"target misses an applied level": func(p *GameProject) { p.UI.Screens[2].Levels = []string{"b"} },
		"same target for both outcomes":  func(p *GameProject) { uiActionButton(t, &p.UI.Screens[0]).OnClick.FalseScreenID = "quest-accepted" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			candidate := newProject()
			mutate(&candidate)
			if err := validateGameUI(candidate); err == nil {
				t.Fatal("invalid conditional navigation accepted")
			}
		})
	}
	levelVariable := newProject()
	levelVariable.Levels[0].Scene.Logic.Variables = append(levelVariable.Levels[0].Scene.Logic.Variables, LogicVariable{
		ID: "route", Name: "route", Scope: "level", Type: "boolean", Initial: json.RawMessage(`false`),
	})
	levelVariable.Levels[1].Scene.Logic.Variables = append(levelVariable.Levels[1].Scene.Logic.Variables, levelVariable.Levels[0].Scene.Logic.Variables[len(levelVariable.Levels[0].Scene.Logic.Variables)-1])
	levelVariable.UI.Screens[0].Levels = []string{}
	branch := uiActionButton(t, &levelVariable.UI.Screens[0]).OnClick
	branch.Variable = "level:route"
	if validateGameUI(levelVariable) == nil {
		t.Fatal("global dialogue screen accepted a level-local branch condition")
	}
}

func TestGameUIScreenNavigationRequiresUI4AndApplicableModalPausePage(t *testing.T) {
	newProject := func() GameProject {
		p := gameUITestProject(t)
		p.UI.Version = gameUIScreenNavigationVersion
		target := cloneGameUI(p.UI).Screens[0]
		target.ID, target.Name, target.Role, target.Modal = "dialogue-next", "다음 대화", "pause", true
		target.Levels = []string{}
		p.UI.Screens = append(p.UI.Screens, target)
		uiActionButton(t, &p.UI.Screens[0]).OnClick = &GameUIOnClick{Kind: "screen", ScreenID: target.ID}
		return p
	}
	p := newProject()
	if err := validateGameUI(p); err != nil {
		t.Fatal("valid screen route rejected", err)
	}
	raw := gameUITestJSON(t, p)
	parsed, err := parseProject(raw)
	if err != nil || !bytes.Equal(raw, gameUITestJSON(t, parsed)) {
		t.Fatal("UI4 screen route round trip", err)
	}
	cases := map[string]func(*GameProject){
		"version 3":                           func(p *GameProject) { p.UI.Version = gameUIStringListVersion },
		"missing target":                      func(p *GameProject) { uiActionButton(t, &p.UI.Screens[0]).OnClick.ScreenID = "absent" },
		"non modal":                           func(p *GameProject) { p.UI.Screens[2].Modal = false },
		"wrong role":                          func(p *GameProject) { p.UI.Screens[2].Role = "overlay" },
		"target misses applied level":         func(p *GameProject) { p.UI.Screens[2].Levels = []string{"b"}; p.UI.Screens[0].Levels = []string{"a"} },
		"all-level source with scoped target": func(p *GameProject) { p.UI.Screens[2].Levels = []string{"a", "b"} },
	}
	for name, mutate := range cases {
		candidate := newProject()
		mutate(&candidate)
		if err := validateGameUI(candidate); err == nil {
			t.Fatalf("%s accepted", name)
		}
	}
}

func TestGameUIActionsExistingTypedLanguageAndApplicableLevels(t *testing.T) {
	fn := LogicFunction{ID: "greet", Name: "인사", Parameters: []LogicParameter{}, Locals: []LogicLocal{}, ReturnType: "void", Actions: []LogicAction{{Type: "message", Text: json.RawMessage(`"hello"`)}}}
	cases := map[string]struct {
		actions []LogicAction
		prepare func(*GameProject)
		valid   bool
	}{
		"game number":         {actions: []LogicAction{{Type: "add", Variable: "game:coins", Value: json.RawMessage(`1`)}}, valid: true},
		"game boolean":        {actions: []LogicAction{{Type: "toggle", Variable: "game:canUse"}}, valid: true},
		"public level":        {actions: []LogicAction{{Type: "set", Variable: "level:status", Value: json.RawMessage(`"ready"`)}}, valid: true},
		"all selected levels": {actions: []LogicAction{{Type: "set", Variable: "level:status", Value: json.RawMessage(`"ready"`)}}, prepare: func(p *GameProject) { p.UI.Screens[0].Levels = []string{"a", "b"} }, valid: true},
		"global game real slots": {actions: []LogicAction{{Type: "add", Variable: "game:coins", Value: json.RawMessage(`1`)}}, prepare: func(p *GameProject) {
			p.UI.Screens[0].Levels = []string{}
			p.Levels[1].Scene.Logic.Variables = append(p.Levels[1].Scene.Logic.Variables, p.Levels[0].Scene.Logic.Variables[0])
		}, valid: true},
		"global game catalog only":   {actions: []LogicAction{{Type: "add", Variable: "game:coins", Value: json.RawMessage(`1`)}}, prepare: func(p *GameProject) { p.UI.Screens[0].Levels = []string{} }, valid: false},
		"selected game missing slot": {actions: []LogicAction{{Type: "add", Variable: "game:coins", Value: json.RawMessage(`1`)}}, prepare: func(p *GameProject) { p.UI.Screens[0].Levels = []string{"a", "b"} }, valid: false},
		"global level forbidden":     {actions: []LogicAction{{Type: "set", Variable: "level:status", Value: json.RawMessage(`"ready"`)}}, prepare: func(p *GameProject) { p.UI.Screens[0].Levels = []string{} }, valid: false},
		"public actor":               {actions: []LogicAction{{Type: "visible", Target: json.RawMessage(`"marker"`), Enabled: json.RawMessage(`true`)}}, valid: true},
		"actor missing in second":    {actions: []LogicAction{{Type: "visible", Target: json.RawMessage(`"marker"`), Enabled: json.RawMessage(`true`)}}, prepare: func(p *GameProject) { p.UI.Screens[0].Levels = []string{"a", "b"}; p.Levels[1].Scene.Objects = nil }, valid: false},
		"actor global forbidden":     {actions: []LogicAction{{Type: "visible", Target: json.RawMessage(`"marker"`), Enabled: json.RawMessage(`true`)}}, prepare: func(p *GameProject) { p.UI.Screens[0].Levels = []string{} }, valid: false},
		"level function":             {actions: []LogicAction{{Type: "call", Function: "greet", Arguments: []LogicArgument{}}}, prepare: func(p *GameProject) { p.Levels[0].Scene.Logic.Functions = []LogicFunction{fn} }, valid: true},
		"missing second function": {actions: []LogicAction{{Type: "call", Function: "greet", Arguments: []LogicArgument{}}}, prepare: func(p *GameProject) {
			p.UI.Screens[0].Levels = []string{"a", "b"}
			p.Levels[0].Scene.Logic.Functions = []LogicFunction{fn}
		}, valid: false},
		"global level function": {actions: []LogicAction{{Type: "call", Function: "greet", Arguments: []LogicArgument{}}}, prepare: func(p *GameProject) {
			p.UI.Screens[0].Levels = []string{}
			p.Levels[0].Scene.Logic.Functions = []LogicFunction{fn}
			p.Levels[1].Scene.Logic.Functions = []LogicFunction{fn}
		}, valid: false},
		"global project function": {actions: []LogicAction{{Type: "call", Scope: "project", Function: "greet", Arguments: []LogicArgument{}}}, prepare: func(p *GameProject) { p.UI.Screens[0].Levels = []string{}; p.ProjectFunctions = []LogicFunction{fn} }, valid: true},
		"typed signal": {actions: []LogicAction{{Type: "emit", Name: "notice", Payload: json.RawMessage(`1`)}}, prepare: func(p *GameProject) {
			p.Levels[0].Scene.Logic.Signals = []LogicSignal{{Name: "notice", Type: "number"}}
		}, valid: true},
		"legacy untyped signal": {actions: []LogicAction{{Type: "emit", Name: "notice"}}, valid: false},
		"missing signal second": {actions: []LogicAction{{Type: "emit", Name: "notice", Payload: json.RawMessage(`1`)}}, prepare: func(p *GameProject) {
			p.UI.Screens[0].Levels = []string{"a", "b"}
			p.Levels[0].Scene.Logic.Signals = []LogicSignal{{Name: "notice", Type: "number"}}
		}, valid: false},
		"global signal":             {actions: []LogicAction{{Type: "emit", Name: "notice"}}, prepare: func(p *GameProject) { p.UI.Screens[0].Levels = []string{} }, valid: false},
		"other level":               {actions: []LogicAction{{Type: "portal", LevelID: "b"}}, valid: true},
		"self level":                {actions: []LogicAction{{Type: "portal", LevelID: "a"}}, valid: false},
		"missing level":             {actions: []LogicAction{{Type: "portal", LevelID: "gone"}}, valid: false},
		"global portal":             {actions: []LogicAction{{Type: "portal", LevelID: "b"}}, prepare: func(p *GameProject) { p.UI.Screens[0].Levels = []string{} }, valid: false},
		"same level among selected": {actions: []LogicAction{{Type: "portal", LevelID: "b"}}, prepare: func(p *GameProject) { p.UI.Screens[0].Levels = []string{"a", "b"} }, valid: false},
		"arrival not gate":          {actions: []LogicAction{{Type: "portal", LevelID: "b", ActorID: "marker"}}, valid: false},
		"root return":               {actions: []LogicAction{{Type: "return"}}, valid: false},
		"no UI event fields":        {actions: []LogicAction{{Type: "message", Text: json.RawMessage(`{"kind":"event","property":"name"}`)}}, valid: false},
		"wrong variable type":       {actions: []LogicAction{{Type: "toggle", Variable: "game:coins"}}, valid: false},
		"private missing variable":  {actions: []LogicAction{{Type: "add", Variable: "level:instance_health", Value: json.RawMessage(`1`)}}, valid: false},
		"wait authored only":        {actions: []LogicAction{{Type: "wait", Seconds: json.RawMessage(`1`)}, {Type: "message", Text: json.RawMessage(`"later"`)}}, valid: true},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			p := uiActionProject(t, c.actions...)
			if c.prepare != nil {
				c.prepare(&p)
			}
			before := gameUITestJSON(t, p)
			err := p.validate()
			if (err == nil) != c.valid {
				t.Fatal("unexpected action validation", err)
			}
			if !bytes.Equal(before, gameUITestJSON(t, p)) {
				t.Fatal("validation mutated project")
			}
			if c.valid {
				read, err := parseProject(before)
				if err != nil || !bytes.Equal(before, gameUITestJSON(t, read)) {
					t.Fatal("valid action round trip", err)
				}
			}
		})
	}
}

func TestGameUIProjectFunctionArgumentsCanReadScopedActorProperties(t *testing.T) {
	p := gameUITestProject(t)
	p.UI.Version = gameUIActionsVersion
	p.UI.Screens[0].Levels = []string{"a", "b"}
	p.ProjectFunctions = []LogicFunction{{
		ID: "showName", Name: "Show name",
		Parameters: []LogicParameter{{ID: "name", Name: "Name", Type: "string"}},
		Locals:     []LogicLocal{}, ReturnType: "void",
		Actions: []LogicAction{{Type: "message", Text: json.RawMessage(`{"kind":"parameter","parameter":"name"}`)}},
	}}
	call := LogicAction{Type: "call", Scope: "project", Function: "showName", Arguments: []LogicArgument{{
		Parameter: "name", Value: json.RawMessage(`{"kind":"property","property":"actor.name","target":{"kind":"actor","actor":"marker"}}`),
	}}}
	uiActionButton(t, &p.UI.Screens[0]).OnClick = &GameUIOnClick{Kind: "actions", Actions: []LogicAction{call}}
	if err := validateGameUI(p); err != nil {
		t.Fatal("a same-type property from an actor shared by every applied level must validate", err)
	}
	clone := func() GameProject {
		cloned, err := parseProject(gameUITestJSON(t, p))
		if err != nil {
			t.Fatal("clone property-argument fixture", err)
		}
		return cloned
	}

	allLevels := clone()
	allLevels.UI.Screens[0].Levels = nil
	if err := validateGameUI(allLevels); err == nil {
		t.Fatal("an actor property must not be available to a screen scoped to every level")
	}

	missingActor := clone()
	missingActor.Levels[1].Scene.Objects = nil
	if err := validateGameUI(missingActor); err == nil {
		t.Fatal("an actor property must be rejected when its target is absent from one applied level")
	}

	missingCapability := clone()
	call.Arguments[0].Value = json.RawMessage(`{"kind":"property","property":"physics.mass","target":{"kind":"actor","actor":"marker"}}`)
	uiActionButton(t, &missingCapability.UI.Screens[0]).OnClick = &GameUIOnClick{Kind: "actions", Actions: []LogicAction{call}}
	if err := validateGameUI(missingCapability); err == nil {
		t.Fatal("a physics property must require a body-capable shared actor")
	}
}

func TestGameUIProjectFunctionArgumentsSupportCompositeVariablesAndLiterals(t *testing.T) {
	stringType := LogicValueType{Kind: "string"}
	numberType := LogicValueType{Kind: "number"}
	arraySchema := LogicTypeDescriptor{Version: 1, Root: LogicValueType{Kind: "array", Items: &stringType}}
	mapSchema := LogicTypeDescriptor{Version: 1, Root: LogicValueType{Kind: "map", Values: &numberType}}
	recordSchema := LogicTypeDescriptor{Version: 1, Root: LogicValueType{Kind: "record", Fields: []LogicValueField{{Name: "score", Type: numberType}}}}
	profilesSchema := LogicTypeDescriptor{Version: 1, Root: LogicValueType{Kind: "map", Values: &LogicValueType{Kind: "array", Items: &LogicValueType{Kind: "record", Fields: recordSchema.Root.Fields}}}}
	wrongProfilesSchema := LogicTypeDescriptor{Version: 1, Root: LogicValueType{Kind: "map", Values: &LogicValueType{Kind: "record", Fields: []LogicValueField{{Name: "score", Type: stringType}}}}}
	p := uiActionProject(t)
	p.UI.Screens[0].Levels = []string{"a", "b"}
	p.ProjectFunctions = []LogicFunction{{
		ID: "consumeComposites", Name: "Consume composites",
		Parameters: []LogicParameter{
			{ID: "tasks", Name: "Tasks", Type: "array", TypeSchema: &arraySchema},
			{ID: "scores", Name: "Scores", Type: "map", TypeSchema: &mapSchema},
			{ID: "profile", Name: "Profile", Type: "record", TypeSchema: &recordSchema},
		},
		Locals: []LogicLocal{}, ReturnType: "void", Actions: []LogicAction{{Type: "message", Text: json.RawMessage(`"ok"`)}},
	}}
	for levelIndex := range p.Levels {
		logic := p.Levels[levelIndex].Scene.Logic
		logic.Version = 8
		logic.Variables = append(logic.Variables,
			LogicVariable{ID: "tasks", Name: "Tasks", Scope: "game", Type: "array", TypeSchema: &arraySchema, Initial: json.RawMessage(`[]`)},
			LogicVariable{ID: "scores", Name: "Scores", Scope: "game", Type: "map", TypeSchema: &mapSchema, Initial: json.RawMessage(`{}`)},
			LogicVariable{ID: "profile", Name: "Profile", Scope: "game", Type: "record", TypeSchema: &recordSchema, Initial: json.RawMessage(`{"score":1}`)},
			LogicVariable{ID: "profile", Name: "Profile", Scope: "level", Type: "record", TypeSchema: &recordSchema, Initial: json.RawMessage(`{"score":1}`)},
			LogicVariable{ID: "profiles", Name: "Profiles", Scope: "game", Type: "map", TypeSchema: &profilesSchema, Initial: json.RawMessage(`{"active":[{"score":2}]}`)},
			LogicVariable{ID: "profiles", Name: "Entity profiles", Scope: "entity", Owner: "marker", Type: "map", TypeSchema: &profilesSchema, Initial: json.RawMessage(`{"active":[{"score":2}]}`)},
			LogicVariable{ID: "wrongProfiles", Name: "Wrong profiles", Scope: "game", Type: "map", TypeSchema: &wrongProfilesSchema, Initial: json.RawMessage(`{"active":{"score":"two"}}`)},
		)
	}
	call := LogicAction{Type: "call", Scope: "project", Function: "consumeComposites", Arguments: []LogicArgument{
		{Parameter: "tasks", Value: json.RawMessage(`{"kind":"variable","variable":"game:tasks"}`)},
		{Parameter: "scores", Value: json.RawMessage(`{"kind":"variable","variable":"game:scores"}`)},
		{Parameter: "profile", Value: json.RawMessage(`{"kind":"variable","variable":"level:profile"}`)},
	}}
	cloneProject := func() GameProject {
		cloned, err := parseProject(gameUITestJSON(t, p))
		if err != nil {
			t.Fatal("clone composite argument fixture", err)
		}
		return cloned
	}
	uiActionButton(t, &p.UI.Screens[0]).OnClick = &GameUIOnClick{Kind: "actions", Actions: []LogicAction{call}}
	if err := validateGameUI(p); err != nil {
		t.Fatal("matching array, map, game record and explicit-level record variables should validate", err)
	}

	getResult := cloneProject()
	getCall := call
	getCall.Arguments = append([]LogicArgument(nil), call.Arguments...)
	getCall.Arguments[2].Value = json.RawMessage(`{"kind":"operation","op":"get","args":[{"kind":"operation","op":"get","args":[{"kind":"variable","variable":"game:profiles"},"active"]},0]}`)
	uiActionButton(t, &getResult.UI.Screens[0]).OnClick = &GameUIOnClick{Kind: "actions", Actions: []LogicAction{getCall}}
	if err := validateGameUI(getResult); err != nil {
		t.Fatal("nested map/array get with the exact record descriptor should validate", err)
	}
	entityGetResult := cloneProject()
	entityGetCall := call
	entityGetCall.Arguments = append([]LogicArgument(nil), call.Arguments...)
	entityGetCall.Arguments[2].Value = json.RawMessage(`{"kind":"operation","op":"get","args":[{"kind":"operation","op":"get","args":[{"kind":"variable","variable":"entity:marker:profiles"},"active"]},0]}`)
	uiActionButton(t, &entityGetResult.UI.Screens[0]).OnClick = &GameUIOnClick{Kind: "actions", Actions: []LogicAction{entityGetCall}}
	if err := validateGameUI(entityGetResult); err != nil {
		t.Fatal("nested get from an explicit-level entity variable should validate with its owner-qualified key", err)
	}

	wrongGet := cloneProject()
	wrongGetCall := call
	wrongGetCall.Arguments = append([]LogicArgument(nil), call.Arguments...)
	wrongGetCall.Arguments[2].Value = json.RawMessage(`{"kind":"operation","op":"get","args":[{"kind":"variable","variable":"game:wrongProfiles"},"active"]}`)
	uiActionButton(t, &wrongGet.UI.Screens[0]).OnClick = &GameUIOnClick{Kind: "actions", Actions: []LogicAction{wrongGetCall}}
	if err := validateGameUI(wrongGet); err == nil {
		t.Fatal("composite get results with a mismatched child descriptor must be rejected")
	}
	primitiveGet := cloneProject()
	primitiveGetCall := call
	primitiveGetCall.Arguments = append([]LogicArgument(nil), call.Arguments...)
	primitiveGetCall.Arguments[2].Value = json.RawMessage(`{"kind":"operation","op":"get","args":[{"kind":"variable","variable":"game:scores"},"missing"]}`)
	uiActionButton(t, &primitiveGet.UI.Screens[0]).OnClick = &GameUIOnClick{Kind: "actions", Actions: []LogicAction{primitiveGetCall}}
	if err := validateGameUI(primitiveGet); err == nil {
		t.Fatal("scalar get results must remain unavailable to composite UI parameters")
	}

	allLevels := cloneProject()
	allLevels.UI.Screens[0].Levels = []string{}
	allCall := call
	allCall.Arguments = append([]LogicArgument(nil), call.Arguments...)
	allCall.Arguments[2].Value = json.RawMessage(`{"kind":"variable","variable":"game:profile"}`)
	uiActionButton(t, &allLevels.UI.Screens[0]).OnClick = &GameUIOnClick{Kind: "actions", Actions: []LogicAction{allCall}}
	if err := validateGameUI(allLevels); err != nil {
		t.Fatal("matching game composites should be available when a screen applies to every level", err)
	}
	allCall.Arguments[2].Value = json.RawMessage(`{"kind":"variable","variable":"level:profile"}`)
	uiActionButton(t, &allLevels.UI.Screens[0]).OnClick = &GameUIOnClick{Kind: "actions", Actions: []LogicAction{allCall}}
	if err := validateGameUI(allLevels); err == nil {
		t.Fatal("level composite variables must be unavailable to an all-level screen")
	}

	literalComposite := cloneProject()
	literalCall := call
	literalCall.Arguments = append([]LogicArgument(nil), call.Arguments...)
	literalCall.Arguments[0].Value = json.RawMessage(`{"kind":"literal","value":["one"]}`)
	literalCall.Arguments[1].Value = json.RawMessage(`{"kind":"literal","value":{"bonus":2}}`)
	literalCall.Arguments[2].Value = json.RawMessage(`{"kind":"literal","value":{"score":9}}`)
	uiActionButton(t, &literalComposite.UI.Screens[0]).OnClick = &GameUIOnClick{Kind: "actions", Actions: []LogicAction{literalCall}}
	if err := validateGameUI(literalComposite); err != nil {
		t.Fatal("descriptor-valid array, map and record literals should be accepted as UI function arguments", err)
	}
	wrongLiteral := cloneProject()
	literalCall.Arguments = append([]LogicArgument(nil), call.Arguments...)
	literalCall.Arguments[0].Value = json.RawMessage(`{"kind":"literal","value":[false]}`)
	uiActionButton(t, &wrongLiteral.UI.Screens[0]).OnClick = &GameUIOnClick{Kind: "actions", Actions: []LogicAction{literalCall}}
	if err := validateGameUI(wrongLiteral); err == nil {
		t.Fatal("a composite literal that violates its descriptor must be rejected")
	}

	wrongDescriptor := cloneProject()
	wrongSchema := recordSchema
	wrongSchema.Root.Fields = []LogicValueField{{Name: "score", Type: LogicValueType{Kind: "string"}}}
	for levelIndex := range wrongDescriptor.Levels {
		wrongDescriptor.Levels[levelIndex].Scene.Logic.Variables = append(wrongDescriptor.Levels[levelIndex].Scene.Logic.Variables,
			LogicVariable{ID: "otherProfile", Name: "Other profile", Scope: "level", Type: "record", TypeSchema: &wrongSchema, Initial: json.RawMessage(`{"score":"one"}`)},
		)
	}
	wrongCall := call
	wrongCall.Arguments = append([]LogicArgument(nil), call.Arguments...)
	wrongCall.Arguments[2].Value = json.RawMessage(`{"kind":"variable","variable":"level:otherProfile"}`)
	uiActionButton(t, &wrongDescriptor.UI.Screens[0]).OnClick = &GameUIOnClick{Kind: "actions", Actions: []LogicAction{wrongCall}}
	if err := validateGameUI(wrongDescriptor); err == nil {
		t.Fatal("same-root composite variable with a different descriptor must be rejected")
	}
}

func TestGameUIRejectsCompositeArgumentsToLevelFunctions(t *testing.T) {
	stringType := LogicValueType{Kind: "string"}
	arraySchema := LogicTypeDescriptor{Version: 1, Root: LogicValueType{Kind: "array", Items: &stringType}}
	p := uiActionProject(t)
	p.UI.Screens[0].Levels = []string{"a", "b"}
	for levelIndex := range p.Levels {
		logic := p.Levels[levelIndex].Scene.Logic
		logic.Version = 8
		logic.Variables = append(logic.Variables, LogicVariable{
			ID: "levelTasks", Name: "Level tasks", Scope: "level", Type: "array", TypeSchema: &arraySchema, Initial: json.RawMessage(`[]`),
		})
		logic.Functions = append(logic.Functions, LogicFunction{
			ID: "localComposite", Name: "Local composite", Parameters: []LogicParameter{{ID: "tasks", Name: "Tasks", Type: "array", TypeSchema: &arraySchema}},
			Locals: []LogicLocal{}, ReturnType: "void", Actions: []LogicAction{{Type: "return"}},
		})
	}
	uiActionButton(t, &p.UI.Screens[0]).OnClick = &GameUIOnClick{Kind: "actions", Actions: []LogicAction{{
		Type: "call", Function: "localComposite",
		Arguments: []LogicArgument{{Parameter: "tasks", Value: json.RawMessage(`{"kind":"variable","variable":"level:levelTasks"}`)}},
	}}}
	if err := validateGameUI(p); err == nil {
		t.Fatal("UI must reject composite arguments to level-local functions before saving")
	}
}

func TestGameUIActionsSharedBudgetsAndDeepClone(t *testing.T) {
	message := LogicAction{Type: "message", Text: json.RawMessage(`"hello"`)}
	for _, count := range []int{0, 1, 16, 17} {
		actions := make([]LogicAction, count)
		for i := range actions {
			actions[i] = message
		}
		p := uiActionProject(t, actions...)
		if (p.validate() == nil) != (count >= 1 && count <= 16) {
			t.Fatal("button root action budget", count)
		}
	}
	branch := LogicAction{Type: "if", Condition: json.RawMessage(`true`), Then: []LogicAction{}, Else: []LogicAction{}}
	for i := 0; i < 32; i++ {
		branch.Then = append(branch.Then, message)
		branch.Else = append(branch.Else, message)
	}
	p := uiActionProject(t, branch, branch)
	if p.validate() == nil {
		t.Fatal("aggregate existing 128-node budget bypassed by two roots")
	}
	deep := message
	for i := 0; i < 8; i++ {
		deep = LogicAction{Type: "if", Condition: json.RawMessage(`true`), Then: []LogicAction{deep}, Else: []LogicAction{}}
	}
	p = uiActionProject(t, deep)
	if p.validate() == nil {
		t.Fatal("existing depth 8 budget bypassed")
	}
	p = uiActionProject(t, branch)
	before := gameUITestJSON(t, p.UI)
	copy := cloneGameUI(p.UI)
	click := uiActionButton(t, &copy.Screens[0]).OnClick
	click.Actions[0].Condition[0] = 'f'
	click.Actions[0].Then[0].Text[1] = 'X'
	if !bytes.Equal(before, gameUITestJSON(t, p.UI)) {
		t.Fatal("action expression/branch alias")
	}
	// Lifecycle payload maps and function argument buffers use the same deep
	// clone as ordinary behavior, even before semantic validation is performed.
	bindings := authoringBindings()
	bindings.Actors["who"] = json.RawMessage(`null`)
	bindings.Variables["value"] = "game:coins"
	bindings.Signals["signal"] = "notice"
	bindings.Portals["exit"] = Portal{LevelID: "b"}
	click.Actions = []LogicAction{{Type: "spawn", PrefabID: "enemy", Bindings: bindings, Transform: &SpawnTransform{Position: json.RawMessage(`[1,2,3]`)}}, {Type: "call", Function: "greet", Arguments: []LogicArgument{{Parameter: "who", Value: json.RawMessage(`"marker"`)}}}}
	before = gameUITestJSON(t, copy)
	copied := cloneGameUI(copy)
	next := uiActionButton(t, &copied.Screens[0]).OnClick
	next.Actions[0].Bindings.Actors["who"][0] = '!'
	next.Actions[0].Bindings.Variables["value"] = "bad"
	next.Actions[0].Bindings.Signals["signal"] = "bad"
	next.Actions[0].Bindings.Portals["exit"] = Portal{LevelID: "bad"}
	next.Actions[0].Transform.Position[1] = '9'
	next.Actions[1].Arguments[0].Value[1] = 'x'
	if !bytes.Equal(before, gameUITestJSON(t, copy)) {
		t.Fatal("lifecycle/call payload alias")
	}
}

func TestGameUIActionsPublicSpawnAndPrivateReferences(t *testing.T) {
	p := authoringProject()
	p.Version = 13
	p.UI = newGameUILibrary(GameUIReferenceSize{1280, 720})
	p.UI.Version = 2
	screen := cloneGameUI(gameUITestProject(t).UI).Screens[0]
	screen.Levels = []string{"a"}
	p.UI.Screens = []GameUIScreen{screen}
	p.UI.Images = cloneGameUI(gameUITestProject(t).UI).Images
	uiActionButton(t, &p.UI.Screens[0]).OnClick = &GameUIOnClick{Kind: "actions", Actions: cloneActions(p.Levels[0].Scene.Logic.Rules[0].Actions)}
	p.Levels[0].Scene.Logic.Rules = []LogicRule{}
	if err := p.validate(); err != nil {
		t.Fatal("UI-only public spawn", err)
	}
	p.Prefabs = []PrefabDefinition{}
	if p.validate() == nil {
		t.Fatal("deleted UI-only prefab accepted")
	}
	private := prefabCoreProject(t)
	private.Version = 13
	private.UI = cloneGameUI(gameUITestProject(t).UI)
	private.UI.Version = 2
	private.UI.Screens = private.UI.Screens[:1]
	private.UI.Screens[0].Levels = []string{"a"}
	if err := private.validate(); err != nil {
		t.Fatal("private-reference test baseline", err)
	}
	click := &GameUIOnClick{Kind: "actions", Actions: []LogicAction{{Type: "visible", Target: json.RawMessage(`"a0_door"`), Enabled: json.RawMessage(`true`)}}}
	uiActionButton(t, &private.UI.Screens[0]).OnClick = click
	if private.validate() == nil {
		t.Fatal("flattened prefab-private actor exposed to UI")
	}
}

func TestGameUIActionsDependentDeletesAreAtomicAndSceneEditsPreserveUI(t *testing.T) {
	makeProject := func() GameProject {
		p := uiActionProject(t,
			LogicAction{Type: "add", Variable: "game:coins", Value: json.RawMessage(`1`)},
			LogicAction{Type: "call", Scope: "project", Function: "greet", Arguments: []LogicArgument{}},
			LogicAction{Type: "emit", Name: "notice", Payload: json.RawMessage(`1`)},
			LogicAction{Type: "portal", LevelID: "b"})
		p.UI.Screens = p.UI.Screens[:1] // References in this test come only from onClick.
		p.Levels[0].Scene.Logic.Signals = []LogicSignal{{Name: "notice", Type: "number"}}
		p.ProjectFunctions = []LogicFunction{{ID: "greet", Name: "인사", Parameters: []LogicParameter{}, Locals: []LogicLocal{}, ReturnType: "void", Actions: []LogicAction{{Type: "return"}}}}
		if err := p.validate(); err != nil {
			t.Fatal("reference test baseline", err)
		}
		return p
	}
	for _, kind := range []string{"variable", "signal", "function", "level"} {
		t.Run(kind, func(t *testing.T) {
			d := projectFunctionDesktop(t, makeProject())
			unchanged := desktopUISnapshot(t, d)
			var err error
			switch kind {
			case "level":
				err = d.handle(desktopInput{Type: "levelDelete", LevelID: "b"})
			case "function":
				err = d.handle(desktopInput{Type: "logicSet", LevelID: "a", BaseProjectRevision: d.projectRevision, Logic: cloneLogic(d.project.Levels[0].Scene.Logic), ProjectFunctions: json.RawMessage(`[]`)})
			default:
				updated := mustProjectView(t, d.project, "a")
				if kind == "signal" {
					updated.Logic.Signals = []LogicSignal{}
				} else {
					updated.Logic.Variables = updated.Logic.Variables[1:]
				}
				err = d.change(gameUITestJSON(t, updated), "삭제", "plan")
			}
			if err == nil || !strings.Contains(err.Error(), "게임 UI") {
				t.Fatal("UI-only dependency deletion did not fail at UI boundary", err)
			}
			unchanged()
		})
	}
	d := projectFunctionDesktop(t, makeProject())
	before := gameUITestJSON(t, d.project.UI)
	updated := mustProjectView(t, d.project, "a")
	updated.Name = "새 장면 이름"
	if err := d.change(gameUITestJSON(t, updated), "장면 변경", "plan"); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, gameUITestJSON(t, d.project.UI)) {
		t.Fatal("ordinary/AI scene path dropped onClick")
	}
	d.app.game = &d.project
	unchanged := desktopUISnapshot(t, d)
	op := uiAuthoringOp(d, "gameUIScreenSet")
	op.Mode = "replace"
	op.UIScreen = &d.project.UI.Screens[0]
	op.UIVersion = gameUITestPointer(2)
	if _, err := uiAuthoringPacket(t, d, op); err == nil {
		t.Fatal("read-only player accepted UI2 authoring")
	}
	unchanged()
}

func TestGameUIActionsScreenSaveExplicitPromotionReceiptsUndoAndReopen(t *testing.T) {
	d, _ := desktopUIFixture(t, true)
	before := bytes.Clone(d.document)
	screen := cloneGameUI(d.project.UI).Screens[0]
	uiActionButton(t, &screen).OnClick = &GameUIOnClick{Kind: "intent", Intent: "newGame"}
	op := uiAuthoringOp(d, "gameUIScreenSet")
	op.Mode = "replace"
	op.UIScreen = &screen
	unchanged := desktopUISnapshot(t, d)
	if _, err := uiAuthoringPacket(t, d, op); err == nil {
		t.Fatal("implicit UI1 promotion accepted")
	}
	unchanged()
	op.UIVersion = gameUITestPointer(2)
	packet, err := uiAuthoringPacket(t, d, op)
	if err != nil {
		t.Fatal(err)
	}
	assertUIReceipt(t, packet, d, op)
	if d.project.Version != 13 || d.project.UI.Version != 2 {
		t.Fatal("wrong version promotion")
	}
	committed := bytes.Clone(d.document)
	uiActionButton(t, &screen).OnClick.Intent = "restart"
	if !bytes.Equal(committed, d.document) || uiActionButton(t, &d.project.UI.Screens[0]).OnClick.Intent != "newGame" {
		t.Fatal("caller alias")
	}
	loaded, err := d.app.readProject()
	if err != nil || loaded.Game == nil || !reflect.DeepEqual(loaded.Game.UI, d.project.UI) {
		t.Fatal("saved UI2 reopen", err)
	}
	op.UIVersion = nil
	op.UIScreen = &d.project.UI.Screens[0]
	op.BaseProjectRevision = d.projectRevision
	unchanged = desktopUISnapshot(t, d)
	packet, err = uiAuthoringPacket(t, d, op)
	if err != nil {
		t.Fatal(err)
	}
	assertUIReceipt(t, packet, d, op)
	unchanged()
	if err := d.handle(desktopInput{Type: "undo"}); err != nil || !bytes.Equal(before, d.document) || d.project.UI.Version != 1 {
		t.Fatal("UI2 undo", err)
	}
	if err := d.handle(desktopInput{Type: "redo"}); err != nil || !bytes.Equal(committed, d.document) {
		t.Fatal("UI2 redo", err)
	}
	op.BaseProjectRevision = d.projectRevision
	op.UIVersion = gameUITestPointer(1)
	unchanged = desktopUISnapshot(t, d)
	if _, err := uiAuthoringPacket(t, d, op); err == nil {
		t.Fatal("explicit downgrade accepted")
	}
	unchanged()
	if d.project.checkGameUIRuntime() == nil {
		t.Fatal("authoring support lifted playable guard")
	}
}

func TestGameUIActionsPacketsExplicitVersionAndProjectionOmission(t *testing.T) {
	p := uiActionProject(t, LogicAction{Type: "message", Text: json.RawMessage(`"not executed"`)})
	for _, kind := range []string{"gameUIScreenSet", "gameUIPreview"} {
		packet := fields{"type": kind, "ipc": fields{"session": "s", "seq": 1}, "baseProjectRevision": "rev", "uiRequestId": "request", "screen": p.UI.Screens[0], "uiVersion": 2}
		if kind == "gameUIScreenSet" {
			packet["mode"] = "replace"
		} else {
			packet["draftRevision"] = "draft"
			packet["screenId"] = "title"
			packet["width"] = 1280
			packet["height"] = 720
			packet["variables"] = fields{}
		}
		if err := validateGameUICommandPacket(gameUITestJSON(t, packet), kind); err != nil {
			t.Fatal("explicit version packet", kind, err)
		}
		for _, bad := range []any{nil, 1, 7, "2", 2.5} {
			packet["uiVersion"] = bad
			if validateGameUICommandPacket(gameUITestJSON(t, packet), kind) == nil {
				t.Fatal("invalid explicit version", kind, bad)
			}
		}
		packet["uiVersion"] = 3
		if kind == "gameUIScreenSet" {
			packet["mode"] = "replace"
		}
		if err := validateGameUICommandPacket(gameUITestJSON(t, packet), kind); err != nil {
			t.Fatal("UI3 packet", kind, err)
		}
		packet["uiVersion"] = 6
		if err := validateGameUICommandPacket(gameUITestJSON(t, packet), kind); err != nil {
			t.Fatal("UI6 packet", kind, err)
		}
		packet["uiVersion"] = 2
		if kind == "gameUIPreview" {
			delete(packet, "screen")
			delete(packet, "draftRevision")
			if validateGameUICommandPacket(gameUITestJSON(t, packet), kind) == nil {
				t.Fatal("saved preview version mutator accepted")
			}
		}
	}
	a := &studio{jobSlots: make(chan struct{}, 1)}
	t.Cleanup(a.closeJobs)
	before := gameUITestJSON(t, p)
	projection, err := a.projectGameUI(t.Context(), p, "title", 1280, 720, nil)
	if err != nil {
		t.Fatal("UI2 real isolated projection", err)
	}
	for _, node := range projection.Nodes {
		if bytes.Contains(node, []byte(`"onClick"`)) {
			t.Fatal("behavior leaked into projected node")
		}
	}
	if !bytes.Equal(before, gameUITestJSON(t, p)) {
		t.Fatal("projection executed or mutated actions")
	}
}

func TestGameUIActionsDraftPreviewExplicitVersionPreservesSavedProject(t *testing.T) {
	d, buffer := desktopUIPreviewFixture(t)
	unchanged := desktopUISnapshot(t, d)
	screen := cloneGameUI(d.project.UI).Screens[0]
	uiActionButton(t, &screen).OnClick = &GameUIOnClick{Kind: "intent", Intent: "newGame"}
	op := desktopUIPreviewRequest(d, "ui2_draft")
	op.ScreenID = screen.ID
	op.UIScreen = &screen
	op.UIDraftRevision = "draft_2"
	op.UIVersion = gameUITestPointer(2)
	if err := d.handle(op); err != nil {
		t.Fatal(err)
	}
	result := waitDesktopUIPreview(t, d)
	if result.uiPreview.err != nil {
		t.Fatal("explicit UI2 draft preview", result.uiPreview.err)
	}
	d.finish(result)
	if err := d.wire.finish(time.Second); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buffer.String(), `"draftRevision":"draft_2"`) {
		t.Fatal("draft receipt missing")
	}
	unchanged()
}
