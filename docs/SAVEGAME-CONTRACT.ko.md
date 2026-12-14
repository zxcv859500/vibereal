# 세이브게임·이어 하기 · 개발 계약

> **2026-12-05 · 배포 플레이어 실행 파일16:** 네이티브 source payload가 컴파일된 프로젝트 core와 identity v1/v2를 strict `version:16`/`runtimeVersion:1` envelope에 담는다. player parser는 편집기 저장 파일14/15를 계속 거절한다. consumer contract v5에 reader를 선언했지만 내장 player manifest는 v2라, Mac/Windows 템플릿을 재빌드하고 검사할 때까지 native export gate를 유지한다. HTML 영속 저장과 UI13 실행은 계속 지원하지 않는다. [Linux 근거와 외부 선행조건](verification/project04-packaged-savegame-envelope-linux-20261205/summary.json).

### 행동 상태 캡처·새 VM 준비 v1 · 내부 컴포넌트 연결(F1)

진행 중인 행동을 실제 private 상태에서 캡처하고, 같은 원본을 독립적으로 준비한 새 행동 실행기에 연결한다. 대상은 world/program 변수·once·효과 상태, 함수 인자와 지역 값, 스택·호출 프레임 공유 관계, 대기·이름 작업·보간·타이머, 실행 순서·이벤트 큐와 접촉/감지 기억이다. 프로그램 문맥의 삽입 순서, `bornAfter`, `spent`·진단 규칙을 보존하며, 큐가 가리키는 취소 흐름도 별도 ID로 기록하되 보관된 정상 흐름으로 되살리지 않는다. `snapshot()`·`executionOrigins()`의 기존 의미는 유지한다.

내부 producer는 `behavior.captureCheckpoint({contentHash,catalogHash,budget?})`로 ASCII 문자열을 반환한다. tick·UI dispatch·현재 흐름 실행·미확정 lifecycle receipt 안에서는 거절하고, 캡처 자체가 시간을 진행시키거나 상태를 변경하지 않는다. 헤더는 `version:1`, `source:{contentHash,catalogHash,levelId,session,behaviorABI:1}`이다. 실행 중이던 본문은 AST 대신 원본 body 주소·분기 경로·호출 위치·다음 cursor로 나타낸다. 출처 없이 시작한 UI 흐름은 복원 가능한 자료로 만들지 않는다.

consumer는 `VibeBehavior.prepareCheckpoint({scene,perform,projectFunctions?,readProperty?,transforms?,lifecycle,programs?,uiActions?,checkpoint,identity,declarations,contentHash,catalogHash,budget?})`다. 신뢰 호출자가 새 VM에서 독립 컴파일한 원본과 같은 기준의 identity/선언 token 및 복원한 후보 registry/lifecycle을 공급해야 한다. 원본은 후보 수명 동안 불변·전용 소유로 유지하며, 체크포인트 값은 입력 문자열과 독립된 사본으로 준비한다. UI 원본은 실행 전 연결하고, 실제 원본에서 함수·행동과 선언을 다시 찾아 저장된 프레임·값을 연결한다. 인자/지역 초기값·속성 조회·start·tick을 다시 실행하지 않는다. `wait(0)`는 준비 중에는 재개하지 않고 다음 **명시적** tick에서 기존 규칙대로 재개한다.

identity/선언의 내부 brand를 후보 속성 접근보다 먼저 확인한다. 헤더 session은 branded prepared identity의 원본 `sourceSession`과 정확히 대조하며 target은 새 session이어야 한다. `sourceSession`은 non-enumerable·non-writable·non-configurable own data property이므로 원래 네 enumerable 필드와 JSON/spread 형태를 바꾸지 않는다. 살아 있는 프로그램 루트는 비활성이어도 빠짐없이 설치 문맥과 대응해야 한다. 선언된 actor 값·프레임/이벤트 참조·private 주소만 typed 경로에서 remap하며 일반 문자열은 바꾸지 않는다. 삭제된 actor·주소 소유자와 foreign-dead 참조의 의미도 유지한다. hash·token의 일치는 원본 인증을 대신하지 않는다.

`VibeCheckpointCodec`를 이 준비 경계에서 명시적으로 로드한다. codec은 문자열과 객체 키를 UTF-16 code unit별 ASCII hex로, `-0`을 별도 tag로 기록한다. 유한 숫자·bool·null·빈칸 없는 배열·순수 객체만 받고 accessor·symbol·cycle·알 수 없는 tag/필드·중복 복호화 키를 거절한다. 값 깊이64, 노드131,072개, 문자열262,144 code unit, 객체4,096필드, 배열16,384항목 한도를 실제 바이트 예산과 함께 검사한다. 행동 자료는 최대4MiB이고 `createBudget({maxBytes,usedBytes})`가 만든 같은 opaque budget을 넘기면 이미 예약한 비용을 포함해 최대16MiB를 검사한다. `prepareCheckpoint` 전체가 실패하면 decode 이후의 예약도 되돌린다. 향후 이력·물리·UI를 조립할 때도 같은 합산 예산을 사용해야 하며 각 컴포넌트에 별도16MiB를 보장하지 않는다. 큰 정상 실행 상태도 저장 예산을 넘으면 기존 플레이를 유지한 채 캡처/준비가 실패할 수 있다.

실제 Go 컴파일→Goja 캡처→Go JSON 바이트 왕복→새 Goja에서 중첩 호출·삭제 actor 인자·시작 전 UI 취소 작업을 대조했다. 전체 Node495개(신규11개 포함), 관련 일반·race·gameplayer 각각140개(실패·건너뜀0), vet와 Python packaging16·release16·nativeQA20개를 통과했다. 새 Goja의 세 시나리오와 부모 검사는 각140개에 포함된다. 새 소스의 전체 원격 CI는 별도 대기다. [대상 검증과 독립 검토](verification/savegame-behavior-20261203/summary.json)에 소스·실패/성공 근거를 보존한다. 이는 행동 컴포넌트의 새 VM 소비 경로다. **F2 private CPU 후보 경로는 대상 Goja/Node 검증까지 연결했지만 전체 오류 admission·네이티브 교체 인수는 남아 있다. F3 전체 checkpoint IPC, F4 슬롯·자원/표시의 원자적 교체·앱 종료 후 재개, F5 플랫폼 인수도 미완료**다. `checkpoint-v1`을 협상하거나 전체 world를 활성화하지 않으며 정상 VM 로더·현재 `visit-history-v1` 통신·파일15/UI13 실행/내보내기 제한·포함 배포물을 바꾸지 않는다. PROJECT-04와 전체103개 작업의 상태·완료 기준도 유지한다.


### 전체 활성 방문의 private CPU 후보 준비(F2) · 2026-12-04 · F3 IPC 전 기록

최신 개발본의 실제 컴파일 결과를 Goja source/control/fresh target VM에서 실행하고, 전체 Simulation·Physics/Cannon·Behavior·lifecycle·identity·UI checkpoint를 ASCII/Go JSON transport로 준비했다. 중간 fixed-step, contact/sleep/body state, accepted input edge, timer와 physics clamp, UI phase/action 및 title start 경계를 대조한다. 실제 source review와 대상 실행 결과의 범위는 분리한다.

실제 Goja 세 검사는 통과했고 선택 Node 회귀101개도 통과했다. 후속 경계 검증은 UI 준비 실패가 앞서 준비된 Simulation Physics 자원과 공유 byte budget을 원복하는지, modal HUD가 gameplay input을 막으면서 세계 시간을 유지하는지, 같은 프로젝트에서 컴파일한 active/visited 두 레벨 identity가 새 VM에 함께 준비되는지 확인한다. [요약·로그·제한](verification/savegame-world-20261204/summary.json), [Goja 로그](verification/savegame-world-20261204/go-targeted.log), [Node 로그](verification/savegame-world-20261204/node-targeted.log).

이 후보는 private CPU 준비 경로다. 새 IPC wire, 슬롯 쓰기, 실행 중 네이티브 세계/표시 자원 교체를 협상하지 않으며 file15/UI13 실행·내보내기 제한을 바꾸지 않는다. 전체 Go/Node/race/vet, 새 소스의 Mac/Windows CPU·패키징과 GUI/GPU 검증, 더 넓은 오류 admission·OS focus/capture는 남아 있다. F3·F4·F5와 전체103개 작업 및 PROJECT-04 완료 기준은 계속 ACTIVE다.

### 활성 세계 private capture IPC · F3 · 2026-12-04

private wire Version9는 `world-checkpoint-v1` 목적과 capture 입력4MiB, checkpoint16MiB, JSON escaped packet32MiB+envelope 상한을 strict `ready` capability로 협상한다. host는 실제 제작 문서와 compiled active level에서 content/catalog hash를 얻어 `Start.checkpointBasis`에 넣는다. 선택적 `Start.restoreCandidate`는 최대64MiB이며 이를 포함하는 start envelope는 별도 상한을 쓴다. 기본 start16MiB와 lifecycle/world/UI 본문 예산은 후보가 넓혀 주지 않는다. capture 요청은 마지막 admitted input seq 뒤에 FIFO로 놓이며, child owner VM은 한 번의 synchronous owner-loop 호출에서 checkpoint를 읽는다.

현재 checkpoint는 `VIBE-WORLD-CHECKPOINT/1\n` magic과 metadata·identity·simulation·physics·behavior·UI의 여섯 ASCII length-prefixed section을 가진다. identity section에는 활성 레벨과 host가 검증한 이전 방문 레벨을 모두 넣는다. 추가 identity JSON은4MiB, 최종 framed bundle은16MiB까지다. 성공 payload는 reliable pending result로 돌아오며 일반 frame/registry나 방문 history에는 checkpoint를 노출하지 않는다. UI/비UI의 실제 desktop→host→child capture, runtime 세 패키지 및 두 studio 통합 검사는 [근거](verification/savegame-world-ipc-20261204/summary.json)에 기록한다.

이 purpose는 internal transport이자 capture API다. 실제 비UI IPC bundle을 같은 authored project로 컴파일한 fresh Goja CPU 후보 하네스에 넣어 phase·generation 보존을 확인했다. host 쪽 `compileSavegameWorldBasisInputs`는 checkpoint의 active/visited 순서대로 원본 identity·선언 basis를 만들고 각 레벨의 catalog 대응을 검사한다. `prepareSavegameRestoreCandidateInput`는 이 basis·portal catalog·checkpoint를 묶고, `Host.StartLifecycle`의 선택적 `RestoreCandidate`로 새 enginechild에 전달한다. child는 새 VM에서 원본 기준·checkpoint·대상 실행 세션을 검사하고 `VibeWorldCheckpoint.prepare`/`consumeCandidate` 뒤 UI·비UI 복원 프레임을 만든다. UI·비UI 실제 checkpoint를 직접 child와 감독 host 자식 프로세스에서 각각 복원하고 host stream의 첫 frame으로 검증했다. [검증 요약](verification/savegame-world-ipc-20261204/summary.json).

이 child 경로를 편집기 controller의 source path에 연결했다. 지원되는 save-enabled 원본은 편집기에서 fresh test-play로 시작할 수 있으며 저장된 진행의 controller 복원 경로는 별도 새 세션으로 시작한다. 플레이 중 `savegameSlotSave`는 현재 capture boundary와 이전 방문 sidecar를 묶어 private checkpoint를 요청하고, 표시된 index revision으로 editor store에 CAS 저장한다. 중지 상태의 `savegameSlotLoad`는 `LoadAtRevision`으로 같은 잠금 구간에서 선택된 index revision을 확인하고, metadata·원본 지문·data/runtime version·레벨 순서를 검증해 새 세션 후보를 만든다. 이전 방문 registry/history의 session도 새 실행 세션으로 다시 결속한다. 불러오기 취소는 작업 세대를 무효화해 늦은 후보가 플레이를 다시 시작하지 못하게 한다. 후보는 restore를 포함한 `StartLifecycle` 경로에 전달된다. child가 후보를 적용하고 host validator가 첫 frame을 수락한 뒤 native view가 같은 visit/resource revision의 frame을 승인한 때에만 요청 ID·slot·index revision이 든 `savegameSlotReceipt.loaded`를 발행한다. native 승인 응답이 10초 안에 도착하지 않으면 복원을 실패 처리하고 실행을 중지한다. 그 전 startup·frame 오류는 같은 요청 ID의 실패 notice로 끝난다. 준비 실패와 사용자 중지는 같은 load request ID로 상관된 notice를 보낸다. editor fresh test-play→save→revision-bound load→fresh host restore 왕복이 실제 supervised child에서 통과했다. Mac/Windows 편집기 소스에 별도 네이티브 슬롯 창을 연결해 조회·수동 저장·불러오기·이전본 복구·삭제를 제공한다. 실제 플랫폼 빌드·GUI는 아직 검사하지 않았다. 배포 플레이어의 새 게임·불러오기 메뉴, live world·renderer·UI 자원의 원자 교체, 앱 종료 후 resume, GPU 인수는 미완료다. 내보내기는 계속 제한하며 checksum/hash 일치만으로 원본 신뢰성을 주장하지 않는다. 파일15/UI13 제한과 전체 Go/Node/race/remote Mac·Windows CI 및 GUI/GPU 인수도 별도다. [UI 검증](verification/savegame-native-slot-ui-20261204/summary.json), [첫 frame 경계·검증](verification/savegame-load-first-frame-20261204/summary.json), [요청 상관 회귀](verification/savegame-load-receipt-20261204/summary.json).

