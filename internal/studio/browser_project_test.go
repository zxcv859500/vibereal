package studioapp

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func browserMultiLevelFixture(t *testing.T) GameProject {
	t.Helper()
	first, second := sample(), sample()
	first.Name = "바람섬"
	second.Name = "서리 유적"
	second.Theme = "frost"
	second.Objects[1].Portal = &Portal{LevelID: "level-start", ActorID: "exit"}
	project := GameProject{
		Version:          gameProjectFormatVersion,
		Name:             "이어지는 세계",
		StartLevelID:     "level-start",
		ActiveLevelID:    "level-start",
		Assets:           []Asset{{ID: "shared-rock", Name: "공용 바위", Model: triangleAsset(), Tags: []string{"환경", "바위"}}},
		Levels:           []Level{{ID: "level-start", Scene: first}, {ID: "level-ice", Scene: second}},
		ProjectFunctions: []LogicFunction{},
		Prefabs:          []PrefabDefinition{},
		PrefabInstances:  []PrefabInstance{},
		PrefabRuleOrders: map[string][]PrefabRuleSlot{},
		ComponentTypes:   []ComponentTypeDefinition{},
	}
	if err := project.validate(); err != nil {
		t.Fatal("invalid browser multi-level fixture:", err)
	}
	return project
}

func TestBrowserProjectDocumentSupportsSimpleMultiLevelProjects(t *testing.T) {
	want := browserMultiLevelFixture(t)
	want.Assets[0].BundleFolder = "props/wood"
	raw, err := want.portable()
	if err != nil {
		t.Fatal(err)
	}
	got, err := parseBrowserProjectDocument(raw)
	if err != nil {
		t.Fatal("supported multi-level project was rejected:", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("browser project parse changed project data:\n got: %#v\nwant: %#v", got, want)
	}
	active, err := browserProjectScene(&got, got.ActiveLevelID)
	if err != nil {
		t.Fatal(err)
	}
	if active.Name != "바람섬" || len(active.Assets) != 1 || active.Assets[0].ID != "shared-rock" || active.Assets[0].BundleFolder != "props/wood" || !reflect.DeepEqual(active.Assets[0].Tags, []string{"환경", "바위"}) {
		t.Fatalf("active level view lost its name or project assets: %#v", active)
	}
	if got.Levels[1].Scene.Objects[1].Portal == nil || got.Levels[1].Scene.Objects[1].Portal.LevelID != "level-start" || got.Levels[1].Scene.Objects[1].Portal.ActorID != "exit" {
		t.Fatal("other level portal was changed while opening the active level")
	}
}

func TestBrowserProjectDocumentKeepsSingleSceneCompatibility(t *testing.T) {
	want := sample()
	raw, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	got, err := parseBrowserProjectDocument(raw)
	if err != nil || len(got.Levels) != 1 || got.Levels[0].Scene.Name != want.Name {
		t.Fatalf("legacy scene did not convert to a single-level project: %#v %v", got, err)
	}
}

func TestBrowserProjectDocumentPreservesProjectFunctions(t *testing.T) {
	want := browserMultiLevelFixture(t)
	want.ProjectFunctions = []LogicFunction{{
		ID: "shared", Name: "공용 함수", Parameters: []LogicParameter{{ID: "amount", Name: "수량", Type: "number"}},
		Locals: []LogicLocal{}, ReturnType: "void", Actions: []LogicAction{{Type: "message", Text: json.RawMessage(`"유지"`)}},
	}}
	if err := want.validate(); err != nil {
		t.Fatal("invalid shared function fixture:", err)
	}
	raw, err := want.portable()
	if err != nil {
		t.Fatal("marshal shared function project:", err)
	}
	got, err := parseBrowserProjectDocument(raw)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("browser project document changed shared function data: err=%v", err)
	}
}

func TestBrowserProjectCompatibilityRejectsDataTheEditorCannotPreserve(t *testing.T) {
	tests := []struct {
		name string
		edit func(*GameProject)
		want string
	}{
		{"OBJ source", func(p *GameProject) { p.AssetSources = map[string]string{"shared-rock": "v 0 0 0"} }, "OBJ 원본"},
		{"prefab", func(p *GameProject) { p.Prefabs = []PrefabDefinition{{ID: "shared"}} }, "프리팹"},
		{"prefab instance", func(p *GameProject) { p.PrefabInstances = []PrefabInstance{{ID: "instance"}} }, "프리팹"},
		{"prefab rule order", func(p *GameProject) { p.PrefabRuleOrders["level-start"] = []PrefabRuleSlot{} }, "프리팹"},
		{"custom component", func(p *GameProject) { p.ComponentTypes = []ComponentTypeDefinition{{ID: "custom"}} }, "사용자 컴포넌트"},
		{"identity", func(p *GameProject) { p.Identity = saveIdentityFixture(t) }, "식별"},
		{"release settings", func(p *GameProject) { p.Release = releaseSettingsFixture() }, "출시 설정"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			project := browserMultiLevelFixture(t)
			test.edit(&project)
			if err := browserProjectCompatibilityError(project); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("unsupported project data was not explained: %v", err)
			}
		})
	}
}

func TestBrowserProjectPreservesGameUIForHeadlessPlaytests(t *testing.T) {
	want := gameUITestProject(t)
	if err := browserProjectCompatibilityError(want); err != nil {
		t.Fatalf("preservable Game UI project was rejected by the browser editor: %v", err)
	}
	raw, err := json.Marshal(want)
	if err != nil {
		t.Fatal("marshal Game UI project:", err)
	}
	got, err := parseBrowserProjectDocument(raw)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("browser project document changed Game UI data: err=%v", err)
	}
}

func TestBrowserProjectPreservesPNGBaseColorAssets(t *testing.T) {
	model, image := texturedMeshAssetFixture(t)
	project := browserMultiLevelFixture(t)
	project.Assets = []Asset{model, image}
	project.Levels[0].Scene.Objects = append(project.Levels[0].Scene.Objects, Object{
		ID: "textured_rock", Name: "텍스처 바위", Type: "rock", Scale: 1, AssetID: model.ID,
	})
	project.promoteVersion()
	if err := project.validate(); err != nil {
		t.Fatal("valid PNG asset fixture rejected:", err)
	}
	raw, err := project.portable()
	if err != nil {
		t.Fatal("marshal PNG project:", err)
	}
	loaded, err := parseBrowserProjectDocument(raw)
	if err != nil {
		t.Fatal("browser editor rejected a preservable texture project:", err)
	}
	active, err := browserProjectScene(&loaded, loaded.ActiveLevelID)
	if err != nil || len(active.Assets) != 2 || active.Assets[0].BaseColorImageID != image.ID || active.Assets[0].UVOrigin != "top-left" || active.Assets[1].PNG != image.PNG {
		t.Fatalf("browser editor lost the material or PNG bytes: assets=%+v err=%v", active.Assets, err)
	}

	scene := sample()
	scene.Assets = []Asset{model, image}
	scene.Objects = append(scene.Objects, Object{ID: "textured_rock", Name: "텍스처 바위", Type: "rock", Scale: 1, AssetID: model.ID})
	scene.Version = 2
	raw, err = json.Marshal(scene)
	if err != nil {
		t.Fatal("marshal single-scene image fixture:", err)
	}
	if _, err := parseBrowserProjectDocument(raw); err != nil {
		t.Fatalf("browser editor rejected a preservable image scene: %v", err)
	}
}
