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

type expressionTransport func(*http.Request) (*http.Response, error)

func (f expressionTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func expressionScene(t *testing.T) Scene {
	t.Helper()
	s := behaviorScene(t)
	s.Version = 6
	s.Logic = &GameplayLogic{Version: 2, Signals: []LogicSignal{{"damage", "number"}}, Variables: []LogicVariable{
		{ID: "health", Name: "체력", Scope: "level", Type: "number", Initial: json.RawMessage(`10`)},
		{ID: "limit", Name: "한도", Scope: "level", Type: "number", Initial: json.RawMessage(`20`)},
		{ID: "ready", Name: "준비", Scope: "level", Type: "boolean", Initial: json.RawMessage(`false`)},
		{ID: "state", Name: "상태", Scope: "level", Type: "string", Initial: json.RawMessage(`"closed"`), Options: []string{"closed", "open"}},
		{ID: "text", Name: "문구", Scope: "level", Type: "string", Initial: json.RawMessage(`"anything"`)},
	}, Rules: []LogicRule{{ID: "compute", Name: "계산", Event: LogicEvent{Type: "start"}, Conditions: []LogicCondition{}, Actions: []LogicAction{
		{Type: "set", Variable: "level:health", Value: json.RawMessage(`{"kind":"operation","op":"subtract","args":[{"kind":"variable","variable":"level:limit"},2]}`)},
	}}}}
	return s
}

func TestExpressionsProjectVersionAndRoundTrip(t *testing.T) {
	s := expressionScene(t)
	s.Version = 5
	s.Logic.Signals = []LogicSignal{}
	p := singleLevel(s)
	p.promoteVersion()
	if p.Version != 6 || p.Levels[0].Scene.Version != 6 {
		t.Fatal("new logic did not promote both formats")
	}
	raw, err := p.portable()
	if err != nil || !strings.Contains(string(raw), `"signals":[]`) {
		t.Fatal("empty declarations lost", string(raw), err)
	}
	restored, err := parseProject(raw)
	if err != nil || !reflect.DeepEqual(restored, p) {
		t.Fatal("expression project changed on reopen", err)
	}
	// Removing all new expressions must not silently downgrade an existing file.
	restored.Levels[0].Scene.Logic = behaviorScene(t).Logic
	restored.promoteVersion()
	if restored.Version != 6 || restored.Levels[0].Scene.Version != 6 {
		t.Fatal("existing format 6 was downgraded")
	}
	old, err := json.Marshal(behaviorScene(t))
	if err != nil || strings.Contains(string(old), `"signals"`) {
		t.Fatal("legacy logic gained new required fields", err)
	}
	if _, err := parseProject(json.RawMessage(strings.Replace(string(raw), `"version":6`, `"version":8`, 1))); err == nil {
		t.Fatal("unknown future format accepted")
	}
}

func TestExpressionsTypedValuesAndEventContext(t *testing.T) {
	cases := []struct {
		target, value string
		event         LogicEvent
		valid         bool
	}{
		{"health", `{"kind":"literal","value":3}`, LogicEvent{Type: "start"}, true},
		{"health", `{"kind":"variable","variable":"level:limit"}`, LogicEvent{Type: "start"}, true},
		{"health", `{"kind":"event","field":"old"}`, LogicEvent{Type: "change", Variable: "level:health"}, true},
		{"ready", `{"kind":"event","field":"new"}`, LogicEvent{Type: "change", Variable: "level:ready"}, true},
		{"health", `{"kind":"event","field":"payload"}`, LogicEvent{Type: "signal", Name: "damage"}, true},
		{"text", `{"kind":"event","field":"source"}`, LogicEvent{Type: "enter", Source: "key"}, true},
		{"text", `{"kind":"event","field":"type"}`, LogicEvent{Type: "start"}, true},
		{"text", `{"kind":"event","field":"name"}`, LogicEvent{Type: "signal", Name: "legacy"}, true},
		{"text", `{"kind":"event","field":"variable"}`, LogicEvent{Type: "change", Variable: "level:health"}, true},
		{"state", `{"kind":"variable","variable":"level:text"}`, LogicEvent{Type: "start"}, true},
		{"state", `{"kind":"literal","value":"wrong"}`, LogicEvent{Type: "start"}, false},
		{"health", `{"kind":"variable","variable":"level:ready"}`, LogicEvent{Type: "start"}, false},
		{"health", `{"kind":"variable","variable":"level:missing"}`, LogicEvent{Type: "start"}, false},
		{"health", `{"kind":"event","field":"old"}`, LogicEvent{Type: "start"}, false},
		{"health", `{"kind":"event","field":"payload"}`, LogicEvent{Type: "signal", Name: "legacy"}, false},
		{"text", `{"kind":"event","field":"source"}`, LogicEvent{Type: "timer", Seconds: 1}, false},
		{"health", `{"kind":"operation","op":"divide","args":[1,0]}`, LogicEvent{Type: "start"}, true}, // A runtime failure, not a shape error.
	}
	for i, c := range cases {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			s := expressionScene(t)
			r := &s.Logic.Rules[0]
			r.Event, r.Actions[0].Variable, r.Actions[0].Value = c.event, "level:"+c.target, json.RawMessage(c.value)
			if err := s.validate(); (err == nil) != c.valid {
				t.Fatalf("valid=%v, error=%v, expression=%s", c.valid, err, c.value)
			}
		})
	}
	s := expressionScene(t)
	s.Logic.Rules[0].Conditions = []LogicCondition{{Variable: "level:state", Op: "eq", Value: json.RawMessage(`{"kind":"variable","variable":"level:text"}`)}}
	if err := s.validate(); err != nil {
		t.Fatal("dynamic comparison incorrectly constrained to enum options", err)
	}
	s.Logic.Rules[0].Conditions[0].Value = json.RawMessage(`"wrong"`)
	if s.validate() == nil {
		t.Fatal("legacy literal enum comparison lost its validation")
	}
}

