# Vibereal Studio

> 이 디렉터리가 최신 개발 원본이다. 소스와 과거 검증 자료의 비공개 원격 보관, 로컬 용량 정리 결과와 Cloud 작업 시작 방법은 [클라우드 이전 안내](../../../docs/CLOUD-MIGRATION.ko.md)를 따른다. 아래의 과거 QA 자료 링크는 보관본을 원래 경로로 복원해야 열 수 있다.

> 최신 개발은 **세이브게임·이어 하기**다. 영구 ID·컨테이너에 이어 파일15·호스트 설정 명령·저장/재열기·Undo·ID 유지를 연결하고 대상 일반/race295개씩·vet를 통과했다. 영속 슬롯 저장소를 구현 중이다. 파일15는 현재 편집·저장만 가능하며 실제 슬롯 저장/이어하기·전체 체크포인트·플레이어/템플릿·네이티브 화면과 실기기 인수는 [개발 계약](docs/SAVEGAME-CONTRACT.ko.md)과 [로드맵](docs/ROADMAP.ko.md)에서 추적한다.

> 앞선 개발은 **게임 출시 이름·버전·빌드·PNG 아이콘**이다. 저장/Undo·양쪽 네이티브 폼·Windows 표시 정보·선택적 HTML을 연결했다. 새 계약4의 미배포 QA1.18.0 build19는 전체 빌드·정적 검사와 실제 세 대상12개 산출물·Mac 게임 CPU 검사를 통과했다. 전체 gameplayer1715개·같은 소스의 분할 race1725개·vet를 통과했다. 최초 race의 공간 부족 실패와 분할 후속 결과는 로드맵에 함께 보존한다. [출시 설정 계약](docs/GAME-RELEASE-CONTRACT.ko.md)과 [남은 연결](../../../docs/REMAINING-WORK.ko.md#출시-설정의-남은-연결)에서 실기기·배포 인수를 구분한다. 프로젝트13 실행 제한과 공식 배포·기존 포함 파일은 유지한다.

> 아래의 기존 배포물·예제·과거 QA 링크는 **원본 저장소의 공식 1.13 자료와 당시 검증 기록**으로 연결된다. 새 1.18 QA 후보나 출시 설정 지원 자료와 구별해서 읽는다.

> 앞선 개발은 **프로젝트 파일의 명령행 일괄 내보내기와 엔진 버전 정보 동기화**다. `--export-native --project FILE --target TARGET --output NEW_DIRECTORY`의 소스 구현과 새 QA 패키지의 실제 CLI·출력 오류·기존 게임 CPU 검증을 마쳤다. 공식 배포나 프로젝트13 UI 게임 지원 완료를 뜻하지 않으며 실제 Windows 셸·GUI/GPU·지원 기기 인수는 남아 있다. [명령행 개발 계약](docs/NATIVE-EXPORT-CLI.ko.md)과 [로드맵](docs/ROADMAP.ko.md)의 첫 회귀 실패/재실행 및 검증 범위를 함께 확인한다.

> 앞선 개발은 **UI 패키징 계약·플레이어 조기 거절·네이티브 화면 검사 경로**다. 별도 QA 사본에서 새 helper·세 대상 게임 템플릿·편집기를 빌드하고 소스/산출물 독립 리뷰, 기존 게임 내보내기·Mac CPU 실행, 프로젝트13 거절과 전체 분할 race 1,343개·vet를 확인했다. 실제 창/GPU·제공자·지원 기기 인수와 공개 배포는 남아 있으며 프로젝트13 플레이/내보내기 제한을 유지한다. 이 개발 원본의 포함 helper/템플릿은 보존된 구형 파일이고 새 패키지는 QA 사본에만 있다. [남은 전체 작업](../../../docs/REMAINING-WORK.ko.md)과 [UI 계약](docs/GAME-UI-CONTRACT.ko.md)을 따른다.

> 앞선 개발은 **버튼 동작 작성·자연어 UI 변경**이다. Mac/Windows의 구조화된 행동 폼과 적용 레벨별 공개 문맥, UI2 초안·미리보기·저장·영수증, OpenAI/Ollama의 화면·요소·버튼 변경을 연결했다. Windows 보조 상태 문구도 실제 세계/UI 표시 완료에 맞추는 소스를 연결했다. 아래 기록은 앞선 단계의 기록이다.

> 앞선 객체 수명 단계의 기록: 이 분리 개발 소스는 **공개 행동 7·프로젝트/장면 12의 제작·프리팹 컴파일을 개발 중**이다. 엔진/작업 통신 5, 내부 컴파일 자료 1/2, UI 통신 1을 사용하며 UI 필수 기능은 scene.v12·behavior.v7이다. 기존 형식의 의미는 보존한다. 공식 1.13 helper·엔진 3 게임 템플릿은 갱신하지 않아 새 소스와 일치하지 않는다. [공개 제작 계약](docs/LIFECYCLE-CONTRACT.ko.md#여섯-번째-구현-공개-제작-형식과-프리팹-컴파일)에 기본값·한도·형식·검증 경계를 기록한다. 아래 기존 배포 기록을 새 GPU·게임 내보내기 성공으로 해석하지 않는다.

한국어로 장면과 게임 규칙을 설명하고 곧바로 플레이하는 데스크톱 3D 게임 제작 도구다. 한 게임 프로젝트에 여러 레벨을 만들고 관문으로 연결할 수 있다. 레벨마다 수집·레이스·생존 규칙과 물리를 설정하고, 프로젝트에 가져온 OBJ 모델은 모든 레벨에서 공유한다.

현재 배포본은 **1.13.0 build 14**다. 네이티브 행동 편집기에서 기다리기, 이름 있는 작업의 시작·교체·취소, 로컬 위치·회전 보간을 만들 수 있다. 기존 레벨/프로젝트 공용 함수와 실행 중 액터의 **58개 속성 조회**에 연결해 “문을 1초 동안 열고 3초 뒤 닫기” 같은 동작을 제작한다. 자연어 변경안에도 같은 프로젝트 검증을 적용한다. 배포 파일과 환경별 검증은 [배포 검증 기록](docs/VERIFICATION.ko.md), 남은 범위는 [로드맵](docs/ROADMAP.ko.md#113-대기취소보간--구현배포-결과)에 구분한다.

앞으로 구현할 기능은 [향후 구현 로드맵](docs/ROADMAP.ko.md)에 **23개 분야·103개 작업**으로 정리했다. [부족한 부분 요약](docs/ROADMAP.ko.md#부족한-부분-한눈에-보기)에서 시작해 각 작업의 남은 범위·우선순위·완료 기준, 개발 순서와 현재 배포/개발/미검증 상태를 확인할 수 있다. 프리팹처럼 구현 중인 기능도 통과한 검사, 리뷰에서 발견한 오류, 최종 배포까지 남은 작업을 같은 파일에서 추적한다.

현재 작업 트리에서는 **1.14 프리팹을 개발 중이며 미배포**다. 입력 검증·참조 보정의 리뷰 오류 4건을 수정하고 같은 재현을 다시 통과했다. 실제 호스트 파이프 13개 검사, Mac Metal/OpenGL과 Windows Wine의 네이티브 UI에서 여덟 명령의 실제 변경을 확인했다. 인스턴스 상태 격리·외부 연결 변경·여러 레벨 전파·저장·되돌리기·재시작도 검사했다. 별도 1.14 후보의 빌드·전체 자동 검사·호스트 회귀·네이티브 내보내기도 통과했으며 실제 메뉴·일반 종료와 일부 플랫폼 실행은 미확인이다. 공식 실행 파일과 게임 템플릿은 아래 1.13이다. [제작 안내](docs/PREFAB-GUIDE.ko.md) · [개발 계약](docs/PREFAB-CONTRACT.ko.md) · [진행 기록](docs/ROADMAP.ko.md#114-프리팹--개발-중미배포).

같은 개발 소스의 PHYS-01은 일반 collider의 signed 32비트 그룹·마스크를 물리 접촉과 범용 trigger 쌍에 적용한다. Linux CPU에서 양방향 필터·행동 토글·저장 상태를 검증하고 macOS/Windows UI·플레이어 검증은 따로 남긴다. 기본값은 group 1·mask −1이며 컨트롤러 trigger 감지는 기존 중심점 규칙을 유지한다.

[1.13 공식 배포 기록](../../../build/qa-timeline-release-publication-report.json)은 검증한 후보와 소스용 helper·게임 템플릿·공식 실행 파일의 일치를 기록한다. [시간 동작 실험실](examples/Timeline-Lab.vibereal.json)을 포함한 여섯 예제의 [네이티브 게임 18개](../../../build/qa-timeline-examples-publication-report.json)를 같은 1.13 플레이어로 제공한다. 기존 1.12의 구현·검증 기록은 [과거 기록](docs/ROADMAP.ko.md#112-액터-속성-조회--구현배포-결과)에 보존했다.

![레벨 뷰포트와 월드 아웃라이너, 디테일, 바이브 콘솔이 보이는 macOS 편집기](docs/studio.png)

## 프로젝트 파일의 명령행 내보내기 · 개발 중

새 개발 패키지의 편집기 실행 파일로 저장된 프로젝트를 내보낸다. 공식1.13에는 이 옵션이 없다. 편집기 창·AI 연결·추가 컴파일러 없이 실행하며 저장하지 않은 변경은 포함하지 않는다.

```sh
"./Vibereal Studio.app/Contents/MacOS/Vibereal" --export-native --project "./게임.vibereal.json" --target all --output "./새 게임 빌드"
```

`all` 또는 `macos-universal`, `windows-amd64`, `windows-arm64`를 지정한다. 부모가 존재하는 새 출력 폴더가 필요하며 기존 출력은 덮어쓰지 않는다. 대상별 ZIP/EXE와 `export-report.json`을 만들고 stdout JSON/종료 코드0으로 전체 성공을 알린다. 일반 오류1·옵션 오류2·취소130이다. 시작 후 실패/취소는 이번 폴더·완성된 대상과 실패 기록을 남기므로 새 경로로 재시도한다. 프로젝트13은 UI 유무와 관계없이 거절한다.

Windows GUI 실행 파일을 자동화할 때는 종료 대기와 표준 스트림 수집을 명시한다. 아래는 PowerShell 호출 형식이며 실제 Windows 셸 인수는 별도로 남아 있다.

```powershell
$exportProcess = Start-Process -FilePath ".\Vibereal-Studio-Windows-x64.exe" -ArgumentList '--export-native --project "C:\Games\My Game.vibereal.json" --target all --output "C:\Games\Build-01"' -Wait -PassThru -RedirectStandardOutput ".\export-result.json" -RedirectStandardError ".\export-error.txt"
$exportProcess.ExitCode
```

옵션·출력 파일명·원본 보존·보고서·실패 경계와 Windows 호출 근거는 [명령행 계약](docs/NATIVE-EXPORT-CLI.ko.md)을 따른다. 실제 새 패키지의 검증 결과는 [로드맵](docs/ROADMAP.ko.md)에 갱신한다.

## 격리된 네이티브 패키지 만들기 · 개발용

이 개발본의 패키징 도구는 공식 배포와 별도로 **명시한 버전/빌드의 미배포 QA 패키지**를 만든다. 아래1.18.0 build19는 출시 설정 통합 검증을 위한 새 개발 후보의 식별자이며 공식 출시 번호가 아니다. macOS에서 Go·Apple 개발 도구/SDK·LLVM-MinGW가 필요하다. 이 개발 소스 디렉터리에서 다음과 같이 실행한다. 출력은 **소스 밖에 있고 부모 디렉터리가 이미 존재하는 새 경로**를 지정한다.

```sh
LLVM_MINGW_BIN=/path/to/llvm-mingw/bin python3 -B tools/package_release.py --output /path/outside/source/new-package --version 1.18.0 --build 19
```

도구는 허용한 소스·리소스·검증 자료를 별도 물리 사본으로 복사하고, 그 사본에서 viewer·양쪽 네이티브 UI·세 게임 플레이어·세 편집기를 만든다. 원래 소스의 포함 실행 파일과 템플릿은 바꾸지 않는다. 원본 전체가 아니라 빌드/검사에 선택한 입력 목록, SHA-256·권한, 컴파일러 경로·버전, 명령 결과를 `source-inputs.json`과 `provenance.json`에 기록한다.

기존 출력·소스 내부 경로·심볼릭 링크·공유 하드링크는 거절한다. 실패하면 신규 출력과 로그를 **FAILED** 상태로 남기므로 내용을 지우거나 같은 경로를 재사용하지 말고 다음 시도에 새 경로를 선택한다. **READY_STATIC_VERIFIED**는 아키텍처·파일·내장 템플릿·라이선스·로컬 서명의 정적 대조만 통과했다는 뜻이다. 실제 내보낸 게임의 CPU 실행, 네이티브 창·GPU·지원 실기기 검증, 게시자 서명·Apple 공증·공식 공개는 별도다. 앱이나 GPU 검사, Wine, AI 제공자는 이 명령에서 실행하지 않는다.

버전/빌드 번호는 Mac 편집기·도우미 앱 정보와 Windows viewer·helper·player·editor의 VERSIONINFO 및 결과 기록에 적용한다. 버전의 세 숫자는0..65535, 엔진 build는1..65535이며 선행0을 허용하지 않는다. 최종 게임의 출시 버전·빌드는 별도 프로젝트 설정이고 기본1.0.0/build1, 게임 빌드 상한9999다. 하위 `tools/release.py`, `tools/native.py`, `tools/build_windows_desktop.py`, `tools/build_game_templates.py`도 `--version`과 `--build`가 필수이며 이미 준비한 별도 사본에서만 사용한다. `tools/verify_release.py --root`는 검사할 산출물 디렉터리이고, 현재 소비자 계약4는 **검증기 자체의 소스**에서 얻는다. 과거 계약 번호를 명시해 검사한 결과는 현재 엔진 지원으로 인정하지 않는다. [배포 연결 계약](docs/LIFECYCLE-CONTRACT.ko.md#일곱-번째-구현-빌드-입력과-네이티브-게임-배포의-일치)

## 실행 · 1.13.0 build 14

| 컴퓨터 | 실행 파일 |
| --- | --- |
| macOS 12 이상 · Apple Silicon / Intel | [Universal ZIP](../../../release/Vibereal-Studio-macOS-Universal.zip)을 풀고 Vibereal Studio.app 실행 |
| Windows · Intel / AMD 64비트 | [Windows x64 실행 파일](../../../release/Vibereal-Studio-Windows-x64.exe) |
| Windows · ARM64 | [Windows ARM64 실행 파일](../../../release/Vibereal-Studio-Windows-ARM64.exe) |

기본 편집기는 macOS의 AppKit 또는 Windows의 Win32 창으로 열린다. 창 안에서 GPU가 3D 장면을 직접 그린다. 다른 개발 도구 설치는 필요 없다. 로컬 명령, 플레이, 저장, 내보내기는 오프라인에서도 동작한다. macOS 배포본에는 로컬 서명을 적용했다. 공증 및 Windows 게시자 서명은 적용하지 않았다. [배포 파일 SHA-256](../../../release/SHA256SUMS.txt)

## 레벨 편집기

왼쪽의 **레벨 뷰포트**에서 장면을 보고, 오른쪽 위 **월드 아웃라이너**에서 액터를 검색한다. 뷰포트나 목록에서 선택한 액터의 위치·크기와 물리 속성은 그 아래 **디테일**에서 편집한다. 화면 아래 **콘텐츠 드로어**에서는 일곱 가지 기본 액터의 모델을 미리 보고 장면에 추가할 수 있다. **바이브 콘솔**에서는 선택한 액터를 대상으로 한국어 명령을 실행한다. [콘텐츠 드로어와 액터 디테일 화면](docs/content-drawer.png)

기본 뷰는 원근이다. 뷰포트 위에서 상단·정면·우측 직교 뷰와 와이어프레임을 선택할 수 있다. 뷰포트에서 **F**는 선택한 액터에 초점을 맞추고 가운데 버튼 드래그는 화면을 이동한다. **Ctrl+Space**로 콘텐츠 드로어를 열고 닫는다.

## 회전과 부모자식 관계

macOS는 디테일에서, Windows는 **디테일 → 변환**에서 XYZ 회전(도), 축별 크기와 부모를 지정한다. 축별 크기는 기존 균일 크기에 곱한다. 부모를 바꿔도 로컬 좌표는 유지하며, 부모의 이동·회전·크기를 자식이 물려받는다. 부모의 비균일 크기와 자식 회전으로 생기는 기울어짐도 화면과 상자 충돌체에 반영한다.

내장 명령 모드에서 **“선택한 바위의 Y축 회전을 90도로 설정해 줘”**, **“선택한 바위의 X축 크기를 2로 설정해 줘”**, **“선택한 바위의 부모를 parentID로 설정해 줘”**를 사용할 수 있다. 자기 자신·자손을 부모로 지정하거나 자식을 남긴 채 부모를 삭제하는 작업은 거부한다.

새 속성을 사용하는 프로젝트는 **형식 4·Studio 1.6 이상**이 필요하며, 이전 1·2·3 형식도 읽는다. 형식 4 플레이는 기본 중력 9.81의 강체 물리를 사용한다. 플레이어·추적 가시·동적 강체는 초기 배치를 받은 뒤 월드 좌표에서 독립적으로 움직이고, 정적·시각 자식은 부모를 따른다. 구 충돌체는 변환을 감싸는 구다. 좌표·계층 한도와 자세한 조작은 [사용 설명서](web/manual.html#transforms)에 있다.

## 첫 게임 만들기

1. 하단 **바이브 콘솔**에 **“눈 덮인 숲에서 수정 5개를 모으는 게임을 만들어 줘”**를 입력하고 적용한다.
2. **플레이**를 누른 뒤 WASD나 방향키로 이동하고 Space로 점프한다. 목표를 채우고 관문에 들어가면 승리한다. Esc로 편집기에 돌아간다.
3. 레이스로 바꾸려면 **“30초 안에 출구에 도착하는 레이스로 바꿔 줘”**를 입력한다. 되돌리기로 이전 규칙을 복원할 수 있다.
4. 프로젝트 파일을 저장해 제작을 이어 가거나, **네이티브 게임 내보내기**에서 플레이어의 운영체제를 선택해 실행 파일을 만든다.

## 컴포넌트와 행동 만들기 · 1.7

macOS는 **레벨 → 일반 엔티티 추가**, Windows는 **추가 → 일반 엔티티**로 상자 외형의 엔티티를 만든다. 선택한 엔티티의 **디테일 → 컴포넌트 편집**(Windows: **컴포넌트**)에서 표시·충돌체·감지 영역·플레이어 조작을 조합한다. collider는 정적·동적·키네마틱 중 고른다. 키네마틱은 중력·힘 없이 제작 변환을 따라가며 동적 강체와 접촉하고, 플레이어 조작은 동적 collider가 필요하다. 기존 탐험가는 macOS 레벨 메뉴 또는 Windows 편집 메뉴에서 일반 엔티티로 전환한다. 조작 주체는 레벨당 하나다.

**macOS 레벨 → 레벨 행동·변수**, **Windows 편집 → 게임 행동**에서 현재 레벨의 변수와 규칙을 만든다. 예를 들어 감지 영역을 가진 문에 **상호작용 E → 안내 표시**를 연결하면 플레이어 중심점이 영역 안에 있을 때 E를 눌러 문구를 표시할 수 있다. 일반 진입·이탈 규칙은 충돌체 부피와 감지 영역이 겹치는 각 액터 쌍마다 실행한다. 조건을 모두 만족할 때 행동을 목록 순서대로 실행한다. 게임 전체·레벨·엔티티 범위의 참/거짓·숫자·문자열 상태를 사용하며 게임 변수 정의 수정은 같은 ID를 선언한 모든 레벨에 함께 적용한다. 폼에서 편집하므로 코드나 JSON 작성은 필요 없다.

일반 엔티티 collider는 선택적 `collisionGroup`·`collisionMask` 비트셋을 제공한다. 기본값 group 1·mask −1은 모든 본체 쌍을 허용하고, 두 그룹의 상호 허용이 모두 있어야 물리 접촉이나 범용 trigger enter/exit가 발생한다. collider의 충돌 켜기/끄기 행동은 실행 중 이 mask를 0으로 바꾸고 다시 켜면 제작 mask를 복원한다. 필드는 32비트 정수이며 0을 허용한다.

장면 규칙을 **사용자 행동**(Windows: **사용자 정의 · 게임 행동**)으로 선택하면 기본 모드의 자동 수집·가시 반응·관문 이동·승패를 끄고 상호작용·레벨 이동·승리·실패 행동을 직접 만든다. 플레이 중 값은 **실행 변수 보기**에서 읽는다. 레벨을 왕복해도 변수와 행동 상태를 유지하지만 게임 전체 재시작·종료 후에는 초기화한다. 앱 종료 후 이어 하기는 아직 없다.

이 기능을 저장한 프로젝트는 **형식 5·Studio 1.7**이 필요하다. 이전 형식 1~4는 계속 읽는다. OpenAI·Ollama는 공용 속성 카탈로그에 따라 컴포넌트·행동·변환 변경안을 만들고, 호스트가 타입·대상·부모 관계를 검증한 뒤 적용한다. 현재 네 종류의 컴포넌트와 정해진 행동을 조합하며 사용자 스크립트나 노드 그래프를 제공하지 않는다. [설정 방법·기본값·실행 한도](web/manual.html#components) · [행동 계약](docs/BEHAVIOR-CONTRACT.ko.md)

## 값·수식과 신호 데이터 · 1.9

기존 행동 창에서 조건 값·변수 설정·더하기·신호 전달 값을 **직접 입력 / 변수 / 이벤트 값 / 계산**으로 고른다. 계산은 트리에서 연산과 피연산자를 조합하며 숫자·참/거짓·문자열의 20개 연산을 지원한다. **신호** 탭에서 이름과 값 타입을 선언하고, 변수 변경의 이전/새 값이나 신호로 받은 값을 다른 규칙에 연결한다. 코드나 JSON을 작성할 필요가 없다.

새 기능은 **형식 6·Studio 1.9 이상**이 필요하다. 기존 파일과 상수 행동의 의미는 유지하며 형식 6을 저장한 파일은 1.8 이하에서 열 수 없다. 수식은 깊이 8·노드 64, 신호는 레벨당 32개까지다. 동적 행동 속성과 함수는 아래 형식 7에서 확장한다. 배열·객체는 후속 작업이다. [사용법과 한도](web/manual.html#expressions) · [값·이벤트 계약](docs/EXPRESSION-CONTRACT.ko.md)

**수식 실험실** 예제에서 첫 E 입력은 체력과 피해량을 계산해 신호로 전달하고 문을 연다. 다음 E는 보고 레벨로 이동하며 E를 떼었다 다시 누르면 돌아온다. 변수에 복사한 값은 범위에 맞게 재방문까지 유지되고 전체 재시작은 초기화한다. [편집용 프로젝트](examples/Expression-Lab.vibereal.json) · [macOS 게임](../../../examples/Expression-Lab-macOS.zip) · [Windows x64](../../../examples/Expression-Lab-Windows-x64.exe) · [Windows ARM64](../../../examples/Expression-Lab-Windows-ARM64.exe)

## 동작 속성과 재사용 함수 · 1.10

기존 행동 창의 **함수** 탭에서 인자·지역 변수·분기·호출·반환을 편집한다. **함수 실행** 행동으로 같은 함수를 여러 대상에 재사용하고 계산한 값을 위치·회전·표시·충돌·문구에 연결한다. 코드를 작성하지 않고 타입에 맞는 값과 액터를 선택한다. 함수와 인자 이름·순서를 바꾸어도 ID 연결을 유지하며, 무효 참조는 내용을 보존한 채 수정을 요구한다.

새 기능은 **형식 7·행동 3**이다. 함수는 현재 레벨에 속하며 최대 32개, 인자·지역 변수는 각각 8개다. 호출·블록 깊이 8과 공통 처리 예산을 지키며 오류 시 제작 원본을 보존한다. 반환은 현재 함수만 끝내고, 행동 3의 포탈·승패는 현재 틱과 남은 호출·이벤트를 끝낸다. 프로젝트 공용 함수는 아래 1.11에서 확장했다. actor 변수/반환·컬렉션과 함수 디버거는 후속 작업이다. [사용법과 한도](web/manual.html#functions) · [함수 계약](docs/FUNCTION-CONTRACT.ko.md)

**함수 작업장**은 첫 E로 두 문을 서로 다른 각도로 열고 재귀 합계 15를 저장한다. 다음 E로 보고 레벨에 이동하고 E를 떼었다 다시 누르면 돌아온다. 전체 재시작은 초기값으로 돌아간다. [편집용 프로젝트](examples/Function-Workshop.vibereal.json) · [macOS 게임](../../../examples/Function-Workshop-macOS.zip) · [Windows x64](../../../examples/Function-Workshop-Windows-x64.exe) · [Windows ARM64](../../../examples/Function-Workshop-Windows-ARM64.exe). 프로젝트는 형식 7이며 Studio 1.9 이하에서는 원본 변경 없이 거부한다. 배포 검증 상태는 [로드맵](docs/ROADMAP.ko.md)에 구분한다.

## 프로젝트 공용 함수 · 1.11

**macOS 레벨 → 레벨 행동·변수…**, **Windows 편집 → 게임 행동…**의 함수 탭에서 범위를 **프로젝트 공용**으로 바꾼다. 기본 범위는 현재 레벨이다. 공용 함수는 프로젝트 중앙에 한 번 저장하고, 호출할 때 현재 레벨과 프로젝트 공용을 명시적으로 구별한다. 같은 ID의 레벨 함수와 공용 함수도 서로 섞이지 않는다.

공용 함수에는 필요한 값과 액터를 인자로 전달하고, 결과를 호출하는 쪽의 변수에 저장한다. 공용 본문은 자기 인자·지역값과 다른 공용 함수를 사용하며, 1.12에서는 인자로 받은 액터의 현재 속성도 읽는다. 게임·레벨 변수, 고정 액터, 이벤트·신호·포탈을 직접 참조하지 않는다. 저장된 사용처를 확인하고 함수 복제로 새 ID를 만들 수 있다. 공용 목록과 현재 레벨 행동은 바깥 창에서 함께 적용하며, 다른 레벨의 호출이 잘못되면 전체 변경을 거절하고 초안을 보존한다.

속성 조회·필요한 기능 선언·시간 동작을 쓰지 않는 공용 정의의 최소 버전은 **형식 8·Studio 1.11**이다. 속성 조회나 기존 다섯 기능 조건은 **형식 9·Studio 1.12**, 시간 동작이나 새 **변환 보간 가능** 조건은 **형식 10·Studio 1.13**이 필요하다. 공용 호출만 추가한 레벨은 최소 **장면 8·행동 4**를 사용하며, 기존 파일·빈 탭·취소와 원래 행동이 없는 파일의 최소 빈 초안은 불필요하게 승격하지 않는다. 공용 함수는 프로젝트당 32개·UTF-8 JSON 512 KiB까지이며, 호출 깊이 8과 틱 처리 예산은 레벨 함수와 함께 센다. 프리팹·공용 실행 상태·함수 디버거는 후속 범위다. [사용법과 제약](web/manual.html#project-functions) · [공용 함수 계약](docs/PROJECT-FUNCTION-CONTRACT.ko.md)

**공용 함수 작업실**에서 시작 레벨로 플레이하면 같은 ID의 레벨 호출은 102, 공용 호출은 5다. 첫 E로 서쪽 문을 열고 다음 E로 동쪽에 간 뒤 E를 떼었다 다시 누르면 다른 문을 열어 합계 156을 만든다. 공용 bump 함수의 지역 변수 temp 초기값을 3에서 10으로 바꾸고 새 게임을 시작하면 두 레벨의 공용 결과가 모두 12, 합계는 170이 된다. 호출별 지역값은 독립적이다. [편집용 프로젝트](examples/Shared-Workshop.vibereal.json) · [macOS 게임](../../../examples/Shared-Workshop-macOS.zip) · [Windows x64](../../../examples/Shared-Workshop-Windows-x64.exe) · [Windows ARM64](../../../examples/Shared-Workshop-Windows-ARM64.exe)

## 실행 중 액터 속성 조회 · 1.12

**macOS 레벨 → 레벨 행동·변수…**에서 조건이나 행동의 입력 종류를 **액터 속성**으로 바꾼 뒤 **수식 편집…**을 누른다. **Windows 편집 → 게임 행동…**에서는 값 편집기를 열고 **액터 속성**을 고른다. 결과 타입에 맞는 속성을 선택하고 트리의 **대상 액터**에서 고정 액터·이벤트 액터·함수의 액터 인자를 연결한다. 새 대상은 비어 있으므로 직접 지정한다. 공용 함수에서는 액터 인자만 사용한다.

현재 로컬/월드 위치·회전·축 길이, 표시 여부, 본체 속도·각속도·질량·충돌 활성과 컴포넌트 설정 등 **58개**를 읽는다. 조회는 같은 틱에서 먼저 실행한 행동을 반영한다. 물리 속도는 본체 중심의 월드 속도이며 정적 본체의 질량은 0이다. 컴포넌트의 제작 설정과 실제 실행값을 구분한다. 비균일 크기와 기울어짐에서는 회전이 원래 입력 각도와 다를 수 있다.

함수의 액터 인자에서 **필요한 기능**을 선언하면 호출하는 모든 단계와 실제 대상이 이를 만족하는지 검사한다. 기본값은 요구 없음이다. 충돌체·플레이어 조작은 물리 본체와 충돌 전환을 보장하지만 물리 본체 조건만으로 충돌 전환을 허용하지 않는다. 무효 참조나 타입·기능 조건 오류는 초안을 보존하고 적용을 거부한다. 선언 초기값과 컴포넌트 제작값은 계속 상수이며, 조회 결과를 변수에 복사하면 기존 게임·레벨·엔티티 수명을 따른다.

새 문법을 쓰는 레벨은 **장면 9·행동 5**, 프로젝트는 **형식 9·Studio 1.12**가 필요하다. 공용 정의에만 새 문법이 있으면 프로젝트만 9로 올리고 호출 레벨의 장면 8·행동 4는 유지할 수 있다. 기존 형식 1~8은 읽으며 무변경으로 형식을 올리거나 높은 형식을 자동으로 낮추지 않는다. 대기와 변환 보간은 아래 1.13에서 제공한다. 범용 속성 쓰기·힘/충격량·실행 중 생성/삭제는 후속 작업이다. [사용법과 한도](web/manual.html#properties) · [속성 조회 계약](docs/PROPERTY-QUERY-CONTRACT.ko.md)

**속성 실험실**은 시작할 때 문의 X=5를 읽고, 첫 E로 X=6으로 이동·30도 회전·충돌 끄기를 적용한 뒤 현재값을 읽는다. 떨어지는 상자의 실제 속력도 확인한다. 다음 E로 보고실에 가면 같은 door ID라도 그 레벨의 X=9·속력=0을 읽는다. E를 떼었다 다시 누르면 문 상태를 유지한 채 돌아오고, 전체 재시작은 초기값으로 돌아간다. [편집용 프로젝트](examples/Property-Lab.vibereal.json) · [macOS 게임](../../../examples/Property-Lab-macOS.zip) · [Windows x64](../../../examples/Property-Lab-Windows-x64.exe) · [Windows ARM64](../../../examples/Property-Lab-Windows-ARM64.exe)

## 대기·작업 취소·변환 보간 · 1.13

**macOS 레벨 → 레벨 행동·변수…**, **Windows 편집 → 게임 행동…**에서 행동을 **기다리기 / 작업 시작 / 작업 취소 / 위치 보간 / 회전 보간**으로 고른다. 기다리기와 보간은 현재 함수의 인자·지역값·호출 위치를 유지한 채 흐름을 멈추고 완료 뒤 이어 간다. 다른 규칙과 플레이는 계속된다. 작업 시작은 결과 없는 함수를 독립 실행하며 같은 레벨 방문의 **소유 액터와 정확히 같은 이름**으로 다시 시작하면 이전 흐름 전체를 교체한다. 취소할 이름 작업이 없으면 아무 일도 하지 않는다. 일반 기다리기 흐름을 이름으로 취소하려면 처음부터 이름 작업으로 시작한다.

기간은 **0~600초, 기본 1초**이며 숫자나 수식을 사용할 수 있다. 0초 기다리기는 다음 행동 틱에 재개하고 0초 보간은 즉시 목표를 적용한다. 시간은 시뮬레이션 기준으로 흘러 일시 정지 중 멈춘다. 보관하는 대기 흐름·이름 작업은 합쳐 **128개**, 동시 보간도 최대 **128개**이며 틱당 **2,048** 처리 예산을 공유한다. 이름은 공백만이 아닌 1~80자이며 대소문자와 공백까지 정확히 일치한다.

보간은 나무·바위·등불·발판·관문·일반 엔티티 중 플레이어 조작이 없고 본체·충돌체가 없거나 정적인 대상, 또는 키네마틱 collider가 있는 대상에 적용한다. 현재 제작 **로컬 위치·XYZ Euler 회전**에서 목표로 움직이며 선형·시작 느리게·끝 느리게·양끝 느리게를 고른다. 키네마틱 collider는 중력·힘 없이 이 변환을 따라가며 실제 동적 강체와 접촉한다. 350도→10도는 −340도 방향으로 움직인다. 위치와 회전은 별도 채널이고 같은 채널에 새 보간이나 즉시 이동/회전을 적용하면 이전 흐름 전체를 취소한다. 동적 강체 힘 제어와 변형 중인 비균일 부모 아래의 키네마틱 회전/변형 인수는 별도 범위다.

레벨 이탈·종료·전체 재시작·승패·실행 오류는 대기와 작업을 취소한다. 이미 적용한 값과 변환은 기존 레벨 재방문 수명을 따르지만 진행 중 작업은 저장하거나 재개하지 않는다. 앱 종료 후 이어 하기는 아직 없다. 새 문법이나 함수 인자의 **변환 보간 가능** 조건을 쓰는 레벨은 **장면 10·행동 6**, 프로젝트는 **형식 10·Studio 1.13**이 필요하다. 공용 정의에만 쓰면 프로젝트만 10으로 올리고 공용 호출 레벨은 장면 8·행동 4를 유지할 수 있다. 기존 문법만 쓴 파일은 최소 형식을 유지하며 1.12는 형식 10을 열지 못한다. [사용법과 한도](web/manual.html#timeline) · [시간 동작 계약](docs/TIMELINE-CONTRACT.ko.md)

**시간 동작 실험실**은 첫 E로 문을 1초 동안 열고 3초 대기 후 1초 동안 닫는다. 다음 E는 현재 각도에서 반대쪽 작업으로 교체하고, 다음 E는 취소한다. 이어 E로 새 작업을 시작하며 보고실로 이동하면 이전 작업이 같은 ID의 다른 문에 적용되지 않는다. E를 떼었다 다시 눌러 돌아와도 취소된 작업은 재개하지 않고, 전체 재시작은 초기 상태로 돌아간다. [편집용 프로젝트](examples/Timeline-Lab.vibereal.json) · [macOS 게임](../../../examples/Timeline-Lab-macOS.zip) · [Windows x64](../../../examples/Timeline-Lab-Windows-x64.exe) · [Windows ARM64](../../../examples/Timeline-Lab-Windows-ARM64.exe)

## 여러 레벨을 하나의 게임으로 연결하기

![같은 프로젝트의 두 레벨과 선택한 관문의 도착 위치가 보이는 편집기](docs/level-manager.png)

1. 상단의 현재 레벨 이름을 눌러 **레벨 관리**를 열고 **새 레벨**을 선택한다. 같은 목록에서 레벨을 열거나 복제하고, 이름을 바꾸거나 삭제할 수 있다.
2. 게임의 첫 화면이 될 레벨을 골라 **시작 레벨로 지정**한다. 상단 **플레이**는 편집 중인 레벨에서, **시작 레벨에서 플레이**는 게임의 시작점에서 실행한다.
3. 월드 아웃라이너에서 출발지의 **관문**을 선택한다. **디테일 → 포탈 연결**에서 목적지 레벨과 도착 위치를 지정한다. 도착 위치로 그 레벨의 플레이어 시작점이나 관문을 고른다. 돌아오는 길은 반대편 관문에도 연결한다.
4. 프로젝트를 저장하면 레벨 전체와 공용 에셋이 한 파일에 들어간다. 내보낸 게임도 지정한 시작 레벨에서 게임 전체를 플레이한다.

바이브 콘솔에서는 “서리 유적 레벨 만들기”, “서리 유적 레벨 열기”, “서리 유적을 시작 레벨로 지정”을 사용할 수 있다. 관문을 선택하고 “서리 유적 레벨로 포탈 연결”을 입력하면 도착 위치는 목적지의 플레이어 시작점이 된다.

**두 섬의 관문** 예제에는 솔바람 마을과 서리 유적에 같은 정원 의자가 놓여 있다. 마을에서 W로 청록색 관문을 지나 유적으로 간 다음, 계속 앞으로 걸어 수정을 줍고 마지막 관문에 들어가면 승리한다. 유적 입구에서 몇 걸음 앞으로 나갔다가 뒤로 걸어 돌아오면 마을로 갈 수 있다. [편집용 예제 프로젝트](examples/Portal-Trail.vibereal.json) · [오프라인 게임 HTML](../../../examples/Portal-Trail.html)

## 네이티브 게임 배포

![내보낸 게임의 네이티브 플레이 화면](docs/native-game-macos.png)

**네이티브 게임 내보내기**를 열어 받는 사람의 운영체제를 선택하고 저장 위치를 지정한다. macOS와 Windows 편집기 모두 세 가지 대상을 내보낼 수 있다. 내보내기는 편집기에 포함된 플레이어를 사용하므로 컴파일러·SDK 설치나 인터넷 연결이 필요 없다.

| 대상 | 만들어지는 파일 | 플레이어가 실행하는 방법 |
| --- | --- | --- |
| macOS Universal | 게임 이름.zip | ZIP을 풀고 안의 게임 이름.app을 연다. Apple Silicon과 Intel을 함께 지원한다. |
| Windows x64 | 게임 이름.exe | Intel·AMD 64비트 PC에서 EXE를 실행한다. |
| Windows ARM64 | 게임 이름.exe | Windows ARM PC에서 EXE를 실행한다. |

실행하면 지정한 시작 레벨이 열리고 전체 게임을 플레이할 수 있다. WASD·방향키로 이동하고 Space로 점프한다. R 또는 다시 시작 버튼은 게임 전체를 시작 레벨부터 재시작한다. Esc는 일시 정지와 계속, 전체 화면 버튼은 창 크기 전환이다. 다른 창으로 이동하면 게임은 일시 정지한다. 포탈 왕복, 수정 수집, 제한 시간과 강체 물리는 편집기의 플레이와 같은 엔진을 사용한다.

게임 파일에는 모든 레벨과 사용 중인 공용 에셋, 프로젝트 공용 함수 정의를 담는다. macOS 앱의 실행 파일에는 로컬 서명을 적용하며, 외부 배포용 Apple 공증과 Windows 게시자 서명은 별도 절차다. HTML 배포가 필요하면 메뉴의 **게임 HTML 내보내기**를 사용할 수 있다.

아래 여섯 예제의 **18개 네이티브 게임 파일**을 1.13 플레이어로 맞췄다. 편집용 프로젝트는 각각 형식 3·6·7·8·9·10을 유지하며 원본을 불필요하게 승격하지 않는다. [예제 게시·원본 보존 기록](../../../build/qa-timeline-examples-publication-report.json)

| 예제 | macOS Universal | Windows x64 | Windows ARM64 |
| --- | --- | --- | --- |
| 두 섬의 관문 | [게임 ZIP](../../../examples/Portal-Trail-macOS.zip) | [게임 EXE](../../../examples/Portal-Trail-Windows-x64.exe) | [게임 EXE](../../../examples/Portal-Trail-Windows-ARM64.exe) |
| 수식 실험실 | [게임 ZIP](../../../examples/Expression-Lab-macOS.zip) | [게임 EXE](../../../examples/Expression-Lab-Windows-x64.exe) | [게임 EXE](../../../examples/Expression-Lab-Windows-ARM64.exe) |
| 함수 작업장 | [게임 ZIP](../../../examples/Function-Workshop-macOS.zip) | [게임 EXE](../../../examples/Function-Workshop-Windows-x64.exe) | [게임 EXE](../../../examples/Function-Workshop-Windows-ARM64.exe) |
| 공용 함수 작업실 | [게임 ZIP](../../../examples/Shared-Workshop-macOS.zip) | [게임 EXE](../../../examples/Shared-Workshop-Windows-x64.exe) | [게임 EXE](../../../examples/Shared-Workshop-Windows-ARM64.exe) |
| 속성 실험실 | [게임 ZIP](../../../examples/Property-Lab-macOS.zip) | [게임 EXE](../../../examples/Property-Lab-Windows-x64.exe) | [게임 EXE](../../../examples/Property-Lab-Windows-ARM64.exe) |
| 시간 동작 실험실 | [게임 ZIP](../../../examples/Timeline-Lab-macOS.zip) | [게임 EXE](../../../examples/Timeline-Lab-Windows-x64.exe) | [게임 EXE](../../../examples/Timeline-Lab-Windows-ARM64.exe) |

## 내 모델 가져오기

1. **콘텐츠 드로어 → 프로젝트 에셋 → OBJ 가져오기**에서 모델을 고른다. [예제 정원 의자 OBJ](examples/assets/정원%20의자.obj)
2. 목록에서 모델을 골라 미리 보고 배치한다. 바이브 콘솔에서 **“정원 의자 두 개를 배치해 줘”**라고 입력해도 된다. 액터별 위치, 색상, 크기와 강체 설정은 디테일에서 조정한다. [프로젝트 에셋과 배치한 의자](docs/project-assets.png)
3. 보관함에서 에셋을 검색하거나 이름을 바꾸고 삭제할 수 있다. 선택한 에셋의 모델을 교체하면 연결된 모든 액터의 외형이 함께 갱신된다. 삭제한 에셋의 기존 액터는 외형을 보존한다. 실행 취소로 에셋과 연결을 되살릴 수 있다.

사용자 모델은 프로젝트 파일에 포함되어 원본 파일을 옮긴 뒤에도 다시 배치할 수 있다. 내보낸 게임에는 모든 레벨이 사용하는 모델만 포함된다. OBJ 하나는 최대 2 MiB, 정점 4,096개, 삼각형 8,192개다. 가져오는 데이터는 면과 정점이며 색상은 액터별로 지정한다.

## 그래픽, 물리와 AI

- 그래픽 설정에서 macOS는 Metal·OpenGL, Windows는 Direct3D 11·OpenGL을 선택할 수 있다. 편집과 플레이가 같은 네이티브 뷰포트에서 이어진다.
- **물리 놀이터**로 새 프로젝트를 만들면 상자와 바위가 중력에 따라 떨어진다. 질량·마찰·반발·충돌체를 속성에서 바꾸거나 **“중력을 4로 바꿔 줘”**라고 입력한다. 시뮬레이션은 120Hz 고정 시간 간격으로 강체를 적분한다.
- **설정**에서 내장 로컬 명령, OpenAI 또는 Ollama를 고른다. OpenAI 키는 앱 안에서 입력·교체·삭제한다. macOS는 Keychain, Windows는 현재 사용자의 DPAPI를 쓴다. 원격 AI 요청은 선택한 모델의 사용료와 접근 권한에 따른다. 사용자 OBJ의 정점과 면은 기기에 보관한다.

## 실행 구조와 소스

네이티브 창이 키 입력을 보내면 Go 호스트가 플레이 전용 자식 프로세스에 전달한다. 자식은 위치·회전·숨김·점수의 완전한 최신 상태를 파이프로 보낸다. 게임이 종료되거나 응답을 멈추면 호스트가 플레이 세션을 정리한다. 장면 원본과 저장 기능은 호스트가 보유한다. OBJ 해석, 메시 생성, 내장 명령도 별도 작업 프로세스에서 실행한다.

| 경로 | 역할 |
| --- | --- |
| `main.go` | 공통 진입점, 포함 리소스, `--engine-child`·`--engine-job` 분기 |
| `studio_main.go` | 기본 빌드의 편집기 진입점 (`!gameplayer`) |
| `game_main.go` | 내보낸 게임의 플레이어 진입점 (`gameplayer`) |
| `native/desktop/macos`, `native/desktop/windows` | 네이티브 UI, IME 입력, 파일 대화상자, 실시간 GPU 뷰포트 |
| `internal/studio` | 편집 명령, 프로젝트·설정·자격 증명, AI 연결, 플랫폼 창 연결, 게임 플레이어와 내보내기 |
| `internal/gamebundle` | 배포 대상별 플레이어 템플릿과 게임 데이터 읽기 |
| `internal/enginehost` | 자식 프로세스 수명 관리, 입력 전달, 최신 프레임, 응답 감시 |
| `internal/enginechild` | 임베디드 JS VM, 플레이 틱, 일회성 작업 실행 |
| `web/scene`, `web/render`, `web/runtime` | 공용 장면 형식, 3D 모델 생성, 게임 규칙, 메시 변환과 HTML 플레이어 |
| `web/commands.js`, `web/physics.js` | 내장 문장 해석기, Cannon.js 고정 간격 물리 |
| `native/bin`, `tools` | 포함할 플랫폼 실행 파일, 빌드·패키징 도구 |

[사용 설명서](web/manual.html) · [기획 및 설계](docs/DESIGN.ko.md) · [IPC 규약](docs/IPC.ko.md) · [UI 통신 계약](docs/DESKTOP-TRANSPORT.ko.md) · [배포 검증 기록](docs/VERIFICATION.ko.md)

[향후 구현 로드맵](docs/ROADMAP.ko.md)에 부족한 기능을 **23개 영역·103개 작업**으로 정리했다. [Unreal·Unity 비교](docs/ROADMAP.ko.md#unrealunity와-비교해서-읽기)와 [영역별 목차](docs/ROADMAP.ko.md#상세-작업-목차)에서 요청한 제품 방향과 작업 ID, 현재 기반·남은 구현·우선순위·선행 관계·완료 기준을 확인할 수 있다. 프로젝트 공용 함수와 실행 중 속성 조회에 이어 1.13의 대기·이름 작업·변환 보간을 배포했다. CORE-03은 프리팹 행동 공유와 미확인 환경이 남아 진행 중이다. 미확인 실기기나 실제 AI 제공자 검증을 구현 완료에 포함하지 않는다.

## 개발과 검증

Go 1.26 이상을 사용한다. macOS 소스 빌드에는 Command Line Tools가 필요하다. 기본 빌드는 저장소에 포함된 플랫폼별 네이티브 창을 사용한다.

**공식 1.13의 helper·호스트·세 게임 템플릿은 같은 계약으로 동기화했다.** [시간 동작 계약](docs/TIMELINE-CONTRACT.ko.md)에 따라 프로젝트 10·행동 6·카탈로그 6·수식 메타데이터 4를 사용한다. UI 통신 1·엔진/작업 통신 3·메시 2·템플릿 계약 2는 유지한다. 배포 시점의 소스·실행 파일 일치와 검사 범위는 [공식 게시 기록](../../../build/qa-timeline-release-publication-report.json)과 [배포 검증](docs/VERIFICATION.ko.md)에 기록한다.

새 시간 동작을 쓰는 프로젝트의 최소 형식은 10이며 기존 문법만 사용하는 프로젝트는 필요한 낮은 형식을 보존한다. 현재 개발 빌드·검증 도구의 기본값은 **1.14.0 build 15·프로젝트 11**로 준비했지만, 포함된 공식 실행 파일·helper·게임 템플릿은 **1.13.0 build 14·프로젝트 10**이다. 이전 공식 1.12는 백업과 과거 검증 기록으로 보존하며, 과거 결과를 현재 개발 소스의 실행 검증으로 대신하지 않는다.

**현재 개발 소스로 일반 빌드하면 포함된 1.13 네이티브 helper·게임 템플릿과 1.14 호스트가 섞일 수 있다.** 프리팹은 별도 개발 호스트·helper로 검사 중이며, 일반 빌드 성공을 새 기능의 제품 제공이나 배포 준비 완료로 보지 않는다. 새 기능 협상·버전 메타데이터·템플릿·설명서를 같은 후보로 맞추는 작업은 BUILD-05에 남아 있다.

최종 검사에는 [Node 163개와 전체 Go race·vet·gameplayer](../../../build/qa-timeline-final-automated-resumed/report.json), [실제 호스트 파이프 11종](../../../build/qa-timeline-final-pipes-complete/report.json), [시간 동작·기존 형식 내보내기](../../../build/qa-timeline-legacy-export-resumed/report.json)가 포함된다. 새 시간 동작 5개와 기존 회귀 17개의 총 22개 내보내기 파일을 대조하고, 재배치한 Mac 게임 12개 시나리오에서 실행값·레벨 이동·재시작·오류 복구·원본 보존을 검사했다. [Apple Silicon 최종 7건](../../../build/qa-timeline-macos/final-release-report.json)은 편집기·게임 Metal/OpenGL, 실제 도움말 메뉴와 일반 종료를 확인했다. Windows x64 Wine의 실제 내장 UI·게임 파이프·정상 종료·OpenGL 결과는 [최종 Windows 기록](../../../build/qa-timeline-windows/final-release-report.json)을 따른다. 실제 Windows x64/ARM64·Intel Mac·최소 OS·Direct3D 11·실제 원격 AI 제공자·장기 사용·전체 화면 반복 전환·다중 모니터·IME·접근성은 미확인이다. 공증과 Windows 게시자 서명도 남아 있다.

```sh
go run .
go test -race ./...
go vet ./...
node --test tests/*.test.cjs
go build -o build/vibereal .
python3 tests/native_pipe.py build/vibereal
python3 tests/levels_pipe.py build/vibereal
python3 tests/native_export.py build/vibereal
python3 tests/transforms_pipe.py build/vibereal
python3 tests/native_transform_macos.py
python3 tests/behavior_pipe.py build/vibereal
python3 tests/desktop_transport.py build/vibereal
python3 tests/release_capabilities.py
python3 tests/behavior_export.py build/vibereal
python3 tests/expressions_pipe.py build/vibereal
python3 tests/functions_pipe.py build/vibereal
python3 tests/expressions_export.py build/vibereal
python3 tests/functions_export.py build/vibereal
python3 tests/native_behavior_macos.py build/vibereal
python3 tests/native_behavior_studio_macos.py build/vibereal
python3 tests/native_expressions_macos.py build/vibereal
python3 tests/native_functions_macos.py build/vibereal
python3 tests/project_functions_pipe.py build/vibereal
python3 tests/project_functions_export.py build/vibereal
python3 tests/timeline_pipe.py build/vibereal
python3 tests/timeline_export.py build/vibereal
python3 tests/properties_pipe.py build/vibereal
python3 tests/properties_export.py build/vibereal
python3 tests/native_properties_macos.py build/vibereal
python3 tests/native_project_functions_macos.py build/vibereal
```

네이티브 UI 소스를 바꾼 경우에도 위 [격리된 네이티브 패키지 만들기](#격리된-네이티브-패키지-만들기--개발용)를 사용한다. 개발 원본에서 helper·viewer·템플릿 빌드 도구를 직접 실행하지 않는다. 통합 도구가 만든 새로운 `source-copy` 안에서만 하위 도구를 사용한다. `tools/release.py --version 1.18.0 --build 19`은 이미 준비한 새 사본에서 템플릿과 편집기를 만드는 하위 단계이며, 기존 `release` 디렉터리가 있으면 거절한다. `gameplayer` 태그는 플레이어에서 편집기의 내보내기 템플릿을 제외한다.

통합 도구는 마지막에 `tools/verify_release.py --version 1.18.0 --build 19`을 호출해 버전·체크섬·아키텍처·서명·내장 UI/viewer/플레이어·라이선스를 대조한다. 별도로 검사할 때도 버전/빌드 번호와 해당 사본의 `--root`를 명시한다. 현재 소비자 기준은 템플릿 계약4·출시 표시 기능1·프로젝트13·장면12·메시2·UI 통신1·엔진/작업 통신6·컴파일 행동3·UI 런타임1이다. 제품의 프로젝트13 실행 거절은 별개로 유지한다. 새 현재 검증기는 Windows VERSIONINFO도 요구하며, 이전 패키지는 당시 동결한 검증기와 기록으로 보존한다. 명시한 과거 계약2 검사는 현재 지원으로 표시하지 않는다. 실제 OS·GPU 실행은 별도 검사다. `tests/behavior_export.py`, `tests/expressions_export.py`, `tests/functions_export.py`, `tests/project_functions_export.py`, `tests/properties_export.py`, `tests/timeline_export.py`는 Mac에서 실행하며 세 대상의 데이터를 검사하고 내보낸 Mac 게임으로 행동·수식·레벨/공용 함수·속성 조회·대기/취소/보간·레벨 이동·재시작·원본 보존을 검증한다. 앱에서 여는 도움말은 `web/native-help.ko.txt`이므로 `web/manual.html`과 함께 갱신한다.

`--native-smoke`는 임시 프로젝트로 실제 네이티브 창, GPU와 플레이 세션을 검사한다. `--desktop-pipe`는 테스트 클라이언트를 입출력 파이프에 직접 연결한다. 기존 웹 편집기를 점검할 때만 `--serve --data-dir <임시 폴더>`로 인증된 루프백 진단 서버를 열 수 있다. 일반 실행과 네이티브 창의 엔진 통신에는 HTTP 리스너가 없다.
