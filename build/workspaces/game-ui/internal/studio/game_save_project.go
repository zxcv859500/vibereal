package studioapp

import (
	"encoding/json"
	"errors"
	"fmt"

	"vibereal.studio/editor/internal/gameidentity"
	"vibereal.studio/editor/internal/gamerelease"
)

// Saved-file metadata does not change scene, authoring or runtime versions.
const gameSaveFileVersion = 15

type gameSaveFile struct {
	Version  int                    `json:"version"`
	Project  json.RawMessage        `json:"project"`
	Identity *gameidentity.Settings `json:"identity"`
	Release  *gamerelease.Settings  `json:"release,omitempty"`
}

func (p GameProject) marshalSaveFile() ([]byte, error) {
	if p.Identity == nil {
		return nil, errors.New("게임 식별 정보가 필요한 저장 형식입니다.")
	}
	// Promote only this writer's copy. A cancelled transaction must leave the
	// legacy document, its format and Undo history unchanged.
	p.promoteIdentityVersion()
	if err := p.validate(); err != nil {
		return nil, err
	}
	core, err := p.marshalProjectCore()
	if err != nil {
		return nil, err
	}
	release := p.Release
	if gamerelease.IsDefault(release) {
		release = nil
	}
	data, err := json.Marshal(gameSaveFile{gameSaveFileVersion, core, p.Identity, release})
	if err != nil {
		return nil, err
	}
	if len(data) > maxGameFileBytes {
		return nil, errors.New("게임 식별 정보를 포함한 프로젝트 파일은 32 MiB까지 지원합니다.")
	}
	return data, nil
}

func (p *GameProject) unmarshalSaveFile(data []byte) error {
	if len(data) > maxGameFileBytes {
		return errors.New("게임 식별 정보를 포함한 프로젝트 파일은 32 MiB까지 지원합니다.")
	}
	if err := validateGameUIUnicode(data); err != nil {
		return fmt.Errorf("게임 식별 프로젝트의 문자열을 확인하세요: %w", err)
	}
	if err := rejectNullFields(data, "release"); err != nil {
		return err
	}
	var file gameSaveFile
	if err := decodeRequired(data, &file, "version", "project", "identity"); err != nil {
		return err
	}
	if file.Version != gameSaveFileVersion {
		return errors.New("게임 식별 프로젝트 파일 형식을 확인하세요.")
	}
	props, err := objectFields(file.Project)
	if err != nil {
		return err
	}
	var version int
	if json.Unmarshal(props["version"], &version) != nil || version < 3 || version > gameUIProjectVersion {
		return errors.New("게임 식별 파일에는 형식 3~13의 내부 프로젝트가 필요합니다. 중첩 파일은 지원하지 않습니다.")
	}
	var next GameProject
	if err := json.Unmarshal(file.Project, &next); err != nil {
		return err
	}
	next.Identity = gameidentity.CloneSettings(file.Identity)
	if !gamerelease.IsDefault(file.Release) {
		next.Release = gamerelease.Clone(file.Release)
	}
	if err := next.validate(); err != nil {
		return err
	}
	*p = next
	return nil
}

func (p *GameProject) promoteIdentityVersion() {
	if p.Identity != nil && (p.Version == 1 || p.Version == 2) {
		p.Version = 3
	}
}
