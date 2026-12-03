package studioapp

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"testing"
)

// These fixtures deliberately use only the pre-origin compiler and existing
// authoring helpers. The same file can run at 3842fd8 to capture compatibility
// goldens; comparing two entry points that share the new compiler is insufficient.
// Do not regenerate these values from an edited compiler merely to fix a failure.
func TestSavegameRuntimeCompilerParity(t *testing.T) {
	cases := []struct {
		name string
		want string
	}{
		{"pre12_static", "4c5f54211d37c392c4ebd3bc2922803e84b13d687c496d87f7304ce94cfde712"},
		{"nonui_nil", "444cfa40839ab747eb3250bd93d00cb5f875df3fea0b687930b991467c353c07"},
		{"nonui_v1", "e00d0fbe79ec707f727dee4a65a0134ada55bb2f0f64cf053f7d11edda231b8b"},
		{"nonui_v2", "e621f38233495baa8854fa3572f42a1b5bf23378d1196c50c3b6f7f7339a5095"},
		{"dynamic_editor", "304afe6170bb78b78f6ec4e0f919ce5f89773fa2cc2aa4d888e2b7ef8857a8f7"},
		{"dynamic_deployment", "53cfc9ce47856362897c7fed97a5d299df771886fe6085d5883be1eb1498ddef"},
		{"static_a", "816bbff1f75b615a8aba952afc46f73f27137955d5398e305f579f6dab299403"},
		{"static_b", "1d6d5986d35ad51d94c87662be447f0db861512727b82850849deb4454b2bb3b"},
		{"static_deployment", "7864fe6cd2a3e73d4edecf59c06eedbf1eb4c65b16b63e184ab115ddec2207e1"},
		{"ui_nil", "f3354881cba65f3ea7e32eba1ad4e150977768f3e1af7445e78a726f88301f64"},
		{"ui_v1", "a9c731fe5fc25cf16d2f434ecdcbb7ee5b2ebc89c6ae22c111ca80b0fa352635"},
		{"ui_v2", "c30107e3dc51dc238bd75592e6c155763958254728525fc74f791da29ebb507f"},
		{"ui_v7", "54179913cdd0d57300e383e405e2744e751893e27fb137187868151bf0a6d310"},
		{"ui_empty", "5e00fc2d36703010fac3225ca01324e147ef084ed67ad7c9156870caedda0e80"},
		{"ui_shared_a", "1876d347e0037214cf1f18db017a2d2e4c44fa4d0f6c192266ccab827f54b169"},
		{"ui_shared_b", "428c35267bd877c42cf35be8e6ffbdca1d0fb2237190e01f6633d29243c5609b"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			project, levelID := savegameRuntimeParityFixture(t, tc.name)
			if err := project.validate(); err != nil {
				t.Fatal("invalid compatibility fixture", err)
			}
			before := gameUITestJSON(t, project)
			compiled, err := project.compileRuntimeLevel(levelID)
			if err != nil {
				t.Fatal("compile compatibility fixture", err)
			}
			parts := savegameRuntimeParityParts(t, compiled)
			again, err := project.compileRuntimeLevel(levelID)
			if err != nil {
				t.Fatal("recompile compatibility fixture", err)
			}
			for i, repeated := range savegameRuntimeParityParts(t, again) {
				if !bytes.Equal(parts[i], repeated) {
					t.Fatalf("compiled part %d is nondeterministic", i)
				}
			}
			if !bytes.Equal(before, gameUITestJSON(t, project)) {
				t.Fatal("compilation mutated the authored project")
			}
			got := savegameRuntimeParityDigest(parts)
			componentHashes := make([]string, len(parts))
			for i, part := range parts {
				hash := sha256.Sum256(part)
				componentHashes[i] = hex.EncodeToString(hash[:])
			}
			t.Logf("COMPILER_PARITY name=%s sha256=%s components(scene,behavior,prototypes,shared)=%v", tc.name, got, componentHashes)
			if tc.want == "" {
				t.Fatal("baseline capture only: set the golden from the unchanged 3842fd8 compiler before committing")
			}
			if got != tc.want {
				t.Fatalf("compiled bytes differ from 3842fd8: got %s, want %s", got, tc.want)
			}
		})
	}
}

