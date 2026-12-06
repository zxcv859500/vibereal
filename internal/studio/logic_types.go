package studioapp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
	"unicode/utf8"

	"vibereal.studio/editor/internal/enginewire"
)

const (
	logicTypeSchemaVersion = 1
	logicTypeMaxDepth      = 8
	logicTypeMaxNodes      = 2048
	logicTypeMaxFields     = 32
	logicTypeMaxElements   = 128
	logicTypeMaxKeyRunes   = 64
	logicTypeMaxValueBytes = 256 << 10
)

// LogicTypeDescriptor is the bounded, versioned shape for composite behavior
// values. Actor reference leaves are remapped by checkpoint identity restore.
type LogicTypeDescriptor struct {
	Version int            `json:"version"`
	Root    LogicValueType `json:"root"`
}

type LogicValueType struct {
	Kind   string            `json:"kind"`
	Items  *LogicValueType   `json:"items,omitempty"`
	Values *LogicValueType   `json:"values,omitempty"`
	Fields []LogicValueField `json:"fields,omitempty"`
}

type LogicValueField struct {
	Name string         `json:"name"`
	Type LogicValueType `json:"type"`
}

func logicCompositeType(kind string) bool {
	return kind == "array" || kind == "map" || kind == "record"
}

func (d *LogicTypeDescriptor) UnmarshalJSON(raw []byte) error {
	props, err := objectFields(raw)
	if err != nil {
		return err
	}
	if len(props) != 2 {
		return errors.New("타입 descriptor에는 version과 root만 지정하세요.")
	}
	return decodeRequired(raw, (*struct {
		Version int            `json:"version"`
		Root    LogicValueType `json:"root"`
	})(d), "version", "root")
}

func (t *LogicValueType) UnmarshalJSON(raw []byte) error {
	props, err := objectFields(raw)
	if err != nil {
		return err
	}
	if len(props) < 1 || len(props) > 4 {
		return errors.New("타입 노드 속성 수가 올바르지 않습니다.")
	}
	for name := range props {
		if name != "kind" && name != "items" && name != "values" && name != "fields" {
			return fmt.Errorf("알 수 없는 타입 노드 속성 %q입니다.", name)
		}
	}
	if err := rejectNullFields(raw, "items", "values", "fields"); err != nil {
		return err
	}
	type wire LogicValueType
	return decodeRequired(raw, (*wire)(t), "kind")
}

func (f *LogicValueField) UnmarshalJSON(raw []byte) error {
	props, err := objectFields(raw)
	if err != nil {
		return err
	}
	if len(props) != 2 {
		return errors.New("record 필드에는 name과 type만 지정하세요.")
	}
	type wire LogicValueField
	return decodeRequired(raw, (*wire)(f), "name", "type")
}

// ParseLogicTypeDescriptor rejects duplicate/unknown JSON fields and bounds the
// descriptor wire before recursive decoding.
func ParseLogicTypeDescriptor(raw []byte) (LogicTypeDescriptor, error) {
	var descriptor LogicTypeDescriptor
	if err := checkLogicTypeWireBudget(raw); err != nil {
		return descriptor, err
	}
	if err := json.Unmarshal(raw, &descriptor); err != nil {
		return descriptor, err
	}
	if err := descriptor.Validate(); err != nil {
		return descriptor, err
	}
	return descriptor, nil
}

func checkLogicTypeWireBudget(raw []byte) error {
	if len(raw) == 0 || len(raw) > 16<<10 || !utf8.Valid(raw) {
		return errors.New("타입 descriptor는 UTF-8 16 KiB 이하여야 합니다.")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	depth, tokens := 0, 0
	for {
		token, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return errors.New("타입 descriptor JSON 형식을 확인하세요.")
		}
		tokens++
		if tokens > 1024 {
			return errors.New("타입 descriptor 항목 수가 한도를 넘었습니다.")
		}
		if delim, ok := token.(json.Delim); ok {
			switch delim {
			case '{', '[':
				depth++
				if depth > logicTypeMaxDepth+4 {
					return errors.New("타입 descriptor 깊이는 8단계까지입니다.")
				}
			case '}', ']':
				depth--
				if depth < 0 {
					return errors.New("타입 descriptor JSON 괄호가 잘못되었습니다.")
				}
			}
		}
	}
	if depth != 0 {
		return errors.New("타입 descriptor JSON 괄호가 닫히지 않았습니다.")
	}
	return nil
}

