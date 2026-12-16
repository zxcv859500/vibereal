package studioapp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
)

const (
	logicMaxFunctions   = 32
	logicMaxParameters  = 8
	logicMaxLocals      = 8
	logicMaxActionNodes = 128
	logicMaxBlockDepth  = 8
	logicMaxCallDepth   = 8
)

type LogicFunction struct {
	ID           string               `json:"id"`
	Name         string               `json:"name"`
	Parameters   []LogicParameter     `json:"parameters"`
	Locals       []LogicLocal         `json:"locals"`
	ReturnType   string               `json:"returnType"`
	ReturnSchema *LogicTypeDescriptor `json:"returnSchema,omitempty"`
	Actions      []LogicAction        `json:"actions"`
}
type LogicParameter struct {
	ID                string               `json:"id"`
	Name              string               `json:"name"`
	Type              string               `json:"type"`
	TypeSchema        *LogicTypeDescriptor `json:"typeSchema,omitempty"`
	RequiresCollision *bool                `json:"requiresCollision,omitempty"`
	Requires          []string             `json:"requires,omitempty"`
}
type LogicLocal struct {
	ID         string               `json:"id"`
	Name       string               `json:"name"`
	Type       string               `json:"type"`
	TypeSchema *LogicTypeDescriptor `json:"typeSchema,omitempty"`
	Initial    json.RawMessage      `json:"initial"`
}
type LogicArgument struct {
	Parameter string          `json:"parameter"`
	Value     json.RawMessage `json:"value"`
}

func (v *LogicFunction) UnmarshalJSON(b []byte) error {
	type wire LogicFunction
	if err := rejectNullFields(b, "returnSchema"); err != nil {
		return err
	}
	return decodeRequired(b, (*wire)(v), "id", "name", "parameters", "locals", "returnType", "actions")
}
func (v *LogicParameter) UnmarshalJSON(b []byte) error {
	type wire LogicParameter
	if err := rejectNullFields(b, "typeSchema", "requiresCollision", "requires"); err != nil {
		return err
	}
	return decodeRequired(b, (*wire)(v), "id", "name", "type")
}
func (v *LogicLocal) UnmarshalJSON(b []byte) error {
	type wire LogicLocal
	if err := rejectNullFields(b, "typeSchema"); err != nil {
		return err
	}
	return decodeNullableRequired(b, (*wire)(v), "initial", "id", "name", "type", "initial")
}
func (v *LogicArgument) UnmarshalJSON(b []byte) error {
	type wire LogicArgument
	return decodeNullableRequired(b, (*wire)(v), "value", "parameter", "value")
}
func (v LogicAction) MarshalJSON() ([]byte, error) {
	type wire LogicAction
	switch v.Type {
	case "if":
		return json.Marshal(struct {
			wire
			Then []LogicAction `json:"then"`
			Else []LogicAction `json:"else"`
		}{wire(v), v.Then, v.Else})
	case "call", "startTask":
		return json.Marshal(struct {
			wire
			Arguments []LogicArgument `json:"arguments"`
		}{wire(v), v.Arguments})
	default:
		return json.Marshal(wire(v))
	}
}

