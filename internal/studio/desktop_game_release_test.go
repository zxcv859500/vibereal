package studioapp

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"vibereal.studio/editor/internal/gamerelease"
)

func releaseDesktopFixture(t *testing.T, version int) *desktop {
	t.Helper()
	p := releaseProjectFixture(t, version)
	d := projectFunctionDesktop(t, p)
	d.geometry = &meshResult{Parts: json.RawMessage(`[]`)}
	if version < 3 {
		scene := mustProjectView(t, p, p.ActiveLevelID)
		if err := writeJSONFile(filepath.Join(d.app.dir, "project.json"), projectFile{Scene: &scene, Revision: d.projectRevision}); err != nil {
			t.Fatal(err)
		}
	}
	return d
}

func releaseSetOp(d *desktop) desktopInput {
	build, windowPreset, windowMode, graphicsQuality := 7, 2, 1, 1
	interactionKey := gamerelease.DefaultInteractionKey
	return desktopInput{Type: "projectReleaseSet", BaseProjectRevision: d.projectRevision, ReleaseRequestID: "release_test",
		ReleaseTitle: "출시 제목", ReleaseVersionString: "2.3.4", ReleaseBuild: &build, ReleaseWindowPreset: &windowPreset, ReleaseWindowMode: &windowMode, ReleaseGraphicsQuality: &graphicsQuality, ReleaseInteractionKey: &interactionKey, ReleaseSaveLocation: string(gamerelease.DefaultSaveLocation), ReleaseIconAction: "keep"}
}

func releaseCommandPacket(t *testing.T, d *desktop, op desktopInput) (fields, error) {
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
	if d.releaseReceipt != nil {
		t.Fatal("receipt survived publication")
	}
	var packet fields
	if output.Len() != 0 {
		if err := json.Unmarshal(bytes.TrimSpace(output.Bytes()), &packet); err != nil {
			t.Fatal("unexpected command output", output.String(), err)
		}
	}
	return packet, err
}

func assertReleaseReceipt(t *testing.T, packet fields, d *desktop, op desktopInput) {
	t.Helper()
	receipt, ok := packet["gameReleaseReceipt"].(map[string]any)
	if packet["type"] != "state" || !ok || receipt["requestId"] != op.ReleaseRequestID || receipt["type"] != op.Type || receipt["projectRevision"] != d.projectRevision {
		t.Fatal("missing correlated persisted receipt", packet)
	}
}