후속 host builder `prepareSavegameRestoreCandidateInputFromDocument`는 child 후보를 만들기 전에 저장 파일의 필수 metadata를 현재 원본과 대조한다. 저장이 활성화된 동일 game ID, 요청 slot, 지원 runtime version1, 존재하는 level을 요구한다. content hash와 data version이 현재 값과 다르면, 낮은 버전의 저장에 strict 연속 변환 경로가 있을 때만 후보를 만든다. 최대16MiB checkpoint의 여섯 length-prefixed section과 4MiB identity codec tree를 제한 안에서 읽어 ordered active/visited level IDs와 identity content hash를 추출하고 checkpoint hash 및 첫 active level을 container metadata와 대조한 뒤 ordered basis를 컴파일한다. parser는 전체 checkpoint 의미나 simulation/physics/behavior/UI section을 복원하지 않는다. 미래 버전·변환 경로 없음·다른 게임은 자동 초기화하지 않고 거절한다. container checksum은 진위 근거로 사용하지 않고 fresh child validator가 전체 section의 최종 의미 검증을 맡는다. desktop controller의 `savegameSlots`는 4개 slot 상태·index/current/previous revision·metadata를 반환한다. `savegameSlotRecover`, `savegameSlotDelete`, `savegameSlotSave`는 표시된 revision을 CAS로 검사한다. `savegameSlotLoad`는 선택 revision으로 문서를 읽어 후보·방문 sidecar를 준비한다. `LoadAtRevision`은 파일 잠금 중 index revision을 비교해 검사와 읽기 사이의 경합을 막는다. 변환 후보는 child에서 새 source에 복원한 뒤 같은 요청 ID·visit epoch·resource revision의 첫 native frame 승인을 기다린다. 승인 뒤 현재 checkpoint를 캡처해 기존 index revision으로 CAS 저장하고, 이전 slot 세대는 복구용으로 남긴다. 다른 프로세스가 먼저 저장했으면 변환본으로 덮지 않고 최신 목록을 다시 읽는다. 이 source path에는 Mac/Windows 네이티브 연결 소스가 추가됐지만 packaged 앱의 종료·재시작과 실제 native/GPU 실행 인수는 별도다.

### 방문 간 생성 이력 보존 · 요청형 capture 연결

이 후속 변경은 앞 단계에서 남긴 **포털 방문 간 생성 이력 전달**을 실제 desktop→host→child 경로에 연결한다. runtime 세 패키지 전체 일반·race·gameplayer 각각630개, studio 관련 일반·race·gameplayer 각각45개(각 실패·건너뜀0), 네 패키지 vet와 전체 Node484개 및 실제 UI/비 UI host 왕복을 검증했다. [원입력·실패/성공 로그·리뷰](verification/savegame-visit-history-20261203/summary.json)와 [보존 아카이브](verification/savegame-visit-history-20261203/targeted-evidence.tar.gz). 최소 인수 범위는 UI 없는 실행과 UI 실행 각각에서 실제 helper를 거치는 A→B→A 왕복, 돌아온 뒤의 추가 생성, 삭제된 참조의 출처 보존이다. world를 직접 다시 만드는 검사만으로 연결 완료를 표시하지 않는다.

포털 프레임을 받으면 desktop은 해당 run·session·level의 portal과 visit을 소유한 pending 전환으로 유지하고, 기존 child를 종료하거나 `enterLevel`을 호출하기 전에 이력을 요청한다. 일치하는 결과는 같은 owner-loop 처리에서 일반 visit과 비공개 sidecar로 함께 보관한 뒤 전환한다. 재방문은 저장한 registry의 session·level·revision·nextGeneration을 sidecar와 대조하고 `lifecycle.generationHistory`로만 돌려준다. `scene.visit`·`lifecycle.visit` 및 화면 프레임의 기존 형식은 유지한다. stop·새 게임·run 종료는 pending 요청을 취소하고 이전 실행의 결과가 다음 실행에 적용되지 않게 한다. 이 연결이 기존 방문의 start·보상 실행 의미를 바꾸어서는 안 된다. UI 왕복 기준은 title에서 동작한 뒤 B에 도착했을 때 값10을 유지하고, 아직 시작하지 않았던 A로 돌아와 첫 playing start를 실행한 뒤11이 되는 기존 지연 시작 의미다. capture나 재방문 때문에 start를 추가로 재생하거나 생략하지 않는다. 기존 정지·재개와 정지 중 동작의 시간 불변도 함께 유지한다.

private wire는 **Version7**이며 `ready`의 capture version1, purpose `visit-history-v1`와 전체 한도를 정확히 대조한다. 이 purpose의 성공 payload는 `{history}`뿐이며 registry나 전체 상태를 다시 보내지 않는다. 이력 하나는4MiB, witness4,096개, raw node 합계16,384개 및 한 raw witness의 node256개까지다. capture envelope는4KiB이고 의미 오류 메시지는512바이트까지다. 복원 start는 이력4MiB와 해당 optional key의 정확한21바이트를 별도로 허용하되 raw·canonical 양쪽에서 기존 lifecycle4MiB·world8MiB·UI8MiB·start16MiB의 본문 예산을 그대로 검사한다. 기존 필드가 새 여유를 빌려 쓰지 못하며 frame·uiAck 한도도 유지한다. runtime reader의 상한 확대는 capture packet을 읽기 위한 것이므로 다른 packet의 허용 범위를 넓히지 않는다. 구형 helper를 묵인하지 않으며 새 계약에 맞는 실제 실행 파일·패키지 대응은 별도 검증해야 한다.

`Host.Capture`가 요청 ID와 마지막 admitted input seq를 session 잠금 안에서 정하고 같은 순서의 큐에 capture를 넣는다. host·child 모두 인접한 input/viewport 갱신만 합치며 capture 경계를 넘겨 합치지 않는다. child owner loop는 앞선 입력의 최종 상태를 처리한 뒤 실제 registry와 generation history를 시간을 진행시키지 않고 함께 읽는다. 성공은 처리 seq가 요청 barrier 이상이어야 하고 모든 결과는 host가 받은 input seq를 넘지 못한다. 미래 입력을 기다려 이 조건을 꾸미지 않으며 의미 오류는 실제 더 낮은 처리 seq를 보고할 수 있다. `captureResult`는 pending 요청 전용의 크기1 reliable channel로 전달해 최신 화면 프레임 교체나 native 전달과 분리한다. 동일 ID·동일 요청의 재시도는 같은 결과 body를 재사용하되 매번 새로운 전역 output Seq를 쓰고, 같은 ID의 다른 요청이나 다른 결과 body는 거절한다.

이력 import는 대응하는 일반 visit과 lifecycle visit이 있을 때만 가능하다. Go의 start/result 경계는 같은 이력 validator를 사용하고 JS world 준비 경계도 별도로 검사하며, behavior·physics를 만들기 전에 실패해야 한다. 요청의 visit/resource 경계와 실제 registry의 session·level·revision·nextGeneration, 신뢰한 catalog의 program·prototype·node 및 살아 있는 registry/instance 본문을 대조한다. 알려진 세대의 빈 구간도 제작 seed ID 충돌로 설명할 수 있어야 한다. partial history는 허용하지만 `initialNextGeneration`의 미확인 앞부분과 `omittedFromGeneration`의 첫 누락 지점을 그대로 보존한다. 앞부분이 미확인이고 아직 누락이 없으면 이후 witness를 수집할 수 있으나, 한 번 누락된 뒤에는 수집을 재개하지 않는다. `complete`는 initial1이고 누락이 없을 때만 참이다. 구형 visit에 이력이 없으면 기존 호환 경로를 유지하고, nextGeneration이1보다 큰 빈 이력을 완전하다고 바꾸지 않는다. 복원 자체의 witness를 만들거나 살아 있는 객체로 삭제 출처를 추정하거나 삭제 참조를 null로 지우지 않는다. 이 검사는 신뢰한 본문과의 대응이며 서명·원본 인증이 아니다.

결과·timeout·cancel·protocol fatal은 pending 결과를 한 번만 확정한다. 늦은 응답은 제한된 retired 요청 정보와 대조하여 다시 commit하지 않고, 잘못된 protocol을 timeout으로 숨기지 않는다. desktop은 큐에 놓인 성공이나 fallback을 처리할 때도 같은 run의 `Healthy`를 다시 확인하므로 이미 관찰된 fatal 뒤에 정상 전환을 이어 가지 않는다. 의미 오류·capture timeout은 이력을 사용할 수 없다고 기록하고 기존 포털 동작을 유지하며, protocol fatal은 기존 중단·오류 경로를 따른다. 저장한 모든 level의 sidecar는 합계16MiB·witness16,384개·raw node65,536개로 제한하고, 같은 level을 교체할 때 이전 항목의 비용을 뺀다. 보관 한도 초과도 일반 visit은 유지하되 이력 완전성을 주장하지 않는다.

대상 검증에서는 실제 host 왕복과 후속 생성 외에 unknown prefix·partial import·누락 지속, input barrier·UI ACK·프레임 교체, 같은 요청 재시도의 body/새 Seq, cancel·timeout·늦은 결과·fatal 경합, start/capture/전체 보관 한도와 동일 level 교체를 확인했다. 이 결과는 대상 CPU 검증이며 새 소스의 전체 원격 CI나 GUI/GPU 인수를 뜻하지 않는다. 연결 범위는 같은 플레이 세션의 방문 이력이며 전체 global/visited/active 상태와 continuation·타이머·queue·물리·UI의 일괄 checkpoint, 새 VM/resources 준비·원자적 교체, 슬롯·저장 메뉴·앱 종료 후 이어 하기는 남아 있다. 파일15/UI13 실행·내보내기 제한, HTML 등 별도 transport의 지원 범위, GUI/GPU 인수 및 PROJECT-04의 전체 완료 기준은 바꾸지 않는다.

2026년 12월 4일. PROJECT-04의 목표는 **플레이 진행을 슬롯에 저장하고 실제 앱을 종료한 뒤 같은 진행을 복원하는 것**이다. 프로젝트 편집 문서의 저장·자동 저장·Undo와 구분한다. 영구 게임 ID와 세이브 컨테이너 모듈, 콘텐츠 지문·작성 출처 대응, 제작 문서15, 사용자 데이터 root·scope 분리·잠금·revision·원자적 index 교체·복구 기반을 구현했다. 편집기 slot 요약·복구/삭제에 이어 controller source에 checkpoint CAS 저장·revision-bound load·새 세션 restore start와 Mac/Windows 편집기 슬롯 메뉴·창을 연결했다. 지원 원본의 editor fresh test-play도 연결했다. Linux에서 별도 Go test OS process가 실제 user-config 슬롯 파일을 revision-bound로 다시 열고 새 host에서 복원하는 표적 검사도 통과했다. 배포 플레이어 소스 메뉴에는 새 게임·이어 하기·현재 지점 저장·저장 슬롯 진입이 연결되며, Linux 별도 프로세스 회귀는 player 자동 슬롯을 새 host로 이어 한다. packaged Studio/게임의 실제 종료·재실행 인수, 디스크·렌더러의 전체 원자 교체와 플랫폼/배포 인수는 남아 있다. 내장 Mac/Windows 템플릿이 savegame runtime contract v5보다 오래되어 실제 배포 저장은 아직 사용할 수 없다.

**현재 파일15·실행 파일16의 경계:** 파일15 제작 문서는 ID·마이그레이션 설정의 저장·재열기를 지원한다. 지원 원본은 편집기 test-play와 native slot controller에서 저장·복원할 수 있다. player source는 실행 데이터 file16/runtime1을 읽고 ID·migration plan을 player scope에 연결하며 편집기 전용 file14/15는 거절한다. 다만 현재 embedded template manifest는 v2라 v5 savegame runtime capability가 없고 native export gate는 닫혀 있다. 실제 Mac/Windows player를 재빌드해 v5 manifest를 생성하고 packaged 앱에서 slot menu·종료 후 복원을 인수해야 한다. Standalone HTML은 별도 IndexedDB 체크포인트 계약으로 아래 범위를 구현 중이다. 프로젝트13/UI13의 play/export guard는 유지한다. [file16 근거와 native template 제약](verification/project04-packaged-savegame-envelope-linux-20261205/summary.json), [slot UI 범위](verification/savegame-native-slot-ui-20261204/summary.json).

### Standalone HTML IndexedDB 체크포인트 · PR #292 병합 · Linux Chromium 검증

2026-12-14 PR #292는 `saveEnabled` identity와 컴파일 기준 자료가 있는 standalone HTML에 전체 체크포인트 슬롯 3개를 추가한다. 파일 레벨 슬롯은 게임 ID와 slot 번호를 compound key로 저장하며 각 record는 16 MiB 제한을 갖는다. 저장에는 활성 레벨의 simulation·physics·행동·Game UI 체크포인트와 게임 전역 상태, 지난 방문의 registry/generation history가 포함된다. 저장 후 페이지를 다시 열어도 같은 브라우저 저장소에서 목록을 읽고 복원하며 actor reference는 새 runtime session으로 재결속한다. 기존 localStorage 포털 진행 기록은 계속 별도로 읽는다. Code R1의 save/delete 경쟁·손상 row 문제는 [코드 리뷰](https://github.com/zxcv859500/vibereal/pull/292#issuecomment-7710952498) 뒤 수정했다. Evidence R1은 실행 가능한 syntax 명령과 PR 후 문서 상태를 요청했고 별도 코멘트 [#7711577074](https://github.com/zxcv859500/vibereal/pull/292#issuecomment-7711577074)에 남겼다. Code R2는 cross-tab stale snapshot 충돌을 찾아 [#7712283234](https://github.com/zxcv859500/vibereal/pull/292#issuecomment-7712283234)에, Code R3는 corrupt metadata revision ABA 충돌을 찾아 [#7712548119](https://github.com/zxcv859500/vibereal/pull/292#issuecomment-7712548119)에 기록했다. IndexedDB v3는 저장/불러오기/삭제/전체 삭제마다 per-game revision과 random epoch token을 같은 transaction에서 갱신한다. 이전 schema의 slots는 그대로 보존하면서 오래된 revision metadata를 새 schema로 분리하고, corrupt metadata 전체 삭제는 새 epoch를 발급해 열려 있는 stale tab을 무효화한다. Chromium 회귀는 v1 slot 보존 migration, stale overwrite·삭제 후 재생성·전체 삭제 거부, corrupt metadata 복구 뒤 stale 저장 거절을 확인했다. Evidence R2의 낡은 PROJECT-04 상태 행과 리뷰 대장 지적은 [#7712292064](https://github.com/zxcv859500/vibereal/pull/292#issuecomment-7712292064), evidence R3의 누락된 exact-head PR snapshot 지적은 [#7712550306](https://github.com/zxcv859500/vibereal/pull/292#issuecomment-7712550306)에 기록했다. 최종 리뷰 head 3742247c989201dc0e0b0b38199e9e43ed7cbf39는 code R4·evidence R5 무발견 뒤 merge commit bec3714d985ac0603167b3d20e682428f503c383로 2026-12-14 20:50:57Z 병합됐다. R4 timestamp/run-detail corrections와 final reviews는 [PR conversation](https://github.com/zxcv859500/vibereal/pull/292) 및 [merge closeout](verification/project04-html-checkpoint-slots-linux-20261214/merge-closeout.json)에 남겼다. Safari/Firefox·origin quota, macOS/Windows browser, native packaged-player close/reopen acceptance는 미확인이다.

