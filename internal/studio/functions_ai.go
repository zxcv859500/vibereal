package studioapp

func cloneAISchema(source schema) schema {
	copy := make(schema, len(source))
	for key, value := range source {
		copy[key] = value
	}
	return copy
}

func functionDescriptorSchemaRef(kind string) string {
	switch kind {
	case "array":
		return "#/$defs/logicArrayTypeDescriptor"
	case "map":
		return "#/$defs/logicMapTypeDescriptor"
	case "record":
		return "#/$defs/logicRecordTypeDescriptor"
	default:
		return ""
	}
}

// Shape constraints guide generation; the same authoring validator still checks
// references, types, return paths, capabilities and structural/runtime budgets.
func functionValueRef(version int) string {
	if version >= 10 {
		return "#/$defs/physicsValue"
	}
	if version >= 8 {
		return "#/$defs/collectionValue"
	}
	if version >= 7 {
		return "#/$defs/lifecycleValue"
	}
	if version >= 5 {
		return "#/$defs/propertyValue"
	}
	return "#/$defs/functionValue"
}
func functionActionRef(version int) string {
	if version >= 18 {
		return "#/$defs/action18"
	}
	if version >= 17 {
		return "#/$defs/action17"
	}
	if version >= 16 {
		return "#/$defs/action16"
	}
	if version >= 15 {
		return "#/$defs/action15"
	}
	if version >= 14 {
		return "#/$defs/action14"
	}
	if version >= 13 {
		return "#/$defs/action13"
	}
	if version >= 12 {
		return "#/$defs/action12"
	}
	if version >= 11 {
		return "#/$defs/action11"
	}
	if version >= 8 {
		return "#/$defs/action8"
	}
	if version >= 7 {
		return "#/$defs/action7"
	}
	if version >= 6 {
		return "#/$defs/action6"
	}
	if version >= 5 {
		return "#/$defs/action5"
	}
	if version >= 4 {
		return "#/$defs/action4"
	}
	return "#/$defs/action3"
}
func functionFieldSchema(f fields, version int) schema {
	nodeRef := "#/$defs/functionNode"
	if version >= 5 {
		nodeRef = "#/$defs/propertyNode"
	}
	if version >= 7 {
		nodeRef = "#/$defs/lifecycleNode"
	}
	node := schema{"$ref": nodeRef}
	switch f["type"] {
	case "actor":
		if version >= 7 {
			return schema{"anyOf": []schema{{"type": "string"}, lifecycleActorSchema()}}
		}
		return schema{"anyOf": []schema{{"type": "string"}, node}}
	case "vector":
		return schema{"type": "array", "minItems": 3, "maxItems": 3, "items": schema{"anyOf": []schema{behaviorFieldSchema(fields{"type": "number", "min": f["min"], "max": f["max"]}), node}}}
	case "value":
		return schema{"$ref": functionValueRef(version)}
	case "boolean", "number":
		return schema{"anyOf": []schema{behaviorFieldSchema(f), node}}
	default:
		literal := schema{"type": "string"}
		if max, ok := f["maxLength"]; ok {
			literal["maxLength"] = max
		}
		return schema{"anyOf": []schema{literal, node}}
	}
}
func functionActionVariants(kind string, versions ...int) []schema {
	version := 3
	if len(versions) > 0 {
		version = versions[0]
	}
	actionRef := functionActionRef(version)
	str := schema{"type": "string"}
	value := schema{"$ref": functionValueRef(version)}
	typeOf := schema{"type": "string", "enum": []string{kind}}
	switch kind {
	case "startTask":
		args := schema{"type": "array", "maxItems": logicMaxParameters, "items": requiredObject(schema{"parameter": str, "value": value}, "parameter", "value")}
		name := schema{"type": "string", "minLength": 1, "maxLength": 80}
		target := functionFieldSchema(fields{"type": "actor"}, version)
		return []schema{
			requiredObject(schema{"type": typeOf, "name": name, "target": target, "function": str, "arguments": args}, "type", "name", "target", "function", "arguments"),
			requiredObject(schema{"type": typeOf, "name": name, "target": target, "scope": schema{"type": "string", "enum": []string{"project"}}, "function": str, "arguments": args}, "type", "name", "target", "scope", "function", "arguments"),
		}
	case "call":
		args := schema{"type": "array", "maxItems": logicMaxParameters, "items": requiredObject(schema{"parameter": str, "value": value}, "parameter", "value")}
		variants := []schema{requiredObject(schema{"type": typeOf, "function": str, "arguments": args}, "type", "function", "arguments"), requiredObject(schema{"type": typeOf, "function": str, "arguments": args, "result": str}, "type", "function", "arguments", "result")}
		if version >= 4 {
			scope := schema{"type": "string", "enum": []string{"project"}}
			variants = append(variants, requiredObject(schema{"type": typeOf, "scope": scope, "function": str, "arguments": args}, "type", "scope", "function", "arguments"), requiredObject(schema{"type": typeOf, "scope": scope, "function": str, "arguments": args, "result": str}, "type", "scope", "function", "arguments", "result"))
		}
		return variants
	case "if":
		body := schema{"type": "array", "maxItems": 32, "items": schema{"$ref": actionRef}}
		return []schema{requiredObject(schema{"type": typeOf, "condition": value, "then": body, "else": body}, "type", "condition", "then", "else")}
	case "return":
		return []schema{requiredObject(schema{"type": typeOf}, "type"), requiredObject(schema{"type": typeOf, "value": value}, "type", "value")}
	}
	return nil
}
func functionDefinitionSchema(versions ...int) schema {
	version := 3
	if len(versions) > 0 {
		version = versions[0]
	}
	actionRef := functionActionRef(version)
	str := schema{"type": "string"}
	parameters, locals := []schema{}, []schema{}
	for _, kind := range []string{"boolean", "number", "string", "actor"} {
		typ := schema{"type": "string", "enum": []string{kind}}
		parameters = append(parameters, requiredObject(schema{"id": str, "name": str, "type": typ}, "id", "name", "type"))
		if kind == "actor" {
			if version >= 7 {
				locals = append(locals, requiredObject(schema{"id": str, "name": str, "type": typ, "initial": schema{"type": "null"}}, "id", "name", "type", "initial"))
			}
			parameters = append(parameters, requiredObject(schema{"id": str, "name": str, "type": typ, "requiresCollision": schema{"type": "boolean"}}, "id", "name", "type", "requiresCollision"))
			if version >= 5 {
				capabilities := actorRequirements[:5]
				if version >= 6 {
					capabilities = actorRequirements
				}
				required := schema{"type": "array", "minItems": 1, "maxItems": len(capabilities), "items": schema{"type": "string", "enum": capabilities}}
				parameters = append(parameters,
					requiredObject(schema{"id": str, "name": str, "type": typ, "requires": required}, "id", "name", "type", "requires"),
					requiredObject(schema{"id": str, "name": str, "type": typ, "requires": required, "requiresCollision": schema{"type": "boolean"}}, "id", "name", "type", "requires", "requiresCollision"))
			}
		} else {
			initial := schema{"type": kind}
			if kind == "number" {
				initial["minimum"] = -1e6
				initial["maximum"] = 1e6
			}
			if kind == "string" {
				initial["maxLength"] = 160
			}
			locals = append(locals, requiredObject(schema{"id": str, "name": str, "type": typ, "initial": initial}, "id", "name", "type", "initial"))
		}
	}
	if version >= 8 {
		for _, kind := range []string{"array", "map", "record"} {
			typ := schema{"type": "string", "enum": []string{kind}}
			descriptor := schema{"$ref": functionDescriptorSchemaRef(kind)}
			parameters = append(parameters, requiredObject(schema{"id": str, "name": str, "type": typ, "typeSchema": descriptor}, "id", "name", "type", "typeSchema"))
			locals = append(locals, requiredObject(schema{"id": str, "name": str, "type": typ, "typeSchema": descriptor, "initial": schema{"type": "string", "minLength": 2, "maxLength": logicTypeMaxValueBytes * 2}}, "id", "name", "type", "typeSchema", "initial"))
		}
	}
	returns := []string{"void", "boolean", "number", "string"}
	if version >= 7 {
		returns = append(returns, "actor")
	}
	common := schema{"id": str, "name": str, "parameters": schema{"type": "array", "maxItems": logicMaxParameters, "items": schema{"anyOf": parameters}}, "locals": schema{"type": "array", "maxItems": logicMaxLocals, "items": schema{"anyOf": locals}}, "actions": schema{"type": "array", "minItems": 1, "maxItems": 32, "items": schema{"$ref": actionRef}}}
	if version < 8 {
		common["returnType"] = schema{"type": "string", "enum": returns}
		return requiredObject(common, "id", "name", "parameters", "locals", "returnType", "actions")
	}
	variants := []schema{}
	plain := cloneAISchema(common)
	plain["returnType"] = schema{"type": "string", "enum": returns}
	variants = append(variants, requiredObject(plain, "id", "name", "parameters", "locals", "returnType", "actions"))
	for _, kind := range []string{"array", "map", "record"} {
		composite := cloneAISchema(common)
		composite["returnType"] = schema{"type": "string", "enum": []string{kind}}
		composite["returnSchema"] = schema{"$ref": functionDescriptorSchemaRef(kind)}
		variants = append(variants, requiredObject(composite, "id", "name", "parameters", "locals", "returnType", "returnSchema", "actions"))
	}
	return schema{"anyOf": variants}
}

