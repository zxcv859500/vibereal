package studioapp

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

type ComponentEdit struct {
	ID         string            `json:"id"`
	Components []json.RawMessage `json:"components"`
}
type TransformEdit struct {
	ID       string  `json:"id"`
	Rotation Vector3 `json:"rotation"`
	Scale3   Vector3 `json:"scale3"`
	ParentID string  `json:"parentId"`
}

func (e *ComponentEdit) UnmarshalJSON(b []byte) error {
	type wire ComponentEdit
	return decodeRequired(b, (*wire)(e), "id", "components")
}
func (e *TransformEdit) UnmarshalJSON(b []byte) error {
	type wire TransformEdit
	return decodeRequired(b, (*wire)(e), "id", "rotation", "scale3", "parentId")
}

func applyBehaviorPatch(s *Scene, p Patch, index map[string]int, authoring *AuthoringContext) error {
	if p.Logic != nil {
		s.Logic = p.Logic
	}
	if len(p.ComponentEdits) > 256 || len(p.TransformEdits) > 256 {
		return errors.New("한 번의 속성 편집은 256개 이하입니다.")
	}
	maxComponents := maxAIComponentsForProject(0)
	if authoring != nil {
		maxComponents = maxAIComponentsForProject(authoring.ProjectVersion)
	}
	seen := map[string]bool{}
	for _, edit := range p.ComponentEdits {
		i, ok := index[edit.ID]
		if !ok || seen[edit.ID] || len(edit.Components) > maxComponents || edit.Components == nil {
			return errors.New("컴포넌트 변경 대상·목록을 확인하세요.")
		}
		seen[edit.ID] = true
		components := map[string]json.RawMessage{}
		for _, raw := range edit.Components {
			props, err := objectFields(raw)
			if err != nil {
				return err
			}
			var kind string
			if json.Unmarshal(props["type"], &kind) != nil {
				return errors.New("컴포넌트 종류가 필요합니다.")
			}
			if _, duplicate := components[kind]; duplicate {
				return errors.New("컴포넌트 종류가 중복되었습니다.")
			}
			delete(props, "type")
			if kind == "custom" {
				if authoring == nil || authoring.ProjectVersion < gameComponentTypesVersion || authoring.ComponentTypes == nil || len(props) != 1 || props["values"] == nil {
					return errors.New("AI 사용자 컴포넌트 편집에는 프로젝트 형식 17의 선언과 values가 필요합니다.")
				}
				if _, err := objectFields(props["values"]); err != nil {
					return fmt.Errorf("AI 사용자 컴포넌트 values: %w", err)
				}
				components[kind] = props["values"]
				continue
			}
			if kind == "gameplay" && (authoring == nil || authoring.ProjectVersion < gameComponentTypesVersion) {
				return errors.New("AI 게임 역할 컴포넌트에는 프로젝트 형식 17이 필요합니다.")
			}
			if kind == "light" && (authoring == nil || authoring.ProjectVersion < gameProjectAuthoredLightsVersion) {
				return errors.New("AI 광원 컴포넌트에는 프로젝트 형식 28이 필요합니다.")
			}
			value, err := json.Marshal(props)
			if err != nil {
				return err
			}
			components[kind] = value
		}
		raw, _ := json.Marshal(components)
		var parsed Components
		if err := json.Unmarshal(raw, &parsed); err != nil {
			return err
		}
		s.Objects[i].Components = &parsed
	}
	seen = map[string]bool{}
	for _, edit := range p.TransformEdits {
		i, ok := index[edit.ID]
		if !ok || seen[edit.ID] {
			return errors.New("변환 변경 대상이 없거나 중복되었습니다.")
		}
		seen[edit.ID] = true
		s.Objects[i].Rotation = &edit.Rotation
		s.Objects[i].Scale3 = &edit.Scale3
		s.Objects[i].ParentID = edit.ParentID
		if edit.Rotation == (Vector3{}) {
			s.Objects[i].Rotation = nil
		}
		if edit.Scale3 == (Vector3{1, 1, 1}) {
			s.Objects[i].Scale3 = nil
		}
	}
	s.promoteVersion()
	return nil
}

