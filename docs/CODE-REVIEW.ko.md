# 코드 리뷰 기록

## QA-02 fresh editor 첫 프로젝트 저장 회귀 수정 · 2026년 12월 6일

현 head full-run 시도에서 실제 `behavior_pipe.py`가 새 host의 첫 open을 거부하고, Go normal/gameplayer는 component catalog version assertion이 v7에 고정된 것을 찾았다. startup의 in-memory starter는 `storedRevision`이 비어 있고 `project.json`도 없을 수 있다. 이를 삭제된 기존 프로젝트와 구분해, 과거 저장 revision이 있을 때만 missing-file conflict로 처리하고, 실제 파일이 나타난 경우 revision 불일치는 계속 거부하도록 했다. 자동 세대는 이전 문서가 저장된 revision을 가졌을 때만 보관한다. 카탈로그 assertion을 구현의 현재 v9 계약에 맞췄다.

수정 후 Go targeted normal/race, `go vet`, Linux editor build와 실제 editor→enginechild `behavior_pipe.py` 왕복이 통과했다. 전체 최신 suite도 `44f5346`에서 quota-free 29/29 명령으로 통과했다. 최초 실행의 실패 로그와 수정 후 로그·소스 해시는 [검증 요약](verification/qa02-pr13-first-open-fix-20261206/summary.json)에 있다. macOS/Windows native build·GUI/GPU·패키지 재시작은 미검증이며 작성자 self-review다.

## PHYS-02 Linux component kinematic slice · 2026년 12월 6일

Go authoring/component validation과 JS authoring을 따라가며 `static|dynamic|kinematic`이 component collider에만 허용되고 기존 `object.body`는 static/dynamic으로 유지되는지 확인했다. Cannon 준비 단계는 kinematic의 실제 mass를 0으로 만들고 `Body.KINEMATIC`으로 설정하며, `driveKinematic`은 등록된 kinematic만 고정 간격 목표 위치·최단 호 quaternion 회전 속도로 구동한다. 정적·동적 접촉, timeline 적용, 고정 간격 물리 전후 `syncAttached`, type 4 checkpoint 직렬화와 fresh physics world 재구성까지 추적했다.

발견 사항: 첫 draft의 native Windows 회귀 assertion 설명이 반대 의미를 담고 있어 assertion은 성공하지만 실패 설명이 틀렸다. 문구를 바로잡았다. 하위 계층의 비강체 affine 변화는 모양을 재생성하고 collider를 목표 위치에 고정하므로 dynamic actor를 밀지 않는다. 이 동작은 코드 주석·제품 설명에 제한으로 남기고 rigid transform의 timeline/contact 경로와 섞지 않았다. 표적 Node 75/75, Go component validator/catalog, `go vet`, JS/Python syntax 및 6개 native source-contract assertion 통과. 전체 범위와 로그는 [근거](verification/phys02-kinematic-linux-20261206/summary.json)에 있다.

AppKit/Win32 compile·GUI/GPU, Mac/Windows 실기기와 배포 player는 이 Linux 검사 범위가 아니다. xcrun/clang++/MinGW가 없으며 native source assertion을 플랫폼 acceptance로 계산하지 않았다. 작성자 self-review이며 독립 리뷰어는 참여하지 않았다.

## PHYS-02 Linux 캡슐 collider/trigger slice · 2026년 12월 6일

컴포넌트 Go/JavaScript validator와 AI/native catalog에서 `physics.js` shape cooker, Cannon convex contact/query, `simulation.js`의 trigger volume과 controller point 감지, checkpoint geometry capture까지 경로를 따라갔다. X/Z가 같은 원형 단면이고 Y가 지름 이상인 현재 capsule contract를 검사하고, [Node·Go·vet·selector 확인](verification/phys02-capsule-linux-20261206/summary.json)을 기록했다. 첫 구현의 cap face winding이 안쪽을 향하는 것을 생성 normal 출력과 contact 부재로 발견해 winding을 뒤집었다. 최종 회귀는 실제 Cannon contact, 바닥 안착, sphere overlap, convex checkpoint capture를 검사한다.

12 radial segment geometry는 checkpoint bounds 안에 들어가며 trigger body와 controller point test가 같은 polygon face를 사용한다. checkpoint의 fresh-world restore는 이번 검사 범위에 넣지 않았다. Mac/Windows native 소스 선택자는 확인했지만 AppKit/Win32 compile·GUI·GPU를 실행하지 않았다. 작성자 self-review이며 독립 리뷰어는 참여하지 않았다.

## PHYS-01 행동 10 형상 겹침 질의 · 2026년 12월 6일

`web/scene/components.js` 공개 저장 검증과 프로젝트/장면 버전 승격부터 Go 표현식 타입 검사·실제 compiler→Goja 실행, `web/runtime/behavior.js`의 body actor 준비, `simulation.js` query callback, `physics.js`의 Cannon `Narrowphase.getContacts`까지 데이터 경로를 따라갔다. 좁은 phase query는 별도 scratch 결과·pool을 사용하고 충돌 필터·body ownership·attached 상태를 확인하며 broadphase·월드 접촉 기록을 건드리지 않는다. Checkpoint 준비는 실행 함수를 새 후보에 다시 주입한다.

검토에서 두 버전 연결 누락을 발견했다. 첫째, AI의 action8 참조가 형식 10 규칙/FSM 및 중첩 `forEach` 안의 표현식 노드를 거부할 수 있어 action10 recursive schema를 추가했다. 둘째, Windows/macOS native promotion은 일반 규칙만 훑어 상태 머신 `onEnter`/`onExit`·transition 조건/행동에 든 `overlaps`를 형식 9로 낮출 수 있어 두 경로를 계산에 포함했다. 추가한 Go schema test와 Windows CPU test가 이 경계를 검사한다.

Linux 결과: Node 34/34, Go 표적 test 4개(실제 컴파일 Goja 포함), `go vet ./internal/studio`, Windows validator의 Linux CPU 실행 및 macOS source contract, JS syntax, `git diff --check` 통과. [명령·로그·source hash·플랫폼 제한](verification/phys01-shape-overlap-linux-20261206/summary.json). Mac AppKit/Xcode build, Windows GUI build, GPU/device acceptance는 실행하지 않았다. 작성자 self-review이며 독립 리뷰어는 참여하지 않았다.

## CORE-02D mode authoring host handoff · 2026년 12월 6일

Mac `Studio.m`과 Windows `main.cpp`의 project inspector mode/goal/seconds fields, browser `editor.js` mode change, AI patch, Go `desktop.editObject`/`rulesForMode`를 따라갔다. native `project` operation은 current name/theme을 유지한 host save transaction으로 format13·preset v1을 commit하며, `custom` 전환에서 version field를 지운다. AI mode selection과 legacy timer-only update도 별도 검사했다. 프로젝트 문서 왕복·undo revision 및 디스크 기록을 표적 Go test로 확인했다. normal/race 모두 통과. 실제 native UI는 Linux에서 실행하지 않았다. [결과·해시·제약](verification/core02d-mode-authoring-linux-20261206/summary.json). 코드 self-review이며 독립 리뷰는 없다.

## CORE-02C versioned mode preset · 2026년 12월 6일

변경 경로를 Go scene `Rules` validation/promotion/portable serialization, AI와 native mode-edit transaction, shared AI/native catalog, JavaScript scene-format/runtime/editor/command path, engine timer/portal 표시, project savegame content fingerprint까지 따라갔다. `presetVersion`은 built-in mode에서만 strict하게 허용하고, 누락은 legacy wire shape를 유지한 채 v1로 해석하며 explicit v1은 scene format13으로 승격한다. Go와 JS의 preset catalog를 구조 비교하고 collect/race/survive의 legacy↔v1 golden run을 snapshot마다 비교한다.

검토 중 savegame content projection의 scene-version allowlist가 13을 거부하는 누락을 찾았다. 13 허용과 regression을 추가했고 targeted test가 통과했다. 무제외 Go full run은 현재 Mac bundle 필수 파일과 Windows engine-version resource가 누락된 native export 3개 그룹에서만 실패했다. overlay `/tmp`가 가득 찬 상태의 첫 필터 실행은 gamebundle 임시 폴더 생성도 실패했으나, 같은 필터를 `TMPDIR=/dev/shm/vibereal-core02c-tmp`와 공용 Go cache로 재실행해 모든 Go 패키지가 통과했다(Studio 114.295초). targeted race, Go vet, Node 527/527도 통과했다. 명령·로그·해시는 [verification summary](verification/core02c-mode-presets-linux-20261206/summary.json)에 기록한다. self-review; 독립 코드 리뷰는 없다.

## CORE-02B gameplay role component · 2026년 12월 6일

`Components` strict decode에 nullable 검사를 포함한 `gameplay`를 더하고 role을 `collectible`·`hazard`·`exit`로 제한했다. Generic portal은 출구 역할에만 허용하고 project promotion/validation이 역할 데이터의 형식 17 요구를 강제한다. Go/JS scene·project·prefab·portal·savegame checkpoint·runtime·editor semantic reads를 `hasRole/objectHasRole`로 통일했다. Native Mac/Windows component forms는 shared descriptor를 사용하며 project format 17 전에는 역할 선택을 숨긴다. Offline command의 역할 단어가 object-type targeting과 충돌하던 경우도 분리했다. Go role/project/prefab 테스트 normal/race, `go vet`, Node 521/521, `git diff --check`가 통과했다. Linux는 AppKit/Win32 build와 GUI/GPU 수용을 증명하지 않는다. [소스 해시·검증·제한](verification/core02b-gameplay-roles-linux-20261206/summary.json). 작성자 self-review이며 독립 검토는 없다.

## CORE-02A actor 역할 profile 연결 · 2026년 12월 6일

기존 고정 actor 문자열이 Go scene validation·controller/portal/savegame 경로와 JavaScript format/editor/runtime 여러 곳에서 중복 의미를 가졌다. bounded role profile을 추가해 controller·collectible·exit·hazard 역할과 기본 rigid-body 모양을 Go/JS에서 일치시키고, 해당 사용처를 helper로 전환했다. Go의 기존 actor capability와 JS profile은 `TestTimelineGoAndRuntimeCapabilityContract`에서 구조 및 matrix로 비교한다. 관련 portal/prefab/savegame 테스트 일반/race, `go vet`, 전체 Node 517/517, `git diff --check`가 통과했다. [결과·해시·남은 범위](verification/core02a-actor-role-profiles-linux-20261206/summary.json). ID·format·legacy JSON은 변경하지 않았으며 explicit migration이나 native/AI profile 연결을 완료하지 않았다. 작성자 self-review이며 독립 검토는 없다.

## QA-02 live PR 상태 대조 · 2026년 12월 6일

GitHub connector 조회로 PR #12 병합 시각/merge SHA, 완료된 quota 실패 workflow run, 열린 PR 없음, 현재 checkout SHA에 연결된 `pull_request` run 없음을 확인했다. Automation tool inventory에는 webhook schema discovery나 현재 conversation wakeup API가 나타나지 않았다. 이 결과는 상태를 기록하지만 미래 이벤트를 대화 재개에 연결하지 않는다. [조회 결과](verification/qa02-pr-status-20261206/summary.json). 읽기 전용 확인이며 독립 검토는 없다.

## QA-02 quota-free runner 저장소 루트 전달 · 2026년 12월 6일

tmpfs 작업 사본에서 native collection 검사 스크립트가 디렉터리 깊이로 원 저장소의 `.github/scripts/native_qa.py`를 찾다가 `/dev/.github`로 해석하던 실패를 재현했다. 검사 코드는 `VIBEREAL_REPO_ROOT`를 우선 사용하고 개발 트리에서 직접 실행할 때는 기존 경로 추정을 fallback으로 남겼다. host-local runner는 checkout 경로를 전달하고 Docker runner는 read-only `/input` mount를 전달한다. 두 bash 파일 syntax, `git diff --check`, portable collection action 23개·expression/function signature 65개·native editor source wiring 25개를 통과했다. 전체 suite는 이 harness 수정 후 다시 돌리지 않았으며 Linux host 테스트가 PR 상태를 게시하거나 대화를 깨우는 기능은 추가하지 않았다. [보완 검증과 실행 한계](verification/qa02-quota-free-followup-20261206/summary.json). 수동 self-review이며 독립 리뷰는 없다.

## CORE-02 사용자 데이터 컴포넌트 통합 · 2026년 12월 5일

`build/workspaces/game-ui/internal/studio`의 정의 모델부터 프로젝트 decode/validate/portable, revision-bound desktop setter, JavaScript `authoringCatalog`/format path, AI patch schema, prefab deep copy, savegame content fingerprint까지 사용 경로를 검토했다. Mac project-level type editor와 entity-level value editor, Windows dialog도 host packet과 revision 응답을 대조했다. 타입 정의는 새 권한을 주지 않고 record data만 저장한다. registry 변경은 복제한 프로젝트에서 모든 레벨·prefab의 참조를 다시 검증한 뒤 commit하며, 값 JSON은 원문으로 전달해 중복 키를 host가 거절한다.

전체 Go 회귀에서 파일 봉투 버전 14·15를 내부 프로젝트로 다시 읽을 수 있는 nested-envelope 허점이 드러났다. core project 형식 허용 목록을 1–13 및 17로 좁히고, release/save/runtime envelope·authoring context·content fingerprint의 내부 본문 검사에도 14–16 거부 함수를 연결했다. 회귀 뒤 봉투 엄격성 테스트를 다시 실행해 통과했다. **최신 통합 검증 요약**은 [CORE-02 evidence](verification/core02-user-component-project17-integration-linux-20261205/summary.json)에 기록한다. 코드 self-review이며 독립 리뷰는 아니다.

## CORE-02 legacy actor capability 교차 계약 · 2026년 12월 5일

기존 Go `objectActorType`과 JS `VibeComponents.capabilities/canTween`의 구현을 비교했다. 기존 표적 검사를 9개 actor 종류 × body 3상태 × collider 3상태 × controller 2상태의 162개 matrix로 확장해 capability 목록과 tween 적격성을 비교하며 일반/race 모두 통과했다. 일부 조합은 helper의 의미 계약만 테스트하며 유효 프로젝트라고 주장하지 않는다. [검증 범위](verification/core02-component-default-runtime-linux-20261205/summary.json). 테스트 전용 변경이며 수동 self-review, 독립 리뷰 없음.

## CORE-02 카탈로그 기본값·런타임 계약 테스트 · 2026년 12월 5일

새 검사는 UI/AI에 게시되는 Go `componentCatalog`의 네 내장 component descriptor에서 기본값을 추출해 실제 `VibeComponents.components` JavaScript validator로 보낸다. 렌더러가 거절하지 않는 것뿐 아니라 JSON 정규화 결과가 입력 기본값과 같은지도 비교한다. 네 유형 모두 Linux 일반/race에서 통과했으며 기존 58-property Go/JS parity도 일반 실행에서 통과했다. [검증 근거와 한계](verification/core02-component-default-runtime-linux-20261205/summary.json). 테스트 전용 변경이며 수동 self-review, 독립 리뷰 없음. 사용자 정의 컴포넌트와 네이티브 폼·AI 제공자 동작을 검증하지 않는다.

## PROJECT-04 player scope 복구·삭제 회귀 · 2026년 12월 5일

복구/삭제 표적 회귀를 editor controller와 `app.game`이 설정된 player handler 양쪽에서 실행하도록 확장했다. Player는 실행 중 변경을 거절하고, 중지 후 ScopePlayer에만 적용한다. 각 scope에서 이전 container revision 복구, 새 index revision receipt, tombstone, 오래된 revision 충돌을 확인하며 반대 scope는 계속 비어 있다. 일반/race 둘 다 통과했다. [검증 근거와 overlay 공간 우회](verification/savegame-player-slot-recovery-linux-20261205/summary.json). 변경은 테스트 코드만이며 수동 self-review다. 독립 리뷰와 실제 Mac/Windows GUI/GPU 인수는 없다.

## PROJECT-04 editor/player 프로세스 재시작 회귀 · 2026년 12월 5일

테스트 전용 child process가 editor 또는 player scope를 명시적으로 선택해 임시 사용자 설정 저장소의 revision-bound slot을 읽도록 점검했다. Player 사례는 packaged-player 초기화와 `handleGame` 명령 경로를 사용하고, editor 사례는 editor controller 경로를 유지한다. 부모는 host를 종료한 뒤 새 Go test OS process를 실행하며, 자식은 저장된 level/generation, 변경된 logical session, restore ACK 대기 상태와 일치하는 request ID·visit epoch·resource revision을 확인한다. 표적 테스트의 editor/player 두 사례가 7.45초에 통과했다. [검증 근거와 제한](verification/savegame-player-process-restart-linux-20261205/summary.json). 수동 self-review이며 독립 리뷰가 아니다. 이는 packaged 실행 파일, 실제 native present/GPU 또는 macOS/Windows 앱 인수가 아니다.

## F5 네이티브 슬롯 공유 모델 · 2026년 12월 4일

새 `savegame_slots_model.hpp`는 고정 네 슬롯과 metadata, slot status, lowercase SHA-256 index/container revision, bounded warnings/problems를 검증한다. 명령은 최신 snapshot과 game ID를 기준으로 만들고, save/load/recover/delete 가능 상태를 play state와 slot state로 제한하며 자동 슬롯은 저장·복구·삭제 대상에서 제외한다. save/recover/delete receipt는 요청·slot·새 index revision이 같은 packet의 refreshed snapshot과 일치해야 완료 처리하며, load는 요청한 revision과 `playing:true`가 함께 확인되어야 성공 처리한다. 잘못된 matching snapshot은 pending 상태를 정리해 창이 영구 대기하지 않게 한다. 이 모델 검사는 27개다. [후속 UI 검증](verification/savegame-native-slot-ui-20261204/summary.json). 작성자 검토이며 독립 리뷰가 아니다.

## F5 Mac/Windows 슬롯 메뉴·폼 연결 · 2026년 12월 4일

macOS Studio 메뉴와 state/notice/connectionError routing에 modeless slot window를 추가했다. Windows에는 플레이 중 열 수 있는 별도 owned dialog와 네 slot list를 추가했다. 양쪽은 기존 editor-scope host contract만 사용한다. 목록 snapshot을 요청한 뒤 현재/이전 metadata·slot 문제·저장소 경고를 보여주고, 플레이 중 manual slot save와 중지 중 load/recover/delete를 활성화한다. `auto`는 load-only이며 이름·조작은 비활성이다. 버튼은 model의 request ID/index revision 비교를 통과해야 하며 진행 중에는 중복 동작과 창 닫기를 막는다. 요청 실패·취소 뒤에는 기존 snapshot을 stale 처리하고 새 조회 전까지 변경 버튼을 비활성화한다. 초기 슬롯 이름은 `진행 저장`으로 제공한다. state 갱신이 사용자 이름 입력을 덮어쓰지 않도록 선택별 입력을 유지한다. 두 builder의 source list, 메뉴와 packet route 정적 검사가 통과했고 shared-model 27개, native QA plan 20개가 통과했다. [검증·미검증 항목](verification/savegame-native-slot-ui-20261204/summary.json). Xcode/macOS SDK와 Windows cross compiler가 없어 native compile/GUI 수용성은 검사하지 못했다. 작성자 self-review이며 독립 reviewer 검토가 아니다.

## F5 슬롯 불러오기 결과 상관관계 · 2026년 12월 4일

`savegameSlotLoad`의 request ID와 index revision은 disk load에서 restore candidate와 active host session까지 보존한다. 일반 `playing` state, `Host.StartLifecycle` 호출, stream attach만으로 로드 성공을 표시하지 않는다. child가 restore candidate를 적용하고 host validator가 첫 frame을 수락한 뒤에만 `savegameSlotReceipt`에 `loaded:true`를 발행한다. 그 전에 child 시작·frame 검증이 실패하면 같은 요청 ID의 final `notice`를 낸다. 저장 작업/복원 준비 오류와 사용자 중지는 동일 request ID의 `notice`로 끝나며, 취소된 generation의 늦은 worker 결과는 기존 무효화 경계에서 버린다. runtime mesh/ACK timeout·오류는 receipt 성공 전에 중지되고 correlated failure를 낸다. controller fresh-host 왕복·child 시작 실패 상관 테스트가 통과했고, 후속 UI 경로 테스트는 ACK에서 pending을 유지한 뒤 첫 frame의 state packet에 일치 receipt를 담고 malformed frame에서는 같은 요청의 최종 실패를 보내는 것을 확인한다. [첫 frame 경계·검증 로그](verification/savegame-load-first-frame-20261204/summary.json), [이전 receipt 회귀](verification/savegame-load-receipt-20261204/summary.json). 그 receipt를 소비하는 Mac/Windows 편집기 UI 소스는 이후 별도 단계에서 연결했다. 전체 회귀와 실제 Mac/Windows 컴파일은 미검증이며 독립 리뷰가 아니다.

## F5 host 검증과 native 수용 ACK · 2026년 12월 4일

`finishRuntimeUI`가 host 첫 frame에서 바로 `loaded:true`를 내보내던 경계를 수정했다. Go는 복원 중인 첫 host frame의 바깥 desktop packet에만 요청 ID를 붙이고, epoch·resource revision을 함께 저장한다. Mac은 UI frame의 `runtimeUIPresented`, Windows는 `runtimeUIDisplayed` callback에서 요청·epoch·revision을 포함한 `runtimeFrameAccepted`를 보낸다. UI가 없는 frame은 양쪽 모두 runtime catalog/frame 원자 commit이 끝난 뒤 응답한다. Go는 active restore run/token과 세 필드가 일치하는 응답만 성공 처리하고 stale ACK를 무시한다. 복원 후보는 첫 fresh host에서만 소비하므로 ACK 전에 portal을 지나도 후속 host에 후보를 재적용하지 않는다. 표적 UI/controller/process-restart 테스트 4개가 통과했고 [로그·범위](verification/savegame-load-native-ack-20261204/summary.json)에 보존했다. Linux Go 실행만 확인했으며 macOS/Windows native compile·GUI/GPU 인수는 대기 중이다. UI는 실제 표시 callback 뒤 ACK를 보내지만, 비UI ACK는 원자 frame commit 시점이라 물리 display/present 성공까지 보장하지 않는다. 독립 리뷰가 아니다.

## F4 저장 슬롯 프로세스 간 재개 테스트 · 2026년 12월 4일

표적 테스트는 editor controller가 실제 OS 사용자 설정 경로에 저장한 slot을 revision-bound로 별도 Go test OS 프로세스에서 읽고, fresh controller와 engine host에서 첫 검증 frame까지 복원할 수 있는지 확인한다. child 테스트는 명시적 test-only 환경 flag로만 실행하며 게임 ID·slot·revision은 부모가 전달한다. 원본과 다른 논리 session, 저장 레벨과 generation을 비교한다. [검증 로그·범위](verification/savegame-process-restart-20261204/summary.json). 이 검사는 packaged Studio를 종료하고 다시 실행하는 GUI 인수나 Mac/Windows 사용자 경로 검사가 아니며, 독립 리뷰도 아니다.

## 세이브 설정 공용 draft model · 2026년 12월 4일

`project_save_model.hpp`는 호스트가 보낸 `projectSave` 상태를 schema·UUIDv4·지원 계약에 맞게 검증하고, 변경은 `projectSaveSet` 또는 설정을 보존하는 `projectSaveFork` 요청으로만 전달한다. `projectSaveSet`은 bounded `migrationsJSON` 원문도 전달하며 Go host가 plan 전체의 strict schema와 연속 dataVersion 경로를 검증한다. 모델은 JSON 형식/steps 배열과 1 MiB 상한, dirty/stale/error 상태를 확인하고 기본 연속 경로 초안을 만든다. pending 동안 저장을 막고, 기준 revision 변경·연결 종료·플레이 상태를 처리하며, 상관된 영수증의 저장값이 요청과 일치할 때만 draft를 갱신한다. Windows dialog와 macOS draft/editor는 같은 요청을 메뉴에서 호스트로 보내고 state/notice/connectionError에 연결한다. 설정 화면은 저장 설정만 편집하며 플레이·내보내기 가능 여부는 바꾸지 않는다. shared model 55개와 Go editor-pipe normal/race 및 vet은 Linux에서 통과했다. 플랫폼 native 폼은 아직 빌드·GUI 인수 전이다.

리뷰에서 dirty 설정 draft를 유지한 채 분기하면 host가 이전 저장 설정으로 새 ID를 발급해 사용자의 변경이 사라질 수 있음을 발견했다. `beginFork`에 dirty gate를 넣고 두 폼의 분기 버튼도 비활성화했다. Windows의 공용 button styling은 `BS_AUTOCHECKBOX` 종류를 owner-draw로 바꾸므로 세이브 checkbox에는 적용하지 않게 했다. 공용 모델 45개 검사는 통과했고 Linux QA의 Python suite에 등록했다. 빌드 스크립트의 소스 연결과 host packet correlation을 확인했다. [검증 로그와 한계](verification/savegame-native-settings-20261204/summary.json). Xcode·Windows 교차 컴파일러가 없어 실제 앱 컴파일과 폼 인수는 미검증이다. 이는 작성자 코드 리뷰이며 독립 리뷰가 아니다.

## F4 편집기 슬롯 복구·삭제 IPC · 2026년 12월 4일

`savegameSlotRecover`와 `savegameSlotDelete`는 명령마다 다른 strict packet schema를 사용한다. 고정 slot 이름과 lowercase SHA-256 index/container revision 형식을 확인한 뒤 editor scope에서만 `Store.Recover`/`Store.Delete`를 호출한다. 두 동작은 표시된 index revision을 compare-and-swap 조건으로 사용하며 복구는 표시된 이전 컨테이너 revision도 일치해야 한다. store의 커밋 결과가 성공한 뒤에만 `committed` receipt를 보내고, post-commit inspect/flush/cleanup/close 경고는 성공을 실패로 오인하지 않도록 receipt와 상태 snapshot에 함께 전달한다. stale revision은 재조회 안내로 거절한다. 테스트는 임시 OS 사용자 설정 경로의 실제 desktop pipe에서 두 세대 저장→표시 revision 복구→tombstone 삭제를 확인하고, direct command test에서 stale 삭제 거절도 확인했다. targeted studio 회귀와 `go vet ./internal/studio`가 통과했다. 이 명령들은 checkpoint 저장/불러오기와 네이티브 UI를 연결하지 않으며 플레이 허용을 바꾸지 않는다. 이는 작성자 검토이며 독립 검토가 아니다. [검사 로그](verification/savegame-world-ipc-20261204/studio-slot-recovery-delete.log), [vet 로그](verification/savegame-world-ipc-20261204/go-vet-slot-recovery-delete.log).

## F4 편집기 slot summary 조회 · 2026년 12월 4일

편집기 pipe의 strict `savegameSlots` 요청은 유효한 request ID를 요구하고, 기본 editor store의 네 고정 slot을 순서대로 `Inspect`한다. 응답에는 slot ID·status·index revision·current/previous container revision·metadata·문제 요약만 넣으며 checkpoint bytes나 경로는 노출하지 않는다. 열린 store는 defer로 닫고 error가 난 조회를 부분 응답으로 보내지 않는다. `state` 응답에 일회성 snapshot을 덧붙여 기존 native packet 종류를 유지한다. target test는 빈/유효 슬롯과 현재/이전 revision, editor/player 분리, disabled identity 거절, strict packet·request correlation, 실제 desktop pipe 반환을 확인했다. targeted studio tests와 `go vet ./internal/studio`가 통과했다. 이는 작성자 검토이며 독립 검토가 아니다. [test 로그](verification/savegame-world-ipc-20261204/studio-slot-inspection.log), [vet 로그](verification/savegame-world-ipc-20261204/go-vet-slot-inspection.log).

## F4 기본 세이브 저장소 경로 · 2026년 12월 4일

`savegame.DefaultRoot`는 `os.UserConfigDir`의 절대·정규 경로 아래 `Vibereal/Savegames/v1`만 계산한다. `OpenDefault`는 context·ID·scope를 파일 생성 전에 확인하고 config base와 세 하위 디렉터리를 검사하며, `Store.Open`에 기존 symlink/reparse·handle·game ID/scope 경계 검사를 이어 맡긴다. 편집기와 플레이어는 기존 별도 scope 경로를 유지한다. 검증한 환경은 Linux이며 실제 macOS Application Support·Windows AppData ACL은 인수하지 않았다. 전체 savegame 테스트, targeted studio 테스트와 두 패키지 vet가 통과했다. 이는 작성자 검토이고 독립 검토가 아니다. [검증 요약](verification/savegame-world-ipc-20261204/summary.json).

## F4 슬롯 저장소 원자 커밋·복구 검토 · 2026년 12월 4일

저장소의 파일 잠금 아래 CAS, content-addressed generation, current/prior index, rename 뒤의 visibility 경계를 다시 검토했다. current index rename 전 실패는 재시도 가능한 오류로 남고, rename 뒤 취소·flush·검증 재읽기·정리 오류는 이미 커밋된 변경을 실패로 오인하지 않도록 경고와 `Committed` 상태로 반환한다. 정리는 양 index가 참조하는 generation을 보존하며 손상 orphan·entry 수 한도와 damaged-index 증거를 유지한다. Linux의 전체 `internal/savegame` 24개 테스트와 `go vet ./internal/savegame`가 통과했고 추가 결함은 발견하지 않았다. macOS/Windows 파일시스템·ACL 인수와 독립 리뷰는 별도다. [리뷰·검증 요약](verification/savegame-store-review-20261204/summary.json).

## F4 저장 문서 사전 admission 기반 · 2026년 12월 4일

`prepareSavegameRestoreCandidateInputFromDocument`는 저장 `Document`의 메타데이터와 현재 원본을 대조한 뒤, 16MiB bundle framing과 4MiB identity codec tree를 제한 안에서 읽는다. duplicate/unknown fields, malformed string/tag, 비표준 길이 framing, 중복·잘못된 level ID를 거절하고 ordered level IDs와 checkpoint identity content hash만 반환한다. identity hash와 metadata content hash, 첫 active level과 metadata level을 대조한 뒤 동일한 raw project에서 basis를 컴파일한다. checkpoint의 다른 section은 디코드·실행하지 않는다. 실제 Goja가 만든 checkpoint, 잘못된 framing/encoding, 다른 content hash, 중복 level에 대한 targeted 테스트가 통과했다. 전체 simulation/physics/behavior/UI 의미 검증은 fresh child validator에 남는다. restore/save slot loader는 아직 이 helper를 호출하지 않는다. 현재 연결한 editor slot 기능은 read-only summary와 표시 revision 기반 복구/삭제 관리 명령뿐이다. 파일15/UI13 실행 제한을 유지한다. 이는 작성자 검토이며 독립 검토가 아니다. [검증 로그](verification/savegame-world-ipc-20261204/studio-checkpoint-order-admission.log).

## F3 child restore start 준비 · 2026년 12월 4일

protocol v9의 optional `restoreCandidate`는 64 MiB로 제한하고, 기존 start 본문/세계/UI 예산에서 별도로 뺀 뒤 각각 검사한다. candidate는 checkpoint header, host checkpoint basis, target session, ordered identity/declaration levels, active catalog hash와 portal catalog를 검증한다. `Host.StartLifecycle`는 canonical wire 후 소유 사본을 보관해 caller의 입력 재사용이 child 시작에 영향을 주지 않는다. raw candidate가 추가되어도 일반 start의 16 MiB 예산을 빌리지 않는 회귀를 추가했다.

child의 UI·비UI 시작 경로는 기존 fresh start와 별도로 `VibeWorldCheckpoint.prepare/consumeCandidate`를 먼저 실행한다. authored source에서는 `visit`, `gameState`, `arrivalGateId`를 제외해 초기 보상·도착 처리를 재생하지 않는다. UI 후보는 새 visit epoch/resource revision/viewport로 준비하고, frame validator는 검증된 restore start의 첫 frame에서 저장된 phase를 받은 뒤 기존 phase 검사를 계속한다. 새 child 입력 jump/interact 누계에는 복원된 이전 baseline을 더해 새 session의 0부터 시작하는 입력이 역행으로 거절되거나 첫 새 입력이 손실되지 않게 했다.

실제 non-UI host/child IPC checkpoint와 실제 compiled UI checkpoint를 production candidate helper로 준비해 fresh `enginechild.Run`에 넣고 첫 restored frame을 확인했다. 추가로 같은 UI·비UI 후보를 `Host.StartLifecycle`에 넘겨 감독되는 별도 Go 테스트 프로세스에서 복원하고, 첫 프레임이 host stream으로 전달되는 것을 확인했다. `go test ./internal/enginewire ./internal/enginechild ./internal/enginehost -count=1`, targeted studio restore 테스트와 네 패키지 vet가 통과했다. [검증 요약과 로그](verification/savegame-world-ipc-20261204/summary.json). 이는 작성자의 경계 검토이며 독립 검토가 아니다. desktop controller는 아직 candidate helper를 호출하지 않는다. persistent slot/disk, live renderer/UI 자원의 원자 교체, 앱 종료·재시작은 남으며 파일15/UI13 제한을 유지한다.

