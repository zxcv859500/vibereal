package studioapp

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
)

// This version identifies the projection and its encoding, not the container,
// authored project, or future engine checkpoint version. Changing any of these
// fingerprint rules requires a new domain.
const savegameContentDomain = "ViberealSaveContentV1\x00"

// savegameContentHash fingerprints a complete authored project document. It is
// not an admission check: game identity, data/runtime versions, checkpoint
// validation and resource preparation remain separate restore requirements.
// Nothing here changes the file15/UI13 runtime guards or writes a save slot.
func savegameContentHash(raw json.RawMessage) (string, error) {
	projection, err := savegameContentProjection(raw)
	if err != nil {
		return "", err
	}
	digest := sha256.New()
	_, _ = io.WriteString(digest, savegameContentDomain)
	_, _ = digest.Write(projection)
	return hex.EncodeToString(digest.Sum(nil)), nil
}

func savegameContentProjection(raw json.RawMessage) ([]byte, error) {
	if len(raw) > maxGameFileBytes {
		return nil, errors.New("콘텐츠 지문 입력은 전체 프로젝트 파일 32 MiB까지 지원합니다.")
	}
	// Validate before encoding/json can replace malformed strings or discard
	// duplicate keys, including inside expressions, bindings and excluded metadata.
	if err := validateGameUIUnicode(raw); err != nil {
		return nil, fmt.Errorf("콘텐츠 지문 문자열: %w", err)
	}
	if err := validateSavegameContentKeys(raw); err != nil {
		return nil, err
	}
	schema, err := savegameContentSourceSchema(raw)
	if err != nil {
		return nil, err
	}
	// Reuse every existing authoring validator, even for excluded fields. The
	// source schema above is captured before the parser's version promotions.
	project, err := parseProject(raw)
	if err != nil {
		return nil, err
	}
	usedAudio, err := referencedProjectAudioAssets(project)
	if err != nil {
		return nil, err
	}
	core, err := project.marshalProjectCore()
	if err != nil {
		return nil, err
	}
	var content map[string]any
	decoder := json.NewDecoder(bytes.NewReader(core))
	// Typed numbers already follow the existing writer. RawMessage numbers keep
	// their exact tokens: do not collapse -0, high precision or underflow literals.
	decoder.UseNumber()
	if err := decoder.Decode(&content); err != nil {
		return nil, err
	}
	// Display title, editor selection, source OBJ text and asset provenance do
	// not affect game behavior. Nested names can be observable (actor.name,
	// signal/task names, UI text, etc.).
	delete(content, "name")
	delete(content, "activeLevelId")
	delete(content, "assetSources")
	delete(content, "defaultCameraMode")
	stripAssetAuthoringMetadata := func(assets []any) {
		for _, value := range assets {
			if asset, ok := value.(map[string]any); ok {
				delete(asset, "bundleFolder")
				delete(asset, "tags")
				delete(asset, "license")
				delete(asset, "sourceUrl")
				delete(asset, "creator")
				delete(asset, "creationTool")
			}
		}
	}
	if assets, ok := content["assets"].([]any); ok {
		kept := make([]any, 0, len(assets))
		for _, value := range assets {
			if asset, ok := value.(map[string]any); ok {
				id, _ := asset["id"].(string)
				if asset["kind"] == "audio" && !usedAudio[id] {
					continue
				}
			}
			kept = append(kept, value)
		}
		stripAssetAuthoringMetadata(kept)
		if len(kept) == 0 {
			delete(content, "assets")
		} else {
			content["assets"] = kept
		}
	}
	if levels, ok := content["levels"].([]any); ok {
		for _, value := range levels {
			level, ok := value.(map[string]any)
			if !ok {
				continue
			}
			scene, ok := level["scene"].(map[string]any)
			if !ok {
				continue
			}
			if assets, ok := scene["assets"].([]any); ok {
				stripAssetAuthoringMetadata(assets)
			}
		}
	}
	if version, ok := content["version"].(json.Number); ok {
		if version.String() == "18" {
			content["version"] = json.Number("17")
		} else if version.String() == "35" || version.String() == "36" {
			content["version"] = json.Number("34")
		} else if version.String() == "22" || version.String() == "23" || version.String() == "24" {
			content["version"] = json.Number("21")
		}
	}
	// Core serialization excludes release/identity envelopes. All remaining
	// arrays keep authored order; maps are sorted by encoding/json. No default
	// inference, Unicode normalization or further numeric conversion is applied.
	return json.Marshal(map[string]any{"project": content, "sourceSchema": schema})
}

