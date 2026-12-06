package studioapp

import "errors"

// actorProfile describes compatibility presets. New behavior should depend on
// explicit components; these profiles exist to read and edit legacy actor IDs.
type actorProfile struct {
	Type              string               `json:"type"`
	Label             string               `json:"label"`
	Shape             string               `json:"shape"`
	Role              string               `json:"role"`
	Legacy            bool                 `json:"legacy"`
	HasBody           bool                 `json:"body"`
	DefaultBodyShape  string               `json:"defaultBodyShape"`
	CanTween          bool                 `json:"tween"`
	SupportsRigidBody bool                 `json:"rigidBody"`
	DefaultCollider   *ColliderComponent   `json:"defaultCollider"`
	DefaultController *ControllerComponent `json:"defaultController"`
	Sensor            *actorSensorProfile  `json:"sensor"`
	LegacyBlockRadius float64              `json:"legacyBlockRadius"`
	LegacyFloorRadius float64              `json:"legacyFloorRadius"`
	LegacyFloorTop    float64              `json:"legacyFloorTop"`
}

// actorSensorProfile records the legacy mode's bounded proximity rules. These
// values are compatibility data; new gameplay uses explicit components.
type actorSensorProfile struct {
	Kind                   string  `json:"kind"`
	ObjectRadius           float64 `json:"objectRadius"`
	ActorRadius            float64 `json:"actorRadius"`
	MaxAltitudeObjectScale float64 `json:"maxAltitudeObjectScale"`
	MaxAltitudeOffset      float64 `json:"maxAltitudeOffset"`
	MinAltitudeActorScale  float64 `json:"minAltitudeActorScale"`
}

func profileCollider(kind, shape string, mass, friction, bounce float64, size, offset Vector3) *ColliderComponent {
	return &ColliderComponent{Kind: kind, Shape: shape, Mass: mass, Friction: friction, Bounce: bounce, Size: size, Offset: offset}
}

func profileSensor(kind string, objectRadius, actorRadius, maxAltitudeObjectScale, maxAltitudeOffset, minAltitudeActorScale float64) *actorSensorProfile {
	return &actorSensorProfile{Kind: kind, ObjectRadius: objectRadius, ActorRadius: actorRadius, MaxAltitudeObjectScale: maxAltitudeObjectScale, MaxAltitudeOffset: maxAltitudeOffset, MinAltitudeActorScale: minAltitudeActorScale}
}

var actorProfiles = []actorProfile{
	{Type: "player", Label: "탐험가", Shape: "player", Role: "controller", Legacy: true, HasBody: true, DefaultBodyShape: "box",
		DefaultCollider: profileCollider("dynamic", "box", 7, 0, 0, Vector3{.5, 1.2, .5}, Vector3{0, .6, 0}), DefaultController: &ControllerComponent{Speed: 4, Jump: 7.35}},
	{Type: "crystal", Label: "수정", Shape: "crystal", Role: "collectible", Legacy: true,
		Sensor: profileSensor("collectible", .55, .37, 1.04, .38, -1.42)},
	{Type: "tree", Label: "가문비나무", Shape: "tree", Role: "prop", Legacy: true, HasBody: true, DefaultBodyShape: "box", CanTween: true, SupportsRigidBody: true,
		DefaultCollider: profileCollider("static", "box", 1, .5, 1, Vector3{.44, 1.45, .44}, Vector3{0, .725, 0}), LegacyBlockRadius: .22},
	{Type: "rock", Label: "이끼 바위", Shape: "rock", Role: "prop", Legacy: true, HasBody: true, DefaultBodyShape: "sphere", CanTween: true, SupportsRigidBody: true,
		DefaultCollider: profileCollider("static", "box", 1, .5, 1, Vector3{1.2, .92, 1.2}, Vector3{0, .46, 0}), LegacyBlockRadius: .62, LegacyFloorRadius: .6},
	{Type: "gate", Label: "별빛 관문", Shape: "gate", Role: "exit", Legacy: true, CanTween: true,
		Sensor: profileSensor("exit", .94, .22, 2.2, 0, -.8)},
	{Type: "platform", Label: "돌 단상", Shape: "platform", Role: "prop", Legacy: true, HasBody: true, DefaultBodyShape: "box", CanTween: true, SupportsRigidBody: true,
		DefaultCollider: profileCollider("static", "box", 1, .5, 1, Vector3{2, .99, 2}, Vector3{0, .495, 0}), LegacyBlockRadius: 1, LegacyFloorRadius: 1.05, LegacyFloorTop: .99},
	{Type: "hazard", Label: "가시 덤불", Shape: "hazard", Role: "hazard", Legacy: true,
		Sensor: profileSensor("hazard", .64, .2, .61, 0, -1)},
	{Type: "lamp", Label: "등불", Shape: "lamp", Role: "prop", Legacy: true, HasBody: true, DefaultBodyShape: "box", CanTween: true, SupportsRigidBody: true,
		DefaultCollider: profileCollider("static", "box", 1, .5, 1, Vector3{.32, 1.72, .32}, Vector3{0, .86, 0}), LegacyBlockRadius: .16},
	{Type: "entity", Label: "엔티티", Role: "generic", CanTween: true},
}

