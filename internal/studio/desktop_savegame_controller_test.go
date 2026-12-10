package studioapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"vibereal.studio/editor/internal/enginewire"
	"vibereal.studio/editor/internal/gameidentity"
	"vibereal.studio/editor/internal/savegame"
)

// desktopWriter writes asynchronously; tests that inspect a still-open writer
// need a synchronized snapshot instead of reading bytes.Buffer concurrently.
type lockedTestBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (b *lockedTestBuffer) Write(data []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Write(data)
}

func (b *lockedTestBuffer) Bytes() []byte {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]byte(nil), b.b.Bytes()...)
}

func (b *lockedTestBuffer) String() string { return string(b.Bytes()) }

func TestCancelledSavegameLoadIgnoresLateRestoreCandidate(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	d := &desktop{ctx: ctx, projectRevision: "unchanged", savegameSlotBusy: true,
		savegameSlotCancel: cancel, savegameSlotGeneration: 4, savegameSlotType: "savegameSlotLoad", savegameSlotRequestID: "late_load"}
	d.cancelSavegameSlotWork()
	if ctx.Err() != context.Canceled || d.savegameSlotBusy || d.savegameSlotType != "" || d.savegameSlotGeneration != 5 || d.savegameSlotRequestID != "" {
		t.Fatalf("cancel did not invalidate the active load: err=%v busy=%v type=%q generation=%d request=%q", ctx.Err(), d.savegameSlotBusy, d.savegameSlotType, d.savegameSlotGeneration, d.savegameSlotRequestID)
	}

	d.finishSavegameSlotWork(&desktopSavegameSlotWork{Type: "savegameSlotLoad", Generation: 4, ProjectRevision: d.projectRevision,
		Restore: &desktopSavegameRestore{LevelID: "a", TargetSession: "late_session"}})
	if d.pendingSavegameRestore != nil || d.run != "" || d.wantPlay {
		t.Fatal("late cancelled load restarted gameplay")
	}
}

func TestSavegameEditorFreshPlayAdmissionKeepsExportsDisabled(t *testing.T) {
	project := authoringProject()
	project.Identity = saveIdentityFixture(t)
	d := projectFunctionDesktop(t, project)
	packetFor := func(d *desktop) map[string]json.RawMessage {
		t.Helper()
		var output bytes.Buffer
		previous := d.wire
		wire := newDesktopWriter(&output)
		d.wire = wire
		d.state("capability check")
		if err := wire.finish(time.Second); err != nil {
			t.Fatal("finish capability state packet:", err)
		}
		d.wire = previous
		var packet map[string]json.RawMessage
		if err := json.Unmarshal(bytes.TrimSpace(output.Bytes()), &packet); err != nil {
			t.Fatal("decode capability state packet:", err)
		}
		return packet
	}
	packet := packetFor(d)
	if string(packet["playSupported"]) != "true" || string(packet["nativeExportSupported"]) != "false" || string(packet["htmlExportSupported"]) != "false" {
		t.Fatalf("supported savegame source should enable editor test-play only: %s", packet)
	}
	var saveState struct {
		RuntimeSupported bool `json:"runtimeSupported"`
	}
	if err := json.Unmarshal(packet["projectSave"], &saveState); err != nil || saveState.RuntimeSupported {
		t.Fatalf("editor play was misreported as player/export support: %+v (%v)", saveState, err)
	}

	unsupported := releaseProjectFixture(t, 12)
	unsupported.Identity = saveIdentityFixture(t)
	blocked := packetFor(projectFunctionDesktop(t, unsupported))
	if string(blocked["playSupported"]) != "false" {
		t.Fatalf("save-enabled source without checkpoint origins was advertised as playable: %s", blocked)
	}
}

