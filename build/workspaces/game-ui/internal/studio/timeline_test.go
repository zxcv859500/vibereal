package studioapp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/dop251/goja"
)

func timelineScene(t *testing.T) Scene {
	t.Helper()
	s := behaviorScene(t)
	s.Version, s.Logic.Version = 10, 6
	s.Logic.Signals = []LogicSignal{}
	s.Logic.Functions = []LogicFunction{{ID: "motion", Name: "문 동작", Parameters: []LogicParameter{{ID: "door", Name: "문", Type: "actor", Requires: []string{"tween"}}}, Locals: []LogicLocal{}, ReturnType: "void", Actions: []LogicAction{
		{Type: "tweenRotate", Target: json.RawMessage(`{"kind":"parameter","parameter":"door"}`), Value: json.RawMessage(`[0,90,0]`), Seconds: json.RawMessage(`1`), Easing: "easeInOut"},
		{Type: "wait", Seconds: json.RawMessage(`3`)}, {Type: "return"},
	}}}
	s.Logic.Rules = []LogicRule{{ID: "start", Name: "시작", Event: LogicEvent{Type: "start"}, Conditions: []LogicCondition{}, Actions: []LogicAction{
		{Type: "startTask", Name: " door motion ", Target: json.RawMessage(`"door"`), Function: "motion", Arguments: []LogicArgument{{Parameter: "door", Value: json.RawMessage(`{"kind":"actor","actor":"door"}`)}}},
	}}}
	if err := s.validate(); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestTimelineStrictWireFields(t *testing.T) {
	for _, raw := range []string{
		`{"type":"wait","seconds":0}`,
		`{"type":"startTask","name":"작업","target":"door","function":"f","arguments":[]}`,
		`{"type":"cancelTask","name":"작업","target":{"kind":"actor","actor":"door"}}`,
		`{"type":"tweenMove","target":"door","value":[1,0,2],"seconds":600,"easing":"linear"}`,
		`{"type":"tweenRotate","target":"door","value":[0,90,0],"seconds":{"kind":"literal","value":1},"easing":"easeOut"}`,
	} {
		var action LogicAction
		if err := json.Unmarshal([]byte(raw), &action); err != nil {
			t.Fatal(raw, err)
		}
		encoded, err := json.Marshal(action)
		if err != nil || json.Unmarshal(encoded, &LogicAction{}) != nil {
			t.Fatal("required fields lost on save", raw, string(encoded), err)
		}
		var fields map[string]json.RawMessage
		_ = json.Unmarshal([]byte(raw), &fields)
		for key := range fields {
			for _, null := range []bool{false, true} {
				copy := map[string]json.RawMessage{}
				for k, v := range fields {
					copy[k] = v
				}
				if null {
					copy[key] = json.RawMessage(`null`)
				} else {
					delete(copy, key)
				}
				bad, _ := json.Marshal(copy)
				if json.Unmarshal(bad, &LogicAction{}) == nil {
					t.Fatalf("accepted absent/null %s: %s", key, bad)
				}
			}
		}
		for _, prefix := range []string{`"extra":true,`, `"type":"wait",`, `"result":"level:x",`, `"scope":"level",`} {
			if json.Unmarshal([]byte("{"+prefix+raw[1:]), &LogicAction{}) == nil {
				t.Fatal("accepted unknown/duplicate fields", prefix, raw)
			}
		}
	}
	var task LogicAction
	if err := json.Unmarshal([]byte(`{"type":"startTask","name":"작업","target":"door","scope":"project","function":"f","arguments":[]}`), &task); err != nil {
		t.Fatal(err)
	}
	for _, seconds := range []string{`true`, `"1"`, `[]`, `{}`, `-1`, `601`, `1e100`} {
		s := timelineScene(t)
		s.Logic.Rules[0].Actions = []LogicAction{{Type: "wait", Seconds: json.RawMessage(seconds)}}
		if s.validate() == nil {
			t.Fatal("invalid time", seconds)
		}
	}
}

func TestTimelineValidationVersionsTargetsAndReturnPaths(t *testing.T) {
	cases := map[string]func(*Scene){
		"old action": func(s *Scene) { s.Logic.Version = 5 },
		"old requirement": func(s *Scene) {
			s.Logic.Version = 5
			s.Logic.Rules = []LogicRule{}
			s.Logic.Functions[0].Actions = []LogicAction{{Type: "return"}}
		},
		"missing parameter capability": func(s *Scene) { s.Logic.Functions[0].Parameters[0].Requires = nil },
		"duplicate capability":         func(s *Scene) { s.Logic.Functions[0].Parameters[0].Requires = []string{"tween", "tween"} },
		"unknown capability":           func(s *Scene) { s.Logic.Functions[0].Parameters[0].Requires = []string{"timeline"} },
		"dynamic caller":               func(s *Scene) { s.Objects[2].Components.Collider.Kind = "dynamic" },
		"controller caller": func(s *Scene) {
			s.Logic.Rules[0].Actions[0].Arguments[0].Value = json.RawMessage(`{"kind":"actor","actor":"player"}`)
		},
		"empty name":       func(s *Scene) { s.Logic.Rules[0].Actions[0].Name = "\u2003\u3000" },
		"long name":        func(s *Scene) { s.Logic.Rules[0].Actions[0].Name = strings.Repeat("문", 81) },
		"missing owner":    func(s *Scene) { s.Logic.Rules[0].Actions[0].Target = json.RawMessage(`"missing"`) },
		"wrong owner type": func(s *Scene) { s.Logic.Rules[0].Actions[0].Target = json.RawMessage(`true`) },
		"task result":      func(s *Scene) { s.Logic.Rules[0].Actions[0].Result = "entity:door:state" },
		"typed task": func(s *Scene) {
			f := &s.Logic.Functions[0]
			f.ReturnType = "number"
			f.Actions[2].Value = json.RawMessage(`9`)
		},
		"task argument missing": func(s *Scene) { s.Logic.Rules[0].Actions[0].Arguments = []LogicArgument{} },
		"bad easing":            func(s *Scene) { s.Logic.Functions[0].Actions[0].Easing = "spring" },
		"root Y range": func(s *Scene) {
			s.Logic.Rules[0].Actions = []LogicAction{{Type: "tweenMove", Target: json.RawMessage(`"door"`), Value: json.RawMessage(`[0,-1,0]`), Seconds: json.RawMessage(`1`), Easing: "linear"}}
		},
		"rotation range": func(s *Scene) { s.Logic.Functions[0].Actions[0].Value = json.RawMessage(`[0,361,0]`) },
		"time range": func(s *Scene) {
			s.Logic.Functions[0].Actions[0].Seconds = json.RawMessage(`{"kind":"literal","value":601}`)
		},
		"transitive capability": func(s *Scene) {
			f := cloneFunctions(s.Logic.Functions)[0]
			f.ID = "relay"
			f.Parameters[0].Requires = nil
			f.Actions = []LogicAction{{Type: "call", Function: "motion", Arguments: []LogicArgument{{Parameter: "door", Value: json.RawMessage(`{"kind":"parameter","parameter":"door"}`)}}}}
			s.Logic.Functions = append(s.Logic.Functions, f)
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			s := timelineScene(t)
			mutate(&s)
			if err := s.validate(); err == nil {
				t.Fatal("invalid timeline accepted")
			}
		})
	}
	// Waiting does not change a function's return type or satisfy a missing return.
	s := timelineScene(t)
	s.Logic.Rules = []LogicRule{}
	f := &s.Logic.Functions[0]
	f.ReturnType = "number"
	f.Actions = []LogicAction{{Type: "wait", Seconds: json.RawMessage(`0`)}, {Type: "return", Value: json.RawMessage(`9`)}}
	if err := s.validate(); err != nil {
		t.Fatal("typed waiting function", err)
	}
	f.Actions = f.Actions[:1]
	if s.validate() == nil {
		t.Fatal("wait treated as return")
	}
	for _, seconds := range []string{`0`, `600`, `{"kind":"literal","value":600}`, `{"kind":"operation","op":"add","args":[1,2]}`} {
		s := timelineScene(t)
		s.Logic.Rules[0].Actions = []LogicAction{{Type: "wait", Seconds: json.RawMessage(seconds)}, {Type: "cancelTask", Name: strings.Repeat("문", 80), Target: json.RawMessage(`"door"`)}}
		if err := s.validate(); err != nil {
			t.Fatal("valid boundary/missing task cancellation", seconds, err)
		}
	}
}