브라우저 슬롯은 해당 브라우저의 IndexedDB 저장소·쿼터·사이트/file origin 정책에 의존한다. IndexedDB가 없거나 브라우저가 저장을 거절하면 전체 슬롯 저장을 사용할 수 없다고 표시하고 기존 포털 진행 경로와 구분한다. 콘텐츠 지문·data version이 맞지 않는 저장은 자동 변환하지 않고 거절한다. 최대 16 MiB 제한은 JSON record 기준이며 브라우저의 실제 가용 저장공간을 보장하지 않는다. 이 slice의 실행 확인은 Cloud Linux Chromium이며 Firefox, Safari, Mac/Windows 브라우저와 native packaged player 종료/재실행을 검증하지 않는다. 검증·리뷰·플랫폼 한계는 [현재 Cloud 근거](verification/project04-html-checkpoint-slots-linux-20261214/summary.json)에 갱신한다. 이는 native player의 embedded template manifest v5와 PROJECT-04 전체 완료 판정을 대체하지 않는다.

## 제작자와 플레이어의 흐름

제작자는 프로젝트의 ‘세이브게임 설정…’에서 기능을 활성화한다. 기존 프로젝트는 명시적으로 활성화하기 전까지 저장 형식과 실행 동작을 유지한다. 새 제작 프로젝트 생성·기존 게임의 최초 활성화·별도 게임으로 분기하는 트랜잭션에서만 게임 ID를 발급한다. **플레이의 새 게임·재시작·프로젝트 열기·이름 변경은 ID를 만들거나 바꾸지 않는다.** UUID나 파일 경로를 사용자가 입력하게 하지 않는다.

기본 사용자 흐름은 수동 슬롯3개와 자동 저장1개다. 슬롯에는 이름·레벨·플레이 시간·저장 시각·호환 상태를 표시한다. 배포 게임의 Mac ‘플레이’/Windows ‘게임’ 메뉴에는 ‘현재 지점 저장’·‘이어 하기’·새 게임·저장 슬롯 진입점이 있다. ‘현재 지점 저장’은 플레이 중 일관된 checkpoint를 player `auto` 슬롯에 기록한다. 호스트는 명령마다 최신 슬롯 index revision을 다시 읽고 CAS 저장하므로 다른 프로세스의 최신 슬롯을 바꾸지 않는다. 자동 슬롯이 손상되었거나 revision이 확인되지 않으면 덮어쓰기를 거부한다. 이어 하기는 플레이어 저장 영역에서 무결성이 확인되고 runtime version이 현재 버전과 같으며 data version이 현재 프로젝트보다 높지 않은 가장 최근 슬롯을 기존 revision-bound 새 호스트 복원 경로로 보낸다. 콘텐츠 migration이나 전체 checkpoint 검증이 실패하면 기존 슬롯을 덮어쓰지 않고 슬롯 관리에서 다른 저장을 선택할 수 있다. 새 게임과 재시작은 현재 메모리 진행만 초기화한다. 기존 수동 슬롯의 덮어쓰기·삭제는 별도 명시 선택이다.

자동 슬롯은 사용자가 메뉴에서 ‘현재 지점 저장’을 실행하거나, 이후 제작자가 설정한 체크포인트·저장 행동을 실행할 때 갱신한다. 새 게임·재시작·앱 종료 자체로 기존 슬롯을 덮어쓰지 않는다. 자동 저장의 시점과 대상을 플레이어 안내에 표시한다.

편집기의 테스트 저장과 배포 게임의 사용자 저장을 분리한다. `Cmd/Ctrl+S`는 프로젝트 저장으로 유지한다. 행동·버튼의 게임 저장/불러오기/이어 하기/삭제도 같은 호스트 명령과 완료 결과를 사용하도록 연결한다. 디스크 확정 전에 저장 완료를 표시하지 않으며 성공·실패·수정 충돌을 구분한다. **현재 UI13의 플레이·내보내기 제한을 세이브나 불러오기로 우회하지 않는다.** 네이티브 메뉴 경로와 향후 authored UI 연결은 각각 인수한다.

## 영구 식별자와 제작 문서

`internal/gameidentity`의 ID는 canonical lowercase UUIDv4다. 생성 실패를 호출자에게 반환하고, 형식·version/variant·대문자·공백·잘못된 UTF-8·zero ID를 거절한다. Text/JSON 읽기는 임시 값의 검증 성공 뒤에만 수신값을 바꾼다. ID는 슬롯 경로의 안전한 구성 요소이며 제목·실행 경로·엔진 버전·출시 버전과 독립적이다.

Go의 표준 JSON은 nil 포인터를 메서드 호출 없이 `null`로 처리할 수 있다. 따라서 ID 패키지의 검증만으로 상위 문서의 필수 항목을 보장하지 않는다. 상위 parser는 값 필드와 required-field 검사, 새 임시 문서 전체 검증·커밋을 사용한다. 이미 ID가 든 객체에서 필드 누락을 이전 값으로 채우는 읽기도 금지한다.

제작 문서의 **저장용 파일15**는 `version:15`, 내부 프로젝트3~13인 `project`, 필수 `identity`, 선택적 `release`를 가진다. identity는 `version:1` 또는 `2`, canonical `gameId`, 양수 uint32 `dataVersion`, bool `saveEnabled`를 요구한다. v2는 strict `migrations` 계획도 요구한다. 누락·null·중복·알 수 없는 필드·잘못된 문자열·중첩 저장용 파일을 거절하고 새 후보 전체 검증 뒤에만 읽기 결과를 교체한다. 전체 저장 파일 한도는32MiB다. 저장 파일14·내부 장면/프로젝트·컨테이너/체크포인트 버전은 서로 다른 계약이다.

구형1/2는 ID의 최초 설정을 실제 커밋할 때 내부3으로 승격하며 열기·취소·미설정 기본값 저장으로 승격하지 않는다. identity가 없고 `saveEnabled:false`, `dataVersion:1`인 설정은 기존 문서를 유지한다. ID 없이 비활성화한 상태에서 다른 데이터 버전을 조용히 버리지 않고 활성화할 때 설정하라고 안내한다. 비활성화해도 이미 발급한 ID와 데이터 버전은 보존한다. 출시 설정의 기본값은 파일15의 release를 생략하며 기존 비기본 설정은 보존한다. 구형1~14 읽기와 기존 UI13 제한을 유지한다. 배포 payload의 실행 파일16/runtime1 envelope가 compiled core와 ID/migration plan을 분리 보존한다. Go consumer contract v5와 strict runtime reader는 소스로 연결됐지만 내장 template manifest는 v2라 실제 export는 gate 상태다. 플랫폼 player 재빌드 후에만 manifest를 v5로 생성한다.

현재 연결한 호스트 명령은 `projectSaveSet`과 `projectSaveFork`다. 요청 번호와 기준 프로젝트 수정 번호를 검사하고 플레이·배포 게임·오래된 요청을 먼저 거절한다. `projectSaveSet`은 migration JSON 원문을 포함하며 Go host가 중복 키·strict schema·1 MiB·연속 경로·현재 `dataVersion`을 검사한 뒤 identity v1/v2를 저장한다. 최초 활성화와 명시적 별도 게임 분기에서만 새 ID를 후보에 부여하고, 전체 문서의 디스크 저장 성공 뒤에 상태·이력·새 수정 번호와 완료 영수증을 게시한다. 초기 활성화 이전으로 Undo하면 원래의 ID 없는 문서가 복원되고 Redo는 같은 ID를 복원한다. Undo 뒤 다시 활성화하면 새 ID가 생기므로 설정 화면은 이 저장 영역 변경을 설명한다. 양쪽 네이티브 앱 소스에 호스트 명령을 사용하는 세이브 설정 창과 공용 draft model을 연결했으며, dirty 설정의 분기는 막는다. migration JSON editor의 editor pipe·shared model은 Linux normal/race/vet로 확인했지만 실제 Xcode/LLVM-MinGW 빌드와 폼 GUI는 미검증이다. 새 제작 프로젝트의 ID 자동 부여와 앱 종료 후 packaged 저장·재개 인수는 후속이며, 소스 연결만으로 지원 완료 처리하지 않는다.

이름·아이콘·출시 버전 변경과 배포 위치 이동은 같은 ID를 유지한다. 복사본을 별도 게임으로 만드는 명시 동작은 새 ID를 생성한다. 파일 복사·다른 이름 저장만으로 의도하지 않게 기존 플레이어의 슬롯을 분리하지 않는다. Mac의 기존 이름 해시 bundle ID나 실행 파일 해시를 세이브 namespace로 재사용하지 않는다.

## 슬롯 컨테이너 1

컨테이너는 플랫폼 공통 바이트 형식이며 `internal/savegame`에서 다룬다. 이 계층은 크기·필수 메타데이터·무결성·정확한 바이트 범위를 검증한다. **체크포인트 내용이 실제 게임에서 유효한지, 재생 가능한지는 별도 엔진/호스트 validator의 책임**이다. 무결성 검사를 통과했다는 이유로 불러오기를 허용하지 않는다.

| 바이트 위치 | 형식 | 의미 |
| --- | --- | --- |
| 0~15 | 16바이트 | `VIBEREAL-SAVE` 뒤 NUL3개 |
| 16~17 | little-endian uint16 | 컨테이너 형식1 |
| 18~19 | little-endian uint16 | 예약 flags0 |
| 20~23 | little-endian uint32 | metadata JSON 길이, 최대16KiB |
| 24~31 | little-endian uint64 | checkpoint 길이, 1~16MiB |
| 32~63 | SHA-256 | 아래 무결성 해시 |
| 64 이후 | metadata, checkpoint | 선언한 두 길이의 자료만 포함 |

무결성 해시는 `ViberealSaveV1` 뒤 NUL1개의 도메인 문자열, 헤더0~31, metadata, checkpoint를 순서대로 해시한다. 컨테이너 전체 길이는 정확히 일치해야 한다. 선언 크기를 큰 할당 전에 검사하고, reader는 고정 헤더·한도 내 본문·후행1바이트만 읽어 초과를 판단한다. checksum은 손상 탐지이며 인증·신뢰성 또는 입력 의미 검증을 대신하지 않는다. 전체 컨테이너 파일의 SHA-256이 `Document.Revision`이다. 아래 저장소의 현재/이전 세대를 선택하는 index revision과 구별한다.

metadata는 평평한 JSON 객체다. 아래 항목은 모두 필수이며 null·중복·알 수 없는 필드·잘못된 UTF-8/surrogate·후행 JSON을 거절한다.

| 항목 | 범위 |
| --- | --- |
| `gameId` | 유효한 canonical UUIDv4 |
| `slot` | `manual-1`, `manual-2`, `manual-3`, `auto` |
| `label` | 빈값 또는 앞뒤 공백 없는80 Unicode자 이하. C0/C1·U+2028/U+2029 금지 |
| `savedAt` | UTC `RFC3339Nano`의 canonical 문자열 |
| `playTimeMs` | 정수0~2^53−1 |
| `levelId` | 기존 레벨과 같은 ASCII 영문/숫자/`_`/`-`, 1~64자 |
| `contentHash` | 소문자16진수64자 |
| `dataVersion` | 제작자 데이터 버전, 양수 uint32 |
| `runtimeVersion` | 체크포인트 스키마 버전, 양수 uint32 |

컨테이너 reader는 알 수 없는 양수 runtimeVersion의 메타데이터도 읽을 수 있지만 실행 호환성을 인정하지 않는다. loader가 지원하지 않는 버전은 보존하고 ‘이 버전에서는 이어 할 수 없음’을 표시해야 한다. 컨테이너 형식 자체는1만 허용한다. Encode/Decode가 반환하는 자료는 입력 slice와 독립적이며 실패는 원본이나 이전 값을 바꾸지 않는다.

## 영속 파일 저장소와 트랜잭션

호스트 전용 저장소를 플랫폼별 사용자 데이터 디렉터리 아래에 둔다. `savegame.DefaultRoot()`는 `os.UserConfigDir()/Vibereal/Savegames/v1` 경로만 계산하고, `savegame.OpenDefault()`가 필요한 디렉터리를 만들고 검사한 뒤 연다. macOS의 Application Support와 Windows의 AppData 위치를 따른다. 실행마다 지우는 현재 플레이어의 scratch 폴더, 편집기의 임의 작업 폴더, 앱/EXE 옆에는 저장하지 않는다. game ID·편집기 테스트/배포 영역·slot만 경로를 구성하며 표시 이름과 외부 경로를 파일명으로 사용하지 않는다. 읽기·쓰기의 symlink/reparse·일반 파일·길이·권한 경계를 확인한다.

