package studioapp

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

type Asset struct {
	ID                    string          `json:"id"`
	Name                  string          `json:"name"`
	Kind                  string          `json:"kind,omitempty"`
	Model                 Mesh            `json:"model,omitempty"`
	SkeletalGLTF          string          `json:"skeletalGltf,omitempty"`
	SkeletalCenter        []float64       `json:"skeletalCenter,omitempty"`
	AnimationClips        []AnimationClip `json:"animationClips,omitempty"`
	AnimationClip         string          `json:"animationClip,omitempty"`
	PNG                   string          `json:"png,omitempty"`
	AudioWAV              string          `json:"audioWav,omitempty"`
	BaseColorImageID      string          `json:"baseColorImageId,omitempty"`
	NormalImageID         string          `json:"normalImageId,omitempty"`
	MetalRoughnessImageID string          `json:"metalRoughnessImageId,omitempty"`
	UVOrigin              string          `json:"uvOrigin,omitempty"`
	BundleFolder          string          `json:"bundleFolder,omitempty"`
	Tags                  []string        `json:"tags,omitempty"`
	License               string          `json:"license,omitempty"`
	SourceURL             string          `json:"sourceUrl,omitempty"`
	Creator               string          `json:"creator,omitempty"`
	CreationTool          string          `json:"creationTool,omitempty"`
	Roughness             *float64        `json:"roughness,omitempty"`
	Metalness             *float64        `json:"metalness,omitempty"`
	AlphaMode             string          `json:"alphaMode,omitempty"`
	AlphaCutoff           *float64        `json:"alphaCutoff,omitempty"`
}

// AnimationClip describes the named clip metadata preserved alongside a
// self-contained glTF animation payload. Keyframe tracks remain in the glTF.
type AnimationClip struct {
	Name     string  `json:"name"`
	Duration float64 `json:"duration"`
}

const (
	maxProjectAssetPNGBytes       = 16 << 20
	maxProjectAssetImageCount     = 64
	maxProjectAssetImageRGBABytes = 32 << 20
)

func (a Asset) assetKind() string {
	if a.Kind == "" {
		return "mesh"
	}
	return a.Kind
}

func (a Asset) MarshalJSON() ([]byte, error) {
	type wire struct {
		ID                    string          `json:"id"`
		Name                  string          `json:"name"`
		Kind                  string          `json:"kind,omitempty"`
		Model                 *Mesh           `json:"model,omitempty"`
		SkeletalGLTF          string          `json:"skeletalGltf,omitempty"`
		SkeletalCenter        []float64       `json:"skeletalCenter,omitempty"`
		AnimationClips        []AnimationClip `json:"animationClips,omitempty"`
		AnimationClip         string          `json:"animationClip,omitempty"`
		PNG                   string          `json:"png,omitempty"`
		AudioWAV              string          `json:"audioWav,omitempty"`
		BaseColorImageID      string          `json:"baseColorImageId,omitempty"`
		NormalImageID         string          `json:"normalImageId,omitempty"`
		MetalRoughnessImageID string          `json:"metalRoughnessImageId,omitempty"`
		UVOrigin              string          `json:"uvOrigin,omitempty"`
		BundleFolder          string          `json:"bundleFolder,omitempty"`
		Tags                  []string        `json:"tags,omitempty"`
		License               string          `json:"license,omitempty"`
		SourceURL             string          `json:"sourceUrl,omitempty"`
		Creator               string          `json:"creator,omitempty"`
		CreationTool          string          `json:"creationTool,omitempty"`
		Roughness             *float64        `json:"roughness,omitempty"`
		Metalness             *float64        `json:"metalness,omitempty"`
		AlphaMode             string          `json:"alphaMode,omitempty"`
		AlphaCutoff           *float64        `json:"alphaCutoff,omitempty"`
	}
	result := wire{ID: a.ID, Name: a.Name, Kind: a.Kind, BundleFolder: a.BundleFolder, Tags: a.Tags, License: a.License, SourceURL: a.SourceURL, Creator: a.Creator, CreationTool: a.CreationTool}
	switch a.assetKind() {
	case "mesh":
		result.Model = &a.Model
		result.SkeletalGLTF = a.SkeletalGLTF
		result.SkeletalCenter = a.SkeletalCenter
		result.AnimationClips = a.AnimationClips
		result.AnimationClip = a.AnimationClip
		result.BaseColorImageID = a.BaseColorImageID
		result.NormalImageID = a.NormalImageID
		result.MetalRoughnessImageID = a.MetalRoughnessImageID
		result.UVOrigin = a.UVOrigin
		result.Roughness = a.Roughness
		result.Metalness = a.Metalness
		result.AlphaMode = a.AlphaMode
		result.AlphaCutoff = a.AlphaCutoff
	case "image":
		if a.BaseColorImageID != "" || a.NormalImageID != "" || a.MetalRoughnessImageID != "" || a.Roughness != nil || a.Metalness != nil || a.AlphaMode != "" || a.AlphaCutoff != nil || a.SkeletalGLTF != "" || len(a.SkeletalCenter) != 0 || len(a.AnimationClips) != 0 || a.AnimationClip != "" {
			return nil, errors.New("PNG 이미지 에셋에는 재질 참조를 저장할 수 없습니다.")
		}
		result.PNG = a.PNG
	case "audio":
		if a.BaseColorImageID != "" || a.NormalImageID != "" || a.MetalRoughnessImageID != "" || a.Roughness != nil || a.Metalness != nil || a.AlphaMode != "" || a.AlphaCutoff != nil || a.SkeletalGLTF != "" || len(a.SkeletalCenter) != 0 || len(a.AnimationClips) != 0 || a.AnimationClip != "" {
			return nil, errors.New("WAV 오디오 에셋에는 재질 속성을 저장할 수 없습니다.")
		}
		result.AudioWAV = a.AudioWAV
	default:
		return nil, errors.New("에셋 종류를 확인하세요.")
	}
	return json.Marshal(result)
}

func (a Asset) validate() error {
	_, err := a.validateWithImageInfo()
	return err
}