// Keep Behavior as its exact emitted bytes, rather than passing RawMessage back
// through json.Marshal (which could hide whitespace or escaping changes).
func savegameRuntimeParityParts(t *testing.T, compiled *compiledRuntimeLevel) [][]byte {
	t.Helper()
	return [][]byte{
		gameUITestJSON(t, compiled.Scene),
		compiled.Behavior,
		gameUITestJSON(t, compiled.Prototypes),
		gameUITestJSON(t, compiled.Shared),
	}
}

func savegameRuntimeParityDigest(parts [][]byte) string {
	hash := sha256.New()
	_, _ = hash.Write([]byte("ViberealCompilerParityV1\x00"))
	var size [8]byte
	for _, part := range parts {
		// Nil and empty behavior are distinct compiler results even when both
		// contain zero bytes. The other components encode nil as JSON null.
		present := byte(1)
		if part == nil {
			present = 0
		}
		_, _ = hash.Write([]byte{present})
		binary.BigEndian.PutUint64(size[:], uint64(len(part)))
		_, _ = hash.Write(size[:])
		_, _ = hash.Write(part)
	}
	return hex.EncodeToString(hash.Sum(nil))
}

func savegameRuntimeParityFixture(t *testing.T, name string) (GameProject, string) {
	t.Helper()
	switch name {
	case "pre12_static":
		return prefabCoreProject(t), "a"
	case "nonui_nil", "nonui_v1", "nonui_v2":
		project := authoringProject()
		project.Levels[0].Scene.Logic = nil
		if name != "nonui_nil" {
			version := 1
			if name == "nonui_v2" {
				version = 2
			}
			project.Levels[0].Scene.Logic = savegameRuntimeParityWorld(version)
		}
		return project, "a"
	case "dynamic_editor", "dynamic_deployment":
		project := savegameRuntimeParityDynamic()
		if name == "dynamic_deployment" {
			return savegameRuntimeParityDeployment(t, project), "a"
		}
		return project, "a"
	case "static_a", "static_b", "static_deployment":
		project := savegameRuntimeParityStatic(t)
		if name == "static_deployment" {
			return savegameRuntimeParityDeployment(t, project), "a"
		}
		if name == "static_b" {
			return project, "b"
		}
		return project, "a"
	case "ui_nil", "ui_v1", "ui_v2", "ui_v7", "ui_empty":
		project := uiCompileProject(t)
		version := 0
		switch name {
		case "ui_v1":
			version = 1
		case "ui_v2":
			version = 2
		case "ui_v7":
			version = 7
		case "ui_empty":
			project.UI.Screens = []GameUIScreen{}
		}
		if version != 0 {
			project.Levels[0].Scene.Logic = savegameRuntimeParityWorld(version)
		}
		return project, "a"
	case "ui_shared_a", "ui_shared_b":
		project := uiCompileProject(t)
		project.ProjectFunctions = []LogicFunction{savegameRuntimeParityFunction("shared", LogicAction{Type: "spawn", PrefabID: "enemy", Bindings: authoringBindings()}), savegameRuntimeParityFunction("idle", LogicAction{Type: "message", Text: json.RawMessage(`"unused shared"`)})}
		project.Levels = append(project.Levels, Level{ID: "b", Scene: clonePrefabScene(project.Levels[0].Scene)})
		project.UI.Screens[0].Levels = []string{"a"}
		button := uiActionButton(t, &project.UI.Screens[0])
		button.Visible, button.Enabled = false, false
		button.OnClick.Actions = []LogicAction{{Type: "if", Condition: json.RawMessage(`false`), Then: []LogicAction{{Type: "call", Scope: "project", Function: "shared", Arguments: []LogicArgument{}}}, Else: []LogicAction{{Type: "message", Text: json.RawMessage(`"program_0 is literal"`)}}}}
		if name == "ui_shared_b" {
			return project, "b"
		}
		return project, "a"
	default:
		t.Fatalf("unknown compatibility fixture %q", name)
		return GameProject{}, ""
	}
}

func savegameRuntimeParityWorld(version int) *GameplayLogic {
	logic := &GameplayLogic{Version: version, Variables: []LogicVariable{}, Rules: []LogicRule{authoringRule("terminal", LogicAction{Type: "win", Text: json.RawMessage(`"won"`)}, LogicAction{Type: "message", Text: json.RawMessage(`"after terminal"`)})}}
	if version >= 2 {
		logic.Signals = []LogicSignal{}
	}
	if version >= 3 {
		logic.Functions = []LogicFunction{}
	}
	return logic
}

