# Vibereal Studio

Vibereal Studio is a desktop tool for making 3D games with Korean-language commands and visual editing. Build a project from connected levels, place objects and physics components, add event-driven rules, and play the result in the editor. Native game export is part of the project.

![Vibereal Studio editor](docs/studio.png)

## What you can make

- Multi-level games connected by portals, with shared models and project data.
- Interactive scenes with physics, triggers, variables, and event-condition-action rules.
- Games that can be tested in the editor and exported for supported desktop platforms.

Start with the [Portal Trail example](examples/Portal-Trail.vibereal.json) or read the [user manual](web/manual.html).

## Develop from source

The repository root is the single product source tree. `build/` holds historical QA material and explicitly included test fixtures; it is not a second copy of the application.

Requirements: Go 1.26+ and Node.js 20+ for the JavaScript test suite. See the [dependency inventory](docs/DEPENDENCIES.ko.md) for tools and platform-specific requirements.

```sh
go run .
go test ./...
go vet ./...
node --test tests/*.test.cjs
```

Native GUI, GPU, and packaged-game checks depend on the target platform. The current implementation status and outstanding acceptance work are tracked in [remaining work](docs/REMAINING-WORK.ko.md).

## Project layout

| Path | Contents |
| --- | --- |
| `internal/` | Studio, project, engine-host, and game-player code |
| `native/` | Desktop UI and platform-specific integration |
| `web/` | Scene formats, rendering, runtime, and bundled web resources |
| `tests/` | Go, JavaScript, native-helper, and integration checks |
| `examples/` | Editable sample projects and assets |
| `docs/` | User, design, contract, migration, and verification guides |
| `build/` | Historical QA material and approved fixtures |

## Further reading

- [User manual](web/manual.html)
- [Design overview](docs/DESIGN.ko.md)
- [Remaining work and acceptance criteria](docs/REMAINING-WORK.ko.md)
- [Roadmap and implementation history](docs/ROADMAP.ko.md)
- [Dependencies and platform requirements](docs/DEPENDENCIES.ko.md)
- [Cloud development and preserved QA data](docs/CLOUD-MIGRATION.ko.md)