// validateStructure checks the asset record without inflating image pixels.
// Project validation uses validateWithImageInfo through indexAssets so all
// images share the same aggregate count, byte and decoded-pixel budgets.
func (a Asset) validateStructure() error {
	if !idPattern.MatchString(a.ID) || !validName(a.Name) {
		return errors.New("에셋의 이름 또는 ID를 확인하세요. 에셋 ID는 고유해야 합니다.")
	}
	if err := validateProjectAssetBundleFolder(a.BundleFolder); err != nil {
		return err
	}
	if tags, err := normalizeProjectAssetTags(a.Tags); err != nil {
		return err
	} else if !slices.Equal(tags, a.Tags) {
		return errors.New("에셋 태그는 공백을 정리하고 NFC 형식으로 저장해야 합니다.")
	}
	metadata, err := normalizeProjectAssetProvenance(projectAssetProvenance{License: a.License, SourceURL: a.SourceURL, Creator: a.Creator, CreationTool: a.CreationTool})
	if err != nil {
		return err
	}
	if metadata.License != a.License || metadata.SourceURL != a.SourceURL || metadata.Creator != a.Creator || metadata.CreationTool != a.CreationTool {
		return errors.New("에셋 출처 메타데이터는 공백을 정리하고 NFC 형식으로 저장해야 합니다.")
	}
	switch a.assetKind() {
	case "mesh":
		if a.PNG != "" || a.AudioWAV != "" {
			return errors.New("메시 에셋에는 이미지·오디오 파일을 저장할 수 없습니다.")
		}
		if err := validateSkeletalAsset(a); err != nil {
			return err
		}
		if a.UVOrigin != "" && (a.UVOrigin != "top-left" && a.UVOrigin != "bottom-left" || len(a.Model.Texcoords) == 0) {
			return errors.New("메시 UV 원점은 UV가 있는 top-left 또는 bottom-left 에셋이어야 합니다.")
		}
		if a.BaseColorImageID != "" && !idPattern.MatchString(a.BaseColorImageID) {
			return errors.New("기본색 이미지 에셋 ID를 확인하세요.")
		}
		if a.NormalImageID != "" && !idPattern.MatchString(a.NormalImageID) {
			return errors.New("법선 이미지 에셋 ID를 확인하세요.")
		}
		if a.MetalRoughnessImageID != "" && !idPattern.MatchString(a.MetalRoughnessImageID) {
			return errors.New("금속·거칠기 이미지 에셋 ID를 확인하세요.")
		}
		if a.Roughness != nil && !within(*a.Roughness, 0, 1) {
			return errors.New("재질 거칠기는 0~1 사이여야 합니다.")
		}
		if a.Metalness != nil && !within(*a.Metalness, 0, 1) {
			return errors.New("재질 금속성은 0~1 사이여야 합니다.")
		}
		if a.AlphaMode != "" && a.AlphaMode != "OPAQUE" && a.AlphaMode != "MASK" && a.AlphaMode != "BLEND" {
			return errors.New("재질 alphaMode는 OPAQUE, MASK 또는 BLEND여야 합니다.")
		}
		if a.AlphaMode != "" && a.BaseColorImageID == "" {
			return errors.New("재질 alphaMode에는 기본색 PNG 이미지가 필요합니다.")
		}
		if a.AlphaCutoff != nil && (a.AlphaMode != "MASK" || !within(*a.AlphaCutoff, 0, 1)) {
			return errors.New("MASK 재질의 alphaCutoff는 0~1 사이여야 합니다.")
		}
		return a.Model.validate()
	case "image":
		if a.Kind != "image" || a.AudioWAV != "" || a.BaseColorImageID != "" || a.NormalImageID != "" || a.MetalRoughnessImageID != "" || a.UVOrigin != "" || a.Roughness != nil || a.Metalness != nil || a.AlphaMode != "" || a.AlphaCutoff != nil || a.SkeletalGLTF != "" || len(a.SkeletalCenter) != 0 || len(a.AnimationClips) != 0 || a.AnimationClip != "" || a.PNG == "" || len(a.PNG) > base64.StdEncoding.EncodedLen(gameUIMaxImageBytes) || a.Model.Name != "" || len(a.Model.Vertices) != 0 || len(a.Model.Indices) != 0 || len(a.Model.Normals) != 0 || len(a.Model.Texcoords) != 0 {
			return errors.New("PNG 이미지 에셋의 형식을 확인하세요.")
		}
		return nil
	case "audio":
		if a.Kind != "audio" || a.AudioWAV == "" || len(a.AudioWAV) > base64.StdEncoding.EncodedLen(maxProjectAssetWAVFileBytes) || a.PNG != "" || a.BaseColorImageID != "" || a.NormalImageID != "" || a.MetalRoughnessImageID != "" || a.UVOrigin != "" || a.Roughness != nil || a.Metalness != nil || a.AlphaMode != "" || a.AlphaCutoff != nil || a.SkeletalGLTF != "" || len(a.SkeletalCenter) != 0 || len(a.AnimationClips) != 0 || a.AnimationClip != "" || a.Model.Name != "" || len(a.Model.Vertices) != 0 || len(a.Model.Indices) != 0 || len(a.Model.Normals) != 0 || len(a.Model.Texcoords) != 0 {
			return errors.New("WAV 오디오 에셋의 형식을 확인하세요.")
		}
		wav, err := base64.StdEncoding.Strict().DecodeString(a.AudioWAV)
		if err != nil {
			return errors.New("WAV 오디오 데이터의 base64 형식이 잘못되었습니다.")
		}
		_, err = inspectProjectWAV(wav)
		return err
	default:
		return errors.New("지원하지 않는 에셋 종류입니다.")
	}
}

func (a Asset) validateWithImageInfo() (gameUIImageInfo, error) {
	if err := a.validateStructure(); err != nil {
		return gameUIImageInfo{}, err
	}
	if a.assetKind() == "image" {
		return inspectGameUIPNG(a.PNG)
	}
	return gameUIImageInfo{}, nil
}

func meshHasAuthoringAttributes(mesh Mesh) bool {
	return len(mesh.Normals) != 0 || len(mesh.Texcoords) != 0
}

func projectHasMeshAttributes(project GameProject) bool {
	for _, asset := range project.Assets {
		if meshHasAuthoringAttributes(asset.Model) {
			return true
		}
	}
	for _, level := range project.Levels {
		for _, object := range level.Scene.Objects {
			if object.Model != nil && meshHasAuthoringAttributes(*object.Model) {
				return true
			}
		}
	}
	for _, prefab := range project.Prefabs {
		for _, object := range prefab.Objects {
			if object.Model != nil && meshHasAuthoringAttributes(*object.Model) {
				return true
			}
		}
	}
	for _, instance := range project.PrefabInstances {
		for _, override := range instance.Overrides {
			if override.Kind != "object" || override.Remove || len(override.Path) == 0 || override.Path[0] != "model" {
				continue
			}
			if len(override.Path) == 1 {
				var model Mesh
				if json.Unmarshal(override.Value, &model) == nil && meshHasAuthoringAttributes(model) {
					return true
				}
				continue
			}
			if len(override.Path) == 2 && (override.Path[1] == "normals" || override.Path[1] == "texcoords") {
				var values []float64
				if json.Unmarshal(override.Value, &values) == nil && len(values) != 0 {
					return true
				}
			}
		}
	}
	return false
}

func projectHasTypedAssets(project GameProject) bool {
	for _, asset := range project.Assets {
		if asset.Kind != "" || asset.assetKind() == "image" {
			return true
		}
	}
	return false
}

func projectHasAudioAssets(project GameProject) bool {
	for _, asset := range project.Assets {
		if asset.assetKind() == "audio" {
			return true
		}
	}
	return false
}

func projectHasBaseColorTextures(project GameProject) bool {
	for _, asset := range project.Assets {
		if asset.BaseColorImageID != "" {
			return true
		}
	}
	return false
}

func projectHasUVOrigins(project GameProject) bool {
	for _, asset := range project.Assets {
		if asset.UVOrigin != "" {
			return true
		}
	}
	return false
}

