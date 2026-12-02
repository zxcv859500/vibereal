package studioapp

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"testing"
)

func TestNativeFrameWireFormat(t *testing.T) {
	for _, pivot := range []int{0, 12} {
		frame := make([]byte, 64+pivot+72)
		if !validFrame(frame) {
			t.Fatalf("valid frame refused, pivot bytes %d", pivot)
		}
		binary.LittleEndian.PutUint32(frame[32:36], math.Float32bits(float32(math.NaN())))
		if validFrame(frame) {
			t.Fatal("accepted NaN in view matrix")
		}
	}
	for _, n := range []int{0, 64, 80, 135, 140, 149, 64 + 600003*24} {
		if validFrame(make([]byte, n)) {
			t.Fatalf("accepted invalid frame length %d", n)
		}
	}
}
func TestGraphicsPreferenceDefaultsAndPlatforms(t *testing.T) {
	if readGPU(t.TempDir()) != "auto" {
		t.Fatal("new install must use automatic backend")
	}
	if supportsGPU("darwin", "d3d11") || supportsGPU("windows", "metal") || !supportsGPU("windows", "d3d11") || !supportsGPU("darwin", "opengl") {
		t.Fatal("unsupported platform API exposed")
	}
}
func TestRigidBodyJSONAndPatch(t *testing.T) {
	var b RigidBody
	for _, bad := range []string{`{"kind":"dynamic","shape":"box","mass":2,"friction":null,"bounce":0}`, `{"kind":"static","shape":"sphere","mass":2,"friction":0}`} {
		if err := json.Unmarshal([]byte(bad), &b); err == nil {
			t.Fatal("partial rigid body accepted")
		}
	}
	s := sample()
	s.Objects = append(s.Objects, Object{ID: "box", Type: "platform", Name: "상자", Scale: 1, Y: 3, Body: &RigidBody{"dynamic", "box", 2, .3, .5}})
	updated := s.Objects[2]
	updated.Name = "물리 상자"
	updated.Body = nil
	g := 3.5
	p, err := applyPatch(s, Patch{Summary: "이름과 중력 변경", Gravity: &g, Upsert: []Object{updated}})
	if err != nil || p.Scene.Physics.Gravity != g || p.Scene.Objects[2].Body.Mass != 2 {
		t.Fatal("physics lost across patch", err)
	}
	result, err := applyPatch(p.Scene, Patch{Summary: "강체 해제", ClearBodies: []string{"box"}})
	if err != nil || result.Scene.Objects[2].Body != nil || p.Scene.Objects[2].Body == nil {
		t.Fatal("rigid-body removal mutated input", err)
	}
}
