# 제작자용 게임 UI 계약 — UI-01~03

목표: 제작자가 네이티브 화면 목록/트리/캔버스/디테일에서 Text·Image·Button·Container를 작성하고, 바인딩·규칙·AI 편집·저장·플레이·세 대상 네이티브 배포에 같은 UI를 사용한다. 고정 HUD 꾸미기나 JSON 직접 편집을 완성 경로로 삼지 않는다. UI-01~04 및 discovery의 전체 잔여 범위를 유지한다.

## 단계와 호환성

첫 구현은 공개 프로젝트 데이터·엄격한 검증·저장/되돌리기·참조/이미지 보존·공통 CPU 배치다. 이어서 작성 폼/AI, UI 이벤트·phase/compiled frame, GPU text/image와 모든 backend, 동일 게임 배포를 연결한다. 첫 단계만으로 UI-01/02 완료, 화면 표시 또는 실제 게임 UI 제작 가능이라고 표시하지 않는다.

프로젝트 `ui` 필드를 선택적으로 추가하고 사용할 때 프로젝트 형식을 13으로 승격한다. Scene은 UI 라이브러리를 소유하지 않으며 기존 최대 12를 유지한다. 프로젝트 13은 기존 projectFunctions/prefabs/prefabInstances/prefabRuleOrders를 유지한다. UI 없는 구형 프로젝트는 형식/동작/직렬화를 그대로 유지한다. `ui:null`과 형식 12 이하의 ui 필드는 거절한다. 프로젝트13의 ui 생략은 허용하며 UI 삭제 뒤에도 형식13을 자동 하향하지 않는다. 구형 템플릿에 형식13을 내보내지 않는다. 네이티브 앱의 형식13 플레이·네이티브 배포는 실제 GUI·GPU·패키지 인수 전까지 진입점에서 설명과 함께 거절한다. standalone HTML은 title 화면과 새 게임·타이틀 복귀를 포함한 지원 Game UI 실행 경로를 제공한다. persistent save slot/identity, actor 참조 복합 값과 동적 actor 수명은 계속 거절한다. UI를 조용히 삭제하거나 무시하지 않는다. 단일 Scene/AI 장면 편집은 공용 UI를 보존한다.

## 공개 데이터 v1~v6

알 수 없는 필드, 명시 null, 중복 JSON key, 잘못된 UTF-8·단독 Unicode surrogate escape/타입/비유한 수를 거절한다. 생략 가능한 필드는 아래 명시한 것뿐이다. 기본값은 생성 도구가 작성하며 읽기/저장에서 임의 삽입하지 않는다. 식별자는 기존 `[A-Za-z0-9_-]{1,64}`, 이름은 기존 1~80 Unicode scalar 규칙이다.

- `ui`: `{version:1, referenceSize:[1280,720], images:[], screens:[]}`. 읽기는 UI 형식 1~6을 받으며, referenceSize 각 값은 정수 1~4096이다. 새 UI는 1로 시작한다.
- 이미지: `{id,name,png}`. png는 표준 base64의 실제 PNG bytes. 이미지 ID는 프로젝트 UI 라이브러리에서 고유하다. 기존 모델 Asset 배열을 바꾸지 않고 프로젝트 공용 UI 이미지로 저장하며 모든 화면이 공유한다. 콘텐츠 브라우저에는 모델과 UI 이미지의 종류를 구분해 제공할 계획이다. 일반 텍스처/재질/오디오 Asset 체계의 완료로 간주하지 않는다.
- 화면: `{id,name,role,modal,levels,root,nodes}`. modal은 bool이며 생성 기본값은 title/pause=true, hud/overlay=false다. role=`title|hud|pause|overlay`; levels=[]는 모든 레벨 적용, 비어 있지 않으면 고유하고 존재하는 level ID 목록. root는 정확히 하나의 루트 Container ID. 프로젝트 안에서 화면 ID 고유. 역할별 여러 화면을 허용하며 UI4의 screen 연결로 특정 pause 화면을 선택한다.
- 노드 공통 필수: `{id,name,type,parent,rect,visible,enabled,hitTest}`. hitTest는 auto|none; 생성 기본값은 button=auto, 장식 text/image/container=none이다. type=`container|text|image|button`; parent는 루트만 빈 문자열, 다른 노드는 같은 화면 Container ID. node ID는 화면 안에서 고유. nodes 배열 순서가 sibling/z 순서이며 모든 노드가 root에 연결되어야 한다. visible/enabled는 bool.
- rect 필수: `{anchor:[0,0],pivot:[0,0],position:[0,0],size:[100,40]}`. anchor/pivot는 각각 0~1의 유한 수, position은 -16384~16384, size는 0~8192. 배열 길이는 정확히 2. root rect는 position/anchor/pivot=[0,0], size=referenceSize이고 실제 layout은 뷰포트를 채운다.
- container 추가 필수: `layout`=`canvas|row|column`, `gap`=0~1024, `padding`=[left,top,right,bottom] 각0~1024, `clip`=bool, `background`=`#RRGGBBAA`. 다른 type의 필드 사용 금지.
- text 추가 필수: `text`(0~1024 scalar), `fontSize`=정수8~96, `color`=`#RRGGBBAA`, `align`=`left|center|right`, `wrap`=bool.
- button 추가 필수: text/fontSize/color/align/wrap(위와 같음), `background`=`#RRGGBBAA`. 활성 버튼 클릭은 screenId/nodeId를 가진 UI event이며 고정 버튼 역할만 hardcode하지 않는다. UI2+에서 intent/actions, UI4에서 pause 화면 이동, UI5에서 boolean 조건 대화 분기를 선택할 수 있다.
- image 추가 필수: `imageId`(존재하는 공유 UI 이미지), `fit`=`contain|cover|stretch`, `tint`=`#RRGGBBAA`.
- 노드 선택 필드 `bindings`: `{text?:binding, visible?:binding, enabled?:binding}`. text는 text/button만. UI1/2 binding의 `type`은 boolean/number/string이며 text는 세 타입, visible/enabled는 boolean만 받는다. UI3에서만 text에 `{variable:"game:questLog",type:"stringList",fallback:["열쇠를 찾으세요"]}`를 추가로 허용한다. 목록은 선언 descriptor가 정확히 array<string>이어야 하며 fallback과 표시값은 최대 8개·항목당 120 Unicode scalar·줄바꿈 포함 1024 scalar다. 배열의 다른 구조와 enum·actor 변수는 계속 거절한다. 목록은 단방향 직접 변수 바인딩이다.
- UI6 text/button은 선택 필드 `translations`를 가질 수 있다. 예: `{"en":"Start","ko":"시작"}`. 1~8개 canonical BCP 47 언어 태그(소문자 language, 선택적 Titlecase script, 선택적 uppercase/numeric region)와 문자열을 받는다. 번역 문자열은 각각 최대 1024 Unicode scalar, 화면 전체 UTF-8 합계 64 KiB다. 원본 `text`는 기본 문구로 유지한다. locale이 정확히 없으면 상위 언어, 그 다음 기본 문구를 사용한다. text binding이 있으면 현재 동적 값이 우선한다. 번역은 authored UI와 HTML renderer에서만 사용하며 native projection payload에는 포함하지 않는다.
- game 변수는 전체 프로젝트의 선언을 사용하며 선언 없는 현재 레벨에서도 같은 전역값을 보여야 한다. level 바인딩은 비어 있지 않은 화면 levels 목록을 요구하고 그 모든 레벨에 같은 키·타입·복합 descriptor가 선언돼 있어야 한다. 이름 우연 일치로 모든 레벨에 자동 연결하지 않는다. UI1/2 scalar fallback은 타입 일치·유한 수·문자열160 scalar 이하이고, UI3 stringList는 위의 목록 한도를 따른다. fallback은 runtime 키가 없을 때만 사용한다. UI3의 현재 목록이 표시 한도를 넘으면 게임 상태를 자르지 않고 해당 UI fallback을 사용한다. text 바인딩의 bool은 true/false, number는 유한 JS String(number)(-0은0), string은 그대로 사용하고 stringList는 줄바꿈으로 합친다. 바인딩·부모 visible/enabled를 먼저 평가하고 그 결과로 flow 배치를 계산한다.

## 문자열 목록 바인딩 v3

UI 형식 3은 UI2 버튼 동작을 그대로 포함하고, text 슬롯에 제한된 `stringList`를 추가한다. UI1/2 자료는 계속 UI1/2로 읽고 저장하며, 목록을 추가하는 편집기는 제작자의 확인을 받은 뒤에만 UI3으로 올린다. 목록 기본값은 JSON 문자열 배열로 편집한다. Go 프로젝트 validator, JavaScript layout/runtime, enginewire 작업 경계와 native projection parser가 같은 크기 제한을 적용한다. fallback과 표시값은 최대 8개·항목당 120 Unicode scalar·줄바꿈 포함 1024 scalar다. 허용되는 게임 목록 원본이 표시 한도를 넘으면 연결을 거절하지 않으며 편집기는 해당 목록을 fallback으로 복사하지 않고 빈 fallback을 제공한다. 실행 화면에는 현재 바인딩된 변수만 넘기며, 상한을 넘긴 동적 게임 목록은 보존하고 화면 fallback으로 대체한다.

## 모달 페이지 이동 v4

UI4는 UI3 문자열 목록과 UI2 버튼 동작을 보존하고 `{kind:"screen",screenId:"dialogue_page"}` 연결을 추가한다. 대상은 같은 프로젝트의 `role:"pause"`, `modal:true` 화면이어야 하며 원본 버튼 화면이 적용되는 모든 레벨에서 사용할 수 있어야 한다. 편집기는 조건을 만족하는 대상만 고르고, UI1~3 자료를 UI4로 올릴 때 제작자가 형식 승격을 확인한다.

플레이 중이거나 이미 일시 정지한 상태에서 연결을 누르면 지정한 pause 화면 한 장을 표시하고 게임 입력과 세계 tick을 멈춘다. 이 연결은 별도 대화 엔진이나 저장 데이터를 만들지 않는다. 기존 버튼의 `resume` intent로 대화 페이지를 닫으며, 안정된 checkpoint는 현재 pause 화면 ID를 보존해 복원 후 같은 페이지를 표시한다. 일반 `pause` intent의 기존 다중 pause 화면 표시와 UI1~3 동작은 유지한다. 이 런타임 경로의 Node 검증은 소스 동작만 확인하며 네이티브 형식13 플레이 gate나 실제 네이티브 UI/GPU/device 인수를 해제하지 않는다.

