package studioapp

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"vibereal.studio/editor/internal/enginewire"
)

func (p GameProject) gameStateCatalog() (map[string]LogicVariable, error) {
	definitions := map[string]LogicVariable{}
	for _, level := range p.Levels {
		if level.Scene.Logic == nil {
			continue
		}
		for _, v := range level.Scene.Logic.Variables {
			if v.Scope != "game" {
				continue
			}
			if old, ok := definitions[v.key()]; ok {
				var a, b any
				_ = json.Unmarshal(old.Initial, &a)
				_ = json.Unmarshal(v.Initial, &b)
				if old.Type != v.Type || !reflect.DeepEqual(old.TypeSchema, v.TypeSchema) || !reflect.DeepEqual(a, b) || !slices.Equal(old.Options, v.Options) {
					return nil, fmt.Errorf("게임 변수 %s의 선언이 레벨마다 다릅니다.", v.ID)
				}
			}
			definitions[v.key()] = v
		}
	}
	if len(definitions) > 128 {
		return nil, errors.New("프로젝트 전체의 게임 변수는 128개까지입니다.")
	}
	return definitions, nil
}

func validateRuntimeVariable(v LogicVariable, raw json.RawMessage) error {
	if v.Type == "actor" {
		_, err := enginewire.ParseActorRef(raw)
		return err
	}
	return v.checkValue(raw, true)
}

func validateProjectGameState(values map[string]json.RawMessage, defs map[string]LogicVariable) error {
	if len(values) > 128 {
		return errors.New("플레이의 게임 변수 수가 한도를 넘었습니다.")
	}
	for key, raw := range values {
		v, ok := defs[key]
		if !ok {
			return fmt.Errorf("프로젝트에 선언하지 않은 게임 변수 %q입니다.", key)
		}
		if err := validateRuntimeVariable(v, raw); err != nil {
			return fmt.Errorf("게임 변수 %s: %w", key, err)
		}
	}
	return nil
}

func (d *desktop) gameStateForLevel(levelID string) (map[string]json.RawMessage, error) {
	defs, err := d.project.gameStateCatalog()
	if err != nil {
		return nil, err
	}
	if err = validateProjectGameState(d.gameState, defs); err != nil {
		return nil, err
	}
	result := map[string]json.RawMessage{}
	level := d.project.level(levelID)
	if level == nil {
		return nil, errors.New("게임 상태를 전달할 레벨을 찾을 수 없습니다.")
	}
	if level.Scene.Logic != nil {
		for _, v := range level.Scene.Logic.Variables {
			if v.Scope == "game" {
				if raw, ok := d.gameState[v.key()]; ok {
					result[v.key()] = append(json.RawMessage(nil), raw...)
				}
			}
		}
	}
	return result, nil
}

// The host receives only engine-validated visits. Extracting the game subset
// does not decode a private program snapshot as the old five-field state.
func (d *desktop) captureGameState(visit json.RawMessage) error {
	var value struct {
		Logic *struct {
			Variables map[string]json.RawMessage `json:"variables"`
		} `json:"logic"`
	}
	if err := json.Unmarshal(visit, &value); err != nil {
		return err
	}
	if value.Logic == nil {
		return nil
	}
	defs, err := d.project.gameStateCatalog()
	if err != nil {
		return err
	}
	updates := map[string]json.RawMessage{}
	for key, raw := range value.Logic.Variables {
		if strings.HasPrefix(key, "game:") {
			updates[key] = raw
		}
	}
	if err = validateProjectGameState(updates, defs); err != nil {
		return err
	}
	if d.gameState == nil {
		d.gameState = map[string]json.RawMessage{}
	}
	for key, raw := range updates {
		d.gameState[key] = append(json.RawMessage(nil), raw...)
	}
	return nil
}
