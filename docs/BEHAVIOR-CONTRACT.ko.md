# 형식 5 컴포넌트와 행동 계약

프로젝트 공용 함수의 형식 8·행동 4·별도 문맥과 1.11 통신 확장은 [공용 함수 계약](PROJECT-FUNCTION-CONTRACT.ko.md)을 따른다. 아래의 이전 형식 계약과 구분하며 기존 의미를 보존한다. 1.12의 속성 조회·actor 인자 필요 기능 조건과 형식 9·행동 5 확장은 [속성 조회 계약](PROPERTY-QUERY-CONTRACT.ko.md)을 따른다.

형식 17 사용자 데이터와 AI 값 patch, 행동 속성 읽기를 함께 다루는 자동 검사 예제는 [행동·컴포넌트·AI 작성 예제](AUTHORING-EXAMPLES.ko.md)와 실행 fixture를 따른다. 사용자 컴포넌트 값은 행동 표현식에서 직접 읽지 않는다.

1.7 기능인 CORE-02~05의 공통 계약이다. 최종 배포 검증 현황은 [검증 기록](VERIFICATION.ko.md)에서 별도로 관리한다. 임의 스크립트 대신 검증한 데이터 기반 이벤트·조건·행동을 실행한다. 제작 원본은 플레이 중 변경하지 않는다. 버전 1~4의 게임은 기존 의미를 보존하며 entity·logic·custom을 사용하는 장면과 프로젝트는 형식 5로 저장한다. Studio 1.6 이하에서는 형식 5 파일을 열 수 없다. 사용자 정의 데이터 컴포넌트는 프로젝트 본문 형식 17에서만 사용할 수 있다. 형식 18은 프로젝트 에셋의 선택적 원본 OBJ 텍스트, 형식 19는 메시의 선택적 법선·UV 배열을 보존한다([계약](PROJECT-ASSET-CONTRACT.ko.md)). 저장 파일 봉투 형식 14·15·16은 출시 설정·게임 식별 정보·패키지 런타임용이며 프로젝트 본문 버전이 아니다.

Studio 1.9의 형식 6은 아래 행동 1의 의미를 유지하며 변수 참조·수식·이벤트 데이터와 신호 타입 선언을 행동 2로 확장한다. 해당 값 노드·타입·한도·수명은 [값·이벤트 데이터 계약](EXPRESSION-CONTRACT.ko.md)을 따른다. 기능별 구현·배포와 검증 범위는 로드맵에서 따로 관리한다.

Studio 1.10의 형식 7·행동 3은 동적 행동 속성·타입 액터 인자·지역값·분기·호출·반환을 추가한다. 행동 1·2의 의미는 유지하며 행동 3의 포탈·승패가 현재 틱 전체를 끝내는 차이는 [함수 계약](FUNCTION-CONTRACT.ko.md)에 명시한다.

행동 형식 10은 두 물리 본체의 실제 상자/구/캡슐 형상과 정적 메시 표면을 검사하는 `overlaps(actorA, actorB) → boolean` 수식을 제공한다. 메시 쌍은 삼각형 표면의 교차·접촉을 검사하며, 둘러싸인 부피만 겹치는 경우는 판정하지 않는다. 프로젝트 형식 13과 장면 형식 12 이상이 필요하며 두 액터에 collider 또는 controller 본체가 있어야 한다. 양쪽 collision group/mask가 허용하지 않거나 대상이 inactive·분리 상태면 `false`다. 충돌이 켜진 같은 본체를 두 번 전달하면 `true`다. 이 수식은 trigger 이벤트를 발생시키지 않고 물리 월드 상태를 바꾸지 않는다. controller 중심점 trigger와 일반 충돌체 부피 검사는 별도 동작이다.

행동 형식 11의 `impulse`는 활성·부착된 동적 강체의 중심에 월드 좌표계 선형 충격량 XYZ(kg·m/s)를 한 번 적용한다. 각 축은 -100~100이며 중심 적용이라 각속도는 직접 바꾸지 않는다. 정적·키네마틱 강체와 controller가 있는 대상은 거부한다. 대상과 숫자 값은 표현식으로 만들 수 있지만 실행 시에도 실제 강체와 범위를 확인한다. 레벨·프리팹 규칙과 함수에서 사용할 수 있고 프로젝트 공용 함수에는 넣지 않는다. 프로젝트 형식 13 이상·장면 형식 12 이상에서 `logic.version:11`을 사용한다.

