package studioapp

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func projectGenerationScene(t *testing.T, name string) []byte {
	t.Helper()
	scene := sample()
	scene.Name = name
	raw, err := json.Marshal(scene)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestProjectGenerationCommandsAreAvailableBeforeProjectLoad(t *testing.T) {
	for _, kind := range []string{"projectGenerationsList", "projectGenerationRestore"} {
		if desktopInputRequiresProject(kind) {
			t.Errorf("%s is blocked before the current project loads", kind)
		}
	}
	if !desktopInputRequiresProject("projectRename") {
		t.Fatal("project edits must still require a loaded project")
	}
}

func TestProjectGenerationStoreThrottlesBoundsAndValidates(t *testing.T) {
	dir := t.TempDir()
	start := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)
	documents := make([][]byte, maxProjectGenerations+2)
	for i := range documents {
		documents[i] = projectGenerationScene(t, "세대 "+string(rune('A'+i)))
	}
	if err := archiveProjectGeneration(dir, documents[0], start, true); err != nil {
		t.Fatal(err)
	}
	if err := archiveProjectGeneration(dir, documents[1], start.Add(time.Minute), false); err != nil {
		t.Fatal(err)
	}
	entries, err := listProjectGenerations(dir)
	if err != nil || len(entries) != 1 || entries[0].Name != "세대 A" {
		t.Fatalf("generation interval was not enforced: entries=%+v err=%v", entries, err)
	}
	if err := archiveProjectGeneration(dir, documents[1], start.Add(projectGenerationInterval), false); err != nil {
		t.Fatal(err)
	}
	for i := 2; i < len(documents); i++ {
		if err := archiveProjectGeneration(dir, documents[i], start.Add(time.Duration(i)*projectGenerationInterval), true); err != nil {
			t.Fatalf("archive generation %d: %v", i, err)
		}
	}
	entries, err = listProjectGenerations(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != maxProjectGenerations {
		t.Fatalf("generation count=%d, want bounded to %d", len(entries), maxProjectGenerations)
	}
	for i, entry := range entries {
		want := "세대 " + string(rune('A'+len(documents)-1-i))
		if entry.Name != want {
			t.Fatalf("generation %d name=%q, want %q", i, entry.Name, want)
		}
	}

	latest := entries[0]
	if err := archiveProjectGeneration(dir, documents[len(documents)-1], start.Add(20*projectGenerationInterval), true); err != nil {
		t.Fatal(err)
	}
	entries, err = listProjectGenerations(dir)
	if err != nil || len(entries) != maxProjectGenerations || entries[0].ID != latest.ID {
		t.Fatalf("duplicate generation was not idempotent: entries=%d err=%v", len(entries), err)
	}

	path, err := projectGenerationPath(dir, latest.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var listed bytes.Buffer
	listWire := newDesktopWriter(&listed)
	desktopForList := &desktop{ctx: ctx, app: &studio{dir: dir}, wire: listWire, results: make(chan taskResult, 1)}
	if err := desktopForList.handle(desktopInput{Type: "projectGenerationsList"}); err != nil {
		t.Fatal(err)
	}
	if err := listWire.finish(time.Second); err != nil {
		t.Fatal(err)
	}
	var packet struct {
		Generations []projectGenerationInfo `json:"generations"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(listed.Bytes()), &packet); err != nil || len(packet.Generations) != maxProjectGenerations-1 {
		t.Fatalf("explicit recovery list offered corrupt generation: entries=%d err=%v", len(packet.Generations), err)
	}
	if _, err := readProjectGeneration(dir, latest.ID); err == nil {
		t.Fatal("corrupt generation was offered for restore")
	}
	entries, err = listProjectGenerations(dir)
	if err != nil || len(entries) != maxProjectGenerations-1 {
		t.Fatalf("corrupt generation was not excluded: entries=%d err=%v", len(entries), err)
	}
	if _, err := readProjectGeneration(dir, "../project.json"); err == nil {
		t.Fatal("generation ID path traversal was accepted")
	}
}

func TestProjectGenerationRestoreAndCommitFailurePreserveCurrent(t *testing.T) {
	d := projectFunctionDesktop(t, sharedFunctionProject(t))
	initial := append([]byte(nil), d.document...)
	previousName := d.project.Name
	next := d.project.editable()
	next.Name = "변경된 세대"
	if err := d.commit(next, "새 자동 저장 세대", "projectRename"); err != nil {
		t.Fatal(err)
	}
	entries, err := listProjectGenerations(d.app.dir)
	if err != nil || len(entries) != 1 || entries[0].Name != previousName {
		t.Fatalf("prior generation missing: entries=%+v err=%v", entries, err)
	}
	if err := d.handle(desktopInput{Type: "projectGenerationRestore", GenerationID: entries[0].ID}); err != nil {
		t.Fatal(err)
	}
	if d.project.Name != previousName || !bytes.Equal(d.document, initial) || len(d.undo) != 0 || len(d.redo) != 0 {
		t.Fatal("generation restore did not publish the selected project cleanly")
	}
	reopened, err := d.app.readProject()
	if err != nil || reopened.Game == nil || reopened.Game.Name != previousName {
		t.Fatalf("restored generation did not survive reopen: project=%+v err=%v", reopened.Game, err)
	}
	entries, err = listProjectGenerations(d.app.dir)
	if err != nil || len(entries) != 2 {
		t.Fatalf("restoration did not retain both source generations: entries=%+v err=%v", entries, err)
	}

	failed := projectFunctionDesktop(t, sharedFunctionProject(t))
	currentPath := filepath.Join(failed.app.dir, "project.json")
	before, err := os.ReadFile(currentPath)
	if err != nil {
		t.Fatal(err)
	}
	document := append([]byte(nil), failed.document...)
	revision, name := failed.projectRevision, failed.project.Name
	if err := os.WriteFile(filepath.Join(failed.app.dir, projectGenerationDirectory), []byte("blocker"), 0600); err != nil {
		t.Fatal(err)
	}
	change := failed.project.editable()
	change.Name = "저장되면 안 됨"
	if err := failed.commit(change, "실패 예상", "projectRename"); err == nil {
		t.Fatal("unwritable recovery store did not block the edit")
	}
	after, err := os.ReadFile(currentPath)
	if err != nil || !bytes.Equal(before, after) || !bytes.Equal(document, failed.document) || failed.project.Name != name || failed.projectRevision != revision {
		t.Fatal("failed generation write changed the current project", err)
	}
}

func TestProjectGenerationCanRecoverCorruptStartupAutosave(t *testing.T) {
	d := projectFunctionDesktop(t, sharedFunctionProject(t))
	if err := archiveProjectGeneration(d.app.dir, d.document, time.Now().UTC(), true); err != nil {
		t.Fatal(err)
	}
	entries, err := listProjectGenerations(d.app.dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("recovery fixture missing: entries=%+v err=%v", entries, err)
	}
	if err := os.WriteFile(filepath.Join(d.app.dir, "project.json"), []byte("{corrupt autosave"), 0600); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var output bytes.Buffer
	wire := newDesktopWriter(&output)
	recovery := &desktop{ctx: ctx, app: d.app, wire: wire, results: make(chan taskResult, 8)}
	if err := recovery.load(); err == nil {
		t.Fatal("corrupt current autosave unexpectedly loaded")
	}
	if err := recovery.handle(desktopInput{Type: "projectGenerationsList"}); err != nil {
		t.Fatal(err)
	}
	if err := wire.finish(time.Second); err != nil {
		t.Fatal(err)
	}
	var packet struct {
		Type                      string                  `json:"type"`
		Generations               []projectGenerationInfo `json:"generations"`
		CurrentProjectUnavailable bool                    `json:"currentProjectUnavailable"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(output.Bytes()), &packet); err != nil || packet.Type != "projectGenerations" || !packet.CurrentProjectUnavailable || len(packet.Generations) != 1 {
		t.Fatalf("corrupt startup did not expose recovery candidates: packet=%+v err=%v", packet, err)
	}
	var restoredOutput bytes.Buffer
	recovery.wire = newDesktopWriter(&restoredOutput)
	if err := recovery.handle(desktopInput{Type: "projectGenerationRestore", GenerationID: packet.Generations[0].ID}); err != nil {
		t.Fatal(err)
	}
	if recovery.project.Name == "" || len(recovery.scene) == 0 || len(recovery.document) == 0 {
		t.Fatal("startup recovery did not prepare an editable project")
	}
	reopened, err := d.app.readProject()
	if err != nil || reopened.Game == nil || reopened.Game.Name != recovery.project.Name {
		t.Fatalf("startup recovery did not atomically replace the corrupt autosave: project=%+v err=%v", reopened.Game, err)
	}
	if err := recovery.wire.finish(time.Second); err != nil {
		t.Fatal(err)
	}
}
