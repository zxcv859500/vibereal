package studioapp

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func validAuthoredLight() *LightComponent {
	return &LightComponent{Kind: "point", Color: "#fff3d6", Intensity: 3, Distance: 20, Angle: .65, Penumbra: .2, Decay: 2, ShadowResolution: 512}
}

func TestAuthoredLightProjectFormatPromotionAndNativeExportBoundary(t *testing.T) {
	p := gameUITestProject(t)
	p.Levels[0].Scene.Objects = append(p.Levels[0].Scene.Objects, Object{
		ID: "lamp", Name: "등불", Type: "entity", Scale: 1,
		Components: &Components{Light: validAuthoredLight()},
	})
	if p.Version != 13 {
		t.Fatalf("fixture changed unexpectedly: project version %d", p.Version)
	}
	raw, err := p.portable()
	if err != nil {
		t.Fatal("light writer did not promote the portable copy", err)
	}
	if p.Version != 13 {
		t.Fatal("portable promotion mutated the caller's undo document")
	}
	loaded, err := parseProject(raw)
	if err != nil || loaded.Version != gameProjectAuthoredLightsVersion || loaded.Levels[0].Scene.Objects[len(loaded.Levels[0].Scene.Objects)-1].Components.Light == nil {
		t.Fatal("format-28 light project did not round-trip", loaded.Version, err)
	}
	loaded.Version = gameProjectAuthoredLightsVersion - 1
	bad, err := json.Marshal(loaded)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parseProject(bad); err == nil {
		t.Fatal("under-versioned authored light was repaired while reading")
	}
	loaded.Version = gameProjectAuthoredLightsVersion
	lightScene, err := json.Marshal(loaded.Levels[0].Scene)
	if err != nil {
		t.Fatal(err)
	}
	if lights, err := nativeRuntimeLights(lightScene); err != nil || len(lights) != 1 {
		t.Fatal("native runtime rejected a supported shadowless authored light", lights, err)
	}
	light := loaded.Levels[0].Scene.Objects[len(loaded.Levels[0].Scene.Objects)-1].Components.Light
	light.CastShadow = true
	if !projectHasUnsupportedNativeShadowLights(loaded) {
		t.Fatal("native point shadow export boundary was not identified")
	}
	light.Kind = "directional"
	if projectHasUnsupportedNativeShadowLights(loaded) {
		t.Fatal("native directional shadow was classified as unsupported")
	}
}

func TestNativeRuntimeLightCatalogRejectsShadowAndKeepsAuthoredValues(t *testing.T) {
	scene := Scene{Objects: []Object{
		{ID: "sun", Name: "주광", Type: "entity", Scale: 1, Components: &Components{Light: &LightComponent{Kind: "directional", Color: "#ffaa55", Intensity: 2.5, Distance: 0, Angle: .5, Penumbra: .25, Decay: 1, ShadowResolution: 512}}},
		{ID: "lamp", Name: "점광원", Type: "entity", Scale: 1, Components: &Components{Light: validAuthoredLight()}},
	}}
	raw, err := json.Marshal(scene)
	if err != nil {
		t.Fatal(err)
	}
	lights, err := nativeRuntimeLights(raw)
	if err != nil || len(lights) != 2 || lights[0].ObjectID != "sun" || lights[0].Kind != "directional" || lights[0].Color != "#ffaa55" || lights[0].Intensity != 2.5 || lights[1].ObjectID != "lamp" {
		t.Fatalf("authored light values were not retained: %#v, %v", lights, err)
	}
	scene.Objects[1].Components.Light.CastShadow = true
	raw, _ = json.Marshal(scene)
	if _, err := nativeRuntimeLights(raw); err == nil || !strings.Contains(err.Error(), "방향광") {
		t.Fatal("native runtime silently accepted an unsupported point shadow")
	}
	scene.Objects[1].Components.Light.Kind = "directional"
	raw, _ = json.Marshal(scene)
	lights, err = nativeRuntimeLights(raw)
	if err != nil || len(lights) != 2 || !lights[1].CastShadow || lights[1].ShadowResolution != 512 {
		t.Fatalf("native runtime did not preserve supported directional shadow settings: %#v %v", lights, err)
	}
}

