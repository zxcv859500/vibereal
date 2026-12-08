package studioapp

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func imageAssetFixture(t *testing.T, name, id string, pngBytes []byte) Asset {
	t.Helper()
	return Asset{ID: id, Name: name, Kind: "image", PNG: base64.StdEncoding.EncodeToString(pngBytes)}
}

func TestProjectPNGAssetImportReimportAndPortableRoundTrip(t *testing.T) {
	first := gameUITestPNG(t, 8, 4)
	second := gameUITestPNG(t, 3, 7)
	sourceDir := t.TempDir()
	path := filepath.Join(sourceDir, "산.png")
	if err := os.WriteFile(path, first, 0600); err != nil {
		t.Fatal(err)
	}
	scene := sample()
	rawScene, err := json.Marshal(scene)
	if err != nil {
		t.Fatal(err)
	}
	d := &desktop{}
	importedRaw, _, source, err := d.importModelWithSource(context.Background(), rawScene, desktopInput{Type: "assetImport", Path: path})
	if err != nil || source != nil {
		t.Fatalf("PNG import failed: source=%+v err=%v", source, err)
	}
	if err := json.Unmarshal(importedRaw, &scene); err != nil || len(scene.Assets) != 1 {
		t.Fatalf("PNG import did not return one asset: assets=%d err=%v", len(scene.Assets), err)
	}
	asset := scene.Assets[0]
	if asset.Kind != "image" || asset.ID == "" || asset.Name != "산" || asset.PNG != base64.StdEncoding.EncodeToString(first) {
		t.Fatalf("PNG import lost project asset data: %+v", asset)
	}
	if _, err := os.Stat(filepath.Join(sourceDir, asset.ID)); !os.IsNotExist(err) {
		t.Fatal("image asset import unexpectedly created a sidecar file")
	}

	if err := os.WriteFile(path, second, 0600); err != nil {
		t.Fatal(err)
	}
	rawScene, _ = json.Marshal(scene)
	reimportedRaw, _, source, err := d.importModelWithSource(context.Background(), rawScene, desktopInput{Type: "assetReimport", AssetID: asset.ID, Path: path})
	if err != nil || source != nil {
		t.Fatalf("PNG reimport failed: source=%+v err=%v", source, err)
	}
	if err := json.Unmarshal(reimportedRaw, &scene); err != nil || len(scene.Assets) != 1 || scene.Assets[0].ID != asset.ID || scene.Assets[0].PNG != base64.StdEncoding.EncodeToString(second) {
		t.Fatalf("PNG reimport did not preserve identity and replace bytes: %+v err=%v", scene.Assets, err)
	}
	managed := scene
	managed.Assets = append([]Asset(nil), scene.Assets...)
	if _, err := managed.editAsset(desktopInput{Type: "assetPlace", AssetID: asset.ID}); err == nil {
		t.Fatal("PNG image was accepted as a placeable model")
	}
	if _, err := managed.editAsset(desktopInput{Type: "assetRename", AssetID: asset.ID, Name: "새 이미지 이름"}); err != nil || managed.Assets[0].Name != "새 이미지 이름" {
		t.Fatalf("PNG asset rename failed: assets=%+v err=%v", managed.Assets, err)
	}
	if _, err := managed.editAsset(desktopInput{Type: "assetDelete", AssetID: asset.ID}); err != nil || len(managed.Assets) != 0 {
		t.Fatalf("PNG asset delete failed: assets=%+v err=%v", managed.Assets, err)
	}

	project := singleLevel(scene)
	project.Version = 19
	project.promoteVersion()
	if project.Version != gameProjectTypedAssetsVersion || project.Assets[0].Kind != "image" {
		t.Fatalf("image asset did not promote to format 20: version=%d kind=%q", project.Version, project.Assets[0].Kind)
	}
	if err := project.validate(); err != nil {
		t.Fatal("valid image project rejected:", err)
	}
	deployment, err := project.nativeDeploymentProject()
	if err != nil || len(deployment.Assets) != 0 {
		t.Fatalf("unreferenced authoring image leaked into game runtime: assets=%d err=%v", len(deployment.Assets), err)
	}
	raw, err := project.marshalProjectCore()
	if err != nil {
		t.Fatal("marshal image project:", err)
	}
	loaded, err := parseProject(raw)
	if err != nil || loaded.Version != gameProjectTypedAssetsVersion || loaded.Assets[0].PNG != project.Assets[0].PNG {
		t.Fatalf("PNG asset core round trip failed: version=%d err=%v", loaded.Version, err)
	}
	bundle, err := encodeProjectBundle(raw)
	if err != nil {
		t.Fatal("encode image project bundle:", err)
	}
	portable, err := decodeProjectBundle(bundle)
	if err != nil {
		t.Fatal("decode image project bundle:", err)
	}
	loaded, err = parseProject(portable)
	if err != nil || loaded.Assets[0].PNG != project.Assets[0].PNG || loaded.Assets[0].Kind != "image" {
		t.Fatalf("PNG asset bundle round trip failed: %+v err=%v", loaded.Assets, err)
	}
	if bytes.Contains(raw, []byte(path)) {
		t.Fatal("imported source path was persisted in the project")
	}
}

func TestProjectPNGAssetRejectsInvalidContracts(t *testing.T) {
	valid := imageAssetFixture(t, "image", "image_1", gameUITestPNG(t, 1, 1))
	project := componentTypesProjectFixture()
	project.Version = gameProjectTypedAssetsVersion
	project.Assets = []Asset{valid}
	project.promoteVersion()
	if err := project.validate(); err != nil {
		t.Fatal("valid typed image rejected:", err)
	}

	for name, mutate := range map[string]func(*GameProject){
		"missing kind": func(p *GameProject) { p.Assets[0].Kind = "" },
		"bad base64":   func(p *GameProject) { p.Assets[0].PNG = "%%%" },
		"wrong png":    func(p *GameProject) { p.Assets[0].PNG = base64.StdEncoding.EncodeToString([]byte("not png")) },
		"mesh payload": func(p *GameProject) { p.Assets[0].Model = triangleAsset() },
		"unsupported kind": func(p *GameProject) {
			p.Assets[0].Kind = "texture"
		},
		"mesh reference": func(p *GameProject) { p.Levels[0].Scene.Objects[0].AssetID = p.Assets[0].ID },
	} {
		t.Run(name, func(t *testing.T) {
			candidate := project.editable()
			mutate(&candidate)
			if err := candidate.validate(); err == nil {
				t.Fatal("invalid image asset contract accepted")
			}
		})
	}

	underVersioned := project.editable()
	underVersioned.Version = gameProjectMeshAttributesVersion
	if err := underVersioned.validate(); err == nil {
		t.Fatal("format 19 accepted an image asset")
	}
	underVersionedRaw, err := underVersioned.marshalProjectCore()
	if err != nil {
		t.Fatal("marshal under-versioned fixture:", err)
	}
	if _, err := parseProject(underVersionedRaw); err == nil {
		t.Fatal("format 19 JSON with a typed image asset was accepted")
	}
}
