package studioapp

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"golang.org/x/text/unicode/norm"

	"vibereal.studio/editor/internal/gameidentity"
	"vibereal.studio/editor/internal/gamerelease"
)

// Level scenes own actors and rules. The library lives in the project so actor
// references remain valid when a level is duplicated or another level opens.
type GameProject struct {
	Version            int                         `json:"version"`
	Name               string                      `json:"name"`
	StartLevelID       string                      `json:"startLevelId"`
	ActiveLevelID      string                      `json:"activeLevelId"`
	Assets             []Asset                     `json:"assets,omitempty"`
	AssetSources       map[string]string           `json:"assetSources,omitempty"`
	Levels             []Level                     `json:"levels"`
	ProjectFunctions   []LogicFunction             `json:"projectFunctions,omitempty"`
	Prefabs            []PrefabDefinition          `json:"prefabs,omitempty"`
	PrefabInstances    []PrefabInstance            `json:"prefabInstances,omitempty"`
	PrefabRuleOrders   map[string][]PrefabRuleSlot `json:"prefabRuleOrders,omitempty"`
	ComponentTypes     []ComponentTypeDefinition   `json:"componentTypes,omitempty"`
	UI                 *GameUI                     `json:"ui,omitempty"`
	DefaultCameraMode  string                      `json:"defaultCameraMode,omitempty"`
	Release            *gamerelease.Settings       `json:"-"`
	Identity           *gameidentity.Settings      `json:"-"`
	PlayerSaveLocation gamerelease.SaveLocation    `json:"-"`
}

type Level struct {
	ID    string `json:"id"`
	Scene Scene  `json:"scene"`
}
type Portal struct {
	LevelID string `json:"levelId"`
	ActorID string `json:"actorId,omitempty"`
}

func (l *Level) UnmarshalJSON(data []byte) error {
	type wire Level
	return decodeRequired(data, (*wire)(l), "id", "scene")
}

func (p *Portal) UnmarshalJSON(data []byte) error {
	type wire Portal
	if err := decodeRequired(data, (*wire)(p), "levelId"); err != nil {
		return err
	}
	fields, err := objectFields(data)
	if err != nil {
		return err
	}
	if _, present := fields["actorId"]; present && !idPattern.MatchString(p.ActorID) {
		return errors.New("도착 관문 ID가 비어 있습니다. 시작 위치를 사용하려면 actorId를 생략하세요.")
	}
	return nil
}

