# GAME-03 퀘스트 대화·선택·보상 예제

`examples/Generic-Health-Inventory.vibereal.json`은 여러 레벨을 오가는 퀘스트에서 대화, 선택, 보상과 문자열 일지를 한 흐름으로 보여준다. 공용 HUD와 모달 대화 화면은 두 레벨에서 같은 게임 상태를 읽는다.

## 제작 데이터

- HUD의 `quest_talk` 버튼이 공용 Game UI 런타임의 `pause` intent를 호출한다. `quest_dialogue` 모달이 움직임과 게임 입력을 막는다.
- 대화 화면에서 `questAccepted` 또는 `questDeclined`를 선택한다. 선택 전에는 두 버튼이 보이고, 결정 뒤에는 결과 문구와 `계속하기` 또는 `새 게임으로 다시 선택` 버튼만 보인다.
- 버튼 행동은 UI action 형식 7의 스칼라 변수만 변경한다. 장면의 변경 규칙이 그 값을 받아 `array<string>` 게임 변수 `questLog`에 선택 결과를 추가한다. UI action validator에는 v8 복합 변수 선언 대신 호출 가능한 스칼라 함수 시그니처만 전달하며, 함수 본문은 원래 월드 버전으로 검증된 결과를 유지한다. HUD의 typed `stringList` 바인딩은 살아 있는 장면 값에서 계속 투영된다.
- 첫 레벨 출구와 금고 승리 규칙은 `questAccepted`를 확인한다. 퀘스트를 거절하거나 아직 선택하지 않으면 두 레벨의 진행이 잠긴다.
- 금고의 보물 상자 trigger는 `rewardReady`를 켜고 상자를 숨긴다. HUD의 보상 버튼은 코인 5개를 주고 수령 가능 상태를 끈다. 장면 변경 규칙이 보상 획득과 수령을 일지에 기록한다.
- 퀘스트 일지는 UI 형식 3의 bounded `stringList` 바인딩으로 표시한다. 이 예제 경로는 시작 목표, 선택, 치료제, 열쇠, 룬, 보물 발견, 보상 수령, 승리까지 최대 8개 항목을 사용한다.

새 바인딩을 만들 때는 Game UI 디자이너에서 공개 `stringList` 변수를 고르고 기본 표시값을 문자열 배열 JSON으로 입력한다. UI 형식 1/2에서 목록을 적용하면 형식 3 승격을 확인한다. 변수 선언 descriptor가 적용 레벨마다 다르면 저장 검증이 거절한다.

## 검증과 범위

Node 시뮬레이션은 실제 샘플의 대화 열기, 모달 입력 차단, 수락·거절 분기, 일지 투영, 두 레벨 진행, 보물 수령, 코인 증가와 금고 승리를 실행한다. Go 저장소 회귀는 샘플 프로젝트를 다시 읽어 두 화면·typed string-list 상태가 유효한지 확인한다. 검증 명령과 로그, 입력 해시는 [Linux 검증 근거](verification/game03-dialogue-choice-reward-linux-20261210/summary.json)에 기록한다.

이 파일은 샘플의 참조 시나리오다. 프로젝트 형식 13은 현재 제품 플레이·내보내기 gate에 있으므로 이 샘플을 앱에서 직접 실행했다고 볼 수 없다. Linux CPU 검사는 macOS/Windows 네이티브 창·GPU·기기 인수를 대신하지 않으며, Game UI 화면의 편집기에서 작성하고 실제 앱에서 확인하는 인수는 남아 있다. GAME-03의 일반 대화·분기·보상 데이터 편집도 추가 목표다.

## 관련 파일

- [범용 체력·인벤토리 샘플](../examples/Generic-Health-Inventory.vibereal.json)
- [Game UI 계약](GAME-UI-CONTRACT.ko.md)
- [GAME-03 로드맵](ROADMAP.ko.md#게임-시스템과-장르)
