# NPC-02: 경비병 순찰·추적 행동

NPC-02는 데이터 기반 규칙과 상태 머신으로 경비병의 순찰, 감지, 추격, 공격, 복귀를 구성하고 실행 중 상태와 전환 이유를 확인하는 작업이다. 경로 찾기는 NPC-01의 `navigate`를 사용한다.

## 자연어 요청 예시

> 경비병은 두 지점 사이를 순찰한다. 플레이어가 8m 안에 있고 벽에 막히지 않으면 추적하고, 1.8m 안에 들어오면 0.4초마다 체력을 10 줄인다. 시야가 끊기거나 시작 지점에서 12m 넘게 멀어지면 시작 지점으로 돌아온 뒤 순찰을 다시 시작한다. 플레이어와 겹치지 않도록 공격 거리 밖에서 멈추고, 상태와 전환 조건을 실행 진단에 표시한다.

## 제작 계약

- 경비 액터에는 dynamic collider가 필요하다. `navigate`는 지지면이 있는 X/Z 목적지와 액터 원점 높이를 사용한다. 좁거나 막힌 경로는 `blocked` 상태와 실행 오류로 드러난다.
- 경비 액터에 `state` string 선택 변수와 `distance`, `visible`, `route` 변수를 둔다. 상태 변수는 `patrolA`, `patrolB`, `chase`, `attack`, `return` 상태 머신의 leaf와 맞춘다. 플레이어 체력은 플레이어 소유 변수로 둔다.
- 매 update에서 guard와 player 사이의 X/Z 거리를 계산하고, guard의 raycast가 player를 맞히는지 기록한다. 거리가 0.05m 이하이면 정규화나 나눗셈을 하지 않는다. 상태 전이는 직전 고정 틱에서 갱신한 감지값을 읽으므로 감지와 전환 사이에 최대 한 고정 틱의 지연이 있다.
- 순찰 상태는 waypoint를 번갈아 `navigate`한다. 다른 목적지를 시작하는 순찰·복귀 상태 진입에서는 `route`를 먼저 `moving`으로 써 이전 목적지의 `arrived`가 재전이를 일으키지 않게 한다. 추격 목표는 플레이어 중심과 겹치지 않도록 공격 사거리 밖의 stand-off 위치로 정한다. 공격 타이머는 시야와 사거리 조건이 모두 참일 때만 체력을 바꾼다. 시야 상실 또는 leash 초과는 home waypoint로 복귀시킨다.
- update마다 같은 목적지를 요청해도 현재 경로를 다시 계산하지 않는다. 목표가 0.5m 넘게 이동하면 0.25초 간격으로 다시 계획한다. 도착 뒤 액터가 밀려나면 같은 목표를 다시 요청해 경로를 재개할 수 있다.
- `navigation.status`는 행동 형식 18 속성이며 몸체가 있는 액터에서 `idle`, `moving`, `arrived`, `blocked`, `stopped`, `cancelled`를 읽는다. `componentTrace.navigation`에도 현재 상태가 보인다.

## 실행 중 확인

1. 먼저 벽이 없는 평평한 장면에서 순찰과 추격을 확인한다.
2. 플레이어와 경비병 사이에 충돌체 벽을 두어 raycast가 막힐 때 복귀하는지 확인한다.
3. runtime logic 진단에서 경비의 `state`, 거리·시야·경로 변수를 본다. 상태 머신 이름과 전이 이름은 `경비병 · 시야를 잃어 복귀`처럼 최근 규칙 trace에 표시되어 현재 상태와 바뀐 이유를 함께 추적할 수 있다.
4. waypoint가 벽 뒤에 있거나 지지면 높이가 다른 경우 `blocked`/경로 오류를 확인하고 목적지를 고친다. Linux 자동 회귀는 감지·벽 차단·공격 타이머·복귀를 검사하며 실제 Mac/Windows native GUI와 GPU·기기 인수는 각 환경에서 별도로 수행한다.

## 검증 범위

`tests/npc-guard.test.cjs`는 세 가지 상태 경로와 장애물 raycast를 실제 시뮬레이션으로 검사한다. 일반 규칙 UI·OS별 runtime diagnostic viewer source, AI structured-output 안내와 format-version gating도 표적 검사한다. 이 문서는 실제 원격 AI 제공자 생성이나 macOS/Windows 실기기 실행을 주장하지 않는다. Cloud Linux 명령, 원본 출력, 소스·로그 SHA-256은 [검증 요약](verification/npc02-guard-behavior-linux-20261216/summary.json)에 기록한다.