## F3 호스트 복원 후보 입력 준비 · 2026년 12월 4일

`prepareSavegameRestoreCandidateInput`의 진입 경로를 raw project → strict project/content 검증·컴파일 → ordered active/visited identity·선언 basis → 새 runtime session/config → 전체 resolved level의 portal/gate catalog 순서로 따라갔다. 프로젝트 32 MiB, IPC checkpoint 16 MiB, 직렬화한 전체 후보 입력 64 MiB와 1~256개 레벨 한도를 적용하며 active runtime catalog가 첫 basis catalog와 같은지 확인한다. checkpoint는 private magic과 크기까지만 이 host helper가 확인하고 section·checkpoint 의미 검증은 fresh runtime 소비자 책임으로 남긴다.

실제 non-UI IPC checkpoint 검사는 이 helper로 host 입력을 준비한 뒤 fresh Goja 하네스와 fresh enginechild start 양쪽에서 phase·generation을 확인한다. 대상 test와 vet가 통과했다. 첫 test 실패는 test가 flat runtime config에 불필요한 wrapper를 기대한 fixture assertion 오류였고 production code는 바꾸지 않았다. 실패 메모와 재실행 성공 로그는 [검증 자료](verification/savegame-world-ipc-20261204/summary.json)에 남겼다. 이는 작성자의 경계 검토다. 제품 desktop controller가 helper/StartLifecycle 옵션을 호출하는 경로, slot, native 자원 교체는 없다.

## 활성 세계 capture IPC(F3) · 대상 코드 경계 확인 · 2026년 12월 4일

`enginewire` v8의 strict `ready` capability와 purpose별 packet union, `CheckpointBasis`의 lifecycle program 결합, capture/world packet 상한을 확인했다. Host는 source document와 컴파일된 active level에서 basis를 계산하며 전용 child VM은 input FIFO barrier에서 기존 실행 세계를 읽는다. 이전 방문 sidecar는 일반 표시 frame에서 분리되고 host에 보관된 완전한 history/catalog/registry가 있어야 요청에 포함된다. UI와 non-UI의 실제 capture 요청도 active world를 소유한 VM에 연결된다.

당시 전체 `internal/enginewire`, `internal/enginechild`, `internal/enginehost` 테스트 및 UI/non-UI studio host 통합 테스트가 통과했다. 실제 비UI IPC bundle은 같은 원본에서 fresh Goja CPU 후보로 준비해 phase와 generation을 확인했다. 이 기록은 동일 구현자의 코드 경계 검토와 대상 검사이며 별도 reviewer 승인으로 표시하지 않는다. 이후 enginechild restore-start 소비는 위의 최신 기록을 따른다. 제품 desktop controller 연결, persistence·slot admission, live native world/UI 교체는 후속이다. [검증 요약·로그](verification/savegame-world-ipc-20261204/summary.json).

추가된 `compileSavegameWorldBasisInputs`는 프로젝트를 한 번 파싱·prefab resolve한 뒤 요청된 레벨을 주어진 순서대로 컴파일한다. 중복·잘못된/없는 ID·서로 다른 원본 지문·identity/선언 catalog 불일치와 전체 32 MiB basis 한도를 검사한다. 관련 basis/runtime 회귀와 studio 및 네 패키지 `go vet` 검사가 통과했고, UI/비UI 실제 host·child IPC 통합도 compiler 변경 뒤 재검사했다. 비UI IPC→fresh Goja 후보 검증은 active/visited basis를 이 helper에서 직접 받도록 바꿔 통과했다. 각 레벨 결과는 기존 단일 레벨 컴파일과 일치한다. Go 전체 회귀나 제품 IPC restore 경로 연결을 주장하지 않는다.

## F2 전체 방문 후보의 루트 적용 · 2026년 12월 4일

F2 초안의 정적 독립 검토는 [compiler_parity source review](../../vibereal-savegame-world-20261203/code-review.json)에서 `SOURCE_REVIEW_COMPLETE_NO_OPEN_FINDINGS_EXECUTION_PENDING`으로 끝났다. 루트 적용 후 실제 compiler→Goja→checkpoint ASCII/Go JSON→fresh Goja 경로를 확인했다. 핵심 대상 검사는 source/control/target Physics의 미래 상태, 부분 fixed-step 누적, jump 입력 edge, contact/sleep/body order, affine reshape 뒤 contact, inertia basis, 타이머와 물리 clamp, UI pause/resume/title 및 공유 byte 예산 rollback을 포함한다. 독립 source review가 대상 테스트나 native handoff 검증까지 했다고 확대하지 않는다.

첫 선택 Node 실행에서 기존 shape-cooking 실패 주입 검사가 새 `cpGeometry` 검사에서 먼저 막혔다. 테스트가 `C.ConvexPolyhedron` 함수를 잠시 바꾸므로 기존 도형에 대한 `instanceof`가 실패하는 원인이었다. 도형 생성자의 identity 대신 pinned Cannon `C.Shape.types` 값으로 geometry 종류를 고정해 같은 검사에 도형 조리 오류가 도달하도록 바꿨다. 변경 후 기존 physics-lifecycle16개와 선택 Node101개를 통과했다. 실제 F2 Goja 3개도 통과했다. 실패와 성공 로그는 [검증 요약](verification/savegame-world-20261204/summary.json)에 연결한다.

후속 실제 Goja UI 검증에서는 Simulation 후보가 성공한 뒤 UI viewport 검사에서 실패하도록 주입했다. 실패 반환 시 공유 byte budget이 이전 예약량으로 돌아가고, 실패 중 생성한 Physics World의 body 목록이 비어 있는지 검사한다. 모달 HUD 입력을 실제 compiled UI와 새 Goja에서 전후로 넣어 게임 시간은 흐르되 플레이어 이동은 막히는지 확인한다. 같은 authored project에서 컴파일한 방문 레벨 b의 registry/generation history를 active level a와 함께 projection에 넣고 target VM이 두 identity 레벨을 준비하는 경계도 확인한다. 이 추가 검증은 native OS focus/pointer-capture나 표시 자원 교체 인수를 대신하지 않는다.

변경 범위는 사적 CPU 후보 준비 API이며 host IPC·슬롯 쓰기·실행 중 native world/display swap을 구현하거나 인수하지 않는다. 로컬 대상 검증만 실행했으며 전체 회귀, Mac/Windows 대상 CPU/패키징, 실제 GUI/GPU, 원격 CI는 남아 있다. 전체103개 작업과 PROJECT-04 완료 기준은 그대로 유지한다.

## 행동 체크포인트와 새 인터프리터 준비 · 2026년 12월 3일

대기 중인 행동의 값·호출 frame·caller alias·이벤트·타이머·보간·작업을 캡처하고, 손실 없는 ASCII 자료를 거쳐 새 실제 인터프리터의 비공개 후보에 준비하는 F1 경로를 검토했다. 실행 본문은 저장 자료에서 읽지 않고 별도로 준비한 원본의 위치에 다시 연결한다. 준비 중 start 행동·tick·효과 적용을 실행하지 않으며, 준비 후 실제 후속 실행을 중단 없는 대조 실행과 비교한다. 이는 행동 구성요소의 복원이며 전체 세계의 교체나 슬롯 이어 하기 완료가 아니다.

독립 검토자는 기록된 세 소스 `behavior.js`(`243e18034977`), `checkpoint_identity.js`(`d997ffbc910d`), `checkpoint_codec.js`(`0848a02d5027`)를 수정 후 승인했다. 이후 behavior의 후행 공백1개만 제거한 실제 제품 해시는 `46847715d700`이며 의미 변경은 없다. 살아 있는 모든 program 문맥의 누락 거절, 취소된 작업이 가리키는 삭제 문맥의 출처 보존, queue의 정규 주소와 rule 내부 이벤트 별칭, 원본 task 이름, transforms 객체 형식, 외부 getter를 읽기 전 identity·선언 브랜드 검사를 보강했다. 함수의 지역 값과 typed actor 참조를 원본 선언에 맞춰 복원하고, 준비 마지막 단계가 실패해도 공유 byte 예산을 원복한다. `sourceSession`은 열거되지 않는 읽기 전용 자체 data 속성으로 추가해 기존 네 필드의 열거·JSON·spread 계약을 유지한다. ASCII 코덱은 `-0`과 짝이 없는 UTF-16 코드 단위를 보존하며, 행동4MiB·공유16MiB 및 구조 한도를 검사한다. 소스 지문 대조는 원본 인증이 아니다.

전체 Node495개(신규11개 포함)와 enginechild/studio 대상 일반·race·gameplayer 각각140개(각 실패·건너뜀0), 두 패키지 vet를 통과했다. 실제 Go 컴파일과 Go JSON 왕복을 거치는 새 Goja 하위3개·부모1개는 각140개에 포함된다. Python packaging16·release16·nativeQA20개도 통과했다. 최초 Node fixture의 준비 전역·타이머·sensor 조건 오류와 Goja UI의 적용 level 오류를 수정한 뒤 동일 제품 의미로 재검사했으며 원입력과 실패 로그를 보존한다. [검증 요약](verification/savegame-behavior-20261203/summary.json)과 [근거 아카이브](verification/savegame-behavior-20261203/targeted-evidence.tar.gz)에서 소스·로그·독립 검토의 대응을 확인한다. nativeQA의20개는 명령 계획·모의 실행 검사다. 새 실제 Mac·Windows 명령과 전체 원격 CI, 배포 패키지 대응 및 GUI/GPU 인수는 별도 대기이며 이 대상 통과로 완료 처리하지 않는다.

F2의 물리·Simulation·UI 비공개 전체 후보 준비, F3의 전체 checkpoint 요청/응답 IPC, F4의 슬롯·자원/표시의 원자적 교체, F5의 Mac·Windows 종료 후 재개·내보내기 인수는 남아 있다. 파일15/UI13 제한·공식 배포 상태와 PROJECT-04 완료 기준을 유지한다. 전체103개 작업은82대기·18진행·3구현 후 검증이며 전체 목표는 ACTIVE다.

## 방문 간 생성 이력과 실제 포털 왕복 · 2026년 12월 3일

실제 portal→host→child→sidecar→복원 start 경로, JS/Go partial history 의미, raw/base 독립 예산, 전용 결과 channel·FIFO·재시도·단일 확정과 Healthy fatal 보호를 교차 검토했다. 리뷰에서 raw lifecycle 예산을 canonicalization 전에 검사하도록 보강하고, 잠금 획득 뒤 cancel을 다시 확인했다. desktop_visit_history.go의 portalVisitBoundary·restoreVisitHistory 생산 코드 DTO를 exported ActorRegistrySnapshot 타입으로 첫 Go 실행 전에 수정했다. 최초 JS 검사의 실패는 fixture만 수정했으며 당시 입력·실패 로그와 동일 제품 바이트를 보존했다. 초기 runtime race에서는 복귀 세계의 테스트 대기 예산이 부족했다(통과629·실패1, DATA RACE 없음). 단독 v1/v2는 frame10초 안에 simulation0.3초에 못 미쳤고, v3는 frame30초로 nextGeneration4에 도달한 뒤 capture 결과5초 기한에 실패했다. 이 복귀 단계의 frame/result만 각각30초로 고쳐 v4 및 최종 회귀를 확인했다. 일반 helper의 frame10초/result5초와 제품 portal2초 제한·게임 의미 검사는 유지하며 모든 실패 입력·로그를 보존한다. studio race의 최초 실패44/1은 10초 이동 기록창을 총 전환 횟수로 읽은 테스트 기대 오류였다. 느린 준비 중 첫 기록이 정상 만료되므로 해당 fixture의 rapid==2로 정확한 두 전환을 확인하고, 기록창은1~2개로 검사하도록 수정했다. 제품 전환 예산은 바꾸지 않았다. 이어 도달한 활성 물리 세계의 최종 capture만 동일한 테스트 경계 대기30초로 분리했으며 기본 UI5초·제품portal2초는 유지했다.

runtime 세 패키지 전체 일반·race·gameplayer 각각630개, studio 관련 일반·race·gameplayer 각각45개(각 실패·건너뜀0), 네 패키지 vet와 전체 Node484개와 실제 UI/비 UI 왕복을 통과했다. [원입력·실패/성공 로그·리뷰](verification/savegame-visit-history-20261203/summary.json)와 [보존 아카이브](verification/savegame-visit-history-20261203/targeted-evidence.tar.gz).

Mac·Windows CI driver에 네 패키지의 실제 Capture/VisitHistory CPU 검사를 연결했다. 로컬 Python17개는 외부 process를 모의한 command/env·실패 보존·결과 기록 검사이며, 새 소스의 실제 Mac·Windows 실행은 원격 CI 대기다.

PR7 `a3af0eea2300f35461478b41e859e215b97c5312`의 [전체 CI](verification/savegame-bindings-20261203/final-run.json)와 [독립 아카이브 검토](verification/savegame-bindings-20261203/archive-independent-review.json)는 PASS다. PR8 `2d5d4b185a423e5606b7a074680cec906fa8bed7`의 [전체 CI](verification/savegame-values-20261203/final-run.json)와 [독립 아카이브 검토](verification/savegame-values-20261203/archive-independent-review.json)는 PASS다. PR9 `607eb9fc6dd913267ddbfb92c3e7b9a39ad6efb9`의 [전체 CI](verification/savegame-basis-20261203/final-run.json)와 [독립 아카이브 검토](verification/savegame-basis-20261203/archive-independent-review.json)는 PASS다. 해당 소스의 Linux 전체·Mac 패키징/CPU·Windows x64 CPU 근거이며 Windows ARM64는 컴파일/정적 범위다. 이를 새 방문 이력 변경의 전체 원격 CI나 GUI/GPU·앱 재개 인수로 확대하지 않는다.

PR #1~#9는 검증한 head를 보존하는 merge commit으로 main에 순서대로 통합했다. 최종 main `f55130aae32ff6c8e25ddffbadd2c93edb733d31`의 전체 파일 tree가 CI를 통과한 PR9 `607eb9fc6dd913267ddbfb92c3e7b9a39ad6efb9`와 같다. [병합·독립 확인](verification/pr-merge-20261203/summary.json)에 기록하며, 이는 소스 통합이고 공식 제품 출시는 아니다.

전체 상태·continuation·물리·UI checkpoint, 새 VM·자원 준비와 원자적 교체, 슬롯·앱 종료 후 재개·배포 연결은 남아 있다. 파일15/UI13 제한·포함 실행 파일·공식 배포와 GUI/GPU 인수는 유지하며 전체 목표는 ACTIVE다.

## 실제 컴파일에서 identity·선언 입력 준비 · 2026년 12월 3일

새 host 내부 API의 한 번짜리 원본 준비와 content/catalog 결부, 실제 seed prefix ID·전체 Object 동등성, controller·root-first program/forward parent 순서, static placement·override·제거 결과를 독립 검토했다. 작성용 action union으로 lowered body를 다시 해석하지 않고 작은 compiled read view를 사용한다. implicit 신호는 실제 behavior의 rules/functions 범위를 따르며 shared/UI는 합치지 않는다. parent pointer·options 사본, 필수 빈 배열, JS 공백/Unicode 차이와 compact UTF-8 byte 예산을 확인했다. 추가 제품 결함은 발견하지 않았다.

앞선 일반 검사 두 차례에서 새 unit fixture의 components 누락·공용 함수 emit, 같은 레벨 포탈·UI 공개 신호 조건 위반이 각각 하위/부모 실패5개를 만들었다. 두 실패의 원입력과 로그를 보존하고 fixture만 정정한 뒤 같은 명령이 통과했다. producer bytes는 같으며 실제 컴파일 Goja 검사는 첫 실행부터 통과했다. [대상 일반·race·gameplayer 각86개·studio vet·실제 두 레벨 Goja와 독립 검토](verification/savegame-basis-20261203/summary.json)를 보존한다. Node 로컬 재실행은 없고471개 결과는 이전 PR8 근거다. 현재 변경의 전체 원격 CI·GUI/GPU·VM/슬롯 인수는 별도다.

이전 PR6 `787f4f5`의 [전체 CI와 독립 아카이브 검증](verification/savegame-captured-20261203/final-run.json)도 정확한 소스·패키지 범위로 마감했다. 이후 변경이나 전체 저장/재개 완료로 확대하지 않는다.

## 선언에 따른 변수 값과 actor 참조 검증 · 2026년 12월 3일

별도 검토자가 기존 브랜드·프로그램 소유자 검사의 private helper 공유와 이전 API 유지, 신뢰된 canonical key에서의 정확한 변수 목록, generation0 seed와 program node ordinal의 생존 대조, 타입·선택지·actor 참조 정책과 동결 사본을 검토했다. scalar는 기존 런타임의 빈/공백·160 code point·숫자 범위·unpaired code unit 의미를 유지하며 일반 문자열은 치환하지 않는다. 추가 제품 결함은 발견하지 않았다. 최초 실제 Goja fixture의 seed/prototype 이름 불일치는 제품의 기존 출처 검사가 정상 거절한 것으로 구분하고, fixture 정정 후 같은 검사가 통과한 근거를 보존했다. [전체 Node471·Goja 각4·vet·원입력과 독립 검토](verification/savegame-values-20261203/summary.json).

이전 생성 이력 `d49acb5`의 [전체 CI와 독립 아카이브 검증](verification/savegame-witness-20261203/final-run.json)도 마감했다. 해당 Linux/Mac/Windows CPU 결과는 현재 변경이나 GUI/GPU 인수로 확장하지 않는다.

## 삭제된 프로그램의 지속 주소 검증 · 2026년 12월 3일

작성자와 별도 검토자가 private WeakMap 브랜드와 정확한 basis 동일성, 기존 v1/v2 출력 유지, complete level/program 선언 집합, world/program 변수 범위·entity 소유권과 순서 있는 options, 명시/implicit 신호·별칭, 살아 있는 소비자와 삭제된 프로그램 소유자의 witness, strict JSON·Unicode·자원 예산과 `__proto__` 자체 키를 검토했다. 최초 실제 Goja 검사가 implicit 루프의 지역 변수 가림으로 인한 초기화 전 접근을 발견했고, 루프 이름을 바꾼 뒤 같은 검사에서 통과했다. 실패 입력과 원로그를 보존하며 [전체 Node455·Goja 각3·vet·독립 근거](verification/savegame-bindings-20261203/summary.json)에 기록한다. 전체 입력 네 종류의 원본 namespace와 누락 없는 AST 추출은 신뢰 호출자 전제이며 현재 helper가 이를 인증하지 않는다.

이전 `224a118`의 [전체 CI와 독립 아카이브 검토](verification/savegame-identity-20261203/final-run.json)도 마감했다. 이 결과는 해당 커밋의 Linux/Mac/Windows CPU 범위이며 현재 소스나 GUI/GPU 결과로 확장하지 않는다.

## raw identity와 완전한 생성 이력 연결 · 2026년 12월 3일

구현자와 다른 검토자가 v1의 정확한 형식/lookup 유지, tagged v2의 program/raw 그래프와 prototype·부모·seed 충돌·살아 있는 노드 대조, 복사 전 누적 자원 예산과 strict JSON 경계, session 일관성과 완전한 이력의 순서/끝 번호를 검토했다. 공백을 다음 생성의 원래 노드 수에 대한 seed 충돌로 증명하고, 큰 gap은 seed 수와 비교해 먼저 거절한다. 모든 추가 순서 검증은 소유한 동결 후보에서 수행한 뒤 반환하며 원래 자료를 다시 믿고 읽지 않는다. 추가 제품 결함은 발견하지 않았다. [전체 Node436·Goja 각2·vet와 입력/검토 근거](verification/savegame-captured-20261203/summary.json). private binding과 모든 typed 상태·원본 transport·전체 복원은 후속이다.

## 실제 생성 이력의 원자적 기록 · 2026년 12월 3일

Behavior 계획과 Simulation 이력은 서로 다른 작성자가 구현하고 상대 코드를 독립 검토했다. 검증된 program의 출처만 읽는 계획 권한·revision·소비, raw 노드의 실제 할당 순서/내부 부모, commit 전 후보 준비와 finalizer 뒤 게시, 삭제 보존·visit 미확인 과거·seed 번호 건너뜀·두 보관 한도와 기존 gameplay 유지, 내부 조회와 기존 통신 형식의 분리를 확인했다. 추가 제품 결함은 발견하지 않았다. 실제 실패 주입과 한도 직전 원복, 외부 부모가 raw 내부 부모로 기록되지 않는 경계, 실제 Goja 이력→identity 후보 연결을 검증했다. [검사와 입력·리뷰 근거](verification/savegame-witness-20261203/summary.json). 새 전체 원격 CI 및 전체 복원/GUI·GPU 인수는 별도다.

## 객체 세대·삭제 참조 후보 · 2026년 12월 3일

구현자와 별도 검토자가 불투명 기준 token과 소유 사본, 엄격한 JSON 자료와 복사 전 예산, 기존 VibeActors의 detached 검증, 생성 witness·program 노드·prototype·부모·seed ID 충돌, live/dead/foreign 참조 및 최대 세대 경계를 검토했다. 사용자 지정 Array prototype의 상속 getter/iterator가 검증 중 실행될 수 있는 문제를 재현하고 표준 Array prototype만 허용하도록 수정했다. 같은 실패 재현의 성공과 입력 해시·원본 소스·로그를 보존한다. 출력 projection의 session 길이 증가도 바이트 한도를 넘지 않게 재검사한다. [대상 검사·검토 근거](verification/savegame-identity-20261203/summary.json). 실제 생성 이력·모든 typed 상태와 private binding·VM/슬롯/배포 연결을 구현했다고 표시하지 않는다.

## 실행 출처·호출 위치 · 2026년 12월 3일

검증된 UI 버튼을 레벨·화면·요소와 실제 행동 본문에 한 번 연결하고, 실행 흐름의 시작 출처·함수 본문·호출 위치·분기 경로와 다음 위치를 분리해 보존했다. 대기·보간·이름 있는 작업과 동적 프로그램의 호출 문맥을 유지하며 기존 저장/통신 형식은 바꾸지 않는다. 독립 검토와 새 인수 검사에서 구조 비교의 trailing-hole 배열 길이 누락, 인스턴스 문맥의 내부 tuple 노출을 발견했다. 각각 실제 실패를 보존하고 길이 검사 및 typed actor reference 반환으로 수정했다. 출처 오류가 기존 대기 흐름을 취소하지 않는 경계, 실제 UI→Simulation→Behavior와 Goja VM, 함수 scope·신호 규칙·task fork·tween 위치를 검토했다. [검사·리뷰 근거](verification/savegame-execution-20261203/summary.json). 후속 `9611df3`의 [전체 CI](verification/savegame-execution-20261203/final-run.json)도 통과했으며 같은 소스의 원로그·패키지 대응을 독립 검증했다. 이후 소스의 CI와 GUI/GPU·지원 기기 인수는 별도다.

## 컴파일 출처 대응과 소유권 · 2026년 12월 3일

같은 raw 사본의 엄격한 콘텐츠 지문·프로젝트 검증부터 실제 프로그램/프로토타입 할당, resolver 출처와 override 이후 행동 본문 수집까지 독립 검토했다. 주소의 level/container/kind, 일반/배치/프리팹/공용 함수/UI 소유권과 문법 버전을 분리한다. 원본 콘텐츠 지문·레벨·catalog뿐 아니라 대응 항목과 본문을 수정되지 않은 새 준비 결과와 대조한다. 이것은 슬롯 입력 인증이나 전체 실행 복원이 아니다.

리뷰에서 기존 compiler의 referencedAssets가 메시 배열을 얕게 복사해 새 반환 Project와 Compiled 사이에 공유가 생기는 문제를 찾았다. 네 방향의 vertices/indices 변경에서 부모 포함5개 실패를 보존한 뒤 새 준비 진입점의 반환 경계에서만 깊은 복사했다. 기존 compiler의 출력은 유지한다. 초기 새 검사 fixture의 잘못된 빈 함수/legacy/분기 자료와 원본 버전 치환도 정정하고 최초 실패 기록을 남겼다.

수정 전 `3842fd8`에서 산출한16개 대표 fixture의 digest와 Scene/Behavior/Prototypes/Shared 해시가 수정 후 일반/race/gameplayer에서 모두 일치한다. 관련 검사는 각293개(50부모＋243하위)·실패/skip0이며 studio vet도 통과했다. 새 출처·호환성 검사는 이 중60개다. [원로그·입력·리뷰](verification/savegame-origin-20261203/summary.json)를 보존하며 후속 [같은 소스 전체 CI](verification/savegame-origin-20261203/final-run.json)도 통과했다. Linux 일반/race 각각 2,244개 통과·실패0·건너뜀4, gameplayer 2,235개 통과·실패0·건너뜀8이며 이전 제품의 검사 집합과 새 출처/parity60개 PASS를 원로그에서 대조했다. Mac/Windows 빌드·기존 CPU 경로와 Linux 새 API 직접 검사를 구분하며 GUI/GPU 인수는 남는다.

## Cloud 최종 통합과 근거 대조 · 2026년 12월 2일

제품 commit `60c3863`의 동일 소스 원격 패키지에서 Mac·Windows CPU 인수와 Linux 전체 회귀를 마쳤다. Linux 일반/race 각각 통과2,184·실패0·건너뜀4, gameplayer 통과2,175·실패0·건너뜀8이며 vet·Node376개·Python68개가 통과했다. [최종 실행·원로그·해시](verification/cloud-native-20261202/final-run.json)를 확인한다.

독립 검토한 집계 절차로 필수 명령·두 출력 로그의 해시, Go 검사/패키지 시작·종료 및 중복, 일반/race 검사 집합, 이전 수정본 대비 기존 검사 유지와 지문89개 모두 PASS를 확인했다. 네 작업의 완료·성공, 네 artifact의 원본 ZIP 해시와 commit, 복원677개 파일 및 Cloud 빌드 입력639개도 대조했다. 최초 실패와 중간 race 취소는 별도 근거로 남겼다. 이 결과는 GUI/GPU·모든 지원 기기·공식 배포·전체 저장/복원 완료를 뜻하지 않는다.

## 세이브게임 콘텐츠 지문 v1 · 2026년 12월 2일

새 순수 함수의 실제 진입부터 32MiB·Unicode·JSON 문법/깊이·중복 키·기존 제작 검증·원본 스키마 추출·정규형·도메인 해시까지 독립 검토했다. 전체 문서 검증 뒤 최상위 표시/편집 항목만 제외하고 중첩 이름·배열 순서·RawMessage 숫자·signed zero를 보존한다. 지문을 얻는 것이 슬롯 복원이나 파일15/UI13 실행 승인이 되지 않는지 확인했다.

리뷰에서 Token 순회만으로 깊이 제한을 보장할 수 없던 문제를 찾아 JSON 전체 문법 선검사와10,001중첩 회귀를 추가했다. 구형 단일 장면의 일반 저장이 자동으로 프로젝트로 승격된다는 오해도 오류/계약에서 제거했다. 고정 벡터·표시 불변·작성 데이터 민감성·숫자/Unicode·원본 스키마·엄격한 입력·원본 보존·입장 제한을 포함한 일반/race/gameplayer 각각89개·skip0와 studio vet가 통과했다. 독립 원로그 검토는 각7부모＋82하위의 집합·종료·입력 해시를 대조했다. [검증·리뷰 근거](verification/savegame-content-20261202/summary.json). 실제 호스트/저장/체크포인트 연결과 전체 통합·GUI/GPU 인수는 별도다.

## 실제 Cloud 패키지와 PE 원본 식별자 보존 · 2026년 12월 2일

동일 소스의 실제 macOS 패키징·정적 검증과 Windows x64 CPU 실행을 확인했다. 기존 네이티브 실패23개는 새 QA 사본의 Mac 및 Linux 일반/gameplayer/race에서 통과했다. 최초 Mac 검사에서 새로 활성화된 실제 PE 검사3개(두 하위＋부모)는 테스트가 과거 합성 fixture 엔진 버전을 고정 기대한 문제였다. 제품 branding은 원본 엔진 식별자를 올바르게 보존하고 있었다.

`windows_resources_test.go`만 수정해 실제 PE의 branding 전 고정 VERSIONINFO에서 기대 식별자를 얻도록 했다. 합성 fixture 1.17.0/build18 골든과 메타데이터·체크섬·섹션·아이콘 검사는 그대로 유지했다. 독립 검토는 기대값을 결과에서 역산하지 않는지, 원본 고정 메타데이터의 길이·서명·file/product 일치 및 별도 QA 버전 고정 검증을 확인했다. 원본 red3개 뒤 동일 실제 fixture의 overlay 일반/race239개씩·skip0·vet가 통과했고 원본 패키지의 입력 해시는 변하지 않았다. [원로그·패치·검토 근거](verification/cloud-native-20261202/summary.json). 전체 CI와 수정본 원격 결과는 별도 확인한다.

문서 근거만 추가한 후속 커밋이 긴 CI를 반복하지 않도록 직전/현재 PR head의 실제 변경을 검사한다. 독립 검토와 기존15＋새7개 경계 검사에서 문서 전용 변경, 제품/QA 변경, 초기/불명/오류 fallback과 명시 취소 보존을 확인했다. [검사·입력 해시](verification/cloud-native-20261202/change-guard.json).

## Cloud 대기 검사와 네이티브 QA 출처 검증 · 2026년 12월 2일

[최초 직접 검증](verification/cloud-baseline-20261202/summary.json)의 일반/gameplayer23개·race25개 실패를 보존했다. 두 race 실패를 실제 자식 프로세스 단계·프레임·CPU profile로 조사한 결과 정상 진행에 비해 테스트의 준비/실행 예산과 CPU 응답 예산이 맞지 않았다. Contact의 초기화/시뮬레이션을 각각40초로 분리하고 첫 유효 frame·동일 run/level/visit/revision과 기존 충돌·드롭·작업 정리 판정을 유지했다. UI의 명시적 CPU 요청만 기존 job40초+write5초에 맞추고 일반·동기 거절15초 및 종료5초는 유지했다. 제품 변경은 기존40초 값의 상수 추출뿐이다.

독립 검토에서 준비 신호만으로 실제 frame 수신을 대신하지 않는지, heartbeat가 절대 기한을 늘리지 않는지, 막힌 쓰기와 notice/fatal/해석 오류가 즉시 실패하는지 및 stale 오류 상관관계를 확인했다. 원래 두 일반/race 검사·helper 각각12개·studio vet가 통과했다. [입력 해시·원로그·패치·검토](verification/cloud-recovery-20261202/summary.json)에 실제 테스트 허용 시간 변경을 명시하며 제품 성능 개선으로 표시하지 않는다.

Cloud 네이티브 QA는 기존 패키징 도구의 정적 검증 뒤에만 실제 템플릿 fixture 다섯 개를 준비한다. 독립 리뷰와 작성자 검토에서 Windows drive/ADS 경로 및 fixture 누락으로 PE 검사가 건너뛰어질 수 있는 경계를 발견해 고쳤고, 출처·해시·정확한 파일 집합·권한·변조 경계 회귀15개를 통과했다. 같은 commit의 macOS 빌드와 Linux/Windows 검사 결과는 아직 대기다. 구형 포함 파일·공식 배포물을 갱신하거나 GUI/GPU 인수를 완료하지 않았다.

## Cloud 인수 보고와 로컬 원본 제거 · 2026년 12월 2일

제품 코드 변경 없이 [사용자가 전달한 Cloud 검사 결과](CLOUD-HANDOFF.ko.md)를 인계했다. Go1.26.11·공통 검사·세이브 일반/race175개·Windows 교차 컴파일 통과는 전달 보고이며 로컬 재실행 결과와 구분한다. 일반·gameplayer 각23개, 분할 race25개 실패 및 Linux GUI 미지원도 유지한다. 로컬 제거는 Git 미추적 파일·감사 자료·로컬 전용 Git ref까지 원격 보관 여부를 확인한 뒤 수행하며, 원격 자산 해시와 최종 삭제 결과를 별도로 남긴다. 실제 제품 실패 수정과 macOS/Windows 실행 인수는 Cloud 후속 작업이다. 독립 문서 리뷰에서 로드맵의 이전 “세이브 검사 성공 없음” 문구와 새 사용자 보고의 충돌을 발견해 전체 이어 하기 미완료와 개별 검사 통과를 구분하도록 수정했다. 빈 작업 디렉터리를 유지하는 범위도 인계에 명시했다.

## 클라우드 보관 및 용량 정리 · 2026년 12월 2일

제품 기능 코드는 변경하지 않았다. 독립 검토자는 `.gitignore`의 부모→workspace→최신 개발본 예외와 선택된 1,069개 파일의 SHA·권한을 대조했다. 최신 stage 672개, 필수 helper·게임 템플릿, 미검증 store 소스 및 fixture 누락은 없다. 원격 GitHub tarball도 같은 1,069개 파일의 내용과 실행 권한 비트가 일치했다.

