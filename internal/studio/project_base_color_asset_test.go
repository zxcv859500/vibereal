package studioapp

import (
	"strings"
	"testing"
)

func texturedMeshAssetFixture(t *testing.T) (Asset, Asset) {
	t.Helper()
	mesh := triangleAsset()
	mesh.Texcoords = []float64{0, 0, 1, 0, 0, 1}
	image := imageAssetFixture(t, "base color", "image_base", gameUITestPNG(t, 1, 1))
	model := Asset{ID: "mesh_base", Name: "textured mesh", Kind: "mesh", Model: mesh, BaseColorImageID: image.ID, UVOrigin: "top-left"}
	return model, image
}

func baseColorProjectFixture(t *testing.T, version int) GameProject {
	t.Helper()
	project := singleLevel(sample())
	project.Version = version
	project.promoteVersion()
	if err := project.validate(); err != nil {
		t.Fatalf("format-%d fixture invalid (project=%d scene=%d name=%q): %v", version, project.Version, project.Levels[0].Scene.Version, project.Levels[0].Scene.Name, err)
	}
	return project
}

func TestProjectBaseColorImagePersistsAndShipsWithMesh(t *testing.T) {
	mesh, image := texturedMeshAssetFixture(t)
	project := baseColorProjectFixture(t, gameProjectTypedAssetsVersion)
	project.Assets = []Asset{mesh, image}
	project.Levels[0].Scene.Objects = append(project.Levels[0].Scene.Objects, Object{
		ID: "textured_rock", Name: "바위", Type: "rock", Scale: 1, AssetID: mesh.ID,
	})
	project.promoteVersion()
	if project.Version != gameProjectBaseColorAssetsVersion {
		t.Fatalf("base-color material did not promote format: got %d", project.Version)
	}
	if err := project.validate(); err != nil {
		t.Fatal("valid textured project rejected:", err)
	}

	raw, err := project.marshalProjectCore()
	if err != nil {
		t.Fatal("marshal textured project:", err)
	}
	loaded, err := parseProject(raw)
	if err != nil || loaded.Version != gameProjectBaseColorAssetsVersion || loaded.Assets[0].BaseColorImageID != image.ID || loaded.Assets[0].UVOrigin != "top-left" || loaded.Assets[1].PNG != image.PNG {
		t.Fatalf("project round trip lost material or image dependency: version=%d assets=%+v err=%v", loaded.Version, loaded.Assets, err)
	}

	deployed, err := project.nativeDeploymentProject()
	if err != nil {
		t.Fatal("compile textured game:", err)
	}
	if len(deployed.Assets) != 2 || deployed.Assets[0].ID != mesh.ID || deployed.Assets[1].ID != image.ID || deployed.Assets[1].PNG != image.PNG {
		t.Fatalf("game deployment did not retain the mesh and its PNG dependency: %+v", deployed.Assets)
	}

	view, err := project.view(project.ActiveLevelID)
	if err != nil {
		t.Fatal("build textured scene view:", err)
	}
	playback := view.forPlayback()
	if len(playback.Assets) != 2 || playback.Assets[1].ID != image.ID {
		t.Fatalf("per-level runtime omitted the base-color image: %+v", playback.Assets)
	}
}

func TestProjectUVOriginUsesFormat21AndSurvivesRoundTrip(t *testing.T) {
	mesh := triangleAsset()
	mesh.Texcoords = []float64{0, 0, 1, 0, 0, 1}
	project := baseColorProjectFixture(t, gameProjectMeshAttributesVersion)
	project.Assets = []Asset{{ID: "gltf-mesh", Name: "model.glb", Model: mesh, UVOrigin: "top-left"}}
	if err := project.validate(); err == nil {
		t.Fatal("format-19 project accepted UV origin metadata")
	}
	project.promoteVersion()
	if project.Version != gameProjectBaseColorAssetsVersion {
		t.Fatalf("UV origin metadata did not promote format 21: %d", project.Version)
	}
	raw, err := project.marshalProjectCore()
	if err != nil {
		t.Fatal("marshal UV origin project:", err)
	}
	loaded, err := parseProject(raw)
	if err != nil || loaded.Assets[0].UVOrigin != "top-left" {
		t.Fatalf("UV origin did not survive project round-trip: assets=%+v err=%v", loaded.Assets, err)
	}
}

