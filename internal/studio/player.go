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
	smoke := flag.Bool("native-smoke", false, "verify the packaged game window and live GPU frames")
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
	raw, err := gamebundle.ReadProject(executable)
	if err != nil {
		return fmt.Errorf("게임 데이터를 열 수 없습니다. %w", err)
	}
	project, err := parseProject(raw)
	if err != nil {
		return fmt.Errorf("게임 프로젝트를 읽을 수 없습니다. %w", err)
	}
	directory, err := os.MkdirTemp("", "vibereal-game-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(directory)
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	host := enginehost.New(enginehost.Config{ValidateContext: validatePlaybackContext})
	defer host.Close()
	app := &studio{game: &project, gameBackend: backend, hostEngine: host, jobSlots: make(chan struct{}, 4), dir: directory, files: files}
	defer app.closeJobs()
	if pipe {
		return app.desktop(ctx, os.Stdin, os.Stdout)
	}
	return app.launchNative(ctx, smoke)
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