## boolean 조건 대화 분기 v5

UI5는 `{kind:"branch",variable:"game:questAccepted",trueScreenId:"accepted",falseScreenId:"declined"}` 연결을 추가한다. 조건은 버튼을 누른 순간의 게임 상태에서 평가한다. game boolean은 모든 적용 레벨에 실제 선언되어야 하며, level boolean은 원본 화면의 levels를 지정하고 그 모든 레벨에 선언되어야 한다. 참·거짓 대상은 서로 다른 모달 pause 화면이어야 하고 모든 적용 레벨에서 사용할 수 있어야 한다. 네이티브 편집기는 호환되는 boolean과 화면만 고르며, UI1~4를 UI5로 올릴 때 명시적인 승격을 요구한다. 분기 연결은 변수 값을 바꾸지 않는다. 기존 행동을 사용해 대화 선택이 boolean을 설정하고, 후속 버튼이 그 값으로 결과 화면을 고른다.

샘플 퀘스트는 수락 여부에 따라 전용 수락·거절 결과 페이지로 이동한다. Go 저장 검증, JavaScript 런타임, macOS 편집 모델과 Windows portable 모델이 변수 참조·대상 화면·버전 승격을 검증한다. UI5 소스와 Linux 검증은 네이티브 프로젝트 형식13 플레이·내보내기 gate나 실제 Mac/Windows GUI·GPU/device 인수를 해제하지 않는다. standalone HTML에서 지원하는 Game UI 범위는 아래에 따로 명시한다.

이 기능은 Game UI의 데이터·작성·CPU 투영 계약을 확장한다. standalone HTML은 아래 지원 범위의 형식13 Game UI를 실행한다. 네이티브 형식13 플레이·배포 gate와 실제 macOS/Windows GUI·GPU 표시 및 패키지 인수는 그대로 별도 조건이다.

## 언어별 문구 v6

UI6는 UI5 기능을 보존하면서 text/button에 `translations`를 저장한다. 작성 창은 언어별 문구를 편집하고 현재 문구 선택과 별도로 미리보기 언어를 전환한다. standalone HTML은 등록된 locale 중 브라우저 언어와 일치하는 언어를 선택하고, 게임 설정에서 바꾼 언어를 이 브라우저에 게임별로 저장한다. HTML 게임은 선택 locale의 언어와 명시 script에 따라 각 Text/Button의 `lang`·`dir`을 설정하고, 왼쪽/오른쪽 정렬을 읽기 방향의 시작/끝으로 배치한다. 명시 script는 언어 기본 방향보다 우선한다. 글리프 선택과 문자 shaping은 브라우저/OS에 맡기며 폰트를 프로젝트에 포함하지 않는다. Native preview/player는 아직 locale 선택을 연결하지 않아 기본 문구를 표시한다. CoreText/DirectWrite 글리프 fallback과 shaping, native/device 언어 선택 인수는 열린 항목이다.

## 형식13 standalone HTML Game UI 실행 범위

standalone HTML은 `ui`와 검증된 PNG 크기 metadata를 core simulation payload와 분리해 포함한다. Worker의 실제 simulation adapter가 Game UI 버튼 action을 적용하고 projection을 생성하며, 화면 이동·resume·restart·UI5 boolean branch를 실행한다. 화면의 scalar/string-list text binding과 PNG image도 화면 크기에 맞춰 표시한다. UI4 이동으로 modal pause 화면에 들어가면 Game UI가 input을 소유하고 세계 tick을 멈춘다. modal flag는 gameplay input을 차단하지만, playing phase의 다른 화면에 modal만 지정한 경우 그 자체로 세계 시간을 멈추지는 않는다. 레벨 전환 시 UI가 참조하는 game-level 변수만 전달한다.

format13 샘플의 standalone HTML은 title 화면에서 시작하고 `newGame`으로 새 세션을 만든다. 시작 레벨의 title 화면이 있는 프로젝트는 `returnToTitle`로 돌아가며, 이 전환은 레벨 방문과 게임 변수를 초기화한다. 대화·세부 화면·수락/거절·조건 분기·resume/restart도 지원한다. persistent save slot/identity, actor reference composite values와 dynamic actor lifecycle은 계속 거절한다. 이 지원은 네이티브 앱에서 형식13을 재생하거나 배포하는 gate를 해제하지 않는다. 실제 macOS/Windows Game UI canvas, GPU, IME, device-loss, packaged-game 인수도 별도다.

## 버튼 연결 v2/v4/v5와 실행 기반 · 소스 구현 중

2026년 12월 1일 후속 구현이다. **공개 데이터·저장, 공통 실행 모듈, 네이티브 합성 모듈의 기반을 구현했으며 네이티브 플레이·배포 연결은 아직 미완료**다. 네이티브 프로젝트13의 실행 제한과 공식 배포 gate는 유지한다. standalone HTML은 별도 지원 범위를 아래에 설명한다. 후속 엔진/화면 구동부 연결은 파이프6과 game.ui.runtime.v1을 명시적으로 협상한다. 구형 파이프5와 새 UI 자료를 혼용하지 않는다.

### 버튼 데이터와 저장

UI v1의 필드·왕복·신규 생성 기본값은 유지한다. `ui.version:2` 이상에서 Button만 선택 필드 `onClick`을 가진다. intent/actions는 UI2 이상, 화면 이동은 UI4 이상, 조건 대화 분기는 UI5 이상에서만 허용하며 한 형태만 지정한다.

- `{kind:"intent",intent:"newGame"|"pause"|"resume"|"restart"|"returnToTitle"}`
- `{kind:"screen",screenId:"모달 pause 화면 ID"}` (UI4)
- `{kind:"branch",variable:"boolean game/level 변수",trueScreenId:"참 모달 pause 화면",falseScreenId:"거짓 모달 pause 화면"}` (UI5)
- `{kind:"actions",actions:[기존 행동 1~16개]}`

intent와 actions를 섞거나 다른 노드에 지정하지 않는다. 행동의 set/add/toggle/call/emit/portal/spawn 등은 기존 타입·표현식·참조·예산 검증을 재사용하며 실행 코드나 별도 스크립트를 저장하지 않는다. UI에는 암묵적인 이벤트 인자·지역 변수·프리팹 비공개 문맥이 없다. 레벨 변수·직접 공개 액터·레벨 함수·신호·레벨 이동과 레벨 참조를 사용하는 생성 바인딩은 명시적인 화면 levels가 필요하고 모든 적용 레벨에서 유효해야 한다. 프로젝트 공용 함수와 각 적용 레벨에 선언된 game 변수만 사용하는 전역 행동은 허용하며, 함수 인자에 레벨 참조를 넣으면 그 참조의 levels 조건도 적용한다. Browser Studio의 프로젝트 함수 actor 인자는 직접 공개 액터를 선택하고, 모든 적용 레벨에 같은 ID의 객체가 있으며 parameter의 `requires`/`requiresCollision` 기능을 만족해야 한다. 화면 적용 범위를 바꿔 기존 actor 인자가 유효하지 않으면 해당 행동을 보존한 채 편집을 닫고, 유효한 범위로 돌아오면 다시 편집한다. UI의 emit/신호 연결은 각 레벨의 공개 신호 선언을 요구한다. 기존 행동의 미선언 신호 허용은 변경하지 않는다. UI 행동의 game 변수 읽기·변경 모두 화면이 적용되는 모든 레벨의 실제 선언이 필요하다. 표시 바인딩의 합집합 카탈로그·fallback 정책과 구별한다.

onClick이 있는 자료는 UI2 이상이어야 하며 screen 이동은 UI4, 조건 대화 분기는 UI5여야 한다. UI1 자료의 읽기·전체 교체도 계속 허용한다. 화면 한 개를 보내는 저장 `gameUIScreenSet`과 초안 `gameUIPreview` 명령은 `uiVersion:2`~`5`로 명시 승격할 수 있다. 기존 형식 생략은 버전을 보존하며 명시적 downgrade는 거절한다. UI3는 UI2 동작과 stringList를, UI4는 UI3까지의 필드와 모달 화면 이동을, UI5는 UI4까지의 필드와 boolean 조건 분기를 보존한다. 저장 전 참조 검증·디스크 쓰기·영수증·undo/redo·복사를 재사용하며 UI 행동에서 사용하는 변수/함수/신호/레벨/화면을 지우면 원본을 보존하고 거절한다. stringList, 화면 이동, 조건 분기는 각각 필요한 UI 형식으로 명시 승격한다. 실제 창·제공자·배포 인수와 데이터 명령 검사를 구분한다.

### 공통 실행 모듈과 남은 통신 연결

`web/game-ui/runtime.js`는 한 방문의 world adapter와 검증한 UI를 묶는다. adapter는 `deferStart:true`로 만든 아직 시작하지 않은 시뮬레이션이어야 한다. 적용 화면의 행동과 초기 바인딩을 시작 전에 검사한다. host가 전달할 gameState는 다른 레벨에서 보존한 공개 primitive game 값이며 현재 레벨의 실제 값이 우선한다. 타이틀에서는 시작 규칙·물리·시간이 진행하지 않는다. playing/paused는 게임 세션의 존재와 별도 상태이고, 창 비활성 중단은 별도 input.paused 이유로 유지한다.

명시 UI 행동과 그 change/signal 연쇄는 같은 bounded interpreter에서 처리한다. UI dispatch는 tick(0)을 호출하지 않고 시작 이벤트·새 작업의 resume·기존 wait/tween/timer를 진행하지 않는다. 취소/삭제/비활성 대상의 대기 resume/start는 보관 전에 제거한다. 직접 호출의 즉시 구간은 실행하고 wait 이후 구간과 새 task는 다음 실제 세계 tick까지 보관한다. paused에서 Resume은 상태·시계를 보존하며 키를 비운다. modal은 게임 입력을 막지만 자체로 세계 시간을 정지시키지 않는다.

활성 화면은 title에서 title→overlay, playing에서 hud→overlay, paused에서 hud→pause→overlay 순서이고 같은 역할 안은 작성 순서다. 뒤의 화면이 입력 우선이다. 유지하는 projector는 카탈로그를 한 번 검증·복사하고 onClick을 제외한 트리를 소유한다. frame마다 행동을 복제하거나 다시 검증하지 않으며 최종 배치/클릭 판정 의미는 공통 layout과 같다. 역할이 다른 화면의 동일 node ID도 screen ID로 구분한다.