func (p *GameProject) UnmarshalJSON(data []byte) error {
	type wire GameProject
	props, err := objectFields(data)
	if err != nil {
		return err
	}
	var version int
	if json.Unmarshal(props["version"], &version) == nil && version == gameSaveFileVersion {
		return p.unmarshalSaveFile(data)
	}
	if json.Unmarshal(props["version"], &version) == nil && version == gameReleaseFileVersion {
		return p.unmarshalReleaseFile(data)
	}
	if raw, present := props["prefabRuleOrders"]; present {
		if _, err := objectFields(raw); err != nil {
			return fmt.Errorf("프리팹 규칙 순서: %w", err)
		}
	}
	if err := rejectNullFields(data, "assets", "assetSources", "projectFunctions", "prefabs", "prefabInstances", "prefabRuleOrders", "componentTypes", "ui", "defaultCameraMode"); err != nil {
		return err
	}
	var decoded wire
	if err := decodeRequired(data, &decoded, "version", "name", "startLevelId", "activeLevelId", "levels"); err != nil {
		return err
	}
	next := GameProject(decoded)
	if !validGameProjectCoreVersion(next.Version) {
		return errors.New("프로젝트 파일 버전을 확인하세요.")
	}
	if projectHasTypedAssets(next) && next.Version < gameProjectTypedAssetsVersion {
		return errors.New("에셋 종류와 PNG 이미지에는 프로젝트 형식 20이 필요합니다.")
	}
	if projectHasAudioAssets(next) && next.Version < gameProjectAudioAssetsVersion {
		return errors.New("WAV 오디오 에셋에는 프로젝트 형식 23이 필요합니다.")
	}
	if projectHasPBRMaterialSettings(next) && next.Version < gameProjectPBRMaterialVersion {
		return errors.New("정적 메시의 거칠기·금속성 재질에는 프로젝트 형식 25가 필요합니다.")
	}
	if projectHasPBRTextureMaps(next) && next.Version < gameProjectPBRTextureMapsVersion {
		return errors.New("정적 메시의 법선·금속거칠기 이미지에는 프로젝트 형식 26이 필요합니다.")
	}
	if projectHasPBRAlphaMode(next) && next.Version < gameProjectPBRAlphaModeVersion {
		return errors.New("메시 기본색 이미지 알파 모드에는 프로젝트 형식 27이 필요합니다.")
	}
	if projectHasAuthoredLights(next) && next.Version < gameProjectAuthoredLightsVersion {
		return errors.New("광원 컴포넌트에는 프로젝트 형식 28이 필요합니다.")
	}
	if projectHasSkeletalAssets(next) && next.Version < gameProjectSkeletalAnimationVersion {
		return errors.New("스켈레탈 메시와 애니메이션 클립에는 프로젝트 형식 29가 필요합니다.")
	}
	if projectHasAnimationComponents(next) && next.Version < gameProjectAnimationControllerVersion {
		return errors.New("애니메이션 상태 컨트롤러에는 프로젝트 형식 30이 필요합니다.")
	}
	if projectHasAnimationEvents(next) && next.Version < gameProjectAnimationEventsVersion {
		return errors.New("공격 애니메이션 이벤트에는 프로젝트 형식 31이 필요합니다.")
	}
	if projectHasUpperBodyAnimationLayers(next) && next.Version < gameProjectUpperBodyLayersVersion {
		return errors.New("상체 공격 레이어에는 프로젝트 형식 32가 필요합니다.")
	}
	if projectHasRootMotion(next) && next.Version < gameProjectRootMotionVersion {
		return errors.New("루트 모션에는 프로젝트 형식 33이 필요합니다.")
	}
	if projectUsesNavigationActions(next) && next.Version < gameProjectNavigationVersion {
		return errors.New("경로 이동 행동에는 프로젝트 형식 34가 필요합니다.")
	}
	if next.DefaultCameraMode != "" && next.Version < gameProjectCameraModeVersion {
		return errors.New("기본 카메라 시점에는 프로젝트 형식 24가 필요합니다.")
	}
	if next.DefaultCameraMode != "" && !validProjectCameraMode(next.DefaultCameraMode) {
		return errors.New("프로젝트 기본 카메라 시점을 확인하세요.")
	}
	if projectHasBaseColorTextures(next) && next.Version < gameProjectBaseColorAssetsVersion {
		return errors.New("메시 기본색 이미지 참조에는 프로젝트 형식 21이 필요합니다.")
	}
	if projectHasUVOrigins(next) && next.Version < gameProjectBaseColorAssetsVersion {
		return errors.New("메시 UV 원점에는 프로젝트 형식 21이 필요합니다.")
	}
	if projectHasAssetBundleFolders(next) && next.Version < gameProjectAssetBundleFoldersVersion {
		return errors.New("프로젝트 에셋 저장 폴더에는 프로젝트 형식 22가 필요합니다.")
	}
	if projectHasAssetTags(next) && next.Version < gameProjectAssetTagsVersion {
		return errors.New("프로젝트 에셋 태그에는 프로젝트 형식 35가 필요합니다.")
	}
	if projectHasAssetProvenance(next) && next.Version < gameProjectAssetProvenanceVersion {
		return errors.New("에셋 출처 메타데이터에는 프로젝트 형식 36이 필요합니다.")
	}
	if _, exists := props["ui"]; exists && next.Version < gameUIProjectVersion {
		return errors.New("게임 UI에는 프로젝트 형식 13이 필요합니다.")
	}
	if next.Version >= gameUIProjectVersion {
		if err := validateGameUIUnicode(data); err != nil {
			return err
		}
	}
	_, componentTypesPresent := props["componentTypes"]
	if next.Version >= gameComponentTypesVersion && (!componentTypesPresent || next.ComponentTypes == nil) {
		return errors.New("프로젝트 형식 17에는 componentTypes 배열이 필요합니다.")
	}
	if next.Version < gameComponentTypesVersion && componentTypesPresent {
		return errors.New("사용자 컴포넌트에는 프로젝트 형식 17이 필요합니다.")
	}
	if next.Version < gameComponentTypesVersion && (projectUsesCustomComponents(next) || projectUsesGameplayComponents(next)) {
		return errors.New("사용자 컴포넌트 값에는 프로젝트 형식 17과 선언이 필요합니다.")
	}
	if rawSources, present := props["assetSources"]; present {
		if next.Version < gameProjectAssetSourceVersion {
			return errors.New("OBJ 원본 보존에는 프로젝트 형식 18이 필요합니다.")
		}
		if _, err := objectFields(rawSources); err != nil {
			return fmt.Errorf("에셋 원본 인덱스: %w", err)
		}
	}
	if next.Version < 12 && projectUsesLifecycle(next) {
		return errors.New("공개 생성·nullable actor 기능에는 프로젝트 형식 12가 필요합니다.")
	}
	_, present := props["projectFunctions"]
	if next.Version < 8 && present {
		return errors.New("공용 함수에는 프로젝트 형식 8이 필요합니다.")
	}
	if next.Version >= 8 && (!present || next.ProjectFunctions == nil) {
		return errors.New("프로젝트 형식 8 이상에는 projectFunctions 배열이 필요합니다.")
	}
	if next.Version < 9 && functionsUseProperties(next.ProjectFunctions) {
		return errors.New("공용 함수의 속성 조회·필요한 기능에는 프로젝트 형식 9가 필요합니다.")
	}
	if next.Version < 10 && functionsUseTimeline(next.ProjectFunctions) {
		return errors.New("공용 함수의 대기·작업·보간에는 프로젝트 형식 10이 필요합니다.")
	}
	for _, name := range []string{"prefabs", "prefabInstances", "prefabRuleOrders"} {
		_, has := props[name]
		if next.Version < 11 && has {
			return errors.New("프리팹에는 프로젝트 형식 11이 필요합니다.")
		}
		if next.Version >= 11 && !has {
			return errors.New("프로젝트 형식 11에는 prefabs·prefabInstances 배열과 prefabRuleOrders 맵이 필요합니다.")
		}
	}
	next.promoteVersion()
	*p = next
	return nil
}

