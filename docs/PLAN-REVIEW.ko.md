# 제품 기획 리뷰 기록

## QA-02 작업 단위 PR 진행 절차 정정 · 2026년 12월 6일

PR #13은 작업 단위별 PR이 아니라 여러 구현 마일스톤을 누적한 PR이다(최신 감사 시점 41 commits, 949 files). 따라서 질문에 대한 답은 “아직 아니다”다. 현재 head의 제출 리뷰·GitHub workflow/status 결과는 없다. 최신 head의 Linux quota-free 전체 실행은 29/29 명령 통과했고 artifact 기반 Mac/Windows 테스트 4개는 명시 제외했다. 이 PR의 범위가 병합되거나 별도 단위 PR로 정리되기 전까지 다음 기능 작업을 시작하지 않는다. 앞으로는 한 작업 단위마다 독립 PR을 만들고 검증·리뷰·병합을 마친 뒤 다음으로 이동한다. [PR 상태·범위·실행 근거](verification/qa02-pr-work-unit-gate-20261206/summary.json). 작성자 self-review이며 독립 리뷰어는 참여하지 않았다.

## QA-02 fresh editor 첫 프로젝트 open/save 경계 · 2026년 12월 6일

새 편집기는 기본 템플릿을 메모리에 준비한 뒤 첫 프로젝트 파일이 아직 없을 수 있다. 그 상태에서 제작자가 프로젝트를 열거나 처음 저장할 때 기존 저장 파일이 삭제된 것으로 오해해 막지 않도록 수정했다. 반대로 이전 `storedRevision`이 있으면 파일 소실과 외부 revision 변경은 계속 거절한다. 미저장 starter는 복구 세대로 보관하지 않는다. 실제 editor/child pipe로 예제·수정·저장·재시작·복구 경로를 확인했다. 표적 Go normal/race, vet, build와 최신 전체 suite 29개 명령이 통과했다. [근거·제한](verification/qa02-pr13-first-open-fix-20261206/summary.json). 작성자 self-review이며 독립 리뷰어는 참여하지 않았다.

## QA-02 작업 단위 PR과 병합 게이트 · 2026년 12월 6일

PR #13의 실제 범위와 GitHub 상태를 확인했다. 39개 커밋·948개 파일을 포함하고 첫 변경 커밋도 695개 파일을 바꾼 대량 커밋이라, 현재 PR은 작업 단위별 검토물이 아니다. `mergeable=true`는 충돌이 없다는 뜻이며 제출 리뷰나 검증 승인을 뜻하지 않는다. 현 head `56fcf90`에는 GitHub 리뷰·workflow/status가 없고, 전체 quota-free suite는 더 이른 `134d9d3` snapshot에서 통과했다. 그래서 다음 제품 단위는 PR #13이 병합되거나 범위가 별도 단위 PR들로 정리되기 전까지 시작하지 않는다. 이후에는 작업 단위별 PR 하나씩 검증·리뷰·병합 후 진행한다. [상태·범위·근거](verification/qa02-pr-work-unit-gate-20261206/summary.json). 이 기획 검토는 작성자 self-review이며 독립 리뷰어는 참여하지 않았다.

## PHYS-02 키네마틱 component collider 제작 slice · 2026년 12월 6일

제작자는 컴포넌트 collider의 종류에서 키네마틱을 선택해 authored move/rotate와 timeline 보간을 동적 접촉 발판으로 사용할 수 있다. 질량은 0으로 동작하고 controller는 계속 dynamic collider를 요구한다. AI schema, component catalog, 속성·timeline 계약, 웹 설명서를 맞췄다. 비균일 부모 아래 비강체 변형은 실제 운동 발판처럼 밀지 않고 collider를 재구성해 authored pose를 따라간다. 이 한계는 설명서와 코드 주석에서 드러낸다.

Linux 검증은 새 접촉·checkpoint restore 경로와 native source contract까지만 포함한다. 현재 환경에는 xcrun/clang++/MinGW가 없어 Mac/Windows editor에서 선택 UI와 GPU 표시를 조작하지 않았고 native acceptance로 표시하지 않는다. PHYS-02에는 compound/static mesh authoring, renderless 영역의 중심/크기/부모 변환 gizmo와 실제 충돌·감지 결과 대조가 남는다. [근거와 제한](verification/phys02-kinematic-linux-20261206/summary.json). 작성자 기획 self-review이며 독립 리뷰어는 참여하지 않았다.

## PHYS-02 캡슐 영역 제작 slice와 남은 미리보기 · 2026년 12월 6일

현재 제작자는 collider와 trigger에 Y축 capsule을 선택하고 X/Z 지름·Y 전체 길이를 검증받으며, 플레이 중에는 동일 Cannon convex 근사로 접촉·trigger 결과를 얻는다. 기존 component editor의 크기/offset fields를 사용하고 웹·Mac·Windows·prefab 선택자를 추가했다. Linux 결과와 실제 플랫폼 인수의 구분은 [검증 근거](verification/phys02-capsule-linux-20261206/summary.json)에 둔다.

이 slice는 복합·정적 메시·키네마틱 body를 제공하지 않고, renderless entity의 충돌·감지 영역 중심/크기/부모 변환 뷰포트 preview도 아직 없다. 따라서 PHYS-02 전체 상태는 진행 중이며 source-selector 확인을 native GUI 수용으로 계산하지 않는다. 작성자 기획 self-review이며 독립 리뷰어는 참여하지 않았다.

## PHYS-01 행동 10 겹침 질의 범위 · 2026년 12월 6일

제작자는 두 기존 물리 액터의 현재 box/sphere 형상이 겹치는지를 식·규칙·상태 머신 행동에서 읽을 수 있다. 기능은 프로젝트 형식 13, 장면 형식 12, 행동 형식 10에서 사용하고 두 대상에 collider/controller body가 필요하다. 양방향 group/mask 거부, 꺼진 충돌, inactive·detached 대상은 false이며, 충돌이 켜진 동일 본체 두 번은 true다. 질의는 단발 boolean 읽기라 trigger/contact 이벤트나 형상 편집을 대신하지 않는다.

Node 사례는 상자/구 접촉·분리·필터·자기 질의·비활성/분리를 확인하고, 별도 Goja compile 실행은 언어 경로를 확인한다. AI 스키마가 규칙, FSM, `forEach` 중첩 위치 모두에 표현식을 내보내는지와 Mac/Windows 편집기의 버전 승격 계약도 점검했다. Linux 결과는 [근거·로그·해시](verification/phys01-shape-overlap-linux-20261206/summary.json)에 기록했다. Native GUI 폼/IME, Mac·Windows GPU/패키지와 지원 기기 인수는 해당 OS 환경에서 계속해야 한다. 작성자 기획 self-review이며 독립 검토는 없다.

## CORE-02D mode authoring visibility · 2026년 12월 6일

제작자가 선택할 수 있는 표면은 현재 built-in `collect`/`race`/`survive`/`custom`, collection goal, time limit이다. Web editor와 두 native inspector에 같은 입력이 있고, mode의 내부 preset 버전은 사용자가 직접 편집할 JSON 필드가 아니다. 새 built-in selection은 version1로 고정하고 custom 전환은 이를 지운다. AI가 mode를 바꿔도 같은 host contract를 따른다.

Linux에서 이 입력 경로의 persistence·format promotion·legacy timer preservation을 테스트했다. 플랫폼별 GUI/IME/GPU 수용은 source inspection만으로 완료 처리하지 않고 Mac/Windows 실기기에서 확인한다. [증거](verification/core02d-mode-authoring-linux-20261206/summary.json). 작성자 기획 self-review이며 독립 리뷰는 없다.

## CORE-02C versioned mode preset 범위 · 2026년 12월 6일

기존 제작자는 내장 mode를 고를 때 같은 수집·시간·출구·위험 동작을 얻고, 이미 저장된 mode는 속성 추가나 format 변경 없이 그 동작을 유지한다. 새 저장은 scene format13에 preset v1을 명시해 향후 버전과 구분한다. browser command/editor와 host의 AI/native catalog에 같은 contract가 보이며 `custom`은 별도 behavior 경로를 사용한다. 골든 parity는 collect의 goal/gate/win, race의 gate/timeout, survive의 chase/contact/timeout을 검사한다.

Linux에서 full Go suite는 현재 OS template resource에 의존하는 세 native export test group을 제외하고 통과했다. 새 format13을 savegame fingerprint가 허용하도록 누락 allowlist도 고쳐 검사했다. 제품 내 preset 정책을 편집/추가하는 전용 UX와 actual AppKit/Win32 build·GUI/GPU acceptance는 완료하지 않는다. native template failure와 정확한 범위는 [CORE-02C evidence](verification/core02c-mode-presets-linux-20261206/summary.json)에 기록한다. 작성자 기획 self-review이며 독립 리뷰는 없다.

## CORE-02B gameplay role adapter 범위 · 2026년 12월 6일

project format 17에서만 허용하는 닫힌 role component로 generic entity가 built-in collect/survive/exit 경로를 이용한다. 이는 CORE-02B의 역할 adapter를 충족하지만 CORE-02 전체 완료는 아니다. 사용자 지정 trigger/action이나 공통 versioned mode contract는 추가하지 않았으므로 CORE-02C가 계속 필요하며, 02A의 전체 actor profile과 명시적 마이그레이션도 남아 있다. Linux evidence는 Go normal/race, vet 및 Node 520개를 포함하고 native OS build·GUI/GPU는 수용하지 않는다. [계획·검증 증거](verification/core02b-gameplay-roles-linux-20261206/summary.json). 작성자 기획 검토이며 독립 검토는 없다.

## CORE-02A profile 단계의 경계 · 2026년 12월 6일

legacy actor role을 profile로 중앙화한 Linux 표적 단계는 ID와 저장 형식을 그대로 두면서 Go/JS의 controller·collectible·exit·hazard 판정 및 강체 기본 모양을 정렬한다. 이는 profile 역할 마이그레이션의 기반만 마련한다. crystal 수집, hazard 이동, portal/exit, controller 이동을 generic components에서 그대로 재현하는 변환 기능은 아직 없으므로 CORE-02A 완료나 CORE-02 전체 완료로 세지 않는다. semantic component adapter와 common mode preset은 CORE-02B/C에서 따로 구현하고 golden scene parity를 검사한다. [현재 결과와 검증 범위](verification/core02a-actor-role-profiles-linux-20261206/summary.json). 작성자 기획 검토이며 독립 검토는 없다.

## QA-02 PR 완료 상태와 대화 트리거 · 2026년 12월 6일

현재 PR #12는 이미 병합됐고 연결된 workflow는 실패 결론으로 종료됐다. 열린 PR이 없으며 현재 dirty checkout에는 `pull_request` 실행이 연결되지 않았다. 이번에 확인한 GitHub/automation API는 완료 상태를 읽을 수 있지만 webhook schema 또는 현재 대화의 wakeup endpoint를 노출하지 않는다. 따라서 완료 감시 결과 JSON과 대화 재개를 같은 기능으로 문서화하지 않는다. [live 상태·한계](verification/qa02-pr-status-20261206/summary.json). 작성자 리뷰이며 독립 검토는 없다.

## QA-02 quota-free 검증과 남은 외부 경로 · 2026년 12월 6일

Actions quota를 소비하지 않고 최신 개발 트리를 검사하기 위해 Docker Linux runner와 tmpfs host-local fallback을 확인했다. 이번 전체 host-local 실행은 29개 명령 중 28개가 통과했고, 남은 검사 harness의 tmpfs 경로 오류를 수정해 113개 관련 확인을 통과했다. 전체 runner 재실행은 아직 없어 이 실행은 완전한 PASS로 기록하지 않는다. 현재 Docker VFS는 이미지 설치를 시작할 여유 디스크가 부족해 테스트가 시작되지 않았고, local fallback은 quota-free Linux 검증 경로로 사용할 수 있다. 저장소 외부의 PR status publisher·Codex 대화 wakeup을 Docker 단독으로 제공하지 않으며 별도 호스트와 인증/지원 이벤트 연결이 필요하다. macOS/Windows 패키지·GUI/GPU 인수도 Linux 결과와 분리한다. [증거·범위·제약](verification/qa02-quota-free-followup-20261206/summary.json). 작성자 기획 리뷰이며 독립 리뷰는 아니다.

## CORE-02 사용자 정의 컴포넌트 제작 흐름 · 2026년 12월 5일

제작자는 프로젝트 메뉴에서 타입 정의 배열을 JSON으로 편집하고, 일반 엔티티의 컴포넌트 목록에서 선언 타입을 골라 전체 record 값을 JSON으로 편집한다. 프로젝트 수준 정의 변경과 엔티티 값 변경은 열린 project revision과 묶어 host에서 검증·저장한다. 이전 형식 프로젝트는 타입 편집 저장 시 17로 승격되며 14–16은 파일 봉투 전용이다. AI는 기존 정의의 값을 설정할 수 있지만 정의 생성/변경은 하지 않는다. 사용자가 타입을 제거하거나 바꿔 기존 entity/prefab 값을 무효화하면 저장이 거절된다.

현재 두 native 진입점은 JSON 편집기여서 필드별 폼이 필요한 비개발자 경험은 다음 UX 개선 후보로 남긴다. 사용자 정의 값은 실행 수식에서 읽거나 쓰지 못하고 데이터 보존 용도로만 제공한다. UI 코드·host 흐름을 source로 연결했지만 AppKit/Win32 실제 빌드와 상호작용은 Linux에서 인수하지 않았다. live AI provider도 자격 증명이 없어 생성 시험은 하지 않았다. 개발 기준은 [설계 계약](COMPONENT-TYPES-DESIGN.ko.md), 실행 근거와 한계는 [검증 요약](verification/core02-user-component-project17-integration-linux-20261205/summary.json)이다. 작성자 기획 리뷰이며 독립 리뷰는 아니다.

## CORE-02 actor 기능 판정 언어 간 일치 · 2026년 12월 5일

속성/행동 작성에서 쓰는 actor capability와 보간 가능성 판단을 Go와 실행 JS에서 같은 규칙으로 유지하도록 162개 조합의 교차 검사를 추가했다. 테스트는 helper 결과의 언어 간 일치만 확인한다. 네이티브 편집기의 사용성·IME/GPU, 실제 프로젝트 전체 일반화, 사용자 컴포넌트 생성은 완료 판정하지 않는다. [검증 근거](verification/core02-component-default-runtime-linux-20261205/summary.json).

## CORE-02 컴포넌트 기본값 일치 범위 · 2026년 12월 5일

폼·AI에 제공하는 네 내장 컴포넌트 기본값은 현재 JS 런타임 validator가 받아들이고 변경 없이 보존해야 한다는 Linux 계약 검사를 추가했다. 네이티브 화면의 입력·도움말·IME 수용, 사용자가 새 컴포넌트를 정의하는 기능, 기존 고정 actor/mode 일반화까지 완료한 것은 아니다. P0 CORE-02는 계속 진행 중이다. [검증 근거](verification/core02-component-default-runtime-linux-20261205/summary.json).

## PROJECT-04 player 슬롯 복구·삭제 인수 범위 · 2026년 12월 5일

Player scope의 수동 복구·삭제는 진행 중 플레이에서 허용하지 않고, 중지 뒤 표시된 index/container revision으로만 처리한다. Linux 회귀는 이전 정상본 복원과 명시 tombstone 및 editor scope 격리를 확인했다. 실제 native 메뉴·창 조작, Mac/Windows 저장소 semantics와 packaged app 인수는 별도이며 export gate는 유지한다. [검증 근거](verification/savegame-player-slot-recovery-linux-20261205/summary.json).

## PROJECT-04 player 저장 재시작 범위 갱신 · 2026년 12월 5일

기존 별도 OS 프로세스 검사는 editor scope만 다뤘으므로 같은 사용자 설정 경로/slot/revision 조건을 player scope에도 추가했다. Linux 표적 회귀에서 editor·player 각각 새 Go test process와 fresh host로 복원했다. 이는 packaged Studio/GamePlayer 종료·재실행 기준, 실제 native 창/GPU 첫 표시, Mac/Windows 파일시스템 잠금·ACL, 템플릿 변환 연결을 대신하지 않는다. PROJECT-04는 진행 중이며 지원 export gate는 그대로 유지한다. [검증 요약](verification/savegame-player-process-restart-linux-20261205/summary.json).

## F5 네이티브 슬롯 공유 모델 · 2026년 12월 4일

공유 model에 이어 macOS 메뉴/별도 창과 Windows 메뉴/owned dialog 소스를 추가했다. 두 화면은 같은 controller packet/receipt 계약과 revision gate를 쓰며, 플레이 중 수동 저장, 중지 중 load/recover/delete, 자동 슬롯 read-only와 초기 이름 안내를 제공한다. 상관된 실패·취소 뒤에는 stale snapshot을 무효화해 새로고침 전까지 슬롯 변경을 막는다. 공유 model 27개, native QA plan 20개, build source/menu/packet 경로 정적 검사가 통과했다. [검증 근거](verification/savegame-native-slot-ui-20261204/summary.json). 이 실행 환경에 Xcode/macOS SDK와 Windows cross compiler가 없어 플랫폼 compile·GUI는 대기 중이다. 실파일 저장 뒤 앱 종료·재시작 복원, live world/UI atomic swap, 배포 player 메뉴, 파일15/UI13 및 export 제한 해제는 완료하지 않았다.

## F5 슬롯 불러오기 완료 receipt · 2026년 12월 4일

슬롯 화면이 비동기 불러오기를 기다릴 수 있도록 요청 ID·revision에 묶인 완료 receipt를 정의했다. `loaded:true`는 child가 restore candidate를 적용하고 첫 host 검증 frame을 보낸 뒤에만 발행한다. 그 전에 시작·frame 검증이 실패하거나 사용자가 취소하면 같은 요청의 notice로 종료한다. 진행 중인 런타임의 임의 `playing` state나 UI ACK만으로 복원 성공을 오인하지 않게 한다. 후속 UI 경로에서 ACK 뒤 receipt가 보류되고 malformed frame은 같은 요청의 최종 실패로 끝남을 확인했다. 이후 완료를 native 수용 경계까지 늦추고, 첫 frame에만 load request ID를 붙여 일치하는 epoch·revision ACK 뒤에 receipt를 발행하도록 Mac/Windows source와 Go controller를 연결했다. [native ACK 검증](verification/savegame-load-native-ack-20261204/summary.json), [host 첫 frame 검증](verification/savegame-load-first-frame-20261204/summary.json), [controller receipt 근거](verification/savegame-load-receipt-20261204/summary.json). 실제 Mac/Windows compile·GPU/GUI 인수, packaged Studio/GamePlayer 종료·재실행, live resource replacement와 파일15/UI13·export 제한은 남아 있다. Player-scope backend와 native menu source는 후속 단계에서 연결했다.

## F4 별도 OS 프로세스의 저장 파일 복원 · 2026년 12월 4일

Linux 표적 검사는 controller가 저장한 editor slot을 실제 temporary user-config 경로에서 새 OS test process가 다시 열고 fresh engine host에서 복원할 수 있음을 확인했다. 검사는 새 logical session, 저장된 level/generation과 첫 host-validated frame을 대조한다. packaged Studio GUI를 종료·재실행하는 사용자 인수, native renderer/UI resource swap, Mac/Windows 지원 장치 검증은 남아 있다. [검증 요약](verification/savegame-process-restart-20261204/summary.json).

## 세이브 설정 draft model 범위 · 2026년 12월 4일

세이브 설정 폼을 macOS와 Windows 앱 소스에 별도 메뉴로 추가했다. 저장 활성화·양의 uint32 데이터 버전·게임 ID 확인·별도 ID 분기를 제공하되, 파일15/UI13 플레이나 내보내기는 가능하다고 표시하지 않는다. 저장된 값을 보존하는 분기는 편집 중 draft가 없을 때만 가능하며 오래된 revision·실패 응답은 입력을 보존한다. 새 프로젝트 ID 자동 부여, 슬롯 UI·저장·이어 하기, 두 OS 실제 빌드·접근성 인수는 남아 있다. [범위·검증](verification/savegame-native-settings-20261204/summary.json).

## F4 편집기 슬롯 복구·삭제 명령 · 2026년 12월 4일

편집기 관리 명령으로 표시된 index revision의 복구/삭제만 허용한다. 복구는 선택한 이전 container revision도 확인하며 삭제는 tombstone을 남겨 이전 정상본을 자동 로드하지 않으면서 명시 복구 후보를 보존한다. 두 명령은 editor scope에서만 동작하고 요청 상관관계·커밋 여부·durability·warning을 반환한다. 네이티브 슬롯 화면, 플레이어 저장, checkpoint 저장/불러오기와 앱 종료 후 복원은 제공하지 않는다. PROJECT-04 인수 기준과 파일15/UI13 실행·내보내기 제한을 유지한다. [검증](verification/savegame-world-ipc-20261204/studio-slot-recovery-delete.log).

## F4 편집기 slot summary 조회 · 2026년 12월 4일

슬롯 UI 전 단계에서 편집기가 수동3/자동1 slot의 빈·정상·손상 status, index CAS revision, current/previous container revision·metadata를 요청형 state 응답으로 읽는다. editor test 저장과 player 저장은 별도 scope다. 이 목록은 checkpoint 본문이나 임의 파일 경로를 노출하지 않고 실행 가능 형식을 만들지 않는다. 표시된 index/backup revision을 요구하는 편집기 복구·삭제 관리 명령도 추가했으며 checkpoint 저장/복원은 하지 않는다. 네이티브 UI 호출, slot checkpoint write/load, 복원 자원 준비와 앱 종료 후 재개는 계속 남는다. 파일15/UI13 플레이·내보내기 제한과 PROJECT-04 첫 완성 기준은 유지한다. [검증](verification/savegame-world-ipc-20261204/studio-slot-inspection.log).

## 저장 checkpoint에서 active/visited order 도출 · 2026년 12월 4일

앱이 다시 열렸을 때의 source of truth는 저장 문서 자체여야 한다. 별도 메모리 목록이나 호출자가 준 순서를 신뢰하지 않고, bounded checkpoint parser에서 ordered identity level IDs와 content hash를 추출해 metadata·현재 프로젝트와 대조한다. parser는 checkpoint section의 게임 상태를 복원하지 않고 fresh child가 최종 의미를 검증한다. 이 단계는 제품 저장 메뉴를 노출하지 않으며 디스크 commit, 실행 중 세계/renderer/UI의 원자 교체, 앱 종료 후 재개를 완료로 표시하지 않는다. PROJECT-04의 실제 두 레벨 슬롯 저장→종료→재개 인수 기준과 file15/UI13 제한은 유지한다. [대상 검증](verification/savegame-world-ipc-20261204/studio-checkpoint-order-admission.log).

## F4 플랫폼 기본 저장소 경로 · 2026년 12월 4일

기본 저장 위치는 제목·프로젝트 scratch·실행 파일과 분리한 OS 사용자 설정 디렉터리다. 편집기 test save와 플레이어 save는 각각 `editor`/`player` scope를 사용한다. 이 단계는 경로 준비/열기 API만 추가하며 저장 슬롯 UI나 게임 실행 지원을 노출하지 않는다. Windows ACL 및 실제 Mac/Windows 파일시스템 인수 전까지 OS 보장을 확대해 말하지 않고, PROJECT-04의 앱 종료 후 실제 재개 기준은 유지한다. [대상 검증](verification/savegame-world-ipc-20261204/summary.json).

## F4 저장 문서 사전 admission · 2026년 12월 4일

복원 전 메타데이터를 현재 save-enabled game ID·요청 slot·콘텐츠 지문·data/runtime version·존재하는 level에 묶는 host builder를 추가했다. current active level이 ordered basis의 첫 항목과 일치해야 bounded child candidate input을 만든다. 현재 data version과 다른 슬롯은 변환표가 없으므로 자동 초기화하지 않고 거절한다. checkpoint는 크기·magic·ASCII만 검사하며 전체 검증과 새 VM 후보 준비는 child가 수행한다. 아직 제품 controller/slot UI에서 호출하지 않으며 파일15/UI13 실행/내보내기를 허용하지 않는다. PROJECT-04의 실제 두 레벨 슬롯 저장→앱 종료→같은 진행 재개 기준을 그대로 둔다. [대상 검증](verification/savegame-world-ipc-20261204/summary.json).

## F3 child restore start 준비 · 2026년 12월 4일

enginechild의 private restore-start는 제품 UI를 노출하지 않고 host API가 선택적으로 넘긴 후보를 새 VM에서 검증해 첫 복원 frame을 만들도록 한다. UI/비UI 양쪽을 실제 checkpoint로 확인하고, `Host.StartLifecycle` 감독 자식 프로세스와 host stream까지 통과하는 대상 검사를 추가했다. 이 기능은 제품 desktop controller에서 아직 호출되지 않으므로 저장·불러오기 버튼이나 메뉴가 생긴 것으로 표시하면 안 된다. 슬롯/디스크 트랜잭션, old/new world와 renderer/UI 자원의 원자 교체, 앱 재시작은 남았다. 파일15/UI13 플레이·내보내기 제한과 PROJECT-04 두 레벨 슬롯 저장→앱 종료→같은 진행 재개 기준을 유지한다.

## F3 호스트 복원 후보 입력 준비 · 2026년 12월 4일

새 host helper는 검사한 원본 프로젝트로 active/visited 레벨의 identity·선언 기준, 컴파일 원본, 새 실행 세션, portal/gate catalog를 묶어 bounded candidate input을 만든다. 실제 IPC 결과가 이 helper를 거쳐 별도 fresh Goja 후보에서 준비되는지 확인했다. 이 작업은 제작 폼이나 플레이어 저장/불러오기 동작을 노출하지 않고 제품 host/controller→child 시작 경로, slot commit, running world/UI 교체도 연결하지 않는다. 파일15/UI13 재생·내보내기 제한과 PROJECT-04 두 레벨 저장→앱 종료→이어 하기 완료 기준은 그대로다.

## F3 private checkpoint IPC와 사용자 기능 경계 · 2026년 12월 4일

`world-checkpoint-v1`은 플레이 중 private CPU capture를 host/child IPC로 전달하는 내부 이정표다. host가 실제 원본에서 도출한 content/catalog 기준과 이전 portal visit의 완전한 identity를 함께 보내고 active child VM에서 여섯 checkpoint section을 읽는다. UI/비UI host 통합 검사를 통과했다. 현재 UI에서 저장/불러오기 동작을 노출하지 않고 슬롯 파일에도 기록하지 않으며, 실행 중 세계나 native 표시 자원을 바꾸거나 앱 종료 후 복원하지 않는다.

후속 F4는 같은 기준으로 전체 candidate VM/resources를 준비하고 disk transaction·slot 및 native world/UI 교체를 원자 확정해야 한다. F5에서 실제 Mac/Windows 앱 종료·재시작·배포된 게임을 인수한다. 이번 IPC는 이 기준을 단축하지 않고 파일15/UI13의 실행·내보내기 제한이나 PROJECT-04 완료 판정을 바꾸지 않는다. 자세한 범위는 [현재 handoff](CLOUD-HANDOFF.ko.md)와 [근거 요약](verification/savegame-world-ipc-20261204/summary.json)에 남겼다.

## 대기 중인 행동 재개와 전체 저장의 경계 · 2026년 12월 3일

종료 후 같은 진행으로 돌아오려면 변수뿐 아니라 대기 중인 함수의 지역 값·다음 행동·타이머 순서를 보존해야 한다. F1은 실제 행동 실행기에서 이 상태를 캡처하고 손실 없는 ASCII 자료로 전달한 뒤, 별도 원본으로 만든 새 실제 인터프리터 후보를 준비해 후속 실행으로 확인하는 단계다. start 보상이나 대기 행동을 준비 중 다시 실행하지 않는다. 저장 자료의 본문을 실행하거나 기존 세계에 일부 상태만 덮어쓰지 않으며, 후보는 전체 세계의 준비가 끝나기 전 공개하지 않는다.

독립 소스 검토를 마쳤고 전체 Node495개(신규11개 포함), 관련 일반·race·gameplayer 각각140개(실패·건너뜀0), vet와 Python packaging16·release16·nativeQA20개를 통과했다. 실제 Go 컴파일·Go JSON 왕복·새 Goja의 하위3개와 부모 검사는 각140개에 포함한다. 최초 fixture 준비 오류와 수정 후 결과는 [검증 요약](verification/savegame-behavior-20261203/summary.json) 및 [근거 아카이브](verification/savegame-behavior-20261203/targeted-evidence.tar.gz)에 구분한다. 행동4MiB·공유16MiB 한도는 저장 후보의 예산이며, 실행 가능한 모든 상태가 항상 저장된다는 보장은 아니다. Python nativeQA는 실제 플랫폼 실행을 대신하지 않는다. 현재 소스의 전체 원격 CI·플랫폼 패키지 대응과 사용자 저장/재개 인수는 완료로 표시하지 않는다.

F2의 물리·Simulation·UI 비공개 전체 후보 준비와 F3 capture IPC, 실제 IPC bundle의 fresh Goja CPU 테스트 후보 준비를 확인했다. active/visited 레벨의 source identity·선언 basis를 체크포인트 순서대로 만드는 helper도 추가했고 실제 비UI IPC 후보 검사에서 직접 사용했다. 관련 basis/runtime 회귀에서 기존 단일 레벨 컴파일 결과와의 일치, 순서·같은 콘텐츠 지문·레벨별 catalog 연결과 잘못된 level list 거절을 검사했다. 다음은 이를 제품 host/controller restore 경로에 연결하고, F4 슬롯과 자원/표시의 원자적 교체, F5 Mac·Windows 실제 앱 종료 후 재개·게임 내보내기를 인수하는 일이다. 첫 완성 판정은 두 레벨 게임의 슬롯 저장→앱 종료→같은 진행 재개로 유지한다. 파일15/UI13 제한·공식 배포 상태·GUI/GPU 인수와 PROJECT-04 완료 기준을 줄이지 않는다. 전체103개 작업은82대기·18진행·3구현 후 검증으로 유지하며 전체 목표는 ACTIVE다.

## 방문 이력 연결과 전체 저장의 경계 · 2026년 12월 3일

같은 플레이 세션의 포털 왕복에서 삭제 출처를 잃지 않는 범위로 검토했다. 이력4MiB와 합계16MiB·witness16,384개·raw node65,536개 한도, partial/구형 누락, timeout의 일반 플레이 유지와 fatal 중단을 구분한다. 신뢰한 본문 대조는 원본 인증이 아니며 capture는 전체 checkpoint가 아니다.

