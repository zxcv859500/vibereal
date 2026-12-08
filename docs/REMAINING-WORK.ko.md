# Vibereal Studio 남은 구현과 검증
> **2026-12-08 · CORE-06 current-main Linux 소스 마감:** 최신 Docker 전체 실행 source `bc924c9697ebe7cff62fc6d3d2fe0f120616db2d`가 29/29 명령과 Node 629/629를 통과했다. 현재 main `b1770b295e2d92f8753186888434e730020fc7c9` 제품 source manifest 797/797 경로와 CORE-06 핵심 9/9 파일이 실행 manifest와 바이트·SHA-256까지 일치한다. 생성/삭제·활성 전환과 actor generation, event/physics/render/frame 자원 정리, rollback, visit/history, savegame restore가 최신 전체 검사에 포함된다. [최신 full run](verification/docker-linux-ci-qa02-host-tools-review-fixes-20261208/summary.json) · [현재 main 일치·외부 선행조건](verification/core06-current-source-after-qa02-20261208/summary.json). Linux 구현·검증은 마감됐다. Mac/Windows player/manifest 빌드에는 Xcode/xcrun 및 LLVM-MinGW가 없고, GUI/GPU·filesystem·실기기 재시작 인수는 각 OS에서 해야 한다. CORE-06 PR #58은 이미 병합됐다.

