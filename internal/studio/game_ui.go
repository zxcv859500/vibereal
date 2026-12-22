package studioapp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"vibereal.studio/editor/internal/enginewire"
)

const (
	gameUIProjectVersion                  = 13
	gameComponentTypesVersion             = 17
	gameProjectAssetSourceVersion         = 18
	gameProjectMeshAttributesVersion      = 19
	gameProjectTypedAssetsVersion         = 20
	gameProjectBaseColorAssetsVersion     = 21
	gameProjectAssetBundleFoldersVersion  = 22
	gameProjectAudioAssetsVersion         = 23
	gameProjectCameraModeVersion          = 24
	gameProjectPBRMaterialVersion         = 25
	gameProjectPBRTextureMapsVersion      = 26
	gameProjectPBRAlphaModeVersion        = 27
	gameProjectAuthoredLightsVersion      = 28
	gameProjectSkeletalAnimationVersion   = 29
	gameProjectAnimationControllerVersion = 30
	gameProjectAnimationEventsVersion     = 31
	gameProjectUpperBodyLayersVersion     = 32
	gameProjectRootMotionVersion          = 33
	gameProjectNavigationVersion          = 34
	gameProjectAssetTagsVersion           = 35
	gameProjectAssetProvenanceVersion     = 36
	gameProjectHingeVersion               = 37
	gameProjectFormatVersion              = gameProjectHingeVersion
	maxAnimationEventMarkers              = 16
	gameUIVersion                         = 1
	gameUIActionsVersion                  = 2
	gameUIStringListVersion               = 3
	gameUIScreenNavigationVersion         = 4
	gameUIConditionalNavigationVersion    = 5
	gameUILocalizationVersion             = 6
	gameUIMaxClickActions                 = 16
	gameUIMaxScreens                      = 16
	gameUIMaxNodes                        = 512
	gameUIMaxScreenNodes                  = 256
	gameUIMaxDepth                        = 16
	gameUIMaxBindings                     = 256
	gameUIMaxImages                       = 64
	gameUIMaxImageBytes                   = 4 << 20
	gameUIMaxRGBABytes                    = 32 << 20
)

func validGameUIVersion(version int) bool {
	return version >= gameUIVersion && version <= gameUILocalizationVersion
}

// Project file envelopes use versions 14–24. Format 17 adds component types;
// format 18 adds optional authoring-only OBJ source retention; format 19 adds
// optional mesh normals and texture coordinates; format 20 adds typed project
// assets, starting with portable PNG image assets; format 21 adds project-local
// base-color image references and the source convention for mesh UV origins;
// format 22 adds portable per-asset storage folders for project bundles;
// format 23 adds bounded, project-local PCM WAV audio assets; format 24 adds
// an authored default camera mode for standalone HTML games; format 25 adds
// roughness and metalness settings to static mesh assets; format 26 adds
// normal and packed metal-roughness texture references; format 27 adds
// base-color texture alpha modes and the MASK cutoff; format 28 adds authored
// directional, point, and spot light components; format 29 adds embedded
// glTF skeletal mesh data and named animation clips; format 30 adds
// state-driven idle/move/attack clip transitions; format 31 adds authored
// attack-clip signal markers; format 32 adds upper-body attack layers and
// format 33 adds root-motion extraction synchronized to fixed-step physics;
// format 34 adds bounded controller path navigation actions.
func validGameProjectCoreVersion(version int) bool {
	return version >= 1 && version <= gameUIProjectVersion || version >= gameComponentTypesVersion && version <= gameProjectFormatVersion
}

func validStoredGameProjectCoreVersion(version int) bool {
	return version >= 3 && version <= gameUIProjectVersion || version >= gameComponentTypesVersion && version <= gameProjectFormatVersion
}