func TestPlayerSavegameStartupWaitsForNewOrLoadChoice(t *testing.T) {
	setStudioTestUserConfigDir(t)
	project := authoringProject()
	project.Identity = saveIdentityFixture(t)
	d := authoringRuntimeDesktop(t, project)
	d.app.game = &d.project
	d.app.gameDocument = append(json.RawMessage(nil), d.document...)
	d.scene = nil
	if d.project.Identity == nil || !d.project.Identity.SaveEnabled {
		t.Fatal("test game lost save identity before player startup")
	}
	if snapshot, err := inspectProjectSaveSlotsInScope(t.Context(), d.project, "debug_player", savegame.ScopePlayer); err != nil {
		t.Fatalf("preflight inspect player slots: %v", err)
	} else if len(snapshot.Slots) != 4 {
		t.Fatalf("preflight returned %d player slots", len(snapshot.Slots))
	}
	var output lockedTestBuffer
	originalWire := d.wire
	d.wire = newDesktopWriter(&output)
	if err := d.handleGame(desktopInput{Type: "ready"}); err != nil {
		t.Fatal("initialize save-enabled player menu:", err)
	}
	if d.run != "" || d.wantPlay || d.runtimeVisit != nil {
		t.Fatal("save-enabled player started gameplay before the menu choice")
	}
	if err := d.wire.finish(time.Second); err != nil {
		t.Fatal("finish player startup state:", err)
	}
	d.wire = originalWire
	var playerState struct {
		Type                   string                   `json:"type"`
		Playing                bool                     `json:"playing"`
		ContinueAvailable      bool                     `json:"savegameContinueAvailable"`
		SavegameSlotsRequestID string                   `json:"savegameSlotsRequestId"`
		SavegameSlotsGameID    string                   `json:"savegameSlotsGameId"`
		SavegameSlots          []projectSaveSlotSummary `json:"savegameSlots"`
	}
	for _, line := range bytes.Split(bytes.TrimSpace(output.Bytes()), []byte("\n")) {
		var packet struct {
			Type        string                   `json:"type"`
			Playing     bool                     `json:"playing"`
			CanContinue bool                     `json:"savegameContinueAvailable"`
			RequestID   string                   `json:"savegameSlotsRequestId"`
			GameID      string                   `json:"savegameSlotsGameId"`
			Slots       []projectSaveSlotSummary `json:"savegameSlots"`
		}
		if err := json.Unmarshal(line, &packet); err != nil {
			t.Fatal("decode player startup state:", err)
		}
		if packet.Type == "state" {
			playerState.Type = packet.Type
			playerState.Playing = packet.Playing
			playerState.ContinueAvailable = packet.CanContinue
			playerState.SavegameSlotsRequestID = packet.RequestID
			playerState.SavegameSlotsGameID = packet.GameID
			playerState.SavegameSlots = packet.Slots
		}
	}
	if playerState.Type != "state" || playerState.Playing || playerState.SavegameSlotsRequestID != "player_startup" ||
		playerState.SavegameSlotsGameID == "" || len(playerState.SavegameSlots) != 4 ||
		playerState.SavegameSlots[0].Status != "empty" || playerState.SavegameSlots[3].Slot != "auto" || playerState.ContinueAvailable {
		t.Fatalf("player startup did not send an idle player-scope slot snapshot: %+v", playerState)
	}
	if d.savegameStoreScope() != savegame.ScopePlayer {
		t.Fatalf("packaged game selected %q storage scope", d.savegameStoreScope())
	}
	editorSnapshot, err := inspectProjectSaveSlotsInScope(t.Context(), project, "startup_editor", savegame.ScopeEditor)
	if err != nil || len(editorSnapshot.Slots) != 4 || editorSnapshot.Slots[0].Status != "empty" {
		t.Fatalf("player startup changed or reused editor slots: %+v %v", editorSnapshot, err)
	}
}

func TestPlayerContinueWithoutSavedSlotsLeavesNewGameIdle(t *testing.T) {
	setStudioTestUserConfigDir(t)
	project := authoringProject()
	project.Identity = saveIdentityFixture(t)
	d := authoringRuntimeDesktop(t, project)
	d.app.game = &d.project
	d.app.gameDocument = append(json.RawMessage(nil), d.document...)
	d.scene = nil
	if err := d.handleGame(desktopInput{Type: "ready"}); err != nil {
		t.Fatal("initialize empty save-enabled player:", err)
	}
	if err := d.handleGame(desktopInput{Type: "continueGame"}); err != nil {
		t.Fatal("continue without slots:", err)
	}
	if d.run != "" || d.wantPlay || d.savegameSlotBusy {
		t.Fatal("continue without a save started or left a load operation")
	}
}

func TestLatestPlayerSaveSlotChoosesNewestSupportedMetadata(t *testing.T) {
	identity := saveIdentityFixture(t)
	gameID, err := identity.GameID.String()
	if err != nil {
		t.Fatal("format save identity:", err)
	}
	metadata := func(slot, savedAt string, dataVersion, runtimeVersion uint32) *savegame.Metadata {
		return &savegame.Metadata{GameID: identity.GameID, Slot: slot, SavedAt: savedAt, DataVersion: dataVersion, RuntimeVersion: runtimeVersion}
	}
	snapshot := projectSaveSlotsSnapshot{GameID: gameID, Slots: []projectSaveSlotSummary{
		{Slot: "manual-1", Status: "valid", Revision: strings.Repeat("1", 64), Current: metadata("manual-1", "2026-12-10T10:00:00Z", 1, currentSavegameRuntimeVersion)},
		{Slot: "manual-2", Status: "valid", Revision: strings.Repeat("2", 64), Current: metadata("manual-2", "2026-12-10T11:00:00Z", 2, currentSavegameRuntimeVersion)},
		{Slot: "manual-3", Status: "corrupt", Revision: strings.Repeat("3", 64), Current: metadata("manual-3", "2026-12-10T12:00:00Z", 2, currentSavegameRuntimeVersion)},
		{Slot: "auto", Status: "valid", Revision: strings.Repeat("4", 64), Current: metadata("auto", "2026-12-10T13:00:00Z", 3, currentSavegameRuntimeVersion)},
	}}
	got, ok := latestPlayerSaveSlot(&snapshot, 2)
	if !ok || got.Slot != "manual-2" {
		t.Fatalf("continue did not select the newest intact supported save: %+v, %v", got, ok)
	}
	if _, ok := latestPlayerSaveSlot(&snapshot, 0); ok {
		t.Fatal("continue advertised a save without a configured data version")
	}
}

func TestDesktopSavegameSlotControllerSavesAndRestoresViaHost(t *testing.T) {
	for _, mode := range []struct {
		name   string
		player bool
	}{{name: "editor"}, {name: "player", player: true}} {
		t.Run(mode.name, func(t *testing.T) {
			testDesktopSavegameSlotController(t, mode.player, false, false)
		})
	}
}

func TestDesktopSavegameMigrationCommitsAfterAcceptedFrame(t *testing.T) {
	testDesktopSavegameSlotController(t, false, true, false)
}

