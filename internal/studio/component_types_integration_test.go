package studioapp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/dop251/goja"
)

func componentTypesProjectFixture() GameProject {
	project := authoringProject()
	project.Version = gameComponentTypesVersion
	project.ComponentTypes = []ComponentTypeDefinition{componentTypeFixture()}
	project.Levels[0].Scene.Objects = append(project.Levels[0].Scene.Objects, Object{
		ID: "healthPickup", Name: "체력 아이템", Type: "entity", X: 2, Scale: 1,
		Components: &Components{Custom: map[string]json.RawMessage{
			"health": json.RawMessage(`{"current":25,"tags":["pickup"]}`),
		}},
	})
	project.Prefabs[0].Objects[0].Components.Custom = map[string]json.RawMessage{
		"health": json.RawMessage(`{"current":100,"tags":["enemy"]}`),
	}
	return project
}

func TestUserComponentTypesPersistInProjectAndPrefabInstances(t *testing.T) {
	project := componentTypesProjectFixture()
	if err := project.validate(); err != nil {
		t.Fatal("format-17 project rejected declared custom component values:", err)
	}
	raw, err := json.Marshal(project)
	if err != nil {
		t.Fatal("marshal project:", err)
	}
	var reopened GameProject
	if err := json.Unmarshal(raw, &reopened); err != nil {
		t.Fatal("unmarshal project:", err)
	}
	if err := reopened.validate(); err != nil {
		t.Fatal("reopened project failed validation:", err)
	}
	if reopened.Version != gameComponentTypesVersion || len(reopened.ComponentTypes) != 1 {
		t.Fatalf("project format or type registry changed: %#v", reopened)
	}
	if got := string(reopened.Levels[0].Scene.Objects[2].Components.Custom["health"]); got != `{"current":25,"tags":["pickup"]}` {
		t.Fatalf("entity custom value changed: %s", got)
	}
	if got := string(reopened.Prefabs[0].Objects[0].Components.Custom["health"]); got != `{"current":100,"tags":["enemy"]}` {
		t.Fatalf("prefab custom value changed: %s", got)
	}
}

func TestUserComponentTypesRejectBuiltInIDsAcrossRuntimeAndAuthoring(t *testing.T) {
	for _, id := range []string{"render", "collider", "trigger", "controller", "gameplay", "light", "animation", "hinge", "custom"} {
		t.Run(id, func(t *testing.T) {
			definition := componentTypeFixture()
			definition.ID = id
			if err := validateComponentTypeDefinitions([]ComponentTypeDefinition{definition}); err == nil {
				t.Fatalf("reserved built-in component ID %q was accepted", id)
			}
		})
	}
}

func TestBuiltInComponentIDsReserveAtTheirProjectFormat(t *testing.T) {
	for _, test := range []struct {
		name       string
		id         string
		version    int
		wantReject bool
	}{
		{"gameplay at format 17", "gameplay", gameComponentTypesVersion, true},
		{"light through format 29", "light", gameProjectAnimationControllerVersion - 1, false},
		{"light at format 30", "light", gameProjectAnimationControllerVersion, true},
		{"animation before format 30", "animation", gameProjectAnimationControllerVersion - 1, false},
		{"animation at format 30", "animation", gameProjectAnimationControllerVersion, true},
		{"hinge before format 37", "hinge", gameProjectHingeVersion - 1, false},
		{"hinge at format 37", "hinge", gameProjectHingeVersion, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			definition := componentTypeFixture()
			definition.ID = test.id
			err := validateComponentTypeDefinitionsForVersion([]ComponentTypeDefinition{definition}, test.version)
			if (err != nil) != test.wantReject {
				t.Fatalf("ID %q at format %d: err=%v, wantReject=%v", test.id, test.version, err, test.wantReject)
			}
		})
	}
}

