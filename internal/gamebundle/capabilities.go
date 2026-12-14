package gamebundle

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"vibereal.studio/editor/internal/enginewire"
)

const templateContractVersion = 7
const desktopProtocolVersion = 1
const savegameRuntimeVersion = 1
const windowsProjectCompressionVersion = 1
const GameRuntimeProtocolVersion = 2

// TemplateContract is the format and transport contract required by this
// consumer. Build tools obtain it here instead of maintaining their own copy.
// These are reader/runtime capabilities, not permission to bypass the editor's
// project-13 play/export admission guard or evidence of native GPU acceptance.
type TemplateContract struct {
	Version                          int `json:"version"`
	ProjectVersion                   int `json:"projectVersion"`
	SceneVersion                     int `json:"sceneVersion"`
	MeshVersion                      int `json:"meshVersion"`
	DesktopVersion                   int `json:"desktopVersion"`
	EngineVersion                    int `json:"engineVersion"`
	CompiledBehaviorVersion          int `json:"compiledBehaviorVersion"`
	RuntimeUIVersion                 int `json:"runtimeUIVersion"`
	GameRuntimeProtocolVersion       int `json:"gameRuntimeProtocolVersion"`
	GameReleaseVersion               int `json:"gameReleaseVersion"`
	SavegameRuntimeVersion           int `json:"savegameRuntimeVersion"`
	WindowsProjectCompressionVersion int `json:"windowsProjectCompressionVersion"`
}

// CurrentContract returns a value copy of the contract used by OpenTemplate.
func CurrentContract() TemplateContract {
	return TemplateContract{
		Version: templateContractVersion, ProjectVersion: enginewire.ProjectVersion,
		SceneVersion: enginewire.SceneVersion, MeshVersion: enginewire.MeshVersion,
		DesktopVersion: desktopProtocolVersion, EngineVersion: enginewire.Version,
		CompiledBehaviorVersion:    enginewire.CompiledBehaviorVersion,
		RuntimeUIVersion:           enginewire.RuntimeUIVersion,
		GameRuntimeProtocolVersion: GameRuntimeProtocolVersion,
		GameReleaseVersion:         1, SavegameRuntimeVersion: savegameRuntimeVersion,
		WindowsProjectCompressionVersion: windowsProjectCompressionVersion,
	}
}

type capabilities struct {
	TemplateContract
	Hashes map[string]string `json:"hashes"`
}

func parseCapabilities(data []byte) (capabilities, error) {
	var contract capabilities
	fields := "version projectVersion sceneVersion meshVersion desktopVersion engineVersion compiledBehaviorVersion runtimeUIVersion gameRuntimeProtocolVersion gameReleaseVersion savegameRuntimeVersion windowsProjectCompressionVersion hashes"
	if len(data) > 4096 || enginewire.Decode(data, &contract, fields, fields) != nil ||
		contract.TemplateContract != CurrentContract() {
		return contract, fmt.Errorf("게임 실행 파일 템플릿과 편집기의 형식·통신 계약이 다릅니다. 최신 배포본을 설치하거나 tools/build_game_templates.py로 다시 빌드하세요.")
	}
	if len(contract.Hashes) != 3 {
		return contract, fmt.Errorf("게임 템플릿의 대상별 체크섬 목록을 확인하세요.")
	}
	for _, target := range []string{"macos-universal", "windows-amd64", "windows-arm64"} {
		digest := contract.Hashes[target]
		decoded, err := hex.DecodeString(digest)
		if err != nil || len(decoded) != sha256.Size || digest != strings.ToLower(digest) {
			return contract, fmt.Errorf("%s 게임 템플릿의 체크섬 형식을 확인하세요.", target)
		}
	}
	return contract, nil
}

// CreateCapabilities creates a deterministic manifest only after the actual
// consumer has accepted its complete contract and exact three target hashes.
func CreateCapabilities(hashes map[string]string) ([]byte, error) {
	data, err := json.MarshalIndent(capabilities{CurrentContract(), hashes}, "", "  ")
	if err != nil {
		return nil, err
	}
	data = append(data, '\n')
	if err := ValidateCapabilities(data); err != nil {
		return nil, err
	}
	return data, nil
}

// ValidateCapabilities checks the complete template contract before an export
// can create a temporary output or replace an existing game.
func ValidateCapabilities(data []byte) error {
	_, err := parseCapabilities(data)
	return err
}