func TestDesktopSavegamePlayerMigrationCommitsAfterAcceptedFrame(t *testing.T) {
	testDesktopSavegameSlotController(t, true, true, false)
}

func TestDesktopSavegameMigrationCASConflictPreservesConcurrentSlot(t *testing.T) {
	testDesktopSavegameSlotController(t, false, true, true)
}

func testDesktopSavegameSlotController(t *testing.T, player, migrate, migrationConflict bool) {
	t.Helper()
	setStudioTestUserConfigDir(t)
	project := authoringProject()
	project.Identity = saveIdentityFixture(t)
	if migrate {
		project.Identity.DataVersion = 1
	}
	d := authoringRuntimeDesktop(t, project)
	if player {
		d.app.game = &d.project
		d.app.gameDocument = append(json.RawMessage(nil), d.document...)
	} else {
		// Exercise the editor state packet, which carries the slot receipt.
		d.app.game = nil
		d.app.settings = &preferences{}
	}
	if player {
		if err := d.handleGame(desktopInput{Type: "newGame"}); err != nil {
			t.Fatal("start new game from the player menu:", err)
		}
	} else if err := d.startPlay("a"); err != nil {
		t.Fatal("start fresh supported savegame test-play through the editor:", err)
	}

	decodeRegistry := func(raw map[string]json.RawMessage) (string, uint64, uint64) {
		t.Helper()
		var frame struct {
			Registry struct {
				Session        string `json:"session"`
				LevelID        string `json:"levelId"`
				Revision       uint64 `json:"revision"`
				NextGeneration uint64 `json:"nextGeneration"`
			} `json:"registry"`
		}
		if err := json.Unmarshal(raw["registry"], &frame.Registry); err != nil {
			t.Fatal("decode runtime registry:", err)
		}
		if frame.Registry.LevelID != "a" || frame.Registry.Session == "" {
			t.Fatalf("unexpected runtime registry: %+v", frame.Registry)
		}
		return frame.Registry.Session, frame.Registry.NextGeneration, frame.Registry.Revision
	}
	awaitWork := func(kind string) *desktopSavegameSlotWork {
		t.Helper()
		timer := time.NewTimer(70 * time.Second)
		defer timer.Stop()
		for {
			select {
			case result := <-d.results:
				if result.err != nil {
					t.Fatalf("runtime result %s: %v", result.kind, result.err)
				}
				if result.savegameSlotWork != nil {
					if result.savegameSlotWork.Type != kind {
						t.Fatalf("received %s while waiting for %s", result.savegameSlotWork.Type, kind)
					}
					return result.savegameSlotWork
				}
				d.finish(result)
			case <-timer.C:
				t.Fatalf("timed out waiting for %s", kind)
			}
		}
	}

	sourceFrame := authoringWaitFrame(t, d, func(frame map[string]json.RawMessage) bool {
		_, generation, _ := decodeRegistry(frame)
		return generation >= 2
	})
	sourceSession, sourceGeneration, sourceRevision := decodeRegistry(sourceFrame)
	if d.runtimeVisit == nil || d.runtimeVisit.checkpointBasis == nil {
		t.Fatal("host runtime did not publish a saveable checkpoint basis")
	}
	// authoringWaitFrame reads the real host frame directly; mirror the boundary
	// update performed by the desktop owner loop before issuing the save request.
	d.runtimeVisit.lastBoundary = &enginewire.CaptureBoundary{VisitEpoch: d.runtimeVisit.epoch, ResourceRevision: d.runtimeVisit.revision,
		Session: sourceSession, LevelID: "a", Revision: sourceRevision, NextGeneration: sourceGeneration}
	saveRequest := desktopInput{Type: "savegameSlotSave", SaveRequestID: "controller_save", SaveSlot: "manual-1", SaveLabel: "checkpoint"}
	var saveErr error
	if player {
		saveErr = d.handleGame(saveRequest)
	} else {
		saveErr = d.beginSavegameSlotSave(saveRequest)
	}
	if saveErr != nil {
		t.Fatal("begin slot save:", saveErr)
	}
	saveWork := awaitWork("savegameSlotSave")
	d.finishSavegameSlotWork(saveWork)
	if saveWork.Err != nil || saveWork.Receipt == nil || !saveWork.Receipt.Committed || saveWork.Snapshot == nil {
		t.Fatalf("slot save did not commit and refresh: %+v", saveWork)
	}

	scope := savegame.ScopeEditor
	if player {
		scope = savegame.ScopePlayer
	}
	store, err := savegame.OpenDefault(t.Context(), project.Identity.GameID, scope)
	if err != nil {
		t.Fatal("open saved slot:", err)
	}
	saved, err := store.LoadAtRevision(t.Context(), "manual-1", saveWork.Receipt.IndexRevision)
	if err != nil {
		_ = store.Close()
		t.Fatal("read committed slot at its displayed revision:", err)
	}
	if err := store.Close(); err != nil {
		t.Fatal("close slot store:", err)
	}
	if saved.Metadata.Label != "checkpoint" || saved.Metadata.LevelID != "a" || len(saved.Checkpoint) == 0 {
		t.Fatalf("saved slot does not contain the source checkpoint: %+v", saved.Metadata)
	}
	if player {
		editorStore, openErr := savegame.OpenDefault(t.Context(), project.Identity.GameID, savegame.ScopeEditor)
		if openErr != nil {
			t.Fatal("open editor scope for separation check:", openErr)
		}
		editorSlot, inspectErr := editorStore.Inspect(t.Context(), "manual-1")
		closeErr := editorStore.Close()
		if inspectErr != nil || closeErr != nil || editorSlot.Status != "empty" {
			t.Fatalf("player save leaked into editor scope: %+v inspect=%v close=%v", editorSlot, inspectErr, closeErr)
		}
	}
	if migrate {
		d.project.Identity.Version = gameidentity.MigrationSettingsVersion
		d.project.Identity.DataVersion = 2
		d.project.Identity.Migrations = &gameidentity.MigrationPlan{Steps: []gameidentity.MigrationStep{{
			FromVersion: 1, ToVersion: 2, VariableRenames: []gameidentity.VariableRename{}, VariableDefaults: []gameidentity.VariableDefault{},
			EnumMappings: []gameidentity.EnumMapping{}, LevelFallbacks: []gameidentity.LevelFallback{}, ContinuationPolicy: "cancel-pending-actions",
		}}}
		var marshalErr error
		d.document, marshalErr = d.project.portable()
		if marshalErr != nil {
			t.Fatal("marshal current migration project:", marshalErr)
		}
		d.projectRevision = "migration-v2"
		if player {
			*d.app.game = d.project
			d.app.gameDocument = append(json.RawMessage(nil), d.document...)
		}
	}

	d.stop()
	loadRequest := desktopInput{Type: "savegameSlotLoad", SaveRequestID: "controller_load", SaveSlot: "manual-1", SaveExpectedRevision: saveWork.Receipt.IndexRevision}
	var loadErr error
	if player {
		loadErr = d.handleGame(loadRequest)
	} else {
		loadErr = d.beginSavegameSlotLoad(loadRequest)
	}
	if loadErr != nil {
		t.Fatal("begin slot load:", loadErr)
	}
	loadWork := awaitWork("savegameSlotLoad")
	if loadWork.Err != nil || loadWork.Restore == nil || loadWork.Restore.Candidate == nil {
		t.Fatalf("slot load did not prepare a restore candidate: %+v", loadWork)
	}
	if migrate {
		if len(loadWork.Restore.Candidate.MigrationPlan) == 0 {
			t.Fatal("restore candidate omitted its migration plan")
		}
	}
	if loadWork.Restore.TargetSession == sourceSession || loadWork.Restore.LevelID != "a" ||
		loadWork.Restore.RequestID != "controller_load" || loadWork.Restore.IndexRevision != saveWork.Receipt.IndexRevision {
		t.Fatalf("restore candidate reused source identity: %+v", loadWork.Restore)
	}
	var restoreOutput lockedTestBuffer
	d.wire = newDesktopWriter(&restoreOutput)
	d.finishSavegameSlotWork(loadWork)
	if !d.wantPlay || d.activeSavegameRestore == nil || d.runtimeVisit == nil {
		t.Fatal("slot load did not prepare a fresh host runtime", d.run, d.activeSavegameRestore, d.runtimeVisit)
	}
	if bytes.Contains(restoreOutput.Bytes(), []byte(`"loaded":true`)) {
		t.Fatal("load receipt was published before the new child produced a frame")
	}
	restoredFrame := authoringWaitFrame(t, d, func(frame map[string]json.RawMessage) bool {
		session, _, _ := decodeRegistry(frame)
		return session == loadWork.Restore.TargetSession
	})
	var restoredToken struct {
		VisitEpoch       string `json:"visitEpoch"`
		ResourceRevision uint64 `json:"resourceRevision"`
	}
	if err := json.Unmarshal(restoredFrame["visitEpoch"], &restoredToken.VisitEpoch); err != nil {
		t.Fatal("decode restored frame visit:", err)
	}
	if err := json.Unmarshal(restoredFrame["resourceRevision"], &restoredToken.ResourceRevision); err != nil {
		t.Fatal("decode restored frame resource revision:", err)
	}
	restoredSession, restoredGeneration, restoredRevision := decodeRegistry(restoredFrame)
	d.runtimeVisit.lastBoundary = &enginewire.CaptureBoundary{VisitEpoch: d.runtimeVisit.epoch, ResourceRevision: d.runtimeVisit.revision,
		Session: restoredSession, LevelID: "a", Revision: restoredRevision, NextGeneration: restoredGeneration}
	if requestID := d.noteSavegameRestoreHostFrame(d.run, restoredToken.VisitEpoch, restoredToken.ResourceRevision); requestID != "controller_load" {
		t.Fatalf("host-validated restore frame did not arm native acceptance: request=%q", requestID)
	}
	if d.activeSavegameRestore == nil || d.saveSlotsReceipt != nil {
		t.Fatal("host-validated frame completed the load receipt before native acceptance")
	}
	if migrate && d.savegameSlotBusy {
		t.Fatal("migration commit began before native frame acceptance")
	}
	var concurrentRevision string
	if migrationConflict {
		concurrentStore, openErr := savegame.OpenDefault(t.Context(), project.Identity.GameID, savegame.ScopeEditor)
		if openErr != nil {
			t.Fatal("open store for concurrent writer:", openErr)
		}
		concurrentMetadata := saved.Metadata
		concurrentMetadata.Label = "concurrent writer"
		concurrentMetadata.SavedAt = time.Now().UTC().Format(time.RFC3339Nano)
		commit, saveErr := concurrentStore.Save(t.Context(), "manual-1", saveWork.Receipt.IndexRevision, concurrentMetadata, saved.Checkpoint)
		closeErr := concurrentStore.Close()
		if saveErr != nil || closeErr != nil || !commit.Committed {
			t.Fatalf("concurrent writer did not advance slot revision: committed=%v save=%v close=%v", commit.Committed, saveErr, closeErr)
		}
		concurrentRevision = commit.State.Revision
	}
	if !d.completeSavegameRestoreFrame(desktopInput{SaveRequestID: "controller_load", VisitEpoch: restoredToken.VisitEpoch, ResourceRevision: restoredToken.ResourceRevision}) {
		t.Fatal("matching native frame acceptance did not complete load receipt")
	}
	if err := d.wire.finish(time.Second); err != nil {
		t.Fatal("finish restored-load state packets:", err)
	}
	if restoredSession != loadWork.Restore.TargetSession || restoredGeneration != sourceGeneration {
		t.Fatalf("host did not resume checkpoint in its fresh session: session=%s generation=%d wantSession=%s wantGeneration=%d", restoredSession, restoredGeneration, loadWork.Restore.TargetSession, sourceGeneration)
	}
	var restoredReceipt *projectSaveSlotReceipt
	for _, line := range bytes.Split(bytes.TrimSpace(restoreOutput.Bytes()), []byte("\n")) {
		var packet struct {
			Type    string                  `json:"type"`
			Receipt *projectSaveSlotReceipt `json:"savegameSlotReceipt"`
		}
		if err := json.Unmarshal(line, &packet); err != nil {
			t.Fatal("decode restored-load state:", err)
		}
		if packet.Type == "state" && packet.Receipt != nil && packet.Receipt.RequestID == "controller_load" {
			restoredReceipt = packet.Receipt
		}
	}
	if restoredReceipt == nil || restoredReceipt.Type != "savegameSlotLoad" || restoredReceipt.Slot != "manual-1" ||
		restoredReceipt.IndexRevision != saveWork.Receipt.IndexRevision || !restoredReceipt.Loaded {
		t.Fatalf("load receipt was not tied to the first restored host frame: %+v", restoredReceipt)
	}
	if migrate {
		if d.savegameSlotType != "savegameSlotMigration" || !d.savegameSlotBusy {
			t.Fatalf("accepted migrated restore did not begin a serialized slot commit: type=%q busy=%v", d.savegameSlotType, d.savegameSlotBusy)
		}
		migrationWork := awaitWork("savegameSlotMigration")
		if migrationConflict {
			if migrationWork.Err == nil || migrationWork.Receipt != nil || migrationWork.Snapshot == nil {
				t.Fatalf("migration replaced a slot changed by another writer: %+v", migrationWork)
			}
			refreshed := false
			for _, slot := range migrationWork.Snapshot.Slots {
				if slot.Slot == "manual-1" && slot.Revision == concurrentRevision {
					refreshed = true
				}
			}
			if !refreshed {
				t.Fatalf("CAS failure did not refresh the concurrent revision: %+v", migrationWork.Snapshot)
			}
			d.finishSavegameSlotWork(migrationWork)
			conflictStore, openErr := savegame.OpenDefault(t.Context(), project.Identity.GameID, savegame.ScopeEditor)
			if openErr != nil {
				t.Fatal("reopen conflicted slot store:", openErr)
			}
			defer conflictStore.Close()
			current, inspectErr := conflictStore.Inspect(t.Context(), "manual-1")
			if inspectErr != nil || current.Revision != concurrentRevision || current.Current == nil ||
				current.Current.Metadata.Label != "concurrent writer" || current.Current.Metadata.DataVersion != 1 {
				t.Fatalf("CAS conflict changed the concurrent slot: state=%+v err=%v", current, inspectErr)
			}
			return
		}
		if migrationWork.Err != nil || migrationWork.Receipt == nil || !migrationWork.Receipt.Committed || migrationWork.Snapshot == nil {
			t.Fatalf("migrated slot did not commit and refresh: %+v", migrationWork)
		}
		d.finishSavegameSlotWork(migrationWork)
		migrationScope := savegame.ScopeEditor
		if player {
			migrationScope = savegame.ScopePlayer
		}
		migratedStore, err := savegame.OpenDefault(t.Context(), project.Identity.GameID, migrationScope)
		if err != nil {
			t.Fatal("reopen migrated slot store:", err)
		}
		defer migratedStore.Close()
		migrated, err := migratedStore.LoadAtRevision(t.Context(), "manual-1", migrationWork.Receipt.IndexRevision)
		if err != nil {
			t.Fatal("read migrated slot at its new revision:", err)
		}
		state, err := migratedStore.Inspect(t.Context(), "manual-1")
		if err != nil {
			t.Fatal("inspect migrated slot backup:", err)
		}
		if migrated.Metadata.DataVersion != 2 || migrated.Metadata.Label != "checkpoint" || state.Previous == nil ||
			state.Previous.Metadata.DataVersion != 1 || state.Revision != migrationWork.Receipt.IndexRevision {
			t.Fatalf("migration did not update the current version while preserving the old slot: current=%+v previous=%+v", migrated.Metadata, state.Previous)
		}
	}
}

