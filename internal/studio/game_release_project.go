package studioapp

import (
	"encoding/json"
	"errors"
	"fmt"

	"vibereal.studio/editor/internal/gameidentity"
	"vibereal.studio/editor/internal/gamerelease"
)

// This is a saved-file envelope, never a scene, engine or authoring version.
const gameReleaseFileVersion = 14

type gameReleaseFile struct {
	Version int                   `json:"version"`
	Project json.RawMessage       `json:"project"`
	Release *gamerelease.Settings `json:"release"`
}

func (p GameProject) MarshalJSON() ([]byte, error) {
	if len(p.AssetSources) > 0 || projectHasAssetBundleFolders(p) || projectHasAssetTags(p) || projectHasAssetProvenance(p) || projectHasSkeletalAssets(p) {
		p.promoteVersion()
	}
	if err := gameidentity.ValidateSettings(p.Identity); err != nil {
		return nil, err
	}
	if err := gamerelease.Validate(p.Release); err != nil {
		return nil, err
	}
	if p.Identity != nil {
		return p.marshalSaveFile()
	}
	if p.Release == nil || gamerelease.IsDefault(p.Release) {
		return p.marshalProjectCore()
	}
	// Only the value being written is promoted. Undo still owns the original
	// single-scene document until a complete transaction has been persisted.
	p.promoteReleaseVersion()
	core, err := p.marshalProjectCore()
	if err != nil {
		return nil, err
	}
	return json.Marshal(gameReleaseFile{gameReleaseFileVersion, core, p.Release})
}

func (p *GameProject) unmarshalReleaseFile(data []byte) error {
	if len(data) > maxGameFileBytes {
		return errors.New("출시 설정을 포함한 프로젝트 파일은 32 MiB까지 지원합니다.")
	}
	// The existing lexical check rejects lossy UTF-8/surrogate repair before
	// encoding/json can replace invalid strings, including inside the core.
	if err := validateGameUIUnicode(data); err != nil {
		return fmt.Errorf("출시 설정 프로젝트의 문자열을 확인하세요: %w", err)
	}
	var file gameReleaseFile
	if err := decodeRequired(data, &file, "version", "project", "release"); err != nil {
		return err
	}
	if file.Version != gameReleaseFileVersion {
		return errors.New("출시 설정 프로젝트 파일 형식을 확인하세요.")
	}
	props, err := objectFields(file.Project)
	if err != nil {
		return err
	}
	var version int
	if json.Unmarshal(props["version"], &version) != nil || !validStoredGameProjectCoreVersion(version) {
		return errors.New("출시 설정 파일에는 지원되는 내부 프로젝트 형식이 필요합니다. 중첩 파일은 지원하지 않습니다.")
	}
	var next GameProject
	if err := json.Unmarshal(file.Project, &next); err != nil {
		return err
	}
	if err := gamerelease.Validate(file.Release); err != nil {
		return err
	}
	if !gamerelease.IsDefault(file.Release) {
		next.Release = gamerelease.Clone(file.Release)
	}
	if err := next.validate(); err != nil {
		return err
	}
	*p = next
	return nil
}

func (p *GameProject) promoteReleaseVersion() {
	if p.Release != nil && !gamerelease.IsDefault(p.Release) && (p.Version == 1 || p.Version == 2) {
		p.Version = 3
	}
}