모듈의 activate/intent는 방문·자원·표시 frame·viewport 세대와 순차 seq를 가진다. 표시 이력은 최대32개/8MiB, UI frame은512KiB, 처리 결과 재전송 이력은64개다. 순서 공백·다른 내용의 같은 seq는 오류, 오래된 방문/화면·현재 비활성/차폐 버튼은 명시 거절이다. 거절도 처리 번호를 소비하고 같은 요청 재전송은 같은 결과를 반환한다. 클릭 위치를 당시 표시와 현재 상태에 모두 대조한다. 크기 변경은 새 viewport 세대를 요구한다. 공통 컴포넌트 단계에서는 실제 통신 한도를 바꾸지 않았다. 후속 파이프6·native admission의 연결은 아래 실제 프로세스 계약을 따른다.

New Game/Restart/Return to Title은 host가 프로젝트 전역 값·방문 기록과 초기 레벨을 새로 준비해야 하는 전환 요청이다. 현재 방문은 요청 이후 정지하며 실제 초기화를 했다고 응답하지 않는다. portal도 남은 행동을 중지하고 전환 요청으로 남긴다. host는 reliable 처리 응답을 전달한 뒤 방문을 교체해야 한다. frame 병합 또는 portal 중계만으로 ACK를 전달하지 않는다. 적용 중 오류는 Unicode scalar 최대1024자의 정상 문자열로 기록하고 해당 방문을 실패 상태로 고정한다. 부분 변경을 재실행하지 않으며 이후 UI intent도 거절한다. **오류 화면의 복구는 host의 중지/새 세션 준비 경로로 제공해야 한다.** 실패한 world에서 authored Restart만 다시 실행하는 경로는 제공하지 않는다.

후속 소스에서 UI 전용 컴파일·종속성 수집과 별도 행동7 실행 문맥을 연결했다. 후속 파이프6에서 logic 없는 장면의 frame 계약, wire/host/child FIFO와 ACK, native 표시 token·입력·world/UI 동시 게시를 소스에 연결하고 검증 중이다. 실제 Goja/Node 검사와 소스/컴파일은 GPU·완성 게임 인수를 대신하지 않는다. 선택적 HTML은 기존 객체 수명 지원 제한까지 따로 검증한다.

### UI 전용 컴파일과 기존 규칙 호환

UI가 있는 프로젝트13은 내부 컴파일 자료3을 만든다. `uiActions:{version:1,actionVersion:7,entries:[{screenId,nodeId,actions}]}`를 기존 logic/projectFunctions/programs와 함께 보관한다. 적용 레벨의 모든 행동 버튼이 시작점이며 숨김·비활성 여부로 누락하지 않는다. UI1·intent 전용·빈 UI의 표는 비어 있다. UI가 없는 기존 프로젝트의 내부 자료1/2 경로는 유지한다. 이 자료3은 후속 파이프6의 UI 시작 경로에서 사용하며 **구형 wire5와 호환되지 않는다**. 네이티브 형식13 플레이/내보내기 gate는 유지한다. standalone HTML은 아래에 적은 Game UI subset만 지원한다.

원본에 logic이 없으면 실행 사본만 빈 행동1로 정규화한다. 세계 행동1/2의 문법·표현식·종료 행동 뒤 계속 실행하는 의미는 보존하고, 행동3 이상은 기존의 내부7 변환을 유지한다. UI 직접 행동·중첩 함수·분기·대기·작업은 별도7 문맥을 이어받는다. UI가 만든 신호/변수 변경을 구독하는 세계 규칙은 새 세계 문맥을 사용하며 프리팹 비공개 규칙은 기존7을 따른다. 작성 원본의 버전·행동을 다시 저장하거나 자동 승격하지 않는다.

버튼에서만 쓰는 생성 프리팹, 중첩 생성과 공용 함수, 그 모델 에셋도 컴파일·배포 사본에 포함한다. 기존의 모든 공용 함수 수집 정책은 좁히지 않는다. 사용처는 화면/버튼/정확한 경로와 적용 레벨을 표시할 자료를 제공하며, UI 생성에서 도달한 프리팹의 공용 함수도 포함한다. 공개 행동의 spawn만 private spawnProgram으로 변환하고 문자열·표현식·작성 UI 사본은 보존한다.

행동 표는 최대512개 연결·버튼당1~16개이며 전체 행동4MiB에 합산한다. 기존 프로그램1MiB·원본4,352개/3MiB 한도도 유지한다. PNG·시각 자료는 행동 표에 중복하지 않는다. CPU 방문 모듈의 선택 필드 `compiledActions`는 현재 레벨의 `(screenId,nodeId)` 행동 버튼과 정확히 일치해야 한다. 중복·누락·다른 레벨·intent 대상·유효하지 않은 행동은 세계 시작 전에 거절한다. 표 입력4MiB와 시각/상태 입력8MiB를 각각 제한하고, 바인딩 뒤 보관할 전체 카탈로그도8MiB를 넘지 않아야 한다. 이 수치는 컴포넌트 입력 경계다. 후속 파이프6은 아래 계약에 명시한 세계/UI/전체 시작 한도를 추가로 검사한다.

실제 Go 컴파일 산출→JS 검증→Goja/Cannon→UI 행동→방문 복원 검사를 연결했다. programs가 빈 배열이어도 방문에는 logic.instances가 필요하다. 후속 실제 호스트 연결은 프로젝트13 안의 구형 장면1/2도 내부 자료3 존재에 따라 자원·프레임을 준비해야 하며, 기존 장면 버전 분기만으로 UI를 누락해서는 안 된다. 이 컴파일 단계 당시 후속이었던 통신·합성·입력과 버튼 작성 폼/AI의 현재 소스 연결은 아래 단계 기록을 따른다. 실제 화면·지원 기기·새 템플릿/배포 인수는 남아 있다.

### 네이티브 합성 모듈과 자원 예산

공통 `prepareScreens`는 같은 크기/scale의 기존6필드 projection 배열을 입력으로 삼고 최대16화면/512노드·8192draw·4096texture·패딩 포함32MiB를 합산한다. text key에 화면 ID를 넣고 공용 이미지는 중복 제거한다. 빈 배열은 no-UI plan이며 기존 단일 prepare의 출력/키는 보존한다. 소수 배율의 기존 경계 타일 추가 할당은 개선 후보로 남긴다.

Mac `GameUIRenderPass`와 Windows `RenderPass`는 기존 device/context/encoder/target을 빌리는 그리기 모듈이다. 별도 창·clear·command commit·Present/SwapBuffers를 소유하지 않는다. 기존 캔버스와 새 모듈의 texture 예약은 process 공용32MiB ledger로 연결했다. 준비 전 예약, 부분 업로드 실패, 사용/대기/회수 중 청구, 확인 불가능한 GPU 완료의 quarantine과 새 할당 거절을 공유한다. completion은 실제 발행한 세대/번호로 확인하며 미발행 번호·context 복원/삭제 실패를 자원 반환 성공으로 처리하지 않는다.

이 합성 기반 단계에서는 CPU128MiB 단일 준비 예산과 결과 수명 API까지 추가했고 editor/runtime 작업 스케줄러 및 실제 Viewport 호출은 후속이었다. 이후 파이프6 단계에서 공용 준비 스케줄러와 세계/UI 합성, 기본 HUD 대체의 소스 연결·CPU 검사·전체 helper 링크를 마쳤다. 현재 남은 실제 한 프레임 표시·자원 회수·장치 복구·Windows/Intel Mac·완성 앱 인수와 구분한다.

## 한도와 이미지

16 화면, 프로젝트 전체512 nodes, 화면당256 nodes, root 포함깊이16, 전체256 bindings. 이미지 최대64개, PNG 하나/합계 base64 해독 후 원본 PNG 파일 bytes 4 MiB, 변당1~2048, 전체 decoded RGBA 최대32 MiB. PNG는 구조/CRC/IEND/실제 디코딩을 검사하고 APNG/뒤붙인 데이터/변형 base64를 거절한다. 생성 도구가 기본값으로 작성한 값도 같은 한도로 검증한다. 전체 프로젝트32 MiB 한도 유지. decoded RGBA는 영구 프로젝트 JSON에 복제하지 않는다. 실제 PNG 검증/디코딩은 Go 가져오기·읽기 경계가 담당한다. JS runtime/layout은 검증된 이미지 ID/크기 메타데이터를 받고 PNG decoder를 중복 구현하지 않는다. Go/JS parity는 타입·노드·바인딩·배치 입력/fixture 경계를 뜻하며 JS 단독 PNG ingress 검증 완료로 표시하지 않는다. 폰트 atlas 메모리는 후속 GPU resident32 MiB 계약에서 이미지와 합산한다.

현재 값은 보수적 초기 계약이며 화면/예산 확대는 측정 뒤 버전/설명과 함께 변경한다. 쓰기·플레이 한도는 조용한 일부 생략 대신 명시 오류다.

## 공통 배치 규칙

유한한 뷰포트 논리 크기 W,H(각1~16384)에 scale=min(W/referenceWidth,H/referenceHeight). root는 논리크기 W/scale,H/scale로 뷰포트 전체를 채운다. container content는 padding을 뺀 rect(최소0). canvas child의 좌상단은 content.origin+anchor*content.size+position-pivot*size. row/column은 sibling 순서로 padding origin에서 size와 gap만큼 배치한다. flow children의 anchor/pivot/position은 [0,0]이어야 한다(무시되는 값을 조용히 저장하지 않음). container clip=true는 자신의 content rect로 자식들을 자르며 ancestor clip과 교차한다. 컨테이너 자체 background는 자신의 rect와 ancestor clip을 사용한다. 루트 viewport clip은 항상 적용한다. 그리기/hit-test는 같은 clip을 사용한다. 부모 visible=false면 자식도 숨기고 enabled=false면 자식도 비활성이다. 안 보이는 flow child는 배치 공간에서도 제외한다. 음수 content size는0으로 clamp하되 authored child size/위치는 수정하지 않는다.