const functionAIInstructions = `
행동 3은 함수·분기·동작 속성의 수식을 지원하며 version:3,variables,signals,functions,rules가 필수입니다. 기존 규칙과 관련 없는 함수를 보존하고 빈 functions도 배열로 넣으세요.
함수는 id,name,parameters,locals,returnType,actions를 가집니다. 행동 형식 3~7의 인자{id,name,type}은 boolean/number/string/actor이며 actor만 requiresCollision을 지정할 수 있습니다. 해당 형식의 locals는 원시3타입 상수 초기값이고 returnType은 void/boolean/number/string/actor입니다. 행동 형식 8의 복합 시그니처는 프로젝트 13 이상에서만 사용합니다. 복합 지역값 initial은 descriptor와 맞는 JSON 값 전체를 문자열로 인코딩합니다. 예: initial:"{\"items\":[1,2]}".
{kind:parameter,parameter:인자ID}, {kind:actor,actor:액터ID}, 함수 안 variable 참조 local:ID를 사용하세요. 이벤트 actor는 액터 타입이고 기존 source는 문자열입니다. 함수 안에서는 event를 직접 읽지 말고 호출자가 인자로 전달하세요.
call은 {type:call,function:ID,arguments:[{parameter:ID,value:값}],result?:변수참조}입니다. 모든 인자를 ID별 정확히 한 번 전달하고 결과 생략은 버리기입니다. void 결과는 저장하지 않습니다. 함수 안에서 local:ID를 set/add/toggle하거나 호출 결과를 받을 수 있습니다.
if는 condition 불리언값과 then/else 행동배열, return은 함수 안에서만 쓰며 비void는 value가 필수이고 모든 정상 경로가 반환해야 합니다. 충돌 전환에 쓸 actor 인자는 requiresCollision:true 또는 행동5의 collider/controller 조건이 필요하고 상위 인자도 같은 조건을 만족해야 합니다.
함수32·인자8·지역값8·목록행동32·전체행동128·블록깊이8·호출깊이8·틱2048 한도를 지키세요. 행동3의 enabled와 XYZ 각축/text에 수식을 연결할 수 있고 target은 ID 문자열 또는 actor값입니다. 직접 문구는1~240자, AST 문자열은160자이고 최종 문구는 공백만일 수 없습니다.
행동3의 portal/win/lose는 틱 전체를 끝내므로 그 뒤 행동이나 결과 저장을 기대하지 마세요. 이름과 인자 순서를 바꾸어도 안정적 ID 및 관련 없는 목록 항목을 보존하세요.
`

