package studioapp

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestBuiltinModePresetCatalogPinsLegacySemantics(t *testing.T) {
	want := []BuiltinModePreset{
		{Mode: "collect", Version: 1, Objective: "collectThenExit", GatePolicy: "afterGoal", HazardMotion: "static", HazardContact: "respawn", TimeoutOutcome: "none"},
		{Mode: "race", Version: 1, Objective: "reachExit", Countdown: true, GatePolicy: "always", HazardMotion: "static", HazardContact: "respawn", TimeoutOutcome: "lost"},
		{Mode: "survive", Version: 1, Objective: "surviveTimer", Countdown: true, GatePolicy: "editOnly", HazardMotion: "pursue", HazardContact: "lost", TimeoutOutcome: "won", HazardSpeedScale: .46, HazardMinSpeed: .45, HazardMaxSpeed: 2},
	}
	got := builtinModePresetCatalog()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("mode preset contract changed: got=%+v want=%+v", got, want)
	}
	for _, mode := range []string{"collect", "race", "survive"} {
		legacy, ok := modePresetFor(mode, 0)
		versioned, versionedOK := modePresetFor(mode, 1)
		if !ok || !versionedOK || legacy != versioned {
			t.Fatalf("legacy %q rules must resolve exactly to preset v1: %+v %+v", mode, legacy, versioned)
		}
		if _, ok := modePresetFor(mode, 2); ok {
			t.Fatalf("unsupported %q preset v2 was accepted", mode)
		}
	}
}

func TestModePresetVersionPromotesAndRoundTripsSceneFormat13(t *testing.T) {
	version := 1
	scene := Scene{Version: 12, Name: "버전 모드", Theme: "grove", Goal: 0, Speed: 4,
		Rules:   &Rules{Mode: "race", Seconds: 45, PresetVersion: &version},
		Objects: []Object{{ID: "hero", Type: "player", Name: "플레이어", Scale: 1}, {ID: "exit", Type: "gate", Name: "출구", Scale: 1}},
	}
	if err := scene.validate(); err == nil {
		t.Fatal("explicit preset should require scene format 13 before serialization")
	}
	raw, err := json.Marshal(scene)
	if err != nil {
		t.Fatal(err)
	}
	var loaded Scene
	if err := json.Unmarshal(raw, &loaded); err != nil {
		t.Fatal(err)
	}
	if loaded.Version != 13 || loaded.Rules == nil || loaded.Rules.PresetVersion == nil || *loaded.Rules.PresetVersion != 1 {
		t.Fatalf("explicit mode preset was not promoted/preserved: %s", raw)
	}
	if err := loaded.validate(); err != nil {
		t.Fatal("promoted scene should validate:", err)
	}

	legacy, err := json.Marshal(Scene{Version: 12, Name: "옛 모드", Theme: "grove", Goal: 0, Speed: 4,
		Rules:   &Rules{Mode: "race", Seconds: 45},
		Objects: []Object{{ID: "hero", Type: "player", Name: "플레이어", Scale: 1}, {ID: "exit", Type: "gate", Name: "출구", Scale: 1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var legacyScene Scene
	if err := json.Unmarshal(legacy, &legacyScene); err != nil {
		t.Fatal(err)
	}
	if legacyScene.Version != 12 || legacyScene.Rules.PresetVersion != nil || string(legacy) == "" {
		t.Fatalf("legacy mode must stay unversioned and at format 12: %s", legacy)
	}
}

func TestModePresetVersionValidationRejectsUnknownAndCustomVersions(t *testing.T) {
	makeScene := func(mode string, version *int) Scene {
		return Scene{Version: 13, Name: "프리셋 검증", Theme: "grove", Goal: 0, Speed: 4,
			Rules:   &Rules{Mode: mode, Seconds: 60, PresetVersion: version},
			Objects: []Object{{ID: "hero", Type: "player", Name: "플레이어", Scale: 1}, {ID: "exit", Type: "gate", Name: "출구", Scale: 1}},
		}
	}
	unknown := 2
	if err := makeScene("collect", &unknown).validate(); err == nil {
		t.Fatal("unsupported preset version was accepted")
	}
	version := 1
	if err := makeScene("custom", &version).validate(); err == nil {
		t.Fatal("custom mode cannot select a built-in preset")
	}
	if err := makeScene("race", nil).validate(); err != nil {
		t.Fatal("legacy built-in mode remains valid:", err)
	}
}
