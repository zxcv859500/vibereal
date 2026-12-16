package studioapp

import (
	"encoding/json"
	"slices"
)

// Actor values are declarative references, never serialized runtime identities.
// Context/type/capability validation remains authoritative after generation.
func lifecycleActorSchema() schema {
	str := schema{"type": "string"}
	kind := func(name string) schema { return schema{"type": "string", "enum": []string{name}} }
	return schema{"anyOf": []schema{
		{"type": "null"},
		requiredObject(schema{"kind": kind("literal"), "value": schema{"type": "null"}}, "kind", "value"),
		requiredObject(schema{"kind": kind("actor"), "actor": str}, "kind", "actor"),
		requiredObject(schema{"kind": kind("variable"), "variable": str}, "kind", "variable"),
		requiredObject(schema{"kind": kind("parameter"), "parameter": str}, "kind", "parameter"),
		requiredObject(schema{"kind": kind("event"), "field": schema{"type": "string", "enum": []string{"actor", "other", "old", "new"}}}, "kind", "field"),
	}}
}

// Optional authoring fields are represented by closed variants. Every object
// variant lists all of its properties as required, matching the existing
// provider's strict schema contract without inventing null-valued omissions.
func closedOptionalVariants(required schema, optional schema, order []string) []schema {
	variants := make([]schema, 0, 1<<len(order))
	for mask := 0; mask < 1<<len(order); mask++ {
		props := schema{}
		for key, value := range required {
			props[key] = value
		}
		for index, key := range order {
			if mask&(1<<index) != 0 {
				props[key] = optional[key]
			}
		}
		keys := make([]string, 0, len(props))
		// Property order does not affect JSON meaning. Stable required ordering
		// keeps snapshots and provider requests reproducible.
		for key := range props {
			keys = append(keys, key)
		}
		slices.Sort(keys)
		variants = append(variants, requiredObject(props, keys...))
	}
	return variants
}

