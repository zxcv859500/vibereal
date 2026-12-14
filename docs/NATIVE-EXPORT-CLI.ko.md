# 네이티브 게임 명령행 내보내기 · 개발 계약

2026년 12월 2일. **명령행 소스 구현과 앞선 미배포1.17 QA 패키지의 CPU 검증을 마쳤으며 공식 1.13 배포에는 포함되지 않는다. 실제 Windows 셸·지원 기기 인수는 남아 있다.** BUILD-05의 제작자용 일괄 내보내기와 엔진 배포 버전 일치를 추적한다. 현재 [게임 출시 설정](GAME-RELEASE-CONTRACT.ko.md)의 이름·아이콘·버전·빌드를 같은 내보내기에 통합했다. 새 계약4의 QA1.18.0 build19는 전체 빌드·정적 검사와 세 대상12개 출시 산출물·기존CLI34개·Mac 게임 CPU 실행 검사를 통과했으며 전체 gameplayer·같은 소스의 분할 race·vet도 마쳤으며 실제 기기 인수와 구분한다. 창·품질·입력·저장 위치, 설치·업데이트와 게시자 서명도 남은 작업이다.

## 제작자가 사용하는 명령

```text
Vibereal --export-native --project FILE --target TARGET --output NEW_DIRECTORY
```

저장된 프로젝트 파일 하나를 읽어 게임 실행 파일을 만든다. 편집기를 띄우거나 AI에 연결할 필요가 없고 추가 컴파일러도 요구하지 않는다. 편집기에서 저장하지 않은 변경은 포함하지 않는다. `TARGET`은 `macos-universal`, `windows-amd64`, `windows-arm64`, `all` 중 하나다. `all`은 같은 프로젝트 스냅샷으로 Mac→Windows x64→Windows ARM64 순서로 내보낸다.

출력은 **아직 존재하지 않는 새 폴더**여야 하며 부모 폴더는 이미 있어야 한다. 기존 파일·폴더·심볼릭 링크를 덮어쓰는 옵션은 없다. 프로젝트 원본과 편집기 설정·자동 저장 파일은 수정하지 않는다. 플레이어가 별도로 설치된 편집기나 프로젝트 파일 없이 실행되는 기존 네이티브 배포 형식을 유지한다.

| 대상 | 새 출력 폴더 안의 파일 |
| --- | --- |
| `macos-universal` | `Game-macOS-Universal.zip` — 출시 이름의 `.app` 포함. 출시 이름이 비어 있으면 프로젝트 이름 사용 |
| `windows-amd64` | `Game-Windows-x64.exe` |
| `windows-arm64` | `Game-Windows-ARM64.exe` |
| 공통 | `export-report.json` — 포함 에셋 목록, 데이터·산출물 크기, 대상별 결과와 해시 |

새 게임 UI를 저장한 **프로젝트 형식13은 UI 유무와 관계없이 거절**한다. 형식13 플레이·내보내기 제한을 우회하거나 UI를 버리는 옵션은 없다. 기존 GUI 내보내기와 같은 전체 프로젝트 검증·배포 사본 컴파일·시작 레벨·사용 에셋 수집·템플릿 계약/해시 검사를 사용한다.

## 입력·진입 경계

프로젝트·대상·출력 옵션은 필수다. 중복 옵션, 남은 위치 인수, 지원하지 않는 대상, GUI/진단 실행 옵션과의 혼용은 사용법 오류다. `--serve=false`, `--desktop-pipe=false`, `--port=0`처럼 기본값을 명시한 경우도 혼용으로 처리한다. 출력 옵션만 지정해 편집기로 잘못 진입하지 않도록 한다.

사용법·입력 파일·프로젝트 형식과 실행 허용 검사를 먼저 수행한다. 프로젝트는 최대32MiB의 일반 파일에서 한 번 읽고 그 바이트의 SHA-256을 기록한다. 이 초기 검사를 통과하지 못하면 출력 폴더를 만들지 않는다. 통과 후 새 출력 폴더를 독점 생성하고 대상별 내보내기를 수행한다.

명령행 분기는 설정 폴더 생성·프로젝트 잠금·자격 증명 저장소·엔진/작업 프로세스·네이티브 창·선택적 HTTP 서버를 초기화하기 전에 실행한다. 내보내는 프로젝트에 편집기의 자격 증명이나 설정을 포함하지 않는다.

## 결과와 실패 보존

