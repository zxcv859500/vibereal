package studioapp

// This catalog is sent unchanged to both native form editors and the AI prompt.
// Runtime validation remains authoritative; unavailable references never become free-form code.
func componentCatalog() fields {
	choice := func(values ...string) []fields {
		out := []fields{}
		for i := 0; i < len(values); i += 2 {
			out = append(out, fields{"value": values[i], "label": values[i+1]})
		}
		return out
	}
	field := func(key, label, kind string, value any, extra fields) fields {
		f := fields{"key": key, "label": label, "type": kind}
		if value != nil {
			f["default"] = value
		}
		for k, v := range extra {
			f[k] = v
		}
		return f
	}
	item := func(id, label string, f ...fields) fields {
		if f == nil {
			f = []fields{}
		}
		return fields{"id": id, "label": label, "fields": f}
	}
	shape := func(extended, staticMesh bool) fields {
		options := choice("box", "상자", "sphere", "구")
		if extended {
			options = append(options, choice("model", "가져온 모델")...)
			for _, profile := range actorProfiles {
				if profile.Shape != "" {
					options = append(options, choice(profile.Shape, profile.Label)...)
				}
			}
		} else {
			options = append(options, choice("capsule", "캡슐")...)
		}
		if staticMesh {
			options = append(options, choice("cylinder", "원통")...)
			options = append(options, choice("mesh", "정적·키네마틱 메시")...)
		}
		return field("shape", "모양", "enum", "box", fields{"options": options})
	}
	size := func(value Vector3) fields {
		return field("size", "전체 크기 XYZ", "vector", value, fields{"min": .05, "max": 20})
	}
	offset := func(value Vector3) fields {
		return field("offset", "중심 XYZ", "vector", value, fields{"min": -20, "max": 20})
	}
	actor := func(key, label string) fields {
		extra := fields{}
		if key == "target" {
			extra["expression"] = true
		}
		return field(key, label, "actor", nil, extra)
	}
	variable := func() fields { return field("variable", "변수", "variable", nil, nil) }
	value := func() fields { return field("value", "값", "value", nil, fields{"expression": true}) }
	name := func() fields { return field("name", "신호 이름", "string", "신호", fields{"maxLength": 80}) }
	text := func() fields {
		return field("text", "안내 문구", "string", "완료했습니다.", fields{"maxLength": 240, "expression": true})
	}
	seconds := func() fields {
		return field("seconds", "시간(초)", "number", 1, fields{"min": 0, "max": logicMaxWaitSeconds, "expression": true})
	}
	taskName := func() fields { return field("name", "작업 이름", "string", "작업", fields{"maxLength": 80}) }
	easing := func() fields {
		return field("easing", "보간 방식", "enum", "linear", fields{"options": choice("linear", "일정하게", "easeIn", "점점 빠르게", "easeOut", "점점 느리게", "easeInOut", "천천히 시작·끝")})
	}
	return fields{
		"version":       18,
		"actorProfiles": actorProfiles,
		"modePresets":   builtinModePresetCatalog(),
		"expressions":   expressionCatalog(),
		"components": []fields{
			item("render", "표시", shape(true, false)),
			item("collider", "충돌체", field("kind", "동작", "enum", "static", fields{"options": choice("static", "정적", "dynamic", "동적", "kinematic", "키네마틱")}), shape(false, true), field("mass", "질량", "number", 1, fields{"min": .1, "max": 100}), field("friction", "마찰", "number", .5, fields{"min": 0, "max": 1}), field("bounce", "반발", "number", 0, fields{"min": 0, "max": 1}), size(Vector3{1, 1, 1}), offset(Vector3{0, .5, 0}), field("parts", "추가 형상 JSON 배열 · 최대 7개", "lines", []fields{}, fields{"multiline": true, "maxLength": 12000, "jsonArray": true}), field("collisionGroup", "충돌 그룹 비트 마스크", "number", 1, fields{"min": -2147483648, "max": 2147483647, "integer": true}), field("collisionMask", "접촉 허용 그룹 비트 마스크", "number", -1, fields{"min": -2147483648, "max": 2147483647, "integer": true})),
			item("trigger", "감지 영역", shape(false, false), size(Vector3{2, 2, 2}), offset(Vector3{0, 1, 0})),
			item("controller", "플레이어 조작", field("speed", "이동 속도", "number", 4, fields{"min": 1, "max": 15}), field("jump", "점프 속도", "number", 7.35, fields{"min": 0, "max": 20})),
			item("gameplay", "게임 역할", field("role", "역할", "enum", "collectible", fields{"options": choice("collectible", "수집 대상", "hazard", "위험 요소", "exit", "출구")})),
			item("animation", "스켈레탈 애니메이션 상태", field("idleClip", "대기 클립 이름", "string", "Idle", fields{"maxLength": 80}), field("moveClip", "이동 클립 이름", "string", "Walk", fields{"maxLength": 80}), field("attackClip", "공격 클립 이름", "string", "Attack", fields{"maxLength": 80}), field("fadeSeconds", "클립 전환 시간(초)", "number", .2, fields{"min": 0, "max": 2}), field("events", "공격 이벤트 마커 JSON 배열 · 초와 신호", "lines", []fields{}, fields{"multiline": true, "maxLength": 12000, "jsonArray": true}), fields{"key": "upperBodyRoot", "label": "상체 루트 본 이름 · 선택", "type": "string", "default": "", "maxLength": 80, "optional": true, "minimumVersion": gameProjectUpperBodyLayersVersion}, fields{"key": "rootMotionNode", "label": "루트 모션 본 이름 · 선택", "type": "string", "default": "", "maxLength": 80, "optional": true, "minimumVersion": gameProjectRootMotionVersion}),
			fields{"id": "hinge", "label": "경첩 관절", "fields": []fields{
				field("connectedTo", "연결 액터", "string", "", fields{"maxLength": 64}),
				field("anchor", "이 액터의 고정점 XYZ", "vector", Vector3{}, fields{"min": -20, "max": 20}),
				field("connectedAnchor", "연결 액터의 고정점 XYZ", "vector", Vector3{}, fields{"min": -20, "max": 20}),
				field("axis", "이 액터의 회전 축 XYZ", "vector", Vector3{0, 1, 0}, fields{"min": -1, "max": 1}),
				field("connectedAxis", "연결 액터의 회전 축 XYZ", "vector", Vector3{0, 1, 0}, fields{"min": -1, "max": 1}),
				field("lowerLimit", "최소 회전 각도", "number", -90, fields{"min": -180, "max": 180}),
				field("upperLimit", "최대 회전 각도", "number", 90, fields{"min": -180, "max": 180}),
				field("maxForce", "관절 최대 힘", "number", 10000, fields{"min": 1, "max": 1000000}),
				field("collideConnected", "연결된 강체끼리 충돌", "boolean", false, nil),
			}},
		},
		"events": []fields{
			item("start", "레벨 시작"), introducedEvent(14, item("update", "물리 업데이트 · 매 고정 틱")), item("enter", "영역 진입", actor("source", "감지 액터")), item("exit", "영역 이탈", actor("source", "감지 액터")), item("interact", "상호작용 E", actor("source", "감지 액터")), item("contactBegin", "접촉 시작", actor("source", "충돌 액터")), item("contactEnd", "접촉 종료", actor("source", "충돌 액터")), item("timer", "타이머", field("seconds", "반복 간격(초)", "number", 1, fields{"min": .05, "max": 600})), item("change", "변수 변경", variable()), item("signal", "신호 받기", name()),
		},
		"actions": []fields{
			item("set", "변수 설정", variable(), value()), item("add", "변수 더하기", variable(), value()), item("toggle", "불리언 반전", variable()), item("visible", "표시 전환", actor("target", "대상 액터"), field("enabled", "표시", "boolean", true, fields{"expression": true})), item("collision", "충돌 전환", actor("target", "대상 액터"), field("enabled", "충돌", "boolean", true, fields{"expression": true})), item("move", "위치 설정", actor("target", "대상 액터"), field("value", "로컬 XYZ", "vector", Vector3{}, fields{"min": -64, "max": 64, "expression": true})), item("rotate", "회전 설정", actor("target", "대상 액터"), field("value", "회전 XYZ(도)", "vector", Vector3{}, fields{"min": -360, "max": 360, "expression": true})), item("emit", "신호 보내기", name(), field("payload", "전달 값", "value", nil, fields{"optional": true, "expression": true})), item("message", "안내 표시", text()), item("win", "승리", text()), item("lose", "실패", text()), item("portal", "레벨 이동", field("levelId", "목적지 레벨", "level", nil, nil), field("actorId", "도착 관문 ID(생략: 시작점)", "string", nil, fields{"optional": true, "maxLength": 64})),
			item("call", "함수 실행", field("function", "함수", "function", nil, nil), field("arguments", "인자", "arguments", nil, nil), field("result", "결과 저장 변수", "variable", nil, fields{"optional": true})),
			item("if", "조건 분기", field("condition", "조건", "boolean", true, fields{"expression": true}), field("then", "참 갈래", "actions", nil, nil), field("else", "거짓 갈래", "actions", nil, nil)),
			fields{"id": "return", "label": "결과 반환", "functionOnly": true, "fields": []fields{field("value", "반환값", "value", nil, fields{"optional": true, "expression": true})}},
			item("wait", "기다리기", seconds()),
			item("startTask", "작업 시작", taskName(), actor("target", "작업 소유 액터"), field("function", "결과 없는 함수", "function", nil, nil), field("arguments", "인자", "arguments", nil, nil)),
			item("cancelTask", "작업 취소", taskName(), actor("target", "작업 소유 액터")),
			item("tweenMove", "위치 보간", actor("target", "보간 대상 액터"), field("value", "목표 로컬 XYZ", "vector", Vector3{}, fields{"min": -64, "max": 64, "expression": true}), seconds(), easing()),
			item("tweenRotate", "회전 보간", actor("target", "보간 대상 액터"), field("value", "목표 로컬 회전 XYZ(도)", "vector", Vector3{}, fields{"min": -360, "max": 360, "expression": true}), seconds(), easing()),
			introducedAction(11, item("impulse", "동적 강체에 충격량 적용",
				field("target", "조작 컴포넌트가 없는 동적 강체", "actor", nil, fields{"expression": true, "requiresCollision": true}),
				field("value", "월드 충격량 XYZ (kg·m/s)", "vector", Vector3{}, fields{"min": -100, "max": 100, "expression": true}))),
			introducedAction(12, item("setVelocity", "동적 강체의 월드 선속도 설정",
				field("target", "조작 컴포넌트가 없는 동적 강체", "actor", nil, fields{"expression": true, "requiresCollision": true}),
				field("value", "월드 선속도 XYZ (m/s)", "vector", Vector3{}, fields{"min": -100, "max": 100, "expression": true}))),
			introducedAction(13, item("setAngularVelocity", "동적 강체의 월드 각속도 설정",
				field("target", "조작 컴포넌트가 없는 동적 강체", "actor", nil, fields{"expression": true, "requiresCollision": true}),
				field("value", "월드 각속도 XYZ (도/초)", "vector", Vector3{}, fields{"min": -720, "max": 720, "expression": true}))),
			introducedAction(14, item("applyForce", "동적 강체에 지속 힘 적용",
				field("target", "조작 컴포넌트가 없는 동적 강체", "actor", nil, fields{"expression": true, "requiresCollision": true}),
				field("value", "월드 힘 XYZ (N)", "vector", Vector3{}, fields{"min": -100, "max": 100, "expression": true}))),
			introducedAction(15, item("respawn", "액터를 생성 위치로 되돌리기", actor("target", "되돌릴 액터"))),
			introducedAction(16, item("setRespawnPoint", "액터 리스폰 지점 설정", actor("target", "리스폰 지점을 설정할 액터"))),
			introducedAction(17, item("playAudio", "프로젝트 WAV 재생", field("audioAssetId", "프로젝트 WAV", "audioAsset", nil, nil), field("loop", "반복 재생", "boolean", false, fields{"optional": true}), field("bus", "플레이어 믹서 버스", "enum", "effects", fields{"optional": true, "options": choice("effects", "효과음", "music", "음악")}))),
			introducedAction(17, item("stopAudio", "모든 음원 정지")),
			introducedAction(18, item("navigate", "경로를 찾아 이동",
				field("target", "controller 또는 동적 collider 액터", "actor", nil, fields{"expression": true, "requiresCollision": true}),
				field("value", "목적지 월드 XYZ", "vector", Vector3{}, fields{"min": -64, "max": 64, "expression": true}))),
			introducedAction(7, item("spawn", "프리팹 생성",
				field("prefabId", "생성할 프리팹", "prefab", nil, nil),
				field("bindings", "외부 입력 연결", "spawnBindings", nil, nil),
				field("parent", "부모 액터 · 없음 가능", "actor", nil, fields{"optional": true, "expression": true, "nullable": true}),
				field("active", "활성", "boolean", true, fields{"optional": true, "expression": true}),
				field("transform", "루트 배치 · 생략하면 기본 변환(원점·배율 1)", "spawnTransform", nil, fields{"optional": true}),
				field("result", "결과 저장 액터 변수", "variable", nil, fields{"optional": true, "valueType": "actor"}))),
			introducedAction(7, item("destroy", "대상 삭제", field("target", "삭제할 액터 · 없음은 무변경", "actor", nil, fields{"expression": true, "nullable": true}))),
			introducedAction(7, item("active", "대상 활성 설정", actor("target", "대상 액터"), field("enabled", "활성", "boolean", true, fields{"expression": true}))),
			introducedAction(8, item("forEach", "배열·맵 순회")),
		},
		"variableTypes":  choice("boolean", "참/거짓", "number", "숫자", "string", "문자열·상태", "actor", "액터 참조 · 없음 가능", "array", "배열", "map", "맵", "record", "레코드"),
		"signalTypes":    choice("boolean", "참/거짓", "number", "숫자", "string", "문자열"),
		"parameterTypes": choice("boolean", "참/거짓", "number", "숫자", "string", "문자열", "actor", "액터", "array", "배열", "map", "맵", "record", "레코드"),
		"returnTypes":    choice("void", "결과 없음", "boolean", "참/거짓", "number", "숫자", "string", "문자열", "actor", "액터 참조 · 없음 가능", "array", "배열", "map", "맵", "record", "레코드"),
		"variableScopes": choice("game", "게임 전체", "level", "현재 레벨", "entity", "엔티티"),
		"operators":      choice("eq", "같음", "ne", "다름", "lt", "미만", "lte", "이하", "gt", "초과", "gte", "이상"),
		"limits":         fields{"retainedTasks": logicMaxTasks, "tweens": logicMaxTweens, "waitMaxSeconds": logicMaxWaitSeconds, "projectFunctions": logicMaxFunctions, "projectFunctionsBytes": maxProjectFunctionsBytes, "functions": logicMaxFunctions, "parameters": logicMaxParameters, "locals": logicMaxLocals, "actionNodes": logicMaxActionNodes, "blockDepth": logicMaxBlockDepth, "callDepth": logicMaxCallDepth, "signals": 32, "variables": 128, "rules": 128, "conditions": 16, "actions": 32, "operationsPerTick": 2048, "numberMin": -1e6, "numberMax": 1e6, "stringMax": 160, "options": 32},
	}
}

