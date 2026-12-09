package studioapp

import (
	"encoding/json"
	"errors"
	"fmt"
)

// replaceAndDeleteProjectAsset moves every serialized reference to a selected
// same-kind asset, then removes the old library entry in the same project edit.
func (p *GameProject) replaceAndDeleteProjectAsset(assetID, replacementAssetID string) (string, error) {
	if p == nil {
		return "", errors.New("프로젝트 에셋을 찾을 수 없습니다.")
	}
	if assetID == "" || replacementAssetID == "" || assetID == replacementAssetID {
		return "", errors.New("삭제할 에셋과 대체 에셋을 각각 선택하세요.")
	}
	removedIndex := p.assetPosition(assetID)
	replacementIndex := p.assetPosition(replacementAssetID)
	if removedIndex < 0 || replacementIndex < 0 {
		return "", errors.New("대체하거나 삭제할 프로젝트 에셋을 찾을 수 없습니다.")
	}
	removed := p.Assets[removedIndex]
	replacement := p.Assets[replacementIndex]
	if removed.assetKind() != replacement.assetKind() {
		return "", errors.New("메시와 PNG 이미지는 같은 종류의 에셋끼리만 대체할 수 있습니다.")
	}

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
	rewritten := rewriteAssetReferenceFields(root, map[string]bool{assetID: true}, replacementAssetID)
	if rewritten == 0 {
		return "", errors.New("대체할 프로젝트 사용처가 없습니다. 사용하지 않는 에셋은 삭제 기능을 사용하세요.")
	}
	if sources, ok := root["assetSources"].(map[string]any); ok {
		delete(sources, assetID)
	}
	assetValues, ok := root["assets"].([]any)
	if !ok {
		return "", errors.New("프로젝트 에셋 목록 형식이 잘못되었습니다.")
	}
	keptAssets := make([]any, 0, len(assetValues)-1)
	removedCount := 0
	for _, value := range assetValues {
		asset, ok := value.(map[string]any)
		if !ok {
			return "", errors.New("프로젝트 에셋 항목 형식이 잘못되었습니다.")
		}
		id, _ := asset["id"].(string)
		if id == assetID {
			removedCount++
			continue
		}
		keptAssets = append(keptAssets, value)
	}
	if removedCount != 1 {
		return "", errors.New("프로젝트 에셋 목록이 변경되었습니다. 최신 목록에서 다시 시도하세요.")
	}
	root["assets"] = keptAssets
	updated, err := json.Marshal(root)
	if err != nil {
		return "", err
	}
	if err := json.Unmarshal(updated, &candidate); err != nil {
		return "", fmt.Errorf("에셋 참조를 다시 확인하지 못했습니다: %w", err)
	}
	candidate.Release, candidate.Identity = release, identity
	if err := candidate.validate(); err != nil {
		return "", fmt.Errorf("대체 에셋 참조를 안전하게 저장하지 못했습니다: %w", err)
	}
	*p = candidate
	return fmt.Sprintf("‘%s’의 사용처 %d건을 ‘%s’로 바꾸고 원본 에셋을 삭제했습니다.", removed.Name, rewritten, replacement.Name), nil
}
