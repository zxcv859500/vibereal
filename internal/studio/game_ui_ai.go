package studioapp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"vibereal.studio/editor/internal/enginewire"
)

const (
	gameUIAIMaxOperations = 128
	gameUIAIMaxBytes      = 1 << 20
)

// A missing/null patch preserves the library. An empty operations array is a
// no-op, not a replacement or deletion. PNG carriers never enter this format.
type GameUIEditPatch struct {
	UIVersion  *int         `json:"uiVersion"`
	Operations []GameUIEdit `json:"operations"`
}

type GameUIEdit struct {
	Type          string               `json:"type"`
	ReferenceSize *GameUIReferenceSize `json:"referenceSize,omitempty"`
	Screen        *GameUIScreen        `json:"screen,omitempty"`
	ScreenID      string               `json:"screenId,omitempty"`
	Node          *GameUINode          `json:"node,omitempty"`
	NodeID        string               `json:"nodeId,omitempty"`
	OnClick       *GameUIOnClick       `json:"onClick,omitempty"`
}

func (p *GameUIEditPatch) UnmarshalJSON(raw []byte) error {
	if len(raw) > gameUIAIMaxBytes {
		return errors.New("한 번의 AI 게임 UI 변경은 1 MiB까지 지원합니다.")
	}
	if err := validateGameUIUnicode(raw); err != nil {
		return err
	}
	type wire GameUIEditPatch
	var next wire
	if err := decodeRequired(raw, &next, "operations"); err != nil {
		return err
	}
	if next.UIVersion != nil && (!validGameUIVersion(*next.UIVersion) || *next.UIVersion < gameUIActionsVersion) {
		return errors.New("AI 게임 UI 변경의 uiVersion은 null 또는 명시적인 2~6이어야 합니다.")
	}
	if len(next.Operations) > gameUIAIMaxOperations {
		return errors.New("한 번의 AI 게임 UI 변경은 128개 작업까지 지원합니다.")
	}
	*p = GameUIEditPatch(next)
	return nil
}

func (op *GameUIEdit) UnmarshalJSON(raw []byte) error {
	var head struct{ Type string }
	if err := json.Unmarshal(raw, &head); err != nil {
		return err
	}
	names := "type "
	switch head.Type {
	case "initialize", "referenceSize":
		names += "referenceSize"
	case "screenCreate", "screenReplace":
		names += "screen"
	case "screenDelete":
		names += "screenId"
	case "nodeCreate", "nodeReplace":
		names += "screenId node"
	case "nodeDelete", "buttonClear":
		names += "screenId nodeId"
	case "buttonSet":
		names += "screenId nodeId onClick"
	default:
		return errors.New("지원하지 않는 AI 게임 UI 변경 종류입니다.")
	}
	type wire GameUIEdit
	var next wire
	if err := decodeGameUI(raw, &next, names, names); err != nil {
		return err
	}
	// Project loading accepts authored translations, but provider-authored maps
	// are deliberately outside the AI edit contract. Reject them before a
	// create/replace operation can replace protected localized copy.
	if next.Node != nil && next.Node.Translations != nil {
		return errors.New("AI 게임 UI 변경은 번역 문구를 직접 작성할 수 없습니다. 게임 UI 작성기를 사용하세요.")
	}
	if next.Screen != nil {
		for _, node := range next.Screen.Nodes {
			if node.Translations != nil {
				return errors.New("AI 게임 UI 변경은 번역 문구를 직접 작성할 수 없습니다. 게임 UI 작성기를 사용하세요.")
			}
		}
	}
	*op = GameUIEdit(next)
	return nil
}

