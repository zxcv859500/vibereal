package studioapp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestGameUIAISchemaClosedTypedOpsAndNoCarriers(t *testing.T) {
	format, instruction, themeOnly := editFormat("openai", "제목 화면과 버튼을 만들어 줘")
	if themeOnly {
		t.Fatal("UI request mistaken for theme-only edit")
	}
	s := lifecycleAISchemaJSON(t, format)
	defs := s["$defs"].(map[string]any)
	var walk func(any)
	walk = func(v any) {
		switch n := v.(type) {
		case []any:
			for _, child := range n {
				walk(child)
			}
		case map[string]any:
			if ref, ok := n["$ref"].(string); ok && (!strings.HasPrefix(ref, "#/$defs/") || defs[strings.TrimPrefix(ref, "#/$defs/")] == nil) {
				t.Fatal("unresolved schema reference", ref)
			}
			if n["type"] == "object" {
				props := n["properties"].(map[string]any)
				required, ok := n["required"].([]any)
				if !ok || len(required) != len(props) || n["additionalProperties"] != false {
					t.Fatal("structured-output object is not closed and fully required", n)
				}
				for key := range props {
					if !slices.Contains(required, any(key)) {
						t.Fatal("optional key escaped closed variant", key)
					}
				}
			}
			for _, child := range n {
				walk(child)
			}
		}
	}
	walk(s)
	ui := s["properties"].(map[string]any)["gameUIEdits"].(map[string]any)["anyOf"].([]any)
	patch := ui[0].(map[string]any)["properties"].(map[string]any)
	operations := patch["operations"].(map[string]any)
	if ui[1].(map[string]any)["type"] != "null" || operations["maxItems"] != float64(128) {
		t.Fatal("nullable patch or operation budget missing")
	}
	kinds := []string{}
	for _, raw := range operations["items"].(map[string]any)["anyOf"].([]any) {
		props := raw.(map[string]any)["properties"].(map[string]any)
		kinds = append(kinds, props["type"].(map[string]any)["enum"].([]any)[0].(string))
	}
	if len(kinds) != 10 || !slices.Contains(kinds, "screenCreate") || !slices.Contains(kinds, "nodeReplace") || !slices.Contains(kinds, "buttonClear") {
		t.Fatal("UI authoring reduced to button actions", kinds)
	}
	for _, key := range []string{`"png"`, `"path"`, `"apiKey"`, `"url"`} {
		if bytes.Contains(gameUITestJSON(t, ui), []byte(key)) {
			t.Fatal("UI response schema accepts a carrier or external resource", key)
		}
	}
	for _, text := range []string{"완전 교체", "onClick", "하위 트리를 자동 삭제하지 않습니다"} {
		if !strings.Contains(instruction, text) {
			t.Fatal("missing UI preservation/deletion policy", text)
		}
	}
	local, _, _ := editFormat("ollama", "화면 편집")
	if !slices.Equal(local["required"].([]string), []string{"summary"}) {
		t.Fatal("local provider legacy omission support changed")
	}
}

func TestGameUIAIStrictPatchShapeAndBudgets(t *testing.T) {
	invalid := []string{
		`{}`, `{"operations":null}`, `{"operations":[],"extra":true}`,
		`{"operations":[],"uiVersion":1}`, `{"operations":[],"uiVersion":6}`,
		`{"operations":[],"operations":[]}`,
		`{"operations":[{"type":"unknown"}]}`,
		`{"operations":[{"type":"initialize","referenceSize":null}]}`,
		`{"operations":[{"type":"screenDelete","screenId":"title","path":"/tmp/file"}]}`,
		`{"operations":[{"type":"buttonClear","screenId":"title","nodeId":"start","onClick":{"kind":"intent","intent":"pause"}}]}`,
		`{"operations":[{"type":"buttonSet","screenId":"title","nodeId":"start","onClick":null}]}`,
		`{"operations":[{"type":"buttonSet","screenId":"title","nodeId":"start","onClick":{"kind":"intent","intent":"quit"}}]}`,
		`{"operations":[{"type":"screenDelete","screenId":"ti\ud800tle"}]}`,
		`{"operations":[]` + strings.Repeat(" ", gameUIAIMaxBytes) + `}`,
	}
	var branchPatch GameUIEditPatch
	branch := `{"uiVersion":5,"operations":[{"type":"buttonSet","screenId":"quest","nodeId":"continue","onClick":{"kind":"branch","variable":"game:accepted","trueScreenId":"accepted","falseScreenId":"declined"}}]}`
	if err := json.Unmarshal([]byte(branch), &branchPatch); err != nil || branchPatch.UIVersion == nil || *branchPatch.UIVersion != 5 || branchPatch.Operations[0].OnClick.Kind != "branch" {
		t.Fatal("UI5 conditional dialogue patch was rejected", err)
	}
	for _, raw := range invalid {
		var got GameUIEditPatch
		if json.Unmarshal([]byte(raw), &got) == nil {
			t.Fatal("invalid UI patch accepted", raw[:min(len(raw), 160)])
		}
	}
	ops := make([]GameUIEdit, gameUIAIMaxOperations)
	for i := range ops {
		ops[i] = GameUIEdit{Type: "screenDelete", ScreenID: fmt.Sprintf("screen_%d", i)}
	}
	var got GameUIEditPatch
	if err := json.Unmarshal(gameUITestJSON(t, GameUIEditPatch{Operations: ops}), &got); err != nil {
		t.Fatal("128-operation decode boundary rejected", err)
	}
	ops = append(ops, GameUIEdit{Type: "screenDelete", ScreenID: "extra"})
	if json.Unmarshal(gameUITestJSON(t, GameUIEditPatch{Operations: ops}), &got) == nil {
		t.Fatal("129-operation request accepted")
	}
}

