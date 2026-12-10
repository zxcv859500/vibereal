# GAME-03 첫 흐름: 여러 레벨의 퀘스트 일지

`examples/Generic-Health-Inventory.vibereal.json`에 Game UI 형식 3의 퀘스트 일지를 연결했다. 두 레벨이 같은 `game:questLog` 문자열 배열을 갱신하고, 공용 HUD의 텍스트 목록 바인딩이 현재 레벨의 일지를 줄바꿈으로 표시한다. UI1/2 프로젝트의 기존 화면과 버튼 동작은 그대로 읽힌다.

## 제작 데이터

- 양쪽 레벨의 `game:questLog` 선언은 같은 `array<string>` descriptor와 초기 목록을 사용한다. game-scope 변수라 레벨을 오가도 이름과 타입이 같은 하나의 값으로 이어진다.
- 치료제·열쇠·룬 수집, 금고 도착과 승리 동작에서 `append`로 기록을 더한다. 작성된 행동과 변경 내용은 `Generic-Health-Inventory.vibereal.json`의 두 Scene에서 확인할 수 있다.
- HUD의 `quest_log` 텍스트 노드는 `game:questLog`에 `type: "stringList"`로 연결된다. 변수가 아직 없을 때 표시할 문구는 JSON 문자열 배열 fallback으로 저장한다.
- 목록은 최대 8개, 항목당 120 Unicode scalar, 줄바꿈을 포함해 1024 scalar까지 표시한다. 실행 중 목록이 이 범위를 넘으면 gameplay 상태를 자르지 않고 UI fallback을 표시한다.

새 바인딩을 만들 때는 Game UI 디자이너에서 공개 `stringList` 변수를 고르고, 기본 표시값을 문자열 배열 JSON으로 입력한다. UI 형식 1/2에서 목록을 적용하면 형식 3 승격을 확인한다. 형식 3은 기존 UI2 버튼 연결을 함께 보존한다. 변수 선언 descriptor가 적용 레벨마다 다르면 저장 검증이 거절한다.

## 검증과 범위

Node 시뮬레이션은 실제 샘플의 치료·피해·아이템·레벨 이동·승리 경로에서 일지 값과 Game UI 투영 문자열이 같은지 검사한다. Goja checkpoint 통합 검사는 컴파일된 `array<string>` 게임 변수를 바꾸고 world checkpoint 뒤 새 VM에서 복원되는지 확인한다. 별도의 Go 검사는 프로젝트 저장·재열기, descriptor 일치, UI3 승격과 renderer 작업 경계의 표시 한도를 확인한다.

이 변경은 GAME-03 퀘스트 상태와 텍스트 일지의 첫 수직 흐름이다. 대화 편집, 선택 분기와 보상 authoring, 플레이어가 실제 앱에서 일지를 보는 UI/GPU 인수는 아직 남아 있다. 프로젝트 형식 13은 현재 제품 플레이·내보내기 gate에 있으며, Linux 검사는 macOS/Windows 네이티브 창·GPU·패키지 인수를 대신하지 않는다. quota-free Linux 근거와 플랫폼 제한은 [검증 요약](verification/game03-quest-journal-linux-20261210/summary.json)에 기록한다.

## 관련 파일

- [범용 체력·인벤토리 샘플](../examples/Generic-Health-Inventory.vibereal.json)
- [Game UI 계약](GAME-UI-CONTRACT.ko.md)
- [GAME-03 로드맵](ROADMAP.ko.md#게임-시스템과-장르)