runtime 세 패키지 전체 일반·race·gameplayer 각각630개, studio 관련 일반·race·gameplayer 각각45개(각 실패·건너뜀0), 네 패키지 vet와 전체 Node484개와 실제 UI/비 UI A→B→A·후속 생성·기존 UI10→11 지연 start/보상을 확인했다. [원입력·실패/성공 로그·리뷰](verification/savegame-visit-history-20261203/summary.json)와 [보존 아카이브](verification/savegame-visit-history-20261203/targeted-evidence.tar.gz).

전체 상태·continuation·물리·UI checkpoint, 새 VM·자원 준비와 원자적 교체, 슬롯·앱 종료 후 재개·배포 연결은 남아 있다. 파일15/UI13 제한·포함 실행 파일·공식 배포와 GUI/GPU 인수는 유지하며 전체 목표는 ACTIVE다. 기존103개 행과 PROJECT-04 완료 기준을 유지한다. 이전 PR7/8/9 CI는 최신 인계에서 각 정확한 소스와 독립 검토로 구분한다.

## 선택 레벨의 원본 기준 자료와 전체 체크포인트 경계 · 2026년 12월 3일

실제 원본 컴파일과 identity·선언 helper 사이의 작은 host 준비 경계로 검토했다. API는 한 selected level만 반환하며 실제 두 레벨 helper 검사는 각각 준비한 결과를 명시적으로 합친다. 자동 전체 레벨 수집·방문 이력·슬롯 저장이나 원본 인증을 제공한다고 표시하지 않는다. emitted program 전체와 unreachable authored prefab을 구별하고, Unicode 텍스트는 바꾸지 않고 소비자 조건에 따라 보존하거나 거절한다. [일반·race·gameplayer 각86개·vet와 독립 검토](verification/savegame-basis-20261203/summary.json). Node471개는 이전 PR8 기록이고 이번 Node 재실행은 없다.

다음은 방문 생성 이력, 실행·물리·UI 전체 체크포인트, 새 VM·자원 준비 후 원자적 교체, 실제 슬롯·플레이어, Mac·Windows 종료 후 재개·내보내기 인수 순서다. 전체103개 작업 상태·PROJECT-04 기준과 파일15/UI13 제한은 그대로이며 전체 목표는 ACTIVE다. 이전 PR6 `787f4f5` [전체 CI](verification/savegame-captured-20261203/final-run.json)는 해당 소스의 플랫폼 CPU·패키지 검증이며 현재 변경 또는 GUI/GPU·전체 앱 재개 인수를 대신하지 않는다.

## 한 변수 map의 검증과 전체 저장 범위 · 2026년 12월 3일

한 world/program의 정확한 변수 목록과 값만 준비하는 단계로 검토했다. 삭제된 program을 약하게 가리키는 binding 주소와 실제 값 map의 살아 있는 소유자 요구를 구분한다. -0은 순수 helper에서 보존하며 기존 JSON snapshot·최종 transport를 변경했다고 표시하지 않는다. scalar 문자열과 선언 이름의 Unicode 정책을 구분하고,256KiB envelope/output 및128-key 내부 한도를 계약에 명시했다. [구현·검사·독립 검토](verification/savegame-values-20261203/summary.json). 여러 map의 합격은 전체 설치 예산·레벨 간 game 값·전체 instance 집합의 일치가 아니다. 원본 선언 투영·전체 상태 수집·VM·슬롯·배포와 PROJECT-04·103개 완료 기준을 유지한다.

이전 `d49acb5`의 [전체 CI](verification/savegame-witness-20261203/final-run.json)는 정확한 소스·패키지 대응과 플랫폼 CPU 인수 범위다. 전체 앱 종료 후 이어 하기와 GUI/GPU 인수는 계속 남는다.

## 지속 입력 주소와 전체 상태의 구분 · 2026년 12월 3일

삭제된 프로그램을 향하는 정규 변수·신호 주소를 해당 generation의 원본 선언으로 검사하는 순수 준비 경계로 검토했다. 주소 소유자가 삭제되어도 값이나 실행 문맥을 되살리지 않으며, 변수 값 복원은 별도다. 동일 basis 브랜드는 소유권·자료 연결이며 원본 인증이 아니다. 명시·implicit 신호 namespace, world literal `binding:`과 program 입력 별칭, field별 Unicode 제한 및 새 내부 예산을 개발 계약에 명시했다. [구현·대상 검사·독립 검토](verification/savegame-bindings-20261203/summary.json). 실제 AST/4종 입력 추출·원본/상태 전달·기존 visit 연결, actor/portal·모든 typed 값·전체 checkpoint/VM·슬롯·배포와 PROJECT-04·103개 완료 기준은 유지한다.

이전 identity `224a118`의 [전체 CI](verification/savegame-identity-20261203/final-run.json)는 원본 소스·패키지 대응과 플랫폼 CPU 인수까지만 확인했다. 전체 저장/이어 하기와 GUI/GPU 인수는 계속 남는다.

## raw 후보와 완전 capture의 구분 · 2026년 12월 3일

일반 생성 객체의 actor identity를 준비할 수 있도록 v2를 추가하고 기존 v1을 유지하는 범위로 검토했다. capture 입력1·history1·출력 projection2는 다른 버전이다. 직접 v2의 조건부 witness 집합과 prepareCaptured의 완전 이력을 구분하고, raw에 프로그램/작성 노드 ID를 만들어 붙이지 않는다. 지문 일치·complete·순서 검증은 입력 인증이나 실제 확정 틱 transport가 아니다. [대상 검증과 범위](verification/savegame-captured-20261203/summary.json). 모든 typed 참조·private binding·전체 상태·VM·슬롯·배포 연결과 파일15/UI13 제한, 기존103개 완료 기준은 유지한다.

## 생성 출처의 보존과 누락 표시 · 2026년 12월 3일

현재 세계에서 성공한 생성의 출처를 보존하는 단계로 검토했다. `complete`는 생성 출처 기록의 누락 여부이며 저장 가능이나 전체 확정 틱 상태를 뜻하지 않는다. raw 기록은 알려진 출처지만 기존 program-only identity v1의 raw 지원을 추가한 것은 아니다. 이력 한도는 기존 spawn을 막지 않고 첫 성공 누락부터 불완전으로 표시하며, 기존 방문의 과거를 역산하지 않는다. bindings·외부 부모·변환·현재 상태 전체는 별도 캡처 대상이다. [검증·범위](verification/savegame-witness-20261203/summary.json). 사용자 저장 메뉴·파일15/UI13 실행 지원 및 전체103개 완료 기준은 유지하고 방문 간 이력·모든 typed 상태·후보 VM·호스트/슬롯·배포 연결을 이어간다.

## 객체 참조 후보와 전체 잔여 범위 · 2026년 12월 3일

독립 기획 검토는 작은 게임의 실제 슬롯 저장→앱 종료→동일 진행 재개→Mac·Windows 게임 내보내기를 첫 연결 인수로 두되, 전체23분야·103개 작업과 PROJECT-04 완료 기준을 유지한다. 이번 helper는 프로그램 출처로 설명되는 생성 세대의 내부 후보 검증이며 사용자 저장 화면·공식 지원 한도를 추가하지 않는다. 살아 있는 목록만으로 삭제 이력을 추측하지 않고, 실제 생성 이력 capture/rollback·전체 typed 참조와 private binding·확정 틱 상태·후보 VM·원본/배포 catalog·템플릿·호스트·슬롯·실기기 인수를 순서대로 이어간다. [검증·독립 리뷰와 단계별 인수](verification/savegame-identity-20261203/summary.json). 새 내부 자원 예산과 source/foreign 참조 거절 조건은 개발 계약에 명시하며 파일15/UI13 제한을 유지한다.

## 세이브게임 실행 위치 연결 · 2026년 12월 3일

제작자가 종료 후 이어 하려면 컴파일 출처뿐 아니라 현재 실행 중인 함수·분기 위치가 필요하다. 이번 단계는 내부 출처 보존이며 새 저장/불러오기 화면이나 실행 지원을 제공하지 않는다. 구형 행동 의미·입력/대기 순서·타이틀/정지 상태를 유지하고 UI13/파일15 제한과 전체103개 완료 기준을 그대로 둔다. 다음 순서는 객체 세대·삭제 참조의 순수 후보 검증과 전체 checkpoint·새 VM 후보 복원이며, 플레이어 복원 전에 배포 catalog 전달도 완료해야 한다. [검사·리뷰 근거](verification/savegame-execution-20261203/summary.json). 후속 `9611df3`의 [전체 CI](verification/savegame-execution-20261203/final-run.json)도 통과했으며 같은 소스의 원로그·패키지 대응을 독립 검증했다. 이후 소스의 CI와 GUI/GPU·지원 기기 인수는 별도다.

## 컴파일 출처 기반 구현 · 2026년 12월 3일 · 대상 검증 완료

로드맵의 다음 PROJECT-04 단계로 원본 문서·지문·컴파일 출력과 작성 출처를 함께 만드는 준비 API를 구현했다. 내부 번호의 영속 사용을 피하고 정적 배치의 재정의/삭제 후 실제 본문, 동적 프로그램/노드, 공용 함수와 UI 루트를 구분한다. 기존 사용자 화면·기본값·실행 가능 형식·wire는 바꾸지 않으며 전체 이어 하기 완료 기준을 줄이지 않는다.

독립 설계 리뷰에서 선택 레벨의 출력이 같아도 다른 레벨·미사용 자료 변경으로 원본 지문이 달라질 수 있음을 확인해 콘텐츠 지문·레벨·catalog를 함께 결부했다. envelope3의 구형 world 문법과 UI 문법 혼합, resolver의 암시적 참조와 실제 선언, 정적 배치의 override 이후 본문을 구분한다. 본문 위치는 실제 emitted 분기 배열의 구조 정보이며 실행 스택·타이머·세대를 저장한 체크포인트가 아니다.

