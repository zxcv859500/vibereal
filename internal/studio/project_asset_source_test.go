package studioapp

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"testing"
	"time"
)

func TestProjectAssetOBJSourceCommitUndoDeleteAndRedo(t *testing.T) {
	project := sharedFunctionProject(t)
	project.Assets = []Asset{{ID: "existing-mesh", Name: "기존 메시", Model: triangleAsset()}}
	project.Identity = saveIdentityFixture(t)
	d := projectFunctionDesktop(t, project)

	scene := mustProjectView(t, d.project, d.project.ActiveLevelID)
	scene.addAsset(triangleAsset())
	imported := &scene.Assets[len(scene.Assets)-1]
	imported.BundleFolder = "models/imported"
	source := "# retained source\nv 0 0 0\nv 1 0 0\nv 0 1 0\nf 1 2 3\n"
	raw, err := json.Marshal(scene)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.changeWithAssetSource(raw, "가져옴", "assetImport", nil, &assetSourceUpdate{AssetID: imported.ID, Text: source}); err != nil {
		t.Fatal("import transaction failed:", err)
	}
	if d.project.Version != gameProjectAssetBundleFoldersVersion || d.project.AssetSources[imported.ID] != source || d.project.Assets[len(d.project.Assets)-1].BundleFolder != "models/imported" {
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
	if d.project.AssetSources[imported.ID] != reimportedSource || d.project.Assets[len(d.project.Assets)-1].BundleFolder != "models/imported" {
		t.Fatal("reimport did not replace the original OBJ text while preserving its storage folder")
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

func TestProjectAssetBundleFolderIsAuthoringOnly(t *testing.T) {
	project := releaseProjectFixture(t, gameUIProjectVersion)
	project.Version = gameComponentTypesVersion
	project.ComponentTypes = []ComponentTypeDefinition{}
	project.Version = gameProjectBaseColorAssetsVersion
	project.Identity = saveIdentityFixture(t)
	project.Assets = []Asset{{ID: "asset-mesh", Name: "메시", Model: triangleAsset()}}
	project.Levels[0].Scene.Objects[0].AssetID = "asset-mesh"
	project.promoteVersion()
	withoutFolder := project.editable()
	withoutFolder.Version = gameProjectAssetBundleFoldersVersion
	baseline := contentHashForTest(t, contentProjectBytes(t, withoutFolder))

	project.Assets[0].BundleFolder = "props/wood"
	project.promoteVersion()
	if got := contentHashForTest(t, contentProjectBytes(t, project)); got != baseline {
		t.Fatal("moving an asset changed the game-content fingerprint")
	}
	runtime, err := marshalGameRuntimeProject(project)
	if err != nil {
		t.Fatal("marshal runtime project:", err)
	}
	if bytes.Contains(runtime, []byte("bundleFolder")) {
		t.Fatal("runtime payload contains editor-only asset storage paths")
	}
	loaded, err := unmarshalGameRuntimeProject(runtime)
	if err != nil || loaded.Version != gameProjectBaseColorAssetsVersion || loaded.Assets[0].BundleFolder != "" {
		t.Fatalf("runtime project retained asset storage metadata: version=%d folder=%q err=%v", loaded.Version, loaded.Assets[0].BundleFolder, err)
	}
	deployed, err := project.nativeDeploymentProject()
	if err != nil || deployed.Version != gameProjectBaseColorAssetsVersion {
		t.Fatalf("native deployment retained editor-only project format: version=%d err=%v", deployed.Version, err)
	}
	for _, asset := range deployed.Assets {
		if asset.BundleFolder != "" {
			t.Fatalf("native deployment retained editor-only asset storage metadata: %+v", asset)
		}
	}
}

func TestProjectMeshAttributesAffectSaveFingerprint(t *testing.T) {
	project := releaseProjectFixture(t, gameUIProjectVersion)
	project.Version = gameComponentTypesVersion
	project.ComponentTypes = []ComponentTypeDefinition{}
	project.Version = gameProjectMeshAttributesVersion
	mesh := triangleAsset()
	mesh.Normals = []float64{0, 0, 1, 0, 0, 1, 0, 0, 1}
	mesh.Texcoords = []float64{0, 0, 1, 0, 0, 1}
	project.Assets = []Asset{{ID: "asset-mesh", Name: "메시", Model: mesh}}
	project.promoteVersion()
	baseline := contentHashForTest(t, contentProjectBytes(t, project))

	withoutNormals := project.editable()
	withoutNormals.Assets[0].Model.Normals = nil
	if got := contentHashForTest(t, contentProjectBytes(t, withoutNormals)); got == baseline {
		t.Fatal("mesh normals were omitted from the game-content fingerprint")
	}

	withoutUV := project.editable()
	withoutUV.Assets[0].Model.Texcoords = nil
	if got := contentHashForTest(t, contentProjectBytes(t, withoutUV)); got == baseline {
		t.Fatal("mesh UV coordinates were omitted from the game-content fingerprint")
	}
}

func TestDesktopOBJSourceEditorReadsWithoutBroadcastingAndEditsThroughOBJWorker(t *testing.T) {
	project := sharedFunctionProject(t)
	project.Version = gameProjectAssetSourceVersion
	project.Assets = []Asset{{ID: "editable-mesh", Name: "편집 메시", Model: triangleAsset()}}
	originalSource := "# original\nv 0 0 0\nv 1 0 0\nv 0 1 0\nf 1 2 3\n"
	project.AssetSources = map[string]string{"editable-mesh": originalSource}
	project.promoteVersion()
	d := projectFunctionDesktop(t, project)
	var output bytes.Buffer
	d.wire = newDesktopWriter(&output)
	if err := d.handle(desktopInput{Type: "assetSourceGet", AssetID: "editable-mesh", BaseProjectRevision: d.projectRevision}); err != nil {
		t.Fatal("get source:", err)
	}
	if err := d.wire.finish(time.Second); err != nil {
		t.Fatal(err)
	}
	var packet map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(output.Bytes()), &packet); err != nil {
		t.Fatal("decode editor packet:", err)
	}
	if packet["type"] != "assetSourceEditor" || packet["assetId"] != "editable-mesh" || packet["sourceText"] != originalSource || packet["baseProjectRevision"] != d.projectRevision {
		t.Fatalf("source editor packet is incomplete: %#v", packet)
	}
	output.Reset()
	d.wire = newDesktopWriter(&output)
	d.state("검사")
	if err := d.wire.finish(time.Second); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(output.Bytes(), []byte(originalSource)) || !bytes.Contains(output.Bytes(), []byte(`"assetSourceIds":["editable-mesh"]`)) {
		t.Fatal("state must advertise source availability without broadcasting original text")
	}

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	d.ctx = ctx
	d.app.jobs = jobGroup{}
	d.app.jobSlots = make(chan struct{}, 1)
	d.app.files = os.DirFS("../../web")
	workerWire := newDesktopWriter(io.Discard)
	d.wire = workerWire
	t.Cleanup(func() {
		if err := workerWire.finish(time.Second); err != nil {
			t.Error(err)
		}
	})
	if err := d.handle(desktopInput{Type: "assetSourceEdit", AssetID: "editable-mesh", BaseProjectRevision: "stale", SourceText: originalSource}); err == nil {
		t.Fatal("stale OBJ source revision was accepted")
	}
	updatedSource := "# edited\nv 0 0 0\nv 2 0 0\nv 0 2 0\nf 1 2 3\n"
	if err := d.handle(desktopInput{Type: "assetSourceEdit", AssetID: "editable-mesh", BaseProjectRevision: d.projectRevision, SourceText: updatedSource}); err != nil {
		t.Fatal("start source edit:", err)
	}
	select {
	case result := <-d.results:
		if result.err != nil {
			t.Fatal("OBJ worker rejected valid source:", result.err)
		}
		if result.kind != "assetSourceEdit" || result.assetSource == nil || result.assetSource.AssetID != "editable-mesh" || result.assetSource.Text != updatedSource {
			t.Fatalf("source update missing from worker result: %#v", result)
		}
		var scene Scene
		if err := json.Unmarshal(result.raw, &scene); err != nil {
			t.Fatal("decode edited scene:", err)
		}
		asset := scene.Assets[scene.assetPosition("editable-mesh")]
		if len(asset.Model.Vertices) != 9 || asset.Model.Vertices[7] != 2 || asset.Model.Vertices[7] == triangleAsset().Vertices[7] {
			t.Fatalf("OBJ worker did not parse replacement geometry: %+v", asset.Model)
		}
		d.finish(result)
	case <-time.After(5 * time.Second):
		t.Fatal("OBJ source editor did not receive worker result")
	}
	if d.project.AssetSources["editable-mesh"] != updatedSource || len(d.undo) != 1 {
		t.Fatal("valid OBJ edit did not save source and mesh as one undoable project change")
	}
	cancelPendingMesh := func() {
		if d.cancelMesh != nil {
			d.cancelMesh()
			d.cancelMesh = nil
		}
	}
	cancelPendingMesh()
	if err := d.handle(desktopInput{Type: "undo"}); err != nil || d.project.AssetSources["editable-mesh"] != originalSource {
		t.Fatal("undo did not restore the previous OBJ source:", err)
	}
	cancelPendingMesh()
	if err := d.handle(desktopInput{Type: "redo"}); err != nil || d.project.AssetSources["editable-mesh"] != updatedSource {
		t.Fatal("redo did not restore the edited OBJ source:", err)
	}
	cancelPendingMesh()
	if d.cancelEdit != nil {
		d.cancelEdit()
		d.cancelEdit = nil
	}
	before := bytes.Clone(d.document)
	invalidSource := "# broken face reference\nv 0 0 0\nf 1 2 3\n"
	if err := d.handle(desktopInput{Type: "assetSourceEdit", AssetID: "editable-mesh", BaseProjectRevision: d.projectRevision, SourceText: invalidSource}); err != nil {
		t.Fatal("start invalid source check:", err)
	}
	select {
	case result := <-d.results:
		if result.err == nil {
			t.Fatal("invalid OBJ source was accepted")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("invalid OBJ source check did not return")
	}
	if !bytes.Equal(d.document, before) || d.project.AssetSources["editable-mesh"] != updatedSource {
		t.Fatal("invalid OBJ source changed the project document")
	}
	if d.cancelEdit != nil {
		d.cancelEdit()
		d.cancelEdit = nil
	}
}
