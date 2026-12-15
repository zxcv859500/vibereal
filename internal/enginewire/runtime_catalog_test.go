package enginewire

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/png"
	"math"
	"strings"
	"testing"
)

func runtimePrepareFixture(vertices int) RuntimePrepare {
	key := "shared"
	return RuntimePrepare{Type: "runtimePrepare", VisitEpoch: "visit_1", ResourceRevision: 1, Theme: "grove", EnvironmentMeshKey: "env",
		RegistryConfig:  json.RawMessage(`{"session":"game","levelId":"arena","catalog":[{"id":"hero","controller":true},{"id":"copy","controller":false}],"actors":[{"id":"hero","prototypeId":"hero","active":true}]}`),
		Parts:           []RuntimePart{{ID: "env", Vertices: base64.StdEncoding.EncodeToString(make([]byte, 72))}, {ID: key, Vertices: base64.StdEncoding.EncodeToString(make([]byte, vertices*24))}},
		PrototypeMeshes: []RuntimePrototypeMesh{{"hero", &key}, {"copy", &key}}}
}

func TestRuntimePrepareTexturedPBRKeepsUVRangeAndStrictTextureReferences(t *testing.T) {
	var imageBytes bytes.Buffer
	if err := png.Encode(&imageBytes, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	vertices := make([]byte, 3*44)
	for i := 0; i < 3; i++ {
		at := i * 44
		binary.LittleEndian.PutUint32(vertices[at+12:], math.Float32bits(.7))
		binary.LittleEndian.PutUint32(vertices[at+16:], math.Float32bits(.4))
		binary.LittleEndian.PutUint32(vertices[at+20:], math.Float32bits(.2))
		binary.LittleEndian.PutUint32(vertices[at+32:], math.Float32bits(1))
		binary.LittleEndian.PutUint32(vertices[at+36:], math.Float32bits(float32(2.5)+float32(i)))
		binary.LittleEndian.PutUint32(vertices[at+40:], math.Float32bits(-4.25))
	}
	value := runtimePrepareFixture(3)
	value.Parts[1].Vertices = base64.StdEncoding.EncodeToString(vertices)
	cutoff := .37
	value.Parts[1].PBR = &RuntimePBRMaterial{Roughness: .18, Metalness: .72, AlphaMode: "MASK", AlphaCutoff: &cutoff, BaseColorTextureID: "base", NormalTextureID: "normal", MetalRoughnessTextureID: "metalrough"}
	encodedPNG := base64.StdEncoding.EncodeToString(imageBytes.Bytes())
	value.Textures = []RuntimeTexture{{ID: "base", Width: 1, Height: 1, PNG: encodedPNG, UVOrigin: "top-left"}, {ID: "normal", Width: 1, Height: 1, PNG: encodedPNG, UVOrigin: "top-left"}, {ID: "metalrough", Width: 1, Height: 1, PNG: encodedPNG, UVOrigin: "top-left"}}
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	checked, counts, err := ValidateRuntimePrepare(raw)
	if err != nil || counts["shared"] != 3 || len(checked.Textures) != 3 || checked.Parts[1].PBR.BaseColorTextureID != "base" || checked.Parts[1].PBR.NormalTextureID != "normal" || checked.Parts[1].PBR.MetalRoughnessTextureID != "metalrough" || checked.Parts[1].PBR.AlphaMode != "MASK" || checked.Parts[1].PBR.AlphaCutoff == nil || *checked.Parts[1].PBR.AlphaCutoff != cutoff {
		var gotTextureID string
		if len(checked.Parts) > 1 && checked.Parts[1].PBR != nil {
			gotTextureID = checked.Parts[1].PBR.BaseColorTextureID
		}
		t.Fatalf("textured PBR catalog rejected: counts=%v textures=%d textureID=%q err=%v", counts, len(checked.Textures), gotTextureID, err)
	}
	for name, mutate := range map[string]func(*RuntimePrepare){
		"unknown texture":      func(v *RuntimePrepare) { v.Parts[1].PBR.NormalTextureID = "missing" },
		"unreferenced texture": func(v *RuntimePrepare) { v.Parts[1].PBR.MetalRoughnessTextureID = "" },
		"dimension mismatch":   func(v *RuntimePrepare) { v.Textures[0].Width = 2 },
		"unknown UV origin":    func(v *RuntimePrepare) { v.Textures[0].UVOrigin = "sideways" },
		"UV outside finite bound": func(v *RuntimePrepare) {
			data := append([]byte(nil), vertices...)
			binary.LittleEndian.PutUint32(data[36:], math.Float32bits(1e6+1))
			v.Parts[1].Vertices = base64.StdEncoding.EncodeToString(data)
		},
	} {
		t.Run(name, func(t *testing.T) {
			bad := value
			bad.Parts = append([]RuntimePart(nil), value.Parts...)
			material := *value.Parts[1].PBR
			bad.Parts[1].PBR = &material
			bad.Textures = append([]RuntimeTexture(nil), value.Textures...)
			mutate(&bad)
			encoded, _ := json.Marshal(bad)
			if _, counts, err := ValidateRuntimePrepare(encoded); err == nil || counts != nil {
				t.Fatal("invalid texture mapping returned a usable runtime catalog")
			} else if name == "unknown texture" && (!strings.Contains(err.Error(), "파트 ID ‘shared’") || !strings.Contains(err.Error(), "법선") || !strings.Contains(err.Error(), "missing")) {
				t.Fatalf("missing runtime map diagnostic lacks the part, role, or texture ID: %s", err)
			}
		})
	}
	blend := value
	blend.Parts = append([]RuntimePart(nil), value.Parts...)
	blendMaterial := *value.Parts[1].PBR
	blendMaterial.AlphaMode, blendMaterial.AlphaCutoff = "BLEND", nil
	blend.Parts[1].PBR = &blendMaterial
	blendRaw, _ := json.Marshal(blend)
	if _, _, err := ValidateRuntimePrepare(blendRaw); err != nil {
		t.Fatalf("valid BLEND runtime material rejected: %v", err)
	}
}

func TestRuntimePrepareRejectsAlphaWithoutBaseColorAndInvalidCutoffs(t *testing.T) {
	value := runtimePrepareFixture(3)
	vertices := make([]byte, 3*36)
	for i := 0; i < 3; i++ {
		binary.LittleEndian.PutUint32(vertices[i*36+28:], math.Float32bits(1))
	}
	value.Parts[1].Vertices = base64.StdEncoding.EncodeToString(vertices)
	cutoff := .5
	value.Parts[1].PBR = &RuntimePBRMaterial{Roughness: .5, Metalness: 0, AlphaMode: "MASK", AlphaCutoff: &cutoff}
	for name, mutate := range map[string]func(*RuntimePrepare){
		"missing base color map": func(v *RuntimePrepare) {},
		"unknown alpha mode":     func(v *RuntimePrepare) { v.Parts[1].PBR.AlphaMode = "FADE" },
		"cutoff below range":     func(v *RuntimePrepare) { value := -.01; v.Parts[1].PBR.AlphaCutoff = &value },
		"cutoff above range":     func(v *RuntimePrepare) { value := 1.01; v.Parts[1].PBR.AlphaCutoff = &value },
		"cutoff outside mask":    func(v *RuntimePrepare) { v.Parts[1].PBR.AlphaMode = "BLEND" },
	} {
		t.Run(name, func(t *testing.T) {
			bad := value
			bad.Parts = append([]RuntimePart(nil), value.Parts...)
			material := *value.Parts[1].PBR
			bad.Parts[1].PBR = &material
			mutate(&bad)
			encoded, _ := json.Marshal(bad)
			if _, counts, err := ValidateRuntimePrepare(encoded); err == nil || counts != nil {
				t.Fatal("invalid runtime alpha material returned a usable catalog")
			} else if name == "missing base color map" && (!strings.Contains(err.Error(), "파트 ID ‘shared’") || !strings.Contains(err.Error(), "MASK") || !strings.Contains(err.Error(), "기본색 PNG")) {
				t.Fatalf("missing base-color diagnostic lacks the part or alpha mode: %s", err)
			}
		})
	}
}

func TestRuntimePrepareAuthoredLightsAreStrictAndDirectionalShadows(t *testing.T) {
	value := runtimePrepareFixture(3)
	value.Lights = []RuntimeLight{{ObjectID: "hero", Kind: "spot", Color: "#f0a430", Intensity: 3, Distance: 20, Angle: .65, Penumbra: .2, Decay: 2, ShadowResolution: 512}}
	raw, _ := json.Marshal(value)
	checked, _, err := ValidateRuntimePrepare(raw)
	if err != nil || len(checked.Lights) != 1 || checked.Lights[0].ObjectID != "hero" {
		t.Fatalf("valid authored light rejected: %#v %v", checked.Lights, err)
	}
	for name, mutate := range map[string]func(*RuntimePrepare){
		"unknown owner":             func(v *RuntimePrepare) { v.Lights[0].ObjectID = "absent" },
		"spot shadow request":       func(v *RuntimePrepare) { v.Lights[0].CastShadow = true },
		"invalid shadow resolution": func(v *RuntimePrepare) { v.Lights[0].ShadowResolution = 300 },
		"invalid kind":              func(v *RuntimePrepare) { v.Lights[0].Kind = "area" },
		"invalid color":             func(v *RuntimePrepare) { v.Lights[0].Color = "#gggggg" },
		"intensity bound":           func(v *RuntimePrepare) { v.Lights[0].Intensity = 50.1 },
		"duplicate owner":           func(v *RuntimePrepare) { v.Lights = append(v.Lights, v.Lights[0]) },
		"light cap":                 func(v *RuntimePrepare) { v.Lights = make([]RuntimeLight, MaxRuntimeLights+1) },
	} {
		t.Run(name, func(t *testing.T) {
			bad := value
			bad.Lights = append([]RuntimeLight(nil), value.Lights...)
			mutate(&bad)
			encoded, _ := json.Marshal(bad)
			if _, counts, err := ValidateRuntimePrepare(encoded); err == nil || counts != nil {
				t.Fatalf("invalid light catalog accepted: counts=%v", counts)
			}
		})
	}
	directional := value
	directional.Lights = append([]RuntimeLight(nil), value.Lights...)
	directional.Lights[0].Kind = "directional"
	directional.Lights[0].CastShadow = true
	directional.Lights[0].ShadowResolution = 1024
	raw, _ = json.Marshal(directional)
	checked, _, err = ValidateRuntimePrepare(raw)
	if err != nil || len(checked.Lights) != 1 || !checked.Lights[0].CastShadow || checked.Lights[0].ShadowResolution != 1024 {
		t.Fatalf("bounded directional shadow catalog rejected: %#v %v", checked.Lights, err)
	}
}

func TestRuntimePrepareSharedResourcesAndResidentBoundary(t *testing.T) {
	for _, vertices := range []int{3, 599997, 600000} {
		value := runtimePrepareFixture(vertices)
		raw, _ := json.Marshal(value)
		result, counts, err := ValidateRuntimePrepare(raw)
		if vertices == 600000 {
			if err == nil {
				t.Fatal("environment was not included in resident budget")
			}
			continue
		}
		if err != nil || counts["shared"] != vertices || len(result.PrototypeMeshes) != 2 || len(counts) != 2 {
			t.Fatalf("shared catalog %d: %v", vertices, err)
		}
	}
}

func TestRuntimePrepareIndexedMeshUsesDrawBudgetAndValidatesIndices(t *testing.T) {
	value := runtimePrepareFixture(4)
	indices := make([]byte, 6*4)
	for i, index := range []uint32{0, 1, 2, 0, 2, 3} {
		binary.LittleEndian.PutUint32(indices[i*4:], index)
	}
	value.Parts[1].Indices = base64.StdEncoding.EncodeToString(indices)
	raw, _ := json.Marshal(value)
	_, counts, err := ValidateRuntimePrepare(raw)
	if err != nil || counts["shared"] != 6 {
		t.Fatalf("indexed mesh draw count: %v %v", counts, err)
	}

	for name, badIndices := range map[string][]byte{
		"out of range": func() []byte {
			bad := append([]byte(nil), indices...)
			binary.LittleEndian.PutUint32(bad[4:], 4)
			return bad
		}(),
		"partial triangle": indices[:8],
	} {
		t.Run(name, func(t *testing.T) {
			bad := runtimePrepareFixture(4)
			bad.Parts[1].Vertices = value.Parts[1].Vertices
			bad.Parts[1].Indices = base64.StdEncoding.EncodeToString(badIndices)
			raw, _ := json.Marshal(bad)
			if _, _, err := ValidateRuntimePrepare(raw); err == nil {
				t.Fatal("invalid index stream accepted")
			}
		})
	}
	var declared map[string]any
	_ = json.Unmarshal(raw, &declared)
	parts := declared["parts"].([]any)
	parts[1].(map[string]any)["indices"] = ""
	declaredRaw, _ := json.Marshal(declared)
	if _, _, err := ValidateRuntimePrepare(declaredRaw); err == nil {
		t.Fatal("empty declared index stream accepted")
	}
}

func TestRuntimePrepareScalarPBRStrideNormalsAndMaterialRange(t *testing.T) {
	value := runtimePrepareFixture(3)
	vertices := make([]byte, 3*36)
	for i := 0; i < 3; i++ {
		binary.LittleEndian.PutUint32(vertices[i*36+12:], math.Float32bits(0.7))
		binary.LittleEndian.PutUint32(vertices[i*36+16:], math.Float32bits(0.4))
		binary.LittleEndian.PutUint32(vertices[i*36+20:], math.Float32bits(0.2))
		binary.LittleEndian.PutUint32(vertices[i*36+28:], math.Float32bits(1))
	}
	value.Parts[1].Vertices = base64.StdEncoding.EncodeToString(vertices)
	value.Parts[1].PBR = &RuntimePBRMaterial{Roughness: 0.18, Metalness: 0.72}
	raw, _ := json.Marshal(value)
	if _, counts, err := ValidateRuntimePrepare(raw); err != nil || counts["shared"] != 3 {
		t.Fatalf("valid PBR resource rejected: counts=%v err=%v", counts, err)
	}
	for _, invalid := range []string{
		strings.Replace(string(raw), `"pbr":{"roughness":0.18,"metalness":0.72}`, `"pbr":{"roughness":0.18,"metalness":0.72,"extra":true}`, 1),
		strings.Replace(string(raw), `"pbr":{"roughness":0.18,"metalness":0.72}`, `"pbr":{"roughness":0.18}`, 1),
		strings.Replace(string(raw), `"pbr":{"roughness":0.18,"metalness":0.72}`, `"pbr":null`, 1),
	} {
		if _, _, err := ValidateRuntimePrepare([]byte(invalid)); err == nil {
			t.Fatal("invalid PBR object shape was accepted")
		}
	}

	for name, mutate := range map[string]func(*RuntimePrepare){
		"roughness outside range": func(v *RuntimePrepare) { v.Parts[1].PBR.Roughness = 1.01 },
		"metalness below range":   func(v *RuntimePrepare) { v.Parts[1].PBR.Metalness = -0.01 },
		"legacy stride marked PBR": func(v *RuntimePrepare) {
			v.Parts[1].Vertices = base64.StdEncoding.EncodeToString(make([]byte, 3*24))
		},
		"non unit normal": func(v *RuntimePrepare) {
			bad := append([]byte(nil), vertices...)
			binary.LittleEndian.PutUint32(bad[32:], math.Float32bits(2))
			v.Parts[1].Vertices = base64.StdEncoding.EncodeToString(bad)
		},
	} {
		t.Run(name, func(t *testing.T) {
			bad := value
			bad.Parts = append([]RuntimePart(nil), value.Parts...)
			bad.Parts[1].PBR = &RuntimePBRMaterial{Roughness: value.Parts[1].PBR.Roughness, Metalness: value.Parts[1].PBR.Metalness}
			mutate(&bad)
			encoded, _ := json.Marshal(bad)
			if _, _, err := ValidateRuntimePrepare(encoded); err == nil {
				t.Fatal("invalid PBR resource was accepted")
			}
		})
	}
}

func TestRuntimePrepareRejectsMalformedCatalogWithoutPartialResult(t *testing.T) {
	cases := map[string]func(*RuntimePrepare){
		"duplicate resource":        func(v *RuntimePrepare) { v.Parts = append(v.Parts, v.Parts[0]) },
		"unknown resource":          func(v *RuntimePrepare) { key := "absent"; v.PrototypeMeshes[0].MeshKey = &key },
		"environment as actor mesh": func(v *RuntimePrepare) { v.PrototypeMeshes[0].MeshKey = &v.EnvironmentMeshKey },
		"unused resource": func(v *RuntimePrepare) {
			v.Parts = append(v.Parts, RuntimePart{ID: "unused", Vertices: v.Parts[0].Vertices})
		},
		"duplicate mapping":   func(v *RuntimePrepare) { v.PrototypeMeshes[1] = v.PrototypeMeshes[0] },
		"missing mapping":     func(v *RuntimePrepare) { v.PrototypeMeshes = v.PrototypeMeshes[:1] },
		"unknown prototype":   func(v *RuntimePrepare) { v.PrototypeMeshes[1].PrototypeID = "absent" },
		"noncanonical base64": func(v *RuntimePrepare) { v.Parts[0].Vertices += "\n" },
		"partial triangle":    func(v *RuntimePrepare) { v.Parts[0].Vertices = base64.StdEncoding.EncodeToString(make([]byte, 24)) },
		"NaN coordinate": func(v *RuntimePrepare) {
			data := make([]byte, 72)
			binary.LittleEndian.PutUint32(data, math.Float32bits(float32(math.NaN())))
			v.Parts[0].Vertices = base64.StdEncoding.EncodeToString(data)
		},
		"color outside range": func(v *RuntimePrepare) {
			data := make([]byte, 72)
			binary.LittleEndian.PutUint32(data[12:], math.Float32bits(2))
			v.Parts[0].Vertices = base64.StdEncoding.EncodeToString(data)
		},
		"bad epoch":       func(v *RuntimePrepare) { v.VisitEpoch = "../visit" },
		"unsafe revision": func(v *RuntimePrepare) { v.ResourceRevision = 1 << 53 },
		"unknown theme":   func(v *RuntimePrepare) { v.Theme = "other" },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			v := runtimePrepareFixture(3)
			change(&v)
			raw, _ := json.Marshal(v)
			_, counts, err := ValidateRuntimePrepare(raw)
			if err == nil || counts != nil {
				t.Fatal("invalid catalog returned usable counts")
			}
		})
	}
	valid, _ := json.Marshal(runtimePrepareFixture(3))
	for _, raw := range []string{
		strings.Replace(string(valid), `"meshKey":"shared"`, `"meshKey":"shared","surprise":true`, 1),
		strings.Replace(string(valid), `"meshKey":"shared"`, `"meshKey":"shared","meshKey":null`, 1),
		strings.Replace(string(valid), `"meshKey":"shared"`, `"ignored":"shared"`, 1),
		strings.Replace(string(valid), `"resourceRevision":1`, `"resourceRevision":1.0`, 1),
	} {
		if _, _, err := ValidateRuntimePrepare([]byte(raw)); err == nil {
			t.Fatal("bad shape accepted")
		}
	}
}