func TestTimelineGoAndRuntimeCapabilityContract(t *testing.T) {
	vm := goja.New()
	raw, err := os.ReadFile("../../web/scene/components.js")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = vm.RunString(string(raw)); err != nil {
		t.Fatal(err)
	}
	profileJSON, err := vm.RunString("JSON.stringify(VibeComponents.actorProfiles)")
	if err != nil {
		t.Fatal("runtime actor profiles:", err)
	}
	var runtimeProfiles []actorProfile
	if err := json.Unmarshal([]byte(profileJSON.String()), &runtimeProfiles); err != nil || !reflect.DeepEqual(runtimeProfiles, actorProfiles) {
		t.Fatalf("Go/runtime actor profile mismatch: Go=%+v JS=%+v err=%v", actorProfiles, runtimeProfiles, err)
	}
	modePresetJSON, err := vm.RunString("JSON.stringify(VibeComponents.builtinModePresets)")
	if err != nil {
		t.Fatal("runtime mode presets:", err)
	}
	var runtimeModePresets []BuiltinModePreset
	if err := json.Unmarshal([]byte(modePresetJSON.String()), &runtimeModePresets); err != nil || !reflect.DeepEqual(runtimeModePresets, builtinModePresets) {
		t.Fatalf("Go/runtime mode preset mismatch: Go=%+v JS=%+v err=%v", builtinModePresets, runtimeModePresets, err)
	}
	for _, kind := range objectTypes {
		for _, body := range []string{"absent", "static", "dynamic"} {
			for _, collider := range []string{"absent", "static", "dynamic", "kinematic"} {
				for _, controller := range []bool{false, true} {
					o := Object{ID: "test", Type: kind, Components: &Components{}}
					if body != "absent" {
						o.Body = &RigidBody{Kind: body}
					}
					if collider != "absent" {
						o.Components.Collider = &ColliderComponent{Kind: collider}
					}
					if controller {
						o.Components.Controller = &ControllerComponent{}
					}
					raw, _ := json.Marshal(o)
					v, err := vm.RunString("VibeComponents.canTween(" + string(raw) + ")")
					profile, ok := actorProfileFor(kind)
					if !ok {
						t.Fatal("missing actor profile:", kind)
					}
					want := profile.CanTween && !controller && body != "dynamic" && collider != "dynamic"
					if err != nil || v.ToBoolean() != want || o.tweenable() != want {
						t.Fatal(kind, body, collider, controller, want, v, err)
					}
					value, err := vm.RunString("JSON.stringify(Array.from(VibeComponents.capabilities(" + string(raw) + ")).sort())")
					if err != nil {
						t.Fatal("runtime actor capabilities:", kind, body, collider, controller, err)
					}
					var got []string
					if err := json.Unmarshal([]byte(value.String()), &got); err != nil {
						t.Fatal("decode runtime actor capabilities:", err)
					}
					wantCapabilities := make([]string, 0, len(objectActorType(o).Capabilities))
					for name, available := range objectActorType(o).Capabilities {
						if available {
							wantCapabilities = append(wantCapabilities, name)
						}
					}
					slices.Sort(wantCapabilities)
					if !reflect.DeepEqual(got, wantCapabilities) {
						t.Fatalf("Go/runtime actor capabilities differ for type=%s body=%s collider=%s controller=%v: Go=%v JS=%v", kind, body, collider, controller, wantCapabilities, got)
					}
				}
			}
		}
	}
	if len(actorProperties) != 58 || len(actorRequirements) != 6 {
		t.Fatal("registry changed")
	}
	for _, p := range actorProperties {
		if p.ID == "has.tween" {
			t.Fatal("capability became property")
		}
	}
	if parameterActorType(LogicParameter{Type: "actor", Requires: []string{"tween"}}).Capabilities["body"] {
		t.Fatal("tween implied body")
	}
	// JS trim and Foundation whitespace sets differ from Go's Unicode White_Space.
	// The persisted task key must have one name contract on every platform.
	_ = vm.Set("utf8Size", func(value string) int { return len(value) })
	if _, err := vm.RunString(`globalThis.TextEncoder=class { encode(value){return {length:utf8Size(value)};} };`); err != nil {
		t.Fatal(err)
	}
	for name, valid := range map[string]bool{"\u0085": false, "\u2003\u3000": false, "\ufeff": true, "\u200b": true, " x ": true, strings.Repeat("문", 80): true, strings.Repeat("문", 81): false} {
		s := timelineScene(t)
		s.Logic.Rules[0].Actions[0].Name = name
		logic, _ := json.Marshal(s.Logic)
		objects, _ := json.Marshal(s.Objects)
		_, jsErr := vm.RunString("VibeComponents.logic(" + string(logic) + "," + string(objects) + ")")
		if (s.validate() == nil) != valid || (jsErr == nil) != valid {
			t.Fatalf("task name %q: want %v Go=%v JS=%v", name, valid, s.validate(), jsErr)
		}
	}
}