CPU layout은 순수 함수이며 입력 불변, stable pre-order paint list를 만든다. 출력 paint rect/clip과 hit 좌표는 입력 W,H와 같은 viewport 논리 단위이며 좌상단 원점·Y 아래 방향이다. reference 배치 결과에 scale을 정확히 한 번 적용한다. 경계는 left/top 포함, right/bottom 제외다. hit-test는 역 paint 순서에서 visible인 hitTest=auto 노드의 rect/clip을 찾는다. 첫 대상이 enabled Button이면 활성 후보, disabled Button 또는 다른 auto 노드는 차단으로 반환해 뒤의 버튼을 누르지 않는다. hitTest=none인 장식은 의도적인 통과이며 차폐하지 않는다. 대상이 없을 때도 modal=true는 viewport 전체를 차단하고 modal=false는 통과한다(role보다 명시 modal 값이 우선). 모든 출력 rect/clip/scale은 유한 수여야 하며 잘못된 입력은 오류다. native는 이 최종 배치 결과를 표시·hit-test에 사용하고 자체 다른 배치 의미로 재계산하지 않는다. hover/focus/capture·실제 텍스트 측정·이미지 upload는 아직 이 함수의 완료 범위가 아니다. image contain/cover/stretch의 source/destination 계산도 같은 모듈에 둔다. 각 GPU backend가 다른 layout 의미를 구현하지 않는다.

## 후속 실행·입력 계약 필수사항

UI projection은 전체 Frame의 일부로 world와 동일 epoch/revision의 원자적 게시에 포함한다. UI 이미지/font bytes는 prepared resource catalog로 전달하고 매 frame 복제하지 않는다. 클릭은 최신 InputState 한 번 전송으로 넣지 않으며 순서 있는 유한 큐+applied ACK·중복 제거·세대 검증을 구현한다. 큐 포화는 명시 거절/회복이며 승인한 이벤트를 조용히 버리지 않는다.

title/playing/paused 단계와 runtime UI 상태는 제작 데이터와 분리한다. title에는 world 초기 start 행동/물리/timer를 진행하지 않고 UI 이벤트만 처리한다. paused에서도 UI phase는 동작한다. 시작/재시작은 정확히 한 번 상태 초기화, Resume은 world 시간을 보존한다. modal/focus/capture 입력이 게임 이동·점프로 새지 않고 focus loss·중지·재시작·레벨/자원 교체 시 pressed 상태를 취소한다. 첫 title 뒤 New Game/Restart는 gameplay/HUD로 전이하고 ReturnToTitle은 별도 의도다. New Game/Resume 같은 intent와 일반 변수·함수·신호 규칙을 연결한다. Continue는 세이브게임 구현 전 제공하지 않는다.

## 검증·제품 진입

### 공통 배치의 분리 작업과 미리보기

작성용 프로젝트 최대 형식은13, 장면은12다. 개발본에 보존된 기존 템플릿은 프로젝트12까지만 읽으며, 새 템플릿의 프로젝트13 읽기 계약과 여전히12까지인 제품 실행 허용 범위는 아래 배포 준비 단계에서 구별한다. 기존 plan/mesh 작업은 작성 문맥 13과 장면 12를 함께 받을 수 있어야 하며 이 허용을 형식13 게임 실행 지원으로 확대하지 않는다. 작업 통신 버전 5와 기존 요청 14 MiB·응답 32 MiB 한도는 유지한다.

`gameUIProjection` 작업은 `{kind,ui,screenId,width,height,variables,imageSizes}`를 모두 명시한다. 호스트가 프로젝트의 공개 변수/레벨 참조와 실제 PNG를 검증하고, 모든 이미지의 width/height/fileBytes/rgbaBytes 메타데이터와 압축 PNG를 전달한다. 디코딩 RGBA·전체 게임 세계는 전달하지 않는다. 현재 방식은 제작 미리보기이며 GPU 매 프레임마다 이미지를 전달하는 계약이 아니다. PNG 원본 합계 4 MiB는 base64를 포함해 작업 한도 안에서 처리하고, 향후 준비 자원 캐시는 별도다.

별도 Goja 작업은 같은 `projectScreen`을 사용하며 결과는 screenId/modal/width/height/scale/nodes다. 호스트는 요청과 같은 화면·크기·scale·preorder 노드/작성 스타일, 유한한 rect/clip/image 범위를 검증한 뒤 받는다. 출력에는 PNG 원문을 넣지 않는다. variables는 최대256개 game:/level: 키와 boolean/유한 number/160 scalar 이하 string이며 null·잘못된 Unicode·타입은 거절한다. 누락된 변수만 작성 fallback을 사용한다.

desktop `gameUIPreview` 요청은 `{type,ipc,baseProjectRevision,uiRequestId,screenId,width,height,variables}`에 선택적인 `screen`·`draftRevision` 쌍을 받는다. 두 필드를 생략하면 저장본, 함께 보내면 아직 저장하지 않은 화면 하나의 초안을 미리 본다. 초안의 ID는 screenId와 같아야 하고 draftRevision은 유효한 요청 ID 형식이어야 한다. 호스트는 현재 공용 이미지·변수 선언에 초안을 복사해 합치며 새 화면도 허용한다. UI가 없는 프로젝트는 작업 사본에만 1280×720의 빈 라이브러리를 만든다. 저장 형식·원본·이력은 바꾸지 않는다. 프로젝트 수정 번호·요청 ID·유한한 뷰포트 크기·기본 변수 형식을 복사/취소 전에 확인한다. 비동기 작업은 실행 중 하나와 최신 대기 하나로 제한한다. 새 요청은 이전 작업을 취소하고 아직 시작하지 않은 미리보기를 최신 요청으로 합칠 수 있다. 취소한 검증/PNG 디코딩이 끝나야 대기 작업을 시작한다. 이 병합은 미리보기에만 적용하며 게임 버튼의 순서/적용 ACK를 대신하지 않는다.

결과 `{type:gameUIPreview,uiRequestId,projectRevision,screenId,draftRevision?,projection 또는 error}`는 활성 요청 ID·세대·프로젝트 및 초안 수정 번호를 확인하고, 현재 프로젝트와 최신 요청에 해당할 때만 게시한다. 성공한 프로젝트 변경은 실행 중 미리보기를 취소하고 대기 요청을 지운다. 종료는 취소 후 작업을 회수한다. 미리보기는 프로젝트·history·플레이 상태를 변경하지 않는다. 네이티브 작성 화면과 GPU 미리보기 소스는 아래 계약으로 연결했다. 실제 창/GPU 인수와 네이티브 게임 실행 UI 연결은 남아 있다.

최종 진입점은 프로젝트 콘텐츠의 ‘게임 UI’, 화면 목록/트리/2D 캔버스/디테일·바인딩/이벤트. native 양 OS 편집과 AI/UI 전용 변경은 같은 원자적 project commit을 사용한다. 첫 데이터 단계의 개발용 IPC 수정 명령은 native 작성 화면의 대체 완성품이 아니다. UI 지원 미완성인 개발본은 네이티브 플레이/배포 거절 이유를 state와 해당 명령의 오류에 함께 표시한다.

개발용 `gameUISet`은 현재 projectRevision과 UI 전체를 보내는 원자적 변경이다. 기존 desktop 요청 3 MiB 한도를 유지하므로 PNG 원본 합계 4 MiB의 모든 유효한 라이브러리를 이 명령으로 편집할 수 있는 것은 아니다. 이 때문에 실제 작성 화면은 아래의 파일 경로 기반 이미지 가져오기와 화면 단위 변경을 사용하며, 조용한 분할 적용이나 일부 생략은 허용하지 않는다. 화면 단위 변경도 최악의 JSON escape 크기를 검사하고 실패 시 초안을 보존한다. 네이티브 형식13 실행/내보내기 거절은 호스트와 양쪽 native 진입점에서 같은 이유를 안내한다. 형식12 HTML 제한에서 제공하는 네이티브 내보내기 추천을 형식13에 사용하지 않는다.

### 화면 단위 작성과 이미지 라이브러리 · 구현 중

제작자는 프로젝트 콘텐츠의 **게임 UI…**에서 크기 조절 가능한 네이티브 디자이너를 연다. 화면 목록·계층·디테일은 AppKit/Win32 컨트롤로 작성하고 WebView나 JSON 직접 편집을 요구하지 않는다. 창을 여는 것만으로 형식을 올리지 않는다. 새 화면·이미지의 첫 저장이나 기준 크기를 처음 적용해 빈 UI 라이브러리를 초기화할 때 프로젝트 13으로 승격한다. 확인용 GPU 미리보기와 실제 게임 UI 실행을 구분하며, 네이티브 형식13 플레이/배포 제한을 창에 표시한다. 캔버스 직접 조작은 아래 계약으로 소스에 연결하며, 실제 GPU/조작 인수와 네이티브 게임 실행 연결은 후속 범위다.

양쪽 OS의 생성 기본값은 같다. 기준 크기는 1280×720, 처음 고른 역할은 title이며 화면 이름은 타이틀/HUD/일시 정지/오버레이다. title·pause만 modal=true다. 루트 이름은 ‘화면 루트’, 일반 위젯 크기는 240×64이고 이름은 텍스트/이미지/버튼/컨테이너다. 공통 visible·enabled=true, anchor·pivot·position은 [0,0], Button만 hitTest=auto다. Text/Button은 24px·흰색·줄바꿈을 쓰고 문구는 ‘텍스트’/‘버튼’이다. Text는 왼쪽, Button은 가운데 정렬·배경 #2875DFFF다. Container는 canvas·gap 8·padding [0,0,0,0]·clip=true·투명 배경, Image는 contain·흰색 tint다. padding의 저장 순서는 **왼쪽·위·오른쪽·아래**다. 모든 boolean은 JSON true/false이며 숫자 1/0으로 보내지 않는다.

신규 명령은 모두 `type,ipc,baseProjectRevision,uiRequestId`를 요구한다. uiRequestId는 고유한 ASCII 식별자이며 기존 수정 번호가 현재 프로젝트와 다르면 원본을 보존하고 거절한다. 허용 필드 밖의 키·중복·null·변형 Unicode도 거절한다.

| 명령 | 추가 필드 | 변경 의미 |
| --- | --- | --- |
| `gameUIInitialize` | `referenceSize` | UI가 없을 때만 명시한 기준 크기의 빈 라이브러리 생성. |
| `gameUIScreenSet` | `screen`, `mode` | `create`는 없는 ID, `replace`는 있는 ID의 화면 한 개를 저장. UI가 없으면 1280×720 라이브러리를 생성. PNG 원문은 요청에 포함하지 않음. |
| `gameUIScreenDelete` | `screenId` | 지정 화면 삭제. 버튼 데이터의 프로젝트 참조는 저장 검증으로 보호하며 화면 열기/닫기 행동과 실제 실행 연결의 사용처는 후속으로 확장. |
| `gameUIReferenceSet` | `referenceSize` | 기존 UI의 모든 루트 size와 기준 크기를 한 번에 변경. 자식 좌표는 비례 변경하지 않음. |
| `gameUIImageImport` | `path`, `name` | 절대 경로의 일반 PNG 파일을 읽고 검증해 호스트가 새 ID를 생성. UI가 없으면 기본 라이브러리 생성. |
| `gameUIImageReplace` | `imageId`, `path` | 이름·ID를 보존해 공용 이미지 교체. 모든 사용 화면이 같은 변경을 사용. |
| `gameUIImageRename` | `imageId`, `name` | 이미지 이름 변경. |
| `gameUIImageDelete` | `imageId` | 사용 중이면 화면·노드 사용처를 알리고 거절. 참조를 암묵적으로 지우지 않음. |
| `gameUIImageGet` | `imageId` | 저장 변경 없이 압축 PNG와 메타데이터 조회. |

