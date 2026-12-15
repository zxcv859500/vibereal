# 네이티브 편집기의 프로세스 통신

형식 5·컴포넌트·행동 부분은 1.7에서 도입한 계약이다. **1.8은 UI 연결 협상·한도와 엔진/작업 v2를 포함한다.** 최종 배포물 및 대상별 실행 검증은 [검증 기록](VERIFICATION.ko.md)에 구분한다. 이전 버전의 UI·호스트·플레이어를 섞어 사용하지 않는다.

**1.9**는 프로젝트 6·행동 2·카탈로그 2를 사용한다. UI/엔진 프로토콜 번호는 1/2를 유지하지만 필수 기능은 scene.v6/behavior.v2이고 엔진 ready와 템플릿의 projectVersion은 6이다. 1.8의 프로젝트 5 계약과 구분하며 같은 버전의 UI·호스트·템플릿을 사용한다.

**1.10**은 프로젝트 7·행동 3·카탈로그 3이다. 필수 기능은 scene.v7/behavior.v3, 엔진 ready와 새 템플릿의 projectVersion은 7이며 UI/엔진 프로토콜 1/2·메시 2·템플릿 계약 2는 유지한다. 이전 1.9의 계약과 구분하고 helper·호스트·템플릿 동기화와 실행 검증은 [로드맵](ROADMAP.ko.md)에서 확인한다.

**1.11**은 프로젝트 8·행동 4·카탈로그 4와 별도의 프로젝트 공용 함수 문맥을 추가한다. UI 통신은 1, 엔진/작업 통신은 3이며 필수 기능은 scene.v8/behavior.v4다. 메시 2·템플릿 계약 2·expressions 2는 유지한다.

**1.12.0 build 13**은 프로젝트 9·행동 5·카탈로그 5·expressions 3으로 실행 중 속성 조회와 actor 인자의 필요 기능 조건을 추가한다. 필수 기능은 scene.v9/behavior.v5이며 UI 1·엔진/작업 3·메시 2·템플릿 계약 2는 유지한다. 이는 1.12 당시 계약이며 이전 행동 형식의 의미는 보존한다. helper·호스트·세 게임 템플릿은 같은 계약을 사용한다. 대상별 실행 근거와 미확인 환경은 [로드맵](ROADMAP.ko.md)·[배포 검증](VERIFICATION.ko.md)에서 구분한다.

**공개 1.13.0 build 14**는 프로젝트 10·행동 6·카탈로그 6·expressions 4로 대기·이름 작업 시작/취소·로컬 위치/회전 보간을 추가한다. 개발 소스는 프로젝트 13·장면 13·엔진/작업 13과 메시 형식 3을 사용하며, 메시 형식 3은 리소스별 32비트 인덱스 배열을 선택적으로 전송한다. 엔진 ready의 `meshVersion`도 3이다. UI 통신은 1이며 `mesh.indexed.v1`을 포함한 기능 목록은 [네이티브 전송 계약](DESKTOP-TRANSPORT.ko.md)에 적었다. 이 개발 계약을 공개 플레이어 템플릿이 지원한다고 간주하지 않는다. 세 대상 플레이어의 재생성·해시 갱신과 실제 macOS/Windows 인수는 별도 남아 있다. 아래 ready 예시는 개발 소스 계약을 따른다. [시간 동작 계약](TIMELINE-CONTRACT.ko.md) · [공식 게시 기록](../build/qa-timeline-release-publication-report.json)

## 프로세스와 파이프

| 실행 단위 | 소유하는 상태 | 받거나 보내는 데이터 |
| --- | --- | --- |
| 네이티브 UI | AppKit·Win32 창, 편집 위젯, 카메라, GPU 버퍼 | 편집 의도와 키 입력을 보내고 장면, 메시, 플레이 상태를 받는다. |
| Go 호스트 | 프로젝트 레벨·공용 에셋·시작 레벨, 실행 취소 기록, 프로젝트 저장, 기기 설정, 작업·플레이 프로세스 수명 | 장면을 검증하고 결과를 해당 창과 세션에 전달한다. |
| 플레이 엔진 `--engine-child` | 해당 플레이의 시계, 게임 규칙, Cannon 강체와 충돌 상태 | 원본 장면과 누적 입력을 받고 약 30Hz로 전체 플레이 스냅샷을 보낸다. |
| 제작 작업 `--engine-job` | 한 요청의 템플릿·편집·OBJ·메시 계산 | 요청 하나를 읽고 결과 또는 오류 하나를 쓴 뒤 종료한다. |

호스트가 시작한 자식 프로세스는 연결된 표준 입력과 표준 출력을 물려받는다. 이 구조에서는 부모가 자식의 수명과 데이터의 수신자를 알고 있으므로 서버 주소, 포트 검색이나 브라우저 세션 설정이 필요 없다. UI와 엔진 사이에 있는 호스트가 원본 장면을 보관하므로 엔진을 종료해도 파일 저장과 재시작을 처리할 수 있다.

각 파이프의 텍스트 인코딩은 UTF-8이다. 계속 열린 파이프에서는 JSON 객체 하나와 줄바꿈 하나가 메시지 한 건이다. JSON 내부 문자열의 줄바꿈은 이스케이프한다. 중괄호·따옴표가 있는 모델 이름이나 한국어 장면 이름을 그대로 보존한다. 로컬 작업은 JSON 요청 한 건을 표준 입력 끝까지 읽고 JSON 응답 한 줄을 쓴다.