func TestHypotExpressionRequiresBehavior16(t *testing.T) {
	raw := json.RawMessage(`{"kind":"operation","op":"hypot","args":[3,4]}`)
	if _, err := (expressionContext{Version: 15}).infer(raw); err == nil {
		t.Fatal("hypot accepted in behavior version 15")
	}
	got, err := (expressionContext{Version: 16}).infer(raw)
	if err != nil || got.Kind != "number" {
		t.Fatalf("hypot type = %+v, error = %v", got, err)
	}
}

func TestExpressionsRaycastRequiresVersionAndBodyOrigin(t *testing.T) {
	scene := behaviorScene(t)
	ctx := expressionContext{Version: 9, Objects: map[string]Object{"player": scene.Objects[0], "key": scene.Objects[1]}}
	valid := json.RawMessage(`{"kind":"operation","op":"raycast","args":[{"kind":"actor","actor":"player"},1,0,0,12]}`)
	got, err := ctx.infer(valid)
	if err != nil || got.Kind != "actor" || !got.UnknownCapabilities {
		t.Fatalf("raycast result: type=%+v error=%v", got, err)
	}
	for _, bad := range []string{
		`{"kind":"operation","op":"raycast","args":[{"kind":"actor","actor":"player"},1,0,0]}`,
		`{"kind":"operation","op":"raycast","args":[{"kind":"actor","actor":"player"},1,0,0,"far"]}`,
		`{"kind":"operation","op":"raycast","args":[null,1,0,0,12]}`,
	} {
		if _, err := ctx.infer(json.RawMessage(bad)); err == nil {
			t.Fatalf("invalid raycast accepted: %s", bad)
		}
	}
	withoutBody := json.RawMessage(`{"kind":"operation","op":"raycast","args":[{"kind":"actor","actor":"key"},1,0,0,12]}`)
	if _, err := ctx.infer(withoutBody); err == nil {
		t.Fatal("raycast origin without a physics body accepted")
	}
	ctx.Version = 8
	if _, err := ctx.infer(valid); err == nil {
		t.Fatal("raycast accepted before behavior version 9")
	}
}

func TestExpressionsShapeOverlapRequiresVersionTenAndBodies(t *testing.T) {
	scene := behaviorScene(t)
	door := scene.Objects[2]
	ctx := expressionContext{Version: 10, Objects: map[string]Object{"player": scene.Objects[0], "door": door, "key": scene.Objects[1]}}
	valid := json.RawMessage(`{"kind":"operation","op":"overlaps","args":[{"kind":"actor","actor":"player"},{"kind":"actor","actor":"door"}]}`)
	got, err := ctx.infer(valid)
	if err != nil || got.Kind != "boolean" {
		t.Fatalf("overlaps result: type=%+v error=%v", got, err)
	}
	for _, bad := range []string{
		`{"kind":"operation","op":"overlaps","args":[{"kind":"actor","actor":"player"}]}`,
		`{"kind":"operation","op":"overlaps","args":[{"kind":"actor","actor":"player"},null]}`,
		`{"kind":"operation","op":"overlaps","args":[{"kind":"actor","actor":"player"},3]}`,
	} {
		if _, err := ctx.infer(json.RawMessage(bad)); err == nil {
			t.Fatalf("invalid overlaps accepted: %s", bad)
		}
	}
	withoutBody := json.RawMessage(`{"kind":"operation","op":"overlaps","args":[{"kind":"actor","actor":"player"},{"kind":"actor","actor":"key"}]}`)
	if _, err := ctx.infer(withoutBody); err == nil {
		t.Fatal("overlaps accepted actor without a physics body")
	}
	ctx.Version = 9
	if _, err := ctx.infer(valid); err == nil {
		t.Fatal("overlaps accepted before behavior version 10")
	}
}

