package studioapp

import (
	"context"
	"os"
	"path/filepath"
	"strings"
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

func TestRuntimeSaveSlotRefreshUsesPortablePlayerStore(t *testing.T) {
	setStudioTestUserConfigDir(t)
	gameDir := t.TempDir()
	executable := filepath.Join(gameDir, "Game")
	if err := os.WriteFile(executable, []byte("executable"), 0700); err != nil {
		t.Fatal(err)
	}
	id, err := gameidentity.New()
	if err != nil {
		t.Fatal(err)
	}
	project := releaseProjectFixture(t, 12)
	project.Identity = &gameidentity.Settings{Version: gameidentity.SettingsVersion, GameID: id, DataVersion: 1, SaveEnabled: true}
	d := &desktop{ctx: t.Context(), app: &studio{game: &project, gameExecutable: executable}, project: project}
	store, err := d.openSavegameStore(t.Context(), id, savegame.ScopePlayer)
	if err != nil {
		t.Fatal("open portable player store:", err)
	}
	metadata := savegame.Metadata{GameID: id, Slot: "manual-1", Label: "portable slot", SavedAt: "2026-12-14T12:00:00Z", LevelID: project.StartLevelID, ContentHash: strings.Repeat("a", 64), DataVersion: 1, RuntimeVersion: 1}
	commit, err := store.Save(t.Context(), "manual-1", "", metadata, []byte("checkpoint"))
	closeErr := store.Close()
	if err != nil || closeErr != nil || !commit.Committed {
		t.Fatal("save portable player slot:", err, closeErr)
	}
	snapshot, err := d.inspectRuntimeSaveSlots(t.Context(), project, "inspect_portable_save")
	if err != nil || snapshot.Slots[0].Status != "valid" || snapshot.Slots[0].Current == nil || snapshot.Slots[0].Current.Label != "portable slot" {
		t.Fatalf("runtime refresh did not read the portable player save: %+v, %v", snapshot, err)
	}
	defaultSnapshot, err := inspectProjectSaveSlots(t.Context(), project, "inspect_editor_store")
	if err != nil || defaultSnapshot.Slots[0].Status != "empty" {
		t.Fatalf("portable save leaked into the editor user-data store: %+v, %v", defaultSnapshot, err)
	}
}

func TestPortableSaveRootRejectsNonAbsoluteAndMissingExecutables(t *testing.T) {
	for _, executable := range []string{"relative/Game", filepath.Join(t.TempDir(), "missing")} {
		if _, err := portableGameSaveRoot(executable, "linux"); err == nil {
			t.Fatalf("accepted invalid executable path %q", executable)
		}
	}
}
