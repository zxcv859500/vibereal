package studioapp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"vibereal.studio/editor/internal/gameidentity"
	"vibereal.studio/editor/internal/gamerelease"
)

func saveIdentityFixture(t *testing.T) *gameidentity.Settings {
	t.Helper()
	id, err := gameidentity.Parse("11111111-2222-4333-8444-555555555555")
	if err != nil {
		t.Fatal(err)
	}
	return &gameidentity.Settings{Version: 1, GameID: id, DataVersion: 7, SaveEnabled: true}
}

func TestGameSaveProjectLegacyAndEnvelopeRoundTrips(t *testing.T) {
	for version := 1; version <= 13; version++ {
		t.Run(fmt.Sprint(version), func(t *testing.T) {
			for _, withRelease := range []bool{false, true} {
				p := releaseProjectFixture(t, version)
				if withRelease {
					p.Release = releaseSettingsFixture()
				}
				legacy, err := p.portable()
				if err != nil {
					t.Fatal(err)
				}
				opened, err := parseProject(legacy)
				if err != nil || opened.Identity != nil {
					t.Fatal("reading legacy file generated identity", err)
				}
				again, err := opened.portable()
				if err != nil || !bytes.Equal(legacy, again) {
					t.Fatal("legacy file changed while reading/writing", err)
				}
				p.Identity = saveIdentityFixture(t)
				for _, enabled := range []bool{true, false} {
					p.Identity.SaveEnabled = enabled
					raw, err := p.portable()
					if err != nil {
						t.Fatal(err)
					}
					if p.Version != version {
						t.Fatal("writer changed source core version")
					}
					fields, err := objectFields(raw)
					if err != nil || string(fields["version"]) != "15" || (fields["release"] != nil) != withRelease {
						t.Fatal("incorrect file15 envelope", err)
					}
					core, err := objectFields(fields["project"])
					if err != nil || core["identity"] != nil || core["release"] != nil {
						t.Fatal("identity/release leaked into core", err)
					}
					loaded, err := parseProject(raw)
					if err != nil || loaded.Version != max(version, 3) || !reflect.DeepEqual(loaded.Identity, p.Identity) || !reflect.DeepEqual(loaded.Release, p.Release) {
						t.Fatal("file15 roundtrip lost authored metadata", err)
					}
					stable, err := loaded.portable()
					if err != nil || !bytes.Equal(raw, stable) {
						t.Fatal("file15 was not stable", err)
					}
					if version == 13 && loaded.checkGameUIRuntime() == nil {
						t.Fatal("file15 bypassed existing UI13 guard")
					}
				}
			}
		})
	}
}

func TestGameSaveProjectVersionTwoMigrationPlanRoundTrips(t *testing.T) {
	p := releaseProjectFixture(t, 12)
	identity := saveIdentityFixture(t)
	identity.Version = gameidentity.MigrationSettingsVersion
	identity.DataVersion = 2
	identity.Migrations = &gameidentity.MigrationPlan{Steps: []gameidentity.MigrationStep{{
		FromVersion: 1, ToVersion: 2,
		VariableRenames:    []gameidentity.VariableRename{{From: "game:old_score", To: "game:score"}},
		VariableDefaults:   []gameidentity.VariableDefault{{Key: "game:inventory", Value: json.RawMessage(`[]`)}},
		EnumMappings:       []gameidentity.EnumMapping{{Key: "level:quest", Values: []gameidentity.EnumValueMap{{From: "started", To: "active"}}}},
		LevelFallbacks:     []gameidentity.LevelFallback{{From: "old_level", To: "main"}},
		ContinuationPolicy: "cancel-pending-actions",
	}}}
	p.Identity = identity

	raw, err := p.portable()
	if err != nil {
		t.Fatal("valid migration settings did not serialize into file15:", err)
	}
	loaded, err := parseProject(raw)
	if err != nil || !reflect.DeepEqual(loaded.Identity, identity) {
		t.Fatal("file15 lost the versioned migration plan", err, loaded.Identity)
	}
	stable, err := loaded.portable()
	if err != nil || !bytes.Equal(stable, raw) {
		t.Fatal("versioned migration plan did not round trip byte-stably", err)
	}
}

