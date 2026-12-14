// Package gamerelease defines authored release metadata independently of the
// game's scene/behavior version and of the engine build identity.
package gamerelease

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"vibereal.studio/editor/internal/gameuipng"
)

const (
	MetadataVersion                = 5
	LegacyMetadataVersion          = 1
	WindowModeMetadataVersion      = 2
	GraphicsQualityMetadataVersion = 3
	InteractionKeyMetadataVersion  = 4
	SaveLocationMetadataVersion    = 5
	DefaultInteractionKey          = "KeyE"
	DefaultSaveLocation            = SaveLocationUserData
	DefaultVersion                 = "1.0.0"
	MaxTitleRunes                  = 80
	MaxBuild                       = 9999
	MaxIconBytes                   = 4 << 20
	MinIconSize                    = 256
	MaxIconSize                    = 1024
	MaxWindowPreset                = 3
	MaxWindowMode                  = 1
	MaxGraphicsQuality             = 1
)

// SaveLocation is a closed choice for player save data. UserData preserves the
// existing per-user OS application-data root; Portable stores data beside the
// exported game so the game folder can be moved as a unit.
type SaveLocation string

const (
	SaveLocationUserData SaveLocation = "user-data"
	SaveLocationPortable SaveLocation = "portable"
)

type Settings struct {
	Version         int          `json:"version"`
	Title           string       `json:"title"` // Empty follows the project's name.
	VersionString   string       `json:"versionString"`
	Build           int          `json:"build"`
	WindowPreset    int          `json:"windowPreset,omitempty"`    // Native player default; 0 preserves the platform default.
	WindowMode      int          `json:"windowMode,omitempty"`      // 0 windowed, 1 fullscreen. Added in metadata version 2.
	GraphicsQuality int          `json:"graphicsQuality,omitempty"` // 0 standard, 1 requests smooth edges up to 4x MSAA. Added in version 3.
	InteractionKey  string       `json:"interactionKey,omitempty"`  // Native player interaction key. Added in version 4; blank defaults to KeyE.
	SaveLocation    SaveLocation `json:"saveLocation,omitempty"`    // Player save root. Added in version 5; blank defaults to user data.
	Icon            *Icon        `json:"icon,omitempty"`
}

type Icon struct {
	PNG string `json:"png"`
}

type IconInfo struct {
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Bytes  int    `json:"bytes"`
	SHA256 string `json:"sha256"`
}

func (s *Settings) UnmarshalJSON(data []byte) error {
	props, err := strictObject(data, "version title versionString build windowPreset windowMode graphicsQuality interactionKey saveLocation icon", "version title versionString build")
	if err != nil {
		return err
	}
	type wire Settings
	var next wire
	if err := json.Unmarshal(data, &next); err != nil {
		return fmt.Errorf("게임 배포 설정의 값 형식을 확인하세요: %w", err)
	}
	if err := Validate((*Settings)(&next)); err != nil {
		return err
	}
	if next.Version == LegacyMetadataVersion {
		if _, exists := props["windowMode"]; exists {
			return fmt.Errorf("게임 배포 설정 형식 1에는 기본 창 모드가 없습니다.")
		}
	}
	if next.Version < GraphicsQualityMetadataVersion {
		if _, exists := props["graphicsQuality"]; exists {
			return fmt.Errorf("이전 게임 배포 설정 형식에는 기본 그래픽 품질이 없습니다.")
		}
	}
	if next.Version < InteractionKeyMetadataVersion {
		if _, exists := props["interactionKey"]; exists {
			return fmt.Errorf("이전 게임 배포 설정 형식에는 기본 상호작용 키가 없습니다.")
		}
	}
	if next.Version < SaveLocationMetadataVersion {
		if _, exists := props["saveLocation"]; exists {
			return fmt.Errorf("이전 게임 배포 설정 형식에는 기본 저장 위치가 없습니다.")
		}
	}
	*s = Settings(next)
	return nil
}

func (i *Icon) UnmarshalJSON(data []byte) error {
	if _, err := strictObject(data, "png", "png"); err != nil {
		return err
	}
	type wire Icon
	var next wire
	if err := json.Unmarshal(data, &next); err != nil {
		return fmt.Errorf("게임 아이콘의 PNG 값을 확인하세요: %w", err)
	}
	if _, err := InspectIcon(next.PNG); err != nil {
		return err
	}
	*i = Icon(next)
	return nil
}

func Clone(s *Settings) *Settings {
	if s == nil {
		return nil
	}
	next := *s
	if s.Icon != nil {
		icon := *s.Icon
		next.Icon = &icon
	}
	return &next
}

