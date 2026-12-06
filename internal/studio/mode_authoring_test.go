package studioapp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestDesktopModeEditPersistsVersionedPresetAndCustomMode(t *testing.T) {
	project := authoringProject()
	d := projectFunctionDesktop(t, project)
	seconds := 30
	scene := d.project.Levels[0].Scene
	if err := d.editObject(desktopInput{Type: "project", Name: scene.Name, Theme: scene.Theme, Mode: "race", Seconds: &seconds}); err != nil {
		t.Fatal("native project mode edit failed:", err)
	}
	if d.project.Version != 13 || d.project.Levels[0].Scene.Version != 13 || d.project.Levels[0].Scene.Rules.PresetVersion == nil || *d.project.Levels[0].Scene.Rules.PresetVersion != 1 {
		t.Fatal("native mode selection did not promote and pin preset v1")
	}
	if len(d.undo) != 1 || d.projectRevision == "initial" {
		t.Fatal("native mode selection did not commit as one project revision")
	}
	roundTrip, err := parseProject(d.document)
	if err != nil || roundTrip.Version != 13 || roundTrip.Levels[0].Scene.Rules.PresetVersion == nil || *roundTrip.Levels[0].Scene.Rules.PresetVersion != 1 {
		t.Fatal("native mode selection did not survive project round-trip:", err)
	}

	scene = d.project.Levels[0].Scene
	seconds = 60
	if err := d.editObject(desktopInput{Type: "project", Name: scene.Name, Theme: scene.Theme, Mode: "custom", Seconds: &seconds}); err != nil {
		t.Fatal("native custom mode edit failed:", err)
	}
	updated := d.project.Levels[0].Scene
	if d.project.Version != 13 || updated.Version != 13 || updated.Rules.Mode != "custom" || updated.Rules.PresetVersion != nil {
		t.Fatal("custom mode retained a built-in preset or downgraded scene format")
	}
	var stored projectFile
	raw, err := os.ReadFile(filepath.Join(d.app.dir, "project.json"))
	if err != nil || json.Unmarshal(raw, &stored) != nil || stored.Game == nil || stored.Game.Levels[0].Scene.Rules.PresetVersion != nil {
		t.Fatal("custom mode edit was not persisted without a built-in preset:", err)
	}
}

func TestAIModePatchPinsNewPresetAndPreservesLegacyTimerWireShape(t *testing.T) {
	scene := sample()
	scene.Version = 12
	scene.Rules = &Rules{Mode: "race", Seconds: 30}
	seconds := 45
	timerPlan, err := applyPatchAuthoring(scene, Patch{Seconds: &seconds, Summary: "제한 시간을 변경했습니다."}, []LogicFunction{}, nil)
	if err != nil {
		t.Fatal("legacy timer update failed:", err)
	}
	if timerPlan.Scene.Version != 12 || timerPlan.Scene.Rules.PresetVersion != nil {
		t.Fatal("timer-only edit rewrote a legacy mode preset")
	}
	legacy, err := json.Marshal(timerPlan.Scene.Rules)
	if err != nil || string(legacy) != `{"mode":"race","seconds":45}` {
		t.Fatal("timer-only edit changed the legacy rules wire shape:", string(legacy), err)
	}

	mode := "survive"
	modePlan, err := applyPatchAuthoring(timerPlan.Scene, Patch{Mode: &mode, Summary: "생존 모드를 선택했습니다."}, []LogicFunction{}, nil)
	if err != nil {
		t.Fatal("AI built-in mode edit failed:", err)
	}
	if modePlan.Scene.Version != 13 || modePlan.Scene.Rules.PresetVersion == nil || *modePlan.Scene.Rules.PresetVersion != 1 {
		t.Fatal("AI mode selection did not write preset v1 and scene format 13")
	}
	mode = "custom"
	customPlan, err := applyPatchAuthoring(modePlan.Scene, Patch{Mode: &mode, Summary: "사용자 모드를 선택했습니다."}, []LogicFunction{}, nil)
	if err != nil || customPlan.Scene.Rules.PresetVersion != nil || customPlan.Scene.Rules.Mode != "custom" {
		t.Fatal("AI custom mode retained a built-in preset:", err)
	}
}