const collectionAIInstructions = `
행동 형식 8은 descriptor v1의 array/map/record 상태 변수를 지원합니다. typeSchema의 root.kind는 type과 같아야 하며, array의 items·map의 values·record의 fields로 중첩 복합 자료형을 표현합니다. actor도 중첩 값으로 쓸 수 있고 실행 중 얻은 액터 참조는 checkpoint 복원 시 identity를 따라 다시 연결됩니다. authored initial은 JSON 값 전체를 문자열로 인코딩하며 모든 actor leaf는 null이어야 합니다. 예: initial:"{\"slots\":[\"key\"]}". 이 문자열은 서버가 일반 initial JSON으로 변환한 뒤 descriptor·값을 검사합니다. primitive array/map 변수는 기존처럼 array 값과 빈 map {}를 사용하고, map은 put으로 채우세요. 범위는 game/level/entity이며 entity에는 owner가 필요합니다. 같은 descriptor의 값만 set·함수 인자·반환·호출 결과에 연결합니다.
행동 8 연산은 length(array|map 수식), get(array|map 수식, number 인덱스|string 키), contains(primitive-leaf array 수식, 같은 타입 값), hasKey(map 수식,string 키), sort(primitive-leaf array 수식), append(array 수식, 같은 기본형·actor·복합 descriptor 값), removeAt(array 수식,number 인덱스), put(map 수식,string 키,같은 기본형·actor·복합 descriptor 값), delete(map 수식,string 키)입니다. 복합 append/put 값은 대상 원소와 전체 typeSchema가 일치해야 합니다. get·sort·mutation 결과는 descriptor를 보존하므로 다음 계산 입력으로 합성할 수 있습니다. delete는 존재하는 own key에만 사용하세요. 식의 인자 수·결과 타입·전체 descriptor는 일치해야 하고 검증 오류를 무시하지 마세요.
forEach는 {type:"forEach",variable:"level:items",itemVariable:"level:item",indexVariable:"level:index",actions:[...]}입니다. map에는 keyVariable:"level:key"도 넣고 itemVariable은 map 값 타입, keyVariable은 string, indexVariable은 number 변수여야 합니다. array에는 keyVariable을 넣지 않습니다. 순회는 snapshot 순서이며 최대128개입니다. 본문은 동기 행동만 사용하고 wait·작업 제어·함수 호출·액터 생성/삭제·레벨 이동·승패 종료를 넣지 않습니다. 컬렉션을 작성할 때 logic version은 8이며 이전 버전을 낮추지 마세요. 프로젝트 13과 장면 12의 검증을 적용합니다.
`

