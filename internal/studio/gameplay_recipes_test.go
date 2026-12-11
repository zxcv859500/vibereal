package studioapp

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"
)

func gameplayRecipeNode(nodes []GameUINode, id string) *GameUINode {
	for i := range nodes {
		if nodes[i].ID == id {
			return &nodes[i]
		}
	}
	return nil
}

func TestGenericGameplayRecipeExamplesRoundTrip(t *testing.T) {
	for _, name := range []string{"Generic-Collect", "Generic-Race", "Generic-Survive", "Generic-Checkpoint-Survive", "Generic-Health-Inventory"} {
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
			if name == "Generic-Survive" || name == "Generic-Checkpoint-Survive" || name == "Generic-Health-Inventory" {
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
			if name == "Generic-Survive" && (project.Levels[0].Scene.Version != 12 || project.Levels[0].Scene.Logic.Version != 16) {
				t.Fatal("generic survival example must use scene format 12 and behavior format 16")
			}
			if name == "Generic-Checkpoint-Survive" && (project.Levels[0].Scene.Version != 12 || project.Levels[0].Scene.Logic.Version != 16) {
				t.Fatal("generic checkpoint survival example must use scene format 12 and behavior format 16")
			}
			if name == "Generic-Survive" {
				if project.UI == nil || project.UI.Version != gameUIConditionalNavigationVersion || len(project.UI.Screens) != 1 {
					t.Fatal("generic survival example must contain one UI5 result overlay")
				}
				overlay := project.UI.Screens[0]
				if overlay.ID != "survival_result" || overlay.Role != "overlay" || overlay.Modal || len(overlay.Levels) != 1 || overlay.Levels[0] != "main" {
					t.Fatal("survival result must be a non-modal main-level overlay")
				}
				card := gameplayRecipeNode(overlay.Nodes, "result_card")
				message := gameplayRecipeNode(overlay.Nodes, "result_message")
				if card == nil || card.Bindings == nil || card.Bindings.Visible == nil ||
					card.Bindings.Visible.Variable != "level:result_visible" || card.Bindings.Visible.Type != "boolean" {
					t.Fatal("survival result card must be controlled by the boolean result flag")
				}
				if message == nil || message.Bindings == nil || message.Bindings.Text == nil ||
					message.Bindings.Text.Variable != "level:result_message" || message.Bindings.Text.Type != "string" {
					t.Fatal("survival result message must bind the terminal outcome text")
				}
			}
			if name == "Generic-Checkpoint-Survive" {
				level := project.Levels[0]
				var checkpointIndex *LogicVariable
				for i := range level.Scene.Logic.Variables {
					variable := &level.Scene.Logic.Variables[i]
					if variable.ID == "checkpoint_index" {
						checkpointIndex = variable
						break
					}
				}
				if checkpointIndex == nil || checkpointIndex.Scope != "level" || checkpointIndex.Type != "number" || !bytes.Equal(bytes.TrimSpace(checkpointIndex.Initial), []byte("0")) {
					t.Fatal("checkpoint progression must start at level checkpoint_index 0")
				}
				for _, checkpoint := range []struct {
					ruleID, actorID string
					index           byte
				}{
					{"survive_checkpoint", "checkpoint", '1'},
					{"survive_checkpoint_2", "checkpoint_2", '2'},
				} {
					var triggerFound bool
					for _, object := range level.Scene.Objects {
						if object.ID == checkpoint.actorID && object.Components != nil && object.Components.Trigger != nil {
							triggerFound = true
						}
					}
					if !triggerFound {
						t.Fatalf("%s must be a separate checkpoint trigger", checkpoint.actorID)
					}
					var rule *LogicRule
					for i := range level.Scene.Logic.Rules {
						if level.Scene.Logic.Rules[i].ID == checkpoint.ruleID {
							rule = &level.Scene.Logic.Rules[i]
							break
						}
					}
					if rule == nil || rule.Event.Type != "enter" || rule.Event.Source != checkpoint.actorID || !rule.Once || len(rule.Conditions) != 1 ||
						rule.Conditions[0].Variable != "level:checkpoint_index" || rule.Conditions[0].Op != "lt" ||
						!bytes.Equal(bytes.TrimSpace(rule.Conditions[0].Value), []byte{checkpoint.index}) {
						t.Fatalf("%s must only activate while its index is newer than current progress", checkpoint.ruleID)
					}
					if len(rule.Actions) < 2 {
						t.Fatalf("%s must save the hero respawn point and advance its index", checkpoint.ruleID)
					}
					var respawnTarget struct {
						Kind  string `json:"kind"`
						Actor string `json:"actor"`
					}
					targetErr := json.Unmarshal(rule.Actions[0].Target, &respawnTarget)
					if rule.Actions[0].Type != "setRespawnPoint" || targetErr != nil || respawnTarget.Kind != "actor" || respawnTarget.Actor != "hero" ||
						rule.Actions[1].Type != "set" || rule.Actions[1].Variable != "level:checkpoint_index" ||
						!bytes.Equal(bytes.TrimSpace(rule.Actions[1].Value), []byte{checkpoint.index}) {
						t.Fatalf("%s must save the hero respawn point before advancing the checkpoint index", checkpoint.ruleID)
					}
				}
				if project.UI == nil || project.UI.Version != gameUIConditionalNavigationVersion || len(project.UI.Screens) != 1 {
					t.Fatal("checkpoint survival example must contain one UI5 HUD")
				}
				hud := project.UI.Screens[0]
				if hud.ID != "survival_hud" || hud.Role != "hud" || hud.Modal || len(hud.Levels) != 1 || hud.Levels[0] != "main" {
					t.Fatal("survival HUD must be a non-modal main-level screen")
				}
				for _, check := range []struct {
					id, variable, kind string
				}{
					{"elapsed_value", "level:elapsed", "number"},
					{"deaths_value", "level:deaths", "number"},
					{"checkpoint_status", "level:checkpoint_label", "string"},
				} {
					node := gameplayRecipeNode(hud.Nodes, check.id)
					if node == nil || node.Bindings == nil || node.Bindings.Text == nil || node.Bindings.Text.Variable != check.variable || node.Bindings.Text.Type != check.kind {
						t.Fatalf("survival HUD %s must display %s as %s", check.id, check.variable, check.kind)
					}
				}
			}
			if name == "Generic-Health-Inventory" && (project.Levels[0].ID != "main" || project.Levels[1].ID != "vault") {
				t.Fatal("health and inventory recipe must keep its main-to-vault level order")
			}
			if name == "Generic-Health-Inventory" {
				if project.UI == nil || project.UI.Version != gameUIConditionalNavigationVersion || len(project.UI.Screens) != 5 {
					t.Fatal("health and inventory recipe must include its UI5 HUD and conditional dialogue pages")
				}
				hud := project.UI.Screens[0]
				if hud.ID != "hud" || hud.Role != "hud" || hud.Modal || len(hud.Levels) != 2 || hud.Levels[0] != "main" || hud.Levels[1] != "vault" {
					t.Fatal("health and inventory HUD must stay visible across both recipe levels")
				}
				dialogue := project.UI.Screens[1]
				if dialogue.ID != "quest_dialogue" || dialogue.Role != "pause" || !dialogue.Modal || len(dialogue.Levels) != 2 || dialogue.Levels[0] != "main" || dialogue.Levels[1] != "vault" {
					t.Fatal("quest dialogue must be a modal pause screen across both recipe levels")
				}
				details := project.UI.Screens[2]
				if details.ID != "quest_details" || details.Role != "pause" || !details.Modal || len(details.Levels) != 2 || details.Levels[0] != "main" || details.Levels[1] != "vault" {
					t.Fatal("quest detail page must be a compatible modal pause screen")
				}
				accepted, declined := project.UI.Screens[3], project.UI.Screens[4]
				if accepted.ID != "quest_accepted" || declined.ID != "quest_declined" || accepted.Role != "pause" || declined.Role != "pause" || !accepted.Modal || !declined.Modal || len(accepted.Levels) != 2 || len(declined.Levels) != 2 {
					t.Fatal("conditional outcomes must be compatible modal pause screens")
				}
				talk := gameplayRecipeNode(hud.Nodes, "quest_talk")
				more := gameplayRecipeNode(dialogue.Nodes, "quest_more_details")
				back := gameplayRecipeNode(details.Nodes, "details_back")
				if talk == nil || more == nil || back == nil || talk.OnClick.Kind != "screen" || talk.OnClick.ScreenID != "quest_dialogue" || more.OnClick.ScreenID != "quest_details" || back.OnClick.ScreenID != "quest_dialogue" {
					t.Fatal("sample must route between its modal dialogue pages")
				}
				continueButton := gameplayRecipeNode(dialogue.Nodes, "dialogue_continue")
				if continueButton == nil || continueButton.OnClick.Kind != "branch" || continueButton.OnClick.Variable != "game:questAccepted" || continueButton.OnClick.TrueScreenID != accepted.ID || continueButton.OnClick.FalseScreenID != declined.ID {
					t.Fatal("sample must route the dialogue to accepted and declined pages from its boolean choice")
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
