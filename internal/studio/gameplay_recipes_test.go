package studioapp

import (
	"bytes"
	"os"
	"testing"
)

func TestGenericGameplayRecipeExamplesRoundTrip(t *testing.T) {
	for _, name := range []string{"Generic-Collect", "Generic-Race", "Generic-Survive", "Generic-Health-Inventory"} {
		t.Run(name, func(t *testing.T) {
			raw, err := os.ReadFile("../../examples/" + name + ".vibereal.json")
			if err != nil {
				t.Fatal(err)
			}
			project, err := parseProject(raw)
			if err != nil {
				t.Fatal("parse example:", err)
			}
			wantLevels := 1
			if name == "Generic-Health-Inventory" {
				wantLevels = 2
			}
			wantVersion := 9
			if name == "Generic-Health-Inventory" {
				wantVersion = 13
			}
			if project.Version != wantVersion || len(project.Levels) != wantLevels {
				t.Fatalf("example must be a format-%d custom-mode project with %d levels", wantVersion, wantLevels)
			}
			for _, level := range project.Levels {
				if level.Scene.Rules.Mode != "custom" {
					t.Fatalf("%s/%s must use custom mode", name, level.ID)
				}
			}
			if name == "Generic-Health-Inventory" && (project.Levels[0].ID != "main" || project.Levels[1].ID != "vault") {
				t.Fatal("health and inventory recipe must keep its main-to-vault level order")
			}
			if name == "Generic-Health-Inventory" {
				if project.UI == nil || project.UI.Version != gameUIStringListVersion || len(project.UI.Screens) != 2 {
					t.Fatal("health and inventory recipe must include its UI3 HUD and dialogue screens")
				}
				hud := project.UI.Screens[0]
				if hud.ID != "hud" || hud.Role != "hud" || hud.Modal || len(hud.Levels) != 2 || hud.Levels[0] != "main" || hud.Levels[1] != "vault" {
					t.Fatal("health and inventory HUD must stay visible across both recipe levels")
				}
				dialogue := project.UI.Screens[1]
				if dialogue.ID != "quest_dialogue" || dialogue.Role != "pause" || !dialogue.Modal || len(dialogue.Levels) != 2 || dialogue.Levels[0] != "main" || dialogue.Levels[1] != "vault" {
					t.Fatal("quest dialogue must be a modal pause screen across both recipe levels")
				}
				var journal *GameUINode
				for i := range hud.Nodes {
					if hud.Nodes[i].ID == "quest_log" {
						journal = &hud.Nodes[i]
						break
					}
				}
				if journal == nil || journal.Bindings == nil || journal.Bindings.Text == nil || journal.Bindings.Text.Type != "stringList" {
					t.Fatal("shared HUD must bind the live quest journal as a string list")
				}
				for _, level := range project.Levels {
					found := false
					for _, variable := range level.Scene.Logic.Variables {
						if variable.key() == "game:questLog" && variable.TypeSchema != nil && variable.TypeSchema.Root.Kind == "array" && variable.TypeSchema.Root.Items != nil && variable.TypeSchema.Root.Items.Kind == "string" {
							found = true
						}
					}
					if !found || level.Scene.Version < 12 || level.Scene.Logic.Version < 8 {
						t.Fatalf("%s must declare a versioned game-scope string list", level.ID)
					}
				}
			}
			for _, level := range project.Levels {
				for _, object := range level.Scene.Objects {
					if object.Components != nil && object.Components.Gameplay != nil {
						t.Fatalf("%s/%s uses a built-in gameplay role on %s", name, level.ID, object.ID)
					}
				}
			}

			canonical, err := project.portable()
			if err != nil {
				t.Fatal("save example:", err)
			}
			reopened, err := parseProject(canonical)
			if err != nil {
				t.Fatal("reopen canonical example:", err)
			}
			reopenedCanonical, err := reopened.portable()
			if err != nil || !bytes.Equal(canonical, reopenedCanonical) {
				t.Fatal("example changed across canonical save/reopen", err)
			}
		})
	}
}