// The caller owns a complete candidate containing the scene and shared-function
// edits. Do not validate project references until every operation is installed.
func applyGameUIEditPatch(project *GameProject, patch *GameUIEditPatch) error {
	if patch == nil {
		return nil
	}
	// Preserve invalid-but-present union members before omitempty can erase
	// them. Direct typed plans must obey the same shape as provider JSON.
	for _, op := range patch.Operations {
		clicks := []*GameUIOnClick{op.OnClick}
		if op.Node != nil {
			clicks = append(clicks, op.Node.OnClick)
		}
		if op.Screen != nil {
			for _, node := range op.Screen.Nodes {
				clicks = append(clicks, node.OnClick)
			}
		}
		for _, click := range clicks {
			if click != nil {
				if err := validateGameUIOnClickShape(*click); err != nil {
					return err
				}
			}
		}
	}
	// Recheck programmatic plans as strictly as provider JSON and detach nested
	// nodes/actions from the caller before publishing a successful candidate.
	raw, err := json.Marshal(patch)
	if err != nil {
		return err
	}
	var edits GameUIEditPatch
	if err := json.Unmarshal(raw, &edits); err != nil {
		return err
	}
	ui := cloneGameUI(project.UI)
	beforeScreens := []byte("null")
	if ui != nil {
		beforeScreens, _ = json.Marshal(ui.Screens)
	}
	seen := map[string]bool{}
	elementsTouched := map[string]bool{}
	for i, op := range edits.Operations {
		fail := func(message string) error { return fmt.Errorf("AI 게임 UI 작업 %d: %s", i+1, message) }
		key := op.Type
		switch op.Type {
		case "initialize", "referenceSize":
			key = "referenceSize"
		case "screenCreate", "screenReplace":
			key = "screen:" + op.Screen.ID
			if elementsTouched[op.Screen.ID] {
				return fail("화면 전체 변경은 해당 화면의 요소 변경보다 먼저 지정하세요.")
			}
		case "screenDelete":
			key = "screen:" + op.ScreenID
			if elementsTouched[op.ScreenID] {
				return fail("요소를 변경한 화면을 같은 요청에서 삭제할 수 없습니다.")
			}
		case "nodeCreate", "nodeReplace":
			key = "node:" + op.ScreenID + "/" + op.Node.ID
			if seen["click:"+op.ScreenID+"/"+op.Node.ID] {
				return fail("요소 전체 변경은 해당 버튼의 동작 변경보다 먼저 지정하세요.")
			}
			elementsTouched[op.ScreenID] = true
		case "nodeDelete":
			key = "node:" + op.ScreenID + "/" + op.NodeID
			if seen["click:"+op.ScreenID+"/"+op.NodeID] {
				return fail("동작을 변경한 버튼을 같은 요청에서 삭제할 수 없습니다.")
			}
			elementsTouched[op.ScreenID] = true
		case "buttonSet", "buttonClear":
			key = "click:" + op.ScreenID + "/" + op.NodeID
			elementsTouched[op.ScreenID] = true
		}
		if seen[key] {
			return fail("같은 화면·요소·버튼 동작 또는 기준 크기를 중복 변경할 수 없습니다.")
		}
		seen[key] = true
		if op.Type == "initialize" {
			if ui != nil {
				return fail("게임 UI 라이브러리가 이미 있습니다.")
			}
			ui = newGameUILibrary(*op.ReferenceSize)
			continue
		}
		if ui == nil {
			if op.Type != "screenCreate" {
				return fail("게임 UI 라이브러리를 먼저 만들거나 화면을 추가하세요.")
			}
			ui = newGameUILibrary(GameUIReferenceSize{1280, 720})
		}
		if op.Type == "referenceSize" {
			ui.ReferenceSize = *op.ReferenceSize
			for s := range ui.Screens {
				for n := range ui.Screens[s].Nodes {
					if ui.Screens[s].Nodes[n].ID == ui.Screens[s].Root {
						ui.Screens[s].Nodes[n].Rect.Size = GameUIVec2{float64(ui.ReferenceSize[0]), float64(ui.ReferenceSize[1])}
					}
				}
			}
			continue
		}
		screenID := op.ScreenID
		if op.Screen != nil {
			screenID = op.Screen.ID
		}
		if !enginewire.ValidID(screenID) {
			return fail("화면 ID를 확인하세요.")
		}
		screenIndex := slices.IndexFunc(ui.Screens, func(s GameUIScreen) bool { return s.ID == screenID })
		if op.Type == "screenCreate" {
			if screenIndex >= 0 {
				return fail("같은 ID의 화면이 이미 있습니다.")
			}
			ui.Screens = append(ui.Screens, *op.Screen)
			continue
		}
		if screenIndex < 0 {
			return fail("변경할 화면을 찾을 수 없습니다.")
		}
		if op.Type == "screenReplace" {
			replacement := *op.Screen
			replacement.Nodes = slices.Clone(op.Screen.Nodes)
			for index := range replacement.Nodes {
				oldIndex := slices.IndexFunc(ui.Screens[screenIndex].Nodes, func(n GameUINode) bool { return n.ID == replacement.Nodes[index].ID })
				if oldIndex >= 0 {
					inheritGameUITranslations(&replacement.Nodes[index], ui.Screens[screenIndex].Nodes[oldIndex])
				}
			}
			ui.Screens[screenIndex] = replacement
			continue
		}
		if op.Type == "screenDelete" {
			ui.Screens = slices.Delete(ui.Screens, screenIndex, screenIndex+1)
			continue
		}
		screen := &ui.Screens[screenIndex]
		nodeID := op.NodeID
		if op.Node != nil {
			nodeID = op.Node.ID
		}
		if !enginewire.ValidID(nodeID) {
			return fail("요소 ID를 확인하세요.")
		}
		nodeIndex := slices.IndexFunc(screen.Nodes, func(n GameUINode) bool { return n.ID == nodeID })
		if op.Type == "nodeCreate" {
			if nodeIndex >= 0 {
				return fail("같은 ID의 요소가 이미 있습니다.")
			}
			screen.Nodes = append(screen.Nodes, *op.Node)
			continue
		}
		if nodeIndex < 0 {
			return fail("변경할 요소를 찾을 수 없습니다.")
		}
		switch op.Type {
		case "nodeReplace":
			replacement := *op.Node
			inheritGameUITranslations(&replacement, screen.Nodes[nodeIndex])
			screen.Nodes[nodeIndex] = replacement
		case "nodeDelete":
			if nodeID == screen.Root {
				return fail("화면 루트는 삭제할 수 없습니다. 화면 전체 삭제를 사용하세요.")
			}
			if slices.ContainsFunc(screen.Nodes, func(n GameUINode) bool { return n.Parent == nodeID }) {
				return fail("자식 요소를 먼저 삭제하거나 다른 부모로 옮긴 뒤 부모를 삭제하세요. 하위 트리를 자동 삭제하지 않습니다.")
			}
			screen.Nodes = slices.Delete(screen.Nodes, nodeIndex, nodeIndex+1)
		case "buttonSet", "buttonClear":
			if screen.Nodes[nodeIndex].Type != "button" {
				return fail("버튼 요소만 클릭 동작을 가질 수 있습니다.")
			}
			screen.Nodes[nodeIndex].OnClick = op.OnClick
		}
	}
	if edits.UIVersion != nil {
		if ui == nil {
			return errors.New("UI2 승격에는 실제 화면 변경이 필요합니다.")
		}
		afterScreens, _ := json.Marshal(ui.Screens)
		if ui.Version < *edits.UIVersion && (len(ui.Screens) == 0 || bytes.Equal(beforeScreens, afterScreens)) {
			return errors.New("UI 형식 승격만 요청할 수 없습니다. 화면 또는 버튼을 함께 변경하세요.")
		}
		if err := applyGameUIAuthoringVersion(ui, edits.UIVersion); err != nil {
			return err
		}
	}
	project.UI = ui
	return nil
}

