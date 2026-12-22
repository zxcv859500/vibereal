package studioapp

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html"
	"os"
	"strings"
	"testing"

	"vibereal.studio/editor/internal/gameidentity"
	"vibereal.studio/editor/internal/gamerelease"
)

func htmlReleasePayload(t *testing.T, page string) []byte {
	t.Helper()
	_, data, found := strings.Cut(page, "\nconst scene=")
	if !found {
		t.Fatal("missing runtime payload")
	}
	var payload json.RawMessage
	if err := json.NewDecoder(strings.NewReader(data)).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	return payload
}

func htmlGameUIPayload(t *testing.T, page string) []byte {
	t.Helper()
	_, data, found := strings.Cut(page, "\nconst gameUI=")
	if !found {
		t.Fatal("missing Game UI runtime payload")
	}
	var payload json.RawMessage
	if err := json.NewDecoder(strings.NewReader(data)).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	return payload
}

func TestGameReleaseHTMLUsesCorePayloadAndAuthoredBranding(t *testing.T) {
	a := &studio{files: os.DirFS("../../web")}
	for _, version := range []int{1, 2, 3, 8, 10, 11, 13} {
		t.Run(fmt.Sprint(version), func(t *testing.T) {
			p := releaseProjectFixture(t, version)
			p.Release = releaseSettingsFixture()
			p.Release.Title = `출시 <& "게임"> </script>`
			p.Release.Icon = &gamerelease.Icon{PNG: base64.StdEncoding.EncodeToString(gameUITestPNG(t, 256, 256))}
			before, err := p.portable()
			if err != nil {
				t.Fatal(err)
			}
			page, err := a.exportGame(p)
			if err != nil {
				t.Fatal(err)
			}
			raw := htmlReleasePayload(t, page)
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(raw, &fields); err != nil {
				t.Fatal(err)
			}
			if fields["release"] != nil || fields["project"] != nil || fields["levels"] == nil || bytes.Contains(raw, []byte("windowPreset")) || bytes.Contains(raw, []byte("windowMode")) || bytes.Contains(raw, []byte("graphicsQuality")) {
				t.Fatal("saved-file wrapper leaked into HTML runtime")
			}
			core, err := parseProject(raw)
			wantVersion := max(version, 3)
			if wantVersion == 11 {
				wantVersion = 10 // Prefab authoring is compiled for the HTML runtime.
			}
			if err != nil || core.Release != nil || core.Version != wantVersion || core.Name != p.Release.Title {
				t.Fatal("HTML core identity/version changed", core.Version, core.Name, err)
			}
			if core.StartLevelID != p.StartLevelID || len(core.Levels) != len(p.Levels) || core.Levels[0].Scene.Name != p.Levels[0].Scene.Name {
				t.Fatal("branding changed level identity")
			}
			if !strings.Contains(page, "<title>"+html.EscapeString(p.Release.Title)+" · VIBEREAL</title>") || strings.Contains(string(raw), "</script>") {
				t.Fatal("release title was missing or not escaped")
			}
			icon := `<link rel="icon" type="image/png" href="data:image/png;base64,` + p.Release.Icon.PNG + `">`
			if strings.Count(page, icon) != 1 || strings.Contains(string(raw), p.Release.Icon.PNG) || strings.Contains(page, "@@GAME_ICON@@") {
				t.Fatal("favicon missing or bundled into runtime data")
			}
			if strings.Contains(page, "@@PLAYER_CONTROLS@@") || !strings.Contains(page, "조작 설정") || !strings.Contains(page, "player-input:v2:") || !strings.Contains(page, "bind-jump") || !strings.Contains(page, "bind-restart") || !strings.Contains(page, "setGamepadInput") || !strings.Contains(page, "gamepadconnected") || !strings.Contains(page, "gamepaddisconnected") || !strings.Contains(page, "gamepad-vibration") || !strings.Contains(page, "gamepad-deadzone") || !strings.Contains(page, `id="player-camera-mode"`) || !strings.Contains(page, `id="reset-camera-mode"`) || !strings.Contains(page, "defaultCameraMode:scene.defaultPlayerCameraMode") || !strings.Contains(page, "cameraMode:inputSettings.cameraMode") || !strings.Contains(page, "playerCameraSettings:true") || !strings.Contains(page, "inputSettings.mount(game.setInputBindings,game.setGamepadInput,game.setCameraMode)") {
				t.Fatal("HTML player keyboard/gamepad input settings were not embedded")
			}
			after, _ := p.portable()
			if !bytes.Equal(before, after) || p.Version != version {
				t.Fatal("export changed authoring source")
			}
		})
	}
}

func TestHTMLGameUsesAuthoredProjectCameraDefault(t *testing.T) {
	project := browserMultiLevelFixture(t)
	project.DefaultCameraMode = "topDown"
	if err := project.validate(); err != nil {
		t.Fatal("invalid authored camera project:", err)
	}
	page, err := (&studio{files: os.DirFS("../../web")}).exportGame(project)
	if err != nil {
		t.Fatal("export authored camera project:", err)
	}
	var payload struct {
		Version           int    `json:"version"`
		DefaultCameraMode string `json:"defaultPlayerCameraMode"`
	}
	if err := json.Unmarshal(htmlReleasePayload(t, page), &payload); err != nil {
		t.Fatal("decode HTML camera payload:", err)
	}
	if payload.Version != 13 || payload.DefaultCameraMode != "topDown" {
		t.Fatalf("HTML payload lost the authored default or runtime downgrade: %+v", payload)
	}
	if !strings.Contains(page, "defaultCameraMode:scene.defaultPlayerCameraMode") || !strings.Contains(page, `id="reset-camera-mode"`) {
		t.Fatal("HTML player does not initialize from and offer reset to the authored default")
	}
}

func TestGameReleaseHTMLDefaultsAndInheritedTitle(t *testing.T) {
	a := &studio{files: os.DirFS("../../web")}
	p := releaseProjectFixture(t, 3)
	for _, release := range []*gamerelease.Settings{nil, {Version: 1, VersionString: "1.0.0", Build: 1}, {Version: 1, VersionString: "3.2.1", Build: 4}} {
		p.Release = release
		page, err := a.exportGame(p)
		if err != nil {
			t.Fatal(err)
		}
		core, err := parseProject(htmlReleasePayload(t, page))
		if err != nil || core.Name != p.Name || core.Version != 3 || core.Release != nil || strings.Contains(page, `rel="icon"`) || strings.Contains(page, "@@GAME_ICON@@") {
			t.Fatal("default/inherited HTML identity", err)
		}
		if strings.Contains(page, "@@PLAYER_CONTROLS@@") || !strings.Contains(page, "inputSettings.mount(game.setInputBindings,game.setGamepadInput,game.setCameraMode)") || !strings.Contains(page, "gamepad-vibration") || !strings.Contains(page, "gamepad-deadzone") || !strings.Contains(page, `id="player-camera-mode"`) || !strings.Contains(page, `id="reset-camera-mode"`) {
			t.Fatal("default HTML export omitted the standalone keyboard/gamepad control settings")
		}
	}
	p.Name = " old project "
	p.Release = releaseSettingsFixture()
	p.Release.Title = ""
	if _, err := a.exportGame(p); err == nil {
		t.Fatal("invalid inherited release title accepted")
	}
	p.Release.Title = "Valid release"
	if _, err := a.exportGame(p); err != nil || p.Name != " old project " {
		t.Fatal("explicit title cannot fix inherited name without changing source", err)
	}
}