성공한 변경은 파일 쓰기 뒤 `state.gameUIReceipt {requestId,type,projectRevision,screenId?,imageId?}`를 같은 상태에 붙인다. 무변경 저장도 같은 수정 번호의 성공 영수증을 반환하며 undo를 추가하지 않는다. 네이티브 창은 요청 ID·명령 종류·영수증 및 state의 수정 번호가 모두 일치할 때만 적용을 확정한다. 정상 state나 통신 송신 성공만으로 초안을 닫지 않는다. 거절 notice에는 해석 가능한 유효 uiRequestId를 붙여 준비 중·플레이 중·입력 형식 오류도 해당 대기 편집기에 전달한다. 전송 envelope 자체가 잘못되면 기존 연결 실패 규칙을 따른다.

이미지 조회 결과는 `{type:gameUIImage,uiRequestId,projectRevision,imageId,name,png,width,height,sha256}`다. sha256은 base64가 아닌 원본 PNG 바이트의 해시다. 같은 ID라도 revision/hash가 바뀌면 후속 GPU 자원을 다시 준비한다. 파일 경로 가져오기는 심볼릭 링크·특수 파일을 거절하고 크기와 열린 파일의 동일성을 검사한다. 원본 파일을 쓰거나 이동하지 않는다. 기존 UI→호스트 3 MiB 요청/16 MiB 대기와 호스트→UI 64 MiB 응답/96 MiB 대기는 유지한다. 화면당 256개 최악의 escaped 문자열·바인딩을 직렬화한 요청이 3 MiB 안에 드는지 검사한다.

`state.gameUIBindingOptions`는 `{game:[{variable,name,type,initial}],levels:{levelId:[...]}}`이며 공개 작성 선언의 boolean/number/string만 제공한다. 프리팹 비공개 변수와 enum/actor는 포함하지 않는다. game은 프로젝트 공용 선언, level은 화면이 명시한 모든 레벨의 키·타입 교집합으로 선택한다. levels가 비어 있으면 level 바인딩을 만들 수 없다. initial은 선언 기본값이며 게임의 현재 상태를 뜻하지 않는다. fallback은 값 누락 때만 사용한다.

계층 추가와 부모 변경은 루트 포함 깊이16을 넘기지 않으며, 부모 변경 때 이동할 하위 트리의 깊이까지 계산한다. 거절된 변경은 기존 초안을 보존한다. 적용 중 이중 제출을 막고, 외부 편집·undo·프로젝트 전환·연결 실패 때 초안을 보존한다. 변경된 원본을 다시 불러오기 전에 미적용 초안을 버릴지 확인한다. 초안 선택·수정마다 새 draftRevision으로 미리 보고 오래된 결과는 게시하지 않는다. 화면을 닫는 것과 저장 성공을 혼동하지 않는다. 여러 화면 AI 변경을 자동으로 여러 commit으로 쪼개는 기능은 이 명령에 포함하지 않는다.

기존1~12 읽기/저장 보존, UI13 roundtrip/깊은복사/레벨편집/undo/redo, 잘못된 참조/변수삭제/형식/이미지거절과 원본보존, Go/JS 동일 fixture parity, 여러 viewport layout/clip/hit 순서와 입력불변을 먼저 검사한다. 이후 실제 작성폼·AI 변경·title/pause/ordered input·backend GPU·내보낸 게임·실기기 검사를 추가한다. 현재32MiB·행동/프로토콜 한도를 암묵적으로 확대하지 않는다. 실제 모델 호출이나 GPU 실행 없이 통과한 검사는 그 범위만 표시한다.

### 네이티브 GPU 미리보기 · 구현 계약

작성 창의 **미리보기**는 같은 프로젝트 수정 번호·초안 수정 번호에서 계산한 projection과 공용 PNG 목록의 불변 사본을 사용한다. 창의 실제 픽셀 크기에 맞춰 전체 화면을 비율 유지로 축소/확대하고 남는 공간 가운데 배치한다. projection의 rect·clip·imageDest는 이미 최종 논리 좌표다. native는 레이아웃/부모 padding을 다시 계산하지 않으며, fontSize에만 projection.scale과 화면 배율을 한 번 적용한다. NDC는 왼쪽 -1/오른쪽 +1, 위 +1/아래 -1이고 PNG 첫 행은 UV v=0이다. 화면·위젯·저장 자료는 이 표시 계산으로 수정하지 않는다.

그리기 순서는 공통 배치의 preorder를 유지한다. Container 배경과 Button 배경을 같은 노드 위치에서 그리고 Button 글자를 바로 이어 그린다. visible=false는 자원을 할당하지 않으며 enabled=false만으로 색이나 투명도를 임의 변경하지 않는다. 이미지의 contain/cover/stretch source/destination과 ancestor clip을 그대로 사용한다. 텍스트는 위쪽 정렬·같은 전체 노드 폭에서 줄바꿈/정렬하며, 실제 보이는 노드 영역과 ancestor clip·viewport의 교집합만 최대1024픽셀 타일로 준비한다. 각 타일의 줄바꿈이나 정렬을 따로 계산하지 않는다. wrap=false도 명시 개행은 유지하며 Unicode와 NUL 뒤 문자를 길이로 전달한다.

기본 글꼴은 양쪽에 포함한 동일 Nanum Gothic 원본이다. OS 폰트 등록이나 사용자 설정을 변경하지 않고 CoreText/DirectWrite가 텍스트를 배치한다. 없는 글리프의 시스템 대체와 OS별 shaping/raster 결과의 픽셀 동일성은 보장하지 않으며 UI-03의 다국어 인수로 남긴다. 글자 표면은 흰색 coverage RGBA=(a,a,a,a)로 정규화하고 작성한 글자색/알파는 GPU에서 곱한다. 색 이모지 등 대체 글꼴의 자체 색이 이 규칙을 우회하지 않는다.

PNG는 고정 버전의 공통 LodePNG 디코더로 변환한다. PNG CRC·청크 순서·애니메이션/뒤붙인 자료 거절과 실제 크기를 다시 확인하고 팔레트·회색조·tRNS·8/16비트를 RGBA8로 변환한다. 16비트 채널은 상위8비트를 사용한다. **현재 미리보기는 PNG의 gAMA/iCCP/sRGB 프로파일에 따른 색 보정을 적용하지 않으며, 채널 값을 sRGB 인코딩 값으로 취급한다.** 원본 PNG 저장 바이트는 바꾸지 않는다. 색 정확도가 필요한 이미지는 sRGB 채널로 변환해 준비한다. 프리멀티플라이 값은 (channel×alpha+127)/255의 정수 몫이다. 모든 backend는 RGBA8 UNORM·premultiplied alpha와 ONE/ONE_MINUS_SRC_ALPHA 합성, linear clamp sampling을 사용한다. 서로 다른 OS 이미지 디코더로 색/알파를 다시 계산하지 않는다.

GPU 텍스처는 각 변2048 이하의2의 거듭제곱 크기로 준비하고 패딩의 마지막 행/열을 연장한다. 실제 패딩 바이트를 포함한 **이미지+텍스트의 active·pending·retiring 합계32MiB**를 지킨다. 노드별 타일·공용 이미지 자원 전체가 검증되기 전에는 일부만 게시하지 않는다. 새 미리보기/크기 변경/초안 변경/연결 상실 때 Preparing 또는 빈 화면으로 전환하고, 이전 제출의 완료를 비차단으로 확인해 자원을 회수한 뒤 새 묶음을 업로드한다. 완료가 확인되지 않는 장치는 새 업로드를 거절하며 초안을 보존하고 오류를 표시한다. 닫기·재열기 때도 이전 창의 retiring 자원을 집계한다. 실제 새 프레임이 완료되기 전 이전 drawable을 최신 결과처럼 보여주지 않는다.

CPU 준비는 프로세스에서 동시에 하나와 최신 대기 하나로 제한하고, 완료 결과를 UI가 소비/폐기할 때까지 자원 소유권을 유지한다. PNG inflate/unfilter·색 변환과 보유한 pixel buffer의 작업 예산은 **128MiB**다. 이는16비트2048픽셀 PNG의 중간 자료까지 포함하기 위한 새 준비 한도이며 GPU32MiB와 다르다. OS 글꼴 캐시·드라이버 내부 복사·프로젝트 JSON을 포함한 앱 전체 메모리 상한을 뜻하지 않는다. 최종 장치 글자 크기는4096픽셀까지이며 초과는 명시 오류다. 표시용 예산 초과는 원본 크기/글자/이미지를 조용히 줄이거나 일부 생략하지 않고 미리보기 실패로 안내한다.

미리보기는 현재 편집기가 실제로 사용하는 backend를 따른다. Metal·OpenGL(macOS), Direct3D11·OpenGL(Windows)에 같은 계획을 전달한다. Windows OpenGL 캔버스는2048 이상 텍스처, clamp-to-edge와 비차단 sync/fence 기능을 확인하며 부족하면 캔버스 오류로 안내한다. 기존3D 세계 OpenGL의 지원 여부를 이 추가 캔버스 조건으로 바꾸지 않는다. 별도 GL 컨텍스트는 현재 컨텍스트를 저장·복원하며 기존 뷰포트의 그리기 진입에서도 자기 컨텍스트를 바인딩한다.

이 계약의 CPU·컴파일 검사는 실제 GPU 표시·글자 선명도·IME·지원 기기 인수를 대신하지 않는다. 직접 이동/크기 조절의 소스 연결은 아래 계약을 따른다. 실제 native 편집 조작과 게임 중 표시·배포 인수는 남아 있다. standalone HTML의 title/new-game 흐름은 별도 실행 계약에 설명한다. 저장/actor lifecycle 기능은 계속 거절한다.

### 캔버스 선택·이동·크기 조절 · 소스 연결