func IsDefault(s *Settings) bool {
	return s == nil || ((s.Version >= LegacyMetadataVersion && s.Version <= MetadataVersion) && s.Title == "" && s.VersionString == DefaultVersion && s.Build == 1 && s.WindowPreset == 0 && s.WindowMode == 0 && s.GraphicsQuality == 0 && (s.InteractionKey == "" || s.InteractionKey == DefaultInteractionKey) && (s.SaveLocation == "" || s.SaveLocation == DefaultSaveLocation) && s.Icon == nil)
}

// Effective returns an independent value for an export snapshot. Callers must
// validate authored settings and project names before using this value.
func Effective(s *Settings, projectName string) Settings {
	next := Settings{Version: MetadataVersion, VersionString: DefaultVersion, Build: 1, InteractionKey: DefaultInteractionKey, SaveLocation: DefaultSaveLocation}
	if s != nil {
		next = *Clone(s)
	}
	// The export snapshot always carries the current effective fields, including
	// the KeyE fallback introduced in metadata version 4. Persisted legacy values
	// remain unchanged; only this detached snapshot advances.
	next.Version = MetadataVersion
	if next.Title == "" {
		next.Title = projectName
	}
	if next.InteractionKey == "" {
		next.InteractionKey = DefaultInteractionKey
	}
	if next.SaveLocation == "" {
		next.SaveLocation = DefaultSaveLocation
	}
	return next
}

func Validate(s *Settings) error {
	if s == nil {
		return nil
	}
	if s.Version < LegacyMetadataVersion || s.Version > MetadataVersion {
		return fmt.Errorf("지원하지 않는 게임 배포 설정 형식입니다.")
	}
	if !utf8.ValidString(s.Title) || strings.TrimSpace(s.Title) != s.Title || utf8.RuneCountInString(s.Title) > MaxTitleRunes {
		return fmt.Errorf("출시 이름은 앞뒤 공백 없이 80자까지입니다. 비우면 프로젝트 이름을 사용합니다.")
	}
	for _, r := range s.Title {
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			return fmt.Errorf("출시 이름에는 줄바꿈이나 제어 문자를 사용할 수 없습니다.")
		}
	}
	if _, err := VersionParts(s.VersionString); err != nil {
		return err
	}
	if s.Build < 1 || s.Build > MaxBuild {
		return fmt.Errorf("게임 빌드 번호는 1~9999의 정수여야 합니다.")
	}
	if s.WindowPreset < 0 || s.WindowPreset > MaxWindowPreset {
		return fmt.Errorf("게임 기본 창 크기를 확인하세요.")
	}
	if s.WindowMode < 0 || s.WindowMode > MaxWindowMode {
		return fmt.Errorf("게임 기본 창 모드를 확인하세요.")
	}
	if s.GraphicsQuality < 0 || s.GraphicsQuality > MaxGraphicsQuality {
		return fmt.Errorf("게임 기본 그래픽 품질을 확인하세요.")
	}
	if s.Version == LegacyMetadataVersion && s.WindowMode != 0 {
		return fmt.Errorf("기본 창 모드에는 게임 배포 설정 형식 2가 필요합니다.")
	}
	if s.Version < GraphicsQualityMetadataVersion && s.GraphicsQuality != 0 {
		return fmt.Errorf("기본 그래픽 품질에는 게임 배포 설정 형식 3이 필요합니다.")
	}
	if s.Version < InteractionKeyMetadataVersion && s.InteractionKey != "" {
		return fmt.Errorf("기본 상호작용 키에는 게임 배포 설정 형식 4가 필요합니다.")
	}
	if s.InteractionKey != "" && !ValidInteractionKey(s.InteractionKey) {
		return fmt.Errorf("상호작용 키는 이동·점프·다시 시작 키를 제외한 문자 또는 숫자로 지정하세요.")
	}
	if s.SaveLocation != "" && !ValidSaveLocation(s.SaveLocation) {
		return fmt.Errorf("게임 저장 위치는 사용자 데이터 또는 게임 폴더로 지정하세요.")
	}
	if s.Version < SaveLocationMetadataVersion && s.SaveLocation != "" {
		return fmt.Errorf("기본 저장 위치에는 게임 배포 설정 형식 5가 필요합니다.")
	}
	if s.Icon != nil {
		_, err := InspectIcon(s.Icon.PNG)
		return err
	}
	return nil
}

func ValidInteractionKey(code string) bool {
	if code == "KeyW" || code == "KeyA" || code == "KeyS" || code == "KeyD" || code == "KeyR" ||
		code == "ArrowUp" || code == "ArrowDown" || code == "ArrowLeft" || code == "ArrowRight" || code == "Space" {
		return false
	}
	if len(code) == 4 && code[:3] == "Key" {
		return code[3] >= 'A' && code[3] <= 'Z'
	}
	if len(code) == 6 && code[:5] == "Digit" {
		return code[5] >= '0' && code[5] <= '9'
	}
	return false
}

