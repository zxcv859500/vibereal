package enginewire

import (
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"strings"
	"unicode/utf8"
)

// Project authoring13 and Scene12 are distinct capabilities. Runtime UI support
// is negotiated separately; product play/export admission remains the host policy.
const AuthoringProjectVersion = 13

type GameUIImageSize struct {
	Width     int   `json:"width"`
	Height    int   `json:"height"`
	FileBytes int   `json:"fileBytes"`
	RGBABytes int64 `json:"rgbaBytes"`
}

// This private job carries Go-validated UI, including compressed PNG carriers.
// PNG decoding and project declaration checks belong to the studio boundary;
// the isolated JS module validates the tree/layout and never decodes images.
type GameUIProjectionJob struct {
	Kind       string                     `json:"kind"`
	UI         json.RawMessage            `json:"ui"`
	ScreenID   string                     `json:"screenId"`
	Width      float64                    `json:"width"`
	Height     float64                    `json:"height"`
	Variables  map[string]json.RawMessage `json:"variables"`
	ImageSizes map[string]GameUIImageSize `json:"imageSizes"`
}

type GameUIProjection struct {
	ScreenID string            `json:"screenId"`
	Modal    bool              `json:"modal"`
	Width    float64           `json:"width"`
	Height   float64           `json:"height"`
	Scale    float64           `json:"scale"`
	Nodes    []json.RawMessage `json:"nodes"`
}

func ParseGameUIProjectionJob(raw []byte) (GameUIProjectionJob, error) {
	var job GameUIProjectionJob
	if len(raw) > MaxJobRequestBytes {
		return job, errors.New("게임 UI 작업의 요청 크기 한도를 초과했습니다.")
	}
	// Preserve the original bytes for typed decoding, but reject lone surrogate
	// escapes before encoding/json could silently replace them with U+FFFD.
	if _, err := PayloadJSON(json.RawMessage(raw)); err != nil {
		return job, err
	}
	props, err := Object(raw, "kind ui screenId width height variables imageSizes", "kind ui screenId width height variables imageSizes")
	if err != nil {
		return job, err
	}
	if err = json.Unmarshal(raw, &job); err != nil || job.Kind != "gameUIProjection" || !ValidID(job.ScreenID) || !uiFinite(job.Width, 1, 16384) || !uiFinite(job.Height, 1, 16384) {
		return job, errors.New("게임 UI 배치 작업의 종류·화면·뷰포트 크기를 확인하세요.")
	}
	ui, err := Object(job.UI, "version referenceSize images screens", "version referenceSize images screens")
	if err != nil {
		return job, err
	}
	var version int
	var reference []float64
	if json.Unmarshal(ui["version"], &version) != nil || version < 1 || version > 6 || json.Unmarshal(ui["referenceSize"], &reference) != nil || len(reference) != 2 || !uiFinite(reference[0], 1, 4096) || !uiFinite(reference[1], 1, 4096) || math.Trunc(reference[0]) != reference[0] || math.Trunc(reference[1]) != reference[1] {
		return job, errors.New("게임 UI 배치 작업의 자료 형식과 기준 크기를 확인하세요.")
	}
	images, err := lifecycleArray(ui["images"], 64)
	if err != nil {
		return job, err
	}
	if _, err := lifecycleArray(ui["screens"], 16); err != nil {
		return job, err
	}
	sizes, err := Object(props["imageSizes"], "", "")
	if err != nil || len(sizes) != len(images) {
		return job, errors.New("UI 이미지와 검증한 크기 목록이 일치하지 않습니다.")
	}
	seen := map[string]bool{}
	var fileBytes, rgbaBytes int64
	for _, rawImage := range images {
		var image struct{ ID, Name, PNG string }
		if err := Decode(rawImage, &image, "id name png", "id name png"); err != nil {
			return job, err
		}
		if !ValidID(image.ID) || seen[image.ID] || strings.TrimSpace(image.Name) == "" || utf8.RuneCountInString(image.Name) > 80 || image.PNG == "" || len(image.PNG) > 4*((4<<20)+2)/3 {
			return job, errors.New("UI 이미지 식별자·이름·PNG 자료를 확인하세요.")
		}
		seen[image.ID] = true
		var size GameUIImageSize
		if err := Decode(sizes[image.ID], &size, "width height fileBytes rgbaBytes", "width height fileBytes rgbaBytes"); err != nil {
			return job, err
		}
		if size.Width < 1 || size.Width > 2048 || size.Height < 1 || size.Height > 2048 || size.FileBytes < 1 || size.FileBytes > 4<<20 || size.RGBABytes != int64(size.Width)*int64(size.Height)*4 {
			return job, errors.New("UI 이미지 크기와 원본·RGBA 바이트 수를 확인하세요.")
		}
		fileBytes += int64(size.FileBytes)
		rgbaBytes += size.RGBABytes
	}
	if fileBytes > 4<<20 || rgbaBytes > 32<<20 {
		return job, errors.New("UI 이미지 원본 4 MiB·RGBA 32 MiB 합계 한도를 초과했습니다.")
	}
	if _, err := Object(props["variables"], "", ""); err != nil {
		return job, err
	}
	if err := ValidateGameUIProjectionVariables(job.Variables); err != nil {
		return job, err
	}
	return job, nil
}

