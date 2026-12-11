package studioapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"vibereal.studio/editor/internal/gameidentity"
	"vibereal.studio/editor/internal/savegame"
)

func setStudioTestUserConfigDir(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "xdg-config"))
	t.Setenv("APPDATA", filepath.Join(home, "appdata"))
}

func projectSaveSetOp(d *desktop, enabled bool, version uint32) desktopInput {
	return desktopInput{Type: "projectSaveSet", SaveRequestID: "save_settings",
		BaseProjectRevision: d.projectRevision, SaveEnabled: &enabled, SaveDataVersion: &version, SaveMigrationsJSON: ""}
}

func projectSaveCommandPacket(t *testing.T, d *desktop, op desktopInput) (fields, error) {
	t.Helper()
	var output bytes.Buffer
	wire := newDesktopWriter(&output)
	previous := d.wire
	d.wire = wire
	err := d.handle(op)
	if finish := wire.finish(time.Second); finish != nil {
		t.Fatal(finish)
	}
	d.wire = previous
	if d.saveReceipt != nil {
		t.Fatal("save receipt survived publication")
	}
	var packet fields
	if output.Len() != 0 {
		if err := json.Unmarshal(bytes.TrimSpace(output.Bytes()), &packet); err != nil {
			t.Fatal("unexpected command output", output.String(), err)
		}
	}
	return packet, err
}

func TestProjectSaveDesktopIdentityLifetimeAndPersistence(t *testing.T) {
	d := releaseDesktopFixture(t, 1)
	legacy := bytes.Clone(d.document)
	unchanged := desktopUISnapshot(t, d)
	packet, err := projectSaveCommandPacket(t, d, projectSaveSetOp(d, false, 1))
	if err != nil || packet["projectSaveReceipt"] == nil {
		t.Fatal("default settings did not acknowledge the no-op", err)
	}
	unchanged()
	packet, err = projectSaveCommandPacket(t, d, projectSaveSetOp(d, true, 1))
	if err != nil || d.project.Identity == nil || d.project.Version != 3 || len(d.undo) != 1 {
		t.Fatal("first enablement failed", err)
	}
	id := d.project.Identity.GameID
	configured := bytes.Clone(d.document)
	receipt := packet["projectSaveReceipt"].(map[string]any)
	state := packet["projectSave"].(map[string]any)
	if receipt["projectRevision"] != d.projectRevision || receipt["requestId"] != "save_settings" || state["runtimeSupported"] != false || packet["htmlExportSupported"] != false || packet["playSupported"] != false || packet["nativeExportSupported"] != false || !strings.Contains(packet["message"].(string), savegameRuntimeUnavailable) {
		t.Fatal("missing committed receipt or implementation limit", packet)
	}
	loaded, err := d.app.readProject()
	if err != nil || loaded.Game == nil || !reflect.DeepEqual(loaded.Game.Identity, d.project.Identity) {
		t.Fatal("project autosave lost identity", err)
	}
	path := filepath.Join(t.TempDir(), "다른 이름.vibereal.json")
	if err := d.handle(desktopInput{Type: "save", Path: path}); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(saved, configured) {
		t.Fatal("save-as changed identity", err)
	}
	if err := d.handle(desktopInput{Type: "undo"}); err != nil || d.project.Identity != nil || !bytes.Equal(d.document, legacy) {
		t.Fatal("undo failed to preserve the pre-enablement document", err)
	}
	if err := d.handle(desktopInput{Type: "redo"}); err != nil || d.project.Identity.GameID != id || !bytes.Equal(d.document, configured) {
		t.Fatal("redo minted a replacement identity", err)
	}
	if err := d.handle(desktopInput{Type: "projectRename", Name: "이름 변경"}); err != nil || d.project.Identity.GameID != id {
		t.Fatal("rename changed identity", err)
	}
	if err := d.handle(releaseSetOp(d)); err != nil || d.project.Identity.GameID != id {
		t.Fatal("branding changed identity", err)
	}
	if err := d.handle(projectSaveSetOp(d, false, 2)); err != nil || d.project.Identity.GameID != id || d.project.Identity.SaveEnabled || d.project.Identity.DataVersion != 2 {
		t.Fatal("disabling saves lost identity/version", err)
	}
	beforeFork := bytes.Clone(d.document)
	if err := d.handle(desktopInput{Type: "projectSaveFork", SaveRequestID: "fork_game", BaseProjectRevision: d.projectRevision}); err != nil || d.project.Identity.GameID == id || d.project.Identity.SaveEnabled || d.project.Identity.DataVersion != 2 {
		t.Fatal("explicit distinct-game fork failed", err)
	}
	if err := d.handle(desktopInput{Type: "undo"}); err != nil || !bytes.Equal(d.document, beforeFork) || d.project.Identity.GameID != id {
		t.Fatal("fork undo failed", err)
	}
}