func singleLevel(s Scene) GameProject {
	assets := s.Assets
	s.Assets = nil
	p := GameProject{Version: s.Version, Name: s.Name, StartLevelID: "level-1", ActiveLevelID: "level-1", Assets: assets, Levels: []Level{{"level-1", s}}}
	if p.Version >= 8 {
		p.ProjectFunctions = []LogicFunction{}
	}
	if p.Version >= 12 {
		p.Prefabs = []PrefabDefinition{}
		p.PrefabInstances = []PrefabInstance{}
		p.PrefabRuleOrders = map[string][]PrefabRuleSlot{}
	}
	if p.Version >= gameComponentTypesVersion {
		p.ComponentTypes = []ComponentTypeDefinition{}
	}
	if projectHasAssetTags(p) || projectHasAssetProvenance(p) {
		p.promoteVersion()
	}
	return p
}
func (p *GameProject) level(id string) *Level {
	for i := range p.Levels {
		if p.Levels[i].ID == id {
			return &p.Levels[i]
		}
	}
	return nil
}
func (p *GameProject) view(id string) (Scene, error) {
	view, err := p.resolvePrefabLevel(id)
	return view.Scene, err
}
func (p *GameProject) portable() (json.RawMessage, error) {
	if err := gameidentity.ValidateSettings(p.Identity); err != nil {
		return nil, err
	}
	if err := gamerelease.Validate(p.Release); err != nil {
		return nil, err
	}
	if p.Identity != nil || (p.Release != nil && !gamerelease.IsDefault(p.Release)) {
		next := p.editable()
		next.promoteVersion()
		return json.Marshal(next)
	}
	if len(p.AssetSources) > 0 && p.Version < gameProjectAssetSourceVersion {
		next := p.editable()
		next.promoteVersion()
		return json.Marshal(next)
	}
	if projectHasAssetBundleFolders(*p) && p.Version < gameProjectAssetBundleFoldersVersion {
		next := p.editable()
		next.promoteVersion()
		return json.Marshal(next)
	}
	if projectHasAssetTags(*p) && p.Version < gameProjectAssetTagsVersion {
		next := p.editable()
		next.promoteVersion()
		return json.Marshal(next)
	}
	if projectHasAssetProvenance(*p) && p.Version < gameProjectAssetProvenanceVersion {
		next := p.editable()
		next.promoteVersion()
		return json.Marshal(next)
	}
	if projectHasAudioAssets(*p) && p.Version < gameProjectAudioAssetsVersion {
		next := p.editable()
		next.promoteVersion()
		return json.Marshal(next)
	}
	if projectHasMeshAttributes(*p) && p.Version < gameProjectMeshAttributesVersion {
		next := p.editable()
		next.promoteVersion()
		return json.Marshal(next)
	}
	if projectHasTypedAssets(*p) && p.Version < gameProjectTypedAssetsVersion {
		next := p.editable()
		next.promoteVersion()
		return json.Marshal(next)
	}
	if projectHasBaseColorTextures(*p) && p.Version < gameProjectBaseColorAssetsVersion {
		next := p.editable()
		next.promoteVersion()
		return json.Marshal(next)
	}
	if projectHasPBRMaterialSettings(*p) && p.Version < gameProjectPBRMaterialVersion {
		next := p.editable()
		next.promoteVersion()
		return json.Marshal(next)
	}
	if projectHasPBRTextureMaps(*p) && p.Version < gameProjectPBRTextureMapsVersion {
		next := p.editable()
		next.promoteVersion()
		return json.Marshal(next)
	}
	if projectHasPBRAlphaMode(*p) && p.Version < gameProjectPBRAlphaModeVersion {
		next := p.editable()
		next.promoteVersion()
		return json.Marshal(next)
	}
	if projectHasAuthoredLights(*p) && p.Version < gameProjectAuthoredLightsVersion {
		next := p.editable()
		next.promoteVersion()
		return json.Marshal(next)
	}
	if projectHasSkeletalAssets(*p) && p.Version < gameProjectSkeletalAnimationVersion {
		next := p.editable()
		next.promoteVersion()
		return json.Marshal(next)
	}
	if p.UI != nil && p.Version >= 1 && p.Version < gameUIProjectVersion {
		// Import never repairs an under-versioned UI. A new authored library
		// promotes only the writer's copy, preserving the prior undo document.
		next := p.editable()
		next.promoteVersion()
		return json.Marshal(next)
	}
	if p.Version < 3 && p.UI == nil {
		scene, err := p.view(p.ActiveLevelID)
		if err != nil {
			return nil, err
		}
		return json.Marshal(scene)
	}
	return json.Marshal(p)
}
func parseProject(raw json.RawMessage) (GameProject, error) {
	var p GameProject
	version, hasObjects, hasLevels, err := parseProjectHeader(raw)
	if err != nil {
		return p, err
	}
	switch version {
	case gameReleaseFileVersion, gameSaveFileVersion:
		// encoding/json trims surrounding whitespace before invoking custom
		// unmarshalling, so the complete file budget belongs at this boundary.
		if len(raw) > maxGameFileBytes {
			return p, errors.New("메타데이터를 포함한 프로젝트 파일은 32 MiB까지 지원합니다.")
		}
		if err := json.Unmarshal(raw, &p); err != nil {
			return p, err
		}
	case 1, 2:
		var s Scene
		if err := json.Unmarshal(raw, &s); err != nil {
			return p, err
		}
		if sceneHasPBRMaterialSettings(s) {
			return p, errors.New("메시 재질 속성에는 프로젝트 형식 25의 프로젝트 파일이 필요합니다.")
		}
		if sceneHasPBRTextureMaps(s) {
			return p, errors.New("메시 텍스처 맵에는 프로젝트 형식 26의 프로젝트 파일이 필요합니다.")
		}
		if sceneHasPBRAlphaMode(s) {
			return p, errors.New("메시 기본색 이미지 알파 모드에는 프로젝트 형식 27의 프로젝트 파일이 필요합니다.")
		}
		p = singleLevel(s)
	case gameComponentTypesVersion, gameProjectAssetSourceVersion, gameProjectMeshAttributesVersion, gameProjectTypedAssetsVersion, gameProjectBaseColorAssetsVersion, gameProjectAssetBundleFoldersVersion, gameProjectAssetTagsVersion, gameProjectAssetProvenanceVersion, gameProjectHingeVersion, gameProjectAudioAssetsVersion, gameProjectCameraModeVersion, gameProjectPBRMaterialVersion, gameProjectPBRTextureMapsVersion, gameProjectPBRAlphaModeVersion, gameProjectAuthoredLightsVersion, gameProjectSkeletalAnimationVersion, gameProjectAnimationControllerVersion, gameProjectAnimationEventsVersion, gameProjectUpperBodyLayersVersion, gameProjectRootMotionVersion, gameProjectNavigationVersion:
		if err := json.Unmarshal(raw, &p); err != nil {
			return p, err
		}
	case 4, 5, 6, 7, 8, 9, 10, 11, 12, 13:
		if (version == 11 || version == 13) && hasObjects {
			return p, errors.New("프로젝트 형식 11·13은 levels와 공유 라이브러리를 포함한 프로젝트로 저장하세요.")
		}
		if hasObjects && !hasLevels {
			var s Scene
			if err := json.Unmarshal(raw, &s); err != nil {
				return p, err
			}
			if sceneHasPBRMaterialSettings(s) {
				return p, errors.New("메시 재질 속성에는 프로젝트 형식 25의 프로젝트 파일이 필요합니다.")
			}
			if sceneHasPBRTextureMaps(s) {
				return p, errors.New("메시 텍스처 맵에는 프로젝트 형식 26의 프로젝트 파일이 필요합니다.")
			}
			if sceneHasPBRAlphaMode(s) {
				return p, errors.New("메시 기본색 이미지 알파 모드에는 프로젝트 형식 27의 프로젝트 파일이 필요합니다.")
			}
			p = singleLevel(s)
			break
		}
		fallthrough
	case 3:
		if err := json.Unmarshal(raw, &p); err != nil {
			return p, err
		}
	default:
		return p, errors.New("프로젝트 파일 버전을 확인하세요.")
	}
	return p, p.validate()
}