// ValidateGameUIProjectionVariables is also used before native preview admission,
// so malformed requests cannot cancel or replace a valid in-flight preview.
// nil is invalid; callers that intentionally request fallbacks pass an empty map.
func ValidateGameUIProjectionVariables(values map[string]json.RawMessage) error {
	if values == nil || len(values) > 256 {
		return errors.New("게임 UI 변수 값은 256개 이하의 객체여야 합니다.")
	}
	for key, raw := range values {
		scope, id, found := strings.Cut(key, ":")
		if !found || scope != "game" && scope != "level" || !ValidID(id) {
			return errors.New("게임 UI 변수는 game: 또는 level: 식별자여야 합니다.")
		}
		if _, err := PayloadJSON(raw); err != nil {
			return err
		}
		var value any
		if json.Unmarshal(raw, &value) != nil {
			return errors.New("게임 UI 변수 값을 확인하세요.")
		}
		switch value := value.(type) {
		case bool:
		case float64:
			if !uiFinite(value, -math.MaxFloat64, math.MaxFloat64) {
				return errors.New("게임 UI 숫자는 유한해야 합니다.")
			}
		case string:
			if !utf8.ValidString(value) || utf8.RuneCountInString(value) > 160 {
				return errors.New("게임 UI 변수 문자열은 160자까지입니다.")
			}
		case []any:
			if len(value) > 8 {
				return errors.New("게임 UI 문자열 목록은 8개까지 표시할 수 있습니다.")
			}
			lines := make([]string, len(value))
			for i, item := range value {
				line, ok := item.(string)
				if !ok || !utf8.ValidString(line) || utf8.RuneCountInString(line) > 120 {
					return errors.New("게임 UI 문자열 목록 항목은 UTF-8 120자까지입니다.")
				}
				lines[i] = line
			}
			if utf8.RuneCountInString(strings.Join(lines, "\n")) > 1024 {
				return errors.New("게임 UI 문자열 목록의 표시 길이를 초과했습니다.")
			}
		default:
			return errors.New("게임 UI 변수는 bool·number·string 또는 8개 이하의 string[]이어야 합니다.")
		}
	}
	return nil
}

func uiFinite(value, min, max float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0) && value >= min && value <= max
}

func uiRect(raw json.RawMessage) ([]float64, bool) {
	var values []*float64
	if json.Unmarshal(raw, &values) != nil || len(values) != 4 {
		return nil, false
	}
	rect := make([]float64, 4)
	for i, value := range values {
		// encoding/json accepts null into a float64 as zero. Pointer elements
		// preserve that invalid input until this boundary explicitly rejects it.
		if value == nil || !uiFinite(*value, -math.MaxFloat64, math.MaxFloat64) {
			return nil, false
		}
		rect[i] = *value
	}
	return rect, rect[2] >= 0 && rect[3] >= 0 && uiFinite(rect[0]+rect[2], -math.MaxFloat64, math.MaxFloat64) && uiFinite(rect[1]+rect[3], -math.MaxFloat64, math.MaxFloat64)
}

func uiJSONEqual(a, b json.RawMessage) bool {
	var left, right any
	return json.Unmarshal(a, &left) == nil && json.Unmarshal(b, &right) == nil && reflect.DeepEqual(left, right)
}

