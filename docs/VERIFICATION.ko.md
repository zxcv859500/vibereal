# Vibereal Studio 배포 검증

## 1.13 대기·작업·보간 · 최종 배포 검증 · 2026년 11월 20일

검증 대상은 **1.13.0 build 14**, 같은 검토 소스의 UI helper와 세 게임 템플릿, 예제 18개다. 계약은 템플릿 2 / 프로젝트 10 / 메시 2 / UI 1 / 엔진·작업 3, 필수 기능 scene.v10/behavior.v6, 카탈로그 6/expressions 4다. 후보를 다시 만들지 않고 확인한 파일 바이트를 [공식 배포](../build/qa-timeline-release-publication-report.json)에 반영했다. 기존 1.12 전체는 build/qa-timeline-previous-release-1.12, 소스 helper/템플릿 8개는 build/qa-timeline-source-artifacts-1.12, 이전 예제 15개는 build/qa-timeline-examples-backup-1.12에 보존했다.

| 대상 | 결과와 검사 범위 |
| --- | --- |
| 자동 검사 | [최종 자동 검사](../build/qa-timeline-final-automated-resumed/report.json): 전체 Go race·vet·gameplayer, Python 계약, Node 163개 PASS. Mac 묶음/서명·3대상 내보내기의 5개 세부 검사는 SKIP 없이 통과. 기존 Go·Python 성공 증거는 동일 소스·로그 해시로 보존하고 Node 출력 집계만 수정해 TAP으로 재검사했다. |
| 호스트 파이프 | [11종](../build/qa-timeline-final-pipes-complete/report.json) PASS. 형식 10 저장/복원·원자 거부·공용만 승격·typed 대기 반환·이름 작업·보간·취소·왕복·재시작·오류 복구와 기존 기능/통신 회귀를 포함한다. 실제 1.12의 새 형식 거부·원본 보존도 확인한다. 중단 전 성공 5종, 재개 성공 4종과 필요한 ps 권한으로 검사한 마지막 2종을 구분한다. |
| 네이티브 내보내기 | [종합 보고서](../build/qa-timeline-legacy-export-resumed/report.json): 형식 9/8/7/6의 17개 파일·Mac 9시나리오 및 형식 10의 5개 파일·Mac 3시나리오 PASS. 대상별 정확한 템플릿·초기 데이터·재배치·읽기 전용·시작/왕복/재시작·오류 복구를 확인했다. Windows 산출물의 PE·payload 검사는 실제 Windows 실행과 구분한다. |
| Mac 최종 앱/게임 | [7건](../build/qa-timeline-macos/final-release-report.json) PASS: 편집기 양 GPU 2, 실제 도움말 메뉴/Command+Q 1, 시간 동작 게임 양 GPU 2, Metal 일반 창 닫기·OpenGL Command+Q 2. Apple Silicon에서 정확한 번들 UI·최종 게임을 사용했다. 두 CPU 코드/상수 섹션·strict 서명·게임 전체 번들 불변을 확인했다. 첫 Metal 탐색 시 Command+Q로 정리한 시도는 창 닫기 통과에서 제외했다. |
| Windows 최종 앱/게임 | [4군](../build/qa-timeline-windows/final-release-report.json) PASS: Windows 후보가 자신의 내장 UI를 실행한 폼/전체 자동 저장·엔진, exact 도움말/재배치 게임 파이프, 일반 종료 5경로, OpenGL. GPU poses4·vertices41784·RGB[213,182,112]. Wine x64이며 실물 Windows·ARM64·Direct3D 11 결과가 아니다. 실제 Windows 도움말 메뉴 관찰은 포함하지 않는다. |
| 예제 | [6×3 = 18개](../build/qa-timeline-examples-publication-report.json) 게시. 기존 회귀에서 15개를 재사용하고 Portal-Trail 3개를 새로 내보냈다. Portal Mac 초기 프레임·재시작·파이프 종료도 확인했으나 전체 포탈 왕복/GPU 검사는 별도다. 제작 JSON 6개와 다른 예제 자료는 보존한다. |
| 소스와 배포 | [후보 입력 223개·QA 122개](../build/qa-timeline-candidate-build-report.json), [게시](../build/qa-timeline-release-publication-report.json)의 소스용 helper 3개·템플릿 5개·배포 12개 파일/모드·CPU·서명·내장 자원 대조. 추가 Windows fixture는 별도 소스 해시로 고정했다. 재현 가능한 빌드나 공인 서명을 증명하지 않는다. |

Mac 호스트 SHA256은 `e2dccf2de492b48addf1a37a35c0ce7ffc2452fbd0088d1202ee1d0616d9410b`, Windows x64는 `33852c191a518e5f7312ad949bc55e3e43c9fc784888c83a287861ccdd00a3b5`, ARM64는 `c4eab3076d34a7eec49866f7febc2918cba005852ccbbc7643ea16d5b547b521`다. 포함된 네이티브 도움말 SHA256은 `3d8192a1b25e542ddef7397894145baa63597ca3fc251c4420c48e19059b824a`다.

초기 실패와 제외 시도를 성공에 섞지 않았다. Node spec/TAP 집계, ps 샌드박스 제한, Wine의 비동기 프레임을 고정 개수·각도로 가정한 fixture를 보완하고 같은 검사를 재실행했다. Wine 보완은 0으로 잘못 초기화하는 보간을 통과시키지 않도록 양수 각도 단언을 유지했다. 게시 복원 검사의 보고서 정리 오류도 수정 후 재검사했다. [코드 리뷰](CODE-REVIEW.ko.md)와 [기획 리뷰](PLAN-REVIEW.ko.md)가 발견·조치·독립 검토를 기록한다.

실물 Windows x64/ARM64·Intel Mac·최소 OS·Direct3D 11·IME·접근성·다중 모니터·장기 사용·실제 AI 제공자·최종 HTML 브라우저 경로는 이번 검증으로 증명하지 않는다. Apple 공증·Windows 게시자 서명도 미적용이다. 아래의 개발 검사·SKIP·미배포 기록은 해당 시점의 과거 결과다.


## 1.13 대기·작업·보간 · 개발 검증·미배포 · 2026년 11월 19일

검증 대상은 프로젝트 10·행동 6·카탈로그 6·수식 메타데이터 4의 개발 소스와 별도 QA 호스트·UI다. UI 통신 1·엔진/작업 통신 3·메시 2·템플릿 계약 2는 유지한다. **공식 배포와 포함된 helper·게임 템플릿은 아직 1.12/프로젝트 9다.** 아래 결과로 최종 1.13 패키지·게임 내보내기·모든 지원 장치의 성공을 주장하지 않는다.

| 대상 | 확인한 결과와 범위 |
| --- | --- |
| Go | [개발 핵심 보고서](../build/qa-timeline-core/report.json): 전체 race·vet·gameplayer PASS. strict 문법·정적/전이 액터 조건·형식·공용 정의·복제·저장·원자 거부·모의 제공자 검사를 포함한다. 전체 race 이후 이름 판정의 Goja 집중 검사를 다시 통과했다. localhost bind 차단의 첫 gameplayer 시도는 제외하고 권한을 갖춘 같은 명령의 재실행만 성공으로 기록한다. |
| JS | [런타임 보고서](../build/qa-timeline-runtime/report.json): 전체 Node 163개 PASS. 실행 스택·지연 반환·이벤트/인자 캡처·같은 키 교체·자기 취소·보간·작업/틱 한도·레벨 수명과 Unicode 이름을 검사했다. |
| 새 실제 호스트 경로 | [시간 행동 파이프](../build/qa-timeline-runtime/pipe-report.json): 제작·저장/자동 저장·다시 열기·undo/redo·지연 반환·교체/취소·일시 정지·레벨 왕복·같은 ID·재시작·오류 복구 PASS. 공용만 형식 10/호출 장면 8·행동 4 및 실제 1.12의 형식 10 거부·읽기 전용 원본 보존을 포함한다. |
| 기존 호스트 회귀 | [7종 파이프](../build/qa-timeline-core/pipes/report.json): 속성·공용 함수·레벨 함수·수식·기존 행동·레벨·통신 PASS. 수식 검사 첫 시도의 옛 메타데이터 기대값만 고치고 기존 제작 형식과 실행 단언을 유지해 재실행했다. |
| 개발 네이티브 UI | [Mac QA](../build/qa-timeline-macos/qa-report.json): 실제 AppKit 폼→Go 호스트·엔진, 최종 private helper의 Metal/OpenGL·정상 종료 PASS. 이전 폼 7종/통신 43건은 보고서의 앞선 스냅샷 범위다. [Windows QA](../build/qa-timeline-windows/qa-report.json)는 Wine Win32→Windows QA 호스트·엔진에서 새 필드·초안·저장/실행·공용만 승격과 기존 Studio 3종·통신 50건을 확인했다. 성공한 검사 정리 중 Wine 서버 경고가 남았으며 해결된 것으로 표시하지 않는다. 실물 Windows나 최종 내장 UI 검사와 구분한다. |
| 게임 내보내기 | [준비 기록](../build/qa-timeline-runtime/export-readiness.json): 새 스크립트 문법·읽기 리뷰와 구형 템플릿 거부 gate만 확인. 실제 내보내기·플레이어 실행은 아직 0이며 Go의 관련 5개 세부 SKIP도 미검증으로 남긴다. |
| 문서·예제 | 네이티브/HTML 도움말 1.13 안내와 Timeline-Lab 편집 자료를 개발 소스에 반영했다. 최종 호스트에 포함된 도움말과 3대상 게임은 아직 검증·게시하지 않았다. |

개발 파이프와 최신 네이티브 새 폼 검사에 사용한 Mac QA 호스트 SHA256은 `d613dfc324f0a0728ee6e8cc2b18e184d85b279b2066b3b5a42c050a28160c1b`다. 이 호스트는 제품 도움말 1.13 반영 전 빌드이며 최종 패키지가 아니다. 공식 1.12 보존 및 각 파일/로그 해시는 연결 보고서의 검사 시점을 따른다. helper·템플릿 동기화, 최종 후보·내보낸 게임, 실제 AI 제공자와 실물 Windows x64/ARM64·Intel Mac·최소 OS·Direct3D 11·접근성·IME·장기 사용은 남아 있다.


**격리 패키징 결과:** [후보 빌드 보고서](../build/qa-timeline-candidate-build-report.json)의 1.13.0 build 14·프로젝트 10 후보는 제품 입력 223개, QA 입력 122개를 물리 복사해 검토된 helper 3개와 새 게임 템플릿을 포함한다. Mac Universal·Windows x64/ARM64의 체크섬·CPU·로컬 서명·내장 UI/템플릿 일치를 확인했다. 후보 Mac 호스트 SHA256은 `e2dccf2de492b48addf1a37a35c0ce7ffc2452fbd0088d1202ee1d0616d9410b`다. 전체 후보 자동 검사·실제 내장 UI·게임 실행은 별도 진행 중이며, 원본 포함 파일과 공식 배포는 아직 1.12다.


## 1.12 액터 속성 조회 · 2026년 11월 19일

검증 대상은 **편집기 1.12.0 build 13**, 같은 검토 소스의 helper·세 플레이어 템플릿과 배포 예제 15개다. 계약은 **템플릿 2 / 프로젝트 9 / 메시 2 / UI 1 / 엔진·작업 3**, 필수 기능은 scene.v9/behavior.v5, 카탈로그 5/expressions 3이다. 별도 후보에서 아래 검사를 마친 뒤 같은 파일 바이트와 권한으로 공식 release에 게시했다. 기존 1.11 전체는 build/qa-properties-previous-release-1.11에, 이전 배포 예제 12개는 build/qa-properties-examples-backup-1.11에 보존했다. 후보 검사 당시의 보고서는 당시 공식 1.11이 변경되지 않았음을 기록하며, 이후 게시 결과는 별도 보고서로 구분한다.