func TestGameReleaseDesktopDefaultNoopPromotionUndoResetAndSave(t *testing.T) {
	d := releaseDesktopFixture(t, 1)
	before := bytes.Clone(d.document)
	op := releaseSetOp(d)
	op.ReleaseTitle, op.ReleaseVersionString, *op.ReleaseBuild = "", "1.0.0", 1
	*op.ReleaseWindowPreset = 0
	*op.ReleaseWindowMode = 0
	*op.ReleaseGraphicsQuality = 0
	*op.ReleaseInteractionKey = gamerelease.DefaultInteractionKey
	unchanged := desktopUISnapshot(t, d)
	packet, err := releaseCommandPacket(t, d, op)
	if err != nil {
		t.Fatal(err)
	}
	assertReleaseReceipt(t, packet, d, op)
	unchanged()
	if d.project.Release != nil || d.project.Version != 1 {
		t.Fatal("opening/saving defaults upgraded an old scene")
	}
	op = releaseSetOp(d)
	packet, err = releaseCommandPacket(t, d, op)
	if err != nil {
		t.Fatal(err)
	}
	assertReleaseReceipt(t, packet, d, op)
	if d.project.Version != 3 || len(d.undo) != 1 || d.project.Name != "테스트 섬" {
		t.Fatal("release edit changed project identity or history")
	}
	if d.project.Release == nil || d.project.Release.WindowPreset != 2 || d.project.Release.WindowMode != 1 || packet["gameRelease"].(map[string]any)["windowPreset"] != float64(2) || packet["gameRelease"].(map[string]any)["windowMode"] != float64(1) {
		t.Fatal("creator window defaults were not saved and returned to the editor", packet)
	}
	if d.project.Release.GraphicsQuality != 1 || packet["gameRelease"].(map[string]any)["graphicsQuality"] != float64(1) {
		t.Fatal("creator graphics quality was not saved and returned to the editor", packet)
	}
	configured := bytes.Clone(d.document)
	loaded, err := d.app.readProject()
	if err != nil || loaded.Game == nil || !reflect.DeepEqual(loaded.Game.Release, d.project.Release) || loaded.Game.Version != 3 {
		t.Fatal("release autosave did not reopen", err)
	}
	path := filepath.Join(t.TempDir(), "한글 출시 게임.vibereal.json")
	if err := d.handle(desktopInput{Type: "save", Path: path}); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(saved, configured) {
		t.Fatal("save lost envelope", err)
	}
	if err := d.handle(desktopInput{Type: "undo"}); err != nil || !bytes.Equal(d.document, before) || d.project.Release != nil || d.project.Version != 1 {
		t.Fatal("undo lost original scene format", err)
	}
	if err := d.handle(desktopInput{Type: "redo"}); err != nil || !bytes.Equal(d.document, configured) {
		t.Fatal("redo lost release settings", err)
	}
	op = releaseSetOp(d)
	op.Type = "projectReleaseReset"
	packet, err = releaseCommandPacket(t, d, op)
	if err != nil || d.project.Release != nil || d.project.Version != 3 {
		t.Fatal("reset downgraded core or failed", err)
	}
	assertReleaseReceipt(t, packet, d, op)
	if bytes.Contains(d.document, []byte(`"release"`)) {
		t.Fatal("reset retained file envelope")
	}
	op.BaseProjectRevision = d.projectRevision
	unchanged = desktopUISnapshot(t, d)
	packet, err = releaseCommandPacket(t, d, op)
	if err != nil {
		t.Fatal(err)
	}
	assertReleaseReceipt(t, packet, d, op)
	unchanged()
}

func TestGameReleaseDesktopKeepsLegacyMetadataWhenSavingDefaultInteractionKey(t *testing.T) {
	for metadataVersion := 1; metadataVersion < gamerelease.InteractionKeyMetadataVersion; metadataVersion++ {
		t.Run(fmt.Sprintf("metadata-v%d", metadataVersion), func(t *testing.T) {
			p := releaseProjectFixture(t, 12)
			quality := 0
			if metadataVersion >= gamerelease.GraphicsQualityMetadataVersion {
				quality = 1
			}
			p.Release = &gamerelease.Settings{Version: metadataVersion, Title: "legacy", VersionString: "2.3.4", Build: 7, WindowPreset: 2, GraphicsQuality: quality}
			d := projectFunctionDesktop(t, p)
			d.geometry = &meshResult{Parts: json.RawMessage(`[]`)}
			before := bytes.Clone(d.document)
			op := releaseSetOp(d)
			op.ReleaseTitle, op.ReleaseVersionString, *op.ReleaseBuild = "legacy", "2.3.4", 7
			*op.ReleaseWindowPreset, *op.ReleaseWindowMode, *op.ReleaseGraphicsQuality = 2, 0, quality
			*op.ReleaseInteractionKey = gamerelease.DefaultInteractionKey
			packet, err := releaseCommandPacket(t, d, op)
			if err != nil || !bytes.Equal(d.document, before) || len(d.undo) != 0 || d.project.Release.Version != metadataVersion || d.project.Release.InteractionKey != "" {
				t.Fatal("saving the legacy default key changed or rejected stored metadata", err)
			}
			if packet["gameRelease"].(map[string]any)["interactionKey"] != gamerelease.DefaultInteractionKey {
				t.Fatal("legacy release did not expose its effective default key", packet)
			}
			loaded, err := d.app.readProject()
			if err != nil || loaded.Game == nil || loaded.Game.Release == nil || loaded.Game.Release.Version != metadataVersion || loaded.Game.Release.InteractionKey != "" {
				t.Fatal("legacy release metadata did not reopen unchanged", err)
			}
		})
	}
}