func TestProjectSaveMigrationPlanCanBeAuthoredAndValidatedThroughSettings(t *testing.T) {
	d := releaseDesktopFixture(t, 12)
	plan := `{"steps":[{"fromVersion":1,"toVersion":2,"variableRenames":[],"variableDefaults":[],"enumMappings":[],"levelFallbacks":[],"continuationPolicy":"preserve-compatible"}]}`
	op := projectSaveSetOp(d, true, 2)
	op.SaveMigrationsJSON = plan
	packet, err := projectSaveCommandPacket(t, d, op)
	if err != nil || d.project.Identity == nil || d.project.Identity.Version != gameidentity.MigrationSettingsVersion || d.project.Identity.Migrations == nil {
		t.Fatal("valid migration plan was not committed by project settings", err, d.project.Identity)
	}
	saved, ok := packet["projectSave"].(map[string]any)
	migration, migrationOK := saved["migrations"].(map[string]any)
	steps, stepsOK := migration["steps"].([]any)
	if !ok || !migrationOK || !stepsOK || len(steps) != 1 {
		t.Fatal("committed settings state omitted the migration plan", packet)
	}
	loaded, err := d.app.readProject()
	if err != nil || loaded.Game == nil || loaded.Game.Identity.Migrations == nil || loaded.Game.Identity.Migrations.Steps[0].ToVersion != 2 {
		t.Fatal("project file did not persist the authored migration plan", err, loaded)
	}
	before := bytes.Clone(d.document)
	bad := projectSaveSetOp(d, true, 3)
	bad.SaveMigrationsJSON = `{"steps":[{"fromVersion":1,"toVersion":2,"variableRenames":[],"variableDefaults":[],"enumMappings":[],"levelFallbacks":[],"continuationPolicy":"preserve-compatible"}]}`
	if _, err := projectSaveCommandPacket(t, d, bad); err == nil || !bytes.Equal(before, d.document) || d.project.Identity.Migrations.Steps[0].ToVersion != 2 {
		t.Fatal("discontinuous plan was accepted or changed the existing project", err)
	}
}

func TestProjectSaveDesktopRejectionAndWriteFailurePreserveState(t *testing.T) {
	for _, kind := range []string{"stale", "request", "missing enabled", "missing version", "zero version", "disabled legacy version", "play", "preparing", "fork extra", "write failure"} {
		t.Run(kind, func(t *testing.T) {
			d := releaseDesktopFixture(t, 12)
			op := projectSaveSetOp(d, true, 1)
			switch kind {
			case "stale":
				op.BaseProjectRevision = "old"
			case "request":
				op.SaveRequestID = "bad request"
			case "missing enabled":
				op.SaveEnabled = nil
			case "missing version":
				op.SaveDataVersion = nil
			case "zero version":
				*op.SaveDataVersion = 0
			case "disabled legacy version":
				*op.SaveEnabled, *op.SaveDataVersion = false, 2
			case "play":
				d.run = "running"
			case "preparing":
				d.wantPlay = true
			case "fork extra":
				op.Type = "projectSaveFork"
			case "write failure":
				// An existing directory cannot be atomically replaced by the file.
				if err := os.Remove(filepath.Join(d.app.dir, "project.json")); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(filepath.Join(d.app.dir, "project.json"), 0700); err != nil {
					t.Fatal(err)
				}
			}
			before := bytes.Clone(d.document)
			revision, version := d.projectRevision, d.version
			_, err := projectSaveCommandPacket(t, d, op)
			if err == nil || !bytes.Equal(before, d.document) || d.project.Identity != nil || d.projectRevision != revision || d.version != version || len(d.undo) != 0 || len(d.redo) != 0 {
				t.Fatal("rejected setting published a candidate", err)
			}
		})
	}
}