| 대상 | 실행한 검사와 결과 |
| --- | --- |
| 소스·패키징 | [소스 동기화](../build/qa-properties-source-sync-report.json)로 검토한 helper 3개와 템플릿을 맞췄다. 이전 helper/템플릿은 build/qa-properties-source-artifacts-1.11에 보존했다. [후보 빌드](../build/qa-properties-candidate-build-report.json)는 루트 Go 진입점을 포함한 제품 입력 219개의 파일 집합·해시를 고정하고 Universal/PE CPU·체크섬·엄격한 로컬 서명·각 호스트의 정확한 UI/템플릿 내장을 대조했다. |
| 전체 자동 검사 | [자동 검사 보고서](../build/qa-properties-final-automated-report.json): 전체 Go race·vet·gameplayer와 템플릿 계약 3군 PASS. TestNativeExportTargets 세 대상은 skip 없이 통과했다. Node 133개의 통과 결과와 현재 소스/테스트 해시도 일치한다. OS 자격 증명 실저장·설치 Ollama 검사는 opt-in 환경 없이 건너뛰었다. |
| 속성·호환성 | 58개 ID/타입/필요 기능, strict AST·전이 조건·모든 분기 검증, 최종 로컬/월드 행렬·물리 본체 중심 속도·같은 틱 동작·단락/예산·캐시를 검사했다. 공용 정의에만 새 문법을 사용하는 프로젝트 9와 호출 장면 8/행동 4를 함께 보관하며, 프로젝트 8에 새 문법을 넣은 파일은 거부한다. [런타임 기록](../build/qa-properties-runtime/report.json) |
| 개발 네이티브 UI | [Mac](../build/qa-properties-macos/qa-report.json)과 [Windows](../build/qa-properties-windows/windows-properties-report.json)의 실제 값 트리·액터 조건·초안/취소·무효 참조·기존 폼·통신 회귀 PASS. 개발 Windows의 폼 통합은 Wine UI와 Mac QA 호스트를 연결한 범위이며, 최종 Windows 호스트 검사는 아래와 구분한다. |
| 최종 호스트 파이프 | [10개 호스트 검사](../build/qa-properties-final-pipes/report.json) PASS. 새 속성·공용/레벨 함수·수식·기존 행동·변환·에셋·레벨·일반 IPC·통신 장애를 같은 후보로 확인했다. 새 속성은 실제 1.11의 형식 9 거부와 원본 보존도 검사했다. |
| 게임 내보내기 | [4개 회귀 묶음](../build/qa-properties-export-regression-report.json)의 형식 9/8/7/6, 17개 산출물·9개 재배치 Mac 플레이어/엔진 시나리오 PASS. 속성·실제 물리·같은 ID의 다른 레벨·포탈 왕복·재시작·공용 정의만 형식 9·오류 복구·읽기 전용을 확인했다. 각 시나리오의 대상별 초기 게임 데이터와 현재 템플릿의 정확한 바이트도 대조했다. 속성·공용·함수 게임은 전체 번들 파일 불변, 수식 게임은 game.json 불변과 실행 전후 strict 서명을 확인했다. |
| 최종 Mac UI·게임 | [최종 Mac 보고서](../build/qa-properties-macos/final-release-report.json): 후보 호스트와 그 번들 UI의 Metal/OpenGL 세션 2건, 실제 도움말 메뉴·Command+Q 1건, Property-Lab 게임 양 GPU smoke 2건·일반 창 닫기/Command+Q 2건, 총 7건 exit0 PASS. 앱 도움말 전체 원문과 속성 안내 13문단이 소스·검사 자료와 일치한다. Apple Silicon에서 실행했고, QA helper와 StudioUI/GameUI의 두 CPU 파일 섹션 64개 일치·strict deep/all-architectures 서명·game.json 불변도 확인했다. |
| 최종 Windows UI·게임 | [최종 Windows 보고서](../build/qa-properties-windows/final-release-report.json)의 4범주 PASS: 실제 후보 Windows 호스트→자신의 내장 UI→엔진에서 속성 폼 저장/실행과 전체 자동 저장 대조, exact 1.12 도움말·재배치 속성 실험실 파이프, 실제 호스트의 정상 종료 5경로, 게임 OpenGL이다. OpenGL은 oktrue·poses4·vertices40764·RGB[213,182,112]를 확인했다. Wine x64 결과이며 실제 Windows·ARM64 실행·Direct3D 11과 구분한다. 이전 통신 48건+오류창 2건은 같은 O2 helper의 별도 QA 결과다. |
| AI 변경안 | 기존 AI 변경안 경로의 새 property·필요 기능·공용 정의 보존과 검증을 모의 전송으로 검사했다. 전체 Go 검사 통과는 실제 API 키·외부 네트워크·제공자별 모델 생성 성공의 증거가 아니다. |
| 예제 게시 | [예제 게시 기록](../build/qa-properties-final-examples-report.json): Portal-Trail·Expression-Lab·Function-Workshop·Shared-Workshop·Property-Lab의 Mac ZIP/Windows x64/ARM64, 총 15개를 같은 템플릿으로 게시했다. 검증한 기존 회귀 산출물 12개를 재사용하고 관문 예제 3개를 새로 내보냈다. 다섯 제작 JSON은 불변이다. 지정한 파일 집합·해시·권한·서명·초기 데이터·현재 PE/Mac 템플릿을 대조하고 이전 12개를 보존했다. |
| 게시·배포 일치 | [공식 게시 기록](../build/qa-properties-release-publication-report.json): 전체 후보 파일과 실제 검사에 쓴 Mac/Windows 실행 파일·검증 보고서 해시, 제품 입력 219개, 교체 전후 파일 바이트·권한·CPU·서명·내장 UI/세 템플릿/계약을 확인했다. 재현 가능한 빌드나 공인 배포 서명을 증명하는 검사는 아니다. |

최종 Mac 호스트 SHA256은 `6b67774ff0625c9d6adfb523e00b84b2081e1e355c852c09737940e9c46d8ca8`, Windows x64는 `e7f4c0b2b8ad12af8f895db51dbfa6de736661e502373d2eec126549f9c8b527`, 내장 도움말은 `6dfc15c6faf30f7d210ac414d9e7ccf0883ba9e97ecf4cf80eb309b2cf4dbe63`이다. [배포 체크섬](../release/SHA256SUMS.txt)과 예제 게시 기록이 전체 파일을 식별한다.

게시 스크립트는 작성자 외 검토자가 검토했다. [배포 복원 검사](../build/qa-properties-windows/publication-rollback-review.json)의 성공 1경로·실패 4경로와 [예제 복원 검사](../build/qa-properties-final-examples-rollback-report.json)의 교체 전 15지점·검증 후·보고서 기록 실패 및 성공을 격리된 임시 자료에서 확인했다. 제품 입력 누락·정리/권한 복원·교체 후 실패의 복원 범위 발견을 반영하고 같은 경로로 재검사했다. 실제 게시와 임시 실패 주입을 구분하며, 검토 내용은 [코드 리뷰](CODE-REVIEW.ko.md)·[기획 리뷰](PLAN-REVIEW.ko.md)를 따른다.

성공 집계에서 제외한 시도도 남겼다. gameplayer 단위 검사에서 샌드박스가 httptest의 로컬 포트 바인딩을 막았고, 같은 명령을 허용된 환경에서 다시 실행해 전체 통과했다. Mac 게임 일반 종료의 첫 시도는 CUA의 바깥 앱 경로 선택이 지연되어 검사 도구의 600초 한도가 만료됐으며, 다른 시도도 전체 화면 관찰 중 같은 한도가 만료됐다. 이 두 실행의 호스트 종료/연결 오류 화면은 정상 종료 성공이 아니다. 잔여 창을 정리한 뒤 새 실행에서 창 닫기와 Command+Q를 각각 수행한 결과만 위 7건에 포함했다. 전체 화면 반복 전환의 안정성을 확인한 결과로 사용하지 않는다.

실제 Windows x64/ARM64·Intel Mac·최소 OS·Direct3D 11·IME·접근성·다중 모니터·전체 화면 반복 전환·장기 사용·실제 AI 제공자·최종 HTML 브라우저/Worker 경로는 미확인이다. 이번 Windows 최종 로그에 Wine 서버 오류가 없었더라도 과거 Wine 경고의 원인이 해결됐다고 판단하지 않는다. 로컬 서명은 Apple 공증이나 Windows 게시자 서명이 아니다. 속성 쓰기·힘/충격량·생성/삭제·프리팹·대기/보간은 이번 기능에 포함하지 않으며 CORE-03·PHYS-03은 진행 중으로 유지한다. 아래 기록은 각 과거 버전의 당시 결과다.

## 1.11 프로젝트 공용 함수 · 2026년 11월 19일

검증 대상은 **편집기 1.11.0 build12**, 같은 소스/UI를 포함한 세 게임 템플릿과 예제 12개다. 계약은 **템플릿 2 / 프로젝트 8 / 메시 2 / UI1 / 엔진·작업 3**, 필수 UI 기능은 scene.v8/behavior.v4, 카탈로그 4/expressions2다. 별도 후보에서 아래 검사를 수행한 뒤 같은 파일 바이트와 권한으로 공식 release에 게시했다. 기존 1.10 전체는 build/qa-project-functions-previous-release-1.10에 보존했다.

