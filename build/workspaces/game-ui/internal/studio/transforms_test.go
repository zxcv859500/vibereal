package studioapp

import (
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/dop251/goja"
)

func transformScene() Scene {
	s := sample()
	s.Objects = append(s.Objects,
		Object{ID: "parent", Name: "부모", Type: "rock", X: 3, Y: 1, Scale: 2, Rotation: &Vector3{0, 0, 90}, Scale3: &Vector3{2, 1, 1}},
		Object{ID: "child", Name: "자식", Type: "lamp", ParentID: "parent", X: 1, Y: 2, Scale: 1, Rotation: &Vector3{0, 0, 45}},
	)
	return s
}

func TestWorldTransformsPreserveAffineHierarchy(t *testing.T) {
	s := transformScene()
	if err := s.validate(); err != nil {
		t.Fatal(err)
	}
	m, err := s.worldTransforms()
	if err != nil {
		t.Fatal(err)
	}
	child := m["child"]
	for i, want := range []float64{-1, 5, 0} {
		if math.Abs(child[12+i]-want) > 1e-10 {
			t.Fatalf("child origin axis %d = %v; want %v", i, child[12+i], want)
		}
	}
	// A rotated child below a non-uniform parent is sheared. Decomposing to
	// world TRS would lose this dot product and visibly move its mesh vertices.
	dot := child[0]*child[4] + child[1]*child[5] + child[2]*child[6]
	if math.Abs(dot+6) > 1e-10 {
		t.Fatalf("affine shear lost: column dot = %v", dot)
	}
}

func TestWorldTransformsMatchJavaScriptRuntimeAndDisplay(t *testing.T) {
	s := Scene{Version: 4, Objects: []Object{
		{ID: "grandchild", Name: "grandchild", Type: "entity", ParentID: "child", X: -2.2, Y: .5, Z: 4, Scale: 1.1, Rotation: &Vector3{15, -25, 5}, Scale3: &Vector3{1.1, .8, 2}},
		{ID: "child", Name: "child", Type: "entity", ParentID: "parent", X: 2, Y: -1, Z: 3, Scale: .8, Rotation: &Vector3{-30, 15, 55}, Scale3: &Vector3{.7, 3, 1.2}},
		{ID: "parent", Name: "parent", Type: "entity", X: 3, Y: 2, Z: -4, Scale: 1.3, Rotation: &Vector3{20, 70, -15}, Scale3: &Vector3{2, .5, 1.7}},
	}}
	want, err := s.worldTransforms()
	if err != nil {
		t.Fatal("Go authored hierarchy:", err)
	}
	objects, err := json.Marshal(s.Objects)
	if err != nil {
		t.Fatal(err)
	}
	vm := goja.New()
	transformsJS, err := os.ReadFile("../../web/scene/transforms.js")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = vm.RunString(string(transformsJS)); err != nil {
		t.Fatal("load JavaScript transforms:", err)
	}
	value, err := vm.RunString("JSON.stringify(Array.from(VibeTransforms.world(" + string(objects) + ").entries(), ([id,m]) => ({id,m})))")
	if err != nil {
		t.Fatal("JavaScript authored hierarchy:", err)
	}
	var runtime []struct {
		ID     string  `json:"id"`
		Matrix matrix4 `json:"m"`
	}
	if err := json.Unmarshal([]byte(value.String()), &runtime); err != nil {
		t.Fatal("decode JavaScript hierarchy:", err)
	}
	for _, entry := range runtime {
		matrix, ok := want[entry.ID]
		if !ok {
			t.Fatalf("JavaScript returned unknown object %q", entry.ID)
		}
		for i := range matrix {
			if math.Abs(matrix[i]-entry.Matrix[i]) > 1e-9 {
				t.Fatalf("Go/JavaScript matrix mismatch for %s at %d: Go=%g JavaScript=%g", entry.ID, i, matrix[i], entry.Matrix[i])
			}
		}
	}
	if len(runtime) != len(want) {
		t.Fatalf("JavaScript returned %d matrices; Go returned %d", len(runtime), len(want))
	}

	rawScene, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	display, err := json.Marshal(displayTransforms(rawScene))
	if err != nil {
		t.Fatal("display matrix serialization:", err)
	}
	var displayed []struct {
		ID     string  `json:"id"`
		Matrix matrix4 `json:"matrix"`
	}
	if err := json.Unmarshal(display, &displayed); err != nil || len(displayed) != len(want) {
		t.Fatalf("decode display matrices: count=%d err=%v", len(displayed), err)
	}
	for _, entry := range displayed {
		matrix, ok := want[entry.ID]
		if !ok {
			t.Fatalf("display returned unknown object %q", entry.ID)
		}
		for i := range matrix {
			if math.Abs(matrix[i]-entry.Matrix[i]) > 1e-9 {
				t.Fatalf("Go/display matrix mismatch for %s at %d: world=%g display=%g", entry.ID, i, matrix[i], entry.Matrix[i])
			}
		}
	}
}

