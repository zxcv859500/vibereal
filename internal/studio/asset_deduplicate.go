package studioapp

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
)

type assetDedupSummary struct {
	SHA256         string `json:"sha256"`
	DuplicateCount int    `json:"duplicateCount"`
}

type assetDedupContent struct {
	Kind                  string    `json:"kind"`
	Vertices              []float64 `json:"vertices,omitempty"`
	Indices               []int     `json:"indices,omitempty"`
	Normals               []float64 `json:"normals,omitempty"`
	Texcoords             []float64 `json:"texcoords,omitempty"`
	PNG                   string    `json:"png,omitempty"`
	AudioWAV              string    `json:"audioWav,omitempty"`
	BaseColorImageID      string    `json:"baseColorImageId,omitempty"`
	NormalImageID         string    `json:"normalImageId,omitempty"`
	MetalRoughnessImageID string    `json:"metalRoughnessImageId,omitempty"`
	UVOrigin              string    `json:"uvOrigin,omitempty"`
	Roughness             *float64  `json:"roughness,omitempty"`
	Metalness             *float64  `json:"metalness,omitempty"`
	AlphaMode             string    `json:"alphaMode,omitempty"`
	AlphaCutoff           *float64  `json:"alphaCutoff,omitempty"`
	OBJSource             string    `json:"objSource,omitempty"`
}

type assetDedupGroup struct {
	content []byte
	ids     []string
}

func (p GameProject) assetDedupFingerprint(asset Asset) ([]byte, string, error) {
	content := assetDedupContent{Kind: asset.assetKind()}
	switch content.Kind {
	case "image":
		content.PNG = asset.PNG
	case "audio":
		content.AudioWAV = asset.AudioWAV
	default:
		content.Vertices = asset.Model.Vertices
		content.Indices = asset.Model.Indices
		content.Normals = asset.Model.Normals
		content.Texcoords = asset.Model.Texcoords
		content.BaseColorImageID = asset.BaseColorImageID
		content.NormalImageID = asset.NormalImageID
		content.MetalRoughnessImageID = asset.MetalRoughnessImageID
		content.UVOrigin = asset.UVOrigin
		content.Roughness = asset.Roughness
		content.Metalness = asset.Metalness
		content.AlphaMode = asset.AlphaMode
		content.AlphaCutoff = asset.AlphaCutoff
		content.OBJSource = p.AssetSources[asset.ID]
	}
	canonical, err := json.Marshal(content)
	if err != nil {
		return nil, "", fmt.Errorf("에셋 내용을 지문으로 만들지 못했습니다: %w", err)
	}
	digest := sha256.Sum256(canonical)
	return canonical, hex.EncodeToString(digest[:]), nil
}

// projectAssetDedupSummaries compares canonical render/import content while
// excluding IDs and display names. Mesh references include their texture link
// and retained OBJ source so deduplication never discards different behavior.
func (p GameProject) projectAssetDedupSummaries() (map[string]assetDedupSummary, error) {
	byHash := make(map[string][]*assetDedupGroup, len(p.Assets))
	groups := make([]*assetDedupGroup, 0, len(p.Assets))
	summaries := make(map[string]assetDedupSummary, len(p.Assets))
	for _, asset := range p.Assets {
		canonical, hash, err := p.assetDedupFingerprint(asset)
		if err != nil {
			return nil, err
		}
		idGroups := byHash[hash]
		var match *assetDedupGroup
		for _, group := range idGroups {
			if bytes.Equal(group.content, canonical) {
				match = group
				break
			}
		}
		if match == nil {
			match = &assetDedupGroup{content: append([]byte(nil), canonical...)}
			byHash[hash] = append(idGroups, match)
			groups = append(groups, match)
		}
		match.ids = append(match.ids, asset.ID)
		summaries[asset.ID] = assetDedupSummary{SHA256: hash}
	}
	for _, group := range groups {
		if len(group.ids) < 2 {
			continue
		}
		for _, id := range group.ids {
			summary := summaries[id]
			summary.DuplicateCount = len(group.ids) - 1
			summaries[id] = summary
		}
	}
	return summaries, nil
}

func (p GameProject) projectAssetDedupDuplicateIDs(selectedID string) ([]string, error) {
	selectedIndex := p.assetPosition(selectedID)
	if selectedIndex < 0 {
		return nil, errors.New("중복 정리의 기준 에셋을 찾을 수 없습니다.")
	}
	selectedContent, selectedHash, err := p.assetDedupFingerprint(p.Assets[selectedIndex])
	if err != nil {
		return nil, err
	}
	duplicateIDs := make([]string, 0)
	for _, asset := range p.Assets {
		if asset.ID == selectedID {
			continue
		}
		content, hash, err := p.assetDedupFingerprint(asset)
		if err != nil {
			return nil, err
		}
		if hash == selectedHash && bytes.Equal(content, selectedContent) {
			duplicateIDs = append(duplicateIDs, asset.ID)
		}
	}
	sort.Strings(duplicateIDs)
	return duplicateIDs, nil
}

