package studioapp

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"
)

func TestPrefabWorkshopExampleRoundTripAndResolve(t *testing.T) {
	raw, err := os.ReadFile("../../examples/Prefabs-Workshop.vibereal.json")
	if err != nil {
		t.Fatal(err)
	}
	project, err := parseProject(raw)
	if err != nil {
		t.Fatal("parse example:", err)
	}
	if project.Version != 11 || project.StartLevelID != "a" || len(project.Levels) != 2 || len(project.Prefabs) != 1 || len(project.PrefabInstances) != 2 {
		t.Fatal("example must contain one format-11 prefab used in both workshop levels")
	}

	canonical, err := project.portable()
	if err != nil {
		t.Fatal("save example:", err)
	}
	reopened, err := parseProject(canonical)
	if err != nil {
		t.Fatal("reopen canonical example:", err)
	}
	reopenedCanonical, err := reopened.portable()
	if err != nil || !bytes.Equal(canonical, reopenedCanonical) {
		t.Fatal("example changed across canonical save/reopen", err)
	}

	instances := make(map[string]PrefabInstance, len(project.PrefabInstances))
	for _, instance := range project.PrefabInstances {
		instances[instance.LevelID] = instance
	}
	blue, blueOK := instances["a"]
	gold, goldOK := instances["b"]
	if !blueOK || !goldOK || len(blue.Overrides) != 0 || len(gold.Overrides) != 2 {
		t.Fatal("example needs two cross-level instances and a distinct gold instance override")
	}
	if blue.Bindings.Variables["variable_1"] != "game:key" || blue.Bindings.Signals["signal_1"] != "public" || blue.Bindings.Portals["portal_1"] != (Portal{LevelID: "b", ActorID: "arrival"}) {
		t.Fatal("blue workshop external bindings")
	}
	if gold.Bindings.Variables["variable_1"] != "game:key" || gold.Bindings.Signals["signal_1"] != "public" || gold.Bindings.Portals["portal_1"] != (Portal{LevelID: "a", ActorID: "arrival"}) {
		t.Fatal("gold workshop external bindings")
	}
	if instanceColorOverride(t, gold.Overrides) != "#d8a33d" {
		t.Fatal("gold workshop color override")
	}

	_, resolved, err := project.resolvePrefabProject()
	if err != nil {
		t.Fatal("resolve workshop instances:", err)
	}
	for levelID, instance := range instances {
		rootID := instance.IDs.Objects["door"]
		root := exampleObject(t, resolved[levelID].Scene, rootID)
		if root.Portal == nil || root.Portal.LevelID != instance.Bindings.Portals["portal_1"].LevelID || root.Portal.ActorID != "arrival" {
			t.Fatalf("%s portal did not resolve to its bound destination: %+v", levelID, root.Portal)
		}
		if levelID == "b" && root.Color != "#d8a33d" {
			t.Fatalf("gold override did not resolve: %q", root.Color)
		}
		if levelID == "a" && root.Color != "#336699" {
			t.Fatalf("blue source color changed: %q", root.Color)
		}
	}
}

func exampleObject(t *testing.T, scene Scene, id string) Object {
	t.Helper()
	for _, object := range scene.Objects {
		if object.ID == id {
			return object
		}
	}
	t.Fatalf("resolved object %q not found", id)
	return Object{}
}

func instanceColorOverride(t *testing.T, overrides []PrefabOverride) string {
	t.Helper()
	for _, override := range overrides {
		if override.Kind != "object" || override.SourceID != "door" || len(override.Path) != 1 || override.Path[0] != "color" {
			continue
		}
		var color string
		if err := json.Unmarshal(override.Value, &color); err != nil {
			t.Fatal("decode color override:", err)
		}
		return color
	}
	t.Fatal("gold instance color override not found")
	return ""
}