func parseProjectHeader(raw []byte) (version int, hasObjects, hasLevels bool, err error) {
	// Keep the large objects/levels values as slices into raw; RawMessage fields
	// here would make a second project-sized copy before the project is decoded.
	var versionErr error
	_, err = scanTopLevelJSONFieldsWithVisitor(context.Background(), raw, func(key string, value []byte) {
		// Match the prior untagged header struct, including aliases and duplicate
		// keys, while the full project decoder continues enforcing exact schema.
		switch {
		case strings.EqualFold(key, "version"):
			if versionErr == nil {
				// Decode into the accumulated value so null preserves an earlier
				// duplicate exactly as encoding/json does for an integer field.
				versionErr = json.Unmarshal(value, &version)
			}
		case strings.EqualFold(key, "objects"):
			hasObjects = len(value) > 0
		case strings.EqualFold(key, "levels"):
			hasLevels = len(value) > 0
		}
	})
	if err != nil {
		return 0, false, false, err
	}
	if versionErr != nil {
		return 0, false, false, versionErr
	}
	return version, hasObjects, hasLevels, nil
}

func (p *GameProject) validate() error {
	if err := gameidentity.ValidateSettings(p.Identity); err != nil {
		return err
	}
	if err := gamerelease.Validate(p.Release); err != nil {
		return err
	}
	if !validGameProjectCoreVersion(p.Version) || !validName(p.Name) || len(p.Levels) == 0 {
		return errors.New("프로젝트의 형식, 이름 또는 레벨 목록을 확인하세요.")
	}
	if projectHasMeshAttributes(*p) && p.Version < gameProjectMeshAttributesVersion {
		return errors.New("UV와 법선 보존에는 프로젝트 형식 19가 필요합니다.")
	}
	if projectHasTypedAssets(*p) && p.Version < gameProjectTypedAssetsVersion {
		return errors.New("에셋 종류와 PNG 이미지 저장에는 프로젝트 형식 20이 필요합니다.")
	}
	if projectHasBaseColorTextures(*p) && p.Version < gameProjectBaseColorAssetsVersion {
		return errors.New("메시 기본색 이미지 참조에는 프로젝트 형식 21이 필요합니다.")
	}
	if projectHasUVOrigins(*p) && p.Version < gameProjectBaseColorAssetsVersion {
		return errors.New("메시 UV 원점에는 프로젝트 형식 21이 필요합니다.")
	}
	if projectHasAssetBundleFolders(*p) && p.Version < gameProjectAssetBundleFoldersVersion {
		return errors.New("프로젝트 에셋 저장 폴더에는 프로젝트 형식 22가 필요합니다.")
	}
	if projectHasAssetTags(*p) && p.Version < gameProjectAssetTagsVersion {
		return errors.New("프로젝트 에셋 태그에는 프로젝트 형식 35가 필요합니다.")
	}
	if projectHasAssetProvenance(*p) && p.Version < gameProjectAssetProvenanceVersion {
		return errors.New("에셋 출처 메타데이터에는 프로젝트 형식 36이 필요합니다.")
	}
	if projectHasAudioAssets(*p) && p.Version < gameProjectAudioAssetsVersion {
		return errors.New("WAV 오디오 에셋에는 프로젝트 형식 23이 필요합니다.")
	}
	if projectHasPBRMaterialSettings(*p) && p.Version < gameProjectPBRMaterialVersion {
		return errors.New("정적 메시의 거칠기·금속성 재질에는 프로젝트 형식 25가 필요합니다.")
	}
	if projectHasPBRTextureMaps(*p) && p.Version < gameProjectPBRTextureMapsVersion {
		return errors.New("정적 메시의 법선·금속거칠기 이미지에는 프로젝트 형식 26이 필요합니다.")
	}
	if projectHasPBRAlphaMode(*p) && p.Version < gameProjectPBRAlphaModeVersion {
		return errors.New("메시 기본색 이미지 알파 모드에는 프로젝트 형식 27이 필요합니다.")
	}
	if projectHasAuthoredLights(*p) && p.Version < gameProjectAuthoredLightsVersion {
		return errors.New("광원 컴포넌트에는 프로젝트 형식 28이 필요합니다.")
	}
	if projectHasSkeletalAssets(*p) && p.Version < gameProjectSkeletalAnimationVersion {
		return errors.New("스켈레탈 메시와 애니메이션 클립에는 프로젝트 형식 29가 필요합니다.")
	}
	if projectHasAnimationComponents(*p) && p.Version < gameProjectAnimationControllerVersion {
		return errors.New("애니메이션 상태 컨트롤러에는 프로젝트 형식 30이 필요합니다.")
	}
	if projectHasAnimationEvents(*p) && p.Version < gameProjectAnimationEventsVersion {
		return errors.New("공격 애니메이션 이벤트에는 프로젝트 형식 31이 필요합니다.")
	}
	if projectHasUpperBodyAnimationLayers(*p) && p.Version < gameProjectUpperBodyLayersVersion {
		return errors.New("상체 공격 레이어에는 프로젝트 형식 32가 필요합니다.")
	}
	if projectHasRootMotion(*p) && p.Version < gameProjectRootMotionVersion {
		return errors.New("루트 모션에는 프로젝트 형식 33이 필요합니다.")
	}
	if projectUsesNavigationActions(*p) && p.Version < gameProjectNavigationVersion {
		return errors.New("경로 이동 행동에는 프로젝트 형식 34가 필요합니다.")
	}
	if p.DefaultCameraMode != "" && p.Version < gameProjectCameraModeVersion {
		return errors.New("기본 카메라 시점에는 프로젝트 형식 24가 필요합니다.")
	}
	if p.DefaultCameraMode != "" && !validProjectCameraMode(p.DefaultCameraMode) {
		return errors.New("프로젝트 기본 카메라 시점을 확인하세요.")
	}
	if _, err := indexAssets(p.Assets); err != nil {
		return err
	}
	if err := validateProjectAssetBundlePathCollisions(p.Assets, p.AssetSources); err != nil {
		return err
	}
	if p.Version >= gameComponentTypesVersion && p.ComponentTypes == nil || p.Version < gameComponentTypesVersion && (p.ComponentTypes != nil || projectUsesCustomComponents(*p) || projectUsesGameplayComponents(*p)) {
		return errors.New("사용자 컴포넌트 선언과 프로젝트 형식 17이 일치하지 않습니다.")
	}
	if err := validateProjectAssetSources(p.Version, p.Assets, p.AssetSources); err != nil {
		return err
	}
	if err := validateComponentTypeDefinitionsForVersion(p.ComponentTypes, p.Version); err != nil {
		return err
	}
	if p.Version < 11 && (p.Prefabs != nil || p.PrefabInstances != nil || p.PrefabRuleOrders != nil) {
		return errors.New("프리팹 라이브러리와 프로젝트 형식이 일치하지 않습니다.")
	}
	if p.Version >= 11 {
		if p.Prefabs == nil || p.PrefabInstances == nil || p.PrefabRuleOrders == nil {
			return errors.New("프로젝트 형식 11에는 prefabs·prefabInstances 배열과 prefabRuleOrders 맵이 필요합니다.")
		}
		if err := p.validatePrefabDefinitions(); err != nil {
			return err
		}
		resolved, _, err := p.resolvePrefabProject()
		if err != nil {
			return err
		}
		if err := resolved.validateResolved(p.authoringContext()); err != nil {
			return err
		}
	} else if err := p.validateResolved(nil); err != nil {
		return err
	}
	// UI binds only public authored declarations. Flattened prefab-private
	// variables in resolved levels are not a public UI variable namespace.
	return validateGameUI(*p)
}

