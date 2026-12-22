# Docker Linux 회귀 실행

저장소 루트에서 아래 명령을 실행하면 최신 제품 소스를 읽기 전용으로 연결하고, 제품 소스·테스트 입력만 컨테이너 안 임시 사본으로 복사해 Linux CPU 회귀를 실행한다. 과거 QA 자료와 `docs/` 전체는 임시 사본에 포함하지 않는다.

```sh
./ci/docker/run-linux.sh
```

Go 일반·`gameplayer`·race·vet, Linux 편집기 빌드와 실제 headless 호스트 파이프의 행동/포탈 예산 검사, Node 테스트, `.github/scripts/native_qa.py`가 관리하는 Python 픽스처/계약 테스트 10개와 Docker profiler 자체의 단위 검사를 실행한다. 이미지 빌드 전에 호스트에서 tree 출처 검사 3개와 Alpine APK lock 검사 7개도 실행한다. 기본 이미지는 Go 1.26.11·Python 3.12 Alpine base digest와 direct APK 패키지를 고정한다. `alpine-apk-index.lock.json`이 Alpine 3.24 main 저장소 인덱스의 SHA-256을 `aarch64`, `armhf`, `armv7`, `ppc64le`, `riscv64`, `s390x`, `x86`, `x86_64`별로 잠그고, 설치기는 지문이 맞을 때만 `build-base=0.5-r4`, `ca-certificates=20261020-r0`, `nodejs=24.24.0-r0`를 설치한다. 저장소 인덱스가 바뀌면 이미지를 계속 빌드하지 않고 lock 갱신을 요구한다. 호스트에는 Bash·Git·Python 3·Docker와 증거 파일 저장 공간만 필요하다. 기본 모드는 Go toolchain을 이미지에 포함하며 로컬 Mac SDK/파일은 사용하지 않는다. 실행 로그·명령 결과·테스트 입력 파일 SHA-256은 기본적으로 `docs/verification/docker-linux-ci-<UTC timestamp>/`에 보관한다. Go JSON 테스트 로그가 있으면 package 및 상위 테스트별 소요시간을 `go-test-duration-profile.json`에도 기록한다. 다른 빈 증거 폴더를 지정할 수도 있다.

### Alpine APK 잠금 갱신

새 Alpine 3.24 main 인덱스로 바꿀 때는 `alpine-apk-index.lock.json`의 각 `apk --print-arch` 이름에 맞춰 `APKINDEX.tar.gz`를 내려받고 SHA-256을 갱신한다. 같은 인덱스에서 `build-base`, `ca-certificates`, `nodejs`의 정확한 APK 버전도 확인해 lock의 `packages` 값을 맞춘다. 저장소 인덱스 지문이 바뀌어도 기존 lock을 자동으로 교체하지 않는다. 변경 전후로 아래 검사를 실행하고, 저장소 안 Docker 빌드 여유 공간을 확인한 뒤 `VIBEREAL_DOCKER_REFRESH=1 ./ci/docker/run-linux.sh`로 실제 이미지를 다시 만든다.

```sh
python3 -B ci/docker/test_apk_lock.py -v
docker build --check --file ci/docker/Dockerfile ci/docker
docker build --check --file ci/docker/Dockerfile.host-go ci/docker
```

```sh
./ci/docker/run-linux.sh /path/to/empty/evidence-directory
```

GitHub Actions의 macOS `native-macos` job이 만든 `native-package` artifact는 체크아웃이 깨끗하고 artifact commit의 Git object가 로컬 이력에 있을 때 Docker 실행기에 전달할 수 있다. 실행기는 현재 HEAD와 artifact commit의 Git tree를 비교해 같을 때만 허용하며, `bundle-manifest.json`과 `native-package.tar.gz`의 provenance도 `native_qa.restore_package`로 검증한다. 테스트는 검증된 패키지의 `source-copy`에서 실행하고 입력 출처를 다시 확인한다. 따라서 병합 commit과 그 부모 PR head의 소스 tree가 같으면 commit SHA가 서로 달라도 사용할 수 있다.

```sh
VIBEREAL_DOCKER_NATIVE_ARTIFACTS=/path/to/native-package-download \
  ./ci/docker/run-linux.sh /path/to/empty/evidence-directory
```

