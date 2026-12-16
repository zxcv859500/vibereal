# 사용자 정의 데이터 컴포넌트 계약

선언·행동·AI patch를 한 runnable project에 연결한 검사 예제는 [행동·컴포넌트·AI 작성 예제](AUTHORING-EXAMPLES.ko.md)와 `examples/Authoring-Contracts.vibereal.json`을 참고한다.

## 목적과 현재 구현

CORE-02의 일반 엔티티는 `render`·`collider`·`trigger`·`controller` 내장 컴포넌트와 재사용 가능한 사용자 데이터 타입을 저장할 수 있다. 사용자 정의 타입은 기존 bounded `LogicTypeDescriptor`의 record를 사용한다. 이 데이터는 임의 코드나 새 엔진 권한을 추가하지 않는다. 별도 내장 `gameplay` 컴포넌트는 project format 17에서 닫힌 `collectible`·`hazard`·`exit` 역할만 지정하며 기존 게임 모드 경로에 연결한다.

최신 개발본에는 Go 프로젝트 모델·검증·저장, JavaScript 런타임 검증, AI의 선언된 타입 값 편집, Mac/Windows 네이티브 작성 경로와 revision-bound host IPC가 연결되어 있다. 네이티브 정의 창은 단순 record 필드를 폼으로 작성하고, 엔티티 값과 중첩 descriptor에는 JSON 입력을 제공한다. Linux Go/Node 회귀는 통과했으며 AppKit/Win32 빌드와 GUI 인수는 Linux에서 확인하지 않았다. 상세 결과는 [CORE-02 통합 검증](verification/core02-user-component-project17-integration-linux-20261205/summary.json)에 기록한다.

네이티브 타입 정의 창은 필드 ID·종류·초기값을 한 줄씩 추가·수정·삭제하는 폼을 제공한다. 폼은 boolean/number/string과 이 세 scalar를 값으로 갖는 배열·맵을 작성한다. 중첩 record와 더 복잡한 descriptor가 이미 있는 타입은 고급 JSON 편집 경로에서 보존·수정한다. 새 단순 타입은 첫 string 필드로 시작하며 이름·종류·JSON 초기값을 바꿀 수 있다. 필드의 기본값은 선언 초기값에도 사용된다. 저장 요청은 기존 `componentTypesSet` revision을 사용하며 호스트가 프로젝트 전체 선언과 모든 인스턴스를 원자적으로 다시 검증한다. 기존 값과 호환되지 않는 schema 변경은 거절되므로, 타입 변경 전에 사용처를 함께 맞춰야 한다.

두 네이티브 정의 창의 작성 도움말은 기본 폼의 scalar/배열/맵 예시, 항목·정의 크기 한도, 기존 인스턴스가 새 초기값으로 자동 변환되지 않는다는 점을 설명한다. 저장이 기존 값·프리팹과 호환되지 않아 거절되면 각 사용처의 값을 맞추거나 해당 컴포넌트를 제거한 뒤 다시 적용한다. revision이 오래된 경우에는 창을 닫을 때 미적용 초안이 사라지므로, 필요한 내용을 별도 메모에 보관한 뒤 최신 프로젝트에서 다시 연다.

## 저장 형식

- 프로젝트 본문 형식 1–13은 기존 계약을 유지하고, 형식 17에서 `componentTypes: []`를 필수로 둔다. 파일 봉투 형식 14(출시 설정), 15(게임 식별 정보), 16(패키지 런타임)는 프로젝트 본문 버전으로 사용할 수 없다. 14–16 본문 버전과 중첩 봉투를 거부하는 Go 회귀가 있다.
- 타입 선언은 `{id,name,typeSchema,initial}`이다. `typeSchema`의 최상위는 기존 descriptor v1의 `record`여야 하며 `initial`은 전체 descriptor 값이어야 한다.
- 해당 프로젝트 형식에서 내장으로 예약된 키와 충돌하지 않는 타입 ID를 선언한다. `light`와 `animation`은 형식 30부터 예약된다. 형식 17–29 프로젝트는 두 ID를 가진 기존 사용자 타입을 읽고 저장할 수 있다. 형식 30 기능을 쓰기 전에 충돌하는 사용자 타입 ID를 바꾸고 인스턴스를 함께 이전해야 한다. 일반 엔티티의 값은 `components.custom[typeID]` 아래에 둔다. 예: `components.custom.health = {current:100, maximum:100}`.
- 선언은 프로젝트 전체에서 공유된다. 기존 엔티티·프리팹 인스턴스가 사용하는 타입을 삭제하거나 호환되지 않게 바꾸면 저장을 거부한다. 프로젝트 저장·내보내기·런타임 봉투와 콘텐츠 지문에 선언 및 값을 포함한다.
- 사용자 정의 값은 행동 수식에서 직접 읽거나 수정할 수 없다. 이 단계는 편집 가능한 데이터 계약이며 행동 런타임 확장은 별도 형식 변경으로 다룬다.