func TestGameSaveProjectStrictEnvelopeAndAtomicRead(t *testing.T) {
	p := releaseProjectFixture(t, 12)
	p.Identity = saveIdentityFixture(t)
	p.Release = releaseSettingsFixture()
	valid := gameUITestJSON(t, p)
	var envelope gameSaveFile
	if err := json.Unmarshal(valid, &envelope); err != nil {
		t.Fatal(err)
	}
	core := envelope.Project
	identity := gameUITestJSON(t, p.Identity)
	wrap := func(core, identity []byte) []byte {
		return []byte(fmt.Sprintf(`{"version":15,"project":%s,"identity":%s}`, core, identity))
	}
	release14 := gameUITestJSON(t, gameReleaseFile{14, core, releaseSettingsFixture()})
	cases := map[string][]byte{
		"nested15": wrap(valid, identity), "nested14": wrap(release14, identity),
		"under-version core":       wrap(bytes.Replace(core, []byte(`"version":12`), []byte(`"version":2`), 1), identity),
		"future core":              wrap(bytes.Replace(core, []byte(`"version":12`), []byte(`"version":16`), 1), identity),
		"scene core":               wrap(gameUITestJSON(t, sample()), identity),
		"null core":                wrap([]byte(`null`), identity),
		"null identity":            wrap(core, []byte(`null`)),
		"missing identity":         []byte(fmt.Sprintf(`{"version":15,"project":%s}`, core)),
		"missing project":          []byte(fmt.Sprintf(`{"version":15,"identity":%s}`, identity)),
		"null release":             append([]byte(`{"release":null,`), wrap(core, identity)[1:]...),
		"unknown outer":            append([]byte(`{"unknown":true,`), valid[1:]...),
		"outer case alias":         bytes.Replace(valid, []byte(`"identity"`), []byte(`"Identity"`), 1),
		"duplicate outer":          append([]byte(`{"version":15,`), valid[1:]...),
		"escaped duplicate outer":  append([]byte(`{"\u0076ersion":15,`), valid[1:]...),
		"duplicate identity":       wrap(core, append([]byte(`{"saveEnabled":false,`), identity[1:]...)),
		"missing identity field":   wrap(core, bytes.Replace(identity, []byte(`,"saveEnabled":true`), nil, 1)),
		"identity unknown":         wrap(core, append([]byte(`{"fork":true,`), identity[1:]...)),
		"core identity":            wrap(append([]byte(`{"identity":{},`), core[1:]...), identity),
		"core release":             wrap(append([]byte(`{"release":{},`), core[1:]...), identity),
		"core required libraries":  wrap(bytes.Replace(core, []byte(`"projectFunctions":[],`), nil, 1), identity),
		"core invalid unicode":     bytes.Replace(valid, []byte(`"name":`), []byte("\"na\xffme\":"), 1),
		"core lone surrogate":      bytes.Replace(valid, []byte(`"name":`), []byte(`"name\ud800":`), 1),
		"invalid release":          bytes.Replace(valid, []byte(`"build":7`), []byte(`"build":0`), 1),
		"trailing":                 append(bytes.Clone(valid), []byte(` {}`)...),
		"missing envelope version": bytes.Replace(valid, []byte(`"version":15,`), nil, 1),
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			before := bytes.Clone(raw)
			receiver := p.editable()
			if _, err := parseProject(raw); err == nil {
				t.Fatal("malformed file accepted")
			}
			if err := json.Unmarshal(raw, &receiver); err == nil || !reflect.DeepEqual(receiver, p) || !bytes.Equal(before, raw) {
				t.Fatal("malformed file changed receiver/input", err)
			}
		})
	}
	// A nested file15 must not enter the older release-only parser either.
	if _, err := parseProject(gameUITestJSON(t, gameReleaseFile{14, valid, releaseSettingsFixture()})); err == nil {
		t.Fatal("file14 accepted nested file15")
	}
}

func TestGameSaveProjectReadWriteBudgetAndDefaults(t *testing.T) {
	p := releaseProjectFixture(t, 3)
	p.Identity = saveIdentityFixture(t)
	p.Release = &gamerelease.Settings{Version: 1, VersionString: "1.0.0", Build: 1}
	raw, err := p.portable()
	if err != nil || bytes.Contains(raw, []byte(`"release"`)) {
		t.Fatal("default release was not omitted from file15", err)
	}
	loaded, err := parseProject(raw)
	if err != nil || loaded.Release != nil || loaded.Identity == nil {
		t.Fatal("default normalization lost identity", err)
	}
	padded := append(bytes.Clone(raw), bytes.Repeat([]byte{' '}, maxGameFileBytes-len(raw))...)
	if _, err := parseProject(padded); err != nil {
		t.Fatal("exact file limit rejected", err)
	}
	if _, err := parseProject(append(padded, ' ')); err == nil {
		t.Fatal("full input file limit ignored outer whitespace")
	}
	scene := sample()
	for i := 0; i < 254; i++ {
		scene.Objects = append(scene.Objects, Object{ID: fmt.Sprintf("block_%d", i), Type: "platform", Name: strings.Repeat("\x01", 80), Scale: 1})
	}
	for i := 0; i < 256; i++ {
		p.Levels = append(p.Levels, Level{ID: fmt.Sprintf("level_%d", i), Scene: scene})
	}
	if err := p.validate(); err != nil {
		t.Fatal("invalid large fixture", err)
	}
	core, err := p.marshalProjectCore()
	if err != nil || len(core) <= maxGameFileBytes {
		t.Fatal("fixture does not exceed the file budget", len(core), err)
	}
	if _, err := p.portable(); err == nil || !strings.Contains(err.Error(), "32 MiB") {
		t.Fatal("oversized file15 serialized", err)
	}
}