func addLifecycleAISchema(base schema, libraries [][]PrefabDefinition) {
	defs := base["$defs"].(schema)
	defs["lifecycleValue"] = expressionSchemaVersion(7, false)
	defs["lifecycleNode"] = expressionSchemaVersion(7, true)
	var prefabs []PrefabDefinition
	if len(libraries) > 0 {
		prefabs = libraries[0]
	}
	ids, signatures, seen := []string{}, []schema{}, map[string]bool{}
	str := schema{"type": "string"}
	portal := schema{"anyOf": closedOptionalVariants(schema{"levelId": str}, schema{"actorId": str}, []string{"actorId"})}
	for _, prefab := range prefabs {
		count := len(prefab.Inputs.Actors) + len(prefab.Inputs.Variables) + len(prefab.Inputs.Signals) + len(prefab.Inputs.Portals)
		if count > 32 {
			continue
		} // Valid static-only definitions remain preserved.
		ids = append(ids, prefab.ID)
		actors, variables, signals, portals := schema{}, schema{}, schema{}, schema{}
		for _, input := range prefab.Inputs.Actors {
			actors[input.ID] = lifecycleActorSchema()
		}
		for _, input := range prefab.Inputs.Variables {
			variables[input.ID] = str
		}
		for _, input := range prefab.Inputs.Signals {
			signals[input.ID] = str
		}
		for _, input := range prefab.Inputs.Portals {
			portals[input.ID] = portal
		}
		closedMap := func(props schema) schema {
			keys := make([]string, 0, len(props))
			for key := range props {
				keys = append(keys, key)
			}
			slices.Sort(keys)
			return requiredObject(props, keys...)
		}
		bindings := requiredObject(schema{"actors": closedMap(actors), "variables": closedMap(variables), "signals": closedMap(signals), "portals": closedMap(portals)}, "actors", "variables", "signals", "portals")
		encoded, _ := json.Marshal(bindings)
		if !seen[string(encoded)] {
			signatures = append(signatures, bindings)
			seen[string(encoded)] = true
		}
	}
	addSpawn := func(actions []schema) []schema {
		if len(ids) == 0 {
			return actions
		}
		// Binding shape is shared across IDs to avoid multiplying the schema by
		// every prefab and optional-field combination. Project validation binds
		// the chosen ID to its exact signature, types and required capabilities.
		if defs["spawnBindings"] == nil {
			defs["spawnBindings"] = schema{"anyOf": signatures}
			number := functionFieldSchema(fields{"type": "number"}, 7)
			vector := schema{"type": "array", "minItems": 3, "maxItems": 3, "items": number}
			defs["spawnTransform"] = schema{"anyOf": closedOptionalVariants(schema{}, schema{"position": vector, "rotation": vector, "scale": number, "scale3": vector}, []string{"position", "rotation", "scale", "scale3"})}
		}
		optional := schema{"parent": lifecycleActorSchema(), "active": functionFieldSchema(fields{"type": "boolean"}, 7), "transform": schema{"$ref": "#/$defs/spawnTransform"}, "result": str}
		required := schema{"type": schema{"type": "string", "enum": []string{"spawn"}}, "prefabId": schema{"type": "string", "enum": ids}, "bindings": schema{"$ref": "#/$defs/spawnBindings"}}
		return append(actions, closedOptionalVariants(required, optional, []string{"parent", "active", "transform", "result"})...)
	}
	actionsForVersion := func(version int) []schema {
		actions := behaviorVariantsForVersion(componentCatalog()["actions"].([]fields), version)["anyOf"].([]schema)
		for _, action := range actions {
			props, ok := action["properties"].(schema)
			if !ok {
				continue
			}
			types, _ := props["type"].(schema)["enum"].([]any)
			if len(types) == 1 && (types[0] == "destroy" || types[0] == "active") {
				// Only legacy target-bearing actions accept raw ID strings.
				props["target"] = lifecycleActorSchema()
				if types[0] == "active" {
					// A literal empty target is invalid for active. Dynamic actor
					// references still require a liveness check while playing.
					variants := props["target"].(schema)["anyOf"].([]schema)
					props["target"] = schema{"anyOf": variants[2:]}
				}
			}
		}
		return addSpawn(actions)
	}
	defs["action7"] = schema{"anyOf": actionsForVersion(7)}
	actions8 := actionsForVersion(8)
	loop := requiredObject(schema{
		"type":          schema{"type": "string", "enum": []any{"forEach"}},
		"variable":      schema{"type": "string"},
		"itemVariable":  schema{"type": "string"},
		"indexVariable": schema{"type": "string"},
		"actions":       schema{"type": "array", "minItems": 1, "maxItems": 32, "items": schema{"$ref": "#/$defs/action8"}},
	}, "type", "variable", "itemVariable", "indexVariable", "actions")
	optional := schema{"keyVariable": schema{"type": "string"}}
	actions8 = append(actions8, closedOptionalVariants(loop["properties"].(schema), optional, []string{"keyVariable"})...)
	defs["action8"] = schema{"anyOf": actions8}
	actions10 := actionsForVersion(10)
	loop10 := requiredObject(schema{
		"type":          schema{"type": "string", "enum": []any{"forEach"}},
		"variable":      schema{"type": "string"},
		"itemVariable":  schema{"type": "string"},
		"indexVariable": schema{"type": "string"},
		"actions":       schema{"type": "array", "minItems": 1, "maxItems": 32, "items": schema{"$ref": "#/$defs/action10"}},
	}, "type", "variable", "itemVariable", "indexVariable", "actions")
	actions10 = append(actions10, closedOptionalVariants(loop10["properties"].(schema), optional, []string{"keyVariable"})...)
	defs["action10"] = schema{"anyOf": actions10}
	actions11 := actionsForVersion(11)
	loop11 := requiredObject(schema{
		"type":          schema{"type": "string", "enum": []any{"forEach"}},
		"variable":      schema{"type": "string"},
		"itemVariable":  schema{"type": "string"},
		"indexVariable": schema{"type": "string"},
		"actions":       schema{"type": "array", "minItems": 1, "maxItems": 32, "items": schema{"$ref": "#/$defs/action11"}},
	}, "type", "variable", "itemVariable", "indexVariable", "actions")
	actions11 = append(actions11, closedOptionalVariants(loop11["properties"].(schema), optional, []string{"keyVariable"})...)
	defs["action11"] = schema{"anyOf": actions11}
	actions12 := actionsForVersion(12)
	loop12 := requiredObject(schema{
		"type":          schema{"type": "string", "enum": []any{"forEach"}},
		"variable":      schema{"type": "string"},
		"itemVariable":  schema{"type": "string"},
		"indexVariable": schema{"type": "string"},
		"actions":       schema{"type": "array", "minItems": 1, "maxItems": 32, "items": schema{"$ref": "#/$defs/action12"}},
	}, "type", "variable", "itemVariable", "indexVariable", "actions")
	actions12 = append(actions12, closedOptionalVariants(loop12["properties"].(schema), optional, []string{"keyVariable"})...)
	defs["action12"] = schema{"anyOf": actions12}
	actions13 := actionsForVersion(13)
	loop13 := requiredObject(schema{
		"type":          schema{"type": "string", "enum": []any{"forEach"}},
		"variable":      schema{"type": "string"},
		"itemVariable":  schema{"type": "string"},
		"indexVariable": schema{"type": "string"},
		"actions":       schema{"type": "array", "minItems": 1, "maxItems": 32, "items": schema{"$ref": "#/$defs/action13"}},
	}, "type", "variable", "itemVariable", "indexVariable", "actions")
	actions13 = append(actions13, closedOptionalVariants(loop13["properties"].(schema), optional, []string{"keyVariable"})...)
	defs["action13"] = schema{"anyOf": actions13}
	actions14 := actionsForVersion(14)
	loop14 := requiredObject(schema{
		"type":          schema{"type": "string", "enum": []any{"forEach"}},
		"variable":      schema{"type": "string"},
		"itemVariable":  schema{"type": "string"},
		"indexVariable": schema{"type": "string"},
		"actions":       schema{"type": "array", "minItems": 1, "maxItems": 32, "items": schema{"$ref": "#/$defs/action14"}},
	}, "type", "variable", "itemVariable", "indexVariable", "actions")
	actions14 = append(actions14, closedOptionalVariants(loop14["properties"].(schema), optional, []string{"keyVariable"})...)
	defs["action14"] = schema{"anyOf": actions14}
	actions15 := actionsForVersion(15)
	loop15 := requiredObject(schema{
		"type":          schema{"type": "string", "enum": []any{"forEach"}},
		"variable":      schema{"type": "string"},
		"itemVariable":  schema{"type": "string"},
		"indexVariable": schema{"type": "string"},
		"actions":       schema{"type": "array", "minItems": 1, "maxItems": 32, "items": schema{"$ref": "#/$defs/action15"}},
	}, "type", "variable", "itemVariable", "indexVariable", "actions")
	actions15 = append(actions15, closedOptionalVariants(loop15["properties"].(schema), optional, []string{"keyVariable"})...)
	defs["action15"] = schema{"anyOf": actions15}
	actions16 := actionsForVersion(16)
	loop16 := requiredObject(schema{
		"type":          schema{"type": "string", "enum": []any{"forEach"}},
		"variable":      schema{"type": "string"},
		"itemVariable":  schema{"type": "string"},
		"indexVariable": schema{"type": "string"},
		"actions":       schema{"type": "array", "minItems": 1, "maxItems": 32, "items": schema{"$ref": "#/$defs/action16"}},
	}, "type", "variable", "itemVariable", "indexVariable", "actions")
	actions16 = append(actions16, closedOptionalVariants(loop16["properties"].(schema), optional, []string{"keyVariable"})...)
	defs["action16"] = schema{"anyOf": actions16}
	actions17 := actionsForVersion(17)
	loop17 := requiredObject(schema{
		"type":          schema{"type": "string", "enum": []any{"forEach"}},
		"variable":      schema{"type": "string"},
		"itemVariable":  schema{"type": "string"},
		"indexVariable": schema{"type": "string"},
		"actions":       schema{"type": "array", "minItems": 1, "maxItems": 32, "items": schema{"$ref": "#/$defs/action17"}},
	}, "type", "variable", "itemVariable", "indexVariable", "actions")
	actions17 = append(actions17, closedOptionalVariants(loop17["properties"].(schema), optional, []string{"keyVariable"})...)
	defs["action17"] = schema{"anyOf": actions17}
	actions18 := actionsForVersion(18)
	loop18 := requiredObject(schema{
		"type":          schema{"type": "string", "enum": []any{"forEach"}},
		"variable":      schema{"type": "string"},
		"itemVariable":  schema{"type": "string"},
		"indexVariable": schema{"type": "string"},
		"actions":       schema{"type": "array", "minItems": 1, "maxItems": 32, "items": schema{"$ref": "#/$defs/action18"}},
	}, "type", "variable", "itemVariable", "indexVariable", "actions")
	actions18 = append(actions18, closedOptionalVariants(loop18["properties"].(schema), optional, []string{"keyVariable"})...)
	defs["action18"] = schema{"anyOf": actions18}
}

