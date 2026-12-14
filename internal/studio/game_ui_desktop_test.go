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

func desktopUIFixture(t *testing.T, withUI bool) (*desktop, *GameUI) {
	t.Helper()
	p := gameUITestProject(t)
	ui := cloneGameUI(p.UI)
	if !withUI {
		p.Version, p.UI = 12, nil
	}
	d := projectFunctionDesktop(t, p)
	d.geometry = &meshResult{Parts: json.RawMessage(`[]`)}
	return d, ui
}

func desktopUISnapshot(t *testing.T, d *desktop) func() {
	t.Helper()
	file := filepath.Join(d.app.dir, "project.json")
	disk, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	doc, scene := bytes.Clone(d.document), bytes.Clone(d.scene)
	project := gameUITestJSON(t, d.project)
	revision, version := d.projectRevision, d.version
	undo, redo := gameUITestJSON(t, d.undo), gameUITestJSON(t, d.redo)
	geometry := d.geometry
	return func() {
		t.Helper()
		after, err := os.ReadFile(file)
		if err != nil || !bytes.Equal(disk, after) || !bytes.Equal(doc, d.document) || !bytes.Equal(scene, d.scene) ||
			!bytes.Equal(project, gameUITestJSON(t, d.project)) || revision != d.projectRevision || version != d.version ||
			!bytes.Equal(undo, gameUITestJSON(t, d.undo)) || !bytes.Equal(redo, gameUITestJSON(t, d.redo)) || d.geometry != geometry {
			t.Fatal("rejected edit changed persisted document, authoring state, history, or geometry", err)
		}
	}
}

func TestGameUIDesktopCommitNoopUndoRedoAndReopen(t *testing.T) {
	d, ui := desktopUIFixture(t, false)
	original, geometry := bytes.Clone(d.document), d.geometry
	op := desktopInput{Type: "gameUISet", BaseProjectRevision: d.projectRevision, GameUI: gameUITestJSON(t, ui)}
	if err := d.handle(op); err != nil {
		t.Fatal(err)
	}
	if d.project.Version != 13 || d.project.UI == nil || len(d.undo) != 1 || d.projectRevision == "initial" || d.geometry != geometry {
		t.Fatal("UI commit did not promote exactly once or unnecessarily replaced world geometry")
	}
	committed := bytes.Clone(d.document)
	loaded, err := d.app.readProject()
	if err != nil || loaded.Game == nil || loaded.Game.Version != 13 || !reflect.DeepEqual(loaded.Game.UI, ui) || loaded.Revision != d.projectRevision {
		t.Fatal("project13 auto-save could not be reopened", err)
	}
	op.BaseProjectRevision = d.projectRevision
	unchanged := desktopUISnapshot(t, d)
	if err := d.handle(op); err != nil {
		t.Fatal(err)
	}
	unchanged()
	if err := d.handle(desktopInput{Type: "undo"}); err != nil {
		t.Fatal(err)
	}
	if d.project.Version != 12 || d.project.UI != nil || !bytes.Equal(d.document, original) || len(d.redo) != 1 {
		t.Fatal("undo failed to restore the pre-UI project")
	}
	if err := d.handle(desktopInput{Type: "redo"}); err != nil {
		t.Fatal(err)
	}
	if d.project.Version != 13 || !bytes.Equal(d.document, committed) || len(d.redo) != 0 {
		t.Fatal("redo failed to restore UI and its PNG data")
	}
	loaded, err = d.app.readProject()
	if err != nil || loaded.Game == nil || !bytes.Equal(gameUITestJSON(t, loaded.Game.UI), gameUITestJSON(t, ui)) {
		t.Fatal("redo persistence lost UI", err)
	}
}

func TestGameUIDesktopRejectedTransactionsPreserveDocument(t *testing.T) {
	for _, kind := range []string{"stale", "missingRevision", "null", "unknownNested", "invalidReference", "badPNG", "diskFailure", "whilePlaying"} {
		t.Run(kind, func(t *testing.T) {
			d, ui := desktopUIFixture(t, true)
			*ui.Screens[0].Nodes[1].Text = "수정한 타이틀"
			op := desktopInput{Type: "gameUISet", BaseProjectRevision: d.projectRevision, GameUI: gameUITestJSON(t, ui)}
			unchanged := desktopUISnapshot(t, d)
			switch kind {
			case "stale":
				op.BaseProjectRevision = "earlier"
			case "missingRevision":
				op.BaseProjectRevision = ""
			case "null":
				op.GameUI = json.RawMessage(`null`)
			case "unknownNested":
				op.GameUI = append([]byte(`{"unexpected":true,`), op.GameUI[1:]...)
			case "invalidReference":
				ui.Screens[0].Root = "missing"
				op.GameUI = gameUITestJSON(t, ui)
			case "badPNG":
				ui.Images[0].PNG = "aW52YWxpZA=="
				op.GameUI = gameUITestJSON(t, ui)
			case "diskFailure":
				// An ordinary file cannot be the parent of project.json, on any OS.
				blocked := filepath.Join(t.TempDir(), "not-a-directory")
				if err := os.WriteFile(blocked, []byte("preserve"), 0600); err != nil {
					t.Fatal(err)
				}
				d.app.dir = blocked
			case "whilePlaying":
				d.wantPlay = true
			}
			if err := d.handle(op); err == nil {
				t.Fatal("invalid UI transaction accepted")
			}
			unchanged()
		})
	}
}