func TestSavegameRestoreStartupFailureIsRequestCorrelated(t *testing.T) {
	project := authoringProject()
	project.Identity = saveIdentityFixture(t)
	d := authoringRuntimeDesktop(t, project)
	var output bytes.Buffer
	d.wire = newDesktopWriter(&output)
	d.run = "restore_run"
	d.activeSavegameRestore = &desktopSavegameRestore{RequestID: "load_startup", Slot: "manual-1", RunID: d.run}
	d.finish(taskResult{kind: "exit", run: d.run, message: "restore candidate rejected"})
	if d.run != "" || d.activeSavegameRestore != nil || d.saveSlotsReceipt != nil {
		t.Fatalf("failed restore retained a live run or success receipt: run=%q restore=%+v receipt=%+v", d.run, d.activeSavegameRestore, d.saveSlotsReceipt)
	}
	if err := d.wire.finish(time.Second); err != nil {
		t.Fatal("finish correlated restore error packet:", err)
	}
	var packets []map[string]json.RawMessage
	for _, line := range bytes.Split(bytes.TrimSpace(output.Bytes()), []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		var packet map[string]json.RawMessage
		if err := json.Unmarshal(line, &packet); err != nil {
			t.Fatal("decode restore failure packet:", err)
		}
		packets = append(packets, packet)
	}
	found := false
	for _, packet := range packets {
		var typ, requestID string
		var pending bool
		_ = json.Unmarshal(packet["type"], &typ)
		_ = json.Unmarshal(packet["saveRequestId"], &requestID)
		_ = json.Unmarshal(packet["pending"], &pending)
		if typ == "notice" && requestID == "load_startup" && !pending {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("failed restore did not send a request-correlated final notice: %s", output.String())
	}
}

func TestSavegameSlotNoticeCorrelatesRequest(t *testing.T) {
	var output bytes.Buffer
	d := &desktop{wire: newDesktopWriter(&output), projectRevision: "revision",
		savegameSlotBusy: true, savegameSlotGeneration: 8, savegameSlotType: "savegameSlotLoad", savegameSlotRequestID: "load_request"}
	d.finishSavegameSlotWork(&desktopSavegameSlotWork{Type: "savegameSlotLoad", RequestID: "load_request", Generation: 8,
		ProjectRevision: "revision", Err: errors.New("불러오기를 취소했습니다.")})
	if err := d.wire.finish(time.Second); err != nil {
		t.Fatal("finish notice packet:", err)
	}
	var packet map[string]json.RawMessage
	if err := json.Unmarshal(bytes.TrimSpace(output.Bytes()), &packet); err != nil {
		t.Fatal("decode notice packet:", err)
	}
	if string(packet["type"]) != `"notice"` || string(packet["saveRequestId"]) != `"load_request"` ||
		string(packet["pending"]) != "false" || string(packet["message"]) != `"불러오기를 취소했습니다."` {
		t.Fatalf("slot notice lost request correlation: %s", output.String())
	}
}

const desktopSavegameRestartHelperEnv = "VIBEREAL_TEST_SAVEGAME_RESTART_HELPER"

func waitDesktopSavegameSlotWork(t *testing.T, d *desktop, kind string) *desktopSavegameSlotWork {
	t.Helper()
	timer := time.NewTimer(70 * time.Second)
	defer timer.Stop()
	for {
		select {
		case result := <-d.results:
			if result.err != nil || result.kind == "exit" && result.run == d.run {
				t.Fatalf("runtime result %s: %v %s", result.kind, result.err, result.message)
			}
			if result.savegameSlotWork != nil {
				if result.savegameSlotWork.Type != kind {
					t.Fatalf("received %s while waiting for %s", result.savegameSlotWork.Type, kind)
				}
				return result.savegameSlotWork
			}
			d.finish(result)
		case <-timer.C:
			t.Fatalf("timed out waiting for savegame slot work %s", kind)
		}
	}
}

// This helper runs in a new test process, inheriting only the temporary OS
// user-data root, scope, and revision needed to reopen a persisted slot.
func TestDesktopSavegameRestartProcessHelper(t *testing.T) {
	if os.Getenv(desktopSavegameRestartHelperEnv) != "1" {
		return
	}
	project := authoringProject()
	project.Identity = saveIdentityFixture(t)
	d := authoringRuntimeDesktop(t, project)
	d.app.settings = &preferences{}
	playerScope := os.Getenv("VIBEREAL_TEST_SAVEGAME_RESTART_SCOPE") == string(savegame.ScopePlayer)
	if !playerScope {
		d.app.game = nil
	} else {
		d.app.gameDocument = append(json.RawMessage(nil), d.document...)
		d.scene = nil
		if err := d.handleGame(desktopInput{Type: "ready"}); err != nil {
			t.Fatal("initialize player after process restart:", err)
		}
		if !d.savegameContinueAvailable {
			t.Fatal("player startup did not advertise the persisted latest save")
		}
	}
	slot := os.Getenv("VIBEREAL_TEST_SAVEGAME_RESTART_SLOT")
	revision := os.Getenv("VIBEREAL_TEST_SAVEGAME_RESTART_REVISION")
	requestID := "process_restart_load"
	load := desktopInput{Type: "savegameSlotLoad", SaveRequestID: requestID, SaveSlot: slot, SaveExpectedRevision: revision}
	var err error
	if playerScope {
		err = d.handleGame(desktopInput{Type: "continueGame"})
	} else {
		err = d.beginSavegameSlotLoad(load)
	}
	if err != nil {
		t.Fatal("begin load in restarted process:", err)
	}
	work := waitDesktopSavegameSlotWork(t, d, "savegameSlotLoad")
	if work.Err != nil || work.Restore == nil || work.Restore.Candidate == nil {
		t.Fatalf("restarted process did not load the committed slot: %+v", work)
	}
	if playerScope {
		if want := os.Getenv("VIBEREAL_TEST_SAVEGAME_RESTART_SLOT"); work.Restore.Slot != want {
			t.Fatalf("continue selected slot %q, want newest valid %q", work.Restore.Slot, want)
		}
		requestID = work.RequestID
	}
	expectedSession := work.Restore.TargetSession
	d.finishSavegameSlotWork(work)
	frame := authoringWaitFrame(t, d, func(raw map[string]json.RawMessage) bool {
		var registry struct{ Session string }
		_ = json.Unmarshal(raw["registry"], &registry)
		return registry.Session == expectedSession
	})
	var registry struct {
		Session        string `json:"session"`
		LevelID        string `json:"levelId"`
		NextGeneration uint64 `json:"nextGeneration"`
	}
	if err := json.Unmarshal(frame["registry"], &registry); err != nil {
		t.Fatal("decode restarted host registry:", err)
	}
	if registry.Session != expectedSession || registry.Session == os.Getenv("VIBEREAL_TEST_SAVEGAME_RESTART_SOURCE_SESSION") ||
		registry.LevelID != "a" || fmt.Sprint(registry.NextGeneration) != os.Getenv("VIBEREAL_TEST_SAVEGAME_RESTART_GENERATION") {
		t.Fatalf("fresh process did not resume the saved world identity: %+v", registry)
	}
	var restoredToken struct {
		VisitEpoch       string `json:"visitEpoch"`
		ResourceRevision uint64 `json:"resourceRevision"`
	}
	if err := json.Unmarshal(frame["visitEpoch"], &restoredToken.VisitEpoch); err != nil {
		t.Fatal("decode restarted frame visit:", err)
	}
	if err := json.Unmarshal(frame["resourceRevision"], &restoredToken.ResourceRevision); err != nil {
		t.Fatal("decode restarted frame resource revision:", err)
	}
	if armedRequestID := d.noteSavegameRestoreHostFrame(d.run, restoredToken.VisitEpoch, restoredToken.ResourceRevision); armedRequestID != requestID {
		t.Fatalf("restarted process host frame did not arm native acceptance: %q", armedRequestID)
	}
	if d.activeSavegameRestore == nil || d.saveSlotsReceipt != nil {
		t.Fatal("restarted process reported success before native frame acceptance")
	}
	if !d.completeSavegameRestoreFrame(desktopInput{SaveRequestID: requestID, VisitEpoch: restoredToken.VisitEpoch, ResourceRevision: restoredToken.ResourceRevision}) {
		t.Fatal("restarted process did not accept the matching native frame acknowledgement")
	}
	if d.run == "" {
		t.Fatal("restarted process stopped after restore")
	}
	fmt.Printf("SAVEGAME_RESTART_RESTORED scope=%s session=%s level=%s generation=%d\n", d.savegameStoreScope(), registry.Session, registry.LevelID, registry.NextGeneration)
}

func TestDesktopSavegameSlotPersistsAcrossProcessRestartAndResumesHost(t *testing.T) {
	for _, tc := range []struct {
		name   string
		player bool
	}{{name: "editor"}, {name: "player", player: true}} {
		t.Run(tc.name, func(t *testing.T) {
			setStudioTestUserConfigDir(t)
			project := authoringProject()
			project.Identity = saveIdentityFixture(t)
			d := authoringRuntimeDesktop(t, project)
			d.app.settings = &preferences{}
			if tc.player {
				d.app.gameDocument = append(json.RawMessage(nil), d.document...)
				d.scene = nil
				if err := d.handleGame(desktopInput{Type: "ready"}); err != nil {
					t.Fatal("start player before process restart:", err)
				}
				if err := d.handleGame(desktopInput{Type: "newGame"}); err != nil {
					t.Fatal("start new player game before process restart:", err)
				}
			} else {
				d.app.game = nil
				if err := d.startPlay("a"); err != nil {
					t.Fatal("start source play before process restart:", err)
				}
			}
			sourceFrame := authoringWaitFrame(t, d, func(frame map[string]json.RawMessage) bool {
				var registry struct {
					NextGeneration uint64 `json:"nextGeneration"`
				}
				_ = json.Unmarshal(frame["registry"], &registry)
				return registry.NextGeneration >= 2
			})
			var sourceRegistry struct {
				Session        string `json:"session"`
				LevelID        string `json:"levelId"`
				Revision       uint64 `json:"revision"`
				NextGeneration uint64 `json:"nextGeneration"`
			}
			if err := json.Unmarshal(sourceFrame["registry"], &sourceRegistry); err != nil || sourceRegistry.LevelID != "a" || sourceRegistry.Session == "" {
				t.Fatalf("decode source checkpoint boundary: %+v (%v)", sourceRegistry, err)
			}
			if d.runtimeVisit == nil || d.runtimeVisit.checkpointBasis == nil {
				t.Fatal("source host did not publish savegame checkpoint basis")
			}
			d.runtimeVisit.lastBoundary = &enginewire.CaptureBoundary{VisitEpoch: d.runtimeVisit.epoch, ResourceRevision: d.runtimeVisit.revision,
				Session: sourceRegistry.Session, LevelID: sourceRegistry.LevelID, Revision: sourceRegistry.Revision, NextGeneration: sourceRegistry.NextGeneration}
			saveRequest := desktopInput{Type: "savegameSlotSave", SaveRequestID: "process_restart_save", SaveSlot: "manual-1", SaveLabel: "process restart"}
			var saveErr error
			if tc.player {
				saveErr = d.handleGame(desktopInput{Type: "checkpointSave", SaveRequestID: "process_restart_save"})
			} else {
				saveErr = d.beginSavegameSlotSave(saveRequest)
			}
			if saveErr != nil {
				t.Fatal("begin persistent slot save:", saveErr)
			}
			saveWork := waitDesktopSavegameSlotWork(t, d, "savegameSlotSave")
			d.finishSavegameSlotWork(saveWork)
			if saveWork.Err != nil || saveWork.Receipt == nil || !saveWork.Receipt.Committed {
				t.Fatalf("slot was not committed before process restart: %+v", saveWork)
			}
			expectedSlot := "manual-1"
			if tc.player {
				if saveWork.Receipt.Slot != "auto" {
					t.Fatalf("player checkpoint did not write the auto slot: %+v", saveWork.Receipt)
				}
				store, err := savegame.OpenDefault(t.Context(), d.project.Identity.GameID, savegame.ScopePlayer)
				if err != nil {
					t.Fatal("open player slot to seed an older save:", err)
				}
				previous, err := store.LoadAtRevision(t.Context(), "auto", saveWork.Receipt.IndexRevision)
				if err != nil {
					_ = store.Close()
					t.Fatal("read player auto save to seed an older slot:", err)
				}
				metadata := previous.Metadata
				metadata.Slot, metadata.Label = "manual-2", "older player save"
				savedAt, err := time.Parse(time.RFC3339Nano, metadata.SavedAt)
				if err != nil {
					_ = store.Close()
					t.Fatal("parse player save timestamp:", err)
				}
				metadata.SavedAt = savedAt.Add(-time.Second).UTC().Format(time.RFC3339Nano)
				older, err := store.Save(t.Context(), "manual-2", "", metadata, previous.Checkpoint)
				closeErr := store.Close()
				if err != nil || closeErr != nil || !older.Committed {
					t.Fatalf("seed older player save: commit=%+v err=%v close=%v", older, err, closeErr)
				}
				expectedSlot = "auto"
			}
			d.stop()
			d.app.hostEngine.Close()

			cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.v", "-test.run=^TestDesktopSavegameRestartProcessHelper$", "-test.timeout=90s")
			scope := savegame.ScopeEditor
			if tc.player {
				scope = savegame.ScopePlayer
			}
			cmd.Env = append(os.Environ(), desktopSavegameRestartHelperEnv+"=1", "VIBEREAL_TEST_SAVEGAME_RESTART_SCOPE="+string(scope), "VIBEREAL_TEST_SAVEGAME_RESTART_SLOT="+expectedSlot,
				"VIBEREAL_TEST_SAVEGAME_RESTART_REVISION="+saveWork.Receipt.IndexRevision,
				"VIBEREAL_TEST_SAVEGAME_RESTART_SOURCE_SESSION="+sourceRegistry.Session,
				"VIBEREAL_TEST_SAVEGAME_RESTART_GENERATION="+fmt.Sprint(sourceRegistry.NextGeneration))
			output, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("fresh process could not reopen and resume the committed slot: %v\n%s", err, output)
			}
			if !bytes.Contains(output, []byte("SAVEGAME_RESTART_RESTORED scope="+string(scope)+" session=")) {
				t.Fatalf("fresh process omitted restored-host acceptance output:\n%s", output)
			}
		})
	}
}