func (d LogicTypeDescriptor) Validate() error {
	if d.Version != logicTypeSchemaVersion {
		return fmt.Errorf("지원하지 않는 타입 descriptor 버전 %d입니다.", d.Version)
	}
	if !logicCompositeType(d.Root.Kind) {
		return errors.New("typeSchema root는 array·map·record여야 합니다.")
	}
	nodes := 0
	return validateLogicValueType(d.Root, 1, &nodes)
}

func validateLogicValueType(t LogicValueType, depth int, nodes *int) error {
	*nodes++
	if depth > logicTypeMaxDepth || *nodes > logicTypeMaxNodes {
		return errors.New("복합 타입 깊이 또는 노드 한도를 초과했습니다.")
	}
	switch t.Kind {
	case "boolean", "number", "string", "actor":
		if t.Items != nil || t.Values != nil || t.Fields != nil {
			return errors.New("기본 타입에는 하위 descriptor를 넣을 수 없습니다.")
		}
	case "array":
		if t.Items == nil || t.Values != nil || t.Fields != nil {
			return errors.New("array 타입에는 items 하나가 필요합니다.")
		}
		return validateLogicValueType(*t.Items, depth+1, nodes)
	case "map":
		if t.Values == nil || t.Items != nil || t.Fields != nil {
			return errors.New("map 타입에는 values 하나가 필요합니다.")
		}
		return validateLogicValueType(*t.Values, depth+1, nodes)
	case "record":
		if t.Fields == nil || len(t.Fields) == 0 || len(t.Fields) > logicTypeMaxFields || t.Items != nil || t.Values != nil {
			return errors.New("record 타입에는 1~32개 필드만 지정할 수 있습니다.")
		}
		seen := map[string]bool{}
		for _, field := range t.Fields {
			if !idPattern.MatchString(field.Name) || seen[field.Name] {
				return errors.New("record 필드 ID가 잘못되었거나 중복되었습니다.")
			}
			seen[field.Name] = true
			if err := validateLogicValueType(field.Type, depth+1, nodes); err != nil {
				return err
			}
		}
	default:
		return fmt.Errorf("지원하지 않는 복합 타입 %q입니다.", t.Kind)
	}
	return nil
}

func (d LogicTypeDescriptor) ValidateValue(raw json.RawMessage) error {
	if err := d.Validate(); err != nil {
		return err
	}
	if len(raw) == 0 || len(raw) > logicTypeMaxValueBytes || !utf8.Valid(raw) {
		return errors.New("복합 변수 값은 UTF-8 256 KiB 이하여야 합니다.")
	}
	nodes := 0
	if err := checkLogicValueJSON(raw, 1, &nodes); err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return errors.New("복합 변수 JSON 값을 확인하세요.")
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		return errors.New("복합 변수 값 뒤에 추가 JSON 데이터가 있습니다.")
	}
	nodes = 0
	return validateLogicValue(d.Root, value, 1, &nodes)
}

// ValidateInitialValue rejects persisted actor identities in authored defaults.
// Runtime values may contain references, but defaults must begin with nulls.
func (d LogicTypeDescriptor) ValidateInitialValue(raw json.RawMessage) error {
	if err := d.ValidateValue(raw); err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return err
	}
	return validateLogicActorInitial(d.Root, value)
}

func validateLogicActorInitial(t LogicValueType, value any) error {
	switch t.Kind {
	case "actor":
		if value != nil {
			return errors.New("복합 초기값의 actor 참조는 null이어야 합니다.")
		}
	case "array":
		for _, item := range value.([]any) {
			if err := validateLogicActorInitial(*t.Items, item); err != nil {
				return err
			}
		}
	case "map":
		for _, item := range value.(map[string]any) {
			if err := validateLogicActorInitial(*t.Values, item); err != nil {
				return err
			}
		}
	case "record":
		fields := value.(map[string]any)
		for _, field := range t.Fields {
			if err := validateLogicActorInitial(field.Type, fields[field.Name]); err != nil {
				return err
			}
		}
	}
	return nil
}