func TestGameUIDesktopSceneAndLevelEditsPreserveSharedUI(t *testing.T) {
	d, _ := desktopUIFixture(t, true)
	uiBefore := gameUITestJSON(t, d.project.UI)
	updated := mustProjectView(t, d.project, d.project.ActiveLevelID)
	updated.Name = "장면 변경 후에도 공용 UI 유지"
	// The existing natural-language plan result and property editor share this path.
	if err := d.change(gameUITestJSON(t, updated), "장면 변경", "plan"); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(uiBefore, gameUITestJSON(t, d.project.UI)) || d.project.Version != 13 {
		t.Fatal("scene replacement discarded the project UI library")
	}
	unchanged := desktopUISnapshot(t, d)
	updated = mustProjectView(t, d.project, d.project.ActiveLevelID)
	for i, variable := range updated.Logic.Variables {
		if variable.Scope == "level" && variable.ID == "status" {
			updated.Logic.Variables = append(updated.Logic.Variables[:i], updated.Logic.Variables[i+1:]...)
			break
		}
	}
	if err := d.change(gameUITestJSON(t, updated), "잘못된 변수 삭제", "plan"); err == nil {
		t.Fatal("a scene edit removed a variable referenced by UI")
	}
	unchanged()
	if err := d.handle(desktopInput{Type: "levelDelete", LevelID: "b"}); err == nil {
		t.Fatal("deleted a level still named by a UI screen")
	}
	unchanged()
	if err := d.handle(desktopInput{Type: "levelSelect", LevelID: "b"}); err != nil {
		t.Fatal(err)
	}
	if d.project.ActiveLevelID != "b" || !bytes.Equal(uiBefore, gameUITestJSON(t, d.project.UI)) {
		t.Fatal("level navigation changed shared UI")
	}
	file := filepath.Join(t.TempDir(), "saved.vibereal.json")
	if err := d.handle(desktopInput{Type: "save", Path: file}); err != nil {
		t.Fatal(err)
	}
	other, _ := desktopUIFixture(t, false)
	if err := other.handle(desktopInput{Type: "open", Path: file}); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(other.document, d.document) {
		t.Fatal("saved project did not reopen identically")
	}
}

func TestGameUIDesktopNativeRuntimeAndHTMLFormat13Admission(t *testing.T) {
	for _, withUI := range []bool{false, true} {
		t.Run(map[bool]string{false: "project13WithoutUI", true: "project13WithUI"}[withUI], func(t *testing.T) {
			d, _ := desktopUIFixture(t, true)
			d.app.files = os.DirFS("../../web")
			if !withUI {
				d.project.UI = nil
			}
			d.logicalSession, d.wantPlay = "preserved-session", true
			d.visits = map[string]json.RawMessage{"a": json.RawMessage(`{}`)}
			if err := d.startPlay(d.project.StartLevelID); err == nil || !strings.Contains(err.Error(), "게임 UI") {
				t.Fatal("unsupported UI project started", err)
			}
			if d.logicalSession != "preserved-session" || !d.wantPlay || len(d.visits) != 1 {
				t.Fatal("rejected play reset the current runtime state")
			}
			d.wantPlay = false
			for _, target := range []string{"macos-universal", "windows-amd64", "windows-arm64"} {
				file := filepath.Join(t.TempDir(), "existing-game")
				if err := os.WriteFile(file, []byte("old game"), 0600); err != nil {
					t.Fatal(err)
				}
				opened := false
				err := exportNativeGameWithTemplate(context.Background(), d.project, target, file, func(string) (io.ReadCloser, error) {
					opened = true
					return nil, errors.New("template must not be opened")
				})
				if err == nil || !strings.Contains(err.Error(), "게임 UI") || opened {
					t.Fatal("export guard ran after template access", err)
				}
				if err = d.handle(desktopInput{Type: "exportNative", Target: target, Path: file}); err == nil || d.exporting {
					t.Fatal("desktop scheduled an unsupported native export", err)
				}
				after, err := os.ReadFile(file)
				if err != nil || string(after) != "old game" {
					t.Fatal("unsupported export replaced existing output", err)
				}
			}
			for _, export := range []func(GameProject) (string, error){d.app.exportGame, d.app.gameProjectHTML} {
				page, err := export(d.project)
				if err != nil || !strings.Contains(page, "const scene=") {
					t.Fatal("format13 HTML export failed", err)
				}
				if withUI && !strings.Contains(page, `"screens"`) {
					t.Fatal("format13 HTML export discarded the authored Game UI")
				}
			}
			if !withUI {
				pagePath := filepath.Join(t.TempDir(), "game.html")
				if err := d.handle(desktopInput{Type: "export", Path: pagePath}); err != nil {
					t.Fatal("desktop rejected supported format13 HTML export", err)
				}
				page, err := os.ReadFile(pagePath)
				want, wantErr := d.app.exportGame(d.project)
				if err != nil || wantErr != nil || !bytes.Equal(page, []byte(want)) || !bytes.Contains(page, []byte(`"version":13`)) {
					t.Fatal("desktop did not write format13 core HTML", err)
				}
			} else {
				file := filepath.Join(t.TempDir(), "game.html")
				if err := d.handle(desktopInput{Type: "export", Path: file}); err != nil {
					t.Fatal("desktop rejected standalone HTML Game UI export", err)
				}
				page, err := os.ReadFile(file)
				want, wantErr := d.app.exportGame(d.project)
				if err != nil || wantErr != nil || !bytes.Equal(page, []byte(want)) || !bytes.Contains(page, []byte(`"screens"`)) {
					t.Fatal("desktop did not write the standalone HTML Game UI", err)
				}
			}
		})
	}
	legacy, _ := desktopUIFixture(t, false)
	if err := legacy.project.checkGameUIRuntime(); err != nil {
		t.Fatal("UI gate blocked an existing project12", err)
	}
}