var objectTypes = func() []string {
	types := make([]string, 0, len(actorProfiles))
	for _, profile := range actorProfiles {
		types = append(types, profile.Type)
	}
	return types
}()

func actorProfileFor(typeID string) (actorProfile, bool) {
	for _, profile := range actorProfiles {
		if profile.Type == typeID {
			return profile, true
		}
	}
	return actorProfile{}, false
}

func actorRenderShape(shape string) bool {
	if shape == "box" || shape == "sphere" || shape == "model" {
		return true
	}
	for _, profile := range actorProfiles {
		if profile.Shape != "" && profile.Shape == shape {
			return true
		}
	}
	return false
}

func actorHasRole(typeID, role string) bool {
	profile, ok := actorProfileFor(typeID)
	return ok && profile.Role == role
}

func actorProfileForRole(role string) (actorProfile, bool) {
	for _, profile := range actorProfiles {
		if profile.Legacy && profile.Role == role {
			return profile, true
		}
	}
	return actorProfile{}, false
}

func convertLegacyActorObject(object Object, speed float64) (Object, error) {
	profile, ok := actorProfileFor(object.Type)
	if !ok || !profile.Legacy || profile.Role == "generic" {
		return Object{}, errors.New("변환할 내장 액터를 선택하세요.")
	}
	if speed < 1 || speed > 15 {
		return Object{}, errors.New("이동 속도 범위를 확인하세요.")
	}
	shape := profile.Shape
	if object.Model != nil || object.AssetID != "" {
		shape = "model"
	}
	components := &Components{Render: &RenderComponent{Shape: shape}}
	switch profile.Role {
	case "controller":
		if profile.DefaultController == nil || profile.DefaultCollider == nil {
			return Object{}, errors.New("플레이어 프로필의 기본 조작·충돌 값을 찾을 수 없습니다.")
		}
		collider := *profile.DefaultCollider
		if object.Body != nil {
			collider.Kind, collider.Shape = object.Body.Kind, object.Body.Shape
			collider.Mass, collider.Friction, collider.Bounce = object.Body.Mass, object.Body.Friction, object.Body.Bounce
		}
		controller := *profile.DefaultController
		controller.Speed = speed
		components.Collider = &collider
		components.Controller = &controller
	case "prop":
		if profile.DefaultCollider == nil {
			return Object{}, errors.New("소품 프로필의 기본 충돌체를 찾을 수 없습니다.")
		}
		collider := *profile.DefaultCollider
		if object.Body != nil {
			collider.Kind, collider.Shape = object.Body.Kind, object.Body.Shape
			collider.Mass, collider.Friction, collider.Bounce = object.Body.Mass, object.Body.Friction, object.Body.Bounce
		}
		components.Collider = &collider
	case "collectible", "hazard", "exit":
		components.Gameplay = &GameplayComponent{Role: profile.Role}
	default:
		return Object{}, errors.New("이 내장 액터의 역할은 변환할 수 없습니다.")
	}
	converted := object
	converted.Type = "entity"
	converted.Body = nil
	converted.Components = components
	return converted, nil
}