func TestProjectSaveSlotInspectionReturnsSafeSummaryAndSeparatesScopes(t *testing.T) {
	setStudioTestUserConfigDir(t)
	d := releaseDesktopFixture(t, 12)
	enabled := true
	version := uint32(1)
	if err := d.setProjectSave(projectSaveSetOp(d, enabled, version)); err != nil {
		t.Fatal("enable savegame identity", err)
	}

	snapshot, err := inspectProjectSaveSlots(t.Context(), d.project, "inspect_slots")
	if err != nil || snapshot.GameID == "" || snapshot.RequestID != "inspect_slots" || len(snapshot.Slots) != 4 {
		t.Fatal("inspect empty editor slots", snapshot, err)
	}
	wantSlots := []string{"manual-1", "manual-2", "manual-3", "auto"}
	for i, slot := range wantSlots {
		if snapshot.Slots[i].Slot != slot || snapshot.Slots[i].Status != "empty" || snapshot.Slots[i].Revision != "" || snapshot.Slots[i].Current != nil || snapshot.Slots[i].Previous != nil {
			t.Fatalf("unexpected empty slot summary: %+v", snapshot.Slots[i])
		}
	}

	contentHash, err := savegameContentHash(d.document)
	if err != nil {
		t.Fatal("content hash", err)
	}
	store, err := savegame.OpenDefault(t.Context(), d.project.Identity.GameID, savegame.ScopeEditor)
	if err != nil {
		t.Fatal("open editor store", err)
	}
	metadata := savegame.Metadata{GameID: d.project.Identity.GameID, Slot: "manual-1", Label: "테스트 슬롯", SavedAt: "2026-12-04T00:00:00Z", LevelID: d.project.StartLevelID, ContentHash: contentHash, DataVersion: 1, RuntimeVersion: 1}
	first, err := store.Save(t.Context(), "manual-1", "", metadata, []byte("opaque checkpoint one"))
	metadata.Label = "최신 테스트 슬롯"
	second, secondErr := store.Save(t.Context(), "manual-1", first.State.Revision, metadata, []byte("opaque checkpoint two"))
	if closeErr := store.Close(); err == nil {
		err = closeErr
	}
	if err != nil || secondErr != nil || !first.Committed || !second.Committed {
		t.Fatal("write fixture slots", first, second, err, secondErr)
	}

	snapshot, err = inspectProjectSaveSlots(t.Context(), d.project, "inspect_again")
	if err != nil || snapshot.Slots[0].Status != "valid" || snapshot.Slots[0].Revision != second.State.Revision || snapshot.Slots[0].Current == nil || snapshot.Slots[0].Current.Label != metadata.Label || snapshot.Slots[0].CurrentRevision != second.State.Current.Revision || snapshot.Slots[0].Previous == nil || snapshot.Slots[0].Previous.Label != "테스트 슬롯" || snapshot.Slots[0].PreviousRevision != first.State.Current.Revision || snapshot.Slots[1].Status != "empty" {
		t.Fatal("inspect saved editor slot", snapshot, err)
	}
	player, err := savegame.OpenDefault(t.Context(), d.project.Identity.GameID, savegame.ScopePlayer)
	if err != nil {
		t.Fatal("open player store", err)
	}
	playerState, inspectErr := player.Inspect(t.Context(), "manual-1")
	closeErr := player.Close()
	if inspectErr != nil || closeErr != nil || playerState.Status != "empty" {
		t.Fatal("editor slot leaked into player scope", playerState, inspectErr, closeErr)
	}

	d.project.Identity.SaveEnabled = false
	if _, err := inspectProjectSaveSlots(t.Context(), d.project, "inspect_disabled"); err == nil {
		t.Fatal("disabled savegame identity was allowed to inspect slots")
	}
}

