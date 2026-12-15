package studioapp

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"vibereal.studio/editor/internal/enginewire"
)

func TestRuntimeSeedPreservesPlaybackMetadataOutsideStrictAuthoringScene(t *testing.T) {
	scene := sample()
	scene.Version = 4
	raw, _ := json.Marshal(scene)
	var source map[string]json.RawMessage
	_ = json.Unmarshal(raw, &source)
	state := json.RawMessage(`{"registry":{"session":"game","levelId":"room","revision":0,"nextGeneration":1,"actors":[{"id":"player","prototypeId":"prototype_0","generation":0,"active":true},{"id":"exit","prototypeId":"prototype_1","generation":0,"active":true}]},"placements":[{"id":"player","position":[0,0,0],"rotation":[0,0,0],"scale":1,"scale3":[1,1,1]},{"id":"exit","position":[0,0,-3],"rotation":[0,0,0],"scale":1,"scale3":[1,1,1]}],"camera":{"controller":{"session":"game","levelId":"room","actorId":"player","generation":0},"focus":[0,0,0]},"collected":0}`)
	source["arrivalGateId"] = json.RawMessage(`"exit"`)
	source["gameState"] = json.RawMessage(`{}`)
	source["visit"], _ = json.Marshal(fields{"hidden": []string{}, "remaining": nil, "lifecycle": state})
	input, _ := json.Marshal(source)
	before := bytes.Clone(input)
	v, err := seedRuntimeVisit(input, json.RawMessage(`[]`), "game", "room")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(input, before) || !bytes.Equal(v.restored, state) {
		t.Fatal("source or saved lifecycle changed")
	}
	var playback map[string]json.RawMessage
	_ = json.Unmarshal(v.scene, &playback)
	if string(playback["arrivalGateId"]) != `"exit"` || string(playback["gameState"]) != `{}` {
		t.Fatal("host metadata dropped")
	}
	if bytes.Contains(playback["visit"], []byte(`"lifecycle"`)) {
		t.Fatal("lifecycle leaked into authoring visit validation")
	}
	if err := validatePlaybackContext(v.scene, v.library); err != nil {
		t.Fatal(err)
	}
	// Synthetic triangle data checks catalog ownership and Start binding only;
	// real worker geometry is covered by native_runtime_render.py.
	key := "shared"
	triangle := base64.StdEncoding.EncodeToString(make([]byte, 72))
	mesh := runtimeMeshResult{EnvironmentMeshKey: "env", Parts: []enginewire.RuntimePart{{ID: "env", Vertices: triangle}, {ID: key, Vertices: triangle}}, PrototypeMeshes: []enginewire.RuntimePrototypeMesh{{PrototypeID: "prototype_0", MeshKey: &key}, {PrototypeID: "prototype_1", MeshKey: &key}}}
	prepare, err := v.installMesh(&mesh)
	if err != nil {
		t.Fatal(err)
	}
	if prepare.VisitEpoch != v.epoch || len(v.context) == 0 {
		t.Fatal("catalog not bound to start")
	}
	committed := bytes.Clone(v.context)
	mesh.PrototypeMeshes[0].PrototypeID = "missing"
	if _, err := v.installMesh(&mesh); err == nil || !bytes.Equal(committed, v.context) {
		t.Fatal("failed prepare overwrote accepted Start")
	}
	source["futureAuthoringField"] = json.RawMessage(`true`)
	unknown, _ := json.Marshal(source)
	if _, err := seedRuntimeVisit(unknown, json.RawMessage(`[]`), "game", "room"); err == nil {
		t.Fatal("unknown authored field bypassed strict Scene validation")
	}
}

