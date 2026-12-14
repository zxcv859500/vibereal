# 행동·컴포넌트·AI 작성 예제

이 가이드는 형식 17 사용자 컴포넌트와 행동 형식 5의 속성 읽기를 한 프로젝트에서 연결합니다. 예제 프로젝트는 [`examples/Authoring-Contracts.vibereal.json`](../examples/Authoring-Contracts.vibereal.json)이며 Cloud Linux의 브라우저 런타임, Go 프로젝트 저장 경로, AI patch 검증이 같은 계약을 읽는지 자동 검사합니다.

## 예제를 직접 실행하기

개발 소스의 프로젝트 열기에서 예제를 선택해 시작하세요. 시작 규칙은 문 액터의 월드 X 위치를 `level:doorX`에 저장합니다. 플레이어가 문 trigger 안에서 E 키를 누르면 문을 X=6으로 옮기고 현재 위치를 다시 읽으며 `game:interactions`를 1 올립니다. 플레이어의 `vitals` 사용자 컴포넌트는 체력과 태그를 저장하지만 행동 수식이 이를 읽거나 실행하지는 않습니다. 이동·이벤트·속성 조회와 사용자 데이터 저장은 별개 계약입니다.

## 사용자 데이터 타입

프로젝트 형식 17은 `componentTypes`에 record 계약을 선언하고 일반 엔티티의 `components.custom`에 그 타입의 전체 값을 저장합니다. 타입과 정확한 예제는 [`사용자 정의 데이터 컴포넌트 계약`](COMPONENT-TYPES-DESIGN.ko.md#사용자-정의-데이터-컴포넌트-계약)에 있습니다.

<!-- snippet: component-type:start -->
```json
{
  "id": "vitals",
  "name": "체력 기록",
  "typeSchema": {
    "version": 1,
    "root": {
      "kind": "record",
      "fields": [
        { "name": "health", "type": { "kind": "number" } },
        { "name": "tags", "type": { "kind": "array", "items": { "kind": "string" } } }
      ]
    }
  },
  "initial": { "health": 100, "tags": ["field"] }
}
```
<!-- snippet: component-type:end -->

일반 엔티티 인스턴스는 `components.custom.vitals`에 `{"health":100,"tags":["field"]}`를 둡니다. 정의는 행동 변수나 수식에 노출되지 않으며 사용자 코드 실행 권한도 주지 않습니다. 선언되지 않은 타입, 필드 누락, 타입이 다른 값은 저장 단계에서 거부합니다.

## 행동에서 액터 속성 읽기

속성 AST는 닫힌 `property` ID와 명시적 액터 대상을 사용합니다. 아래 규칙은 문을 옮긴 뒤 새 월드 좌표를 읽으므로, 저장된 제작 좌표와 실행 중 현재 좌표를 구분합니다. 속성 목록과 지원 형식은 [속성 조회 계약](PROPERTY-QUERY-CONTRACT.ko.md)을 따릅니다.

<!-- snippet: behavior-rules:start -->
```json
[
  {
    "id": "read-door-on-start",
    "name": "시작할 때 문의 위치 읽기",
    "event": { "type": "start" },
    "conditions": [],
    "actions": [
      {
        "type": "set",
        "variable": "level:doorX",
        "value": {
          "kind": "property",
          "property": "transform.world.position.x",
          "target": { "kind": "actor", "actor": "door" }
        }
      }
    ],
    "once": true
  },
  {
    "id": "move-and-read-door",
    "name": "E키로 문 옮기고 다시 읽기",
    "event": { "type": "interact", "source": "door" },
    "conditions": [],
    "actions": [
      { "type": "move", "target": "door", "value": [6, 0, 0] },
      {
        "type": "set",
        "variable": "level:doorX",
        "value": {
          "kind": "property",
          "property": "transform.world.position.x",
          "target": { "kind": "actor", "actor": "door" }
        }
      },
      { "type": "add", "variable": "game:interactions", "value": 1 }
    ],
    "once": false
  }
]
```
<!-- snippet: behavior-rules:end -->

## AI patch 경계

AI 편집은 연결된 제공자에게 프로젝트 수정 요청을 보낼 수 있지만, 형식 17 사용자 데이터 patch의 계약 자체는 로컬에서 검증합니다. 아래 patch는 이미 선언된 `vitals`의 값만 바꿉니다. 타입 선언, 속성 조회, 엔진 실행 방식은 변경할 수 없습니다. 자동 검사는 이 고정 patch를 직접 적용하고, 프로젝트를 저장·재열기한 뒤 값과 선언이 보존되는지 확인합니다. 테스트는 공급자 연결, API 키, 네트워크를 사용하지 않습니다.

<!-- snippet: ai-patch:start -->
```json
{
  "summary": "체력과 상태 태그를 수정했습니다.",
  "componentEdits": [
    {
      "id": "hero",
      "components": [
        {
          "type": "custom",
          "values": { "vitals": { "health": 75, "tags": ["field", "potion"] } }
        }
      ]
    }
  ]
}
```
<!-- snippet: ai-patch:end -->

## 자동 검사와 한계

`tests/documented-authoring-example.test.cjs`는 문서의 세 JSON 조각이 fixture와 동일한지 검사한 뒤 브라우저 엔진으로 프로젝트를 검증하고, start/interact 규칙을 실행합니다. `internal/studio/documented_authoring_example_test.go`는 문서의 AI patch를 실제 Go patch 처리기에 적용해 선언된 record만 바꾸고 프로젝트 저장·재열기를 확인합니다. 이 검증은 Cloud Linux의 모델·프로젝트 경로이며 AppKit/Win32 GUI, GPU, 물리 기기와 실제 AI 제공자 연결 승인을 대신하지 않습니다.
