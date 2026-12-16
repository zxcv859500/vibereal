package studioapp

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func skeletalFixtureBinary() []byte {
	data := make([]byte, 200)
	putFloats := func(offset int, values ...float32) {
		for _, value := range values {
			binary.LittleEndian.PutUint32(data[offset:offset+4], math.Float32bits(value))
			offset += 4
		}
	}
	putFloats(0, 0, 0, 0, 1, 0, 0, 0, 1, 0)
	for offset := 36; offset < 48; offset += 4 {
		data[offset] = 0
		data[offset+1] = 0
		data[offset+2] = 0
		data[offset+3] = 0
	}
	putFloats(48, 1, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0)
	for offset, value := range []uint16{0, 1, 2} {
		binary.LittleEndian.PutUint16(data[96+offset*2:], value)
	}
	putFloats(104, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1)
	putFloats(168, 0, 1)
	putFloats(176, 0, 0, 0, 0, 1, 0)
	return data
}

func skeletalFixtureDocument(uri string) []byte {
	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []any{map[string]any{"nodes": []int{0}}},
		"nodes": []any{
			map[string]any{"children": []int{1, 2}},
			map[string]any{"mesh": 0, "skin": 0},
			map[string]any{"name": "hips", "children": []int{3}},
			map[string]any{"name": "joint"},
		},
		"meshes": []any{map[string]any{"primitives": []any{map[string]any{
			"attributes": map[string]int{"POSITION": 0, "JOINTS_0": 1, "WEIGHTS_0": 2},
			"indices":    3,
		}}}},
		"skins":      []any{map[string]any{"joints": []int{2, 3}}},
		"animations": []any{map[string]any{"name": "Walk", "samplers": []any{map[string]any{"input": 5, "output": 6}}, "channels": []any{map[string]any{"sampler": 0, "target": map[string]any{"node": 2, "path": "translation"}}}}},
		"buffers":    []any{map[string]any{"uri": uri, "byteLength": 200}},
		"bufferViews": []any{
			map[string]any{"buffer": 0, "byteOffset": 0, "byteLength": 36},
			map[string]any{"buffer": 0, "byteOffset": 36, "byteLength": 12},
			map[string]any{"buffer": 0, "byteOffset": 48, "byteLength": 48},
			map[string]any{"buffer": 0, "byteOffset": 96, "byteLength": 6},
			map[string]any{"buffer": 0, "byteOffset": 104, "byteLength": 64},
			map[string]any{"buffer": 0, "byteOffset": 168, "byteLength": 8},
			map[string]any{"buffer": 0, "byteOffset": 176, "byteLength": 24},
		},
		"accessors": []any{
			map[string]any{"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3", "min": []float64{0, 0, 0}, "max": []float64{1, 1, 0}},
			map[string]any{"bufferView": 1, "componentType": 5121, "count": 3, "type": "VEC4"},
			map[string]any{"bufferView": 2, "componentType": 5126, "count": 3, "type": "VEC4"},
			map[string]any{"bufferView": 3, "componentType": 5123, "count": 3, "type": "SCALAR"},
			map[string]any{"bufferView": 4, "componentType": 5126, "count": 1, "type": "MAT4"},
			map[string]any{"bufferView": 5, "componentType": 5126, "count": 2, "type": "SCALAR", "min": []float64{0}, "max": []float64{1}},
			map[string]any{"bufferView": 6, "componentType": 5126, "count": 2, "type": "VEC3"},
		},
	}
	raw, _ := json.Marshal(doc)
	return raw
}