func TestRuntimePrepareCarriesNativeAuthoredLightsAndDirectionalShadow(t *testing.T) {
	scene := sample()
	scene.Version = gameProjectAuthoredLightsVersion
	scene.Objects = append(scene.Objects, Object{ID: "lamp", Type: "entity", Name: "등불", Scale: 1, Components: &Components{Light: validAuthoredLight()}})
	raw, _ := json.Marshal(scene)
	visit, err := seedRuntimeVisit(raw, json.RawMessage(`[]`), "game", "room")
	if err != nil {
		t.Fatal(err)
	}
	key := "shared"
	triangle := base64.StdEncoding.EncodeToString(make([]byte, 72))
	mesh := runtimeMeshResult{EnvironmentMeshKey: "env", Parts: []enginewire.RuntimePart{{ID: "env", Vertices: triangle}, {ID: key, Vertices: triangle}}, PrototypeMeshes: []enginewire.RuntimePrototypeMesh{{PrototypeID: "prototype_0", MeshKey: &key}, {PrototypeID: "prototype_1", MeshKey: &key}, {PrototypeID: "prototype_2"}}}
	prepare, err := visit.installMesh(&mesh)
	if err != nil || len(prepare.Lights) != 1 || prepare.Lights[0].ObjectID != "lamp" || prepare.Lights[0].Kind != "point" {
		t.Fatalf("native runtime prepare lost authored light: %#v %v", prepare.Lights, err)
	}
	scene.Objects[2].Components.Light.CastShadow = true
	shadowScene, _ := json.Marshal(scene)
	shadowVisit, err := seedRuntimeVisit(shadowScene, json.RawMessage(`[]`), "game", "room")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := shadowVisit.installMesh(&mesh); err == nil || !strings.Contains(err.Error(), "그림자") {
		t.Fatal("unsupported native shadow request was not surfaced", err)
	}
	scene.Objects[2].Components.Light.Kind = "directional"
	directionalRaw, _ := json.Marshal(scene)
	directionalVisit, err := seedRuntimeVisit(directionalRaw, json.RawMessage(`[]`), "game", "room")
	if err != nil {
		t.Fatal(err)
	}
	directionalPrepare, err := directionalVisit.installMesh(&mesh)
	if err != nil || len(directionalPrepare.Lights) != 1 || !directionalPrepare.Lights[0].CastShadow || directionalPrepare.Lights[0].ShadowResolution != 512 {
		t.Fatalf("native directional shadow was not carried to runtime: %#v %v", directionalPrepare.Lights, err)
	}
}

