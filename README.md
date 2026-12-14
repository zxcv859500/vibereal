# Vibereal Studio

Vibereal Studio는 한국어로 게임의 3D 장면과 동작을 만들고 시험하는 게임 제작 도구입니다. 장면과 게임 규칙을 편집하고, 플레이 모드에서 확인한 뒤 프로젝트로 저장할 수 있습니다.

## 주요 기능

- 3D 장면과 프로젝트 에셋을 편집하고 여러 레벨을 하나의 프로젝트로 관리합니다.
- 시각적 동작·상태 머신으로 게임 규칙을 구성하고, 실행 취소와 저장·복원 흐름으로 반복 작업합니다.
- 선택형 AI 보조로 장면·동작 변경안을 만들고, 검토한 뒤 적용합니다.
- 지원되는 프로젝트는 브라우저 WebGL 미리보기에서 열어 확인할 수 있습니다.

## 소스에서 실행

Go 1.26 이상이 필요합니다.

- macOS·Windows 데스크톱 개발: `go run .`
- Linux 개발: `go run . --serve`를 실행하고 터미널에 표시된 localhost 주소를 엽니다.

## 더 알아보기

- [첫 게임 완성하기: 퀘스트와 금고](docs/FIRST-GAME.ko.md)
- [사용 설명서](web/manual.html)
- [macOS에서 `.vibereal` 프로젝트 열기](docs/MACOS-PROJECTS.ko.md)
- [GAME-02 범용 체력·인벤토리 예제](docs/GAME-02-HEALTH-INVENTORY.ko.md)
- [GAME-03 퀘스트 일지 작성 예제](docs/GAME-03-QUEST-JOURNAL.ko.md)
- [제품 개요와 설계](docs/DESIGN.ko.md)
- [Cloud 개발 안내](docs/CLOUD-MIGRATION.ko.md)
- [현재 구현 상태와 플랫폼 제한](docs/REMAINING-WORK.ko.md)
- [향후 로드맵](docs/ROADMAP.ko.md)