| 대상 | 실행한 검사와 결과 |
| --- | --- |
| 자동 검사 | Node 119개, 전체 Go race·vet·gameplayer, 템플릿 계약 3개 테스트군 PASS. 새 형식 8 템플릿을 포함한 race 검사에서 TestNativeExportTargets 세 대상은 skip 없이 통과했다. OS 자격 증명 실저장·설치 Ollama opt-in만 환경 조건 없이 건너뛰었다. |
| 중앙 정의·저장·실행 | 레벨/공용 ID 분리·명시 인자/독립 지역값·actor 충돌 요구 전파·공통 깊이 8/틱 2048 예산·terminal, 미호출 본문/모든 갈래/모든 레벨 검증, 형식 8 필수배열·빈 폼 무승격·사용처·깊은 복사·원자 저장/자동 저장/undo/redo PASS. |
| 최종 호스트 9종 | project_functions_pipe·functions_pipe·expressions_pipe·behavior_pipe·transforms_pipe·asset_library·levels_pipe·native_pipe·desktop_transport PASS. 저장·레벨 왕복·E 유지·재시작·오류 복구·소유 자식 회수·원본 보존을 검사했다. [최종 호스트 기록](../build/qa-project-functions-final-pipes/report.json) |
| 공용 파이프·구버전 | 중앙 변경이 두 레벨에 전파되고 비활성 레벨 이름만 바뀌어도 오래된 초안을 거부한다. play/stop은 authoring revision을 바꾸지 않는다. 실제 1.10의 형식 8 거부와 원본 보존, 자동 저장 재개를 확인했다. [공용 함수 기록](../build/qa-project-functions-pipe-report.json) |
| Mac 개발 UI | 실제 AppKit/production BehaviorEditing의 범위·사용처·복제·자식 적용·거부 초안·새revision 승인, nil/no-op/shared-only 저장/undo·기존 explicit logic 보존 PASS. 정확 512KiB/+1·UI3MiB/+1, 기존 폼/전체Studio·통신 43건·최종 QA helper 양GPU 실행 범위를 구분했다. [개발 UI 기록](../build/qa-project-functions-macos/report.json) |
| 최종 Mac UI·게임 | 편집기 Metal/OpenGL 2건, 실제 도움말 메뉴·전체 원문/공용 12문단 확인·Command+Q 1건, Shared-Workshop 게임 양GPU smoke 2건·일반 종료 2건 모두 exit0 PASS. Apple Silicon에서 실행했다. QA helper와 StudioUI/GameUI의 두 CPU 파일 섹션 64개 일치, strict deep/all-architectures 서명과 game.json 불변도 확인했다. [최종 Mac 기록](../build/qa-project-functions-macos/final-release-report.json) |
| Windows 개발 UI | Wine 실제 Win32 Manager 및 O2 전체Studio→호스트→엔진에서 중앙 99/local3·사용처·한도·거부/재시도·새revision·nil/no-op/shared-only/undo·redo PASS. 기존 3종UI/통신 48+오류화면 2건은 nil-ack 변경 직전O2의 불변 영역 검사임을 별도로 기록했다. [개발 Windows 기록](../build/qa-project-functions-windows/windows-project-functions-report.json) |
| 최종 Windows UI·게임 | 실제 Windows 호스트가 추출한 정확한 내장 helper의 Manager→저장→엔진 local3/shared99·일반 창 닫기/host exit0 PASS. exact1.11 도움말, 재배치 Shared-Workshop 공용 함수·두 문·왕복·E 유지·재시작·읽기 전용·초기payload 불변, 실제 호스트의 편집기/게임 정상 종료 5경로 PASS. 게임 OpenGL은 oktrue·poses3·vertices40728·RGB[213,182,112]. Wine x64 결과이며 실기기 Windows/ARM64 실행과 구분한다. [최종 Windows 기록](../build/qa-project-functions-windows/final-release-report.json) |
| 공용·기존 형식 게임 내보내기 | 형식 8의 Shared-Workshop3대상 및 중앙초기값 10/재귀오류복구 Mac, 기존 형식 7 함수 3대상+오류복구 Mac, 형식 6 수식 3대상을 검사했다. 중앙 정의의 별도 저장·대상별 데이터/CPU·Mac 재배치 실제 플레이·왕복·재시작·읽기 전용을 검사했다. 공용·함수 게임은 전체 번들 파일 불변, 수식 게임은 game.json 불변과 실행 전후 strict서명을 확인했다. 전 예제의 PE exacttemplate은 아래 게시 검사에서 별도로 대조했다. 기존 프로젝트 형식을 올리지 않는다. [공용](../build/qa-project-functions-final-export/project-functions-export-report.json) · [함수](../build/qa-project-functions-legacy-functions-export/functions-export-report.json) · [수식](../build/qa-project-functions-legacy-expression-export/expressions-export-report.json) |
| 예제 게시 | Portal-Trail·Expression-Lab·Function-Workshop·Shared-Workshop의 Mac ZIP/Windows x64/ARM64 총 12개를 같은 템플릿으로 게시했다. 원본JSON4개는 불변이다. 고정host/help·기존destination해시·정확 12대상·통과한export보고서·PE/Mac코드와서명을 대조하고 각 파일을 원자 교체했다. 게시 스크립트는 독립 검토했다. [예제 게시 기록](../build/qa-project-functions-final-examples-report.json) |
| AI 변경안 | 모의 OpenAI/Ollama3개 검사군/6경로 일반·race PASS. 별도 library/usage·schema4, 다른 레벨 오류의 제한된 재시도, desktop.finish→한commit/자동저장/undo/redo 및 테마만 변경 시 공용 보존을 검사했다. RoundTripper 모의이며 실제 키·제공자·네트워크·모델 생성 성공이 아니다. |
| 용량·인코딩 | 공용 32/33·512KiB/+1·scene+library3MiB/+1, Mac 특수문자 golden524288바이트와 Go 인코더를 대조했다. 잘못된 UTF-8·중복키·짝 없는 surrogate 거부와 수치 표기/정밀도 보존 PASS. pipe 전용 인코더이며 HTML 내보내기의 안전한 escape는 유지한다. |
| 배포·소스 일치 | 후보→복사 staging→공식 release에서 버전·12개 파일 바이트/권한·SHA256·CPU·서명·내장UI/세템플릿/계약을 대조했다. 제품 소스/리소스/도구 212개 해시는 후보 이후 불변이다. 재현 가능한 빌드나 공인 서명을 증명하는 검사는 아니다. [게시/일치 기록](../build/qa-project-functions-release-publication-report.json) |

최종 Mac 호스트 SHA256은 `4edb4f69810519d2716ce6d864af1dafe20047edc15f1ded7b57e02b83369716`, Windows x64는 `d7b04b503e3536132e3f857d8e95f1bb89ee02d093d582e3fec6560852432111`, 내장 도움말은 `b30fc03d7e66d5fd6cdb3cd90a259ad8532edcf6a31d6cd452062bdde499fa11`이다. [배포 파일 체크섬](../release/SHA256SUMS.txt)과 예제 게시 기록이 전체 파일을 식별한다.

초기 실패는 제품과 테스트 경계를 구분했다. 이전 catalog3/engine2 fixture 기대값, 임시 Go 진단 자료 두 main의 패키지 충돌, Windows 새 fixture의 허용되지 않는 Level.name·빈assets 직렬화·player state의 작성 메타데이터 가정을 수정하고 같은 경로로 재검사했다. 실제 UI의 정상 초기 로딩 결함으로 추정하지 않는다. 발견과 독립 재검토는 [코드 리뷰](CODE-REVIEW.ko.md)·[기획 리뷰](PLAN-REVIEW.ko.md)에 기록했다.

실제 Windows x64/ARM64·Intel Mac·최소 OS·이번 D3D11·IME·다중 모니터·접근성·장기 사용, 실제 AI 제공자와 최종 HTML 브라우저/Worker는 미확인이다. Apple 공증·Windows 게시자 서명은 미적용이며, 과거 Wine 서버 경고의 원인도 이번 별도 성공만으로 해결 처리하지 않는다. 아래는 과거 버전의 당시 결과다.

## 1.10 동적 행동과 재사용 함수 · 2026년 11월 17일

검증 대상은 **편집기 1.10.0 build 11**과 검토된 같은 helper를 포함한 Mac Universal·Windows x64/ARM64 게임 템플릿이다. 계약은 **2 / 프로젝트 7 / 메시 2 / UI 1 / 엔진·작업 2**, 필수 UI 기능은 scene.v7/behavior.v3, 카탈로그는 3/expressions 2다. 개발 중의 helper·템플릿 불일치를 해소하고 최종 파일을 기준으로 아래 검사를 수행했다. 실제 하드웨어·공인 서명·실제 모델 생성의 미확인은 별도로 남긴다.

| 대상 | 실행한 검사와 결과 |
| --- | --- |
| 자동 검사 | Node 108개, 전체 Go race·vet·gameplayer, Python 템플릿 계약 3개 테스트군 PASS. 최종 형식 7 템플릿을 포함한 전체 race 검사에서 TestNativeExportTargets의 세 대상은 skip 없이 통과했다. OS 자격 증명 실저장과 설치된 Ollama opt-in 검사는 해당 환경 없이 건너뛰었다. |
| 함수 검증·실행 | 함수 32/33·타입 인자/local·actor 충돌 요구 전파·이벤트 격리·named args·모든 정상 경로 반환, 블록/호출 깊이 8/9·행동 128/129·공통 처리 예산, 직접240/계산160·XYZ 사전 검증, 호출별 지역값·FIFO·return/terminal을 확인했다. 오류 경로에 규칙·함수·인자/지역값/결과 위치를 포함한다. |
| 최종 7개 호스트 통합 | native_pipe·behavior_pipe·expressions_pipe·functions_pipe·transforms_pipe·asset_library·levels_pipe PASS. 첫 native_pipe는 sandbox의 ps 금지로 중단됐고 소유 자식 확인/정지 권한을 갖춘 같은 검사에서 저장·중지·강제 종료/복구·watchdog을 통과했다. [실행 기록](../build/qa-functions-final-pipes/report.json) |
| 함수 파이프·구버전 | 무효 logicSet 15건 원본 보존, 두 문·재귀15·왕복·E 유지·재시작, 이름/인자 순서 변경·undo/redo·자동 저장 재개와 6개 VM 오류 복구를 검사했다. 실제 1.9는 형식 7을, 실제 1.8은 형식 6을 원본 변경 없이 거부했다. |
| Mac 네이티브 폼 | 함수 신규 작성·타입/참조·개수/깊이/Unicode 경계, 기존 컴포넌트·수식·전체 Studio 양 GPU·통신 43건·오류/종료 12건 PASS. Universal O2 helper의 현재 소스/CPU/서명과 실제 호스트 연결을 확인했다. [개발 UI 보고서](../build/qa-functions-macos/report.json) |
| 최종 Mac 앱 | 실제 최종 호스트+번들 UI의 Metal/OpenGL 세션 2건, 앱 도움말의 1.10 제목·함수 10문단과 Command+Q 종료 1건, Workshop 게임 양 GPU 픽셀/라이브 프레임 2건과 일반 창 닫기/Command+Q 종료 2건, 총 7건 exit0 PASS. UI의 두 CPU 코드/상수 섹션·엄격 서명·game.json 불변도 확인했다. [최종 Mac 보고서](../build/qa-functions-macos/final-release-report.json) |
| Windows 네이티브 폼·통신 | 최종 O2 후보로 함수 신규 작성/typed 인자/local/분기/반환/호출·독립 지역값·실제 pose/충돌, Unicode·초안/취소·stale 보호·기존 Studio와 Win32 통신 48건+오류창 2건 PASS. 제품/테스트 독립 리뷰의 발견을 반영하고 같은 경로로 재검사했다. [개발 UI 보고서](../build/qa-functions-windows/windows-functions-report.json) |
| 최종 Windows 호스트·게임 | 실제 Windows 호스트+공식 O2 helper Manager→엔진 함수 통합, exact 1.10 도움말, 재배치 Workshop의 함수/왕복/held E/terminal/재시작/readonly/해시 불변 PASS. 실제 호스트가 내장 UI를 여는 일반 종료 5건은 모두 exit0이며 게임 OpenGL은 RGB `[213,182,112]`·poses4·vertices40764·oktrue였다. [최종 Windows 보고서](../build/qa-functions-windows/final-release-report.json) |
| 함수·기존 수식 내보내기 | Workshop 세 대상+Recovery Mac, Expression 세 대상을 내보내고 PE/데이터·Mac 재배치 player-pipe를 검사했다. 함수 재사용·재귀·변수 수명·왕복·재시작·깊이 오류 후 같은 프로세스 복구, 제작 명령 거부·전체 번들 파일 불변·엄격 서명 전후 PASS. 기존 형식 6은 자동 승격되지 않는다. [함수](../build/qa-functions-final-export/functions-export-report.json) · [수식](../build/qa-functions-expression-export/expressions-export-report.json) |
| 예제 게시 | Portal-Trail·Expression-Lab·Function-Workshop의 Mac ZIP·Windows x64/ARM64 EXE 총 9개를 최종 템플릿으로 맞췄다. 세 제작 JSON은 불변이다. PE 실행부와 템플릿 바이트, Mac 두 CPU 코드/데이터 섹션·GameUI·strict 서명·프로젝트/시작 레벨과 해시를 검증한 뒤 명시된 파일만 개별 원자 교체했다. 게시 스크립트는 작성자 외 검토했다. [검증/게시 기록](../build/qa-functions-final-examples-report.json) |
| AI 변경안 | 모의 OpenAI 정상 응답과 Ollama 잘못된 함수 참조 거부 후 재시도, 재귀 스키마·최종 검증·형식 승격·원본 불변 PASS. 실제 API 키·네트워크 요청·모델 생성 성공을 검사한 것은 아니다. |
| 배포 일치 | release 3개·템플릿/계약 4개 SHA-256, 앱/ZIP 바이트·권한·1.10.0/build11·엄격 중첩 로컬 서명, Universal/PE CPU와 내장 UI·세 템플릿/계약 일치 PASS. [배포 검사 로그](../build/qa-functions-release-verify.log) |

