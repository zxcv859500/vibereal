package studioapp

import (
	"encoding/json"
	"errors"
	"strings"
)

type BehaviorState struct {
	Variables  map[string]json.RawMessage   `json:"variables"`
	Once       []string                     `json:"once"`
	Visible    map[string]bool              `json:"visible"`
	Collision  map[string]bool              `json:"collision"`
	Transforms map[string]BehaviorTransform `json:"transforms"`
}
type BehaviorTransform struct {
	Position *Vector3 `json:"position,omitempty"`
	Rotation *Vector3 `json:"rotation,omitempty"`
}

func (s *BehaviorState) UnmarshalJSON(b []byte) error {
	type wire BehaviorState
	if err := decodeRequired(b, (*wire)(s), "variables", "once", "visible", "collision", "transforms"); err != nil {
		return err
	}
	var checked struct{ Visible, Collision map[string]*bool }
	if err := json.Unmarshal(b, &checked); err != nil {
		return err
	}
	for _, values := range []map[string]*bool{checked.Visible, checked.Collision} {
		for _, value := range values {
			if value == nil {
				return errors.New("플레이 표시·충돌 상태는 null이 아닌 불리언입니다.")
			}
		}
	}
	return nil
}
func (s *BehaviorTransform) UnmarshalJSON(b []byte) error {
	type wire BehaviorTransform
	if e := rejectNullFields(b, "position", "rotation"); e != nil {
		return e
	}
	return decodeRequired(b, (*wire)(s))
}

func validateGameState(values map[string]json.RawMessage, s Scene) error {
	if len(values) > 128 {
		return errors.New("플레이의 게임 변수 수가 한도를 넘었습니다.")
	}
	defs := map[string]LogicVariable{}
	if s.Logic != nil {
		for _, v := range s.Logic.Variables {
			if v.Scope == "game" {
				defs[v.key()] = v
			}
		}
	}
	for key, raw := range values {
		if !strings.HasPrefix(key, "game:") || !idPattern.MatchString(strings.TrimPrefix(key, "game:")) {
			return errors.New("플레이 게임 변수 참조를 확인하세요.")
		}
		if v, ok := defs[key]; ok {
			if err := validateRuntimeVariable(v, raw); err != nil {
				return err
			}
		} else {
			var value any
			if json.Unmarshal(raw, &value) != nil {
				return errors.New("플레이 변수 값을 확인하세요.")
			}
			switch v := value.(type) {
			case bool:
			case float64:
				if !within(v, -1e6, 1e6) {
					return errors.New("플레이 변수 범위를 확인하세요.")
				}
			case string:
				if len([]rune(v)) > 160 {
					return errors.New("플레이 문자열이 너무 깁니다.")
				}
			default:
				return errors.New("플레이 변수는 불리언·숫자·문자열입니다.")
			}
		}
	}
	return nil
}
func (b BehaviorState) validate(s Scene) error {
	if s.Logic == nil {
		return errors.New("행동 없는 레벨의 플레이 상태를 복원할 수 없습니다.")
	}
	vars := map[string]LogicVariable{}
	for _, v := range s.Logic.Variables {
		vars[v.key()] = v
	}
	if len(b.Variables) > 256 || len(b.Once) > 128 || len(b.Visible) > 256 || len(b.Collision) > 256 || len(b.Transforms) > 256 {
		return errors.New("플레이 행동 상태가 너무 큽니다.")
	}
	game := map[string]json.RawMessage{}
	for key, value := range b.Variables {
		if strings.HasPrefix(key, "game:") {
			game[key] = value
			continue
		}
		v, ok := vars[key]
		if !ok {
			return errors.New("플레이 상태의 변수를 찾을 수 없습니다.")
		}
		if e := v.checkValue(value, true); e != nil {
			return e
		}
	}
	if err := validateGameState(game, s); err != nil {
		return err
	}
	rules := map[string]bool{}
	for _, r := range s.Logic.Rules {
		if r.Once {
			rules[r.ID] = true
		}
	}
	seen := map[string]bool{}
	for _, id := range b.Once {
		if !rules[id] || seen[id] {
			return errors.New("플레이의 한 번 실행 기록을 확인하세요.")
		}
		seen[id] = true
	}
	objects := map[string]Object{}
	for _, o := range s.Objects {
		objects[o.ID] = o
	}
	for id := range b.Visible {
		if _, ok := objects[id]; !ok {
			return errors.New("표시 기록의 액터를 찾을 수 없습니다.")
		}
	}
	for id := range b.Collision {
		if o, ok := objects[id]; !ok || !o.collidable() {
			return errors.New("충돌 기록의 액터를 찾을 수 없습니다.")
		}
	}
	s.Objects = append([]Object(nil), s.Objects...)
	for id, t := range b.Transforms {
		o, ok := objects[id]
		if !ok || t.Position == nil && t.Rotation == nil {
			return errors.New("플레이 변환 기록의 액터·값을 확인하세요.")
		}
		if t.Position != nil {
			v := *t.Position
			lo, hi := 0., 12.
			if o.ParentID != "" {
				lo, hi = -64, 64
			}
			if !within(v[0], -64, 64) || !within(v[1], lo, hi) || !within(v[2], -64, 64) {
				return errors.New("플레이 변환의 위치 범위를 확인하세요.")
			}
			o.X, o.Y, o.Z = v[0], v[1], v[2]
		}
		if t.Rotation != nil {
			o.Rotation = t.Rotation
		}
		for i := range s.Objects {
			if s.Objects[i].ID == id {
				s.Objects[i] = o
				break
			}
		}
	}
	_, err := s.worldTransforms()
	return err
}