## UI와 호스트

UI는 먼저 hello/welcome으로 버전·역할·필수 기능을 확인한다. 이후 모든 메시지에 연결과 방향별 순서를 나타내는 `ipc`를 붙인다. 한도·생존 확인·오류·종료 정책은 [네이티브 UI 통신 계약](DESKTOP-TRANSPORT.ko.md)을 따른다. 아래는 협상이 끝난 뒤의 창 초기화, 선택한 오브젝트 편집, 플레이 요청이다. 실제 UI는 편집 결과를 받은 다음 플레이를 요청한다.

```jsonl
{"type":"ready","ipc":{"session":"EXAMPLE0123456789012345678","seq":1}}
{"type":"plan","selection":"rock-1","prompt":"선택한 바위를 높이 5에서 떨어뜨려 줘","ipc":{"session":"EXAMPLE0123456789012345678","seq":2}}
{"type":"play","ipc":{"session":"EXAMPLE0123456789012345678","seq":3}}
```

- `state`는 기준 `scene`, 공개용 `settings`, `backend`, `canUndo`, `canRedo`, `playing`, `message`를 포함한다. `playing`은 메시 준비를 기다리며 플레이를 요청한 상태에서도 참이다. 저장된 API 키의 유무는 `settings.hasKey`로 전달한다.
- `mesh`의 `parts`에 `{id,vertices}` 목록을 넣는다. 빈 ID는 배경과 지형이다. 나머지 ID는 장면의 오브젝트와 일치한다. `vertices`는 삼각형 목록을 little-endian Float32의 `x,y,z,r,g,b` 순서로 저장한 Base64 문자열이다. 정점당 24바이트, 삼각형당 72바이트다. 1.6의 메시 계약 2에서는 정점에 액터의 배율을 곱하지 않는다. UI는 전체 합성 행렬로 변환한 뒤 GPU에서 그린다. 이전 UI와 혼용하지 않는다. 장면 변경과 GPU 재초기화 때 버퍼를 갱신한다.
- `state.transforms`는 제작 데이터와 별개인 `{id,p,q,matrix}` 배열이다. `matrix`는 column-major 16개 숫자이며 부모를 포함한 전체 월드 변환이다. `state.scene`과 저장 파일에는 계산한 행렬을 넣지 않는다.
- `state.componentCatalog`는 1.13에서 `version:6`, `components`, `events`, `actions`, `variableTypes`, `variableScopes`, `operators`, `limits`, `expressions`, `parameterTypes`, `returnTypes`를 제공한다. 컴포넌트·이벤트·행동 항목은 `{id,label,fields}`이며 fields는 없을 때도 빈 배열이다. 필드는 `{key,label,type,default?,options?,min?,max?,maxLength?,optional?,expression?}`이고 선택 항목은 `{value,label}`이다. 수식을 지원하는 대상·값에는 `expression:true`를 표시한다. `expressions`는 별도 메타데이터 버전 4, `maxDepth:8`, `maxNodes:64`, 타입 서명이 있는 `operators`와 이벤트 문맥을 나타내는 `eventFields`, 노드 종류 `nodes`를 담는다. `properties`의 58개 항목은 `{id,label,type,unit,requires,description}`, `actorRequirements`는 `{id,label,description}`이다. 속성의 requires는 필요한 기능 이름 하나 또는 빈 문자열이고 함수 인자의 requires 배열과 다르다. `limits.signals`는 32, functions 32, projectFunctions 32, projectFunctionsBytes 524288, parameters/locals/blockDepth/callDepth 각각 8, actionNodes 128, retainedTasks/tweens 각각 128, waitMaxSeconds 600이다. 새 행동은 wait/startTask/cancelTask/tweenMove/tweenRotate이며 actorRequirements에 tween이 여섯 번째 조건으로 추가된다. tween은 다른 기능을 보장하지 않으며 has.tween 조회 속성은 추가하지 않는다. return은 `functionOnly:true`다. 1.12는 카탈로그 5/expressions 3, 1.11은 카탈로그 4/expressions 2이며 1.11에는 속성 메타데이터가 없다. 폼과 AI가 같은 메타데이터를 사용하며 최종 검증은 호스트가 한다.
- `frame`은 활성 플레이 엔진의 패킷이다. 새 프레임에는 모든 오브젝트의 위치·회전·전체 `matrix`와 숨김 ID 전체가 들어간다. 행렬에는 비균일 크기와 기울어짐도 보존된다. 중간에 프레임을 건너뛰어도 다시 보이는 물체나 수집한 수정을 복원할 수 있다. UI·호스트 모두 소비가 늦은 프레임을 최신 것으로 합친다.
- `notice`는 파일 저장, 연결 확인 또는 편집 오류를 표시한다. 파일 대화상자를 마치면 UI가 `{"type":"save","path":"…"}`를 보낸다. 원본 장면은 호스트가 갖고 있어 이 요청을 처리하는 데 플레이 엔진의 응답이 필요하지 않다.
- UI 패킷 한 줄이 잘못된 JSON이거나 게임 규칙의 `goal`이나 제한 시간 `seconds` 같은 정수 필드에 소수가 들어오면 호스트가 `notice`를 반환한다. 행동의 wait/tween `seconds`는 별도의 숫자·수식 필드이므로 0~600 범위의 소수도 허용한다. 창은 현재 장면으로 다음 편집 또는 저장 요청을 계속 보낼 수 있다. `help`·`licenses` 요청에는 `title`과 `text`가 담긴 `document`로 응답한다.

