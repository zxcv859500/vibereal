package studioapp

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"testing"
)

func TestNativeFrameWireFormat(t *testing.T) {
	frame := makeNativeFrameFixture()
	if !validFrame(frame, 2) {
		t.Fatal("valid version-2 PBR frame refused")
	}
	for _, mutate := range []struct {
		name   string
		offset int
		value  float32
	}{
		{name: "NaN header", offset: 32 * 4, value: float32(math.NaN())},
		{name: "wrong version", offset: 32 * 4, value: 1},
		{name: "roughness range", offset: nativeFrameHeaderBytes + 9*4, value: 1.1},
		{name: "metalness range", offset: nativeFrameHeaderBytes + 10*4, value: -0.1},
		{name: "PBR flag", offset: nativeFrameHeaderBytes + 11*4, value: 2},
		{name: "fog range", offset: nativeFrameHeaderBytes + 12*4, value: 1.1},
		{name: "normal length", offset: nativeFrameHeaderBytes + 8*4, value: 2},
	} {
		invalid := append([]byte(nil), frame...)
		binary.LittleEndian.PutUint32(invalid[mutate.offset:mutate.offset+4], math.Float32bits(mutate.value))
		if validFrame(invalid, 2) {
			t.Errorf("accepted invalid frame field %s", mutate.name)
		}
	}
	zeroNormal := append([]byte(nil), frame...)
	for i := 6; i <= 8; i++ {
		binary.LittleEndian.PutUint32(zeroNormal[nativeFrameHeaderBytes+i*4:nativeFrameHeaderBytes+(i+1)*4], 0)
	}
	if validFrame(zeroNormal, 2) {
		t.Fatal("accepted PBR vertex without a normal")
	}
	for _, bodyVertices := range []int{0, 1, 2, 4, nativeFrameMaxVertices + 3} {
		invalid := make([]byte, nativeFrameHeaderBytes+bodyVertices*nativeFrameVertexBytes)
		binary.LittleEndian.PutUint32(invalid[32*4:33*4], math.Float32bits(nativeFrameVersion))
		if validFrame(invalid, 2) {
			t.Fatalf("accepted invalid frame vertex count %d", bodyVertices)
		}
	}
	misaligned := append(makeNativeFrameFixture(), 0)
	if validFrame(misaligned, 2) {
		t.Fatal("accepted a frame with a partial vertex")
	}
	legacy := make([]byte, 64+12+72)
	if !validFrame(legacy, 1) {
		t.Fatal("refused the legacy embedded-viewer frame format")
	}
	if validFrame(legacy, 2) || validFrame(frame, 1) {
		t.Fatal("accepted a frame that does not match the embedded viewer protocol")
	}
	if validFrame(legacy, 3) {
		t.Fatal("accepted an unknown embedded viewer protocol")
	}
}

func makeNativeFrameFixture() []byte {
	frame := make([]byte, nativeFrameHeaderBytes+3*nativeFrameVertexBytes)
	binary.LittleEndian.PutUint32(frame[32*4:33*4], math.Float32bits(nativeFrameVersion))
	for vertex := 0; vertex < 3; vertex++ {
		base := nativeFrameHeaderBytes + vertex*nativeFrameVertexBytes
		binary.LittleEndian.PutUint32(frame[base+8*4:base+9*4], math.Float32bits(1))
		binary.LittleEndian.PutUint32(frame[base+9*4:base+10*4], math.Float32bits(.4))
		binary.LittleEndian.PutUint32(frame[base+10*4:base+11*4], math.Float32bits(.7))
		binary.LittleEndian.PutUint32(frame[base+11*4:base+12*4], math.Float32bits(1))
		binary.LittleEndian.PutUint32(frame[base+12*4:base+13*4], math.Float32bits(.2))
	}
	return frame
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
