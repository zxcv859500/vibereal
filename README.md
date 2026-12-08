# Vibereal Studio

한국어 문장과 시각 편집으로 3D 싱글 플레이 게임을 만들고, 플레이한 뒤 웹·macOS·Windows로 내보내는 데스크톱 제작 도구입니다.

`internal/studio/`는 Go 편집기, `web/`는 편집 UI와 게임 런타임, `native/desktop/`는 플랫폼 앱 연동을 담습니다.

Go 1.26 이상이 필요합니다. macOS·Windows 데스크톱은 `go run .`, Linux 브라우저 모드는 `go run . --serve`를 실행하고 출력된 localhost 주소를 여세요.

[사용 설명서](web/manual.html) · [제품·설계 개요](docs/DESIGN.ko.md)
