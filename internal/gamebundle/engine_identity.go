package gamebundle

import (
	"fmt"

	"vibereal.studio/editor/internal/enginewire"
	"vibereal.studio/editor/internal/gamerelease"
)

// EngineIdentity belongs to the prebuilt runtime, never to authored game
// settings. It is hashed with the template and sealed into each exported app.
type EngineIdentity struct {
	Format        int    `json:"format"`
	EngineVersion string `json:"engineVersion"`
	EngineBuild   int    `json:"engineBuild"`
}

func ReadEngineIdentity(raw []byte) (EngineIdentity, error) {
	var value EngineIdentity
	fields := "format engineVersion engineBuild"
	if len(raw) > 4096 || enginewire.Decode(raw, &value, fields, fields) != nil ||
		value.Format != 1 || value.EngineBuild < 1 || value.EngineBuild > 65535 {
		return value, fmt.Errorf("게임 템플릿의 엔진 식별 정보가 올바르지 않습니다.")
	}
	if _, err := gamerelease.VersionParts(value.EngineVersion); err != nil {
		return value, fmt.Errorf("게임 템플릿의 엔진 버전이 올바르지 않습니다.")
	}
	return value, nil
}