UI와 호스트는 같은 제품 배포물에 들어가며 실행 시에도 계약을 확인한다. 아래에서 소개하는 명령은 읽기 쉽게 `ipc`를 생략한 동작 본문이다. 실제 파이프 전송에서는 생략할 수 없다. 플레이 엔진의 최상위 `seq`와 UI 연결의 `ipc.seq`는 독립적이다.

콘텐츠 드로어는 `assetImport`에 OBJ·glTF·GLB 파일 `path`를 보낸다. OBJ 해석은 제작 자식 프로세스에서 실행하며 glTF/GLB는 호스트에서 파일·버퍼 크기를 제한해 파싱한다. 결과는 `state.scene.assets`의 `{id,name,model}`에 들어간다. `assetPlace`, `assetRename`, `assetDelete`는 선택한 `assetId`를 보내고 이름 변경 때만 새 `name`을 추가한다. 배치한 액터의 `assetId`가 모델을 참조하며, 라이브러리에서 삭제하면 호스트가 각 인스턴스에 기존 메시를 복사해 외형을 보존한다. `resetModel`은 `selection`으로 지정한 액터의 모델만 기본 외형으로 되돌린다. 기존 프로젝트의 액터별 `model`도 그대로 읽는다. `assetReimport`는 `assetId`와 새 정적 모델 파일 `path`를 전달한다. 호스트는 새 메시의 검증이 끝난 뒤 에셋의 모델만 교체하고, 연결된 액터의 렌더 메시와 명시적 강체의 충돌 영역을 다시 계산한다. 공용 에셋을 담은 단일 장면 파일은 최소 버전 2이며, 새 트랜스폼을 사용하는 장면은 버전 4를 유지한다.

macOS·Windows의 `assetImport`와 `assetReimport`는 OBJ·glTF·GLB 정적 메시를 공용 에셋으로 저장하고 기존 에셋 ID와 모든 사용처를 보존한다. 형식 18의 최상위 `assetSources` 맵은 OBJ 파일의 원본 UTF-8만 에셋 ID로 연결한다. 형식 19 메시에는 선택적 법선·UV 배열이 저장된다. 이름 변경은 OBJ 원본 연결을 유지하며, 삭제 또는 OBJ가 아닌 파일로 재가져오기는 기존 OBJ 원본을 정리한다. 액터 단독 `obj` 교체는 공용 라이브러리에 들어가지 않는다. 휴대용 `.vibereal`은 OBJ 원본을 `sources/<asset-id>.obj`와 SHA-256 manifest entry로 분리한다. 형식 지원·크기 제한·게임 배포 제외는 [프로젝트 에셋 계약](PROJECT-ASSET-CONTRACT.ko.md)을 따른다.
네이티브 프로젝트 에셋 드로어는 `state.assetSourceIds`에 원본을 가진 ID만 표시하며 원본 본문은 상태 전체에 방송하지 않는다. `assetSourceGet`은 `assetId`와 `baseProjectRevision`을 받고, 해당 편집기 창에 `assetSourceEditor`(이름·원본·revision 포함)로 응답한다. `assetSourceEdit`은 수정된 원본을 보내며 처리 완료 후 `assetSourceSaved`가 오면 편집기를 닫는다. 파싱·저장 실패의 일반 notice는 창 초안을 유지한 채 재시도를 허용한다. UI→호스트 JSON 요청 크기는 인덱스 메시의 정점·32비트 인덱스 스트림을 함께 수용하도록 네이티브 편집기·Go 호스트가 함께 24 MiB로 제한한다. 엔진 작업의 별도 `jobRequest` 한도는 14 MiB다.

설정 저장에는 `type:"settings"`, 저장된 연결 확인에는 `type:"testSettings"`를 사용한다. 내장 모드의 `provider` 값은 `local`이다. OpenAI 방식은 `https://api.openai.com/v1`을 사용하고, Ollama의 기본 주소는 `http://127.0.0.1:11434`다. Ollama 주소에는 이 기기의 localhost 또는 루프백 IP를 지정한다. 빈 키 입력은 기존 키를 유지하고, 삭제 요청은 `clearKey`로 구분한다. [설정 검증과 자격 증명 보관](../internal/studio/settings.go)

## 프로젝트와 레벨 전환

버전 3 프로젝트는 `{version,name,startLevelId,activeLevelId,assets,levels}`이며 각 레벨은 `{id,scene}`이다. 라이브러리는 맨 위에 한 번만 저장한다. 파일의 `activeLevelId`는 마지막 편집 레벨이다. UI의 `state`에는 `projectName`, 레벨 이름과 관문 목록을 담은 `levels`, 현재 화면의 `activeLevelId`, 편집 복귀 지점인 `editLevelId`, `startLevelId`, 전체 배치 수 `assetUsage`가 들어간다. `state.scene`은 그 화면의 레벨에 공용 라이브러리를 합친 뷰다.

`levelCreate`에는 새 `name`과 `template`, `levelSelect`·`levelDuplicate`·`levelDelete`·`levelStart`에는 `levelId`를 보낸다. `levelRename`은 `levelId`와 `name`을, `projectRename`은 게임 이름 `name`을 받는다. `portalSet`은 출발 관문 `selection`, `targetLevelId`, 선택적 `targetActorId`를 받는다. `portalClear`는 출발 관문의 연결을 해제한다.