func TestGameReleaseDesktopKeepsUnchangedV4CustomInteractionKey(t *testing.T) {
	p := releaseProjectFixture(t, 12)
	p.Release = &gamerelease.Settings{
		Version: gamerelease.InteractionKeyMetadataVersion, Title: "legacy", VersionString: "2.3.4", Build: 7,
		WindowPreset: 2, WindowMode: 1, GraphicsQuality: 1, InteractionKey: "KeyQ",
	}
	d := projectFunctionDesktop(t, p)
	d.geometry = &meshResult{Parts: json.RawMessage(`[]`)}
	before := bytes.Clone(d.document)
	op := releaseSetOp(d)
	op.ReleaseTitle, op.ReleaseVersionString, *op.ReleaseBuild = "legacy", "2.3.4", 7
	*op.ReleaseWindowPreset, *op.ReleaseWindowMode, *op.ReleaseGraphicsQuality = 2, 1, 1
	*op.ReleaseInteractionKey = "KeyQ"
	op.ReleaseSaveLocation = string(gamerelease.DefaultSaveLocation)
	packet, err := releaseCommandPacket(t, d, op)
	if err != nil || !bytes.Equal(d.document, before) || len(d.undo) != 0 || d.project.Release == nil ||
		d.project.Release.Version != gamerelease.InteractionKeyMetadataVersion || d.project.Release.InteractionKey != "KeyQ" || d.project.Release.SaveLocation != "" {
		t.Fatal("saving unchanged v4 release metadata promoted it or changed its custom key", err, d.project.Release)
	}
	if packet["gameRelease"].(map[string]any)["saveLocation"] != string(gamerelease.DefaultSaveLocation) {
		t.Fatal("legacy metadata did not expose the effective user-data default", packet)
	}
	loaded, err := d.app.readProject()
	if err != nil || loaded.Game == nil || loaded.Game.Release == nil || loaded.Game.Release.Version != gamerelease.InteractionKeyMetadataVersion || loaded.Game.Release.InteractionKey != "KeyQ" || loaded.Game.Release.SaveLocation != "" {
		t.Fatal("unchanged v4 custom-key metadata did not reopen without promotion", err)
	}
}

func TestGameReleaseDesktopWindowPresetCanBeConfiguredAlone(t *testing.T) {
	d := releaseDesktopFixture(t, 1)
	op := releaseSetOp(d)
	op.ReleaseTitle, op.ReleaseVersionString, *op.ReleaseBuild, *op.ReleaseWindowPreset = "", gamerelease.DefaultVersion, 1, 3
	*op.ReleaseWindowMode = 0
	*op.ReleaseGraphicsQuality = 0
	packet, err := releaseCommandPacket(t, d, op)
	if err != nil {
		t.Fatal(err)
	}
	assertReleaseReceipt(t, packet, d, op)
	if d.project.Release == nil || d.project.Release.WindowPreset != 3 || packet["gameRelease"].(map[string]any)["configured"] != true {
		t.Fatal("a window-only release setting was not retained", packet)
	}
	loaded, err := d.app.readProject()
	if err != nil || loaded.Game.Release == nil || loaded.Game.Release.WindowPreset != 3 {
		t.Fatal("a window-only release setting did not reopen", err)
	}
	*op.ReleaseWindowPreset = 0
	op.ReleaseRequestID = "release_reset_default_window"
	op.BaseProjectRevision = d.projectRevision
	packet, err = releaseCommandPacket(t, d, op)
	if err != nil || d.project.Release != nil || packet["gameRelease"].(map[string]any)["configured"] != false {
		t.Fatal("returning the only nondefault release setting to default did not remove the envelope", err, packet)
	}
}

