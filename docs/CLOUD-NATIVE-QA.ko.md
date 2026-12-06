# Cloud 네이티브 QA

이 경로는 사용자 Mac에 소스나 캐시를 만들지 않고 최신 개발본의 실제 helper·게임 템플릿·편집기를 검증한다. 공식 배포를 바꾸거나 게시하지 않는다. 개발 원본은 계속 `build/workspaces/game-ui`이며, 포함된 구형 바이너리를 새 버전으로 표시하는 방식은 사용하지 않는다.

## 입력과 실행 위치

`.github/workflows/cloud-native-qa.yml`은 PR의 정확한 head commit을 체크아웃한다. 빌드·검사 드라이버는 `.github/scripts/native_qa.py`다. 새 워크플로의 첫 실행은 PR 이벤트로 시작하며, 기본 브랜치에 등록된 뒤에는 `workflow_dispatch`도 사용할 수 있다. PR의 문서 후속 커밋은 가벼운 변경 검사에서 직전 head와 새 head를 직접 비교한다. 변경이 루트 `docs/` 또는 최신 개발본 `docs/`에만 있다는 사실을 확인한 경우에만 긴 네이티브 작업을 생략한다. 최초 PR·수동 실행·제품/QA/리소스 변경·비교 실패는 검사하며 명시적인 실행 취소는 존중한다. 문서만 바뀐 경우 마지막 제품 변경 commit의 실행 결과와 해시를 참조한다.

- GitHub-hosted `macos-15`: Xcode 16.4와 해당 macOS SDK 15.5, Go 1.26.11, SHA-256으로 고정한 LLVM-MinGW 20261117을 사용한다. 실제 도구 경로·버전은 패키징 로그에 남긴다.
- `ubuntu-24.04`: 같은 패키지를 검증한 뒤 일반·gameplayer·race·vet, Node 전체와 Python 계약 검사를 실행한다.
- `windows-2022`: 새 x64 편집기의 파이프·CLI와 세이브 저장소를 실제 Windows에서 실행한다. ARM64는 컴파일·정적 범위이며 ARM64 실행 성공을 뜻하지 않는다.

## Docker 기반 Linux CI 대안

현재 CI는 Azure Pipelines가 아니라 `.github/workflows/cloud-native-qa.yml`의 GitHub Actions다. Linux Go/Node/Python 회귀를 담는 Docker 실행기 [`ci/docker/`](../ci/docker/README.ko.md)를 추가했다. Python 3.12 및 Go 1.26.11 이미지 digest를 고정하며 모든 테스트 도구를 컨테이너 안에서 제공한다. 저장소 개발본은 컨테이너에서 읽기 전용이고 검사는 임시 사본에서 실행한다.