func projectHasAssetBundleFolders(project GameProject) bool {
	for _, asset := range project.Assets {
		if asset.BundleFolder != "" {
			return true
		}
	}
	return false
}

func projectHasAssetTags(project GameProject) bool {
	for _, asset := range project.Assets {
		if len(asset.Tags) != 0 {
			return true
		}
	}
	return false
}

type projectAssetProvenance struct {
	License      string `json:"license,omitempty"`
	SourceURL    string `json:"sourceUrl,omitempty"`
	Creator      string `json:"creator,omitempty"`
	CreationTool string `json:"creationTool,omitempty"`
}

func projectHasAssetProvenance(project GameProject) bool {
	for _, asset := range project.Assets {
		if asset.License != "" || asset.SourceURL != "" || asset.Creator != "" || asset.CreationTool != "" {
			return true
		}
	}
	return false
}

func normalizeProjectAssetProvenance(value projectAssetProvenance) (projectAssetProvenance, error) {
	value.License = norm.NFC.String(strings.TrimSpace(value.License))
	value.SourceURL = norm.NFC.String(strings.TrimSpace(value.SourceURL))
	value.Creator = norm.NFC.String(strings.TrimSpace(value.Creator))
	value.CreationTool = norm.NFC.String(strings.TrimSpace(value.CreationTool))
	for _, field := range []struct {
		name string
		text string
		max  int
	}{{"라이선스", value.License, 128}, {"제작자", value.Creator, 120}, {"제작 도구", value.CreationTool, 120}, {"출처 URL", value.SourceURL, 2048}} {
		if utf8.RuneCountInString(field.text) > field.max {
			return projectAssetProvenance{}, fmt.Errorf("에셋 %s는 %d자까지 입력할 수 있습니다.", field.name, field.max)
		}
		for _, r := range field.text {
			if unicode.IsControl(r) {
				return projectAssetProvenance{}, fmt.Errorf("에셋 %s에 제어 문자를 사용할 수 없습니다.", field.name)
			}
		}
	}
	if len(value.SourceURL) > 2048 {
		return projectAssetProvenance{}, errors.New("출처 URL은 UTF-8 2048바이트까지 입력할 수 있습니다.")
	}
	if value.SourceURL != "" {
		parsed, err := url.Parse(value.SourceURL)
		if err != nil {
			return projectAssetProvenance{}, errors.New("출처 URL은 사용자 정보가 없는 절대 HTTP 또는 HTTPS 주소여야 합니다.")
		}
		parsed.Scheme = strings.ToLower(parsed.Scheme)
		if (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" || parsed.User != nil || parsed.Opaque != "" {
			return projectAssetProvenance{}, errors.New("출처 URL은 사용자 정보가 없는 절대 HTTP 또는 HTTPS 주소여야 합니다.")
		}
		value.SourceURL = parsed.String()
	}
	return value, nil
}

func clearAssetAuthoringMetadata(assets []Asset) {
	for i := range assets {
		assets[i].Tags = nil
		assets[i].License = ""
		assets[i].SourceURL = ""
		assets[i].Creator = ""
		assets[i].CreationTool = ""
	}
}

func clearProjectAssetAuthoringMetadata(project *GameProject) {
	project.Assets = slices.Clone(project.Assets)
	clearAssetAuthoringMetadata(project.Assets)
	for i := range project.Levels {
		project.Levels[i].Scene.Assets = slices.Clone(project.Levels[i].Scene.Assets)
		clearAssetAuthoringMetadata(project.Levels[i].Scene.Assets)
	}
}

func normalizeProjectAssetTags(tags []string) ([]string, error) {
	const maxTags, maxTagRunes = 16, 32
	if len(tags) > maxTags {
		return nil, fmt.Errorf("에셋 태그는 최대 %d개까지 입력할 수 있습니다.", maxTags)
	}
	normalized := make([]string, 0, len(tags))
	seen := make(map[string]struct{}, len(tags))
	for _, raw := range tags {
		tag := norm.NFC.String(strings.TrimSpace(raw))
		if tag == "" || utf8.RuneCountInString(tag) > maxTagRunes || strings.ContainsAny(tag, ",\r\n") {
			return nil, fmt.Errorf("각 태그는 쉼표 없이 1~%d자로 입력하세요.", maxTagRunes)
		}
		for _, r := range tag {
			if unicode.IsControl(r) {
				return nil, errors.New("에셋 태그에 제어 문자를 사용할 수 없습니다.")
			}
		}
		key := norm.NFC.String(foldUnicodeCaseless(tag))
		if _, exists := seen[key]; exists {
			return nil, errors.New("같은 에셋 태그를 중복 입력할 수 없습니다.")
		}
		seen[key] = struct{}{}
		normalized = append(normalized, tag)
	}
	return normalized, nil
}

// x/text's fold table uses the opposite Cherokee case for some inputs. Map
// both Cherokee cases to the stable uppercase representatives from Unicode's
// default CaseFolding data so every platform gets the same caseless key.
func foldUnicodeCaseless(value string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 0xab70 && r <= 0xabbf:
			return r - 0x97d0
		case r >= 0x13f8 && r <= 0x13fd:
			return r - 8
		default:
			return r
		}
	}, cases.Fold().String(value))
}

func projectHasPBRMaterialSettings(project GameProject) bool {
	for _, asset := range project.Assets {
		if asset.Roughness != nil || asset.Metalness != nil {
			return true
		}
	}
	for _, level := range project.Levels {
		for _, asset := range level.Scene.Assets {
			if asset.Roughness != nil || asset.Metalness != nil {
				return true
			}
		}
	}
	return false
}

func projectHasPBRTextureMaps(project GameProject) bool {
	for _, asset := range project.Assets {
		if asset.NormalImageID != "" || asset.MetalRoughnessImageID != "" {
			return true
		}
	}
	for _, level := range project.Levels {
		for _, asset := range level.Scene.Assets {
			if asset.NormalImageID != "" || asset.MetalRoughnessImageID != "" {
				return true
			}
		}
	}
	return false
}

func projectHasPBRAlphaMode(project GameProject) bool {
	for _, asset := range project.Assets {
		if asset.AlphaMode != "" || asset.AlphaCutoff != nil {
			return true
		}
	}
	for _, level := range project.Levels {
		for _, asset := range level.Scene.Assets {
			if asset.AlphaMode != "" || asset.AlphaCutoff != nil {
				return true
			}
		}
	}
	return false
}

func projectHasAuthoredLights(project GameProject) bool {
	hasLights := func(objects []Object) bool {
		for _, object := range objects {
			if object.Components != nil && object.Components.Light != nil {
				return true
			}
		}
		return false
	}
	for _, level := range project.Levels {
		if hasLights(level.Scene.Objects) {
			return true
		}
	}
	return false
}

func projectHasSkeletalAssets(project GameProject) bool {
	for _, asset := range project.Assets {
		if asset.SkeletalGLTF != "" {
			return true
		}
	}
	return false
}

func projectHasAnimationComponents(project GameProject) bool {
	for _, level := range project.Levels {
		for _, object := range level.Scene.Objects {
			if object.Components != nil && object.Components.Animation != nil {
				return true
			}
		}
	}
	return false
}