func TestProjectSavePacketStrictnessAndErrorCorrelation(t *testing.T) {
	base := fields{"type": "projectSaveSet", "ipc": fields{"session": "session", "seq": 1}, "baseProjectRevision": "base", "saveRequestId": "save_form", "saveEnabled": true, "dataVersion": 1, "migrationsJSON": ""}
	valid := gameUITestJSON(t, base)
	if err := validateProjectSaveCommandPacket(valid, "projectSaveSet"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"unknown", "injected id", "missing enabled", "null enabled", "null version", "missing migrations", "wrong migrations type", "bad migrations JSON", "zero", "fraction", "overflow", "alias", "duplicate", "surrogate", "fork extra"} {
		t.Run(name, func(t *testing.T) {
			var changed fields
			_ = json.Unmarshal(valid, &changed)
			kind := "projectSaveSet"
			switch name {
			case "unknown":
				changed["extra"] = true
			case "injected id":
				changed["gameId"] = "12345678-1234-4234-8234-123456789abc"
			case "missing enabled":
				delete(changed, "saveEnabled")
			case "null enabled":
				changed["saveEnabled"] = nil
			case "null version":
				changed["dataVersion"] = nil
			case "missing migrations":
				delete(changed, "migrationsJSON")
			case "wrong migrations type":
				changed["migrationsJSON"] = map[string]any{"steps": []any{}}
			case "bad migrations JSON":
				changed["migrationsJSON"] = `{"steps":[{"fromVersion":1}]}`
			case "zero":
				changed["dataVersion"] = 0
			case "fraction":
				changed["dataVersion"] = 1.5
			case "overflow":
				changed["dataVersion"] = uint64(1) << 32
			case "alias":
				changed["SaveEnabled"] = true
			case "fork extra":
				kind, changed["type"] = "projectSaveFork", "projectSaveFork"
			}
			raw := gameUITestJSON(t, changed)
			if name == "duplicate" {
				raw = append([]byte(`{"saveEnabled":true,`), raw[1:]...)
			}
			if name == "surrogate" {
				raw = bytes.Replace(raw, []byte(`"save_form"`), []byte(`"\ud800"`), 1)
			}
			if err := validateProjectSaveCommandPacket(raw, kind); err == nil {
				t.Fatal("invalid settings request was accepted", string(raw))
			}
		})
	}
	for _, duplicate := range []bool{false, true} {
		var out bytes.Buffer
		wire := newDesktopWriter(&out)
		d := &desktop{wire: wire}
		raw := valid
		if duplicate {
			raw = append([]byte(`{"saveRequestId":"another",`), raw[1:]...)
		}
		d.commandNotice(raw, "rejected")
		if err := wire.finish(time.Second); err != nil {
			t.Fatal(err)
		}
		var notice fields
		if err := json.Unmarshal(out.Bytes(), &notice); err != nil || !duplicate && notice["saveRequestId"] != "save_form" || duplicate && notice["saveRequestId"] != nil {
			t.Fatal("error correlation accepted an ambiguous request", err, notice)
		}
	}
}

func TestProjectSaveSlotsPacketStrictnessAndErrorCorrelation(t *testing.T) {
	base := fields{"type": "savegameSlots", "ipc": fields{"session": "session", "seq": 1}, "saveRequestId": "inspect_slots"}
	valid := gameUITestJSON(t, base)
	if err := validateProjectSaveSlotsCommandPacket(valid, "savegameSlots"); err != nil {
		t.Fatal("valid slot inspection was rejected", err)
	}
	for _, name := range []string{"missing request", "unknown field", "bad request", "duplicate request", "invalid unicode"} {
		t.Run(name, func(t *testing.T) {
			var changed fields
			_ = json.Unmarshal(valid, &changed)
			switch name {
			case "missing request":
				delete(changed, "saveRequestId")
			case "unknown field":
				changed["path"] = "/tmp/outside"
			case "bad request":
				changed["saveRequestId"] = "bad request"
			}
			raw := gameUITestJSON(t, changed)
			if name == "duplicate request" {
				raw = append([]byte(`{"saveRequestId":"other",`), raw[1:]...)
			}
			if name == "invalid unicode" {
				raw = bytes.Replace(raw, []byte(`"inspect_slots"`), []byte(`"\ud800"`), 1)
			}
			if err := validateProjectSaveSlotsCommandPacket(raw, "savegameSlots"); err == nil {
				t.Fatal("invalid slot inspection was accepted", string(raw))
			}
		})
	}
	var out bytes.Buffer
	wire := newDesktopWriter(&out)
	d := &desktop{wire: wire}
	raw := valid
	d.commandNotice(raw, "rejected")
	if err := wire.finish(time.Second); err != nil {
		t.Fatal(err)
	}
	var notice fields
	if err := json.Unmarshal(out.Bytes(), &notice); err != nil || notice["saveRequestId"] != "inspect_slots" {
		t.Fatal("slot inspection rejection did not retain its request id", err, notice)
	}
}