func TestGameReleaseHTMLKeepsPortableTexturedMeshAndImageDependency(t *testing.T) {
	mesh, image := texturedMeshAssetFixture(t)
	project := baseColorProjectFixture(t, gameProjectBaseColorAssetsVersion)
	project.Assets = []Asset{mesh, image, imageAssetFixture(t, "unused", "unused_image", gameUITestPNG(t, 1, 1))}
	project.Identity = saveIdentityFixture(t)
	project.Levels[0].Scene.Objects = append(project.Levels[0].Scene.Objects, Object{
		ID: "textured_rock", Name: "텍스처 바위", Type: "rock", Scale: 1, AssetID: mesh.ID,
	})
	if err := project.validate(); err != nil {
		t.Fatal("valid textured release project rejected:", err)
	}

	page, err := (&studio{files: os.DirFS("../../web")}).exportGame(project)
	if err != nil {
		t.Fatal("export textured project to standalone HTML:", err)
	}
	var payload struct {
		Version  int             `json:"version"`
		Identity json.RawMessage `json:"identity"`
		Assets   []struct {
			ID               string `json:"id"`
			Kind             string `json:"kind"`
			PNG              string `json:"png"`
			BaseColorImageID string `json:"baseColorImageId"`
		} `json:"assets"`
	}
	if err := json.Unmarshal(htmlReleasePayload(t, page), &payload); err != nil {
		t.Fatal("decode standalone runtime payload:", err)
	}
	if payload.Version != 13 {
		t.Fatalf("HTML runtime must use the compatible format-13 envelope, got %d", payload.Version)
	}
	if len(payload.Identity) == 0 {
		t.Fatal("format-21 textured export lost its enabled browser save identity")
	}
	if len(payload.Assets) != 2 || payload.Assets[0].ID != mesh.ID || payload.Assets[0].BaseColorImageID != image.ID || payload.Assets[1].ID != image.ID || payload.Assets[1].Kind != "image" || payload.Assets[1].PNG != image.PNG {
		t.Fatalf("standalone HTML omitted the mesh or its PNG dependency, or kept unused assets: %+v", payload.Assets)
	}
}

func TestGameReleaseHTMLRetainsBuiltinGameplayValidationAfterFormatDowngrade(t *testing.T) {
	project := baseColorProjectFixture(t, gameProjectBaseColorAssetsVersion)
	project.Levels[0].Scene.Objects = append(project.Levels[0].Scene.Objects, Object{
		ID: "exit_gate", Name: "출구", Type: "entity", Scale: 1,
		Components: &Components{Gameplay: &GameplayComponent{Role: "exit"}},
	})
	if err := project.validate(); err != nil {
		t.Fatal("valid format-21 gameplay role rejected:", err)
	}

	page, err := (&studio{files: os.DirFS("../../web")}).exportGame(project)
	if err != nil {
		t.Fatal("export format-21 gameplay project to standalone HTML:", err)
	}
	var payload struct {
		Version                 int `json:"version"`
		AuthoringProjectVersion int `json:"authoringProjectVersion"`
	}
	if err := json.Unmarshal(htmlReleasePayload(t, page), &payload); err != nil {
		t.Fatal("decode standalone runtime payload:", err)
	}
	if payload.Version != 13 || payload.AuthoringProjectVersion != gameComponentTypesVersion {
		t.Fatalf("HTML must retain format-13 runtime with format-17 gameplay validation, got runtime=%d authoring=%d", payload.Version, payload.AuthoringProjectVersion)
	}
}

func TestGameReleaseHTMLPreservesHingeAuthoringVersionForLifecycleWorker(t *testing.T) {
	project := baseColorProjectFixture(t, gameProjectHingeVersion)
	project.Levels[0].Scene.Objects = append(project.Levels[0].Scene.Objects,
		Object{ID: "door", Name: "문", Type: "entity", Scale: 1, Components: &Components{
			Render:   &RenderComponent{Shape: "box"},
			Collider: &ColliderComponent{Kind: "dynamic", Shape: "box", Mass: 1, Friction: .5, Size: Vector3{1, 1, 1}, Offset: Vector3{0, .5, 0}},
			Hinge:    &HingeComponent{ConnectedTo: "frame", Axis: Vector3{0, 1, 0}, ConnectedAxis: Vector3{0, 1, 0}, LowerLimit: -35, UpperLimit: 80, MaxForce: 2000},
		}},
		Object{ID: "frame", Name: "틀", Type: "entity", Scale: 1, Components: &Components{
			Render:   &RenderComponent{Shape: "box"},
			Collider: &ColliderComponent{Kind: "static", Shape: "box", Mass: 1, Friction: .5, Size: Vector3{1, 1, 1}, Offset: Vector3{0, .5, 0}},
		}},
	)
	project.Levels[0].Scene.Logic = &GameplayLogic{Version: 7, Variables: []LogicVariable{{ID: "remembered-door", Name: "기억한 문", Scope: "level", Type: "actor", Initial: json.RawMessage(`null`)}}, Signals: []LogicSignal{}, Functions: []LogicFunction{}, Rules: []LogicRule{}}
	if err := project.validate(); err != nil {
		t.Fatal("valid format-37 hinge project rejected:", err)
	}

	page, err := (&studio{files: os.DirFS("../../web")}).exportGame(project)
	if err != nil {
		t.Fatal("export format-37 hinge project to standalone HTML:", err)
	}
	var payload struct {
		Version                 int  `json:"version"`
		AuthoringProjectVersion int  `json:"authoringProjectVersion"`
		ActorReferencesEnabled  bool `json:"actorReferencesEnabled"`
	}
	if err := json.Unmarshal(htmlReleasePayload(t, page), &payload); err != nil {
		t.Fatal("decode standalone hinge runtime payload:", err)
	}
	if payload.Version != 13 || payload.AuthoringProjectVersion != gameProjectHingeVersion || !payload.ActorReferencesEnabled {
		t.Fatalf("HTML must preserve format-37 validation for the actor-session worker, got runtime=%d authoring=%d actors=%t", payload.Version, payload.AuthoringProjectVersion, payload.ActorReferencesEnabled)
	}
}

func TestHTMLRuntimeAssetFormatsDoNotSilentlyDropUnsupportedFeatures(t *testing.T) {
	project := baseColorProjectFixture(t, gameProjectBaseColorAssetsVersion)
	project.ComponentTypes = []ComponentTypeDefinition{{}}
	if err := project.checkHTMLGameRuntime(); err == nil || !strings.Contains(err.Error(), "사용자 정의 컴포넌트") {
		t.Fatalf("HTML runtime silently accepted custom component types: %v", err)
	}
	project.ComponentTypes = nil
	project.Version = gameProjectAudioAssetsVersion
	if err := project.checkHTMLGameRuntime(); err != nil {
		t.Fatalf("HTML runtime rejected the now-supported WAV project format: %v", err)
	}
}