// The AI patch decoder rejects provider-authored locale maps. Preserve authored
// translations across same-ID text/button replacement so a routine edit
// cannot erase the user's localized copy.
func inheritGameUITranslations(next *GameUINode, previous GameUINode) {
	if next == nil || next.Translations != nil || previous.Translations == nil || next.Type != "text" && next.Type != "button" {
		return
	}
	next.Translations = make(GameUITranslations, len(previous.Translations))
	for locale, text := range previous.Translations {
		next.Translations[locale] = text
	}
}

func gameUIAIContext(project *GameProject) (fields, error) {
	if project == nil {
		return fields{"available": false}, nil
	}
	context := fields{"available": true, "library": nil, "actions": project.gameUIActionContext("")}
	if project.UI == nil {
		return context, nil
	}
	metadata, err := gameUIImageMetadata(project.UI)
	if err != nil {
		return nil, err
	}
	images := make([]fields, 0, len(project.UI.Images))
	for _, image := range project.UI.Images {
		info := metadata[image.ID]
		images = append(images, fields{"id": image.ID, "name": image.Name, "width": info.Width, "height": info.Height})
	}
	context["library"] = fields{"version": project.UI.Version, "referenceSize": project.UI.ReferenceSize, "images": images, "screens": cloneGameUI(project.UI).Screens}
	return context, nil
}