func TestExpressionsStrictShapesAndBudgets(t *testing.T) {
	for _, value := range []string{
		`null`, `[]`, `{}`, `{"kind":"literal","value":null}`, `{"kind":"literal","value":1,"value":2}`,
		`{"Kind":"literal","value":1}`, `{"kind":"Literal","value":1}`, `{"kind":"literal","value":1,"extra":true}`,
		`{"kind":"variable","variable":"level:health","field":"old"}`, `{"kind":"operation","op":"add","args":[1]}`,
		`{"kind":"operation","op":"add","args":[true,2]}`, `{"kind":"operation","op":"future","args":[1,2]}`,
		`{"kind":"operation","op":"add","args":null}`, `{"kind":"literal","value":1000001}`,
	} {
		s := expressionScene(t)
		s.Logic.Rules[0].Actions[0].Value = json.RawMessage(value)
		raw, err := json.Marshal(s)
		if err == nil {
			_, err = parseProject(raw)
		}
		if err == nil {
			t.Fatalf("invalid source accepted: %s", value)
		}
	}
	ctx := expressionContext{Version: 2}
	wrap := func(op, value string) string {
		return fmt.Sprintf(`{"kind":"operation","op":%q,"args":[%s]}`, op, value)
	}
	deep := `{"kind":"literal","value":1}`
	for range 7 {
		deep = wrap("negate", deep)
	}
	if _, err := ctx.infer(json.RawMessage(deep)); err != nil {
		t.Fatal("depth 8 rejected", err)
	}
	if _, err := ctx.infer(json.RawMessage(wrap("negate", deep))); err == nil {
		t.Fatal("depth 9 accepted")
	}
	var tree func(int) string
	tree = func(depth int) string {
		if depth == 0 {
			return "1"
		}
		child := tree(depth - 1)
		return fmt.Sprintf(`{"kind":"operation","op":"add","args":[%s,%s]}`, child, child)
	}
	nodes64 := wrap("abs", tree(5))
	if _, err := ctx.infer(json.RawMessage(nodes64)); err != nil {
		t.Fatal("64 nodes rejected", err)
	}
	if _, err := ctx.infer(json.RawMessage(wrap("abs", nodes64))); err == nil {
		t.Fatal("65 nodes accepted")
	}
	for _, value := range []string{`"` + strings.Repeat("😀", 161) + `"`, string([]byte{'"', 0xff, '"'})} {
		if _, err := ctx.infer(json.RawMessage(value)); err == nil {
			t.Fatal("invalid scalar accepted")
		}
	}
}

func TestExpressionsSignalDeclarationAndLegacyRejection(t *testing.T) {
	for _, mutation := range []func(*Scene){
		func(s *Scene) { s.Logic.Signals = nil },
		func(s *Scene) { s.Logic.Signals = append(s.Logic.Signals, s.Logic.Signals[0]) },
		func(s *Scene) { s.Logic.Signals[0].Type = "object" },
		func(s *Scene) { s.Logic.Signals[0].Name = "" },
		func(s *Scene) { s.Logic.Rules[0].Actions = []LogicAction{{Type: "emit", Name: "damage"}} },
		func(s *Scene) {
			s.Logic.Rules[0].Actions = []LogicAction{{Type: "emit", Name: "damage", Payload: json.RawMessage(`false`)}}
		},
		func(s *Scene) {
			s.Logic.Rules[0].Actions = []LogicAction{{Type: "emit", Name: "legacy", Payload: json.RawMessage(`3`)}}
		},
		func(s *Scene) { s.Logic.Version = 1; s.Logic.Signals = nil },
	} {
		s := expressionScene(t)
		mutation(&s)
		if s.validate() == nil {
			t.Fatal("invalid declaration, payload or legacy expression accepted")
		}
	}
	s := expressionScene(t)
	s.Logic.Rules[0].Actions = []LogicAction{{Type: "emit", Name: "damage", Payload: json.RawMessage(`{"kind":"variable","variable":"level:health"}`)}, {Type: "emit", Name: "legacy"}}
	if err := s.validate(); err != nil {
		t.Fatal(err)
	}
	s.Logic.Signals = nil
	for i := 0; i < 32; i++ {
		s.Logic.Signals = append(s.Logic.Signals, LogicSignal{fmt.Sprint(i), "number"})
	}
	s.Logic.Rules = []LogicRule{}
	if err := s.validate(); err != nil {
		t.Fatal("32 signals rejected", err)
	}
	s.Logic.Signals = append(s.Logic.Signals, LogicSignal{"extra", "number"})
	if s.validate() == nil {
		t.Fatal("33 signals accepted")
	}
	for _, raw := range []string{
		`{"version":1,"variables":[],"rules":[],"signals":[]}`,
		`{"version":2,"variables":[],"rules":[]}`,
		`{"version":2,"variables":[],"rules":[],"signals":null}`,
		`{"version":2,"variables":[],"rules":[],"signals":[{"name":"a","type":"number","Type":"string"}]}`,
	} {
		var logic GameplayLogic
		if json.Unmarshal([]byte(raw), &logic) == nil {
			t.Fatal("invalid declaration shape accepted", raw)
		}
	}
}