## 검증과 예산

- 프로젝트당 최대 32개 타입, 정의 JSON 최대 1 MiB, descriptor 깊이 8·노드 2,048·record field 32 제한을 적용한다.
- 초기값과 인스턴스 값은 JSON UTF-8 256 KiB 이하이며 descriptor에 따라 strict 검증한다. 중복/알 수 없는 키, 누락/null 필드, 잘못된 타입과 actor 참조를 거부한다.
- 엔티티 하나에는 최대 16개 사용자 타입을 둘 수 있고 값의 합은 512 KiB 이하이다. 프로젝트 전체 사용자 값은 16 MiB 이하이다.
- 정의 저장은 프로젝트 revision을 요구하고, 기존 모든 사용처가 새 registry로 검증된 뒤 한 번에 커밋한다. 값 저장도 같은 revision 확인과 host strict validation을 거친다.
- AI는 이미 선언된 ID와 전체 record 값만 수정할 수 있다. AI 응답은 프로젝트 정의를 만들거나 바꿀 수 없고 사용자 스크립트 실행도 허용하지 않는다.

## 구현 순서와 남은 인수

1. **모델·저장 계약 — 구현 및 Linux 검증:** 형식 17, envelope/core 버전 경계, strict definition/value 검증, 저장·복원·프리팹·콘텐츠 fingerprint 경로를 연결했다.
2. **JS parity — 구현 및 Node 검증:** 작성 문맥과 인스턴스를 같은 선언으로 검사하고 형식 14–16을 거부한다.
3. **AI·작성 경로 — Linux 검증 완료, OS 인수 대기:** AI는 선언된 값만 허용한다. Mac/Windows project-level 정의 편집기는 scalar record field를 필드 단위 폼으로 작성하고, 중첩 descriptor의 고급 JSON 경로를 유지한다. entity-level 값 편집은 JSON 입력이다. 운영체제별 실제 컴파일·GUI 조작 인수는 별도다.
4. **호환성 — Linux 코드 경계 검증:** 이전 형식은 사용자 정의 키를 허용하지 않고 유지한다. 프로젝트 정의를 삭제할 때 dangling instance를 만들지 않는다. 내장 액터 8종 및 모드 3개의 암묵적 동작을 데이터 기반 모델로 완전히 일반화하는 일은 아직 남아 있다.

## 내장 actor·mode 일반화 계획

기존 장면을 새 런타임 계약으로 바꾸는 동안 저장 파일을 조용히 재작성하지 않는다. 구형 actor와 mode는 읽기 전용 compatibility alias로 보존하고, 일반화된 내용은 새 프로젝트 형식의 명시적인 component·behavior 값으로 저장한다.

| 단계 | 범위 | 완료 기준 |
| --- | --- | --- |
| CORE-02A | 내장 actor preset | `player`, `crystal`, `tree`, `rock`, `gate`, `platform`, `hazard`, `lamp` 각각의 기본 표시·물리·감지·조작 값을 bounded profile로 정의한다. Go·JavaScript·AI·네이티브 작성 catalog가 같은 profile을 사용한다. 옛 JSON은 기존 의미로 읽고, 명시적 변환만 ID·변환·물리값·포탈 연결을 보존하며 `entity`+components로 만든다. |
| CORE-02B | actor 의미 component | project format 17의 닫힌 `gameplay.role` enum을 generic entity에 저장하고 scene/mode/portal/savegame/prefab/AI 경로가 Go와 JS의 같은 역할 helper를 사용한다. 네이티브 편집기는 17에서만 이 컴포넌트를 노출한다. 기존 actor type은 저장 형식 그대로 읽고 같은 role adapter로 기존 동작을 재현한다. |
| CORE-02C | 세 built-in mode | `collect`·`race`·`survive`의 기존 의미를 Go/JS 공용 preset v1로 고정한다. 새 저장은 `rules.presetVersion:1`과 scene format 13을 사용하고, 이 속성이 없는 legacy mode는 v1 alias로 읽는다. `custom`에는 preset version을 허용하지 않는다. |
| CORE-02D | 제작·플랫폼 인수 | goal/time 편집과 내장 mode 선택을 포함한 작성 흐름, AI/native catalog, prefab·savegame·fingerprint 호환을 확인한다. 실제 Mac/Windows authoring build·GUI/GPU 인수는 각 OS에서 수행한다. 다음 preset version을 추가할 때 strict validation·한도·migration을 함께 정한다. |