func TestAuthoredLightFieldsAndPerSceneCostLimits(t *testing.T) {
	valid := Object{ID: "light", Name: "광원", Type: "entity", Scale: 1, Components: &Components{Light: validAuthoredLight()}}
	if err := valid.validateComponents(nil, gameProjectAuthoredLightsVersion); err != nil {
		t.Fatal("valid light rejected", err)
	}
	if err := valid.validateComponents(nil, gameProjectAuthoredLightsVersion-1); err == nil {
		t.Fatal("format-27 project accepted a light")
	}
	for name, mutate := range map[string]func(*LightComponent){
		"kind":       func(light *LightComponent) { light.Kind = "ambient" },
		"color":      func(light *LightComponent) { light.Color = "white" },
		"intensity":  func(light *LightComponent) { light.Intensity = 51 },
		"distance":   func(light *LightComponent) { light.Distance = 101 },
		"angle":      func(light *LightComponent) { light.Angle = 1.56 },
		"penumbra":   func(light *LightComponent) { light.Penumbra = -0.01 },
		"decay":      func(light *LightComponent) { light.Decay = 2.1 },
		"resolution": func(light *LightComponent) { light.ShadowResolution = 300 },
	} {
		t.Run(name, func(t *testing.T) {
			component := validAuthoredLight()
			mutate(component)
			object := valid
			object.Components = &Components{Light: component}
			if err := object.validateComponents(nil, gameProjectAuthoredLightsVersion); err == nil {
				t.Fatal("invalid field accepted")
			}
		})
	}
	var catalogLight bool
	for _, component := range browserComponentCatalog() {
		if component["id"] == "light" {
			catalogLight = true
		}
	}
	if !catalogLight || componentCatalog()["version"] != 17 {
		t.Fatal("browser light catalog leaked into the incompatible native catalog contract")
	}
	lightSchema := extendBehaviorSchemaForProject(patchSchema(), gameProjectAuthoredLightsVersion)["properties"].(schema)["componentEdits"].(schema)["items"].(schema)["properties"].(schema)["components"].(schema)["items"].(schema)["anyOf"].([]schema)
	lightEditSchema := extendBehaviorSchemaForProject(patchSchema(), gameProjectAuthoredLightsVersion)["properties"].(schema)["componentEdits"].(schema)["items"].(schema)["properties"].(schema)["components"].(schema)
	if lightEditSchema["maxItems"] != 7 {
		t.Fatal("format-28 AI edits must fit six built-in component types")
	}
	var resolutionSchema schema
	for _, variant := range lightSchema {
		properties, ok := variant["properties"].(schema)
		if !ok {
			continue
		}
		if kind, ok := properties["type"].(schema); ok && reflect.DeepEqual(kind["enum"], []any{"light"}) {
			resolutionSchema, _ = properties["shadowResolution"].(schema)
			break
		}
	}
	if resolutionSchema["type"] != "integer" || !reflect.DeepEqual(resolutionSchema["enum"], []any{256, 512, 1024, 2048}) {
		t.Fatal("format-28 AI light schema must constrain shadow resolution to integer options", resolutionSchema)
	}

	scene := gameUITestProject(t).Levels[0].Scene
	scene = scene.withAuthoring(&AuthoringContext{ProjectVersion: gameProjectAuthoredLightsVersion, Prefabs: []PrefabDefinition{}, ComponentTypes: []ComponentTypeDefinition{}})
	scene.Objects = make([]Object, 9)
	for i := range scene.Objects {
		light := validAuthoredLight()
		light.CastShadow = i < 2
		scene.Objects[i] = Object{ID: "light" + string(rune('a'+i)), Name: "광원", Type: "entity", Scale: 1, Components: &Components{Light: light}}
	}
	if err := scene.validateLogicWithLimits(128, 32); err == nil || !strings.Contains(err.Error(), "8개") {
		t.Fatal("per-level light count cap was not enforced", err)
	}
	scene.Objects = scene.Objects[:2]
	if err := scene.validateLogicWithLimits(128, 32); err == nil || !strings.Contains(err.Error(), "하나까지") {
		t.Fatal("per-level shadow-caster cap was not enforced", err)
	}
}