// GameUI is authored project data. Runtime focus, activation and input state
// are deliberately absent; scene edits must preserve this shared library.
type GameUI struct {
	Version       int                 `json:"version"`
	ReferenceSize GameUIReferenceSize `json:"referenceSize"`
	Images        []GameUIImage       `json:"images"`
	Screens       []GameUIScreen      `json:"screens"`
}

type GameUIReferenceSize [2]int
type GameUIVec2 [2]float64
type GameUIPadding [4]float64

type GameUIImage struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	PNG  string `json:"png"`
}

type GameUIScreen struct {
	ID     string       `json:"id"`
	Name   string       `json:"name"`
	Role   string       `json:"role"`
	Modal  bool         `json:"modal"`
	Levels []string     `json:"levels"`
	Root   string       `json:"root"`
	Nodes  []GameUINode `json:"nodes"`
}

type GameUIRect struct {
	Anchor   GameUIVec2 `json:"anchor"`
	Pivot    GameUIVec2 `json:"pivot"`
	Position GameUIVec2 `json:"position"`
	Size     GameUIVec2 `json:"size"`
}

// Pointer fields retain the difference between absent and authored zero/false.
// Each node type has an exact required field set, checked before decoding.
type GameUINode struct {
	ID           string             `json:"id"`
	Name         string             `json:"name"`
	Type         string             `json:"type"`
	Parent       string             `json:"parent"`
	Rect         GameUIRect         `json:"rect"`
	Visible      bool               `json:"visible"`
	Enabled      bool               `json:"enabled"`
	HitTest      string             `json:"hitTest"`
	Layout       string             `json:"layout,omitempty"`
	Gap          *float64           `json:"gap,omitempty"`
	Padding      *GameUIPadding     `json:"padding,omitempty"`
	Clip         *bool              `json:"clip,omitempty"`
	Background   string             `json:"background,omitempty"`
	Text         *string            `json:"text,omitempty"`
	FontSize     *int               `json:"fontSize,omitempty"`
	Color        string             `json:"color,omitempty"`
	Align        string             `json:"align,omitempty"`
	Wrap         *bool              `json:"wrap,omitempty"`
	Translations GameUITranslations `json:"translations,omitempty"`
	ImageID      string             `json:"imageId,omitempty"`
	Fit          string             `json:"fit,omitempty"`
	Tint         string             `json:"tint,omitempty"`
	Bindings     *GameUIBindings    `json:"bindings,omitempty"`
	OnClick      *GameUIOnClick     `json:"onClick,omitempty"`
}

// Click data is a tagged union. Intent handling belongs to the game session;
// actions use the existing typed behavior language, never executable code.
type GameUIOnClick struct {
	Kind          string        `json:"kind"`
	Intent        string        `json:"intent,omitempty"`
	ScreenID      string        `json:"screenId,omitempty"`
	Variable      string        `json:"variable,omitempty"`
	TrueScreenID  string        `json:"trueScreenId,omitempty"`
	FalseScreenID string        `json:"falseScreenId,omitempty"`
	Actions       []LogicAction `json:"actions,omitempty"`
}