func TestFormat29ProjectRoundTripsLegacyBuiltInNameCustomComponentIDs(t *testing.T) {
	for _, id := range []string{"light", "animation"} {
		t.Run(id, func(t *testing.T) {
			project := componentTypesProjectFixture()
			project.Version = gameProjectSkeletalAnimationVersion
			project.ComponentTypes[0].ID = id
			project.Levels[0].Scene.Objects[2].Components.Custom = map[string]json.RawMessage{
				id: json.RawMessage(`{"current":25,"tags":["pickup"]}`),
			}
			project.Prefabs[0].Objects[0].Components.Custom = map[string]json.RawMessage{
				id: json.RawMessage(`{"current":100,"tags":["enemy"]}`),
			}
			if err := project.validate(); err != nil {
				t.Fatalf("format-29 project rejected its existing %s custom component ID: %v", id, err)
			}
			raw, err := json.Marshal(project)
			if err != nil {
				t.Fatal("marshal legacy format-29 project:", err)
			}
			var reopened GameProject
			if err := json.Unmarshal(raw, &reopened); err != nil {
				t.Fatal("reopen legacy format-29 project:", err)
			}
			if reopened.ComponentTypes[0].ID != id || string(reopened.Levels[0].Scene.Objects[2].Components.Custom[id]) != `{"current":25,"tags":["pickup"]}` {
				t.Fatalf("legacy custom %s component changed on reopen: %#v", id, reopened.ComponentTypes)
			}
		})
	}
}

func TestUserComponentTypesPersistThroughProjectEnvelopes(t *testing.T) {
	project := componentTypesProjectFixture()
	project.Identity = saveIdentityFixture(t)
	project.Release = releaseSettingsFixture()

	identityFile, err := project.portable()
	if err != nil {
		t.Fatal("marshal identity/save envelope:", err)
	}
	identityLoaded, err := parseProject(identityFile)
	if err != nil || identityLoaded.Version != gameComponentTypesVersion || len(identityLoaded.ComponentTypes) != 1 || identityLoaded.Levels[0].Scene.Objects[2].Components.Custom["health"] == nil {
		t.Fatal("identity/save envelope lost custom components:", err)
	}

	project.Identity = nil
	releaseFile, err := project.portable()
	if err != nil {
		t.Fatal("marshal release envelope:", err)
	}
	releaseLoaded, err := parseProject(releaseFile)
	if err != nil || releaseLoaded.Version != gameComponentTypesVersion || len(releaseLoaded.ComponentTypes) != 1 || releaseLoaded.Prefabs[0].Objects[0].Components.Custom["health"] == nil {
		t.Fatal("release envelope lost custom components:", err)
	}

	project.Identity = saveIdentityFixture(t)
	runtimeFile, err := marshalGameRuntimeProject(project)
	if err != nil {
		t.Fatal("marshal runtime envelope:", err)
	}
	runtimeLoaded, err := unmarshalGameRuntimeProject(runtimeFile)
	if err != nil || runtimeLoaded.Version != gameComponentTypesVersion || len(runtimeLoaded.ComponentTypes) != 1 || runtimeLoaded.Levels[0].Scene.Objects[2].Components.Custom["health"] == nil {
		t.Fatal("runtime envelope lost custom components:", err)
	}
}

func TestSavegameContentFingerprintIncludesUserComponentContracts(t *testing.T) {
	project := componentTypesProjectFixture()
	baseline := contentHashForTest(t, contentProjectBytes(t, project))
	for _, test := range []struct {
		name string
		edit func(*GameProject)
	}{
		{"definition initial", func(p *GameProject) { p.ComponentTypes[0].Initial[11] = '9' }},
		{"entity value", func(p *GameProject) { p.Levels[0].Scene.Objects[2].Components.Custom["health"][11] = '9' }},
		{"prefab value", func(p *GameProject) { p.Prefabs[0].Objects[0].Components.Custom["health"][11] = '9' }},
	} {
		t.Run(test.name, func(t *testing.T) {
			candidate := project.editable()
			test.edit(&candidate)
			if got := contentHashForTest(t, contentProjectBytes(t, candidate)); got == baseline {
				t.Fatal("custom component change disappeared from the savegame fingerprint")
			}
		})
	}
}

