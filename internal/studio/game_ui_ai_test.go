package studioapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func gameUIAIScreen(t *testing.T, p GameProject) GameUIScreen {
	t.Helper()
	source := cloneGameUI(p.UI).Screens[0]
	root := source.Nodes[0]
	button := *uiActionButton(t, &source)
	button.ID, button.OnClick, button.Bindings = "reward", nil, nil
	return GameUIScreen{ID: "reward_screen", Name: "보상 화면", Role: "overlay", Levels: []string{"a"}, Root: root.ID, Nodes: []GameUINode{root, button}}
}

func gameUIAIPlan(t *testing.T, p GameProject, patch Patch) Plan {
	t.Helper()
	patch.Summary = "게임 UI와 규칙을 변경했습니다."
	plan, err := decodePlanAuthoring(mustProjectView(t, p, p.ActiveLevelID), string(gameUITestJSON(t, patch)), p.ProjectFunctions, p.authoringContext())
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

func gameUIAICombinedPatch(t *testing.T, p GameProject, invalidOtherLevel bool) Patch {
	t.Helper()
	logic := cloneLogic(mustProjectView(t, p, p.ActiveLevelID).Logic)
	logic.Variables = append(logic.Variables, LogicVariable{ID: "reward", Name: "보상", Scope: "level", Type: "number", Initial: json.RawMessage(`0`)})
	functions := []LogicFunction{{ID: "reward", Name: "보상 계산", Parameters: []LogicParameter{}, Locals: []LogicLocal{}, ReturnType: "number", Actions: []LogicAction{{Type: "return", Value: json.RawMessage(`42`)}}}}
	screen := gameUIAIScreen(t, p)
	if invalidOtherLevel {
		screen.Levels = []string{"a", "b"}
	}
	var image, text GameUINode
	for _, node := range p.UI.Screens[0].Nodes {
		if node.Type == "image" {
			image = node
		}
		if node.Type == "text" {
			text = node
		}
	}
	image.ID = "shared_image"
	screen.Nodes = append(screen.Nodes, image)
	text.ID, text.Text = "reward_text", gameUITestPointer("보상 받기")
	return Patch{Summary: "보상 UI와 새 규칙을 함께 만들었습니다.", Logic: logic, ProjectFunctions: &functions, GameUIEdits: &GameUIEditPatch{
		UIVersion: gameUITestPointer(2), Operations: []GameUIEdit{
			{Type: "screenCreate", Screen: &screen},
			{Type: "nodeCreate", ScreenID: screen.ID, Node: &text},
			{Type: "buttonSet", ScreenID: screen.ID, NodeID: "reward", OnClick: &GameUIOnClick{Kind: "actions", Actions: []LogicAction{{Type: "call", Scope: "project", Function: "reward", Arguments: []LogicArgument{}, Result: "level:reward"}}}},
		},
	}}
}

func TestGameUIAIProviderContextRetryAtomicCommitUndoAndReopen(t *testing.T) {
	for _, provider := range []string{"openai", "ollama"} {
		t.Run(provider, func(t *testing.T) {
			p := gameUITestProject(t)
			d := projectFunctionDesktop(t, p.editable())
			original := bytes.Clone(d.document)
			unchanged := desktopUISnapshot(t, d)
			valid, invalid := gameUIAICombinedPatch(t, p, false), gameUIAICombinedPatch(t, p, true)
			calls := 0
			remote := &remoteAI{client: &http.Client{Transport: expressionTransport(func(request *http.Request) (*http.Response, error) {
				calls++
				if request.URL.Host != "fixture.invalid" || request.Header.Get("Authorization") != "" {
					t.Fatal("unexpected external endpoint or credential")
				}
				var input map[string]any
				if err := json.NewDecoder(request.Body).Decode(&input); err != nil {
					t.Fatal(err)
				}
				var contextText string
				if provider == "openai" {
					contextText = input["input"].(string)
				} else {
					messages := input["messages"].([]any)
					contextText = messages[1].(map[string]any)["content"].(string)
					if calls == 2 && (len(messages) != 4 || !strings.Contains(messages[3].(map[string]any)["content"].(string), "레벨 b")) {
						t.Fatal("full-project UI failure was not returned for bounded retry")
					}
				}
				for _, want := range []string{`"imageId":"logo"`, `"name":"공유 이미지"`, `"width":2`, `"height":1`, `"available":true`} {
					if !strings.Contains(contextText, want) {
						t.Fatal("missing UI input context", want)
					}
				}
				if strings.Contains(contextText, p.UI.Images[0].PNG) || strings.Contains(contextText, `"png":`) {
					t.Fatal("PNG carrier entered provider request")
				}
				unchanged()
				patch := valid
				if provider == "ollama" && calls == 1 {
					patch = invalid
				}
				return projectFunctionAIResponse(t, provider, string(gameUITestJSON(t, patch))), nil
			})}}
			plan, err := remote.plan(context.Background(), Settings{Provider: provider, Model: "fixture", Endpoint: "https://fixture.invalid"}, "", PlanRequest{Prompt: "보상 화면과 이미지, 버튼을 만들고 새 변수와 공용 함수를 연결해 줘", Scene: mustProjectView(t, p, p.ActiveLevelID), ProjectFunctions: p.ProjectFunctions, Project: &p})
			if err != nil || plan.GameUIEdits == nil || calls != map[string]int{"openai": 1, "ollama": 2}[provider] {
				t.Fatal("provider plan failed", calls, err)
			}
			unchanged()
			d.finish(taskResult{kind: "plan", version: d.version, raw: gameUITestJSON(t, plan.Scene), projectFunctions: plan.ProjectFunctions, gameUIEdits: plan.GameUIEdits, message: plan.Summary, prompt: "보상 UI 작성"})
			if len(d.undo) != 1 || !bytes.Equal(d.undo[0], original) || d.project.UI.Version != 2 || len(d.project.UI.Screens) != len(p.UI.Screens)+1 || len(d.project.ProjectFunctions) != 1 || len(d.project.Levels[0].Scene.Logic.Variables) != len(p.Levels[0].Scene.Logic.Variables)+1 {
				t.Fatal("scene, shared function and UI did not commit as one change")
			}
			if !reflect.DeepEqual(d.project.UI.Images, p.UI.Images) || !reflect.DeepEqual(d.project.Levels[1], p.Levels[1]) {
				t.Fatal("unrelated image or other level changed")
			}
			loaded, err := d.app.readProject()
			if err != nil || loaded.Game == nil || !bytes.Equal(gameUITestJSON(t, loaded.Game.UI), gameUITestJSON(t, d.project.UI)) {
				t.Fatal("saved UI did not reopen", err)
			}
			committed := bytes.Clone(d.document)
			if err := d.change(d.undo[0], "undo", "undo"); err != nil || !bytes.Equal(d.document, original) {
				t.Fatal("one undo did not restore the whole transaction", err)
			}
			if err := d.change(d.redo[0], "redo", "redo"); err != nil || !bytes.Equal(d.document, committed) {
				t.Fatal("one redo did not restore the whole transaction", err)
			}
			originalAfter, _ := p.portable()
			if !bytes.Equal(originalAfter, original) {
				t.Fatal("planning mutated its original snapshot")
			}
		})
	}
}

func TestGameUIAIAtomicFailuresStalePlaybackAndDisk(t *testing.T) {
	for _, kind := range []string{"missingOtherLevelDeclaration", "stale", "playing", "disk"} {
		t.Run(kind, func(t *testing.T) {
			p := gameUITestProject(t)
			d := projectFunctionDesktop(t, p)
			plan := gameUIAIPlan(t, p, gameUIAICombinedPatch(t, p, kind == "missingOtherLevelDeclaration"))
			version := d.version
			if kind == "stale" {
				version++
			}
			if kind == "playing" {
				d.run = "already_playing"
			}
			unchanged := desktopUISnapshot(t, d)
			if kind == "disk" {
				// Use an ordinary file as the storage directory: a deterministic
				// write failure that does not depend on root permissions.
				bad := filepath.Join(t.TempDir(), "not_a_directory")
				if err := os.WriteFile(bad, []byte("keep"), 0600); err != nil {
					t.Fatal(err)
				}
				oldDir := d.app.dir
				d.app.dir = bad
				d.finish(taskResult{kind: "plan", version: version, raw: gameUITestJSON(t, plan.Scene), projectFunctions: plan.ProjectFunctions, gameUIEdits: plan.GameUIEdits})
				d.app.dir = oldDir
			} else {
				d.finish(taskResult{kind: "plan", version: version, raw: gameUITestJSON(t, plan.Scene), projectFunctions: plan.ProjectFunctions, gameUIEdits: plan.GameUIEdits})
			}
			unchanged()
		})
	}
}

func TestGameUIAILegacyOmittedNullEmptyAndVersionChoices(t *testing.T) {
	for _, withUI := range []bool{false, true} {
		for _, raw := range []string{`{"summary":"유지"}`, `{"summary":"유지","gameUIEdits":null}`, `{"summary":"유지","gameUIEdits":{"uiVersion":null,"operations":[]}}`, `{"summary":"유지","gameUIEdits":{"operations":[]}}`} {
			d, _ := desktopUIFixture(t, withUI)
			before := desktopUISnapshot(t, d)
			plan, err := decodePlanAuthoring(mustProjectView(t, d.project, d.project.ActiveLevelID), raw, d.project.ProjectFunctions, d.project.authoringContext())
			if err != nil {
				t.Fatal(err)
			}
			d.finish(taskResult{kind: "plan", version: d.version, raw: gameUITestJSON(t, plan.Scene), projectFunctions: plan.ProjectFunctions, gameUIEdits: plan.GameUIEdits})
			before()
		}
	}
	p := gameUITestProject(t)
	button := uiActionButton(t, &p.UI.Screens[0])
	set := GameUIEdit{Type: "buttonSet", ScreenID: p.UI.Screens[0].ID, NodeID: button.ID, OnClick: &GameUIOnClick{Kind: "intent", Intent: "newGame"}}
	for _, version := range []*int{nil, gameUITestPointer(1), gameUITestPointer(2), gameUITestPointer(3), gameUITestPointer(4), gameUITestPointer(5)} {
		patch := &GameUIEditPatch{UIVersion: version, Operations: []GameUIEdit{set}}
		next := p.editable()
		err := applyGameUIEditPatch(&next, patch)
		if err == nil {
			err = next.validate()
		}
		if (err == nil) != (version != nil && (*version == 2 || *version == 3 || *version == 4 || *version == 5)) {
			t.Fatal("implicit or invalid UI version accepted", version, err)
		}
	}
	for _, withUI := range []bool{false, true} {
		next := p.editable()
		if !withUI {
			next.UI = nil
		}
		if err := applyGameUIEditPatch(&next, &GameUIEditPatch{UIVersion: gameUITestPointer(2), Operations: []GameUIEdit{}}); err == nil {
			t.Fatal("version-only upgrade accepted")
		}
	}
	upgraded := p.editable()
	upgraded.UI.Version = 2
	if err := applyGameUIEditPatch(&upgraded, &GameUIEditPatch{UIVersion: gameUITestPointer(2), Operations: []GameUIEdit{}}); err != nil {
		t.Fatal("existing UI2 noop rejected", err)
	}
}

func TestGameUIAIScreenNodeImageAndButtonEdits(t *testing.T) {
	p := gameUITestProject(t)
	screen := gameUIAIScreen(t, p)
	created := p.editable()
	created.Version, created.UI = 12, nil
	plan := gameUIAIPlan(t, created, Patch{GameUIEdits: &GameUIEditPatch{Operations: []GameUIEdit{{Type: "screenCreate", Screen: &screen}}}})
	next, err := created.projectForPlan(plan)
	if err != nil || next.Version != 13 || next.UI.Version != 1 || next.UI.ReferenceSize != (GameUIReferenceSize{1280, 720}) {
		t.Fatal("UI1 screen creation failed", err)
	}
	screen.Name = "새 이름"
	button := *uiActionButton(t, &screen)
	button.Text = gameUITestPointer("다시 시작")
	patch := &GameUIEditPatch{UIVersion: gameUITestPointer(2), Operations: []GameUIEdit{
		{Type: "screenReplace", Screen: &screen},
		{Type: "nodeReplace", ScreenID: screen.ID, Node: &button},
		{Type: "buttonSet", ScreenID: screen.ID, NodeID: button.ID, OnClick: &GameUIOnClick{Kind: "intent", Intent: "restart"}},
	}}
	next, err = next.projectForPlan(gameUIAIPlan(t, next, Patch{GameUIEdits: patch}))
	if err != nil || *uiActionButton(t, &next.UI.Screens[0]).Text != "다시 시작" || next.UI.Version != 2 {
		t.Fatal("screen/node/click replacement failed", err)
	}
	clear := &GameUIEditPatch{Operations: []GameUIEdit{{Type: "buttonClear", ScreenID: screen.ID, NodeID: button.ID}}}
	next, err = next.projectForPlan(gameUIAIPlan(t, next, Patch{GameUIEdits: clear}))
	if err != nil || uiActionButton(t, &next.UI.Screens[0]).OnClick != nil || next.UI.Version != 2 {
		t.Fatal("clear demoted UI or kept action", err)
	}
	size := GameUIReferenceSize{960, 540}
	next, err = next.projectForPlan(gameUIAIPlan(t, next, Patch{GameUIEdits: &GameUIEditPatch{Operations: []GameUIEdit{{Type: "referenceSize", ReferenceSize: &size}, {Type: "nodeDelete", ScreenID: screen.ID, NodeID: button.ID}}}}))
	if err != nil || len(next.UI.Screens[0].Nodes) != 1 || next.UI.Screens[0].Nodes[0].Rect.Size != (GameUIVec2{960, 540}) {
		t.Fatal("reference/node deletion failed", err)
	}
	next, err = next.projectForPlan(gameUIAIPlan(t, next, Patch{GameUIEdits: &GameUIEditPatch{Operations: []GameUIEdit{{Type: "screenDelete", ScreenID: screen.ID}}}}))
	if err != nil || len(next.UI.Screens) != 0 || next.UI.Version != 2 {
		t.Fatal("screen deletion failed", err)
	}
}

func TestGameUIAIScreenAndNodeReplacementPreserveUI6Translations(t *testing.T) {
	p := gameUITestProject(t).editable()
	p.UI.Version = 6
	screenID := p.UI.Screens[0].ID
	for index := range p.UI.Screens[0].Nodes {
		node := &p.UI.Screens[0].Nodes[index]
		if node.Type == "text" || node.Type == "button" {
			node.Translations = GameUITranslations{"en": "English " + node.ID}
		}
	}
	if err := p.validate(); err != nil {
		t.Fatal("localized source project invalid", err)
	}
	screen := p.UI.Screens[0]
	screen.Name = "AI 교체"
	screen.Nodes = slices.Clone(screen.Nodes)
	for index := range screen.Nodes {
		screen.Nodes[index].Translations = nil // The strict provider schema cannot emit dynamic locale keys.
	}
	if err := applyGameUIEditPatch(&p, &GameUIEditPatch{Operations: []GameUIEdit{{Type: "screenReplace", Screen: &screen}}}); err != nil {
		t.Fatal("screen replacement rejected", err)
	}
	for _, node := range p.UI.Screens[0].Nodes {
		if (node.Type == "text" || node.Type == "button") && node.Translations["en"] != "English "+node.ID {
			t.Fatalf("screen replacement erased %s translation: %#v", node.ID, node.Translations)
		}
	}
	buttonIndex := slices.IndexFunc(p.UI.Screens[0].Nodes, func(node GameUINode) bool { return node.Type == "button" })
	if buttonIndex < 0 {
		t.Fatal("test fixture has no button")
	}
	button := p.UI.Screens[0].Nodes[buttonIndex]
	button.Text = gameUITestPointer("AI edited")
	button.Translations = nil
	if err := applyGameUIEditPatch(&p, &GameUIEditPatch{Operations: []GameUIEdit{{Type: "nodeReplace", ScreenID: screenID, Node: &button}}}); err != nil {
		t.Fatal("node replacement rejected", err)
	}
	if got := p.UI.Screens[0].Nodes[buttonIndex].Translations["en"]; got != "English "+button.ID {
		t.Fatal("node replacement erased existing translation", got)
	}
	if err := p.validate(); err != nil {
		t.Fatal("localized project invalid after replacement", err)
	}
}

func TestGameUIAIRejectsProviderAuthoredTranslations(t *testing.T) {
	p := gameUITestProject(t).editable()
	p.UI.Version = 6
	screen := p.UI.Screens[0]
	buttonIndex := slices.IndexFunc(screen.Nodes, func(node GameUINode) bool { return node.Type == "button" })
	if buttonIndex < 0 {
		t.Fatal("test fixture has no button")
	}
	button := screen.Nodes[buttonIndex]
	button.Translations = GameUITranslations{"en": "Provider override"}
	localizedScreen := screen
	localizedScreen.Nodes = slices.Clone(screen.Nodes)
	localizedScreen.Nodes[buttonIndex] = button
	cases := map[string]GameUIEdit{
		"node create":    {Type: "nodeCreate", ScreenID: screen.ID, Node: &button},
		"node replace":   {Type: "nodeReplace", ScreenID: screen.ID, Node: &button},
		"screen create":  {Type: "screenCreate", Screen: &localizedScreen},
		"screen replace": {Type: "screenReplace", Screen: &localizedScreen},
	}
	for name, operation := range cases {
		t.Run(name, func(t *testing.T) {
			patch := GameUIEditPatch{UIVersion: gameUITestPointer(6), Operations: []GameUIEdit{operation}}
			raw := gameUITestJSON(t, patch)
			var decoded GameUIEditPatch
			if err := json.Unmarshal(raw, &decoded); err == nil || !strings.Contains(err.Error(), "번역") {
				t.Fatal("provider-authored translation map accepted", err)
			}
			next := p.editable()
			before := gameUITestJSON(t, next)
			if err := applyGameUIEditPatch(&next, &patch); err == nil || !strings.Contains(err.Error(), "번역") {
				t.Fatal("programmatic provider patch accepted a translation map", err)
			}
			if !bytes.Equal(before, gameUITestJSON(t, next)) {
				t.Fatal("rejected provider translation changed the project")
			}
		})
	}
}

func TestGameUIAIAsymmetricPaddingMatchesSharedProjection(t *testing.T) {
	for _, provider := range []string{"openai", "ollama"} {
		_, instructions, _ := editFormat(provider, "왼쪽 11, 위 23, 오른쪽 37, 아래 41의 여백을 가진 화면을 만들어 줘")
		if !strings.Contains(instructions, "padding[좌,상,우,하]") || strings.Contains(instructions, "padding[상,우,하,좌]") {
			t.Fatal("provider padding instructions disagree with the shared layout", provider)
		}
	}
	p := gameUITestProject(t)
	before := gameUITestJSON(t, p)
	screen := gameUIAIScreen(t, p)
	root := &screen.Nodes[0]
	root.Layout, root.Padding, root.Clip = "canvas", &GameUIPadding{11, 23, 37, 41}, gameUITestPointer(true)
	first := &screen.Nodes[1]
	first.Rect = GameUIRect{Size: GameUIVec2{40, 20}}
	last := *first
	last.ID = "bottom_right"
	last.Rect.Anchor, last.Rect.Pivot = GameUIVec2{1, 1}, GameUIVec2{1, 1}
	screen.Nodes = append(screen.Nodes, last)
	plan := gameUIAIPlan(t, p, Patch{GameUIEdits: &GameUIEditPatch{Operations: []GameUIEdit{{Type: "screenCreate", Screen: &screen}}}})
	next, err := p.projectForPlan(plan)
	if err != nil {
		t.Fatal(err)
	}
	metadata, err := gameUIImageMetadata(next.UI)
	if err != nil {
		t.Fatal(err)
	}
	// Run the actual common layout used by preview/runtime, not a Go reimplementation.
	vm := gameUICompileVM(t)
	if err := vm.Set("paddingInput", string(gameUITestJSON(t, fields{"ui": next.UI, "images": metadata, "screen": screen.ID}))); err != nil {
		t.Fatal(err)
	}
	result, err := vm.RunString(`(() => { const p = JSON.parse(paddingInput); return JSON.stringify(VibeGameUI.projectScreen(p.ui, p.screen, 640, 360, {}, p.images)); })()`)
	if err != nil {
		t.Fatal(err)
	}
	var projection struct {
		Scale float64 `json:"scale"`
		Nodes []struct {
			Rect [4]float64 `json:"rect"`
			Clip [4]float64 `json:"clip"`
		} `json:"nodes"`
	}
	if err := json.Unmarshal([]byte(result.String()), &projection); err != nil {
		t.Fatal(err)
	}
	if projection.Scale != 0.5 || len(projection.Nodes) != 3 || projection.Nodes[1].Rect != [4]float64{5.5, 11.5, 20, 10} || projection.Nodes[2].Rect != [4]float64{601.5, 329.5, 20, 10} {
		t.Fatal("AI padding did not reach the expected left/top/right/bottom layout", projection)
	}
	for _, node := range projection.Nodes[1:] {
		if node.Clip != [4]float64{5.5, 11.5, 616, 328} {
			t.Fatal("asymmetric padding did not constrain the child clip", node.Clip)
		}
	}
	if !bytes.Equal(before, gameUITestJSON(t, p)) || next.UI.Version != 1 {
		t.Fatal("layout-only AI patch mutated its input or promoted UI")
	}
}

func TestGameUIAISharedFunctionAndClickRemovalValidateTogether(t *testing.T) {
	p := gameUITestProject(t)
	next, err := p.projectForPlan(gameUIAIPlan(t, p, gameUIAICombinedPatch(t, p, false)))
	if err != nil {
		t.Fatal(err)
	}
	logic := cloneLogic(next.Levels[0].Scene.Logic)
	logic.Variables = slices.DeleteFunc(logic.Variables, func(v LogicVariable) bool { return v.ID == "reward" })
	emptyFunctions := []LogicFunction{}
	patch := Patch{Logic: logic, ProjectFunctions: &emptyFunctions, GameUIEdits: &GameUIEditPatch{Operations: []GameUIEdit{{Type: "buttonClear", ScreenID: "reward_screen", NodeID: "reward"}}}}
	result, err := next.projectForPlan(gameUIAIPlan(t, next, patch))
	if err != nil || len(result.ProjectFunctions) != 0 {
		t.Fatal("UI reference was checked before its deletion", err)
	}
	patch.GameUIEdits = nil
	if err := next.validatePlan(gameUIAIPlan(t, next, patch)); err == nil {
		t.Fatal("dangling unchanged UI accepted after shared-function removal")
	}
}

func TestGameUIAIProviderRequiresProjectAndPreservesOnFailure(t *testing.T) {
	p := gameUITestProject(t)
	for _, provider := range []string{"openai", "ollama"} {
		for _, missingProject := range []bool{false, true} {
			calls := 0
			remote := &remoteAI{client: &http.Client{Transport: expressionTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.URL.Host != "fixture.invalid" || r.Header.Get("Authorization") != "" {
					t.Fatal("unexpected external request")
				}
				return projectFunctionAIResponse(t, provider, string(gameUITestJSON(t, gameUIAICombinedPatch(t, p, true)))), nil
			})}}
			req := PlanRequest{Prompt: "UI 만들기", Scene: mustProjectView(t, p, p.ActiveLevelID), ProjectFunctions: p.ProjectFunctions, Authoring: p.authoringContext(), Project: &p}
			if missingProject {
				req.Project = nil
			}
			before := gameUITestJSON(t, p)
			if _, err := remote.plan(context.Background(), Settings{Provider: provider, Endpoint: "https://fixture.invalid", Model: "fixture"}, "", req); err == nil {
				t.Fatal("invalid full-project UI proposal accepted")
			}
			if !bytes.Equal(before, gameUITestJSON(t, p)) || calls != map[string]int{"openai": 1, "ollama": 2}[provider] {
				t.Fatal("rejected provider result mutated state or retried without bound")
			}
		}
	}
	remote := &remoteAI{client: &http.Client{Transport: expressionTransport(func(*http.Request) (*http.Response, error) { return nil, errors.New("mock transport failure") })}}
	if _, err := remote.plan(context.Background(), Settings{Provider: "openai", Endpoint: "https://fixture.invalid", Model: "fixture"}, "", PlanRequest{Prompt: "UI", Scene: mustProjectView(t, p, p.ActiveLevelID), Project: &p}); err == nil {
		t.Fatal("transport failure accepted")
	}
}