func TestGameReleaseHTMLExportsReferencedWAVAudio(t *testing.T) {
	project := baseColorProjectFixture(t, gameProjectBaseColorAssetsVersion)
	project.Version = gameProjectAudioAssetsVersion
	wav := projectWAVFixture(8000, 1, 8, bytes.Repeat([]byte{128}, 800))
	project.Assets = []Asset{
		audioAssetFixture("audio_tone", "시작 효과음", wav),
		audioAssetFixture("audio_rule", "규칙 효과음", wav),
		audioAssetFixture("audio_ui", "버튼 효과음", wav),
		audioAssetFixture("audio_unused", "사용하지 않는 음원", wav),
	}
	project.UI = cloneGameUI(gameUITestProject(t).UI)
	project.UI.Version = gameUIActionsVersion
	project.UI.Screens = project.UI.Screens[:1]
	for i := range project.UI.Screens {
		project.UI.Screens[i].Levels = []string{}
	}
	uiActionButton(t, &project.UI.Screens[0]).OnClick = &GameUIOnClick{Kind: "actions", Actions: []LogicAction{{Type: "playAudio", AudioAssetID: "audio_ui", Bus: "effects"}}}
	project.Levels[0].Scene.Version = 12
	project.Levels[0].Scene.Logic = &GameplayLogic{
		Version: 17, Variables: []LogicVariable{}, Signals: []LogicSignal{}, Functions: []LogicFunction{{
			ID: "audio_helper", Name: "보조 함수", Parameters: []LogicParameter{}, Locals: []LogicLocal{}, ReturnType: "void",
			Actions: []LogicAction{{Type: "playAudio", AudioAssetID: "audio_tone", Loop: true}},
		}}, StateMachines: []LogicStateMachine{}, Rules: []LogicRule{{
			ID: "start_audio", Name: "시작 효과음", Event: LogicEvent{Type: "start"},
			Conditions: []LogicCondition{}, Actions: []LogicAction{{Type: "playAudio", AudioAssetID: "audio_rule", Loop: true}},
		}},
	}
	if err := project.validate(); err != nil {
		t.Fatal("valid format-23 WAV project rejected:", err)
	}

	page, err := (&studio{files: os.DirFS("../../web")}).exportGame(project)
	if err != nil {
		t.Fatal("export WAV gameplay project to standalone HTML:", err)
	}
	var payload struct {
		Version                 int     `json:"version"`
		AuthoringProjectVersion int     `json:"authoringProjectVersion"`
		Assets                  []Asset `json:"assets"`
	}
	if err := json.Unmarshal(htmlReleasePayload(t, page), &payload); err != nil {
		t.Fatal("decode WAV runtime payload:", err)
	}
	if payload.Version != 13 || payload.AuthoringProjectVersion != 17 {
		t.Fatalf("HTML WAV game must keep the format-13 worker and format-17 authoring gate: %+v", payload)
	}
	if len(payload.Assets) != 3 || payload.Assets[0].ID != "audio_tone" || payload.Assets[1].ID != "audio_rule" || payload.Assets[2].ID != "audio_ui" || payload.Assets[0].AudioWAV != base64.StdEncoding.EncodeToString(wav) || payload.Assets[1].AudioWAV != base64.StdEncoding.EncodeToString(wav) || payload.Assets[2].AudioWAV != base64.StdEncoding.EncodeToString(wav) {
		t.Fatalf("HTML export must include WAVs referenced by rules, local functions, and Game UI, and omit unused bytes: %+v", payload.Assets)
	}
	for _, marker := range []string{"VibeRuntimeAudio.create", "asset?.audioWav==='string'", "globalThis.VibeAudioAssets = {", "audio-hint", "WAV 오디오를 켜려면", "audioEvents"} {
		if !strings.Contains(page, marker) {
			t.Fatalf("standalone WAV player is missing %q", marker)
		}
	}
	if strings.Contains(page, "@@RUNTIME_AUDIO@@") {
		t.Fatal("standalone export left its audio runtime template marker unresolved")
	}
	if got := strings.Count(page, "globalThis.VibeAudioAssets = {"); got != 2 {
		t.Fatalf("standalone player and worker must both load the WAV parser before scene validation, got %d copies", got)
	}
}

func TestUsedInLevelTracksAudioFromAllLogicContainers(t *testing.T) {
	used := make(map[string]bool)
	usedInLevel(used, Scene{Logic: &GameplayLogic{
		Rules:     []LogicRule{{Actions: []LogicAction{{Type: "playAudio", AudioAssetID: "audio_rule"}}}},
		Functions: []LogicFunction{{Actions: []LogicAction{{Type: "playAudio", AudioAssetID: "audio_function"}}}},
		StateMachines: []LogicStateMachine{{
			States:      []LogicState{{OnEnter: []LogicAction{{Type: "playAudio", AudioAssetID: "audio_enter"}}, OnExit: []LogicAction{{Type: "playAudio", AudioAssetID: "audio_exit"}}}},
			Transitions: []LogicStateTransition{{Actions: []LogicAction{{Type: "playAudio", AudioAssetID: "audio_transition"}}}},
		}},
	}})
	for _, id := range []string{"audio_rule", "audio_function", "audio_enter", "audio_exit", "audio_transition"} {
		if !used[id] {
			t.Errorf("level runtime dependency scan omitted %s", id)
		}
	}
}

func TestGameReleaseHTMLRetainsUnsupportedFormat12Guard(t *testing.T) {
	a := &studio{files: os.DirFS("../../web")}
	for _, custom := range []bool{false, true} {
		p := releaseProjectFixture(t, 12)
		if custom {
			p.Release = releaseSettingsFixture()
		}
		for _, export := range []func(GameProject) (string, error){a.exportGame, a.gameProjectHTML} {
			if result, err := export(p); err == nil || result != "" {
				t.Fatal("release metadata bypassed HTML support guard", custom)
			}
		}
	}
}

