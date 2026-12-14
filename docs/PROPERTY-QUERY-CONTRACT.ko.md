# 실행 중 액터 속성 조회 계약

**2026년 11월 19일 · Studio 1.12.0 build 13 / 형식 9 계약.** CORE-03의 실행 중 액터 속성 조회와 PHYS-03의 물리 상태 읽기를 정의한다. helper·호스트·세 플레이어 템플릿을 같은 계약으로 배포하며, 구현·패키지 검사와 지원 기기 전체의 실행 검증을 구분한다. 실제 Windows x64/ARM64·Intel Mac·최소 OS·Direct3D 11과 실제 AI 제공자 검증은 남아 있다. 대상별 근거는 [로드맵](ROADMAP.ko.md)·[배포 검증](VERIFICATION.ko.md)에 기록한다. 이 문서는 1.12에서 도입한 형식 9의 속성 조회 계약을 보존한다. 범용 속성 쓰기·힘·충격량·런타임 생성/삭제는 후속 작업이며 대기·취소·변환 보간은 [1.13 시간 동작 계약](TIMELINE-CONTRACT.ko.md)에서 제공한다.

**1.13과 함께 읽기:** 현재 배포의 전체 계약은 프로젝트 10·행동 6·카탈로그 6·수식 메타데이터 4지만 기존 속성 목록은 58개와 같은 읽기 의미를 유지한다. 아래 저장/협상 수치는 1.12의 최소 계약이다. 1.13은 기존 다섯 actor 조건에 `tween`을 추가해 중복 없는 1~6개를 허용한다. 기존 다섯 조건만 있으면 형식 9 의미를 유지하고, 새 tween 조건을 쓰면 형식 10·행동 6의 최소 형식 규칙을 따른다. tween은 body/render/collider 등을 보장하지 않으며 `has.tween` 속성은 없다. 속성 조회의 표시 행렬 Euler와 보간 시작값의 제작 로컬 Euler를 혼동하지 않는다. 현재 helper·호스트·템플릿은 같은 1.13 묶음을 사용하며 [공식 게시](../build/qa-timeline-release-publication-report.json)와 [최종 검증](VERIFICATION.ko.md)을 따른다.

현재 actor 속성 조회를 사용자 컴포넌트·행동·AI 값 편집과 연결한 형식 17 fixture는 [작성 예제](AUTHORING-EXAMPLES.ko.md)에서 읽고 자동 검사한다. 이 연결은 사용자 데이터에 새 expression ID를 추가하지 않는다.

## 제작자 진입점

기존 행동 값 편집기에서 **액터 속성**을 고른다. Mac은 입력 종류를 선택한 뒤 **수식 편집…**으로 들어가고, Windows는 값 편집기에서 선택한다. 결과 타입에 맞는 속성을 목록에서 고르고, 트리의 **대상 액터**에서 고정 액터·이벤트 액터·함수 액터 인자를 선택한다. JSON 경로를 입력하지 않는다. 새 대상은 미지정이며 명시적으로 선택해야 한다. 속성 변경·타입 변경으로 기존 AST를 조용히 덮어쓰지 않는다. 무효 참조는 보존하고 적용 시 이유를 표시한다.

함수 인자 편집기는 actor 타입에 **필요한 기능** 목록을 제공한다. 기본값은 요구 없음이며 빈 목록은 저장하지 않는다. 기존 **충돌체 필요**도 유지한다. 프로젝트 공용 함수는 액터를 인자로만 받으며 고정 액터·이벤트를 본문에서 직접 읽지 않는다. 변수/지역값 선언의 초기값은 계속 상수다.

## 저장 형식과 호환성