행동 형식 12의 `setVelocity`는 활성·부착된 동적 강체의 월드 좌표계 선속도 XYZ(m/s)를 직접 설정한다. 각 축은 -100~100이며 잠든 본체를 깨운다. 각속도는 기존 값을 유지한다. 정적·키네마틱 강체와 controller가 있는 대상은 거부한다. 대상과 숫자 값은 표현식으로 만들 수 있지만 실행 시에도 실제 강체와 범위를 확인한다. 레벨·프리팹 규칙과 함수에서 사용할 수 있고 프로젝트 공용 함수에는 넣지 않는다. 프로젝트 형식 13 이상·장면 형식 12 이상에서 `logic.version:12`를 사용한다. `impulse`가 질량에 따라 속도 변화를 계산하는 것과 달리, 이 행동은 지정한 월드 선속도를 그대로 설정한다.

## 네이티브 편집 진입점

macOS는 **레벨 → 일반 엔티티 추가**, 선택 후 **디테일 → 컴포넌트 편집**, **레벨 → 레벨 행동·변수**를 사용한다. Windows는 **추가 → 일반 엔티티**, 선택 후 **디테일 → 컴포넌트**, **편집 → 게임 행동**을 사용한다. 행동 창은 두 OS 모두 현재 레벨의 변수·규칙을 편집한다. 기존 플레이어 전환은 macOS의 레벨 메뉴, Windows의 편집 메뉴에 있다. 실행 변수 보기는 같은 메뉴의 읽기 전용 창이다.

폼의 추가·삭제·내장 속성 변경은 초안이며 바깥 창의 적용에서 함께 검증한다. 취소하면 초안을 버린다. 호스트 거절 시 오류와 초안을 남기며, 창을 연 뒤 장면·레벨이 바뀌면 오래된 초안을 적용하지 않고 다시 열도록 안내한다. 내장 컴포넌트는 속성 폼을 사용한다. 사용자 타입 정의와 record 값은 현재 JSON 편집기에서 작성한다.

## 일반 엔티티

`type:"entity"`에는 `components` 객체가 필수이며 빈 `{}`도 허용한다. 기존 액터 타입에는 components를 붙이지 않는다. 위치·회전·크기·부모·색·모델 참조는 기존 필드를 사용한다. 다음 컴포넌트는 서로 조합하며 각 키는 한 번만 사용한다.

| 키 | 필드와 기본값 | 검증 |
| --- | --- | --- |
| render | `shape:"box"` | box, sphere, model 및 기존 8종 액터 외형. model은 기존 model 또는 assetId가 필요하다. |
| collider | `kind:"static",shape:"box",mass:1,friction:0.5,bounce:0,size:[1,1,1],offset:[0,0.5,0]` | box, sphere, Y축 capsule, Y축 cylinder, 정적·키네마틱 model mesh. 선택 필드 `parts`는 주 형상 외에 box/sphere/capsule/cylinder를 최대 7개 더 추가한다. 각 part는 `{shape,size,offset,rotation?}`이며 위치·회전은 collider 기준이다. 재질·질량·collision group/mask는 한 body에서 공유한다. `parts`는 mesh와 함께 쓸 수 없다. mesh는 `model` 또는 `assetId`가 있는 일반 엔티티의 `static` 또는 `kinematic` collider에서만 쓴다. 원본 모델 경계 상자에서 폭이 있는 축을 `size`에 맞춰 정규화하고 `offset` 위치에 둔다. 폭이 없는 축은 평면으로 유지되며 `size`가 새 두께를 만들지 않는다. size 각 0.05~20, offset 각 −20~20. capsule은 X/Z 지름이 같고 Y 전체 크기가 그 지름 이상이어야 한다. cylinder는 수직 Y축 원기둥이며 X/Z 지름이 같아야 한다. part의 크기·위치·회전 범위는 각각 0.05~20, −20~20, −360~360이다. |
| trigger | `shape:"box",size:[2,2,2],offset:[0,1,0]` | box, sphere 또는 Y축 capsule; collider와 같은 벡터 범위와 capsule 크기 조건. sphere는 size의 최대 축을 지름으로 사용한다. |
| controller | `speed:4,jump:7.35` | speed 1~15, jump 0~20. 기존 플레이어와 합해 장면당 정확히 한 개. collider와 함께 쓰면 collider.kind는 dynamic이어야 한다. |
| gameplay | `role:"collectible"` | 프로젝트 형식 17 전용. `collectible`, `hazard`, `exit` 중 하나이며 기존 수집·위험·출구 런타임 경로에 연결한다. |