func addGameUIAISchema(base schema, projectVersion int) {
	defs := base["$defs"].(schema)
	str := schema{"type": "string"}
	id := schema{"type": "string", "maxLength": 64}
	boolean := schema{"type": "boolean"}
	choice := func(values ...string) schema { return schema{"type": "string", "enum": values} }
	vector := func(kind string, n int, min, max float64) schema {
		return schema{"type": "array", "minItems": n, "maxItems": n, "items": schema{"type": kind, "minimum": min, "maximum": max}}
	}
	defs["uiRect"] = requiredObject(schema{"anchor": vector("number", 2, 0, 1), "pivot": vector("number", 2, 0, 1), "position": vector("number", 2, -16384, 16384), "size": vector("number", 2, 0, 8192)}, "anchor", "pivot", "position", "size")
	bindings := []schema{}
	for _, kind := range []string{"boolean", "number", "string"} {
		bindings = append(bindings, requiredObject(schema{"variable": str, "type": choice(kind), "fallback": schema{"type": kind}}, "variable", "type", "fallback"))
	}
	bindings = append(bindings, requiredObject(schema{
		"variable": str, "type": choice("stringList"),
		"fallback": schema{"type": "array", "maxItems": gameUIStringListMaxItems, "items": schema{"type": "string", "maxLength": gameUIStringListMaxItemRunes}},
	}, "variable", "type", "fallback"))
	defs["uiBinding"] = schema{"anyOf": bindings}
	defs["uiBindings"] = schema{"anyOf": closedOptionalVariants(schema{}, schema{"text": schema{"$ref": "#/$defs/uiBinding"}, "visible": schema{"$ref": "#/$defs/uiBinding"}, "enabled": schema{"$ref": "#/$defs/uiBinding"}}, []string{"text", "visible", "enabled"})}
	uiActionRef := "#/$defs/action7"
	if projectVersion >= 13 {
		defs["uiCompositeGet"] = gameUIAICompositeGetSchema()
		defs["uiAction7"] = gameUIAIActionSchema(defs["action7"].(schema))
		uiActionRef = "#/$defs/uiAction7"
	}
	defs["uiOnClick"] = schema{"anyOf": []schema{
		requiredObject(schema{"kind": choice("intent"), "intent": choice("newGame", "pause", "resume", "restart", "returnToTitle")}, "kind", "intent"),
		requiredObject(schema{"kind": choice("screen"), "screenId": id}, "kind", "screenId"),
		requiredObject(schema{"kind": choice("branch"), "variable": str, "trueScreenId": id, "falseScreenId": id}, "kind", "variable", "trueScreenId", "falseScreenId"),
		requiredObject(schema{"kind": choice("actions"), "actions": schema{"type": "array", "minItems": 1, "maxItems": gameUIMaxClickActions, "items": schema{"$ref": uiActionRef}}}, "kind", "actions"),
	}}
	nodes := []schema{}
	for _, kind := range []string{"container", "text", "button", "image"} {
		props := schema{"id": id, "name": str, "type": choice(kind), "parent": str, "rect": schema{"$ref": "#/$defs/uiRect"}, "visible": boolean, "enabled": boolean, "hitTest": choice("auto", "none")}
		switch kind {
		case "container":
			props["layout"], props["gap"], props["padding"], props["clip"], props["background"] = choice("canvas", "row", "column"), schema{"type": "number", "minimum": 0, "maximum": 1024}, vector("number", 4, 0, 1024), boolean, str
		case "text", "button":
			props["text"], props["fontSize"], props["color"], props["align"], props["wrap"] = str, schema{"type": "integer", "minimum": 8, "maximum": 96}, str, choice("left", "center", "right"), boolean
			if kind == "button" {
				props["background"] = str
			}
		case "image":
			props["imageId"], props["fit"], props["tint"] = id, choice("contain", "cover", "stretch"), str
		}
		optional, order := schema{"bindings": schema{"$ref": "#/$defs/uiBindings"}}, []string{"bindings"}
		if kind == "button" {
			optional["onClick"] = schema{"$ref": "#/$defs/uiOnClick"}
			order = append(order, "onClick")
		}
		nodes = append(nodes, closedOptionalVariants(props, optional, order)...)
	}
	defs["uiNode"] = schema{"anyOf": nodes}
	defs["uiScreen"] = requiredObject(schema{"id": id, "name": str, "role": choice("title", "hud", "pause", "overlay"), "modal": boolean, "levels": schema{"type": "array", "items": id}, "root": id, "nodes": schema{"type": "array", "minItems": 1, "maxItems": gameUIMaxScreenNodes, "items": schema{"$ref": "#/$defs/uiNode"}}}, "id", "name", "role", "modal", "levels", "root", "nodes")
	ops := []schema{}
	for _, kind := range []string{"initialize", "referenceSize", "screenCreate", "screenReplace", "screenDelete", "nodeCreate", "nodeReplace", "nodeDelete", "buttonSet", "buttonClear"} {
		props := schema{"type": choice(kind)}
		keys := []string{"type"}
		add := func(key string, value schema) { props[key] = value; keys = append(keys, key) }
		switch kind {
		case "initialize", "referenceSize":
			add("referenceSize", vector("integer", 2, 1, 4096))
		case "screenCreate", "screenReplace":
			add("screen", schema{"$ref": "#/$defs/uiScreen"})
		case "screenDelete":
			add("screenId", id)
		case "nodeCreate", "nodeReplace":
			add("screenId", id)
			add("node", schema{"$ref": "#/$defs/uiNode"})
		case "nodeDelete", "buttonClear", "buttonSet":
			add("screenId", id)
			add("nodeId", id)
			if kind == "buttonSet" {
				add("onClick", schema{"$ref": "#/$defs/uiOnClick"})
			}
		}
		ops = append(ops, requiredObject(props, keys...))
	}
	patch := requiredObject(schema{"uiVersion": schema{"type": []string{"integer", "null"}, "enum": []any{2, 3, 4, 5, 6, nil}}, "operations": schema{"type": "array", "maxItems": gameUIAIMaxOperations, "items": schema{"anyOf": ops}}}, "uiVersion", "operations")
	base["properties"].(schema)["gameUIEdits"] = schema{"anyOf": []schema{patch, {"type": "null"}}}
	base["required"] = append(base["required"].([]string), "gameUIEdits")
}