`play`는 편집 중인 레벨에서, `playGame`은 지정한 시작 레벨에서 시작한다. 이동 관문을 만나면 엔진은 `frame.portal={levelId,actorId?}`와 `frame.visit={hidden,remaining}`을 전달한다. 호스트가 목적지 메시와 새 플레이 자식을 준비하고, 실행에만 쓰이는 `arrivalGateId`·`visit`과 현재 입력을 전달한다. 호스트는 이전 플레이 세션에서 늦게 도착한 결과를 무시한다. `stop`은 편집 레벨을 다시 연다.

## 트랜스폼 형식 4

액터의 선택 속성은 `rotation:[x,y,z]`(XYZ Euler 도), `scale3:[x,y,z]`(기존 scale에 곱하는 축별 배율), `parentId`(같은 레벨의 부모 ID)다. 기본값은 회전 0, 축별 크기 1, 부모 없음이다. 로컬 행렬은 `T * Rxyz * S(scale * scale3)`, 월드 행렬은 부모 월드 행렬과 로컬 행렬의 곱이다. UI 업데이트는 기존 `update.object`를 사용한다.

새 속성이 있으면 장면과 프로젝트 버전이 최소 4가 된다. 형식 1·2·3의 읽기는 유지하고, 알 수 없는 제작 필드·중복 키·잘못된 숫자 배열은 조용히 버리지 않고 거부한다. `arrivalGateId`·`visit`·`gameState`는 플레이 시작에서만 별도로 검증한다. 부모 변경은 로컬 좌표를 유지한다. 순환·누락 참조, 깊이 32 초과, 행렬 성분 절댓값 1e6 초과, 선형 부분 행렬식 절댓값 1e-12 미만은 거부한다.

## 컴포넌트와 행동 형식 5

`type:"entity"`는 필수 `components` 객체를 가지며 빈 `{}`도 유효하다. `render`, `collider`, `trigger`, `controller`의 속성은 [행동 계약](BEHAVIOR-CONTRACT.ko.md)과 같다. render가 없으면 모델 참조가 있어도 메시 파트를 만들지 않는다. 메시 계약은 기존 단위 로컬 정점과 top-level state.transforms를 그대로 사용한다. entity·logic·rules.mode=custom을 사용하면 장면과 프로젝트 버전을 5로 올리며 형식 1~4를 계속 읽는다.

```jsonl
{"type":"add","kind":"entity"}
{"type":"convertPlayer"}
{"type":"logicSet","logic":{"version":1,"variables":[],"rules":[]}}
```

`add`는 render.box를 가진 일반 엔티티를 추가한다. `convertPlayer`는 기존 player ID·배치·모델 참조를 보존하며 render.player(모델이 있으면 model)와 controller를 붙인다. controller.speed는 scene.speed, jump는 7.35다. 컴포넌트 편집은 전체 기존 오브젝트를 포함한 `update.object`, 행동 편집은 현재 레벨의 전체 logic을 담은 `logicSet`을 사용한다. 잘못된 타입·참조·중복 controller는 notice로 거부한다. controller.speed와 장면 speed는 변경 경로에 따라 서로 동기화한다.

게임 변수 정의 적용은 같은 game:id를 선언한 모든 레벨을 갱신하고 프로젝트 전체 검증 후 한 번의 이력으로 저장한다. 실패하면 전체 원본을 유지한다. UI는 적용 중 초안을 보존하고 호스트의 일치하는 state 응답에서 닫는다. 오류 notice는 입력을 다시 열며, 원본 scene/activeLevelId가 바뀌거나 플레이가 시작되면 오래된 초안을 보내지 않는다.

AI 변경안은 `componentEdits:[{id,components:[{type,...fields}]}]`, `transformEdits:[{id,rotation,scale3,parentId}]`, `logic`을 사용한다. componentEdits는 지정한 엔티티의 구성을 통째로 교체하며 빈 배열은 제거다. transformEdits의 parentId 빈 문자열은 부모 없음이다. 지정하지 않은 ID의 기존 구성·변환과 logic=null일 때 기존 행동을 보존한다. 새 entity는 upsert와 componentEdits를 함께 작성한다. 결과는 UI와 동일한 저장 검증을 통과해야 한다.

`frame.logic={variables,once,visible,collision,transforms}`에서 variables 키는 `game:id`, `level:id`, `entity:owner:id`다. once는 실행한 규칙 ID 배열, visible/collision은 ID→bool, transforms는 ID→`{position?:[x,y,z],rotation?:[x,y,z]}`다. 모두 실행 상태이며 제작 파일에 쓰지 않는다. `hidden`은 수집한 수정과 visible=false의 합집합 전체이고 매 프레임 교체한다. 포탈의 visit.logic은 레벨 재방문 상태, 다음 시작의 gameState는 `game:id`→현재값 맵으로 전달한다. 새 게임에서 모두 초기화한다.

도착 시작에는 `arrivalGateId`가 존재한다(시작점 도착이면 빈 값). 런타임은 이미 겹친 trigger를 초기 상태로 채워 도착 자체의 enter 재발생을 막는다. 물리 중심점 포함 검사이며 모든 물체 부피의 겹침 검사가 아니다. contactBegin/End는 controller 관련 접촉만 전달하고 source가 controller 자신이면 접촉 집합의 빈 상태↔비어 있지 않은 상태 전환이다. 동적 대상 rotate는 현재 월드 위치·선속도·각속도를 보존한다.