func TestProjectBaseColorImageRejectsInvalidLinksAndProtectsUse(t *testing.T) {
	mesh, image := texturedMeshAssetFixture(t)
	project := baseColorProjectFixture(t, gameProjectBaseColorAssetsVersion)
	project.Assets = []Asset{mesh, image}
	project.promoteVersion()
	if err := project.validate(); err != nil {
		t.Fatal("valid base-color library rejected:", err)
	}

	cases := []struct {
		name, diagnostic string
		mutate           func(*GameProject)
	}{
		{"missing image", "메시 ‘textured mesh’ (ID: mesh_base)의 기본색 텍스처가 PNG 이미지 에셋 ID ‘missing_image’를 찾지 못했습니다", func(p *GameProject) { p.Assets[0].BaseColorImageID = "missing_image" }},
		{"wrong asset type", "기본색 텍스처가 PNG 이미지가 아닌 에셋 ID ‘mesh_base’를 가리킵니다", func(p *GameProject) { p.Assets[0].BaseColorImageID = p.Assets[0].ID }},
		{"missing uv", "메시 ‘textured mesh’ (ID: mesh_base)의 기본색 텍스처에 UV 좌표가 없습니다", func(p *GameProject) { p.Assets[0].Model.Texcoords = nil; p.Assets[0].UVOrigin = "" }},
		{"under-versioned", "프로젝트 형식", func(p *GameProject) { p.Version = gameProjectTypedAssetsVersion }},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			candidate := project.editable()
			testCase.mutate(&candidate)
			if err := candidate.validate(); err == nil {
				t.Fatal("invalid base-color material was accepted")
			} else if !strings.Contains(err.Error(), testCase.diagnostic) {
				t.Fatalf("texture diagnostic = %q, want to contain %q", err, testCase.diagnostic)
			}
		})
	}

	library := Scene{Assets: append([]Asset(nil), project.Assets...)}
	if _, err := library.editAsset(desktopInput{Type: "assetDelete", AssetID: image.ID}); err == nil {
		t.Fatal("a PNG used by a mesh material was deleted")
	}
	if _, err := library.editAsset(desktopInput{Type: "assetBaseColorSet", AssetID: mesh.ID, BaseColorImageID: ""}); err != nil {
		t.Fatal("clearing the base-color image failed:", err)
	}
	if _, err := library.editAsset(desktopInput{Type: "assetBaseColorSet", AssetID: mesh.ID, BaseColorImageID: image.ID}); err != nil || library.Assets[0].BaseColorImageID != image.ID {
		t.Fatalf("assigning a project PNG to a UV mesh failed: %+v %v", library.Assets[0], err)
	}
	if _, err := library.editAsset(desktopInput{Type: "assetBaseColorSet", AssetID: mesh.ID, BaseColorImageID: "missing_image"}); err == nil {
		t.Fatal("an unknown base-color image was assigned")
	}
	withoutUV := Scene{Assets: append([]Asset(nil), project.Assets...)}
	withoutUV.Assets[0].BaseColorImageID = ""
	withoutUV.Assets[0].Model.Texcoords = nil
	if _, err := withoutUV.editAsset(desktopInput{Type: "assetBaseColorSet", AssetID: mesh.ID, BaseColorImageID: image.ID}); err == nil {
		t.Fatal("a PNG was assigned to a mesh without UVs")
	}
	if _, err := library.editAsset(desktopInput{Type: "assetDelete", AssetID: image.ID}); err == nil {
		t.Fatal("a newly assigned base-color image was deleted")
	}
	if _, err := library.editAsset(desktopInput{Type: "assetBaseColorSet", AssetID: mesh.ID, BaseColorImageID: ""}); err != nil {
		t.Fatal("clearing the assigned base-color image failed:", err)
	}
	if _, err := library.editAsset(desktopInput{Type: "assetDelete", AssetID: image.ID}); err != nil {
		t.Fatal("an unreferenced PNG could not be deleted:", err)
	}
}
