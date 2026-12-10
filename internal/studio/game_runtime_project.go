package studioapp

import (
	"encoding/json"
	"errors"
	"fmt"

	"vibereal.studio/editor/internal/gameidentity"
)

// Packaged players use a runtime envelope so authored save settings travel
// with the game without making editor save files executable.
const gameRuntimeFileVersion = 16
const gameRuntimeProtocolVersion = 1

type gameRuntimeFile struct {
	Version        int                    `json:"version"`
	RuntimeVersion int                    `json:"runtimeVersion"`
	Project        json.RawMessage        `json:"project"`
	Identity       *gameidentity.Settings `json:"identity"`
}

func marshalGameRuntimeProject(project GameProject) ([]byte, error) {
	if project.Identity == nil {
		return nil, errors.New("게임 실행 데이터에는 게임 식별 정보가 필요합니다.")
	}
	// The runtime payload needs compiled meshes, not their editor source files.
	project = project.editable()
	project.AssetSources = nil
	clearProjectAssetBundleFolders(&project)
	if err := project.validate(); err != nil {
		return nil, err
	}
	used := map[string]bool{}
	for _, level := range project.Levels {
		usedInLevel(used, level.Scene)
	}
	for _, prefab := range project.Prefabs {
		usedInLevel(used, Scene{Logic: prefab.Logic})
	}
	assets := project.Assets[:0]
	for _, asset := range project.Assets {
		if asset.assetKind() != "audio" || used[asset.ID] {
			assets = append(assets, asset)
		}
	}
	project.Assets = assets
	// A runtime copy without referenced WAVs no longer needs the authoring
	// audio format marker. Referenced PCM assets remain part of the package.
	if project.Version == gameProjectAudioAssetsVersion && !projectHasAudioAssets(project) {
		project.Version = gameProjectAssetBundleFoldersVersion
	}
	clearProjectAssetBundleFolders(&project)
	if !validStoredGameProjectCoreVersion(project.Version) {
		return nil, errors.New("게임 실행 데이터의 프로젝트 형식을 확인하세요.")
	}
	core, err := project.marshalProjectCore()
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(gameRuntimeFile{
		Version: gameRuntimeFileVersion, RuntimeVersion: gameRuntimeProtocolVersion,
		Project: core, Identity: gameidentity.CloneSettings(project.Identity),
	})
	if err != nil {
		return nil, err
	}
	if len(data) > maxGameFileBytes {
		return nil, errors.New("게임 실행 데이터는 32 MiB까지 지원합니다.")
	}
	return data, nil
}

func clearProjectAssetBundleFolders(project *GameProject) {
	if project == nil {
		return
	}
	for i := range project.Assets {
		project.Assets[i].BundleFolder = ""
	}
	if project.Version == gameProjectAssetBundleFoldersVersion {
		project.Version = gameProjectBaseColorAssetsVersion
	}
}

func unmarshalGameRuntimeProject(data []byte) (GameProject, error) {
	var project GameProject
	if len(data) > maxGameFileBytes {
		return project, errors.New("게임 실행 데이터는 32 MiB까지 지원합니다.")
	}
	if err := validateGameUIUnicode(data); err != nil {
		return project, fmt.Errorf("게임 실행 데이터의 문자열을 확인하세요: %w", err)
	}
	var file gameRuntimeFile
	if err := decodeRequired(data, &file, "version", "runtimeVersion", "project", "identity"); err != nil {
		return project, err
	}
	if file.Version != gameRuntimeFileVersion || file.RuntimeVersion != gameRuntimeProtocolVersion {
		return project, errors.New("게임 실행 데이터 형식 또는 저장 런타임 버전이 지원되지 않습니다.")
	}
	if err := rejectNullFields(data, "project"); err != nil {
		return project, err
	}
	var core struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(file.Project, &core); err != nil || !validStoredGameProjectCoreVersion(core.Version) {
		return project, errors.New("게임 실행 데이터의 프로젝트 형식을 확인하세요.")
	}
	project, err := parseProject(file.Project)
	if err != nil {
		return GameProject{}, err
	}
	project.Identity = gameidentity.CloneSettings(file.Identity)
	if err := project.validate(); err != nil {
		return GameProject{}, err
	}
	return project, nil
}
