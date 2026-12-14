package studioapp

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	nativebin "vibereal.studio/editor/native/bin"
)

// The platform editor owns its window, GPU device and IME controls. In the app
// bundle its signed executable is a sibling helper. Portable EXEs carry a copy.
func (a *studio) launchNative(ctx context.Context, smoke bool, openProject string) error {
	name := "studio"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	var path string
	var err error
	if a.game != nil {
		path, err = playerBinary(a.dir, name)
	} else {
		path, err = desktopBinary(a.dir, name)
	}
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	args := []string{"--backend", readDesktopGPU(a.dir)}
	if a.game != nil {
		args = []string{"--game", "--backend", a.gameBackend}
		if a.gameExecutable != "" {
			iconSource := a.gameExecutable
			if runtime.GOOS == "darwin" {
				iconSource = filepath.Join(filepath.Dir(a.gameExecutable), "..", "Resources", "Game.icns")
			}
			args = append(args, "--game-icon-source", iconSource)
		}
	}
	if smoke {
		flag := "--smoke-session"
		if a.game != nil {
			flag = "--smoke-game"
		}
		args = append(args, flag)
		var end context.CancelFunc
		ctx, end = context.WithTimeout(ctx, 45*time.Second)
		defer end()
	}
	if openProject != "" {
		args = append(args, "--open-project", openProject)
	}
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Stderr = os.Stderr
	fromUI, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	toUI, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		return err
	}
	previousOpenPath := a.initialOpenPath
	a.initialOpenPath = ""
	if openProject != "" {
		if absolute, absErr := filepath.Abs(openProject); absErr == nil {
			a.initialOpenPath = filepath.Clean(absolute)
		} else {
			a.initialOpenPath = filepath.Clean(openProject)
		}
	}
	defer func() { a.initialOpenPath = previousOpenPath }()
	controllerErr := a.desktop(ctx, fromUI, toUI)
	toUI.Close()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	// A disconnected UI keeps the cause visible and disables editing. Its
	// workers and the engine have already been stopped; leave the error window
	// available until the user closes it. Smoke/parent cancellation stays bounded.
	if controllerErr != nil && !smoke && ctx.Err() == nil {
		select {
		case <-done:
		case <-ctx.Done():
			cancel()
			<-done
		}
		return controllerErr
	}
	select {
	case childErr := <-done:
		if childErr != nil && controllerErr == nil {
			return fmt.Errorf("네이티브 창 종료: %w", childErr)
		}
	case <-time.After(2 * time.Second):
		cancel()
		<-done
		if smoke && controllerErr == nil {
			return errors.New("네이티브 창이 종료 요청을 처리하지 못했습니다.")
		}
	}
	return controllerErr
}

func desktopBinary(dataDir, name string) (string, error) {
	if runtime.GOOS == "darwin" {
		exe, _ := os.Executable()
		if filepath.Base(exe) == "Vibereal" && filepath.Base(filepath.Dir(exe)) == "MacOS" {
			helper := filepath.Join(filepath.Dir(exe), "..", "Helpers", "Vibereal Studio.app", "Contents", "MacOS", "StudioUI")
			if info, err := os.Stat(helper); err == nil && info.Mode().IsRegular() {
				return helper, nil
			}
		}
	}
	data, err := nativebin.Read(name)
	if err != nil {
		return "", errors.New("이 플랫폼용 네이티브 편집기가 없습니다.")
	}
	digest := sha256.Sum256(data)
	dir := filepath.Join(dataDir, "native-ui", fmt.Sprintf("%x", digest[:8]))
	if err = os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, name)
	old, err := os.ReadFile(path)
	if err != nil || sha256.Sum256(old) != digest {
		tmp, err := os.CreateTemp(dir, ".studio-*")
		if err != nil {
			return "", err
		}
		defer os.Remove(tmp.Name())
		if _, err = tmp.Write(data); err == nil {
			err = tmp.Chmod(0700)
		}
		closeErr := tmp.Close()
		if err != nil {
			return "", err
		}
		if closeErr != nil {
			return "", closeErr
		}
		if err = os.Rename(tmp.Name(), path); err != nil {
			return "", err
		}
	}
	return path, nil
}