최종 Mac 호스트 SHA-256은 `7ff40dffb1d4003431a4d8407e6d3d6ade6e5cf21e42e5c2b87997fe587d0697`, 실제 앱 도움말은 `d24fc8d66ac09444fbc85db9f2724c729ebc50583e7a2e0359b484708318d0bf`다. Windows 최종 호스트는 `c1a5a0f7f6817ecb8cc2a9f9fe2c7603eafec3fc9db2f0933ac43bdc12a5af50`다. 배포 파일의 전체 체크섬은 release/SHA256SUMS.txt, 예제는 위 게시 보고서를 따른다.

Windows 최종 Manager 중계는 단언과 종료 코드가 모두 성공했지만 **Wine 서버가 비정상 종료했다는 진단 1회**가 남았다. 이전 1.9와 같은 진단이며 원인은 미확정이다. 별도 실제 호스트 종료 5건·게임 파이프·OpenGL에는 해당 진단이 없었다. 이를 제품 또는 Wine 문제로 확정하거나 해결 완료로 표시하지 않는다.

실제 Windows x64/ARM64·Intel Mac·최소 OS·D3D11·IME·다중 모니터·접근성·장기 사용, 실제 AI 제공자와 최종 HTML 브라우저/Worker는 미확인이다. Apple 공증·Windows 게시자 서명은 미적용이다. 아래 1.9 기록은 당시 결과로 보존한다.

## 1.9 값·수식과 이벤트 데이터 · 2026년 11월 17일

검증 대상은 **편집기 1.9.0 build 10**과 같은 최종 helper를 포함한 Mac Universal·Windows x64·ARM64 플레이어 템플릿이다. 템플릿 계약은 **2 / 프로젝트 6 / 메시 2 / UI 통신 1 / 엔진·작업 통신 2**이며 필수 UI 기능은 scene.v6/behavior.v2다. 아래에서 개발 QA와 최종 배포 실행, 교차 빌드·형식 검사를 구분한다. 네이티브 도움말 누락을 보완한 뒤 템플릿과 편집기를 다시 만든 최종 파일을 기준으로 한다.

| 대상 | 실행한 확인과 결과 |
| --- | --- |
| 전체 자동 검사 | Node 93/93, 전체 `go test -race -count=1 -v ./...`, `go vet ./...`, `go test -tags gameplayer -count=1 ./...` 통과. Python 템플릿 계약 3개 테스트군도 통과했다. 최신 프로젝트 6 템플릿을 포함한 전체 race 검사에서 `TestNativeExportTargets` 세 대상은 skip 없이 실행했다. OS 자격 증명 실저장과 설치된 Ollama의 opt-in 검사는 환경 조건이 없어 건너뛰었다. |
| 값 검증·호환성 | 엄격한 AST 필드·중복/대소문자/null·잘못된 참조/타입/문맥, 깊이 8/9·노드 64/65·신호 32/33, 직접 상태 상수와 동적 비교·대입, 중간 수치/문자열 한도·단락 평가·실행 예산을 검사했다. 행동 1 보존, 행동 2의 빈 signals 직렬화와 형식 6 자동 저장 재개를 확인했다. 실제 구 1.8 실행 파일은 형식 6을 원본 변경 없이 거부했다. |
| 최종 호스트의 수식·신호 | `expressions_pipe.py --legacy` 통과. 수식 실험실의 잘못된 입력 13건·원본 보존, 변수 참조·중첩 수식·change old/new·발생 시 payload 캡처, 레벨 왕복·E 유지 억제·재시작·undo/redo·자동 저장 재개를 검사했다. 0 나누기·중간값 초과·잘못된 clamp·상태 결과·수식 예산의 5개 실행 오류에서 플레이만 중단하고 수정 후 복구했다. |
| 최종 기존 편집 흐름 | `native_pipe.py`, `behavior_pipe.py`, `transforms_pipe.py`, `asset_library.py`, `levels_pipe.py` 모두 통과했다. 저장·재열기·undo/redo·에셋 공유/교체/삭제·기존 변환/행동·레벨 포탈 왕복·실제 소유 엔진의 정지/강제 종료/회수와 재시작을 확인했다. |
| 실제 Mac 네이티브 폼 | AppKit 컨트롤의 숫자/참·거짓/문자열 중첩 수식, 트리 재열기·부분/전체 취소, 목적 변수 변경 시 기존 상수 보존, 빈 문자열 payload, 무효 문맥·선언 변경·호스트 거절 초안 보존을 검사했다. 실제 Go 저장과 엔진에서 delta=-3/total=27을 확인했다. 공식 universal helper는 QA helper와 SHA가 같고 소스 해시도 일치한다. |
| 최종 Mac 네이티브 UI·GPU·종료 | Apple Silicon에서 최종 편집기 호스트+번들 UI의 Metal/OpenGL, 최종 게임의 Metal/OpenGL smoke, 전체 앱의 실제 Metal smoke를 통과했다. 편집기 OpenGL의 일반 Command+Q와 게임의 양 GPU 일반 창 닫기까지 성공 8건 모두 exit 0이다. 실제 GPU 픽셀·라이브 프레임·백엔드 이름을 확인했으며 게임 수식·E·왕복 의미 검사는 별도 파이프 검사로 수행했다. |
| 실제 앱 도움말 | 최종 Mac 앱에서 도움말→사용 설명서를 열어 1.9 제목과 수식·타입 신호·빈 문자열·Windows 노드 적용/취소·enum 경계·복사 변수 수명을 네이티브 문서 창에서 확인했다. 최종 호스트가 보낸 본문도 소스 native-help.ko.txt와 완전히 일치했다. |
| 실제 Windows 네이티브 폼 | Wine의 실제 Win32 수식 모달 9건과 타입/enum/문맥/깊이/노드/기존 형식 경계를 통과했다. 최종 Windows Go 호스트와 공식 O2 helper의 Manager 통합에서 조건의 변수 RHS, 중첩 계산 재열기, old/new→typed emit→payload, 빈 문자열, 타입 불일치 차단·복구, 호스트 거절 후 같은 초안 재전송, 형식 6 저장과 실제 엔진 a=16/total=13을 확인했다. Mac Go QA adapter 결과와 구분한다. |
| 최종 세 대상 내보내기와 Mac 게임 | `expressions_export.py` 통과. 형식 6 AST/signals와 초기값, Windows x64/ARM64 PE·데이터 해시, Mac Universal 구조를 검사했다. 제작 폴더를 지우고 게임을 한글 경로로 재배치한 뒤 실제 arm64 플레이어에서 캡처 값·왕복·재시작·읽기 전용과 초기값 불변을 확인했다. 실행 전후 엄격 중첩 로컬 서명도 통과했다. |
| 최종 Windows 게임 | 실제 최종 Windows 호스트의 도움말 내용이 소스 native-help.ko.txt 및 1.9 제목과 일치했다. 재배치한 Expression-Lab EXE의 Windows 플레이어·엔진을 Wine에서 실행해 old/new·타입 신호·E 누름/유지·레벨 왕복·범위별 값·재시작·제작 명령 거부를 확인했다. 실행 전후 EXE와 내장 프로젝트 해시는 불변이다. |
| Windows 실제 앱 종료·GPU | 최종 Windows 호스트가 내장 UI를 실제 Win32 파이프로 여는 편집기 초기/준비 완료/플레이 후 종료와 게임 초기/첫 프레임 후 종료, 5개 경로 모두 host/UI exit 0이었다. 최종 수식 실험실 게임의 Wine OpenGL 창은 3개 이상 라이브 프레임·vertices 40,818·poses 3·GPU RGB `[213,182,112]`·exit 0으로 통과했다. 중계 fixture와 별도 경로이며 실제 Windows 하드웨어 검증은 아니다. |
| Windows 통신 | 최종 기능 협상 scene.v6/behavior.v2를 사용한 Win32 CreatePipe 전송 harness 48건을 한 번의 전체 실행으로 통과했다. 공식 helper의 편집기/게임 오류 화면 2건도 통과했다. FIFO E 입력·heartbeat·크기/큐/해독 메시 예산·엄격한 메시지·취소 경합·부분 시작 정리·EOF 종료를 포함한다. |
| 예제 파일 | 최종 편집기에서 두 섬의 관문·수식 실험실 각각 Mac ZIP·Windows x64/ARM64 EXE를 생성했다. 후보 파일 검증 후 지정한 6개만 게시했고 두 제작 JSON은 바이트 불변이다. Windows 실행 부분과 최종 템플릿의 정확한 바이트 일치, Mac Game의 양 CPU 코드/데이터 섹션 및 GameUI 바이트 일치, 프로젝트 데이터·시작 레벨·Universal 구조·엄격 중첩 서명을 확인했다. 게시 스크립트는 작성자 외 Mac 담당자가 검토했다. |
| AI 변경안 | OpenAI/Ollama 요청 생성·재귀 스키마·응답 검증·원본 불변·새 형식 적용을 모의 전송으로 검사했다. OpenAI는 정상 응답 한 번, Ollama는 잘못된 참조를 포함한 첫 응답 거부 후 검증 오류를 전달해 재시도하는 경로다. API 키와 실제 네트워크 요청은 사용하지 않았다. 실제 모델의 지원 여부·생성 성공 검사가 아니다. |
| 배포 일치 | `tools/verify_release.py` 전체 통과. 릴리스 3개·템플릿/계약 4개의 SHA256, 앱/ZIP 내용·권한, 1.9.0/build 10, Mac 엄격 중첩 로컬 서명, CPU와 내장 UI·세 템플릿/계약을 대조했다. Mac helper의 코드·상수·데이터 섹션과 Windows 두 CPU의 최신 UI가 호스트·플레이어에 일치한다. |

최종 파일 해시는 [릴리스 체크섬](../release/SHA256SUMS.txt)에 있고, 최종 Mac 호스트는 `d628621f2848648c8d3d28130424d914fb9dcb1c6554de148746d8681380b7aa`다. [전체 Go race 로그](../build/qa-expressions-final-go-race.log), [gameplayer 검사](../build/qa-expressions-gameplayer.log), [배포 일치 검사](../build/qa-expressions-release-verify.log), [최종 수식 게임 보고서](../build/qa-expressions-final-export/expressions-export-report.json), [Mac 개발 폼 보고서](../build/qa-expressions-macos/report.json), [Windows 개발 폼 보고서](../build/qa-expressions-windows/windows-expressions-report.json), [Windows 최종 배포 보고서](../build/qa-expressions-windows/final-release-report.json)에 실행 범위와 자료를 남긴다.

[최종 통합 회귀 보고서](../build/qa-expressions-final-report.json)는 수식·내보내기를 포함한 7개 회귀의 명령·로그·해시를 묶는다. [예제 6개 검사 보고서](../build/qa-expressions-final-examples-report.json)는 각 출력 해시와 원본 JSON 불변·템플릿/서명 대조를 기록한다. 네이티브 폼과 기존 흐름의 검사는 최종 배포 파일의 검사를 보완하며 미확인 하드웨어 성공을 뜻하지 않는다.