func timelineLibrary(p GameProject) []LogicFunction {
	lib := cloneFunctions(p.ProjectFunctions)
	lib[0].Parameters[0].Requires = []string{"tween"}
	lib[0].Actions = append([]LogicAction{{Type: "wait", Seconds: json.RawMessage(`0.1`)}, {Type: "tweenRotate", Target: json.RawMessage(`{"kind":"parameter","parameter":"door"}`), Value: json.RawMessage(`[0,90,0]`), Seconds: json.RawMessage(`1`), Easing: "linear"}}, lib[0].Actions...)
	return lib
}

func TestTimelinePersistencePromotionAtomicityAndUsage(t *testing.T) {
	p := sharedFunctionProject(t)
	p.ProjectFunctions = timelineLibrary(p)
	if p.validate() == nil {
		t.Fatal("shared timeline accepted before project10")
	}
	p.promoteVersion()
	if p.Version != 10 || p.Levels[0].Scene.Version != 8 || p.Levels[0].Scene.Logic.Version != 4 {
		t.Fatal("caller version promoted")
	}
	raw, _ := p.portable()
	loaded, err := parseProject(raw)
	if err != nil || !reflect.DeepEqual(p, loaded) {
		t.Fatal("roundtrip", err)
	}
	if _, err := parseProject(bytes.Replace(raw, []byte(`"version":10`), []byte(`"version":9`), 1)); err == nil {
		t.Fatal("persisted low version silently promoted")
	}
	copy := p.editable()
	copy.ProjectFunctions[0].Actions[0].Seconds[0] = '9'
	after, _ := p.portable()
	if !bytes.Equal(raw, after) {
		t.Fatal("seconds aliasing original")
	}
	loaded.ProjectFunctions = []LogicFunction{}
	for i := range loaded.Levels {
		loaded.Levels[i].Scene.Logic.Rules = []LogicRule{}
	}
	loaded.promoteVersion()
	if loaded.Version != 10 {
		t.Fatal("downgraded")
	}
	for _, legacy := range []GameProject{singleLevel(behaviorScene(t)), singleLevel(expressionScene(t)), singleLevel(functionScene(t)), sharedFunctionProject(t), singleLevel(propertyScene(t))} {
		before, _ := legacy.portable()
		legacy.promoteVersion()
		after, _ := legacy.portable()
		if !bytes.Equal(before, after) {
			t.Fatal("old project unnecessarily promoted")
		}
	}
	d := projectFunctionDesktop(t, sharedFunctionProject(t))
	original := bytes.Clone(d.document)
	lib := timelineLibrary(d.project)
	encoded, _ := json.Marshal(lib)
	op := desktopInput{Type: "logicSet", Logic: cloneLogic(d.project.Levels[0].Scene.Logic), ProjectFunctions: encoded, LevelID: d.project.ActiveLevelID, BaseProjectRevision: d.projectRevision}
	if err := d.editObject(op); err != nil {
		t.Fatal("shared timeline apply", err)
	}
	committed := bytes.Clone(d.document)
	file := filepath.Join(d.app.dir, "project.json")
	saved, _ := os.ReadFile(file)
	state, err := d.app.readProject()
	if err != nil || state.Game.Version != 10 {
		t.Fatal("autosave10", err)
	}
	next := d.project.editable()
	next.Levels[1].Scene.Objects[2].Components.Collider.Kind = "dynamic"
	if err := d.commit(next, "invalid other-level target", "test"); err == nil || !strings.Contains(err.Error(), "다른 레벨") {
		t.Fatal("cross-level validation", err)
	}
	savedAfter, _ := os.ReadFile(file)
	if !bytes.Equal(saved, savedAfter) || !bytes.Equal(d.document, committed) || len(d.undo) != 1 {
		t.Fatal("failed edit mutated saved project")
	}
	if err := d.change(d.undo[0], "undo", "undo"); err != nil || !bytes.Equal(d.document, original) {
		t.Fatal("undo", err)
	}
	if err := d.change(d.redo[0], "redo", "redo"); err != nil || !bytes.Equal(d.document, committed) {
		t.Fatal("redo", err)
	}

	p = singleLevel(timelineScene(t))
	p.ProjectFunctions = cloneFunctions(p.Levels[0].Scene.Logic.Functions)
	p.Levels[0].Scene.Logic.Rules[0].Actions[0].Scope = "project"
	f := cloneFunctions(p.ProjectFunctions)[0]
	f.ID = "relay"
	f.Actions = []LogicAction{{Type: "startTask", Scope: "project", Function: "motion", Name: "nested", Target: json.RawMessage(`{"kind":"parameter","parameter":"door"}`), Arguments: []LogicArgument{{Parameter: "door", Value: json.RawMessage(`{"kind":"parameter","parameter":"door"}`)}}}}
	p.ProjectFunctions = append(p.ProjectFunctions, f)
	p.Levels[0].Scene.Logic.Rules[0].Actions[0].Function = "relay"
	if err := p.validate(); err != nil {
		t.Fatal(err)
	}
	usage := mustProjectFunctionUsage(t, p)
	if len(usage[0].References) != 1 || usage[0].References[0].Scope != "project" || len(usage[0].Levels) != 1 || len(usage[1].Levels) != 1 {
		t.Fatal("task usage/transitive levels omitted", usage)
	}
}