func TestGameReleaseDesktopWindowModeCanBeConfiguredAlone(t *testing.T) {
	d := releaseDesktopFixture(t, 1)
	op := releaseSetOp(d)
	op.ReleaseTitle, op.ReleaseVersionString, *op.ReleaseBuild, *op.ReleaseWindowPreset, *op.ReleaseWindowMode = "", gamerelease.DefaultVersion, 1, 0, 1
	*op.ReleaseGraphicsQuality = 0
	packet, err := releaseCommandPacket(t, d, op)
	if err != nil {
		t.Fatal(err)
	}
	assertReleaseReceipt(t, packet, d, op)
	if d.project.Release == nil || d.project.Release.Version != gamerelease.MetadataVersion || d.project.Release.WindowMode != 1 || packet["gameRelease"].(map[string]any)["configured"] != true {
		t.Fatal("a fullscreen-only release setting was not retained", packet)
	}
	loaded, err := d.app.readProject()
	if err != nil || loaded.Game.Release == nil || loaded.Game.Release.WindowMode != 1 {
		t.Fatal("a fullscreen-only release setting did not reopen", err)
	}
	*op.ReleaseWindowMode = 0
	op.ReleaseRequestID = "release_reset_window_mode"
	op.BaseProjectRevision = d.projectRevision
	packet, err = releaseCommandPacket(t, d, op)
	if err != nil || d.project.Release != nil || packet["gameRelease"].(map[string]any)["configured"] != false {
		t.Fatal("returning the only nondefault window mode to default did not remove the envelope", err, packet)
	}
}

func TestGameReleaseDesktopGraphicsQualityCanBeConfiguredAlone(t *testing.T) {
	d := releaseDesktopFixture(t, 1)
	op := releaseSetOp(d)
	op.ReleaseTitle, op.ReleaseVersionString, *op.ReleaseBuild, *op.ReleaseWindowPreset, *op.ReleaseWindowMode = "", gamerelease.DefaultVersion, 1, 0, 0
	packet, err := releaseCommandPacket(t, d, op)
	if err != nil {
		t.Fatal(err)
	}
	assertReleaseReceipt(t, packet, d, op)
	if d.project.Release == nil || d.project.Release.Version != gamerelease.MetadataVersion || d.project.Release.GraphicsQuality != 1 || packet["gameRelease"].(map[string]any)["configured"] != true {
		t.Fatal("a graphics-quality-only release setting was not retained", packet)
	}
	loaded, err := d.app.readProject()
	if err != nil || loaded.Game.Release == nil || loaded.Game.Release.GraphicsQuality != 1 {
		t.Fatal("a graphics-quality-only release setting did not reopen", err)
	}
	*op.ReleaseGraphicsQuality = 0
	op.ReleaseRequestID = "release_reset_graphics_quality"
	op.BaseProjectRevision = d.projectRevision
	packet, err = releaseCommandPacket(t, d, op)
	if err != nil || d.project.Release != nil || packet["gameRelease"].(map[string]any)["configured"] != false {
		t.Fatal("returning the only nondefault graphics quality to standard did not remove the envelope", err, packet)
	}
}