const projectFunctionAIInstructions = `
프로젝트 공용 함수는 scene.logic.functions가 아니라 별도 projectFunctions 전체 배열입니다. 변경하지 않을 때도 제공된 공용 목록을 그대로 반환하세요. 빈 배열은 전체 삭제이고 null은 금지입니다. 레벨 함수는 기존 functions에 보존합니다. 사용자가 프로젝트 공용 재사용을 원할 때 공용 정의를 변경하고 관련 없는 레벨의 사용처를 보존하세요.
공용 호출은 {type:call,scope:project,function:ID,arguments:[...],result?:변수참조}이며 이를 쓰는 logic은 최소 version:4입니다. 레벨 호출은 scope를 생략하며 같은 ID라도 두 범위는 다릅니다. 기존 version을 낮추지 마세요. 공용 본문에서 다른 함수를 부를 때도 scope:project로 공용 함수만 호출합니다.
공용 함수는 인자·local·상수·계산과 인자로 받은 액터의 속성을 읽습니다. 액터는 actor 인자로만 받으며 고정 액터 ID/event/game/level/entity를 직접 읽거나 쓰지 않습니다. 상태와 이벤트는 호출자가 인자로 전달합니다. set/add/toggle은 local만, emit/portal은 공용 본문에서 금지이며 반환 뒤 호출자가 수행합니다. if/call/return/visible/collision/move/rotate/message/win/lose는 사용할 수 있습니다. 충돌 인자 조건을 공용 호출에도 전달하고 공통 깊이8·틱2048 예산을 지킵니다. 프로젝트 13 이상은 형식 8의 복합 함수 시그니처 규칙을 적용합니다.
공용 함수32개·JSON UTF-8 512KiB 한도를 지키며 다른 레벨의 호출이 깨지는 삭제·서명 변경을 하지 마세요. 호환되지 않는 변경에는 새 ID의 공용 함수를 추가하고 현재 호출부를 옮기세요. 레벨별로 같은 공용 본문을 복제하지 마세요.
`

const propertyAIInstructions = `
실행 중 액터 속성은 {kind:property,property:카탈로그ID,target:액터AST}로 읽습니다. catalog.expressions.properties의 ID·type·requires를 따르고 임의 경로나 새 속성을 만들지 마세요. target은 {kind:actor,actor:ID}, {kind:event,field:actor}, {kind:parameter,parameter:ID}이며 문자열이 아닙니다. 공용 본문에서는 actor 인자만 대상입니다.
이 노드나 인자의 requires를 쓰는 레벨 logic은 version:5입니다. 공용 정의에만 새 문법이 있으면 공용 호출 레벨은 기존 version:4를 유지합니다. 프로젝트 승격은 호스트가 전체 검증 후 처리합니다. 이미 높은 형식은 낮추지 마세요.
actor 인자는 requires에 body/render/collider/trigger/controller 중 필요한 기능을 중복 없이 1~5개 선언합니다. 필요 없으면 필드를 생략합니다. collider/controller는 body와 충돌 전환을 보장하고 requiresCollision:true도 body를 보장합니다. body만으로 기존 충돌 전환을 허용하지 않습니다. 호출자·중간 함수도 같은 기능을 보장해야 합니다. has.* 분기는 타입 조건을 자동으로 좁히지 않습니다.
transform은 실행 중 최종 변환이며 local/world를 구별합니다. 회전은 표시 방향 XYZ 도, scale은 행렬 축 길이입니다. physics.velocity/speed는 월드 물리 본체 중심 m/s, angularVelocity는 도/s입니다. collider/controller/trigger/render 필드는 제작 설정이고 physics.*는 현재 본체 값입니다. 없는 컴포넌트 값을 0으로 가정하지 마세요.
속성은 평가 시점에 읽으므로 같은 틱의 앞선 행동을 반영합니다. event old/new/payload는 발생 시 캡처입니다. 속성 결과를 변수/숫자 인자에 전달하면 원시값을 복사합니다. 선언 초기값은 상수만 허용하고 속성 target도 수식 깊이8·노드64·틱2048 예산에 포함합니다.
`