func (v *GameUIOnClick) UnmarshalJSON(data []byte) error {
	var head struct{ Kind string }
	if err := json.Unmarshal(data, &head); err != nil {
		return err
	}
	fields := ""
	switch head.Kind {
	case "intent":
		fields = "kind intent"
	case "screen":
		fields = "kind screenId"
	case "branch":
		fields = "kind variable trueScreenId falseScreenId"
	case "actions":
		fields = "kind actions"
	default:
		return errors.New("버튼 연결은 intent, screen, branch 또는 actions여야 합니다.")
	}
	type wire GameUIOnClick
	var next wire
	if err := decodeGameUI(data, &next, fields, fields); err != nil {
		return err
	}
	if next.Kind == "intent" && !slices.Contains([]string{"newGame", "pause", "resume", "restart", "returnToTitle"}, next.Intent) {
		return errors.New("지원하지 않는 게임 UI 전용 동작입니다.")
	}
	if next.Kind == "screen" && !idPattern.MatchString(next.ScreenID) {
		return errors.New("대화 페이지 이동에는 대상 화면 ID가 필요합니다.")
	}
	if _, _, valid := gameUIVariableKey(next.Variable); next.Kind == "branch" && (!valid || !idPattern.MatchString(next.TrueScreenID) || !idPattern.MatchString(next.FalseScreenID)) {
		return errors.New("조건 분기에는 변수와 참/거짓 대화 페이지 ID가 필요합니다.")
	}
	if next.Kind == "branch" && next.TrueScreenID == next.FalseScreenID {
		return errors.New("조건 분기는 참·거짓에 서로 다른 대화 페이지가 필요합니다.")
	}
	if next.Kind == "actions" && (len(next.Actions) == 0 || len(next.Actions) > gameUIMaxClickActions) {
		return errors.New("버튼 행동 목록에는 1~16개의 기존 행동이 필요합니다.")
	}
	*v = GameUIOnClick(next)
	return nil
}

type GameUIBindings struct {
	Text    *GameUIBinding `json:"text,omitempty"`
	Visible *GameUIBinding `json:"visible,omitempty"`
	Enabled *GameUIBinding `json:"enabled,omitempty"`
}

type GameUIBinding struct {
	Variable string          `json:"variable"`
	Type     string          `json:"type"`
	Fallback json.RawMessage `json:"fallback"`
}

// GameUITranslations keeps locale keys dynamic while still rejecting duplicate
// JSON keys before encoding/json can silently collapse them.
type GameUITranslations map[string]string

func (v *GameUITranslations) UnmarshalJSON(data []byte) error {
	if _, err := enginewire.Object(data, "", ""); err != nil {
		return err
	}
	var next map[string]string
	if err := json.Unmarshal(data, &next); err != nil || next == nil {
		return errors.New("게임 UI 번역은 언어 코드별 문자열 객체여야 합니다.")
	}
	*v = next
	return nil
}

func gameUIObject(data []byte, allowed, required string) error {
	if err := validateGameUIUnicode(data); err != nil {
		return err
	}
	fields, err := enginewire.Object(data, allowed, required)
	if err != nil {
		return err
	}
	for name, raw := range fields {
		if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
			return fmt.Errorf("게임 UI 속성 %q에는 null을 사용할 수 없습니다.", name)
		}
	}
	return nil
}

// encoding/json replaces malformed UTF-8 and lone UTF-16 surrogate escapes.
// Authored UI must reject those inputs instead of silently changing text/IDs.
func validateGameUIUnicode(data []byte) error {
	if !utf8.Valid(data) {
		return errors.New("게임 UI JSON은 올바른 UTF-8이어야 합니다.")
	}
	word := func(offset int) (uint16, bool) {
		if offset+4 > len(data) {
			return 0, false
		}
		var result uint16
		for _, b := range data[offset : offset+4] {
			result <<= 4
			switch {
			case b >= '0' && b <= '9':
				result |= uint16(b - '0')
			case b >= 'a' && b <= 'f':
				result |= uint16(b - 'a' + 10)
			case b >= 'A' && b <= 'F':
				result |= uint16(b - 'A' + 10)
			default:
				return 0, false
			}
		}
		return result, true
	}
	quoted := false
	for i := 0; i < len(data); i++ {
		if data[i] == '"' {
			quoted = !quoted
			continue
		}
		if !quoted || data[i] != '\\' {
			continue
		}
		i++
		if i >= len(data) || data[i] != 'u' {
			continue
		}
		value, ok := word(i + 1)
		if !ok {
			return errors.New("게임 UI Unicode escape를 확인하세요.")
		}
		i += 4
		if value >= 0xd800 && value <= 0xdbff {
			if i+6 >= len(data) || data[i+1] != '\\' || data[i+2] != 'u' {
				return errors.New("게임 UI 문자열의 surrogate 쌍을 확인하세요.")
			}
			low, valid := word(i + 3)
			if !valid || low < 0xdc00 || low > 0xdfff {
				return errors.New("게임 UI 문자열의 surrogate 쌍을 확인하세요.")
			}
			i += 6
		} else if value >= 0xdc00 && value <= 0xdfff {
			return errors.New("게임 UI 문자열에 단독 low surrogate가 있습니다.")
		}
	}
	return nil
}