func TestGameUIAIDirectPlanRejectsHiddenOnClickUnionMembers(t *testing.T) {
	for _, kind := range []string{"buttonSet", "nodeCreate", "nodeReplace", "screenCreate", "screenReplace"} {
		t.Run(kind, func(t *testing.T) {
			p := gameUITestProject(t)
			d := projectFunctionDesktop(t, p)
			unchanged := desktopUISnapshot(t, d)
			bad := &GameUIOnClick{Kind: "intent", Intent: "pause", Actions: []LogicAction{}}
			screen := cloneGameUI(p.UI).Screens[0]
			button := uiActionButton(t, &screen)
			button.OnClick = bad
			var op GameUIEdit
			switch kind {
			case "buttonSet":
				op = GameUIEdit{Type: kind, ScreenID: screen.ID, NodeID: button.ID, OnClick: bad}
			case "nodeCreate", "nodeReplace":
				if kind == "nodeCreate" {
					button.ID = "new_button"
				}
				op = GameUIEdit{Type: kind, ScreenID: screen.ID, Node: button}
			case "screenCreate", "screenReplace":
				if kind == "screenCreate" {
					screen.ID = "new_screen"
				}
				op = GameUIEdit{Type: kind, Screen: &screen}
			}
			// Deliberately bypass JSON: marshaling this invalid union would omit
			// the empty actions slice and accidentally repair it into an intent.
			plan := Plan{Scene: mustProjectView(t, p, p.ActiveLevelID), GameUIEdits: &GameUIEditPatch{UIVersion: gameUITestPointer(2), Operations: []GameUIEdit{op}}}
			if err := p.validatePlan(plan); err == nil {
				t.Fatal("typed invalid onClick union was repaired")
			}
			d.finish(taskResult{kind: "plan", version: d.version, raw: gameUITestJSON(t, plan.Scene), gameUIEdits: plan.GameUIEdits})
			unchanged()
			if bad.Actions == nil || bad.Intent != "pause" {
				t.Fatal("rejection normalized caller-owned invalid input")
			}
		})
	}
}
