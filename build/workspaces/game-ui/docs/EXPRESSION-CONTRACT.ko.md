# 행동 값과 이벤트 데이터 · 형식 6 계약

프로젝트 공용 함수의 형식 8·행동 4·별도 문맥과 1.11 통신 확장은 [공용 함수 계약](PROJECT-FUNCTION-CONTRACT.ko.md)을 따른다. 아래의 이전 형식 계약과 구분하며 기존 의미를 보존한다. 1.12의 속성 조회·actor 인자 필요 기능 조건과 형식 9·행동 5 확장은 [속성 조회 계약](PROPERTY-QUERY-CONTRACT.ko.md)을 따른다.

Studio 1.9의 프로젝트 6·행동 2 계약이다. CORE-03의 변수 참조·수식·이벤트 데이터 전달을 다룬다. 재사용 함수와 나머지 속성의 동적 연결은 별도 [형식 7 함수 계약](FUNCTION-CONTRACT.ko.md)에서 확장하며 이 문서의 행동 1·2 의미는 유지한다. 구현·배포 및 대상별 검증 상태는 [로드맵](ROADMAP.ko.md)과 [검증 기록](VERIFICATION.ko.md)에 기록한다. 기본 제작 경로는 네이티브 폼과 자연어이며 코드·JSON 작성이 필요하지 않다.

## 버전과 편집 범위

- 이전 프로젝트 1~5와 유효한 장면 1·2·4·5, `logic.version:1`의 원시값·실행 순서를 유지한다. 형식 3은 여러 레벨을 담는 프로젝트 형식이며 장면 버전은 아니다. 새 값 표현 또는 타입 있는 신호를 사용하면 `logic.version:2`, 장면/프로젝트 형식 6으로 올린다. 이미 형식 6인 문서를 자동으로 낮추지 않는다.
- 행동 2의 필수 필드는 `version, variables, signals, rules`다. signals는 빈 배열도 허용한다. 행동 1에는 signals나 새 값 객체를 허용하지 않는다.
- 수식을 넣을 수 있는 곳은 `condition.value`, `set.value`, `add.value`, `emit.payload`다. 조건의 왼쪽은 기존 변수 참조이며 비교 연산과 규칙별 AND 순서는 유지한다. 초기값·컴포넌트·XYZ·표시/충돌 전환·게임 문구는 기존 타입과 의미를 유지한다.
- 원시 boolean/number/string은 그대로 상수다. 아래 객체 노드는 행동 2에서만 허용한다. null·배열·알 수 없는 키·중복 키·잘못된 대소문자·참조·타입을 거부한다.

## 값 노드

| 노드 | 필드 | 타입 |
| --- | --- | --- |
| literal | `{"kind":"literal","value":3}` | value의 원시 타입 |
| variable | `{"kind":"variable","variable":"level:health"}` | 현재 레벨에 선언된 해당 변수 타입 |
| event | `{"kind":"event","field":"old"}` | 현재 규칙 이벤트가 제공하는 필드 타입 |
| operation | `{"kind":"operation","op":"add","args":[1,{"kind":"variable","variable":"level:bonus"}]}` | 아래 연산 서명 |

깊이는 루트를 1로 세어 최대 8, 노드는 원시 상수까지 포함해 한 수식당 최대 64다. args는 정확히 정해진 개수만 허용한다. 평가한 각 노드는 기존 틱당 2,048 처리 예산을 소비하며 변수·규칙·행동 수의 기존 한도도 유지한다. 사용자 코드·eval·임의 속성 접근·파일·네트워크·난수·시계 호출을 허용하지 않는다.

| op | 입력 타입·개수 | 결과 |
| --- | --- | --- |
| add, subtract, multiply, divide, modulo, min, max | number 2개 | number |
| negate, abs | number 1개 | number |
| clamp | number 3개: 값·최솟값·최댓값 | number, 최솟값이 최댓값보다 크면 오류 |
| not | boolean 1개 | boolean |
| and, or | boolean 2개 | boolean, 왼쪽부터 단락 평가 |
| eq, ne | 같은 원시 타입 2개 | boolean |
| lt, lte, gt, gte | number 2개 | boolean |
| concat | string 2개 | string |