func TestGameUIAIDuplicateOrderingHierarchyAndReferenceFailures(t *testing.T) {
	p := gameUITestProject(t)
	screen := gameUIAIScreen(t, p)
	node := screen.Nodes[1]
	root := screen.Nodes[0]
	size := GameUIReferenceSize{800, 600}
	click := &GameUIOnClick{Kind: "intent", Intent: "pause"}
	existingButton := *uiActionButton(t, &p.UI.Screens[0])
	cases := map[string][]GameUIEdit{
		"initialize existing":           {{Type: "initialize", ReferenceSize: &size}},
		"screen create existing":        {{Type: "screenCreate", Screen: &p.UI.Screens[0]}},
		"screen replace missing":        {{Type: "screenReplace", Screen: &screen}},
		"screen delete missing":         {{Type: "screenDelete", ScreenID: "missing"}},
		"same screen twice":             {{Type: "screenCreate", Screen: &screen}, {Type: "screenReplace", Screen: &screen}},
		"same node twice":               {{Type: "screenCreate", Screen: &screen}, {Type: "nodeReplace", ScreenID: screen.ID, Node: &node}, {Type: "nodeDelete", ScreenID: screen.ID, NodeID: node.ID}},
		"same click twice":              {{Type: "buttonSet", ScreenID: "title", NodeID: "start", OnClick: click}, {Type: "buttonClear", ScreenID: "title", NodeID: "start"}},
		"same reference twice":          {{Type: "referenceSize", ReferenceSize: &size}, {Type: "referenceSize", ReferenceSize: &size}},
		"node before screen":            {{Type: "nodeCreate", ScreenID: screen.ID, Node: &node}, {Type: "screenCreate", Screen: &screen}},
		"screen replacement after node": {{Type: "nodeCreate", ScreenID: "title", Node: &node}, {Type: "screenReplace", Screen: &p.UI.Screens[0]}},
		"node after screen deletion":    {{Type: "screenDelete", ScreenID: "title"}, {Type: "nodeCreate", ScreenID: "title", Node: &node}},
		"root deletion":                 {{Type: "nodeDelete", ScreenID: "title", NodeID: "root"}},
		"parent with children deletion": {{Type: "nodeDelete", ScreenID: "hud", NodeID: "bar"}},
		"click nonbutton":               {{Type: "buttonSet", ScreenID: "title", NodeID: "root", OnClick: click}},
		"create duplicate node":         {{Type: "nodeCreate", ScreenID: "title", Node: &root}},
		"delete missing node":           {{Type: "nodeDelete", ScreenID: "title", NodeID: "missing"}},
		"node replace after click":      {{Type: "buttonSet", ScreenID: "title", NodeID: "start", OnClick: click}, {Type: "nodeReplace", ScreenID: "title", Node: &existingButton}},
		"node delete after click clear": {{Type: "buttonClear", ScreenID: "title", NodeID: "start"}, {Type: "nodeDelete", ScreenID: "title", NodeID: "start"}},
	}
	for name, operations := range cases {
		t.Run(name, func(t *testing.T) {
			next := p.editable()
			before := gameUITestJSON(t, next)
			if err := applyGameUIEditPatch(&next, &GameUIEditPatch{UIVersion: gameUITestPointer(2), Operations: operations}); err == nil {
				t.Fatal("invalid operation order accepted")
			}
			if !bytes.Equal(before, gameUITestJSON(t, next)) {
				t.Fatal("failed operations changed original candidate")
			}
		})
	}
	for _, kind := range []string{"image", "levels", "cycle", "danglingParent"} {
		t.Run(kind, func(t *testing.T) {
			copy := cloneGameUI(p.UI).Screens[0]
			switch kind {
			case "image":
				for i := range copy.Nodes {
					if copy.Nodes[i].Type == "image" {
						copy.Nodes[i].ImageID = "not_imported"
					}
				}
			case "levels":
				copy.Levels = []string{"missing"}
			case "cycle":
				copy.Nodes[0].Parent = copy.Nodes[0].ID
			case "danglingParent":
				copy.Nodes[1].Parent = "missing"
			}
			plan := gameUIAIPlan(t, p, Patch{GameUIEdits: &GameUIEditPatch{Operations: []GameUIEdit{{Type: "screenReplace", Screen: &copy}}}})
			if err := p.validatePlan(plan); err == nil {
				t.Fatal("invalid final project accepted")
			}
		})
	}
}

