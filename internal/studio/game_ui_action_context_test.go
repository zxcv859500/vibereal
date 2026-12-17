package studioapp

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"
)

func TestGameUIActionContextKeepsPerLevelSlotsAndTypedReferences(t *testing.T) {
	p := gameUITestProject(t)
	p.Levels[0].Scene.Logic.Variables = append(p.Levels[0].Scene.Logic.Variables,
		LogicVariable{ID: "choice", Name: "선택", Scope: "level", Type: "string", Options: []string{"a", "b"}, Initial: json.RawMessage(`"a"`)},
		LogicVariable{ID: "target", Name: "대상", Scope: "level", Type: "actor", Initial: json.RawMessage(`null`)})
	context := p.gameUIActionContext("revision")
	levels := context["levels"].([]fields)
	if context["projectRevision"] != "revision" || context["version"] != 1 || context["actionVersion"] != 7 || len(levels) != 2 {
		t.Fatal("missing revision or level contexts", context)
	}
	first := levels[0]["logic"].(fields)["variables"].([]LogicVariable)
	second := levels[1]["logic"].(fields)["variables"].([]LogicVariable)
	if !reflect.DeepEqual(first, p.Levels[0].Scene.Logic.Variables) || !reflect.DeepEqual(second, p.Levels[1].Scene.Logic.Variables) {
		t.Fatal("selector merged game slots or hid actor/enum declarations")
	}
	for _, variable := range second {
		if variable.key() == "game:coins" {
			t.Fatal("display fallback became a nonexistent level-b action slot")
		}
	}
	if !reflect.DeepEqual(context, p.gameUIActionContext("revision")) {
		t.Fatal("selector metadata reordered without a project edit")
	}
}

func TestGameUIActionContextSharesOnlyProjectAudioMetadata(t *testing.T) {
	p := gameUITestProject(t)
	p.Assets = append(p.Assets, audioAssetFixture("audio_click", "Click", projectWAVFixture(8000, 1, 8, []byte{128, 128, 128, 128, 128, 128, 128, 128})))
	context := p.gameUIActionContext("revision")
	assets, ok := context["audioAssets"].([]fields)
	if !ok || len(assets) != 1 || assets[0]["id"] != "audio_click" || assets[0]["kind"] != "audio" || assets[0]["name"] != "Click" {
		t.Fatalf("native Game UI context omitted the shared WAV selector metadata: %#v", context["audioAssets"])
	}
	if bytes.Contains(gameUITestJSON(t, context), []byte(p.Assets[len(p.Assets)-1].AudioWAV)) {
		t.Fatal("native action context copied project audio bytes")
	}
}

func TestGameUIActionContextCarriesAuthoritativeScreenTargets(t *testing.T) {
	p := gameUITestProject(t)
	p.UI.Screens[0].Role = "hud"
	p.UI.Screens[1].Role = "pause"
	p.UI.Screens[1].Modal = true
	p.UI.Screens[1].Levels = []string{"a"}
	context := p.gameUIActionContext("revision")
	targets, ok := context["uiScreens"].([]fields)
	if !ok || len(targets) != len(p.UI.Screens) {
		t.Fatal("native action context omitted authored screens", context["uiScreens"])
	}
	if targets[1]["id"] != p.UI.Screens[1].ID || targets[1]["role"] != "pause" || targets[1]["modal"] != true {
		t.Fatal("native action context changed target eligibility metadata", targets[1])
	}
	levels := targets[1]["levels"].([]string)
	if len(levels) != 1 || levels[0] != "a" {
		t.Fatal("native action context changed target level scope", levels)
	}
	levels[0] = "mutated"
	if p.UI.Screens[1].Levels[0] != "a" {
		t.Fatal("target metadata aliases the authored screen scope")
	}
}