func (p *GameProject) deduplicateProjectAssets(selectedID string) (string, error) {
	if p == nil {
		return "", errors.New("프로젝트 에셋을 찾을 수 없습니다.")
	}
	selectedIndex := p.assetPosition(selectedID)
	if selectedIndex < 0 {
		return "", errors.New("중복 정리의 기준 에셋을 찾을 수 없습니다.")
	}
	duplicateIDs, err := p.projectAssetDedupDuplicateIDs(selectedID)
	if err != nil {
		return "", err
	}
	if len(duplicateIDs) == 0 {
		return "", errors.New("내용이 같은 다른 프로젝트 에셋이 없습니다.")
	}
	remove := make(map[string]bool, len(duplicateIDs))
	for _, id := range duplicateIDs {
		remove[id] = true
	}
	kept := p.Assets[selectedIndex]
	candidate := p.editable()
	release, identity := candidate.Release, candidate.Identity
	encoded, err := json.Marshal(candidate)
	if err != nil {
		return "", err
	}
	root, err := decodeAssetProjectJSON(encoded)
	if err != nil {
		return "", err
	}
	rewritten := rewriteAssetReferenceFields(root, remove, selectedID)
	if sources, ok := root["assetSources"].(map[string]any); ok {
		for _, id := range duplicateIDs {
			source, exists := sources[id]
			if !exists {
				continue
			}
			if current, hasCurrent := sources[selectedID]; hasCurrent && current != source {
				return "", errors.New("동일 콘텐츠 에셋의 OBJ 원본이 서로 달라 통합하지 않았습니다.")
			}
			sources[selectedID] = source
			delete(sources, id)
		}
	}
	assetValues, ok := root["assets"].([]any)
	if !ok {
		return "", errors.New("프로젝트 에셋 목록 형식이 잘못되었습니다.")
	}
	keptAssets := make([]any, 0, len(assetValues)-len(remove))
	removed := 0
	for _, value := range assetValues {
		asset, ok := value.(map[string]any)
		if !ok {
			return "", errors.New("프로젝트 에셋 항목 형식이 잘못되었습니다.")
		}
		id, _ := asset["id"].(string)
		if remove[id] {
			removed++
			continue
		}
		keptAssets = append(keptAssets, value)
	}
	if removed != len(duplicateIDs) {
		return "", errors.New("중복 정리를 저장하지 않았습니다. 최신 프로젝트를 다시 여세요.")
	}
	root["assets"] = keptAssets
	updated, err := json.Marshal(root)
	if err != nil {
		return "", err
	}
	if err := json.Unmarshal(updated, &candidate); err != nil {
		return "", fmt.Errorf("에셋 참조를 다시 검증하지 못했습니다: %w", err)
	}
	candidate.Release, candidate.Identity = release, identity
	if err := candidate.validate(); err != nil {
		return "", fmt.Errorf("에셋 참조를 안전하게 통합하지 못했습니다: %w", err)
	}
	*p = candidate
	return fmt.Sprintf("‘%s’ 에셋을 유지하고 동일 내용 %d개를 통합했습니다. 프로젝트·프리팹 참조 %d건을 갱신했습니다.", kept.Name, removed, rewritten), nil
}

func decodeAssetProjectJSON(data []byte) (map[string]any, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var root map[string]any
	if err := decoder.Decode(&root); err != nil {
		return nil, err
	}
	if root == nil {
		return nil, errors.New("프로젝트 데이터 형식이 잘못되었습니다.")
	}
	return root, nil
}

func rewriteAssetReferenceFields(value any, remove map[string]bool, keptID string) int {
	count := 0
	switch node := value.(type) {
	case map[string]any:
		if path, ok := node["path"].([]any); ok && len(path) > 0 {
			field, _ := path[len(path)-1].(string)
			if field == "assetId" || field == "baseColorImageId" || field == "normalImageId" || field == "metalRoughnessImageId" {
				if id, ok := node["value"].(string); ok && remove[id] {
					node["value"] = keptID
					count++
				}
			}
		}
		for key, child := range node {
			if key == "assetId" || key == "baseColorImageId" || key == "normalImageId" || key == "metalRoughnessImageId" {
				if id, ok := child.(string); ok && remove[id] {
					node[key] = keptID
					count++
					continue
				}
			}
			count += rewriteAssetReferenceFields(child, remove, keptID)
		}
	case []any:
		for _, child := range node {
			count += rewriteAssetReferenceFields(child, remove, keptID)
		}
	}
	return count
}
