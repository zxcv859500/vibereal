package studioapp

import (
	"encoding/json"
	"strings"
	"testing"
)

func gameplayRoleScene() Scene {
	return Scene{
		Version: 12, Name: "일반 엔티티 역할", Theme: "grove", Goal: 1, Speed: 4,
		Rules: &Rules{Mode: "collect", Seconds: 60},
		Objects: []Object{
			{ID: "hero", Type: "entity", Name: "조작자", Scale: 1, Components: &Components{Render: &RenderComponent{Shape: "player"}, Controller: &ControllerComponent{Speed: 4, Jump: 7}}},
			{ID: "pickup", Type: "entity", Name: "수집품", Scale: 1, Components: &Components{Render: &RenderComponent{Shape: "sphere"}, Gameplay: &GameplayComponent{Role: "collectible"}}},
			{ID: "door", Type: "entity", Name: "출구", Scale: 1, Portal: &Portal{LevelID: "next"}, Components: &Components{Render: &RenderComponent{Shape: "box"}, Gameplay: &GameplayComponent{Role: "exit"}}},
		},
	}
}

func TestGameplayRoleComponentsRequireFormat17AndReuseLegacyRoles(t *testing.T) {
	scene := gameplayRoleScene()
	ctx := &AuthoringContext{ProjectVersion: 17, Prefabs: []PrefabDefinition{}, ComponentTypes: []ComponentTypeDefinition{}}
	if err := scene.validateWithAuthoring(nil, ctx); err != nil {
		t.Fatal("format-17 gameplay roles must validate as normal collect/exit roles:", err)
	}
	if !scene.Objects[1].hasRole("collectible") || !scene.Objects[2].hasRole("exit") || !scene.Objects[0].controlled() {
		t.Fatal("generic semantic roles were not visible to gameplay helpers")
	}

	for name, authoring := range map[string]*AuthoringContext{
		"missing":     nil,
		"old project": {ProjectVersion: 13, Prefabs: []PrefabDefinition{}},
	} {
		if err := scene.validateWithAuthoring(nil, authoring); err == nil || !strings.Contains(err.Error(), "프로젝트 형식 17") {
			t.Fatalf("%s project accepted gameplay component: %v", name, err)
		}
	}

	badRole := scene
	badRole.Objects = append([]Object(nil), scene.Objects...)
	badRole.Objects[1].Components = cloneComponents(scene.Objects[1].Components)
	badRole.Objects[1].Components.Gameplay.Role = "controller"
	if err := badRole.Objects[1].validateComponents(nil, 17); err == nil || !strings.Contains(err.Error(), "게임 역할") {
		t.Fatalf("unknown gameplay role was accepted: %v", err)
	}

	badPortal := scene
	badPortal.Objects = append([]Object(nil), scene.Objects...)
	badPortal.Objects[2].Components = cloneComponents(scene.Objects[2].Components)
	badPortal.Objects[2].Components.Gameplay.Role = "hazard"
	if err := badPortal.Objects[2].validateComponents(nil, 17); err == nil || !strings.Contains(err.Error(), "출구 역할") {
		t.Fatalf("non-exit gameplay entity accepted portal: %v", err)
	}
}

func TestGameplayRolesPromoteProjectAndRejectLegacyProjectEncoding(t *testing.T) {
	project := authoringProject()
	project.Version = 13
	project.Levels[0].Scene.Objects = append(project.Levels[0].Scene.Objects, Object{
		ID: "pickup", Type: "entity", Name: "수집품", Scale: 1,
		Components: &Components{Gameplay: &GameplayComponent{Role: "collectible"}},
	})
	project.promoteVersion()
	if project.Version != 17 || project.ComponentTypes == nil {
		t.Fatalf("gameplay component did not promote project format: %d", project.Version)
	}
	if err := project.validate(); err != nil {
		t.Fatal("promoted project failed validation:", err)
	}

	legacy := project
	legacy.Version = 13
	legacy.ComponentTypes = nil
	if err := legacy.validate(); err == nil || !strings.Contains(err.Error(), "형식 17") {
		t.Fatalf("legacy project serialized gameplay roles: %v", err)
	}
	if _, err := json.Marshal(project); err != nil {
		t.Fatal("format-17 project JSON:", err)
	}
}

func TestGameplayExitPortalWorksInProjectsAndPrefabDefinitions(t *testing.T) {
	project := authoringProject()
	project.Version = 17
	project.ComponentTypes = []ComponentTypeDefinition{}
	exit := &project.Levels[0].Scene.Objects[1]
	exit.Type = "entity"
	exit.Components = &Components{Render: &RenderComponent{Shape: "box"}, Gameplay: &GameplayComponent{Role: "exit"}}
	exit.Portal = &Portal{LevelID: "b"}
	project.Levels = append(project.Levels, Level{ID: "b", Scene: sample()})
	project.Prefabs[0].Objects[0].Components.Gameplay = &GameplayComponent{Role: "exit"}
	project.Prefabs[0].Inputs.Portals = []PrefabPortalInput{{ID: "exit", Name: "도착 문"}}
	project.Prefabs[0].Objects[0].Portal = &Portal{LevelID: "binding:exit"}
	project.Levels[0].Scene.Logic.Rules[0].Actions[0].Bindings.Portals["exit"] = Portal{LevelID: "b"}
	if err := project.validate(); err != nil {
		t.Fatal("generic exit role was not accepted by cross-level and prefab portal paths:", err)
	}
}