암묵 타입 변환은 없다. 모든 숫자 중간 결과는 유한한 −1e6~1e6이며 0 나누기/나머지는 오류다. 나머지는 JavaScript `%`/Go `math.Mod`와 같이 피제수의 부호를 따른다. 문자열 중간 결과는 Unicode 코드 포인트 160개 이하다. 문자열 상태(options) 변수에도 string 수식·참조를 허용하되 실제 set 결과가 허용 상태인지 다시 검사한다. 기존 상수의 상태 검사는 유지한다. 변수 비교 수식은 동타입을 요구하며 비교 결과에 문자열 상태 대입 규칙을 추가하지 않는다.

예를 들어 options가 `["closed","open"]`인 변수의 조건에서 직접 상수 `"wrong"` 또는 `{kind:"literal",value:"wrong"}`는 기존처럼 거부한다. 다른 string 변수 참조나 concat 연산을 비교 값으로 쓰는 것은 허용하며 계산 결과가 `"wrong"`이면 일반 문자열로 비교한다. 같은 동적 값을 set에 사용하면 실행 시 허용 상태를 검사한다. 피연산자 내부의 상수는 목적 변수의 options로 제한하지 않는다.

## 신호와 이벤트 수명

`signals:[{"name":"damage","type":"number"}]`는 현재 레벨의 신호 타입 선언이다. 이름은 기존 신호의 1~80자, 타입은 boolean/number/string이며 이름이 고유한 최대 32개다. 선언한 신호에 `emit`할 때 payload가 필수이고 그 정적 타입이 같아야 한다. 선언하지 않은 신호는 이전처럼 payload 없는 emit/signal만 허용한다. 수신 규칙이 없어도 선언한 신호는 보낼 수 있다. 신호 선언·삭제·타입 변경은 관련 규칙 전체 검증 후 같은 초안/편집 이력으로 적용한다.

| event 필드 | 사용 가능한 이벤트 | 값과 타입 |
| --- | --- | --- |
| type | 모든 이벤트 | 이벤트 종류, string |
| source | enter/exit/interact/contactBegin/contactEnd | 설정된 감지·접촉 액터 ID, string |
| variable | change | 변경한 변수 참조, string |
| old, new | change | 변경 직전/직후 값, 해당 변수 타입 |
| name | signal | 신호 이름, string |
| payload | 선언한 타입 있는 signal | 해당 신호 선언의 타입 |

변경 이벤트의 old/new는 값을 바꾸는 순간, payload는 emit 행동이 실행되는 순간에 원시값으로 캡처한다. 연속 0→1→2 변경은 각각 old/new 0/1과 1/2를 제공하며 나중에 변수가 바뀌어도 이벤트의 값은 바뀌지 않는다. 이벤트 문맥은 해당 이벤트를 처리하는 규칙의 평가에서만 보인다. 이벤트 문맥·대기열 자체는 snapshot·visit·gameState·프로젝트에 넣지 않으며 레벨을 다시 방문하면 이전 대기 이벤트를 재생하지 않는다. old/new 또는 payload를 변수에 명시적으로 복사한 값은 해당 변수의 범위·수명 정책에 따라 실행 상태에 포함되고 재방문 시 보존될 수 있다.

FIFO 이벤트 큐·규칙 배열 순서·조건 AND 및 첫 거짓 중단·행동 배열 순서를 유지한다. 변수 참조는 평가 시점의 현재 값을 읽으므로 앞선 행동이 바꾼 값을 다음 행동이 읽는다. 같은 값으로 set하면 change를 추가하지 않는다. 실행 오류는 규칙 ID와 이유를 알리고 플레이를 중단하며 제작 원본을 보존한다. 실행 중 변경한 모든 값의 트랜잭션 복원을 약속하지 않는다.

## 네이티브 UI와 공용 카탈로그

컴포넌트 카탈로그는 version 2다. 기존 scalar `value` 필드에 `expression:true`를 붙이고 새 `payload` 필드는 같은 값 편집기를 사용한다. 행동 창에 신호 정의 편집을 추가한다. 수식은 직접 입력·변수·이벤트 값·계산을 선택하고 별도의 단일 패널에서 트리와 선택 노드 속성으로 편집한다. 요약 문구를 역파싱하지 않고 AST 전체를 초안으로 보관한다.

`catalog.expressions`에는 `version:1,maxDepth:8,maxNodes:64`, `operators:[{id,label,inputs:[타입...],result:타입}]`, `eventFields:[{id,label,events:[종류...],type:타입}]`를 둔다. 연산의 inputs에서 `scalar`는 boolean/number/string 중 하나, `same`은 첫 피연산자와 같은 타입이다. eq/ne만 `[scalar,same]`을 사용하고 모든 결과 타입은 고정이다. 이벤트의 type에서 `changedVariable`은 change 대상 변수 타입, `signalPayload`는 현재 signal 선언 타입을 뜻한다. 신호 한도는 `catalog.limits.signals:32`다.