func TestGameReleaseHTMLFormat13CoreAndFeatureGates(t *testing.T) {
	a := &studio{files: os.DirFS("../../web")}
	data, err := os.ReadFile("../../examples/Generic-Health-Inventory.vibereal.json")
	if err != nil {
		t.Fatal(err)
	}
	var sampleProject GameProject
	if err := json.Unmarshal(data, &sampleProject); err != nil {
		t.Fatal(err)
	}
	sampleProject.UI = nil
	page, err := a.exportGame(sampleProject)
	if err != nil {
		t.Fatal("format13 multi-level core export failed", err)
	}
	core, err := parseProject(htmlReleasePayload(t, page))
	if err != nil || core.Version != 13 || core.UI != nil || len(core.Levels) != 2 || core.ProjectFunctions == nil {
		t.Fatal("format13 HTML payload lost the supported core contract", core.Version, err)
	}
	if !strings.Contains(page, "VibeRuntimePrograms.validate") || strings.Contains(page, "@@RUNTIME_PROGRAMS@@") {
		t.Fatal("format13 standalone worker omitted compiled behavior support")
	}

	withUI := sampleProject
	if err := json.Unmarshal(data, &withUI); err != nil {
		t.Fatal(err)
	}
	withUIPage, err := a.exportGame(withUI)
	if err != nil {
		t.Fatal("the complete GAME-03 sample must export with Game UI", err)
	}
	var sampleUI struct {
		UI         GameUI                     `json:"ui"`
		ImageSizes map[string]gameUIImageInfo `json:"imageSizes"`
	}
	if err := json.Unmarshal(htmlGameUIPayload(t, withUIPage), &sampleUI); err != nil || sampleUI.UI.Version != 5 || len(sampleUI.UI.Screens) < 5 {
		t.Fatal("the full GAME-03 dialogue, branch and HUD catalog must be present in HTML", len(sampleUI.UI.Screens), err)
	}
	if strings.Contains(string(htmlReleasePayload(t, withUIPage)), `"ui"`) {
		t.Fatal("the runtime UI catalog must not be duplicated in the world payload")
	}

	withLifecycle := sampleProject
	withLifecycle.ProjectFunctions = []LogicFunction{{ID: "return_actor", Name: "Return Actor", Parameters: []LogicParameter{{ID: "target", Name: "Target", Type: "actor"}}, Locals: []LogicLocal{}, ReturnType: "actor", Actions: []LogicAction{{Type: "return", Value: json.RawMessage(`{"kind":"parameter","parameter":"target"}`)}}}}
	actorReferencePage, err := a.exportGame(withLifecycle)
	if err != nil || !strings.Contains(actorReferencePage, "VibeSimulationLifecycle.staticContext") {
		t.Fatal("HTML export must include the static actor reference runtime", err)
	}
	withDynamicActor := sampleProject
	withDynamicActor.ProjectFunctions = []LogicFunction{{ID: "remove_actor", Name: "Remove Actor", Parameters: []LogicParameter{{ID: "target", Name: "Target", Type: "actor"}}, Locals: []LogicLocal{}, ReturnType: "void", Actions: []LogicAction{{Type: "destroy", Target: json.RawMessage(`{"kind":"parameter","parameter":"target"}`)}}}}
	dynamicPage, err := a.exportGame(withDynamicActor)
	if err != nil || !strings.Contains(string(htmlReleasePayload(t, dynamicPage)), `"runtimeLevels"`) {
		t.Fatal("HTML export must compile a runtime for dynamic actor lifecycle actions", err)
	}
	withDynamicProgram := authoringProject()
	withDynamicProgram.Version = 13
	programPage, err := a.exportGame(withDynamicProgram)
	if err != nil || !strings.Contains(string(htmlReleasePayload(t, programPage)), `"programs":[{"id":"program_0"`) {
		t.Fatal("HTML export must include the compiled prefab spawn program", err)
	}
	withDynamicUIAction := gameUITestProject(t)
	withDynamicUIAction.UI.Version = gameUIActionsVersion
	for i := range withDynamicUIAction.Levels {
		withDynamicUIAction.Levels[i].Scene.Logic.Variables = append(withDynamicUIAction.Levels[i].Scene.Logic.Variables, LogicVariable{
			ID: "actorRefs", Name: "Actor References", Scope: "game", Type: "actor", Initial: json.RawMessage(`null`),
		})
	}
	uiActionButton(t, &withDynamicUIAction.UI.Screens[0]).OnClick = &GameUIOnClick{Kind: "actions", Actions: []LogicAction{{
		Type: "if", Condition: json.RawMessage(`true`), Then: []LogicAction{{Type: "destroy", Target: json.RawMessage(`{"kind":"variable","variable":"game:actorRefs"}`)}}, Else: []LogicAction{},
	}}}
	uiDynamicPage, err := a.exportGame(withDynamicUIAction)
	if err != nil || !strings.Contains(string(htmlReleasePayload(t, uiDynamicPage)), `"uiActions"`) {
		t.Fatal("HTML export must compile nested dynamic actor actions from Game UI buttons", err)
	}

	actorLeaf := LogicValueType{Kind: "actor"}
	recordLeaf := LogicValueType{Kind: "record", Fields: []LogicValueField{{Name: "owner", Type: actorLeaf}}}
	mapLeaf := LogicValueType{Kind: "map", Values: &recordLeaf}
	actorArray := &LogicTypeDescriptor{Version: logicTypeSchemaVersion, Root: LogicValueType{Kind: "array", Items: &mapLeaf}}
	var withCompositeActor GameProject
	if err := json.Unmarshal(data, &withCompositeActor); err != nil {
		t.Fatal(err)
	}
	withCompositeActor.UI = nil
	withCompositeActor.Levels[0].Scene.Logic.Variables = append(withCompositeActor.Levels[0].Scene.Logic.Variables, LogicVariable{
		ID: "actorRefs", Name: "Actor References", Scope: "game", Type: "array", TypeSchema: actorArray, Initial: json.RawMessage(`[]`),
	})
	compositeHTML, err := a.exportGame(withCompositeActor)
	if err != nil || !strings.Contains(string(htmlReleasePayload(t, compositeHTML)), `"actorReferencesEnabled":true`) {
		t.Fatal("HTML export must include the static actor runtime for actor leaves nested in composite scene types", err)
	}

	var withCompositeFunction GameProject
	if err := json.Unmarshal(data, &withCompositeFunction); err != nil {
		t.Fatal(err)
	}
	withCompositeFunction.UI = nil
	withCompositeFunction.ProjectFunctions = []LogicFunction{{ID: "actor_list", Name: "Actor List", Parameters: []LogicParameter{{ID: "actors", Name: "Actors", Type: "array", TypeSchema: actorArray}}, Locals: []LogicLocal{}, ReturnType: "void", Actions: []LogicAction{{Type: "message", Text: json.RawMessage(`"Actor references remain available in HTML."`)}}}}
	if _, err := a.exportGame(withCompositeFunction); err != nil {
		t.Fatal("HTML export must accept actor leaves nested in project function types", err)
	}

	uiProject := gameUITestProject(t)
	uiProject.UI = cloneGameUI(uiProject.UI)
	uiProject.UI.Screens = uiProject.UI.Screens[1:] // A HUD-only catalog for an immediate gameplay visit.
	uiPage, err := a.exportGame(uiProject)
	if err != nil {
		t.Fatal("format13 HTML export rejected supported Game UI", err)
	}
	var exportedUI struct {
		UI         GameUI                     `json:"ui"`
		ImageSizes map[string]gameUIImageInfo `json:"imageSizes"`
	}
	if err := json.Unmarshal(htmlGameUIPayload(t, uiPage), &exportedUI); err != nil {
		t.Fatal("exported UI config is invalid", err)
	}
	corePayload := htmlReleasePayload(t, uiPage)
	if exportedUI.UI.Version != uiProject.UI.Version || exportedUI.ImageSizes["logo"].Width != 2 || strings.Contains(string(corePayload), `"ui"`) {
		t.Fatal("Game UI and validated image dimensions must be embedded once beside the core payload")
	}
	if !strings.Contains(uiPage, "VibeGameUIRuntime.create") || !strings.Contains(uiPage, "VibeGameUIPlayer.create") || strings.Contains(uiPage, "@@GAME_UI") {
		t.Fatal("standalone HTML must embed the runtime, renderer, and resolved UI catalog")
	}

	titleUI := gameUITestProject(t)
	titleUI.UI.Version = 2
	titleUI.UI.Screens[0].Nodes[3].OnClick = &GameUIOnClick{Kind: "intent", Intent: "newGame"}
	titleUI.UI.Screens[1].Nodes[3].OnClick = &GameUIOnClick{Kind: "intent", Intent: "returnToTitle"}
	titlePage, err := a.exportGame(titleUI)
	if err != nil {
		t.Fatal("HTML export must support title, new-game and return-to-title flows", err)
	}
	var titleCatalog struct {
		UI GameUI `json:"ui"`
	}
	if err := json.Unmarshal(htmlGameUIPayload(t, titlePage), &titleCatalog); err != nil || len(titleCatalog.UI.Screens) != 2 || titleCatalog.UI.Screens[0].Role != "title" {
		t.Fatal("HTML export lost the title and gameplay screens", err)
	}
	missingStartTitle := titleUI
	missingStartTitle.UI = cloneGameUI(titleUI.UI)
	missingStartTitle.UI.Screens = missingStartTitle.UI.Screens[1:]
	if _, err := a.exportGame(missingStartTitle); err == nil || err.Error() != htmlFormat13GameUITitleUnavailable {
		t.Fatal("HTML export must reject new-game/title-return intents without a start-level title", err)
	}
}

