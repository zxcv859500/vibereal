package studioapp

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func reopenEditHistoryDesktop(t *testing.T, app *studio) *desktop {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // The test exercises project loading, not child compilation.
	wire := newDesktopWriter(io.Discard)
	d := &desktop{
		app:     app,
		ctx:     ctx,
		wire:    wire,
		results: make(chan taskResult, 16),
	}
	if err := d.load(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = wire.finish(time.Second) })
	return d
}

func TestDesktopUndoRedoHistorySurvivesRestart(t *testing.T) {
	d := projectFunctionDesktop(t, singleLevel(sample()))
	manual := d.project.editable()
	manualScene, err := manual.view(manual.ActiveLevelID)
	if err != nil {
		t.Fatal(err)
	}
	manualScene.Theme = "dusk"
	manualRaw, err := json.Marshal(manualScene)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.change(manualRaw, "수동 편집", "manualEdit"); err != nil {
		t.Fatal(err)
	}

	aiEdit := d.project.editable()
	aiEdit.Levels[0].Scene.Speed = 9
	if err := d.commit(aiEdit, "AI 편집", "plan"); err != nil {
		t.Fatal(err)
	}
	if len(d.undo) != 2 {
		t.Fatalf("expected one shared manual/AI history stack, got %d", len(d.undo))
	}
	portable, err := d.project.portable()
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(portable, []byte("undoSnapshots")) || bytes.Contains(portable, []byte("redoSnapshots")) {
		t.Fatal("editor undo history leaked into the portable game project")
	}

	reopened := reopenEditHistoryDesktop(t, d.app)
	if len(reopened.undo) != 2 || len(reopened.redo) != 0 || reopened.project.Levels[0].Scene.Speed != 9 {
		t.Fatal("undo history or project did not survive editor restart")
	}
	if err := reopened.handle(desktopInput{Type: "undo"}); err != nil {
		t.Fatal(err)
	}
	if reopened.project.Levels[0].Scene.Speed == 9 || len(reopened.undo) != 1 || len(reopened.redo) != 1 {
		t.Fatal("undo after restart did not restore the AI edit")
	}

	reopenedAgain := reopenEditHistoryDesktop(t, d.app)
	if len(reopenedAgain.undo) != 1 || len(reopenedAgain.redo) != 1 {
		t.Fatal("undo/redo stacks were not persisted after undo")
	}
	if err := reopenedAgain.handle(desktopInput{Type: "redo"}); err != nil {
		t.Fatal(err)
	}
	if reopenedAgain.project.Levels[0].Scene.Speed != 9 || len(reopenedAgain.redo) != 0 {
		t.Fatal("redo after a second restart did not restore the AI edit")
	}
}

func TestDesktopUndoHistoryDropsCorruptSnapshotWithoutBlockingProject(t *testing.T) {
	d := projectFunctionDesktop(t, singleLevel(sample()))
	updated := d.project.editable()
	updated.Levels[0].Scene.Theme = "dusk"
	if err := d.commit(updated, "테마 변경", "manualEdit"); err != nil {
		t.Fatal(err)
	}
	saved, err := d.app.readProject()
	refs, refsWarning := decodeProjectEditHistoryRefs(saved.UndoSnapshots)
	if err != nil || refsWarning || len(refs) != 1 {
		t.Fatalf("missing persisted undo reference: refs=%v warning=%t err=%v", refs, refsWarning, err)
	}
	path, err := projectEditHistoryPath(d.app.dir, refs[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"not":"the stored snapshot"}`), 0600); err != nil {
		t.Fatal(err)
	}

	reopened := reopenEditHistoryDesktop(t, d.app)
	if reopened.project.Levels[0].Scene.Theme != "dusk" || len(reopened.undo) != 0 {
		t.Fatal("corrupt undo history prevented the current project from opening")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("corrupt unreferenced snapshot was not pruned: %v", err)
	}
}

func TestDesktopUndoHistoryMetadataDoesNotBlockProjectLoad(t *testing.T) {
	d := projectFunctionDesktop(t, singleLevel(sample()))
	updated := d.project.editable()
	updated.Levels[0].Scene.Theme = "dusk"
	if err := d.commit(updated, "테마 변경", "manualEdit"); err != nil {
		t.Fatal(err)
	}
	projectPath := filepath.Join(d.app.dir, "project.json")
	encoded, err := os.ReadFile(projectPath)
	if err != nil {
		t.Fatal(err)
	}
	var stored map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &stored); err != nil {
		t.Fatal(err)
	}
	stored["undoSnapshots"] = json.RawMessage(`{"malformed":"refs"}`)
	encoded, err = json.Marshal(stored)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeAtomicFile(projectPath, encoded); err != nil {
		t.Fatal(err)
	}

	reopened := reopenEditHistoryDesktop(t, d.app)
	if reopened.project.Levels[0].Scene.Theme != "dusk" || len(reopened.undo) != 0 {
		t.Fatal("malformed history metadata prevented the current project from opening")
	}
}

func TestDesktopUndoHistoryRejectsSymlinkStoreWithoutBlockingProject(t *testing.T) {
	d := projectFunctionDesktop(t, singleLevel(sample()))
	updated := d.project.editable()
	updated.Levels[0].Scene.Theme = "dusk"
	if err := d.commit(updated, "테마 변경", "manualEdit"); err != nil {
		t.Fatal(err)
	}
	saved, err := d.app.readProject()
	if err != nil {
		t.Fatal(err)
	}
	refs, refsWarning := decodeProjectEditHistoryRefs(saved.UndoSnapshots)
	if refsWarning || len(refs) != 1 {
		t.Fatalf("missing undo reference: refs=%v warning=%t", refs, refsWarning)
	}

	outside := t.TempDir()
	original, err := readProjectEditHistorySnapshot(d.app.dir, refs[0])
	if err != nil {
		t.Fatal(err)
	}
	outsidePath, err := projectEditHistoryPath(outside, refs[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(outsidePath), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(outsidePath, original, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(d.app.dir, projectEditHistoryDirectory)); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Dir(outsidePath), filepath.Join(d.app.dir, projectEditHistoryDirectory)); err != nil {
		t.Fatal(err)
	}

	reopened := reopenEditHistoryDesktop(t, d.app)
	if reopened.project.Levels[0].Scene.Theme != "dusk" || len(reopened.undo) != 0 {
		t.Fatal("symlinked history store blocked the project or restored external history")
	}
	if _, err := os.Stat(outsidePath); err != nil {
		t.Fatal("history cleanup modified data outside the editor store", err)
	}
}

func TestDesktopUndoHistoryStorageFailureDoesNotCommitEdit(t *testing.T) {
	d := projectFunctionDesktop(t, singleLevel(sample()))
	projectPath := filepath.Join(d.app.dir, "project.json")
	before, err := os.ReadFile(projectPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d.app.dir, projectEditHistoryDirectory), []byte("blocker"), 0600); err != nil {
		t.Fatal(err)
	}
	updated := d.project.editable()
	updated.Levels[0].Scene.Theme = "dusk"
	if err := d.commit(updated, "테마 변경", "manualEdit"); err == nil {
		t.Fatal("edit committed while the history store could not be created")
	}
	after, err := os.ReadFile(projectPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) || d.project.Levels[0].Scene.Theme == "dusk" || len(d.undo) != 0 {
		t.Fatal("failed history write changed project or in-memory undo history")
	}
}
