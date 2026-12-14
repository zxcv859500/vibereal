package studioapp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
)

func assetDedupProjectFixture(t *testing.T) GameProject {
	t.Helper()
	project := prefabCoreProject(t)
	model := triangleAsset()
	model.Name = "원본 A.obj"
	model.Texcoords = []float64{0, 0, 1, 0, 0, 1}
	image := imageAssetFixture(t, "타일", "image-keep", gameUITestPNG(t, 1, 1))
	imageDuplicate := image
	imageDuplicate.ID = "image-duplicate"
	imageDuplicate.Name = "타일 복사본"
	mesh := Asset{ID: "mesh-keep", Name: "메시", Model: model, BaseColorImageID: imageDuplicate.ID, UVOrigin: "top-left"}
	meshDuplicate := mesh
	meshDuplicate.ID = "mesh-duplicate"
	meshDuplicate.Name = "메시 복사본"
	meshDuplicate.Model.Name = "원본 B.obj"
	project.Assets = []Asset{mesh, meshDuplicate, image, imageDuplicate}
	project.AssetSources = map[string]string{
		mesh.ID:          "v 0 0 0\nv 1 0 0\nv 0 1 0\nf 1 2 3\n",
		meshDuplicate.ID: "v 0 0 0\nv 1 0 0\nv 0 1 0\nf 1 2 3\n",
	}
	project.Prefabs[0].Objects[0].AssetID = mesh.ID
	project.PrefabInstances[0].Overrides = []PrefabOverride{{Kind: "object", SourceID: "door", Path: []string{"assetId"}, Value: json.RawMessage(`"mesh-duplicate"`)}}
	project.Levels[0].Scene.Objects = append(project.Levels[0].Scene.Objects, Object{
		ID: "mesh-user", Name: "메시 사용자", Type: "rock", Scale: 1, AssetID: meshDuplicate.ID,
	})
	project.Version = gameProjectBaseColorAssetsVersion
	project.promoteVersion()
	if err := project.validate(); err != nil {
		t.Fatalf("asset dedup fixture invalid: %v", err)
	}
	return project
}

func TestProjectAssetDedupHashesContentAndPreservesSources(t *testing.T) {
	project := assetDedupProjectFixture(t)
	summaries, err := project.projectAssetDedupSummaries()
	if err != nil {
		t.Fatal(err)
	}
	for _, pair := range [][2]string{{"mesh-keep", "mesh-duplicate"}, {"image-keep", "image-duplicate"}} {
		if summaries[pair[0]].SHA256 == "" || summaries[pair[0]].SHA256 != summaries[pair[1]].SHA256 ||
			summaries[pair[0]].DuplicateCount != 1 || summaries[pair[1]].DuplicateCount != 1 {
			t.Fatalf("content duplicates not grouped deterministically: %s=%+v %s=%+v", pair[0], summaries[pair[0]], pair[1], summaries[pair[1]])
		}
	}
	duplicateIDs, err := project.projectAssetDedupDuplicateIDs("mesh-keep")
	if err != nil || !reflect.DeepEqual(duplicateIDs, []string{"mesh-duplicate"}) {
		t.Fatalf("selected duplicate IDs not derived: %v err=%v", duplicateIDs, err)
	}

	changedName := project.editable()
	changedName.Assets[1].Name = "다른 표시 이름"
	changedName.Assets[1].Model.Name = "다른 파일명.obj"
	if changed, _ := changedName.projectAssetDedupSummaries(); changed["mesh-keep"].SHA256 != summaries["mesh-keep"].SHA256 {
		t.Fatal("display or imported file names changed content identity")
	}

	changedMaterial := project.editable()
	changedMaterial.Assets[1].BaseColorImageID = "image-keep"
	if changed, _ := changedMaterial.projectAssetDedupSummaries(); changed["mesh-keep"].SHA256 == changed["mesh-duplicate"].SHA256 {
		t.Fatal("different material dependencies were treated as identical")
	}

	changedPBRMaterial := project.editable()
	metalness := 0.4
	changedPBRMaterial.Assets[1].Metalness = &metalness
	if changed, _ := changedPBRMaterial.projectAssetDedupSummaries(); changed["mesh-keep"].SHA256 == changed["mesh-duplicate"].SHA256 {
		t.Fatal("different roughness/metalness settings were treated as identical")
	}

	changedSource := project.editable()
	changedSource.AssetSources["mesh-duplicate"] += "# different source\n"
	if changed, _ := changedSource.projectAssetDedupSummaries(); changed["mesh-keep"].SHA256 == changed["mesh-duplicate"].SHA256 {
		t.Fatal("different retained OBJ sources were treated as identical")
	}
}

