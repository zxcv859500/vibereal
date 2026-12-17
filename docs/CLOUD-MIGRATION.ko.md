# 클라우드 이전 및 저장 공간 정리

> **후속 행동 상태 재개(F1):** Cloud 개발본에 실제 행동 캡처→값을 보존하는 ASCII 형식→새 행동 실행기 준비를 연결했다. [최신 인계](CLOUD-HANDOFF.ko.md#후속-구현--행동-상태-캡처와-새-vm-재개f1)에서 실제 Goja와 통과한 대상 회귀, 대기 중인 전체 원격 CI를 구분한다. 전체 simulation·physics·UI와 표시 전환, checkpoint IPC·슬롯·앱 종료 후 재개·플랫폼 인수는 남아 있으며 전체 목표는 ACTIVE다.

> **후속 방문 이력 연결:** 실제 UI/비 UI 포털 왕복과 capture 입력 경계·오류 처리를 검증했다. [최신 인계](CLOUD-HANDOFF.ko.md#후속-구현--방문-간-생성-이력과-실제-포털-왕복)에 대상 회귀·이전 PR7/8/9의 정확한 소스 CI와 남은 전체 상태·VM·슬롯을 구분한다. 전체 목표는 ACTIVE다.

> **후속 원본 컴파일 연결:** 선택한 한 레벨의 실제 컴파일에서 identity·선언 입력을 함께 준비한다. [최신 인계](CLOUD-HANDOFF.ko.md#후속-구현--원본-컴파일과-기준-자료)에 대상 Go·실제 두 레벨 helper 검증과 미완료 방문 이력·전체 상태·VM·슬롯을 구분한다. Node471개는 이전 PR8 근거이며 이번에 다시 실행하지 않았다. 이전 PR6 `787f4f5`의 전체 CI·패키지 대응은 그 소스만의 별도 마감이다. 전체 목표는 계속 진행한다.

> **후속 변수 값 검증:** 한 world/program의 변수 목록·값 타입과 객체 참조를 준비하는 내부 후보 API를 추가했다. [최신 인계](CLOUD-HANDOFF.ko.md#직전-구현--변수-값과-참조-후보)에 검사와 남은 전체 상태·VM·슬롯 연결을 구분한다. 이전 `d49acb5`의 전체 CI도 원로그·소스·패키지 대응을 확인했다.

> **후속 지속 주소 검증:** 삭제된 프로그램의 변수·신호 연결을 원본 선언과 대조하는 내부 후보 API를 추가했다. [최신 인계](CLOUD-HANDOFF.ko.md#직전-구현--지속-변수신호-주소-후보)에 검증과 남은 값·전체 상태·VM·슬롯 연결을 구분한다. 이전 `224a118`의 전체 CI도 통과했다.

2026-12-02. 사용자는 로컬 프로젝트 사본 없이 클라우드에서 개발하기를 요청했고, 새 GitHub 비공개 저장소 사용을 선택했다.

저장소: https://github.com/zxcv859500/vibereal (비공개).

> **후속 raw identity 연결:** Cloud에서 program/raw 생성 이력을 검증된 후보로 준비하는 v2를 추가했다. [최신 인계](CLOUD-HANDOFF.ko.md#직전-구현--raw-identity와-생성-이력-후보)에 대상 검사와 남은 typed 상태·VM·슬롯을 구분한다. 이전 `9611df3`의 전체 CI도 통과했고 근거를 보존했다.

> **후속 생성 이력 연결:** Cloud에서 실제 성공 생성의 프로그램/raw 출처를 원자적 실행 경로에 연결하고 삭제 뒤에도 보존했다. [최신 인계](CLOUD-HANDOFF.ko.md#직전-구현--실제-생성-이력)는 검증 범위와 방문 간 전달·전체 저장/복원 등 후속 작업을 구분한다.

> **후속 객체 참조 검증:** Cloud 개발본에서 프로그램 생성 세대·삭제 참조의 내부 후보 검증을 추가했다. [최신 인계](CLOUD-HANDOFF.ko.md#직전-구현--객체-세대와-삭제-참조-후보)에 실제 생성 이력·전체 저장/복원·슬롯과 남은 전체 작업을 구분한다.

> **후속 실행 위치 연결:** Cloud 개발본에서 UI 실행 출처·호출 위치를 보존하는 다음 세이브게임 단계를 구현했다. [최신 인계](CLOUD-HANDOFF.ko.md#직전-구현--실행-출처와-호출-위치)에서 대상 검증과 원격 전체 CI를 구분한다. 전체 저장·복원과 남은 로드맵은 계속 진행 중이다.

> **2026-12-03 후속 개발:** 원본 지문·컴파일 결과와 작성 출처 대응을 묶는 세이브게임 기반을 추가하고 관련 일반/race/gameplayer 각293개·vet·독립 리뷰를 통과했다. 새 제품 `8ec5f1f`의 원격 Mac 패키징·Windows CPU·Linux 전체 회귀도 통과했으며, 원로그와 남은 연결은 [최신 Cloud 인계](CLOUD-HANDOFF.ko.md#최신-cloud-작업-상태--2026-12-03)를 따른다.

> **12월2일 이전 후 상태:** Cloud에서 의존성·원로그를 직접 확인하고 최초 실패 수정과 콘텐츠 지문 v1을 구현했다. 같은 소스의 원격 Mac 패키징·CPU 인수와 실제 Windows x64 검사가 통과했으며 같은 제품 commit `60c3863`의 최종 Linux 일반·gameplayer·race·vet·Node·Python 통합 검사도 통과했다. GUI/GPU·지원 기기 인수와 전체 이어 하기는 계속 남아 있다. 당시 검증은 [12월2일 Cloud 인계](CLOUD-HANDOFF.ko.md#직전-cloud-작업-상태--2026-12-02)에 보존한다. 아래 로컬 정리·이전 당시 기록은 과거 근거로 보존한다.

## 현재 개발 원본

- 최신 제품 소스는 저장소 루트다. 이전 `build/workspaces/game-ui`는 2026-12-07 루트 전환 전에 사용한 개발 경로이며 새 작업용 복사본으로 유지하지 않는다. 전환은 최신 제품 디렉터리와 종속 파일을 루트로 승격하고, 루트에만 있던 예제와 문서·과거 QA 기록은 보존한다.
- 전체 기획·진행·리뷰: 루트 `docs/ROADMAP.ko.md`, `REMAINING-WORK.ko.md`, `CODE-REVIEW.ko.md`, `PLAN-REVIEW.ko.md`.
- 최신 개발은 세이브게임이다. 프로젝트 식별자·파일15·호스트 설정 및 저장/재열기·Undo 연결은 대상 일반/race 검사 각각 295개와 vet를 통과했다.
- 최초 로컬 이전 당시에는 영속 슬롯 저장소 수정 후 전체 성공 검증을 아직 실행하지 않았다. `build/qa-savegame-storage-20261202-v1/store/findings-red-v1`의 실패 근거를 보존한다. 당시 `store/run-v1`은 준비만 했고 `run-v2` 성공 보고서는 없다. 이후 사용자가 전달한 Cloud 일반/race 각175개 통과는 [별도 인계 기록](CLOUD-HANDOFF.ko.md)으로 구분하며 과거 실패 기록을 덮어쓰지 않는다.
- 포함 helper·게임 템플릿과 공식 배포본은 최신 개발 소스와 다른 버전이다. 원격 업로드를 새 제품 배포나 세이브게임 기능 완료로 해석하지 않는다.

## 원격 보관과 개발 환경

Git에는 루트 제품 소스, 문서, 테스트, 예제 프로젝트와 빌드에 필요한 포함 리소스를 보관한다. 루트 `build`는 과거 QA 자료를 보존하며 `.gitignore`에서 기본 제외한다. 제품 테스트가 쓰는 `build/qa-prefab-workshop` fixture만 명시적으로 포함한다.

과거 QA 원본·로그·빌드 결과·공식 배포물은 별도 비공개 보관본으로 이전했다. 원래 파일·상대경로·권한을 표준 tar로 보존하고 zstd 장거리 압축으로 반복 자료의 크기를 줄였다. 내부 파일 SHA-256과 업로드 파일 SHA-256을 각각 확인했다. [비공개 Releases 목록](https://github.com/zxcv859500/vibereal/releases)의 **Workspace preservation archive — 2026-12-02** 초안이며, release ID는 `465639751`, 설정한 tag는 `workspace-archive-20261202`다. 초안의 웹 주소는 편집 때 바뀔 수 있으므로 목록 또는 ID로 찾는다. 제품 출시가 아닌 자료 보관본이다.

과거 QA 링크가 로컬이나 새 체크아웃에서 열리지 않으면 이 보관본을 원래 경로로 복원한다. 세 파트의 총 크기는 4,277,222,666바이트다. 별도 디렉터리에 세 파트와 `ARCHIVE-SHA256SUMS.txt`를 내려받고, bash에서 다음과 같이 새 빈 경로에 복원한다. zstd의 512MiB 창을 처리할 메모리가 필요하다.

```bash
set -euo pipefail
shasum -a 256 -c ARCHIVE-SHA256SUMS.txt
mkdir restored-vibereal
cat vibereal-local-archive.tar.zst.part000 vibereal-local-archive.tar.zst.part001 vibereal-local-archive.tar.zst.part002 | zstd -d --long=29 | tar -xpf - -C restored-vibereal
```

기존 프로젝트 위에 덮어쓰지 않는다. 과거 QA의 절대경로 및 절대 심볼릭 링크18개는 당시 근거를 보존하므로 다른 머신의 실행 경로로 바로 사용하지 않는다. Finder 확장 속성과 ACL은 이 소스·QA 보관 범위에 포함하지 않는다.

### 2026-12-17 원시 검증 로그 분리

`main@b9aed072c361fca2bedaf928ad2670bcb8dfac3a`에서 직접 파일 2,155개(114,584,671바이트)와 검증 증거 번들 35개(원본 합계 20,754,283바이트)를 권한 `0700`인 Cloud 작업 공간의 비공개 백업으로 보존했다. 백업 파일은 `/workspace/.private-vibereal-verification-archive-20261217/vibereal-verification-raw-20261217.tar.zst`이며 SHA-256은 `6f296509cedbdd94d8a59e1f4169b86174bba9e9e266aa2517ad341f97203e96`다. GitHub 비공개 Draft Release 자산 업로드는 `uploads.github.com`에서 HTTP 401로 거부되어 초안은 제거했다. 따라서 이 백업은 현재 Cloud 작업 공간에 보관되고, 이전 `.log`와 번들 원본은 요청대로 과거 Git 커밋에도 남아 있다.

파일별 원래 상대 경로·크기·권한·SHA-256과 번들 안의 로그 경로·SHA-256은 [보관 manifest](../verification/log-archive-cleanup-20261217/manifest.json)에 있다. 최초 정제 당시에는 요약, 명령, 입력 자료와 정규 파일 3,065개 및 디렉터리 항목 1개를 번들에 남겼고 보존 파일의 SHA를 원본과 대조했다. 후속 `.pprof` 정리 뒤 현재 보존 수는 정리 요약의 최신 총계를 따른다. 검증과 미검증 범위는 같은 디렉터리의 `summary.json`에 기록한다. 복원 전용 빈 디렉터리에 아래처럼 압축을 풀면 파일은 `payload/` 아래 원래 저장소 상대 경로로 나온다.

```sh
zstd -t /workspace/.private-vibereal-verification-archive-20261217/vibereal-verification-raw-20261217.tar.zst
mkdir -m 700 /workspace/restore-vibereal-verification-logs
zstd -dc /workspace/.private-vibereal-verification-archive-20261217/vibereal-verification-raw-20261217.tar.zst \
  | tar -xpf - -C /workspace/restore-vibereal-verification-logs
```

기존 프로젝트에 직접 덮어쓰지 않는다. 먼저 `ARCHIVE-MANIFEST.json`과 Git의 `manifest.json`에 따라 SHA-256을 확인한 뒤 필요한 상대 경로만 복사한다. 백업은 현재 Cloud 작업 공간 밖의 원격 보관 자산이 아니므로 해당 환경을 폐기하기 전에 별도 비공개 보관소로 복사해야 한다.

`main@54dd160598f3105e72f502386d7e0608f0f8961a` 재감사에서 Git 추적 원시 출력은 0개였다. 작업 트리에 남아 있던 추가 `build/` 로그 20개(2,963바이트)는 별도 경로 보존 추가분 `/workspace/.private-vibereal-verification-archive-20261217/vibereal-verification-worktree-logs-20261217.tar.zst`에 SHA-256 `6df9c9f45d9c2a292c9a202f38e1c81cf4e8a7fb705b74a1c579867a3b26fb99`로 백업했다. 권한 `0700` 디렉터리·`0600` 파일을 확인하고 빈 디렉터리에 20개 모두 복원해 각 파일의 해시와 크기를 대조한 뒤 작업 트리 원본을 제거했다. 압축 묶음 안에서는 Go 진단 원시 출력 `race/diagnostic-profiles-v2/19783.top.txt`와 `19797.top.txt`(합계 4,685바이트)를 추가 발견해 정제했다. 원본 `targeted-evidence.tar.gz`는 이전 비공개 아카이브에 보관되어 있으며, 정제 후 남은 16개 파일의 SHA-256이 원본과 일치한다. 최신 main의 증거 묶음 35개(33 tar.gz, 2 zip)는 원시 로그·테스트 출력이 없고, 정제 묶음 전체 크기는 11,889,289바이트다. 제품 자산 `internal/gamebundle/assets/macos-universal.zip`은 보존했다. 현재 main 기준 재감사와 추가분 파일별 해시는 [summary](../verification/log-archive-cleanup-20261217/summary.json)와 [manifest](../verification/log-archive-cleanup-20261217/manifest.json)에 기록한다. 추가분 복원 명령은 다음과 같다.

```sh
zstd -t /workspace/.private-vibereal-verification-archive-20261217/vibereal-verification-worktree-logs-20261217.tar.zst
mkdir -m 700 /workspace/restore-vibereal-worktree-logs
zstd -dc /workspace/.private-vibereal-verification-archive-20261217/vibereal-verification-worktree-logs-20261217.tar.zst \
  | tar -xpf - -C /workspace/restore-vibereal-worktree-logs
```

`main@750c28c6ecfae7c9cdbe38383fc55ecf79360b58`에서 PR #332 검증 후 추가 생성된 무시 대상 원본 로그 2개(173,513바이트)를 별도 비공개 아카이브 `/workspace/.private-vibereal-verification-archive-20261217/phys03-compound-ramp-step-down-worktree-logs-20261217.tar.zst`로 보존했다. 아카이브는 42,920바이트, SHA-256 `d41bdb452963b6fc57e108661ac8254610a4b8c87e2b963f3031eff2321a7e80`, 권한 `0600`이고 상위 보관 디렉터리는 `0700`이다. 새 빈 디렉터리에 복원하여 두 파일의 원래 상대 경로·크기·권한·SHA-256을 대조한 뒤 작업 트리 원본을 제거했다. 파일별 해시, 명령, 결과와 복원 절차는 [후속 정리 기록](../verification/log-archive-cleanup-20261217/phys03-compound-ramp-step-down-addendum.json)에 있다.

```sh
zstd -t /workspace/.private-vibereal-verification-archive-20261217/phys03-compound-ramp-step-down-worktree-logs-20261217.tar.zst
mkdir -m 700 /workspace/restore-vibereal-compound-ramp-logs
zstd -dc /workspace/.private-vibereal-verification-archive-20261217/phys03-compound-ramp-step-down-worktree-logs-20261217.tar.zst \
  | tar -xpf - -C /workspace/restore-vibereal-compound-ramp-logs
```

최신 main의 추적 원시 출력은 0개였고, 이 추가 로그도 복원 검증 후 제거했다. 기존 PHYS-03 실행에서 별도 보존한 로그 5개(53,727바이트)와 앞선 재감사 로그 20개(2,963바이트)를 합치면 후속 작업 트리 정리는 27개(230,203바이트)다. 최초 정리의 추적 파일 2,155개(114,584,671바이트)와는 별도 집계한다. 최초 번들 검사에서는 중첩 원시 출력 3,642개(116,485,500바이트)로 집계했다. 이후 `.pprof` 2개를 추가 발견해 후속 문단에서 따로 백업·제거했으며, 최종 번들 정리 총계는 3,644개(116,532,769바이트)다. 모든 결과와 집계는 [최신 정리 요약](../verification/log-archive-cleanup-20261217/summary.json)에 기록한다. 이 추가 백업은 현재 Cloud 작업 공간 밖의 원격 저장소가 아니므로, 해당 환경을 폐기하기 전에 다른 비공개 보관소로 복사해야 한다.

`main@abc0b4351d1a621f3a3e7b76658e02cdb94022be` 추가 감사에서는 `verification/build01-windows-helper-compile-linux-20261211/compiled-outputs.txt`(427바이트)를 산출물 인벤토리 텍스트로 확인했다. 보고서 내용은 같은 작업의 `summary.json.generatedOutputHashes`에 이미 있으므로, 원본 텍스트를 별도 비공개 아카이브 `/workspace/.private-vibereal-verification-archive-20261217/build01-windows-helper-compile-outputs-addendum.tar.zst`(690바이트, SHA-256 `aabc569b940138b2509ddbb322e9b95345c4f946c211460fb2572eb95939ab74`)에 저장하고 새 빈 경로 복원·SHA 검증 후 작업 트리와 추적 대상에서 제거했다.

PR #338의 증거 재리뷰에서는 `docs/verification/cloud-recovery-20261202/targeted-evidence.tar.gz` 안의 Go 진단 원시 `.pprof` 2개(47,269바이트)가 남은 것을 찾았다. 원본과 해시가 같은 두 항목을 `/workspace/.private-vibereal-verification-archive-20261217/cloud-recovery-diagnostic-profiles-pprof-addendum.tar.zst`(47,944바이트, SHA-256 `50a8b3d0f885fd32ecab36dba128bacc324c49beb9635b6b715161bd3c1ca44c`)에 상대 경로·권한과 함께 따로 백업·복원 검증하고, 추적 번들에서는 제거했다. 정제 번들은 33,077바이트, SHA-256 `80e15f61458573f9ed3f7b390a1a4848aaec6bb2cf8e617320ec7b43b93340b0`이며 나머지 14개 파일 해시는 보존됐다. 최신 총계는 번들 내부 원시 출력 3,644개 제거, 보존 파일 3,063개와 디렉터리 1개다. 세부 파일 해시·권한, 두 백업의 복원 명령, 집계는 [후속 출력 정리 기록](../verification/log-archive-cleanup-20261217/late-generated-output-addendum.json)과 [요약](../verification/log-archive-cleanup-20261217/summary.json)에 있다. `.gitignore`는 해당 산출물 목록과 검증 폴더의 `.tar`, `.tgz`, `.tar.zst`, JUnit·coverage·profile 계열 출력도 제외한다. 과거 커밋 이력은 다시 쓰지 않았다.

이 정리 변경은 [PR #333](https://github.com/zxcv859500/vibereal/pull/333)에서 독립 코드·증거 리뷰를 거쳐 `2026-12-17T10:40:29Z`에 squash-merge했다. merge commit은 `ac569eda0ed0382eb2ce1b59d057af68f4741a62`이고, 리뷰·검증 범위 및 Actions의 미완료 상태는 같은 디렉터리의 `summary.json`에 마감 기록했다. 최종 확인 시 run #633은 `pending`, combined status는 0개였다. run을 기다리거나 재실행하지 않았고 로컬 검증을 GitHub check로 표시하지 않았다. 로컬·원격 작업 브랜치는 병합 뒤 삭제했다.

이 대화는 로컬 정리 담당이며 Cloud 실행 도구를 제공하지 않는다. 사용자는 별도 Linux Cloud 작업에서 `main@e68d8e8` 체크아웃과 공통 코드 개발·검사 재개가 가능하다고 보고했다. [Cloud 인계 기록](CLOUD-HANDOFF.ko.md)에 통과 범위와 남은 실패를 구분한다. 원격 소스·보관본 및 보충 감사 자료를 최종 검증한 뒤 로컬 프로젝트 파일을 제거한다. 실제 삭제 완료 여부는 비공개 보관 release ID `465639751`의 후속 제거 기록을 따른다.

새 환경에서는 루트 `AGENTS.md`와 이 파일을 읽고 저장소 루트에서 의존성·테스트를 확인하며 개발한다. 기존 QA 기록의 `/Users/...` 절대경로와 이전 개발 경로는 과거 실행 근거이므로 고치지 않는다. 새 검증 스크립트와 결과 메타데이터에는 저장소 루트를 사용한다.

macOS AppKit·Metal·Apple SDK 작업에는 macOS 빌드 환경이 필요하다. Windows 네이티브 창과 DirectX의 실제 실행 검증에는 Windows 환경이 필요하다. 사용자가 보고한 현재 Cloud는 Linux이고 네이티브 편집기 화면을 지원하지 않는다. 공통 코드 검사와 Windows 교차 컴파일을 이 두 플랫폼의 실제 GUI/GPU 검증 완료로 취급하지 않는다.

Codex Cloud의 실행 파일 보존은 영구 저장소를 대신하지 않는다. 중요한 변경은 저장소에 커밋하고 푸시한다. [공식 Cloud 안내](https://help.openai.com/en/articles/20001545-using-codex-cloud)의 VM 상태 보존과 소스 관리 안내를 따른다.

## Cloud에서 이어서 시작하기

1. 새 대화의 **Work in / This computer → Cloud → Default environment**를 선택한다.
2. `https://github.com/zxcv859500/vibereal`을 가져오고 루트 `AGENTS.md`와 이 문서를 읽도록 요청한다. GitHub 접근이 거절되면 연결에서 새 비공개 저장소 접근을 허용한다.
3. 저장소 루트에서 Go 1.26 이상과 모듈 의존성을 확인하고, [최신 Cloud 인계 기록](CLOUD-HANDOFF.ko.md)의 직접 검증 범위와 남은 작업에서 이어간다. 최초 store·일반/race·네이티브 검사 결과와 후속 수정 검증을 구분하며, 전체 엔진 체크포인트·네이티브 슬롯 화면은 별도 구현 과제다.
4. 재사용 환경은 **Settings → Codex Cloud → Environments → Create environment**에서 같은 저장소를 선택하고 설정 검증 후 Publish한다.

[공식 환경 설정 안내](https://learn.chatgpt.com/docs/environments/cloud-environments). 현재 대화의 파일이 새 Cloud 작업에 자동 복사되는 것으로 간주하지 않는다. 저장소 및 이 보관본이 인계 원본이다.

## 용량 정리 결과

Go의 README 서명과 해시 버킷 구조를 확인한 캐시 17곳, 12,326,256KiB(약 11.76GiB)를 삭제했다. 삭제 직전 실행 중인 Go/컴파일러가 없음을 확인했다. Go 1.26.5의 실행 파일 캐시 디렉터리는 설치된 Go 소스 `cmd/go/internal/cache/cache.go`의 형식과 대조했다.

첫 캐시 정리에서 나머지 81,026개 파일의 크기·권한·수정 시각이 동일하고, 보호 대상40개 파일의 SHA-256이 동일함을 확인했다. 이어 원격 보관본에 있는 과거 파일79,559개(24,651,487,095바이트)를 SHA로 다시 대조하고 301개 과거 경로를 로컬에서 제거했다. 그 뒤 보존 소스1,069개의 SHA·권한 및 보호40개 파일 SHA가 동일했다. 업로드용 임시 압축 파트도 원격 검증 후 제거했다. 같은 캐시를 다시 만드는 빌드·테스트는 이번 정리 중 실행하지 않았다. [검증 결과](CLOUD-MIGRATION-VERIFICATION.json)에 기록한다.

## 최초 이전 당시 리뷰와 인수 기록

독립 검토자 `ui_windows_designer`가 캐시 식별, 경로 포함 관계, 심볼릭 링크 배제, 소스·근거 보존, 최신 개발본의 Git 누락 위험과 클라우드 이전 기획을 검토했다. 발견 사항은 최신 개발본의 ignore 예외와 원격 보관/실행 상태 구분에 반영했다.

- 소스 업로드 및 원격 파일집합·내용 검증: 완료. 첫 커밋 `a93b5e4f0e2e60d9ad7c543e2297890ce2cae0fd`의 1,069개 파일을 원격 tarball에서 검증했다. 이후 문서 마감 커밋은 별도 검증 결과로 추적한다.
- 과거 자료 보관본 업로드 및 원격 무결성 검증: 완료. 내부89,671항목을 읽어 검증하고 GitHub 서버의 자산11개 SHA-256·크기와 일치함을 확인했다.
- Cloud에서 최신 개발본 체크아웃·공통 개발 재개: 사용자 전달 보고로 확인. 세이브 일반/race 각175개 등은 통과했고, 전체 일반·gameplayer 각23개 및 race25개 실패가 남아 있다. [인계 기록](CLOUD-HANDOFF.ko.md)을 따른다.
- macOS/Windows 원격 빌드·실기기/GPU: 미검증.
- 로컬 프로젝트 파일 삭제: Cloud 개발 재개 보고를 받았으며 원격 사본·보충 자료 최종 검증 후 진행. 빈 작업 디렉터리만 유지한다. 제거 완료 증빙은 비공개 release ID `465639751`의 `local-removal-receipt.json`으로 남긴다.

제품 기능 코드나 공식 배포물을 이번 정리로 수정하지 않았으므로 새 배포물 일치 검증은 실행하지 않았다. 기존 소스·배포물 해시를 보존했다.