func (p *GameProject) validateResolved(authoring *AuthoringContext) error {
	if p.Version < 12 && projectUsesLifecycle(*p) {
		return errors.New("공개 생성·nullable actor 기능에는 프로젝트 형식 12가 필요합니다.")
	}
	if p.Version < 8 && p.ProjectFunctions != nil || p.Version >= 8 && p.ProjectFunctions == nil {
		return errors.New("공용 함수 배열과 프로젝트 형식이 일치하지 않습니다.")
	}
	if p.Version < 9 && functionsUseProperties(p.ProjectFunctions) {
		return errors.New("공용 함수의 속성 조회·필요한 기능에는 프로젝트 형식 9가 필요합니다.")
	}
	if p.Version < 10 && functionsUseTimeline(p.ProjectFunctions) {
		return errors.New("공용 함수의 대기·작업·보간에는 프로젝트 형식 10이 필요합니다.")
	}
	if _, err := validateProjectFunctionsWith(p.ProjectFunctions, authoring); err != nil {
		return err
	}
	catalog, err := indexAssets(p.Assets)
	if err != nil {
		return err
	}
	gates := make(map[string]map[string]bool, len(p.Levels))
	customComponentBytes := 0
	for _, l := range p.Levels {
		if !idPattern.MatchString(l.ID) || gates[l.ID] != nil || len(l.Scene.Assets) > 0 {
			return errors.New("레벨 ID는 고유해야 하며 에셋은 프로젝트 라이브러리에 보관해야 합니다.")
		}
		scene := l.Scene.withAuthoring(authoring)
		for _, object := range scene.Objects {
			var definitions []ComponentTypeDefinition
			if authoring != nil {
				definitions = authoring.ComponentTypes
			}
			customBytes, err := validateCustomComponentValues(object.Components, definitions)
			if err != nil {
				return fmt.Errorf("%s: %w", object.Name, err)
			}
			customComponentBytes += customBytes
			if customComponentBytes > maxCustomComponentBytesPerProject {
				return fmt.Errorf("프로젝트의 사용자 컴포넌트 값은 %d MiB까지입니다.", maxCustomComponentBytesPerProject>>20)
			}
		}
		if err := scene.validateWith(catalog, p.ProjectFunctions); err != nil {
			return fmt.Errorf("%s: %w", scene.Name, err)
		}
		if p.Version >= 8 && p.Version < 12 {
			view := scene
			view.Assets = p.Assets
			if err := validateProjectPlaybackBudget(view, p.ProjectFunctions); err != nil {
				return fmt.Errorf("%s: %w", scene.Name, err)
			}
		}
		gates[l.ID] = map[string]bool{}
		for _, o := range scene.Objects {
			if o.hasRole("exit") {
				gates[l.ID][o.ID] = true
			}
		}
	}
	if gates[p.StartLevelID] == nil || gates[p.ActiveLevelID] == nil {
		return errors.New("시작 레벨과 편집 레벨을 확인하세요.")
	}
	for _, l := range p.Levels {
		for _, o := range l.Scene.Objects {
			t := o.Portal
			if t != nil && (p.Version < 3 || !o.hasRole("exit") || t.LevelID == l.ID || gates[t.LevelID] == nil || (t.ActorID != "" && !gates[t.LevelID][t.ActorID])) {
				return fmt.Errorf("%s의 포탈 목적지와 도착 관문을 확인하세요.", o.Name)
			}
		}
	}
	return p.validateGameLogic()
}