게임 단위의 프로세스 간 잠금과 슬롯 revision 비교를 적용한다. 같은 디렉터리의 임시 파일에 전체 내용을 쓰고 flush·검증·원자적 교체를 마친 뒤 성공 영수증을 보낸다. 이전 정상 세대 복구와 삭제도 명시적으로 처리한다. 디스크 부족·권한 오류·손상·중복 요청·강제 종료 시 기존 슬롯을 지키고, 이미 커밋된 요청을 나중 취소로 실패 처리하지 않는다. Mac·Windows의 실제 파일 시스템 동작은 별도 인수한다. ID/컨테이너 검사만으로 이 저장소가 구현됐다고 표시하지 않는다.

구현 중인 저장소는 내용 해시로 구분한 불변 컨테이너 세대와 현재/이전 세대를 함께 가리키는 작은 index를 사용한다. 새 세대의 쓰기·flush·재검증 후 index를 한 번 교체하며, 현재 파일을 먼저 없앤 뒤 backup으로 옮기는 절차를 사용하지 않는다. index 전체 바이트의 SHA-256을 `SlotState.Revision`으로 사용하고, 아직 index가 없으면 빈 문자열이다. 컨테이너 세대의 revision과 혼용하지 않으며 저장·삭제·복구는 읽은 revision과 비교한다. 정상인 이전 index도 별도로 보존해 손상 복구 후보를 명시적으로 제시한다. Load가 임의의 과거 세대를 자동 실행하지 않는다.

삭제는 tombstone index로 확정해 재시작 때 과거 슬롯이 자동으로 살아나지 않게 한다. 잠금 아래 참조된 현재/이전 세대와 복구 근거를 보존하면서 비참조 파일을 정리하고, 남은 파일 수를 제한해 반복 저장이 무한히 쌓이지 않게 한다. 커밋 이후 취소·디렉터리 flush 실패는 `Committed`와 `Durable`을 구별한 결과로 알리고 같은 쓰기를 실패로 오인해 다시 적용하지 않는다. 같은 계정의 임의 경로 조작 전체 방어 또는 모든 파일 시스템의 전원 손실 내구성을 검증 없이 보장하지 않는다. 실제 OS 잠금/교체·권한·손상·중단 재현은 플랫폼별 근거로 구분한다. Windows에서는0700/0600 생성 mode가 POSIX 개인 권한을 보장하지 않으므로 사용자 디렉터리의 ACL 상속과 실제 접근 권한을 별도로 확인한다. 로밍·네트워크 파일 시스템의 동기화와 전원 손실 결과도 별도 인수 범위다. `OpenDefault` 기반 editor scope의 read-only slot summary와 표시 revision 기반 복구/삭제 IPC를 연결했다. checkpoint writer/loader는 아직 desktop UI 경로에서 호출하지 않는다.

## 일관된 엔진 체크포인트

화면용 최신 프레임이나 기존 `visitSnapshot`을 그대로 영구 저장하지 않는다. 별도 요청 ID·run/visit 토큰·처리된 입력 순번을 가진 신뢰성 있는 checkpoint 요청/응답을 추가한다. 일반 입력·최신 프레임 병합 채널과 별개이며 새 기능을 명시적으로 협상한다. 엔진 VM 소유 루프의 확정된 틱 경계에서 복사하고, 파일 I/O는 호스트 작업으로 처리한다. 경로·파일 권한을 엔진에 전달하지 않는다.

활성 레벨에서는 전역/레벨/객체 변수·once·수집/보상·동적 객체 registry와 세대·프로그램 bindings/locals·호출 스택/실행 위치·대기/이름 작업/보간·타이머 경과·실행 순서를 보존한다. 물리 위치/회전/속도/각속도·수면·world 시간/accumulator·컨트롤러·접촉/감지 edge·포탈 재진입 방지·승패/일시정지·플레이 시간을 함께 복원한다. 기존 `snapshotBody/restoreBody`는 기반이지만 메모리 포인터를 담은 rollback 객체를 파일에 직렬화하지 않는다.

복원할 일시정지는 게임에서 명시적으로 선택한 정지 상태다. 창 비활성·포커스 이탈이나 저장/복원 I/O 때문에 잠시 멈춘 상태는 새 실행에 넘기지 않는다.

**활성 레벨에서 저장한 진행 중 작업은 복원 뒤 이어간다.** 구현이 쉽다는 이유로 모두 취소하거나 반복 타이머를 새 주기로 바꾸는 것을 전체 이어하기의 대안으로 삼지 않는다. 저장하는 행위 자체도 현재 작업을 취소하지 않는다. 반면 기존 포탈 이탈·승패에서 이미 취소된 작업을 세이브가 되살리지는 않는다. 비활성 레벨은 현재 정의된 방문 진행 상태를 보존하며, 이탈 때 취소·초기화되는 상태를 새로 지속시키는 변경은 WORLD-01의 별도 정책 변경이다.

## 복원·호환성·마이그레이션

복원은 새 VM/물리 세계 후보에 모든 자료를 검증·적용하고 자원 준비에 성공한 뒤 현재 플레이를 교체한다. 현재 `enterLevel`처럼 먼저 기존 실행을 종료하는 경로를 그대로 사용하지 않는다. 손상·다른 게임·없는 레벨·잘못된 참조·준비 실패에서는 현재 게임과 원본 슬롯을 유지한다. 일반 시작 보상·객체 생성 이벤트를 다시 실행하지 않는 복원 진입이 필요하다.

registry의 세대·삭제된 약한 참조·다음 생성 번호를 유지한다. 새 논리 실행 세션을 만들고 전역 변수·프로그램 bindings·task 인자/locals·모든 레벨의 저장된 참조를 일관되게 재매핑한다. 같은 ID의 새 액터에 오래된 참조를 붙이거나 삭제 참조를 무조건 null로 바꾸지 않는다. IPC 세션·프로세스 ID·visitEpoch·GPU 자원 번호·프레임/ACK·눌린 키는 재사용하지 않는다. 입력 edge는 새 기준으로 시작하되 이미 실행된 jump/interact를 중복 적용하지 않는다.

초기 복원은 정확한 콘텐츠/스키마 지문 일치를 요구한다. 프로젝트 제목·배포 아이콘·출시 버전은 지문과 분리한다. `program_0`/`prototype_0` 같은 현재 컴파일 순번을 게임 업데이트의 영속 식별자로 쓰지 않는다. 레벨·작성 액터·프리팹·노드의 ID와 인스턴스 세대로 현재 컴파일 자료에 매핑한다. 콘텐츠 지문 v1과 작성 출처 대응 기반은 아래와 같이 구현하며 F3에서 active/visited checkpoint capture와 private restore-start도 연결했다. 직접 child와 supervised host API 경로의 CPU 검증을 마쳤다. 제품 desktop controller·persistent slot·live world/UI 자원 교체·전체 게임 종료 후 재개는 아직 없다. 행동 컴포넌트의 새 VM 준비 범위는 위 F1 절을 따른다.

### 콘텐츠 지문 v1

`internal/studio/savegame_content.go`의 `savegameContentHash`는 전체 제작 문서 JSON을 받아 소문자16진수64자의 SHA-256을 반환하는 순수 함수다. 파일·슬롯·호스트 상태를 읽거나 쓰지 않는다. 입력 전체에 공백을 포함한32MiB 한도를 적용하고 잘못된 UTF-8/surrogate·JSON 문법/중첩·모든 깊이의 중복 키를 먼저 거절한다. 기존 프로젝트 parser와 validator로 unknown·필수 항목·null·버전·참조·제작 데이터 전체를 검증한다. 해시에서 제외하는 이름·편집 레벨·출시·identity 설정도 유효해야 한다.

입력은 `levels`를 가진 내부 프로젝트3~13 또는 이를 감싼 저장 파일14/15다. 구형 단일 장면 문서1/2 및 단일 장면 형태의4~12는 여기서 조용히 프로젝트로 승격하지 않는다. 기존 프로젝트 열기는 바꾸지 않으며, 이 지문을 사용하기 전 기존 세이브 설정 최초 적용 등 프로젝트 문서로 명시적으로 전환하는 경로를 거친다. 구형 문서의 일반 저장만으로 전환된다고 보장하지 않는다. 아직 호스트가 이 함수를 호출하거나 지문만으로 플레이·저장·불러오기를 허용하지 않는다.

| 제작 데이터 | 지문 v1 정책 |
| --- | --- |
| 최상위 프로젝트 `name`, 편집 선택 `activeLevelId` | 제외 |
| 파일14/15의 `release`, `identity`와 외부 저장 파일 버전 | 제외. game ID·dataVersion·migration 경로는 checkpoint 호환성 검사에서 별도로 대조 |
| 내부 프로젝트 버전·`startLevelId`·레벨/장면/액터/물리/논리 | 포함 |
| 전체 에셋·공유 함수·프리팹·인스턴스/binding/override/rule order | 미사용 자료도 포함 |
| UI·PNG·문구·binding·버튼 행동 | 포함. 배포 아이콘과 구분 |
| 중첩 이름·신호 이름·작업 이름·액터 이름 | 포함. `name`을 재귀 삭제하지 않음 |

정규형은 기존 `parseProject → marshalProjectCore`의 유효한 제작 core에 기반한다. 이 과정의 승격으로 원래 스키마가 사라지지 않도록 `sourceSchema`에 원시 `projectVersion`과 원래 레벨 순서의 `levelId`/`sceneVersion`을 별도로 포함한다. 행동/UI 버전은 core에 유지된다. 객체 키와 문자열 escape는 일관되게 직렬화하되 배열은 정렬하지 않고, Unicode NFC 변환·기본값 추론·absent와 명시적0/false 통합도 추가하지 않는다. 기존 저장기의 `omitempty` 규칙은 그대로 적용한다.

숫자 정책은 보수적이다. typed 필드는 기존 parser/writer 규칙을 따르므로 허용된 실수 필드의 `1`, `1.0`, `1e0`은 같은 저장 표기가 된다. 정수 필드는 원래 거절하는 표기를 계속 거절한다. `RawMessage` 수식·초기값·override·fallback의 숫자는 `UseNumber`로 원래 토큰을 보존하여 `1`, `1.0`, `1e0`도 다른 지문을 허용한다. `-0`과 `0`을 합치지 않으며, 허용된 초정밀·underflow 원시 숫자를 다른 토큰이나0으로 다시 변환하지 않는다. 범위를 벗어나거나 overflow하는 값은 기존 validator에서 거절한다. 모든 의미 동등성을 증명하는 방식이 아니므로 일부 의미가 같은 문서도 지문이 다를 수 있다.

SHA-256 입력은 `ViberealSaveContentV1` 뒤 NUL1개와 정규형 JSON 바이트의 결합이다. 이 v1은 지문 투영/인코딩 규칙이며 컨테이너·제작 문서·미래 체크포인트의 `runtimeVersion`과 별개다. 규칙을 바꾸면 도메인 버전도 바꾼다. 해시가 같아도 game ID·dataVersion·runtimeVersion·체크포인트·자원 준비 검증을 대신하지 않는다. 배포용 평탄화나 자원 제거 뒤 다른 자료에서 다시 계산하지 않으며 향후 원본 제작 지문 전달은 별도 연결이다. 파일15/UI13 제한과 PROJECT-04 전체 이어 하기의 미완료 상태는 유지한다.

### 컴파일 출처 대응표 v1 · 개발 중

`compileSavegameRuntime(raw, levelID)`는 같은 원본 문서에서 검증한 프로젝트·콘텐츠 지문·선택 레벨의 기존 컴파일 결과와 호스트 전용 출처 대응표를 함께 만든다. 원본 전체32MiB 한도를 복사 전에 확인하고, 콘텐츠 지문의 Unicode·중복 키·스키마·전체 제작 검증을 거친 같은 소유 사본을 컴파일한다. 호출자가 임의의 콘텐츠 해시를 전달하는 진입점은 없다. 입력과 반환 자료의 소유 관계를 검증하며 슬롯 I/O·호스트/엔진 실행 연결은 추가하지 않는다.

대응표의 주소는 `levelId + container + containerId + kind + id`로 구분한다. 현재 출력의 프로그램·프로토타입·시작 액터·프로그램 노드, 실제로 내보낸 변수/신호 선언·규칙/함수·UI 행동 루트를 기록한다. 작성 출처는 일반 레벨 멤버, `level + placement + prefab + member kind + source ID`의 정적 배치, 동적 프리팹 정의/노드, 프로젝트 공용 함수, UI screen/node를 구분한다. 같은 작성 객체에 액터와 프로토타입 등 여러 컴파일 주소가 대응할 수 있다. 변수 키나 Unicode 신호 이름을 일반 액터 ID 문법으로 제한하지 않는다.

정적 배치의 본문은 binding·override·삭제·규칙 순서를 적용한 실제 출력에 결부한다. resolver가 보관한 모든 참조를 선언으로 취급하지 않는다. 변수/신호 항목은 선언의 출처이며, 레벨 간 전역 값의 동일성·암시적/바인딩 신호 참조·실행 인스턴스·생성 세대와 삭제 참조를 모두 표현하는 상태 저장소가 아니다.

행동 본문에는 출력 문법 버전과 실제 행동 배열의 길이, `{actionIndex, branch: then|else}` 단계로 이루어진 중첩 경로를 보관한다. `nextIndex == length`는 완료된 배열 위치로 허용하지만 없는 분기·범위 밖 위치는 거절한다. 이것은 구조상 위치 검사이며 호출 스택·대기·보간·타이머의 실행 상태를 캡처하거나 복원하지 않는다. 공용 함수의 출력 문법7과 실제 호출자가 전달하는 실행 버전·문맥도 구분한다.

실제 private behavior envelope2/3 결과만 새 준비 진입점이 지원한다. envelope3 안의 world 행동1/2 또는 빈 world와 UI 행동7의 혼합은 기존 의미 그대로 보존한다. private envelope가 없는 구형 컴파일은 새 준비 진입점에서 명시적으로 미지원 오류를 반환하며, 기존 컴파일·플레이 진입점의 지원 범위는 그대로다.