func decodeGameUI(data []byte, value any, allowed, required string) error {
	if err := gameUIObject(data, allowed, required); err != nil {
		return err
	}
	return json.Unmarshal(data, value)
}

func (v *GameUI) UnmarshalJSON(data []byte) error {
	type wire GameUI
	var next wire
	if err := decodeGameUI(data, &next, "version referenceSize images screens", "version referenceSize images screens"); err != nil {
		return err
	}
	for _, screen := range next.Screens {
		for _, node := range screen.Nodes {
			if node.Translations != nil && (next.Version < gameUILocalizationVersion || node.Type != "text" && node.Type != "button") {
				return errors.New("Game UI 번역은 텍스트·버튼 요소의 형식 6 리소스여야 합니다.")
			}
			if node.OnClick != nil && next.Version < gameUIActionsVersion {
				return errors.New("버튼 연결에는 명시적인 UI 형식 2 이상이 필요합니다.")
			}
			if node.OnClick != nil && node.OnClick.Kind == "screen" && next.Version < gameUIScreenNavigationVersion {
				return errors.New("대화 페이지 이동에는 명시적인 UI 형식 4가 필요합니다.")
			}
			if node.OnClick != nil && node.OnClick.Kind == "branch" && next.Version < gameUIConditionalNavigationVersion {
				return errors.New("조건 대화 분기에는 명시적인 UI 형식 5가 필요합니다.")
			}
		}
	}
	*v = GameUI(next)
	return nil
}

func decodeGameUIArray(data []byte, value any, length int) error {
	var items []json.RawMessage
	if err := json.Unmarshal(data, &items); err != nil || len(items) != length {
		return fmt.Errorf("게임 UI 좌표에는 정확히 %d개 값이 필요합니다.", length)
	}
	for _, item := range items {
		if bytes.Equal(bytes.TrimSpace(item), []byte("null")) {
			return errors.New("게임 UI 좌표에 null을 사용할 수 없습니다.")
		}
	}
	return json.Unmarshal(data, value)
}

func (v *GameUIReferenceSize) UnmarshalJSON(data []byte) error {
	var next [2]int
	if err := decodeGameUIArray(data, &next, 2); err != nil {
		return err
	}
	*v = next
	return nil
}

func (v *GameUIVec2) UnmarshalJSON(data []byte) error {
	var next [2]float64
	if err := decodeGameUIArray(data, &next, 2); err != nil {
		return err
	}
	*v = next
	return nil
}

func (v *GameUIPadding) UnmarshalJSON(data []byte) error {
	var next [4]float64
	if err := decodeGameUIArray(data, &next, 4); err != nil {
		return err
	}
	*v = next
	return nil
}

func (v *GameUIImage) UnmarshalJSON(data []byte) error {
	type wire GameUIImage
	var next wire
	if err := decodeGameUI(data, &next, "id name png", "id name png"); err != nil {
		return err
	}
	*v = GameUIImage(next)
	return nil
}

func (v *GameUIScreen) UnmarshalJSON(data []byte) error {
	type wire GameUIScreen
	var next wire
	if err := decodeGameUI(data, &next, "id name role modal levels root nodes", "id name role modal levels root nodes"); err != nil {
		return err
	}
	*v = GameUIScreen(next)
	return nil
}

