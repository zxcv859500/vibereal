package studioapp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func functionScene(t *testing.T) Scene {
	t.Helper()
	s := behaviorScene(t)
	s.Version = 7
	raw := `{"version":3,"signals":[],"variables":[{"id":"result","name":"결과","scope":"level","type":"number","initial":0}],"functions":[{"id":"open","name":"문 열기","parameters":[{"id":"door","name":"문","type":"actor","requiresCollision":true},{"id":"angle","name":"각도","type":"number"},{"id":"label","name":"표시","type":"string"}],"locals":[{"id":"angle","name":"지역 각도","type":"number","initial":0}],"returnType":"number","actions":[{"type":"set","variable":"local:angle","value":{"kind":"operation","op":"multiply","args":[{"kind":"parameter","parameter":"angle"},2]}},{"type":"collision","target":{"kind":"parameter","parameter":"door"},"enabled":false},{"type":"rotate","target":{"kind":"parameter","parameter":"door"},"value":[0,{"kind":"variable","variable":"local:angle"},0]},{"type":"message","text":{"kind":"operation","op":"concat","args":[{"kind":"parameter","parameter":"label"}," 열림"]}},{"type":"if","condition":{"kind":"operation","op":"gt","args":[{"kind":"parameter","parameter":"angle"},0]},"then":[{"type":"return","value":{"kind":"variable","variable":"local:angle"}}],"else":[{"type":"return","value":0}]}]}],"rules":[{"id":"start","name":"시작","event":{"type":"start"},"conditions":[],"once":false,"actions":[{"type":"call","function":"open","arguments":[{"parameter":"door","value":{"kind":"actor","actor":"door"}},{"parameter":"angle","value":45},{"parameter":"label","value":"문"}],"result":"level:result"}]}]}`
	if err := json.Unmarshal([]byte(raw), &s.Logic); err != nil {
		t.Fatal(err)
	}
	if err := s.validate(); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestFunctionsProjectRoundTripAndLegacyPreservation(t *testing.T) {
	s := functionScene(t)
	s.Version = 6
	p := singleLevel(s)
	p.promoteVersion()
	if p.Version != 7 || p.Levels[0].Scene.Version != 7 {
		t.Fatal("function data did not promote")
	}
	raw, err := p.portable()
	if err != nil {
		t.Fatal(err)
	}
	restored, err := parseProject(raw)
	if err != nil || !reflect.DeepEqual(p, restored) {
		t.Fatal("function roundtrip", err)
	}
	restored.Levels[0].Scene.Logic = behaviorScene(t).Logic
	restored.promoteVersion()
	if restored.Version != 7 || restored.Levels[0].Scene.Version != 7 {
		t.Fatal("format downgraded")
	}
	for _, scene := range []Scene{behaviorScene(t), expressionScene(t)} {
		before, _ := json.Marshal(scene)
		scene.promoteVersion()
		after, _ := json.Marshal(scene)
		if string(before) != string(after) || strings.Contains(string(after), `"functions"`) {
			t.Fatal("legacy changed")
		}
	}
	p.Levels[0].Scene.Logic.Functions = []LogicFunction{}
	p.Levels[0].Scene.Logic.Rules[0].Actions = []LogicAction{{Type: "if", Condition: json.RawMessage(`true`), Then: []LogicAction{}, Else: []LogicAction{}}}
	raw, err = p.portable()
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{`"functions":[]`, `"then":[]`, `"else":[]`} {
		if !strings.Contains(string(raw), text) {
			t.Fatal("required empty array omitted", text)
		}
	}
	if _, err := parseProject(raw); err != nil {
		t.Fatal(err)
	}
	if _, err := parseProject([]byte(strings.Replace(string(raw), `"version":7`, `"version":8`, 1))); err == nil {
		t.Fatal("future format accepted")
	}
}

func TestFunctionsTypedArgumentsControlFlowAndReferences(t *testing.T) {
	cases := map[string]func(*Scene){
		"function missing":    func(s *Scene) { s.Logic.Rules[0].Actions[0].Function = "missing" },
		"argument missing":    func(s *Scene) { s.Logic.Rules[0].Actions[0].Arguments = s.Logic.Rules[0].Actions[0].Arguments[:2] },
		"argument duplicate":  func(s *Scene) { s.Logic.Rules[0].Actions[0].Arguments[1].Parameter = "door" },
		"argument unknown":    func(s *Scene) { s.Logic.Rules[0].Actions[0].Arguments[1].Parameter = "other" },
		"actor is not string": func(s *Scene) { s.Logic.Rules[0].Actions[0].Arguments[0].Value = json.RawMessage(`"door"`) },
		"actor missing": func(s *Scene) {
			s.Logic.Rules[0].Actions[0].Arguments[0].Value = json.RawMessage(`{"kind":"actor","actor":"missing"}`)
		},
		"collision capability": func(s *Scene) {
			s.Logic.Rules[0].Actions[0].Arguments[0].Value = json.RawMessage(`{"kind":"actor","actor":"key"}`)
		},
		"parameter collision constraint": func(s *Scene) { s.Logic.Functions[0].Parameters[0].RequiresCollision = nil },
		"scalar collision constraint":    func(s *Scene) { b := true; s.Logic.Functions[0].Parameters[1].RequiresCollision = &b },
		"argument type":                  func(s *Scene) { s.Logic.Rules[0].Actions[0].Arguments[1].Value = json.RawMessage(`true`) },
		"result type": func(s *Scene) {
			s.Logic.Variables[0].Type = "boolean"
			s.Logic.Variables[0].Initial = json.RawMessage(`false`)
		},
		"result missing variable": func(s *Scene) { s.Logic.Rules[0].Actions[0].Result = "level:missing" },
		"return missing branch":   func(s *Scene) { s.Logic.Functions[0].Actions[4].Else = []LogicAction{} },
		"return wrong type":       func(s *Scene) { s.Logic.Functions[0].Actions[4].Then[0].Value = json.RawMessage(`false`) },
		"return missing value":    func(s *Scene) { s.Logic.Functions[0].Actions[4].Then[0].Value = nil },
		"return outside function": func(s *Scene) { s.Logic.Rules[0].Actions = []LogicAction{{Type: "return"}} },
		"event in function": func(s *Scene) {
			s.Logic.Functions[0].Actions[0].Value = json.RawMessage(`{"kind":"event","field":"type"}`)
		},
		"parameter outside function": func(s *Scene) {
			s.Logic.Rules[0].Actions[0].Arguments[1].Value = json.RawMessage(`{"kind":"parameter","parameter":"angle"}`)
		},
		"local outside function": func(s *Scene) { s.Logic.Rules[0].Actions[0].Result = "local:angle" },
		"local initializer AST": func(s *Scene) {
			s.Logic.Functions[0].Locals[0].Initial = json.RawMessage(`{"kind":"literal","value":0}`)
		},
		"unknown parameter": func(s *Scene) {
			s.Logic.Functions[0].Actions[1].Target = json.RawMessage(`{"kind":"parameter","parameter":"missing"}`)
		},
		"actor scalar operation": func(s *Scene) {
			s.Logic.Functions[0].Actions[4].Condition = json.RawMessage(`{"kind":"operation","op":"eq","args":[{"kind":"parameter","parameter":"door"},{"kind":"actor","actor":"door"}]}`)
		},
		"unknown dormant function reference": func(s *Scene) {
			f := s.Logic.Functions[0]
			f.ID = "unused"
			f.Actions = []LogicAction{{Type: "call", Function: "absent", Arguments: []LogicArgument{}}}
			s.Logic.Functions = append(s.Logic.Functions, f)
		},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			s := functionScene(t)
			change(&s)
			if err := s.validate(); err == nil {
				t.Fatal("invalid function accepted")
			}
		})
	}
	s := functionScene(t)
	s.Logic.Rules[0].Event = LogicEvent{Type: "contactBegin", Source: "door"}
	s.Logic.Rules[0].Actions[0].Arguments[0].Value = json.RawMessage(`{"kind":"event","field":"actor"}`)
	if err := s.validate(); err != nil {
		t.Fatal("typed event actor", err)
	}
	s.Logic.Rules[0].Actions[0].Arguments[0].Value = json.RawMessage(`{"kind":"event","field":"source"}`)
	if err := s.validate(); err == nil {
		t.Fatal("old source was changed from string to actor")
	}
	s = functionScene(t)
	args := s.Logic.Rules[0].Actions[0].Arguments
	args[0], args[2] = args[2], args[0]
	if err := s.validate(); err != nil {
		t.Fatal("ID-bound argument reorder", err)
	}
}