프레임 최상위의 `playTime`은 해당 방문에서 진행한 시뮬레이션 초다. 로딩·일시 정지·이전 방문의 시간은 포함하지 않는다. 호스트와 HTML 플레이어는 첫 시작을 제외하고 playTime<0.25인 연속 이동 16회, 실제 시간 10초 창의 이동 32회까지 허용한다. 각각 다음 이동을 거부하며 `>=10초` 지난 기록은 제거하고 0.25초 이상 진행한 방문은 빠른 이동 연속 수를 초기화한다. 중지·새 게임은 모든 기록을 초기화한다. 제한 초과는 현재→목적 레벨과 이유를 알리고 플레이를 끝내며 제작 데이터는 유지한다. 엔진 내부 이벤트·조건·행동은 별도로 틱당 2,048 처리 예산을 적용한다.

## 값·이벤트 데이터 형식 6 · 1.9

`logicSet`의 전체 logic에 `version:2,variables:[],signals:[],rules:[]`를 보낸다. 조건 값·set/add.value·emit.payload에서 원시값과 literal/variable/event/operation 노드를 지원하며, 빈 signals 배열도 유지한다. 타입 있는 신호의 payload는 필수이고 미선언 신호의 payload는 거부한다. 기존 행동 1의 원시값·무자료 신호와 형식은 유지한다. 변수/신호 변경은 전체 프로젝트 검증과 원자적 저장·이력 적용을 통과해야 한다.

세부 연산·타입·이벤트 문맥·8단계/64노드 한도는 [값·이벤트 데이터 계약](EXPRESSION-CONTRACT.ko.md)을 따른다. 이벤트 값은 발생 순간의 원시값이다. 이벤트 문맥·대기열 자체는 frame.logic·visit·gameState·프로젝트에 넣거나 재생하지 않는다. 이벤트 값을 변수에 복사하면 그 값은 일반 변수로서 해당 범위의 실행 상태·재방문 수명을 따른다. 기존 규칙 순서·FIFO·상태 수명을 유지한다. 형식 6을 이미 사용한 장면을 자동으로 낮추지 않는다. 1.9는 형식 7 이상을 거부하고 1.10은 형식 7을 읽되 형식 8 이상을 거부한다.

## 동적 행동과 함수 형식 7 · 1.10

`logic.version:3`은 variables/signals/functions/rules를 모두 보관한다. functions는 ID·이름·타입 인자·상수 초기 지역값·반환 타입·본문을 선언한다. call은 인자 ID별 값을 한 번 평가해 전달하고 선택적으로 결과를 같은 타입의 변수에 저장한다. if는 condition/then/else, return은 함수의 타입에 맞는 값을 사용한다. 비활성 함수·실행되지 않는 갈래도 참조·타입·포탈 목적지를 검증한다.

동작의 target·enabled·XYZ·text는 필드 타입에 맞는 값 노드를 받으며 actor와 parameter 노드를 추가한다. 이벤트 actor는 actor 타입, 이전 source는 문자열이다. 함수는 이벤트 문맥을 직접 읽지 않는다. 실행 중의 인자 값·지역값·호출 스택은 frame.logic/visit/gameState나 제작 파일에 직렬화하지 않는다. 함수의 인자·지역 변수 정의와 초기값은 제작 파일에 저장한다. 세부 필드·능력 제약·호출/분기 예산·종료 의미·직접 문구 호환성은 [함수 계약](FUNCTION-CONTRACT.ko.md)을 따른다.

## 프로젝트 공용 함수 형식 8 · 1.11

프로젝트의 `projectFunctions`를 중앙에 한 번 저장하고 편집기 `state.projectFunctions`·`state.projectRevision`·`state.projectFunctionUsage`로 전달한다. 배포 플레이어 state에는 이 작성 메타데이터를 보내지 않으며 공용 정의는 내장 프로젝트와 엔진 실행 문맥으로 전달한다. 현재 장면의 레벨 함수와 합치지 않는다. 공용 호출은 `scope:"project"`로 구분하며 scope 생략은 레벨 함수다. 같은 ID가 다른 범위에 있어도 대신 찾지 않는다. 공용 본문은 명시 인자·지역값·다른 공용 호출만 사용하고 레벨 변수·이벤트·고정 액터·신호·포탈을 암묵적으로 참조하지 않는다.

새 네이티브 `logicSet`은 현재 `logic`, 전체 `projectFunctions`, `baseProjectRevision`, 편집 레벨 `levelId`를 함께 보낸다. 호스트는 수정 번호와 레벨, 공용 정의 및 모든 레벨을 검사한 뒤 한 번 저장·자동 저장·이력 적용한다. 실패하면 두 초안과 원본을 보존한다. UI는 제출 전과 다른 비어 있지 않은 revision, 일치하는 logic·공용 목록·editLevelId를 받아야 성공으로 닫는다. 원래 logic이 없는 레벨의 정확한 최소 빈 행동 1 초안은 absent를 보존하며 이 좁은 경우에만 빈 초안과 absent 응답을 의미상 같게 본다. 기존에 명시적으로 저장된 빈 logic이나 더 높은 행동 형식은 지우거나 낮추지 않는다.

사용처는 저장된 모든 레벨 규칙·레벨 함수·공용 함수의 직접 호출 경로와 공용 호출을 따라 연결되는 레벨을 표시한다. 아직 적용하지 않은 초안을 분석한 결과가 아니다. 임시 호출값·스택·프로젝트 수정 번호·사용처는 제작 파일에 저장하지 않는다. 전체 문법·사용처 구조·인수 기준은 [공용 함수 계약](PROJECT-FUNCTION-CONTRACT.ko.md)을 따른다.