컴포넌트를 저장할 때 위 필드는 모두 명시한다. 알 수 없는 컴포넌트·속성·null은 거부한다. 일반 엔티티에는 기존 body를 혼용하지 않는다. `portal`은 출구 역할의 엔티티에만 허용한다. 상자/구 기본 외형의 원점은 바닥 중심이다. render가 없는 엔티티는 model 또는 assetId가 있어도 보이지 않는다. 컨트롤러는 기존 플레이어 이동·카메라의 주체를 대신한다. trigger는 컨트롤러의 물리 중심점을 감지 영역의 로컬 좌표로 변환해 포함 여부를 검사하며, 모든 물체 쌍의 접촉 이벤트를 대신하지 않는다. capsule 감지·충돌은 Y축 캡슐 형상을 만들며 controller 점 검사와 본체 접촉 모두 같은 12면 단면 다각형 근사를 쓴다. cylinder collider는 Y축을 가진 16면 convex 형상이며 cylinder trigger는 지원하지 않는다. 복합 collider는 최대 8개 Cannon shape로 만들고 접촉 이벤트와 fresh-world checkpoint 복원에서 자식 형상 인덱스를 보존한다. 키네마틱 cylinder의 계단 하향 보정은 등록된 원본 cap의 전체 controller 발자국이 walkable 평면 안에 들어가고 접점 이동량이 고정 틱당 2.5cm 이하여야 한다. 정적 mesh collider는 모델을 최대 4,096 정점·8,192 삼각형까지 사용한다. 구 collider는 Cannon 삼각형 접촉을 사용하고 box·capsule·cylinder convex collider와 box/sphere/capsule trigger는 각 mesh 삼각형을 두께 0.02인 접촉용 prism으로 검사한다. mesh collider는 static 또는 kinematic body에서만 만들 수 있다. mesh-to-mesh `overlaps`는 삼각형 표면 교차·접촉을 검사하며 부피 포함 여부는 판정하지 않는다. 편집 중 선택한 일반 엔티티의 collider와 trigger는 실제 physics shape와 일치하는 청록색·주황색 윤곽으로 미리보기한다. renderless 객체도 같은 방식으로 표시한다. 부모 변환 대조는 Linux에서 표적 검증했으며, 드래그 편집 핸들과 AppKit/Win32·GPU·실기기 인수는 별도 범위다. 일반 본체 둘의 일회성 부피 질문은 행동 형식 10 `overlaps`를 사용한다. 기존 actor ID는 그대로 읽으며 generic `gameplay` 역할은 프로젝트 형식 17에서만 저장한다.

## 사용자 정의 데이터 컴포넌트

프로젝트 형식 17에는 `componentTypes` 배열을 둔다. 타입 선언은 `{id,name,typeSchema,initial}`이며 기존 bounded `LogicTypeDescriptor` v1의 최상위 `record`만 허용한다. 일반 엔티티 인스턴스는 `components.custom[typeId]`에 전체 record 값을 저장한다. 정의는 프로젝트 메뉴 **사용자 컴포넌트 정의…**에서 JSON 배열로 편집하고, 선택 엔티티의 **컴포넌트 편집**에서 선언된 타입을 추가해 record JSON 값을 입력한다. 정의·값 저장은 프로젝트 revision과 묶어 host에서 검증한다.