[Mac 최종 배포 보고서](../build/qa-expressions-macos/final-release-report.json)에는 성공 8건·실제 도움말·원본 게임 데이터 불변과 양 CPU의 64개 파일 기반 섹션 대조를 기록했다. 처음 도움말을 읽은 세션은 CUA 최초 연결 지연 뒤 테스트의 300초 watchdog에 걸렸으므로 정상 종료 성공으로 세지 않았다. 새 세션에서 도움말과 일반 종료를 다시 확인했다. smoke의 자체 임시 설정 또는 호스트/UI 설정 불일치로 Metal이 선택된 시도도 OpenGL 성공으로 세지 않고, 호스트 설정과 UI 백엔드를 맞춘 최종 경로에서 실제 이름·픽셀·프레임을 확인했다. 제품 수정은 필요하지 않았다.

최종 Windows Manager 중계 검사도 exit 0·IPC/호스트 정리 확인과 함께 **`wineserver crashed` 진단 한 줄**을 남겼다. 1.8에서 보였던 경고가 해결됐다고 표시하지 않으며 제품·중계 도구·Wine 중 원인은 확정하지 않았다. 이후 실제 앱 종료·게임 파이프·GPU 검사는 해당 진단 없이 통과했다. 테스트가 UI와 호스트를 중계하거나 fixture를 강제 정리한 경로는 실제 호스트가 내장 UI를 여는 일반 종료 검사와 구분한다. 이 경고의 깨끗한 환경 재현은 QA-02·03에 남긴다. GPU 검사 도구가 `OpenGL`로 기대한 문자열은 실제 출력 계약의 소문자 `opengl`로 고쳤으며 별도 실행 담당자가 계약과 원본 로그를 대조했다. 제품 패치는 없었다.

**미확인/미적용:** 실제 Windows x64·Windows ARM64·Intel Mac, 이번 Direct3D 11·실제 드라이버·IME·접근성·다중 모니터·장시간 부하, macOS 12 최소 버전 실행은 미확인이다. ARM64 Windows·Intel Mac은 교차 빌드·파일/리소스 검사 범위이고 실제 Mac 실행은 Apple Silicon macOS 27.2.1이다. Apple 공증·Windows 게시자 서명, 실제 AI 제공자 호출·최종 HTML 브라우저/Web Worker 실행은 수행하지 않았다. 이전 1.7 Wine D3D11 실패 기록은 아래에 유지한다.


## 1.8 통신 보호와 연결 수명 · 2026년 11월 17일

검증 대상은 **편집기 1.8.0 build 9**와 같은 최종 helper를 포함한 Mac Universal·Windows x64·ARM64 플레이어 템플릿이다. 템플릿 계약은 **2 / 프로젝트 5 / 메시 2 / UI 통신 1 / 엔진·작업 통신 2**다. 개발 중 소스와 구 템플릿의 불일치는 세 템플릿과 편집기를 함께 재패키징해 해소했다. 아래 실제 실행·교차 빌드·형식 검사와 미확인 환경을 구분한다.

| 대상 | 실행한 확인과 결과 |
| --- | --- |
| 전체 자동 검사 | Node 79/79, 전체 `go test -race -count=1 -v ./...`, `go vet ./...`, `go test -tags gameplayer -count=1 ./...` 통과. 템플릿 계약 Python 3개 테스트군도 통과했다. `TestNativeExportTargets`의 세 대상과 Mac archive/signature 검사는 skip 없이 실행했다. OS 자격 증명 저장소와 설치된 Ollama의 opt-in 검사 2개는 환경 조건이 없어 건너뛰었다. |
| 최종 호스트 통신 | 최종 Mac 배포 실행 파일로 `desktop_transport.py`의 16개 장애 시나리오 통과. 협상 전 명령·버전/역할/기능 불일치·재전송/다른 세션·초과/부분/미완성 입력·무응답·JSON 복구·중복 키·출력 정체·초기 준비 중 quit·닫힌 stdout을 포함한다. 마지막 정상 종료의 큐 폐기/진행 중 한 줄 보존도 독립 리뷰와 race 검사로 확인했다. |
| 기존 편집기 흐름 | 최종 호스트의 `native_pipe.py`, `behavior_pipe.py`, `transforms_pipe.py`, `asset_library.py`, `levels_pipe.py` 통과. 저장·재열기·자동 저장·undo/redo·잘못된 변경의 원본 보존, 공용 에셋·변환·행동·레벨 왕복과 테스트 소유 자식의 정지·강제 종료·재시작을 검사했다. |
| 내보내기와 실제 Mac 게임 | `native_export.py`와 `behavior_export.py` 통과. 세 대상 내보내기, 다른 위치/한글 경로로 옮긴 Mac 게임의 공용 에셋·시작 레벨·일시 정지·물리·왕복 포탈·승리·장애 복구, 열쇠/문·변수 수명·짧은 E·순환 제한·재시작을 확인했다. 형식 5 게임 7개를 만들고 실행 전후 데이터·서명을 검사했다. |
| Mac 네이티브 UI·GPU·종료 | Apple Silicon에서 최종 편집기 호스트와 번들 UI의 Metal/OpenGL 실제 편집·플레이·중지·quit/EOF, 내보낸 열쇠/문 게임의 양 GPU·라이브 프레임, 전체 앱 smoke, 일반 편집기 Quit, 일반 게임의 양 GPU Quit까지 8건 통과. 게임의 일반 종료는 요청 후 약 0.15/0.13초에 호스트 exit 0이었다. 개발 단계 파이프 43건·AppKit/실제 호스트 종료 12건도 별도 기록했다. |
| Windows 통신과 오류 UI | Wine 11.0/Apple Silicon의 Win32 CreatePipe 회귀 48개를 한 번의 실행으로 통과했다. 최종 O2 helper의 편집기·게임 오류 화면 2건에서 긴 원인 보존·스크롤·크기 변경·닫기와 편집 차단을 확인했다. 읽기/쓰기 직전 취소 경합, 스레드 생성 실패, 입력 FIFO·프레임 합침·실제 한도·GUI 타이머·종료 deadline을 포함한다. |
| Windows 실제 앱의 정상 종료 | 최종 Windows 편집기/게임을 임시 고유 경로로 복사하고 해당 호스트 자식의 창만 제어했다. 편집기 초기/준비 완료/첫 플레이 프레임 이후 종료와 게임 초기/첫 프레임 이후 종료, 총 5개 경로에서 메시지 루프 응답·창 소멸·실제 Go 호스트 exit 0을 확인했다. 초기 검사는 첫 메시지 루프 응답 후이며 CreateWindow/GPU/폰트 초기화 도중의 종료를 증명하지 않는다. Python이 UI 통신을 중계하는 경로와 구분한다. |
| Windows 최종 게임과 OpenGL | 최종 열쇠/문·travel EXE의 `--player-pipe`로 이동·짧은 E·표시/충돌/회전·변수 왕복·유지 E 억제·재시작과 EXE 원상 보존을 확인했다. 열쇠/문 게임의 실제 OpenGL 창은 RGB `[213,182,112]`, poses 4, vertices 42,498, exit 0으로 통과했다. |
| Windows 행동 UI | 최종 O2 helper와 실제 Windows 호스트를 연결한 네이티브 폼·타입 변수/규칙·실패 초안·오래된 초안 차단·E/컨트롤러·읽기 전용 실행 변수·게임 HUD 검사가 통과했다. 테스트 중계 스레드를 멈춘 뒤 호스트·UI 순서로 정리해 전체 종료를 확인했다. 이 검사의 중계 구조는 위 실제 앱 종료 5건과 별개다. |
| 배포 파일과 소스 일치 | `tools/verify_release.py` 전체 통과. 릴리스 3개와 템플릿/계약 4개의 SHA256, 앱/ZIP 내용·권한, 1.8.0/build 9, Mac 엄격 중첩 로컬 서명, CPU와 내장 UI·세 템플릿/계약을 대조했다. 소스 helper와 최종 StudioUI/GameUI는 Mac 양 아키텍처 각 32개 코드/데이터 섹션이 일치한다. Windows 두 CPU의 최신 UI가 호스트와 플레이어에 포함된다. |
| 예제 갱신 | README에서 연결하는 두 섬의 관문 Mac ZIP·Windows x64/ARM64 EXE를 최종 1.8에서 다시 내보냈다. Windows의 실행 부분과 템플릿 바이트, Mac Game/GameUI 섹션·서명, 레벨 2개·공용 에셋 1개·시작 레벨·제작 JSON 불변을 검사했다. |

Wine의 Python 상속 Unix stdin과 실제 Win32 CreatePipe는 취소·닫기 동작이 같지 않았다. 직접 파이프 테스트는 quit를 flush한 뒤 요청 파이프만 닫고 응답은 계속 읽도록 보완했다. 오류가 난 JSON·순번과 이미 비정상 종료한 호스트를 `close()`가 성공으로 처리하지 않도록 검사도 강화했다. 실제 자식 프로세스 fixture 4개가 마지막 512 KiB 출력 배출·quit/EOF 순서·손상 JSON·반복 순번·선종료 오류를 검증한다. 제품의 정상 UI 종료는 EOF까지 수신하는 계약을 그대로 유지하며 별도의 실제 앱 경로로 검사했다. Windows 중계 테스트의 정리 순서를 수정한 뒤 두 번의 전체 실행이 exit 0으로 끝났지만 **`wineserver crashed` 경고는 두 성공 로그에 남았다. 경고 원인은 확정하지 않았으며 깨끗한 Windows/Wine 환경에서의 원인 분리는 남은 QA 작업이다.** 이를 실제 Windows 성공 또는 환경 결함만의 증거로 삼지 않는다. 앞선 실패 실행은 통과 자료로 세지 않았다.

주요 자료: [Mac 최종 배포 실행 보고서](../build/qa-transport-macos/final-release-report.json), [Windows 최종 통신·실행 보고서](../build/qa-transport-export/windows-transport-report.json), [호스트 기존 기능 검사](../build/qa-transport-host/final-integrations/report.json), [형식 5 게임 내보내기](../build/qa-transport-export/behavior-export-report.json), [예제 일치 검사](../build/qa-transport-export/example-report.json), [Windows 실제 앱 종료 로그](../build/qa-transport-export/windows-native-shutdown.log), [전체 Go race 로그](../build/qa-release-1.8-go-race.log). 테스트 구현은 [UI 통신 장애](../tests/desktop_transport.py), [Windows 실제 창 종료](../tests/native_shutdown_windows.py), [테스트 파이프 종료 검사](../tests/native_pipe_fixture.py), [배포 일치 검사](../tools/verify_release.py)에 있다.

**미확인/미적용:** 실제 Windows x64·Windows ARM64·Intel Mac, 이번 1.8의 Direct3D 11 실행과 실제 드라이버·IME·접근성·다중 모니터·장시간 부하는 미확인이다. Windows ARM64와 Mac Intel 슬라이스는 빌드·파일 형식·포함 리소스 검사 범위다. 이전 1.7 Wine D3D11의 두 실패는 아래 기록을 유지하며 1.8 성공으로 바꾸지 않는다. Apple 공증·Windows 게시자 서명은 적용하지 않았다. 새 AI 스키마의 실제 제공자 호출과 최종 HTML의 브라우저/Web Worker 실행도 이번 검사에 포함하지 않았다.

## 1.7 컴포넌트·행동·형식 5 · 2026년 11월 17일

검증 대상은 **편집기 1.7.0 build 8**과 같은 소스로 만든 macOS Universal·Windows x64·ARM64 게임 템플릿이다. 형식 5 예제 **열쇠와 문**, 두 레벨의 변수 왕복, 시작 행동이 서로 이동을 요청하는 순환 프로젝트를 최종 편집기에서 내보냈다. 아래 실제 실행과 구조·서명 검사를 구분한다.