func TestProjectSaveSlotMutationPacketsAreExactAndCorrelated(t *testing.T) {
	revision := strings.Repeat("a", 64)
	backup := strings.Repeat("b", 64)
	for _, tc := range []struct {
		kind   string
		fields fields
	}{
		{"checkpointSave", fields{"type": "checkpointSave", "ipc": fields{"session": "session", "seq": 1}, "saveRequestId": "checkpoint_save"}},
		{"savegameSlotRecover", fields{"type": "savegameSlotRecover", "ipc": fields{"session": "session", "seq": 1}, "saveRequestId": "recover_slot", "slot": "manual-1", "expectedRevision": revision, "backupRevision": backup}},
		{"savegameSlotDelete", fields{"type": "savegameSlotDelete", "ipc": fields{"session": "session", "seq": 1}, "saveRequestId": "delete_slot", "slot": "manual-1", "expectedRevision": revision}},
		{"savegameSlotLoad", fields{"type": "savegameSlotLoad", "ipc": fields{"session": "session", "seq": 1}, "saveRequestId": "load_slot", "slot": "manual-1", "expectedRevision": revision}},
		{"savegameSlotSave", fields{"type": "savegameSlotSave", "ipc": fields{"session": "session", "seq": 1}, "saveRequestId": "save_slot", "slot": "manual-1", "expectedRevision": "", "label": ""}},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			valid := gameUITestJSON(t, tc.fields)
			if err := validateProjectSaveSlotsCommandPacket(valid, tc.kind); err != nil {
				t.Fatal("valid slot mutation was rejected", err)
			}
			var decoded fields
			if err := json.Unmarshal(valid, &decoded); err != nil {
				t.Fatal(err)
			}
			mutations := []func(fields){
				func(value fields) { value["unexpected"] = true },
				func(value fields) { value["saveRequestId"] = "bad request" },
			}
			if tc.kind != "checkpointSave" {
				mutations = append(mutations,
					func(value fields) { value["slot"] = "../../outside" },
					func(value fields) { value["expectedRevision"] = strings.Repeat("A", 64) },
				)
			}
			for _, mutate := range mutations {
				bad := fields{}
				for key, value := range decoded {
					bad[key] = value
				}
				mutate(bad)
				if err := validateProjectSaveSlotsCommandPacket(gameUITestJSON(t, bad), tc.kind); err == nil {
					t.Fatal("invalid slot mutation was accepted", bad)
				}
			}
		})
	}
	var out bytes.Buffer
	wire := newDesktopWriter(&out)
	d := &desktop{wire: wire}
	d.commandNotice(gameUITestJSON(t, fields{"type": "savegameSlotRecover", "ipc": fields{"session": "session", "seq": 1}, "saveRequestId": "recover_slot", "slot": "manual-1", "expectedRevision": revision, "backupRevision": backup}), "rejected")
	if err := wire.finish(time.Second); err != nil {
		t.Fatal(err)
	}
	var notice fields
	if err := json.Unmarshal(out.Bytes(), &notice); err != nil || notice["saveRequestId"] != "recover_slot" {
		t.Fatal("slot mutation rejection lost its request ID", err, notice)
	}
	out.Reset()
	wire = newDesktopWriter(&out)
	d = &desktop{wire: wire}
	d.commandNotice(gameUITestJSON(t, fields{"type": "checkpointSave", "ipc": fields{"session": "session", "seq": 1}, "saveRequestId": "checkpoint_save"}), "rejected")
	if err := wire.finish(time.Second); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(out.Bytes(), &notice); err != nil || notice["saveRequestId"] != "checkpoint_save" || notice["pending"] != false {
		t.Fatal("checkpoint save rejection did not clear its native menu request", err, notice)
	}
}