func TestUserComponentTypesEnforceFormatRegistryAndValues(t *testing.T) {
	project := componentTypesProjectFixture()
	for _, test := range []struct {
		name string
		edit func(*GameProject)
	}{
		{"unknown type", func(p *GameProject) {
			p.Levels[0].Scene.Objects[2].Components.Custom["missing"] = json.RawMessage(`{}`)
		}},
		{"mismatched record", func(p *GameProject) {
			p.Levels[0].Scene.Objects[2].Components.Custom["health"] = json.RawMessage(`{"current":"high","tags":[]}`)
		}},
		{"old project with registry", func(p *GameProject) { p.Version = 13 }},
		{"old project with instance", func(p *GameProject) { p.Version = 13; p.ComponentTypes = nil }},
	} {
		t.Run(test.name, func(t *testing.T) {
			candidate := project.editable()
			test.edit(&candidate)
			if err := candidate.validate(); err == nil {
				t.Fatal("invalid project accepted")
			}
		})
	}

	missingRegistry := project
	missingRegistry.ComponentTypes = nil
	raw, err := json.Marshal(missingRegistry)
	if err != nil {
		t.Fatal(err)
	}
	var decoded GameProject
	if err := json.Unmarshal(raw, &decoded); err == nil || !strings.Contains(err.Error(), "componentTypes") {
		t.Fatalf("format 17 without required registry was accepted: %v", err)
	}

	legacyWithRegistry := project
	legacyWithRegistry.Version = 13
	raw, err = json.Marshal(legacyWithRegistry)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &decoded); err == nil || !strings.Contains(err.Error(), "형식 17") {
		t.Fatalf("legacy project with custom registry was accepted: %v", err)
	}
}

func TestProjectEnvelopeVersionsAreReservedFromCoreProjects(t *testing.T) {
	for _, version := range []int{gameReleaseFileVersion, gameSaveFileVersion, gameRuntimeFileVersion} {
		t.Run(fmt.Sprintf("version_%d", version), func(t *testing.T) {
			project := authoringProject()
			project.Version = version
			if err := project.validate(); err == nil {
				t.Fatal("reserved envelope version was accepted as a core project")
			}
			if _, err := project.marshalProjectCore(); err == nil {
				t.Fatal("reserved envelope version was marshalled as a core project")
			}
			if _, err := json.Marshal(project); err == nil {
				t.Fatal("reserved envelope version was serialized as a project")
			}
			context := AuthoringContext{ProjectVersion: version, Prefabs: []PrefabDefinition{}}
			if _, err := json.Marshal(context); err == nil {
				t.Fatal("reserved envelope version was serialized as an authoring context")
			}
			var decoded AuthoringContext
			if err := json.Unmarshal([]byte(fmt.Sprintf(`{"projectVersion":%d,"prefabs":[]}`, version)), &decoded); err == nil {
				t.Fatal("reserved envelope version was accepted as an authoring context")
			}
		})
	}
}

func TestUserComponentDataDeepClonesWithEditableProjects(t *testing.T) {
	project := componentTypesProjectFixture()
	clone := project.editable()
	clone.ComponentTypes[0].Initial[11] = '9'
	clone.ComponentTypes[0].TypeSchema.Root.Fields[0].Name = "changed"
	clone.Levels[0].Scene.Objects[2].Components.Custom["health"][11] = '9'
	clone.Prefabs[0].Objects[0].Components.Custom["health"][11] = '9'
	if bytes.Equal(project.ComponentTypes[0].Initial, clone.ComponentTypes[0].Initial) ||
		project.ComponentTypes[0].TypeSchema.Root.Fields[0].Name == "changed" ||
		bytes.Equal(project.Levels[0].Scene.Objects[2].Components.Custom["health"], clone.Levels[0].Scene.Objects[2].Components.Custom["health"]) ||
		bytes.Equal(project.Prefabs[0].Objects[0].Components.Custom["health"], clone.Prefabs[0].Objects[0].Components.Custom["health"]) {
		t.Fatal("editable project shares mutable component data or descriptors with its source")
	}
}