### 현재 CORE-02A 구현 진척

CORE-02A의 Linux 구현은 여덟 내장 actor 각각에 render shape, 실제 collider 물리값·크기·중심, controller speed/jump, 수집·위험·출구 sensor 범위를 기록한다. Go와 JavaScript profile을 구조 비교하고 browser runtime의 기본 collider·legacy interaction 범위가 profile 값을 사용한다. 같은 profile table을 AI prompt와 native component catalog payload에 전달한다. 기존 actor ID와 legacy JSON은 자동으로 바꾸지 않는다.

선택한 legacy actor는 명시적 `convertActor` 명령으로 개별 변환한다. host transaction은 ID·이름·좌표·회전·크기·부모·색·모델·에셋·포탈을 유지하고 강체값은 `collider`, controller·수집·위험·출구 의미는 해당 built-in component로 옮긴 뒤 project format 17로 저장한다. undo/redo를 지원하며 prefab instance member는 연결 해제 뒤 변환하도록 거절한다. Go normal/race 표적 검사, `go vet`, Node 523/523과 legacy/generic runtime parity가 통과했다. [최신 CORE-02A 검증·해시·한계](verification/core02a-full-profile-conversion-linux-20261206/summary.json).

이 Linux 검증은 AppKit/Win32 native build, 메뉴 실제 조작, GPU 및 packaged app 수용을 완료 처리하지 않는다. 이 환경에 Xcode/AppKit과 Windows GUI toolchain이 없으므로 실제 macOS/Windows build·GUI/GPU 인수가 남아 있다. CORE-02C는 세 built-in mode의 v1 정책을 고정하고 legacy와 versioned 저장의 parity를 검사했다. 기존 제품에는 goal/time 편집과 v1 선택 surface가 있고 AI/native catalog도 source 수준으로 연결됐다. CORE-02D는 이 입력의 host persistence handoff를 Linux에서 검사했으며 실제 OS 조작은 아직 인수하지 않았다. 메뉴 실제 조작, GPU 및 packaged app 수용을 완료 처리하지 않는다. 이 환경에 Xcode/AppKit과 Windows GUI toolchain이 없으므로 실제 macOS/Windows build·GUI/GPU 인수가 남아 있다. CORE-02C는 세 built-in mode의 v1 정책을 고정하고 legacy와 versioned 저장의 parity를 검사했다. 제품 내 goal/time 편집, v1 선택, AI/native catalog 연결은 source 수준으로 이어져 있으며 preset 정책 편집과 OS별 실제 조작은 CORE-02D 인수에 남는다.

### CORE-02B gameplay role adapter 진척

`components.gameplay.role`은 `collectible`, `hazard`, `exit`만 받으며 프로젝트 형식 17에 저장한다. Go와 JavaScript validation·mode 목표/출구 계산·시뮬레이션·체크포인트·교차 레벨 및 prefab portal 검증·브라우저 편집/자연어 명령에서 generic entity 역할을 처리한다. Go project promotion은 역할 데이터가 있으면 format 17과 빈 `componentTypes` 배열을 만든다. AI와 Mac/Windows native forms는 shared component catalog를 사용하고, native forms는 format 17에서만 역할 편집을 보여 준다. legacy actor ID와 JSON은 바꾸지 않았다. Linux에서 Node 521/521, Go 표적 normal/race, `go vet`가 통과했다. [CORE-02B 증거](verification/core02b-gameplay-roles-linux-20261206/summary.json).

