package studioapp

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

func animationControllerTestAsset(t *testing.T) Asset {
	t.Helper()
	path := writeSkeletalFixture(t, ".gltf")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]any
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}
	original := document["animations"].([]any)[0]
	animations := make([]any, 0, 3)
	for _, name := range []string{"Walk", "Attack", "Idle"} {
		encoded, err := json.Marshal(original)
		if err != nil {
			t.Fatal(err)
		}
		var animation map[string]any
		if err := json.Unmarshal(encoded, &animation); err != nil {
			t.Fatal(err)
		}
		animation["name"] = name
		animations = append(animations, animation)
	}
	document["animations"] = animations
	raw, err = json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	mesh, payload, center, clips, err := importAnimatedGLTFAsset(t.Context(), path, "animated.gltf")
	if err != nil {
		t.Fatal("import three-clip fixture:", err)
	}
	return Asset{ID: "hero-skeletal", Name: "animated hero", Kind: "mesh", Model: mesh, SkeletalGLTF: payload,
		SkeletalCenter: []float64{center[0], center[1], center[2]}, AnimationClips: clips, AnimationClip: "Walk"}
}

func animationControllerTestProject(t *testing.T) GameProject {
	t.Helper()
	project := authoringProject()
	asset := animationControllerTestAsset(t)
	project.Version = gameProjectSkeletalAnimationVersion
	project.ComponentTypes = []ComponentTypeDefinition{}
	project.Assets = []Asset{asset}
	project.Levels[0].Scene.Objects[0] = Object{
		ID: "hero", Name: "조작 캐릭터", Type: "entity", Scale: 1, AssetID: asset.ID,
		Components: &Components{
			Render:     &RenderComponent{Shape: "player"},
			Controller: &ControllerComponent{Speed: 4, Jump: 7},
			Animation:  &AnimationComponent{IdleClip: "Idle", MoveClip: "Walk", AttackClip: "Attack", FadeSeconds: .2},
		},
	}
	return project
}

func TestAnimationControllerPromotesRoundTripsAndValidatesClipReferences(t *testing.T) {
	project := animationControllerTestProject(t)
	project.promoteVersion()
	if project.Version != gameProjectAnimationControllerVersion {
		t.Fatalf("animation controller did not promote format 29 to 30: %d", project.Version)
	}
	if err := project.validate(); err != nil {
		t.Fatal("valid three-state skeletal controller project rejected:", err)
	}
	raw, err := project.portable()
	if err != nil {
		t.Fatal("serialize format-30 animation controller project:", err)
	}
	reopened, err := parseProject(raw)
	if err != nil {
		t.Fatal("reopen format-30 animation controller project:", err)
	}
	controller := reopened.Levels[0].Scene.Objects[0].Components.Animation
	if reopened.Version != gameProjectAnimationControllerVersion || controller == nil || !reflect.DeepEqual(controller, project.Levels[0].Scene.Objects[0].Components.Animation) {
		t.Fatalf("animation controller did not survive project round trip: version=%d controller=%+v", reopened.Version, controller)
	}

	oldFormat := reopened.editable()
	oldFormat.Version = gameProjectSkeletalAnimationVersion
	if err := oldFormat.validate(); err == nil || !strings.Contains(err.Error(), "형식 30") {
		t.Fatalf("format 29 project accepted an animation controller: %v", err)
	}

	badClip := reopened.editable()
	badClip.Levels[0].Scene.Objects[0].Components.Animation.AttackClip = "Missing"
	if err := badClip.validate(); err == nil || !strings.Contains(err.Error(), "없는 클립") {
		t.Fatalf("controller accepted a clip not present in its skeletal asset: %v", err)
	}
	if reopened.Levels[0].Scene.Objects[0].Components.Animation.AttackClip != "Attack" {
		t.Fatal("editable project clone shared its animation controller with the source")
	}
}