변수·이벤트 문맥·목적 타입을 바꿔 기존 식이 무효가 되더라도 내용을 삭제하거나 상수로 바꾸지 않는다. 확인이 필요한 위치와 이유를 표시하고 적용을 차단한다. 서브트리 취소와 전체 취소는 상위 초안을 보존하고 호스트 거절·오래된 장면 보호를 유지한다. 문자열 상태의 실행 시 검증도 값 선택 위치에서 안내한다.

AI는 같은 값 노드·연산·신호 선언 계약을 사용하며 결과는 같은 Go/JS 검증을 통과해야 적용된다. 새 UI 필수 기능은 `scene.v6`, `behavior.v2`이고 메시·입력·heartbeat 기능은 유지한다. UI/엔진 전송 프로토콜 번호는 각각 1/2를 유지하되 엔진 ready 및 플레이어 템플릿의 projectVersion은 6으로 맞춘다. 새 helper·호스트·템플릿을 함께 패키징해야 한다.

## 인수 시나리오

1. 이전 행동 1 프로젝트를 편집·저장·플레이하고 수식 없이 바꾼 값은 기존 형식과 의미를 유지한다. 형식 6은 구 1.8에서 원본 변경 없이 거부한다.
2. 체력과 한도를 변수끼리 비교하고 다른 변수의 값을 복사한다. 중첩 산술·불리언·문자열 식을 양 OS 폼과 AI 변경안으로 구성하고 다시 열었을 때 전체 AST를 보존한다.
3. change old/new로 차이를 계산하고 타입 있는 signal로 보낸다. emit 뒤 원본 변수를 바꿔도 수신 payload가 발생 시점의 값임을 실제 플레이로 확인한다.
4. 잘못된 이벤트 필드·타입·참조·깊이/노드 수·신호 선언은 저장 전에 거부한다. 0 나누기·오버플로·허용하지 않은 상태 결과·과도한 이벤트/수식은 플레이만 중단한다.
5. 레벨 왕복·재시작·저장/복원·undo/redo·세 대상 내보내기에서 변수 수명과 이벤트 비보존을 검사한다. 실제 장치·GPU와 아직 확인하지 못한 환경을 구분한다.

## Linux 개발 확장 · 행동 9 물리 광선 질의

2026-12-06 현재 미배포 Linux 개발본은 프로젝트 형식 13·행동 형식 9에 `raycast` 수식을 추가한다. 1.9의 원시 수식 계약과 이후 형식의 동작을 바꾸지 않는다. 공개 프로젝트 작성·저장은 행동 9에서만 허용하며 컴파일된 내부 행동 7은 런타임 전용이다.

| 연산 | 입력 | 결과 | 실행 의미 |
| --- | --- | --- | --- |
| `raycast` | `actor`, `dirX`, `dirY`, `dirZ`, `distance` (`number` 4개) | `actor|null` | 원본 액터의 활성 물리 본체 중심에서 시작해 월드 방향으로 정규화한 광선을 쏘고, `distance` 안에서 가장 가까운 상호 허용 충돌체 액터를 반환한다. |

원점은 실제 물리 본체가 있는 actor 값이어야 하며, 함수 actor 인자는 `requires:["body"]`를 선언한다. 각 방향과 거리는 유한한 숫자여야 하고 거리 범위는 0.05~64, 방향은 0 벡터가 아니어야 한다. 원점 본체는 자기 자신과의 교차 결과에서 제외한다. 조회 대상은 작성된 collision group/mask의 양방향 교집합이 참이고 현재 월드에 활성으로 부착된 본체다. 필터가 꺼진 본체, 준비 중·비활성·삭제된 본체는 결과에서 빠진다. 가장 먼저 맞은 지면은 액터가 아니므로 이 경우 null을 반환한다.

질의는 Cannon의 broadphase 정렬·AABB 갱신 경로를 호출하지 않고 현재 본체 목록을 후보로 검사해 조회만으로 월드나 체크포인트 상태를 변경하지 않는다. 일반 형상 overlap 수식은 별도 후속 범위다. 현재 증거는 Linux CPU/Goja 검증이며 macOS/Windows 네이티브 폼·실기기·GPU 인수로 간주하지 않는다. [PHYS-01 Linux 근거](../../../../docs/verification/phys01-ray-query-linux-20261206/summary.json).