프로젝트당 최대 32개 타입, 정의 배열 최대 1 MiB, 초기값과 인스턴스 record 각각 최대 256 KiB, 엔티티당 최대 16개 사용자 타입과 합산 512 KiB, 프로젝트 전체 사용자 값 16 MiB까지다. 잘못된 descriptor·기본값·인스턴스 값, actor 참조, 중복 JSON 키, 선언되지 않은 타입, 삭제 뒤에도 남는 기존 사용처는 저장할 수 없다. AI는 이미 선언된 타입의 전체 값만 편집하며 타입 정의는 만들거나 변경하지 않는다. 사용자 값은 행동 수식에서 읽거나 쓸 수 없고 사용자 코드도 실행하지 않는다. 기존 형식 1–13은 유지되고 17로 승격한 프로젝트는 이전 Studio에서 열 수 없다.

일반 엔티티 추가의 초기 구성은 render.box다. `convertPlayer`는 기존 플레이어의 ID·배치·외형을 유지하면서 render와 controller를 붙이며, 속도는 현재 장면 속도, 점프는 7.35로 시작한다. controller가 있으면 실제 이동 속도는 controller.speed이며 장면 속도 편집과 컴포넌트 속도 편집은 호스트가 서로 동기화한다. 형식 5는 형식 4와 같은 강체 경로를 사용하고 중력 미설정 시 9.81이다.

선택한 엔티티에 직접 OBJ를 교체하면 render가 없을 때 추가하고 shape=model로 설정한다. 공용 에셋 재가져오기는 기존 render 선택을 유지한다. 모델 복원은 model·assetId를 제거하고 shape=model인 경우만 box로 바꾸며 다른 shape나 render 없음은 유지한다.

## 변수와 행동

Scene에 `logic:{version:1,variables:[],rules:[]}`를 추가한다. 사용하면 장면·프로젝트는 형식 5다. 변수·규칙은 각각 최대 128개이며 프로젝트 전체의 고유 게임 변수도 최대 128개다. 범용 게임은 `rules:{mode:"custom",seconds:60}`을 사용하고 출구·수정 개수 제약과 기존 자동 승패를 적용하지 않는다. custom의 goal은 0~256이며 기본 승패에는 쓰지 않는다. custom은 기존 수정 수집·가시 반응·gate.portal 이동도 실행하지 않으므로 필요한 상호작용과 이동을 행동으로 지정한다. 기존 collect/race/survive를 유지하면서 추가 행동을 사용하는 것도 허용한다.

### Versioned 내장 모드

장면 형식 13은 `rules.presetVersion`을 지원한다. 새 `collect`·`race`·`survive` 선택은 `presetVersion:1`을 저장하고, 기존 파일처럼 이 속성이 없으면 v1과 같은 의미로 읽는다. 현재 값은 1만 허용하며 `null`, 0, 미래 버전은 거절한다. `custom`은 이 속성을 사용할 수 없다. explicit preset을 쓰는 장면은 형식 13으로 승격하고 legacy 장면의 wire JSON은 바꾸지 않는다.

- `collect` v1: 카운트다운 없음. 목표 수를 모은 뒤 출구에 도착하면 승리한다. hazard 접촉은 시작 위치로 돌려보낸다.
- `race` v1: 제한 시간 카운트다운. 출구 도착은 승리, 시간 종료는 패배다. hazard 접촉은 시작 위치로 돌려보낸다.
- `survive` v1: 제한 시간 카운트다운. hazard는 장면 속도의 0.46배로 추적하고 속도는 0.45~2.0으로 제한한다. 접촉은 패배, 시간 종료는 승리다. 출구만으로 자동 승리하지 않지만 연결된 portal은 레벨 이동을 수행한다.

Go validation, JavaScript scene/runtime validation, AI/native authoring catalog가 같은 정책 표를 사용한다. scene format 13을 사용하는 프로젝트는 scene version이 들어간 savegame content fingerprint를 만든다. format13 저장·복원과 새 플랫폼 템플릿은 별도 인수 근거를 요구한다.

