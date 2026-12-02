package gamebundle

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"vibereal.studio/editor/internal/enginewire"
)

const templateContractVersion = 2
const desktopProtocolVersion = 1

type capabilities struct {
	Version        int               `json:"version"`
	ProjectVersion int               `json:"projectVersion"`
	MeshVersion    int               `json:"meshVersion"`
	DesktopVersion int               `json:"desktopVersion"`
	EngineVersion  int               `json:"engineVersion"`
	Hashes         map[string]string `json:"hashes"`
}

func parseCapabilities(data []byte) (capabilities, error) {
	var contract capabilities
	fields := "version projectVersion meshVersion desktopVersion engineVersion hashes"
	if len(data) > 4096 || enginewire.Decode(data, &contract, fields, fields) != nil ||
		contract.Version != templateContractVersion || contract.ProjectVersion != enginewire.ProjectVersion ||
		contract.MeshVersion != enginewire.MeshVersion || contract.DesktopVersion != desktopProtocolVersion ||
		contract.EngineVersion != enginewire.Version {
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

// ValidateCapabilities checks the complete template contract before an export
// can create a temporary output or replace an existing game.
func ValidateCapabilities(data []byte) error {
	_, err := parseCapabilities(data)
	return err
}
