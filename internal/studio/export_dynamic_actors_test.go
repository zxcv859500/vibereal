package studioapp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"vibereal.studio/editor/internal/gameidentity"
)

func dynamicActorsHTMLProject(t *testing.T) GameProject {
	t.Helper()
	p := uiCompileProject(t)
	p.UI.Version = gameUIActionsVersion
	screen := &p.UI.Screens[0]
	screen.Role = "hud"
	screen.Levels = []string{"a"}
	variable := LogicVariable{ID: "last", Name: "마지막 액터", Scope: "game", Type: "actor", Initial: json.RawMessage(`null`)}
	p.Levels[0].Scene.Logic = &GameplayLogic{Version: 8, Variables: []LogicVariable{variable}, Signals: []LogicSignal{}, Functions: []LogicFunction{}, Rules: []LogicRule{}}
	target := json.RawMessage(`{"kind":"variable","variable":"game:last"}`)

	base := *uiActionButton(t, screen)
	baseButton := uiActionButton(t, screen)
	buttons := []struct {
		id, text string
		actions  []LogicAction
	}{
		{"spawn", "생성", []LogicAction{{Type: "spawn", PrefabID: "enemy", Bindings: authoringBindings(), Result: "game:last"}}},
		{"deactivate", "비활성", []LogicAction{{Type: "active", Target: target, Enabled: json.RawMessage(`false`)}}},
		{"activate", "활성", []LogicAction{{Type: "active", Target: target, Enabled: json.RawMessage(`true`)}}},
		{"destroy", "삭제", []LogicAction{{Type: "destroy", Target: target}}},
	}
	for i, spec := range buttons {
		node := base
		text := spec.text
		node.ID, node.Name, node.Text = spec.id, spec.text, &text
		node.Rect.Position = GameUIVec2{64, 260 + 64*float64(i)}
		node.OnClick = &GameUIOnClick{Kind: "actions", Actions: spec.actions}
		if i == 0 {
			*baseButton = node
		} else {
			screen.Nodes = append(screen.Nodes, node)
		}
	}
	id, err := gameidentity.Parse("123e4567-e89b-42d3-a456-426614174000")
	if err != nil {
		t.Fatal(err)
	}
	p.Identity = &gameidentity.Settings{Version: gameidentity.SettingsVersion, GameID: id, DataVersion: 1, SaveEnabled: true}
	if err := p.validate(); err != nil {
		t.Fatal("invalid dynamic actor browser fixture", err)
	}
	return p
}

func TestGameReleaseHTMLCompilesDynamicActorLifecycleAndBrowserSave(t *testing.T) {
	temporaryDirectory := useTemporaryHTMLExportDirectory(t)
	p := dynamicActorsHTMLProject(t)
	a := &studio{files: os.DirFS("../../web")}
	page, err := a.exportGame(p)
	if err != nil {
		t.Fatal(err)
	}
	payload := htmlReleasePayload(t, page)
	if !strings.Contains(string(payload), `"runtimeLevels"`) || !strings.Contains(string(payload), `"uiActions"`) || !strings.Contains(page, `VibeHTMLProgress.create(scene.identity)`) {
		t.Fatal("dynamic actor HTML must include compiled actor programs, Game UI actions, and browser save support")
	}
	if entries, err := os.ReadDir(temporaryDirectory); err != nil || len(entries) != 0 {
		t.Fatalf("dynamic actor export left temporary runtime data: %v, err=%v", entries, err)
	}
}

func TestExportRouteRejectsOversizedDynamicActorHTMLAndRemovesStagingFile(t *testing.T) {
	temporaryDirectory := useTemporaryHTMLExportDirectory(t)
	project := dynamicActorsHTMLProject(t)
	raw, err := project.portable()
	if err != nil {
		t.Fatal("portable dynamic actor fixture:", err)
	}
	app := &studio{files: os.DirFS("../../web"), jobSlots: newEngineJobSlots()}
	request := httptest.NewRequest(http.MethodPost, "/api/export", strings.NewReader(string(raw)))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	app.exportRouteWithOutputLimit(response, request, 8)
	if response.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized dynamic actor export = %d, want 413: %s", response.Code, response.Body.String())
	}
	if entries, err := os.ReadDir(temporaryDirectory); err != nil || len(entries) != 0 {
		t.Fatalf("failed dynamic actor export left temporary files: %v, err=%v", entries, err)
	}
}

func TestWriteHTMLDynamicActorsForBrowser(t *testing.T) {
	output := os.Getenv("VIBEREAL_BROWSER_DYNAMIC_ACTORS_HTML_OUT")
	if output == "" {
		t.Skip("set VIBEREAL_BROWSER_DYNAMIC_ACTORS_HTML_OUT to export the dynamic actor browser fixture")
	}
	p := dynamicActorsHTMLProject(t)
	a := &studio{files: os.DirFS("../../web")}
	page, err := a.exportGame(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(output, []byte(page), 0o600); err != nil {
		t.Fatal(err)
	}
}
