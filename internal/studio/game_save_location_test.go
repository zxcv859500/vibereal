package studioapp

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"vibereal.studio/editor/internal/gameidentity"
	"vibereal.studio/editor/internal/gamerelease"
	"vibereal.studio/editor/internal/savegame"
)

func TestPortableGameSaveRootAvoidsMacAppBundleAndTracksExecutableFolder(t *testing.T) {
	macBase := t.TempDir()
	macExecutable := filepath.Join(macBase, "Adventure.app", "Contents", "MacOS", "Game")
	if err := os.MkdirAll(filepath.Dir(macExecutable), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(macExecutable, []byte("executable"), 0700); err != nil {
		t.Fatal(err)
	}
	root, err := portableGameSaveRoot(macExecutable, "darwin")
	if err != nil || root != filepath.Join(macBase, "Vibereal Saves") {
		t.Fatalf("Mac app data root %q, want sibling outside sealed app: %v", root, err)
	}

	windowsFolder := t.TempDir()
	windowsExecutable := filepath.Join(windowsFolder, "Game.exe")
	if err := os.WriteFile(windowsExecutable, []byte("executable"), 0700); err != nil {
		t.Fatal(err)
	}
	root, err = portableGameSaveRoot(windowsExecutable, "windows")
	if err != nil || root != filepath.Join(windowsFolder, "Vibereal Saves") {
		t.Fatalf("Windows game data root %q: %v", root, err)
	}
	if root == windowsExecutable || filepath.Dir(root) != windowsFolder {
		t.Fatal("portable saves escaped the game folder")
	}
}

func TestPortablePlayerSaveStoreUsesAuthoredRootWithoutChangingEditorDefault(t *testing.T) {
	gameDir := t.TempDir()
	executable := filepath.Join(gameDir, "Game")
	if err := os.WriteFile(executable, []byte("executable"), 0700); err != nil {
		t.Fatal(err)
	}
	d := &desktop{app: &studio{game: &GameProject{PlayerSaveLocation: gamerelease.SaveLocationPortable}, gameExecutable: executable}}
	id, err := gameidentity.New()
	if err != nil {
		t.Fatal(err)
	}
	store, err := d.openSavegameStore(context.Background(), id, savegame.ScopePlayer)
	if err != nil {
		t.Fatal("open portable player store:", err)
	}
	if err = store.Close(); err != nil {
		t.Fatal(err)
	}
	idText, err := id.String()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(gameDir, "Vibereal Saves", "Savegames", "v1", "player", idText)
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		t.Fatalf("portable root was not created: %v", err)
	}
	if _, err := os.Stat(filepath.Join(gameDir, "Vibereal Saves", "Savegames", "v1", "editor", idText)); !os.IsNotExist(err) {
		t.Fatalf("player open created an editor store: %v", err)
	}
	if d.app.game.PlayerSaveLocation != gamerelease.SaveLocationPortable {
		t.Fatal("opening the player store changed authored settings")
	}
}

func TestPortableSaveRootRejectsNonAbsoluteAndMissingExecutables(t *testing.T) {
	for _, executable := range []string{"relative/Game", filepath.Join(t.TempDir(), "missing")} {
		if _, err := portableGameSaveRoot(executable, "linux"); err == nil {
			t.Fatalf("accepted invalid executable path %q", executable)
		}
	}
}