변수는 `{id,name,scope,type,initial,owner?,options?}`다. scope는 game/level/entity, type은 boolean/number/string이다. entity 범위에만 owner(해당 레벨의 액터 ID)가 필요하다. number는 −1e6~1e6, string은 160자 이하다. options는 string에만 선택적으로 쓰며 1~32개의 고유 문자열과 initial을 포함한다. 제한된 문자열 상태와 조건·set 행동으로 상태 전환을 표현한다. 같은 게임 변수 ID는 모든 레벨에서 type·initial·options가 같아야 한다.

변수 참조는 `game:id`, `level:id`, `entity:owner:id`다. 게임 변수는 레벨 전환에 유지하고, 레벨·엔티티 변수는 레벨 재방문까지 유지한다. 게임 전체 재시작은 초기값으로 되돌린다. 앱 종료 후 세이브는 PROJECT-04의 별도 범위다.

게임 변수 정의를 적용하면 같은 ID를 선언한 다른 레벨의 이름·타입·초기값·허용 상태도 함께 바뀐다. 아직 선언하지 않은 레벨에 자동으로 변수를 추가하지는 않는다. 영향을 받는 모든 규칙을 검증한 뒤 하나의 편집 이력으로 저장하며, 한 레벨이라도 새 정의와 맞지 않으면 전체 변경을 취소한다.

규칙은 `{id,name,event,conditions:[],actions:[],once:false}`다. 조건은 최대 16개를 모두 만족해야 하며 행동은 1~32개를 기재 순서대로 실행한다. 규칙은 배열 순서대로 처리한다. once는 해당 레벨의 방문들을 통틀어 한 번 실행하며 전체 재시작에서 해제한다. id는 기존 영문·숫자·밑줄·하이픈 1~64자 규칙을 따른다.

| event.type | 추가 필드 | 의미 |
| --- | --- | --- |
| start | 없음 | 레벨 방문마다 한 번 |
| update | 없음 | 행동 14. 규칙 문맥이 활성일 때 매 물리 고정 틱, 물리 적분 전에 발생. once 규칙은 한 번만 실행 |
| enter, exit, interact | source: 액터 ID | source의 trigger 안으로 컨트롤러 진입·이탈·E키 새 입력. interact는 같은 입력에 한 번씩. |
| contactBegin, contactEnd | source: 액터 ID | 충돌 가능한 source와 컨트롤러의 접촉 시작·종료. source가 컨트롤러 자신이면 어느 물체와든 접촉 중인지 합산한다. |
| timer | seconds: 0.05~600 | 플레이 시간마다 반복; once로 한 번만 실행 가능 |
| change | variable: 변수 참조 | 해당 변수 값이 실제 달라졌을 때 |
| signal | name: 1~80자 | emit으로 발생한 이름 있는 이벤트 |

조건은 `{variable,op,value}`이며 op는 eq/ne/lt/lte/gt/gte다. value는 해당 변수 타입이며 순서 비교는 number에만 허용한다.

접촉 이벤트는 컨트롤러 관련 접촉만 다룬다. 컨트롤러 자신을 source로 삼으면 첫 접촉에서 begin, 모든 접촉을 벗어났을 때 end가 발생하며 상대 물체별 이벤트를 보내지는 않는다. E는 눌린 상태의 반복이 아니라 새 누름을 센다. 호스트는 입력 병합으로 짧은 누름이 사라지지 않도록 누적 interact 수를 전달하고, 일시 정지 중 입력은 실행하지 않는다.

