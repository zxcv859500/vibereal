package studioapp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"unicode/utf8"
)

const expressionMaxDepth = 8
const expressionMaxNodes = 64

type expressionOperator struct {
	ID, Label string
	Inputs    []string
	Result    string
}

// The same signatures drive validation, both native editors and AI schemas.
var expressionOperators = []expressionOperator{
	{"add", "더하기", []string{"number", "number"}, "number"},
	{"subtract", "빼기", []string{"number", "number"}, "number"},
	{"multiply", "곱하기", []string{"number", "number"}, "number"},
	{"divide", "나누기", []string{"number", "number"}, "number"},
	{"modulo", "나머지", []string{"number", "number"}, "number"},
	{"min", "작은 값", []string{"number", "number"}, "number"},
	{"max", "큰 값", []string{"number", "number"}, "number"},
	{"negate", "부호 반전", []string{"number"}, "number"},
	{"abs", "절댓값", []string{"number"}, "number"},
	{"hypot", "2D 길이", []string{"number", "number"}, "number"},
	{"clamp", "범위 안으로 제한", []string{"number", "number", "number"}, "number"},
	{"not", "참/거짓 반전", []string{"boolean"}, "boolean"},
	{"and", "둘 다 참", []string{"boolean", "boolean"}, "boolean"},
	{"or", "하나 이상 참", []string{"boolean", "boolean"}, "boolean"},
	{"eq", "같음", []string{"scalar", "same"}, "boolean"},
	{"ne", "다름", []string{"scalar", "same"}, "boolean"},
	{"lt", "미만", []string{"number", "number"}, "boolean"},
	{"lte", "이하", []string{"number", "number"}, "boolean"},
	{"gt", "초과", []string{"number", "number"}, "boolean"},
	{"gte", "이상", []string{"number", "number"}, "boolean"},
	{"concat", "문자열 연결", []string{"string", "string"}, "string"},
	{"raycast", "물리 광선 질의", []string{"actor", "number", "number", "number", "number"}, "actor"},
	{"overlaps", "물리 형상 겹침", []string{"actor", "actor"}, "boolean"},
}

var expressionOperatorMinimumVersions = map[string]int{"hypot": 16}

type expressionContext struct {
	Version                 int
	AllowCompositeGetResult bool
	Variables               map[string]LogicVariable
	Signals                 map[string]string
	Event                   LogicEvent
	Objects                 map[string]Object
	AudioAssets             map[string]bool
	Parameters              map[string]LogicParameter
	FunctionID              string
	Project                 bool
	Authoring               *AuthoringContext
	ExternalActors          map[string]bool
}

// A non-nil literal is a direct constant, including an explicit literal node.
// Dynamic strings are type-checked here and checked against state options when
// assigned at runtime, rather than pretending their future values are known.
type expressionType struct {
	Kind                string
	Literal             json.RawMessage
	TypeSchema          *LogicTypeDescriptor
	ActorID             string
	Collision           bool
	Capabilities        map[string]bool
	UnknownCapabilities bool
}

func scalarExpressionType(raw json.RawMessage) (expressionType, error) {
	var v any
	if !utf8.Valid(raw) || json.Unmarshal(raw, &v) != nil {
		return expressionType{}, errors.New("수식의 상수 형식을 확인하세요.")
	}
	kind := ""
	switch v.(type) {
	case bool:
		kind = "boolean"
	case float64:
		kind = "number"
	case string:
		kind = "string"
	default:
		return expressionType{}, errors.New("수식 상수에는 참/거짓·숫자·문자열만 사용합니다.")
	}
	if err := (LogicVariable{Name: "수식 상수", Type: kind}).checkValue(raw, false); err != nil {
		return expressionType{}, err
	}
	return expressionType{Kind: kind, Literal: raw}, nil
}