작성 창에서 **미리보기**를 실행한 뒤 실제 첫 GPU 프레임이 준비되면 요소를 클릭·드래그한다. 편집용 선택은 게임 버튼 클릭과 구분한다. 보이는 요소의 rect와 clip을 역 그리기 순서로 검사하므로 hitTest=none인 텍스트·이미지·컨테이너와 enabled=false 요소도 선택한다. 숨김·완전히 잘린 요소는 트리에서 선택한다. 0면적 요소도 실제 모서리가 clip 안에 있으면 크기 핸들로 다시 늘릴 수 있다. 여러 핸들이 겹치면 SE→E→S→NW→N→NE→SW→W 순서로 선택한다. 루트는 선택만 하며 크기는 기존 기준 크기 명령으로 바꾼다.

Canvas 부모의 자식은 본문 드래그로 이동하고 여덟 모서리·변 핸들로 크기를 바꾼다. anchor와 pivot는 유지하며 position'=originalPosition+deltaTopLeft+pivot×deltaSize로 반대편 변을 고정한다. 포인터는 실제 client pixel→가운데 맞춤 viewport→projection scale을 한 번씩 역변환한다. delta는 매번 시작 snapshot에서 계산하며 정수 반올림·격자 맞춤·부모 변경은 하지 않는다. Windows client 좌표에 DPI를 다시 곱하지 않고 Mac points는 backing pixel로 한 번 변환한다.

Row/Column 자식은 본문 드래그로 **같은 부모의 순서**를 바꾸며 위치·앵커·피벗은 0으로 유지한다. 오른쪽·아래·오른쪽 아래 핸들(E/S/SE)은 size만 바꾼다. 삽입 위치는 드래그 대상 중심과 resolved visible=true인 다른 자식 중심을 비교한다. clip 밖의 자식도 자동 배치에 참여하므로 포함하고 숨긴 자식만 제외한다. 다른 노드끼리의 원본 배열 순서를 보존하며, 보이는 자식의 순서가 바뀌지 않으면 전체 배열도 변경하지 않는다. 자동 배치 전체와 텍스트 줄바꿈은 놓은 뒤 같은 JS 배치에서 다시 계산한다.

드래그 거리가 **3논리 픽셀을 넘을 때**(Euclidean 거리, 정확히3은 선택만) 조작을 시작한다. 드래그 중에는 안내선만 표시하고 원본 초안·파일·GPU 본문 자원을 바꾸지 않는다. 놓을 때 시작 화면과 현재 초안이 정확히 같은지 확인하고 완성 후보를 한 번 반영한 뒤 폼·트리를 갱신하고 새 미리보기를 요청한다. 위치±16384·크기0~8192를 벗어나거나 음수 크기가 되면 적용을 거절하며 초안을 보존한다. 다시 유효 범위로 움직이면 복구하지만 마지막 위치가 오류이면 이전 유효 후보를 대신 적용하지 않는다. 같은 위치·순서로 돌아온 조작은 수정 번호나 이력을 늘리지 않는다.

Esc, 포인터 캡처 상실, 창의 초점 상실·닫기, 크기/DPI/backend/프로젝트·화면·초안 세대 변경은 진행 중 조작을 취소한다. 저장 대기·실행 중·외부 수정·연결 상실·속성 모달 중에는 시작하지 않는다. projection 계산 통과만으로 허용하지 않고 해당 화면의 실제 GPU Ready를 사용한다. Mac은 시작 전 inline 폼을 검증하고, 값이 바뀌면 새 미리보기 뒤 다시 시작한다. 반영 후 폼 snapshot도 새 값으로 만들어 다음 폼 적용이 드래그 결과를 덮지 않도록 한다.

**배치 되돌리기**(Windows **캔버스 취소**)와 **다시 실행**은 캔버스 변경의 지역 이력이다. 캔버스에 초점이 있을 때만 Cmd/Ctrl+Z와 Shift 조합도 이 경로를 사용한다. 활성 드래그가 있으면 취소만 하고, 이력이 없어도 상위 프로젝트 되돌리기로 전달하지 않는다. GPU 준비·오류 중에도 현재 초안이 일치하고 편집 가능하면 이력을 사용할 수 있어 렌더링 한도 오류를 복구할 수 있다. 후보 반영 성공 뒤에만 이력 위치를 바꾼다.

지역 이력은 최대32개·직렬화된 before/after 합계8MiB이며 오래된 것부터 회수한다. 다른 폼·계층의 실제 변경, 이미지/기준 크기 변경, 화면 전환·원본 다시 읽기는 이력을 비운다. 선택·미리보기·폼 취소·무변경 적용은 보존한다. 자기 gameUIScreenSet 성공 영수증의 화면 값이 직전 초안과 정확히 같으면 선택 ID와 지역 이력을 유지한다. **저장 뒤 지역 되돌리기도 미적용 초안을 만들며, 파일은 화면 적용(Windows 화면 저장) 전까지 바뀌지 않는다.** 저장된 프로젝트 전체 이력은 기존 프로젝트 메뉴로 되돌린다. 이력 한 개가 한도를 넘거나 직렬화/할당에 실패하면 반영된 초안을 유지하고 지역 이력만 비우며 보관 실패를 안내한다.

공통 C++은 표시된 projection의 선택·좌표 역변환·후보·안내선·지역 이력을 처리하고 트리 배치를 재구현하지 않는다. 플랫폼은 Ready/수정 번호·포인터/초점·폼·저장 경계를 맡는다. AppKit의 투명 native vector 안내선과 Windows의 GPU solid 안내선은 기존 GPU 본문을 CPU 이미지로 대체하지 않는다. 실제 조작·고해상도·IME·GPU·지원 기기 인수는 CPU 검사·컴파일과 별도로 남아 있다. 이 소스 연결만으로 UI-01·02 전체나 게임 UI 실행·배포를 완료하지 않는다.

## 실제 프로세스와 네이티브 화면 연결 · 개발 중

게임 UI 실행의 소스 연결은 저장소 루트에서 진행한다. 네이티브 프로젝트13 플레이·내보내기 제한은 실제 작성·게임·GPU 인수 전까지 유지한다. standalone HTML은 위에서 정한 UI subset만 허용하며, 아래 계약과 CPU/컴파일 통과를 지원 플랫폼에서 완성 게임을 실행한 결과로 표시하지 않는다.

- 엔진/작업 파이프는6이다. 프로젝트13·장면12·실행UI1을 각각 협상하며 구형 파이프5와 혼용하지 않는다. UI 없는 기존 공개 장면1~12의 의미는 보존한다. `Start.ui`는 UI 자료, 실제 PNG 검사에서 얻은 크기/바이트 정보, phase, drawable 크기와 revision, 다른 레벨에서 보존한 공개 primitive와 표시 가능한 stringList game 값을 운반한다. actor 참조와 선택지 문자열·일반 복합 값은 UI carried map에서 제외한다. 행동 표는 `lifecycle.behavior`의 내부 자료3에만 들어간다.
- 세계 프레임과 UI 프레임은 각각512KiB, 둘을 포함하는 출력 패킷은1MiB+4KiB다. UI 처리 확인은8KiB, 입력은2KiB다. 시작은 세계/자원8MiB·UI8MiB와 전체16MiB 한도를 함께 적용한다. UI 프레임 전체를 검사하며 초과한 후보는 표시 이력이나 frame 번호를 소비하지 않는다.
- UI command는 방문별 순번을 가지며 입력/화면 크기 변경과 한 FIFO를 공유한다. 대기64개에서 인접한 held input 또는 인접한 viewport만 최신 것으로 병합한다. 클릭과 그 앞뒤 입력을 건너뛰어 병합하지 않는다. 초과하면 오류로 중지한다. 처리 확인은 다음 프레임과 방문 종료보다 먼저 전달하며 최신 프레임처럼 유실·병합하지 않는다. 오래된 native 방문 입력은 새 엔진의 순번을 소비하지 않는다.
- 데스크톱 통신1에 `game.ui.runtime.v1` 필수 기능을 추가한다. `runtimePrepare.ui`는 `{version:1,images,referenceSize}`이고 성공 응답에는 `uiViewport:{width,height,revision:1}`이 필요하다. 최초 revision1 응답은 별도로 보존하여 같은 준비 요청의 재전송에도 같은 값을 반환한다. 준비 완료 전에 생긴 viewport2 이후 변경은 호스트가 같은 방문의 최신1개를 보관하고, 초기1로 엔진을 시작한 직후 순서대로 전달한다. 오래된 방문은 보관하지 않는다. 이 응답은 세계 메시와 UI 이미지 목록/백엔드 준비를 뜻한다. UI 프레임 업로드나 실제 첫 표시 완료를 뜻하지 않으며, 아직 생성하지 않은 UI 프레임을 기다려 준비 응답을 막지 않는다.
- 크기와 포인터 좌표는 좌상단 기준 drawable 픽셀이다. Mac backing 변환과 Windows client 크기를 적용하며1~16384 범위의 유한한 크기를 사용한다. 화면 크기가 바뀌면 viewport 번호를 증가시킨다. 새 세대 프레임을 받아들인 뒤 이전 세대 표시로 되돌아가지 않는다.
- 세계와 UI는 같은 프레임으로 준비·교체한다. 새 UI 글자 준비 중에는 현재 화면을 유지하고, 수행 중인 같은 방문 작업은 끝낸 뒤 대기 후보만 최신 것으로 교체한다. 실제로 표시한 token에서만 클릭을 만든다. 일반 프레임 갱신은 pointer-down을 취소하지 않으며 방문/자원/viewport/phase 변경은 취소한다. phase를 바꾼 처리 확인 뒤 과거 GPU 완료가 도착해 입력을 다시 켜지 않게 한다.
- 편집 미리보기와 실행 UI는 CPU128MiB·GPU32MiB 공용 예산을 사용한다. CPU 준비 결과를 소비할 때까지 admission을 유지하고, GPU 완료를 확인한 뒤 자원을 반환한다. 이전/새 묶음이 함께 들어가지 않으면 입력/그리기를 막고 기존 표면을 유지한 채 안전하게 퇴역·교체한다. 완료를 확인하지 못한 자원을 먼저 반환하지 않는다.
- Metal은 command 완료와 drawable presented 확인을, D3D11/OpenGL은 같은 제출의 완료 확인 및 Present/swap 결과를 사용한다. 후자는 실제 OS 합성 화면을 관찰했다는 증거가 아니다. 실제 화면·지연·장치 오류는 지원 기기에서 별도로 인수한다.
- 첫 진입은 적용 가능한 title 화면이 있으면 title, 없으면 playing이다. New Game/Restart는 프로젝트 시작 레벨에서 새 논리 세션을 만들고 모든 방문/게임 값을 초기화한 playing으로 시작한다. ReturnToTitle은 시작 레벨의 title로 새 세션을 만들며 해당 화면이 없으면 명시적 전환 오류로 중지한다. title 버튼이 포탈을 요청하면 목적지에서 playing, paused 중 포탈은 paused를 유지한다. 창 비활성의 input.paused는 manual Resume·재시작과 별도로 유지한다. UI 행동 실패는 오류 안내·중지·새 세션으로 복구한다.
- UI를 사용하는 실행에서 기존 고정 점수 HUD/조작 안내는 숨기고 제작한 UI를 합성한다. 연결·오류 안내는 native 영역에 유지한다. 후속 작성 단계에서 Windows 하단의 보조 점수/시간/상태 문구도 Mac과 같이 실제 세계/UI 표시 완료 콜백에 맞추는 소스를 연결했다. 같은 프레임의 반복 알림과 오래된 방문/자원 응답을 거절하며, UI 없는 기존 표시 경로와 오류/연결 안내는 유지한다. 소스/CPU 검사와 실제 창·GPU 인수를 구분한다. 버튼 폼·AI의 현재 소스 구현은 아래 작성 단계에서 추적하고 배포 템플릿·실기기 인수는 남긴다.



