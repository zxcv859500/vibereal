package studioapp

import (
	"bytes"
	"context"
	"encoding/json"
	"sort"
	"testing"
)

func TestWriteHTMLRuntimeLevelsJSONMatchesCompiledCatalogAndCollectsAssets(t *testing.T) {
	project := dynamicActorsHTMLProject(t)
	project.Levels = append(project.Levels, Level{ID: "z-level", Scene: project.Levels[0].Scene})
	project.Assets = []Asset{{ID: "spawnModel", Name: "생성 전용 모델", Model: triangleAsset()}}
	project.Prefabs[0].Objects[0].AssetID = "spawnModel"
	if err := project.validate(); err != nil {
		t.Fatal("validate runtime-level fixture:", err)
	}
	compiled, views, err := project.resolvePrefabProject()
	if err != nil {
		t.Fatal("resolve runtime-level fixture:", err)
	}
	used := make(map[string]bool)
	for _, level := range compiled.Levels {
		usedInLevel(used, level.Scene)
	}
	wantLevels := make(map[string]htmlRuntimeLevel)
	for _, level := range project.Levels {
		runtime, err := project.compileRuntimeLevelWithResolved(level.ID, views[level.ID], nil)
		if err != nil {
			t.Fatal("compile expected runtime level:", err)
		}
		if len(runtime.Behavior) == 0 {
			continue
		}
		assetIDs := make([]string, 0, len(runtime.Scene.Assets))
		for _, asset := range runtime.Scene.Assets {
			assetIDs = append(assetIDs, asset.ID)
			used[asset.ID] = true
		}
		sort.Strings(assetIDs)
		wantLevels[level.ID] = htmlRuntimeLevel{Behavior: runtime.Behavior, Prototypes: runtime.Prototypes, AssetIDs: assetIDs}
	}
	want, err := json.Marshal(wantLevels)
	if err != nil {
		t.Fatal("marshal reference runtime levels:", err)
	}
	used = make(map[string]bool)
	for _, level := range compiled.Levels {
		usedInLevel(used, level.Scene)
	}
	var staged bytes.Buffer
	count, err := writeHTMLRuntimeLevelsJSONToContext(context.Background(), &staged, project, views, used)
	if err != nil {
		t.Fatal("stage runtime levels:", err)
	}
	if count != len(wantLevels) {
		t.Fatalf("staged runtime-level count = %d, want %d", count, len(wantLevels))
	}
	if !bytes.Equal(staged.Bytes(), want) {
		t.Fatalf("staged runtime levels = %s, want %s", staged.Bytes(), want)
	}
	if !used["spawnModel"] {
		t.Fatal("runtime-level staging did not include the reached prefab asset")
	}
}
