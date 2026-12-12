package studioapp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
)

func browserProjectCompatibilityError(project GameProject) error {
	if len(project.AssetSources) != 0 {
		return errors.New("브라우저 편집기는 OBJ 원본을 보존하거나 편집하지 않습니다. 원본 보존이 필요한 프로젝트는 데스크톱 앱에서 여세요.")
	}
	if len(project.Prefabs) != 0 || len(project.PrefabInstances) != 0 || len(project.PrefabRuleOrders) != 0 || len(project.ComponentTypes) != 0 || project.Identity != nil || project.Release != nil {
		return errors.New("브라우저 편집기는 프리팹, 사용자 컴포넌트, 식별 또는 출시 설정이 있는 프로젝트를 아직 편집하지 않습니다. 데스크톱 앱에서 여세요.")
	}
	return nil
}

func sameProjectFunctions(left, right []LogicFunction) bool {
	leftJSON, leftErr := canonicalProjectFunctions(left)
	rightJSON, rightErr := canonicalProjectFunctions(right)
	return leftErr == nil && rightErr == nil && bytes.Equal(leftJSON, rightJSON)
}

func canonicalProjectFunctions(functions []LogicFunction) ([]byte, error) {
	raw, err := json.Marshal(nonNilProjectFunctions(functions))
	if err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, err
	}
	canonical, err := canonicalJSONNumbers(value)
	if err != nil {
		return nil, err
	}
	return json.Marshal(canonical)
}

func canonicalJSONNumbers(value any) (any, error) {
	switch value := value.(type) {
	case json.Number:
		number, err := strconv.ParseFloat(string(value), 64)
		if err != nil || math.IsInf(number, 0) || math.IsNaN(number) {
			return nil, errors.New("공용 함수의 JSON 숫자를 비교할 수 없습니다.")
		}
		if number == 0 {
			number = 0 // JSON.stringify normalizes negative zero to zero.
		}
		return number, nil
	case []any:
		for index := range value {
			canonical, err := canonicalJSONNumbers(value[index])
			if err != nil {
				return nil, err
			}
			value[index] = canonical
		}
		return value, nil
	case map[string]any:
		for key := range value {
			canonical, err := canonicalJSONNumbers(value[key])
			if err != nil {
				return nil, err
			}
			value[key] = canonical
		}
		return value, nil
	default:
		return value, nil
	}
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