> **2026-12-08 · WORLD-01 current-main Linux 소스 마감:** 최신 QA-02 Docker 전체 실행 source commit `bc924c9697ebe7cff62fc6d3d2fe0f120616db2d`가 29/29 명령을 통과했고 Node 629/629였다. 현재 main `97ca5b35dc5cefa598d9229dc04ff82f71416c9e`의 제품 경로 797/797개와 WORLD-01 핵심 7/7 파일이 실행 source manifest와 바이트·SHA-256까지 일치한다. 방문 이력 보존, A→B→A 재방문, 물리 상태 reset, 이탈 시 대기/이름 작업 취소, active save 재개 경로가 최신 전체 실행에 포함된다. [최신 full run](verification/docker-linux-ci-qa02-host-tools-review-fixes-20261208/summary.json) · [현재 main 일치·플랫폼 조건](verification/world01-current-source-after-qa02-20261208/summary.json). Linux 범위는 완료됐다. Mac/Windows player/manifest 재생성에는 각각 Xcode/xcrun·LLVM-MinGW가 필요하고, GUI/GPU·파일시스템·패키지 재시작 인수는 해당 OS가 필요하다. [WORLD-01 PR #56](https://github.com/zxcv859500/vibereal/pull/56)은 이미 병합됐다.

> **2026-12-08 · PROJECT-04 현재 main Linux 소스 마감:** 최종 QA-02 Docker 전체 실행 source commit `bc924c9697ebe7cff62fc6d3d2fe0f120616db2d`에서 Linux 회귀 29/29가 1,972.420초에 통과했다. 최신 main `61917f598ad953c57b821a12e79148b41d75416d`의 제품 source manifest 797/797 경로와 PROJECT-04 관련 15/15 파일이 실행 manifest와 바이트 단위로 일치해 저장 슬롯·복원·복구·삭제, editor/player scope, migration, level fallback, revision CAS, accepted-frame receipt, 별도 프로세스 fresh-host 재개가 현재 제품 소스와 같은 테스트 결과다. [최신 full run](verification/docker-linux-ci-qa02-host-tools-review-fixes-20261208/summary.json) · [source 일치·플랫폼 선행조건](verification/project04-current-source-after-qa02-20261208/summary.json). Linux 구현·검증은 마감됐다. 이 환경에는 `xcodebuild`·`xcrun`과 x64/ARM64 MinGW toolchain이 없고, Mac/Windows GUI·GPU·파일시스템·패키지 재시작 인수는 각 OS 실기기가 필요하다. HTML persistent save는 별도 미지원 계약이다.

> **2026-12-08 · QA-02 PR #120 리뷰 수정 후 Docker 재검증:** 독립 리뷰의 두 P2를 별도 PR 대화 댓글에서 확인하고 수정했다. `/opt` 전체 마운트를 제거하고 Python·Node runtime prefix만 읽기 전용 연결했으며, host gcc/g++/c++/Git/Git exec 해석 경로를 검증한다. 매 회귀 전에 도구 경로·버전, C/C++ 컴파일, Git source identity, `/`·`/input` read-only 상태를 확인하는 scratch smoke를 추가했다. 첫 smoke에서 `/usr/bin/git` 우선 선택 문제를 검출해 PATH 순서를 바로잡은 뒤 최종 source commit `bc924c9697ebe7cff62fc6d3d2fe0f120616db2d`에서 smoke와 Linux 29/29 명령이 통과했다(1,972.420초; Go normal/gameplayer/race/vet 148.071/140.292/1,481.403/3.954초; Node 629/629). 제품 트리 797개 파일 SHA-256은 `e1e9db1a2fc1739aa49ef8ffb6702cc77fb6f5b1a3dbb58d1ac1d9b7c923f3b7`, scratch image는 0 byte다. 같은 트리 native Mac/Windows 패키지가 없어 네 artifact 검사를 명시 제외했다. [전체 결과·로그·시간 분석](verification/docker-linux-ci-qa02-host-tools-review-fixes-20261208/summary.json) · [첫 smoke 실패와 수정](verification/docker-linux-ci-qa02-host-tools-review-attempt1-20261208/summary.json). Actions quota·로컬 Mac 파일/SDK를 사용하지 않았고 GitHub status check를 게시하지 않았다. PR #120은 최종 head `19eecd36bf87110b1c418c02cc2fa1f7b80189a7`에서 독립 재리뷰 무발견 확인 후 2026-12-08 03:30:06Z에 squash merge commit `f8365a5cdda0662759fc3ef7e61e730e80cee9f8`로 병합됐다. 최신 검증 근거와 수정 설명은 PR 본문을 고치지 않고 별도 대화 댓글 [#7504694625](https://github.com/zxcv859500/vibereal/pull/120#issuecomment-7504694625), 무발견 재리뷰는 [#7504791639](https://github.com/zxcv859500/vibereal/pull/120#issuecomment-7504791639)에 기록했다. [병합·리뷰 마감](verification/qa02-docker-pr120-merge-closeout-20261208/summary.json). QA-02 Docker 실행 경로는 마감됐다. PR 이벤트/status 전달과 Mac/Windows 앱·GUI/GPU·기기 인수는 외부 서비스/플랫폼 조건으로 남는다.


> **2026-12-08 · QA-02 rootless Docker 저공간 실행기 검증:** canonical root commit `f9f1a351f0aa0f27073dc34c96b384e66faab271`의 제품 파일 797개(제품 트리 SHA-256 `e1e9db1a2fc1739aa49ef8ffb6702cc77fb6f5b1a3dbb58d1ac1d9b7c923f3b7`)를 VFS rootless Docker의 `scratch` 컨테이너에서 실행했다. 호스트 Go 1.26.11·Python 3.12.14·Node 24.22.3·gcc/g++/c++·Git만 읽기 전용으로 연결했고 컨테이너 이미지 크기는 0 byte였다. 29/29 명령이 1,876.227초에 통과했으며 Node 629/629와 전체 Python 모델 검사가 통과했다. 같은 트리의 Mac/Windows 패키지가 필요한 네 검사만 명시 제외했다. 첫 실행에서 드러난 C++ alias 마운트 누락과 Python fallback 경로 오류는 고쳐 여섯 Python 모델 검사를 별도 scratch 컨테이너에서 재통과시킨 뒤 전체를 다시 실행했다. 소요 시간의 76.3%는 `go test -race`(1,431.036초), 그중 `internal/studio`가 1,257.230초다. 가장 느린 race 시나리오는 실제 host/actor 왕복 147.450초, visit-history 왕복 90.090초, savegame 프로세스 재시작 88.550초였다. 이는 normal/gameplayer/race 세 전체 테스트와 자식 프로세스 통합 검사를 반복하기 때문이다. [전체 로그·출처·시간 분석·해시](verification/docker-linux-ci-qa02-host-tools-final-20261208/summary.json) · [수정 전 실패와 표적 재검사](verification/docker-linux-ci-qa02-host-tools-20261208/summary.json). Actions quota와 Mac 파일/SDK는 사용하지 않았고 GitHub status check도 게시하지 않았다. 실제 Mac/Windows 앱·GUI/GPU·기기 인수와 persistent PR status/event wakeup은 별도 플랫폼/서비스 선행조건이다.

> **2026-12-07 · PHYS-03 극단 충격량 Linux 검증:** 질량 0.1의 최소 0.05m 구체에 축별 최대 충격량 100kg·m/s를 적용하면 무제한 속도는 축별 1,000m/s이고 계산상 128 하위 틱을 넘는다. 충격 직후 속도를 제한한 뒤, 같은 틱의 후속 속도·회전·힘 변경까지 반영해 충돌 해석 직전에 128 하위 틱 예산 안으로 다시 제한한다. 재검사 상태는 물리 checkpoint ABI 2에 저장하며, ABI 1 자료는 복원 후 첫 솔버 전에 동적 본체를 재검사한다. 비활성화된 본체의 표시는 재활성화까지 유지하고 파괴·폐기 시 정리하며 변경 롤백은 복원한다. 0.02m 벽의 기본 사례는 116/128 하위 틱, 순서 변경·체크포인트 복원·비활성화 후 재활성화 사례는 127/128에서 접촉·비관통을 확인했다. `physics`·`behavior` 표적 Node 62/62 통과. PR #116 최종 head `5789d5bd21ad0830b953008151d1065fe5e875bf`는 리뷰 #7499810811·#7500435745의 후속 액션·비활성 본체 지적을 수정하고 [최종 무발견 리뷰](https://github.com/zxcv859500/vibereal/pull/116#issuecomment-7500545395) 후 2026-12-08 00:20:38Z에 squash merge commit `100e377e3c3f4b6b19e9be636c58144e84dc86a1`로 병합됐다. [로그·정책·해시·제한](verification/phys03-extreme-impulse-linux-20261207/summary.json). Actions run/status는 없고 결과는 quota-free 로컬 Linux 검사다. macOS/Windows GUI·GPU·기기 인수는 미검증이다.

> **2026-12-07 · PHYS-03 프레임 보간 Linux renderer 검사·PR #114 병합:** 실제 `VibeEngine` 플레이 표시 경로가 30Hz 런타임 스냅샷 사이를 requestAnimationFrame 시각에 맞춰 보간한다. 위치·크기는 선형 보간, 방향은 quaternion slerp를 사용한다. 결정적 30fps snapshot stream을 30/60/120Hz 표시 루프에 전달했다. 30Hz는 위상을 반 간격 이동해 snapshot 사이를 검사하고, 매 프레임 표시 행렬의 위치·방향·크기와 바뀌는 두 sheared affine endpoint 사이의 전체 행렬을 대조했다. 표적 `engine`·`physics`·`behavior` 75/75 통과. 독립 리뷰에서 shear 보간과 렌더 행렬 scale assertion 누락을 지적해 회귀 검사를 보완했고, 최종 head `213051aa5e90ac8e31e5b27ce8513d196e15102e` 재리뷰에서 추가 finding이 없었다([1차 리뷰 #7499070481](https://github.com/zxcv859500/vibereal/pull/114#issuecomment-7499070481), [수정 head 리뷰 #7499295540](https://github.com/zxcv859500/vibereal/pull/114#issuecomment-7499295540), [최종 무발견 #7499363124](https://github.com/zxcv859500/vibereal/pull/114#issuecomment-7499363124)). PR #114는 2026-12-07 23:24:08Z merge commit `779f4195cad82055054ffdf71250d29338e39190`로 병합됐다. Actions run/status는 없고 결과는 quota-free 로컬 Linux 검증이며 GitHub check가 아니다. [로그·해시·범위](verification/phys03-frame-interpolation-linux-20261207/summary.json). 실제 Mac/Windows GUI·GPU·기기 인수는 남는다.

> **2026-12-07 · PHYS-03 적응형 고속 충돌 Linux 검증·PR #112 병합:** 120Hz 논리 틱 안에서 콜라이더 최소 크기와 선·각속도에 따라 최대 128개 Cannon.js 하위 틱을 적용했다. 0.05m 구체와 축별 100m/s 속도, 고정 회전 컨트롤러의 0.1m 벽 충돌을 30/60/120Hz에서 비교했다. 같은 논리 틱에서 순간 ball-wall 접촉이 `contactsForStep()`에는 있고 마지막 `raw.contacts`에는 없으며 `contactBegin`은 전달되는지, 한 틱 힘과 체크포인트 복원도 확인했다. 표적 Node 57/57 통과. 독립 리뷰의 P2를 같은 틱 회귀 assertion으로 수정했고, 최종 head `91183ea0484039f2d4ce5e57b3071057313e2ffb` 재리뷰에서 추가 finding이 없었다([1차 코멘트 #7498210999](https://github.com/zxcv859500/vibereal/pull/112#issuecomment-7498210999), [재리뷰 #7498373213](https://github.com/zxcv859500/vibereal/pull/112#issuecomment-7498373213)). PR #112는 2026-12-07 22:39:02Z merge commit `222f0304cb984322b18965db36c0b0b66db319ba`로 병합됐다. Actions run/status는 없고 결과는 quota-free 로컬 Linux 검증이며 GitHub check가 아니다. [명령·로그·해시·한계](verification/phys03-high-speed-collision-linux-20261207/summary.json). 128 하위 틱을 넘는 충격량 조합, 프레임 보간, native OS·GPU·기기 인수는 남는다.

> **2026-12-07 · PHYS-03 15° 수직 이동 경사 지지체 Linux 검사·PR #109 병합:** 정적 상자 경사와 위로 이동하는 키네마틱 상자 경사에서 오르막 진행을 비교하고, 점프 직전 누적 속도를 0으로 만든 뒤 점프 틱 지지 속도·상승량을 대조했다. 새 회귀 1/1, `behavior`·`physics` 표적 검사 53/53, JavaScript 구문·diff 검사가 통과했다. 독립 리뷰는 최종 head `a1bae7744a9a07291fe12b3841d32257f6de7c74`에서 추가 finding이 없음을 확인했다([코멘트 #7496862133](https://github.com/zxcv859500/vibereal/pull/109#issuecomment-7496862133)). PR #109는 2026-12-07 21:35:41Z merge commit `7356e0f6cdc1628daae706a795e85056a8039a50`로 병합됐다. Actions run/status는 없고 로컬 Linux 결과를 GitHub check로 게시하지 않았다. 제품 코드는 변경하지 않았다. [명령·로그·해시·범위](verification/phys03-moving-slope-jump-linux-20261207/summary.json). 다른 경사 각도·collider·회전 지지체 조합, 고속 충돌·보간, 전체 회귀와 Mac/Windows native 인수는 별도다.

> **2026-12-07 · PHYS-03 pitch/roll 회전 발판 도약 Linux 검사·PR #107 병합:** 점프 틱의 접촉점 수직 속도를 포착하고 기존 이동 속도를 0으로 만든 뒤, X축 pitch·Z축 roll 회전과 정지 발판의 점프 높이를 비교했다. 새 회귀 1/1, `behavior`·`physics` 표적 검사 52/52, JavaScript 구문·diff 검사가 통과했다. 독립 리뷰는 최종 head `45f1e390770ececd797fd7aade6740103efd3902`에서 추가 finding이 없음을 확인했다([코멘트 #7496574016](https://github.com/zxcv859500/vibereal/pull/107#issuecomment-7496574016)). PR #107은 2026-12-07 21:24:17Z merge commit `5bbf3466ee61cecf0a5733f57175734857c5a12d`로 병합됐다. Actions run/status는 없고 로컬 Linux 결과를 GitHub check로 게시하지 않았다. 제품 코드는 변경하지 않았다. [명령·로그·해시·범위](verification/phys03-pitch-roll-jump-linux-20261207/summary.json). 다른 collider·경사 지지체 조합, 고속 충돌·보간, 전체 회귀와 Mac/Windows native 인수는 별도다.

> **2026-12-07 · PHYS-03 회전 발판 도약 접선 속도 Linux 회귀 검사·PR #105 병합:** 점프 직전 누적된 수평 속도를 0으로 만들고, 도약 틱에서 회전 지지체가 전달하는 접선 방향 이동 명령과 속도 변화를 정지 발판 대조와 비교했다. `tests/behavior.test.cjs`·`tests/physics.test.cjs` 표적 검사 51/51, 새 회귀 1/1, JavaScript 구문·diff 검사가 통과했다. 1차 리뷰 P2의 점프 전 이송 간섭을 수정하고, 리뷰 코멘트 [#7496247081](https://github.com/zxcv859500/vibereal/pull/105#issuecomment-7496247081)에서 최종 head `4c9cae8ab49eb9e3fa44231964ea05486682d10c` 무발견을 확인했다. PR #105는 2026-12-07 21:11:30Z merge commit `289c7b2320eb38dd795127c90b30f0934a7c910b`로 병합됐다. Actions 실행·status check는 없고 결과는 로컬 Linux 근거다. 제품 코드는 변경하지 않았다. [명령·로그·해시·범위](verification/phys03-rotating-platform-jump-linux-20261207/summary.json). pitch/roll, 다른 collider·경사 지지체 조합, 고속 충돌·보간, 전체 회귀와 Mac/Windows native 인수는 별도다.

> **2026-12-07 · QA-03 자동 저장 세대 5분 Linux 지속성 soak·PR #102 병합:** opt-in 검사에서 100ms 간격으로 강제 보관을 3,000회 반복했다. normal/race는 5분간 통과했고, 매 회차 최신 checksum·재열기, 최대 5개 회전, 바이트 예산과 임시 파일 정리를 확인했다. 기본 회귀는 0.004초에 skip된다. 독립 리뷰는 exact head `1ee30109d487ab160cbb768c6f7849a5f0c53a0f`에서 추가 finding이 없었다([코멘트 #7495550767](https://github.com/zxcv859500/vibereal/pull/102#issuecomment-7495550767)). PR #102는 2026-12-07 20:44:04Z merge commit `9290500830674a4faacea28be8e522b2f9d25ffd`로 병합됐다. [명령·로그·해시·범위](verification/qa03-project-generation-soak-linux-20261207/summary.json). 5분 저장 간격은 기존 제어 시각 검사로 경계값을 확인했고 이 soak에서는 기다리지 않았다. 물리 디스크와 전원 손실은 미검증이다.
> **2026-12-07 · QA-03 OBJ parser 내부 예외 복구 Linux 표적 검사·PR #100 병합:** 유효한 사각형 OBJ의 삼각분할 함수에서 예외를 주입해 실제 `desktop.importOBJ` 자식 작업의 오류 전달, 부분 장면 미반환, 다음 정상 OBJ의 새 자식 재시도를 확인했다. TMPDIR/GOTMPDIR/GOCACHE를 tmpfs에 고정해 normal/race 0.414/6.070초, 기본 opt-in skip 0.005초로 재검사했다. 독립 리뷰 1차 P2(코멘트 [#7494652865](https://github.com/zxcv859500/vibereal/pull/100#issuecomment-7494652865))의 경로 기록을 바로잡고, 최종 재리뷰는 head `5876bd7e403eb81223eb0ddab2c82e2ff6b52cba`에서 무발견([#7494740283](https://github.com/zxcv859500/vibereal/pull/100#issuecomment-7494740283))이었다. PR #100은 2026-12-07 20:13:31Z merge commit `dfae33dcc5ec4eac92d4ac81eca52e1b7741f25c`로 병합됐다. 제품 코드는 바꾸지 않았다. exact-head Actions run/status는 없고 결과는 로컬 Linux 근거다. [명령·로그·해시·범위](verification/qa03-obj-parser-fault-linux-20261207/summary.json).
> **2026-12-07 · QA-03 손상된 시작 저장 파일의 복구 지점 복원 Linux 표적 검사·PR #97 병합:** 손상된 `project.json`을 거부하고 검증된 자동 생성 복구 후보를 표시한 뒤, 선택한 후보를 원자적으로 복원해 재열기와 요청 상관 ACK까지 확인했다. 표적 Go normal/race가 통과했다. 제품 코드는 변경하지 않았다. 독립 리뷰는 정확한 head `4d5cfbef2f75ffc2370a0a0ba46cb87df1ca8b91`에서 추가 finding이 없음을 확인했다([코멘트 #7494048152](https://github.com/zxcv859500/vibereal/pull/97#issuecomment-7494048152)). PR #97은 2026-12-07 19:48:14Z에 merge commit `22e7828bb6e3b11191ce6ad3c02433cfb9e5273f`로 병합됐다. exact-head Actions run/status는 없고 결과는 로컬 Linux 근거다. [명령·로그·해시·한계](verification/qa03-corrupt-autosave-recovery-linux-20261207/summary.json). 이는 Go CPU 검사이며 강제 전원 손실, 파일시스템 고갈, Mac/Windows GUI·파일시스템 인수는 아니다.
> **2026-12-07 · QA-03 OBJ 가져오기 자식 종료·취소 복구 Linux 표적 검사·PR #95 병합:** `desktop.importOBJ` 요청을 모두 읽은 자식이 종료되거나, 응답 대기 중 desktop 요청을 취소하면 오류와 빈 장면 결과를 돌려준다. 다음 정상 OBJ 가져오기는 새 자식에서 성공한다. 표적 Go normal/race가 통과하고 기본 실행에서 opt-in 검사가 skip된다. 제품 코드는 변경하지 않았다. 독립 리뷰는 정확한 head `76a2bbe54bb8bfd641238ead819c0733ec473123`에서 추가 finding이 없음을 확인했다([코멘트 #7493820300](https://github.com/zxcv859500/vibereal/pull/95#issuecomment-7493820300)). PR #95는 2026-12-07 19:39:12Z에 merge commit `d260532c7032fba9f13aeb426fc28354fc59d441`로 병합됐다. exact-head Actions run/status는 없고 결과는 로컬 Linux 근거다. [로그·해시·한계](verification/qa03-obj-child-crash-linux-20261207/summary.json). OBJ parser 내부 오류, 저장 프로젝트 복구, 장시간 soak, GPU/device-loss, native GUI와 Mac/Windows 파일시스템·기기 검증은 이 단위에 포함하지 않는다.

> **2026-12-07 · PHYS-03 회전 키네마틱 발판 접촉점 수평 이송 Linux 검사·PR #92 병합:** 수직축으로 회전하는 발판 위에서 컨트롤러가 접촉점의 각속도를 따라 접선 방향으로 이동하는 통합 회귀를 추가했다. 회전 발판과 정지 발판 결과의 z 위치를 비교하며 표적 `behavior`·`physics` 검사 50/50, 두 구문 검사와 diff 검사가 통과했다. 제품 코드는 바꾸지 않았다. 독립 리뷰는 정확한 head `a4665158c9a3945776b8de52960111b222c4c535`에서 추가 finding이 없음을 확인했다([코멘트 #7493156994](https://github.com/zxcv859500/vibereal/pull/92#issuecomment-7493156994)). PR #92는 2026-12-07 19:11:05Z에 merge commit `2979be5ee70a35115c898648cd15f15dba024b23`로 병합됐다. exact-head Actions run/status는 없고 결과는 로컬 Linux 근거다. [로그·해시·범위](verification/phys03-rotating-platform-linux-20261207/summary.json). 회전 발판에서 점프할 때의 속도 상속, pitch/roll, 전체 회귀와 Mac/Windows 인수는 이 단위에서 미검증이다.
> **2026-12-07 · PHYS-03 경사면 지지 한계 Linux 표적 검사·PR #90 병합:** 정적 상자 경사 60°에서는 컨트롤러가 오르고, 이동 입력을 놓은 점프 결과가 무점프 대조보다 충분히 상승한다. 61° 접촉은 지지면으로 계산하지 않는다. 표적 Node 49/49, 두 파일 구문 검사와 PR diff 검사가 통과했다. 제품 코드는 변경하지 않았다. 첫 리뷰의 점프 입력 혼선 P2를 고쳐 두 번째 독립 리뷰에서 무발견을 확인했다([코멘트 #7492902389](https://github.com/zxcv859500/vibereal/pull/90#issuecomment-7492902389)). PR #90 head `533b3a292840d97992e329c4bc5fa1f5989f3034`는 2026-12-07 18:59:03Z에 merge commit `30cb29fadefc5465272919a28cccb47fe97b0a19`로 병합됐다. exact-head Actions run/status는 없고 결과는 로컬 Linux 근거다. [로그·해시·범위](verification/phys03-slope-range-linux-20261207/summary.json). 전체 회귀, 움직이는 경사면·고속 충돌·보간, Mac/Windows 인수는 별도다.
> **2026-12-07 · PHYS-03 키네마틱 이동 발판 Linux 구현·PR #88 병합:** 접촉점의 선·각속도를 바탕으로 지면에서 수평 이동을 이어가고 점프 시 수직 지지 속도를 상속한다. 정적 바닥과 이동 지지체 접촉이 겹치면 비정적 지지체를 우선한다. `tests/behavior.test.cjs`와 `tests/physics.test.cjs` 표적 검사 47/47, 네 JavaScript 구문 검사, PR 전체 diff의 `git diff --check`가 통과했다. 이전 코드에서 이동·점프 2건 및 혼합 접촉 1건의 실패를 재현 스크립트로 확인했다. 독립 리뷰 1차 P2 2건은 수정했고, 2차가 찾은 로그 공백과 PR 본문 46/46 표기도 고쳤다. 최종 리뷰 코멘트 [#7492215583](https://github.com/zxcv859500/vibereal/pull/88#issuecomment-7492215583)은 추가 finding이 없음을 확인했다. PR #88 최종 head `8bad43838f0f3b7908341171468b09fc8f40c557`는 2026-12-07 18:36:41Z에 merge commit `bbcc7c9f7247260b5d3733514b65a65c924fa6cd`로 병합됐다. 해당 PR에는 Actions status check가 없고 최종 문서 head는 `[skip ci]`였다. 이전 head의 run #47888622553은 Mac package-release 실패, Linux/Windows 단계 건너뜀으로 끝났으며 이번 로컬 결과와 별개다. [명령·재현 로그·해시·리뷰·범위](verification/phys03-moving-platform-linux-20261207/summary.json). 전체 회귀, macOS/Windows native build·GUI/GPU·기기 인수, 실제 회전 발판 플레이 인수는 별도다.

> **2026-12-07 · EDIT-02 브라우저 컴포넌트 상세 Linux 구현·PR #85 병합:** 엔티티에서 공용 카탈로그 기반으로 표시·충돌체·감지 영역·플레이어 조작을 추가·편집·삭제한다. 초안 취소, 마지막 컴포넌트 제거 뒤 빈 `components` 유지, 컴포넌트 간 값 보존, 단일 Undo/Redo와 자동 저장을 Chromium/SwiftShader 표적 검사로 확인했다. 전체 Node 610/610, Go 카탈로그·인증 경로, `go vet`, 구문·diff 검사도 통과했다. 첫 리뷰 P2 코멘트 #7490649159를 구현 commit `6c7fe040ea96cda7066905d8c17ac373c7d550c4`에서 수정했고 최종 head `1f80f6acf4d53c395239a6ec17b2130fb2f94c89`에서 재리뷰 코멘트 #7490777411로 추가 finding이 없음을 확인했다. PR #85는 2026-12-07 17:43:07Z에 merge commit `384410b30bce052d127a6c4bdeee821357b56690`로 병합됐다. `gh pr checks`는 status check가 없다고 보고했고 exact-head Cloud native QA run #65 (`47881852905`)는 마지막 확인 때 pending이며 jobs 목록은 비어 있었다. 실행을 기다리거나 재실행하지 않았고 로컬 결과를 status로 게시하지 않았다. 선택적 전체 브라우저 모음은 완료 결과로 주장하지 않는다. [검증 로그·해시·리뷰·병합·범위](verification/edit02-browser-component-details-linux-20261207/summary.json). 실제 GPU와 macOS·Windows native GUI/GPU·패키지/기기 인수는 Linux에서 미검증이다.

> **2026-12-07 · EDIT-02 논리 엔티티 뷰포트 선택·초점 Linux 구현·PR #82 병합:** 렌더 없는 일반 엔티티를 브라우저 편집 뷰포트의 보라색 마커로 선택하고 초점 버튼으로 카메라를 이동한다. 플레이 중 마커를 숨기고 편집 복귀 시 복구하며 2D fallback 지도에서도 표시한다. 마커 hit를 장면 메시보다 우선해 전경 형상이 같은 광선에 있어도 보이는 마커가 선택되도록 했고, 네이티브 장면 snapshot에는 편집 마커를 넣지 않는다. 접근성 설명과 사용 설명서를 갱신했다. 엔진 표적 17/17, 전체 Node 610/610, 구문 검사·diff 검사·소스 해시 대조가 통과했다. 첫 리뷰 P2를 수정하고 최종 head `f5dc62b7b49c9724a3c8cdac1b309b2f6807e8d3`에서 리뷰 코멘트 #7489453807로 추가 finding 없음을 확인했다. PR #82는 `merged_at` 기준 2026-12-07 16:56:03Z에 merge commit `009789a4a70d44750701e19fc21f695b6f2756ad`로 병합됐다. `gh pr checks`에는 status check가 없지만 exact-head Actions run #60 (`47872177400`, Cloud native QA)은 마지막 확인 시 pending이고 jobs 목록은 비어 있었다. 실행을 기다리거나 재실행하지 않았으며 로컬 결과를 status로 게시하지 않았다. [로그·해시·리뷰·병합·플랫폼 한계](verification/edit02-logical-entity-viewport-selection-linux-20261207/summary.json). 실브라우저/GPU와 macOS·Windows native GUI/GPU 인수는 별도이며 컴포넌트 상세는 EDIT-02에 남는다.

> **2026-12-07 · EDIT-02 부모 참조 검색 Linux 구현·PR #80 병합:** 브라우저 속성 패널에서 부모 이름·종류를 검색해 후보를 선택한다. ‘없음’이 목록에 표시되어 연결을 해제할 수 있고, 같은 이름이나 대소문자만 다른 이름은 ID로 구분한다. 알고 있는 ID 전체를 직접 입력할 수도 있으며 미등록·모호한 입력은 거부한다. 기존 `setParent` 검증·undo·자동 저장 경로를 사용하고 로컬 좌표를 보존한다. 사용 설명서를 갱신했고 계층 표적 11/11, JavaScript 구문 검사, diff 검사와 파일 해시 대조가 통과했다. 독립 리뷰의 첫 두 회차에서 발견한 두 P2를 수정했고, 최신 head `49f9be9b812aeb0c2422963dac7a97ced3f22807`는 PR 대화 코멘트 #7488581881에서 추가 finding 없음과 재리뷰 불필요를 확인했다. PR #80은 GitHub `merged_at` 기준 2026-12-07 16:25:28Z에 merge commit `e71a0ab022ceb282c73765eb2865d17af6ce6480`로 병합됐다. [명령·로그·해시·리뷰·병합·제한](verification/edit02-parent-reference-search-linux-20261207/summary.json).
>
> PR #80 exact-head Actions run #57 (`47865909513`)은 관찰 당시 pending이었다. 실행을 기다리거나 재실행하지 않았고 로컬 검증을 GitHub status check로 게시하지 않았다. 실제 브라우저/GPU 상호작용과 macOS/Windows native GUI/GPU 인수는 각 Linux 검증 범위에 포함하지 않는다. 컴포넌트 상세는 EDIT-02에 남는다.

> **2026-12-07 · EDIT-02 표시 없는 논리 엔티티 작성·계층 표식 Linux 구현·PR #78 병합:** 오브젝트 추가 메뉴에서 렌더 없는 논리 엔티티를 만들고, 필수 `components: {}`를 기존 후보 검증·undo·저장 경로로 연결했다. 계층에서 별도 아이콘·‘논리’ 배지·스크린리더 설명으로 구분한다. 사용 설명서를 갱신했다. 계층·형식 표적 26/26, JavaScript 구문 검사와 diff 검사가 통과했다. 독립 리뷰는 PR Conversation 코멘트 #7486989047에서 무발견을 확인했다. PR #78 최종 head `440ee4ca6bd03882b64bd69c80691b254d15d789`는 GitHub `merged_at` 기준 2026-12-07 15:30:51Z에 merge commit `bbc6f066d112a2f973f6b4102c9256d4e37395ae`로 병합됐다. 로컬 결과는 GitHub status check로 게시하지 않았다. [명령·로그·해시·리뷰·병합·제한](verification/edit02-logical-entity-authoring-linux-20261207/summary.json).
>
> PR #78의 pull_request run #49 (`47854388018`)에서는 변경 가드가 통과했다. `build_macos_desktop.py`도 실행됐지만, 뒤이은 `package-release`가 Windows x64/ARM64 helper 컴파일에서 실패해 불변 QA 패키지를 만들지 못했다. 그 결과 Mac CPU 경로·Linux 전체 회귀·Windows host 검증은 건너뛰었다. 실패 원인과 보존 artifact `16074498309`의 SHA-256은 위 summary에 기록했다. 이 PR에는 뷰포트에서 표시 없는 엔티티를 직접 선택하는 동작이 포함되지 않았으며 후속 PR #82에서 Linux 구현·병합했다. 실제 브라우저/GPU와 Mac/Windows native GUI/GPU 인수는 포함하지 않는다.

> **2026-12-07 · EDIT-02 형제 행 순서 변경 Linux 구현·PR #75 병합:** 같은 부모 행의 위/아래 25% 영역에 놓거나 Alt+위/아래 화살표를 누르면 형제 순서를 바꾼다. 가운데는 기존 부모 지정 동작으로 남기고 루트 행도 가운데로 놓으면 자식이 될 수 있다. 검색 중에는 순서 변경을 거부하고 검색을 지우도록 안내한다. 평평한 `scene.objects` 배열에서 직접 형제 슬롯만 재배치해 부모 ID와 손자 데이터·위치는 보존하며 키보드 이동 후 포커스를 유지하고 상태를 알린다. 계층·명령·변환·엔진 표적 61/61, JavaScript 구문·diff 검사가 통과했다. PR #75 최종 head `d70c2f4c973b8a893d98b86be0c75c4000d6426d`에 대한 첫 리뷰의 두 finding을 수정해 리뷰 코멘트 #7486230289에서 무발견을 확인했다. GitHub `merged_at` 기준 2026-12-07 15:05:58Z에 merge commit `95cb100af826c03d3a8966b18a98bdd6b58407d4`로 병합됐다. exact-head Actions run은 없고 로컬 결과를 status check로 게시하지 않았다. [명령·로그·해시·리뷰·병합·제한](verification/edit02-hierarchy-sibling-order-linux-20261207/summary.json). 실브라우저 드래그 이벤트/GPU 및 Mac/Windows native GUI 인수는 포함하지 않는다. 컴포넌트 상세·참조 검색·논리 엔티티 작성/뷰포트 선택은 EDIT-02에 남는다.

> **2026-12-07 · EDIT-02 계층 드래그 부모 변경 Linux 구현·PR #73 병합:** 편집 모드에서 장면 계층 행을 다른 오브젝트에 놓으면 부모 관계를 바꾸고, 장면 루트에 놓으면 연결을 해제한다. 자기 자신·자손을 대상으로 하는 드롭은 거절하며 속성 패널 선택도 계속 제공한다. 관계만 바꾸고 `scene.objects` 배열 순서는 유지한다. 로컬 좌표를 유지하므로 월드 pose는 바뀔 수 있다. 계층·후보·드롭 정책·명령·변환·엔진 표적 59/59, 전체 Node 603/603, JS 구문·diff 검사가 통과했다. 별도 서브에이전트는 최종 head `08a9010bec02fac1873410859023a0e1b5576db2`를 PR Conversation 코멘트 #7485264734에서 무발견 리뷰했다. GitHub `merged_at` 기준 PR #73은 2026-12-07 14:32:29Z에 merge commit `176570024ff7caf6f6cc400d3c400cf13e2b827e`로 병합됐다. exact head Actions run은 없고 로컬 결과를 GitHub status check로 게시하지 않았다. [명령·로그·해시·리뷰·병합·제한](verification/edit02-hierarchy-drag-linux-20261207/summary.json). 실제 브라우저 drag/GPU 및 Mac/Windows native 인수는 포함하지 않는다. 당시 남은 형제 순서 변경은 PR #75에서 이어 처리했다. 컴포넌트 디테일·참조 UI와 논리 엔티티 작성/뷰포트 선택은 남는다.

> **2026-12-07 · EDIT-02 브라우저 부모 선택 UI Linux 구현·PR #71 병합:** 선택한 오브젝트의 속성 패널에서 부모를 고르거나 `없음`을 선택해 관계를 해제할 수 있다. 본인·하위 자손은 후보에서 제외하고 같은 이름은 ID로 구분한다. 관계 변경은 기존 `change()`/검증/저장 경로를 사용하며 로컬 좌표를 보존한다. 계층·부모 후보·자연어 명령·변환·엔진 표적 58/58, 전체 Node 602/602, 구문 검사와 diff 검사가 통과했다. 별도 서브에이전트는 최종 head `3c44774c793c9723248d3b715f57e79cc8102cec`를 PR Conversation 코멘트 #7484091542에서 무발견 리뷰했다. GitHub `merged_at` 기준 PR #71은 2026-12-07 13:50:10Z에 merge commit `cd7525a6bf61a376e9a3a88ef4e72bf784cb8090`으로 병합됐다. exact head Actions workflow run은 없고 로컬 결과를 GitHub status check로 게시하지 않았다. [명령·로그·해시·리뷰·병합·제한](verification/edit02-parent-selector-linux-20261207/summary.json). 실제 브라우저 조작/GPU와 Mac/Windows native 편집기 인수는 포함하지 않는다.

> **2026-12-07 · EDIT-02 웹 장면 계층 아웃라이너 Linux 구현·PR #69 병합:** 저장된 `parentId`를 따라 브라우저 장면 목록을 중첩하고, 형제 순서를 보존하며 검색 결과의 조상 경로를 유지한다. 누락된 부모와 잘못된 순환 입력도 트리를 숨기지 않도록 처리했다. 전체 Node 601/601, 계층 helper/editor 집중 검사 16/16, JavaScript 구문 검사와 diff 검사가 통과했다. 별도 서브에이전트는 최종 head `19ff903c256aaa94385d65043805c8ead9e0c93a`를 PR Conversation 코멘트 #7483705552에서 무발견 리뷰했다. PR #69는 2026-12-07 13:35:22Z에 merge commit `e2e5f67caef271ca67fcb31915a0271f0f9e2907`로 병합됐다. exact head의 Actions workflow run은 없고 로컬 결과를 GitHub status check로 게시하지 않았다. 이 단위는 부모 관계를 보여 주는 계층 표시만 제공한다. 행 드래그·부모 선택 폼을 통한 UI 재부모 지정과 자식 이동은 남아 있다(자연어 부모 변경 명령은 별도 경로로 이미 제공된다). [명령·로그·해시·PR 리뷰·병합 근거](verification/edit02-hierarchy-tree-linux-20261207/summary.json). 이 검사는 브라우저 화면/GPU 조작, Mac/Windows native 편집기 인수를 포함하지 않는다. 컴포넌트 상세, 참조 선택·검색, 표시 없는 엔티티 작성/뷰포트 선택도 EDIT-02에 남는다.

> **2026-12-07 · EDIT-02 collider/trigger 형상 드래그 핸들 Linux 구현·PR #67 병합:** 선택된 collider·trigger의 중심과 크기를 WebGL 뷰포트에서 드래그해 조정한다. 상자·정적 메시 축별 크기, 구의 최대 반지름 축을 따른 균일 크기 조절, 캡슐 제약, compound 부품별 중심을 연결했다. 겹치는 영역 핸들은 분리했고, drag preview는 release 한 번에 undo·자동 저장 경로로 커밋되며 취소는 원래 형상을 복원한다. Node 표적 36/36, 구문 검사 3/3, diff 검사가 통과했다. PR #67 최종 head `62402fa3ce7779dc3eaa0cac787617b94596eec0`는 별도 Conversation 무발견 리뷰 코멘트 #7483224436 뒤 2026-12-07 13:17:28Z에 merge commit `972425e8ceb9df90801055431cf6afd491efeda2`로 병합됐다. 이 head에는 Actions workflow와 GitHub status check가 없다; 로컬 결과를 status로 게시하지 않았다. [명령·파일 해시·로그·리뷰·병합·범위](verification/edit02-shape-handles-linux-20261207/summary.json). 실제 브라우저 GPU 입력과 macOS/Windows native GUI/GPU/패키지 인수는 미실행이며 계층 아웃라이너·컴포넌트 상세·참조 검색은 EDIT-02에 남는다.

> **2026-12-07 · PHYS-03 경사면 오르막 점프·PR #50 병합:** 경사면을 따라 오르는 중에도 접촉면 법선과 접촉점에서의 지지체 상대 속도로 접지 상태를 판정해 점프 입력을 허용한다. 점프해 지지면에서 멀어지면 접지로 되돌아오지 않는다. 15° 경사 오르막 점프와 회전 지지체 상대 속도 회귀를 포함해 `tests/behavior.test.cjs` 및 `tests/physics.test.cjs` 44/44, JavaScript 구문 검사와 diff 검사가 통과했다. PR #50 최종 head `48f5a3e7ea03968b82da5ceb06e48e2924165d22`는 별도 PR Conversation 리뷰 코멘트 #7478070982에서 추가 finding이 없음을 확인하고 merge commit `d26d371d4c432f15784181ae2082edf5f35ccf64`로 병합됐다. [명령·로그·범위](verification/phys03-slope-jump-linux-20261207/summary.json). 일반 경사각 전 범위와 macOS/Windows native·GUI/GPU·실기기 인수는 미검증이다.

> **2026-12-07 · PHYS-03 플레이어 계단 오르기 Linux 구현·PR #47 병합:** 컨트롤러가 이동 방향으로 최대 0.30m 계단을 오르고, 정적·키네마틱 지지면이 확인될 때만 위치를 보정한다. 0.304m 턱에서는 멈추며 수평 이동은 물리 틱에서 한 번만 적분한다. `tests/behavior.test.cjs`와 `tests/physics.test.cjs` 42/42, 구문 검사와 diff 검사가 통과했다. 별도 PR Conversation 리뷰 3회에서 세 P2를 수정했고 최종 코멘트 #7477324127은 추가 finding이 없음을 확인했다. 최종 head `72bbc9592681071e15fff2da12c925820d6fe962`는 merge commit `3122670bb0b78354a4e23254e622b13be446a200`으로 병합됐다. Actions run과 GitHub status check는 없다. 전체 회귀와 macOS/Windows native·GUI/GPU·실기기 인수는 실행하지 않았다. 로컬 출력은 [검증 근거](verification/phys03-controller-stairs-linux-20261207/summary.json)에 보존한다.

> **2026-12-07 · PHYS-03 행동 14 업데이트 이벤트·힘 적용 Linux 구현:** 매 120Hz 물리 고정 틱 적분 전에 활성 규칙 문맥별 `update` 이벤트를 실행하고, `applyForce`는 활성 동적 강체 중심에 월드 힘(N, 축별 -100~100)을 한 물리 틱 적용한다. 반복 힘은 once를 끈 update 규칙으로 설정한다. 일반 규칙·상태 머신 전이·프리팹 컴파일과 AI/native 버전 승격·체크포인트 복원을 연결했다. 표적 Node 94/94, Go 5개, vet, Windows production CPU validator 및 macOS source wiring을 통과했다. 전체 회귀와 Mac/Windows 빌드·GUI/GPU·기기 인수는 실행하지 않았다. 로컬 결과는 GitHub status check가 아니다. [검증 근거](verification/phys03-continuous-force-linux-20261207/summary.json).

> **2026-12-07 · PHYS-03 행동 13 각속도 설정 Linux 구현·PR #41 병합:** `setAngularVelocity`는 프로젝트 형식 13·장면 형식 12 이상·행동 형식 13에서 활성/부착 동적 강체에 월드 XYZ 각속도(도/초)를 축별 -720~720으로 설정한다. 잠든 본체를 깨우고 선속도는 보존한다. 정적·키네마틱·controller 대상과 프로젝트 공용 함수 사용은 거부하며 프리팹·compiled program 실행, AI schema, macOS/Windows validator와 버전 승격까지 연결했다. 전체 Node 585/585와 행동 13 체크포인트 회귀 12/12, 표적 Go 행동·AI·프리팹 검사, `go vet`, Windows production CPU validator·macOS source wiring, JS 문법·gofmt·diff 검사가 통과했다. 넓은 Go 선택은 Windows ARM64/x64 prefab export fixture가 필요한 엔진 버전 리소스 부재로 해당 테스트만 실패했다. 로컬 결과는 GitHub status check가 아니다. PR #41은 최종 head `72d789509b4fb3c3d0e3f16c6caf409521d5f576`에서 일곱 회차의 별도 PR Conversation 코멘트 리뷰를 거쳐 2026-12-07 06:59 UTC에 merge commit `93b42bb8b44deb90fdfdb6af2f3b99b684e06046`로 병합됐다. 마지막 리뷰 코멘트 #7474457199에는 추가 finding이 없다. PR #41 코드 head `5538e4d`에서 자동 실행된 Actions run #45는 문서 guard 성공 뒤 `package-release`에서 실패했다. Windows x64/ARM64 교차 빌드에서 세 그룹의 오류가 났다. `behavior_editor.cpp:99,198,679`의 `std::string::starts_with`는 설정된 C++17에서 지원되지 않고, `project_save_dialog.cpp`의 `behaviorui::forms`·`text`·`wide`·`migration` 식별자가 해석되지 않으며, `savegame_slots_dialog.cpp`와 `project_generations_dialog.cpp`의 `ListBox_*` 함수도 선언되지 않았다. 실패 위치는 모두 base와 같으며 `behavior_editor.cpp`의 PR 변경은 별도 catalog-version 검사 12→13 한 줄이다. run artifact를 보존했으며 Mac CPU 인수, Linux 전체 regression과 Windows host 검사는 건너뛰었다. [명령·로그·해시·플랫폼 한계](verification/phys03-angular-velocity-linux-20261207/summary.json). Xcode/Mac native build·GUI/GPU/device, Windows GUI/toolchain/device 인수는 Linux에서 검증하지 않았다.

> **2026-12-07 · Mac FunctionEditor 구문 blocker 수정:** PR #38에서 `native/desktop/macos/FunctionEditor.m:68` 문자열 기본값 뒤의 불필요한 `]`를 제거했다. PR #36 Actions artifact에서 수집된 기존 오류를 바로잡았으며 actor/number/boolean/string 기본값과 다른 입력 경로는 유지했다. 회귀 소스 가드는 Node 1/1 통과했다. 독립 리뷰 코멘트 #7472939636은 추가 finding 없음을 확인했고 최종 head `a03767ccf7667f42f0d6a72133a1c2b92fb674af`는 merge commit `7bd22c68a678cbe6ad40aaf2b872b51172ad4f7f`로 병합됐다. `[skip ci]`로 exact-head Actions run은 없다. Cloud Linux에는 Xcode/Apple SDK가 없어 실제 macOS build·GUI 인수는 여전히 미검증이다. [진단 artifact·수정·검증·제한](verification/macos-function-editor-syntax-linux-20261207/summary.json).

> **2026-12-07 · PHYS-03 PR #36 병합 마감:** 최종 head `661885226fafd9f7074813d2f5fd780992c32591`는 merge commit `7eee25d06520c3126d4f34545fb129a9641ccddd`로 병합됐다. 독립 리뷰 1차가 지적한 카탈로그 버전 11을 기대하던 QA wrapper 7개를 12로 갱신하고 회귀 가드를 추가했다. 별도 대화 코멘트 #7472671340의 2차 리뷰는 이전 P1 해결과 추가 actionable finding 없음을 확인했다. 로컬 quota-free Linux 검증은 통과했다. exact-head Actions run #47755658084의 변경 가드는 통과했지만 macOS package build는 `native/desktop/macos/FunctionEditor.m:68`의 불필요한 `]` 오류로 실패했고 Linux full regression·Windows host 단계는 건너뛰었다. 이 파일은 PR diff에 없고 base `199efe307e05c695f2c3178b7ad87f5ee76f68b2`와 동일하다. 후속 PR #38은 merge commit `7bd22c68a678cbe6ad40aaf2b872b51172ad4f7f`로 구문 오류를 수정했다. 실제 macOS 빌드 검증은 아직 미실행이다. [검증·리뷰·실패 artifact·플랫폼 경계](verification/phys03-linear-velocity-linux-20261207/summary.json).

> **2026-12-07 · PHYS-03 선속도 지정 행동 12 Linux 구현:** `setVelocity`는 활성·부착 동적 강체의 월드 XYZ 선속도(m/s)를 축별 -100~100으로 직접 설정하고 잠든 본체를 깨우며 각속도를 보존한다. 형식 13 프로젝트·형식 12 이상 장면의 행동 형식 12에서만 허용하며 controller·정적·키네마틱 대상과 프로젝트 공용 함수는 거부한다. 레벨·프리팹 행동과 compiled program 실행, Go/JavaScript·AI schema·Mac/Windows validator 및 버전 승격을 연결했다. 초기 표적 검사에서 확인한 형식 12 수식 상한·프리팹 저장 경계 누락을 보완했다. Node 76/76, Go 표적 normal/race 각각 3개, vet, Windows production CPU validator·macOS source check, 문법·diff가 통과했다. [근거·명령·외부 선행조건](verification/phys03-linear-velocity-linux-20261207/summary.json). Mac Xcode/native UI/player/manifest, Windows UI/toolchain/player/manifest, GPU·기기 검증은 미실행이다.

> **2026-12-07 · Mac helper 루트 소스 compile blocker 수정:** PR #28 merge commit `425c66b577502bf75d6576fc926919e529e4deca` 이후 `VRComponentTypesEditor`의 비공개 superclass ivar `_body` 접근 두 곳을 공개 `body` 프로퍼티로 바꿨다. Linux Node 회귀 가드 1/1이 통과했다. PR #29는 reviewer finding 두 건을 별도 댓글로 수정·재리뷰한 뒤 no-finding 댓글 #7470464801에서 검토를 마치고 merge commit `50ae704bda5fbb80a1605b96e388de8007b41eda`로 병합됐다. run #39 artifact는 `_body` 미선언 오류를 직접 보고했고, 수정 전 PR #28 head의 run #41은 Mac `package-release` 실패(artifact `16023993218`, SHA-256 `ee781031c48a47351eef32e2d95ee877e101e06fbdacbe4b16a53d67b32ec12f`)로 끝났다. 이 Cloud Linux에는 Xcode/xcrun이 없어 수정된 Objective-C의 Mac 컴파일을 검증하지 않았다. Mac Universal player·manifest v5 재생성 및 GUI/GPU·기기·패키지 재시작, Windows x64/ARM64 toolchain·manifest와 양쪽 실기기 인수는 남는다. [수정·표적 검사·원본 CI·리뷰 근거·제한](verification/macos-component-types-editor-linux-20261207/summary.json). PROJECT-04 현재 루트 Linux 근거는 [여기](verification/project04-current-head-linux-20261207/summary.json)에 있다. HTML persistent save는 별도 미지원 계약이다.

> **2026-12-07 · CORE-06 현재 루트 Linux lifecycle 재검증:** PR #16 이후 현 canonical root에서 Node lifecycle 방문/물리 표적 94/94, 실제 enginechild/studio Goja·host·프로세스 재개 6개가 통과했다. 제품 트리는 790개 파일(SHA-256 `e7c64b9d6992343719084b39c451d2c66469e3804bd4e7119e6ee697a58b02cb`), `build/workspaces/game-ui` 추적 제품 파일은 0개다. PR #28 `425c66b`와 Mac source correction PR #29 `50ae704`는 각각 review·merge가 확인됐다. Linux는 생성·접촉·삭제·비활성 전환·실제 물리/참조 정리·A→B→A·fresh-host save를 확인했다. macOS Xcode player/manifest rebuild와 실제 GUI/GPU·기기 수용, Windows x64/ARM64 toolchain/player/manifest 및 두 플랫폼의 반복 왕복/재시작 인수는 남는다. [현재 루트 명령·해시·범위·외부 조건](verification/core06-current-root-linux-20261207/summary.json).

> **2026-12-07 · AI-01 현재 루트 프로젝트 문맥 재검증:** PR #30 merge commit `290fca636f22bf45d1231577bdad31f3be813b16` 이후 동일한 canonical root에서 Go 표적 검사 normal 1.180초/race 9.018초, vet, Mac/Windows source wiring 20개가 통과했다. 기본 범위는 현재 레벨, 전체 프로젝트 문맥은 명시적 opt-in이며 512 KiB를 넘으면 요청을 거절하고 문맥을 자르지 않는다. 장면·규칙 변경은 현재 편집 레벨과 공용 함수에만 적용되고, 프로젝트 Game UI 변경은 별도 쓰기 대상으로 한 번에 저장·undo된다. 전체 프로젝트 문맥의 다른 레벨은 읽기 전용이다. 제품 트리는 790개 파일(SHA-256 `e7c64b9d6992343719084b39c451d2c66469e3804bd4e7119e6ee697a58b02cb`), 이전 중첩 경로의 추적 제품 파일은 0개다. PR #31은 리뷰 수정 2회를 거쳐 head `b296916d231d552bd495de1b27032e12614c5c95`에서 no-finding 리뷰 코멘트 #7470861394를 받고 merge commit `b6277991ce2b7760b1b554db9de9f30a7544a382`로 병합됐다. 정확한 head에 Actions run/status는 없었다. 실제 OpenAI/Ollama 제공자 및 Mac/Windows native UI 인수는 미실행이다. [현재 해시·정책·명령·플랫폼 조건](verification/ai01-current-root-linux-20261207/summary.json).

> **2026-12-07 · PROJECT-04 현재 루트 소스 재검증:** 제품 소스 789개 파일의 현재 트리 지문은 `9cd165eb08f1369bbf1e8e63699943e15e1f0c6f51e447eb68b7072ba688e4ed`다. PROJECT-04 관련 소스 15개는 최신 전체 Linux 실행의 commit `44f5346`와 모두 바이트 단위로 같다. 이전 세이브게임 기준보다 형식 13 저장 콘텐츠 지문을 허용하는 두 파일 변경도 해당 전체 실행에 포함됐다. 현재 루트에서 세이브게임/프로젝트 저장 Go 표적 검사는 normal 38.182초, gameplayer 39.085초, race 408.493초, 저장 패키지 단독 검사와 vet까지 통과했다. race 첫 실행은 `/tmp` 공간 부족으로 TempDir를 만들지 못했으며 `/dev/shm`으로 재실행해 통과했다. 12월 6일 전체 29개 명령 결과는 source commit `44f5346`의 근거로 구분한다. Mac helper의 `_body` 소스 오류는 아래 수정 기록을 따른다. Mac Universal player·manifest v5 재생성 및 실기기 GUI/GPU·파일시스템·패키지 재시작 인수와 Windows toolchain 인수도 남는다. [현재 루트 해시·검증·선행조건](verification/project04-current-head-linux-20261207/summary.json). HTML persistent save는 별도 미지원 계약이다.

> **2026-12-07 · WORLD-01 최신 루트 재검증:** PR #16 이후 canonical 제품 루트에서 7개 방문·복원 관련 파일의 Node 표적 검사를 94/94 통과했고, 실제 UI/비UI host 왕복·별도 프로세스 재개 3개와 컴파일된 Goja checkpoint 복원 3개가 통과했다. 대상 루트 트리는 789개 제품 파일, SHA-256 `9cd165eb08f1369bbf1e8e63699943e15e1f0c6f51e447eb68b7072ba688e4ed`; 현재 `main`에는 `build/workspaces/game-ui` 아래 추적 제품 파일이 0개다. 기존 WORLD-01 실행 및 최신 전체 QA와 달라진 충격량 물리 파일은 이번 표적 검사에 포함했다. Mac helper는 run #39/#41 당시 `ComponentTypesEditor.m:12,14` `_body` 오류로 막혀 있었다. 소스 접근 수정은 위 기록에 반영했고, Mac Xcode/player·manifest 재생성과 Windows toolchain·양 OS 실기기 인수는 남아 있다. [정책·현재 루트 해시·검사·플랫폼 선행조건](verification/world01-current-root-linux-20261207/summary.json).

> **2026-12-07 · PHYS-03 동적 강체 중심 충격량 구현·Linux 검증:** 행동 형식 11 `impulse`를 추가해 활성·부착 동적 강체의 질량 중심에 월드 XYZ 선형 충격량(kg·m/s, 축별 -100~100)을 적용한다. 정적·키네마틱·controller 대상과 프로젝트 공용 함수는 거부하며 레벨·프리팹 행동, 로컬 함수 및 compiled program 동작에서 사용할 수 있다. opaque actor input은 `body` 또는 `collider` 기능 요구가 있어야 하며 `controller` 보장은 거부한다. 알려진 레거시 `Object.Body` 동적 본체와 `requiresCollision:true` 함수 인자는 유지하고, 실제 입력이 동적·비조작 대상인지는 바인딩 뒤 런타임에서 다시 검사한다. 프로젝트 형식 13·장면 형식 12 저장 경계, 프리팹 해석·런타임 하향 변환, AI schema, Mac·Windows 네이티브 검증 소스를 연결했다. 프리팹 병합에서 행동 형식 9+의 필수 빈 `stateMachines` 배열을 보존하지 않던 경로, 잠든 강체가 충격량 뒤에도 정지 상태로 남던 문제와 추상 actor input이 검증기에서 거부되던 문제를 수정했다. 2차 리뷰의 레거시 Object.Body·requiresCollision 호환성 및 collider+controller 입력 허용 문제를 수정했다. 정확한 코드 head `4c8b7dc` 재리뷰에서는 추가 지적이 없었다(PR 코멘트 #7469198473). 후속 문서 리뷰 #7469277399가 잡은 오래된 대기 상태와 실패 artifact 개수 불일치는 이 기록에서 바로잡았다. Linux Node 81/81(물리·행동·공용 함수·compiled program 형식/실행), 표적 Go 4개, `go vet ./internal/studio`, Windows native CPU 버전 승격·C++ 컴파일, JS 문법·diff 검사가 통과했다. PR head `07c14b7` run #29, 수정 코드 commit `6b4c312` run #30, 현재 구현 head `3323e3e` run #33 모두 macOS helper 빌드에서 실패했다. 실패 run 세 건의 artifact에서 base의 `ComponentTypesEditor.m:12,14`가 `_body` 미선언을 참조한 것으로 확인했다. 해당 파일은 이번 PR diff에 없고 루트 승격 전 nested 소스부터 존재했다. 이 실패는 별도 수정 작업으로 남긴다. 그 뒤 문서 전용 head `ab67f19`의 run #32와 `4c8b7dc`의 run #34는 문서 guard만 통과하고 플랫폼 QA 작업은 건너뛰었다. PR #26 문서 마감 head `d93d49d`의 run #37은 문서 guard 통과 후 같은 기존 Mac helper `_body` 오류로 실패했으며 Linux·Windows QA는 건너뛰었다. Mac AppKit·Windows prefab UI harness와 GUI/GPU·실기기 물리 인수는 미실행이다. PR #25는 최종 검토 head `07e99238ddb381d7c50ef02908cba2ffe4213ce7`에서 2026-12-07 01:55 UTC에 merge commit `d8ad52d27992f5998f3fe024d7de63867258f889`로 병합됐다. 코드 재리뷰와 후속 문서 검토의 별도 PR 코멘트에는 추가 actionable finding이 없다. PHYS-03 전체는 진행 중이다. [실행 로그·리뷰·CI 실패·플랫폼 경계](verification/phys03-world-impulse-linux-20261207/summary.json).

> **2026-12-06 · PHYS-02 mesh-to-mesh overlaps PR #21 병합:** 행동 형식 10 `overlaps(actorA, actorB)`에서 static mesh 삼각형 표면 교차를 검사한다. 5라운드 별도 PR 대화 댓글 리뷰에서 퇴화면, 중복면, 고유 면 8,192개 최악 후보 수, 거의 평행한 교차 누락을 고쳤고 마지막 리뷰에서 발견 사항이 없었다. 최종 head `0216448f697de3d49652626034ee4cb11c12b12e`는 merge commit `bde492610d0b9e17e78bfe7216ae5e3e8c780844`로 병합됐다. 전체 Node 566/566, 물리·수명·표현식 표적 50/50, 실제 컴파일 Goja overlaps 및 AI schema 표적 2/2, `go vet`, 문법·diff 검사가 통과했다. GitHub run #22는 macOS `package-release` 종료 코드 1로 실패했고 Actions 저장 용량 초과로 원시 로그 artifact도 업로드되지 않아 원인을 확정할 수 없다. 재실행은 하지 않았다. Linux 결과는 GitHub status check가 아니다. [로그·리뷰·병합·범위](verification/phys02-mesh-overlaps-linux-20261206/summary.json). 남음: renderless collider/trigger 뷰포트 gizmo와 부모 변환/실제 결과 대조, macOS·Windows native build·GUI/GPU·실기기 인수.

> **2026-12-06 · PHYS-02 renderless 영역 뷰포트 미리보기 PR #23 병합:** 선택한 일반 엔티티의 collider/trigger를 청록색·주황색으로 표시하고 플레이 중에는 감춘다. 상자·구·캡슐·정적 메시·compound parts의 월드 형상을 부모 affine/shear 아래 실제 physics shape와 비교했다. 세 차례 별도 PR 코멘트 리뷰(#7466946912, #7467104686, #7467283699)를 거쳤다. native snapshot 윤곽선 누락과 카메라 방향 ribbon 문제를 3면 3D prism으로 고쳤고, 마지막 리뷰에서 추가 finding이 없었다. 최종 head `e8a8346184673b668a964d435c2a08585ef6eaaa`는 merge commit `445fca24aad5ad74194194131d2b78d9f548ff9d`로 병합됐다. Linux 표적 엔진 13/13·전체 Node 567/567·문법/diff 검사가 통과했다. exact-head Actions run #47717869275는 change guard 통과 후 macOS `package-release` exit 1, artifact quota로 증거 업로드 실패, Linux/Windows 후속 검사 건너뜀이다. 원시 패키징 로그가 없어 원인은 미확정이며 재실행하지 않았다. 로컬 결과는 GitHub status check가 아니다. [리뷰·세 run·검증·병합 근거](verification/phys02-renderless-gizmos-linux-20261206/summary.json). 형상 드래그 authoring handles는 EDIT-02 작업으로 분류한다. PHYS-02의 Mac/Windows native GUI·GPU/device 인수는 남아 있다.

> **2026-12-07 · 제품 소스 위치 통합 완료:** 최신 개발본 `build/workspaces/game-ui`의 제품 소스·테스트·도구·포함 리소스를 저장소 루트로 승격하고 중복 제품 트리를 제거했다. PR #16 병합 commit `7765219fd72f5802fe4e82ed0bc262c9a20e93d5` 이후 현재 `main`에서 루트 제품 소스 789개를 추적하고, 이전 경로 아래에는 추적 제품 파일이 0개다. 루트 전용 예제와 진행·검증 문서, 과거 QA 입력은 보존했다. 기존 기록에 남은 `build/workspaces/game-ui` 경로는 그 시점의 입력·실행 위치를 가리키며 현재 개발 경로가 아니다. [검증·리뷰·병합 근거](verification/project-root-layout-20261207/summary.json).

> **2026-12-06 · PHYS-02 정적 메시 PR #17 병합 마감:** 두 차례 별도 PR 대화 코멘트 리뷰를 거쳤다. 첫 검토에서 확인한 평면 메시의 0폭 축 동작을 계약·설명서·회귀 검사에 반영하고, 재검토에서 추가 발견 사항이 없음을 확인했다. 최신 검토 head `2e3aac60aa2ea0cbe6d5ba2eaff71747cad69817`를 merge commit `51ea1cb1becd18977e1d9177bdc8b4c08c9ddc7f`로 병합했다. Cloud Linux `npm test` 559/559, 표적 Node 66/66, Go validator/catalog, vet, JS 문법과 diff 검사가 통과했다. 현재 head의 GitHub Actions workflow run과 status는 없으며 로컬 검증은 GitHub status check가 아니다. [구현·원로그·리뷰·병합 근거](verification/phys02-static-mesh-linux-20261206/summary.json).

> **2026-12-06 · PHYS-02 복합 collider Linux 구현:** 일반 box/sphere/capsule collider에 collider-local 자식 형상을 최대 7개 추가해 Cannon body당 총 8 shape까지 연결했다. 각 파트는 전체 크기·중심·XYZ 회전을 가지며 body 질량·재질·충돌 필터를 공유한다. parent affine 변환 아래 offset·회전·크기 반영, shape별 접촉 ordinal의 checkpoint 저장/새 월드 복원, Go/JS 검증, catalog v10 AI schema, macOS/Windows component form JSON 입력, 계약/설명서를 갱신했다. 표적 Node 24/24, 전체 Node 561/561, strict AI schema·catalog Go 표적 검사와 vet 통과. 전체 Go package는 기능 회귀는 통과했으나 Mac/Windows 배포 템플릿 artifact 누락으로 3개 테스트 그룹에서 실패했다. [검증 로그·해시·플랫폼 한계](verification/phys02-compound-linux-20261206/summary.json). 남음: mesh-to-mesh `overlaps`, renderless 영역의 뷰포트 표시·편집과 부모 변환/실제 결과 대조, Mac/Windows native build·GUI/GPU·실기기 인수.

> **2026-12-06 · PHYS-02 compound collider PR #19 병합 마감:** PR #19의 마지막 리뷰 대상 head `5363f5b4b43f5ce2bab33f9d7fce80d17ac780ed`를 merge commit `cd6afd703e0e340bab9ac880427bf25da17a25df`로 병합했다. 세 차례 별도 PR 대화 코멘트 리뷰에서 catalog v9 잔여 assertion 4곳과 prefab Windows fixture 설명 1곳을 찾아 모두 v10 기준으로 수정했고, 마지막 재리뷰에 남은 actionable finding이 없었다. Linux `npm test` 561/561, 표적 Node 24/24, strict AI schema·native source-contract Go 표적 6개, vet, JS/Python syntax, gofmt와 diff 검사가 통과했다. 전체 `go test ./internal/studio`는 실행됐으나 Linux 트리에 없는 Mac `Contents/Resources/engine.json`와 Windows VERSIONINFO 배포 산출물이 필요한 세 테스트 그룹이 실패했다. PR head에 `pull_request` workflow run과 status check는 없고 로컬 결과를 GitHub check로 게시하지 않았다. [검증·리뷰 코멘트·병합 근거](verification/phys02-compound-linux-20261206/summary.json).


> **2026-12-06 · PHYS-02 정적 메시 collider Linux 구현:** 일반 엔티티의 collider가 inline model 또는 project asset의 삼각형 메시를 사용할 수 있다. `mesh`는 static body에서만 허용하며 경계 상자에서 폭이 있는 축을 authored size로 정규화하고 평면인 축은 두께 없이 유지한 뒤 collider offset과 오브젝트/부모 affine 변환을 적용해 Cannon Trimesh로 굽는다. 구 collider의 Cannon triangle 접촉과 box/capsule collider·trigger의 0.02-unit prism 접촉을 구현했다. Go/JavaScript 작성 검증과 공용 native/AI catalog를 갱신했다. 표적 Node 물리·형식·수명 검사 66/66, 전체 Node 회귀 559/559와 Go validator/catalog 표적 검사가 통과했다. Cannon 접촉·체크포인트 새 월드 복원·octree 변경 탐지·inline/asset source·affine 변환을 포함한다. [검증 근거](verification/phys02-static-mesh-linux-20261206/summary.json). 남음: mesh-to-mesh overlaps 질의 지원, compound collider authoring/runtime, renderless 영역 편집·뷰포트 기즈모와 부모 변환/실제 결과 일치, AppKit/Win32 build·GUI/GPU·지원 기기 인수.

> **2026-12-07 · QA-02/PR #13 병합 마감:** PR #13은 42개 커밋·1,009개 파일이 포함된 누적 PR이었고, 최종 head `1413d990382b6a18914e159160e8d7aaab12cb31`에서 main merge commit `df86c295d90be58b20e3127ccc84077d04200b4f`로 병합됐다. 제출 리뷰·인라인 리뷰 스레드·대화 코멘트와 해당 head의 `pull_request` workflow run·combined status는 없었다. quota-free 전체 Linux 검증은 제품 소스 `44f5346ba4dabd244903b2cdff4ef937c30e6d9b`에서 29/29 명령 통과(2,169.714초, Node 554/554)했으며 Mac/Windows artifact 의존 테스트 4개를 명시 제외했다. Actions quota, Docker 컨테이너, 사용자 Mac 파일은 사용하지 않았다. 로컬 결과를 GitHub status check로 게시하지 않았다. [전체 실행](verification/local-linux-ci-qa02-pr13-fixed-current-20261207/summary.json) · [병합·상태 확인](verification/qa02-pr13-merge-closeout-20261206/summary.json). 이후 작업은 한 단위당 별도 PR, 서브에이전트 리뷰, 수정·재리뷰 반복, 병합 상태 확인 후 다음 단위 순서로 진행한다. 절차는 루트와 최신 개발본 `AGENTS.md`에 기록했다.

> **2026-12-07 · AI-06 명시적 구조화 출력 기능 시험:** 기존 저장된 연결 확인은 메타데이터만 요청하고 토큰을 쓰지 않는 동작으로 유지했다. 별도 사용자 동작은 OpenAI Responses 또는 Ollama에 고정 합성 문구와 strict `{ok:true}` schema만 보내며, 출력 한도는 각각 32/16 토큰·시간 제한은 20초다. 프로젝트·장면·편집 데이터는 입력되지 않고, 성공·검증 실패 모두 provider가 보고한 토큰 사용량을 표시하며 비용은 응답에 청구액이 없어 미보고로 둔다. 로컬 명령 모드에서는 버튼을 숨기거나 비활성화하고 API도 remote probe를 건너뛴다. 정상/race Go 표적 각 6개, vet, JS syntax, HTML parse, native source wiring 11개 및 diff 검사가 통과했다. PR 생성 이벤트로 자동 실행된 [GitHub Actions #42](https://github.com/zxcv859500/vibereal/actions/runs/47746970377)는 정확한 head `fc8a498`의 macOS `package-release`는 helper 빌드에서 `native/desktop/macos/BehaviorValidation.m:147:12`의 `compositeType` 미선언 오류로 실패했다. 해당 파일은 PR 변경이 없어 기존 소스 제한이며, 후속 Mac 인수·Windows·Linux jobs는 건너뛰었다. 재실행하지 않았고 로컬 검증 근거와 구분한다. 실제 OpenAI/Ollama 자격 증명·비용, macOS AppKit 또는 Windows GUI 빌드는 로컬 Linux에서 확인하지 않았다. [근거·명령·소스 해시·제한](verification/ai06-capability-probe-linux-20261207/summary.json).

> **2026-12-06 · 당시 QA-02 작업 단위 PR·병합 게이트 감사:** PR #13은 `56fcf90a2704277ff13018e82b343947e1523b59` 기준 open/unmerged이며 39개 커밋·948개 파일(+398,609/-1,208)을 포함한다. 여러 구현 단위를 누적한 상태라 작업 단위별 PR이 아니며, 제출 리뷰·현재 head workflow run/status check도 없다. 29개 명령 전체 quota-free 실행은 과거 `134d9d3` snapshot 근거이고 현 head 전체 재실행은 없다. 최신 head에서 새 작업을 시작하지 않도록 시간당 condition watch의 지시를 병합 게이트로 갱신했다. 새 작업은 단위별 PR로 분리하고 병합 뒤에만 다음으로 간다. [현재 PR 범위·검증 경계·자동화 상태](verification/qa02-pr-work-unit-gate-20261206/summary.json).

> **2026-12-06 · QA-02 PR current-head 회귀 수정:** `f85fe76` 실행에서 fresh editor 첫 open/save 경계와 v7 catalog assertion이 실패했다. `44f5346`에서 수정 후 targeted 검사와 최신 29-command suite가 통과했다. 최초 실행은 race를 75.84초 진행한 뒤 중단됐다. 이번 수정 head의 전체 결과와 제한은 별도 근거에 보존했다. [발견·수정·로그](verification/qa02-pr13-first-open-fix-20261206/summary.json).

> **2026-12-06 · AI-04 Linux headless 자동 플레이 수직 경로:** `POST /api/playtest/run`에서 자연어 계획은 OpenAI/Ollama 구조화 출력으로 만들거나 같은 경계의 계획 JSON을 직접 지정할 수 있다. 허용 키·상호작용과 최대 32단계/30초를 검증한 뒤 별도 enginechild에 입력을 보내 변수·액터·게임 상태를 확인한다. source project는 수정하지 않으며 결과는 앱 데이터 `playtests/` 아래 100개·파일당 1 MiB로 제한해 저장한다. strict JSON/한도 검사와 실제 child 입력·assertion·보고서 저장을 포함한 표적 Go 검사 및 `git diff --check`가 통과했다. 화면/UI 프로젝트는 지원하지 않고 거부하며 실제 OpenAI/Ollama 생성과 Mac/Windows native UI·패키지/GPU 인수는 제공자와 플랫폼 환경에서 남는다. [근거·명령·source hashes·한계](verification/ai04-headless-playtest-linux-20261206/summary.json).

> **2026-12-06 · AI-05 Linux 서버·웹 제작 화면 구현:** 자동 플레이 보고서 v2에 계획·단계별 입력·assertion 실제값·실패 단계/phase를 저장하고 규칙·행동 출처에 연결해 진단한다. `POST /api/playtest/repair`는 같은 소스 해시를 요구하고 제한된 AI 변경안을 임시 프로젝트에서 동일 계획으로 재검사하며 원본은 변경하지 않는다. 웹 화면에서 검사 실행·실패 원인 표시·후보 생성·기존 변경안 검토/승인을 연결했다. Go 표적 테스트와 vet, 편집기 회귀 9/9, JS 문법 검사와 전체 Node 544/544가 통과했다. 실제 OpenAI/Ollama 생성은 자격 증명/제공자 인수, Mac/Windows GUI·패키지/GPU는 해당 툴체인·기기가 필요하다. 현재 브라우저 장면 경로에는 공용 UI 프로젝트 문맥이 없어 해당 프로젝트는 API에서 거부된다. [구현·검증·제한](verification/ai05-playtest-repair-linux-20261206/summary.json).

> **2026-12-06 · PHYS-01 controller-ground contact 회귀 수정:** ground body는 authored body ID 목록에 없어서 controller의 contactBegin/contactEnd에서 누락되던 경로를 보완했다. ground와 controller의 collision group/mask가 양방향으로 허용할 때 source 이벤트에 포함한다. 단독 검사 1/1과 전체 Node 544/544 통과. [원인·수정·검증](verification/phys01-controller-ground-contact-linux-20261206/summary.json). macOS/Windows native build·GUI/GPU·실기기 인수는 해당 플랫폼 툴체인·기기가 필요하다.

> **2026-12-06 · AI-06 이름 있는 제공자 프로필:** OpenAI/Ollama마다 최대 20개의 프로필을 이름으로 저장·선택·갱신·삭제할 수 있다. 각 프로필은 모델과 주소만 포함하고 OpenAI 키는 기존 OS 자격 증명 저장소에서 공급자 프로필 전체가 공유한다. 파일에 저장된 잘못된 모델/주소, 알 수 없는 공급자, 이름 및 오래된 active 선택을 읽을 때 정규화·제거한다. 인증된 삭제 API와 웹 설정 화면에 프로필 선택·생성·삭제를 연결했다. Go 표적 5개, `go vet`, 편집기 Node 12/12, JS syntax, HTML parse, diff 검사가 통과했다. live provider 및 Mac/Windows UI는 확인하지 않았다. 모델 기능 진단, 추가 provider/custom endpoint와 키 전송 대상 정책, 신뢰된 요율 기반 비용 정보, 실제 provider·native 인수는 남는다. [구현·검증·해시·제한](verification/ai06-named-profiles-linux-20261206/summary.json).

> **2026-12-06 · AI-06 공급자 토큰 사용량 표시:** OpenAI Responses `input_tokens/output_tokens/total_tokens`와 Ollama `prompt_eval_count/eval_count`를 응답에서 읽고 단계형 에이전트 여러 호출도 합산한다. 성공 결과뿐 아니라 모델 출력 검증 실패 응답에도 수치를 반환해 웹 오류·자동 플레이·수정 결과와 macOS/Windows 검토 미리보기에 표시한다. 일부/미보고 응답은 구분한다. 비용은 현재 생성 응답에서 청구액·요율을 받지 않으므로 계산하지 않고 미보고로 표시한다. Go 표적, `go vet`, 편집기 Node 11/11, JS 구문과 diff 검사가 통과했다. 실제 제공자 요청 및 native 화면 실기기는 검사하지 않았다. [구현·검증·리뷰·해시](verification/ai06-provider-usage-linux-20261206/summary.json).

> **2026-12-06 · AI-06 연결 확인·호환성 오류 진단:** 연결 확인은 OpenAI 모델 메타데이터 조회 또는 Ollama `/api/show`만 실행하고 `tokenUsage=not_used`를 보고한다. 생성 및 구조화 출력 호환성은 `not_tested`로 명시해 연결 확인이 토큰을 쓰는 테스트 생성을 몰래 실행하지 않게 했다. 모델 조회의 HTTP 400은 구조화 출력 미지원과 구분하고, 실제 `/responses`·`/api/chat` 요청에서 HTTP 400이 발생하면 구조화 출력 확인을 안내한다. 401 키 오류와 403 권한 오류도 별도 설명한다. Ollama 빈 모델 메타데이터는 성공으로 처리하지 않는다. 집중 Go 4개, `go vet`, gofmt 및 diff 검사가 통과했다. 실제 provider generation은 확인하지 않았다. [구현·검증·해시·범위](verification/ai06-compatibility-diagnostics-linux-20261206/summary.json).

> **2026-12-06 · PHYS-01 충돌 그룹·마스크 Linux 구현:** 최신 개발본의 collider에 선택적 `collisionGroup`/`collisionMask` signed 32비트 필드를 연결했다. Cannon은 두 본체의 양방향 비트 교집합이 있을 때만 접촉하고, 범용 trigger volume·contact 이벤트도 같은 필터를 적용한다. `collision.enabled`는 런타임 mask를 0으로 껐다가 원래 제작 mask로 복구하며 physics/behavior checkpoint에서도 값과 작성 권한을 검사한다. Node 표적 60/60, Goja/Go 표적 6/6, JavaScript 문법 검사와 diff 검사가 통과했다. 1차 실행에서 옛 컴포넌트의 필터 키 누락을 필수로 거부한 회귀를 발견해 선택 필드로 수정하고 같은 60개 검사를 다시 통과했다. [명령·로그·해시·코드/기획 검토·미확인 환경](verification/phys01-collision-filters-linux-20261206/summary.json). Mac/Windows 폼 실제 빌드·화면은 각각 AppKit/Xcode·Win32/Windows 툴체인과 기기가 필요해 확인하지 않았다.

> **2026-12-06 · PHYS-01 광선 질의 Linux 연결:** 프로젝트 13·행동 9에 `raycast(actor, dirX, dirY, dirZ, distance) → actor|null`을 추가했다. 본체 중심에서 월드 방향으로 정규화해 0.05~64 범위를 검사하고, 원본 본체는 제외하며 가장 가까운 충돌체를 양방향 group/mask 규칙으로 찾는다. 비활성·준비 중 본체는 결과에 들어오지 않고 일반 지면은 액터 결과가 아니므로 가장 먼저 맞으면 null을 돌려준다. Cannon broadphase/월드 상태를 바꾸지 않는 CPU 질의 경로를 쓴다. Node 51/51, 실제 컴파일 후 Goja 실행에서 가까운 허용 액터 선택, Go 타입 검증 2개와 JS 문법/diff 검사가 통과했다. [명령·로그·파일 해시·범위](verification/phys01-ray-query-linux-20261206/summary.json). 이 기록 시점에는 일반 형상 overlap 수식이 남아 있었고 아래 PHYS-01 진행 항목에서 Linux 구현했다. Mac/Windows 네이티브 폼/실기기 인수는 남는다.

> **2026-12-06 · PHYS-01 일반 형상 겹침 질의 Linux 구현:** 프로젝트 형식 13·장면 형식 12의 행동 10 `overlaps(actorA,actorB) → boolean`을 연결했다. 실제 Cannon collider/controller box·sphere 쌍을 검사하고 양쪽 group/mask, active/attached 상태를 적용한다. actor body가 없는 수식은 저장 전에 거부하며 비활성·분리된 대상은 false다. 반복 가능한 Cannon Narrowphase scratch를 별도로 사용해 world broadphase·접촉 목록·본체 위치·속도 상태를 변경하지 않는다. Node 표현식/물리 검사 34/34와 Go 표적 테스트 4개(실제 컴파일 Goja 실행·AI 액션 스키마 포함), `go vet`, Windows CPU 버전 승격과 macOS 소스 연결 검사가 통과했다. [명령·로그·해시·검토·범위](verification/phys01-shape-overlap-linux-20261206/summary.json). Mac AppKit/Xcode·Windows GUI/실기기/GPU 인수는 해당 OS 도구와 기기가 필요해 Linux에서 완료 처리하지 않았다.

> **2026-12-06 · AI-03 웹·네이티브 staged preview 통합:** 웹은 검증된 AI 변경을 의미 있게 비교하고 승인 후 한 번의 undo 기록으로 저장한다. macOS/Windows native host도 외부 AI 계획을 메모리 후보로 대기시킨 뒤 검토 창에서 승인/폐기하도록 연결했다. 적용 때 base project revision과 저장 파일 revision을 다시 확인하고, 삭제·변경된 외부 프로젝트에 오래된 후보를 덮어쓰지 않는다. 화면에는 최대 40개 변경과 생략 개수를 표시하며 모델 geometry와 PNG 원문은 노출하지 않는다. AI 및 프로젝트 함수 표적 Go normal/race, vet, Node 8/8, JS syntax, native source wiring 및 `git diff --check`가 통과했다. 추가 전체 `internal/studio` normal run(116.345초)은 AI와 무관한 플랫폼 artifact 테스트 세 그룹에서 실패했다: Mac template의 `engine.json`과 Windows template의 엔진 버전 리소스가 없다. [실패 로그](verification/ai03-staged-preview-linux-20261206/go-studio-full-normal.log). AppKit/Win32 실제 빌드·GUI, 실제 OpenAI/Ollama 생성은 macOS/Windows toolchain/device와 provider 연결이 필요해 남아 있다. [통합 명령·로그·source hashes·정확한 플랫폼 제한](verification/ai03-staged-preview-linux-20261206/summary.json); [웹 단계의 선행 기록](verification/ai03-web-preview-linux-20261206/summary.json).
>
> **2026-12-06 · AI-01 Linux 전체 프로젝트 문맥:** 설정 기본값은 기존 전송 동작을 유지하고, 사용자가 전체 프로젝트 범위를 선택하면 모든 레벨의 장면·규칙·프리팹·에셋 사용 위치를 추가한다. 레벨 ID로 같은 이름의 대상을 구분하며 제안은 현재 편집 레벨과 공용 함수에만 적용한다. 추가 전체 프로젝트 문맥 JSON이 512 KiB를 넘으면 보내지 않고 거부한다. Go normal/race 표적 검사, `go vet`, macOS/Windows 설정 연결 source check 11개가 통과했다. AppKit/Win32 실제 빌드·GUI와 OpenAI/Ollama 실요청·사용자 인수는 해당 툴체인/기기/API 자격 증명에서 남는다. [구현 범위·명령·해시·플랫폼 제한](verification/ai01-project-context-linux-20261206/summary.json).

> **2026-12-06 · WORLD-01 방문·저장 정책 Linux 마감:** 방문 사이 동적 객체 집합·세대/참조·적용 변환·활성/삭제·행동 변수/once·카메라·수집 점수·남은 카운트다운은 유지하고, 동적 물리 운동 상태는 초기 배치로 되돌린다. 이탈 시 wait/이름 작업/tween은 취소하며 이미 적용한 값만 남긴다. 활성 월드 세이브는 물리·행동/UI 진행을 새 host에서 복원하고 방문 sidecar를 새 session에 연결하되 취소된 작업은 되살리지 않는다. Node 87/87, 실제 UI/비UI host 포탈 왕복 및 별도 프로세스 save 재개 3개, 실제 Goja simulation/physics/UI checkpoint 3개가 통과했다. [정책·명령·소스 해시·로그](verification/world01-visit-policy-linux-20261206/summary.json). macOS Xcode/xcrun과 Windows x64/ARM64 빌드·기기에서의 GUI/GPU·종료/재실행 인수는 외부 선행조건이다. HTML persistent save는 미지원이다.

> **2026-12-06 · CORE-06 Linux 동적 객체 수명 마감:** 최신 개발 소스의 실제 Goja child/world/behavior/UI visit와 host A→B→A/save process restore 6개, Node의 physics spawn/contact/destroy/deactivate/rollback·revisit 검사 87/87이 통과했다. 생성·접촉·삭제와 참조/충돌체 정리, 방문 상태 정책 및 fresh-host 저장 경계를 Linux CPU로 확인했다. [현재 명령·소스 해시·결과](verification/core06-linux-lifecycle-20261206/summary.json). 같은 소스 Mac Universal·Windows x64/ARM64 player 템플릿 재생성, 실제 native GUI/GPU와 지원 기기 반복 왕복/재시작은 각 OS toolchain/device가 필요하다.

> **2026-12-06 · PROJECT-03 자동 및 이름 지정 복구 지점:** 자동 세대는 변경 전 SHA-256 문서를 5분 간격·최대 5개·128 MiB로 보관한다. 이름 있는 복구 지점은 자동 회전과 별도 저장소에 최대 10개·총 256 MiB까지 저장하고, 복구 전 이름 확인·요청 상관 응답을 거치며 선택 삭제할 수 있다. 두 형식 모두 복구 전에 checksum·프로젝트 형식을 다시 검사한다. 최신 Linux Go 표적 normal/race(0.268초/2.898초), `go vet`, portable C++ model 25개와 macOS/Windows source wiring 15개가 통과했다. [자동 세대 결과](verification/project03-generations-linux-20261206/summary.json), [이름 있는 지점 구현·검증·해시](verification/project03-checkpoints-linux-20261206/summary.json). AppKit/Win32 실제 빌드·창 조작, 강제 종료/전원 손실·디스크 부족·지원 OS 파일시스템 인수는 남았다. 이름 있는 지점은 최대 80자 이름이며 프로젝트 문서만 보관하고 앱 설정·자격 증명은 포함하지 않는다.

> **2026-12-06 · QA-02 수정된 PR #13 소스의 quota-free 전체 실행:** PR 소스 commit `134d9d3`의 `build/workspaces/game-ui` 787개 파일(트리 SHA-256 `651e8c52a873b5892600d187379e42eb6e0c3de894d5415dcd850ee0524d2ff1`)을 host-local `/dev/shm`에서 실행해 29/29 명령이 통과했다. 총 2,088.335초: Go normal/gameplayer/race 160.357/159.462/1,583.496초, `go vet` 2.903초, Node 527/527, Python/portable 검사가 모두 통과했다. race 중 `internal/studio`는 1,219.250초였고 가장 느린 테스트는 실제 authoring host/child/actor 왕복 146.79초였다. 첫 전체 run은 현재 Go 소비자의 sceneVersion 13과 오래된 Python 기대값 12가 어긋나 실패했다. 기대값과 release 문서를 13/contract5에 맞춘 뒤 16/16 표적 Python 검사와 전체 suite가 통과했다. Mac/Windows stale template에 묶인 네 Go 테스트는 명시 제외했다. [최종 전체 결과·로그·duration profile·해시](verification/local-linux-ci-qa02-pr13-fixed-20261206/summary.json), [첫 run의 실패와 수정](verification/local-linux-ci-qa02-pr13-current-20261206/summary.json). Actions, Docker container, Mac SDK/파일은 사용하지 않았으며 macOS/Windows build·GUI/GPU·실기기 인수는 포함되지 않는다.

> **2026-12-06 · QA-03 Linux 대형 프로젝트 표적 부하:** 선택형 통합 검사가 format 17 프로젝트 256레벨 × 256객체(65,536객체, 10,363,609 bytes)를 만들고 임시 파일 저장·읽기·검증·byte-stable 직렬화 왕복 3회를 통과했다. normal 8.369초, race 72.938초이며 기본 regression에서는 0.004초에 의도대로 skip된다. [작업량·명령·결과](verification/qa03-large-project-linux-20261206/summary.json). 3회 Linux tmpfs/local temp 부하는 장시간 soak가 아니며 저장 프로젝트 복구, GPU/device-loss, GUI, Mac/Windows 파일시스템 인수는 남아 QA-03은 진행 중이다.

> **2026-12-06 · QA-03 손상 OBJ 거부 경로:** enginechild Goja job handler의 표적 검사가 정상 삼각형 OBJ를 받아들이고 빈 입력, NaN 좌표, 범위 밖 면, 미지원 선 요소, 2 MiB 초과 입력을 거부했다. normal 0.997초/race 10.260초이며 기본 회귀에서는 0.003초에 skip된다. [검증 범위·한계](verification/qa03-corrupt-obj-linux-20261206/summary.json). 별도 프로세스 IPC, 저장 프로젝트 복구, native GUI와 GPU/device-loss 인수는 포함하지 않는다.

> **2026-12-06 · QA-03 desktop-child OBJ import 경로:** 파일 읽기→desktop operation→별도 test-binary child/enginewire→scene 검증의 opt-in 검사가 정상 OBJ를 저장 가능한 asset으로 반환하고 다섯 손상 입력은 부분 scene 없이 거부했다. normal 0.771초/race 13.474초이며 기본 회귀에서 0.004초에 skip된다. [명령·범위·한계](verification/qa03-corrupt-obj-desktop-linux-20261206/summary.json). 실제 native GUI·앱 패키지와 child crash 중단 검증은 별도다.

> **2026-12-06 · PR #13 완료 감시 당시 상태:** PR #13은 open/mergeable 상태다. 현재 `[skip ci]` head에는 `pull_request` workflow run이 없다. 자동화 도구에 event trigger/webhook schema나 Codex 대화 wakeup endpoint가 없어 즉시 이벤트 연결은 불가능하다. 대신 최신 head에 하나 이상의 workflow run이 생기고 전부 종료되었을 때 이 대화를 재개하는 시간당 condition watch가 연결돼 있다. run이 없거나 진행 중이면 조용히 있고 Actions를 새로 실행하지 않는다. [상태·제한 근거](verification/qa02-pr-watch-20261206/summary.json).

> **2026-12-06 09:30 UTC 당시 QA-02 PR head 조회:** 당시 PR #13 head `4e8b428855a2ab7d79d7468ce46faa6bff2b5f66`는 open/mergeable이었고 workflow/status check가 없었다. `[skip ci]` 적용 결과다. 시간당 condition watch와 status publisher 제약의 당시 상태를 [스냅샷](verification/qa02-pr-watch-current-20261206/summary.json)에 보존한다. 최신 head·병합 게이트는 [현재 감사](verification/qa02-pr-work-unit-gate-20261206/summary.json)를 참조한다.

> **2026-12-06 · PROJECT-02 최신 형식 경계:** format 17 프로젝트와 기존 format 1–13 roundtrip을 Go에서 확인했다. 14–16은 release/save/runtime file envelope 전용이며 core project로는 거부되고, 18 이상 및 0도 명시적으로 거부된다. 표적 normal/race 검사와 해시를 [검증 요약](verification/project02-format-boundary-linux-20261206/summary.json)에 기록했다. 미지원 미래 core format은 명시적 migration 계약 전까지 거부한다. Mac/Windows 앱의 실제 가져오기·저장 인수는 해당 OS에서 확인해야 한다.

> **2026-12-06 · PROJECT-04 최신 Linux closeout:** quota-free current-source full run에서 Go normal/gameplayer/race·vet, Node와 savegame/Python 모델 검사가 통과했다. editor/player 슬롯 저장·복구·migration·revision CAS·첫 accepted frame, 별도 OS 프로세스의 fresh host 복원을 Linux에서 검증했다. 이 환경에는 Xcode/xcrun과 LLVM-MinGW가 없고 실제 native GUI/GPU/앱 종료·재실행은 검사하지 않았다. 남은 인수는 Mac Universal player와 manifest v5 재생성, Windows x64/ARM64 player와 manifest v5 재생성, 각 OS 실기기 GUI/GPU·패키지 재시작이다. [현재 source hash·full-run 근거·정확한 선행조건](verification/project04-linux-closeout-latest-20261206/summary.json). HTML persistent save는 별도 미지원 계약이다.

> **2026-12-06 · CORE-02D 내장 모드 작성 경로 handoff:** 웹 editor와 macOS/Windows 편집기에는 이미 모드·수집 목표·시간 입력이 있다. Go host operation을 통해 built-in selection이 preset v1 및 scene format13으로 저장·재열기되고 undo revision을 만드는 표적 테스트를 추가했다. AI mode patch는 같은 version pin을 쓰고 custom은 preset을 지운다. legacy timer-only update는 versionless wire shape를 유지한다. Go normal/race 표적 통과. [검증·해시·OS 제한](verification/core02d-mode-authoring-linux-20261206/summary.json). Xcode/AppKit·Win32 실제 빌드, 메뉴 조작, GPU/device acceptance는 Linux에서 수행하지 않았다.
> **2026-12-06 · CORE-02C versioned built-in mode presets:** `collect`·`race`·`survive`의 기본 규칙을 Go/JavaScript 공용 카탈로그에 v1로 고정했다. 기존 `rules`에 버전이 없으면 v1과 같은 의미로 읽고, 새로 선택한 내장 모드는 `presetVersion:1`을 기록해 장면 형식 13으로 승격한다. `custom` 모드의 저장 형태는 유지한다. 런타임의 목표·카운트다운·출구 판정·위험 이동/접촉·시간 종료와 엔진의 timer/gate 표시가 preset 정책을 사용한다. Go/JS 카탈로그 일치, collect/race/survive의 legacy↔v1 골든 시나리오, 형식 13 savegame 지문을 검사했다. Go targeted/race, vet, Node 527/527 및 native-template 3그룹을 제외한 전체 Go suite가 통과했다. [검증 요약·로그·해시](verification/core02c-mode-presets-linux-20261206/summary.json). CORE-02D에서 browser/AI/native mode-selection handoff를 Linux 표적으로 검사했다. 실제 Xcode/AppKit·Win32 build·GUI/GPU 실기기 인수는 남아 있다.
> **2026-12-06 · CORE-02A 전체 actor 프로필과 명시적 변환:** 여덟 legacy actor의 표시·강체·컨트롤러·게임 센서 기본값을 Go/JavaScript profile에 정의하고, 런타임 충돌 크기와 수집·위험·출구 범위가 이 값을 사용하게 했다. AI/native component catalog에도 같은 표를 전달한다. macOS/Windows 메뉴는 선택 ID로 변환을 요청하며 호스트가 ID·이름·변환·모델·에셋·색·포탈과 물리값을 보존해 format 17 `entity`+components로 변환한다. 변환은 undo/redo 가능하고 프리팹 인스턴스 구성원은 연결 해제 뒤 변환하도록 거절한다. Go normal/race 표적, `go vet`, Node 523/523, native source wiring, legacy/generic runtime parity가 통과했다. [명령·파일 해시·플랫폼 제한](verification/core02a-full-profile-conversion-linux-20261206/summary.json). AppKit/Win32 실제 빌드·GUI/GPU·패키지 인수는 Linux에서 확인하지 않았다.

> **2026-12-06 · CORE-02A legacy actor 역할 프로필 기반(앞선 단계):** Go/JavaScript 프로필에 controller·collectible·exit·prop·hazard 역할과 기본 강체 모양을 기록하고, 장면 목표/출구 검증·포탈 도착점·컨트롤러 판정·수집/위험 런타임·브라우저 편집 기능이 역할을 조회하도록 연결했다. 바위의 기본 강체는 구, 지원 prop의 기본값은 상자다. Go와 JS 프로필 구조 일치, 관련 Go 일반/race 표적 검사, `go vet`, Node 517/517 및 `git diff --check`가 통과했다. 기존 actor ID·장면/프로젝트 형식·legacy JSON은 유지했다. 전체 profile 값과 명시적 actor 변환은 최신 CORE-02A 기록에서 구현했다. [앞선 근거](verification/core02a-actor-role-profiles-linux-20261206/summary.json).

> **2026-12-06 · CORE-02B generic gameplay 역할 component:** 프로젝트 형식 17의 `components.gameplay.role`에 `collectible`·`hazard`·`exit`를 추가하고 scene/mode/portal/savegame/prefab·AI·native source·브라우저 명령 편집 경로를 연결했다. generic 수집품·위험 요소·출구는 기존 legacy runtime 경로로 동작하며 역할 없는 포탈은 거부한다. Go normal/race 표적 검사와 `go vet`, 전체 Node 521/521이 통과했다. [CORE-02B 소스 해시·명령·범위](verification/core02b-gameplay-roles-linux-20261206/summary.json). Xcode/AppKit·Win32 build, OS별 GUI/GPU 인수는 Linux에서 확인할 수 없다. CORE-02C/02D 최신 Linux 구현과 검증은 바로 위 milestone 기록을 따른다. OS별 native acceptance는 별도 조건이다.

> **2026-12-06 · QA-02 PR 상태 재조회:** GitHub에서 열린 PR은 0개다. PR #12는 merge commit `88e2be00`으로 병합됐지만 workflow run 47356965030은 `completed/failure`이며 이전 근거상 Actions artifact quota 실패다. 현재 dirty checkout `a284ac5`의 `pull_request` workflow run은 0개다. 연결된 도구는 이 대화의 wakeup endpoint 또는 GitHub webhook schema discovery를 제공하지 않아 완료 JSON을 대화 재개에 연결하지 못한다. [API 결과와 구체적 연결 한계](verification/qa02-pr-status-20261206/summary.json).

> **2026-12-05 · CORE-04 native 상태 그래프 작성 UI:** macOS/Windows logic editor에 프로젝트 형식 13 전용 상태 머신 탭을 추가하고, 머신·계층 상태·초기 leaf·전이 방향/우선순위·이벤트·조건·행동과 상태 진입/종료 행동을 목록·폼 방식으로 편집하게 했다. 저장 시 상태 변수 선택지/초기값을 leaf 상태와 동기화하고 전체 graph validator를 적용한다. Linux portable C++ 모델 8개, 양 편집기 source wiring, Windows production validator 11개, format promotion 및 기존 portable collection 검사, Go project-format handoff 회귀가 통과했다. [검증 명령·해시·범위](verification/core04-native-state-machine-authoring-linux-20261205/summary.json). Linux에는 Xcode/AppKit과 Win32 GUI toolchain이 없어 OS별 GUI 빌드·조작·GPU/실기기 인수는 미검증이며 prefab capture UI는 상태 머신 선택까지 연결했다.

> **2026-12-05 · CORE-04 상태 머신 프리팹 캡처:** macOS/Windows 프리팹 캡처 창에서 가져올 규칙과 상태 머신을 각각 선택하도록 하고 `prefabStateMachineIds`를 기존 명령 경로에 연결했다. 선택 그래프와 독립 상태 변수는 프리팹으로 이동하고 원본 레벨에서 제거한다. 미선택 그래프·행동이 쓰는 엔티티 변수가 함께 이동하지 않도록 검사하며, 외부/공유 상태 변수·중복/알 수 없는 ID는 거절한다. 새 인스턴스 두 개의 머신 ID·변수 격리와 저장/재열기 경로를 표적 검사했다. Go normal/race/gameplayer, macOS/Windows source wiring, legacy packet 호환성, 상태 그래프 편집기 source 검사가 통과했다. [명령·해시·제한](verification/core04-state-machine-prefab-capture-linux-20261205/summary.json). GUI toolchain이 없는 Linux에서는 AppKit/Win32 빌드·실제 창 조작은 검증하지 않았다. 현재 그래프는 목록·폼 방식으로 편집한다.

> **2026-12-05 · CORE-04 계층형 상태 머신 실행 기반:** 행동 형식 9에서 중첩 상태의 진입·종료 행동과 우선순위 전이를 Go/JS 검증·실행에 연결하고, 기존 문자열 선택 변수에 현재 leaf 상태를 저장해 체크포인트 형식은 바꾸지 않는다. 프로젝트 13 AI strict schema도 상태 그래프를 생성한다. Go normal/race/gameplayer와 전체 `internal/studio` 회귀(플랫폼 artifact fixture 3개 그룹 제외), Node 517/517, `go vet`, strict schema·Goja 실행 검사가 통과했다. [명령·해시·제한](verification/core04-state-machines-linux-20261205/summary.json). 초기 상태 머신 검증은 프리팹을 거절했다. 아래 Linux 후속에서 인스턴스별 재매핑·확장을 추가했으며 native graph forms와 상태 머신 capture selection은 이후 별도 항목에서 구현했다. OS별 빌드·GUI/GPU 인수와 live provider 생성은 해당 OS/GPU 및 자격 증명이 필요하다.

> **2026-12-05 · CORE-04 상태 머신 프리팹 확장:** 프로젝트 13의 행동 형식 9 프리팹을 펼칠 때 인스턴스별 `stateMachines` ID와 내부 변수·액터·신호·이벤트·행동 참조를 재매핑한다. 상태 ID는 해당 머신 내부에서 유지하고, 머신 상태 변수는 프리팹이 소유한 레벨/엔티티 변수로 제한한다. 두 인스턴스의 생성 전이 규칙 ID가 분리되며 savegame 출처 수집기가 각 규칙을 원본 프리팹 머신으로 찾는다. `cloneLogic`의 상태 그래프 deep-copy도 추가했다. 프리팹 표적 일반 검사, 상태 머신 normal/race/gameplayer, 전체 `internal/studio` 112.636초(세 오래된 Mac/Windows artifact fixture 검사 그룹 제외), `go vet`가 통과했다. [명령·해시·범위](verification/core04-state-machine-prefabs-linux-20261205/summary.json). 네이티브 graph forms와 상태 머신 capture selection은 이후 별도 항목에서 구현했으며, AppKit/Win32 빌드·GUI/GPU 인수는 해당 OS/기기가 필요하다.

> **2026-12-05 · CORE-04 네이티브 상태 머신 형식 보존:** macOS/Windows 편집기의 logic 정규화가 명시된 `stateMachines`를 행동 형식 9로 승격하고 필수 배열을 유지하도록 했다. 추가 회귀에서 actor·복합 변수가 기존 버전 승격 후 형식 9를 7/8로 낮추던 문제도 고쳐, 이전 형식의 하한을 보존한다. Windows production `minimumVersion` CPU 검사와 portable action 23·expression/function 65·native source wiring 25개가 통과했다. [검증 명령·해시·제한](verification/core04-native-state-machine-promotion-linux-20261205/summary.json). 이 단계는 그래프 작성 UI나 native 구조 validator를 제공하지 않는다. 해당 source 구현은 Linux에서 계속 가능하며 AppKit/Win32 build·GUI/GPU 인수는 macOS/Windows 환경이 필요하다.

> **2026-12-05 · CORE-04 네이티브 상태 머신 검증:** Windows production C++ validator와 macOS validator source가 format-9 그래프의 머신/상태/전이 ID·한도, 계층 순환·깊이, leaf 초기 상태·상태 변수 선택지 일치, 전이 event 종류와 우선순위, generated entry/exit/transition action·condition 검사 및 합성 후 전체 규칙 128개 한도를 확인한다. Windows CPU 회귀 11개, version promotion CPU/source 검사, 기존 portable action 23·expression/function 65·editor wiring 25개가 통과했다. [명령·해시·제약](verification/core04-native-state-machine-validation-linux-20261205/summary.json). AppKit build와 Mac GUI, Win32 GUI/GPU 인수는 이 Linux 검사 범위에 포함되지 않았다. 그래프 작성 폼은 이후 별도 항목에서 구현했다.

> **2026-12-05 · PROJECT-04 Linux 경로 마감(플랫폼 인수 대기):** 현 checkout에서 slot 저장/복원·migration·별도 Go test process의 새 host 재개·첫 프레임 ACK, 공유 C++ 복원/슬롯/renderer transaction 모델까지 Linux CPU로 검사했다. 최신 전체 `internal/studio`도 stale Mac/Windows artifact fixture 3개 그룹만 명시 제외하고 110.579초에 통과했다. [Linux closeout 증거](verification/project04-linux-closeout-20261205/summary.json). 남은 export·배포 인수는 Xcode `xcrun`이 필요한 Mac Universal player, LLVM-MinGW와 Windows x64/ARM64 player, 재생성할 manifest v5, 실제 native GUI/GPU·앱 종료/재실행이다. 이 환경에는 두 toolchain이 없으며 이 제한은 [기존 과정별 근거](verification/project04-linux-integration-followup-20261205/summary.json)에 기록했다. HTML persistent save는 별도 브라우저 계약으로 지원하지 않는다.

> **2026-12-05 · CORE-04 복합 값의 nested actor 참조:** array/map/record 안의 actor leaf descriptor, strict 참조 검증, 배열·맵 수식과 forEach 바인딩을 연결했다. 작성 초기값은 null만 허용하며 체크포인트 복원은 현재 세션에 속한 actor ref만 대상 세션 ID로 재매핑하고 외부 세션 참조는 그대로 보존한다. Go normal/race/gameplayer 및 전체 internal/studio(오래된 플랫폼 artifact 테스트 3개 제외), Node 32/32, portable action 23·expression/function 65·source wiring 25 검사가 통과했다. [명령·해시·제한](verification/core04-nested-actor-composites-linux-20261205/summary.json). 상태 머신 구현과 Mac/Windows GUI·GPU/package 인수, live AI provider credential 검증은 남는다.

> **2026-12-05 · CORE-04 AI 복합 상태 변수 생성:** 프로젝트 13 AI schema에서 중첩 array/map/record `typeSchema`와 게임·레벨·엔티티 범위 변수를 노출했다. descriptor에 종속되는 record/map key를 strict structured output에서 안전하게 생성하도록 복합 변수와 함수 지역값의 `initial` JSON을 bounded string으로 받고, `Patch` decode에서 표준 JSON 값으로 복원해 기존 중복 key·descriptor·값 validator를 적용한다. Go normal/race/gameplayer, strict schema walk, 정상·잘못된 값·중복 key와 level/project function local decode 검사 및 vet가 통과했다. [명령·해시·한계](verification/core04-ai-composite-variable-schema-linux-20261205/summary.json). 실제 OpenAI/Ollama 호출에는 제공자 자격 증명이 필요하며 실행하지 않았다. 상태 머신·nested actor remap과 Mac/Windows GUI/GPU 인수는 남는다.

> **2026-12-05 · CORE-04 계산 컬렉션 조합:** `get`으로 읽은 nested array/map과 `sort`·`append`·`removeAt`·`put`·`delete` 결과를 `contains`·`hasKey`·다른 mutation의 typed 입력으로 합성한다. Go/JS authoring·runtime, Windows production portable validator와 macOS/Windows validator source를 맞췄다. Node 14/14, 표적 Go/Goja, portable action 23개·expression/function 60개·source wiring 25개 검사가 통과했다. [명령·해시·한계](verification/core04-computed-collection-composition-linux-20261205/summary.json). AppKit/Win32 빌드·GUI/GPU와 AI live generation은 확인하지 않았다. 이어 AI 복합 변수 schema까지 연결했으며 상태 머신·nested actor remap은 계속 남는다.

> **2026-12-05 · CORE-04 복합 함수 작성 경로:** 행동 형식 8의 Go/JS 검증·runtime에 이어 macOS/Windows 편집기 및 함수 validator source, 프로젝트 13의 AI structured schema까지 array/map/record 인자·지역값·반환 descriptor를 연결했다. 프로젝트 12 schema는 기존 서명을 유지한다. compiled Goja normal/race/gameplayer, 프로젝트별 AI schema 검사, Node 13/13, Windows production portable validator 54개와 native source wiring 24개가 Linux에서 통과했다. [명령·해시·플랫폼 제한](verification/core04-composite-functions-linux-20261205/summary.json). AppKit/Win32 빌드·GUI/GPU 인수와 실제 OpenAI/Ollama 생성은 확인하지 않았다.

> **2026-12-05 · CORE-04 계산 collection 연결:** 행동 형식 8에서 중첩 `get` 결과가 다시 `get`·`length`의 typed array/map 입력이 되도록 Go/JS authoring 검증과 runtime descriptor 전파를 연결했다. 실제 compiled Goja normal/race/gameplayer, Node 15/15, Windows production portable expression C++ 49개와 native source 연결 17개 검사가 통과했다. [증거·해시·플랫폼 제한](verification/core04-chained-collections-linux-20261205/summary.json). native `contains`/`hasKey`/`sort`/변경 수식은 직접 변수 입력에 머물고, 복합 함수 인자·반환과 상태 머신·nested actor remap은 다음 작업이다. macOS/Windows GUI·GPU 인수는 Linux 검증에 포함하지 않았다.

> **2026-12-05 · CORE-04 네이티브 수식 작성:** 공용 catalog와 두 OS 편집기에 `length`·nested `get`·primitive `contains`/`sort`/`append`/`removeAt`·`hasKey`/`put`/`delete`를 연결했다. `get`은 nested descriptor를 합성하고, 컬렉션 결과는 원본과 같은 `typeSchema`만 허용한다. portable C++ action-model 18개, Windows production expression validator 42개, Mac/Windows source 연결 검사 13개와 표적 Go 검사 4개가 통과했다. [검증·해시·플랫폼 한계](verification/core04-native-collection-expressions-linux-20261205/summary.json). AppKit/Win32 빌드는 하지 않았다. 중첩 descriptor 작성, chained computed collection, 복합 조건/함수/상태 머신과 GUI/GPU 인수는 남는다.

> **2026-12-05 · CORE-04 네이티브 forEach 작성:** macOS/Windows 행동 편집 소스에 배열·맵 원본, 일치하는 원소 변수, 숫자 인덱스, 맵 키 연결과 반복 본문 트리를 연결했다. 공유 C++ 모델 18개와 Mac/Windows 소스 연결 검사 6개, AI schema·Goja forEach 관련 Go 검사 3개가 통과했다. Windows 공유 검증은 Unicode 공백 맵 키와 16 KiB descriptor 한도를 Go/Mac 규칙에 맞춘다. [이번 근거·해시·제한](verification/core04-native-foreach-editor-linux-20261205/summary.json). Linux에서 portable C++/source wiring만 실행했다. Xcode/Win32 빌드와 GUI/GPU 인수는 완료하지 않았고, 컬렉션 수식 편집기·중첩 descriptor 작성·복합 조건/함수/상태 머신은 남는다.

> **2026-12-05 · CORE-04 authoring 노출:** AI schema가 primitive leaf array/map 선언·연산 9종·`forEach`를 생성하고 format 자동 승격 뒤 validator가 승인한다. macOS/Windows 변수 창 소스에 array/map·원소 타입·JSON 초기값을 연결했고 game-scope descriptor 일치도 검사한다. Linux Go normal/race/vet은 통과했다. [AI 작성 근거](verification/core04-ai-collection-schema-linux-20261205/summary.json), [네이티브 소스·도구 제한](verification/core04-native-collection-editor-source-20261205/summary.json). native 소스 컴파일·GUI와 실제 제공자 생성은 확인하지 않았다. 네이티브 forEach 입력은 별도 근거의 source-level 범위이며 컬렉션 수식은 length·primitive get·contains·hasKey만 연결했으며 나머지 편집은 계속 남는다.

> **2026-12-05 · QA-02 최신 트리 quota-free 회귀와 시간 분석:** checkout `a284ac5`, 최신 제품 트리 752개 파일(sha256 `de994164ff19…`)에서 Actions 없이 tmpfs host-local runner의 23개 명령이 1,959.378초에 통과했다. Go normal/gameplayer/race는 142.223/136.109/1,508.160초, vet 4.015초, Node 509/509, 실제 행동 파이프와 Python 단계가 통과했다. runner는 기본 `-p 2`를 쓰며 `VIBEREAL_DOCKER_GO_TEST_PACKAGE_PARALLELISM`으로 1~8 범위를 지정한다. 네 stale Mac/Windows artifact 테스트는 명시 제외했다. race가 전체의 약 77%였고 그중 `internal/studio`가 1,302.728초(86%)를 차지했다. 실제 host 왕복 147.04초, 방문 이력 왕복 103.62초, Mac identity ZIP 검사 100.08초가 가장 느렸다. Mac identity 테스트는 작은 ZIP으로 바꾸고 표적 normal/gameplayer/race 및 vet를 통과했다(각 test 시간 0.01초 미만/0/0.04초). 전체 실행과 사후 최적화 근거는 [전체 결과](verification/local-linux-ci-qa02-20261205-parallel2/result.json), [duration profile](verification/local-linux-ci-qa02-20261205-parallel2/go-test-duration-profile.json), [fixture 최적화](verification/qa02-regression-duration-optimization-20261205/summary.json)에 있다. 전체 suite는 test-fixture 최적화 전 소스 snapshot을 검증했다. Mac/Windows same-tree package·GUI/GPU와 persistent PR 상태 게시·Codex 대화 wakeup은 여전히 외부 연결/플랫폼 조건이다.

> **2026-12-05 · PROJECT-04 packaged-player save envelope:** 네이티브 배포 payload가 편집기 저장 파일15 대신 `version:16`/`runtimeVersion:1` 실행 envelope에 컴파일된 프로젝트와 identity v1/v2를 보존하도록 연결했다. Go player strict reader·native payload 변환과 v5 template consumer 계약이 Linux normal/race/gameplayer, vet, Python 계약 검사에서 통과했다. 현재 포함 템플릿 manifest는 v2라 지원 여부를 false로 계산하고 native export gate를 유지한다. 다음 외부 선행조건은 Mac Universal·Windows x64/ARM64 player 재빌드, v5 manifest 재생성, 네이티브 GUI/GPU 인수다. HTML 영속 저장과 UI13 실행 제한도 유지한다. [검증 범위·해시·제한](verification/project04-packaged-savegame-envelope-linux-20261205/summary.json).

> **2026-12-05 · CORE-04 복합 원소 순회:** 행동 형식 8 `forEach`가 primitive 원소와 descriptor가 맞는 nested array 값을 출력 변수에 연결하며 `get` 결과도 중첩 descriptor를 보존한다. map key·value·0 기반 순번을 UTF-16 키 순으로 snapshot 바인딩하고 최대 128개·틱당 2,048 행동 예산·동기 본문 한도를 적용한다. 실제 compiled 프로젝트의 lifecycle-enabled Goja 검사에서 복합 값과 actor 참조를 구분하는 런타임 회귀도 고쳤다. Go normal/race/gameplayer 및 전체 Node 509/509가 통과했다. [검증 결과·범위](verification/core04-map-iteration-linux-20261205/summary.json). native editor·AI schema, 복합 조건·함수·상태 머신과 Mac/Windows GUI/GPU 인수는 남는다.

> **2026-12-05 · QA-02 quota-free 전체 재실행:** 60초 test deadline 변경 뒤 host-local/tmpfs runner의 23개 명령이 2,193.699초에 모두 통과했다. Go normal/gameplayer/race는 164.474/158.083/1,702.424초, vet 3.855초, Node 509/509, Python 단계도 통과했다. 앞서 실패했던 `TestCaptureHostRealProcessHistoryReturnAndLaterSpawn`도 race에서 20.96초에 통과했다. Actions artifact와 Docker container 없이 Linux host에서 실행했다. 네 stale Mac/Windows package fixture 테스트를 명시 제외했으므로 native package 수용을 뜻하지 않는다. [명령 결과·profile·압축 로그](verification/local-linux-ci-qa02-20261205-full/summary.json). same-tree Mac/Windows 패키지·GUI/GPU, persistent PR status 인증과 지원되는 Codex conversation wakeup은 외부 선행조건이다.

> **2026-12-05 · QA-02 Docker 전체 회귀:** Linux Docker container의 host-Go 모드에서 전체 23개 명령이 2,181.878초에 통과했다. Go normal/gameplayer/race 164.959/158.196/1,673.536초, vet 3.822초, Node 509/509와 Python 단계가 통과했다. 네 stale Mac/Windows package fixture는 명시 제외했다. [명령·출처·압축 로그](verification/docker-linux-ci-qa02-20261205/summary.json). GitHub Actions와 Mac SDK/파일을 사용하지 않았고 PR 체크 게시·대화 재개는 연결되지 않는다.

> **2026-12-05 · PROJECT-04 변환표 작성 경로:** 세이브 설정 창에 migration JSON 편집 칸과 연속 경로 초안 생성을 macOS/Windows 소스에 연결했다. `projectSaveSet`은 원문 JSON 문자열을 전달하며 Go host가 중복 키·strict schema·1 MiB·256 step·연속 버전·현재 `dataVersion`을 검증한 뒤 identity v2로 저장한다. Go editor pipe 저장/재열기·잘못된 경로의 원자적 거절, normal/race/vet와 공유 C++ draft model 55개가 Linux에서 통과했다. [명령·소스 해시·제약](verification/project04-migration-authoring-linux-20261205/summary.json). Xcode/LLVM-MinGW 빌드와 실제 폼 조작은 미검증이다. 초안은 빈 변환 배열과 `cancel-pending-actions`를 채우며, 의미상 맞는 변환 작업을 작성자가 채워야 한다.

> **2026-12-05 · PROJECT-04 손상 슬롯 복구:** corrupt current container와 이전 정상 세대가 있는 슬롯의 표시·안전한 동작 제한을 공용 C++ 모델로 검증했다. Go store/controller normal/race, 모델 33개와 Mac/Windows 복구 UI source 연결 7개가 통과했다. [증거·제한](verification/project04-corrupt-slot-recovery-linux-20261205/summary.json). 플랫폼 GUI·앱 재시작은 인수되지 않았다.

> **2026-12-05 · PROJECT-04 구버전 슬롯 자동 변환 저장:** identity v2 변환 계획을 host→engine child restore candidate에 연결하고 실제 v1 checkpoint의 world rename/default 변환과 첫 native frame 뒤 slot CAS 갱신을 검증했다. 추가로 실제 제거 레벨 fallback을 registry/history와 simulation/physics/behavior 참조에 반영하는 Goja·engine child·supervised host 검사, UI checkpoint의 phase와 바인딩 값을 보존하는 Goja 검사까지 통과했다. 이번 후속 결과는 [level fallback 근거](verification/project04-level-fallback-linux-20261205/summary.json), 기본 변환·slot commit은 [이전 근거](verification/project04-migration-schema-linux-20261205/summary.json)에 기록했다. 변환표 작성 UI, live world/UI 자원 교체, packaged app 재시작, Mac/Windows GUI/GPU 인수는 남아 있다.

> **2026-12-05 · QA-02/PROJECT-04 목표 후속 확인:** Actions quota를 사용하지 않는 `run-local-linux.sh`의 전체 23명령 실행은 이전 743파일 개발 snapshot에서 2,043.507초에 `PASS_WITH_EXPLICIT_PLATFORM_FIXTURE_SKIPS`로 끝났다. Mac/Windows 산출물에 묶인 네 검사는 이름을 기록해 제외했다. 더 최신 source 변경에는 전체 회귀를 반복하지 않고 Node 507/507, Goja·focused Go normal/race·vet, 그리고 stale fixture 세 그룹을 제외한 `internal/studio` 검사를 실행했다. PROJECT-04의 저장·player startup·새 host·별도 OS 프로세스 재시작·복원 ACK 6개도 현재 checkout에서 normal/race/gameplayer로 각각 통과했다(12.574/150.234/12.580초). [Linux 후속 근거](verification/project04-linux-integration-followup-20261205/summary.json). GitHub 확인은 PR #12 병합, 열린 PR 0개, checkout `a284ac5`의 `pull_request` workflow run 0개다. completion watcher는 결과 JSON만 남기며 이 대화를 재개하지 못한다. 현재 Linux에는 Xcode와 LLVM-MinGW가 없어 같은 소스의 Mac/Windows player package 재생성·GUI/GPU 인수는 외부 선행조건이다. HTML 영속 저장은 별도 브라우저 계약이며 지원한다고 선언하지 않는다.

> **2026-12-05 · QA-02 quota-free Linux 회귀:** Docker 이미지 빌드는 프록시 CA를 BuildKit secret으로 전달해 성공했지만, VFS/overlay 여유가 부족해 340.9 MiB 이미지의 컨테이너를 만들지 못했다. 같은 실행 계획을 tmpfs 캐시를 사용하는 `ci/docker/run-local-linux.sh`로 전환해 최신 `build/workspaces/game-ui` 소스에 23개 명령을 2,043.507초 동안 실행했다. Go normal 158.066초, gameplayer 149.456초, race 1,566.025초, vet·Node·Python·행동 파이프까지 명령별 PASS이며 Actions artifact를 쓰지 않았다. 오래된 Mac/Windows 패키지 blob에 결합된 테스트 4개는 정확한 이름을 기록해 제외했으므로 이 결과는 네이티브 패키지 인수가 아니다. race 최장 테스트는 host 왕복 147.56초, Mac identity 98.16초, visit history 91.86초였다. 실행 결과는 `PASS_WITH_EXPLICIT_PLATFORM_FIXTURE_SKIPS`; 초기 실행의 wrapper 종료 코드는 읽기 전용 Go module cache 정리 실패 때문이었고 정리 권한 복구를 수정·smoke 검사했다. [요약·제한·로그](verification/local-linux-ci-qa02-20261205/summary.json). PR event/check-status 게시와 대화 재개 트리거, same-tree Mac/Windows 산출물과 실기기 GUI/GPU 검증은 여전히 외부 경로다.

> **2026-12-05 · QA-02 최신 개발 트리 재점검:** source tree `e4f35937efb5`(749개 파일, checkout `a284ac5`, dirty 331개 항목)를 Actions artifact 없이 tmpfs에서 23개 명령·546.048초로 검사했다. 편집기 빌드·행동 파이프·vet·Node 500/500·Python 10개는 통과했다. Go normal/gameplayer는 Mac ZIP 필수 파일·Windows VERSIONINFO 등 stale 패키지 검사 4그룹만 실패했다. 전체 race는 알려진 stale fixture 반복 전에 수동 중단했고 전체 race PASS로 기록하지 않았다. 별도 최신 tree race 표적 3패키지(`savegame`, `enginewire`, `studio`) 283.446초는 통과했다. [현재 결과와 실패 로그](verification/local-linux-ci-qa02-20261205-current/summary.json). Docker daemon overlay 여유는 269 MB라 컨테이너를 시작하지 않았다. GitHub live API에는 열린 PR, 이 head의 workflow run/check가 없으며 기존 PR #12의 quota 실패는 이미 종료됐다. watcher는 completion JSON만 돌려주고 이 Codex 대화를 깨우는 endpoint/automation trigger는 제공되지 않는다.

> **2026-12-05 · CORE-04 배열·맵 길이 수식:** 행동 형식 8에서 descriptor가 맞는 직접 array/map 변수의 `length`를 숫자로 계산한다. Go·JavaScript 작성 검증, Goja engine-child runtime 및 compiled v7 평가와 Go normal/race·Node 표적 회귀가 통과했다. Goja 두 실행 파이프에서 `value_types.js`를 `components.js`보다 먼저 불러오도록 고쳤다. 레코드·스칼라·계산식 인수와 이전 작성 형식은 거절한다. 이 초기 length milestone 뒤 native expression source와 AI schema에도 연결했다. 현재 GUI/GPU 인수는 별도다. [검증 근거·지원 경계](verification/core04-collection-length-linux-20261205/summary.json). 복합 원소 조작·맵 변경·순회·검색·정렬과 복합 조건·함수·상태 머신 및 Mac/Windows GUI/GPU 검증은 남아 있다.

> **2026-12-05 · CORE-04 배열·맵 원소 조회:** 기존 primitive `get`은 정수 array index와 기존 map own key를 검사하며, 후속 확장에서는 중첩 array/map 값의 descriptor를 보존해 정확히 일치하는 변수나 `forEach` 출력으로 전달한다. [primitive 조회](verification/core04-collection-get-linux-20261205/summary.json), [중첩 조회·순회](verification/core04-map-iteration-linux-20261205/summary.json). native editor/AI schema source는 연결했고, 플랫폼 GUI/GPU 인수는 남아 있다.

> **2026-12-05 · CORE-04 기본형 배열 추가·삭제:** 행동 형식 8의 `append`와 `removeAt`은 기본형 원소 array에 새 원소를 추가하거나 유효한 정수 위치를 제거하고, 같은 descriptor의 새 배열을 만든다. Go/JavaScript 검증, Goja 실행, Go race 및 전체 Node 503/503 통과. 기존 128개 한도와 원자 대입 검증은 유지한다. 이 milestone 뒤 map 연산·순회·검색·정렬과 native editor/AI schema source를 연결했다. 중첩 descriptor 작성과 플랫폼 GUI/GPU 인수는 남아 있다. [검증 근거·제한](verification/core04-array-mutation-linux-20261205/summary.json).

> **2026-12-05 · CORE-04 기본형 맵 입력·삭제:** `put`은 같은 descriptor의 새 map에 primitive 값을 삽입/교체하고, `delete`는 존재하는 own key를 지운다. 128개 한도 초과는 현재 값을 보존하며, 누락 키 삭제는 거절한다. Go/Goja·race·vet 및 전체 Node 504/504 통과. 이 milestone 뒤 맵 순회·검색·정렬과 native editor/AI schema source를 연결했다. composite mutation runtime과 플랫폼 인수는 남아 있다. [검증 근거·제한](verification/core04-map-mutation-linux-20261205/summary.json).

> **2026-12-05 · CORE-04 배열·맵 검색:** 행동 형식 8의 `contains`는 기본형 원소 array에서 같은 타입 원소를 찾고, `hasKey`는 map의 own string key 유무를 boolean으로 반환한다. 맵 값 자체는 복합 descriptor여도 키 검색할 수 있다. Go·JS validator, Goja compiled-v7 runtime, Go race/vet와 Node 505/505가 통과했다. 전체 `internal/studio`는 기존 stale macOS/Windows artifact fixture 그룹에서만 실패했고 해당 세 그룹을 건너뛴 나머지 패키지는 통과했다. [검증 근거·실패 경계](verification/core04-collection-search-linux-20261205/summary.json). 순회·정렬과 편집기/AI source 노출은 연결했다. Mac/Windows GUI/GPU 인수는 남아 있다.

> **2026-12-05 · CORE-04 primitive 배열 정렬:** 행동 형식 8의 `sort(array)`는 boolean false-first, 숫자 오름차순, 문자열 UTF-16 code-unit 오름차순으로 정렬된 새 배열을 반환하며 입력은 바꾸지 않는다. Go·JS descriptor 검증, Goja runtime, race/vet와 Node 506/506이 통과했다. stale Mac/Windows export fixture 세 그룹을 뺀 `internal/studio` 패키지도 통과했다. [검증 근거·범위](verification/core04-collection-sort-linux-20261205/summary.json). 컬렉션 순회와 편집기/AI source 노출은 연결했다. 플랫폼 GUI/GPU 인수는 남아 있다.

> **2026-12-05 · CORE-04 기본 array 순회 기준:** 행동 형식 8 `forEach`는 descriptor가 선언된 직접 array의 boolean/number/string 원소 최대 128개를 snapshot 순회하고 값·0 기반 인덱스 변수에 바인딩한다. 본문 수정과 무관한 snapshot, 틱당 행동 예산 2,048, 동기 본문 제한과 authoring/runtime 거부 경로는 기존 검사에서 통과했다. 후속 map·nested array 원소 연결은 [복합 조회·순회](verification/core04-map-iteration-linux-20261205/summary.json)에 추가했다. native editor·AI catalog, 복합 조건·함수·상태 머신과 Mac/Windows GUI/GPU 인수는 남아 있다.

> **2026-12-05 · QA-02 PR 완료 경로 재점검:** 저장소의 열린 PR은 0개이며 최신 QA 실행 47356965030은 PR #12의 Actions artifact quota 초과로 실패 완료 상태다. GitHub를 다시 조회했을 때 현재 checkout SHA `a284ac5`에 연결된 workflow run도 없고 작업 트리는 미커밋 상태였다. Docker 기본 context에는 이미지가 없고 overlay 여유는 약 340 MB라 전체 runner를 새로 만들거나 실행할 수 없다. 현재 watcher는 지정 run을 poll해 완료 JSON을 만들지만 Codex 대화를 깨우는 연결은 없다. 연결된 automation 생성 도구에도 GitHub trigger 등록 필드가 노출되지 않아 이벤트 기반 트리거는 설치하지 못했다. [현재 상태와 구체적 제약](verification/qa02-pr-trigger-20261205/summary.json).

> **2026-12-05 · PROJECT-04 공유 네이티브 슬롯 모델:** 최신 개발본의 슬롯 계약 27개와 저장 설정 초안 45개 C++ 검사를 Linux에서 각각 컴파일·실행해 통과했다. 이는 공용 모델/프로토콜 검증이며 실제 macOS·Windows 앱, GUI/GPU 자원 교체, 앱 재시작은 검증하지 않는다. [검증 범위](verification/savegame-native-models-20261205/summary.json).

> **2026-12-05 · PROJECT-04 저장소 전체 패키지:** `internal/savegame` 전체 Go 테스트가 일반 0.447초·race 2.805초로 통과했다. codec, revision CAS, 손상/복구 세대와 쓰기 실패 주입을 포함한 패키지 결과이며 저장소 전체 Go suite나 macOS/Windows 잠금·ACL 검증은 아니다. [실행 근거와 범위](verification/savegame-store-full-20261205/summary.json).

> **2026-12-05 · PROJECT-04 native renderer 거래 경계:** 공유 runtime catalog 46개 검사와 runtime GPU stage gate 507개·graphics recovery 243개/22개 시나리오를 Linux C++로 빌드·실행했다. 새 후보 자원은 준비·첫 프레임 승인 때만 게시되고 취소/오류는 이전 게시본을 보존하는 CPU 상태 계약을 확인했다. 실제 Metal/OpenGL/D3D, GPU fence와 네이티브 화면은 미실행이다. [명령·범위](verification/savegame-native-atomic-20261205/summary.json).

> **2026-12-05 · PROJECT-04 host/native ACK 통합:** Linux Studio 바이너리와 실제 host·worker·engine 자식 프로세스를 CPU native peer로 연결해 5회 실행했다. 첫 ACK 전 engine 미실행, stale/중복 ACK 무시, 취소·오류·시간초과 후 늦은 ACK 무효화를 확인했다. native peer는 GPU를 모의하지 않으므로 실제 Mac/Windows 화면·GPU 인수는 남는다. [실행 결과](verification/savegame-native-runtime-ack-20261205/summary.json).

> **2026-12-05 · PROJECT-04 player 저장 범위 backend:** Linux Go player 경로가 `ScopePlayer` 슬롯을 읽고, 새 게임/저장/불러오기/복구/삭제 명령을 editor scope와 분리해 처리하도록 연결했다. 저장 활성 패키지 첫 시작은 자동 플레이하지 않고 슬롯 snapshot을 보낸 뒤 선택을 기다린다. editor/player 실제 host save→revision-bound load→fresh host resume, player race, vet와 `-tags gameplayer` 빌드가 통과했다. [검증과 미완료 경계](verification/savegame-player-scope-linux-20261205/summary.json).

> **2026-12-05 · PROJECT-04 editor/player 별도 프로세스 재시작:** editor와 player 저장 범위를 각각 검사하도록 표적 테스트를 확장했다. 두 경우 모두 임시 사용자 설정 경로에 슬롯을 저장하고 원래 host를 닫은 다음 별도 Go test OS 프로세스에서 같은 scope/revision을 열어 새 host를 재개했다. 저장된 레벨·생성 세대와 논리 session 변경을 확인했다. 이는 packaged 앱·네이티브 화면/GPU·Mac/Windows 파일시스템 인수가 아니며 공식 export gate는 유지한다. [명령·결과·범위](verification/savegame-player-process-restart-linux-20261205/summary.json).

> **2026-12-05 · PROJECT-04 player scope 복구·삭제 경로:** revision이 표시된 이전본 복구와 tombstone 삭제를 editor/player 양쪽 명령 경로에서 확인했다. Player는 플레이 중 복구·삭제를 거절하고 중지 뒤에는 `ScopePlayer`만 바꾼다. scope 격리, 일치 receipt, 오래된 revision 거절을 일반/race 표적 검사로 통과했다. [명령·자원 제약·범위](verification/savegame-player-slot-recovery-linux-20261205/summary.json).

> **2026-12-05 · CORE-02 내장 컴포넌트 기본값 런타임 계약 (사용자 타입 통합 전 기준):** UI/AI가 받는 Go component catalog의 `render`·`collider`·`trigger`·`controller` 기본값을 JavaScript runtime validator에 넣어 검증하고, 정규화 결과가 카탈로그 값과 같은지 Linux 일반/race에서 확인했다. [당시 검사·제한](verification/core02-component-default-runtime-linux-20261205/summary.json). 사용자 정의 타입은 후속 [형식 17 통합 검증](verification/core02-user-component-project17-integration-linux-20261205/summary.json)에 연결했다. 고정 actor/mode 일반화와 Mac/Windows UI 실기기 인수는 남아 있다.

> **2026-12-05 · CORE-02 actor 기능 판정 Go/JS 일치:** 9개 actor 종류 × body 3상태 × collider 3상태 × controller 2상태의 162개 조합에서 Go와 JS의 capability 목록 및 tween 가능 여부를 대조해 일반/race 모두 통과했다. [근거·범위](verification/core02-component-default-runtime-linux-20261205/summary.json). 조합 가능한 내장 기능의 언어 간 계약 검사이며 사용자 정의 타입·고정 모드 전환이나 native UI 인수는 아니다.

> **2026-12-05 · PROJECT-04 player 메뉴와 restore ACK 소스 연결:** macOS/Windows GamePlayer에 새 게임·세이브 슬롯·중지 메뉴와 공유 슬롯 창을 붙이고, 요청 ID·visit epoch·resource revision이 맞는 첫 복원 프레임만 ACK하도록 연결했다. UI 프레임은 실제 native presented callback, UI 없는 프레임은 원자 적용 뒤 ACK한다. Linux에서는 player 저장 왕복, 공용 모델 72개, 소스 연결 표식과 diff 검사를 통과했다. Xcode/LLVM-MinGW 빌드와 실제 GUI/GPU 인수는 이 환경에 도구가 없어 미실행이며, 공식 export gate는 유지한다. [근거와 제한](verification/savegame-player-native-ui-source-20261205/summary.json).

> **2026-12-04 · 세이브게임 Go 저장소 교차 컴파일:** Linux Cloud에서 `internal/savegame`의 테스트 바이너리를 Darwin arm64·Windows amd64 대상으로 각각 컴파일했다. 실제 대상 OS에서 바이너리를 실행한 것은 아니므로 파일 잠금·ACL·복구 동작과 네이티브 앱 인수는 남아 있다. [명령·소스 지문·제한](verification/savegame-platform-compile-20261204/summary.json).

> **2026-12-04 · GitHub Actions 저장량 완화:** 앞으로 올라가는 같은 workflow 내부 전달 패키지는 1일, Mac/Linux/Windows 증거 artifact는 3일 보관하도록 `.github/workflows/cloud-native-qa.yml`을 조정했다. 기존 artifact는 삭제하거나 기간을 소급 변경하지 않았다. 이전 14회 실행 크기를 기준으로 하루 한 번 실행한다고 가정하면 보관 중인 용량은 약 14.84GB에서 정상화 후 약 2.33GB로 줄어들 전망이다. 변경은 다음 workflow 실행부터 적용된다. [정책·가정·검증](verification/actions-retention-20261204/summary.json), [저장량 원본 감사](verification/actions-storage-20261204/summary.json).

> **2026-12-05 · Actions artifact 만료 현황:** 01:18 UTC 조회에서 56개·14.84GB, 만료 0개였다. 기존 보관 설정에 따라 5.97GB는 12월 19일까지 만료 예정이고, 전체 14.84GB의 최종 만료는 2027-01-02다. PR #12 정책은 신규 업로드부터 적용되므로 기존 quota가 자동으로 즉시 비워지지는 않는다. 이번 조회에서는 artifact를 삭제하지 않았다. [만료 일정·크기](verification/actions-storage-20261205/summary.json).

> **2026-12-05 · PR #12 Actions 보관 기간 변경 병합:** PR #12는 사용자 승인 후 merge commit `88e2be0`으로 병합했다. exact PR head의 workflow YAML 파싱·package 1일/evidence 3일·Linux/Windows artifact 소비 연결 검사는 통과했다. workflow run 47356965030은 기존 Actions 저장 quota 초과로 Mac artifact 업로드 단계에서 실패해 Linux/Windows는 실행되지 않았다. 로컬 Node496개, Python32개, `go mod verify`는 통과했지만, 전체 Docker 회귀는 기존 Mac/Windows 템플릿 assertion에서 실패하고 race 단계가 중단된 상태다. 보관 기간은 신규 업로드부터 적용되며 기존 artifact를 소급 삭제하지 않는다. [정확한 PR head·로컬 검증](verification/actions-retention-20261204/summary.json).

> **2026-12-04 · PR #11 병합 및 CI 마감 확인:** PR #11은 00:56 UTC에 병합됐고, head `8e926ba`의 Cloud native QA run 47070088197은 성공했다. 동일 run에서 만든 네이티브 패키지 artifact 428MB와 Mac/Linux/Windows 결과 artifact를 확인했다. merge commit `a284ac5`와 PR head의 Git tree는 같지만, 현재 checkout에는 미커밋 변경이 있어 이 성공 결과가 최신 작업 트리를 검증한 것은 아니다. 열린 PR은 0개다. [PR·run·artifact 증거](verification/ci-run-closeout-20261204/summary.json).

> **2026-12-04 · Docker native artifact 출처 검사:** Docker 실행기는 이제 exact commit뿐 아니라 로컬 Git 이력에서 checkout과 artifact의 tree가 완전히 같은 경우도 허용한다. artifact commit이 로컬에 있어야 하고 작업 트리는 clean이어야 하며, 기존 native package provenance 검증은 유지한다. PR #11의 428MB artifact는 병합본과 tree가 같아 깨끗한 merge checkout에서 선택 가능하지만 현재 미커밋 작업 트리에는 적용하지 않았다. tree 동일/상이·변조 identity 표적 테스트 3개가 통과했다. [검증·artifact 정보](verification/docker-native-artifact-tree-identity-20261204/summary.json), [가용성 기록](verification/docker-linux-ci-host-go-20261204/artifact-availability.json).

> **2026-12-04 · Docker Linux CI 대안 검증:** Azure가 아니라 현재 GitHub Actions인 CI의 Linux CPU 회귀를 Docker에서 실행할 수 있도록 `ci/docker/run-linux.sh`를 추가했다. 컨테이너 빌드, Go/Python/Node 도구 확인, 모듈 검증, Linux 편집기 빌드가 통과했고 행동/포탈 파이프도 118.5초에 통과했다. `go-normal`과 `go-gameplayer`는 각각 약 2분 27초·2분 20초 만에 동일한 구형 플랫폼 fixture 검사 26개에서 실패했다. 체크아웃된 macOS 템플릿 ZIP에는 현재 필요한 `Contents/Resources/engine.json`이 없고, 포함된 Windows 실행 파일은 VERSIONINFO 크기 검사에 맞지 않는다. 전체 Docker 실행은 약 13분 14초였으며 race 단계는 283.9초 실행 후 중단했으므로 전체 suite를 통과로 판정하지 않는다. [전체 결과·명령별 로그](verification/docker-linux-ci-host-go-20261204/summary.json). `VIBEREAL_DOCKER_NATIVE_ARTIFACTS`로 같은 commit의 검증된 Mac native QA 패키지를 Docker에 전달하는 경로도 구현했지만 현재 checkout `a284ac5`와 일치하는 artifact가 없다. 남아 있는 `8ec5f1f` 패키지는 다른 commit이라 사용하지 않았다. [artifact 일치 확인](verification/docker-linux-ci-host-go-20261204/artifact-availability.json). 앞선 시도에서는 VFS 디스크 부족으로 컨테이너 실행을 시작하지 못했으며, 현재 직접 checkout 실행은 Linux 호스트의 Go 1.26.11을 read-only로 연결하고 임시 캐시를 tmpfs에 둬 빌드·테스트를 시작했다. 기본 Dockerfile에는 Go 1.26.11 toolchain을 digest로 고정해 포함했다. 공간 제한용 `VIBEREAL_DOCKER_HOST_GO=1` 모드는 Go 1.26.11 linux/amd64를 read-only로 마운트한다. 이 작은 이미지는 프록시 CA를 BuildKit secret으로 전달해 빌드했고, Python Alpine 컨테이너에서 Go 마운트 smoke 검사가 통과했다. 전체 runner 컨테이너는 남은 VFS 공간 부족으로 시작하지 못했다. [의존성·pin 검증](verification/dependency-inventory-20261204/summary.json). [이전 빌드 실패 기록](verification/docker-linux-ci-tmpfs-20261204/build-failure.json), [이전 기본 검토](verification/docker-linux-ci-20261204/summary.json), [호스트 파이프 결과](verification/docker-linux-ci-behavior-pipe-20261204/summary.json). 이 Docker runner는 Linux CI 단계의 후보이지 Mac/Xcode 패키지 생성과 Windows 실제 실행의 대체물이 아니다. Docker 자체는 PR 이벤트나 체크 상태를 관리하지 않는다. GitHub Actions 외부의 지속 Linux Docker 호스트에서 실행하고 결과 artifact를 올리지 않으면 Actions artifact 저장량을 피할 수 있지만, 자동 PR 실행에는 self-hosted runner 또는 별도 webhook/polling controller가 필요하다.

> **2026-12-04 · GitHub Actions 저장량 감사:** 11:45 UTC에 갱신한 저장소 artifact 목록은 56개·14.84GB였다. Mac 증거 6.88GB와 패키지 5.97GB가 대부분을 차지하며 Linux 증거는 6.9MB다. Actions cache는 00:59 UTC의 이전 읽기 전용 조회에서 0개였다. [읽기 전용 감사 요약](verification/actions-storage-20261204/summary.json). artifact는 삭제하거나 보관 정책을 바꾸지 않았다.

> **2026-12-04 · RUN-03 빠른 레벨 전환 제한 재확인:** 호스트 Go 예산·실제 포탈 방문 왕복과 HTML export의 같은 제한·리셋 경계를 최신 개발본에서 확인했다. 호스트 표적 3개가 8.48초에 통과했고, `levels.test.cjs` 8개가 2.19초에 통과했다. [검증 요약·로그](verification/run03-transition-20261204/summary.json). 일반 행동 틱 예산 전체·미확인 플랫폼 인수·향후 확장 권한 모델은 남아 있다.

> **2026-12-04 · RUN-03 잘못된 포탈 시간의 Go/HTML 동작 일치:** HTML runtime이 undefined/null/음수/NaN/Infinity를 빠른 전환으로 한 번 허용하던 차이를 수정했다. 이제 방문 저장이나 현재 레벨 변경 전에 거부하며 유효한 전환은 계속 가능하다. Go 가드 2개와 HTML 레벨 검사 9개가 통과했다. [검증 요약·로그](verification/run03-transition-invalid-time-20261204/summary.json). 전체 틱 예산과 실기기 인수는 계속 남아 있다.

> **2026-12-04 · RUN-03 2,048 행동 예산 표적 검증:** 직접 행동, 레벨/프로젝트 함수, 수식, 속성 조회, 대기/보간, 체크포인트 이어 실행을 다루는 Node 106개와 Goja 컴파일 경계 2개가 통과했다. 추가 Node 52개는 프로그램 생성·삭제, private-start 이벤트 예약 예산의 원자성, 물리 자원 정리를 확인했다. 실제 Linux 호스트 파이프에서도 예산 초과 중단과 start→portal 순환 차단이 통과했다. [검증 로그와 입력 지문](verification/run03-action-budget-20261204/summary.json). 미확인 플랫폼 인수와 향후 확장 권한 제한은 남아 있다.

> **2026-12-04 · F5 Mac/Windows 슬롯 메뉴·창 소스 연결:** 두 편집기에 네 슬롯 조회, 수동 슬롯 저장, 정지 중 불러오기·이전본 복구·삭제, 자동 슬롯 read-only, 요청 중 닫기·중복 작업 차단을 연결했다. 상관된 실패·취소 뒤에는 표시 snapshot을 stale 처리해 새로고침 전 변경을 막는다. 공유 model 회귀 27개, native QA plan 20개와 두 플랫폼 build source/menu/packet 경로 정적 검사가 통과했다. [검증 요약·로그](verification/savegame-native-slot-ui-20261204/summary.json). Linux 환경에는 Xcode/macOS SDK와 Windows cross compiler가 없어 실제 플랫폼 컴파일·GUI는 확인하지 못했다. 앱 종료 후 재시작·live world/UI 원자 교체·배포 플레이어·export 허용은 남았다.

> **2026-12-04 · F4 슬롯 복원 첫 화면 승인 제한:** 복원 완료 영수증은 Go host의 첫 frame 검증뿐 아니라 native view의 같은 visit/resource frame 승인 뒤에만 발행한다. 승인 응답이 10초 안에 오지 않으면 플레이를 중지하고 같은 요청 ID로 실패 notice를 보낸다. 정상·기한 초과 회귀가 통과했다. [구현·검증 기록](verification/savegame-load-ack-timeout-20261204/summary.json). 실제 macOS/Windows 화면 인수는 별도다.

> **2026-12-04 · F4 저장 슬롯 프로세스 간 복원:** 편집기 test-play가 실제 user-config 저장소에 checkpoint를 커밋하고 host를 종료한 뒤, 별도 Go test OS 프로세스에서 같은 저장 파일을 revision-bound로 다시 열어 새 논리 session·host에서 저장한 레벨과 생성 세대를 복원했다. [검증 요약·로그](verification/savegame-process-restart-20261204/summary.json). 이는 실제 packaged Studio 종료·재실행 GUI 인수는 아니다. 후속으로 Linux player scope 재시작과 recovery/delete, Mac/Windows GamePlayer 메뉴·슬롯·ACK source를 연결했다. Mac/Windows 빌드·GUI/GPU, live world/UI 원자 교체와 저장 지원 배포 템플릿 인수는 남아 있다.

> **2026-12-04 · F5 슬롯 불러오기 완료 경계:** 불러오기 receipt는 child·host의 첫 frame 검증뿐 아니라 Mac/Windows native의 같은 visit/resource frame 수용 응답을 받은 뒤에만 성공한다. Go는 첫 검증 frame에 요청 ID를 한 번만 붙이고, 일치하는 request·epoch·revision ACK만 받는다. UI frame은 Mac `runtimeUIPresented`·Windows `runtimeUIDisplayed` 뒤, UI 없는 frame은 원자적 native frame commit 뒤 응답한다. stale ACK는 무시하고 그 전에 native preparation/frame 오류가 오면 기존 요청 ID의 final notice를 보낸다. UI receipt correlation, malformed frame, controller 왕복과 별도 Go test process에서의 fresh host 복원을 확인한 표적 테스트 4개가 통과했다. [검증 요약·로그](verification/savegame-load-native-ack-20261204/summary.json), [이전 host 검증 경계](verification/savegame-load-first-frame-20261204/summary.json). Mac/Windows 실제 빌드·GUI/GPU 인수, packaged Studio/GamePlayer 종료·재실행, 제품 플레이/export 허용 범위는 남아 있다.

> **2026-12-04 · F4 슬롯 저장/불러오기 controller 연결:** 편집기 controller에 `savegameSlotSave` 캡처→CAS 저장과 `savegameSlotLoad` revision-bound 읽기를 연결했다. 불러오기는 게임 ID·slot·data/runtime version·content hash·active/visited 레벨을 검증하고, 새 세션용 복원 후보와 방문 sidecar를 만든 뒤 `Host.StartLifecycle`의 복원 시작에 넘긴다. 이전 방문의 registry/history도 새 실행 세션으로 맞춘다. `Store.LoadAtRevision`이 선택한 index revision과 파일 읽기를 같은 잠금 안에서 묶으며, 불러오기 취소는 작업 세대를 무효화해 늦은 후보가 플레이를 다시 시작하지 못하게 한다. 저장소·packet strictness·실제 UI/비UI child restore·visited identity 검사에 더해, 지원 원본의 editor fresh test-play→저장→revision-bound 불러오기→fresh host 복원 왕복도 통과했다. [로그·범위·미실행 인수](verification/savegame-controller-20261204/summary.json). 당시 남은 배포 플레이어의 새 게임/불러오기 메뉴와 슬롯 화면은 2026-12-05에 Mac/Windows 소스와 player-scope Go backend에 연결했다. Linux editor/player 범위의 별도 프로세스 왕복도 통과했다. 실제 packaged app 종료·재실행, 첫 슬롯 UX, live renderer 자원의 원자 교체, 배포 템플릿의 저장 capability 연결·migration, Mac/Windows 빌드·GUI/GPU QA는 남았다. export와 지원되지 않는 원본의 플레이 admission은 계속 제한한다. Docker는 Linux 검사를 담을 수 있지만 Mac packaging·Windows 실제 실행을 대체하지 않는다.

> **2026-12-04 · F2 루트 적용 및 대상 검증(F3 IPC 전 기록):** 최신 개발본 `build/workspaces/game-ui`에 전체 활성 방문의 private CPU 후보 준비를 적용했다. 실제 Go 컴파일→독립 Goja→JSON transport→fresh Goja 검증 3개와 선택 Node 회귀101개가 통과했다. 추가 Goja 경계 검증은 UI 준비 실패 뒤 Simulation Physics 자원·공유 byte budget의 원복, 실제 UI의 modal 입력 차단/게임 시간 진행, 같은 프로젝트의 active/visited 두 레벨 identity 준비를 확인했다. 첫 Node 실행의 Cannon shape cooking 실패 주입 회귀는 shape type 검사로 수정한 뒤 같은 묶음을 재실행해 통과했다. [요약·로그·남은 검증](verification/savegame-world-20261204/summary.json). 전체 Go/Node/race/vet·원격 CI·Mac/Windows 실행과 실제 네이티브 표시/자원 교체는 미실행이다. 이후 F3 실제 IPC bundle을 fresh Goja CPU 후보 테스트 하네스에서 준비하고 이번 F4 controller의 저장/불러오기 명령까지 연결했다. 네이티브 메뉴·첫 새 게임 진입, broader admission/error-injection 및 OS 초점·포인터 캡처, live resource atomic swap, 앱 재시작·F5 플랫폼 인수는 남으며 103개 행 상태와 PROJECT-04 완료 기준은 유지한다.

> **2026-12-03 · 행동 상태 캡처와 새 VM 재개(F1):** 진행 중인 함수의 인자·지역 값, 대기·작업·보간·타이머와 큐를 ASCII 자료로 캡처하고, 같은 원본에서 준비한 새 행동 실행기에 연결했다. 전체 Node495개(신규11개 포함), 관련 일반·race·gameplayer 각각140개(실패·건너뜀0), vet와 Python packaging16·release16·nativeQA20개를 통과했다. 새 Goja의 세 시나리오와 부모 검사는 각140개에 포함된다. 새 소스의 전체 원격 CI는 별도 대기다. [대상 검증·독립 검토](verification/savegame-behavior-20261203/summary.json). 다음은 F2 simulation·physics·UI의 비공개 전체 후보 준비, F3 전체 checkpoint IPC, F4 슬롯·자원/표시의 원자적 교체·앱 종료 후 재개, F5 플랫폼 인수다. 전체 원격 CI·실제 게임 이어 하기 완료를 뜻하지 않으며 기존103개 행과 PROJECT-04 상태·완료 기준은 유지한다.

> **2026-12-03 · 방문 간 생성 이력과 실제 포털 왕복:** history-only capture와 private sidecar로 UI/비 UI 실제 child-host-desktop A→B→A, 후속 생성·삭제 참조 및 기존 지연 start/보상 의미를 확인했다. runtime 세 패키지 전체 일반·race·gameplayer 각각630개, studio 관련 일반·race·gameplayer 각각45개(각 실패·건너뜀0), 네 패키지 vet와 전체 Node484개를 통과했다. [원입력·실패/성공 로그·리뷰](verification/savegame-visit-history-20261203/summary.json)와 [보존 아카이브](verification/savegame-visit-history-20261203/targeted-evidence.tar.gz). 기존103개 작업 행·PROJECT-04 완료 기준은 그대로다. 전체 상태·continuation·물리·UI checkpoint, 새 VM·자원 준비와 원자적 교체, 슬롯·앱 종료 후 재개·배포 연결은 남아 있다. 파일15/UI13 제한·포함 실행 파일·공식 배포와 GUI/GPU 인수는 유지하며 전체 목표는 ACTIVE다.

> **2026-12-03 · 원본 컴파일 기준 자료 연결:** 선택한 한 레벨의 새 컴파일 결과에서 identity·선언 입력을 함께 만든다. 실제 두 레벨의 프로그램 실행·부모 삭제 뒤 생성 이력, 지속 주소와 변수 값 helper까지 연결해 확인했다. [대상 일반·race·gameplayer 각86개·studio vet와 독립 검토](verification/savegame-basis-20261203/summary.json). 이번 로컬 작업에서 Node를 다시 실행하지 않았으며 기존471개는 PR8 근거다. 전체 상태·방문 이력·VM·슬롯·배포 연결과 기존103개 완료 기준은 유지하고 전체 목표는 계속 진행한다.

> **2026-12-03 · 변수 값 후보:** 한 world/program의 살아 있는 소유자에 필요한 변수 목록을 원본 선언에서 도출하고, 정확한 타입·선택지와 actor 참조를 검증해 동결된 값 map으로 준비한다. 삭제된 entity 변수는 제외하고 일반 문자열은 바꾸지 않는다. [전체 Node471·Goja 각4·vet와 독립 검토](verification/savegame-values-20261203/summary.json). 실제 전체 상태 수집·원본 전달·VM·슬롯·배포 연결과 기존103개 완료 기준은 유지한다.

> **2026-12-03 · 지속 변수·신호 주소 후보:** 같은 identity 기준의 원본 선언과 프로그램 생성 출처를 대조해 삭제된 소유자의 변수·신호 주소도 타입·선택지 순서까지 검증한다. [전체 Node455·Goja 각3·vet와 독립 검토](verification/savegame-bindings-20261203/summary.json). 실제 Goja에서 발견한 선언 루프의 변수 가림을 수정하고 동일 검사의 실패/성공 근거를 보존했다. 선언 추출·원본 전달과 변수 값·전체 상태·VM·슬롯·배포 연결은 후속이며 전체103개 상태는 유지한다.

> **2026-12-03 · raw identity와 이력 후보 연결:** 프로그램/raw 출처를 구분하는 identity v2와 완전한 생성 이력을 받는 순수 준비 API를 추가했다. [대상 검증](verification/savegame-captured-20261203/summary.json). v1은 유지하며 누락 이력·설명되지 않는 생성 번호 공백은 거절한다. 이전 실행 출처 소스 `9611df3`의 [전체 원격 CI](verification/savegame-execution-20261203/final-run.json)도 통과했다. 현재 변경의 CI와 모든 typed 상태·private binding·전체 VM/슬롯/배포 연결은 별도이며 전체103개 상태는 유지한다.

> **2026-12-03 · 실제 생성 이력 연결:** 성공한 프로그램/raw 생성 출처를 공통 트랜잭션에 연결해 삭제 뒤에도 보존했다. 실패 후보의 이력·누락 표식은 남기지 않으며 이력 한도 초과가 기존 생성을 막지 않는다. [대상 검증과 범위](verification/savegame-witness-20261203/summary.json). 방문 간 이력 전달·raw identity 검증·모든 typed 상태·binding·전체 체크포인트·새 VM·슬롯·배포 연결은 계속 남아 있다. 전체103개 상태는 유지한다.

> **2026-12-03 · 객체 참조 후보 검증:** 프로그램 출처가 있는 생성 세대와 살아 있는/삭제된 액터 참조를 순수 후보에서 검증하는 내부 API를 추가했다. [이번 범위와 검증](verification/savegame-identity-20261203/summary.json). 실제 생성 이력 기록, 전체 typed 상태·체크포인트·새 VM 복원, 슬롯·배포 연결은 계속 남아 있다. 아래 23분야·103개 작업은 전체 목표이며 PR 한 건으로 완료하지 않는다.

우선 두 레벨 게임의 **슬롯 저장 → 앱 종료 → 같은 진행 재개 → Mac·Windows 독립 게임 내보내기**를 인수한다. 원본 컴파일·방문 이력, F1 행동 캡처/새 실행기, F2 Simulation/Physics/UI 후보 준비, F3 private checkpoint IPC와 fresh candidate 준비에 이어 F4의 slot save/load controller·revision CAS·복원 세션 재바인딩과 지원 원본의 editor fresh test-play를 연결했다. Mac/Windows 편집기 소스에는 네이티브 슬롯 창을 연결했고, Linux player scope 저장 backend도 연결했다. 실제 Mac/Windows 빌드·GUI/GPU 검증, live world/UI 자원의 원자적 교체, packaged 앱 프로세스 재시작, 저장 capability를 연결한 배포 템플릿과 실제 packaged GamePlayer 인수는 남았다. 네이티브 새 게임·불러오기 메뉴와 첫 복원 ACK 소스는 연결했다. 출시 게임의 저장·복원과 export admission은 아직 gate 상태다. 모든 typed 참조·actor/portal binding, 원본/배포 catalog·템플릿 전달과 전체 상태 inventory를 이 흐름에 결부하며 배포 자료 설계는 병행한다. 이후 게임 UI·오디오·게임 시스템과 AI 제작·에셋·편집·배포 검증 등 나머지 로드맵을 이어간다.

> **2026-12-03 · 다음 세이브게임 연결:** UI 실행 출처와 중첩 함수·분기의 실행 위치를 내부 런타임에 보존했다. [검증 기록](verification/savegame-execution-20261203/summary.json). 객체 세대·삭제 참조의 후보 검증, 전체 체크포인트·새 VM 복원, 플레이어·슬롯 연결은 계속 남아 있다. 전체103개 작업과 PROJECT-04 완료 기준은 유지한다.

> **2026-12-03 · 출처 기반 구현:** 검증된 원본 문서·지문·컴파일 결과와 작성 출처 대응을 묶는 준비 API와 본문 구조 검사를 추가했다. [대상 일반/race/gameplayer293개씩·vet·이전 출력16개 대조](verification/savegame-origin-20261203/summary.json)와 새 제품 `8ec5f1f`의 [같은 소스 전체 CI](verification/savegame-origin-20261203/final-run.json)를 통과했다. 전체 이어 하기·슬롯 화면·GUI/GPU/지원 기기 인수는 남아 있다.

> **12월2일 Cloud 후속 검증:** 최초 실패 수정과 콘텐츠 지문 v1을 포함한 제품 commit `60c3863`의 최종 같은 소스 QA가 원격 Mac 패키징·CPU 인수, 실제 Windows x64 및 Linux 일반·gameplayer·race·vet·Node·Python에서 통과했다. [직접 검증 근거](CLOUD-HANDOFF.ko.md). 당시 다음 구현은 컴파일 결과의 작성 출처 매핑이었으며, 전체 체크포인트·복원·슬롯 화면과 GUI/GPU·지원 기기 인수는 남아 있다. PROJECT-04 전체 이어 하기는 계속 진행 중이다.

기준일: **2026년 12월 4일**. 목표는 **코딩 없이 자연어로 게임을 만들고, WebView 없는 네이티브 편집기에서 확인해 macOS와 Windows 실행 파일로 배포하는 것**이다. 현재 목표와 저장소 로드맵에서 확인한 남은 범위 전체를 **23개 분야·103개 작업**으로 모았다. 기능별 미구현 범위, 부분 구현 뒤 남은 작업, 배포·실기기 검증을 포함한다.

현재 가장 큰 부족함은 **게임 UI·오디오·세이브게임·범용 게임 시스템과 AI 제작 과정을 연결해 작은 게임을 처음부터 끝까지 완성하는 경로**다. 네이티브 창, GPU API 연결, 물리, 여러 레벨과 포탈, 공용 OBJ 에셋, 앱 내부 AI 키 설정, 네이티브 내보내기는 이미 기반이 있다.

이 문서는 남은 범위를 읽기 위한 목록이다. 각 ID의 상세 완료 기준·선행 관계·구현 및 검증 이력은 [향후 구현 로드맵](ROADMAP.ko.md)을 기준으로 한다. 기능을 구현하면 두 문서의 해당 ID와 상태를 함께 갱신하고, 검증 근거는 로드맵에 남긴다. 작업 상태는 **대기 82개·진행 중 18개·구현 후 검증 중 3개**다. 게임 UI 작성·미리보기·직접 조작, 버튼 데이터·공통 실행·컴파일·종속성 수집에 이어 파이프6·네이티브 합성/입력을 소스에 연결하고 검증 중이며 UI-01·02는 진행 중이다. 한 행은 여러 기능을 포함하는 인수 단위이므로, 전체 완료 행이 없다고 이미 배포한 기능까지 없는 것은 아니다. **P3는 장기 후보이며 103개 전체를 첫 출시의 필수 조건으로 삼지 않는다.**

**현재 제작에 직접 영향을 주는 제한:** 개발본에서 새 게임 UI를 저장한 프로젝트 형식 13은 아직 플레이·게임 내보내기를 할 수 없다. 화면 작성에서 실제 게임·배포까지 이어지는 경로의 실제 폼 조작·AI 제공자·GPU·실기기 인수와 공개 배포 마감이 남아 있다. 소스 통합·CPU 검증과 QA용 편집기·화면 구동부·게임 템플릿 빌드는 마쳤으며, 기존 게임의 내보내기와 새 형식의 실행 거절을 확인했다. 기존 공식 1.13의 네이티브 게임 내보내기와 구별해서 읽어야 한다.

바로가기: [핵심 부족분](#먼저-볼-핵심-부족분) · [Unreal·Unity 비교](#unrealunity와-비교해-읽는-기준) · [배포본과 개발본](#현재-제품과-개발본의-차이) · [분야별 목록](#분야별-목차) · [세이브게임의 남은 연결](#세이브게임의-남은-연결) · [게임 UI의 남은 연결](#11-게임-ui와-접근성) · [출시 설정의 남은 연결](#출시-설정의-남은-연결) · [구현 순서·완료 판정](#구현-순서와-완료-판정).

## 먼저 볼 핵심 부족분

| 제작자가 완성하려는 것 | 아직 필요한 기능 | 연결 작업 |
| --- | --- | --- |
| 말로 요청한 게임을 끝까지 제작 | 프로젝트 전체 문맥, 계획·실행·검증·수정 반복, 변경 비교와 취소·복구, 자동 플레이 검사 | AI-01~08 |
| 타이틀부터 엔딩까지 진행 | 자유로운 게임 UI, 버튼·게임 규칙 연결, 오디오, 인벤토리·대화·퀘스트, 세이브 슬롯과 이어 하기 | UI, AUDIO, GAME, PROJECT-04 |
| 외부 리소스로 캐릭터와 세계 제작 | glTF/GLB, 텍스처·재질·조명·그림자, 스켈레탈 애니메이션, NPC 길 찾기, 확장 충돌체와 이동 안정성 | ASSET, RENDER, ANIM, PHYS, NPC |
| 편하게 편집하고 작업 복구 | 변환 기즈모·다중 선택, 도킹·레이아웃, 프리팹 마감, 분리 저장·자동 저장·백업, 조사·디버깅 도구 | EDIT, PROJECT, DEBUG |
| 다른 사람에게 안정적으로 배포 | 개발본 최종 인수, 앱·게임 템플릿·예제 일치, 배포 설정·버전 정보, 실제 Windows/Intel Mac·GPU 검사, 게시자 서명·공증 | BUILD, QA, RUN-01 |
| 더 큰 게임·팀·서비스로 확장 | 월드 스트리밍·프로파일링, 버전 관리·협업, 멀티플레이, 확장 SDK, 추가 장르·플랫폼 | WORLD, TEAM, NET, EXT, ADV |

아래 23개 분야에는 이 요약의 전체 작업 ID와 남은 범위를 적었다. 구현 상태와 출시 여부는 다르다. 특히 **CPU 검사 통과는 실제 화면·GPU·모든 지원 기기 실행을 확인했다는 뜻이 아니다.**

목록은 다음 네 가지 부족분을 함께 다룬다. 세부 기능에 서로 다른 상태가 섞일 수 있으므로 각 행의 ‘남은 범위’를 기준으로 읽는다. 작업 수는 기능의 크기나 전체 개발의 완료율을 뜻하지 않는다.

| 부족분의 종류 | 해당하는 예 | 완료에 필요한 것 |
| --- | --- | --- |
| 새로 구현할 기능 | 오디오, 세이브 슬롯, 스켈레탈 애니메이션, NPC 길 찾기 | 데이터·제작 화면·AI·실행·저장·배포 경로 구현과 검증 |
| 기존 기반의 확장 | 에셋 형식, 물리 질의, 렌더링·재질, 편집 도구 | 현재 지원 기능을 유지하면서 새 사용 사례와 한도를 검증 |
| 구현 중인 연결의 마무리 | 게임 UI, 프리팹·객체 수명, 게임 출시 설정 | 부분 모듈을 같은 소스·앱·게임 템플릿으로 통합하고 제작부터 배포까지 확인 |
| 실제 환경·배포 검증 | Windows/Intel Mac, GPU·IME, 실제 AI 제공자, 서명·공증 | 해당 기기·제공자·게시자 자격에서 실행한 결과와 미확인 범위 기록 |

## Unreal·Unity와 비교해 읽는 기준

Unreal·Unity는 에셋 가져오기·재질/조명·애니메이션·게임 UI·오디오·테스트/최적화를 각각의 제작 시스템으로 제공한다. 현재 Vibereal의 차이는 이 기능들을 폭넓게 갖춘 정도와 실제 제작·배포를 끝까지 연결하는 완성도에 있다. 위 핵심 부족분과 아래23분야는 그 격차를 현재 코드 기준으로 나눈 것이다. [Unreal 제작 시스템](https://dev.epicgames.com/documentation/en-us/unreal-engine/unreal-engine-5-9-documentation) · [Unity 제작 시스템](https://docs.unity.com/en-us/engine/6000.0/manual).

목표 차별점은 **자연어 요청→계획→편집→실행 검사→수정→네이티브 게임 배포를 주 제작 흐름으로 완성하는 것**이다. 지금은 검증된 변경안·네이티브 폼·실행 취소·프로세스 분리가 기반이며, 전체 제작 에이전트와 자동 플레이는 앞으로 구현할 범위다. Unity와 Unreal에도 AI 연결 도구가 있으므로 AI 연결 자체를 독점적 차별점으로 보지 않는다. 제작 성공률·수동 수정 횟수·완성 시간의 우위는 아직 입증하지 않았고 QA-04에서 확인한다. [Unity AI](https://unity.com/features/ai) · [Unreal 5.9 Preview](https://dev.epicgames.com/documentation/en-us/unreal-engine/unreal-engine-5-9-release-notes).

공식 자료 재확인일은2026년12월2일이다. Unity AI의 베타 안내와 패키지 조건, Unreal의 Preview·Experimental 범위를 정식 지원으로 확대하지 않는다. 상세 기능 대응은 [로드맵 비교표](ROADMAP.ko.md#unrealunity와-비교해서-읽기)에 연결한다. Unreal·Unity의 모든 기능을 복제하는 일과 첫 완성 게임의 필수 범위는 다르며, P3는 장기 후보로 유지한다.

## 현재 제품과 개발본의 차이

| 구분 | 현재 상태 | 앞으로 필요한 일 |
| --- | --- | --- |
| 공식 배포 1.13.0 build 14 | 네이티브 편집기·게임 내보내기, 공용 에셋·멀티레벨·포탈, 변수·수식·함수·속성 조회·대기/취소/보간 제공 | 아래 제작 기능 확장과 플랫폼별 검증. 소스가 새로 바뀌었다고 공식 실행 파일에 들어간 것으로 표시하지 않는다. |
| 미배포 1.14 프리팹 후보 | 계층·행동 재사용, 여러 레벨의 변경 전파, 재정의·복원·연결 해제와 다수의 자동/네이티브 검사 진행 | 최종 메뉴·일반 종료 등 남은 인수, 대상별 실행 확인, 설명서·앱·게임 템플릿을 맞춘 배포 마감. |
| 별도 객체 수명 개발본 | 공개 행동 7·프로젝트/장면 12의 생성·삭제·활성·액터 참조·프리팹 컴파일·양쪽 작성 폼·AI/저장 연결 구현. 동결 소스 462개를 기준으로 만든 수정 패키지에서 실제 Mac 게임 CPU 인수·전체 CPU 회귀와 코드 리뷰 통과 | 실제 작성 UI·GPU·지원 실기기 인수, 예제·버전 정보·공식 배포 마감. 공식 배포 기능이 아니다. |
| 미배포 1.15.0 build 16 첫 개발 패키지 | 정적 검사·세 대상 내보내기는 통과했지만 Mac 게임 레벨 재방문 실행은 실패. 이 시도는 보존 | 이후 수정본은 아래 새 패키지에서 검사했다. 첫 실패 결과를 성공으로 바꾸지 않는다. |
| 객체 수명 1.15 미배포 수정 패키지 `package-v2` | 수정 소스로 helper·템플릿·편집기를 다시 빌드. 세 대상 내보내기와 Mac 게임의 두 차례 왕복·재시작, 전체 CPU 회귀 통과 | 실제 UI/GPU·Windows/Intel Mac 게임 실행, 게시자 서명·공증·공개 배포. Windows 파일 속성의 버전 정보는 기존 값이며 동기화 필요. |
| 프로젝트 루트 게임 UI | 화면·공용 PNG·초안·직접 조작·버튼 폼·AI 변경·실행 통신과 Metal/OpenGL/D3D11 합성/입력을 소스에 연결. CPU 검사·독립 리뷰 후 별도 QA 사본에서 편집기·화면 구동부·게임 템플릿을 함께 빌드 | 실제 네이티브 조작·GPU 표시/입력·제공자·지원 기기와 UI 게임 배포 인수. 포함 실행 파일은 그대로이며, QA 패키지가 공식 배포나 UI 게임 지원을 뜻하지 않음. |

근거: [배포 및 환경별 검증](VERIFICATION.ko.md), [프리팹 진행 기록](ROADMAP.ko.md#114-프리팹--개발-중미배포), [객체 수명 진행 기록](ROADMAP.ko.md#실행-중-객체-수명--기반-구현-중미배포), [네이티브 자원 연결 계약](LIFECYCLE-CONTRACT.ko.md#네-번째-구현-네이티브-자원-준비와-표시).

네이티브 패키징 도구의 소스 구현과 독립 리뷰, 실제 Go 소비자 계약 검사·출력 보존 검사는 마쳤다. [첫 패키지 정적 검사](../build/qa-lifecycle-packaging/package-independent-review-v1.json)와 [내보낸 게임의 실패 기록](../build/qa-lifecycle-packaging/exports-cpu-v2/report.json)은 별도로 보존한다. 개발 원본의 포함 파일 20개는 보존했고, 새 helper·템플릿·편집기는 별도 빌드 사본에만 생성했다.

**객체 수명에서 마친 범위와 남은 일:** 레벨 재방문 검증의 소스 수정·대상 일반/race 각 29개 검사·[독립 코드 리뷰](../build/qa-lifecycle-packaging/playback-validation-independent-review-20261125-v1/report.json) 뒤 새 패키지의 [실제 게임 CPU 인수](../build/qa-lifecycle-packaging/exports-cpu-v3/report.json)와 [전체 CPU 회귀](../build/qa-lifecycle-packaging/regression-runs/package2-final-v1/report.json)를 통과했다. Node 312개·Go race 903개·gameplayer 893개·Python 26개·go vet가 통과했고 편집기의 내보내기 5개도 실행했다. 실제 작성 UI·GPU·지원 장치 인수와 예제·버전 정보·공개 배포 마감은 남아 있다. 이 결과는 객체 수명 패키지의 근거이며, 화면/GPU·모든 지원 플랫폼·새 UI 형식 13의 검증 결과로 사용하지 않는다.

**지금 구현 중인 게임 UI의 제약:** [UI 계약](GAME-UI-CONTRACT.ko.md)과 [진행 기록](ROADMAP.ko.md#게임-ui--데이터와-공통-배치-구현-중미배포)에 따라 별도 소스에서 작업한다. 새 UI를 저장하는 프로젝트 13은 장면 형식 12와 구별한다. 현재 개발 소스는 형식 13의 플레이·HTML·네이티브 내보내기를 명시적으로 거절하며 호스트 검사와 native 제한 안내의 컴파일을 마쳤다. UI가 생략된 형식 13도 같은 제한을 받으며, UI를 지우거나 무시해 기존 템플릿에 내보내지 않는다. 공식 1.13 배포본에는 이 형식이나 새 UI 기능이 들어 있지 않다.

최신 작성 단계의 [Go 통합 검사](../build/qa-game-ui-authoring-20261201-v1/go-tests-v1/report.json)는 대상 일반/race 각각 236개와 영향받는 패키지 vet를 통과했다. 실제 desktop IPC의 화면 저장·오류/수정 충돌·undo·PNG 가져오기/조회/삭제 보호와 미저장 초안의 비동기 배치를 확인했다. 양쪽 native 모델은 Mac175개·Windows110개, Mac 실제 Foundation 통신52개와 변경 소스의 대상별 컴파일을 통과했다. 전체 Go gameplayer1128개·race1138개와 go vet 및 독립 리뷰 결과는 [진행 기록](ROADMAP.ko.md#게임-ui--데이터와-공통-배치-구현-중미배포)에 남긴다. 실제 창/GPU·게임 UI 실행·새 배포물의 완료 근거로 확대하지 않는다.

GPU 미리보기의 후속 소스 연결은 [별도 체크포인트](../build/qa-game-ui-canvas-20261201-v1/checkpoint-v1.json)에서 추적한다. 공통 CPU77개·Mac 글꼴/PNG30개·Windows 게시 상태22개, Mac Universal/Windows x64·ARM64 helper의 전체 컴파일·링크와 정적 검사를 통과했다. 소스536개를 고정했으며 실제 GUI/GPU·장치 오류 인수·게임 UI 실행·배포는 남아 있다. 새 helper는 별도 QA 후보이고 개발본의 기존 포함 파일이나 공식 앱을 교체하지 않았다.

최신 직접 조작 개발은 [별도 체크포인트](../build/qa-game-ui-interaction-20261201-v1/checkpoint-v1.json)에 기록했다. 선택·이동·크기·자동 배치 순서와 지역 되돌리기를 초안/저장 경로에 연결하고, 공통 CPU172개·실제 JS 수정 후보16개·Mac Foundation37개·Windows interaction57개와 작성/게시 상태 회귀를 통과했다. Mac Universal·Windows x64/ARM64 화면 구동부의 전체 링크·정적 검사도 통과했으나 실제 조작/화면·게임 UI 실행·완성 앱/게임 배포는 남아 있다. 새 후보는 QA 사본에만 있으며 공식 배포와 기존 포함 파일은 갱신하지 않았다.

**UI 프로세스 연결 소스와 남은 실제 인수:** 엔진 파이프6·UI 시작 자료·순서 보존 입력·처리 확인, Go 호스트/자식의 UI 실행과 양쪽 네이티브 합성/입력 경로를 소스에 연결하고 CPU·전체 helper 빌드·교차 리뷰를 마쳤다. [최종 체크포인트](../build/qa-game-ui-wire-20261201-v1/checkpoint-v1.json)에서 소스와 검사 범위를 추적한다. CPU 검사와 대상별 컴파일은 실제 GPU 표시/클릭·지원 기기 실행·내보낸 게임을 대신하지 않는다. 프로젝트13 실행 제한을 유지한다. 버튼 작성 폼·AI UI 변경·Windows 보조 상태 문구 동기화도 후속 소스에 연결했다. 각 경로의 소스 통합·CPU 검증과 QA 템플릿 빌드는 아래 후속 단계에서 마쳤으며 실제 조작·GPU·지원 기기·UI 게임 실행 및 공개 배포 인수는 남는다. [연결 계약](GAME-UI-CONTRACT.ko.md#실제-프로세스와-네이티브-화면-연결--개발-중)에 준비 응답, 표시 허용, 초기화와 전환 정책을 기록한다.

앞선 UI 컴파일 연결은 [체크포인트](../build/qa-game-ui-compile-20261201-v1/checkpoint-v1.json)에 기록한다. 버튼에서만 쓰는 함수·프리팹·에셋을 실행/배포 사본에 포함하고, 세계 행동1/2를 보존하는 별도 UI 행동7 문맥과 사용처 수집을 연결했다. 실제 Go 컴파일 산출→Goja/Cannon의 UI 생성·중복 방지·방문 복원 및 전체 Node375·Go gameplayer1206·vet가 통과했다. 앞선 [버튼 데이터·실행 기반](../build/qa-game-ui-runtime-20261201-v1/implementation-v1/checkpoint-v1.json)과 함께 소스 근거를 보존한다. 당시 후속 작업이었던 통신·호스트·프레임·입력의 소스 연결과 CPU 검사는 위 파이프6 단계에서 마쳤다. 현재 남은 범위는 후속 버튼 작성 폼의 실제 조작·AI 제공자 인수, 실제 GPU 표시/클릭·지원 기기 인수와 배포 마감이며 프로젝트13 제한은 유지한다.

**버튼 작성·AI 연결의 최신 상태:** 양쪽 네이티브 버튼 동작 폼과 OpenAI·Ollama의 화면/요소/버튼 변경, 장면·공용 함수와의 일괄 저장/되돌리기를 소스에 연결했다. [전체 CPU 회귀](../build/qa-game-ui-actions-20261201-v1/root-cpu/full-v1/report.json)의 Node376·Go gameplayer1286·vet, 대상 일반/race·양쪽 폼 모델과 전체 helper 빌드·독립 코드 리뷰를 통과했다. Windows 보조 상태 문구도 표시 완료 프레임에 맞추도록 연결했다. 실제 창 조작·GPU 표시/클릭·AI 제공자 생성·지원 기기·배포 게임 인수는 남아 있다. 내장 명령 모드는 새 UI 생성에 대응하지 않는다. [최신 진행 기록](ROADMAP.ko.md#게임-ui--데이터와-공통-배치-구현-중미배포)에 검사 범위를 구분하며 UI-01·02 전체는 계속 진행 중이다.

**배포 준비의 최신 결과:** 템플릿 계약3과 프로젝트13 조기 거절, UI 통신 협상·CPU 준비 응답, 양쪽 네이티브 화면 검사 경로의 소스 구현·독립 리뷰를 마쳤다. [별도 QA 패키지](../build/qa-game-ui-packaging-20261201-v1/package-v1/provenance.json)는 582개 빌드 입력으로 helper·세 대상 템플릿·편집기를 함께 만들었다. [실제 패키지 CPU 검사](../build/qa-game-ui-packaging-20261201-v1/cpu-package/combined-v1/report.json)는 기존 게임의 세 대상 내보내기·Mac 게임 왕복/재시작/복구와 UI1/UI2/UI 생략 프로젝트13의 예상된 실행 거절을 확인했다. 전체 Go race는 첫 실행의 패키지 10분 제한 기록을 보존하고 같은 소스의 미완료 검사만 이어서 총 1,343개 통과·실제 자격 증명/Ollama 2개 제외, vet 통과를 확인했다. 화면 검사는 불투명 단색 표적을 읽는 소스/CPU·컴파일까지만 검증했으며 실제 GPU·텍스트·이미지 인수는 남는다. 미배포 1.16.0 build17의 Windows 버전 속성도 아직 기존 값이다. 프로젝트13 플레이·배포 제한은 유지한다.

**명령행 내보내기와 엔진 버전의 최신 결과:** [명령행 계약](NATIVE-EXPORT-CLI.ko.md)의 프로젝트·대상·새 출력 폴더, 세 대상 일괄 내보내기·결과 보고서와 Windows 엔진 버전 정보 동기화를 구현했다. 미배포1.17.0 build18의 [수정 QA 패키지](../build/qa-game-ui-export-cli-20261201-v1/package-v2/provenance.json)에서 실제 CLI34개·닫힌 출력 스트림3개, 기존 게임 내보내기·Mac 플레이어 CPU·프로젝트13 거절과 vet를 확인했다. 첫 전체 race는1,384개 통과·UI 파이프1개 실패·실제 자격 증명/Ollama2개 제외였고 동일 입력의 해당 검사 재실행은 통과했다. 최초 실패 원인은 미확정이며 최종 수정의 대상 일반/race43개씩과 별도로 기록한다. BUILD-05의 부분 범위이며 게임별 설정·실제 UI/GPU·지원 기기·공개 배포와 UI13 실행 인수는 남아 있다.

**앞선 게임 출시 설정의 현재 상태:** [출시 설정 계약](GAME-RELEASE-CONTRACT.ko.md)의 이름·버전·빌드·아이콘 저장, 양쪽 네이티브 폼, 게임 표시 정보와 내보내기 연결을 구현했다. 미배포1.18.0/build19의 [전체 빌드·정적 검사](../build/qa-game-release-settings-20261201-v1/package-v1/provenance.json)와 [실제 내보내기·파이프 CPU 인수](../build/qa-game-release-settings-20261201-v1/actual-package-v1/report.json)를 통과했다. 새 패키지로 기본값·사용자 아이콘·프로젝트 이름 상속의12개 산출물과 재배치한 Mac 게임4개의 파이프 실행을 확인했으며, 전체 gameplayer1715개·같은 소스의 분할 race1725개·vet를 통과했다. 최초 race 링크의 공간 부족 실패와 같은 소스 후속 결과는 별도 보존한다. [아래 세부 목록](#출시-설정의-남은-연결)에서 이 결과와 실제 폼·게임 창·운영체제 아이콘 표시 인수를 구분한다. BUILD-02는 진행 중이며 창·품질·입력·저장 위치·설치/제거·파일 연결도 남는다.

## 먼저 마무리할 개발과 검증

| 남은 일 | 완료를 확인할 방법 | 연결 작업 |
| --- | --- | --- |
| 개발 중인 프리팹을 실제 제작·배포 기능으로 마감 | 원본 변경·인스턴스 재정의·저장·되돌리기·레벨 왕복·최종 게임 실행을 같은 후보에서 재현 | EDIT-03, CORE-03, BUILD-05 |
| 객체 생성·삭제를 제작자에게 제공 | 네이티브 행동 폼과 자연어에서 적·탄환·아이템을 만들고 저장·재열기·플레이·내보내기까지 연결. 공개 프리팹 컴파일·폼·AI 연결의 소스 구현과 CPU 회귀 뒤 실제 UI·실기기·배포 인수 | CORE-06, CORE-04, EDIT-03, AI-03 |
| 새 표시 경로의 실기기 인수 | 소스·CPU 검사를 통과한 준비 응답 전 엔진 시작 금지, 오래된 방문 응답 거절, 실패 후 편집 화면 복원, 두 자원 묶음 한도와 전체 그리기 예산을 실제 Metal·OpenGL·D3D11 화면에서 확인 | CORE-06, RUN-01, RENDER-01, QA-03 |
| 장치 오류 복구의 실기기 인수 | Mac 장치 재생성과 Windows 최초 준비 실패 후 복구의 소스·CPU 검사는 통과했다. 새 중지 확인·오래된 GPU 작업 완료·최초 초기화 실패·복구 후 화면 재전송·수동 재시작을 실제 장치에서 확인한다. GPU 완료를 확인하지 못하면 새 자원을 만들지 않고 안내한다. 초기 회전·배율 장면의 색상 차이도 확인 | RENDER-01·06, QA-01·03 |
| 검증한 개발 패키지를 배포 후보로 마감 | 최신 출시 설정 QA 패키지의 전체 CPU 회귀까지 통과했으며 앞선 CLI 패키지의 첫 회귀 실패 원인은 미확정으로 보존한다. 예제·사용 설명서·게임별 배포 설정과 실제 UI/GPU·지원 장치 검증을 맞춰 공개 배포를 마감 | BUILD-02·05, CORE-06, RUN-01, QA-01·02 |
| 지원 장치와 배포 절차 확인 | 실제 Windows x64/ARM64·Intel Mac·D3D11, 최소 OS/GPU, IME·다중 모니터·접근성·장시간 실행, 실제 AI 제공자, Apple 공증·Windows 게시자 서명을 각각 검증 | QA-01~04, BUILD-03, AI-06 |
| 게임 UI 기반을 실제 제작·플레이로 연결 | 공통 데이터·PNG·배치·바인딩 기반을 검토한 뒤 양쪽 네이티브 작성 화면, 순서가 보존되는 UI 이벤트, 타이틀/플레이/일시 정지, 텍스트·이미지 GPU 표시와 배포 게임을 같은 시나리오로 검사 | UI-01~04, INPUT-01, ASSET-02, BUILD-05 |

CPU 검사에서 준비 응답을 대신 보내거나 다른 OS용 실행 파일을 컴파일한 결과는 실제 GPU 표시·실기기 실행의 증거가 아니다. 앞선 객체 수명 패키지 단계의 전체 회귀는 당시 새 helper·템플릿을 포함한 빌드 사본의 결과다. 당시 편집기 race는 실제 자격 증명/Ollama 2개, gameplayer는 이 2개와 비지원 내보내기 5개만 제외했다. 당시 UI 실행 기반의 대상 race274·전체 gameplayer1172와 새 private helper 링크는 별도 입력/결과이며 새 게임 템플릿이나 전체 편집기 race를 검증한 것으로 표시하지 않는다. 개발 원본의 구형 포함 파일로 실행한 결과와 구별한다. 과거 소스별 검사·제외 항목·실패와 수정 이력은 [로드맵 진행 기록](ROADMAP.ko.md#실행-중-객체-수명--기반-구현-중미배포)에 보존한다.

## 자동 마감 목표와 순서

현재 목표는 quota-free 검증을 유지하면서 의존 순서대로 Linux에서 끝낼 수 있는 P0/P1을 구현하는 것이다. 각 범위는 코드 변경 또는 이미 구현된 current-source 경로의 표적 확인, 실행 가능한 Go/Node/Python/native shared-model 검사, 두 진행 문서의 상태·증거 갱신으로 마감한다.

PR #13은 누적 범위였지만 `df86c295d90be58b20e3127ccc84077d04200b4f`로 이미 main에 병합됐다. 다음 작업부터는 루트 `AGENTS.md` 절차에 따라 하나의 작업 단위당 PR 하나를 만들고, quota-free 검증 및 서브에이전트 리뷰와 필요한 수정·재리뷰를 마친 뒤 최신 리뷰 head를 병합한다. 병합 상태와 merge commit을 기록한 다음에만 다음 단위로 이동한다.

1. **QA-02 — Linux quota-free Docker runner와 PR closeout:** PR #120은 final head `19eecd36bf87110b1c418c02cc2fa1f7b80189a7`를 별도 무발견 재리뷰 후 merge commit `f8365a5cdda0662759fc3ef7e61e730e80cee9f8`로 병합했다. source commit `bc924c9697ebe7cff62fc6d3d2fe0f120616db2d`에서 rootless scratch Docker smoke와 29/29 Linux 명령이 통과했고 Node 629/629였다. Image는 0 byte이며 네 Mac/Windows artifact 함수는 명시 제외했다. `[skip ci]`로 Actions quota를 사용하지 않았고 로컬 결과를 status check로 게시하지 않았다. 수정·재리뷰·merge 근거는 PR #120의 별도 댓글 [#7504694625](https://github.com/zxcv859500/vibereal/pull/120#issuecomment-7504694625), [#7504791639](https://github.com/zxcv859500/vibereal/pull/120#issuecomment-7504791639), [병합 기록](verification/qa02-docker-pr120-merge-closeout-20261208/summary.json)을 참조한다. 남음: 지속 PR event/status 전달용 별도 service와 Mac/Windows acceptance.
2. **PROJECT-04 — Linux savegame 연결 마감, Mac/Windows 인수 대기:** 슬롯 저장·복원·복구·삭제, editor/player scope 격리, migration·level fallback·revision CAS, 첫 accepted frame과 별도 프로세스 fresh-host 복원을 Linux에서 구현·검증했다. 최신 Docker 전체 QA는 source commit `bc924c9697ebe7cff62fc6d3d2fe0f120616db2d`에서 29/29를 통과했고, 현재 main 제품 source manifest 797/797 및 PROJECT-04 핵심 15/15 파일이 동일하다. [최신 full run](verification/docker-linux-ci-qa02-host-tools-review-fixes-20261208/summary.json) · [현재 main 비교·플랫폼 선행조건](verification/project04-current-source-after-qa02-20261208/summary.json). 남음: Xcode/xcrun으로 Mac Universal player·manifest v5 재생성, LLVM-MinGW로 Windows x64/ARM64 player·manifest v5 생성, 양 OS 실제 GUI/GPU·filesystem·패키지 재시작 인수. 현재 Linux에는 두 toolchain이 없다. HTML persistent save는 별도 미지원 계약이다.
3. **WORLD-01 — Linux 방문/저장 경계 마감, 플랫폼 인수 대기:** 방문 이력 capture/restore, A→B→A 재방문, 동적 actor·세대, physics reset, 이탈 시 wait/task/tween 취소와 active save fresh-host 복원을 Linux에서 확인했다. 최신 Docker 전체 실행 source `bc924c9697ebe7cff62fc6d3d2fe0f120616db2d`에서 29/29 명령·Node 629/629가 통과했고, 현재 main 제품 경로 797/797 및 WORLD-01 핵심 7/7 파일이 그 manifest와 정확히 일치한다. [최신 full run](verification/docker-linux-ci-qa02-host-tools-review-fixes-20261208/summary.json) · [current-main 비교·플랫폼 조건](verification/world01-current-source-after-qa02-20261208/summary.json). PR #56은 merge commit `7fbf5d6c9bd013dec88ef4e388463afdf0d65c57`로 병합됐다. 남음: Mac/Windows player·manifest build, GUI/GPU·filesystem·패키지 재시작 acceptance; 필요한 Xcode/xcrun·LLVM-MinGW는 Linux에 없다.
4. **CORE-06 — Linux 동적 객체 lifecycle 마감, 플랫폼 인수 대기:** 생성/삭제/활성 전환·actor generation·이벤트/physics/render/frame 정리·rollback을 구현하고 표적 Node 94/94 및 Goja child/world/UI/host·save 검사 6/6으로 확인했다. 최신 Docker 전체 실행은 29/29 명령, Node 629/629를 통과했고 current main 제품 manifest 797/797 및 CORE-06 핵심 9/9 파일이 full-run source와 동일하다. [최신 full run](verification/docker-linux-ci-qa02-host-tools-review-fixes-20261208/summary.json) · [current-main 비교·외부 조건](verification/core06-current-source-after-qa02-20261208/summary.json). PR #58은 merge commit `2d55aec8df5bf15e369aa8c0cce87cf3ccacac4e`로 병합됐다. 남음: Xcode/xcrun의 Mac build, LLVM-MinGW Windows x64/ARM64 build와 양 OS GUI/GPU·filesystem·실기기 재시작 인수.
5. **AI-01 — Linux 전체 프로젝트 문맥 구현 완료, native/실제 제공자 인수 대기:** 최신 canonical-root 전체 run은 29/29 명령·Node 594/594를 통과했고 AI 문맥·Game UI 관련 Go 검사 7개가 normal/race 로그에서 모두 통과했다. 현재 루트 재검사에서도 Go normal 1.324초/race 10.233초, `go vet`, native/web source wiring 20/20이 통과했다. Windows UI는 모델 정점·면 및 PNG 원본 제외를 안내하며 검사 assertion의 오래된 일반 “이미지 원본” 문구를 수정했다. 현재 레벨 기본 범위를 보존하고 전체 레벨 문맥은 opt-in, 512 KiB 초과는 거절한다. 장면·규칙 patch는 현재 레벨과 공용 함수만 바꾸고, 프로젝트 Game UI는 별도 쓰기 대상으로 같은 변경·undo에 포함한다. 다른 레벨의 장면 내용은 읽기 전용이다. AI-01 closeout PR #60 head `3c6d7c69543985ba122abf9a6b72edb054b2b953`는 리뷰 코멘트 #7481220940에서 무발견 확인을 받고 merge commit `b36c2625d61d8178fe6c6e9c22115dfdf4aabde1`로 병합했다. 실제 OpenAI/Ollama 요청은 자격 증명, AppKit/Win32 build·GUI는 Mac/Windows toolchain/device가 필요하다. [current-root/full-run 근거](verification/ai01-current-root-linux-20261207/summary.json) · [전체 로그·source manifest](verification/qa02-current-root-linux-20261207/summary.json).
6. **AI-02 — Linux 제작 에이전트 구현·표적 검증 완료, native/실제 제공자 인수 대기:** opt-in 에이전트는 최대 4단계로 나누고 각 단계를 임시 프로젝트에서 검증한 뒤 한 번의 undo 가능한 변경으로 반환한다. 실패·취소는 부분 편집을 저장하지 않고 OpenAI 잘못된 단계는 한 번 재작성한다. 최신 canonical-root full run의 AI 관련 Go 테스트 12개가 normal/race 양쪽 로그에서 통과했다. current-root에서 동일한 focused Go 12개는 normal 1.499초/race 11.202초로 통과했고, vet·native/web wiring 20/20·`node --check web/editor.js`도 통과했다. 최신 출력은 evidence summary에 SHA-256과 함께 보존했다. AI-02 evidence PR #62의 head `35dc4ff758caa0c57524348de5c69f6234b3697b`는 무발견 리뷰 코멘트 #7481704370 후 merge commit `00b5cc05df419b33c108a2f5a36e073d559bc4c7`로 2026-12-07 12:16:13Z에 병합됐다. 실제 OpenAI/Ollama 요청에는 제공자 자격 증명·Ollama server가, native UI에는 Mac/Windows toolchain·device가 필요하며 AI-02는 자동 플레이를 수행하지 않는다. [current-root·전체 run·로그 근거](verification/ai02-agent-linux-20261206/summary.json) · [29/29 전체 로그·source](verification/qa02-current-root-linux-20261207/summary.json).
7. **PHYS-02 — Linux 구현·검증 완료, native OS 인수 대기:** capsule/trigger, component kinematic body, 정적 mesh, mesh-to-mesh overlap, 최대 8 shape compound와 renderless collider/trigger preview를 Linux 제품 경로에 연결했다. PR #19·#21·#23의 구현/리뷰 근거는 아래 개별 summary에 있다. 검증 기준 main `92c2161805a01efea7140868946a901f98b50bc0`에서 canonical-root QA source `3af504de0335ed6bb54a1e37244d563d923abbfb`의 794개 파일 중 793개는 바이트 단위로 일치하며, 유일한 차이는 무관한 AI context UI guard다. 현재 루트 `node --test tests/engine.test.cjs` 13/13, `node --test tests/physics.test.cjs` 20/20, canonical-root 전체 QA 29/29·Node 594/594가 통과했다. 실제 physics shape와 preview의 parent affine/shear 변환도 재검증했다. 형상 드래그 authoring handles는 EDIT-02 범위로 분류했다. PHYS-02 current-root closeout PR #65 head `8e2a27a724340e008dc64f9d52f30811e845246e`는 무발견 리뷰 코멘트 #7482221960 후 merge commit `e2d492760aae07ce2a38b3d0a36980979df87065`로 2026-12-07 12:36:54Z에 병합됐다. 남은 PHYS-02 인수는 Mac/Windows native build·GUI/GPU·지원 기기다. [현재 루트 근거](verification/phys02-current-root-linux-20261207/summary.json) · [29/29 full run](verification/qa02-current-root-linux-20261207/summary.json) · [renderless 구현·리뷰](verification/phys02-renderless-gizmos-linux-20261206/summary.json).
8. **QA-03 — desktop OBJ 가져오기 중 자식 종료·취소 처리:** opt-in quota-free Linux 검사에서 자식이 요청을 모두 읽은 뒤 종료하거나 대기 중인 가져오기를 취소하면 빈 결과를 돌려주고, 후속 정상 OBJ 가져오기가 새 자식에서 성공함을 확인했다. 일반/race 모두 통과하고 기본 실행은 skip된다. [로그·해시·범위](verification/qa03-obj-child-crash-linux-20261207/summary.json). 장시간 soak, GPU/device-loss와 Mac/Windows GUI·파일시스템 검증은 남는다.
9. **QA-03 — 손상된 시작 저장 파일의 복구 지점 복원:** 기존 Go 복구 경로를 현재 main에서 표적 확인했다. 손상된 `project.json`은 열리지 않고 검증된 자동 세대가 표시된다. 선택한 세대 복구는 파일을 원자적으로 교체하고 요청 ID가 일치하는 ACK를 돌려주며 디스크에서 재열기까지 성공한다. Go normal/race가 통과했다. [로그·해시·범위](verification/qa03-corrupt-autosave-recovery-linux-20261207/summary.json). 강제 전원 손실, 파일시스템 고갈과 native GUI·지원 OS 인수는 별도다.
10. **QA-03 — OBJ parser 내부 예외의 desktop 오류 전달·재시도:** 유효한 사각형 OBJ를 넣고 자식 테스트 프로세스에서 triangulation 내부 예외를 결정적으로 주입했다. `desktop.importOBJ`가 오류를 반환하고 부분 장면을 내보내지 않으며, 뒤이은 유효한 OBJ가 새 자식에서 정상 import됨을 Go normal/race로 확인했다. 기본 회귀에서는 opt-in 검사로 skip된다. 독립 리뷰의 tmpfs 경로 P2를 반영해 재실행했고, final head `5876bd7e403eb81223eb0ddab2c82e2ff6b52cba`는 코멘트 [#7494740283](https://github.com/zxcv859500/vibereal/pull/100#issuecomment-7494740283)에서 추가 finding이 없었다. PR #100은 2026-12-07 20:13:31Z merge commit `dfae33dcc5ec4eac92d4ac81eca52e1b7741f25c`로 병합됐다. [로그·해시·범위](verification/qa03-obj-parser-fault-linux-20261207/summary.json). 이는 parser defect나 GPU/native GUI 장애 주입이 아니다.
11. **QA-03 — 자동 저장 세대 5분 지속성 soak:** Linux tmpfs에서 매 100ms 새 유효 generation을 강제로 기록하고, 3,000회 동안 회전·목록·checksum·재열기·파일/바이트 한도를 검사했다. normal/race는 각각 5분간 통과했고 기본 실행은 skip한다. 독립 리뷰는 final head `1ee30109d487ab160cbb768c6f7849a5f0c53a0f`에서 추가 finding이 없었다([코멘트 #7495550767](https://github.com/zxcv859500/vibereal/pull/102#issuecomment-7495550767)). PR #102는 2026-12-07 20:44:04Z merge commit `9290500830674a4faacea28be8e522b2f9d25ffd`로 병합됐다. [로그·해시·한계](verification/qa03-project-generation-soak-linux-20261207/summary.json). 제품의 5분 보관 간격은 기존 제어 시각 단위 검사로 확인하며, 이 soak가 그 간격 대기를 대신하지 않는다. 물리 디스크·전원 손실, Mac/Windows filesystem·실기기 인수는 별도다.

12. **PHYS-03 — 회전 지지체의 점프 속도 상속:** PR #105는 yaw 접선 속도를, PR #107은 X축 pitch·Z축 roll의 접촉점 수직 속도를 점프 틱에서 정지 대조와 비교했다. pitch/roll 새 회귀 1/1·관련 표적 52/52가 통과했고 PR #107은 무발견 리뷰 후 merge commit `5bbf3466ee61cecf0a5733f57175734857c5a12d`로 병합됐다. [pitch/roll 근거](verification/phys03-pitch-roll-jump-linux-20261207/summary.json). 남은 다른 collider·경사, 고속 충돌·보간, 캐릭터 안정성과 Mac/Windows 인수는 다음 별도 단위다.
13. **PHYS-03 — 움직이는 경사 지지체 조합:** 정적·위로 이동하는 키네마틱 15° 상자 경사에서 오르막 진행과 지면 판정을 확인했다. 점프 틱에 속도를 초기화해 키네마틱 경사의 수직 지지 속도가 상승량에 반영됨을 확인했고 새 회귀 1/1·표적 53/53이 통과했다. PR #109는 무발견 리뷰 후 merge commit `7356e0f6cdc1628daae706a795e85056a8039a50`로 병합됐다. [근거](verification/phys03-moving-slope-jump-linux-20261207/summary.json). 다른 경사 각도·collider·회전 지지체, 고속 충돌·보간, Mac/Windows 인수는 남는다.

14. **PHYS-03 — 고속 충돌의 적응형 하위 틱:** 120Hz 논리 틱 안에서 콜라이더 크기와 선·각속도에 따라 최대 128회 물리 하위 틱을 적용했다. 최소 0.05m 충돌체, 축별 100m/s, 얇은 벽, 30/60/120Hz 재현율, 같은 틱 안의 순간 접촉 이벤트, 한 틱 힘과 체크포인트 복원을 확인했다. 표적 Node 57/57 통과. PR #112는 최종 리뷰 무발견 후 head `91183ea0484039f2d4ce5e57b3071057313e2ffb`에서 merge commit `222f0304cb984322b18965db36c0b0b66db319ba`로 병합됐다. [리뷰와 근거](https://github.com/zxcv859500/vibereal/pull/112#issuecomment-7498373213), [Linux 로그·해시·한계](verification/phys03-high-speed-collision-linux-20261207/summary.json). Actions status check가 아닌 quota-free 로컬 Linux 결과다. 128 하위 틱을 넘는 작은 질량·큰 충격량 조합은 별도고, 프레임 보간은 15번 항목이다.
15. **PHYS-03 — 프레임 보간:** 이전·현재 런타임 포즈를 실제 플레이 renderer에 연결하고, 수신 프레임 간 위치·크기 선형 보간과 방향 slerp를 requestAnimationFrame에서 적용했다. affine shear는 rotation/stretch residual 보간으로 보존한다. 결정적 30fps snapshot을 30/60/120Hz render loop에 전달해 표시 행렬의 위치·회전·변화하는 크기와 변화하는 shear affine 행렬 전체를 확인했다. 30Hz는 위상을 반 간격 이동해 중간 표시 프레임도 검사했다. 표적 75/75 통과. PR #114는 최종 head `213051aa5e90ac8e31e5b27ce8513d196e15102e` 무발견 리뷰([코멘트](https://github.com/zxcv859500/vibereal/pull/114#issuecomment-7499363124)) 후 merge commit `779f4195cad82055054ffdf71250d29338e39190`로 병합됐다. [Linux 근거](verification/phys03-frame-interpolation-linux-20261207/summary.json). WebGL 기기·Mac/Windows GUI/GPU 인수는 남는다.
16. **PHYS-03 — 극단 충격량 속도 한계:** 질량 0.1·구체 크기 0.05m·축별 충격량 100kg·m/s 조합은 무제한 계산상 128 하위 틱을 넘는다. 충격 직후 축별 ±100m/s로 제한하고, 같은 틱의 후속 속도·회전·힘 변경 뒤 솔버 직전에 예산을 다시 계산한다. 기본 얇은 벽 사례는 116/128 하위 틱, 후속 액션·체크포인트 왕복·비활성화 후 재활성화는 127/128 하위 틱에서 접촉을 보존했다. ABI 1 복원, destroy/discard 정리, 변경 롤백까지 `physics`·`behavior` 표적 Node 62/62로 확인했다. PR #116은 최종 리뷰 무발견([코멘트](https://github.com/zxcv859500/vibereal/pull/116#issuecomment-7500545395)) 후 merge commit `100e377e3c3f4b6b19e9be636c58144e84dc86a1`로 병합됐다. [근거](verification/phys03-extreme-impulse-linux-20261207/summary.json). Mac/Windows native GUI·GPU·실기기 인수는 남는다.

목표 종료 조건은 표의 모든 Linux 실행 가능 P0/P1이 근거와 함께 완료되거나, 남은 각 항목이 필요한 Mac/Windows/GPU/서명/자격 증명 등과 현재 증거로 구체적으로 분류된 상태다. Linux 결과를 다른 OS의 인수로 올려 쓰지 않는다.

## 우선순위와 읽는 법

**P0**는 범용 기반과 배포 신뢰성, **P1**은 작은 게임 완성, **P2**는 품질·규모·반복 제작, **P3**는 추가 장르·플랫폼 후보다. 아래 상태는 로드맵의 작업 단위 상태이며, 각 표에는 이미 제공하는 기능을 제외한 **남은 범위**를 적었다. 개발 중인 객체 수명의 제한된 자원 연결은 CORE-06에서 추적한다. 범용 재질·셰이더·GPU 리소스 체계 전체를 요구하는 RENDER-01과 구분한다.

## 분야별 목차

| 분야 | 작업 ID | 개수 |
| --- | --- | --- |
| [게임 데이터·행동](#1-범용-게임-데이터와-행동) | CORE-01~06 | 6 |
| [AI 제작](#2-ai-중심-제작-흐름) | AI-01~08 | 8 |
| [프로젝트·저장](#3-프로젝트와-저장) | PROJECT-01~05 | 5 |
| [네이티브 편집기](#4-네이티브-편집기와-재사용) | EDIT-01~05 | 5 |
| [에셋](#5-에셋-파이프라인) | ASSET-01~05 | 5 |
| [렌더링·그래픽 API](#6-렌더링과-그래픽-api) | RENDER-01~07 | 7 |
| [애니메이션·연출](#7-애니메이션과-연출) | ANIM-01~04 | 4 |
| [물리·캐릭터 이동](#8-물리와-캐릭터-이동) | PHYS-01~04 | 4 |
| [NPC·길 찾기](#9-npc와-길-찾기) | NPC-01~03 | 3 |
| [게임 시스템·장르](#10-게임-시스템과-장르) | GAME-01~04 | 4 |
| [게임 UI·접근성](#11-게임-ui와-접근성) | UI-01~04 | 4 |
| [오디오](#12-오디오) | AUDIO-01~03 | 3 |
| [입력·카메라](#13-입력과-카메라) | INPUT-01~04 | 4 |
| [레벨·월드](#14-레벨과-월드) | WORLD-01~04 | 4 |
| [런타임·프로세스](#15-런타임과-프로세스) | RUN-01~05 | 5 |
| [디버깅·성능](#16-디버깅과-성능-도구) | DEBUG-01~05 | 5 |
| [빌드·배포](#17-빌드와-배포) | BUILD-01~05 | 5 |
| [실기기·품질 검증](#18-실기기-검증과-품질) | QA-01~04 | 4 |
| [협업·버전 관리](#19-팀-협업과-버전-관리) | TEAM-01~03 | 3 |
| [멀티플레이·온라인](#20-멀티플레이와-온라인-기능) | NET-01~04 | 4 |
| [확장 SDK](#21-확장-sdk와-제작-생태계) | EXT-01~03 | 3 |
| [설명서·제품 경험](#22-설명서와-제품-경험) | DOC-01~04 | 4 |
| [장기 확장](#23-장기-확장-후보) | ADV-01~04 | 4 |

## 1. 범용 게임 데이터와 행동

변수·수식·조건·이벤트·레벨/공용 함수·58개 속성 조회·대기/취소/보간은 제공한다. [상세 완료 기준](ROADMAP.ko.md#범용-게임-데이터와-행동)

| ID | 우선 | 진행 | 남은 범위 |
| --- | --- | --- | --- |
| CORE-01 | P0 | 구현 후 검증 중 | Go와 JavaScript의 3단계 부모 행렬(회전·비균일 크기·shear)을 1e-9 허용 오차로 대조하고 display matrix·형식 분리를 일반/race로 확인했다. Node의 THREE 기준 및 physics 검사 13개도 통과했다. 실제 macOS/Windows native viewport·GPU/충돌 인수는 별도다. [근거·제한](verification/core01-transform-parity-linux-20261205/summary.json). |
| CORE-02 | P0 | 진행 중 | project format 17 custom component storage/strict validation/AI patch/JS runtime/prefab/fingerprint/native editor source가 연결됐다. CORE-02A 여덟 actor의 profile·선택 변환, CORE-02B generic `gameplay.role`, CORE-02C versioned built-in mode preset은 Linux에서 검사했다. [CORE-02A](verification/core02a-full-profile-conversion-linux-20261206/summary.json), [CORE-02B](verification/core02b-gameplay-roles-linux-20261206/summary.json), [CORE-02C](verification/core02c-mode-presets-linux-20261206/summary.json). CORE-02D의 browser/native/AI mode edit handoff는 host transaction과 저장·재열기까지 Linux 표적으로 통과했다. [CORE-02D](verification/core02d-mode-authoring-linux-20261206/summary.json). 남은 조건은 Mac/Windows native build·GUI/GPU/device acceptance와 live AI provider credentials다. |
| CORE-03 | P0 | 진행 중 | 최신 개발본 Linux 전체 Go normal/gameplayer/race, Node와 실제 행동 파이프가 통과했고, 표적 결과에서 프리팹 정의/참조·인스턴스 입력 전파·공용 함수·spawn lifecycle·레벨 왕복 actor identity·checkpoint capture가 확인됐다. [테스트·전체 실행 근거](verification/core03-linux-behavior-integration-20261205/summary.json). stale native template 검사는 별도 제외되어 있으며 same-tree Mac/Windows export, 네이티브 폼과 패키지 게임 실행, GUI/GPU/실기기 검증은 남아 있다. |
| CORE-04 | P0 | 진행 중 | bounded·versioned descriptor v1에 이어 프로젝트 13/장면 12의 행동 형식 8 `LogicVariable.typeSchema`를 Go/JS 검증에 연결했다. 초기값·`set`·체크포인트 검증, typed array/map의 `length`·primitive 및 nested `get`, array `append`/`removeAt`·`contains`·`sort`, map `put`/`delete`·`hasKey`, bounded array/map `forEach`를 지원한다. map 원소는 string key·value·순번과 UTF-16 키 순으로 snapshot 바인딩한다. Go/JS authoring과 JS runtime은 descriptor 일치형 composite function parameter/local/return을 지원하며 실제 compiled Goja에서 nested parameter get, local, return, 결과 저장을 확인했다. [함수 근거](verification/core04-composite-functions-linux-20261205/summary.json). AI structured output은 scalar-leaf array/map 작업과 composite array/map/record 상태 변수·함수 지역값을 생성하며, bounded JSON-string initial을 Patch decode에서 복원한 뒤 strict validator로 확인한다. [복합 변수 AI 근거](verification/core04-ai-composite-variable-schema-linux-20261205/summary.json). macOS/Windows 변수 창은 array/map/record `typeSchema` JSON 및 초기값 입력 source를 연결하고, game-scope descriptor를 레벨 간 비교한다. 중첩 구조와 최상위 record 작성이 가능하며 shared Windows portable validator가 descriptor와 typed 초기값을 확인한다. [AI schema](verification/core04-ai-collection-schema-linux-20261205/summary.json), [native variable source·compile limit](verification/core04-native-collection-editor-source-20261205/summary.json), [중첩 descriptor 작성](verification/core04-native-nested-descriptor-authoring-linux-20261205/summary.json), [복합 순회](verification/core04-map-iteration-linux-20261205/summary.json), [기본 순회](verification/core04-collection-iteration-linux-20261205/summary.json), [복합 값](verification/core04-composite-integration-linux-20261205/summary.json), [길이](verification/core04-collection-length-linux-20261205/summary.json), [조회](verification/core04-collection-get-linux-20261205/summary.json), [변경·검색·정렬](verification/core04-array-mutation-linux-20261205/summary.json). 네이티브 `forEach`와 9종 컬렉션 수식 입력 source는 Linux portable C++/source 검사로 연결했다. `get`은 중첩 array/map/record 결과 descriptor를 합성한다. `append`/`removeAt`/`put`은 현재 Go/JS runtime과 맞춰 primitive leaf만 처리하며, 결과 배열·맵은 원본과 같은 `typeSchema`에만 대입한다. [네이티브 수식 근거](verification/core04-native-collection-expressions-linux-20261205/summary.json), [action editor 근거](verification/core04-native-foreach-editor-linux-20261205/summary.json). computed `get` 입력의 `get`·`length` chaining과 search/sort/mutation의 computed 입력을 연결했다. 복합 actor leaf는 strict 참조 검증과 checkpoint source-session remap을 지원한다. [nested actor 근거](verification/core04-nested-actor-composites-linux-20261205/summary.json). 행동 형식 9 계층 상태 머신은 Go/JS authoring·runtime과 프로젝트 13 strict AI schema까지 연결했다. [상태 머신 근거](../../../../docs/verification/core04-state-machines-linux-20261205/summary.json). 프리팹 remap은 [Linux 검증](verification/core04-state-machine-prefabs-linux-20261205/summary.json)으로 연결했다. native 형식 9 보존·승격은 [CPU/source 검증](verification/core04-native-state-machine-promotion-linux-20261205/summary.json)을 통과했다. native 구조 validator는 [Windows CPU·macOS source 검사](verification/core04-native-state-machine-validation-linux-20261205/summary.json)로 연결했다. 목록·폼 기반 그래프 작성 UI는 Mac/Windows source에 연결하고 Linux portable/source 검사를 통과했다. OS별 GUI 빌드·조작·GPU 인수는 별도이며 prefab capture UI는 상태 머신 선택까지 연결했다.  live AI provider generation에는 자격 증명이 필요하다. native Mac/Windows build·GUI/GPU acceptance는 Linux에서 검증할 수 없다. [chaining 검증](verification/core04-chained-collections-linux-20261205/summary.json). 복합 조건의 `eq`/`ne`는 정확히 같은 descriptor를 요구하고 nested record·array·map 값을 구조적으로 비교한다. [Linux 검증](verification/core04-composite-conditions-linux-20261205/summary.json). Xcode/MinGW와 실제 Mac/Windows GUI/GPU 검증은 Linux에서 확인하지 않았다. [actor checkpoint 근거](verification/core-04-direct-actor-savegame-20261204/summary.json). [프리팹 상태 머신 Linux 검증](verification/core04-state-machine-prefabs-linux-20261205/summary.json). 상태 그래프 목록·폼 UI는 구현했다. 프리팹 캡처 native UI에서 상태 머신 선택을 지원한다. |
| CORE-05 | P0 | 구현 후 검증 중 | 배포 행동 API의 미확인 플랫폼 실행 검증. 향후 표현 방식·선택적 스크립트의 범위와 버전 계약 유지. |
| CORE-06 | P1 | current-main full-run source 일치; Linux lifecycle 검증 완료 · native acceptance 대기 | 최신 Docker 전체 실행 source commit `bc924c9697ebe7cff62fc6d3d2fe0f120616db2d`의 797개 제품 경로가 current main과 모두 일치하고 CORE-06 9개 핵심 파일도 동일하다. Node 629/629 및 Go normal/gameplayer/race/vet 전체가 통과했다. [source 비교](verification/core06-current-source-after-qa02-20261208/summary.json) · [전체 로그](verification/docker-linux-ci-qa02-host-tools-review-fixes-20261208/summary.json). Xcode/xcrun, LLVM-MinGW와 실제 Mac/Windows GUI/GPU·filesystem·패키지 재시작 인수는 외부 조건이다. |

## 2. AI 중심 제작 흐름

앱 내부 제공자·키·모델 설정, 연결 시험, 검증된 장면 변경안과 오래된 응답 거절·작업 단위 되돌리기는 있다. 미배포 UI 개발본은 장면·공용 함수·UI 변경을 한 번 검증·저장·되돌리도록 연결했으며 실제 제공자·작성 화면 인수가 남아 있다. 아래 AI-03·EDIT-05는 이 단일 요청의 원자성을 넘어 의미 있는 비교·여러 요청/레벨의 작업 묶음·충돌 해결·세션 간 이력으로 확장하는 범위다. [상세 완료 기준](ROADMAP.ko.md#ai-중심-제작-흐름)

| ID | 우선 | 진행 | 남은 범위 |
| --- | --- | --- | --- |
| AI-01 | P1 | 현재 루트 Linux 구현·검증 완료 · 플랫폼/제공자 인수 대기 | 설정 기본값은 현재 레벨과 프로젝트 참조 요약을 보내고, 전체 프로젝트 opt-in은 모든 레벨 scene/rules, component, prefab과 에셋 사용 위치를 ID 포함해 추가한다. 모델 정점·면과 UI PNG 바이트는 제외하고 문맥 JSON 512 KiB 초과는 거절한다. 장면·규칙 변경안은 현재 레벨과 공용 함수에만 적용한다. 프로젝트 Game UI는 별도 쓰기 대상이며 한 번의 원자적 변경·undo에 포함되고, 다른 레벨의 장면 내용은 읽기 전용이다. 현재 루트 Go normal/race·vet와 native source wiring 20개가 통과했다. AppKit/Win32 build·GUI와 실제 OpenAI/Ollama 요청은 Mac/Windows toolchain/device와 실제 provider/API 자격 증명이 필요하다. [현재 루트 근거](verification/ai01-current-root-linux-20261207/summary.json). |
| AI-02 | P1 | Linux 구현·표적 검증 완료 · native/실제 제공자 인수 대기 | OpenAI/Ollama opt-in 에이전트가 요청을 최대 4단계로 나누고 각 단계의 기존 편집안을 임시 프로젝트에 적용·검증한 뒤 한 변경안으로 반환한다. OpenAI의 잘못된 단계는 1회 재작성하고, 오류·취소 시 부분 변경을 저장하지 않는다. 브라우저 편집기는 현재 장면만 다루고 공용 함수·게임 UI 변경은 거부한다. 표적 normal/race, vet, 20개 설정 UI 연결 검사와 JS 문법 검사가 통과했다. 실제 OpenAI/Ollama 생성과 AppKit/Win32 빌드·GUI 인수는 자격 증명/제공자 및 Mac·Windows 툴체인이 필요하다. 자동 플레이 검사는 AI-04 범위다. [근거](verification/ai02-agent-linux-20261206/summary.json). |
| AI-03 | P1 | Linux 웹·native host 구현 및 표적 검증 완료 · 플랫폼/provider 인수 대기 | 웹과 macOS/Windows native에 변경안 검토·폐기·승인 후 1회 저장/undo를 연결했다. native 승인 시 base project revision과 디스크 revision을 재검사해 외부 수정·삭제를 덮어쓰지 않는다. AI·project 함수 표적 Go normal/race·vet, Node 8/8, JS syntax와 native UI source wiring이 통과했다. 현재 전체 `internal/studio` normal run에는 Mac/Windows package artifact가 필요한 세 테스트 그룹의 제한적 실패가 남는다. [통합 근거·로그](verification/ai03-staged-preview-linux-20261206/summary.json). AppKit/Win32 build·GUI 및 실제 OpenAI/Ollama 생성은 툴체인·기기·provider 연결을 준비해 인수해야 한다. |
| AI-04 | P1 | Linux headless 경로·표적 검증 완료 · provider/native UI 인수 대기 | 자연어 조건을 제한된 키·상호작용 입력으로 실제 enginechild에서 검사한다. 직접 계획 JSON을 주입해 연결 없는 반복 CI도 가능하며, 계획은 선언된 변수·액터 ID, 입력 키, 32단계/30초/32개 검사 한도와 타입을 검증한다. 결과는 소스 해시와 assertion을 포함한 JSON으로 저장한다. UI가 있는 프로젝트는 현재 거부된다. 표적 Go 검사는 실제 분리 child를 실행했다. live OpenAI/Ollama 생성은 provider 자격 증명, Mac/Windows UI·패키지/GPU 인수는 해당 OS/toolchain/device가 필요하다. [근거](verification/ai04-headless-playtest-linux-20261206/summary.json). |
| AI-05 | P1 | Linux 서버·웹 구현 및 표적 검증 완료 · provider/native 인수 대기 | v2 보고서의 실패 단계·입력·실제값과 규칙/행동 출처 진단, 소스 해시 재확인, 원본을 수정하지 않는 후보 생성·같은 계획 재검사를 구현했다. 웹 제작 화면은 실행·원인 표시·후보 미리보기/승인을 연결했다. Go 표적 normal/vet, 편집기 Node 9/9, JS 문법 및 전체 Node 544/544 검사가 통과했다. 실제 provider 생성 및 Mac/Windows GUI·패키지/GPU 인수에는 각각 자격 증명과 해당 OS 툴체인/기기가 필요하다. 현재 scene-only 브라우저 요청은 UI 프로젝트 문맥을 지원하지 않는다. [구현·검증·제한](verification/ai05-playtest-repair-linux-20261206/summary.json).
| AI-06 | P1 | Linux 일부 구현·검증 완료 · 전체 P1 진행 중 | OpenAI/Ollama의 최근 모델·주소와 공급자별 이름 프로필(각 최대 20개, 선택·갱신·삭제)을 보존한다. API 키는 OpenAI 프로필에서 공유하지만 OS vault 외부로 내보내지 않는다. OpenAI Responses 및 Ollama 사용량을 여러 호출 단위로 합산해 성공 응답·모델 출력 검증 오류와 웹 AI/자동 플레이/수정 결과, native 검토 미리보기에 표시한다. 연결 확인은 모델 조회만 해 토큰을 쓰지 않고 generation/구조화 출력 지원 여부를 미확인으로 보고한다. 400 오류는 모델 조회 요청과 생성 구조화 출력 오류를 구분하고, 401 키·403 권한 오류도 다르게 설명한다. 응답에 없는 토큰은 0으로 만들지 않고 상태를 구분하며 비용은 공급자 응답에 청구액이 없어 미보고로 표시한다. 이름 프로필 Go 5개·Node 12/12와 진단 Go 4개·vet·gofmt·diff가 통과했다. proactive capability probing, 추가 provider/주소·자격 증명 전송 대상 정책, 신뢰할 수 있는 요율 기반 비용 추정/청구 조회와 실제 provider/Mac/Windows 인수는 남는다. [연결 진단](verification/ai06-compatibility-diagnostics-linux-20261206/summary.json), [이름 프로필 검증](verification/ai06-named-profiles-linux-20261206/summary.json), [이전 프로필 설정 범위](verification/ai06-provider-profiles-linux-20261206/summary.json), [사용량 구현·검증·리뷰](verification/ai06-provider-usage-linux-20261206/summary.json). |
| AI-07 | P2 | 대기 | 이미지·텍스처·모델·음성·효과음·애니메이션 생성 서비스를 공용 에셋·출처·사용 조건·배포에 연결. |
| AI-08 | P2 | 대기 | 화면·선택 영역·지속적인 기획 의도를 요청에 연결하고 전송 선택·변경 이력을 관리. |

## 3. 프로젝트와 저장

프로젝트의 여러 레벨과 공용 에셋 저장은 있다. PROJECT-01은 **사용자가 만드는 게임의 파일 구조**이며 엔진 소스 폴더 정리와 다르다. [상세 완료 기준](ROADMAP.ko.md#프로젝트와-저장)

| ID | 우선 | 진행 | 남은 범위 |
| --- | --- | --- | --- |
| PROJECT-01 | P1 | 대기 | 레벨·에셋 분리 저장, 에셋 DB, 원본/변환물/캐시/배포물 구분, 휴대용 묶음과 기존 단일 파일 가져오기. |
| PROJECT-02 | P0 | 진행 중 | 2026-12-04 표적 회귀에서 형식 1–13·file14 release·file15 savegame identity·UI13 경계, 알 수 없는/중복 필드·손상 입력·저장 실패 시 원본/undo 보존을 확인했다. 2026-12-06에는 format 17, legacy 1–13 roundtrip, envelope 전용 14–16, 미지원 18+ 경계를 최신 Go normal/race에서 재검증했다. [최신 형식 경계 근거](verification/project02-format-boundary-linux-20261206/summary.json), [기존 migration/atomicity 근거](verification/project-format-migration-20261204/summary.json). 미지원 미래 형식은 migration을 명시적으로 추가하기 전까지 거부한다. Mac/Windows 실제 앱에서 예전/현재 프로젝트 가져오기·저장 검증은 지원 OS toolchain과 기기가 필요하다. |
| PROJECT-03 | P1 | 진행 중 | 자동 세대는 5분 간격·최대 5개·128 MiB이며 이름 있는 복구 지점은 자동 회전과 별도로 최대 10개·256 MiB다. 복구 지점 이름은 80자까지 허용하고 선택 삭제를 제공한다. 자동·수동 목록은 checksum/format 검증 후 요청 ID로 복구 결과를 대응한다. Go normal/race·`go vet`, portable C++ model 25개와 두 OS source wiring 15개를 Linux에서 확인했다. [자동 세대 근거](verification/project03-generations-linux-20261206/summary.json), [이름 있는 지점 근거](verification/project03-checkpoints-linux-20261206/summary.json). 이름 있는 저장은 portable 프로젝트 본문만 포함한다. 실제 AppKit/Win32 build·GUI 인수와 강제 종료/전원 손실·실제 디스크 부족·파일시스템 동작은 각 지원 OS에서 확인해야 한다. |
| PROJECT-04 | P1 | Linux savegame 연결·현재 main source 검증 완료; Mac/Windows toolchain·실기기 인수 대기 | Linux save/restore/recover/delete, editor/player scope 격리, migration·level fallback·post-ACK revision CAS, accepted-frame receipt, 별도 OS process fresh-host 복원을 구현했다. 최종 Docker Linux 전체 실행은 29/29 명령을 통과했으며 최신 main 제품 트리 797/797 파일과 PROJECT-04 핵심 15/15 소스가 해당 실행 manifest와 정확히 일치한다. [최신 full run](verification/docker-linux-ci-qa02-host-tools-review-fixes-20261208/summary.json) · [current-main source 비교·플랫폼 조건](verification/project04-current-source-after-qa02-20261208/summary.json) · [이전 PROJECT-04 범위/오류 수정](verification/project04-current-head-linux-20261207/summary.json). Linux에서 `xcodebuild`·`xcrun`과 MinGW x64/ARM64 toolchain이 없어 Mac Universal/Windows player·manifest v5를 만들 수 없다. 각 OS GUI/GPU·filesystem lock/ACL·패키지 종료/재실행 수용은 해당 OS 실기기가 필요하다. HTML persistent save는 별도 미지원 계약이다. |
| PROJECT-05 | P2 | 대기 | 프로젝트 생성/템플릿/최근 항목/복제/보관, Finder·탐색기 더블클릭, 실행 중 열기와 프로젝트 간 격리. |

### 세이브게임의 남은 연결

[개발 계약](SAVEGAME-CONTRACT.ko.md)의 전체 목표는 실제 앱 종료 후 이어 하기다. 영구 게임 ID와 슬롯 컨테이너 모듈은 [대상 일반188·race188·vet](../build/qa-savegame-20261202-v1/codec/run-v1/report.json)를 통과했다. 각각 ID72개·컨테이너116개이며 [독립 코드 리뷰](../build/qa-savegame-20261202-v1/review/codec-after-v1/report.json)도 마쳤다. Linux 편집기 controller가 저장 파일을 별도 test process에서 열고 새 host로 복원하는 검사도 추가했다. 이 결과는 배포 플레이어 UI, packaged Studio GUI의 실제 재실행, 전체 회귀 또는 지원 장치 인수를 뜻하지 않는다.

| 연결 범위 | 남은 작업 |
| --- | --- |
| 게임 ID·제작 문서 | 파일15·기존1~14 호환·활성화/분기/비활성화·복제/AI/이름 변경의 ID 유지와 호스트 저장을 연결해 대상 CPU 검사를 마쳤다. 세이브 설정 폼을 양쪽 앱 소스에 연결하고 공유 draft 계약 검사를 추가했다. 실제 macOS/Windows 빌드·폼 인수, 신규 프로젝트 ID, v2 템플릿을 대체할 v5 packaged player 재빌드와 실행 검증은 남아 있다. 소스의 runtime file16 identity 전달 경로는 구현했다. |
| 슬롯과 파일 저장소 | 저장소 library의 잠금·revision·원자적 index 교체·이전 정상본 복구·삭제를 구현했고, 편집기 요약·복구/삭제와 CAS checkpoint 저장·revision-bound load IPC를 연결했다. 불러오기는 현재 content/version·game ID를 확인하고 새 세션 복원 후보를 준비한다. Mac/Windows 네이티브 슬롯 메뉴·창 소스도 연결했다. Linux test process가 editor/player scope 각각의 사용자 설정 경로에서 checkpoint를 다시 열어 새 host로 복원했다. Player scope 복구·삭제와 플레이 중 변경 거절도 일반/race로 확인했다. 실제 packaged Studio/GamePlayer 종료·재실행, Mac/Windows 빌드·GUI/GPU 인수와 현재 v2 manifest를 대체할 저장 지원 v5 배포 템플릿 재빌드는 남아 있다. |
| 전체 체크포인트 | F1 행동 상태와 F2 Simulation·Physics·UI candidate CPU 준비를 구현했다. F3 capture IPC, bounded host restore input, protocol v9 child restore-start 소비와 UI·비UI 새 child의 복원 첫 프레임 검증을 마쳤다. F4 desktop controller가 새 세션 restore start를 연결했고 지원 원본의 editor fresh test-play→저장→revision-bound load→fresh host 복원 왕복을 확인했다. 실제 live renderer/UI 자원 교체와 전체 플랫폼 인수는 남아 있다. |
| 복원과 업데이트 | 행동 후보는 원본 실행 위치와 typed 참조를 보존하고 start를 재생하지 않는다. controller는 검증된 checkpoint를 새 engine 세션에 전달한다. 별도 test process와 fresh host의 저장 파일 왕복은 Linux에서 통과했다. 안정적인 level ID의 변수 rename/default/enum, 행동 참조와 UI gameState 변환 및 바뀌는 level fallback의 registry/history·checkpoint levelId 변환을 child에 연결했고, 첫 native frame 승인 뒤 CAS로 현재 slot을 갱신하며 이전 세대를 보존한다. migration JSON editor source와 host 검증, native payload용 file16/runtime1 envelope도 연결했다. 현재 embedded template manifest v2가 저장 runtime을 광고하지 않아 export gate가 닫혀 있다. Mac/Windows v5 player 재빌드·실행과 GUI·GPU에서 world/UI 자원 쌍의 교체·기존 화면 보존, packaged app 종료·재실행과 손상 안내는 인수 전이다. |
| 제작/플레이 경험 | 세이브 설정·네이티브 메뉴·슬롯 폼·행동/버튼 완료 결과, 실제 종료·다른 위치 실행·지원 장치 복원 인수 |

후속 [프로젝트/호스트 검사](../build/qa-savegame-storage-20261202-v1/identity-project/run-v2/report.json)는 일반/race295개씩과 vet를 통과했다. 이어 Linux controller의 editor/player-scope 저장·복구·삭제와 별도 Go test process의 fresh-host 재개를 확인했다. packaged Studio/GamePlayer GUI 종료·재실행 인수는 아니다. Mac/Windows native 빌드·화면/GPU, export 템플릿에 저장 지원을 연결한 실제 packaged-player 실행은 여전히 미검증이다. 현재 파일15는 ID를 유지한 편집·저장만 가능하고 플레이·게임 내보내기는 명시 거절한다. 비활성화해 ID만 남아도 같으며 UI13 제한도 유지한다. 전체 live resource 교체·실제 앱 재시작 왕복·배포 플레이어와 템플릿 인수를 마칠 때까지 이 제한을 해제하지 않는다.

현재 방문 기록만 저장하거나 활성 작업을 모두 취소하는 구현으로 완료하지 않는다. 기존 포탈에서 이미 취소된 작업은 복원으로 되살리지 않으며, 범용 인벤토리·퀘스트와 HTML 영속 저장은 별도 후속 범위다.

## 4. 네이티브 편집기와 재사용

Unreal에 익숙한 뷰포트·아웃라이너·디테일·콘텐츠 드로어의 기본 구성은 있다. [상세 완료 기준](ROADMAP.ko.md#네이티브-편집기와-재사용)

| ID | 우선 | 진행 | 남은 범위 |
| --- | --- | --- | --- |
| EDIT-01 | P1 | 대기 | 이동/회전/크기 기즈모, 다중 선택·스냅·피벗·로컬/월드 좌표, 계층 복제·복사/붙여넣기와 참조 재연결. |
| EDIT-02 | P1 | 진행 중 | 브라우저 Linux 계층 아웃라이너(PR #69), 부모 선택 UI(PR #71), 행 드래그 부모 변경(PR #73), 형제 순서 변경(PR #75), 논리 엔티티 작성·계층 표식(PR #78), 논리 엔티티 뷰포트 선택·초점(PR #82), 기본 컴포넌트 디테일(PR #85)은 구현·검증·리뷰·병합 완료. [컴포넌트 디테일 근거](verification/edit02-browser-component-details-linux-20261207/summary.json). 실제 GPU/browser 입력과 Mac/Windows native GUI/GPU 인수가 남는다. 자연어 부모 지정은 기존 별도 경로다. Collider/trigger 중심·크기 드래그 핸들은 표적 검증·병합 완료. |
| EDIT-03 | P1 | 진행 중 | 개발 중인 계층·행동 프리팹의 최종 인수와 배포. 여러 레벨 전파·외부 연결·재정의·원본 적용·복원·연결 해제를 같은 저장/플레이 결과로 마감. |
| EDIT-04 | P2 | 대기 | 도킹·패널 크기·레이아웃 저장/초기화, 다중 모니터·고해상도·Windows 모니터별 DPI 대응. |
| EDIT-05 | P1 | 대기 | 여러 레벨·에셋·행동의 복합 편집 미리보기와 원자적 적용·되돌리기, 세션을 넘는 이력. |

## 5. 에셋 파이프라인

OBJ 형상 가져오기·재가져오기·검색·레벨 간 공유·배치는 있다. [상세 완료 기준](ROADMAP.ko.md#에셋-파이프라인)

| ID | 우선 | 진행 | 남은 범위 |
| --- | --- | --- | --- |
| ASSET-01 | P1 | 대기 | glTF/GLB·확장 OBJ, 축·단위·법선·UV 보존. FBX는 의존성과 배포 조건을 별도 검토. |
| ASSET-02 | P1 | 대기 | 이미지·텍스처·재질·스켈레톤·애니메이션 클립·오디오의 형식·참조·저장·미리보기·배포. UI 개발본의 제한된 공용 PNG 자료는 UI-01에서 추적하며 범용 에셋 파이프라인 완성으로 세지 않는다. |
| ASSET-03 | P1 | 대기 | 안정적인 ID·해시·종속 관계·사용처 조회, 파일 이동/삭제·중복 정리·참조 복구. |
| ASSET-04 | P2 | 대기 | 비동기 가져오기·취소·변환 캐시·변경 감지·플랫폼별 변환과 재가져오기 설정 보존. |
| ASSET-05 | P2 | 대기 | 폴더·태그·필터·메타데이터·라이선스·원본 추적과 외부 제작 도구 왕복. |

## 6. 렌더링과 그래픽 API

macOS Metal/OpenGL·Windows Direct3D 11/OpenGL의 연결은 있다. 현재 네이티브 화면은 정점 색상 중심이다. **API 연결과 고급 렌더링은 다른 작업이다.** [상세 완료 기준](ROADMAP.ko.md#렌더링과-그래픽-api)

| ID | 우선 | 진행 | 남은 범위 |
| --- | --- | --- | --- |
| RENDER-01 | P1 | 대기 | 공통 렌더링 계약과 인덱스·법선·UV·재질을 포함한 범용 GPU 자원 관리. 수명 개발본의 장치 재생성 복구를 실제 GPU에서 검증하고 확장 자원에도 적용. API별 지원 차이와 같은 장면의 결과 대조. |
| RENDER-02 | P1 | 대기 | 텍스처 샘플링·PBR·투명도·색 공간, 기본색/법선/금속성/거칠기와 재질 속성 편집. |
| RENDER-03 | P1 | 대기 | 방향/점/스폿 조명, 실시간 그림자·환경광·반사와 품질/비용 설정. |
| RENDER-04 | P2 | 대기 | 게임 카메라·렌더 타깃·톤 매핑·안티앨리어싱·후처리·파티클. |
| RENDER-05 | P2 | 대기 | 인스턴싱·배칭·시야/가림 판정·LOD·텍스처 스트리밍과 GPU 시간/메모리/드로 호출 측정. |
| RENDER-06 | P2 | 대기 | 품질 프리셋·기능 탐지·최소 OS/GPU 표·백엔드 진단. 실제 선택된 API·화면 표시·미지원 시 대체 경로 확인. |
| RENDER-07 | P2 | 대기 | 재사용 재질·셰이더·VFX 정의와 자연어/시각 편집, 컴파일 오류 복구·캐시·백엔드별 비용 검사. |

## 7. 애니메이션과 연출

위치·회전 보간은 있지만 캐릭터 애니메이션과 컷신 제작 체계는 필요하다. [상세 완료 기준](ROADMAP.ko.md#애니메이션과-연출)

| ID | 우선 | 진행 | 남은 범위 |
| --- | --- | --- | --- |
| ANIM-01 | P1 | 대기 | 스켈레탈 메시·스키닝·애니메이션 클립 가져오기와 편집기/게임 재생. |
| ANIM-02 | P1 | 대기 | 상태 전환·블렌딩·레이어·애니메이션 이벤트·루트 모션과 이동/충돌 동기화. |
| ANIM-03 | P2 | 대기 | 리타게팅·IK·리깅 보조와 발/손 접촉 조정. |
| ANIM-04 | P2 | 대기 | 컷신 타임라인·카메라·음향·애니메이션 연출과 건너뛰기/재시작/레벨 전환. |

## 8. 물리와 캐릭터 이동

강체·상자/구·중력·마찰·반발·점프와 제한된 감지·접촉은 있다. [상세 완료 기준](ROADMAP.ko.md#물리와-캐릭터-이동)

| ID | 우선 | 진행 | 남은 범위 |
| --- | --- | --- | --- |
| PHYS-01 | P1 | 진행 중 | 일반 콜라이더 트리거/접촉·양방향 필터·controller-ground 접촉과 행동 9 광선 질의, 행동 10 `overlaps(actorA,actorB)` box/sphere 부피 검사를 Linux 개발본에 연결했다. 표적 Node 34/34·Goja·Go 및 Windows CPU/macOS source 승격 검사가 통과했다. [겹침 질의](docs/verification/phys01-shape-overlap-linux-20261206/summary.json), [ground 접촉](docs/verification/phys01-controller-ground-contact-linux-20261206/summary.json), [광선](docs/verification/phys01-ray-query-linux-20261206/summary.json), [필터](docs/verification/phys01-collision-filters-linux-20261206/summary.json), [volume](docs/verification/phys01-trigger-volume-linux-20261206/). 남음: macOS AppKit/Xcode 및 Windows native build·GUI/GPU/실기기 인수. Linux 검사를 해당 인수로 계산하지 않는다. |
| PHYS-02 | P1 | Linux 구현·현재 루트 표적 검증 완료 · native OS 인수 대기 | Y축 capsule collider/trigger, component kinematic rigid body, static mesh, mesh-to-mesh overlap, 최대 8 shape compound와 renderless collider/trigger preview를 연결했다. 검증 기준 main `92c2161805a01efea7140868946a901f98b50bc0`에서 canonical-root source manifest 793/794 항목이 일치하고, 유일한 차이는 AI UI guard다. engine preview Node 13/13·physics Node 20/20 및 canonical-root 전체 QA 29/29·Node 594/594를 통과했다. box·sphere·capsule·mesh·compound 형상과 parent affine/shear physics parity를 확인했다. 형상 드래그 authoring handles는 EDIT-02 범위다. Mac/Windows native build·GUI/GPU·device acceptance가 남는다. [current-root 검증](verification/phys02-current-root-linux-20261207/summary.json), [full suite](verification/qa02-current-root-linux-20261207/summary.json), [preview 리뷰·로그](verification/phys02-renderless-gizmos-linux-20261206/summary.json).
| PHYS-03 | P1 | 진행 중 | 행동 11 `impulse`와 행동 12 `setVelocity`는 PR #36에서, 행동 13 `setAngularVelocity`는 PR #41에서 병합했다. 행동 14 `update` 이벤트는 매 120Hz 물리 고정 틱의 적분 전에 활성 문맥별로 실행하며, `applyForce`는 활성 동적 비조작 강체 중심에 월드 XYZ 힘(N, 축별 -100~100)을 한 틱 적용한다. 지속 힘에는 once를 끈 update 규칙을 사용한다. 일반 규칙·상태 머신 전이·프리팹 런타임, AI schema, Mac/Windows validator와 버전 승격, 체크포인트 복원을 연결했다. 표적 Node 94/94, Go 5개, `go vet ./internal/studio`, Windows production CPU validator·macOS source wiring을 통과했다. [구현·검증·한계](verification/phys03-continuous-force-linux-20261207/summary.json). 플레이어는 0.30m 이하 계단을 오르고, 15° 경사면 오르막에서 점프하며, 키네마틱 이동 발판을 타고 움직이고 점프 때 발판 수직 속도를 이어받는다. 접촉이 여럿이면 비정적 이동 지지체를 정적 바닥보다 우선한다. [계단](verification/phys03-controller-stairs-linux-20261207/summary.json), [경사 점프](verification/phys03-slope-jump-linux-20261207/summary.json), [이동 발판](verification/phys03-moving-platform-linux-20261207/summary.json). 60° 정적 경사 오르막·점프와 61° 비지지 경계, 15° 정적·수직 이동 경사 지지체의 오르막·점프, yaw 회전 발판의 지상 접선 이송·점프 상속, pitch/roll 회전 발판의 점프 수직 속도 상속을 표적 검사했다([경사 한계](verification/phys03-slope-range-linux-20261207/summary.json), [움직이는 경사](verification/phys03-moving-slope-jump-linux-20261207/summary.json), [yaw 이송](verification/phys03-rotating-platform-linux-20261207/summary.json), [yaw 점프](verification/phys03-rotating-platform-jump-linux-20261207/summary.json), [pitch/roll 점프](verification/phys03-pitch-roll-jump-linux-20261207/summary.json)). 고속 충돌은 최소 크기 .05의 구체와 고정 회전 컨트롤러에 축별 100m/s를 적용해 .1m 벽 접촉을 검사했다. 30/60/120Hz 위치·속도 결과가 같고, transient contact·한 틱 힘·체크포인트 복원이 통과했다([근거](verification/phys03-high-speed-collision-linux-20261207/summary.json)). 프레임 보간은 [Linux 표시 루프 근거](verification/phys03-frame-interpolation-linux-20261207/summary.json)에서 30/60/120Hz 위치·방향·shear를 검사했다. 극단 충격량은 [Linux 검사](verification/phys03-extreme-impulse-linux-20261207/summary.json)에서 최소 질량·최소 구체·최대 입력 조합을 검증했고, 116/128 하위 틱에서 접촉을 보존하며 벽을 관통하지 않았다. 남음: 다른 경사·collider·이동 지지체 회전 조합, 캐릭터 안정성의 나머지 범위, Mac/Windows native build·GUI/GPU·실기기 인수. |
| PHYS-04 | P2 | 대기 | 관절·제약·래그돌, 경첩·진자와 관절 한계/수면/접촉 디버그 표시. |

## 9. NPC와 길 찾기

[상세 완료 기준](ROADMAP.ko.md#npc와-길-찾기)

| ID | 우선 | 진행 | 남은 범위 |
| --- | --- | --- | --- |
| NPC-01 | P1 | 대기 | NavMesh 또는 동등한 경로 탐색·장애물 회피·도착/경로 없음 처리. |
| NPC-02 | P1 | 대기 | 재사용 순찰·감지·추적·공격·복귀와 현재 상태/전환 이유 표시. |
| NPC-03 | P2 | 대기 | 군중·문/장애물 변경에 따른 경로 갱신·행동 재사용·규모별 성능 검사. |

## 10. 게임 시스템과 장르

기존 모드와 사용자 행동은 있지만 범용 게임 시스템의 제작 구성이 필요하다. [상세 완료 기준](ROADMAP.ko.md#게임-시스템과-장르)

| ID | 우선 | 진행 | 남은 범위 |
| --- | --- | --- | --- |
| GAME-01 | P1 | 대기 | 시작/진행/승패·리스폰·체크포인트를 범용 규칙으로 통합. 플레이어/관문이 필수가 아닌 게임 조건. |
| GAME-02 | P1 | 대기 | 체력·피해·회복·상호작용·아이템·인벤토리의 재사용 구성과 UI·저장 연결. |
| GAME-03 | P1 | 대기 | 대화·퀘스트·분기·보상·데이터 편집, 여러 레벨과 이어 하기에 걸친 상태 유지. |
| GAME-04 | P2 | 대기 | 퍼즐·탐험·액션 등의 조합 가능한 장르 템플릿과 코드 없이 바꾸는 밸런스 데이터. |

## 11. 게임 UI와 접근성

제작자가 만드는 게임 UI의 작성·미리보기·실행 연결 기반은 개발본에 있다. 실제 게임 지원과 제작·배포 인수의 마감이 남아 있다. [상세 완료 기준](ROADMAP.ko.md#게임-ui와-접근성)

| ID | 우선 | 진행 | 남은 범위 |
| --- | --- | --- | --- |
| UI-01 | P1 | 진행 중 | 소스에 연결한 화면 목록·계층·디테일·PNG·저장·초안 보존을 실제 네이티브 조작으로 인수. GPU 캔버스와 게임 중 표시의 소스 연결 이후 직접 조작·지역 이력·실제 표시·자원 회수·장치 복구를 검증하고, 연결한 AI 편집을 실제 제공자·제작 UI에서 인수한 뒤 배포를 마감. 타이틀/설정/HUD/대화창의 완성 제작 경로는 아직 미완성. |
| UI-02 | P1 | 진행 중 | 소스에 연결한 버튼 작성 폼·AI 변경·저장/검증과 바인딩·행동 컴파일·실행 통신·합성/입력을 통합 및 실제 기기에서 인수. 클릭 순서·포커스·입력 전달, 타이틀/일시 정지, UI/게임 입력 충돌 방지와 표시 완료에 맞춘 Windows 상태 문구 갱신을 실제 창에서 검증. |
| UI-03 | P1 | 대기 | 폰트·문자 조합·줄바꿈·언어별 리소스·현지화와 한국어/다국어 실제 입력·표시. |
| UI-04 | P2 | 대기 | 글자 크기·색 구분·자막·화면 읽기·키보드/패드 탐색, 편집기와 게임별 접근성 검증. |

현재 착수한 기반과 실제 제작 기능 사이에 남은 연결은 다음과 같다. 이 표는 위 ID의 세부 범위이며 별도 작업 수로 중복 집계하지 않는다.

| 남은 연결 | 완료를 확인할 방법 | 연결 작업 |
| --- | --- | --- |
| 제작 명령과 초안의 실제 조작 인수 | 화면별 변경·PNG 파일 명령·저장 영수증·미적용 초안 보존과 초안 미리보기의 소스/CPU 검사를 실제 창의 입력·프로젝트 전환·충돌·연결 실패·닫기/재열기로 확인 | UI-01·02, PROJECT-02 |
| 직접 조작의 실제 인수와 AI | 소스에 연결한 선택·이동·크기·자동 배치 순서·지역 이력을 실제 창에서 검사. 포커스·캡처·IME·저장 응답·GPU 오류 후 취소를 확인하고, 같은 저장 경로에 연결한 버튼 규칙/자연어 변경을 실제 조작으로 인수 | UI-01·02, AI-01·03 |
| 이미지의 시각적 확인과 운영체제 인수 | PNG 파일 경로 가져오기·교체·이름 변경·사용 중 삭제 거절은 소스/호스트 CPU에 연결. 실제 파일 선택창·이미지 표시·OS별 파일 오류·GPU 수명과 내보낸 게임을 검증 | UI-01, ASSET-02·03 |
| 텍스트·이미지 실제 표시 | 소스/CPU 검사를 마친 공통 배치·PNG 변환을 실제 Metal·OpenGL·D3D11에서 대조. 한국어·다국어·줄바꿈·고해상도·클리핑·투명도, 빠른 초안 교체·닫기/재열기·첫 프레임·GPU 메모리/장치 오류 복구 검증 | UI-01·03, RENDER-01 |
| 기본 게임 표시와 제작 UI의 관계 | 정한 정책과 소스 연결을 실제 화면에서 인수: 제작 UI가 있으면 고정 점수 HUD/조작 안내를 숨기고 native 오류·연결 안내는 유지. UI 없는 기존 게임의 표시 보존도 확인. Windows 하단 상태 문구도 표시 완료 콜백에 연결했으며 실제 창·GPU에서 동기화 인수 필요 | UI-01·02, DOC-02, BUILD-05 |
| 버튼과 게임 규칙 연결 | 소스에 연결한 UI2 저장/참조 검증·실행 컴파일·파이프6과 버튼 행동 폼·AI를 실제 제작/게임에서 인수하고 변수·함수·신호·레벨 이동을 조작. 고정된 시작/종료 버튼 외 제작자가 정한 행동도 실행하고 잘못된 참조는 저장 전에 거절 | UI-02, CORE-03, AI-03 |
| 코드 없는 버튼 동작 작성 | 소스에 연결한 Mac·Windows 디테일과 구조화된 행동 폼을 실제 창에서 인수. 무동작, 새 게임/일시 정지/재개/재시작/타이틀 복귀, 기존 행동 조합을 선택. 기존 UI1/무동작 기본값을 보존하고 동작 추가 시 UI2로 명시 승격. 적용 레벨을 바꾸면 변수·액터·함수·신호 참조를 모든 적용 레벨에서 다시 검사하며 미리보기·저장·되돌리기·오류/충돌 후 초안을 보존 | UI-02, PROJECT-02, CORE-03 |
| 자연어 UI 변경과 기존 게임 규칙의 일괄 적용 | OpenAI·Ollama의 화면·요소·이미지 참조·버튼 동작 변경을 소스에 추가했다. 같은 요청의 변수·함수와 한 후보로 검증/적용하는 경로를 실제 제공자와 제작 UI에서 인수. 적용 전 오류·오래된 응답은 일부만 저장하지 않고, 전체 변경을 한 번에 되돌리며 기존 이미지·공유 참조를 보존 | UI-01·02, AI-01·03, EDIT-05 |
| 클릭 누락·중복과 게임 입력 충돌 방지 | 빠른 연속 클릭·응답 지연·프레임 병합·재전송에서도 순서와 적용 확인을 유지. 큐 한도·중복·오래된 화면 입력을 처리하고 포커스·캡처·키 해제로 이동/점프에 입력이 새지 않도록 검사 | UI-02, INPUT-01, RUN-01 |
| 타이틀·플레이·일시 정지 | 타이틀에서 시작 규칙·게임 시간·물리가 먼저 실행되지 않고, 정지 중 UI만 조작 가능. 새 게임/재시작은 한 번 초기화, 재개는 기존 상태 유지, 타이틀 복귀는 별도 정책으로 처리. 창 비활성 중 일시 중단과 게임의 정지 메뉴를 구분하며 이어 하기는 세이브게임과 함께 제공 | UI-02, GAME-01, PROJECT-04 |
| 세계와 UI를 함께 표시 | 같은 레벨 방문·프레임의 세계와 UI를 한 화면에 합성. 동적 텍스트 준비·크기/배율 변경·GPU 실패 때 한쪽만 먼저 바뀌지 않도록 연결한 준비·게시·복구 경로를 실제 GPU에서 검증 | UI-01·02, RENDER-01, RUN-04 |
| 여러 화면과 동적 표시 자원 | 소스에 정의한 HUD·모달의 겹침/입력 순서와 화면 간 동일 노드 ID 구분을 실제 표시·조작으로 인수. 값 변경에 따른 글자·이미지 갱신/캐시와 편집기·게임 UI의 준비 중/사용 중/회수 중 자원 합산 예산, 반복 열기·닫기·재시작을 검사 | UI-01·02, RENDER-01, RUN-02 |
| UI 실행 통신과 호환성 | 추가한 파이프6과 game.ui.runtime.v1 협상·입력/처리 확인·자원 연결을 최종 회귀 및 지원 기기에서 인수. 구버전 조합 거절과 기존 공개 프로젝트의 동작 보존을 검증 | UI-02, RUN-01, PROJECT-02 |
| 편집기와 배포 게임 일치 | 소스에 연결한 UI 전용 함수·프리팹·에셋 수집과 배포 사본을 실제 패키징·실행 경로에 연결하고 레벨 이동까지 검증. 같은 화면·버튼·레벨 이동·재시작을 Mac Universal·Windows x64/ARM64 편집기/내보낸 게임에서 인수 | UI-01·02, BUILD-01·05, QA-01 |

**2026년 12월 1일 실행 기반 후속:** UI2에는 버튼 행동 필드와 저장 검증을 추가했고, 공통 시뮬레이션의 명시적 시작 지연과 별도 UI dispatch를 구현했다. 공통 방문 모듈의 순차 입력·처리 응답, 여러 화면 합성 계획, 네이티브 공용 GPU 예산/borrowed pass도 추가했다. 후속으로 UI 전용 컴파일·종속성/배포 사본 수집과 기존 세계 규칙을 보존하는 별도 UI7 문맥도 구현하고 실제 Go 산출의 Goja/Cannon 실행·방문 복원을 검사했다. 후속 파이프6에서는 실제 host/child FIFO·ACK, native 뷰포트의 세계/UI 합성·표시 token·입력과 공용 준비 scheduler를 소스에 연결하고 CPU 검사·대상별 전체 helper 빌드·코드 리뷰를 마쳤다. 실제 GPU 표시·클릭·장치 오류, 후속 작성 폼/AI의 실제 제작 경험과 완성 앱/게임 배포 인수는 남아 있다. 위 작업은 기존 103개 ID의 세부 범위이며 새 완료 기능이나 별도 작업 수로 집계하지 않는다. 근거는 개발본의 [UI 데이터](../internal/studio/game_ui.go), [플레이·내보내기 제한](../internal/studio/game_ui_desktop.go), [시뮬레이션 생성](../web/runtime/simulation.js), [공통 그리기 준비](../native/desktop/shared/game_ui_paint.cpp)다.

프로젝트 13 제한을 해제하는 완료 조건에는 위 실행 경로·저장 호환·배포 자원 수집·지원 플랫폼의 실제 게임 검증이 포함된다. 미리보기의 컴파일 성공이나 제한 검사 제거만으로 플레이·내보내기 지원을 완료 처리하지 않는다.

선택적 HTML 내보내기는 네이티브 게임과 별도 지원 경로다. 기존 객체 수명 형식의 HTML 제한과 브라우저 실행 조건도 따로 검증해야 하며, 네이티브 UI 실행 연결만으로 HTML 제한까지 해제하지 않는다.

캔버스는 현재 편집기가 실제로 쓰는 그래픽 API를 따른다. PNG 색 프로파일 보정 미적용, 패딩 포함 이미지·텍스트 GPU 자원 합계 32 MiB, 준비 작업 메모리 128 MiB, 최종 글자 크기 4096픽셀 한도가 있다. Windows OpenGL은 추가로 2048픽셀 텍스처·clamp-to-edge·sync/fence가 필요하다. 한도/기능 부족은 초안을 보존한 오류로 안내하는 소스를 구현했으며 실제 장치 인수가 남아 있다. 이 제약을 없애거나 확장하는 요구는 UI-01·03/RENDER-01·06에서 추적한다. [계약](GAME-UI-CONTRACT.ko.md#네이티브-gpu-미리보기--구현-계약)과 [개발 설명서](../web/manual.html#game-ui)에 자세히 적었다.

현재 PNG 데이터 계약은 이미지당/전체 압축 원본 4 MiB, 전체 디코딩 RGBA 32 MiB다. UI 전체 교체 IPC의 요청 한도 3 MiB는 유지하며, 실제 작성 명령은 파일 경로 기반 PNG 가져오기와 화면 단위 변경으로 연결했다. 원본 파일·심볼릭 링크·특수 파일·크기·참조 보호의 CPU 검사와 실제 파일 선택창/GPU 인수는 구분한다.

## 12. 오디오

[상세 완료 기준](ROADMAP.ko.md#오디오)

| ID | 우선 | 진행 | 남은 범위 |
| --- | --- | --- | --- |
| AUDIO-01 | P1 | 대기 | 음원 가져오기·재생/정지/반복·스트리밍, 일시 정지·창 전환·출력 장치 변경 처리. |
| AUDIO-02 | P1 | 대기 | 공간 음원·거리 감쇠·믹서 버스·음악/효과음 볼륨과 게임 설정 저장. |
| AUDIO-03 | P2 | 대기 | 이벤트/애니메이션과 음향 동기화·크로스페이드·음성/자막·재시작 중복 재생 방지. |

## 13. 입력과 카메라

기본 키보드 이동·점프·상호작용과 편집/플레이 카메라는 있다. [상세 완료 기준](ROADMAP.ko.md#입력과-카메라)

| ID | 우선 | 진행 | 남은 범위 |
| --- | --- | --- | --- |
| INPUT-01 | P1 | 대기 | 입력 액션·컨텍스트·키 재지정·감도·설정 저장, UI와 플레이 입력 분리. |
| INPUT-02 | P1 | 대기 | 게임패드·장치 연결/해제·진동·장치에 맞는 조작 안내. |
| INPUT-03 | P1 | 대기 | 1인칭·3인칭·탑다운·고정 게임 카메라 제작, 벽 충돌·전환·레벨 이동/리스폰 복원. |
| INPUT-04 | P3 | 대기 | 로컬 다중 플레이어의 장치 분리·분할 화면·화면별 UI, 추가 플랫폼과 연계한 터치 입력. |

## 14. 레벨과 월드

한 프로젝트의 여러 레벨·공용 에셋·포탈 이동은 이미 있다. 동시에 여러 구역을 읽는 월드 스트리밍은 별도다. [상세 완료 기준](ROADMAP.ko.md#레벨과-월드)

| ID | 우선 | 진행 | 남은 범위 |
| --- | --- | --- | --- |
| WORLD-01 | P1 | 현재 main full-run 소스에서 Linux visit/save 검사 완료 · Mac/Windows 인수 대기 | 최신 Docker full run source `bc924c9697ebe7cff62fc6d3d2fe0f120616db2d`의 797개 제품 경로가 current main과 모두 일치하며, WORLD-01 7개 핵심 파일도 바이트 단위로 일치한다. Visit history·generation·A→B→A·physics reset·task/tween exit cancellation 및 active save restore를 full suite에서 통과했다. [현재 main 비교·플랫폼 조건](verification/world01-current-source-after-qa02-20261208/summary.json), [최신 full run](verification/docker-linux-ci-qa02-host-tools-review-fixes-20261208/summary.json). Mac/Windows player/manifest build에는 Xcode/xcrun·LLVM-MinGW가 필요하고, GUI/GPU·filesystem·package restart 검증은 실제 지원 OS에서 수행한다. PR #56 closeout은 기존 merge 기록에 있다. HTML persistent save는 별도 미지원 계약이다. |
| WORLD-02 | P2 | 대기 | 비동기 전환·미리 읽기·로딩 UI·취소·실패 복구. |
| WORLD-03 | P2 | 대기 | 지형·높이맵·브러시·식생·스플라인·절차적 배치 편집과 표시/충돌/저장 일치. |
| WORLD-04 | P2 | 대기 | 공간 인덱스·부분 로드·원거리 표현, 액터/좌표/모델 한도 확대와 기준 장치의 예산 측정. 대규모 좌표 정밀도·원점 이동은 후속 검토. |

## 15. 런타임과 프로세스

UI·호스트·플레이·무거운 작업은 분리되어 있고 로컬 표준 입출력 파이프로 통신한다. HTTP 서버로 바꾸는 작업이 필요한 것은 아니다. [상세 완료 기준](ROADMAP.ko.md#런타임과-프로세스)

| ID | 우선 | 진행 | 남은 범위 |
| --- | --- | --- | --- |
| RUN-01 | P0 | 구현 후 검증 중 | 배포된 IPC 보호의 미확인 실기기 검증과 새 기능의 버전/기능 협상 회귀. 입력 보존·막힌 쓰기·무응답·취소·종료 확인. |
| RUN-02 | P1 | 대기 | 가져오기·메시·AI·내보내기를 아우르는 작업 큐·우선순위·진행률·메모리 예산·자원 수명. |
| RUN-03 | P0 | 진행 중 | Go/HTML의 빠른 전환·세션 재설정·유효 시간 검사를 맞추고 실제 포탈 왕복과 HTML의 16회 rapid·10초 32회 제한을 최신 표적 검사에서 확인했다. 잘못된 HTML playTime도 이제 방문 변경 전에 거부한다. 2,048 예산은 Node 행동/함수/대기/속성·checkpoint 106개와 생성/삭제/물리 lifecycle 52개, Goja 경계 2개, 실제 호스트 파이프에서 표적 확인했다. [전환 예산](verification/run03-transition-20261204/summary.json), [잘못된 시간 경계](verification/run03-transition-invalid-time-20261204/summary.json), [행동·수명 예산](verification/run03-action-budget-20261204/summary.json). 전체 플랫폼 인수, 향후 확장 표현식/스크립트 도입 전 권한·할당·파일/네트워크 제한은 남아 있다. |
| RUN-04 | P2 | 대기 | 렌더/시뮬레이션 동기화·보간·지연/드롭 측정, 필요성이 확인된 전달 최적화. 바이너리·공유 메모리는 수단 후보. |
| RUN-05 | P2 | 대기 | 실행 중 행동/에셋 갱신과 상태 변환, 재시작 필요 변경의 안내·갱신 실패 복구. |

## 16. 디버깅과 성능 도구

개발용 검사와 실행 변수 읽기는 있다. 제작자용 조사 도구는 더 필요하다. [상세 완료 기준](ROADMAP.ko.md#디버깅과-성능-도구)

| ID | 우선 | 진행 | 남은 범위 |
| --- | --- | --- | --- |
| DEBUG-01 | P1 | 진행 중 | 컴포넌트·이벤트·조건 결과, 함수 호출 스택·인자·지역값을 플레이 중 조사. |
| DEBUG-02 | P1 | 대기 | 행동 중단점·한 단계 실행·분기/호출/반환 추적과 상태 조사 후 재개. |
| DEBUG-03 | P2 | 대기 | CPU·GPU·메모리·물리·IPC 프로파일러, 프레임 분석과 측정 자료 내보내기. |
| DEBUG-04 | P2 | 대기 | 입력 기록/재생·난수 시드·실패 장면 수집과 허용 오차를 둔 재현. |
| DEBUG-05 | P2 | 대기 | 플레이 중 속성 조정과 선택한 값만 제작 데이터에 반영·되돌리기. |

## 17. 빌드와 배포

Mac Universal 앱·Windows x64/ARM64 EXE 내보내기는 공식 1.13에 있다. HTML은 선택 경로다. [상세 완료 기준](ROADMAP.ko.md#빌드와-배포)

| ID | 우선 | 진행 | 남은 범위 |
| --- | --- | --- | --- |
| BUILD-01 | P1 | 대기 | 에셋 변환·압축·필요 종속 리소스만 포함·대용량 패키지·빌드 보고서. |
| BUILD-02 | P1 | 진행 중 | 이름·아이콘·출시 버전·빌드는 저장/폼/새 템플릿·내보내기를 연결하고 CPU 검사를 마쳤다. 실제 설정 조작·게임 창·OS 표시 인수와 창/품질/입력/저장 위치 설정, 선택적 설치/제거·편집기 파일 연결·사용자 데이터 보존이 남아 있다. 개발 QA의 엔진 버전 정보와 게임 출시 버전은 구분한다. |
| BUILD-03 | P0 | 대기 | 실제 게시자 자격으로 Apple 공증·외부 배포 서명·Windows 게시자 서명, 깨끗한 기기 설치/실행 확인. |
| BUILD-04 | P2 | 대기 | 게임/편집기 업데이트·패치·이전 버전 복구·스토어 연동과 세이브 보존. |
| BUILD-05 | P1 | 진행 중 | 최신 개발 소스를 프로젝트 루트로 통합했다. 이제 검증한 빌드를 예제·공식 배포와 동기화해 마감한다. Go import, vendored JS/C++·글꼴 라이선스, Python/Node 도구와 남은 미고정 도구 버전을 [인벤토리](DEPENDENCIES.ko.md)에 기록했다. Playwright 1.65.2는 선택 브라우저 검사 의존성으로 고정했고 기본 Node 회귀 496개가 통과했다. Docker 직접 APK와 GitHub Linux Node 버전은 고정했으며 Alpine 전이 APK 의존성·LLVM-MinGW·SDK, 구현한 명령행 일괄 내보내기의 실제 Windows 셸·지원 기기 인수는 남아 있다. 2026-12-06 current-source Linux 검사에서는 표적 CLI 10개가 normal/race 및 vet를 통과했다. 전체 대상 패키지 검사는 내장 Mac ZIP에 현재 필수 `Contents/Resources/engine.json`이 없어 실패했다. [명령·해시·외부 선행조건](verification/build05-linux-cli-20261206/summary.json). 최신 Mac 템플릿 재생성은 Xcode/xcrun이, Windows GUI 앱의 실제 PowerShell·기기 인수는 Windows 환경이 필요하다. |

### 출시 설정의 남은 연결

출시 이름·버전·빌드·아이콘은 **새 패키지의 정적 검사와 실제 내보내기 CPU 인수를 마친 미배포 기능**이다. 부분 검사에 이어 같은 소스의 전체 CPU 회귀까지 마쳤으며, 실제 GUI/GPU·지원 기기 검증과 공식 배포 완료와는 구분한다.

| 확인한 부분 | 현재 근거 | 아직 확인하지 못한 부분 |
| --- | --- | --- |
| 공통 설정·PNG 검증·ICO/ICNS 생성 | [일반22·race22·vet](../build/qa-game-release-settings-20261201-v1/metadata/run-v1/report.json), [새 게임 산출물의 아이콘 바이트 대조](../build/qa-game-release-settings-20261201-v1/actual-package-v1/release-acceptance/report.json) | 실제 운영체제의 아이콘 표시·캐시 갱신 |
| 프로젝트 저장·재열기·Undo·호스트 명령 | [대상 일반181·race181·vet](../build/qa-game-release-settings-20261201-v1/host/run-v1/report.json), 실제 desktop 파이프의 저장/오류/충돌 검사 | 실제 폼 조작과 기존 AI 변경 뒤 출시 설정 보존의 실제 제공자 인수 |
| 양쪽 네이티브 설정 폼·실행 아이콘 연결 | [공통 모델89·Foundation17·ImageIO56·변경10개 컴파일 단위](../build/qa-game-release-settings-20261201-v1/native/icon-run-v4/report.json), [전체 화면 구동부 링크·앱 패키징](../build/qa-game-release-settings-20261201-v1/package-v1/provenance.json). 구형 이름 덮어쓰기와 기존/생성256·1024/16비트 아이콘4종 확인 | 실제 파일 선택창·버튼 Enter·닫기/저장·DPI/접근성, Finder/Dock·Windows 창/작업표시줄의 실제 표시 |
| Windows 게임 표시 정보·아이콘·체크섬 | [일반173·race173·gameplayer168·vet](../build/qa-game-release-settings-20261201-v1/windows/author-review-v1/report.json), [새 계약4 템플릿에서 내보낸 두 아키텍처 PE 대조](../build/qa-game-release-settings-20261201-v1/actual-package-v1/release-acceptance/report.json) | Windows 로더·탐색기·게임 창 확인 |
| 출시 설정을 적용한 내보내기 | [대상 일반105·race105·vet](../build/qa-game-release-settings-20261201-v1/export/run-v1/report.json) 후 [새 패키지의4사례×3대상 산출물·Mac4개 파이프 인수](../build/qa-game-release-settings-20261201-v1/actual-package-v1/release-acceptance/report.json). payload·버전·아이콘·체크섬·Mac 봉인·원본 보존 대조 | 실제 네이티브 메뉴/저장창 조작과 게임 창 인수 |
| 플레이어의 저장용 파일14 거절 | [수정 전 재현](../build/qa-game-release-settings-20261201-v1/player-admission/red-v1/report.json) 후 [대상 일반19·race19·vet](../build/qa-game-release-settings-20261201-v1/player-admission/run-v1/report.json), [새 Mac 실행 파일의 조기 거절](../build/qa-game-release-settings-20261201-v1/actual-package-v1/release-acceptance/report.json) | Windows 실행 환경에서 같은 조기 거절·복구 인수 |
| 선택적 HTML의 출시 제목·페이지 아이콘 | [수정 전 재현](../build/qa-game-release-settings-20261201-v1/html/red-v1/report.json) 후 [대상 일반9·race9·vet](../build/qa-game-release-settings-20261201-v1/html/run-v1/report.json) | 최신 전체 소스 CPU 회귀는 마쳤으며 실제 브라우저 표시가 남는다. 객체 수명·UI13의 기존 HTML 제한은 유지 |

| 남은 작업 | 구체적인 완료 기준 | 연결 작업 |
| --- | --- | --- |
| 템플릿 계약과 실제 패키지 동기화 | 새 계약4·출시 표시 기능1·Mac 엔진 식별 자료를 포함한 전체 빌드·정적 검사와 실제 CLI 내보내기를 마쳤다. 전체 Go 회귀와 독립 근거 대조를 마쳤으며, 지원 기기 인수 후 검증한 소스/포함 자료를 공식 배포에 반영한다. | BUILD-02·05, PROJECT-02 |
| 이름·버전·아이콘을 최종 게임에 연결 | 새 패키지의 CLI로 기본값/사용자 설정/이름 상속을 세 대상에 내보내고 원본·payload·버전·아이콘·체크섬·Mac 봉인을 확인했다. 남은 네이티브 메뉴·저장창의 실제 조작과 오류/취소, Windows 및 Intel Mac 실행·아이콘 표시를 지원 기기에서 확인한다. CPU 파이프 실행으로 실제 게임 창 인수를 대신하지 않는다. | BUILD-02·05, QA-02·03 |
| 선택적 HTML의 최종 회귀·실행 | 파일14를 실행 자료에서 제거하고 출시 제목·PNG 페이지 아이콘을 별도로 적용하는 수정은 대상 일반9·race9·vet를 통과했다. 최신 전체 소스 CPU 회귀를 통과했으며 실제 브라우저 실행/표시를 확인하고 기존 객체 수명·UI13 HTML 제한을 유지한다. 네이티브 배포가 기본이라는 제품 방향도 유지한다. | BUILD-02·05, PROJECT-02, QA-02 |
| 기존 프로젝트 이름과 폼의 안내 | 출시 이름을 비우면 프로젝트 이름을 사용한다. 앞뒤 공백·제어 문자가 있는 구형 이름도 폼을 막지 않고 명시적 출시 이름으로 고칠 수 있음을 모델 CPU로 확인했고 양쪽 진입 안내에 반영했다. 최종 앱의 실제 입력·저장/내보내기를 함께 인수한다. 구형 편집기의 파일14 거절, 기본값 복원·Undo 뒤 내부 UI13 제한도 확인한다. | BUILD-02, PROJECT-02, DOC-02 |
| 완성 앱·실제 게임 창 인수 | 전체 화면 구동부·템플릿·편집기 빌드와 정적 자료 대조는 마쳤다. 실제 게임 창·Dock·탐색기의 이름/아이콘, 폼·오류 복구·고해상도를 지원 기기에서 확인한다. 전체 링크나 CPU 파이프 성공으로 대신하지 않는다. | BUILD-02·05, QA-01·03 |
| 배포 설정의 나머지 기능 | 창 모드·해상도·품질·입력·저장 위치, 설치/제거·파일 연결과 사용자 데이터 보존을 제작자용 설정 및 도움말로 제공한다. 이름/아이콘 부분이 끝나도 BUILD-02 전체를 완료 처리하지 않는다. | BUILD-02, INPUT-01, RENDER-06, PROJECT-04·05 |

[최종 CPU 회귀](../build/qa-game-release-settings-20261201-v1/regression-combined-v1/report.json)는 전체 gameplayer1715개·같은 소스의 분할 race1725개·vet를 통과했다. gameplayer의 제외7개는 플레이어 빌드의 편집기 템플릿5개와 실제 자격 증명/Ollama2개이며, race는 실제 자격 증명/Ollama2개만 제외했다. 최초 전체 race는767개가 통과한 뒤 studio 테스트 실행 파일의 UUID를 쓰다가 디스크 부족으로 링크에 실패했다. 그 실패와 원로그를 보존하고 재생성 가능한 캐시를 정리한 뒤, 같은 입력·옵션으로 미실행 studio958개와 전체 vet를 확인했다. 두 실행의 패키지 집합·중복 없는 검사 수·원로그·입력 핀을 대조한 분할 완료이며 최초 실행을 성공으로 바꾸지 않는다. Node376개는 실행 코드·검사·자료68개와 기존 원로그가 같아 재사용했다. 앞선1.17 QA의 UI 첫 mesh 대기 실패 원인은 여전히 미확정이다.

초안 보존·Unicode 검증·Mac 컴파일 오류의 [앞선 수정 기록](../build/qa-game-release-settings-20261201-v1/native/author-checkpoint-v2/report.json)을 유지한다. 후속 ImageIO 검사에서 손상된 ICNS 내부 이미지를 빈 이미지로 받아들인 [실패](../build/qa-game-release-settings-20261201-v1/native/icon-run-v2/report.json)는 PNG/JPEG2000 내부 자료를 별도로 검사해 같은 입력의 거절을 확인했다. [최신 작성자 기록](../build/qa-game-release-settings-20261201-v1/native/author-checkpoint-v3/report.json)은 이 수정과 아이콘 해석 예산, Windows 버튼 Enter 경로를 구분한다. 버튼 동작은 소스 검토·컴파일 결과이며 실제 GUI 재현은 아니다. 앞선 CLI 단계의 전체 race 중 UI 파이프 1개 실패는 재실행에서 통과했지만 최초 원인이 미확정이므로 QA-03의 조사·재현 과제로 유지한다.

## 18. 실기기 검증과 품질

기존 자동 검사와 일부 Mac/Wine 실행 결과는 있으나 아래 환경·절차 전체를 대신하지 않는다. [상세 완료 기준](ROADMAP.ko.md#실기기-검증과-품질)

| ID | 우선 | 진행 | 남은 범위 |
| --- | --- | --- | --- |
| QA-01 | P0 | 대기 | 실제 Windows x64/ARM64·Intel Mac·D3D11, 최소 OS/GPU와 편집·IME·물리·레벨·설정·게임 배포 검증. |
| QA-02 | P1 | quota-free Docker Linux 회귀 통과; PR #120 병합 완료; Mac·Windows acceptance 및 PR 이벤트/status 전달 대기 | PR #120 수정본 `bc924c9697ebe7cff62fc6d3d2fe0f120616db2d`에서 rootless VFS scratch Docker smoke와 29/29 Linux 명령이 통과했다(1,972.420초; Go normal/gameplayer/race/vet 148.071/140.292/1,481.403/3.954초; Node 629/629). 제품 트리 797개 파일(SHA-256 `e1e9db1a2fc1739aa49ef8ffb6702cc77fb6f5b1a3dbb58d1ac1d9b7c923f3b7`), image 0 byte. 두 리뷰 지적(`/opt` 전체 마운트, 호스트 도구 실제 경로 미검증)을 고쳤고, 첫 runtime smoke가 찾은 Git PATH 선택도 바로잡았다. Mac/Windows artifact가 필요한 네 검사는 명시 제외. [전체 증거](verification/docker-linux-ci-qa02-host-tools-review-fixes-20261208/summary.json) · [초기 smoke 실패](verification/docker-linux-ci-qa02-host-tools-review-attempt1-20261208/summary.json). Actions quota·로컬 Mac 파일/SDK는 사용하지 않았고 로컬 결과를 GitHub status check로 게시하지 않았다. PR #120은 최종 head `19eecd36bf87110b1c418c02cc2fa1f7b80189a7`에서 독립 재리뷰 무발견 확인 후 2026-12-08 03:30:06Z에 squash merge commit `f8365a5cdda0662759fc3ef7e61e730e80cee9f8`로 병합됐다. 최신 검증 근거와 수정 설명은 PR 본문을 고치지 않고 별도 대화 댓글 [#7504694625](https://github.com/zxcv859500/vibereal/pull/120#issuecomment-7504694625), 무발견 재리뷰는 [#7504791639](https://github.com/zxcv859500/vibereal/pull/120#issuecomment-7504791639)에 기록했다. [병합·리뷰 마감](verification/qa02-docker-pr120-merge-closeout-20261208/summary.json). QA-02 Docker 실행 경로는 마감됐다. PR 이벤트/status 전달과 Mac/Windows 앱·GUI/GPU·기기 인수는 외부 서비스/플랫폼 조건으로 남는다. |
| QA-03 | P1 | 진행 중 | 저장소/호스트/IPC 실패 주입 17개, format 17 near-limit 왕복, 손상 OBJ 거부, desktop OBJ child 종료·context 취소 후 fresh-worker retry, 손상 autosave 복원, parser 예외 회복과 자동 저장 generation 5분·3,000회 지속성 soak를 Linux normal/race로 검사했다. [실패 주입](verification/qa03-linux-fault-injection-20261205/summary.json), [대형 프로젝트](verification/qa03-large-project-linux-20261206/summary.json), [Goja OBJ worker](verification/qa03-corrupt-obj-linux-20261206/summary.json), [desktop-child 손상 OBJ](verification/qa03-corrupt-obj-desktop-linux-20261206/summary.json), [child 종료·취소](verification/qa03-obj-child-crash-linux-20261207/summary.json), [손상 autosave 복원](verification/qa03-corrupt-autosave-recovery-linux-20261207/summary.json), [parser 예외](verification/qa03-obj-parser-fault-linux-20261207/summary.json), [지속성 soak](verification/qa03-project-generation-soak-linux-20261207/summary.json). 남음: 물리 디스크·전원 손실, GPU/device-loss, native GUI·앱 재시작과 Mac/Windows 파일시스템·실기기 검증. |
| QA-04 | P1 | 대기 | 기준 프로젝트·장치·성능 예산과 사용자 제작 성공률·수동 수정 횟수·완성 시간 측정. 비교 우위를 실제 결과로 확인. |

## 19. 팀 협업과 버전 관리

[상세 완료 기준](ROADMAP.ko.md#팀-협업과-버전-관리)

| ID | 우선 | 진행 | 남은 범위 |
| --- | --- | --- | --- |
| TEAM-01 | P2 | 대기 | 레벨/에셋 변경 비교·Git 등 버전 관리 연결·의미 있는 객체 충돌 병합. |
| TEAM-02 | P2 | 대기 | 공유 에셋 잠금·소유·변경 알림·제작자별 작업 기록과 덮어쓰기 방지. |
| TEAM-03 | P3 | 대기 | 실시간 공동 편집·권한·접속 복구와 변경 순서/ID/상태 일치. |

## 20. 멀티플레이와 온라인 기능

현재 게임은 싱글플레이다. 편집기 내부 IPC는 게임 네트워킹과 다르다. [상세 완료 기준](ROADMAP.ko.md#멀티플레이와-온라인-기능)

| ID | 우선 | 진행 | 남은 범위 |
| --- | --- | --- | --- |
| NET-01 | P2 | 대기 | 서버 권한·소유·상태 복제·원격 이벤트·네트워크 ID와 동시 상호작용/레벨 이동 동기화. |
| NET-02 | P2 | 대기 | 접속·로비·방·재접속·전용 서버/릴레이, NAT·서비스 의존성·비용 처리. |
| NET-03 | P2 | 대기 | 지연/손실 시뮬레이션·클라이언트 예측/보정/보간·서버 입력 검증. |
| NET-04 | P3 | 대기 | 계정·클라우드 저장·업적·랭킹·운영 진단, 사용자 데이터 수명·서비스 장애·오프라인 경로. |

## 21. 확장 SDK와 제작 생태계

[상세 완료 기준](ROADMAP.ko.md#확장-sdk와-제작-생태계)

| ID | 우선 | 진행 | 남은 범위 |
| --- | --- | --- | --- |
| EXT-01 | P2 | 대기 | 사용자 컴포넌트·가져오기 도구·편집 도구의 확장 API와 양쪽 OS 설치/비활성화/제거·권한. |
| EXT-02 | P2 | 대기 | 패키지 의존성·버전 고정·배포 호환성·서명/신뢰 정보와 충돌·누락 진단. |
| EXT-03 | P2 | 대기 | 외부 에이전트·DCC 도구용 API 또는 MCP, 작업 권한·버전·취소·변경 이력. |

## 22. 설명서와 제품 경험

기존 사용 설명서·계약·예제·리뷰 기록은 있다. [상세 완료 기준](ROADMAP.ko.md#설명서와-제품-경험)

| ID | 우선 | 진행 | 남은 범위 |
| --- | --- | --- | --- |
| DOC-01 | P1 | 대기 | 처음 실행부터 열쇠·문·퀘스트 게임 저장/배포까지의 안내·검색 가능한 도움말·완주 예제. |
| DOC-02 | P1 | 대기 | 기능 진입점·기본값·지원 범위·제약·실패 이유·복구 방법을 실제 제품과 일치시키기. |
| DOC-03 | P1 | 진행 중 | 새 행동·컴포넌트·AI 도구의 기술 계약·작성 예제를 실제 자동 검사와 연결. |
| DOC-04 | P2 | 대기 | 버전별 변경·마이그레이션·배포 체크리스트·에셋 권리 안내와 이전 프로젝트 보존. |

## 23. 장기 확장 후보

작은 3D 게임의 완성 경로 이후 수요·비용·장치 조건을 보고 선택한다. [상세 완료 기준](ROADMAP.ko.md#장기-확장-후보)

| ID | 우선 | 진행 | 남은 범위 |
| --- | --- | --- | --- |
| ADV-01 | P3 | 대기 | Direct3D 12·Vulkan·고급 GI·레이트레이싱·가상화 지오메트리·고급 VFX와 대상 장치별 대체 경로. |
| ADV-02 | P3 | 대기 | 차량·천·파괴·소프트바디·유체 등 고급 물리의 솔버·라이선스·제작 UI·저장·배포. |
| ADV-03 | P3 | 대기 | 2D 스프라이트·타일맵·애니메이션·물리와 자연어 제작·공통 UI/입력/배포 연결. |
| ADV-04 | P3 | 대기 | Linux·모바일·콘솔·XR의 SDK·자격·스토어·실기기와 플랫폼별 지원 범위. |

## 구현 순서와 완료 판정

1. **현재 개발 마감:** 프리팹·객체 수명·게임 UI·출시 설정을 실제 편집·저장·플레이·배포로 인수하고, 검증한 소스와 공식 포함 실행 파일을 맞춘다. 최신 템플릿 계약·HTML 호환과 원인 미확정 회귀를 먼저 정리한다. 실기기·서명 검증은 필요한 장치와 자격을 준비하며 병행한다.
2. **작은 게임 완성:** UI·오디오·입력 설정·인벤토리/퀘스트·세이브게임과 AI의 계획/실행/검사를 연결한다. 자동 저장·기본 디버깅도 함께 제공한다.
3. **캐릭터와 제작 품질:** 에셋 형식·텍스처/재질·조명·애니메이션·길 찾기·물리 제어·편집 도구를 확장한다. 목표 게임에 필요한 기능은 2단계와 병행한다.
4. **규모와 재사용:** 월드 확장·성능 도구·협업·확장 API를 구축하고 수요에 따라 온라인 기능을 선택한다.
5. **장기 후보:** 추가 그래픽 API·고급 물리·2D·추가 플랫폼의 별도 인수 기준을 확정한다.

첫 완성 게임의 기준은 **자연어로 두 레벨의 열쇠·문·퀘스트를 만들고, 타이틀·설정·소리·저장·엔딩을 갖춰 앱을 종료했다 이어 하며 Mac과 Windows의 독립 실행 파일에서 같은 결과를 얻는 것**이다. 아직 이 전체 경로는 완성되지 않았다.

각 기능은 진입점과 기본값 안내, 저장·재열기·되돌리기, 편집기 플레이와 배포 게임의 동일한 동작, 실패·취소·복구, 지원 플랫폼 검증, 코드·기획 리뷰까지 해당 범위를 충족한 뒤 완료로 바꾼다. 세부 시나리오는 [통합 인수 시나리오](ROADMAP.ko.md#통합-인수-시나리오)를 따른다.