func checkLogicValueJSON(raw []byte, depth int, nodes *int) error {
	*nodes++
	if depth > logicTypeMaxDepth || *nodes > logicTypeMaxNodes {
		return errors.New("복합 값 깊이 또는 노드 한도를 초과했습니다.")
	}
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return errors.New("복합 변수 JSON 값이 비어 있습니다.")
	}
	switch raw[0] {
	case '{':
		fields, err := objectFields(raw)
		if err != nil {
			return errors.New("복합 변수 객체 JSON 형식 또는 중복 key를 확인하세요.")
		}
		if len(fields) > logicTypeMaxElements {
			return errors.New("복합 변수 객체는 128개 이하 항목이어야 합니다.")
		}
		for _, child := range fields {
			if err := checkLogicValueJSON(child, depth+1, nodes); err != nil {
				return err
			}
		}
	case '[':
		var values []json.RawMessage
		if err := json.Unmarshal(raw, &values); err != nil || len(values) > logicTypeMaxElements {
			return errors.New("복합 변수 배열 JSON 형식 또는 128개 한도를 확인하세요.")
		}
		for _, child := range values {
			if err := checkLogicValueJSON(child, depth+1, nodes); err != nil {
				return err
			}
		}
	default:
		var scalar any
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.UseNumber()
		if err := decoder.Decode(&scalar); err != nil {
			return errors.New("복합 변수 JSON scalar 형식을 확인하세요.")
		}
		if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
			return errors.New("복합 변수 값 뒤에 추가 JSON 데이터가 있습니다.")
		}
	}
	return nil
}

func validateLogicValue(t LogicValueType, value any, depth int, nodes *int) error {
	*nodes++
	if depth > logicTypeMaxDepth || *nodes > logicTypeMaxNodes {
		return errors.New("복합 값 깊이 또는 노드 한도를 초과했습니다.")
	}
	switch t.Kind {
	case "actor":
		if value == nil {
			return nil
		}
		raw, err := json.Marshal(value)
		if err != nil {
			return errors.New("actor 값 형식을 확인하세요.")
		}
		if _, err := enginewire.ParseActorRef(raw); err != nil {
			return errors.New("actor 값은 null 또는 유효한 액터 참조여야 합니다.")
		}
	case "boolean":
		if _, ok := value.(bool); !ok {
			return errors.New("boolean 값이 필요합니다.")
		}
	case "number":
		n, ok := value.(json.Number)
		if !ok {
			return errors.New("number 값이 필요합니다.")
		}
		f, err := n.Float64()
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f < -1e6 || f > 1e6 {
			return errors.New("number 값이 허용 범위를 벗어났습니다.")
		}
	case "string":
		s, ok := value.(string)
		if !ok || utf8.RuneCountInString(s) > 160 {
			return errors.New("string 값은 160자 이하여야 합니다.")
		}
	case "array":
		items, ok := value.([]any)
		if !ok || len(items) > logicTypeMaxElements {
			return errors.New("array 값은 128개 이하의 배열이어야 합니다.")
		}
		for _, item := range items {
			if err := validateLogicValue(*t.Items, item, depth+1, nodes); err != nil {
				return err
			}
		}
	case "map":
		values, ok := value.(map[string]any)
		if !ok || len(values) > logicTypeMaxElements {
			return errors.New("map 값은 128개 이하의 객체여야 합니다.")
		}
		for key, item := range values {
			if strings.TrimSpace(key) == "" || utf8.RuneCountInString(key) > logicTypeMaxKeyRunes {
				return errors.New("map key는 공백이 아닌 64자 이하 문자열이어야 합니다.")
			}
			if err := validateLogicValue(*t.Values, item, depth+1, nodes); err != nil {
				return err
			}
		}
	case "record":
		fields, ok := value.(map[string]any)
		if !ok || len(fields) != len(t.Fields) {
			return errors.New("record 값의 필드 구성이 descriptor와 다릅니다.")
		}
		for _, field := range t.Fields {
			item, exists := fields[field.Name]
			if !exists {
				return fmt.Errorf("record 필드 %q가 없습니다.", field.Name)
			}
			if err := validateLogicValue(field.Type, item, depth+1, nodes); err != nil {
				return fmt.Errorf("record 필드 %q: %w", field.Name, err)
			}
		}
	default:
		return fmt.Errorf("지원하지 않는 복합 값 타입 %q입니다.", t.Kind)
	}
	return nil
}
