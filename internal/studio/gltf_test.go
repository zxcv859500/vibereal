package studioapp

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func gltfFixtureBinary() []byte {
	data := make([]byte, 102)
	positions := []float32{0, 0, 0, 1, 0, 0, 0, 1, 0}
	normals := []float32{0, 0, 1, 0, 0, 1, 0, 0, 1}
	uv := []float32{0, 0, 1, 0, 0, 1}
	offset := 0
	for _, values := range [][]float32{positions, normals, uv} {
		for _, value := range values {
			binary.LittleEndian.PutUint32(data[offset:offset+4], math.Float32bits(value))
			offset += 4
		}
	}
	for _, value := range []uint16{0, 1, 2} {
		binary.LittleEndian.PutUint16(data[offset:offset+2], value)
		offset += 2
	}
	return data
}

func gltfFixtureDocument(uri string, mode int, required []string) []byte {
	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0", "generator": "fixture"},
		"scene":  0,
		"scenes": []any{map[string]any{"nodes": []int{0}}},
		"nodes": []any{
			map[string]any{"children": []int{1}, "translation": []float64{10, 2, -4}},
			map[string]any{"mesh": 0, "scale": []float64{2, 1, 1}},
		},
		"meshes": []any{map[string]any{"name": "fixture", "primitives": []any{map[string]any{
			"attributes": map[string]int{"POSITION": 0, "NORMAL": 1, "TEXCOORD_0": 2},
			"indices":    3, "mode": mode, "material": 0,
		}}}},
		"materials": []any{map[string]any{"name": "ignored by static import"}},
		"buffers":   []any{map[string]any{"uri": uri, "byteLength": 102}},
		"bufferViews": []any{
			map[string]any{"buffer": 0, "byteOffset": 0, "byteLength": 36},
			map[string]any{"buffer": 0, "byteOffset": 36, "byteLength": 36},
			map[string]any{"buffer": 0, "byteOffset": 72, "byteLength": 24},
			map[string]any{"buffer": 0, "byteOffset": 96, "byteLength": 6},
		},
		"accessors": []any{
			map[string]any{"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3", "min": []float64{0, 0, 0}, "max": []float64{1, 1, 0}},
			map[string]any{"bufferView": 1, "componentType": 5126, "count": 3, "type": "VEC3"},
			map[string]any{"bufferView": 2, "componentType": 5126, "count": 3, "type": "VEC2"},
			map[string]any{"bufferView": 3, "componentType": 5123, "count": 3, "type": "SCALAR"},
		},
	}
	if len(required) != 0 {
		doc["extensionsRequired"] = required
	}
	if uri == "" {
		delete(doc["buffers"].([]any)[0].(map[string]any), "uri")
	}
	raw, _ := json.Marshal(doc)
	return raw
}