func TestGameUIAIExplicitInitializeAndApplicableLevelChange(t *testing.T) {
	p := gameUITestProject(t)
	screen := gameUIAIScreen(t, p)
	size := GameUIReferenceSize{800, 600}
	screen.Nodes[0].Rect.Size = GameUIVec2{800, 600}
	p.Version, p.UI = 12, nil
	patch := &GameUIEditPatch{Operations: []GameUIEdit{{Type: "initialize", ReferenceSize: &size}, {Type: "screenCreate", Screen: &screen}}}
	next, err := p.projectForPlan(gameUIAIPlan(t, p, Patch{GameUIEdits: patch}))
	if err != nil || next.UI.ReferenceSize != size || next.UI.Version != 1 {
		t.Fatal("explicit initialization failed", err)
	}
	p = uiActionProject(t, LogicAction{Type: "add", Variable: "game:coins", Value: json.RawMessage(`1`)})
	copy := cloneGameUI(p.UI).Screens[0]
	copy.Levels = []string{"a", "b"}
	if err := p.validatePlan(gameUIAIPlan(t, p, Patch{GameUIEdits: &GameUIEditPatch{Operations: []GameUIEdit{{Type: "screenReplace", Screen: &copy}}}})); err == nil || !strings.Contains(err.Error(), "레벨 b") {
		t.Fatal("applicable-level change skipped stored button validation", err)
	}
}

func TestGameUIAIScreenMayApplyToSeventeenRealLevels(t *testing.T) {
	p := gameUITestProject(t)
	for i := 0; len(p.Levels) < 17; i++ {
		level := p.editable().Levels[0]
		level.ID = fmt.Sprintf("extra_%d", i)
		level.Scene.Name = fmt.Sprintf("추가 레벨 %d", i)
		p.Levels = append(p.Levels, level)
	}
	screen := cloneGameUI(p.UI).Screens[0]
	screen.Levels = []string{}
	for _, level := range p.Levels {
		screen.Levels = append(screen.Levels, level.ID)
	}
	p.UI.Screens[0] = screen
	if err := p.validate(); err != nil {
		t.Fatal("public 17-level fixture must be valid before AI editing", err)
	}
	format, _, _ := editFormat("openai", "모든 적용 레벨을 유지하고 화면 이름을 바꿔 줘")
	levels := format["$defs"].(schema)["uiScreen"].(schema)["properties"].(schema)["levels"].(schema)
	if _, limited := levels["maxItems"]; limited {
		t.Fatal("screen count budget must not limit applicable level count")
	}
	screen.Name = "17개 레벨의 제목"
	next, err := p.projectForPlan(gameUIAIPlan(t, p, Patch{GameUIEdits: &GameUIEditPatch{Operations: []GameUIEdit{{Type: "screenReplace", Screen: &screen}}}}))
	if err != nil || len(next.UI.Screens[0].Levels) != 17 || next.UI.Screens[0].Name != screen.Name {
		t.Fatal("AI patch cannot preserve valid 17-level scope", err)
	}
}