## 실행 중 속성 조회 형식 9 · 1.12

기존 행동 수식이 허용되는 숫자·문자열·참/거짓 값 위치에 `{"kind":"property","property":"transform.world.position.x","target":{"kind":"actor","actor":"door"}}`를 사용할 수 있다. target은 고정 actor·이벤트 actor·actor 인자이며 공용 본문에서는 인자만 허용한다. 임의 JSON 경로, 문자열 대상, 누락된 기능의 0 대체는 허용하지 않는다. actor 인자의 선택적 `requires` 배열은 body/render/collider/trigger/controller 중 중복 없는 1~5개 조건이다. 요구가 없으면 필드를 생략하며 빈 배열·null은 거부한다. 변수·지역값의 선언 초기값과 컴포넌트 제작 설정은 계속 상수이며 이 조회 노드를 넣지 않는다.

새 문법을 쓰는 레벨만 행동 5·장면 9로 올린다. 공용 정의에만 새 문법이 있으면 프로젝트 9에 호출 레벨 8·행동 4를 함께 저장할 수 있다. 저장된 프로젝트 8의 새 공용 문법은 거부하며, UI/AI 수정 복사본은 최소 형식으로 승격한 뒤 모든 레벨의 참조·기능 조건을 검증한다. 실패 시 원본·자동 저장·이력을 보존한다. 실제 Studio 1.11은 형식 9를 읽지 않는다.

조회는 해당 틱의 최종 변환 행렬·물리 본체·컴포넌트 설정을 읽으며 같은 틱의 앞선 행동 결과를 반영한다. 별도 IPC 조회 메시지나 프로젝트의 실행값 필드를 추가하지 않는다. 결과를 변수에 복사하면 기존 변수 수명을 따르고 actor 인자는 현재 레벨의 대상을 참조한다. 좌표계·단위·조건 전파·읽기 시점·공통 평가 예산은 [속성 조회 계약](PROPERTY-QUERY-CONTRACT.ko.md)을 따른다.

## 대기·이름 작업·변환 보간 형식 10 · 1.13

기존 행동 목록에 `wait`, `startTask`, `cancelTask`, `tweenMove`, `tweenRotate`를 저장한다. 새 문법이나 actor 인자의 `requires:["tween"]` 조건을 사용하는 레벨은 장면 10·행동 6이 필요하다. 공용 정의에만 쓰면 프로젝트만 10으로 올리고 호출 레벨의 장면 8·행동 4는 유지할 수 있다. 기존 다섯 requires는 형식 9 의미를 유지하며 새 tween 조건은 다른 기능을 암묵 보장하지 않는다. 빈 적용·취소는 기존 최소 형식을 올리지 않으며 높은 형식을 자동으로 낮추지 않는다.

시간은 플레이 자식이 소비한 시뮬레이션 dt를 사용하며 일시 정지 중 멈춘다. 기간은 0~600초·기본 1초, 보관 흐름/이름 작업 합계 128개·동시 보간 128개와 공통 틱 예산 2,048을 지킨다. 작업 키는 현재 레벨 방문·소유 액터·정확한 이름이다. 보간은 허용된 정적 대상의 제작 로컬 위치/XYZ Euler 회전이며 물리 힘이나 키네마틱 이동 발판이 아니다.

호스트의 레벨 전환·중지·재시작은 이전 플레이 자식을 정리하고, 승패·실행 오류도 대기/작업/보간을 취소한다. 진행 중 프레임·예약·목표는 프로젝트나 visit에 직렬화하지 않는다. 이미 적용한 변수·표시·충돌·변환은 기존 수명을 따른다. 별도의 시간 예약 IPC나 HTTP 리스너는 추가하지 않는다. 정확한 필드·실행 순서·대상·채널 충돌·재개 계약은 [시간 동작 계약](TIMELINE-CONTRACT.ko.md)을 따른다.

## 게임 배포와 독립 실행

UI는 `exportNative`에 `target`과 `path`를 보낸다. 대상 값은 `macos-universal`, `windows-amd64`, `windows-arm64`다. 호스트는 포함된 capabilities.json의 프로젝트/메시 계약과 템플릿 체크섬을 확인한다. 호스트는 제작 시점의 프로젝트 스냅샷을 비동기로 내보내며 `notice.pending=true`와 완료·실패 메시지를 보낸다. 내보내기 도중 창을 닫으면 취소하고 임시 출력을 정리한다.

`gameplayer` 빌드 태그의 실행 파일은 자신의 게임 데이터를 읽고 게임 전용 UI를 `--game`으로 실행한다. 게임 UI도 같은 파이프의 `state`·`mesh`·`frame`을 받는다. `state.player=true`이며 `scene`·`projectName`·`activeLevelId`·`playing`·`backend`·`message`를 제공한다. `ready`가 게임을 시작하고 `playGame`은 시작 레벨에서 재시작한다. 일시 정지는 `input.paused`를 사용한다. `licenses`는 라이선스 문서를, `quit`는 종료를 요청한다.

게임 호스트는 해당 실행 전용 임시 폴더를 사용하며 종료 시 정리한다. 원본 .app과 EXE 및 편집기 설정을 수정하지 않는다. 검증용 `--player-pipe`는 이 플레이 프로토콜을 표준 입출력으로 연결하고, `--native-smoke`는 실제 게임 창·GPU·시뮬레이션을 검사한다.

