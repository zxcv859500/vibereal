package enginewire

import (
	"encoding/json"
	"testing"
)

func TestAuthoringJobContextStrictBoundary(t *testing.T) {
	for _, v := range []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13} {
		request, _ := json.Marshal(map[string]any{"kind": "mesh", "scene": map[string]any{"version": 1}, "authoring": map[string]any{"projectVersion": v, "prefabs": []any{}}})
		raw, _ := json.Marshal(JobRequest{Version: Version, Type: "job", ID: "authoring", Request: request})
		if _, err := ParseJob(raw); err != nil {
			t.Fatal(v, err)
		}
	}
	for _, ctx := range []string{`null`, `{"projectVersion":14,"prefabs":[]}`, `{"projectVersion":0,"prefabs":[]}`, `{"projectVersion":12,"prefabs":null}`, `{"projectVersion":12,"prefabs":[],"programs":[]}`, `{"projectVersion":12,"projectVersion":11,"prefabs":[]}`, `{"prefabs":[]}`} {
		request := json.RawMessage(`{"kind":"mesh","scene":{"version":1},"authoring":` + ctx + `}`)
		raw, _ := json.Marshal(JobRequest{Version: Version, Type: "job", ID: "authoring", Request: request})
		if _, err := ParseJob(raw); err == nil {
			t.Fatal("invalid context", ctx)
		}
	}
	raw, _ := json.Marshal(JobRequest{Version: Version, Type: "job", ID: "authoring", Request: json.RawMessage(`{"kind":"runtimeMesh","scene":{"version":1},"prototypes":[],"authoring":{"projectVersion":12,"prefabs":[]}}`)})
	if _, err := ParseJob(raw); err == nil {
		t.Fatal("authoring crossed private runtime mesh boundary")
	}
}

func TestRuntimeMeshAlphaCapabilityIsOptionalBoolean(t *testing.T) {
	for _, supported := range []bool{false, true} {
		request, _ := json.Marshal(map[string]any{"kind": "runtimeMesh", "scene": map[string]any{"version": 1}, "prototypes": []any{}, "alphaSupported": supported})
		raw, _ := json.Marshal(JobRequest{Version: Version, Type: "job", ID: "runtime_alpha", Request: request})
		if _, err := ParseJob(raw); err != nil {
			t.Fatalf("alphaSupported=%v: %v", supported, err)
		}
	}
	request := json.RawMessage(`{"kind":"runtimeMesh","scene":{"version":1},"prototypes":[],"alphaSupported":"yes"}`)
	raw, _ := json.Marshal(JobRequest{Version: Version, Type: "job", ID: "runtime_alpha", Request: request})
	if _, err := ParseJob(raw); err == nil {
		t.Fatal("non-boolean runtime alpha capability accepted")
	}
}