func TestGameUIDesktopPlayerRejectsEditing(t *testing.T) {
	d, ui := desktopUIFixture(t, true)
	d.app.game = &d.project
	unchanged := desktopUISnapshot(t, d)
	if err := d.handle(desktopInput{Type: "gameUISet", BaseProjectRevision: d.projectRevision, GameUI: gameUITestJSON(t, ui)}); err == nil {
		t.Fatal("game player accepted an authoring command")
	}
	unchanged()
}

func TestGameUIDesktopStateAdvertisesAuthoringOnly(t *testing.T) {
	d, _ := desktopUIFixture(t, true)
	var buffer bytes.Buffer
	wire := newDesktopWriter(&buffer)
	d.wire = wire
	d.state("준비")
	if err := wire.finish(time.Second); err != nil {
		t.Fatal(err)
	}
	var state struct {
		Type    string         `json:"type"`
		GameUI  *GameUI        `json:"gameUI"`
		Support map[string]any `json:"gameUISupport"`
		Message string         `json:"message"`
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(bytes.TrimSpace(buffer.Bytes()), &raw); err != nil {
		t.Fatal("state was not one complete JSON packet", err)
	}
	if err := json.Unmarshal(bytes.TrimSpace(buffer.Bytes()), &state); err != nil || state.Type != "state" || state.GameUI == nil || state.Message != "준비" {
		t.Fatal("authoring readiness was mixed with runtime availability", err, state.Message)
	}
	for _, key := range []string{"playSupported", "nativeExportSupported"} {
		if string(raw[key]) != "false" {
			t.Fatal("unsupported capability advertised", key, string(raw[key]))
		}
	}
	if string(raw["htmlExportSupported"]) != "true" {
		t.Fatal("format 13 HTML runtime capability was not advertised", string(raw["htmlExportSupported"]))
	}
	if state.Support["dataEditing"] != true || state.Support["nativeAuthoring"] != false || state.Support["runtime"] != false || state.Support["requestBytes"] != float64(desktopRequestBytes) || state.Support["message"] != gameUIRuntimeUnavailable {
		t.Fatal("UI capability or request limit is misleading", state.Support)
	}
}

func TestGameUIDesktopCommandUsesStrictEnvelopeAndBody(t *testing.T) {
	d, ui := desktopUIFixture(t, false)
	packet := fields{"type": "gameUISet", "ipc": fields{"session": "session", "seq": 1}, "baseProjectRevision": d.projectRevision, "gameUI": ui}
	valid := gameUITestJSON(t, packet)
	for name, raw := range map[string][]byte{
		"unknown":   append([]byte(`{"extra":true,`), valid[1:]...),
		"alias":     bytes.Replace(valid, []byte(`"gameUI":`), []byte(`"GameUI":`), 1),
		"duplicate": bytes.Replace(valid, []byte(`"baseProjectRevision":`), []byte(`"baseProjectRevision":"old","baseProjectRevision":`), 1),
		"missing":   gameUITestJSON(t, fields{"type": "gameUISet", "ipc": fields{"session": "session", "seq": 1}, "baseProjectRevision": "initial"}),
		"null":      gameUITestJSON(t, fields{"type": "gameUISet", "ipc": fields{"session": "session", "seq": 1}, "baseProjectRevision": "initial", "gameUI": nil}),
	} {
		t.Run(name, func(t *testing.T) {
			if err := validateGameUICommandPacket(raw, "gameUISet"); err == nil {
				t.Fatal("ambiguous UI command accepted")
			}
		})
	}
	kind, _, _, err := desktopEnvelope(valid, "session", 0)
	if err != nil || kind != "gameUISet" {
		t.Fatal("valid UI envelope rejected", err)
	}
	if err := validateGameUICommandPacket(valid, kind); err != nil {
		t.Fatal(err)
	}
	var op desktopInput
	if err := json.Unmarshal(valid, &op); err != nil {
		t.Fatal(err)
	}
	if err := d.handle(op); err != nil || d.project.Version != 13 || d.project.UI == nil {
		t.Fatal("validated command did not commit", err)
	}
}