func projectHasAnimationEvents(project GameProject) bool {
	for _, level := range project.Levels {
		for _, object := range level.Scene.Objects {
			if object.Components != nil && object.Components.Animation != nil && len(object.Components.Animation.Events) > 0 {
				return true
			}
		}
	}
	return false
}

func projectHasUpperBodyAnimationLayers(project GameProject) bool {
	for _, level := range project.Levels {
		for _, object := range level.Scene.Objects {
			if object.Components != nil && object.Components.Animation != nil && object.Components.Animation.UpperBodyRoot != "" {
				return true
			}
		}
	}
	return false
}

func projectHasRootMotion(project GameProject) bool {
	for _, level := range project.Levels {
		for _, object := range level.Scene.Objects {
			if object.Components != nil && object.Components.Animation != nil && object.Components.Animation.RootMotionNode != "" {
				return true
			}
		}
	}
	return false
}

func projectHasUnsupportedNativeShadowLights(project GameProject) bool {
	for _, level := range project.Levels {
		for _, object := range level.Scene.Objects {
			if object.Components != nil && object.Components.Light != nil && object.Components.Light.CastShadow && object.Components.Light.Kind != "directional" {
				return true
			}
		}
	}
	return false
}

func sceneHasUnsupportedNativeShadow(raw json.RawMessage) bool {
	var scene Scene
	if json.Unmarshal(raw, &scene) != nil {
		return false
	}
	for _, object := range scene.Objects {
		if object.Components != nil && object.Components.Light != nil && object.Components.Light.CastShadow && object.Components.Light.Kind != "directional" {
			return true
		}
	}
	return false
}

func sceneHasPBRMaterialSettings(scene Scene) bool {
	for _, asset := range scene.Assets {
		if asset.Roughness != nil || asset.Metalness != nil {
			return true
		}
	}
	return false
}

func sceneHasPBRTextureMaps(scene Scene) bool {
	for _, asset := range scene.Assets {
		if asset.NormalImageID != "" || asset.MetalRoughnessImageID != "" {
			return true
		}
	}
	return false
}

func sceneHasPBRAlphaMode(scene Scene) bool {
	for _, asset := range scene.Assets {
		if asset.AlphaMode != "" || asset.AlphaCutoff != nil {
			return true
		}
	}
	return false
}

func validateProjectAssetSources(version int, assets []Asset, sources map[string]string) error {
	if len(sources) != 0 && version < gameProjectAssetSourceVersion {
		return errors.New("OBJ 원본 보존에는 프로젝트 형식 18이 필요합니다.")
	}
	if len(sources) == 0 {
		return nil
	}
	assetIDs := make(map[string]bool, len(assets))
	for _, asset := range assets {
		if asset.assetKind() == "mesh" {
			assetIDs[asset.ID] = true
		}
	}
	var total int
	for id, source := range sources {
		if !idPattern.MatchString(id) || !assetIDs[id] {
			return errors.New("OBJ 원본은 프로젝트의 에셋 ID를 참조해야 합니다.")
		}
		if len(source) == 0 || len(source) > maxProjectFileBytes || !utf8.ValidString(source) || strings.ContainsRune(source, '\x00') {
			return errors.New("OBJ 원본은 UTF-8 텍스트 1~2 MiB여야 합니다.")
		}
		total += len(source)
		if total > maxGameFileBytes {
			return errors.New("프로젝트 OBJ 원본은 총 32 MiB까지 저장할 수 있습니다.")
		}
	}
	return nil
}

