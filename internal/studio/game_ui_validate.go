package studioapp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

var gameUIColorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{8}$`)
var gameUILocalePattern = regexp.MustCompile(`^[a-z]{2,3}(?:-[A-Z][a-z]{3})?(?:-(?:[A-Z]{2}|[0-9]{3}))?$`)

const (
	gameUIStringListMaxItems         = 8
	gameUIStringListMaxItemRunes     = 120
	gameUIStringListMaxFallbackBytes = 8 << 10
	gameUITranslationsMaxLocales     = 8
	gameUITranslationsMaxNodeRunes   = 1024
	gameUITranslationsMaxScreenBytes = 64 << 10
)

// gameUIStringListVariable is the deliberately small part of the collection
// type system that can be shown in one text widget. General arrays/maps remain
// private to the behavior runtime; a journal must fit the existing frame and
// native text budgets without truncating entries.
func gameUIStringListVariable(variable LogicVariable) bool {
	return variable.Type == "array" && variable.Options == nil && variable.TypeSchema != nil &&
		variable.TypeSchema.Root.Kind == "array" && variable.TypeSchema.Root.Items != nil &&
		variable.TypeSchema.Root.Items.Kind == "string"
}

func parseGameUIStringList(raw []byte) ([]string, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || len(trimmed) > gameUIStringListMaxFallbackBytes || trimmed[0] != '[' {
		return nil, fmt.Errorf("문자열 목록 JSON을 확인하세요.")
	}
	if err := validateGameUIUnicode(trimmed); err != nil {
		return nil, fmt.Errorf("문자열 목록 JSON의 Unicode 문자를 확인하세요.")
	}
	var values []string
	if err := json.Unmarshal(trimmed, &values); err != nil || values == nil || len(values) > gameUIStringListMaxItems {
		return nil, fmt.Errorf("문자열 목록은 8개 이하의 배열이어야 합니다.")
	}
	for _, value := range values {
		if !utf8.ValidString(value) || utf8.RuneCountInString(value) > gameUIStringListMaxItemRunes {
			return nil, fmt.Errorf("목록 항목은 UTF-8 문자열 120자까지입니다.")
		}
	}
	if utf8.RuneCountInString(strings.Join(values, "\n")) > 1024 {
		return nil, fmt.Errorf("목록을 한 UI 문구로 표시할 수 있는 길이를 초과했습니다.")
	}
	return values, nil
}

func validateGameUI(project GameProject) error {
	ui := project.UI
	if ui == nil {
		return nil
	}
	if project.Version < gameUIProjectVersion || !validGameUIVersion(ui.Version) {
		return fmt.Errorf("게임 UI에는 프로젝트 형식 13과 UI 형식 1~6이 필요합니다.")
	}
	for _, size := range ui.ReferenceSize {
		if size < 1 || size > 4096 {
			return fmt.Errorf("게임 UI 기준 크기는 각 변 정수 1~4096이어야 합니다.")
		}
	}
	if ui.Screens == nil || len(ui.Screens) > gameUIMaxScreens {
		return fmt.Errorf("게임 UI 화면에는 16개 이하의 배열이 필요합니다.")
	}
	images, err := gameUIImageMetadata(ui)
	if err != nil {
		return err
	}
	game, err := project.gameStateCatalog()
	if err != nil {
		return err
	}
	levels := map[string]map[string]LogicVariable{}
	for _, level := range project.Levels {
		values := map[string]LogicVariable{}
		if level.Scene.Logic != nil {
			for _, variable := range level.Scene.Logic.Variables {
				if variable.Scope == "level" {
					values[variable.key()] = variable
				}
			}
		}
		levels[level.ID] = values
	}
	seen := map[string]bool{}
	nodes, bindings := 0, 0
	for _, screen := range ui.Screens {
		if seen[screen.ID] || !idPattern.MatchString(screen.ID) || !utf8.ValidString(screen.Name) || !validName(screen.Name) {
			return fmt.Errorf("게임 UI 화면 %q의 ID·이름·중복을 확인하세요.", screen.ID)
		}
		seen[screen.ID] = true
		if !slices.Contains([]string{"title", "hud", "pause", "overlay"}, screen.Role) || screen.Levels == nil {
			return fmt.Errorf("게임 UI 화면 %s의 역할과 레벨 목록을 확인하세요.", screen.ID)
		}
		selected := map[string]bool{}
		for _, id := range screen.Levels {
			if _, exists := levels[id]; !exists || selected[id] {
				return fmt.Errorf("게임 UI 화면 %s의 레벨 %q가 없거나 중복됩니다.", screen.ID, id)
			}
			selected[id] = true
		}
		if len(screen.Nodes) == 0 || len(screen.Nodes) > gameUIMaxScreenNodes || nodes+len(screen.Nodes) > gameUIMaxNodes {
			return fmt.Errorf("게임 UI 노드는 화면당 1~256개, 프로젝트 전체 512개까지입니다.")
		}
		nodes += len(screen.Nodes)
		if err := validateGameUIScreen(ui.Version, ui.ReferenceSize, screen, images, game, levels, &bindings); err != nil {
			return fmt.Errorf("게임 UI 화면 %s: %w", screen.ID, err)
		}
		if err := validateGameUIOnClicks(project, screen, game, levels); err != nil {
			return fmt.Errorf("게임 UI 화면 %s: %w", screen.ID, err)
		}
	}
	return nil
}

func validateGameUIScreen(uiVersion int, reference GameUIReferenceSize, screen GameUIScreen, images map[string]gameUIImageInfo, game map[string]LogicVariable, levels map[string]map[string]LogicVariable, bindings *int) error {
	nodes := map[string]GameUINode{}
	translationBytes := 0
	for _, node := range screen.Nodes {
		if _, exists := nodes[node.ID]; exists || !idPattern.MatchString(node.ID) || !utf8.ValidString(node.Name) || !validName(node.Name) {
			return fmt.Errorf("노드 %q의 ID·이름·중복을 확인하세요.", node.ID)
		}
		if err := validateGameUINode(node, images); err != nil {
			return fmt.Errorf("노드 %s: %w", node.ID, err)
		}
		if node.Translations != nil {
			if uiVersion < gameUILocalizationVersion {
				return fmt.Errorf("노드 %s의 번역에는 UI 형식 6이 필요합니다.", node.ID)
			}
			if len(node.Translations) == 0 || len(node.Translations) > gameUITranslationsMaxLocales {
				return fmt.Errorf("노드 %s의 번역 언어는 1~8개여야 합니다.", node.ID)
			}
			for locale, text := range node.Translations {
				if !gameUILocalePattern.MatchString(locale) || !utf8.ValidString(text) || utf8.RuneCountInString(text) > gameUITranslationsMaxNodeRunes {
					return fmt.Errorf("노드 %s의 언어 코드 또는 번역 문구를 확인하세요.", node.ID)
				}
				translationBytes += len(text)
			}
		}
		if translationBytes > gameUITranslationsMaxScreenBytes {
			return fmt.Errorf("번역 문구는 화면당 UTF-8 64 KiB까지 저장할 수 있습니다.")
		}
		nodes[node.ID] = node
	}
	root, exists := nodes[screen.Root]
	if !exists || root.Type != "container" || root.Parent != "" {
		return fmt.Errorf("root는 부모 없는 Container 노드여야 합니다.")
	}
	zero := GameUIVec2{}
	if root.Rect.Anchor != zero || root.Rect.Pivot != zero || root.Rect.Position != zero || root.Rect.Size != (GameUIVec2{float64(reference[0]), float64(reference[1])}) {
		return fmt.Errorf("루트 rect는 anchor·pivot·position [0,0], size 기준 크기여야 합니다.")
	}
	for _, node := range screen.Nodes {
		if node.ID != screen.Root {
			parent, exists := nodes[node.Parent]
			if !exists || parent.Type != "container" {
				return fmt.Errorf("노드 %s의 부모 Container가 없습니다.", node.ID)
			}
			if parent.Layout != "canvas" && (node.Rect.Anchor != zero || node.Rect.Pivot != zero || node.Rect.Position != zero) {
				return fmt.Errorf("노드 %s: row/column 자식의 anchor·pivot·position은 [0,0]이어야 합니다.", node.ID)
			}
		}
		visited := map[string]bool{}
		for id := node.ID; ; {
			if visited[id] || len(visited) >= gameUIMaxDepth {
				return fmt.Errorf("노드 %s의 부모 순환 또는 깊이 16 한도를 확인하세요.", node.ID)
			}
			visited[id] = true
			if id == screen.Root {
				break
			}
			parent, exists := nodes[id]
			if !exists || parent.Parent == "" {
				return fmt.Errorf("노드 %s가 root에 연결되지 않았습니다.", node.ID)
			}
			id = parent.Parent
		}
		if node.Bindings == nil {
			continue
		}
		for _, slot := range []struct {
			name  string
			value *GameUIBinding
		}{{"text", node.Bindings.Text}, {"visible", node.Bindings.Visible}, {"enabled", node.Bindings.Enabled}} {
			if slot.value == nil {
				continue
			}
			*bindings++
			if *bindings > gameUIMaxBindings {
				return fmt.Errorf("게임 UI 바인딩은 프로젝트 전체 256개까지입니다.")
			}
			if slot.name == "text" && node.Type != "text" && node.Type != "button" || slot.name != "text" && slot.value.Type != "boolean" {
				return fmt.Errorf("노드 %s의 %s 바인딩 대상·타입을 확인하세요.", node.ID, slot.name)
			}
			if err := validateGameUIBinding(uiVersion, *slot.value, screen.Levels, game, levels); err != nil {
				return fmt.Errorf("노드 %s의 %s 바인딩: %w", node.ID, slot.name, err)
			}
		}
	}
	return nil
}

func validateGameUINode(node GameUINode, images map[string]gameUIImageInfo) error {
	// Programmatically constructed nodes obey the same tagged-union shape as
	// imported documents, including absent versus explicit zero/false values.
	required, err := gameUINodeFields(node.Type)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(node)
	if err != nil {
		return err
	}
	if err := gameUIObject(raw, gameUINodeAllowed(node.Type, required), required); err != nil {
		return err
	}
	if node.OnClick != nil {
		if err := validateGameUIOnClickShape(*node.OnClick); err != nil {
			return err
		}
	}
	if node.Translations != nil && (node.Type != "text" && node.Type != "button") {
		return fmt.Errorf("translations는 Text 또는 Button에서만 사용할 수 있습니다.")
	}
	if !slices.Contains([]string{"auto", "none"}, node.HitTest) {
		return fmt.Errorf("hitTest는 auto 또는 none이어야 합니다.")
	}
	for _, pair := range []struct {
		value    GameUIVec2
		min, max float64
	}{
		{node.Rect.Anchor, 0, 1}, {node.Rect.Pivot, 0, 1}, {node.Rect.Position, -16384, 16384}, {node.Rect.Size, 0, 8192},
	} {
		for _, value := range pair.value {
			if !within(value, pair.min, pair.max) {
				return fmt.Errorf("rect 좌표의 범위를 확인하세요.")
			}
		}
	}
	switch node.Type {
	case "container":
		if !slices.Contains([]string{"canvas", "row", "column"}, node.Layout) || !within(*node.Gap, 0, 1024) || !gameUIColorPattern.MatchString(node.Background) {
			return fmt.Errorf("Container의 layout·gap·background를 확인하세요.")
		}
		for _, n := range *node.Padding {
			if !within(n, 0, 1024) {
				return fmt.Errorf("Container padding은 0~1024여야 합니다.")
			}
		}
	case "text", "button":
		if !utf8.ValidString(*node.Text) || utf8.RuneCountInString(*node.Text) > 1024 || *node.FontSize < 8 || *node.FontSize > 96 || !gameUIColorPattern.MatchString(node.Color) || !slices.Contains([]string{"left", "center", "right"}, node.Align) {
			return fmt.Errorf("텍스트 내용·fontSize·color·align을 확인하세요.")
		}
		if node.Type == "button" && !gameUIColorPattern.MatchString(node.Background) {
			return fmt.Errorf("Button background를 확인하세요.")
		}
	case "image":
		if _, exists := images[node.ImageID]; !exists || !slices.Contains([]string{"contain", "cover", "stretch"}, node.Fit) || !gameUIColorPattern.MatchString(node.Tint) {
			return fmt.Errorf("Image의 imageId·fit·tint를 확인하세요.")
		}
	}
	return nil
}

func validateGameUIBinding(uiVersion int, binding GameUIBinding, selected []string, game map[string]LogicVariable, levels map[string]map[string]LogicVariable) error {
	scope, _, valid := gameUIVariableKey(binding.Variable)
	if !valid || !slices.Contains([]string{"boolean", "number", "string", "stringList"}, binding.Type) || !utf8.Valid(binding.Fallback) {
		return fmt.Errorf("game/level 직접 변수 키와 boolean/number/string/stringList 타입을 확인하세요.")
	}
	if binding.Type == "stringList" {
		if uiVersion < gameUIStringListVersion {
			return fmt.Errorf("문자열 목록 바인딩에는 UI 형식 3이 필요합니다.")
		}
		if _, err := parseGameUIStringList(binding.Fallback); err != nil {
			return err
		}
	} else {
		var fallback any
		if json.Unmarshal(binding.Fallback, &fallback) != nil {
			return fmt.Errorf("fallback JSON 값을 확인하세요.")
		}
		validFallback := false
		switch value := fallback.(type) {
		case bool:
			validFallback = binding.Type == "boolean"
		case float64:
			validFallback = binding.Type == "number" && !math.IsNaN(value) && !math.IsInf(value, 0)
		case string:
			validFallback = binding.Type == "string" && utf8.ValidString(value) && utf8.RuneCountInString(value) <= 160
		}
		if !validFallback {
			return fmt.Errorf("fallback 타입·유한 수·문자열 160자 한도를 확인하세요.")
		}
	}
	check := func(definition LogicVariable, exists bool) error {
		matches := exists && definition.Type == binding.Type && definition.Options == nil
		if binding.Type == "stringList" {
			matches = exists && gameUIStringListVariable(definition)
		}
		if !matches {
			return fmt.Errorf("변수 %q의 선언·타입을 확인하세요. text는 scalar 또는 문자열 목록, 표시/활성화는 boolean만 지원합니다.", binding.Variable)
		}
		return nil
	}
	if scope == "game" {
		definition, exists := game[binding.Variable]
		return check(definition, exists)
	}
	if len(selected) == 0 {
		return fmt.Errorf("level 변수 바인딩에는 화면의 명시적 levels 목록이 필요합니다.")
	}
	for _, level := range selected {
		definition, exists := levels[level][binding.Variable]
		if err := check(definition, exists); err != nil {
			return fmt.Errorf("레벨 %s: %w", level, err)
		}
	}
	return nil
}
