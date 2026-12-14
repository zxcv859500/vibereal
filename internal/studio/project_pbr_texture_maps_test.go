package studioapp

import (
	"encoding/json"
	"testing"
)

func TestProjectPBRTextureMapsPromotePersistAndShipWithMesh(t *testing.T) {
	mesh, normal := texturedMeshAssetFixture(t)
	mesh.BaseColorImageID = ""
	mesh.NormalImageID = normal.ID
	metalRoughness := imageAssetFixture(t, "metal roughness", "image_mr", gameUITestPNG(t, 1, 1))
	mesh.MetalRoughnessImageID = metalRoughness.ID
	project := baseColorProjectFixture(t, gameProjectPBRMaterialVersion)
	project.Assets = []Asset{mesh, normal, metalRoughness}
	project.Levels[0].Scene.Objects = append(project.Levels[0].Scene.Objects, Object{
		ID: "mapped_rock", Name: "Mapped rock", Type: "rock", Scale: 1, AssetID: mesh.ID,
	})
	project.promoteVersion()
	if project.Version != gameProjectPBRTextureMapsVersion {
		t.Fatalf("texture maps did not promote project format 26: %d", project.Version)
	}
	if err := project.validate(); err != nil {
		t.Fatal("valid texture-map project rejected:", err)
	}

	portable, err := project.portable()
	if err != nil {
		t.Fatal("serialize texture-map project:", err)
	}
	loaded, err := parseProject(portable)
	if err != nil || loaded.Version != gameProjectPBRTextureMapsVersion || loaded.Assets[0].NormalImageID != normal.ID || loaded.Assets[0].MetalRoughnessImageID != metalRoughness.ID {
		t.Fatalf("project round trip lost texture references: version=%d assets=%+v err=%v", loaded.Version, loaded.Assets, err)
	}

	deployed, err := project.nativeDeploymentProject()
	if err != nil {
		t.Fatal("build deployment project:", err)
	}
	if len(deployed.Assets) != 3 {
		t.Fatalf("deployment omitted mesh texture dependencies: %+v", deployed.Assets)
	}
	view, err := project.view(project.ActiveLevelID)
	if err != nil {
		t.Fatal("build runtime level view:", err)
	}
	if got := view.forPlayback().Assets; len(got) != 3 || got[1].ID != normal.ID || got[2].ID != metalRoughness.ID {
		t.Fatalf("level playback omitted material images: %+v", got)
	}
}

func TestProjectPBRTextureMapsRejectInvalidLinksAndUnderVersion(t *testing.T) {
	mesh, normal := texturedMeshAssetFixture(t)
	mesh.BaseColorImageID = ""
	mesh.NormalImageID = normal.ID
	metalRoughness := imageAssetFixture(t, "metal roughness", "image_mr", gameUITestPNG(t, 1, 1))
	mesh.MetalRoughnessImageID = metalRoughness.ID
	project := baseColorProjectFixture(t, gameProjectPBRTextureMapsVersion)
	project.Assets = []Asset{mesh, normal, metalRoughness}
	project.promoteVersion()
	if err := project.validate(); err != nil {
		t.Fatal("valid texture map references rejected:", err)
	}

	cases := map[string]func(*GameProject){
		"normal missing":             func(p *GameProject) { p.Assets[0].NormalImageID = "missing" },
		"metal roughness wrong kind": func(p *GameProject) { p.Assets[0].MetalRoughnessImageID = p.Assets[0].ID },
		"missing UV":                 func(p *GameProject) { p.Assets[0].Model.Texcoords = nil },
		"under version":              func(p *GameProject) { p.Version = gameProjectPBRMaterialVersion },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			candidate := project.editable()
			mutate(&candidate)
			if err := candidate.validate(); err == nil {
				t.Fatal("invalid texture map contract was accepted")
			}
		})
	}

	if _, err := json.Marshal(Asset{ID: "image", Name: "image", Kind: "image", PNG: normal.PNG, NormalImageID: "mesh"}); err == nil {
		t.Fatal("PNG image asset accepted mesh-only texture references")
	}
	library := Scene{Assets: append([]Asset(nil), project.Assets...)}
	if _, err := library.editAsset(desktopInput{Type: "assetDelete", AssetID: normal.ID}); err == nil {
		t.Fatal("a PNG used by a normal map was deleted")
	}
	if _, err := library.editAsset(desktopInput{Type: "assetPBRTextureMapsSet", AssetID: mesh.ID, NormalImageID: "", MetalRoughnessImageID: ""}); err != nil {
		t.Fatal("texture maps could not be detached:", err)
	}
	if _, err := library.editAsset(desktopInput{Type: "assetDelete", AssetID: normal.ID}); err != nil {
		t.Fatal("unreferenced PNG could not be deleted:", err)
	}
}
