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