func TestTimelineSchemasAndMockProviderUpgrade(t *testing.T) {
	for version := 1; version <= 6; version++ {
		raw, _ := json.Marshal(behaviorSchema(version))
		for _, kind := range []string{"wait", "startTask", "cancelTask", "tweenMove", "tweenRotate"} {
			if bytes.Contains(raw, []byte(`"`+kind+`"`)) != (version == 6) {
				t.Fatal("versioned action schema", version, kind)
			}
		}
		definition, _ := json.Marshal(functionDefinitionSchema(version))
		if bytes.Contains(definition, []byte(`"tween"`)) != (version == 6) {
			t.Fatal("versioned capability schema", version)
		}
	}
	for _, variant := range functionActionVariants("startTask", 6) {
		props := variant["properties"].(schema)
		if props["result"] != nil {
			t.Fatal("task result schema")
		}
		for _, required := range []string{"name", "target", "function", "arguments"} {
			if props[required] == nil {
				t.Fatal("missing task schema", required)
			}
		}
	}
	for _, provider := range []string{"openai", "ollama"} {
		t.Run(provider, func(t *testing.T) {
			p := sharedFunctionProject(t)
			library := timelineLibrary(p)
			valid := projectFunctionAIPatch(t, p.Levels[0].Scene.Logic, library)
			invalid := strings.Replace(valid, `"easing":"linear"`, `"easing":"spring"`, 1)
			calls := 0
			remote := &remoteAI{client: &http.Client{Transport: expressionTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.URL.Host != "fixture.invalid" || r.Header.Get("Authorization") != "" {
					t.Fatal("unexpected request/credentials")
				}
				var request map[string]any
				if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
					t.Fatal(err)
				}
				var format map[string]any
				if provider == "openai" {
					format = request["text"].(map[string]any)["format"].(map[string]any)["schema"].(map[string]any)
				} else {
					format = request["format"].(map[string]any)
				}
				defs := format["$defs"].(map[string]any)
				if defs["action6"] == nil {
					t.Fatal("missing action6")
				}
				for _, id := range []string{"action3", "action4", "action5"} {
					raw, _ := json.Marshal(defs[id])
					if bytes.Contains(raw, []byte(`"wait"`)) {
						t.Fatal("legacy action expanded", id)
					}
				}
				body, _ := json.Marshal(request)
				if !bytes.Contains(body, []byte("startTask")) || !bytes.Contains(body, []byte("0~600")) {
					t.Fatal("timeline instruction missing")
				}
				response := valid
				if provider == "ollama" && calls == 1 {
					response = invalid
				}
				return projectFunctionAIResponse(t, provider, response), nil
			})}}
			plan, err := remote.plan(context.Background(), Settings{Provider: provider, Model: "fixture", Endpoint: "https://fixture.invalid"}, "", PlanRequest{Prompt: "공용 문 동작은 기다렸다가 회전하도록 바꿔줘", Scene: mustProjectView(t, p, p.ActiveLevelID), ProjectFunctions: p.ProjectFunctions, ProjectFunctionUsage: mustProjectFunctionUsage(t, p), Project: &p})
			wantCalls := 1
			if provider == "ollama" {
				wantCalls = 2
			}
			if err != nil || calls != wantCalls || plan.ProjectFunctions == nil {
				t.Fatal("validated retry", calls, err)
			}
			d := projectFunctionDesktop(t, p)
			d.finish(taskResult{kind: "plan", version: d.version, raw: projectFunctionAIJSON(t, plan.Scene), projectFunctions: plan.ProjectFunctions, message: plan.Summary})
			if d.project.Version != 10 || d.project.Levels[0].Scene.Version != 8 || d.project.Levels[0].Scene.Logic.Version != 4 || len(d.undo) != 1 {
				t.Fatal("AI atomic shared-only upgrade")
			}
		})
	}
}

func TestTimelineExampleRoundTrip(t *testing.T) {
	raw, err := os.ReadFile("../../examples/Timeline-Lab.vibereal.json")
	if err != nil {
		t.Fatal(err)
	}
	p, err := parseProject(raw)
	if err != nil {
		t.Fatal(err)
	}
	if p.Version != 10 || p.level("lab").Scene.Logic.Version != 6 || p.level("report").Scene.Logic.Version != 4 {
		t.Fatal("example versions")
	}
	canonical, err := p.portable()
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := parseProject(canonical)
	if err != nil {
		t.Fatal(err)
	}
	again, _ := loaded.portable()
	if !bytes.Equal(canonical, again) {
		t.Fatal("canonical save changed")
	}
	for _, kind := range []string{"wait", "startTask", "cancelTask", "tweenRotate"} {
		if !bytes.Contains(raw, []byte(fmt.Sprintf(`"type": "%s"`, kind))) {
			t.Fatal("example missing", kind)
		}
	}
}