func TestExpressionsAIApplyAndReferenceSchema(t *testing.T) {
	s := expressionScene(t)
	before, _ := json.Marshal(s)
	logic, _ := json.Marshal(s.Logic)
	plan, err := decodePlan(behaviorScene(t), `{"summary":"수식 규칙을 만들었습니다.","logic":`+string(logic)+`}`)
	if err != nil || plan.Scene.Version != 6 {
		t.Fatal("generated logic 2 rejected", err)
	}
	if !reflect.DeepEqual(plan.Scene.Logic, s.Logic) {
		t.Fatal("AI changed AST")
	}
	bad := strings.Replace(string(logic), `"variable":"level:limit"`, `"variable":"level:missing"`, 1)
	if _, err := decodePlan(s, `{"summary":"잘못된 참조","logic":`+bad+`}`); err == nil {
		t.Fatal("bad generated reference accepted")
	}
	after, _ := json.Marshal(s)
	if string(after) != string(before) {
		t.Fatal("AI failure changed source")
	}
	format, _, _ := editFormat("openai", "수식으로 체력을 계산해 줘")
	defs := format["$defs"].(schema)
	refs := 0
	var walk func(any)
	walk = func(value any) {
		switch v := value.(type) {
		case map[string]any:
			if ref, ok := v["$ref"].(string); ok {
				refs++
				name, ok := strings.CutPrefix(ref, "#/$defs/")
				if !ok || defs[name] == nil {
					t.Fatal("unresolved schema reference", ref)
				}
			}
			for _, child := range v {
				walk(child)
			}
		case []schema:
			for _, child := range v {
				walk(child)
			}
		}
	}
	walk(format)
	if refs == 0 {
		t.Fatal("AI schema cannot express recursive values")
	}
}

func TestExpressionsProviderRequestAndValidatedRetry(t *testing.T) {
	for _, provider := range []string{"openai", "ollama"} {
		t.Run(provider, func(t *testing.T) {
			original := behaviorScene(t)
			before, _ := json.Marshal(original)
			logic, _ := json.Marshal(expressionScene(t).Logic)
			valid := `{"summary":"수식을 연결했습니다.","logic":` + string(logic) + `}`
			calls := 0
			remote := &remoteAI{client: &http.Client{Transport: expressionTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				var input map[string]any
				if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
					return nil, err
				}
				var format map[string]any
				if provider == "openai" {
					if r.URL.Path != "/responses" || input["store"] != false {
						return nil, fmt.Errorf("wrong OpenAI request")
					}
					textFormat := input["text"].(map[string]any)["format"].(map[string]any)
					if textFormat["strict"] != true {
						return nil, fmt.Errorf("request is not strict")
					}
					format = textFormat["schema"].(map[string]any)
				} else {
					if r.URL.Path != "/api/chat" {
						return nil, fmt.Errorf("wrong Ollama request")
					}
					format = input["format"].(map[string]any)
					if calls == 2 {
						messages := input["messages"].([]any)
						last := messages[len(messages)-1].(map[string]any)["content"].(string)
						if !strings.Contains(last, "level:missing") {
							return nil, fmt.Errorf("retry omitted validation error")
						}
					}
				}
				if format["$defs"].(map[string]any)["valueExpression"] == nil {
					return nil, fmt.Errorf("recursive value schema not sent")
				}
				response := valid
				if provider == "ollama" && calls == 1 {
					response = strings.Replace(valid, `"variable":"level:limit"`, `"variable":"level:missing"`, 1)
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
			plan, err := remote.plan(context.Background(), Settings{Provider: provider, Model: "fixture", Endpoint: "https://fixture.invalid"}, "", PlanRequest{Prompt: "체력 계산 수식을 만들어 줘", Scene: original})
			if err != nil || plan.Scene.Version != 6 || plan.Scene.Logic.Version != 2 {
				t.Fatal("provider expression request failed", err)
			}
			want := 1
			if provider == "ollama" {
				want = 2
			}
			if calls != want {
				t.Fatal("unexpected provider attempts", calls)
			}
			after, _ := json.Marshal(original)
			if string(before) != string(after) {
				t.Fatal("provider request changed source")
			}
		})
	}
}