## 버튼 동작 작성과 AI 변경 · 구현 중

이번 단계는 기존 UI2 데이터·공통 실행·파이프6 위에 제작자의 작성 경로를 연결한다. 네이티브 Button 디테일과 자연어 변경을 구현하고 검증 중이며, 네이티브 프로젝트13 플레이/내보내기 제한은 유지한다. standalone HTML의 Game UI 지원 범위와 남은 HTML gate는 위에 따로 기록한다. UI3 stringList의 네이티브 작성 경로와 CPU projection 계약은 [GAME-03 퀘스트 일지 안내](GAME-03-QUEST-JOURNAL.ko.md)에 기록한다. 아래 계약만으로 실제 창·GPU·배포 게임의 인수를 완료한 것으로 보지 않는다.

### 네이티브 버튼 작성

- Button 디테일에서 **무동작 / 게임 흐름 / 행동 목록 / 화면 이동 / 조건 분기**를 고른다. 게임 흐름은 새 게임·일시 정지·재개·재시작·타이틀 복귀의 다섯 동작이다. 행동 목록은 기존 변수·수식·함수·신호·분기·대기·프리팹 생성 등 구조화된 네이티브 폼을 재사용한다. 화면 이동은 UI4, boolean 조건 분기는 UI5 승격을 제작자에게 확인한다. JSON 입력을 요구하지 않는다.
- 무동작은 `onClick` 생략이다. 새 자료의 UI1 기본값을 보존하며 열기·취소·다른 속성 편집으로 버전을 올리지 않는다. 버튼 동작 추가를 적용할 때 UI2 사용 의도를 초안에 보관하고 저장과 미리보기에 `uiVersion:2`를 보낸다. 이미 저장한 UI2는 동작을 지워도 자동으로 내리지 않는다.
- 직접 행동은 최상위 1~16개다. 기존 중첩 블록 32개·깊이8·총 행동128개 한도와 기존 일반 행동 편집기의 기본값은 유지한다. UI에는 암묵적인 이벤트 값·함수 인자·지역값·반환 동작이 없다. 별도 UI 문맥으로 이 선택지를 제한하며 가짜 함수나 시작 이벤트로 대신하지 않는다.
- 브라우저 Game UI 작성기는 화면마다 적용 레벨을 고를 수 있다. 선택을 비우면 모든 레벨이다. 화면에 적용되는 모든 레벨에 같은 공개 game 변수 ID·타입이 선언된 경우 `set`, `add`, `toggle` 행동을 순서 있는 목록에 작성한다. 선택한 적용 레벨마다 같은 이름·타입의 공개 신호가 선언된 경우에는 boolean·number·string literal을 담은 `emit`도 추가할 수 있다. 프로젝트 공용 함수는 모든 적용 레벨에서 사용할 수 있으며, boolean·number·string literal, 같은 타입의 game 변수 참조, 명시된 화면 levels의 모든 레벨에 같은 ID·타입으로 선언된 공개 level 변수 참조 또는 boolean·number·string 수식 인자를 받아 void/primitive 반환값을 지원한다. array/map/record 함수 인자는 descriptor에 맞는 직접 literal, 같은 descriptor의 game·명시 level 변수, 또는 array/map의 `get` 결과 중 반환 descriptor가 인자와 정확히 같은 복합값을 지원한다. 복합 `get`은 중첩해서 사용할 수 있고 각 배열 인덱스·맵 키는 직접 literal 또는 화면에서 사용할 수 있는 number·string 변수로 고른다. 배열 인덱스는 실행 시 범위 안의 정수, 맵 키는 실행 값에 존재해야 한다. 배열·맵에서 boolean/number/string/actor를 반환하는 `get`과 다른 복합 연산은 이 인자 입력에 사용할 수 없다. 복합 `get` 경로는 읽기 전용이며 `append`/`sort`/`removeAt`/`put`/`delete` 같은 collection 변경 연산은 직접·중첩 경로 모두 거절한다. 복합 literal은 중첩 배열·맵·record 필드를 편집해 만들고 저장 때 descriptor로 다시 검증한다. 변수 참조가 없어도 함수 호출을 작성할 수 있다. 화면의 levels가 비면 모든 레벨 적용으로 취급하므로 level 변수와 액터 속성 참조는 인자와 수식에서 사용할 수 없다. 함수 반환값은 같은 타입 game 변수에 저장하거나 버릴 수 있다. 수식은 기본 scalar literal·변수·액터 속성 읽기·연산으로 구성하며 `add`/`subtract`/`multiply`/`divide`/`modulo`/`min`/`max`/`negate`/`abs`/`clamp`, `not`/`and`/`or`, `eq`/`ne`/`lt`/`lte`/`gt`/`gte`, `concat`을 지원한다. event, level-function 및 지원하지 않는 기존 수식은 보존하고 직접 편집하지 않는다. UI 액션에 암묵 event 문맥이 없으므로 event 값은 이 함수 호출 흐름에 포함되지 않는다. 범위를 바꿔 속성 대상이 무효가 된 기존 호출은 보존·잠금하고 유효 범위로 돌아오면 다시 편집한다. `set`은 boolean·number·string, `add`는 number, `toggle`은 boolean이다. 저장 전 기존 프로젝트 행동 검증을 다시 실행하고 standalone HTML 플레이어에서 목록 순서·신호 규칙·함수 반환값, 액터 속성 및 descriptor 일치 복합 `get` 인자를 확인한다. 제작 미리보기는 행동을 실행하지 않는다. native 행동 폼과 AI 경로는 실제 앱 인수가 남아 있다.
- 동작 시트는 적용 시 화면/노드·원본·프로젝트 수정 번호를 다시 확인한다. 외부 편집, 화면 선택 변경, 삭제, 취소, 저장 실패, 연결 종료로 오래된 시트가 새 초안을 덮지 않는다. 실제 동작 변경은 다른 속성 편집과 같은 초안·지역 이력 정책을 사용하며 저장한 변경은 기존 프로젝트 되돌리기로 복구한다. 영수증은 저장된 화면과 UI 버전을 함께 대조한다.

### 적용 레벨의 공개 행동 문맥

호스트의 `state.gameUIActionContext`는 같은 상태의 `projectRevision`과 함께 전달한다. 형식은 `version:1`, `actionVersion:7`, `projectRevision`, `catalog`, `projectFunctions`, `prefabs`, `levels`다. 프로젝트/장면의 실제 저장 버전은 이 조회로 변경하지 않는다.

- 공용/레벨 함수는 ID·이름·인자·반환 타입의 공개 서명만 제공한다. 기존 폼과의 구조 호환을 위해 `locals:[]`, `actions:[]`를 포함하지만 실행 본문을 전달하지 않는다.
- 프리팹은 `id`, `name`, 공개 `inputs`, `objectCount`만 제공한다. 내부 객체·규칙·컴파일 프로그램은 노출하지 않는다. 프리팹 객체 수 검사는 UI 문맥에서 이 공개 개수를 사용한다.
- 각 레벨은 `id`, `name`, `scene.objects`, `logic.{version:7,variables,signals,functions}`, 공개 도착 관문 `gates`를 제공한다. 객체는 제작 원본의 ID·이름·변환·부모·컴포넌트·물리 등 검사에 필요한 정보를 유지하며 인라인 모델 형상은 제외한다. 전개한 프리팹의 비공개 ID는 넣지 않는다.
- 행동 문맥은 실제 선언을 레벨별로 유지한다. 표시용 `gameUIBindingOptions`의 게임 변수 합집합을 실행 슬롯으로 사용하지 않는다. actor 변수와 선택값 목록도 보존하며 모든 메타데이터의 가변 하위 값은 원본과 별도로 소유한다.
- 화면의 적용 레벨이 비면 모든 레벨이다. 이때 각 레벨에 실제 선언된 공용 게임 변수와 프로젝트 공용 함수 등을 사용할 수 있고 직접 레벨 변수·액터·신호·레벨 함수·포탈 참조는 허용하지 않는다. 명시한 레벨이 여러 개면 모든 적용 레벨에서 참조가 유효해야 한다.
- 선택지의 교집합을 구할 때 표시 이름·초깃값·함수 본문 차이로 같은 공개 ID를 숨기지 않는다. 변수 타입/선택값, 함수 인자 ID/타입/반환값의 계약과 대상의 기능 요구를 확인한다. 최종 행동은 각 적용 레벨의 원래 문맥에서 검사한다. 도착 레벨은 모든 적용 출발 레벨과 달라야 하고 도착 관문은 실제 공개 관문이어야 한다.
- 적용 레벨 변경은 기존 행동을 자동으로 다시 작성하지 않는다. 사라진 참조를 수정할 수 있게 보존하고 미리보기·저장에서 호스트의 전체 프로젝트 검증을 최종 기준으로 사용한다.

### 자연어 UI 변경의 원자성