func TestGameReleaseHTMLCompilesDynamicActorLifecycleFromPrefabOverrides(t *testing.T) {
	p := prefabCoreProject(t)
	p.Version = 13
	p.Prefabs[0].Logic.Version = 7
	for i := range p.Levels {
		p.Levels[i].Scene.Version = 12
		p.Levels[i].Scene.Logic.Version = 7
	}
	p.PrefabInstances[0].Overrides = []PrefabOverride{{
		Kind: "rule", SourceID: "pulse", Path: []string{"actions"},
		Value: json.RawMessage(`[{"type":"destroy","target":null}]`),
	}}
	a := &studio{files: os.DirFS("../../web")}
	page, err := a.exportGame(p)
	if err != nil || !strings.Contains(string(htmlReleasePayload(t, page)), `"runtimeLevels"`) {
		t.Fatal("HTML export must compile dynamic actor actions introduced by a placed prefab override", err)
	}
}

func TestGameReleaseHTMLPortalProgressIdentity(t *testing.T) {
	a := &studio{files: os.DirFS("../../web")}
	p := releaseProjectFixture(t, 13)
	id, err := gameidentity.Parse("123e4567-e89b-42d3-a456-426614174000")
	if err != nil {
		t.Fatal(err)
	}
	p.Identity = &gameidentity.Settings{Version: gameidentity.SettingsVersion, GameID: id, DataVersion: 1, SaveEnabled: true}
	page, err := a.exportGame(p)
	if err != nil {
		t.Fatal("format13 with browser progress identity was rejected", err)
	}
	if !strings.Contains(page, "VibeHTMLProgress.create(scene.identity)") || !strings.Contains(page, "VibeHTMLSavegame.create(scene.identity,scene.savegameBasis.identity.contentHash)") ||
		!strings.Contains(page, `"gameId":"123e4567-e89b-42d3-a456-426614174000"`) || strings.Contains(page, "@@HTML_PROGRESS@@") || strings.Contains(page, "@@HTML_SAVEGAME@@") ||
		strings.Contains(page, "@@CHECKPOINT_CODEC@@") || strings.Contains(page, "@@CHECKPOINT_IDENTITY@@") || strings.Contains(page, "@@CHECKPOINT_BUNDLE@@") {
		t.Fatal("browser progress/checkpoint storage, worker scripts, or stable game identity are missing from the HTML export")
	}
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(htmlReleasePayload(t, page), &payload); err != nil || payload["project"] != nil || payload["levels"] == nil || payload["identity"] == nil || payload["savegameBasis"] == nil || payload["runtimeLevels"] == nil {
		t.Fatal("the HTML runtime must receive a flat core project with identity, checkpoint basis, and its compiled runtime catalog", err)
	}
	var basis savegameBasisInputs
	var runtimeLevels map[string]htmlRuntimeLevel
	if err := json.Unmarshal(payload["savegameBasis"], &basis); err != nil {
		t.Fatal("decode browser checkpoint basis:", err)
	}
	if err := json.Unmarshal(payload["runtimeLevels"], &runtimeLevels); err != nil {
		t.Fatal("decode browser runtime catalog:", err)
	}
	if len(basis.Identity.Levels) != 1 {
		t.Fatalf("checkpoint identity levels = %d, want one", len(basis.Identity.Levels))
	}
	level := basis.Identity.Levels[0]
	runtime, ok := runtimeLevels[level.LevelID]
	if !ok || len(runtime.Behavior) == 0 || len(runtime.Prototypes) != len(level.Prototypes) {
		t.Fatal("static save-enabled HTML level did not stage the same checkpointable prototype catalog as its basis")
	}

	unsupported := releaseProjectFixture(t, 12)
	unsupported.Identity = p.Identity
	if err := unsupported.checkHTMLSavegameRuntime(); err == nil || !strings.Contains(err.Error(), "형식 13") {
		t.Fatal("browser progress must remain unavailable outside format13", err)
	}

	withMigration := *p.Identity
	withMigration.Version = gameidentity.MigrationSettingsVersion
	withMigration.Migrations = &gameidentity.MigrationPlan{}
	p.Identity = &withMigration
	if _, err := a.exportGame(p); err == nil || !strings.Contains(err.Error(), "변환표") {
		t.Fatal("browser progress must not silently ignore configured data migrations", err)
	}
}