## 호스트와 플레이 엔진 · 버전 3

새 엔진에 보내는 첫 줄의 예다. `colliders`에는 명시적 `body`가 있는 각 오브젝트에 대해 `id`, 축별 절반 크기 `half`, 모델 원점에서 중심까지의 `offset`을 넣는다. 두 벡터는 기존 균일 `scale`만 적용된 XYZ 순서다. 형식 4 런타임은 이를 단위 로컬 공간으로 환산한 뒤 전체 월드 행렬로 충돌체를 만든다. 이 예제에는 명시적 강체가 없다.

```jsonl
{"version":3,"type":"start","scene":{"version":1,"name":"연습장","theme":"grove","goal":0,"speed":4,"objects":[{"id":"player","type":"player","name":"모험가","x":0,"y":0,"z":0,"scale":1},{"id":"gate","type":"gate","name":"관문","x":4,"y":0,"z":0,"scale":1}]},"colliders":[],"projectFunctions":[]}
{"version":3,"type":"input","seq":1,"keys":["KeyW"],"jump":0,"interact":0,"paused":false}
{"version":3,"type":"input","seq":2,"keys":[],"jump":1,"interact":0,"paused":false}
```

`start.projectFunctions`는 scene과 별도로 전달하는 공용 정의 배열이다. mesh·plan 작업도 `request.projectFunctions`로 같은 문맥을 받으며 starter·obj에는 허용하지 않는다. 없는 문맥은 빈 목록으로 취급하고 null은 거부한다. 전체 중앙 정의와 레벨 참조를 엔진에서도 검증한다.

`seq`는 세션 안에서 증가하는 입력 순서다. `keys`는 현재 누르고 있는 키 전체, `jump`는 이번 플레이에서 발생한 점프 입력 누계, `paused`는 일시 정지 상태다. `interact`는 E 새 누름의 누계다. 네이티브 UI는 keys의 KeyE를 보내고 호스트가 상승 에지마다 수를 늘린다. 엔진 입력을 최신 값으로 합쳐도 두 틱 사이의 짧은 누름을 잃지 않으며 일시 정지 중 누름은 실행하지 않는다. 레벨 전환 시 방문 시작 기준 누계로 보정하여 이전 입력을 재실행하지 않는다. 누계가 없는 HTML의 직접 런타임 입력은 KeyE 상승 에지를 사용하는 호환 경로를 가지지만 엔진 v3 파이프에서는 위 입력 필드가 모두 필수다. 입력의 순번과 프레임의 순번은 별도로 증가한다. 호스트는 아직 쓰지 못한 입력을 최신 상태로 대체하고 오래된 순번을 무시한다. 새 입력의 jump·interact 감소, 중복·알 수 없는 키, 소수 순번은 거부한다. 순번은 1부터, 누계는 0부터 시작하며 2^53−2까지 허용한다. 느린 엔진으로 전송하는 쓰기는 전용 고루틴에서 수행한다.

엔진은 장면 검증과 런타임 초기화가 끝나면 프레임보다 먼저 다음 `ready`를 보낸다. 호스트는 프로토콜·프로젝트·메시 버전과 모든 바이트 한도가 일치하는지 확인한다. 초기화 실패 때는 ready 대신 error를 보내고 종료할 수 있다. ready가 없거나 다른 계약이면 플레이를 시작하지 않는다.

```jsonl
{"version":3,"type":"ready","projectVersion":13,"meshVersion":3,"limits":{"scene":3145728,"start":4194304,"input":2048,"frame":524288,"jobRequest":14680064,"jobResponse":33554432}}
{"version":3,"type":"frame","seq":1,"frame":{"status":{"mode":"play","collected":0,"goal":0,"remaining":null,"message":""},"poses":[{"id":"player","p":[0,0,0],"q":[0,0.3193,0,0.9477],"matrix":[0.79608,0,-0.6052,0,0,1,0,0,0.6052,0,0.79608,0,0,0,0,1]},{"id":"gate","p":[4,0,0],"q":[0,0,0,1],"matrix":[1,0,0,0,0,1,0,0,0,0,1,0,4,0,0,1]}],"hidden":[],"playTime":0}}
{"version":3,"type":"error","seq":2,"message":"엔진 입력의 키를 확인하세요."}
```

`mode`는 `play`, `won`, `lost` 가운데 하나다. `remaining`은 제한 시간이 있는 모드의 남은 초이고, 수집 모드에서는 `null`이다. `p`는 XYZ, `q`는 XYZW 쿼터니언 순서다. 모든 액터의 p·q·matrix가 필수이며 렌더러는 전체 월드 행렬인 matrix를 우선한다. 호스트는 전체 액터 ID·중복·숨김 참조, 필수 상태, 벡터 길이와 숫자 범위, 행동 상태 및 포탈 방문 상태를 검증한다. 프레임 순번은 반드시 증가해야 한다. 일시 정지와 승패 확정 뒤에도 엔진은 상태를 보내어 호스트가 응답 여부를 판단할 수 있게 한다. 예외 발생 시 엔진은 순번을 가진 error를 한 번 보낸다. 호스트는 마지막 프레임 다음 순번으로 오류를 정리하고 UI를 편집 상태로 돌린다.

## 제작 작업 · 버전 3