Go 캐시 17곳을 형식·경로·링크·프로세스 조건으로 제한해 정리하고 나머지 81,026개 파일 metadata 및 보호 파일40개 SHA를 대조했다. 과거 자료의 tar 내부 89,671항목과 업로드 자산11개를 검증했으며, 삭제 직전 과거 파일79,559개를 SHA로 다시 대조했다. 정리 후 보존 소스1,069개의 SHA·권한과 보호40개 SHA도 동일하다. 리뷰에서 발견한 metadata-only 삭제 검증과 복원 명령의 실패 전파 누락은 SHA 재검사와 `set -euo pipefail`·명시한 세 파트로 수정했다.

실행 근거는 [이전 검증 결과](CLOUD-MIGRATION-VERIFICATION.json)에 연결한다. 제품 빌드/GUI/GPU/제공자 테스트는 이번 정리 중 실행하지 않았고 기존 공식 배포물을 갱신하지 않았다. Cloud 체크아웃과 macOS/Windows 원격 실행 인수는 남아 있다.

## 세이브 제작 문서·호스트 연결과 슬롯 저장소 · 2026년 12월 2일 · 검토 진행 중

파일15·Settings의 [작성자 검토](../build/qa-savegame-storage-20261202-v1/identity-project/author-review-v1/report.json) 뒤 [별도 작성자의 독립 코드 검토](../build/qa-savegame-storage-20261202-v1/review/identity-project-after-v1/report.json)를 마쳤다. strict 필수 메타데이터·읽기 실패 원자성, core3~13/외부14·15 분리·32MiB, writer 후보 승격·기존1~14 보존, editable/프리팹/AI 복사와 commit→저장→상태/Undo 흐름을 따라갔다. 새로운 제품 결함은 없었다. 첫 검사의 실패는 쓰기 실패용 디렉터리 blocker를 복구하기 전에 기존 snapshot이 그 경로를 파일로 읽은 테스트 순서 오류였다. 원 FAIL을 보존하고 테스트 한 파일만 수정해 같은 대상의 일반/race295개씩·vet를 통과했다.

호스트13파일의 [독립 코드·기획 검토](../build/qa-savegame-storage-20261202-v1/review/host-after-v1/report.json)는 실제 IPC strict parser→오래된/플레이/배포 요청 거절→ID 후보 생성→디스크 commit→수정 번호와 영수증, 오류 상관관계와 임시 플레이/내보내기 경계를 확인했다. 초기 읽기에서 발견한 file15 플레이어 조기 거절 누락과 gameUIState가 최상위 지원 bool을 덮는 문제를 수정했다. 두 guard를 합산하고 실제 desktop pipe 검사에서 false 상태·저장·거절·Undo·재열기를 확인했다. 입력260개와 원로그10개를 대조했으며 실제 GUI/GPU 검사가 아니다.

슬롯 저장소는 별도로 구현·검토 중이다. 커밋 성공 뒤 상태 재읽기가 실패할 때 실제 저장을 empty로 표시할 수 있다는 초기 소스 오류를 발견해 unverified 상태와 회귀를 추가했다. Windows 링크 검사에서 모든 링크 생성 실패를 권한 부족으로 제외하던 검사도 실제 권한/미지원 오류에 한정하도록 보완했다. 추가로 current/prior index가 모두 손상됐을 때 명시 삭제 뒤 재저장이 막히는 경계와 파일 I/O 실패를 손상으로 다루는 범위를 검토한다. 최종 결과·수정 후 같은 재현·OS별 미확인 범위는 이후 기록에 갱신한다.

파일15는 현재 authoring-only이며 비활성 ID도 플레이/게임 내보내기를 허용하지 않는다. 전체 상태 복원·슬롯 UI·runtime metadata/템플릿 연결을 완료한 것이 아니다. 공식 실행 파일·포함20개·이전 QA는 보존하고 새 배포물은 만들지 않았다. 저장소 검사와 플랫폼 교차 컴파일은 진행 결과를 별도로 기록한다.

## 세이브게임 식별자·컨테이너 기반 · 2026년 12월 2일 · 대상 검토 완료

[영구 ID 독립 검토](../build/qa-savegame-20261202-v1/review/gameidentity-after-v1/report.json)에서 UUIDv4/variant·canonical 문자열·zero/잘못된 UTF-8/JSON 거절, 실패 시 receiver 보존과 표준 JSON nil 포인터 우회를 확인했다. 상위 파일에는 required-field 검사와 새 후보 커밋이 별도 필요하다. 플레이 newGame이 ID를 바꾸지 않도록 API 주석을 명확히 했으며 [주석만 바뀐 후속 대조](../build/qa-savegame-20261202-v1/review/gameidentity-after-v1/comment-v2.json)를 마쳤다.

[컨테이너 독립 검토](../build/qa-savegame-20261202-v1/review/codec-after-v1/report.json)는 실제 Encode/Decode/Read 진입부터 header·크기 한도·정확한 길이·domain checksum·strict metadata·독립 복사까지 추적했다. 큰 선언 길이는 할당 전에 거절하고 잘린/후행 reader·필수/중복/null 필드·UTF-8/surrogate·버전 경계를 검사한다. 무결성 성공과 미래 runtimeVersion의 메타데이터 조회는 엔진 체크포인트의 유효성이나 불러오기 승인을 뜻하지 않는다. 임의 reader의 무한 대기는 바이트 한도로 막을 수 없으므로 취소/시간 제한은 후속 저장소의 책임이다. 새 기능 결함은 발견하지 않았다.

[private 사본의 대상 검사](../build/qa-savegame-20261202-v1/codec/run-v1/report.json)는 일반188·race188(ID72·컨테이너116), skip0·vet를 통과했다. 최종 ID 주석을 포함한 소스6개·원로그6개·보호 파일40개를 대조했다. 기존 방문/프레임은 전체 snapshot이 아니며 순번 compile ID, 종료 시 지워지는 player scratch, 복원 전에 기존 실행을 종료하는 경로는 후속 연결에서 해결해야 한다.