대응표에는 버전1·원본 `ContentHash`·`LevelID`·`CatalogHash`를 함께 둔다. 선택 레벨의 출력이 같아도 다른 레벨이나 미사용 작성 자료가 바뀌면 원본 지문이 달라질 수 있다. catalog 해시는 `ViberealSaveRuntimeCatalogV1` 뒤 NUL1개, 그리고 레벨 ID·Scene JSON·Prototypes JSON·Shared JSON·Behavior 원바이트를 각각8바이트 big-endian 길이와 함께 순서대로 SHA-256에 넣는다. JS의 기본값 추가나 runtime 복사 이전의 호스트 출력 기준이며 compiler/runtime ABI 호환을 보장하는 버전은 아니다.

`matchesRuntime`은 **수정되지 않은 새 준비 결과**를 기준으로 콘텐츠/레벨/출력 해시와 Entries/Bodies 내용을 함께 대조한다. 반환 Project는 준비 당시 사본이며 호출자가 편집해도 지문·컴파일 결과·대응표가 자동 갱신되지 않는다. 편집 후에는 새 원본 문서로 준비 진입점을 다시 호출한다. 슬롯에서 읽은 임의 객체나 수정된 기준 객체를 신뢰하는 인증·복원 validator가 아니다. 컴파일 번호나 catalog 해시만으로 원본 대응표를 재사용하지 않는다. 출처 자료는 현재 엔진 wire·제작 파일·배포물에 추가하지 않으며, 배포본의 원본 대응 전달·전체 체크포인트·플레이어 복원·슬롯 UI·파일15/UI13 실행 허용은 후속 연결이다.

게임 업데이트의 데이터 변경은 명시적인 무코드 변환표로 변수 이름·기본값·열거값·없어진 레벨의 대체 위치 등을 변환하고, 스택/행동 위치가 달라진 진행 중 작업도 정의한 정책으로 처리해야 한다. 변환은 checkpoint 사본에서 수행한다. child 복원과 첫 native frame 승인이 성공한 뒤에만 현재 슬롯을 기존 index revision의 CAS로 갱신하며 이전 slot 세대는 복구용으로 유지한다. 다른 writer가 먼저 바꾸었거나 저장이 실패하면 현재 실행은 유지하고 슬롯은 덮지 않는다. 미래 버전·누락된 변환·알 수 없는 필드는 자동 초기화하지 않는다. 아래 구현은 world 변수·행동 참조와 삭제 레벨의 checkpoint 참조를 변환하는 부분 경로다. 작성 UI, packaged-player 및 실제 플랫폼 인수까지 완료된 것은 아니다.

#### 프로젝트 identity v2 변환표 형식 · 저장·검증·기초 값 변환 구현

기존 file15 `identity.version:1`은 그대로 읽고 쓴다. 변환표가 있는 identity는 `version:2`이며 필수 `migrations: {"steps":[...]}`를 둔다. 각 단계는 정확히 `fromVersion`, `toVersion`, `variableRenames`, `variableDefaults`, `enumMappings`, `levelFallbacks`, `continuationPolicy`를 포함한다. `toVersion`은 `fromVersion + 1`이고 단계는 끊김 없이 이어져 현재 identity의 `dataVersion`에서 끝나야 한다. 각 단계의 네 작업 배열은 비어 있어도 `[]`로 기록한다.

변수 키는 `game:<name>`, `level:<name>`, `entity:<actorId>:<name>` 형식의 ASCII 식별자다. 이름 변경은 같은 scope와 entity owner 안에서만 허용한다. 기본값은 null이 아닌 JSON 값, 열거값 변환은 변수 키마다 고유한 source 문자열 목록, 삭제 레벨 대체는 서로 다른 유효 level ID 쌍으로 적는다. 실행 순서는 이름 변경→없는 값 기본 지정→열거값 매핑→레벨 대체다. `continuationPolicy`는 `preserve-compatible` 또는 `cancel-pending-actions` 중 하나를 명시한다. 후자는 진행 중인 wait/task/tween·예약 행동을 취소하고 시작 이벤트를 다시 실행하지 않는 정책이다.

계획은 최대 256단계, 작업 종류별 단계당 128개, 전체 1 MiB, 기본값 하나당 64 KiB로 제한한다. 알 수 없는/중복/null 필드, 잘못된 키, 끊긴 버전 경로, 다른 scope로의 이름 이동, 중복 매핑 및 future version을 거절한다. Linux에서는 현재 더 낮은 `dataVersion`의 저장을 유효한 변환 경로가 있을 때만 받아, host가 active/visited 레벨 기준을 다시 컴파일하고 변환표를 strict restore candidate로 child에 전달한다. 새 child는 checkpoint 사본의 세계·program 변수 rename/default/enum, pending change event/action 참조, UI gameState를 변환하고 현재 content/catalog 지문으로 다시 결속한 뒤 기존 identity/source validator를 수행한다. 실제 구버전 checkpoint에서 `game:score`를 `game:points`로 옮기고 `game:lives` 기본값을 넣는 Goja·엔진 child·supervised fresh host 검사가 Linux에서 통과했다. [검증 근거](verification/project04-migration-schema-linux-20261205/summary.json).

`levelFallbacks`는 활성/방문 레벨의 registry/history와 simulation·physics·behavior·UI checkpoint 안의 `levelId` 참조를 새 ID로 바꾼다. actor ID와 변수 소유자 같은 안정 ID는 바꾸지 않으며 현재 source/basis 검증에 맞지 않는 checkpoint는 거절한다. 실제 compiled checkpoint의 world fallback은 Goja·engine child·supervised host에서, UI fallback의 phase와 변수 바인딩은 Goja에서 검사했다. [검증 근거](verification/project04-level-fallback-linux-20261205/summary.json). 세이브 설정 소스에는 strict JSON 변환표 편집기와 기본 연속 경로 초안이 연결됐고, Go host 검증·file15 identity v2 저장이 Linux에서 통과했다. 실제 Mac/Windows 폼 GUI는 빌드·조작 인수가 필요하다. 자동 slot 갱신은 첫 native frame 승인 뒤 기존 slot revision을 CAS로 검사하며, 성공 시 구버전 slot은 이전 세대로 보관한다. 충돌 시 최신 revision을 다시 조회한다. 미래 버전·경로 누락·game ID/metadata/checkpoint identity 불일치는 계속 거절한다. Mac/Windows package·GPU와 실제 packaged 앱 종료·재실행 인수는 미완료다.

### 실행 출처와 호출 위치 · 내부 연결

검증된 UI의 적용 가능한 행동 버튼만 `bindUIActions(levelId, entries)`로 실행 전에 한 번 연결한다. 등록 후보 전체의 문법·대상·본문 검증에 실패하면 이전 등록 상태를 바꾸지 않는다. 실제 UI 입력 경로는 표시/방문/순서 검사 뒤 `{levelId, screenId, nodeId}`를 본문과 함께 전달한다. 등록된 본문과 구조가 다르거나 대상이 없으면 실행 예산·큐·정상 대기 흐름을 변경하기 전에 거절한다. 객체 키 순서는 비교에 영향을 주지 않으며 배열 길이·빈칸·분기 위치는 구분한다.

흐름의 시작 `root`, 각 블록/함수의 `body`, 호출한 행동의 `callsite`를 분리한다. 주소는 위 컴파일 대응표의 `world/program/project/ui` 구분을 따르고 레벨은 조회 결과의 `levelId`에 있다. 분기 경로는 `{actionIndex, branch}` 배열이다. 실행한 `current.actionIndex`와 이미 증가한 블록 `nextIndex`를 따로 기록하며 `nextIndex == length`도 유효하다. 함수 호출은 본문 주소를 바꾸되 호출자의 객체 문맥·행동 버전을 유지한다. 이름 있는 작업은 시작 root와 fork 위치를 승계하고, 신호 구독으로 시작한 규칙은 자신의 rule root를 가진다.

`executionOrigins()`는 현재 보관된 흐름의 위치를 독립 사본으로 조회한다. 기존 방문 상태·프레임·wire에 섞지 않으며 인자/지역 값·타이머·이벤트 큐·물리를 저장하거나 새 VM에 복원하지 않는다. 기존 내부 `dispatch(actions)`는 호환성을 위해 유지되고 `root:null`로 명시한다. 이런 흐름을 복원 가능하다고 간주하지 않는다. lifecycle이 없는 구형 세계의 레벨은 최초 UI 등록값이며, 원본/호스트 catalog와의 별도 결부 검증은 후속이다. 원본 지문·배포 전달·전체 체크포인트·슬롯 화면과 파일15/UI13 실행 허용을 완료 처리하지 않는다.

## 검증과 완료 판정

- 동일 입력·고정 dt의 계속 실행과 중간 저장→새 VM 복원을 비교한다. 중첩 함수의 wait, wait(0), 같은 시각 순서, named task 교체/취소, 중간 tween과 timer의 남은 시간을 포함한다.
- 낙하/회전/수면/비활성 본체, 부모가 있는 동적 객체, 삭제 참조와 새 세대, 접촉 중 저장의 중복 enter/contactBegin 방지를 검사한다.
- 마을→유적→마을, 마지막 포탈 뒤 바뀐 값·전역 참조·보상을 저장하고 실제 프로세스 종료·배포 위치 이동 뒤 복원한다.
- 이름/아이콘/출시 버전 변경·동명 다른 게임·편집기 테스트 저장을 구분하고, 업데이트 변환·미래 형식·손상·크기 초과·없는 레벨에서 원본을 보존한다.
- 저장/복원 중 포탈·재시작·연결 종료·오래된 응답·중복 요청·디스크 부족·강제 종료·프로세스 간 경합을 검사한다.
- Mac/Windows 네이티브 메뉴·슬롯 폼·실제 파일 권한·GPU 자원 복원·지원 아키텍처와 배포 게임을 각각 인수한다. CPU 검사는 실제 화면/실기기 인수를 대신하지 않는다.

현재 범용 인벤토리·퀘스트 자료형은 CORE-04/GAME-02·03의 후속 기능이다. 기존 변수로 표현한 진행 저장을 범용 인벤토리 구현으로 확대하지 않는다. standalone HTML 플레이어의 IndexedDB checkpoint와 슬롯 복원은 PR #292에서 구현·병합했다. Safari/Firefox, 실제 origin quota·eviction, Mac/Windows 브라우저 및 packaged native-player 인수는 아직 남아 있다. 전체 상태·파일 저장소·제작/플레이 진입·업데이트 변환·실제 배포 게임 인수가 끝날 때까지 PROJECT-04는 진행 중이다.

### 실행 액터 identity 후보 v1 · 내부 준비 기반

`web/runtime/checkpoint_identity.js`는 액터의 식별 관계를 별도 후보에서 검증·분류·재매핑하는 순수 API다. 현재 세계를 캡처하거나 변경하지 않으며, 슬롯 읽기·쓰기나 새 VM 복원을 수행하지 않는다. 이 v1의 생성 세대는 **원본 프로그램과 그 노드 목록으로 설명되는 세대**에 한정한다. 프로그램 출처가 없는 일반 `spawn`의 노드 묶음을 임의의 프로그램으로 추정하지 않는다.

`createBasis(input)`은 콘텐츠 지문과 레벨별 catalog 지문·prototype·제작 액터 seed·프로그램 노드를 검증하고 호출자 자료와 분리된 내부 사본을 보관한다. 반환값은 내부 사본을 가리키는 불투명 token이다. 호출자는 이 기준 자료를 검증된 원본과 실제 컴파일 결과에서 제공해야 한다. **token이나 자료의 동결은 입력의 진위를 인증하지 않는다.** 이 API는 원본 문서의 콘텐츠 지문이나 컴파일 catalog 지문을 재계산하지 않으며, 슬롯에서 받은 자료를 새 basis로 만들었다고 신뢰할 수 있는 기준이 되는 것은 아니다. 실제 원본·배포 catalog를 준비 경계에 결부하는 연결은 별도다.

`prepare(token, projection, targetSession)`은 형식1의 `sourceSession`, 콘텐츠 지문, 레벨별 catalog 지문·registry·generation witness를 기준 자료와 대조한다. 각 witness의 `{generation, programId}`를 프로그램 노드·prototype·부모 관계와 결부하고, 제작 seed와 살아 있는 생성 액터·다음 생성 번호의 일관성을 검사한다. 한 번 생성한 여러 노드는 같은 generation을 공유한다. 모든 후보 검증이 성공하면 registry의 논리 session을 서로 다른 `targetSession`으로 바꾼 동결 projection과 질의 API를 반환한다. 실패는 원본 입력·기준 token·현재 플레이·슬롯을 바꾸지 않는다. 이 검사는 **제공된 witness의 구조적 일관성**을 확인하며, 그 생성이 실제 런타임에서 발생했다는 이력을 증명하지 않는다.

후보의 `classifyReference(ref)`는 명시적으로 받은 원래 참조를 `null`, `live`, `dead`, `foreign-dead`로 구분한다. `live`는 registry에 같은 세대가 존재한다는 뜻이며, 활성 여부는 registry의 `active`와 구별한다. `remapReference(ref)`는 원래 source session에 속하는 참조의 session만 target으로 바꾸고 actor ID·레벨·세대를 보존한다. 삭제된 참조를 null로 바꾸거나 같은 ID의 새 액터에 붙이지 않는다. 다른 source session의 참조는 `foreign-dead`로 유지하며 원래 session을 바꾸지 않는다. 단, 그 외부 참조의 session이 target과 같으면 새 실행에 잘못 붙을 수 있으므로 **참조를 검사하는 시점에 거절한다.** 이미 재매핑한 참조를 원래 참조처럼 다시 넣는 API가 아니다. `lookupGeneration(levelId, generation)`은 준비한 프로그램 생성 witness를 동결 자료로 조회하며 없는 항목은 null이다. 제작 seed의 generation0은 이 생성 witness 목록과 구별한다.

