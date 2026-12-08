package studioapp

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestActorProfilesDescribeBoundedDefaults(t *testing.T) {
	if len(actorProfiles) != 9 {
		t.Fatalf("expected eight legacy actors and generic entity profile, got %d", len(actorProfiles))
	}
	for _, profile := range actorProfiles {
		if profile.Type == "entity" {
			if profile.Legacy || profile.DefaultCollider != nil || profile.DefaultController != nil || profile.Sensor != nil {
				t.Fatalf("generic entity inherited legacy defaults: %+v", profile)
			}
			continue
		}
		if !profile.Legacy || profile.Shape == "" || profile.Role == "" {
			t.Fatalf("incomplete legacy actor profile: %+v", profile)
		}
		if profile.HasBody != (profile.DefaultCollider != nil) {
			t.Fatalf("body/default collider mismatch for %s: %+v", profile.Type, profile)
		}
		if profile.DefaultCollider != nil {
			collider := profile.DefaultCollider
			if (collider.Kind != "static" && collider.Kind != "dynamic") || (collider.Shape != "box" && collider.Shape != "sphere") || !within(collider.Mass, .1, 100) || !within(collider.Friction, 0, 1) || !within(collider.Bounce, 0, 1) || collider.Size[0] < .05 || collider.Size[1] < .05 || collider.Size[2] < .05 {
				t.Fatalf("invalid bounded collider defaults for %s: %+v", profile.Type, collider)
			}
		}
		if profile.Role == "controller" && (profile.DefaultController == nil || profile.DefaultCollider == nil) {
			t.Fatalf("controller profile lacks controls or collider defaults: %+v", profile)
		}
		if profile.Role == "collectible" || profile.Role == "hazard" || profile.Role == "exit" {
			if profile.Sensor == nil || profile.Sensor.Kind != profile.Role {
				t.Fatalf("semantic actor lacks its role sensor profile: %+v", profile)
			}
		}
	}
}

func TestConvertLegacyActorsToGenericComponentsPreservesMeaningAndData(t *testing.T) {
	rotation, scale3 := Vector3{12, 34, 56}, Vector3{1.2, .8, 1.4}
	mesh := &Mesh{Name: "Imported", Vertices: []float64{0, 0, 0, 1, 0, 0, 0, 1, 0}, Indices: []int{0, 1, 2}}
	for _, profile := range actorProfiles {
		if !profile.Legacy {
			continue
		}
		t.Run(profile.Type, func(t *testing.T) {
			original := Object{ID: "legacy-actor", Type: profile.Type, Name: profile.Label, X: 1.25, Y: .5, Z: -2, Scale: 1.5,
				Rotation: &rotation, Scale3: &scale3, ParentID: "parent", Color: "#aabbcc", Model: mesh, AssetID: "asset-art"}
			if profile.SupportsRigidBody {
				original.Body = &RigidBody{Kind: "dynamic", Shape: "sphere", Mass: 3, Friction: .3, Bounce: .2}
			}
			if profile.Role == "exit" {
				original.Portal = &Portal{LevelID: "far-level", ActorID: "arrival"}
			}
			converted, err := convertLegacyActorObject(original, 6)
			if err != nil {
				t.Fatal("conversion failed:", err)
			}
			if converted.Type != "entity" || converted.ID != original.ID || converted.Name != original.Name || converted.X != original.X || converted.Y != original.Y || converted.Z != original.Z || converted.Scale != original.Scale || converted.Rotation != original.Rotation || converted.Scale3 != original.Scale3 || converted.ParentID != original.ParentID || converted.Color != original.Color || converted.Model != original.Model || converted.AssetID != original.AssetID || converted.Portal != original.Portal || converted.Body != nil {
				t.Fatalf("conversion lost or changed authored fields: before=%+v after=%+v", original, converted)
			}
			if converted.Components == nil || converted.Components.Render == nil || converted.Components.Render.Shape != "model" {
				t.Fatalf("converted render did not retain imported model: %+v", converted.Components)
			}
			switch profile.Role {
			case "controller":
				if converted.Components.Controller == nil || converted.Components.Controller.Speed != 6 || converted.Components.Controller.Jump != profile.DefaultController.Jump || !reflect.DeepEqual(converted.Components.Collider.Size, profile.DefaultCollider.Size) || converted.Components.Collider.Shape != profile.DefaultCollider.Shape || converted.Components.Collider.Mass != profile.DefaultCollider.Mass {
					t.Fatalf("controller/body defaults were not preserved: %+v", converted.Components)
				}
			case "prop":
				if converted.Components.Collider == nil || converted.Components.Collider.Shape != original.Body.Shape || converted.Components.Collider.Kind != original.Body.Kind || converted.Components.Collider.Mass != original.Body.Mass || !reflect.DeepEqual(converted.Components.Collider.Size, profile.DefaultCollider.Size) {
					t.Fatalf("prop physics was not preserved: %+v", converted.Components)
				}
			case "collectible", "hazard", "exit":
				if converted.Components.Gameplay == nil || converted.Components.Gameplay.Role != profile.Role || !converted.hasRole(profile.Role) {
					t.Fatalf("converted gameplay role changed: %+v", converted.Components)
				}
			}
			before, _ := json.Marshal(original)
			after, _ := json.Marshal(converted)
			if reflect.DeepEqual(before, after) {
				t.Fatal("conversion did not create an explicit generic representation")
			}
		})
	}
	if _, err := convertLegacyActorObject(Object{ID: "entity", Type: "entity"}, 4); err == nil {
		t.Fatal("generic entity was accepted as a legacy conversion source")
	}
}

