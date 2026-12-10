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
			if project.Version != 9 || len(project.Levels) != 1 || project.Levels[0].Scene.Rules.Mode != "custom" {
				t.Fatal("example must be one playable format-9 custom-mode project")
			}
			for _, object := range project.Levels[0].Scene.Objects {
				if object.Components != nil && object.Components.Gameplay != nil {
					t.Fatalf("%s uses a built-in gameplay role on %s", name, object.ID)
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