func writeSkeletalFixture(t *testing.T, ext string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "animated"+ext)
	binaryData := skeletalFixtureBinary()
	if ext == ".gltf" {
		bufferPath := filepath.Join(dir, "animated.bin")
		if err := os.WriteFile(bufferPath, binaryData, 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, skeletalFixtureDocument("animated.bin"), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	document := skeletalFixtureDocument("")
	for len(document)%4 != 0 {
		document = append(document, ' ')
	}
	length := 12 + 8 + len(document) + 8 + len(binaryData)
	glb := make([]byte, length)
	binary.LittleEndian.PutUint32(glb[0:4], 0x46546c67)
	binary.LittleEndian.PutUint32(glb[4:8], 2)
	binary.LittleEndian.PutUint32(glb[8:12], uint32(length))
	offset := 12
	binary.LittleEndian.PutUint32(glb[offset:offset+4], uint32(len(document)))
	binary.LittleEndian.PutUint32(glb[offset+4:offset+8], 0x4e4f534a)
	copy(glb[offset+8:], document)
	offset += 8 + len(document)
	binary.LittleEndian.PutUint32(glb[offset:offset+4], uint32(len(binaryData)))
	binary.LittleEndian.PutUint32(glb[offset+4:offset+8], 0x004e4942)
	copy(glb[offset+8:], binaryData)
	if err := os.WriteFile(path, glb, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSkeletalGLTFImportEmbedsSourceAndPromotesProject(t *testing.T) {
	for _, ext := range []string{".gltf", ".glb"} {
		t.Run(ext, func(t *testing.T) {
			path := writeSkeletalFixture(t, ext)
			mesh, payload, center, clips, err := importAnimatedGLTFAsset(context.Background(), path, "animated"+ext)
			if err != nil {
				t.Fatal("import skeletal source:", err)
			}
			if mesh.Name != "animated"+ext || len(mesh.Indices) != 3 || len(payload) == 0 || len(clips) != 1 || clips[0].Name != "Walk" || clips[0].Duration != 1 {
				t.Fatalf("import result lost bind pose or clip metadata: mesh=%+v center=%v clips=%+v payload=%d", mesh, center, clips, len(payload))
			}
			if ext == ".gltf" && strings.Contains(payload, "animated.bin") || !strings.Contains(payload, "data:application/octet-stream;base64,") {
				t.Fatal("portable project retained an external binary buffer")
			}
			asset := Asset{ID: "skeletal", Name: "animated", Model: mesh, SkeletalGLTF: payload, SkeletalCenter: []float64{center[0], center[1], center[2]}, AnimationClips: clips, AnimationClip: clips[0].Name}
			if err := asset.validate(); err != nil {
				t.Fatal("imported asset did not pass project validation:", err)
			}
			project := sharedFunctionProject(t)
			project.Assets = []Asset{asset}
			project.promoteVersion()
			if project.Version != gameProjectSkeletalAnimationVersion {
				t.Fatalf("skeletal asset did not promote project format 29: %d", project.Version)
			}
			portable, err := project.portable()
			if err != nil {
				t.Fatal("serialize portable skeletal project:", err)
			}
			loaded, err := parseProject(portable)
			if err != nil || len(loaded.Assets) != 1 || loaded.Assets[0].SkeletalGLTF != payload || loaded.Assets[0].AnimationClip != "Walk" {
				t.Fatalf("skeletal project did not survive portable round-trip: err=%v asset=%+v", err, loaded.Assets)
			}
		})
	}
}

func TestSkeletalGLTFWithoutScenesNormalizesHierarchyRootsForPlayback(t *testing.T) {
	path := writeSkeletalFixture(t, ".gltf")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal("read skeletal fixture:", err)
	}
	var source map[string]any
	if err := json.Unmarshal(raw, &source); err != nil {
		t.Fatal("decode skeletal fixture:", err)
	}
	delete(source, "scene")
	delete(source, "scenes")
	source["extras"] = map[string]any{"preserved": true}
	raw, err = json.Marshal(source)
	if err != nil {
		t.Fatal("encode scene-less skeletal fixture:", err)
	}
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal("write scene-less skeletal fixture:", err)
	}
	_, payload, _, _, err := importAnimatedGLTFAsset(context.Background(), path, "scene-less.gltf")
	if err != nil {
		t.Fatal("import scene-less skeletal source:", err)
	}
	var portable map[string]any
	if err := json.Unmarshal([]byte(payload), &portable); err != nil {
		t.Fatal("decode portable skeletal source:", err)
	}
	if portable["scene"] != float64(0) {
		t.Fatalf("scene-less skeletal source did not receive default scene index 0: %v", portable["scene"])
	}
	scenes, ok := portable["scenes"].([]any)
	if !ok || len(scenes) != 1 || !reflect.DeepEqual(scenes[0].(map[string]any)["nodes"], []any{float64(0)}) {
		t.Fatalf("hierarchy roots were not preserved in a default playback scene: %v", portable["scenes"])
	}
	if portable["extras"].(map[string]any)["preserved"] != true {
		t.Fatalf("default scene normalization dropped unknown glTF root fields: %v", portable["extras"])
	}
}

func TestReopeningFormat29NormalizesSceneLessSkeletalAsset(t *testing.T) {
	path := writeSkeletalFixture(t, ".gltf")
	mesh, payload, center, clips, err := importAnimatedGLTFAsset(context.Background(), path, "legacy.gltf")
	if err != nil {
		t.Fatal("import skeletal source:", err)
	}
	var source map[string]any
	if err := json.Unmarshal([]byte(payload), &source); err != nil {
		t.Fatal("decode stored skeletal source:", err)
	}
	delete(source, "scene")
	delete(source, "scenes")
	legacyPayload, err := json.Marshal(source)
	if err != nil {
		t.Fatal("encode legacy scene-less source:", err)
	}
	asset := Asset{ID: "skeletal", Name: "legacy", Kind: "mesh", Model: mesh, SkeletalGLTF: string(legacyPayload),
		SkeletalCenter: []float64{center[0], center[1], center[2]}, AnimationClips: clips, AnimationClip: clips[0].Name}
	project := singleLevel(sample())
	project.Version = gameProjectSkeletalAnimationVersion
	project.ProjectFunctions = []LogicFunction{}
	project.Prefabs = []PrefabDefinition{}
	project.PrefabInstances = []PrefabInstance{}
	project.PrefabRuleOrders = map[string][]PrefabRuleSlot{}
	project.ComponentTypes = []ComponentTypeDefinition{}
	project.Assets = []Asset{asset}
	raw, err := json.Marshal(project)
	if err != nil {
		t.Fatal("encode legacy format-29 project:", err)
	}
	reopened, err := parseProject(raw)
	if err != nil {
		t.Fatal("reopen legacy format-29 project:", err)
	}
	assertScene := func(label string, stored string) {
		t.Helper()
		var normalized map[string]any
		if err := json.Unmarshal([]byte(stored), &normalized); err != nil {
			t.Fatalf("decode %s skeletal asset: %v", label, err)
		}
		if normalized["scene"] != float64(0) {
			t.Fatalf("%s skeletal asset did not persist default scene 0: %v", label, normalized["scene"])
		}
		scenes, ok := normalized["scenes"].([]any)
		if !ok || len(scenes) != 1 || !reflect.DeepEqual(scenes[0].(map[string]any)["nodes"], []any{float64(0)}) {
			t.Fatalf("%s skeletal asset did not persist hierarchy root 0: %v", label, normalized["scenes"])
		}
	}
	assertScene("reopened", reopened.Assets[0].SkeletalGLTF)
	portable, err := reopened.portable()
	if err != nil {
		t.Fatal("save reopened legacy project:", err)
	}
	saved, err := parseProject(portable)
	if err != nil {
		t.Fatal("reopen saved legacy project:", err)
	}
	assertScene("saved", saved.Assets[0].SkeletalGLTF)
}

func TestSkeletalGLTFProjectExportsStandaloneAnimationRuntime(t *testing.T) {
	path := writeSkeletalFixture(t, ".gltf")
	mesh, payload, center, clips, err := importAnimatedGLTFAsset(context.Background(), path, "animated.gltf")
	if err != nil {
		t.Fatal("import skeletal source:", err)
	}
	asset := Asset{ID: "skeletal", Name: "animated", Kind: "mesh", Model: mesh, SkeletalGLTF: payload,
		SkeletalCenter: []float64{center[0], center[1], center[2]}, AnimationClips: clips, AnimationClip: clips[0].Name}
	project := singleLevel(sample())
	project.Version = gameProjectSkeletalAnimationVersion
	project.ProjectFunctions = []LogicFunction{}
	project.Prefabs = []PrefabDefinition{}
	project.PrefabInstances = []PrefabInstance{}
	project.PrefabRuleOrders = map[string][]PrefabRuleSlot{}
	project.ComponentTypes = []ComponentTypeDefinition{}
	project.Assets = []Asset{asset}
	project.Levels[0].Scene.Objects = append(project.Levels[0].Scene.Objects, Object{ID: "animated-rock", Type: "rock", Name: "애니메이션 바위", Scale: 1, AssetID: asset.ID})
	app := &studio{files: os.DirFS("../../web")}
	html, err := app.gameProjectHTML(project)
	if err != nil {
		t.Fatal("export standalone skeletal project:", err)
	}
	encodedPayload, err := json.Marshal(payload)
	if err != nil {
		t.Fatal("marshal expected source payload:", err)
	}
	if loader, source, clip, license := strings.Contains(html, "var VibeGLTF="), strings.Contains(html, string(encodedPayload)), strings.Contains(html, `"animationClip":"Walk"`), strings.Contains(html, "GLTFLoader and SkeletonUtils are bundled from Three.js r159"); !loader || !source || !clip || !license {
		t.Fatalf("standalone HTML omitted skeletal runtime data: loader=%t source=%t clip=%t addon-license=%t bytes=%d", loader, source, clip, license, len(html))
	}
}

func TestSkeletalGLTFImportRejectsIncompleteAndMalformedAnimation(t *testing.T) {
	path := writeSkeletalFixture(t, ".gltf")
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for name, input := range map[string]string{
		"no skin":                  strings.Replace(string(original), `"skins":[{"inverseBindMatrices":4,"joints":[2]}]`, `"skins":[]`, 1),
		"time metadata missing":    strings.Replace(string(original), `"max":[1],"min":[0]`, `"max":[1]`, 1),
		"unsupported channel path": strings.Replace(string(original), `"path":"translation"`, `"path":"weights"`, 1),
		"external buffer escaping": strings.Replace(string(original), `"uri":"animated.bin"`, `"uri":"../animated.bin"`, 1),
	} {
		t.Run(name, func(t *testing.T) {
			candidate := filepath.Join(t.TempDir(), "invalid.gltf")
			if err := os.WriteFile(candidate, []byte(input), 0600); err != nil {
				t.Fatal(err)
			}
			if _, _, _, _, err := importAnimatedGLTFAsset(context.Background(), candidate, "invalid"); err == nil {
				t.Fatal("malformed skeletal glTF was accepted")
			}
		})
	}
	if _, _, _, _, err := importAnimatedGLTFAsset(context.Background(), path, "valid"); err != nil {
		t.Fatal("valid source rejected:", err)
	}
}

func TestStoredSkeletalGLTFRejectsExternalAndNonImageDataURIs(t *testing.T) {
	path := writeSkeletalFixture(t, ".gltf")
	_, payload, center, clips, err := importAnimatedGLTFAsset(context.Background(), path, "animated")
	if err != nil {
		t.Fatal(err)
	}
	for name, replace := range map[string]string{
		"external buffer":        strings.Replace(payload, "data:application/octet-stream;base64,", "https://example.invalid/", 1),
		"unknown image data URI": strings.Replace(payload, `"animations"`, `"images":[{"uri":"data:text/html;base64,PGh0bWw+"}],"animations"`, 1),
	} {
		t.Run(name, func(t *testing.T) {
			asset := Asset{ID: "skeletal", Name: "animated", Model: triangleAsset(), SkeletalGLTF: replace, SkeletalCenter: []float64{center[0], center[1], center[2]}, AnimationClips: clips, AnimationClip: clips[0].Name}
			if err := asset.validate(); err == nil {
				t.Fatal("unsafe stored glTF reference was accepted")
			}
		})
	}
}