func (c expressionContext) eventType(field string) (string, error) {
	if c.FunctionID != "" {
		return "", errors.New("함수에서는 이벤트를 직접 읽지 않습니다. 호출 인자로 전달하세요.")
	}
	e := c.Event
	switch field {
	case "type":
		return "string", nil
	case "source":
		if slices.Contains([]string{"enter", "exit", "interact", "contactBegin", "contactEnd"}, e.Type) {
			return "string", nil
		}
	case "actor":
		if c.Version >= 3 && slices.Contains([]string{"enter", "exit", "interact", "contactBegin", "contactEnd"}, e.Type) {
			return "actor", nil
		}
	case "variable":
		if e.Type == "change" {
			return "string", nil
		}
	case "other":
		if c.Version >= 7 && slices.Contains([]string{"enter", "exit", "interact", "contactBegin", "contactEnd"}, e.Type) {
			return "actor", nil
		}
	case "old", "new":
		if v, ok := c.Variables[e.Variable]; e.Type == "change" && ok {
			return v.Type, nil
		}
	case "name":
		if e.Type == "signal" {
			return "string", nil
		}
	case "payload":
		if typ, ok := c.Signals[e.Name]; e.Type == "signal" && ok {
			return typ, nil
		}
	}
	return "", fmt.Errorf("%s 이벤트에서 %q 값을 사용할 수 없습니다.", e.Type, field)
}

