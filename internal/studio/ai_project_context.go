package studioapp

import (
	"encoding/json"
	"errors"
	"fmt"
)

const (
	aiContextScopeCurrent    = "current"
	aiContextScopeProject    = "project"
	maxAIProjectContextBytes = 512 << 10
)

type aiProjectAssetUse struct {
	LevelID    string `json:"levelId"`
	LevelName  string `json:"levelName"`
	ObjectID   string `json:"objectId"`
	ObjectName string `json:"objectName"`
}

type aiProjectAsset struct {
	ID     string              `json:"id"`
	Name   string              `json:"name"`
	Model  string              `json:"model"`
	UsedBy []aiProjectAssetUse `json:"usedBy"`
}

type aiProjectLevel struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Scene Scene  `json:"scene"`
}

type aiProjectPrefabInstance struct {
	ID       string         `json:"id"`
	LevelID  string         `json:"levelId"`
	PrefabID string         `json:"prefabId"`
	IDs      PrefabIDs      `json:"ids"`
	Bindings PrefabBindings `json:"bindings"`
}

// aiProjectContext serializes the read-only project view offered to remote AI
// providers when the author explicitly chooses the full-project scope.
func aiProjectContext(project *GameProject) (fields, error) {
	if project == nil {
		return nil, errors.New("전체 프로젝트 문맥에는 프로젝트가 필요합니다.")
	}
	levels := make([]aiProjectLevel, 0, len(project.Levels))
	assetUses := make(map[string][]aiProjectAssetUse, len(project.Assets))
	for _, level := range project.Levels {
		scene, err := project.view(level.ID)
		if err != nil {
			return nil, fmt.Errorf("%s 레벨의 AI 문맥을 만들지 못했습니다: %w", level.ID, err)
		}
		for _, object := range scene.Objects {
			if object.AssetID != "" {
				assetUses[object.AssetID] = append(assetUses[object.AssetID], aiProjectAssetUse{
					LevelID: level.ID, LevelName: scene.Name, ObjectID: object.ID, ObjectName: object.Name,
				})
			}
		}
		stripAIMeshGeometry(&scene)
		levels = append(levels, aiProjectLevel{ID: level.ID, Name: scene.Name, Scene: scene})
	}
	assets := make([]aiProjectAsset, 0, len(project.Assets))
	for _, asset := range project.Assets {
		uses := assetUses[asset.ID]
		if uses == nil {
			uses = []aiProjectAssetUse{}
		}
		modelName := asset.Model.Name
		if asset.assetKind() == "image" {
			modelName = "PNG 이미지"
		}
		assets = append(assets, aiProjectAsset{ID: asset.ID, Name: asset.Name, Model: modelName, UsedBy: uses})
	}
	prefabs := append([]PrefabDefinition(nil), project.Prefabs...)
	for i := range prefabs {
		prefabs[i].Objects = append([]Object(nil), prefabs[i].Objects...)
		for j := range prefabs[i].Objects {
			stripAIObjectMesh(&prefabs[i].Objects[j])
		}
	}
	instances := make([]aiProjectPrefabInstance, 0, len(project.PrefabInstances))
	for _, instance := range project.PrefabInstances {
		instances = append(instances, aiProjectPrefabInstance{
			ID: instance.ID, LevelID: instance.LevelID, PrefabID: instance.PrefabID,
			IDs: instance.IDs, Bindings: instance.Bindings,
		})
	}
	context := fields{
		"version": project.Version, "name": project.Name,
		"startLevelId": project.StartLevelID, "activeLevelId": project.ActiveLevelID,
		"levels": levels, "assets": assets, "prefabs": prefabs,
		"prefabInstances": instances, "prefabRuleOrders": project.PrefabRuleOrders,
	}
	encoded, err := json.Marshal(context)
	if err != nil {
		return nil, fmt.Errorf("전체 프로젝트 AI 문맥을 직렬화하지 못했습니다: %w", err)
	}
	if len(encoded) > maxAIProjectContextBytes {
		return nil, fmt.Errorf("전체 프로젝트 AI 문맥이 %d KiB를 넘습니다. 현재 레벨 범위를 선택하거나 프로젝트를 줄여 주세요.", maxAIProjectContextBytes>>10)
	}
	return context, nil
}

func stripAIMeshGeometry(scene *Scene) {
	scene.Assets = append([]Asset(nil), scene.Assets...)
	for i := range scene.Assets {
		scene.Assets[i].Model = Mesh{Name: scene.Assets[i].Model.Name}
	}
	scene.Objects = append([]Object(nil), scene.Objects...)
	for i := range scene.Objects {
		stripAIObjectMesh(&scene.Objects[i])
	}
}

func stripAIObjectMesh(object *Object) {
	if object.Model != nil {
		object.Model = &Mesh{Name: object.Model.Name}
	}
}