| action.type | 추가 필드 | 의미 |
| --- | --- | --- |
| set | variable, value | 타입·범위를 검증한 값 또는 options 상태로 설정 |
| add | variable, value | number 변수에 더함; 범위를 넘으면 실행 오류 |
| toggle | variable | boolean 반전 |
| visible, collision | target: 액터 ID, enabled: bool | 표시/충돌 켜기·끄기. 부모의 표시가 자식의 독립 표시 값을 덮어쓰지 않는다. |
| move, rotate | target, value: XYZ 배열 | 로컬 위치 또는 XYZ 도 회전의 절대값. 기존 제작 좌표·회전 범위를 적용한다. |
| impulse | target, value: 월드 XYZ 배열 | 행동 11, 형식 13+ 프로젝트. 활성 동적 강체 중심에 한 번 적용하는 선형 충격량(kg·m/s), 축별 -100~100. controller 강체와 공용 함수에서는 사용할 수 없다. |
| applyForce | target, value: 월드 XYZ 배열 | 행동 14, 형식 13+ 프로젝트·형식 12+ 장면. 활성 동적 강체 중심에 적용하는 힘(N), 축별 -100~100. controller 강체와 프로젝트 공용 함수에서는 사용할 수 없다. |
| respawn | target: actor 수식 | 행동 15, 형식 13+ 프로젝트·형식 12+ 장면. 액터를 해당 실행 세션에 생성된 위치·회전으로 되돌리고 강체의 선속도·각속도·누적 힘·토크를 초기화한다. 이동·회전 보간을 취소하고 저장된 변환 상태를 지운다. 대상은 실행 중 활성 액터여야 하며 프로젝트 공용 함수에서는 사용할 수 없다. |
| setRespawnPoint | target: actor 수식 | 행동 16, 형식 13+ 프로젝트·형식 12+ 장면. 활성 액터의 현재 로컬 위치·회전을 그 액터의 다음 respawn 기준으로 저장한다. checkpoint에도 보존되며 프로젝트 공용 함수에서는 사용할 수 없다. |
| setVelocity | target, value: 월드 XYZ 배열 | 행동 12, 형식 13+ 프로젝트. 활성 동적 강체의 선속도(m/s)를 축별 -100~100으로 직접 지정한다. 잠든 강체를 깨우며 각속도를 유지한다. controller 강체와 공용 함수에서는 사용할 수 없다. |
| setAngularVelocity | target, value: 월드 XYZ 배열 | 행동 13은 형식 13+ 프로젝트·형식 12+ 장면의 `logic.version: 13`에서 사용한다. 활성 동적 강체의 월드 각속도(도/초)를 축별 -720~720으로 지정한다. 잠든 강체를 깨우며 선속도를 유지한다. 정적·키네마틱·controller 본체와 프로젝트 공용 함수에서는 사용할 수 없다. |
| emit | name: 1~80자 | 이벤트 큐에 signal 추가 |
| message | text: 1~240자 | 게임 상태 안내 |
| win, lose | text: 1~240자 | 게임 승리·실패와 안내 |
| portal | levelId, actorId? | 기존 포탈과 동일한 레벨 이동; 도착 액터는 대상 관문 또는 생략한 시작점 |

`win`과 `lose`는 현재 플레이를 종료 상태로 고정하고 이후 물리·행동 틱을 진행하지 않는다. 브라우저 편집기와 네이티브 게임 플레이어는 결과와 행동의 안내 문구를 표시한다. 네이티브 HUD는 작성 UI가 있는 게임에서도 결과 표식을 유지하며, 다시 시작하면 새 세션의 진행 표시로 돌아간다.

매 틱 지속해서 힘을 주려면 `event:{type:"update"}` 규칙에서 `applyForce`를 실행한다. 다른 이벤트에서 실행하면 그 이벤트가 발생한 한 물리 틱에만 힘이 적용된다. 힘은 본체 중심에 적용하므로 직접 토크를 만들지 않으며 물리 솔버가 해당 틱 뒤에 힘을 지운다. 지속 힘에는 once를 사용하지 않는다. 충격량(kg·m/s)과 힘(N)은 서로 다른 입력이다.

move·rotate는 합성 변환과 충돌체를 함께 갱신한다. 동적으로 움직이는 대상의 rotate는 현재 월드 위치·선속도·각속도를 보존하며, 초기 배치로 되돌리지 않는다. visible은 표시만 바꾸며 충돌·감지·규칙 실행은 별도다. render가 없는 엔티티에 visible=true를 적용해도 외형을 새로 만들지는 않는다.

`respawn` 기준은 레벨 진입 또는 액터 생성 시점의 로컬 위치·회전이다. 저장된 행동 변환을 적용하기 전 기준을 캡처하고 체크포인트에도 보존하므로 이어 하기 뒤에도 같은 위치로 돌아간다. 배율·활성·표시·충돌 설정·게임 변수·수집 상태는 되돌리지 않는다. 기본 위험 접촉의 플레이어 리스폰은 기존 규칙을 유지하며, 새 행동은 일반 액터를 제작 규칙에서 명시적으로 리스폰할 때 사용한다.

