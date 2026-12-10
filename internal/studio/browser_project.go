package studioapp

import (
	"encoding/json"
	"errors"
	"fmt"
)

func browserProjectCompatibilityError(project GameProject) error {
	if projectHasAudioAssets(project) {
		return errors.New("브라우저 편집기는 프로젝트 WAV 오디오 에셋을 아직 편집하지 않습니다. 오디오 프로젝트는 데스크톱 앱에서 여세요.")
	}
	if len(project.AssetSources) != 0 {
		return errors.New("브라우저 편집기는 OBJ 원본을 보존하거나 편집하지 않습니다. 원본 보존이 필요한 프로젝트는 데스크톱 앱에서 여세요.")
	}
	if len(project.ProjectFunctions) != 0 || len(project.Prefabs) != 0 || len(project.PrefabInstances) != 0 || len(project.PrefabRuleOrders) != 0 || len(project.ComponentTypes) != 0 || project.UI != nil || project.Identity != nil || project.Release != nil {
		return errors.New("브라우저 편집기는 공용 함수, 프리팹, 사용자 컴포넌트, 게임 UI, 식별 또는 출시 설정이 있는 프로젝트를 아직 편집하지 않습니다. 데스크톱 앱에서 여세요.")
	}
	return nil
}

func parseBrowserProjectDocument(raw json.RawMessage) (GameProject, error) {
	var header struct {
		Levels json.RawMessage `json:"levels"`
	}
	if err := json.Unmarshal(raw, &header); err != nil {
		return GameProject{}, err
	}
	if len(header.Levels) != 0 {
		project, err := parseProject(raw)
		if err != nil {
			return GameProject{}, err
		}
		if err := browserProjectCompatibilityError(project); err != nil {
			return GameProject{}, err
		}
		return project, nil
	}

	var scene Scene
	if err := json.Unmarshal(raw, &scene); err != nil {
		return GameProject{}, err
	}
	if err := scene.validate(); err != nil {
		return GameProject{}, err
	}
	project := singleLevel(scene)
	if err := browserProjectCompatibilityError(project); err != nil {
		return GameProject{}, err
	}
	return project, nil
}

func browserProjectScene(project *GameProject, levelID string) (Scene, error) {
	if project == nil || project.level(levelID) == nil {
		return Scene{}, fmt.Errorf("편집할 레벨 %q를 찾을 수 없습니다.", levelID)
	}
	scene, err := project.view(levelID)
	if err != nil {
		return Scene{}, err
	}
	scene.Assets = append([]Asset(nil), project.Assets...)
	return scene, nil
}