제작 작업은 표준 입력 끝까지 JSON 문서 하나를 읽는다. 호스트가 부여한 요청 ID를 그대로 응답해야 하며, 결과와 오류는 둘 중 하나만 존재한다. 요청 ID는 영문 대소문자·숫자·하이픈·밑줄 1~64자다. 아래 예에서 request 안쪽은 기존 템플릿·편집·OBJ·메시 작업 본문이다.

```jsonl
{"version":3,"type":"job","id":"example-1","request":{"kind":"unknown"}}
{"version":3,"type":"jobResult","id":"example-1","error":"지원하지 않는 엔진 작업입니다."}
```

위 예는 지원하지 않는 kind의 오류 응답이다. 지원하는 종류는 starter·plan·obj·mesh이며 성공 응답은 error 대신 `result`에 작업 결과를 넣는다. 한 프로세스가 작업 하나만 실행하고 종료한다. 알 수 없는 봉투 필드, 중복 JSON 키, 잘못된 UTF-8, 다른 버전·응답 ID, 두 번째 JSON 문서는 거부한다. 작업 본문은 종류별 기존 검증을 추가로 적용한다. 출력은 최대 32MiB까지만 보관하며 초과 즉시 자식을 취소하고 회수한다. 창 종료는 대기 중·실행 중 작업을 모두 취소하고 새 작업 진입을 차단한 뒤 회수가 끝날 때까지 기다린다. 취소된 VM은 스크립트 로딩이나 무한 반복 중에도 인터럽트할 수 있다. 이 프로세스 격리는 별도의 OS 권한 샌드박스를 제공한다는 뜻은 아니다.

## 중지·복구와 한도

| 상황 | 호스트의 처리 |
| --- | --- |
| 사용자가 중지 또는 다시 시작 | 활성 세션을 취소하고 자식을 종료한다. 이전 세션에서 도착한 결과는 현재 창의 플레이에 적용하지 않는다. |
| 프로세스 종료, 잘못된 출력, 파이프 단절 | 해당 플레이를 종료하고 상태 메시지를 보낸다. 새 플레이는 기준 장면에서 시작한다. |
| 엔진 준비 또는 프레임 지연 | 첫 프레임에는 10초, 그 뒤에는 프레임 사이에 3초를 허용한다. 감시 주기는 최대 250ms다. |
| 구독이 끊김 | 3초 동안 재연결을 기다린다. 새 구독자는 최신 상태를 받고, 옛 구독자의 종료는 새 구독에 영향을 주지 않는다. 연결이 복구되지 않으면 엔진을 정리한다. |
| 제작 작업 중 다른 편집 적용 | 장면 리비전으로 결과를 검사하고 이전 메시 작업을 취소한다. 제작 작업 실행 제한은 40초다. |

호스트는 동시 플레이 프로세스와 동시 제작 작업을 각각 최대 4개로 제한한다. 바이트 한도는 UTF-8 인코딩 후 적용하며 계속 열린 파이프의 한 줄에는 마지막 LF도 포함한다. 장면 본문과 공용 목록의 합은 3MiB, 공용 목록 자체는 512KiB·32개, start 전체는 4MiB, input 한 줄은 2KiB, frame 한 줄은 512KiB, 작업 요청 문서는 14MiB, 작업 응답 한 줄은 32MiB다. 오류 설명은 4KiB다. scene·projectFunctions는 공백 없는 UTF-8 JSON 기준이며 HTML 특수 문자 이스케이프 때문에 예산이 달라지지 않도록 pipe 전용 인코더를 사용한다. 잘못된 UTF-8·중복 키·짝 없는 surrogate는 거부하고 수치 표기와 정밀도는 보존한다. UI 요청의 별도 3MiB 한도는 마지막 LF를 제외하며 이 엔진 한도와 구분한다. 읽는 도중부터 크기를 제한하므로 줄바꿈 없이 계속 출력해도 무제한 누적하지 않는다. 잘못된 줄·미완성 줄·프레임·입력은 해당 플레이 연결을 종료한다. 장면은 기존 모드 오브젝트 2~256개, custom 1~256개이며 GPU로 보내는 메시는 최대 삼각형 200,000개다.

내보낸 HTML은 같은 시뮬레이션을 브라우저의 Web Worker로 실행한다. 기본 데스크톱과 분리된 `--serve` 진단 모드는 인증한 로컬 HTTP 요청과 SSE를 기존 웹 UI의 전송 수단으로 사용하며 외부 API 버전 1을 유지한다. 이 어댑터가 내부 엔진 버전 3와 변환하므로 기존 진단 클라이언트에 ready나 버전 3 패킷을 노출하지 않는다.

## 구현과 재현

- [데스크톱 제어 및 세션 전환](../internal/studio/desktop.go) · [네이티브 UI 실행](../internal/studio/native.go) · [제작 작업 실행](../internal/studio/jobs.go)
- [세션 API 및 입력 검증](../internal/enginehost/api.go) · [파이프·감시·프레임 처리](../internal/enginehost/session.go) · [엔진 입출력 및 시계](../internal/enginechild/pipe.go)
- [엔진·작업 공통 통신 계약과 한도](../internal/enginewire/protocol.go) · [봉투·입력·프레임 검증](../internal/enginewire/validate.go)
- [네이티브 메시 생성](../web/runtime/mesh.js) · [공유 시뮬레이션](../web/runtime/simulation.js) · [실제 자식 프로세스 정지·종료 회귀 테스트](../tests/native_pipe.py)