저장 공간을 줄이기 위한 package 1일·Mac/Linux/Windows 증거 3일 보관 설정은 [PR #12](https://github.com/zxcv859500/vibereal/pull/12)에 있다. 아직 main에 반영되지 않았고, 해당 PR run 47356965030은 GitHub artifact quota 초과로 Mac package와 증거 업로드가 거절되어 Linux/Windows 검사도 실행하지 못했다. GitHub는 삭제 후 사용량을 6~12시간 간격으로 다시 계산한다고 로그에 안내했다. 설정은 반영 뒤의 새 업로드에만 적용되며 기존 artifact를 소급 변경하거나 삭제하지 않는다. 2026-12-04 목록은 56개·14.84GB였고, retention 설정만으로는 현재 사용량이 즉시 줄지 않는다. [저장량 감사](verification/actions-storage-20261204/summary.json), [PR run 로그](https://github.com/zxcv859500/vibereal/actions/runs/47356965030).

현재 workspace에서 실행한 결과는 도구 확인·모듈 검증·Linux 편집기 빌드와 행동/포탈 파이프(118.5초)가 통과했다. `go-normal` 및 `go-gameplayer`는 각각 26개 플랫폼 fixture assertion에서 실패했다. 체크아웃의 macOS 템플릿 ZIP에는 현재 release 검사에 필요한 `Contents/Resources/engine.json`이 없고, 압축 해제한 Windows 템플릿은 VERSIONINFO 크기 검사를 만족하지 않는다. 전체 Docker 시도는 13분 14초였고 race 단계는 283.9초 뒤 중단했으므로 이 시도는 성공한 전체 회귀가 아니다. [Docker 결과·로그](verification/docker-linux-ci-host-go-20261204/summary.json). JSON 로그를 분해하면 정상 Go 실행의 `internal/studio`는 322개 실행 테스트(319 pass·3 fail)와 5개 skip에 97.0초를 썼고, 가장 긴 단일 테스트는 12.5초였다. 전체 실행기는 normal·gameplayer·race를 차례로 반복하고 race 계측도 별도로 적용한다. 따라서 지연은 단일 테스트 하나보다 실제 host/UI/Goja 통합 검사의 누적과 여러 실행 모드에 따른다. [테스트 시간 분석](verification/docker-linux-test-duration-20261204/summary.json), [Go 로그 프로파일](verification/docker-linux-ci-host-go-20261204/go-test-duration-profile.json). Docker 실행기는 `VIBEREAL_DOCKER_NATIVE_ARTIFACTS`로 검증된 native QA artifact를 받아 provenance를 확인하고 그 패키지 `source-copy`에서 실행한다. PR #11 head `8e926ba`의 성공 artifact는 merge commit `a284ac5`와 Git tree가 같다. Docker 입력 gate를 commit SHA 일치에서 로컬 Git 이력의 tree 일치 검사로 넓혀 이 패키지를 깨끗한 merge checkout에서 허용하도록 바꿨다. 현재 작업 트리는 미커밋 변경을 포함하므로 아직 이 artifact를 사용할 수 없다. 이전 `8ec5f1f` artifact도 다른 tree다. [artifact·tree 비교](verification/docker-linux-ci-host-go-20261204/artifact-availability.json). 전체 원격 workflow는 먼저 macOS/Xcode에서 같은 commit의 실제 helper·템플릿·편집기를 빌드하고, 그 결과 패키지를 Linux와 Windows 작업으로 전달한다. Linux Docker는 이 패키지 생성이나 Windows 실제 프로세스 검사를 대체하지 않으며 Docker Desktop의 Mac Linux container도 macOS 실행기가 아니다.

자동 PR 실행을 위해서는 지속 실행 호스트가 따로 필요하다. 기존 GitHub Actions를 제어면으로 유지하면서 self-hosted Linux runner에서 Docker 실행기를 호출하면 hosted Linux runner와 binary artifact 보관을 줄일 수 있다. Actions 밖으로 완전히 옮기려면 GitHub webhook 또는 polling controller, commit-status 게시 권한, 지속 Linux 호스트가 필요하다. 두 방식 모두 Docker 자체가 PR trigger·scheduler·결과 저장소를 제공하지는 않는다. 현재 repository workflow는 self-hosted runner를 사용하도록 설정되지 않았고, 이 Cloud workspace에는 상시 runner host나 webhook endpoint가 없다.

Codex 자동화 도구의 설명은 GitHub webhook event를 지원한다고 안내하지만, 현재 호출 가능한 도구 목록에는 필수 `discover_webhook_schema`가 없고 자동화 생성/수정 입력에도 `triggers` 필드가 없다. 따라서 이 세션에서 `workflow_run` 완료 webhook을 등록할 수 없다. 기존 `Vibereal CI 마감` 1회성 작업은 PR #2 확인용으로 중지돼 있어 재사용하지 않는다. PR #12의 run 47356965030은 이미 artifact quota로 실패 종료됐다. 외부 polling watcher는 결과 JSON을 반환할 수 있지만 현재 대화를 다시 시작하지 않으며, 주기 실행을 새로 설정하면 완료 이벤트가 아니라 반복 조회가 된다. [완료 트리거 조사](verification/ci-trigger-20261204/summary.json).

현재 workflow는 Mac 패키지를 Linux/Windows job으로 전달하는 artifact와 각 OS의 실행 근거를 GitHub에 보관한다. Linux-only Docker CI 결과를 외부 호스트에 남기면 그 Linux artifact 사용은 피할 수 있다. 전체 Mac/Linux/Windows 검증을 옮기려면 실제 Mac/Xcode 및 Windows agent, commit/해시가 붙은 패키지를 전달할 공유 저장 경로도 마련해야 한다. Hosted GitHub Actions 안에서 Docker를 실행하거나 결과 artifact를 업로드하면 Actions 저장량 절감은 되지 않는다.

미배포 QA 식별자는 **1.18.1 build 20**이다. 각 실행의 정확한 commit·입력 해시·산출물 해시를 함께 사용한다. 이 숫자가 공식 제품 출시나 모든 지원 기기 인수를 뜻하지 않는다.

## 패키징과 출처 검증

macOS 작업은 기존 `tools/package_release.py`를 호출해 새 출력 경로의 `source-copy`에서만 viewer·helper·세 대상 게임 템플릿·편집기를 생성한다. 원본 체크아웃은 변경하지 않는다. 하나의 패키징 캐시를 후속 Go 검사와 공유하고, 캐시·임시 파일·중간 object 파일은 업로드하지 않는다.

`READY_STATIC_VERIFIED`, 모든 패키징 단계, 원본 불변, 생성이 허용된 파일 집합과 해시를 확인한 **뒤에만** 실제 템플릿으로 QA fixture 다섯 개를 준비한다. Mac ZIP은 그대로 복사하고 Windows EXE는 검증된 gzip에서 풀며, 원본·변환·결과 SHA-256과 크기를 연결한다. fixture의 누락·추가·다른 대상과의 교체는 거절한다. 원본 소스·구형 바이너리나 검사의 기대값을 변경하지 않는다.

패키지와 manifest는 실행 권한을 보존하는 tar로 전달한다. 수신 작업은 commit, 압축 파일 해시, 모든 상대경로·파일 집합·권한·내용 및 패키징/fixture 출처를 다시 확인한다. Windows에서는 tar의 POSIX 권한을 기록으로 검증하고 실제 파일 내용 해시는 별도로 대조한다.

새 `source-copy`는 현재 템플릿을 실제로 내장하므로 제품의 템플릿 호환 검사도 실행할 수 있다. 과거 개발 트리의 구형 포함 파일을 그대로 두고 QA fixture만 사용하는 회귀와 구분한다. GitHub artifact를 다운로드해 Cloud에서 다시 검사할 때도 새 상태 경로와 해당 artifact의 정확한 commit을 지정한다. 기존 개발 디렉터리 위에 풀지 않는다.

## 검사와 실패 기록

macOS에서는 기존 실패 세 검사군, Mac 서명 검사, 실제 CLI·출시 설정·게임 UI 실행 거절 검사를 실행한다. Linux 전체 Go 검사에는 패키지별 관리 제한 `-timeout=45m`을 명시한다. 이는 최초 전체 race의 기본 10분 종료로 범위가 누락되는 문제를 피하기 위한 실행기 제한이며, 제품·테스트 내부의 작업 및 프로토콜 제한이나 동작 판정은 변경하지 않는다.

각 명령의 인수·작업 경로·필요한 환경 설정·종료 코드·소요 시간과 stdout/stderr 원문을 보존한다. 성공·실패 모두 증거 artifact를 업로드하며, 패키지 생성이 검증되면 이후 Mac 실행 검사가 실패해도 Linux/Windows 검사로 원인을 나누어 확인한다. 기존 실패는 삭제하거나 재실행 성공으로 덮어쓰지 않는다.

GitHub Actions artifact에는 보존 기한이 있다. 입력 코드와 검사 도구는 Git에 남기고, 중요한 실행 결과·해시·검토는 저장소 문서나 비공개 보관본에 별도로 남긴다. fixture/보관 처리에 사용하는 합성 자료 회귀 15개는 CI 도구의 경계 검사이며 실제 네이티브 빌드 성공 근거로 사용하지 않는다.

## 최종 같은 소스 통합 검사 · 2026-12-02

제품 commit `60c3863`의 [최종 원격 실행](https://github.com/zxcv859500/vibereal/actions/runs/46801037430)이 성공했다. Linux 일반/race 각각 통과2,184·실패0·건너뜀4, gameplayer 통과2,175·실패0·건너뜀8이며 vet·Node376개·Python68개도 통과했다. 실제 Mac33개·CLI34건·출시 설정8건·스트림3건·UI13 거절3건과 Windows x64 세이브172개·호스트3개 검사군·CLI33건·스트림3건을 통과했다. Windows ARM64는 컴파일·정적 범위다. [최종 실행·원로그·해시](verification/cloud-native-20261202/final-run.json)를 보존한다.

최신 QA 패키지677개 파일을 Cloud의 빈 경로에 복원·검증하고 원래 빌드 입력639개 내용 해시가 제품 개발본과 일치함을 확인했다. 작업4개의 완료·성공과 artifact4개의 실행/커밋·원ZIP 크기/SHA를 대조했다. Git 보관본에는 원문·집계·출처·검증 스크립트를 넣고 큰 실행 ZIP은 artifact의 digest로 연결한다. artifact 만료 후에는 같은 제품 commit과 고정 도구로 다시 패키징하며, 재빌드 바이트가 과거 산출물과 동일하다고 가정하지 않는다.

[중간 수정본 실행](verification/cloud-native-20261202/intermediate-run.json)은 Mac/Windows 및 Linux 일반/gameplayer까지 통과한 뒤 최신 제품 실행으로 대체하려고 race를 취소했다. 중간 race를 성공으로 계산하지 않는다. 아래 최초 실패 기록과 모든 결과를 구분하며, 최종 문서 후속 커밋은 마지막 제품 commit의 이 검증을 참조한다.

## 확인된 첫 실행과 Cloud 재검사

[첫 실행](https://github.com/zxcv859500/vibereal/actions/runs/46794814772)의 `c3e615f` 패키지는 원격 macOS 빌드·정적 검증과 실제 Mac CLI·Windows x64 CPU 인수를 통과했다. 기존 내보내기23개도 같은 패키지의 Linux 일반/gameplayer/race에서 각각 통과했다. 실제 PE fixture의 과거 버전 고정 기대3개는 별도로 재현·수정했으며 대상 일반/race239개씩·vet를 통과했다. [원본 실행과 수정 범위](verification/cloud-native-20261202/summary.json)를 확인한다. 첫 전체 Linux CI의 실패는 PE 기대값3개뿐이었고 [원로그와 집계](verification/cloud-native-20261202/linux-first-run.json)를 보존했다. 이 수정본의 두 번째 Mac 원격 검사는 모두 통과했으며 이후 제품 변경은 그 commit의 CI로 다시 확인한다.

원격 artifact를 받은 뒤에는 ZIP 내부의 `native-package.tar.gz`와 `bundle-manifest.json`을 함께 보존하고, `native_qa.restore_package`로 새 빈 경로에 복원·검증한다. 정확한 artifact commit을 사용하고 검증 실패를 무시하지 않는다. 기존 Cloud 머신의 추가 회귀는 복원된 `source-copy`에서 공용 Go 캐시를 사용한다. 이 세션은 그 방식으로 원본 패키지를 변경하지 않고 검사했으며 원로그에 명령과 해시를 남겼다. CI 작업별 캐시는 서로 다른 runner 머신 안에서만 공유된다.

GitHub plugin의 artifact 다운로드와 반환된 HTTPS 파일을 사용해 Cloud에 저장하고 GitHub의 ZIP digest를 대조했다. 이 환경의 `gh api` 직접 다운로드는 Azure 리디렉션에서403이 발생했으므로 성공한 plugin 경로와 실패 경로를 구분해 기록한다. 파일 URL의 서명 query는 근거에 남기지 않는다.

## 검증 경계

이 워크플로는 GUI/GPU, 모든 지원 장치·최소 OS, Apple 공증, Windows 게시자 서명, 실제 AI 제공자 또는 공식 배포 완료를 보장하지 않는다. 원격 실행 결과가 확보되기 전에는 워크플로 준비와 실제 빌드·검사 통과를 구분해 기록한다. 파일15 저장 설정·슬롯 저장소·전체 이어 하기 기능의 상태는 기존 `SAVEGAME-CONTRACT.ko.md`와 로드맵을 따른다.
