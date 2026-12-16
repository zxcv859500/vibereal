package studioapp

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"reflect"
	"strings"
	"testing"
)

func animationControllerTestAsset(t *testing.T) Asset {
	t.Helper()
	path := writeSkeletalFixture(t, ".gltf")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]any
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}
	original := document["animations"].([]any)[0]
	animations := make([]any, 0, 3)
	for _, name := range []string{"Walk", "Attack", "Idle"} {
		encoded, err := json.Marshal(original)
		if err != nil {
			t.Fatal(err)
		}
		var animation map[string]any
		if err := json.Unmarshal(encoded, &animation); err != nil {
			t.Fatal(err)
		}
		animation["name"] = name
		if name == "Attack" {
			channels := animation["channels"].([]any)
			channel := channels[0].(map[string]any)
			target := channel["target"].(map[string]any)
			target["node"] = float64(3)
		}
		animations = append(animations, animation)
	}
	document["animations"] = animations
	raw, err = json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	mesh, payload, center, clips, err := importAnimatedGLTFAsset(t.Context(), path, "animated.gltf")
	if err != nil {
		t.Fatal("import three-clip fixture:", err)
	}
	return Asset{ID: "hero-skeletal", Name: "animated hero", Kind: "mesh", Model: mesh, SkeletalGLTF: payload,
		SkeletalCenter: []float64{center[0], center[1], center[2]}, AnimationClips: clips, AnimationClip: "Walk"}
}

