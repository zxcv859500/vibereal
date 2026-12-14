# Windows 선택 설치와 프로젝트 연결

Windows 배포에는 실행 파일만 사용하는 portable 경로와, 현재 사용자 계정에 설치하는 선택 경로가 있다. portable `.exe`는 기존과 같은 위치에서 계속 실행할 수 있다. 설치 ZIP에는 같은 실행 파일, 설치·제거 스크립트와 이 안내를 넣는다.

## 현재 사용자 설치

ZIP의 파일을 쓰기 가능한 폴더에 모두 압축 해제한 뒤 PowerShell에서 실행한다.

```powershell
.\Install-ViberealStudio.ps1
```

기본 실행 정책이 스크립트를 막으면 다음 명령으로 해당 설치만 실행한다.

```powershell
powershell.exe -NoProfile -ExecutionPolicy Bypass -File .\Install-ViberealStudio.ps1
```

설치 위치는 `%LOCALAPPDATA%\Programs\Vibereal Studio`이며 관리자 권한은 필요하지 않다. 시작 메뉴 바로 가기와 앱 제거 항목을 만들고 `.vibereal` 파일에 Vibereal Studio를 `Open with` 선택지로 등록한다. 현재 기본 앱은 바꾸지 않는다. 기본 앱으로 정하려면 **Settings → Apps → Default apps → Choose a default by file type → `.vibereal`**에서 선택한다. 이후 탐색기에서 프로젝트를 열면 저장된 프로젝트를 편집기로 불러온다.

## 제거와 데이터

**Settings → Apps → Installed apps**에서 Vibereal Studio를 제거하거나 설치 폴더의 `Uninstall-ViberealStudio.ps1`을 실행한다. 제거 전에 편집기를 닫는다. 설치 파일과 이 앱의 Open with 등록만 제거하며 프로젝트, 사용자 설정, 세이브 파일은 보존한다. portable 저장 경로가 설치 폴더 안에 있으면 `Vibereal Saves` 폴더도 남긴다. 제거 후 설치 폴더가 비어 있을 때만 폴더를 없앤다.

이 portable 실행 파일은 Windows 게시자 서명 전 빌드다. BUILD-03의 서명·깨끗한 기기 인수는 별도 조건으로 남아 있다.