func TestAnimationEventMarkersPromoteRoundTripAndValidate(t *testing.T) {
	project := animationControllerTestProject(t)
	project.Levels[0].Scene.Objects[0].Components.Animation.Events = []AnimationEventMarker{
		{Time: .25, Signal: "attack-windup"},
		{Time: .75, Signal: "attack-hit"},
	}
	project.promoteVersion()
	if project.Version != gameProjectAnimationEventsVersion {
		t.Fatalf("attack markers did not promote the project to format 31: %d", project.Version)
	}
	if err := project.validate(); err != nil {
		t.Fatal("valid attack event markers rejected:", err)
	}
	raw, err := project.portable()
	if err != nil {
		t.Fatal("serialize attack event markers:", err)
	}
	reopened, err := parseProject(raw)
	if err != nil {
		t.Fatal("reopen attack event markers:", err)
	}
	markers := reopened.Levels[0].Scene.Objects[0].Components.Animation.Events
	if reopened.Version != gameProjectAnimationEventsVersion || !reflect.DeepEqual(markers, project.Levels[0].Scene.Objects[0].Components.Animation.Events) {
		t.Fatalf("attack event markers did not survive round trip: format=%d markers=%+v", reopened.Version, markers)
	}

	oldFormat := reopened.editable()
	oldFormat.Version = gameProjectAnimationControllerVersion
	if err := oldFormat.validate(); err == nil || !strings.Contains(err.Error(), "형식 31") {
		t.Fatalf("format 30 accepted authored attack markers: %v", err)
	}

	tooLate := reopened.editable()
	tooLate.Levels[0].Scene.Objects[0].Components.Animation.Events[1].Time = 1.01
	if err := tooLate.validate(); err == nil || !strings.Contains(err.Error(), "클립 길이") {
		t.Fatalf("marker beyond the attack clip duration accepted: %v", err)
	}

	outOfOrder := reopened.editable()
	outOfOrder.Levels[0].Scene.Objects[0].Components.Animation.Events[1].Time = .2
	if err := outOfOrder.validate(); err == nil || !strings.Contains(err.Error(), "시간순") {
		t.Fatalf("out-of-order attack markers accepted: %v", err)
	}

	typedSignal := reopened.editable()
	typedSignal.Levels[0].Scene.Logic = &GameplayLogic{Version: 2, Signals: []LogicSignal{{Name: "attack-windup", Type: "number"}}}
	if err := typedSignal.validate(); err == nil || !strings.Contains(err.Error(), "payload 없는 신호") {
		t.Fatalf("marker colliding with a typed signal accepted: %v", err)
	}
}

func TestAnimationEventMarkersHaveFormat31AISchema(t *testing.T) {
	root := extendBehaviorSchemaForProject(patchSchema(), gameProjectAnimationEventsVersion)
	componentEdits := root["properties"].(schema)["componentEdits"].(schema)
	components := componentEdits["items"].(schema)["properties"].(schema)["components"].(schema)
	variants := components["items"].(schema)["anyOf"].([]schema)
	var animation, collider schema
	for _, variant := range variants {
		properties, ok := variant["properties"].(schema)
		if !ok {
			continue
		}
		typeField, ok := properties["type"].(schema)
		if !ok {
			continue
		}
		if reflect.DeepEqual(typeField["enum"], []any{"animation"}) {
			animation = variant
		}
		if reflect.DeepEqual(typeField["enum"], []any{"collider"}) {
			collider = variant
		}
	}
	if animation == nil || collider == nil {
		t.Fatal("format-31 AI schema omitted animation or collider component")
	}
	animationProperties := animation["properties"].(schema)
	if !reflect.DeepEqual(animation["required"], []string{"type", "idleClip", "moveClip", "attackClip", "fadeSeconds", "events"}) {
		t.Fatalf("format-31 AI animation schema must require the marker field: %#v", animation["required"])
	}
	events := animationProperties["events"].(schema)
	marker, ok := events["items"].(schema)
	if events["type"] != "array" || events["maxItems"] != maxAnimationEventMarkers || !ok || marker["additionalProperties"] != false {
		t.Fatalf("format-31 AI marker schema is not a closed array capped at %d: %#v", maxAnimationEventMarkers, events)
	}
	markerProperties := marker["properties"].(schema)
	if !reflect.DeepEqual(marker["required"], []string{"time", "signal"}) || markerProperties["time"].(schema)["type"] != "number" || markerProperties["time"].(schema)["minimum"] != 0 || markerProperties["time"].(schema)["maximum"] != 600 || markerProperties["signal"].(schema)["type"] != "string" {
		t.Fatalf("AI markers must require bounded numeric time and a signal string: %#v", marker)
	}
	parts := collider["properties"].(schema)["parts"].(schema)
	if parts["maxItems"] != 7 || parts["items"].(schema)["properties"].(schema)["shape"] == nil {
		t.Fatalf("collider parts schema changed while adding animation marker schema: %#v", parts)
	}
}