// browserComponentCatalog exposes only the built-in components supported by
// the browser editor. Project-only gameplay and custom components remain
// available to the desktop authoring tools.
func browserComponentCatalog() []fields {
	supported := map[string]bool{"render": true, "collider": true, "trigger": true, "controller": true, "animation": true, "hinge": true}
	components, _ := componentCatalog()["components"].([]fields)
	result := make([]fields, 0, len(supported))
	for _, component := range components {
		if id, _ := component["id"].(string); supported[id] {
			result = append(result, component)
		}
	}
	result = append(result, authoredLightComponentCatalog())
	return result
}

func authoredLightComponentCatalog() fields {
	choice := func(values ...string) []fields {
		out := make([]fields, 0, len(values)/2)
		for i := 0; i < len(values); i += 2 {
			out = append(out, fields{"value": values[i], "label": values[i+1]})
		}
		return out
	}
	field := func(key, label, kind string, value any, extra fields) fields {
		f := fields{"key": key, "label": label, "type": kind, "default": value}
		for k, v := range extra {
			f[k] = v
		}
		return f
	}
	resolutionOptions := []fields{{"value": 256, "label": "256 px"}, {"value": 512, "label": "512 px"}, {"value": 1024, "label": "1024 px"}, {"value": 2048, "label": "2048 px"}}
	return fields{"id": "light", "label": "광원", "fields": []fields{
		field("kind", "종류", "enum", "directional", fields{"options": choice("directional", "방향", "point", "점", "spot", "스폿")}),
		field("color", "빛 색상", "color", "#fff3d6", nil),
		field("intensity", "밝기", "number", 3, fields{"min": 0, "max": 50}),
		field("distance", "도달 거리 (0은 무제한)", "number", 20, fields{"min": 0, "max": 100}),
		field("angle", "스폿 반각 (라디안)", "number", .65, fields{"min": .01, "max": 1.55}),
		field("penumbra", "스폿 가장자리 부드러움", "number", .2, fields{"min": 0, "max": 1}),
		field("decay", "거리 감쇠", "number", 2, fields{"min": 0, "max": 2}),
		field("castShadow", "그림자 투사", "boolean", false, nil),
		field("shadowResolution", "그림자 해상도", "integerEnum", 512, fields{"options": resolutionOptions}),
	}}
}

func introducedAction(version int, action fields) fields {
	action["minimumVersion"] = version
	return action
}

func introducedEvent(version int, event fields) fields {
	event["minimumVersion"] = version
	return event
}
