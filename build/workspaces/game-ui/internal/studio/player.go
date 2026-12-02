package studioapp

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"

	"vibereal.studio/editor/internal/enginehost"
	"vibereal.studio/editor/internal/gamebundle"
)

// PlayerMain is the entry point of the prebuilt game runtime. It reads only
// the exported game and uses a per-run scratch directory for native helpers.
func PlayerMain(files fs.FS) {
	pipe := flag.Bool("player-pipe", false, "verify a packaged game over standard streams")
	smoke := flag.Bool("native-smoke", false, "verify the packaged game window and live GPU frames; UI needs an unobscured opaque-solid sample (text/image visuals require separate acceptance)")
	backend := flag.String("backend", "auto", "native graphics API (auto, metal, d3d11 or opengl)")
	flag.Parse()
	if err := runPlayer(files, *backend, *pipe, *smoke); err != nil {
		fmt.Fprintln(os.Stderr, err)
		if !*pipe && !*smoke {
			showError(err.Error())
		}
		os.Exit(1)
	}
}

func runPlayer(files fs.FS, backend string, pipe, smoke bool) error {
	if !supportsGPUForDesktop(backend) {
		return errors.New("이 컴퓨터에서 사용할 수 없는 그래픽 API입니다.")
	}
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	return runPackagedPlayer(files, executable, backend, pipe, smoke)
}

// Both native and pipe modes enter here. Admission must precede scratch,
// engine and helper setup even when a package was not made by this exporter.
func runPackagedPlayer(files fs.FS, executable, backend string, pipe, smoke bool) error {
	raw, err := gamebundle.ReadProject(executable)
	if err != nil {
		return fmt.Errorf("게임 데이터를 열 수 없습니다. %w", err)
	}
	project, err := parsePackagedProject(raw)
	if err != nil {
		return fmt.Errorf("게임 프로젝트를 읽을 수 없습니다. %w", err)
	}
	if err := project.checkGameUIRuntime(); err != nil {
		return fmt.Errorf("게임 프로젝트를 실행할 수 없습니다. %w", err)
	}
	directory, err := os.MkdirTemp("", "vibereal-game-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(directory)
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	host := enginehost.New(playbackEngineConfig())
	defer host.Close()
	app := &studio{game: &project, gameBackend: backend, gameExecutable: executable, hostEngine: host, jobSlots: make(chan struct{}, 4), dir: directory, files: files}
	defer app.closeJobs()
	if pipe {
		return app.desktop(ctx, os.Stdin, os.Stdout)
	}
	return app.launchNative(ctx, smoke)
}

func parsePackagedProject(raw []byte) (GameProject, error) {
	// Saved files14/15 are editor envelopes. A game must contain the compiled
	// core advertised by the runtime contract, even if it was hand assembled.
	var header struct {
		Version int `json:"version"`
	}
	if json.Unmarshal(raw, &header) == nil && (header.Version == gameReleaseFileVersion || header.Version == gameSaveFileVersion) {
		return GameProject{}, fmt.Errorf("프로젝트 저장 파일 형식 %d는 게임 실행 데이터가 아닙니다. 편집기에서 게임을 다시 내보내세요.", header.Version)
	}
	return parseProject(raw)
}

func playerBinary(directory, name string) (string, error) {
	if runtime.GOOS == "darwin" {
		executable, err := os.Executable()
		if err != nil {
			return "", err
		}
		helper := filepath.Join(filepath.Dir(executable), "GameUI")
		info, err := os.Stat(helper)
		if err != nil || !info.Mode().IsRegular() {
			return "", errors.New("게임 창 실행 파일을 찾을 수 없습니다. 배포한 .app 전체를 복사하세요.")
		}
		return helper, nil
	}
	return desktopBinary(directory, name)
}

// Playback keeps the same simulation and portal coordinator as the editor,
// with an explicit command set that cannot mutate or persist the project.
func (d *desktop) handleGame(op desktopInput) error {
	switch op.Type {
	case "ready":
		if len(d.scene) != 0 {
			d.state("플레이")
			d.restoreReadyGeometry()
			return nil
		}
		d.project = *d.app.game
		d.project.ActiveLevelID = d.project.StartLevelID
		view, err := d.project.view(d.project.ActiveLevelID)
		if err != nil {
			return err
		}
		d.scene, err = json.Marshal(view)
		if err != nil {
			return err
		}
		d.version++
		d.bake()
		return d.startPlay(d.project.StartLevelID)
	case "play", "playGame":
		if len(d.scene) == 0 {
			return errors.New("게임을 준비하고 있습니다.")
		}
		if err := d.startPlay(d.project.StartLevelID); err != nil {
			d.stop()
			d.state(err.Error())
			return err
		}
		return nil
	case "stop":
		// A native device can fail before a runtime token exists, including in
		// legacy games. Stop is available in the player without granting any
		// authoring commands or automatically restarting gameplay on ready.
		d.stop()
		d.state("플레이를 중지했습니다. 다시 시작할 수 있습니다.")
		return nil
	case "input":
		if d.run != "" || d.wantPlay {
			d.receiveInput(op)
			return d.forwardInput()
		}
		return nil
	case "licenses":
		data, err := fs.ReadFile(d.app.files, "licenses.txt")
		if err != nil {
			return err
		}
		d.send(fields{"type": "document", "title": "오픈소스 라이선스", "text": string(data)})
		return nil
	default:
		return errors.New("게임 실행 중 사용할 수 없는 요청입니다.")
	}
}
