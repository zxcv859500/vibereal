package enginewire

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"math"
	"strings"
	"testing"
)

func runtimePrepareFixture(vertices int) RuntimePrepare {
	key := "shared"
	return RuntimePrepare{Type: "runtimePrepare", VisitEpoch: "visit_1", ResourceRevision: 1, Theme: "grove", EnvironmentMeshKey: "env",
		RegistryConfig:  json.RawMessage(`{"session":"game","levelId":"arena","catalog":[{"id":"hero","controller":true},{"id":"copy","controller":false}],"actors":[{"id":"hero","prototypeId":"hero","active":true}]}`),
		Parts:           []RuntimePart{{"env", base64.StdEncoding.EncodeToString(make([]byte, 72))}, {key, base64.StdEncoding.EncodeToString(make([]byte, vertices*24))}},
		PrototypeMeshes: []RuntimePrototypeMesh{{"hero", &key}, {"copy", &key}}}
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

func TestRuntimePrepareRejectsMalformedCatalogWithoutPartialResult(t *testing.T) {
	cases := map[string]func(*RuntimePrepare){
		"duplicate resource":        func(v *RuntimePrepare) { v.Parts = append(v.Parts, v.Parts[0]) },
		"unknown resource":          func(v *RuntimePrepare) { key := "absent"; v.PrototypeMeshes[0].MeshKey = &key },
		"environment as actor mesh": func(v *RuntimePrepare) { v.PrototypeMeshes[0].MeshKey = &v.EnvironmentMeshKey },
		"unused resource":           func(v *RuntimePrepare) { v.Parts = append(v.Parts, RuntimePart{"unused", v.Parts[0].Vertices}) },
		"duplicate mapping":         func(v *RuntimePrepare) { v.PrototypeMeshes[1] = v.PrototypeMeshes[0] },
		"missing mapping":           func(v *RuntimePrepare) { v.PrototypeMeshes = v.PrototypeMeshes[:1] },
		"unknown prototype":         func(v *RuntimePrepare) { v.PrototypeMeshes[1].PrototypeID = "absent" },
		"noncanonical base64":       func(v *RuntimePrepare) { v.Parts[0].Vertices += "\n" },
		"partial triangle":          func(v *RuntimePrepare) { v.Parts[0].Vertices = base64.StdEncoding.EncodeToString(make([]byte, 24)) },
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