const timelineAIInstructions = `
대기·작업·보간의 새 행동 또는 actor requires:tween을 쓰는 레벨 logic은 version:6입니다. 프로젝트 형식10 승격은 호스트가 처리합니다. 공용 정의에만 새 문법이 있으면 기존 호출 레벨의 낮은 버전을 보존합니다. 이전 속성 조회 문법만 쓰면 행동5면 충분합니다.
wait는 {type:wait,seconds:숫자값}이고 seconds는 상수/숫자수식,0~600초입니다. 0초도 다음 틱에 재개합니다. 일반 규칙/함수 어느 깊이에서도 대기할 수 있고 caller의 지역값/반환은 이어집니다. 이벤트 old/new/payload는 발생 시 값, 대기 뒤 변수/속성은 재개 시 현재값입니다. wait는 비void 함수의 return을 대신하지 않습니다.
startTask는 {type:startTask,name:고정이름,target:소유자,function:ID,arguments:[...],scope?:project}입니다. 결과 없는 void 진입함수만 선택하며 result는 금지입니다. 모든 인자를 한 번 평가해 별도 흐름으로 예약하고 호출자는 계속합니다. 동일 소유자/이름의 작업은 전체 교체되며 다른 소유자와는 별개입니다. cancelTask는 {type:cancelTask,name:고정이름,target:소유자}이고 미존재 작업은 아무 효과가 없습니다. name은 공백만이 아닌1~80자 고정 문자열이며 수식이나 자동 정규화를 쓰지 마세요.
tweenMove/tweenRotate는 {type:종류,target:대상,value:[X,Y,Z],seconds:숫자값,easing:방식}이며 목표까지 기다립니다. easing은 linear/easeIn/easeOut/easeInOut,0초는 즉시 적용합니다. 로컬 제작 좌표/XYZ각도의 수치 보간이며 최단각도/월드보간이 아닙니다. 위치축-64~64·루트Y0~12·회전축-360~360입니다. target은 ID 또는 actor AST,공용 본문은 actor 인자만 사용합니다.
보간 대상은 tree/rock/lamp/platform/gate/entity 중 controller가 없고 body/collider가 없거나 static인 액터입니다. player/crystal/hazard/동적강체는 제외합니다. actor 인자에는 requires:[tween]을 선언하고 중간 호출자도 보장해야 합니다. 행동6은 기존5개와tween의 중복없는1~6개 조건이며 tween은 다른기능을 보장하지 않습니다. has.tween 속성을 만들지 마세요. 물리 힘이나 키네마틱 이동발판을 보간으로 대체하지 마세요.
새보간/즉시move·rotate의 같은채널 쓰기는 이전 보간을 소유한 전체흐름을 취소합니다. 이미 적용한 상태는 유지합니다. 익명wait는 이름취소가 안되므로 재상호작용으로 교체할 때 이름작업을 사용합니다. 공용함수의 작업시작도 scope:project이며 이벤트/지역값을 암묵 공유하지 않습니다.
시간은 시뮬레이션dt이고 pause/창비활성에서는 멈춥니다. 포탈/레벨이탈/종료/재시작/승패/오류는 진행중흐름을 취소합니다. 적용상태는 기존수명대로 유지하지만 대기프레임은 snapshot/제작파일에 저장하지 않습니다. 세이브게임/이어하기는 아직 제공하지 않습니다. 보관흐름128/보간128/틱2048 예산을 함께 지킵니다.
`