| 대상 | 실행한 확인과 결과 |
| --- | --- |
| 자동 검사 | Node 79/79, `go test -race -count=1 ./...`, `go vet ./...` 통과. 선언형 행동 순서·once·변수·물리 접촉, 동적 회전·도착 감지, 16회 연속/10초 32회 전환 예산의 경계·느린 로딩·새 게임 초기화를 포함한다. |
| 최종 편집기 호스트 | `behavior_pipe.py`, `transforms_pipe.py`, `asset_library.py`, `levels_pipe.py`, `native_export.py`를 최종 Mac 배포 실행 파일로 통과했다. 형식 5 재열기·자동 저장·오류 시 원본 보존, 모델 교체/복원과 undo, 기존 변환·공용 에셋·포탈·플레이·게임 내보내기·자식 장애 복구를 포함한다. 구 1.6의 형식 5 거부·기존 문서 보존은 교체 전 1.6 실행 파일로 확인했다. |
| 최종 Mac 게임의 실제 엔진 | `behavior_export.py`가 7개 게임을 내보냈다. 세 프로젝트의 Mac 앱을 다른 위치에 풀고 제작 폴더를 지운 뒤 `--player-pipe`로 실행했다. D 이동·짧은 E 입력으로 열쇠 획득/문 개방, 표시·충돌·once, 게임/레벨/엔티티 변수 왕복·유지 E 억제·재시작, 17번째 반복 전환 중단 두 회를 통과했다. 제작 명령 거부·내장 초기값 불변·실행 전후 엄격 서명도 검사했다. |
| 최종 Mac 네이티브 UI·GPU | Apple Silicon에서 내보낸 열쇠·문 게임의 `--native-smoke --backend metal`과 `opengl` 모두 실제 GameUI·GPU 픽셀·라이브 프레임을 확인했다. 이 화면 검사는 E 입력 검사가 아니며 위 파이프 검사와 구분한다. 최종 편집기 Metal `--native-smoke`와 OpenGL의 동일 release 호스트/StudioUI 연결 검사도 설정·검색·디테일·카메라·에셋·명령·물리 프레임·중지를 통과했다. |
| 최종 Windows x64 게임의 실제 엔진 | Wine 11.0에서 내보낸 열쇠·문과 travel EXE를 `--player-pipe`로 실행했다. 이동/E·문 회전/충돌/숨김·변수 왕복·재방문·유지 E 억제·재시작을 통과했다. cycle EXE의 16회 허용/다음 이동 중단을 두 번 재현하고 EXE 바이트 보존을 확인했다. |
| Windows x64 OpenGL | Wine의 실제 게임 창에서 열쇠·문(poses 4, vertices 42,498)과 travel(poses 2, vertices 40,692)을 실행했다. 두 경우 모두 GPU 픽셀 RGB `[213,182,112]`, exit 0, ok=true를 확인했다. |
| Windows x64 Direct3D 11 | **이번 Wine 기본 wined3d 경로에서 두 번 실패했다(exit 1).** 성공한 GPU 픽셀은 없다. `GL_INVALID_FRAMEBUFFER_OPERATION 0x506`, primitive-restart·다중 backbuffer 미지원 로그를 확인했다. DXMT나 드라이버 override를 설치하지 않았다. 이를 실제 Windows D3D11 성공이나 엔진 결함 없음의 증거로 삼지 않는다. 실제 Windows 드라이버의 재현·원인 확인이 남아 있다. |
| Windows ARM64·Intel Mac | 빌드·CPU·내장 UI·프로젝트 형식·템플릿 일치 검사 범위다. 이번 버전의 해당 실기기 실행은 확인하지 못했다. |
| 배포 일치 | `tools/verify_release.py` 전체 통과. 릴리스 3개와 템플릿/계약 4개의 SHA256, 앱 8개 파일과 ZIP의 내용·권한, 1.7.0/build 8, 엄격한 중첩 서명, Mac 두 CPU와 Win 두 CPU, 내장 UI·세 템플릿·형식 5/메시 2 계약을 확인했다. 재서명한 Mac UI는 아키텍처당 코드·상수·데이터 32개 섹션으로 대조했다. 정상 AppleDouble 18개만 표식·대응 원본을 확인해 별도 메타데이터로 취급하며 격리 자료의 위조·추가 파일·내용·해시 변조를 거부했다. |

재현 도구: [형식 5 호스트 검사](../tests/behavior_pipe.py), [세 대상 내보내기·Mac 게임 검사](../tests/behavior_export.py), [Windows 배포 게임 검사](../tests/native_behavior_export.py), [배포 일치 검사](../tools/verify_release.py). 실행 자료는 `build/qa-behavior-export/behavior-export-report.json`, `windows-behavior-report.json`, `windows-d3d11.log`와 `build/qa-behavior-final-macos/native-release-report.json`에 있다. 검증용 프로젝트·사용자 데이터는 분리된 임시 폴더를 사용했다. [최종 릴리스 체크섬](../release/SHA256SUMS.txt)

실제 Windows x64·ARM64와 Intel Mac, 실제 Windows D3D11 드라이버·IME·접근성·다중 모니터·장시간 부하는 미확인이다. Apple 공증과 Windows 게시자 서명은 적용하지 않았다. 새 AI 변경안 스키마의 실제 OpenAI/Ollama 호출은 수행하지 않았으며 모의 전송·데이터 검증과 구분한다. 선택적 HTML의 새 전환 제한은 Node에서 실제 조정기·뷰포트·시뮬레이션을 연결해 확인했으나 이번 최종 HTML의 브라우저 실행은 별도로 수행하지 않았다.

## 형식 5 개발 소스·네이티브 폼 검증 (배포 미완료) · 2026년 11월 17일

아래는 **최종 패키징 전의 중간 검사 기록**이며 최신 결과는 위 1.7 절을 따른다. 당시 release 앱은 1.6.0, 내장 플레이어 템플릿의 프로젝트 형식은 4였다.

| 경로 | 확인한 결과 | 남은 확인 |
| --- | --- | --- |
| `python3 tests/native_behavior_macos.py build/vibereal-behavior` | 실제 AppKit 폼과 Go 호스트에서 컴포넌트·벡터·타입 변수·열거 상태·규칙·행동 순서, 거부 시 초안 보존, 마지막 컴포넌트 삭제 후 빈 객체 저장 통과. 폼 이미지 4장 배치 확인 | Intel Mac, 작은 화면·접근성·다중 모니터·장시간 반복 |
| `python3 tests/native_behavior_studio_macos.py build/vibereal-behavior` | 실제 Studio→호스트→엔진→GPU 경로를 Metal/OpenGL 모두 통과. 플레이어의 entity 변환, 속도 6 적용·카메라, trigger·custom·행동 저장, E 입력, 정지·오래된 초안 차단, 정상 프로세스 종료 | 새 Mac helper 빌드·최종 편집기와 게임 재패키징·배포 실행 |
| Windows x64 helper와 Windows QA 호스트, Wine/OpenGL | Win32 행동 폼·실제 엔진 실행·E 입력·custom HUD·초안 보존·오래된 편집 차단, 실행 변수 갱신·읽기 전용 속성, 기존 변환·GPU 회귀 통과 | Windows 실기 x64/ARM64·D3D11·실제 IME·접근성·드라이버 조합 |

Mac 시트 종료 충돌은 발견 후 수명을 수정하고 동일한 Metal/OpenGL 통합 검사를 다시 통과했다. 독립 코드 리뷰는 [코드 리뷰 기록](CODE-REVIEW.ko.md)에 있다. Mac QA 로그·폼 이미지는 `build/qa-behavior-macos/`에 보관한다. 당시 Mac 새 helper는 소스/QA 실행 파일 상태이며 native/bin과 최종 release에 반영하기 전이었다. Windows native/bin은 x64·ARM64 교차 빌드를 마쳤으나 ARM64 실행과 최종 형식 5 게임 배포 검증이 남아 있었다.

당시 중간 Windows helper SHA256: x64 `47c505cad1606d3c3e7305249407161790f28ea039c727d771200cab8ed0ee36`, ARM64 `0e4c42df5e508fb6c43414071e93555d06cd597c44822acf15e238a8101822ee`. 이후 안내를 보완한 최종 helper와 형식 5 템플릿·예제·도움말의 대조 결과는 위 1.7 절에 있다.

## 1.6 변환과 부모자식 · 2026년 11월 17일

검증 대상은 **편집기 1.6.0 build 7**과 같은 소스로 만든 세 게임 플레이어 템플릿이다. [부모와 자식 작업실](../examples/Transform-Workshop.vibereal.json)은 형식 4·공용 모델·비균일 회전 부모·자식 등불·강체를 포함한다.

| 대상 | 실행한 확인과 결과 |
| --- | --- |
| 데이터·런타임 | Node 59개, 전체 `go test -race -count=1 ./...`, `go vet ./...` 통과. 회전·비균일 크기·기울어짐·순환/누락 부모·범위 거부, 움직이는 부모 아래 자식의 화면/충돌 일치, 구버전 배치, null·중복·알 수 없는 데이터 거부를 확인했다. |
| 최종 Mac 호스트 | `transforms_pipe.py`, `asset_library.py`, `native_export.py` 통과. 실제 자식 프로세스에서 저장·재열기·실행 취소·다시 실행·내장 한국어 명령·플레이·공용 에셋·포탈 왕복·게임 종료/재시작을 확인했다. 앞선 1.5 배포본은 형식 4를 원본 변경 없이 거부했다. |
| Mac 네이티브 편집기 | 최종 AppKit 창의 Metal·OpenGL smoke가 실제 GPU 픽셀과 플레이 프레임을 확인했다. 변환 컨트롤·부모 선택·기본값·선택/초점은 영구 네이티브 회귀로 검사했다. |
| Windows 편집기 | 최종 x64 EXE를 Wine 11의 OpenGL로 실행했다. Win32 변환 창의 기본값 형식 보존·입력 거부·물리 안내·부모 선택, 실제 Transform-Workshop 열기·회전 수정·저장·플레이·중지가 통과했다. 같은 최종 호스트로 변환 파이프 회귀도 통과했다. |
| 형식 4 게임 | 최종 편집기에서 Mac Universal·Windows x64·ARM64를 생성했다. Mac 실제 플레이 자식의 7개 전체 행렬과 낙하 부모·자식 합성, 정적 배치를 확인했다. 내보낸 Mac 앱의 Metal·OpenGL, Windows x64의 Wine OpenGL 네이티브 게임 smoke가 통과했다. |
| 배포 파일 일치 | Mac 앱·UI·게임의 엄격한 중첩 서명이 통과했다. 소스 helper·번들 UI·게임 UI의 arm64/x86_64 코드·상수·데이터 각 32개 섹션이 같았다(서명 제외). Windows 두 아키텍처 템플릿에 최신 helper가 포함됐으며 내보낸 EXE 실행 부분은 템플릿과 일치했다. capabilities manifest·자산 해시·최종 EXE 포함 바이트, Mac ZIP과 앱 파일, 버전과 릴리스 체크섬을 대조했다. |

Windows 실기기와 ARM64 실행, 이번 1.6의 Direct3D 11 실행, Intel Mac 실기기 실행은 확인하지 못했다. Windows ARM64는 교차 빌드·PE/데이터·내장 리소스 검사까지다. 이번 Mac 실행은 Apple Silicon에서 수행했으며 이전 버전의 Rosetta 결과를 이번 버전의 결과로 간주하지 않는다. Apple 공증과 Windows 게시자 서명은 적용하지 않았다.