func TestTransformDocumentVersionAndDisplaySeparation(t *testing.T) {
	p := singleLevel(transformScene())
	p.promoteVersion()
	if p.Version != 4 || p.Levels[0].Scene.Version != 4 {
		t.Fatal("transform project must opt in to format 4")
	}
	raw, err := p.portable()
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := parseProject(raw)
	if err != nil || loaded.Levels[0].Scene.Objects[3].ParentID != "parent" {
		t.Fatalf("hierarchy round trip failed: %v", err)
	}
	scene, _ := json.Marshal(mustProjectView(t, loaded, loaded.ActiveLevelID))
	display, err := json.Marshal(displayTransforms(scene))
	if err != nil {
		t.Fatal(err)
	}
	var view []struct {
		ID     string  `json:"id"`
		Matrix matrix4 `json:"matrix"`
	}
	if json.Unmarshal(display, &view) != nil || len(view) != 4 {
		t.Fatalf("display matrices missing: %s", display)
	}
	if strings.Contains(string(raw), "transforms") || strings.Contains(string(raw), "matrix") {
		t.Fatal("derived matrices leaked into document")
	}
	if math.Abs(view[3].Matrix[13]-5) > 1e-10 {
		t.Fatal("display does not use authored hierarchy")
	}
	legacyProject := singleLevel(sample())
	legacy, _ := legacyProject.portable()
	if !strings.Contains(string(legacy), `"version":1`) || strings.Contains(string(legacy), `"levels"`) {
		t.Fatalf("unchanged legacy scene was upgraded: %s", legacy)
	}
}

func TestTransformInvalidReferencesAndRanges(t *testing.T) {
	tests := []struct {
		name string
		edit func(*Scene)
	}{
		{"missing parent", func(s *Scene) { s.Objects[3].ParentID = "missing" }},
		{"cycle", func(s *Scene) { s.Objects[2].ParentID = "child" }},
		{"self", func(s *Scene) { s.Objects[3].ParentID = "child" }},
		{"zero axis", func(s *Scene) { s.Objects[3].Scale3 = &Vector3{1, 0, 1} }},
		{"rotation range", func(s *Scene) { s.Objects[3].Rotation = &Vector3{361, 0, 0} }},
		{"nonfinite", func(s *Scene) { s.Objects[3].Rotation = &Vector3{math.NaN(), 0, 0} }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := transformScene()
			tt.edit(&s)
			if s.validate() == nil {
				t.Fatal("invalid transform accepted")
			}
		})
	}
	s := transformScene()
	s.Objects[3].Y = -3
	if err := s.validate(); err != nil {
		t.Fatalf("negative child local Y is valid: %v", err)
	}
	s.Objects[3].ParentID = ""
	if s.validate() == nil {
		t.Fatal("negative root Y accepted")
	}
}

