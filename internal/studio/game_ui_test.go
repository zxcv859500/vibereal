package studioapp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"testing"
)

func gameUITestBytes(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile("testdata/game-ui-v1.json")
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func gameUITestProject(t *testing.T) GameProject {
	t.Helper()
	p, err := parseProject(gameUITestBytes(t))
	if err != nil {
		t.Fatal("shared UI project fixture rejected", err)
	}
	return p
}

func gameUITestJSON(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func gameUITestPointer[T any](value T) *T { return &value }

func TestGameUIProjectRoundTripAndVersionBoundaries(t *testing.T) {
	p := gameUITestProject(t)
	raw := gameUITestJSON(t, p)
	again, err := parseProject(raw)
	if err != nil || !bytes.Equal(raw, gameUITestJSON(t, again)) {
		t.Fatal("project13 round-trip changed authored UI", err)
	}
	metadata, err := gameUIImageMetadata(p.UI)
	if err != nil || metadata["logo"] != (gameUIImageInfo{Width: 2, Height: 1, FileBytes: 74, RGBABytes: 8}) {
		t.Fatal("shared image metadata differs from the cross-language fixture", metadata, err)
	}
	for version := 1; version <= 12; version++ {
		t.Run(fmt.Sprintf("legacy%d", version), func(t *testing.T) {
			legacy := singleLevel(sample())
			legacy.Version = version
			if version == 2 {
				legacy.Levels[0].Scene.Version = 2
			}
			if version >= 8 {
				legacy.ProjectFunctions = []LogicFunction{}
			}
			if version >= 11 {
				legacy.Prefabs, legacy.PrefabInstances = []PrefabDefinition{}, []PrefabInstance{}
				legacy.PrefabRuleOrders = map[string][]PrefabRuleSlot{}
			}
			before, err := legacy.portable()
			if err != nil {
				t.Fatal(err)
			}
			read, err := parseProject(before)
			if err != nil {
				t.Fatal("legacy document rejected", err)
			}
			after, err := read.portable()
			if err != nil || !bytes.Equal(before, after) || read.Version != version || read.UI != nil {
				t.Fatal("UI foundation changed legacy serialization/version", err, string(before), string(after))
			}
		})
	}
	// Writers promote a new UI library without mutating the previous document;
	// readers must never repair the equivalent under-versioned input.
	legacy := singleLevel(sample())
	legacy.UI = cloneGameUI(p.UI)
	legacy.UI.Screens[1].Levels = []string{legacy.ActiveLevelID}
	legacy.UI.Screens[1].Nodes[2].Bindings = nil
	legacy.UI.Screens[1].Nodes[3].Bindings = nil
	legacy.UI.Screens[1].Nodes[5].Bindings = nil
	beforeVersion, beforeScene := legacy.Version, gameUITestJSON(t, legacy.Levels[0].Scene)
	promoted, err := legacy.portable()
	if err != nil {
		t.Fatal(err)
	}
	read, err := parseProject(promoted)
	if err != nil || read.Version != 13 || read.UI == nil || read.Levels[0].Scene.Version > 12 {
		t.Fatal("writer did not produce a project13 with an unchanged Scene version", err)
	}
	if legacy.Version != beforeVersion || legacy.Prefabs != nil || !bytes.Equal(beforeScene, gameUITestJSON(t, legacy.Levels[0].Scene)) {
		t.Fatal("writer promotion mutated the source project")
	}
	underVersion := bytes.Replace(promoted, []byte(`"version":13`), []byte(`"version":12`), 1)
	if _, err := parseProject(underVersion); err == nil {
		t.Fatal("reader silently promoted under-versioned ui")
	}
	p.UI = nil
	noUI, err := parseProject(gameUITestJSON(t, p))
	if err != nil || noUI.Version != 13 || noUI.UI != nil {
		t.Fatal("project13 without ui was downgraded or rejected", err)
	}
}

func TestGameUIStrictJSONAndUnicode(t *testing.T) {
	for name, mutate := range map[string]func(map[string]any, map[string]any, map[string]any, map[string]any){
		"null ui":                func(p, u, s, n map[string]any) { p["ui"] = nil },
		"old version ui":         func(p, u, s, n map[string]any) { p["version"] = 12 },
		"unknown ui field":       func(p, u, s, n map[string]any) { u["unexpected"] = true },
		"null images":            func(p, u, s, n map[string]any) { u["images"] = nil },
		"null screens":           func(p, u, s, n map[string]any) { u["screens"] = nil },
		"missing images":         func(p, u, s, n map[string]any) { delete(u, "images") },
		"fractional reference":   func(p, u, s, n map[string]any) { u["referenceSize"] = []any{1280.5, 720} },
		"long reference":         func(p, u, s, n map[string]any) { u["referenceSize"] = []any{1280, 720, 2} },
		"missing modal":          func(p, u, s, n map[string]any) { delete(s, "modal") },
		"null modal":             func(p, u, s, n map[string]any) { s["modal"] = nil },
		"unknown screen":         func(p, u, s, n map[string]any) { s["startGame"] = true },
		"missing hitTest":        func(p, u, s, n map[string]any) { delete(n, "hitTest") },
		"null enabled":           func(p, u, s, n map[string]any) { n["enabled"] = nil },
		"wrong bool":             func(p, u, s, n map[string]any) { n["visible"] = "true" },
		"missing text":           func(p, u, s, n map[string]any) { delete(n, "text") },
		"null optional bindings": func(p, u, s, n map[string]any) { n["bindings"] = nil },
		"wrong union field":      func(p, u, s, n map[string]any) { n["imageId"] = "logo" },
		"case alias":             func(p, u, s, n map[string]any) { n["Text"] = n["text"]; delete(n, "text") },
		"fractional font":        func(p, u, s, n map[string]any) { n["fontSize"] = 9.5 },
		"short vector":           func(p, u, s, n map[string]any) { n["rect"].(map[string]any)["position"] = []any{0} },
		"long vector":            func(p, u, s, n map[string]any) { n["rect"].(map[string]any)["anchor"] = []any{0, 0, 0} },
		"null coordinate":        func(p, u, s, n map[string]any) { n["rect"].(map[string]any)["pivot"] = []any{nil, 0} },
		"missing fallback": func(p, u, s, n map[string]any) {
			n["bindings"] = map[string]any{"text": map[string]any{"variable": "game:coins", "type": "number"}}
		},
		"null fallback": func(p, u, s, n map[string]any) {
			n["bindings"] = map[string]any{"text": map[string]any{"variable": "game:coins", "type": "number", "fallback": nil}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			var p map[string]any
			if err := json.Unmarshal(gameUITestBytes(t), &p); err != nil {
				t.Fatal(err)
			}
			u := p["ui"].(map[string]any)
			s := u["screens"].([]any)[0].(map[string]any)
			n := s["nodes"].([]any)[1].(map[string]any)
			mutate(p, u, s, n)
			if _, err := parseProject(gameUITestJSON(t, p)); err == nil {
				t.Fatal("malformed UI accepted")
			}
		})
	}
	valid := gameUITestJSON(t, gameUITestProject(t))
	for name, raw := range map[string][]byte{
		"duplicate ui key":      bytes.Replace(valid, []byte(`"referenceSize":[1280,720]`), []byte(`"referenceSize":[1280,720],"referenceSize":[1,1]`), 1),
		"duplicate nested rect": bytes.Replace(valid, []byte(`"anchor":[0,0]`), []byte(`"anchor":[0,0],"anchor":[1,1]`), 1),
		"lone high surrogate":   bytes.Replace(valid, []byte(`"바이브 게임"`), []byte(`"\ud800"`), 1),
		"lone low surrogate":    bytes.Replace(valid, []byte(`"바이브 게임"`), []byte(`"\udc00"`), 1),
		"high then ordinary":    bytes.Replace(valid, []byte(`"바이브 게임"`), []byte(`"\ud800\u0041"`), 1),
		"invalid UTF8":          bytes.Replace(valid, []byte("바이브 게임"), []byte{0xff}, 1),
		"overflow number":       bytes.Replace(valid, []byte(`"fontSize":20`), []byte(`"fontSize":1e999`), 1),
	} {
		t.Run(name, func(t *testing.T) {
			if bytes.Equal(raw, valid) {
				t.Fatal("test mutation did not apply")
			}
			previous := gameUITestProject(t)
			before := gameUITestJSON(t, previous)
			if err := json.Unmarshal(raw, &previous); err == nil {
				t.Fatal("strict decoder accepted malformed input")
			}
			if !bytes.Equal(before, gameUITestJSON(t, previous)) {
				t.Fatal("failed decode mutated previous project")
			}
		})
	}
	for _, escaped := range []string{`"\ud83d\ude00"`, `"\\ud800"`, `"�"`} {
		raw := bytes.Replace(valid, []byte(`"바이브 게임"`), []byte(escaped), 1)
		if _, err := parseProject(raw); err != nil {
			t.Fatal("valid Unicode scalar/pair/literal escape rejected", escaped, err)
		}
	}
}

func TestGameUIReferencesTypesAndAuthoredBounds(t *testing.T) {
	for name, mutate := range map[string]func(*GameProject){
		"ui version":          func(p *GameProject) { p.UI.Version = 7 },
		"reference bounds":    func(p *GameProject) { p.UI.ReferenceSize[0] = 4097 },
		"duplicate image":     func(p *GameProject) { p.UI.Images = append(p.UI.Images, p.UI.Images[0]) },
		"duplicate screen":    func(p *GameProject) { p.UI.Screens = append(p.UI.Screens, p.UI.Screens[0]) },
		"duplicate node":      func(p *GameProject) { p.UI.Screens[0].Nodes = append(p.UI.Screens[0].Nodes, p.UI.Screens[0].Nodes[0]) },
		"missing image":       func(p *GameProject) { p.UI.Images = []GameUIImage{} },
		"bad root":            func(p *GameProject) { p.UI.Screens[0].Root = "title" },
		"root size":           func(p *GameProject) { p.UI.Screens[0].Nodes[0].Rect.Size[0] = 1200 },
		"second root":         func(p *GameProject) { p.UI.Screens[0].Nodes[1].Parent = "" },
		"noncontainer parent": func(p *GameProject) { p.UI.Screens[0].Nodes[2].Parent = "title" },
		"cycle": func(p *GameProject) {
			p.UI.Screens[1].Nodes[1].Parent = "details"
			p.UI.Screens[1].Nodes[4].Parent = "bar"
		},
		"unknown role":      func(p *GameProject) { p.UI.Screens[0].Role = "dialog" },
		"unknown hit test":  func(p *GameProject) { p.UI.Screens[0].Nodes[1].HitTest = "button" },
		"wrong color":       func(p *GameProject) { p.UI.Screens[0].Nodes[1].Color = "#ffffff" },
		"long text":         func(p *GameProject) { p.UI.Screens[0].Nodes[1].Text = gameUITestPointer(strings.Repeat("가", 1025)) },
		"invalid text utf8": func(p *GameProject) { p.UI.Screens[0].Nodes[1].Text = gameUITestPointer(string([]byte{0xff})) },
		"font bounds":       func(p *GameProject) { p.UI.Screens[0].Nodes[1].FontSize = gameUITestPointer(97) },
		"infinite rect":     func(p *GameProject) { p.UI.Screens[0].Nodes[1].Rect.Size[0] = math.Inf(1) },
		"nan gap":           func(p *GameProject) { p.UI.Screens[0].Nodes[0].Gap = gameUITestPointer(math.NaN()) },
		"hidden flow offset": func(p *GameProject) {
			p.UI.Screens[1].Nodes[2].Visible = false
			p.UI.Screens[1].Nodes[2].Rect.Position[0] = 1
		},
		"inmemory wrong union":      func(p *GameProject) { p.UI.Screens[0].Nodes[2].Text = gameUITestPointer("") },
		"missing level":             func(p *GameProject) { p.UI.Screens[1].Levels = []string{"missing"} },
		"duplicate level":           func(p *GameProject) { p.UI.Screens[1].Levels = []string{"a", "a"} },
		"implicit level binding":    func(p *GameProject) { p.UI.Screens[1].Levels = []string{} },
		"missing level declaration": func(p *GameProject) { p.Levels[1].Scene.Logic.Variables = []LogicVariable{} },
		"different level type": func(p *GameProject) {
			p.Levels[1].Scene.Logic.Variables[0].Type = "number"
			p.Levels[1].Scene.Logic.Variables[0].Initial = json.RawMessage(`0`)
		},
		"unknown game variable": func(p *GameProject) { p.UI.Screens[1].Nodes[2].Bindings.Text.Variable = "game:missing" },
		"entity binding":        func(p *GameProject) { p.UI.Screens[1].Nodes[2].Bindings.Text.Variable = "entity:marker:coins" },
		"wrong variable type": func(p *GameProject) {
			p.UI.Screens[1].Nodes[2].Bindings.Text.Type = "string"
			p.UI.Screens[1].Nodes[2].Bindings.Text.Fallback = json.RawMessage(`"0"`)
		},
		"wrong fallback": func(p *GameProject) { p.UI.Screens[1].Nodes[2].Bindings.Text.Fallback = json.RawMessage(`false`) },
		"null fallback":  func(p *GameProject) { p.UI.Screens[1].Nodes[2].Bindings.Text.Fallback = json.RawMessage(`null`) },
		"long fallback": func(p *GameProject) {
			p.UI.Screens[1].Nodes[5].Bindings.Text.Fallback = gameUITestJSON(t, strings.Repeat("한", 161))
		},
		"enum declaration": func(p *GameProject) { p.Levels[1].Scene.Logic.Variables[0].Options = []string{"준비", "완료"} },
		"nonbool enabled": func(p *GameProject) {
			p.UI.Screens[1].Nodes[3].Bindings.Enabled = p.UI.Screens[1].Nodes[2].Bindings.Text
		},
		"text on image": func(p *GameProject) {
			p.UI.Screens[0].Nodes[2].Bindings = &GameUIBindings{Text: p.UI.Screens[1].Nodes[2].Bindings.Text}
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := gameUITestProject(t)
			mutate(&p)
			if err := p.validate(); err == nil {
				t.Fatal("invalid authored UI/reference accepted")
			}
		})
	}
	// Current level b has no game declarations; its shared HUD is still valid.
	p := gameUITestProject(t)
	p.ActiveLevelID = "b"
	if err := p.validate(); err != nil {
		t.Fatal("game binding incorrectly depends on active level declarations", err)
	}
}

func TestGameUIStringListBindingValidatesTypedGameArray(t *testing.T) {
	p := gameUITestProject(t)
	p.UI.Version = gameUIStringListVersion
	listType := LogicTypeDescriptor{Version: logicTypeSchemaVersion, Root: LogicValueType{Kind: "array", Items: &LogicValueType{Kind: "string"}}}
	for i := range p.Levels {
		p.Levels[i].Scene.Logic.Version = 8
		p.Levels[i].Scene.Logic.Variables = append(p.Levels[i].Scene.Logic.Variables,
			LogicVariable{ID: "questLog", Name: "퀘스트 일지", Scope: "game", Type: "array", TypeSchema: &listType, Initial: json.RawMessage(`["열쇠를 찾으세요","관리인에게 돌아오세요"]`)})
	}
	var journal *GameUINode
	for i := range p.UI.Screens[1].Nodes {
		if p.UI.Screens[1].Nodes[i].ID == "coins" {
			journal = &p.UI.Screens[1].Nodes[i]
			break
		}
	}
	if journal == nil {
		t.Fatal("fixture has no text node for quest journal")
	}
	journal.Bindings = &GameUIBindings{Text: &GameUIBinding{
		Variable: "game:questLog", Type: "stringList", Fallback: json.RawMessage(`["열쇠를 찾으세요","관리인에게 돌아오세요"]`),
	}}
	if err := p.validate(); err != nil {
		t.Fatal("string array journal binding rejected", err)
	}
	for _, version := range []int{gameUIVersion, gameUIActionsVersion} {
		older := p
		older.UI = cloneGameUI(p.UI)
		older.UI.Version = version
		if err := older.validate(); err == nil {
			t.Fatalf("string list binding was accepted by UI%d", version)
		}
	}
	options := p.gameUIBindingOptions()["game"].([]gameUIBindingOption)
	found := false
	for _, option := range options {
		if option.Variable == "game:questLog" && option.Type == "stringList" {
			found = true
		}
	}
	if !found {
		t.Fatal("public string array was omitted from UI authoring options", options)
	}
	wrongDescriptor := p
	wrongDescriptor.Levels = slices.Clone(p.Levels)
	wrongDescriptor.Levels[1].Scene.Logic = cloneLogic(p.Levels[1].Scene.Logic)
	var wrongVariable *LogicVariable
	for i := range wrongDescriptor.Levels[1].Scene.Logic.Variables {
		if wrongDescriptor.Levels[1].Scene.Logic.Variables[i].ID == "questLog" {
			wrongVariable = &wrongDescriptor.Levels[1].Scene.Logic.Variables[i]
		}
	}
	if wrongVariable == nil || wrongVariable.TypeSchema == nil {
		t.Fatal("questLog descriptor missing from second level")
	}
	wrong := *wrongVariable.TypeSchema
	wrong.Root.Items = &LogicValueType{Kind: "number"}
	wrongVariable.TypeSchema = &wrong
	if err := wrongDescriptor.validate(); err == nil {
		t.Fatal("different typed array declarations for one game variable were accepted")
	}

	for name, mutate := range map[string]func(*GameUINode){
		"wrong fallback type":     func(n *GameUINode) { n.Bindings.Text.Fallback = json.RawMessage(`"task"`) },
		"lone surrogate fallback": func(n *GameUINode) { n.Bindings.Text.Fallback = json.RawMessage(`["\ud800"]`) },
		"too many entries": func(n *GameUINode) {
			n.Bindings.Text.Fallback = json.RawMessage(`["1","2","3","4","5","6","7","8","9"]`)
		},
		"long item": func(n *GameUINode) {
			n.Bindings.Text.Fallback = json.RawMessage(`[` + `"` + strings.Repeat("가", 121) + `"]`)
		},
	} {
		t.Run(name, func(t *testing.T) {
			bad, err := parseProject(gameUITestJSON(t, p))
			if err != nil {
				t.Fatal("clone project", err)
			}
			var node *GameUINode
			for i := range bad.UI.Screens[1].Nodes {
				if bad.UI.Screens[1].Nodes[i].ID == "coins" {
					node = &bad.UI.Screens[1].Nodes[i]
					break
				}
			}
			mutate(node)
			if err := bad.validate(); err == nil {
				t.Fatal("invalid string list fallback accepted")
			}
		})
	}
}

func TestGameUILocalizedTextVersionBoundsRoundTripAndStrictJSON(t *testing.T) {
	p := gameUITestProject(t)
	p.UI.Version = gameUILocalizationVersion
	var target *GameUINode
	for i := range p.UI.Screens[0].Nodes {
		if p.UI.Screens[0].Nodes[i].Type == "text" {
			target = &p.UI.Screens[0].Nodes[i]
			break
		}
	}
	if target == nil {
		t.Fatal("fixture has no static text node")
	}
	target.Translations = GameUITranslations{"en": "Start", "en-US": "Play", "zh-Hant": "開始"}
	if err := p.validate(); err != nil {
		t.Fatal("valid UI6 localized text rejected", err)
	}
	raw := gameUITestJSON(t, p)
	read, err := parseProject(raw)
	if err != nil || !bytes.Equal(raw, gameUITestJSON(t, read)) {
		t.Fatal("UI6 translation round-trip changed project data", err)
	}
	clone := cloneGameUI(p.UI)
	clone.Screens[0].Nodes[1].Translations["en"] = "changed"
	if p.UI.Screens[0].Nodes[1].Translations["en"] == "changed" {
		t.Fatal("cloned translations still share the source map")
	}

	legacy := p
	legacy.UI = cloneGameUI(p.UI)
	legacy.UI.Version = gameUIConditionalNavigationVersion
	if err := legacy.validate(); err == nil {
		t.Fatal("UI6 translations were accepted by UI5")
	}
	for _, locale := range []string{"EN", "en-us", "zh-hans", "en-US-u-ca-gregory"} {
		bad := p
		bad.UI = cloneGameUI(p.UI)
		bad.UI.Screens[0].Nodes[1].Translations = GameUITranslations{locale: "text"}
		if err := bad.validate(); err == nil {
			t.Fatalf("noncanonical locale tag %q accepted", locale)
		}
	}
	tooLong := p
	tooLong.UI = cloneGameUI(p.UI)
	tooLong.UI.Screens[0].Nodes[1].Translations = GameUITranslations{"en": strings.Repeat("😀", gameUITranslationsMaxNodeRunes+1)}
	if err := tooLong.validate(); err == nil {
		t.Fatal("translation over 1024 Unicode scalars accepted")
	}
	tooMany := p
	tooMany.UI = cloneGameUI(p.UI)
	tooMany.UI.Screens[0].Nodes[1].Translations = GameUITranslations{}
	for _, locale := range []string{"en", "fr", "de", "es", "ja", "ko", "ru", "ar", "pt"} {
		tooMany.UI.Screens[0].Nodes[1].Translations[locale] = locale
	}
	if err := tooMany.validate(); err == nil {
		t.Fatal("more than eight locale resources accepted")
	}

	var translations GameUITranslations
	if err := json.Unmarshal([]byte(`{"en":"one","en":"two"}`), &translations); err == nil {
		t.Fatal("duplicate translation locale key was silently collapsed")
	}
}

func TestGameUITreeAndAggregateBudgets(t *testing.T) {
	p := gameUITestProject(t)
	root := p.UI.Screens[0].Nodes[0]
	root.Gap, root.Padding = gameUITestPointer(0.0), &GameUIPadding{}
	p.UI.Screens = p.UI.Screens[:1]
	screen := &p.UI.Screens[0]
	screen.Nodes = []GameUINode{root}
	for i := 1; i < 16; i++ {
		n := root
		n.ID, n.Name, n.Parent = fmt.Sprintf("n%d", i), "Nested", screen.Nodes[i-1].ID
		n.Rect.Size = GameUIVec2{100, 40}
		screen.Nodes = append(screen.Nodes, n)
	}
	if err := p.validate(); err != nil {
		t.Fatal("depth16 rejected", err)
	}
	n := root
	n.ID, n.Parent = "tooDeep", "n15"
	screen.Nodes = append(screen.Nodes, n)
	if err := p.validate(); err == nil {
		t.Fatal("depth17 accepted")
	}
	// Exactly 256 bindings are valid; the next binding fails the project-wide
	// budget even though every screen/node is individually small enough.
	p = gameUITestProject(t)
	text := p.UI.Screens[1].Nodes[2]
	flag := *p.UI.Screens[1].Nodes[3].Bindings.Enabled
	p.UI.Screens = p.UI.Screens[:1]
	screen = &p.UI.Screens[0]
	screen.Nodes = []GameUINode{root}
	screen.Nodes[0].Bindings = &GameUIBindings{Visible: &flag}
	for i := 0; i < 85; i++ {
		n := text
		n.ID, n.Parent = fmt.Sprintf("text%d", i), root.ID
		n.Bindings = &GameUIBindings{Text: text.Bindings.Text, Visible: &flag, Enabled: &flag}
		screen.Nodes = append(screen.Nodes, n)
	}
	if err := p.validate(); err != nil {
		t.Fatal("binding256 rejected", err)
	}
	screen.Nodes[0].Bindings.Enabled = &flag
	if err := p.validate(); err == nil {
		t.Fatal("binding257 accepted")
	}
	for name, mutate := range map[string]func(*GameProject){
		"screens17": func(p *GameProject) {
			for len(p.UI.Screens) < 17 {
				s := p.UI.Screens[0]
				s.ID = fmt.Sprintf("s%d", len(p.UI.Screens))
				p.UI.Screens = append(p.UI.Screens, s)
			}
		},
		"images65": func(p *GameProject) {
			for len(p.UI.Images) < 65 {
				v := p.UI.Images[0]
				v.ID = fmt.Sprintf("image%d", len(p.UI.Images))
				p.UI.Images = append(p.UI.Images, v)
			}
		},
		"nodes257": func(p *GameProject) {
			s := &p.UI.Screens[0]
			for len(s.Nodes) < 257 {
				n := s.Nodes[1]
				n.ID = fmt.Sprintf("node%d", len(s.Nodes))
				s.Nodes = append(s.Nodes, n)
			}
		},
		"total513": func(p *GameProject) {
			p.UI.Screens = p.UI.Screens[:1]
			for len(p.UI.Screens[0].Nodes) < 171 {
				n := p.UI.Screens[0].Nodes[1]
				n.ID = fmt.Sprintf("node%d", len(p.UI.Screens[0].Nodes))
				p.UI.Screens[0].Nodes = append(p.UI.Screens[0].Nodes, n)
			}
			for i := 1; i < 3; i++ {
				s := p.UI.Screens[0]
				s.ID = fmt.Sprintf("screen%d", i)
				p.UI.Screens = append(p.UI.Screens, s)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := gameUITestProject(t)
			mutate(&p)
			if err := p.validate(); err == nil {
				t.Fatal("aggregate budget accepted")
			}
		})
	}
}

func TestGameUIClonesAndLevelEditsPreservePreviousDocument(t *testing.T) {
	p := gameUITestProject(t)
	before := gameUITestJSON(t, p)
	copy := p.editable()
	copy.UI.ReferenceSize[0] = 500
	copy.UI.Images[0].Name = "changed"
	copy.UI.Screens[1].Levels[0] = "other"
	copy.UI.Screens[0].Nodes[0].Rect.Size[0] = 500
	*copy.UI.Screens[0].Nodes[0].Gap = 50
	copy.UI.Screens[0].Nodes[0].Padding[0] = 50
	*copy.UI.Screens[0].Nodes[0].Clip = false
	*copy.UI.Screens[0].Nodes[1].Text = "changed"
	*copy.UI.Screens[0].Nodes[1].FontSize = 40
	*copy.UI.Screens[0].Nodes[1].Wrap = false
	copy.UI.Screens[1].Nodes[2].Bindings.Text.Fallback[0] = '9'
	copy.UI.Screens[1].Nodes[3].Bindings.Enabled.Type = "string"
	if !bytes.Equal(before, gameUITestJSON(t, p)) {
		t.Fatal("editable UI aliases the previous document")
	}
	if _, err := p.editLevel(desktopInput{Type: "levelDelete", LevelID: "b"}); err == nil || !bytes.Equal(before, gameUITestJSON(t, p)) {
		t.Fatal("deleting a UI-referenced level must reject without mutation", err)
	}
	uiBefore := gameUITestJSON(t, p.UI)
	copy = p.editable()
	if _, err := copy.editLevel(desktopInput{Type: "levelDuplicate", LevelID: "a"}); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(uiBefore, gameUITestJSON(t, copy.UI)) || !bytes.Equal(before, gameUITestJSON(t, p)) {
		t.Fatal("level duplication changed the shared UI or previous project")
	}
	updated := clonePrefabScene(p.Levels[0].Scene)
	updated.Name = "Changed Scene"
	reconciled, err := p.reconcilePrefabLevelEdit("a", updated)
	if err != nil || !bytes.Equal(uiBefore, gameUITestJSON(t, reconciled.UI)) || !bytes.Equal(before, gameUITestJSON(t, p)) {
		t.Fatal("ordinary scene reconciliation discarded shared UI", err)
	}
	copy = p.editable()
	copy.Levels[0].Scene.Logic.Variables = slices.DeleteFunc(copy.Levels[0].Scene.Logic.Variables, func(v LogicVariable) bool { return v.key() == "game:coins" })
	if err := copy.validate(); err == nil || !bytes.Equal(before, gameUITestJSON(t, p)) {
		t.Fatal("variable deletion accepted a stale UI binding or mutated source", err)
	}
}

func TestGameUIBindingsCannotExposePrivatePrefabVariables(t *testing.T) {
	p := prefabCoreProject(t)
	p.UI = cloneGameUI(gameUITestProject(t).UI)
	p.UI.Screens = p.UI.Screens[:1]
	p.UI.Screens[0].Levels = []string{"a"}
	p.UI.Screens[0].Nodes[1].Bindings = &GameUIBindings{Text: &GameUIBinding{Variable: "level:a0_count", Type: "number", Fallback: json.RawMessage(`0`)}}
	p.promoteVersion()
	resolved, _, err := p.resolvePrefabProject()
	if err != nil {
		t.Fatal("fixture prefab expansion rejected", err)
	}
	found := false
	for _, variable := range resolved.Levels[0].Scene.Logic.Variables {
		found = found || variable.key() == "level:a0_count"
	}
	if !found {
		t.Fatal("fixture did not expose a flattened private level variable")
	}
	if err := p.validate(); err == nil {
		t.Fatal("UI binding exposed a private prefab variable through compiled level names")
	}
	p.UI.Screens[0].Nodes[1].Bindings.Text.Variable = "game:score"
	if err := p.validate(); err != nil {
		t.Fatal("public authored game variable with prefab consumers rejected", err)
	}
}