func (a *Asset) UnmarshalJSON(data []byte) error {
	fields, err := objectFields(data)
	if err != nil {
		return err
	}
	var wire struct {
		ID                    string          `json:"id"`
		Name                  string          `json:"name"`
		Kind                  string          `json:"kind,omitempty"`
		Model                 json.RawMessage `json:"model,omitempty"`
		SkeletalGLTF          string          `json:"skeletalGltf,omitempty"`
		SkeletalCenter        []float64       `json:"skeletalCenter,omitempty"`
		AnimationClips        []AnimationClip `json:"animationClips,omitempty"`
		AnimationClip         string          `json:"animationClip,omitempty"`
		PNG                   string          `json:"png,omitempty"`
		AudioWAV              string          `json:"audioWav,omitempty"`
		BaseColorImageID      string          `json:"baseColorImageId,omitempty"`
		NormalImageID         string          `json:"normalImageId,omitempty"`
		MetalRoughnessImageID string          `json:"metalRoughnessImageId,omitempty"`
		UVOrigin              string          `json:"uvOrigin,omitempty"`
		BundleFolder          string          `json:"bundleFolder,omitempty"`
		Tags                  []string        `json:"tags,omitempty"`
		License               string          `json:"license,omitempty"`
		SourceURL             string          `json:"sourceUrl,omitempty"`
		Creator               string          `json:"creator,omitempty"`
		CreationTool          string          `json:"creationTool,omitempty"`
		Roughness             *float64        `json:"roughness,omitempty"`
		Metalness             *float64        `json:"metalness,omitempty"`
		AlphaMode             string          `json:"alphaMode,omitempty"`
		AlphaCutoff           *float64        `json:"alphaCutoff,omitempty"`
	}
	if err := decodeRequired(data, &wire, "id", "name"); err != nil {
		return err
	}
	next := Asset{ID: wire.ID, Name: wire.Name, Kind: wire.Kind, SkeletalGLTF: normalizeStoredSkeletalGLTFDefaultScene(wire.SkeletalGLTF), SkeletalCenter: wire.SkeletalCenter, AnimationClips: wire.AnimationClips, AnimationClip: wire.AnimationClip, PNG: wire.PNG, AudioWAV: wire.AudioWAV, BaseColorImageID: wire.BaseColorImageID, NormalImageID: wire.NormalImageID, MetalRoughnessImageID: wire.MetalRoughnessImageID, UVOrigin: wire.UVOrigin, BundleFolder: wire.BundleFolder, Tags: wire.Tags, License: wire.License, SourceURL: wire.SourceURL, Creator: wire.Creator, CreationTool: wire.CreationTool, Roughness: wire.Roughness, Metalness: wire.Metalness, AlphaMode: wire.AlphaMode, AlphaCutoff: wire.AlphaCutoff}
	_, modelPresent := fields["model"]
	_, pngPresent := fields["png"]
	_, audioPresent := fields["audioWav"]
	_, imageIDPresent := fields["baseColorImageId"]
	_, normalImageIDPresent := fields["normalImageId"]
	_, metalRoughnessImageIDPresent := fields["metalRoughnessImageId"]
	_, uvOriginPresent := fields["uvOrigin"]
	_, roughnessPresent := fields["roughness"]
	_, metalnessPresent := fields["metalness"]
	_, alphaModePresent := fields["alphaMode"]
	_, alphaCutoffPresent := fields["alphaCutoff"]
	if err := rejectNullFields(data, "roughness", "metalness", "alphaCutoff", "skeletalGltf", "skeletalCenter", "animationClips", "animationClip"); err != nil {
		return err
	}
	if rawFolder, present := fields["bundleFolder"]; present && bytes.Equal(bytes.TrimSpace(rawFolder), []byte("null")) {
		return errors.New("에셋 저장 폴더는 null일 수 없습니다.")
	}
	if rawTags, present := fields["tags"]; present && bytes.Equal(bytes.TrimSpace(rawTags), []byte("null")) {
		return errors.New("에셋 태그는 null일 수 없습니다.")
	}
	for _, key := range []string{"license", "sourceUrl", "creator", "creationTool"} {
		if raw, present := fields[key]; present && bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
			return fmt.Errorf("에셋 %s는 null일 수 없습니다.", key)
		}
	}
	if uvOriginPresent && wire.UVOrigin == "" {
		return errors.New("메시 UV 원점에는 빈 문자열을 사용할 수 없습니다.")
	}
	if alphaModePresent && wire.AlphaMode == "" {
		return errors.New("재질 alphaMode에는 빈 문자열을 사용할 수 없습니다.")
	}
	if _, kindPresent := fields["kind"]; kindPresent && wire.Kind == "" {
		return errors.New("에셋 종류에는 빈 문자열을 사용할 수 없습니다.")
	}
	switch next.assetKind() {
	case "mesh":
		if !modelPresent || pngPresent || audioPresent || bytes.Equal(bytes.TrimSpace(wire.Model), []byte("null")) || imageIDPresent && !idPattern.MatchString(wire.BaseColorImageID) || normalImageIDPresent && !idPattern.MatchString(wire.NormalImageID) || metalRoughnessImageIDPresent && !idPattern.MatchString(wire.MetalRoughnessImageID) {
			return errors.New("메시 에셋에는 model 속성이 필요하며 이미지·오디오 속성은 허용되지 않습니다.")
		}
		if err := json.Unmarshal(wire.Model, &next.Model); err != nil {
			return err
		}
		if len(next.AnimationClips) == 0 && (fields["animationClips"] != nil || next.AnimationClip != "" || next.SkeletalGLTF != "" || len(next.SkeletalCenter) != 0) {
			return errors.New("스켈레탈 에셋의 glTF payload·클립·중심 자료가 함께 필요합니다.")
		}
	case "image":
		if wire.Kind != "image" || !pngPresent || audioPresent || modelPresent || fields["skeletalGltf"] != nil || fields["skeletalCenter"] != nil || fields["animationClips"] != nil || fields["animationClip"] != nil || imageIDPresent || normalImageIDPresent || metalRoughnessImageIDPresent || uvOriginPresent || roughnessPresent || metalnessPresent || alphaModePresent || alphaCutoffPresent || bytes.Equal(bytes.TrimSpace(fields["png"]), []byte("null")) {
			return errors.New("PNG 이미지 에셋에는 png 문자열만 저장해야 합니다.")
		}
	case "audio":
		if wire.Kind != "audio" || !audioPresent || pngPresent || modelPresent || fields["skeletalGltf"] != nil || fields["skeletalCenter"] != nil || fields["animationClips"] != nil || fields["animationClip"] != nil || imageIDPresent || normalImageIDPresent || metalRoughnessImageIDPresent || uvOriginPresent || roughnessPresent || metalnessPresent || alphaModePresent || alphaCutoffPresent || bytes.Equal(bytes.TrimSpace(fields["audioWav"]), []byte("null")) {
			return errors.New("WAV 오디오 에셋에는 audioWav 문자열만 저장해야 합니다.")
		}
	default:
		return errors.New("지원하지 않는 에셋 종류입니다.")
	}
	*a = next
	return nil
}

func (d *desktop) importOBJ(ctx context.Context, raw json.RawMessage, op desktopInput) (json.RawMessage, string, error) {
	next, msg, _, err := d.importOBJWithSource(ctx, raw, op)
	return next, msg, err
}

type assetSourceUpdate struct {
	AssetID string
	Text    string
	Remove  bool
}

func (d *desktop) importOBJWithSource(ctx context.Context, raw json.RawMessage, op desktopInput) (json.RawMessage, string, *assetSourceUpdate, error) {
	return d.importModelWithSource(ctx, raw, op)
}