| 종료 코드 | 의미 |
| --- | --- |
| `0` | 요청한 모든 대상과 최종 보고서 저장 성공. 도움말도 `0`. |
| `1` | 입력·프로젝트·템플릿·내보내기·보고서 저장 오류. |
| `2` | 옵션 사용법 오류. |
| `130` | 취소 신호로 중단. |

진단은 stderr, 최종 JSON 결과는 stdout으로 보낸다. 도움말 출력은 예외다. 출력 폴더가 생성되고 보고서·stdout 쓰기에 성공한 작업에서는 최종 stdout과 `export-report.json`을 같은 내용으로 제공한다. 초기 거절은 stdout에 실패 결과를 내지만 출력 폴더는 만들지 않는다. 보고서나 stdout을 기록하지 못하면 stderr로 알리고 성공 코드를 반환하지 않는다. stdout 실패는 가능한 경우 디스크 보고서에도 실패로 남기며 끊어진 출력 스트림에 완전한 JSON을 보장하지 않는다.

보고서 형식은 `version: 3`이며 전체 `status`는 `running`, `succeeded`, `failed`, `cancelled`다. 원본 절대 경로인 `project`, `requestedTarget`, 출력 절대 경로인 `output`, 원본 `sourceSHA256`·`sourceBytes`, 압축 해제한 배포 사본의 `projectDataBytes`·`projectDataSHA256`, 실제 포함된 `assetCount`·`assets`·`assetJSONBytes`, 완료 산출물의 합계 `completedOutputBytes`, `targets`와 필요한 오류 설명을 포함한다. 에셋별 항목은 ID·이름·종류·개별 JSON 크기와 기본색 이미지 의존 ID를 제공한다. 대상별로 `target`, `file`, `status`, 성공 파일의 `sha256`·`outputBytes`, `projectDataStoredBytes`·`projectDataCompression` 또는 오류를 기록한다. `projectDataStoredBytes`는 게임 데이터 blob 크기이며 EXE footer나 ZIP 항목 헤더를 포함하지 않는다. 대상 상태에는 아직 시작하지 않은 `pending`도 있다. 에셋 목록과 압축 해제한 게임 데이터의 크기·해시는 한 번 준비해 모든 대상 writer가 공유하는 실제 배포 payload를 기준으로 하며, 완성 파일에서 다시 읽은 내용·크기·해시가 준비한 payload와 다르면 실패 처리한다. Windows는 gzip을 붙인 전체 EXE overlay가 더 작아질 때만 압축을 사용하고, 그렇지 않으면 기존 raw 형식을 유지한다. 새 Windows 템플릿은 raw와 gzip을 모두 읽는다. Mac은 `game.json` ZIP 항목의 실제 데이터 크기와 `deflate` 또는 `none`을 보고한다. 32 MiB 상한은 압축하지 않은 프로젝트 데이터에 적용된다. `projectDataSize.limitBytes`는 이 상한, `remainingBytes`는 상한까지 남은 바이트, `exceededBytes`는 초과 바이트를 표시한다. 상위 `largestAssets` 최대 5개는 배포 사본 안의 에셋 JSON 크기 내림차순이다. 초과하면 출력 폴더와 실패 보고서를 보존하지만 대상 템플릿을 열거나 산출물 파일을 만들지 않는다. 이 크기 한도는 ZIP/EXE 전체 크기나 저장 payload 크기를 뜻하지 않는다. 사용법 오류에서 아직 정규화하지 않은 경로는 입력값 또는 빈 문자열이다. 프로젝트 본문·자격 증명을 보고서에 복사하지 않는다.

출력 폴더 생성 후 실패·취소하면 이번 폴더와 보고서, 이미 완성된 대상 파일을 보존한다. 전체 성공은 반드시 전체 `status: succeeded`와 종료 코드0으로 확인한다. 실패 결과를 재사용하지 않고 새 출력 경로로 재시도한다. 내보내는 파일은 기존 writer의 같은 폴더 임시 파일→완성/동기화→교체 절차를 거치며 실패 중인 임시 파일은 정리한다. 강제 종료·전원 손실에서는 마지막 기록이 `running`일 수 있으며 이를 성공으로 해석하지 않는다.

## Windows 실행과 버전 정보