func maxAIComponentsForProject(projectVersion int) int {
	if projectVersion >= gameProjectAnimationControllerVersion {
		return 8 // Seven built-ins, including animation, plus one declared custom component.
	}
	if projectVersion >= gameProjectAuthoredLightsVersion {
		return 7 // Six built-ins, including lights, plus one declared custom component.
	}
	return 6 // Five built-ins plus one declared custom component.
}

func behaviorFieldSchema(field fields) schema {
	var result schema
	if field["jsonArray"] == true {
		if field["key"] == "events" {
			marker := requiredObject(schema{
				"time":   schema{"type": "number", "minimum": 0, "maximum": 600},
				"signal": schema{"type": "string", "minLength": 1, "maxLength": 80, "pattern": `\S`},
			}, "time", "signal")
			result = schema{"type": "array", "items": marker, "maxItems": maxAnimationEventMarkers}
		} else {
			vector := func(min, max float64) schema {
				return schema{"type": "array", "items": schema{"type": "number", "minimum": min, "maximum": max}, "minItems": 3, "maxItems": 3}
			}
			part := requiredObject(schema{
				"shape":    schema{"type": "string", "enum": []string{"box", "sphere", "capsule", "cylinder"}},
				"size":     vector(.05, 20),
				"offset":   vector(-20, 20),
				"rotation": vector(-360, 360),
			}, "shape", "size", "offset", "rotation")
			result = schema{"type": "array", "items": part, "maxItems": 7}
		}
	} else {
		switch field["type"] {
		case "string":
			result = schema{"type": "string"}
		case "number":
			result = schema{"type": "number"}
		case "boolean":
			result = schema{"type": "boolean"}
		case "color":
			result = schema{"type": "string", "pattern": "^#[0-9a-fA-F]{6}$"}
		case "vector":
			axis := schema{"type": "number"}
			if v, ok := field["min"]; ok {
				axis["minimum"] = v
			}
			if v, ok := field["max"]; ok {
				axis["maximum"] = v
			}
			result = schema{"type": "array", "items": axis, "minItems": 3, "maxItems": 3}
		case "value":
			result = schema{"type": []string{"boolean", "number", "string"}}
			if field["expression"] == true {
				result = schema{"$ref": "#/$defs/valueExpression"}
			}
		case "enum":
			values := []any{}
			for _, o := range field["options"].([]fields) {
				values = append(values, o["value"])
			}
			result = schema{"type": "string", "enum": values}
		case "integerEnum":
			values := []any{}
			for _, o := range field["options"].([]fields) {
				values = append(values, o["value"])
			}
			result = schema{"type": "integer", "enum": values}
		default:
			result = schema{"type": "string"}
		}
	}
	if field["type"] == "number" {
		if v, ok := field["min"]; ok {
			result["minimum"] = v
		}
		if v, ok := field["max"]; ok {
			result["maximum"] = v
		}
	}
	if v, ok := field["maxLength"]; ok && field["jsonArray"] != true {
		result["maxLength"] = v
	}
	if field["key"] == "upperBodyRoot" {
		result["minLength"] = 1
		result["pattern"] = `\S`
	}
	return result
}
func behaviorVariants(items []fields) schema {
	return behaviorVariantsForVersion(items, 2)
}
func behaviorVariantsForVersion(items []fields, version int) schema {
	variants := []schema{}
	fieldSchema := func(f fields) schema {
		if version >= 3 && f["expression"] == true {
			return functionFieldSchema(f, version)
		}
		if version == 1 && f["type"] == "value" {
			return schema{"type": []string{"boolean", "number", "string"}}
		}
		return behaviorFieldSchema(f)
	}
	for _, item := range items {
		if minimum, ok := item["minimumVersion"].(int); ok && version < minimum {
			continue
		}
		// Spawn maps have project-specific keys. A separate shared definition
		// supplies those exact signatures without allowing arbitrary JSON.
		if item["id"] == "spawn" {
			continue
		}
		// Version 8's recursive forEach action has a dedicated closed schema
		// below; the catalog entry exists for native action type pickers only.
		if item["id"] == "forEach" {
			continue
		}
		if version < 6 && timelineAction(item["id"].(string)) {
			continue
		}
		if special := functionActionVariants(item["id"].(string), version); special != nil {
			if version >= 3 {
				variants = append(variants, special...)
			}
			continue
		}
		props := schema{"type": schema{"type": "string", "enum": []any{item["id"]}}}
		keys := []string{"type"}
		optional := []fields{}
		for _, f := range item["fields"].([]fields) {
			if version == 1 && f["key"] == "payload" {
				continue
			}
			if f["optional"] == true {
				optional = append(optional, f)
				continue
			}
			key := f["key"].(string)
			props[key] = fieldSchema(f)
			keys = append(keys, key)
		}
		variants = append(variants, requiredObject(props, keys...))
		if len(optional) > 0 {
			full := schema{}
			for k, v := range props {
				full[k] = v
			}
			all := append([]string(nil), keys...)
			for _, f := range optional {
				key := f["key"].(string)
				full[key] = fieldSchema(f)
				all = append(all, key)
			}
			variants = append(variants, requiredObject(full, all...))
		}
	}
	return schema{"anyOf": variants}
}
func behaviorSchema(version int) schema {
	catalog := componentCatalog()
	str := schema{"type": "string"}
	actionRef := "#/$defs/action8"
	if version >= 18 {
		actionRef = "#/$defs/action18"
	} else if version >= 17 {
		actionRef = "#/$defs/action17"
	} else if version >= 16 {
		actionRef = "#/$defs/action16"
	} else if version >= 15 {
		actionRef = "#/$defs/action15"
	} else if version >= 14 {
		actionRef = "#/$defs/action14"
	} else if version >= 13 {
		actionRef = "#/$defs/action13"
	} else if version >= 12 {
		actionRef = "#/$defs/action12"
	} else if version >= 11 {
		actionRef = "#/$defs/action11"
	} else if version >= 10 {
		actionRef = "#/$defs/action10"
	}
	scalar := schema{"type": []string{"boolean", "number", "string"}}
	if version >= 2 {
		scalar = schema{"$ref": "#/$defs/valueExpression"}
	}
	if version >= 3 {
		scalar = schema{"$ref": functionValueRef(version)}
	}
	variables := []schema{}
	types := []string{"boolean", "number", "string"}
	if version >= 7 {
		types = append(types, "actor")
	}
	for _, scope := range []string{"game", "level", "entity"} {
		for _, typ := range types {
			props := schema{"id": str, "name": str, "scope": schema{"type": "string", "enum": []string{scope}}, "type": schema{"type": "string", "enum": []string{typ}}, "initial": schema{"type": typ}}
			if typ == "actor" {
				props["initial"] = schema{"type": "null"}
			}
			keys := []string{"id", "name", "scope", "type", "initial"}
			if scope == "entity" {
				props["owner"] = str
				keys = append(keys, "owner")
			}
			variables = append(variables, requiredObject(props, keys...))
			if typ == "string" {
				extended := schema{}
				for k, v := range props {
					extended[k] = v
				}
				extended["options"] = schema{"type": "array", "items": str, "minItems": 1, "maxItems": 32}
				variables = append(variables, requiredObject(extended, append(append([]string(nil), keys...), "options")...))
			}
		}
	}
	if version >= 8 {
		// Primitive-leaf collection declarations use regular JSON initial values.
		// Composite declarations encode initial JSON as a string so strict AI
		// schemas can accept descriptor-dependent object keys safely.
		for _, scope := range []string{"game", "level", "entity"} {
			for _, kind := range []string{"boolean", "number", "string"} {
				leaf := requiredObject(schema{"kind": schema{"type": "string", "enum": []string{kind}}}, "kind")
				initialItem := schema{"type": kind}
				if kind == "number" {
					initialItem["minimum"], initialItem["maximum"] = -1e6, 1e6
				}
				if kind == "string" {
					initialItem["maxLength"] = 160
				}
				for _, collection := range []string{"array", "map"} {
					rootProps := schema{"kind": schema{"type": "string", "enum": []string{collection}}}
					rootKeys := []string{"kind"}
					if collection == "array" {
						rootProps["items"] = leaf
						rootKeys = append(rootKeys, "items")
					} else {
						rootProps["values"] = leaf
						rootKeys = append(rootKeys, "values")
					}
					descriptor := requiredObject(schema{
						"version": schema{"type": "integer", "enum": []int{logicTypeSchemaVersion}},
						"root":    requiredObject(rootProps, rootKeys...),
					}, "version", "root")
					initial := schema{"type": "array", "items": initialItem, "maxItems": logicTypeMaxElements}
					if collection == "map" {
						initial = schema{"type": "object", "properties": schema{}, "required": []string{}, "additionalProperties": false}
					}
					props := schema{
						"id":         str,
						"name":       str,
						"scope":      schema{"type": "string", "enum": []string{scope}},
						"type":       schema{"type": "string", "enum": []string{collection}},
						"typeSchema": descriptor,
						"initial":    initial,
					}
					keys := []string{"id", "name", "scope", "type", "typeSchema", "initial"}
					if scope == "entity" {
						props["owner"] = str
						keys = append(keys, "owner")
					}
					variables = append(variables, requiredObject(props, keys...))
				}
			}
		}
		for _, scope := range []string{"game", "level", "entity"} {
			for _, kind := range []string{"array", "map", "record"} {
				props := schema{
					"id":         str,
					"name":       str,
					"scope":      schema{"type": "string", "enum": []string{scope}},
					"type":       schema{"type": "string", "enum": []string{kind}},
					"typeSchema": schema{"$ref": functionDescriptorSchemaRef(kind)},
					"initial": schema{
						"type":      "string",
						"minLength": 2,
						"maxLength": logicTypeMaxValueBytes * 2,
					},
				}
				keys := []string{"id", "name", "scope", "type", "typeSchema", "initial"}
				if scope == "entity" {
					props["owner"] = str
					keys = append(keys, "owner")
				}
				variables = append(variables, requiredObject(props, keys...))
			}
		}
	}
	condition := requiredObject(schema{"variable": str, "op": schema{"type": "string", "enum": []string{"eq", "ne", "lt", "lte", "gt", "gte"}}, "value": scalar}, "variable", "op", "value")
	rule := requiredObject(schema{"id": str, "name": str, "event": behaviorVariantsForVersion(catalog["events"].([]fields), version), "conditions": schema{"type": "array", "items": condition, "maxItems": 16}, "actions": schema{"type": "array", "items": behaviorVariantsForVersion(catalog["actions"].([]fields), version), "minItems": 1, "maxItems": 32}, "once": schema{"type": "boolean"}}, "id", "name", "event", "conditions", "actions", "once")
	if version >= 8 {
		rule["properties"].(schema)["actions"].(schema)["items"] = schema{"$ref": actionRef}
	} else if version >= 7 {
		rule["properties"].(schema)["actions"].(schema)["items"] = schema{"$ref": "#/$defs/action7"}
	}
	props := schema{"version": schema{"type": "integer", "enum": []int{version}}, "variables": schema{"type": "array", "items": schema{"anyOf": variables}, "maxItems": 128}, "rules": schema{"type": "array", "items": rule, "maxItems": 128}}
	keys := []string{"version", "variables", "rules"}
	if version >= 2 {
		props["signals"] = schema{"type": "array", "maxItems": 32, "items": requiredObject(schema{"name": schema{"type": "string", "minLength": 1, "maxLength": 80}, "type": schema{"type": "string", "enum": []string{"boolean", "number", "string"}}}, "name", "type")}
		keys = append(keys, "signals")
	}
	if version >= 3 {
		props["functions"] = schema{"type": "array", "maxItems": logicMaxFunctions, "items": functionDefinitionSchema(version)}
		keys = append(keys, "functions")
	}
	if version >= 9 {
		id := schema{"type": "string", "minLength": 1, "maxLength": 16, "pattern": "^[A-Za-z0-9_-]{1,16}$"}
		actions := schema{"type": "array", "maxItems": 32, "items": schema{"$ref": actionRef}}
		parentID := schema{"type": "string", "maxLength": 16, "pattern": "^$|^[A-Za-z0-9_-]{1,16}$"}
		state := requiredObject(schema{
			"id": id, "name": schema{"type": "string", "minLength": 1, "maxLength": 80},
			"parentId": parentID, "onEnter": actions, "onExit": actions,
		}, "id", "name", "parentId", "onEnter", "onExit")
		transition := requiredObject(schema{
			"id": id, "name": schema{"type": "string", "minLength": 1, "maxLength": 80},
			"from": id, "to": id, "priority": schema{"type": "integer", "minimum": 0, "maximum": 32767},
			"event":      behaviorVariantsForVersion(catalog["events"].([]fields), version),
			"conditions": schema{"type": "array", "items": condition, "maxItems": 16}, "actions": actions,
		}, "id", "name", "from", "to", "priority", "event", "conditions", "actions")
		machine := requiredObject(schema{
			"id": id, "name": schema{"type": "string", "minLength": 1, "maxLength": 80},
			"variable": str, "initial": id,
			"states":      schema{"type": "array", "items": state, "minItems": 2, "maxItems": 64},
			"transitions": schema{"type": "array", "items": transition, "maxItems": 128},
		}, "id", "name", "variable", "initial", "states", "transitions")
		props["stateMachines"] = schema{"type": "array", "items": machine, "maxItems": 16}
		keys = append(keys, "stateMachines")
	}
	return requiredObject(props, keys...)
}