검사 중 배포 EXE footer 크기를 잘못 상수화한 일회성 QA 스크립트와 UI 로드 전 고정 대기 때문에 실패한 테스트 준비 단계를 각각 실제 magic 길이·목록 도착 대기로 수정한 후 재실행했다. 이 두 건은 제품 수정이 필요하지 않았다. 실제 제품에서 발견된 변경 사항과 재검토는 [코드 리뷰](CODE-REVIEW.ko.md)·[기획 리뷰](PLAN-REVIEW.ko.md)에 남겼다. [릴리스 체크섬](../release/SHA256SUMS.txt)

## 1.5 네이티브 게임 실행 파일 · 2026년 11월 17일

| 대상 | 실행한 검증 |
| --- | --- |
| 내보내기와 독립 실행 | 최종 편집기에서 macOS Universal ZIP·Windows x64·ARM64 EXE를 생성했다. 원본 프로젝트와 제작 폴더를 지우고 Mac 게임을 한글 경로로 옮겨 실행했다. 시작 레벨·공용 모델·일시 정지·강체 낙하·두 레벨 왕복·재시작·최종 승리와 엔진 강제 종료 후 복구가 통과했다. 게임은 편집기 설정을 포함하지 않고 저장·편집 요청을 거부했다. [실행 검사](../tests/native_export.py) |
| macOS 게임 창 | AppKit 게임 전용 창에서 실제 키 입력으로 이동·포탈 왕복·일시 정지·재시작·승리, 조작 버튼과 라이선스를 확인했다. Metal·OpenGL 및 Rosetta의 Metal 실행이 통과했다. 최종 ZIP을 풀어 일반 앱 실행 경로에서도 GPU와 플레이 프레임을 확인했다. Esc 키 자동 반복은 일시 정지를 여러 번 토글하지 않는다. [Mac 게임 화면](native-game-macos.png) |
| macOS 서명 | 최종 앱의 모든 아키텍처에서 Apple 도구의 엄격한 중첩 서명 검사가 통과했다. 게임 데이터를 변경하면 검증이 실패한다. 코드 서명 영역을 제외한 두 아키텍처의 UI 실행 바이트가 최신 소스 빌드와 일치했다. 주 실행 파일의 코드·상수 섹션도 포함한 템플릿과 대조했다. |
| Windows 게임 창 | 최종 Windows 편집기의 실제 저장 대화상자에서 Windows x64 EXE와 macOS ZIP을 만들었다. Windows에서 만든 Mac 앱도 엄격한 중첩 서명 검사와 Metal 실행을 통과했다. 최종 Windows x64 게임 EXE를 Wine 11.0의 OpenGL로 실행했다. 실제 키보드 입력으로 일시 정지·왕복 포탈·시작 레벨로 재시작·전체 화면 복원·라이선스 열기·수정 수집과 최종 승리가 통과했다. [Windows 게임 화면](native-game-windows.png) |
| 기존 기능 | Node 테스트 45개, 전체 `go test -race -count=1 ./...`, `go vet ./...`가 통과했다. 편집기의 레벨 생성·공용 에셋·저장·포탈과 엔진 정지·강제 종료·재시작 검사도 통과했다. |
| 배포 무결성 | 편집기 1.5.0의 Mac ZIP과 앱 파일 전체, 버전·서명·체크섬을 대조했다. Windows 두 아키텍처의 PE 형식, 최신 내장 UI와 세 플레이어 템플릿을 확인했다. 예제 Windows 게임의 실행 부분은 해당 템플릿과 바이트 단위로 일치한다. [편집기 체크섬](../release/SHA256SUMS.txt) |

이번 게임 배포본의 Windows Direct3D 11 실행은 검증하지 못했다. Wine 11.0과 DXMT 0.80 조합에서는 Metal 뷰 관련 심벌이 맞지 않았고, DXVK 경유 실행은 요구 기능 수준을 제공하지 못했다. Windows 실기기와 Windows ARM64 실기기, Intel Mac 실기기는 미확인이다. ARM64 실행 파일은 교차 빌드·포맷·포함 리소스 검사까지 완료했다. Mac 앱은 로컬 서명을 사용하며 Apple 공증과 Windows 게시자 서명은 적용하지 않았다.

[기획 리뷰](PLAN-REVIEW.ko.md) · [코드 리뷰](CODE-REVIEW.ko.md)

## 1.4 여러 레벨과 포탈 · 2026년 11월 11일

| 검증 대상 | 확인한 동작 |
| --- | --- |
| macOS 레벨 편집기 | 실제 AppKit 창에서 게임·레벨 이름 수정, 템플릿 선택, 생성·복제·삭제, 시작 지정, 관문의 도착 위치 설정을 조작했다. W·S로 왕복한 뒤 편집하던 레벨과 선택한 액터로 돌아왔다. 1008×550 창에서도 레벨 조작을 할 수 있었다. [예제를 연 실제 화면](level-manager.png) |
| Windows 레벨 편집기 | 실제 Win32 목록과 대화상자에서 관리 동작과 양쪽 포탈 연결·해제를 확인했다. x64 배포본으로 시작 레벨에서 플레이하고 왕복하면서 이동키 유지와 중지 후 편집 선택 복원을 검사했다. [Windows 레벨 관리 화면](windows-level-manager.png) |
| 엔진·저장 | 최종 앱의 실제 자식 프로세스로 한 에셋을 두 레벨에 배치하고 교체·삭제·실행 취소했다. 원본 OBJ 삭제 후 다른 데이터 폴더에서 다시 열기, 포탈 왕복과 수집 정보 유지, 플레이 중 제작 상태 저장을 검증했다. 바이브 콘솔의 레벨 명령 5종과 단일 장면 호환성도 확인했다. 엔진을 정지·강제 종료한 경우 저장과 재시작이 동작했다. [다중 레벨 회귀 검사](../tests/levels_pipe.py) · [엔진 중단 검사](../tests/native_pipe.py) |
| 독립 게임 HTML | 최종 앱에서 ‘두 섬의 관문’을 내보냈다. 네트워크를 차단한 Chrome에서 실제 키 입력과 Web Worker로 마을→유적→마을을 이동하고, 유적에서 R로 게임을 다시 시작해 수정을 수집한 뒤 승리했다. 양쪽 레벨의 의자가 파일에 한 번만 포함된 같은 모델을 참조하며, 외부 네트워크 요청이 없음을 확인했다. [플레이용 예제](../examples/Portal-Trail.html) |
| 패키지·그래픽 | 최종 Mac ZIP을 새로 풀어 서명과 모든 앱 파일을 비교했다. 호스트와 UI는 모두 Universal이다. Apple Silicon의 Metal·OpenGL, Rosetta x86-64의 Metal을 실행했다. Windows x64 배포본은 Wine 9.2의 OpenGL과 Wine 9.9·DXMT의 Direct3D 11에서 실제 장면·물리와 플레이를 검사했다. x64·ARM64 EXE의 PE 아키텍처와 내장 UI·GPU 실행 파일 바이트를 대조했다. Intel Mac과 Windows 실기기에서의 실행은 미확인이다. [배포 파일 SHA-256](../release/SHA256SUMS.txt) |

Node 테스트 45개, 전체 Go 레이스 테스트, `go vet ./...`가 통과했다. [기획 리뷰](PLAN-REVIEW.ko.md) · [코드 리뷰](CODE-REVIEW.ko.md)

## 1.3 프로젝트 에셋 · 2026년 11월 11일

| 검증 대상 | 실행한 확인 |
| --- | --- |
| Mac 네이티브 UI | 실제 AppKit 콘텐츠 드로어에서 정원 의자 OBJ를 가져오고 검색·미리보기·두 번 배치·이름 변경·삭제를 확인했다. 두 의자에 서로 다른 색을 지정한 뒤 원본을 4면체로 교체하자 두 외형이 함께 바뀌고 좌표와 색은 유지됐다. 실행 취소하면 두 의자가 각각 240삼각형으로 돌아왔다. 최소 창 크기에서 관리 버튼이 보였고 검색 중 두 번째 파일을 가져오면 새 항목이 선택됐다. [실제 편집 화면](project-assets.png) |
| Mac 배포본과 엔진 | Apple Silicon과 Rosetta에서 최종 앱의 Metal 세션을 실행했다. 같은 배포 호스트와 AppKit UI의 OpenGL 세션도 프로젝트 OBJ 가져오기·연결 액터 배치·한국어 명령·실제 물리 프레임·중지를 통과했다. 테스트 자식이 멈추거나 종료된 상태에서 저장·재시작과 감시 시간 초과 처리도 확인했다. |
| Windows | x64 배포 EXE를 Wine 9.2의 OpenGL과 Wine 9.9·DXMT 0.80의 Direct3D 11로 실행해 실제 장면·물리·플레이 검사를 통과했다. Win32 파일 선택기에서 가져오기·재가져오기, 검색 중 새 에셋 선택, 이름 변경, 두 번 배치, 삭제·실행 취소를 확인했다. x64·ARM64 PE에 해당 아키텍처의 최신 UI가 포함됐다. Windows x64·ARM64 실기기 실행은 미확인이다. [Win32 에셋 드로어](windows-project-assets.png) |
| 프로젝트 이동과 변경 이력 | 원본 OBJ를 지우고 앱을 재시작했을 때와 비어 있는 다른 데이터 폴더에서 프로젝트 파일을 열었을 때 모두 메시·에셋 연결이 복원됐다. 같은 이름과 분해형 한글 파일명, 잘못된 OBJ와 빈 이름의 원상 보존, 모델 교체 전후의 삼각형 및 충돌 영역, 독립시킨 액터의 외형 유지, 삭제·실행 취소·다시 실행을 검증했다. [실행 가능한 검사](../tests/asset_library.py) |
| 호환성과 게임 내보내기 | 이전 1.2 실행 파일에 형식 2의 프로젝트를 열어 보았다. 기존 장면과 파일이 보존됐고 1.3 편집기는 형식 1 파일을 정상적으로 열었다. 최종 배포본에서 콘솔로 의자를 두 개 배치해 생성한 HTML을 네트워크 차단 상태의 Chrome으로 열었다. 두 모델의 실제 정점 업로드와 게임 프레임·재시작을 확인했다. 사용하지 않은 에셋은 HTML에서 제외됐다. |

Node 테스트 41개, `go test -race -count=1 ./...`, `go vet ./...`가 통과했다. 앱·내장 UI의 Universal 슬라이스와 로컬 서명, ZIP과 앱 파일 전체, Windows PE에 포함된 UI 및 세 배포 파일 해시를 확인했다. [배포 SHA-256](../release/SHA256SUMS.txt) · [코드 리뷰](CODE-REVIEW.ko.md) · [기획 리뷰](PLAN-REVIEW.ko.md)

## 1.2 레벨 편집기 · 2026년 11월 11일

배포 앱을 임시 프로젝트로 열어 액터 검색부터 플레이 후 편집 복귀까지 확인했다. [기본 레벨 편집기 화면](studio.png) · [액터 디테일과 콘텐츠 드로어 화면](content-drawer.png)