func TestUserComponentTypesMatchJavaScriptRuntimeValidator(t *testing.T) {
	vm := goja.New()
	if _, err := vm.RunString(`globalThis.window=globalThis; globalThis.TextEncoder=class{encode(value=""){return new Array(String(value).length);}};`); err != nil {
		t.Fatal("install runtime shims:", err)
	}
	for _, path := range []string{"../../web/scene/transforms.js", "../../web/scene/value_types.js", "../../web/scene/components.js", "../../web/scene/format.js"} {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal("read", path, err)
		}
		if _, err := vm.RunString(string(raw)); err != nil {
			t.Fatal("load", path, err)
		}
	}
	scene := sample()
	scene.Version = 5
	scene.Objects = append(scene.Objects, Object{ID: "healthPickup", Name: "체력 아이템", Type: "entity", X: 2, Scale: 1, Components: &Components{
		Custom: map[string]json.RawMessage{"health": json.RawMessage(`{"current":25,"tags":["pickup"]}`)},
	}})
	sceneJSON, err := json.Marshal(scene)
	if err != nil {
		t.Fatal(err)
	}
	if err := vm.Set("sceneInput", string(sceneJSON)); err != nil {
		t.Fatal(err)
	}
	valid := `JSON.stringify(VibeEngine.validate(JSON.parse(sceneInput),[],{projectVersion:17,prefabs:[],componentTypes:[{id:'health',name:'체력',typeSchema:{version:1,root:{kind:'record',fields:[{name:'current',type:{kind:'number'}},{name:'tags',type:{kind:'array',items:{kind:'string'}}}]}},initial:{current:100,tags:[]}}]}).objects[2].components.custom)`
	value, err := vm.RunString(valid)
	if err != nil || value.String() != `{"health":{"current":25,"tags":["pickup"]}}` {
		t.Fatalf("JavaScript validator rejected or changed valid custom component: %v %v", value, err)
	}
	provenanceValue, err := vm.RunString(`(() => {
  if (typeof URL !== 'undefined') throw new Error('test requires the Goja runtime URL global to stay absent');
  const input={version:12,name:'Goja provenance',theme:'grove',goal:0,speed:4,rules:{mode:'custom',seconds:60},objects:[{id:'hero',type:'entity',name:'hero',x:0,y:0,z:0,scale:1,components:{render:{shape:'player'},controller:{speed:4,jump:7.35}}}],assets:[{id:'rock',name:'rock',model:{name:'triangle',vertices:[0,0,0,1,0,0,0,1,0],indices:[0,1,2]},sourceUrl:'HTTPS://EXAMPLE.org:443/rock.obj?x=%'}]};
  return JSON.stringify(VibeEngine.validate(input,[],{projectVersion:36,prefabs:[],componentTypes:[]}).assets[0].sourceUrl);
})()`)
	if err != nil || provenanceValue.String() != `"https://EXAMPLE.org:443/rock.obj?x=%"` {
		t.Fatalf("Goja validator rejected or rewrote Go-canonical provenance URL: %v %v", provenanceValue, err)
	}
	for _, script := range []string{
		`VibeEngine.validate(JSON.parse(sceneInput),[],{projectVersion:17,prefabs:[],componentTypes:[{id:'health',name:'체력',typeSchema:{version:1,root:{kind:'record',fields:[{name:'current',type:{kind:'number'}}]}},initial:{current:100}}]})`,
		`VibeEngine.validate(JSON.parse(sceneInput),[],{projectVersion:13,prefabs:[]})`,
		`VibeComponents.authoringCatalog({projectVersion:17,prefabs:[]})`,
	} {
		if _, err := vm.RunString(script); err == nil {
			t.Fatalf("JavaScript validator accepted invalid component contract: %s", script)
		}
	}
}