// Clone only mutable per-level collections. Imported models are immutable:
// reimport swaps a complete mesh, never mutating its vertex/index arrays.
func (p GameProject) editable() GameProject {
	p.Identity = gameidentity.CloneSettings(p.Identity)
	p.Release = gamerelease.Clone(p.Release)
	p.Levels = slices.Clone(p.Levels)
	for i := range p.Levels {
		p.Levels[i].Scene.Objects = slices.Clone(p.Levels[i].Scene.Objects)
	}
	p.Assets = slices.Clone(p.Assets)
	if p.AssetSources != nil {
		sources := make(map[string]string, len(p.AssetSources))
		for id, source := range p.AssetSources {
			sources[id] = source
		}
		p.AssetSources = sources
	}
	p.UI = cloneGameUI(p.UI)
	p.ProjectFunctions = cloneFunctions(p.ProjectFunctions)
	p.Prefabs = clonePrefabs(p.Prefabs)
	p.PrefabInstances = clonePrefabInstances(p.PrefabInstances)
	p.ComponentTypes = cloneComponentTypes(p.ComponentTypes)
	if p.PrefabRuleOrders != nil {
		orders := make(map[string][]PrefabRuleSlot, len(p.PrefabRuleOrders))
		for id, slots := range p.PrefabRuleOrders {
			orders[id] = slices.Clone(slots)
		}
		p.PrefabRuleOrders = orders
	}
	for i := range p.Levels {
		p.Levels[i].Scene.Logic = cloneLogic(p.Levels[i].Scene.Logic)
		for j := range p.Levels[i].Scene.Objects {
			p.Levels[i].Scene.Objects[j].Components = cloneComponents(p.Levels[i].Scene.Objects[j].Components)
		}
	}
	return p
}

func projectUsesCustomComponents(project GameProject) bool {
	for _, level := range project.Levels {
		for _, object := range level.Scene.Objects {
			if object.Components != nil && object.Components.Custom != nil {
				return true
			}
		}
	}
	for _, prefab := range project.Prefabs {
		for _, object := range prefab.Objects {
			if object.Components != nil && object.Components.Custom != nil {
				return true
			}
		}
	}
	return false
}

func projectUsesGameplayComponents(project GameProject) bool {
	for _, level := range project.Levels {
		for _, object := range level.Scene.Objects {
			if object.Components != nil && object.Components.Gameplay != nil {
				return true
			}
		}
	}
	for _, prefab := range project.Prefabs {
		for _, object := range prefab.Objects {
			if object.Components != nil && object.Components.Gameplay != nil {
				return true
			}
		}
	}
	return false
}
func (p *GameProject) summary() ([]fields, map[string]int) {
	levels := make([]fields, 0, len(p.Levels))
	usage := make(map[string]int)
	for _, l := range p.Levels {
		gates := []fields{}
		for _, o := range l.Scene.Objects {
			if o.AssetID != "" {
				usage[o.AssetID]++
			}
			if o.hasRole("exit") {
				gates = append(gates, fields{"id": o.ID, "name": o.Name})
			}
		}
		levels = append(levels, fields{"id": l.ID, "name": l.Scene.Name, "gates": gates})
	}
	return levels, usage
}