func TestTransformUnknownFieldsCannotBeSilentlyLost(t *testing.T) {
	raw, _ := json.Marshal(sample())
	for _, insertion := range []string{`"futureBehavior":{"enabled":true},`, `"Rotation":[0,0,0],`, `"id":"duplicate",`, `"rotation":[1,2],`, `"rotation":[null,0,0],`, `"rotation":null,`, `"parentId":null,`, `"scale3":[1,2,3,4],`} {
		bad := strings.Replace(string(raw), `"id":"player"`, insertion+`"id":"player"`, 1)
		if _, err := parseProject(json.RawMessage(bad)); err == nil {
			t.Fatalf("would silently lose unsupported object data: %s", insertion)
		}
	}
	bad := strings.Replace(string(raw), `"theme":`, `"futureSystem":{},"theme":`, 1)
	if _, err := parseProject(json.RawMessage(bad)); err == nil {
		t.Fatal("unknown scene data would be dropped")
	}
}

func TestMeshInvalidDataIsNotNormalizedAway(t *testing.T) {
	base := `{"name":"mesh","vertices":[0,0,0,1,0,0,0,1,0],"indices":[0,1,2]}`
	for _, raw := range []string{
		strings.Replace(base, `"vertices":[0`, `"vertices":[null`, 1),
		strings.Replace(base, `"indices":[0`, `"indices":[null`, 1),
		strings.Replace(base, `"name":`, `"futureUV":[],"name":`, 1),
		strings.Replace(base, `"vertices":`, `"Vertices":`, 1),
	} {
		var mesh Mesh
		if json.Unmarshal([]byte(raw), &mesh) == nil {
			t.Fatalf("mesh data would be lost or changed: %s", raw)
		}
	}
}

func TestPlaybackMetadataIsSeparateFromSavedScene(t *testing.T) {
	raw, _ := json.Marshal(sample())
	var f map[string]json.RawMessage
	_ = json.Unmarshal(raw, &f)
	f["arrivalGateId"] = json.RawMessage(`"exit"`)
	f["visit"] = json.RawMessage(`{"hidden":[],"remaining":24}`)
	playback, _ := json.Marshal(f)
	if err := validatePlaybackScene(playback); err != nil {
		t.Fatal(err)
	}
	if _, err := parseProject(playback); err == nil {
		t.Fatal("transient visit state entered an authored document")
	}
	f["futureSystem"] = json.RawMessage(`{}`)
	invalid, _ := json.Marshal(f)
	if validatePlaybackScene(invalid) == nil {
		t.Fatal("unknown data bypassed playback scene validation")
	}
}

func TestAuthoredNullIsRejectedWhileAIOptionalBodyRemainsSupported(t *testing.T) {
	raw, _ := json.Marshal(sample())
	for _, field := range []string{"body", "portal", "model", "assetId", "color"} {
		bad := strings.Replace(string(raw), `"id":"player"`, `"`+field+`":null,"id":"player"`, 1)
		if _, err := parseProject(json.RawMessage(bad)); err == nil {
			t.Fatalf("authored null %s silently removed", field)
		}
	}
	var object Object
	if err := json.Unmarshal([]byte(`{"id":"rock","type":"rock","name":"바위","x":0,"y":0,"z":0,"scale":1,"body":null,"color":null,"assetId":null}`), &object); err != nil {
		t.Fatalf("provider optional null contract changed: %v", err)
	}
}

func TestAIPatchPreservesAuthoredTransforms(t *testing.T) {
	s := transformScene()
	o := s.Objects[3]
	o.Rotation, o.Scale3, o.ParentID = nil, nil, ""
	o.Name = "변경한 등불"
	p, err := applyPatch(s, Patch{Summary: "이름 변경", Upsert: []Object{o}})
	if err != nil {
		t.Fatal(err)
	}
	got := p.Scene.Objects[3]
	if got.ParentID != "parent" || got.Rotation == nil || got.Rotation[2] != 45 {
		t.Fatal("provider response discarded a transform outside its schema")
	}
}