- 새 속성 노드 또는 아래 기존 다섯 조건의 인자 `requires`를 사용하는 레벨은 행동 5 → 장면 9 → 프로젝트 9가 필요하다.
- 공용 함수에만 새 문법이 있으면 프로젝트만 9로 올린다. 공용 호출만 하는 레벨은 장면 8·행동 4를 유지할 수 있다. 공용 함수 검증·실행은 프로젝트 라이브러리의 최신 문법을 사용한다.
- 프로젝트 8 파일에 새 공용 문법을 넣어 읽으면 거부한다. UI/AI의 검증된 수정 트랜잭션은 복사본을 프로젝트 9로 승격한 뒤 전체 프로젝트 검증을 통과해야 적용한다.
- 기존 1~8 파일·무변경·빈 탭·취소·새 항목 추가 후 삭제는 불필요하게 승격하지 않는다. 이미 높은 형식은 낮추지 않는다. 프로젝트 9도 `projectFunctions: []`를 명시한다.
- 카탈로그 5·수식 메타데이터 3, UI 기능 `scene.v9/behavior.v5`, 엔진 ready의 `projectVersion:9`를 사용한다. UI 통신 1·엔진/작업 통신 3·메시 2·템플릿 계약 2의 외피는 유지한다.
- 같은 1.12 helper·호스트·세 플레이어 템플릿을 사용한다. 이전 1.11 helper·템플릿과 섞지 않으며 소스·포함 리소스·배포물의 일치를 검증한다.

```json
{
  "kind": "property",
  "property": "transform.world.position.x",
  "target": {"kind": "actor", "actor": "door"}
}
```

필드는 정확히 `kind/property/target`이며 추가 필드·null·알 수 없는 속성 ID를 거부한다. target은 기존 `actor`, `event`의 `field:actor`, actor 타입 `parameter` 노드만 허용한다. 문자열 액터 ID나 문자열 상수는 허용하지 않는다. 공용 함수의 target은 actor 인자만 가능하다. 속성은 아래에 정한 원시 타입으로 반환한다.

## 속성 목록

`{x,y,z}`는 축별 세 ID다. 아래 목록은 총 **58개**이며 임의 JSON 필드 접근은 허용하지 않는다. 카탈로그는 `expressions.properties` 배열에 `id/label/type/unit/requires/description`, `expressions.actorRequirements` 배열에 `id/label/description`을 제공한다. 속성의 `requires`는 필요한 기능 이름 하나 또는 빈 문자열이다.

| ID | 타입 | 필요한 기능 | 의미·단위 |
| --- | --- | --- | --- |
| `transform.local.position.{x,y,z}` | number | 없음 | 현재 부모 월드 행렬의 역행렬 × 현재 월드 행렬의 위치, m |
| `transform.world.position.{x,y,z}` | number | 없음 | 현재 최종 월드 행렬의 위치, m |
| `transform.local.rotation.{x,y,z}` | number | 없음 | 현재 로컬 행렬의 표시 방향, XYZ Euler 도 |
| `transform.world.rotation.{x,y,z}` | number | 없음 | 현재 월드 행렬의 표시 방향, XYZ Euler 도 |
| `transform.local.scale.{x,y,z}` | number | 없음 | 현재 로컬 행렬 각 축의 길이. 균일 크기와 축별 배율을 포함 |
| `transform.world.scale.{x,y,z}` | number | 없음 | 현재 월드 행렬 각 축의 길이. 부모 변환과 기울어짐을 포함 |
| `actor.name`, `actor.type` | string | 없음 | 현재 레벨의 액터 이름과 저장 타입 |
| `visible` | boolean | 없음 | 실제 표시 가능 상태. 표시 메시 존재·행동 숨김·수집 숨김 반영 |
| `has.body` | boolean | 없음 | 이 시뮬레이션에 실제 물리 본체가 존재함 |
| `has.render`, `has.collider`, `has.trigger`, `has.controller` | boolean | 없음 | 해당 명시적 컴포넌트 존재. 기존 고정 액터의 암묵적 외형과 구별 |
| `physics.velocity.{x,y,z}` | number | body | 물리 본체 중심의 월드 선형 속도, m/s |
| `physics.speed` | number | body | 위 월드 속도의 크기, m/s |
| `physics.angularVelocity.{x,y,z}` | number | body | 물리 본체의 월드 각속도, 도/s |
| `physics.mass` | number | body | 실제 본체 질량, kg. 정적 본체는 0 |
| `physics.friction`, `physics.bounce` | number | body | 실제 본체 재질의 마찰·반발 |
| `collision.enabled` | boolean | body | 실제 본체의 충돌 마스크가 0이 아님 |
| `controller.speed`, `controller.jump` | number | controller | 제작 설정의 이동·점프 속도, m/s |
| `collider.kind`, `collider.shape` | string | collider | 제작 설정의 강체 종류·충돌 모양 |
| `collider.mass`, `collider.friction`, `collider.bounce` | number | collider | 제작 설정의 질량(kg)·마찰·반발. 실제 본체 값과 구별 |
| `collider.size.{x,y,z}`, `collider.offset.{x,y,z}` | number | collider | 제작 설정의 로컬 크기·중심 오프셋, m |
| `trigger.shape` | string | trigger | 제작 설정의 감지 모양 |
| `trigger.size.{x,y,z}`, `trigger.offset.{x,y,z}` | number | trigger | 제작 설정의 로컬 크기·중심 오프셋, m |
| `render.shape` | string | render | 제작 설정의 표시 모양 |