// ParseGameUIProjection verifies the result against the validated authoring
// input. It does not reimplement geometry: JS is the single layout authority.
// Exact source fields, one preorder node per authored node and finite geometry
// prevent incomplete or mismatched worker output reaching native consumers.
func ParseGameUIProjection(raw []byte, job GameUIProjectionJob) (GameUIProjection, error) {
	var result GameUIProjection
	bad := errors.New("게임 UI 배치 결과가 요청 화면·노드·좌표 계약과 일치하지 않습니다.")
	if len(raw) > MaxJobResponseBytes {
		return result, bad
	}
	if _, err := PayloadJSON(json.RawMessage(raw)); err != nil {
		return result, err
	}
	if err := Decode(raw, &result, "screenId modal width height scale nodes", "screenId modal width height scale nodes"); err != nil {
		return result, err
	}
	var authored struct {
		ReferenceSize [2]float64 `json:"referenceSize"`
		Screens       []struct {
			ID    string            `json:"id"`
			Modal bool              `json:"modal"`
			Root  string            `json:"root"`
			Nodes []json.RawMessage `json:"nodes"`
		} `json:"screens"`
	}
	if json.Unmarshal(job.UI, &authored) != nil || result.ScreenID != job.ScreenID || result.Width != job.Width || result.Height != job.Height || !uiFinite(result.Scale, 0, math.MaxFloat64) || result.Scale == 0 || result.Scale != math.Min(job.Width/authored.ReferenceSize[0], job.Height/authored.ReferenceSize[1]) {
		return result, bad
	}
	for _, screen := range authored.Screens {
		if screen.ID != job.ScreenID {
			continue
		}
		if result.Modal != screen.Modal || len(result.Nodes) != len(screen.Nodes) || len(result.Nodes) < 1 || len(result.Nodes) > 256 {
			return result, bad
		}
		byID := map[string]map[string]json.RawMessage{}
		children := map[string][]string{}
		for _, rawNode := range screen.Nodes {
			node, err := Object(rawNode, "", "id parent type")
			var id, parent string
			if err != nil || json.Unmarshal(node["id"], &id) != nil || json.Unmarshal(node["parent"], &parent) != nil || !ValidID(id) || byID[id] != nil {
				return result, bad
			}
			byID[id] = node
			children[parent] = append(children[parent], id)
		}
		order := []string{}
		seen := map[string]bool{}
		var visit func(string, int) bool
		visit = func(id string, depth int) bool {
			if seen[id] || byID[id] == nil || depth > 16 {
				return false
			}
			seen[id] = true
			order = append(order, id)
			for _, child := range children[id] {
				if !visit(child, depth+1) {
					return false
				}
			}
			return true
		}
		if !visit(screen.Root, 1) || len(order) != len(result.Nodes) {
			return result, bad
		}
		for index, rawNode := range result.Nodes {
			source := byID[order[index]]
			var kind string
			_ = json.Unmarshal(source["type"], &kind)
			allowed := []string{"clip"}
			for key := range source {
				if key != "clip" && key != "onClick" && key != "translations" {
					allowed = append(allowed, key)
				}
			}
			if kind == "text" || kind == "button" {
				allowed = append(allowed, "resolvedText")
			}
			if kind == "image" {
				allowed = append(allowed, "imageSrc", "imageDest")
			}
			node, err := Object(rawNode, strings.Join(allowed, " "), strings.Join(allowed, " "))
			if err != nil {
				return result, err
			}
			for key, expected := range source {
				if key != "rect" && key != "clip" && key != "visible" && key != "enabled" && key != "onClick" && key != "translations" && !uiJSONEqual(expected, node[key]) {
					return result, bad
				}
			}
			var visible, enabled bool
			if json.Unmarshal(node["visible"], &visible) != nil || json.Unmarshal(node["enabled"], &enabled) != nil {
				return result, bad
			}
			rect, ok := uiRect(node["rect"])
			if !ok {
				return result, bad
			}
			if index == 0 && !reflect.DeepEqual(rect, []float64{0, 0, job.Width, job.Height}) {
				return result, bad
			}
			clip, ok := uiRect(node["clip"])
			if !ok || clip[0] < 0 || clip[1] < 0 || clip[2] > 0 && clip[0]+clip[2] > job.Width || clip[3] > 0 && clip[1]+clip[3] > job.Height {
				return result, bad
			}
			if kind == "text" || kind == "button" {
				var text string
				if json.Unmarshal(node["resolvedText"], &text) != nil || utf8.RuneCountInString(text) > 1024 {
					return result, bad
				}
			}
			if kind == "image" {
				src, ok := uiRect(node["imageSrc"])
				if !ok {
					return result, bad
				}
				if _, ok := uiRect(node["imageDest"]); !ok {
					return result, bad
				}
				var id string
				_ = json.Unmarshal(source["imageId"], &id)
				size := job.ImageSizes[id]
				if src[0] < 0 || src[1] < 0 || src[0]+src[2] > float64(size.Width) || src[1]+src[3] > float64(size.Height) {
					return result, bad
				}
			}
		}
		return result, nil
	}
	return result, bad
}