func TestAnimationControllerPassesPlaybackHostValidation(t *testing.T) {
	project := animationControllerTestProject(t)
	project.promoteVersion()
	scene := project.Levels[0].Scene
	scene.Assets = project.Assets
	scene.Logic = nil
	raw, err := json.Marshal(scene)
	if err != nil {
		t.Fatal("serialize format-30 playback scene:", err)
	}
	if err := validatePlaybackContextWithVersion(raw, json.RawMessage(`[]`), gameProjectAnimationControllerVersion); err != nil {
		t.Fatal("format-30 animation controller rejected by playback host:", err)
	}
	if err := validatePlaybackContextWithVersion(raw, json.RawMessage(`[]`), gameProjectSkeletalAnimationVersion); err == nil || !strings.Contains(err.Error(), "형식 30") {
		t.Fatalf("format-29 playback context accepted a format-30 controller: %v", err)
	}
}

func TestAnimationControllerRequiresDistinctClipsControllerAndSceneOnly(t *testing.T) {
	var browserAnimationComponent bool
	for _, definition := range browserComponentCatalog() {
		if definition["id"] == "animation" {
			browserAnimationComponent = true
		}
	}
	if !browserAnimationComponent {
		t.Fatal("browser editor component catalog omitted the animation state controller")
	}
	valid := Object{ID: "hero", Name: "캐릭터", Type: "entity", AssetID: "skeletal", Components: &Components{
		Controller: &ControllerComponent{Speed: 4, Jump: 7},
		Animation:  &AnimationComponent{IdleClip: "Idle", MoveClip: "Walk", AttackClip: "Attack", FadeSeconds: .2},
	}}
	if err := valid.validateComponents(nil, gameProjectAnimationControllerVersion); err != nil {
		t.Fatal("valid animation controller rejected:", err)
	}
	if err := valid.validateComponents(nil, gameProjectAnimationControllerVersion-1); err == nil || !strings.Contains(err.Error(), "형식 30") {
		t.Fatalf("format 29 accepted animation controller: %v", err)
	}
	for name, mutate := range map[string]func(*Object){
		"idle and move overlap":   func(object *Object) { object.Components.Animation.MoveClip = "Idle" },
		"attack and move overlap": func(object *Object) { object.Components.Animation.AttackClip = "Walk" },
		"fade too long":           func(object *Object) { object.Components.Animation.FadeSeconds = 2.01 },
		"no controlled role":      func(object *Object) { object.Components.Controller = nil },
		"no asset":                func(object *Object) { object.AssetID = "" },
	} {
		t.Run(name, func(t *testing.T) {
			candidate := valid
			candidate.Components = cloneComponents(valid.Components)
			mutate(&candidate)
			if err := candidate.validateComponents(nil, gameProjectAnimationControllerVersion); err == nil {
				t.Fatal("invalid animation controller accepted")
			}
		})
	}

	var components Components
	if err := json.Unmarshal([]byte(`{"animation":{"idleClip":"Idle","moveClip":"Walk","attackClip":"Attack"}}`), &components); err == nil {
		t.Fatal("animation controller accepted a missing fadeSeconds field")
	}

	prefabProject := animationControllerTestProject(t)
	prefabProject.promoteVersion()
	prefabProject.Prefabs[0].Objects[0].Components = cloneComponents(valid.Components)
	if err := prefabProject.validate(); err == nil || !strings.Contains(err.Error(), "프리팹") {
		t.Fatalf("dynamic prefab accepted a player animation state controller: %v", err)
	}
}
