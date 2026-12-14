# Cloud 개발 재개 확인 및 남은 실패
> **2026-12-14 00:55:41Z · RUN-02 project JSON header span 검증:** 루트 Cloud branch `run02-project-json-header-spans-20261214`는 대형 프로젝트의 format preflight가 `objects`·`levels` 전체를 `RawMessage`로 복제하지 않고 입력 byte span을 참조한다. 10,363,363-byte fixture의 header-only allocation 비교는 10,371,465 B/op에서 3,032 B/op로 감소했다. 전체 export RSS는 세 번 약 225–228 MB였고 기존 두 export reservation 331,627,616 bytes 아래였지만 peak RSS 감소는 입증하지 않았다. 프로젝트 형식·HTML/export normal/race 표적 검증, `go vet`과 diff 검사는 통과했다. 확장 회귀에서 provider theme-only 계획 테스트 두 실패를 base commit `7e8ec6c`에서도 재현해 [근거](verification/run02-project-header-spans-linux-20261214/summary.json)에 남겼다. PR 전이며 Actions를 실행하지 않았고 local 결과는 GitHub check가 아니다. 전체 회귀와 macOS/Windows 호스트 인수는 계속 미확인이다.
> **2026-12-14 00:22:40Z · RUN-02 project JSON streaming PR #274 병합:** 리뷰 head `94108851f08fa1924a34af3c21ed417d77239db5`를 squash merge `14f46a5394fb596dfde8da41e0a8d4f582e758d6`로 병합했다. 독립 code R1과 plan/evidence R1은 별도 PR Conversation 코멘트에서 무발견([code](https://github.com/zxcv859500/vibereal/pull/274#issuecomment-7683448856) · [근거](https://github.com/zxcv859500/vibereal/pull/274#issuecomment-7683480364)). exact-head Actions run #340은 00:23:16Z에 `in_progress`, conclusion 없음, combined status contexts 0이었다. 수동 Actions 실행·재실행은 없으며, 로컬 Cloud Linux 검증은 GitHub check가 아니다. normal/race 표적 HTML/export route, Studio vet 및 serialization allocation 비교는 [근거](verification/run02-stream-project-json-export-linux-20261214/summary.json)에 있다. 8,390,419-byte core JSON fixture의 추가 B/op가 36,673,424에서 57,640으로 감소했지만 peak RSS 결과는 아니다. local·remote feature branch를 삭제했고 원격에는 `main`만 남았다([merge closeout](verification/run02-stream-project-json-export-linux-20261214/merge-closeout.json)). 전체 regression과 macOS/Windows GUI·GPU/device/package/signing, provider acceptance는 계속 미확인이다.
> **2026-12-14 00:10:37Z · RUN-02 프로젝트 JSON streaming 사전-PR 스냅샷:** Cloud Linux 루트 checkout의 `run02-stream-project-json-export-20261213` branch에서 export path의 `RawMessage` map 복사와 project 전체 JSON output byte slice를 제거했다. core JSON의 top-level value span은 HTML DATA token으로 직접 복사하고 추가 metadata/runtime level은 한 필드/레벨씩 쓴다. 8,390,419-byte fixture에서 core를 이미 만든 뒤의 serialization allocation은 36,673,424 B/op에서 57,640 B/op로 줄었다. Go normal/race 표적 HTML·export route, Studio vet가 통과했다([summary와 측정 한계](verification/run02-stream-project-json-export-linux-20261214/summary.json)). 이 값은 cumulative B/op이지 peak RSS가 아니다. 현재 PR 전이며 Actions를 실행하지 않았고 local 검증을 GitHub check로 게시하지 않았다. 전체 regression과 Mac/Windows GUI·GPU/device/package/signing·provider acceptance는 확인하지 않았다.
> **2026-12-13 23:37:29Z · BUILD-05 Windows helper GUID 링크 PR #273 병합:** reviewed head `479ee75e668912fd315155f49651f4a5e65fc6f6`를 squash merge `6436d862428544f5dde0919c0a0c495c398ff107`로 병합했다. Linux에서 같은 LLVM-MinGW toolchain으로 Windows Studio helper x64·ARM64를 링크했고 Mac CI helper/package 생성도 성공했다. Exact-head workflow #339는 전체적으로 failure: Mac CPU QA, Windows x64 QA, Linux full regression이 각각 실패했다. Linux 실패는 timeline mock-provider 테스트, package source copy의 누락 fixture/script를 포함한다. 세부 원인·check/status 구분·artifact와 독립 리뷰 링크는 [closeout](verification/windows-helper-guid-linking-linux-20261213/merge-closeout.json) 및 [PR Conversation](https://github.com/zxcv859500/vibereal/pull/273#issuecomment-7682716766)에 있다. Actions를 수동 시작·재실행하지 않았으며 quota-free 검증은 GitHub check가 아니다. Windows GUI/GPU/audio device·지원 플랫폼 runtime acceptance는 해당 기기에서 이어간다.

> **2026-12-13 22:50:35Z · BUILD-05 Windows helper GUID 링크 사전-PR 스냅샷:** `-lole32 -luuid`를 사용한 LLVM-MinGW 20261117 Linux 최소 프로그램에서 `CLSID_MMDeviceEnumerator`·`IID_IMMDeviceEnumerator` 링크 실패를 재현했다. `initguid.h`를 `mmdeviceapi.h`보다 먼저 포함한 전용 translation unit을 `tools/build_windows_desktop.py`의 소스에 추가했고, 실제 Windows Studio helper x64·ARM64 cross-link가 성공했다. package source allowlist 포함과 산출물 아키텍처를 검사했다([명령·원로그·해시](verification/windows-helper-guid-linking-linux-20261213/summary.json)). 이 문구는 `fix/windows-helper-guid-linking` branch의 PR 생성 전 snapshot이다. Windows host 실행·GUI·GPU와 Mac-hosted package는 미검증이다.
> **2026-12-13 22:32:53Z · DOC-02 WAV authoring help PR #272 병합:** 리뷰된 head `fc65c0e3ebb41020080b08323878b4f8c7e0138f`를 squash merge `90d2445ebab735afc5fcdb7b0543f42557a54943`로 병합했다. 독립 code/evidence R1은 무발견([code](https://github.com/zxcv859500/vibereal/pull/272#issuecomment-7681596874) · [evidence](https://github.com/zxcv859500/vibereal/pull/272#issuecomment-7681650667)). WAV 도움말·설명서와 Cloud Linux 검증은 [사전-PR 기록](verification/doc02-wav-authoring-help-linux-20261213/summary.json)에, run #338 실패·원본 artifact·병합·브랜치 정리는 [merge closeout](verification/doc02-wav-authoring-help-linux-20261213/merge-closeout.json)에 기록했다. Exact-head Actions는 Windows cross-link에서 `CLSID_MMDeviceEnumerator`와 `IID_IMMDeviceEnumerator`를 찾지 못해 실패했고 downstream Linux/Windows test jobs는 skip됐다. PR에는 네이티브 Windows 변경이 없으며 동일한 linker 문제를 별도 P1 build 작업으로 이어간다.
> **2026-12-13 22:18:54Z · DOC-02 WAV authoring help 사전-PR 스냅샷:** `feature/doc02-wav-authoring-help`에서 WAV 에셋 화면의 맥락 도움말과 같은 계약의 사용 설명서를 연결했다. Chromium headless 흐름에서 도움말 section focus와 모달 닫기 후 focus 복귀, 재생 오류 복구·PCM/용량 범위·ID 보존·참조 삭제·HTML 포함 설명과 설명서 문구 일치를 확인했다([검증 요약](verification/doc02-wav-authoring-help-linux-20261213/summary.json)). 관련 오디오 Node 검사 11/11, JS syntax와 diff 검사도 통과했다. 이 시점에는 PR을 아직 만들지 않았다. 실제 macOS/Windows 오디오 장치·GUI 인수는 별도다.
> **2026-12-13 22:03:19Z · RUN-02 Browser Studio HTML export memory admission PR #271 병합:** 최종 리뷰 head `1dbf1e8b924a2af28b3b8d253f8821fb177a6819`를 2026-12-13 22:01:42Z squash merge `8bd7baa5f62c9d9df71924b9fca7b79f5fc5021a`로 병합했다. 독립 code/evidence R6는 무발견([code](https://github.com/zxcv859500/vibereal/pull/271#issuecomment-7681221947) · [evidence](https://github.com/zxcv859500/vibereal/pull/271#issuecomment-7681218775)); 리뷰 head의 workflow #337은 문서 guard 7/7 통과, Mac package·Linux full regression·Windows 제품 jobs skip, combined contexts 0이었다([run 기록](verification/run02-html-export-memory-admission-linux-20261213/logs/workflow-run-337-summary.json) · [Conversation](https://github.com/zxcv859500/vibereal/pull/271#issuecomment-7681220286)). Cloud Linux targeted normal/race, opt-in concurrent RSS measurement, `go vet ./internal/studio`, `git diff --check`가 통과했다([검증 근거](verification/run02-html-export-memory-admission-linux-20261213/summary.json)). 이 기능은 Browser Studio 한 서버의 HTTP export에 대한 16×/최소 8 MiB 추정 예약과 512 MiB admission budget이다. 전체 RSS 강제 상한이 아니며 10,363,363-byte fixture가 full 32 MiB payload를 대신하지 않는다. macOS/Windows GUI·GPU/device/package/signing과 provider credentials/service acceptance는 실제 환경에서 이어진다. Actions 수동 시작·재실행은 없고 로컬 결과는 GitHub check가 아니다.
> **2026-12-13 21:57:26Z · PR #271 code/evidence R5 스냅샷:** 현재 리뷰 head는 `3f1b79e1739b36e8bdde4be24cf7744fc08706e7`이며 code R5와 evidence R5 모두 무발견([code](https://github.com/zxcv859500/vibereal/pull/271#issuecomment-7681106613) · [evidence](https://github.com/zxcv859500/vibereal/pull/271#issuecomment-7681150101)). Exact-head workflow #336은 성공했고 문서 guard 7/7 통과, Mac package·Linux full regression·Windows 제품 job은 skip, combined status contexts는 0이다([run 기록](verification/run02-html-export-memory-admission-linux-20261213/logs/workflow-run-336-summary.json) · [Conversation](https://github.com/zxcv859500/vibereal/pull/271#issuecomment-7681159033)). PR은 open, Conversation comments 15개, 제출된 formal review와 inline thread는 각각 0개다. Actions를 수동 시작·재실행하지 않았다.
> **2026-12-13 21:50:14Z · PR #271 evidence R4 스냅샷:** GitHub PR head는 `340b0b95242b92f3bffb13e9491b9473acce80d4`였고 code R4는 무발견([코멘트](https://github.com/zxcv859500/vibereal/pull/271#issuecomment-7681009899)), evidence R4는 남은-작업 표의 이전 head 상태를 날짜가 있는 이력으로 바꾸라고 P3를 남겼다([코멘트](https://github.com/zxcv859500/vibereal/pull/271#issuecomment-7681043112)). Exact-head workflow #335는 success, 문서 guard 7/7 통과, Mac/Linux full/Windows 제품 job skip, combined status contexts 0([run 기록](verification/run02-html-export-memory-admission-linux-20261213/logs/workflow-run-335-summary.json)). 표의 이력 표기 수정과 evidence 재리뷰가 남았다. Actions를 수동 시작·재실행하지 않았다.