func (c expressionContext) infer(raw json.RawMessage) (expressionType, error) {
	nodes := 0
	var walk func(json.RawMessage, int) (expressionType, error)
	walk = func(raw json.RawMessage, depth int) (expressionType, error) {
		nodes++
		if nodes > expressionMaxNodes || depth > expressionMaxDepth {
			return expressionType{}, errors.New("수식은 깊이 8단계·노드 64개까지입니다.")
		}
		raw = bytes.TrimSpace(raw)
		if len(raw) == 0 || !utf8.Valid(raw) {
			return expressionType{}, errors.New("수식 값이 없거나 UTF-8 형식이 아닙니다.")
		}
		if raw[0] != '{' {
			if c.Version >= 7 && bytes.Equal(raw, []byte("null")) {
				return expressionType{Kind: "actor", Literal: raw}, nil
			}
			return scalarExpressionType(raw)
		}
		if c.Version < 2 || c.Version > 18 {
			return expressionType{}, errors.New("변수·이벤트 값과 계산식은 행동 형식 2~18에서 지원합니다.")
		}
		props, err := objectFields(raw)
		if err != nil {
			return expressionType{}, err
		}
		var kind string
		if json.Unmarshal(props["kind"], &kind) != nil {
			return expressionType{}, errors.New("수식 노드 종류가 필요합니다.")
		}
		keys := map[string][]string{
			"literal": {"kind", "value"}, "variable": {"kind", "variable"},
			"event": {"kind", "field"}, "operation": {"kind", "op", "args"},
			"parameter": {"kind", "parameter"}, "actor": {"kind", "actor"},
			"property": {"kind", "property", "target"},
		}[kind]
		if kind == "property" && c.Version < 5 {
			return expressionType{}, errors.New("액터 속성 조회에는 행동 형식 5가 필요합니다.")
		}
		if c.Project && (kind == "actor" || kind == "event") {
			return expressionType{}, errors.New("프로젝트 공용 함수에는 액터·이벤트 값을 인자로 전달하세요.")
		}
		if (kind == "parameter" || kind == "actor") && c.Version < 3 {
			return expressionType{}, errors.New("함수 인자·액터 참조에는 행동 형식 3이 필요합니다.")
		}
		if keys == nil || len(props) != len(keys) {
			return expressionType{}, errors.New("수식 노드 종류와 필수 속성을 확인하세요.")
		}
		for key, value := range props {
			if !slices.Contains(keys, key) || bytes.Equal(bytes.TrimSpace(value), []byte("null")) && !(c.Version >= 7 && (kind == "literal" && key == "value" || kind == "property" && key == "target")) {
				return expressionType{}, fmt.Errorf("수식의 잘못된 속성 %q입니다.", key)
			}
		}
		var node struct {
			Kind      string            `json:"kind"`
			Variable  string            `json:"variable"`
			Field     string            `json:"field"`
			Op        string            `json:"op"`
			Value     json.RawMessage   `json:"value"`
			Args      []json.RawMessage `json:"args"`
			Parameter string            `json:"parameter"`
			Actor     string            `json:"actor"`
			Property  string            `json:"property"`
			Target    json.RawMessage   `json:"target"`
		}
		if err := decodeNullableRequired(raw, &node, "value target", keys...); err != nil {
			return expressionType{}, err
		}
		switch kind {
		case "literal":
			if c.Version >= 7 && bytes.Equal(bytes.TrimSpace(node.Value), []byte("null")) {
				return expressionType{Kind: "actor", Literal: node.Value}, nil
			}
			return scalarExpressionType(node.Value)
		case "variable":
			v, ok := c.Variables[node.Variable]
			if !ok {
				return expressionType{}, fmt.Errorf("수식 변수 %q를 찾을 수 없습니다.", node.Variable)
			}
			return expressionType{Kind: v.Type, TypeSchema: v.TypeSchema, UnknownCapabilities: c.Version >= 7 && v.Type == "actor"}, nil
		case "event":
			typ, err := c.eventType(node.Field)
			if typ == "actor" && err == nil {
				if node.Field != "actor" {
					return expressionType{Kind: "actor", UnknownCapabilities: true}, nil
				}
				o, ok := c.Objects[c.Event.Source]
				if !ok {
					return expressionType{}, errors.New("이벤트 액터를 찾을 수 없습니다.")
				}
				return c.actorType(o), nil
			}
			return expressionType{Kind: typ}, err
		case "parameter":
			p, ok := c.Parameters[node.Parameter]
			if !ok || c.FunctionID == "" {
				return expressionType{}, fmt.Errorf("함수 인자 %q를 찾을 수 없습니다.", node.Parameter)
			}
			return parameterActorType(p), nil
		case "actor":
			o, ok := c.Objects[node.Actor]
			if !ok {
				return expressionType{}, fmt.Errorf("액터 참조 %q를 찾을 수 없습니다.", node.Actor)
			}
			return c.actorType(o), nil
		case "property":
			if c.Version >= 7 && (node.Property == "actor.exists" || node.Property == "actor.active") {
				target, err := walk(node.Target, depth+1)
				if err != nil {
					return expressionType{}, err
				}
				if target.Kind != "actor" {
					return expressionType{}, errors.New("안전 질의에는 actor 수식이 필요합니다.")
				}
				return expressionType{Kind: "boolean"}, nil
			}
			index := slices.IndexFunc(actorProperties, func(p actorProperty) bool { return p.ID == node.Property })
			if index < 0 {
				return expressionType{}, fmt.Errorf("지원하지 않는 액터 속성 %q입니다.", node.Property)
			}
			target, err := walk(node.Target, depth+1)
			if err != nil {
				return expressionType{}, fmt.Errorf("속성 %s의 대상: %w", node.Property, err)
			}
			if target.Kind != "actor" {
				return expressionType{}, fmt.Errorf("속성 %s에는 액터 참조 대상이 필요합니다.", node.Property)
			}
			if bytes.Equal(bytes.TrimSpace(target.Literal), []byte("null")) {
				return expressionType{}, errors.New("일반 속성에는 살아 있는 액터 대상이 필요합니다.")
			}
			property := actorProperties[index]
			if minimum := actorPropertyMinimumVersions[node.Property]; minimum > c.Version {
				return expressionType{}, fmt.Errorf("속성 %s에는 행동 형식 %d가 필요합니다.", node.Property, minimum)
			}
			if property.Requires != "" && !target.Capabilities[property.Requires] && !target.UnknownCapabilities {
				return expressionType{}, fmt.Errorf("속성 %s의 대상에는 %s 기능 또는 해당 인자 조건이 필요합니다.", node.Property, property.Requires)
			}
			return expressionType{Kind: property.Type}, nil
		case "operation":
			if node.Op == "overlaps" {
				if c.Version < 10 {
					return expressionType{}, errors.New("형상 겹침 질의에는 행동 형식 10이 필요합니다.")
				}
				if len(node.Args) != 2 {
					return expressionType{}, errors.New("형상 겹침 질의에는 두 액터가 필요합니다.")
				}
				for _, argument := range node.Args {
					actor, err := walk(argument, depth+1)
					if err != nil {
						return expressionType{}, err
					}
					if actor.Kind != "actor" || bytes.Equal(bytes.TrimSpace(actor.Literal), []byte("null")) {
						return expressionType{}, errors.New("형상 겹침 대상에는 살아 있는 물리 본체 액터가 필요합니다.")
					}
					if !actor.Capabilities["body"] && !actor.UnknownCapabilities {
						return expressionType{}, errors.New("형상 겹침 대상에는 물리 본체가 필요합니다.")
					}
				}
				return expressionType{Kind: "boolean"}, nil
			}
			if node.Op == "raycast" {
				if c.Version < 9 {
					return expressionType{}, errors.New("광선 질의에는 행동 형식 9가 필요합니다.")
				}
				if len(node.Args) != 5 {
					return expressionType{}, errors.New("광선 질의에는 원점 액터, 방향 XYZ, 거리 값이 필요합니다.")
				}
				origin, err := walk(node.Args[0], depth+1)
				if err != nil {
					return expressionType{}, err
				}
				if origin.Kind != "actor" || bytes.Equal(bytes.TrimSpace(origin.Literal), []byte("null")) {
					return expressionType{}, errors.New("광선 질의 원점에는 살아 있는 물리 본체 액터가 필요합니다.")
				}
				if !origin.Capabilities["body"] && !origin.UnknownCapabilities {
					return expressionType{}, errors.New("광선 질의 원점에는 물리 본체가 필요합니다.")
				}
				for _, argument := range node.Args[1:] {
					typ, err := walk(argument, depth+1)
					if err != nil {
						return expressionType{}, err
					}
					if typ.Kind != "number" {
						return expressionType{}, errors.New("광선 방향 XYZ와 거리는 숫자여야 합니다.")
					}
				}
				return expressionType{Kind: "actor", UnknownCapabilities: true}, nil
			}
			if node.Op == "length" {
				if c.Version < 8 {
					return expressionType{}, errors.New("collection 길이 조회에는 행동 형식 8이 필요합니다.")
				}
				if len(node.Args) != 1 {
					return expressionType{}, errors.New("collection 길이 조회에는 변수 참조 하나가 필요합니다.")
				}
				typ, err := walk(node.Args[0], depth+1)
				if err != nil {
					return expressionType{}, err
				}
				if typ.Kind != "array" && typ.Kind != "map" {
					return expressionType{}, errors.New("길이 조회에는 array 또는 map 변수가 필요합니다.")
				}
				if typ.TypeSchema == nil || typ.TypeSchema.Validate() != nil || typ.TypeSchema.Root.Kind != typ.Kind {
					return expressionType{}, errors.New("길이 조회 collection의 typeSchema를 확인하세요.")
				}
				return expressionType{Kind: "number"}, nil
			}
			if node.Op == "get" {
				if c.Version < 8 && !c.AllowCompositeGetResult {
					return expressionType{}, errors.New("collection 값 조회에는 행동 형식 8이 필요합니다.")
				}
				if len(node.Args) != 2 {
					return expressionType{}, errors.New("collection 값 조회에는 변수 참조와 인덱스/키가 필요합니다.")
				}
				collection, err := walk(node.Args[0], depth+1)
				if err != nil {
					return expressionType{}, err
				}
				if collection.TypeSchema == nil || collection.TypeSchema.Validate() != nil || collection.TypeSchema.Root.Kind != collection.Kind {
					return expressionType{}, errors.New("collection 값 조회의 typeSchema를 확인하세요.")
				}
				var element *LogicValueType
				indexType := ""
				switch collection.Kind {
				case "array":
					element = collection.TypeSchema.Root.Items
					indexType = "number"
				case "map":
					element = collection.TypeSchema.Root.Values
					indexType = "string"
				default:
					return expressionType{}, errors.New("값 조회에는 array 또는 map 변수가 필요합니다.")
				}
				index, err := walk(node.Args[1], depth+1)
				if err != nil {
					return expressionType{}, err
				}
				if index.Kind != indexType {
					return expressionType{}, fmt.Errorf("%s 값 조회 인덱스/키는 %s 타입이어야 합니다.", collection.Kind, indexType)
				}
				if element == nil {
					return expressionType{}, errors.New("collection 값 descriptor를 확인하세요.")
				}
				if logicCompositeType(element.Kind) {
					return expressionType{Kind: element.Kind, TypeSchema: &LogicTypeDescriptor{Version: logicTypeSchemaVersion, Root: *element}}, nil
				}
				if c.Version < 8 && c.AllowCompositeGetResult {
					return expressionType{}, errors.New("UI 복합 함수 인자에서는 복합 get 결과만 사용할 수 있습니다.")
				}
				if !scalarLogicType(element.Kind) && element.Kind != "actor" {
					return expressionType{}, errors.New("collection 값 조회에는 기본형·actor 또는 복합 descriptor가 필요합니다.")
				}
				return expressionType{Kind: element.Kind}, nil
			}
			if node.Op == "contains" || node.Op == "hasKey" {
				if c.Version < 8 {
					return expressionType{}, errors.New("collection 검색에는 행동 형식 8이 필요합니다.")
				}
				if len(node.Args) != 2 {
					return expressionType{}, errors.New("collection 검색에는 array/map 수식과 값/키가 필요합니다.")
				}
				collection, err := walk(node.Args[0], depth+1)
				if err != nil {
					return expressionType{}, err
				}
				if collection.TypeSchema == nil || collection.TypeSchema.Validate() != nil || collection.TypeSchema.Root.Kind != collection.Kind {
					return expressionType{}, errors.New("collection 검색 변수의 typeSchema를 확인하세요.")
				}
				var expected string
				switch node.Op {
				case "contains":
					if collection.Kind != "array" || collection.TypeSchema.Root.Items == nil || !scalarLogicType(collection.TypeSchema.Root.Items.Kind) && collection.TypeSchema.Root.Items.Kind != "actor" {
						return expressionType{}, errors.New("contains는 기본 타입 또는 actor 원소 array만 지원합니다.")
					}
					expected = collection.TypeSchema.Root.Items.Kind
				case "hasKey":
					if collection.Kind != "map" {
						return expressionType{}, errors.New("hasKey에는 map 변수가 필요합니다.")
					}
					expected = "string"
				}
				value, err := walk(node.Args[1], depth+1)
				if err != nil {
					return expressionType{}, err
				}
				if value.Kind != expected {
					return expressionType{}, fmt.Errorf("collection %s 인수는 %s 타입이어야 합니다.", node.Op, expected)
				}
				return expressionType{Kind: "boolean"}, nil
			}
			if node.Op == "sort" {
				if c.Version < 8 {
					return expressionType{}, errors.New("array 정렬에는 행동 형식 8이 필요합니다.")
				}
				if len(node.Args) != 1 {
					return expressionType{}, errors.New("array 정렬에는 변수 참조 하나가 필요합니다.")
				}
				collection, err := walk(node.Args[0], depth+1)
				if err != nil {
					return expressionType{}, err
				}
				if collection.Kind != "array" || collection.TypeSchema == nil || collection.TypeSchema.Validate() != nil || collection.TypeSchema.Root.Kind != "array" || collection.TypeSchema.Root.Items == nil || !scalarLogicType(collection.TypeSchema.Root.Items.Kind) {
					return expressionType{}, errors.New("정렬에는 기본 타입 원소 array descriptor가 필요합니다.")
				}
				return expressionType{Kind: "array", TypeSchema: collection.TypeSchema}, nil
			}
			if node.Op == "append" || node.Op == "removeAt" {
				if c.Version < 8 {
					return expressionType{}, errors.New("array 수정에는 행동 형식 8이 필요합니다.")
				}
				if len(node.Args) != 2 {
					return expressionType{}, errors.New("array 수정에는 변수 참조와 값/인덱스가 필요합니다.")
				}
				collection, err := walk(node.Args[0], depth+1)
				if err != nil {
					return expressionType{}, err
				}
				if collection.Kind != "array" || collection.TypeSchema == nil || collection.TypeSchema.Validate() != nil || collection.TypeSchema.Root.Kind != "array" {
					return expressionType{}, errors.New("array 수정에는 descriptor가 있는 array 변수가 필요합니다.")
				}
				element := collection.TypeSchema.Root.Items
				if element == nil {
					return expressionType{}, errors.New("array 원소 descriptor를 확인하세요.")
				}
				value, err := walk(node.Args[1], depth+1)
				if err != nil {
					return expressionType{}, err
				}
				expected := element.Kind
				if node.Op == "removeAt" {
					expected = "number"
				}
				if value.Kind != expected {
					return expressionType{}, fmt.Errorf("array %s의 값은 %s 타입이어야 합니다.", node.Op, expected)
				}
				if node.Op == "append" && logicCompositeType(element.Kind) && !reflect.DeepEqual(value.TypeSchema, &LogicTypeDescriptor{Version: logicTypeSchemaVersion, Root: *element}) {
					return expressionType{}, errors.New("append 값의 typeSchema가 array 원소 descriptor와 다릅니다.")
				}
				if node.Op == "append" && !logicCompositeType(element.Kind) && !scalarLogicType(element.Kind) && element.Kind != "actor" {
					return expressionType{}, errors.New("append에는 기본 타입·actor 또는 복합 descriptor 원소가 필요합니다.")
				}
				return expressionType{Kind: "array", TypeSchema: collection.TypeSchema}, nil
			}
			if node.Op == "put" || node.Op == "delete" {
				if c.Version < 8 {
					return expressionType{}, errors.New("map 수정에는 행동 형식 8이 필요합니다.")
				}
				want := 2
				if node.Op == "put" {
					want = 3
				}
				if len(node.Args) != want {
					return expressionType{}, errors.New("map 수정에는 변수 참조·문자열 키와 선택적 값이 필요합니다.")
				}
				collection, err := walk(node.Args[0], depth+1)
				if err != nil {
					return expressionType{}, err
				}
				if collection.Kind != "map" || collection.TypeSchema == nil || collection.TypeSchema.Validate() != nil || collection.TypeSchema.Root.Kind != "map" {
					return expressionType{}, errors.New("map 수정에는 descriptor가 있는 map 변수가 필요합니다.")
				}
				valueType := collection.TypeSchema.Root.Values
				if valueType == nil {
					return expressionType{}, errors.New("map 값 descriptor를 확인하세요.")
				}
				key, err := walk(node.Args[1], depth+1)
				if err != nil {
					return expressionType{}, err
				}
				if key.Kind != "string" {
					return expressionType{}, errors.New("map 수정 키에는 문자열이 필요합니다.")
				}
				if node.Op == "put" {
					value, err := walk(node.Args[2], depth+1)
					if err != nil {
						return expressionType{}, err
					}
					if value.Kind != valueType.Kind {
						return expressionType{}, fmt.Errorf("map 값에는 %s 타입이 필요합니다.", valueType.Kind)
					}
					if logicCompositeType(valueType.Kind) && !reflect.DeepEqual(value.TypeSchema, &LogicTypeDescriptor{Version: logicTypeSchemaVersion, Root: *valueType}) {
						return expressionType{}, errors.New("put 값의 typeSchema가 map 값 descriptor와 다릅니다.")
					}
					if !logicCompositeType(valueType.Kind) && !scalarLogicType(valueType.Kind) && valueType.Kind != "actor" {
						return expressionType{}, errors.New("put에는 기본 타입·actor 또는 복합 descriptor 값이 필요합니다.")
					}
				}
				return expressionType{Kind: "map", TypeSchema: collection.TypeSchema}, nil
			}
			index := slices.IndexFunc(expressionOperators, func(op expressionOperator) bool { return op.ID == node.Op })
			if index < 0 {
				return expressionType{}, fmt.Errorf("지원하지 않는 수식 연산 %q입니다.", node.Op)
			}
			if minimum := expressionOperatorMinimumVersions[node.Op]; minimum > c.Version {
				return expressionType{}, fmt.Errorf("%s에는 행동 형식 %d가 필요합니다.", node.Op, minimum)
			}
			op := expressionOperators[index]
			if len(node.Args) != len(op.Inputs) {
				return expressionType{}, fmt.Errorf("%s에는 값 %d개가 필요합니다.", op.Label, len(op.Inputs))
			}
			firstType := ""
			for i, argument := range node.Args {
				typ, err := walk(argument, depth+1)
				if err != nil {
					return expressionType{}, err
				}
				expected := op.Inputs[i]
				if expected == "same" {
					expected = firstType
				}
				if expected == "scalar" && !scalarLogicType(typ.Kind) && !(c.Version >= 7 && typ.Kind == "actor" && (node.Op == "eq" || node.Op == "ne")) || expected != "scalar" && typ.Kind != expected {
					return expressionType{}, fmt.Errorf("%s의 %d번째 값은 %s 타입이어야 합니다.", op.Label, i+1, expected)
				}
				if i == 0 {
					firstType = typ.Kind
				}
			}
			return expressionType{Kind: op.Result}, nil
		}
		panic("validated expression kind")
	}
	return walk(raw, 1)
}