이 helper는 참조가 들어 있는 모든 상태 필드를 찾아 순회하지 않는다. 따라서 `prepare` 성공만으로 전역/방문 값·프로그램 bindings·함수 인자/locals·task owner·tween 대상·실행 문맥의 참조나 target-session 충돌이 전부 검사됐다고 볼 수 없다. 향후 전체 checkpoint 조립자는 각 자료의 명시적 타입에 따라 **모든 typed actor reference를 열거해 검사·재매핑**하고, private variable/signal binding과 참조 대상 문법을 별도로 검증해야 한다. 일반 문자열이나 task 이름을 참조처럼 검색·치환하지 않는다.

내부 후보 한도는 다음과 같다. 이는 새 helper의 자원 예산이며 기존 플레이·제작 파일·통신 한도를 늘리거나 실행 지원을 추가하지 않는다.

| 항목 | 한도 |
| --- | --- |
| basis 입력 | compact JSON UTF-8 기준32MiB |
| identity projection 입력·출력 | compact JSON UTF-8 기준16MiB |
| 레벨 |256개 |
| generation witness | 레벨별4,096개·전체16,384개 |
| 기존 구조 한도 | 레벨별 살아 있는 액터256개·prototype4,352개·프로그램64개, 프로그램별 노드64개·부모 깊이32 |
| 내부 JSON 순회 | 깊이64·문자열64 UTF-16 code unit·배열 길이16,384·객체 속성64개 |

복사 전에 유한 숫자와 데이터 속성·배열 구조·순회/바이트 예산을 검사한다. getter·`toJSON`을 평가하는 변환으로 입력을 정상화하지 않으며, 빈 배열 항목·추가 속성·사용자 지정 배열 prototype·순환 자료 등 이 JSON 데이터 계약 밖의 값은 거절한다. 후보 자료는 중첩 값까지 동결하며 호출자 입력과 소유권을 분리한다.

**실제 spawn witness 기록은 아래 후속 단계에서 현재 실행 안에 연결했다. 전체 캡처와 방문 간 이력 전달은 후속이다.** 살아 있는 registry나 남아 있는 프로그램 인스턴스만으로 이미 삭제된 generation의 출처를 복원할 수 없고, `nextGeneration`보다 작은 번호를 모두 실제 생성 이력으로 만들 수도 없다. 현재 실행의 기록은 아래 공통 생성 트랜잭션과 예산 정책을 따른다. 전체 typed 참조에 근거한 이력 회수와 방문 간 보존은 별도 연결이다. 이 helper만으로 private binding·전체 typed 상태, 전체 checkpoint, 후보 VM 교체, 슬롯/호스트/네이티브 메뉴, 원본/배포 transport를 완료 처리하지 않으며 파일15/UI13 실행 제한과 PROJECT-04의 전체 완료 기준은 유지한다.

### 실제 생성 출처 기록 v1 · 내부 진단 기반

lifecycle을 사용하는 `VibeSimulation`은 성공한 액터 생성의 출처를 현재 실행 안에서 기록한다. 일반 `spawn`과 프로그램 생성은 같은 `lifecycleChange` 트랜잭션을 거치며, registry가 검증한 실제 할당 generation과 노드 순서를 사용한다. 프로그램 출처는 Behavior가 프로그램·노드·binding 검증을 마친 준비 계획의 `planSpawnOrigin(token)`에서 받는다. 현재 프로그램과 비슷한 prototype 목록을 찾아 출처를 추측하지 않는다. 이 조회는 해당 Behavior의 유효한 준비 계획에만 허용되며 다른 token·오래된 계획·이미 사용한 계획을 거절한다.

새 이력 후보의 검증과 메모리 준비는 물리·registry·behavior commit 전에 마친다. 두 finalizer가 성공한 뒤 준비된 이력의 포인터를 게시하므로, 실패한 생성이나 되돌려진 후보가 성공 이력으로 남지 않는다. 삭제와 활성 변경은 이미 기록한 생성 출처를 지우거나 새 generation으로 만들지 않는다. 노드를 모두 삭제한 뒤에도 보존된 출처는 남는다. 기존 게임의 생성 번호는 그대로 사용하며 seed ID 충돌로 건너뛴 번호를 실제 생성으로 채우지 않는다.

`generationOrigins()`는 동결된 `{version:1, session, levelId, initialNextGeneration, nextGeneration, complete, omittedFromGeneration, generations}`를 반환한다. 목록과 중첩 노드도 동결하며, 나중 생성 때문에 이전 조회 결과가 바뀌지 않는다. 준비 전·종료 후·수명 트랜잭션 중·물리 step 중에는 조회를 거절한다. lifecycle이 없는 기존 실행에는 이 API를 추가하지 않는다. 이 조회 가능 조건이 전체 게임 상태의 확정 틱 checkpoint를 뜻하지는 않는다.

| 생성 종류 | 기록하는 출처 |
| --- | --- |
| `kind:program` | 실제 할당 `generation`과 검증된 `programId` |
| `kind:raw` | 실제 할당 `generation`과 registry의 검증된 노드 순서에 따른 `prototypeId`, 자식의 `parentIndex` |

raw 기록은 알려진 생성 출처이며 누락으로 취급하지 않는다. 다만 **raw 기록을 할 수 있다는 것과 기존 identity 후보 v1이 raw 세대를 검증할 수 있다는 것은 다르다.** identity 후보 v1은 프로그램 출처로 설명되는 generation만 지원한다. raw를 임의의 프로그램으로 바꾸거나 누락한 채 전체 복원 자료를 만들지 않는다. 이 이력 형식 자체도 identity projection v1이나 저장 컨테이너가 아니다. 프로그램 번호·prototype 번호는 현재 컴파일 자료의 주소이며, 원본 콘텐츠 지문·레벨별 catalog와의 결부는 별도로 검증해야 한다.

기록은 생성 출처의 최소 구조다. raw 항목은 외부 부모 참조·생성 변환·활성 값·portal 값까지 담은 원래 요청 전체가 아니며, program 항목도 bindings·변수·함수 인자/locals·호출 스택을 담지 않는다. 현재 상태나 모든 typed reference를 복사·검증한 것으로 사용하지 않는다.

**`complete`는 생성 출처 기록에 누락된 구간이 없다는 뜻이며, 게임을 저장하거나 복원할 수 있다는 뜻이 아니다.** 현재 세계를 준비할 때 registry의 `nextGeneration`이1이고 이후 이력 한도 때문에 누락한 생성이 없을 때 true다. raw 기록이 포함되어도 true일 수 있다. 기존 방문 상태로 세계를 복원해 `initialNextGeneration`이1보다 크면, 그 이전 생성 출처는 여기서 복원하지 않았으므로 false로 유지한다. 살아 있는 registry나 남은 프로그램 인스턴스에서 삭제된 generation의 과거 출처를 재구성하지 않는다. `initialNextGeneration`보다 작은 모든 번호가 실제로 생성됐다는 뜻도 아니다.

이력 보관 한도는 한 Simulation에서 **생성 항목4,096개·raw 노드 합계16,384개**다. 이는 생성 이력 보관 예산이며, 기존 게임의 유효한 spawn을 거절하는 새 gameplay 한도가 아니다. 다음 항목을 보관하면 한도를 넘을 때도 생성 자체는 기존 검증·트랜잭션을 따라 성공할 수 있다. 그 첫 성공 generation을 `omittedFromGeneration`에 기록하고 `complete:false`로 바꾼 뒤, 같은 실행에서는 이후 이력 추가를 중단한다. 앞서 보관한 항목을 밀어내거나 삭제 후 자동 재개하지 않는다. 실패한 생성은 누락 표식도 게시하지 않는다. 누락 없는 자료가 필요한 후속 저장 경로는 이 상태를 명시적으로 판단해야 하며 이력을 몰래 보충하거나 완전한 checkpoint로 취급하지 않는다.

이 기록은 현재 Simulation의 내부 메모리 조회에 한정한다. 기존 frame·visit snapshot·wire·슬롯 파일에는 넣지 않는다. raw 세대의 identity 검증은 아래 v2에 연결했다. 포탈 방문이나 새 Simulation에 이력을 전달하는 정책, 전체 typed actor reference와 private variable/signal binding, 확정 틱의 전체 checkpoint, 후보 VM 교체, 호스트·슬롯·원본/배포 transport와 네이티브 저장 메뉴는 후속이다. 파일15/UI13 실행 제한과 PROJECT-04 및 전체 로드맵의 완료 기준은 유지한다.

### identity 후보 v2와 생성 이력 연결 · 순수 준비 경계

identity projection v2는 프로그램 생성과 일반 raw 생성을 명시적으로 구분한다. `prepare(basisToken, projection, targetSession)`의 v1 입력·검증과 반환 형식은 유지하며 v1에 raw 필드나 새 kind를 섞지 않는다. v2의 프로그램 witness는 `{generation, kind:program, programId}`, raw witness는 `{generation, kind:raw, nodes}`다. 프로그램 노드는 기준 자료에서 얻으며 raw 노드는 `prototypeId`와 자식의 `parentIndex`로 원래 생성 순서를 보존한다. 같은 노드 모양이라는 이유로 raw에 programId를 붙이거나 작성 노드 ID를 만들어 내지 않는다.

raw 묶음은1~256개 노드이며 첫 노드는 루트다. 자식은 범위 안의 부모를 요구하고 앞으로 놓인 부모 index도 허용하되 자신·순환·깊이32 초과를 거절한다. 모든 prototype은 기준 catalog에 있어야 한다. 이미 삭제된 노드를 포함한 전체 생성 ID가 제작 seed ID와 충돌하지 않아야 하며, 살아 있는 노드는 witness의 ordinal·prototype·내부 부모와 일치해야 한다. 현재 살아 있는 root의 외부 부모·controller·forest 검증에는 기존 detached registry 검증을 적용한다. raw 이력에 없는 과거 외부 부모·변환·bindings까지 검증했다고 해석하지 않는다.

v2의 `lookupGeneration`은 `kind`가 있는 witness를 반환한다. program에는 기준 프로그램 노드가, raw에는 명시적으로 기록한 raw 노드가 있다. 소비자는 raw 루트를 프로그램 변수·신호의 소유자로 취급하면 안 된다. 원래 v1의 kind 없는 lookup 반환은 바꾸지 않는다. actor 참조의 live/dead/foreign 분류와 session만 바꾸는 재매핑은 raw 노드에도 같은 식별 규칙으로 적용한다. 삭제된 참조를 null로 바꾸거나 같은 문자열의 새 세대에 붙이지 않는다.

직접 전달한 v2 projection에는 필요한 witness의 일부 집합을 둘 수 있고, 기존처럼 빈 레벨 집합도 허용한다. 포함된 살아 있는 동적 액터와 명시적으로 검사한 source-session 참조에는 해당 witness가 필요하다. 이 직접 준비가 성공했다고 누락 없는 생성 이력이나 전체 게임 상태를 갖췄다는 뜻은 아니다. 동적 generation은 `Number.MAX_SAFE_INTEGER-1`까지, `nextGeneration`은 `Number.MAX_SAFE_INTEGER`까지라는 기존 경계도 유지한다.

`prepareCaptured(basisToken, {version:1, contentHash, levels}, targetSession)`은 실제 조회 결과를 후보 형식으로 연결하는 별도 순수 진입점이다. 각 level 항목은 `{levelId, catalogHash, registry, history}`이며 history는 `generationOrigins()`의 기존 형식1이다. **capture 입력 형식1·history 형식1·출력 identity projection 형식2는 서로 다른 버전**이다. 입력에는1~256개 level이 필요하고, registry/history의 같은 session에서 하나의 sourceSession을 구한다. 충돌하는 별도 sourceSession 필드를 받지 않는다. 중복 레벨을 거절하고 각 쌍의 level ID·session·`nextGeneration`이 일치하며 기준 content/catalog에 연결되는지 확인한다. 비어 있지 않은 방문 레벨 부분 집합은 허용하며 프로젝트의 모든 상태를 자동으로 수집하지 않는다.

capture 연결은 `complete:true`, `initialNextGeneration:1`, `omittedFromGeneration:null`인 이력만 받는다. generation은 중복 없이 증가해야 한다. 빈 이력이면 `nextGeneration`은1이어야 하고, 항목이 있으면 마지막 generation에1을 더한 값이 `nextGeneration`과 같아야 한다. 각 기록 앞의 건너뛴 번호는 **그 다음 생성의 원래 노드 수로 할당을 시도했을 때 제작 seed ID와 충돌한 번호**여야 한다. 살아 있는 자식 수나 유사한 프로그램으로 노드 수를 바꾸지 않는다. 삭제된 seed도 원래 제작 ID 예약에 포함한다. gap이 seed 수보다 크면 즉시 거절하며 공격적인 큰 generation 값까지 반복하는 검증을 하지 않는다. 설명할 수 없는 중간 누락·복원 전의 미확인 prefix·한도 초과 누락을 살아 있는 registry에서 추정해 채우지 않는다.

검증한 capture를 소유한 v2 witness로 옮긴 뒤 같은 identity 후보 validator를 사용하며, 출력은 중첩 값까지 동결한다. 실패는 입력·기준 token·현재 실행·generation ledger·슬롯을 바꾸지 않는다. capture 입력 전체와 출력 projection 각각 compact JSON UTF-8 기준16MiB를 적용한다. v2 raw 노드는 레벨별16,384개·전체65,536개까지이며 각 묶음을 복사하기 전에 누적 개수를 검사한다. 기존 레벨256개, witness 레벨별4,096개·전체16,384개, 살아 있는 액터256개, 프로그램/노드/부모 깊이·JSON 구조·basis32MiB 한도는 유지한다. 이들은 후보 준비 예산이며 gameplay spawn 한도를 바꾸지 않는다.