func writeGLTFFixture(t *testing.T, ext, uri string, mode int) string {
	t.Helper()
	dir := t.TempDir()
	binaryData := gltfFixtureBinary()
	if uri == "external" {
		uri = "mesh.bin"
		if err := os.WriteFile(filepath.Join(dir, uri), binaryData, 0600); err != nil {
			t.Fatal(err)
		}
	} else if uri == "data" {
		uri = "data:application/gltf-buffer;base64," + base64.StdEncoding.EncodeToString(binaryData)
	}
	doc := gltfFixtureDocument(uri, mode, nil)
	path := filepath.Join(dir, "model"+ext)
	if ext == ".glb" {
		for len(doc)%4 != 0 {
			doc = append(doc, ' ')
		}
		bin := append([]byte(nil), binaryData...)
		for len(bin)%4 != 0 {
			bin = append(bin, 0)
		}
		length := 12 + 8 + len(doc) + 8 + len(bin)
		glb := make([]byte, length)
		binary.LittleEndian.PutUint32(glb[0:4], 0x46546c67)
		binary.LittleEndian.PutUint32(glb[4:8], 2)
		binary.LittleEndian.PutUint32(glb[8:12], uint32(length))
		offset := 12
		binary.LittleEndian.PutUint32(glb[offset:offset+4], uint32(len(doc)))
		binary.LittleEndian.PutUint32(glb[offset+4:offset+8], 0x4e4f534a)
		copy(glb[offset+8:], doc)
		offset += 8 + len(doc)
		binary.LittleEndian.PutUint32(glb[offset:offset+4], uint32(len(bin)))
		binary.LittleEndian.PutUint32(glb[offset+4:offset+8], 0x004e4942)
		copy(glb[offset+8:], bin)
		if err := os.WriteFile(path, glb, 0600); err != nil {
			t.Fatal(err)
		}
	} else {
		if err := os.WriteFile(path, doc, 0600); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func TestGLTFAndGLBImportPreservesMetersAxesUVAndNormals(t *testing.T) {
	gltfPath := writeGLTFFixture(t, ".gltf", "external", 4)
	glbPath := writeGLTFFixture(t, ".glb", "", 4)
	dataURIPath := writeGLTFFixture(t, ".gltf", "data", 4)
	gltfMesh, err := importGLTFAsset(context.Background(), gltfPath, "fixture.gltf")
	if err != nil {
		t.Fatal("import glTF with sibling buffer:", err)
	}
	glbMesh, err := importGLTFAsset(context.Background(), glbPath, "fixture.glb")
	if err != nil {
		t.Fatal("import GLB:", err)
	}
	dataURIMesh, err := importGLTFAsset(context.Background(), dataURIPath, "fixture.gltf")
	if err != nil {
		t.Fatal("import glTF data URI:", err)
	}
	for _, mesh := range []Mesh{gltfMesh, glbMesh, dataURIMesh} {
		if !reflect.DeepEqual(mesh.Vertices, []float64{-1, -.5, 0, 1, -.5, 0, -1, .5, 0}) {
			t.Fatalf("meter dimensions, node transform or Y-up axes changed: %v", mesh.Vertices)
		}
		if !reflect.DeepEqual(mesh.Indices, []int{0, 1, 2}) {
			t.Fatalf("indices changed: %v", mesh.Indices)
		}
		if !reflect.DeepEqual(mesh.Normals, []float64{0, 0, 1, 0, 0, 1, 0, 0, 1}) {
			t.Fatalf("normals were not transformed and retained: %v", mesh.Normals)
		}
		if !reflect.DeepEqual(mesh.Texcoords, []float64{0, 0, 1, 0, 0, 1}) {
			t.Fatalf("TEXCOORD_0 was not retained: %v", mesh.Texcoords)
		}
	}
}

func TestGLTFRejectsAxisExtentOverEightMeters(t *testing.T) {
	path := writeGLTFFixture(t, ".gltf", "external", 4)
	bufferPath := filepath.Join(filepath.Dir(path), "mesh.bin")
	data, err := os.ReadFile(bufferPath)
	if err != nil {
		t.Fatal(err)
	}
	binary.LittleEndian.PutUint32(data[12:16], math.Float32bits(10))
	binary.LittleEndian.PutUint32(data[28:32], math.Float32bits(10))
	if err := os.WriteFile(bufferPath, data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := importGLTFAsset(context.Background(), path, "large.gltf"); err == nil || !strings.Contains(err.Error(), "8 m") {
		t.Fatalf("oversized meter-scale glTF should state its per-axis 8 m limit: %v", err)
	}
}

func TestGLTFRejectsEscapingBuffersUnsupportedFeaturesAndBadRanges(t *testing.T) {
	path := writeGLTFFixture(t, ".gltf", "external", 4)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for name, input := range map[string]string{
		"outside folder":              strings.Replace(string(raw), "mesh.bin", "../outside.bin", 1),
		"required extension":          string(gltfFixtureDocument("mesh.bin", 4, []string{"KHR_draco_mesh_compression"})),
		"bad accessor range":          strings.Replace(string(raw), `"byteLength":36`, `"byteLength":8`, 1),
		"wrong format":                strings.Replace(string(raw), `"version":"2.0"`, `"version":"1.0"`, 1),
		"unsupported minimum version": strings.Replace(string(raw), `"version":"2.0"`, `"version":"2.0","minVersion":"2.1"`, 1),
		"null minimum version":        strings.Replace(string(raw), `"version":"2.0"`, `"version":"2.0","minVersion":null`, 1),
		"empty minimum version":       strings.Replace(string(raw), `"version":"2.0"`, `"version":"2.0","minVersion":""`, 1),
	} {
		t.Run(name, func(t *testing.T) {
			candidate := filepath.Join(t.TempDir(), "invalid.gltf")
			if err := os.WriteFile(candidate, []byte(input), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := importGLTFAsset(context.Background(), candidate, "invalid.gltf"); err == nil {
				t.Fatal("unsupported or malformed glTF was accepted")
			}
		})
	}
	validMinimum := strings.Replace(string(raw), `"version":"2.0"`, `"version":"2.0","minVersion":"2.0"`, 1)
	validMinimumPath := filepath.Join(filepath.Dir(path), "minimum.gltf")
	if err := os.WriteFile(validMinimumPath, []byte(validMinimum), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := importGLTFAsset(context.Background(), validMinimumPath, "minimum.gltf"); err != nil {
		t.Fatal("supported minimum version was rejected:", err)
	}
	if _, err := gltfTriangles(1, []int{0, 1, 2}); err == nil {
		t.Fatal("line primitive was accepted")
	}
	if got, err := gltfTriangles(5, []int{0, 1, 2, 3}); err != nil || !reflect.DeepEqual(got, []int{0, 1, 2, 2, 1, 3}) {
		t.Fatalf("triangle strip conversion: %v %v", got, err)
	}
	if got, err := gltfTriangles(6, []int{0, 1, 2, 3}); err != nil || !reflect.DeepEqual(got, []int{0, 1, 2, 0, 2, 3}) {
		t.Fatalf("triangle fan conversion: %v %v", got, err)
	}

	outer, inner := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(outer, "outside.bin"), gltfFixtureBinary(), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outer, "outside.bin"), filepath.Join(inner, "linked.bin")); err != nil {
		t.Fatal(err)
	}
	linkPath := filepath.Join(inner, "linked.gltf")
	if err := os.WriteFile(linkPath, gltfFixtureDocument("linked.bin", 4, nil), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := importGLTFAsset(context.Background(), linkPath, "linked.gltf"); err == nil {
		t.Fatal("external buffer symlink escaped the selected model folder")
	}
}

func TestGLBRejectsInvalidLengthAndFormat19ProtectsMeshAttributes(t *testing.T) {
	path := writeGLTFFixture(t, ".glb", "", 4)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	binary.LittleEndian.PutUint32(data[8:12], uint32(len(data)-4))
	if _, _, err := decodeGLB(data); err == nil {
		t.Fatal("GLB with a mismatched declared length was accepted")
	}

	project := componentTypesProjectFixture()
	project.Version = gameProjectAssetSourceVersion
	mesh := triangleAsset()
	mesh.Normals = []float64{0, 0, 1, 0, 0, 1, 0, 0, 1}
	mesh.Texcoords = []float64{0, 0, 1, 0, 0, 1}
	project.Assets = []Asset{{ID: "mesh", Name: "mesh", Model: mesh}}
	if err := project.validate(); err == nil {
		t.Fatal("format-18 project accepted mesh attributes")
	}
	project.promoteVersion()
	if project.Version != gameProjectMeshAttributesVersion {
		t.Fatalf("mesh attributes did not promote format 19: %d", project.Version)
	}
	if err := project.validate(); err != nil {
		t.Fatal("format-19 project rejected mesh attributes:", err)
	}
	portable, err := project.portable()
	if err != nil {
		t.Fatal("portable serialization:", err)
	}
	loaded, err := parseProject(portable)
	if err != nil || !reflect.DeepEqual(loaded.Assets[0].Model.Texcoords, mesh.Texcoords) {
		t.Fatalf("mesh attributes did not survive project round-trip: err=%v", err)
	}
}

func TestMeshRejectsNullOrEmptyOptionalAttributes(t *testing.T) {
	for _, field := range []string{"normals", "texcoords"} {
		for _, value := range []string{"null", "[]"} {
			t.Run(field+"/"+value, func(t *testing.T) {
				raw := []byte(`{"name":"mesh","vertices":[0,0,0,1,0,0,0,1,0],"indices":[0,1,2],"` + field + `":` + value + `}`)
				var mesh Mesh
				if err := json.Unmarshal(raw, &mesh); err == nil {
					t.Fatalf("explicit %s %s was accepted as an omitted attribute array", value, field)
				}
			})
		}
	}
}

func TestPrefabMeshAttributeOverridesRequireFormat19(t *testing.T) {
	mesh := triangleAsset()
	mesh.Normals = []float64{0, 0, 1, 0, 0, 1, 0, 0, 1}
	mesh.Texcoords = []float64{0, 0, 1, 0, 0, 1}
	fullModel, err := json.Marshal(mesh)
	if err != nil {
		t.Fatal(err)
	}
	texcoords, err := json.Marshal(mesh.Texcoords)
	if err != nil {
		t.Fatal(err)
	}
	for name, override := range map[string]PrefabOverride{
		"whole model": {Kind: "object", SourceID: "door", Path: []string{"model"}, Value: fullModel},
		"nested UV":   {Kind: "object", SourceID: "door", Path: []string{"model", "texcoords"}, Value: texcoords},
	} {
		t.Run(name, func(t *testing.T) {
			project := prefabCoreProject(t)
			project.Version = gameProjectAssetSourceVersion
			project.ComponentTypes = []ComponentTypeDefinition{}
			if name == "nested UV" {
				baseModel := triangleAsset()
				project.Prefabs[0].Objects[0].Model = &baseModel
			}
			project.PrefabInstances[0].Overrides = []PrefabOverride{override}
			if !projectHasMeshAttributes(project) {
				t.Fatal("prefab model override attributes were not detected")
			}
			if err := project.validate(); err == nil {
				t.Fatal("format-18 project accepted mesh attributes in a prefab override")
			}
			portable, err := project.portable()
			if err != nil {
				t.Fatal("portable serialization did not promote the project:", err)
			}
			loaded, err := parseProject(portable)
			if err != nil || loaded.Version != gameProjectMeshAttributesVersion {
				t.Fatalf("portable project did not retain format 19: version=%d err=%v", loaded.Version, err)
			}
		})
	}
}

func TestBrowserProjectPreservesFormat19MeshAttributes(t *testing.T) {
	project := releaseProjectFixture(t, gameUIProjectVersion)
	project.Version = gameProjectMeshAttributesVersion
	project.ComponentTypes = []ComponentTypeDefinition{}
	mesh := triangleAsset()
	mesh.Normals = []float64{0, 0, 1, 0, 0, 1, 0, 0, 1}
	mesh.Texcoords = []float64{0, 0, 1, 0, 0, 1}
	project.Assets = []Asset{{ID: "browser-mesh", Name: "브라우저 메시", Model: mesh}}
	if err := project.validate(); err != nil {
		t.Fatal("format-19 fixture is invalid:", err)
	}
	if err := browserProjectCompatibilityError(project); err != nil {
		t.Fatal("browser compatibility gate rejected a supported format-19 project:", err)
	}

	raw, err := json.Marshal(project)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := parseBrowserProjectDocument(raw)
	if err != nil {
		t.Fatal("browser project parser rejected format 19:", err)
	}
	scene, err := browserProjectScene(&loaded, loaded.ActiveLevelID)
	if err != nil || !reflect.DeepEqual(scene.Assets[0].Model.Normals, mesh.Normals) || !reflect.DeepEqual(scene.Assets[0].Model.Texcoords, mesh.Texcoords) {
		t.Fatalf("browser editor project path did not preserve mesh attributes: err=%v scene=%#v", err, scene.Assets)
	}
}

func TestDesktopImportWithoutUVDoesNotPersistUVOrigin(t *testing.T) {
	path := writeGLTFFixture(t, ".gltf", "external", 4)
	document := gltfFixtureDocument("mesh.bin", 4, nil)
	var parsed map[string]any
	if err := json.Unmarshal(document, &parsed); err != nil {
		t.Fatal(err)
	}
	primitive := parsed["meshes"].([]any)[0].(map[string]any)["primitives"].([]any)[0].(map[string]any)
	delete(primitive["attributes"].(map[string]any), "TEXCOORD_0")
	document, err := json.Marshal(parsed)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, document, 0600); err != nil {
		t.Fatal(err)
	}
	d := projectFunctionDesktop(t, sharedFunctionProject(t))
	scene, err := d.project.view(d.project.ActiveLevelID)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(scene)
	if err != nil {
		t.Fatal(err)
	}
	updated, _, _, err := d.importModelWithSource(context.Background(), raw, desktopInput{Type: "assetImport", Path: path})
	if err != nil {
		t.Fatal("import UV-less glTF:", err)
	}
	var imported Scene
	if err := json.Unmarshal(updated, &imported); err != nil {
		t.Fatal(err)
	}
	asset := imported.Assets[len(imported.Assets)-1]
	if len(asset.Model.Texcoords) != 0 || asset.UVOrigin != "" {
		t.Fatalf("UV-less model stored a texture origin: %+v", asset)
	}
	if err := asset.validateStructure(); err != nil {
		t.Fatal("UV-less model could not be validated:", err)
	}
}

func TestDesktopGLTFReimportKeepsAssetIdentityAndRemovesStaleOBJSource(t *testing.T) {
	path := writeGLTFFixture(t, ".gltf", "external", 4)
	project := sharedFunctionProject(t)
	project.Version = gameProjectAssetSourceVersion
	project.Assets = []Asset{{ID: "shared-mesh", Name: "기존 OBJ", Model: triangleAsset()}}
	project.AssetSources = map[string]string{"shared-mesh": "v 0 0 0\nv 1 0 0\nv 0 1 0\nf 1 2 3\n"}
	project.promoteVersion()
	d := projectFunctionDesktop(t, project)
	scene := mustProjectView(t, d.project, d.project.ActiveLevelID)
	raw, err := json.Marshal(scene)
	if err != nil {
		t.Fatal(err)
	}
	updated, message, source, err := d.importModelWithSource(context.Background(), raw, desktopInput{Type: "assetReimport", AssetID: "shared-mesh", Path: path})
	if err != nil || source == nil || !source.Remove {
		t.Fatalf("glTF reimport did not mark its previous OBJ source for removal: update=%#v err=%v", source, err)
	}
	if err := d.changeWithAssetSource(updated, message, "assetReimport", nil, source); err != nil {
		t.Fatal("commit glTF reimport:", err)
	}
	if d.project.Version != gameProjectBaseColorAssetsVersion || d.project.Assets[0].ID != "shared-mesh" || d.project.Assets[0].UVOrigin != "top-left" || len(d.project.AssetSources) != 0 || len(d.project.Assets[0].Model.Texcoords) != 6 {
		t.Fatalf("glTF reimport lost project identity, attributes or stale source removal: %#v", d.project)
	}
	if err := d.change(d.undo[len(d.undo)-1], "undo", "undo"); err != nil || d.project.AssetSources["shared-mesh"] == "" {
		t.Fatal("undo did not restore the previous OBJ asset/source:", err)
	}
}
