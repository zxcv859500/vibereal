package studioapp

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode"
)

const maxAssetUsageDetails = 128

func (p GameProject) assetUsageDocument(assetID string) (string, string, error) {
	var asset *Asset
	for i := range p.Assets {
		if p.Assets[i].ID == assetID {
			asset = &p.Assets[i]
			break
		}
	}
	if asset == nil {
		return "", "", errors.New("프로젝트 에셋을 찾을 수 없습니다. 목록을 새로 고친 뒤 다시 선택하세요.")
	}

	levelNames := make(map[string]string, len(p.Levels))
	for _, level := range p.Levels {
		levelNames[level.ID] = level.Scene.Name
	}
	instancesByPrefab := make(map[string][]PrefabInstance)
	for _, instance := range p.PrefabInstances {
		instancesByPrefab[instance.PrefabID] = append(instancesByPrefab[instance.PrefabID], instance)
	}

	placements := make([]string, 0)
	for _, level := range p.Levels {
		for _, object := range level.Scene.Objects {
			if object.AssetID != assetID {
				continue
			}
			placements = append(placements, fmt.Sprintf("레벨 ‘%s’ · 액터 ‘%s’ (ID: %s)", assetUsageLabel(level.Scene.Name), assetUsageLabel(object.Name), object.ID))
		}
	}

	type prefabUse struct {
		name, id, objectName, objectID string
		instances                      []PrefabInstance
	}
	prefabUses := make([]prefabUse, 0)
	for _, prefab := range p.Prefabs {
		for _, object := range prefab.Objects {
			if object.AssetID != assetID {
				continue
			}
			prefabUses = append(prefabUses, prefabUse{
				name: assetUsageLabel(prefab.Name), id: prefab.ID, objectName: assetUsageLabel(object.Name), objectID: object.ID,
				instances: instancesByPrefab[prefab.ID],
			})
		}
	}
	sort.Slice(prefabUses, func(i, j int) bool {
		if prefabUses[i].name != prefabUses[j].name {
			return prefabUses[i].name < prefabUses[j].name
		}
		if prefabUses[i].id != prefabUses[j].id {
			return prefabUses[i].id < prefabUses[j].id
		}
		return prefabUses[i].objectID < prefabUses[j].objectID
	})
	for i := range prefabUses {
		sort.Slice(prefabUses[i].instances, func(a, b int) bool {
			left, right := prefabUses[i].instances[a], prefabUses[i].instances[b]
			if levelNames[left.LevelID] != levelNames[right.LevelID] {
				return levelNames[left.LevelID] < levelNames[right.LevelID]
			}
			return left.ID < right.ID
		})
	}

	materialTextureUsers := make([]string, 0)
	baseColorCount := 0
	if asset.assetKind() == "image" {
		for _, candidate := range p.Assets {
			if candidate.assetKind() == "mesh" && (candidate.BaseColorImageID == assetID || candidate.NormalImageID == assetID || candidate.MetalRoughnessImageID == assetID) {
				roles := make([]string, 0, 3)
				if candidate.BaseColorImageID == assetID {
					roles = append(roles, "기본색")
					baseColorCount++
				}
				if candidate.NormalImageID == assetID {
					roles = append(roles, "법선")
				}
				if candidate.MetalRoughnessImageID == assetID {
					roles = append(roles, "금속·거칠기")
				}
				meshLevels := make([]string, 0)
				directPlacements := 0
				for _, level := range p.Levels {
					for _, object := range level.Scene.Objects {
						if object.AssetID == candidate.ID {
							meshLevels = append(meshLevels, level.Scene.Name)
							directPlacements++
						}
					}
				}
				sort.Strings(meshLevels)
				meshLevels = uniqueStrings(meshLevels)
				where := fmt.Sprintf("레벨 직접 배치 %d개", directPlacements)
				if len(meshLevels) != 0 {
					where += " (" + strings.Join(meshLevels, ", ") + ")"
				}
				prefabNames, prefabInstanceIDs, prefabLevels := make([]string, 0), make(map[string]struct{}), make([]string, 0)
				prefabReferences := 0
				for _, prefab := range p.Prefabs {
					for _, object := range prefab.Objects {
						if object.AssetID != candidate.ID {
							continue
						}
						prefabReferences++
						prefabNames = append(prefabNames, assetUsageLabel(prefab.Name))
						for _, instance := range instancesByPrefab[prefab.ID] {
							prefabInstanceIDs[instance.ID] = struct{}{}
							if name := levelNames[instance.LevelID]; name != "" {
								prefabLevels = append(prefabLevels, name)
							}
						}
					}
				}
				sort.Strings(prefabNames)
				prefabNames = uniqueStrings(prefabNames)
				sort.Strings(prefabLevels)
				prefabLevels = uniqueStrings(prefabLevels)
				if prefabReferences != 0 {
					where += fmt.Sprintf(" · 프리팹 원본 참조 %d개, 인스턴스 %d개", prefabReferences, len(prefabInstanceIDs))
					if len(prefabNames) != 0 {
						where += " (‘" + strings.Join(prefabNames, "’, ‘") + "’)"
					}
					if len(prefabLevels) != 0 {
						where += " · 인스턴스 레벨: " + strings.Join(prefabLevels, ", ")
					}
				}
				materialTextureUsers = append(materialTextureUsers, fmt.Sprintf("메시 ‘%s’ (ID: %s) · %s 텍스처 · %s", assetUsageLabel(candidate.Name), candidate.ID, strings.Join(roles, ", "), where))
			}
		}
		sort.Strings(materialTextureUsers)
	}

	kind := "정적 메시"
	if asset.assetKind() == "image" {
		kind = "PNG 이미지"
	} else if asset.assetKind() == "audio" {
		kind = "WAV 오디오"
	}
	var text strings.Builder
	fmt.Fprintf(&text, "에셋: %s\n종류: %s\n\n", assetUsageLabel(asset.Name), kind)
	fmt.Fprintf(&text, "레벨 직접 배치: %d\n프리팹 원본 참조: %d\n", len(placements), len(prefabUses))
	instanceIDs := make(map[string]struct{})
	for _, use := range prefabUses {
		for _, instance := range use.instances {
			instanceIDs[instance.ID] = struct{}{}
		}
	}
	fmt.Fprintf(&text, "해당 프리팹 인스턴스: %d\n", len(instanceIDs))
	if asset.assetKind() == "image" {
		fmt.Fprintf(&text, "메시 기본색 연결: %d\n메시 재질 텍스처 연결: %d\n", baseColorCount, len(materialTextureUsers))
	}

	details := make([]string, 0, len(placements)+len(prefabUses)+len(materialTextureUsers))
	details = append(details, placements...)
	for _, use := range prefabUses {
		levels := make([]string, 0, len(use.instances))
		for _, instance := range use.instances {
			if name := levelNames[instance.LevelID]; name != "" {
				levels = append(levels, name)
			}
		}
		sort.Strings(levels)
		levels = uniqueStrings(levels)
		where := "미배치"
		if len(levels) != 0 {
			where = "레벨: " + strings.Join(levels, ", ")
		}
		details = append(details, fmt.Sprintf("프리팹 ‘%s’ · 오브젝트 ‘%s’ (ID: %s) · 인스턴스 %d개 · %s",
			use.name, use.objectName, use.objectID, len(use.instances), where))
	}
	details = append(details, materialTextureUsers...)
	sort.Strings(details)
	shown := len(details)
	if shown > maxAssetUsageDetails {
		shown = maxAssetUsageDetails
	}
	if shown == 0 {
		text.WriteString("\n참조된 위치가 없습니다.\n")
	} else {
		text.WriteString("\n사용처\n")
		for _, line := range details[:shown] {
			text.WriteString("• ")
			text.WriteString(line)
			text.WriteByte('\n')
		}
	}
	if len(details) > shown {
		fmt.Fprintf(&text, "\n표시 가능한 항목 %d개 중 %d개만 표시했습니다.\n", len(details), shown)
	}
	return assetUsageLabel(asset.Name) + " · 사용처", text.String(), nil
}

func assetUsageLabel(value string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, value)
}

func uniqueStrings(items []string) []string {
	if len(items) < 2 {
		return items
	}
	result := items[:1]
	for _, item := range items[1:] {
		if item != result[len(result)-1] {
			result = append(result, item)
		}
	}
	return result
}
