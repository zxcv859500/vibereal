# 프로젝트 루트 의존성과 라이선스

기준은 저장소 루트의 현재 개발 소스다. 공식 1.13 배포물, 플랫폼별 빌드 산출물과 다를 수 있다. 아래 목록은 현재 소스 import와 내장 vendor 자산을 기준으로 하며, 법률 자문이나 배포 승인으로 간주하지 않는다.

## 컴파일된 Go 모듈

`go.mod`의 직접·간접 요구 모듈과 현재 `go list -deps`에서 실제 컴파일 import에 나타난 모듈이다.

| 모듈 | 고정 버전 | 구분 | 라이선스 | 포함 위치 |
| --- | --- | --- | --- | --- |
| `github.com/dop251/goja` | `v0.0.0-20261110204830-f493a2b600d6` | 직접 | MIT | `go.mod`, `go.sum`, `web/licenses.txt` |
| `golang.org/x/text` | `v0.43.0` | 직접 | BSD 3-Clause | `go.mod`, `go.sum`, `web/licenses.txt` |
| `github.com/dlclark/regexp2/v2` | `v2.11.0` | 간접·컴파일 import | MIT | `go.mod`, `go.sum`, `web/licenses.txt` |
| `github.com/go-sourcemap/sourcemap` | `v2.1.3+incompatible` | 간접·컴파일 import | BSD 3-Clause | `go.mod`, `go.sum`, `web/licenses.txt` |
| `github.com/google/pprof` | `v0.0.0-20230207041349-798e818bf904` | 간접·컴파일 import | Apache-2.0 | `go.mod`, `go.sum`, `web/licenses.txt` |

Go 언어 모듈 최소값은 `go.mod`의 1.26.0이다. CI는 Go 1.26.11을 사용한다. Goja 및 그 전이 의존성의 일부 upstream 테스트·도구 모듈도 전체 module graph에는 있지만 현재 프로젝트 소스의 `go list -deps` import에는 없다. 현재 제품 링크 목록과 graph-only 모듈을 혼동하지 않는다. `go.sum`은 관련 모듈 버전의 checksum을 고정한다.

## Vendored 런타임·네이티브 자산

| 구성 요소 | 버전/출처 | 라이선스 | 위치 |
| --- | --- | --- | --- |
| Three.js | r159 | MIT | `web/vendor/three.min.js`, `web/vendor/three-LICENSE.txt` |
| Cannon.js | 0.6.2 | MIT | `web/vendor/cannon.min.js`, `web/vendor/cannon-LICENSE.txt` |
| Sokol | commit `93aa187b5d387cc24b7290b3ca3f13f61e139e7c` | zlib/libpng license | `native/vendor/`, `native/vendor/LICENSE` |
| nlohmann/json | 3.12.0 | MIT | `native/desktop/windows/vendor/json.hpp`, `json-LICENSE.MIT` |
| LodePNG | 20261102, source commit `7b2893e35891c0c85bee5595caafaf3c2044b409` | zlib/libpng license | `native/desktop/shared/vendor/lodepng/` |
| Nanum Gothic | 포함 글꼴 | SIL Open Font License 1.1 | `native/desktop/windows/vendor/nanumgothic/` |

`web/licenses.txt`는 위 구성 요소 외에 Go runtime, Goja 관련 코드 조각과 각자의 저작권·라이선스 전문을 포함하는 제품 공지 파일이다. 패키징할 때 요약표로 이 파일을 대체하지 않는다.

## 테스트·빌드 도구

- **Python:** 84개 프로젝트 Python 파일을 정적으로 검사했다. 표준 라이브러리와 저장소 내부 모듈 외의 외부 import는 발견하지 못했다. `requirements.txt`, `pyproject.toml`, `Pipfile`은 없다. CI는 Python 3.12를 사용한다.
- **Node.js:** 기본 `node:test` 회귀는 Node 내장 모듈과 저장소 파일을 사용한다. `package.json`/`package-lock.json`은 선택 브라우저 검사 전용 개발 manifest이며 Playwright와 `playwright-core`를 1.65.2로 고정한다. Node 엔진 범위는 `>=20`이다. GitHub Actions Linux와 저공간 host-tools 모드는 Node 24.22.3을 사용하며, Docker Alpine 이미지의 `nodejs` APK는 저장소에서 유지 중인 24.24.0-r0으로 고정한다. GitHub Windows QA에는 Node 테스트 단계가 없다. 선택 검사 `tests/browser.cjs`를 실행하려면 `npm ci` 뒤 `npm run browser:install`로 고정 Playwright revision의 Chromium을 별도로 내려받고, 실행 중인 앱의 `VIBEREAL_INSTANCE`를 지정한다. 일반 Node 회귀는 Playwright나 Chromium을 요구하지 않는다.
- **C++:** 네이티브 소스와 공유 모델 검사는 C++17을 사용한다. macOS 패키징에는 Xcode/Apple SDK가 필요하며 현재 Actions workflow는 Xcode 16.4를 선택한다. Windows 산출물 교차 빌드에는 `LLVM_MINGW_BIN`으로 LLVM-MinGW 경로를 제공한다. Windows의 실제 D3D11/Win32 실행은 Windows 호스트 검사가 별도다.
- **Docker Linux 검사:** `ci/docker/Dockerfile`은 Go 1.26.11과 Python 3.12 Alpine base image를 digest로 고정한다. `alpine-apk-index.lock.json`은 Alpine 3.24 main APKINDEX의 architecture별 SHA-256과 `build-base=0.5-r4`, `ca-certificates=20261020-r0`, `nodejs=24.24.0-r0`를 함께 고정한다. 설치기는 하나의 repository index만 허용하고 지문을 확인한 뒤 APK를 설치하므로 전이 의존성 선택도 그 인덱스 내용으로 제한된다. 지문이 달라지면 패키지 설치 전에 실패하며 명시적으로 lock을 갱신해야 한다. `Dockerfile.host-go` 모드는 Linux `amd64`의 Go 1.26.11을 read-only로 마운트해 이미지 크기를 줄이지만, Docker VFS에 컨테이너 root layer를 만들 공간은 여전히 필요하다. Playwright/Chromium은 기본 이미지와 CI에 포함되지 않으며 선택 브라우저 검사에서만 설치한다.

## 확인 기록

2026-12-04에 `go mod verify`가 `all modules verified`로 통과했다. `npm ci --dry-run`은 고정한 두 패키지의 lock 해석을 통과했고, `npm test`는 Node 496개 통과·실패0·skip0으로 끝났다. 컴파일 import 목록은 `go list -deps`로, Python/Node 외부 import 목록은 소스 정적 검사로 만들었다. Docker 직접 APK 버전은 Alpine v3.24 main 인덱스와 일치했다. Go toolchain을 host mount하는 저공간 이미지도 BuildKit secret으로 프록시 CA를 전달해 빌드했고, Python Alpine 컨테이너에서 Go 1.26.11 linux/amd64 read-only mount를 확인했다. 전체 runner 컨테이너 생성은 남은 VFS 공간 부족으로 차단되어 full suite는 실행하지 않았다. 소스·라이선스 입력 지문과 전체 출력은 [검증 요약](../../../../docs/verification/dependency-inventory-20261204/summary.json)에 기록했다. 선택 브라우저 검사와 Mac/Windows 네이티브 빌드는 실행하지 않았다.