func TestGameReleaseDesktopInteractionKeyPersistsAndResets(t *testing.T) {
	d := releaseDesktopFixture(t, 12)
	op := releaseSetOp(d)
	op.ReleaseTitle, op.ReleaseVersionString, *op.ReleaseBuild = "", "1.0.0", 1
	*op.ReleaseWindowPreset, *op.ReleaseWindowMode, *op.ReleaseGraphicsQuality = 0, 0, 0
	*op.ReleaseInteractionKey = "KeyQ"
	packet, err := releaseCommandPacket(t, d, op)
	if err != nil {
		t.Fatal(err)
	}
	if d.project.Release == nil || d.project.Release.Version != gamerelease.MetadataVersion || d.project.Release.InteractionKey != "KeyQ" || packet["gameRelease"].(map[string]any)["interactionKey"] != "KeyQ" {
		t.Fatal("producer interaction key was not saved and returned", packet)
	}
	loaded, err := d.app.readProject()
	if err != nil || loaded.Game == nil || loaded.Game.Release == nil || loaded.Game.Release.InteractionKey != "KeyQ" {
		t.Fatal("producer interaction key did not survive project reopen", err)
	}
	if err := d.handle(desktopInput{Type: "undo"}); err != nil || d.project.Release != nil {
		t.Fatal("undo did not restore the default interaction key", err)
	}
	if err := d.handle(desktopInput{Type: "redo"}); err != nil || d.project.Release == nil || d.project.Release.InteractionKey != "KeyQ" {
		t.Fatal("redo did not restore the configured interaction key", err)
	}
	op = releaseSetOp(d)
	op.ReleaseTitle, op.ReleaseVersionString, *op.ReleaseBuild = "", "1.0.0", 1
	*op.ReleaseWindowPreset, *op.ReleaseWindowMode, *op.ReleaseGraphicsQuality = 0, 0, 0
	*op.ReleaseInteractionKey = gamerelease.DefaultInteractionKey
	packet, err = releaseCommandPacket(t, d, op)
	if err != nil || d.project.Release != nil || packet["gameRelease"].(map[string]any)["configured"] != false {
		t.Fatal("default interaction key did not collapse to the default release profile", err, packet)
	}
}

func TestGameReleaseDesktopSaveLocationPersistsAndResets(t *testing.T) {
	d := releaseDesktopFixture(t, 1)
	op := releaseSetOp(d)
	op.ReleaseSaveLocation = string(gamerelease.SaveLocationPortable)
	if err := d.handle(op); err != nil {
		t.Fatal(err)
	}
	if d.project.Release == nil || d.project.Release.Version != gamerelease.SaveLocationMetadataVersion || d.project.Release.SaveLocation != gamerelease.SaveLocationPortable {
		t.Fatalf("portable save location was not persisted: %+v", d.project.Release)
	}
	encoded, err := d.project.portable()
	if err != nil {
		t.Fatal(err)
	}
	var loaded GameProject
	err = json.Unmarshal(encoded, &loaded)
	if err != nil || loaded.Release == nil || loaded.Release.SaveLocation != gamerelease.SaveLocationPortable {
		t.Fatalf("portable save location did not round trip: %+v %v", loaded.Release, err)
	}
	op = releaseSetOp(d)
	op.ReleaseSaveLocation = string(gamerelease.DefaultSaveLocation)
	if err = d.handle(op); err != nil || d.project.Release == nil || d.project.Release.SaveLocation != gamerelease.DefaultSaveLocation {
		t.Fatalf("user-data default was not restored: %+v %v", d.project.Release, err)
	}
	op = releaseSetOp(d)
	op.ReleaseTitle, op.ReleaseVersionString = "", gamerelease.DefaultVersion
	*op.ReleaseBuild, *op.ReleaseWindowPreset, *op.ReleaseWindowMode, *op.ReleaseGraphicsQuality = 1, 0, 0, 0
	*op.ReleaseInteractionKey = gamerelease.DefaultInteractionKey
	op.ReleaseSaveLocation = string(gamerelease.DefaultSaveLocation)
	if err = d.handle(op); err != nil || d.project.Release != nil {
		t.Fatalf("default save setting did not reset: %+v %v", d.project.Release, err)
	}
}