func TestStopCorrelatesSavegameLoadCancellation(t *testing.T) {
	project := authoringProject()
	project.Identity = saveIdentityFixture(t)
	d := projectFunctionDesktop(t, project)
	previousWire := d.wire
	var output bytes.Buffer
	d.wire = newDesktopWriter(&output)
	d.savegameSlotBusy = true
	d.savegameSlotType = "savegameSlotLoad"
	d.savegameSlotRequestID = "load_request"
	d.savegameSlotGeneration = 3
	if err := d.handle(desktopInput{Type: "stop"}); err != nil {
		t.Fatal("stop pending slot load:", err)
	}
	if err := d.wire.finish(time.Second); err != nil {
		t.Fatal("finish stop packets:", err)
	}
	d.wire = previousWire
	if d.savegameSlotBusy || d.savegameSlotType != "" || d.savegameSlotRequestID != "" || d.savegameSlotGeneration != 4 {
		t.Fatalf("stop did not invalidate the pending load: busy=%v type=%q request=%q generation=%d", d.savegameSlotBusy, d.savegameSlotType, d.savegameSlotRequestID, d.savegameSlotGeneration)
	}
	if !bytes.Contains(output.Bytes(), []byte(`"saveRequestId":"load_request"`)) ||
		!bytes.Contains(output.Bytes(), []byte(`"message":"저장 슬롯 불러오기를 취소했습니다."`)) {
		t.Fatalf("stop did not send a correlated cancellation: %s", output.String())
	}
}