func TestFunctionsDynamicSlotsAndTextCompatibility(t *testing.T) {
	for version := 1; version <= 3; version++ {
		s := behaviorScene(t)
		s.Logic.Version = version
		if version >= 2 {
			s.Logic.Signals = []LogicSignal{}
		}
		if version == 3 {
			s.Logic.Functions = []LogicFunction{}
		}
		s.promoteVersion()
		for _, length := range []int{160, 161, 240, 241} {
			text, _ := json.Marshal(strings.Repeat("가", length))
			s.Logic.Rules[0].Actions = []LogicAction{{Type: "message", Text: text}}
			if err := s.validate(); (err == nil) != (length <= 240) {
				t.Fatal("direct text compatibility", version, length, err)
			}
		}
	}
	for _, test := range []struct {
		name, action string
		valid        bool
	}{
		{"enabled", `{"type":"visible","target":"door","enabled":{"kind":"operation","op":"not","args":[false]}}`, true},
		{"xyz", `{"type":"move","target":"door","value":[{"kind":"literal","value":1},2,3]}`, true},
		{"root y", `{"type":"move","target":"door","value":[1,{"kind":"literal","value":-1},3]}`, false},
		{"rotation", `{"type":"rotate","target":"door","value":[0,{"kind":"literal","value":361},0]}`, false},
		{"axis type", `{"type":"move","target":"door","value":[0,{"kind":"literal","value":false},0]}`, false},
		{"dynamic text", `{"type":"message","text":{"kind":"operation","op":"concat","args":["문"," 열림"]}}`, true},
		{"blank wrapped text", `{"type":"message","text":{"kind":"literal","value":" "}}`, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			s := functionScene(t)
			var a LogicAction
			if err := json.Unmarshal([]byte(test.action), &a); err != nil {
				t.Fatal(err)
			}
			s.Logic.Rules[0].Actions = []LogicAction{a}
			if err := s.validate(); (err == nil) != test.valid {
				t.Fatal(err)
			}
		})
	}
	s := functionScene(t)
	s.Logic.Rules[0].Actions = []LogicAction{{Type: "message", Text: json.RawMessage(`{"kind":"literal","value":"` + strings.Repeat("가", 161) + `"}`)}}
	if err := s.validate(); err == nil {
		t.Fatal("AST text exceeded scalar limit")
	}
}

