package studioapp

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"vibereal.studio/editor/internal/gameidentity"
	"vibereal.studio/editor/internal/gamerelease"
	"vibereal.studio/editor/internal/savegame"
)

func (d *desktop) openSavegameStore(ctx context.Context, id gameidentity.ID, scope savegame.Scope) (*savegame.Store, error) {
	if scope != savegame.ScopePlayer || d == nil || d.app == nil || d.app.game == nil {
		return savegame.OpenDefault(ctx, id, scope)
	}
	location := d.app.game.PlayerSaveLocation
	if location == "" {
		location = gamerelease.DefaultSaveLocation
	}
	if location == gamerelease.SaveLocationUserData {
		return savegame.OpenDefault(ctx, id, scope)
	}
	if location != gamerelease.SaveLocationPortable {
		return nil, errors.New("게임 실행 데이터의 기본 저장 위치가 잘못되었습니다.")
	}
	root, err := portableGameSaveRoot(d.app.gameExecutable, runtime.GOOS)
	if err != nil {
		return nil, err
	}
	store, err := savegame.OpenAt(ctx, root, id, scope)
	if errors.Is(err, os.ErrPermission) {
		return nil, fmt.Errorf("게임 옆 이동식 저장 폴더를 열 수 없습니다. 게임 폴더가 쓰기 가능한지 확인하세요: %w", err)
	}
	return store, err
}

func portableGameSaveRoot(executable, goos string) (string, error) {
	if !filepath.IsAbs(executable) || filepath.Clean(executable) != executable {
		return "", savegame.ErrUnsafePath
	}
	resolved, err := filepath.EvalSymlinks(executable)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", savegame.ErrUnsafePath
	}
	directory := filepath.Dir(resolved)
	if goos == "darwin" && filepath.Base(directory) == "MacOS" && filepath.Base(filepath.Dir(directory)) == "Contents" {
		// The runtime is signed inside Game.app. Keep mutable data outside the
		// bundle so writing a save does not alter the sealed application.
		appBundle := filepath.Dir(filepath.Dir(directory))
		directory = filepath.Dir(appBundle)
	}
	return filepath.Join(directory, "Vibereal Saves"), nil
}
