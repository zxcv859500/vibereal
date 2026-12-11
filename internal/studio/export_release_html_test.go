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
			if fields["release"] != nil || fields["project"] != nil || fields["levels"] == nil {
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
			if strings.Contains(page, "@@PLAYER_CONTROLS@@") || !strings.Contains(page, "조작 설정") || !strings.Contains(page, "player-input:v2:") || !strings.Contains(page, "bind-jump") || !strings.Contains(page, "bind-restart") || !strings.Contains(page, "setGamepadInput") || !strings.Contains(page, "gamepadconnected") || !strings.Contains(page, "gamepaddisconnected") || !strings.Contains(page, "gamepad-vibration") || !strings.Contains(page, "gamepad-deadzone") {
				t.Fatal("HTML player keyboard/gamepad input settings were not embedded")
			}
			after, _ := p.portable()
			if !bytes.Equal(before, after) || p.Version != version {
				t.Fatal("export changed authoring source")
			}
		})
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
		if strings.Contains(page, "@@PLAYER_CONTROLS@@") || !strings.Contains(page, "inputSettings.mount(game.setInputBindings,game.setGamepadInput)") || !strings.Contains(page, "gamepad-vibration") || !strings.Contains(page, "gamepad-deadzone") {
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
	withLifecycle.ProjectFunctions = []LogicFunction{{ID: "return_actor", Name: "Return Actor", Parameters: []LogicParameter{}, Locals: []LogicLocal{}, ReturnType: "actor", Actions: []LogicAction{}}}
	if _, err := a.exportGame(withLifecycle); err == nil || err.Error() != htmlFormat13LifecycleUnavailable {
		t.Fatal("HTML export must reject dynamic actor lifecycle contracts", err)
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
	if _, err := a.exportGame(withCompositeActor); err == nil || err.Error() != htmlFormat13LifecycleUnavailable {
		t.Fatal("HTML export must reject actor leaves nested in composite scene types", err)
	}

	var withCompositeFunction GameProject
	if err := json.Unmarshal(data, &withCompositeFunction); err != nil {
		t.Fatal(err)
	}
	withCompositeFunction.UI = nil
	withCompositeFunction.ProjectFunctions = []LogicFunction{{ID: "actor_list", Name: "Actor List", Parameters: []LogicParameter{}, Locals: []LogicLocal{}, ReturnType: "array", ReturnSchema: actorArray, Actions: []LogicAction{}}}
	if _, err := a.exportGame(withCompositeFunction); err == nil || err.Error() != htmlFormat13LifecycleUnavailable {
		t.Fatal("HTML export must reject actor leaves nested in project function types", err)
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
	a := &studio{files: os.DirFS("../../web")}
	page, err := a.exportGame(project)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(output, []byte(page), 0o600); err != nil {
		t.Fatal(err)
	}
}