다운로드 디렉터리는 저장소 바깥에 두고, `.github/workflows/cloud-native-qa.yml`의 `actions/download-artifact` 출력처럼 manifest와 tar 파일을 직접 포함해야 한다. Docker는 Mac/Xcode 빌드를 수행하지 않으며 이 경로는 사용자 Mac 파일을 사용하지 않는다. 현재 artifact 없이 실행한 Go normal/gameplayer는 오래된 Mac/Windows 템플릿 검사에서 각각 26개 assertion으로 실패했다. PR #11의 성공 workflow가 만든 428MB native package는 merge commit `a284ac5`와 source tree가 같으므로, 깨끗한 merge checkout에 PR head commit object까지 있으면 새 tree 검증 경로로 사용할 수 있다. 현재 작업 트리는 미커밋 변경을 포함해 여전히 사용할 수 없다. [artifact와 tree 일치 확인](../../docs/verification/docker-linux-ci-host-go-20261204/artifact-availability.json).

컨테이너 이미지는 호스트 Docker 저장소를 사용한다. 빌드 캐시·모듈·임시 작업 디렉터리는 Docker VFS 디스크 사용량을 줄이도록 컨테이너의 `/tmp` tmpfs에 둔다. 기본 tmpfs 한도는 8 GiB이며 메모리가 적은 호스트에서는 낮춰 설정한다. 기본 모드는 호스트 Go 설치를 사용하지 않는다. 저공간 모드는 Go 설치 경로를 읽기 전용으로 마운트한다. 두 모드 모두 로컬 Mac SDK와 사용자 Mac 앱 파일을 사용하지 않는다.

```sh
VIBEREAL_DOCKER_TMPFS_SIZE=4g ./ci/docker/run-linux.sh
```

기본 이미지의 Go toolchain을 저장하기 어려우면 이미지가 더 작은 host-Go 모드를 선택할 수 있다. Linux `amd64` 호스트에 Go 1.26.11이 필요하며 toolchain 경로를 read-only로 마운트한다. Go 실행 파일은 컨테이너에서 실행되고 캐시와 module 다운로드는 컨테이너 tmpfs에 남는다. 이 모드는 Mac 파일이나 SDK에는 의존하지 않는다. VFS는 컨테이너 root layer도 저장해야 하므로 이미지 빌드 공간만으로 충분하지 않다. 2026-12-05에는 1.3 GiB 여유에서 host-Go 컨테이너 전체 회귀가 통과했다. 실행 출처 JSON에 사용 모드와 버전을 기록한다.

```sh
VIBEREAL_DOCKER_HOST_GO=1 ./ci/docker/run-linux.sh
```

VFS 저장 공간이 너무 작아 Alpine host-Go 이미지도 저장할 수 없으면 `VIBEREAL_DOCKER_HOST_TOOLS=1`을 사용한다. `scratch` 이미지는 도구를 포함하지 않으며 호스트의 Go 1.26.11·Python 3.12·Node 24.22.3·gcc·g++·Git 경로를 컨테이너에 읽기 전용으로 마운트한다. 소스와 임시 작업은 격리된 컨테이너의 `/tmp`에서 실행한다. Python/Node는 `/usr` 또는 `/opt` 아래에 있어야 한다. 재사용 가능한 Linux Go 캐시는 별도 경로로 마운트할 수 있다.

```sh
VIBEREAL_DOCKER_HOST_TOOLS=1 \
VIBEREAL_DOCKER_TMPFS_SIZE=1536m \
VIBEREAL_DOCKER_GOCACHE=/dev/shm/vibereal-docker-go-cache \
  ./ci/docker/run-linux.sh /path/to/empty/evidence-directory
```

`VIBEREAL_DOCKER_GOCACHE`는 보존되는 공유 빌드 캐시다. 다른 테스트 프로세스와 동시에 써도 Go 캐시 자체는 동시 접근을 지원하지만, 공간을 고려해 보관하고 작업이 끝났다는 이유만으로 지우지 않는다. 이 모드는 이미지의 OS 사용자 공간을 제공하지 않으므로, 호스트 툴체인 경로만 컨테이너 안에서 실행된다. 로컬 Mac 파일·SDK는 사용하지 않는다.