func savegameRuntimeParityFunction(id string, actions ...LogicAction) LogicFunction {
	return LogicFunction{ID: id, Name: id, Parameters: []LogicParameter{}, Locals: []LogicLocal{}, ReturnType: "void", Actions: actions}
}

func savegameRuntimeParityDynamic() GameProject {
	project := authoringProject()
	project.Assets = []Asset{{ID: "spawnModel", Name: "spawn model", Model: triangleAsset()}, {ID: "unusedModel", Name: "unused model", Model: triangleAsset()}}
	enemy := clonePrefabs(project.Prefabs)[0]
	child := clonePrefabObject(enemy.Objects[0])
	child.ID, child.Name, child.ParentID = "child", "child before root", enemy.RootID
	child.AssetID, child.Components.Render.Shape = "spawnModel", "model"
	enemy.Objects = []Object{child, enemy.Objects[0]}
	enemy.Logic.Functions = []LogicFunction{savegameRuntimeParityFunction("dormant", LogicAction{Type: "spawn", PrefabID: "drop", Bindings: authoringBindings()})}
	drop := clonePrefabs(project.Prefabs)[0]
	drop.ID, drop.Name, drop.RootID = "drop", "drop", "dropRoot"
	drop.Objects[0].ID = drop.RootID
	drop.Logic = emptyRuntimeLogic()
	drop.Logic.Functions = []LogicFunction{savegameRuntimeParityFunction("cycle", LogicAction{Type: "spawn", PrefabID: "enemy", Bindings: authoringBindings()})}
	unused := clonePrefabs(project.Prefabs)[0]
	unused.ID, unused.Name, unused.Logic = "unused", "unused first definition", emptyRuntimeLogic()
	project.Prefabs = []PrefabDefinition{unused, enemy, drop}
	return project
}

func savegameRuntimeParityStatic(t *testing.T) GameProject {
	t.Helper()
	project := prefabCoreProject(t)
	project.Version = 12
	for i := range project.Levels {
		project.Levels[i].Scene.Version = 12
	}
	project.Levels[0].Scene.Logic.Version = 7
	ordinary := func(id string) LogicRule {
		return authoringRule(id, LogicAction{Type: "message", Text: json.RawMessage(fmt.Sprintf("%q", id))})
	}
	project.Levels[0].Scene.Logic.Rules = []LogicRule{ordinary("before"), ordinary("between"), ordinary("after")}
	project.Levels[0].Scene.Logic.Rules[0].Actions = append(project.Levels[0].Scene.Logic.Rules[0].Actions, LogicAction{Type: "spawn", PrefabID: "enemy", Bindings: authoringBindings()})
	project.PrefabRuleOrders["a"] = []PrefabRuleSlot{{RuleID: "before"}, {InstanceID: "a0"}, {RuleID: "between"}, {InstanceID: "a1"}, {InstanceID: "a0"}, {RuleID: "after"}, {InstanceID: "a1"}}
	project.PrefabInstances[0].Overrides = []PrefabOverride{
		{Kind: "object", SourceID: "door", Path: []string{"color"}, Value: json.RawMessage(`"#00ff00"`)},
		{Kind: "variable", SourceID: "level:count", Path: []string{"initial"}, Value: json.RawMessage(`9`)},
		{Kind: "rule", SourceID: "pulse", Path: []string{"actions"}, Value: json.RawMessage(`[{"type":"if","condition":false,"then":[{"type":"wait","seconds":0.1}],"else":[{"type":"message","text":"override"}]}]`)},
	}
	project.PrefabInstances[1].Overrides = []PrefabOverride{{Kind: "rule", SourceID: "pulse", Path: []string{}, Remove: true}}
	enemy := authoringProject().Prefabs[0]
	unused := clonePrefabs([]PrefabDefinition{enemy})[0]
	unused.ID, unused.Name, unused.Logic = "unused", "unused middle definition", emptyRuntimeLogic()
	project.Prefabs = append(project.Prefabs, unused, enemy)
	return project
}

func savegameRuntimeParityDeployment(t *testing.T, project GameProject) GameProject {
	t.Helper()
	deployment, err := project.nativeDeploymentProject()
	if err != nil {
		t.Fatal("deployment compatibility fixture", err)
	}
	return deployment
}
