package studioapp

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestCapsuleColliderAndTriggerDimensions(t *testing.T) {
	capsule := &ColliderComponent{
		Kind: "static", Shape: "capsule", Mass: 1, Friction: .5, Bounce: 0,
		Size: Vector3{1, 2, 1}, Offset: Vector3{0, 1, 0},
	}
	trigger := &TriggerComponent{Shape: "capsule", Size: Vector3{1, 2, 1}, Offset: Vector3{0, 1, 0}}
	if err := (Object{Type: "entity", Components: &Components{Collider: capsule, Trigger: trigger}}).validateComponents(nil, 17); err != nil {
		t.Fatalf("valid capsule components were rejected: %v", err)
	}
	if err := (RigidBody{Kind: "static", Shape: "capsule", Mass: 1, Friction: .5}).validateValues(); err != nil {
		t.Fatalf("valid legacy capsule body was rejected: %v", err)
	}
	kinematic := *capsule
	kinematic.Kind = "kinematic"
	if err := (Object{Type: "entity", Components: &Components{Collider: &kinematic}}).validateComponents(nil, 17); err != nil {
		t.Fatalf("valid kinematic collider was rejected: %v", err)
	}
	if err := (Object{Type: "player", Components: &Components{Collider: &kinematic, Controller: &ControllerComponent{Speed: 4, Jump: 7}}}).validateComponents(nil, 17); err == nil {
		t.Fatal("controller accepted a kinematic collider")
	}
	if err := (RigidBody{Kind: "kinematic", Shape: "box", Mass: 1, Friction: .5}).validate("tree"); err == nil {
		t.Fatal("legacy body accepted kinematic mode")
	}

	catalog := componentCatalog()["components"].([]fields)
	for _, id := range []string{"collider", "trigger"} {
		var shape fields
		for _, component := range catalog {
			if component["id"] != id {
				continue
			}
			for _, field := range component["fields"].([]fields) {
				if field["key"] == "shape" {
					shape = field
				}
			}
		}
		options, ok := shape["options"].([]fields)
		found := false
		for _, option := range options {
			found = found || option["value"] == "capsule"
		}
		if !ok || !found {
			t.Fatalf("%s native/AI catalog omitted capsule shape: %#v", id, shape)
		}
	}
	var kind fields
	for _, component := range catalog {
		if component["id"] != "collider" {
			continue
		}
		for _, field := range component["fields"].([]fields) {
			if field["key"] == "kind" {
				kind = field
			}
		}
	}
	foundKinematic := false
	for _, option := range kind["options"].([]fields) {
		foundKinematic = foundKinematic || option["value"] == "kinematic"
	}
	if !foundKinematic {
		t.Fatalf("native/AI collider catalog omitted kinematic mode: %#v", kind)
	}

	for _, size := range []Vector3{{1, 2, 1.2}, {1, .9, 1}} {
		bad := *capsule
		bad.Size = size
		if err := (Object{Type: "entity", Components: &Components{Collider: &bad}}).validateComponents(nil, 17); err == nil {
			t.Fatalf("invalid capsule collider dimensions %v were accepted", size)
		}
		badTrigger := *trigger
		badTrigger.Size = size
		if err := (Object{Type: "entity", Components: &Components{Trigger: &badTrigger}}).validateComponents(nil, 17); err == nil {
			t.Fatalf("invalid capsule trigger dimensions %v were accepted", size)
		}
	}
}