// An intentional edit may require a newer format. Loading a file with an
// understated version still uses the separate strict project reader.
func candidateAuthoringContext(scene Scene, library []LogicFunction, current *AuthoringContext) *AuthoringContext {
	next := AuthoringContext{ProjectVersion: scene.Version, Prefabs: []PrefabDefinition{}}
	if current != nil {
		next = *current
		next.ProjectVersion = max(next.ProjectVersion, scene.Version)
	}
	if len(library) > 0 {
		next.ProjectVersion = max(next.ProjectVersion, 8)
	}
	if functionsUseProperties(library) {
		next.ProjectVersion = max(next.ProjectVersion, 9)
	}
	if functionsUseTimeline(library) {
		next.ProjectVersion = max(next.ProjectVersion, 10)
	}
	if functionsUseLifecycle(library) {
		next.ProjectVersion = max(next.ProjectVersion, 12)
	}
	if scene.Logic != nil && scene.Logic.Version >= 8 {
		next.ProjectVersion = max(next.ProjectVersion, 13)
	}
	if scene.Logic != nil && scene.Logic.Version >= 18 {
		next.ProjectVersion = max(next.ProjectVersion, gameProjectNavigationVersion)
	}
	return &next
}

func lifecycleAIContext(authoring *AuthoringContext, project *GameProject) fields {
	result := fields{"prefabs": []fields{}}
	if authoring != nil {
		result["projectVersion"] = authoring.ProjectVersion
		if authoring.ProjectVersion >= gameComponentTypesVersion {
			result["componentTypes"] = authoring.ComponentTypes
		}
		signatures := []fields{}
		for _, prefab := range authoring.Prefabs {
			count := len(prefab.Inputs.Actors) + len(prefab.Inputs.Variables) + len(prefab.Inputs.Signals) + len(prefab.Inputs.Portals)
			signatures = append(signatures, fields{"id": prefab.ID, "name": prefab.Name, "inputs": prefab.Inputs, "nodeCount": len(prefab.Objects), "spawnable": count <= 32})
		}
		result["prefabs"] = signatures
	}
	if project != nil {
		levels := []fields{}
		for _, level := range project.Levels {
			view, err := project.view(level.ID)
			if err != nil {
				continue
			}
			gates := []fields{}
			for _, object := range view.Objects {
				if object.hasRole("exit") {
					gates = append(gates, fields{"id": object.ID, "name": object.Name})
				}
			}
			levels = append(levels, fields{"id": level.ID, "name": view.Name, "gates": gates})
		}
		result["levels"] = levels
		result["currentLevelId"] = project.ActiveLevelID
	}
	return result
}