// Reject an oversized authored branch tree before recursively decoding Go
// Action structs. This also bounds the work done by custom UnmarshalJSON calls.
func checkActionWireBudget(raw json.RawMessage) error {
	nodes := 0
	var visit func(json.RawMessage, int) error
	visit = func(raw json.RawMessage, depth int) error {
		nodes++
		if depth > logicMaxBlockDepth || nodes > logicMaxActionNodes {
			return errors.New("행동 블록 깊이 8·전체 행동 128 한도를 초과했습니다.")
		}
		props, err := objectFields(raw)
		if err != nil {
			return err
		}
		var kind string
		if json.Unmarshal(props["type"], &kind) != nil {
			return nil
		}
		blocks := []string(nil)
		switch kind {
		case "if":
			blocks = []string{"then", "else"}
		case "forEach":
			blocks = []string{"actions"}
		default:
			return nil
		}
		for _, name := range blocks {
			var block []json.RawMessage
			if json.Unmarshal(props[name], &block) != nil || block == nil || len(block) > 32 {
				return errors.New("분기 갈래에는 0~32개의 행동 배열이 필요합니다.")
			}
			if depth == logicMaxBlockDepth && len(block) > 0 {
				return errors.New("행동 블록 깊이는 8까지입니다.")
			}
			for _, child := range block {
				if err := visit(child, depth+1); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return visit(raw, 1)
}
func scalarLogicType(kind string) bool {
	return slices.Contains([]string{"boolean", "number", "string"}, kind)
}

func validateFunctionValueSchema(kind string, descriptor *LogicTypeDescriptor, version int) error {
	if logicCompositeType(kind) {
		if version < 8 || descriptor == nil || descriptor.Root.Kind != kind {
			return errors.New("복합 함수 값에는 행동 형식 8의 같은 종류 typeSchema가 필요합니다.")
		}
		return descriptor.Validate()
	}
	if descriptor != nil {
		return errors.New("typeSchema는 array·map·record 함수 값에만 지정합니다.")
	}
	return nil
}

// Register every signature before examining bodies: self and mutual calls are
// data references, never validator recursion. Locals belong to one invocation.
func validateFunctionDefinitions(logic *GameplayLogic, base expressionContext, project map[string]LogicFunction) (map[string]LogicFunction, error) {
	functions := map[string]LogicFunction{}
	if logic.Version < 3 {
		if logic.Functions != nil {
			return nil, errors.New("함수에는 행동 형식 3이 필요합니다.")
		}
		return functions, nil
	}
	if logic.Functions == nil || len(logic.Functions) > logicMaxFunctions {
		return nil, errors.New("함수는 32개 이하의 배열입니다.")
	}
	for _, f := range logic.Functions {
		if !idPattern.MatchString(f.ID) || !validName(f.Name) || functions[f.ID].ID != "" || f.Parameters == nil || len(f.Parameters) > logicMaxParameters || f.Locals == nil || len(f.Locals) > logicMaxLocals || (!publicValueType(f.ReturnType, logic.Version) && !logicCompositeType(f.ReturnType) && f.ReturnType != "void") {
			return nil, errors.New("함수 ID·이름·인자(0~8)·지역 변수(0~8)·반환 타입을 확인하세요.")
		}
		if f.ReturnType == "void" && f.ReturnSchema != nil || f.ReturnType != "void" && validateFunctionValueSchema(f.ReturnType, f.ReturnSchema, logic.Version) != nil {
			return nil, errors.New("함수 반환 typeSchema와 자료형을 확인하세요.")
		}
		parameters, locals := map[string]bool{}, map[string]bool{}
		for _, p := range f.Parameters {
			if !idPattern.MatchString(p.ID) || !validName(p.Name) || parameters[p.ID] || (!scalarLogicType(p.Type) && p.Type != "actor" && !logicCompositeType(p.Type)) || p.Type != "actor" && (p.RequiresCollision != nil || len(p.Requires) > 0) || validateFunctionValueSchema(p.Type, p.TypeSchema, logic.Version) != nil {
				return nil, fmt.Errorf("함수 %s의 인자 ID·타입·충돌체 조건을 확인하세요.", f.ID)
			}
			parameters[p.ID] = true
			if err := p.validateRequirements(logic.Version); err != nil {
				return nil, fmt.Errorf("함수 %s의 인자 %s: %w", f.ID, p.ID, err)
			}
		}
		for _, v := range f.Locals {
			if !idPattern.MatchString(v.ID) || !validName(v.Name) || locals[v.ID] || (!publicValueType(v.Type, logic.Version) && !logicCompositeType(v.Type)) || validateFunctionValueSchema(v.Type, v.TypeSchema, logic.Version) != nil {
				return nil, fmt.Errorf("함수 %s의 지역 변수 ID·타입을 확인하세요.", f.ID)
			}
			if err := (LogicVariable{Name: v.Name, Type: v.Type, TypeSchema: v.TypeSchema}).checkInitialValue(v.Initial, false); err != nil {
				return nil, fmt.Errorf("함수 %s: %w", f.ID, err)
			}
			locals[v.ID] = true
		}
		functions[f.ID] = f
	}
	if base.Project {
		project = functions
	}
	for _, f := range logic.Functions {
		values := base
		values.FunctionID = f.ID
		values.Event = LogicEvent{}
		values.Parameters = map[string]LogicParameter{}
		values.Variables = maps.Clone(base.Variables)
		for _, p := range f.Parameters {
			values.Parameters[p.ID] = p
		}
		for _, v := range f.Locals {
			values.Variables["local:"+v.ID] = LogicVariable{ID: v.ID, Name: v.Name, Scope: "local", Type: v.Type, TypeSchema: v.TypeSchema, Initial: v.Initial}
		}
		terminates, err := validateBehaviorActions(f.Actions, behaviorValidationContext{Values: values, Functions: functions, ProjectFunctions: project, Function: &f}, false)
		if err != nil {
			return nil, fmt.Errorf("함수 %s: %w", f.ID, err)
		}
		if f.ReturnType != "void" && !terminates {
			return nil, fmt.Errorf("함수 %s의 모든 정상 종료 경로에 반환값이 필요합니다.", f.ID)
		}
	}
	return functions, nil
}

type behaviorValidationContext struct {
	Values             expressionContext
	Functions          map[string]LogicFunction
	ProjectFunctions   map[string]LogicFunction
	Function           *LogicFunction
	IterationVariables map[string]bool
}

func (c behaviorValidationContext) variable(key string) (LogicVariable, error) {
	v, ok := c.Values.Variables[key]
	if !ok {
		return v, fmt.Errorf("변수 %q를 찾을 수 없습니다.", key)
	}
	return v, nil
}
func (c behaviorValidationContext) actor(raw json.RawMessage, collision bool, requirements ...string) (*Object, error) {
	var id string
	var typ expressionType
	if len(raw) > 0 && bytes.TrimSpace(raw)[0] == '"' && json.Unmarshal(raw, &id) == nil {
		o, ok := c.Values.Objects[id]
		if !ok {
			return nil, fmt.Errorf("행동 대상 %q를 찾을 수 없습니다.", id)
		}
		typ = c.Values.actorType(o)
	} else {
		if c.Values.Version < 3 {
			return nil, errors.New("동적 행동 대상에는 행동 형식 3이 필요합니다.")
		}
		var err error
		typ, err = c.Values.infer(raw)
		if err != nil {
			return nil, err
		}
		if typ.Kind != "actor" {
			return nil, errors.New("대상에는 액터 참조가 필요합니다.")
		}
		if bytes.Equal(bytes.TrimSpace(typ.Literal), []byte("null")) {
			return nil, errors.New("이 조작에는 살아 있는 액터 대상이 필요합니다.")
		}
	}
	if collision && !typ.Collision && !typ.UnknownCapabilities {
		return nil, errors.New("충돌 전환에는 충돌체가 있는 액터 또는 충돌체 필요 인자가 필요합니다.")
	}
	for _, name := range requirements {
		if !typ.Capabilities[name] && !typ.UnknownCapabilities {
			return nil, fmt.Errorf("행동 대상에는 %s 기능이 필요합니다. 변환 보간은 조작·동적 본체가 없는 정적/시각 액터를 선택하세요.", name)
		}
	}
	if typ.ActorID != "" {
		o := c.Values.Objects[typ.ActorID]
		return &o, nil
	}
	return nil, nil
}
func (c behaviorValidationContext) boundValue(raw json.RawMessage, typ string, min, max float64) error {
	if c.Values.Version < 3 && bytes.HasPrefix(bytes.TrimSpace(raw), []byte("{")) {
		return errors.New("동작 속성의 수식에는 행동 형식 3이 필요합니다.")
	}
	value, err := c.Values.infer(raw)
	if err != nil {
		return err
	}
	if value.Kind != typ {
		return fmt.Errorf("행동 값에는 %s 타입이 필요합니다.", typ)
	}
	if value.Literal != nil && typ == "number" {
		var n float64
		if json.Unmarshal(value.Literal, &n) != nil || !within(n, min, max) {
			return fmt.Errorf("행동 값은 %g~%g 범위입니다.", min, max)
		}
	}
	return nil
}

// Every branch is validated even if its predicate is a constant or unreachable.
// The returned flag describes normal control flow, not execution of authored code.
func validateBehaviorActions(actions []LogicAction, c behaviorValidationContext, allowEmpty bool) (bool, error) {
	nodes := 0
	var visit func([]LogicAction, int, bool) (bool, error)
	visit = func(block []LogicAction, depth int, empty bool) (bool, error) {
		if block == nil || len(block) > 32 || !empty && len(block) == 0 || depth > logicMaxBlockDepth {
			return false, errors.New("행동 목록은 1~32개(분기는 0~32개), 블록 깊이는 8까지입니다.")
		}
		terminates := false
		for i, a := range block {
			nodes++
			if nodes > logicMaxActionNodes {
				return false, errors.New("갈래를 포함한 행동은 128개까지입니다.")
			}
			ends, err := func() (bool, error) {
				if a.Scope != "" && ((a.Type != "call" && a.Type != "startTask") || a.Scope != "project" || c.Values.Version < 4) {
					return false, errors.New("공용 함수 호출에는 행동 형식 4와 scope project가 필요합니다.")
				}
				if c.Values.Project && (a.Type == "portal" || a.Type == "emit") {
					return false, errors.New("공용 함수의 신호·레벨 이동은 반환 뒤 호출자가 수행하세요.")
				}
				if c.Values.Project && (a.Type == "respawn" || a.Type == "setRespawnPoint") {
					return false, errors.New("프로젝트 공용 함수에서는 액터 리스폰 지점을 변경할 수 없습니다.")
				}
				if c.Values.Project && (a.Type == "impulse" || a.Type == "applyForce" || a.Type == "setVelocity" || a.Type == "setAngularVelocity") {
					return false, errors.New("물리 제어는 프로젝트 공용 함수에서 사용할 수 없습니다.")
				}
				if c.Values.Project && a.Type == "navigate" {
					return false, errors.New("경로 이동은 레벨 행동에서만 사용할 수 있습니다.")
				}
				if timelineAction(a.Type) && c.Values.Version < 6 {
					return false, errors.New("대기·작업 시작/취소·변환 보간에는 행동 형식 6이 필요합니다.")
				}
				if a.Type == "impulse" && c.Values.Version < 11 {
					return false, errors.New("물리 충격량 적용에는 행동 형식 11이 필요합니다.")
				}
				if a.Type == "setVelocity" && c.Values.Version < 12 {
					return false, errors.New("월드 선속도 설정에는 행동 형식 12가 필요합니다.")
				}
				if a.Type == "setAngularVelocity" && c.Values.Version < 13 {
					return false, errors.New("월드 각속도 설정에는 행동 형식 13이 필요합니다.")
				}
				if a.Type == "respawn" && c.Values.Version < 15 {
					return false, errors.New("생성 위치로 되돌리려면 행동 형식 15가 필요합니다.")
				}
				if a.Type == "setRespawnPoint" && c.Values.Version < 16 {
					return false, errors.New("리스폰 지점 설정에는 행동 형식 16이 필요합니다.")
				}
				if (a.Type == "playAudio" || a.Type == "stopAudio") && c.Values.Version < 17 {
					return false, errors.New("게임 음원 재생·정지에는 행동 형식 17이 필요합니다.")
				}
				if a.Type == "navigate" && c.Values.Version < 18 {
					return false, errors.New("경로 이동에는 행동 형식 18이 필요합니다.")
				}
				if c.Values.Project && (a.Type == "playAudio" || a.Type == "stopAudio") {
					return false, errors.New("프로젝트 공용 함수에서는 게임 음원을 재생하거나 정지할 수 없습니다.")
				}
				if a.Type == "applyForce" && c.Values.Version < 14 {
					return false, errors.New("월드 힘 적용에는 행동 형식 14가 필요합니다.")
				}
				if a.Type == "startTask" || a.Type == "cancelTask" {
					if !validName(a.Name) {
						return false, errors.New("작업 이름은 공백만이 아닌 1~80자입니다.")
					}
					if _, err := c.actor(a.Target, false); err != nil {
						return false, err
					}
				}
				switch a.Type {
				case "navigate":
					object, err := c.actor(a.Target, true)
					if err != nil {
						return false, err
					}
					if object != nil && !object.controlled() && (object.Components == nil || object.Components.Collider == nil || object.Components.Collider.Kind != "dynamic") {
						return false, errors.New("경로 이동 대상에는 controller 또는 동적 collider가 필요합니다.")
					}
					var axes []json.RawMessage
					if json.Unmarshal(a.Value, &axes) != nil || len(axes) != 3 {
						return false, errors.New("경로 목적지에는 월드 XYZ 세 값이 필요합니다.")
					}
					for axis, value := range axes {
						if err := c.boundValue(value, "number", -64, 64); err != nil {
							return false, fmt.Errorf("목적지 축 %d: %w", axis+1, err)
						}
					}
					return false, nil
				case "playAudio":
					if !idPattern.MatchString(a.AudioAssetID) || !c.Values.AudioAssets[a.AudioAssetID] {
						return false, errors.New("현재 프로젝트의 WAV 오디오 에셋을 선택하세요.")
					}
					if a.Bus != "" && a.Bus != "effects" && a.Bus != "music" {
						return false, errors.New("오디오 버스는 effects 또는 music이어야 합니다.")
					}
					return false, nil
				case "stopAudio":
					return false, nil
				case "respawn", "setRespawnPoint":
					t, err := c.Values.infer(a.Target)
					if err != nil {
						return false, err
					}
					if t.Kind != "actor" || bytes.Equal(bytes.TrimSpace(t.Literal), []byte("null")) {
						if a.Type == "respawn" {
							return false, errors.New("생성 위치로 되돌리려면 살아 있는 actor 대상이 필요합니다.")
						}
						return false, errors.New("리스폰 지점을 설정하려면 살아 있는 actor 대상이 필요합니다.")
					}
					return false, nil
				case "spawn":
					return false, c.validatePublicSpawn(a)
				case "destroy", "active":
					if c.Values.Version < 7 {
						return false, errors.New("생성·삭제·활성 행동에는 행동 7이 필요합니다.")
					}
					t, err := c.Values.infer(a.Target)
					if err != nil {
						return false, err
					}
					if t.Kind != "actor" {
						return false, errors.New("삭제·활성에는 typed actor 수식이 필요합니다.")
					}
					if a.Type == "active" && bytes.Equal(bytes.TrimSpace(t.Literal), []byte("null")) {
						return false, errors.New("활성 설정에는 살아 있는 액터 대상이 필요합니다.")
					}
					if a.Type == "active" {
						return false, c.boundValue(a.Enabled, "boolean", 0, 0)
					}
					return false, nil
				case "wait":
					return false, c.boundValue(a.Seconds, "number", 0, logicMaxWaitSeconds)
				case "forEach":
					if c.Values.Version < 8 {
						return false, errors.New("컬렉션 순회에는 행동 형식 8이 필요합니다.")
					}
					source, err := c.variable(a.Variable)
					if err != nil {
						return false, err
					}
					if source.TypeSchema == nil || source.TypeSchema.Validate() != nil || source.TypeSchema.Root.Kind != source.Type || source.Type != "array" && source.Type != "map" {
						return false, errors.New("순회에는 descriptor가 있는 직접 array 또는 map 변수가 필요합니다.")
					}
					var element *LogicValueType
					if source.Type == "array" {
						element = source.TypeSchema.Root.Items
						if a.KeyVariable != "" {
							return false, errors.New("array 순회에는 keyVariable을 지정하지 않습니다.")
						}
					} else {
						element = source.TypeSchema.Root.Values
						if a.KeyVariable == "" {
							return false, errors.New("map 순회에는 string keyVariable이 필요합니다.")
						}
					}
					if element == nil || !scalarLogicType(element.Kind) && element.Kind != "actor" && !logicCompositeType(element.Kind) {
						return false, errors.New("순회 collection 원소 descriptor를 확인하세요.")
					}
					item, err := c.variable(a.ItemVariable)
					if err != nil {
						return false, err
					}
					index, err := c.variable(a.IndexVariable)
					if err != nil {
						return false, err
					}
					if item.Type != element.Kind || logicCompositeType(element.Kind) && (item.TypeSchema == nil || !reflect.DeepEqual(item.TypeSchema, &LogicTypeDescriptor{Version: logicTypeSchemaVersion, Root: *element})) || !logicCompositeType(element.Kind) && item.TypeSchema != nil || index.Type != "number" || a.ItemVariable == a.IndexVariable || a.Variable == a.ItemVariable || a.Variable == a.IndexVariable {
						return false, errors.New("순회의 값·인덱스 변수 타입 또는 참조를 확인하세요.")
					}
					keys := []string{a.Variable, a.ItemVariable, a.IndexVariable}
					if a.KeyVariable != "" {
						keyVariable, err := c.variable(a.KeyVariable)
						if err != nil {
							return false, err
						}
						if keyVariable.Type != "string" {
							return false, errors.New("map 순회 keyVariable은 string이어야 합니다.")
						}
						keys = append(keys, a.KeyVariable)
					}
					for index, key := range keys {
						for _, other := range keys[index+1:] {
							if key == other {
								return false, errors.New("순회 collection·key·값·인덱스 변수는 서로 달라야 합니다.")
							}
						}
						if c.IterationVariables[key] {
							return false, errors.New("중첩 순회는 바깥 순회의 변수를 재사용할 수 없습니다.")
						}
					}
					break
				case "cancelTask":
					return false, nil
				case "set", "add", "toggle":
					v, err := c.variable(a.Variable)
					if err != nil {
						return false, err
					}
					if a.Type == "toggle" {
						if v.Type != "boolean" {
							return false, errors.New("반전은 불리언 변수에만 사용합니다.")
						}
						return false, nil
					}
					if a.Type == "add" && v.Type != "number" {
						return false, errors.New("더하기는 숫자 변수에만 사용합니다.")
					}
					return false, c.Values.check(a.Value, v, a.Type == "set")
				case "visible", "collision", "move", "rotate", "tweenMove", "tweenRotate":
					var requirements []string
					if a.Type == "tweenMove" || a.Type == "tweenRotate" {
						requirements = []string{"tween"}
						if err := c.boundValue(a.Seconds, "number", 0, logicMaxWaitSeconds); err != nil {
							return false, err
						}
						if !slices.Contains([]string{"linear", "easeIn", "easeOut", "easeInOut"}, a.Easing) {
							return false, errors.New("보간 방식은 linear·easeIn·easeOut·easeInOut 중 하나입니다.")
						}
					}
					o, err := c.actor(a.Target, a.Type == "collision", requirements...)
					if err != nil {
						return false, err
					}
					if a.Type == "visible" || a.Type == "collision" {
						return false, c.boundValue(a.Enabled, "boolean", 0, 0)
					}
					var axes []json.RawMessage
					if json.Unmarshal(a.Value, &axes) != nil || len(axes) != 3 {
						return false, errors.New("이동·회전에는 XYZ 세 값이 필요합니다.")
					}
					for axis, value := range axes {
						min, max := -64., 64.
						if a.Type == "rotate" || a.Type == "tweenRotate" {
							min, max = -360, 360
						} else if axis == 1 && o != nil && o.ParentID == "" {
							min, max = 0, 12
						}
						if err := c.boundValue(value, "number", min, max); err != nil {
							return false, fmt.Errorf("축 %d: %w", axis+1, err)
						}
					}
					return false, nil
				case "impulse", "applyForce", "setVelocity", "setAngularVelocity":
					physicsAction := "충격량"
					if a.Type == "applyForce" {
						physicsAction = "힘 적용"
					} else if a.Type == "setVelocity" {
						physicsAction = "선속도 설정"
					} else if a.Type == "setAngularVelocity" {
						physicsAction = "각속도 설정"
					}
					var typ expressionType
					rawTarget := bytes.TrimSpace(a.Target)
					if len(rawTarget) > 0 && rawTarget[0] == '"' {
						var id string
						if err := json.Unmarshal(rawTarget, &id); err != nil {
							return false, err
						}
						o, ok := c.Values.Objects[id]
						if !ok {
							return false, fmt.Errorf("행동 대상 %q를 찾을 수 없습니다.", id)
						}
						typ = c.Values.actorType(o)
					} else {
						var err error
						typ, err = c.Values.infer(a.Target)
						if err != nil {
							return false, err
						}
					}
					if typ.Capabilities["controller"] {
						return false, fmt.Errorf("%s 대상은 조작 컴포넌트가 없는 동적 강체여야 합니다.", physicsAction)
					}
					if typ.ActorID == "" && !typ.UnknownCapabilities && !typ.Capabilities["body"] && !typ.Capabilities["collider"] {
						return false, fmt.Errorf("%s 입력·인자에는 body 또는 collider 기능 요구가 필요합니다.", physicsAction)
					}
					o, err := c.actor(a.Target, false)
					if err != nil {
						return false, err
					}
					if o != nil {
						collider := o.Components
						dynamic := false
						if collider != nil && collider.Collider != nil {
							dynamic = collider.Collider.Kind == "dynamic"
						} else if o.Body != nil {
							dynamic = o.Body.Kind == "dynamic"
						}
						if !dynamic || o.controlled() {
							return false, fmt.Errorf("%s 대상은 조작 컴포넌트가 없는 동적 강체여야 합니다.", physicsAction)
						}
					}
					var axes []json.RawMessage
					if json.Unmarshal(a.Value, &axes) != nil || len(axes) != 3 {
						return false, fmt.Errorf("%s에는 월드 XYZ 세 값이 필요합니다.", physicsAction)
					}
					min, max := -100., 100.
					if a.Type == "setAngularVelocity" {
						min, max = -720, 720
					}
					for axis, value := range axes {
						if err := c.boundValue(value, "number", min, max); err != nil {
							return false, fmt.Errorf("%s 축 %d: %w", physicsAction, axis+1, err)
						}
					}
					return false, nil
				case "emit":
					if !validName(a.Name) {
						return false, errors.New("신호 이름은 1~80자입니다.")
					}
					if typ, ok := c.Values.Signals[a.Name]; ok {
						return false, c.Values.check(a.Payload, LogicVariable{Name: a.Name, Type: typ}, false)
					}
					if a.Payload != nil {
						return false, errors.New("타입을 선언한 신호에만 payload를 전달합니다.")
					}
					return false, nil
				case "message", "win", "lose":
					var text string
					if json.Unmarshal(a.Text, &text) == nil {
						if !logicText(text, 240) {
							return false, errors.New("게임 안내는 공백이 아닌 1~240자입니다.")
						}
					} else {
						if err := c.boundValue(a.Text, "string", 0, 0); err != nil {
							return false, err
						}
						v, _ := c.Values.infer(a.Text)
						if v.Literal != nil {
							_ = json.Unmarshal(v.Literal, &text)
							if !logicText(text, 240) {
								return false, errors.New("게임 안내는 공백만일 수 없습니다.")
							}
						}
					}
					return c.Values.Version >= 3 && a.Type != "message", nil
				case "portal":
					if !idPattern.MatchString(a.LevelID) || (a.ActorID != "" && !idPattern.MatchString(a.ActorID)) {
						return false, errors.New("레벨 이동 대상 ID를 확인하세요.")
					}
					return c.Values.Version >= 3, nil
				case "call", "startTask", "if", "return":
					if c.Values.Version < 3 {
						return false, errors.New("함수·분기·반환에는 행동 형식 3이 필요합니다.")
					}
				default:
					return false, errors.New("지원하지 않는 행동입니다.")
				}
				switch a.Type {
				case "if":
					if err := c.Values.check(a.Condition, LogicVariable{Name: "분기", Type: "boolean"}, false); err != nil {
						return false, err
					}
					left, err := visit(a.Then, depth+1, true)
					if err != nil {
						return false, fmt.Errorf("참 갈래: %w", err)
					}
					right, err := visit(a.Else, depth+1, true)
					if err != nil {
						return false, fmt.Errorf("거짓 갈래: %w", err)
					}
					return left && right, nil
				case "forEach":
					previous := c.IterationVariables
					c.IterationVariables = maps.Clone(previous)
					if c.IterationVariables == nil {
						c.IterationVariables = map[string]bool{}
					}
					c.IterationVariables[a.Variable] = true
					c.IterationVariables[a.ItemVariable] = true
					c.IterationVariables[a.IndexVariable] = true
					if a.KeyVariable != "" {
						c.IterationVariables[a.KeyVariable] = true
					}
					bodyTerminates, err := visit(a.Actions, depth+1, true)
					c.IterationVariables = previous
					if err != nil {
						return false, fmt.Errorf("반복 본문: %w", err)
					}
					if bodyTerminates || containsLoopEscapeAction(a.Actions) {
						return false, errors.New("컬렉션 순회 본문에는 대기·작업 제어·액터 수명 변경·함수 호출·레벨 이동·종료 행동을 넣을 수 없습니다.")
					}
					return false, nil
				case "return":
					if c.Function == nil {
						return false, errors.New("반환은 함수 안에서만 사용합니다.")
					}
					if c.Function.ReturnType == "void" {
						if a.Value != nil {
							return false, errors.New("결과 없는 함수는 반환값을 지정하지 않습니다.")
						}
						return true, nil
					}
					return true, c.Values.check(a.Value, LogicVariable{Name: "함수 반환", Type: c.Function.ReturnType, TypeSchema: c.Function.ReturnSchema}, false)
				case "call", "startTask":
					lookup := c.Functions
					scope := "level"
					if a.Scope == "project" {
						lookup, scope = c.ProjectFunctions, "project"
					} else if c.Values.Project {
						return false, errors.New("공용 함수에서는 scope project로 공용 함수만 호출합니다.")
					}
					f, ok := lookup[a.Function]
					if !ok {
						return false, fmt.Errorf("%s 함수 %q를 찾을 수 없습니다.", scope, a.Function)
					}
					if a.Type == "startTask" && (f.ReturnType != "void" || a.Result != "") {
						return false, errors.New("작업 시작에는 결과 없는 함수가 필요하며 result를 지정하지 않습니다.")
					}
					if a.Arguments == nil || len(a.Arguments) != len(f.Parameters) {
						return false, errors.New("함수의 모든 인자를 정확히 한 번 지정하세요.")
					}
					args := map[string]json.RawMessage{}
					for _, arg := range a.Arguments {
						if _, ok := args[arg.Parameter]; ok {
							return false, errors.New("호출 인자 ID가 중복되었습니다.")
						}
						args[arg.Parameter] = arg.Value
					}
					for _, p := range f.Parameters {
						raw, ok := args[p.ID]
						if !ok {
							return false, fmt.Errorf("호출 인자 %s가 없습니다.", p.ID)
						}
						if p.TypeSchema != nil {
							if err := c.Values.check(raw, LogicVariable{Name: p.Name, Type: p.Type, TypeSchema: p.TypeSchema}, false); err != nil {
								return false, err
							}
							continue
						}
						value, err := c.Values.infer(raw)
						if err != nil {
							return false, err
						}
						if value.Kind != p.Type {
							return false, fmt.Errorf("호출 인자 %s에는 %s 값이 필요합니다.", p.ID, p.Type)
						}
						if p.Type == "actor" && p.RequiresCollision != nil && *p.RequiresCollision && !value.Collision && !value.UnknownCapabilities {
							return false, fmt.Errorf("호출 인자 %s에는 충돌체가 필요합니다.", p.ID)
						}
						for _, name := range p.Requires {
							if !value.Capabilities[name] && !value.UnknownCapabilities {
								return false, fmt.Errorf("호출 인자 %s에는 %s 기능이 필요합니다.", p.ID, name)
							}
						}
					}
					if a.Result != "" {
						v, err := c.variable(a.Result)
						if err != nil {
							return false, err
						}
						if f.ReturnType == "void" || v.Type != f.ReturnType || !reflect.DeepEqual(v.TypeSchema, f.ReturnSchema) {
							return false, errors.New("함수 반환 타입과 결과를 저장할 변수 타입이 다릅니다.")
						}
					}
					return false, nil
				}
				panic("validated action kind")
			}()
			if err != nil {
				return false, fmt.Errorf("행동 %d (%s): %w", i+1, a.Type, err)
			}
			terminates = terminates || ends
		}
		return terminates, nil
	}
	return visit(actions, 1, allowEmpty)
}

func containsLoopEscapeAction(actions []LogicAction) bool {
	for _, action := range actions {
		switch action.Type {
		case "wait", "startTask", "cancelTask", "tweenMove", "tweenRotate", "call", "return", "portal", "win", "lose", "destroy", "active":
			return true
		}
		if containsLoopEscapeAction(action.Then) || containsLoopEscapeAction(action.Else) || containsLoopEscapeAction(action.Actions) {
			return true
		}
	}
	return false
}

func walkLogicActions(logic *GameplayLogic, visit func(LogicAction) error) error {
	var walk func([]LogicAction) error
	walk = func(actions []LogicAction) error {
		for _, a := range actions {
			if err := visit(a); err != nil {
				return err
			}
			if a.Type == "if" {
				if err := walk(a.Then); err != nil {
					return err
				}
				if err := walk(a.Else); err != nil {
					return err
				}
			}
			if a.Type == "forEach" {
				if err := walk(a.Actions); err != nil {
					return err
				}
			}
		}
		return nil
	}
	for _, r := range logic.Rules {
		if err := walk(r.Actions); err != nil {
			return err
		}
	}
	for _, f := range logic.Functions {
		if err := walk(f.Actions); err != nil {
			return err
		}
	}
	for _, machine := range logic.StateMachines {
		for _, state := range machine.States {
			if err := walk(state.OnEnter); err != nil {
				return err
			}
			if err := walk(state.OnExit); err != nil {
				return err
			}
		}
		for _, transition := range machine.Transitions {
			if err := walk(transition.Actions); err != nil {
				return err
			}
		}
	}
	return nil
}