func animationControllerRootMotionAsset(t *testing.T) Asset {
	t.Helper()
	asset := animationControllerTestAsset(t)
	var document map[string]json.RawMessage
	if err := json.Unmarshal([]byte(asset.SkeletalGLTF), &document); err != nil {
		t.Fatal("decode skeletal test GLTF:", err)
	}
	var buffers []map[string]any
	if err := json.Unmarshal(document["buffers"], &buffers); err != nil || len(buffers) != 1 {
		t.Fatal("decode embedded skeletal test buffer:", err)
	}
	uri, _ := buffers[0]["uri"].(string)
	_, encoded, ok := strings.Cut(uri, ",")
	if !ok {
		t.Fatal("skeletal test buffer has no data URI")
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(data) < 200 {
		t.Fatal("decode skeletal test buffer bytes:", err)
	}
	// The fixture's Walk output accessor starts at byte 176. Keep Y fixed and
	// author one meter of local -Z root motion over its one-second clip.
	binary.LittleEndian.PutUint32(data[192:], math.Float32bits(0))
	binary.LittleEndian.PutUint32(data[196:], math.Float32bits(-1))
	buffers[0]["uri"] = "data:application/octet-stream;base64," + base64.StdEncoding.EncodeToString(data)
	document["buffers"], err = json.Marshal(buffers)
	if err != nil {
		t.Fatal("encode root-motion buffer:", err)
	}
	payload, err := json.Marshal(document)
	if err != nil {
		t.Fatal("encode root-motion GLTF:", err)
	}
	asset.SkeletalGLTF = string(payload)
	return asset
}

func animationControllerTestProject(t *testing.T) GameProject {
	t.Helper()
	project := authoringProject()
	asset := animationControllerTestAsset(t)
	project.Version = gameProjectSkeletalAnimationVersion
	project.ComponentTypes = []ComponentTypeDefinition{}
	project.Assets = []Asset{asset}
	project.Levels[0].Scene.Objects[0] = Object{
		ID: "hero", Name: "조작 캐릭터", Type: "entity", Scale: 1, AssetID: asset.ID,
		Components: &Components{
			Render:     &RenderComponent{Shape: "player"},
			Controller: &ControllerComponent{Speed: 4, Jump: 7},
			Animation:  &AnimationComponent{IdleClip: "Idle", MoveClip: "Walk", AttackClip: "Attack", FadeSeconds: .2},
		},
	}
	return project
}

func TestAnimationControllerPromotesRoundTripsAndValidatesClipReferences(t *testing.T) {
	project := animationControllerTestProject(t)
	project.promoteVersion()
	if project.Version != gameProjectAnimationControllerVersion {
		t.Fatalf("animation controller did not promote format 29 to 30: %d", project.Version)
	}
	if err := project.validate(); err != nil {
		t.Fatal("valid three-state skeletal controller project rejected:", err)
	}
	raw, err := project.portable()
	if err != nil {
		t.Fatal("serialize format-30 animation controller project:", err)
	}
	reopened, err := parseProject(raw)
	if err != nil {
		t.Fatal("reopen format-30 animation controller project:", err)
	}
	controller := reopened.Levels[0].Scene.Objects[0].Components.Animation
	if reopened.Version != gameProjectAnimationControllerVersion || controller == nil || !reflect.DeepEqual(controller, project.Levels[0].Scene.Objects[0].Components.Animation) {
		t.Fatalf("animation controller did not survive project round trip: version=%d controller=%+v", reopened.Version, controller)
	}

	oldFormat := reopened.editable()
	oldFormat.Version = gameProjectSkeletalAnimationVersion
	if err := oldFormat.validate(); err == nil || !strings.Contains(err.Error(), "형식 30") {
		t.Fatalf("format 29 project accepted an animation controller: %v", err)
	}

	badClip := reopened.editable()
	badClip.Levels[0].Scene.Objects[0].Components.Animation.AttackClip = "Missing"
	if err := badClip.validate(); err == nil || !strings.Contains(err.Error(), "없는 클립") {
		t.Fatalf("controller accepted a clip not present in its skeletal asset: %v", err)
	}
	if reopened.Levels[0].Scene.Objects[0].Components.Animation.AttackClip != "Attack" {
		t.Fatal("editable project clone shared its animation controller with the source")
	}
}

func TestAnimationEventMarkersPromoteRoundTripAndValidate(t *testing.T) {
	project := animationControllerTestProject(t)
	project.Levels[0].Scene.Objects[0].Components.Animation.Events = []AnimationEventMarker{
		{Time: .25, Signal: "attack-windup"},
		{Time: .75, Signal: "attack-hit"},
	}
	project.promoteVersion()
	if project.Version != gameProjectAnimationEventsVersion {
		t.Fatalf("attack markers did not promote the project to format 31: %d", project.Version)
	}
	if err := project.validate(); err != nil {
		t.Fatal("valid attack event markers rejected:", err)
	}
	raw, err := project.portable()
	if err != nil {
		t.Fatal("serialize attack event markers:", err)
	}
	reopened, err := parseProject(raw)
	if err != nil {
		t.Fatal("reopen attack event markers:", err)
	}
	markers := reopened.Levels[0].Scene.Objects[0].Components.Animation.Events
	if reopened.Version != gameProjectAnimationEventsVersion || !reflect.DeepEqual(markers, project.Levels[0].Scene.Objects[0].Components.Animation.Events) {
		t.Fatalf("attack event markers did not survive round trip: format=%d markers=%+v", reopened.Version, markers)
	}

	oldFormat := reopened.editable()
	oldFormat.Version = gameProjectAnimationControllerVersion
	if err := oldFormat.validate(); err == nil || !strings.Contains(err.Error(), "형식 31") {
		t.Fatalf("format 30 accepted authored attack markers: %v", err)
	}

	tooLate := reopened.editable()
	tooLate.Levels[0].Scene.Objects[0].Components.Animation.Events[1].Time = 1.01
	if err := tooLate.validate(); err == nil || !strings.Contains(err.Error(), "클립 길이") {
		t.Fatalf("marker beyond the attack clip duration accepted: %v", err)
	}

	outOfOrder := reopened.editable()
	outOfOrder.Levels[0].Scene.Objects[0].Components.Animation.Events[1].Time = .2
	if err := outOfOrder.validate(); err == nil || !strings.Contains(err.Error(), "시간순") {
		t.Fatalf("out-of-order attack markers accepted: %v", err)
	}

	typedSignal := reopened.editable()
	typedSignal.Levels[0].Scene.Logic = &GameplayLogic{Version: 2, Signals: []LogicSignal{{Name: "attack-windup", Type: "number"}}}
	if err := typedSignal.validate(); err == nil || !strings.Contains(err.Error(), "payload 없는 신호") {
		t.Fatalf("marker colliding with a typed signal accepted: %v", err)
	}
}

func TestUpperBodyAnimationLayerPromotesRoundTripsAndValidatesSkeletonTracks(t *testing.T) {
	project := animationControllerTestProject(t)
	project.Levels[0].Scene.Objects[0].Components.Animation.UpperBodyRoot = "joint"
	project.promoteVersion()
	if project.Version != gameProjectUpperBodyLayersVersion {
		t.Fatalf("upper-body layer did not promote project to format 32: %d", project.Version)
	}
	if err := project.validate(); err != nil {
		t.Fatal("valid upper-body animation layer rejected:", err)
	}
	raw, err := project.portable()
	if err != nil {
		t.Fatal("serialize upper-body layer:", err)
	}
	reopened, err := parseProject(raw)
	if err != nil {
		t.Fatal("reopen format-32 upper-body layer:", err)
	}
	if reopened.Version != gameProjectUpperBodyLayersVersion || reopened.Levels[0].Scene.Objects[0].Components.Animation.UpperBodyRoot != "joint" {
		t.Fatalf("upper-body layer did not survive project round trip: version=%d animation=%+v", reopened.Version, reopened.Levels[0].Scene.Objects[0].Components.Animation)
	}

	oldFormat := reopened.editable()
	oldFormat.Version = gameProjectAnimationEventsVersion
	if err := oldFormat.validate(); err == nil || !strings.Contains(err.Error(), "형식 32") {
		t.Fatalf("format 31 project accepted an upper-body layer: %v", err)
	}
	unknownRoot := reopened.editable()
	unknownRoot.Levels[0].Scene.Objects[0].Components.Animation.UpperBodyRoot = "missing"
	if err := unknownRoot.validate(); err == nil || !strings.Contains(err.Error(), "찾을 수 없습니다") {
		t.Fatalf("unknown upper-body root accepted: %v", err)
	}
	noAttackTrack := reopened.editable()
	noAttackTrack.Assets[0].SkeletalGLTF = rewriteSkeletalClipTarget(t, noAttackTrack.Assets[0].SkeletalGLTF, "Attack", 2)
	if err := noAttackTrack.validate(); err == nil || !strings.Contains(err.Error(), "공격 클립") {
		t.Fatalf("attack clip without an upper-body track accepted: %v", err)
	}
	noLocomotionTrack := reopened.editable()
	noLocomotionTrack.Assets[0].SkeletalGLTF = rewriteSkeletalClipTarget(t, noLocomotionTrack.Assets[0].SkeletalGLTF, "Walk", 3)
	if err := noLocomotionTrack.validate(); err == nil || !strings.Contains(err.Error(), "대기·이동 클립") {
		t.Fatalf("locomotion clip without a lower-body track accepted: %v", err)
	}
	unusedSkin := reopened.editable()
	unusedSkin.Levels[0].Scene.Objects[0].Components.Animation.UpperBodyRoot = "unused-spine"
	unusedSkin.Assets[0].SkeletalGLTF = addUnreferencedSkinAndAttackTrack(t, unusedSkin.Assets[0].SkeletalGLTF)
	if err := unusedSkin.validate(); err == nil || !strings.Contains(err.Error(), "메시가 사용하는") {
		t.Fatalf("upper-body root from a skin unused by any mesh accepted: %v", err)
	}
	unusedAttackTrack := reopened.editable()
	unusedAttackTrack.Assets[0].SkeletalGLTF = addUnreferencedSkinChildAttackTrack(t, unusedAttackTrack.Assets[0].SkeletalGLTF, "joint")
	if err := unusedAttackTrack.validate(); err == nil || !strings.Contains(err.Error(), "공격 클립") {
		t.Fatalf("upper-body attack tracks from a skin unused by any mesh accepted: %v", err)
	}
	nonDefaultSceneSkin := reopened.editable()
	nonDefaultSceneSkin.Levels[0].Scene.Objects[0].Components.Animation.UpperBodyRoot = "non-default-spine"
	nonDefaultSceneSkin.Assets[0].SkeletalGLTF = addNonDefaultSceneSkinAndAttackTrack(t, nonDefaultSceneSkin.Assets[0].SkeletalGLTF)
	if err := nonDefaultSceneSkin.validate(); err == nil || !strings.Contains(err.Error(), "메시가 사용하는") {
		t.Fatalf("upper-body root from a skin used only outside the default scene accepted: %v", err)
	}
	offSceneJoints := reopened.editable()
	offSceneJoints.Levels[0].Scene.Objects[0].Components.Animation.UpperBodyRoot = "off-scene-spine"
	offSceneJoints.Assets[0].SkeletalGLTF = moveReferencedSkinJointsOutsideScene(t, offSceneJoints.Assets[0].SkeletalGLTF)
	if err := offSceneJoints.validate(); err == nil || !strings.Contains(err.Error(), "메시가 사용하는") {
		t.Fatalf("upper-body root from a referenced skin but outside the selected scene accepted: %v", err)
	}
	ancestorLocomotion := reopened.editable()
	ancestorLocomotion.Levels[0].Scene.Objects[0].Components.Animation.UpperBodyRoot = "joint"
	ancestorLocomotion.Assets[0].SkeletalGLTF = rewriteSkeletalClipTarget(t, ancestorLocomotion.Assets[0].SkeletalGLTF, "Idle", 0)
	ancestorLocomotion.Assets[0].SkeletalGLTF = rewriteSkeletalClipTarget(t, ancestorLocomotion.Assets[0].SkeletalGLTF, "Walk", 0)
	if err := ancestorLocomotion.validate(); err != nil {
		t.Fatalf("valid locomotion tracks on the skinned mesh's ancestor node were rejected: %v", err)
	}
}

func TestRootMotionPromotesRoundTripsAndRequiresPlanarActiveSkinTrack(t *testing.T) {
	project := animationControllerTestProject(t)
	project.Assets[0] = animationControllerRootMotionAsset(t)
	project.Levels[0].Scene.Objects[0].Components.Animation.RootMotionNode = "hips"
	project.promoteVersion()
	if project.Version != gameProjectRootMotionVersion {
		t.Fatalf("root motion did not promote project to format 33: %d", project.Version)
	}
	if err := project.validate(); err != nil {
		t.Fatal("valid planar root motion rejected:", err)
	}
	raw, err := project.portable()
	if err != nil {
		t.Fatal("serialize root motion:", err)
	}
	reopened, err := parseProject(raw)
	if err != nil {
		t.Fatal("reopen format-33 root motion:", err)
	}
	if reopened.Version != gameProjectRootMotionVersion || reopened.Levels[0].Scene.Objects[0].Components.Animation.RootMotionNode != "hips" {
		t.Fatalf("root motion did not survive project round trip: version=%d animation=%+v", reopened.Version, reopened.Levels[0].Scene.Objects[0].Components.Animation)
	}
	rootMotionOnlyLower := reopened.editable()
	rootMotionOnlyLower.Levels[0].Scene.Objects[0].Components.Animation.UpperBodyRoot = "joint"
	if err := rootMotionOnlyLower.validate(); err == nil || !strings.Contains(err.Error(), "상체 루트 본 바깥의 트랙") {
		t.Fatalf("upper-body layers accepted an extracted root-motion track as their only lower-body animation: %v", err)
	}

	oldFormat := reopened.editable()
	oldFormat.Version = gameProjectUpperBodyLayersVersion
	if err := oldFormat.validate(); err == nil || !strings.Contains(err.Error(), "형식 33") {
		t.Fatalf("format 32 project accepted root motion: %v", err)
	}
	unknownRoot := reopened.editable()
	unknownRoot.Levels[0].Scene.Objects[0].Components.Animation.RootMotionNode = "missing"
	if err := unknownRoot.validate(); err == nil || !strings.Contains(err.Error(), "찾을 수 없습니다") {
		t.Fatalf("unknown root motion node accepted: %v", err)
	}
	missingTrack := reopened.editable()
	missingTrack.Assets[0].SkeletalGLTF = rewriteSkeletalClipTarget(t, missingTrack.Assets[0].SkeletalGLTF, "Walk", 3)
	if err := missingTrack.validate(); err == nil || !strings.Contains(err.Error(), "translation 트랙") {
		t.Fatalf("move clip without root translation accepted: %v", err)
	}
	vertical := animationControllerTestProject(t)
	vertical.Levels[0].Scene.Objects[0].Components.Animation.RootMotionNode = "hips"
	vertical.promoteVersion()
	if err := vertical.validate(); err == nil || !strings.Contains(err.Error(), "수평 translation") {
		t.Fatalf("vertical root track accepted as physics root motion: %v", err)
	}
	rotatedParent := reopened.editable()
	var document map[string]any
	if err := json.Unmarshal([]byte(rotatedParent.Assets[0].SkeletalGLTF), &document); err != nil {
		t.Fatal("decode root-motion GLTF:", err)
	}
	document["nodes"].([]any)[0].(map[string]any)["rotation"] = []float64{0, .70710678, 0, .70710678}
	encoded, err := json.Marshal(document)
	if err != nil {
		t.Fatal("encode rotated-parent GLTF:", err)
	}
	rotatedParent.Assets[0].SkeletalGLTF = string(encoded)
	if err := rotatedParent.validate(); err == nil || !strings.Contains(err.Error(), "회전·크기") {
		t.Fatalf("rotated root-motion ancestor accepted: %v", err)
	}
	rotatedRoot := reopened.editable()
	if err := json.Unmarshal([]byte(rotatedRoot.Assets[0].SkeletalGLTF), &document); err != nil {
		t.Fatal("decode root-motion GLTF:", err)
	}
	document["nodes"].([]any)[2].(map[string]any)["rotation"] = []float64{0, .70710678, 0, .70710678}
	encoded, err = json.Marshal(document)
	if err != nil {
		t.Fatal("encode rotated root GLTF:", err)
	}
	rotatedRoot.Assets[0].SkeletalGLTF = string(encoded)
	if err := rotatedRoot.validate(); err == nil || !strings.Contains(err.Error(), "루트 모션 본은 회전·크기") {
		t.Fatalf("rotated root-motion joint accepted: %v", err)
	}
}

func rewriteSkeletalClipTarget(t *testing.T, payload, name string, node int) string {
	t.Helper()
	var document map[string]any
	if err := json.Unmarshal([]byte(payload), &document); err != nil {
		t.Fatal("decode skeletal fixture:", err)
	}
	for _, value := range document["animations"].([]any) {
		animation := value.(map[string]any)
		if animation["name"] != name {
			continue
		}
		channel := animation["channels"].([]any)[0].(map[string]any)
		channel["target"].(map[string]any)["node"] = float64(node)
	}
	raw, err := json.Marshal(document)
	if err != nil {
		t.Fatal("encode skeletal fixture:", err)
	}
	return string(raw)
}

func addUnreferencedSkinAndAttackTrack(t *testing.T, payload string) string {
	t.Helper()
	var document map[string]any
	if err := json.Unmarshal([]byte(payload), &document); err != nil {
		t.Fatal("decode skeletal fixture:", err)
	}
	nodes := document["nodes"].([]any)
	root := nodes[0].(map[string]any)
	children, _ := root["children"].([]any)
	root["children"] = append(children, float64(len(nodes)))
	rootIndex, handIndex := float64(len(nodes)), float64(len(nodes)+1)
	document["nodes"] = append(nodes,
		map[string]any{"name": "unused-spine", "children": []any{handIndex}},
		map[string]any{"name": "unused-hand"},
	)
	document["skins"] = append(document["skins"].([]any), map[string]any{"joints": []any{rootIndex, handIndex}})
	for _, value := range document["animations"].([]any) {
		animation := value.(map[string]any)
		if animation["name"] != "Attack" {
			continue
		}
		channels := animation["channels"].([]any)
		sampler := channels[0].(map[string]any)["sampler"]
		animation["channels"] = append(channels, map[string]any{
			"sampler": sampler,
			"target":  map[string]any{"node": handIndex, "path": "translation"},
		})
	}
	raw, err := json.Marshal(document)
	if err != nil {
		t.Fatal("encode skeletal fixture:", err)
	}
	return string(raw)
}

func addUnreferencedSkinChildAttackTrack(t *testing.T, payload, parentName string) string {
	t.Helper()
	var document map[string]any
	if err := json.Unmarshal([]byte(payload), &document); err != nil {
		t.Fatal("decode skeletal fixture:", err)
	}
	nodes := document["nodes"].([]any)
	parentIndex := -1
	for index, value := range nodes {
		if value.(map[string]any)["name"] == parentName {
			parentIndex = index
			break
		}
	}
	if parentIndex < 0 {
		t.Fatalf("skeletal fixture omitted parent node %q", parentName)
	}
	rootIndex, handIndex := float64(len(nodes)), float64(len(nodes)+1)
	parent := nodes[parentIndex].(map[string]any)
	children, _ := parent["children"].([]any)
	parent["children"] = append(children, rootIndex)
	document["nodes"] = append(nodes,
		map[string]any{"name": "unused-spine", "children": []any{handIndex}},
		map[string]any{"name": "unused-hand"},
	)
	document["skins"] = append(document["skins"].([]any), map[string]any{"joints": []any{rootIndex, handIndex}})
	for _, value := range document["animations"].([]any) {
		animation := value.(map[string]any)
		if animation["name"] != "Attack" {
			continue
		}
		channels := animation["channels"].([]any)
		sampler := channels[0].(map[string]any)["sampler"]
		animation["channels"] = []any{map[string]any{
			"sampler": sampler,
			"target":  map[string]any{"node": handIndex, "path": "translation"},
		}}
	}
	raw, err := json.Marshal(document)
	if err != nil {
		t.Fatal("encode skeletal fixture:", err)
	}
	return string(raw)
}

func addNonDefaultSceneSkinAndAttackTrack(t *testing.T, payload string) string {
	t.Helper()
	var document map[string]any
	if err := json.Unmarshal([]byte(payload), &document); err != nil {
		t.Fatal("decode skeletal fixture:", err)
	}
	nodes := document["nodes"].([]any)
	sceneRoot, meshNode, spine, hand := float64(len(nodes)), float64(len(nodes)+1), float64(len(nodes)+2), float64(len(nodes)+3)
	document["nodes"] = append(nodes,
		map[string]any{"children": []any{meshNode, spine}},
		map[string]any{"mesh": float64(0), "skin": float64(1)},
		map[string]any{"name": "non-default-spine", "children": []any{hand}},
		map[string]any{"name": "non-default-hand"},
	)
	scenes := document["scenes"].([]any)
	document["scenes"] = append(scenes, map[string]any{"nodes": []any{sceneRoot}})
	document["skins"] = append(document["skins"].([]any), map[string]any{"joints": []any{spine, hand}})
	for _, value := range document["animations"].([]any) {
		animation := value.(map[string]any)
		if animation["name"] != "Attack" {
			continue
		}
		channels := animation["channels"].([]any)
		sampler := channels[0].(map[string]any)["sampler"]
		animation["channels"] = append(channels, map[string]any{
			"sampler": sampler,
			"target":  map[string]any{"node": hand, "path": "translation"},
		})
	}
	raw, err := json.Marshal(document)
	if err != nil {
		t.Fatal("encode skeletal fixture:", err)
	}
	return string(raw)
}

func moveReferencedSkinJointsOutsideScene(t *testing.T, payload string) string {
	t.Helper()
	var document map[string]any
	if err := json.Unmarshal([]byte(payload), &document); err != nil {
		t.Fatal("decode skeletal fixture:", err)
	}
	nodes := document["nodes"].([]any)
	spine, hand := float64(len(nodes)), float64(len(nodes)+1)
	document["nodes"] = append(nodes,
		map[string]any{"name": "off-scene-spine", "children": []any{hand}},
		map[string]any{"name": "off-scene-hand"},
	)
	skin := document["skins"].([]any)[0].(map[string]any)
	skin["joints"] = []any{spine, hand}
	for _, value := range document["animations"].([]any) {
		animation := value.(map[string]any)
		if animation["name"] != "Attack" {
			continue
		}
		channels := animation["channels"].([]any)
		channel := channels[0].(map[string]any)
		channel["target"].(map[string]any)["node"] = hand
	}
	raw, err := json.Marshal(document)
	if err != nil {
		t.Fatal("encode skeletal fixture:", err)
	}
	return string(raw)
}

func TestAnimationEventMarkersHaveFormat31AISchema(t *testing.T) {
	root := extendBehaviorSchemaForProject(patchSchema(), gameProjectAnimationEventsVersion)
	componentEdits := root["properties"].(schema)["componentEdits"].(schema)
	components := componentEdits["items"].(schema)["properties"].(schema)["components"].(schema)
	variants := components["items"].(schema)["anyOf"].([]schema)
	var animation, collider schema
	for _, variant := range variants {
		properties, ok := variant["properties"].(schema)
		if !ok {
			continue
		}
		typeField, ok := properties["type"].(schema)
		if !ok {
			continue
		}
		if reflect.DeepEqual(typeField["enum"], []any{"animation"}) {
			animation = variant
		}
		if reflect.DeepEqual(typeField["enum"], []any{"collider"}) {
			collider = variant
		}
	}
	if animation == nil || collider == nil {
		t.Fatal("format-31 AI schema omitted animation or collider component")
	}
	animationProperties := animation["properties"].(schema)
	if !reflect.DeepEqual(animation["required"], []string{"type", "idleClip", "moveClip", "attackClip", "fadeSeconds", "events"}) {
		t.Fatalf("format-31 AI animation schema must require the marker field: %#v", animation["required"])
	}
	events := animationProperties["events"].(schema)
	marker, ok := events["items"].(schema)
	if events["type"] != "array" || events["maxItems"] != maxAnimationEventMarkers || !ok || marker["additionalProperties"] != false {
		t.Fatalf("format-31 AI marker schema is not a closed array capped at %d: %#v", maxAnimationEventMarkers, events)
	}
	markerProperties := marker["properties"].(schema)
	if !reflect.DeepEqual(marker["required"], []string{"time", "signal"}) || markerProperties["time"].(schema)["type"] != "number" || markerProperties["time"].(schema)["minimum"] != 0 || markerProperties["time"].(schema)["maximum"] != 600 || markerProperties["signal"].(schema)["type"] != "string" {
		t.Fatalf("AI markers must require bounded numeric time and a signal string: %#v", marker)
	}
	parts := collider["properties"].(schema)["parts"].(schema)
	if parts["maxItems"] != 7 || parts["items"].(schema)["properties"].(schema)["shape"] == nil {
		t.Fatalf("collider parts schema changed while adding animation marker schema: %#v", parts)
	}
}

func TestUpperBodyAnimationLayerAISchemaIsFormat32Optional(t *testing.T) {
	containsUpperBodyRoot := func(projectVersion int) bool {
		root := extendBehaviorSchemaForProject(patchSchema(), projectVersion)
		componentEdits := root["properties"].(schema)["componentEdits"].(schema)
		components := componentEdits["items"].(schema)["properties"].(schema)["components"].(schema)
		for _, variant := range components["items"].(schema)["anyOf"].([]schema) {
			properties, ok := variant["properties"].(schema)
			if !ok {
				continue
			}
			if reflect.DeepEqual(properties["type"].(schema)["enum"], []any{"animation"}) {
				if _, exists := properties["upperBodyRoot"]; exists {
					return true
				}
			}
		}
		return false
	}
	if containsUpperBodyRoot(gameProjectAnimationEventsVersion) {
		t.Fatal("format-31 AI schema exposed a format-32 upper-body field")
	}
	if !containsUpperBodyRoot(gameProjectUpperBodyLayersVersion) {
		t.Fatal("format-32 AI schema omitted the optional upperBodyRoot field")
	}
}

func TestRootMotionAISchemaIsFormat33Optional(t *testing.T) {
	containsRootMotionNode := func(projectVersion int) bool {
		root := extendBehaviorSchemaForProject(patchSchema(), projectVersion)
		componentEdits := root["properties"].(schema)["componentEdits"].(schema)
		components := componentEdits["items"].(schema)["properties"].(schema)["components"].(schema)
		for _, variant := range components["items"].(schema)["anyOf"].([]schema) {
			properties, ok := variant["properties"].(schema)
			if ok && reflect.DeepEqual(properties["type"].(schema)["enum"], []any{"animation"}) {
				if _, exists := properties["rootMotionNode"]; exists {
					return true
				}
			}
		}
		return false
	}
	if containsRootMotionNode(gameProjectUpperBodyLayersVersion) {
		t.Fatal("format-32 AI schema exposed the format-33 rootMotionNode field")
	}
	if !containsRootMotionNode(gameProjectRootMotionVersion) {
		t.Fatal("format-33 AI schema omitted the optional rootMotionNode field")
	}
}

func TestAnimationControllerPassesPlaybackHostValidation(t *testing.T) {
	project := animationControllerTestProject(t)
	project.promoteVersion()
	scene := project.Levels[0].Scene
	scene.Assets = project.Assets
	scene.Logic = nil
	raw, err := json.Marshal(scene)
	if err != nil {
		t.Fatal("serialize format-30 playback scene:", err)
	}
	if err := validatePlaybackContextWithVersion(raw, json.RawMessage(`[]`), gameProjectAnimationControllerVersion); err != nil {
		t.Fatal("format-30 animation controller rejected by playback host:", err)
	}
	if err := validatePlaybackContextWithVersion(raw, json.RawMessage(`[]`), gameProjectSkeletalAnimationVersion); err == nil || !strings.Contains(err.Error(), "형식 30") {
		t.Fatalf("format-29 playback context accepted a format-30 controller: %v", err)
	}
}

func TestAnimationControllerRequiresDistinctClipsControllerAndSceneOnly(t *testing.T) {
	var browserAnimationComponent bool
	for _, definition := range browserComponentCatalog() {
		if definition["id"] == "animation" {
			browserAnimationComponent = true
		}
	}
	if !browserAnimationComponent {
		t.Fatal("browser editor component catalog omitted the animation state controller")
	}
	valid := Object{ID: "hero", Name: "캐릭터", Type: "entity", AssetID: "skeletal", Components: &Components{
		Controller: &ControllerComponent{Speed: 4, Jump: 7},
		Animation:  &AnimationComponent{IdleClip: "Idle", MoveClip: "Walk", AttackClip: "Attack", FadeSeconds: .2},
	}}
	if err := valid.validateComponents(nil, gameProjectAnimationControllerVersion); err != nil {
		t.Fatal("valid animation controller rejected:", err)
	}
	if err := valid.validateComponents(nil, gameProjectAnimationControllerVersion-1); err == nil || !strings.Contains(err.Error(), "형식 30") {
		t.Fatalf("format 29 accepted animation controller: %v", err)
	}
	for name, mutate := range map[string]func(*Object){
		"idle and move overlap":   func(object *Object) { object.Components.Animation.MoveClip = "Idle" },
		"attack and move overlap": func(object *Object) { object.Components.Animation.AttackClip = "Walk" },
		"fade too long":           func(object *Object) { object.Components.Animation.FadeSeconds = 2.01 },
		"no controlled role":      func(object *Object) { object.Components.Controller = nil },
		"no asset":                func(object *Object) { object.AssetID = "" },
	} {
		t.Run(name, func(t *testing.T) {
			candidate := valid
			candidate.Components = cloneComponents(valid.Components)
			mutate(&candidate)
			if err := candidate.validateComponents(nil, gameProjectAnimationControllerVersion); err == nil {
				t.Fatal("invalid animation controller accepted")
			}
		})
	}

	var components Components
	if err := json.Unmarshal([]byte(`{"animation":{"idleClip":"Idle","moveClip":"Walk","attackClip":"Attack"}}`), &components); err == nil {
		t.Fatal("animation controller accepted a missing fadeSeconds field")
	}

	prefabProject := animationControllerTestProject(t)
	prefabProject.promoteVersion()
	prefabProject.Prefabs[0].Objects[0].Components = cloneComponents(valid.Components)
	if err := prefabProject.validate(); err == nil || !strings.Contains(err.Error(), "프리팹") {
		t.Fatalf("dynamic prefab accepted a player animation state controller: %v", err)
	}
}