func TestRuntimePBRTexturesResolveSharedPNGAndUVOrigins(t *testing.T) {
	pngBytes := gameUITestPNG(t, 2, 1)
	encodedPNG := base64.StdEncoding.EncodeToString(pngBytes)
	image := Asset{ID: "base_image", Name: "Base map", Kind: "image", PNG: encodedPNG}
	normal := Asset{ID: "normal_image", Name: "Normal map", Kind: "image", PNG: encodedPNG}
	metalRoughness := Asset{ID: "metalrough_image", Name: "Metal roughness map", Kind: "image", PNG: encodedPNG}
	imageScene, err := json.Marshal(fields{"assets": []Asset{image, normal, metalRoughness}})
	if err != nil {
		t.Fatal(err)
	}
	parts := []enginewire.RuntimePart{
		{ID: "mesh_a", PBR: &enginewire.RuntimePBRMaterial{Roughness: .4, AlphaMode: "MASK", AlphaCutoff: pbrFloat(.37), BaseColorImageID: image.ID, NormalImageID: normal.ID, MetalRoughnessImageID: metalRoughness.ID, UVOrigin: "bottom-left"}},
		{ID: "mesh_b", PBR: &enginewire.RuntimePBRMaterial{Roughness: .7, BaseColorImageID: image.ID, UVOrigin: "bottom-left"}},
		{ID: "mesh_c", PBR: &enginewire.RuntimePBRMaterial{Roughness: .5, BaseColorImageID: image.ID, UVOrigin: "top-left"}},
	}
	textures, err := runtimePBRTextures(parts, imageScene)
	if err != nil {
		t.Fatal(err)
	}
	if len(textures) != 4 || textures[0].ID != "texture_0" || textures[1].ID != "texture_1" || textures[2].ID != "texture_2" || textures[3].ID != "texture_3" ||
		textures[0].Width != 2 || textures[0].Height != 1 || textures[0].PNG != encodedPNG ||
		textures[0].UVOrigin != "bottom-left" || textures[1].UVOrigin != "bottom-left" || textures[3].UVOrigin != "top-left" {
		t.Fatalf("resolved texture catalog: %+v", textures)
	}
	if parts[0].PBR.BaseColorTextureID != textures[0].ID || parts[0].PBR.NormalTextureID != textures[1].ID || parts[0].PBR.MetalRoughnessTextureID != textures[2].ID || parts[1].PBR.BaseColorTextureID != textures[0].ID || parts[2].PBR.BaseColorTextureID != textures[3].ID ||
		parts[0].PBR.BaseColorImageID != "" || parts[0].PBR.NormalImageID != "" || parts[0].PBR.MetalRoughnessImageID != "" || parts[0].PBR.UVOrigin != "" || parts[0].PBR.AlphaMode != "MASK" || parts[0].PBR.AlphaCutoff == nil || *parts[0].PBR.AlphaCutoff != .37 {
		t.Fatalf("prepared material references were not normalized: %+v", parts)
	}
	if _, err := runtimePBRTextures([]enginewire.RuntimePart{{ID: "missing", PBR: &enginewire.RuntimePBRMaterial{NormalImageID: "absent"}}}, imageScene); err == nil {
		t.Fatal("missing image reference accepted")
	} else if message := err.Error(); !strings.Contains(message, "파트 ID ‘missing’") || !strings.Contains(message, "법선") || !strings.Contains(message, "absent") {
		t.Fatalf("missing image diagnostic lacks the mesh part, map role, or image ID: %s", message)
	}
	brokenScene, _ := json.Marshal(fields{"assets": []Asset{{ID: "bad_image", Name: "Bad map", Kind: "image", PNG: "not-base64"}}})
	if _, err := runtimePBRTextures([]enginewire.RuntimePart{{ID: "bad", PBR: &enginewire.RuntimePBRMaterial{MetalRoughnessImageID: "bad_image"}}}, brokenScene); err == nil {
		t.Fatal("invalid referenced PNG accepted")
	} else if message := err.Error(); !strings.Contains(message, "파트 ID ‘bad’") || !strings.Contains(message, "금속·거칠기") || !strings.Contains(message, "bad_image") {
		t.Fatalf("invalid PNG diagnostic lacks the mesh part, map role, or image ID: %s", message)
	}
	wrongKindScene := []byte(`{"assets":[{"id":"not_png","name":"Not PNG","kind":"audio","audioWav":"UklGRg=="}]}`)
	if _, err := runtimePBRTextures([]enginewire.RuntimePart{{ID: "wrong_kind", PBR: &enginewire.RuntimePBRMaterial{BaseColorImageID: "not_png"}}}, wrongKindScene); err == nil {
		t.Fatal("non-image asset accepted as a base-color PNG")
	} else if message := err.Error(); !strings.Contains(message, "파트 ID ‘wrong_kind’") || !strings.Contains(message, "기본색") || !strings.Contains(message, "not_png") {
		t.Fatalf("wrong-kind diagnostic lacks the mesh part, map role, or image ID: %s", message)
	}
}

func TestRuntimeACKRejectsPublishedFailureAndIgnoresObsoleteOrDuplicateSuccess(t *testing.T) {
	for _, pending := range []bool{false, true} {
		d := desktop{runtimeVisit: &desktopRuntimeVisit{epoch: "current", revision: 7}}
		if pending {
			d.runtimeVisit.ackDeadline = time.Now().Add(time.Second)
		}
		if err := d.runtimePrepared(desktopInput{VisitEpoch: "old", ResourceRevision: 99, OK: false}); err != nil {
			t.Fatal("obsolete epoch affected current visit")
		}
		if err := d.runtimePrepared(desktopInput{VisitEpoch: "current", ResourceRevision: 6, OK: false}); err != nil {
			t.Fatal("obsolete catalog affected current visit")
		}
		if err := d.runtimePrepared(desktopInput{VisitEpoch: "current", ResourceRevision: 7, OK: false, Message: "GPU failed"}); err == nil {
			t.Fatal("matching GPU failure ignored")
		}
		if !pending {
			if err := d.runtimePrepared(desktopInput{VisitEpoch: "current", ResourceRevision: 7, OK: true}); err != nil {
				t.Fatal(err)
			}
		}
	}
}