func TestPlayerAutoSaveSlotRevisionRequiresIntactCurrentSlot(t *testing.T) {
	tests := []struct {
		name     string
		snapshot *projectSaveSlotsSnapshot
		want     string
		wantErr  bool
	}{
		{name: "empty", snapshot: &projectSaveSlotsSnapshot{GameID: "game", Slots: []projectSaveSlotSummary{{Slot: "auto", Status: "empty"}}}},
		{name: "valid", snapshot: &projectSaveSlotsSnapshot{GameID: "game", Slots: []projectSaveSlotSummary{{Slot: "auto", Status: "valid", Revision: strings.Repeat("a", 64), Current: &savegame.Metadata{Slot: "auto"}}}}, want: strings.Repeat("a", 64)},
		{name: "corrupt", snapshot: &projectSaveSlotsSnapshot{GameID: "game", Slots: []projectSaveSlotSummary{{Slot: "auto", Status: "corrupt", Revision: strings.Repeat("a", 64)}}}, wantErr: true},
		{name: "missing", snapshot: &projectSaveSlotsSnapshot{GameID: "game"}, wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := playerAutoSaveSlotRevision(tc.snapshot)
			if (err != nil) != tc.wantErr || got != tc.want {
				t.Fatalf("playerAutoSaveSlotRevision() = %q, %v; want %q, error=%v", got, err, tc.want, tc.wantErr)
			}
		})
	}
}
func TestProjectSaveSlotRecoveryAndDeleteUseDisplayedRevisions(t *testing.T) {
	for _, tc := range []struct {
		name   string
		scope  savegame.Scope
		player bool
	}{{name: "editor", scope: savegame.ScopeEditor}, {name: "player", scope: savegame.ScopePlayer, player: true}} {
		t.Run(tc.name, func(t *testing.T) {
			setStudioTestUserConfigDir(t)
			d := releaseDesktopFixture(t, 12)
			d.ctx = t.Context()
			id, err := gameidentity.New()
			if err != nil {
				t.Fatal(err)
			}
			d.project.Identity = &gameidentity.Settings{Version: gameidentity.SettingsVersion, GameID: id, DataVersion: 1, SaveEnabled: true}
			document, err := d.project.portable()
			if err != nil {
				t.Fatal("encode save-enabled test project", err)
			}
			d.document = append(json.RawMessage(nil), document...)
			if tc.player {
				d.app.game = &d.project
				d.app.gameDocument = append(json.RawMessage(nil), document...)
				d.run = "active_player_session"
				for _, kind := range []string{"savegameSlotRecover", "savegameSlotDelete"} {
					if _, err := projectSaveCommandPacket(t, d, desktopInput{Type: kind, SaveRequestID: "blocked_while_playing", SaveSlot: "manual-1"}); err == nil {
						t.Fatalf("player accepted %s while gameplay was active", kind)
					}
				}
				d.run = ""
			}
			store, err := savegame.OpenDefault(t.Context(), id, tc.scope)
			if err != nil {
				t.Fatal("open scoped savegame store", err)
			}
			metadata := savegame.Metadata{GameID: id, Slot: "manual-1", Label: "first", SavedAt: "2026-12-04T12:00:00Z", LevelID: "level_one", ContentHash: strings.Repeat("a", 64), DataVersion: 1, RuntimeVersion: 1}
			first, err := store.Save(t.Context(), "manual-1", "", metadata, []byte("first checkpoint"))
			if err != nil || !first.Committed {
				t.Fatal("first slot generation was not committed", err, first)
			}
			metadata.Label, metadata.SavedAt = "second", "2026-12-04T12:01:00Z"
			second, err := store.Save(t.Context(), "manual-1", first.State.Revision, metadata, []byte("second checkpoint"))
			if err != nil || !second.Committed || second.State.Previous == nil {
				t.Fatal("second slot generation did not retain a previous candidate", err, second)
			}
			if err := store.Close(); err != nil {
				t.Fatal(err)
			}
			otherScope := savegame.ScopeEditor
			if tc.scope == savegame.ScopeEditor {
				otherScope = savegame.ScopePlayer
			}
			untouched, err := inspectProjectSaveSlotsInScope(t.Context(), d.project, "inspect_other_scope", otherScope)
			if err != nil || untouched.Slots[0].Status != "empty" || untouched.Slots[0].Revision != "" {
				t.Fatal("slot data crossed storage scopes", untouched, err)
			}

			backupRevision := second.State.Previous.Revision
			recovered, err := projectSaveCommandPacket(t, d, desktopInput{Type: "savegameSlotRecover", SaveRequestID: "recover_real", SaveSlot: "manual-1", SaveExpectedRevision: second.State.Revision, SaveBackupRevision: backupRevision})
			if err != nil {
				t.Fatal("explicit previous generation recovery failed", err)
			}
			receipt, ok := recovered["savegameSlotReceipt"].(map[string]any)
			if !ok || receipt["requestId"] != "recover_real" || receipt["committed"] != true || receipt["type"] != "savegameSlotRecover" || receipt["indexRevision"] == "" {
				t.Fatal("recovery did not publish its correlated commit receipt", recovered)
			}
			current, err := inspectProjectSaveSlotsInScope(t.Context(), d.project, "inspect_recovered", tc.scope)
			if err != nil || current.Slots[0].Status != "valid" || current.Slots[0].CurrentRevision != backupRevision || current.Slots[0].Current == nil || current.Slots[0].Current.Label != "first" {
				t.Fatal("recovery did not make the displayed previous generation current", current, err)
			}
			deleted, err := projectSaveCommandPacket(t, d, desktopInput{Type: "savegameSlotDelete", SaveRequestID: "delete_real", SaveSlot: "manual-1", SaveExpectedRevision: receipt["indexRevision"].(string)})
			if err != nil {
				t.Fatal("revision-matched slot deletion failed", err)
			}
			deletedReceipt, ok := deleted["savegameSlotReceipt"].(map[string]any)
			if !ok || deletedReceipt["requestId"] != "delete_real" || deletedReceipt["committed"] != true || deletedReceipt["type"] != "savegameSlotDelete" {
				t.Fatal("deletion did not publish its correlated commit receipt", deleted)
			}
			state, err := inspectProjectSaveSlotsInScope(t.Context(), d.project, "inspect_deleted", tc.scope)
			if err != nil || state.Slots[0].Status != "empty" || state.Slots[0].Revision == "" {
				t.Fatal("delete did not publish an explicit empty tombstone", state, err)
			}
			if _, err := projectSaveCommandPacket(t, d, desktopInput{Type: "savegameSlotDelete", SaveRequestID: "delete_stale", SaveSlot: "manual-1", SaveExpectedRevision: receipt["indexRevision"].(string)}); err == nil || !strings.Contains(err.Error(), "조회 이후 변경") {
				t.Fatal("stale deletion was accepted", err)
			}
			untouched, err = inspectProjectSaveSlotsInScope(t.Context(), d.project, "inspect_other_scope_again", otherScope)
			if err != nil || untouched.Slots[0].Status != "empty" || untouched.Slots[0].Revision != "" {
				t.Fatal("recovery or deletion changed the other scope", untouched, err)
			}
		})
	}
}