Windows 편집기는 GUI 실행 파일이므로 호출하는 자동화 도구가 **프로세스 종료를 기다리고 stdout·stderr를 명시적으로 수집**해야 한다. 일반 터미널이 기다리는 방식과 콘솔 연결은 실제 Windows에서 별도 확인한다. Mac에서도 `.app` 자체가 아니라 `Contents/MacOS/Vibereal` 실행 파일을 호출한다. 이 번들 실행 파일은 `--export-native` 인수를 내부 Go 호스트에 전달하고 종료 코드·stdout·stderr를 그대로 돌려준다.

PowerShell 자동화에서는 `Start-Process`의 `-Wait`, `-PassThru`, `-RedirectStandardOutput`, `-RedirectStandardError`로 종료와 출력을 수집할 수 있다. 공백이 있는 경로의 따옴표도 인자 문자열에 포함한다. 이는 호출 방법이며 이 제품의 실제 Windows 실행 인수를 대신하지 않는다. [Microsoft Start-Process 문서](https://learn.microsoft.com/en-us/powershell/module/microsoft.powershell.management/start-process?view=powershell-7.5)

패키징의 `--version M.m.p --build B`는 엔진 배포 식별자다. Windows 편집기·게임 런타임·화면 구동부·기본 GPU viewer의 VERSIONINFO와 Mac 편집기/도우미 앱 정보에 같은 식별자를 전달한다. Windows 숫자 버전은 `M,m,p,B`, 문자열 FileVersion은 `M.m.p.B`, ProductVersion은 `M.m.p`다. 버전 성분은0..65535, build는1..65535이며 범위를 넘으면 생성 전에 거절하고 숫자를 잘라 쓰지 않는다.

이 범위는 Windows 고정 버전의 네16비트 성분에 맞춘다. [Microsoft VERSIONINFO 문서](https://learn.microsoft.com/en-us/windows/win32/menurc/versioninfo-resource)

내보내기 전 Windows 템플릿의 ProductName은 엔진 제품이며 FileDescription으로 편집기·플레이어·화면 구동부 역할을 구분한다. 출시 설정 통합본은 최종 게임 EXE의 이름·버전·빌드·아이콘을 프로젝트 설정으로 바꾸고 원래 엔진 식별자를 별도 필드에 보존한다. Mac 게임에도 출시 이름·버전·빌드를 적용한다. 새 기본 게임 버전은1.0.0/build1이며 앞선1.17 QA의 Mac 게임1.0/build1 결과와 구분한다. CLI의 바깥 ZIP/EXE 고정 이름은 바꾸지 않는다. 엔진 식별자나 출시 설정만으로 게시자 서명·공증·신뢰된 배포가 완료되지 않는다.

Windows project gzip decoder를 포함한 네이티브 템플릿 계약은 6이며 `windowsProjectCompressionVersion: 1`을 요구한다. 내보내기 전 이 계약과 해시를 확인하므로 구형 Windows 실행 파일을 새 gzip 형식 지원본으로 취급하지 않는다. 출시 설정의 정적 검증기는 별도로 계약4와 출시 표시 기능1을 요구하며 버전 리소스가 없거나 맞지 않으면 실패한다. 기존의 명시적인 과거 계약2/4/5 검사는 해당 시점의 리소스 기능을 과거 결과로만 구분한다. 앞선 QA 패키지는 당시 동결한 검증기와 근거로 보존하며 새 검사 정책의 성공이나 현재 배포 후보로 소급해서 표시하지 않는다.

## 완료를 확인할 시나리오

실제 새 편집기 실행 파일에서 세 단일 대상과 `all`을 호출해 ZIP/PE·프로젝트 payload·시작 레벨·공용 에셋·원본 해시와 기존 파이프 내보내기 결과를 대조한다. 한글·공백 경로, 잘못된 옵션·입력·32MiB 초과·형식13·기존 출력·대상 중간 실패·취소·보고서 저장 실패를 검사한다. 출력 실패가 원본·기존 결과·사용자 설정을 바꾸지 않는지 확인한다.

Windows 버전은 리소스 생성 코드만 보지 않고 실제 viewer/helper/editor/player PE와 압축 템플릿 안의 숫자·문자열·역할, 내장된 helper까지 검사한다. 아이콘·manifest·폰트·액터 자료도 보존한다. 실제 지원 장치에서의 GUI/GPU·Windows 셸·Intel Mac 게임 실행·제공자·서명/공증 인수는 CPU 검사나 교차 컴파일과 별도로 기록한다. 구현과 검증 결과는 [로드맵](ROADMAP.ko.md#게임-ui--데이터와-공통-배치-구현-중미배포)에 갱신한다.