> **2026-12-13 21:45:16Z · PR #271 code R3 / evidence R3 스냅샷:** 현재 head `4b72f7f70a4964ff2253d257abe96505b62e9100`에서 code R3는 무발견([코멘트](https://github.com/zxcv859500/vibereal/pull/271#issuecomment-7680934714)); evidence R3는 남은-작업 표의 오래된 head/R2 상태 P3를 찾았다([코멘트](https://github.com/zxcv859500/vibereal/pull/271#issuecomment-7680966233)). Exact-head workflow #334는 success였고 7개 문서 guard 검사를 통과했으나 Mac package·Linux full·Windows 제품 jobs는 skip, combined status contexts는 0이다 ([run 기록](verification/run02-html-export-memory-admission-linux-20261213/logs/workflow-run-334-summary.json)). Actions 수동 실행·재실행은 없다.

> **2026-12-13 21:41:13Z · PR #271 code/evidence R2 완료:** 최종 리뷰 대상 head `fc93eb9e1b7fa65c41f038e1ecdc6b512b721f6d`에서 code/evidence R2 모두 무발견이다 ([code](https://github.com/zxcv859500/vibereal/pull/271#issuecomment-7680879979) · [evidence](https://github.com/zxcv859500/vibereal/pull/271#issuecomment-7680888121)). PR #271은 creation head `7110e83`에서 시작했다. Evidence R1의 pre-PR 시점 오류를 별도 수정했고, 그 이전 상태와 run #332 pending 기록은 시각이 붙은 이력으로 보존했다. Exact-head workflow #333은 성공했지만 문서 guard만 실행됐으며 native Mac/Linux full/Windows 제품 job은 skip, combined status contexts는 0이었다([run 기록](verification/run02-html-export-memory-admission-linux-20261213/logs/workflow-run-333-summary.json)). Actions 수동 실행·재실행은 없다. Linux quota-free normal/race/RSS/vet 결과는 별도 근거와 한계를 유지한다.

> **2026-12-13 21:38:00Z · PR #271 code/evidence R1 스냅샷:** PR은 생성 head `7110e83f0367e5ec6e6c8da58eb11b150c9f190c`에서 열렸고, 현재 리뷰 대상 head는 `2cac816432c04b120ebacce09fd03188336e79d9`이다. code R1은 무발견([Conversation](https://github.com/zxcv859500/vibereal/pull/271#issuecomment-7680840410)). evidence R1은 21:30 pre-PR 노트가 21:33 PR 생성 사실을 포함한 시간순서 P3를 찾았다([Conversation](https://github.com/zxcv859500/vibereal/pull/271#issuecomment-7680851240)); 수정 뒤 재리뷰가 남았다. exact-head Actions run #332는 `pending`, combined status contexts 0이며 Actions를 수동 시작·재실행하지 않았다.

> **2026-12-13 21:30:49Z · RUN-02 동시 HTML export 메모리 admission 사전-PR 스냅샷:** 브랜치 `run02-export-memory-admission`에서 `/api/export`가 본문을 읽기 전 Studio 인스턴스별 메모리 예약을 추가했다. 입력 크기의 16배(최소 8 MiB)를 예약하고 합산 512 MiB를 넘으면 사용자에게 `429 Retry-After: 1`과 재시도 안내를 보낸다. Cloud Linux에서 256×256 오브젝트, 10,363,363-byte 유효 프로젝트 두 개를 동시에 export해 추가 RSS 250,384,384 bytes를 관측했다. 두 예약은 331,627,616 bytes(약 32% 여유)였다. 이는 Browser Studio HTTP export의 측정 기반 admission estimate이며 OS RSS 강제 상한·native desktop/GPU/다중 Studio 인스턴스의 전체 메모리 상한이 아니다. 표적 normal/race, 선택형 RSS 측정, vet과 diff 기록은 [검증 요약](verification/run02-html-export-memory-admission-linux-20261213/summary.json)에 있다. 이 시각에는 PR이 아직 열리지 않았다.

> **2026-12-13 21:06:02Z · RUN-02 native desktop HTML 파일 export PR #270 병합:** 최종 리뷰 head `61a17ce4ed66b74609cd97d86c15881811c21831`을 squash merge `069dfd5de9937ccd073080f66fad6fa3d0e1a121`로 병합했다. Native desktop export는 전체 HTML string/byte slice 대신 원자적 임시 파일 writer를 쓰고, HTTP와 같은 256 MiB 상한을 적용한다. R1 evidence의 오래된 pre-PR 문구, R2의 roadmap/누락된 #328 snapshot, R3의 stale reviewStatus를 차례로 수정했다. 최종 code/evidence R4는 무발견([code R1](https://github.com/zxcv859500/vibereal/pull/270#issuecomment-7680106387) · [evidence R1](https://github.com/zxcv859500/vibereal/pull/270#issuecomment-7680108852) · [R1 수정 확인](https://github.com/zxcv859500/vibereal/pull/270#issuecomment-7680162945) · [code R2](https://github.com/zxcv859500/vibereal/pull/270#issuecomment-7680211743) · [evidence R2](https://github.com/zxcv859500/vibereal/pull/270#issuecomment-7680214447) · [R2 수정 확인](https://github.com/zxcv859500/vibereal/pull/270#issuecomment-7680232364) · [code R3](https://github.com/zxcv859500/vibereal/pull/270#issuecomment-7680275170) · [evidence R3](https://github.com/zxcv859500/vibereal/pull/270#issuecomment-7680277981) · [R3 수정 확인](https://github.com/zxcv859500/vibereal/pull/270#issuecomment-7680299476) · [code R4](https://github.com/zxcv859500/vibereal/pull/270#issuecomment-7680349631) · [evidence R4](https://github.com/zxcv859500/vibereal/pull/270#issuecomment-7680352956)). Cloud Linux targeted normal/race, Studio vet, diff 통과([근거](verification/run02-native-html-file-export-linux-20261213/summary.json)). Exact-head run #330は docs-only guard success、Mac package・Linux full・Windows checks skip、combined contexts 0([run snapshot](verification/run02-native-html-file-export-linux-20261213/logs/workflow-run-330-summary.json)); Actions manual run/retry なし、local result は GitHub check ではない。ローカル・リモート feature branchを削除した。次のRUN-02対象は出力前のJSON中間データと同時exportの実測を基に、ユーザーに説明できる aggregate memory admission/上限を設計・実装すること。Mac/Windows GUI・GPU/device/package/signing/provider credentials/service acceptanceは実環境で続く。

> **2026-12-13 20:51Z · PR #270 R1 P3 수정 스냅샷:** PR #270은 현재 공개 상태로 head `9886cdc27576c5f26a958ebd17d4675fb5afbf90`이다. 20:43Z pre-PR 메모를 명시했고 별도 PR/R1 상태를 추가했다. Actions run #327은 exact head에서 문서 변경 guard만 성공했으며 Mac package·Linux full regression·Windows checks는 skip됐다; 수동 실행은 없었다([PR](https://github.com/zxcv859500/vibereal/pull/270) · [run 요약](verification/run02-native-html-file-export-linux-20261213/logs/workflow-run-327-summary.json)). code/evidence R2 재리뷰를 진행한다.

> **2026-12-13 20:43Z · RUN-02 native desktop HTML 파일 내보내기 사전-PR 스냅샷:** Cloud Linux 루트 저장소에서 native Studio HTML `export` 경로를 `exportGameToContext` writer에 연결했다. 출력은 256 MiB에서 제한하고, 원자적 임시 파일 write/sync/rename 성공 후에만 대상 경로를 바꾼다. 회귀는 성공 출력의 문자열 경로와 바이트 일치, 한도 초과·writer 실패 뒤 기존 파일과 임시 파일 정리를 확인한다. targeted normal/race 및 `go vet ./internal/studio` 통과([로그와 source hash](verification/run02-native-html-file-export-linux-20261213/summary.json)). 이 문장은 PR 생성 전 20:43Z 기록이다. PR #270은 20:46:43Z에 열렸고 R1 code/evidence 리뷰가 진행 중이다([PR](https://github.com/zxcv859500/vibereal/pull/270)). 전체 project/UI/runtime JSON payload와 template string, aggregate RSS는 이 변경에 포함되지 않으며 macOS/Windows native build/GUI/GPU/device/package/signing, provider acceptance는 플랫폼·credential이 필요하다.

> **2026-12-13 20:29:54Z · RUN-02 HTML export source graph lifetime PR #269 병합:** 최종 리뷰 head `1258cd19461f7e5424a48363047731669ac83bdf`를 squash merge `36eba7dcd43d71652cdfe989bb567a5abf1943b7`로 병합했다. code/evidence 독립 R3 무발견이며, R1 fixture·기록 시점과 R2 current-state 표현을 수정했다([code R1](https://github.com/zxcv859500/vibereal/pull/269#issuecomment-7679586910) · [evidence R1](https://github.com/zxcv859500/vibereal/pull/269#issuecomment-7679592177) · [code R2](https://github.com/zxcv859500/vibereal/pull/269#issuecomment-7679701096) · [evidence R2](https://github.com/zxcv859500/vibereal/pull/269#issuecomment-7679731280) · [evidence R3](https://github.com/zxcv859500/vibereal/pull/269#issuecomment-7679795463) · [code R3](https://github.com/zxcv859500/vibereal/pull/269#issuecomment-7679801148)). Linux targeted normal/race, Studio vet, diff 통과([검증](verification/run02-release-project-before-html-assets-linux-20261213/summary.json)). Exact-head Actions #325는 docs-only guard만 성공했고 Mac package·Linux full·Windows jobs는 skip됐다([run 요약](verification/run02-release-project-before-html-assets-linux-20261213/logs/workflow-run-325-summary.json)); 수동 실행·재실행은 없으며 local 결과는 GitHub check가 아니다. local·remote feature branch 삭제를 완료했다. 다음은 native desktop HTML export 전체 문자열을 atomic temp-file streaming과 256 MiB cap으로 없애는 기능이다. 실제 RSS, macOS/Windows GUI·GPU/device/package/signing 및 provider credential/service 인수는 남는다.
> **2026-12-13 20:06Z · RUN-02 진행 중 · HTML export 객체 수명:** PR 생성 전 Cloud feature branch에서 프로젝트 export와 기본 단일 장면 export가 JSON 변환 뒤 source object graph를 비우고 embedded JavaScript asset을 읽도록 했다. 당시에는 PR #269를 아직 만들지 않았으며, 해당 PR의 이후 리뷰 상태는 이 시각의 기록에 포함하지 않는다. format 1과 13의 blocked-open 테스트, normal/race, Studio vet와 diff 결과는 [근거](verification/run02-release-project-before-html-assets-linux-20261213/summary.json)에 있다. 이는 heap/RSS 상한을 증명하지 않으며 native string-returning HTML 경로·JSON buffer·macOS/Windows GUI/GPU/device/package/signing·provider credential acceptance는 별도 남는다.

## RUN-02 개발 이력 · 2026-12-13 · PR #271 병합 이전

Cloud Linux 루트 체크아웃에서 RUN-02 Browser Studio HTML export streaming PR #266을 2026-12-13 18:57:16Z에 병합했다. 리뷰된 head `e11138ed1dde9b7f698095a37a30372840843908`, squash merge `d2d3d171946cb20aee3b38bc106b4b40ea53f74d`다. R1 코드의 queue 회귀와 계획/근거의 HTTP 413 경로 테스트 지적을 반영하고 R2 코드·계획/근거는 무발견이다([R1 code](https://github.com/zxcv859500/vibereal/pull/266#issuecomment-7678174663) · [R1 evidence](https://github.com/zxcv859500/vibereal/pull/266#issuecomment-7678173476) · [R2 code](https://github.com/zxcv859500/vibereal/pull/266#issuecomment-7678274266) · [R2 evidence](https://github.com/zxcv859500/vibereal/pull/266#issuecomment-7678275341)). Cloud Linux targeted export normal/race, `go vet ./internal/studio`, `git diff --check`가 통과했다([요약·원로그·PR head source manifest](verification/run02-stream-html-export-linux-20261213/summary.json)). PR 생성 자동 run #319은 병합 직전 pending/conclusion 없음, combined status contexts 0이었다. 병합 뒤 run 재조회는 GitHub HTTP 503으로 실패했다. Actions 수동 시작·재실행은 없으며 로컬 결과는 GitHub check가 아니다. 기능 브랜치는 local·remote에서 삭제했다. 다음 RUN-02 slice는 parsed project/runtime JSON·native desktop HTML 전체 결과의 수명과 aggregate/RSS를 측정·제한하는 부분이며 macOS/Windows GUI·GPU/device/package/signing 및 provider credential acceptance는 각 환경이 필요하다.