func gameUIAICompositeGetSchema() schema {
	str := schema{"type": "string"}
	scalar := schema{"anyOf": []schema{{"type": "number", "minimum": -1e6, "maximum": 1e6}, {"type": "string", "maxLength": 160}}}
	kind := func(value string) schema { return schema{"type": "string", "enum": []string{value}} }
	leaf := schema{"anyOf": []schema{
		scalar,
		requiredObject(schema{"kind": kind("literal"), "value": scalar}, "kind", "value"),
		requiredObject(schema{"kind": kind("variable"), "variable": str}, "kind", "variable"),
		{"$ref": "#/$defs/uiCompositeGet"},
	}}
	return requiredObject(schema{
		"kind": kind("operation"),
		"op":   kind("get"),
		"args": schema{"type": "array", "minItems": 2, "maxItems": 2, "items": leaf},
	}, "kind", "op", "args")
}

func gameUIAIActionSchema(action7 schema) schema {
	variants := action7["anyOf"].([]schema)
	copy := make([]schema, len(variants))
	for i, action := range variants {
		props, ok := action["properties"].(schema)
		if !ok {
			copy[i] = action
			continue
		}
		if schemaStringEnumContains(props["type"], "if") {
			// UI actions use a separate recursive schema so project calls inside
			// conditional branches get the same composite-get argument support.
			projectProps := make(schema, len(props))
			for key, value := range props {
				projectProps[key] = value
			}
			for _, branchName := range []string{"then", "else"} {
				branch, ok := props[branchName].(schema)
				if !ok {
					continue
				}
				branchCopy := make(schema, len(branch))
				for key, value := range branch {
					branchCopy[key] = value
				}
				items, ok := branch["items"].(schema)
				if !ok {
					continue
				}
				itemsCopy := make(schema, len(items))
				for key, value := range items {
					itemsCopy[key] = value
				}
				itemsCopy["$ref"] = "#/$defs/uiAction7"
				branchCopy["items"] = itemsCopy
				projectProps[branchName] = branchCopy
			}
			projectAction := make(schema, len(action))
			for key, value := range action {
				projectAction[key] = value
			}
			projectAction["properties"] = projectProps
			copy[i] = projectAction
			continue
		}
		if !schemaStringEnumContains(props["type"], "call") {
			copy[i] = action
			continue
		}
		if _, projectCall := props["scope"]; !projectCall {
			copy[i] = action
			continue
		}
		argumentValue := schema{"anyOf": []schema{{"$ref": "#/$defs/lifecycleValue"}, {"$ref": "#/$defs/uiCompositeGet"}}}
		arguments := schema{"type": "array", "maxItems": logicMaxParameters, "items": requiredObject(schema{
			"parameter": schema{"type": "string"}, "value": argumentValue,
		}, "parameter", "value")}
		projectProps := make(schema, len(props))
		for key, value := range props {
			projectProps[key] = value
		}
		projectProps["arguments"] = arguments
		projectAction := make(schema, len(action))
		for key, value := range action {
			projectAction[key] = value
		}
		projectAction["properties"] = projectProps
		copy[i] = projectAction
	}
	return schema{"anyOf": copy}
}

