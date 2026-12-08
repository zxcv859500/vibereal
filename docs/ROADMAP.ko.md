# Vibereal Studio 향후 구현 로드맵
> **2026-12-08 · EDIT-05 첫 기능 단위 · PR #151 리뷰 중:** native Studio의 전체 프로젝트 AI 문맥과 단계 나눠 검증을 결합해 한 요청에서 여러 레벨의 장면을 편집한다. 1~4단계의 각 수정은 전체 임시 GameProject에서 검증되고, 한 미리보기에서 레벨별로 구분되며, 승인 후 한 프로젝트 저장과 실행 취소/다시 실행 항목으로 저장된다. 현재 레벨 범위는 활성 장면만 편집 대상으로 허용하며 기존 읽기 전용 레벨·출구 요약은 전송될 수 있다. 요청한 project-wide 함수/Game UI 편집도 같은 후보에 포함한다. 후속 단계 실패 폐기, 취소와 저장 왕복도 Linux normal/race 표적 검사로 확인했다. [검증 근거](verification/edit05-multilevel-ai-preview-linux-20261208/summary.json). EDIT-05 전체 완료는 아니며 수동 편집 이력, 다중 요청, 세션 간 기록, 에셋 원본 편집 및 native/실제 제공자 인수는 남는다.
> **2026-12-08 · EDIT-01 기능 단위 PR #150 병합:** 단일 변환 도구는 PR #149에서 병합했다. 다중 선택·공유/활성 피벗·계층 복사/붙여넣기/복제는 하나의 사용자 흐름으로 묶었다. 첫 리뷰의 네 코드 finding과 재리뷰의 두 검증 공백을 수정하고 Node 642/642·Chromium/SwiftShader 집중 회귀를 통과했다. PR #150 final head `c8e88d5bdf2329b16d5a16df74b43c9fcb21af57`의 무발견 재리뷰는 [별도 코멘트 #7519149499](https://github.com/zxcv859500/vibereal/pull/150#issuecomment-7519149499)에 남겼다. PR #150은 squash merge commit `7f4e7a1e95acefe08afb992257bdf6268ffa8af3`로 병합했다. 자동 Actions runs #85–#88 모두 Mac `package-release` exit 1로 실패하고 Linux·Windows 후속 job은 skip됐다. 수동 실행은 없고 로컬 Linux 결과는 GitHub status check가 아니다. [검증·로그](verification/edit01-multiselect-pivot-linux-20261208/summary.json). 실제 Mac/Windows GUI/GPU·실기기 인수는 해당 OS가 필요하다.
> **2026-12-08 · PR 완료 감시와 최신 main 대조:** QA-02 PR #120은 merge commit `f8365a5cdda0662759fc3ef7e61e730e80cee9f8`로 병합됐다. 해당 head의 GitHub `pull_request` run은 0개이고 combined status도 비어 있다. 작성자 `zxcv859500` 기능 PR 완료를 확인하는 시간별 condition-watch 자동화가 켜져 있으며, GitHub webhook 이벤트가 아니라 폴링이다. 현재 자동화 도구에 webhook schema 탐색과 GitHub `triggers` 입력이 없어 이벤트 기반 연결은 설정할 수 없다. PR #144의 portable project bundle은 독립 리뷰 P2를 수정·재리뷰한 뒤 merge commit `4f5e1241659ce99d37adb848574f23d3bbdcf7f9`로 병합됐다. 최신 main은 Docker full-run source manifest 797개 경로 중 787개가 바이트 단위로 같고, 차이 10개는 PHYS-03 5개와 PROJECT-01 bundle 연결 5개다. PROJECT-01 Go 파일 2개는 full-run 이후 새로 추가됐다. PROJECT-04 핵심 15/15 경로는 여전히 일치한다. 따라서 Docker 29/29 전체 결과는 PR #144 변경을 포함하지 않으며, bundle 기능 자체는 [표적 Linux 근거](verification/project01-portable-bundle-linux-20261208/summary.json)로 구분한다. [QA-02 감시 한계](verification/qa02-pr-completion-watch-20261208/summary.json) · [Docker 전체 실행](verification/docker-linux-ci-qa02-host-tools-review-fixes-20261208/summary.json).
> **2026-12-08 · PHYS-03 복합 회전 발판 지지 속도:** 한 키네마틱 본체가 만드는 여러 접촉점 속도를 평균해 플레이어 발판 이송·점프에 사용하고 대칭 접촉의 0 평균도 보존한다. 실제 compound 회전 발판에서 접선 속도 상속을 확인했고, Linux `physics.test.cjs` 31/31·`behavior.test.cjs` 33/33이 통과했다. [로그·범위·해시](verification/phys03-compound-support-velocity-linux-20261208/summary.json). Mac/Windows 네이티브·GPU·실기기 인수는 포함하지 않는다. 작업 기준 main은 PR #142 merge commit `c3145bfb8efc2a853e035a4b5bdfe732b3a560cb`(2026-12-08 06:28:23Z)였다.
> **2026-12-08 · QA-03 WebGL context 상실·복구 Linux 검사:** Node mock renderer 19/19는 held input 해제와 play-mode lost/restored 메시지를 확인했고, portable native RecoveryGate는 243 checks/22 scenarios를 통과했다. Headless Chromium 156·SwiftShader는 `WEBGL_lose_context`로 실제 WebGL lost/restored를 발생시켜 product handler의 `preventDefault`, edit-mode 복구 중 문구, restored context 가용성과 복구 뒤 메시지 초기화를 확인했다. [요약·로그·범위](verification/qa03-webgl-context-recovery-linux-20261208/summary.json). SwiftShader는 물리 GPU가 아니며 네이티브 장치 장애·패키지 앱 재시작·Mac/Windows 인수는 포함하지 않는다. portable native recovery compile/run pair is now in `ci/docker/run_suite.py`; its command plan was checked, but the full suite was not rerun. GitHub Actions/status check가 아니다.
> **2026-12-08 · QA-03 프로젝트 generation soak current-main 소스 재검증:** 최신 Docker full-run source `bc924c9697ebe7cff62fc6d3d2fe0f120616db2d`의 제품 파일 797/797개가 현재 main `6e3207f013ecfb5e3e06511a645cd47efbc90a30`와 SHA-256까지 일치한다. PR #102 head와 full-run 간 전체 manifest 일치는 788/797이고 나머지 9개 경로는 모두 비-Go 파일이다. soak 경로의 Go 소스 4/4(공통 `sample()` fixture 포함)는 PR #102·full-run·현재 main에서 byte-identical이며 PR #102의 normal/race 각 5분·3,000회 로그 해시를 재확인했다. 현재 기본 경로는 0.934초에 opt-in 검사를 skip했다. [현재 main source·skip 근거](verification/qa03-project-generation-soak-current-main-20261208/summary.json) · [원래 soak 전체 결과](verification/qa03-project-generation-soak-linux-20261207/summary.json). 동일 코드이므로 10분 opt-in soak는 반복하지 않았다. 여기서 확인한 저장은 100ms 강제 스냅샷 tmpfs 테스트다. 물리 디스크·전원 손실, GPU/device-loss, native GUI·패키지, Mac/Windows filesystem·실기기 인수는 별도이며 Actions/status check는 사용하지 않았다. current-main evidence PR #140 final head `819be4d6e8d98c45ccae86a0a41e323a561ff719`는 독립 무발견 재리뷰([코멘트 #7507554777](https://github.com/zxcv859500/vibereal/pull/140#issuecomment-7507554777)) 후 2026-12-08 05:55:02Z merge commit `8790cbf39db8f4a6e43ab238a158e294135df8a1`로 병합됐다. [병합 기록](verification/qa03-project-generation-soak-merge-closeout-20261208/summary.json).
> **2026-12-08 · QA-03 OBJ parser 예외 전달 current-main Linux 재검증:** 최신 Docker full-run source `bc924c9697ebe7cff62fc6d3d2fe0f120616db2d`의 제품 파일 797/797개가 현재 main `3b54d9a184d18c5d2ca9fbae7f2a13437f3f77fc`와 SHA-256까지 일치한다. 표적 `TestQA03DesktopOBJImportRecoversAfterParserInternalFault`는 normal/race 각각 1/1 통과(테스트 시간 0.410/5.100초; 전체 명령 1.633/7.462초)했고 기본 경로는 opt-in 검사 skip을 확인했다. [현재 main 근거·로그·해시](verification/qa03-obj-parser-fault-current-main-20261208/summary.json) · [Docker full-run source](verification/docker-linux-ci-qa02-host-tools-review-fixes-20261208/summary.json). 예외는 테스트 프로세스의 `THREE.ShapeUtils.triangulateShape` 사본에 주입했으며 제품 parser 결함을 의미하지 않는다. normal/race 이후 새 child의 재시도와 부분 장면 미반환을 확인했다. Linux CPU 검사이며 native GUI·패키지·GPU·device-loss, Mac/Windows filesystem·실기기 acceptance는 별도다. Actions/status check는 사용하지 않았다. current-main evidence PR #138 final head `8817ffc6fa88cbd4f75e636deb6f2f2e6a09ddd5`은 무발견 리뷰([코멘트 #7507162238](https://github.com/zxcv859500/vibereal/pull/138#issuecomment-7507162238)) 후 2026-12-08 05:34:09Z merge commit `f961abb303e97f5e8d9ac26713202f304c80740d`로 병합됐다. [병합 기록](verification/qa03-obj-parser-fault-merge-closeout-20261208/summary.json).
> **2026-12-08 · QA-03 손상된 시작 저장 파일 복구 current-main Linux 재검증:** 최신 Docker full-run source `bc924c9697ebe7cff62fc6d3d2fe0f120616db2d`의 제품 파일 797/797개가 현재 main `3fdd2b2dbc9b47bbd53a2cb6372086da682c50ea`와 SHA-256까지 일치한다. 표적 `TestProjectGenerationCanRecoverCorruptStartupAutosave`가 normal/race 각각 1/1 통과(테스트 시간 0.060/0.420초; 전체 명령 20.177/30.940초)했고, corrupt `project.json` 거부·검증 generation 표시·원자적 복원·일치 ACK·디스크 재열기를 확인했다. [현재 main 근거·로그·해시](verification/qa03-corrupt-autosave-current-main-20261208/summary.json) · [Docker full-run source](verification/docker-linux-ci-qa02-host-tools-review-fixes-20261208/summary.json). 하나의 공유 Go 캐시와 tmpfs 임시 공간을 썼다. 이 결과는 Linux CPU 복구 검사이며 power loss·filesystem exhaustion·long soak·native GUI·GPU와 Mac/Windows 실기기 인수를 포함하지 않는다. GitHub Actions/status check는 사용하지 않았다. current-main evidence PR #136 final head `d556b7637e31db8e21ee7c4d63c17d4427230fef`은 무발견 리뷰([코멘트 #7507033566](https://github.com/zxcv859500/vibereal/pull/136#issuecomment-7507033566)) 후 2026-12-08 05:27:22Z merge commit `59bc258b99832de606b9ac9899a4fbfa335dcbe4`로 병합됐다. [병합 기록](verification/qa03-corrupt-autosave-merge-closeout-20261208/summary.json).
> **2026-12-08 · QA-03 desktop OBJ child 종료·취소 current-main Linux 재검증:** 최신 Docker full-run source `bc924c9697ebe7cff62fc6d3d2fe0f120616db2d`의 제품 파일 797/797개가 현재 main `50c4056ff79ff5669e8a3dadad38ca5f96784d5a`와 SHA-256까지 일치한다. 표적 `TestQA03DesktopOBJImportRecoversAfterChildExitOrCancellation`은 normal/race 각각 1/1 통과(테스트 시간 0.160/2.480초, 전체 명령 20.211/32.452초)했고 기본 실행은 skip됐다. [현재 main 근거·로그·해시](verification/qa03-obj-child-crash-current-main-20261208/summary.json) · [Docker full-run source](verification/docker-linux-ci-qa02-host-tools-review-fixes-20261208/summary.json). 공유 Go 캐시와 tmpfs 임시 공간을 사용했다. 결과는 로컬 Linux 검사이며 GitHub Actions/status check가 아니다. 이 테스트 바이너리 child fixture는 OBJ parser 내부 장애를 대신하지 않으며 native GUI·패키지 앱·GPU/device-loss와 Mac/Windows filesystem·실기기 acceptance는 별도다. current-main evidence PR #134 final head `66d2a77214319cd962b1a68867b4803a6d3667a0`은 무발견 리뷰([코멘트 #7506818082](https://github.com/zxcv859500/vibereal/pull/134#issuecomment-7506818082)) 후 2026-12-08 05:16:03Z merge commit `dd2c39ecd43d3a0c8ac7d0ada985960e2d7545f7`로 병합됐다. [병합 기록](verification/qa03-obj-child-merge-closeout-20261208/summary.json).
> **2026-12-08 · PHYS-02 current-main Linux 마감:** 최신 quota-free Docker 전체 실행 source `bc924c9697ebe7cff62fc6d3d2fe0f120616db2d`의 29/29 명령과 Node 629/629가 통과했다. current main `8f50e81633283081ea8f8b630ee0825644eec367`의 제품 파일 797/797개 및 PHYS-02 핵심 4/4 파일이 full-run manifest와 SHA-256까지 일치한다. 표적 현재 main Node 검사는 collider preview/engine 18/18, physics 30/30으로 통과했고 box·sphere·Y-up capsule·static mesh·compound preview의 parent affine/shear와 Cannon physics shape 일치를 확인했다. [현재 main 근거](verification/phys02-current-source-after-qa02-20261208/summary.json) · [전체 Docker 로그](verification/docker-linux-ci-qa02-host-tools-review-fixes-20261208/summary.json). 이전 AI-02 closeout 기록 PR #130은 2026-12-08 04:46:21Z에 merge commit `941536f8895eccee09dda2a7a20fbe97bb6b1514`로 병합됐다. 남음: Xcode/xcrun·x64/ARM64 MinGW native 빌드와 Mac/Windows GUI/GPU·filesystem·device 인수. 형상 드래그 authoring은 EDIT-02 범위다. PHYS-02 current-main evidence PR #131은 2026-12-08 04:54:28Z에 merge commit `8f50e81633283081ea8f8b630ee0825644eec367`로 병합됐다. 표 열 수정과 최종 무발견 재리뷰는 [PR 댓글](https://github.com/zxcv859500/vibereal/pull/131#issuecomment-7506411212)에 기록했다.
> **2026-12-08 · AI-02 current-main staged-agent Linux 마감:** 최신 quota-free Docker 전체 실행 source `bc924c9697ebe7cff62fc6d3d2fe0f120616db2d`의 29/29 명령과 Node 629/629가 통과했다. current main `2651297263747b1c202dbbe7925af73e6acfb3d8`의 제품 파일 797/797개 및 AI-02 핵심 10/10 소스가 full-run manifest와 SHA-256까지 일치한다. 현재 main 표적 Go 12/12가 normal 1.496초·race 10.959초로 통과했고 `go vet`, 설정/native UI wiring 20/20, `node --check web/editor.js`도 통과했다. 최대 4단계 계획·단계별 임시 검증·실패/취소 시 부분 변경 폐기·OpenAI 잘못된 단계 1회 재작성·최종 단일 undo 변경을 확인했다. [현재 main 근거](verification/ai02-current-source-after-qa02-20261208/summary.json) · [전체 실행 로그](verification/docker-linux-ci-qa02-host-tools-review-fixes-20261208/summary.json). 이전 AI-01 closeout 기록 PR #128은 2026-12-08 04:36:23Z에 merge commit `2f508d1aa96621862388accffe470ab529208d8b`로 병합됐다. 남음: OpenAI/Ollama 실제 생성에는 자격 증명/Ollama 서버가, AppKit/Win32 GUI 인수에는 Mac·Windows toolchain 및 기기가 필요하다. AI-02는 자동 플레이를 하지 않는다. AI-02 current-main evidence PR #129은 2026-12-08 04:43:30Z에 merge commit `2651297263747b1c202dbbe7925af73e6acfb3d8`로 병합됐다. P2 시각 오류 수정과 최종 무발견 재리뷰는 [PR 댓글](https://github.com/zxcv859500/vibereal/pull/129#issuecomment-7506203934)에 기록했다.
> **2026-12-08 · AI-01 current-main Linux 소스 마감:** 최신 quota-free Docker 전체 실행 source `bc924c9697ebe7cff62fc6d3d2fe0f120616db2d`는 29/29 명령과 Node 629/629를 통과했다. 최신 current main `81ad6115d79872fc2ad167dd73cb4ece008fad23`의 제품 파일 797/797개와 AI-01 핵심 8/8 파일이 full-run manifest와 SHA-256까지 일치한다. 현재 레벨 기본 문맥과 전체 프로젝트 opt-in·512 KiB 제한, 현재 레벨/공용 함수 쓰기 범위, 별도 원자적 Game UI 대상과 다른 레벨 read-only 범위를 확인했다. 표적 AI-01 Go 테스트 7/7이 normal 1.362초·race 9.736초 실행에서 통과했고 `go vet` 및 native source wiring 20/20도 통과했다. [현재 main 근거](verification/ai01-current-source-after-qa02-20261208/summary.json) · [전체 실행 로그](verification/docker-linux-ci-qa02-host-tools-review-fixes-20261208/summary.json). 이전 CORE-06 closeout PR #126은 merge commit `d84ad1452a3881a0ae39215b8659a71722896665`로 병합됐다. 남음: 실제 OpenAI/Ollama 생성에는 자격 증명/Ollama 서버가, AppKit·Win32 GUI 인수에는 Mac/Windows toolchain과 기기가 필요하다. AI-01 current-main evidence PR #127은 2026-12-08 04:32:26Z에 merge commit `81ad6115d79872fc2ad167dd73cb4ece008fad23`로 병합됐다. 무발견 독립 리뷰는 [PR 댓글](https://github.com/zxcv859500/vibereal/pull/127#issuecomment-7506000493)에 기록했다.
> **2026-12-08 · CORE-06 current-main Linux 소스 마감:** 최신 Docker 전체 실행 source `bc924c9697ebe7cff62fc6d3d2fe0f120616db2d`가 29/29 명령과 Node 629/629를 통과했다. 현재 main `0a39d33d6550b1b8bb3c3b64b73367f79d34107a` 제품 source manifest 797/797 경로와 CORE-06 핵심 9/9 파일이 실행 manifest와 바이트·SHA-256까지 일치한다. 생성/삭제·활성 전환과 actor generation, event/physics/render/frame 자원 정리, rollback, visit/history, savegame restore가 최신 전체 검사에 포함된다. [최신 full run](verification/docker-linux-ci-qa02-host-tools-review-fixes-20261208/summary.json) · [현재 main 일치·외부 선행조건](verification/core06-current-source-after-qa02-20261208/summary.json). Linux 구현·검증은 마감됐다. Mac/Windows player/manifest 빌드에는 Xcode/xcrun 및 LLVM-MinGW가 없고, GUI/GPU·filesystem·실기기 재시작 인수는 각 OS에서 해야 한다. CORE-06 PR #58은 이미 병합됐다. 최신 source closeout PR #125도 2026-12-08 04:16:35Z에 merge commit `0a39d33d6550b1b8bb3c3b64b73367f79d34107a`로 병합됐다. 독립 리뷰의 표 열 오류를 수정하고 무발견 재리뷰를 받은 기록은 [PR 댓글](https://github.com/zxcv859500/vibereal/pull/125#issuecomment-7505700324)에 있다.

> **2026-12-08 · WORLD-01 current-main Linux 소스 마감:** 최신 QA-02 Docker 전체 실행 source commit `bc924c9697ebe7cff62fc6d3d2fe0f120616db2d`가 29/29 명령을 통과했고 Node 629/629였다. 현재 main `97ca5b35dc5cefa598d9229dc04ff82f71416c9e`의 제품 경로 797/797개와 WORLD-01 핵심 7/7 파일이 실행 source manifest와 바이트·SHA-256까지 일치한다. 방문 이력 보존, A→B→A 재방문, 물리 상태 reset, 이탈 시 대기/이름 작업 취소, active save 재개 경로가 최신 전체 실행에 포함된다. [최신 full run](verification/docker-linux-ci-qa02-host-tools-review-fixes-20261208/summary.json) · [현재 main 일치·플랫폼 조건](verification/world01-current-source-after-qa02-20261208/summary.json). Linux 범위는 완료됐다. Mac/Windows player/manifest 재생성에는 각각 Xcode/xcrun·LLVM-MinGW가 필요하고, GUI/GPU·파일시스템·패키지 재시작 인수는 해당 OS가 필요하다. [WORLD-01 PR #56](https://github.com/zxcv859500/vibereal/pull/56)은 이미 병합됐다.

> **2026-12-08 · PROJECT-04 현재 main Linux 소스 마감:** 최종 QA-02 Docker 전체 실행 source commit `bc924c9697ebe7cff62fc6d3d2fe0f120616db2d`에서 Linux 회귀 29/29가 1,972.420초에 통과했다. 최신 main `61917f598ad953c57b821a12e79148b41d75416d`의 제품 source manifest 797/797 경로와 PROJECT-04 관련 15/15 파일이 실행 manifest와 바이트 단위로 일치해 저장 슬롯·복원·복구·삭제, editor/player scope, migration, level fallback, revision CAS, accepted-frame receipt, 별도 프로세스 fresh-host 재개가 현재 제품 소스와 같은 테스트 결과다. [최신 full run](verification/docker-linux-ci-qa02-host-tools-review-fixes-20261208/summary.json) · [source 일치·플랫폼 선행조건](verification/project04-current-source-after-qa02-20261208/summary.json). Linux 구현·검증은 마감됐다. 이 환경에는 `xcodebuild`·`xcrun`과 x64/ARM64 MinGW toolchain이 없고, Mac/Windows GUI·GPU·파일시스템·패키지 재시작 인수는 각 OS 실기기가 필요하다. HTML persistent save는 별도 미지원 계약이다.

> **2026-12-08 · QA-02 PR #120 리뷰 수정 후 Docker 재검증:** 독립 리뷰의 두 P2를 별도 PR 대화 댓글에서 확인하고 수정했다. `/opt` 전체 마운트를 제거하고 Python·Node runtime prefix만 읽기 전용 연결했으며, host gcc/g++/c++/Git/Git exec 해석 경로를 검증한다. 매 회귀 전에 도구 경로·버전, C/C++ 컴파일, Git source identity, `/`·`/input` read-only 상태를 확인하는 scratch smoke를 추가했다. 첫 smoke에서 `/usr/bin/git` 우선 선택 문제를 검출해 PATH 순서를 바로잡은 뒤 최종 source commit `bc924c9697ebe7cff62fc6d3d2fe0f120616db2d`에서 smoke와 Linux 29/29 명령이 통과했다(1,972.420초; Go normal/gameplayer/race/vet 148.071/140.292/1,481.403/3.954초; Node 629/629). 제품 트리 797개 파일 SHA-256은 `e1e9db1a2fc1739aa49ef8ffb6702cc77fb6f5b1a3dbb58d1ac1d9b7c923f3b7`, scratch image는 0 byte다. 같은 트리 native Mac/Windows 패키지가 없어 네 artifact 검사를 명시 제외했다. [전체 결과·로그·시간 분석](verification/docker-linux-ci-qa02-host-tools-review-fixes-20261208/summary.json) · [첫 smoke 실패와 수정](verification/docker-linux-ci-qa02-host-tools-review-attempt1-20261208/summary.json). Actions quota·로컬 Mac 파일/SDK를 사용하지 않았고 GitHub status check를 게시하지 않았다. PR #120은 최종 head `19eecd36bf87110b1c418c02cc2fa1f7b80189a7`에서 독립 재리뷰 무발견 확인 후 2026-12-08 03:30:06Z에 squash merge commit `f8365a5cdda0662759fc3ef7e61e730e80cee9f8`로 병합됐다. 최신 검증 근거와 수정 설명은 PR 본문을 고치지 않고 별도 대화 댓글 [#7504694625](https://github.com/zxcv859500/vibereal/pull/120#issuecomment-7504694625), 무발견 재리뷰는 [#7504791639](https://github.com/zxcv859500/vibereal/pull/120#issuecomment-7504791639)에 기록했다. [병합·리뷰 마감](verification/qa02-docker-pr120-merge-closeout-20261208/summary.json). QA-02 Docker 실행 경로는 마감됐다. PR 이벤트/status 전달과 Mac/Windows 앱·GUI/GPU·기기 인수는 외부 서비스/플랫폼 조건으로 남는다.


> **2026-12-07 · QA-03 자동 저장 세대 5분 Linux 지속성 soak·PR #102 병합:** 강제 보관으로 100ms마다 새 프로젝트 세대를 써서 normal/race 각각 3,000회를 5분간 실행했다. 매 회차 checksum 검증 목록, 최신 세대 byte readback, 5개 retention limit, byte budget과 임시 파일 정리를 통과했다. 기본 회귀는 0.004초에 skip된다. 독립 리뷰는 head `1ee30109d487ab160cbb768c6f7849a5f0c53a0f`에서 추가 finding이 없었다([코멘트 #7495550767](https://github.com/zxcv859500/vibereal/pull/102#issuecomment-7495550767)). PR #102는 2026-12-07 20:44:04Z merge commit `9290500830674a4faacea28be8e522b2f9d25ffd`로 병합됐다. [명령·로그·해시·제한](verification/qa03-project-generation-soak-linux-20261207/summary.json). 5분 저장 간격은 별도 제어 시각 검사로 확인했고, 이번 soak에서는 그 간격을 기다리지 않았다. 물리 디스크와 전원 손실은 미검증이다.
> **2026-12-07 · QA-03 OBJ parser 내부 예외 복구 Linux 표적 검사·PR #100 병합:** 유효한 quad OBJ triangulation에서 주입한 예외가 desktop 자식 경로의 오류로 반환되고 부분 장면을 내보내지 않으며 다음 정상 OBJ가 새 child에서 성공하는 것을 확인했다. tmpfs 고정 재검사 결과 Go normal/race 0.414/6.070초, 기본 skip 0.005초다. 첫 리뷰 P2의 TMPDIR 기록을 수정해 final head `5876bd7e403eb81223eb0ddab2c82e2ff6b52cba`를 재리뷰했고 추가 finding이 없었다([#7494740283](https://github.com/zxcv859500/vibereal/pull/100#issuecomment-7494740283)). PR #100은 2026-12-07 20:13:31Z merge commit `dfae33dcc5ec4eac92d4ac81eca52e1b7741f25c`로 병합됐다. 제품 코드는 변경하지 않았다. exact-head Actions status는 없고 결과는 로컬 Linux 근거다. [명령·로그·해시·한계](verification/qa03-obj-parser-fault-linux-20261207/summary.json).
> **2026-12-07 · QA-03 손상된 시작 저장 파일의 복구 지점 복원 Linux 표적 검사·PR #97 병합:** `project.json` 손상을 시작 경로에서 거부하고 검증된 자동 세대를 노출한다. 선택 복구가 파일을 원자적으로 교체하고 편집 문서를 준비하며 요청 ID를 반환하는 것을 normal/race로 확인했다. 독립 리뷰는 정확한 head `4d5cfbef2f75ffc2370a0a0ba46cb87df1ca8b91`에서 추가 finding이 없음을 확인했다([코멘트 #7494048152](https://github.com/zxcv859500/vibereal/pull/97#issuecomment-7494048152)). PR #97은 2026-12-07 19:48:14Z에 merge commit `22e7828bb6e3b11191ce6ad3c02433cfb9e5273f`로 병합됐다. exact-head Actions status는 없고 결과는 로컬 Linux 근거다. [명령·로그·해시·범위](verification/qa03-corrupt-autosave-recovery-linux-20261207/summary.json). 강제 종료/전원 손실과 Mac/Windows filesystem·GUI 인수는 별도다.
> **2026-12-07 · QA-03 OBJ 가져오기 자식 종료·취소 Linux 표적 검사·PR #95 병합:** 요청 전체를 받은 자식의 종료와 대기 중 desktop context 취소 모두 오류·빈 장면 결과를 반환하며, 후속 정상 가져오기가 새 자식에서 성공한다. Go 표적 normal/race가 통과하고 기본 회귀에서는 opt-in 검사를 skip한다. 독립 리뷰는 정확한 head `76a2bbe54bb8bfd641238ead819c0733ec473123`에서 추가 finding이 없음을 확인했다([코멘트 #7493820300](https://github.com/zxcv859500/vibereal/pull/95#issuecomment-7493820300)). PR #95는 2026-12-07 19:39:12Z에 merge commit `d260532c7032fba9f13aeb426fc28354fc59d441`로 병합됐다. exact-head Actions status는 없고 결과는 로컬 Linux 근거다. [명령·로그·해시·한계](verification/qa03-obj-child-crash-linux-20261207/summary.json). 실제 parser 내부 fault, 저장 프로젝트 복구, 장시간 soak, GPU/device-loss 및 Mac/Windows GUI·파일시스템 인수는 별도다.

> **2026-12-07 · PHYS-03 회전 키네마틱 발판 접촉점 수평 이송 Linux 검사·PR #92 병합:** 실제 simulation에서 90°/초로 yaw 회전하는 키네마틱 발판과 정지 대조군을 비교해, 발판의 접촉점 각속도가 컨트롤러를 접선 방향으로 이동시키는 것을 확인했다. `behavior.test.cjs`·`physics.test.cjs` 표적 50/50, 두 구문 검사와 diff 검사가 통과했다. 독립 리뷰는 정확한 head `a4665158c9a3945776b8de52960111b222c4c535`에서 추가 finding이 없음을 확인했다([코멘트 #7493156994](https://github.com/zxcv859500/vibereal/pull/92#issuecomment-7493156994)). PR #92는 2026-12-07 19:11:05Z에 merge commit `2979be5ee70a35115c898648cd15f15dba024b23`로 병합됐다. exact-head Actions status는 없고 결과는 로컬 Linux 근거다. [검증 로그·범위](verification/phys03-rotating-platform-linux-20261207/summary.json). pitch/roll, 회전 지지체 점프 상속, 고속 충돌·보간과 Mac/Windows 인수는 별도다.
> **2026-12-07 · PHYS-03 경사면 지지 한계 Linux 표적 검사·PR #90 병합:** controller simulation에서 60° 정적 경사 오르막을 확인하고, 이동 입력 해제 후 jump/no-jump 대조 실행을 비교했다. 61° 접촉은 지원면으로 거부한다. `tests/behavior.test.cjs`·`tests/physics.test.cjs` 49/49와 구문·diff 검사가 통과했다. 별도 PR 리뷰 코멘트 [#7492902389](https://github.com/zxcv859500/vibereal/pull/90#issuecomment-7492902389)에서 추가 finding이 없음을 확인했다. PR #90 head `533b3a292840d97992e329c4bc5fa1f5989f3034`는 2026-12-07 18:59:03Z에 merge commit `30cb29fadefc5465272919a28cccb47fe97b0a19`로 병합됐다. [로그·한계](verification/phys03-slope-range-linux-20261207/summary.json). 움직이는 경사 지지체·다른 collider 조합, 고속 충돌·보간과 Mac/Windows 실제 인수는 남는다.
> **2026-12-07 · PHYS-03 키네마틱 이동 발판 Linux 구현·PR #88 병합:** 컨트롤러는 이동 발판 접촉점의 선·각속도로 지면 수평 이동을 이어가고 점프 시 수직 속도를 상속한다. 정적 바닥과 접촉이 겹치면 비정적 지지체를 선택한다. 집중 Node 검사 47/47, 구문 검사와 PR 전체 diff 검사가 통과했고, 이전 코드에서 새 이동·점프 및 혼합 접촉 회귀 실패 2+1건을 재현했다. 독립 리뷰 세 회차에서 두 코드/기준선 finding과 두 evidence finding을 수정했고 최종 코멘트 [#7492215583](https://github.com/zxcv859500/vibereal/pull/88#issuecomment-7492215583)에서 무발견을 확인했다. PR #88 최종 head `8bad43838f0f3b7908341171468b09fc8f40c557`는 2026-12-07 18:36:41Z에 merge commit `bbcc7c9f7247260b5d3733514b65a65c924fa6cd`로 병합됐다. 정확한 명령·로그·해시는 [검증 요약](verification/phys03-moving-platform-linux-20261207/summary.json)에 기록했다. exact-head Actions status는 없고, 전체 suite·macOS/Windows native·GUI/GPU·실기기 및 실제 회전 발판 인수는 별도다.

> **2026-12-07 · EDIT-02 브라우저 컴포넌트 상세 Linux 구현·PR #85 병합:** 엔티티 디테일에서 공용 카탈로그의 표시·충돌체·감지 영역·플레이어 조작을 추가·수정·삭제한다. 각 폼은 장면 검증을 거쳐 한 번에 적용되며 초안 취소·Undo/Redo·자동 저장을 연결했다. Chromium/SwiftShader 표적 브라우저 흐름, Node 610/610, Go 카탈로그·인증 검사, `go vet`, 구문·diff 검사가 통과했다. 첫 리뷰 P2 코멘트 #7490649159의 마지막 컴포넌트 제거 오류를 수정했고 재리뷰 코멘트 #7490777411에서 추가 finding이 없음을 확인했다. PR #85 최종 head `1f80f6acf4d53c395239a6ec17b2130fb2f94c89`는 2026-12-07 17:43:07Z에 merge commit `384410b30bce052d127a6c4bdeee821357b56690`로 병합됐다. exact-head Actions run #65 (`47881852905`)는 마지막 확인 때 pending/jobs 없음이며 `gh pr checks`에는 status check가 없었다. 실행을 기다리거나 재실행하지 않았고 로컬 결과를 GitHub status로 게시하지 않았다. [로그·해시·리뷰·병합·범위](verification/edit02-browser-component-details-linux-20261207/summary.json). 선택적 전체 브라우저 suite는 미완료이며 GPU 실기기와 Mac/Windows native GUI·GPU 인수는 별도다.

> **2026-12-07 · EDIT-02 collider/trigger 형상 드래그 핸들 Linux 구현·PR #67 병합:** 선택한 shape의 중심 핸들은 root/compound-part 로컬 offset을 편집하고 크기 핸들은 상자·메시 축별 크기, sphere의 최대 축 기준 반지름, capsule X/Z 반지름·Y 높이를 제약 안에서 편집한다. 포인터 이동 중 authored scene을 바꾸지 않고 release에서 editor의 단일 change 경로로 undo·자동 저장에 연결하며 취소는 preview를 버린다. 겹치는 collider/trigger 핸들을 분리했고 sphere 경계·비균일 크기를 검사했다. 표적 Node 36/36, JS 구문 검사 3/3, diff 검사가 통과했다. PR #67 최종 head `62402fa3ce7779dc3eaa0cac787617b94596eec0`는 별도 Conversation 무발견 리뷰 코멘트 #7483224436 뒤 2026-12-07 13:17:28Z에 merge commit `972425e8ceb9df90801055431cf6afd491efeda2`로 병합됐다. workflow run/status check는 없다. [검증 근거·리뷰·병합·플랫폼 한계](verification/edit02-shape-handles-linux-20261207/summary.json). 실제 GPU/browser 입력과 macOS·Windows native GUI/GPU·패키지 저장/재열기는 외부 인수다. 계층 아웃라이너·컴포넌트 상세·참조 검색은 EDIT-02에 남는다.

> **2026-12-07 · PHYS-03 경사면 오르막 점프·PR #50 병합:** 경사면을 따라 오르는 중에도 접촉면 법선과 접촉점에서의 지지체 상대 속도로 접지 상태를 판정해 점프 입력을 허용한다. 점프해 지지면에서 멀어지면 접지로 되돌아오지 않는다. 15° 경사 오르막 점프와 회전 지지체 상대 속도 회귀를 포함해 `tests/behavior.test.cjs` 및 `tests/physics.test.cjs` 44/44, JavaScript 구문 검사와 diff 검사가 통과했다. PR #50 최종 head `48f5a3e7ea03968b82da5ceb06e48e2924165d22`는 별도 PR Conversation 리뷰 코멘트 #7478070982에서 추가 finding이 없음을 확인하고 merge commit `d26d371d4c432f15784181ae2082edf5f35ccf64`로 병합됐다. [명령·로그·범위](verification/phys03-slope-jump-linux-20261207/summary.json). 일반 경사각 전 범위와 macOS/Windows native·GUI/GPU·실기기 인수는 미검증이다.

> **2026-12-07 · PHYS-03 행동 14 업데이트 이벤트·힘 적용 Linux 구현:** `update`는 매 120Hz 물리 고정 틱에서 적분 전에 활성 규칙 문맥별로 실행하고, `applyForce`는 활성 동적 강체 중심에 월드 힘(N, 축별 -100~100)을 한 물리 틱 동안 적용한다. 지속 힘은 once를 끈 update 규칙으로 만든다. 일반 규칙·상태 머신 전이·프리팹 런타임과 AI/native 버전 승격·체크포인트 경로를 연결했다. 표적 Node 94/94, Go 5개, `go vet ./internal/studio`, Windows production CPU validator 및 macOS 소스 검사, 문법·gofmt·diff 검사를 통과했다. 로컬 Linux 결과는 GitHub status check가 아니며 Mac/Windows 실제 빌드·GUI/GPU·기기 인수는 미실행이다. [구현·검증 근거](verification/phys03-continuous-force-linux-20261207/summary.json).

> **2026-12-07 · PHYS-03 행동 13 각속도 설정 Linux 구현·PR #41 병합:** `setAngularVelocity`는 프로젝트 형식 13·장면 형식 12 이상·행동 형식 13에서 활성/부착 동적 강체에 월드 XYZ 각속도(도/초)를 축별 -720~720으로 설정한다. 잠든 본체를 깨우고 선속도는 보존한다. 정적·키네마틱·controller 대상과 프로젝트 공용 함수 사용은 거부하며 프리팹·compiled program 실행, AI schema, macOS/Windows validator와 버전 승격까지 연결했다. 전체 Node 585/585와 행동 13 체크포인트 회귀 12/12, 표적 Go 행동·AI·프리팹 검사, `go vet`, Windows production CPU validator·macOS source wiring, JS 문법·gofmt·diff 검사가 통과했다. 넓은 Go 선택은 Windows ARM64/x64 prefab export fixture가 필요한 엔진 버전 리소스 부재로 해당 테스트만 실패했다. 로컬 결과는 GitHub status check가 아니다. PR #41은 최종 head `72d789509b4fb3c3d0e3f16c6caf409521d5f576`에서 일곱 회차의 별도 PR Conversation 코멘트 리뷰를 거쳐 2026-12-07 06:59 UTC에 merge commit `93b42bb8b44deb90fdfdb6af2f3b99b684e06046`로 병합됐다. 마지막 리뷰 코멘트 #7474457199에는 추가 finding이 없다. PR #41 코드 head `5538e4d`에서 자동 실행된 Actions run #45는 문서 guard 성공 뒤 `package-release`에서 실패했다. Windows x64/ARM64 교차 빌드에서 세 그룹의 오류가 났다. `behavior_editor.cpp:99,198,679`의 `std::string::starts_with`는 설정된 C++17에서 지원되지 않고, `project_save_dialog.cpp`의 `behaviorui::forms`·`text`·`wide`·`migration` 식별자가 해석되지 않으며, `savegame_slots_dialog.cpp`와 `project_generations_dialog.cpp`의 `ListBox_*` 함수도 선언되지 않았다. 실패 위치는 모두 base와 같으며 `behavior_editor.cpp`의 PR 변경은 별도 catalog-version 검사 12→13 한 줄이다. run artifact를 보존했으며 Mac CPU 인수, Linux 전체 regression과 Windows host 검사는 건너뛰었다. [명령·로그·해시·플랫폼 한계](verification/phys03-angular-velocity-linux-20261207/summary.json). Xcode/Mac native build·GUI/GPU/device, Windows GUI/toolchain/device 인수는 Linux에서 검증하지 않았다.

> **2026-12-07 · Mac FunctionEditor 구문 blocker 수정:** PR #38에서 `native/desktop/macos/FunctionEditor.m:68` 문자열 기본값 뒤의 불필요한 `]`를 제거했다. PR #36 Actions artifact에서 수집된 기존 오류를 바로잡았으며 actor/number/boolean/string 기본값과 다른 입력 경로는 유지했다. 회귀 소스 가드는 Node 1/1 통과했다. 독립 리뷰 코멘트 #7472939636은 추가 finding 없음을 확인했고 최종 head `a03767ccf7667f42f0d6a72133a1c2b92fb674af`는 merge commit `7bd22c68a678cbe6ad40aaf2b872b51172ad4f7f`로 병합됐다. `[skip ci]`로 exact-head Actions run은 없다. Cloud Linux에는 Xcode/Apple SDK가 없어 실제 macOS build·GUI 인수는 여전히 미검증이다. [진단 artifact·수정·검증·제한](verification/macos-function-editor-syntax-linux-20261207/summary.json).

> **2026-12-07 · PHYS-03 PR #36 병합 마감:** 최종 head `661885226fafd9f7074813d2f5fd780992c32591`는 merge commit `7eee25d06520c3126d4f34545fb129a9641ccddd`로 병합됐다. 독립 리뷰 1차가 지적한 카탈로그 버전 11을 기대하던 QA wrapper 7개를 12로 갱신하고 회귀 가드를 추가했다. 별도 대화 코멘트 #7472671340의 2차 리뷰는 이전 P1 해결과 추가 actionable finding 없음을 확인했다. 로컬 quota-free Linux 검증은 통과했다. exact-head Actions run #47755658084의 변경 가드는 통과했지만 macOS package build는 `native/desktop/macos/FunctionEditor.m:68`의 불필요한 `]` 오류로 실패했고 Linux full regression·Windows host 단계는 건너뛰었다. 이 파일은 PR diff에 없고 base `199efe307e05c695f2c3178b7ad87f5ee76f68b2`와 동일하다. 후속 PR #38은 merge commit `7bd22c68a678cbe6ad40aaf2b872b51172ad4f7f`로 구문 오류를 수정했다. 실제 macOS 빌드 검증은 아직 미실행이다. [검증·리뷰·실패 artifact·플랫폼 경계](verification/phys03-linear-velocity-linux-20261207/summary.json).

> **2026-12-07 · PHYS-03 선속도 지정 행동 12 Linux 구현:** `setVelocity`를 추가해 활성·부착된 동적 강체의 월드 XYZ 선속도(m/s)를 축별 -100~100으로 지정한다. 프로젝트 형식 13·장면 형식 12 이상, logic.version 12를 요구하며 잠든 본체는 깨우고 각속도는 보존한다. 정적·키네마틱·controller 대상과 프로젝트 공용 함수 사용은 거부한다. AI·일반 규칙·프리팹·compiled program, Go/JavaScript/macOS/Windows 저장 및 버전 승격 경로를 연결했다. 초기 표적 검사에서 드러난 형식 12 표현식 상한과 프리팹 버전 허용 누락을 수정했다. Linux Node 76/76, Go 표적 normal/race 3개씩, Go vet, Windows production CPU validator와 macOS source promotion 검사, JavaScript 문법·diff 검사가 통과했다. [명령·계약·제한](verification/phys03-linear-velocity-linux-20261207/summary.json). Xcode/Mac native UI·player·manifest, Win32 UI/toolchain·player·manifest, GPU 및 실기기 인수는 각 OS 환경이 필요하다.

> **2026-12-07 · Mac helper의 최신 컴파일 오류를 루트에서 수정:** GitHub Actions run #42 (`fc8a498ec8a6e19a1112c941504e6f27aa940ee4`)가 macOS `BehaviorValidation.m:147`의 `compositeType` 미선언으로 실패했다(artifact `16028433299`). `native/desktop/macos/BehaviorValidation.m`에 문자열 형식을 확인하는 정적 판별기를 정의하고 루트 Node 회귀 가드를 추가했다. 표적 검사 1/1, 소스 순서 확인, `node --check`, `git diff --check`가 통과했다. PR #34 exact head `20b3ceed854da848c557742b170668e9858e4271`는 no-finding 리뷰 코멘트 #7471970670 후 merge commit `e57a2111c873f216fd0e00f28726e8d73c66d107`로 병합됐다. 해당 head의 Actions run/status는 없으며 로컬 결과는 GitHub status check가 아니다. 현재 환경은 Linux이며 `xcodebuild`·`xcrun`이 없어 Objective-C/macOS SDK 컴파일은 확인하지 못했다. Mac player·manifest v5, GUI/GPU·파일시스템·패키지 재시작 및 Windows 실기기 인수는 별도 선행조건이다. [최신 실패·수정·검증 경계](verification/macos-behavior-validation-helper-linux-20261207/summary.json).

> **2026-12-07 · Mac helper 루트 source blocker 수정:** PR #28 병합 `425c66b577502bf75d6576fc926919e529e4deca` 이후 `VRComponentTypesEditor`가 superclass의 공개 `body` 프로퍼티를 사용하도록 고쳤다. Linux Node 회귀 가드는 1/1을 통과했다. PR #29는 리뷰 findings 두 건을 별도 댓글로 반영·재리뷰하고 no-finding 댓글 #7470464801로 마감한 뒤 merge commit `50ae704bda5fbb80a1605b96e388de8007b41eda`로 병합됐다. run #39 artifact에서 `_body` 미선언을 확인했고 수정 전 PR #28 head run #41의 Mac package-release도 실패했다(artifact `16023993218`, SHA-256 `ee781031c48a47351eef32e2d95ee877e101e06fbdacbe4b16a53d67b32ec12f`). 수정 후 실제 Xcode 빌드는 실행하지 않아 Mac player·manifest v5 생성과 GUI/GPU·파일시스템·패키지 재시작 수용은 여전히 별도다. Windows x64/ARM64 toolchain·manifest와 양 OS 실기기 인수도 남는다. [수정·근거·제한](verification/macos-component-types-editor-linux-20261207/summary.json).

> **2026-12-07 · CORE-06 canonical-root Linux lifecycle 재검증:** root source tree 790개 파일(SHA-256 `e7c64b9d6992343719084b39c451d2c66469e3804bd4e7119e6ee697a58b02cb`)에서 Node visit/physics lifecycle 94/94와 Goja child/world/behavior/UI/host·process save restore 6개가 통과했다. `build/workspaces/game-ui` 아래 추적 제품 파일은 0개다. PR #28과 source-correction PR #29는 merge commit `425c66b`와 `50ae704`로 합쳐졌다. 동적 물리 membership/rollback, 실제 접촉 후 projectile/enemy 제거와 drop 생성, disable/destroy 취소·resource cleanup, 재방문/reset 정책, 별도 host/process 재개를 확인했다. Mac Xcode/player/manifest·native GUI/GPU/device acceptance와 Windows x64/ARM64 toolchain/player/manifest·반복 여행/재시작 acceptance는 남는다. [현재 루트 검증](verification/core06-current-root-linux-20261207/summary.json).

> **2026-12-07 · AI-01 canonical-root 프로젝트 문맥 재검증:** PR #30 merge commit `290fca636f22bf45d1231577bdad31f3be813b16`를 기준으로 Go 표적 검사 normal 1.180초/race 9.018초·vet과 native source-wiring 20개가 통과했다. 기본 현재 레벨 범위, 명시적 전체 프로젝트 opt-in, 512 KiB 거절을 확인했다. 장면·규칙 patch는 현재 편집 레벨과 공용 함수에만 적용되고, 프로젝트 Game UI는 별도 쓰기 대상으로 한 번의 변경·undo에 포함된다. 다른 레벨의 장면 내용은 읽기 전용이며 모델 정점·면과 PNG 바이트는 보내지 않는다. 현재 790개 제품 파일의 tree SHA-256은 `e7c64b9d6992343719084b39c451d2c66469e3804bd4e7119e6ee697a58b02cb`; 중첩 개발 경로 추적 제품 파일은 0개다. PR #31은 두 차례 수정·재리뷰 뒤 no-finding 댓글 #7470861394와 merge commit `b6277991ce2b7760b1b554db9de9f30a7544a382`로 마감했으며 exact head의 Actions run/status는 없었다. Mac/Windows UI와 실제 OpenAI/Ollama provider 인수는 별도다. [현재 루트 검사·정책·제한](verification/ai01-current-root-linux-20261207/summary.json).
> **2026-12-07 · AI-01 current-root full-suite closeout:** canonical-root source `3af504de0335ed6bb54a1e37244d563d923abbfb`의 quota-free Linux 실행에서 29/29 명령, Node 594/594, `go vet ./...`가 통과했고 AI project-context·scope·settings·Game UI의 일곱 Go 테스트가 normal/race 로그 모두 pass다. 후속 현재 루트 검사 normal 1.324초/race 10.233초, `go vet ./internal/studio`, native/web UI source wiring 20/20도 통과했다. Windows settings 안내는 512 KiB 한도와 모델 정점·면/PNG 원본 제외를 명시한다. 제품 Go/native/web source paths는 3af504d와 current main이 동일하며 PR 변경은 source-wiring assertion wording만 보정했다. AI-01 closeout PR #60은 exact head `3c6d7c69543985ba122abf9a6b72edb054b2b953`에서 review comment #7481220940의 무발견 확인 후 merge commit `b36c2625d61d8178fe6c6e9c22115dfdf4aabde1`로 병합됐다. 실제 OpenAI/Ollama API와 Mac/Windows AppKit/Win32 build·UI·device acceptance는 외부 선행조건이다. [AI-01 current-root·재검사](verification/ai01-current-root-linux-20261207/summary.json) · [전체 QA 근거](verification/qa02-current-root-linux-20261207/summary.json).
> **2026-12-07 · AI-02 canonical-root/current-root revalidation:** canonical-root source `3af504de0335ed6bb54a1e37244d563d923abbfb`의 quota-free full run은 29/29 명령과 Node 594/594를 통과했고 AI agent/context의 focused Go 테스트 12개가 normal/race 양쪽에서 pass다. current root에서 같은 12개 focused tests normal 1.499초/race 11.202초, `go vet ./internal/studio`, `tests/ai_context_scope_native.py` 20/20, `node --check web/editor.js`도 통과했다. 재검사 로그와 SHA-256은 근거 summary에 보존했다. AI-02 evidence PR #62 head `35dc4ff758caa0c57524348de5c69f6234b3697b`는 무발견 리뷰 코멘트 #7481704370 후 merge commit `00b5cc05df419b33c108a2f5a36e073d559bc4c7`로 2026-12-07 12:16:13Z에 병합됐다. 구현은 최대 4단계, 각 단계 project validation, invalid OpenAI step 1회 retry, 실패/취소 부분 적용 폐기, 최종 1회 undo를 지원한다. 현재 main Go/native/web implementation paths는 full-run source와 일치하며 test guard는 현재 copy와 맞춘 뒤 다시 실행했다. 실제 provider call 및 Mac/Windows UI/build/device acceptance는 외부 선행조건이고 automated playtest는 AI-04다. [current-root outputs](verification/ai02-agent-linux-20261206/current-root-linux-20261207/) · [AI-02 revalidation](verification/ai02-agent-linux-20261206/summary.json) · [full QA logs/manifest](verification/qa02-current-root-linux-20261207/summary.json).

> **2026-12-07 · PROJECT-04 current-root 재검증:** 현재 루트 제품 트리 789개 파일의 SHA-256은 `9cd165eb08f1369bbf1e8e63699943e15e1f0c6f51e447eb68b7072ba688e4ed`다. PROJECT-04 관련 루트 소스 15개는 전체 Linux 실행의 commit `44f5346`와 바이트 단위로 동일하다; 이전 PROJECT-04 snapshot 이후의 형식 13 지문 변경 두 파일은 이미 그 전체 run에 포함됐다. 현재 Go normal/gameplayer/race 표적 검사와 vet도 통과했다. 후속 canonical-root full QA source commit `3af504de0335ed6bb54a1e37244d563d923abbfb`는 29/29 명령을 통과해 PROJECT-04 전체 Linux 검사를 포함하며, 현재 main까지 product source 경로 변경은 없다. [후속 full run·해시·로그](verification/qa02-current-root-linux-20261207/summary.json). race는 tmpfs에서 408.493초에 끝났다. 이전 `_body` 소스 오류는 수정됐다. 이후 run #42에서 별도의 `BehaviorValidation.m` 내 `compositeType` 미선언이 발견되어 루트 소스에 판별기와 Node 가드를 추가했다. Linux 표적 가드는 통과했지만 Xcode가 없어 실제 Mac 컴파일은 아직 확인하지 못했다. Mac Universal player·manifest v5 생성 및 GUI/GPU·파일시스템·패키지 재시작 수용은 Xcode/device 환경에서 남는다. Windows x64/ARM64 toolchain·manifest와 양쪽 native GUI/GPU·실기기 인수도 남는다. [최신 helper 검사](verification/macos-behavior-validation-helper-linux-20261207/summary.json) · [현재 루트 검증](verification/project04-current-head-linux-20261207/summary.json) · [전체 QA·선행조건](verification/project04-linux-closeout-latest-20261206/summary.json). HTML persistent save는 별도 미지원 계약이다.

> **2026-12-07 · WORLD-01 canonical-root 표적 재검증:** PR #16에서 `build/workspaces/game-ui`의 최신 제품 파일을 루트로 승격한 뒤 현재 `main`의 해당 중첩 경로는 추적 파일 0개다. 현재 루트의 제품 트리는 789개 파일이며 SHA-256 `9cd165eb08f1369bbf1e8e63699943e15e1f0c6f51e447eb68b7072ba688e4ed`다. 방문·레벨·실행 프로그램 Node 표적 검사 94/94, host/UI·별도 프로세스 세이브 재개 3개, 컴파일된 Goja simulation/physics/UI checkpoint 복원이 통과했다. 최신 전체 QA 및 과거 WORLD-01 실행과 달라진 충격량 물리 파일도 현재 루트에서 검사했다. Mac helper run #39/#41의 `_body` 오류는 당시 상태였으며, 공개 `body` API 사용 수정은 [별도 근거](verification/macos-component-types-editor-linux-20261207/summary.json)에 기록했다. Xcode/player·manifest 재생성과 양 OS 실기기 GUI/GPU·패키지 재시작 검증은 미완료다. [검증·정책·해시·제한](verification/world01-current-root-linux-20261207/summary.json).

> **2026-12-07 · PHYS-03 충격량 행동 첫 Linux 구현:** 행동 11 `impulse`는 활성·부착된 동적 강체의 질량 중심에 월드 XYZ 선형 충격량(kg·m/s, 각 축 -100~100)을 한 번 적용한다. controller·정적·키네마틱 대상 및 프로젝트 공용 함수 사용은 거부한다. 레벨·프리팹 행동/함수 검증, 프로젝트 형식 13·장면 형식 12 저장, AI schema와 컴파일된 런타임을 연결했다. compiled program·프리팹의 opaque actor input은 `body` 또는 `collider`를 요구하고 명시적인 `controller` 보장은 거부한다. 알려진 레거시 `Object.Body`와 `requiresCollision:true` 함수 인자를 지원하며 실제 동적·비조작 대상은 바인딩 이후 검사한다. 1차 리뷰의 수면 본체 P1·입력 witness P2를 수정했다. 2차 리뷰의 레거시 Object.Body·requiresCollision 호환성 및 collider+controller 입력 허용 문제를 수정했다. 정확한 코드 head `4c8b7dc` 재리뷰에서는 추가 지적이 없었다(PR 코멘트 #7469198473). 후속 문서 리뷰 #7469277399가 잡은 오래된 대기 상태와 실패 artifact 개수 불일치는 이 기록에서 바로잡았다. Linux Node 81/81, 표적 Go 4개, Go vet, Windows native CPU C++ 컴파일·버전 승격 검사가 통과했다. PR head `07c14b7` run #29, 수정 코드 commit `6b4c312` run #30, 현재 구현 head `3323e3e` run #33은 Mac helper 빌드 중 기존 `ComponentTypesEditor.m`의 `_body` 미선언으로 실패했다. 해당 파일은 PR diff 밖에 있고 루트 승격 전 nested 소스부터 있었다. 별도 작업으로 남긴다. 그 뒤 문서 전용 head `ab67f19`의 run #32와 `4c8b7dc`의 run #34는 문서 guard만 통과하고 Mac·Linux·Windows QA 작업은 건너뛰었다. PR #26 문서 마감 head `d93d49d`의 run #37은 문서 guard 통과 후 같은 기존 Mac helper `_body` 오류로 실패했으며 Linux·Windows QA는 건너뛰었다. Mac AppKit/Windows prefab UI harness, GUI/GPU·실기기 인수는 미실행이다. PR #25는 최종 검토 head `07e99238ddb381d7c50ef02908cba2ffe4213ce7`에서 2026-12-07 01:55 UTC에 merge commit `d8ad52d27992f5998f3fe024d7de63867258f889`로 병합됐다. 코드 재리뷰와 후속 문서 검토의 별도 PR 코멘트에는 추가 actionable finding이 없다. [실행·리뷰·CI 실패·해시·범위](verification/phys03-world-impulse-linux-20261207/summary.json). PHYS-03 전체 완료로 간주하지 않는다.

> **2026-12-06 · PHYS-02 mesh-to-mesh overlaps PR #21 병합:** 행동 형식 10 `overlaps`에서 static mesh 삼각형 표면 교차를 검사한다. 별도 PR 댓글 리뷰 5라운드에서 성능·정확성 finding 네 건을 수정하고 마지막 head에 추가 finding이 없음을 확인했다. 최종 head `0216448f697de3d49652626034ee4cb11c12b12e`는 merge commit `bde492610d0b9e17e78bfe7216ae5e3e8c780844`로 병합됐다. 전체 Node 566/566, 표적 50/50, Goja·AI schema 2/2, `go vet`이 통과했다. GitHub run #22는 macOS `package-release` exit 1로 실패했고 artifact quota 때문에 원시 로그가 업로드되지 않아 원인은 미확정이다. 재실행하지 않았고 로컬 검증은 GitHub check가 아니다. [리뷰·검증·병합](verification/phys02-mesh-overlaps-linux-20261206/summary.json). renderless gizmo와 부모 변환 결과 대조, native Mac/Windows 빌드·GUI/GPU·지원 기기 인수는 별도 환경에서 남아 있다.

> **2026-12-07 · 최신 제품 소스를 프로젝트 루트로 승격:** 종전 `build/workspaces/game-ui`의 최신 제품 코드와 테스트·도구·포함 리소스를 루트로 옮겨 단일 개발 트리로 정리했다. PR #16 merge commit `7765219fd72f5802fe4e82ed0bc262c9a20e93d5` 이후 현재 `main`에는 루트 제품 소스 789개, 이전 중첩 경로의 추적 제품 파일 0개가 있다. 루트 전용 예제, 진행·리뷰 기록, 과거 검증 자료는 보존하며 이전 경로를 가리키는 과거 근거는 당시 실행 위치를 뜻한다. [마이그레이션 검증·리뷰 로그](verification/project-root-layout-20261207/summary.json).


> **2026-12-07 · QA-02/PR #13 병합 마감:** 누적 PR #13(42 commits, 1,009 files)은 final head `1413d990382b6a18914e159160e8d7aaab12cb31`에서 merge commit `df86c295d90be58b20e3127ccc84077d04200b4f`로 병합됐다. 제출 리뷰·인라인 스레드·대화 코멘트와 현재 head의 `pull_request` run·combined status는 없었다. 제품 소스 `44f5346ba4dabd244903b2cdff4ef937c30e6d9b`의 quota-free Linux 전체 29/29 명령은 2,169.714초에 통과했고 Node는 554/554였다. Mac/Windows artifact 의존 테스트 4개를 명시 제외했으며 Actions quota와 Docker 컨테이너를 사용하지 않았다. [전체 실행](verification/local-linux-ci-qa02-pr13-fixed-current-20261207/summary.json) · [병합·검증 경계](verification/qa02-pr13-merge-closeout-20261206/summary.json). 앞으로는 하나의 작업 단위만 PR로 올리고 서브에이전트 리뷰, 수정·재리뷰, 병합 상태 확인을 거쳐 다음 작업으로 이동한다. 상세 절차는 루트 `AGENTS.md`에 기록했다.

> **2026-12-07 · QA-02 canonical-root 전체 quota-free Linux 회귀:** source commit `3af504de0335ed6bb54a1e37244d563d923abbfb`의 root product tree 794개 파일(SHA-256 `35fd42014822354ccbd7139e9aa6d0503a1945ce966b5da585c08ad3e9874aed`)에서 29/29 명령이 통과했다(1,942.931초). Go normal/gameplayer/race/vet은 143.022/139.543/1,473.546/2.749초, Node 594/594, Python 전체 검사와 후속 runner metadata 표적 검사 6/6이 통과했다. Go race는 `internal/studio` 1,284.163초가 가장 길고, 실제 authoring host/actor 왕복 150.370초·방문 이력 왕복 93.620초·세이브 슬롯 프로세스 재시작 89.010초가 최장 테스트였다. 오래된 Mac/Windows artifact 네 테스트 그룹은 명시 제외했다. Docker image는 CA 인증서를 전달한 뒤 빌드됐지만 rootless VFS가 `/usr/libexec/gcc`를 새 레이어로 복제하다 공간 부족으로 컨테이너 생성을 못 했다. 따라서 검증은 Docker가 아닌 host-local Linux/tmpfs에서 실행했고 Actions quota나 GitHub status는 사용하지 않았다. enabled automation schema에는 webhook discovery와 `triggers` 입력이 없어 이벤트 기반 wakeup/status publish는 외부 service·credential이 필요하다. [전체 결과·명령·로그·해시·duration profile·Docker 시도·PR 마감](verification/qa02-current-root-linux-20261207/summary.json). PR #52 final head `8d6a26c3664da2897d2d781852329cf3bce2f2c5`는 별도 top-level 코멘트 #7480019872의 무발견 리뷰 뒤 merge commit `f27564d510ce5609683513b7f5e002573b87d24d`로 병합됐다. exact head의 Actions run/status는 비어 있고 로컬 결과는 GitHub check가 아니다. macOS/Windows same-tree packaging, GUI/GPU·지원 기기 인수는 해당 OS 환경에 남는다.

> **2026-12-06 · 당시 QA-02 PR 작업 단위·병합 게이트 감사:** PR #13은 현재 head `56fcf90a2704277ff13018e82b343947e1523b59`에서 open/unmerged이고 39개 커밋·948개 파일(+398,609/-1,208)을 모은 누적 PR이다. 단일 작업 단위 PR이 아니며 현재 head에 GitHub review, workflow run, combined status check가 없다. 전체 29-command quota-free 실행은 `134d9d3` snapshot에 해당하고, 최신 head 전체 재실행은 기록되지 않았다. 자동화는 검사 완료만으로 다음 작업을 시작하지 않고 PR 병합 뒤에만 의존 순서를 이어가도록 갱신했다. [상태·범위·자동화 근거](verification/qa02-pr-work-unit-gate-20261206/summary.json).

> **2026-12-06 · QA-02 latest-source first-open fix:** A host starting from its in-memory template now permits its first project open/save without an earlier stored revision; existing stored-revision and external-change conflict guards remain. Updated the stale component-catalog assertion from v7 to v9. Focused Go normal/race, vet, editor build, the real editor/enginechild pipe, and all 29 quota-free Linux commands passed at `44f5346`. Four stale Mac/Windows artifact tests were explicitly skipped. [Findings, fixes, logs and limits](verification/qa02-pr13-first-open-fix-20261206/summary.json).

> **2026-12-06 · PHYS-02 renderless collider/trigger 뷰포트 미리보기 PR #23 병합:** 선택한 renderless 엔티티에 collider/trigger 영역을 표시하며 box·sphere·capsule·static mesh·compound parts와 부모 affine 변환을 physics shape와 대조했다. PR #23 세 차례 별도 코멘트 리뷰에서 native snapshot 윤곽선 누락과 camera-facing ribbon 문제를 수정했고 마지막 리뷰(#7467283699)에서 추가 finding이 없었다. final head `e8a8346184673b668a964d435c2a08585ef6eaaa`를 merge commit `445fca24aad5ad74194194131d2b78d9f548ff9d`로 병합했다. Linux engine 13/13·Node 567/567·syntax/diff 검사가 통과했다. exact-head Actions run #47717869275는 change guard 통과, Mac package-release exit 1, artifact quota로 로그 업로드 실패, Linux/Windows 후속 검사 skip이다. 수동 재실행은 하지 않았고 원인은 미확정이다. [세 리뷰·세 run·검증·병합 기록](verification/phys02-renderless-gizmos-linux-20261206/summary.json). 형상 드래그 authoring handles는 EDIT-02에 분류했다. Native macOS/Windows GUI/GPU/device 인수는 남아 있다.
> **2026-12-07 · PHYS-02 current-root Linux closeout:** 검증 기준 main `92c2161805a01efea7140868946a901f98b50bc0`에서 engine preview 13/13·physics 20/20을 재검사했고, canonical-root full QA source manifest 794개 중 793개가 일치했다. PR #65 head `8e2a27a724340e008dc64f9d52f30811e845246e`는 무발견 리뷰 코멘트 #7482221960 후 merge commit `e2d492760aae07ce2a38b3d0a36980979df87065`로 2026-12-07 12:36:54Z에 병합됐다. [현재 루트·해시·로그](verification/phys02-current-root-linux-20261207/summary.json). Mac/Windows native build·GUI/GPU/device 인수는 외부 조건이다.

> **2026-12-06 · PHYS-02 정적 메시 collider Linux 구현·PR #17 병합:** 일반 엔티티 collider가 inline model 또는 project asset의 삼각형 메시를 사용할 수 있다. `mesh`는 static body에서만 허용하며 경계 상자에서 폭이 있는 축을 authored size로 정규화한다. 폭이 없는 축은 평면으로 유지되고 size가 새 두께를 만들지 않는다. collider offset과 전체 affine 변환을 적용해 Cannon Trimesh로 만든다. 구 collider의 Cannon triangle 접촉과 box/capsule collider·trigger의 0.02-unit prism 접촉을 구현했다. Go/JavaScript validator와 공용 native/AI catalog를 갱신했다. 표적 Node 물리·형식·수명 검사 66/66, 전체 Node 회귀 559/559, Go validator/catalog와 JS 문법 검사가 통과했다. 새 physics world 체크포인트 복원, octree 변경 탐지, inline/asset 참조, affine 변환도 확인했다. 독립 PR 코멘트 리뷰 두 차례에서 첫 P2를 고치고 재검토에서 추가 발견 사항이 없음을 확인했다. 최신 head `2e3aac60aa2ea0cbe6d5ba2eaff71747cad69817`는 merge commit `51ea1cb1becd18977e1d9177bdc8b4c08c9ddc7f`로 병합됐다. [검증·리뷰·병합 근거](verification/phys02-static-mesh-linux-20261206/summary.json). 남음: mesh-to-mesh overlaps 질의, compound collider authoring/runtime, renderless 영역 gizmo와 부모 변환·실제 결과 대조, AppKit/Win32 build·GPU·실기기 인수.

> **2026-12-06 · PHYS-02 복합 collider Linux 구현:** 일반 box/sphere/capsule collider에 collider-local 파트를 최대 7개 더해 body당 최대 8 Cannon shape을 지원한다. 파트는 전체 크기·중심·XYZ 회전을 가지며 body의 질량·재질·충돌 필터를 공유한다. parent affine 변환 적용, contact shape ordinal checkpoint 저장/새 월드 복원, Go/JS validation, catalog v10 strict AI schema, macOS/Windows component form JSON bridge와 사용자 안내를 연결했다. 전체 Node 561/561 및 strict AI schema/collider Go 표적 검사가 통과했다. [로그·해시·제한](verification/phys02-compound-linux-20261206/summary.json). 남음: mesh-to-mesh `overlaps`, renderless collider/trigger gizmo와 부모 변환·실제 결과 대조, native Mac/Windows build·GUI/GPU/device acceptance.

> **2026-12-06 · PHYS-02 compound collider PR #19 병합 마감:** 마지막 리뷰 대상 head `5363f5b4b43f5ce2bab33f9d7fce80d17ac780ed`를 merge commit `cd6afd703e0e340bab9ac880427bf25da17a25df`로 병합했다. 세 별도 PR 코멘트 리뷰에서 v9 잔여 native harness assertion 4곳과 Windows prefab test의 catalog baseline 설명 1곳을 수정했고 final review에는 추가 finding이 없었다. Linux Node 561/561, target 24/24, Go schema/source-contract target 6개, vet과 syntax/diff 검사가 통과했다. 전체 Go package 검사에서 Linux checkout에 없는 Mac `engine.json`·Windows VERSIONINFO 배포 템플릿에 의존한 3개 테스트 그룹은 실패했다. 최신 PR head의 workflow run/status는 없으며 로컬 검증은 GitHub check가 아니다. [검증·리뷰·병합](verification/phys02-compound-linux-20261206/summary.json).


> **2026-12-06 · PHYS-02 Linux capsule·kinematic slice:** Y축 capsule collider/trigger에 이어 컴포넌트 kinematic collider를 authoring, Cannon fixed-step 접촉, timeline 변환, checkpoint capture/fresh-world restore까지 연결했다. Kinematic body는 질량 0이며 동적 body와 접촉한다. Go/JavaScript validator, AI catalog, macOS/Windows timeline capability와 설명서를 갱신했다. Node 75/75, Go schema/catalog, vet, JS/Python syntax, 6개 native source-contract assertion이 통과했다. [키네마틱 근거](verification/phys02-kinematic-linux-20261206/summary.json), [캡슐 근거](verification/phys02-capsule-linux-20261206/summary.json). compound collider, renderless collider/trigger의 부모 변환 편집·뷰포트 기즈모와 실제 결과 대조, AppKit/Win32 build·GPU·실기기 인수는 남는다.

> **2026-12-06 · PHYS-01 충돌 필터·광선 질의 Linux 구현:** collider의 signed 32비트 group/mask 필터와 행동 9 `raycast(actor,dirX,dirY,dirZ,distance)`를 현재 Linux 개발본에 연결했다. 광선은 원본을 건너뛰고 양방향으로 허용된 가장 가까운 본체를 반환하며 Cannon broadphase/월드 상태를 변경하지 않는다. Node 51/51, 실제 Go 컴파일 산출물을 사용한 Goja 실행과 Go 타입 검증이 통과했다. [명령·로그·해시·제한](verification/phys01-ray-query-linux-20261206/summary.json), [필터 근거](verification/phys01-collision-filters-linux-20261206/summary.json). 이 기록 시점 뒤의 진행 항목에서 일반 형상 overlap을 Linux에 구현했다. macOS/Windows 네이티브 폼·GPU·실기기 인수는 남아 있다.

> **2026-12-06 · PHYS-01 일반 형상 겹침 질의 Linux 구현:** 행동 형식 10 `overlaps(actorA,actorB) → boolean`을 실제 Cannon narrowphase에 연결했다. collider/controller box·sphere 형상을 쌍으로 검사하고 양방향 group/mask·active/attached 경계를 적용한다. scratch narrowphase를 물리 월드 것과 분리해 broadphase·접촉 목록·본체 상태를 바꾸지 않는다. Node 34/34, 실제 컴파일 Goja 경로, Go 표적 테스트 4개, `go vet`, Windows CPU 동작 형식 승격 및 macOS 소스 승격 계약 검사가 통과했다. [검증 명령·로그·소스 해시·리뷰·한계](verification/phys01-shape-overlap-linux-20261206/summary.json). AppKit/Xcode·Windows native GUI/GPU·실기기 인수는 각 OS 환경에서 남아 있다.

> **2026-12-06 · PHYS-01 controller-ground 접촉 이벤트:** 예약 ground body를 controller source contactBegin/contactEnd에 포함하고 양방향 collision filter를 적용했다. 원인·해결·Linux Node 544/544 결과는 [검증 기록](verification/phys01-controller-ground-contact-linux-20261206/summary.json)에 있다. macOS/Windows native build·GUI/GPU·실기기 인수는 남는다.

> **2026-12-06 · WORLD-01 방문·저장 정책 Linux 마감:** 방문 간에는 registry/generation·삭제/활성·적용 변환·행동 변수/once·camera·collection/countdown을 보존하고, 동적 물리 운동은 레벨 초기 상태로 reset한다. 레벨 이탈은 wait/task/tween을 취소하고 적용된 변환만 남긴다. 활성 world save는 physics·behavior·UI checkpoint를 fresh host에서 복원하며, portal 취소 흐름은 재개하지 않는다. Node 87/87과 실제 host A→B→A·save-process resume 3개, Goja simulation/physics/UI checkpoint 3개가 통과했다. [근거·로그·해시·OS 선행조건](verification/world01-visit-policy-linux-20261206/summary.json). 전체 WORLD-01은 macOS·Windows native GUI/GPU 및 packaged exit/relaunch acceptance가 남아 있다. HTML persistent save는 별도 미지원이다.

> **2026-12-07 · WORLD-01 canonical-root 전체 회귀 closeout:** 이후 canonical-root source commit `3af504de0335ed6bb54a1e37244d563d923abbfb`에서 quota-free Linux 전체 29/29 명령과 Node 594/594가 통과했고, WORLD-01의 lifecycle/visit-history 소스와 테스트가 그 source manifest에 포함됐다. 표적 실행은 Node 94/94, 실제 host/save-process 3개, compiled-Goja checkpoint 3개 통과다. 현재 main product paths는 검증 source와 동일하다. 이전 Mac helper run #39의 `_body` 소스 오류는 PR #29 merge commit `50ae704bda5fbb80a1605b96e388de8007b41eda`에서 수정됐다. WORLD-01 closeout PR #56은 exact head `e1f8bd83f88eb9d5544f0befd2a62de872f3ccb6`에서 review comment #7480670881의 무발견 확인 후 merge commit `7fbf5d6c9bd013dec88ef4e388463afdf0d65c57`로 병합됐다. Xcode/xcrun으로 최신 Mac player/manifest build 및 Mac·Windows GUI/GPU·filesystem·device·packaged restart acceptance는 아직 외부 조건이다. [WORLD-01 source/hash·과거 오류 정정](verification/world01-current-root-linux-20261207/summary.json) · [전체 run·명령·로그](verification/qa02-current-root-linux-20261207/summary.json). HTML persistent save는 별도 미지원이다.

> **2026-12-06 · CORE-06 당시 개발 경로 Linux lifecycle 마감:** 당시 개발본의 Node 87/87과 실제 enginechild Goja/studio host 6개가 통과했다. prefab/entity 생성 후 실제 contact, 삭제·비활성 전환의 task/tween·registry·physics 정리, 재방문과 새 host save restore를 확인했다. 최신 canonical-root 재실행은 위 2026-12-07 결과에 기록했다. [당시 검증 명령·해시](verification/core06-linux-lifecycle-20261206/summary.json). CORE-06 전체는 Mac Universal/Windows x64·ARM64 player 재생성 및 native GUI/GPU·실기기 반복 왕복/재시작 인수까지 남아 있다.

> **2026-12-07 · CORE-06 canonical-root full regression closeout:** canonical-root source commit `3af504de0335ed6bb54a1e37244d563d923abbfb`의 quota-free Linux 실행은 29/29 명령과 Node 594/594를 통과했다. Full-run Go normal·race logs 모두 CORE-06의 compiled child contact/restore, world/behavior VM, Game UI visit, host visit-history와 save-process restart 등 여섯 테스트를 `pass`로 기록한다. focused current-root Node는 94/94, Go targets 6/6, Mac helper source guard 1/1이다. 제품 경로 source hash와 네 명시적 Mac/Windows artifact fixture skip은 [근거](verification/core06-current-root-linux-20261207/summary.json)와 [전체 run](verification/qa02-current-root-linux-20261207/summary.json)에 있다. 현재 main product paths는 전체 run source와 같다. CORE-06 closeout PR #58은 exact head `5be02ae12db8a4d49608f0c28a3257fa42cd6163`에서 리뷰 코멘트 #7480888120의 무발견 확인 뒤 merge commit `2d55aec8df5bf15e369aa8c0cce87cf3ccacac4e`로 병합됐다. 남은 Mac Universal·manifest v5 및 Windows x64/ARM64·manifest v5 재생성, GUI/GPU·filesystem·device·packaged restart acceptance는 Linux 밖의 선행조건이다.

> **2026-12-06 · PROJECT-03 자동 및 이름 지정 복구 지점:** 자동 세대는 수정 전 SHA-256 문서를 5분 간격·최대 5개·128 MiB로 보관하고, 이름 있는 지점은 별도 저장소에 최대 10개·256 MiB로 보관한다. 두 종류 모두 복구 목록에서 형식·checksum을 검증하며, 이름 지정 지점은 80자 이름·선택 삭제·요청 ID 응답을 지원한다. Linux Go normal/race·`go vet`, portable C++ model 25개, macOS/Windows source wiring 15개가 통과했다. [자동 세대 근거](verification/project03-generations-linux-20261206/summary.json), [이름 지정 지점 근거·한계](verification/project03-checkpoints-linux-20261206/summary.json). AppKit/Win32 build·GUI와 강제 종료·전원 손실·디스크 부족·지원 OS 파일시스템 인수는 남아 있다.

> **2026-12-06 · QA-03 Linux 대형 프로젝트 표적 부하:** opt-in 검사가 format 17 프로젝트 256레벨 × 256객체(총 65,536객체, 10,363,609 bytes)를 생성해 임시 파일 저장·재열기·검증·byte-stable 직렬화 3회를 통과했다. normal 8.369초/race 72.938초이고 기본 regression에서는 0.004초에 skip된다. [명령·결과·한계](verification/qa03-large-project-linux-20261206/summary.json). 세 차례 Linux 파일 왕복은 장시간 soak가 아니다. 저장 프로젝트 복구·GPU/device-loss·native GUI 및 Mac/Windows 파일시스템 인수는 남아 QA-03은 진행 중이다.

> **2026-12-06 · QA-03 손상 OBJ 거부:** enginechild Goja job 경계에서 정상 삼각형 파일은 mesh를 만들고 빈 OBJ, NaN 좌표, 범위 밖 면 인덱스, 지원하지 않는 선 primitive, 2 MiB 초과 파일은 모두 거부했다. normal 0.997초/race 10.260초, 기본 회귀에서는 0.003초 skip이다. [명령·결과·범위](verification/qa03-corrupt-obj-linux-20261206/summary.json). 이 검사는 별도 프로세스 IPC·저장 프로젝트 복구를 포함하지 않는다.

> **2026-12-06 · QA-03 desktop-child OBJ import:** 실제 desktop import 함수를 통해 유효 OBJ가 별도 child/enginewire job을 왕복해 유효 asset scene을 만들고, 같은 다섯 손상 파일은 오류·부분결과 없이 거부되는지 검사했다. normal 0.771초/race 13.474초, 기본 회귀에서는 0.004초 skip이다. [명령·결과·제한](verification/qa03-corrupt-obj-desktop-linux-20261206/summary.json). native GUI, 패키지 앱 및 중간 child crash 인수는 별도다.

> **2026-12-06 · QA-02 수정된 PR #13 소스의 quota-free 전체 실행:** PR 소스 commit `134d9d3`의 `build/workspaces/game-ui` 787개 파일(트리 SHA-256 `651e8c52a873b5892600d187379e42eb6e0c3de894d5415dcd850ee0524d2ff1`)을 host-local `/dev/shm`에서 실행해 29/29 명령이 통과했다. 총 2,088.335초: Go normal/gameplayer/race 160.357/159.462/1,583.496초, `go vet` 2.903초, Node 527/527, Python/portable 검사가 모두 통과했다. race 중 `internal/studio`는 1,219.250초였고 가장 느린 테스트는 실제 authoring host/child/actor 왕복 146.79초였다. 첫 전체 run은 현재 Go 소비자의 sceneVersion 13과 오래된 Python 기대값 12가 어긋나 실패했다. 기대값과 release 문서를 13/contract5에 맞춘 뒤 16/16 표적 Python 검사와 전체 suite가 통과했다. Mac/Windows stale template에 묶인 네 Go 테스트는 명시 제외했다. [최종 전체 결과·로그·duration profile·해시](verification/local-linux-ci-qa02-pr13-fixed-20261206/summary.json), [첫 run의 실패와 수정](verification/local-linux-ci-qa02-pr13-current-20261206/summary.json). Actions, Docker container, Mac SDK/파일은 사용하지 않았으며 macOS/Windows build·GUI/GPU·실기기 인수는 포함되지 않는다.

> **2026-12-06 · QA-02 PR #13 완료 감시 당시 상태:** PR #13은 open/mergeable 상태다. 현재 `[skip ci]` head에는 `pull_request` workflow run이 없다. 연결된 자동화 도구는 event trigger/webhook schema나 Codex 대화 wakeup endpoint를 제공하지 않아 즉시 이벤트 연결은 불가능하다. 최신 head에 하나 이상의 workflow run이 생기고 전부 종료되면 이 대화를 재개하는 시간당 condition watch를 만들었다. [감시 상태와 한계](verification/qa02-pr-watch-20261206/summary.json). 이는 즉시 event delivery나 GitHub status publication을 제공하지 않는다.

> **2026-12-06 · PROJECT-02 format boundary 재검증:** 현 core format 17은 저장/재열기를 통과하고 legacy format 1–13의 project/envelope roundtrip도 normal/race에서 통과했다. 14–16은 release/save/runtime envelope 버전으로만 허용되며 core project에서는 거절한다. 알 수 없는 18+ 및 0도 거절해 migration 없이 향후 데이터를 조용히 다운그레이드하지 않는다. [테스트·로그·해시와 한계](verification/project02-format-boundary-linux-20261206/summary.json). 실제 Mac/Windows 앱의 old/current project import/save acceptance는 해당 OS에서 남아 있다.

> **2026-12-06 · PROJECT-04 최신 Linux closeout:** quota-free current-source full run에서 Go normal/gameplayer/race·vet, Node와 savegame/Python 모델 검사가 통과했다. editor/player 슬롯 저장·복구·migration·revision CAS·첫 accepted frame, 별도 OS 프로세스의 fresh host 복원을 Linux에서 검증했다. 이 환경에는 Xcode/xcrun과 LLVM-MinGW가 없고 실제 native GUI/GPU/앱 종료·재실행은 검사하지 않았다. 남은 인수는 Mac Universal player와 manifest v5 재생성, Windows x64/ARM64 player와 manifest v5 재생성, 각 OS 실기기 GUI/GPU·패키지 재시작이다. [현재 source hash·full-run 근거·정확한 선행조건](verification/project04-linux-closeout-latest-20261206/summary.json). HTML persistent save는 별도 미지원 계약이다.

> **2026-12-06 · CORE-02A 전체 actor 프로필과 명시적 변환:** 여덟 legacy actor의 표시·강체·컨트롤러·게임 센서 기본값을 Go/JavaScript profile에 정의하고 런타임에 연결했다. 같은 profile 표를 AI/native component catalog로 전달한다. 선택 액터 변환은 ID·이름·변환·모델·에셋·색·포탈과 legacy 물리값을 보존해 format 17 `entity`+components로 저장하고 undo/redo를 지원한다. Go normal/race 표적, `go vet`, Node 523/523, native source wiring과 legacy/generic runtime parity가 통과했다. [명령·해시·외부 인수 조건](verification/core02a-full-profile-conversion-linux-20261206/summary.json). AppKit/Win32 실제 빌드·GUI/GPU/package 인수는 Linux에서 검증하지 않았다.

> **2026-12-06 · CORE-02A legacy actor 역할 프로필 기반(앞선 단계):** Go/JavaScript profile을 구조 비교하고 controller·collectible·exit·hazard 역할을 scene validation·포탈/savegame·browser runtime/editor에 연결했다. 기본 강체 모양은 프로필이 제공하며 rock은 sphere, rigid-body prop은 box다. 관련 Go normal/race, vet, Node 517/517이 통과했다. 전체 profile defaults와 명시적 generic entity conversion은 최신 CORE-02A 기록에서 구현했다. [앞선 근거](verification/core02a-actor-role-profiles-linux-20261206/summary.json).

> **2026-12-06 · CORE-02D 내장 모드 작성 경로 handoff:** 웹 editor와 macOS/Windows 편집기에는 이미 모드·수집 목표·시간 입력이 있다. Go host operation을 통해 built-in selection이 preset v1 및 scene format13으로 저장·재열기되고 undo revision을 만드는 표적 테스트를 추가했다. AI mode patch는 같은 version pin을 쓰고 custom은 preset을 지운다. legacy timer-only update는 versionless wire shape를 유지한다. Go normal/race 표적 통과. [검증·해시·OS 제한](verification/core02d-mode-authoring-linux-20261206/summary.json). Xcode/AppKit·Win32 실제 빌드, 메뉴 조작, GPU/device acceptance는 Linux에서 수행하지 않았다.
> **2026-12-06 · CORE-02C versioned built-in mode presets:** `collect`·`race`·`survive`의 기본 규칙을 Go/JavaScript 공용 카탈로그에 v1로 고정했다. 기존 `rules`에 버전이 없으면 v1과 같은 의미로 읽고, 새로 선택한 내장 모드는 `presetVersion:1`을 기록해 장면 형식 13으로 승격한다. `custom` 모드의 저장 형태는 유지한다. 런타임의 목표·카운트다운·출구 판정·위험 이동/접촉·시간 종료와 엔진의 timer/gate 표시가 preset 정책을 사용한다. Go/JS 카탈로그 일치, collect/race/survive의 legacy↔v1 골든 시나리오, 형식 13 savegame 지문을 검사했다. Go targeted/race, vet, Node 527/527 및 native-template 3그룹을 제외한 전체 Go suite가 통과했다. [검증 요약·로그·해시](verification/core02c-mode-presets-linux-20261206/summary.json). CORE-02D에서 browser/AI/native mode-selection handoff를 Linux 표적으로 검사했다. 실제 Xcode/AppKit·Win32 build·GUI/GPU 실기기 인수는 남아 있다.
> **2026-12-06 · CORE-02B generic gameplay role component:** `components.gameplay.role`은 project format 17에서 `collectible`·`hazard`·`exit`만 받는다. Go/JS validation과 mode, portal, savegame checkpoint, prefab, AI/native catalog, browser command path를 역할 기준으로 맞췄고 legacy ID/JSON을 유지했다. Generic collectible, hazard, exit는 기존 runtime mode 경로를 탄다. Go normal/race 표적 검사, `go vet`, Node 521/521이 통과했다. [CORE-02B 결과·해시·한계](verification/core02b-gameplay-roles-linux-20261206/summary.json). CORE-02C/02D 최신 Linux 구현·검증은 위 milestone 기록을 따른다. AppKit/Win32 build·GUI/GPU 인수는 남아 있다.

> **2026-12-06 · QA-02 GitHub PR 상태 재조회:** PR #12는 merge commit `88e2be00`으로 병합됐지만 Cloud native QA run 47356965030은 완료 실패 상태다. 현재 checkout은 dirty이고 열린 PR 및 해당 head의 `pull_request` workflow run은 없다. 사용 가능한 automation API는 GitHub webhook schema나 현재 Codex 대화를 깨우는 endpoint를 내놓지 않아 PR 감시를 대화 재개와 연결할 수 없다. [조회 결과와 제한](verification/qa02-pr-status-20261206/summary.json).

> **2026-12-05 · CORE-02 사용자 정의 컴포넌트 통합:** 최신 개발본에서 프로젝트 본문 형식 17·`components.custom`·strict Go/JS 검증·선언된 타입만 받는 AI patch·Mac/Windows JSON 작성 경로·저장/복원·프리팹·콘텐츠 fingerprint를 연결했다. 파일 봉투용 형식 14–16을 내부 프로젝트 버전으로 허용하던 버그를 수정했다. targeted Go normal/race/gameplayer, Node 517/517, `go vet`가 통과했다. 세 platform-artifact fixture 그룹을 제외한 전체 Go 저장소 회귀도 통과했고 `internal/studio`는 112.785초였다. [검증·소스 해시·범위](verification/core02-user-component-project17-integration-linux-20261205/summary.json). 레거시 actor/mode 일반화와 실제 AppKit/Win32 빌드·GUI 및 live provider 인수는 남아 있다.

> **2026-12-05 · QA-02 PR/Docker 상태:** quota-free Docker Linux 경로는 기록된 snapshot의 23개 명령을 통과했지만 current dirty checkout은 그 snapshot 이후 바뀌어 최종 전체 재실행이 남아 있다. PR #12는 병합됐고 4개 workflow check 종료 결과는 1 success·3 failure다. 현재 열린 PR은 없다. Actions 완료 watcher는 JSON 기록만 출력하고 대화를 깨우지 않는다. 상시 Docker host·status-write 자격·지원되는 event bridge도 외부 조건이다. [현재 상태·source snapshot·제한](verification/qa02-pr-docker-closeout-20261205/summary.json).

> **2026-12-05 · PROJECT-04 현재 트리 재검증:** 슬롯 startup·save/restore·별도 OS process restart·restore failure correlation·첫 accepted frame까지 핵심 6개 Go 테스트를 최신 작업 트리에서 normal 12.781초, race 148.510초, gameplayer 13.159초에 통과했다. Linux CPU 검사이며 Mac/Windows player 재빌드·실제 GUI/GPU·패키지 종료/재시작 인수는 별도다. [명령·소스 해시·제한](verification/project04-current-tree-reverify-linux-20261205/summary.json).

> **2026-12-05 · CORE-02 current-tree baseline (before custom-type integration):** Shared component defaults, generic-entity format-5 save/reopen, Go/JavaScript normalization parity, and invalid-component rejection passed in normal/race/gameplayer modes. That snapshot predates user-defined component integration; full legacy actor/mode generalization remains open. [Original baseline evidence](verification/core02-current-tree-component-contract-linux-20261205/summary.json).

> **2026-12-05 · CORE-02 custom component definition validator (pre-integration snapshot):** The initial model-only validation evidence predates project/runtime integration. Current implementation and remaining limits are in the integration entry above and [design contract](COMPONENT-TYPES-DESIGN.ko.md). [Original groundwork evidence](verification/core02-user-component-definition-validator-linux-20261205/summary.json).

> **2026-12-05 · CORE-04 native 상태 그래프 작성 UI:** macOS/Windows logic editor에 프로젝트 형식 13 전용 상태 머신 탭을 추가하고, 머신·계층 상태·초기 leaf·전이 방향/우선순위·이벤트·조건·행동과 상태 진입/종료 행동을 목록·폼 방식으로 편집하게 했다. 저장 시 상태 변수 선택지/초기값을 leaf 상태와 동기화하고 전체 graph validator를 적용한다. Linux portable C++ 모델 8개, 양 편집기 source wiring, Windows production validator 11개, format promotion 및 기존 portable collection 검사, Go project-format handoff 회귀가 통과했다. [검증 명령·해시·범위](verification/core04-native-state-machine-authoring-linux-20261205/summary.json). Linux에는 Xcode/AppKit과 Win32 GUI toolchain이 없어 OS별 GUI 빌드·조작·GPU/실기기 인수는 미검증이며 prefab capture UI는 상태 머신 선택까지 연결했다.

> **2026-12-05 · CORE-04 상태 머신 프리팹 캡처:** macOS/Windows 프리팹 캡처 창에서 가져올 규칙과 상태 머신을 각각 선택하도록 하고 `prefabStateMachineIds`를 기존 명령 경로에 연결했다. 선택 그래프와 독립 상태 변수는 프리팹으로 이동하고 원본 레벨에서 제거한다. 미선택 그래프·행동이 쓰는 엔티티 변수가 함께 이동하지 않도록 검사하며, 외부/공유 상태 변수·중복/알 수 없는 ID는 거절한다. 새 인스턴스 두 개의 머신 ID·변수 격리와 저장/재열기 경로를 표적 검사했다. Go normal/race/gameplayer, macOS/Windows source wiring, legacy packet 호환성, 상태 그래프 편집기 source 검사가 통과했다. [명령·해시·제한](verification/core04-state-machine-prefab-capture-linux-20261205/summary.json). GUI toolchain이 없는 Linux에서는 AppKit/Win32 빌드·실제 창 조작은 검증하지 않았다. 현재 그래프는 목록·폼 방식으로 편집한다.

> **2026-12-05 · CORE-04 native state-machine format preservation:** Both desktop logic normalizers now retain explicit `stateMachines`, preserve the incoming behavior-format floor after older feature promotions, and require format 9 when the field is present. A quota-free Windows production-validator test covers empty/populated graphs, actor/composite variables, and version 9 retention; portable action 23, expression/function 65 and editor wiring 25 checks also passed. [Evidence, hashes and limits](verification/core04-native-state-machine-promotion-linux-20261205/summary.json). The native graph authoring forms and structural validators now have Linux portable/source checks. AppKit/Win32 builds and GUI/GPU acceptance need macOS/Windows environments.

> **2026-12-05 · CORE-04 native state-machine validation:** The Windows production validator and macOS validator source now check format-9 graph identity and bounds, parent cycles/depth, initial leaf and exact state-option mapping, event kind, transition priority/target, lowered callback/action/condition validity, and the combined 128-rule limit. Eleven Windows CPU cases, format-promotion CPU/source checks, and portable action 23, expression/function 65, and editor wiring 25 checks passed. [Evidence, hashes, and limits](verification/core04-native-state-machine-validation-linux-20261205/summary.json). AppKit build and native Mac/Windows GUI/GPU acceptance were not run; graph authoring forms are recorded in the later authoring milestone.

> **2026-12-05 · CORE-04 hierarchical state-machine runtime foundation:** Behavior format 9 now validates and executes nested state entry/exit actions and priority-ordered transitions in Go/JS. The active leaf is stored in an existing string option variable, so checkpoints keep their current format. Project 13 strict AI output can describe the graph. Go normal/race/gameplayer, the full `internal/studio` suite (excluding three stale platform-artifact fixture groups), Node 517/517, vet, schema and compiled-Goja checks passed. [Commands, hashes, evidence, and limits](../../../../docs/verification/core04-state-machines-linux-20261205/summary.json). Initial validation rejected state-machine prefabs. The Linux follow-up below now expands them with per-instance remapping; later milestones add native graph forms and prefab state-machine capture selection. AppKit/Win32 GUI/GPU/device acceptance and live provider generation remain platform-gated.

> **2026-12-05 · CORE-04 nested actor references in composite values:** Array/map/record actor leaves now have strict reference validation and execute through collection expressions and forEach. Authored initial values must be null; checkpoint restore remaps only references from the restored source session and preserves foreign-session references. Focused Go normal/race/gameplayer, internal/studio excluding three stale platform artifact test groups, Node 32/32, and portable C++ 23 action, 65 expression/function, and 25 source-wiring checks passed. [Commands, hashes, evidence, and limits](verification/core04-nested-actor-composites-linux-20261205/summary.json). State machines and Mac/Windows native build, GUI/GPU/package acceptance remain; live AI generation requires provider credentials.

> **2026-12-05 · CORE-04 AI composite state variables:** Project 13 structured output now includes nested array/map/record descriptors and game/level/entity variables. Composite variable and function-local initial values are bounded JSON strings so provider strict schemas never need descriptor-dependent object keys; `Patch` decode restores ordinary JSON before duplicate-key, descriptor, and value validation. Go normal/race/gameplayer, strict schema walk, valid/invalid/duplicate-key decode cases, level/project local normalization, and vet passed. [Evidence, commands, hashes, limits](verification/core04-ai-composite-variable-schema-linux-20261205/summary.json). Live OpenAI/Ollama generation requires provider credentials and was not run; state machines, nested actor remapping, and Mac/Windows GUI/GPU acceptance remain.

> **2026-12-05 · CORE-04 computed collection composition:** `get`·`sort`·array/map mutation 결과를 검색·정렬·후속 mutation 입력으로 재사용한다. Go/JS authoring·runtime, Windows production portable validator와 macOS/Windows validator source를 일치시켰다. Node 14/14, focused Go/compiled Goja normal/race/gameplayer, Windows portable expression/function 60 checks, action model 23 checks와 native source wiring 25 checks passed. [Evidence, commands, hashes, limits](verification/core04-computed-collection-composition-linux-20261205/summary.json). AppKit/Win32 builds and GUI/GPU acceptance remain platform-gated; AI composite variable schema is recorded in the next entry, while 복합 actor leaf는 strict 참조 descriptor와 checkpoint source-session remap을 지원한다. [nested actor evidence](../../../../docs/verification/core04-nested-actor-composites-linux-20261205/summary.json). 상태 머신 구현과 native Mac/Windows build·GUI/GPU 인수는 남는다.

> **2026-12-05 · CORE-04 복합 함수 작성 경로:** 행동 형식 8의 Go/JS 검증·runtime과 macOS/Windows 편집기·함수 validator source, 프로젝트 13의 AI structured schema를 array/map/record descriptor 시그니처에 연결했다. 프로젝트 12는 이전 형식을 유지한다. compiled Goja normal/race/gameplayer, AI schema targeted, Node 13/13, Windows production portable validator 54개와 editor source wiring 24개가 Linux에서 통과했다. [명령·해시·제한](verification/core04-composite-functions-linux-20261205/summary.json). AppKit/Win32 build·GUI/GPU 및 live provider generation은 별도다.

> **2026-12-05 · CORE-04 컬렉션 authoring 연결:** 형식 8 AI structured schema가 primitive leaf array/map 선언, 연산 9종과 bounded `forEach`를 생성하고 format 자동 승격 뒤 Go authoring validator가 수락한다. macOS/Windows 변수 창 source에 array/map/record typeSchema JSON과 JSON 초기값 입력을 추가했고 game-scope descriptor 일치 검사를 연결했다. 중첩 구조와 최상위 record 작성이 가능하다. [AI 작성 근거](verification/core04-ai-collection-schema-linux-20261205/summary.json), [native source·compile limit](verification/core04-native-collection-editor-source-20261205/summary.json), [중첩 descriptor source·portable 검증](verification/core04-native-nested-descriptor-authoring-linux-20261205/summary.json). 실제 OpenAI/Ollama 생성과 Xcode/MinGW native 빌드·GUI는 미검증이다. action `forEach` 및 9종 native collection expression source는 Linux portable C++/source 검사로 확인했다. nested `get`과 runtime과 일치하는 primitive-leaf `append`/`put`도 연결했다. [수식 근거·제한](verification/core04-native-collection-expressions-linux-20261205/summary.json). 후속 작업에서 chained computed collection 및 복합 함수 시그니처를 연결했다. 상태 머신은 남아 있다. 복합 조건 `eq`/`ne`의 exact-descriptor·구조 비교는 [Linux 검증](verification/core04-composite-conditions-linux-20261205/summary.json)에 기록했다.

> **2026-12-05 · PROJECT-04 packaged-player save envelope:** `file16/runtime1` payload가 편집기 파일15와 분리되어 저장 ID·마이그레이션 계획을 유지하고 player가 strict decode하도록 연결했다. v5 consumer contract와 Linux normal/race/gameplayer/vet/16 Python 계약 검사가 통과했다. 현재 내장 player template은 contract v2라 export readiness가 false이며 gate를 유지한다. Mac/Windows player 재빌드·v5 manifest·실기기 GUI/GPU 인수는 후속이다. [근거·제한](verification/project04-packaged-savegame-envelope-linux-20261205/summary.json).

> **2026-12-05 · CORE-04 복합 원소 순회:** 행동 형식 8 `forEach`가 primitive 원소와 descriptor가 맞는 nested array 값을 출력 변수에 연결하며 `get`은 nested descriptor를 보존한다. map key·value·0 기반 순번을 UTF-16 키 순 snapshot으로 바인딩하고 최대 128개·틱당 2,048 행동 예산·동기 본문 한도를 적용한다. compiled 프로젝트의 lifecycle-enabled Goja에서 복합 값과 actor 참조를 혼동하던 런타임 경로도 고쳤다. Go normal/race/gameplayer와 Node 509/509가 통과했다. [검증 결과·제한](verification/core04-map-iteration-linux-20261205/summary.json). 그 당시 native UI·AI catalog, 복합 조건·함수·상태 머신과 Mac/Windows GUI/GPU 인수는 남아 있었으며, 이후 native collection authoring 및 복합 조건 검증을 추가했다.

> **2026-12-05 · QA-02 quota-free 전체 재실행:** 60초 test deadline 변경 뒤 host-local/tmpfs runner의 23개 명령이 2,193.699초에 모두 통과했다. Go normal/gameplayer/race는 164.474/158.083/1,702.424초, vet 3.855초, Node 509/509, Python 단계도 통과했다. 이전 race blocker test는 20.96초에 통과했다. Actions와 Docker container는 사용하지 않았다. 네 stale Mac/Windows package fixture 테스트를 명시 제외해 native package 검증은 아니다. [전체 명령·duration profile·압축 로그](verification/local-linux-ci-qa02-20261205-full/summary.json). same-tree Mac/Windows package·GUI/GPU, persistent PR status credentials와 supported Codex conversation trigger는 외부 조건이다. [trigger 조사](verification/qa02-pr-trigger-20261205/summary.json), [PROJECT-04 migration](verification/project04-migration-schema-linux-20261205/summary.json).

> **2026-12-05 · QA-02 Docker 전체 재실행:** 지원된 host-Go 모드로 Go 1.26.11을 읽기 전용 마운트하고 Linux Docker container에서 23개 명령을 2,181.878초에 `PASS_WITH_EXPLICIT_PLATFORM_FIXTURE_SKIPS`로 마쳤다. Go normal/gameplayer/race 164.959/158.196/1,673.536초, vet 3.822초, Node 509/509와 Python 단계가 통과했다. stale Mac/Windows 패키지 의존 fixture 4개는 명시 제외했다. [출처·명령·압축 로그](verification/docker-linux-ci-qa02-20261205/summary.json). Actions와 Mac SDK/파일은 사용하지 않았으며, Docker 자체는 PR 체크 게시나 이 대화 재개를 제공하지 않는다.

> **2026-12-05 · QA-02 최신 트리 quota-free 회귀·프로필:** checkout `a284ac5`의 최신 제품 트리 752개 파일을 Actions 없이 tmpfs host-local runner로 23개 명령 실행해 1,959.378초에 통과했다. Go normal/gameplayer/race 142.223/136.109/1,508.160초, vet 4.015초, Node 509/509, 행동 파이프와 Python 단계가 통과했다. Go package parallelism은 기본 `-p 2`, 환경 변수로 1~8 범위에서 조절한다. 전체 race의 1,302.728초는 `internal/studio` 351개 테스트에 쓰였고, 실제 host/child/Goja/레벨·세이브 왕복이 최장 구간을 만든다. Mac engine identity 테스트가 대용량 embedded ZIP을 반복 처리하던 부분을 작은 합성 ZIP으로 교체한 뒤 focused normal/gameplayer/race와 vet를 통과했고, 해당 race 테스트는 100.08초에서 0.04초로 줄었다. [전체 결과·명령·profile](verification/local-linux-ci-qa02-20261205-parallel2/result.json), [최적화 근거](verification/qa02-regression-duration-optimization-20261205/summary.json). 전체 suite는 최적화 전 test fixture snapshot이다. 네 stale Mac/Windows artifact 검사는 명시 제외했다. Mac/Windows same-tree packaging·GUI/GPU, persistent PR status publisher와 Codex 대화 wakeup은 별도 선행조건이다.
> **2026-12-05 · QA-02 최신 트리 quota-free 회귀·프로필:** checkout `a284ac5`의 최신 제품 트리 752개 파일을 Actions 없이 tmpfs host-local runner로 23개 명령 실행해 1,959.378초에 통과했다. Go normal/gameplayer/race 142.223/136.109/1,508.160초, vet 4.015초, Node 509/509, 행동 파이프와 Python 단계가 통과했다. Go package parallelism은 기본 `-p 2`, 환경 변수로 1~8 범위에서 조절한다. race는 전체 시간의 77%였으며 `internal/studio`의 351개 테스트가 race 시간의 86%를 차지했다. 실제 host actor 왕복 147.04초, visit history 103.62초, 대용량 Mac identity ZIP 검사 100.08초가 가장 느렸다. identity 검사를 작은 합성 ZIP으로 바꾼 후 focused normal/gameplayer/race와 vet가 통과했고 race test는 0.04초로 줄었다. [전체 결과·명령·profile](verification/local-linux-ci-qa02-20261205-parallel2/result.json), [최적화 근거](verification/qa02-regression-duration-optimization-20261205/summary.json). 전체 suite는 최적화 전 test fixture snapshot이다. 네 stale Mac/Windows artifact 검사는 명시 제외했다. Mac/Windows same-tree packaging·GUI/GPU, persistent PR status publisher와 Codex 대화 wakeup은 별도 선행조건이다.

> **2026-12-05 · PROJECT-04 변환표 편집:** macOS/Windows 세이브 설정 소스에 migration JSON 편집기와 연속 경로 초안 생성을 연결했다. 요청은 원문 JSON string으로 전달하고 Go host가 strict schema·중복 키·1 MiB·256 step·연속 경로·현재 데이터 버전을 검사한다. Go editor pipe와 C++ draft model을 normal/race/vet로 Linux에서 검증했다. [근거와 제한](verification/project04-migration-authoring-linux-20261205/summary.json). 실제 Xcode/LLVM-MinGW 빌드 및 GUI 조작은 미검증이며 공식 export gate를 유지한다.

> **2026-12-05 · PROJECT-04 손상 슬롯 복구 경계:** 손상된 현재 컨테이너와 이전 정상 세대가 함께 있을 때 슬롯을 손상으로 표시하고, 현재본 load/save는 막으며 표시된 revision으로 복구·삭제를 허용하는 C++ 모델 검사를 추가했다. Go store/controller normal/race, 33 shared-model checks와 양 플랫폼 창 source 연결 7개가 통과했다. [근거·제한](verification/project04-corrupt-slot-recovery-linux-20261205/summary.json). 실제 Mac/Windows GUI 조작과 앱 재시작은 미검증이다.

> **2026-12-05 · PROJECT-04 구버전 슬롯 변환 저장:** identity v2 변환표를 host restore candidate와 engine child에 연결했다. 실제 v1 checkpoint의 world variable rename/default와 삭제 레벨 fallback 변환, current content/catalog 재결속이 Linux Goja·child·supervised host 경로에서 통과했다. 첫 native frame 승인 뒤 현재 checkpoint를 같은 slot에 revision CAS로 저장하고 구버전은 previous generation으로 보존한다. 저장 성공·동시 writer CAS 충돌·최신 목록 갱신이 Go normal/race 통합검사에서 통과했다. [level fallback](verification/project04-level-fallback-linux-20261205/summary.json), [변환·slot 근거](verification/project04-migration-schema-linux-20261205/summary.json). 변환표 작성 UI, packaged app·Mac/Windows GUI/GPU 인수는 남아 있다.

> **2026-12-05 · PROJECT-04 공용 네이티브 슬롯 모델:** Linux `c++`로 슬롯 목록·receipt 모델 27개, 프로젝트 저장 설정 초안 45개를 컴파일·실행해 통과했다. Mac/Windows 앱 빌드와 GUI/GPU 자원 교체는 이 검사 범위 밖이다. [검증 근거](verification/savegame-native-models-20261205/summary.json).

> **2026-12-05 · PROJECT-04 저장소 전체 패키지:** Linux에서 `internal/savegame` 전체 일반/race 테스트가 각각 0.447초/2.805초에 통과했다. 전체 Go suite 및 다른 OS의 저장소 의미를 대신하지 않는다. [결과와 경계](verification/savegame-store-full-20261205/summary.json).

> **2026-12-05 · PROJECT-04 renderer 거래 모델:** Linux C++에서 catalog transaction 46개, GPU stage gate 507개, graphics recovery 243개/22 시나리오가 통과했다. 이는 CPU 상태기계만 검사하며 Mac/Windows 화면·실제 GPU 자원 교체를 인수하지 않는다. [근거와 제한](verification/savegame-native-atomic-20261205/summary.json).

> **2026-12-05 · PROJECT-04 host/native ACK 통합:** Linux Studio를 빌드하고 real Go host/worker/engine을 CPU native peer에 연결해 5회 회귀를 통과했다. 실패·stale·late ACK 및 timeout 뒤 engine이 시작되지 않는 흐름을 확인했다. 실제 네이티브 화면·GPU는 미실행이다. [로그 범위](verification/savegame-native-runtime-ack-20261205/summary.json).

> **2026-12-05 · PROJECT-04 player scope backend:** Linux player 경로에서 player 전용 slot 저장소와 idle startup snapshot, new/save/load/recover/delete dispatch를 연결했다. editor/player controller 실제 host 왕복, player race, vet와 gameplayer-tag build가 통과했다. [검증 경계](verification/savegame-player-scope-linux-20261205/summary.json).

> **2026-12-05 · PROJECT-04 packaged-player UI와 restore ACK source:** macOS/Windows GamePlayer에 새 게임·세이브 슬롯·중지 메뉴, 기존 native 슬롯 창, 요청과 visit/resource revision을 맞춘 복원 ACK를 연결했다. Linux player 왕복과 공용 모델 72개 및 소스 표식 검사를 통과했다. 플랫폼 compiler, 실제 GUI/GPU·앱 재시작, 공식 export용 템플릿 연결은 외부 인수로 남고 export gate를 유지한다. [근거·명령·제약](verification/savegame-player-native-ui-source-20261205/summary.json).

> **2026-12-05 · PROJECT-04 editor/player 별도 프로세스 재시작:** editor·player 사례가 각각 별도 Go test OS 프로세스에서 저장 슬롯을 다시 열고 새 host로 복원했다(7.45초). 테스트는 저장된 레벨·generation과 새 logical session을 비교하고, 일치하는 request/epoch/revision 전에는 restore receipt가 완료되지 않음을 확인한다. packaged 앱·Mac/Windows·GUI/GPU 인수로 확대하지 않는다. [검증 범위](verification/savegame-player-process-restart-linux-20261205/summary.json).

> **2026-12-05 · PROJECT-04 player scope 복구·삭제:** Linux 일반/race 회귀에서 플레이 중 요청 거절, 중지 후 표시 revision 기반 이전본 복구·tombstone 삭제, 상관 receipt, stale revision 거절 및 editor/player 저장소 분리를 확인했다. race 컴파일은 `/tmp` 공간 부족 뒤 Go cache/temp를 `/dev/shm`으로 옮겨 통과했다. 네이티브 UI와 Mac/Windows 실행 인수는 별도다. [검증 요약](verification/savegame-player-slot-recovery-linux-20261205/summary.json).

> **2026-12-05 · CORE-02 shared component default/runtime contract:** Linux Goja checks confirmed the render, collider, trigger, and controller descriptor defaults are accepted and preserved by the current JavaScript runtime validator. The adjacent property parity test also passed. This does not implement user-defined components or verify native GUI/AI-provider acceptance. [Evidence and limits](verification/core02-component-default-runtime-linux-20261205/summary.json).

> **2026-12-05 · CORE-02 actor capability parity:** The Go and JavaScript capability/tween rules now have a 162-case Linux regression matrix across nine actor kinds, body and collider states, and controller presence. Normal and race runs passed. This checks helper agreement, not project-schema validity for every synthetic combination or native UI acceptance. [Evidence and scope](verification/core02-component-default-runtime-linux-20261205/summary.json).

> **2026-12-05 · PROJECT-04 Linux 표적 회귀:** 최신 `build/workspaces/game-ui`에서 `internal/savegame`, `internal/enginewire`, `internal/studio`의 저장·checkpoint·restore 관련 Go 테스트와 선택된 같은 집합의 `-race` 검사를 통과했다. race 1차 검사에서 드러난 테스트 전용 출력 버퍼 경합·child pipe 종료 순서·45초 test context를 수정한 뒤 재검사했다. studio race 집합은 196.4초가 걸렸다. 캐시와 임시 빌드는 tmpfs에 두었다. 전체 Go/race와 macOS·Windows GUI/GPU 인수는 별도다. [검증 요약·로그](verification/savegame-targeted-go-20261205/summary.json).

> **2026-12-05 · CORE-04 typed collection length:** 행동 형식 8에서 descriptor가 일치하는 직접 array/map 변수의 `length`를 number로 계산한다. Go 장면 검증·race, JavaScript validator, Goja engine-child와 v7 compiled runtime 표적 회귀가 Linux에서 통과했다. record·scalar·이전 작성 버전·literal/computed operand는 거절한다. engine-child 파이프에서 value-types validator 선행 로딩을 보장한다. 이 length 구현 단계에서는 native editor·AI schema에 아직 노출되지 않았으며, 이후 native editor source까지 연결했다. [검증 근거와 지원 범위](verification/core04-collection-length-linux-20261205/summary.json). 복합 원소·맵 변경·순회/검색/정렬, 복합 함수·상태 머신과 플랫폼 GUI/GPU 인수는 남아 있다.

> **2026-12-05 · CORE-04 typed collection lookup:** `get`은 primitive 원소와 중첩 array/map/record 원소를 읽고, 복합 결과를 정확히 일치하는 descriptor 변수에 대입하거나 `forEach` 출력으로 연결한다. nested array 값을 읽는 compiled runtime과 Go/JS validator가 통과했다. [primitive 조회](verification/core04-collection-get-linux-20261205/summary.json), [복합 조회·순회 후속](verification/core04-map-iteration-linux-20261205/summary.json). 편집기/AI schema와 Mac/Windows GUI/GPU 인수는 별도다.

> **2026-12-05 · CORE-04 typed array mutation:** `append`/`removeAt`은 기본형 원소를 가진 직접 array 변수에서 새 배열을 반환하며 descriptor를 보존한다. Go/JS 작성 검증, Goja 실행, Go race와 전체 Node 503/503이 통과했다. [검증 근거와 제한](verification/core04-array-mutation-linux-20261205/summary.json). 중첩 복합 원소, iteration/search/sort, UI/AI schema와 Mac/Windows GUI/GPU 인수는 남았다.

> **2026-12-05 · CORE-04 typed map mutation:** `put`/`delete`는 기본형 값을 가진 map에서 새 descriptor 일치 객체를 만들고, 누락 키 삭제와 128개 초과 게시를 거절한다. Go·Goja·race·vet와 전체 Node 504/504 통과. [검증 근거·제한](verification/core04-map-mutation-linux-20261205/summary.json). Iteration/search/sort, nested elements, UI/AI exposure와 Mac/Windows GUI/GPU 인수는 남았다.

> **2026-12-05 · CORE-04 typed array/map search:** 행동 형식 8의 `contains`는 기본형 원소 array에서 타입 일치 값을 찾고, `hasKey`는 map의 문자열 own key 존재를 검사한다. 맵 값 descriptor는 복합형이어도 키 검색을 허용한다. Go/JS validator, Goja runtime, Go race·vet 및 전체 Node 505/505 통과. 전체 studio 패키지는 기존 stale Mac/Windows artifact fixture 세 그룹에서 실패하고, 해당 세 그룹을 제외한 검사는 통과했다. [검증 근거·범위](verification/core04-collection-search-linux-20261205/summary.json). Iteration·sort와 editor/AI/platform acceptance는 별도다.

> **2026-12-05 · CORE-04 primitive array sort:** `sort`는 직접 참조한 array의 boolean을 false-first, number를 수치 오름차순, string을 UTF-16 code-unit 순서로 정렬한 새 배열로 반환한다. Go/JS descriptor 검증, Goja compiled-v7 실행, race/vet 및 Node 506/506 통과. stale Mac/Windows artifact fixture 세 그룹을 제외한 studio 패키지도 통과했다. [검증 근거·범위](verification/core04-collection-sort-linux-20261205/summary.json). Iteration, editor/AI schema 노출과 native GUI/GPU 인수는 남는다.

> **2026-12-05 · CORE-04 bounded array iteration 기준:** 행동 형식 8 forEach는 descriptor-backed array를 최대 128개 snapshot 순회하고 틱당 행동 예산 2,048을 공유하며 동기 본문을 제한한다. 당시 primitive array 경로의 컴파일·validator 검증은 [기본 순회](verification/core04-collection-iteration-linux-20261205/summary.json)에 기록했다. 후속 map 및 nested array 값 경로는 [복합 조회·순회](verification/core04-map-iteration-linux-20261205/summary.json)에서 검증했다. Native editor/AI 노출, 복합 조건·함수·상태 머신과 Mac/Windows GUI/GPU 인수는 남아 있다.

> **2026-12-04 · F4 저장 슬롯 프로세스 간 재개 검증:** 실제 editor test-play에서 OS 사용자 설정 저장소에 슬롯을 커밋하고 host를 종료한 뒤, 별도 Go test OS 프로세스가 같은 경로의 revision-bound slot을 열어 새 engine host에서 저장 레벨·생성 세대를 복원했다. [검증 요약·로그](verification/savegame-process-restart-20261204/summary.json). 이 검사는 packaged Studio GUI의 종료·재실행, Mac/Windows 인수, player scope, live renderer/UI 교체를 대신하지 않는다. PROJECT-04는 진행 중이다.

> **2026-12-04 · F5 native 프레임 ACK:** 불러오기는 첫 host 검증만으로 성공 처리하지 않고 요청 ID·visit epoch·resource revision이 일치하는 Mac/Windows native ACK 뒤에만 `loaded:true`를 낸다. UI는 실제 표시 callback 뒤 ACK하고 UI 없는 경로는 native frame commit 뒤 응답한다. UI/controller/별도 프로세스 표적 테스트 4개가 통과했다. [검증 요약·로그](verification/savegame-load-native-ack-20261204/summary.json). Linux에서 native compile·GUI/GPU 인수와 packaged 앱 재시작은 확인하지 못했다.

> **2026-12-04 · F3 restore start와 F4 저장소/admission 기반:** `world-checkpoint-v1` capture IPC에 이어 protocol v9 `RestoreCandidate`와 UI·비UI 복원을 연결했다. 실제 IPC 후보를 `Host.StartLifecycle` 감독 프로세스로 실행해 첫 frame의 target session/state와 paused UI phase를 host stream에서 확인했다. 저장 문서 admission은 현재 게임 ID·slot·콘텐츠/data/runtime version을 확인하고, bounded identity section에서 ordered active/visited 레벨과 content hash를 추출해 metadata·현재 프로젝트와 대조한 뒤 후보를 만든다. `savegame.OpenDefault`는 사용자 설정 경로에 editor/player scope 저장소를 연다. 편집기 pipe의 `savegameSlots`는 4개 slot의 status·index revision·current/previous container revision과 metadata를 읽고, 별도 복구/삭제 명령은 표시 revision을 CAS 조건으로 사용한다. [당시 검증·로그](verification/savegame-world-ipc-20261204/summary.json). 이 IPC 단계 뒤에 F4 controller와 F5 Mac/Windows 슬롯 창 소스를 추가 연결했다(최신 상태는 아래 구현 진행 기록). live 자원 원자 교체와 실제 앱 재시작 인수는 남아 있다. Docker는 Linux regression을 실행할 수 있지만 Actions의 Darwin package와 Windows process QA를 Linux container로 대체할 수 없다.

> **2026-12-03 · 행동 상태 캡처와 새 VM 재개(F1):** 진행 중인 함수의 인자·지역 값, 대기·작업·보간·타이머와 큐를 ASCII 자료로 캡처하고, 같은 원본에서 준비한 새 행동 실행기에 연결했다. 전체 Node495개(신규11개 포함), 관련 일반·race·gameplayer 각각140개(실패·건너뜀0), vet와 Python packaging16·release16·nativeQA20개를 통과했다. 새 Goja의 세 시나리오와 부모 검사는 각140개에 포함된다. 새 소스의 전체 원격 CI는 별도 대기다. [대상 검증·독립 검토](verification/savegame-behavior-20261203/summary.json). 다음은 F2 simulation·physics·UI의 비공개 전체 후보 준비, F3 전체 checkpoint IPC, F4 슬롯·자원/표시의 원자적 교체·앱 종료 후 재개, F5 플랫폼 인수다. 전체 원격 CI·실제 게임 이어 하기 완료를 뜻하지 않으며 기존103개 행과 PROJECT-04 상태·완료 기준은 유지한다.

> **2026-12-03 · 방문 간 생성 이력과 실제 포털 왕복:** history-only capture와 private sidecar로 UI/비 UI 실제 child-host-desktop A→B→A, 후속 생성·삭제 참조 및 기존 지연 start/보상 의미를 확인했다. runtime 세 패키지 전체 일반·race·gameplayer 각각630개, studio 관련 일반·race·gameplayer 각각45개(각 실패·건너뜀0), 네 패키지 vet와 전체 Node484개를 통과했다. [원입력·실패/성공 로그·리뷰](verification/savegame-visit-history-20261203/summary.json)와 [보존 아카이브](verification/savegame-visit-history-20261203/targeted-evidence.tar.gz). 기존103개 작업 행·PROJECT-04 완료 기준은 그대로다. 전체 상태·continuation·물리·UI checkpoint, 새 VM·자원 준비와 원자적 교체, 슬롯·앱 종료 후 재개·배포 연결은 남아 있다. 파일15/UI13 제한·포함 실행 파일·공식 배포와 GUI/GPU 인수는 유지하며 전체 목표는 ACTIVE다.

> **2026-12-03 · 원본 컴파일 기준 자료 연결:** 선택한 한 레벨의 새 컴파일 결과에서 identity·선언 입력을 함께 만든다. 실제 두 레벨의 프로그램 실행·부모 삭제 뒤 생성 이력, 지속 주소와 변수 값 helper까지 연결해 확인했다. [대상 일반·race·gameplayer 각86개·studio vet와 독립 검토](verification/savegame-basis-20261203/summary.json). 이번 로컬 작업에서 Node를 다시 실행하지 않았으며 기존471개는 PR8 근거다. 전체 상태·방문 이력·VM·슬롯·배포 연결과 기존103개 완료 기준은 유지하고 전체 목표는 계속 진행한다.

> **2026-12-03 · 변수 값 후보:** 한 world/program의 살아 있는 소유자에 필요한 변수 목록을 원본 선언에서 도출하고, 정확한 타입·선택지와 actor 참조를 검증해 동결된 값 map으로 준비한다. 삭제된 entity 변수는 제외하고 일반 문자열은 바꾸지 않는다. [전체 Node471·Goja 각4·vet와 독립 검토](verification/savegame-values-20261203/summary.json). 실제 전체 상태 수집·원본 전달·VM·슬롯·배포 연결과 기존103개 완료 기준은 유지한다.

> **2026-12-03 · 지속 변수·신호 주소 후보:** 같은 identity 기준의 원본 선언과 프로그램 생성 출처를 대조해 삭제된 소유자의 변수·신호 주소도 타입·선택지 순서까지 검증한다. [전체 Node455·Goja 각3·vet와 독립 검토](verification/savegame-bindings-20261203/summary.json). 실제 Goja에서 발견한 선언 루프의 변수 가림을 수정하고 동일 검사의 실패/성공 근거를 보존했다. 선언 추출·원본 전달과 변수 값·전체 상태·VM·슬롯·배포 연결은 후속이며 전체103개 상태는 유지한다.

> **2026-12-03 · raw identity·생성 이력 준비:** 프로그램/raw 세대를 명시적으로 구분하고 완전한 이력의 순서·마지막 번호·seed 충돌로 설명되는 공백을 검증해 동결 후보로 연결했다. [대상 검사와 범위](verification/savegame-captured-20261203/summary.json). 이전 `9611df3`의 [전체 CI](verification/savegame-execution-20261203/final-run.json)도 통과했으며 새 소스의 전체 CI는 별도다. 모든 typed 상태·private binding·전체 checkpoint/VM·슬롯·배포 전달과 기존103개 완료 기준은 유지한다.

> **2026-12-03 · 생성 이력 기록:** 실제 program/raw 생성의 출처를 검증된 계획과 할당 결과에서 기록하고, 물리·registry·behavior가 확정된 뒤에만 게시한다. 삭제 뒤 기록은 유지하고 방문 복원의 미확인 과거 및 이력 한도 초과는 명시한다. [검증과 후속 범위](verification/savegame-witness-20261203/summary.json). 생성 이력의 `complete`는 전체 저장 가능을 뜻하지 않으며 PROJECT-04와 기존103개 완료 기준은 유지한다.

> **2026-12-03 · 객체 세대·삭제 참조 후보:** 별도 내부 API에서 원본 기준 자료와 generation witness·registry를 대조하고, 살아 있는/삭제된 참조의 ID·레벨·세대를 유지한 채 session만 재매핑한다. [검증과 미완료 범위](verification/savegame-identity-20261203/summary.json). 실제 witness capture, private binding·전체 typed 상태, 전체 checkpoint·VM·슬롯·배포 연결은 후속이다. PROJECT-04와 기존103개 행의 상태·완료 기준은 유지한다.

> **2026-12-03 · 실행 위치 연결:** 검증된 UI 버튼을 레벨·화면·요소와 실제 행동 본문에 한 번 연결하고, 실행 흐름의 시작 출처·함수 본문·호출 위치·분기 경로와 다음 위치를 분리해 보존했다. 대기·보간·이름 있는 작업과 동적 프로그램의 호출 문맥을 유지하며 기존 저장/통신 형식은 바꾸지 않는다. [대상 검증과 범위](verification/savegame-execution-20261203/summary.json). 전체 체크포인트·복원·슬롯·배포 전달은 후속이며 PROJECT-04와 기존103개 상태는 유지한다.

> **2026-12-03 · 체크포인트 출처 기반:** 같은 원본의 지문·선택 레벨 컴파일 결과·작성 출처 대응표를 함께 만드는 호스트 준비 API를 구현했다. 일반/race/gameplayer 관련 검사 각각293개와 vet, 수정 전16개 컴파일 기준 및 독립 코드 리뷰를 통과했다. [근거](verification/savegame-origin-20261203/summary.json). 새 제품 `8ec5f1f`의 [전체 CI](verification/savegame-origin-20261203/final-run.json)도 통과했다. 실행 스택·생성 세대·전체 체크포인트·복원·슬롯 UI는 후속이다. PROJECT-04와 기존103개 작업의 상태·완료 기준은 유지한다.

> **12월2일 Cloud 검사 복구·콘텐츠 지문 기반:** 제품 commit `60c3863`의 최종 같은 소스 QA에서 원격 Mac 패키징·CPU 인수, 실제 Windows x64와 Linux 전체 회귀가 통과했다. Linux 일반/race 각각 통과2,184·실패0·건너뜀4, gameplayer 통과2,175·실패0·건너뜀8이며 vet·Node376개·Python68개도 통과했다. PROJECT-04 콘텐츠 지문 v1은 구현·대상 회귀·독립 리뷰를 마쳤다. 전체 이어 하기와 GUI/GPU·지원 기기 인수는 계속 남는다. [검증·진행 기록](CLOUD-HANDOFF.ko.md). 기존103개 작업의 상태·완료 기준은 유지한다.

> **2026-12-02 개발 환경 이전:** 사용자의 요청으로 소스를 GitHub 비공개 저장소에 올리고 원격 사본 1,069개 파일을 검증했다. 과거 자료는 89,671개 보관 항목과 업로드 파일 11개의 무결성을 검증한 뒤 로컬의 캐시와 과거 QA 사본을 정리했다. 최신 개발본은 `build/workspaces/game-ui`다. 사용자가 Cloud 체크아웃과 공통 개발 재개를 보고했고 [인계 기록](CLOUD-HANDOFF.ko.md)에 남은 검사 실패와 네이티브 플랫폼 제약을 보존했다. 로컬 사본은 원격 자료 최종 검증 후 제거하며 제품 개발은 Cloud에서 이어간다. [이전·복원·작업 인계](CLOUD-MIGRATION.ko.md)와 [검증 결과](CLOUD-MIGRATION-VERIFICATION.json)를 확인한다. 이후 사용자 Cloud 보고의 세이브 검사175개 통과와 전체 이어 하기 인수 미완료를 구분하며 기존 103개 작업의 상태·완료 기준은 바꾸지 않았다.

마지막 갱신일은 **2026년 12월 6일**이다. **현재 배포물은 1.13.0 build 14이며, 형식 10의 대기·이름 작업·변환 보간을 포함한다.** 기존 변수·수식·레벨/프로젝트 공용 함수·58개 현재 속성 조회에 연결해 시간에 따라 움직이고 취소할 수 있는 규칙을 만든다. 구현한 기능, 아직 부분 구현인 영역, 대상별 실행 검증을 구분한다. Unreal Engine과 Unity의 제작 범위를 참고하되, 제품 목표는 **코드를 직접 작성하지 않고 자연어로 게임을 만들고 검증해 macOS와 Windows에 배포하는 네이티브 엔진**이다.

**개발 중인 1.14는 미배포다.** [프로젝트 공용 프리팹 계약](PREFAB-CONTRACT.ko.md)에 따라 선택 계층과 행동의 재사용, 여러 레벨 원본 변경 전파, 인스턴스 재정의·복원·연결 해제를 구현하고 있다. 입력 검증·참조 보정의 오류 4건을 수정했고, 실제 호스트의 상태 격리·연결 변경·저장·되돌리기·재시작과 양쪽 네이티브 UI 검사를 통과했다. [제작 안내](PREFAB-GUIDE.ko.md)·개발 예제와 최종 앱·게임에 남은 검증은 [진행 기록](#114-프리팹--개발-중미배포)에 구분한다. [1.13 기준 상태](../build/qa-prefab-baseline/report.json)를 확인한 뒤 개발을 시작했으며 공식 실행 파일·helper·게임 템플릿은 계속 1.13이다. 새 편집 원본은 프로젝트 11, 펼친 배포 데이터는 프로젝트 10으로 구분한다. 각 장면은 최대 장면 10·행동 6 안에서 필요한 기존 문법을 보존한다. 아직 새 프리팹을 제작·배포할 수 있는 완성 경로로 표시하지 않는다.

**실행 중 객체 수명도 별도 개발 경로에서 진행한다.** [수명 계약](LIFECYCLE-CONTRACT.ko.md)에 따라 1.14 후보를 보존한 `build/workspaces/lifecycle`에서 실제 엔진 프로세스·물리·네이티브 자원 준비·표시 교체·장치 오류 복구와 생성 프리팹의 독립 실행·복원을 연결했다. 공개 행동 7·프로젝트/장면 12의 작성 검증, 도달 프리팹·에셋 컴파일, 전역 액터 참조의 레벨 왕복, 양쪽 생성 폼·사용처·AI/저장 연결의 소스 구현과 교차 리뷰를 마쳤다. [앞선 고정 소스 455개의 전체 CPU 회귀](../build/qa-lifecycle-authoring/runs/final-v3/report.json)는 Node 312개·Go race 857개·gameplayer 852개·Python 계약 4개와 go vet를 통과했다. 이후 첫 개발 패키지의 세 대상 빌드·정적 일치·내보내기를 통과했으나 실제 게임의 레벨 재방문에서 오류를 발견했다. 현재 소스 462개에서 이 오류를 수정하고 대상 일반·race 각각 29개와 독립 리뷰를 통과했다. 수정본의 새 패키지·세 대상 내보내기·실제 Mac 게임 CPU 실행과 전체 CPU 회귀까지 통과했다. 실제 GUI/GPU·지원 실기기 인수, 예제·버전 정보·공개 배포 마감은 남아 있다. [세부 진행 기록](#실행-중-객체-수명--기반-구현-중미배포)에서 입력별 결과와 미확인 범위를 추적한다.

**1.13 구현·배포 범위:** [대기·작업 취소·변환 보간 계약](TIMELINE-CONTRACT.ko.md)을 Go 검증·저장·AI 변경안, JS 런타임과 양쪽 네이티브 폼에 연결했다. 검증한 후보와 같은 helper·호스트·세 게임 템플릿을 [공식 배포에 게시](../build/qa-timeline-release-publication-report.json)했고, [시간 동작 실험실](../examples/Timeline-Lab.vibereal.json)을 포함한 [여섯 예제의 네이티브 게임 18개](../build/qa-timeline-examples-publication-report.json)를 같은 플레이어로 맞췄다. [1.13 구현·검증 기록](#113-대기취소보간--구현배포-결과)에 기능·한도·실행 범위와 미확인 환경을 구분한다. 프리팹·물리 힘 제어·실기기 검증 등이 남아 CORE-03·PHYS-03 전체는 **진행 중**이다.

**이전 1.12 구현·배포 기록:** [속성 조회 계약](PROPERTY-QUERY-CONTRACT.ko.md)의 58개 조회와 함수 actor 인자의 필요 기능 조건을 Go 저장/검증·AI 변경안 형식·JS 런타임·양쪽 네이티브 폼에 연결했다. 소스용 helper·호스트·세 게임 템플릿을 프로젝트 9·행동 5·카탈로그 5에 맞췄고, [같은 후보 바이트를 공식 release에 게시](../build/qa-properties-release-publication-report.json)했다. Mac 최종 7건, Windows Wine 최종 4개 검사군, 호스트 파이프 10종과 형식 9/8/7/6 내보내기 회귀가 통과했다. 다섯 예제의 네이티브 게임 15개도 갱신했다. 확인한 결과와 미확인 환경은 [1.12 진행 기록](#112-액터-속성-조회--구현배포-결과)에서 구분한다. 당시 남아 있던 대기·취소·보간은 위 1.13에서 제공하며, 프리팹·물리 힘 제어와 미확인 환경은 계속 남아 있다.

**1.8 구현·배포 결과:** RUN-01의 통신 보호를 포함한 편집기와 세 게임 템플릿을 같은 계약으로 다시 만들었다. 이전 개발 단계의 템플릿 불일치를 해소했고 최종 내보내기·행동·레벨·물리·종료·복구를 검사했다. Apple Silicon의 Metal/OpenGL과 Windows x64 Wine의 OpenGL 실행을 확인했다. 실제 Windows x64·Windows ARM64·Intel Mac과 이번 Direct3D 11 실행은 미확인이므로 RUN-01은 **구현 후 검증 중**으로 관리한다.

현재 가장 큰 제약은 작은 게임을 끝까지 완성하는 데 필요한 시스템이 아직 연결되지 않았다는 점이다. 1.13에서는 열쇠·문 같은 규칙을 변수·이벤트·수식·레벨/공용 함수·현재 속성 조회·대기/취소/보간으로 표현할 수 있지만, 프리팹·런타임 생성과 삭제·게임 UI·오디오·세이브게임·애니메이션·길 찾기 등이 남아 있다. AI도 지원하는 데이터 형식 안의 변경안을 만드는 단계이며, 계획부터 실제 플레이 검사·수정·배포까지 스스로 완성하는 제작 에이전트는 아직 없다.

아래 항목은 **구현과 검증을 추적하는 작업 목록**이다. 이미 제공하는 기능은 각 영역의 현재 상태에 따로 적었다. 현재 제공 범위는 공식 1.13 기준이며 버전별 과거 결과는 구현 기록에 구분한다. 우선순위는 개발 순서 제안이며, 일정·인력·성능 수치나 모든 고급 기능의 출시를 확정한 것은 아니다. 새로운 요구가 생기면 항목과 인수 기준을 추가한다.

**읽는 순서:** 아래 요약으로 부족한 영역을 확인하고, 각 영역의 작업 ID에서 구현 범위·우선순위·완료 기준·진행 상태를 확인한다. 이미 있는 기능의 안정성 보완은 별도 표에 모았다. `신규·확장·검증`은 작업의 종류이고 실제 구현 상태는 마지막 `진행` 열이다. 현재 103개 작업 중 **81개는 대기, 19개는 진행 중, 3개는 구현 후 검증 중**이며, 행의 전체 완료 기준을 충족한 것으로 표시한 작업은 없다. UI-01·02는 작성·직접 조작·버튼 폼·AI 일괄 변경·파이프6·합성/입력 소스와 QA 패키지까지 연결했으며, 실제 제작·GPU·지원 기기·UI 게임 배포 인수가 남아 진행 중이다. 개별 기능의 완료·배포 결과는 아래 진행 기록에 따로 남긴다.

바로가기: [부족한 부분 요약](#부족한-부분-한눈에-보기) · [Unreal·Unity 비교](#unrealunity와-비교해서-읽기) · [사용자 요구와 연결](#사용자-요구와-남은-작업-연결) · [기존 구현 보완](#기존-구현에서-먼저-보완할-부분) · [상세 작업 목차](#상세-작업-목차) · [개발 순서](#권장-개발-순서와-선행-관계) · [완료 시나리오](#통합-인수-시나리오) · [구현·검증 기록](#구현-진행-기록).

**소스·배포·검증의 경계:** 아래 1.13 일치 기록은 해당 배포 당시 결과이며 현재 1.14 개발 소스 전체를 검증한 결과가 아니다. 1.13 소스·helper·호스트·게임 템플릿은 프로젝트 10·행동 6·카탈로그 6·수식 메타데이터 4, UI 통신 1·엔진/작업 통신 3·메시 2·템플릿 계약 2로 대조했다. [후보 빌드](../build/qa-timeline-candidate-build-report.json)는 제품 입력 223개와 QA 입력 122개를 고정했고, [공식 게시 기록](../build/qa-timeline-release-publication-report.json)은 동일 후보 바이트와 이전 1.12 보존을 확인한다. 기존 문법만 사용하는 제작 파일은 필요한 최소 형식을 보존한다. 자동 검사 통과, 공식 배포, 모든 지원 실기기의 실행 검증은 각각 구분한다. 문서 뒤쪽의 버전별 기록은 해당 버전 당시 결과다.

## 부족한 부분 한눈에 보기

과거 구현 기록을 제외한 전체 후속 작업은 [남은 구현과 검증](REMAINING-WORK.ko.md)에 같은 23개 분야·103개 ID로 모았다. 작업 상태·완료 기준의 기준 문서는 이 로드맵이며, 변경 시 두 문서의 해당 ID를 함께 갱신한다.

| 제작자가 하려는 일 | 아직 부족한 부분 | 상세 작업 |
| --- | --- | --- |
| 원하는 장르의 규칙 만들기 | 고정 모드의 범용 행동 전환, 프리팹, 실행 중 생성·삭제, 재사용 게임 시스템 | CORE-02~06, EDIT-03, GAME-01~04 |
| 말로 요청해 게임 완성하기 | 프로젝트 전체 문맥, 다단계 제작, 변경안 비교, 자동 플레이·실패 수정 | AI-01~08 |
| 외부 에셋으로 게임 꾸미기 | glTF/GLB, 텍스처·재질·음원·스켈레톤, 종속 리소스와 폴더 관리 | ASSET-01~05 |
| 상용 엔진 수준의 화면 만들기 | PBR·조명·그림자·효과·카메라 제작·LOD와 성능 도구 | RENDER-01~07, DEBUG-03 |
| 움직이는 캐릭터·NPC 만들기 | 스키닝·애니메이션 전환, 경사·계단·이동 발판, 경로 탐색·행동 재사용 | ANIM, PHYS, NPC |
| 시작부터 엔딩까지 완성하기 | 게임 UI·음악·효과음·입력 설정·대화·퀘스트·이어 하기 | UI, AUDIO, INPUT, GAME, PROJECT-04 |
| 큰 프로젝트·여러 사람이 제작하기 | 분리 저장·복구 세대·버전 관리·의미 있는 병합·월드 스트리밍 | PROJECT, WORLD, TEAM |
| 사용자에게 안정적으로 배포하기 | 배포 설정·업데이트, 새 변경마다 템플릿 동기화 검증, 실기기 검증·공증·게시자 서명 | BUILD, QA, RUN-01 |
| 게임을 조사하고 엔진 확장하기 | 행동 추적·중단점·프로파일러, 확장 API·패키지·외부 도구 연결 | DEBUG, EXT, RUN |
| 온라인·추가 장르·추가 플랫폼 제공하기 | 게임 네트워킹, 2D, 고급 물리·그래픽, 모바일·콘솔·XR 등 | NET, ADV |

우선 목표는 **열쇠·문·퀘스트가 있는 작은 게임을 자연어로 만들고, 타이틀·설정·소리·저장·엔딩을 갖춰 Mac과 Windows에 배포하는 것**이다. 고급 그래픽이나 멀티플레이보다 먼저 이 제작 경로를 완성한다. 위 표는 탐색용 요약이고, 아래 103개 항목이 세부 추적 목록이다.

## Unreal·Unity와 비교해서 읽기

비교 대상은 게임을 제작하고 배포하는 데 필요한 기능 범위다. 특정 엔진의 모든 패키지·장르 도구를 복제하거나 기능 개수로 완성도를 계산하지 않는다. 아래 표의 제공 여부는 공식 1.13 배포 기준이며, 미배포 소스의 진행 상황은 [프리팹](#114-프리팹--개발-중미배포)·[객체 수명](#실행-중-객체-수명--기반-구현-중미배포)·[게임 UI](#게임-ui--데이터와-공통-배치-구현-중미배포) 기록으로 구분한다. 상세 구현과 완료 판정은 연결한 작업 ID를 따른다.

| 비교할 제작 능력 | 비교 근거 | Vibereal에 남은 차이 | 연결 작업 |
| --- | --- | --- | --- |
| 코드 없이 재사용 가능한 게임 객체와 행동 만들기 | Unreal [Blueprint](https://dev.epicgames.com/documentation/en-us/unreal-engine/technical-guide-for-blueprints-visual-scripting-in-unreal-engine)는 컴포넌트·변수·이벤트·사용자 로직을 조합한다. Unity [Prefab](https://docs.unity.com/en-us/engine/6000.0/manual/working-with-gameobjects/prefabs)은 컴포넌트와 자식 객체를 재사용 에셋으로 보관한다. | 함수 공유는 있지만 객체 구성·계층을 공유하는 프리팹과 인스턴스 재정의가 없다. 현재 속성 조회·대기·이름 작업 취소·변환 보간은 제공하며, 실행 중 생성/삭제·복합 자료형은 필요하다. | CORE-02~06, EDIT-03 |
| 가져온 리소스로 화면·캐릭터·UI·소리 구성하기 | Unity [제작 시스템 문서](https://docs.unity.com/en-us/engine/6000.0/manual)는 에셋·재질·조명·애니메이션·UI·오디오를 별도 시스템으로 다룬다. | OBJ 형상과 정점 색상 표시에서 텍스처·재질·스켈레톤·클립·음원 파이프라인으로 확장해야 한다. 제작자용 게임 UI도 필요하다. | ASSET, RENDER, ANIM, UI, AUDIO |
| 다양한 물리 상호작용과 큰 월드 만들기 | Unreal [Chaos](https://dev.epicgames.com/documentation/en-us/unreal-engine/physics-in-unreal-engine)에는 강체 외 래그돌·차량·천·파괴 등이 있고, [World Partition](https://dev.epicgames.com/documentation/en-us/unreal-engine/world-partition-in-unreal-engine)은 월드를 부분적으로 읽고 해제한다. | 현재 강체·컨트롤러 중심의 접촉과 감지에서 범용 질의·힘·키네마틱·관절로 확장해야 한다. 포탈로 레벨을 바꾸는 기능에 이어 비동기 전환·부분 로드·규모별 성능 검증이 필요하다. | PHYS, WORLD, RENDER-05, ADV-02 |
| AI가 제작 작업을 수행하고 결과 확인하기 | [Unity AI 도구](https://unity.com/features/ai)는 편집기 보조·외부 에이전트 연결을 제공한다. [Unreal 5.9 Preview](https://dev.epicgames.com/documentation/en-us/unreal-engine/unreal-engine-5-9-release-notes)도 MCP·AI 작업 흐름과 Experimental Canvas를 안내한다. | 현재의 검증된 JSON 변경안 생성에서 프로젝트 전체 문맥·다단계 작업·실제 플레이 검사·수정으로 확장해야 한다. AI 연결 자체로 차별화됐다고 평가하지 않는다. | AI-01~08, DEBUG-01~04, EXT-03 |

**목표 차별점은 자연어 요청부터 완성 게임까지 이어지는 제작 경험**이다. 네이티브 폼·공용 속성 카탈로그·저장 전 검증·실행 취소·프로세스 분리는 그 기반이다. 사용자 비교 실험으로 입증한 우위는 아직 없으며, 제작 성공률·수동 수정 횟수·완성까지 걸린 시간을 QA-04에서 측정한다. 현재 구현된 기반과 앞으로 만들 차별점을 구분한다.

기초 제작 시스템·물리와 AI 비교에 사용한 주요 공식 자료를 **2026년 12월 2일** 다시 확인했다. Unity AI 도구의 베타 안내·패키지 조건과 Unreal의 Preview·Experimental 범위는 각 자료를 따르며 정식 지원으로 확대 해석하지 않는다. 개별 기능의 제공은 확인했지만 제작 생산성의 비교 우위를 뜻하지 않는다.

## 상세 작업 목차

각 링크에서 현재 기반과 남은 구현·완료 기준을 함께 확인한다. 작업 ID는 진행 기록·검사·후속 설계에서도 같은 의미로 사용한다.

| 영역 | 작업 ID | 항목 수 |
| --- | --- | --- |
| [범용 게임 데이터와 행동](#범용-게임-데이터와-행동) | CORE-01~06 | 6 |
| [AI 중심 제작 흐름](#ai-중심-제작-흐름) | AI-01~08 | 8 |
| [프로젝트와 저장](#프로젝트와-저장) | PROJECT-01~05 | 5 |
| [네이티브 편집기와 재사용](#네이티브-편집기와-재사용) | EDIT-01~05 | 5 |
| [에셋 파이프라인](#에셋-파이프라인) | ASSET-01~05 | 5 |
| [렌더링과 그래픽 API](#렌더링과-그래픽-api) | RENDER-01~07 | 7 |
| [애니메이션과 연출](#애니메이션과-연출) | ANIM-01~04 | 4 |
| [물리와 캐릭터 이동](#물리와-캐릭터-이동) | PHYS-01~04 | 4 |
| [NPC와 길 찾기](#npc와-길-찾기) | NPC-01~03 | 3 |
| [게임 시스템과 장르](#게임-시스템과-장르) | GAME-01~04 | 4 |
| [게임 UI와 접근성](#게임-ui와-접근성) | UI-01~04 | 4 |
| [오디오](#오디오) | AUDIO-01~03 | 3 |
| [입력과 카메라](#입력과-카메라) | INPUT-01~04 | 4 |
| [레벨과 월드](#레벨과-월드) | WORLD-01~04 | 4 |
| [런타임과 프로세스](#런타임과-프로세스) | RUN-01~05 | 5 |
| [디버깅과 성능 도구](#디버깅과-성능-도구) | DEBUG-01~05 | 5 |
| [빌드와 배포](#빌드와-배포) | BUILD-01~05 | 5 |
| [실기기 검증과 품질](#실기기-검증과-품질) | QA-01~04 | 4 |
| [팀 협업과 버전 관리](#팀-협업과-버전-관리) | TEAM-01~03 | 3 |
| [멀티플레이와 온라인 기능](#멀티플레이와-온라인-기능) | NET-01~04 | 4 |
| [확장 SDK와 제작 생태계](#확장-sdk와-제작-생태계) | EXT-01~03 | 3 |
| [설명서와 제품 경험](#설명서와-제품-경험) | DOC-01~04 | 4 |
| [장기 확장 후보](#장기-확장-후보) | ADV-01~04 | 4 |

## 사용자 요구와 남은 작업 연결

| 요청한 제품 방향 | 이미 있는 기반 | 앞으로 완성할 범위 |
| --- | --- | --- |
| 코딩 없이 자연어로 게임 제작 | 내장 한국어 명령, AI의 검증된 장면 변경안, 네이티브 행동 폼 | 프로젝트 전체 계획·도구 실행·플레이 검사·수정, 범용 게임 시스템: AI-01~08, CORE-02~06, GAME-01~04 |
| 앱 안에서 AI 자격 증명·API 키 설정 | 설정에서 OpenAI·Ollama 선택, 키 입력·교체·삭제, macOS Keychain·Windows DPAPI 보관 | 새 행동 스키마의 실제 제공자 검증, 연결·모델 기능 진단·취소·사용량 안내와 원격 전송 범위: AI-01·03·06·08, QA-02 |
| 브라우저·WebView 없는 데스크톱 UI | AppKit·Win32 창과 네이티브 GPU 뷰포트 | 도킹·레이아웃·고해상도·다중 모니터·접근성·실제 IME 검증: EDIT-01~05, UI-04, QA-01 |
| 화면과 복잡한 작업의 프로세스 분리 | UI·호스트·플레이·작업 프로세스, 표준 입출력 파이프의 JSONL 통신 | 통신 보호의 미확인 실기기 검증, 작업 우선순위·예산·취소·성능 측정: RUN-01~04, DEBUG-03 |
| Metal·OpenGL·DirectX 지원 | macOS Metal·OpenGL, Windows Direct3D 11·OpenGL 구현 | 실제 장치 검증, 공통 재질·셰이더·리소스 계약, PBR·조명·그림자: RENDER-01~07, QA-01. Direct3D 12·Vulkan은 ADV-01 |
| 물리 엔진 | 강체·상자/구·중력·마찰·반발·점프, 제한된 접촉·감지, 일반 쌍 트리거 부피, signed group/mask 필터 | 광선/형상 질의·다양한 충돌체·캐릭터 이동·힘·관절, 이후 고급 물리: PHYS-01~04, ADV-02 |
| Unreal 사용자가 익숙한 편집 화면 | 뷰포트·아웃라이너·디테일·콘텐츠 드로어·원근/직교 뷰 | 기즈모·다중 선택·계층 편집·프리팹·도킹·작업 이력: EDIT-01~05 |
| 프로젝트 공용 에셋과 여러 레벨·포탈 | 프로젝트 아래 레벨 생성·복제·삭제·시작 지정, 공용 OBJ·포탈 왕복 | 다양한 에셋·종속 리소스, 전체 상태 보존·이어 하기·로딩·월드 확장: ASSET-01~05, PROJECT-01~04, WORLD-01~04 |
| Mac·Windows 네이티브 게임 배포 | 1.13에서 Mac Universal 앱·Windows x64/ARM64 EXE 내보내기, 프로젝트 10·같은 통신 계약의 템플릿 포함 | 재현 가능한 패키징·의존성 목록, 실기기 검증·공증·게시자 서명·배포 설정·업데이트: BUILD-01~05, QA-01~04 |

이 표는 요구와 작업 ID의 연결이며 상세 작업을 중복해서 추가한 것은 아니다. 코드 디렉터리는 현재 `native/desktop`, `internal/studio`, `internal/enginehost`, `internal/enginechild`, `internal/gamebundle`, `web/runtime`, `tests`, `tools` 등으로 나뉘어 있다. 세부 역할은 [데스크톱 실행 구조](DESIGN.ko.md#데스크톱-실행-구조)를 따른다. PROJECT-01은 이 소스 폴더 정리가 아니라 **사용자가 만드는 게임 프로젝트의 저장 구조**를 확장하는 작업이다.

## 기존 구현에서 먼저 보완할 부분

새 기능과 별개로 **1.13에도 남아 있는 작업**이다. 버전 협상·패킷과 큐 한도·짧은 입력 보존·작업 메시지 검증·연결 오류 화면·정상 종료는 1.8에 구현됐으므로 미구현 목록에서 제외했다. 아래 작업은 상세 목록의 기존 ID로 추적하며 중복 집계하지 않는다.

| 남은 문제 또는 확인 | 필요한 작업과 완료 판정 | 연결 작업·근거 |
| --- | --- | --- |
| 통신 보호의 Mac/Wine 검사는 있지만 모든 지원 장치의 실행을 확인하지 못했다. | 실제 Windows x64·ARM64와 Intel Mac에서 버전 불일치·부분 패킷·막힌 파이프·짧은 입력·종료를 검사한다. UI 응답·원인 안내·원본 보존·자식 회수를 함께 확인한다. | RUN-01, QA-01·03 · [통신 계약](DESKTOP-TRANSPORT.ko.md), [검증 기록](VERIFICATION.ko.md) |
| 통신 큐 한도와 별개로 전체 작업의 우선순위·메모리 예산·리소스 관리가 부족하다. | 가져오기·메시 생성·AI·내보내기를 중첩해 응답성과 총 메모리를 측정하고 진행률·취소·오래된 결과 폐기를 검증한다. | RUN-02·04, DEBUG-03 · [작업 호스트](../internal/studio/jobs.go) |
| 1.13의 형식 10 대기·작업·보간과 actor 필요 기능 조건까지 모의 요청·검증·재시도를 검사했으나 실제 제공자 생성은 미확인이다. | 앱 설정에 연결한 OpenAI·Ollama로 변환·컴포넌트·수식·타입 신호·레벨/공용 함수 요청과 미지원 모델·취소·응답 오류를 검사한다. 비밀을 기록하지 않으며 모의 검사를 모델 생성 성공으로 표시하지 않는다. | AI-03·06, QA-02 · [AI 변경안](../internal/studio/ai.go), [행동 스키마](../internal/studio/behavior_ai.go) |
| 1.8의 두 행동 중계, 1.9와 1.10의 최종 Manager 중계는 통과했으나 Wine 서버 경고를 남겼다. | 깨끗한 Wine 환경에서 반복 실행해 중계 도구·환경·제품의 원인을 분리하고 실제 Windows 결과와 구분한다. 1.10의 별도 정상 종료 5건·게임 파이프·OpenGL 성공에 경고가 없었다는 사실만으로 앞선 경고를 해결했다고 표시하지 않는다. | QA-02·03 · [버전별 검증 기록](VERIFICATION.ko.md) |
| 이번 배포의 Direct3D 11과 실제 Windows·Intel Mac 실행, 장기 사용·IME·다중 모니터·접근성 검증이 남아 있다. | 같은 프로젝트로 지원 OS·GPU·입력·표시 환경을 검사하고 최소 사양과 미지원 조합을 안내한다. 이전 Wine D3D11 실패도 실제 장치 문제와 구분한다. | QA-01·03, RENDER-06, EDIT-04, UI-04 · [대상별 실행 결과](VERIFICATION.ko.md) |
| 로컬 서명·템플릿 일치 검사는 있지만 Apple 공증·Windows 게시자 서명과 재현 가능한 빌드 체계는 미완료다. | 게시자 자격을 준비해 외부 배포를 검사한다. 동일 소스·의존성으로 재빌드하고 라이선스·소스·내장 UI·템플릿·예제 일치를 검증한다. | BUILD-03·05, QA-02 · [배포 일치 검사](../tools/verify_release.py) |

실기기와 게시자 자격이 필요한 검사는 코드 작성만으로 완료 처리하지 않는다. 해당 외부 조건과 실행 결과를 기록하면서 독립적으로 진행 가능한 구현은 계속할 수 있다.

## 목표와 유지할 조건

- 기본 편집기와 네이티브 배포 게임은 WebView 없이 네이티브 창과 GPU로 표시한다. macOS는 AppKit, Windows는 Win32 기반인 현재 경로를 유지한다. 선택적 HTML 배포의 실행 환경은 별도로 구분한다.
- UI, 프로젝트를 보유하는 호스트, 플레이 엔진, 무거운 작업의 프로세스 경계를 유지한다. 현재 로컬 통신은 표준 입출력 파이프이며 웹서버를 필수 구성으로 만들지 않는다.
- 한 프로젝트가 여러 레벨과 공용 에셋을 소유한다. 시작 레벨, 포탈 연결, 기존 프로젝트와 실행 취소 동작을 보존한다.
- AI 연결과 자격 증명은 앱 내부 설정에서 관리한다. 키를 프로젝트·배포 게임·로그에 포함하지 않는다. 내장 명령과 로컬 제작·플레이·내보내기의 오프라인 경로를 유지한다.
- 자연어가 주 작업면이다. 행동 그래프나 코드 보기 기능을 추가하더라도 사용자가 반드시 노드나 코드를 직접 작성해야 하는 흐름으로 만들지 않는다.
- Metal·Direct3D·OpenGL 등의 API 연결, 렌더링 기능, 장치별 실행 검증을 각각 구분한다. API를 지원한다는 이유로 고급 그래픽이나 모든 하드웨어의 동작을 보장하지 않는다.

## 1.13 제공 범위와 제약

| 영역 | 현재 제공하는 기능 | 앞으로 해결할 제약 |
| --- | --- | --- |
| 제작 | 한국어 명령, 네이티브 속성·변환·컴포넌트·변수·행동·수식·신호·함수 폼, 되돌리기·저장 | 기즈모·다중 선택·브라우저/Linux 계층 아웃라이너의 실브라우저/GPU 및 Mac/Windows native GUI 인수·프리팹·도킹·복합 편집 이력 |
| AI | 내장 명령, OpenAI·Ollama의 검증된 장면·행동 변경안 | 프로젝트 전체 문맥·다단계 제작·자동 플레이와 수정, 실제 제공자 회귀 |
| 게임 규칙 | 기존 3개 모드와 custom, 일반 엔티티·네 종류 컴포넌트·타입 변수·선언형 행동·수식·이벤트 데이터·동적 행동·레벨/프로젝트 공용 함수·58개 현재 속성 조회·대기·이름 작업 시작/교체/취소·로컬 위치/회전 보간. CORE-04 행동 8은 typed array/map/record 변수의 초기값·대입·체크포인트, collection length/get·append/removeAt·put/delete·contains/hasKey·primitive array sort·bounded primitive-array forEach 및 Go/JS와 native editor·validator source 및 project 13 AI schema의 descriptor 기반 복합 함수 시그니처까지 연결 | 프리팹 행동 공유·런타임 생성/삭제·FSM prefab remap·native graph authoring forms·nested actor remap·prefab state-machine capture selection |
| 레벨 | 생성·복제·삭제·시작 지정, 포탈 이동, 공용 에셋·게임 변수·재방문 행동 상태 | 전체 엔티티 상태 보존·세이브게임·비동기 전환·월드 스트리밍 |
| 에셋 | OBJ 형상 가져오기·재가져오기·검색·공유·배치 | UV·재질·텍스처·스켈레톤·애니메이션·오디오 가져오기 없음 |
| 그래픽 | macOS Metal·OpenGL, Windows Direct3D 11·OpenGL | 네이티브 경로는 정점 색상 중심. PBR·실시간 그림자·재질 편집 없음 |
| 물리 | Cannon.js 강체·상자/구·중력·마찰·반발·이동·점프, 컨트롤러 관련 감지·접촉·본체 속도 조회 | 범용 충돌 이벤트·질의·키네마틱·캐릭터 이동 보강·힘·관절·고급 물리 |
| 실행 구조 | UI·호스트·플레이·작업 분리, 버전 협상·큐와 시간 한도·감시·종료·행동 예산 | 전체 작업 스케줄러·메모리 예산·프로파일러·확장 API·제작자용 행동 디버거 |
| 배포 | macOS Universal 앱, Windows x64·ARM64 EXE, 선택적 HTML | 실기기 검증 보강, 공증·게시자 서명, 배포 설정과 업데이트 경로 필요 |

1.13의 주요 제작 한도는 다음과 같다. 상세 기본값과 물리 정책은 설명서를 따른다. 한도를 늘릴 때는 메모리·렌더링·저장·IPC의 검증도 함께 진행한다.

| 항목 | 현재 한도 또는 동작 | 연결 작업 |
| --- | --- | --- |
| 액터 | 장면당 최대 256개, 플레이어/controller 합계 정확히 1개. 기존 모드는 2개 이상과 관문이 필요하고 custom은 1개부터 관문 없이 가능 | CORE-02, GAME-01, WORLD-04 |
| 제작 트랜스폼 | 로컬 X·Z −64~64, 부모 없는 Y 0~12·자식 Y −64~64, 균일 크기 0.2~4, 축별 배율 0.05~20, 회전 각 축 −360~360도. 계층은 루트 포함 32단계이며 합성 행렬의 크기·특이성도 검사 | CORE-01, EDIT-01, WORLD-04 |
| 행동 데이터 | 레벨별 변수·규칙 각각 128개, 프로젝트의 고유 게임 변수 128개. 규칙별 AND 조건 최대 16개와 최상위 행동 1~32개. 저장 변수는 참/거짓·숫자·문자열만 지원 | CORE-03~04, RUN-03 |
| 수식·타입 신호 | 조건 값·set/add·emit payload·동적 행동 값, 수식 깊이 8·노드 64, 신호 레벨당 32개. 수치 중간값 ±1,000,000·문자열 160자, 평가 노드도 틱당 2,048 처리 예산 소비 | CORE-03~04, RUN-03 |
| 함수·행동 트리 | 레벨별 함수 32개·프로젝트 공용 함수 32개, 인자·지역값 각각 8개, 호출·블록 깊이 8. 최상위 행동 1~32/갈래 0~32/규칙·함수별 총 128. 원시 반환만 지원하고 호출/틱 예산은 범위를 함께 센다. 직접 문구 240자·계산 문자열 160자 | CORE-03~04, EDIT-03, DEBUG-01~02, RUN-03 |
| 대기·이름 작업·보간 | 보관하는 대기 흐름과 이름 작업 합계 128개, 동시 보간 128개. 기간 0~600초·기본 1초. 0초 대기는 다음 틱, 0초 보간은 즉시 적용. 틱당 2,048 예산을 모든 작업과 공유 | CORE-03, RUN-03 |
| 보간 대상·좌표 | controller가 없는 tree/rock/lamp/platform/gate/entity. component collider는 없거나 static/kinematic이어야 하고 legacy body 형식은 static만 허용한다. 제작 로컬 위치·XYZ Euler 각도를 보간하며 350→10도는 −340도 방향이다. 같은 채널의 새 보간/즉시 동작은 이전 흐름 전체를 취소한다. Kinematic component collider는 이 변환을 따라가며 동적 본체와 접촉한다. | CORE-03, PHYS-02~03 |
| 공용 함수·전송 용량 | 공용 목록의 compact UTF-8 JSON 512 KiB, 실행 장면+공용 목록 합계 3 MiB. 현재 행동+공용 목록 적용 요청도 ipc 메타데이터 포함 3 MiB이며 마지막 LF는 제외 | CORE-03, RUN-01~03 |
| 사용자 모델 하나 | OBJ 2 MiB, 정점 4,096개, 삼각형 8,192개 | ASSET-01, ASSET-04 |
| 사용자 모델 예산 | 공용 라이브러리 전체와 해당 레벨의 추가 중복 배치를 합산해 정점 20,000개·삼각형 20,000개. 모든 레벨의 배치를 한꺼번에 합산한 값은 아님 | ASSET-03, WORLD-04 |
| 네이티브 표시 메시 | 기본 생성 모델까지 포함해 장면당 최대 200,000삼각형 | RENDER-05, WORLD-04 |
| 프로젝트·게임 데이터 | 프로젝트 읽기·저장과 내보낸 게임 데이터에 32 MiB 한도 | PROJECT-01, BUILD-01 |
| 편집 기록 | 현재 세션에서 실행 취소·다시 실행 각각 최대 40개. 각 이력 스택의 64 MiB 예산에 따라 더 적게 유지될 수 있음 | EDIT-05, PROJECT-03 |
| 레벨 재방문 | 수집 이력·남은 시간·변수·행동 상태를 플레이 중 메모리에서 유지. 물리 물체·추적 액터는 원래 배치로 돌아가고 시작 이벤트·타이머는 다시 시작. 대기·이름 작업·보간은 이탈 시 취소하고 복원하지 않음. 앱 종료 후 이어 하기 없음 | PROJECT-04, WORLD-01 |

수치와 형식의 근거는 [장면 검증](../internal/studio/scene.go), [프로젝트 형식](../internal/studio/levels.go), [에셋 처리](../internal/studio/assets.go), [메시 생성](../web/runtime/mesh.js), [플레이 상태](../internal/studio/desktop_play.go), [배포 데이터](../internal/gamebundle/project.go)에 있다.

## 작업 상태와 우선순위

| 표시 | 의미 |
| --- | --- |
| 신규 | 1.5 비교 기준선에 없던 새 기능을 추가하는 작업. 현재 구현 상태는 각 행의 진행 열을 따른다. |
| 확장 | 기반 기능은 있으나 아래 완료 기준을 충족하지 못함 |
| 검증 | 구현·배포는 존재하지만 해당 환경의 확인 또는 배포 절차가 남음 |
| P0 | 범용 제작 기반 또는 현재 배포 신뢰성을 위해 먼저 처리 |
| P1 | 작은 게임을 자유롭게 완성하기 위한 핵심 기능 |
| P2 | 반복 제작, 팀 작업, 성능과 품질을 높이는 기능 |
| P3 | 대형 프로젝트·추가 장르·플랫폼을 위한 후속 후보 |

진행 상태는 다음 기준으로 갱신한다. 부분 기능을 배포했어도 해당 행의 남은 범위가 있으면 전체 완료로 바꾸지 않는다.

| 진행 | 판정 기준 |
| --- | --- |
| 대기 | 해당 작업의 남은 범위에 아직 착수하지 않음. 기존 기반 기능은 각 영역에 별도 기록 |
| 진행 중 | 일부 구현·설계를 진행했으며 남은 기능 또는 제작 흐름이 있음 |
| 구현 후 검증 중 | 명시한 구현은 있으나 대상 환경·인수 시나리오 검증이 남음 |
| 완료 | 해당 행의 전체 완료 기준, 코드·기획 리뷰, 필요한 배포·설명서 대조를 충족 |
| 외부 조건 대기 | 장치·자격·외부 서비스 등 선행 조건이 없어 진행할 수 없으며 조건을 기록 |

각 항목의 완료는 기능이 코드에 존재하는 것만으로 판정하지 않는다. 제작자 진입점, 자연어 또는 속성 편집, 저장·복원, 플레이, 대상 플랫폼 배포까지 해당 기능의 흐름이 이어져야 한다. 플랫폼 한정 기능은 지원 표와 진입점에서 범위를 표시한다.

## 범용 게임 데이터와 행동

1.6은 고정 8종 액터와 수집·레이스·생존 모드를 제공한다. 1.7에는 일반 엔티티와 `custom` 모드, 변수·조건·행동이 추가되어 고정 모드 밖의 규칙도 표현할 수 있다. 기존 액터·모드의 완전한 일반화는 CORE-02, 플레이 중 생성·삭제는 CORE-06에 남아 있다. 1.12의 현재 속성 조회와 1.13의 대기·이름 작업·변환 보간은 행동 값과 레벨/공용 함수에 연결된다. 프리팹과 자료 구조는 후속 작업이다. 이 영역은 AI 기능 확장의 선행 작업이다.

| ID | 상태·우선 | 구현할 일 | 완료 기준 | 진행 |
| --- | --- | --- | --- | --- |
| CORE-01 | 확장 · P0 | 위치·회전·축별 크기, 부모자식 변환과 안정적인 참조 | Linux Go/JavaScript의 3단계 affine hierarchy matrix와 display matrix 일치, 형식 4 저장 경계를 일반/race로 검사했다. Node에서 THREE 기준 변환·physics corner 일치 13개도 통과했다. [근거·제한](verification/core01-transform-parity-linux-20261205/summary.json). macOS/Windows native viewport·GPU에서 표시/충돌 일치와 저장 호환성을 실기기로 확인하는 단계가 남아 있다. | 구현 후 검증 중 |
| CORE-02 | 신규 · P0 | 일반 엔티티·컴포넌트 의미·내장 모드 계약을 사용자/AI/실행 경로에 연결 | CORE-02A actor profile·explicit conversion, CORE-02B generic gameplay role, CORE-02C versioned `collect`/`race`/`survive` v1 preset과 format13/savegame fingerprint 지원, CORE-02D browser/native/AI mode-selection host handoff를 Linux에서 구현·검사했다. [02A](verification/core02a-full-profile-conversion-linux-20261206/summary.json), [02B](verification/core02b-gameplay-roles-linux-20261206/summary.json), [02C](verification/core02c-mode-presets-linux-20261206/summary.json), [02D](verification/core02d-mode-authoring-linux-20261206/summary.json). Xcode/AppKit·Win32 native build 및 GUI/GPU/device acceptance, live AI provider call은 외부 OS/credential 선행조건이다. | 진행 중 |
| CORE-03 | 신규 · P0 | 이벤트·조건·행동과 실행 순서, 변수 비교·복사·타입 수식·이벤트 데이터, 동작 속성으로 값 연결, 재사용 행동 함수와 타입 있는 인자·반환값. 레벨·프로젝트 공용 함수 기반의 프리팹 행동 공유, 실행 중 액터·컴포넌트 속성 조회, 지연·대기·취소 가능한 타이머와 시간에 따른 값 보간 | 최신 소스의 Linux Go normal/gameplayer/race·Node·실제 행동 파이프가 통과했다. 프리팹 정의/참조·인스턴스 입력 갱신·공용 함수·spawn lifecycle·레벨 왕복 identity·checkpoint capture 표적 테스트를 함께 통과했다. [테스트·플랫폼 한계](verification/core03-linux-behavior-integration-20261205/summary.json). same-tree Mac/Windows 패키지·네이티브 폼·배포 게임 실행과 GUI/GPU 인수는 남아 있다. | 진행 중 |
| CORE-04 | 신규 · P0 | 엔티티·레벨·게임 범위의 타입 변수와 상태 머신. 배열·맵·레코드·타입 있는 엔티티 참조, 컬렉션 조회·추가·제거·순회·검색·정렬, 상태 진입/종료·전이 조건/우선순위와 복합 상태 | descriptor v1/행동 형식 8의 typed 변수 초기값·대입·체크포인트 검증 뒤 descriptor-backed array/map `length`·primitive/nested `get`, scalar array `append`/`removeAt`·`contains`·`sort`, map `put`/`delete`·`hasKey`와 bounded array/map `forEach`를 Go/JS/runtime에 연결했다. AI structured output은 scalar-leaf collection 연산 외에 composite array/map/record 상태 변수와 복합 함수 지역값을 생성하며 bounded JSON-string initial을 Patch decode 뒤 strict validator로 확인한다. [AI composite variable schema](verification/core04-ai-composite-variable-schema-linux-20261205/summary.json). 양 native 변수 창 source는 array/map/record의 중첩 typeSchema JSON과 초기값을 작성하고 게임 범위 descriptor 동등성을 검사한다. 최상위 record 작성 및 shared Windows portable descriptor·초기값 검증을 Linux에서 확인했다. [AI schema](verification/core04-ai-collection-schema-linux-20261205/summary.json), [native source·toolchain limit](verification/core04-native-collection-editor-source-20261205/summary.json), [중첩 작성·portable 검증](verification/core04-native-nested-descriptor-authoring-linux-20261205/summary.json), [복합 순회](verification/core04-map-iteration-linux-20261205/summary.json), [복합 값](verification/core04-composite-integration-linux-20261205/summary.json), [길이](verification/core04-collection-length-linux-20261205/summary.json), [조회](verification/core04-collection-get-linux-20261205/summary.json), [배열 변경](verification/core04-array-mutation-linux-20261205/summary.json), [맵 변경](verification/core04-map-mutation-linux-20261205/summary.json), [검색](verification/core04-collection-search-linux-20261205/summary.json), [정렬](verification/core04-collection-sort-linux-20261205/summary.json), [기본 순회](verification/core04-collection-iteration-linux-20261205/summary.json). 복합 조건 `eq`/`ne`에 같은 descriptor의 literal·변수·nested `get`을 지원하고, runtime은 배열·레코드·맵을 구조 비교한다. [복합 조건 근거](verification/core04-composite-conditions-linux-20261205/summary.json). Native action `forEach`와 9종 collection expression 입력 source를 Linux portable C++/source 검사로 확인했다. Native `get`은 nested array/map/record 결과 schema를 합성하고, `append`/`removeAt`/`put`은 현재 Go/JS runtime과 맞춰 primitive leaf만 처리한다. 결과 복합값은 같은 `typeSchema`에만 대입한다. [수식 근거·제한](verification/core04-native-collection-expressions-linux-20261205/summary.json), [action editor 근거](verification/core04-native-foreach-editor-linux-20261205/summary.json). nested `get` 결과의 추가 `get`·`length` chaining과 computed search/sort/mutation 입력을 연결했다. 복합 actor leaf는 strict 참조 검증과 checkpoint source-session remap을 지원한다. [nested actor 근거](../../../../docs/verification/core04-nested-actor-composites-linux-20261205/summary.json). 행동 형식 9 계층 상태 머신은 Go/JS authoring·runtime과 프로젝트 13 strict AI schema까지 연결했다. [상태 머신 근거](../../../../docs/verification/core04-state-machines-linux-20261205/summary.json). 프리팹 remap·native 목록/폼 상태 그래프 UI·상태 머신 캡처 선택은 Linux 검사까지 연결했다. Mac/Windows GUI 빌드·조작·GPU 인수와  AI schema 구조 검사는 통과했으며 live provider generation은 자격 증명 선행조건이다. native Mac/Windows 빌드·GUI/GPU acceptance는 Linux에서 검증할 수 없다. Go/JS authoring/runtime의 descriptor 기반 복합 함수 parameter/local/return은 연결하고 compiled Goja로 검증했다. [함수 근거](verification/core04-composite-functions-linux-20261205/summary.json). [chaining 검증](verification/core04-chained-collections-linux-20261205/summary.json). 복합 `eq`/`ne` 조건은 descriptor 일치와 구조 비교를 지원한다. [검증](verification/core04-composite-conditions-linux-20261205/summary.json). Xcode/MinGW native build·Mac/Windows GUI/GPU 인수는 별도다. [프리팹 상태 머신 Linux 검증](verification/core04-state-machine-prefabs-linux-20261205/summary.json). 프리팹 캡처 native UI에서 상태 머신 선택을 지원한다. | 진행 중 |
| CORE-05 | 신규 · P0 | 행동 실행 API와 버전 계약. 확장 표현 방식 및 스크립트 도입 여부 결정 | 데이터 기반 행동과 선택적 스크립트의 범위를 설계 기록에 남기고, 같은 행동을 두 OS와 배포 런타임에서 실행한다. | 구현 후 검증 중 |
| CORE-06 | 신규 · P1 | 플레이 중 엔티티·프리팹 생성·삭제·활성 전환과 생명주기 | 적·탄환·아이템을 생성·상호작용·삭제하고 부모·참조·이벤트·물리·렌더 리소스를 정리한다. 반복 실행과 레벨 전환 후 유령 충돌체가 남지 않으며 재시작·세이브의 보존 정책을 검사한다. | Current main product manifest 797/797 및 CORE-06 관련 9/9 경로가 최신 full run과 일치하며 Linux lifecycle/save full suite 통과. [Current-main source comparison](verification/core06-current-source-after-qa02-20261208/summary.json) · [Latest 29/29 full run](verification/docker-linux-ci-qa02-host-tools-review-fixes-20261208/summary.json) · [PR #58 historical closeout](verification/core06-current-root-linux-20261207/summary.json). Linux 구현·검증 완료 · Mac/Windows player·GUI/GPU·filesystem·device acceptance 대기 |
> **2026-12-05 · PROJECT-04 Linux path closeout (platform acceptance pending):** The current checkout has Linux CPU evidence for slot save/restore, migrations, reopening the scoped slot in a separate Go test process and fresh host, first-frame restore ACK, and shared C++ slot/renderer transaction models. The latest full `internal/studio` suite passed in 110.579 seconds with only three stale Mac/Windows artifact-fixture groups explicitly excluded. [Linux closeout evidence](../../../../docs/verification/project04-linux-closeout-20261205/summary.json). Remaining release acceptance requires a Mac Universal player rebuild with Xcode `xcrun`, Windows x64/ARM64 player rebuilds with LLVM-MinGW, a regenerated manifest v5, and native GUI/GPU plus packaged-app exit/relaunch tests. This Linux environment lacks both toolchains; [the integration report](../../../../docs/verification/project04-linux-integration-followup-20261205/summary.json) records that limit. HTML persistent save remains a separate unsupported browser contract.

범용화는 현재 규칙을 제거하는 방식이 아니라 기존 3개 모드를 새 기반으로 재현하는 방식으로 검증한다. 새 표현식이나 스크립트를 추가하면 RUN-03의 실행 제한도 함께 제공한다.

CORE-05의 현재 상태는 1.13의 공용 호출·속성 조회·대기/취소/보간까지 포함한 배포 행동 실행 API 기준이다. 실제 미확인 플랫폼의 실행 검증은 남아 있다. 프리팹 행동 공유와 후속 물리 제어 API는 CORE-03·PHYS-03에서 계속 추적하며 읽기/쓰기 허용 속성·타입·버전 계약과 최종 배포를 함께 검증한다.

공식 1.13에는 반복 timer 이벤트와 즉시 이동·회전에 더해 “문을 1초에 걸쳐 열고 3초 뒤 닫되 다시 상호작용하면 교체·취소”하는 대기·이름 작업·보간 흐름이 있다. CORE-03의 작업은 WORLD-01의 레벨 방문 수명을 따르며 이탈·승패·오류·종료·재시작 때 취소한다. 이미 적용된 상태와 진행 중 작업의 수명을 구분하고 작업은 재방문 시 복원하지 않는다. PROJECT-04의 앱 종료 후 이어 하기는 별도 미구현 기능이다. 내부 물리 틱의 반복은 제작자가 컬렉션을 순회하는 기능이 아니며 그 조작과 실행 예산은 CORE-04·RUN-03에서 함께 구현한다.

## AI 중심 제작 흐름

native Studio에서 전송 범위를 `전체 프로젝트`, 실행 방식을 `단계 나눠 검증`으로 설정하면 AI-02 제작 에이전트가 한 요청에서 최대 네 레벨 편집 단계를 고를 수 있다. 각 단계의 level ID는 장면 변경 대상을 지정하며, 그때까지의 전체 임시 프로젝트를 검증한다. 요청이 공용 함수나 Game UI 편집도 명시하면 이를 별도 project-wide 변경으로 같은 후보와 미리보기에 포함하고 레벨 한 곳에만 적용되는 것처럼 표시하지 않는다. 결과 미리보기는 장면 변경을 레벨 이름 아래, 공용 대상은 공용 그룹 아래 구분하고 제작자 승인을 기다린다. 승인하면 전체 변경이 저장/실행 취소 한 항목에 들어가며, 실패·취소는 어떤 레벨도 부분 저장하지 않는다. 현재 레벨 범위는 다른 레벨을 편집 대상으로 허용하지 않지만 기존 read-only 요약의 레벨 ID·이름·출구 참조는 전송될 수 있고, 다른 레벨의 전체 장면·규칙은 전송하지 않는다. 프로젝트 에셋 원본 편집이나 수동 변경과 AI 요청 여러 개를 함께 관리하는 이력은 추가하지 않는다. Linux 모의 제공자 회귀 근거는 [여기](verification/edit05-multilevel-ai-preview-linux-20261208/summary.json); 실제 제공자, AppKit/Win32 GUI·GPU 인수는 해당 자격 증명·서비스와 Mac/Windows 환경에서 해야 한다.

현재 AI는 선택한 액터·현재 장면, 공용 함수/사용처와 프로젝트 참조 요약을 바탕으로 검증된 JSON 변경안을 반환한다. AI-01에서 설정의 기본 범위는 유지하고, 제작자가 선택하면 모든 레벨의 규칙·오브젝트·컴포넌트·프리팹·에셋 사용 위치를 추가 전송한다. 레벨 ID로 같은 이름 대상을 구별하고 512 KiB 한도에서 초과 요청은 차단한다. 다른 레벨의 장면 데이터는 읽기 전용이며, 장면·규칙 변경안은 현재 편집 레벨과 공용 함수에 적용한다. 프로젝트 Game UI는 별도 `GameUIEdits` 쓰기 대상으로 한 번의 원자적 변경·undo에 포함된다. 1.10의 수식·타입 신호·동적 속성·레벨 함수에 이어 1.11은 공용 목록과 현재 행동 변경안을 전체 프로젝트 검증 후 한 작업으로 적용한다. 1.12는 58개 속성 조회·actor 필요 기능 조건, 1.13은 대기·이름 작업·변환 보간과 새 tween 조건의 변경안 형식도 검증한다. AI-02는 기본 꺼짐인 OpenAI/Ollama 제작 에이전트를 추가한다. 에이전트는 최대 4단계 계획을 만들고 각 단계에서 기존 변경 도구를 실행해 임시 프로젝트 전체를 검증한다. 마지막 변경안만 반환하므로 저장·되돌리기는 한 묶음이고, 실패·취소는 중간 후보를 버린다. 잘못된 OpenAI 단계는 자동 검증 오류와 함께 한 번 다시 생성한다. 브라우저 AI 요청에는 현재 편집 레벨의 장면만 도착하므로 공용 함수·게임 UI 변경은 실패 처리한다. 선택한 전송 문맥은 각 단계 요청에 반복 포함될 수 있어 호출 횟수·비용이 늘 수 있다. AI-03은 웹과 macOS/Windows host에 의미 있는 전후 비교, 적용 전 프로젝트 revision·저장 파일 충돌 재확인, 사용자 승인 뒤 단일 저장/실행 취소를 연결했다. Linux Go 표적 정상/race 테스트와 Node/native source wiring 검사는 통과했다. 실제 AppKit/Win32 build·GUI와 실제 OpenAI/Ollama 생성은 해당 툴체인·기기, 로컬 제공자 또는 API 자격 증명으로 인수해야 한다. 사용자 코드나 실제 플레이 자동 검사는 제공하지 않으며, 후자는 AI-04 범위다. 사용자 모델의 정점·면과 UI 이미지 원본 바이트는 원격 요청에서 제외한다. 여러 요청·레벨을 묶은 이력, 세션 간 undo, 실제 제공자·UI 인수는 후속 범위다.

미배포 게임 UI 개발본은 공용 UI·공개 참조 문맥을 더하고 장면·공용 함수·UI 변경을 한 번 검증·저장·되돌리도록 연결했다. 실제 제공자와 작성 화면 인수가 남아 있다. native Studio에서 한 요청으로 여러 레벨 장면을 묶는 AI Agent 경로는 이제 전체 프로젝트 미리보기·단일 저장·undo를 사용한다. AI-03·EDIT-05에 남은 범위는 수동 편집과 AI 변경의 공통 이력, 여러 요청/에셋 원본 편집, 세션 간 undo다.

선행 작업은 CORE-02~05, PROJECT-02~03이다. 기본 장면 편집 개선은 먼저 할 수 있지만, 범용 게임 로직 생성은 실행 모델과 함께 제공해야 한다.

| ID | 상태·우선 | 구현할 일 | 완료 기준 | 진행 |
| --- | --- | --- | --- | --- |
| AI-01 | 확장 · P1 | 프로젝트 전체 문맥. 여러 레벨·에셋·컴포넌트·규칙의 검색과 의존 관계 이해 | 서로 다른 레벨의 같은 이름 대상을 구별하고 올바른 ID만 변경하며 전송할 정보 범위를 설정에서 확인한다. | Current main 제품 797/797 및 AI-01 8/8 소스가 최신 full run과 일치한다. Linux 표적 Go 7/7 normal/race, vet, native source wiring 20/20 통과. 현재 레벨 기본, 전체 opt-in/512 KiB 제한, write 범위와 Game UI 분리, 다른 레벨 read-only를 확인했다. [현재 main 근거](verification/ai01-current-source-after-qa02-20261208/summary.json) · [전체 실행](verification/docker-linux-ci-qa02-host-tools-review-fixes-20261208/summary.json). Mac/Windows native UI 인수와 실제 OpenAI/Ollama 자격 증명/server는 외부 선행조건이다. |
| AI-02 | 신규 · P1 | 계획·도구 실행·검증을 반복하는 제작 에이전트 | 문·열쇠·퀘스트 요청을 여러 작업으로 나눠 완성하고, 중간 실패 시 상태를 설명하고 취소·복구한다. | Current main 제품 797/797 및 AI-02 10/10 경로가 latest full run과 일치한다. 표적 Go 12/12 normal/race, vet, native/web wiring 20/20, JS syntax 통과. 최대 4단계, 단계별 임시 검증, 한 번의 OpenAI stage retry, 실패/취소 폐기, 단일 undo 후보를 확인했다. [current-main 근거](verification/ai02-current-source-after-qa02-20261208/summary.json) · [29/29 full run](verification/docker-linux-ci-qa02-host-tools-review-fixes-20261208/summary.json). Live provider credentials/Ollama server, Mac/Windows native UI build·GUI acceptance 대기. Gameplay testing은 AI-04 범위다. |
| AI-03 | 확장 · P1 | 변경 전후 비교, 관련 변경을 묶은 실행 취소, 충돌 처리 | 사용자가 바꾼 최신 내용을 오래된 AI 결과가 덮어쓰지 않는다. 변경 묶음을 확인하고 한 번에 되돌린다. | 웹과 native host에 비교/승인/폐기 흐름, 저장 시 base revision 및 외부 저장 충돌 검사를 연결했다. Native preview는 메모리에서만 대기하며 승인 때 한 번 저장하고 한 번 undo를 만든다. Linux Go AI·project 함수 targeted normal/race와 vet, Node 8/8, JS syntax, native source wiring이 통과했다. 전체 `internal/studio` normal run은 Mac template의 `engine.json` 및 Windows template의 엔진 버전 리소스를 요구하는 세 package artifact 테스트 그룹에서 실패했다. macOS AppKit/Windows Win32 build·GUI, 실제 OpenAI/Ollama 생성은 해당 toolchain/device 및 provider credentials에서 인수 대기다. [통합 검증·제한·실패 로그](verification/ai03-staged-preview-linux-20261206/summary.json). |
| AI-04 | 신규 · P1 | 자연어로 지정한 게임 조건의 자동 플레이 검사 | “열쇠 없이 닫힘, 획득 후 열림”을 실제 런타임 입력으로 검사하고 실행 결과를 저장한다. | Linux headless API 경로와 실제 enginechild 입력/assertion/보고서 저장을 표적 검증했다. UI 프로젝트는 아직 미지원이며 provider generation과 native/package/GPU 인수는 남는다. [결과·제한](verification/ai04-headless-playtest-linux-20261206/summary.json). |
| AI-05 | 신규 · P1 | 런타임 오류·실패한 조건의 설명과 수정 | 실패 위치·관련 행동·재현 절차를 제작자에게 보여 주고 수정 후 같은 검사로 다시 확인한다. | Linux 서버·웹 경로를 구현했다. v2 보고서, 관련 규칙/행동 진단, 같은 계획 재실행형 수정 후보와 웹 편집기의 실행·진단·후보 미리보기/승인을 연결했다. 표적 Go 및 Node 검증은 통과했다. 초기 전체 Node 실행에서 발견된 controller-ground contact 회귀를 수정해 전체 544/544로 통과했다. 실제 provider 및 Mac/Windows GUI·패키지/GPU 인수는 각각 자격 증명과 해당 OS 툴체인/기기가 필요하다. scene-only 브라우저 요청은 UI 프로젝트 문맥을 지원하지 않는다. [검증·한계](verification/ai05-playtest-repair-linux-20261206/summary.json).
| AI-06 | 확장 · P1 | 앱 내 제공자/모델 프로필·연결 시험·호환 기능·요청 취소·사용량과 비용 정보. 추가 제공자·사용자 지정 주소의 지원 범위 결정 | 기존 키 입력·교체·삭제를 유지하며 제공자 실패와 미지원 기능을 구분한다. 추가 주소의 자격 증명 전송 대상을 명확히 한다. 비용·사용량은 보고 값과 추정·미보고를 구분한다. | Linux 일부 완료: OpenAI/Ollama마다 최대 20개의 이름 프로필을 저장·선택·갱신·삭제하며 각 프로필에는 모델·주소만 포함한다. OpenAI 키는 OS vault에 유지되고 모든 OpenAI 프로필이 공유한다. 연결 시험은 OpenAI 모델 조회/Ollama `/api/show`만 실행해 토큰을 사용하지 않고 생성·구조화 출력 호환성은 미확인으로 표시한다. 모델 조회 HTTP 400, 생성 구조화 출력 HTTP 400, API key 401, 프로젝트 권한 403을 서로 다른 안내로 분리했다. OpenAI Responses·Ollama의 입력/출력 토큰을 다중 호출 합산해 성공 응답과 모델 출력 검증 오류, 웹 AI·자동 플레이·수정 및 native 변경안 미리보기에 표시한다. 응답에서 얻지 못한 수치와 비용은 미보고로 구분한다. 이름 프로필 Go 5개·Node 12/12, 진단 Go 4개·vet·gofmt·diff 통과. 명시적 구조화 출력 시험을 추가했다. 저장된 연결 메타데이터 시험은 토큰을 사용하지 않는 경로로 유지하고, 사용자가 별도 동작을 선택해야만 합성 JSON 요청을 최대 32(OpenAI)/16(Ollama) 토큰으로 보낸다. 프로젝트 문맥 없이 실행하며 모델 보고 사용량과 미보고 비용을 구분한다. local 모드 버튼은 숨기거나 비활성화한다. Linux 표적 Go normal/race 각각 6개, vet, JS syntax, native source wiring 11개와 diff가 통과했다. 추가 provider/주소·자격 증명 대상 정책, 신뢰 가능한 비용/청구 정보, 실제 provider 요청과 macOS/Windows UI 인수는 남는다. [명시적 시험](verification/ai06-capability-probe-linux-20261207/summary.json). [연결 진단](verification/ai06-compatibility-diagnostics-linux-20261206/summary.json), [이름 프로필 구현·검증·제한](verification/ai06-named-profiles-linux-20261206/summary.json), [이전 provider 설정 프로필](verification/ai06-provider-profiles-linux-20261206/summary.json), [토큰 보고·검증·리뷰](verification/ai06-provider-usage-linux-20261206/summary.json). |
| AI-07 | 신규 · P2 | 이미지·텍스처·모델·음성·효과음·애니메이션 생성 서비스 연결 | 생성물을 에셋으로 저장하고 출처·사용 조건을 기록하며, 교체·재생성·내보내기가 같은 에셋 파이프라인을 따른다. | 대기 |
| AI-08 | 신규 · P2 | 시각적 피드백과 지속적인 제작 의도 관리 | 선택 영역·화면·기획 요구를 요청에 연결하고, 원격 전송 선택과 변경 이력을 유지한다. 지원하지 않는 요구는 완료로 표시하지 않는다. | 대기 |

## 프로젝트와 저장

1.13은 형식 1·2·4~10의 단일 장면과 형식 3~10의 다중 레벨 프로젝트를 읽고 제작 데이터를 원자적으로 저장한다. 변환은 형식 4, 일반 엔티티·행동·custom 모드는 5, 수식·타입 신호는 6, 동적 행동·레벨 함수는 7, 공용 정의는 최소 8이 필요하다. 1.12 속성 조회·actor 필요 기능 조건을 레벨에 쓰면 장면 9·행동 5, 공용 정의에만 쓰면 프로젝트 9·호출 장면 8/행동 4를 사용한다. 새 문법이 없는 파일과 원래 logic이 없는 파일의 최소 빈 초안은 불필요하게 승격하지 않는다. 1.13 시간 동작이나 tween 조건을 레벨에 쓰면 장면 10·행동 6, 공용 정의에만 쓰면 프로젝트 10·호출 장면 8/행동 4를 사용할 수 있다. 실제 1.12의 형식 10 거부·원본 보존을 검사했으며 이전 1.11의 형식 9 검사 기록도 보존한다. 프로젝트 저장과 플레이어의 세이브게임은 별개의 기능이다.

| ID | 상태·우선 | 구현할 일 | 완료 기준 | 진행 |
| --- | --- | --- | --- | --- |
| PROJECT-01 | 확장 · P1 | 큰 게임 프로젝트용 디렉터리 구조·에셋 데이터베이스·휴대용 묶음. 원본·가져온 리소스·재생성 가능한 캐시·배포 산출물 구분 | 데스크톱은 다중 레벨 `.vibereal` 묶음과 기존 JSON을 열며, 프로젝트 공용 OBJ 원본은 형식 18 및 bundle `sources/<asset-id>.obj`에 보존한다. 원본은 2 MiB/개·32 MiB/프로젝트이고 런타임·배포·save fingerprint에서 제외된다. PR #148은 기존 간단한 멀티레벨 `.vibereal` 프로젝트의 열기·레벨 전환·장면 편집·자동 저장·내보내기를 한 기능으로 구현했고 Linux Go normal/race·vet·Chromium 검증을 통과했다. 최종 리뷰 head `f11f2084a27e473aacd5b073eca25bbba749165e`의 무발견 재리뷰 코멘트 #7514951648 뒤 2026-12-08 11:07:30Z merge commit `889fa96d9e9c9912f4d4b1e98bd416f7bfcf11d4`로 squash merge했다. OBJ 원본·공용 함수·프리팹·사용자 컴포넌트·게임 UI·식별/출시 설정이 있는 프로젝트는 데스크톱 편집기에서 열도록 거부하고, 레벨 생성·삭제·이름·시작 레벨 변경도 데스크톱 전용으로 남긴다. [Linux Chromium 검증 근거](verification/project01-browser-multiscene-linux-20261208/summary.json). PR #144/#145 병합과 Linux 왕복·Undo/Redo·legacy·손상 hash·runtime·browser rejection 검증은 [OBJ 원본 근거](verification/project01-obj-source-linux-20261208/summary.json)에 있다. [프로젝트 폴더 계약](PROJECT-DIRECTORY-CONTRACT.ko.md) 및 PR #146에서 Linux 폴더 열기·저장, symlink·추가 파일 거부, 단계 교체·오류 rollback을 구현했다. PR #146은 final head `1dbf55f4a9340e1c55cf7aa127d6a70fe710a605`를 독립 리뷰한 뒤 merge commit `65607fd234fbbc9e6b83ba6a6c53ec7b1ffa36d9`로 병합했다. [폴더 저장 근거](verification/project01-directory-store-linux-20261208/summary.json) · [PR #146 리뷰](https://github.com/zxcv859500/vibereal/pull/146#issuecomment-7512192170). OBJ 원본이 남아 있는 손상·누락 메시 파일을 복구하고, 복구 불가 경로를 진단하는 Linux 구현을 마쳤다. 독립 리뷰에서 발견한 저장 교체 중 폴더 변경 손실 가능성은 백업 이동 뒤 지문 재검사·원위치 복구와 재현 테스트로 수정했다. 수정판 normal/race·vet 검증과 변경 문서·로그는 [복구 근거](verification/project01-resource-repair-linux-20261208/summary.json)에 있다. 기능 PR #147은 최종 리뷰 head `62bde6efb9ee825406fd46f21e54fab91ef50a47`에서 추가 지적 없이 2026-12-08 10:13:45Z에 squash merge commit `fd536446e76bef188d22ed4d0216abfde5776eb7`로 병합했다([1차 finding](https://github.com/zxcv859500/vibereal/pull/147#issuecomment-7513449563), [수정·검증](https://github.com/zxcv859500/vibereal/pull/147#issuecomment-7513619376), [무발견 재리뷰](https://github.com/zxcv859500/vibereal/pull/147#issuecomment-7513640451)). 외부 폴더는 수동 스냅샷이며 자동 동기화하지 않는다. 남음: 브라우저 다중 장면 편집과 AppKit/Win32·APFS/NTFS 기기 인수. | bundle·OBJ 원본·폴더 저장·손상 에셋 복구 구현 및 Linux 표적 검증 완료; PR #147 병합 · 브라우저 다중 장면 편집 PR #148 병합 |
| PROJECT-02 | 확장 · P0 | 형식 마이그레이션과 기능 호환성 검사 | core format 1–13·17–18 roundtrip, 14–16 reserved envelope 경계와 19+ future-format rejection을 Linux Go CPU에서 확인한다. format18은 사용자 컴포넌트 format17 데이터를 유지하면서 선택적 OBJ 원본 맵을 더한다. [현재 format18 경계·계약 검사](verification/project01-obj-source-linux-20261208/summary.json), [기존 migration 회귀](verification/project-format-migration-20261204/summary.json). 미지원 미래 형식은 migration과 fixture를 추가하기 전까지 거부한다. Mac/Windows의 구·현재 프로젝트 가져오기·저장 인수는 해당 OS toolchain과 기기가 필요하다. | 진행 중 |
| PROJECT-03 | 확장 · P1 | 자동 저장 세대, 백업·복구, 이름 있는 체크포인트 | 자동 세대(5분·5개·128 MiB)와 별도 이름 지정 복구 지점(10개·256 MiB, 80자 이름)을 제공한다. Linux Go normal/race·`go vet`, C++ model 25개, Mac/Windows source wiring 15개를 통과했다. [자동 세대 근거](verification/project03-generations-linux-20261206/summary.json), [이름 지정 지점 결과·source hash](verification/project03-checkpoints-linux-20261206/summary.json). 지점은 삭제할 수 있고 자동 회전에서 보존되며, checksum·형식을 다시 검사한 뒤 복구한다. portable 프로젝트 본문만 저장한다. AppKit/Win32 build·GUI, 강제 종료·전원 손실·디스크 부족·지원 OS 파일시스템 인수는 해당 기기에서 남아 있다. | 진행 중 |
| PROJECT-04 | 신규 · P1 | 세이브 슬롯·이어 하기·게임 전역 상태, 세이브 버전 변환 | Current main matches 787/797 latest Docker-run manifest paths; ten listed paths differ (five PHYS-03 and five PROJECT-01 bundle integrations), with two new PROJECT-01 Go paths added after that run. All 15 PROJECT-04 paths still exactly match the 29/29 Docker Linux full-run manifest. Save/restore/recover/delete, editor/player isolation, migrations, revision CAS, accepted-frame receipt and fresh-host process restart passed in the Linux full suite before PR #144. [Latest source comparison and platform prerequisites](verification/project01-portable-bundle-linux-20261208/summary.json) · [Docker full run](verification/docker-linux-ci-qa02-host-tools-review-fixes-20261208/summary.json). Linux implementation/verification complete; Mac/Windows player/manifest regeneration needs Xcode/xcrun and LLVM-MinGW, and GUI/GPU/filesystem/package restart acceptance needs those OS devices. | Linux 구현·검증 완료 · Mac/Windows 인수 대기 |
| PROJECT-05 | 확장 · P2 | 프로젝트 생성·템플릿·최근 항목·복제·보관, OS에서 프로젝트 파일 열기 | Finder·탐색기의 더블클릭과 최근 항목으로 프로젝트를 연다. 앱 실행 중 열기 요청·한글 경로·누락 파일을 처리하고 여러 프로젝트의 이름·에셋·설정·저장 위치가 섞이지 않는다. 파일 연결 등록은 BUILD-02와 함께 검증한다. | 대기 |

2026-12-05 Linux follow-up에서 PROJECT-04 저장·새 host·별도 Go test OS 프로세스 재시작·복원 첫 프레임 경로를 normal/race/gameplayer로 통과했다. 구버전 checkpoint의 변수 rename/default를 child에서 바꾸고 fresh source/catalog에 재결속하는 것에 더해, 첫 native frame 승인 뒤 같은 slot을 기존 index revision으로 CAS 갱신한다. 삭제 레벨 fallback은 registry/history와 simulation/physics/behavior/UI checkpoint `levelId` 참조를 새 레벨로 바꾼다. [fallback 근거](verification/project04-level-fallback-linux-20261205/summary.json), [변환·slot commit 근거](verification/project04-migration-schema-linux-20261205/summary.json). 변환표 JSON editor와 기본 연속 경로 초안 소스도 연결했으며 host schema validation과 저장 왕복이 Linux normal/race에서 통과했다. [편집 경로 근거](verification/project04-migration-authoring-linux-20261205/summary.json). native GamePlayer menu/slot/restore ACK 소스는 연결됐지만 same-tree Mac/Windows package 재생성과 실제 창/GPU 표시가 없으므로 official export gate는 유지한다. GUI migration 입력, UI/world 자원의 물리적 교체·기존 화면 보존과 packaged app 재시작은 인수 전이다. HTML 영속 저장은 별도 브라우저 계약이다.

## 네이티브 편집기와 재사용

아웃라이너·디테일·콘텐츠 드로어·원근 및 직교 뷰·와이어프레임·변환 속성 편집은 이미 있다. 컴포넌트·변수·행동의 네이티브 폼에 이어 1.9에는 수식·타입 신호, 1.10에는 함수·인자·지역값·분기·반환, 1.11에는 레벨/공용 범위·저장된 사용처·복제·원자 적용을 추가했다. 1.12에는 값 편집의 액터 속성 조회와 함수 인자의 필요 기능 선택, 1.13에는 기존 행동 트리에 기다리기·이름 작업 시작/취소·위치/회전 보간과 tween 조건을 추가했다. Mac의 창 위치·크기 저장은 있지만 패널 도킹·패널별 배치 저장은 없다. 브라우저/Linux 계층 아웃라이너는 PR #69에서 구현·병합했고, 표시 없는 엔티티의 뷰포트 선택·초점은 PR #82에서 구현·병합했다. Mac/Windows native GUI/GPU 인수, 기즈모·다중 선택·액터 복제·프리팹은 남아 있다. 프리팹은 CORE-02~05와 안정적인 에셋 참조에 의존한다.

| ID | 상태·우선 | 구현할 일 | 완료 기준 | 진행 |
| --- | --- | --- | --- | --- |
| EDIT-01 | Linux 기능 완료 · PR #150 병합 · P1 | 브라우저 뷰포트 변환, 다중 선택, 공유/활성 피벗, 스냅, 로컬/월드 축, 계층 복사·붙여넣기·복제 | Node 642/642·Chromium 재리뷰 무발견. final head `c8e88d5bdf2329b16d5a16df74b43c9fcb21af57`은 merge commit `7f4e7a1e95acefe08afb992257bdf6268ffa8af3`로 squash merge했다. native GUI/GPU·실기기 인수는 Mac/Windows에서 필요. |
| EDIT-02 | 확장 · P1 | 부모자식 아웃라이너, 컴포넌트 디테일, 참조 선택·검색, 표시 없는 엔티티 표식, collider/trigger 형상 드래그 handles | 자식 이동·참조 변경·컴포넌트 추가를 UI와 자연어로 수행하고 잘못된 관계를 설명한다. 감지·논리 엔티티를 뷰포트에서 선택·초점 이동하고 collider/trigger 중심·크기를 핸들로 조정해 저장·재열기·실행 결과가 일치하는지 확인한다. 브라우저 아웃라이너(PR #69)는 계층 표시·검색을 구현했고, 부모 선택 UI(PR #71)와 행 드래그(PR #73)는 부모 지정·해제를 연결했다. 부모 변경은 로컬 transform을 보존하며 validator·Undo/저장 경로를 사용하고 `scene.objects` 순서는 바꾸지 않는다. 형제 재정렬(PR #75)은 같은 부모 행의 위/아래 영역 또는 Alt+위/아래 키 입력으로 가능하며 검색 중에는 재정렬을 막는다. 부모 참조 검색(PR #80)은 이름·종류 검색, ‘없음’ 연결 해제, 같은 이름·대소문자만 다른 이름의 ID 구분, 알려진 ID 직접 입력을 지원한다. 계층 표적 11/11을 통과했다. [부모 참조 검색 Linux 근거](verification/edit02-parent-reference-search-linux-20261207/summary.json). 렌더 없는 논리 엔티티 작성·계층 표식(PR #78)은 메뉴·검증·undo/저장·도움말과 스크린리더 설명을 연결했다. [논리 엔티티 Linux 표적 근거](verification/edit02-logical-entity-authoring-linux-20261207/summary.json) · [형제 순서 Linux 표적 근거](verification/edit02-hierarchy-sibling-order-linux-20261207/summary.json). PR #78의 exact-head Actions run #49는 Windows helper 컴파일 실패로 패키지를 만들지 못해 Mac CPU, Linux 전체, Windows host/savegame 검증이 건너뛰어졌다. 브라우저 기본 컴포넌트 상세(PR #85)는 마지막 컴포넌트 제거 P2 수정·무발견 재리뷰 후 `384410b30bce052d127a6c4bdeee821357b56690`로 병합했다([근거](verification/edit02-browser-component-details-linux-20261207/summary.json)). 실제 브라우저 GPU·Mac/Windows native GUI/GPU 인수는 남아 있다. 논리 엔티티의 편집 뷰포트 선택·초점(PR #82)은 보라색 마커, 플레이 중 숨김, nativeFrame 제외를 구현했고 표적 17/17·전체 Node 610/610을 통과했다. [뷰포트 선택 Linux 근거](verification/edit02-logical-entity-viewport-selection-linux-20261207/summary.json). 부모 선택 UI의 Linux 표적 근거는 [여기](verification/edit02-parent-selector-linux-20261207/summary.json), 아웃라이너의 리뷰·병합 근거는 [여기](verification/edit02-hierarchy-tree-linux-20261207/summary.json), 행 드래그의 리뷰·병합 근거는 [여기](verification/edit02-hierarchy-drag-linux-20261207/summary.json)다. | 진행 중 |
| EDIT-03 | 신규 · P1 | 동작·계층을 포함하는 프리팹, 외부 연결과 인스턴스 재정의·원본 적용·복원·연결 해제 | 문 프리팹 수정이 여러 레벨에 반영되고 인스턴스별 값·실행 순서·외부 연결을 보존한다. 실패한 수정은 일부만 저장되지 않으며, 저장·재열기·실행 취소·플레이·내보내기의 결과가 같다. | 진행 중 |
| EDIT-04 | 확장 · P2 | 도킹·패널 크기·레이아웃 저장, 다중 모니터·고해상도 화면 | 모니터 제거·배율 변경·작은 창에서도 필수 조작을 잃지 않고 레이아웃을 초기화할 수 있다. Windows에서 서로 다른 DPI의 모니터로 이동할 때 레이아웃·폰트·입력 좌표를 갱신한다. | 대기 |
| EDIT-05 | 확장 · P1 | 여러 레벨·에셋·행동을 묶는 편집 이력과 미리보기 | 복합 작업이 일부만 적용되지 않으며 수동 편집과 AI 편집을 같은 이력에서 되돌린다. 세션을 넘는 기록은 PROJECT-03과 연결한다. | PR #151 리뷰 중. 첫 기능: native Studio AI Agent에서 한 요청의 1~4개 레벨 장면 변경을 전체 프로젝트 검증·레벨별 미리보기·단일 저장/실행 취소로 연결. 표적 normal/race·vet 통과. [근거](verification/edit05-multilevel-ai-preview-linux-20261208/summary.json). 남음: 수동 편집 이력 통합, 여러 요청 묶기, 세션 간 실행 취소, 에셋 원본 편집, 실제 OpenAI/Ollama, AppKit/Win32 GUI·GPU 인수. |

프리팹의 첫 구현 범위는 프로젝트 공용 원본과 레벨별 인스턴스다. **중첩 프리팹·원본을 상속하는 변형(variant)**은 EDIT-03의 후속 P2 확장 후보이며 1.14 계약에는 포함하지 않는다. 도입할 때는 상속 순서·순환 거부·원본 삭제·재정의 충돌·저장 마이그레이션의 별도 인수 기준을 먼저 확정한다. 첫 범위의 완료와 이 후속 후보의 지원 여부를 구분해 기록한다.

## 에셋 파이프라인

현재 OBJ에서는 정점·면만 읽으며 UV·원본 법선·재질 선언을 사용하지 않는다. 고유 모델 ID를 통한 모든 레벨에서의 공유, 이름 변경·재가져오기는 구현되어 있으며, 라이브러리에서 삭제해도 배치된 액터의 모델은 보존한다. 폴더·태그·미디어·종속 리소스 관리는 필요하다. ASSET-03·04는 이미 있는 모델 관리와 비동기 작업 경로를 여러 리소스 유형·사용처·캐시·플랫폼 변환으로 확장하는 작업이다.

| ID | 상태·우선 | 구현할 일 | 완료 기준 | 진행 |
| --- | --- | --- | --- | --- |
| ASSET-01 | 확장 · P1 | glTF/GLB와 확장 OBJ 가져오기, 축·단위·법선·UV 보존. FBX는 별도 도입 검토 | 지원 형식을 진입점에 표시하고 표준 예제의 형상·크기·UV가 두 플랫폼에서 일치한다. FBX 의존성·배포 조건을 결정 전 지원으로 표시하지 않는다. | 대기 |
| ASSET-02 | 신규 · P1 | 이미지·텍스처·재질·스켈레톤·클립·오디오 에셋 유형 | 유형별 직렬화·참조·저장 계약을 먼저 확정한다. 가져오기·미리보기·재생·배포는 해당 렌더링·애니메이션·오디오 작업과 함께 검증하며 미지원 유형은 거부한다. | 대기 |
| ASSET-03 | 확장 · P1 | ID·해시·종속 관계, 사용처 조회, 이동·삭제·중복 정리 | 사용 중인 텍스처 삭제나 파일 이동에서 참조를 복구하고 필요한 리소스만 배포한다. | 대기 |
| ASSET-04 | 확장 · P2 | 비동기 가져오기·취소·변환 캐시·변경 감지, 플랫폼별 변환 | 큰 에셋 처리 중 편집기를 조작하며 취소할 수 있고, 원본 변경 시 인스턴스 설정을 보존한다. | 대기 |
| ASSET-05 | 확장 · P2 | 폴더·태그·필터·메타데이터·라이선스·외부 제작 도구 왕복 | 에셋의 원본과 사용 조건을 추적하고 재가져오기·프로젝트 전달 후에도 연결이 유지된다. | 대기 |

## 렌더링과 그래픽 API

현재 네이티브 메시에는 좌표와 RGB를 넣고 기본 조명을 정점 색으로 계산한다. 다음 기능을 위해 정점 형식·재질·셰이더·GPU 리소스의 계약을 확장해야 한다. ASSET-01~03의 형식·참조 계약과 CORE-01~02가 선행한다. 에셋 미리보기와 배포의 완성은 렌더링 구현과 함께 검증한다.

| ID | 상태·우선 | 구현할 일 | 완료 기준 | 진행 |
| --- | --- | --- | --- | --- |
| RENDER-01 | 확장 · P1 | 공통 렌더링 계약, 인덱스·법선·UV·재질, GPU 리소스 수명 | Metal·D3D11·OpenGL의 지원 차이를 명시하고 같은 자료의 결과를 비교한다. 장치 재생성 시 리소스를 복구한다. | 대기 |
| RENDER-02 | 신규 · P1 | 텍스처 샘플링·PBR 재질·투명도·색 공간·재질 속성 편집 | 기본색·법선·금속성·거칠기가 편집기와 배포 게임에서 적용되고 텍스처 누락을 진단한다. | 대기 |
| RENDER-03 | 신규 · P1 | 방향·점·스폿 조명, 실시간 그림자, 환경광·반사 | 조명을 움직이면 장면이 갱신되고 그림자 해상도·비용을 설정한다. 고급 GI는 별도 단계로 남긴다. | 대기 |
| RENDER-04 | 신규 · P2 | 게임 카메라·렌더 타깃, 톤 매핑·안티앨리어싱·후처리·파티클 | 카메라와 효과를 제작자가 구성하고 품질 단계별 결과·비용을 비교한다. | 대기 |
| RENDER-05 | 신규 · P2 | 인스턴싱·배칭·시야 및 가림 판정·LOD·텍스처 스트리밍 | 합의한 기준 장면에서 GPU 시간·메모리·드로 호출을 측정해 최적화 전후를 기록한다. | 대기 |
| RENDER-06 | 확장 · P2 | 품질 프리셋·기능 탐지·최소 OS/GPU 지원표와 백엔드 진단 | 장치 생성뿐 아니라 실제 그리기·화면 표시를 검사한다. 미지원 장치에서 대체 경로나 정확한 안내를 제공하며 선택한 API와 실제 API를 구분한다. | 대기 |
| RENDER-07 | 신규 · P2 | 사용자 재질·셰이더·VFX의 재사용 정의와 시각적 편집 | 자연어로 효과를 구성하고 속성·연결 관계를 확인한다. 컴파일 실패 시 기존 재질을 보존하고 백엔드 지원·컴파일 캐시·실행 비용을 검사한다. | 대기 |

Direct3D 12·Vulkan, 가상화 지오메트리, 레이트레이싱·고급 GI는 ADV-01의 후속 범위다. 모든 그래픽 API가 모든 고급 기능을 동일하게 제공한다고 가정하지 않는다.

## 애니메이션과 연출

현재 캐릭터에는 단순한 전체 회전·흔들림이 있으며, 스켈레탈 애니메이션 시스템은 없다. ASSET-02의 타입·저장 계약과 RENDER-01을 먼저 준비하고 클립 미리보기·배포는 애니메이션 구현과 함께 완성한다.

| ID | 상태·우선 | 구현할 일 | 완료 기준 | 진행 |
| --- | --- | --- | --- | --- |
| ANIM-01 | 신규 · P1 | 스켈레탈 메시·스키닝·애니메이션 클립 | 가져온 캐릭터의 걷기·공격 클립을 시간에 맞춰 재생하고 배포 게임에서 같은 자세를 표시한다. | 대기 |
| ANIM-02 | 신규 · P1 | 상태 전환·블렌딩·레이어·애니메이션 이벤트·루트 모션 | 이동 속도와 상태에 따라 클립이 전환되고 공격 이벤트·충돌·이동의 기준이 일치한다. | 대기 |
| ANIM-03 | 신규 · P2 | 리타게팅·IK·리깅 보조 | 서로 다른 캐릭터에 애니메이션을 적용하고 발·손 접촉을 조정한다. | 대기 |
| ANIM-04 | 신규 · P2 | 타임라인·컷신·카메라 연출 | 장면·카메라·소리·애니메이션을 묶고 건너뛰기·재시작·레벨 전환을 처리한다. | 대기 |

## 물리와 캐릭터 이동

논리 물리 틱은 120Hz, 플레이 상태 전달은 약 30Hz다. 고속 이동체는 논리 틱 안에서 최대 128개의 적응형 Cannon.js 솔버 하위 틱을 사용한다. Linux 개발본은 일반 액터 쌍에 실제 콜라이더 부피 겹침·접촉 시작/종료와 양방향 collision group/mask 필터를 연결했고 controller-ground 접촉도 같은 필터를 적용해 controller source contactBegin/contactEnd에 반영한다. 행동 9 `raycast(actor,dirX,dirY,dirZ,distance)`는 상호 허용된 가장 가까운 액터를 조회하고, 행동 10 `overlaps(actorA,actorB)`는 활성·부착 collider/controller box·sphere 두 개의 실제 부피 교집합을 불리언으로 질의한다. 행동 11 `impulse`는 활성 동적 강체 중심에 월드 선형 충격량을 적용하며, 레벨·프리팹 행동/함수에서만 쓴다. 충격 직후 속도를 제한하고, 같은 틱 후속 속도·회전·힘 변경을 반영해 충돌 해석 직전에 남은 하위 틱 예산 안으로 다시 제한한다. 물리 checkpoint ABI 2는 pending 상태를 저장·복원하고 ABI 1 자료는 첫 복원 솔버 전에 동적 본체를 다시 검사한다. 비활성 본체는 재활성화까지 표시를 보존하고, 파괴·폐기 시 정리하며 트랜잭션 롤백 시 복원한다. 행동 14 `update`는 매 물리 고정 틱에서 적분 전에 실행되고 `applyForce`는 월드 힘(N)을 강체 중심에 한 틱 동안 적용한다. 지속 힘에는 once를 끈 update 규칙을 쓴다. 컨트롤러는 현재 입력 방향으로 최대 0.30m 계단을 오르며 정적·키네마틱 지지면을 확인한 경우만 자동 보정한다. Linux 표적 동작 검증을 마쳤고 PR #47 최종 head `72bbc9592681071e15fff2da12c925820d6fe962`는 merge commit `3122670bb0b78354a4e23254e622b13be446a200`으로 병합됐다. 충돌 필터와 월드 상태 읽기 질의 의미는 그대로 유지한다. 컨트롤러 감지는 기존 중심점 기준을 유지하고 범용 overlap 질의와 trigger 이벤트를 혼동하지 않는다. 현재 개발본은 정적·동적·키네마틱 강체를 지원한다. 형식 13 프로젝트의 행동 12 `setVelocity`와 행동 13 `setAngularVelocity`는 각각 PR #36과 #41에서 병합됐다. 세 물리 쓰기 행동은 활성 동적 비조작 강체만 대상으로 하며 선속도는 m/s, 각속도는 도/초, 힘은 N 단위로 제한한다. 포함된 이전 1.12 제품본은 현재 본체의 월드 선형/각속도와 속력을 읽는다. 고속 충돌 하위 틱과 transient behavior contact은 [PR #112](https://github.com/zxcv859500/vibereal/pull/112)에서 최종 head `91183ea0484039f2d4ce5e57b3071057313e2ffb`와 merge commit `222f0304cb984322b18965db36c0b0b66db319ba`로 병합했고, [재리뷰](https://github.com/zxcv859500/vibereal/pull/112#issuecomment-7498373213)에서 추가 finding이 없었다. 프레임 보간은 [PR #114](https://github.com/zxcv859500/vibereal/pull/114)에서 최종 head `213051aa5e90ac8e31e5b27ce8513d196e15102e`와 merge commit `779f4195cad82055054ffdf71250d29338e39190`로 병합했고, [최종 리뷰](https://github.com/zxcv859500/vibereal/pull/114#issuecomment-7499363124)에서 추가 finding이 없었다. quota-free 로컬 Linux에서 30/60/120Hz 표시 행렬의 위치·회전·크기와 변화하는 shear affine 행렬 전체를 확인했고, 30Hz는 위상을 반 간격 이동해 snapshot 사이를 검사했다([근거](verification/phys03-frame-interpolation-linux-20261207/summary.json)). Actions status check가 아니다. 남음: 다른 경사·collider·이동 지지체 회전 조합, 캐릭터 이동 안정성의 나머지 범위, Mac/Windows native build·GUI/GPU/실기기 인수. 한 번의 충격량이나 속도 지정만으로 공 던지기나 안정적인 이동 발판을 완료한 것으로 보지 않는다. 새 솔버를 직접 만드는 것으로 방향을 확정하지 않고, 필요한 기능과 프로파일링 결과로 유지·교체·네이티브 연동을 판단한다.

| ID | 상태·우선 | 구현할 일 | 완료 기준 | 진행 |
| --- | --- | --- | --- | --- |
| PHYS-01 | 확장 · P1 | 트리거·충돌 레이어·필터·접촉 이벤트·광선/형상 질의 | 일반 물체 쌍의 겹침·접촉, 양방향 그룹/마스크 필터와 광선·형상 질의를 행동 시스템에 연결하고 중복·종료 이벤트를 정의한다. 컨트롤러 중심점 감지와 범용 부피 겹침의 차이를 명시한다. Linux 개발본의 volume trigger·양방향 필터·controller-ground source 이벤트·가장 가까운 raycast·행동 10 형상 overlap 질의가 표적 검증됐다. macOS/Windows GUI·GPU/실기기 인수 대기. [겹침](verification/phys01-shape-overlap-linux-20261206/summary.json), [ground 접촉](verification/phys01-controller-ground-contact-linux-20261206/summary.json). | 진행 중 |
| PHYS-02 | 확장 · P1 | 캡슐·복합·정적 메시 충돌체, 키네마틱 강체, 충돌체·감지 영역 편집·미리보기 | 표시 없는 엔티티도 영역의 중심·크기·부모 변환을 볼 수 있고 실제 감지·충돌 결과와 일치한다. 정적·동적·키네마틱 역할과 미지원 메시 조합을 명시한다. | Current main 제품 797/797 및 PHYS-02 4/4 경로가 latest full-run manifest와 일치한다. Docker Linux 29/29·Node 629/629, focused engine 18/18·physics 30/30 통과. Box/sphere/capsule/static mesh/compound affine/shear preview와 Cannon geometry parity를 확인했다. [current-main 근거](verification/phys02-current-source-after-qa02-20261208/summary.json) · [full run](verification/docker-linux-ci-qa02-host-tools-review-fixes-20261208/summary.json). Mac/Windows native build·GUI/GPU/device acceptance pending; shape-drag authoring은 EDIT-02 범위다. |
| PHYS-03 | P1 | 진행 중 | 행동 11 `impulse`와 행동 12 `setVelocity`는 PR #36에서, 행동 13 `setAngularVelocity`는 PR #41에서 병합했다. 행동 14는 매 120Hz 물리 고정 틱 적분 전에 활성 문맥별 update 이벤트를 실행하고, `applyForce`로 활성 동적 비조작 강체 중심에 월드 XYZ 힘(N, 축별 -100~100)을 한 틱 적용한다. 반복 적용에는 once를 끈 update 규칙을 쓴다. 일반 규칙·상태 머신 전이·프리팹 컴파일과 AI schema, Mac/Windows validator·버전 승격, 새 VM 체크포인트를 연결했다. 컨트롤러는 정적·키네마틱 지지면을 딛고 0.30m 이하 계단을 오르며, 이동 발판의 수평 속도로 이동하고 점프 때 수직 속도를 이어받는다. 접촉점 속도는 지지체 회전도 포함한다. 한 키네마틱 본체의 여러 접촉점 속도를 평균해 compound 회전 발판의 이송·점프에 적용한다. [복합 발판 Linux 검사](verification/phys03-compound-support-velocity-linux-20261208/summary.json)에서 physics 31/31·behavior 33/33을 통과했다. [이동 발판 구현·검증](verification/phys03-moving-platform-linux-20261207/summary.json), [계단 구현·검증](verification/phys03-controller-stairs-linux-20261207/summary.json), [힘 적용 구현·검증](verification/phys03-continuous-force-linux-20261207/summary.json). 정적 60° 경사 이동·점프와 61° 비지지 경계, 15° 정적·수직 이동 경사 지지체의 오르막·점프, yaw 회전 발판의 지상 접선 이송·점프 상속, pitch/roll 회전 발판의 점프 수직 속도 상속을 표적 검사했다([경사 한계](verification/phys03-slope-range-linux-20261207/summary.json), [움직이는 경사](verification/phys03-moving-slope-jump-linux-20261207/summary.json), [yaw 이송](verification/phys03-rotating-platform-linux-20261207/summary.json), [yaw 점프](verification/phys03-rotating-platform-jump-linux-20261207/summary.json), [pitch/roll 점프](verification/phys03-pitch-roll-jump-linux-20261207/summary.json)). 고속 충돌 하위 틱과 같은 틱 transient `contactBegin`은 PR #112 최종 head `91183ea0484039f2d4ce5e57b3071057313e2ffb`에서 표적 57/57로 확인했고, 독립 재리뷰 후 merge commit `222f0304cb984322b18965db36c0b0b66db319ba`로 병합됐다([재리뷰](https://github.com/zxcv859500/vibereal/pull/112#issuecomment-7498373213), [Linux 근거](verification/phys03-high-speed-collision-linux-20261207/summary.json)). Actions status check가 아니라 quota-free 로컬 Linux 결과다. 프레임 보간은 [PR #114](https://github.com/zxcv859500/vibereal/pull/114)에서 최종 head `213051aa5e90ac8e31e5b27ce8513d196e15102e`와 merge commit `779f4195cad82055054ffdf71250d29338e39190`로 병합했고, [최종 리뷰](https://github.com/zxcv859500/vibereal/pull/114#issuecomment-7499363124)에서 추가 finding이 없었다. quota-free 로컬 Linux에서 30/60/120Hz 표시 행렬의 위치·회전·크기와 변화하는 shear affine 행렬 전체를 확인했고, 30Hz는 위상을 반 간격 이동해 snapshot 사이를 검사했다([근거](verification/phys03-frame-interpolation-linux-20261207/summary.json)). Actions status check가 아니다. 극단 충격량은 [Linux 검사](verification/phys03-extreme-impulse-linux-20261207/summary.json)에서 질량 0.1·구체 0.05m·축별 입력 100kg·m/s를 표적 검증했다. 무제한 계산은 128 하위 틱을 넘고, capped 선속도로 116/128 하위 틱에서 접촉을 보존하며 0.02m 벽을 관통하지 않았다. 같은 틱 후속 속도·회전·힘 변경 사례와 post-physics 충격량의 checkpoint round-trip, ABI 1 복원, 비활성화 후 재활성화, destroy/discard 정리 및 변경 롤백도 충돌 직전 재제한·접촉 보존을 확인했다. PR #116 최종 head `5789d5bd21ad0830b953008151d1065fe5e875bf`는 [최종 무발견 리뷰](https://github.com/zxcv859500/vibereal/pull/116#issuecomment-7500545395) 후 merge commit `100e377e3c3f4b6b19e9be636c58144e84dc86a1`로 병합됐다. 남음: 다른 경사·collider·이동 지지체 회전 조합, 캐릭터 안정성의 나머지 범위, Mac/Windows native build·GUI/GPU·실기기 인수. |
| PHYS-04 | 신규 · P2 | 관절·제약·래그돌과 물리 디버그 표시 | 경첩·진자·연결 물체를 편집하고 관절 한계·수면 상태·접촉을 확인한다. | 대기 |

차량·천·파괴·유체 등은 ADV-02로 분리한다. 일반 물리 솔버의 결과가 플랫폼 간 비트 단위로 같다고 가정하지 않는다.

## NPC와 길 찾기

제작 보조 AI와 게임 속 NPC의 AI는 다른 시스템이다. 현재 생존 모드의 추적은 범용 길 찾기나 행동 트리가 아니다. CORE-03~04, PHYS-01과 애니메이션 연동이 필요하다.

| ID | 상태·우선 | 구현할 일 | 완료 기준 | 진행 |
| --- | --- | --- | --- | --- |
| NPC-01 | 신규 · P1 | NavMesh 또는 동등한 길 찾기, 장애물 회피·도착 판정 | NPC가 벽을 통과하지 않고 목적지에 도달하며 경로가 없을 때의 동작을 설명한다. | 대기 |
| NPC-02 | 신규 · P1 | 순찰·감지·추적·공격·복귀 행동과 상태 디버깅 | 자연어로 경비병 행동을 만들고 현재 상태·전환 이유를 확인한다. | 대기 |
| NPC-03 | 신규 · P2 | 군중·동적 경로 갱신·행동 재사용 | 문 개폐와 장애물 이동 후 경로를 갱신하고 NPC 수에 따른 성능 기준을 기록한다. | 대기 |

## 게임 시스템과 장르

이 영역은 CORE와 UI·입력·저장의 조합으로 만든다. 1.7의 custom 모드와 열쇠·문 예제는 기반 동작이며, 인벤토리·퀘스트·재사용 게임 시스템까지 제공하는 것은 아니다. 새 장르마다 엔진 안에 독립적인 고정 모드를 계속 추가하는 방식은 피한다.

| ID | 상태·우선 | 구현할 일 | 완료 기준 | 진행 |
| --- | --- | --- | --- | --- |
| GAME-01 | 확장 · P1 | 시작·진행·성공·실패·리스폰·체크포인트 규칙 | 기존 3개 모드를 범용 행동으로 재현하고, 플레이어·관문이 필수가 아닌 게임 시작 조건도 정의한다. | 대기 |
| GAME-02 | 신규 · P1 | 체력·피해·상호작용·아이템·인벤토리의 재사용 구성 | 아이템을 얻고 사용해 문을 열며, 피해·회복·사망·재시작을 UI와 저장에 연결한다. | 대기 |
| GAME-03 | 신규 · P1 | 대화·퀘스트·분기·보상과 데이터 편집 | 여러 레벨에 걸친 퀘스트를 완료하고 앱 종료 후 이어 하며 대화 조건을 검사한다. | 대기 |
| GAME-04 | 신규 · P2 | 조합 가능한 장르 템플릿과 밸런스 데이터 | 퍼즐·탐험·액션 예제가 공통 시스템을 사용하고 제작자가 코드 수정 없이 규칙을 바꾼다. | 대기 |

## 게임 UI와 접근성

현재 네이티브 게임에는 정해진 HUD와 일시 정지·재시작·전체 화면 조작이 있다. 제작자가 자유롭게 만드는 게임 UI는 별도 기능이다. 게임 화면 UI는 GPU 기반 레이아웃 등 네이티브 렌더링 안에서 설계한다.

[게임 UI 계약](GAME-UI-CONTRACT.ko.md)에 따라 화면·이미지 작성 명령, 양쪽 네이티브 목록·계층·디테일·공개 변수 바인딩 폼과 미저장 초안의 분리 작업 미리보기를 연결했다. GPU 미리보기의 공통 그리기 계획·PNG·글꼴 처리와 양쪽 백엔드 연결을 소스에 추가했다. CPU 검사·컴파일과 실제 화면 인수는 구분한다. 캔버스 선택/이동/크기·자동 배치 순서·지역 이력도 초안/저장에 소스로 연결했다. 이후 버튼 작성 폼·AI UI 변경과 이벤트·게임 중 표시의 소스 연결을 진행하고 CPU 검사를 추가했다. 최신 제품 소스는 저장소 최상위의 단일 루트이며, 이전 `build/workspaces/game-ui` 개발 트리는 [PR #16](https://github.com/zxcv859500/vibereal/pull/16)에서 이 루트로 승격했다. 현재 `web/game-ui`는 루트 아래 웹 UI 하위 디렉터리다. 문서·과거 검증 기록에 남은 이전 경로는 당시 개발·실행 위치를 가리킨다. 실제 조작·GPU 표시/복구·제공자 생성·지원 기기·배포 인수는 남아 있다. 형식 13은 장면 12와 구별하며 현재 개발본에서 플레이·HTML·네이티브 내보내기를 거절하도록 연결한다. UI가 생략된 형식 13도 같다. 이 제한과 단위 검사/통합 검증의 경계는 [최신 진행 기록](#게임-ui--데이터와-공통-배치-구현-중미배포)을 따른다. 세부 미구현 연결은 [남은 UI 작업](REMAINING-WORK.ko.md#11-게임-ui와-접근성)에 모았다.

| ID | 상태·우선 | 구현할 일 | 완료 기준 | 진행 |
| --- | --- | --- | --- | --- |
| UI-01 | 신규 · P1 | 텍스트·이미지·버튼·컨테이너, 앵커·레이아웃·화면 편집 | 타이틀·설정·HUD·대화창을 만들고 여러 화면 비율과 해상도에서 표시한다. | 진행 중 |
| UI-02 | 신규 · P1 | 변수 바인딩·버튼 이벤트·포커스·입력 전달 | 체력·아이템 수가 갱신되고 UI 조작 중 게임 입력이 잘못 실행되지 않는다. | 진행 중 |
| UI-03 | 확장 · P1 | 폰트·문자 조합·줄바꿈·언어별 리소스·현지화 | 한국어와 다국어 텍스트를 입력·표시하고 언어 변경 뒤 배치와 저장 데이터가 유지된다. | 대기 |
| UI-04 | 확장 · P2 | 글자 크기·색 구분·자막·화면 읽기·키보드/패드 탐색 | 편집기와 게임별 접근성 지원 범위를 명시하고 주요 흐름을 마우스 없이 수행한다. | 대기 |

## 오디오

현재 제작자용 음악·효과음 에셋과 오디오 시스템이 없다. ASSET-02의 타입·저장 계약과 CORE-03을 선행하고 음원 미리보기·배포는 오디오 구현과 함께 완성한다.

| ID | 상태·우선 | 구현할 일 | 완료 기준 | 진행 |
| --- | --- | --- | --- | --- |
| AUDIO-01 | 신규 · P1 | 음원 가져오기·재생·정지·반복·스트리밍·장치 처리 | 배경음과 효과음을 편집기·배포 게임에서 재생하고 일시 정지·창 전환·장치 변경을 처리한다. | 대기 |
| AUDIO-02 | 신규 · P1 | 공간 음원·거리 감쇠·믹서 버스·볼륨 설정 | 위치에 따라 들리는 소리가 달라지고 음악·효과음 음량을 게임 설정과 저장에 연결한다. | 대기 |
| AUDIO-03 | 신규 · P2 | 이벤트·애니메이션 연동, 크로스페이드·음성·자막 | 발소리·공격·대사·레벨 전환의 소리 시점이 맞고 재시작 때 중복 재생되지 않는다. | 대기 |

## 입력과 카메라

키보드 이동·점프, 편집 카메라와 플레이 추적 카메라는 있다. 1.7에는 고정 E키 상호작용도 추가됐다. 키 재지정·입력 액션·게임패드·장르별 게임 카메라 제작 기능은 아직 없다.

| ID | 상태·우선 | 구현할 일 | 완료 기준 | 진행 |
| --- | --- | --- | --- | --- |
| INPUT-01 | 확장 · P1 | 입력 액션·컨텍스트·재지정·감도·저장 | 같은 “상호작용” 액션을 키보드·마우스·패드에 연결하고 UI·플레이 모드를 구분한다. | 대기 |
| INPUT-02 | 신규 · P1 | 게임패드·연결 해제·진동·장치별 안내 | 두 OS에서 장치 연결·해제 후 입력이 복구되고 알맞은 조작 안내가 나온다. | 대기 |
| INPUT-03 | 확장 · P1 | 1인칭·3인칭·탑다운·고정 카메라, 충돌·전환 | 카메라를 코드 없이 구성하고 벽 가림·레벨 이동·리스폰 때 시점을 복원한다. | 대기 |
| INPUT-04 | 신규 · P3 | 로컬 다중 플레이어 입력·분할 화면, 터치 입력 | 플레이어별 장치를 분리하고 화면별 UI를 배치한다. 터치는 모바일 배포 범위와 함께 검증한다. | 대기 |

## 레벨과 월드

현재 포탈 전환은 기존 플레이 세션을 종료하고 목적지 레벨의 메시·세션을 만드는 방식이다. WORLD-01의 Linux 정책은 방문별 actor registry/generation·적용 변환·행동 상태·camera·수집/남은 카운트다운을 유지하고, 동적 강체의 velocity/contact/sleep은 초기 상태로 돌리는 것이다. 레벨 이탈 시 진행 중 wait/task/tween은 취소하며 적용된 변환은 유지한다. 행동의 start/once 의미는 각 방문 규칙을 따르고 포탈 history capture 자체는 행동을 replay하지 않는다. 활성 월드 save는 전체 진행을 fresh host에서 복원하지만 취소된 작업을 되살리지 않는다. 실제 macOS·Windows native GUI/GPU 및 패키지 종료/재실행 인수는 남아 있다. 여러 레벨이 존재하는 것과 동시에 로드하는 스트리밍 월드는 구분한다.

| ID | 상태·우선 | 구현할 일 | 완료 기준 | 진행 |
| --- | --- | --- | --- | --- |
| WORLD-01 | 확장 · P1 | 레벨 생명주기·전역 상태·엔티티·타이머·대기 이벤트의 보존 정책 | 재방문 때 문·물리 물체·NPC·타이머를 보존할지 초기화할지 정하고 저장·재시작 결과가 일치한다. 재방문의 시작 이벤트와 대기 이벤트의 취소·재개로 보상·행동이 중복되지 않는지 검사한다. | Current main product manifest 797/797 and focused WORLD-01 files 7/7 match the latest full run. Linux visit/history/save boundary verified; Mac/Windows player builds and GUI/GPU, filesystem, and packaged restart acceptance remain on target OS tools/devices. [Current-main source comparison](verification/world01-current-source-after-qa02-20261208/summary.json) · [Latest 29/29 full run](verification/docker-linux-ci-qa02-host-tools-review-fixes-20261208/summary.json) · [PR #56 historical closeout](verification/world01-current-root-linux-20261207/summary.json) | 현재 main Linux full-run 확인 완료 · Mac/Windows 인수 대기 |\n| WORLD-02 | 확장 · P2 | 비동기 전환·미리 읽기·로딩 UI·취소·실패 복구 | 큰 레벨을 이동해도 UI가 응답하고 실패 시 이전 상태나 명시한 복구 화면으로 돌아온다. | 대기 |
| WORLD-03 | 신규 · P2 | 지형·높이맵·브러시·식생·스플라인·절차적 배치 | 지형을 편집하고 모델·길·식생을 배치한 뒤 렌더링·충돌·저장이 일치한다. | 대기 |
| WORLD-04 | 확장 · P2 | 공간 인덱스·부분 로드·원거리 표현과 제작 한도 확대 | 기준 장면·장치·메모리 예산을 먼저 정하고 액터 수·좌표·모델 한도를 단계적으로 늘린다. 한도 초과를 조용히 잘라내지 않는다. | 대기 |

초대형 월드와 좌표 정밀도·원점 이동은 WORLD-04의 후속 검토이며, 숫자 제한 해제만으로 완료하지 않는다.

## 런타임과 프로세스

플레이·무거운 작업의 자식 프로세스 분리와 감시·중단 처리는 이미 구현되어 있다. UI도 별도 프로세스다. **1.8**에는 UI↔호스트의 큐 한도·버전 협상·막힌 쓰기·입력 보존·실패 안내·EOF까지의 정상 종료를 포함했다. 해당 구현과 미확인 실기기는 [RUN-01 진행 기록](#18-통신-보호--run-01-구현배포-결과)을 따른다. 1.7의 선언형 행동에는 틱당 처리 예산이 있고 임의 스크립트·파일·네트워크 실행 API는 제공하지 않는다. 이는 OS 보안 격리가 아니며, 외부 확장·스크립트를 도입할 경우 별도 권한과 실행 제한이 필요하다. 2026-12-04에 Go 호스트 전환 제한·실제 포탈 왕복과 HTML export의 16회/10초 제한, 잘못된 HTML playTime 차단을 확인했다([전환 검사](verification/run03-transition-20261204/summary.json), [잘못된 시간 경계](verification/run03-transition-invalid-time-20261204/summary.json)). 주요 2,048 행동 예산 경로는 Node 106개+52개·Goja 2개·실제 Linux 호스트 파이프에서 표적 검증했으며, 생성 결과와 시작 이벤트의 예산 초과가 세계 변경 없이 거절됨을 포함한다([행동 예산 검사](verification/run03-action-budget-20261204/summary.json)). 아래 항목은 플랫폼 인수와 큰 작업·범용 로직을 수용하기 위한 확장이다.

| ID | 상태·우선 | 구현할 일 | 완료 기준 | 진행 |
| --- | --- | --- | --- | --- |
| RUN-01 | 확장 · P0 | IPC 버전·기능 협상·연결 세대·순서·메시지와 큐 한도·역압·생존 확인·취소 계약 | 구버전 UI/호스트/템플릿, 잘못된 순서·다른 연결의 메시지를 거부한다. 부분 패킷·초과 입력·막힌 쓰기·EOF·무응답에 시간·메모리 한도를 적용하고 이유를 UI에 남긴다. 짧은 E 입력·점프·해제를 보존하고 취소·종료 후 자식과 대기 작업이 남지 않는다. | 구현 후 검증 중 |
| RUN-02 | 확장 · P1 | 작업 큐·우선순위·진행률·메모리 예산·리소스 수명 | 가져오기·메시 생성·AI 요청·내보내기를 중첩해도 편집이 응답하며 취소된 결과는 적용되지 않는다. | 대기 |
| RUN-03 | 신규 · P0 | 행동 실행 예산·순환 제한, 확장 표현식·스크립트 도입 시 권한 모델 | 틱 내부 연쇄뿐 아니라 start→portal에 의한 레벨 간 반복도 횟수·속도로 제한하고 중단·복구한다. 할당·권한·파일/네트워크 제한은 해당 확장 도입 전에 검증한다. 임의 스크립트 도입을 필수로 삼지 않으며 프로세스 분리를 보안 격리로 간주하지 않는다. | 진행 중 |
| RUN-04 | 확장 · P2 | 렌더·시뮬레이션 동기화, 보간, 데이터 전달 최적화 | 지연·프레임 드롭을 측정하고 필요한 경우에만 바이너리 패킷·공유 메모리 등 전달 방식을 도입한다. | 대기 |
| RUN-05 | 신규 · P2 | 행동·에셋의 실행 중 갱신과 런타임 상태 변환 | 갱신 가능한 변경을 플레이에 반영하고, 호환되지 않는 변경은 재시작이 필요한 이유를 표시한다. 실패 시 직전 동작을 복구한다. | 대기 |

## 디버깅과 성능 도구

현재 개발용 자동 테스트·smoke 검사와 오류 안내는 존재한다. 1.7에는 읽기 전용 실행 변수 창도 있다. 컴포넌트·이벤트 흐름·조건 실패 이유, 중단점·단계 실행·성능 측정은 아직 제작자에게 제공하지 않는다. CORE-03~05와 RUN-01에 연결한다.

| ID | 상태·우선 | 구현할 일 | 완료 기준 | 진행 |
| --- | --- | --- | --- | --- |
| DEBUG-01 | 신규 · P1 | 플레이 중 변수·컴포넌트·이벤트·조건, 함수 호출 스택·인자·지역값 검사 | “문이 왜 안 열리는지” 현재 조건과 실행 경로를 UI에서 확인하고 함수 호출별 임시값을 구별한다. | 진행 중 |
| DEBUG-02 | 신규 · P1 | 일시 정지·한 단계 실행·행동 중단점·분기/호출/반환 추적 | 특정 상호작용과 함수 안에서 멈추고 상태를 조사한 뒤 재개한다. 제작 데이터와 플레이 상태를 혼동하지 않는다. | 대기 |
| DEBUG-03 | 신규 · P2 | CPU·GPU·메모리·물리·IPC 프로파일러와 프레임 분석 | 느린 프레임의 비용을 시스템별로 보고 전후 측정 자료를 내보낸다. | 대기 |
| DEBUG-04 | 신규 · P2 | 입력 기록·재생·난수 시드·실패 장면 수집 | 실패를 반복 재현하고 허용 오차를 정해 결과를 비교한다. 완전한 플랫폼 간 결정론은 별도로 판단한다. | 대기 |
| DEBUG-05 | 신규 · P2 | 플레이 중 속성 조정과 제작 데이터로 선택적 반영 | 실행 중 바꾼 값 가운데 보존할 항목을 골라 적용·되돌린다. 물리 결과나 획득 상태가 의도 없이 제작 원본을 덮어쓰지 않는다. | 대기 |

## 빌드와 배포

공식 1.13의 양쪽 편집기에서 macOS Universal·Windows x64·ARM64를 오프라인으로 내보낸다. 해당 배포의 소스용 helper·호스트·내장 플레이어 템플릿은 프로젝트 형식 10·행동 6·카탈로그 6·UI 통신 1·엔진/작업 통신 3으로 동기화했으며 최종 패키지의 바이트·계약과 실행 결과를 검증 기록에 구분한다. 개발 중인 1.14의 형식 11 프리팹 원본은 기존 형식 10 게임 데이터로 펼쳐 내보내는 계약이며, 아직 최종 패키지와 실행 검사를 완료하지 않았다. 새 기능을 추가할 때도 템플릿 재생성·최종 패키지 대조·실제 게임 실행을 함께 진행한다. 실제 각 대상 기기의 실행과 게시자 서명·공증은 별도 검증이다.

| ID | 상태·우선 | 구현할 일 | 완료 기준 | 진행 |
| --- | --- | --- | --- | --- |
| BUILD-01 | 확장 · P1 | 에셋 변환·압축·의존성 포함·대용량 패키지, 빌드 보고서 | 필요한 리소스만 패키징하고 누락·용량·실패 원인을 표시한다. 기존 출력 파일의 원자적 교체를 유지한다. | 대기 |
| BUILD-02 | 확장 · P1 | 게임 이름·아이콘·버전·창·품질·입력·저장 위치, 선택적 설치·제거와 편집기 파일 연결 | 휴대용 실행 파일 경로를 유지하며 설치형 제공 여부와 사용자 데이터 정책을 정한다. 별도 일반 사용자 계정·깨끗한 기기에서 실행·파일 연결·제거를 확인하고 프로젝트·세이브가 의도 없이 삭제되지 않는다. | 진행 중 |
| BUILD-03 | 검증 · P0 | macOS 공증·외부 배포 서명, Windows 게시자 서명 절차 | 실제 게시자 자격과 CI 비밀 관리가 준비되면 깨끗한 기기에서 설치·실행·서명을 검사한다. 현재 로컬 서명과 구분한다. | 대기 |
| BUILD-04 | 신규 · P2 | 게임/편집기 버전 업데이트·패치·이전 버전 복구, 스토어 연동 | 업데이트 중단·실패에도 실행·세이브가 보존되고 배포 채널별 요구를 확인한다. | 대기 |
| BUILD-05 | 확장 · P1 | 분리 개발 소스의 정식 통합, 편집기·런타임·템플릿 버전 일치, 재현 가능한 패키징과 의존성 목록, 제작자용 명령행 일괄 내보내기 | 릴리스마다 소스·내장 실행 파일·예제·체크섬을 대조하고 포함 라이브러리 및 라이선스를 확인한다. 문서화된 프로젝트·대상·출력 옵션으로 GUI 없이 같은 게임을 내보내고 종료 코드·진단·기존 출력 보존을 검사한다. 2026-12-06 Linux current-source 표적에서 GUI 없는 CLI 10개가 normal/race 및 vet를 통과했다. 전체 대상 패키지 검사는 내장 Mac ZIP에 현재 필수 `Contents/Resources/engine.json`이 없어 실패했다. [결과·해시·정확한 제한](verification/build05-linux-cli-20261206/summary.json). 현재 Mac 템플릿 갱신은 Xcode/xcrun이 필요하고 Windows GUI 앱의 실제 셸·지원 기기 인수도 남아 있다. | 진행 중 |

## 실기기 검증과 품질

자동 테스트와 Mac 실행 검증은 수행되어 있다. Windows Wine 결과는 실기기 검증을 대신하지 않는다. 최신 상세 결과는 [배포 검증 기록](VERIFICATION.ko.md)을 기준으로 갱신한다.

| ID | 상태·우선 | 구현할 일 | 완료 기준 | 진행 |
| --- | --- | --- | --- | --- |
| QA-01 | 검증 · P0 | Windows x64·ARM64, Intel Mac 실기기와 최소 OS·GPU/API 지원 범위 확인 | 편집·IME·에셋·물리·레벨 이동·설정·배포 게임을 지원 장치에서 실행한다. 실제 Windows D3D11의 그리기·표시·실패 안내를 검사하고 Wine 실패와 별도로 원인을 기록한다. | 대기 |
| QA-02 | 확장 · P1 | quota-free Linux 회귀, 결과 수집과 제작자 headless 검증 진입 경로 | canonical root commit `f9f1a351f0aa0f27073dc34c96b384e66faab271`의 제품 파일 797개(트리 SHA-256 `e1e9db1a2fc1739aa49ef8ffb6702cc77fb6f5b1a3dbb58d1ac1d9b7c923f3b7`)를 rootless Docker/VFS scratch host-tools 모드에서 29/29 명령, 1,876.227초에 통과했다. Go normal/gameplayer/race/vet은 135.681/136.389/1,431.036/0.316초, Node 629/629, Python 전체 통과다. 네 Mac/Windows artifact 결합 테스트는 명시 제외했다. 컨테이너 크기는 0 byte이며 도구는 읽기 전용 Linux host 경로에서 제공한다. 초기 C++ alias·테스트 root fallback 실패를 수정한 뒤 전체를 다시 통과했다. 소요 시간의 76.3%는 race, 그중 `internal/studio` 1,257.230초이며 최장 host/actor 왕복은 147.450초다. [최종 전체 실행·로그·시간 분석](verification/docker-linux-ci-qa02-host-tools-final-20261208/summary.json) · [초기 실패와 수정 근거](verification/docker-linux-ci-qa02-host-tools-20261208/summary.json). GitHub Actions·Mac 파일/SDK를 사용하지 않았고 로컬 결과를 status check로 게시하지 않았다. 기존 PR #13·#52는 병합됐다. | 저공간 Docker runner 및 Linux 회귀 구현·검증 완료 · follow-up PR/독립 리뷰·병합 진행 예정; persistent GitHub status publisher/event wakeup 및 Mac·Windows same-tree artifact/GUI/GPU/device acceptance는 외부 조건 대기 |
| QA-03 | 확장 · P1 | 장시간·큰 프로젝트·저장 실패·손상 에셋·프로세스/GPU 장애 검사 | 저장소/호스트/IPC 실패 주입 17개, format 17 near-limit 왕복, 손상 OBJ 거부, desktop-child 종료·취소와 parser triangulation 예외 후 재시도, current autosave 복구의 원자적 교체·ACK·재열기, generation 5분·3,000회 soak를 Linux normal/race로 통과했다. Node mock 19/19에서 플레이 입력 해제·상태 메시지, Chromium/SwiftShader `WEBGL_lose_context`에서 실제 context 복구·edit 상태 초기화, portable native RecoveryGate 243 checks/22 scenarios를 확인했다. [실패 주입](verification/qa03-linux-fault-injection-20261205/summary.json), [대형 프로젝트](verification/qa03-large-project-linux-20261206/summary.json), [손상 OBJ](verification/qa03-corrupt-obj-linux-20261206/summary.json), [desktop-child import](verification/qa03-corrupt-obj-desktop-linux-20261206/summary.json), [child 종료·취소](verification/qa03-obj-child-crash-linux-20261207/summary.json), [손상 autosave 복구](verification/qa03-corrupt-autosave-recovery-linux-20261207/summary.json), [parser 예외](verification/qa03-obj-parser-fault-linux-20261207/summary.json), [지속성 soak](verification/qa03-project-generation-soak-linux-20261207/summary.json), [WebGL 합성 이벤트](verification/qa03-webgl-context-recovery-linux-20261208/summary.json). current-main source 재검증 PR #140은 무발견 재리뷰 뒤 merge commit `8790cbf39db8f4a6e43ab238a158e294135df8a1`로 병합됐다([리뷰 #7507554777](https://github.com/zxcv859500/vibereal/pull/140#issuecomment-7507554777), [병합 근거](verification/qa03-project-generation-soak-merge-closeout-20261208/summary.json)). quota-free runner now compiles/runs the portable RecoveryGate test in two commands; the current full 31-command suite was not rerun after that plan change. 남음: 물리 디스크·전원 손실, GPU/device-loss, native GUI·앱 재시작과 Mac/Windows filesystem·실기기 인수. | 진행 중 |
| QA-04 | 신규 · P1 | 기준 프로젝트와 성능 예산, 사용자 작업 성공률 측정 | 지정한 하드웨어·장면에서 시간·메모리·완주·오류를 기록한다. 비교 측정 없이 다른 엔진보다 빠르다고 주장하지 않는다. | 대기 |

## 팀 협업과 버전 관리

현재는 프로젝트 파일 전달이 가능하며, 팀 단위 변경 병합과 동시 편집은 없다. PROJECT-01~03이 선행한다.

| ID | 상태·우선 | 구현할 일 | 완료 기준 | 진행 |
| --- | --- | --- | --- | --- |
| TEAM-01 | 신규 · P2 | 레벨·에셋 단위 변경 비교와 Git 등 버전 관리 연결 | 서로 다른 레벨 수정은 병합하고 같은 객체 충돌은 의미 있는 차이로 보여 준다. | 대기 |
| TEAM-02 | 신규 · P2 | 공유 에셋 잠금·소유·변경 통지·작업 기록 | 같은 에셋의 동시 수정에서 마지막 저장이 조용히 덮어쓰지 않으며 제작자별 변경을 추적한다. | 대기 |
| TEAM-03 | 신규 · P3 | 실시간 공동 편집·권한·접속 복구 | 연결이 끊겼다가 복구되어도 변경 순서·ID·권한과 프로젝트 상태가 일치한다. | 대기 |

## 멀티플레이와 온라인 기능

현재 게임은 싱글플레이다. 편집기와 엔진의 로컬 IPC는 게임 네트워킹이 아니다. CORE의 상태 모델·직렬화, 디버깅·성능 측정과 함께 설계해야 한다.

| ID | 상태·우선 | 구현할 일 | 완료 기준 | 진행 |
| --- | --- | --- | --- | --- |
| NET-01 | 신규 · P2 | 서버 권한·소유·복제·원격 이벤트·네트워크 식별자 | 두 플레이어가 같은 아이템을 동시에 획득할 때 결과가 하나로 결정되고 레벨 이동이 동기화된다. | 대기 |
| NET-02 | 신규 · P2 | 접속·로비·방 생성·재접속·전용 서버·릴레이 선택 | NAT와 끊김을 포함한 테스트에서 접속 상태를 안내하고 상태를 복구한다. 서비스 의존성과 비용을 명시한다. | 대기 |
| NET-03 | 신규 · P2 | 지연·손실 시뮬레이션, 예측·보정·보간, 서버 검증 | 합의한 네트워크 조건에서 이동·상호작용·승패를 검사하고 잘못된 클라이언트 입력을 거부한다. | 대기 |
| NET-04 | 신규 · P3 | 계정·클라우드 저장·업적·랭킹·운영 진단 | 사용자 데이터 수명과 외부 서비스 장애를 처리하며 온라인 기능을 쓰지 않는 게임은 로컬로 실행한다. | 대기 |

## 확장 SDK와 제작 생태계

현재 제작자가 설치하는 플러그인·게임 스크립트 SDK는 없다. CORE-05, RUN-03과 버전 관리가 선행한다.

| ID | 상태·우선 | 구현할 일 | 완료 기준 | 진행 |
| --- | --- | --- | --- | --- |
| EXT-01 | 신규 · P2 | 사용자 컴포넌트·가져오기 도구·편집 도구 확장 API | 확장 하나를 두 OS에서 설치·비활성화·제거하고 프로젝트 호환성과 권한을 검사한다. | 대기 |
| EXT-02 | 신규 · P2 | 패키지 의존성·버전 고정·배포 호환성·서명 또는 신뢰 정보 | 누락·충돌·업데이트를 진단하고 같은 잠금 정보로 제작·배포 환경을 재구성한다. | 대기 |
| EXT-03 | 신규 · P2 | 외부 에이전트·DCC 도구 연결용 문서화된 API 또는 MCP | 허용한 프로젝트 작업을 수행하고 버전·취소·권한·변경 이력을 유지한다. 네이티브 UI를 웹 UI로 대체하지 않는다. | 대기 |

## 설명서와 제품 경험

현재 사용 설명서·설계·IPC·리뷰·검증 기록과 형식 5 행동·6 수식·7 함수·8 프로젝트 공용 함수·9 속성 조회·10 시간 동작 계약이 있다. 열쇠와 문, 수식 실험실, 함수 작업장, 공용 함수 작업실, 속성 실험실, 시간 동작 실험실 편집 자료를 제공하며 1.13의 사용자 설명서와 번들 도움말을 실제 진입점·기본값·제약 및 배포본과 맞췄다. 관문·수식·함수·공용 함수·속성·시간 동작의 여섯 예제, 18개 네이티브 게임도 같은 1.13 플레이어로 갱신했다. 처음부터 완성 게임까지 이어지는 안내·검색·후속 기술 문서는 계속 확장한다.

| ID | 상태·우선 | 구현할 일 | 완료 기준 | 진행 |
| --- | --- | --- | --- | --- |
| DOC-01 | 확장 · P1 | 처음 게임 완성까지의 안내·검색 가능한 도움말·예제 | 새 사용자가 열쇠·문·퀘스트 게임을 만들고 저장·배포하며 설명서대로 재현한다. | 대기 |
| DOC-02 | 확장 · P1 | 현재 지원 범위·기본값·제약·오류의 일관된 안내 | 미지원 요청을 성공으로 표현하지 않고, 필요한 설정과 복구 방법을 해당 화면에서 찾는다. | 대기 |
| DOC-03 | 신규 · P1 | 행동·컴포넌트·AI 도구 계약의 기술 문서와 작성 예제 | 문서의 속성·이벤트·저장 예제를 실제 자동 검사와 연결한다. | 진행 중 |
| DOC-04 | 확장 · P2 | 버전별 변경·마이그레이션·배포 체크리스트·에셋 권리 안내 | 사용자가 업데이트 영향과 지원 환경을 확인하고 이전 프로젝트를 보존해 이동한다. | 대기 |

## 장기 확장 후보

아래는 Unreal·Unity의 넓은 제작 범위와 비교할 때 남는 영역이다. 작은 3D 게임의 완성 경로가 갖춰진 뒤 수요와 비용으로 범위를 정한다.

| ID | 상태·우선 | 구현할 일 | 완료 기준 | 진행 |
| --- | --- | --- | --- | --- |
| ADV-01 | 신규 · P3 | Direct3D 12·Vulkan, 고급 GI·레이트레이싱·가상화 지오메트리·고급 VFX | 대상 장치·필요 장면·품질·성능 예산을 먼저 정하고 기능별 대체 경로와 검증 자료를 제공한다. | 대기 |
| ADV-02 | 신규 · P3 | 차량·천·파괴·소프트바디·유체와 고급 물리 | 솔버별 기능·라이선스·비용을 검토하고 제작 UI·저장·배포까지 포함한 예제를 완주한다. | 대기 |
| ADV-03 | 신규 · P3 | 2D 스프라이트·타일맵·2D 애니메이션·2D 물리 | 독립적인 2D 제작 예제를 자연어로 만들고 UI·입력·배포를 공통 기반과 연결한다. | 대기 |
| ADV-04 | 신규 · P3 | Linux·모바일·콘솔·XR 등 추가 플랫폼 | 플랫폼별 SDK·자격·스토어·장치 조건을 확인한 뒤 대상별 지원을 선언한다. Mac·Windows 완료 여부와 분리한다. | 대기 |

## 권장 개발 순서와 선행 관계

| 단계 | 주요 작업 | 단계 종료 시 제작자가 할 수 있는 일 |
| --- | --- | --- |
| 기반과 배포 검증 | CORE-01~05, PROJECT-02, RUN-01·03, QA-01, BUILD-03 | 기존 게임을 보존하면서 임의 변수·조건·행동을 표현한다. 현재 배포 대상의 실행과 외부 배포 조건을 확인한다. |
| 첫 범용 게임 완성 | CORE-06, AI-01~06, 기본 에셋·렌더링, EDIT-01~03·05, UI·오디오·입력, GAME-01~03, PROJECT-03~04, DEBUG-01~02 | 자연어로 열쇠·문·퀘스트를 만들고 제목 화면부터 이어 하기·엔딩까지 있는 게임을 배포한다. |
| 캐릭터와 반복 제작 | ANIM-01~02, NPC-01~02, 물리 확장, 프로젝트·에셋 관리, 품질 설정·프로파일링 | 애니메이션 캐릭터와 NPC를 사용하는 작은 액션·탐험 게임을 만들고 병목을 조사한다. |
| 규모와 협업 | WORLD-02~04, RENDER-05, TEAM-01~02, EXT, 선택한 NET 작업 | 여러 제작자가 더 큰 프로젝트를 작업하고 필요한 확장을 배포한다. |
| 추가 장르와 플랫폼 | ADV와 나머지 P3 | 선택한 장르·장치의 별도 인수 시나리오를 만족한다. |

P0 작업 중 실기기 검증·서명 절차는 엔진 기반 설계와 병렬로 진행할 수 있다. P1 안의 애니메이션·NPC 기능은 목표 게임에 필요할 때 앞당긴다. 모든 P2 기능을 끝내야 작은 싱글플레이 게임을 출시할 수 있는 것은 아니다.

주요 의존 관계는 다음과 같다.

- 컴포넌트·이벤트·상태 → AI의 범용 로직 제작 → 실제 플레이 검사 → 자동 수정.
- 안정적인 ID·마이그레이션 → 프로젝트 분리·프리팹·변경 이력 → 팀 협업과 패키지 관리.
- 에셋 유형·가져오기 → 재질·텍스처·스키닝 → 애니메이션·NPC·연출.
- 전역 상태·레벨 생명주기 → 세이브게임 → 업데이트 후 이어 하기.
- 측정·리소스 관리 → 제작 한도 확대 → 월드 스트리밍·군중·멀티플레이.

## 통합 인수 시나리오

아래 시나리오는 향후 완료 판정용이며 현재 모두 실행할 수 있다는 뜻이 아니다.

| 시나리오 | 주요 연결 작업 | 통과 조건 |
| --- | --- | --- |
| 열쇠와 문 | CORE, AI, GAME, PHYS-01 | 자연어로 제작한다. 열쇠가 없으면 닫히고, 획득 후 열리며, 되돌리기·저장·배포 후에도 규칙이 같다. |
| 계산과 이벤트 전달 | CORE-03~04, RUN-03, PROJECT-02 | 체력과 한도를 비교하고 change의 이전/새 값 차이를 계산해 타입 있는 신호로 전달한다. 발신 뒤 변수가 바뀌어도 수신 값은 발생 시점 값이며 폼 재열기·취소·무효 참조·저장·재방문·재시작에서 타입과 수명을 지킨다. |
| 재사용 함수와 동적 행동 | CORE-03~04, EDIT-03, DEBUG-01~02, RUN-03 | 두 문에 같은 함수를 쓰고 계산한 회전·충돌·안내를 적용한다. 인자 순서·이름 변경, 호출별 지역값·반환, 잘못된 타입·재귀 예산·실패 행동의 부분 적용 방지를 확인한다. 편집기와 내보낸 게임에서 같은 결과를 내고, 공용 라이브러리는 같은 ID의 범위 분리·레벨 사이 참조·중앙 수정 전파·다른 레벨 오류 시 원자 거부·새 revision 성공 확인을 검사한다. 후속 프리팹 행동 공유는 구성/변형과 함께 검증한다. |
| 여러 레벨에서 문 프리팹 재사용 | EDIT-03, CORE-03, PROJECT-02, EDIT-05, BUILD-05 | 자식 감지 영역과 행동이 있는 문을 저장해 두 레벨에 배치한다. 원본 변경은 함께 반영하고 개별 색·외부 열쇠 연결·규칙 순서는 보존한다. 선택 복원·원본 적용·연결 해제·사용 중 원본 삭제, 잘못된 연결의 전체 거부와 초안 보존, 구형 행동의 명시적 변환을 검사한다. 저장·재열기·되돌리기·양 OS 편집기와 내보낸 게임에서 같은 규칙을 실행한다. |
| 현재 상태 조회와 상대 동작 | CORE-03, CORE-06, PHYS-03 | 움직이는 대상의 위치·회전·속도를 읽어 추적·상대 이동에 연결한다. 로컬/월드 좌표·읽기 시점이 정의와 같고 삭제된 대상·레벨 이동·물리 갱신 중 조회를 처리한다. 편집기와 배포 게임의 결과를 비교한다. |
| 시간에 따른 동작과 취소 | CORE-03, WORLD-01, RUN-03, PROJECT-04 | 문이 1초 동안 열리고 3초 뒤 닫힌다. 대기 중 재상호작용·일시 정지·레벨 이동·재시작·이어 하기를 수행해 정의한 취소/재개 정책과 같고 이전 작업이 중복 실행되지 않는다. |
| 인벤토리 자료 조작 | CORE-04, GAME-02, PROJECT-04, RUN-03 | 아이템 목록을 검색·추가·제거·정렬하고 순회한다. 빈 목록·잘못된 인덱스·순회 중 변경·요소/반복 한도를 처리하며 저장·재열기·배포 게임에서 결과가 같다. |
| 여러 레벨의 퀘스트 | GAME-03, PROJECT-04, WORLD-01, UI | 마을→유적→마을 왕복, 보상, 앱 종료·이어 하기, 업데이트 후 상태 복원이 모두 동작한다. |
| 캐릭터와 경비병 | ASSET, ANIM, NPC, PHYS, INPUT | 캐릭터를 가져와 걷기·공격을 재생하고 NPC가 장애물을 피해 순찰·추적한다. |
| 실행 중 생성과 정리 | CORE-06, CORE-03~05, EDIT-03, RUN-02 | 적·탄환·드롭 아이템을 만들고 제거한다. 레벨 전환·재시작 뒤 유령 이벤트·충돌체가 없고, 삭제되거나 다른 실행에 속한 참조는 안전하게 무효로 판정하며 세이브 정책을 따른다. |
| 완성된 게임의 시작과 끝 | UI, AUDIO, GAME, BUILD | 타이틀→새 게임/이어 하기→설정→플레이→엔딩을 Mac·Windows 배포물에서 조작한다. |
| 실패한 AI 작업 복구 | AI-02~05, RUN, PROJECT-03 | 작업 도중 편집·취소·엔진 정지·모델 오류를 주입해도 원본을 보존하고 실패 작업을 재현한다. |
| 지연·불일치·단절된 통신 | RUN-01~02, INPUT-01, QA-03 | 구버전 조합·부분/초과 메시지·읽기/쓰기 정지·짧은 키 입력을 주입한다. UI 응답·메모리 한도·원인 안내·입력 보존·원본 불변과 자식 회수를 실제 네이티브 경로에서 확인한다. |
| 레벨 사이의 행동 순환 | CORE-03, RUN-03, WORLD-02 | A와 B의 시작 행동이 서로 이동을 요청하는 프로젝트에서 반복을 탐지·제한하고, 제작 데이터를 보존한 채 중단·수정·다시 플레이한다. |
| 큰 프로젝트와 협업 | PROJECT-01, ASSET-04, WORLD-04, TEAM | 기준 장면에서 응답성과 예산을 측정하고 서로 다른 레벨 변경을 병합하며 참조가 유지된다. |
| 자동 빌드와 게임 검사 | BUILD-05, QA-02, AI-04 | 같은 프로젝트를 GUI와 명령행에서 내보내 게임 데이터·계약을 대조한다. 화면 없는 입력 시나리오 검사가 실패를 종료 코드와 보고서로 전달한다. GPU 표시와 네이티브 조작은 별도 실제 창 검사로 확인한다. |

각 기능을 완료 처리할 때 다음을 기록한다.

1. 사용자가 기능을 여는 위치, 기본값, 자연어 요청 예제와 지원 플랫폼.
2. 데이터 흐름, 저장 형식·이전 버전 호환성, 실패·취소·되돌리기.
3. 편집기와 내보낸 게임에서 수행한 인수 시나리오와 자동 검사 결과.
4. 코드 리뷰·기획 리뷰의 발견 사항, 수정 후 같은 절차의 재검증.
5. 실제로 확인한 장치·OS·GPU API와 아직 확인하지 못한 환경.
6. 배포물 변경 시 소스·내장 템플릿·실행 파일·예제의 일치 여부와 설명서 갱신.

## 구현 진행 기록

### 세이브게임 · 프로젝트 식별자와 슬롯 저장소 구현 중·미배포

**2026년 12월 4일 · 편집기 슬롯 저장·복원 및 네이티브 창 연결:** `build/workspaces/game-ui`의 editor controller에 CAS checkpoint 저장, revision-bound 읽기, 새 실행 세션 restore start를 연결하고 지원 원본의 fresh test-play→저장→다시 불러오기 왕복을 확인했다. 편집기 슬롯 창의 Mac/Windows 소스와 메뉴·packet 경로도 연결했다. 공유 모델 27개와 native QA plan 20개, source wiring 검사가 통과했으며 실제 macOS/Windows compile·GUI 인수는 이 환경에서 실행하지 않았다. [구현·검증 범위](verification/savegame-native-slot-ui-20261204/summary.json), [controller 왕복](verification/savegame-controller-20261204/summary.json). 실제 앱 프로세스를 종료·재실행한 파일 왕복, 복원 중 live renderer/UI 자원의 원자 교체, 배포 플레이어의 player-scope 저장소·메뉴·슬롯 창·복원 ACK 소스는 2026-12-05에 연결했다. 실제 템플릿 지원 및 Mac/Windows 빌드·GUI/GPU 인수는 남아 있다. 파일15/UI13 플레이·내보내기 제한은 유지한다.

**2026년 12월 2일 · PROJECT-04 후속 연결:** 이전 단계의659개 소스·14개 검증 근거·보호40개를 [새 기준](../build/qa-savegame-storage-20261202-v1/baseline.json)으로 대조한 뒤 진행한다. 영구 ID·데이터 버전·세이브 사용 여부를 저장용 파일15의 identity에 보관하고, 내부 프로젝트3~13과 선택적 출시 설정을 분리했다. 이전1~14 읽기, 복제·AI 수정의 identity 유지, 처음 활성화/명시적 별도 게임 분기·비활성화·저장/재열기·Undo/Redo를 호스트 명령에 연결했다. 네이티브 설정 폼은 아직 연결하지 않았다.

[선택 입력260개의 일반/race 검사](../build/qa-savegame-storage-20261202-v1/identity-project/run-v2/report.json)는 각각295개(ID/설정113·프로젝트/호스트182)와 두 패키지 vet를 통과했다. 실제 desktop pipe의 활성화·저장 파일 재읽기·오래된 요청/잘못된 패킷 거절·Save As·비활성화/Undo·재열기를 포함한다. [첫 검사](../build/qa-savegame-storage-20261202-v1/identity-project/run-v1/report.json)는 ID113·studio181 통과 후 테스트가 의도적으로 만든 저장 경로의 디렉터리를 원상 복구하기 전에 파일 비교를 호출해 실패했다. 제품 코드는 바꾸지 않고 해당 테스트 한 파일의 복구/검사 순서를 고쳐 같은 범위를 다시 확인했다. 첫 실패는 보존한다.

**현재 파일15는 제작 문서 전용이다.** 내부 버전만 검사해서 실행시키거나 identity를 버려 게임을 내보내지 않는다. 직접 플레이·HTML/native export·CLI 출력 폴더 생성 전·배포 플레이어의 scratch/helper 준비 전 경계에서 명시 거절한다. 비활성 identity도 동일하며 상태의 플레이/내보내기 지원 표시와 메시지를 맞췄다. 기존 UI13 제한도 유지한다. [독립 초기 조사](../build/qa-savegame-storage-20261202-v1/review/integration-discovery-v1/report.json)에서 발견한 플레이어file15 거절 누락과 최상위 capability 덮어쓰기를 수정했다. Editor checkpoint save/load와 네이티브 슬롯 UI, GamePlayer의 player-scope backend·새 게임/슬롯 메뉴·첫 복원 ACK source는 연결했다. 실제 배포 템플릿의 save capability·metadata 협상, 무코드 migration table(변수 rename/default/enum·삭제 레벨 대체·진행 중 행동 정책)과 실패 시 원본 슬롯 보존, packaged app 종료·재실행, live world/UI 자원 교체, Mac/Windows 빌드·GUI/GPU 인수를 마치기 전까지 이 경계를 해제하지 않는다.

영속 슬롯 저장소의 별도 사용자 데이터 root, 편집기/플레이어 분리, 프로세스 간 잠금, 내용 해시 세대와 원자적 index 교체, 현재/이전 revision, 복구·삭제를 구현했다. Editor/player controller는 Linux에서 슬롯 저장·복원·복구·삭제와 별도 Go test process의 fresh-host 재개를 검사했다. 이는 packaged 앱 프로세스를 종료·재실행한 GUI 인수나 지원 OS의 실제 파일시스템 transaction 검증이 아니다. live world/UI 자원의 atomic replacement, 배포 템플릿의 save capability와 migration, packaged GamePlayer의 실제 실행, macOS/Windows build·GUI/GPU 인수는 남아 있다. 소스·검증과 남은 범위는 [계약](SAVEGAME-CONTRACT.ko.md), [남은 연결](REMAINING-WORK.ko.md#세이브게임의-남은-연결), [editor/player process restart](verification/savegame-player-process-restart-linux-20261205/summary.json), [player slot recovery/delete](verification/savegame-player-slot-recovery-linux-20261205/summary.json)에 기록한다. 전체103개 인수 기준·우선순위 및82대기/18진행/3구현 후 검증 상태는 유지한다. 공식 배포·포함 실행 파일·이전 QA는 교체하지 않는다.

**2026년 12월 4일 · 편집기 슬롯 조회·관리 IPC:** 요청형 `savegameSlots` desktop pipe 경로가 기본 editor store의 수동3/자동1 슬롯 상태·index revision·current/previous container revision·metadata 요약을 반환한다. `savegameSlotRecover`와 `savegameSlotDelete`는 표시된 revision에 묶여 복구/삭제 index commit을 수행하고 commit receipt·durability·warning을 응답한다. 실제 desktop 경로에서 복구·삭제·stale revision 거절을 검사했다. [당시 대상 검사와 vet](verification/savegame-world-ipc-20261204/summary.json). 이후 checkpoint controller와 Mac/Windows native slot UI를 연결했다(최신 상태는 위 12월 4일 F4/F5 기록). 앱 종료 후 재개와 파일15/UI13 실행 제한은 유지한다.

### 세이브게임 · 영구 ID와 슬롯 컨테이너 구현 중·미배포

**2026년 12월 3일 · 컴파일 출처 대응 v1 기반:** 일반 레벨·정적 프리팹 배치·동적 프로그램/노드·공용 함수·UI 행동의 실제 출력 주소를 작성 출처에 연결했다. override/삭제 후 본문과 분기 배열 구조를 기록하고 원본 지문·레벨·실제 catalog 및 대응 내용을 함께 대조한다. private envelope2/3만 새 준비 API가 지원하며 기존 컴파일·실행·wire는 유지한다. 독립 리뷰에서 발견한 반환 메시 배열 공유를 재현·수정했고 [관련 일반/race/gameplayer293개씩·vet·16개 이전 출력 기준](verification/savegame-origin-20261203/summary.json)를 확인했다. 후속 같은 소스 Mac/Windows CPU 및 Linux 전체 회귀도 통과했으며 [원로그·패키지 대응](verification/savegame-origin-20261203/final-run.json)에 검증 범위를 기록했다. 호스트/슬롯 호출, UI 실행 문맥의 원본 ID 전달, 동적 세대와 호출/작업 상태, 전체 checkpoint·배포 전달·새 VM 복원은 아직 남는다.

**2026년 12월 2일 · 콘텐츠 지문 v1 기반:** 검증된 제작 프로젝트의 콘텐츠/원본 스키마 지문을 구하는 순수 함수를 구현했다. 프로젝트 표시·편집 선택·release/identity는 제외하고 시작 레벨·중첩 이름·작성 자료와 배열 순서를 보존한다. 키·문자열 escape만 일관되게 표현하며 RawMessage 숫자 토큰과 signed zero는 보수적으로 구분한다. 32MiB·Unicode·문법/깊이·중복 키·기존 전체 validator를 적용하고 입력을 변경하지 않는다. [일반/race/gameplayer 각각89개·vet·독립 코드/기획 리뷰](verification/savegame-content-20261202/summary.json)를 통과했다. [계약](SAVEGAME-CONTRACT.ko.md)에 제외/정규화/스키마 정책을 기록했으며 아직 호스트·슬롯·엔진 복원에는 연결하지 않았다. 다음은 작성 ID/컴파일 출처 매핑과 전체 체크포인트의 일관된 복사·검증·교체다. 파일15/UI13 제한과 PROJECT-04 진행 중 상태를 유지한다.

**2026년 12월 2일 · PROJECT-04 첫 기반:** [세이브게임 계약](SAVEGAME-CONTRACT.ko.md)에 따라 이름·위치·출시 버전과 독립된 게임 ID와 플랫폼 공통 슬롯 컨테이너를 구현한다. 이전 출시 설정 단계의654개 소스·92개 검증 근거·보호40개를 [현재 기준](../build/qa-savegame-20261202-v1/baseline.json)으로 다시 대조했다. 현재 방문 기록은 포탈 때만 보관되고 작업·타이머·물리 상태가 빠져 있으므로 이를 파일에 쓰는 것으로 전체 이어하기를 완료하지 않는다.

영구 UUIDv4의 생성·strict JSON/Text·실패 시 이전 값 보존은 [일반72·race72·vet](../build/qa-savegame-20261202-v1/identity/run-v1/report.json)를 통과했다. 플레이의 새 게임/재시작은 ID를 바꾸지 않는다는 [주석 보완](../build/qa-savegame-20261202-v1/identity/author-review-v2/report.json)과 [독립 재대조](../build/qa-savegame-20261202-v1/review/gameidentity-after-v1/comment-v2.json)를 마쳤다. 컨테이너의 크기·필수 메타데이터·checksum·원본 보존도 구현해 [대상 일반188·race188·vet](../build/qa-savegame-20261202-v1/codec/run-v1/report.json)를 통과했다. 각188개는 ID72·컨테이너116개이며 [독립 코드 리뷰](../build/qa-savegame-20261202-v1/review/codec-after-v1/report.json)는 소스6개와 원로그6개를 대조해 추가 결함이 없음을 기록했다. 실제 제품의 통합 회귀나 슬롯 복원 인수는 아니다. 아직 프로젝트 파일15·ID 활성화·슬롯 파일 I/O·엔진 체크포인트·플레이 메뉴에는 연결하지 않았다.

활성 레벨의 중간 wait/task/tween은 보존하도록 설계한다. 기존 포탈 이탈 때 취소된 작업은 되살리지 않는다. 전체 registry·물리·scheduler와 새 실행 참조 재매핑, 검증된 후보의 원자적 교체, 업데이트 변환·슬롯 관리·실제 앱 종료 후 복원이 남아 있다. 제작자가 사용할 세이브 기능이나 새 배포물을 완성한 것으로 표시하지 않으며 UI13 실행 제한·공식 배포·개발 원본의 포함 파일은 유지한다. PROJECT-04만 대기→진행 중으로 바꿔82대기/18진행/3구현 후 검증으로 추적하고 기존103개 완료 기준은 유지한다.

### 게임 UI · 데이터와 공통 배치 구현 중·미배포

**2026년 12월 2일 · 출시 설정 소스·패키지·CPU 마감:** [최종 CPU 회귀](../build/qa-game-release-settings-20261201-v1/regression-combined-v1/report.json)는 전체 gameplayer1715개·같은 소스의 분할 race1725개·vet를 통과했다. gameplayer의 제외7개는 플레이어 빌드의 편집기 템플릿5개와 실제 자격 증명/Ollama2개이며, race는 실제 자격 증명/Ollama2개만 제외했다. 최초 전체 race는767개가 통과한 뒤 studio 테스트 실행 파일의 UUID를 쓰다가 디스크 부족으로 링크에 실패했다. 그 실패와 원로그를 보존하고 재생성 가능한 캐시를 정리한 뒤, 같은 입력·옵션으로 미실행 studio958개와 전체 vet를 확인했다. 두 실행의 패키지 집합·중복 없는 검사 수·원로그·입력 핀을 대조한 분할 완료이며 최초 실행을 성공으로 바꾸지 않는다. Node376개는 실행 코드·검사·자료68개와 기존 원로그가 같아 재사용했다. 앞선1.17 QA의 UI 첫 mesh 대기 실패 원인은 여전히 미확정이다. [독립 통합 대조](../build/qa-game-release-settings-20261201-v1/review/package-actual-after-v3/report.json)는 소스654개·명시 빌드 입력619개·생성 입력16개·산출물46개와 실제 CPU5단계의 일치를 확인했다. 문서와 소스의 코드/기획 리뷰를 마쳤으며 실제 폼·아이콘/GPU·Windows/Intel Mac·제공자·서명/공증은 남아 있다. 공식1.13과 개발 원본 포함 파일은 보존하고, UI13 플레이/내보내기 제한 및83대기/17진행/3검증의103개 작업 상태를 유지한다.

**2026년 12월 2일 · 출시 설정 패키지 빌드 전 검증:** 양쪽 네이티브 폼과 실행 아이콘 연결은 [공통 모델89·Foundation17·ImageIO56·변경10개 컴파일 단위](../build/qa-game-release-settings-20261201-v1/native/icon-run-v4/report.json)를 통과했다. 앞선14개 컴파일 단위의 기록은 당시 입력으로 보존하며 새 결과를 전체 helper 링크로 표시하지 않는다. 구형 프로젝트 이름의 공백·제어 문자가 출시 이름 덮어쓰기를 막지 않는 모델 회귀, 기존 템플릿/생성256·1024/16비트 ICNS4종 해석, 손상된 내부 압축 이미지의 거절을 확인했다. ICNS 해석기가 손상을 빈 이미지로 대체하던 [첫 실패](../build/qa-game-release-settings-20261201-v1/native/icon-run-v2/report.json)를 보존하고 내부 PNG/JPEG2000을 따로 검사해 같은 실패 입력을 거절했다. Windows 버튼 Enter·아이콘/창 수명과 Mac 오류 처리를 포함한 [독립 코드 검토](../build/qa-game-release-settings-20261201-v1/review/native-icon-after-v1/report.json)도 마쳤다. 실제 GUI·키보드·파일 선택창·Finder/Dock·작업표시줄 표시는 미검증이다.

[출시 설정 내보내기 대상 검사](../build/qa-game-release-settings-20261201-v1/export/run-v1/report.json)는 일반105·race105·vet를 통과했다. 과거 실제 PE/Mach-O 바이트와 별도 엔진 식별 자료를 쓴 부분 검사이며 새 계약4 패키지의 최종 인수가 아니다. 플레이어가 저장용 파일14를 게임 payload로 받아들이던 경계는 [수정 전5개 실패](../build/qa-game-release-settings-20261201-v1/player-admission/red-v1/report.json)를 보존한 뒤 [진입 함수 일반19·race19·vet](../build/qa-game-release-settings-20261201-v1/player-admission/run-v1/report.json)로 확인했다. 실제 플레이어 프로세스 실행은 이 검사에 포함하지 않는다. 선택적 HTML의 같은 대상 일반9·race9·vet와 수정 전 실패도 아래 이력대로 유지한다.

**미배포1.18.0/build19 패키지의 전체 빌드·정적 검사와 실제 내보내기 CPU 인수를 통과했다.** [패키지 검사 자료](../build/qa-game-release-settings-20261201-v1/package-v1/provenance.json)는17단계·619개 입력·16개 생성 입력·46개 산출물을 기록한다. [정적 검토·거절 사례 회귀를 마친 검사기](../build/qa-game-release-settings-20261201-v1/review/native-release-driver-after-v1/report.json)로 [기본값·사용자256/1024아이콘·프로젝트 이름 상속의4사례×3대상](../build/qa-game-release-settings-20261201-v1/actual-package-v1/release-acceptance/report.json)을 내보내고 payload·버전·아이콘·체크섬·Mac 봉인·원본 보존을 확인했다. 재배치한 Mac 게임4개는 CPU 파이프로 실행했으며, 저장용 파일14의 플레이어 조기 거절과 UI13의 UI 생략/UI1/UI2 거절도 통과했다. [전체 실제 패키지 CPU5단계](../build/qa-game-release-settings-20261201-v1/actual-package-v1/report.json)는 기존 CLI34·내보내기/플레이어·UI 제한·닫힌 표준 스트림3개를 함께 확인하고 패키지 입력/산출물 불변을 기록한다. 전체 Go 회귀는 위 분할 기록으로 마쳤으며 실제 네이티브 폼·게임 창·아이콘 표시·지원 기기 인수는 남는다. 공식 배포와 개발 원본의 포함 파일은 그대로이며 내부 UI13 제한도 유지한다. 메뉴·기본값·제약·설명서와 남은 인수는 [출시 설정 계약](GAME-RELEASE-CONTRACT.ko.md), [남은 연결](REMAINING-WORK.ko.md#출시-설정의-남은-연결)에 기록한다. 103개 ID와 인수 기준,83대기/17진행/3구현 후 검증 상태는 변경하지 않는다.

**2026년 12월 2일 · 출시 설정 통합 후속:** 선택적 HTML에서 저장용 파일14를 실행 데이터에 넣는 문제를 재현하고 출시 제목·페이지 아이콘/내부 게임 자료를 분리했다. [수정 전 재현](../build/qa-game-release-settings-20261201-v1/html/red-v1/report.json)과 [같은 대상 일반9·race9·vet](../build/qa-game-release-settings-20261201-v1/html/run-v1/report.json)를 보존한다. 계약4·출시 표시 기능1·Mac 엔진 정보/권한·과거 계약2 경계를 맞춘 [일반261·race261·gameplayer256·vet·Python16/16/9](../build/qa-game-release-settings-20261201-v1/contracts/author-review-v1/report.json)와 [독립 도구 검토](../build/qa-game-release-settings-20261201-v1/review/contracts-after-v1/report.json)를 마쳤다. 폼/도움말의 기본값·입력 제한·파일14 호환·구형 이름 수정 안내도 맞추고 있다. 실제 새 템플릿·전체 내보내기/패키지와 창/GPU·지원 장치 인수는 계속 진행한다. 부분 검사로 BUILD-02나 UI13 게임 지원을 완료 처리하지 않는다.

**2026년 12월 2일 · 남은 전체 목록 현행화:** [남은 구현과 검증](REMAINING-WORK.ko.md)에23분야103개 작업의 미구현·기반 확장·통합 마무리·실기기 검증을 구분했다. 출시 설정의 부분별 근거와 새 계약 검사 자료·최종 내보내기·HTML 형식 호환·기존 이름 안내·전체 앱/게임 인수를 남은 작업으로 구체화했다. 기존 AI 설정/연결 시험을 새 미구현처럼 읽히게 한 문구와 README의 낡은 현재 상태 참조를 고쳤다. 이번 정리는 문서 변경이며103개 인수 기준·우선순위·83대기/17진행/3검증 상태와 제품 코드는 유지한다. 검토 범위와 미확인 환경은 [기획 리뷰](PLAN-REVIEW.ko.md#향후-구현할-전체-범위와-출시-설정-대조--2026년-12월-2일)에 남긴다.

**2026년 12월 2일 · 게임 출시 설정 구현 중:** [개발 계약](GAME-RELEASE-CONTRACT.ko.md)에 따라 이름·출시 버전·빌드·PNG 아이콘을 프로젝트 단위로 저장하고 양쪽 네이티브 설정 폼과 내보내기에 연결한다. 저장 파일14의 바깥 정보와 내부 게임 형식≤13을 분리해 기존 UI13 실행 제한을 보존한다. 공통 메타데이터·ICO/ICNS 변환의 [일반22·race22·vet](../build/qa-game-release-settings-20261201-v1/metadata/run-v1/report.json), 호스트의 [대상 일반181·race181·vet](../build/qa-game-release-settings-20261201-v1/host/run-v1/report.json), 폼의 [공통81·Foundation17·14개 컴파일 단위](../build/qa-game-release-settings-20261201-v1/native/author-checkpoint-v2/report.json), Windows PE의 [일반173·race173·gameplayer168·vet](../build/qa-game-release-settings-20261201-v1/windows/author-review-v1/report.json)를 각각의 고정 사본에서 통과했다. 폼의 초안 보존·Unicode·Mac 컴파일 오류는 같은 재현의 수정 전 실패와 수정 후 통과를 보존한다. 새 계약4 템플릿·검사 자료·최종 내보내기·전체 패키지 연결과 실기기 인수는 진행 중이며 부분 검사 결과를 최종 통합 성공으로 합산하지 않는다. [남은 연결](REMAINING-WORK.ko.md#출시-설정의-남은-연결)에 HTML 호환·기존 이름 안내·나머지 배포 설정도 기록한다. BUILD-02만 대기→진행 중으로 바꿔 현재83대기/17진행/3구현 후 검증이며 전체 인수 기준은 유지한다. 첫 전체 UI 파이프 실패의 원인 미확정은 별도로 남는다.

**2026년 12월 1일 · 명령행 내보내기·엔진 버전 소스 및 QA 검증:** [개발 계약](NATIVE-EXPORT-CLI.ko.md)의 저장된 프로젝트·대상·새 출력 폴더, 고정 출력명·전체/대상 상태·해시·오류·취소를 구현했다. GUI·설정·자격 증명·엔진 초기화 전에 분기하고 기존 exporter의 검증·컴파일·프로젝트13 제한을 재사용한다. Windows viewer·helper·player·editor의 VERSIONINFO는 패키징의 버전/빌드와 역할을 따른다. 기존615소스에서 추가한 범위이며 [기준선](../build/qa-game-ui-export-cli-20261201-v1/baseline.json)과 원본 포함20개·공식 배포·이전 QA를 보존한다. BUILD-05 부분 진행이고 BUILD-02 게임별 설정 및 기존103개 인수 기준은 유지한다.

[최종 대상 검사](../build/qa-game-ui-export-cli-20261201-v1/cli/run-v5/report.json)는 일반43·race43·vet를 통과했다. 진행 보고서 저장 실패 때 대상이 running으로 남던 문제는 보존한 이전 코드의 일반/race 실패와 같은 새 검사로 수정 확인했다. 닫힌 출력 스트림은 기존 최상위 Unix init에서 이미 처리하고 있었으며 실제 이전 실행 파일의3개 검사가 모두 통과했다. 추가 SIGPIPE 처리가 필요하다는 초기 추정을 철회하고 중복 코드를 제거했다. 실패할 것으로 기대한 검증 wrapper의 기록과 실제 제품의 성공 결과를 구분해 보존한다. Windows 리소스 Python37개·실제5역할×2구조 PE10개 정적 검사와 CLI 검사기 자체7개도 통과했다.

[수정 QA 패키지](../build/qa-game-ui-export-cli-20261201-v1/package-v2/provenance.json)는589개 입력·생성 입력16개·산출물46개로 helper·세 대상 게임 템플릿·편집기를 함께 빌드했다. 미배포1.17.0 build18은 엔진 QA 식별자이며 제작자가 정하는 게임 출시 버전이나 공개 배포가 아니다. [실제 패키지 CPU 검사](../build/qa-game-ui-export-cli-20261201-v1/cpu-package/run-v2/report.json)는 CLI34개·닫힌 stdout/stderr3개, 기존 세 대상 내보내기·Mac 게임 왕복/재시작/복구, UI1/UI2/UI 생략 프로젝트13 거절과 전체 vet를 확인했다.

[첫 패키지 전체 race](../build/qa-game-ui-export-cli-20261201-v1/cpu-package/run-v1/report.json)는1,384개 통과·UI 미리보기 첫 mesh 대기1개 실패·실제 자격 증명/Ollama2개 제외다. [같은 소스/자료의 해당 검사 재실행](../build/qa-game-ui-export-cli-20261201-v1/cpu-package/ui-pipe-retry-v1/report.json)은 통과했지만 최초 원인은 미확정이며 단일 전체 명령 성공으로 바꾸지 않는다. 최종 패키지에는 대상 상태 수정이 있으므로 앞선 전체 결과와 최종43/43 및 실제 새 산출물 검사를 분리한다. 실제 GUI/GPU·Windows/Intel Mac·AI 제공자·Windows 셸/파일 속성·게시자 서명/공증·공개 배포와 UI13 게임 실행 인수는 남아 있다.

**2026년 12월 1일 · UI 패키징 소스·CPU 검증 마감, 실제 화면 인수 대기:** 템플릿 계약3은 프로젝트13·장면12·컴파일 자료3·UI 런타임1과 통신/해시를 명시하되 제품의 프로젝트13 플레이·내보내기 제한을 유지한다. UI 기능 협상·자원 준비 크기 응답, 패키징 사본의 UI fixture, 플레이어의 초기 자원 생성 전 거절과 양쪽 native 화면 검사 경로를 보완했다. [Python 검사](../build/qa-game-ui-packaging-20261201-v1/root-python/run-v1/report.json)는 peer4·종료4·패키징16개, [플레이어 검사](../build/qa-game-ui-packaging-20261201-v1/player/run-v1/report.json)는 일반/race17개씩·vet를 통과했다. 계약 소비자는 일반524·race524·gameplayer519·Python12·vet, native 표적/표시 조건은 CPU41개를 통과했다. 실패 보고서 누락은 같은 입력의 이전 실패1/오류3→수정 후2개 통과로 보완했고 독립 리뷰를 마쳤다.

[새 QA 패키지](../build/qa-game-ui-packaging-20261201-v1/package-v1/provenance.json)는 582개 빌드 입력에서 Mac Universal·Windows x64/ARM64의 helper·게임 템플릿·편집기를 만들고 정적 검사를 통과했다. [산출물 독립 대조](../build/qa-game-ui-packaging-20261201-v1/review/package-after-v2/report.json)와 [최종 native 소스/빌드 대조](../build/qa-game-ui-packaging-20261201-v1/review/native-smoke-full-package-v1/report.json)는 44개 산출물과 Mac98TU·Windows56C++/RC2, 포함 코드·폰트·helper·템플릿을 확인했다. [실제 패키지 CPU 검사](../build/qa-game-ui-packaging-20261201-v1/cpu-package/combined-v1/report.json)는 기존 게임의 세 대상 내보내기·Mac 게임 왕복/재시작/엔진 종료 후 복구와 UI1/UI2/UI 생략 프로젝트13의 편집기/실제 player-pipe 거절을 통과했다. 전체 race 첫 명령은 studio 패키지의 기본10분 제한으로 종료됐으며 실패 원로그를 보존했다. 같은 소스에서 완료한121개 상위 검사와 남은104개(시간 한도30분)를 합쳐225개 studio 목록 전체 및 다른 패키지의 완료를 대조했다. 고유 검사/하위 검사1,343개 통과, 실제 자격 증명/Ollama2개 제외, vet 통과다. 첫 명령 자체를 성공으로 바꾸거나 GUI 검사로 해석하지 않는다.

[배포 준비 계약](GAME-UI-CONTRACT.ko.md#배포-준비와-인수-경계--구현-중)의 화면 검사는 가려지지 않은 불투명 단색 표적의 GPU 읽기와 같은 프레임 표시를 모두 요구한다. 소스·CPU·컴파일은 검증했으나 실제 GPU·텍스트/이미지·조작 인수는 남아 있다. 1.16.0 build17은 미배포 QA 식별자이고 Windows 버전 속성은 아직 기존 값이다. 실제 창·GPU·Windows/Intel Mac·제공자·게시자 서명/공증·예제와 공개 배포 마감은 남는다. 공식 배포와 개발 원본 포함 파일20개는 유지하며 UI-01·02/BUILD-05의 전체 상태를 올리지 않는다. 23분야103개 작업의84대기/16진행/3구현 후 검증 상태를 유지한다.

**2026년 12월 1일 · 버튼 동작 작성·AI UI 변경의 소스 구현과 CPU 검증:** Mac/Windows 버튼 디테일에서 무동작·5종 게임 흐름·기존 행동 목록을 선택하고 명시 UI2 초안·미리보기·저장으로 연결했다. 여러 적용 레벨의 공개 선언/함수/프리팹 문맥을 제공하며, OpenAI·Ollama 변경은 화면·요소·버튼과 장면/프로젝트 함수를 한 후보로 검증·저장·되돌린다. 내장 명령 모드는 새 UI를 생성하지 않는다. [전체 CPU 회귀](../build/qa-game-ui-actions-20261201-v1/root-cpu/full-v1/report.json)는 소스608개에서 Node376·Go gameplayer1286·vet를 통과했다. 제외7개는 실제 자격 증명/Ollama2와 player 비지원 내보내기5이며 테스트 없는3패키지는 별도다. [호스트 문맥 일반/race 각4개·vet](../build/qa-game-ui-actions-20261201-v1/root/context-v3/report.json), [AI 일반/race 각60개·vet](../build/qa-game-ui-actions-20261201-v1/ai/run-v4/report.json), [Mac Foundation82개](../build/qa-game-ui-actions-20261201-v1/mac/run-v5/report.json), [Windows 버튼65개](../build/qa-game-ui-actions-20261201-v1/windows/run-v5/report.json)와 입력이 그대로인 표시12·작성110·조작57개 회귀도 통과했다. Windows 보조 상태 문구를 표시 완료 프레임과 맞췄다.

[Mac Universal 전체98TU](../build/qa-game-ui-actions-20261201-v1/native-helper-static-v2/mac/report.json)와 [Windows x64/ARM64 전체56C++·2RC](../build/qa-game-ui-actions-20261201-v1/native-helper-static-v3/windows/report.json)를 QA 사본에서 컴파일·링크하고 실행 파일 구조·내장 자원을 검사했다. 작성자 외 코드 리뷰와 발견 사항의 같은 경로 재검증은 [코드 리뷰](CODE-REVIEW.ko.md#버튼-동작-작성ai-변경표시-상태--2026년-12월-1일)에 기록했다. [작성 계약](GAME-UI-CONTRACT.ko.md#버튼-동작-작성과-ai-변경--구현-중)·앱 도움말·남은 목록을 맞췄다. 새 helper는 QA 후보이며 공식 배포와 개발본 포함 파일20개는 교체하지 않았다. 실제 창 조작·GPU·제공자·지원 기기·새 게임 배포 인수와 프로젝트13 실행 제한은 남아 있다. UI-01·02는 계속 진행 중이며23분야103개 완료 기준과84대기/16진행/3구현 후 검증 상태를 유지한다.

**2026년 12월 1일 · 남은 기능 목록의 최신 상태 정리:** [남은 구현과 검증](REMAINING-WORK.ko.md)에 23개 분야·103개 ID를 대조하고, 현재 소스에 연결된 통신·합성·입력과 실제 기기 인수를 구분했다. 버튼 작성 폼의 기본값/명시 버전 전환·적용 레벨 전체 참조 검증·초안 보존, AI의 UI·변수·함수 일괄 검증/적용·되돌리기를 기존 UI-01·02/AI-01·03의 세부 잔여 범위로 적었다. 현재 제공하는 AI 설정·연결 시험·오래된 응답 거절과 앞으로 확장할 제작 흐름도 구분했다. 제품 코드는 변경하지 않았으며 103개 완료 기준과 84대기/16진행/3구현 후 검증 상태를 유지한다. 문서 검토와 확인하지 않은 환경은 [기획 리뷰](PLAN-REVIEW.ko.md#남은-전체-목록의-현행화--2026년-12월-1일)에 기록한다.

**2026년 12월 1일 · 실제 프로세스와 네이티브 화면 연결 진행:** 파이프6의 UI 시작/프레임/입력/처리 확인, 호스트·자식의 순서 보존, UI가 있는 구형 장면의 자원 준비와 native world/UI 합성·표시 입력·공용 준비 예산을 연결했다. CPU 통합·지원 대상 전체 helper 컴파일/링크와 작성자 외 코드 리뷰를 마쳤다. [최종 체크포인트](../build/qa-game-ui-wire-20261201-v1/checkpoint-v1.json)는 최종 Go gameplayer1236·vet, 동일 JS 입력의 Node376, UI 통신 일반/race405개씩과 실제 studio 일반/race18개+시작 중 resize1개씩을 구분한다. Mac Foundation55·pipe7·Universal94TU, 공통 Windows CPU132·Canvas22·수명39·x64/ARM64 전체 링크도 통과했다. 초기 준비 응답은 CPU 검사에서 대신 보낸 것이며 실제 GPU 표시·클릭·완성 게임 인수가 아니다. 이 단계 당시 남긴 Windows 보조 상태 문구의 표시 완료 동기화는 위 버튼 작성 단계에서 소스에 연결했다. [연결 계약](GAME-UI-CONTRACT.ko.md#실제-프로세스와-네이티브-화면-연결--개발-중)을 따른다. 프로젝트13의 플레이/내보내기 제한은 유지하며 UI-01·02 상태와 기존103개 완료 기준은 바꾸지 않는다.

**2026년 12월 1일 · UI 전용 컴파일과 기존 규칙 호환:** 버튼에서만 쓰는 함수·생성 프리팹·중첩 생성·모델 에셋을 실행 및 배포 사본에 포함하고, 화면/버튼 사용처와 적용 레벨을 수집했다. UI가 있는 프로젝트는 PNG와 분리한 내부 자료3의 행동 표를 만들며, nil/세계1·2의 의미를 보존하고 UI 직접 행동·함수·대기·작업에 별도7 문맥을 전달한다. UI가 발생시킨 세계 규칙은 원래 문맥으로 처리한다. [계약](GAME-UI-CONTRACT.ko.md#ui-전용-컴파일과-기존-규칙-호환)·[체크포인트](../build/qa-game-ui-compile-20261201-v1/checkpoint-v1.json)에서 소스와 다음 연결을 추적한다.

[전체 CPU 검사](../build/qa-game-ui-compile-20261201-v1/cpu/run-v1/report.json)는 Node375·Go gameplayer1206·vet, 실제 Go 컴파일→Goja/Cannon→UI 생성/중복 방지/방문 복원6개를 통과했다. [Go 대상 일반/race30개씩](../build/qa-game-ui-compile-20261201-v1/go/run-v2/report.json), [이전 JS의 같은12검사 중9실패→현재 관련84통과](../build/qa-game-ui-compile-20261201-v1/js/run-v2/report.json)와 독립 코드 리뷰를 별도 근거로 둔다. 전체 Go 검사의 제외7개는 실제 자격 증명/Ollama2와 player 비지원 내보내기5이며 테스트 없는2패키지는 별도다. 이 컴파일 단계에서는 새 helper·템플릿·배포 앱을 만들지 않았으며, 프로젝트13 안의 구형 장면1/2 자원 준비와 wire/frame/ACK·실제 화면/입력은 후속 작업이었다. 이후 소스 연결과 검사는 위 파이프6 기록을 따른다. 버튼 폼/AI·실제 GPU/지원 기기·내보낸 게임 인수와 프로젝트13 플레이/내보내기 제한은 현재도 남는다. UI-01·02 전체는 진행 중이다.

**실행 기반 최종 회귀:** [소스·검사·리뷰 체크포인트](../build/qa-game-ui-runtime-20261201-v1/implementation-v1/checkpoint-v1.json)를 고정했다. projector의 own-key 복사를 보완한 [최종 입력](../build/qa-game-ui-runtime-20261201-v1/implementation-v1/cpu-delta-v2/report.json)에서 같은RT06재현·전체Node356·Go UI/Goja279개를 통과했다. 앞선 전체gameplayer1172/vet와 Go 소유파일race274는 입력별 근거를 유지한다. [Mac Universal private helper 전체86TU/링크](../build/qa-game-ui-runtime-20261201-v1/native-helper-static-v2/mac/report.json), [Windows x64/ARM64 private helper 링크](../build/qa-game-ui-runtime-20261201-v1/implementation-v1/native-helper-static-v2/windows/report.json)도 통과했다. [코드 리뷰](CODE-REVIEW.ko.md#ui2-버튼-데이터방문-실행기네이티브-합성-기반--2026년-12월-1일)에 발견·수정·동일 재현·입력 차이를 남겼다. 실제 게임 연결·GUI/GPU·완성 앱/템플릿·공식 배포를 완료한 결과가 아니다.

**2026년 12월 1일 · 버튼 데이터와 실행 기반 구현:** 공개 UI2의 Button onClick(intent 또는 기존 행동1~16개), 명시 버전 승격, 공개 참조/실제 game 슬롯·신호 선언 검증과 저장·undo·초안 미리보기를 연결했다. 기존 UI1 생성/읽기와 프로젝트13 실행 제한은 유지한다. [Go 독립 리뷰](../build/qa-game-ui-runtime-20261201-v1/implementation-v1/review/go-after-v1/report.json)와 [일반274·race274·vet](../build/qa-game-ui-runtime-20261201-v1/implementation-v1/go/run-v2/report.json)가 데이터/저장 경계를 확인했다. 이 단계 당시 없던 버튼 동작 폼·AI 작성은 위 후속 단계에서 소스에 연결했다.

공통 JS 방문 실행 모듈은 시작 지연, title/playing/paused, 직접 UI 행동·신호 연쇄, 순차 입력/동일 요청 재응답·현재/표시 hit 대조, viewport 세대와 host 전환 요청을 구현했다. 세계의 새 초기화는 host가 담당하며 새 게임/재시작을 같은 방문의 시계 초기화로 대신하지 않는다. 이 단계 당시 UI-only 컴파일·행동7 전용 실행 문맥·통신·native 실제 프레임/입력은 후속이었다. 위 후속 기록에서 현재 상태를 구분한다. [고정 입력 전체 CPU 검사](../build/qa-game-ui-runtime-20261201-v1/implementation-v1/cpu-final-v1/report.json)는 Node355·Go gameplayer1172·vet PASS이고 [실제 Goja Unicode→strict JSON 검사](../build/qa-game-ui-runtime-20261201-v1/implementation-v1/goja-unicode-v1/report.json)도 통과했다. 이후 projector의 합법 이미지 ID 복사 경계 보완과 그 재검증은 최종 마감 기록에서 구분한다.

Mac/Windows의 기존 캔버스와 새 borrowed render pass를 공용 GPU32MiB 예약/회수 ledger로 연결했다. 공통 다중 화면 계획은 text key를 화면별로 구분하고 이미지를 공유한다. 이 단계의 모듈은 별도 창이나 Present를 소유하지 않으며, 당시 후속이었던 실제 Viewport의 world+UI 한 프레임 연결은 위 파이프6 기록에서 소스 구현과 남은 실기기 인수를 구분한다. [Mac 독립 리뷰](../build/qa-game-ui-runtime-20261201-v1/implementation-v1/review/mac-after-v1/report.json)와 [Windows 독립 리뷰](../build/qa-game-ui-runtime-20261201-v1/implementation-v1/review/windows-after-v1/report.json)는 CPU·대상 TU 및 발견한 완료/실패/수명 경계를 검토했다. 전체 helper 링크의 새 후보 결과, 마지막 참조 해제 순서와 미확인 환경은 최종 마감 근거에 추가한다.

**버튼 데이터·실행 기반 단계 당시 남겨 둔 연결:** UI 행동에서만 도달하는 함수/프리팹/에셋 수집·컴파일과 사용처, 구형 world 의미를 보존하는 UI 행동 실행 문맥, 새 wire/host/child의 ordered FIFO·reliable ACK·실패 시 새 세션 복구, native 실제 표시 token/포인터·키 입력, owner별 CPU 준비 scheduler, 동적 UI 캐시·완전한 world/UI 동시 게시, 버튼 작성 폼/AI·기본 HUD 대체·배포 게임 및 실기기 인수다. [확장 계약](GAME-UI-CONTRACT.ko.md#버튼-연결-v2와-실행-기반--소스-구현-중)에 기준을 고정한다. 이후 컴파일과 파이프6/native 연결의 소스 작업은 위 최신 진행 기록으로 갱신하며, 현재 남은 인수·폼/AI·배포 범위는 [남은 UI 작업](REMAINING-WORK.ko.md#11-게임-ui와-접근성)을 따른다. UI-01·02는 진행 중이며23분야103작업의84/16/3 상태를 유지한다. 게임 UI 전체나 새 네이티브 게임 배포를 완료 처리하지 않는다.

**2026년 12월 1일 · 남은 구현 범위 재점검:** [남은 구현과 검증](REMAINING-WORK.ko.md#11-게임-ui와-접근성)에 버튼 행동 작성·변수/함수/신호 연결, 클릭 순서와 적용 확인, 초기 시작 규칙을 지연하는 타이틀/정지 상태, 세계·UI 동시 게시, 여러 화면과 동적 텍스트의 자원 관리, 통신 버전 협상, UI 행동에서 참조하는 배포 종속성을 구체화했다. Go/공통 실행·Mac·Windows의 실제 진입 경로 조사에 따른 기존 UI-01·02 및 연결 ID의 세부 잔여 범위다. 이번 점검은 문서 변경이며 제품 코드를 추가하거나 실행 지원을 완료한 것이 아니다. 프로젝트13 플레이·내보내기 제한, 공식 배포와 포함 실행 파일, 103개 인수 행과84/16/3 상태는 유지한다.

**2026년 12월 1일 · 캔버스 직접 선택·이동·크기 조절 연결:** [직접 조작 계약](GAME-UI-CONTRACT.ko.md#캔버스-선택이동크기-조절--소스-연결)에 따라 실제 GPU Ready의 같은 화면에서 요소를 선택하고 편집하는 소스를 양쪽 네이티브 창에 연결했다. 장식·비활성 요소도 편집 선택하며 Canvas 부모는 이동/8방향 크기, Row/Column 부모는 같은 부모의 순서/E·S·SE 크기를 바꾼다. root는 기준 크기 명령을 사용한다. 드래그 중 안내선만 바꾸고 놓을 때 현재 초안과 시작 snapshot을 대조해 한 번 반영한 뒤 기존 JS 배치를 요청한다. JSON 직접 편집은 요구하지 않는다.

캔버스 지역 되돌리기는32개·직렬화8MiB까지다. 캔버스 초점의 Cmd/Ctrl+Z와 명시 버튼은 같은 지역 경로를 사용하고 활성 드래그가 있으면 취소만 한다. 폼·계층·외부 원본 변경은 이력을 비우며 자기 화면 저장 성공에서 반환 값이 같으면 보존한다. 저장 뒤 지역 되돌리기도 미적용 초안을 만들고 **화면 적용/화면 저장 전까지 파일은 바꾸지 않는다.** GPU 준비/오류 중에도 편집 가능한 같은 초안이면 지역 되돌리기로 복구할 수 있다.

[공통 CPU 검사](../build/qa-game-ui-interaction-20261201-v1/shared-run-v2/report.json)는 **172개 검사와16개 수정 후보의 실제 JS 검증·재배치**를 통과했다. 분수 좌표·letterbox/scale·anchor/pivot·8핸들·0크기·clip/hidden·자동 배치 순서·범위 오류 후 복구·최종 오류 거절·지역 이력/직렬화 실패를 확인했다. [공통 독립 리뷰](../build/qa-game-ui-interaction-20261201-v1/review/shared-after-v1/report.json)에서 예외 검사의 false-positive 가능성을 수정하고 같은 거절 입력의 실제 실패 여부와 기존 상태 보존을 다시 확인했다. [Mac Foundation 연결](../build/qa-game-ui-interaction-20261201-v1/mac/final-v2/report.json)은37개 CPU와 앞선20개·수정 후6개 대상 컴파일, [Windows 최종 연결](../build/qa-game-ui-interaction-20261201-v1/windows/final-v2/report.json)은57개 CPU와 앞선110개 작성 모델·22개 게시 상태 검사,12개·수정 후4개 대상 컴파일을 통과했다. 실제 Foundation/Windows 모델과 공통 코어의 초안/영수증/되돌리기 검증이며 AppKit/Win32 포인터·실제 호스트 파일 쓰기·GPU 인수는 아니다. [Mac 교차 리뷰](../build/qa-game-ui-interaction-20261201-v1/review/mac-after-v1/report.json)와 [Windows 교차 리뷰](../build/qa-game-ui-interaction-20261201-v1/review/windows-after-v1/report.json)는 같은 실제 진입·실패·취소 경로와 입력 핀을 대조했다.

실제 drag/capture·고해상도·IME·창 전환·GPU 오류·지원 기기 인수와 게임 UI 이벤트/포커스·타이틀/일시 정지·AI UI 편집·배포 게임은 남아 있다. UI-01·02는 진행 중이며23분야103개 작업의84/16/3 상태, 형식13 플레이/내보내기 제한을 유지한다. 공식1.13과 개발본 포함 실행 파일을 이번 소스로 갱신한 것은 아니다.

[이 단계 체크포인트](../build/qa-game-ui-interaction-20261201-v1/checkpoint-v1.json)에 최종545소스(추가9·수정19)와 검증·리뷰를 고정했다. 별도 사본의 [Mac Universal 전체 helper 빌드·링크](../build/qa-game-ui-interaction-20261201-v1/native-helper-static-v1/mac/report.json)와 [Windows x64/ARM64 전체 helper 빌드·링크](../build/qa-game-ui-interaction-20261201-v1/native-helper-static-v1/windows/report.json)를 통과했다. [작성자 외 정적 대조](../build/qa-game-ui-interaction-20261201-v1/native-helper-review-v1.json)는 빌드 입력144개·후보 helper3개의 아키텍처·포함 글꼴·해시를 확인했다. 완성 호스트/앱/게임 패키지를 새로 만들거나 실행한 검사는 아니다.

[보존 확인](../build/qa-game-ui-interaction-20261201-v1/preservation-final-v1.json)은 기존12,476파일·개발본 포함20파일, 앞선 동결513/536소스와 UI 표시 단계의 문서11개·helper후보3개가 그대로임을 확인한다. [기획 리뷰의 문서 보완](../build/qa-game-ui-interaction-20261201-v1/review/documents-findings-v1/resolution.json)으로 README의 과거86/14/3 집계를 당시 상태로 한정했다. 소스 연결·CPU/정적 검사·실제 조작 인수를 계속 구분하고 공식 배포물을 교체하지 않았다.

**2026년 12월 1일 · 네이티브 GPU 미리보기 소스 연결:** 작성 창의 **미리보기**에서 같은 수정 번호의 공통 배치와 PNG 사본을 사용한다. 창 비율에 맞춘 텍스트·이미지·컨테이너·버튼의 순서·클리핑·투명도 계획을 공유하며, Mac Metal/OpenGL과 Windows Direct3D 11/OpenGL에 위젯별 GPU 그리기를 연결했다. 웹뷰는 사용하지 않는다. CoreText/DirectWrite와 같은 Nanum 글꼴을 사용하며 줄바꿈·정렬·전체 문장 배치를 타일에 나눠 그린다. PNG는 공통 디코더로 RGBA8·premultiplied alpha로 변환한다. 이는 **소스 구현과 CPU/컴파일 검증 단계이며 실제 화면 인수·배포 완료가 아니다.**

[공통 CPU 검사](../build/qa-game-ui-canvas-20261201-v1/shared-run-v4/report.json) **77개**와 [독립 리뷰](../build/qa-game-ui-canvas-20261201-v1/review/shared-after-v2/report.json)를 통과했다. 실제 JS 배치→그리기 계획, PNG 형식/오류·16비트 최대 크기·예산, 이미지 공유·cover UV·클리핑을 검사했다. stretch는 수동 projection 검사이며 32MiB 경계는 CPU 준비 단계의 수락/거절이다. 실제 GPU 할당/표시로 확대하지 않는다. [Mac 글꼴·PNG 및 컴파일](../build/qa-game-ui-canvas-20261201-v1/mac/final-v1/report.json)은 CPU30개와16개 대상 컴파일, [Mac 교차 리뷰](../build/qa-game-ui-canvas-20261201-v1/review/mac-after-v1/report.json)는 부분 업로드 예산·자원 회수·확인된 장치 오류 후 재시도를 확인했다. [Windows 교차 리뷰](../build/qa-game-ui-canvas-20261201-v1/review/windows-after-v1/report.json)는 첫 프레임·backend·닫기 경로와 CPU22개,16개 대상 컴파일 및4개 수정 후 추가 컴파일을 대조했다. 실제 Win32/DirectWrite/GPU 실행 검사는 아니다. 별도 사본의 [Mac Universal 전체 빌드·링크](../build/qa-game-ui-canvas-20261201-v1/native-helper-static-v2/mac/report.json)와 [Windows x64/ARM64 전체 빌드·링크](../build/qa-game-ui-canvas-20261201-v1/native-helper-static-v1/windows/report.json)도 통과했다. 첫 Mac 전체 링크에서 발견한 C/C++ 심벌 연결 오류를 수정하고 같은 build script로 재검사했다. [독립 정적 대조](../build/qa-game-ui-canvas-20261201-v1/native-helper-review-v1.json)는140개 공통 빌드 입력과3개 helper 후보의 아키텍처·글꼴 바이트·해시를 최종536소스와 대조했다. helper 실행이나 완성 앱/게임 패키지 인수는 하지 않았다.

리뷰에서 크기 검증의0/정수 넘침, 색상 이모지의 글자색 우회, 큰16비트 PNG의 준비 메모리 과잉 예약, 부분 업로드의 예산·해제, 같은 프로젝트 수정 번호의 그래픽 API 변경, 첫 GPU 프레임 전 Ready 표시를 보완했다. CPU 재현 가능한 오류는 같은 입력의 실패와 수정 후 통과를 보존했다. GPU 자원/창 수명은 코드 경로 검토와 컴파일 범위이며 실기기 오류 주입은 남아 있다. 준비/교체 중에는 이전 화면을 최신 결과로 보여주지 않고, GPU 완료를 확인한 뒤 자원을 회수·교체하도록 연결했다.

[미리보기 계약](GAME-UI-CONTRACT.ko.md#네이티브-gpu-미리보기--구현-계약)의 새 제약은 네이티브 진입점과 개발 도움말에 함께 안내한다. PNG 색 프로파일 보정은 적용하지 않으며, 패딩 포함 이미지·텍스트 GPU 자원은32MiB, 준비 작업 메모리는128MiB, 최종 글자 크기는4096픽셀까지다. Windows GL의 텍스처·sync 기능 부족과 한도 초과는 명시 오류이며 초안을 보존한다. CPU 준비는 프로세스 전체 하나와 최신 대기 하나, 자원 회수는 이전 창까지 집계한다.

**GPU 표시 단계 당시 남은 범위:** 실제 Mac/Windows의 GPU 표시·고해상도/글꼴·클리핑·교체/닫기/재열기·장치 오류 인수, 캔버스 직접 이동/크기 변경, 순서 있는 UI 이벤트·포커스·게임 입력 분리, 타이틀/일시 정지·AI UI 편집·배포 게임 연결이다. UI-01·02는 진행 중, 전체103개 작업의84/16/3 상태와 형식13의 플레이·HTML·네이티브 내보내기 제한을 유지한다. 공식1.13과 기존 개발본의 포함 실행 파일을 이번 기능으로 갱신하지 않는다.

[이 단계 체크포인트](../build/qa-game-ui-canvas-20261201-v1/checkpoint-v1.json)에 최종536소스(추가24·수정14·삭제1), CPU 검사·코드 리뷰·정적 빌드와 남은 범위를 연결했다. [보존 확인](../build/qa-game-ui-canvas-20261201-v1/preservation-final-v1.json)은 기존12,476파일·포함20파일·앞선 작성 단계의 동결513소스가 그대로임을 확인한다. 실제 앱 도움말의 낡은 안내는 [기획 리뷰에서 수정](../build/qa-game-ui-canvas-20261201-v1/review/documents-findings-v1/resolution.json)해 HTML 설명서와 같은 기능·제약·미검증 범위로 맞췄다. 별도 QA helper 후보만 생성했으며 공식 실행 파일을 교체하거나 이 기능의 배포를 완료하지 않았다.

**2026년 12월 1일 · 앞선 네이티브 작성 폼·PNG 라이브러리 연결:** [소스·검증 체크포인트](../build/qa-game-ui-authoring-20261201-v1/checkpoint-v1.json)에 최종513소스와 검사/리뷰 근거를 고정했다. 별도 개발본의 프로젝트 콘텐츠 **게임 UI…**에서 AppKit/Win32 작성 창을 여는 소스를 연결했다. 화면 생성·복제·삭제·역할/레벨 지정, Text/Image/Button/Container 계층과 속성, 공개 game/level 변수 바인딩, 프로젝트 공용 PNG 가져오기·교체·이름 변경·사용 중 삭제 보호를 제공하는 단계다. JSON 직접 편집을 요구하지 않는다. 창을 열기만 하면 원본 형식을 유지하며, 첫 화면/이미지 저장이나 기준 크기 첫 적용으로 빈 라이브러리를 초기화할 때 프로젝트13으로 올린다. **실제 창의 조작성과 GPU 캔버스는 아직 인수하지 않았다.**

호스트의 화면/이미지 명령은 수정 번호·요청 ID와 전체 후보 검증 후 저장을 먼저 끝내고 상태와 영수증을 보낸다. 파일 저장 실패·참조 오류·오래된 요청은 원본/이력을 보존하며, 무변경 저장은 undo를 늘리지 않는다. PNG는 원본 파일을 변경하지 않고 일반 파일·동일성·4MiB 원본/32MiB decoded 한도를 검사한다. 미저장 화면은 공용 이미지·공개 변수 선언에 복사해 별도 작업에서 배치를 계산하며 원본·저장 형식·history를 바꾸지 않는다. 편집 중에는 저장 영수증을 확인하고 외부 변경/통신 실패 때 초안을 보존한다.

[Go 대상 일반/race 검사](../build/qa-game-ui-authoring-20261201-v1/go-tests-v1/report.json)는 각각 **상위47개·하위 포함236개**, 영향받는3패키지 vet PASS다. 실제 desktop 파이프의 초안 미리보기→화면 저장/거절→undo→PNG 가져오기/조회/사용 중 삭제 거절→미리보기 대기 중 종료를 포함한다. Windows amd64/arm64 Go 테스트 바이너리 컴파일도 통과했으며 실행 결과와 구분한다. [호스트 독립 리뷰](../build/qa-game-ui-authoring-20261201-v1/review/host-after-v1/report.json)는 실제 진입/저장/참조/오류 경로를 추적했다.

[양쪽 생성 기본값 대조](../build/qa-game-ui-authoring-20261201-v1/native-default-parity-v1/report.json)에서 4종 화면·20개 노드의 역할/스타일/배치/boolean 값이 일치했다. 각각 실제 Go 호스트의 엄격한 decode→저장→재열기를 통과했다. Mac의 modal이 숫자1/0으로 직렬화되는 결함은 같은 소비자에서 실패를 재현한 뒤 JSON boolean으로 고쳤다. Windows의 padding 순서·원본 숫자/문자 보존·최대 길이 이름 복제, 미리보기 오류/오래된 성공 표시도 보완했다.

통신 리뷰에서 양쪽 bridge의 새 응답 허용 목록 누락을 발견했다. Mac은 수정 전 실제 파이프에서 연결 실패를 재현하고 [수정 후 Foundation 통신52개](../build/qa-game-ui-authoring-20261201-v1/mac-transport-v1/green/report.json)를 통과했다. Windows는 두 응답의 FIFO/본문 보존과 알 수 없는 종류 거절 회귀를 추가하고 2아키텍처 컴파일을 확인했으며 실제 Win32 수신 검사는 남아 있다. 양쪽의 깊이16 Container 아래 추가/이동 경계도 리뷰에서 보완하고 거절 시 초안 불변을 검사한다. [전체 Go 회귀](../build/qa-game-ui-authoring-20261201-v1/full-go-v1/report.json)는 gameplayer1128개·race1138개(하위 포함)와 go vet PASS다. race는 실제 자격 증명/Ollama2개만, gameplayer는 이2개와 플레이어에서 제공하지 않는 내보내기5개만 제외했다. Go/실행 웹 입력은 고정495사본에서 검사했고, 최종513소스와의 차이는 native 추가/수정 및 계약/도움말 문구로 구분했다. 새 GUI/GPU 또는 재빌드한 배포물 검증으로 확대하지 않는다. [Mac 독립 리뷰](../build/qa-game-ui-authoring-20261201-v1/review/mac-after-v1/report.json), [Windows 독립 리뷰](../build/qa-game-ui-authoring-20261201-v1/review/windows-after-v1/report.json), [기획 보완 리뷰](../build/qa-game-ui-authoring-20261201-v1/review/docs-after-v1/report.json)에 발견·조치와 미확인 환경을 남겼다.

**위 작성 폼 단계 당시 남은 범위:** GPU 캔버스의 텍스트·이미지 표시와 직접 배치 조작, 순서 있는 UI 입력·버튼 규칙·포커스, 타이틀/일시 정지·게임 시간 연결, AI UI 편집, 편집기와 내보낸 게임의 표시 일치, 실제 Mac/Windows 조작·IME·GPU·지원 기기 인수다. 현재 ‘배치 검사’는 계산 결과 확인이며 완성된 게임 화면 미리보기가 아니다. 형식13의 플레이·HTML·네이티브 내보내기 제한은 유지한다. [보존 검사](../build/qa-game-ui-authoring-20261201-v1/preservation-v1.json)는 이전 파일12,476개와 포함20개 불변을 확인했다. 새 소스와 일치하는 완성 앱/게임을 링크·배포하지 않았으며 UI-01·02와 전체103개 작업의84/16/3 상태는 유지한다.

**2026년 12월 1일 · 앞선 저장·분리 작업·미리보기 통합 당시:** UI 변경의 저장 선행·되돌리기/다시 실행·재열기, 일반 장면/AI 변경의 공용 UI 보존, 레벨·변수 참조 삭제 및 저장 실패의 원본 보존을 실제 호스트 경로에서 검증했다. 공통 배치는 별도 `--engine-job` 프로세스의 Goja에서 실행하고 요청·PNG 메타데이터·변수·결과를 검증한다. `gameUIPreview`는 저장된 UI의 비동기 미리보기이며 실행 중 하나와 최신 대기 하나로 제한한다. 요청 ID·세대·프로젝트 수정 번호로 오래된 결과를 거절하고 변경/종료 때 취소·회수한다. 실제 desktop 파이프의 열기→메시→미리보기→수정→되돌리기→오류 후 재요청→대기 작업 중 종료를 확인했다.

[고정 입력 통합 체크포인트](../build/qa-game-ui-integration-20261201-v1/checkpoint-v1.json)는 **Go 대상 일반 197개·race 197개·영향받는 3개 패키지 vet, 전체 Node 335개** PASS다. Go는 고정 사본 v2, Node는 v3에서 실행했으며 두 사본의 차이는 미래 버전 거절 기대와 작성13/장면12 양성 검사를 갱신한 Node 테스트 한 파일뿐이다. 제품 Go·web·native·fixture 입력은 같다. [Go 검사 기록](../build/qa-game-ui-integration-20261201-v1/frozen-tests-v2/go-race.json)와 [Node 검사 기록](../build/qa-game-ui-integration-20261201-v1/frozen-node-v3/report.json)를 각각 보존한다. 전체 Go 회귀나 실제 GUI/GPU 인수로 확대하지 않는다.

검토에서 작성13의 plan/mesh를 여전히 거절하던 작업 통신 경계, 결과 좌표의 null을 0으로 받아들이던 검증, 형식13에도 네이티브 내보내기를 추천하던 native HTML 안내를 수정했다. 작성13과 실제 게임/장면/템플릿12를 분리하고 형식13의 플레이·HTML·네이티브 출력 제한을 양쪽 native 진입점과 도움말에 맞췄다. [작업 경로 독립 리뷰](../build/qa-game-ui-integration-20261201-v1/review/job-after-v1/report.json), [native 진입점 독립 리뷰](../build/qa-game-ui-integration-20261201-v1/review/native-entry-after-v1/report.json)와 [통합 리뷰](../build/qa-game-ui-integration-20261201-v1/review/final-v2/report.json)에 범위를 남긴다. C++ 정책 44개·Foundation 정책/상태 45개와 변경 Mac 소스의 arm64/x86_64·Windows x64/ARM64 컴파일도 통과했다.

첫 desktop 검사의 잘못된 unknown-field 주입, native 검사 도구의 SDK 경로 누락, 첫 race 종료 fixture 실패와 구형 Node 기대값 실패를 성공으로 덮어쓰지 않았다. race 종료 실패 당시 호스트 반환 오류는 로그에 없어 원인을 확정하지 않는다. undo 메시 완료를 기다리고 유휴 작업 슬롯을 비차단으로 확인하도록 테스트를 보완한 뒤 같은 단일 race와 고정 입력 묶음을 통과했다. 제품 시간 제한은 변경하지 않았다.

**이전 통합 체크포인트에서 남긴 제작 범위:** [네이티브 UI Designer 설계안](../build/qa-game-ui-integration-20261201-v1/native-authoring-discovery/proposal.ko.md)을 바탕으로 화면별 변경·PNG 파일 가져오기·영수증·초안 보존, 실제 목록/트리/캔버스/디테일, GPU 텍스트/이미지, 순서 있는 버튼 이벤트와 타이틀/일시 정지, AI UI 변경 및 배포 게임을 연결한다. 이 통합 체크포인트의 미리보기는 저장본만 계산했다. 최신 작성 단계에서 미저장 초안으로 확장했으며, 실제 GPU 캔버스나 게임 UI 표시는 여전히 남아 있다. [보존 점검](../build/qa-game-ui-integration-20261201-v1/preservation-final-v1.json)은 이전 자료 12,476개·포함 입력 20개와 현재/고정 소스 485개를 확인한다. 포함 helper는 그대로이므로 새 native 제한 안내 소스와 일치하는 실행 파일·공식 배포를 만들었다고 표시하지 않는다. UI-01·02는 계속 진행 중이며 103개 작업의 **84/16/3** 상태를 유지한다.

**2026년 11월 25일 · UI-01·02 착수:** [현행 경로 조사](../build/qa-game-ui-discovery-20261125-v1/discovery.ko.md)와 [독립 계약 리뷰](../build/qa-game-ui-foundation-20261125-v1/contract-independent-review-v1/report.json)를 거쳐 [제작자용 UI 계약](GAME-UI-CONTRACT.ko.md)을 정했다. 객체 수명 개발본과 `package-v2`를 보존하고 별도 [기준선](../build/qa-game-ui-foundation-20261125-v1/baseline.json)에서 시작했다. 공식 배포와 기존 포함 실행 파일은 새 UI 기능으로 갱신하지 않았다.

현재 프로젝트 13의 Text·Image·Button·Container·화면 트리·공용 PNG·직접 변수 바인딩 검증, 복사·저장·형식 경계와 개발용 변경 명령, JS 공통 배치·클리핑·이미지 배치·클릭 위치 판정의 소스와 단위 검사를 작성 중이다. **계약 리뷰는 통과했지만 이 시점의 기반 통합 코드 리뷰·최종 회귀는 아직 완료되지 않았다.** 개별 단위 결과가 생겨도 실제 Goja 실행기·작성 화면·GPU·배포 게임을 확인한 결과와 구별한다. 객체 수명 `package-v2`의 CPU PASS를 형식 13의 근거로 사용하지 않는다.

**단위 검사 체크포인트:** [Go 데이터·PNG 검사](../build/qa-game-ui-foundation-20261125-v1/go-model-v2/report.json)는 상위 7개·하위 포함 112개, [JS 배치·클릭 위치 검사](../build/qa-game-ui-foundation-20261125-v1/js-layout-unit-v1/report.json)는 22개를 통과했다. 각각 실패·건너뜀 0이며 해당 입력의 전후 불변을 확인했다. Go 첫 시도의 중복 `MarshalJSON` 선언은 기존 작성 함수를 재사용하도록 고친 뒤 같은 검사로 재확인했고 실패 기록을 보존했다. 이 결과는 각 단위의 CPU 검사이며, 변경 명령의 실제 저장/되돌리기·플레이/내보내기 거절 경로·Goja 실행 연결·전체 회귀 및 독립 코드 리뷰의 완료 판정과 구분한다.

**Go 참조 경계 보완:** 이후 모델 검토에서 프리팹을 펼친 뒤의 비공개 내부 변수 이름으로 UI를 연결할 수 있는 문제를 발견했다. [수정 전 재현](../build/qa-game-ui-foundation-20261125-v1/go-model-v3/report.json)을 보존하고 공개 작성 레벨의 선언을 기준으로 검증하도록 수정했다. [수정 후 같은 검사](../build/qa-game-ui-foundation-20261125-v1/go-model-v4/report.json)는 상위 8개·하위 포함 113개 PASS, 실패·건너뜀 0이다. 비공개 `level:a0_count` 거절과 공개 `game:score` 허용을 확인했다. 앞선 112개 PASS만으로 이 경계까지 검증했다고 표시하지 않는다.

[Go 모델 독립 리뷰](../build/qa-game-ui-foundation-20261125-v1/go-model-independent-review-v1/report.json)와 [JS 배치 독립 리뷰](../build/qa-game-ui-foundation-20261125-v1/js-layout-independent-review-v1/report.json)는 해당 단위 범위에서 PASS다. 저장 명령·되돌리기·실행/내보내기 거절의 전체 통합 경로와 Goja 실행·네이티브 UI/GPU·배포는 여전히 미검증이다.

남은 범위는 네이티브 화면 목록/트리/캔버스/디테일과 UI 전용 AI 편집, 이미지 가져오기/미리보기/사용처, 순서가 보존되는 UI 이벤트·규칙·포커스, 타이틀/플레이/일시 정지, 텍스트/이미지의 Metal·OpenGL·D3D11 표시·자원 복구와 실제 내보낸 게임 인수다. 데이터 단계의 UI 전체 교체 명령은 기존 IPC 요청 3 MiB 한도를 사용한다. PNG 원본 합계 4 MiB 계약의 모든 라이브러리를 편집하려면 이미지 가져오기와 부분 변경 명령을 추가해야 한다. 현재 개발본의 형식 13은 UI 생략 여부와 관계없이 플레이·HTML·네이티브 내보내기를 거절하도록 연결하며, UI를 제거해 배포하는 우회는 제공하지 않는다.

남은 작업 문서를 갱신하면서 UI-01·02만 **대기 → 진행 중**으로 변경했다. 전체 **103개·대기 84/진행 중 16/구현 후 검증 중 3**이며 완료 기준과 다른 101개 상태는 유지한다. ASSET-02의 범용 이미지/텍스처/오디오 파이프라인은 별도 대기다. 아래 객체 수명 기록의 86/14/3은 UI 착수 전 당시 집계다.

### 실행 중 객체 수명 · 기반 구현 중·미배포

**수정본 패키지·실제 게임 CPU 인수 · 2026년 11월 25일:** [고정 소스 462개](../build/qa-lifecycle-packaging/build-inputs-v2.json)에서 별도 사본의 빌드 입력 432개로 새 `package-v2`를 만들었다. [빌드 기록](../build/qa-lifecycle-packaging/package-command-v2.json)의 17단계와 [정적·보존 독립 감사](../build/qa-lifecycle-packaging/package-static-preservation-review-20261125-v1/report.json)가 통과했다. 새 helper·세 게임 템플릿·편집기·라이선스·체크섬을 같은 소스로 맞췄으며 기존 배포·첫 패키지·실패 기록과 개발 원본의 포함 파일 20개는 보존했다.

[실제 편집기의 세 대상 내보내기와 Mac 게임 CPU 실행](../build/qa-lifecycle-packaging/exports-cpu-v3/report.json)은 28.328초에 통과했다. 같은 내보낸 게임에서 두 번의 A→B→A→B→A, 새 세션 재시작, 생성 전용 에셋, 독립 상태·외부 연결·nullable 반환·삭제 참조, 저장 거절·자식 종료를 확인했다. [독립 인수 리뷰](../build/qa-lifecycle-packaging/export-player-independent-review-20261125-v1/report.json)는 세 출력의 같은 게임 데이터와 실제 템플릿, 10개 준비 이벤트·17개 프레임·두 최종 상태를 대조했다. 준비 응답은 CPU 검사기가 보내며 실제 GUI/GPU·Windows/Intel Mac 실행의 증거는 아니다.

**수정본 전체 CPU 회귀 완료:** [이번 전체 CPU 회귀](../build/qa-lifecycle-packaging/regression-runs/package2-final-v1/report.json)는 동결 소스 462개를 기준으로 빌드한 사본에서 Node **312개**, Go race **903개**, gameplayer **893개**(Go 하위 검사 포함), Python 계약 **10개**·패키징 **16개**와 go vet를 통과했다. 필수 Go 80개·Node 162개·Python 26개의 누락·추가 건너뜀·캐시 결과는 없고 검사 전후 소스·생성 파일·패키지는 같았다. 편집기 race의 네이티브 내보내기 5개는 모두 PASS이며 실제 자격 증명/Ollama 2개만 제외했다. gameplayer는 이 2개와 해당 실행기에서 지원하지 않는 내보내기 5개를 제외했다. 이전 소스 455개의 7/7 제외와 구분한다. 여섯 검사군은 순차 실행하고 race는 패키지 동시 실행 수 1을 사용했으며 제품 시간 제한·검사 판정은 바꾸지 않았다.

최종 원로그·필수 검사·입력 보존과 제외 사유는 [독립 회귀 증거 검토](../build/qa-lifecycle-packaging/regression-evidence-review-20261125-v1/report.json)에 기록한다. 이 결과는 미배포 `package-v2`의 CPU·정적 인수다. 준비 응답은 검사기가 대신 보내며 실제 작성 UI·GPU·Windows/Intel Mac 실행, 실제 AI 제공자, Apple 공증·Windows 게시자 서명과 공식 배포는 남아 있다. 개발 표기 1.15.0 build 16은 빌드 기록과 Mac plist 기준이며 Windows 파일 속성의 VERSIONINFO는 기존 값이다. 버전 정보 동기화·예제 갱신·공개 배포 마감은 BUILD-02·05에 남긴다. CORE-06·BUILD-05와 전체 103개 작업의 86/14/3 상태는 유지한다.

**레벨 재방문 검증 수정 · 2026년 11월 25일:** 실제 편집기·게임 플레이어·테스트가 같은 검증 설정을 사용하도록 연결하고, 새 실행 상태와 구형 작성 자료의 검증 경계를 수정했다. [작성자 보고서](../build/qa-lifecycle-packaging/playback-fix-author-20261125-v1/report.json)의 최종 소스 462개에서 [일반 검사](../build/qa-lifecycle-packaging/playback-fix-cpu-20261125-v2/report.json)와 [race 검사](../build/qa-lifecycle-packaging/playback-fix-race-20261125-v2/report.json)는 각각 상위 8개·하위 포함 29개 PASS, 실패·건너뜀 0이다. 실제 엔진 자식의 레벨 왕복·재시작, 잘못된 복원 상태 거절, 구형 행동 1~6 호환성을 확인했다. [독립 코드·계약 리뷰](../build/qa-lifecycle-packaging/playback-validation-independent-review-20261125-v1/report.json)는 최종 소스·원로그·기존 검증 보존과 포함 파일 20개 불변을 대조했다. **이 소스 수정 시점에는 새 패키지·같은 실제 내보낸 게임의 인수·현재 소스 전체 회귀를 아직 실행하지 않았다.** 이후 진행 결과는 위 최신 기록을 따른다. 실제 UI/GPU·지원 실기기·공개 배포는 계속 남아 있다. 첫 패키지의 실패 기록은 보존하고 CORE-06·BUILD-05 및 전체 103개 작업 상태는 올리지 않는다.

**작업 재개 당시 · 2026년 11월 25일:** 사용자 요청에 따라 중지한 작업을 재개했다. [재개 시점 점검](../build/qa-lifecycle-packaging/resume-20261125-v1/report.json)에서 현재 소스 460개, 첫 빌드 이후 변경된 계약·Go 파일 7개와 기존 포함 파일 20개의 보존을 확인했다. 재개 당시에는 레벨 재방문 검증의 수정 초안이 남아 있었고, 실제 앱과 같은 검증 설정의 성공 회귀·새 패키지·같은 내보낸 게임 인수가 필요했다. 후속 소스 수정과 남은 배포 검증은 위 최신 기록을 따른다. 이전 빌드와 두 실패 시도는 그대로 보존한다.

**첫 실제 패키지 인수 당시 · 실행 실패 기록:** [새 패키지의 정적 검증](../build/qa-lifecycle-packaging/package-independent-review-v1.json)은 소스 460개 중 빌드 입력 430개, 세 플랫폼 편집기/템플릿, 서명·파일·포함 바이트 검사를 통과했다. 세 대상의 실제 내보내기와 같은 게임 데이터·Mac 서명도 확인했다. 그러나 [내보낸 Mac 게임의 실제 CPU 실행](../build/qa-lifecycle-packaging/exports-cpu-v2/report.json)은 레벨 왕복의 방문 상태 검사에서 멈췄다. 실제 앱에 있는 `ValidateContext`가 앞선 테스트 호스트에는 빠져 있었고, 실제 검증기가 새 프리팹 실행 상태를 구형 상태로 읽는 경계 문제를 발견했다. 앞선 자동 검사와 정적 빌드 PASS는 보존하되 제품 인수 성공으로 올리지 않는다. 이후 위 11월 25일 기록에서 같은 실제 검증 경로의 소스 수정·대상 회귀를 통과했다. 당시 남아 있던 수정본의 소스 동결·새 패키지·같은 내보내기/왕복 검사는 이후 위 최신 CPU 인수에서 완료했다. 첫 검사 도구의 Windows footer 1바이트 계산 오류는 [별도 감사](../build/qa-lifecycle-packaging/export-driver-footer-review-windows-v2.json)로 수정·구분했으며 제품 실패를 감추지 않는다.

**네이티브 패키징 연결 착수 · 2026년 11월 20일:** [새 기준선](../build/qa-lifecycle-packaging/baseline.json)과 [독립 검토](../build/qa-lifecycle-packaging/baseline-independent-review-v1.json)에 공개 작성 소스 455개·진행 문서 6개를 보존했다. 기존 보호 3,014개와 앞선 작성 QA 998개를 합친 **4,012개**를 보호한다. [일곱 번째 계약](LIFECYCLE-CONTRACT.ko.md#일곱-번째-구현-빌드-입력과-네이티브-게임-배포의-일치)에 따라 실제 Go 소비자의 계약과 생성기·검증기를 연결하고, 별도 물리 사본에서 helper → 세 게임 템플릿 → 편집기를 만든다. 착수 시 Python 도구의 프로젝트 11/엔진 4 값이 Go 소비자 12/5와 어긋나는 문제와 기존 테스트가 같은 낡은 상수끼리만 비교하는 문제를 확인했다. 원본의 포함 파일 20개는 유지한다. 이 착수 시점에는 새 실행 파일·내보낸 게임 검증을 수행하지 않았다. 후속 결과도 공식 배포나 실제 UI/GPU 인수로 표시하지 않는다. CORE-06·BUILD-05와 전체 103개 상태는 그대로다.

실제 Go 소비자 계약을 사용하는 생성·검증 도구와 별도 물리 사본 패키징 도구의 소스 구현을 마쳤다. [계약 도구 검토·검사](../build/qa-lifecycle-packaging/contract-report-v1.json)는 Go 상위 6개/하위 포함 86개와 Python 10개를, [출력·실패 처리 검사](../build/qa-lifecycle-packaging/workflow-author-report-v1.json)는 16개를 통과했다. 독립 리뷰에서 발견한 미추적 포함 파일, viewer·라이선스 대조, 컴파일러 기록, 과거 산출물/현재 소비자 경계와 설명서의 낡은 직접 빌드 안내를 보완했다. 이 도구 검사를 마친 당시에는 세 플랫폼 실빌드·실제 게임 내보내기를 수행하지 않았다. 이후의 정적 빌드 성공과 실제 내보낸 게임의 실행 실패는 위 최신 인수 기록에 구분한다.

**공개 제작·컴파일 소스와 CPU 회귀 마감 · 2026년 11월 20일:** 공개 행동 7·프로젝트/장면 12의 작성 검증, 생성 프리팹·에셋 컴파일, 전역 액터 참조의 레벨 왕복, 양쪽 네이티브 생성 폼·사용처·AI 변경안·저장 연결의 소스 구현과 교차 리뷰를 마쳤다.

[최종 전체 검사](../build/qa-lifecycle-authoring/runs/final-v3/report.json)에서 고정 소스 **455개**의 전체 자동 회귀는 Node **312개**, Go race **857개**, gameplayer **852개**(Go 하위 검사 포함), Python 계약 **4개**와 go vet를 통과했다. 필수 Go 71개·Node 162개·Python 4개의 누락·추가 건너뜀·캐시 결과는 없다. 각 Go 실행의 기존 제외 7개는 실제 자격 증명/Ollama 2개와 네이티브 내보내기 5개다. 개발 소스의 엔진 5와 보존한 엔진 3 템플릿이 달라 내보내기 성공으로 표시하지 않는다. gameplayer의 같은 내보내기 제외는 해당 실행기의 비지원이다.

[AI 회귀](../build/qa-lifecycle-authoring/root-ai-v2/report.json)·[AI 독립 리뷰](../build/qa-lifecycle-authoring/root-ai-independent-review-windows-v1.json), [Go 구현·재현](../build/qa-lifecycle-authoring/mac-go-report-v3.json)·[Go 독립 리뷰](../build/qa-lifecycle-authoring/go-authoring-independent-review-windows-v2.json), [JS 검증·호환성](../build/qa-lifecycle-authoring/js-authoring-report-v2.json)·[JS 독립 리뷰](../build/qa-lifecycle-authoring/js-independent-review-windows-v2.json)를 남겼다. [Mac 전체 컴파일](../build/qa-lifecycle-authoring/macos-build-v1/report.json)·[검증 코어와 독립 재현](../build/qa-lifecycle-authoring/macos-core-independent-review-root-v1.json), [Windows 검사·컴파일](../build/qa-lifecycle-authoring/windows-authoring-report-v2.json)은 실제 UI/GPU 인수와 구별한다.

왕복 검사의 누적 40초 한도를 전체 여정·진행 중단으로 분리하고, 기존 15초 레지스트리 검사는 기준을 유지한 채 다른 검사군과 겹치지 않게 실행했다. 두 실패 기록과 동일 재현은 [코드 리뷰](CODE-REVIEW.ko.md)에 보존했다. [독립 종결 점검](../build/qa-lifecycle-authoring/post-run-review-v3.json)은 원로그·소스·개별 근거·보호 파일을 재대조했다. 실제 GUI/GPU·새 helper/게임 템플릿·최종 내보내기는 남아 **CORE-06과 전체 103개 상태는 86/14/3을 유지한다.**

**공개 제작·컴파일 연결 착수 당시 기록:** [새 기준선](../build/qa-lifecycle-authoring/baseline.json)에 앞선 내부 프로그램 소스 439개와 진행 문서 6개를 별도 사본으로 보존하고, 기존 원본·후보·공식 배포·이전 검증 파일 3,014개를 보호한다. [여섯 번째 계약](LIFECYCLE-CONTRACT.ko.md#여섯-번째-구현-공개-제작-형식과-프리팹-컴파일)은 프로젝트/장면 12·공개 행동 7을 내부 compiled2와 구별하고, 프리팹 생성 입력·nullable actor·정적 배치/동적 원본 컴파일·생성 전용 에셋·전역 참조의 레벨 왕복·폼/AI/저장/배포 경로를 정의한다. 기존 경로에서 생성 전용 정의·에셋 제거와 compiled2 방문을 구형 상태로 읽어 전역 값을 생략하는 연결을 발견해 수정 대상으로 삼았다. 계약 독립 검토와 실제 구현을 진행하며, 아래 439개 전체 회귀는 보존한 이전 내부 프로그램 단계의 결과다. 새 작성 기능이나 배포 완료의 증거로 재사용하지 않는다.

**생성 프리팹의 비공개 실행 문맥 · 소스 구현·교차 리뷰 완료:** 앞선 표시 단계의 431개 소스와 근거를 [새 기준선](../build/qa-lifecycle-programs/baseline.json)에 보존했다. [수명 계약의 다섯 번째 단계](LIFECYCLE-CONTRACT.ko.md#다섯-번째-구현-생성-프리팹의-비공개-실행-문맥)에 따라 생성마다 변수·규칙·함수·신호·타이머를 독립적으로 설치하고, 외부 연결·삭제·활성·레벨 복원을 물리 및 객체 목록 변경과 함께 적용하거나 복구한다. 공개 프로젝트 11·행동 1~6은 유지하며 내부 자료 형식 2·엔진 5로 구별한다.

[자료 형식 14개 검사와 독립 리뷰](../build/qa-lifecycle-programs/format-review-v3/report.json), [실제 물리 실행의 새 21개·기존 25개 검사](../build/qa-lifecycle-programs/runtime-report-windows-v1.json), [Go 자식·호스트 연결 검사](../build/qa-lifecycle-programs/go-targeted-report-v2.json)를 마쳤다. [실행기 독립 리뷰](../build/qa-lifecycle-programs/runtime-independent-review-mac-v2.json)·[통신 독립 리뷰](../build/qa-lifecycle-programs/wire-review-windows-v2.json)·[최종 계약 리뷰](../build/qa-lifecycle-programs/final-plan-review-v1.json)와 [코드 기록](CODE-REVIEW.ko.md#생성-프리팹의-비공개-실행-문맥--소스-검토-완료--2026년-11월-20일)에 발견·수정·재현·한계를 남겼다. 기존 신호 이름 호환성, 부분 방문 복원, 복원 배열의 실행 순서, nullable 부모의 깊이와 포탈·정규화 자료 한도를 보완했다. 프레임 초과 시 잘못된 자료를 게시하지 않고 기존 오류·중지 경로를 따르며 화면·방문 상태 보존을 보장하지 않는다.

[앞선 내부 프로그램 단계의 고정 소스 439개 전체 자동 회귀](../build/qa-lifecycle-programs/runs/final/report.json)는 Node **297개**, Go race **812개**, gameplayer **807개**(Go 하위 검사 포함), Python 계약 **4개**와 go vet를 통과했다. 새 필수 검사의 누락·건너뜀·캐시 결과는 없다. 각 Go 실행의 기존 제외 7개는 실제 자격 증명/Ollama 2개와 내보내기 5개다. race의 내보내기는 개발 소스 엔진 5와 보존한 엔진 3 템플릿의 불일치, gameplayer의 내보내기는 해당 실행기의 비지원으로 건너뛰었다. 이를 새 네이티브 게임 배포 성공으로 표시하지 않는다. 위 개별 검사는 각 보고서에 묶인 입력만 증명하며 이전 표시 단계의 전체 회귀를 새 소스의 결과로 재사용하지 않는다. 공개 생성 폼·프리팹 컴파일러·저장/AI·새 템플릿·배포·실제 GPU는 여전히 후속 범위다.

**장치 복구 소스·자동 검사 마감:** 이전 체크포인트에서 남긴 Mac 장치 재생성·Windows 초기 준비 실패 후 복구를 연결했다. 토큰이 없는 기존 게임도 플레이어 `stop`으로 실제 중지를 확인하며, 복구 후 유휴 `ready`가 게임을 자동 재시작하지 않게 한다. 최초 초기화 실패도 호스트에 연결한 뒤 중지하며, 정상에서 오류로 바뀔 때 새 중지 확인과 오래된 GPU 작업의 완료를 기다린다. 확인할 수 없는 완료를 성공으로 취급하지 않는다. 편집기는 1초 간격으로 재시도하고 플레이어는 R/다시 시작의 명시적 의도를 요구한다.

[같은 소스의 호스트 검사](../build/qa-lifecycle-render/host-closing/recovery-final-v1/report.json)는 자원 준비 13항목·5방문, 기존 감시/변환/시간 동작/프리팹, 새 형식 플레이어 8항목·이전 형식 5항목을 통과했다. 실제 게임 플레이어·작업/엔진 프로세스 검사지만 CPU 피어가 GPU 응답을 대신하며 내보내기 템플릿이나 네이티브 화면의 증거는 아니다. [Mac 최종 증거](../build/qa-lifecycle-render/macos-recovery-report-v1.json)는 복구 CPU 47검사와 두 아키텍처 컴파일·Universal 구조, [Windows 최종 증거](../build/qa-lifecycle-render/windows-recovery-report-v1.json)는 복구 22시나리오·243검사, 준비 상태 507검사·공통 46검사·스냅샷 32개·전이 8개와 x64/ARM64 교차 빌드를 연결한다. [코드 리뷰](CODE-REVIEW.ko.md#그래픽-장치-복구와-게임-플레이어-중지--소스-검토자동-검사-완료--2026년-11월-20일)와 [기획 리뷰](PLAN-REVIEW.ko.md#장치-오류-복구의-제작-흐름--소스안내-대조-완료--2026년-11월-20일)에 발견·조치·재현·실기기 미확인을 기록한다.

[고정 입력 431개의 전체 자동 회귀](../build/qa-lifecycle-render/runs/final/report.json)는 Node **262개**, Go race **749개**, gameplayer **744개**(Go 하위 검사 포함), Python 계약 **4개**와 go vet를 통과했다. 각 Go 실행의 기존 제외 7개는 유지하고 신규 검사 누락·추가 제외·캐시 결과는 없다. race의 내보내기 5개는 보존한 엔진 3 템플릿과 소스 엔진 4의 불일치, gameplayer의 같은 5개는 내보내기 비지원이며 나머지 2개는 실제 자격 증명/Ollama 검사다. [독립 종결 점검](../build/qa-lifecycle-render/post-run-review.json)은 원로그·고정 소스·별도 증거와 원본/후보/공식 파일 보존을 재확인했다. 실제 GUI/GPU·Windows/Intel 실기기·공개 생성·새 템플릿과 내보내기는 미완료다.

**네이티브 연결 소스:** [수명 계약의 네 번째 단계](LIFECYCLE-CONTRACT.ko.md#네-번째-구현-네이티브-자원-준비와-표시)에 따라 장면 4 이상을 원본 카탈로그로 준비하고 GPU 준비 응답 뒤에 엔진을 시작하는 호스트 경로를 추가했다. 형식 1~3의 기존 물리·이동은 종전 경로로 유지한다. 공유 메시와 개별 배치, 환경을 포함한 resident/인스턴스 그리기 각각 600,000정점, 방문 토큰·단조 자원 번호·취소·실패 보존을 양 네이티브 소스에 연결했다. 준비/플레이 중 그래픽 API 변경은 중지 후 하도록 진입점·도움말에 안내한다. CPU 피어를 이용한 실제 호스트/작업/엔진 검사와 네이티브 컴파일·단위 검사, 실제 GPU 인수를 구별한다. 공개 생성 기능·생성 전용 프리팹의 행동 복제·배포까지 완료한 것은 아니다.

CORE-06에 착수했으며 전체 집계는 **대기 86·진행 중 14·구현 후 검증 중 3**이다. [수명 계약](LIFECYCLE-CONTRACT.ko.md)과 [분리 소스 기준](../build/qa-lifecycle-planning/workspace-baseline.json)에 따라 1.14 후보의 제품·QA 387개를 물리적으로 복사한 별도 개발 경로에서 진행한다. 기존 공식 1.13과 1.14 후보를 새 기반의 실행 결과로 표시하지 않는다. 초기 내부 기반 단계에서는 공개 형식을 유지했으며, 현재 작성 개발본은 프로젝트/장면 12·공개 행동 7을 사용한다. 분리 소스의 엔진 통신은 앞선 v4를 거쳐 현재 v5다.

**이전 네이티브 소스 체크포인트:** [Mac CPU·비공개 빌드](../build/qa-lifecycle-render/macos/checkpoint-v3/report.json)와 [Windows CPU·교차 빌드](../build/qa-lifecycle-render/windows-finish-checkpoint-v2.json) 당시 Mac 장치 재생성 미구현과 Windows 최초 준비 실패 후 상태 갱신 누락을 발견했다. 위 후속 구현에서 소스를 보완하고 전체 자동 회귀를 마감했다. 이전 빌드 검증 도구 오류의 실패 기록은 보존하며 이후 CPU/컴파일 성공으로 실제 GPU 복구를 확인했다고 표시하지 않는다.

| 부분 | 현재 구현·설계 | 남은 구현·검증 |
| --- | --- | --- |
| 객체 목록과 참조 | 레지스트리를 실제 simulation과 Cannon, 별도 엔진 프로세스에 연결했다. 생성·자손 삭제·비활성 분리·재활성, 부모 변환과 유효하게 활성인 controller 최대 1개·교체·카메라 유지, 실패 시 본체 회수와 세계 복원을 검사한다. 양쪽 네이티브 작성 폼에 생성·삭제·활성을 연결했다. | 실제 화면 조작과 GPU 표시를 인수해야 한다. 현재 공식 배포 앱에서 생성 버튼을 제공한 상태가 아니다. |
| 통신 경계 | 현재 엔진 v5 Start의 수명 문맥과 방문별 토큰·자원 번호, 전체 registry·pose·camera 및 비공개 인스턴스 상태를 자식/호스트 양쪽에서 검사한다. 실제 프로세스와 구독 교체에서도 동적 객체·죽은 참조를 유지하고 이전 방문 프레임을 거부한다. 네이티브 준비 ACK·취소·시간 초과·실패 응답 경로도 소스에 연결해 자동 검사했다. | 실제 GPU에서 자원 설치·방문별 표시 교체·취소·실패 복원을 검사해야 한다. CPU 피어의 응답은 GPU 준비 완료를 입증하지 않는다. |
| 행동·제작 | nullable actor 변수·지역값·인자·반환, 안전 질의, 생성 결과·event.other와 삭제/비활성 주체의 작업 취소를 연결했다. 공개 행동 7을 내부 자료와 구별해 검증하고 도달 프리팹·입력·함수를 컴파일한다. 공개 저장·되돌리기·양쪽 작성 폼·AI 변경안과 연결했으며, 비공개 변수·규칙·함수·신호·타이머는 인스턴스마다 격리한다. | 실제 UI 인수와 실제 제공자 검증·배포를 마감해야 한다. 모의 AI와 CPU 검사는 실제 사용자 화면이나 제공자 동작의 증거가 아니다. |
| 레벨·배포 | 방문 자료에 registry·로컬 배치·camera·누적 수집 점수와 비공개 상태를 보존한다. 전체 프로젝트 선언을 기준으로 전역 actor 값을 보관하고, 해당 변수를 선언하지 않은 레벨을 거쳐도 참조를 유지한다. 생성 전용 프리팹·에셋·함수의 도달 관계를 배포 자료에 보존한다. | 공개 규칙의 실제 화면 왕복·GPU, 새 템플릿과 세 대상 게임 내보내기를 마감해야 한다. Project 12 HTML 출력은 지원하지 않는다. 물리 운동 전체 보존과 일반 세이브는 별도 후속 범위다. |
| 메시 원본 준비 | 원본 검증을 장면 검증과 공유하고, actor ID와 별도 resource key의 메시 카탈로그·로컬 충돌 범위를 준비한다. 바이트가 같은 geometry만 공유하고 표시 없는 엔티티도 허용한다. 공유 자원/전체 인스턴스의 예산, 생성 전 검사와 공개 프리팹 컴파일 결과의 준비 경로를 연결했다. | 실제 GPU의 비동기 자원 해제·두 묶음 상한·실패 복구와 초기 회전/배율 장면의 시각적 동등성을 검증해야 한다. 새 템플릿으로 내보낸 게임의 통합 인수는 남아 있다. |

첫 리뷰에서 복원 스냅샷 누락을 새 세계 생성으로 처리하던 결함을 수정했다. 또한 A→B→A 뒤 첫 A의 늦은 frame은 같은 논리 참조와 높은 revision을 가질 수 있으므로 매 방문마다 새 수신 토큰을 요구하도록 계약을 보강했다. 엔진 v4 경계의 토큰 검사에 이어 네이티브 준비 ACK·표시 전환도 소스에 연결해 자동 회귀를 통과했으며 실제 GPU 검증은 남아 있다. [독립 계약 리뷰](../build/qa-lifecycle-planning/contract-macos-review.json)와 착수 당시 [실행](../build/qa-lifecycle-planning/runtime-investigation.json)·[Mac](../build/qa-lifecycle-planning/macos-investigation.json)·[Windows 조사](../build/qa-lifecycle-planning/windows-investigation.json)는 당시 조사 근거로 보존한다.

**내부 실행 통합 진행:** [수명 계약의 두 번째 단계](LIFECYCLE-CONTRACT.ko.md#두-번째-구현-내부-실행-세계와-행동메시-준비)에 따라 실제 시뮬레이션 경로를 확장했다. 물리 준비·분리·삭제·복구, 내부 actor 값과 행동·일반 접촉, 메시 카탈로그를 구현했다. controller가 없어도 물리·일반 행동은 계속되며, 교체 시 과거 점프·E 입력을 재생하지 않는다. 수집된 객체를 삭제해도 누적 점수가 줄지 않도록 보존하고 256 상한을 유지한다.

**실제 프로세스 연결 진행:** [수명 계약의 세 번째 단계](LIFECYCLE-CONTRACT.ko.md#세-번째-구현-컴파일된-행동과-실제-엔진-통신)에서 엔진 파이프 v4와 컴파일된 행동 자료 검증을 연결했다. 실제 호스트가 별도 자식을 실행해 생성·대기·충돌·삭제·controller 전환을 처리하고 전체 registry·카메라·약한 참조를 받는다. 구독이 바뀌어도 최신 전체 상태로 복원하고 다른 방문의 frame을 거절한다. [호스트 독립 리뷰](../build/qa-lifecycle-wire/host-runtime-independent-review.json)·[통신 독립 리뷰](../build/qa-lifecycle-wire/wire-runtime-independent-review.json)·[컴파일된 행동 리뷰](../build/qa-lifecycle-wire/compiled-format-independent-review.json)에서 범위를 확인한다.

[앞선 엔진 통신 단계의 전체 회귀](../build/qa-lifecycle-wire/runs/final/report.json)는 Node **251개**, Go race **691개**, gameplayer 태그 **686개**(Go 하위 검사 포함), Python 계약 도구 **4개**와 go vet를 통과했다. 당시 입력 409개에 대한 결과이며 현재 네이티브 표시 개발 소스 전체의 검증 결과가 아니다. 해당 단계의 신규 수명 검사는 모두 실행했다. 기존 자격 증명 저장소·Ollama 2개 외에, 보존한 **엔진 3 게임 템플릿과 새 엔진 4 소스의 불일치로 네이티브 내보내기 5개 검사는 수행하지 못했다.** gameplayer 태그에서는 같은 5개가 원래부터 내보내기 비지원으로 제외된다. 이를 배포 검증 성공으로 세지 않으며 새 템플릿 빌드·실제 내보내기는 후속 작업이다. [마감 기록](../build/qa-lifecycle-wire/closing-report.json)에 소스 409개, 변경 전 사본·이전 근거·공식 배포·후보 보존과 문서 대조를 남긴다.

[Windows 보완 검사](../build/qa-lifecycle-wire/windows-runtime-closing-report.json)에서 같은 소스로 x64·ARM64용 호스트/엔진 테스트 EXE 4개를 교차 컴파일했다. Wine 서버의 로컬 소켓 bind가 `Operation not permitted`로 거절되어 실행 검사 3개는 시작하지 못했다. 원래 실패 기록을 보존했으며 Windows에서 실행한 Go 검사는 **0개**다. 컴파일 성공을 실기기·UI·GPU·게임 배포 검증으로 확대하지 않는다.

[물리 리뷰](../build/qa-lifecycle-world/physics-review.json) · [행동·원본·실제 VM 구현](../build/qa-lifecycle-world/root-development-report.json) · [메시 준비 검증](../build/qa-lifecycle-world/mesh-development-report.json) · [물리·시뮬레이션 독립 리뷰](../build/qa-lifecycle-world/simulation-macos-review.json)를 남겼다. Goja와 실제 Cannon에서 생성·삭제·비활성·controller 교체의 12개 frame, 적·탄환 접촉 후 삭제·아이템 생성·자기삭제 후 흐름 중단을 검사했다. 이 결과를 네이티브 편집기나 배포 게임의 신규 기능 인수로 확대하지 않는다. 공개 제작 형식·GPU·폼·프리팹 비공개 행동·배포 연결이 남아 **CORE-06은 계속 진행 중**이다.

**앞선 내부 실행 통합 단계의 전체 검증:** [최종 자동 검사](../build/qa-lifecycle-world/runs/final-v2/report.json)에서 Node **238개**, Go race **600개**, gameplayer 태그 **590개**와 go vet가 통과했다(Go는 하위 검사 포함). 기존 자격 증명 저장소·Ollama 2개와 gameplayer의 내보내기 비지원 5개만 건너뛰었으며 신규 검사는 모두 실행했다. 첫 실행에서 발견한 기존 테스트 계측과 새 메시 검사의 시간 제한을 보완하고 전체를 다시 확인했다. [코드 리뷰](CODE-REVIEW.ko.md#실행-중-객체-수명--내부-실행-통합-리뷰--2026년-11월-20일)에 원래 실패·수정·같은 재현 결과를 구분한다. [마감 점검](../build/qa-lifecycle-world/closing-report.json)은 최종 분리 입력 402개와 공식 배포·후보 보존, 문서 링크·작업 집계를 대조한다. 새 네이티브 앱이나 배포 게임을 만든 검사는 아니다.

**앞선 레지스트리 기반 검증 기록:** [첫 전체 자동 검사 기록](../build/qa-lifecycle-foundation/automated-report.json)에서 Node 183개, Go race 594개·gameplayer 태그 584개(Go는 하위 검사 포함), go vet가 통과했다. Go race의 자격 증명 저장소·로컬 Ollama 2개는 건너뛰었고, gameplayer에서는 내보내기 비지원에 따른 기존 검사 5개도 건너뛰었다. 신규 객체 수명 검사는 양쪽 Go 실행에서 모두 수행했다. 공통 fixture 4종·32단계·참조 질의 327개와 Goja→Go 294개 스냅샷은 내부 기반 검증이다. 기존 내보내기 회귀 통과를 새 생성 기능의 배포 검증으로 표시하지 않는다.

그 뒤 독립 리뷰에서 Go의 null 참조가 JSON에 없는 공백까지 허용하는 결함을 추가로 수정했다. 원래 실패를 보존하고 JSON 공백만 받도록 고친 뒤 [영향 패키지 후속 검사](../build/qa-lifecycle-foundation/null-fix-regressions.json)에서 enginewire·enginechild의 race/gameplayer 각각 167개(하위 검사 포함), 건너뜀 0개와 vet를 통과했다. 위 전체 검사와 이 후속 검사의 소스 해시는 별도로 기록하며, 변경하지 않은 JS·fixture 근거도 유지한다.

[최종 문서·근거 대조](../build/qa-lifecycle-foundation/closing-report.json)는 원본 제품 249개, 1.14 후보 제품 249개·QA 138개·배포 파일 12개, 공식 1.13 파일 62개의 보존을 확인한다. [Go 구현 리뷰](../build/qa-lifecycle-foundation/windows-implementation-review.json)와 [JS 구현 기록](../build/qa-lifecycle-planning/runtime-foundation-report.json)에는 수정·재검사와 아직 연결하지 않은 범위를 남겼다. 실제 신규 게임 제작·GPU·실기기·내보내기 인수는 후속 작업이다.

### 1.14 프리팹 · 개발 중·미배포

EDIT-03·CORE-03의 후속 구현이다. 정의·인스턴스·명시적 재정의를 분리하고 Go에서 편집·실행 장면을 구성한다. 호스트의 여덟 명령과 일반 편집의 역반영을 연결했으며, 구형 행동의 명시적 변환·외부 참조·안정적인 ID·오래된 초안 거부를 함께 처리한다. [계약](PREFAB-CONTRACT.ko.md) · [제작 안내](PREFAB-GUIDE.ko.md) · [실행 구조 조사](../build/qa-prefab-runtime/architecture-review.json).

아래는 **개발 단계의 진행 기록**이다. 공식 실행 파일·helper·게임 템플릿은 계속 1.13이다. 개발용 v3 호스트와 별도 helper의 검사 결과를 최종 패키지·내보낸 게임·모든 지원 실기기의 검증으로 확대하지 않는다.

| 부분 | 현재 소스와 확인 범위 | 앞으로 구현·검증할 일 |
| --- | --- | --- |
| 데이터·참조·장면 구성 | 형식 11 정의·인스턴스·재정의·외부 연결과 형식 10 배포 데이터 구성, 안정적인 ID·소유권·규칙 순서, 여덟 명령과 요청별 응답을 구현했다. 아래 오류 4건을 수정하고 원래 재현 및 프리팹 race 검사를 통과했다. 격리 후보의 전체 Go 검사와 호스트 회귀를 통과했다. | 지원 실기기·규모별 성능과 후속 중첩/변형 범위는 별도로 남긴다. |
| 일반 편집과 기존 기능 | 펼친 장면 편집을 개별 재정의로 되돌리고 계층·선택 규칙을 캡처한다. 에셋 삭제의 외형 보존, 레벨 복제, 미배치 원본의 공용 함수 사용처, 도착 관문 삭제의 시작점 보정을 확인했다. 새 잘못된 포탈 연결은 보정하지 않고 거부한다. 격리 후보의 기존 행동·변환·에셋·레벨 회귀를 통과했다. | 실제 AI 제공자와 최종 UI의 추가 인수 경로는 별도 검증한다. |
| 실제 호스트·저장·플레이 | v3 파이프 13개 검사에서 같은 레벨의 두 인스턴스 상태 격리, 액터·변수·신호·포탈 연결의 실제 변경과 저장·undo/redo·재시작, 두 레벨의 원본 변경 전파를 통과했다. 함수·대기·보간·비공개 신호·포탈과 제작 원본 복원도 확인했다. 격리 후보의 13종 호스트 회귀와 내보낸 Mac 게임의 왕복·재시작을 통과했다. Windows Wine의 게임 실행도 확인했다. | 공식 게시와 실기기 검증은 별도다. |
| macOS 제작 화면 | 실제 AppKit 폼에서 여덟 명령의 변경, 다섯 자연어 진입, 두 레벨 전파·무변경 응답·오류 후 초안 재시도·자동 저장·되돌리기·재시작을 통과했다. 변수 연결은 다른 값으로 실제 변경 후 복원했다. Apple Silicon Metal/OpenGL의 실제 API·GPU 픽셀과 별도 Universal helper를 확인했다. 후보의 내장 helper와 게임을 Metal/OpenGL에서 확인했고 도움말 원문·예제도 일치했다. | 실제 도움말 메뉴와 일반 종료 세 경로는 컴퓨터 제어 도구의 앱 접근 제한으로 미검증이다. Intel Mac 실행도 남아 있다. |
| Windows 제작 화면 | Win32 폼·별도 x64/ARM64 helper를 만들었다. Wine 실제 폼 → v3 호스트에서 여덟 명령 모두 실제 변경, 네 종류 연결 변경·저장·undo/redo, 두 인스턴스 격리, 재정의·복원·원본 적용·연결 해제·사용 중 삭제·재시작을 통과했다. 자연어 진입 여덟 번의 폼 확인 전 데이터 무변경도 검사했다. 격리 후보에서도 내장 helper의 제작·저장·복원·도움말·정상 종료와 내보낸 게임의 왕복·OpenGL·종료를 확인했다. | 실제 Windows x64/ARM64·Direct3D 11 실행은 남아 있다. Wine 서버 진단 원인은 별도로 확인한다. |
| 설명·호환·배포 준비 | 제작 안내와 두 도움말의 프리팹 15문단, 개발용 작업실 예제를 맞췄다. 실제 1.13의 형식 11 거절·원본 보존과 v3의 형식 10/11 저장을 확인했다. HTML·네이티브 내보내기 데이터 검사에서 형식 10으로 펼치고 미사용 에셋을 제외했다. 도구 기본값은 1.14 build 15·프로젝트 11로 준비했다. 같은 격리 후보의 빌드·전체 자동 검사와 실제 내보내기 여덟 파일을 확인했다. | 남은 Mac UI·실기기 검증과 정식 도움말/예제 정리 후 게시한다. 단위 검사의 가짜 플레이어와 실제 게임 실행 근거는 구분한다. |

이번 단계의 작업 순서는 다음과 같다. 기존 EDIT-03·CORE-03·PROJECT-02·EDIT-05·BUILD-05의 세부 작업이므로 103개 목록에 중복 집계하지 않는다.

1. **개발 검사 완료:** 아래 오류 4건 수정과 원래 재현, 같은 레벨 두 인스턴스 격리, 네 종류 연결 변경·재시작, 두 레벨 원본 전파.
2. **개발 UI 검사 완료:** Mac 두 GPU와 Windows Wine에서 여덟 명령의 실제 변경. 최종 패키지에서도 폼 → 호스트 → 저장·되돌리기 → 플레이와 자연어 진입을 회귀 검사한다.
3. **설명·예제 준비 완료:** [제작 안내](PREFAB-GUIDE.ko.md), 두 도움말, [개발용 작업실](../build/qa-prefab-workshop/Prefabs-Workshop.vibereal.json)을 검토했다. 예제는 별도 경로에 있으며 공식 예제 목록에 게시하지 않았다.
4. **후보 자동 검사 완료:** 1.14 build 15의 helper·호스트·세 템플릿을 별도 경로에 빌드했다. 전체 Go race/vet/gameplayer·Node 163개와 기존 기능/프리팹/호환의 호스트 검사 13종을 통과했다.
5. **내보내기 검사와 남은 게시:** 작업실과 에셋 파생 자료에서 네이티브 세 대상·HTML 총 여덟 파일을 내보내고 Mac 재배치·왕복·재시작을 확인했다. Windows Wine 게임 실행도 확인했다. 실제 메뉴·일반 종료의 미확인 범위를 기록하고 정식 도움말/예제 정리와 공식 게시를 진행한다.
6. **후속 기능:** 중첩·변형 프리팹과 실행 중 생성·삭제는 첫 프리팹 배포와 별도로 남긴다.

**격리 후보 검증 — 공식 미게시:** [후보 빌드·일치 검사](../build/qa-prefab-candidate-build-report.json)는 제품 입력 249개와 QA 입력 138개를 고정해 Mac Universal·Windows x64/ARM64 및 세 게임 템플릿을 맞췄다. 공식 1.13 helper·템플릿·배포물·예제 62개는 유지했다. [전체 자동 검사](../build/qa-prefab-final-automated/report.json)는 Go race·vet·gameplayer, 실제 네이티브 내보내기 단위 검사 무SKIP, 템플릿 계약 4개와 Node 163개를 통과했다. [호스트 회귀 13종](../build/qa-prefab-candidate-pipes/report.json)은 기존 기능과 프리팹·실제 1.13 호환을 같은 후보에서 확인했다. 프로그램 13종과 그 안의 프리팹 검사 13개는 서로 다른 집계다.

[실제 내보내기](../build/qa-prefab-candidate-exports-v2/report.json)에서는 고정 작업실과 별도 공용 모델 파생 자료를 각각 Mac Universal·Windows x64·ARM64·HTML로 내보냈다. 편집 원본 11·revision은 보존하고 게임 데이터 10에는 펼친 객체·연결·실행 순서와 사용 에셋만 담았다. Mac 게임은 제작 저장소를 지운 뒤 다른 위치에서 실행해 두 레벨 왕복·각 인스턴스 상태·재시작·편집 요청 거부와 서명/파일 불변을 확인했다. 첫 검사기의 잘못된 프리팹 요청은 [원인 재현](../build/qa-prefab-candidate-export-diagnostic.json) 후 수정했고 이전 실패 기록은 보존했다. HTML 브라우저 실행과 Windows/ARM64의 실제 실행은 이 보고서 범위가 아니다.

[Mac 후보 검사](../build/qa-prefab-macos/final-release-report.json)는 편집기·내보낸 게임의 Metal/OpenGL 네 경로, 정확한 도움말 15문단과 작업실 설명의 여섯 시나리오를 확인했다. 컴퓨터 제어 도구가 앱 접근을 허용하지 않아 Metal 편집기의 도움말 메뉴·Command+Q, Metal 게임의 창 닫기, OpenGL 게임의 Command+Q 세 경로는 미검증이다. 테스트용 프로세스 정리를 정상 종료 PASS로 세지 않으며 최종 일곱 건 전체 완료로 표시하지 않는다. 후보의 도움말은 아직 개발·미배포 안내를 포함하므로 그대로 정식 게시하지 않는다. 아래 개발 기록과 같은 제품 소스지만, 후보에 포함된 템플릿·실행 파일은 별도로 고정한 결과다.

[Windows 후보 내장 UI](../build/qa-prefab-windows/final-embedded-results-v3/report.json)는 실제 EXE가 추출한 helper에서 생성·원본 수정·외부 연결 배치·형식 11 저장·재시작 복원, 도움말 전체와 정상 종료를 확인했다. 같은 추출 helper의 OpenGL 픽셀 검사는 별도 경로다. [게임 실행 마감](../build/qa-prefab-windows/final-game-closing-report.json)은 Wine x64의 재배치 게임 왕복·개별 상태·재시작·편집 거부, OpenGL과 일반 종료 다섯 경로를 구분한다. 마지막 검증기가 감지한 README·로드맵·두 리뷰 문서의 후속 갱신은 제품 변경과 분리해 정확한 네 파일 전후 해시를 기록하며, 원래 실패 보고서는 보존한다. 후보 제품·동결 QA·공식 파일의 보존을 다시 대조하고 실기기나 ARM64 실행으로 확대하지 않는다.

**오류 4건 수정·동일 재현 통과:** [처음 발견한 독립 리뷰](../build/qa-prefab-runtime/integration-review/report.json)는 실패 당시 기록으로 보존한다. 수정 후 결과는 [입력·포탈 회귀](../build/qa-prefab-fixes/portal-and-strict-report.json), [입력 후보·디코딩 독립 리뷰](../build/qa-prefab-fixes/desktop-independent-review.json), [포탈 독립 재검토](../build/qa-prefab-macos/review/portal-review.json)다. 수정 완료는 EDIT-03 전체 완료나 공식 배포를 뜻하지 않는다.

| 우선 | 발견한 동작 | 수정과 재확인 | 연결 작업 |
| --- | --- | --- | --- |
| P0 | 복원 인덱스 배열의 `null`을 0으로 읽어 첫 재정의를 복원·저장했다. | 원시 배열에서 null·문자·소수·음수 등을 거부한다. 실제 요청 경로에서 프로젝트·자동 저장·이력·revision 보존과 다음 정상 undo/redo를 검사했다. | EDIT-03, PROJECT-02, RUN-01 |
| P0 | `prefabRuleOrders`의 중복 레벨 키를 마지막 값으로 덮었다. | 이스케이프된 같은 이름을 포함해 읽기 단계에서 중복을 거부하고 기존 프로젝트를 보존한다. 원래 실패 재현을 통과했다. | EDIT-03, PROJECT-02 |
| P1 | 일반 레벨의 유효한 `binding:` 신호가 외부 연결 후보에서 빠졌다. | 정의 내부 참조와 실제 레벨 신호 이름을 구별한다. 타입이 있는 신호와 없는 신호의 후보·실제 연결·저장·재열기를 검사했다. | EDIT-03, EDIT-02 |
| P1 | 다른 레벨의 도착 관문 삭제가 프리팹 포탈 입력 때문에 거부됐다. | 이전에 존재하던 관문을 삭제할 때 기존 연결만 그 레벨 시작점으로 보정한다. 입력을 동시에 새 잘못된 관문으로 바꾸면 거부한다. 필수 연결이 가리키는 레벨 삭제는 먼저 재연결하거나 연결 해제 후 참조를 정리하도록 안내하며 원자적으로 거부한다. 일반 편집·프리팹 원본 갱신·AI 변경안·레벨 삭제 경로를 재검사했다. | EDIT-03, WORLD-01 |

이전에 수정한 미배치 원본의 한계값 과잉 거부, 삭제 규칙의 자리 복원, 행동 종류 교체의 잔여 필드, 모호한 외부 신호의 원본 적용도 회귀 범위에 유지한다. Mac 삭제 옵션의 JSON 참/거짓 타입과 Windows 캡처 규칙의 임시 JSON 참조 수명은 서로 다른 플랫폼 담당자가 검토하고 실제 UI 경로로 다시 확인했다. Windows 전체 검사에서 발견한 이전 PASS 잔존 가능성·합법적인 규칙 순서 표현의 기대값·undo 화면 도착 동기화는 검사기를 보정한 사항이며 제품 오류와 구분한다.

개발 근거: [v3 호스트 입력·바이너리](../build/qa-prefab-host-v3-inputs.json) · [파이프 13개 검사](../build/qa-prefab-final-pipe/report.json) · [Windows 전체 실제 UI](../build/qa-prefab-final-pipe/windows/actual-host-report.json) · [파이프·Windows 최종 리뷰](../build/qa-prefab-final-pipe/review.json) · [Mac 실제 UI](../build/qa-prefab-macos/actual-host-report.json) · [Mac helper·소스 대조](../build/qa-prefab-macos/development-report.json) · [실제 1.13 호환](../build/qa-prefab-compatibility/report.json) · [예제 검사](../build/qa-prefab-workshop/report.json) · [설명서·예제 리뷰](../build/qa-prefab-workshop/review.json).

v3 파이프와 UI는 보고서에 고정한 개발 호스트를 사용한다. v2 예제 검사는 당시 범위이며, 위 최종 후보에서 다시 확인했다. 이전 [v2 파이프](../build/qa-prefab-pipe/report.json)·[Windows 초기 연결](../build/qa-prefab-windows/actual-host-report.json)·[초기 코어](../build/qa-prefab-runtime/core-report.json)는 당시 결과다. 실제 Windows x64/ARM64·Intel Mac·최소 OS/GPU·Direct3D 11·실제 AI 제공자·공증/게시자 서명은 아직 확인하지 않았다.


### 1.13 대기·취소·보간 · 구현·배포 결과

이 부분은 CORE-03·WORLD-01·RUN-03의 세부 구현이며 **103개 작업에 중복 집계하지 않는다.** [시간 동작 계약](TIMELINE-CONTRACT.ko.md)에 따라 소스·helper·호스트·세 게임 템플릿을 **1.13.0 build 14·프로젝트 10·행동 6·카탈로그 6·수식 메타데이터 4**로 맞추고 [공식 게시](../build/qa-timeline-release-publication-report.json)했다. UI 통신 1·엔진/작업 통신 3·메시 2·템플릿 계약 2는 유지한다. 이전 공식 1.12와 예제는 백업·과거 기록으로 보존한다.

| 세부 범위 | 구현·확인한 동작 | 남은 범위 또는 제약 |
| --- | --- | --- |
| 기다리기와 함수 재개 | 규칙/분기/레벨·공용 함수에서 호출 스택·인자·지역값·발생 당시 이벤트를 보존해 대기하고 반환 결과를 한 번 적용. 다른 규칙과 플레이는 계속 | 기간 0~600초·기본 1초. 0초 대기는 다음 틱, 0초 보간은 즉시. 일시 정지 중 시뮬레이션 시간은 멈춤 |
| 이름 작업의 시작·교체·취소 | 현재 레벨 방문·소유 액터·정확한 이름이 작업 키. 같은 키 재시작은 기존 흐름 전체 교체, 없는 키 취소는 무효과, 자기 취소/재시작은 현재 흐름 종료 | 작업 시작은 결과 없는 함수만 사용. 이름은 공백만이 아닌 1~80자. 익명 대기 흐름은 이름으로 개별 취소하지 못함 |
| 로컬 위치·회전 보간 | 제작 로컬 위치/XYZ Euler 각도를 linear/easeIn/easeOut/easeInOut으로 보간. 위치·회전 별도 채널이며 같은 채널의 새 보간/즉시 행동은 이전 흐름 전체 취소 | controller 없이 body/collider가 없거나 static인 tree/rock/lamp/platform/gate/entity만 허용. 350→10도는 −340도 방향. 월드 보간·힘 제어·키네마틱 이동 발판은 아님 |
| 실행 예산과 오류 | 대기·이름 작업의 보관 기록 합계 128개, 동시 보간 128개, 틱당 2,048 공유 예산과 호출/블록 깊이 8. 잘못된 새 동작은 기존 작업을 먼저 취소하지 않음 | 한도 초과·실행 오류는 원인을 표시하고 플레이 중단. 제작자용 작업 디버거는 DEBUG-01~02 |
| 저장·검증·AI 변경안 | 최소 형식 10 탐색, 공용 정의만 승격·기존 형식 보존·저장/복원·원자 거부·undo/redo·모의 제공자 검사. 기존 조회 속성은 58개 유지 | 새 tween 조건은 여섯 번째 인자 조건이며 다른 기능을 보장하지 않음. 공용 정의만 새 문법이면 호출 장면 8/행동 4 유지 가능. 실제 AI 제공자 생성은 미확인 |
| 두 OS의 제작 화면 | macOS 레벨 → 레벨 행동·변수…, Windows 편집 → 게임 행동…의 기존 행동 트리에서 제작. 새 행동·기간·대상 제약과 잘못된 초안 보존, 기존 폼·통신 회귀 확인 | Wine 검사는 실물 Windows 기기 검사가 아님. 실제 Windows·Intel Mac·최소 OS·IME·접근성·다중 모니터는 별도 검증 |
| 레벨 이동·재시작 | 이탈·종료·재시작·승패·오류는 대기/작업/보간 취소. 재방문은 적용된 기존 상태만 복원하며 시작/타이머는 새로 시작. 다른 레벨의 같은 ID에 이전 작업이 적용되지 않음 | 진행 중 프레임·예약·목표는 제작 파일이나 재방문 상태에 저장하지 않음. 앱 종료 후 이어 하기는 PROJECT-04 |
| 문서·예제·배포 | 양 도움말의 시간 동작 안내 15문단, 기술 계약·독립 리뷰·검증 기록, Timeline-Lab과 총 6예제×3대상=18개 네이티브 게임 제공 | 프리팹·컬렉션·게임 UI·오디오·세이브·물리 제어와 미확인 환경은 계속 남음 |

**최종 후보와 자동 검사:** [후보 빌드](../build/qa-timeline-candidate-build-report.json)는 제품 입력 223개·QA 입력 122개와 소스용 helper·내장 UI·세 템플릿·최종 호스트를 고정했다. [최종 자동 검사](../build/qa-timeline-final-automated-resumed/report.json)는 Node 163개·전체 Go race/vet/gameplayer와 템플릿 준비 뒤 이전에 건너뛴 다섯 내보내기 세부 검사를 포함한다. [실제 호스트 파이프 11종](../build/qa-timeline-final-pipes-complete/report.json)은 저장·행동·수식·레벨/공용 함수·속성·시간 동작·복구·호환성을 검사했다. 1.12는 형식 10을 원본 변경 없이 거부한다.

**내보낸 게임과 예제:** [시간 동작 내보내기](../build/qa-timeline-runtime/final-export/timeline-export-report.json)의 5개 파일·재배치 Mac 3개 시나리오와 [기존 형식 회귀](../build/qa-timeline-legacy-export-resumed/report.json)의 17개 파일·Mac 9개 시나리오를 확인했다. 총 22개 내보내기와 12개 Mac 실행 시나리오다. Windows 산출물 검사는 PE/포함 데이터 대조이며 이 보고서로 Windows 실행을 주장하지 않는다. [6예제 18개 준비](../build/qa-timeline-example-candidates/report.json)와 [게시 기록](../build/qa-timeline-examples-publication-report.json)은 제작 JSON 6개의 형식 3/6/7/8/9/10 보존과 같은 플레이어·템플릿·데이터를 대조한다. 기존 게임 15개는 백업하고 Timeline 게임 3개를 추가했다.

**네이티브 실행:** [Mac 최종 7건](../build/qa-timeline-macos/final-release-report.json)은 Apple Silicon에서 편집기/게임 Metal·OpenGL, 실제 도움말 메뉴의 전체 원문과 시간 동작 15문단, 편집기 Command+Q, Metal 게임 창 닫기와 OpenGL 게임 Command+Q를 확인했다. 창 닫기를 관찰하지 못해 Command+Q로 끝낸 앞선 Metal 시도는 창 닫기 성공과 전체 화면 검증에서 제외했다. [Windows 최종 기록](../build/qa-timeline-windows/final-release-report.json)은 x64 Wine의 실제 내장 UI·게임 파이프·정상 종료·OpenGL 범위를 구분한다. 실제 Windows x64/ARM64·Intel Mac·최소 OS·Direct3D 11·장기 사용·반복 전체 화면 전환·IME·접근성·다중 모니터·실제 AI 제공자와 공증/게시자 서명은 미확인 또는 미완료다.

**개발 과정과 리뷰 보존:** 2026년 11월 20일 사용자 요청으로 [중단 지점](../build/qa-timeline-paused-status.json)에서 [후보·원본 보존을 확인하고 재개](../build/qa-timeline-resume-report.json)했다. 같은 바이트와 로그 SHA를 대조한 성공만 재사용하고 중단·실패한 시도는 성공 집계에서 제외했다. [개발 핵심 검사](../build/qa-timeline-core/report.json)·[런타임 검사](../build/qa-timeline-runtime/report.json)·[Mac 폼 QA](../build/qa-timeline-macos/qa-report.json)·[Wine 폼 QA](../build/qa-timeline-windows/qa-report.json)·[개발 문서 점검](../build/qa-timeline-docs-report.json)은 당시 범위로 보존한다. 이름 판정·잘못된 초안 보존 등 발견 사항과 재검증, 코드/기획 독립 리뷰는 [코드 리뷰](CODE-REVIEW.ko.md)·[기획 리뷰](PLAN-REVIEW.ko.md)·[배포 검증](VERIFICATION.ko.md)을 따른다. 개발 때 구형 템플릿으로 건너뛴 검사는 그 시점의 성공으로 소급하지 않는다.

**문서 점검:** [독립 리뷰](../build/qa-timeline-docs-staged/independent-review.json)와 [최종 일치 검사](../build/qa-timeline-final-docs-report.json)에서 작업 ID·상태·목차·로컬 링크와 현재 배포/예제를 대조했다. 남은 103개 작업의 상태와 범위는 유지하며, 이번 세부 기능 배포를 전체 로드맵 완료로 집계하지 않는다.

### 1.12 액터 속성 조회 · 구현·배포 결과

- **구현:** [속성 조회 계약](PROPERTY-QUERY-CONTRACT.ko.md)의 58개 ID·타입·좌표계·단위와 actor 인자의 `requires` 조건을 Go/JS·카탈로그·AI 변경안 스키마·양 OS 값/인자 폼에 연결했다. 공용 정의만 새 문법일 때 프로젝트 9와 호출 레벨 8·행동 4를 분리한다. 신규 레벨 문법은 행동 5·장면 9다.
- **런타임 검사:** [Node 보고서](../build/qa-properties-runtime/report.json)의 전체 133개가 통과했다. 현재 최종 행렬·shear/Euler·정적/동적 본체·물리 중심 속도·같은 틱 이동/표시/충돌·수집 숨김·단락 평가·예산·행렬 캐시·같은 ID의 다른 레벨·왕복/재시작을 검사했다. [속성 실험실](../examples/Property-Lab.vibereal.json)과 Mac/Windows x64/ARM64 게임을 [예제 목록](../README.md#네이티브-게임-배포)에 게시했다.
- **Go 검사:** [최종 자동 검사](../build/qa-properties-final-automated-report.json)의 전체 Go race·vet·gameplayer, 템플릿 생성/검증 계약 3개 테스트군이 통과했다. Go/JS 58개 ID·타입·필요 기능 대조, 엄격한 AST·타입/조건·깊이/노드, 프로젝트 8 거부·9 저장/자동 저장·원자 거부·undo/redo·모의 AI 변경안/재시도를 포함한다. 새 형식 9 템플릿을 포함한 세 대상 네이티브 내보내기 단위 검사도 skip 없이 통과했다.
- **호스트 개발 검사:** [실제 파이프 보고서](../build/qa-properties-runtime/pipe-report.json)는 저장/자동 저장·실행 취소/다시 실행·22개 원자 거부·3개 실행 오류 후 복구, 두 레벨 왕복·재시작과 실제 1.11의 새 형식 거부를 확인했다. 네이티브 UI·GPU·외부 제공자·내보낸 게임 검사는 이 보고서에 포함하지 않는다.
- **네이티브 개발 검사:** [Mac QA 보고서](../build/qa-properties-macos/qa-report.json)의 실제 AppKit 값/인자 폼·기존 4개 폼 회귀·통신 43건·전체 편집기와 QA helper의 Metal/OpenGL 검사가 통과했다. [Windows QA 보고서](../build/qa-properties-windows/windows-properties-report.json)는 Wine에서 실제 Win32 값/인자 폼·O2 전체 편집기→호스트→엔진·기존 편집기 3개 회귀·통신 50건을 확인했다. 이는 당시 개발 QA의 범위이며 공식 1.12 게시를 의미하지 않는다. 이후 최종 후보와 내보낸 게임의 결과는 아래 후보 검사 기록을 따른다.
- **리뷰:** Go/JS 작성자가 서로 실제 검증·저장·실행 경로를 독립 검토했다. Mac의 생략된 `requiresCollision:false` 추가 문제를 수정해 무편집 보존을 재검사했다. 개발 예제의 activeLevelId 누락과 테스트의 JSON 공백/빈 에셋 직렬화 가정도 수정했다. 발견 및 후속 검증은 [코드 리뷰](CODE-REVIEW.ko.md)에 기록한다.
- **후보·게임 검사:** [후보 빌드](../build/qa-properties-candidate-build-report.json)에서 219개 제품 입력과 1.12 helper·템플릿·호스트의 일치를 확인했다. [내보내기 회귀](../build/qa-properties-export-regression-report.json)는 새 형식 9와 기존 8/7/6의 17개 산출물·9개 재배치 Mac 게임 시나리오를 통과했다. 템플릿 9 준비 전 정적 리뷰만 했던 속성 내보내기 검사도 이제 실제 후보로 실행했다.
- **후보 후속 검사:** [호스트 파이프 10종](../build/qa-properties-final-pipes/report.json)과 [Windows 최종 후보](../build/qa-properties-windows/final-release-report.json)의 실제 내장 UI·게임·도움말·정상 종료·OpenGL 검사가 통과했다. [예제 15개](../build/qa-properties-final-examples-report.json)는 원본 JSON 5개를 보존하고 같은 1.12 템플릿으로 게시했다. 이전 게임 12개는 별도 백업에 남겼다.
- **최종 Mac:** [최종 보고서](../build/qa-properties-macos/final-release-report.json)에 편집기/게임 Metal·OpenGL, 실제 1.12 도움말 메뉴·전체 원문/속성 13문단과 편집기 일반 종료, 게임 창 닫기·Command+Q까지 총 7건이 exit 0으로 통과했다. 실제 실행은 Apple Silicon이다. 관찰 도구/검사 제한 시간을 넘긴 이전 2개 시도는 성공 집계에서 제외했다. 전체 화면 반복 전환의 신뢰성을 이 검사로 보장하지 않는다.
- **공식 게시:** [게시 보고서](../build/qa-properties-release-publication-report.json)에서 후보 전체 파일 집합·바이트/권한, 실제 검사 대상 해시, 219개 제품 입력과 내장 helper·템플릿·서명을 대조했다. 이전 1.11 전체를 보존하며 교체 후 검증 실패의 복원 경로도 독립 검토했다. [최종 문서 대조](../build/qa-properties-docs-report.json)에서 설명서·소스·실행 파일·예제 연결을 검사한다.
- **남은 범위:** 실제 Windows x64/ARM64·Intel Mac·최소 OS·Direct3D 11·IME·접근성·다중 모니터·장기/전체 화면 전환, 실제 AI 제공자와 공증/게시자 서명 등이다. CORE-03·PHYS-03의 프리팹·대기·취소·보간·힘/충격량/속도 쓰기·컨트롤러 확장은 별도 작업으로 유지한다. 작은 기능의 배포를 해당 행 전체 완료로 처리하지 않는다.

### 1.11 프로젝트 공용 함수 · 패키징·실행 검증

[공용 함수 계약](PROJECT-FUNCTION-CONTRACT.ko.md)에 따라 프로젝트 중앙 `projectFunctions`와 명시적 호출 범위, 현재 레벨 행동과 공용 목록의 원자 적용, 전체 레벨 참조 검사·수정 번호·저장된 사용처를 연결했다. 기존 레벨 함수와 같은 ID를 사용해도 범위를 구별하며, 공용 함수는 인자·호출별 지역값·공용 호출을 사용한다. 정의의 재사용과 실행 중 상태의 공유는 다르다. 공용 상태·레벨 신호/목적지 바인딩, 프리팹 행동 공유와 실행 중 속성 조회는 남아 있다.

| 경로 | 현재 확인한 것 | 남은 범위 |
| --- | --- | --- |
| 저장·호환성·적용 | Go의 중앙 저장·형식 8 필수 배열·빈 초안 무승격, 전체 레벨 오류 시 원본/자동 저장/이력 보존, revision·undo/redo·사용처 검사. 전체 Go race·vet·gameplayer PASS | 마이그레이션 자료 확대·미확인 실기기 |
| JS 실행 | 공용·레벨 ID 분리, 명시 인자·독립 지역값, 공통 호출/틱 예산·terminal 동작, HTML/worker/로컬 명령의 별도 문맥. Node 119개 PASS | 최종 HTML의 실제 브라우저/Worker 실행. Node의 조정기 검사는 이를 대신하지 않음 |
| 최종 호스트 | [파이프 9개 검사](../build/qa-project-functions-final-pipes/report.json) PASS: 공용/기존 함수·수식·행동·변환·에셋·레벨·일반 IPC·통신 장애. 두 레벨 왕복·중앙 수정·저장/재개·undo/redo·stale 거부·실제 1.10의 형식 8 거부와 원본 보존 포함 | 장기·큰 프로젝트·미확인 OS |
| Mac 편집기/게임 | 실제 AppKit 폼·경계·원래 logic 부재/공용만 저장·새 revision ack 회귀 PASS. [최종 후보 7건](../build/qa-project-functions-macos/final-release-report.json): 편집기와 내보낸 게임 Metal/OpenGL·실제 1.11 도움말·일반 종료. 양 CPU UI 파일 섹션·엄격 서명·게임 초기값 보존 확인 | 실제 실행은 Apple Silicon. Intel Mac·최소 macOS 12 실기기는 미확인 |
| Windows 편집기/게임 | 최종 Windows 호스트가 자신의 내장 UI를 실행한 공용 함수 Manager·엔진 연결, 정확한 도움말, 재배치 게임 파이프·왕복·읽기 전용·원본 보존, 실제 호스트 일반 종료 5경로와 게임 OpenGL PASS. [최종 보고서](../build/qa-project-functions-windows/final-release-report.json) | Windows x64 Wine 실행이며 실제 Windows x64/ARM64·D3D11·IME/접근성/다중 모니터는 미확인 |
| AI 변경안 | 별도 library/usage와 행동 4 schema. 모의 OpenAI/Ollama의 현재+공용 변경·다른 레벨 오류 재시도·한 commit/undo/redo·테마만 변경 시 보존. 새 3개 검사군/제공자 6경로 일반·race PASS | 실제 제공자 생성·취소·오류 확인. 모의 성공을 실제 모델 성공으로 표시하지 않음 |
| 공통 용량 경계 | 공용 32/33·UTF-8 512 KiB 정확 경계/+1, scene+library 3 MiB와 메타데이터를 포함한 적용 요청 3 MiB 검사. `<>&`·U+2028/2029를 포함한 공통 자료, strict UTF-8·중복 키·surrogate·수치 표기/정밀도 보존을 같은 재현으로 재검사 | 큰 프로젝트의 총 메모리·성능 예산 |
| 최종 게임·예제 | [형식 8 공용 함수](../build/qa-project-functions-final-export/project-functions-export-report.json)·[기존 형식 7 함수](../build/qa-project-functions-legacy-functions-export/functions-export-report.json)·[형식 6 수식](../build/qa-project-functions-legacy-expression-export/expressions-export-report.json) 내보내기 PASS. 세 대상 데이터/CPU와 재배치 Mac 게임의 실제 실행·서명·배포 초기값 불변을 확인. 네 예제의 [12개 게임 파일](../README.md#네이티브-게임-배포)을 1.11 플레이어로 갱신 | 실제 Windows x64/ARM64·Intel Mac의 실행 |
| 배포 일치·도움말 | 1.11.0 build 12, 프로젝트 8·행동 4·카탈로그 4·메시 2·UI 1·엔진 3·템플릿 계약 2. [후보 일치 검사](../build/qa-project-functions-candidate-verify.log)와 [공식 게시 대조](../build/qa-project-functions-release-publication-report.json)에서 helper·호스트·템플릿·파일/체크섬/권한을 확인. 양 설명서의 공용 12문단과 실제 앱 내장 원문 일치 | 공증·게시자 서명·재현 가능한 빌드·의존성 목록 자동화 |

전체 103개 작업과 CORE-03의 `진행 중` 상태는 유지한다. 이번 배포는 공용 함수의 제작·저장·실행 경로를 추가한 것이며 프리팹·속성 조회·자료 구조·함수 디버거 또는 모든 지원 장치 검증을 완료한 것은 아니다. 새 revision이 없는 과거 state를 성공으로 인정하던 문제, 원래 logic이 없는 파일의 빈 초안 승격, 잘못된 scope의 자동 정규화와 UTF-8/숫자 예산 차이는 독립 리뷰 뒤 같은 경로로 수정·검사했다. 최종 검증 대상과 공개 산출물의 일치는 위 게시 기록으로 연결한다.

### 1.10 동적 행동과 재사용 함수 · 당시 패키징·실행 기록

**helper·호스트·세 게임 템플릿을 1.10/형식 7로 동기화했다.** [함수 계약](FUNCTION-CONTRACT.ko.md)에 따라 구현했으며 CORE-03 전체 완료와 구분한다. 아래에는 1.10 당시 패키지로 확인한 경로와 그때 남은 환경을 기록한다. 현재 제공 범위는 [1.13 기록](#113-대기취소보간--구현배포-결과)을 따른다.

| 경로 | 현재 확인한 것 | 남은 범위 |
| --- | --- | --- |
| 저장·검증·실행 | Go/JS 동적 속성·actor 인자·함수·local·분기·반환·호출 예산 구현. 독립 리뷰, Node 108개, 전체 Go race·vet·gameplayer, 템플릿 계약 3개 테스트군 PASS. 새 템플릿을 포함한 race 검사에서 세 대상 내보내기도 skip 없이 PASS | 실제 제공자·미확인 장치, 후속 공유/자료 구조/디버거 |
| 최종 호스트 파이프 | 함수·기존 행동·수식·변환·에셋·레벨·일반 IPC 7개 통합검사 PASS. 저장/자동 저장·undo/redo·왕복·오류 복구, 실제 1.9의 형식 7 거부·원본 보존 확인. 일반 IPC의 첫 ps 차단은 권한을 갖춘 같은 검사로 재확인 | 장기·큰 프로젝트·미확인 OS. 샌드박스 검사 환경 오류와 제품 오류를 구분 |
| Mac 편집기 | 실제 AppKit에서 함수 신규 작성·타입/참조·32/8/128/깊이/Unicode 경계와 기존 폼·전체 Studio/GPU·통신/종료 회귀 PASS. QA Universal helper의 소스 일치·양 CPU·서명과 O2 양 GPU 연결 확인. 최종 편집기/게임 Metal·OpenGL·정상 종료와 실제 1.10 도움말 총 7건 PASS | Intel Mac·최소 OS 실기기 |
| Windows 편집기/게임 | 최종 Windows 호스트+O2 helper의 함수 Manager·엔진, 정확한 도움말, Workshop 게임 함수·왕복·재시작·읽기 전용·원본 보존, 실제 호스트가 연 UI 정상 종료 5건과 게임 OpenGL PASS. Win32 통신 50건·독립 리뷰 확인 | 실제 Windows x64/ARM64·D3D11·IME/접근성/다중 모니터. Manager의 Wine 서버 진단 1회 원인 미확정, 다른 종료/게임 검사에는 없었음 |
| AI 변경안 | 새 함수 형식 스키마·최종 검증·모의 OpenAI 정상 응답·Ollama 검증 실패 후 재시도 PASS | 실제 제공자·모델 생성/취소/오류 확인. 모의 성공은 실제 모델 성공이 아님 |
| 최종 게임 배포 | [함수 내보내기](../build/qa-functions-final-export/functions-export-report.json)와 [기존 수식 내보내기](../build/qa-functions-expression-export/expressions-export-report.json) PASS. 세 대상 데이터·PE, Mac 재배치 게임의 함수/오류 복구/왕복/재시작·전체 번들 파일 불변·엄격 서명 확인. 예제 9개 게시·원본 JSON 보존·최종 문서 대조 확인 | 실제 Windows x64/ARM64·Intel Mac 실행 |
| 배포 일치·도움말 | [배포 일치 검사](../build/qa-functions-release-verify.log)로 1.10.0 build 11, 계약 2/프로젝트 7/메시 2/UI 1/엔진 2, CPU·체크섬·서명·내장 UI/템플릿 일치 확인. 실제 앱/웹 설명서에 같은 10개 함수 안내를 넣고 독립 대조 | 공증·게시자 서명·재현 가능한 빌드. 최종 Mac 앱 도움말은 확인 완료 |

초기 개발 단계의 형식 7 호스트와 형식 6 helper·템플릿 불일치는 해소했다. 당시 기본 소스 빌드와 1.10 패키지는 같은 계약을 사용했으며 함수 예제의 실제 내보내기와 게임 실행을 확인했다. 이전 1.9는 형식 6 기준이며 구버전 거부 검사 자료로 보존한다.

1.11 공용 함수 구현 뒤에도 다음은 남는다.

- **CORE-03·EDIT-03:** 레벨 함수와 프로젝트 공용 함수의 중앙 수정 전파는 제공한다. 액터/컴포넌트 구성까지 함께 재사용하는 프리팹 행동 공유·변형·수정 전파는 별도 작업이다.
- **CORE-03·PHYS-03:** 1.11 배포에는 계산한 값으로 위치·회전 등을 바꾸는 행동이 있지만 실행 중 위치·회전·속도를 읽는 값 노드는 없다. 1.12에서 타입 있는 속성 조회와 로컬/월드 좌표·읽기 시점 계약을 구현·배포했다. 후속 힘·충격량·속도 쓰기와 프리팹 행동 공유도 별도 작업이다.
- **CORE-04:** 행동 형식 8은 descriptor가 있는 array/map/record 변수의 초기값·같은 descriptor 대입·체크포인트 검증, descriptor 기반 array/map 수식의 `length`·primitive/nested `get`, primitive array `append`/`removeAt`·`contains`·`sort`·snapshot `forEach`, map `put`/`delete`·`hasKey`를 지원한다. map와 nested array/map 원소 순회도 Go/JS/runtime에서 연결했다. AI structured output은 primitive-leaf array/map 선언과 연산 9종·`forEach`뿐 아니라 composite array/map/record 변수와 함수 지역값의 bounded JSON initial도 생성한다. [AI 복합 변수 schema·decode 근거](verification/core04-ai-composite-variable-schema-linux-20261205/summary.json). Native action `forEach`와 collection expression 입력 9종도 양 플랫폼 source에 연결했고 Linux portable C++/source 검사를 통과했다. `get`의 nested composite 결과는 정확히 같은 `typeSchema`에만 대입하며 mutations는 현재 runtime과 맞춰 primitive leaf 범위다. [native 수식 검증](verification/core04-native-collection-expressions-linux-20261205/summary.json). 상태 머신 구현과 native Mac/Windows build·GUI/GPU 인수는 남는다. AppKit/Win32 빌드·GUI/GPU 인수는 Xcode/MinGW와 실제 플랫폼에서 확인해야 한다.
- **DEBUG-01~02:** 함수 호출 스택·인자·지역값·분기·반환의 시각적 검사와 중단·한 단계 실행이 필요하다. 임시 호출 상태는 현재 저장/재방문 스냅샷이나 변수 창에 표시하지 않는다.
- **DOC-01~03·QA-02:** 1.11의 공용 범위·사용처·원자 적용·초안 수명과 기존 함수의 문구 한도·틱 종료 정책은 양 OS 화면·실제 앱 도움말·설명서와 대조했다. 후속 기능마다 이 일치를 유지하고, 처음 게임을 완성하는 안내·검색·미확인 실기기 회귀를 확장해야 한다.

### 1.8 통신 보호 · RUN-01 구현·배포 결과

- **구현한 범위:** UI 프로토콜 1·엔진/작업 프로토콜 2, 엄격한 메시지 검증, 유한한 송수신 큐·시간 제한·heartbeat, 입력 순서 보존, 종료 시 작업 취소·자식 회수, 연결 오류를 남기는 화면, 정상 종료 때 UI가 호스트 EOF까지 읽는 처리다. 템플릿 계약 2는 프로젝트 5·메시 2와 함께 UI·엔진 프로토콜 버전을 검사한다.
- **확인한 범위:** 최종 호스트 장애 16건, 전체 Go race·vet·gameplayer 검사, Node 79개, 템플릿 계약 검사와 기존 저장·에셋·변환·행동·레벨 회귀가 통과했다. Mac은 개발 단계 파이프 43건·종료 12건에 이어 최종 편집기/게임 Metal·OpenGL·일반 종료 8건을 확인했다. Windows Wine에서는 Win32 통신 48건의 한 번의 전체 실행, 최종 O2 오류 화면 2건·행동 UI, 실제 최종 호스트가 UI를 여는 종료 5건과 내보낸 게임의 플레이·OpenGL을 확인했다. 실제 Windows 하드웨어 실행을 의미하지 않는다.
- **수정 후 다시 확인한 문제:** 가득 찬 출력 큐가 오류 원인을 숨기는 문제, 초기 작업이 통신 감시를 막는 문제, 끊긴 stdout의 SIGPIPE가 자식 정리를 건너뛰는 문제, Windows의 I/O 시작 직전 취소 경합, 정상 종료 시 UI가 너무 일찍 닫혀 호스트 출력이 실패하는 문제를 보완하고 같은 재현으로 확인했다. 테스트의 Wine Unix 파이프/Win32 파이프 차이·중계 종료 순서·종료 중 검증 공백도 제품 동작과 구분해 수정·검사했다.
- **배포 일치:** 모든 최종 helper·호스트·플레이어 템플릿을 같은 계약으로 다시 만들었다. 내장 `capabilities.json`은 계약 2이며 desktop 1/engine 2 요구와 맞는다. 소스·바이트·체크섬·서명 대조, 세 대상 내보내기, 실제 Mac/Wine 게임 실행과 두 섬의 관문 예제 갱신을 완료했다. 프로젝트 5·메시 2와 기존 제작 파일 호환성을 유지한다.

개발·최종 실행 결과는 [1.8 검증 기록](VERIFICATION.ko.md), [Mac 최종 보고서](../build/qa-transport-macos/final-release-report.json), [Windows 통신 보고서](../build/qa-transform-windows/transport-report.json)에 연결한다. 검사 코드가 존재하는 것과 최종 배포본으로 통과한 것은 구분한다. 실제 Windows x64·Windows ARM64·Intel Mac, 실제 Windows D3D11·IME·접근성·다중 모니터는 계속 QA-01의 미확인 범위다.

[제공 범위와 한도 표](#113-제공-범위와-제약)는 현재 공식 1.13 기준이다. 버전별 과거 검증 기록의 수치와 현재 한도를 구분한다. 1.6 변환의 기본값·좌표 한도·계층 깊이·물리 정책은 [사용 설명서](../web/manual.html#transforms)와 [형식 4 규약](IPC.ko.md#트랜스폼-형식-4)을 따른다. 정적·시각 자식은 실행 중 부모를 따르지만 플레이어·추적 액터·동적 강체는 초기 배치 후 독립적으로 움직인다. 1.7에는 원격 AI의 변환·컴포넌트·행동 변경안 형식도 추가됐으며 새 스키마의 실제 제공자 호출 검증은 남아 있다. 코드·기획 검토와 실행 환경별 결과는 [코드 리뷰](CODE-REVIEW.ko.md), [기획 리뷰](PLAN-REVIEW.ko.md), [배포 검증](VERIFICATION.ko.md)에 연결한다.

**1.6에서 구현·확인한 세부 범위** — 아래 체크는 개별 작업의 결과이며 해당 영역 전체가 완료됐다는 뜻은 아니다.

- [x] 회전·축별 크기·부모 참조를 저장하고 전체 합성 행렬을 네이티브 화면과 플레이에 전달한다.
- [x] 부모의 비균일 크기와 자식 회전이 만드는 기울어짐을 보존하고, 움직이는 부모 아래 정적 자식의 상자 충돌체를 갱신한다.
- [x] 두 OS의 변환 편집, 기본값 적용 시 이전 형식 보존, 순환·누락 참조 거부, 실행 취소·다시 실행을 확인했다.
- [x] 형식 1·2·3의 읽기와 형식 4 저장, 알 수 없는 필드·중복 키·잘못된 대소문자·null 거부, 실패 시 원본 보존을 검사했다.
- [x] 플레이의 계산 행렬과 방문 정보를 제작 파일에 저장하지 않도록 경계를 구분했다.
- [x] Mac Universal·Windows x64·ARM64 게임을 내보냈다. Mac 실제 실행과 Windows x64 Wine 실행에서 변환을 확인했다. ARM64는 교차 빌드·데이터·포함 리소스 검사 범위다.
- [x] 이후 1.7에서 일반 엔티티·컴포넌트 편집·AI 변환 변경안 계약과 형식 5 배포 경로를 추가했다. 당시 남은 계층 아웃라이너는 이후 PR #69에서 브라우저/Linux로 구현·병합했다. 새 스키마의 실제 AI 제공자 호출은 남아 있다.
- [x] 이후 1.8에서 RUN-01의 UI/호스트 기능 협상과 최종 패키징·Mac/Wine 실행을 확인했다. BUILD-05의 재현 가능한 패키징 자동화와 QA-01의 미확인 실기기 검증은 남아 있다.

[부모와 자식 작업실 예제](../examples/Transform-Workshop.vibereal.json)는 회전·비균일 부모, 자식 등불, 공용 상자와 강체를 포함한다. 자동 검사 59개(Node), 전체 Go 레이스 검사와 `go vet`, 최종 편집기의 변환·에셋·네이티브 내보내기 통합 검사가 통과했다. 세부 실행 환경과 범위는 위 검증 기록에 남긴다.

## 1.7 컴포넌트·행동 기반 · 형식 5

CORE-02~05와 RUN-03의 데이터 기반 행동을 일부 구현했다. [컴포넌트·행동 계약](BEHAVIOR-CONTRACT.ko.md)을 기준으로 일반 엔티티에 표시·충돌·감지 영역·플레이어 조작을 조합하고, 타입 있는 변수·상태와 이벤트·조건·행동을 저장한다. 기본 제작 흐름은 네이티브 폼과 자연어이며 사용자 스크립트 실행은 도입하지 않는다. 아래 완료된 세부 흐름과 각 영역의 남은 범위는 별개다.

| 작업 | 1.7 기반과 이후 확장 | 아직 남은 범위 |
| --- | --- | --- |
| CORE-02, EDIT-02 | 일반 엔티티, 네 내장 컴포넌트, UI·AI 공용 카탈로그, 사용자 정의 record 데이터 타입, prefab 저장 경로와 Mac/Windows 작성 source | 기존 8종 액터·3개 모드의 완전한 일반화, JSON 기반 사용자 타입 편집기를 필드별 작성 폼으로 개선, native 빌드·GUI 인수 |
| CORE-03~05 | 시작·진입/이탈·E키·접촉·타이머·값 변경·신호 이벤트, AND 조건, 순서 있는 행동과 once, 타입 변수·문자열 상태. 1.9에서 수식·이벤트 전달, 1.10에서 동적 행동 값·레벨 함수, 1.11에서 프로젝트 공용 함수, 1.12에서 현재 액터 속성 조회, 1.13에서 대기·이름 작업·변환 보간 추가 | 프리팹 행동 공유·복합 상태 표현 확장, QA-01의 실기기 검증 |
| WORLD-01, PROJECT-02 | 형식 5 저장·검증·재열기, 게임 변수의 레벨 간 전달, actor registry·적용 변환·문 표시/충돌·수집·행동 상태의 재방문 유지. 물리 운동 reset, 작업 취소, active-world save/restore 정책을 Linux에서 검증 | macOS·Windows native GUI/GPU·패키지 종료/재실행 인수, HTML persistent save(별도 미지원) |
| PHYS-01, INPUT-01 | 상자/구 감지 영역, 일반 물체 쌍의 부피 트리거·접촉 이벤트, 양방향 group/mask 필터, Linux 행동 9 raycast와 행동 10 일반 형상 overlap 질의, 컨트롤러 중심점 감지, 고정 E키 상호작용 | 입력 액션·키 재지정, macOS/Windows PHYS-01 GUI/GPU/실기기 인수 |
| RUN-03, DEBUG-01 | 틱당 2,048 처리 예산, 세션 전체의 빠른 레벨 전환 제한, 오류 시 플레이 중단·제작 원본 보존, 읽기 전용 실행 변수 창 | 제작자용 이벤트·조건 추적, 실행 중단점, 확장 코드 도입 시 권한·할당 제한·격리 설계 |
| AI, DOC | 변환·컴포넌트·행동 변경안 스키마, 내장 한국어 명령, [열쇠와 문 예제](../examples/Key-and-Door.vibereal.json), 형식 5 계약·사용 설명서·앱 도움말 | 실제 AI 제공자 요청 검증, 완성 게임까지의 튜토리얼, 다단계 제작·자동 플레이 검사 |

Mac Universal·Windows x64·ARM64 편집기와 형식 5 플레이어 템플릿을 재패키징했다. 최종 앱은 **1.7.0 build 8**, 템플릿 계약은 **projectVersion 5 / meshVersion 2**다. [배포 일치 검사](../tools/verify_release.py)에서 ZIP/앱·서명·체크섬·CPU·내장 UI 코드와 모든 템플릿을 대조했다. 실제 내보낸 게임으로 Mac과 Windows x64 Wine에서 열쇠·문, 레벨 왕복, 재시작과 순환 제한을 확인했다. Windows 실기·ARM64 실행·Intel Mac 실기기와 새 AI 스키마의 실제 제공자 요청은 미확인이다.

**1.7에서 완료한 세부 검증:** 시작 행동이 A→B→A로 반복하는 문제를 호스트와 HTML 레벨 조정기에서 제한했다. 방문 중 시뮬레이션 진행 0.25초 미만인 전환은 연속 16회, 실제 시간 10초 안의 전환은 32회까지 허용하고 다음 전환을 거부한다. 느린 로딩·타이머 반복·시간 경계·새 게임 초기화 회귀를 포함해 Node 79개, 전체 Go 레이스 검사와 go vet가 통과했다. 최종 편집기의 행동·변환·에셋·기존 포탈·네이티브 내보내기와 최종 게임의 키·문·변수 수명·순환 중단·재시작·원본 보존을 검사했다. 일반 엔티티의 OBJ 교체와 모델 복원 오류도 같은 편집·실행 취소로 다시 확인했다. Mac Metal/OpenGL 실제 화면과 Windows x64 Wine/OpenGL 화면을 확인했으며, Direct3D 11의 이번 Wine 실행 실패와 미확인 실기기 범위는 QA-01 및 [검증 기록](VERIFICATION.ko.md)에 남긴다.

### 1.9 값·수식과 이벤트 전달 · CORE-03 구현 범위

- **구현:** 변수 간 비교·복사, 숫자·참/거짓·문자열의 20개 연산, 변경 전/후 값과 타입 있는 신호 전달 값을 제공한다. Go/JS 검증·형식 승격·저장·발생 시점 캡처, 공용 카탈로그 2와 AI 변경안 스키마를 연결했다. [실행 코드](../web/runtime/behavior.js), [Go 검사](../internal/studio/expressions_test.go), [JS 검사](../tests/expressions.test.cjs), [값·이벤트 계약](EXPRESSION-CONTRACT.ko.md)에 근거를 남긴다.
- **실제 호스트:** [수식 실험실](../examples/Expression-Lab.vibereal.json)을 [파이프 검사](../tests/expressions_pipe.py)로 실행했다. 잘못된 행동 13건 거부·원본 보존, 이전 행동 1 유지, change old/new·발생 시 신호 값 캡처, 왕복·E 유지 억제·재시작·undo/redo·자동 저장 재개와 오류 중단·복구가 통과했다. 실제 구 1.8 실행 파일은 형식 6을 원본 변경 없이 거부했다.
- **네이티브 UI:** Mac AppKit과 Windows Win32의 기존 행동 창에 값 트리·신호 탭을 추가했다. 실제 컨트롤로 중첩 숫자/참·거짓/문자열, 재열기·취소·무효 참조·이벤트 문맥·타입 변경·호스트 거절 후 초안 복구를 검사했다. Windows는 Wine의 실제 Win32 컨트롤 실행이며 Windows 실기기 성공으로 표시하지 않는다.
- **검사와 패키징:** 전체 Go race·vet, Node 93개, 템플릿 생성/검증 계약 3개 테스트군을 통과했다. Mac Universal·Windows x64·ARM64 helper와 프로젝트 6 템플릿·편집기를 1.9.0 build 10으로 맞췄다. 세 대상 내보내기와 재배치 Mac 게임의 실제 플레이·서명·제작/배포 초기값 불변을 검사했다. 최종 파일별 실행 결과와 해시는 [검증 기록](VERIFICATION.ko.md)에 연결한다.
- **리뷰에서 수정:** Go의 엄격한 AST 필드 태그, Mac 값 종류 변경 시 상수 덮어쓰기와 빈 문자열 payload 생략, 양 OS의 직접 상태 상수/동적 비교 경계를 바로잡고 같은 경로로 재확인했다. 앱의 실제 도움말에 새 기능이 빠진 것도 보완하고 최종 템플릿·편집기를 다시 만들었다. 테스트 자체의 인자 덮어쓰기와 창 소유권 확인 순서도 별도로 수정·검토했다.
- **확인하지 못한 범위:** 실제 Windows x64·Windows ARM64·Intel Mac·이번 Direct3D 11, 실제 AI 제공자 생성과 최종 HTML 브라우저/Worker다. 모의 AI 요청·스키마·재시도 검사나 GPU/전송을 대체한 HTML 조정기 검사를 실제 서비스·브라우저 성공으로 표시하지 않는다. 외부 배포 공증·게시자 서명도 미적용이다.
- **1.9 당시의 후속 범위:** 다른 행동 속성의 동적 연결과 함수·인자/반환·호출 예산은 위 1.10에서 구현했다. 1.9 당시 미구현이던 프로젝트 공용 함수는 위 1.11에서, 현재 액터 속성 조회는 1.12에서 배포했다. 대기·이름 작업 취소·변환 보간은 1.13에서 제공한다. 프리팹 행동 공유·배열·객체·복합 상태는 남아 CORE-03~04를 **진행 중**으로 유지한다.

### 1.11에서 유지되는 제약

- 장면은 최대 256개 액터이고 플레이어 또는 controller가 합계 정확히 하나 필요하다. custom 모드는 관문 없이 시작할 수 있지만 컨트롤러 없는 게임과 여러 플레이어는 아직 지원하지 않는다.
- 1.7 초기 구현은 조합 가능한 네 내장 컴포넌트와 제한된 행동만 제공했다. 현재 형식 17은 선언형 사용자 record 데이터 타입을 추가했지만 임의 스크립트나 behavior expression 접근을 열지 않는다. 레벨별 함수·프로젝트 공용 함수·문자열 상태·계층 상태 머신도 제공한다. 실제 macOS/Windows GUI 빌드·GPU 인수는 별도다.
- 변수·규칙은 각각 레벨당 128개, 고유 게임 변수는 프로젝트당 128개다. 규칙 하나는 AND 조건 최대 16개와 순서 있는 최상위 행동 1~32개를 가진다. 수식은 조건 값·set/add·신호 payload와 동적 행동 값에 연결한다. 레벨/공용 함수는 있지만 프리팹·배열·객체·동적 엔티티 생성/삭제는 없다. 공용 함수는 명시적 인자와 호출별 지역값을 쓰며 공용 실행 상태·레벨 신호/목적지 바인딩은 지원하지 않는다.
- 감지 영역은 컨트롤러의 물리 중심점 포함 여부를 검사한다. 모든 물체의 부피 겹침을 구하는 범용 트리거가 아니다. 접촉 이벤트도 컨트롤러 관련 접촉으로 제한된다.
- 플레이 상태는 현재 실행의 레벨 왕복 동안 유지한다. 프로젝트 저장은 제작 초기값을 저장하며 플레이 진행도를 저장하는 세이브게임이 아니다.
- 기본 플레이 입력과 추적 카메라는 고정되어 있다. 컨트롤러 속도·점프 값을 바꾸는 기능과 입력·카메라 시스템을 제작하는 기능은 구분한다.
- OBJ·모델 예산·32 MiB 프로젝트·메시 삼각형 예산은 [제공 범위와 제약](#113-제공-범위와-제약)의 기준표와 같다. 큰 월드에 맞춘 성능·메모리 측정 없이 숫자 한도만 늘리지 않는다.
- UI 분리와 실행 예산은 이미 있는 보호 장치다. 틱 예산과 별도로 빠른 레벨 이동을 세션 전체에서 제한하며, 중지·새 게임은 그 기록을 초기화한다. UI/호스트 기능 협상은 1.8에 포함됐지만 운영체제 수준의 보안 샌드박스와 전체 작업 스케줄러는 미구현이다.

## 근거와 연결 문서

배포 기준 동작은 [README](../README.md), [제품 설계](DESIGN.ko.md), [IPC 규약](IPC.ko.md), [배포 검증](VERIFICATION.ko.md)에 남아 있다. 1.7의 형식 5 범위는 [컴포넌트·행동 계약](BEHAVIOR-CONTRACT.ko.md), [데이터 검증](../internal/studio/behavior.go), [행동 실행](../web/runtime/behavior.js), [호스트 통합 검사](../tests/behavior_pipe.py)와 대조한다. AI의 범위는 [변경안 형식](../internal/studio/ai.go)과 [행동 스키마](../internal/studio/behavior_ai.go), 실행 가능한 기능은 [내장 VM](../internal/enginechild/vm.go), 물리는 [물리 모듈](../web/physics.js), 게임 규칙은 [시뮬레이션](../web/runtime/simulation.js)에서 확인할 수 있다. 문서와 배포물의 버전이 다를 때는 해당 기준을 명시하고 최신 소스 기능을 이미 배포한 기능으로 설명하지 않는다.

범용 기능의 비교 기준은 Unreal의 [Blueprint](https://dev.epicgames.com/documentation/en-us/unreal-engine/technical-guide-for-blueprints-visual-scripting-in-unreal-engine), [렌더링 경로](https://dev.epicgames.com/documentation/unreal-engine/supported-features-by-rendering-path-for-desktop-with-unreal-engine?lang=en-US), [Chaos Physics](https://dev.epicgames.com/documentation/en-us/unreal-engine/physics-in-unreal-engine), [World Partition](https://dev.epicgames.com/documentation/en-us/unreal-engine/world-partition-in-unreal-engine)와 Unity의 [제작 시스템](https://docs.unity.com/en-us/engine/6000.0/manual), [Visual Scripting](https://docs.unity.com/en-us/engine/6000.0/manual/packages-list/packages-all/pack-safe/com-unity-visualscripting), [Prefab](https://docs.unity.com/en-us/engine/6000.0/manual/working-with-gameobjects/prefabs)이다. 이는 각 기능을 그대로 복제하겠다는 구현 결정이 아니다.

AI 연결 자체는 고유 차별점으로 취급하지 않는다. [Unity 공식 AI 도구](https://unity.com/features/ai)와 [Unreal 5.9 Preview의 AI 작업 흐름](https://dev.epicgames.com/documentation/en-us/unreal-engine/unreal-engine-5-9-release-notes)도 비교 대상이며, Unreal의 해당 신규 흐름은 Preview·Experimental 범위를 구분한다. 두 공식 자료는 2026년 11월 20일 다시 확인했다. Vibereal은 자연어 요청부터 플레이 검증·수정·배포까지의 제작 경험을 중심으로 평가한다.

로드맵 검토와 변경 기록은 [기획 리뷰 기록](PLAN-REVIEW.ko.md)에 남긴다.