### 완료 · 정적 런타임 리소스 스트리밍 PR #267

PR #267은 `playerHTMLWithGameUIToContext`의 token 치환 중 embedded runtime 파일을 순서대로 열어 기존 64 KiB writer로 복사하고 닫는다. 런타임 리소스 전체를 미리 `string`으로 읽어 `tokens`에 함께 보유하지 않는다. 중복 토큰과 단일 패스 결과를 `strings.NewReplacer` 기준으로 비교했고, 차단 파일 시스템으로 HTML prefix가 뒤쪽 resource open보다 먼저 기록되며 취소 뒤 임시파일·부분 HTTP 응답이 남지 않는지 검사했다. 독립 코드 및 계획/근거 리뷰 R1은 무발견이다([code](https://github.com/zxcv859500/vibereal/pull/267#issuecomment-7678720662) · [evidence](https://github.com/zxcv859500/vibereal/pull/267#issuecomment-7678696881)). 최종 리뷰 head `837c5e392829b3ec9efbb341c00bcdab94cb3c5c`를 2026-12-13 19:25:18Z에 squash merge `5e1a16241b633a40a430ea9e82a319eeeb0f722f`로 병합했다. Cloud Linux normal/race, Studio vet, diff 검사가 통과했다([검증 요약·원로그](verification/run02-stream-html-runtime-assets-linux-20261213/summary.json)). exact-head Actions #320은 병합 직후 `in_progress`, conclusion 없음, combined status contexts 0이었다. Actions를 수동 실행·재실행하지 않았고 로컬 결과는 GitHub check가 아니다. local·remote feature branch를 삭제했다.

PR #267은 per-resource string retention만 줄였고, PR #268은 final assembled runtime map의 RawMessage 재인코딩과 JSON byte-to-string 복사를 제거했다. parsed project/map·UI source values, 단일 JSON output buffer, native full-HTML string, aggregate memory/RSS와 platform/provider acceptance는 여전히 남는다. 다음 RUN-02 범위에서 object/output lifetime을 계량·제한하고 실제 RSS 근거를 만든다. Mac/Windows GUI·GPU/device/package/signing 및 provider credentials/service 인수는 각 플랫폼과 자격이 필요하다.

### 완료 · HTML JSON buffer lifetime PR #268

PR #268은 project runtime map에 대해 기존 최종 JSON buffer를 만든 뒤 `json.RawMessage`를 다시 marshal해 다른 full-size byte buffer로 복사하고, 이를 다시 Go string으로 변환하던 중복 단계를 제거했다. HTML builder에 map을 직접 전달해 최종 assembled payload는 한 번만 encode한다. `p.marshalProjectCore()`와 선택 identity/runtimeLevels/camera fragment serialization은 이 count에 포함되지 않는다. DATA/Game UI JSON은 byte slice로 token 치환에 전달하고, 각 token occurrence가 모두 출력된 뒤 참조를 비운다. 테스트는 repeated JSON token, single-pass 출력 parity, source slice 해제 전 runtime resource open, 취소 경계를 확인한다. 독립 코드 R1/R2 무발견; evidence R1의 P3 metric 범위 문구를 고친 뒤 R2 무발견([code R1](https://github.com/zxcv859500/vibereal/pull/268#issuecomment-7679079273) · [evidence R1](https://github.com/zxcv859500/vibereal/pull/268#issuecomment-7679117108) · [code R2](https://github.com/zxcv859500/vibereal/pull/268#issuecomment-7679142259) · [evidence R2](https://github.com/zxcv859500/vibereal/pull/268#issuecomment-7679146328)). 리뷰 head `584df7b0975c2a39a2a7f520aa682f2d99fdecdd`를 2026-12-13 19:47:05Z에 squash merge `8e505080f50d02aea9596091335b1c6e44898a69`로 병합했다. Cloud Linux targeted normal/race, Studio vet, diff 통과([검증 요약·원로그](verification/run02-html-json-buffer-lifetime-linux-20261213/summary.json)). Exact-head Actions #322은 병합 직후 `in_progress`, conclusion 없음, combined status contexts 0이었다. Actions를 수동 시작·재실행하지 않았고 로컬 검증은 GitHub check가 아니다. local·remote feature branch를 삭제했다.

남은 것은 parsed project/map과 UI source values의 전체 수명, 한 번의 JSON encoder buffer, native string-returning API의 HTML result, aggregate RSS/메모리 예산이다. Mac/Windows GUI·GPU/device/package/signing 및 provider credentials/service acceptance도 해당 환경이 없으면 완료 처리하지 않는다.

### 앞선 RUN-02 request·result payload 상한

이전 완료 단계에서 active+queued engine request-byte reservation을 구현해 PR #264로 열고 독립 코드·계획/근거 R1 무발견 뒤 병합했다. 검증 head `e250808d7ec15b29c3e21f0a1828096a37931e21`, squash merge `0ac4a74c01427580a852408ed465950535fa5044`; 표적 Studio Go normal/race, `go vet ./internal/studio`, `git diff --check`가 통과했다. [증거와 원로그](verification/run02-active-request-budget-linux-20261213/summary.json). PR 생성으로 자동 시작된 run #316은 병합 시 queued였으며 combined status context는 0개다. Actions는 수동 실행하지 않았고 local 검증을 GitHub check로 게시하지 않았다. 다음에는 child result buffer 상한 PR #265를 별도 구현·검토·병합했으며, 상세와 검증 범위는 아래 작업 기록을 따른다.

> **2026-12-07 · 프로젝트 개발 위치:** 최신 제품 소스는 저장소 루트다. 이전 `build/workspaces/game-ui` 경로는 아래 과거 실행·인계 기록의 당시 작업 위치이며, 해당 로그와 QA 결과는 그대로 보존한다. 새 의존성 확인·구현·검증은 루트 기준으로 진행한다.

> **2026-12-11 · private enginewire v10:** DEBUG-01 규칙 조건 진단을 프레임 전용 `ruleTrace`로 전달한다. 최대 16개 규칙과 규칙당 6개 조건, 40자 값 미리보기를 허용하고 첫 실패 조건 뒤의 미평가 상태를 표시한다. 진단은 저장·방문 상태에 넣지 않는다. 구 v9 설명은 당시 복원 경계 기록이며, 현재 source의 host/child 협상 버전은 v10이다. Linux wire 검증과 JS 회귀가 통과했다. AppKit/Win32 빌드·GUI 확인은 각 OS가 필요하다.

2026-12-02. 초기 인계 보고와 이후 Cloud 작업의 직접 검증을 구분한다. 「사용자가 전달한 결과」는 로컬 정리 담당자가 재실행하거나 원로그를 직접 검토한 결과가 아니다.

## 최신 Cloud 작업 상태 · 2026-12-04

### 후속 구현 · 네이티브 세이브 설정 폼 초안

macOS와 Windows 프로젝트 메뉴에 별도 세이브 설정 창을 연결하고 호스트의 상태·영수증·notice 흐름에 붙였다. 두 화면은 저장 활성화와 데이터 버전을 편집하고 기존 저장값으로 명시적 새 게임 ID 분기를 요청한다. 최신 UI 안내는 지원 원본의 편집기 test-play와 배포 플레이어·슬롯 메뉴의 미완료 범위를 구분한다. 양쪽 폼은 공유 C++ 모델의 revision·receipt 검증과 초안 보존을 사용한다. 분기는 저장된 설정을 유지하는 호스트 명령이므로 dirty 초안이 있으면 막는다. 이후 controller 검증에서 지원 원본의 새 편집기 test-play→slot save→revision-bound load→fresh host restore를 연결했다. [현재 검증과 남은 인수](verification/savegame-controller-20261204/summary.json).

공용 모델 45개 검사가 통과했고 Linux 네이티브 QA의 Python suite에 등록했다. QA 계획 검사20개와 빌드 스크립트 구문 검사도 통과했다. [로그와 범위](verification/savegame-native-settings-20261204/summary.json). 현재 Cloud는 Linux라 Xcode와 Windows 교차 컴파일러가 없어 두 네이티브 앱을 빌드하거나 화면 인수하지 못했다. 파일15/UI13 플레이·내보내기 제한 및 전체 PROJECT-04 인수 기준은 그대로다.

### 후속 구현 · 행동 상태 캡처와 새 VM 재개(F1)

`6514703`에서 `codex/savegame-behavior-continuations`로 이어갔다. 실제 `VibeBehavior`의 변수·함수 인자와 지역 값, 호출 프레임 공유 관계, 대기·이름 작업·보간, 타이머·이벤트 큐와 접촉 기억을 캡처하고 같은 원본에서 독립 준비한 새 행동 실행기에 복원한다. 다음 명시적 tick에서 기존 실행 위치를 이어 가며, 준비 과정에서 start 보상·함수 인자·속성 조회를 다시 실행하거나 시간을 진행시키지 않는다. 큐가 아직 가리키는 취소된 작업은 취소 상태를 유지한다. 이번 범위는 행동 컴포넌트이며 전체 게임을 활성화하는 복원 진입은 아니다.

`behavior.captureCheckpoint`는 ASCII 문자열을 만들고 `VibeBehavior.prepareCheckpoint`는 원본 scene·program·UI 본문과 기존 identity/선언 token, 새 registry/lifecycle을 받아 새 후보를 준비한다. `checkpoint_codec.js`는 모든 문자열의 UTF-16 code unit과 `-0`을 보존하며, 한 행동 자료4MiB와 호출자가 공유하는 합산 budget16MiB를 검사한다. 준비 끝의 의미 검증이 실패해도 budget 예약을 되돌린다. prepared identity의 `sourceSession`은 원본 준비에서 온 읽기 전용 non-enumerable 속성이므로 기존 네 필드의 열거·JSON·spread 형태를 유지한다. 슬롯에서 가져온 AST나 해시 문자열만을 실행 원본으로 믿지 않으며 원본 인증·배포 전달은 별도 연결이다.

전체 Node495개(신규11개 포함), enginechild/studio 관련 일반·race·gameplayer 각각140개(각 실패·건너뜀0)와 두 패키지 vet를 통과했다. 실제 Go 컴파일→독립 Goja→Go JSON 왕복→새 Goja의 세 시나리오와 부모 검사는 각140개에 포함한다. 중첩 함수 반환·`-0`/짝 없는 UTF-16, 동적 프로그램의 삭제된 actor 인자, 시작 전 UI 작업의 취소 큐를 중단 없는 실행과 대조했다. Python packaging16·release16·nativeQA20개도 통과했다. nativeQA는 Mac·Windows 명령 계획과 모의 실행 검사이며 새 실제 명령의 원격 실행은 다음 PR CI에서 확인해야 한다. 초기 Node의 런타임 전역·최소 타이머·sensor 컴포넌트 fixture 오류와 Goja UI의 level 참조 범위 오류는 fixture만 수정한 뒤 재검사했다. 제품3JS는 해당 수정 동안 유지했고 후행 공백1개 정리를 별도 기록했다. [대상 검증·최초 입력·실패/성공 로그·리뷰](verification/savegame-behavior-20261203/summary.json)와 [근거 아카이브](verification/savegame-behavior-20261203/targeted-evidence.tar.gz)를 따른다. 이 결과는 새 소스의 전체 원격 CI·실제 배포물·Mac·Windows GUI/GPU 인수 완료를 뜻하지 않는다.