func TestConvertActorDesktopTransactionPromotesFormatAndSupportsUndo(t *testing.T) {
	scene := sample()
	p := GameProject{Version: 12, Name: "변환 프로젝트", StartLevelID: "level-a", ActiveLevelID: "level-a",
		Levels: []Level{{ID: "level-a", Scene: scene}}, ProjectFunctions: []LogicFunction{}, Prefabs: []PrefabDefinition{},
		PrefabInstances: []PrefabInstance{}, PrefabRuleOrders: map[string][]PrefabRuleSlot{}}
	d := projectFunctionDesktop(t, p)
	if err := d.editObject(desktopInput{Type: "convertActor", Selection: "player"}); err != nil {
		t.Fatal("selected actor conversion failed:", err)
	}
	converted := d.project.Levels[0].Scene.Objects[0]
	if converted.Type != "entity" || converted.Components == nil || converted.Components.Controller == nil || converted.Components.Collider == nil || d.project.Version != gameComponentTypesVersion || d.project.ComponentTypes == nil || len(d.undo) != 1 {
		t.Fatalf("conversion was not committed as an undoable format-17 project: project=%+v actor=%+v", d.project, converted)
	}
	if err := d.handle(desktopInput{Type: "undo"}); err != nil || d.project.Levels[0].Scene.Objects[0].Type != "player" {
		t.Fatalf("undo did not restore the legacy actor: %v", err)
	}
	if !reflect.DeepEqual(d.project.Levels[0].Scene.Objects[0], p.Levels[0].Scene.Objects[0]) {
		t.Fatal("undo changed the original actor fields")
	}
	if err := d.handle(desktopInput{Type: "redo"}); err != nil || d.project.Levels[0].Scene.Objects[0].Type != "entity" {
		t.Fatalf("redo did not restore explicit components: %v", err)
	}
}

func TestConvertActorRejectsPrefabMemberWithoutChangingProject(t *testing.T) {
	p := prefabCoreProject(t)
	d := projectFunctionDesktop(t, p)
	before := bytes.Clone(d.document)
	selection := p.PrefabInstances[0].IDs.Objects["door"]
	err := d.editObject(desktopInput{Type: "convertActor", Selection: selection})
	if err == nil || !strings.Contains(err.Error(), "연결을 해제") {
		t.Fatalf("prefab-owned actor conversion should require unlinking first: %v", err)
	}
	if !bytes.Equal(before, d.document) || d.projectRevision != "initial" || len(d.undo) != 0 {
		t.Fatal("rejected prefab conversion changed the project, revision, or history")
	}
}