func expressionSchema() schema { return expressionSchemaVersion(2, false) }
func expressionSchemaVersion(version int, nodesOnly bool) schema {
	str := schema{"type": "string"}
	scalar := schema{"anyOf": []schema{{"type": "boolean"}, {"type": "number", "minimum": -1e6, "maximum": 1e6}, {"type": "string", "maxLength": 160}}}
	if version >= 7 {
		scalar["anyOf"] = append(scalar["anyOf"].([]schema), schema{"type": "null"})
	}
	kind := func(value string) schema { return schema{"type": "string", "enum": []string{value}} }
	variants := []schema{
		requiredObject(schema{"kind": kind("literal"), "value": scalar}, "kind", "value"),
		requiredObject(schema{"kind": kind("variable"), "variable": str}, "kind", "variable"),
		requiredObject(schema{"kind": kind("event"), "field": schema{"type": "string", "enum": []string{"type", "source", "variable", "old", "new", "name", "payload"}}}, "kind", "field"),
	}
	if !nodesOnly {
		variants = append([]schema{scalar}, variants...)
	}
	valueRef := "#/$defs/valueExpression"
	if version >= 3 {
		valueRef = functionValueRef(version)
		variants = append(variants, requiredObject(schema{"kind": kind("parameter"), "parameter": str}, "kind", "parameter"), requiredObject(schema{"kind": kind("actor"), "actor": str}, "kind", "actor"), requiredObject(schema{"kind": kind("event"), "field": kind("actor")}, "kind", "field"))
	}
	if version >= 7 {
		variants = append(variants, requiredObject(schema{"kind": kind("event"), "field": kind("other")}, "kind", "field"))
	}
	if version >= 5 {
		ids := make([]string, 0, len(actorProperties))
		for _, property := range actorProperties {
			if actorPropertyMinimumVersions[property.ID] <= version {
				ids = append(ids, property.ID)
			}
		}
		target := schema{"anyOf": []schema{
			requiredObject(schema{"kind": kind("actor"), "actor": str}, "kind", "actor"),
			requiredObject(schema{"kind": kind("event"), "field": kind("actor")}, "kind", "field"),
			requiredObject(schema{"kind": kind("parameter"), "parameter": str}, "kind", "parameter"),
		}}
		if version >= 7 {
			ids = append(ids, "actor.exists", "actor.active")
			target = lifecycleActorSchema()
		}
		variants = append(variants, requiredObject(schema{"kind": kind("property"), "property": schema{"type": "string", "enum": ids}, "target": target}, "kind", "property", "target"))
	}
	for _, op := range expressionOperators {
		if op.ID == "overlaps" && version < 10 {
			continue
		}
		if expressionOperatorMinimumVersions[op.ID] > version {
			continue
		}
		variants = append(variants, requiredObject(schema{"kind": kind("operation"), "op": kind(op.ID), "args": schema{"type": "array", "items": schema{"$ref": valueRef}, "minItems": len(op.Inputs), "maxItems": len(op.Inputs)}}, "kind", "op", "args"))
	}
	if version >= 8 {
		for _, op := range []struct {
			id    string
			count int
		}{
			{"length", 1}, {"get", 2}, {"contains", 2}, {"hasKey", 2},
			{"sort", 1}, {"append", 2}, {"removeAt", 2}, {"put", 3}, {"delete", 2},
		} {
			variants = append(variants, requiredObject(schema{
				"kind": kind("operation"),
				"op":   kind(op.id),
				"args": schema{"type": "array", "items": schema{"$ref": valueRef}, "minItems": op.count, "maxItems": op.count},
			}, "kind", "op", "args"))
		}
	}
	// Recursive schemas describe shape; the shared validator enforces depth,
	// node count, argument types and event/variable references before applying.
	return schema{"anyOf": variants}
}
func logicTypeDescriptorAISchema() (schema, schema) {
	kind := func(value string) schema { return schema{"type": "string", "enum": []string{value}} }
	str := schema{"type": "string", "minLength": 1, "maxLength": 64, "pattern": "^[A-Za-z0-9_-]{1,64}$"}
	valueRef := schema{"$ref": "#/$defs/logicValueType"}
	variants := []schema{
		requiredObject(schema{"kind": kind("boolean")}, "kind"),
		requiredObject(schema{"kind": kind("number")}, "kind"),
		requiredObject(schema{"kind": kind("string")}, "kind"),
		requiredObject(schema{"kind": kind("actor")}, "kind"),
		requiredObject(schema{"kind": kind("array"), "items": valueRef}, "kind", "items"),
		requiredObject(schema{"kind": kind("map"), "values": valueRef}, "kind", "values"),
		requiredObject(schema{"kind": kind("record"), "fields": schema{
			"type": "array", "minItems": 1, "maxItems": logicTypeMaxFields,
			"items": requiredObject(schema{"name": str, "type": valueRef}, "name", "type"),
		}}, "kind", "fields"),
	}
	return schema{"anyOf": variants}, requiredObject(schema{
		"version": schema{"type": "integer", "enum": []int{logicTypeSchemaVersion}},
		"root":    valueRef,
	}, "version", "root")
}