func referencedProjectAudioAssets(project GameProject) (map[string]bool, error) {
	used := map[string]bool{}
	for _, level := range project.Levels {
		view, err := project.resolvePrefabLevel(level.ID)
		if err != nil {
			return nil, err
		}
		usedInLevel(used, view.Scene)
	}
	// UI button actions are global to the project rather than level scenes, but
	// their referenced WAV bytes still affect gameplay and must invalidate saves.
	usedInGameUI(used, project.UI)
	audio := map[string]bool{}
	for id := range used {
		position := project.assetPosition(id)
		if position >= 0 && project.Assets[position].assetKind() == "audio" {
			audio[id] = true
		}
	}
	return audio, nil
}

// Retain the source versions that existing readers/writers may promote. The
// envelope version is intentionally absent: adding release/identity metadata to
// the same core does not change content. Logic/UI versions remain in the core.
func savegameContentSourceSchema(raw json.RawMessage) (map[string]any, error) {
	var header struct {
		Version int             `json:"version"`
		Project json.RawMessage `json:"project"`
	}
	if err := json.Unmarshal(raw, &header); err != nil {
		return nil, err
	}
	core := raw
	if header.Version == gameReleaseFileVersion || header.Version == gameSaveFileVersion {
		core = header.Project
	}
	var source struct {
		Version int `json:"version"`
		Levels  []struct {
			ID    string `json:"id"`
			Scene struct {
				Version int `json:"version"`
			} `json:"scene"`
		} `json:"levels"`
	}
	if err := json.Unmarshal(core, &source); err != nil {
		return nil, err
	}
	if !validStoredGameProjectCoreVersion(source.Version) || len(source.Levels) == 0 {
		return nil, errors.New("콘텐츠 지문에는 지원되는 내부 프로젝트 형식과 레벨 목록이 필요합니다. 단일 장면 문서는 이 지문 버전에서 지원하지 않습니다.")
	}
	levels := make([]map[string]any, len(source.Levels))
	for i, level := range source.Levels {
		if !slices.Contains([]int{1, 2, 4, 5, 6, 7, 8, 9, 10, 12, 13}, level.Scene.Version) {
			return nil, errors.New("콘텐츠 지문의 원본 장면 형식을 확인하세요.")
		}
		levels[i] = map[string]any{"levelId": level.ID, "sceneVersion": level.Scene.Version}
	}
	projectVersion := source.Version
	if projectVersion == gameProjectAssetSourceVersion {
		projectVersion = gameComponentTypesVersion
	} else if projectVersion == gameProjectAssetBundleFoldersVersion {
		projectVersion = gameProjectBaseColorAssetsVersion
	} else if projectVersion == gameProjectAssetTagsVersion || projectVersion == gameProjectAssetProvenanceVersion {
		projectVersion = gameProjectNavigationVersion
	} else if projectVersion == gameProjectAudioAssetsVersion || projectVersion == gameProjectCameraModeVersion {
		projectVersion = gameProjectBaseColorAssetsVersion
	}
	return map[string]any{"projectVersion": projectVersion, "levels": levels}, nil
}

// Token traversal checks every object, rather than only structs visited by the
// schema parser. It is iterative so untrusted nesting does not recurse on the
// Go stack. The decoder enforces JSON syntax and the complete-document boundary.
func validateSavegameContentKeys(raw json.RawMessage) error {
	// Decoder.Token alone has no nesting ceiling. Keep encoding/json's syntax
	// and depth limit before allocating per-object duplicate-key tracking maps.
	if !json.Valid(raw) {
		return errors.New("콘텐츠 지문 JSON 형식 또는 중첩 깊이를 확인하세요.")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	first, err := decoder.Token()
	if err != nil {
		return err
	}
	if first != json.Delim('{') {
		return errors.New("콘텐츠 지문 입력은 프로젝트 JSON 객체여야 합니다.")
	}
	type frame struct {
		keys    map[string]bool // nil for arrays
		wantKey bool
	}
	stack := []frame{{keys: map[string]bool{}, wantKey: true}}
	for len(stack) > 0 {
		token, err := decoder.Token()
		if err != nil {
			return err
		}
		if token == json.Delim('}') || token == json.Delim(']') {
			stack = stack[:len(stack)-1]
			continue
		}
		current := &stack[len(stack)-1]
		if current.keys != nil && current.wantKey {
			key, ok := token.(string)
			if !ok {
				return errors.New("콘텐츠 지문의 객체 속성 이름을 확인하세요.")
			}
			if current.keys[key] {
				return fmt.Errorf("콘텐츠 지문의 중복 속성 %q를 제거하세요.", key)
			}
			current.keys[key], current.wantKey = true, false
			continue
		}
		current.wantKey = current.keys != nil
		switch token {
		case json.Delim('{'):
			stack = append(stack, frame{keys: map[string]bool{}, wantKey: true})
		case json.Delim('['):
			stack = append(stack, frame{})
		}
	}
	if _, err := decoder.Token(); err != io.EOF {
		return errors.New("콘텐츠 지문 프로젝트 뒤에 다른 데이터가 있습니다.")
	}
	return nil
}