func (d *desktop) importModelWithSource(ctx context.Context, raw json.RawMessage, op desktopInput) (json.RawMessage, string, *assetSourceUpdate, error) {
	var scene Scene
	if err := json.Unmarshal(raw, &scene); err != nil {
		return nil, "", nil, err
	}
	var replacing *Asset
	if op.Type == "assetReimport" {
		i := scene.assetPosition(op.AssetID)
		if i < 0 {
			return nil, "", nil, errors.New("다시 가져올 프로젝트 에셋을 선택하세요.")
		}
		replacing = &scene.Assets[i]
	}
	name := []rune(norm.NFC.String(filepath.Base(op.Path)))
	if len(name) > 80 {
		ext := filepath.Ext(op.Path)
		name = name[:80]
		if strings.EqualFold(ext, ".png") || strings.EqualFold(ext, ".obj") || strings.EqualFold(ext, ".gltf") || strings.EqualFold(ext, ".glb") || strings.EqualFold(ext, ".wav") {
			copy(name[76:], []rune(ext))
		}
	}
	var mesh Mesh
	var imagePNG string
	var audioWAV string
	var sourceText string
	var uvOrigin string
	var skeletalGLTF string
	var skeletalCenter []float64
	var animationClips []AnimationClip
	var animationClip string
	switch strings.ToLower(filepath.Ext(op.Path)) {
	case ".png":
		if op.Type == "obj" {
			return nil, "", nil, errors.New("PNG 이미지는 오브젝트 모델로 직접 적용할 수 없습니다.")
		}
		pngData, err := readGameUIImage(op.Path)
		if err != nil {
			return nil, "", nil, err
		}
		imagePNG = pngData
	case ".wav":
		if op.Type == "obj" {
			return nil, "", nil, errors.New("WAV 오디오는 오브젝트 모델로 적용할 수 없습니다.")
		}
		if replacing != nil && replacing.assetKind() != "audio" {
			return nil, "", nil, errors.New("WAV 파일은 오디오 에셋에 다시 연결하세요.")
		}
		wav, err := readSizedFile(op.Path, maxProjectAssetWAVFileBytes)
		if err != nil {
			return nil, "", nil, err
		}
		if _, err := inspectProjectWAV(wav); err != nil {
			return nil, "", nil, err
		}
		audioWAV = base64.StdEncoding.EncodeToString(wav)
	case ".obj":
		uvOrigin = "bottom-left"
		if replacing != nil && replacing.assetKind() != "mesh" {
			return nil, "", nil, errors.New("이 종류의 에셋은 원래 파일 형식으로 다시 가져오세요.")
		}
		text, err := readAsset(op.Path)
		if err != nil {
			return nil, "", nil, err
		}
		if len(text) == 0 || len(text) > maxProjectFileBytes || !utf8.Valid(text) || strings.ContainsRune(string(text), '\x00') {
			return nil, "", nil, errors.New("OBJ 원본은 NUL이 없는 UTF-8 텍스트 2 MiB 이하여야 합니다.")
		}
		if err := d.app.job(ctx, fields{"kind": "obj", "text": string(text), "name": string(name)}, &mesh); err != nil {
			return nil, "", nil, err
		}
		sourceText = string(text)
	case ".gltf", ".glb":
		uvOrigin = "top-left"
		if replacing != nil && replacing.assetKind() != "mesh" {
			return nil, "", nil, errors.New("이 종류의 에셋은 원래 파일 형식으로 다시 가져오세요.")
		}
		var center [3]float64
		var err error
		mesh, skeletalGLTF, center, animationClips, err = importAnimatedGLTFAsset(ctx, op.Path, string(name))
		if err != nil {
			return nil, "", nil, err
		}
		if skeletalGLTF != "" {
			skeletalCenter = []float64{center[0], center[1], center[2]}
			animationClip = animationClips[0].Name
		}
	default:
		return nil, "", nil, errors.New("PNG 이미지, PCM WAV 오디오 또는 OBJ·glTF·GLB 모델을 선택하세요.")
	}
	if len(mesh.Texcoords) == 0 {
		uvOrigin = ""
	}
	msg := "프로젝트에 에셋을 가져왔습니다."
	var sourceUpdate *assetSourceUpdate
	switch op.Type {
	case "assetImport":
		if imagePNG != "" {
			scene.addImageAsset(string(name), imagePNG)
		} else if audioWAV != "" {
			scene.addAudioAsset(string(name), audioWAV)
		} else {
			scene.addAsset(mesh)
			scene.Assets[len(scene.Assets)-1].UVOrigin = uvOrigin
			scene.Assets[len(scene.Assets)-1].SkeletalGLTF = skeletalGLTF
			scene.Assets[len(scene.Assets)-1].SkeletalCenter = skeletalCenter
			scene.Assets[len(scene.Assets)-1].AnimationClips = animationClips
			scene.Assets[len(scene.Assets)-1].AnimationClip = animationClip
		}
		asset := scene.Assets[len(scene.Assets)-1]
		if sourceText != "" {
			sourceUpdate = &assetSourceUpdate{AssetID: asset.ID, Text: sourceText}
		}
	case "assetReimport":
		if imagePNG != "" {
			if replacing.assetKind() != "image" {
				return nil, "", nil, errors.New("메시 에셋은 OBJ, glTF 또는 GLB 파일로 다시 가져오세요.")
			}
			replacing.PNG = imagePNG
		} else if audioWAV != "" {
			if replacing.assetKind() != "audio" {
				return nil, "", nil, errors.New("WAV 파일은 오디오 에셋에 다시 연결하세요.")
			}
			replacing.AudioWAV = audioWAV
		} else {
			if replacing.assetKind() != "mesh" {
				return nil, "", nil, errors.New("이미지 에셋은 PNG 파일로 다시 가져오세요.")
			}
			previousClip := replacing.AnimationClip
			replacing.Model = mesh
			replacing.UVOrigin = uvOrigin
			replacing.SkeletalGLTF = skeletalGLTF
			replacing.SkeletalCenter = skeletalCenter
			replacing.AnimationClips = animationClips
			replacing.AnimationClip = animationClip
			if len(animationClips) != 0 && previousClip != "" {
				for _, clip := range animationClips {
					if clip.Name == previousClip {
						replacing.AnimationClip = previousClip
						break
					}
				}
			}
		}
		if sourceText != "" {
			sourceUpdate = &assetSourceUpdate{AssetID: replacing.ID, Text: sourceText}
		} else if _, hasSource := d.project.AssetSources[replacing.ID]; hasSource {
			sourceUpdate = &assetSourceUpdate{AssetID: replacing.ID, Remove: true}
		}
		msg = "에셋과 이 에셋을 사용하는 프로젝트를 갱신했습니다."
	case "obj":
		var target *Object
		for i := range scene.Objects {
			if scene.Objects[i].ID == op.Selection {
				target = &scene.Objects[i]
				break
			}
		}
		if target == nil {
			return nil, "", nil, errors.New("모델을 적용할 오브젝트를 선택하세요.")
		}
		target.Model, target.AssetID = &mesh, ""
		// Replacing the selected actor's appearance explicitly enables the
		// imported mesh. Library reimports leave per-entity render choices alone.
		if target.Type == "entity" {
			components := *target.Components
			components.Render = &RenderComponent{Shape: "model"}
			target.Components = &components
		}
		msg = "모델 외형을 교체했습니다."
	}
	next, err := json.Marshal(scene)
	return next, msg, sourceUpdate, err
}

func (s *Scene) assetPosition(id string) int {
	return slices.IndexFunc(s.Assets, func(a Asset) bool { return a.ID == id })
}

func (p GameProject) assetPosition(id string) int {
	return slices.IndexFunc(p.Assets, func(a Asset) bool { return a.ID == id })
}

type assetCatalog struct {
	byID              map[string]*Asset
	vertices, indices int
}

const maxPBRTextureLinkDiagnostics = 16

func validatePBRTextureLinks(assets []Asset, byID map[string]*Asset) error {
	diagnostics := make([]string, 0, maxPBRTextureLinkDiagnostics)
	total := 0
	appendDiagnostic := func(message string) {
		total++
		if len(diagnostics) < maxPBRTextureLinkDiagnostics {
			diagnostics = append(diagnostics, message)
		}
	}
	for _, asset := range assets {
		if !idPattern.MatchString(asset.ID) || !validName(asset.Name) {
			continue
		}
		for _, ref := range []struct{ id, label string }{
			{asset.BaseColorImageID, "기본색"},
			{asset.NormalImageID, "법선"},
			{asset.MetalRoughnessImageID, "금속·거칠기"},
		} {
			if ref.id == "" {
				continue
			}
			subject := "메시"
			if asset.assetKind() != "mesh" {
				subject = "에셋"
			}
			context := fmt.Sprintf("%s ‘%s’ (ID: %s)의 %s 텍스처", subject, asset.Name, asset.ID, ref.label)
			if asset.assetKind() != "mesh" {
				appendDiagnostic(context + "는 정적 메시 에셋에만 연결할 수 있습니다")
				continue
			}
			image, ok := byID[ref.id]
			if !ok {
				appendDiagnostic(fmt.Sprintf("%s가 PNG 이미지 에셋 ID ‘%s’를 찾지 못했습니다", context, ref.id))
			} else if image.assetKind() != "image" {
				appendDiagnostic(fmt.Sprintf("%s가 PNG 이미지가 아닌 에셋 ID ‘%s’를 가리킵니다", context, ref.id))
			}
			if len(asset.Model.Texcoords) == 0 {
				appendDiagnostic(context + "에 UV 좌표가 없습니다")
			}
		}
	}
	if total == 0 {
		return nil
	}
	message := "PBR 텍스처 연결 오류: " + strings.Join(diagnostics, "; ")
	if omitted := total - len(diagnostics); omitted > 0 {
		message += fmt.Sprintf("; 그 외 진단 %d건", omitted)
	}
	return errors.New(message)
}