CORE-02B는 기존 `collect`·`race`·`survive`의 내장 동작을 generic 역할에도 연결한 단계다. 새로운 사용자 정의 이벤트나 행동 권한은 추가하지 않았다. CORE-02C는 preset version 1을 추가했고 CORE-02D는 browser/native/AI mode handoff persistence를 Linux에서 검사했다. Xcode/AppKit·Win32 빌드, GUI/GPU 인수는 남아 있다.·`race`·`survive`의 내장 동작을 generic 역할에도 연결한 단계다. 새로운 사용자 정의 이벤트나 행동 권한은 추가하지 않았다. CORE-02C는 preset version 1을 추가했으며 CORE-02D 제작 인수와 Xcode/AppKit·Win32 빌드, GUI/GPU 인수는 남아 있다.

### CORE-02C versioned mode preset 진척

`rules.presetVersion`은 built-in `collect`, `race`, `survive`에만 허용하며 현재 저장 가능한 값은 1이다. 새 mode 선택은 이를 명시하고 장면 형식 13으로 승격한다. 기존 규칙은 필드를 추가하지 않은 채 v1 의미를 따른다. `custom`은 `presetVersion`을 가질 수 없으며 알 수 없는 버전은 Go와 JavaScript strict validation에서 거절한다. Go preset table과 JavaScript runtime/catalog를 구조 비교하고 같은 표를 AI/native authoring catalog에 제공한다.

collect v1은 카운트다운이 없고 목표 수집 뒤 출구가 승리시킨다. race v1은 카운트다운이 있고 출구 도착은 승리, 시간 종료는 패배다. survive v1은 카운트다운이 있고 위험물이 장면 속도의 0.46배(0.45~2.0 clamp)로 추적하며 접촉 시 패배, 시간 종료 시 승리한다. survive의 일반 출구는 자동 승리를 만들지 않지만 연결된 portal은 레벨 이동 경로로 동작한다. 해당 정책은 브라우저 runtime과 timer/portal 표시가 사용한다. format 13은 장면 형식 변경이며 프로젝트 본문 형식 17에 새로운 필드를 추가하지 않는다. savegame content fingerprint는 scene version 13을 허용한다.

Linux에서 legacy↔v1 골든 parity와 format13 savegame projection을 검사한다. [CORE-02C 검증 요약](verification/core02c-mode-presets-linux-20261206/summary.json)은 전체 Node/Go/vet/race 실행, 현재 native template에 필요한 리소스가 빠져 생긴 artifact-bound test 제한, 실제 플랫폼 인수 범위를 기록한다. 새 Mac/Windows 템플릿 리소스 재생성과 실제 AppKit/Win32 build·GUI/GPU 인수는 해당 OS에서 해야 한다.

### CORE-02D mode authoring source handoff 진척

웹 editor와 Mac/Windows native project inspector가 built-in mode, 수집 목표, 제한 시간을 편집한다. browser mode field는 새 built-in 선택 때 v1을 쓰고 custom에서 제거한다. Mac `Studio.m`과 Windows `main.cpp`는 mode/goal/seconds를 project edit로 보내며 Go host가 동일 transaction으로 preset version과 scene format13을 기록한다. AI patch도 같은 rules helper를 거치고, legacy rules의 timer-only update는 versionless JSON을 그대로 보존한다. 새 user-defined policy schema는 이 작업에서 추가하지 않는다.

Linux Go 표적/ race 테스트에서 native project edit를 저장·재열기하고 custom 전환이 preset field를 제거하며 AI mode patch가 v1을 기록하는 경로를 확인했다. 실제 Xcode/AppKit/Win32 native build·메뉴 조작·GPU/device acceptance는 해당 OS가 필요하다. [CORE-02D 근거](verification/core02d-mode-authoring-linux-20261206/summary.json).

각 단계에서 이전 프로젝트의 open/save 왕복과 현재 내보내기 제한을 회귀한다. 프로필이나 component 값을 단순히 새 필드에 복사한 결과는 동작 일반화로 보지 않는다. AppKit/Win32 실제 GUI와 GPU/package 인수는 Linux 검증과 별도로 처리한다.

## 검증 기록

[통합 검증 요약](verification/core02-user-component-project17-integration-linux-20261205/summary.json)에는 소스 해시, normal/race/gameplayer Go, Node, `go vet`, 전체 Go 패키지의 제한과 확인하지 못한 플랫폼을 기록한다. Linux 결과는 실제 Mac/Windows GUI·GPU 또는 live AI provider 인수를 대신하지 않는다. live provider generation은 자격 증명이 연결된 환경에서 별도 확인한다.