두 모듈은 아직 제작 문서·실제 슬롯 파일 I/O·엔진·메뉴에 연결되지 않았다. 배포물을 만들거나 변경하지 않았으며 GUI/GPU·Windows/Intel Mac 실행·실제 제공자·자격 증명 저장소는 검사하지 않았다. [세이브게임 계약](SAVEGAME-CONTRACT.ko.md)과 [진행 기록](ROADMAP.ko.md#세이브게임--영구-id와-슬롯-컨테이너-구현-중미배포)에 전체 미완료 범위를 유지한다.

## 게임 출시 설정·템플릿 계약·HTML 연결 · 2026년 12월 2일 · 검토 진행 중

출시 설정은 프로젝트 원본의 형식14 바깥 정보→호스트의 수정 번호/요청 ID 검증→원자적 저장/Undo→네이티브 폼 영수증→배포 사본의 내부 게임 형식으로 이어진다. 이름·버전·아이콘을 게임 데이터 버전이나 엔진 배포 식별자로 재사용하지 않는다. 내부 UI13 실행 제한, 아이콘 원본 경로·AI 자격 증명의 비포함과 저장 실패 시 원본 보존을 유지한다.

[호스트/창 연결 독립 읽기](../build/qa-game-release-settings-20261201-v1/review/host-native-before-v1/report.json)는 실제 IPC·저장·Undo/영수증과 기존 이름의 명시적 출시 이름 대체 경로를 확인했다. Windows 아이콘은 EXE를 실행하지 않고 리소스 데이터로 읽으며 창 종료까지 핸들을 소유한다. Mac의 명시 아이콘 읽기 실패가 조용히 기본 아이콘으로 바뀌던 차이, Windows 메시지 오류 때 창보다 아이콘 소유자가 먼저 정리될 수 있는 경계를 발견해 수정했다. 명시한 아이콘의 실패는 시작 오류로 보고하고, Windows 메시지 오류에서도 남은 창을 제거한 뒤 아이콘을 해제한다. 새 이미지 해석·변경 단위 컴파일과 최종 링크·실기기 인수를 구분한다.

[폼 작성자 근거](../build/qa-game-release-settings-20261201-v1/native/author-checkpoint-v2/report.json)의 초안 보존·Unicode 구분·Mac 이름 충돌은 수정 전 실패와 같은 재현의 수정 후81+17 모델 검사·14개 컴파일 단위를 보존한다. 후속 독립 리뷰에서 Windows의 취소/파일 선택 버튼에 포커스가 있어도 Enter가 저장으로 가는 경계를 발견해 포커스된 버튼을 실행하도록 수정했다. [최종 네이티브 작성 근거](../build/qa-game-release-settings-20261201-v1/native/author-checkpoint-v3/report.json)는 기존 작업 이름의 공백·개행·NUL도 새 출시 이름으로 대체 가능한 모델89개·Foundation17개·ImageIO56개와 변경10개 컴파일 단위를 통과했다. 실제 키보드·창 표시는 후속 인수다.

Mac ICNS 전체 디코더가 손상된 현대 이미지 청크를 빈 이미지로 받아들이는 문제를 [수정 전 실행](../build/qa-game-release-settings-20261201-v1/native/icon-run-v2/report.json)에서 재현했다. 바깥 메타데이터 예산을 먼저 검사하고 각 PNG/JPEG2000 청크를 독립 해석한 뒤 전체 아이콘을 디코딩하도록 바꿨다. 16비트 입력의 행 메모리를 과소 계산하던 경계도 8바이트/픽셀과 행 정렬·실제 디코딩 행 크기로 보완했다. [동일 손상 입력의 거절과 정상 아이콘 검사](../build/qa-game-release-settings-20261201-v1/native/icon-run-v4/report.json)를 통과했다. 32MiB는 해석된 표현의 예산이며 ImageIO 임시 메모리나 프로세스 전체 사용량의 상한은 아니다. JPEG2000·과거 bitmap 표현의 실제 호환은 이번 네 가지 정상 fixture 검증에 포함하지 않았다.

게임 실행기가 저장용 바깥 파일14를 런타임 자료로 받아들이던 경계는 [수정 전5개 실패](../build/qa-game-release-settings-20261201-v1/player-admission/red-v1/report.json)로 재현했다. 실행 임시 폴더·엔진·화면 구동부보다 먼저 거절하며 내부 게임 형식1~13 파서와 UI13의 실행 제한은 유지한다. [같은 경로 일반19·race19·vet](../build/qa-game-release-settings-20261201-v1/player-admission/run-v1/report.json)와 [작성자 외 대조](../build/qa-game-release-settings-20261201-v1/review/player-admission-after-v1/report.json)를 통과했다. 실제 새 패키지의 프로세스 거절은 별도 인수다.

HTML 출력은 저장용 파일14를 실행 자료에 넣고 출시 이름/아이콘을 잃는 문제를 [수정 전 재현](../build/qa-game-release-settings-20261201-v1/html/red-v1/report.json)했다. 내부 게임 자료만 전달하고 제목/페이지 아이콘을 별도로 적용한 [동일 검사 일반9·race9·vet](../build/qa-game-release-settings-20261201-v1/html/run-v1/report.json)를 통과했다. 제목의 HTML/JSON 이스케이프, 원본 보존, 구형1/2의 설정 추가와 기본값, 내부12/13의 기존 HTML 거절을 검사했다. 고정 호스트 기반의 선택 검사이며 실제 브라우저 또는 최종 계약4 패키지 성공으로 해석하지 않는다.

[계약/도구 독립 검토](../build/qa-game-release-settings-20261201-v1/review/contracts-after-v1/report.json)에서 계약4·출시 표시 기능1, Mac 다섯 파일과 일반파일 권한·별도 엔진 정보, 과거 계약2의 원래 상한을 대조했다. 엔진 JSON의 기본0600 권한·낡은 계약 표시·지원 여부에 따라 현재 컨테이너 검사를 생략할 수 있는 분기를 고쳤다. [일반261·race261·gameplayer256·vet와 Python16/16/9](../build/qa-game-release-settings-20261201-v1/contracts/author-review-v1/report.json)는 실제 원로그에서 캐시/제외 없이 확인했다. 과거 PE 자료의 재작성과 비실행 ZIP 자료의 계약 검사는 새 템플릿 빌드를 대신하지 않는다.

[내보내기 부분 검사](../build/qa-game-release-settings-20261201-v1/export/run-v1/report.json)는 기본값·사용자 이름·256픽셀 아이콘·이름 상속/구형 이름 대체를 세 대상에서 대조하고 일반105·race105·vet를 통과했다. 실제 과거 PE/Mach-O와 명시적인 private 엔진 정보 fixture의 결과이므로 현재 계약4 전체 패키지 성공으로 해석하지 않는다. [새 실제 인수 검사기 독립 리뷰](../build/qa-game-release-settings-20261201-v1/review/native-release-driver-after-v1/report.json)에서 PE 헤더/페이로드 경계·아이콘/버전 필드·Mac Universal 누락 검사를 발견해 음성 fixture와 함께 보완했다. PNG는 전체 화소를 대조한다. 검사기 수정 중 footer 길이를56으로 잘못 둔 unit-v2의9성공/1실패를 보존했고, 실제 magic 길이를 사용한 unit-v3의10개 검사가 통과했다. 이 결과는 검사기 자체의 근거이며 실제 새 패키지 성공을 뜻하지 않는다.

소스654개를 고정해 만든 [QA1.18.0 build19 패키지](../build/qa-game-release-settings-20261201-v1/package-v1/provenance.json)는 빌드 입력619개·생성 입력16개·산출물46개와17단계 정적 검사를 통과했다. [실제 패키지 CPU 인수](../build/qa-game-release-settings-20261201-v1/actual-package-v1/report.json)는 출시 설정4사례×3대상12개 산출물, 옮긴 Mac 게임4개의 시작/프레임, 저장용14·내부UI13의 조기 거절, 기존CLI34개·레벨 이동/재시작·UI 제한3개·닫힌 출력 스트림3개를 통과했다. 검사 전후 package 소스와 산출물은 동일하다. 전체 Go 회귀는 아래 분할 기록으로 마쳤으며 지원 장치의 실제 창/아이콘·GPU 인수는 남아 있다. 공식 배포·개발 원본의 포함 실행 파일·앞선 실패 QA는 보존하며, 최종 소스와 산출물 일치는 별도 마감한다. 실제 제공자·Windows/Intel Mac·공증/게시자 서명도 이 CPU 검사의 범위가 아니다.

[최종 CPU 회귀](../build/qa-game-release-settings-20261201-v1/regression-combined-v1/report.json)는 전체 gameplayer1715개·같은 소스의 분할 race1725개·vet를 통과했다. gameplayer의 제외7개는 플레이어 빌드의 편집기 템플릿5개와 실제 자격 증명/Ollama2개이며, race는 실제 자격 증명/Ollama2개만 제외했다. 최초 전체 race는767개가 통과한 뒤 studio 테스트 실행 파일의 UUID를 쓰다가 디스크 부족으로 링크에 실패했다. 그 실패와 원로그를 보존하고 재생성 가능한 캐시를 정리한 뒤, 같은 입력·옵션으로 미실행 studio958개와 전체 vet를 확인했다. 두 실행의 패키지 집합·중복 없는 검사 수·원로그·입력 핀을 대조한 분할 완료이며 최초 실행을 성공으로 바꾸지 않는다. Node376개는 실행 코드·검사·자료68개와 기존 원로그가 같아 재사용했다. 앞선1.17 QA의 UI 첫 mesh 대기 실패 원인은 여전히 미확정이다.

[최종 패키지 독립 검토](../build/qa-game-release-settings-20261201-v1/review/package-actual-after-v3/report.json)는 실제 산출물·원로그·소스 연결을 확인했다. 검토 도구의 빌드 제외 파일 분류와 null 보고서 필드 처리 오류로 실패한 앞선 audit 두 번도 원자료로 남기고 최종 v3에서 바로잡았다. 제품 결함 재현으로 표시하지 않는다.

최종 문서 검사에서 개발 사본 README의 기존 배포·예제·과거 QA 링크47곳이 사본에 없는 파일을 가리키는 문제를 찾았다. 원본 저장소의 실제 파일로 상대 경로를 고치고 공식1.13 및 당시 기록임을 명시했다. 최초 문서 검사 실패를 보존하고 같은 링크·인수 기준·도움말·소스 보존 검사를 새 기록으로 다시 확인한다.

## 명령행 네이티브 내보내기·Windows 버전 리소스 · 2026년 12월 1일

제작자용 CLI는 Main→옵션 해석→파일 읽기/검증→새 폴더 예약→기존 exportNativeGame→원자적 파일 완성→대상 해시/보고서로 연결했다. GUI·설정·자격 증명·엔진 진입 전에 분기하며 형식13 제한과 기존 exporter의 전체 검증·컴파일·템플릿 계약을 재사용한다. 관련 옵션만 있거나 --export-native=false인 경우도 GUI로 돌아가지 않는다. 한 번 읽은 원본을 모든 대상에 사용하고 기존 출력은 덮어쓰지 않는다. 실패·SIGINT/SIGTERM 취소·마지막 대상 완료 직후 취소·보고서/표준 출력 쓰기 실패를 각각 비영 종료와 기록으로 처리한다.

[CLI 독립 리뷰](../build/qa-game-ui-export-cli-20261201-v1/review/cli-after-v1/report.json)는 실제 진입·저장·오류·출력 보존·플랫폼 차이를 검토했다. Windows에서 symlink 권한이 없을 때 일반 출력 보존 검사까지 실패하던 테스트 구성을 분리하고 [초기 대상 일반42·race42·vet](../build/qa-game-ui-export-cli-20261201-v1/cli/run-v2/report.json)를 통과했다. 앞선41/41 실행은 보존한다. 이 테스트 구성 문제를 Mac 제품 오류 재현으로 표시하지 않는다. 보고서/표준 출력 손상·대상 중간 실패는 CPU 오류 주입이며 실제 전원 손실 인수는 아니다.

Windows 버전은 package 인자→viewer/helper→player/editor 역할별 COFF 리소스→압축 템플릿/내장 실행 파일→최종 정적 검증으로 추적했다. root의 기존 .syso와 native 실행 파일은 보존하고 새 빌드 사본에서만 생성한다. 복사본에서 변경을 허용한 입력은 기존14개와 .syso2개다. [Windows 독립 리뷰](../build/qa-game-ui-export-cli-20261201-v1/review/windows-version-v1/report.json)는 Python37개와 실제 windres/링크로 만든5역할×2구조 PE10개의 숫자/문자열·역할·언어, 기존 아이콘·manifest·폰트/액터를 대조했다. 명시적인 과거 계약2의 리소스 없음과 현재 계약3 필수 검증을 구분한다. 기존 파일에는 VERSIONINFO가 생성되지 않았던 경로가 있으며 단순히 옛 버전 숫자를 갱신하는 변경으로 설명하지 않는다.

[실제 CLI 인수 드라이버 독립 리뷰](../build/qa-game-ui-export-cli-20261201-v1/review/cli-driver-v1/report.json)는 표준 스트림·보고서 실패 보존과 ZIP/PE payload 대조를 확인했다. 순수 Python7개는 검사기 자체의 근거다. 후속 리뷰에서 진행 보고서 쓰기 실패 뒤 대상 상태가 running으로 남는 경계를 고쳐 [이전 코드 일반/race 실패](../build/qa-game-ui-export-cli-20261201-v1/cli/report-state-red-v1/report.json)와 [최종 일반43·race43·vet](../build/qa-game-ui-export-cli-20261201-v1/cli/run-v5/report.json)를 대조했다. [최종 독립 코드 리뷰](../build/qa-game-ui-export-cli-20261201-v1/review/cli-final-v2/report.json)에서 실제 최상위 진입과 최종 소스를 다시 확인했다. 최종 제품 수정은 대상 상태/오류 기록이며 기존 산출물과 원본을 보존한다.

출력 연결의 SIGPIPE 문제라는 초기 추정은 실제 이전 패키지의 닫힌 stdout/stderr3개가 통과해 철회했다. 최상위 signals_unix.go의 init→main→applicationMain→studioapp.Main을 확인하니 기존 signal.Ignore가 이미 적용됐다. 중복 Notify 코드는 제거하고 app.go를 첫 패키지와 같은 바이트로 복원했다. [초기 가정 실패 기록](../build/qa-game-ui-export-cli-20261201-v1/cpu-package/followup-v1/report.json)은 wrapper의 기대값 오류이며 [실제 제품3개 성공](../build/qa-game-ui-export-cli-20261201-v1/cpu-package/followup-v1/old-cli-io/report.json)과 구분한다. 이후 실제 I/O 검사는 수정 결함의 재현이 아니라 기존 동작의 추가 검증이다.

[최종 패키지 CPU 인수](../build/qa-game-ui-export-cli-20261201-v1/cpu-package/run-v2/report.json)는 새589입력 패키지의 CLI34·닫힌 스트림3·기존 내보내기/플레이어·UI13 거절과 전체 vet를 확인했다. 첫 후보 전체 race의1,384통과/1실패/2제외와 같은 소스의 해당1개 재실행 통과는 각각 보존한다. [실패 읽기 진단](../build/qa-game-ui-export-cli-20261201-v1/review/ui-pipe-failure-v1/report.json)에서 테스트는 CLI를 거치지 않는 직접 desktop pipe 경로였고 오류 상태가 원로그에 없어 최초 원인은 미확정이다. 최종 대상 수정은 별도43/43 검증이므로 최종 소스 전체 race 단일 성공으로 합치지 않는다. 실제 GUI/GPU·Windows/Intel Mac·제공자·파일 속성/셸 조작·공증/게시자 서명은 이번 CPU/정적 검사에 포함하지 않는다.

## UI 패키징 계약·플레이어 진입·화면 검사 · 2026년 12월 1일

기존 패키지 검사 도구의 hello에 필수 UI 기능이 없고 UI 자원 준비 응답에 화면 크기가 빠진 경로를 보완했다. 자동 ACK는 CPU 수신 확인이며 실제 GPU 준비를 대신한 검사임을 명시한다. UI 없는 기존 응답과 수동 ACK는 유지한다. 패키징 사본에서 Go UI 검사가 읽는 프로젝트 fixture도 포함했다. 템플릿 계약3은 프로젝트13·장면12·컴파일 행동3·UI 런타임1과 통신 버전/해시를 실제 Go 소비자에 맞추고, 명시적인 과거 계약2 검사는 현재 지원과 구별한다. 플레이어는 패키지 읽기/검증 뒤 기존 프로젝트13 제한을 검사해 임시 디렉터리·엔진·게임 창 준비 전에 거절한다.

[플레이어 독립 리뷰](../build/qa-game-ui-packaging-20261201-v1/review/player-after-v1/report.json), [Python 진입·실패 보존 리뷰](../build/qa-game-ui-packaging-20261201-v1/review/root-python-after-v1/report.json), [계약3 독립 리뷰](../build/qa-game-ui-packaging-20261201-v1/review/contract-after-v1/report.json), [양쪽 native 리뷰](../build/qa-game-ui-packaging-20261201-v1/review/native-smoke-v1/report.json)를 마쳤다. 새 패키지 검사 도구의 초기 ZIP/입력 오류가 보고서를 남기지 않던 지적은 try/finally 범위를 고치고 동일 검사에서 이전 실패1/오류3→수정 후2개 통과로 재확인했다. 계약 검사 초기 사본의 의존/fixture 누락은 제품 결함과 분리해 원본 실패를 보존하고 최종 일반524·race524·gameplayer519·Python12·vet의 성공과 구별한다. 플레이어 대상 일반/race17개씩·vet와 peer4/종료4/파일 패키징16개 검사도 통과했다.

Mac/Windows의 UI 프레임 수신 분기는 GPU 합성을 예약하고 반환하므로 기존 화면 검사 완료 분기로 도달하지 않았다. 실제 paint plan의 가려지지 않은 불투명 solid 표적을 읽고 동일 세계/UI 프레임의 표시 완료까지 확인하는 경로를 연결했다. 표적 없음·잘못된 색·오래된 토큰·resize/종료를 성공으로 바꾸지 않으며 일반 실행에는 readback을 추가하지 않는다. GL 읽기 오류가 glGetError에서 소비된 뒤 표시 성공으로 처리되지 않도록 최종 표시 조건에도 전달했다. 공용 CPU41개, [최종 Mac98TU·Windows56C++/RC2 전체 빌드 대조](../build/qa-game-ui-packaging-20261201-v1/review/native-smoke-full-package-v1/report.json)를 통과했다. CPU41과 앞선 불변6TU, 후속 Viewport4TU의 최종 빌드 근거를 구별했다. 새 smoke 도움말은 solid 표적 조건과 텍스트/이미지 별도 인수를 안내한다.

[새 private 패키지](../build/qa-game-ui-packaging-20261201-v1/package-v1/provenance.json)는 582개 빌드 입력에서 화면 구동부·세 대상 게임 템플릿·편집기를 모두 만들고 정적 검사를 통과했다. [독립 산출물 리뷰](../build/qa-game-ui-packaging-20261201-v1/review/package-after-v2/report.json)는 실제 포함 JS·폰트·helper·템플릿과 소스/해시를 대조했다. 실제 새 편집기의 세 대상 내보내기와 Mac 게임의 왕복·재시작·엔진 종료 후 복구, UI1/UI2/UI 생략 프로젝트13의 실제 편집기·플레이어 거절은 [CPU 패키지 검사](../build/qa-game-ui-packaging-20261201-v1/cpu-package/combined-v1/report.json)에서 확인했다. 첫 전체 race는 studio의 기본10분 제한으로 종료됐고 원로그를 보존했다. 같은 입력의 상위121개 완료와 미완료104개 재실행을 합쳐 studio225개 전체 목록 및 다른 패키지 완료를 확인했다. 고유 검사/하위 검사1,343개 통과·실제 자격 증명/Ollama2개 제외·vet 통과이며, 첫 실패를 단일 명령 성공으로 표시하지 않는다. 실제 앱 창/GPU·Windows/Intel Mac 게임 실행·제공자·게시자 서명/공증·공개 배포는 미확인이다. 1.16.0 build17은 미배포 QA 식별자이고 Windows VERSIONINFO는 기존 값이다. 공식 배포와 개발본 포함 파일20개는 교체하지 않았다.

## 버튼 동작 작성·AI 변경·표시 상태 · 2026년 12월 1일

실제 경로를 네이티브 Button 디테일→행동 폼→여러 적용 레벨의 공개 문맥→초안/미리보기→수정 번호·UI 버전 저장 응답으로 따라갔다. AI는 remoteAI.plan의 타입별 UI 변경→장면·공용 함수와 전체 후보 검증→작업 결과/오래된 수정 거절→한 번 저장·이력→undo/재열기 경로다. Windows 보조 상태는 수신 시점에서 실제 프레임 표시 완료 시점으로 옮겼다. UI가 없는 기존 동작, 로컬 명령의 UI 보존, UI1 유지와 명시 UI2 승격을 함께 검토했다.

작성자 외 [호스트 문맥 리뷰](../build/qa-game-ui-actions-20261201-v1/mac/review-root-context-v1/report.json), [Mac 리뷰](../build/qa-game-ui-actions-20261201-v1/review/mac-after-v1/report.json), [Windows 리뷰](../build/qa-game-ui-actions-20261201-v1/review/windows-after-v1/report.json), [AI 최종 리뷰](../build/qa-game-ui-actions-20261201-v1/review/ai-after-v2/report.json)를 마쳤다. Mac 무동작 선택의 불필요 UI2 승격, 잘못된 버전 저장 응답 수락과 초안의 UI2 손실을 수정하고 보존한 이전 소스의 실패와 최종82개 CPU 검사로 같은 경계를 재확인했다. Windows는 NUL 포함 리터럴의 안내 갱신, 함수 인자 순서와 프리팹 객체 수 제약·버전 응답을 확인했다. AI의 임의16레벨 한도, 버튼 변경 뒤 노드 교체가 앞선 변경을 지우는 순서, 직렬화 전에 잘못된 onClick union을 보정하던 문제를 고쳤다. 프롬프트의 여백 순서도 실제 공통 배치와 맞추고 비대칭 여백의 좌표/clip을 실제 Goja layout으로 검증했다. AI 지적은 정적 발견 후 수정 검증이며 수정 전 실행 실패를 주장하지 않는다.

[전체 CPU](../build/qa-game-ui-actions-20261201-v1/root-cpu/full-v1/report.json)는608개 소스 사본에서 Node376·Go gameplayer1286·vet를 통과했다. 제외는 자격 증명/Ollama2·player 비지원 내보내기5, 테스트 없는3패키지다. 호스트 문맥 일반/race4개씩·AI 일반/race60개씩·vet, Mac82개와 최종 입력별20TU, Windows 버튼65·표시12·작성110·조작57개를 별도 근거로 둔다. Windows 첫 변경 소스 컴파일의 선언 순서 실패와 root 문맥 테스트의 최초 컴파일/단언 실패는 수정 후 같은 검사로 통과했으며 이전 사본·로그를 보존한다. AI 최초 크기 fixture 실패는 JSON 바깥 공백이 제거되는 테스트 구성 문제로 고쳤다.

QA 전용 사본에서 [Mac Universal98TU 전체 링크·서명 정적 검사](../build/qa-game-ui-actions-20261201-v1/native-helper-static-v2/mac/report.json)와 [Windows x64/ARM64 56C++·2RC 전체 링크·PE/폰트 검사](../build/qa-game-ui-actions-20261201-v1/native-helper-static-v3/windows/report.json)를 통과했다. [Mac 전체 링크 독립 대조](../build/qa-game-ui-actions-20261201-v1/review/mac-after-v1/full-link-v2.json)는 최종105개 입력·Mach-O 두 구조·내장 자원·보호40개를 확인했고 Windows 독립 리뷰는 최종91개 빌드 입력·두 PE를 확인했다. 공식 앱·개발본 포함 파일20개는 교체하지 않았다. 실제 GUI/GPU·Windows/Intel Mac 실행·실제 제공자·새 템플릿/내보낸 게임·게시자 서명/공증은 이번 검증에 포함되지 않는다. 프로젝트13 플레이/내보내기 제한은 유지한다.

## 게임 UI 파이프6·네이티브 합성 연결 · 2026년 12월 1일 · 소스 검토

진입 경로는 UI 전용 컴파일→세계/PNG 자원 준비→실제 drawable 크기 응답→호스트의 별도 엔진 자식→순차 UI 입력/처리 확인→세계/UI 프레임→네이티브 준비·합성·표시 입력이다. UI 자료가 있는 구형 세계도 lifecycle 경로를 사용한다. 저장 자료는 바꾸지 않으며 프로젝트13의 제품 실행 제한을 유지한다. 초기 준비 응답은 UI 프레임 표시 확인과 구별한다.

작성자 외 검토에서 carried game 값의 선택지 문자열 누락 필터를 찾아 actor/enum 제외와 같은 회귀를 추가했다. [호스트 연결 독립 읽기 리뷰](../build/qa-game-ui-wire-20261201-v1/review/studio-after-v1/report.json)에 범위를 기록했다. UI 프레임의 크기를 projection 부분만 검사하던 경계는 전체512KiB 검사와 실패 후보의 이력/번호 보존으로 보완하고 [Node22개](../build/qa-game-ui-wire-20261201-v1/root-node/run-v4/report.json)를 통과했다. 앞선 세 테스트 구성 실패는 각 사본/로그에 보존한다.

[wire/host/child 검사](../build/qa-game-ui-wire-20261201-v1/host-child/run-v1/report.json)는 일반/race 각각467개와 vet를 통과했다. [studio 실제 연결18개](../build/qa-game-ui-wire-20261201-v1/root-cpu/target-v3/report.json)는 타이틀·새 게임·정지/재개·별도 focus 정지·크기 세대·오래된 입력·중복·재시작·타이틀 복귀, UI 버튼의 포탈 처리 확인 후 퇴역·게임 값 보존·정지 상태 재방문을 포함한다. native 준비 응답은 이 CPU 검사에서 대신 보냈으므로 GPU 표시·실제 클릭 인수로 확대하지 않는다. 첫 studio 시도의 단위 fixture 레벨 누락 실패도 보존했다.

추가로 준비 응답 전 크기 변경을 host가 버리던 경계를 수정했다. 최초 viewport1 응답과 준비 중 최신 viewport를 분리하고 Start→등록/전송→구독 순서로 연결했다. [실제 준비 중 크기 변경 일반/race1개씩·vet](../build/qa-game-ui-wire-20261201-v1/root-cpu/resize-v1/report.json)에서2→3·같은 요청 재전송·역행/다른 내용 거절·오래된 방문 무시·실제frame3 도달을 확인했다. 이 후속2개 Go 제품 파일은 앞선 전체 검사 이후 바뀌었으므로 [전체 Node376·Go gameplayer1227·vet](../build/qa-game-ui-wire-20261201-v1/root-cpu/full-v1/report.json)와 별도 delta 근거로 읽는다. 전체 Go의 제외7개(내보내기/서명5·실제 자격 증명/Ollama2)와 테스트 없는3패키지는 보고서에 구분했다.

네이티브 교차 리뷰에서는 과거 표시 완료가 최신 ACK phase를 되돌리는 문제, modal HUD의 키 차단이 세계 시간까지 정지시키는 문제, 대기 입력을 조용히 버리는 경계와 초기 준비 ACK의 revision 변경을 발견해 수정하고 CPU 회귀와 독립 대조를 마쳤다. 기존 UI가 없는 게임의 HUD/입력, 공용 CPU/GPU 자원 한도, 준비 중 화면/클릭과 종료·GPU 완료 수명을 함께 확인한다. 검사·리뷰가 끝난 입력은 최종 체크포인트로 고정한다. [Mac 독립 코드 리뷰](../build/qa-game-ui-wire-20261201-v1/review/mac-after-v1/report.json)와 [Windows 독립 코드 리뷰](../build/qa-game-ui-wire-20261201-v1/review/windows-after-v1/report.json)는 소유 소스/원로그와 양쪽 실행 파일의 구조·폰트·플랫폼 정보를 직접 대조한다. Windows 보조 상태 문구의 수신 시점 갱신은 별도 잔여 작업으로 남겼으며 세계/UI GPU 쌍·클릭 token의 표시 보장과 구분한다.

마지막 독립 읽기에서 UI frame이 전송될 때 Go의 HTML/script escape로 커지는 WIRE-UTF8-01을 발견했다. 파이프6의 UI frame만 기존 엄격한 UTF-8 인코더를 사용하도록 바꾸고, 다른 출력의 바이트는 보존했다. [같은 합법 텍스트6사례의 수정 전 실패](../build/qa-game-ui-wire-20261201-v1/wire/utf8-red-v1/report.json)와 [일반/race405개씩·vet 통과](../build/qa-game-ui-wire-20261201-v1/wire/utf8-green-v1/report.json), [작성자 외 최종 대조](../build/qa-game-ui-wire-20261201-v1/review/root-utf8-after-v1/report.json)를 보존했다. 최종2개 Go 수정과 시작 중 resize까지 포함한 [전체 gameplayer1236·vet](../build/qa-game-ui-wire-20261201-v1/root-cpu/final-go-v1/report.json)는 제외7개·테스트 없는3패키지를 별도 기록한다. Node376 결과의 JS 입력은 그대로다.

Mac은 [Foundation/CoreText CPU55·실제 pipe7·18TU](../build/qa-game-ui-wire-20261201-v1/mac/run-v4/report.json), [Universal helper 전체94TU/링크·정적 검사](../build/qa-game-ui-wire-20261201-v1/native-helper-static-v1/mac/report.json)를 통과했다. Windows는 [공통 CPU132·Canvas22·수명39](../build/qa-game-ui-wire-20261201-v1/windows/run-v4/report.json), [x64/ARM64 helper 전체52 C++ TU·resource2·링크/PE/폰트](../build/qa-game-ui-wire-20261201-v1/native-helper-static-v3/windows/report.json)를 통과했다. Windows 실행 파일을 실행한 검사가 아니며, Mac의 표시 완료도 CPU 검사에서는 주입했다. 실제 GPU 인수는 남아 있다. 실패한 테스트 구성/SDK·링크 시도와 수정 후 결과는 새 사본으로 보존했다. [최종 체크포인트](../build/qa-game-ui-wire-20261201-v1/checkpoint-v1.json)에서 고정 입력·검사·교차 리뷰와 다음 작업을 연결한다.

현재 source의 파이프6/필수 기능은 보존된 구형 포함 helper/게임 템플릿과 일치하지 않는다. 공식 배포·포함 파일은 교체하지 않았다. 실제 Mac/Windows GUI·GPU·포인터/IME·장치 오류·완성 앱/내보낸 게임·게시자 서명과 공증은 미검증이다.


## UI 전용 컴파일과 세계 규칙 호환 · 2026년 12월 1일

검토 경로는 적용 화면의 버튼 행동 → 공개 참조 검증 → 프리팹/공용 함수의 도달성 및 모델 에셋 수집 → private spawnProgram 변환 → 내부 행동3/별도 UI 행동 표 → 실제 JS 검증 → UI 초기화/클릭 → 생성·방문 저장/복원이다. [Go 독립 리뷰](../build/qa-game-ui-compile-20261201-v1/review/go-after-v1/report.json)는 기존 무UI 출력과 저장 원본·실패 시 무변경·배포 사본의 깊은 복사·함수 사용처·합산 한도를 확인했다. 기존의 모든 공용 함수 수집 정책은 유지하며 UI 시작점과 중첩 생성의 누락을 보완했다.

[실행 문맥 독립 리뷰](../build/qa-game-ui-compile-20261201-v1/review/js-context-after-v1/report.json)는 UI7의 함수/분기/대기/작업 전파와 세계1/2·프리팹7 문맥 격리를 확인했다. [동일 회귀의 이전 코드9실패/3통과 → 수정 후 관련84통과](../build/qa-game-ui-compile-20261201-v1/js/run-v2/report.json)를 보존했다. 함수 검증 fixture에 공용 함수 목록을 누락한 첫 실패는 테스트 수정으로 분류한다. 새로운 actor 문맥이나 방문 저장 필드를 추가하지 않고, 보관 중인 실행 frame에 행동 버전을 유지한다.

[컴파일 자료·바인딩·실제 VM 독립 리뷰](../build/qa-game-ui-compile-20261201-v1/review/root-after-v1/report.json)는 legacy 세계를 public 문법으로, 낮춘 공용 함수/프로그램/UI를 별도 runtime7 문법으로 검증하는 경계와컴파일 행동 표 최대512개 항목을128개 세계 규칙 한도로 잘못 제한하지 않는 배치 검증을 대조했다. 화면/버튼 쌍의 정확한 일치, 누락/중복/다른 레벨/intent 연결 거절, 시작 전 오류와 원본 보존을 확인했다. UI1 title fixture의 역할 불일치는 실행 전에 수정했다. 기존 unsupported-version3 기대는 새 CPU 계약에 맞춰4로 갱신했으며 wire5의3 거절 검사는 유지했다.

[고정565입력의 전체 CPU 검사](../build/qa-game-ui-compile-20261201-v1/cpu/run-v1/report.json)는 Node375·Go gameplayer1206·vet와 실제 Go 컴파일 산출/seed → Goja/Cannon의5시나리오+상위검사1을 통과했다. [Go 대상 일반/race30개씩](../build/qa-game-ui-compile-20261201-v1/go/run-v2/report.json)은 별도 입력으로 고정했다. 첫 Go 회귀의 canonical JSON 키 순서 기대 오류도 원로그를 보존하고 같은 소비자 정규화 방식으로 재검증했다. gameplayer의 제외7개는 credential/Ollama2와 player 비지원 내보내기5이며 테스트 없는2패키지는 별도다. 전체 편집기 race나 새 배포 게임 검사로 확대하지 않는다.

[체크포인트](../build/qa-game-ui-compile-20261201-v1/checkpoint-v1.json)에 소스·검사·검토 범위를 고정한다. 이번에는 native 소스와 helper/템플릿·공식 배포물을 바꾸지 않았다. 기존 포함 파일은 새 Go/JS 소스와 일치하는 배포물이 아니다. 실제 wire6/호스트·UI frame/ACK·구형 장면의 자원 준비·native 표시/입력·버튼 폼/AI·새 배포/실기기 검증이 남아 있어 프로젝트13 실행 제한은 유지한다.

## UI2 버튼 데이터·방문 실행기·네이티브 합성 기반 · 2026년 12월 1일

검토 범위는 UI2 strict decode → 화면 단위 명시 승격 → 공개 참조/실제 변수 슬롯 검증 → 저장/영수증/복사/undo → 분리 Goja 미리보기, 공통 UI 방문 모듈의 시작/행동/입력/응답, 기존 캔버스와 새 borrowed pass의 GPU 예약·완료·퇴역이다. [Go 독립 리뷰](../build/qa-game-ui-runtime-20261201-v1/implementation-v1/review/go-after-v1/report.json)는 작성자와 다른 검토자가11파일을 확인했다. 행동의 UI-only 도달성 컴파일, 별도 행동7 실행 문맥, 사용처 표시와 실제 UI wire는 아직 연결하지 않았음을 구분한다.

[JS 독립 리뷰](../build/qa-game-ui-runtime-20261201-v1/implementation-v1/review/js-after-v1/report.json)의6개 발견사항을 반영했다. UI dispatch에서 새 task/prefab start가 실행되지 않도록 실제 세계 tick까지 보관하고, 취소된 resume가2,048 예산을 소모하며 쌓이지 않도록 보관 전에 폐기했다. frame 생성의 행동 깊은 복사를 없애고 사전 검증한 projection 전용 트리를 유지한다. 잘못된 carried binding은 시작 규칙 전에 거절한다. 오류 문자열은 Unicode scalar 단위로 제한하며, 합법적인 `__proto__` 이미지 ID를 own-key로 복사한다. [RT01/02 수정 전 재현](../build/qa-game-ui-runtime-20261201-v1/implementation-v1/js/review-run-v2/report.json), [RT04/05 수정 전 재현](../build/qa-game-ui-runtime-20261201-v1/implementation-v1/cpu-final-v1/report.json), [RT06 수정 전 재현](../build/qa-game-ui-runtime-20261201-v1/implementation-v1/review/rt06-red-v1/report.json)을 보존했고 [같은 RT06 및 최종 전체 Node356·Go UI/Goja279](../build/qa-game-ui-runtime-20261201-v1/implementation-v1/cpu-delta-v2/report.json)는 모두 통과했다. projector 원본/출력 격리와2200회 task 교체/취소도 포함한다.

검증 입력별 범위는 분리한다. [앞선 전체 CPU 고정 입력](../build/qa-game-ui-runtime-20261201-v1/implementation-v1/cpu-final-v1/report.json)은 Node355·전체 Go gameplayer1172·vet PASS다. [Go 소유11파일의 일반/race274씩](../build/qa-game-ui-runtime-20261201-v1/implementation-v1/go/run-v2/report.json)은 해당 데이터/저장 입력이며 이후 layout 변경을 포함한 전체 편집기 race로 확대하지 않는다. 전체 gameplayer의 실행 검사 제외는 실제 자격 증명/Ollama2개와 플레이어에서 제공하지 않는 내보내기5개이며, 테스트 없는2개 패키지 보고도 별도다. [실제 Goja Unicode 처리→strict PayloadJSON](../build/qa-game-ui-runtime-20261201-v1/implementation-v1/goja-unicode-v1/report.json)을 통과했고 최종279개 대상 검사에서 확장된 VM 검사를 다시 실행했다.

[Mac 교차 리뷰](../build/qa-game-ui-runtime-20261201-v1/implementation-v1/review/mac-after-v1/report.json)와 [Windows 교차 리뷰](../build/qa-game-ui-runtime-20261201-v1/implementation-v1/review/windows-after-v1/report.json)는 정적 ledger 종료 수명, CPU 결과/예외 중 admission 소유, 부분 GL 업로드 추적, 삭제/context 복원 실패의 조기 환불, 실제 미발행 완료 번호와 Ready 게시를 검토했다. [Windows 실제 구형 completion helper의 실패→수정39검사](../build/qa-game-ui-runtime-20261201-v1/implementation-v1/windows/run-v4/report.json)를 보존한다. 마지막 texture 참조를 먼저 해제한 뒤 budget을 반환하는 보완은 [Mac 최종 addendum](../build/qa-game-ui-runtime-20261201-v1/implementation-v1/review/mac-after-v1/dealloc-full-link-v2.json)과 [Windows 최종 addendum](../build/qa-game-ui-runtime-20261201-v1/implementation-v1/review/windows-after-v1/close-full-link-v2.json)에서 현재 소스·실제 전체 링크와 함께 확인했다.

[Mac private helper](../build/qa-game-ui-runtime-20261201-v1/native-helper-static-v2/mac/report.json)는93입력/86TU·Universal 링크·로컬 서명 검사를 통과했다. [Windows private helper](../build/qa-game-ui-runtime-20261201-v1/implementation-v1/native-helper-static-v2/windows/report.json)는77입력·x64/ARM64 링크·PE/GUI/import/font 검사를 통과했다. 기존 배포와 개발본 포함 파일은 교체하지 않았다. CPU88개(Mac budget38/resource13/editor37), Windows paint77/multiple screens25/lifetime39 및 대상 컴파일은 실제 GPU 인수와 구별한다. 첫 Windows 정확한32MiB fixture의 소수 배율 경계 추가 tile, 최신 layout 핀 변화로 실행 전 거절된 중간 시도도 원기록을 보존했다.

[최종 체크포인트](../build/qa-game-ui-runtime-20261201-v1/implementation-v1/checkpoint-v1.json)에 현재 소스와 입력별 검사·리뷰를 연결했다. 남은 검증은 버튼 작성/AI, compiler·wire/host·viewport·owner별 CPU scheduler의 실제 연결, 지원 GPU/OS·포인터/IME·장치 오류·완성 앱/내보낸 게임이다. 실패 visit은 host 오류/중지/새 세션 경로로 복구해야 하며 같은 부분 변경을 다시 실행하지 않는다. 새 모듈·CPU·helper 정적 결과만으로 프로젝트13 플레이/내보내기 제한을 해제하지 않는다.

## 캔버스 직접 조작과 지역 이력 · 2026년 12월 1일

검토 경로는 같은 화면의 실제 GPU Ready → 편집 선택/포인터 캡처 → 시작 snapshot 기반 안내선 → release의 완성 후보 → 현재 초안/수정 번호 확인 → 폼·트리 재생성 → 같은 비동기 미리보기와 기존 화면 저장/영수증이다. 게임 hitTest와 편집 선택, 준비 상태와 Ready, 미적용 초안과 저장본을 구분했다. root·flow·분수 scale/pivot·clip·취소·모달/초점/세대 교체·지연 응답을 검토한다.

[공통 코드 독립 리뷰](../build/qa-game-ui-interaction-20261201-v1/review/shared-after-v1/report.json)와 [CPU172개·실제 JS 후보16개](../build/qa-game-ui-interaction-20261201-v1/shared-run-v2/report.json)를 확인했다. 처음 예외 검사가 내부 assertion까지 catch하던 문제를 명시적 rejected flag와 기존 installed/selected/snapshot 보존 검사로 고쳤다. 원본 v1 기록은 보존하며 v2를 최신 검사 근거로 사용한다. 이 검사에는 실제 OS 포인터·GPU·저장 파일 쓰기가 포함되지 않는다.

Mac의 미저장 새 화면 삭제 후 오래된 projection 잔류, 일반 submit의 자기 화면 저장 이력 초기화, 같은 physical 크기의 DPI/논리 크기 변경, 무변경 폼 적용의 불필요한 초기화를 보완했다. 실제 Studio의 CmdZ 메뉴 target에서 캔버스 초점 경로를 먼저 처리해 프로젝트 undo로 새지 않도록 연결했다. Windows의 명시 Undo/Redo 명령은 일반 command의 선행 cancel 때문에 활성 조작 여부를 잃던 경계를 수정했다. 버튼·접근성 명령·키보드를 같은 production helper로 먼저 보내고 활성 드래그는 취소만 하며 초안과 이력 위치를 유지한다. 같은 조건의8개 추가 회귀와 두 번째 요청의 실제 지역 이력 적용을 확인했다. [Mac 독립 리뷰](../build/qa-game-ui-interaction-20261201-v1/review/mac-after-v1/report.json)는37개 CPU와20개·수정 후6개 대상 컴파일, [Windows 독립 리뷰](../build/qa-game-ui-interaction-20261201-v1/review/windows-after-v1/report.json)는57개 CPU·기존110개 작성/22개 게시 상태와12개·수정 후4개 대상 컴파일 근거를 대조했다. 실제 OS 포인터를 실행한 회귀와 구분한다.

새 표시/입력 제약은 양쪽 진입 안내·앱 내부 도움말·HTML 설명서·계약에 맞춘다. 원본 프로젝트/PNG·기존 형식·플레이/내보내기 제한은 그대로다. 실제 AppKit/Win32 조작·GPU·Windows/Intel Mac 실행, 새 완성 앱/게임 배포는 미검증이다. 자동 CPU 성공을 해당 환경의 인수로 확대하지 않는다. [최종545소스 체크포인트](../build/qa-game-ui-interaction-20261201-v1/checkpoint-v1.json)와 [private helper 정적 대조](../build/qa-game-ui-interaction-20261201-v1/native-helper-review-v1.json)에 Mac Universal/Windows x64·ARM64 전체 링크와 빌드 입력144개·산출물3개 일치를 남겼다. helper 실행·완성 앱/게임 빌드는 하지 않았으며, [보존 검사](../build/qa-game-ui-interaction-20261201-v1/preservation-final-v1.json)의 기존 파일·포함20·앞선513/536동결소스·문서/후보는 그대로다.

## 네이티브 GPU 미리보기 · 소스와 CPU 검토 · 2026년 12월 1일

검토 경로는 실제 Designer 미리보기 요청/불변 PNG 사본 → 공통 JS projection → C++ 그리기 계획/PNG 변환 → CoreText/DirectWrite 타일 → Metal/OpenGL/D3D11 업로드·첫 프레임 완료 → 게시/교체/닫기다. 저장 자료·플레이 상태는 이 표시 과정에서 바꾸지 않는다. CPU 준비 하나/최신 대기 하나, 세대·실제 backend·초안/프로젝트 수정 번호, 자원 예산·부분 실패·이전 창의 자원 회수까지 확인했다. 전체 앱/게임 실행 인수와는 구분한다.

[공통 독립 리뷰](../build/qa-game-ui-canvas-20261201-v1/review/shared-after-v2/report.json)는 잘못된0/넘침 크기 검증, 텍스트 coverage, 큰16비트 PNG 준비 메모리 오류의 수정과 같은 재현의 통과를 대조했다. [최종 공통 CPU77개](../build/qa-game-ui-canvas-20261201-v1/shared-run-v4/report.json)는 실제 JS→그리기 계획/PNG, 공유 이미지·cover UV·패딩 예산을 포함한다. stretch는 수동 projection 검사, 정확32MiB는 CPU 준비 단계 경계다. 실제 GPU 할당 성공을 입증한 것은 아니다. 이전 실패와 메모리 계상 조사 기록은 보존한다.

[Mac 교차 리뷰](../build/qa-game-ui-canvas-20261201-v1/review/mac-after-v1/report.json)는 부분 업로드의 선행 예산 계상·자원 회수, 완료를 확인한 오류의 명시 재시도 경로를 확인했다. 실제 CoreText에서 색상 이모지가 글자색 규칙을 우회하던 오류는 흰색 alpha coverage로 바꿔 같은 입력을 재검사했다. [Mac 최종 CPU/컴파일](../build/qa-game-ui-canvas-20261201-v1/mac/final-v1/report.json)은30개 CPU와16개 대상 컴파일, 이후 수명 변경은4개 추가 컴파일이다. 최신 버튼 안내는 [v3 체크포인트](../build/qa-game-ui-canvas-20261201-v1/mac/author-checkpoint-v3/report.json)에 별도 기록한다.

[Windows 교차 리뷰](../build/qa-game-ui-canvas-20261201-v1/review/windows-after-v1/report.json)에서는 같은 projectRevision에서 backend 변경이 다음 preview 때 되돌아가던 경로와 업로드만 끝나면 Ready가 되던 경로를 보완했다. 실제 첫 draw/present의 완료를 확인한 뒤 안내·덮개를 전환한다. 부모 창의 직접 파괴 시 덮개 HWND를 정리하는 보완과 최신 대상 검사까지 대조했다. CPU22개·16개 대상 컴파일, 두 차례 수정 후4개 추가 컴파일을 통과했다. 실제 Win32 창·DirectWrite·D3D/GL 실행은 하지 않았다.

전체 Mac helper 링크에서 Objective-C++로 바꾼 캔버스의 VRColor 호출이 C++ 심벌로 해석되는 결함을 추가 발견했다. 같은 sRGB 배경색의 NSColor 호출로 바꾸고 [독립 변경 리뷰](../build/qa-game-ui-canvas-20261201-v1/review/mac-after-v1/linkage-v4.json)를 마쳤다. 실패한 첫 전체 링크 로그를 보존하고 새 사본의 같은 build script로 재검사해 통과했다.

제3자 PNG 코드는 고정 LodePNG 소스·버전·SHA와 라이선스를 함께 보관하고 빌드에는 공통 wrapper만 한 번 포함한다. Windows/Mac의 PNG 색 관리 차이는 공통 디코더로 통일하며 파일의 프로파일 색 보정은 적용하지 않는다. 기존 Go/JS 런타임과 형식13 실행/내보내기 제한은 변경하지 않았다. 이번 native 변경을 앞선 작성 단계의 전체 Go 회귀 성공과 혼동하지 않는다. 실제 GUI/GPU·Windows/Intel Mac·장치 오류·IME와 완성 앱/게임 배포는 미검증이다. [최종 체크포인트](../build/qa-game-ui-canvas-20261201-v1/checkpoint-v1.json)에536소스와 근거를 연결했다. 별도 Mac Universal·Windows x64/ARM64 helper의 전체 링크, 서명/PE·글꼴 정적 검사는 통과했고 [작성자 외 입력·산출물 대조](../build/qa-game-ui-canvas-20261201-v1/native-helper-review-v1.json)는 빌드 입력140개와 helper3개를 확인했다. [최종 보존 검사](../build/qa-game-ui-canvas-20261201-v1/preservation-final-v1.json)의 기존12,476파일·포함20파일·앞선 동결513소스는 그대로다. 새 helper는 QA 사본에만 있으며 완성 호스트·앱·게임 패키지는 다시 만들지 않았다.

## 네이티브 게임 UI 작성·PNG·초안 연결 · 2026년 12월 1일

변경 범위는 별도 `build/workspaces/game-ui`의 화면/이미지 명령·초안 미리보기·공개 바인딩 목록, AppKit/Win32 작성 폼과 통신 응답, 개발 도움말이다. 실제 desktop 진입 → 엄격한 요청/수정 번호 → 후보 복사/프로젝트 전체 검증 → 파일 저장 → 상태/영수증 → 초안 확정의 흐름을 검토했다. 저장 실패·오래된 요청·미리보기 실패·undo/외부 상태·연결 단절에서 원본과 미적용 편집을 보존하며, 무변경 저장은 이력을 늘리지 않는다. PNG는 일반 파일 여부·열린 파일 동일성·크기·실제 형식·참조를 확인하고 원본 파일은 변경하지 않는다. [호스트 독립 리뷰](../build/qa-game-ui-authoring-20261201-v1/review/host-after-v1/report.json)와 [Go 검사](../build/qa-game-ui-authoring-20261201-v1/go-tests-v1/report.json)에 경로와 원로그를 남긴다.

발견·조치는 다음과 같다. Mac의 modal 숫자 직렬화를 JSON boolean으로 고쳐 실제 Go 소비자의 같은 decode/저장 검사에서 RED→GREEN을 확인했다. Windows는 padding을 왼쪽·위·오른쪽·아래 순서로 맞추고, 수정하지 않은 최대 정밀도 숫자·NUL 포함 문자열을 보존했으며 80자 이름 복제의 길이 초과를 막았다. 미리보기 strict notice의 요청 연결과 오래된 성공 표시도 수정했다. 두 플랫폼의 기본값 4화면/20노드를 정규화해 [동일성](../build/qa-game-ui-authoring-20261201-v1/native-default-parity-v1/report.json)을 대조하고 각각 실제 호스트 저장·재열기를 통과했다.

양쪽 native transport가 `gameUIPreview`/`gameUIImage`를 알 수 없는 응답으로 거절하던 실제 진입 경계를 수정했다. 허용 종류 두 개만 추가하고 envelope·세션·순서·크기·큐·프레임 병합 검사는 유지했다. [Mac 실제 파이프 회귀](../build/qa-game-ui-authoring-20261201-v1/mac-transport-v1/green/report.json)는 이전 소스의 같은 응답 실패 재현 뒤 Foundation52개 PASS다. [Windows 검사](../build/qa-game-ui-authoring-20261201-v1/windows-transport-ui-v1/report.json)는 실제 transport/harness 2아키텍처6개 컴파일과 Python 문법 검사이며, 추가 FIFO/본문/unknown 시나리오의 Win32 실행은 하지 않았다.

계층 깊이16 아래에서 Add가 잘못된17단계 초안을 만들던 양쪽 경계도 고쳤다. 추가/부모 변경은 하위 트리를 포함한 깊이를 검사하고 실패 시 초안을 유지한다. Mac의 동일 Foundation 회귀는 수정 전 실패→수정 후175개 PASS, 영향3TU×2아키텍처 컴파일을 통과했으며 [작성자 외 깊이 변경 리뷰](../build/qa-game-ui-authoring-20261201-v1/review/mac-depth-after-v1/report.json)를 마쳤다. Windows [최종 모델110개와 Designer2아키텍처](../build/qa-game-ui-authoring-20261201-v1/windows-authoring-v5/report.json)도 같은 추가 회귀의 실패→성공을 보존한다. 공통 속성 폼 영향22개 컴파일은 앞선 v4에 고정되어 있다.

Go 대상 일반/race 각각 상위47개·하위 포함236개 및3패키지 vet, Windows Go amd64/arm64 컴파일을 통과했다. [전체 Go 회귀](../build/qa-game-ui-authoring-20261201-v1/full-go-v1/report.json)는 gameplayer1128개·race1138개(하위 포함)와 go vet PASS다. race는 실제 자격 증명/Ollama2개만, gameplayer는 이2개와 플레이어에서 제공하지 않는 내보내기5개만 제외했다. Go/실행 웹 입력은 고정495사본에서 검사했고, 최종513소스와의 차이는 native 추가/수정 및 계약/도움말 문구로 구분했다. 새 GUI/GPU 또는 재빌드한 배포물 검증으로 확대하지 않는다. [Mac 최종 리뷰](../build/qa-game-ui-authoring-20261201-v1/review/mac-after-v1/report.json)·[Windows 최종 리뷰](../build/qa-game-ui-authoring-20261201-v1/review/windows-after-v1/report.json)는 해당 경로의 미해결 소스 결함 없이 범위별 검증을 확인했다. 새 프로젝트13을 실행할 게임 UI/GPU 경로는 아직 없으며 플레이/HTML/네이티브 내보내기 거절을 유지한다. CPU 모델·Foundation 통신·컴파일 검사를 실제 GUI/GPU/IME/지원 기기 검사로 확대하지 않는다.

[보존 기록](../build/qa-game-ui-authoring-20261201-v1/preservation-v1.json)은 이전12,476파일과 포함20파일 불변을 확인한다. 원래 Windows/Mac 실패·컴파일 도구 설정 오류·수정 전 자료도 별도 QA에 남겼다. 새 source로 helper/앱/게임을 링크하거나 공식 배포를 교체하지 않았으므로, 보존한 실행 파일이 이번 작성 기능을 포함한다거나 최종 source와 일치한다고 표시하지 않는다.

## 게임 UI 저장·분리 작업·미리보기 통합 · 2026년 12월 1일

`gameUISet`의 엄격한 패킷·수정 번호 → 복사/전체 검증 → 파일 저장 → 상태/이력 확정, 일반 장면/AI 변경의 UI 보존, 참조 삭제 거절, 형식13 실행/출력 제한을 추적했다. `gameUIProjection`은 실제 별도 작업 프로세스의 Goja와 같은 JS 배치를 사용하며 요청/이미지 메타데이터/변수와 결과를 검증한다. 비동기 desktop 미리보기는 실행 중 하나·최신 대기 하나로 제한하고 세대·ID·수정 번호를 검사하며 저장과 종료에서 취소·회수한다. [최종 독립 통합 리뷰](../build/qa-game-ui-integration-20261201-v1/review/final-v2/report.json)에 source와 원로그를 연결한다.

발견·조치는 작성13의 기존 plan/mesh 거절을 작성용 최대13/게임용 최대12로 분리, null 좌표가0으로 읽히던 결과 검증 수정, UI13에서 네이티브 내보내기를 추천하던 양쪽 HTML 진입점 수정이다. 지원 필드가 없는 구형 state의 동작과 프로젝트12의 네이티브 추천을 유지한다. [job 교차 리뷰](../build/qa-game-ui-integration-20261201-v1/review/job-after-v1/report.json)와 [native 교차 리뷰](../build/qa-game-ui-integration-20261201-v1/review/native-entry-after-v1/report.json)는 관련 진입/취소/오류·원본 보존을 대조했다.

[검증 체크포인트](../build/qa-game-ui-integration-20261201-v1/checkpoint-v1.json): 대상 Go 일반/race 각각197개, 영향받는3패키지 vet, 전체 Node335개 통과. Go는 freeze-v2, Node는 freeze-v3이며 차이는 작성13 허용에 맞춘 Node 테스트 한 파일뿐이고 제품 Go/web/native/fixture는 같다. C++44·Foundation45 정책 검사와 Mac 변경3소스의 두 아키텍처·Windows main의 x64/ARM64 컴파일도 통과했다. 실제 desktop pipe의 open13/mesh/preview/commit/undo/stale 복구/대기 작업 중 quit를 검사했으며 모든 Go 검사나 GUI/GPU 인수는 아니다.

실패 기록을 보존한다. 초기 desktop unknown-field fixture가 잘못된 중첩 위치에 필드를 넣은 문제, native 검사 SDK 경로 누락, Node의 구형 ‘미래13 거절’ 기대를 제품 오류와 구분했다. 첫 race의 quit ClosedPipe 실패는 당시 호스트 반환 오류가 기록되지 않아 원인을 확정하지 않는다. undo mesh 완료 대기·비차단 유휴 슬롯 확인으로 종료 fixture를 보완한 뒤 단일/묶음 race가 통과했다. 종료 시 호스트 nil 반환과 회수 제한을 유지했고 제품 시간 제한은 바꾸지 않았다.

[보존 확인](../build/qa-game-ui-integration-20261201-v1/preservation-final-v1.json): 이전 파일12,476개와 포함20개 불변, 현재와 고정485소스 일치. 새 native 소스는 컴파일만 했으므로 포함 helper를 새 소스와 일치하는 실행 파일이라고 표시하지 않는다. 새 패키지·전체 Go 회귀·실제 작성 UI/GPU·지원 기기·AI UI·최종 게임 인수는 남아 있다.

## 남은 작업 문서의 구현·검증 경계 확인 · 2026년 11월 25일

이번 사용자 요청의 변경 범위는 README·로드맵·남은 작업 목록·리뷰 기록이다. 공식 제품 소스·실행 파일·기존 패키지는 이 문서 변경으로 수정하지 않았다. 별도로 진행 중인 `build/workspaces/game-ui`의 모델/PNG/참조/버전·저장 연결과 JS 배치 초안을 확인해 UI-01·02의 상태를 ‘진행 중’으로 반영했다. 제작 화면·실행·배포가 완성된 것으로 표시하지 않는다.

[Go 단위 검사](../build/qa-game-ui-foundation-20261125-v1/go-model-v4/report.json) 113개(하위 포함)와 [Node 단위 검사](../build/qa-game-ui-foundation-20261125-v1/js-layout-unit-v1/report.json) 22개는 각 단위의 CPU 근거다. 첫 Go 컴파일 실패는 기존 `MarshalJSON` 재사용으로 수정했다. 후속 검토에서 발견한 프리팹 비공개 내부 변수의 UI 바인딩 허용은 공개 작성 선언으로 검증 경계를 옮겨 수정 전 실패·수정 후 같은 재현을 확인했다. 변경 명령→프로젝트 저장/되돌리기→플레이/내보내기 제한의 실제 통합 경로와 Goja·UI·GPU·지원 실기기는 아직 인수하지 않았다. 개별 코드 교차 검토와 전체 통합 검토를 문서 리뷰의 통과로 대신하지 않는다.

문서 대조는 103개 작업의 ID·상태·우선순위·링크와 과거 기록 보존을 확인한다. 제품 코드를 바꾸는 검사가 아니므로 문서 갱신만을 위해 전체 제품 회귀나 GUI를 다시 실행하지 않는다. 현재 진행 소스와 일치하는 신규 UI 지원 실행 파일도 만들지 않았다.

후속 [Go 모델 교차 리뷰](../build/qa-game-ui-foundation-20261125-v1/go-model-independent-review-v1/report.json)와 [JS 배치 교차 리뷰](../build/qa-game-ui-foundation-20261125-v1/js-layout-independent-review-v1/report.json)는 각 단위에서 PASS이며 위 통합 미검증 범위는 유지한다. 이번 문서의 목표·제약·실제 상태 대조는 [별도 기획 리뷰](../build/qa-remaining-work-20261125-02/independent-review-v1/report.json)에 기록한다.

## 수정 패키지·실제 게임 CPU 인수·전체 회귀 · 2026년 11월 25일

[수정본 패키지](../build/qa-lifecycle-packaging/package-command-v2.json)는 462개 동결 소스 중 432개 빌드 입력과 생성 파일 14개를 연결해 17단계를 통과했다. [정적·보존 독립 감사](../build/qa-lifecycle-packaging/package-static-preservation-review-20261125-v1/report.json)에서 소스·새 helper·세 게임 템플릿·편집기·라이선스·체크섬 및 기존 증거의 보존을 확인했다. [실제 세 대상 내보내기와 Mac 게임 CPU 인수](../build/qa-lifecycle-packaging/exports-cpu-v3/report.json) 및 [독립 리뷰](../build/qa-lifecycle-packaging/export-player-independent-review-20261125-v1/report.json)는 두 번의 A→B→A→B→A, 서로 다른 재시작 세션, 생성 전용 에셋·독립 상태·외부 변수/신호·nullable 반환·삭제 참조·저장 거절·자식 종료를 확인했다. 기존 실패 패키지를 덮어쓰지 않고 새 사본으로 같은 시나리오를 재검사했다.

[이번 전체 CPU 회귀](../build/qa-lifecycle-packaging/regression-runs/package2-final-v1/report.json)는 동결 소스 462개를 기준으로 빌드한 사본에서 Node **312개**, Go race **903개**, gameplayer **893개**(Go 하위 검사 포함), Python 계약 **10개**·패키징 **16개**와 go vet를 통과했다. 필수 Go 80개·Node 162개·Python 26개의 누락·추가 건너뜀·캐시 결과는 없고 검사 전후 소스·생성 파일·패키지는 같았다. 편집기 race의 네이티브 내보내기 5개는 모두 PASS이며 실제 자격 증명/Ollama 2개만 제외했다. gameplayer는 이 2개와 해당 실행기에서 지원하지 않는 내보내기 5개를 제외했다. 이전 소스 455개의 7/7 제외와 구분한다. 여섯 검사군은 순차 실행하고 race는 패키지 동시 실행 수 1을 사용했으며 제품 시간 제한·검사 판정은 바꾸지 않았다.

원로그·필수 검사·전후 입력과 보존 결과는 [독립 회귀 증거 검토](../build/qa-lifecycle-packaging/regression-evidence-review-20261125-v1/report.json)에 기록한다. 이 결과는 미배포 `package-v2`의 CPU·정적 인수다. 준비 응답은 검사기가 대신 보내며 실제 작성 UI·GPU·Windows/Intel Mac 실행, 실제 AI 제공자, Apple 공증·Windows 게시자 서명과 공식 배포는 남아 있다. 개발 표기 1.15.0 build 16은 빌드 기록과 Mac plist 기준이며 Windows 파일 속성의 VERSIONINFO는 기존 값이다. 버전 정보 동기화·예제 갱신·공개 배포 마감은 BUILD-02·05에 남긴다. CORE-06·BUILD-05와 전체 103개 작업의 86/14/3 상태는 유지한다.

## 레벨 재방문 검증 · 소스 수정·대상 회귀 완료 · 2026년 11월 25일

**레벨 재방문 검증 수정 · 2026년 11월 25일:** 실제 편집기·게임 플레이어·테스트가 같은 검증 설정을 사용하도록 연결하고, 새 실행 상태와 구형 작성 자료의 검증 경계를 수정했다. [작성자 보고서](../build/qa-lifecycle-packaging/playback-fix-author-20261125-v1/report.json)의 최종 소스 462개에서 [일반 검사](../build/qa-lifecycle-packaging/playback-fix-cpu-20261125-v2/report.json)와 [race 검사](../build/qa-lifecycle-packaging/playback-fix-race-20261125-v2/report.json)는 각각 상위 8개·하위 포함 29개 PASS, 실패·건너뜀 0이다. 실제 엔진 자식의 레벨 왕복·재시작, 잘못된 복원 상태 거절, 구형 행동 1~6 호환성을 확인했다. [독립 코드·계약 리뷰](../build/qa-lifecycle-packaging/playback-validation-independent-review-20261125-v1/report.json)는 최종 소스·원로그·기존 검증 보존과 포함 파일 20개 불변을 대조했다. **이 소스 수정 시점에는 새 패키지·같은 실제 내보낸 게임의 인수·현재 소스 전체 회귀를 아직 실행하지 않았다.** 이후 완료한 CPU·정적 인수와 남은 실기기·공개 배포 범위는 위 최신 기록을 따른다. 첫 패키지의 실패 기록은 보존하고 CORE-06·BUILD-05 및 전체 103개 작업 상태는 올리지 않는다.

## 네이티브 패키징 연결 · 구현·검토 중 · 2026년 11월 20일

**첫 실제 패키지 인수 당시 · 실행 실패 기록:** [새 패키지의 정적 검증](../build/qa-lifecycle-packaging/package-independent-review-v1.json)은 소스 460개 중 빌드 입력 430개, 세 플랫폼 편집기/템플릿, 서명·파일·포함 바이트 검사를 통과했다. 세 대상의 실제 내보내기와 같은 게임 데이터·Mac 서명도 확인했다. 그러나 [내보낸 Mac 게임의 실제 CPU 실행](../build/qa-lifecycle-packaging/exports-cpu-v2/report.json)은 레벨 왕복의 방문 상태 검사에서 멈췄다. 실제 앱에 있는 `ValidateContext`가 앞선 테스트 호스트에는 빠져 있었고, 실제 검증기가 새 프리팹 실행 상태를 구형 상태로 읽는 경계 문제를 발견했다. 앞선 자동 검사와 정적 빌드 PASS는 보존하되 제품 인수 성공으로 올리지 않는다. 이후 위 11월 25일 기록에서 같은 실제 검증 경로의 소스 수정·대상 회귀를 통과했다. 당시 남아 있던 수정본의 소스 동결·새 패키지·같은 내보내기/왕복 검사는 이후 위 최신 CPU 인수에서 완료했다. 첫 검사 도구의 Windows footer 1바이트 계산 오류는 [별도 감사](../build/qa-lifecycle-packaging/export-driver-footer-review-windows-v2.json)로 수정·구분했으며 제품 실패를 감추지 않는다.

실제 helper 포함 → gameplayer 빌드 → 세 템플릿 계약/체크섬 → editor 포함 → 내보내기 → 실제 CPU 플레이어의 자료 흐름을 검토한다. 생성기와 Python 검증기가 같은 구형 값을 공유해 실제 Go 소비자와 불일치해도 기존 4개 검사가 통과하던 경로를 확인했다. Go 계약 도구와 소비자 검증을 연결하고, 신규 출력·물리 복사·입력 보존·실패 기록을 다루는 일괄 빌드 도구를 구현한다. 기존 공식/후보/검증 자료와 stage 포함 파일 20개는 바꾸지 않는다.

[새 기준선과 보호 범위](../build/qa-lifecycle-packaging/baseline-independent-review-v1.json)는 소스 455개·루트 문서 6개·보호 파일 4,012개이며, [배포 연결 계약](LIFECYCLE-CONTRACT.ko.md#일곱-번째-구현-빌드-입력과-네이티브-게임-배포의-일치)을 기준으로 구현 후 코드·기획 리뷰와 같은 경로 재현 결과를 추가한다.

실제 Go 소비자 계약을 사용하는 생성·검증 도구와 별도 물리 사본 패키징 도구의 소스 구현을 마쳤다. [계약 도구 검토·검사](../build/qa-lifecycle-packaging/contract-report-v1.json)는 Go 상위 6개/하위 포함 86개와 Python 10개를, [출력·실패 처리 검사](../build/qa-lifecycle-packaging/workflow-author-report-v1.json)는 16개를 통과했다. 독립 리뷰에서 발견한 미추적 포함 파일, viewer·라이선스 대조, 컴파일러 기록, 과거 산출물/현재 소비자 경계와 설명서의 낡은 직접 빌드 안내를 보완했다. 이 도구 검사를 마친 당시에는 세 플랫폼 실빌드·실제 게임 내보내기를 수행하지 않았다. 이후의 정적 빌드 성공과 실제 내보낸 게임의 실행 실패는 위 최신 인수 기록에 구분한다.

## 공개 제작·프리팹 컴파일 · 소스 리뷰·CPU 회귀 완료 · 2026년 11월 20일

공개 타입/정적 요구 기능 → 작성 자료 검증 → 도달 프로그램 컴파일 → 별도 엔진 자식 → 방문·게임 상태, AI 요청 생성 → 후보 승격 → 전체 프로젝트 검증, 네이티브 폼 → 적용·원본 입력 문맥을 교차 검토했다. [AI 독립 리뷰](../build/qa-lifecycle-authoring/root-ai-independent-review-windows-v1.json)와 [동일 재현 재검사](../build/qa-lifecycle-authoring/root-ai-v2/report.json)는 새 typed target에 구형 문자열을 허용하던 스키마 오류, 검증용 문맥이 결과 비교에 남던 오류를 수정한 상위 6개/하위 포함 14개 PASS다. 실제 제공자나 자격 증명은 사용하지 않았다.

[Go 컴파일·저장·실행 기록](../build/qa-lifecycle-authoring/mac-go-report-v3.json)과 [독립 리뷰](../build/qa-lifecycle-authoring/go-authoring-independent-review-windows-v2.json)는 생성 전용 정의·에셋의 도달 관계, 전역 actor 값의 레벨 왕복, 구형 행동 1~6 의미 보존과 원자적 편집 거절을 확인했다. 벡터를 읽다가 원본 JSON을 바꾸던 오류, nullable 재정의·입력 검증 누락, 색상만 적용해도 형식을 올리던 오류, 배치 인스턴스의 생성 참조가 사용처에서 빠지는 오류를 수정하고 같은 경로로 재검사했다. [JS 작성 검증](../build/qa-lifecycle-authoring/js-authoring-report-v2.json)·[교차 리뷰](../build/qa-lifecycle-authoring/js-independent-review-windows-v2.json)는 생략한 기본값을 저장에 추가하지 않는 규칙, 명시적인 프로젝트 문맥, 새 사용자 모드의 조작 액터 0개 허용과 구형 형식 경계를 대조했다.

Mac 폼 리뷰에서 데이터 없는 신호 연결 누락, 목적지 변경 후 관문 후보 미갱신, 프리팹 입력만 있을 때 조건 초기값 nil, actor 동등 비교의 첫 입력 선택 불가, 외부 actor 변수의 형식 승격 누락을 찾아 수정했다. 잘못된 XYZ를 임의로 정상화하지 않고 보존·명시적 초기화를 제공한다. [실제 Mac 검증 코어 CPU 검사](../build/qa-lifecycle-authoring/macos-core-report-v2.json)와 [독립 재현](../build/qa-lifecycle-authoring/macos-core-independent-review-root-v1.json)은 모의 카탈로그 51개·실제 호스트 카탈로그 52개를 ASan/UBSan으로 확인했고, [전체 Mac Universal 컴파일](../build/qa-lifecycle-authoring/macos-build-v1/report.json)은 현재 입력이 검사 중 바뀌지 않았음을 확인했다. Darwin에서 지원하지 않는 누수 검사 옵션으로 실행 전 실패한 시도도 보존했으며, 지원하는 설정으로 같은 CPU 검사를 통과했다. UI 창은 실행하지 않았다.

[Windows 결과](../build/qa-lifecycle-authoring/windows-authoring-report-v2.json)와 [독립 리뷰](../build/qa-lifecycle-authoring/windows-independent-review-qa-v3.json)는 실제 생산 검증 코드의 CPU 44검사와 실제 호스트 카탈로그, x64/ARM64 컴파일·기존 폼 검사 코드의 컴파일을 묶는다. 보호한 내장 helper·게임 템플릿과 공식 배포는 변경하지 않았다. 개별 결과를 실제 GUI/GPU·최종 게임 내보내기 성공으로 확대하지 않는다.

[Mac 폼 독립 리뷰](../build/qa-lifecycle-authoring/root-macos-ui-independent-review-windows-v1.json)는 원본 선택·입력 보존·삭제/활성·원본 사용처·HTML 진입 제약까지 실제 호출과 자료 흐름을 따라 대조했다. 위 개별 검사의 원로그·실패 시도는 보존하며 실제 GUI의 조작성·배치는 확인하지 않았다.

[첫 전체 회귀](../build/qa-lifecycle-authoring/runs/final/report.json)는 왕복 정밀 검사 한 건에서 40초 제한으로 실패했다. [실패 독립 감사](../build/qa-lifecycle-authoring/failure-audit-final-v1.json) 뒤 테스트의 전체 여정과 진행 중단 시간을 분리하고 방문별 진단을 추가했다. 제품 시간 제한·자료·결과 판정은 유지했다. [같은 race 재현](../build/qa-lifecycle-authoring/mac-go-race-harness-change-v1/report.json)에서 첫 B 준비 응답은 45.021초, 두 차례 왕복은 131.152초, 재시작까지 144.95초에 통과했다. [독립 검토](../build/qa-lifecycle-authoring/race-harness-independent-review-windows-v1.json)는 소스 455개 중 테스트 파일 하나만 달라졌음을 확인했다. 실패 기록을 성공으로 바꾸지 않고, 새 고정 소스의 전체 회귀를 별도로 실행한다.

[두 번째 전체 회귀의 실패 감사](../build/qa-lifecycle-authoring/failure-audit-final-v2.json)에서는 수정한 왕복 검사가 148.71초에 통과했으나 기존 액터 레지스트리 검사가 15초 VM 제한에 걸렸다. 이 검사의 자료·구현은 이전 단계와 같고, 이전 병렬 정밀 실행도 14.90초에 통과해 한도에 가까웠다. [기존 15초 그대로 단독 재현](../build/qa-lifecycle-authoring/mac-go-actor-isolated-v1/report.json)은 9.83초에 290개 스냅샷·전이·참조를 모두 대조했다. 해당 소스나 판정 기준은 바꾸지 않고, 이후 전체 검사에서는 다른 네 검사군이 끝난 다음 race 검사를 실행해 부하가 겹치지 않게 한다. 첫 두 실패의 원로그와 소스·검사 정의는 보존한다.

[최종 고정 소스 전체 회귀](../build/qa-lifecycle-authoring/runs/final-v3/report.json)에서 고정 소스 **455개**의 전체 자동 회귀는 Node **312개**, Go race **857개**, gameplayer **852개**(Go 하위 검사 포함), Python 계약 **4개**와 go vet를 통과했다. 필수 Go 71개·Node 162개·Python 4개의 누락·추가 건너뜀·캐시 결과는 없다. 각 Go 실행의 기존 제외 7개는 실제 자격 증명/Ollama 2개와 네이티브 내보내기 5개다. 개발 소스의 엔진 5와 보존한 엔진 3 템플릿이 달라 내보내기 성공으로 표시하지 않는다. gameplayer의 같은 내보내기 제외는 해당 실행기의 비지원이다. 원본·후보·공식 배포·이전 검증 파일 3,014개와 내장 helper/템플릿 20개는 보존했다. 실제 작성 UI·GPU·Windows/Intel 실기기·제공자·서명·새 템플릿/내보내기는 확인하지 않았다.

[독립 종결 점검](../build/qa-lifecycle-authoring/post-run-review-v3.json)은 원로그를 별도로 읽어 필수 검사와 기존 제외를 대조하고, 고정 소스·개별 CPU/컴파일 근거·두 실패 기록의 보존을 확인했다. [마감 도구 독립 리뷰](../build/qa-lifecycle-authoring/closing-tool-review-windows-v1.json)에서는 문서 크기 필드 비교, 기준선 지문, 기존 감사와 최종 근거의 해시 연결, 검증 조건이 꺼지는 Python 실행 방식 거절을 보완했다. 이 도구는 제품이나 검사를 다시 실행하지 않고 검토된 파일을 대조한다.

다음은 착수 당시 조사 범위다. 공개 행동 7과 내부 행동 7의 명시적 검증 경계, 프로젝트/장면 12의 읽기·저장·승격, 정적 프리팹 해결과 도달 프로그램/에셋 컴파일, 호스트의 전역 actor 값 보관을 실제 경로에서 추적한다. 기존 resolve/에셋 가지치기로 생성 전용 원본이 사라지는 경로와 compiled2 instances 때문에 구형 BehaviorState 읽기가 실패하는 경로를 발견했다. 별도 컴파일과 프로젝트 전체 타입 검증으로 연결하며 검증·조치는 구현 뒤 기록한다.

[착수 기준선](../build/qa-lifecycle-authoring/baseline.json)과 [준비 검토](../build/qa-lifecycle-authoring/baseline-parent-review.json)는 소스 439개·진행 문서 6개와 보호 파일 3,014개를 확인한다. 기존 내부 프로그램 전체 회귀는 해당 시점의 근거로 유지하며 새 제작 경로의 성공으로 표시하지 않는다. CORE-06과 103개 작업의 86/14/3 상태는 유지한다.

## 생성 프리팹의 비공개 실행 문맥 · 소스 검토 완료 · 2026년 11월 20일

별도 개발 소스의 compiled-v2 검증 → 엔진 자식 준비 → 단일 행동 실행기 → 물리·레지스트리·비공개 문맥의 준비/확정/복구 → 방문 저장·복원 → 호스트 프레임 전이를 따라 검토했다. 공개 프로젝트 11·행동 1~6은 유지하고 엔진 5로 구별한다. [root 검토](../build/qa-lifecycle-programs/root-code-review-v1.json), [실행기 교차 리뷰](../build/qa-lifecycle-programs/runtime-independent-review-mac-v2.json), [통신 교차 리뷰](../build/qa-lifecycle-programs/wire-review-windows-v2.json)에 검토 입력과 범위를 묶었다. root가 작성한 자료 검증은 [별도 검토자](../build/qa-lifecycle-programs/format-review-v3/report.json)가 확인했다.

생성 입력에서만 사용하는 값 없는 신호가 채널로 등록되지 않던 경로와 기존 `local:`·`binding:` 신호 이름을 잘못 거부하던 경로를 수정했다. 레지스트리만 복원해 비공개 소유권을 잃는 입력과 누락된 기본 상태·잘못된 once 규칙을 거부한다. 복원된 인스턴스 배열이 실행 순서를 바꾸지 않도록 생성 세대 오름차순을 요구하며 Go의 수정 전 실패와 수정 후 같은 재현을 보존했다. 삭제된 액터·외부 슬롯의 약한 참조는 다른 대상에 재연결하지 않고 유지한다.

자료 검증에서는 nullable 외부 부모를 항상 존재한다고 계산해 유효한 깊이 32를 거절하던 오류, 프로그램 원본에 숨은 포탈 목적지, 기본값을 채운 뒤 커지는 자료 크기를 보완했다. 호출자가 넘긴 프로그램 자료를 소유 복사하고 불변 AST를 공유한다. 세계 확정 전에 결과 대입·change/start 이벤트와 전체 후보 프레임의 예산을 함께 검사하며 오류 주입으로 물리·객체 세대·행동 상태·대기열의 복구를 확인했다. 이 프레임 검사는 현재 후보 비용이며 이후 모든 변수·물리 변화의 공간을 예약하는 보장은 아니다.

[형식 최종 14개 검사](../build/qa-lifecycle-programs/format-v4/report.json), [실제 Cannon 실행의 새 21개·기존 25개 검사](../build/qa-lifecycle-programs/runtime-report-windows-v1.json), [Goja 및 실제 별도 OS 프로세스 검사](../build/qa-lifecycle-programs/go-targeted-report-v2.json)를 확인했다. Go의 일부 앞선 묶음은 검사 중 다른 소스가 변했거나 전체 입력 해시가 없어 최종 소스 전체의 증거로 쓰지 않는다. fixture의 잘못된 함수 호출 scope 지정·JSON 키 순서 비교·상한 기대값·관문 모드 오류는 제품 결함과 구별해 원로그를 보존했다. [앞선 내부 프로그램 단계의 고정 소스 439개 전체 자동 회귀](../build/qa-lifecycle-programs/runs/final/report.json)는 Node **297개**, Go race **812개**, gameplayer **807개**(Go 하위 검사 포함), Python 계약 **4개**와 go vet를 통과했다. 새 필수 검사의 누락·건너뜀·캐시 결과는 없다. 각 Go 실행의 기존 제외 7개는 실제 자격 증명/Ollama 2개와 내보내기 5개다. race의 내보내기는 개발 소스 엔진 5와 보존한 엔진 3 템플릿의 불일치, gameplayer의 내보내기는 해당 실행기의 비지원으로 건너뛰었다. 이를 새 네이티브 게임 배포 성공으로 표시하지 않는다.

공식 1.13·후보 1.14·이전 검증 근거는 보존한다. 개발 소스 엔진 5와 보존한 엔진 3 게임 템플릿은 일치하지 않으며 새 네이티브 게임 내보내기 성공으로 표시하지 않는다. 공개 프리팹 컴파일·작성 폼·AI/저장·새 템플릿 및 실제 GUI/GPU·Windows/Intel 실기기 인수는 남아 있다.

## 그래픽 장치 복구와 게임 플레이어 중지 · 소스 검토·자동 검사 완료 · 2026년 11월 20일

플레이어의 허용 명령에 `stop`을 추가해 기존 `d.stop()`과 `state.playing=false`를 사용한다. 이전 형식 게임이나 초기 장치 오류처럼 수명 토큰이 없는 실패도 실행을 중지할 수 있으며 저장·편집 명령은 계속 거부한다. 복구 후 유휴 `ready`는 캐시 화면만 돌려주고, 실행 중 `ready`는 기존 엔진·카탈로그를 보존한다. 최초 `ready`의 게임 시작과 사용자의 `playGame` 재시작은 유지한다. 작성자 외 검토자가 이 진입 경로와 새 파이프 검사의 범위를 대조했다.

[호스트 검증 및 실행 자료 연결](../build/qa-lifecycle-render/host-closing/recovery-final-v1/report.json)은 184개 입력으로 만든 편집기·gameplayer와 여섯 검사 묶음의 원로그·fixture·실행 파일을 연결한다. 새 플레이어 검사는 실제 `ReadProject`와 자식 엔진으로 준비 실패·오래된 ACK·중지·유휴/실행 중 재동기화·수동 재시작·게시 후 실패·저장 거절·패키지 불변을 확인했다. 첫 테스트가 프로젝트 형식 3에 장면 형식 3을 잘못 사용한 실패는 보존했고, 유효한 장면 2로 고친 뒤 같은 경로와 최종 묶음을 통과했다. [원래 실패 원인](../build/qa-lifecycle-render/player-recovery-development-v1/failure-analysis.json)을 제품 오류 수정으로 표시하지 않는다.

네이티브 독립 리뷰에서는 초기 장치 실패 전 연결 중단, 마지막으로 알고 있던 유휴 상태만 믿고 복구하는 경계, 실패한 GPU 완료 질의를 완료로 처리하는 경계를 발견했다. 새 중지 확인을 기다리는 조정기·최초 ready 이후 중지·완료가 확인된 경우만 장치를 재생성하는 경로로 수정했다. 같은 오류의 반복은 중지 요청을 합치고, 늦게 도착한 실행 상태는 다시 중지한다. 준비/표시 오류와 자료 검증 오류를 구분하고 편집기 재시도는 1초 간격, 게임 재시작은 사용자 의도를 요구한다. 실패한 GL fence나 완료를 확인할 수 없는 GPU 작업은 완료로 간주하지 않으며 앱 재실행이 필요할 수 있다.

[Mac 최종 증거](../build/qa-lifecycle-render/macos-recovery-report-v1.json)는 복구 CPU 검사 47개·메모리/정의되지 않은 동작 검사와 arm64/x86_64 컴파일·링크·Universal 구조를 연결한다. [Windows 최종 증거](../build/qa-lifecycle-render/windows-recovery-report-v1.json)는 복구 22시나리오·243검사, 준비 상태 507검사·공통 카탈로그 46검사·스냅샷 32개·전이 8개와 x64/ARM64 교차 빌드를 연결한다. [Mac 독립 리뷰](../build/qa-lifecycle-render/macos-recovery-review-windows-v1.json)·[Windows 독립 리뷰](../build/qa-lifecycle-render/windows-recovery-review-mac-v2.json)·[루트 진입 경로 리뷰](../build/qa-lifecycle-render/recovery-root-code-review-v1.json)에 발견·수정·같은 CPU 재현과 실기기 미확인 범위를 남겼다.

[고정 입력 431개의 전체 자동 회귀](../build/qa-lifecycle-render/runs/final/report.json)는 Node 262개·Go race 749개·gameplayer 744개(Go 하위 검사 포함), Python 계약 4개·go vet를 통과했다. 각 Go 실행의 기존 제외 7개를 유지하며 신규 수명 검사 누락·추가 제외·캐시 결과는 없다. race의 내보내기 5개는 보존한 엔진 3 템플릿과 소스 엔진 4의 불일치, gameplayer의 같은 5개는 원래 내보내기 비지원이다. 나머지 2개는 실제 자격 증명 저장소·Ollama 검사다. [독립 종결 점검](../build/qa-lifecycle-render/post-run-review.json)은 원로그·동결 입력·별도 증거·기존 제품/후보/공식 파일 보존을 다시 확인했다. 원래 제품과 포함 실행 파일은 갱신하지 않았으므로 소스와 일치하는 신규 배포물은 아직 없다. 실제 GUI/GPU·Windows/Intel 실기기·새 내보내기 템플릿·공개 생성 제작은 후속 범위다.

## 실행 중 객체 수명 · 네이티브 자원 연결 검토 중 · 2026년 11월 20일

아래는 장치 복구 보완 전의 체크포인트다. 당시 미해결 소스 항목과 전체 자동 회귀는 위 최종 기록으로 갱신했으며, 실제 GPU·배포 인수는 계속 남는다.

**네이티브 체크포인트:** Mac·Windows 작성자가 서로의 준비→응답→표시→오류·중지·편집 화면 복원 경로를 독립 검토했다. Mac은 GL fence 생성·비차단 대기와 Metal/GL 실패 응답·대기 작업 취소를 보완했고, Windows는 GL 오류 누락 및 0 크기 창을 장치 오류로 처리하던 경계를 수정했다. [Mac 검토](../build/qa-lifecycle-render/macos-independent-review-windows-finish.json)·[Windows 검토](../build/qa-lifecycle-render/windows-independent-review-mac-finish.json)에 경로와 남은 문제를 기록한다.

[Mac 체크포인트](../build/qa-lifecycle-render/macos/checkpoint-v3/report.json)는 Foundation/공통 C++ 검증과 파이프 51건, arm64/x86_64 컴파일·링크 및 universal 구조 확인 범위다. [Windows 체크포인트](../build/qa-lifecycle-render/windows-finish-checkpoint-v2.json)는 공통 검사 46건·스냅샷 32개·전이 8개, 준비 상태 검사 507개와 x64/ARM64 교차 빌드 범위다. 검증 도구의 실패 기록을 보존하고 지원되는 검사 방식으로 새 기록을 만들었다. 실제 GUI/GPU에서 같은 재현을 확인한 것은 아니며 최종 전체 회귀도 아직 남아 있다.

미해결 사항은 Mac 장치 재생성·재동기화 미구현과 Windows 최초 준비 실패 뒤 복구 상태 갱신 누락이다. 그리기 실패 경로의 복구 구현을 모든 장치 오류의 복구로 확대하지 않는다. 원래 제품·공식 배포·내장 실행 파일은 보존했으므로 이 격리 소스의 결과와 일치하는 새 배포물이 아니다. [후속 목록](REMAINING-WORK.ko.md#먼저-마무리할-개발과-검증)에 구현·실기기 인수·템플릿 동기화 작업을 남긴다.

분리 소스에서 현대 장면의 수명 원본 구성 → 별도 메시 작업 → 실제 정점 바이트 검증 → 네이티브 prepare/ACK → 엔진 StartLifecycle → 전체 프레임 표시를 연결한다. 준비 전에 엔진을 실행하지 않으며 취소된 토큰·오래된 자원 번호·중복 성공 응답은 실행을 되살리거나 중복 생성하지 않는다. 같은 방문의 표시/GPU 실패 응답은 이미 시작한 플레이도 중지한다. 단조 자원 번호는 중지·재시작 후 유지하며 새 연결에서만 초기화한다.

독립 리뷰에서 관문·방문·게임 변수의 호스트 전용 키를 제거하기 전에 엄격한 Scene으로 읽어 레벨 전환을 거부하는 문제를 발견했다. 원본 메타데이터를 유지하면서 제작 부분만 따로 검증하도록 고쳤고 같은 세 입력의 실패/재검사 기록과 실제 타임라인 왕복을 확인했다. 메시 준비의 고유 자원 합계와 실행 중 표시 인스턴스 합계를 분리하고 환경을 양쪽에 포함한다. 생성·활성화·표시 실패 전 물리·레지스트리 변경을 막으며 새 수명 검사와 기존 검사에서 확인한다.

Mac·Windows는 공통 C++ 카탈로그/레지스트리 검증기를 사용하고 자원 준비 실패와 첫 전체 프레임 게시를 분리한다. GPU가 아직 사용하는 이전 자원 때문에 세 번째 세트를 만들지 않도록 완료를 비동기로 확인하는 경계를 검토 중이다. 기본 UI 스레드에서 무제한 GPU 대기를 하지 않는다. 기존 helper·엔진 3 게임 템플릿은 보존하며 QA용 컴파일을 공식 내장 실행 파일 갱신으로 표시하지 않는다. 최종 입력 동결·전체 회귀·네이티브 검토 결과와 미확인 환경을 후속 마감에 기록한다.

## 실행 중 객체 수명 · 실제 엔진 파이프 연결 리뷰 · 2026년 11월 20일

분리 소스의 `StartLifecycle` → v4 Start 검증·입력 복사 → 감독되는 실제 자식 프로세스 → 제작 장면 검증·컴파일된 행동 전체 검증 → simulation → 양쪽 프레임 검증 → 최신 전체 상태 전달을 추적했다. 기존 Start와 고정 ID 프레임, 공개 프로젝트 11·기존 행동 1~6·속성 58개는 유지한다. 컴파일된 실행 자료 형식 1/내부 행동 7을 공개 저장 형식으로 허용하지 않는다. Start의 수명 문맥·방문 토큰·자원 번호는 함께 필요하며, 새 경로의 충돌 범위는 원본에만 보관한다.

작성자와 다른 검토자가 [컴파일된 행동 검증](../build/qa-lifecycle-wire/compiled-format-independent-review.json)과 [실제 호스트 프로세스](../build/qa-lifecycle-wire/host-runtime-independent-review.json)를 검토했다. [child 작성 기록](../build/qa-lifecycle-wire/child-development-report.json)·[JS 작성 기록](../build/qa-lifecycle-wire/runtime-behavior-report.json)에 실제 호출과 동시 변경 당시 검사의 한계를 구분했다. 실제 engine Run 및 별도 OS 프로세스에서 생성→대기→삭제, 일반 접촉의 상대 삭제·드롭 생성·자기 삭제 중단, controller 전환, 죽은 참조·동적 객체 복원, 구독 교체와 오래된 방문 frame 거절을 확인했다.

| 발견 사항 | 조치와 같은 경로 재검사 |
| --- | --- |
| 호스트 연결 초안의 자원 번호가 wire의 uint64와 달라 컴파일되지 않았다. | 동일한 안전 정수 타입으로 맞추고 첫 컴파일 실패 로그를 보존했다. 실제 프로세스 경로를 다시 통과했다. |
| 새 재방문 테스트가 참조 JSON의 키 순서를 값의 동일성으로 비교했다. | 엄격하게 파싱한 타입 참조의 값으로 비교한다. 실행기 변경 없이 같은 실제 child 왕복 검사를 통과했다. |
| 방문 프레임의 정상 remaining:null을 추가 객체 검사에서 필수 non-null로 잘못 처리했다. | 키의 존재와 nullable 값 검증을 분리하고, 첫 wire 실패와 동일 회귀 결과를 보존했다. |
| 방문 배치와 렌더 행렬의 일부 경계가 실제 실행기보다 넓었다. | 부모 없는 배치의 높이 0~12 및 affine determinant 경계를 대조했다. 정확히 1e-12는 허용하고 그보다 작은 절댓값을 거부한다. |
| 프로토콜 번호 변경 후 기존 거부 테스트의 문자열 치환이 실제 입력을 바꾸지 않았다. | v3 Start를 명시적으로 만들어 새 v4의 거부를 검사한다. 일반 bad-key 검사도 현재 Version 상수로 구성해 원래 검사 목적을 유지한다. |

소스와 포함 실행 파일은 구분한다. 템플릿 계약 단위 검사·생성/검증 도구의 기대값을 엔진 4로 갱신했지만 실제 게임 템플릿은 엔진 3 그대로다. 이 불일치는 정상적인 계약 거절이며 새 배포를 만든 것으로 표시하지 않는다. 실제 템플릿 내보내기 검사의 추가 건너뜀도 별도 기록한다. 네이티브 GPU 설치·ACK·표시, 공개 제작/저장·AI, 생성 전용 에셋·프리팹 비공개 행동 컴파일, 앱의 레벨 전환과 배포 연결은 후속 작업이다.

[고정 입력의 전체 검사](../build/qa-lifecycle-wire/runs/final/report.json)는 Node 251개, Go race 691개·gameplayer 686개(하위 검사 포함), Python 생성/검증 도구 4개와 go vet를 통과했다. 양쪽 Go 실행에서 자격 증명 저장소·Ollama 2개와 네이티브 내보내기 5개를 건너뛰었다. race의 새 5개 제외는 실제 엔진 3/4 템플릿 계약 불일치 안내를 확인한 미완료 항목이며 gameplayer의 기존 태그 제외와 구분한다. 새 수명 검사는 건너뛰지 않았다. [검사기 독립 리뷰](../build/qa-lifecycle-wire/qa-runner-review.json)와 [문서·결과 마감](../build/qa-lifecycle-wire/closing-report.json)에 409개 소스와 로그·이전 근거·배포물 보존을 연결한다.

[Windows 보완 기록](../build/qa-lifecycle-wire/windows-runtime-closing-report.json)은 x64·ARM64의 호스트/엔진 테스트 EXE 4개 교차 빌드 성공만 확인한다. Wine 서버의 로컬 소켓 bind 거절로 Go 검사 시작 전에 중단됐으므로 계획한 실행 검사 3개는 미실행이다. 원래 FAIL 보고서·스크립트·로그·실행 파일을 보존했다. 독립 리뷰에서 보완 실행기의 마지막 보존 검사 실패가 결과에 반영되지 않을 수 있는 경로를 발견했으며, 별도 마감 검사에서 원래 보존 플래그와 실행 전·후·현재 소스/보호 파일의 일치를 필수로 확인했다. 기존 실패를 성공으로 바꾸거나 실행을 재시도하지 않았다. Windows·ARM64 실기기와 UI·GPU는 미확인이다.

## 실행 중 객체 수명 · 내부 실행 통합 리뷰 · 2026년 11월 20일

`build/workspaces/lifecycle`에서 수명 레지스트리를 실제 simulation·Cannon 물리·행동 실행과 연결하고 CPU 메시 카탈로그 준비를 추가했다. 공개 저장 형식과 네이티브 Start/Frame은 그대로이며, 새 기능은 네 번째 내부 실행 문맥을 주입하는 검사 경로에서 사용한다. 이전 레지스트리 기반만의 검증은 아래 별도 기록으로 보존한다.

입력 원본과 prototype 복사 → 객체/계층 검증 → 새 레지스트리와 물리 변경 준비 → 적용·실패 복구 → 활성 객체의 행동·접촉·표시 상태 정리를 따라갔다. 실제 엔진의 Goja에서 생성·삭제·비활성·재활성과 controller 교체, 플레이어가 아닌 탄환·적 접촉 후 삭제·아이템 생성, 자기 삭제 뒤 현재 흐름 중단을 검사했다. 새 Go 검사는 내부 문맥을 직접 주입하며 제품의 공개 Start 명령을 통한 기능 제공을 뜻하지 않는다.

| 발견 사항 | 수정과 재검사 |
| --- | --- |
| 기존 행동의 값 비교가 수명 adapter가 없을 때 false 대신 null을 반환했다. | 명시적 bool 결과로 고치고 기존 시간 행동을 포함한 59개 검사를 다시 통과했다. |
| 충돌의 첫 규칙에서 상대를 삭제한 뒤 같은 이벤트의 다음 규칙이 오래된 상대를 사용했다. | 규칙 시작마다 이벤트 참조의 생존을 확인한다. 수정 전 실패 로그와 동일 회귀의 성공을 보존했다. 상대 삭제만으로 이미 실행 중인 소유자 흐름을 중단하지는 않는다. |
| 직접 JS 입력의 sparse 모델·변환·컴포넌트 배열과 복원 카메라 배열이 일부 검증을 통과했다. | 비어 있는 인덱스까지 검사하도록 고치고 같은 잘못된 입력을 거부하는 회귀를 확인했다. JSON 입력에는 없는 구멍도 내부 API에서 거부한다. |
| 법선 재정규화 누락으로 기존 identity bake와 색상이 1ULP 달랐고, JSON 캐시 키는 +0/-0이 다른 정점까지 같은 자원으로 공유할 수 있었다. | 법선을 다시 정규화해 세 테마·11개 모양의 기존 출력 일치를 확인하고, 카탈로그 공유는 실제 정점 바이트가 같은 경우만 허용하도록 고쳤다. |
| 중첩 물리 실행·오래된 변경 계획·지원 물체 삭제·접촉 캐시 정리가 상태를 흔들 수 있었다. | 소유권·단계·일회 적용 검증, 접촉/solver 정리와 이웃 깨우기·실패 복원을 보강하고 반복 생성·삭제 및 실패 주입으로 확인했다. |

작성자 외 검토자가 물리·시뮬레이션·행동 경로와 계약을 대조했다. [시뮬레이션 기록](../build/qa-lifecycle-world/simulation-report.json), [독립 리뷰](../build/qa-lifecycle-world/simulation-macos-review.json), [물리 기록](../build/qa-lifecycle-world/physics-review.json), [행동·검증기·Goja 기록](../build/qa-lifecycle-world/root-development-report.json), [메시 기록](../build/qa-lifecycle-world/mesh-development-report.json)에 소스·발견 사항·동일 재현 결과를 남긴다.

첫 전체 실행에서는 [기존 속성 검사의 계측](../build/qa-lifecycle-world/property-hook-fix-report.json)이 이전 `addAffine → add` 호출 관계에 의존해 실제 본체를 놓쳤고, 새 메시 Goja 검사는 race를 포함한 병렬 실행에서 30초 기한을 넘겼다. 단언과 제품 코드를 유지한 채 계측을 공통 준비 지점으로 옮기고 새 메시 검사의 기한만 120초로 늘렸다. [독립 수정 리뷰](../build/qa-lifecycle-world/v2-fix-independent-review.json)와 원래 FAIL·수정 전 소스·로그를 보존한다. 검사기 자체의 보호 보강이 첫 실행과 겹친 점도 이전 실행본을 정확히 복원해 기록했고, 최종 입력과 검사기를 다시 동결했다.

수정 후 [전체 자동 검사](../build/qa-lifecycle-world/runs/final-v2/report.json)는 Node 238개, Go race 600개·gameplayer 태그 590개(하위 검사 포함)와 go vet를 통과했다. 기존 자격 증명 저장소·Ollama 2개 및 gameplayer의 내보내기 비지원 5개만 건너뛰었고 신규 검사 건너뜀은 없다. 문서·결과 대조는 [마감 기록](../build/qa-lifecycle-world/closing-report.json)에서 확인한다. 기존 원본·동결된 1.14 후보·공식 1.13 배포물의 바이트와 모드를 보존한다. 기존 템플릿을 이용한 회귀를 신규 기능이 포함된 배포 게임 검사로 표시하지 않는다.

남은 범위는 공개 actor 값/생성 행동 문법과 편집·AI·저장 경로, 프리팹 비공개 변수·규칙·함수·신호의 인스턴스별 준비, 방문 수신 토큰·자원 설치 확인·GPU 교체, 지형과 전체 인스턴스의 합산 자원 예산, 실제 레벨 왕복·배포 게임 연결이다. 지금의 visit 복원은 객체 목록·배치·참조 세대·카메라·수집값이며 모든 물리 속도·진행 중 작업의 세이브게임 복원을 제공하지 않는다. 물리의 raw Cannon 외부 변경과 외부 콜백 부작용도 내부 트랜잭션 보장 밖이다. 이번 단계에서 새 앱이나 게임을 빌드·게시하지 않았고 실제 Windows·ARM64·Intel Mac·새 네이티브 GPU 경로는 확인하지 않았다.

## 실행 중 객체 수명 · 분리 기반 리뷰 · 2026년 11월 20일

변경 소스는 `build/workspaces/lifecycle`에 있다. 현재 제품의 고정 객체 경로를 조사한 뒤 JS 트랜잭션 레지스트리와 Go 참조·스냅샷 검증기를 새 파일로 추가했다. 기존 1.14 후보·공식 1.13 실행 파일은 이 기능을 실행하지 않는다. 공개 저장 형식·Start/Frame·실제 simulation·behavior·네이티브 렌더 경로도 아직 바꾸지 않았다. 검토 범위는 [수명 계약](LIFECYCLE-CONTRACT.ko.md), [JS 구현 기록](../build/qa-lifecycle-planning/runtime-foundation-report.json)과 [독립 리뷰](../build/qa-lifecycle-planning/contract-macos-review.json)에 연결한다.

실제 데이터 흐름에서 입력 복사, 카탈로그 검증, 부모 깊이·순환·유효 활성, 0~1 controller, 세대 증가·제작 ID 예약, 계획 준비/일회 적용/오래된 계획 거부, 삭제 후 약한 참조와 복원을 검토했다. Go 수신은 중복·알 수 없는 키·null·정수 표기와 UTF-8/크기 경계를 검사하며, 완전한 스냅샷의 중간 생략을 허용해도 과거 세대의 재등장과 살아 있는 객체의 원본·부모 변경을 거부한다. JS 객체 API의 안전 정수 검사를 Go 원시 JSON의 숫자 표기 검사와 동일한 파서라고 설명하지 않는다.

발견·조치는 다음과 같다.

- `restore(config)`가 초기 세계를 생성하던 결함을 수정했다. 삭제된 제작 객체를 둔 상태에서 누락·undefined·null·원시값·배열·불완전 객체를 거부하고 유효한 빈 복원 자료는 빈 상태를 유지하는 동일 회귀를 추가·재검사했다.
- Go 초안의 원본 카탈로그 객체 형식을 공통 `{id, controller}` 배열 계약과 맞췄다. 공통 fixture로 JS/Go의 정상 직렬화 경계를 검사한다.
- 논리 참조 ID만으로 이전 레벨 방문의 늦은 frame을 거부할 수 없다는 설계 결함을 발견했다. 별도의 방문별 수신 토큰을 계약에 추가했으며 실제 통신 연결은 후속 구현이다.

엔진의 실제 `newVM`을 사용한 Goja 테스트를 추가해 생성·활성 변경·자손 생성·삭제·복원과 숫자 상한의 294개 스냅샷을 Go 검증기로 읽었다. 인접 전환과 7단계마다 선택한 전환, 약한 참조 질의를 대조했다. 이 검사는 두 런타임 기반의 호환성을 확인하며 플레이 프로세스·네이티브 화면·물리·내보내기의 기능 검사로 표시하지 않는다. 플랫폼별 런타임 통합과 배포 검증은 계속 남아 있다.

[첫 전체 자동 검사](../build/qa-lifecycle-foundation/automated-report.json)는 Node 183개, Go race 594개와 gameplayer 태그 584개(하위 검사 포함), go vet를 통과했다. Go race에서 실제 자격 증명 저장소·Ollama 2개, gameplayer에서 같은 2개와 태그상 내보내기 비지원 5개는 건너뛰었고 신규 수명 검사의 건너뜀은 없었다. [Go 구현·독립 리뷰](../build/qa-lifecycle-foundation/windows-implementation-review.json), [현재 문서·입력 대조](../build/qa-lifecycle-foundation/closing-report.json)에 소스·로그·배포 보존을 기록했다. 기존 템플릿은 기존 내보내기 검사에만 사용했으며 신규 registry를 포함하는 앱/게임을 만든 것으로 표시하지 않는다.

첫 전체 검사 이후 null 참조 빠른 경로가 `bytes.TrimSpace`로 NBSP·U+2000·수직 탭까지 허용하는 결함을 추가 발견했다. [수정 전 재현](../build/qa-lifecycle-foundation/before-null-fix/reproduction.log)은 세 입력을 잘못 받아 실패했으며, JSON의 네 공백 문자만 허용하도록 고치고 같은 회귀를 통과했다. 정상 nullable/약한 참조의 의미는 바꾸지 않았다. [후속 race/gameplayer/vet](../build/qa-lifecycle-foundation/null-fix-regressions.json)는 영향을 받는 enginewire·enginechild를 각각 167개 검사(건너뜀 0개)로 다시 확인하고 최종 소스 여섯 개를 고정했다. 전체 검사 시점의 두 Go 파일과 로그·보고서는 보존했다.

검사 도구의 첫 사전 점검은 `build/` 아래 기준 예제를 검색에서 제외해 실패했다. [원래 실패](../build/qa-lifecycle-foundation/preflight-v1.json)를 보존하고 기록된 예제 경로도 대조하도록 수정했으며, 실패가 보고서 생성보다 먼저 발생하는 경로도 고쳤다. 수정 후 같은 기준 점검과 전체 검사를 통과했다. 제품 파일이 누락되거나 바뀐 결함은 아니었다.

## 1.14 프리팹 · 개발 통합·오류 수정 리뷰 · 2026년 11월 20일

**공식 배포 전 개발 소스·별도 호스트·helper의 검토다.** JSONL 요청 → 엄격한 디코딩 → 정의·인스턴스·외부 연결 검증 → 장면 펼치기와 일반 편집 역반영 → 원자 저장·undo/redo → 엔진 자식 플레이를 따라갔다. 원본은 프로젝트 11이며 배포 데이터는 프로젝트 10으로 펼친다. Go와 각 네이티브 UI 작성자 외 검토자가 입력·캡처·역반영·포탈·양 OS의 폼을 검토하고 발견 사항을 같은 경로로 다시 확인했다.

| 발견 사항 | 조치와 재검사 |
| --- | --- |
| 복원 인덱스의 null이 0으로 바뀌어 첫 재정의를 의도치 않게 복원하고 저장했다. | 포인터 정수 배열로 원시 요소를 검사해 null·비정수·음수 등을 거부한다. 명령 envelope부터 handler까지 12개 잘못된 입력, 빈 배열·정상 배열, 프로젝트·자동 저장·revision·undo/redo 보존을 확인했다. 실제 v3 파이프에서도 null과 혼합 배열 거절 후 정상 이력을 확인했다. |
| 규칙 실행 순서 맵의 중복 레벨 키를 조용히 덮었다. | 중첩 객체의 중복 키를 검사하고 임시 값에 디코딩한 뒤 성공한 경우에만 대입한다. Unicode 이스케이프로 같은 이름을 쓴 중복도 거부한다. |
| 합법적인 binding: 접두사 신호가 실제 연결 후보에서 제외됐다. | 정의 내부 참조와 현재 레벨 신호 열거를 분리한다. 선언·미선언 신호와 타입을 유지하고 실제 연결·실행 데이터·저장·재열기를 검사했다. |
| 도착 관문 삭제를 기존 프리팹 입력이 막았다. | 변경 전 프로젝트와 대조해 기존 관문 삭제·동일한 기존 입력만 시작점으로 보정한다. 새 무효 연결은 거부하고 필수 연결 대상 레벨 자체 삭제는 재연결/연결 해제 안내와 함께 원자적으로 거부한다. 원본 변경·일반 편집·AI 변경안·레벨 삭제가 같은 정책을 쓴다. |
| 포탈 보정을 넓게 적용하면 동시에 입력한 잘못된 연결도 숨길 수 있었다. | 이전 실제 관문의 존재와 같은 인스턴스·입력 값 비교를 추가했다. 삭제와 새 잘못된 연결의 동시 변경, 별도 레벨을 가리키는 개별 재정의, 공용 함수 문맥이 누락돼 보정 코드에 도달하지 않던 검사 자료를 보완하고 재검사했다. |
| Mac 삭제 폼은 참/거짓 대신 숫자를 전송했고 Windows 캡처 목록은 임시 JSON 참조를 사용했다. | 명시적 JSON bool과 수명이 유지되는 JSON 객체를 사용한다. 상대 플랫폼 담당자가 검토하고 실제 폼의 삭제 거부/재시도와 규칙 목록/명시 선택을 다시 확인했다. |
| Windows 전체 검사기가 이전 PASS를 남기거나 합법적인 규칙 순서 표현을 오류로 판단하고 undo 화면 반영 전에 다음 요청을 전송할 수 있었다. | RUNNING/FAIL 기록, 유효 규칙 순서·ID 검사, 실제 상태줄 도착 대기를 추가했다. 같은 여덟 명령 전체 경로를 재실행해 통과했다. 제품의 오래된 revision 거절은 정상 방어로 확인했다. |
| 배포 검증 CLI는 프로젝트 11인데 내부 계약 검사 함수의 기본값은 10이었다. | 기본값을 11로 맞추고 생성된 현재 계약·이전 계약의 기본 거부·명시적 버전 10 검사 경로를 재검사했다. 템플릿 계약 검사 네 개가 통과했으며 공식 1.13 파일은 변경하지 않았다. |

[수정 후 원래 네 재현과 race](../build/qa-prefab-fixes/portal-and-strict-report.json), [입력·자연어 독립 리뷰](../build/qa-prefab-fixes/desktop-independent-review.json), [포탈 독립 재검토](../build/qa-prefab-macos/review/portal-review.json)에 범위·명령·결과·소스 해시를 남겼다. [v3 파이프 13개](../build/qa-prefab-final-pipe/report.json)는 두 인스턴스의 엔티티 변수·비공개 신호 격리, 네 종류 외부 입력의 실제 변경·저장·undo/redo·재시작·실행, 두 레벨 원본 전파의 ID·배치·각 연결 보존을 검사했다. 자연어는 폼을 여는 로컬 명령이며 확인 전 데이터 변경이 없음을 확인했다.

[Mac 실제 UI](../build/qa-prefab-macos/actual-host-report.json)는 Metal/OpenGL에서 여덟 명령과 실제 변수 연결 변경, 플레이·포탈·재시작을 통과했다. GPU 검사는 실제 뷰포트의 API·픽셀 probe이며 AppKit 화면 캡처만으로 GPU 렌더링을 판정하지 않는다. [Windows 실제 UI](../build/qa-prefab-final-pipe/windows/actual-host-report.json)는 Wine/OpenGL에서 여덟 명령의 실제 변경과 네 입력 연결·이력·재시작을 통과했다. [검토 기록](../build/qa-prefab-final-pipe/review.json)은 제품 소스와 helper의 일치, 검사기 보정과 플랫폼 한계를 구분한다.

[실제 구버전 호환](../build/qa-prefab-compatibility/report.json)에서 공식 1.13은 형식 11을 원본·자동 저장·revision 변경 없이 거부했고 v3는 형식 10/11을 보존했다. 내보내기 단위 검사 [prefab_export_test.go](../internal/studio/prefab_export_test.go)는 형식 11 → 10, 원본 메타데이터 제거, 유효 장면·규칙 순서·재정의 유지, 사용 에셋 포함·미사용 제외를 확인한다. 네이티브 단위 검사의 주입 템플릿은 실행 가능한 PE가 아니므로 게임 실행 근거로 사용하지 않는다. 관련 enginewire/gamebundle 검사도 통과했다.

후보는 제품 249개·QA 138개를 별도 복사해 고정했으며 [빌드·포함 파일 대조](../build/qa-prefab-candidate-build-report.json), [전체 자동 검사](../build/qa-prefab-final-automated/report.json), [호스트 회귀 13종](../build/qa-prefab-candidate-pipes/report.json)을 통과했다. 별도의 실제 [내보내기 검사](../build/qa-prefab-candidate-exports-v2/report.json)는 두 자료의 여덟 산출물·형식 11/10 경계·사용 에셋·재배치 Mac 플레이·읽기 전용을 검사했다. 초기 검사기의 prefabPlace 요청에 필수 문맥이 없어 엄격한 패킷 경계에서 거부됐는데 플레이어 거절 문구만 기다리던 오류는 정상 패킷으로 수정하고 같은 전체 경로를 다시 통과했다. 원래 실패와 [실제 거절 원인 재현](../build/qa-prefab-candidate-export-diagnostic.json)은 보존했다.

[Mac 후보 보고서](../build/qa-prefab-macos/final-release-report.json)의 GPU 네 경로·도움말 원문·설명서 예제는 통과했지만 Metal 편집기의 도움말 메뉴·Command+Q, Metal 게임 창 닫기, OpenGL 게임 Command+Q 세 경로는 도구의 앱 접근 제한으로 미확인이다. 확인하지 않은 UI 동작이나 테스트 프로세스 SIGTERM 정리를 정상 종료로 세지 않는다. 현재 도움말의 개발 안내를 포함한 후보를 정식 배포물로 게시하지 않았다.

Windows 후보의 [내장 UI 검사](../build/qa-prefab-windows/final-embedded-results-v3/report.json)는 실제 호스트가 추출한 helper의 해시·도움말·프리팹 제작/저장·정상 종료·재시작 복원을 확인했다. 검사기의 다른 프로세스 텍스트 읽기를 WM_GETTEXT로 고쳤고 Wine 외부 OpenGL DC 캡처 한계를 발견해 실제 HWND의 backend/크기 확인과 같은 helper의 별도 RGB 렌더링 검사를 구분했다. 이전 두 실패는 보존하고 동일 제작 흐름을 다시 통과했다.

[Windows 게임 마감 기록](../build/qa-prefab-windows/final-game-closing-report.json)에서 실제 왕복·읽기 전용·OpenGL·정상 종료 다섯 경로의 로그와 바이트를 확인한다. 실행 후 검증기의 원래 FAIL은 작성자가 갱신한 README·로드맵·두 리뷰 문서 네 개 때문이었다. 이 네 경로의 정확한 변경만 별도로 기록하고 실행했던 후보 제품·동결 QA·공식 파일·검사기·게임/템플릿의 불변을 재확인한다. 원래 FAIL을 덮어쓰거나 전체 제품 실행 실패로 오인하지 않으며 코드 변경을 포괄적으로 허용하는 예외도 아니다.

개발 호스트 입력은 [v3 입력 기록](../build/qa-prefab-host-v3-inputs.json)에 고정했다. 공식 helper·템플릿·release·예제는 계속 1.13이며 현재 소스와 일치하는 1.14 배포물로 표시하지 않는다. 1.14.0 build 15·프로젝트 11의 별도 후보 빌드·전체 race/vet/gameplayer/Node·포함 도움말 원문·내보낸 Mac 게임을 이후 검사했다. [후보 진행 기록](ROADMAP.ko.md#114-프리팹--개발-중미배포)에 근거와 미확인 Mac UI·실기기·게시 범위를 구분한다. 실제 Windows x64/ARM64·Intel Mac·최소 OS·Direct3D 11·실제 AI 제공자·공증/게시자 서명은 미확인이다.

## 1.13 대기·작업 취소·변환 보간 · 최종 배포 리뷰 · 2026년 11월 20일

현재 적용값에서 문을 열고 기다렸다 닫는 흐름, 재상호작용에 의한 교체·취소, 레벨 이동 후 작업 비복원을 Go 검증·저장·AI 변경안 → 명시적 런타임 실행 스택 → AppKit/Win32 폼 → 실제 배포 게임까지 추적했다. Go/JS 작성자와 양 플랫폼 담당자가 서로의 구현을 검토했다. 프로젝트 10·행동 6·카탈로그 6·수식 메타데이터 4를 사용하며 UI 1·엔진/작업 3·메시 2·템플릿 계약 2는 유지한다. 공용 정의만 새 문법일 때 호출 장면 8·행동 4를 보존한다.

| 발견 사항 | 조치와 같은 경로의 재확인 |
| --- | --- |
| JS·Cocoa·Windows의 공백 판정이 Go와 달라 같은 작업 이름의 허용 여부가 달랐다. | 새 작업 이름을 동일한 Unicode White_Space 기준으로 맞추고 U+0085·U+FEFF·U+200B, 80/81 코드포인트·정확한 이름 키를 교차 검사했다. |
| 네이티브 폼이 잘못된 이름 AST/숫자나 XYZ 묶음을 정상값으로 바꿀 수 있었다. | 무효 초안을 보존하고 적용 오류를 표시한다. 명시적 XYZ 초기화만 세 축 0으로 바꾸며 실제 폼의 취소·수정·적용 경로를 재검사했다. 알 수 없는 같은 종류 필드도 조용히 버리지 않는다. |
| 최종 자동 검사 집계가 Node의 기본 spec 출력을 TAP으로 가정했다. | 이미 exit0인 Go 4개·Python 1개 검사와 로그를 고정하고 Node만 명시적 TAP으로 재실행했다. 163개 통과 후 전체 후보·원본·배포 파일 일치를 재확인했다. 이전 집계 실패는 보존했다. |
| Wine의 비동기 프레임을 고정 3개 소비하면 일시 정지 입력이 반영됐다고 가정했고, 교체 관측 사이의 진행을 3도로 제한했다. | 실제 playTime/각도 계측으로 지연 프레임을 확인했다. 중간 각도와 시계가 3프레임·100ms 동안 정지함을 확인한 뒤 기존 유지·재개 단언을 수행한다. 교체는 관측 시뮬레이션 시간과 1초 easeInOut의 하한으로 검사하며, 양수 각도 단언을 유지해 작성 초기값 0으로 잘못 돌아가는 동작을 계속 거부한다. 같은 Windows 게임으로 재검사했다. |
| 게시 실패 시 보고서 삭제 오류가 소스·배포 복원보다 먼저 발생해 복원을 막을 수 있었다. | 실제 파일 복원을 먼저 시도하고 finally에서 보고서를 폐기한다. 폐기 불능도 실패 표시·별도 기록·예외로 남긴다. 임시 파일의 12개 교체/검증/기록 실패 지점, 성공, 보고서 정리 오류를 재검사했다. |
| 복원 검사 실행기의 결과 추가문이 조건문 안에 있어 마지막 사례만 보고서에 남았다. | 모든 사례를 기록하도록 고치고 정확한 14개 사례 집합을 단언했다. 같은 임시 파일 재현 14건을 다시 실행해 전부 통과했다. 보고서 정리 자체를 실패시킨 사례는 이전 소스·배포 복원과 오류 전파만 확인하며 보고서 제거 성공으로 집계하지 않는다. |
| 예제 게시 보고서가 준비 단계의 ‘공식 예제 미변경’ 설명을 현재 범위로 복사했다. | 준비 범위·보존 기록을 별도 필드로 옮기고 게시 후 범위를 명시했다. 원래 보고서·실행 스크립트·게시 시각·실행 당시 해시는 보존했다. 보고서 보정 코드와 새 게시 기록 작성 코드를 다른 검토자가 확인하고 현재 스크립트의 임시 복원 24건을 통과했다. 예제·release·제품 소스는 다시 게시하거나 변경하지 않았다. |

[최종 자동 검사](../build/qa-timeline-final-automated-resumed/report.json)는 전체 Go race·vet·gameplayer, Python 템플릿 계약, Node 163개와 네이티브 내보내기 5개 세부 검사 무SKIP을 기록한다. [호스트 파이프 11종](../build/qa-timeline-final-pipes-complete/report.json)은 새 기능과 기존 속성·함수·수식·행동·변환·에셋·레벨·통신을 확인했다. 프로세스 조회가 샌드박스에서 차단된 native_pipe는 같은 코드를 필요한 권한으로 재실행했으며 제품 실패로 분류하지 않는다. 중단 전에 통과한 검사는 정확한 소스·호스트·로그 해시를 재대조해 재사용했다.

[내보내기 종합](../build/qa-timeline-legacy-export-resumed/report.json)은 형식 9/8/7/6의 17개 산출물·Mac 9시나리오와 형식 10의 5개 산출물·Mac 3시나리오를 구분한다. 같은 템플릿 바이트·초기 프로젝트·재배치·레벨 왕복·오류 복구·읽기 전용을 확인했다. 예제 준비에서는 기존 Portal-Trail 3대상과 Mac 초기 실행/재시작도 검사했다. [최종 Mac 7건](../build/qa-timeline-macos/final-release-report.json)은 실제 도움말 메뉴·양 GPU·일반 종료를, [최종 Windows 4군](../build/qa-timeline-windows/final-release-report.json)은 실제 Windows 호스트의 내장 UI·전체 자동 저장·게임 파이프·정상 종료 5경로·OpenGL을 확인했다. Windows 최종 Manager는 준비한 이름 작업의 wait/tween 편집을 검사하며 직접 작업 이름·소유자 편집은 개발 QA 범위다. Windows 도움말은 호스트가 제공한 정확한 본문 검사다.

[격리 후보](../build/qa-timeline-candidate-build-report.json)는 루트 Go 파일과 Windows 아이콘 syso를 포함한 제품 입력 223개와 QA 입력 122개를 고정했다. 이후 추가·보완한 Windows 검사 코드는 별도 해시로 기록하며 후보 소스는 바꾸지 않았다. [게시 기록](../build/qa-timeline-release-publication-report.json)은 검증된 같은 후보 12개 배포 파일과 source helper 3개·템플릿 5개를 함께 반영하고 원본 소스·실행 파일 일치를 대조한다. 기존 1.12 전체와 이전 소스 8개를 보존한다. [예제 18개 게시](../build/qa-timeline-examples-publication-report.json)는 정확한 6×3 파일 집합·모드·payload·템플릿을 확인하고 기존 15개를 보존한다. 예제 게시의 임시 실패 복원 23건과 성공 1건도 검사했다. 사용자 프로젝트에 실패를 주입하지 않았다.

[배포 복원 14건](../build/qa-timeline-windows/publication-rollback-review.json)과 [예제 복원 24건](../build/qa-timeline-example-rollback-final-report.json)은 각각 현재 게시 스크립트 해시에 연결한 임시 자료 검사다. 부분 기록과 수정 전 실패 보고서도 보존했다.

Mac 최종 보고서의 `pendingReviewFinding`은 중단 당시의 미수정 상태를 보존한 필드다. 재개 후 수정과 독립 재검토는 같은 보고서의 `review` 및 `resumedCandidateGuards`에 기록되어 있다. 현재 판정은 정확한 후보·전체 파일 집합·소스/QA 입력 대조와 최종 7건의 결과를 따르며, 게시 시 고정한 원본 보고서의 해시는 변경하지 않았다.

실행 범위는 Apple Silicon과 Wine x64다. 실제 Windows x64/ARM64·Intel Mac·최소 OS·Direct3D 11·실제 AI 제공자·IME·접근성·다중 모니터·장기 사용은 미확인이다. 로컬 서명은 Apple 공증이나 Windows 게시자 서명이 아니다. 아래 개발 기록의 미배포·구형 템플릿 SKIP은 당시 상태이며 최종 배포 결과와 구분한다.


## 1.13 대기·작업 취소·변환 보간 · 개발 통합 리뷰 · 2026년 11월 19일

**미배포 개발 소스와 별도 QA 호스트·helper의 검토 기록이다.** 공식 1.12 실행 파일·소스용 helper·게임 템플릿의 검증과 구분한다. Go 작성자와 JS 작성자가 서로의 실제 진입 경로를 읽고, 양 OS 담당자가 상대 네이티브 폼을 검토했다. 엄격한 JSON 디코딩 → 전체 프로젝트 검증·형식 승격 → 원자 적용·저장·자동 저장·undo/redo → 별도 엔진의 실행 스택·대기·취소·보간 → 레벨 수명 순서로 추적했다. [시간 행동 계약](TIMELINE-CONTRACT.ko.md)과 [독립 리뷰 기록](../build/qa-timeline-runtime/review.json)을 따른다.

| 발견·검토 | 조치와 재확인 |
| --- | --- |
| JS trim과 네이티브 문자열 공백 판정이 Go Unicode White_Space와 달라 같은 작업 이름을 다르게 허용할 수 있었다. | 새 작업 이름에 같은 판정을 사용한다. U+0085 공백 이름 거부, U+FEFF/U+200B 허용, 80/81 코드포인트·대소문자·앞뒤 공백의 정확한 키를 Node·Goja·실제 네이티브 폼에서 확인했다. |
| 네이티브 폼이 잘못된 이름 AST/숫자나 XYZ 묶음을 문자열·0으로 조용히 바꿀 수 있었다. | 잘못된 초안을 보존하고 적용 오류를 표시한다. XYZ 묶음은 명시적 초기화 경로에서만 세 축 0으로 바꾼다. 같은 무효 입력·취소·수정·적용 경로를 양 폼에서 다시 검사했다. |
| Mac fixture가 이전 출력 파일을 재사용할 수 있었다. | 실행 전 산출물 제거와 새 파일 쓰기 성공 확인을 추가하고 실제 폼 검사를 재실행했다. |
| 공용 정의에만 새 문법이 있거나 typed 함수가 기다릴 수 있다. | 프로젝트 10과 호출 장면 8/행동 4를 분리한다. 대기 프레임은 호출 깊이·인자·지역값을 유지하고 반환값을 한 번만 저장하며, 저장 데이터에는 진행 중 프레임을 넣지 않는다. 원자 거부·독립 복제·복원·지연 반환을 검사했다. |
| 작업 교체·같은 채널 보간·레벨 이탈이 이전 흐름의 뒤 행동이나 반환을 남길 수 있다. | 새 입력·목표를 먼저 검증하고 이전 흐름 전체를 취소한다. 자기 취소/교체·due 이전 입력 취소·레벨 왕복·같은 ID·오류 복구·128개 흐름/보간·공유 2,048 예산을 검사했다. |
| 일부 테스트가 이전 메타데이터나 기존 제공자 재시도 정책과 다른 값을 기대했다. | 공용 카탈로그 6/수식 메타데이터 4 기대값을 갱신하고 제작 파일의 옛 형식·실행 단언은 유지했다. 모의 OpenAI/Ollama의 서로 다른 기존 재시도 정책과 예제가 실제 포함하는 행동으로 fixture를 맞췄다. 제품 검증을 완화하지 않았다. |

[핵심 Go 검사](../build/qa-timeline-core/report.json), [Node 163개](../build/qa-timeline-runtime/report.json), [새 행동 실제 호스트 파이프](../build/qa-timeline-runtime/pipe-report.json)와 [기존 호스트 7종 회귀](../build/qa-timeline-core/pipes/report.json)가 통과했다. 전체 race 검사 이후 작업 이름 판정을 보완했고 해당 변경은 최신 Node 전체와 Go/JS 이름 대조 집중 검사로 재확인했다. Mac 실제 폼→호스트·최종 private helper의 Metal/OpenGL·정상 종료와 이전 폼/통신 회귀는 [Mac 보고서](../build/qa-timeline-macos/qa-report.json)의 각 소스·호스트 시점을 구분한다. [Windows QA](../build/qa-timeline-windows/qa-report.json)는 실제 폼→Windows QA 호스트·엔진과 기존 Studio 3종·통신 50건을 검사했다. Wine 결과이며 실물 장치 결과가 아니다. 성공한 fixture의 정리 과정에서도 Wine 서버 경고가 남아 원인 조사와 실물 환경 검증이 필요하다.

새 [내보내기 검사](../tests/timeline_export.py)는 작성자 외 검토자가 템플릿의 정확한 바이트·형식, 실제 플레이어 시나리오, 원본 보존·정리를 확인했다. 현재 템플릿 9를 10으로 잘못 인정하지 않는 gate만 확인했으며 [내보내기 준비 기록](../build/qa-timeline-runtime/export-readiness.json)의 실제 내보내기·게임 실행 수는 모두 0이다. Go 게임 내보내기 관련 5개 세부 SKIP도 성공에 포함하지 않는다. 포함할 helper·템플릿 동기화와 최종 앱·게임 검사 후에 배포 판정을 추가한다. 실제 AI 제공자, 실물 Windows x64/ARM64·Intel Mac·최소 OS·Direct3D 11은 아직 확인하지 않았다.

후보 빌드 스크립트는 다른 OS 담당자가 release/template 도구까지 추적해 독립 검토했다. 원본을 링크하지 않고 물리 복사하며 루트 Go 파일과 Windows 아이콘 `.syso`도 제품 입력으로 고정한다. 검토된 helper 3개를 복사본에만 주입하고, 빌드 중 바뀔 수 있는 파일을 템플릿 5개로 제한했다. [격리 후보](../build/qa-timeline-candidate-build-report.json)는 223개 제품 입력·122개 별도 QA 입력, 버전·CPU·서명·정확한 내장 UI/템플릿 검사를 통과했다. 공식 1.12와 원본 helper/템플릿은 바꾸지 않았다.

최종 자동/파이프 검사 실행기의 독립 리뷰에서 후보 보고서·입력 명세의 해시와 버전 전체, `release` 파일 집합/모드/바이트의 시작·종료 대조가 빠진 것을 찾았다. 이 조건을 두 실행기에 추가해 정확한 후보에 결과를 연결하도록 고쳤고 같은 경로를 재검토했다. 아직 완료되지 않은 실행 결과를 성공으로 기록하지 않는다.


## 1.12 액터 속성 조회 · 최종 배포 리뷰 · 2026년 11월 19일

Go 작성자와 JS 작성자가 서로의 코드를 읽고 엄격한 property AST → 정적 actor 기능 조건 → 모든 분기/함수/호출 검사 → 전체 프로젝트 원자 적용·저장/복원 → 실제 시뮬레이션 getter까지 추적했다. 양 UI는 별도 담당자가 상대 구현을 검토했고 수정 후 재검토했다. [속성 조회 계약](PROPERTY-QUERY-CONTRACT.ko.md)에 따라 최종 변환의 로컬/월드·Euler·축 길이와 본체 중심 속도, 읽기 시점·공용 함수/레벨 형식·삭제/누락 오류·예산을 대조했다. 검토한 소스와 동기화한 1.12.0 build 13의 최종 실행 파일, 도움말, 템플릿과 예제 게시까지 확인했다. 프로젝트 9·행동 5·카탈로그 5/expressions 3, UI 통신 1·엔진/작업 통신 3의 경계를 유지한다.

| 발견·검토 | 반영과 검사 |
| --- | --- |
| 기존 수식 트리와 형식 승격 탐색이 args에 치우쳐 target·조건·호출 인자·동적 값 위치를 놓칠 수 있었다. | 양 UI의 target 자식 편집과 전체 값 위치/인자 요구 탐색을 확장하고 실제 폼으로 최소 승격·기존 형식/초안 보존을 검사했다. |
| Mac 인자 폼이 원래 생략된 requiresCollision을 false로 추가했다. | 생략 상태를 유지하도록 수정했다. 무편집 서명 보존과 새 요구를 해제한 뒤 타입 변경하는 같은 경로를 재검사했다. |
| 새 예제가 JS 실행은 되지만 편집기 필수 activeLevelId를 누락했다. | 예제에 활성 레벨을 추가하고 Go parseProject 및 정규 저장 왕복을 검사했다. |
| Go 테스트가 pretty 자동 저장에서 compact 부분 문자열을 찾고, RawMessage 공백·빈 assets의 정규화를 의미 변경으로 판정했다. | 실패 전후 자동 저장 전체 바이트와 정규 재직렬화 바이트를 대조하도록 수정했다. 제품 결함과 구분한다. |
| 속성 결과가 오래된 scene.objects 또는 pose delta를 읽거나 같은 틱에서 캐시가 남을 수 있었다. | 실제 matrices와 bodyInfo를 읽으며 물리/애니메이션/행동/복원 경로를 추적했다. shear·동적 자식·offset 본체·same-tick·왕복/같은 ID·캐시 무효화 집중 검사가 통과했다. |
| 새 공용 문법을 쓰는 프로젝트와 호출 레벨의 버전이 같지 않을 수 있다. | 프로젝트 8 파일의 새 공용 문법을 거부하고, 트랜잭션 복사본만 9로 올린다. 호출만 하는 장면 8/행동 4는 유지하며 새 인자 조건의 전이 검증과 독립 복제를 검사했다. |

개발 초기에는 Go 네 패키지 race·vet와 gamebundle 단위 검사, Node 133개·양 네이티브 집중 검사·템플릿 계약 3군을 확인했다. [개발 호스트 파이프](../build/qa-properties-runtime/pipe-report.json)의 저장·원자 거부·오류 복구·레벨 왕복·구버전 거부, [Mac](../build/qa-properties-macos/qa-report.json)과 [Windows](../build/qa-properties-windows/windows-properties-report.json)의 기존 폼·통신·QA helper 회귀도 통과했다. 이 개발 Windows 검사는 Wine UI와 Mac QA 호스트 연결이며 최종 Windows 호스트 검사는 아래 별도 보고서를 따른다.

[속성 파이프 검사](../tests/properties_pipe.py)는 작성자 외 검토자가 실제 입력·재시작·자동 저장·오류 후 원본 보존·같은 ID의 다른 레벨·기존 실행 파일 거부 단언을 확인했다. Windows 전체 Studio 검사는 거부 후 재시도의 logic만 비교하던 범위를 전체 요청·공용 목록·revision·편집 레벨 비교로 보강하고 같은 O2 경로를 재검사했다. [속성 내보내기 검사](../tests/properties_export.py)는 세 대상 템플릿/호스트 바이트·CPU/게임 데이터·재배치 Mac 실행·공용 정의만 형식 9·오류 복구·읽기 전용·원본/번들 불변·서명 흐름을 독립 검토했다. 템플릿 준비 전 정적 검사와 준비 후 실제 실행 결과를 구분한다.

검토한 helper·템플릿을 프로젝트 9로 동기화하고 [후보 빌드](../build/qa-properties-candidate-build-report.json)를 만들었다. [전체 자동 검사](../build/qa-properties-final-automated-report.json), [후보 호스트 파이프 10종](../build/qa-properties-final-pipes/report.json), [형식 9/8/7/6 내보내기 회귀](../build/qa-properties-export-regression-report.json)가 통과했다. 이전 카탈로그 4를 기대하던 행동 파이프 검사는 메타데이터 기대값만 5로 수정하고 형식 5 제작 데이터·실행 단언을 유지해 같은 경로를 재검사했다. 샌드박스 로컬 포트 제한으로 실패한 gameplayer 검사는 같은 명령을 허용된 환경에서 통과했으며 제품 결함이나 실제 AI 제공자 성공으로 설명하지 않는다.

패키징·게시 스크립트는 작성자 외 검토자가 원본 보존과 검증 경계를 검토했다. 임시 파일 정리·복원 권한 검사 누락과 루트 Go 진입 파일의 고정 입력 누락을 수정했고, 현재 219개 제품 입력의 파일 집합과 바이트를 고정한다. 게시 전 전체 후보 파일과 Mac/Windows 실제 검사 파일의 해시를 묶고, 교체 후 검증·보고서 기록 실패도 이전 배포 복원 범위에 포함했다. [격리 디렉터리 복원 검사](../build/qa-properties-windows/publication-rollback-review.json)의 실패 4경로와 성공 1경로가 통과했다. 예제 게시도 이전 12개 보존·새 속성 예제 3개 추가를 검토했고, [예제 복원 검사](../build/qa-properties-final-examples-rollback-report.json)에서 15개 교체 전 지점·검증 후·보고서 기록 실패와 성공을 임시 파일로 확인했다. 이는 실제 사용자 자료에 실패를 주입한 검사가 아니다. [공식 배포 게시](../build/qa-properties-release-publication-report.json)와 [예제 15개 게시](../build/qa-properties-final-examples-report.json)는 검토한 파일 바이트·권한·템플릿/초기 데이터·서명을 다시 확인하고 이전 배포와 예제를 보존했다. 다섯 제작 JSON은 바꾸지 않았다.


최종 내보내기는 형식 9/8/7/6의 17개 산출물과 9개 재배치 Mac 플레이어/엔진 시나리오를 검사했다. 공용 새 문법만 프로젝트 9인 자료의 호출 장면 8/행동 4, 기존 형식 유지, 오류 뒤 재시작·읽기 전용을 확인했다. 대상별 초기 게임 데이터와 현재 템플릿 실행 바이트를 대조했다. 전체 번들 파일 불변은 속성·공용·함수 게임에서 검사했으며, 수식 게임은 game.json 불변과 실행 전후 서명 검사 범위다.

[최종 Mac](../build/qa-properties-macos/final-release-report.json)은 편집기 양 GPU 2건·실제 도움말/종료 1건·내보낸 게임 양 GPU 2건·일반 종료 2건, 총 7건이 통과했다. 검토된 QA helper와 최종 StudioUI/GameUI의 양 CPU 코드/상수 섹션 일치와 strict 서명을 확인했다. [최종 Windows](../build/qa-properties-windows/final-release-report.json)의 4범주는 실제 후보 Windows 호스트가 자신의 내장 UI를 실행하는 속성 폼→전체 자동 저장→엔진, 정확한 도움말과 재배치 게임 파이프, 정상 종료 5경로, 게임 OpenGL이다. 개발 중 Mac 호스트 중계 검사와 최종 Windows 호스트 검사를 구분했고, 같은 helper의 기존 통신 50건을 후보에서 새로 실행한 검사로 중복 집계하지 않았다.

도움말의 Mac 입력 종류→수식 편집 진입, 충돌 전환에 필요한 requiresCollision 또는 collider/controller 조건, 행동 3 이상 terminal, 공용 정의 최소 형식 8과 새 property/requires의 형식 9 설명을 고쳤다. 상대 플랫폼 담당자가 실제 UI·기본값·제약을 독립 재검토했다. 양 도움말과 검사 자료의 속성 13문단은 정확히 같으며 최종 앱의 도움말 메뉴에서도 1.12 본문을 확인했다. 포함 도움말과 제품 입력은 후보를 만든 뒤 변경하지 않았다.

Mac 정상 종료 검사의 두 만료 시도는 성공에서 제외했다. CUA의 바깥 앱 경로 선택 지연과 전체 화면 관찰 중 검사 도구의 600초 한도가 만료되어 호스트가 종료됐으며, 남은 연결 오류 창은 정상 종료의 증거가 아니다. 원인을 확인하지 않은 제품 결함이나 전체 화면 안정성 통과로 기록하지 않고, 정리 후 새 실행에서 실제 창 닫기·Command+Q와 호스트 exit0을 확인한 두 결과만 포함했다. 작성자와 다른 검토자가 보고서의 실제 실행 파일·로그·해시와 과장 없는 범위를 대조했다.

실행 범위는 Apple Silicon Mac과 Wine x64이며 물리 Windows x64/ARM64·Intel Mac·최소 OS·Direct3D 11·전체 화면 반복 전환·장기 사용·IME/접근성/다중 모니터는 미확인이다. 실제 AI 제공자 호출과 최종 HTML 브라우저 경로도 이번 검사로 증명하지 않는다. 로컬 서명은 Apple 공증·Windows 게시자 서명이 아니다. 소스·배포 일치와 성공/제외 시도의 상세 근거는 [검증 기록](VERIFICATION.ko.md)을 따른다.

최종 문서 일치 검사도 작성자 외 검토했다. 예제 보고서의 경로만 따르던 검사에 프로젝트·대상별 정확한 15개 파일명과 이전 백업 12개 수의 단언을 추가했다. 예제의 호스트·도움말·템플릿·재사용 검사 보고서 해시도 현재 배포에 직접 연결해 다시 확인했다. 이는 문서·산출물 일치 검사이며 새로운 실기기 실행이나 재현 가능한 빌드를 증명하지 않는다.

## 1.11 프로젝트 공용 함수 · 2026년 11월 19일

Go의 엄격한 디코딩 → 중앙 정의와 모든 레벨의 타입/참조 검증 → 원자 logicSet·AI 변경안 → 자동 저장/이력/수정 번호 → 별도 엔진·작업 문맥 → JS 호출 범위/예산 → AppKit·Win32 폼을 추적했다. Go와 JS 작성자가 서로의 구현을, 양 OS 담당자가 상대 폼과 경계 테스트를 독립 검토했다. 새로운 실제 파이프·AI·내보내기 테스트도 작성자 외 검토자가 입력·상태·오류·원본 보존 판정을 확인했다.

| 발견 사항 | 조치와 같은 경로의 재확인 |
| --- | --- |
| 공용 선언 검증이 되더라도 자식 규칙 편집기의 검증에는 library 문맥이 누락됐다. | Mac RuleEditor까지 같은 별도 문맥을 전달하고 실제 AppKit 자식 적용·호스트 저장을 다시 검사했다. |
| 제출한 내용과 같은 이전 state를 새 저장 승인으로 오인할 수 있었다. | 두 UI 모두 logic·library·editLevelId 외에 제출 전과 다른 비어 있지 않은 revision을 요구한다. 이전 revision·다른 library/레벨은 pending을 유지하고 실제 새 commit에서만 닫는다. |
| Go의 HTML 문자 escape가 JS/네이티브보다 공용 목록의 바이트 예산을 크게 계산했다. | 엔진 start/job 전용 compact UTF-8 인코더를 도입하고 HTML 내보내기의 안전한 escape는 유지했다. `<>&/`·U+2028/2029·한국어·이모지의 정확 512KiB/+1·실행합계 3MiB/+1 경계를 대조했다. |
| 첫 인코더가 잘못된 UTF-8을 대체하고 float64 변환으로 7.0/큰 정수 표기를 바꿨다. | strict JSON/UTF-8·surrogate 검사와 UseNumber를 적용했다. 독립 검토자가 같은 재현 입력 및 Mac의 524288바이트 golden을 다시 실행해 거부/정밀도/바이트 보존을 확인했다. |
| 행동이 없는 레벨에서 기본 빈 폼을 적용하면 logic이 추가되고 장면 형식이 5로 바뀌었다. | 새 contextual 요청에서 원래 absent+정확한 최소 emptylogic1만 absent로 보존한다. UI ack도 이 경우만 의미상 일치로 인정한다. Mac·Windows 실제 호스트에서 빈 적용/공용 정의만 저장/undo·redo/새revision 승인과 기존 explicit logic·logic4 보존을 검사했다. |
| Windows 새 Studio fixture가 local 결과를 공용 결과로 덮거나 이전 edited.json을 재사용할 수 있었다. | 서로 다른 결과 변수를 사용하고 실행 전 산출물을 제거했다. 실제 새 요청·local3/project99를 검사하도록 고친 뒤 같은 O2 Studio 경로를 통과했다. |

최종 후보 회귀에서 기존 Python 검사의 catalog3/engine2 기대값이 남아 실패했다. 행동·수식·함수의 카탈로그 기대값만 4로, 에셋 작업 응답을 3으로 맞추고 기존 프로젝트 형식/실행 단언은 유지했다. 두 임시 Go 진단 자료의 main 중복은 `//go:build ignore`로 일반 패키지 탐색에서 제외했으며 파일명 직접 실행은 유지했다. 수정 후 전체 race·vet·gameplayer와 Node 119가 통과했다. 네이티브 내보내기 세 대상은 skip 없이 검사했고 자격 증명 실저장·설치 Ollama opt-in만 환경 조건 없이 건너뛰었다.

Windows 실제 내장 UI의 첫 테스트 자료는 Level에 허용되지 않는 name 필드를 넣어 프로젝트가 거부되고 카탈로그 안내가 나왔다. 직접 파이프의 unknown field 오류로 원인을 확인하고 fixture를 id/scene 구조로 수정했다. 선택적 빈 assets의 생략과 player state의 작성 메타데이터 제외도 실제 계약에 맞춰 fixture를 수정하고 통과했다. 테스트 파일 UTF-8을 명시해 기본 로캘 의존을 제거했다. 이 실패를 정상 초기 로딩의 제품 결함으로 분류하지 않는다.

검토된 helper·세 게임 템플릿·호스트를 1.11.0 build12로 동기화했다. 별도 후보에서 전체 자동 검사·9개 호스트 통합·형식 8/7/6 내보내기·Mac7건·Wine의 실제 내장 UI와 게임을 검증하고 같은 바이트를 공식 release에 게시했다. 기존 1.10은 전체 백업으로 보존했다. 원본JSON4개를 유지하며 예제 12개도 동기화했다. 게시 스크립트의 고정입력/검증/이동/백업/실패 범위를 독립 검토했고 212개 제품 입력 해시·배포 파일/권한·내장UI/템플릿/도움말을 최종 대조했다. 실패 자료를 성공 결과로 집계하지 않으며 실제 기기/서명 범위는 [검증 기록](VERIFICATION.ko.md)을 따른다.

최종 문서 검사기도 독립 검토했다. 결과에 고정 개수를 적으면서 실제 예제 목록의 누락을 거부하지 않던 빈틈을 찾아 정확한 4개 프로젝트×3대상 집합·중복/누락·대상 경로·원본 키 4개와 제품 입력 212개를 명시 검증했다. 수정 후 [문서·배포 대조](../build/qa-project-functions-docs-report.json)를 통과했으며 제품 파일은 후보 빌드 이후 바뀌지 않았다.

## 1.10 동적 행동과 재사용 함수 · 2026년 11월 17일

Go의 엄격한 디코딩·행동 트리 선행 예산 → 함수 서명 등록·타입/참조/충돌 제약 → logicSet·AI 변경안·프로젝트 포탈 검증 → 형식 7 저장·복원 → JS 호출 프레임·분기·반환·구체 행동 → 네이티브 폼을 추적했다. Go·JS 작성자가 서로의 저장/검증/실행 코드를 독립 검토했고 양 OS 작성자가 상대 폼과 공용 값·행동 트리를 교차 검토했다. 새 파이프·내보내기 검사의 실제 입력·상태·원본/배포 초기값 판정 경로도 작성자 외 검토자가 확인했다. 최종 배포본과 게임에서도 같은 흐름을 검사했으며 대상별 실행 범위는 검증 기록에 구분한다.

| 발견·검토 대상 | 조치와 재확인 |
| --- | --- |
| 기존 직접 문구 161~240자를 새 계산 문자열 한도로 잘라내면 저장 호환성이 깨진다. | 직접 문구 240자와 AST 160자를 구분하고 Go/JS·양 폼에서 보존한다. Windows UTF-16 입력 용량과 코드포인트 수를 구분한 경계 검사를 추가했다. |
| 함수 삭제·시그니처 변경 때 연결을 지우거나 탭 진입만으로 형식을 올릴 수 있다. | 사라진 함수/인자와 기존 AST를 표시·보존하고 전체 적용에서 검사한다. 함수 추가 후 삭제는 기존 행동 1을 유지하고 기존 행동 3은 낮추지 않는다. |
| 호출 인자·지역값 초기화·결과 대입 오류에서 함수 문맥이 빠졌다. | arguments.ID·locals[index]·result 경로와 호출 체인을 보강했다. 선언순 인자 평가·enum 반환 대입 실패를 같은 경로로 재검사했다. |
| 분기 뒤 도달하지 않는 코드나 호출되지 않는 함수에 잘못된 참조·포탈이 남을 수 있다. | 모든 함수·양 갈래를 저장 전에 검사한다. 함수 선언 순서와 재귀 실행을 분리하고 프로젝트 목적지 검증도 전체 행동을 순회한다. |
| 실제 게임의 행동 변환이 축별로 일부만 적용될 위험이 있다. | 대상·모든 XYZ를 먼저 평가·검증하고 합성 계층을 검사한 다음 물리/표시를 변경한다. 한 행동의 오류와 이미 끝난 이전 행동의 효과를 구분한다. |
| 기존 Studio 회귀가 교체된 행동 트리의 자식 편집기를 놓쳤다. | fixture를 실제 ActionTree.child 경로와 즉시 판정으로 수정하고 같은 Metal/OpenGL 전체 편집 흐름을 다시 통과했다. 제품 오류로 분류하지 않는다. |

전체 Go `go test -race ./...`, `go vet ./...`, `go test -tags gameplayer ./...`와 Node 108개, 템플릿 생성/검증 계약 3개 테스트군을 통과했다. 초기 검사는 내장 형식 6 템플릿으로 새 내보내기를 포함하지 않았고, 최종 형식 7 템플릿 동기화 뒤 전체 race 검사에서 세 대상 내보내기를 skip 없이 다시 통과했다. 새 QA 호스트에서 함수 작업장의 두 대상·재귀·왕복·E 유지·저장/자동 저장·undo/redo와 6개 VM 오류 복구를 확인했고 실제 1.9의 형식 7 거부·원본 보존도 검사했다. OpenAI 정상 응답·Ollama 검증 실패 후 재시도는 모의 전송 검사이며 실제 제공자 생성은 미확인이다.

Mac의 함수·기존 폼·전체 Studio Metal/OpenGL·통신/종료 검사는 [보고서](../build/qa-functions-macos/report.json)에 기록했다. Windows 최신 O2 전체 회귀·실제 Windows 호스트 함수/게임·종료/OpenGL과 템플릿/배포 동기화는 완료했으며 [로드맵](ROADMAP.ko.md)과 [검증 기록](VERIFICATION.ko.md)을 갱신한다. 1.10.0 build 11의 소스·내장 UI·템플릿·CPU·서명/해시를 대조했고 함수/기존 수식 게임과 예제 9개를 검증했다. 새 게시 스크립트의 고정 경로·원본/후보/목적지 해시·개별 원자 교체는 작성자 외 검토자가 확인했다. Windows Manager의 Wine 서버 진단은 성공 종료와 별도로 원인 미확정으로 남긴다. 함수 공유 라이브러리·복합 자료형·호출 디버거와 실기기/서명 검증을 완료로 표시하지 않는다.

## 1.9 값·수식과 이벤트 데이터 · 2026년 11월 17일

CORE-03의 수식·변수 참조·타입 신호를 검토했다. Go의 엄격한 입력 디코딩 → 타입/문맥 검사 → logicSet·AI 변경안 → 프로젝트 전체 검증과 원자적 저장 → 형식 6 승격·자동 저장 재개 → 엔진 2/프로젝트 6 실행 → 스칼라 상태의 레벨 왕복 → 네이티브 게임 내보내기를 추적했다. JS 작성자와 별도 Go 작성자가 서로의 검증·평가 코드를 대조했고 Mac·Windows 작성자는 상대 플랫폼의 폼·초안·호스트 적용 경로를 교차 검토했다. 새 테스트도 작성자 외 담당자가 검토했다.

| 발견·검토 대상 | 조치와 같은 경로의 재검증 |
| --- | --- |
| 새 AST 디코더의 Go 필드에 소문자 JSON 태그가 없으면 엄격한 필드 검사에서 정상 노드를 거부한다. | kind/variable/field/op/value/args 태그를 명시하고 실제 저장 입력의 각 노드·미지원 키·중복 키·대소문자를 검사했다. |
| 행동 1은 signals가 없어야 하고 행동 2는 빈 signals 배열도 보존해야 한다. | 버전별 필수 필드·직렬화를 구분했다. 형식 승격·미래 버전 거부·기존 상수 의미와 형식 보존·새 형식 자동 저장 재개를 검사했다. 실제 1.8은 형식 6을 원본 변경 없이 거부했다. |
| 동적 문자열 비교를 대입과 동일하게 제한하면 유효한 비교까지 거절하며, 반대로 모든 비교를 풀면 기존 직접 상수 검사가 느슨해진다. | Go/JS/양 OS의 직접 원시값·literal 객체 허용 상태 검사와 동적 수식 타입 검사·실행 시 대입 검사를 맞췄다. 직접/동적 비교·오대입·단락 평가·중간 수치 초과·노드/깊이·처리 예산 경계를 다시 검사했다. |
| Mac 폼에서 목적 변수 변경이 입력한 상수를 기본값으로 덮어썼다. | 원시값과 AST를 보존하고 새 타입과 맞지 않으면 적용을 막았다. 실제 AppKit에서 숫자 37 보존과 숫자→불리언 변경 거부를 재현·확인했다. |
| Mac 선택 필드 처리가 타입 있는 문자열 신호의 빈 payload를 생략했다. | 빈 문자열도 존재하는 전달 값으로 유지하고 실제 폼 재열기·타입 신호·호스트 적용으로 다시 검사했다. |
| 앱의 도움말이 새 웹 설명서가 아닌 이전 native-help.ko.txt를 표시했다. | 실제 help→document 경로에 맞춰 네이티브 설명서를 1.9로 갱신했다. 독립 재검토 후 게임 템플릿과 편집기를 다시 패키징했다. |
| 호환성 검사 스크립트가 legacy 실행 파일 인자를 프로젝트 경로로 덮어썼다. | 프로젝트 변수 이름을 분리했다. 실제 1.8 지정/미지정 두 경로를 재실행했다. 제품 오류와 테스트 결함을 구분한다. |
| Windows 회귀가 창 소유권 확인 전에 제목을 읽거나 다른 프로세스의 첫 검색 결과를 선택할 수 있었다. | PID·정확한 실행 경로·owner를 먼저 확인하도록 보완했다. 독립 재검토 후 같은 Manager 통합과 9개 수식 모달 경로를 다시 통과했다. 테스트 모달 메시지 수명/정리 보완을 제품의 정상 종료 수정으로 표시하지 않는다. |

전체 Go race·vet, gameplayer 태그 검사, Node 93개와 템플릿 계약 3개 테스트군을 통과했다. 최신 템플릿을 넣은 전체 race 검사에서 TestNativeExportTargets의 세 대상을 skip 없이 실행했다. OS 자격 증명 실저장·설치된 Ollama 검사는 opt-in 환경이 없어 건너뛰었다. 수식 실험실의 실제 호스트·구버전 거부·원본 보존·레벨 왕복·재시작·저장·실행 오류 복구, 양 OS 실제 네이티브 폼과 엔진 통합을 확인했다. 최종 편집기·게임 파일별 결과는 [배포 검증](VERIFICATION.ko.md)에 구분한다.

OpenAI와 Ollama의 요청 생성·재귀 스키마 전달·응답 검증·새 형식 적용을 모의 전송으로 검사했다. OpenAI는 한 번의 정상 응답을, Ollama는 잘못된 참조가 있는 첫 응답 거부 후 검증 오류를 전달해 재시도하는 경로를 확인했다. 실제 모델 지원이나 생성 성공을 검증한 것은 아니다. [공식 Structured Outputs 문서](https://developers.openai.com/api/docs/guides/structured-outputs#recursive-schemas-are-supported)의 재귀 구조를 사용하며 깊이·노드·타입·참조는 호스트에서 다시 검사한다. API 키나 실제 외부 요청을 사용하지 않았다.

배포본은 **1.9.0 build 10**, 템플릿 계약 **2 / 프로젝트 6 / 메시 2 / UI 1 / 엔진 2**다. 공식 helper·템플릿·최종 편집기의 CPU·바이트·체크섬·중첩 로컬 서명과 내장 리소스를 대조했다. 기존 1.8은 별도 검증용 백업으로 보존한다. 실제 Windows x64·ARM64·Intel Mac, 이번 D3D11·IME·접근성·다중 모니터·장시간 검사와 실제 AI 제공자·최종 HTML 브라우저/Worker는 미확인이다. Apple 공증·Windows 게시자 서명은 미적용이다.

## 1.8 통신 계약·취소·연결 수명 · 2026년 11월 17일

네이티브 UI의 시작 인사부터 Go 호스트의 명령 처리, 일회성 제작 작업과 플레이 자식, 프레임·메시 수신, 정상 종료·오류 화면까지 데이터 흐름을 검토했다. 작성자와 다른 담당자가 Mac·Windows 브리지, 호스트 큐와 종료, 엔진/작업 계약, 템플릿 검증을 교차 검토했다. 프로젝트 형식은 5·메시는 2를 유지하며 UI 통신 1·엔진/작업 통신 2를 도입했다. 오래된 UI·호스트·템플릿 조합은 편집이나 출력 파일 교체 전에 거부하고, 기존 제작 파일 형식 1~5의 읽기·복원은 유지한다. 진단용 HTTP/SSE는 기존 버전 1 어댑터를 유지한다.

| 발견 사항 | 수정과 같은 경로의 재검증 |
| --- | --- |
| UI·호스트가 연결 버전·역할·필수 기능과 메시지의 연결 세대·순서를 확인하지 않았다. | hello/welcome 협상과 세션·순번을 추가했다. 누락·중복·대소문자 별칭·null·실수가 된 정수·잘못된 UTF-8·재전송·다른 세션을 검사했다. 버전 불일치는 원본을 바꾸지 않고 오류 화면에 남긴다. |
| 줄바꿈 전 입력, 인코딩/디코딩 메시와 송수신 큐, 실제 쓰기의 대기에 공통 한도가 없었다. | 읽는 도중 크기를 제한하고 전송 중·UI가 처리 중인 메시까지 큐 예산에 포함했다. heartbeat와 협상·읽기/쓰기 진행 제한을 적용했다. 초과·부분 패킷·읽지 않는 상대·끊긴 출력·연결 단절을 실제 파이프로 재현했다. 예산은 페이로드 한도이며 프로세스 RSS의 절대 한도로 표현하지 않는다. |
| Windows가 연속 입력을 합쳐 짧은 E 누름·해제가 사라질 수 있었다. | 입력은 순서대로 전달하고 완전한 인접 프레임만 합친다. 혼잡한 Win32 파이프에서 순간 입력·누적 점프·키 해제와 프레임 경계를 검사했다. |
| 출력 큐가 가득 차면 그 실패 이유도 같은 큐에서 거부됐다. | 미전송 일반 메시지를 버리고 전송 중 한 줄과 마지막 오류 메시지를 보존한다. 최대 순번도 오류용으로 남겼다. 가득 찬 큐의 이유 전달을 독립 race 검사로 재확인했다. |
| 초기 기본 장면 생성이 호스트의 협상 이후 감시·종료를 지연시켰다. | 취소 가능한 비동기 작업으로 옮기고 완료 세대를 확인한다. 준비 중 ping·quit와 자식 정리를 재현했다. |
| Unix stdout 단절이 SIGPIPE로 호스트를 종료해 defer의 자식 회수를 건너뛸 수 있었다. | Unix에서 SIGPIPE를 무시해 쓰기 오류가 취소·회수 경로로 들어가게 했다. 실제 플레이 중 출력을 끊어 호스트 exit 1과 해당 호스트가 만든 자식의 종료를 독립적으로 확인했다. |
| Windows에서 취소 상태 확인과 다음 ReadFile/WriteFile 사이에 한 번의 취소가 빗나갈 수 있었다. | 감시 스레드를 먼저 시작하고, 취소 후 두 작업 스레드가 끝날 때까지 CancelSynchronousIo를 반복한다. I/O 직전 정지 지점을 주입한 읽기·쓰기 경쟁 상태와 스레드 생성 실패를 검사했다. UI 스레드에서 join하지 않는다. |
| quit를 큐에 넣거나 쓰기만 끝낸 직후 UI를 닫으면 남은 호스트 출력이 실패했다. Mac 중첩 종료 루프의 메인 큐 대기도 정지할 수 있었다. | 양 UI는 비동기로 quit를 보내고 총 5초 한도 안에서 호스트 EOF까지 계속 읽는다. Mac 종료 콜백은 해당 run loop 모드로 전달한다. 호스트는 미전송 일반 큐를 버리고 진행 중 한 줄과 자식 정리를 마친 뒤 stdout을 닫는다. 지연된 출력·EOF·준비/플레이 중 종료를 회귀로 확인한다. |
| 일회성 작업의 첫 JSON 뒤 데이터, 무제한 결과 수집, 플레이 장면과 전체 시작 패킷의 한도 차이가 있었다. | 공용 enginewire 계약과 요청 ID·버전·요청/응답 한도·단일 문서 검증을 추가했다. VM 작업의 취소, 작업 그룹의 등록/닫기 동기화, 자식 회수와 늦은 결과 배제를 검사했다. |
| 템플릿의 프로젝트/메시 버전만으로는 새 통신 호환성을 판정할 수 없었고 Python 검증기는 UTF-16/32 JSON도 받아들였다. | 템플릿 계약 2에 UI/엔진 버전과 세 대상 해시를 넣고 출력 임시 파일 생성 전에 검증한다. 생성기·Go·Python 검증기의 필드/UTF-8 정책을 맞췄다. 구계약·변조·누락·BOM/UTF-16/32 거부와 기존 출력·제작 원본 보존을 검사했다. |

Windows 테스트에서 Python→Wine의 상속 Unix fd와 실제 Windows 호스트의 Win32 CreatePipe가 다름을 확인했다. 실제 제품과 같은 CreatePipe 릴레이로 장애를 재현했고 임시 PeekNamedPipe/CancelIoEx 우회는 제품에 남기지 않았다. 테스트 자체의 BufferedReader 정리 경합은 raw 읽기로 수정했다. 실제 창 종료 회귀는 테스트가 생성한 고유 실행 파일 경로·창 프로세스와 부모 프로세스 소유권을 확인해 기존 사용자 창과 구분한다. Stop 버튼이나 제목만으로 첫 프레임을 판정하지 않고 실제 프레임의 상태 표시를 확인한다.

직접 파이프 fixture는 quit를 flush한 뒤 stdin만 닫고 마지막 출력을 계속 읽는다. 독립 리뷰에서 종료 중 손상 JSON/순번 오류와 이미 exit 7로 끝난 호스트를 성공으로 처리할 수 있음을 발견했다. reader 종료·남은 예외·공통 종료 코드 검사를 추가하고 실제 fake peer 4건과 최종 행동 회귀로 재확인했다. Windows 행동 중계는 스레드 중지·join을 먼저 확인하고, 실패해도 중첩 finally로 호스트와 UI 정리를 수행한다. 해당 테스트 수정은 배포 바이트를 바꾸지 않는다. 성공한 중계 실행에 남은 Wine 경고와 환경 한계는 [검증 기록](VERIFICATION.ko.md)에 명시한다.

최종 호스트의 통신 장애 16개, 전체 Go race·vet·gameplayer 태그 검사, 템플릿 계약 검사와 Node 79개가 통과했다. 최종 편집기의 기존 행동·변환·공용 에셋·레벨·저장·장애 복구, 세 대상 내보내기와 Mac 게임의 실제 행동·왕복·재시작·원본 보존을 확인했다. `TestNativeExportTargets`의 세 대상은 skip 없이 실행했다. OS 자격 증명 실저장·설치된 Ollama 검사는 해당 opt-in 환경 없이 수행하지 않았다. 네이티브 UI와 최종 배포물의 대상별 확인은 [배포 검증 기록](VERIFICATION.ko.md)에 이어서 기록한다. 실제 Windows x64·Windows ARM64·Intel Mac 실행과 외부 배포 서명/공증을 코드 검사로 대신하지 않는다.

## 1.7 컴포넌트·행동·실행 한도 · 2026년 11월 17일

Mac·Windows 폼 및 내장 명령 → Go 호스트의 검증·편집 이력·저장 → 분리된 엔진 → 행동·물리·메시 → 네이티브 게임 내보내기 흐름을 교차 검토했다. 호스트 데이터는 런타임 담당자가, 공용 JS는 Windows 담당자가 검토하고 네이티브 UI도 플랫폼 담당자끼리 재검토했다. 형식 5는 일반 엔티티·네 종류 컴포넌트·타입 변수·조건·행동을 저장하며 이전 1·2·3·4의 읽기 의미를 유지한다. 사용자 스크립트 실행은 도입하지 않았다.

| 발견 사항 | 수정 및 같은 경로의 재검증 |
| --- | --- |
| 자동 저장 읽기가 형식 3·4만 분기해 형식 5 프로젝트를 다시 시작할 때 복원하지 못했다. | 형식 5를 읽기 경로에 연결하고 실제 호스트를 종료·재시작해 제작 파일과 일치하는지 검사했다. 잘못된 단일 장면 형식 3을 자동 승격해 숨기지 않도록 회귀를 추가했다. |
| 표시·충돌 런타임 맵의 null이 false로 바뀔 수 있었다. | 명시적 불리언만 받으며 잘못된 null을 거부한다. 제작 데이터·방문 상태의 타입·참조·수치 한도를 별도로 확인했다. |
| 짧은 E 입력과 레벨 로딩 중 입력이 사라지거나 이전 방문의 누름이 재실행될 수 있었다. | 누적 interact를 0도 포함해 전송하고, 방문 기준 누계로 보정한다. 짧은 탭·유지한 E·왕복·일시 정지·재시작을 실제 엔진으로 검사했다. |
| 일반 엔티티 컨트롤러가 장면 속도와 다른 값을 사용하거나 편집 이력을 공유할 수 있었다. | 변경 경로에 따라 두 값을 동기화하고 컴포넌트·컨트롤러를 복사한 뒤 바꾼다. 속도 적용과 원본 불변성을 검사했다. 게임 변수 정의도 모든 선언 레벨을 한 이력에서 갱신하며 전체 검증 실패 시 적용하지 않는다. |
| 움직이는 동적 물체를 회전하면 제작 위치로 돌아가거나 속도를 잃었다. | 현재 월드 위치·선속도·각속도를 보존한다. 낙하 중 회전 전후의 위치·속도 회귀를 통과했다. |
| 도착 지점의 trigger가 즉시 새 enter를 발생시킬 수 있었다. | 도착 시 감지 집합을 초기화하고 이탈·재진입 또는 새 E 입력에서 실행한다. start 이벤트는 방문마다 실행하는 별도 계약으로 유지했다. |
| 틱 처리 예산만으로 start→portal의 레벨 간 무한 왕복을 막지 못했다. | 호스트와 HTML 조정기에 세션 전체 예산을 둔다. 0.25초 미만 방문의 연속 전환 16회, 실제 10초의 전환 32회까지 허용한다. 느린 로딩·정확한 시간 경계·타이머 반복·17번째 거부·재시작·원본 보존을 검사했다. |
| 일반 엔티티의 OBJ 교체가 성공해도 기본 상자가 보였고, model 표시에서 모델 복원이 거절됐다. | 선택 외형 교체는 render.model을 활성화하고 복원은 model 표시를 box로 바꾼다. 프로젝트 에셋 재가져오기는 인스턴스의 표시 선택을 보존한다. 표시 없는 엔티티와 기존 상자·모델의 교체·복원·실행 취소를 실제 호스트에서 검사했다. |
| 마지막 컴포넌트 제거와 시트 종료에서 데이터·수명 문제가 있었다. | 빈 components 객체를 유지하고, Mac 시트의 창 수명을 종료 처리까지 보유한다. 호스트 승인·거부·초안 보존·외부 변경 충돌과 마지막 컴포넌트 삭제를 다시 검사했다. |

AI 패치는 공용 카탈로그를 바탕으로 변환·컴포넌트·logic 변경안을 검증하며 미지 필드를 버리지 않는다. 실제 API 호출 성공을 이번 검토의 결과로 주장하지 않는다. 정해진 데이터 형식·실행 예산과 프로세스 분리는 OS 수준의 보안 샌드박스가 아니며 외부 스크립트·확장 권한은 RUN-03의 후속 범위다.

Node 79개, 전체 Go 레이스 검사, go vet와 최종 호스트의 형식·에셋·내보내기 회귀를 실행했다. [형식 5 독립 게임 검사](../tests/behavior_export.py)는 내보낸 Mac 실행 파일로 초기값·상태 수명·순환 제한·서명을 확인한다. [배포 일치 검사기](../tools/verify_release.py)는 파일 목록·해시·아키텍처·서명과 내장 템플릿/UI를 대조하며, Mac 재서명 차이는 실행 코드·상수·데이터 섹션으로 확인한다. ditto가 만든 AppleDouble은 표식과 대응 원본을 검증한 경우에만 별도 메타데이터로 인정한다. 격리된 복사 자료의 추가 파일·내용·메타데이터·해시 변조 거부도 확인했다. 실제 OS·GPU별 결과와 한계는 [배포 검증](VERIFICATION.ko.md)을 따른다.

## 형식 5 개발 중 Mac 행동 시트 수명 · 2026년 11월 17일

아래는 최종 패키징 전 검토 기록이다. 이후 최종 실행 파일의 결과는 위 1.7 절과 배포 검증 기록을 따른다.

실제 Studio에서 행동·컴포넌트 저장을 호스트가 승인한 직후 시트를 닫는 경로에 충돌이 있었다. `endSheet:`의 완료 처리에서 편집 컨트롤러가 해제된 뒤 `self.window`를 다시 읽던 문제다. 창을 ARC의 강한 지역 변수로 보유한 뒤 시트를 닫고, 이후에는 self를 참조하지 않도록 수정했다.

Windows 담당자가 Mac의 종료 함수를 독립 검토했다. 정상 취소·호스트 승인·중첩 편집·재호출 경로에서 창 수명과 `sheetParent` 조건을 확인했으며 추가 발견은 없었다. Mac 담당자는 같은 Studio→호스트 저장 승인→시트 종료 경로를 Metal/OpenGL에서 다시 실행해 정상 종료를 확인했고, 별도 네이티브 폼 회귀도 통과했다. 당시에는 형식 5 개발 소스의 검증이었으며 최종 배포물 확인이 남아 있었다. [최신 실행 범위](VERIFICATION.ko.md)

## 1.6 변환·계층·형식 4 · 2026년 11월 17일

작성자와 다른 검토자가 네이티브 입력 → 호스트 검증·저장 → 제작/플레이 자식 → 메시·프레임 → Mac·Windows GPU → 게임 내보내기 경로를 검토했다. 부모를 포함한 전체 affine 행렬을 전달하고 메시를 단위 로컬 좌표로 통일했다. 제작 데이터와 계산 행렬은 `state.scene`·`state.transforms`로 분리하며, 형식 4와 기존 1·2·3의 읽기·저장 경로를 확인했다.

| 발견 사항 | 수정과 재검증 |
| --- | --- |
| Go JSON 디코더가 null 숫자, 키 대소문자 차이, 중복 키와 일부 알 수 없는 필드를 손실 없이 보존하지 못했다. | 필수·선택 필드, 메시 배열과 중첩 객체를 엄격히 검증한다. 제작 Scene의 null 거부와 AI/native Object 패치의 nullable 계약을 구분했다. 잘못된 파일을 연 뒤 원본·현재 프로젝트 보존을 검사했다. |
| 플레이 방문 정보가 제작 데이터의 엄격한 검증과 충돌했다. | `visit`·`arrivalGateId`는 플레이 시작 경로에서만 별도로 검증하고 파일에는 저장하지 않는다. 포탈·재시작과 제작 원본 보존을 다시 검사했다. |
| 원격 AI 스키마는 아직 새 변환을 작성하지 못하고 부모 좌표의 의미를 몰랐다. | 기존 변환을 패치에서 보존하고 프롬프트에 로컬 좌표 의미를 명시했다. 새 변환 생성은 내장 명령·네이티브 편집 범위로 설명한다. |
| 움직이는 부모 아래 정적 자식의 기울어진 충돌체가 화면과 달라졌다. | 전체 합성 행렬로 충돌체 모서리를 갱신한다. 독립 검토자가 표시 모서리 8개와 물리 모서리 8개를 비교하고 같은 회귀를 통과했다. |
| 변환된 큰/작은 모델의 선택·초점 범위와 ID 속 숫자의 명령 해석에 문제가 있었다. | affine 역행렬·변환 반경·카메라 범위를 적용하고 대상 이름의 숫자를 각도와 구분했다. 공유 C++ 및 Node 회귀를 통과했다. |
| Windows의 기본값 적용이 기존 장면을 형식 4로 올렸다. | 기본 배열 생략, 물리 안내 및 실제 Win32 대화상자 회귀를 추가했다. 독립 Mac 담당자가 다시 검토했다. |

템플릿 manifest의 프로젝트/메시 계약과 압축 자산 체크섬을 내보내기 전에 확인한다. 이 검사는 네이티브 UI의 실행 시 기능 협상을 대신하지 않으며 RUN-01에 남아 있다. 전체 Node 59개, Go 레이스·vet, 최종 호스트의 변환·에셋·게임 내보내기 통합 검사, 실제 Mac 및 Wine UI/게임 검증을 통과했다. 소스 helper와 최종 포함 실행 바이트도 대조했다. 실기기·GPU별 미확인 범위는 [배포 검증](VERIFICATION.ko.md)에 기록했다.

## 1.5 네이티브 게임 배포 · 2026년 11월 17일

- **런타임 경계**. 빌드 태그가 편집기와 게임 진입점을 결정한다. 독립 게임은 배포한 프로젝트만 읽고 임시 작업 폴더를 사용한다. 편집기 자격 증명·설정 로딩과 자동 저장을 호출하지 않으며, 편집·파일 저장 명령을 거부한다. 엔진 자식과 메시 작업은 같은 배포 실행 파일로 시작해 재배포 후에도 동작한다.
- **공용 엔진**. 기존 포탈·물리·진행 상태 구현을 재사용한다. 시작 레벨을 편집 레벨과 독립적으로 선택하고, 입력·일시 정지 상태는 레벨 이동 중 유지한다. 재시작과 자식 프로세스 오류에서는 이전 세션의 결과를 무시한다. 게임 모드의 state는 설정·편집 이력을 노출하지 않는다.
- **파일 생성**. 출발 문서를 변경하지 않는 내보내기 스냅샷, 교차 플랫폼 실행 템플릿, EXE 데이터 크기·체크섬, MAC ZIP 파일 구성과 권한을 검사한다. 실패·취소 시 기존 출력 보존과 임시 파일 정리, 비동기 내보내기 중 종료 수명도 독립 검토했다.
- **발견 및 수정**. 압축된 실행 파일을 ZIP에 복사하면서 한글 앱 이름의 UTF-8 플래그가 누락되어 실행 파일과 리소스가 서로 다른 폴더로 풀렸다. 플래그를 명시하고 실제 Python ZIP 추출·이동·실행 및 회귀 검사로 확인했다. 긴 유니코드 이름은 파일명만 문자 경계를 지켜 줄이고 창 제목은 원문을 보관한다.
- **앱 서명**. 실행 파일만 미리 서명한 초기 앱에서 번들 리소스 검증이 실패했다. Go 도구 체인의 서명 형식을 바탕으로 앱 정보·프로젝트·라이선스·아이콘 및 두 아키텍처의 UI 코드 해시를 봉인하도록 수정했다. Apple 도구로 모든 아키텍처의 엄격한 중첩 서명 검증과 게임 데이터 변조 탐지를 확인했다.
- **화면과 입력**. 레벨 전환·재시작 때 첫 게임 프레임이 오기 전 제작 위치가 잠깐 표시되는 경로를 수정했다. 양 플랫폼의 게임 창에서 일시 정지·재시작·전체 화면·라이선스와 첫 프레임 표시를 검토했다. [배포 검증](VERIFICATION.ko.md)

## 1.4 한 프로젝트에 여러 레벨 · 2026년 11월 11일

- **저장과 호환성**. 레벨·액터 ID와 목적지를 검증한 뒤 프로젝트 전체를 원자적으로 교체한다. 저장 실패 시 기존 문서와 실행 취소 기록을 유지한다. 이전 형식 1·2 파일을 열고 레벨을 추가할 수 있고, 진단용 단일 장면 저장으로 여러 레벨의 파일을 덮어쓰려 하면 충돌을 반환한다.
- **에셋과 실행 비용**. 프로젝트 검증 시 공유 메시를 한 번 검증하며, 레벨별 메시 생성과 플레이 자식에는 실제 배치된 모델만 전달한다. 프로젝트 파일은 배치 전 모델도 보존하고, 게임 HTML은 모든 레벨이 사용하는 모델의 합집합을 한 번 포함한다.
- **포탈과 프로세스**. 레벨 전환 직전 입력과 방문 상태를 전달하고 새 방문마다 프레임 큐를 생성한다. 세션 ID와 리비전을 검사해 늦게 끝난 자식의 프레임·메시가 현재 레벨을 덮어쓰는 일을 막는다. 도착 관문 삭제 시 플레이어 시작점으로, 목적지 레벨 삭제 시 일반 관문으로 복구하며 실행 취소도 함께 확인했다.
- **첫 프레임**. 독립 검토에서 내보낸 플레이어가 첫 Worker 응답 전에 제작 당시의 플레이어 위치와 수정을 잠깐 표시하는 경로를 발견했다. 도착 위치·수집 상태·시간을 즉시 적용한 뒤 카메라를 맞추고, 첫 프레임이 지연되는 회귀 테스트를 추가했다. [뷰포트 테스트](../tests/engine.test.cjs)
- **실행 경로**. 양 플랫폼의 네이티브 UI, 파이프 기반 저장·재열기·양방향 여행, 오프라인 HTML의 키보드 조작과 최종 승리까지 점검했다. [검증 결과](VERIFICATION.ko.md)

## 1.3 프로젝트 에셋 · 2026년 11월 11일

네이티브 드로어에서 Go 호스트, OBJ 해석 자식 프로세스, 장면 검증, GPU용 삼각형과 충돌체 생성, 저장·복원 및 HTML 플레이어까지 데이터 흐름을 검토했다.

- 두 플랫폼의 가져오기 대기 상태가 중간 진행 알림에 의해 해제돼, 검색 중에 두 번째 모델을 가져오면 새 항목이 선택되지 않았다. 진행 중 알림을 구분하고 완료 상태에서 새 에셋 ID를 찾아 표시한다.
- Windows의 창 크기를 줄인 직후 일부 미리보기 픽셀이 이전 위치에 남았다. 크기 변경이 끝나면 미리보기 컨트롤을 다시 그리도록 수정했다. 축소 직후 결과와 외부에서 강제로 다시 그린 결과의 모든 RGB 픽셀이 일치했다. 미리보기 메시 계산은 백그라운드에서 수행하고 선택이 바뀌면 이미 지난 결과를 버린다.
- 재사용 액터에는 에셋 ID만 저장한다. 기존 액터의 속성 편집이나 모델의 변경안이 연결 정보를 지울 수 있는 경로를 보완했다. 모델 다시 가져오기는 선택한 에셋 ID만 대상으로 하고, 작업 중 장면이 바뀌거나 새 메시 검증이 실패하면 기존 메시와 연결을 유지한다.
- 한국어 파일명이 운영체제에서 분해형 유니코드로 전달되면 다른 컴퓨터에서 같은 이름으로 찾거나 콘솔에 입력하기 어려웠다. 파일은 사용자가 선택한 경로로 읽고, 에셋 이름은 NFC로 통일한다.
- 이전 편집기는 형식 1에서 모르는 필드를 무시하므로 라이브러리가 있는 프로젝트를 저장하면 에셋을 잃을 수 있었다. 에셋이 생기는 시점부터 형식 2를 기록하고, 기존 형식 1 파일과 액터 내장 모델은 계속 읽는다.
- 외부 모델에 보내는 장면에는 에셋 이름과 ID만으로 배치를 요청할 수 있게 했다. 모의 제공자 요청에서 정점·면 배열이 제외됐고, 기존 액터를 편집한 뒤에도 라이브러리의 원본 메시와 연결이 유지되는지 확인했다.

[파이프 통합 검사](../tests/asset_library.py) · [렌더링 회귀 검사](../tests/engine.test.cjs) · [배포 검증](VERIFICATION.ko.md)

## 1.2 네이티브 레벨 편집기 · 2026년 11월 11일

편집 패널 변경은 Mac과 Windows의 네이티브 UI에서 같은 장면 ID와 호스트 명령을 다룬다. 뷰포트의 투영 행렬과 클릭 좌표에서 만드는 레이가 일치하는지 공용 카메라 코드로 독립 검증했다.

| 검토 대상 | 실행한 확인 |
| --- | --- |
| 원근·상단·정면·우측 투영의 클릭 좌표 | 네 투영과 네 화면비에서 각각 화면 좌표 9개와 거리 3개를 조합했다. 레이 위의 점을 다시 화면으로 투영한 432개 결과가 원래 좌표와 허용 오차 내에서 일치했다. |
| 카메라 초점, 팬, 선택 교차 | 16개 투영·화면비 조합에서 선택 지점이 화면 중앙에 오는지 확인했다. 회전시킨 로컬 메시와 겹치는 두 삼각형에서 앞쪽 교차가 선택되고, 카메라 뒤의 삼각형이 제외됐다. |
| 표시와 플레이의 분리 | AppKit의 실제 두 팝업으로 투영 4개와 셰이딩 2개를 조합해 Metal 뷰포트 출력만 잘라 비교했다. 8개 출력이 각각 달랐다. 우측 직교·와이어프레임에서 플레이하면 게임 시점으로 바뀌고, 중지 후에는 1492×572픽셀의 편집 화면이 전부 일치했다. |
| 아웃라이너와 디테일의 선택 연결 | 별도 AppKit 테스트 창을 실제 Go 호스트에 연결했다. “바위”를 입력해 목록에서 행을 골랐을 때 표시된 디테일 이름을 읽었다. 검색 결과가 0개가 된 뒤 검색어를 지워도 같은 이름과 선택 행이 복원됐다. |
| 뷰포트의 F 키와 클릭 입력 | AppKit에서 “이끼 바위”를 선택하고 상단 직교 뷰에서 F를 눌렀다. 목록을 월드 선택으로 바꾼 뒤 실제 뷰포트 중앙에 마우스 다운·업 이벤트를 보냈다. 디테일 이름이 다시 “이끼 바위”가 됐다. |
| 콘텐츠 드로어와 바이브 콘솔 | 같은 창에서 바위를 골라 추가하고 목록이 한 개 늘어나는지 확인했다. 콘솔로 복귀하고 탭을 접었다 열었다. 창을 축소한 뒤에도 검색·명령·투영·셰이딩과 두 탭의 조작 영역이 창 안에 있었다. Windows x64 호환 환경에서 실제 호스트와 Win32 제어를 연결해 검색, 드로어 배치, 실행 취소, 콘솔, 플레이와 중지를 검사했다. |

Win32에서 드로어의 OBJ 가져오기 버튼 상태를 호스트 메시지가 도착할 때만 갱신해 처음 액터를 선택한 직후에는 버튼을 누를 수 없었다. 액터 선택을 처리하는 디테일 갱신 경로에 버튼 상태를 함께 반영하고, 검색 결과를 골랐을 때 버튼이 활성화되는지 세션 검사에 추가했다. Win32의 한글 조합 중에는 편집기 단축키 처리를 건너뛰어 조합 키를 IME로 전달한다.

AppKit에서는 편집 메뉴의 실행 취소가 텍스트 입력 중에도 장면에 적용되던 문제를 수정했다. 실제 메뉴 단축키로 콘솔의 한글을 되돌리고 다시 실행했을 때 텍스트만 바뀌고 액터 수 24개가 유지됐다. 뷰포트에 포커스를 옮겨 같은 Cmd+Z를 눌렀을 때는 추가한 액터가 사라지고 23개가 됐다. 이어서 Ctrl+Space로 드로어가 열리는 것도 확인했다.

Windows 기본 창과 축소 창을 캡처해 뷰포트, 아웃라이너, 디테일과 버튼 위치를 대조했다. 투영과 셰이딩 메뉴의 화살표가 한글 글꼴에서 빈 상자로 표시돼 GDI 선으로 교체했다. 같은 드로어 화면을 다시 캡처해 두 방향 표시를 확인했다.

공용 카메라 회귀 검사는 [tests/viewport_camera.cpp](../tests/viewport_camera.cpp)에 보관한다. 표준 C++17 컴파일러로 `c++ -std=c++17 tests/viewport_camera.cpp -o /tmp/vibereal-camera-test`를 실행한 뒤 `/tmp/vibereal-camera-test`로 재현할 수 있다. macOS SDK의 libc++ 헤더가 별도 경로에 있는 빌드 환경에서는 배포 검증 기록의 컴파일 명령을 사용한다.

실제 GPU·운영체제 구분과 패키지 검사는 [배포 검증 기록](VERIFICATION.ko.md)에 있다.

## 1.1 네이티브 편집기와 프로세스 분리 · 2026년 11월 11일

Go 실행 파일에서 네이티브 창 생성, 장면 편집·저장, 제작 프로세스 호출, 플레이 세션 생성·정리까지 호출 경로를 추적했다. UI 담당자가 구현한 두 운영체제의 파이프 입출력도 같은 메시지 형식과 대조했다. 아래 복구 검증은 비어 있는 임시 데이터 폴더와 그 테스트가 시작한 실행 파일을 사용했다.

| 발견 사항 | 반영한 조치 | 확인 방법 |
| --- | --- | --- |
| 브라우저 화면 루프의 물리 계산이 길어지면 입력·그리기도 밀렸다. | 기본 UI에 네이티브 창과 GPU 장치를 두고, 세션마다 별도 프로세스에서 게임 규칙과 물리를 진행한다. | 실제 플레이 자식 PID에 SIGSTOP을 보낸 동안 원본 장면을 저장하고 3초 감시 제한 전에 수동 중지했다. 다음 세션에서 움직임과 강체 낙하를 다시 확인했다. |
| 엔진이 입력 파이프에서 멈추거나 프레임 소비가 밀리면 제어 요청이 차단될 수 있었다. | 쓰기를 별도 고루틴에서 처리하고, 누적 점프 횟수를 포함한 최신 입력 및 전체 프레임만 유지한다. 종료는 OS 프로세스 단위로 요청한다. | 실제 테스트 자식에 입력 128건을 동시에 전송했다. 중지·재시작, 비정상 종료, 잘못된 출력, 재구독 교체와 고아 세션 정리를 race detector로 반복했다. |
| UI 패킷 하나의 형식 오류나 소수인 수집 목표가 편집 세션 전체를 멈출 수 있었다. | 디코딩에 실패한 요청은 건너뛰고 창에 입력 오류를 표시한다. 파이프에서 다음 요청을 계속 받는다. | 손상된 JSON 한 줄과 수집 목표 0.5를 차례로 보내 각각 안내를 받았다. 이어서 저장한 프로젝트를 읽어 기존 장면과 일치하는지 확인했다. |
| 이미 플레이 중에 R을 누르면 UI가 기존 키 상태와 점프 누계를 새 엔진에 재사용할 수 있었다. | 기존 세션을 중지한 상태를 먼저 전달해 UI의 포커스·입력을 초기화한 뒤 새 세션을 시작한다. | 플레이 도중 다시 시작을 보내 중지 상태와 새 플레이 상태를 차례로 받고, 다른 자식 PID에서 이동과 물리를 확인했다. |
| 장면 교체 시 늦게 도착한 메시 결과나 예전 프레임이 새 편집에 섞일 수 있었다. | 메시 작업에는 장면 리비전을, 플레이 결과에는 세션 ID를 부여한다. 모델의 충돌 영역은 GPU용 메시와 같은 로컬 좌표·배율에서 구한다. | 추가·실행 취소·다시 실행 뒤 한국어로 낙하를 지정하고 삼각형 OBJ를 적용했다. GPU 버퍼의 정점 3개, 강체의 낙하, 저장 후 재개 시 편집 높이 5를 확인했다. |

공유 시뮬레이션, 저장 호환성, UI를 거치지 않는 장애 재현과 데스크톱 GPU 출력은 각각 독립적으로 점검한다. `go test -race -count=3 ./internal/enginehost`와 `python3 tests/native_pipe.py <실행파일>`를 macOS arm64에서 통과했다. 실제 Goja 제작 프로세스 경로로 기본 숲 장면의 메시 24개와 정점 46,044개를 만들었다. 호스트 테스트 바이너리는 Windows x64·ARM64로 교차 빌드했다. 운영체제와 GPU별 배포물 실행 결과는 [배포 검증 기록](VERIFICATION.ko.md)에 남긴다.

## 1.0 웹 편집기와 네이티브 스냅샷 · 이전 검토 기록

2026년 11월 11일. 런타임, 편집기, 자연어 명령, 네이티브 뷰어, 저장소와 AI 연결 변경을 교차 검토했다. 기능 작성자가 담당한 모듈은 다른 담당자가 사용자의 실제 진입 경로를 통해 다시 검사했다.

| 발견 사항 | 수정 | 재검증 |
| --- | --- | --- |
| 브라우저에서 WebGL 컨텍스트 생성에 실패하면 네이티브 GPU를 사용할 수 있어도 장면을 보낼 수 없었다. | 시뮬레이션과 장면 구성은 계속 실행하고 브라우저에 Canvas 2D 지도를 표시한다. 같은 3D 장면에서 네이티브용 메시를 추출한다. | Chrome의 WebGL을 비활성화해 지도 픽셀, 물체 이동과 네이티브 Metal·OpenGL 프레임을 확인했다. |
| 먼 오브젝트에 초점을 맞춘 뒤 네이티브 창에서 드래그하면 세계 원점을 중심으로 회전했다. | 포커스 위치를 스냅샷 패킷에 포함하고 뷰어에서 해당 지점을 중심으로 회전한다. 피벗이 없는 기존 패킷도 읽는다. | JS에서 C 뷰어까지 행렬·피벗 순서와 크기 검사를 추적하고 실제 두 렌더러에서 프레임을 열었다. |
| JSON에서 중력·마찰·반발이 빠진 경우 Go 디코더가 0으로 해석할 수 있었다. | 필수 물성 필드의 누락·null과 숫자 0을 구분한다. 기존 장면에서 물리 항목 자체를 생략할 수 있다. | 누락·null 입력 거부, 유효한 0값, AI 편집 이후 강체 보존·해제 테스트를 통과했다. |
| ‘낙하 상자’라는 이름이 행동 명령으로 해석되거나, 선택한 나무 옆에 추가할 바위의 물성이 나무에 적용될 수 있었다. | 물체 이름과 낙하 동작을 구분하고 배치 기준과 편집 대상을 별도로 해석한다. | 삭제·재색상·복합 배치에 대한 한국어·영어 회귀 테스트를 추가했다. |
| 큰 스냅샷이 일부 메시를 조용히 생략할 수 있었다. | 삼각형 200,000개를 초과하면 전송 전 한도를 안내한다. | 초과 장면에서 부분 프레임 대신 오류가 반환되는 테스트를 통과했다. |
| 물리 장면을 다른 창에서 동시에 저장하거나 AI 응답을 기다리며 다른 편집을 하면 편집 내용을 덮어쓸 수 있었다. | 서버는 저장 리비전을 확인하고, 편집기는 요청을 보낼 때의 장면 리비전과 적용 시점을 대조한다. | 두 창의 충돌에서 먼저 저장한 장면이 보존됨을 확인했다. |
| 전체 장면과 이전 대화를 전달한 로컬 모델이 단순 테마 변경에 필수 오브젝트 삭제를 포함했다. | 이전 대화와 현재 요청을 분명히 표시하고 변경안 예시를 제공한다. 검증에 실패한 Ollama 응답은 오류를 전달해 한 번 다시 생성한다. | 같은 설치 모델에서 전체 장면과 대화가 포함된 한국어 테마 변경을 다시 수행했다. 유효하지 않은 응답은 적용되지 않는다. |
| macOS 12·13에서 Metal 뷰어가 OS에 없는 화면 갱신 API를 호출할 수 있었다. | Metal 뷰어의 최소 버전을 14로 맞추고 이전 OS의 자동 선택은 OpenGL을 사용한다. | 배포물의 플랫폼별 분기와 Mach-O 배포 대상 버전을 대조했다. |

Direct3D 11 검증 중 창과 장치가 만들어져도 셰이더의 색상 입력 레지스터가 맞지 않아 화면이 비어 있을 수 있음을 확인했다. 정점·픽셀 셰이더의 COLOR 시그니처를 맞추고, 테스트가 프레임버퍼의 중심 픽셀을 읽도록 수정했다. Wine/DXMT에서 실제 BGRA 값 127, 64, 64, 255를 읽었다.

실제 로컬 모델이 테마만 바꾸라는 요청에서 다른 값까지 생성하는 사례는 단일 테마 요청의 출력 스키마를 두 필드로 제한해 해결했다. 추가 코드 리뷰에서 복합·부정 요청까지 제한할 가능성을 찾아, 명시적인 단일 동작과 알려진 테마 이름에만 제한을 적용했다. 복합 요청은 일반 변경 경로로 처리하는 테스트를 추가했다.

모델 생성 오류와 운영체제별 GPU 실기기 확인 범위는 [배포 검증 기록](VERIFICATION.ko.md)에 이어서 관리한다. 새 변경의 기획·코드 검토 절차는 [저장소 작업 기준](../AGENTS.md)에 있다.
