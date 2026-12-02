package studioapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func projectSaveSetOp(d *desktop, enabled bool, version uint32) desktopInput {
	return desktopInput{Type: "projectSaveSet", SaveRequestID: "save_settings",
		BaseProjectRevision: d.projectRevision, SaveEnabled: &enabled, SaveDataVersion: &version}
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

func TestProjectSavePacketStrictnessAndErrorCorrelation(t *testing.T) {
	base := fields{"type": "projectSaveSet", "ipc": fields{"session": "session", "seq": 1}, "baseProjectRevision": "base", "saveRequestId": "save_form", "saveEnabled": true, "dataVersion": 1}
	valid := gameUITestJSON(t, base)
	if err := validateProjectSaveCommandPacket(valid, "projectSaveSet"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"unknown", "injected id", "missing enabled", "null enabled", "null version", "zero", "fraction", "overflow", "alias", "duplicate", "surrogate", "fork extra"} {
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

func TestProjectSaveAdmissionPreservesOutputsAndUI13Guard(t *testing.T) {
	for _, version := range []int{1, 3, 12, 13} {
		for _, enabled := range []bool{false, true} {
			d := releaseDesktopFixture(t, version)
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
			if err := d.startPlay(d.project.StartLevelID); err == nil || d.run != "" || d.wantPlay || d.logicalSession != "" {
				t.Fatal("authoring identity entered gameplay", err)
			}
			if _, err := parsePackagedProject(before); err == nil || !strings.Contains(err.Error(), "파일 형식 15") {
				t.Fatal("player accepted editor envelope", err)
			}
			if _, err := d.project.nativeDeploymentProject(); err == nil {
				t.Fatal("deployment silently discarded identity")
			}
			if _, err := d.app.exportGame(d.project); err == nil {
				t.Fatal("HTML silently discarded identity")
			}
			if _, err := d.app.gameProjectHTML(d.project); err == nil {
				t.Fatal("direct HTML path bypassed identity admission")
			}
			path := filepath.Join(t.TempDir(), "existing.game")
			if err := os.WriteFile(path, []byte("existing-output"), 0600); err != nil {
				t.Fatal(err)
			}
			called := false
			err := exportNativeGameWithTemplate(context.Background(), d.project, "windows-x64", path, func(string) (io.ReadCloser, error) {
				called = true
				return nil, errors.New("must not open template")
			})
			if err == nil || called {
				t.Fatal("unsupported game reached template/output path")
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