| 검증 대상 | 실행 환경과 결과 |
| --- | --- |
| Mac 배포본 | Apple Silicon Mac과 같은 기기의 Rosetta에서 각각 배포 앱을 실행했다. 양쪽에서 Metal로 설정 열기, 아웃라이너 검색·선택, 시점·셰이딩 변경, 콘텐츠 드로어 배치, 한국어 명령, 실제 GPU 장면·물리 프레임·중지를 통과했다. 같은 앱의 서명된 AppKit 창과 배포 호스트를 OpenGL로 연결한 검사도 통과했다. |
| 레벨 편집 조작 | Metal에서 원근·상단·정면·우측 × 솔리드·와이어프레임의 여덟 출력이 서로 다른지 비교했다. 우측 와이어프레임에서 플레이한 뒤 중지하자 직전 편집 화면과 모든 픽셀이 일치했다. 바위를 검색·선택한 뒤 상단 뷰에서 F로 초점을 맞추고 중앙을 클릭해 같은 바위가 다시 선택되는지 확인했다. |
| 창·텍스트 입력 | 작은 Mac 창에서도 검색, 콘솔, 시점 전환이 가능했다. 텍스트 입력 중 Cmd+Z로 입력만 취소됐고 뷰포트에서는 장면 변경이 취소됐다. Ctrl+Space로 드로어가 열렸다. Windows에서는 기본 크기와 작은 창에서 한글 라벨과 일곱 기본 액터의 모델 미리보기를 확인했다. |
| Windows x64 배포본 | 같은 EXE의 `--native-smoke`를 Wine 9.2에서 OpenGL로, Wine 9.9와 DXMT 0.80에서 Direct3D 11로 실행했다. 두 경로 모두 아웃라이너 검색·선택, 드로어 배치·실행 취소, 시점 전환, 한국어 명령과 플레이·중지를 통과했다. 물리 장면의 정점 수는 46,812개였고 화면에서 읽은 픽셀은 RGB(150, 87, 58)이었다. Windows 실기기의 드라이버·배율·IME 검증은 남아 있다. [Win32 편집기 화면](windows-drawer.png) |
| Windows ARM64 | 호스트와 포함된 Win32 UI가 모두 ARM64 GUI 실행 파일이고, 배포 EXE에 이번 빌드의 UI 바이너리가 그대로 들어 있는지 확인했다. ARM64 Windows 실기기에서의 실행은 미확인이다. |
| 엔진 프로세스 | 최종 Mac 앱의 표준 입출력 파이프에서 장면 교체·저장·복원을 검사했다. 테스트용 시뮬레이션 자식이 정지한 상태에서 저장·중지가 가능했고, 강제 종료 후 재시작 및 응답 제한 시간 경과 후 정리도 통과했다. [테스트 소스](../tests/native_pipe.py) |
| 배포 무결성 | Mac 앱과 내장 UI는 모두 1.2.0 Universal이며 로컬 서명이 유효하다. 양쪽 슬라이스에서 빌드 원본과 앱에 포함된 UI의 코드·썸네일 섹션을 대조하고, ZIP의 모든 앱 파일과 Windows 두 아키텍처의 내장 UI를 배포 원본과 대조했다. [SHA-256 목록](../release/SHA256SUMS.txt) |

장면·명령·물리의 Node 테스트 39개, `go test -race ./...`, `go vet ./...`가 통과했다. [공용 카메라 회귀 검사](../tests/viewport_camera.cpp)는 화면비·시점별 432개 레이/투영 좌표와 초점, 팬, 플레이 구도, 메시 교차를 확인한다. 이 Mac에서의 재현 명령은 다음과 같다.

```sh
cc -std=c++17 -Wall -Wextra -Wpedantic -isystem "$(xcrun --sdk macosx --show-sdk-path)/usr/include/c++/v1" -lc++ tests/viewport_camera.cpp -o /tmp/vibereal-camera-test
/tmp/vibereal-camera-test
```

[기획 리뷰](PLAN-REVIEW.ko.md) · [코드 리뷰](CODE-REVIEW.ko.md)

## 이전 1.1 배포 검증 기록

2026년 11월 11일, Apple Silicon Mac에서 네이티브 UI, 엔진 프로세스와 최종 배포물을 검증했다. 각 테스트는 독립된 임시 프로젝트를 사용했다.

| 대상 | 확인한 동작 |
| --- | --- |
| macOS 배포 앱 | AppKit 설정을 열고 한국어 명령으로 나무를 추가했다. 실제 장면의 GPU 프레임버퍼 픽셀, 플레이 중 전달된 자세, 중지 후 편집 복귀를 확인했다. Universal 실행 파일을 Apple Silicon과 Rosetta의 x86-64 모드에서 각각 실행했다. |
| macOS 그래픽 | Metal과 OpenGL 양쪽에서 네이티브 창과 GPU 픽셀 읽기를 확인했다. 두 API 모두 배포 앱의 실제 장면으로 설정·명령 적용·편집·플레이·중지를 통과했다. [실제 장면 화면](studio.png) |
| Windows x64 배포 EXE | Mac의 Wine 9.2 호환 환경에서 Win32 창과 OpenGL을 실행했다. 키 마스킹 필드, 한국어 명령, 물리 놀이터의 실제 낙하, GPU 결과와 중지 버튼을 확인했다. 같은 x64 배포 EXE를 Wine 9.9와 DXMT 0.80에서도 실행해 Direct3D 11로 전체 절차를 통과했다. 두 API 모두 실제 장면은 정점 46,812개였고, 화면에서 읽은 RGB는 150·87·58이었다. 개별 GPU 테스트에서는 빨간색 삼각형 픽셀 255·0·0을 읽었다. |
| Windows ARM64 | 호스트와 네이티브 창을 각각 ARM64용 PE GUI 실행 파일로 빌드했다. Windows ARM64 실기기 실행은 확인하지 못했다. |
| 엔진 중단 복구 | 실제 자식 PID에 SIGSTOP을 보내 계산이 멈춘 동안 장면 저장과 수동 중지를 확인했다. 새 엔진에 SIGKILL을 보내 편집 복귀·재시작을 확인했다. 다시 시작한 자식이 응답을 멈추면 3초 감시 제한 경과 후 정리됐다. |
| 프로젝트·제작 | 내장 문장 해석, OBJ 삼각형을 동적 강체에 적용, 캐릭터 이동·낙하, 실행 취소·복원, 잘못된 입력 후 저장, 재실행 시 원본 장면 복원을 실제 파이프 경로에서 확인했다. |
| 설정·게임 공유 | 공개 설정에는 키 유무만 반환된다. 일회성 키로 macOS 저장·읽기·삭제를 검증했다. 독립 HTML의 오프라인 승리와 재시작을 브라우저에서 확인했다. [솔바람 섬](../examples/Solbaram-Island.html) · [물리 놀이터](../examples/Physics-Playground.html) |

`node --test tests/*.test.cjs` 39개, `go test -race ./...`, `go vet ./...`가 통과했다. [실제 프로세스 장애 회귀 테스트](../tests/native_pipe.py)는 최종 Mac 배포 앱의 실행 파일을 대상으로 통과했다. 앱 번들과 내장 AppKit 창의 서명, Universal 슬라이스, ZIP 내부 바이너리 일치, Windows PE 아키텍처 및 배포 파일 SHA-256을 확인했다. [배포 해시 목록](../release/SHA256SUMS.txt)

Windows 호환 환경에서의 검증은 Windows 실기기와 제조사별 그래픽 드라이버 검증을 대체하지 않는다. Intel Mac 실기기, macOS 공증, Windows 게시자 서명 및 실제 고객 키로 유료 모델을 호출하는 검증은 수행하지 않았다.

---

## 이전 1.0 배포 검증 기록

2026년 11월 11일, Apple M2 맥에서 배포 디렉터리의 실행 파일과 그 파일이 내보낸 게임을 검증했다.

| 대상 | 실행 환경 | 확인한 결과 |
| --- | --- | --- |
| macOS 앱 · arm64 | macOS, 설치된 Chrome | 자연어 편집, 실행 취소·다시 실행, OBJ 교체, 레이스 플레이, 설정에서 임시 자격 증명 저장·삭제, 프로젝트 복원, 물리 게임 내보내기, 오프라인 게임 승리·재시작 통과 |
| macOS 앱 · x86-64 | 같은 맥의 Rosetta | Universal 바이너리의 Intel 슬라이스로 앱 서버 시작, 인증된 편집기와 설정 응답 확인 |
| macOS 네이티브 뷰포트 | 실제 Metal 및 OpenGL | 네이티브 API 장치·셰이더 생성과 삼각형 그리기 확인. 에디터에서 실제 물리 장면을 두 API 창으로 전송. WebGL을 끈 상태에서도 간이 지도로 플레이하고 3D 스냅샷을 열었다. |
| Windows 앱 · x64 | macOS의 Wine, 브라우저 화면은 호스트 Chrome | Windows GUI EXE가 앱 서버로 실행됐다. Windows DPAPI 저장·삭제, 명령·OBJ·물리 편집, 파일 저장·복원, 내보낸 게임의 승리·재시작을 확인했다. |
| Windows 네이티브 뷰포트 · x64 | Wine 호환 환경, D3D11은 DXMT로 Metal에 연결 | 최종 Windows EXE에서 Direct3D 11로 삼각형 15,508개, OpenGL로 15,533개인 물리 장면 프레임을 각각 열었다. 별도 D3D11 테스트에서 RGB 삼각형 중앙의 BGRA 픽셀 **127, 64, 64, 255**를 스테이징 텍스처로 읽었다. |
| Windows 앱 · ARM64 | 크로스 빌드 및 바이너리 검사 | 에디터·Direct3D 11·OpenGL 뷰어가 Windows ARM64용 PE GUI 실행 파일이며, 에디터에 해당 아키텍처의 뷰어가 포함된다. 실기기 실행은 미검증이다. |
| AI 연결 | 앱 내부 설정과 로컬 Ollama | 이 기기에 설치된 exaone3.5:7.8b에 연결해 한국어 요청으로 장면을 변경했다. OpenAI는 모의 서버로 Responses 요청·응답 처리, 인증 오류, 모델 변경안 검증을 확인했다. 실제 고객 키로 유료 요청을 보내는 검증은 수행하지 않았다. |

### 당시 자동·패키지 검사

- `node --test tests/*.test.cjs` 명령·장면·물리 테스트 **34개 통과**. 시작 장면 완주, 충돌, 점프, 강체 접촉, 스냅샷 예산 초과, 렌더링 폴백, 편집 상태 복원이 포함된다.
- `go test -race ./...` 및 `go vet ./...` 통과. 인증 경계, 설정과 자격 증명 교체, 디스크 저장 실패 시 원상 복구, 다중 창 충돌, 모델 데이터 보존, 그래픽 패킷과 물성 범위를 검사했다.
- `tests/browser.cjs`를 최종 macOS 및 Windows x64 실행 파일에 각각 연결해 통과했다. 각 테스트는 전용 데이터 폴더와 일회성 검증값을 사용했다. 게임 HTML은 네트워크 연결을 끈 브라우저에서도 승리와 재시작을 확인했다.
- macOS Universal 앱의 두 아키텍처, 로컬 코드 서명, ZIP 무결성을 확인했다. 당시 배포 ZIP과 두 Windows EXE의 SHA-256 값을 검사했다.
- 배포 예제 두 개는 에디터의 **게임 내보내기**로 생성했다. [솔바람 섬](../examples/Solbaram-Island.html) · [물리 놀이터](../examples/Physics-Playground.html)

### 당시 플랫폼 확인 범위

Windows x64 호환 실행은 Microsoft Windows 실기기 및 각 GPU 제조사의 네이티브 드라이버 테스트와 구분한다. Windows x64·ARM64 실기기, Intel Mac 실기기, 외부에 배포한 파일의 OS 공증·게시자 인증은 이번 검증 범위에 포함되지 않았다. 설치된 브라우저와 GPU 드라이버에 따라 편집기의 실제 그래픽 백엔드가 다를 수 있다. 이 PC의 네이티브 프레임은 앱의 그래픽 설정이나 `python3 tools/verify_native.py`로 확인할 수 있다. smoke 명령은 각 플랫폼 폴더의 `preview-protocol` 표시에 따라 기존 protocol v1 또는 빌드된 protocol v2 형식의 삼각형 프레임을 보낸다.
