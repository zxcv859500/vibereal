package studioapp

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestGameUIBindingCatalogUsesPublicDeclarationsAndOwnsValues(t *testing.T) {
	p := gameUITestProject(t)
	p.Levels[0].Scene.Logic.Variables = append(p.Levels[0].Scene.Logic.Variables,
		LogicVariable{ID: "choice", Name: "선택", Scope: "level", Type: "string", Options: []string{"a", "b"}, Initial: json.RawMessage(`"a"`)},
		LogicVariable{ID: "target", Name: "대상", Scope: "level", Type: "actor", Initial: json.RawMessage(`null`)},
		LogicVariable{ID: "objectValue", Name: "개체", Scope: "object", Type: "number", Initial: json.RawMessage(`1`)})
	before := gameUITestJSON(t, p)
	options := p.gameUIBindingOptions()
	game := options["game"].([]gameUIBindingOption)
	levels := options["levels"].(map[string][]gameUIBindingOption)
	if len(game) != 2 || game[0].Variable != "game:canUse" || game[1].Variable != "game:coins" || len(levels) != 2 || len(levels["a"]) != 1 || levels["a"][0].Variable != "level:status" || len(levels["b"]) != 1 {
		t.Fatal("catalog exposed unsupported/private variables or omitted cross-level declarations", options)
	}
	game[1].Initial[0] = '9'
	levels["a"][0].Initial[1] = 'X'
	if !reflect.DeepEqual(before, gameUITestJSON(t, p)) {
		t.Fatal("a consumer changed the project's authored variable values")
	}
	// Stable ordering makes refreshing a selector preserve the same choices.
	if !reflect.DeepEqual(p.gameUIBindingOptions(), p.gameUIBindingOptions()) {
		t.Fatal("binding catalog has unstable map iteration order")
	}
}

func TestGameUIBindingCatalogDoesNotExpandPrivatePrefabVariables(t *testing.T) {
	p := prefabCoreProject(t)
	resolved, _, err := p.resolvePrefabProject()
	if err != nil {
		t.Fatal(err)
	}
	foundPrivate := false
	for _, v := range resolved.Levels[0].Scene.Logic.Variables {
		foundPrivate = foundPrivate || v.key() == "level:a0_count"
	}
	if !foundPrivate {
		t.Fatal("fixture has no private compiled variable")
	}
	options := p.gameUIBindingOptions()
	for _, choices := range options["levels"].(map[string][]gameUIBindingOption) {
		for _, choice := range choices {
			if choice.Variable == "level:a0_count" {
				t.Fatal("private prefab declaration leaked into authoring options")
			}
		}
	}
	foundPublic := false
	for _, choice := range options["game"].([]gameUIBindingOption) {
		foundPublic = foundPublic || choice.Variable == "game:score"
	}
	if !foundPublic {
		t.Fatal("public game declaration was hidden with prefab internals")
	}
}