func TestFunctionsStructuralBudgetsAndStrictWire(t *testing.T) {
	s := functionScene(t)
	s.Logic.Rules = []LogicRule{}
	f := LogicFunction{ID: "f", Name: "함수", Parameters: []LogicParameter{}, Locals: []LogicLocal{}, ReturnType: "void", Actions: []LogicAction{{Type: "return"}}}
	chain := func(depth int) []LogicAction {
		body := []LogicAction{{Type: "return"}}
		for i := 1; i < depth; i++ {
			body = []LogicAction{{Type: "if", Condition: json.RawMessage(`true`), Then: body, Else: []LogicAction{}}}
		}
		return body
	}
	for _, depth := range []int{8, 9} {
		f.Actions = chain(depth)
		s.Logic.Functions = []LogicFunction{f}
		if err := s.validate(); (err == nil) != (depth == 8) {
			t.Fatal("block depth", depth, err)
		}
		raw, _ := json.Marshal(s)
		_, err := parseProject(raw)
		if (err == nil) != (depth == 8) {
			t.Fatal("wire block depth", depth, err)
		}
	}
	returns := func(n int) []LogicAction {
		out := make([]LogicAction, n)
		for i := range out {
			out[i] = LogicAction{Type: "return"}
		}
		return out
	}
	f.Actions = []LogicAction{{Type: "if", Condition: json.RawMessage(`true`), Then: returns(32), Else: returns(32)}, {Type: "if", Condition: json.RawMessage(`false`), Then: returns(32), Else: returns(30)}}
	s.Logic.Functions = []LogicFunction{f}
	if err := s.validate(); err != nil {
		t.Fatal("128 action nodes", err)
	}
	s.Logic.Functions[0].Actions = append(s.Logic.Functions[0].Actions, LogicAction{Type: "return"})
	if err := s.validate(); err == nil {
		t.Fatal("129 action nodes accepted")
	}
	f.Actions = returns(1)
	s.Logic.Functions = []LogicFunction{}
	for i := 0; i < 32; i++ {
		f.ID = fmt.Sprint("f", i)
		s.Logic.Functions = append(s.Logic.Functions, f)
	}
	if err := s.validate(); err != nil {
		t.Fatal("32 functions", err)
	}
	f.ID = "extra"
	s.Logic.Functions = append(s.Logic.Functions, f)
	if err := s.validate(); err == nil {
		t.Fatal("33 functions accepted")
	}
	s = functionScene(t)
	raw, _ := json.Marshal(s)
	for _, bad := range []string{
		strings.Replace(string(raw), `"functions":[`, `"functions":null,"unused":[`, 1),
		strings.Replace(string(raw), `"requiresCollision":true`, `"requiresCollision":null`, 1),
		strings.Replace(string(raw), `"returnType":"number"`, `"returnType":"number","returnType":"void"`, 1),
		strings.Replace(string(raw), `"version":3`, `"version":2`, 1),
		strings.Replace(string(raw), `"result":"level:result"`, `"result":""`, 1),
	} {
		if _, err := parseProject([]byte(bad)); err == nil {
			t.Fatal("invalid strict wire accepted")
		}
	}
}

