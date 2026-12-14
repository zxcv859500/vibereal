package studioapp

import (
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"
)

func pbrFloat(value float64) *float64 { return &value }

func pbrProjectFixture(t *testing.T) GameProject {
	t.Helper()
	project := baseColorProjectFixture(t, gameProjectCameraModeVersion)
	mesh := triangleAsset()
	project.Assets = []Asset{{ID: "pbr_mesh", Name: "PBR mesh", Kind: "mesh", Model: mesh}}
	project.Levels[0].Scene.Objects = append(project.Levels[0].Scene.Objects, Object{
		ID: "pbr_rock", Name: "PBR rock", Type: "rock", Scale: 1, AssetID: "pbr_mesh",
	})
	return project
}

func TestProjectPBRMaterialPromotesAndRoundTrips(t *testing.T) {
	project := pbrProjectFixture(t)
	project.Assets[0].Roughness = pbrFloat(0)
	project.Assets[0].Metalness = pbrFloat(1)
	if err := project.validate(); err == nil {
		t.Fatal("format-24 project accepted PBR material fields")
	}
	project.promoteVersion()
	if project.Version != gameProjectPBRMaterialVersion {
		t.Fatalf("PBR material did not promote the project format: got %d", project.Version)
	}
	if err := project.validate(); err != nil {
		t.Fatalf("valid format-25 PBR project rejected: %v (version=%d prefabs=%#v instances=%#v orders=%#v)", err, project.Version, project.Prefabs, project.PrefabInstances, project.PrefabRuleOrders)
	}

	raw, err := project.marshalProjectCore()
	if err != nil {
		t.Fatal("marshal PBR project:", err)
	}
	loaded, err := parseProject(raw)
	if err != nil || loaded.Version != gameProjectPBRMaterialVersion || len(loaded.Assets) != 1 || loaded.Assets[0].Roughness == nil || *loaded.Assets[0].Roughness != 0 || loaded.Assets[0].Metalness == nil || *loaded.Assets[0].Metalness != 1 {
		t.Fatalf("PBR fields did not round trip, version=%d assets=%+v err=%v", loaded.Version, loaded.Assets, err)
	}

	loaded.Assets[0].Metalness = pbrFloat(.4)
	portable, err := loaded.portable()
	if err != nil {
		t.Fatal("write portable PBR project:", err)
	}
	if !strings.Contains(string(portable), `"version":25`) || !strings.Contains(string(portable), `"metalness":0.4`) {
		t.Fatalf("portable PBR project omitted its format or material setting: %s", portable)
	}
}

func TestProjectPBRMaterialRejectsUnderVersionAndInvalidKinds(t *testing.T) {
	project := pbrProjectFixture(t)
	project.Assets[0].Roughness = pbrFloat(.5)
	raw, err := json.Marshal(project)
	if err != nil {
		t.Fatal("marshal under-version fixture:", err)
	}
	var underVersion GameProject
	if err := json.Unmarshal(raw, &underVersion); err == nil || !strings.Contains(err.Error(), "형식 25") {
		t.Fatalf("under-versioned PBR project was not rejected clearly: %v", err)
	}

	for _, asset := range []Asset{
		{ID: "image", Name: "image", Kind: "image", PNG: "iVBORw0KGgo=", Roughness: pbrFloat(.5)},
		{ID: "audio", Name: "audio", Kind: "audio", AudioWAV: "AA==", Metalness: pbrFloat(.5)},
	} {
		if _, err := json.Marshal(asset); err == nil {
			t.Fatalf("non-mesh asset accepted PBR material fields: kind=%s", asset.Kind)
		}
	}
	for name, value := range map[string]float64{"roughness": math.NaN(), "metalness": 1.01} {
		asset := Asset{ID: "mesh", Name: "mesh", Kind: "mesh", Model: triangleAsset()}
		if name == "roughness" {
			asset.Roughness = pbrFloat(value)
		} else {
			asset.Metalness = pbrFloat(value)
		}
		if err := asset.validateStructure(); err == nil {
			t.Fatalf("invalid %s value accepted: %v", name, value)
		}
	}
}

func TestSavegameContentHashIncludesPBRMaterialValues(t *testing.T) {
	project := pbrProjectFixture(t)
	project.Assets[0].Roughness = pbrFloat(.2)
	project.Assets[0].Metalness = pbrFloat(.7)
	project.promoteVersion()
	first, err := project.marshalProjectCore()
	if err != nil {
		t.Fatal("marshal PBR savegame source:", err)
	}
	firstHash, err := savegameContentHash(first)
	if err != nil {
		t.Fatal("hash PBR savegame source:", err)
	}
	project.Assets[0].Roughness = pbrFloat(.8)
	second, err := project.marshalProjectCore()
	if err != nil {
		t.Fatal("marshal changed PBR savegame source:", err)
	}
	secondHash, err := savegameContentHash(second)
	if err != nil {
		t.Fatal("hash changed PBR savegame source:", err)
	}
	if firstHash == secondHash {
		t.Fatal("changing visible PBR settings did not change the savegame content fingerprint")
	}
}

func TestGameReleaseHTMLExportsPBRMeshMaterial(t *testing.T) {
	project := pbrProjectFixture(t)
	project.Assets[0].Roughness = pbrFloat(.23)
	project.Assets[0].Metalness = pbrFloat(.81)
	project.promoteVersion()
	if err := project.validate(); err != nil {
		t.Fatal("valid PBR release project rejected:", err)
	}

	page, err := (&studio{files: os.DirFS("../../web")}).exportGame(project)
	if err != nil {
		t.Fatal("export PBR project to standalone HTML:", err)
	}
	var payload struct {
		Version int     `json:"version"`
		Assets  []Asset `json:"assets"`
	}
	if err := json.Unmarshal(htmlReleasePayload(t, page), &payload); err != nil {
		t.Fatal("decode standalone runtime payload:", err)
	}
	if payload.Version != 13 || len(payload.Assets) != 1 || payload.Assets[0].Roughness == nil || *payload.Assets[0].Roughness != .23 || payload.Assets[0].Metalness == nil || *payload.Assets[0].Metalness != .81 {
		t.Fatalf("HTML runtime did not preserve supported PBR values: version=%d assets=%+v", payload.Version, payload.Assets)
	}
}