OpenAI·Ollama의 AI 변경안은 선택적 `gameUIEdits`를 사용한다. 내장 local 명령 실행기는 기존 장면 편집을 유지하고 새 UI 제작은 제공하지 않는다. 생략/null은 기존 UI 유지다. 객체는 `uiVersion:null|2|3|4|5|6`와 `operations`를 갖고, 화면/요소 작성과 버튼 동작을 명시한 작업으로 적용한다. UI2~6 승격은 새 기능에 맞는 실제 화면 변경과 함께 명시하며, 빈 작업 목록으로 기존 UI1을 승격하지 않는다. stringList는 UI3, 화면 이동은 UI4, boolean 조건 분기는 UI5 승격이 필요하다. AI로 번역 문구를 작성하는 작업은 후속이다.

AI의 버튼 project-function 호출 지침은 project 13에서 `array`/`map`/`record` 매개변수에 같은 descriptor의 game/level 변수 또는 descriptor가 일치하는 array/map `get` 결과를 생성하도록 안내한다. OpenAI strict response schema는 UI project-scope `call` 인자에만 재귀 `get`을 허용하며, 버튼 `if`의 `then`/`else` 안에서도 UI 전용 action schema를 재귀 사용한다. 일반 `action7`과 level-call schema는 변경하지 않는다. 중첩 `get`의 중간 결과도 descriptor가 명시된 array/map이어야 하고 최종 composite descriptor는 매개변수와 정확히 같아야 한다. 직접 composite literal은 동적 map/record descriptor를 표현하는 strict schema 경로에 없어 AI가 생성하지 않는다. Browser Studio의 직접 composite literal 작성은 별도 지원이다. scalar `get`, 다른 collection 연산, level function, button의 event·parameter/local 문맥은 지원된다고 제안하지 않으며 descriptor·범위·타입은 서버 검증기가 확인한다. API 회귀는 OpenAI와 Ollama request prompt/context, project-call 전용 schema, 저장·재열기·undo/redo를 모의 structured response로 검사하며 실제 provider 응답 품질은 별도 인수다.

작업은 라이브러리 초기화·기준 크기, 화면 생성/교체/삭제, 요소 생성/교체/삭제, 버튼 동작 설정/해제를 다룬다. UI 변경안은 최대128작업·JSON UTF-8 1MiB이며 기존 프로젝트/UI 한도를 추가로 적용한다. 이미지 파일 경로·원본 PNG/base64나 자격 증명을 생성하지 않고 이미 등록된 공용 이미지 ID를 참조한다. 전체 요소 교체는 보존할 바인딩과 버튼 동작을 포함해야 하므로 버튼만 바꾸는 요청은 전용 작업을 우선 사용한다. 화면 전체 작업은 그 화면의 요소 작업보다 먼저, 요소 전체 작업은 같은 버튼의 동작 작업보다 먼저 지정한다. 뒤의 전체 교체/삭제가 앞선 세부 변경을 조용히 없애는 순서는 거절한다. 요소 삭제는 루트나 자식이 남은 부모를 거절하므로 자식을 먼저 삭제/이동하거나 화면 전체 삭제를 사용한다.

장면·변수·프로젝트 함수·UI 변경을 같은 후보에 먼저 모은 뒤 전체 프로젝트를 검증하고 한 번 저장한다. 같은 요청에서 만든 함수/변수를 버튼이 참조할 수 있어야 한다. 중간 작업 실패, 잘못된 참조, 충돌/오래된 응답, 저장 실패는 일부만 적용하지 않는다. 승인된 변경 묶음은 한 번에 되돌리며 현재 제공자/키 설정과 기존 AI 변경안의 호환성을 유지한다. 실제 제공자 응답의 품질·속도·비용 검증은 모의 응답/CPU 검사와 별도다.

## 배포 준비와 인수 경계 · 구현 중

템플릿 계약3은 `projectVersion:13`, `sceneVersion:12`, `compiledBehaviorVersion:3`, `runtimeUIVersion:1`과 기존 메시·desktop·engine 통신 버전 및 세 대상의 정확한 SHA-256을 함께 검사한다. 실제 Go 소비자의 상수를 빌드·검증 도구가 읽으며, UI 작성 형식2를 별도 복제된 숫자로 선언하지 않는다. 이는 파서/실행 자료의 호환성 계약이다. 네이티브 프로젝트13 제품 플레이·내보내기 gate나 실제 GPU 검증 완료를 의미하지 않는다. 새 기본 검사는 계약3과 일치해야 한다. 보존된 계약2는 `--contract-version 2 --project-version 12 --engine-version 5`처럼 과거 스키마·버전을 명시한 경우에만 당시 파일의 일관성으로 검사하며 최신 소비자의 지원 성공으로 표시하지 않는다.

네이티브 플레이어는 실제 패키지 데이터 읽기·프로젝트 검증 직후 기존 형식13 gate를 검사한다. `--player-pipe`·일반 창·화면 검사 모드 모두 임시 디렉터리·엔진·화면 구동부를 준비하기 전에 같은 설명으로 거절한다. standalone HTML은 앞에 적은 subset만 지원한다. 손상 데이터의 읽기/해석 오류는 기존 순서를 유지하고 구형 지원 프로젝트의 초기화는 유지한다. 공개 우회 플래그를 추가하지 않는다.

패키지의 자동 CPU 검사는 새 사본에서 만든 실제 편집기·템플릿과 `--desktop-pipe`/`--player-pipe`를 사용한다. UI 통신 기능을 협상하고, CPU 검사 도구는 UI 자원이 있는 준비 확인에만 명시한 가상 물리 크기와 최초 번호1을 포함하며, UI 없는 준비 확인에는 UI 크기를 보내지 않는다. 이 응답은 GPU 자원 준비·화면 표시의 증거가 아니다. 네이티브 제품 진입이 UI1·UI2·UI 생략 자료를 거절하고 기존 출력 파일을 보존하는 검사와, 내부 UI 실행/실제 자식 프로세스의 CPU 검사를 구별한다. private fixture를 공개 내보내기에 성공한 UI 게임으로 표시하지 않는다. 패키징 입력에는 Go UI 검사가 직접 읽는 프로젝트 fixture도 포함한다.

네이티브 화면 검사의 UI 경로는 실제 paint plan에서 뒤에 가리지 않은 완전 불투명 solid 내부 픽셀을 골라 읽고, 동일 세계/UI 프레임의 GPU 읽기 결과와 실제 표시 완료가 모두 맞을 때만 완료하도록 연결한다. 일반 실행에 검사 readback을 추가하지 않는다. 안전한 픽셀 표적이 없거나 화면/자원 세대가 달라지면 성공으로 처리하지 않는다. 이는 solid 합성과 프레임 일치의 검사이며 텍스트·이미지의 시각적 정확성, 모든 GPU/지원 기기의 인수는 별도다. 실제 실행 전에는 소스·CPU/컴파일 검증 범위로만 기록한다.

## Standalone HTML Game UI 접근성

Standalone HTML 플레이어의 Game UI는 DOM 요소로 표시한다. 활성 Button은 DOM 순서대로 Tab/Shift+Tab으로 이동하고 Enter/Space로 실행할 수 있다. 버튼의 접근 가능한 이름은 현재 언어로 해석된 표시 문구를 사용하고, 동적 Text는 내부 노드 이름으로 덮지 않고 실제 표시 문자열을 DOM 텍스트로 유지한다. 화면을 막는 title/pause/dialogue 화면은 `dialog`와 `aria-modal`로 노출하며 첫 활성 버튼에 포커스를 둔다. 모달에는 기존 게임 설정 대화상자를 여는 버튼을 포함하고, 저장 슬롯 기능이 활성화된 게임에서는 기존 저장 대화상자를 여는 버튼도 포함한다. 보조 버튼은 플레이어의 고정 상단 컨트롤과 겹치지 않게 배치한다. 포커스한 버튼이 다른 화면 전환으로 사라지면 새 화면의 첫 활성 버튼으로 옮기며 modal 안에서는 Tab/Shift+Tab이 첫째/마지막 활성 버튼을 순환한다. 별도 native 설정·저장 대화상자가 열려 있는 동안에는 그 대화상자가 포커스를 소유하며, 미리보기나 새 화면 렌더가 포커스를 빼앗지 않는다. Browser Studio native 편집 대화상자 안의 Game UI 미리보기는 `region`으로 노출해 바깥 편집 대화상자가 modal semantics와 포커스를 소유한다. native 대화상자가 닫히면 Game UI modal 흐름을 재개한다. 모달 이름과 보조 설정·저장 버튼은 한국어 로케일에서는 한국어로, 그 밖의 로케일에서는 영어로 표시한다. Button 이름은 제작자가 의미 있는 문구를 작성해야 하며, Image의 대체 문구는 노드 이름을 사용한다.

이 지원은 standalone HTML의 DOM Game UI와 주요 버튼 흐름에 한정된다. 장식 이미지의 시각적 의미, 비모달 텍스트의 자동 실시간 공지, 글자 확대, 고대비 팔레트, 게임 오디오 자막, 패드 전용 UI 탐색과 네이티브 편집기/플레이어 접근성은 이 구현으로 보장하지 않는다. Chromium 회귀는 localized title/modal 접근 가능한 이름, 설정 열기와 포인터·키보드 복귀, 저장 슬롯 열기와 키보드 복귀, Tab containment, keyboard start와 HUD action 실행을 확인하며, DOM 단위 회귀는 modal 화면 전환과 native dialog 포커스 소유를 확인한다. 실제 화면 읽기 소프트웨어 및 운영체제별 접근성 트리 인수는 별도다.

## Browser Studio Game UI 미리보기 접근성

Browser Studio의 게임 화면 편집 미리보기에서는 장면 요소를 DOM 순서대로 Tab/Shift+Tab으로 탐색하고 Enter/Space 또는 포인터로 편집 대상을 선택할 수 있다. 선택 상태는 요소 목록과 속성 편집기에 동기화하며 미리보기의 `aria-pressed`/`aria-current`와 고대비 윤곽으로 알린다. 비활성 게임 버튼도 편집 대상으로 탐색할 수 있다. 미리보기 버튼은 작성한 게임 동작을 실행하지 않는다. 바깥 Browser Studio 대화상자가 포커스를 소유하며, 이 선택 도구는 저장 데이터·standalone HTML 출력에 추가되지 않는다. Chromium 회귀는 키보드 순회·선택·속성 영역 이동, 컨테이너/텍스트/버튼의 접근 가능한 이름, 요소 목록과 미리보기 선택 동기화 및 버튼 동작 비실행을 확인한다. 실제 VoiceOver/NVDA/Windows Narrator와 native 편집기 접근성 트리는 별도 인수다.