위치와 회전은 저장된 원래 배치나 UI 전송용 캐시가 아닌 `simulation.matrices()`의 최종 변환을 따른다. 부모 변환, 독립적으로 움직이는 동적 강체, 컨트롤러 방향/걷기 흔들림, 수정의 회전/상하 움직임을 포함한다. 루트 액터의 로컬과 월드는 같다.

회전은 기존 `VibeTransforms.orientation`의 Gram–Schmidt 방향을 XYZ Euler로 변환한다. X/Z는 (−180,180], Y는 [−90,90]도이며 짐벌 잠금에서는 Z=0으로 고정한다. 비균일 크기와 기울어짐에서 유일한 TRS 분해나 원래 입력 각도를 복원하는 값이 아니다. scale도 분해한 배율이 아닌 행렬 축 길이임을 UI에 안내한다.

속도는 월드 물리 본체 중심 기준이다. 오프셋이 있는 액터 원점의 변화율이나 부모 대비 상대 속도가 아니다. 부모를 따라 이동하는 정적 본체의 물리 속도는 0일 수 있다. 이번 버전에는 로컬 속도 조회를 제공하지 않는다.

visible은 수집되어 숨겨진 수정에 표시 행동을 실행해도 false이며, render 없는 일반 엔티티는 false다. 현재 렌더러의 부모 숨김은 자식에 전파하지 않는 정책을 유지한다.

## actor 인자 조건과 검증

```json
{"id":"subject","name":"대상","type":"actor","requires":["collider"]}
```

- 형식 9의 `requires`는 actor 인자에만 쓰는 선택 필드다. 있을 때는 `body/render/collider/trigger/controller` 중 중복 없는 1~5개 배열이다. 빈 배열·null·알 수 없는 값은 거부한다. 기존 `requiresCollision`은 그대로 읽고 저장한다.
- collider 또는 controller 요구는 body도 보장하며 기존 충돌 전환 조건도 만족한다. `requiresCollision:true`는 body를 보장한다. body 요구만으로 기존 충돌 전환 허용 조건을 확대하지 않는다.
- 고정 액터·이벤트 액터는 실제 시뮬레이션의 본체 생성 규칙과 명시적 컴포넌트로 조건을 추론한다. 플레이어/controller/collider와 기존 tree/rock/lamp/platform은 새 형식에서 본체가 있다. 암묵적 기존 물체는 body가 있어도 명시적 collider 컴포넌트가 있는 것은 아니다.
- 속성을 읽을 때 필요한 기능을 고정 대상 또는 함수 인자 조건으로 보장해야 한다. 조건을 만족하지 않는 호출, 전이 호출, 컴포넌트 제거는 전체 검증에서 거부한다. 실행되지 않는 분기·미사용 함수도 검사한다.
- `has.*`는 존재 여부를 반환하지만 if 분기에서 actor 타입의 조건을 자동으로 좁히지 않는다. 필요한 속성 읽기에는 명시적 인자 조건이 필요하다.
- 런타임도 현재 레벨의 대상·본체·컴포넌트 존재와 반환 타입·범위를 재검사한다. 없거나 잘못된 값을 0/false로 대체하지 않고 규칙/함수·속성·대상을 포함한 오류로 플레이를 중단하며 제작 원본은 보존한다.

## 읽기 시점과 수명

속성은 평가 시점의 현재값이다. 같은 틱에서 먼저 실행한 이동·회전·표시·충돌 행동은 다음 조회에 즉시 반영된다. 이동/회전의 XYZ 피연산자를 모두 평가한 뒤 하나의 행동을 적용하는 기존 원자 단위를 유지한다. 물리 단계 뒤 최종 자세를 반영하고 행동을 실행하며, start는 복원과 본체 생성 후 읽는다.