func TestCylinderColliderUsesYUpCircularDimensionsAndCatalogsOnlyForBodies(t *testing.T) {
	cylinder := &ColliderComponent{Kind: "kinematic", Shape: "cylinder", Mass: 1, Friction: .5, Bounce: 0,
		Size: Vector3{2, 1, 2}, Offset: Vector3{0, .5, 0}, Parts: []ColliderPartComponent{{Shape: "cylinder", Size: Vector3{.8, .4, .8}}}}
	if err := (Object{Type: "entity", Components: &Components{Collider: cylinder}}).validateComponents(nil, 18); err != nil {
		t.Fatalf("valid kinematic cylinder collider was rejected: %v", err)
	}
	if err := (RigidBody{Kind: "dynamic", Shape: "cylinder", Mass: 1, Friction: .5}).validateValues(); err != nil {
		t.Fatalf("cylinder body values were rejected before component-specific validation: %v", err)
	}
	if err := (RigidBody{Kind: "static", Shape: "cylinder", Mass: 1, Friction: .5}).validate("platform"); err == nil {
		t.Fatal("legacy body accepted a cylinder without a component collider size contract")
	}
	bad := *cylinder
	bad.Parts = nil
	bad.Size = Vector3{2, 1, 2.1}
	if err := (Object{Type: "entity", Components: &Components{Collider: &bad}}).validateComponents(nil, 18); err == nil {
		t.Fatal("cylinder collider accepted mismatched X/Z diameters")
	}
	bad = *cylinder
	bad.Parts = []ColliderPartComponent{{Shape: "cylinder", Size: Vector3{.8, .4, .9}}}
	if err := (Object{Type: "entity", Components: &Components{Collider: &bad}}).validateComponents(nil, 18); err == nil {
		t.Fatal("compound cylinder part accepted mismatched X/Z diameters")
	}
	if err := (Object{Type: "entity", Components: &Components{Trigger: &TriggerComponent{Shape: "cylinder", Size: Vector3{2, 1, 2}}}}).validateComponents(nil, 18); err == nil {
		t.Fatal("cylinder trigger was accepted without point/overlap trigger semantics")
	}

	components := componentCatalog()["components"].([]fields)
	for _, id := range []string{"collider", "trigger"} {
		found := false
		for _, component := range components {
			if component["id"] != id {
				continue
			}
			for _, field := range component["fields"].([]fields) {
				if field["key"] == "shape" {
					for _, option := range field["options"].([]fields) {
						found = found || option["value"] == "cylinder"
					}
				}
			}
		}
		if found != (id == "collider") {
			t.Fatalf("cylinder availability for %s is %v, want %v", id, found, id == "collider")
		}
	}
	var partsField fields
	for _, component := range components {
		if component["id"] != "collider" {
			continue
		}
		for _, field := range component["fields"].([]fields) {
			if field["key"] == "parts" {
				partsField = field
			}
		}
	}
	items := behaviorFieldSchema(partsField)["items"].(schema)
	shape := items["properties"].(schema)["shape"].(schema)
	if !slices.Contains(shape["enum"].([]string), "cylinder") {
		t.Fatalf("AI part schema omitted cylinder: %#v", shape)
	}
}

func TestMeshColliderRequiresModelAllowsKinematicAndCatalogsOnlyForCollider(t *testing.T) {
	mesh := &ColliderComponent{Kind: "static", Shape: "mesh", Mass: 1, Friction: .5, Bounce: 0, Size: Vector3{2, 1, 2}}
	model := &Mesh{Name: "triangle", Vertices: []float64{-1, 0, -1, 1, 0, -1, 0, 0, 1}, Indices: []int{0, 2, 1}}
	if err := (Object{Type: "entity", Components: &Components{Collider: mesh}, Model: model}).validateComponents(nil, 17); err != nil {
		t.Fatalf("valid static mesh collider was rejected: %v", err)
	}
	kinematic := *mesh
	kinematic.Kind = "kinematic"
	if err := (Object{Type: "entity", Components: &Components{Collider: &kinematic}, Model: model}).validateComponents(nil, 17); err != nil {
		t.Fatalf("valid kinematic mesh collider was rejected: %v", err)
	}
	if err := (Object{Type: "entity", Components: &Components{Collider: mesh}, AssetID: "ground"}).validateComponents(nil, 17); err != nil {
		t.Fatalf("static mesh collider with an asset reference was rejected: %v", err)
	}
	if err := (Object{Type: "entity", Components: &Components{Collider: mesh}}).validateComponents(nil, 17); err == nil {
		t.Fatal("mesh collider without a model was accepted")
	}
	dynamic := *mesh
	dynamic.Kind = "dynamic"
	if err := (Object{Type: "entity", Components: &Components{Collider: &dynamic}, Model: model}).validateComponents(nil, 17); err == nil {
		t.Fatal("dynamic mesh collider was accepted")
	}
	if err := (Object{Type: "entity", Components: &Components{Trigger: &TriggerComponent{Shape: "mesh", Size: Vector3{2, 1, 2}}}, Model: model}).validateComponents(nil, 17); err == nil {
		t.Fatal("mesh trigger was accepted")
	}

	components := componentCatalog()["components"].([]fields)
	for _, id := range []string{"collider", "trigger"} {
		var found bool
		var meshLabel string
		for _, component := range components {
			if component["id"] != id {
				continue
			}
			for _, field := range component["fields"].([]fields) {
				if field["key"] != "shape" {
					continue
				}
				for _, option := range field["options"].([]fields) {
					if option["value"] == "mesh" {
						found = true
						meshLabel, _ = option["label"].(string)
					}
				}
			}
		}
		if found != (id == "collider") {
			t.Fatalf("mesh option availability for %s is %v, want %v", id, found, id == "collider")
		}
		if id == "collider" && meshLabel != "정적·키네마틱 메시" {
			t.Fatalf("mesh option must explain its supported body kinds, got %q", meshLabel)
		}
	}
}