func TestAuthoredLightAIRequiresFormat28AndPrefabLightsAreRejected(t *testing.T) {
	raw, err := json.Marshal(map[string]any{
		"type": "light", "kind": "point", "color": "#fff3d6", "intensity": 3,
		"distance": 20, "angle": .65, "penumbra": .2, "decay": 2,
		"castShadow": false, "shadowResolution": 512,
	})
	if err != nil {
		t.Fatal(err)
	}
	patch := Patch{ComponentEdits: []ComponentEdit{{ID: "lamp", Components: []json.RawMessage{raw}}}}
	newScene := func() Scene {
		return Scene{Objects: []Object{{ID: "lamp", Name: "등불", Type: "entity", Scale: 1}}}
	}
	legacy := newScene()
	if err := applyBehaviorPatch(&legacy, patch, map[string]int{"lamp": 0}, &AuthoringContext{ProjectVersion: 27}); err == nil {
		t.Fatal("format-27 AI component edits must not accept authored lights")
	}
	current := newScene()
	if err := applyBehaviorPatch(&current, patch, map[string]int{"lamp": 0}, &AuthoringContext{ProjectVersion: 28}); err != nil {
		t.Fatal("format-28 AI component edit rejected authored light", err)
	}
	if current.Objects[0].Components == nil || current.Objects[0].Components.Light == nil {
		t.Fatal("format-28 AI component edit did not preserve the typed light")
	}
	allComponents := []json.RawMessage{
		json.RawMessage(`{"type":"render","shape":"box"}`),
		json.RawMessage(`{"type":"collider","kind":"static","shape":"box","mass":1,"friction":0.5,"bounce":0,"size":[1,1,1],"offset":[0,0,0]}`),
		json.RawMessage(`{"type":"trigger","shape":"box","size":[1,1,1],"offset":[0,0,0]}`),
		json.RawMessage(`{"type":"controller","speed":4,"jump":7}`),
		json.RawMessage(`{"type":"gameplay","role":"exit"}`),
		raw,
		json.RawMessage(`{"type":"custom","values":{"health":{"current":5}}}`),
	}
	all := newScene()
	if err := applyBehaviorPatch(&all, Patch{ComponentEdits: []ComponentEdit{{ID: "lamp", Components: allComponents}}}, map[string]int{"lamp": 0}, &AuthoringContext{ProjectVersion: gameProjectAuthoredLightsVersion, ComponentTypes: []ComponentTypeDefinition{{ID: "health"}}}); err != nil {
		t.Fatalf("format-28 AI component edit rejected six built-ins plus one custom type: %v", err)
	}
	if all.Objects[0].Components == nil || all.Objects[0].Components.Light == nil || all.Objects[0].Components.Gameplay == nil || all.Objects[0].Components.Custom["health"] == nil {
		t.Fatal("format-28 AI component edit did not preserve built-in and custom components")
	}
	prefabObject := Object{ID: "lamp", Name: "등불", Type: "entity", Scale: 1, Components: &Components{Light: validAuthoredLight()}}
	if err := validatePrefabObject(prefabObject, assetCatalog{}, &AuthoringContext{ProjectVersion: 28}); err == nil {
		t.Fatal("prefab lights must be rejected so dynamic instances cannot exceed the scene light cap")
	}
}