수정 전 `3842fd8` 컴파일러에서16개 대표 fixture의 바이트 기준을 확보했다. 같은 결과 유지, 원본/반환 자료 격리와 잘못된 대응 거절을 포함한 일반/race/gameplayer 각각293개·vet를 통과했다. 반환 프로젝트는 편집 후 준비를 다시 수행해야 하며 호스트/슬롯/전체 checkpoint 연결은 남는다. 후속 `8ec5f1f`의 같은 소스 전체 CI도 통과했다. Linux 새 API 직접 검사와 Mac/Windows 빌드·기존 CPU 경로 검사를 구분하며 전체 저장/복원·GUI/GPU 인수를 완료 처리하지 않는다. [개발 계약](SAVEGAME-CONTRACT.ko.md#컴파일-출처-대응표-v1--개발-중)을 따른다.

## 다음 체크포인트 출처 매핑 · 2026년 12월 2일 · 설계 검토만 완료

`60c3863`의 compiler·prefab resolver와 JS 실행 소비자를 독립 검토했다. 프로그램 번호는 작성 프리팹 순서, prototype 번호는 resolved 객체와 root-first 프리팹 노드 순서에서 나온다. 배포는 미사용 프리팹을 제거하고 정적 배치를 펼치므로 같은 원본 콘텐츠 지문과 compiler라도 편집기/배포본의 번호가 다를 수 있다. 원본 지문만으로 컴파일 번호를 영속 키로 사용하지 않는다.

다음 최소 단계는 같은 원본 raw 문서에서 검증된 프로젝트·콘텐츠 지문·컴파일 결과와 호스트 전용 출처 대응표를 함께 만드는 선택적 진입점이다. 실제 번호 할당 지점에서 출처를 수집하되 기존 번호·순서·컴파일 바이트·IPC는 바꾸지 않는다. 컴파일 주소는 level/container/member-kind/ID를 함께 사용하고, 작성 출처는 level/object 또는 level/placement/prefab/member-kind/source-ID로 구분한다. 여러 정적 배치와 레벨 복사, 도달성/순서 변경, override 적용 후 행동 본문을 독립적으로 확인해야 한다. 다른 컴파일 자료에 적용할 때는 현재 catalog 대응을 검증한다.

처음에는 현대 private behavior envelope2/3 경로에 한정하고 legacy seed 출처를 아직 수집하지 않는 경로는 새 진입점에서 명시적 미지원으로 처리하는 안을 검토했다. 기존 플레이·컴파일 지원 범위를 줄이지 않는다. 정확한 콘텐츠/실행 호환성 아래의 행동 위치 식별에는 실행 루트와 분기 배열 경로·nextIndex로 충분하며, 행동 추가/재정렬 후 이어 하기의 영속 action ID·마이그레이션은 별도다.

현재 UI는 screen/node를 알고도 dispatch(actions)만 전달하며, 기존 snapshot은 호출 스택·작업·보간·타이머 진행·이벤트 순서·접촉 edge 및 삭제된 생성 세대 출처를 모두 보존하지 않는다. UI 원본 식별자 전달, 동적 generation/삭제 참조, 전체 확정 틱 checkpoint, 배포본까지 원본 대응표 전달 및 후보 VM 교체는 각각 후속 연결이다. 이 문단은 코드·wire·사용자 화면을 변경하거나 복원 지원을 추가한 결과가 아니다. PROJECT-04의 전체 인수 기준은 유지한다.

## 콘텐츠 지문 v1 범위 대조 · 2026년 12월 2일

제작자의 표시 이름·배포 아이콘/출시 버전과 게임 콘텐츠의 경계를 검토했다. 최상위 이름/편집 선택·외부 metadata만 제외하고 시작 레벨·중첩 이름·작성 자료·UI·순서는 포함한다. 원본 스키마와 보수적인 숫자 토큰 정책을 계약에 명시하며 일부 의미가 같은 입력도 불호환일 수 있음을 숨기지 않는다. 게임 ID·dataVersion·runtimeVersion 검증과 영속 작성 ID 매핑은 별도다.

파일15/UI13 지원 표시나 사용자 화면을 바꾸지 않았다. 단일 장면을 조용히 승격하지 않고 검증된 프로젝트 입력만 받으며 아직 슬롯/호스트에서 호출하지 않는 기반 단계다. [독립 기획·코드·대상 검증](verification/savegame-content-20261202/review.json)을 통과했지만 실제 이어 하기나 PROJECT-04 완료로 표시하지 않는다. 다음 작성 출처 매핑·체크포인트·플레이어/템플릿·네이티브 슬롯 화면 인수는 기존 계약대로 남는다.

## Cloud 실제 패키지 인수 범위와 콘텐츠 지문 착수 · 2026년 12월 2일

사용자 Mac 사본 없이 GitHub의 동일 소스를 원격 macOS에서 패키징하고 Windows x64에서 실제 CPU 경로를 검사했다. 최초 실패·새로 활성화된 PE 검사 실패·수정 후 대상 통과를 각각 보존한다. QA 패키지의 출처 검증, 기존 포함 파일 보존, 실제 OS 실행과 교차 컴파일·GUI/GPU 인수의 구분을 재확인했다. [직접 근거](verification/cloud-native-20261202/summary.json).

다음 PROJECT-04 작업은 검증된 제작 콘텐츠의 버전 있는 지문 산출로 한정한다. 프로젝트 표시 이름·편집 레벨·출시/identity 설정을 제외하되 시작 레벨·중첩 이름·배열 순서·작성 콘텐츠와 원본 스키마는 보존한다. 숫자·Unicode 정규화로 서로 다른 콘텐츠를 잘못 호환 처리하지 않으며, 지문 일치만으로 파일15/UI13 실행이나 슬롯 복원을 허용하지 않는다. 구현·대상 검사·독립 리뷰 전에는 완료로 표시하지 않는다.

## Cloud 검사 복구의 범위와 다음 구현 · 2026년 12월 2일

사용자의 Cloud-only 개발 목표에 따라 원로그와 입력 해시를 저장소에 보존하고 원격 macOS→Linux/Windows QA 경로를 준비했다. 현재 제작 기능·기본값·파일15/UI13 실행 거절과 공식 배포 상태는 유지한다. 두 race 수정은 기능 판정을 유지한 테스트 단계/대기 계약 정정이며 허용 시간 변경을 숨기지 않는다. 제품 job·startup·frame·전송 제한은 그대로다.

기획 검토에서 원격 저장·워크플로 준비·실제 패키징·CPU 실행·GUI/GPU 인수를 구분했다. 새 QA1.18.1/build20은 미배포 검사 식별자이며 공식 제품 출시가 아니다. 구형 템플릿 실패는 실제 같은 소스 패키지의 검사 결과가 나오기 전까지 남은 항목이다. [Cloud 인계](CLOUD-HANDOFF.ko.md)와 [QA 절차](CLOUD-NATIVE-QA.ko.md)에 제작자가 확인할 범위와 증거를 연결했다.

검사 복구 뒤 PROJECT-04의 다음 구현은 버전 있는 정확한 콘텐츠 지문 기반으로 좁힌다. 현재 `ContentHash` 입력 생산자가 없으며, 안정적인 컴파일 출처·전체 체크포인트·복원 barrier·슬롯 UI는 별도 단계다. 지문 기반만으로 파일15 실행을 허용하거나 전체 이어 하기를 완료 처리하지 않는다. 이 문단은 후속 순서이며 지문 구현 완료 기록이 아니다.

## Cloud 개발 재개와 로컬 사본 제거 · 2026년 12월 2일

사용자가 보고한 Cloud 체크아웃·공통 개발 재개를 로컬 사본 없이 작업하기 위한 환경 인수로 수용했다. 이를 제품 전체 검사 성공과 구분하고 [인계 문서](CLOUD-HANDOFF.ko.md)에 남은23/25개 실패, Windows 교차 컴파일의 한계, macOS·Windows 패키징과 GUI/GPU 후속 인수를 함께 기록했다. 로컬에만 남은 근거·Git 상태를 보충 보관한 뒤 제거하며 실제 삭제 결과는 원격 보관 기록으로 남긴다. 제품 기능 완료 상태와 출시 버전은 변경하지 않았다.

## 클라우드 개발 이전과 자료 보존 · 2026년 12월 2일

사용자가 선택한 새 GitHub 비공개 저장소에 최신 개발본과 기획·검증 자료를 보관했다. 루트와 개발본 README에 진입점을 추가하고 AGENTS에 최신 개발 위치와 캐시 정리 기준을 기록했다. 원격 저장 완료와 Cloud 개발 재개 인수를 구분하며, 실제 환경 연결 전에는 로컬 최신 소스를 지우지 않는다. 과거 QA 링크는 원래 상대경로를 보관한 압축본을 복원해야 열 수 있음을 설명한다.

독립 리뷰에서 단일내용 저장이라는 설명이 실제 tar+zstd 압축 방식과 다른 점을 발견해 수정했다. 기본 Cloud 선택·저장소 연결·인계 문서·미검증 슬롯 저장소를 [이전 안내](CLOUD-MIGRATION.ko.md)에 연결했다. macOS SDK/AppKit/Metal 및 Windows 네이티브/GPU 인수는 일반 Cloud 작업으로 대체하지 않는다. 제품 기능 완료 상태나 출시 버전은 변경하지 않았다.

## 게임 식별자 저장과 영속 슬롯의 진입 경계 · 2026년 12월 2일 · 검토 진행 중

이름·출시 버전·경로가 바뀌어도 같은 게임의 저장 영역을 사용하는 목표를 파일15의 ID와 호스트 설정 명령으로 연결했다. 기존 문서를 열기만 해도 ID를 만들지 않고 최초 활성화·명시 분기에서 후보를 만든다. 비활성화는 ID/데이터 버전을 보존하며, 처음 활성화 이전으로 Undo한 뒤 새로 활성화하면 다른 ID가 될 수 있는 문서 이력 의미를 계약에 추가했다. 기존 슬롯을 지우는 동작과 구분하고 향후 네이티브 설정 화면에서 안내해야 한다.

현재 설정 폼·저장 슬롯 화면·전체 게임 체크포인트와 템플릿은 미연결이다. 파일15의 편집·저장과 실제 저장/이어하기 지원을 구분하고, 비활성 ID를 포함한 파일15의 플레이·게임 내보내기를 명시 거절한다. 호스트의 지원 상태와 오류/상태 메시지를 [계약](SAVEGAME-CONTRACT.ko.md)의 현재 제약에 맞췄다. 이 임시 경계를 전체 기능 완료로 삼지 않으며 기존 UI13 제한·1~14 호환·공식 배포는 유지한다. [독립 호스트·기획 검토](../build/qa-savegame-storage-20261202-v1/review/host-after-v1/report.json)에서 이 범위와 실제 pipe/CPU 근거를 확인했다.

슬롯 저장소의 index revision과 컨테이너 revision, 커밋됨과 내구성 확인의 차이, 삭제 tombstone과 명시 복구, 파일 수 한도와 정리를 계약에 구분한다. OS 사용자 데이터 root 계산은 프로젝트·실행 위치와 독립이며 store Open은 호스트가 준비한 기존 base를 요구한다. 실제 호스트 저장 진입의 폴더 생성/연결은 후속이다. Windows ACL·로밍/네트워크 파일 시스템·전원 손실 내구성과 실제 기기 인수는 CPU 결과로 완료 처리하지 않는다. 전체103개 ID·우선순위·완료 기준과82대기/18진행/3검증 상태는 유지한다.

## 전체 부족분 파일 갱신 · 2026년 12월 2일

사용자 요청에 따라 [남은 구현과 검증](REMAINING-WORK.ko.md)의23분야103개 작업을 원요구·로드맵과 대조했다. 기능별 남은 범위, 우선순위, 현재 배포/개발 상태, 상세 완료 기준 링크와 첫 완성 게임의 인수 순서를 유지한다. 영구 ID·컨테이너의 대상 검사 완료를 반영하고 실제 슬롯 저장/복원은 미구현으로 남겼다. 출시 설정의 전체 CPU 회귀·템플릿/내보내기 연결을 아직 대기 중으로 읽게 하던 문구를 고쳤다. PROJECT-04만 대기에서 진행 중으로 바뀌어82대기/18진행/3구현 후 검증이며 작업 ID·우선순위·기존 완료 기준은 바꾸지 않았다. [독립 기획 리뷰](../build/qa-savegame-20261202-v1/review/remaining-work-v1/report.json)에서 요구 누락·추가 미해결 사항이 없음을 확인했다. Unreal·Unity의 주요 공식 자료를12월2일 다시 확인하고 AI 연결 자체와 아직 입증하지 않은 제작 생산성 우위를 구분했다. [비교 문맥의 후속 검토](../build/qa-savegame-20261202-v1/review/remaining-work-v1/comparison-context-v1.json)도 남겼다. 문서의103행·집계·링크·사본 일치와 기존 소스/보호 파일·이전 QA의 보존은 [문서 검사 자료](../build/qa-savegame-20261202-v1/documents-final-v1/)로 확인한다. 검사기 독립 리뷰에서 보호/이전 근거 목록의40/92개 개수와 이전 closeout 자체의 핀 대조 누락을 발견해 검사 전에 보완했다. 이번 문서 갱신으로 실행 파일은 변경하지 않았으며 실제 GUI/GPU·Windows/Intel Mac·제공자·서명/공증은 새로 실행하지 않았다.

## 앱 종료 후 이어 하기의 전체 범위 · 2026년 12월 2일 · 기반 계약 검토 완료

제작자 목표는 슬롯에 진행을 보관하고 실제 앱 종료 뒤 같은 게임을 이어 하는 것이다. 영구 ID·컨테이너 첫 기반과 예정된 세이브 설정/플레이 메뉴를 구분한다. 이름·위치·출시 버전 변경은 ID를 유지하고 플레이의 새 게임/재시작은 기존 슬롯을 지우지 않는다. 프로젝트 저장/Undo 및 편집기 테스트 저장과 플레이어 저장을 분리한다.

활성 레벨의 진행 중 작업·타이머·물리 상태를 보존하고, 기존 포탈 이탈에서 이미 취소된 작업은 되살리지 않는다. 정확한 콘텐츠 지문에서만 복원하는 초기 단계와 업데이트 변환의 전체 완료를 구분한다. UI13 guard·실제 네이티브/지원 기기·범용 인벤토리/퀘스트·HTML 영속 저장의 미완료 범위를 유지한다. PROJECT-04만 진행 중으로 바꾸고103개 완료 기준·우선순위는 유지한다. 앞선 출시 설정 목록에서 이미 마친 전체 회귀를 남은 항목으로 두던 두 문구도 현행화한다.

[세이브게임 계약](SAVEGAME-CONTRACT.ko.md)과 [진행 기록](ROADMAP.ko.md#세이브게임--영구-id와-슬롯-컨테이너-구현-중미배포)에서 근거와 미확인 환경을 이어서 갱신한다.

[독립 기획 리뷰](../build/qa-savegame-20261202-v1/review/savegame-contract-v1/report.json)는 전체 저장/복원 목표와 현재 기반 모듈을 구분하고 UI13 제한·새 세션 참조 재매핑·업데이트 변환의 미완료를 확인했다. 보완 의견에 따라 자동 저장은 설정한 체크포인트/저장 행동에서만 갱신하고, 새 게임/재시작/종료 자체가 기존 슬롯을 덮어쓰지 않는다고 명확히 했다. 복원할 게임의 명시적 일시정지와 창 포커스·저장 I/O의 임시 정지도 구분했다. 이 문구는 후속 구현 계약이며 현재 사용자 기능이 아니다. [같은 계약의 후속 검토](../build/qa-savegame-20261202-v1/review/savegame-contract-v1/addendum-v2.json)에서 보완 문구와 root/개발 사본의 일치를 확인했다.

## 출시 설정의 진입점과 배포 결과 · 2026년 12월 2일 · 검토 진행 중

Mac 프로젝트/Windows 파일 메뉴의 ‘게임 배포 설정…’에서 작업용 이름과 출시 이름을 분리하고 이름 상속·버전1.0.0·빌드1·기본 아이콘을 기본값으로 제공한다. 이름80자/공백·줄바꿈 제한, 버전 숫자 세 개와 게임 빌드9999 상한, PNG256~1024 정사각형/4MiB/APNG 불가를 양쪽 폼과 두 도움말에 맞춘다. 파일 선택·기본값 복원은 초안이고 성공 영수증을 받아야 저장 완료다. 실제 파일 저장과 CLI 사용의 관계, 충돌·연결 종료 후 초안 보존도 안내했다.

출시 설정이 있는 파일14를 구형 편집기가 열지 못하는 제약과 내부 UI13 실행 제한을 구분한다. 기존 프로젝트 이름이 새 출시 규칙에 맞지 않으면 작업용 이름을 바꾸지 않고 별도 출시 이름을 입력할 수 있다. Mac 앱·게임 제목·Windows 게임 파일 정보와 엔진 식별자, CLI 바깥 고정 파일명을 구분한다. 선택적 HTML은 기존 지원 형식에서 제목/페이지 아이콘만 반영하고 저장용 바깥 정보를 실행 자료에서 제거한다.

설정 폼·공통 이미지/파일 검사의 통과는 실제 창/아이콘·최종 게임 배포 성공을 뜻하지 않는다. 새 QA1.18.0 build19의 전체 빌드·정적 검사와 실제 세 대상12개 산출물·Mac CPU 실행 인수를 통과했다. 전체 gameplayer와 같은 소스 분할 race·vet 회귀도 마쳤으며 최초 링크의 공간 부족 실패·캐시 정리·미실행 studio 후속 결과를 구분해 기록한다. 지원 장치의 조작·장애 복구·실제 아이콘 표시는 남은 인수다. 창·품질·입력·저장 위치·설치/제거·파일 연결도 BUILD-02의 후속 범위다. 기술 근거·발견 사항·재검증은 [코드 리뷰](CODE-REVIEW.ko.md#게임-출시-설정템플릿-계약html-연결--2026년-12월-2일--검토-진행-중), 진행과 남은 인수는 [로드맵](ROADMAP.ko.md#게임-ui--데이터와-공통-배치-구현-중미배포)에 갱신한다.

최종 문서 검사에서 개발 사본 README의 기존 배포·예제·과거 QA 링크47곳이 사본에 없는 파일을 가리키는 문제를 찾았다. 원본 저장소의 실제 파일로 상대 경로를 고치고 공식1.13 및 당시 기록임을 명시했다. 최초 문서 검사 실패를 보존하고 같은 링크·인수 기준·도움말·소스 보존 검사를 새 기록으로 다시 확인한다.

## 향후 구현할 전체 범위와 출시 설정 대조 · 2026년 12월 2일

사용자 요청에 따라 [남은 구현과 검증](REMAINING-WORK.ko.md)의23개 분야·103개 ID를 원래 요구와 상세 로드맵에 대조했다. 자연어 중심 제작·앱 내부 AI 설정·네이티브 화면/프로세스 분리·GPU/물리·에셋·멀티레벨·Mac/Windows 배포의 남은 범위가 모두 연결돼 있다. 새 기능·기반 확장·부분 구현의 통합·실제 환경 검증을 구분하고 우선순위·첫 완성 게임의 기준을 유지한다. P3 장기 후보를 첫 출시 필수 조건으로 확대하지 않는다.

작성자 외 독립 기획 리뷰에서 기존 AI 연결 시험을 새 기능처럼 읽히게 한 문구, 이미 구현한 UI 기반을 전부 없는 것처럼 읽히게 한 도입부, 출시 설정의 오래된 부분 검사 상태, 출시 설정 ‘제공자 연결’의 모호한 범위를 발견했다. 각각 기존 기능의 확장·개발본 기반과 남은 인수·최신 부분별 근거·기존 AI 변경 뒤 설정 보존 검증으로 고쳤다. README의 현재 상태 참조83/17/3도 맞췄다. 동일한 문서 위치를 다시 대조하며, 새 출시 설정을 AI로 직접 작성하는 기능은 이번 구현 범위로 추가하지 않는다.

출시 설정의 Mac 프로젝트/Windows 파일 메뉴, 이름을 비우면 프로젝트 이름을 사용하는 기본값, 파일14와 내부 UI13 제한을 계약과 대조했다. 최종 패키지·HTML 호환·구형 이름의 안내·실제 창/아이콘 인수를 남은 작업으로 명시한다. 각 모듈의 CPU 검사와 변경 폼의 컴파일을 최종 앱/게임 통합 성공으로 합산하지 않으며 초기 실패와 수정 후 결과, 앞선 UI 파이프 실패의 원인 미확정도 보존한다.

이번 변경은 문서 현행화이며 제품 코드·실행 파일을 변경하지 않는다. 상세 로드맵의103개 인수 행·우선순위·상태는 그대로이며 현재83대기/17진행/3구현 후 검증이다. 문서 ID·집계·로컬 링크/앵커·개발 사본 일치·제품 파일 보존을 [문서 검증 기록](../build/qa-remaining-work-20261202-v1/report.json)에 남긴다. 제품 테스트·빌드·GUI/GPU·Windows/Intel Mac·실제 제공자·서명/공증은 이번 문서 정리에서 실행하지 않았다. 인용한 이전 CPU 결과의 범위와 아직 확인하지 않은 환경을 구분한다.

## 저장된 프로젝트의 일괄 배포와 버전 표시 · 2026년 12월 1일

제작자 목표는 저장한 게임을 창이나 AI 연결 없이 반복 가능한 명령으로 세 대상에 내보내는 것이다. [명령행 계약](NATIVE-EXPORT-CLI.ko.md)의 프로젝트·대상·새 출력 폴더, 고정 출력명·전체/대상별 상태·해시·오류/취소 정책을 --help와 개발 README·앱 도움말·HTML 설명서에 연결했다. 초기 거절은 폴더를 만들지 않으며 작업 시작 뒤 실패는 이번 결과를 보존한다. 성공은 종료 코드0과 전체 succeeded로 판정하고 일부 완성 파일이나 running 기록으로 완료를 판단하지 않는다.

Windows GUI 실행 파일은 호출자가 종료를 기다리고 표준 스트림을 수집하는 방법을 안내하며 실제 Windows 셸 인수는 별도로 남긴다. 정상 보고서 전달과 stdout/보고서 쓰기 실패를 구별하고, 사용법 오류의 아직 정규화하지 않은 경로는 입력값/빈값일 수 있음을 계약에 명시했다. 새 Windows 엔진 버전 정보와 제작자가 정하는 게임 출시 버전은 구분한다. WORD 한도·선행0 거절은 패키징 진입점에도 안내하며 Mac 게임의 현재1.0/build1은 바꾸지 않는다.

공식1.13·원본 포함 파일·이전 QA를 보존하며 새 명령은 미배포 개발 기능이다. 프로젝트13 거절은 같은 exporter에서 유지한다. BUILD-05의 명령행·엔진 버전 부분 구현과 새 QA 패키지 CPU 검증을 마쳤으며 게임별 설정·설치/업데이트·실기기·서명/공증을 요구하는 BUILD-02·03·04의 전체 완료를 뜻하지 않는다. 첫 전체 race의 UI 파이프 실패·같은 입력 재실행 성공·원인 미확정, 실제 출력 파이프는 기존 코드도 통과한 사실과 중복 수정 철회를 함께 기록한다.23분야103개 ID·기존 인수 기준과84대기/16진행/3구현 후 검증 상태는 유지한다. 최종 독립 기획 검토와 문서 대조 근거는 단계 마감 기록에 남긴다.

## 남은 전체 작업과 최신 패키지 결과 대조 · 2026년 12월 1일

사용자 요청에 따라 [남은 구현과 검증](REMAINING-WORK.ko.md)의23개 분야·103개 ID를 기준 로드맵과 대조했다. 미구현·부분 구현·실기기 검증·공개 배포 대기를 구분하고, 핵심 부족분·우선순위·첫 완성 게임·상세 완료 기준의 연결을 유지한다. 장기 후보를 첫 출시의 필수 범위로 확대하지 않으며 문서 정리로 작업 상태를 완료 처리하지 않는다.

최근 QA용 편집기/템플릿 빌드와 실제 CPU 인수를 반영해 ‘패키지 검증 진행 중’ 문구를 갱신했다. 프로젝트13의 실제 거절 검사와 UI 게임 실행 성공을 구분하며, 첫 race의10분 제한·동일 소스의 잔여 검사 통과·자격 증명/Ollama 제외를 기록한다. 기존 공식 배포와 개발 원본의 포함 파일은 그대로다. 제품 코드는 이번 문서 현행화에서 바꾸지 않았고, 실제 GUI/GPU·Windows/Intel Mac·제공자·공증/게시자 서명은 이번 확인에 포함하지 않는다. 독립 기획 리뷰와 문서의 ID·상태·링크·완료 기준 대조를 거쳐 마감한다.

## UI 배포 준비의 호환성·인수 구분 · 2026년 12월 1일

제작자 목표는 만든 화면과 게임 규칙을 Mac·Windows 게임 실행 파일에서도 사용하는 것이다. 이번 단계는 새 소스와 helper·플레이어·템플릿·편집기를 맞추고, 기존 게임의 내보내기/실행 보존과 지원되지 않는 프로젝트13의 조기 안내를 확인한다. 파서가 읽는 프로젝트13과 제품의 실행 허용은 구별하며 실제 UI/GPU 인수 전까지 기존 제한을 유지한다. 내부 계약이나 테스트 우회 옵션을 제작자의 기능으로 제공하지 않는다.

[배포 준비 계약](GAME-UI-CONTRACT.ko.md#배포-준비와-인수-경계--구현-중)에 새 계약3·과거 계약2 명시 검사·패키지 진입·CPU 준비 응답·solid 화면 검사 범위를 기록했다. 사전 기획 검토에서 가상 화면 크기 응답을 UI 없는 기존 게임에도 보내는 것으로 읽히는 문구를 발견해 UI 자원이 있을 때만 보낸다고 고쳤다. [같은 소스/문구의 재대조](../build/qa-game-ui-packaging-20261201-v1/review/preplanning-v1/wording-after-v1.json)를 통과했다. 화면 검사 도움말의 안전한 불투명 표적 필요 조건과 텍스트/이미지 별도 시각 인수를 실제 진입점과 맞췄다.

새 패키지1.16.0 build17은 QA 사본이며 공식 배포나 개발본 포함 구형 파일을 교체하지 않는다. 실제 player-pipe는 화면 없는 CPU 검사이고 프로젝트13 fixture의 예상 결과는 실행 거절이다. 그 결과를 UI 게임 실행 성공으로 설명하지 않는다. Windows 버전 속성·게시자 서명/공증과 실제 창/GPU·지원 장치 인수는 남은 범위다.23분야103개 ID·완료 기준과84대기/16진행/3구현 후 검증 상태를 유지하며 UI-01·02/BUILD-05 전체를 완료 처리하지 않는다. 최종 문서·원문·산출물 검토 근거는 이번 단계 체크포인트에 고정한다.

## 버튼 작성과 자연어 UI 제작의 현재 범위 · 2026년 12월 1일

제작자 목표는 버튼을 코드 없이 게임 규칙에 연결하고 자연어로 화면·변수·공용 함수를 함께 바꿔 저장·복구하는 것이다. 실제 진입점은 게임 UI 창의 Button 디테일이며 Mac은 ‘버튼 동작 편집…’, Windows는 ‘클릭 동작…’이다. 무동작·5종 게임 흐름·행동 목록과 UI2 명시 선택, 초안 적용 뒤 화면 저장, 적용 레벨 전체 공개 참조 검사를 계약·앱 도움말·HTML 설명서에 맞췄다. 무동작만으로 UI1을 올리지 않고 기존 UI2는 낮추지 않는다. 삭제·저장 실패·외부 수정·오래된 응답에서 초안과 이력을 보존한다.

AI는 설정된 OpenAI·Ollama 경로에서만 새 UI를 작성하며 내장 명령은 기존 UI 보존 범위를 유지한다. 기존 공용 PNG만 참조하고 새 이미지 파일 생성/가져오기는 포함하지 않는다. 변경128개·1MiB, 자식 있는 노드/루트 삭제와 겹치는 변경 순서의 제약을 안내했다. 기획 검토에서 프롬프트의 여백 순서와 실제 배치의 불일치를 찾아 수정했고 동일한 AI→공통 배치 경로의 CPU 검사를 추가했다. 개발본 ROADMAP의 이전 상태 집계도 root 로드맵을 반영하는 링크 보정 거울본으로 동기화했다.

[남은 구현과 검증](REMAINING-WORK.ko.md)의23분야103개 ID·우선순위·기존 인수103행과84대기/16진행/3구현 후 검증 상태를 유지한다. 폼/AI 소스·CPU·helper 빌드 완료와 실제 창/GPU·제공자·지원 기기·새 배포 게임 인수를 구분하며 UI-01·02는 진행 중이다. 프로젝트13 플레이·내보내기 제한, 공식 배포와 기존 포함 파일은 그대로다. 독립 기획 검토와 최종 문서 정합성 근거는 이번 단계 체크포인트에 기록한다. 코드 발견·조치와 실행한 검증은 [코드 리뷰](CODE-REVIEW.ko.md#버튼-동작-작성ai-변경표시-상태--2026년-12월-1일)를 따른다.

## 남은 전체 목록의 현행화 · 2026년 12월 1일

요청은 부족한 기능과 미래 구현 범위를 파일에서 모두 확인할 수 있게 정리하는 것이다. [남은 구현과 검증](REMAINING-WORK.ko.md)의 23개 분야·103개 ID를 로드맵과 대조하고 우선순위·현재 상태·완료 판정·첫 완성 게임 시나리오를 유지했다. 버튼 동작을 코드 없이 작성하는 Mac/Windows 폼과 AI UI 변경의 남은 범위를 기존 작업 아래 구체화했다. 새 작업을 중복 집계하거나 기존 완료 기준을 축소하지 않았다.

작성자 외 검토자가 Go AI 변경안·Mac/Windows 작성 폼과 두 문서를 각각 읽었다. 세 검토 모두 파이프6 소스 연결을 현재 미구현으로 표현한 문구를 발견했다. 남은 목록·README·로드맵의 해당 문장을 과거 단계와 현재 실기기/폼/AI/배포 인수로 구분했다. 추가로 기존 AI 모델 설정·연결 시험·오래된 응답 거절·작업 단위 되돌리기를 명시하고, 버튼 기본값·UI2 명시 승격·적용 레벨 전체 참조 검사·초안 보존 및 UI/게임 규칙 일괄 적용을 세부 잔여 범위에 반영했다. 제품 코드와 배포물은 변경하지 않아 이번 변경에 대한 코드 수정 리뷰는 해당하지 않는다.

문서의 ID·상태·우선순위, 기존 인수 103행, 링크/앵커·표 구조는 [정합성 검사](../build/qa-remaining-work-20261201-04/documents-v1/report.json)에서 확인하며 수정 위치의 재검토는 [독립 기획 리뷰](../build/qa-remaining-work-20261201-04/independent-review-v1/report.json)에 남긴다. [보존 검사](../build/qa-remaining-work-20261201-04/preservation-v1.json)는 현재 개발 소스와 기준선의 일치 및 문서 변경 범위를 기록한다. 제품 회귀 검사를 새로 실행하지 않았으며 실제 GUI/GPU·Windows/Intel Mac·AI 제공자·서명/공증·새 배포 실행은 미확인으로 유지한다. 프로젝트13 플레이/내보내기 제한과 공식 배포물 상태는 그대로다.

## UI 실제 실행 연결과 남은 제작 기능 · 2026년 12월 1일 · 소스 검토

제작자 목표는 작성한 화면을 세계와 함께 표시하고, 버튼으로 시작·정지·레벨 이동을 처리해 같은 게임을 배포하는 것이다. 이번에는 실제 프로세스/네이티브 합성·입력의 소스 연결을 진행한다. 현재 제품의 진입점은 여전히 프로젝트13 플레이/내보내기를 거절한다. 제한 해제 전에 버튼 작성 폼·AI와 실제 화면/지원 기기·게임 배포 인수가 필요하다.

[연결 계약](GAME-UI-CONTRACT.ko.md#실제-프로세스와-네이티브-화면-연결--개발-중)의 기본값과 실제 Go 경로를 대조했다. 첫 title 유무, New Game/Restart의 프로젝트 시작 레벨/모든 방문·게임 값 초기화, ReturnToTitle에 적용 화면이 없을 때 명시 오류, title 포탈의 gameplay 진입과 paused 포탈의 정지 유지, focus 정지의 독립성을 확인한다. UI가 있으면 고정 점수 HUD/조작 안내는 숨기고 native 오류·연결 안내는 유지한다. 초기 준비 응답과 실제 표시 허용은 별도 단계다.

잠정 독립 리뷰 DOC-WIRE-01에서 남은 작업 문서가 이미 소스에 연결한 compiler·host/child·UI 통신 필드를 현재 미구현으로 쓰는 충돌을 발견했다. 해당 문장은 과거 단계의 기록으로 한정하고 현재 표는 실제 인수·폼/AI·배포의 남은 범위로 수정했다.23분야103개 ID의 우선순위·84대기/16진행/3구현 후 검증 상태와 기존 완료 기준은 유지한다. 코드/CPU/교차 컴파일만으로 UI-01·02 전체를 완료 처리하지 않는다. 최종 검증 수치는 [코드 검토 기록](CODE-REVIEW.ko.md#게임-ui-파이프6네이티브-합성-연결--2026년-12월-1일--소스-검토)과 [체크포인트](../build/qa-game-ui-wire-20261201-v1/checkpoint-v1.json)에 연결했다. Windows 보조 상태 문구의 표시 완료 동기화와 실제 GUI/GPU·버튼 폼/AI·배포는 남은 작업으로 유지한다. DOC-WIRE-02의 manual/native-help 현재형 미연결 문구도 함께 고쳐, 소스 개발·검증과 현재 제품에서 사용할 수 있는 기능을 구분했다. [독립 기획 리뷰](../build/qa-game-ui-wire-20261201-v1/review/documents-progress-v1/report.json)에 두 지적의 같은 위치 재검토와 실제 도움말 소비 경로를 기록한다.


## 버튼 규칙의 컴파일과 실제 제작 경험의 경계 · 2026년 12월 1일

제작자 목표는 UI 버튼에서만 요청한 생성·함수·규칙도 게임에 포함하고, 레벨을 왕복해도 올바르게 동작하는 것이다. 이번에는 그 컴파일/종속성/실행 문맥을 연결했다. 기존 세계1/2의 의미를 바꾸거나 저장본을 승격하지 않고 UI7을 별도로 처리하며, 화면 적용 레벨·숨김/비활성 버튼·중첩 생성의 누락을 막는다. PNG가 행동 코드 한도를 차지하지 않도록 별도 자료로 유지한다.

[계약](GAME-UI-CONTRACT.ko.md#ui-전용-컴파일과-기존-규칙-호환)에 내부 자료3·행동 표의 한도·초기화 전 거절·방문 instances·구형 장면의 후속 호스트 준비를 명시했다. 실제 사용자가 들어가는 게임 UI 창의 버튼 동작 선택 폼/AI와 플레이 연결은 여전히 없다. 개발 설명서/native-help는 현재 미지원 기능과 프로젝트13 제한을 계속 안내하며, 내부 CPU 실행을 완성된 제작 경험으로 설명하지 않는다. 프로젝트 함수 사용처에는 화면/버튼 이름과 적용 레벨을 제공하지만 실제 네이티브 창에서의 인수는 별도다.

예비 검토에서 남은 작업 표가 이미 연결한 컴파일·배포 사본 수집까지 미구현으로 읽히던 표현을 실제 폼·통신·내보낸 게임 연결로 한정했다. 코드 리뷰의 한도 설명도 ‘512개 버튼’ 대신 ‘컴파일 행동 표 최대512개 항목’으로 고쳐 작성 전체 노드 한도와 구분했다. [독립 기획 리뷰](../build/qa-game-ui-compile-20261201-v1/review/documents-final-v1/report.json)는 진입점·기본값·저장/버전·지원 플랫폼·도움말과 인수 범위를 대조한다. [CPU 검사](../build/qa-game-ui-compile-20261201-v1/cpu/run-v1/report.json)는 실제 컴파일 산출의 생성·중복 방지·레벨 방문 복원을 검증하며 실제 wire/native/GPU/내보낸 게임의 근거로 확대하지 않는다.23분야103작업·84대기/16진행/3구현 후 검증 상태와 기존103완료 기준은 유지한다. UI-01·02 전체는 진행 중이며 공식 배포·포함 파일은 갱신하지 않는다.

## UI2 버튼 작성과 실제 실행의 단계 구분 · 2026년 12월 1일

제작자 목표는 버튼을 코드 없이 게임 규칙에 연결하고 같은 UI를 편집기 플레이와 네이티브 게임에 사용하는 것이다. 이번에는 UI2 데이터/저장·공통 방문 실행·GPU 합성 기반을 구현했다. 기존 게임 UI 창의 신규 자료는UI1이 기본이며 창을 열거나 기존 폼을 저장하는 것만으로UI2로 승격하지 않는다. 버튼 행동 선택 폼·AI·실제 게임은 미연결이므로 개발용 JSON/IPC를 최종 제작 경험으로 설명하지 않는다. 원본을 복사/갱신하는 양쪽 폼이 미노출 onClick을 보존하는 경로를 검토했다.

[확장 계약](GAME-UI-CONTRACT.ko.md#버튼-연결-v2와-실행-기반--소스-구현-중)은 초기화·정지·입력 정책과 실패 방문의 host 새 세션 복구를 규정한다. 개발 설명서·native-help는 현재 폼의 미지원 버튼 연결·실제 게임 미연결·프로젝트13 실행 제한을 같은 범위로 안내한다. 초기 binding 오류와 취소 task 누적·잘못된 완료 번호가 실제 사용 시 상태 손실/정지로 이어지지 않도록 코드 리뷰·동일 재현과 연결했다. 기본 HUD 대체, 동적 자원 캐시와 실제 UI 시간/입력/표시 일치·배포는 남은 인수다.

[예비 독립 기획 리뷰](../build/qa-game-ui-runtime-20261201-v1/implementation-v1/review/documents-preliminary-v1/report.json)에서 발견한 설명 범위를 보완했다. UI1 읽기/교체는 유지하고 onClick에만UI2를 요구하며, 화면 단위 명령의 승격과 전체 자료의 명시 버전을 구분했다. 전역 project 함수/game 참조와 명시 levels가 필요한 레벨 참조를 구분하고 game 변수의 읽기·변경 모두 실제 적용 레벨 선언을 요구한다고 명시했다. 남은 작업 목록의 ‘현재 전체 회귀’ 표현은 앞선 객체 수명 패키지 당시 결과로 한정해 최신UI의 대상 race/전체 gameplayer/새 private helper와 혼동하지 않게 했다.

[최종 독립 기획 리뷰](../build/qa-game-ui-runtime-20261201-v1/implementation-v1/review/documents-final-v1/report.json)에서 진입점·기본값·저장 제약·도움말·인수·버전별 검증 근거를 다시 대조한다.23분야103작업과84대기/16진행/3구현 후 검증 상태, 기존 완료 기준은 유지한다. 실제 UI/GPU·Windows/Intel Mac·provider·게시자 서명/공증·완성 앱/게임 배포는 이번 검사 범위가 아니다. 공식 배포와 포함 실행 파일은 보존하고 새 helper는 별도 검토 후보로 둔다.

## 남은 전체 범위와 게임 UI 실행의 누락 경계 · 2026년 12월 1일

요청은 현재 부족한 기능과 앞으로 구현할 범위를 파일에서 모두 찾아볼 수 있게 정리하는 것이다. [남은 구현과 검증](REMAINING-WORK.ko.md)에23개 분야 목차를 추가하고, 현재 게임 UI 작성 프로젝트13의 플레이·내보내기 제한을 첫머리에 명시했다. 103개 ID의 우선순위·진행 상태와 기존 완료 기준은 유지하며 공식 배포/개발 소스/CPU 검사/실제 기기 인수를 구별한다.

Go·Mac·Windows 경로를 나누어 검토한 결과 기존 목록의 큰 기능 범위에 누락은 없었으나, 실제 실행에 필요한 세부 경계가 부족했다. 버튼에서 변수·함수·신호를 실행하는 작성 계약, 빠른 클릭/재전송/프레임 병합의 누락·중복 방지, 타이틀의 초기 시작 지연, 세계·UI 동시 표시, 여러 화면·동적 글자의 자원 예산, 통신 호환과 UI 전용 배포 종속성을 기존 ID의 세부 인수로 보완했다. 현재 미리보기와 게임 표시의 별도 경로를 설명하고, 프로젝트13 제한을 제거하는 것만으로 완료 판정하지 않도록 했다.

문서의 기존 진입점·기본값·제약은 유지하며 제품 소스·사용자 프로젝트·배포물은 변경하지 않았다. [문서 정합성 검사](../build/qa-remaining-work-20261201-03/documents-v2/report.json)는23분야·103개 ID·우선순위/상태 일치·기존 인수103행 보존과 로컬 링크/표 구조를 통과했다. [독립 기획 리뷰](../build/qa-remaining-work-20261201-03/independent-review-v1/report.json)는 실제 데이터/실행/배포 경계와 목차·완료 조건을 대조했다. 선택적 HTML의 기존 객체 수명 제한과 브라우저 인수는 네이티브 UI 지원과 별도임을 추가로 명시했다. [보존 검사](../build/qa-remaining-work-20261201-03/preservation-v1.json)는 개발 소스545개와 포함 파일20개 불변, root 문서3개 변경만을 확인했다. 실제 네이티브 입력·GPU·Windows/Intel Mac·AI 제공자·서명/공증 검증은 수행하지 않았고 기존 잔여 항목으로 유지한다.

## 캔버스 직접 조작의 제작·저장·취소 경험 · 2026년 12월 1일

목표는 미리보기에서 선택·이동·크기·자동 배치 순서를 편집하고 기존 화면 적용/저장으로 연결하는 것이다. [검토된 계약](../build/qa-game-ui-interaction-20261201-v1/review/design-v2/report.json)은 편집 선택과 게임 클릭을 구분하고, root/flow 제약·분수 좌표·핸들·드래그 임계값·안내선 후 일괄 반영·실패 시 초안 보존을 명시한다. 실제 GPU Ready 전에 포인터 조작을 허용하지 않으며 local undo는 렌더링 오류 중에도 편집 가능한 초안을 복구할 수 있도록 별도 조건을 쓴다.

지역 이력은32개/직렬화8MiB와 명시 버튼·캔버스 초점 단축키를 사용한다. 활성 드래그는 취소만 하고, 이력이 없을 때 프로젝트 undo로 암묵 전달하지 않는다. 자기 화면 저장 성공 뒤 같은 값이면 이력과 선택을 유지하며, 지역 되돌리기는 저장 파일 대신 미적용 초안을 만든다. 외부 변경·다른 폼/계층·이미지·기준 크기 편집의 이력 초기화와 원본 다시 읽기 경계를 설명서에 맞춘다.

[앱 내부 도움말](../build/workspaces/game-ui/web/native-help.ko.txt)과 [HTML 설명서](../build/workspaces/game-ui/web/manual.html#game-ui)는 Mac ‘배치 되돌리기/화면 적용’과 Windows ‘캔버스 취소/화면 저장’을 구분한다. 드래그 중 본문 재배치가 아닌 안내선이며 놓은 뒤 공통 배치로 확인한다는 현재 동작도 안내한다. 코드 연결·CPU 검사/컴파일과 실제 조작성·GPU/실기기 인수를 구분해 남은 작업을 갱신한다. UI-01·02 전체 또는 게임 UI 실행·배포를 완료로 승격하지 않는다. [문서 리뷰](../build/qa-game-ui-interaction-20261201-v1/review/documents-findings-v1/resolution.json)에서 README의86/14/3 집계가 현재형으로 남아 있는 점을 발견해 당시 수명 패키지 기록으로 한정했다. 현재23분야103개 작업의84/16/3과 로드맵 인수103행은 유지한다. [최종 체크포인트](../build/qa-game-ui-interaction-20261201-v1/checkpoint-v1.json)는545소스·플랫폼별 CPU·교차 리뷰·private helper 전체 링크와 실제 조작/게임 실행의 미검증 범위를 구분한다. 새 helper 후보만 만들었으며 공식 배포와 개발본 포함 실행 파일은 그대로다.

## 남은 기능 목록과 GPU 미리보기의 완료 경계 · 2026년 12월 1일

[남은 구현과 검증](REMAINING-WORK.ko.md)은 현재 목표의23개 분야·103개 작업을 같은 ID로 유지한다. 우선순위·남은 범위·선행 관계·완료 시나리오를 로드맵과 대조하고, 공식 배포/개발 소스/실기기 검증 대기를 구분한다. GPU 캔버스를 소스까지 ‘미연결’로 남겨 두던 표현을 수정했으며 실제 GPU 표시를 확인한 것으로 승격하지 않는다. UI-01·02는 진행 중, 총84대기/16진행/3구현 후 검증 중이다. P3 장기 후보를 첫 출시 필수로 요구하지 않는다.

제작자의 진입은 콘텐츠 **게임 UI… → 화면 선택/초안 편집 → 미리보기**다. 원본을 저장하기 전 계산·표시를 확인하는 기능이며 직접 캔버스 배치·게임 UI 실행과 구분한다. 현재 편집기의 실제 backend를 따르고 준비 중 이전 결과를 가린다. 창을 여는 것만으로 형식을 올리지 않고 오류 시 초안을 보존하며, 형식13 플레이/내보내기 거절과 공식 배포 불변을 유지한다.

[GPU 미리보기 계약](GAME-UI-CONTRACT.ko.md#네이티브-gpu-미리보기--구현-계약), 네이티브 버튼/크기 대화상자와 [개발 설명서](../build/workspaces/game-ui/web/manual.html#game-ui)에 PNG 프로파일 색 보정 미적용, 패딩 포함 이미지·글자 GPU32MiB, 준비 작업128MiB, 최종 글자4096픽셀의 제약을 반영한다. Windows GL 추가 기능 부족은 해당 캔버스에서 오류로 안내한다. 기존3D GL 지원과 앱 전체 메모리 한도로 확대 설명하지 않는다. OS 글꼴 fallback의 픽셀 동일성·IME·화면 읽기·현지화는 별도 인수다.

소스/CPU 검사는 계획·변환·텍스트·한도·실패 보존을 확인하고, 첫 프레임·자원 회수·빠른 교체·닫기/재열기·장치 복구는 실기기 시나리오로 남긴다. 같은 폼→미리보기→저장→실제 게임·레벨 전환→세 플랫폼 내보내기까지 연결해야 게임 UI 완료로 판정한다. 미리보기 구현만으로 UI-01·02 전체를 완료로 바꾸지 않는다. 독립 기획 리뷰에서 실제 앱 도움말이 읽는 native-help.ko.txt에 예전 ‘GPU 캔버스 미연결’ 안내가 남아 있는 점을 발견했다. [앱 도움말 원문](../build/workspaces/game-ui/web/native-help.ko.txt)을 HTML 설명서와 같은 미리보기 기능·한도·미검증 범위로 수정하고 실제 help 명령의 소비 경로를 다시 대조했다. [같은 도움말 소비 경로의 재검토](../build/qa-game-ui-canvas-20261201-v1/review/documents-findings-v1/resolution.json)를 통과했다. [이 단계 체크포인트](../build/qa-game-ui-canvas-20261201-v1/checkpoint-v1.json)에 최종536소스·검사·코드 리뷰·Mac/Windows helper 정적 빌드와 미확인 환경을 연결했다. 개별 helper를 링크했어도 실제 창/GPU 인수나 완성 앱/게임 배포를 완료한 것으로 표시하지 않는다.

## 네이티브 UI 작성 진입·기본값·남은 표시 기능 · 2026년 12월 1일

프로젝트 콘텐츠의 **게임 UI…** → 네이티브 화면 목록·계층·디테일·공용 PNG → 저장/거절/초안 복구 경로와 [UI 계약](GAME-UI-CONTRACT.ko.md), 양쪽 소스 및 개발 도움말을 대조했다. 새 창을 여는 것만으로 프로젝트를 바꾸지 않는다. 기준 크기는1280×720, 처음 역할은title, title/pause만 modal=true이며 두 플랫폼의 기본값은 실제 생성 산출물과 Go 소비자 검사로 확인했다. 공개 game/level boolean·number·string과 선언 기본값만 제공하고 프리팹 비공개 변수·enum·actor는 제외한다. 기본값은 실행 중 현재 상태가 아니며 fallback은 값 누락에만 쓴다.

기획 검토에서 빠진 안내 두 가지를 보완했다. 첫 화면/이미지 저장뿐 아니라 **기준 크기 첫 적용으로 빈 UI 라이브러리를 초기화할 때도 프로젝트13으로 승격**한다. 화면당256개·루트 포함16단계와 부모 변경 시 하위 트리 깊이 합산, 거절 시 초안 보존을 진입점 오류와 개발 도움말/계약에 맞췄다. 새 제약을 추가한 것이 아니라 기존 모델 한도를 제작 폼에서 지키고 안내한 변경이다.

PNG 파일 선택·교체·공유·이름 변경·사용 중 삭제 거절은 실제 작성 명령에 연결했다. UI 전체 교체의3MiB 요청과 원본PNG4MiB 한도를 확대하지 않고 파일 경로 가져오기/화면 단위 저장으로 연결한다. 심볼릭 링크·특수 파일을 받지 않으며 원본 파일을 보존한다. 외부 편집·저장 오류·연결 실패와 미적용 초안, 요청 ID/수정 번호/영수증을 확인한 저장 성공은 별도로 안내한다. 여러 화면 AI 변경이나 게임 버튼의 순서 있는 이벤트를 현재 미리보기 병합 기능으로 대신하지 않는다.

현재 ‘배치 검사’는 별도 작업의 초안 배치·참조 계산이다. GPU 캔버스·실제 이미지/글자 표시·직접 배치 조작, UI 이벤트/포커스·타이틀/일시 정지·게임 시간, AI UI 편집·배포 게임·실기기 인수는 남아 있다. 형식13의 UI가 없거나 비어 있어도 플레이·HTML·네이티브 내보내기를 거절하며 공식1.13과 보존한 helper에는 새 작성 기능이 들어 있지 않다. 폼 소스와 CPU/컴파일 검증을 실제 창을 확인한 결과로 쓰지 않는다.

README·남은 작업 목록·로드맵은 이번 작성 소스의 범위와 실제 GPU/게임/배포에 남은 일을 구분해 갱신했다. UI-01·02는 진행 중이며23개 분야103개 ID의84대기/16진행/3구현 후 검증 상태와 전체 인수 기준은 유지한다. 전체 Go gameplayer1128개·race1138개·vet 통과는 CPU 근거이며 실제 네이티브 화면 인수를 대신하지 않는다. [기획 보완의 독립 리뷰](../build/qa-game-ui-authoring-20261201-v1/review/docs-after-v1/report.json)는 기준 크기 초기화의 형식 승격과 계층 한도 설명을 같은 진입 경로로 재확인했다. 문서 검사 도구의 첫 URL 공백(%20) 미해석은 도구를 보완해 같은 문서에서 통과했으며 제품 또는 링크 결함으로 기록하지 않는다. [최종 작성 체크포인트](../build/qa-game-ui-authoring-20261201-v1/checkpoint-v1.json)는 소스 구현·CPU/컴파일과 미검증 GUI/GPU·배포 범위를 따로 기록한다.

## 게임 UI 기반 통합과 실제 제작 흐름의 경계 · 2026년 12월 1일

이번 변경은 프로젝트13의 데이터·저장·분리 배치 작업과 저장본 미리보기 IPC를 연결한다. 실제 목록/트리/캔버스/디테일이나 게임 중 UI 표시를 제공한 것으로 설명하지 않는다. UI 형식1·작성 프로젝트13·장면/플레이 템플릿12를 구별하고 형식13의 모든 플레이/출력 제한을 호스트·native 진입점·개발 도움말에 맞췄다. 공식1.13 배포와 보존한 포함 helper는 이번 소스 기능으로 갱신하지 않았다.

[검토된 계약](GAME-UI-CONTRACT.ko.md)은 desktop 요청3MiB와 PNG 원본4MiB, 분리 작업14/32MiB, 최대 하나의 실행과 최신 대기만 허용하는 미리보기 병합을 구분한다. 미리보기 병합을 게임 버튼의 순서/적용 ACK로 재사용하지 않는다. 새 요청·프로젝트 변경·종료에서 오래된 화면을 게시하지 않는다. 미리보기 처리기에 전달된 요청은 유효한 요청 ID가 있으면 검증·작업 오류를 해당 ID로 반환한다. 패킷 형식 오류나 준비·플레이 상태에서의 거절은 기존 notice를 사용한다. 검증 실패에는 notice도 함께 올 수 있으므로 단일 응답 ACK 계약으로 설명하지 않는다.

[실제 호스트/작업 CPU 검사와 native 소스 검사](../build/qa-game-ui-integration-20261201-v1/checkpoint-v1.json), [작성자 외 통합 리뷰](../build/qa-game-ui-integration-20261201-v1/review/final-v2/report.json)를 확인하고 UI-01·02는 진행 중으로 유지한다. [후속 Designer 제안](../build/qa-game-ui-integration-20261201-v1/native-authoring-discovery/proposal.ko.md)은 네이티브 화면/트리/디테일과 공통 GPU 캔버스, 화면별 변경·파일 기반 이미지 가져오기·영수증·초안 보존을 다음 범위로 삼는다. JSON 직접 편집이나 고정 HUD로 목표를 대체하지 않는다.

완료되지 않은 범위는 실제 작성 화면·미저장 초안 미리보기·GPU text/image·타이틀/정지 단계·순서 있는 입력·AI UI 변경·게임 배포·실기기와 전체 Go 회귀다. 현재 통합의 코드/기획 결과와 실패 재현·미확인 환경은 위 기록에 남기며, 23분야103개 작업의84/16/3 상태와 전체 완료 기준을 유지한다.

남은 작업 문서도 현재 상태에 맞춰 동기화했다. [문서 ID·상태·링크 검사](../build/qa-game-ui-integration-20261201-v1/documents-final-v1/report.json)와 [독립 문서 리뷰](../build/qa-game-ui-integration-20261201-v1/review/documents-final-v1/report.json)에서 23개 분야·103개 작업, 우선순위·완료 기준의 보존과 공식 배포/개발 소스/실기기 미검증의 구분을 확인한다. 문서 검사 자체를 제품 인수로 세지 않는다.

## 남은 범위 전체 정리와 UI 착수 상태 반영 · 2026년 11월 25일

사용자 요청에 따라 [남은 구현과 검증](REMAINING-WORK.ko.md)을 23개 분야·103개 작업 전체와 대조하고 핵심 부족분 요약, 공식 배포/프리팹 후보/객체 수명 패키지/새 UI 개발본의 구분, 게임 UI의 남은 연결을 보강했다. 새 기능 목록을 중복 생성하지 않고 기존 ID·완료 기준을 유지했다. UI-01·02의 실제 구현 착수를 반영해 대기 84개·진행 중 16개·구현 후 검증 중 3개로 동기화했다.

검토 범위는 자연어 제작·앱 내부 AI 키 설정·WebView 없는 편집기·프로세스 분리·그래픽 API/물리·공용 에셋/레벨/포탈·네이티브 게임 배포라는 목표, 기능 진입점·지원 플랫폼·제약·첫 완성 게임 인수다. 이미 있는 기본 기능을 미구현으로 되돌리지 않으며, P3 장기 후보를 첫 출시 필수로 삼지 않는다. UI 단위 CPU 검사 통과와 실제 작성 화면·Goja/이벤트·GPU·게임 배포의 미연결을 구분하고 형식 13의 실행/내보내기 제한, 개발용 요청 3 MiB와 PNG 자료 4 MiB의 차이를 남겼다.

문서 검토에서 발견한 UI-01·02의 낡은 ‘대기’ 상태와 개발본 표의 누락을 수정했다. [초기 구조 대조](../build/qa-remaining-work-20261125-02/report.json)는 23개 분야·103개 ID/상태/우선순위 일치와 로컬 파일/앵커 731개·표 831행, 이전 수명 소스 462개와 계약 사본의 보존을 확인했다. 이후 Go 참조 경계 수정·113개 단위 결과와 두 단위 교차 리뷰를 추가했고, 작성자 외 검토자의 최종 기획 리뷰는 [독립 검토 기록](../build/qa-remaining-work-20261125-02/independent-review-v1/report.json)에 남긴다. 분리 개발 소스를 정식 소스에 통합하고 보존용 QA/후보와 구분하는 작업도 BUILD-05에 명시했다. 이 문서 작업은 출시·전체 게임 UI 완료 판정이 아니며, 실제 GUI/GPU·Windows/Intel Mac·실제 AI 제공자·서명/공증 검증은 계속 남아 있다. 제품 실행 파일을 변경하지 않았다.

## 수정 패키지·실제 게임 CPU 인수·전체 회귀 · 2026년 11월 25일

[수정본 패키지](../build/qa-lifecycle-packaging/package-command-v2.json)는 462개 동결 소스 중 432개 빌드 입력과 생성 파일 14개를 연결해 17단계를 통과했다. [정적·보존 독립 감사](../build/qa-lifecycle-packaging/package-static-preservation-review-20261125-v1/report.json)에서 소스·새 helper·세 게임 템플릿·편집기·라이선스·체크섬 및 기존 증거의 보존을 확인했다. [실제 세 대상 내보내기와 Mac 게임 CPU 인수](../build/qa-lifecycle-packaging/exports-cpu-v3/report.json) 및 [독립 리뷰](../build/qa-lifecycle-packaging/export-player-independent-review-20261125-v1/report.json)는 두 번의 A→B→A→B→A, 서로 다른 재시작 세션, 생성 전용 에셋·독립 상태·외부 변수/신호·nullable 반환·삭제 참조·저장 거절·자식 종료를 확인했다. 기존 실패 패키지를 덮어쓰지 않고 새 사본으로 같은 시나리오를 재검사했다.

[이번 전체 CPU 회귀](../build/qa-lifecycle-packaging/regression-runs/package2-final-v1/report.json)는 동결 소스 462개를 기준으로 빌드한 사본에서 Node **312개**, Go race **903개**, gameplayer **893개**(Go 하위 검사 포함), Python 계약 **10개**·패키징 **16개**와 go vet를 통과했다. 필수 Go 80개·Node 162개·Python 26개의 누락·추가 건너뜀·캐시 결과는 없고 검사 전후 소스·생성 파일·패키지는 같았다. 편집기 race의 네이티브 내보내기 5개는 모두 PASS이며 실제 자격 증명/Ollama 2개만 제외했다. gameplayer는 이 2개와 해당 실행기에서 지원하지 않는 내보내기 5개를 제외했다. 이전 소스 455개의 7/7 제외와 구분한다. 여섯 검사군은 순차 실행하고 race는 패키지 동시 실행 수 1을 사용했으며 제품 시간 제한·검사 판정은 바꾸지 않았다.

원로그·필수 검사·전후 입력과 보존 결과는 [독립 회귀 증거 검토](../build/qa-lifecycle-packaging/regression-evidence-review-20261125-v1/report.json)에 기록한다. 이 결과는 미배포 `package-v2`의 CPU·정적 인수다. 준비 응답은 검사기가 대신 보내며 실제 작성 UI·GPU·Windows/Intel Mac 실행, 실제 AI 제공자, Apple 공증·Windows 게시자 서명과 공식 배포는 남아 있다. 개발 표기 1.15.0 build 16은 빌드 기록과 Mac plist 기준이며 Windows 파일 속성의 VERSIONINFO는 기존 값이다. 버전 정보 동기화·예제 갱신·공개 배포 마감은 BUILD-02·05에 남긴다. CORE-06·BUILD-05와 전체 103개 작업의 86/14/3 상태는 유지한다.

## 남은 구현과 검증 목록 갱신 당시 · 2026년 11월 25일

[남은 구현과 검증](REMAINING-WORK.ko.md)에 현재 로드맵의 23개 분야·103개 작업 전체를 대조했다. 자연어 제작, 앱 내부 AI 연결 설정, WebView 없는 UI, 프로세스 분리, GPU API·물리, 공용 에셋·멀티레벨, 네이티브 배포라는 사용자 목표와 연결되는 범주를 확인했다. 우선순위·작업 ID·상태는 로드맵과 유지하고, 첫 완성 게임까지의 구현 순서와 장기 후보를 구분했다.

초기 독립 기획 리뷰에서는 ID의 누락·중복·상태 불일치는 없었고, 날짜와 레벨 재방문 검증의 진행 설명이 낡았음을 발견했다. 기준일을 11월 25일로 맞추고 소스 수정·대상 일반/race 검사 통과, 첫 패키지의 실행 실패, 수정본의 새 패키지·전체 회귀 미실행을 분리했다. 과거 검사 이력은 로드맵에 보존하고 남은 작업 문서는 현재 범위 중심으로 줄였다. 소스 구현과 공식 배포를 혼동하지 않도록 첫 미배포 패키지도 별도 행으로 표시했다.

검토 범위는 README·남은 작업 목록·로드맵·코드/기획 리뷰의 다섯 문서다. 수정 후 ID·상태·우선순위·링크·앵커·표와 최신 근거를 대조한 결과를 [문서 검증 기록](../build/qa-remaining-work-20261125-01/report.json)에 남긴다. 이번 목록 갱신으로 제품 코드·계약·실행 파일은 바꾸지 않았고 프로그램 테스트나 빌드는 실행하지 않았다. 이 목록 갱신 당시에는 수정 소스의 새 패키지·실제 게임을 아직 검사하지 않았다. 이후 완료한 CPU·정적 인수는 위 최신 기록을 따른다. 실제 창/GPU·Windows x64/ARM64·Intel Mac, 실제 AI 제공자·공증/게시자 서명은 계속 미확인이다. 소스 수정·실행의 근거와 당시 문서 검증을 구분한다.

## 레벨 재방문 검증 · 소스 수정·대상 회귀 완료 · 2026년 11월 25일

**레벨 재방문 검증 수정 · 2026년 11월 25일:** 실제 편집기·게임 플레이어·테스트가 같은 검증 설정을 사용하도록 연결하고, 새 실행 상태와 구형 작성 자료의 검증 경계를 수정했다. [작성자 보고서](../build/qa-lifecycle-packaging/playback-fix-author-20261125-v1/report.json)의 최종 소스 462개에서 [일반 검사](../build/qa-lifecycle-packaging/playback-fix-cpu-20261125-v2/report.json)와 [race 검사](../build/qa-lifecycle-packaging/playback-fix-race-20261125-v2/report.json)는 각각 상위 8개·하위 포함 29개 PASS, 실패·건너뜀 0이다. 실제 엔진 자식의 레벨 왕복·재시작, 잘못된 복원 상태 거절, 구형 행동 1~6 호환성을 확인했다. [독립 코드·계약 리뷰](../build/qa-lifecycle-packaging/playback-validation-independent-review-20261125-v1/report.json)는 최종 소스·원로그·기존 검증 보존과 포함 파일 20개 불변을 대조했다. **이 소스 수정 시점에는 새 패키지·같은 실제 내보낸 게임의 인수·현재 소스 전체 회귀를 아직 실행하지 않았다.** 이후 완료한 CPU·정적 인수와 남은 실기기·공개 배포 범위는 위 최신 기록을 따른다. 첫 패키지의 실패 기록은 보존하고 CORE-06·BUILD-05 및 전체 103개 작업 상태는 올리지 않는다.

## 네이티브 패키징 연결 · 계약 검토 중 · 2026년 11월 20일

**첫 실제 패키지 인수 당시 · 실행 실패 기록:** [새 패키지의 정적 검증](../build/qa-lifecycle-packaging/package-independent-review-v1.json)은 소스 460개 중 빌드 입력 430개, 세 플랫폼 편집기/템플릿, 서명·파일·포함 바이트 검사를 통과했다. 세 대상의 실제 내보내기와 같은 게임 데이터·Mac 서명도 확인했다. 그러나 [내보낸 Mac 게임의 실제 CPU 실행](../build/qa-lifecycle-packaging/exports-cpu-v2/report.json)은 레벨 왕복의 방문 상태 검사에서 멈췄다. 실제 앱에 있는 `ValidateContext`가 앞선 테스트 호스트에는 빠져 있었고, 실제 검증기가 새 프리팹 실행 상태를 구형 상태로 읽는 경계 문제를 발견했다. 앞선 자동 검사와 정적 빌드 PASS는 보존하되 제품 인수 성공으로 올리지 않는다. 이후 위 11월 25일 기록에서 같은 실제 검증 경로의 소스 수정·대상 회귀를 통과했다. 당시 남아 있던 수정본의 소스 동결·새 패키지·같은 내보내기/왕복 검사는 이후 위 최신 CPU 인수에서 완료했다. 첫 검사 도구의 Windows footer 1바이트 계산 오류는 [별도 감사](../build/qa-lifecycle-packaging/export-driver-footer-review-windows-v2.json)로 수정·구분했으며 제품 실패를 감추지 않는다.

목표는 제작한 프로젝트 12를 실제 새 게임 실행 파일에 넣는 경로를 닫는 것이다. 별도 출력·명시 버전/빌드 번호·실패 보존·기존 출력 거절을 개발 도구 진입점에 안내한다. local 1.15.0 build16 패키지는 미배포로 기록한다. macOS SDK와 LLVM-MinGW가 필요한 통합 빌드 제약, 임시 서명과 공증/게시자 서명의 차이, CPU 파이프 검사와 실제 창/GPU의 차이를 설명서와 대조한다. 새 패키징 성공만으로 CORE-06·BUILD-05 전체를 완료로 올리지 않는다.

[새 기준선과 보호 범위](../build/qa-lifecycle-packaging/baseline-independent-review-v1.json)는 소스 455개·루트 문서 6개·보호 파일 4,012개이며, [배포 연결 계약](LIFECYCLE-CONTRACT.ko.md#일곱-번째-구현-빌드-입력과-네이티브-게임-배포의-일치)을 기준으로 구현 후 코드·기획 리뷰와 같은 경로 재현 결과를 추가한다.

실제 Go 소비자 계약을 사용하는 생성·검증 도구와 별도 물리 사본 패키징 도구의 소스 구현을 마쳤다. [계약 도구 검토·검사](../build/qa-lifecycle-packaging/contract-report-v1.json)는 Go 상위 6개/하위 포함 86개와 Python 10개를, [출력·실패 처리 검사](../build/qa-lifecycle-packaging/workflow-author-report-v1.json)는 16개를 통과했다. 독립 리뷰에서 발견한 미추적 포함 파일, viewer·라이선스 대조, 컴파일러 기록, 과거 산출물/현재 소비자 경계와 설명서의 낡은 직접 빌드 안내를 보완했다. 이 도구 검사를 마친 당시에는 세 플랫폼 실빌드·실제 게임 내보내기를 수행하지 않았다. 이후의 정적 빌드 성공과 실제 내보낸 게임의 실행 실패는 위 최신 인수 기록에 구분한다.

## 공개 제작·프리팹 컴파일 · 계약·소스 대조 완료 · 2026년 11월 20일

양쪽 행동 창의 소스에 생성 원본·네 입력 종류·부모·활성·루트 배치·결과 저장을 연결했다. 기본 부모 없음·활성 켜짐·원점/회전 0/크기 1, 입력 합계 32와 살아 있는 상태 한도, 액터 초기값 없음, 공용 함수 입력 범위를 두 설명서와 대조했다. 생성 사용처는 정적 배치와 구분하고 원본 내부 자기 참조를 제외한 외부 생성 참조가 남으면 삭제를 거절한다. 프로젝트 12의 HTML 비지원은 양쪽 내보내기 진입점에서 파일 창을 열기 전에 안내한다. 기존 배포 기능과 별도 개발·컴파일/CPU 검사·실제 화면 미확인을 구분한다.

[계약 세 번째 검토](../build/qa-lifecycle-authoring/contract-review-v3/report.json)는 프로젝트 12 안의 수정하지 않은 행동 1·2가 종전 종료 흐름을 유지하는 경계까지 확인했다. 새 제작 경로의 소스 구현과 실제 화면·배포 인수를 구분한다. 보존한 엔진 3 템플릿과 개발 소스 엔진 5가 달라 새 게임 내보내기 성공으로 안내하지 않는다.

[개발 도움말·진입점 최종 독립 검토](../build/qa-lifecycle-authoring/authoring-planning-review-v2.json)는 조작 액터 한도를 유효하게 활성인 최대 1개로 명확히 하고 루트 기본 변환을 실제 코드에 맞춰 보완했다. 비활성 조작 액터는 함께 존재할 수 있으며, 구형 형식과 기본 모드의 기존 요구는 유지한다. [문서 집계 검사](../build/qa-lifecycle-authoring/root-document-review-v1.json)는 당시 103개 ID·23개 분야·86/14/3 상태와 링크·앵커를 대조했다. [최종 진행 문서 검토](../build/qa-lifecycle-authoring/root-document-review-v2.json)에서 ID·상태·링크·표와 완료 표현을 대조한다.

[현재 공개 작성 소스의 전체 CPU 검사](../build/qa-lifecycle-authoring/runs/final-v3/report.json)는 455개 고정 입력에서 Node 312개·Go race 857개·gameplayer 852개·Python 계약 4개와 go vet를 통과했다. 각 Go 실행의 기존 자격 증명/Ollama 2개와 내보내기 5개 제외는 유지한다. 실제 작성 폼의 조작성·GPU·지원 실기기·새 템플릿과 내보내기가 남아 CORE-06을 완료로 올리지 않는다. 테스트 도구의 누적 시간 계산과 실행 순서 조정은 제품 기본값·시간 제한을 바꾸지 않는다.

최종 문서 리뷰에서 로드맵 상단에 남은 ‘전체 회귀 진행 중’ 요약을 현재 완료 기록에 맞췄다. 동결한 수명 계약의 ‘아직 구현하지 않았다’·‘다음 구현’·잔여 연결 표현은 각 계약을 작성하던 시점의 계획이다. 현재 구현·검증 상태는 이 최상단 마감 기록과 로드맵·남은 작업 목록을 기준으로 읽는다. 계약의 버전·기본값·한도 내용과 루트/개발본 사본은 변경하지 않는다.

다음은 착수 당시 제작 흐름의 정의다. 제작자가 기존 네이티브 행동 창에서 프리팹을 고르고 생성 입력·부모·배치·활성·결과를 지정한 뒤 저장·플레이·네이티브 배포까지 이어지는 흐름을 연결한다. [여섯 번째 계약](LIFECYCLE-CONTRACT.ko.md#여섯-번째-구현-공개-제작-형식과-프리팹-컴파일)에 새 형식·기본값·한도·전역 참조·생성 전용 에셋·UI/AI·인수와 프로젝트 12의 HTML 출력 비지원 안내를 정의했다. 실제 구현 및 독립 계약 리뷰를 진행 중이며 새 기능을 공식 제품으로 안내하지 않는다.

[착수 기준선](../build/qa-lifecycle-authoring/baseline.json)과 [준비 검토](../build/qa-lifecycle-authoring/baseline-parent-review.json)는 소스 439개·진행 문서 6개와 보호 파일 3,014개를 확인한다. 기존 내부 프로그램 전체 회귀는 해당 시점의 근거로 유지하며 새 제작 경로의 성공으로 표시하지 않는다. CORE-06과 103개 작업의 86/14/3 상태는 유지한다.

## 생성 프리팹의 비공개 실행 문맥 · 계약·소스 대조 완료 · 2026년 11월 20일

제작 목표는 같은 프리팹을 여러 번 생성해도 각 체력·규칙·함수·신호가 독립적으로 실행되고, 의도한 외부 변수·신호만 공유하는 것이다. 이 단계는 내부 실행·복원 연결이며 공개 제작 폼이나 새 배포 기능으로 안내하지 않는다. 공식 1.13·프리팹 후보·앞선 표시 단계와 현재 프로그램 소스를 README·남은 작업 목록·통신 문서에서 구분한다. CORE-06과 전체 103개 작업의 **대기 86·진행 중 14·구현 후 검증 중 3** 상태를 유지한다.

[첫 계약 리뷰](../build/qa-lifecycle-programs/contract-review-v1/report.json)와 [전이 규칙 보강](../build/qa-lifecycle-programs/contract-review-v1/wire-addendum.json)의 지적을 반영했다. 죽은 참조·슬롯 주소, 생성 순서·기존 이름 작업 의미, 합산 한도와 살아남은 인스턴스의 소유권·연결·시작 상태를 명시했다. 기본 부모 없음·활성 켜짐, 첫 활성화 때 한 번 시작, 비활성 타이머 정지·대기 취소, 삭제 후 정리와 레벨 재방문 복원을 실제 구현과 대조했다. 관문 목적지는 외부 포탈 입력으로 분리하고 원본 카탈로그를 바꾸지 않는다.

[최종 계약·진입 안내 독립 리뷰](../build/qa-lifecycle-programs/final-plan-review-v1.json)는 생성 세대 순서와 전체 후보 프레임의 한도를 확인했다. 후속 전송 오류에도 마지막 화면이 남는다는 문구는 호스트 오류·중지·방문 상태 삭제 경로와 달라, 잘못된 프레임을 게시하지 않고 기존 오류/중지 경로를 따르며 화면·방문 상태 보존을 보장하지 않는 것으로 정정했다. 같은 실제 경로를 다시 대조했다. 생성용 프로그램 자료의 한도와 실제 살아 있는 인스턴스의 한도를 분리하고, 기본값을 채운 자료에도 한도를 적용한다.

형식·실제 물리·Goja·별도 엔진 프로세스의 개별 검사와 교차 리뷰는 완료했다. [앞선 내부 프로그램 단계의 고정 소스 439개 전체 자동 회귀](../build/qa-lifecycle-programs/runs/final/report.json)는 Node **297개**, Go race **812개**, gameplayer **807개**(Go 하위 검사 포함), Python 계약 **4개**와 go vet를 통과했다. 새 필수 검사의 누락·건너뜀·캐시 결과는 없다. 각 Go 실행의 기존 제외 7개는 실제 자격 증명/Ollama 2개와 내보내기 5개다. race의 내보내기는 개발 소스 엔진 5와 보존한 엔진 3 템플릿의 불일치, gameplayer의 내보내기는 해당 실행기의 비지원으로 건너뛰었다. 이를 새 네이티브 게임 배포 성공으로 표시하지 않는다. 공개 제작 문법·폼·프리팹 컴파일·저장/AI·새 템플릿과 내보내기, 실제 Metal/OpenGL/D3D11·지원 실기기 인수는 남은 작업이다. 새 공개 기능을 만들 때 한도와 오류·복구 설명을 해당 진입점 및 사용자 설명서에 함께 연결한다.

## 장치 오류 복구의 제작 흐름 · 소스·안내 대조 완료 · 2026년 11월 20일

장치 오류가 발생하면 호스트의 중지를 확인하고 화면을 복구한다. 편집기는 1초 간격으로 복구를 시도하되 플레이를 자동 시작하지 않으며, 게임은 R/다시 시작의 명시적인 의도가 있어야 복구 성공 후 처음부터 실행한다. 오류가 반복될 때 앱 재실행·장치 확인 안내를 제공한다. 이 동작을 분리 개발 소스의 두 사용자 도움말과 [수명 계약](LIFECYCLE-CONTRACT.ko.md), 통신 안내에 반영했다. 공식 1.13의 기능이나 실기기 확인 결과로 안내하지 않는다.

기존 게임의 토큰 없는 오류에도 중지를 허용하지만 플레이어의 저장·편집 권한은 확장하지 않는다. 실제 소스로 만든 플레이어의 새 형식 8항목·이전 형식 5항목과 편집기 호스트 회귀를 통과했다. 최초 장치 실패·지연 상태·GPU 종료 미확인 경계도 소스를 수정하고 CPU 재현을 확인했다. [독립 기획 리뷰](../build/qa-lifecycle-render/native-plan-review-v1.json)는 최종 양쪽 UI 진입점·두 도움말·기본값·계약·실패/재시도 시나리오와 근거를 대조했다. ‘매 오류마다 새 중지 확인’이라는 모호한 설명은 정상에서 오류 상태로 바뀔 때 확인하고, 같은 오류 중 반복 요청은 합치며 늦은 실행 상태는 다시 중지하도록 바로잡았다. 완료를 확인하지 못한 GL 작업은 복구 성공으로 표시하지 않는다.

공식 1.13·미배포 1.14 후보·객체 수명 개발본을 계속 구분한다. 고정 소스 431개의 자동 회귀와 네이티브 CPU/컴파일 결과는 [최종 검사](../build/qa-lifecycle-render/runs/final/report.json)·[독립 종결 점검](../build/qa-lifecycle-render/post-run-review.json)에 연결했다. 공개 생성 폼·생성용 프리팹의 비공개 행동·저장/AI·새 템플릿 내보내기가 남아 CORE-06과 103개 작업의 86/14/3 상태를 유지한다. 지원 실기기·GPU·초기 변환의 색상 동등성·서명·정식 배포 검증은 계속 남는다.

## 남은 구현과 검증 목록 리뷰 · 2026년 11월 20일

아래는 목록을 처음 작성한 시점의 기록이다. 당시 발견한 장치 복구 소스 누락은 위 후속 구현에서 보완했고, 현재 목록은 실기기 인수와 배포 미완료를 구분한다. 당시 링크·표 집계는 해당 보고서에 고정된 문서에 대한 값이다.

[남은 구현과 검증](REMAINING-WORK.ko.md)에 기존 로드맵 23개 분야·103개 ID 전체를 정리하고 README와 로드맵에서 연결했다. 우선순위·상태는 기준 로드맵과 같으며 대기 86·진행 중 14·구현 후 검증 중 3이다. 실제 제작 목표·기존 진입점·기본 제공 기능·플랫폼 제약·사용자 설명 범위와 첫 완성 게임의 인수 시나리오를 대조했다. 공식 1.13, 미배포 1.14 프리팹 후보, 별도 객체 수명 개발을 구분하고 P3를 첫 출시의 필수 조건으로 만들지 않았다.

작성자와 다른 검토자가 ID·상태·우선순위·범위 및 링크를 검토했다. 발견한 세 가지 표현을 수정했다. 수명 표의 호스트 준비·ACK·그리기 예산을 일괄 미구현으로 적은 부분은 소스 연결과 미검증 경계로 고쳤다. 이전 409개 입력의 엔진 통신 검사에 붙은 ‘이번 전체 회귀’는 과거 단계의 결과임을 명시했다. 새 목록에서 빠른 레벨 전환 제한을 새 미구현으로 읽히게 한 문구는 기존 제한의 유지·확장 검증으로 바로잡았다. 같은 ID·상태·링크 대조를 수정 후 다시 통과했고, 로컬 파일·앵커·이미지 참조 558개와 표 810행을 확인했다.

새로 확인한 Mac 장치 복구 미구현과 Windows 최초 준비 실패 후 복구 경계는 후속 작업으로 남겼다. 지원 실기기·GPU·실제 AI 제공자·공증/게시자 서명과 새 템플릿의 최종 내보내기도 계속 미확인이다. 이번 목록 정리는 제품 배포를 바꾸지 않는다. 병행 중이던 네이티브 소스의 좁은 수정·CPU/컴파일 검증은 [코드 리뷰](CODE-REVIEW.ko.md#실행-중-객체-수명--네이티브-자원-연결-검토-중--2026년-11월-20일)에 별도 기록했다. 문서 대조 결과는 [검증 기록](../build/qa-remaining-work-20261120-01/report.json)에 남긴다.

## 실행 중 객체 수명 · 네이티브 표시 연결 검토 중 · 2026년 11월 20일

아래는 최종 소스 동결 전의 기록이며, 소스·안내·자동 회귀의 마감은 위 후속 기록을 따른다.

[로드맵](ROADMAP.ko.md)의 23개 영역·103개 작업과 86/14/3 상태 집계를 유지한다. 새 연결은 기존 장면 4 이상의 플레이에서 자원 준비·응답·전체 표시를 사용하도록 만드는 단계이며 공개 생성 폼·프리팹 비공개 행동 컴파일·AI/저장·배포까지 완성한 기능으로 안내하지 않는다. 이전 형식 1~3의 물리 의미는 보존한다.

[수명 계약](LIFECYCLE-CONTRACT.ko.md#네-번째-구현-네이티브-자원-준비와-표시)에 환경/공유 자원과 인스턴스 예산, 토큰·번호·응답 기한·취소, 객체 0개·카메라·실패 복원을 명시했다. 준비/플레이 중 그래픽 API 변경은 중지 후 하도록 양쪽 진입점과 도움말에 안내한다. 원본 로컬 기준의 색/조명 bake는 기존 회전·배율 장면과 차이가 있을 수 있으며 시각적 동등성을 확인하지 않았다. 최종 GPU·배포 인수와 모든 지원 실기기의 실행은 계속 남겨 두고, CPU 피어 검사나 교차 컴파일을 해당 검증의 성공으로 세지 않는다. 최종 소스 동결 뒤 같은 문서와 실제 근거를 독립 재검토한다.

## 실행 중 객체 수명 · 프로세스 연결과 남은 제작 경로 · 2026년 11월 20일

[로드맵](ROADMAP.ko.md)의 **23개 영역·103개 작업, 대기 86·진행 중 14·구현 후 검증 중 3**을 유지한다. 실제 분리 엔진 프로세스까지 생성·삭제·참조·전체 상태 전달을 연결했지만 제작자가 편집기에서 만들고 저장·내보내는 경로가 남아 CORE-06을 완료 처리하지 않는다. 이전 내부 VM 검사와 이번 실제 프로세스 검사를 구분한다.

제작 목표인 적·탄환·드롭 아이템과 조작 대상 교체를 컴파일된 규칙 자료로 검사했다. 생성 부모 기본값은 null, actor 초기값은 null이며 공용 함수는 인자와 자기 지역값을 통해 대상을 받는다. 정적 구조·타입으로 판별 가능한 잘못된 자료는 엔진 준비 완료 전에 거부하고, 동적 생존·기능·계산값은 실행 시 검사한다. 같은 게임의 논리 참조와 매 방문마다 달라지는 수신 토큰을 구분해 재방문에서 살아 있는 객체는 복원하고 늦은 이전 frame은 거절한다. 실제 앱이 이 토큰과 준비 자원을 발급·교체하는 UI 경로는 아직 남아 있다.

[수명 계약](LIFECYCLE-CONTRACT.ko.md#세-번째-구현-컴파일된-행동과-실제-엔진-통신)에 Start/문맥/원본/공용 함수/Frame의 한도, v4 협상과 명시적인 compiled 행동 검증, 공개 문법·GPU·배포 미연결을 반영했다. 루트 README·로드맵의 진입 안내와 분리 작업 사본 README·통신 문서의 첫 안내를 맞췄다. 기존 엔진 3 템플릿을 보존하므로 새 소스의 내보내기 계약과 일치하지 않으며, 실제 포함 파일 갱신 없이 버전 표시만 바꿔 배포하지 않는다.

이 단계에서는 새 네이티브 창·GPU·공식 배포를 실행 검증하지 않았다. macOS/Windows의 자원 설치 실패·ACK·표시 목록 교체, 실제 Windows x64/ARM64·Intel Mac·Direct3D, 제작 폼·사용자 도움말·공개 저장/AI·내보낸 게임 인수는 후속 범위에 유지한다. 사용자 도움말에는 내부 실행 자료를 제공 기능으로 추가하지 않는다.

[전체 회귀](../build/qa-lifecycle-wire/runs/final/report.json)의 통과와 엔진 3 템플릿 때문에 수행하지 못한 내보내기 5개를 따로 표시했다. [독립 문서 리뷰](../build/qa-lifecycle-wire/document-review.json)에서 정적 구조 오류의 준비 전 거절과 실행 중 생존·기능·계산값 검사를 구별하도록 문구를 보강했고, 이전 238/600/590개 검사 기록을 앞선 내부 단계로 명시했다. 엔진 방문 토큰 구현과 아직 남은 네이티브 자원/표시 적용도 구분한다. [마감 점검](../build/qa-lifecycle-wire/closing-report.json)은 현재 목록·링크·소스/보고서 대조이며 모든 지원 실기기의 인수를 뜻하지 않는다.

[Windows 교차 빌드 결과](../build/qa-lifecycle-wire/windows-runtime-closing-report.json)도 제작자가 실행할 수 있는 완성품과 구분했다. x64·ARM64 테스트 EXE 4개는 생성됐지만 Wine 서버의 로컬 소켓 bind 거절로 실제 Go 검사는 시작하지 못했다. 실행·네이티브 UI·GPU·배포 게임 검증을 완료한 것으로 표시하지 않으며 실제 Windows와 ARM64의 인수는 계속 남긴다.

## 부족한 기능 목록 · 내부 실행 통합 반영 · 2026년 11월 20일

미래 구현 항목을 [로드맵](ROADMAP.ko.md) 한 파일에서 찾도록 현재 기반·남은 범위·우선순위·완료 기준·진행 상태를 유지한다. **23개 영역·103개 작업, 대기 86·진행 중 14·구현 후 검증 중 3**이며 이번 내부 구현만으로 전체 완료 기준을 충족한 행은 없다. 사용자 요구와 작업 ID 연결, 개발 순서와 통합 인수 시나리오도 그대로 적용한다.

이번 기록은 CORE-06의 내부 실행 통합을 반영한다. 생성·삭제·활성 전환과 약한 actor 참조가 실제 simulation·물리·행동 검사에서 동작하며, 메시 자원을 객체 ID와 분리해 준비할 수 있다. 제작자가 사용하는 네이티브 폼이나 자연어 변경안·저장 형식·GPU·배포 게임 경로는 아직 제공하지 않는다. 공식 1.13과 미배포 1.14 프리팹 후보, 그와 분리된 수명 구현의 위치를 README·로드맵·[수명 계약](LIFECYCLE-CONTRACT.ko.md)에 구분했다.

제작 목표는 적과 탄환을 만들고 접촉으로 적을 없애며 아이템을 생성하는 규칙, 객체 비활성·재활성, 조작 대상 교체, 레벨 왕복에서 참조와 상태 보존이다. 내부 검사에서 확인한 부분과 이후 사용자가 실제 편집·저장·플레이·내보내기로 재현해야 할 부분을 나눴다. controller가 없는 동안에도 물리·일반 행동은 계속하고 카메라 초점을 유지하며, 교체 전에 눌렀던 점프·E 입력을 새 대상에 재생하지 않는다. 수집 객체 삭제는 누적 점수를 줄이지 않는다.

새 제약도 계약과 진행 표에 반영했다. trigger pair는 충돌체의 부피 겹침 질의가 아니라 영역 안의 중심점 검사다. 준비한 메시는 현재의 로컬 기하·색/조명이며 동적 조명이나 네이티브 GPU 캐시 구현을 뜻하지 않는다. 프리팹 전체 비공개 행동 복제, 일반 세이브게임·물리 운동 상태 복원, 공개 카탈로그의 실제 메시/충돌체 일치와 전체 렌더 예산은 후속 작업이다. 내부 개발 API뿐이므로 사용자 도움말에 제공 기능으로 추가하지 않는다. 독립 리뷰에서 인수 시나리오의 ‘남은 참조가 없다’는 표현이 삭제된 대상을 가리키는 약한 참조까지 제거하는 의미로 읽힐 수 있음을 발견해, 참조를 보존하면서 안전하게 무효로 판정하는 정책으로 정정했다.

독립 검토는 목표·진입점·기본값·한도·플랫폼·설명서와 인수 시나리오가 실제 제품 경계와 맞는지 확인한다. [독립 문서 리뷰](../build/qa-lifecycle-world/document-review.json), [코드 리뷰](CODE-REVIEW.ko.md#실행-중-객체-수명--내부-실행-통합-리뷰--2026년-11월-20일), [전체 회귀](../build/qa-lifecycle-world/runs/final-v2/report.json), [문서 마감 점검](../build/qa-lifecycle-world/closing-report.json)에 검토와 검증 근거를 연결한다. 실기기 Windows x64/ARM64·Intel Mac·최소 OS/GPU·접근성·IME·다중 모니터·실제 AI 제공자·공증/게시자 서명은 계속 후속 목록에 남긴다. 기존 1.14 후보의 도구 접근 제한과 미확인 최종 UI 동작도 이 내부 검사로 완료 처리하지 않는다.

## 실행 중 객체 수명 · 기반과 남은 제작 경로 · 2026년 11월 20일

[로드맵](ROADMAP.ko.md)의 **23개 영역·103개 작업**을 유지하며 CORE-06을 진행 중으로 옮겼다. 현재 집계는 **대기 86·진행 중 14·구현 후 검증 중 3**이다. 별도 `build/workspaces/lifecycle`의 내부 기반 구현에 착수한 상태이며, 공식 1.13·검증 중인 1.14 후보와 구분한다. 아래 과거 기록의 87/13/3은 당시 집계다.

[수명 계약](LIFECYCLE-CONTRACT.ko.md)의 목표는 제작자가 네이티브 행동 창에서 객체·프리팹을 생성하고 결과 참조로 상호작용·활성 변경·삭제하는 흐름이다. 기본 부모 없음·활성 켜짐, nullable 참조의 존재/활성 질의와 실제 사용 시 기능 확인, controller 없음/교체 시 입력·카메라 정책, 레벨 왕복·재시작과 배포 원본 포함 관계를 검토했다. 폼·수식·일반 객체 접촉·물리/렌더 자원·저장/내보내기까지 구현해야 전체 작업을 완료할 수 있다.

별도 검토자가 이전 방문 frame을 논리 session·level·revision으로만 구분할 수 없다는 문제를 발견했다. 방문마다 새 수신 토큰을 사용하고 참조·방문 저장 상태와 분리하는 요구를 계약과 인수 시나리오에 추가했다. 분리 작업 사본의 조사 링크도 근거 파일을 바이트 그대로 복사해 해결했다. [독립 기획·코드 리뷰](../build/qa-lifecycle-planning/contract-macos-review.json)는 수정 후 같은 문서·연결을 확인했다.

이번 내부 기반은 새 제품 기능으로 배포하지 않았다. 기존 1.14의 실제 Mac 도움말/종료 세 경로, 실제 Windows·Intel Mac·Direct3D 11·AI 제공자 검증은 그대로 미확인이다. 소스 검증을 그 환경의 성공으로 바꾸지 않으며, 현재 제작 안내나 앱 도움말에 미완성 생성 기능을 제공한다고 추가하지 않았다.

[검증·문서 대조](../build/qa-lifecycle-foundation/closing-report.json)에서 현재 작업 수·상태·로컬 링크·표와 검사된 소스, 동결 후보 및 공식 배포 보존을 함께 확인했다. 실제 엔진 VM의 스냅샷/참조 호환성과 기존 회귀 통과는 내부 기반의 증거이며, 아직 사용자 행동 폼이나 물리·표시·배포에 연결하지 않은 기능을 완성품으로 안내하지 않는다. [자동 검사](../build/qa-lifecycle-foundation/automated-report.json)의 자격 증명·로컬 모델과 gameplayer 내보내기 건너뜀도 미검증 범위로 유지한다.

최종 참조 파서 리뷰에서 null 주변의 비JSON 공백 허용을 수정한 뒤 [영향 패키지 검사](../build/qa-lifecycle-foundation/null-fix-regressions.json)를 별도로 수행했다. 첫 전체 검사와 후속 검사의 소스·결과를 합쳐 한 번에 실행한 검사처럼 표시하지 않는다. 이 수정은 내부 입력 경계이며 제작자에게 새 설정이나 제약을 추가하지 않는다.

## 1.14 격리 후보 · 진행 기록과 남은 배포 조건 · 2026년 11월 20일

[로드맵](ROADMAP.ko.md)에 제품 249개·QA 138개를 고정한 후보, 전체 자동 검사·13종 호스트 회귀, 두 자료의 네이티브 3종/HTML 총 여덟 내보내기와 Mac 왕복 결과를 추가했다. **103개 작업의 상태 87/13/3은 유지**한다. 이 결과는 일부 세부 기능의 개발 검증이며 전체 제품·상위 작업·모든 플랫폼 완료를 뜻하지 않는다. 후보의 QA 문서는 빌드 당시 내용으로 고정되어 있고 이 후속 진행 기록은 작업 트리의 문서만 갱신한다.

Mac 도움말 원문·GPU 네 경로와 설명서 예제는 확인했으나 컴퓨터 제어 도구의 앱 접근 제한으로 Metal 편집기의 도움말 메뉴·Command+Q, Metal 게임의 창 닫기, OpenGL 게임의 Command+Q 세 경로를 수행하지 못했다. 테스트용 프로세스 정리는 제외 사례로 남기고 미확인 항목을 완료 처리하지 않는다. 후보 도움말은 개발·미배포 안내를 유지하므로 정식 안내·예제와 후속 검증을 맞추기 전 공식 게시하지 않는다. 공식 1.13 제공 범위와 소스 빌드 시 포함 파일의 차이는 README에도 유지한다.

Windows Wine에서는 후보의 실제 내장 UI 제작·저장·재시작·도움말·정상 종료, 내보낸 게임의 왕복·OpenGL·일반 종료 다섯 경로를 확인했다. 마지막 보존 검사에서 감지한 현재 네 문서 갱신은 이 진행 기록 작성이며 실행했던 후보의 제품·QA 입력 변경과 구분한다. [별도 게임 마감 기록](../build/qa-prefab-windows/final-game-closing-report.json)에 네 파일의 정확한 전후 해시와 그 외 입력 불변을 확인하고 원래 실패를 보존한다. 실기기 Windows·ARM64·Direct3D 검증과 공식 게시를 완료 처리하지 않는다.

이번 추가 기록의 독립 리뷰·링크·집계와 공식 파일 보존은 [후보 진행 문서 점검](../build/qa-prefab-candidate-progress-docs/report.json)에 남긴다. [이전 개발 문서 점검](../build/qa-prefab-development-docs/report.json)은 당시 문서 해시와 함께 보존한다. 새 제품 제약이나 UI 기본값 변경은 없으며 도구 접근 제한은 이번 검증 환경의 제약이다.

## 1.14 프리팹 · 개발 제작 흐름과 후속 목록 갱신 · 2026년 11월 20일

[로드맵](ROADMAP.ko.md)의 **23개 영역·103개 작업, 대기 87·진행 중 13·구현 후 검증 중 3**을 유지한다. 현재 제공 범위는 공식 1.13이며 새 프리팹은 미배포 개발 기능이다. 이번에는 입력·참조 오류 네 건의 수정과 동일 재현 통과, v3의 상태 격리·네 종류 연결 변경·두 레벨 전파, Mac/Windows의 실제 UI 변경 결과를 반영했다. 남은 최종 패키지·네이티브 게임·실기기 검증과 중첩/변형·런타임 생성은 별도로 남긴다. 아래 이전 기록의 ‘오류 미해결·연결 변경 무변경 검사’는 당시 상태다.

[프리팹 제작 안내](PREFAB-GUIDE.ko.md)에서 콘텐츠 드로어·기존 네이티브 폼·로컬 자연어 진입, 선택 계층과 명시적 규칙 캡처, 네 종류 외부 연결, 원본 전파와 개별 재정의, 복원·원본 적용·연결 해제·삭제를 제작자의 순서로 설명한다. AI 키 없이도 로컬 진입을 사용할 수 있지만 자연어 입력만으로 확인 없이 변경을 적용하지 않는다. 필수 입력은 제작자가 연결한다. 일반 신호 이름과 정의 내부 참조 문법을 구별하며, 관문 삭제는 기존 연결만 시작점으로 보정하고 필수 목적지 레벨 삭제는 재연결 또는 연결 해제 후 참조 정리를 안내한다.

두 도움말의 프리팹 **15문단**과 개발용 작업실 예제를 대조했다. 예제는 같은 문 원본을 두 레벨에 배치해 각자의 상태·포탈 입력과 색 재정의를 보존한다. 시작·반복 E·왕복·변수 초기값·원본 변경·선택 복원의 완료 시나리오는 [예제 결과](../build/qa-prefab-workshop/report.json)와 [독립 검토](../build/qa-prefab-workshop/review.json)에 기록했다. 이 예제 검사는 v2 개발 호스트 결과이며 최종 후보에서 다시 확인한다. 공식 examples에 게시하거나 배포 가능한 완성 게임으로 소개하지 않는다.

README의 빌드 기본값을 소스의 1.14 build 15·프로젝트 11과 맞추면서 포함된 공식 1.13 helper·템플릿과의 차이를 유지했다. 편집 원본 11, 펼친 게임 데이터 10, 장면별 필요한 기존 버전의 구분을 설명한다. 구버전은 원본을 조용히 손상하지 않고 거부하며 실제 공식 1.13 검증 근거를 연결했다. Mac Apple Silicon 두 GPU·Windows Wine 검사를 실기기 전체 검증으로 표시하지 않는다.

문서의 작업 ID·상태·목차·표·로컬 링크·두 도움말 일치와 공식 배포물 보존은 [이번 문서 점검](../build/qa-prefab-development-docs/report.json)에 남긴다. 코드 흐름·오류 수정·재검사 범위는 [코드 리뷰](CODE-REVIEW.ko.md)에 따로 기록한다. 제작 안내·예제·이번 로드맵 변경은 별도 검토자가 검토하며 후속 최종 후보 검증을 대신하지 않는다.

## 부족한 기능 목록 · 1.14 호스트 연결 후 상태 갱신 · 2026년 11월 20일

사용자의 미래 구현 항목 파일 정리 요청에 따라 [로드맵](ROADMAP.ko.md)의 **23개 영역·103개 작업**을 현재 코드·검사 결과와 다시 대조했다. **대기 87·진행 중 13·구현 후 검증 중 3**은 유지한다. 기능별 남은 범위·우선순위·완료 기준, Unreal·Unity 비교와 목표 차별점, 사용자 요구·선행 관계·16개 통합 시나리오를 한 파일에서 찾을 수 있다. README의 바로가기와 소스 빌드 주의점도 같은 상태로 맞췄다.

이번 갱신은 진행 중인 프리팹 구현과 공식 1.13 제공 범위를 구별하는 문서 작업이다. 프리팹 호스트의 8개 명령, 일반 편집 역반영, 실제 파이프의 저장·실행 취소·플레이가 연결된 뒤에도 남아 있던 ‘미연결’ 설명을 수정했다. 코어 단위·race, 네이티브 폼 전용, 실제 Go 호스트·엔진, 최종 배포본·실기기 검증을 서로 다른 근거로 기록한다. 병행 개발에서 마무리한 [Mac 실제 UI·호스트 검사](../build/qa-prefab-macos/actual-host-report.json)와 [Wine의 Windows UI·호스트 검사](../build/qa-prefab-windows/actual-host-report.json)도 보고서에 명시한 범위로 반영했다. Mac은 8개 명령의 실제 호스트 처리와 두 GPU 경로를 확인했으며, 연결 변경 명령은 기존 연결을 그대로 제출한 무변경 응답 검사다. Windows의 이번 실제 UI 쓰기는 생성·원본 수정·배치이며 나머지 명령은 별도 폼·호스트 검사 범위다.

| 발견 사항 | 문서 반영과 확인 기준 |
| --- | --- |
| 프리팹의 호스트 연결·저장·되돌리기가 이미 검사됐지만 전체가 앞으로 구현할 일로 남아 있었다. | 현재 연결된 부분과 실제 파이프 통과 범위를 명시했다. 여러 레벨 원본 전파는 별도의 Mac 통합 검사 근거로 추가했으며, 같은 레벨의 여러 인스턴스 사이 비공개 상태 격리는 후속 실제 실행 검사로 남겼다. |
| 초기 코어 보고서의 한계값 과잉 거부가 해결된 뒤에도 미해결로 적혀 있었다. | 새 작성 명령·race 보고서의 수정과 같은 경계값 재검사를 연결했다. 과거 보고서는 당시 기록으로 보존한다. |
| 독립 코드 리뷰에서 정상 경로 검사와 다른 입력·참조 문제 4건을 재현했다. | 복원 배열의 null, 실행 순서 맵의 중복 키, 신호 후보 누락, 도착 관문 삭제 보정을 우선순위·영향·수정 후 완료 기준과 함께 남겼다. 문서 갱신만으로 해결 처리하지 않는다. |
| 일반 소스 빌드가 공식 helper·템플릿과 현재 개발 호스트를 섞을 수 있다. | README 개발 명령 앞에 버전·기능 협상 및 같은 후보 패키징이 남았음을 표시했다. 공식 배포물은 1.13이며 소스와 일치한다고 주장하지 않는다. |
| 실제 UI·호스트 연결에서 Mac 삭제 옵션의 잘못된 JSON 타입과 Windows 캡처 규칙 목록의 임시 참조 문제가 발견됐다. | 각 플랫폼 담당자가 수정하고 다른 플랫폼 담당자가 코드 리뷰했다. 같은 실제 UI 경로와 최종 폼 검사로 재확인한 결과를 기록했다. 검사 도구의 재귀·종료 순서 문제는 제품 결함과 구별한다. |
| 개발 UI 통과를 최종 배포·실기기 통과로 확대할 위험이 있었다. | 개발 호스트·helper와 실제 API의 확인 범위를 명시했다. Wine 종료 진단 원인, 실제 Windows·Intel Mac·ARM64 실행 및 같은 최종 후보의 게임 내보내기는 계속 남겨 둔다. |

Unity AI 도구와 Unreal 5.9 Preview의 공식 페이지를 다시 확인했다. 비교 표의 출처·확인일과 Preview·Experimental 범위, 차별점이 아직 사용자 비교 실험으로 입증되지 않았다는 설명을 유지한다. 기초 제작 시스템의 출처는 앞서 확인한 자료를 그대로 사용한다.

작업 ID·상태 합계·우선순위·목차·표·로컬 링크와 공식 버전/템플릿 형식은 [문서 검사 보고서](../build/qa-roadmap-1.14-host-refresh/report.json)에 기록한다. 공식 helper·템플릿·배포물·예제 62개 파일의 변경 전후 해시도 대조한다. 이 검사는 병행 개발 소스 전체의 실행 또는 소스와 공식 실행 파일의 일치를 보장하지 않는다. [독립 기획 리뷰](../build/qa-roadmap-1.14-host-refresh/independent-review.json)에서 목록·근거·검사 스크립트를 대조했다. 추가한 Mac UI 검사 설명의 ‘8개 명령 실제 쓰기’는 연결 변경의 무변경 응답까지 포함한 표현이어서 ‘실제 호스트 처리’로 정정했다. 파이프 보고서에 실행 파일 경로가 없어서 별도의 이전 빌드와 혼동할 수 있었으므로 로드맵에 실제 검사 대상 `qa-prefab-host-v2`를 명시하고 해시 일치를 확인했다.

이 문서 변경으로 제품 기본값·저장 형식·공식 실행 파일을 바꾸지 않았다. 실제 Windows x64/ARM64·Intel Mac·최소 OS/GPU·Direct3D 11·IME·접근성·다중 모니터·장기 사용·실제 AI 제공자·공증/게시자 서명은 계속 후속 작업이다. 아래 같은 날짜의 기록은 호스트 연결 전 문서 상태다.

## 부족한 기능 전체 목록 · 1.13 배포와 1.14 개발 구분 · 2026년 11월 20일

사용자의 미래 구현 항목 파일 정리 요청에 따라 [로드맵](ROADMAP.ko.md)을 갱신했다. **23개 영역·103개 작업, 대기 87·진행 중 13·구현 후 검증 중 3**이다. 각 작업의 현재 기반·남은 범위·우선순위·완료 기준, 사용자 요구와의 연결, 선행 관계와 16개 통합 인수 시나리오를 유지한다. 프리팹의 실제 호스트 연결·일반 편집·저장·플레이·배포에 남은 작업을 같은 파일에 기록했고 README에서 요약으로 바로 이동할 수 있게 했다. 세부 단계와 중첩·변형 프리팹의 후속 후보는 기존 항목 안에서 추적하며 중복 집계하지 않는다.

작성자와 별도 검토자가 사용자 목표, 공식 1.13과 미배포 1.14의 경계, 작업 ID·집계·완료 기준·기술 계약·코어 검사 결과·로컬 근거 링크를 대조했다. Mac·Windows 담당자의 개발 검사 범위를 함께 확인했다. 개발 중 네이티브 폼은 사설 helper 또는 모의 프로토콜 검사이며 실제 호스트의 8개 명령과 연결한 제작·저장·배포 검증은 아직 완료되지 않았다.

| 발견 사항 | 반영한 조치 |
| --- | --- |
| 현재 빌드 설명에 공식 1.12·형식 9가 남아 있었다. | 공식 1.13·프로젝트 10·행동 6·카탈로그 6으로 수정하고 프리팹의 후속 패키징·게임 검증과 구분했다. |
| 1.14 기록이 조사·계약 단계에서 멈춰 코어·폼 개발 검사와 실제 미연결 범위를 알기 어려웠다. | 소스 구현·확인한 검사·앞으로 할 일을 나란히 기록했다. 코어의 한계값 근처 과도한 거부 문제도 알려진 미해결 사항으로 남겼다. |
| 프리팹 완료 기준에 외부 연결·실행 순서·오류의 원자성과 최종 제작 경로가 불명확했다. | EDIT-03 완료 기준을 구체화하고 두 레벨의 문 재사용 시나리오를 추가했다. 중첩·변형은 첫 구현과 구분한 후속 후보로 명시했다. |
| ‘형식 10 장면’이 모든 장면·행동을 일괄 승격한다는 뜻으로 읽혔다. | 프로젝트 11 원본을 배포 프로젝트 10으로 펼치며 개별 장면은 필요한 기존 문법을 보존한다고 정정했다. |
| 외부 비교 자료의 확인 날짜가 문서 앞뒤에서 달랐다. | 실제 재조회한 Unity AI 도구·Unreal 5.9 Preview의 날짜를 11월 20일로 맞췄다. Preview·Experimental 범위와 목표 차별점의 미입증 상태는 유지했다. |

수정 후 같은 문서·계약으로 독립 재검토했으며 위 형식 설명·조회 날짜의 정정과 남은 범위 표시를 확인했다. [독립 기획 리뷰](../build/qa-prefab-runtime/planning-review.json)에 범위·발견 사항·조치·최종 로드맵/README 해시를 남겼다.

문서 점검은 작업 ID·영역·상태·우선순위·목차 집계, 표 구조·로컬 파일/제목 링크, 공식 배포 버전·템플릿 형식과 기존 배포물·예제의 보존을 확인한다. [검사 결과](../build/qa-roadmap-1.14-development/report.json)에 문서 해시와 실행 결과를 남긴다. 이 문서 작업은 새 기능의 구현 리뷰·전체 제품 실행 검사를 대신하지 않으며, 병행 개발 중인 소스와 공식 1.13 실행 파일이 같다는 주장을 하지 않는다.

검사 스크립트도 별도 검토했다. 자동 보고서의 외부 자료 조회 표기가 스크립트 자체의 네트워크 검사로 읽힐 수 있어 작성자의 조회 날짜·출처와 자동 실행 여부를 분리했다. 문서 검사에서는 325개 로컬 파일/제목 링크와 보호 경로의 62개 파일 바이트 보존을 확인했으며, 이 파일 수에는 실행 파일뿐 아니라 템플릿 메타데이터·예제 등이 포함된다.

이번 문서 정리를 위해 제품 코드·번들 도움말·공식 실행 파일을 변경하거나 새 배포를 만들지 않았다. 기존 구현 작업의 코드·검사는 별도 진행 중이다. 실제 Windows x64/ARM64·Intel Mac·최소 OS/GPU·이번 Direct3D 11·IME·접근성·다중 모니터·장기 사용·실제 AI 제공자·공증/게시자 서명은 후속 목록에 남아 있다.

## 대기·작업 취소·변환 보간 · 1.13 최종 기획 리뷰 · 2026년 11월 20일

제작자가 네이티브 행동 목록에서 기다리기·작업 시작/취소·위치/회전 보간을 만들고, “1초 열기 → 3초 기다리기 → 1초 닫기”를 편집기와 배포 게임에서 재현하는 경로를 검토했다. 일반 함수의 대기는 호출자도 기다리고 이름 있는 작업은 결과 없는 함수를 별도 흐름으로 시작한다. 인자·지역값·typed 반환·정확한 소유자/이름 키와 자기 취소·교체의 의미를 기술 계약 및 실제 폼과 맞췄다.

초기값은 소유자 미지정, 이름 ‘작업’, 시간 1초, linear다. 잘못된 초안을 조용히 정상화하지 않으며 XYZ를 명시적으로 초기화하면 0/0/0으로 바뀜을 진입 화면과 두 도움말에 함께 안내한다. 시간 0~600초·흐름/작업 합계 128개·보간 128개·공유 틱 예산 2,048·호출 깊이 8, 0초 대기와 보간의 차이, 로컬 XYZ 범위·각도 수치 보간·정적 대상 조건을 확인했다. 보간 조건은 여섯 번째 actor 요구이며 58개 조회 속성 수는 유지한다.

두 도움말의 [시간 행동 안내](../web/manual.html#timeline) 15문단과 실제 메뉴·카탈로그·예제를 별도 검토자가 대조했다. Mac 실제 도움말 메뉴에서 최종 원문을 확인했고 Windows는 최종 호스트의 제공 본문을 대조했다. [시간 동작 실험실](../examples/Timeline-Lab.vibereal.json)의 E 순서, 일시 정지·교체·취소·왕복·같은 ID·재시작을 실제 게임 검사와 연결한다. 이미 적용한 상태는 기존 방문 수명에 따라 유지하지만 진행 중 작업·대기 프레임·남은 시간은 저장하지 않는다. 세이브게임, 키네마틱 이동 발판, 물리 힘 제어와 프리팹은 별도 후속 작업이다.

새 문법은 장면/프로젝트 10·행동 6이 필요하며 공용 정의만 새 문법인 프로젝트의 호출 레벨 8·행동 4를 유지할 수 있다. 기존 기능의 최소 형식, 무변경/취소의 버전 보존과 구버전 거부 안내를 맞췄다. 모의 AI 검사를 실제 제공자 생성 성공으로 설명하지 않는다.

로드맵과 README의 현재 제공 범위를 공식 1.13.0 build 14 및 6개 예제의 18개 게임으로 갱신했다. [게시](../build/qa-timeline-release-publication-report.json)·[예제 게시](../build/qa-timeline-examples-publication-report.json)와 대상별 검증을 구분한다. 103개 상위 작업은 프리팹·생성/삭제·컬렉션·게임 UI·오디오·세이브·고급 물리 등 남은 전체 완료 기준 때문에 대기 88·진행 12·구현 후 검증 3을 유지한다. 아래 11월 19일 기록의 ‘현재·미배포’는 당시 개발 상태를 뜻한다.

문서 마무리에서도 작성자와 다른 검토자가 README·로드맵·기술 계약·리뷰·검증 문서 10개를 대조했다. Go/Python 검사 수 표기와 바뀐 제목 링크, Wine의 실물 기기 검증 범위, 예제 게시 보고서의 준비/게시 설명을 수정하고 같은 항목을 다시 확인했다. [독립 문서 리뷰](../build/qa-timeline-docs-staged/independent-review.json)와 [최종 문서·배포 일치 검사](../build/qa-timeline-final-docs-report.json)는 14개 문서의 표·로컬 링크, 103개 작업의 고유 ID·영역·상태, 도움말 원문과 현재 배포·예제·백업의 일치를 기록한다. 문서 검토로 미확인 실기기나 실제 제공자 검증을 완료 처리하지 않았다.

## 대기·작업 취소·변환 보간 · 1.13 개발 기획 리뷰 · 2026년 11월 19일

제작자의 인수 시나리오는 **문을 1초 동안 열기 → 3초 기다리기 → 1초 동안 닫기**, 재상호작용으로 이전 작업 교체·취소, 레벨 왕복과 재시작에서 중복 작업 방지다. 일반 함수의 기다리기는 호출자도 멈추고, 이름 있는 작업 시작은 결과 없는 함수를 별도 흐름으로 실행한다. 이름은 소유 액터와 함께 현재 레벨 방문 안에서만 식별한다. 게임 전체의 비동기 예약이나 앱 종료 후 이어 하기로 설명하지 않는다.

양 플랫폼 담당자가 메뉴 진입·기본값·카탈로그·액터 조건·무효 초안 보존·취소와 [시간 행동 계약](TIMELINE-CONTRACT.ko.md)을 대조했다. 소유자 미지정·이름 ‘작업’·1초·linear 기본값, 0초 대기와 0초 보간의 차이, typed 함수 지연 반환, 정적 대상의 로컬 XYZ와 각도 수치 보간, 채널 충돌 시 이전 흐름 전체 취소를 확인했다. 변환 보간 가능은 여섯 번째 actor 조건이며 기존 58개 속성 조회나 물리 힘·키네마틱 발판 기능을 추가한 것으로 표시하지 않는다.

검토한 안내 15문단을 네이티브 도움말과 HTML 설명서에 반영하고 1.13 목차를 추가했다. 잘못된 XYZ는 실제 폼의 명시적 초기화 경로와 세 축 0 기본값을 설명한다. 이전 공용/속성 안내의 형식 8/9는 최소 버전이며, 새 대기·작업·보간과 보간 조건을 사용하면 형식 10 규칙이 우선하도록 정정했다. [시간 동작 실험실](../examples/Timeline-Lab.vibereal.json)의 E 입력 순서·같은 door ID·적용 상태 유지·진행 중 작업 비복원·전체 재시작을 실제 호스트 검사와 맞췄다. 내장 로컬 명령의 생성 범위와 실제 AI 제공자 미확인도 명시한다.

현재 도움말·예제는 개발 소스다. 공식 1.12에서는 형식 10 예제를 열 수 없으며 포함할 helper·템플릿·최종 도움말 표시·네이티브 게임 배포 검사는 남아 있다. 로드맵의 CORE-03·WORLD-01·RUN-03 세부 진행만 갱신하고, 103개 상위 작업의 완료 상태를 올리지 않는다. 아래의 목록 정리 리뷰는 Go 연결 전 해당 시점의 기록이며 현재 개발 검증은 [새 검증 기록](VERIFICATION.ko.md#113-대기작업보간--개발-검증미배포--2026년-11월-19일)을 따른다.

실제 반영된 두 도움말과 새 리뷰 기록은 별도 검토자가 다시 대조했다. [개발 문서 점검](../build/qa-timeline-docs-report.json)은 6개 문서의 표·파일/제목 링크, 23개 영역·103개 작업/상태, 15개 안내 문단의 일치와 기존 공식 1.12·helper/템플릿·다섯 제작 자료/15개 배포 게임의 보존을 확인한다. 검사 스크립트의 이전 PASS 잔존 가능성을 없애고 예제의 정확한 5×3 집합·경로 및 보호 파일 집합을 단언하도록 보완했다. 이 검사는 새 기능의 최종 배포 실행을 대신하지 않는다.

## 부족한 기능 전체 목록 · 1.12 배포와 1.13 개발 구분 · 2026년 11월 19일

사용자의 미래 구현 항목 파일 정리 요청에 따라 [로드맵](ROADMAP.ko.md)을 현재 코드·배포 보고서와 대조했다. **23개 영역·103개 작업, 대기 88·진행 중 12·구현 후 검증 중 3**을 유지한다. 기능별 현재 기반·남은 범위·우선순위·완료 기준과 개발 순서, 통합 인수 시나리오를 한 파일에서 찾을 수 있다. 공식 1.12와 미배포 1.13의 경계를 상단에 두고 README의 진입 안내에도 반영했다. 1.13 세부 표는 기존 CORE-03·WORLD-01·RUN-03 안의 작업이며 중복 집계하지 않는다.

Mac UI, Windows UI·배포, 런타임·물리·에셋을 맡은 별도 검토자들이 읽기 전용으로 사용자 요구와 실제 구현을 비교했다. 새 영역을 추가해야 할 필수 누락은 발견하지 못했다. 다음 발견 사항을 반영했다.

| 발견 사항 | 조치 |
| --- | --- |
| 1.13 런타임·네이티브 폼 초안이 추가됐는데 1.12 소스 일치 기록을 현재 전체 작업 트리의 보장으로 읽을 수 있었다. | 공식 배포·helper·게임 템플릿은 1.12이며 Go 검증·저장·AI 형식의 연결과 1.13 통합·회귀·배포가 남았음을 명시했다. 일반 소스 빌드만으로 새 기능이 완성되지 않는 상태를 README 개발 명령 앞에도 표시했다. |
| CORE-05 설명이 속성 조회를 아직 1.12 개발 단계로 분류했다. | 공용 호출·속성 조회까지 배포된 1.12 실행 API로 정정하고 후속 대기·보간·물리 쓰기와 구분했다. |
| 현재 설명서 소개가 1.11·공용 함수 계약·12개 게임에서 멈춰 있었다. | 형식 9 속성 계약·속성 실험실·1.12 도움말·다섯 예제의 15개 게임으로 갱신했다. 과거 버전별 기록은 당시 결과로 보존한다. |
| 에셋 확장 항목이 기존 관리 기능 전체의 부재로 읽힐 수 있었다. | 고유 모델 ID 기반 공유·이름 변경·재가져오기와 삭제 시 배치 모델 보존은 기존 기능으로 명시했다. UV·재질·미디어·종속 리소스·캐시·플랫폼 변환은 후속 작업이다. |
| 대기·취소·보간의 계약 작성과 제품 제공 여부를 구분해야 했다. | 개발 중 세부 표에 구현·검증·문서·배포의 남은 범위를 적었다. 정적/시각 대상 보간, 레벨 이탈 시 작업 취소와 세이브게임·키네마틱/물리 제어의 별도 범위를 명시했다. |

Unreal Blueprint·Chaos·World Partition·5.9 Preview와 Unity Prefab·제작 시스템·AI 도구의 공식 자료를 다시 확인했다. 출처는 로드맵의 비교 표에 연결하며 Preview·Experimental 기능을 정식 지원으로 확대하지 않는다. AI 연결 자체를 입증된 독점적 차별점으로 설명하지 않는다.

수정 후 별도 검토자가 같은 코드·계약·배포 상태로 재검토했다. ID 자체의 편집을 뜻하는 것으로 읽힐 수 있던 에셋 문장은 ‘고유 모델 ID를 통한 공유’로 좁혔다. 대기·보간의 대상과 레벨 수명을 제공 중인 제품 기능으로 확대하지 않았는지, 세이브게임·물리 힘 제어가 별도 후속 작업으로 남았는지를 확인했다.

문서 정리 중 기존 1.13 작업을 보존하고 추가 코드 수정·빌드를 멈춘 뒤 비교 기준을 저장했다. [문서 점검 보고서](../build/qa-roadmap-1.13-development/report.json)는 작업 ID·영역/상태/우선순위 집계·표·로컬 파일/제목 링크, 실제 배포 버전 및 제품 소스·테스트·helper·템플릿·배포물·예제의 문서 변경 중 보존을 확인한다. 이 해시 보존 검사는 **현재 개발 소스와 공식 실행 파일이 서로 일치한다는 뜻이 아니다.** 기존 1.12 검증 결과를 새 1.13 소스의 실행 검증으로 재사용하지 않는다.

이번 문서 정리에서는 새 앱 실행 검사·게임 내보내기·재빌드·공식 배포를 수행하지 않는다. 실제 Windows x64/ARM64·Intel Mac·최소 OS/GPU·Direct3D 11·IME·접근성·다중 모니터·장기 사용·실제 AI 제공자·공증/게시자 서명은 후속 목록에 유지한다.

## 액터 속성 조회 · 1.12 기획·배포 리뷰 · 2026년 11월 19일

제작자가 행동의 값 편집에서 **액터 속성**을 선택하고 대상·속성을 지정하는 경로를 검토했다. Mac은 액터 속성→수식 편집, Windows는 값 트리의 액터 속성 노드와 적용 흐름을 사용한다. 대상은 지정 액터·이벤트 액터·함수의 actor 인자이며, 공용 함수는 레벨 ID 대신 인자를 받는다. 함수 인자의 필요 기능 조건으로 본체·표시·충돌·감지·조작 요구를 명시하고, 충족하지 않는 호출은 전체 프로젝트 적용 전에 거부한다. 기존 상수와 빈 초안은 불필요하게 새 형식으로 바꾸지 않는다.

58개 조회의 타입·좌표계·단위와 읽기 시점, 실제 물리 본체 값과 제작 설정의 차이를 설명서에 반영했다. 같은 틱에서 이동·표시·충돌을 바꾼 뒤 다시 읽으면 최신 실행 상태를 사용한다. 읽은 원시값은 평가 당시의 복사값이며 actor 인자는 대상 ID를 전달하므로 함수 안의 후속 조회가 현재 상태를 읽는다. 조회 결과 자체나 캐시를 제작 원본에 저장하지 않지만 변수에 복사한 값은 기존 게임/레벨/엔티티 변수 수명을 따른다.

| 검토 대상 | 확인한 결과와 경계 |
| --- | --- |
| 제작자 진입점·기본값 | 기존 상수/변수/이벤트/계산 흐름에 속성 조회를 추가했다. 양 OS 네이티브 폼에서 대상·속성·필요 기능·취소/재열기·무효 참조를 검사했다. 생략된 requiresCollision:false를 Mac 폼이 추가하던 문제를 수정해 무편집 보존을 재확인했다. |
| 저장·호환성 | 레벨의 새 문법은 장면 9/행동 5, 공용 정의에만 새 문법이 있으면 프로젝트 9와 호출 레벨 8/행동 4를 함께 사용한다. 이전 형식 보존, 실제 1.11의 새 형식 거부, 실패 시 원본/자동 저장/이력 보존을 검사했다. |
| 현재 상태 실험실 | E로 현재 위치에서 문을 1m 이동하고 회전·충돌·낙하 물체 속력을 읽는다. 다음 E로 보고실에 이동해 같은 ID의 다른 문 상태를 구별하며, 왕복과 재시작의 변수 수명·초기값을 확인했다. 제작 JSON과 세 네이티브 게임을 제공한다. |
| 사용자 설명 | 웹/앱 도움말의 속성 안내 13문단과 공용 함수 안내 12문단, 실제 최종 Mac 메뉴와 Windows 내장 원문을 대조했다. 기술 계약은 새로운 조회가 들어갈 값 위치·타입·필요 기능과 비저장/변수 복사 경계를 명시한다. |
| 최종 배포 | Mac 최종 7건과 Wine Windows 최종 4개 검사군, 파이프 10종, 형식 9/8/7/6 내보내기 17개 산출물·9개 Mac 실행 시나리오가 통과했다. 같은 후보 바이트를 공식1.12에 게시하고 다섯 예제의 15개 게임을 갱신했다. 이전1.11 전체/기존12게임은 백업했으며 제작JSON5개는 유지했다. |
| 남은 로드맵 | 속성 조회의 배포로 CORE-03·PHYS-03 전체를 완료 처리하지 않는다. 프리팹·대기/취소·보간·힘/충격량/속도 쓰기·컨트롤러 확장이 남는다. 23개 영역·103개 작업과 대기88/진행12/검증3 집계를 유지한다. |

Go/JS·양 OS UI·파이프/내보내기·게시 스크립트는 작성자 외 검토했고 발견 사항을 같은 경로로 다시 확인했다. 문서도 별도 검토자와 현재 코드·실제 도움말·보고서·배포 메타데이터를 대조했다. 과거 결과와 현재 후속 범위가 섞인 로드맵 문장 3곳에서 속성 조회를 미구현으로 남기거나 1.11을 최신 범위로 참조한 부분을 발견해 1.12 구현·배포 상태로 정정했다. 게시 중 전체 후보 파일 고정과 교체 후 실패 복원을 보강했으며 격리 디렉터리에서 복원 경로를 검사했다. 근거는 [코드 리뷰](CODE-REVIEW.ko.md), [공식 게시 보고서](../build/qa-properties-release-publication-report.json), [예제 게시 보고서](../build/qa-properties-final-examples-report.json), [최종 문서 대조](../build/qa-properties-docs-report.json)다.

실제 Windows x64/ARM64·Intel Mac·최소 OS·이번 Direct3D11·IME·다중 모니터·접근성·장기 사용·실제 AI 제공자·공증/게시자 서명은 미확인 또는 후속 작업이다. Mac의 두 시한 초과 관찰은 정상 종료 성공에서 제외했으며, 새 세션에서 확인한 기본 창 닫기·Command+Q 결과를 전체 화면 반복 전환의 신뢰성으로 확대하지 않는다. 아래 문서 정리/개발 기록은 해당 시점의 상태로 보존한다.

## 향후 구현 목록 · 탐색 구조와 현재 상태 재검토 · 2026년 11월 19일

미래 구현 항목을 한 파일에서 찾을 수 있도록 [로드맵](ROADMAP.ko.md)의 상세 작업·개발 순서·통합 인수 시나리오를 버전별 구현 기록보다 앞에 배치했다. 기존 **23개 영역·103개 작업과 작업 ID**를 유지한다. 각 행에는 남은 범위·P0~P3 우선순위·완료 기준·진행 상태가 있으며, 상태는 **대기 88·진행 중 12·구현 후 검증 중 3**이다. 진행 상태의 판정 기준과 README 상단의 바로가기를 보완했다.

작성자와 별도 검토자가 사용자 요구, 현재 제공 범위, 개발 중 기능, 미확인 환경, 선행 관계와 15개 통합 인수 시나리오를 대조했다. 검토 결과 새로운 영역을 추가해야 할 중대한 누락은 없었다. 다음 상태 표현은 검사 보고서와 실제 배포 메타데이터에 맞춰 정정했다.

| 발견 사항 | 반영 내용 |
| --- | --- |
| 과거 1.11 동기화 설명을 현재 소스용 helper·템플릿의 상태로 읽을 수 있었다. | 공식 release는 1.11/프로젝트 8, 현재 개발 소스·helper·템플릿·별도 후보는 1.12/프로젝트 9로 구분했다. 이전 개발 불일치는 해소됐으며 공식 게시가 남아 있다. |
| 개발 검사 문장의 포괄적인 ‘최종 검증이 남음’이 후속 후보 검사 통과 기록과 충돌했다. | 후보 패키징·10개 파이프·내보내기·Windows Wine 검사의 완료와 Mac 최종 집계·공식 게시를 구별했다. |
| Mac 실제 도움말 메뉴가 남은 검사로 적혀 있었다. | 보고서의 실제 메뉴 확인과 성공 5건을 반영했다. 일반 게임 종료 2건은 통과로 집계하지 않는다. |
| 긴 과거 기록 때문에 앞으로 할 작업에 도달하기 어려웠고 상태 정의가 부족했다. | 상세 작업을 앞에 배치하고 과거 기록 제목·링크·작업 ID를 보존했다. 진행 상태 정의와 상단 바로가기를 추가했다. |

독립 재검토에서 기록 이동 후 맞지 않는 위/아래 참조 3곳과 남은 후보 검사 범위를 넓게 표현한 1곳을 발견했다. 직접 제목 링크와 구체적인 남은 검사로 수정하고 같은 링크·보고서를 다시 대조했다.

Unreal의 Blueprint·Chaos·World Partition·5.9 Preview와 Unity의 Prefab·AI 도구 공식 자료도 재확인했다. 기능 비교와 목표 차별점은 로드맵의 출처에 연결하며 Preview·Experimental 기능을 정식 제공으로 확대하지 않는다.

검증 결과는 [문서 점검 보고서](../build/qa-roadmap-current-inventory/report.json)에 남긴다. 작업 ID·상태/우선순위 집계·목차·표 열·로컬 파일/제목 링크, 공식 1.11 메타데이터와 개발 템플릿 9, 변경 전후 제품 소스·런타임·배포·예제 254개 파일의 해시/권한 보존을 확인한다. 이번 변경은 로드맵·README·기획 리뷰 문서이며 제품 코드·기본값·사용자 화면·저장 형식·실행 파일을 변경하지 않았다. 문서 검사를 새로운 런타임 실행 검사로 간주하지 않는다.

실제 Windows x64/ARM64·Intel Mac·최소 OS·이번 Direct3D 11·IME·접근성·다중 모니터·장기 사용·실제 AI 제공자·공증/게시자 서명 등은 기존 미확인 또는 후속 항목으로 유지한다.

## 향후 구현 목록 · 1.12 개발 상태 반영 · 2026년 11월 19일

사용자의 부족한 미래 구현 항목 전체 정리 요청에 따라 [로드맵](ROADMAP.ko.md)과 [README](../README.md)를 다시 대조했다. **23개 영역·103개 작업, 대기 88·진행 중 12·구현 후 검증 중 3**이다. PHYS-03은 1.12 개발 소스의 현재 물리 속도 조회에 착수했으므로 진행 중으로 옮겼다. 힘·충격량·속도 쓰기·컨트롤러 확장과 최종 배포 검증은 여전히 남으며, 행 전체를 완료로 표시하지 않는다.

독립 검토자가 사용자 요구 9개와 영역별 현재 기반·우선순위·완료 기준·선행 관계·통합 시나리오를 확인했다. 네이티브 UI·앱 내 AI 설정·프로세스 분리·그래픽 API·물리·공용 에셋·프로젝트 아래 여러 레벨·네이티브 실행 파일을 해당 작업 ID에 연결한다. 원래 요청한 소스 디렉터리 정리와 향후 게임 프로젝트의 분리 저장은 서로 다른 작업으로 설명한다. Unreal·Unity 비교의 목표 차별점과 입증한 기능도 구분한다.

| 발견 사항 | 반영과 재검토 |
| --- | --- |
| 일부 문장이 속성 조회를 모든 현재 소스에 없는 기능으로 읽히게 했다. | 부재 설명은 공식 1.11 배포로 한정하고, 1.12의 58개 조회 구현·개발 QA와 남은 최종 게임 검증을 별도 기록했다. README도 같은 기준으로 수정했다. |
| Mac 개발 회귀와 실제 호스트 파이프 검사가 이미 통과했지만 남은 작업으로 적혀 있었다. | Mac·Windows·실제 파이프 보고서를 연결해 확인한 범위를 갱신했다. Wine·QA 호스트 결과를 실제 Windows 또는 최종 배포본 검사로 확대하지 않았다. |
| 새 소스와 포함된 실행 파일의 형식 차이를 놓치면 일반 실행·내보내기 안내가 잘못될 수 있었다. | 소스 프로젝트 9·행동 5와 공식 helper/템플릿 프로젝트 8의 불일치, 아직 배포하지 않은 상태를 상단과 개발 명령 앞에 명시했다. BUILD-05의 다음 작업에도 재동기화를 남겼다. |

수정 후 같은 검토자가 해당 문장·보고서·README를 다시 확인했으며 필수 잔여 발견은 없었다. 신규 기능 검증은 [코드 리뷰](CODE-REVIEW.ko.md)와 각 개발 QA 보고서를 따른다. 내보내기 검사 스크립트의 작성·정적 리뷰만으로 게임 실행을 통과 처리하지 않는다. 기존 공식 1.11 제공 범위는 유지하며, 실제 Windows x64/ARM64·Intel Mac·최소 OS·Direct3D 11·IME·접근성·다중 모니터·장기 사용·실제 AI 제공자·공증/게시자 서명은 미확인 또는 후속 작업이다.

[문서 검사 보고서](../build/qa-roadmap-1.12-development/report.json)에 고유 작업 ID·23개 영역/목차·상태 합계·표 열·로컬 링크/제목과 1.11 배포 메타데이터를 대조한 결과를 남겼다. 공식 helper·템플릿·배포물·기존 예제 등 48개 파일의 해시도 문서 갱신 전후로 비교한다. 이 보존 검사는 개발 소스와 기존 배포물이 일치한다는 뜻이 아니다. 로드맵 갱신을 위해 새 게임을 내보내거나 공식 배포물을 교체하지 않았다.

## 향후 구현 목록 · 1.11 기준 부족 기능 정리 · 2026년 11월 19일

사용자의 미래 구현 항목 전체 정리 요청에 따라 [로드맵](ROADMAP.ko.md)과 [README](../README.md)를 현재 **1.11.0 build 12** 기준으로 보완했다. 작업별 현재 기반·남은 기능·우선순위·선행 관계·완료 기준·플랫폼 검증을 유지하고, Unreal·Unity 비교와 목표 차별점을 상단에서 찾을 수 있도록 연결했다. **23개 영역·103개 작업, 대기 89·진행 중 11·구현 후 검증 중 3**은 그대로다.

별도 검토자가 행동 카탈로그·수식·런타임 타이머·접촉/감지·명령행 진입점과 문서를 읽기 전용으로 대조했다. 기존 기능의 잘못된 미구현 분류나 완료 과장은 발견하지 못했고, 아래 세부 범위 누락을 기존 ID에 반영했다.

| 발견 사항 | 반영과 재검토 |
| --- | --- |
| 반복 타이머와 즉시 이동·회전만으로는 예약 작업 취소·대기·보간의 구현 범위가 드러나지 않았다. | CORE-03에 지연·대기·취소·시간 기반 보간을 명시하고 WORLD-01·PROJECT-04와 연결했다. 문 열기/닫기 중 재상호작용·일시 정지·레벨 전환·재시작의 인수 시나리오를 추가했다. |
| 컬렉션 자료형의 이름만 있고 제작자가 수행할 데이터 조작이 불명확했다. | CORE-04에 조회·추가·제거·검색·정렬·순회와 빈 결과·범위 오류·순회 중 변경·예산의 완료 기준을 명시했다. |
| 내부 파이프 QA와 제작자용 명령행 자동화의 구분이 부족했다. | BUILD-05·QA-02에 문서화된 일괄 내보내기·헤드리스 검사 진입점을 추가했다. GPU 표시·네이티브 조작은 실제 창 검사로 별도 확인하도록 했다. |
| 차별화 방향과 이미 입증한 우위가 혼동될 수 있었다. | 자연어 제작의 전체 흐름을 목표로 명시하고 사용자 비교 실험은 QA-04에 남겼다. 공식 Blueprint·Prefab·제작 시스템·Chaos·World Partition·Unity AI·Unreal Preview 자료를 다시 확인해 비교 근거와 확인일을 기록했다. |

수정된 문서를 별도 검토자가 같은 소스 경로와 공식 자료로 재검토했으며 필수 내용 정정은 없었다. 검토 중 지적한 구두점 오타를 수정했다. 제작자 진입점·기본값·지원 플랫폼·앱 도움말·저장 형식은 이번 문서 작업에서 바뀌지 않았다. 추가 범위는 미래 기능의 인수 기준이며 현재 기능으로 안내하지 않는다.

[문서 검사 보고서](../build/qa-roadmap-1.11-refresh/report.json)에 12개 문서의 표 열·로컬 파일/제목 링크·고유 작업 ID·상태 집계와 1.11 배포 메타데이터를 대조한 결과를 남겼다. 기존 제품 입력 212개·배포 예제 12개·원본 프로젝트 4개의 해시와 번들 도움말 일치를 확인했다. 이번 변경은 문서 정리이며 런타임 재검사·재빌드·새 배포는 수행하지 않았다.

실제 Windows x64/ARM64·Intel Mac·최소 OS·이번 Direct3D 11·IME·접근성·다중 모니터·장기 사용, 실제 AI 제공자 및 최종 HTML 브라우저 경로는 기존 미확인 범위로 유지한다. Apple 공증·Windows 게시자 서명과 과거 Wine 경고 원인도 완료로 표시하지 않는다.

## 프로젝트 공용 함수 · 1.11 기획 리뷰 · 2026년 11월 19일

제작자가 기존 행동 창의 함수 탭에서 기본 `현재 레벨`과 `프로젝트 공용` 범위를 선택하고, 한 정의를 여러 레벨의 액터에 인자로 연결하는 경로를 검토했다. 중앙 본문 변경의 모든 사용처 반영, 서명 변경 시 전체 레벨 거부, 자식/부모 초안의 적용과 취소, 저장된 프로젝트 기준 사용처와 같은 범위 복제의 자기 호출 처리를 제품과 대조했다. CORE-03 전체 및 103개 작업의 완료 기준을 공용 함수 세부 구현만으로 완료 처리하지 않는다.

Mac·Windows 담당자가 웹 설명서와 앱 내 도움말의 같은 12개 공용 함수 문단을 실제 메뉴/폼 및 호스트·런타임과 독립 대조했다. 실행 변수 창에서 행동 상태까지 볼 수 있다는 과장을 일반 변수의 현재값 조회로 수정했고, UI 적용 요청 전체 3MiB와 실행할 장면+공용 목록 3MiB를 구분했다. 공용/레벨 각각 32개·공용 512KiB, 명시 입력/출력과 금지되는 외부 참조, 오래된 초안/거부 시 입력 보존을 진입점과 설명서에 맞췄다. 공유 상태·프리팹·actor 변수/반환·컬렉션·호출 디버거·실제 AI 제공자는 후속/미확인 범위로 남긴다.

‘빈 공용 탭의 추가 후 삭제와 공용 정의만 저장해도 사용하지 않는 레벨 형식은 유지’하는 시나리오에서 실제 nil-logic 승격 결함을 발견했다. 호스트와 양 UI를 함께 수정하고 같은 기본 프로젝트/저장/undo 경로로 재검사했다. 기존 explicit logic과 높은 형식은 유지한다. 공용 작업장은 두 레벨의 서로 다른 대상·지역값·이름이 같은 레벨/공용 함수·왕복·재시작과 중앙 초기값 3→10의 전파를 보여 준다.

IPC·UI 통신·설계 및 기존 행동/수식/함수 계약에서 1.11 확장과 과거 형식을 구분했다. 독립 리뷰가 찾은 설계 문서의 형식 5까지만 적힌 저장 설명을 장면 8/프로젝트 8까지 갱신했다. 실제 패키지/게임 실행·미확인 기기와 로컬 서명 범위는 [검증 기록](VERIFICATION.ko.md)에 별도로 기록한다.

최종 후보를 같은 바이트의 1.11 공식 배포와 예제 12개로 게시했다. Mac 실제 도움말 메뉴의 1.11 제목/공용 12문단/전체 원문, Windows exact 도움말과 내장 UI 제작 경로를 확인했다. 원본JSON4개와 제품입력 212개를 보존하고 로드맵 103작업/23영역·상태집계는 유지한다. 일부 새 기능의 배포를 전체 CORE-03 또는 전체 제품의 완료로 표현하지 않는다. Windows 초기 실패는 잘못된 fixture의 Level 필드/직렬화/player 메타데이터 가정으로 확인해 수정했으며 정상 초기 로딩의 제품 부족으로 남기지 않았다.

최종 독립 문서 리뷰에서 README가 읽기 전용 사용처를 편집 대상으로 표현한 부분과, 수식 게임 검사를 전체 번들 해시 검사로 넓혀 설명한 부분을 발견했다. 각각 저장된 사용처 확인, game.json 불변·실행 전후 서명으로 좁혀 수정하고 같은 근거로 재확인했다. 공용 계약과 IPC에는 편집기 state의 작성 메타데이터를 배포 플레이어 state에서 제외하는 경계도 명시했다. [문서 검사 보고서](../build/qa-project-functions-docs-report.json)는 12개 문서의 표·로컬 연결/제목, 103개 ID·23영역·상태 집계, HTML ID 18개·공용 도움말 12문단, 실제 배포 버전/내장 원문, 제품 입력 212개와 예제 12개·원본 JSON 4개의 일치를 확인한다.

## 향후 구현 목록 · 1.10 기준 재검토 · 2026년 11월 17일

사용자의 부족한 부분 전체 정리 요청에 따라 [로드맵](ROADMAP.ko.md)을 현재 1.10.0 build 11·형식 7 기준으로 재검토했다. **23개 영역·103개 작업, 대기 89·진행 중 11·구현 후 검증 중 3**을 유지하며, 기존 ID 안에서 남은 범위를 보완했다. 자연어 제작·네이티브 UI·프로세스 분리·앱 내 AI 설정·그래픽 API·물리·에셋·다중 레벨·네이티브 배포 요구를 대조했다.

별도 실행 담당자가 Go/JS의 저장·행동·물리·렌더·에셋·배포 경로를, 네이티브 UI 담당자가 제작자 진입점·지원 환경·문서의 완료 표현을 읽기 전용으로 검토했다. 이번 변경은 로드맵·README·공용 함수 초안의 상태 표시·기획 리뷰 문서에 한정한다. 사용자 화면·기본값·저장 형식·실행 파일은 바꾸지 않는다.

| 발견 사항 | 반영한 조치 |
| --- | --- |
| 프로젝트·편집기·배포·설명서의 현재 설명에 1.7·1.9 기준이 남아 있었다. | 현재 형식 7·행동 3과 수식/함수 폼·도움말·예제를 반영했다. 과거 버전의 검사 기록은 당시 결과로 보존한다. |
| 완료한 예제 게시와 문서 대조가 남은 범위에 섞이고, 도움말 정합성도 미완료로 읽혔다. | 예제 9개·원본 보존·문서 대조는 확인 열로 옮기고 후속 기능의 안내 유지·미확인 실기기를 남은 작업으로 구분했다. |
| 런타임의 현재 위치·회전·속도·컴포넌트 값을 조회하는 기능이 명확하지 않았다. | CORE-03·CORE-05·PHYS-03에 타입·좌표계·읽기 시점·허용 변경·무효 참조를 연결하고 추적/상대 동작 인수 시나리오를 추가했다. 현재 actor 참조와 동적 값 설정을 속성 조회로 설명하지 않는다. |
| 상세 미래 목록까지 긴 과거 기록을 지나야 했다. | 상단 바로가기와 23개 영역의 작업 ID·개수·상세 절 연결을 추가했다. |
| 형식 8 공용 함수 문서를 현재 지원으로 오해할 수 있었다. | 해당 문서와 로드맵에 설계 초안·미구현을 명시했다. 현재 소스·배포 상한은 형식 7이며 후속 버전은 제안이다. |

수정 후 두 검토자가 같은 문서·소스 경계로 다시 확인했다. CORE-05의 완료 기준에 미래 API 확장 원칙이 섞여 상태가 모호해진 점을 발견해 기존 완료 기준을 복원하고, 후속 구현은 CORE-03·PHYS-03에서 추적한다는 설명을 표 밖으로 옮겼다. 현재 수식 구현도 이미 있으므로 ‘새 표현식 추가’로 문구를 맞췄다.

문서 검증은 [검사 보고서](../build/qa-roadmap-1.10-refresh/report.json)에 기록했다. 작업 ID 103개·23개 영역/목차·상태 집계·표 열·로컬 파일/제목 링크와 1.10 배포 메타데이터를 대조했다. 소스·리소스·템플릿·배포 파일 282개의 변경 전후 해시가 같음을 확인했다. 문서 변경에 따른 새 런타임 검사·재빌드·배포는 수행하지 않았다.

실제 Windows x64/ARM64·Intel Mac·최소 OS·이번 D3D11·IME·접근성·다중 모니터·장기 사용, 실제 AI 제공자와 최종 HTML 브라우저 경로는 기존 미확인 범위로 남긴다. Wine의 별도 경고 원인과 공증·게시자 서명도 완료 처리하지 않는다. 공식 Unity AI·Unreal 5.9 Preview 안내는 다시 확인했으며 AI 연결 자체를 고유 차별점으로 주장하지 않는다.

## 동작 속성과 재사용 함수 · 1.10 기획 리뷰 · 2026년 11월 17일

제작자가 기존 행동 창의 함수 탭에서 코드 없이 타입 인자·지역값·분기·호출·반환을 만들고 여러 문에 같은 행동을 적용하는 경로를 검토했다. 함수는 현재 레벨에 속하며 기본 반환은 없음, 인자·지역값은 비어 있고 본문을 하나 이상 추가해야 한다. 기존 상수·행동 1/2를 편집만 했을 때 형식을 올리지 않고 새 기능은 형식 7로 보관한다. 프로젝트 공용 함수·프리팹·자료 구조·호출 디버거는 후속 작업으로 남긴다.

별도 Mac·Windows·실행 담당자가 실제 네이티브 진입점과 [함수 계약](FUNCTION-CONTRACT.ko.md), 웹 설명서 및 앱이 읽는 native-help.ko.txt의 같은 10개 안내 문단을 대조했다. 실제 행동 메뉴 이름을 ‘함수 실행’으로 맞추고 Mac의 빠진 인자 연결 추가·Windows의 값 편집 진입을 적었다. 취소는 현재 창의 변경을 버리고 부모 초안을 유지하는 것, 호스트 거절은 입력 초안을 보존하는 것으로 구분했다. 저장되는 인자/지역 변수 정의와 저장하지 않는 실행 중 임시값도 구분했다. 수정 후 같은 폼·실행 계약으로 재검토했다.

직접 안내 문구 240자·계산 문자열 160자, XYZ 동적 범위 검사, 액터 충돌 제약과 이벤트 값의 명시적 인자 전달, 함수·인자·지역값·분기·호출·처리 한도를 해당 폼과 설명서에 일치시켰다. 행동 3의 포탈·승패가 틱과 남은 호출/이벤트를 끝내는 정책을 규칙/함수 화면에 안내하며 반환은 현재 함수만 끝낸다. 실제 provider 생성·전체 프로젝트 공유·앱 종료 후 이어 하기를 구현된 것으로 설명하지 않는다.

함수 작업장의 두 대상·재귀 합계 15·레벨 왕복·E 유지·전체 재시작, 오류 후 원본 보존을 실제 QA 호스트에서 확인했다. Mac 함수·전체 편집/GPU·통신, Windows 마지막 변경 회귀·최종 Windows 호스트/게임, 형식 7 템플릿·내보내기와 예제 9개를 검증했다. 최종 Mac 편집기/게임 양 GPU·도움말·종료 7건도 통과했으며 미확인 실기기는 [로드맵](ROADMAP.ko.md)과 [검증 기록](VERIFICATION.ko.md)에서 계속 추적한다. 초기 1.9 helper·템플릿과의 불일치는 1.10.0 build 11에 맞춘 뒤 실제 내보내기로 해소를 확인했고 개발 안내도 갱신했다. 최신 문서의 항목·표·로컬 연결/제목, 배포 버전·내장 도움말/런타임 바이트를 [문서 검사](../build/qa-functions-docs-report.json)로 대조했다.

최종 독립 재검토에서 IPC ready 예시의 이전 projectVersion, 저장되는 함수 정의와 실행 중 임시값의 혼동, 1.7 기반 표의 오래된 미구현 표시를 발견했다. ready를 7로 맞추고 정의·초기값 저장과 임시값 비저장을 구분했으며 동적 값·레벨 함수의 1.10 구현을 표에 반영했다. 같은 문서와 실제 프로토콜·저장·실행 경로로 다시 검토해 추가 필수 정정이 없음을 확인했다. Windows 담당자도 통신 50건·실제 호스트 종료 5건·Wine 진단과 미확인 환경의 구분을 재확인했다.

## 향후 구현 목록 · 형식 7 개발 상태 분리 · 2026년 11월 17일

사용자의 부족한 기능 전체 정리 요청에 따라 [로드맵](ROADMAP.ko.md)과 [README](../README.md)를 현재 소스·기존 1.9 배포물과 대조했다. 23개 영역·103개 작업을 유지하고 사용자 요구·미구현/부분 구현/미검증 범위·우선순위·의존 관계·완료 기준을 확인했다. 대기 89·진행 중 11·구현 후 검증 중 3이며 작업 수를 제품 완성률로 환산하지 않는다.

검토 범위는 형식 7 함수 개발 계약, Go/JS·양쪽 네이티브 UI의 연결 상태, 실제 수행한 검사와 남은 검사, 공식 helper·템플릿·배포물의 계약 차이다. 실행·Mac·Windows 담당자의 읽기 전용 검토를 받아 반영했으며 Unreal Blueprint·Unity Prefab·공식 AI 도구 자료도 확인했다. 제품을 수정하거나 새 버전을 배포하는 작업은 이 문서 정리의 범위에 포함하지 않는다.

| 발견 사항 | 조치 |
| --- | --- |
| 함수와 동적 행동 값이 현재 소스에 구현 중인데 1.9의 기능 부재만 보였다. | 별도 미배포 개발 표를 추가해 Go/JS 집중 검사·Node 108개·실제 호스트 파이프·Mac 폼 확인과 남은 Windows/최종 배포 검증을 구분했다. 공식 1.9 제공 범위는 유지했다. |
| 개발 호스트와 포함된 1.9 helper·템플릿이 다른 계약인데 README는 바로 일반 실행하도록 안내했다. | 실제 협상·템플릿 검증 코드를 대조해 기본 소스 빌드의 UI 실행·게임 내보내기 거부 상태를 로드맵과 개발 명령 앞에 명시했다. 별도 QA helper 결과와 기존 1.9 배포를 구분했다. |
| 레벨 내 함수 구현 뒤 남는 공유·자료형·디버깅 범위가 불명확했다. | CORE-03·EDIT-03의 프로젝트 공용 함수/프리팹, CORE-04의 actor 변수·반환·컬렉션, DEBUG-01~02의 호출 스택·인자·지역값·분기·반환 추적을 명시했다. 두 대상 재사용과 후속 레벨 공유의 인수 시나리오를 추가했다. |
| 웹 설명서 갱신만으로 실제 앱 도움말을 완료한 것으로 오해할 수 있었다. | DOC·QA 후속 범위에 양 OS 진입점·웹 설명서·실제 앱 도움말을 함께 적었다. 직접/계산 문구 한도와 행동 3의 틱 종료 정책도 다음 배포 전 일치시킬 항목으로 남겼다. |

수정 후 별도 실행 담당자가 같은 문서·협상 진입 경로를 다시 검토했으며 추가 필수 정정은 없었다. 문서 3개의 고유 ID·상태 집계·표 371행·로컬 파일 연결 119개와 기존 배포 3개 파일의 체크섬·앱 1.9.0 build 10·내장 템플릿 형식 6을 확인했다. 결과는 [문서 검증 보고서](../build/qa-functions-roadmap-report.json)에 남겼다. 이 검사는 새 개발 소스와 기존 배포물이 같은 기능이라는 검사가 아니다. 이번 문서 변경을 위한 런타임 재검사·재빌드는 수행하지 않았다.

Windows x64/ARM64·Intel Mac 실기기, 새 기능의 최종 게임 배포, 실제 AI 제공자, D3D11·IME·다중 모니터·접근성·장기 사용은 미확인 범위로 유지한다. Apple 공증·Windows 게시자 서명도 미적용이다. 과거 버전별 구현과 검증 결과는 아래 기록을 보존한다.

## 값·수식과 신호 전달 · 1.9 기획 리뷰 · 2026년 11월 17일

기존 행동 창에서 조건·변수 설정·더하기·신호 전달 값을 직접 입력/변수/이벤트 값/계산으로 선택하고 신호 탭에서 값 타입을 선언하는 흐름을 검토했다. 코드·JSON 입력 없이 중첩 수식을 만들며 기존 상수의 의미와 저장 형식을 유지한다. 1.9.0 build 10·형식 6의 현재 제공 범위와 이후 남는 위치·회전·표시·충돌·문구의 수식 연결, 함수·배열·복합 상태를 [로드맵](ROADMAP.ko.md)에서 구분한다. **23개 영역·103개 작업, 대기 89·진행 중 11·구현 후 검증 중 3**을 유지한다. 수식의 개별 구현 결과로 CORE-03 전체를 완료 처리하지 않는다.

별도 Go/JS·Mac·Windows 담당자가 제작자 진입점·기본값·초안·타입 변경·신호 삭제·취소·호스트 거절·구버전 파일 거부를 검토했다. Mac은 실제 AppKit 폼에서 작성한 규칙의 저장·실행과 트리/본문/적용 버튼 배치를 확인했다. Windows는 Wine의 실제 Win32 값 모달 9건과 행동 Manager→호스트→엔진 경로를 검사했다. 신호 목록·요약의 타입은 숫자·문자열·참/거짓으로 안내하고 Windows의 노드 적용/취소→값 적용과 Mac의 노드 이동 보존→변경 적용을 각각 설명한다.

| 발견 사항 | 반영·재검토 |
| --- | --- |
| “이벤트 데이터는 저장하지 않는다”는 문장이 변수에 복사한 값도 사라진다는 뜻으로 읽혔다. | 이벤트 문맥·대기열은 직렬화하거나 재생하지 않지만 명시적으로 복사한 원시값은 변수 범위·수명을 따른다고 수정했다. 별도 실행 담당자가 설명서·IPC·값 계약과 실제 왕복 결과를 대조했다. |
| 상태 문자열의 직접 입력과 계산 결과 비교·대입 정책을 구분해야 했다. | 직접 상수는 허용 상태, 동적 비교는 타입, 동적 대입은 실행 중 허용 상태를 검사한다고 폼·계약·설명서를 맞췄다. 원시값/literal·변수/수식 경계를 재검토했다. |
| 웹 설명서의 신규 안내만으로는 실제 앱 도움말이 갱신되지 않았다. | 네이티브 도움말→help 명령→native-help.ko.txt→문서 창 경로를 따라 누락을 발견했다. 1.9 제목과 진입점·입력/취소·신호·빈 값·수명·한도·지원 범위·AI 설명을 동기화한 뒤 독립 재검토하고 배포물을 다시 만들었다. |
| 개발 상태와 1.8 배포 기준이 최신 구현을 따라가지 못했다. | README·로드맵·설계·계약·검증 기록을 1.9 기준으로 갱신한다. 과거 1.8 기록은 당시 결과로 유지하고 현재 제공 범위·남은 일·검증 자료를 분리한다. |
| 프로젝트와 장면 버전, 제공자별 모의 검사 범위를 넓게 표현했다. | 형식 3은 프로젝트이며 장면 버전은 1·2·4·5·6임을 계약에 명시했다. OpenAI 정상 응답과 Ollama의 검증 오류 후 재시도를 검증·코드 리뷰에서 분리했다. 실제 소스와 같은 검사 자료로 다시 대조했다. |
| IPC의 상세 카탈로그 항목에 예전 버전 1 설명이 남아 있었다. | 현재 카탈로그 2와 별도 expressions 메타데이터 1, expression:true 표시·깊이/노드·신호 한도를 실제 카탈로그 생성 코드와 맞췄다. 상단 버전 안내와 상세 필드가 같은 계약을 설명하도록 수정했다. |

AI의 새 출력 형식은 모의 요청·검증·재시도 검사이며 실제 모델 사용·생성 성공을 의미하지 않는다. 내장 로컬 명령은 복합 수식을 자유롭게 생성하지 않으므로 폼 또는 연결한 AI를 사용하도록 안내한다. 플레이 오류는 제작 원본을 보존하며 수정 후 다시 실행할 수 있다. 프로젝트 저장과 플레이 진행도를 저장하는 세이브게임도 구분한다.

최종 배포 파일·예제·실행 증거는 [검증 기록](VERIFICATION.ko.md)에 연결한다. 실제 Windows x64/ARM64·Intel Mac·이번 D3D11·IME·접근성·다중 모니터·장기 사용과 실제 AI 제공자·최종 HTML 브라우저 실행은 별도 검증 대상으로 남긴다. Apple 공증·Windows 게시자 서명은 미적용이며 교차 빌드·Wine 결과로 실기기 검증을 대신하지 않는다.

수정 후 실행·Mac·Windows 담당자가 문서와 해당 실행 경로를 독립 재검토했다. 실행 담당자는 버전/제공자 검사 범위 정정을 다시 확인했고 Windows 담당자는 플랫폼 성공·경고·미확인 범위를 대조했다. 최종 Mac 도움말의 실제 메뉴·본문 확인과 최종 배포·예제 검증도 완료했다. 문서 10개의 작업 ID·상태 집계·참조·표 열과 로컬 파일/제목 연결은 [자동 문서 검사](../build/qa-expressions-docs-report.json)에 남긴다.

## 남은 구현 전체 목록과 배포 기준 최신화 · 2026년 11월 17일

아래는 형식 6 구현·배포 이전에 **1.8 기준의 로드맵 문서만 정리한 시점**의 기록이다. 최신 1.9 범위와 검토 결과는 위 기록을 따른다.

사용자의 “부족한 부분(미래 구현할 부분)을 파일로 모두 정리” 요청에 따라 [로드맵](ROADMAP.ko.md)과 README의 연결 안내를 갱신했다. **23개 영역·103개 항목, 대기 89·진행 중 11·구현 후 검증 중 3**을 유지한다. 사용자 요구, 현재 제공 범위, 남은 구현·검증, 우선순위·의존 관계와 완료 시나리오를 같은 목록에서 추적한다. 개별 항목 규모가 다르므로 작업 수를 완성률로 표시하지 않는다.

검토 범위는 실제 배포 1.8의 제공 범위·한도와 형식 6 개발 계약, 네이티브 UI 담당자의 연결 상태, 저장 검증·카탈로그·엔진/템플릿 계약, 미래 제작 흐름이다. 별도 실행·Mac·Windows 담당자가 읽기 전용으로 누락과 과장된 완료 표기를 검토했다.

| 발견 사항 | 반영한 조치 |
| --- | --- |
| 1.7의 통신 문제와 1.5의 기능 부재가 현재 부족한 기능으로 읽힐 수 있었다. | 해결한 통신 문제는 1.8 진행 기록에 남기고 보완 표는 실제 남은 작업으로 교체했다. 현재 제공 범위·데이터 한도 표도 1.8 기준으로 갱신했다. |
| “현재 소스에는 수식이 없음”은 개발 중 JS 코드와 맞지 않았다. | 제약을 배포 1.8로 한정하고 형식 6 개발 기록을 추가했다. Node 90개 통과 보고와 기존 배포 79개 결과를 분리했다. |
| 수식 편집기 초안과 부분 평가 코드가 제품 전체에 연결된 기능으로 오해될 수 있었다. | Go 저장·AI·카탈로그, 양 OS 폼·신호 선언·빌드 연결, 협상·템플릿·실제 게임 검증을 미완료로 적었다. Mac 문법 검사와 Windows 컴파일 전 상태를 구분하고 독립 코드 리뷰 완료로 표시하지 않았다. |
| 재사용 행동·동적 속성 연결·자료 구조·실제 상태 전이의 남은 범위가 명확하지 않았다. | CORE-03~04에 함수/인자/반환값·호출 예산, 수식의 동작 연결, 컬렉션·타입 참조·상태 진입/종료를 명시했다. 계산과 이벤트 값 수명 검사를 통합 인수 시나리오에 추가했다. |
| 앱 내 키 설정과 추가 제공자 지원, 소스 폴더와 제작 프로젝트 구조가 혼동될 수 있었다. | AI-06에 기존 설정 유지와 추가 프로필·주소의 지원 범위 결정을 구분했다. PROJECT-01은 사용자의 게임 원본·캐시·배포물 구조임을 명시했다. |

수정 후 실행·Mac 담당자가 같은 문서와 구현 근거를 독립 재검토했고 필수 잔여 수정은 없었다. 자동 문서 검사에서 문서 3개의 고유 작업 ID 103개·23개 영역·상태 집계·범위 참조·표 행 347개와 로컬 파일/제목 연결 101개가 통과했다. 배포 세 파일의 SHA-256을 기존 목록과 대조했으며 macOS 앱 메타데이터의 **1.8.0 build 9**, 내장 템플릿 계약 **2/projectVersion 5**를 확인했다. 개발 소스와 기존 배포본이 모두 같은 기능이라고 판정한 검사는 아니다.

이 문서 정리는 프로그램 기능이나 배포 파일을 수정하지 않는다. 별도로 진행되던 형식 6 소스·UI 초안은 개발 상태로만 기록했으며 이번 요청의 완료 범위에 포함하지 않는다. 런타임 재검사·재빌드는 수행하지 않았다. Windows x64·ARM64와 Intel Mac 실기기, 이번 Direct3D 11·IME·접근성·다중 모니터·장기 사용, 실제 AI 제공자와 최종 HTML 브라우저 실행은 계속 미확인이다. Apple 공증·Windows 게시자 서명도 미적용이다.

## 1.8 통신 장애 안내와 정상 종료 · 2026년 11월 17일

RUN-01의 목적은 별도 프로세스로 분리한 화면·호스트·게임 작업이 통신 불일치·정체·단절을 명확히 처리하는 것이다. 편집기와 게임의 일반 실행, 플레이 준비·진행 중 종료, 작업 자식 실패, 호스트 연결 실패를 각각 검토했다. 사용자는 별도 서버나 포트 설정 없이 기존 네이티브 앱을 실행한다. AI 자격 증명·프로젝트 저장 위치·기존 게임 규칙의 기본값은 바뀌지 않는다.

작성자 외 Mac 담당자가 실제 UI 경로와 사용 설명서·번들 도움말·통신 계약을 대조했다. Windows의 오류 화면·닫기·편집 차단과 통신 수명은 플랫폼 담당자와 별도 코드 검토자가 확인했다.

| 검토 대상 | 제품과 설명서에 반영한 내용 |
| --- | --- |
| 플레이 자식 실패와 호스트 연결 실패의 차이 | 플레이 엔진 실패 시 편집기의 원본 저장·수정·재시작 경로를 유지한다. UI↔호스트 연결 실패 시 원인을 창에 남기고 새 편집·플레이를 차단한다. 같은 배포본 재실행과 저장/자동 저장 결과 확인을 안내하며 저장하지 않은 모든 내용을 복구한다고 약속하지 않는다. |
| 정상 종료의 사용자 경험 | 닫기·종료 요청 뒤에도 UI가 응답하며 호스트 출력을 읽는다. 호스트 EOF 또는 총 5초의 종료 한도 후 창을 정리한다. 단순히 quit를 송신한 것을 종료 완료로 취급하지 않는다. |
| 통신 기본값과 제품 제약 | 협상 5초, 유효 메시지 없음 10초, 부분 읽기/쓰기 정체 5초와 큐·메시지 한도를 기술 계약에 명시했다. 편집기 화면에는 구현 세부값 대신 실패 이유와 다음 조작을 표시한다. |
| 버전 호환성과 재배포 | 제작 파일은 형식 5와 기존 1~4 읽기를 유지한다. UI·호스트·게임 템플릿은 새 통신 계약에 맞춰 함께 배포하며 구버전 혼합을 거부한다. 기존 출력 파일을 덮어쓰기 전에 템플릿을 검증한다. |
| 배포 완료와 환경 검증 | Mac Universal·Windows x64/ARM64 파일 생성, Apple Silicon 실행, Windows Wine 실행, 실제 각 대상 기기의 실행을 구분한다. 실제 Windows x64·Windows ARM64·Intel Mac과 공증·게시자 서명은 별도 미확인/미적용 항목으로 유지한다. |

검토 중 도움말 제목이 1.7인 상태에서 새 동작을 설명하는 불일치를 고쳤고, 최종 번들에는 **1.8 사용 설명서**로 포함했다. 수정 후 같은 문서와 UI 경로를 다시 검토해 필수 잔여 수정이 없음을 확인했다. UI·호스트의 실제 종료와 배포 일치는 [검증 기록](VERIFICATION.ko.md), 기술 발견과 수정은 [코드 리뷰](CODE-REVIEW.ko.md)에 연결한다. 로드맵의 RUN-01 상태는 최종 배포 검사와 QA-01의 미확인 실기기를 함께 고려해 관리한다.

1.8 재패키징·최종 Mac/Wine 실행·예제 갱신을 반영해 RUN-01을 **구현 후 검증 중**으로 바꿨다. 전체 103개 작업은 **대기 89·진행 중 11·구현 후 검증 중 3**이다. 실제 Windows x64·Windows ARM64·Intel Mac과 이번 Direct3D 11 실행을 완료 처리하지 않았으며, Windows 행동 중계의 성공 로그에 남은 Wine 경고도 검증 기록과 QA 후속 범위에 남겼다.

최종 기술·기획 독립 재검토에서 추가 필수 수정이 없음을 확인했다. README와 docs의 Markdown 9개에서 작업 ID·상태 집계·표 구조·로컬 링크 및 제목 연결 202개를 검사했다. 최종 버전/계약과 Mac·Windows 검증 보고서의 실행 파일 해시, 릴리스·템플릿 체크섬을 다시 대조해 검증 후 제품 바이트가 바뀌지 않았음을 확인했다.

## 전체 향후 작업과 개발·배포 상태 재정리 · 2026년 11월 17일

아래는 **1.8 재패키징 전**의 문서 검토 기록이다. 당시 개발 소스와 템플릿 불일치의 해소 및 최신 검증은 위 1.8 기록과 로드맵을 따른다.

[로드맵](ROADMAP.ko.md)에 사용자 요구 9개와 기존 작업 ID의 연결 표를 추가했다. 자연어 제작·앱 내 자격 증명·WebView 없는 UI·프로세스 분리·그래픽 API·물리·Unreal 방식 편집 화면·공유 에셋/레벨·네이티브 배포를 대조했다. 현재 **23개 영역·103개 작업, 대기 89·진행 중 12·구현 후 검증 중 2**이며 완료 기준·우선순위·선행 관계·통합 인수 시나리오를 유지한다. 이 집계는 항목별 크기가 다른 작업 수이고 제품 완성률이 아니다.

작성자 외 담당자가 소스·README·사용자 설명서·기존 검증 기록을 기준으로 기능 누락, 진입점·기본값·플랫폼 범위와 완료 과장을 검토했다. 다음 사항을 반영했다.

| 발견 사항 | 반영한 조치 |
| --- | --- |
| RUN-01의 소스 구현과 일부 검증이 진행됐는데 아직 착수 단계 또는 미구현으로 읽혔다. | 실제 구현·Mac/Windows 개발 검증·미완료 검증을 나눠 기록했다. 최종 1.8 배포 검사로 간주하지 않고 진행 중 상태를 유지했다. |
| 최종 패키지 일치라는 설명이 현재 개발 소스에도 해당하는 것으로 읽힐 수 있었다. | 1.7 배포본의 일치 결과와 1.8 개발 소스의 템플릿 계약 불일치를 구분했다. 새 소스에서 기존 템플릿으로 내보내기가 거부되는 점과 재패키징·최종 실행 조건을 명시했다. |
| 이전 리뷰의 90/11/2 집계가 최신 집계로 읽혔다. | 이전 기록을 RUN-01 착수 전 시점으로 명시하고 최신 89/12/2 집계를 이번 기록에 남겼다. |
| 소스 폴더 정리와 사용자가 만드는 프로젝트의 저장 구조가 혼동될 수 있었다. | 현재 소스 역할은 README로 연결하고 PROJECT-01이 게임 프로젝트 저장 구조의 확장임을 명시했다. |

이번 문서 편집 범위는 README·로드맵·기획 리뷰 기록이다. 진행 중이던 RUN-01 코드와 helper의 결과는 별도의 개발 상태로 인용했으며 이 문서 편집으로 새 실행 파일을 배포하지 않았다. release 앱의 Info.plist에서 **1.7.0/build 8**, 내장 capabilities.json에서 **계약 1/projectVersion 5/meshVersion 2**, 개발 소스에서 **계약 2/desktopVersion 1/engineVersion 2**를 확인했다. Mac helper 보고서의 43개 파이프·12개 UI/호스트 종료·Metal/OpenGL 결과는 개발 검증으로만 연결했다.

실제 Windows x64·ARM64·Intel Mac, 실제 Windows D3D11·IME·접근성·다중 모니터, 새 AI 스키마의 실제 제공자 호출·최종 HTML 브라우저 실행 등 기존 미확인 범위는 유지한다. Apple 공증·Windows 게시자 서명은 미적용이다. 코드가 있는 것, 특정 환경에서 실행한 것, 최종 배포한 것을 각각 구분한다.

수정 후 독립 재검토에서 과거 체크박스의 “협상 구현이 남음”을 “최종 배포 검증이 남음”으로도 명확히 했다. 같은 작업 표·소스 계약·배포 메타데이터를 다시 대조했고, ID 103개의 중복·참조·상태 집계, 표 열 수, README·로드맵·기획 리뷰의 로컬 링크 및 Markdown 제목 연결 101개 검사를 통과했다. 기존 비교 근거인 Unity 공식 AI 안내와 Unreal 5.9 Preview 공식 릴리스 노트도 확인했다. 문서 편집을 위한 새 런타임 검사나 배포 빌드는 수행하지 않았다.

## 향후 구현 목록의 남은 범위 보완 · 2026년 11월 17일

아래는 **RUN-01 개발 착수 전**의 문서 검토 기록이다. 최신 작업 상태와 집계는 위 재정리 기록과 로드맵을 따른다.

사용자의 “부족한 부분(미래 구현해야 할 부분)을 파일로 모두 정리” 요청에 따라 [로드맵](ROADMAP.ko.md)을 현재 소스와 **1.7.0 build 8** 배포 기록에 맞춰 보완했다. 별도 목록으로 분산하지 않고 기존 **23개 영역·103개 작업 ID**를 유지했다. `대기 90·진행 중 11·구현 후 검증 중 2`라는 집계는 작업 행 전체의 인수 기준이며, 이미 배포한 개별 기능의 완료 기록과 구분한다. [README](../README.md)에서 같은 파일로 안내한다.

작성자 외 런타임·Mac·Windows 담당자가 사용자 목표, 실제 진입 경로, 현재 제공 범위와 남은 기본 동작·플랫폼 제약·인수 기준을 검토했다. 이번 변경은 README·로드맵·기획 리뷰 기록이며, 제품 코드·사용자 설명서·실행 파일은 수정하지 않았다. 새로운 제품 제약을 적용한 것이 아니라 기존 구현의 제약과 향후 작업을 명확히 기록한 것이다.

| 검토에서 발견한 부분 | 문서에 반영한 조치 |
| --- | --- |
| 프로세스 분리를 UI↔호스트의 모든 장애 처리 완료로 읽을 수 있었다. | 이미 있는 플레이·작업 자식의 감시와 아직 없는 UI 통신 보호를 구분했다. 큐·메시지 크기, 막힌 파이프, 버전·연결·순서, 오류 안내·창 수명과 취소·자식 회수를 RUN-01의 인수 기준에 넣었다. |
| 짧은 E 입력 합침, 무제한 작업 출력, 후행 JSON 및 플레이 시작 크기 한도 차이가 포괄적인 통신 작업명에 가려져 있었다. | 우선 보완 표에 실제 소스 경로·문제·완료 판정을 연결하고 실제 네이티브 입력·지연·단절 인수 시나리오를 추가했다. 해당 코드를 수정한 것으로 표시하지 않았다. |
| 편집·물리·레벨 수명의 구체적인 후속 범위가 빠져 있었다. | 액터·계층 복제와 참조 재연결, 표시 없는 엔티티의 선택·감지 영역 표시, 키네마틱·힘·충격량·속도 제어, 재방문 타이머·대기 이벤트 정책을 기존 항목에 추가했다. |
| 파일 더블클릭 열기·배포 설치 경험과 플랫폼 자동화의 남은 범위가 모호했다. | PROJECT-05·BUILD-02에 OS 파일 열기·연결·일반 사용자 데이터·선택적 설치/제거를 연결했다. QA-02는 이미 존재하는 로컬 검사를 기반으로 CI·깨끗한 환경·자료 수집·최종 HTML 브라우저 검증을 추가하는 작업으로 명시했다. |
| 실제 장치 미확인과 미적용 서명이 같은 상태로 읽혔다. | Windows x64·ARM64/Intel Mac 실기기는 미확인, Apple 공증·Windows 게시자 서명은 미적용으로 분리했다. Wine D3D11 실패와 실제 Windows 결과를 구분했다. |

보완 후 같은 소스 경로·검증 기록을 기준으로 독립 재검토했다. 작업 ID 중복·개수·참조, 상태 집계·표 열 수와 README/로드맵의 로컬 링크 72개를 검사했다. 실제 앱 버전은 Info.plist의 1.7.0/build 8, 플레이어 형식은 capabilities.json의 projectVersion 5/meshVersion 2와 대조했다. 비교 근거로 기존에 연결한 Unity AI 공식 안내와 Unreal 5.9 Preview 공식 릴리스 노트도 다시 확인했다.

실행 파일에 영향을 주는 변경이 없어 새 빌드·패키징이나 런타임 테스트는 수행하지 않았다. 기존 실행 검사 결과는 [배포 검증 기록](VERIFICATION.ko.md)을 그대로 따른다. 실제 Windows·Intel Mac·ARM64, 실제 AI 제공자 호출·최종 HTML 브라우저 실행 등 미확인 범위는 이번 문서 검사로 완료 처리하지 않았다.

## 1.7 일반 엔티티와 노코드 행동 · 2026년 11월 17일

기존 모드의 규칙을 넘어 열쇠·문·상호작용을 제작하는 흐름을 검토했다. Mac의 레벨 메뉴, Windows의 추가·편집 메뉴에서 일반 엔티티를 만들고 컴포넌트와 변수·행동을 네이티브 폼으로 편집한다. 원본을 보존한 플레이·실행 변수 조회·레벨 왕복·재시작·내보내기를 인수 경로에 연결했다. JSON이나 노드 그래프 작성은 필수가 아니다.

작성자 외 플랫폼 담당자가 실제 메뉴·기본값·타입과 범위·AI 변경안·저장 수명·플랫폼 제약을 사용 설명서·번들 도움말·설계·IPC·행동 계약과 대조했다. 다음 발견을 반영한 뒤 같은 문서와 화면에서 재검토했다.

| 발견 사항 | 반영한 조치 |
| --- | --- |
| custom 모드가 기존 승패뿐 아니라 수정 수집·가시 반응·관문 포탈도 끈다는 안내가 부족했다. | 양 OS 행동 창 진입 안내와 설명서·설계에서 이동·승패·상호작용을 행동으로 지정하도록 명시했다. 변경한 안내의 텍스트 높이·버튼과의 겹침을 확인했다. |
| 변수 수 한도에서 게임 전체의 고유 변수 제한이 빠졌다. | 레벨별 변수·규칙 128개와 별개로 고유 game 변수는 프로젝트 전체 128개라는 한도를 도움말·기술 계약에 맞췄다. |
| 저장·레벨 재방문·세이브게임이 같은 기능처럼 읽힐 수 있었다. | 제작 초기값 저장, 현재 플레이의 방문 상태, 앱 종료 후 이어 하기를 분리했다. 마지막 기능은 아직 미구현이다. |
| 새 감지·접촉·회전·포탈 동작의 범위가 불명확했다. | 컨트롤러 중심점 감지, 컨트롤러 관련 접촉, 동적 회전의 위치·속도 보존, 도착 감지 초기화와 세션 전환 한도를 설명했다. |
| 일반 엔티티의 OBJ 교체·복원과 표시 없는 구성이 충돌했다. | 명시적 외형 교체는 모델 표시를 켜고 모델 복원은 상자로 돌아간다고 안내했다. 에셋 재가져오기는 기존 표시 선택을 보존한다. |

형식 5를 쓰는 제작 파일은 Studio 1.7이 필요하며 이전 1~4 읽기는 유지한다. 원격 AI는 등록된 데이터 변경안을 만들며 사용자 스크립트·임의 컴포넌트·자동 플레이 제작 에이전트는 아직 제공하지 않는다. 읽기 전용 변수 창을 실행 중단점·이벤트 추적 도구로 설명하지 않았다. 도움말과 HTML 문단 일치, 15개 목차와 내부 링크를 검사했다. 최종 문서 재검토에서는 중간 검증 기록을 현재형으로 읽을 여지와 로드맵의 신규 정의를 발견해 각각 패키징 전 과거 기록·1.5 기준선 분류로 고쳤다. 별도 검토자가 같은 지점을 재확인했고 잔여 발견은 없었다. 최종 배포·실기기 확인 범위는 [검증 기록](VERIFICATION.ko.md), 남은 범위는 [로드맵](ROADMAP.ko.md)에 남긴다.

## 부족한 기능 전체 목록과 형식 5 현황 정정 · 2026년 11월 17일

아래는 **1.7 최종 패키징 전의 중간 검토 기록**이다. 이후 완료한 수정·배포 검증은 위 1.7 절과 최신 검증 기록을 따른다.

사용자의 “부족한 부분과 미래 구현할 부분을 파일로 모두 정리” 요청에 맞춰 [로드맵](ROADMAP.ko.md)의 **23개 영역·103개 작업**을 현재 소스와 다시 대조했다. 분야별 요약, 우선순위·선행 관계·완료 기준을 유지하고, 1.5의 과거 비교표·1.6의 배포 기준·형식 5의 개발 소스를 분리했다. [README](../README.md)에서 작업 수와 문서 위치를 안내한다.

작성자 외 런타임·Mac·Windows 담당자가 각 기능 영역의 구현 경로와 남은 범위를 검토했다. 범용 데이터·AI·저장·에셋·렌더링·애니메이션·물리·NPC·게임 UI·오디오·입력·월드·프로세스·디버깅·배포·QA·협업·온라인·확장·문서·추가 플랫폼을 확인했다. 이 목록은 현재 확인된 제품 부족을 추적하며, 아직 정의되지 않은 모든 미래 기능까지 확정하는 의미는 아니다.

| 발견 사항 | 반영한 조치 |
| --- | --- |
| 일반 엔티티·행동이 소스에 추가됐는데 “고정 8종·3개 모드만 존재”로 설명했다. | 배포 기준과 개발 소스를 분리하고 형식 5 읽기·저장, 컴포넌트 폼, 변수·이벤트·행동과 남은 제한을 기록했다. |
| 일부 기능은 상단에서 부분 구현, 상세 표에서는 대기로 표시했다. | PHYS-01·WORLD-01·DEBUG-01·DOC-03을 진행 중으로 맞추고 남은 범위를 명시했다. 전체 인수 기준을 충족하지 않은 항목은 완료로 올리지 않았다. |
| RUN-03이 임의 스크립트 도입을 필수로 보이게 했다. | 선언형 행동의 실행 예산·순환 방지와, 향후 확장 시 필요한 권한·격리를 구분했다. |
| 틱 예산이 start→portal의 레벨 간 반복을 제한하지 못한다. | 당시 RUN-03의 우선 보완 사항과 통합 인수 시나리오에 세션 전체 전환 제한·중단·복구를 추가했다. 이후 1.7에서 런타임 제한을 구현·검증했다. |
| 열쇠·문 예제만으로 범용 행동 데이터 흐름을 완료 처리할 수 있었다. | CORE-03에 변수 간 비교·값 복사·수식·이벤트 데이터 전달과 타입/수명 검증을 명시했다. |
| Windows의 실행 중 모니터 DPI 변경 검증이 불명확했다. | EDIT-04에 입력 좌표·폰트·레이아웃 갱신을 명시했다. |
| 형식 5 계약에서 entity.components가 선택 사항으로 읽히고 표시·트리거 의미가 모호했다. | 필수 객체/빈 객체 허용, render 없는 엔티티의 비표시, 컨트롤러 중심점 감지를 실제 구현과 맞췄다. |

수정 후 런타임 검토자가 같은 소스·문서를 재검토해 잔여 필수 수정이 없음을 확인했다. Mac 담당자도 주요 기능군과 부분 구현 구분을 확인했다. 작업 ID 개수·중복·참조, 표 구조와 내부 링크를 검사했다. 공식 Unreal Blueprint·Unity Prefab·양사의 AI 안내도 다시 확인해 AI 연결 자체를 독점적인 차별점으로 설명하지 않았다.

당시 release 앱의 Info.plist는 **1.6.0**, 내장 템플릿 계약은 **projectVersion 4**였다. 소스의 형식 5와 Windows helper 갱신만으로 최종 게임 배포를 완료 처리하지 않았다. Windows 실기·ARM64 실행·D3D11·Intel Mac·접근성·다중 모니터 등 미확인 환경과 공증·게시자 서명은 별도 항목으로 유지했다.

본 요청의 README·로드맵·계약·리뷰 기록 변경은 실행 파일에 포함되지 않아 이를 이유로 재패키징하지 않는다. 병렬로 마무리한 기존 네이티브 검증과 Mac 시트 수명 수정은 [코드 리뷰](CODE-REVIEW.ko.md)와 [검증 기록](VERIFICATION.ko.md)에 별도로 남긴다.

## 로드맵 현황 보완과 1.6 변환 · 2026년 11월 17일

최신 소스·배포물과 [로드맵](ROADMAP.ko.md)을 대조해 **23개 영역, 103개 항목**으로 갱신했다. 1.5.0 비교 기준선은 유지하고 1.6의 구현 세부 결과, 남은 범위와 실행 환경을 별도로 기록했다. 모든 항목의 구현을 시작했다는 표현은 실제 진행 중인 4개 기반 작업으로 바로잡았다. 문서의 작업 수는 제품 완성률을 의미하지 않는다.

두 명의 별도 검토자가 주요 기능군 누락, 사용자 목표, 구현·미구현 구분, 완료 기준과 선행 관계를 검토했다. CORE-01의 일반 엔티티 범위는 CORE-02로 명시해 변환 구현만으로 범용 모델까지 완료했다고 읽히지 않게 했다. 빠진 런타임 생성·삭제·활성 전환은 CORE-06으로 추가하고 참조·이벤트·물리·렌더 리소스 정리와 재시작·저장 정책을 인수 기준에 넣었다. 에셋·렌더링·애니메이션·물리·NPC·UI·오디오·입력·월드·저장·배포·디버깅·협업·온라인·SDK와 장기 확장 범위도 다시 확인했다.

변환의 제품 흐름은 Mac 디테일과 Windows 변환 창, 내장 한국어 명령, 저장·복원, 플레이·내보내기까지 검토했다. 회전은 도, 축별 크기는 기존 균일 크기에 곱하며 부모 변경은 로컬 값을 유지한다. 정적·시각 자식과 동적 강체의 운동 정책, 형식 4·기본 중력 9.81, 원격 AI의 변환 생성 미지원과 수치 한도를 진입점·도움말·설계에 반영했다.

| 발견 사항 | 수정 및 재검토 |
| --- | --- |
| Windows에서 기존 기본값을 그대로 적용해도 identity 배열이 기록되어 형식 4 물리로 전환됐다. | Mac과 같이 기본 배열을 생략하고 변환 창에 물리 안내를 추가했다. 실제 Win32 입력·출력 객체 비교와 안내문 높이를 검사했고 별도 검토자가 다시 확인했다. |
| 에셋을 가져오면 항상 형식 2라는 문구가 형식 3·4와 충돌했다. | DESIGN·IPC에 최소 형식과 새 변환의 형식 4 유지 정책을 명시했다. |
| 변환의 인수 시나리오가 설계에 없었다. | 회전·비균일 부모/자식, 화면·충돌 일치, 저장·재열기·실행 취소, 기본값 형식 보존과 플레이·배포 확인을 추가했다. |

수정 후 별도 검토자가 같은 문서·코드를 다시 확인했고 잔여 발견 사항은 없었다. 작업 ID·표 구조·저장소 링크를 검사했다. 코드 리뷰와 실제 실행 결과는 [코드 리뷰](CODE-REVIEW.ko.md), [배포 검증](VERIFICATION.ko.md)에 남긴다. Windows 실기기·ARM64·이번 버전의 D3D11 및 Intel Mac 실기기 확인은 로드맵 QA-01에 계속 남아 있다.

## 향후 구현 로드맵 · 2026년 11월 17일

[향후 구현 로드맵](ROADMAP.ko.md)을 추가하고 [README](../README.md)에서 연결했다. 현재 1.5.0의 부족한 기능과 확장·검증 작업을 23개 영역, 102개 항목으로 정리했다. 항목별 상태·우선순위·완료 기준, 영역별 선행 작업과 통합 인수 시나리오를 포함했다. 일정이나 아직 없는 기능의 출시를 확정하지 않았다.

작성자와 별도 검토자가 기획 리뷰를 진행했다. 사용자 목표, 자연어 제작의 진입점, 현재 기능과 미래 기능의 구분, 기본값의 표현, 저장 호환성, 플랫폼 제약, 설명서 연결과 인수 조건을 확인했다. 현재 상태의 근거로 장면·프로젝트·AI 변경안·물리·메시·저장·내보내기·실행 경로를 읽었다.

| 발견 사항 | 반영한 조치와 재검토 |
| --- | --- |
| 에셋 기능의 완료 기준에 미리보기·배포를 요구하면서 렌더링·애니메이션·오디오 전체의 선행으로 지정하면 순환 관계가 생긴다. | 에셋 타입·직렬화·참조 계약을 먼저 마련하고, 미리보기·재생·배포는 해당 런타임과 함께 완성하도록 각 영역을 수정했다. 같은 의존 관계를 다시 읽어 순환을 해소했음을 확인했다. |
| 네이티브 유지 조건이 선택적 HTML 배포까지 포함하는 것처럼 읽힐 수 있다. | 기본 편집기와 네이티브 배포 게임으로 범위를 명시하고 HTML의 실행 환경을 구분했다. |
| 편집 이력과 프로젝트 크기 설명에 일부 제한이 빠졌다. | 최대 40개 외에 이력 스택별 64 MiB 예산, 프로젝트 읽기·저장과 게임 데이터의 32 MiB 한도를 `boundedHistory`·`commit`·게임 데이터 로더와 대조해 기록했다. |
| 사용자 셰이더·실행 중 갱신·플레이 속성의 제작 데이터 반영을 별도로 추적할 필요가 있다. | RENDER-07·RUN-05·DEBUG-05를 추가하고 실패 복구·지원 백엔드·원본 보존을 완료 조건으로 명시했다. |

수정 후 별도 검토자가 같은 문서와 코드 근거로 재검토했고 잔여 발견 사항은 없었다. 문서 검사로 작업 ID의 중복·누락 참조, 상태·우선순위·완료 기준 형식, Markdown 표와 저장소 내부 링크를 확인했다.

이번 변경은 기획 문서와 README에 한정된다. 실행 코드·저장 형식·번들 도움말·배포 파일은 변경하지 않아 프로그램 테스트와 재빌드는 수행하지 않았다. 기존 배포물의 검증 범위는 [배포 검증 기록](VERIFICATION.ko.md)을 그대로 따른다. Windows x64·ARM64와 Intel Mac 실기기, 이번 게임 배포본의 Windows Direct3D 11 실행, Apple 공증·Windows 게시자 서명은 로드맵의 별도 검증·배포 항목으로 남겨 두었다.

## 1.5 네이티브 게임 배포 · 2026년 11월 17일

- 제작 결과를 macOS 앱 또는 Windows EXE로 실행·공유하는 흐름을 추가했다. 양 플랫폼의 네이티브 게임 내보내기에서 macOS Universal·Windows x64·Windows ARM64를 선택한다. 대상별 실행 파일을 편집기에 포함해 개발 도구 설치 없이 내보낸다.
- 기본 내보내기 진입점에 네이티브 게임을 두고 HTML은 형식을 표시한 별도 메뉴로 제공한다. 편집용 프로젝트 저장과 플레이용 배포가 각각 어떤 결과를 만드는지 설명서를 갱신했다.
- 게임 화면은 현재 레벨, 점수·시간과 조작 안내를 제공한다. 다시 시작은 게임의 시작 레벨로 돌아가고 Esc는 일시 정지·계속을 처리한다. 창 전환 시 입력을 해제하고 시계를 멈춘다.
- 한글 게임 이름, 공용 의자와 양방향 포탈이 있는 ‘두 섬의 관문’을 배포 예제로 사용했다. Mac은 ZIP 안의 앱 전체를 복사하고 Windows는 해당 CPU용 EXE 하나를 전달하도록 안내한다.
- Intel Mac·Windows 실기기의 실행은 별도 확인 대상으로 기록한다. Mac 실행 파일의 로컬 서명, Apple 공증과 Windows 게시자 서명의 현재 범위를 사용자 설명서에 명시했다.

## 1.4 한 프로젝트에 여러 레벨 · 2026년 11월 11일

- 프로젝트 이름, 편집 중인 레벨, 시작 레벨은 서로 독립적이다. 현재 레벨 전환은 상단에 두고 만들기·복제·이름 변경·삭제·시작 지정을 같은 목록에서 제공했다. macOS와 Windows 양쪽에서 출발 레벨을 선택해 플레이할 수 있다.
- 기존 관문에 목적지를 지정해 포탈로 바꾸는 흐름을 채택했다. 한 방향으로만 연결할 수 있고, 도착 위치로 플레이어 시작점과 특정 관문을 모두 지원한다. 왕복 연결에서 즉시 돌아가는 현상을 막도록 도착한 관문을 벗어난 뒤에만 재진입을 판정한다.
- 모델 교체와 사용 횟수는 프로젝트 전체에 적용한다. 레벨을 이동해도 플레이 중 수집한 수정과 남은 시간이 유지된다. 플레이 종료는 편집하던 레벨과 원래 배치로 돌아간다.
- 같은 의자가 마을과 유적에 배치된 편집용 예제와 완주 가능한 내보내기 파일로 제작부터 전달까지 검토했다. [두 섬의 관문 예제](../examples/Portal-Trail.vibereal.json)

## 1.3 프로젝트 에셋 · 2026년 11월 11일

제작자가 이전에 가져온 의자를 다른 자리에 하나 더 놓으려면 원본 OBJ를 다시 찾고 액터의 외형을 개별 교체해야 했다. 콘텐츠 드로어에서 기본 액터와 프로젝트 에셋을 전환하고, 월드 아웃라이너를 선택하지 않고도 파일을 가져올 수 있도록 했다.

| 제작자 시나리오 | 제품에 반영한 내용 |
| --- | --- |
| 정원 의자를 두 곳에 놓는다. | 프로젝트 에셋에서 이름을 검색하고 모델의 실제 실루엣·삼각형 수·배치 수를 확인한다. 배치 버튼과 한국어 명령 두 경로를 제공한다. 색상·물리·트랜스폼은 액터별로 지정한다. |
| 원본 모델을 다듬어 기존 배치에 반영한다. | 프로젝트 에셋의 모델 교체는 연결된 액터 모두에 적용한다. 디테일에서 단일 액터의 OBJ를 교체하면 그 액터만 독립한다. |
| 실수로 에셋을 삭제한 뒤 되돌린다. | 확인창에서 장면에 놓인 액터의 외형이 유지된다고 안내한다. 실행 취소는 에셋과 배치 연결을 함께 복원한다. |
| 프로젝트를 다른 컴퓨터로 옮기거나 완성한 게임을 공유한다. | 프로젝트 JSON에 라이브러리 전체를 담는다. 독립 게임 HTML에는 사용하지 않은 모델을 싣지 않는다. 구버전에서 새 라이브러리 정보를 잃지 않도록 에셋을 담은 파일의 장면 버전을 올렸다. |

Mac과 Windows의 드로어·파일 선택기·사용 설명서를 각각 대조했다. 정원 의자와 같은 모델이 목록에 ‘바위’로 표시되던 내부 유형명을 찾아, 라이브러리에 연결된 액터를 ‘메시 액터’로 표시했다. [가져오기 예제](../examples/assets/정원%20의자.obj) · [배포 검증](VERIFICATION.ko.md)

## 1.2 레벨 편집기 배치 · 2026년 11월 11일

기존 편집기 화면에서 오브젝트 목록은 왼쪽, 속성은 오른쪽에 있어 선택하고 값을 수정할 때 뷰포트를 가로질러야 했다. 아래쪽의 한 줄 입력란은 제작의 주 진입점인데도 일반 속성 필드와 비슷해 보였다. Epic의 레벨 에디터 기본 배치에서 자주 오가는 패널의 위치와 선택 흐름을 확인했다. [Epic의 레벨 에디터 인터페이스](https://dev.epicgames.com/documentation/en-us/unreal-engine/unreal-editor-interface)

| 제작자가 하려는 일 | 배치와 기능 | 확인 기준 |
| --- | --- | --- |
| 장면 속 특정 나무를 찾고 위치를 조정한다. | 오른쪽 위 월드 아웃라이너와 아래 디테일을 한 열에 둔다. | 이름을 검색해 행을 선택하고, 뷰포트와 디테일이 같은 액터를 가리키는지 확인한다. |
| 기본 액터를 배치한 뒤 말로 수정한다. | 하단에서 콘텐츠 드로어와 바이브 콘솔을 전환한다. | 액터를 하나 추가한 뒤 콘솔을 열고 선택한 대상을 명령으로 바꾼다. |
| 앞뒤로 겹친 액터의 배치를 확인한다. | 원근·상단·정면·우측 시점, 솔리드·와이어프레임, 선택 액터 초점(F)을 뷰포트에 둔다. | 시점과 표시 방식을 바꿨을 때 실제 장면이 달라지고, 초점 이동 후 선택한 액터가 화면 중앙에 오는지 확인한다. |
| 편집 위치에서 플레이를 시험하고 돌아온다. | 상단 플레이 조작과 중앙 레벨 뷰포트를 함께 둔다. | 편집 시점과 플레이 카메라의 용도를 구분하고, 중지 뒤 원래 배치로 돌아가는지 확인한다. |

첫 실행에서 장면과 바이브 콘솔이 함께 보여 제작자가 곧바로 문장을 입력할 수 있다. 콘텐츠 드로어는 하단 버튼 또는 Ctrl+Space로 연다. 열려 있는 탭을 다시 눌러 뷰포트 높이를 확보한다. 두 플랫폼의 실제 조작 차이를 설명서에 반영했다. macOS 콘솔은 Return, Windows 콘솔은 Ctrl+Enter로 문장을 적용한다. Windows 강체 속성은 디테일의 물리 설정 버튼에서 열고, macOS에서는 디테일 안에서 바로 바꾼다.

macOS 실제 앱에서 한글 검색과 재선택, 기본 액터 추가, 하단 패널 접기, 투영·표시 방식 8조합과 플레이 복귀를 점검했다. Windows x64는 호환 환경에서 아웃라이너 검색·선택, 드로어의 액터 추가와 실행 취소, 명령과 플레이를 점검했다. Windows 실기기에서의 IME와 디스플레이 배율, ARM64 실행은 별도 확인 항목이다. [배포 검증 기록](VERIFICATION.ko.md)

## 1.1 네이티브 편집기 · 2026년 11월 11일

제작자가 앱을 열고 한글로 장면을 고친 뒤, 게임이 멈춘 상황에서도 작업을 보존하고 다시 플레이할 수 있는지를 검토했다. 기본 실행에서 OS 창을 시작하는 분기, 두 플랫폼의 메뉴·상태 처리, 설정 저장, OBJ와 공유용 HTML의 데이터 경로를 제품 설계와 대조했다.

| 제작자가 확인할 일 | 설계에 반영한 결정 | 인수 시나리오 |
| --- | --- | --- |
| 게임이 멎어도 내가 만든 장면을 보관한다. | 저장 대상은 호스트의 원본 장면이다. 엔진 정지와 종료를 UI 상태로 표시하고 중지와 새 플레이를 제공한다. | 낙하 중인 강체와 움직이는 플레이어가 있는 엔진을 OS에서 일시 정지하고 저장했다. 재실행 후 원래 배치와 모델이 돌아왔다. |
| 평소 사용하는 편집 창에서 GPU API를 선택한다. | macOS는 Metal·OpenGL, Windows는 Direct3D 11·OpenGL을 제공한다. 자동 선택은 각 OS의 기본 API부터 시도한다. | 각 플랫폼의 설정 선택지·자동 분기·실제 장치 이름을 표시하는 코드를 추적했다. 실기기에서 장치 생성과 픽셀을 읽는 검증은 배포 기록에서 관리한다. |
| 한글 명령·모델 편집·물리의 결과를 한 장면에서 확인한다. | OS 텍스트 컨트롤에서 명령을 받고 검사한 장면을 저장한다. OBJ 형상과 명시적 강체의 충돌 영역은 같은 제작 작업에서 얻는다. | 내장 모드로 “선택한 바위를 높이 5에서 떨어뜨려 줘”를 적용하고 OBJ 외형으로 바꿨다. 실제 엔진에서 사용자 입력과 낙하를 확인했다. |
| 모델 연결과 GPU 선택을 다른 컴퓨터에서 다시 설정할 수 있다. | 연결·그래픽 설정은 로컬 사용자 데이터에 두고 프로젝트에는 게임 장면을 저장한다. 비밀 키 입력은 네이티브 설정 창에서 제공한다. | 장면 저장 구조와 기기 설정 구조, UI에 전달하는 공개용 설정 필드를 대조했다. |
| 친구에게 게임 파일 하나를 건넨다. | 독립 HTML은 브라우저에서 그림을 그리고 Web Worker로 게임을 진행한다. 설치형 편집기의 네이티브 GPU 선택은 해당 기기의 설정이다. | 공유 포맷과 데스크톱 실행 경로를 [제품·설계 명세](DESIGN.ko.md)와 [프로세스 명세](IPC.ko.md)에 구분해 기록했다. |

장애 인수 테스트는 macOS arm64에서 실제 엔진 자식만 지정해 SIGSTOP과 SIGKILL을 각각 보냈다. 동일한 장애 시나리오를 다른 OS에서 재현할 때는 그 실행 파일과 OS의 프로세스 중지 기능을 사용한다. 배포물별 GUI·GPU·서명 및 실제 장치 검증 범위는 [배포 검증 기록](VERIFICATION.ko.md)에 있다.

## 1.0 웹 기반 제작 흐름 · 이전 검토 기록

2026년 11월 11일 기준으로 그래픽 API 연동과 물리 엔진 추가가 기존 제작 흐름에 미치는 영향을 검토했다. 기준 시나리오는 비개발자가 물체를 배치하고 물성을 조정한 뒤, 자신의 컴퓨터에서 플레이하고 다른 사람에게 게임을 전달하는 과정이다.

### 검토 결론

자연어와 속성 패널 모두에서 물리 설정을 편집할 수 있으며, 플레이를 끝내면 편집할 때의 위치가 복원된다. 그래픽 API 선택은 기기에 귀속되고, 물체의 질량·중력·승리 규칙은 게임에 귀속된다. 이 구분을 편집기 라벨, 사용 설명서, 저장 형식에 반영했다.

### 발견사항과 조치

| 발견한 문제 | 기획·구현 조치 | 확인 근거 |
| --- | --- | --- |
| GPU를 선택했을 때 실제 사용 중인 API로 오해할 여지가 있었다. | 그래픽 설정에 저장된 선택과 현재 창의 드라이버 보고값을 함께 표시한다. 기본 브라우저나 드라이버가 다른 경로를 사용한 경우도 설명한다. | 설정의 ‘현재 창의 렌더러’ 항목과 사용 설명서의 ‘그래픽 백엔드 선택’을 대조했다. |
| 별도 창에서 현재 장면을 확인하는 기능과 네이티브 게임 실행의 범위가 불명확했다. | 버튼을 ‘현재 프레임을 네이티브 뷰포트로 열기’로 표기한다. 네이티브 창은 스냅샷을 회전·확대하며, 게임 입력과 시간 진행은 편집기의 플레이 및 배포 HTML에서 처리한다. | 네이티브 뷰어가 카메라 행렬·정점·색상을 읽는 경로와 게임 플레이어 경로를 대조했다. |
| 복잡한 장면이 삼각형 제한을 넘을 때 네이티브 미리보기가 뒷부분을 생략할 수 있었다. | 프레임 예산을 초과하면 전송 전에 200,000개 한도를 안내한다. 원본 장면에서 모델 수나 면 수를 조정할 수 있다. | 예산을 넘는 장면에서 부분 프레임을 반환하기 전에 한도 오류를 내는 회귀 테스트가 통과했다. |
| 새 중력을 기존 프로젝트에 무조건 적용하면 과거에 설계한 점프 동선이 달라질 수 있었다. | 중력과 강체를 선택 속성으로 저장한다. 물리를 켠 장면은 고정 시간 간격으로 계산하고, 물리 속성이 없는 장면은 기존 이동 로직을 사용한다. | 기존 세 가지 시작 장면의 완주·점프·복원 테스트와 물리 놀이터의 낙하·밀기·편집 복원 테스트가 통과했다. |
| 물성 전문 용어만 제공하면 처음 사용하는 사람이 동작을 확인하기 어렵다. | ‘물리 놀이터’와 ‘높이 5에서 떨어뜨려 줘’를 시작점으로 제공한다. 조절값의 효과를 플레이에서 비교하는 실습을 설명서에 넣었다. | 실제 기본 장면과 명령 실행기를 이용해 바위의 시작 Y=5, 동적 강체, 중력 4, 반발 0.8을 확인했다. JSON 저장·복원 뒤에도 같은 값을 읽었다. |

### 자연어 동작 재검토

물리 놀이터의 ‘낙하 상자’라는 이름을 낙하 동작으로 읽어 삭제·재색상 요청을 바꾸던 문제를 바로잡았다. 선택한 나무 옆에 동적 바위 두 개를 배치할 때에도 기존 나무의 물성은 보존하고 새 바위 두 개에만 강체를 부여한다. 한국어와 영어로 이 두 경로를 재실행했다. 제작자가 지정한 이름과 배치할 기준점을 편집 대상과 구별하는 테스트를 추가했다.

### 구현 검증과 연결

- 명령·게임·물리 테스트에서 잘못된 물성 범위, 강체를 지원하지 않는 오브젝트, 복합 명령이 일부만 적용되는 상황을 확인한다. 물리 테스트는 낙하·적층, 구체 간 운동량 전달, 마찰·반발, 서로 다른 화면 갱신 주기의 결과, 플레이어의 밀기를 검사한다. `node --test tests/commands.test.cjs tests/physics.test.cjs tests/engine.test.cjs`로 재실행할 수 있다.
- 기획 문서의 플랫폼 표를 네이티브 렌더러의 빌드 분기와 대조했다. macOS Metal·OpenGL 뷰어는 Intel과 Apple Silicon 슬라이스를 포함하며 Windows Direct3D 11·OpenGL 뷰어는 x64와 ARM64용 GUI 실행 파일로 빌드된다. 실행 파일 형식 검사와 GPU에서 실제 프레임을 확인하는 검증은 각각 기록한다.
- 그래픽 설정을 변경해도 게임의 장면 데이터는 같은 형식을 사용한다. 독립 HTML은 WebGL, 게임 규칙과 물리 라이브러리를 함께 포함한다. 네이티브 창의 GPU 경로와 게임 파일의 실행 조건을 도움말에서 각각 확인할 수 있다.

- 그래픽 백엔드 변경 전에는 진행 중인 디스크 저장을 기다린다. 저장 충돌이나 실패가 있으면 새 편집 창이 디스크에 보관한 장면을 열 수 있음을 안내하고 기존 창에서 JSON을 보관할 방법을 제공한다. 설정 변경으로 새 창이 열리는 코드 경로와 현재 변경을 잃지 않는 복구 절차를 검토했다.

### 남은 검증

맥의 Metal·OpenGL 네이티브 렌더링과 Wine 호환 환경의 Windows x64·OpenGL 및 D3D11 렌더링을 확인했다. Windows x64·ARM64 하드웨어에서 Direct3D 11·OpenGL 네이티브 프레임의 실제 출력, 백엔드를 선택해 연 브라우저 창의 드라이버 보고값, 장치를 바꾼 뒤의 프로젝트 플레이는 플랫폼별 실행 검증 항목이다. 호스트에서 만든 바이너리의 형식 검사만으로 이 항목을 통과 처리하지 않는다. 장치나 드라이버가 바뀌면 GPU 컨텍스트 생성 결과와 실패 안내도 다시 확인한다.

### 다음 변경의 검토 기준

프롬프트 해석이나 강체 기본값이 바뀌면 설명서의 낙하 실습을 그대로 실행한다. 렌더러·저장 형식·배포 방식이 바뀌면 기획의 플랫폼 표와 사용자의 실제 진입 경로를 대조한다. 코드 검토에서는 수정한 경로와 회귀 테스트를, 기획 검토에서는 바뀐 사용자 동작, 해결한 문제, 장치별로 남은 검증을 기록한다.
