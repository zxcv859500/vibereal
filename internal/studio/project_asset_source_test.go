package studioapp

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestProjectAssetOBJSourceCommitUndoDeleteAndRedo(t *testing.T) {
	project := sharedFunctionProject(t)
	project.Assets = []Asset{{ID: "existing-mesh", Name: "기존 메시", Model: triangleAsset()}}
	project.Identity = saveIdentityFixture(t)
	d := projectFunctionDesktop(t, project)

	scene := mustProjectView(t, d.project, d.project.ActiveLevelID)
	scene.addAsset(triangleAsset())
	imported := scene.Assets[len(scene.Assets)-1]
	source := "# retained source\nv 0 0 0\nv 1 0 0\nv 0 1 0\nf 1 2 3\n"
	raw, err := json.Marshal(scene)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.changeWithAssetSource(raw, "가져옴", "assetImport", nil, &assetSourceUpdate{AssetID: imported.ID, Text: source}); err != nil {
		t.Fatal("import transaction failed:", err)
	}
	if d.project.Version != gameProjectAssetSourceVersion || d.project.AssetSources[imported.ID] != source {
		t.Fatalf("source was not committed with asset: version=%d sources=%v", d.project.Version, d.project.AssetSources)
	}
	saved, err := d.app.readProject()
	if err != nil || saved.Game == nil || saved.Game.AssetSources[imported.ID] != source {
		t.Fatal("source was not persisted in project file:", err)
	}
	if err := d.change(d.undo[len(d.undo)-1], "undo", "undo"); err != nil || len(d.project.AssetSources) != 0 {
		t.Fatal("undo did not remove imported mesh and source together:", err)
	}
	if err := d.change(d.redo[len(d.redo)-1], "redo", "redo"); err != nil || d.project.AssetSources[imported.ID] != source {
		t.Fatal("redo did not restore imported source:", err)
	}
	reimportedSource := "# reimported source\nv 0 0 0\nv 2 0 0\nv 0 2 0\nf 1 2 3\n"
	scene = mustProjectView(t, d.project, d.project.ActiveLevelID)
	raw, err = json.Marshal(scene)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.changeWithAssetSource(raw, "다시 가져옴", "assetReimport", nil, &assetSourceUpdate{AssetID: imported.ID, Text: reimportedSource}); err != nil {
		t.Fatal("reimport transaction failed:", err)
	}
	if d.project.AssetSources[imported.ID] != reimportedSource {
		t.Fatal("reimport did not replace the original OBJ text")
	}
	if err := d.change(d.undo[len(d.undo)-1], "undo", "undo"); err != nil || d.project.AssetSources[imported.ID] != source {
		t.Fatal("undo did not restore the previous reimport source:", err)
	}
	if err := d.change(d.redo[len(d.redo)-1], "redo", "redo"); err != nil || d.project.AssetSources[imported.ID] != reimportedSource {
		t.Fatal("redo did not restore the reimported source:", err)
	}
	if err := d.editObject(desktopInput{Type: "assetDelete", AssetID: imported.ID}); err != nil {
		t.Fatal("asset deletion failed:", err)
	}
	if _, exists := d.project.AssetSources[imported.ID]; exists {
		t.Fatal("deleting an asset left an orphan OBJ source")
	}
	if err := d.change(d.undo[len(d.undo)-1], "undo", "undo"); err != nil || d.project.AssetSources[imported.ID] != reimportedSource {
		t.Fatalf("undo did not restore deleted asset source: value=%q map=%v err=%v", d.project.AssetSources[imported.ID], d.project.AssetSources, err)
	}
}

func TestProjectAssetOBJSourceIsExcludedFromRuntimeAndSaveFingerprint(t *testing.T) {
	project := releaseProjectFixture(t, 12)
	project.Assets = []Asset{{ID: "asset-mesh", Name: "메시", Model: triangleAsset()}}
	project.Version = gameComponentTypesVersion
	project.ComponentTypes = []ComponentTypeDefinition{}
	project.Identity = saveIdentityFixture(t)
	withoutSource := contentHashForTest(t, contentProjectBytes(t, project))
	project.AssetSources = map[string]string{"asset-mesh": "# runtime exclusion marker\nv 0 0 0\nv 1 0 0\nv 0 1 0\nf 1 2 3\n"}
	withSource := contentHashForTest(t, contentProjectBytes(t, project))
	if withSource != withoutSource {
		t.Fatal("authoring-only OBJ source changed the game-content fingerprint")
	}
	runtime, err := marshalGameRuntimeProject(project)
	if err != nil {
		t.Fatal("marshal runtime project:", err)
	}
	if bytes.Contains(runtime, []byte("assetSources")) || bytes.Contains(runtime, []byte("runtime exclusion marker")) {
		t.Fatal("game runtime payload contains original OBJ source text")
	}
	deployed, err := project.nativeDeploymentProject()
	if err != nil {
		t.Fatal("prepare native deployment project:", err)
	}
	if len(deployed.AssetSources) != 0 {
		t.Fatal("native deployment project contains original OBJ source text")
	}

}