func TestWriteGameUISampleHTMLForBrowser(t *testing.T) {
	output := os.Getenv("VIBEREAL_BROWSER_HTML_OUT")
	if output == "" {
		t.Skip("set VIBEREAL_BROWSER_HTML_OUT to export the production GAME-03 HTML fixture")
	}
	data, err := os.ReadFile("../../examples/Generic-Health-Inventory.vibereal.json")
	if err != nil {
		t.Fatal(err)
	}
	var project GameProject
	if err := json.Unmarshal(data, &project); err != nil {
		t.Fatal(err)
	}
	if project.UI == nil {
		t.Fatal("HTML language sample needs the authored Game UI")
	}
	project.UI.Version = 6
	var translated *GameUINode
	var hud *GameUIScreen
	for screenIndex := range project.UI.Screens {
		screen := &project.UI.Screens[screenIndex]
		if screen.Role == "hud" {
			hud = screen
		}
		if screen.Role == "title" {
			for nodeIndex := range screen.Nodes {
				node := &screen.Nodes[nodeIndex]
				if node.ID == "new_game" {
					translated = node
				}
			}
		}
	}
	if translated == nil || translated.Text == nil || hud == nil {
		t.Fatal("HTML language sample needs its title New Game button and HUD")
	}
	translated.Translations = GameUITranslations{"en": "New Game"}
	taskListSchema := LogicTypeDescriptor{Version: 1, Root: LogicValueType{Kind: "array", Items: &LogicValueType{Kind: "string"}}}
	rowScoreSchema := LogicTypeDescriptor{Version: 1, Root: LogicValueType{Kind: "array", Items: &LogicValueType{Kind: "number"}}}
	rowScoresSchema := LogicTypeDescriptor{Version: 1, Root: LogicValueType{Kind: "map", Values: &LogicValueType{Kind: "array", Items: &LogicValueType{Kind: "array", Items: &LogicValueType{Kind: "number"}}}}}
	for levelIndex := range project.Levels {
		logic := project.Levels[levelIndex].Scene.Logic
		logic.Variables = append(logic.Variables,
			LogicVariable{ID: "browserActionTasks", Name: "Browser action tasks", Scope: "game", Type: "array", TypeSchema: &taskListSchema, Initial: json.RawMessage(`["key","return","reward"]`)},
			LogicVariable{ID: "browserActionRows", Name: "Browser action rows", Scope: "game", Type: "map", TypeSchema: &rowScoresSchema, Initial: json.RawMessage(`{"selected":[[17,29],[31,43]]}`)},
			LogicVariable{ID: "browserActionEntityRows", Name: "Browser action entity rows", Scope: "entity", Owner: "hero", Type: "map", TypeSchema: &rowScoresSchema, Initial: json.RawMessage(`{"selected":[[37,49],[41,53]]}`)},
			LogicVariable{ID: "browserActionTaskCount", Name: "Browser action task count", Scope: "game", Type: "number", Initial: json.RawMessage(`0`)},
			LogicVariable{ID: "browserActionRowScore", Name: "Browser action row score", Scope: "game", Type: "number", Initial: json.RawMessage(`0`)},
			LogicVariable{ID: "browserActionFlag", Name: "Browser action flag", Scope: "game", Type: "boolean", Initial: json.RawMessage(`false`)},
			LogicVariable{ID: "browserActionLevelReady", Name: "Browser action level ready", Scope: "level", Type: "boolean", Initial: json.RawMessage(`true`)},
			LogicVariable{ID: "browserActionLabel", Name: "Browser action label", Scope: "game", Type: "string", Initial: json.RawMessage(`"기본"`)},
			LogicVariable{ID: "browserActionActorName", Name: "Browser action actor name", Scope: "game", Type: "string", Initial: json.RawMessage(`"아직 선택하지 않음"`)},
			LogicVariable{ID: "browserActionSignalCount", Name: "Browser action signal count", Scope: "game", Type: "number", Initial: json.RawMessage(`0`)},
			LogicVariable{ID: "browserActionSignalFlag", Name: "Browser action signal flag", Scope: "game", Type: "boolean", Initial: json.RawMessage(`false`)},
			LogicVariable{ID: "browserActionSignalLabel", Name: "Browser action signal label", Scope: "game", Type: "string", Initial: json.RawMessage(`"기본"`)},
		)
		logic.Signals = append(logic.Signals, LogicSignal{Name: "buttonNotice", Type: "number"}, LogicSignal{Name: "buttonFlag", Type: "boolean"}, LogicSignal{Name: "buttonText", Type: "string"})
		logic.Rules = append(logic.Rules,
			LogicRule{ID: "browser-ui-signal", Name: "Browser UI signal", Event: LogicEvent{Type: "signal", Name: "buttonNotice"}, Conditions: []LogicCondition{}, Once: false,
				Actions: []LogicAction{{Type: "add", Variable: "game:browserActionSignalCount", Value: json.RawMessage(`{"kind":"event","field":"payload"}`)}},
			},
			LogicRule{ID: "browser-ui-flag", Name: "Browser UI flag", Event: LogicEvent{Type: "signal", Name: "buttonFlag"}, Conditions: []LogicCondition{}, Once: false,
				Actions: []LogicAction{{Type: "set", Variable: "game:browserActionSignalFlag", Value: json.RawMessage(`{"kind":"event","field":"payload"}`)}},
			},
			LogicRule{ID: "browser-ui-text", Name: "Browser UI text", Event: LogicEvent{Type: "signal", Name: "buttonText"}, Conditions: []LogicCondition{}, Once: false,
				Actions: []LogicAction{{Type: "set", Variable: "game:browserActionSignalLabel", Value: json.RawMessage(`{"kind":"event","field":"payload"}`)}},
			},
		)
	}
	project.ProjectFunctions = append(project.ProjectFunctions, LogicFunction{
		ID: "browser_bonus", Name: "Browser bonus",
		Parameters: []LogicParameter{{ID: "amount", Name: "Bonus amount", Type: "number"}, {ID: "enabled", Name: "Enabled", Type: "boolean"}, {ID: "label", Name: "Bonus label", Type: "string"}},
		Locals:     []LogicLocal{}, ReturnType: "number",
		Actions: []LogicAction{{Type: "if", Condition: json.RawMessage(`{"kind":"parameter","parameter":"enabled"}`), Then: []LogicAction{
			{Type: "return", Value: json.RawMessage(`{"kind":"operation","op":"add","args":[{"kind":"parameter","parameter":"amount"},2]}`)},
		}, Else: []LogicAction{{Type: "return", Value: json.RawMessage(`0`)}}}},
	})
	project.ProjectFunctions = append(project.ProjectFunctions, LogicFunction{
		ID: "browser_echo", Name: "Browser echo",
		Parameters: []LogicParameter{{ID: "enabled", Name: "Enabled", Type: "boolean"}, {ID: "label", Name: "Label", Type: "string"}},
		Locals:     []LogicLocal{}, ReturnType: "string",
		Actions: []LogicAction{{Type: "if", Condition: json.RawMessage(`{"kind":"parameter","parameter":"enabled"}`), Then: []LogicAction{{Type: "return", Value: json.RawMessage(`{"kind":"parameter","parameter":"label"}`)}}, Else: []LogicAction{{Type: "return", Value: json.RawMessage(`"비활성"`)}}}},
	})
	requiresCollision := true
	project.ProjectFunctions = append(project.ProjectFunctions, LogicFunction{
		ID: "browser_actor_name", Name: "Browser actor name",
		Parameters: []LogicParameter{{ID: "target", Name: "Target actor", Type: "actor", RequiresCollision: &requiresCollision, Requires: []string{"render"}}},
		Locals:     []LogicLocal{}, ReturnType: "string",
		Actions: []LogicAction{{Type: "return", Value: json.RawMessage(`{"kind":"property","property":"actor.name","target":{"kind":"parameter","parameter":"target"}}`)}},
	})
	project.ProjectFunctions = append(project.ProjectFunctions, LogicFunction{
		ID: "browser_task_count", Name: "Browser task count",
		Parameters: []LogicParameter{{ID: "tasks", Name: "Tasks", Type: "array", TypeSchema: &taskListSchema}},
		Locals:     []LogicLocal{}, ReturnType: "number",
		Actions: []LogicAction{{Type: "return", Value: json.RawMessage(`{"kind":"operation","op":"length","args":[{"kind":"parameter","parameter":"tasks"}]}`)}},
	})
	project.ProjectFunctions = append(project.ProjectFunctions, LogicFunction{
		ID: "browser_row_score", Name: "Browser row score",
		Parameters: []LogicParameter{{ID: "row", Name: "Row", Type: "array", TypeSchema: &rowScoreSchema}},
		Locals:     []LogicLocal{}, ReturnType: "number",
		Actions: []LogicAction{{Type: "return", Value: json.RawMessage(`{"kind":"operation","op":"get","args":[{"kind":"parameter","parameter":"row"},1]}`)}},
	})
	label, buttonText, flagLabel, setFlagText, toggleFlagText, actionLabel, setLabelText, signalCountLabel, signalFlagLabel, signalTextLabel, functionButtonText, actorNameLabel, compositeCountLabel, rowScoreLabel := "Coins", "+1", "Flag", "Set true", "Toggle", "Label", "Set text", "Signal count", "Signal flag", "Signal text", "Call function", "Actor name", "Task count", "Selected row score"
	fontSize := 20
	noWrap := false
	hud.Nodes = append(hud.Nodes,
		GameUINode{ID: "browser_action_score", Name: "코인 표시", Type: "text", Parent: hud.Root,
			Rect: GameUIRect{Position: GameUIVec2{900, 32}, Size: GameUIVec2{180, 44}}, Visible: true, Enabled: true, HitTest: "none",
			Text: &label, FontSize: &fontSize, Color: "#ffffffff", Align: "left", Wrap: &noWrap,
			Bindings: &GameUIBindings{Text: &GameUIBinding{Variable: "game:coins", Type: "number", Fallback: json.RawMessage(`0`)}}},
		GameUINode{ID: "browser_action_add", Name: "코인 추가", Type: "button", Parent: hud.Root,
			Rect: GameUIRect{Position: GameUIVec2{900, 84}, Size: GameUIVec2{160, 44}}, Visible: true, Enabled: true, HitTest: "auto",
			Text: &buttonText, FontSize: &fontSize, Color: "#ffffffff", Align: "center", Wrap: &noWrap, Background: "#426b54ff",
			OnClick: &GameUIOnClick{Kind: "actions", Actions: []LogicAction{{Type: "add", Variable: "game:coins", Value: json.RawMessage(`1`)}}}},
		GameUINode{ID: "browser_action_sequence", Name: "순서 행동", Type: "button", Parent: hud.Root,
			Rect: GameUIRect{Position: GameUIVec2{900, 388}, Size: GameUIVec2{180, 44}}, Visible: true, Enabled: true, HitTest: "auto",
			Text: &buttonText, FontSize: &fontSize, Color: "#ffffffff", Align: "center", Wrap: &noWrap, Background: "#426b54ff",
			OnClick: &GameUIOnClick{Kind: "actions", Actions: []LogicAction{{Type: "set", Variable: "game:coins", Value: json.RawMessage(`5`)}, {Type: "add", Variable: "game:coins", Value: json.RawMessage(`2`)}, {Type: "emit", Name: "buttonNotice", Payload: json.RawMessage(`3`)}, {Type: "emit", Name: "buttonFlag", Payload: json.RawMessage(`true`)}, {Type: "emit", Name: "buttonText", Payload: json.RawMessage(`"완료"`)}}}},
		GameUINode{ID: "browser_action_signal_count", Name: "신호 받은 값", Type: "text", Parent: hud.Root,
			Rect: GameUIRect{Position: GameUIVec2{900, 432}, Size: GameUIVec2{180, 44}}, Visible: true, Enabled: true, HitTest: "none",
			Text: &signalCountLabel, FontSize: &fontSize, Color: "#ffffffff", Align: "left", Wrap: &noWrap,
			Bindings: &GameUIBindings{Text: &GameUIBinding{Variable: "game:browserActionSignalCount", Type: "number", Fallback: json.RawMessage(`0`)}}},
		GameUINode{ID: "browser_action_signal_flag", Name: "신호 불리언", Type: "text", Parent: hud.Root,
			Rect: GameUIRect{Position: GameUIVec2{900, 476}, Size: GameUIVec2{180, 44}}, Visible: true, Enabled: true, HitTest: "none",
			Text: &signalFlagLabel, FontSize: &fontSize, Color: "#ffffffff", Align: "left", Wrap: &noWrap,
			Bindings: &GameUIBindings{Text: &GameUIBinding{Variable: "game:browserActionSignalFlag", Type: "boolean", Fallback: json.RawMessage(`false`)}}},
		GameUINode{ID: "browser_action_signal_text", Name: "신호 문구", Type: "text", Parent: hud.Root,
			Rect: GameUIRect{Position: GameUIVec2{900, 520}, Size: GameUIVec2{180, 44}}, Visible: true, Enabled: true, HitTest: "none",
			Text: &signalTextLabel, FontSize: &fontSize, Color: "#ffffffff", Align: "left", Wrap: &noWrap,
			Bindings: &GameUIBindings{Text: &GameUIBinding{Variable: "game:browserActionSignalLabel", Type: "string", Fallback: json.RawMessage(`"기본"`)}}},
		GameUINode{ID: "browser_action_function", Name: "프로젝트 함수", Type: "button", Parent: hud.Root,
			Rect: GameUIRect{Position: GameUIVec2{900, 564}, Size: GameUIVec2{180, 44}}, Visible: true, Enabled: true, HitTest: "auto",
			Text: &functionButtonText, FontSize: &fontSize, Color: "#ffffffff", Align: "center", Wrap: &noWrap, Background: "#426b54ff",
			OnClick: &GameUIOnClick{Kind: "actions", Actions: []LogicAction{
				{Type: "call", Scope: "project", Function: "browser_bonus", Arguments: []LogicArgument{{Parameter: "amount", Value: json.RawMessage(`{"kind":"operation","op":"multiply","args":[{"kind":"operation","op":"add","args":[{"kind":"variable","variable":"game:coins"},1]},2]}`)}, {Parameter: "enabled", Value: json.RawMessage(`{"kind":"operation","op":"and","args":[{"kind":"variable","variable":"game:browserActionFlag"},{"kind":"variable","variable":"level:browserActionLevelReady"}]}`)}, {Parameter: "label", Value: json.RawMessage(`{"kind":"operation","op":"concat","args":[{"kind":"variable","variable":"game:browserActionSignalLabel"},"!"]}`)}}, Result: "game:coins"},
				{Type: "call", Scope: "project", Function: "browser_echo", Arguments: []LogicArgument{{Parameter: "enabled", Value: json.RawMessage(`{"kind":"variable","variable":"game:browserActionFlag"}`)}, {Parameter: "label", Value: json.RawMessage(`{"kind":"operation","op":"concat","args":[{"kind":"property","property":"actor.name","target":{"kind":"actor","actor":"hero"}},"!"]}`)}}, Result: "game:browserActionLabel"},
				{Type: "call", Scope: "project", Function: "browser_actor_name", Arguments: []LogicArgument{{Parameter: "target", Value: json.RawMessage(`{"kind":"actor","actor":"hero"}`)}}, Result: "game:browserActionActorName"},
				{Type: "call", Scope: "project", Function: "browser_task_count", Arguments: []LogicArgument{{Parameter: "tasks", Value: json.RawMessage(`{"kind":"variable","variable":"game:browserActionTasks"}`)}}, Result: "game:browserActionTaskCount"},
				{Type: "call", Scope: "project", Function: "browser_task_count", Arguments: []LogicArgument{{Parameter: "tasks", Value: json.RawMessage(`{"kind":"literal","value":["one","two","three","four"]}`)}}, Result: "game:browserActionTaskCount"},
				{Type: "call", Scope: "project", Function: "browser_row_score", Arguments: []LogicArgument{{Parameter: "row", Value: json.RawMessage(`{"kind":"operation","op":"get","args":[{"kind":"operation","op":"get","args":[{"kind":"variable","variable":"game:browserActionRows"},"selected"]},0]}`)}}, Result: "game:browserActionRowScore"},
				{Type: "call", Scope: "project", Function: "browser_row_score", Arguments: []LogicArgument{{Parameter: "row", Value: json.RawMessage(`{"kind":"operation","op":"get","args":[{"kind":"operation","op":"get","args":[{"kind":"variable","variable":"entity:hero:browserActionEntityRows"},"selected"]},0]}`)}}, Result: "game:browserActionRowScore"},
			}}},
		GameUINode{ID: "browser_action_row_score", Name: "복합 get 함수 인자", Type: "text", Parent: hud.Root,
			Rect: GameUIRect{Position: GameUIVec2{900, 608}, Size: GameUIVec2{200, 44}}, Visible: true, Enabled: true, HitTest: "none",
			Text: &rowScoreLabel, FontSize: &fontSize, Color: "#ffffffff", Align: "left", Wrap: &noWrap,
			Bindings: &GameUIBindings{Text: &GameUIBinding{Variable: "game:browserActionRowScore", Type: "number", Fallback: json.RawMessage(`0`)}}},
		GameUINode{ID: "browser_action_flag", Name: "불리언 표시", Type: "text", Parent: hud.Root,
			Rect: GameUIRect{Position: GameUIVec2{900, 140}, Size: GameUIVec2{180, 44}}, Visible: true, Enabled: true, HitTest: "none",
			Text: &flagLabel, FontSize: &fontSize, Color: "#ffffffff", Align: "left", Wrap: &noWrap,
			Bindings: &GameUIBindings{Text: &GameUIBinding{Variable: "game:browserActionFlag", Type: "boolean", Fallback: json.RawMessage(`false`)}}},
		GameUINode{ID: "browser_action_set_flag", Name: "참 설정", Type: "button", Parent: hud.Root,
			Rect: GameUIRect{Position: GameUIVec2{900, 184}, Size: GameUIVec2{160, 44}}, Visible: true, Enabled: true, HitTest: "auto",
			Text: &setFlagText, FontSize: &fontSize, Color: "#ffffffff", Align: "center", Wrap: &noWrap, Background: "#426b54ff",
			OnClick: &GameUIOnClick{Kind: "actions", Actions: []LogicAction{{Type: "set", Variable: "game:browserActionFlag", Value: json.RawMessage(`true`)}}}},
		GameUINode{ID: "browser_action_toggle_flag", Name: "불리언 반전", Type: "button", Parent: hud.Root,
			Rect: GameUIRect{Position: GameUIVec2{900, 236}, Size: GameUIVec2{160, 44}}, Visible: true, Enabled: true, HitTest: "auto",
			Text: &toggleFlagText, FontSize: &fontSize, Color: "#ffffffff", Align: "center", Wrap: &noWrap, Background: "#426b54ff",
			OnClick: &GameUIOnClick{Kind: "actions", Actions: []LogicAction{{Type: "toggle", Variable: "game:browserActionFlag"}}}},
		GameUINode{ID: "browser_action_label", Name: "문자 표시", Type: "text", Parent: hud.Root,
			Rect: GameUIRect{Position: GameUIVec2{900, 288}, Size: GameUIVec2{180, 44}}, Visible: true, Enabled: true, HitTest: "none",
			Text: &actionLabel, FontSize: &fontSize, Color: "#ffffffff", Align: "left", Wrap: &noWrap,
			Bindings: &GameUIBindings{Text: &GameUIBinding{Variable: "game:browserActionLabel", Type: "string", Fallback: json.RawMessage(`"기본"`)}}},
		GameUINode{ID: "browser_action_actor_name", Name: "함수 액터 인자", Type: "text", Parent: hud.Root,
			Rect: GameUIRect{Position: GameUIVec2{900, 608}, Size: GameUIVec2{180, 44}}, Visible: true, Enabled: true, HitTest: "none",
			Text: &actorNameLabel, FontSize: &fontSize, Color: "#ffffffff", Align: "left", Wrap: &noWrap,
			Bindings: &GameUIBindings{Text: &GameUIBinding{Variable: "game:browserActionActorName", Type: "string", Fallback: json.RawMessage(`"아직 선택하지 않음"`)}}},
		GameUINode{ID: "browser_action_task_count", Name: "복합 함수 결과", Type: "text", Parent: hud.Root,
			Rect: GameUIRect{Position: GameUIVec2{900, 652}, Size: GameUIVec2{180, 44}}, Visible: true, Enabled: true, HitTest: "none",
			Text: &compositeCountLabel, FontSize: &fontSize, Color: "#ffffffff", Align: "left", Wrap: &noWrap,
			Bindings: &GameUIBindings{Text: &GameUIBinding{Variable: "game:browserActionTaskCount", Type: "number", Fallback: json.RawMessage(`0`)}}},
		GameUINode{ID: "browser_action_set_label", Name: "문자 설정", Type: "button", Parent: hud.Root,
			Rect: GameUIRect{Position: GameUIVec2{900, 332}, Size: GameUIVec2{160, 44}}, Visible: true, Enabled: true, HitTest: "auto",
			Text: &setLabelText, FontSize: &fontSize, Color: "#ffffffff", Align: "center", Wrap: &noWrap, Background: "#426b54ff",
			OnClick: &GameUIOnClick{Kind: "actions", Actions: []LogicAction{{Type: "set", Variable: "game:browserActionLabel", Value: json.RawMessage(`"선택됨"`)}}}},
	)
	a := &studio{files: os.DirFS("../../web")}
	page, err := a.exportGame(project)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(output, []byte(page), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestWriteHTMLPortalProgressSampleForBrowser(t *testing.T) {
	output := os.Getenv("VIBEREAL_BROWSER_PROGRESS_HTML_OUT")
	if output == "" {
		t.Skip("set VIBEREAL_BROWSER_PROGRESS_HTML_OUT to export a portal-progress browser fixture")
	}
	p := releaseProjectFixture(t, 13)
	exampleBytes, err := os.ReadFile("../../examples/Generic-Health-Inventory.vibereal.json")
	if err != nil {
		t.Fatal(err)
	}
	example, err := parseProject(exampleBytes)
	if err != nil || example.UI == nil {
		t.Fatal("missing valid GAME-03 title UI fixture", err)
	}
	var title *GameUIScreen
	for i := range example.UI.Screens {
		if example.UI.Screens[i].Role == "title" {
			title = &example.UI.Screens[i]
			break
		}
	}
	if title == nil {
		t.Fatal("GAME-03 browser fixture needs a New Game title screen")
	}
	title.Levels = []string{"a"}
	p.UI = &GameUI{Version: example.UI.Version, ReferenceSize: example.UI.ReferenceSize, Images: []GameUIImage{}, Screens: []GameUIScreen{*title}}
	base := p.Levels[0].Scene
	actorArray := &LogicTypeDescriptor{Version: logicTypeSchemaVersion, Root: LogicValueType{Kind: "array", Items: &LogicValueType{Kind: "actor"}}}
	makeScene := func(name string, target string, coins json.RawMessage) Scene {
		scene := base
		scene.Name = name
		scene.Logic = &GameplayLogic{Version: 8, Variables: []LogicVariable{
			{ID: "coins", Name: "Coins", Scope: "game", Type: "number", Initial: coins},
			{ID: "actorRefs", Name: "Actor references", Scope: "game", Type: "array", TypeSchema: actorArray, Initial: json.RawMessage(`[]`)},
		}, Signals: []LogicSignal{}, Functions: []LogicFunction{}, Rules: []LogicRule{{
			ID: "store_actor", Name: "Store authored actor reference", Event: LogicEvent{Type: "start"}, Conditions: []LogicCondition{},
			Actions: []LogicAction{{Type: "set", Variable: "game:actorRefs", Value: json.RawMessage(`{"kind":"operation","op":"append","args":[{"kind":"variable","variable":"game:actorRefs"},{"kind":"actor","actor":"player"}]}`)}}, Once: true,
		}}}
		if target != "" {
			scene.Logic.Rules = append(scene.Logic.Rules, authoringRule("travel",
				LogicAction{Type: "set", Variable: "game:coins", Value: json.RawMessage(`7`)},
				LogicAction{Type: "portal", LevelID: target},
			))
		}
		return scene
	}
	p.Levels = []Level{{ID: "a", Scene: makeScene("마을", "b", json.RawMessage(`0`))}, {ID: "b", Scene: makeScene("유적", "", json.RawMessage(`0`))}}
	p.StartLevelID, p.ActiveLevelID = "a", "a"
	p.ProjectFunctions = []LogicFunction{}
	p.Prefabs, p.PrefabInstances = []PrefabDefinition{}, []PrefabInstance{}
	p.PrefabRuleOrders = map[string][]PrefabRuleSlot{}
	id, err := gameidentity.Parse("123e4567-e89b-42d3-a456-426614174000")
	if err != nil {
		t.Fatal(err)
	}
	p.Identity = &gameidentity.Settings{Version: gameidentity.SettingsVersion, GameID: id, DataVersion: 1, SaveEnabled: true}
	if err := p.validate(); err != nil {
		t.Fatal("invalid portal progress browser fixture", err)
	}
	a := &studio{files: os.DirFS("../../web")}
	page, err := a.exportGame(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(output, []byte(page), 0o600); err != nil {
		t.Fatal(err)
	}
}