actor 인자는 ID를 전달하므로 함수 안의 이후 조회도 현재값이다. 속성 결과를 숫자 인자로 넘기면 호출 시 평가한 값을 복사한다. 기존 이벤트 old/new/payload는 발생 시 캡처이며 속성 조회와 구별한다. 레벨마다 새 시뮬레이션을 만들고 actor 레지스트리·행렬 캐시·호출 프레임을 공유하지 않는다. 서로 다른 레벨에 같은 ID가 있어도 현재 레벨만 읽는다. 변수에 복사한 원시값의 수명은 기존 게임/레벨/엔티티 범위를 따른다.

물리/애니메이션 단계와 변환 행동에서 캐시를 무효화하고 필요한 시점에 최종 행렬을 계산한다. 같은 상태에서 속성을 여러 번 읽는다고 전체 액터 행렬을 매번 재계산하지 않는다. 표시·충돌·컴포넌트 값도 행동 직후의 상태를 읽는다.

`VibeBehavior.create(scene, perform, projectFunctions=[], readProperty)`의 선택적 콜백을 사용한다. 속성을 쓰지 않는 기존 호출은 호환된다. 속성을 읽는데 콜백이 없으면 오류다. 속성 노드와 target 노드는 기존 깊이 8·노드 64·틱 2,048 예산에 각각 포함한다. target은 한 번 평가하고 and/or 단락 평가에서 건너뛴 속성은 조회하지 않는다. 숫자는 유한 ±1,000,000·문자열은 160자 한도를 유지한다.

## 인수 및 리뷰 범위

1. 고정 액터·event.actor·레벨/공용 함수 인자에서 타입별 조회를 만들고 중첩 계산·호출·조건·반환·신호·동적 행동에 연결한다. 모든 AST 위치와 requires만 있는 정의의 형식 승격을 검사한다.
2. 부모 회전/비균일 크기/기울어짐·동적 자식·컨트롤러 방향·수정 애니메이션·오프셋 본체의 최종 변환/속도를 수학적 기대값 및 렌더/물리 상태와 대조한다.
3. 이동/회전/표시/충돌 직후 조회, 정적 본체·render 없는 엔티티·수집 숨김, 행렬 캐시 무효화와 단락 평가를 검사한다.
4. 필요 기능의 정의/호출/전이·누락/삭제·알 수 없는 ID·추가 필드/null·타입·깊이/노드/예산·비유한 결과 오류에서 원본과 UI 초안을 보존한다.
5. 공용 함수만 새 문법일 때 호출 레벨의 이전 형식 유지, 기존 1~8 무변경, 구 1.11 거부, 저장·자동 저장·undo/redo·재방문·같은 ID의 다른 레벨·재시작을 검사한다.
6. 양쪽 실제 네이티브 값/인자 폼, 최종 호스트 IPC, 세 대상 내보내기와 실행 가능한 최종 게임에서 같은 의미를 확인한다. Wine·교차 빌드와 실제 장치 검증을 구별한다.
7. 앱 내 진입점·카탈로그 라벨/단위·웹/네이티브 도움말·버전·소스/helper/템플릿/배포물을 맞추고 코드·기획 독립 리뷰의 발견과 재검증을 기록한다.

## 예제와 검증 기록

[속성 실험실 프로젝트](../examples/Property-Lab.vibereal.json)는 문 이동 전후 조회, 낙하 속력, 같은 ID를 가진 다른 레벨의 현재값과 왕복·재시작을 보여 준다. [macOS 게임](../examples/Property-Lab-macOS.zip) · [Windows x64](../examples/Property-Lab-Windows-x64.exe) · [Windows ARM64](../examples/Property-Lab-Windows-ARM64.exe)

Go·JS 검증과 실행, 양쪽 네이티브 값/인자 폼, 최종 호스트 파이프, 세 대상 내보내기 및 실행 가능한 게임을 검사했다. 공용 정의만 새 문법을 쓸 때 호출 레벨 8·행동 4 보존, 구 1.11의 형식 9 거부, 저장·자동 저장·undo/redo·오류 후 원본 보존도 확인했다. Apple Silicon 실행과 Wine x64 실행은 실제 Intel Mac·Windows 장치 검증을 대신하지 않는다. 상세 시나리오·로그·미확인 범위는 [배포 검증](VERIFICATION.ko.md)을 따른다.