func (c expressionContext) check(raw json.RawMessage, destination LogicVariable, options bool) error {
	if logicCompositeType(destination.Type) {
		if destination.TypeSchema == nil {
			return fmt.Errorf("%s 변수의 typeSchema가 없습니다.", destination.Name)
		}
		props, err := objectFields(raw)
		if err != nil {
			return errors.New("복합 변수에는 literal 또는 같은 타입 변수 참조가 필요합니다.")
		}
		var kind string
		if json.Unmarshal(props["kind"], &kind) != nil {
			return errors.New("복합 변수 수식 종류를 확인하세요.")
		}
		if kind == "literal" {
			if len(props) != 2 || props["value"] == nil {
				return errors.New("복합 literal에는 kind와 value만 지정하세요.")
			}
			if err := destination.TypeSchema.ValidateValue(props["value"]); err != nil {
				return fmt.Errorf("%s 변수 값: %w", destination.Name, err)
			}
			return nil
		}
		if kind != "variable" || len(props) != 2 || props["variable"] == nil {
			if kind != "operation" {
				return errors.New("복합 변수에는 literal·변수 참조 또는 동일 descriptor 연산이 필요합니다.")
			}
			result, err := c.infer(raw)
			if err != nil {
				return err
			}
			if result.Kind != destination.Type || !reflect.DeepEqual(result.TypeSchema, destination.TypeSchema) {
				return fmt.Errorf("%s 변수에는 같은 descriptor의 %s 연산 결과가 필요합니다.", destination.Name, destination.Type)
			}
			return nil
		}
		result, err := c.infer(raw)
		if err != nil {
			return err
		}
		if result.Kind != destination.Type || !reflect.DeepEqual(result.TypeSchema, destination.TypeSchema) {
			return fmt.Errorf("%s 변수에는 같은 descriptor를 가진 %s 변수 값이 필요합니다.", destination.Name, destination.Type)
		}
		return nil
	}
	result, err := c.infer(raw)
	if err != nil {
		return err
	}
	if result.Kind != destination.Type {
		return fmt.Errorf("%s 변수에는 %s 값이 필요합니다 (수식 결과: %s).", destination.Name, destination.Type, result.Kind)
	}
	if result.Literal != nil {
		return destination.checkValue(result.Literal, options)
	}
	return nil
}