func TestGameUIActionContextOmitsPrefabInternalsBodiesAndGeometry(t *testing.T) {
	p := prefabCoreProject(t)
	resolved, _, err := p.resolvePrefabProject()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(gameUITestJSON(t, resolved), []byte("a0_count")) {
		t.Fatal("fixture lacks a private compiled declaration")
	}
	fn := LogicFunction{ID: "work", Name: "작업", Parameters: []LogicParameter{}, ReturnType: "void",
		Locals:  []LogicLocal{{ID: "secretLocal", Name: "내부 값", Type: "number", Initial: json.RawMessage(`1`)}},
		Actions: []LogicAction{{Type: "message", Text: json.RawMessage(`"bodyOnlyMarker"`)}}}
	p.ProjectFunctions = []LogicFunction{fn}
	p.Levels[0].Scene.Logic.Functions = []LogicFunction{fn}
	p.Levels[0].Scene.Objects[0].Model = &Mesh{Vertices: []float64{987654321}, Indices: []int{0}}
	context := p.gameUIActionContext("revision")
	raw := gameUITestJSON(t, context)
	for _, forbidden := range []string{"a0_count", "secretLocal", "bodyOnlyMarker", "987654321", `"vertices"`} {
		if bytes.Contains(raw, []byte(forbidden)) {
			t.Fatalf("action selector leaked %s", forbidden)
		}
	}
	for _, level := range context["levels"].([]fields) {
		for _, object := range level["scene"].(fields)["objects"].([]Object) {
			if object.Model != nil {
				t.Fatal("selector carried inline geometry")
			}
		}
		if level["logic"].(fields)["rules"] != nil {
			t.Fatal("selector exposed level rules")
		}
	}
	for _, prefab := range context["prefabs"].([]fields) {
		if prefab["objectCount"].(int) == 0 || prefab["inputs"] == nil || prefab["objects"] != nil {
			t.Fatal("spawn metadata needs public inputs and a count without private objects")
		}
	}
	functions := context["projectFunctions"].([]LogicFunction)
	if len(functions) != 1 || functions[0].ID != "work" || functions[0].Actions == nil || functions[0].Locals == nil {
		t.Fatal("callable signature shape lost")
	}
}

func TestGameUIActionContextOwnsNestedAuthoringMetadata(t *testing.T) {
	p := gameUITestProject(t)
	p.Levels[0].Scene.Objects[0].Components = &Components{Collider: &ColliderComponent{Mass: 1}}
	p.Levels[0].Scene.Logic.Variables[0].Options = []string{"original"}
	p.ProjectFunctions = []LogicFunction{{ID: "work", Name: "작업", ReturnType: "void", Parameters: []LogicParameter{{ID: "actor", Name: "대상", Type: "actor", Requires: []string{"transform"}, RequiresCollision: gameUITestPointer(true)}}}}
	p.Prefabs = []PrefabDefinition{{ID: "piece", Name: "조각", Inputs: PrefabInputs{
		Actors:    []PrefabActorInput{{ID: "actor", Name: "대상", Requires: []string{"transform"}}},
		Variables: []PrefabVariableInput{{ID: "choice", Name: "선택", Type: "string", Options: []string{"original"}}},
	}}}
	before := gameUITestJSON(t, p)
	context := p.gameUIActionContext("revision")
	level := context["levels"].([]fields)[0]
	level["scene"].(fields)["objects"].([]Object)[0].Components.Collider.Mass = 99
	variable := &level["logic"].(fields)["variables"].([]LogicVariable)[0]
	variable.Initial[0] = '9'
	variable.Options[0] = "changed"
	parameter := &context["projectFunctions"].([]LogicFunction)[0].Parameters[0]
	parameter.Requires[0] = "changed"
	*parameter.RequiresCollision = false
	inputs := context["prefabs"].([]fields)[0]["inputs"].(PrefabInputs)
	inputs.Actors[0].Requires[0] = "changed"
	inputs.Variables[0].Options[0] = "changed"
	if !bytes.Equal(before, gameUITestJSON(t, p)) {
		t.Fatal("native metadata consumer mutated authored state")
	}
}

func TestGameUIActionContextStateMatchesAcceptedRevisionAndUndo(t *testing.T) {
	d, _ := desktopUIFixture(t, false)
	op := uiAuthoringOp(d, "gameUIInitialize")
	size := GameUIReferenceSize{800, 600}
	op.UIReferenceSize = &size
	for _, command := range []desktopInput{op, {Type: "undo"}, {Type: "redo"}} {
		packet, err := uiAuthoringPacket(t, d, command)
		if err != nil {
			t.Fatal(err)
		}
		context, ok := packet["gameUIActionContext"].(map[string]any)
		if !ok || context["projectRevision"] != packet["projectRevision"] || context["projectRevision"] != d.projectRevision || context["actionVersion"] != float64(7) {
			t.Fatal("state published mismatched or absent action context", packet)
		}
		if len(context["levels"].([]any)) != len(d.project.Levels) {
			t.Fatal("state omitted an applicable level")
		}
	}
}
