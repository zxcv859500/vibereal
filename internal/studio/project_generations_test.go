package studioapp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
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
	for _, kind := range []string{"projectGenerationsList", "projectGenerationRestore", "projectGenerationDelete"} {
		if desktopInputRequiresProject(kind) {
			t.Errorf("%s is blocked before the current project loads", kind)
		}
	}
	if !desktopInputRequiresProject("projectRename") {
		t.Fatal("project edits must still require a loaded project")
	}
	if !desktopInputRequiresProject("projectGenerationCreate") {
		t.Fatal("named checkpoints must require a loaded project")
	}
}

func TestProjectCheckpointCreateListRestoreAndDelete(t *testing.T) {
	dir := t.TempDir()
	start := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)
	document := projectGenerationScene(t, "checkpoint source")
	retentionDir := t.TempDir()
	if _, err := createProjectCheckpoint(retentionDir, document, "고정 지점", start); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < maxProjectGenerations+2; i++ {
		if err := archiveProjectGeneration(retentionDir, projectGenerationScene(t, fmt.Sprintf("자동 %d", i)), start.Add(time.Duration(i)*projectGenerationInterval), true); err != nil {
			t.Fatal(err)
		}
	}
	retained, err := listProjectGenerations(retentionDir)
	if err != nil || len(retained) != maxProjectGenerations+1 {
		t.Fatalf("automatic rotation removed or over-retained named checkpoints: entries=%+v err=%v", retained, err)
	}
	var retainedCheckpoint bool
	for _, entry := range retained {
		if entry.Kind == "checkpoint" && entry.Label == "고정 지점" {
			retainedCheckpoint = true
		}
	}
	if !retainedCheckpoint {
		t.Fatal("named checkpoint did not survive automatic generation rotation")
	}
	created, err := createProjectCheckpoint(dir, document, "  첫 배포 전  ", start)
	if err != nil {
		t.Fatal(err)
	}
	if created.Kind != "checkpoint" || created.Label != "첫 배포 전" || created.Name != "checkpoint source" {
		t.Fatalf("checkpoint metadata mismatch: %+v", created)
	}
	entries, err := listProjectGenerations(dir)
	if err != nil || len(entries) != 1 || entries[0].Kind != "checkpoint" || entries[0].Label != created.Label {
		t.Fatalf("named checkpoint missing from recovery list: entries=%+v err=%v", entries, err)
	}
	automaticPath, err := projectGenerationPath(dir, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(automaticPath); !os.IsNotExist(err) {
		t.Fatalf("manual checkpoint was stored in the automatic rotation: err=%v", err)
	}
	checkpoint, err := readProjectRecoveryPoint(dir, created.Kind, created.ID)
	if err != nil || !bytes.Equal(checkpoint, document) {
		t.Fatalf("named checkpoint failed integrity-checked read: err=%v", err)
	}

	// Re-saving byte-identical project state renames the same content-addressed
	// checkpoint instead of consuming a second retention slot.
	renamed, err := createProjectCheckpoint(dir, document, "이름 변경", start.Add(time.Minute))
	if err != nil || renamed.ID != created.ID || renamed.Label != "이름 변경" {
		t.Fatalf("same-content checkpoint did not update its label: %+v err=%v", renamed, err)
	}
	if _, err := normalizeProjectCheckpointName("줄\n바꿈"); err == nil {
		t.Fatal("control character in checkpoint name was accepted")
	}
	if _, err := normalizeProjectCheckpointName(strings.Repeat("가", maxProjectCheckpointName+1)); err == nil {
		t.Fatal("overlong checkpoint name was accepted")
	}

	for i := 0; i < maxProjectCheckpoints-1; i++ {
		if _, err := createProjectCheckpoint(dir, projectGenerationScene(t, fmt.Sprintf("checkpoint %d", i)), fmt.Sprintf("지점 %d", i), start.Add(time.Duration(i+2)*time.Minute)); err != nil {
			t.Fatalf("create checkpoint %d: %v", i, err)
		}
	}
	if _, err := createProjectCheckpoint(dir, projectGenerationScene(t, "over limit"), "한도 초과", start.Add(time.Hour)); err == nil {
		t.Fatal("checkpoint count limit was not enforced")
	}
	entries, err = listProjectGenerations(dir)
	if err != nil || len(entries) != maxProjectCheckpoints {
		t.Fatalf("named checkpoint count mismatch: entries=%d err=%v", len(entries), err)
	}
	if err := deleteProjectCheckpoint(dir, created.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := readProjectCheckpoint(dir, created.ID); err == nil {
		t.Fatal("deleted checkpoint remained readable")
	}
	entries, err = listProjectGenerations(dir)
	if err != nil || len(entries) != maxProjectCheckpoints-1 {
		t.Fatalf("checkpoint delete did not update the list: entries=%d err=%v", len(entries), err)
	}
	if err := deleteProjectCheckpoint(dir, "../project.json"); err == nil {
		t.Fatal("checkpoint delete accepted path traversal")
	}
	byteBudgetDir := t.TempDir()
	first, second, third := projectGenerationScene(t, "byte A"), projectGenerationScene(t, "byte B"), projectGenerationScene(t, "byte C")
	budget := int64(len(first) + len(second))
	if _, err := createProjectCheckpointWithLimits(byteBudgetDir, first, "byte A", start, 10, budget); err != nil {
		t.Fatal(err)
	}
	if _, err := createProjectCheckpointWithLimits(byteBudgetDir, second, "byte B", start.Add(time.Minute), 10, budget); err != nil {
		t.Fatal(err)
	}
	if _, err := createProjectCheckpointWithLimits(byteBudgetDir, third, "byte C", start.Add(2*time.Minute), 10, budget); err == nil {
		t.Fatal("checkpoint total byte limit was not enforced")
	}
}

func TestProjectCheckpointCommandsUseCorrelatedPackets(t *testing.T) {
	d := projectFunctionDesktop(t, sharedFunctionProject(t))
	var output bytes.Buffer
	d.wire = newDesktopWriter(&output)
	if err := d.handle(desktopInput{Type: "projectGenerationCreate", GenerationName: "변경 전", GenerationRequestID: "checkpoint_save_1"}); err != nil {
		t.Fatal(err)
	}
	if err := d.wire.finish(time.Second); err != nil {
		t.Fatal(err)
	}
	var packet struct {
		Type        string                  `json:"type"`
		Items       []projectGenerationInfo `json:"generations"`
		RequestID   string                  `json:"projectGenerationRequestId"`
		Unavailable bool                    `json:"currentProjectUnavailable"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(output.Bytes()), &packet); err != nil || packet.Type != "projectGenerations" || packet.RequestID != "checkpoint_save_1" || packet.Unavailable || len(packet.Items) != 1 || packet.Items[0].Kind != "checkpoint" {
		t.Fatalf("create response missing correlated checkpoint: packet=%+v err=%v", packet, err)
	}
	checkpointID := packet.Items[0].ID
	originalName := d.project.Name
	changed := d.project.editable()
	changed.Name = "checkpoint 후 변경"
	var changeOutput bytes.Buffer
	d.wire = newDesktopWriter(&changeOutput)
	if err := d.commit(changed, "현재 프로젝트 변경", "projectRename"); err != nil {
		t.Fatal(err)
	}
	if err := d.wire.finish(time.Second); err != nil {
		t.Fatal(err)
	}
	d.wire = newDesktopWriter(&output)
	if err := d.handle(desktopInput{Type: "projectGenerationRestore", GenerationID: checkpointID, GenerationKind: "checkpoint", GenerationRequestID: "checkpoint_restore_1"}); err != nil {
		t.Fatal(err)
	}
	if err := d.wire.finish(time.Second); err != nil {
		t.Fatal(err)
	}
	if d.project.Name != originalName {
		t.Fatalf("named checkpoint restored %q, want %q", d.project.Name, originalName)
	}
	var restoreAcknowledged bool
	for _, raw := range bytes.Split(bytes.TrimSpace(output.Bytes()), []byte{'\n'}) {
		var state struct {
			Type      string `json:"type"`
			RequestID string `json:"projectGenerationRestoreRequestId"`
		}
		if err := json.Unmarshal(raw, &state); err == nil && state.Type == "state" && state.RequestID == "checkpoint_restore_1" {
			restoreAcknowledged = true
		}
	}
	if !restoreAcknowledged {
		t.Fatal("named checkpoint restore did not return its matching request ID")
	}

	var deleteOutput bytes.Buffer
	d.wire = newDesktopWriter(&deleteOutput)
	if err := d.handle(desktopInput{Type: "projectGenerationDelete", GenerationID: checkpointID, GenerationKind: "checkpoint", GenerationRequestID: "checkpoint_delete_1"}); err != nil {
		t.Fatal(err)
	}
	if err := d.wire.finish(time.Second); err != nil {
		t.Fatal(err)
	}
	var afterDelete struct {
		RequestID string                  `json:"projectGenerationRequestId"`
		Items     []projectGenerationInfo `json:"generations"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(deleteOutput.Bytes()), &afterDelete); err != nil || afterDelete.RequestID != "checkpoint_delete_1" || len(afterDelete.Items) != 2 {
		t.Fatalf("delete response missing correlation or expected auto generations: response=%+v err=%v", afterDelete, err)
	}

	var failedOutput bytes.Buffer
	d.wire = newDesktopWriter(&failedOutput)
	d.commandNotice([]byte(`{"type":"projectGenerationDelete","generationRequestId":"checkpoint_delete_1"}`), "복구 지점 오류")
	if err := d.wire.finish(time.Second); err != nil {
		t.Fatal(err)
	}
	var notice struct {
		Type      string `json:"type"`
		RequestID string `json:"projectGenerationRequestId"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(failedOutput.Bytes()), &notice); err != nil || notice.Type != "notice" || notice.RequestID != "checkpoint_delete_1" {
		t.Fatalf("checkpoint error notice lost request correlation: packet=%+v err=%v", notice, err)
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

	byteBudgetDir := t.TempDir()
	for i := 0; i < 3; i++ {
		if err := archiveProjectGeneration(byteBudgetDir, documents[i], start.Add(time.Duration(i)*time.Minute), true); err != nil {
			t.Fatalf("archive byte-budget fixture %d: %v", i, err)
		}
	}
	if err := pruneProjectGenerationsWithLimits(byteBudgetDir, maxProjectGenerations, int64(len(documents[0])*2)); err != nil {
		t.Fatal(err)
	}
	entries, err = listProjectGenerations(byteBudgetDir)
	if err != nil || len(entries) != 2 || entries[0].Name != "세대 C" || entries[1].Name != "세대 B" {
		t.Fatalf("byte budget did not keep the newest fitting generations: entries=%+v err=%v", entries, err)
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
	if err := d.handle(desktopInput{Type: "projectGenerationRestore", GenerationID: entries[0].ID, GenerationRequestID: "restore_test_1"}); err != nil {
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
	var noticeOutput bytes.Buffer
	failed.wire = newDesktopWriter(&noticeOutput)
	failed.commandNotice([]byte(`{"type":"projectGenerationRestore","generationRequestId":"restore_failure_1"}`), "복구 저장소 오류")
	if err := failed.wire.finish(time.Second); err != nil {
		t.Fatal(err)
	}
	var notice struct {
		Type      string `json:"type"`
		RequestID string `json:"projectGenerationRestoreRequestId"`
		Message   string `json:"message"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(noticeOutput.Bytes()), &notice); err != nil || notice.Type != "notice" || notice.RequestID != "restore_failure_1" || notice.Message != "복구 저장소 오류" {
		t.Fatalf("failed restore response lost its request correlation: packet=%+v err=%v", notice, err)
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
	if err := recovery.handle(desktopInput{Type: "ready"}); err == nil {
		t.Fatal("corrupt current autosave unexpectedly loaded")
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
	if err := recovery.handle(desktopInput{Type: "projectGenerationRestore", GenerationID: packet.Generations[0].ID, GenerationRequestID: "restore_startup_1"}); err != nil {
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
	var restoreAcknowledged bool
	for _, raw := range bytes.Split(bytes.TrimSpace(restoredOutput.Bytes()), []byte{'\n'}) {
		var state struct {
			Type    string `json:"type"`
			Request string `json:"projectGenerationRestoreRequestId"`
		}
		if err := json.Unmarshal(raw, &state); err == nil && state.Type == "state" && state.Request == "restore_startup_1" {
			restoreAcknowledged = true
		}
	}
	if !restoreAcknowledged {
		t.Fatal("startup recovery did not return the matching restore request ID", restoredOutput.String())
	}
}