const lifecycleAIInstructions = `
다음 규칙은 새 공개 행동 7에 적용됩니다. 이전 행동 1~6의 의미와 관련 없는 원본은 보존하세요. 프로젝트/장면12가 필요한 새 기능은 실제 사용할 때만 추가합니다.
생성은 {type:spawn,prefabId,bindings:{actors:{},variables:{},signals:{},portals:{}},parent?,active?,transform?,result?}입니다. 제작 문맥의 실제 프리팹 ID와 입력 서명만 사용하세요. 네 맵은 빈 경우에도 필수이고 선택 원본 입력과 정확히 대응합니다. 다른 원본의 연결 형식을 섞지 마세요. 생성 입력은 네 종류 합계32개까지입니다.
actor 연결은 {kind:actor,actor:ID}, 변수/인자/이벤트 actor 수식 또는 요구기능이 없을 때 null입니다. variables 연결은 같은 타입/선택지의 지속 변수 참조이며 local은 금지합니다. signals는 같은 none/scalar 채널, portals는 실제 다른 레벨과 도착 관문을 사용합니다. 내부 nodes/prototypeId/programId/spawnProgram 또는 session/generation 참조 객체를 만들지 마세요.
parent 생략/null은 부모 없음, active 생략은 true, transform 생략은 원본 identity(원점/회전0/배율1)입니다. 캡처 당시 세계 배치는 생성 기본값이 아닙니다. transform은 position/rotation/scale/scale3 중 필요한 루트 속성만 숫자 수식으로 지정합니다. result는 actor 변수/지역값이고 생략은 버리기입니다.
destroy는 target actor 수식(null·죽은 참조는 무변경), active는 살아 있는 target과 enabled 불리언 수식입니다. actor 변수와 지역값의 작성 initial은 반드시 null이며 actor 반환값을 지원합니다. actor eq/ne와 안전 property actor.exists/actor.active, 접촉·감지의 event.other가 행동7입니다. 일반 속성에 null을 전달하지 마세요. 인자와 외부 입력의 requires 정적 규칙은 유지합니다.
프로젝트 공용 함수는 actor 입력만 가진 프리팹을 자기 인자·지역값·null로 생성할 수 있고 parent/active/transform/result도 자기 문맥만 사용합니다. 지속 변수·신호·포탈 입력을 요구하는 원본은 공용 함수에서 생성하지 않습니다. 상태나 이벤트를 직접 캡처하지 마세요. 신호는 scalar만 지원하며 actor 값을 신호로 보내지 않습니다.
동시 객체256, 계층32, 변수/규칙 합계각128, 레벨/비공개 함수·선언신호각32, 틱2048 한도를 지키세요. 편집한 원본과 실행 중 참조/상태는 분리합니다. 일반 세이브게임·실제 GPU·새 배포 검증을 완료했다고 설명하지 마세요.
`