func (p *GameProject) uniqueLevelName(base string) string {
	used := make(map[string]bool, len(p.Levels))
	for _, l := range p.Levels {
		used[strings.ToLower(norm.NFC.String(l.Scene.Name))] = true
	}
	return availableAssetName(base, used)
}
func (p *GameProject) create(s Scene, name string) error {
	name = norm.NFC.String(strings.TrimSpace(name))
	if name == "" {
		name = p.uniqueLevelName("새 레벨")
	}
	if !validName(name) {
		return errors.New("레벨 이름은 1~80자로 입력하세요.")
	}
	id := "level_" + rand.Text()
	s.Name, s.Assets = name, nil
	p.Levels = append(p.Levels, Level{id, s})
	p.ActiveLevelID = id
	p.Version = max(p.Version, 3)
	return nil
}
func (p *GameProject) editLevel(op desktopInput) (string, error) {
	l := p.level(op.LevelID)
	if l == nil {
		return "", errors.New("편집할 레벨을 선택하세요.")
	}
	switch op.Type {
	case "levelSelect":
		p.ActiveLevelID = l.ID
		return "편집 레벨을 열었습니다.", nil
	case "levelStart":
		p.StartLevelID = l.ID
		return "게임의 시작 레벨을 지정했습니다.", nil
	case "levelRename":
		n := norm.NFC.String(strings.TrimSpace(op.Name))
		if !validName(n) {
			return "", errors.New("레벨 이름은 1~80자로 입력하세요.")
		}
		l.Scene.Name = n
		return "레벨 이름을 변경했습니다.", nil
	case "levelDuplicate":
		sourceID := l.ID
		source := clonePrefabScene(l.Scene)
		base := []rune(l.Scene.Name)
		name := p.uniqueLevelName(string(base[:min(len(base), 76)]) + " 복사본")
		if err := p.create(source, name); err != nil {
			return "", err
		}
		ids := map[string]string{}
		for _, instance := range clonePrefabInstances(p.PrefabInstances) {
			if instance.LevelID != sourceID {
				continue
			}
			id := newPrefabID("instance")
			ids[instance.ID] = id
			instance.ID, instance.LevelID = id, p.ActiveLevelID
			p.PrefabInstances = append(p.PrefabInstances, instance)
		}
		if slots, ok := p.PrefabRuleOrders[sourceID]; ok {
			copy := slices.Clone(slots)
			for i := range copy {
				if copy[i].InstanceID != "" {
					copy[i].InstanceID = ids[copy[i].InstanceID]
				}
			}
			p.PrefabRuleOrders[p.ActiveLevelID] = copy
		}
		return "레벨을 복제했습니다.", nil
	case "levelDelete":
		if len(p.Levels) == 1 {
			return "", errors.New("게임에 레벨을 하나 이상 남겨 주세요.")
		}
		id := l.ID
		next := p.editable()
		next.Levels = slices.DeleteFunc(next.Levels, func(l Level) bool { return l.ID == id })
		next.PrefabInstances = slices.DeleteFunc(next.PrefabInstances, func(in PrefabInstance) bool { return in.LevelID == id })
		delete(next.PrefabRuleOrders, id)
		if next.StartLevelID == id {
			next.StartLevelID = next.Levels[0].ID
		}
		if next.ActiveLevelID == id {
			next.ActiveLevelID = next.StartLevelID
		}
		if err := next.repairDestinationsFrom(p); err != nil {
			return "", err
		}
		if err := validateGameUI(next); err != nil {
			return "", err
		}
		*p = next
		return "레벨과 이 레벨로 연결된 포탈 설정을 삭제했습니다.", nil
	}
	return "", errors.New("지원하지 않는 레벨 작업입니다.")
}

// When authored levels/gates are removed, drop the dead level link or use the
// destination's player spawn. Full project imports are validated, never repaired.
func (p *GameProject) repairDestinations() error {
	return p.repairDestinationsFrom(nil)
}