func TestProjectSaveAdmissionPreservesOutputsAndUI13Guard(t *testing.T) {
	for _, version := range []int{1, 3, 12, 13} {
		for _, enabled := range []bool{false, true} {
			d := releaseDesktopFixture(t, version)
			d.app.files = os.DirFS("../../web")
			if err := d.handle(projectSaveSetOp(d, true, 1)); err != nil {
				t.Fatal(err)
			}
			if !enabled {
				if err := d.handle(projectSaveSetOp(d, false, 1)); err != nil {
					t.Fatal(err)
				}
			}
			before := bytes.Clone(d.document)
			id := d.project.Identity.GameID
			gameID, gameIDErr := id.String()
			if gameIDErr != nil {
				t.Fatal(gameIDErr)
			}
			if err := d.project.checkSavegameRuntime(); err != nil {
				t.Fatal("valid authoring identity rejected by the source runtime", err)
			}
			if _, err := parsePackagedProject(before); err == nil || !strings.Contains(err.Error(), "파일 형식 15") {
				t.Fatal("player accepted editor envelope", err)
			}
			deployed, err := d.project.nativeDeploymentProject()
			if err != nil || deployed.Identity == nil || deployed.Identity.GameID != id || deployed.Release != nil {
				t.Fatal("deployment did not preserve save identity", err)
			}
			page, htmlErr := d.app.exportGame(d.project)
			directPage, directErr := d.app.gameProjectHTML(d.project)
			htmlSupported := version == 13 || version < 12 && !enabled
			if htmlSupported {
				if htmlErr != nil || directErr != nil {
					t.Fatal("supported HTML export rejected the project identity", htmlErr, directErr)
				}
				if version == 13 && enabled && (!strings.Contains(page, `"gameId":"`+gameID+`"`) || !strings.Contains(directPage, `"gameId":"`+gameID+`"`)) {
					t.Fatal("format13 HTML export discarded the enabled browser-save identity")
				}
			} else if htmlErr == nil || directErr == nil {
				t.Fatal("unsupported HTML save identity or project format was admitted", version, enabled)
			}
			path := filepath.Join(t.TempDir(), "existing.game")
			if err := os.WriteFile(path, []byte("existing-output"), 0600); err != nil {
				t.Fatal(err)
			}
			if version < 13 {
				if err := d.project.checkSavegameTemplateRuntime(); err == nil || !strings.Contains(err.Error(), savegameRuntimeUnavailable) {
					t.Fatal("stale embedded templates were advertised as savegame-ready", err)
				}
			} else if err := d.project.checkGameUIRuntime(); err == nil {
				t.Fatal("UI13 project was advertised as runnable")
			}
			if got, _ := os.ReadFile(path); string(got) != "existing-output" {
				t.Fatal("failed export changed existing output")
			}
			if err := d.handle(desktopInput{Type: "exportNative", Target: "windows-x64", Path: path}); err == nil || d.exporting {
				t.Fatal("desktop scheduled an unsupported export", err)
			}
			if !bytes.Equal(before, d.document) || d.project.Identity.GameID != id || version == 13 && d.project.checkGameUIRuntime() == nil {
				t.Fatal("admission changed authored identity or lifted UI13")
			}
		}
	}
}