func TestGameSaveProjectCloneAndAIKeepIdentity(t *testing.T) {
	p := gameUITestProject(t)
	p.Identity = saveIdentityFixture(t)
	p.Release = releaseSettingsFixture()
	before := gameUITestJSON(t, p)
	for _, copy := range []GameProject{p.editable(), clonePrefabProject(p)} {
		if copy.Identity == p.Identity || copy.Identity.GameID != p.Identity.GameID {
			t.Fatal("clone lost or aliased identity")
		}
		copy.Identity.SaveEnabled = false
		copy.Identity.DataVersion = 22
	}
	updated := mustProjectView(t, p, p.ActiveLevelID)
	updated.Name = "AI가 수정한 레벨"
	functions := cloneFunctions(p.ProjectFunctions)
	next, err := p.projectForPlan(Plan{Scene: updated, ProjectFunctions: &functions})
	if err != nil || next.Identity == p.Identity || !reflect.DeepEqual(next.Identity, p.Identity) {
		t.Fatal("AI scene candidate lost or aliased identity", err)
	}
	if !bytes.Equal(before, gameUITestJSON(t, p)) || next.checkGameUIRuntime() == nil {
		t.Fatal("AI candidate changed original or bypassed UI13")
	}
	request := gameUITestJSON(t, PlanRequest{Project: &p, Scene: updated})
	if bytes.Contains(request, []byte(`11111111-2222-4333-8444-555555555555`)) || bytes.Contains(request, []byte(`"saveEnabled"`)) {
		t.Fatal("authoring metadata leaked into provider request")
	}
	for _, bad := range []*gameidentity.Settings{{}, {Version: 1, GameID: p.Identity.GameID}} {
		candidate := p.editable()
		candidate.Identity = bad
		if candidate.validate() == nil {
			t.Fatal("invalid identity passed project validation")
		}
		if _, err := candidate.portable(); err == nil {
			t.Fatal("invalid identity passed project serialization")
		}
	}
}

func TestGameSaveProjectCommitReopenRenameUndoAndFailure(t *testing.T) {
	d := releaseDesktopFixture(t, 1)
	legacy := bytes.Clone(d.document)
	next := d.project.editable()
	next.Identity = saveIdentityFixture(t)
	if err := d.commit(next, "identity fixture commit", "projectRename"); err != nil {
		t.Fatal(err)
	}
	first := bytes.Clone(d.document)
	if d.project.Version != 3 || d.project.Identity == nil || len(d.undo) != 1 {
		t.Fatal("identity commit did not promote/persist atomically")
	}
	loaded, err := d.app.readProject()
	if err != nil || loaded.Game == nil || !reflect.DeepEqual(loaded.Game.Identity, next.Identity) {
		t.Fatal("autosave/reopen lost identity", err)
	}
	path := filepath.Join(t.TempDir(), "한글 새 경로.vibereal.json")
	if err := d.handle(desktopInput{Type: "save", Path: path}); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(saved, first) {
		t.Fatal("Save As changed identity/document", err)
	}
	if err := d.handle(desktopInput{Type: "undo"}); err != nil || !bytes.Equal(d.document, legacy) || d.project.Identity != nil || d.project.Version != 1 {
		t.Fatal("undo did not restore pre-activation document", err)
	}
	if err := d.handle(desktopInput{Type: "redo"}); err != nil || !bytes.Equal(d.document, first) {
		t.Fatal("redo regenerated/lost identity", err)
	}
	next = d.project.editable()
	next.Name = "이름만 변경"
	next.Identity.SaveEnabled = false
	next.Release = releaseSettingsFixture()
	if err := d.commit(next, "disabled with release", "projectRename"); err != nil {
		t.Fatal(err)
	}
	if d.project.Identity.GameID != saveIdentityFixture(t).GameID || d.project.Identity.SaveEnabled {
		t.Fatal("rename/disable changed identity")
	}
	loaded, err = d.app.readProject()
	if err != nil || loaded.Game == nil || loaded.Game.Identity.SaveEnabled || loaded.Game.Identity.GameID != next.Identity.GameID {
		t.Fatal("disabled identity did not reopen", err)
	}
	// An unwritable target must preserve the prior published document/history
	// and the valid persisted source. The existing directory blocker is retained.
	unchanged := desktopUISnapshot(t, d)
	oldPath := filepath.Join(d.app.dir, "project.json")
	backupPath := filepath.Join(d.app.dir, "project-before.json")
	if err := os.Rename(oldPath, backupPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(oldPath, 0700); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(backupPath)
	if err != nil {
		t.Fatal(err)
	}
	next = d.project.editable()
	next.Identity.DataVersion++
	if err := d.commit(next, "must fail", "projectRename"); err == nil {
		t.Fatal("directory blocker did not reject write")
	}
	after, err := os.ReadFile(backupPath)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("failed save changed prior persisted document", err)
	}
	if err := os.Remove(oldPath); err != nil {
		t.Fatal("failed save changed directory blocker", err)
	}
	if err := os.Rename(backupPath, oldPath); err != nil {
		t.Fatal(err)
	}
	unchanged()
}