`generationOrigins()`에는 원본 content/catalog 지문이 없으므로 준비 호출자가 실제 원본·현재 컴파일 자료와 capture의 관계를 제공해야 한다. **basis token과 caller가 준 hash의 일치, complete 표시 및 순서 검사는 입력 인증이나 실제 capture transport의 증명이 아니다.** 임의 슬롯 입력으로 basis를 만들고 같은 hash를 반복했다고 신뢰할 수 있는 원본과 연결되는 것은 아니다. `prepareCaptured`도 engine wire·플레이어·호스트에서 자료를 가져오거나 한 확정 틱의 전체 상태를 캡처하지 않는다.

이번 연결은 raw를 포함한 actor identity 후보까지다. 모든 typed 참조를 열거하는 작업과 foreign 참조의 target-session 충돌 검사는 완전한 상태 조립자가 명시적으로 수행해야 하며, private variable/signal binding은 별도 선언·소유권 검증이 필요하다. 전체 전역/방문 값·함수 인자/locals·스케줄러·물리·UI 상태, 후보 VM 교체, 슬롯/호스트/원본·배포 transport는 계속 후속이다. 사용자 저장 메뉴나 실제 앱 종료 후 이어 하기 완료를 표시하지 않으며, 파일15/UI13 실행 제한과 PROJECT-04 및 전체 로드맵의 완료 기준을 유지한다.

### private variable/signal binding 후보 · 선언과 주소 검증 경계

`createBindingBasis(identityBasisToken, declarations)`와 `preparePrivateBindings(declarationToken, preparedIdentity, consumerRoot, {variables, signals})`는 프로그램의 지속 변수·신호 입력 **주소**를 검증하는 순수 내부 API다. 변수 값, actor/portal 입력, 전체 인스턴스 상태나 VM을 복원하는 진입점은 아니다. 기존 identity v1/v2 및 생성 이력 후보 형식과 공개 반환 형태는 유지한다.

선언 자료는 `{version:1, contentHash, levels}`이며 각 level은 `{levelId, catalogHash, world:{variables, signals, implicitSignals}, programs}`다. 각 program은 `{id, variables, signals, implicitSignals, inputs:{variables, signals}}`다. 빈 배열도 명시한다. 같은 identity basis의 전체 level 집합과 각 level의 전체 program ID 집합을 정확히 포함해야 하며, 아직 생성되지 않은 program도 생략하지 않는다. level별 catalogHash와 contentHash를 해당 basis와 대조한다.

변수 선언은 `{id, scope, type, owner?, options?}`다. `scope`는 game/level/entity, `type`은 boolean/number/string/actor이며 entity에만 owner가 필요하다. world의 entity owner는 기준 제작 seed ID, program의 entity owner는 그 기준 프로그램의 node ID여야 한다. program은 game 변수를 선언하지 않는다. 정규 주소는 기존 `scope:id` 또는 `entity:owner:id` 규칙으로 내부에서 만들고, 중복 주소를 거절한다. 초기값·표시 이름·실제 값·행동 AST나 호출자가 만든 주소 key는 선언 자료로 받지 않는다.

명시 신호는 `{name, type}`이며 boolean/number/string 타입을 갖는다. `implicitSignals`는 해당 world/program의 규칙과 함수 안에서 사용된 신호 이름 집합을 배열로 투영한 것이다. 기존 `behavior.signalNames`와 같이 emit, signal event, 중첩 spawnProgram의 signal binding 문자열을 포함하며 호출되지 않은 함수도 검사한다. 별도 project shared 함수나 UI 행동을 이 namespace에 임의로 합치지 않는다. implicit 배열 내부 중복은 거절한다. 명시 선언과 implicit 사용이 겹치는 것은 허용하며 명시 타입이 우선한다. 명시 선언이 없는 로컬 implicit 이름의 타입은 none이다.

program의 명시 신호 이름에는 `binding:` 접두사를 쓰지 않는다. program의 implicit 사용에 있는 `binding:inputId`는 같은 program의 signal input과 정확히 일치하는 별칭이어야 하며 로컬 신호 선언으로 저장하지 않는다. world에서는 같은 문자열을 일반 신호 이름으로 취급한다. 대소문자·Unicode 정규화를 하거나 비슷한 이름을 합치지 않는다.

변수 input 선언은 `{id, type, options?}`, 신호 input 선언은 `{id, type}`이며 신호에는 none도 허용한다. 받은 variable/signal 두 종류의 input ID는 서로 고유해야 하고 합계32개까지다. **identity basis에는 전체 input 서명이나 행동 AST가 없으므로 이 API가 actor/portal을 포함한 네 종류의 전체 입력 namespace, 실제 선언 누락 여부 또는 AST와의 의미 일치를 독립적으로 증명하지는 않는다.** 신뢰할 수 있는 준비 호출자가 동일한 원본·컴파일 catalog에 연결된 검증 완료 AST에서 명시 선언·implicit 사용과 두 input 서명을 빠짐없이 추출해야 한다. 기존 authored origin Entries는 명시 선언만 담으므로 이것만으로 implicit namespace를 대신하지 않는다.

두 API는 해당 모듈이 만든 실제 opaque token과 실제 identity 후보만 받는다. 선언 token과 후보가 **동일한 identity basis 객체**에서 만들어졌는지 검사하며, hash가 같아도 별도로 만든 basis는 대신할 수 없다. 복사 token, 외형이 같은 객체, 임의 classify/remap 함수를 받거나 실행하지 않는다. 이 내부 출처와 hash 일치는 소유권·자료 연결 검사이며, 호출자가 준 선언을 인증하거나 슬롯 입력을 신뢰할 수 있는 원본으로 바꾸지 않는다.

`consumerRoot`는 재매핑 전 source-session actor reference다. 포함된 level에서 현재 살아 있는 동적 루트 `rt_generation_0`이고 program witness가 있어야 한다. 비활성이지만 살아 있는 루트는 허용한다. seed·자식·삭제된 루트·raw 세대는 소비 프로그램이 될 수 없다. witness가 가리키는 program의 input 선언을 선택하고 `{variables, signals}`의 key 집합이 두 input 집합과 정확히 같아야 한다. 입력이 없어도 두 빈 map을 명시하며 actors/portals나 다른 상태 필드를 섞지 않는다. 이 조건은 identity와 선언의 연결까지이며 살아 있는 registry와 전체 behavior 인스턴스 목록의 일치까지 자동으로 검사하는 것은 아니다.

각 변수 binding은 정확히 `{instance, key}`, 신호 binding은 `{instance, name}`이다. `instance:null`은 소비자와 같은 level의 world namespace를 뜻한다. world 변수 주소는 game/level/entity 선언 중 하나여야 한다. entity seed가 삭제되어도 선언된 주소는 약한 대상을 나타낼 수 있으며 삭제된 값을 만들지 않는다.

`instance`가 actor reference이면 같은 source session·같은 level의 동적 program 루트여야 한다. 소유 루트는 살아 있거나 삭제되어도 되지만, 해당 generation의 program witness가 필요하다. 실제 살아 있는 인스턴스 목록만으로 삭제된 소유자의 선언을 추정하지 않고 witness가 가리키는 기준 program에서 찾는다. raw 루트가 같은 node 모양을 가졌다는 이유로 프로그램 소유자로 취급하지 않는다. seed·자식·다른 level·외부 session·target session의 주소 소유자는 거절한다. 이는 일반 actor 값의 foreign-dead 참조 보존과 구별되는 private 주소 규칙이다.

변수 주소는 선택된 선언의 타입과 순서가 있는 options가 소비 input과 정확히 같아야 한다. options가 없으면 비교에서 빈 목록으로 취급하지만, 명시 options는 string 타입의1~32개 고유한 비어 있지 않은 문자열이다. program 소유의 game 주소, local:/binding: 변수 주소, 없는 key나 다른 entity owner는 거절한다. 삭제된 program entity node도 선언이 있는 주소라면 약한 대상으로 검증할 수 있으며 해당 값의 존재를 요구하거나 복원하지 않는다.

신호 주소는 effective 명시·implicit namespace에 있어야 하고 타입이 소비 input과 같아야 한다. program 소유 주소의 `binding:` 이름은 거절하며, world 소유 literal `binding:name`은 그 world namespace에 실제 있으면 허용한다. 실행 시 `behavior.address/bindInputs`가 중첩 별칭을 이미 원래 소유자의 정규 주소로 풀어 놓는다. 새 helper는 이 저장 주소를 검증하며 입력에서 새로운 별칭 그래프를 따라가거나 수식을 실행하지 않는다.

모든 주소 검증을 통과한 뒤 결과를 소유한 중첩 동결 자료로 반환한다. null world 소유자와 key/name은 유지하며 program 소유 참조는 인증된 내부 identity 후보를 통해 source session만 target session으로 바꾼다. `__proto__`, constructor, toString 등 허용된 ID/이름도 상속 속성이나 특별 동작으로 취급하지 않고 자체 데이터 key로 다뤄야 한다. 실패하거나 반환 후 호출자가 입력을 바꾸어도 원본·token·이전 결과·현재 실행은 변하지 않는다.

기존 identity의 ID/hash 문법과64 UTF-16 단위 문자열 preflight는 바꾸지 않는다. 선언·주소 자료에는 별도320 UTF-16 단위 preflight와 필드별 제한을 적용한다. ID는 기존64자 ASCII, 파생 entity key는 최대136자 ASCII, 신호 이름은 공백뿐이 아닌1~80 Unicode code point, options 문자열은 공백뿐이 아닌1~160 code point다. 짝이 없는 surrogate는 이 새 준비 경계에서 거절한다. 객체는 plain/null prototype의 자체 enumerable data 속성, 배열은 빈칸 없는 표준 배열이어야 하며 accessor·symbol·추가 필드·순환을 허용하지 않는다. 문자열이 길다는 이유로 임의 getter·iterator·toJSON을 실행하지 않는다.

선언 입력은 compact JSON UTF-8 기준32MiB, `{consumerRoot, bindings}` 입력 전체와 반환 주소 map 출력은 각각64KiB까지다. 기존 level256개·program64개/level을 유지하며 context별 변수128개·명시 신호32개, variable/signal input 합계32개를 적용한다. effective 신호 이름은 context별4,096개·전체65,536개까지다. 이 개수는 명시와 implicit의 고유명 합집합이며 program input 별칭은 제외한다. implicit 배열은 별칭32개를 포함할 수 있도록 최대4,128개까지 받는다. implicit 사용을 명시 신호32개 한도에 억지로 넣지 않는다. 이는 새 순수 후보 준비의 내부 예산이며 기존 gameplay와 visit 복원의 허용 범위를 바꾸지 않는다.

실제 실행에서 선언·binding을 캡처하거나 전달하는 연결, 기존 visit의 validateBindings 교체, 변수 값 검증 API, actor/portal 입력, 전역 값의 레벨 간 일관성, 모든 typed 참조·호출 프레임·스케줄러·물리·UI 상태, 전체 checkpoint·후보 VM·슬롯·플레이어·배포 transport는 후속이다. 기존 allowDead 복원 경로를 이번 단계에서 조용히 강화하지 않는다. 원본 인증, 사용자 저장 메뉴 또는 앱 종료 후 이어 하기 완료를 뜻하지 않으며 파일15/UI13 실행 제한과 PROJECT-04 및 전체103개 로드맵 행의 상태·완료 기준을 유지한다.

### 변수 값 map 후보 · 한 문맥의 선언·생존 inventory 검증

`prepareVariableValues(declarationToken, preparedIdentity, {levelId, instance}, values)`는 명시한 한 world/program 문맥의 변수 값 map을 검증하고 actor 값의 session을 옮기는 순수 내부 API다. 기존 `createBindingBasis`의 선언 token과 실제 준비한 identity 후보가 같은 내부 identity basis에서 만들어졌는지 먼저 확인한다. hash가 같아도 별도 basis나 복사 token·외형이 같은 후보로 대신할 수 없으며 호출자가 넣은 classify/remap 함수를 실행하지 않는다. 기존 identity v1/v2·captured 후보와 private binding API의 형식·의미·한도는 유지한다.

소유자 인자는 정확히 `{levelId, instance}`다. levelId는 기준 선언과 실제 identity projection 양쪽에 있어야 한다. basis에만 있고 이번 후보에서 빠진 level은 값 map을 준비할 수 없다. `instance:null`은 그 level의 world 문맥을 선택한다. 그 밖의 instance는 재매핑 전 source session의 actor reference여야 하며, 같은 level에서 살아 있는 동적 program 루트 `rt_generation_0`와 program witness를 요구한다. 비활성이지만 살아 있는 문맥은 허용한다. 삭제된 루트·raw·seed·자식·다른 level·외부 session·이미 target session으로 옮긴 참조는 값 map의 소유자가 될 수 없다.

필요한 key 집합은 호출자가 준 values가 아니라 선언 token의 내부 변수 Map에서 도출한다. 이 key는 기존 basis가 검증한 ASCII scope/id/owner로 직접 만든 `game:id`, `level:id`, `entity:owner:id`이며 ID에 콜론이 들어갈 수 없어 분해가 명확하다. 내부 key 형식이나 기준 node가 예상과 다르면 오류이며, 임의 owner를 추정하거나 필드를 조용히 생략하지 않는다.

world에서는 모든 game/level 변수가 필요하다. entity 변수는 그 제작 seed가 후보 registry에서 generation0으로 살아 있을 때만 필요하며, 비활성 seed도 포함한다. program에서는 해당 witness의 원본 program 선언을 선택하고 모든 level 변수를 포함한다. entity 변수의 작성 node ID는 정확한 기준 program.nodes의 ordinal로 찾아 같은 generation의 `rt_generation_ordinal`에 연결한다. 그 node가 살아 있을 때만 해당 entity key가 필요하다. 자식 하나가 삭제되면 그 자식의 entity key만 제외하며, 살아 있는 루트의 level 변수나 다른 살아 있는 node의 값은 유지한다. program game 변수는 기존 선언 단계에서 금지한다.