func projectAudioAssetIDs(assets []Asset) map[string]bool {
	ids := make(map[string]bool)
	for _, asset := range assets {
		if asset.assetKind() == "audio" {
			ids[asset.ID] = true
		}
	}
	return ids
}

func projectAudioAssetIDsFromCatalog(catalog assetCatalog) map[string]bool {
	ids := make(map[string]bool)
	for id, asset := range catalog.byID {
		if asset.assetKind() == "audio" {
			ids[id] = true
		}
	}
	return ids
}

func indexAssets(library []Asset) (assetCatalog, error) {
	catalog := assetCatalog{byID: make(map[string]*Asset, len(library))}
	for i := range library {
		a := &library[i]
		if catalog.byID[a.ID] != nil {
			return assetCatalog{}, errors.New("에셋의 이름 또는 ID를 확인하세요. 에셋 ID는 고유해야 합니다.")
		}
		catalog.byID[a.ID] = a
	}
	if err := validatePBRTextureLinks(library, catalog.byID); err != nil {
		return assetCatalog{}, err
	}
	var imageBytes, imageRGBABytes, audioBytes int64
	imageCount, audioCount := 0, 0
	for i := range library {
		a := &library[i]
		if a.assetKind() == "image" {
			imageCount++
			imageBytes += int64(len(a.PNG))
			if imageCount > maxProjectAssetImageCount {
				return assetCatalog{}, fmt.Errorf("프로젝트 PNG 이미지는 %d개까지 저장할 수 있습니다.", maxProjectAssetImageCount)
			}
			if imageBytes > maxProjectAssetPNGBytes {
				return assetCatalog{}, fmt.Errorf("프로젝트 PNG 에셋은 합계 %d MiB까지 저장할 수 있습니다.", maxProjectAssetPNGBytes>>20)
			}
		} else if a.assetKind() == "audio" {
			audioCount++
			audioBytes += int64(len(a.AudioWAV))
			if audioCount > maxProjectAssetWAVCount {
				return assetCatalog{}, fmt.Errorf("프로젝트 WAV 오디오는 %d개까지 저장할 수 있습니다.", maxProjectAssetWAVCount)
			}
			if audioBytes > maxProjectAssetWAVBytes {
				return assetCatalog{}, fmt.Errorf("프로젝트 WAV 에셋은 base64 합계 %d MiB까지 저장할 수 있습니다.", maxProjectAssetWAVBytes>>20)
			}
		}
		imageInfo, err := a.validateWithImageInfo()
		if err != nil {
			return assetCatalog{}, fmt.Errorf("에셋 %s: %w", a.Name, err)
		}
		if !idPattern.MatchString(a.ID) || !validName(a.Name) {
			return assetCatalog{}, errors.New("에셋의 이름 또는 ID를 확인하세요. 에셋 ID는 고유해야 합니다.")
		}
		if a.assetKind() == "mesh" {
			catalog.vertices += len(a.Model.Vertices)
			catalog.indices += len(a.Model.Indices)
		} else {
			imageRGBABytes += imageInfo.RGBABytes
			if imageRGBABytes > maxProjectAssetImageRGBABytes {
				return assetCatalog{}, fmt.Errorf("프로젝트 PNG 이미지의 디코딩된 픽셀 합계는 %d MiB까지입니다.", maxProjectAssetImageRGBABytes>>20)
			}
		}
	}
	return catalog, nil
}

func (s *Scene) addAsset(mesh Mesh) {
	name := norm.NFC.String(strings.TrimSpace(strings.TrimSuffix(mesh.Name, filepath.Ext(mesh.Name))))
	if name == "" {
		name = "모델"
	}
	used := make(map[string]bool, len(s.Assets))
	for _, asset := range s.Assets {
		used[strings.ToLower(norm.NFC.String(asset.Name))] = true
	}
	name = availableAssetName(name, used)
	s.Assets = append(s.Assets, Asset{ID: "asset_" + rand.Text(), Name: name, Model: mesh})
}

func (s *Scene) addImageAsset(filename, png string) {
	name := norm.NFC.String(strings.TrimSpace(strings.TrimSuffix(filename, filepath.Ext(filename))))
	if name == "" {
		name = "이미지"
	}
	used := make(map[string]bool, len(s.Assets))
	for _, asset := range s.Assets {
		used[strings.ToLower(norm.NFC.String(asset.Name))] = true
	}
	name = availableAssetName(name, used)
	id := "image_" + rand.Text()
	for s.assetPosition(id) >= 0 {
		id = "image_" + rand.Text()
	}
	s.Assets = append(s.Assets, Asset{ID: id, Name: name, Kind: "image", PNG: png})
}

func (s *Scene) addAudioAsset(filename, wav string) {
	name := norm.NFC.String(strings.TrimSpace(strings.TrimSuffix(filename, filepath.Ext(filename))))
	if name == "" {
		name = "오디오"
	}
	used := make(map[string]bool, len(s.Assets))
	for _, asset := range s.Assets {
		used[strings.ToLower(norm.NFC.String(asset.Name))] = true
	}
	name = availableAssetName(name, used)
	id := "audio_" + rand.Text()
	for s.assetPosition(id) >= 0 {
		id = "audio_" + rand.Text()
	}
	s.Assets = append(s.Assets, Asset{ID: id, Name: name, Kind: "audio", AudioWAV: wav})
}

func availableAssetName(name string, used map[string]bool) string {
	base := []rune(name)
	for i := 2; used[strings.ToLower(name)]; i++ {
		suffix := " " + strconv.Itoa(i)
		name = string(base[:min(len(base), 80-len(suffix))]) + suffix
	}
	return name
}

