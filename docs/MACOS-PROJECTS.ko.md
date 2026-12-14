# macOS에서 `.vibereal` 프로젝트 열기

Vibereal Studio macOS 앱은 `.vibereal` 파일 형식을 등록합니다. Finder에서 프로젝트를 열면 Vibereal Studio가 실행 중인 경우 현재 편집기로 파일을 전달하고, 앱이 막 시작되는 중이면 편집기 준비 뒤에 파일을 엽니다. 앱이 꺼져 있으면 프로젝트 파일을 열어 앱을 시작할 수 있습니다.

1. `Vibereal Studio.app`을 응용 프로그램 폴더에 둡니다.
2. Finder에서 `.vibereal` 파일을 엽니다. macOS에서 앱을 선택하라고 하면 Vibereal Studio를 고릅니다.
3. 다른 앱이 이미 연결된 경우 **정보 가져오기 → 다음으로 열기 → Vibereal Studio → 모두 변경**으로 기본 앱을 선택할 수 있습니다.

Vibereal Studio는 파일 연결을 광고하지만 macOS 사용자의 기본 앱 선택을 대신 바꾸지 않습니다. 한 번의 열기 요청에는 프로젝트 파일 하나를 엽니다. 여러 파일을 한꺼번에 열라는 요청은 거절합니다.

이 동작은 macOS 앱 번들의 Launch Services 등록과 AppKit 파일 열기 이벤트를 사용합니다. Linux에서는 plist·소스 계약과 Go 편집기 메시지 경로를 검사할 수 있지만, 실제 Finder 등록·앱 활성화·첫 실행·기존 실행 앱 전달은 macOS에서 확인해야 합니다. 이 문서는 공증·배포자 서명 상태를 보증하지 않습니다.
