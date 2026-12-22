package studioapp

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

const (
	maxComponentTypeDefinitions       = 32
	maxComponentTypeRegistryBytes     = 1 << 20
	maxCustomComponentsPerObject      = 16
	maxCustomComponentBytesPerObject  = 512 << 10
	maxCustomComponentBytesPerProject = 16 << 20
)

// ComponentTypeDefinition describes bounded, authored data. It never declares
// executable behavior or grants an entity additional engine capabilities.
type ComponentTypeDefinition struct {
	ID         string              `json:"id"`
	Name       string              `json:"name"`
	TypeSchema LogicTypeDescriptor `json:"typeSchema"`
	Initial    json.RawMessage     `json:"initial"`
}

func (v *ComponentTypeDefinition) UnmarshalJSON(raw []byte) error {
	if err := rejectNullFields(raw, "typeSchema", "initial"); err != nil {
		return err
	}
	type wire ComponentTypeDefinition
	return decodeRequired(raw, (*wire)(v), "id", "name", "typeSchema", "initial")
}

func validateComponentTypeDefinitions(definitions []ComponentTypeDefinition) error {
	return validateComponentTypeDefinitionsForVersion(definitions, gameProjectFormatVersion)
}

func validateComponentTypeDefinitionsForVersion(definitions []ComponentTypeDefinition, projectVersion int) error {
	if len(definitions) > maxComponentTypeDefinitions {
		return fmt.Errorf("사용자 컴포넌트 타입은 프로젝트당 %d개까지입니다.", maxComponentTypeDefinitions)
	}
	encoded, err := json.Marshal(definitions)
	if err != nil || len(encoded) > maxComponentTypeRegistryBytes {
		return fmt.Errorf("사용자 컴포넌트 타입 정의는 %d MiB까지입니다.", maxComponentTypeRegistryBytes>>20)
	}
	seen := make(map[string]bool, len(definitions))
	reserved := map[string]bool{"render": true, "collider": true, "trigger": true, "controller": true, "gameplay": true, "custom": true}
	// Formats through 29 could contain either name as a user type on the
	// native/Go authoring paths. Format 30 is the first boundary that can
	// reserve both names consistently across every authoring surface.
	if projectVersion >= gameProjectAnimationControllerVersion {
		reserved["light"] = true
		reserved["animation"] = true
	}
	if projectVersion >= gameProjectHingeVersion {
		reserved["hinge"] = true
	}
	for _, definition := range definitions {
		if !idPattern.MatchString(definition.ID) || !validName(definition.Name) || seen[definition.ID] || reserved[strings.ToLower(definition.ID)] {
			return errors.New("사용자 컴포넌트 타입의 ID 또는 이름이 잘못되었거나 중복·예약되었습니다.")
		}
		seen[definition.ID] = true
		if definition.TypeSchema.Root.Kind != "record" {
			return fmt.Errorf("%s 컴포넌트 타입은 record descriptor가 필요합니다.", definition.Name)
		}
		if err := definition.TypeSchema.Validate(); err != nil {
			return fmt.Errorf("%s 컴포넌트 descriptor: %w", definition.Name, err)
		}
		if componentTypeHasActor(definition.TypeSchema.Root) {
			return fmt.Errorf("%s 컴포넌트 타입에는 actor 참조를 넣을 수 없습니다.", definition.Name)
		}
		if err := definition.TypeSchema.ValidateValue(definition.Initial); err != nil {
			return fmt.Errorf("%s 컴포넌트 기본값: %w", definition.Name, err)
		}
	}
	return nil
}

func cloneComponentTypes(definitions []ComponentTypeDefinition) []ComponentTypeDefinition {
	if definitions == nil {
		return nil
	}
	out := make([]ComponentTypeDefinition, len(definitions))
	for i, definition := range definitions {
		definition.Initial = append(json.RawMessage(nil), definition.Initial...)
		definition.TypeSchema = cloneLogicTypeDescriptor(definition.TypeSchema)
		out[i] = definition
	}
	return out
}

func cloneLogicTypeDescriptor(descriptor LogicTypeDescriptor) LogicTypeDescriptor {
	descriptor.Root = cloneLogicValueType(descriptor.Root)
	return descriptor
}

func cloneLogicValueType(value LogicValueType) LogicValueType {
	if value.Items != nil {
		item := cloneLogicValueType(*value.Items)
		value.Items = &item
	}
	if value.Values != nil {
		item := cloneLogicValueType(*value.Values)
		value.Values = &item
	}
	if value.Fields != nil {
		fields := make([]LogicValueField, len(value.Fields))
		for i, field := range value.Fields {
			field.Type = cloneLogicValueType(field.Type)
			fields[i] = field
		}
		value.Fields = fields
	}
	return value
}

func validateCustomComponentValues(components *Components, definitions []ComponentTypeDefinition) (int, error) {
	if components == nil || len(components.Custom) == 0 {
		return 0, nil
	}
	if len(components.Custom) > maxCustomComponentsPerObject {
		return 0, fmt.Errorf("엔티티당 사용자 컴포넌트는 %d개까지입니다.", maxCustomComponentsPerObject)
	}
	byID := make(map[string]ComponentTypeDefinition, len(definitions))
	for _, definition := range definitions {
		byID[definition.ID] = definition
	}
	bytes := 0
	for id, value := range components.Custom {
		definition, exists := byID[id]
		if !exists {
			return 0, fmt.Errorf("선언되지 않은 사용자 컴포넌트 타입 %q입니다.", id)
		}
		bytes += len(value)
		if err := definition.TypeSchema.ValidateValue(value); err != nil {
			return 0, fmt.Errorf("%s 컴포넌트 값: %w", definition.Name, err)
		}
	}
	if bytes > maxCustomComponentBytesPerObject {
		return 0, fmt.Errorf("엔티티의 사용자 컴포넌트 값은 %d KiB까지입니다.", maxCustomComponentBytesPerObject>>10)
	}
	return bytes, nil
}

func componentTypeHasActor(valueType LogicValueType) bool {
	if valueType.Kind == "actor" {
		return true
	}
	if valueType.Items != nil && componentTypeHasActor(*valueType.Items) {
		return true
	}
	if valueType.Values != nil && componentTypeHasActor(*valueType.Values) {
		return true
	}
	for _, field := range valueType.Fields {
		if componentTypeHasActor(field.Type) {
			return true
		}
	}
	return false
}
