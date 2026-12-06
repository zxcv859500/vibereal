package studioapp

import "testing"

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

func TestStaticMeshColliderRequiresModelAndCatalogsOnlyForCollider(t *testing.T) {
	mesh := &ColliderComponent{Kind: "static", Shape: "mesh", Mass: 1, Friction: .5, Bounce: 0, Size: Vector3{2, 1, 2}}
	model := &Mesh{Name: "triangle", Vertices: []float64{-1, 0, -1, 1, 0, -1, 0, 0, 1}, Indices: []int{0, 2, 1}}
	if err := (Object{Type: "entity", Components: &Components{Collider: mesh}, Model: model}).validateComponents(nil, 17); err != nil {
		t.Fatalf("valid static mesh collider was rejected: %v", err)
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
					}
				}
			}
		}
		if found != (id == "collider") {
			t.Fatalf("mesh option availability for %s is %v, want %v", id, found, id == "collider")
		}
	}
}