func TestGameReleaseDesktopIconSnapshotKeepRemoveAndStatePrivacy(t *testing.T) {
	d := releaseDesktopFixture(t, 12)
	icon := gameUITestPNG(t, 256, 256)
	path := filepath.Join(t.TempDir(), "원본 아이콘.png")
	if err := os.WriteFile(path, icon, 0600); err != nil {
		t.Fatal(err)
	}
	op := releaseSetOp(d)
	op.ReleaseTitle, op.ReleaseIconAction, op.ReleaseIconPath = "", "import", path
	packet, err := releaseCommandPacket(t, d, op)
	if err != nil {
		t.Fatal(err)
	}
	assertReleaseReceipt(t, packet, d, op)
	encoded := base64.StdEncoding.EncodeToString(icon)
	state := packet["gameRelease"].(map[string]any)
	metadata := state["icon"].(map[string]any)
	if state["title"] != "" || state["effectiveTitle"] != d.project.Name || metadata["present"] != true || metadata["width"] != float64(256) || metadata["height"] != float64(256) || metadata["bytes"] != float64(len(icon)) || len(metadata["sha256"].(string)) != 64 {
		t.Fatal("incorrect effective state", state)
	}
	raw := gameUITestJSON(t, packet)
	if bytes.Contains(raw, []byte(encoded)) || bytes.Contains(raw, []byte(path)) || bytes.Contains(raw, []byte(`"png"`)) {
		t.Fatal("state leaked image/path")
	}
	original, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(icon, original) || d.project.UI != nil || d.project.Version != 12 {
		t.Fatal("icon import changed source or introduced UI13", err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	loaded, err := d.app.readProject()
	if err != nil || loaded.Game.Release.Icon.PNG != encoded {
		t.Fatal("release requires the original icon path", err)
	}
	op = releaseSetOp(d)
	op.ReleaseTitle = ""
	before := desktopUISnapshot(t, d)
	packet, err = releaseCommandPacket(t, d, op)
	if err != nil {
		t.Fatal(err)
	}
	assertReleaseReceipt(t, packet, d, op)
	before()
	if err := d.handle(desktopInput{Type: "projectRename", Name: "새 프로젝트"}); err != nil || d.project.gameReleaseState()["effectiveTitle"] != "새 프로젝트" {
		t.Fatal("inherited release title did not follow project name", err)
	}
	op = releaseSetOp(d)
	op.ReleaseIconAction = "remove"
	if _, err := releaseCommandPacket(t, d, op); err != nil || d.project.Release.Icon != nil {
		t.Fatal("explicit remove failed", err)
	}
	if err := d.handle(desktopInput{Type: "undo"}); err != nil || d.project.Release.Icon.PNG != encoded {
		t.Fatal("undo lost stored icon", err)
	}
}

func TestGameReleaseDesktopRejectionsPreserveDocumentAndHistory(t *testing.T) {
	for _, name := range []string{"stale", "request id", "missing revision", "missing build", "invalid title", "invalid version", "invalid build", "invalid window preset", "invalid icon action", "extra path", "missing file", "not png", "non-square", "too small", "too large", "directory", "playing", "player", "save failure"} {
		t.Run(name, func(t *testing.T) {
			d := releaseDesktopFixture(t, 12)
			op := releaseSetOp(d)
			originalDir := d.app.dir
			unchanged := desktopUISnapshot(t, d)
			switch name {
			case "stale":
				op.BaseProjectRevision = "old"
			case "request id":
				op.ReleaseRequestID = "bad id"
			case "missing revision":
				op.BaseProjectRevision = ""
			case "missing build":
				op.ReleaseBuild = nil
			case "invalid title":
				op.ReleaseTitle = " title "
			case "invalid version":
				op.ReleaseVersionString = "01.0.0"
			case "invalid build":
				*op.ReleaseBuild = 10000
			case "invalid window preset":
				*op.ReleaseWindowPreset = 4
			case "invalid icon action":
				op.ReleaseIconAction = "replace"
			case "extra path":
				op.ReleaseIconPath = "/unexpected/path"
			case "playing":
				d.wantPlay = true
			case "player":
				d.app.game = &d.project
			case "save failure":
				blocked := filepath.Join(t.TempDir(), "not-a-directory")
				if err := os.WriteFile(blocked, []byte("preserve me"), 0600); err != nil {
					t.Fatal(err)
				}
				d.app.dir = blocked
			default:
				op.ReleaseIconAction = "import"
				op.ReleaseIconPath = filepath.Join(t.TempDir(), "icon.png")
				var data []byte
				switch name {
				case "missing file":
				case "directory":
					if err := os.Mkdir(op.ReleaseIconPath, 0700); err != nil {
						t.Fatal(err)
					}
				case "not png":
					data = []byte("invalid")
				case "non-square":
					data = gameUITestPNG(t, 256, 512)
				case "too small":
					data = gameUITestPNG(t, 128, 128)
				case "too large":
					data = make([]byte, gamerelease.MaxIconBytes+1)
				}
				if data != nil {
					if err := os.WriteFile(op.ReleaseIconPath, data, 0600); err != nil {
						t.Fatal(err)
					}
				}
			}
			if _, err := releaseCommandPacket(t, d, op); err == nil {
				t.Fatal("invalid release edit accepted")
			}
			d.app.dir = originalDir
			unchanged()
		})
	}
}

func TestGameReleaseIconSymlinkRejected(t *testing.T) {
	path := filepath.Join(t.TempDir(), "original.png")
	data := gameUITestPNG(t, 256, 256)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(filepath.Dir(path), "link.png")
	if err := os.Symlink(path, link); err != nil {
		if runtime.GOOS == "windows" && (os.IsPermission(err) || errors.Is(err, syscall.Errno(1314)) || errors.Is(err, syscall.Errno(50)) || errors.Is(err, syscall.Errno(1))) {
			t.Skip("Windows symlink privilege or support unavailable")
		}
		t.Fatal(err)
	}
	if _, err := readGameReleaseIcon(link); err == nil {
		t.Fatal("symlink accepted")
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, data) {
		t.Fatal("icon source changed", err)
	}
}

func TestGameReleaseCommitHonorsWholeDocumentBudget(t *testing.T) {
	d := releaseDesktopFixture(t, 3)
	unchanged := desktopUISnapshot(t, d)
	p := d.project.editable()
	p.Release = releaseSettingsFixture()
	scene := sample()
	for i := 0; i < 254; i++ {
		scene.Objects = append(scene.Objects, Object{ID: fmt.Sprintf("block_%d", i), Type: "platform", Name: strings.Repeat("\x01", 80), Scale: 1})
	}
	for i := 0; i < 256; i++ {
		p.Levels = append(p.Levels, Level{ID: fmt.Sprintf("level_%d", i), Scene: scene})
	}
	raw, err := p.portable()
	if err != nil || len(raw) <= maxGameFileBytes {
		t.Fatal("budget fixture did not exceed 32MiB", len(raw), err)
	}
	if err := d.commit(p, "over budget", "projectReleaseSet"); err == nil || !strings.Contains(err.Error(), "32 MiB") {
		t.Fatal("whole file budget not enforced", err)
	}
	unchanged()
}

func TestGameReleaseUI13GuardSurvivesSetResetAndUndo(t *testing.T) {
	for _, variant := range []string{"absent", "ui1", "ui2"} {
		t.Run(variant, func(t *testing.T) {
			p := gameUITestProject(t)
			if variant == "absent" {
				p.UI = nil
			}
			if variant == "ui2" {
				p.UI.Version = 2
			}
			d := projectFunctionDesktop(t, p)
			d.geometry = &meshResult{Parts: json.RawMessage(`[]`)}
			for _, kind := range []string{"projectReleaseSet", "projectReleaseReset", "undo"} {
				op := releaseSetOp(d)
				op.Type = kind
				if err := d.handle(op); err != nil {
					t.Fatal(err)
				}
				if d.project.Version != 13 || d.project.checkGameUIRuntime() == nil {
					t.Fatal("release edit bypassed UI13", kind)
				}
			}
		})
	}
}
