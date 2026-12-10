package studioapp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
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

	legacyCustom := sample()
	legacyCustom.Version = 5
	legacyCustom.Rules = &Rules{Mode: "custom", Seconds: 60}
	legacyCustom.Objects = append(legacyCustom.Objects, Object{ID: "world", Type: "entity", Name: "월드", Scale: 1, Components: &Components{Render: &RenderComponent{Shape: "box"}}})
	controllerless, err := applyPatchAuthoring(legacyCustom, Patch{RemoveIDs: []string{"player", "exit"}, Summary: "플레이어와 관문 없는 사용자 게임을 만들었습니다."}, []LogicFunction{}, nil)
	if err != nil || controllerless.Scene.Version != 12 || len(controllerless.Scene.Objects) != 1 || controllerless.Scene.Objects[0].ID != "world" {
		t.Fatal("AI did not promote a legacy custom scene before removing its controller and gate:", err)
	}
	_, instructions, _ := editFormat("openai", "사용자 정의 게임을 만들어 줘")
	if !strings.Contains(instructions, "player/controller가 0개 또는 1개") || !strings.Contains(instructions, "기본 collect/race/survive 모드") {
		t.Fatal("AI authoring instructions do not distinguish controllerless custom scenes from built-in modes")
	}
}

func TestDesktopCustomSceneCanDeleteControllerAndFinalGate(t *testing.T) {
	project := authoringProject()
	scene := sample()
	scene.Version = 5
	scene.Rules = &Rules{Mode: "custom", Seconds: 60}
	scene.Objects = append(scene.Objects, Object{ID: "world", Type: "entity", Name: "월드", Scale: 1, Components: &Components{Render: &RenderComponent{Shape: "box"}}})
	project.Levels[0].Scene = scene
	d := projectFunctionDesktop(t, project)
	if err := d.editObject(desktopInput{Type: "delete", Selection: "player"}); err != nil {
		t.Fatal("custom scene rejected player deletion:", err)
	}
	got := d.project.Levels[0].Scene
	controllers, exits := 0, 0
	for _, object := range got.Objects {
		if object.controlled() {
			controllers++
		}
	}
	if got.Version != 12 || controllers != 0 {
		t.Fatal("legacy custom scene was not promoted when its controller was removed")
	}
	if err := d.editObject(desktopInput{Type: "delete", Selection: "exit"}); err != nil {
		t.Fatal("custom scene rejected deletion of its final gate:", err)
	}
	got = d.project.Levels[0].Scene
	controllers, exits = 0, 0
	for _, object := range got.Objects {
		if object.controlled() {
			controllers++
		}
		if object.hasRole("exit") {
			exits++
		}
	}
	if got.Version != 12 || len(got.Objects) != 1 || controllers != 0 || exits != 0 {
		t.Fatal("custom scene did not retain a valid controllerless, gateless world")
	}
	if err := got.validate(); err != nil {
		t.Fatal("controllerless custom scene is not valid for play:", err)
	}
}