func logicTypeDescriptorForRootAISchema(kind string) schema {
	root := schema{"kind": schema{"type": "string", "enum": []string{kind}}}
	keys := []string{"kind"}
	valueRef := schema{"$ref": "#/$defs/logicValueType"}
	switch kind {
	case "array":
		root["items"] = valueRef
		keys = append(keys, "items")
	case "map":
		root["values"] = valueRef
		keys = append(keys, "values")
	case "record":
		root["fields"] = schema{
			"type": "array", "minItems": 1, "maxItems": logicTypeMaxFields,
			"items": requiredObject(schema{
				"name": schema{"type": "string", "minLength": 1, "maxLength": 64, "pattern": "^[A-Za-z0-9_-]{1,64}$"},
				"type": valueRef,
			}, "name", "type"),
		}
		keys = append(keys, "fields")
	default:
		return schema{}
	}
	return requiredObject(schema{
		"version": schema{"type": "integer", "enum": []int{logicTypeSchemaVersion}},
		"root":    requiredObject(root, keys...),
	}, "version", "root")
}

func componentTypeValueAISchema(valueType LogicValueType) schema {
	switch valueType.Kind {
	case "boolean":
		return schema{"type": "boolean"}
	case "number":
		return schema{"type": "number", "minimum": -1e6, "maximum": 1e6}
	case "string":
		return schema{"type": "string", "maxLength": 160}
	case "array":
		return schema{"type": "array", "items": componentTypeValueAISchema(*valueType.Items), "maxItems": logicTypeMaxElements}
	case "map":
		return schema{"type": "object", "additionalProperties": componentTypeValueAISchema(*valueType.Values), "maxProperties": logicTypeMaxElements}
	case "record":
		properties := schema{}
		required := make([]string, len(valueType.Fields))
		for i, field := range valueType.Fields {
			properties[field.Name] = componentTypeValueAISchema(field.Type)
			required[i] = field.Name
		}
		return schema{"type": "object", "properties": properties, "required": required, "additionalProperties": false}
	default:
		return schema{"type": "null"}
	}
}