func TestUserComponentTypesHaveConstrainedAIEditPath(t *testing.T) {
	legacySchema := extendBehaviorSchemaForProject(patchSchema(), 13)
	legacyList := legacySchema["properties"].(schema)["componentEdits"].(schema)["items"].(schema)["properties"].(schema)["components"].(schema)
	for _, variant := range legacyList["items"].(schema)["anyOf"].([]schema) {
		if properties, ok := variant["properties"].(schema); ok {
			if typeSchema, ok := properties["type"].(schema); ok {
				if values, ok := typeSchema["enum"].([]any); ok && len(values) == 1 && values[0] == "gameplay" {
					t.Fatal("legacy AI schema offered a project-format-17 gameplay role")
				}
			}
		}
	}
	definition := componentTypeFixture()
	format := extendBehaviorSchemaForProject(patchSchema(), gameComponentTypesVersion)
	extendComponentTypesAISchema(format, gameComponentTypesVersion, []ComponentTypeDefinition{definition})
	componentEdits := format["properties"].(schema)["componentEdits"].(schema)
	componentList := componentEdits["items"].(schema)["properties"].(schema)["components"].(schema)
	if componentList["maxItems"] != 6 {
		t.Fatal("AI component edit does not allow the five built-ins plus one custom type")
	}
	format28 := extendBehaviorSchemaForProject(patchSchema(), gameProjectAuthoredLightsVersion)
	extendComponentTypesAISchema(format28, gameProjectAuthoredLightsVersion, []ComponentTypeDefinition{definition})
	format28List := format28["properties"].(schema)["componentEdits"].(schema)["items"].(schema)["properties"].(schema)["components"].(schema)
	if format28List["maxItems"] != 7 {
		t.Fatal("format-28 AI component edits must allow six built-ins plus one declared custom type")
	}
	variants := componentList["items"].(schema)["anyOf"].([]schema)
	gameplayAvailable := false
	for _, variant := range variants {
		properties, ok := variant["properties"].(schema)
		if !ok {
			continue
		}
		typeSchema, ok := properties["type"].(schema)
		if !ok {
			continue
		}
		if values, ok := typeSchema["enum"].([]any); ok && len(values) == 1 && values[0] == "gameplay" {
			gameplayAvailable = true
		}
	}
	if !gameplayAvailable {
		t.Fatal("format-17 AI schema omitted the built-in gameplay component")
	}
	custom := variants[len(variants)-1]
	if custom["required"].([]string)[0] != "type" || custom["properties"].(schema)["type"].(schema)["enum"].([]string)[0] != "custom" {
		t.Fatal("AI custom edit is not a closed custom component variant")
	}
	values := custom["properties"].(schema)["values"].(schema)
	if values["additionalProperties"] != false || values["properties"].(schema)["health"] == nil {
		t.Fatal("AI custom values are not limited to declared component IDs")
	}

	scene := sample()
	scene.Version = 5
	scene.Objects = append(scene.Objects, Object{ID: "entity", Name: "엔티티", Type: "entity", Scale: 1, Components: &Components{}})
	authoring := &AuthoringContext{ProjectVersion: gameComponentTypesVersion, Prefabs: []PrefabDefinition{}, ComponentTypes: []ComponentTypeDefinition{definition}}
	rolePatch := Patch{Summary: "일반 출구를 추가했습니다.", ComponentEdits: []ComponentEdit{{
		ID: "entity", Components: []json.RawMessage{json.RawMessage(`{"type":"gameplay","role":"exit"}`)},
	}}}
	rolePlan, err := applyPatchAuthoring(scene, rolePatch, []LogicFunction{}, authoring)
	if err != nil || rolePlan.Scene.Objects[2].Components.Gameplay == nil || rolePlan.Scene.Objects[2].Components.Gameplay.Role != "exit" {
		t.Fatalf("format-17 AI gameplay role edit failed: %#v %v", rolePlan, err)
	}
	oldAuthoring := &AuthoringContext{ProjectVersion: 13, Prefabs: []PrefabDefinition{}}
	if _, err := applyPatchAuthoring(scene, rolePatch, []LogicFunction{}, oldAuthoring); err == nil {
		t.Fatal("AI gameplay edit accepted a project older than format 17")
	}
	patch := Patch{Summary: "체력 구성 요소를 추가했습니다.", ComponentEdits: []ComponentEdit{{
		ID: "entity", Components: []json.RawMessage{json.RawMessage(`{"type":"custom","values":{"health":{"current":50,"tags":[]}}}`)},
	}}}
	plan, err := applyPatchAuthoring(scene, patch, []LogicFunction{}, authoring)
	if err != nil || string(plan.Scene.Objects[2].Components.Custom["health"]) != `{"current":50,"tags":[]}` {
		t.Fatalf("AI custom edit failed or changed values: %#v %v", plan.Scene.Objects[2].Components, err)
	}
	patch.ComponentEdits[0].Components[0] = json.RawMessage(`{"type":"custom","values":{"missing":{"current":50,"tags":[]}}}`)
	if _, err := applyPatchAuthoring(scene, patch, []LogicFunction{}, authoring); err == nil {
		t.Fatal("AI edit accepted an undeclared custom type")
	}
}