이 저공간 모드는 rootless Docker에서 컨테이너 UID 0으로 실행한다. rootless user namespace의 UID 0은 Docker를 시작한 호스트 사용자에 매핑된다. 컨테이너 루트 파일시스템은 읽기 전용이고, 제품 소스와 툴체인도 읽기 전용으로 연결한다. Python은 해당 인터프리터의 runtime prefix만, Node는 해당 설치 디렉터리만 원래 경로에 연결한다. `/opt` 전체는 연결하지 않는다. 호스트 gcc·g++·c++·Git과 Git exec 경로가 컨테이너에서 마운트되는 `/usr` 또는 `/bin` 밖이면 실행 전에 거부한다. C++ alias가 `/etc/alternatives`를 사용하는 호스트에서는 그 디렉터리도 읽기 전용으로 연결한다. 매 실행 전 경로·버전·컴파일·Git source identity와 read-only mount를 scratch 컨테이너에서 검사하고 `host-tools-runtime-smoke.log`에 결과를 기록한다. 쓰기 가능한 경로는 증거 디렉터리, tmpfs `/tmp`, 지정한 Go 캐시뿐이다. 출처 JSON에는 Go·Python·Node·gcc·g++·c++·Git 버전과 해석 경로를 남긴다.

테스트는 Linux CPU 검사이며 Mac 앱 패키징·서명·GUI/GPU와 실제 Windows 실행을 검사하지 않는다. 테스트하지 않은 패키지의 Mac 산출물 provenance도 확인하지 않는다.

Docker는 격리된 실행 환경이다. PR 이벤트를 구독하거나 GitHub에 체크 상태를 게시하지 않으므로, 자동 실행에는 Docker 호스트와 별도 CI 서비스·스케줄러가 필요하다. 이 명령을 GitHub Actions 안에서 실행해도 Actions artifact 저장량은 계속 사용한다. Actions 밖의 별도 호스트에서 실행하고 결과를 그 호스트에 보관하면 Actions artifact 사용을 피할 수 있다.

체크아웃 소스에 들어 있는 플랫폼 템플릿은 최신 네이티브 QA 패키지와 다를 수 있다. 2026-12-04 실행은 Linux 빌드와 행동/포탈 파이프가 통과했지만 Go normal/gameplayer가 오래된 Mac/Windows 템플릿 검사에서 실패했다. 같은 최신 소스의 2026-12-05 Docker host-Go 재실행은 전체 23개 명령이 2,181.878초에 통과했다. [명령·출처·압축 로그](../../docs/verification/docker-linux-ci-qa02-20261205/summary.json). Mac/Windows package blob에 결합된 네 검사를 명시 제외했으므로 실제 앱 패키징이나 플랫폼 GUI/GPU 검증으로 취급하지 않는다. 이 Docker 실행기는 사용자 Mac의 파일/SDK에는 의존하지 않지만, 단독 실행으로 Mac/Windows 산출물을 생성하지도 않는다.

HTTPS 프록시가 사설 CA를 요구하면 PEM CA 파일 경로를 빌드와 테스트 실행에 전달한다. 파일은 저장소에 복사하지 않고 이미지에도 남기지 않는다.

```sh
VIBEREAL_DOCKER_CA=/path/to/proxy-ca.pem ./ci/docker/run-linux.sh
```

현재 고정한 Python 및 Go base digest와 APK pin으로 이미지를 강제로 다시 만들 때는 `VIBEREAL_DOCKER_REFRESH=1`을 지정한다. 도구 버전을 올릴 때는 Dockerfile의 base digest와 APK 버전을 함께 갱신한다.

```sh
VIBEREAL_DOCKER_REFRESH=1 ./ci/docker/run-linux.sh
```

## Docker 공간이 부족할 때 호스트 실행

Docker VFS 공간이 부족해 컨테이너를 만들 수 없으면 같은 Linux 회귀 명령을 호스트에서 실행할 수 있다. 최신 제품 소스를 `/dev/shm`에 복사하고 Go build/module cache와 임시파일을 tmpfs에 두므로 로컬 Mac SDK·앱 파일은 사용하지 않는다. 호스트에는 저장소가 요구하는 Go와 Python·Node가 설치되어야 한다.

```sh
./ci/docker/run-local-linux.sh /path/to/empty/evidence-directory
```

반복 실행에서 Go 빌드 캐시를 재사용하려면 Linux tmpfs 경로를 지정한다. 캐시 디렉터리는 보존되므로 공간을 확인하고, 다른 실행이 동시에 쓰지 않게 한다.

```sh
VIBEREAL_LOCAL_CI_GOCACHE=/dev/shm/vibereal-go-cache \
  ./ci/docker/run-local-linux.sh /path/to/empty/evidence-directory
```

이 대체 경로도 Linux CPU 검사만 수행한다. Mac/Windows package, GUI/GPU와 실제 장치 검증은 별도다.