func (v *GameUIRect) UnmarshalJSON(data []byte) error {
	type wire GameUIRect
	var next wire
	if err := decodeGameUI(data, &next, "anchor pivot position size", "anchor pivot position size"); err != nil {
		return err
	}
	*v = GameUIRect(next)
	return nil
}

func gameUINodeFields(kind string) (string, error) {
	common := "id name type parent rect visible enabled hitTest"
	switch kind {
	case "container":
		return common + " layout gap padding clip background", nil
	case "text":
		return common + " text fontSize color align wrap", nil
	case "button":
		return common + " text fontSize color align wrap background", nil
	case "image":
		return common + " imageId fit tint", nil
	default:
		return "", fmt.Errorf("지원하지 않는 게임 UI 노드 종류 %q입니다.", kind)
	}
}

func (v *GameUINode) UnmarshalJSON(data []byte) error {
	var head struct{ Type string }
	if err := json.Unmarshal(data, &head); err != nil {
		return err
	}
	required, err := gameUINodeFields(head.Type)
	if err != nil {
		return err
	}
	type wire GameUINode
	var next wire
	if err := decodeGameUI(data, &next, gameUINodeAllowed(head.Type, required), required); err != nil {
		return err
	}
	*v = GameUINode(next)
	return nil
}

func gameUINodeAllowed(kind, required string) string {
	allowed := required + " bindings"
	if kind == "text" || kind == "button" {
		allowed += " translations"
	}
	if kind == "button" {
		allowed += " onClick"
	}
	return allowed
}

func (v *GameUIBindings) UnmarshalJSON(data []byte) error {
	type wire GameUIBindings
	var next wire
	if err := decodeGameUI(data, &next, "text visible enabled", ""); err != nil {
		return err
	}
	*v = GameUIBindings(next)
	return nil
}

func (v *GameUIBinding) UnmarshalJSON(data []byte) error {
	type wire GameUIBinding
	var next wire
	if err := decodeGameUI(data, &next, "variable type fallback", "variable type fallback"); err != nil {
		return err
	}
	*v = GameUIBinding(next)
	return nil
}

func cloneGameUI(source *GameUI) *GameUI {
	if source == nil {
		return nil
	}
	next := *source
	next.Images = slices.Clone(source.Images)
	next.Screens = slices.Clone(source.Screens)
	for i := range next.Screens {
		screen := &next.Screens[i]
		screen.Levels = slices.Clone(screen.Levels)
		screen.Nodes = slices.Clone(screen.Nodes)
		for j := range screen.Nodes {
			n := &screen.Nodes[j]
			n.Gap, n.Padding, n.Clip = cloneGameUIPointer(n.Gap), cloneGameUIPointer(n.Padding), cloneGameUIPointer(n.Clip)
			n.Text, n.FontSize, n.Wrap = cloneGameUIPointer(n.Text), cloneGameUIPointer(n.FontSize), cloneGameUIPointer(n.Wrap)
			if n.Translations != nil {
				translations := make(GameUITranslations, len(n.Translations))
				for locale, value := range n.Translations {
					translations[locale] = value
				}
				n.Translations = translations
			}
			if n.OnClick != nil {
				click := *n.OnClick
				click.Actions = cloneActions(click.Actions)
				n.OnClick = &click
			}
			if n.Bindings != nil {
				b := *n.Bindings
				for _, slot := range []**GameUIBinding{&b.Text, &b.Visible, &b.Enabled} {
					if *slot != nil {
						copy := **slot
						copy.Fallback = bytes.Clone(copy.Fallback)
						*slot = &copy
					}
				}
				n.Bindings = &b
			}
		}
	}
	return &next
}

func cloneGameUIPointer[T any](p *T) *T {
	if p == nil {
		return nil
	}
	copy := *p
	return &copy
}

func gameUIVariableKey(key string) (string, string, bool) {
	scope, id, ok := strings.Cut(key, ":")
	return scope, id, ok && (scope == "game" || scope == "level") && idPattern.MatchString(id)
}
