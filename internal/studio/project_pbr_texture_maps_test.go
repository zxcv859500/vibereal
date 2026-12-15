package studioapp

import (
	"encoding/json"
	"fmt"
	"strings"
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

	cases := []struct {
		name, diagnostic string
		mutate           func(*GameProject)
	}{
		{"normal missing", "메시 ‘textured mesh’ (ID: mesh_base)의 법선 텍스처가 PNG 이미지 에셋 ID ‘missing’를 찾지 못했습니다", func(p *GameProject) { p.Assets[0].NormalImageID = "missing" }},
		{"metal roughness wrong kind", "금속·거칠기 텍스처가 PNG 이미지가 아닌 에셋 ID ‘mesh_base’를 가리킵니다", func(p *GameProject) { p.Assets[0].MetalRoughnessImageID = p.Assets[0].ID }},
		{"missing UV with origin", "메시 ‘textured mesh’ (ID: mesh_base)의 법선 텍스처에 UV 좌표가 없습니다", func(p *GameProject) { p.Assets[0].Model.Texcoords = nil }},
		{"under version", "프로젝트 형식 26", func(p *GameProject) { p.Version = gameProjectPBRMaterialVersion }},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			candidate := project.editable()
			testCase.mutate(&candidate)
			if err := candidate.validate(); err == nil {
				t.Fatal("invalid texture map contract was accepted")
			} else if !strings.Contains(err.Error(), testCase.diagnostic) {
				t.Fatalf("texture diagnostic = %q, want to contain %q", err, testCase.diagnostic)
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

func TestProjectPBRTextureDiagnosticsListAndBoundBrokenLinks(t *testing.T) {
	base, _ := texturedMeshAssetFixture(t)
	assets := make([]Asset, 6)
	for i := range assets {
		assets[i] = base
		assets[i].ID = fmt.Sprintf("mesh_%d", i)
		assets[i].Name = fmt.Sprintf("mesh %d", i)
		assets[i].BaseColorImageID = fmt.Sprintf("base_%d", i)
		assets[i].NormalImageID = fmt.Sprintf("normal_%d", i)
		assets[i].MetalRoughnessImageID = fmt.Sprintf("metal_%d", i)
	}
	_, err := indexAssets(assets)
	if err == nil {
		t.Fatal("missing texture references were accepted")
	}
	message := err.Error()
	if got := strings.Count(message, "를 찾지 못했습니다"); got != maxPBRTextureLinkDiagnostics {
		t.Fatalf("diagnostic list has %d missing links, want %d: %s", got, maxPBRTextureLinkDiagnostics, message)
	}
	if !strings.Contains(message, "base_0") || !strings.Contains(message, "normal_0") || !strings.Contains(message, "metal_0") || !strings.Contains(message, "mesh_5") || !strings.Contains(message, "그 외 진단 2건") {
		t.Fatalf("bounded diagnostic summary lost expected entries or omitted count: %s", message)
	}
}

func TestProjectPBRTextureDiagnosticsIdentifyNonMeshAsset(t *testing.T) {
	mesh, image := texturedMeshAssetFixture(t)
	project := baseColorProjectFixture(t, gameProjectPBRTextureMapsVersion)
	project.Assets = []Asset{
		mesh,
		image,
		{ID: "audio_bad", Name: "invalid audio", Kind: "audio", BaseColorImageID: "missing_image"},
	}
	project.promoteVersion()
	err := project.validate()
	if err == nil || !strings.Contains(err.Error(), "에셋 ‘invalid audio’ (ID: audio_bad)의 기본색 텍스처는 정적 메시 에셋에만 연결할 수 있습니다") {
		t.Fatalf("non-mesh texture link diagnostic = %v", err)
	}
}
