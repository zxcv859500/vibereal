# Vibereal Studio

Vibereal Studio is a desktop editor for creating 3D games. Build connected scenes, add physics and interactive rules with Korean-language commands or visual editing, test in the editor, and export desktop games.

The product source lives at the repository root; `build/` holds archived QA data and test fixtures.

## Run

Requires Go 1.26 or newer. Node.js 20 or newer is needed to run the JavaScript tests.

```sh
go run .
go test ./...
node --test tests/*.test.cjs
```

## Docs

- [User manual](web/manual.html)
- [Design overview](docs/DESIGN.ko.md)
- [Dependencies and platform requirements](docs/DEPENDENCIES.ko.md)
- [Remaining work](docs/REMAINING-WORK.ko.md)