// Authoring commands pass their previous valid project so a newly invalid
// binding is not mistaken for a gate removed by a source/override change.
// Only the clone is published: a missing required level or invalid override
// must not leave a partially repaired project behind.
func (p *GameProject) repairDestinationsFrom(previous *GameProject) error {
	next := p.editable()
	available, _, err := next.portalInventory()
	if err != nil {
		return err
	}
	var prior map[string]map[string]bool
	var priorViews map[string]PrefabLevelView
	if previous != nil {
		if prior, priorViews, err = previous.portalInventory(); err != nil {
			return err
		}
	}
	repair := func(portal Portal) Portal {
		if gates := available[portal.LevelID]; gates != nil && portal.ActorID != "" && !gates[portal.ActorID] && prior[portal.LevelID][portal.ActorID] {
			portal.ActorID = ""
		}
		return portal
	}
	for i := range next.PrefabInstances {
		in := &next.PrefabInstances[i]
		for input, portal := range in.Bindings.Portals {
			if available[portal.LevelID] == nil {
				return fmt.Errorf("프리팹 인스턴스 %s의 필수 포탈 입력 %s가 레벨 %s를 사용합니다. 다른 레벨로 다시 연결하거나, 인스턴스 연결 해제 후 남은 포탈 참조를 정리하세요.", in.ID, input, portal.LevelID)
			}
			if previous != nil {
				old := previous.prefabInstance(in.ID)
				if old == nil || old.Bindings.Portals[input] != portal {
					// An explicit new destination is validated as requested, even
					// if its gate happens to be removed in this same source edit.
					continue
				}
			}
			in.Bindings.Portals[input] = repair(portal)
		}
	}
	definitions := map[string]PrefabDefinition{}
	for _, d := range next.Prefabs {
		definitions[d.ID] = d
	}
	for i := range next.Levels {
		level := &next.Levels[i]
		// Preserve the established ordinary behavior policy: object portals
		// fall back to spawn, but ordinary action portals still reject dangling
		// destinations in validateGameLogic rather than being rewritten here.
		for j := range level.Scene.Objects {
			if portal := level.Scene.Objects[j].Portal; portal != nil {
				if available[portal.LevelID] == nil {
					level.Scene.Objects[j].Portal = nil
				} else if portal.ActorID != "" && !available[portal.LevelID][portal.ActorID] {
					level.Scene.Objects[j].Portal = &Portal{LevelID: portal.LevelID}
				}
			}
		}
		// Resolve after binding repair. Inherited object/action portals already
		// follow their binding; only explicit effective differences need patches.
		view, err := next.resolvePrefabLevelData(*level, definitions)
		if err != nil {
			return err
		}
		oldObjects := map[string]Object{}
		for _, object := range priorViews[level.ID].Scene.Objects {
			oldObjects[object.ID] = object
		}
		for _, object := range view.Scene.Objects {
			origin, owned := view.Objects[object.ID]
			oldPortal := oldObjects[object.ID].Portal
			if !owned || object.Portal == nil || oldPortal == nil || *oldPortal != *object.Portal {
				continue
			}
			updated := object
			if available[object.Portal.LevelID] == nil {
				updated.Portal = nil
			} else {
				fixed := repair(*object.Portal)
				if fixed == *object.Portal {
					continue
				}
				updated.Portal = &fixed
			}
			if err := next.repairPrefabPortalOverride(origin, object, updated); err != nil {
				return err
			}
		}
		if view.Scene.Logic == nil {
			continue
		}
		oldRules, oldFunctions := map[string][]LogicAction{}, map[string][]LogicAction{}
		if logic := priorViews[level.ID].Scene.Logic; logic != nil {
			for _, rule := range logic.Rules {
				oldRules[rule.ID] = rule.Actions
			}
			for _, fn := range logic.Functions {
				oldFunctions[fn.ID] = fn.Actions
			}
		}
		updated := cloneLogic(view.Scene.Logic)
		for j := range updated.Rules {
			if origin, owned := view.Rules[updated.Rules[j].ID]; owned && repairPrefabPortalActions(updated.Rules[j].Actions, oldRules[updated.Rules[j].ID], repair) {
				if err := next.repairPrefabPortalOverride(origin, view.Scene.Logic.Rules[j], updated.Rules[j]); err != nil {
					return err
				}
			}
		}
		for j := range updated.Functions {
			if origin, owned := view.Functions[updated.Functions[j].ID]; owned && repairPrefabPortalActions(updated.Functions[j].Actions, oldFunctions[updated.Functions[j].ID], repair) {
				if err := next.repairPrefabPortalOverride(origin, view.Scene.Logic.Functions[j], updated.Functions[j]); err != nil {
					return err
				}
			}
		}
	}
	*p = next
	return nil
}

func (p GameProject) portalInventory() (map[string]map[string]bool, map[string]PrefabLevelView, error) {
	available := make(map[string]map[string]bool, len(p.Levels))
	views := make(map[string]PrefabLevelView, len(p.Levels))
	definitions := map[string]PrefabDefinition{}
	for _, d := range p.Prefabs {
		definitions[d.ID] = d
	}
	for _, l := range p.Levels {
		view, err := p.resolvePrefabLevelData(l, definitions)
		if err != nil {
			return nil, nil, err
		}
		gates := map[string]bool{}
		for _, o := range view.Scene.Objects {
			if o.hasRole("exit") {
				gates[o.ID] = true
			}
		}
		available[l.ID] = gates
		views[l.ID] = view
	}
	return available, views, nil
}

func repairPrefabPortalActions(actions, previous []LogicAction, repair func(Portal) Portal) bool {
	changed := false
	for i := range actions {
		a := &actions[i]
		if i >= len(previous) || previous[i].Type != a.Type {
			continue
		}
		old := previous[i]
		if a.Type == "portal" && old.LevelID == a.LevelID && old.ActorID == a.ActorID {
			before := Portal{LevelID: a.LevelID, ActorID: a.ActorID}
			if after := repair(before); after != before {
				a.LevelID, a.ActorID = after.LevelID, after.ActorID
				changed = true
			}
		}
		if repairPrefabPortalActions(a.Then, old.Then, repair) {
			changed = true
		}
		if repairPrefabPortalActions(a.Else, old.Else, repair) {
			changed = true
		}
		if repairPrefabPortalActions(a.Actions, old.Actions, repair) {
			changed = true
		}
	}
	return changed
}

func (p *GameProject) repairPrefabPortalOverride(origin PrefabOrigin, before, after any) error {
	oldRaw, err := json.Marshal(before)
	if err != nil {
		return err
	}
	newRaw, err := json.Marshal(after)
	if err != nil {
		return err
	}
	var oldValue, newValue map[string]any
	if err := json.Unmarshal(oldRaw, &oldValue); err != nil {
		return err
	}
	if err := json.Unmarshal(newRaw, &newValue); err != nil {
		return err
	}
	for _, change := range prefabDiffValues(oldValue, newValue, nil) {
		change.Kind, change.SourceID = origin.Kind, origin.SourceID
		if err := prefabMergeOverride(p.prefabInstance(origin.InstanceID), change, newValue); err != nil {
			return err
		}
	}
	return nil
}