func (s *Scene) editAsset(op desktopInput) (string, error) {
	i := s.assetPosition(op.AssetID)
	if i >= 0 {
		a := &s.Assets[i]
		switch op.Type {
		case "assetPlace":
			if a.assetKind() != "mesh" {
				return "", errors.New("이미지·오디오 에셋은 레벨에 모델로 배치할 수 없습니다.")
			}
			used := make(map[string]bool, len(s.Objects))
			for _, obj := range s.Objects {
				used[strings.ToLower(norm.NFC.String(obj.Name))] = true
			}
			o := s.addObject("rock", availableAssetName(norm.NFC.String(a.Name), used))
			o.AssetID = a.ID
			return "레벨에 에셋을 배치했습니다.", nil
		case "assetRename":
			name := norm.NFC.String(strings.TrimSpace(op.Name))
			if !validName(name) {
				return "", errors.New("에셋 이름은 1~80자로 입력하세요.")
			}
			a.Name = name
			return "에셋 이름을 변경했습니다.", nil
		case "assetStorageFolderSet":
			folder := op.BundleFolder
			if err := validateProjectAssetBundleFolder(folder); err != nil {
				return "", err
			}
			if folder == a.BundleFolder {
				return "에셋 저장 폴더에 변경 사항이 없습니다.", nil
			}
			a.BundleFolder = folder
			if folder == "" {
				return "에셋 파일과 OBJ 원본을 프로젝트 기본 폴더로 이동하도록 표시했습니다. 프로젝트를 저장하면 반영됩니다.", nil
			}
			return "에셋 파일과 OBJ 원본을 프로젝트 폴더로 이동하도록 표시했습니다. 프로젝트를 저장하면 반영됩니다.", nil
		case "assetTagsSet":
			tags, err := normalizeProjectAssetTags(op.Tags)
			if err != nil {
				return "", err
			}
			if slices.Equal(tags, a.Tags) {
				return "에셋 태그에 변경 사항이 없습니다.", nil
			}
			a.Tags = tags
			return "에셋 태그를 저장했습니다.", nil
		case "assetMetadataSet":
			tags, err := normalizeProjectAssetTags(op.Tags)
			if err != nil {
				return "", err
			}
			metadata, err := normalizeProjectAssetProvenance(projectAssetProvenance{License: op.License, SourceURL: op.SourceURL, Creator: op.Creator, CreationTool: op.CreationTool})
			if err != nil {
				return "", err
			}
			if slices.Equal(tags, a.Tags) && metadata.License == a.License && metadata.SourceURL == a.SourceURL && metadata.Creator == a.Creator && metadata.CreationTool == a.CreationTool {
				return "에셋 메타데이터에 변경 사항이 없습니다.", nil
			}
			a.Tags = tags
			a.License, a.SourceURL, a.Creator, a.CreationTool = metadata.License, metadata.SourceURL, metadata.Creator, metadata.CreationTool
			return "에셋 태그와 출처 메타데이터를 저장했습니다.", nil
		case "assetBaseColorSet":
			if a.assetKind() != "mesh" {
				return "", errors.New("기본색 이미지를 연결할 정적 메시 에셋을 선택하세요.")
			}
			imageID := strings.TrimSpace(op.BaseColorImageID)
			if imageID != "" {
				imageIndex := s.assetPosition(imageID)
				if imageIndex < 0 || s.Assets[imageIndex].assetKind() != "image" {
					return "", errors.New("프로젝트 PNG 이미지 에셋을 선택하세요.")
				}
				if len(a.Model.Texcoords) == 0 {
					return "", errors.New("메시 UV가 없어 기본색 이미지를 연결할 수 없습니다.")
				}
			}
			a.BaseColorImageID = imageID
			if imageID == "" {
				a.AlphaMode = ""
				a.AlphaCutoff = nil
				return "기본색 이미지 연결을 해제했습니다.", nil
			}
			return "정적 메시의 기본색 이미지를 연결했습니다.", nil
		case "assetPBRTextureMapsSet":
			if a.assetKind() != "mesh" {
				return "", errors.New("텍스처 맵을 연결할 정적 메시 에셋을 선택하세요.")
			}
			for _, ref := range []struct{ id, label string }{
				{op.NormalImageID, "법선"}, {op.MetalRoughnessImageID, "금속·거칠기"},
			} {
				if ref.id == "" {
					continue
				}
				imageIndex := s.assetPosition(strings.TrimSpace(ref.id))
				if imageIndex < 0 || s.Assets[imageIndex].assetKind() != "image" {
					return "", fmt.Errorf("프로젝트 PNG %s 이미지를 선택하세요.", ref.label)
				}
				if len(a.Model.Texcoords) == 0 {
					return "", errors.New("메시 UV가 없어 텍스처 맵을 연결할 수 없습니다.")
				}
			}
			a.NormalImageID = strings.TrimSpace(op.NormalImageID)
			a.MetalRoughnessImageID = strings.TrimSpace(op.MetalRoughnessImageID)
			return "정적 메시의 법선·금속거칠기 텍스처를 저장했습니다.", nil
		case "assetDelete":
			// Take a value copy before removing the array element. Removing a
			// middle entry may reuse the slot occupied by the original asset.
			mediaAsset := a.assetKind() != "mesh"
			if a.assetKind() == "image" {
				for _, candidate := range s.Assets {
					if candidate.BaseColorImageID == a.ID || candidate.NormalImageID == a.ID || candidate.MetalRoughnessImageID == a.ID {
						return "", errors.New("이 PNG 이미지는 메시 재질에서 사용 중입니다. 먼저 재질에서 연결을 해제하세요.")
					}
				}
			}
			model := a.Model
			for j := range s.Objects {
				o := &s.Objects[j]
				if o.AssetID == a.ID {
					o.AssetID, o.Model = "", &model
				}
			}
			s.Assets = append(s.Assets[:i], s.Assets[i+1:]...)
			if mediaAsset {
				return "프로젝트 미디어 라이브러리에서 에셋을 삭제했습니다.", nil
			}
			return "라이브러리에서 에셋을 삭제했습니다. 배치한 모델은 유지됩니다.", nil
		}
	}
	return "", errors.New("관리할 프로젝트 에셋을 선택하세요.")
}

func usedInLevel(used map[string]bool, s Scene) {
	for _, o := range s.Objects {
		if o.AssetID != "" {
			used[o.AssetID] = true
		}
	}
	if s.Logic != nil {
		_ = walkLogicActions(s.Logic, func(action LogicAction) error {
			if action.Type == "playAudio" && action.AudioAssetID != "" {
				used[action.AudioAssetID] = true
			}
			return nil
		})
	}
}

func usedInActionBlocks(used map[string]bool, blocks ...[]LogicAction) {
	rules := make([]LogicRule, len(blocks))
	for i, actions := range blocks {
		rules[i].Actions = actions
	}
	_ = walkLogicActions(&GameplayLogic{Rules: rules}, func(action LogicAction) error {
		if action.Type == "playAudio" && action.AudioAssetID != "" {
			used[action.AudioAssetID] = true
		}
		return nil
	})
}

func usedInGameUI(used map[string]bool, ui *GameUI) {
	if ui == nil {
		return
	}
	var blocks [][]LogicAction
	for _, screen := range ui.Screens {
		for _, node := range screen.Nodes {
			if node.OnClick != nil && node.OnClick.Kind == "actions" {
				blocks = append(blocks, node.OnClick.Actions)
			}
		}
	}
	usedInActionBlocks(used, blocks...)
}

func referencedAssets(library []Asset, used map[string]bool) []Asset {
	// Material images are dependencies of their mesh assets. Resolve the
	// closure before filtering so runtime copies never lose texture pixels.
	for changed := true; changed; {
		changed = false
		for _, asset := range library {
			if !used[asset.ID] {
				continue
			}
			for _, imageID := range []string{asset.BaseColorImageID, asset.NormalImageID, asset.MetalRoughnessImageID} {
				if imageID != "" && !used[imageID] {
					used[imageID] = true
					changed = true
				}
			}
		}
	}
	var result []Asset
	for _, asset := range library {
		if used[asset.ID] {
			result = append(result, asset)
		}
	}
	return result
}

// The editor needs the entire library, while rendering and simulation only
// need meshes placed in this level. This also bounds the child IPC packet as
// authors add unused assets or place them exclusively in another level.
func (s Scene) forPlayback() Scene {
	used := make(map[string]bool)
	usedInLevel(used, s)
	s.Assets = referencedAssets(s.Assets, used)
	return s
}