func TestCompoundColliderPartsAreBoundedValidatedAndCatalogued(t *testing.T) {
	base := ColliderComponent{Kind: "dynamic", Shape: "box", Mass: 2, Friction: .4, Bounce: .1, Size: Vector3{1, 2, 1}, Offset: Vector3{0, 1, 0}, Parts: []ColliderPartComponent{
		{Shape: "sphere", Size: Vector3{.5, .5, .5}, Offset: Vector3{1, 0, 0}},
		{Shape: "capsule", Size: Vector3{.4, 1, .4}, Offset: Vector3{-1, 0, 0}, Rotation: Vector3{0, 30, 0}},
	}}
	object := Object{Type: "entity", Components: &Components{Collider: &base}}
	if err := object.validateComponents(nil, 17); err != nil {
		t.Fatalf("valid compound collider was rejected: %v", err)
	}

	for name, mutate := range map[string]func(*ColliderComponent){
		"more than seven parts":      func(v *ColliderComponent) { v.Parts = make([]ColliderPartComponent, 8) },
		"mesh child":                 func(v *ColliderComponent) { v.Parts[0].Shape = "mesh" },
		"invalid capsule dimensions": func(v *ColliderComponent) { v.Parts[1].Size = Vector3{.4, .3, .4} },
		"rotation out of range":      func(v *ColliderComponent) { v.Parts[0].Rotation = Vector3{0, 361, 0} },
	} {
		bad := base
		bad.Parts = slices.Clone(base.Parts)
		mutate(&bad)
		if err := (Object{Type: "entity", Components: &Components{Collider: &bad}}).validateComponents(nil, 17); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}

	mesh := base
	mesh.Shape = "mesh"
	mesh.Parts = base.Parts[:1]
	meshObject := Object{Type: "entity", Components: &Components{Collider: &mesh}, Model: &Mesh{Name: "triangle", Vertices: []float64{-1, 0, -1, 1, 0, -1, 0, 0, 1}, Indices: []int{0, 2, 1}}}
	if err := meshObject.validateComponents(nil, 17); err == nil {
		t.Fatal("compound static mesh collider was accepted")
	}

	var decoded ColliderComponent
	if err := json.Unmarshal([]byte(`{"kind":"dynamic","shape":"box","mass":1,"friction":0.5,"bounce":0,"size":[1,1,1],"offset":[0,0,0],"parts":[{"shape":"sphere","size":[0.5,0.5,0.5],"offset":[1,0,0]}]}`), &decoded); err != nil {
		t.Fatalf("compound collider JSON failed to decode: %v", err)
	}
	if len(decoded.Parts) != 1 || decoded.Parts[0].Rotation != (Vector3{}) {
		t.Fatalf("optional part rotation was not defaulted: %#v", decoded.Parts)
	}

	var partsField fields
	for _, component := range componentCatalog()["components"].([]fields) {
		if component["id"] != "collider" {
			continue
		}
		for _, field := range component["fields"].([]fields) {
			if field["key"] == "parts" {
				partsField = field
			}
		}
	}
	if partsField["type"] != "lines" || partsField["jsonArray"] != true || componentCatalog()["version"] != 18 {
		t.Fatalf("compound parts authoring field is missing from catalog v10: %#v", partsField)
	}
	fieldSchema := behaviorFieldSchema(partsField)
	items, ok := fieldSchema["items"].(schema)
	if fieldSchema["type"] != "array" || fieldSchema["maxItems"] != 7 || !ok || items["type"] != "object" {
		t.Fatalf("AI schema does not describe bounded compound parts: %#v", fieldSchema)
	}
	required, ok := items["required"].([]string)
	if !ok || len(required) != 4 || !slices.Contains(required, "rotation") {
		t.Fatalf("AI schema does not require every strict structured-output field: %#v", items)
	}
}

func TestCompoundColliderPartsReachBothNativeComponentForms(t *testing.T) {
	for path, required := range map[string][]string{
		"../../native/desktop/macos/ComponentEditor.m": {
			`[_selected isEqual:@"collider"]`,
			`NSJSONSerialization JSONObjectWithData:data`,
			`removeObjectForKey:@"parts"`,
		},
		"../../native/desktop/windows/behavior_editor.cpp": {
			`if(id=="collider")`,
			`Json::parse(raw)`,
			`value.erase("parts")`,
			`catalog.value("version",0) != 18`,
		},
		"../../tests/native_properties_windows.cpp": {
			`catalog.at("version")==18`,
		},
		"../../tests/native_expression_windows.cpp": {
			`catalog.at("version")==18`,
		},
		"../../tests/native_timeline_windows.cpp": {
			`catalog.at("version")==18`,
		},
		"../../tests/native_timeline_macos.m": {
			`catalog[@"version"] isEqual:@18`,
		},
	} {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read native component form %s: %v", path, err)
		}
		for _, needle := range required {
			if !strings.Contains(string(data), needle) {
				t.Errorf("native form %s does not contain required compound parts wiring %q", path, needle)
			}
		}
	}
}