func expressionCatalog() fields {
	ops := make([]fields, 0, len(expressionOperators))
	for _, op := range expressionOperators {
		entry := fields{"id": op.ID, "label": op.Label, "inputs": op.Inputs, "result": op.Result}
		if op.ID == "overlaps" {
			entry["minimumVersion"] = 10
		}
		if minimum := expressionOperatorMinimumVersions[op.ID]; minimum > 0 {
			entry["minimumVersion"] = minimum
		}
		ops = append(ops, entry)
	}
	ops = append(ops,
		fields{"id": "length", "label": "배열·맵 길이", "inputs": []string{"collection"}, "result": "number"},
		fields{"id": "get", "label": "배열 원소·맵 값 조회", "inputs": []string{"collection", "collectionKey"}, "result": "scalar"},
		fields{"id": "contains", "label": "배열에 값 포함", "inputs": []string{"array", "scalar"}, "result": "boolean"},
		fields{"id": "hasKey", "label": "맵에 키 포함", "inputs": []string{"map", "string"}, "result": "boolean"},
		fields{"id": "sort", "label": "배열 정렬", "inputs": []string{"array"}, "result": "array"},
		fields{"id": "append", "label": "배열에 값 추가", "inputs": []string{"array", "typedValue"}, "result": "array"},
		fields{"id": "removeAt", "label": "배열 인덱스 제거", "inputs": []string{"array", "number"}, "result": "array"},
		fields{"id": "put", "label": "맵 값 설정", "inputs": []string{"map", "string", "typedValue"}, "result": "map"},
		fields{"id": "delete", "label": "맵 키 제거", "inputs": []string{"map", "string"}, "result": "map"},
	)
	event := func(id, label, typ string, events ...string) fields {
		return fields{"id": id, "label": label, "type": typ, "events": events}
	}
	return fields{"version": 6, "maxDepth": expressionMaxDepth, "maxNodes": expressionMaxNodes, "operators": ops,
		"nodes":      []string{"literal", "variable", "event", "operation", "parameter", "actor", "property"},
		"properties": propertyCatalog(), "safeProperties": safePropertyCatalog(), "actorRequirements": actorRequirementsCatalog(),
		"eventFields": []fields{
			event("type", "이벤트 종류", "string", "start", "enter", "exit", "interact", "contactBegin", "contactEnd", "timer", "change", "signal"),
			event("source", "이벤트 액터", "string", "enter", "exit", "interact", "contactBegin", "contactEnd"),
			event("actor", "현재 이벤트 액터 참조", "actor", "enter", "exit", "interact", "contactBegin", "contactEnd"),
			event("other", "상대 이벤트 액터 참조", "actor", "enter", "exit", "interact", "contactBegin", "contactEnd"),
			event("variable", "변경된 변수 참조", "string", "change"),
			event("old", "변경 전 값", "changedVariable", "change"),
			event("new", "변경 후 값", "changedVariable", "change"),
			event("name", "신호 이름", "string", "signal"),
			event("payload", "신호로 받은 값", "signalPayload", "signal"),
		}}
}
