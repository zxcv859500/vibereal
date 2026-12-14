package studioapp

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
)

func TestAssetReplaceAndDeleteRewritesMeshReferencesAcrossProjectAndSupportsUndo(t *testing.T) {
	project := assetDedupProjectFixture(t)
	removedID, replacementID := "mesh-duplicate", "mesh-keep"
	project.Assets[1].Model.Vertices[3] = 1.5
	project.AssetSources[removedID] = "# old source\nv 0 0 0\nv 1 0 0\nv 0 1 0\nf 1 2 3\n"
	project.AssetSources[replacementID] = "# replacement source\nv 0 0 0\nv 1 0 0\nv 0 1 0\nf 1 2 3\n"
	project.Prefabs[0].Objects[0].AssetID = removedID
	project.Levels[1].Scene.Objects = append(project.Levels[1].Scene.Objects, Object{
		ID: "other-level-user", Name: "다른 레벨 사용처", Type: "rock", Scale: 1, AssetID: removedID,
	})
	if err := project.validate(); err != nil {
		t.Fatal("replacement fixture invalid:", err)
	}
	d := projectFunctionDesktop(t, project)
	original := bytes.Clone(d.document)

	if err := d.handle(desktopInput{Type: "assetReplaceAndDelete", AssetID: removedID, ReplacementAssetID: replacementID, BaseProjectRevision: "stale"}); err == nil {
		t.Fatal("stale replacement command was accepted")
	}
	if !bytes.Equal(original, d.document) {
		t.Fatal("stale replacement command changed the project")
	}
	if err := d.handle(desktopInput{Type: "assetReplaceAndDelete", AssetID: removedID, ReplacementAssetID: replacementID, BaseProjectRevision: d.projectRevision}); err != nil {
		t.Fatal("mesh references were not replaced:", err)
	}
	if len(d.project.Assets) != len(project.Assets)-1 || d.project.assetPosition(removedID) >= 0 {
		t.Fatal("old mesh was not removed")
	}
	if d.project.AssetSources[removedID] != "" || d.project.AssetSources[replacementID] != project.AssetSources[replacementID] {
		t.Fatal("replacement discarded or inherited the wrong OBJ source")
	}
	for _, level := range d.project.Levels {
		for _, object := range level.Scene.Objects {
			if object.AssetID == removedID {
				t.Fatalf("level %s retains the removed asset ID", level.ID)
			}
		}
	}
	if d.project.Prefabs[0].Objects[0].AssetID != replacementID ||
		string(d.project.PrefabInstances[0].Overrides[0].Value) != `"`+replacementID+`"` {
		t.Fatal("prefab source or instance override did not receive the replacement ID")
	}
	if err := d.project.validate(); err != nil {
		t.Fatal("replacement project failed validation:", err)
	}
	if err := d.handle(desktopInput{Type: "undo"}); err != nil || !bytes.Equal(original, d.document) {
		t.Fatalf("undo did not restore the source references: %v", err)
	}
	if err := d.handle(desktopInput{Type: "redo"}); err != nil || d.project.assetPosition(removedID) >= 0 {
		t.Fatalf("redo did not remove the source asset: %v", err)
	}
}

func TestAssetReplaceAndDeleteRewritesBaseColorDependencies(t *testing.T) {
	project := assetDedupProjectFixture(t)
	removedID, replacementID := "image-duplicate", "image-keep"
	project.Assets[0].NormalImageID = removedID
	project.Assets[0].MetalRoughnessImageID = removedID
	project.promoteVersion()
	project.Assets[3].PNG = base64.StdEncoding.EncodeToString(gameUITestPNG(t, 2, 1))
	if err := project.validate(); err != nil {
		t.Fatal("image replacement fixture invalid:", err)
	}
	d := projectFunctionDesktop(t, project)
	if err := d.handle(desktopInput{Type: "assetReplaceAndDelete", AssetID: removedID, ReplacementAssetID: replacementID, BaseProjectRevision: d.projectRevision}); err != nil {
		t.Fatal("base-color references were not replaced:", err)
	}
	if d.project.assetPosition(removedID) >= 0 {
		t.Fatal("old image remained in the project library")
	}
	for _, asset := range d.project.Assets {
		if asset.assetKind() == "mesh" && (asset.BaseColorImageID == removedID || asset.NormalImageID == removedID || asset.MetalRoughnessImageID == removedID) {
			t.Fatalf("mesh %s retains the deleted PNG reference: %+v", asset.ID, asset)
		}
		if asset.ID == "mesh-keep" && (asset.NormalImageID != replacementID || asset.MetalRoughnessImageID != replacementID) {
			t.Fatalf("texture map references were not redirected: %+v", asset)
		}
	}
	if err := d.project.validate(); err != nil {
		t.Fatal("replaced image dependency failed validation:", err)
	}
}

func TestAssetReplaceAndDeleteRejectsInvalidPairsAndUnusedSources(t *testing.T) {
	project := assetDedupProjectFixture(t)
	before, err := project.portable()
	if err != nil {
		t.Fatal(err)
	}
	for _, pair := range [][2]string{{"image-duplicate", "mesh-keep"}, {"mesh-duplicate", "image-keep"}, {"image-keep", "image-duplicate"}} {
		candidate := project.editable()
		if _, err := candidate.replaceAndDeleteProjectAsset(pair[0], pair[1]); err == nil {
			t.Fatalf("invalid or unused replacement pair was accepted: %v", pair)
		}
		got, err := candidate.portable()
		if err != nil || !bytes.Equal(before, got) {
			t.Fatalf("failed replacement mutated the project for %v: %v", pair, err)
		}
	}
	var decoded map[string]any
	if err := json.Unmarshal(before, &decoded); err != nil || !strings.Contains(string(before), "image-keep") {
		t.Fatal("fixture snapshot unexpectedly changed", err)
	}
}