### F2 루트 적용과 대상 실행 검증

`build/workspaces/game-ui`에 F2 비공개 Simulation·Physics/Cannon·Behavior·UI 후보 준비 코드를 적용했다. 실제 Go 컴파일 결과를 별도 Goja source/control/target VM에서 쓰고, Go JSON 경계를 거친 checkpoint로 다음 실행을 비교한다. 분수 물리 누적값·보류 jump edge·수면 상태·비활성/재활성 body·회전/재형상 접촉·폐기된 contact shape·타이머 elapsed와 물리 clamp를 대조했다. 별도 실제 Physics World에서는 Plane/Box convex proxy 접촉을 캡처하고 새 Physics World에 준비한 뒤 다음 step 결과가 같음을 확인했다. UI는 HUD, stale visit, pause/resume, title의 시작 지연을 확인했다. 이어 실제 같은 프로젝트에서 편집 레벨 a와 방문 레벨 b를 각각 컴파일해 b의 registry/generation history를 캡처 projection에 넣고 fresh target에서 두 레벨 identity를 함께 준비했다.

대상 Goja 테스트 3개와 선택한 Node 회귀101개가 통과했다. 후속 Goja 검증은 Simulation 후보를 만든 뒤 UI viewport 검사에서 실패시키고, Physics body 제거와 공유 byte budget 원복을 확인한다. 실제 UI 캡처/새 VM 경로에서 modal HUD는 움직임·점프 입력을 막으면서 게임 시간을 진행하는지, active/visited 두 레벨 identity가 함께 복원 준비되는지도 확인했다. 첫 Node 실행은 물리 수명 검사의 shape-cooking 실패 주입 1건에서 실패했다. Cannon 생성자 함수를 바꾼 fixture를 `instanceof`가 새 종류로 오인한 원인이었으며, 고정 Shape type 번호로 검사하도록 수정한 뒤 같은 101개가 통과했다. [요약·고정 입력 해시·성공 로그](verification/savegame-world-20261204/summary.json), [Goja 로그](verification/savegame-world-20261204/go-targeted.log), [Node 로그](verification/savegame-world-20261204/node-targeted.log), [첫 실패 요약](verification/savegame-world-20261204/initial-node-failure.log)을 보존한다. 정적 초안 리뷰의 독립 결과는 [F2 source review](../../vibereal-savegame-world-20261203/code-review.json)다.

F2 당시 증거는 Linux 대상 실행에 한정됐다. 전체 Go/Node/race/vet, 새 소스의 Mac·Windows CPU/패키징, GitHub Actions와 실제 UI/GPU/호스트 자원 교체는 실행하지 않았다. 더 넓은 F2 admission/error-injection 조합과 네이티브 OS 초점·포인터 캡처·UI 자원 교체 사례는 남아 있다. Docker runner, GitHub Actions 설정, PR에는 손대지 않았다. 그때 이후의 F3/F4/F5 상태는 아래 후속 기록을 따른다.

### 후속 구현 · 활성 세계 checkpoint capture IPC(F3) · 2026-12-04

최신 개발본 `build/workspaces/game-ui`에 내부 전체 세계 capture 요청·응답 경로를 연결했다. private wire는 Version9이며 `ready`가 `world-checkpoint-v1`와 bounded restore-start 한도를 strict capability로 협상한다. host는 실제 원본 문서와 현재 컴파일 레벨에서 content/catalog SHA-256 basis를 만들고, 포털 방문의 host-검증 registry·history·catalog identity를 sidecar로 전달한다. child owner loop는 FIFO input barrier 뒤 실제 VM에서 `VibeWorldCheckpoint.capture`를 한 번 호출한다. 결과는 기존 reliable capture-result 경로로 화면 frame과 분리한다.

checkpoint는 metadata·identity·simulation·physics·behavior·UI 여섯 ASCII 길이 프레임 section이다. identity sidecar는4MiB, 전체 encoded 자료는16MiB, JSON escaping을 고려한 private packet은32MiB+envelope까지 허용한다. 실제 UI와 비UI desktop→host→child 흐름에서 active-world capture를 확인했다. 비UI의 실제 IPC bundle을 원본으로 컴파일한 fresh Goja CPU 후보에서 준비하고 phase/generation을 확인했다. 전체 `enginewire`·`enginechild`·`enginehost` 패키지와 두 studio host 통합 테스트가 통과했다. [명령·로그·범위](verification/savegame-world-ipc-20261204/summary.json).

후속으로 checkpoint가 나열한 active/visited 레벨 순서대로 같은 authored project를 컴파일해 identity·선언 기준을 묶는 helper를 추가했다. 프로젝트를 한 번 파싱·resolve한 뒤 각 레벨을 컴파일하며, 출력은 기존 개별 컴파일 경로와 대조한다. 동일 콘텐츠 지문과 레벨별 catalog 대응, 중복/잘못된/없는 레벨 거절을 확인했다. 관련 basis/runtime 회귀와 `go vet`가 통과했다. 실제 비UI IPC→fresh Goja 후보 검증도 이제 이 helper를 직접 사용해 통과했다. UI/비UI 실제 host·child 검사도 compiler refactor 뒤 다시 통과했다. [basis 대상 로그](verification/savegame-world-ipc-20261204/world-basis-projector.log), [basis 회귀 로그](verification/savegame-world-ipc-20261204/world-basis-regressions.log), [F3 통합 재검사](verification/savegame-world-ipc-20261204/studio-capture-and-prepare-after-basis.log), [helper를 사용한 IPC 재검사](verification/savegame-world-ipc-20261204/studio-capture-and-prepare-world-helper.log). 이 helper는 이후 F4에서 `prepareSavegameRestoreCandidateInputFromDocument`를 거치는 editor restore controller에 연결했다. UI·비UI child 결과와 실제 controller 왕복은 아래 F4 기록을 따른다.