func TestFunctionsProviderSchemaAndValidatedRetry(t *testing.T) {
	for _, provider := range []string{"openai", "ollama"} {
		t.Run(provider, func(t *testing.T) {
			original := behaviorScene(t)
			before, _ := json.Marshal(original)
			logic, _ := json.Marshal(functionScene(t).Logic)
			valid := `{"summary":"함수를 연결했습니다.","logic":` + string(logic) + `}`
			calls := 0
			remote := &remoteAI{client: &http.Client{Transport: expressionTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				var input map[string]any
				if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
					return nil, err
				}
				var format map[string]any
				if provider == "openai" {
					format = input["text"].(map[string]any)["format"].(map[string]any)["schema"].(map[string]any)
				} else {
					format = input["format"].(map[string]any)
					if calls == 2 {
						messages := input["messages"].([]any)
						last := messages[len(messages)-1].(map[string]any)["content"].(string)
						if !strings.Contains(last, "absent") {
							return nil, fmt.Errorf("missing retry error")
						}
					}
				}
				defs := format["$defs"].(map[string]any)
				for _, key := range []string{"action3", "functionValue", "functionNode", "valueExpression"} {
					if defs[key] == nil {
						return nil, fmt.Errorf("missing schema %s", key)
					}
				}
				response := valid
				if provider == "ollama" && calls == 1 {
					response = strings.Replace(valid, `"function":"open"`, `"function":"absent"`, 1)
				}
				var body any
				if provider == "openai" {
					body = fields{"output": []any{fields{"content": []any{fields{"type": "output_text", "text": response}}}}}
				} else {
					body = fields{"message": fields{"role": "assistant", "content": response}}
				}
				encoded, _ := json.Marshal(body)
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(encoded))), Header: make(http.Header)}, nil
			})}}
			plan, err := remote.plan(context.Background(), Settings{Provider: provider, Model: "fixture", Endpoint: "https://fixture.invalid"}, "", PlanRequest{Prompt: "여러 문에 같은 함수를 연결해 줘", Scene: original})
			if err != nil || plan.Scene.Version != 7 || plan.Scene.Logic.Version != 3 {
				t.Fatal("provider function integration", err)
			}
			want := 1
			if provider == "ollama" {
				want = 2
			}
			if calls != want {
				t.Fatal("attempts", calls)
			}
			after, _ := json.Marshal(original)
			if string(before) != string(after) {
				t.Fatal("original changed")
			}
		})
	}
}
