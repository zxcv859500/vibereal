# 초기 테스트 픽스처 오류 · 2026-12-04

첫 targeted 실행은 제품 경로 문제와 테스트 자료 문제를 분리했다.

- wire Version을8로 올린 뒤 Go protocol assertion과 세 JSON start fixture의 top-level `version`이7로 남아 host start validation이 거절했다. 프로토콜 테스트 기대값과 이 세 fixture만8로 수정했다. 중첩 프로젝트·씬 버전은 변경하지 않았다.
- oversized identity sidecar fixture는 map을 `json.Marshal`할 때 `json.RawMessage`의 공백이 compact되어 설정한 byte 상한을 넘지 못했다. 원래 valid request bytes 안에 공백이 든 빈 array를 직접 삽입하는 방식으로 바꿔 목적한 oversized input을 검사한다.
- studio IPC 확인은 codec section을 tagged JSON object로 검사하지 않고 raw Go JSON object로 읽으려 했다. 테스트에서 실제 `VibeCheckpointCodec.decode`를 실행해 metadata와 active/visited level identity를 확인한다.

픽스처 수정 후 enginewire·enginechild·enginehost 전체 패키지와 두 studio host integration 검사가 통과했다. 최종 로그는 [summary.json](summary.json)에 연결했다. 이 초기 실패는 제품 defect가 아니며 성공 결과를 덮어쓰지 않도록 이 파일에 남겼다.