values는 이 필요한 자체 key 집합과 정확히 일치해야 한다. 누락·알 수 없는 key·삭제된 entity key·local:/binding: 주소는 거절하며, 유효한 빈 집합도 빈 객체를 명시해야 한다. 빠진 값을 초기값·수식·기본값으로 채우지 않는다. private binding 주소는 삭제된 program이나 entity slot을 약하게 가리킬 수 있지만, 실제 program **값 map의 소유 문맥은 살아 있어야 한다.** 주소 검증의 허용을 값 존재나 복원으로 확대하지 않는다.

선언 타입이 actor인 값에만 내부 identity 검사·재매핑을 적용한다. null, 출처가 증명된 같은 source session의 살아 있는/삭제된 제작 seed·program·raw node 참조, 기존 규칙의 foreign-dead 참조를 허용한다. source 참조는 session만 target으로 바꾸고 levelId·actorId·generation은 그대로 둔다. 다른 level의 actor 값도 그 level이 후보에 포함되어 출처를 검증할 수 있으면 허용한다. private 소유 문맥에 적용하는 같은-level 조건을 일반 actor 값에 적용하지 않는다. 외부 session의 참조 tuple은 유지하지만 target session과 충돌하면 거절한다. 미확인 source 세대·없는 witness·후보에 없는 source level은 거절한다. 삭제 참조를 null로 바꾸거나 같은 문자열의 새 객체에 붙이지 않는다.

불리언은 실제 boolean만 받는다. 숫자는 유한한 number이며 양 끝을 포함한[-1,000,000, 1,000,000] 범위다. 문자열은 실제 string이며 기존 `VibeComponents.value`와 같이160 Unicode code point까지 받는다. 빈 문자열과 공백뿐인 문자열도 options가 금지하지 않으면 유효하다. 선언에 options가 있으면 정확한 문자열 membership을 요구하며 Unicode 정규화·대소문자 변경·선택지 재정렬을 하지 않는다. 참조처럼 보이는 일반 문자열을 검색·치환하지 않고, scalar 필드의 참조 모양 객체도 거절한다.

이 순수 map은 입력 숫자의 `-0`을 보존한다. 이는 helper 입력→출력의 의미이며 기존 behavior snapshot의 JSON 복사가 `-0`을0으로 만드는 동작까지 바꾸었다는 뜻은 아니다. 현재 JS scalar validator가 거절하지 않는 짝이 없는 surrogate code unit도 원래 값으로 유지하며 code point 개수는 현재 런타임과 같은 방식으로 센다. 비어 있지 않은 정상 Unicode 이름·선택지만 받는 private 선언의 `bindingText`를 값 검증에 재사용하지 않는다. compact JSON 바이트 예산에서는 해당 code unit을 JSON escape로 계산한다. 실제 슬롯·Go/호스트·다른 언어 transport의 Unicode와 숫자 보존 정책은 영속 저장 연결 전에 별도 확정해야 하며, 이 단계가 전체 저장 round trip을 보장하지 않는다.

모든 key와 값을 검사한 뒤 소유한 중첩 동결 map만 반환한다. actor reference는 내부 검사 결과에서 새 데이터로 만들고 scalar는 값을 그대로 보존한다. 결과 key는 자체 enumerable data 속성으로 만든다. 입력을 나중에 수정해도 반환값이 바뀌지 않으며 마지막 값에서 실패해도 입력·선언 token·identity 후보·이전 결과·현재 실행은 변하지 않는다. 초기화 함수나 수식은 실행하지 않는다.

새 `variableValueLimits`는 `{owner, values}` 입력 envelope 전체와 반환 map 각각 compact JSON UTF-8 256KiB, 한 map128개 key, 일반 문자열320 UTF-16 단위와 객체 속성128개를 사용한다. 필드별 actor ID64자 ASCII·검증된 key 집합·문자열160 code point 제한은 별도로 적용한다. 복사 전에 기존 strict descriptor·symbol·표준 배열·prototype·순환·깊이 경계를 검사하고, actor session이 길어지는 재매핑 뒤 출력 바이트도 다시 검사한다. 이 별도 profile 때문에 기존 identity64/binding64-속성 profile이나 gameplay 한도가 넓어지지는 않는다. 선언128개와 프로그램 노드64개 범위 안에서 inventory를 도출하며 generation 구간이나 임의 AST를 순회하지 않는다.

이 API의128개 제한은 **한 값 map의 한도**다. 현재 Behavior가 world와 설치된 모든 program에 적용하는 합계 변수128개 등 전체 실행 예산, 전역 game 값의 방문 level 간 일관성, 살아 있는 registry와 전체 behavior 인스턴스 집합의 대응은 별도 전체 상태 검증이다. 여러 map을 개별 준비했다고 이 조건들이 자동으로 성립하지 않는다.

선언과 실제 원본 AST의 연결은 여전히 신뢰 호출자의 전제이며 opaque token·hash 일치가 원본 인증은 아니다. 자동 AST projector, 전역/방문/활성 상태 수집, actor/portal 입력·함수 인자/locals·event/tween·물리·UI 자료의 전체 typed inventory, 기존 visit 복원 적용, 전체 checkpoint·새 VM·슬롯·플레이어·배포 transport는 후속이다. 사용자 저장 메뉴·앱 종료 후 이어 하기·파일15/UI13 실행 지원을 완료로 표시하지 않으며 PROJECT-04와 기존103개 로드맵 상태·완료 기준을 유지한다.

### 선택 레벨의 원본 컴파일 → identity·선언 입력 연결

`compileSavegameBasisInputs(raw, levelID)`는 원본 JSON의 명시한 **한 level**을 새로 준비하고 JS identity·선언 helper가 받을 자료를 함께 반환하는 host 내부 진입점이다. 출력은 `{version:1, identity:{contentHash, levels:[한 항목]}, declarations:{version:1, contentHash, levels:[한 항목]}}`다. 바깥 형식1과 선언 형식1은 기존 identity projection/checkpoint 버전과 다르며 identity basis 입력 자체에 별도 version 필드를 넣지 않는다.

이 진입점은 기존 `compileSavegameRuntime(raw, levelID)`를 한 번 호출하고 그 새 소유 결과만 투영한다. 원본 raw의 strict 파싱·검증과 전체32MiB 제한, 원래 schema를 포함한 contentHash는 기존 준비 경계를 따른다. contentHash·catalogHash는 호출자가 제공하지 않으며, 명시한 levelID를 새 컴파일의 선택 레벨과 대조한다. 이미 승격되거나 배포용으로 펼쳐진 문서를 다시 hash하거나 외부에서 편집한 prepared bundle을 받는 대신, 같은 원본의 지문과 실제 선택 level 컴파일 결과를 결부한다. 새 결과의 origins와 exact compiled catalog 대응도 내부에서 확인한다. 오류는 부분 결과 없이 반환한다.

identity의 prototype 목록은 실제 compiled catalog 전체에서 ID와 `Object.controlled()`에 해당하는 controller 여부만 투영한다. 생성 전용 prototype도 포함하고 mesh/object/collider 자료는 넣지 않는다. 제작 seed는 `Compiled.Scene.Objects`의 순서를 유지하며 기존 `seedRuntimeVisit`와 같이 `prototype_<index>`, `active:true`, parentId를 사용한다. 대응하는 prototype prefix가 실제로 존재하고 prototype ID가 `prototype_<index>`와 일치하며, seed의 전체 Object 값이 해당 prototype의 전체 Object 값과 동등한지 확인한다. 객체 ID만 대조하거나 다른 번호를 추정하지 않는다. 이는 제작 초기 seed이고 현재 살아 있는 registry snapshot은 아니다.

프로그램과 node는 `Compiled.Behavior`의 실제 envelope2/3 catalog에서 읽는다. root-first로 내보낸 node 순서, program ID·prototype ID·parentIndex를 그대로 유지하며 root의 parentIndex 생략과 자식의 parentIndex0을 구별한다. node.portal 등 identity schema에 없는 필드는 빼고 새 projection 사본을 만든다. **전체 program 집합은 이 선택 level의 컴파일 결과에 실제 포함된 집합**이다. 아직 실행 중 생성되지 않은 emitted program도 포함하지만 도달하지 못해 compiler가 제외한 원본 prefab까지 추가하지 않는다. 원본 prefab 순번에 따른 program_N의 공백을 다시 번호 매기지 않는다.

선언은 실제 compiled envelope의 world/program logic을 사용한다. private compile 후 nil이 되는 `Compiled.Scene.Logic`, 원래 unresolved scene·prefab, authored origin Entries로 대신하지 않는다. static placement의 binding/remap·override·제거 결과가 이미 적용된 world 선언을 투영한다. variable의 id/scope/type/entity owner/순서 있는 options, 명시 signal의 name/type, program의 variable·signal input id/type/options만 복사한다. display name·initial value·actor 요구사항·portal 입력이나 runtime 값을 선언으로 보내지 않는다. 전체 네 종류의 원본 input namespace는 기존 compiler의 검증을 그대로 따른다.

낮아진 private 행동의 spawnProgram/programId는 작성용 LogicAction과 다르므로 body 전체를 작성용 decoder로 다시 읽지 않는다. 선언을 위한 작은 compiled read view와 검증된 rules/functions JSON을 사용한다. implicit 이름은 기존 `behavior.signalNames`와 같이 해당 world/program의 rules/functions 안에서 emit name, signal event name, 중첩 spawnProgram의 signal binding 문자열을 수집한다. 호출되지 않은 함수와 중첩 분기도 포함한다. 중복을 제거하고 결정적인 순서로 반환하지만 문자열 spelling·대소문자·Unicode는 정규화하지 않는다.

project shared 함수·UI 행동·변수 초기값·다른 origin 자료는 implicit namespace에 합치지 않는다. program의 `binding:inputId`는 입력 별칭으로 보존해 선언 helper가 대조하도록 하며, world의 같은 문자열은 literal 이름이다. 참조된 명시 signal은 implicit 배열에도 있을 수 있고 기존 선언 helper의 명시 타입 우선 규칙을 따른다. UI를 통해서만 도달한 program은 compiled catalog에는 포함될 수 있지만 UI 자체의 implicit 이름을 world에 추가하지는 않는다.

필수 배열은 빈 경우에도 null이 아닌 배열로 만든다. options·node parent pointer·slice는 별도 사본으로 소유하며 Project/AST/compiled scene·prototype 객체나 원본 buffers를 반환하지 않는다. 반환된 Go projection을 호출자가 편집해도 원본 raw나 독립 준비 결과가 바뀌지 않는다. JS `createBasis`·`createBindingBasis`는 이 projection을 다시 자신의 불투명 token에 소유하고 검증한다. Go 결과가 임의 변경까지 인증된 불변 서명이라는 뜻은 아니다.

투영된 이름·options는 소비자와 같은 필드별 Unicode·공백·길이 조건을 검사한다. Go `strings.TrimSpace`와 JS `trim`의 차이, 특히 FEFF만 있는 이름을 자동 정규화하거나 빈 이름으로 넘기지 않는다. JS 기준에서 유효한 문자열은 그대로 보존하고 그렇지 않으면 이 새 준비 경계에서 오류로 반환한다. 이는 작은 projection 필드 검사이며 별도의 전체 행동 validator나 기존 작성/플레이의 의미 변경은 아니다.

생성한 identity와 declaration 입력 각각 compact UTF-8 JSON32MiB를 적용한다. 기존 선택 level의 객체·prototype·program·node와 선언 한도, bounded metadata 순회, effective signal4,096개/context·전체65,536개 및 alias를 포함한 implicit 배열4,128개 한도를 따른다. program input 별칭은 effective local 이름 개수에서 제외하며 명시/implicit 겹침은 한 번 센다. JSON 바이트 계산은 HTML·line-separator escaping 차이로 JS 소비자와 달라지지 않아야 한다. 새 runtime session·visit epoch·mesh bake를 만들거나 실제 `seedRuntimeVisit`을 호출해 실행 상태를 준비하지 않는다.

기존 private envelope2/3만 지원한다. UI envelope3 안의 world1/2 또는 nil에서 실제로 내보낸 빈 world는 해당 선언 그대로 투영하며 version 승격·새 규칙·초기화를 합성하지 않는다. private envelope가 없는 구형 compile은 기존 미지원 오류를 반환한다. file15 identity/saveEnabled 및 UI13 실행·내보내기 제한은 그대로이며 metadata 준비와 CPU helper 검증이 admission을 열지 않는다.

같은 변경되지 않은 raw에서 서로 다른 level을 따로 준비한 결과를 호출자가 모을 수는 있다. 이때 contentHash가 같고 level ID가 고유하며 각 level의 실제 catalogHash가 유지되는지 확인하고, 합친 결과에 기존 전체 level·바이트·signal 예산과 JS basis 검증을 적용해야 한다. 선택 level 두 개를 합치는 검사는 자동 all-level 준비·방문 이력 전달·현재 상태 동시 캡처를 구현했다는 뜻이 아니다. 배포의 prefab 필터링으로 program 번호/catalog가 달라질 수 있으므로 원본 contentHash만으로 다른 compile의 ordinal을 재사용하지 않는다.

이 단계는 수동으로 선언/hash를 다시 적던 준비 경로를 실제 원본 컴파일에 연결한다. 서명·승인된 현재 프로젝트의 진위, 원본/실제 배포 catalog transport, 전체 방문 generation history와 global/visited/active 상태, continuation/타이머/queue/물리/UI inventory, 확정 틱 캡처, 새 VM/resources 준비와 원자적 교체, 슬롯/앱 재시작은 후속이다. 특히 현재 visit 경로가 삭제 이력을 전달하지 않아 미확인 prefix가 생기는 문제를 이 projection으로 해결했다고 표시하지 않는다. PROJECT-04와 전체103개 로드맵 완료 기준 및 GUI/GPU 인수는 유지한다.
