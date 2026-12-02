package studioapp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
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
	ID         string           `json:"id"`
	Name       string           `json:"name"`
	Parameters []LogicParameter `json:"parameters"`
	Locals     []LogicLocal     `json:"locals"`
	ReturnType string           `json:"returnType"`
	Actions    []LogicAction    `json:"actions"`
}
type LogicParameter struct {
	ID                string   `json:"id"`
	Name              string   `json:"name"`
	Type              string   `json:"type"`
	RequiresCollision *bool    `json:"requiresCollision,omitempty"`
	Requires          []string `json:"requires,omitempty"`
}
type LogicLocal struct {
	ID      string          `json:"id"`
	Name    string          `json:"name"`
	Type    string          `json:"type"`
	Initial json.RawMessage `json:"initial"`
}
type LogicArgument struct {
	Parameter string          `json:"parameter"`
	Value     json.RawMessage `json:"value"`
}

func (v *LogicFunction) UnmarshalJSON(b []byte) error {
	type wire LogicFunction
	return decodeRequired(b, (*wire)(v), "id", "name", "parameters", "locals", "returnType", "actions")
}
func (v *LogicParameter) UnmarshalJSON(b []byte) error {
	type wire LogicParameter
	if err := rejectNullFields(b, "requiresCollision", "requires"); err != nil {
		return err
	}
	return decodeRequired(b, (*wire)(v), "id", "name", "type")
}
func (v *LogicLocal) UnmarshalJSON(b []byte) error {
	type wire LogicLocal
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
		if json.Unmarshal(props["type"], &kind) != nil || kind != "if" {
			return nil
		}
		for _, name := range []string{"then", "else"} {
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
		if !idPattern.MatchString(f.ID) || !validName(f.Name) || functions[f.ID].ID != "" || f.Parameters == nil || len(f.Parameters) > logicMaxParameters || f.Locals == nil || len(f.Locals) > logicMaxLocals || (!publicValueType(f.ReturnType, logic.Version) && f.ReturnType != "void") {
			return nil, errors.New("함수 ID·이름·인자(0~8)·지역 변수(0~8)·반환 타입을 확인하세요.")
		}
		parameters, locals := map[string]bool{}, map[string]bool{}
		for _, p := range f.Parameters {
			if !idPattern.MatchString(p.ID) || !validName(p.Name) || parameters[p.ID] || (!scalarLogicType(p.Type) && p.Type != "actor") || p.Type != "actor" && p.RequiresCollision != nil {
				return nil, fmt.Errorf("함수 %s의 인자 ID·타입·충돌체 조건을 확인하세요.", f.ID)
			}
			parameters[p.ID] = true
			if err := p.validateRequirements(logic.Version); err != nil {
				return nil, fmt.Errorf("함수 %s의 인자 %s: %w", f.ID, p.ID, err)
			}
		}
		for _, v := range f.Locals {
			if !idPattern.MatchString(v.ID) || !validName(v.Name) || locals[v.ID] || !publicValueType(v.Type, logic.Version) {
				return nil, fmt.Errorf("함수 %s의 지역 변수 ID·타입을 확인하세요.", f.ID)
			}
			if err := (LogicVariable{Name: v.Name, Type: v.Type}).checkValue(v.Initial, false); err != nil {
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
			values.Variables["local:"+v.ID] = LogicVariable{ID: v.ID, Name: v.Name, Scope: "local", Type: v.Type, Initial: v.Initial}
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
	Values           expressionContext
	Functions        map[string]LogicFunction
	ProjectFunctions map[string]LogicFunction
	Function         *LogicFunction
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
				if timelineAction(a.Type) && c.Values.Version < 6 {
					return false, errors.New("대기·작업 시작/취소·변환 보간에는 행동 형식 6이 필요합니다.")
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
					return true, c.Values.check(a.Value, LogicVariable{Name: "함수 반환", Type: c.Function.ReturnType}, false)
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
						if f.ReturnType == "void" || v.Type != f.ReturnType {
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
	return nil
}
