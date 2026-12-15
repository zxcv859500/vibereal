package studioapp

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestProjectPBRAlphaModePromotesAndRoundTrips(t *testing.T) {
	mesh, image := texturedMeshAssetFixture(t)
	mesh.BaseColorImageID = image.ID
	mesh.AlphaMode = "MASK"
	mesh.AlphaCutoff = pbrFloat(.37)
	project := baseColorProjectFixture(t, gameProjectPBRTextureMapsVersion)
	project.Assets = []Asset{mesh, image}
	project.Levels[0].Scene.Objects = append(project.Levels[0].Scene.Objects, Object{
		ID: "alpha_rock", Name: "Alpha rock", Type: "rock", Scale: 1, AssetID: mesh.ID,
	})
	project.promoteVersion()
	if project.Version != gameProjectPBRAlphaModeVersion {
		t.Fatalf("alpha material did not promote project format 27: %d", project.Version)
	}
	if err := project.validate(); err != nil {
		t.Fatalf("valid alpha-mode project rejected: %v", err)
	}

	portable, err := project.portable()
	if err != nil {
		t.Fatal("serialize alpha-mode project:", err)
	}
	if !strings.Contains(string(portable), `"version":27`) || !strings.Contains(string(portable), `"alphaMode":"MASK"`) || !strings.Contains(string(portable), `"alphaCutoff":0.37`) {
		t.Fatalf("portable project omitted alpha format or values: %s", portable)
	}
	loaded, err := parseProject(portable)
	if err != nil || loaded.Version != gameProjectPBRAlphaModeVersion || loaded.Assets[0].AlphaMode != "MASK" || loaded.Assets[0].AlphaCutoff == nil || *loaded.Assets[0].AlphaCutoff != .37 {
		t.Fatalf("alpha settings did not round trip: version=%d asset=%+v err=%v", loaded.Version, loaded.Assets[0], err)
	}
	view, err := loaded.view(loaded.ActiveLevelID)
	if err != nil || len(view.Assets) != 2 || view.Assets[0].AlphaMode != "MASK" {
		t.Fatalf("runtime level view lost alpha settings or image dependency: assets=%+v err=%v", view.Assets, err)
	}
}

func TestProjectPBRAlphaModeClearsWhenBaseColorImageIsRemoved(t *testing.T) {
	mesh, image := texturedMeshAssetFixture(t)
	mesh.BaseColorImageID = image.ID
	mesh.AlphaMode = "MASK"
	mesh.AlphaCutoff = pbrFloat(.37)
	project := baseColorProjectFixture(t, gameProjectPBRAlphaModeVersion)
	project.Assets = []Asset{mesh, image}
	if err := project.validate(); err != nil {
		t.Fatal("valid format-27 alpha material rejected:", err)
	}

	library := Scene{Assets: append([]Asset(nil), project.Assets...)}
	if _, err := library.editAsset(desktopInput{Type: "assetBaseColorSet", AssetID: mesh.ID, BaseColorImageID: ""}); err != nil {
		t.Fatal("clearing the base-color image failed:", err)
	}
	cleared := library.Assets[0]
	if cleared.BaseColorImageID != "" || cleared.AlphaMode != "" || cleared.AlphaCutoff != nil {
		t.Fatalf("clearing the base-color image retained dependent alpha settings: %+v", cleared)
	}
	project.Assets = library.Assets
	if err := project.validate(); err != nil {
		t.Fatalf("format-27 project rejected after clearing the base-color image: %v", err)
	}
}

func TestProjectPBRAlphaModeRejectsInvalidValuesAndUnderVersion(t *testing.T) {
	mesh, image := texturedMeshAssetFixture(t)
	mesh.BaseColorImageID = image.ID
	project := baseColorProjectFixture(t, gameProjectPBRAlphaModeVersion)
	project.Assets = []Asset{mesh, image}
	project.Assets[0].AlphaMode = "BLEND"
	if err := project.validate(); err != nil {
		t.Fatalf("valid BLEND material rejected: %v", err)
	}

	cases := map[string]func(*GameProject){
		"under version": func(p *GameProject) { p.Version = gameProjectPBRTextureMapsVersion },
		"unknown mode":  func(p *GameProject) { p.Assets[0].AlphaMode = "ADD" },
		"missing base color image": func(p *GameProject) {
			p.Assets[0].BaseColorImageID = ""
			p.Assets[0].AlphaMode = "MASK"
		},
		"cutoff outside mask": func(p *GameProject) {
			p.Assets[0].AlphaMode = "BLEND"
			p.Assets[0].AlphaCutoff = pbrFloat(.5)
		},
		"cutoff below range": func(p *GameProject) {
			p.Assets[0].AlphaMode = "MASK"
			p.Assets[0].AlphaCutoff = pbrFloat(-.01)
		},
		"cutoff above range": func(p *GameProject) {
			p.Assets[0].AlphaMode = "MASK"
			p.Assets[0].AlphaCutoff = pbrFloat(1.01)
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			candidate := project.editable()
			mutate(&candidate)
			if err := candidate.validate(); err == nil {
				t.Fatal("invalid alpha-mode contract was accepted")
			}
		})
	}

	for _, asset := range []Asset{
		{ID: "image", Name: "image", Kind: "image", PNG: image.PNG, AlphaMode: "MASK"},
		{ID: "audio", Name: "audio", Kind: "audio", AudioWAV: "AA==", AlphaCutoff: pbrFloat(.5)},
	} {
		if _, err := json.Marshal(asset); err == nil {
			t.Fatalf("non-mesh asset accepted alpha settings: kind=%s", asset.Kind)
		}
	}
}