`setRespawnPoint(target)`는 대상 액터의 현재 로컬 위치·회전을 새 기준으로 교체한다. 예를 들어 checkpoint trigger의 `enter` 규칙에서 플레이어를 대상으로 설정한 뒤, 위험 요소의 접촉 규칙에서 `respawn(player)`를 실행하면 마지막으로 활성화한 checkpoint에서 다시 시작한다. 기준은 액터별로 하나만 유지하며 실행 checkpoint 저장·복원에도 포함된다. 대상은 활성 상태여야 하고 위치·회전은 해당 액터의 리스폰 허용 범위 안에 있어야 한다. 루트 액터가 바닥에 서 있을 때 물리 적분의 부동소수 오차로 Y가 `-0.00001m`까지 내려간 값은 기준점을 저장하며 0으로 정규화한다. 그보다 더 낮은 값은 거부한다.

레벨 이동 후 이미 겹친 trigger는 진입한 상태로 초기화하므로 도착 자체로 enter를 다시 발생시키지 않는다. 밖으로 나갔다가 다시 들어오면 enter가 발생하며, 도착 후 새 E 입력은 사용할 수 있다. start는 방문마다 실행한다. 반복 이동 방지를 위해 첫 시작을 제외하고 시뮬레이션 진행 0.25초 미만인 방문의 연속 전환은 16회, 실제 시간 10초 안의 전환은 32회까지 허용한다. 각각 17번째·33번째 이동에서 현재→목적 레벨과 이유를 알리고 플레이를 중단한다. 0.25초 이상 진행하면 연속 빠른 전환 수를 초기화하며, 중지·새 게임은 두 기록을 모두 지운다. 제작 데이터는 유지한다.

이벤트·행동은 위 표의 필드만 허용한다. 대상·변수 참조와 컴포넌트 요구를 저장 전에 확인한다. 시작/타이머와 연쇄 이벤트는 FIFO 큐, 규칙 배열 순서로 실행한다. 한 시뮬레이션 틱의 조건·행동·이벤트 처리 예산은 2,048이며 초과 시 원인을 포함한 오류로 플레이를 종료하고 제작 원본을 보존한다. 파일·네트워크·프로세스 API, eval, 사용자 JavaScript는 제공하지 않는다.

호스트는 같은 속성 카탈로그와 프로젝트의 사용자 타입 선언을 네이티브 편집기 및 AI 문맥에 제공한다. 내장 컴포넌트는 목록·선택·속성 폼에서 편집한다. `logicSet`은 현재 레벨의 행동 전체를 원자적으로 적용하고, `componentTypesSet`과 `componentsSet`은 프로젝트 타입 정의와 선택 엔티티의 구성 값을 revision-bound로 검증·저장한다. 이전 내장 컴포넌트 변경은 기존 `update.object` 경로를 유지한다.

OpenAI·Ollama 변경안은 `componentEdits`로 지정한 엔티티의 전체 구성, `transformEdits`로 지정한 액터의 회전·축별 크기·부모, `logic`으로 현재 레벨의 변수·규칙 전체를 제안한다. 지정하지 않은 ID의 컴포넌트·변환은 보존하며 logic=null은 기존 행동 보존이다. componentEdits의 빈 components 배열은 전체 구성 제거를 뜻한다. 새 entity는 upsert와 componentEdits를 함께 사용한다. 선언된 사용자 타입은 전체 record 값만 설정할 수 있으며 타입 정의를 만들거나 바꿀 수 없다. 모든 결과는 동일한 참조·타입·계층 검증을 통과해야 저장한다. 데이터 편집은 임의 코드 실행을 허용하지 않는다.

런타임의 변수·once 기록·표시·충돌·로컬 변환 상태는 `frame.logic`과 포탈의 `visit.logic`에 포함하며 저장 파일에는 포함하지 않는다. game 변수는 호스트가 다음 레벨 시작의 `gameState`로 전달한다. 플레이 중 상태를 보이는 읽기 전용 정보는 제작 데이터와 구분한다.