다음으로 `prepareSavegameRestoreCandidateInput` host helper를 추가했다. 현재 authored project를 다시 검증·컴파일하고 ordered active/visited basis, 새 논리 session의 runtime config, 전체 resolved level의 gate catalog, IPC checkpoint를 하나의 bounded input으로 묶는다. project32 MiB·checkpoint16 MiB·전체 candidate input64 MiB 한도를 적용하고 원본 active catalog/basis의 대응을 확인한다. 실제 IPC→fresh Goja 검사는 이제 이 production host preparation helper를 직접 사용한다. [대상 로그](verification/savegame-world-ipc-20261204/host-restore-candidate-plan.log)와 [작성자 경계 리뷰](CODE-REVIEW.ko.md#f3-호스트-복원-후보-입력-준비--2026년-12월-4일)를 따른다. 첫 재실행에서 fixture가 flat config를 wrapper로 오해한 오류를 수정했으며 production code는 변경하지 않았다. [실패 메모](verification/savegame-world-ipc-20261204/host-restore-candidate-plan-initial-fixture-failure.log).

protocol v9는 64 MiB `restoreCandidate`와 분리된 16 MiB 기본 start 예산을 둔다. `Host.StartLifecycle`이 옵션을 전달하면 enginechild는 새 VM에서 identity/declaration basis, 원본, portal catalog, simulation·physics·behavior·UI checkpoint를 검증하고 첫 복원 프레임을 발행한다. 실제 non-UI IPC checkpoint와 UI checkpoint를 production helper에서 만든 뒤 직접 child 경로와 감독 프로세스 기반 `Host.StartLifecycle`에 각각 전달했다. host stream이 돌려준 첫 프레임에서 target session/state와 저장된 paused phase를 확인했다. saved input counters는 새 세션 입력에 재기준화한다. 검증 로그는 [패키지](verification/savegame-world-ipc-20261204/engine-packages-after-child-restore.log), [직접 child 통합](verification/savegame-world-ipc-20261204/studio-child-restore.log), [감독 host 경로](verification/savegame-world-ipc-20261204/studio-supervised-restore.log), [vet](verification/savegame-world-ipc-20261204/go-vet-child-restore.log)다.

이 기록 작성 시점에는 desktop controller가 이 helper를 호출하지 않았으나, 이후 F4 controller가 `RestoreCandidate`를 `StartLifecycle`로 전달하고 실제 새 host 복원을 연결했다. Mac/Windows native slot menu/dialog 소스도 뒤이어 연결했지만 실제 플랫폼 compile/GUI는 미검증이다. 실행 중 기존/새 world·renderer/UI 자원의 원자 교체와 앱 종료 뒤 재개는 남았다. 제품의 파일15/UI13 실행·내보내기 제한은 유지한다. Docker는 현재 Linux regression을 돌릴 수 있지만 이 저장소의 전체 QA를 단독 대체하지는 않는다. 현재 workflow는 GitHub Actions이며 Linux container로 macOS 패키징이나 Windows 실제 프로세스 검사를 대체할 수 없다. 설정 파일은 GitHub artifact를 패키지14일·검사 근거30일 보관하므로 외부 CI를 쓰려면 지속 실행기/trigger와 외부 보관소가 필요하다. 상세 판단은 [Cloud 네이티브 QA의 Docker 절](CLOUD-NATIVE-QA.ko.md#docker-기반-linux-ci-대안)을 본다.

F4의 사전 admission 기반으로 저장 문서를 검증해 bounded child candidate input을 만드는 helper를 추가했다. fresh child 후보를 만들기 전에 저장이 활성화된 동일 game ID, 요청 slot, 현재 content hash, 정확히 일치하는 data version, 지원 runtime version1, 존재하는 level을 확인한다. bounded checkpoint framing/identity codec parser는 ordered active/visited IDs와 content hash만 도출하며, 이를 container metadata와 대조한 뒤 host source basis를 컴파일한다. parser는 다른 checkpoint section을 복원하지 않고 fresh child가 전체 의미를 검증한다. 자동 data-version migration은 하지 않는다. 회귀는 다른 game/slot/content/version/runtime, missing/duplicate level, malformed framing/encoding, 잘못된 identity hash와 save-disabled/legacy project를 거절했다. 이 사전 admission helper는 후속 F4 editor controller의 revision-bound load 경로에 연결했다. 당시에는 별도 read-only slot summary와 표시 revision 기반 editor 복구/삭제만 연결된 상태였다. [검증 근거](verification/savegame-world-ipc-20261204/summary.json), [대상 로그](verification/savegame-world-ipc-20261204/studio-checkpoint-order-admission.log).

기본 저장소 경로를 여는 `savegame.DefaultRoot`/`OpenDefault`도 추가했다. OS 사용자 설정 디렉터리 아래 `Vibereal/Savegames/v1`을 단계별로 검증해 준비하고 `editor`/`player` scope를 분리한다. 전체 Linux savegame 테스트, studio admission 회귀와 두 패키지 vet가 통과했다. 실제 Mac Application Support·Windows AppData ACL 인수는 남았다. checkpoint slot writer/loader는 이후 F4 editor controller에 연결했으며, native UI와 앱 종료 후 재시작 인수는 남는다. [로그](verification/savegame-world-ipc-20261204/savegame-store-full.log).

### 후속 구현 · 편집기 slot summary 조회(F4) · 2026-12-04

편집기 pipe에 strict `savegameSlots` 요청을 추가했다. 요청 성공 시 기본 editor store에서 고정 순서 `manual-1`, `manual-2`, `manual-3`, `auto`를 `Inspect`하고 status·index revision·current/previous container revision·metadata 요약을 기존 full `state` 응답에 한 번만 넣는다. checkpoint bytes는 응답하지 않고 player scope는 계속 분리한다. 실제 desktop pipe 검사에서 네 빈 slot과 request ID를 확인했고 store fixture에서 current/previous editor 세대와 player 쪽 빈 상태를 대조했다. 뒤이어 `savegameSlotRecover`/`savegameSlotDelete` 편집기 명령을 추가했다. 복구는 표시된 index·previous container revision에, 삭제는 표시된 index revision에 CAS로 묶이며 커밋 receipt·durability·warning을 반환한다. 이후 controller에서 checkpoint save/load도 연결했고, 불러오기 완료는 첫 host 검증 frame 뒤 요청 ID·index revision이 일치하는 `loaded` receipt로 알리고, 그 전에 child가 실패하면 같은 요청 ID의 final notice를 보낸다. 후속 UI 경로 테스트에서 ACK만으로는 완료되지 않고 첫 UI frame state에 일치 receipt가 들어가며 손상 frame은 상관된 final notice를 보내는 것도 확인했다. [조회 테스트](verification/savegame-world-ipc-20261204/studio-slot-inspection.log), [복구/삭제 pipe 테스트](verification/savegame-world-ipc-20261204/studio-slot-recovery-delete.log), [controller 검증](verification/savegame-controller-20261204/summary.json), [load receipt 검증](verification/savegame-load-receipt-20261204/summary.json), [첫 frame 경계 검증](verification/savegame-load-first-frame-20261204/summary.json).

네이티브 슬롯 화면을 Mac/Windows 편집기 소스에 연결했다. shared model 27개와 native QA plan 20개가 통과하고 builder source, menu, packet routing을 정적으로 확인했다. 화면은 editor controller의 플레이 중 checkpoint CAS 저장, 정지 후 revision-bound load, correlated 취소·완료 receipt, 표시된 이전 revision 복구와 삭제를 사용한다. 상관된 실패·취소 뒤에는 기존 snapshot을 stale 처리해 재조회 전 슬롯 변경을 막는다. Linux Cloud에는 Xcode/macOS SDK와 Windows cross compiler가 없어 플랫폼 app compile·GUI는 대기 중이다. 다음은 플랫폼 build/GUI, live world·renderer·UI 자원의 원자 교체 실패 처리, 실제 앱 종료 후 재시작 인수와 배포 player 연결이다. 파일15/UI13 실행·내보내기 제한과 전체 PROJECT-04 기준은 유지한다. [검증 요약·로그](verification/savegame-native-slot-ui-20261204/summary.json), [controller load 완료 회귀](verification/savegame-load-receipt-20261204/studio-load-receipt.log).

이번 후속 변경은 enginewire Start와 `Host.StartLifecycle`에 bounded restore candidate를 추가하고 enginechild의 fresh UI·비UI 소비 경로 및 첫 frame 검사를 연결했다. 코드 검토는 [작성자 검토 기록](CODE-REVIEW.ko.md#f3-child-restore-start-준비--2026년-12월-4일)에 남겼으며 독립 reviewer 검토는 아니다. desktop controller가 helper를 호출하지 않고 이 옵션을 아직 설정하지 않으므로 제품 UI에서 저장·불러오기를 사용할 수 없다. 다음은 controller 연결 뒤 F4 슬롯·디스크 확정·자원/표시의 원자적 교체·앱 종료 후 재개, F5 Mac·Windows 메뉴·배포·실기기 인수다. 기존 visit-history 계약·한도, 파일15/UI13 제한·포함 실행 파일·공식 배포와 전체23분야·103개 행(대기82·진행18·구현 후 검증3)은 유지한다.

### 후속 검증 · 저장 파일의 별도 프로세스 재개 · 2026-12-04

편집기 controller가 temporary OS user-config 경로에 커밋한 슬롯을 별도 Go test process에서 revision-bound로 다시 열고, source와 다른 논리 session 및 fresh engine host 첫 검증 frame까지 저장 레벨과 generation을 복원하는 표적 검사가 통과했다. [검증 요약·원로그](verification/savegame-process-restart-20261204/summary.json). 이는 packaged Studio의 전체 process 종료·재실행 GUI 인수가 아니며 player scope, Mac/Windows GUI와 live renderer/UI atomic replacement는 남아 있다.

### 후속 인수 발견 · host frame과 native 표시 확인은 별도 경계

Go는 복원 중인 첫 host frame에만 `saveRequestId`를 붙이고 요청·visit epoch·resource revision이 일치하는 native `runtimeFrameAccepted` 뒤에 `loaded:true`를 내보낸다. Mac UI callback은 `runtimeUIPresented`, Windows UI callback은 `runtimeUIDisplayed`에서 응답하며 UI 없는 frame은 runtime frame 원자 commit 뒤에 응답한다. 표적 Go UI/controller/별도-process 테스트 4개가 통과했다. [검증 로그·범위](verification/savegame-load-native-ack-20261204/summary.json). native source compile 및 GUI/GPU acceptance는 Linux 환경에서 실행하지 못했고, 비UI 응답은 물리 화면 표시 성공을 뜻하지 않는다.

### CI 실행 위치 · Docker 검토 · 2026년 12월 4일

현재 저장소는 Azure Pipelines가 아니라 `.github/workflows/cloud-native-qa.yml`의 GitHub Actions를 사용한다. 이 파이프라인은 macOS 15에서 네이티브 패키지를 만들고, 그 패키지를 Linux 전체 회귀 및 Windows x64 실행 검사로 전달한다. Docker는 Linux suite를 격리 실행하는 데 쓸 수 있지만 macOS AppKit/Metal 빌드와 Windows GUI/D3D 실행을 대체하지 못한다. Docker 단독으로는 PR 이벤트를 감시하는 CI coordinator가 아니므로, Actions/Azure/self-hosted runner 같은 트리거·스케줄러가 별도로 필요하다. Actions artifact 저장량을 줄이려면 Linux runner의 Docker 실행 자체보다 Mac→Linux/Windows 패키지 전달과 evidence 보존 정책을 함께 바꿔야 한다. 전체 multi-platform QA를 대체하는 Docker 설정은 추가하지 않았으며 플랫폼별 self-hosted runner 또는 artifact 전달 대안을 별도 설계해야 한다.


### 후속 구현 · 방문 간 생성 이력과 실제 포털 왕복

`607eb9f`에서 `codex/savegame-visit-history`로 이어갔다. Version7 capture 결과를 화면과 분리된 pending channel로 받아 일반 visit과 history sidecar를 함께 보관·재주입한다. unknown prefix·누락을 유지하고, 입력 barrier·동일 body 재시도의 새 Seq·Healthy fatal 보호·교체를 반영한 보관 한도를 검증했다. UI 왕복의 값10→11은 기존 지연된 첫 start/보상 의미다.

runtime 세 패키지 전체 일반·race·gameplayer 각각630개, studio 관련 일반·race·gameplayer 각각45개(각 실패·건너뜀0), 네 패키지 vet와 전체 Node484개를 통과했다. 실제 helper 경로의 왕복과 후속 생성·삭제 참조를 포함하며 native prepared ACK는 CPU harness로 모의한다. 리뷰에서 raw lifecycle 예산을 canonicalization 전에 검사하도록 보강하고, 잠금 획득 뒤 cancel을 다시 확인했다. desktop_visit_history.go의 portalVisitBoundary·restoreVisitHistory 생산 코드 DTO를 exported ActorRegistrySnapshot 타입으로 첫 Go 실행 전에 수정했다. 최초 JS 검사의 실패는 fixture만 수정했으며 당시 입력·실패 로그와 동일 제품 바이트를 보존했다. 초기 runtime race에서는 복귀 세계의 테스트 대기 예산이 부족했다(통과629·실패1, DATA RACE 없음). 단독 v1/v2는 frame10초 안에 simulation0.3초에 못 미쳤고, v3는 frame30초로 nextGeneration4에 도달한 뒤 capture 결과5초 기한에 실패했다. 이 복귀 단계의 frame/result만 각각30초로 고쳐 v4 및 최종 회귀를 확인했다. 일반 helper의 frame10초/result5초와 제품 portal2초 제한·게임 의미 검사는 유지하며 모든 실패 입력·로그를 보존한다. studio race의 최초 실패44/1은 10초 이동 기록창을 총 전환 횟수로 읽은 테스트 기대 오류였다. 느린 준비 중 첫 기록이 정상 만료되므로 해당 fixture의 rapid==2로 정확한 두 전환을 확인하고, 기록창은1~2개로 검사하도록 수정했다. 제품 전환 예산은 바꾸지 않았다. 이어 도달한 활성 물리 세계의 최종 capture만 동일한 테스트 경계 대기30초로 분리했으며 기본 UI5초·제품portal2초는 유지했다. [원입력·실패/성공 로그·리뷰](verification/savegame-visit-history-20261203/summary.json)와 [보존 아카이브](verification/savegame-visit-history-20261203/targeted-evidence.tar.gz).

Mac·Windows CI driver에 네 패키지의 실제 Capture/VisitHistory CPU 검사를 연결했다. 로컬 Python17개는 외부 process를 모의한 command/env·실패 보존·결과 기록 검사이며, 새 소스의 실제 Mac·Windows 실행은 원격 CI 대기다.

PR7 `a3af0eea2300f35461478b41e859e215b97c5312`의 [전체 CI](verification/savegame-bindings-20261203/final-run.json)와 [독립 아카이브 검토](verification/savegame-bindings-20261203/archive-independent-review.json)는 PASS다. PR8 `2d5d4b185a423e5606b7a074680cec906fa8bed7`의 [전체 CI](verification/savegame-values-20261203/final-run.json)와 [독립 아카이브 검토](verification/savegame-values-20261203/archive-independent-review.json)는 PASS다. PR9 `607eb9fc6dd913267ddbfb92c3e7b9a39ad6efb9`의 [전체 CI](verification/savegame-basis-20261203/final-run.json)와 [독립 아카이브 검토](verification/savegame-basis-20261203/archive-independent-review.json)는 PASS다. 해당 소스의 Linux 전체·Mac 패키징/CPU·Windows x64 CPU 근거이며 Windows ARM64는 컴파일/정적 범위다. 이를 새 방문 이력 변경의 전체 원격 CI나 GUI/GPU·앱 재개 인수로 확대하지 않는다.

PR #1~#9는 검증한 head를 보존하는 merge commit으로 main에 순서대로 통합했다. 최종 main `f55130aae32ff6c8e25ddffbadd2c93edb733d31`의 전체 파일 tree가 CI를 통과한 PR9 `607eb9fc6dd913267ddbfb92c3e7b9a39ad6efb9`와 같다. [병합·독립 확인](verification/pr-merge-20261203/summary.json)에 기록하며, 이는 소스 통합이고 공식 제품 출시는 아니다.

전체 상태·continuation·물리·UI checkpoint, 새 VM·자원 준비와 원자적 교체, 슬롯·앱 종료 후 재개·배포 연결은 남아 있다. 파일15/UI13 제한·포함 실행 파일·공식 배포와 GUI/GPU 인수는 유지하며 전체 목표는 ACTIVE다. 전체23분야·103개 행의 상태와 완료 기준은 바꾸지 않는다.

### 후속 구현 · 원본 컴파일과 기준 자료

`2d5d4b1`에서 `codex/savegame-compiled-basis`로 이어갔다. `compileSavegameBasisInputs(raw, levelID)`는 명시한 한 레벨을 기존 원본 준비 API로 한 번 새로 컴파일하고, 같은 원본 contentHash·선택 catalogHash에 묶인 identity와 선언 입력을 함께 반환한다. 정적 배치·override·제거가 반영된 seed/선언, 실제 emitted program 순서·노드 부모, 같은 lowered rules/functions의 implicit 신호를 사용한다. seed prototype prefix ID뿐 아니라 대응하는 전체 Object 동등성도 검사한다.

관련 일반·race·gameplayer 각각86개(실패·건너뜀0)와 studio vet를 통과했다. 실제 Goja는 같은 원본에서 별도로 준비한 두 레벨의 생성·부모 삭제 후 이력·private binding·변수 값을 기존 helper에 연결한다. 이는 자동 모든 레벨 수집이나 포탈 재방문·VM 복원이 아니다. 앞선 일반 검사 두 차례에서 새 unit fixture의 components 누락·공용 함수 emit, 같은 레벨 포탈·UI 공개 신호 조건 위반이 각각 하위/부모 실패5개를 만들었다. 두 실패의 원입력과 로그를 보존하고 fixture만 정정한 뒤 같은 명령이 통과했다. producer bytes는 같으며 실제 컴파일 Goja 검사는 첫 실행부터 통과했다. [원입력·실패/성공 로그·독립 코드/기획 검토](verification/savegame-basis-20261203/summary.json)를 보존한다. 이번 로컬 작업에서는 Node를 다시 실행하지 않았고, 기존 Node471개는 [이전 PR8 변수 값 단계](verification/savegame-values-20261203/summary.json)의 근거다. 새 소스 전체 원격 CI는 별도다.

선택 레벨의 준비 경계는 원본 인증·배포 catalog 전달이나 전체 체크포인트가 아니다. 다음은 방문 generation 이력 보존, 실행/물리/UI를 포함한 전체 상태와 확정 틱 수집, 새 VM·자원의 원자적 교체, 실제 슬롯·플레이어 연결 및 Mac·Windows 앱 종료 후 재개·내보내기 인수다. GUI/GPU·지원 기기 인수, 파일15/UI13 실행 제한과 포함 실행 파일·공식 배포는 유지한다. 전체23분야·103개 행과 PROJECT-04 완료 기준은 바꾸지 않으며 전체 목표는 ACTIVE다.

### 직전 구현 · 변수 값과 참조 후보

`a3af0ee`에서 `codex/savegame-variable-values`로 이어갔다. 실제 선언 token과 같은 identity 기준의 후보를 사용해 명시한 한 world/program의 변수 map을 검사한다. 필요한 key는 신뢰된 선언과 살아 있는 seed/program node에서 도출하며, 삭제된 entity 값은 없어야 하고 비활성 소유자의 값은 유지해야 한다. actor 값만 기존 live/dead/raw/foreign 참조 규칙에 따라 session을 옮기며 scalar 문자열은 그대로 둔다.

전체 Node471개(기존455개 보존＋새16개), 실제 Goja의 변수 값·지속 주소·identity·생성 이력 일반·race·gameplayer 각4개와 enginechild vet를 통과했다. 새 Goja fixture의 초기 seed/prototype 이름 불일치는 기존 검증이 정상 거절했고 fixture를 정정한 뒤 같은 명령이 통과했다. 이 실패는 제품 결함으로 합산하지 않으며 [당시 입력·실패/성공 로그·독립 검토](verification/savegame-values-20261203/summary.json)를 보존한다. 새 소스의 전체 원격 CI는 별도다.

기존 scalar 의미를 따라 빈/공백 문자열과 짝이 없는 UTF-16 code unit을 유지한다. 입력의 -0 보존은 이 순수 helper 범위이며 기존 JSON snapshot이나 최종 transport의 의미를 바꾸지 않는다. 한 map의128개 한도는 전체 설치 변수 합계 예산·방문 level의 game 값 일관성을 증명하지 않는다. 실제 원본 선언 투영·상태 수집과 함수/이벤트/물리/UI 자료, 후보 VM·호스트/슬롯·배포 연결은 후속이다. 파일15/UI13 제한·포함 실행 파일과 전체23분야·103개 상태는 유지한다.

### 직전 구현 · 지속 변수·신호 주소 후보

`787f4f5`에서 `codex/savegame-private-bindings`로 이어갔다. 같은 원본 identity 기준에 연결된 선언 token과 실제 준비 후보만 받아, program witness로 살아 있는 소비자와 살아 있거나 삭제된 소유자의 정규 변수·신호 주소를 검증한다. 타입·선택지 순서, world/program의 entity 소유자, 명시·implicit 신호와 입력 별칭을 대조하며 source session만 바꾼 동결 결과를 반환한다. raw·외부 session·다른 level·seed·자식 노드는 private 프로그램 소유자로 허용하지 않는다.

전체 Node455개(기존436개 보존＋새19개), 실제 Goja의 기존 identity·생성 이력 및 부모 프로그램 삭제 뒤 주소 검증 일반·race·gameplayer 각3개와 enginechild vet를 통과했다. 최초 Goja의 선언 루프 변수 가림 오류를 수정하고 같은 검사에서 통과했으며 [실패/성공 원로그·입력·독립 검토](verification/savegame-bindings-20261203/summary.json)를 보존한다. 현재 소스의 전체 원격 CI는 별도다.

선언과 implicit 사용 집합은 같은 검증된 원본 AST에서 신뢰 호출자가 추출해야 한다. 내부 token·hash 일치는 원본 인증이 아니다. 이 API는 주소만 검사하며 실제 선언/상태 전달, 변수 값과 actor/portal 입력, 전체 실행 상태·후보 VM·호스트/슬롯·배포 연결은 계속 남아 있다. 기존 visit 복원·파일15/UI13 실행 제한·포함 실행 파일과 전체23분야·103개 완료 기준은 유지한다.

### 직전 구현 · raw identity와 생성 이력 후보

`d49acb5`에서 `codex/savegame-captured-identity`로 이어갔다. identity projection v1의 형식·lookup을 유지하며 program/raw witness를 구분한 v2를 추가했다. `prepareCaptured`는 명시적으로 전달한 registry·완전한 generation history를 구조 검증한 뒤 동결된 v2 후보로 연결한다. 다른 session/level/counter, 미확인 prefix·보관 한도 초과·중간 누락을 거절하고 생성 번호 공백이 다음 spawn의 노드 수에 대한 seed ID 충돌인지 확인한다. 큰 generation까지 반복하는 검증은 하지 않는다.

전체 Node436개(기존419개 보존＋새17개), 실제 Goja의 기존 v1·프로그램/raw 생성 이력→후보 준비 일반·race·gameplayer 각2개, enginechild vet를 통과했다. [대상 검증·소스·독립 리뷰](verification/savegame-captured-20261203/summary.json)를 보존한다. 같은 소스 PR6 `787f4f5`의 [전체 CI와 독립 근거 검토](verification/savegame-captured-20261203/final-run.json)도 통과했다. Linux 일반/race 각각2,246개·건너뜀4, gameplayer2,237개·건너뜀8, Node436개·Python68개·vet 및 Mac 패키징·CPU/Windows x64 CPU 인수를 확인했다. 원입력649개와 복원 패키지687개를 exact Git blob·모드·해시로 대조했다. 이 결과는 정확히 `787f4f569978d06cb76ad794e6c741dabb2551d6`에만 해당하며 이후 PR7·PR8·현재 변경의 전체 CI로 재사용하지 않는다. Windows ARM64는 컴파일/정적 검사 범위다. 기존 포함 실행 파일·공식 배포와 파일15/UI13 제한은 유지한다.

이 후보 준비는 실제 호스트/엔진에서 자료를 가져오는 transport나 확정 틱의 전체 게임 캡처가 아니다. 직접 v2는 필요한 witness 일부 집합을 허용하지만 capture 연결은 완전한 생성 이력을 요구하며, 어느 쪽도 모든 typed 참조를 자동 검사하지 않는다. 원본 catalog 결부·private variable/signal binding·전역/방문/스케줄러/물리/UI 상태·후보 VM·슬롯·배포 연결을 계속 진행한다. 전체23분야·103개 작업 상태는 그대로다.

### 직전 구현 · 실제 생성 이력

`224a118`에서 `codex/savegame-generation-witnesses`로 이어갔다. 공통 `lifecycleChange`의 검증된 할당 결과와 Behavior의 불투명 계획에서 프로그램/raw 출처를 얻고, 모든 이력 후보를 commit 전에 준비해 두 finalizer 성공 뒤에만 게시한다. 삭제된 세대와 seed 충돌로 건너뛴 번호를 구분하며 raw를 비슷한 프로그램으로 추정하지 않는다. `generationOrigins()`는 현재 세계의 동결된 내부 이력을 조회하고 기존 frame/visit/wire에는 추가하지 않는다.

전체 Node419개(기존405개 보존＋새14개), 실제 Goja의 생성 이력→identity 후보·기존 UI 경로 일반·race·gameplayer 각3개와 enginechild vet를 통과했다. [원로그·소스·독립 코드/기획 검토](verification/savegame-witness-20261203/summary.json)를 보존한다. 실패 주입은 물리 준비·늦은 behavior commit·physics finalize와 이력/노드 한도 경계에서 기존 상태와 출처의 원복을 확인한다. 같은 소스 `d49acb5`의 [전체 CI와 독립 근거 검토](verification/savegame-witness-20261203/final-run.json)도 통과했다. Linux 일반/race 각각2,246개·건너뜀4, gameplayer2,237개·건너뜀8, Node419개·Python68개·vet, Mac·Windows CPU 인수를 확인했다. 원입력648개와 복원 패키지686개를 exact Git blob·모드·해시로 대조했으며 이 결과를 이후 변경의 전체 CI로 재사용하지 않는다. 기존 포함 실행 파일·공식 배포와 파일15/UI13 제한은 유지한다.

현재 실행의 이력은 생성4,096개·raw 노드16,384개까지 보관한다. 한도 초과 생성도 기존 규칙대로 성공하며 첫 성공 누락부터 이력을 불완전으로 표시한다. 기존 방문의 과거는 추정하지 않으며 `complete`가 전체 게임 저장 가능을 보장하지 않는다. 다음은 방문 간 이력 전달과 raw identity, 모든 typed 참조·private binding 검증, 전체 확정 틱 상태·후보 VM·호스트/슬롯·배포 연결이다. 전체23분야·103개 목표는 계속 진행한다.

### 직전 구현 · 객체 세대와 삭제 참조 후보

`9611df3`에서 `codex/savegame-checkpoint-identity`로 이어갔다. `checkpoint_identity.js`의 별도 내부 API는 원본에서 준비해야 하는 기준 사본과 프로그램 생성 witness·registry의 구조를 검사하고, 살아 있는/삭제된 typed actor reference의 식별 정보를 보존해 새 session으로 옮긴다. 일반 `spawn`을 임의의 프로그램으로 추정하지 않으며, source session의 미입증 세대·알 수 없는 레벨/seed는 거절한다. 외부 session 참조는 유지하되 target과 충돌하면 그 참조 검사에서 거절한다. 전체 상태의 참조 열거는 아직 없으므로 `prepare`만 성공했다고 전체 복원을 허용하지 않는다.

전체 Node405개(기존386개 보존＋새19개), 실제 Goja의 일반·race·gameplayer 각각1개와 enginechild vet를 통과했다. 대상 검증과 독립 코드·기획 리뷰는 [이번 근거](verification/savegame-identity-20261203/summary.json)에 기록한다. 실제 Goja VM에서도 같은 helper를 직접 읽어 검증한다. production VM의 로딩 목록·통신·슬롯·복원 진입점에는 아직 등록하지 않았다. 기준 token·hash 일치는 입력 인증이나 생성 이력 증명이 아니며 실제 원본 준비/배포 전달을 후속으로 연결해야 한다. 기존 포함 실행 파일·공식 배포와 파일15/UI13 제한은 유지한다. 같은 소스 `224a118`의 [전체 CI와 원본 입력 검증](verification/savegame-identity-20261203/final-run.json)도 통과했다. Linux 일반/race 각각2,245개·건너뜀4, gameplayer2,236개·건너뜀8, Node405개·Python68개·vet와 Mac·Windows CPU 인수를 확인했다. 원입력646개와 복원 패키지684개를 exact Git blob·모드·해시로 대조했다. 이는 이후 변경의 전체 CI나 GUI/GPU 인수를 대신하지 않는다.

다음은 공통 `lifecycleChange` 생성 트랜잭션에 검증된 program 출처와 세대 이력을 함께 준비·commit·rollback하고, 삭제 뒤 필요한 이력을 보존하는 단계다. private variable/signal binding과 모든 typed 상태, 확정 틱의 전체 checkpoint와 새 VM 후보, 호스트·슬롯·배포 연결을 계속 진행한다. 전체23분야·103개 작업 중 대기82·진행18·구현 후 검증3은 그대로이며 전체 목표를 완료 처리하지 않는다.

### 직전 구현 · 실행 출처와 호출 위치

`1281771`에서 `codex/savegame-execution-origins`로 이어갔다. 검증된 UI 버튼을 레벨·화면·요소와 실제 행동 본문에 한 번 연결하고, 실행 흐름의 시작 출처·함수 본문·호출 위치·분기 경로와 다음 위치를 분리해 보존했다. 대기·보간·이름 있는 작업과 동적 프로그램의 호출 문맥을 유지하며 기존 저장/통신 형식은 바꾸지 않는다. 별도의 `executionOrigins()`는 내부 위치를 복사해 조회하는 API이며 복원할 수 있는 체크포인트가 아니다. 원본 컴파일 출처 대응표의 주소와 현재 실행의 인스턴스·행동 버전을 구분한다.

UI 등록은 모든 대상 검증 후 한 번만 확정한다. 출처/본문이 맞지 않는 요청은 정상 대기 작업·큐를 변경하기 전에 거절한다. 출처 인자 없이 사용하던 내부 dispatch는 호환성을 위해 유지하며 `root:null`인 추적되지 않은 흐름으로 표시한다. lifecycle이 없는 구형 세계의 레벨은 UI 등록 경계에서 받는 값이며 별도 호스트 증명은 아니다.

전체 Node386개(기존376개 보존＋새10개)와 실제 Goja/통신/컴파일 연결의 일반·race·gameplayer 각각10개, 두 패키지 vet를 통과했다. [이번 대상 검증·실패/수정·독립 검토](verification/savegame-execution-20261203/summary.json)를 보존한다. 후속 `9611df3`의 [전체 CI와 독립 근거 검토](verification/savegame-execution-20261203/final-run.json)도 통과했다. Linux 일반/race 각각2,244개·건너뜀4, gameplayer2,235개·건너뜀8, Node386개·Python68개·vet 및 같은 소스의 Mac 패키징/CPU·Windows x64 CPU를 확인했다. 원입력643파일과 Git blob·패키지 대응을 검증했으며 이 결과를 이후 identity·생성 이력 소스의 CI로 재사용하지 않는다. 파일15/UI13 실행 제한, 포함 실행 파일과 공식 배포는 유지했다. 다음은 동적 세대·삭제 참조의 순수 후보 검증, 전체 상태 캡처와 새 VM의 검증 후 교체다. 남은 작업을 처리하는 전체 목표는 계속 진행한다.

### 직전 구현 · 컴파일 출처 기반

`3842fd8`에서 별도 `codex/savegame-origin-map` 브랜치를 만들어 PROJECT-04의 작성 출처 대응 기반을 구현했다. 개발 위치와 Cloud-only 원칙은 그대로다. 같은 원본 raw의 엄격한 지문·선택 레벨 컴파일 결과·호스트 출처 대응을 함께 만들며 기존 출력·wire·파일15/UI13 실행 제한을 유지한다. 실제 슬롯/호스트 호출이나 전체 checkpoint 복원은 아직 연결하지 않았다.

수정 전16개 컴파일 기준과 비교한 관련 일반/race/gameplayer는 각각293개 통과·실패/skip0이며 studio vet도 통과했다. 반환 메시 배열 공유를 독립 리뷰에서 발견해 실제 실패를 보존한 뒤 분리했고 코드·기획 검토를 마쳤다. [대상 검증 원문·입력 해시·검토](verification/savegame-origin-20261203/summary.json)를 따른다. 제품 commit `8ec5f1f`의 [같은 소스 전체 CI](https://github.com/zxcv859500/vibereal/actions/runs/47011255512)에서 원격 Mac 패키징·CPU 인수와 실제 Windows x64 CPU 검사를 통과했다. Linux 일반/race는 각각 2,244개 통과·실패0·건너뜀4, gameplayer는 2,235개 통과·실패0·건너뜀8을 확인했다. vet·Node376개·Python68개도 통과했고 데이터 경쟁·timeout은 없었다. [최종 원로그·검증 기록](verification/savegame-origin-20261203/final-run.json)을 별도로 보존한다. 초안 [PR #2](https://github.com/zxcv859500/vibereal/pull/2)는 기존 PR #1 위에 이번 변경만 분리했다.

원본 artifact ZIP 네 개의 GitHub digest와 원로그를 확인하고 QA 패키지 680개 파일을 별도 경로에 복원했다. 원본 빌드 입력 642개의 내용 해시를 개발 소스와 대조했다. 새 출처 API의 직접 검사는 Linux 세 모드에서 수행했으며 Mac/Windows는 빌드·기존 선택 경로의 CPU 인수 범위다. Windows ARM64는 컴파일·정적 검사이며 GUI/GPU·전체 기기 인수와 구분한다.

다음 연결은 UI dispatch의 작성 screen/node 식별자 전달, 동적 생성 세대/삭제 참조와 호출·작업 상태, 확정 틱의 전체 checkpoint 및 새 VM 후보 복원이다. 작성 출처 표만으로 전체 저장/이어 하기를 완료 처리하지 않는다. 기존103개 상태와 GUI/GPU·지원 기기·공식 배포 인수는 유지한다.

### 후속 구현 · RUN-02 child response payload cap PR #265

Cloud Linux에서 editor와 packaged player 프로세스별 child engine 실행 수를 4→2로 낮춰 엔진 응답 한도 32 MiB×2의 64 MiB payload ceiling을 적용했다. 리뷰 head `51c5346305250924a0c48717983bb1c7476bd8f7`, squash merge `aa173ab1fcf75000a55fa7649a694711ce71b710`; 독립 code/evidence R1 무발견. 표적 Studio Go normal/race·vet·diff 통과 ([증거](verification/run02-job-result-buffer-cap-linux-20261213/summary.json)). Exact-head Actions run #317은 merge 시 `in_progress`, combined status context 0이며 수동 실행하지 않았다. 이것은 response payload 길이 상한이며 allocator/RSS·decoded result object·전체 HTML memory를 제한하지 않는다. local·remote branch를 정리했다. 다음은 HTML 결과 memory lifetime과 concurrent export budget이다.

## 직전 Cloud 작업 상태 · 2026-12-02

개발 원본은 `/workspace/vibereal/build/workspaces/game-ui`이고 최신 main `3ed447d`를 반영했다. 사용자 Mac 사본·파일·캐시 없이 Cloud에서 의존성을 확인하고, 최초 테스트 실패를 재현·수정한 뒤 콘텐츠 지문 v1 기반을 구현했다. 현재 제품 변경 commit은 `60c3863`이며 [최종 같은 소스 QA 실행](https://github.com/zxcv859500/vibereal/actions/runs/46801037430)의 네 작업이 모두 성공했다. Linux 일반/race 각각 통과2,184·실패0·건너뜀4, gameplayer 통과2,175·실패0·건너뜀8이며 vet·Node376개·Python68개도 통과했다. 데이터 경쟁·패키지 timeout은 없었다. [최종 실행·원로그·해시](verification/cloud-native-20261202/final-run.json)를 보존한다. Mac33개와 실제 CLI34건·출시 설정8건·스트림3건·UI13 거절3건, Windows x64 세이브172개·호스트3개 검사군·CLI33건·스트림3건이 통과했다. Windows ARM64는 컴파일·정적 검증 범위다.

같은 QA 패키지의677개 파일을 출처·권한·해시와 함께 Cloud의 별도 경로에 복원했고, 원본 빌드 입력639개의 내용 해시를 개발 소스와 대조했다. Go1.26.11·Node24.22.3·Python3.12.14를 사용한다. macOS SDK가 필요한 패키징은 GitHub-hosted macOS에서 수행하며 Linux 공통 개발이 사용자 Mac 경로에 의존하지 않는다.

중간 `8c8afc4` 실행은 Mac33개·Windows172개 및 실제 CPU 인수, Linux 일반2,095개·gameplayer2,086개가 통과했다. 새 제품 커밋을 검사하기 위해 race 진행 중 명시적으로 취소했으며 전체 성공으로 합산하지 않는다. [중간 실행의 상태·343개 원문·해시](verification/cloud-native-20261202/intermediate-run.json)를 첫 실패 실행과 구분해 보존한다.

다음 구현은 [검토한 출처 매핑 설계](PLAN-REVIEW.ko.md#다음-체크포인트-출처-매핑--2026년-12월-2일--설계-검토만-완료)에 따라 컴파일 결과와 작성 액터·프리팹·행동의 대응을 연결하는 것이다. 아직 호스트·슬롯·전체 체크포인트·실제 복원 연결은 없으며 PROJECT-04는 진행 중이다. 파일15/UI13 실행 제한, GUI/GPU·지원 기기 인수와 공식 배포 상태는 유지한다.

Linux에서 건너뛴4개는 Mac 전용 서명/아이콘 검사2개와 실제 자격 증명·설치된 Ollama 검사2개다. gameplayer의 추가4개 건너뜀은 해당 빌드의 배포/아카이브 검사 경계이며 일반/race·Mac 검사와 실제 CLI 인수 결과를 별도로 확인했다. 최초 실패를 숨기는 새 skip을 추가하지 않았다. 이전 수정본의 일반/gameplayer 검사 집합은 유지됐고 콘텐츠 지문89개가 모두 PASS로 추가됐다. 최종 마감의 후속 변경은 문서·근거만이며 제품 소스 검증 기준은 `60c3863`이다.

아래는 최초 인계부터 후속 수정까지의 시간순 기록이다. 당시의 실패·대기·미검증 문구는 각 기록 시점의 상태이며 현재 판단은 이 최신 절과 연결된 실행 근거를 따른다.

## Cloud 원로그 직접 확인 및 보존 · 2026-12-02

Cloud 작업에서 원로그·실행 명령·입력 SHA-256을 직접 대조했다. [검증 요약](verification/cloud-baseline-20261202/summary.json), [원로그 보관본](verification/cloud-baseline-20261202/evidence.tar.gz), [파일별 해시](verification/cloud-baseline-20261202/manifest.json), [보관본 SHA-256](verification/cloud-baseline-20261202/SHA256SUMS.txt)을 저장소에 보존한다. 보관본의 46개 파일을 다시 읽어 모든 내용 해시를 확인했다. 재생성 가능한 실행 파일은 제외했으며 그 해시는 원래 보고서에 남아 있다.

제품 검사 입력은 `a93b5e4`이며 `e68d8e8`과 `3ed447d`는 문서·인계 변경뿐이다. 최신 제품 코드·테스트·포함 리소스는 동일하다. 일반 검사는 통과 2,054·실패 23·건너뜀 10, gameplayer는 2,049·23·10이다. 최초 race의 편집기 패키지는 기본 10분 제한으로 중단되어 원로그를 보존하고 미완료 최상위 검사 202개를 네 묶음으로 이어 실행했다. `(패키지, 검사 이름)`으로 중복을 제거한 race 결과는 2,052·25·10이며 일반 검사 대비 누락·추가 검사는 없다. 수치는 부모·하위 검사를 포함한다. 데이터 경쟁 경고는 없지만 race 전체 통과가 아니다.

일반 검사 실패 23개는 최신 QA fixture 없이 구형 포함 템플릿을 읽은 세 검사군이다. macOS의 `engine.json` 및 Windows VERSIONINFO가 없고, 해당 바이너리 해시는 보관된 manifest와 일치한다. race의 두 추가 실패는 `TestAuthoringRuntimeContactOtherDropAndTaskCleanup`의 40초 제한과 `TestGameUIPreviewRealDesktopPipeOpenCommitUndo`의 초기 mesh 응답 15초 대기이며 둘 다 원래 조건의 단독 실행에서도 재현했다. 구체적인 이름·명령·진단은 위 보관본에 있으며 최초 실패를 후속 결과로 덮어쓰지 않는다.

Node 376개·Python 68개, 실제 Linux 호스트 파이프 3개 검사군, 세이브게임 일반/race/gameplayer 각각 175개, vet·Linux 빌드 및 세이브게임 Windows x64/ARM64 교차 컴파일은 통과했다. Windows 실제 실행이나 native GUI/GPU 성공으로 확대하지 않는다. 독립 검토자가 집계·누락 여부·실행 파일 해시·원로그 연결·OS 범위를 재확인했다.

이 직접 검증에서 정한 후속 작업은 같은 소스를 원격 macOS에서 빌드할 [Cloud 네이티브 QA 경로](CLOUD-NATIVE-QA.ko.md)와 두 race 대기의 원인 수정이었다. 기존 포함 파일·공식 배포물과 기대값을 임의로 바꾸지 않는다. 제품 개발은 이 Cloud 작업에서만 진행하며 로컬 Mac 사본을 다시 만들지 않는다.

## 대기 검사 수정과 원격 네이티브 QA 준비 · 2026-12-02

계측에서 실제 자식 프로세스의 준비·프레임 및 heartbeat가 계속 진행됨을 확인했다. Contact 검사는 준비 약21초 뒤 시뮬레이션에 약29초가 필요했는데 두 단계를 합친 40초로 제한하고 있었다. 초기 실제 프레임과 기존 동작 판정을 보존하면서 초기화 40초＋시뮬레이션 40초의 별도 제한으로 정정했다. 총 테스트 허용 시간이 늘어난 것이며 제품의 40초 job·20초 startup·10초 frame 제한을 바꾼 것은 아니다.

UI 검사는 실제 18~19초 걸리는 CPU mesh 응답을 15초에 요구했다. 명시적인 CPU 작업만 기존 job 40초＋write 5초에 맞추고, 일반·동기 거절 응답 15초와 종료 5초는 유지했다. heartbeat로 기한을 연장하지 않고 오류·막힌 쓰기를 실패로 처리하며, 프레임 대기는 유효한 현재 실행 frame만 인정한다. 이 예산은 해당 검사의 가용 job 슬롯 조건이며 큐 대기를 포함한 제품 성능 SLA가 아니다.

원래 두 검사의 일반/race, 대기 helper 회귀 각각12개와 studio vet가 통과했다. [수정·계측·검토 기록](verification/cloud-recovery-20261202/summary.json)과 [원로그/패치/프로파일](verification/cloud-recovery-20261202/targeted-evidence.tar.gz)을 보존한다. 독립 코드 검토에서 기능 판정·첫 프레임 보존·절대 기한·오류/종료 처리를 확인했다.

동시에 같은 PR head의 실제 helper·템플릿을 만드는 [원격 QA 워크플로](CLOUD-NATIVE-QA.ko.md)를 추가했다. 출처·변조·누락 경계 검사15개와 독립 리뷰를 통과했지만, 실제 macOS 패키징 및 종속 Linux/Windows 실행 결과가 나오기 전까지 네이티브 내보내기23개 실패의 해결이나 전체 검사 통과로 표시하지 않는다. PROJECT-04 전체 이어 하기 기능은 계속 진행 중이다.

## 실제 Cloud 패키지와 추가 PE 검사 수정 · 2026-12-02

[첫 원격 실행](https://github.com/zxcv859500/vibereal/actions/runs/46794814772)은 `c3e615f`를 GitHub-hosted macOS에서 받아 미배포 QA 1.18.1 build 20의 실제 helper·세 대상 템플릿·편집기를 만들고 정적 검증을 통과했다. 사용자 Mac 파일을 사용하지 않았다. 원본 포함 바이너리는 보존했으며, 출처·전체 파일·권한·해시를 확인한 별도 QA 사본에서 검사한다. 새 체크아웃의 구형 포함 템플릿을 그대로 사용하는 검사와 혼동하지 않는다.

기존 내보내기 실패23개는 실제 Mac에서 통과했고, 내려받은 같은 QA 사본의 Linux 일반·gameplayer·race도 각각23개 통과·건너뜀0이었다. Mac 실제 CLI34건·출시 설정8건·닫힌 스트림3건·UI13 실행 거절3건도 통과했다. 실제 Windows x64에서는 세이브172개·호스트 파이프·레벨·통신 오류 처리·CLI33건·닫힌 스트림3건을 통과했고 ARM64는 검사 바이너리 컴파일만 확인했다.

첫 Mac Go 검사는 실제 PE fixture가 활성화되면서 과거 엔진1.17.0/build18을 고정 기대하던 두 하위 검사와 부모가 실패했다. 원본 실패를 Linux에서도 재현하고, 합성 fixture의 고정 기대는 유지한 채 실제 PE는 변경 전 VERSIONINFO의 엔진 식별자 보존을 검사하도록 테스트 한 파일을 수정했다. 원본 QA 사본을 변경하지 않는 overlay에서 gamebundle 일반/race 각각239개·건너뜀0 및 vet를 통과했다. 요청한 QA 버전 자체의 일치는 별도 패키징 검증이 계속 확인한다. 독립 검토에서 기존 메타데이터·체크섬·섹션·아이콘 판정 보존과 원본/수정 입력 해시를 대조했다.

[원로그·입력·패키지 출처·수정 검토](verification/cloud-native-20261202/summary.json)와 [162개 근거 보관본](verification/cloud-native-20261202/evidence-v1.tar.gz)을 저장소에 보존한다. 이 대상 검사 직후에는 전체 CI와 수정본 원격 결과를 기다렸으며, 이후 결과는 아래 후속 기록으로 구분한다. 위 대상 통과를 전체 CI·GUI/GPU·공식 배포·전체 이어 하기 완료로 확대하지 않는다. 이후 PROJECT-04의 콘텐츠 지문 구현을 시작하며 파일15/UI13 실행 제한은 유지한다.

## 첫 전체 CI 결과와 콘텐츠 지문 v1 · 2026-12-02

첫 동일 소스 QA의 전체 Linux 검사는 일반/race 각각 통과2,092·실패3·건너뜀4, gameplayer2,083·3·8이었다. 실패는 모두 위에서 재현·수정한 실제 PE의 과거 버전 기대이며, 최초 네이티브23개와 race 대기2개는 재발하지 않았다. 데이터 경쟁·패키지 timeout 경고도 없고 vet·Node376개·Python68개가 통과했다. [43개 원로그·집계·해시](verification/cloud-native-20261202/linux-first-run.json)를 추가 보존한다. 이 실패 실행을 전체 성공으로 바꾸지 않는다. PE 수정 commit `8c8afc4`의 원격 Mac 패키징·Go·실제 CPU 인수는 이후 모두 통과했다.

PROJECT-04 다음 기반인 콘텐츠 지문 v1을 구현했다. 검증된 전체 제작 문서에서 표시/편집 설정과 실제 콘텐츠를 분리하고 원본 스키마·배열 순서·숫자 토큰을 보존하는 순수 함수다. 일반/race/gameplayer 각각89개와 studio vet, 독립 코드·기획·원로그 검토를 통과했다. [검증 요약](verification/savegame-content-20261202/summary.json), [21개 원로그·입력·패치](verification/savegame-content-20261202/fingerprint-evidence.tar.gz), [개발 계약](SAVEGAME-CONTRACT.ko.md#콘텐츠-지문-v1)을 따른다. 호스트·슬롯·체크포인트·실제 복원 연결과 파일15/UI13 실행 허용은 아직 없으며 최종 변경의 통합 CI는 별도로 확인한다.

## 사용자가 전달한 결과

- 작업 위치: `/workspace/vibereal/build/workspaces/game-ui`.
- 체크아웃: `main@e68d8e8`. 지정 문서를 읽고 최신 소스를 반영했으며 작업 트리는 깨끗하다고 보고했다.
- 로컬 Mac 파일 없이 공통 코드 개발이 가능하다.
- 통과: Go 1.26.11 설치, 의존성 검증, `go vet`, Linux 빌드, Node 376개, Python 68개, 실제 호스트 파이프 검사.
- 세이브게임: 일반·race 각각175개 통과. Windows x64·ARM64 교차 컴파일 통과.
- 실패: 구형 네이티브 템플릿으로 일반·gameplayer 검사 각각23개 실패. 분할 race는 전체 범위를 확인했으며, 대기 시간 관련 실패2개도 단독 재현돼 총25개 실패. 수치는 하위 테스트를 포함한다.
- Linux 환경은 네이티브 편집기 화면을 지원하지 않는다. 전체 패키징 및 GUI/GPU 검증에는 별도 macOS·Windows 환경이 필요하다.

## 최초 인계 당시 판단과 후속 계획

이 결과로 Cloud에서 소스를 가져와 공통 개발과 검사를 재개할 수 있음이 확인됐다. 모든 제품 검사가 통과했다는 의미는 아니다. 사용자 목표인 로컬 사본 없는 개발을 위해, 원격 소스와 과거 보관본을 재검증하고 아직 원격에 없는 로컬 감사 자료·Git 메타데이터를 보충 보관한 다음 로컬 프로젝트 파일을 제거한다. 실제 제거 결과는 비공개 보관 release ID `465639751`의 후속 기록으로 남긴다. Codex의 기존 작업 위치를 위해 빈 `/Users/jonadan/Projects/vibereal` 디렉터리만 유지하며, 소스·Git·실행 파일·캐시·검증 자료는 그 안에 남기지 않는다.

이후 제품 개발은 확인된 Cloud 작업에서만 이어간다. 이 로컬 대화에서 저장소를 다시 복제하거나 빌드·테스트 캐시를 자동 생성하지 않는다. 환경 인수 당시 소스는 `e68d8e8`이며 후속 커밋은 이 인계 문서와 지침만 변경한다. Cloud에서는 최신 문서 커밋을 fast-forward로 반영하고 제품 코드가 그대로인지 확인한다.

Cloud 작업에서는 먼저 원로그·실패 테스트 이름·실행 명령·입력 SHA를 저장소나 비공개 검증 자료에 남긴다. 현재 실패 원인은 전달된 보고의 진단이며 이 문서 작성자가 독립 재현한 진단은 아니다.

1. 구형 포함 helper·게임 템플릿과 최신 소스 사이의 버전 차이를 확인하고, macOS·Windows 빌드 환경에서 같은 소스의 새 패키지를 만든다. 기존 실패를 숨기거나 기대값을 낮춰 통과시키지 않는다.
2. 대기 시간 관련 두 실패를 각각 원래 재현 절차로 조사·수정하고 같은 절차로 다시 검사한다.
3. 일반·gameplayer·분할 race의 실패 항목을 재검사하고 기획·코드 리뷰 기록을 갱신한다. Windows 교차 컴파일 성공을 실제 Windows 실행 성공으로 처리하지 않는다.
4. 전체 엔진 체크포인트, 플레이어·템플릿 저장/복원, 네이티브 설정·슬롯 화면 및 지원 기기 인수는 기존 로드맵에서 계속 진행한다. 세이브 저장소 검사175개 통과만으로 전체 이어 하기 기능을 완료 처리하지 않는다.

## 최초 인계 문서의 검토 범위

이번 변경은 환경 인수 상태·사용자 전달 검사 결과·로컬 자료 보존 계획의 문서화다. 제품 코드와 포함 실행 파일을 변경하지 않았으며 로컬에서 새 빌드나 테스트 캐시를 만들지 않았다. 독립 검토는 전달 결과와 직접 검증 근거의 구분, 파일 보존 범위, 실패 상태·플랫폼 제약·후속 검증의 일관성을 확인한다.