func ValidSaveLocation(location SaveLocation) bool {
	return location == SaveLocationUserData || location == SaveLocationPortable
}

func VersionParts(value string) ([3]uint16, error) {
	var result [3]uint16
	parts := strings.Split(value, ".")
	invalid := func() ([3]uint16, error) {
		return result, fmt.Errorf("출시 버전은 1.0.0처럼 0~65535의 숫자 세 개로 입력하세요. 선행 0·접미사는 사용할 수 없습니다.")
	}
	if len(parts) != len(result) {
		return invalid()
	}
	for index, part := range parts {
		n, err := strconv.ParseUint(part, 10, 16)
		if err != nil || strconv.FormatUint(n, 10) != part {
			return invalid()
		}
		result[index] = uint16(n)
	}
	return result, nil
}

func InspectIcon(encoded string) (IconInfo, error) {
	info, err := gameuipng.Inspect(encoded)
	if err != nil {
		message := strings.NewReplacer("게임 UI 이미지", "게임 아이콘", "UI PNG", "아이콘 PNG", "UI 이미지", "아이콘").Replace(err.Error())
		return IconInfo{}, fmt.Errorf("게임 배포 아이콘: %s", message)
	}
	if info.Width != info.Height || info.Width < MinIconSize || info.Width > MaxIconSize {
		return IconInfo{}, fmt.Errorf("게임 아이콘은 한 변 256~1024픽셀의 정사각형 PNG여야 합니다.")
	}
	raw, err := base64.StdEncoding.Strict().DecodeString(encoded)
	if err != nil || len(raw) > MaxIconBytes {
		return IconInfo{}, fmt.Errorf("게임 아이콘 PNG는 4 MiB까지입니다.")
	}
	digest := sha256.Sum256(raw)
	return IconInfo{Width: info.Width, Height: info.Height, Bytes: len(raw), SHA256: hex.EncodeToString(digest[:])}, nil
}

// Strict object decoding is local to this small format. Do not let encoding/json
// silently replace invalid Unicode or keep the last duplicate property value.
func strictObject(data []byte, allowed, required string) (map[string]json.RawMessage, error) {
	if !validJSONUnicode(data) {
		return nil, fmt.Errorf("게임 배포 설정의 Unicode 문자열을 확인하세요.")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return nil, fmt.Errorf("게임 배포 설정은 객체여야 합니다.")
	}
	props := make(map[string]json.RawMessage)
	allowedNames := make(map[string]bool)
	for _, name := range strings.Fields(allowed) {
		allowedNames[name] = true
	}
	for decoder.More() {
		token, err := decoder.Token()
		name, ok := token.(string)
		if err != nil || !ok || !allowedNames[name] {
			return nil, fmt.Errorf("게임 배포 설정에 알 수 없는 항목이 있습니다.")
		}
		if _, exists := props[name]; exists {
			return nil, fmt.Errorf("게임 배포 설정의 %s 항목이 중복됐습니다.", name)
		}
		var raw json.RawMessage
		if err := decoder.Decode(&raw); err != nil || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
			return nil, fmt.Errorf("게임 배포 설정의 %s 값이 필요합니다.", name)
		}
		props[name] = raw
	}
	if token, err = decoder.Token(); err != nil || token != json.Delim('}') {
		return nil, fmt.Errorf("게임 배포 설정 객체가 잘렸습니다.")
	}
	if _, err = decoder.Token(); err != io.EOF {
		return nil, fmt.Errorf("게임 배포 설정 뒤에 추가 데이터가 있습니다.")
	}
	for _, name := range strings.Fields(required) {
		if _, exists := props[name]; !exists {
			return nil, fmt.Errorf("게임 배포 설정의 %s 항목이 필요합니다.", name)
		}
	}
	return props, nil
}

func validJSONUnicode(data []byte) bool {
	if !utf8.Valid(data) {
		return false
	}
	quoted := false
	for index := 0; index < len(data); index++ {
		if data[index] == '"' {
			quoted = !quoted
			continue
		}
		if !quoted || data[index] != '\\' {
			continue
		}
		index++
		if index >= len(data) {
			return false
		}
		if data[index] != 'u' {
			continue
		}
		if index+4 >= len(data) {
			return false
		}
		u, err := strconv.ParseUint(string(data[index+1:index+5]), 16, 16)
		if err != nil {
			return false
		}
		index += 4
		if u >= 0xDC00 && u <= 0xDFFF {
			return false
		}
		if u >= 0xD800 && u <= 0xDBFF {
			if index+6 >= len(data) || data[index+1] != '\\' || data[index+2] != 'u' {
				return false
			}
			low, err := strconv.ParseUint(string(data[index+3:index+7]), 16, 16)
			if err != nil || low < 0xDC00 || low > 0xDFFF {
				return false
			}
			index += 6
		}
	}
	return true
}