func schemaStringEnumContains(value any, want string) bool {
	switch values := value.(type) {
	case schema:
		switch enum := values["enum"].(type) {
		case []string:
			for _, value := range enum {
				if value == want {
					return true
				}
			}
		case []any:
			for _, value := range enum {
				if value == want {
					return true
				}
			}
		}
	}
	return false
}

const gameUIAIInstructions = `
게임 UI는 현재 장면과 별도 프로젝트 공용 자료입니다. 게임 UI 제작 문맥의 available이 false이면 gameUIEdits:null을 반환하세요. 변경하지 않을 때도 null이며 누락/null은 보존, operations:[]는 무변경입니다. 이미지 PNG·base64·파일 경로·URL·자격 증명은 생성하거나 보내지 말고 문맥 images의 실제 imageId만 참조하세요. 새 이미지가 필요하면 앱의 PNG 가져오기를 안내하고 기존 자료를 유지합니다.
gameUIEdits는 {uiVersion:null,2,3,4,5 또는 6,operations:[...]}입니다. 버튼 동작은 UI2 이상, stringList 텍스트 바인딩은 UI3, 대화 페이지 이동은 UI4, boolean 조건 분기는 UI5가 필요합니다. UI6은 텍스트 번역 리소스에 사용합니다. 새 기능을 추가하면 대응 uiVersion과 실제 화면 변경을 함께 보내 기존 동작을 보존하세요. initialize/referenceSize 작업은 {type,referenceSize:[너비,높이]}, screenCreate/screenReplace는 {type,screen:전체화면}, screenDelete는 {type,screenId}, nodeCreate/nodeReplace는 {type,screenId,node:전체요소}, nodeDelete/buttonClear는 {type,screenId,nodeId}, buttonSet은 {type,screenId,nodeId,onClick}입니다. 화면 생성은 UI가 없으면1280x720 UI1을 만듭니다. 다른 크기는 먼저 initialize하세요. initialize는 기존 UI를 초기화하지 않습니다. referenceSize는 모든 루트 크기를 함께 변경하고 자식 크기는 보존합니다.
screenReplace/nodeReplace는 완전 교체이므로 관계없는 요소·레이아웃·바인딩·onClick을 그대로 보존하세요. 요소 ID는 안정적으로 유지하고 버튼만 바꾸려면 buttonSet/buttonClear를 쓰세요. screenCreate/Replace/Delete는 같은 화면당1번, nodeCreate/Replace/Delete는 같은 요소당1번, buttonSet/Clear는 같은 버튼당1번, 기준 크기는1번입니다. 화면 전체 변경→요소 전체 변경→버튼 동작 순서를 지키고, 부모/화면 생성을 사용보다 먼저 작성합니다. 동작을 변경한 버튼을 뒤에서 전체 교체/삭제할 수 없습니다. nodeDelete는 루트 삭제와 자식이 남는 부모 삭제를 거절하며 하위 트리를 자동 삭제하지 않습니다. 자식을 먼저 삭제/이동하거나 screenDelete를 사용하세요. 최종 전체 자료를 검증합니다. 작업128개·UTF-8 JSON1MiB·화면16개·전체요소512개·화면요소256개·계층깊이16 한도를 지키세요.
화면은 id,name,role(title/hud/pause/overlay),modal,levels(빈 배열=모든 레벨),root,nodes입니다. root는 부모 없는 container이고 rect anchor/pivot/position=[0,0],size=기준화면크기입니다. 모든 요소는 id,name,type,parent,rect,visible,enabled,hitTest(auto/none)가 필요합니다. container는 layout(canvas/row/column),gap,padding[좌,상,우,하],clip,background, text/button은 text,fontSize(8..96),color,align(left/center/right),wrap, button은 추가 background, image는 imageId,fit(contain/cover/stretch),tint를 가집니다. 색은 #RRGGBBAA이며 row/column의 자식 anchor/pivot/position은 [0,0]입니다. bindings의 text/visible/enabled는 {variable,type,fallback}이며 없는 항목은 생략하고 null을 쓰지 마세요. text는 boolean/number/string 또는 stringList를 사용할 수 있습니다. stringList는 string 배열 최대 8개이며 UI에서 줄바꿈해 표시합니다. visible/enabled는 boolean만 지원합니다.
버튼 무동작 기본값은 onClick 생략입니다. 일반 onClick을 처음 추가하면 uiVersion:2, 대화 페이지 이동을 추가하면 uiVersion:4, 조건 분기를 추가하면 uiVersion:5를 실제 화면 변경과 함께 명시하세요. UI1을 읽거나 무관한 장면 변경으로 승격하지 마세요. 기존 UI2~UI6은 낮추지 않습니다. UI6 번역을 새로 입력·삭제할 때는 전용 작성기를 사용하세요. AI의 같은 ID text/button 교체는 기존 translations locale map을 자동 보존합니다. stringList는 문자열 배열 최대 8개, 항목당 120자이며 텍스트 위젯에 줄바꿈해 표시합니다. onClick은 {kind:intent,intent:newGame/pause/resume/restart/returnToTitle}, {kind:screen,screenId:모달pause화면ID}, {kind:branch,variable:boolean game/level 변수 참조,trueScreenId:참 화면ID,falseScreenId:거짓 화면ID} 또는 {kind:actions,actions:[공개행동1..16개]}입니다. 분기 조건 변수는 모든 적용 레벨에서 실제 boolean으로 선언되어야 하고 level 변수는 명시적 levels가 필요합니다. 두 대상은 서로 다른 적용 가능한 모달 pause 화면이어야 합니다. 화면 이동 대상은 모든 적용 레벨에서 사용할 수 있는 모달 pause 화면이어야 합니다. 화면 이동은 일시 정지 상태에서 지정한 화면만 보이며 재개 intent로 닫습니다. return은 함수 밖 UI에서 금지, UI에는 암묵 event/parameter/local 문맥이 없습니다. 공용 함수·프리팹은 공개 ID/입력만 사용하고 내부 실행 ID는 금지합니다.
actions는 모든 적용 레벨에서 검증합니다. levels가 빈 화면은 game 변수와 공용 함수만 참조하고 실제 각 레벨에 game 변수 선언이 있어야 합니다. 레벨 변수/액터/함수/신호/포탈은 명시적 levels와 각 레벨의 실제 공개 선언이 필요합니다. 신호는 실제 선언된 none/scalar만, 포탈은 현재와 다른 실제 레벨 및 공개 도착 관문만 허용합니다. 화면 표시 바인딩의 fallback을 행동 변수 선언으로 착각하지 마세요. 같은 요청의 현재 장면 logic·projectFunctions·gameUIEdits는 한 후보로 저장/되돌리기하므로 필요한 선언과 버튼을 함께 작성하세요. 다른 적용 레벨에서 없는 선언은 만들었다고 주장하지 말고 적용 레벨을 정확히 한정하세요. UI 프로젝트13의 제품 플레이/내보내기 제한은 아직 유지됩니다. 소스 작성 성공을 실제 게임 실행/배포 완료로 설명하지 마세요.
`

const gameUIAICompositeArgumentInstructions = `
UI 버튼에서 array/map/record 프로젝트 함수 매개변수에는 매개변수 typeSchema와 같은 descriptor를 가진 game/level 변수나 그 descriptor와 일치하는 복합값 get 결과를 전달할 수 있습니다. descriptor가 명시된 array/map을 대상으로 map→map→array처럼 get을 중첩하고 각 literal key/index의 타입을 맞추세요. 각 중간 get은 array/map이어야 하며 최종 결과의 array/map/record descriptor는 매개변수와 정확히 같아야 합니다. 직접 composite literal은 이 structured-output 경로에서 지원하지 않으므로 생성하지 마세요. scalar get, 다른 collection 연산, level 함수 호출은 이 UI 복합 인자 경로에서 지원하지 않습니다. parameter ID마다 argument를 한 번만 지정하고 함수 인자·지역값·event 문맥을 버튼 안에서 직접 참조하지 마세요. 화면의 모든 적용 레벨에서 key/index와 변수 참조가 유효해야 합니다.
`