func TestProjectAssetDedupSummaryPayloadStaysLinearForLargeDuplicateGroups(t *testing.T) {
	const assetCount = 2048
	model := triangleAsset()
	project := GameProject{Assets: make([]Asset, assetCount)}
	for i := range project.Assets {
		project.Assets[i] = Asset{ID: fmt.Sprintf("mesh-%04d", i), Name: "중복 메시", Model: model}
	}
	summaries, err := project.projectAssetDedupSummaries()
	if err != nil {
		t.Fatal(err)
	}
	for id, summary := range summaries {
		if summary.DuplicateCount != assetCount-1 || summary.SHA256 == "" {
			t.Fatalf("large duplicate group summary is incomplete for %s: %+v", id, summary)
		}
	}
	encoded, err := json.Marshal(summaries)
	if err != nil {
		t.Fatal(err)
	}
	if len(encoded) > 512*1024 || bytes.Contains(encoded, []byte(`"duplicateIds"`)) {
		t.Fatalf("state summary expanded duplicate IDs quadratically: %d bytes", len(encoded))
	}
}

func TestAssetDedupRewritesReferencesAtomicallyAndSupportsUndo(t *testing.T) {
	project := assetDedupProjectFixture(t)
	d := projectFunctionDesktop(t, project)
	original := bytes.Clone(d.document)
	if info := d.assetDedupState(); info["mesh-keep"].DuplicateCount != 1 || info["mesh-keep"].SHA256 == "" {
		t.Fatalf("state did not publish duplicate preview: %+v", info["mesh-keep"])
	}
	if err := d.handle(desktopInput{Type: "assetDeduplicate", AssetID: "image-keep", BaseProjectRevision: "stale"}); err == nil {
		t.Fatal("stale asset library was accepted")
	}
	if !bytes.Equal(original, d.document) {
		t.Fatal("stale command changed the project")
	}
	if err := d.handle(desktopInput{Type: "assetDeduplicate", AssetID: "image-keep", BaseProjectRevision: d.projectRevision}); err != nil {
		t.Fatal("image dedup failed:", err)
	}
	if len(d.project.Assets) != 3 || d.project.Assets[0].BaseColorImageID != "image-keep" || d.project.Assets[1].BaseColorImageID != "image-keep" {
		t.Fatalf("image references were not moved to the kept ID: %+v", d.project.Assets)
	}
	if err := d.handle(desktopInput{Type: "assetDeduplicate", AssetID: "mesh-keep", BaseProjectRevision: d.projectRevision}); err != nil {
		t.Fatal("mesh dedup failed:", err)
	}
	if len(d.project.Assets) != 2 || d.project.Assets[0].ID != "mesh-keep" || d.project.AssetSources["mesh-keep"] == "" || len(d.project.AssetSources) != 1 {
		t.Fatalf("duplicate mesh/source was not consolidated: assets=%+v sources=%v", d.project.Assets, d.project.AssetSources)
	}
	if d.project.Levels[0].Scene.Objects[len(d.project.Levels[0].Scene.Objects)-1].AssetID != "mesh-keep" ||
		d.project.Prefabs[0].Objects[0].AssetID != "mesh-keep" ||
		string(d.project.PrefabInstances[0].Overrides[0].Value) != `"mesh-keep"` {
		t.Fatal("level, prefab, or instance override retained a removed asset ID")
	}
	if err := d.project.validate(); err != nil {
		t.Fatal("consolidated project no longer validates:", err)
	}
	merged := bytes.Clone(d.document)
	for i := 0; i < 2; i++ {
		if err := d.handle(desktopInput{Type: "undo"}); err != nil {
			t.Fatal("undo failed:", err)
		}
	}
	if !bytes.Equal(original, d.document) {
		t.Fatal("undo did not restore original duplicate assets and references")
	}
	for i := 0; i < 2; i++ {
		if err := d.handle(desktopInput{Type: "redo"}); err != nil {
			t.Fatal("redo failed:", err)
		}
	}
	if !bytes.Equal(merged, d.document) {
		t.Fatal("redo did not restore consolidated asset project")
	}
}

func TestRewriteAssetReferenceFieldsKeepsJSONNumberPrecision(t *testing.T) {
	root, err := decodeAssetProjectJSON([]byte(`{"assetId":"drop","nested":[{"baseColorImageId":"drop"}],"numeric":1.0}`))
	if err != nil {
		t.Fatal(err)
	}
	if count := rewriteAssetReferenceFields(root, map[string]bool{"drop": true}, "keep"); count != 2 {
		t.Fatalf("rewrote %d references, want 2", count)
	}
	encoded, err := json.Marshal(root)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(encoded, []byte(`"numeric":1.0`)) || bytes.Contains(encoded, []byte(`"assetId":"drop"`)) {
		t.Fatalf("reference rewriting changed numeric fidelity or retained old ID: %s", encoded)
	}
}