func TestProjectSaveCLIRejectsBeforeOutputReservation(t *testing.T) {
	d := releaseDesktopFixture(t, 12)
	if err := d.handle(projectSaveSetOp(d, true, 1)); err != nil {
		t.Fatal(err)
	}
	input := filepath.Join(t.TempDir(), "source.vibereal.json")
	if err := os.WriteFile(input, d.document, 0600); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(t.TempDir(), "new-output")
	var stdout, stderr bytes.Buffer
	called := false
	code := runNativeExportCLI(t.Context(), editorOptions{project: input, output: output, target: "all", exportNative: true}, &stdout, &stderr,
		func(context.Context, GameProject, string, string) error { called = true; return nil })
	if code == 0 || called || !strings.Contains(stdout.String()+stderr.String(), savegameRuntimeUnavailable) {
		t.Fatal("CLI failed to explain unsupported metadata", code, stdout.String(), stderr.String())
	}
	if _, err := os.Lstat(output); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("CLI reserved output before admission", err)
	}
	if raw, err := os.ReadFile(input); err != nil || !bytes.Equal(raw, d.document) {
		t.Fatal("CLI changed source", err)
	}
}

func TestProjectSaveCommitInvalidatesOldAIWithoutLosingIdentity(t *testing.T) {
	d := releaseDesktopFixture(t, 12)
	oldVersion := d.version
	updated := mustProjectView(t, d.project, d.project.ActiveLevelID)
	updated.Name = "stale AI scene"
	cancelled := false
	d.cancelEdit = func() { cancelled = true }
	if err := d.handle(projectSaveSetOp(d, true, 1)); err != nil || !cancelled || d.version == oldVersion {
		t.Fatal("settings commit did not invalidate prior work", err)
	}
	before := bytes.Clone(d.document)
	d.finish(taskResult{kind: "plan", version: oldVersion, raw: gameUITestJSON(t, updated), prompt: "stale", message: "stale"})
	if !bytes.Equal(before, d.document) {
		t.Fatal("stale AI response replaced identity")
	}
}