func extendComponentTypesAISchema(base schema, projectVersion int, definitions []ComponentTypeDefinition) {
	if len(definitions) == 0 {
		return
	}
	properties := schema{}
	for _, definition := range definitions {
		properties[definition.ID] = componentTypeValueAISchema(definition.TypeSchema.Root)
	}
	values := schema{"type": "object", "properties": properties, "additionalProperties": false, "maxProperties": maxCustomComponentsPerObject}
	custom := requiredObject(schema{"type": schema{"type": "string", "enum": []string{"custom"}}, "values": values}, "type", "values")
	props := base["properties"].(schema)
	edit := props["componentEdits"].(schema)
	item := edit["items"].(schema)
	components := item["properties"].(schema)["components"].(schema)
	componentItems := components["items"].(schema)
	componentItems["anyOf"] = append(componentItems["anyOf"].([]schema), custom)
	components["maxItems"] = maxAIComponentsForProject(projectVersion)
}

func extendBehaviorSchema(base schema, prefabs ...[]PrefabDefinition) schema {
	return extendBehaviorSchemaForProject(base, 12, prefabs...)
}

func extendBehaviorSchemaForProject(base schema, projectVersion int, prefabs ...[]PrefabDefinition) schema {
	str := schema{"type": "string"}
	vector := schema{"type": "array", "items": schema{"type": "number"}, "minItems": 3, "maxItems": 3}
	props := base["properties"].(schema)
	logicValueType, logicTypeDescriptor := logicTypeDescriptorAISchema()
	defs := schema{"valueExpression": expressionSchema(), "functionValue": expressionSchemaVersion(3, false), "functionNode": expressionSchemaVersion(3, true), "propertyValue": expressionSchemaVersion(5, false), "propertyNode": expressionSchemaVersion(5, true), "collectionValue": expressionSchemaVersion(8, false), "collectionNode": expressionSchemaVersion(8, true), "physicsValue": expressionSchemaVersion(10, false), "physicsNode": expressionSchemaVersion(10, true), "logicValueType": logicValueType, "logicTypeDescriptor": logicTypeDescriptor, "action3": behaviorVariantsForVersion(componentCatalog()["actions"].([]fields), 3), "action4": behaviorVariantsForVersion(componentCatalog()["actions"].([]fields), 4), "action5": behaviorVariantsForVersion(componentCatalog()["actions"].([]fields), 5), "action6": behaviorVariantsForVersion(componentCatalog()["actions"].([]fields), 6), "action14": behaviorVariantsForVersion(componentCatalog()["actions"].([]fields), 14), "action15": behaviorVariantsForVersion(componentCatalog()["actions"].([]fields), 15), "action16": behaviorVariantsForVersion(componentCatalog()["actions"].([]fields), 16), "action17": behaviorVariantsForVersion(componentCatalog()["actions"].([]fields), 17), "action18": behaviorVariantsForVersion(componentCatalog()["actions"].([]fields), 18)}
	for _, kind := range []string{"array", "map", "record"} {
		name := "logic" + strings.ToUpper(kind[:1]) + kind[1:] + "TypeDescriptor"
		defs[name] = logicTypeDescriptorForRootAISchema(kind)
	}
	base["$defs"] = defs
	addLifecycleAISchema(base, prefabs)
	functionVersion := 7
	if projectVersion >= 13 {
		functionVersion = 8
	}
	props["projectFunctions"] = schema{"type": "array", "maxItems": logicMaxFunctions, "items": functionDefinitionSchema(functionVersion)}
	props["logic"] = schema{"anyOf": []schema{behaviorSchema(1), behaviorSchema(2), behaviorSchema(3), behaviorSchema(4), behaviorSchema(5), behaviorSchema(6), behaviorSchema(7), behaviorSchema(8), behaviorSchema(9), behaviorSchema(10), behaviorSchema(11), behaviorSchema(12), behaviorSchema(13), behaviorSchema(14), behaviorSchema(15), behaviorSchema(16), behaviorSchema(17), behaviorSchema(18), {"type": "null"}}}
	componentDefinitions := componentCatalog()["components"].([]fields)
	if projectVersion < gameComponentTypesVersion {
		filtered := make([]fields, 0, len(componentDefinitions))
		for _, definition := range componentDefinitions {
			if definition["id"] != "gameplay" {
				filtered = append(filtered, definition)
			}
		}
		componentDefinitions = filtered
	}
	if projectVersion < gameProjectAuthoredLightsVersion {
		filtered := make([]fields, 0, len(componentDefinitions))
		for _, definition := range componentDefinitions {
			if definition["id"] != "light" {
				filtered = append(filtered, definition)
			}
		}
		componentDefinitions = filtered
	} else {
		componentDefinitions = append(componentDefinitions, authoredLightComponentCatalog())
	}
	if projectVersion < gameProjectAnimationEventsVersion || projectVersion < gameProjectUpperBodyLayersVersion || projectVersion < gameProjectRootMotionVersion {
		for i, definition := range componentDefinitions {
			if definition["id"] != "animation" {
				continue
			}
			filteredDefinition := fields{}
			for key, value := range definition {
				filteredDefinition[key] = value
			}
			animationFields := definition["fields"].([]fields)
			filteredFields := make([]fields, 0, len(animationFields))
			for _, field := range animationFields {
				if field["key"] == "events" && projectVersion >= gameProjectAnimationEventsVersion || field["key"] == "upperBodyRoot" && projectVersion >= gameProjectUpperBodyLayersVersion || field["key"] == "rootMotionNode" && projectVersion >= gameProjectRootMotionVersion {
					filteredFields = append(filteredFields, field)
				} else if field["key"] != "events" && field["key"] != "upperBodyRoot" && field["key"] != "rootMotionNode" {
					filteredFields = append(filteredFields, field)
				}
			}
			filteredDefinition["fields"] = filteredFields
			componentDefinitions[i] = filteredDefinition
		}
	}
	props["componentEdits"] = schema{"type": "array", "maxItems": 256, "items": requiredObject(schema{"id": str, "components": schema{"type": "array", "items": behaviorVariants(componentDefinitions), "maxItems": maxAIComponentsForProject(projectVersion)}}, "id", "components")}
	props["transformEdits"] = schema{"type": "array", "maxItems": 256, "items": requiredObject(schema{"id": str, "rotation": vector, "scale3": vector, "parentId": str}, "id", "rotation", "scale3", "parentId")}
	base["required"] = append(base["required"].([]string), "logic", "componentEdits", "transformEdits", "projectFunctions")
	return base
}
