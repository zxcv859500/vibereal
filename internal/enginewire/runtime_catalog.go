package enginewire

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"unicode/utf8"
	"vibereal.studio/editor/internal/gameuipng"
)

const MaxRuntimeVertices = 600000

type RuntimePart struct {
	ID       string              `json:"id"`
	Vertices string              `json:"vertices"`
	Indices  string              `json:"indices,omitempty"`
	PBR      *RuntimePBRMaterial `json:"pbr,omitempty"`
}
type RuntimePBRMaterial struct {
	Roughness float64 `json:"roughness"`
	Metalness float64 `json:"metalness"`
}
type RuntimePrototypeMesh struct {
	PrototypeID string  `json:"prototypeId"`
	MeshKey     *string `json:"meshKey"`
}
type RuntimePrepare struct {
	Type               string                 `json:"type"`
	VisitEpoch         string                 `json:"visitEpoch"`
	ResourceRevision   uint64                 `json:"resourceRevision"`
	RegistryConfig     json.RawMessage        `json:"registryConfig"`
	Theme              string                 `json:"theme"`
	EnvironmentMeshKey string                 `json:"environmentMeshKey"`
	Parts              []RuntimePart          `json:"parts"`
	PrototypeMeshes    []RuntimePrototypeMesh `json:"prototypeMeshes"`
	UI                 *RuntimeUICatalog      `json:"ui,omitempty"`
}

type RuntimeUICatalog struct {
	Version       int             `json:"version"`
	Images        json.RawMessage `json:"images"`
	ReferenceSize [2]int          `json:"referenceSize"`
}

func ValidateGameUIViewport(raw json.RawMessage) (GameUIViewport, error) {
	var viewport GameUIViewport
	if _, err := uiStrict(raw, "width height revision", "width height revision"); err != nil {
		return viewport, err
	}
	if json.Unmarshal(raw, &viewport) != nil || !uiViewportValid(viewport) {
		return viewport, uiRuntimeError()
	}
	return viewport, nil
}

// ValidateRuntimeUICatalog verifies the one resident PNG carrier list. Layouts
// arrive in frames and must not repeat images or claim independent dimensions.
func ValidateRuntimeUICatalog(raw json.RawMessage) (RuntimeUICatalog, error) {
	var value RuntimeUICatalog
	if len(raw) > MaxUIStartBytes {
		return value, uiRuntimeError()
	}
	f, err := uiStrict(raw, "version images referenceSize", "version images referenceSize")
	if err != nil {
		return value, err
	}
	var reference []int
	if json.Unmarshal(raw, &value) != nil || value.Version != RuntimeUIVersion || json.Unmarshal(f["referenceSize"], &reference) != nil || len(reference) != 2 || reference[0] < 1 || reference[0] > 4096 || reference[1] < 1 || reference[1] > 4096 {
		return value, uiRuntimeError()
	}
	images, err := lifecycleArray(value.Images, 64)
	if err != nil {
		return value, err
	}
	seen := map[string]bool{}
	var files, pixels int64
	for _, rawImage := range images {
		var image struct{ ID, Name, PNG string }
		if err := Decode(rawImage, &image, "id name png", "id name png"); err != nil {
			return value, err
		}
		if !ValidID(image.ID) || seen[image.ID] || strings.TrimSpace(image.Name) == "" || utf8.RuneCountInString(image.Name) > 80 {
			return value, uiRuntimeError()
		}
		seen[image.ID] = true
		info, err := gameuipng.Inspect(image.PNG)
		if err != nil {
			return value, err
		}
		files += int64(info.FileBytes)
		pixels += info.RGBABytes
		if files > 4<<20 || pixels > 32<<20 {
			return value, uiRuntimeError()
		}
	}
	return value, nil
}

// ValidateRuntimePrepare binds resident geometry to the complete prototype
// catalog. The returned counts come from decoded vertex bytes, never a sender's
// claimed count. Shared meshes count once for residency and once per live actor
// in the simulation's separate draw budget.
func ValidateRuntimePrepare(raw json.RawMessage) (RuntimePrepare, map[string]int, error) {
	var value RuntimePrepare
	bad := errors.New("실행 화면의 메시 자원·원본·정점 한도를 확인하세요.")
	if len(raw) > 32<<20 {
		return value, nil, bad
	}
	f, err := Object(raw, "type visitEpoch resourceRevision registryConfig theme environmentMeshKey parts prototypeMeshes ui", "type visitEpoch resourceRevision registryConfig theme environmentMeshKey parts prototypeMeshes")
	if err != nil {
		return value, nil, err
	}
	if json.Unmarshal(raw, &value) != nil || value.Type != "runtimePrepare" || !ValidID(value.VisitEpoch) || !ValidID(value.EnvironmentMeshKey) || value.ResourceRevision < 1 || value.ResourceRevision > ActorRegistryMaxSafeInteger {
		return value, nil, bad
	}
	if value.Theme != "grove" && value.Theme != "dusk" && value.Theme != "frost" {
		return value, nil, bad
	}
	if ui, exists := f["ui"]; exists {
		if value.ResourceRevision > MaxSequence {
			return value, nil, bad
		}
		catalog, err := ValidateRuntimeUICatalog(ui)
		if err != nil {
			return value, nil, err
		}
		value.UI = &catalog
	}
	config, err := ParseActorRegistryContext(value.RegistryConfig)
	if err != nil {
		return value, nil, err
	}
	parts, err := lifecycleArray(f["parts"], ActorRegistryMaxPrototypes+1)
	if err != nil {
		return value, nil, err
	}
	counts, totalVertices, totalDrawElements := make(map[string]int), 0, 0
	for _, rawPart := range parts {
		var part RuntimePart
		partFields, fieldErr := Object(rawPart, "id vertices indices pbr", "id vertices")
		if fieldErr != nil || Decode(rawPart, &part, "id vertices indices pbr", "id vertices") != nil || !ValidID(part.ID) || counts[part.ID] != 0 {
			return value, nil, bad
		}
		if _, hasPBR := partFields["pbr"]; hasPBR && part.PBR == nil {
			return value, nil, bad
		}
		stride := 24
		if part.PBR != nil {
			if _, err := Object(partFields["pbr"], "roughness metalness", "roughness metalness"); err != nil {
				return value, nil, bad
			}
			stride = 36
			if !finite(part.PBR.Roughness, 1) || !finite(part.PBR.Metalness, 1) || part.PBR.Roughness < 0 || part.PBR.Roughness > 1 || part.PBR.Metalness < 0 || part.PBR.Metalness > 1 {
				return value, nil, bad
			}
		}
		_, hasIndices := partFields["indices"]
		if hasIndices && part.Indices == "" {
			return value, nil, bad
		}
		// Reject over-budget encodings before allocating a decoded buffer.
		if len(part.Vertices) > base64.StdEncoding.EncodedLen((MaxRuntimeVertices-totalVertices)*stride) {
			return value, nil, bad
		}
		data, err := base64.StdEncoding.Strict().DecodeString(part.Vertices)
		if err != nil || len(data) == 0 || len(data)%stride != 0 || base64.StdEncoding.EncodeToString(data) != part.Vertices {
			return value, nil, bad
		}
		count := len(data) / stride
		drawCount := count
		var indexData []byte
		if part.Indices != "" {
			if len(part.Indices) > base64.StdEncoding.EncodedLen((MaxRuntimeVertices-totalDrawElements)*4) {
				return value, nil, bad
			}
			indexData, err = base64.StdEncoding.Strict().DecodeString(part.Indices)
			if err != nil || len(indexData) == 0 || len(indexData)%12 != 0 || base64.StdEncoding.EncodeToString(indexData) != part.Indices {
				return value, nil, bad
			}
			drawCount = len(indexData) / 4
			for i := 0; i < len(indexData); i += 4 {
				if binary.LittleEndian.Uint32(indexData[i:i+4]) >= uint32(count) {
					return value, nil, bad
				}
			}
		} else if count%3 != 0 {
			return value, nil, bad
		}
		totalVertices += count
		totalDrawElements += drawCount
		if totalVertices > MaxRuntimeVertices || totalDrawElements > MaxRuntimeVertices {
			return value, nil, bad
		}
		floatsPerVertex := stride / 4
		for i := 0; i < len(data); i += 4 {
			v := float64(math.Float32frombits(binary.LittleEndian.Uint32(data[i : i+4])))
			component := i / 4 % floatsPerVertex
			if !finite(v, 1e6) || (component >= 3 && component < 6 && (v < 0 || v > 1)) || (part.PBR != nil && component >= 6 && (v < -1.001 || v > 1.001)) {
				return value, nil, bad
			}
		}
		if part.PBR != nil {
			for i := 0; i < len(data); i += stride {
				nx := float64(math.Float32frombits(binary.LittleEndian.Uint32(data[i+24 : i+28])))
				ny := float64(math.Float32frombits(binary.LittleEndian.Uint32(data[i+28 : i+32])))
				nz := float64(math.Float32frombits(binary.LittleEndian.Uint32(data[i+32 : i+36])))
				lengthSq := nx*nx + ny*ny + nz*nz
				if lengthSq < 0.8 || lengthSq > 1.2 {
					return value, nil, bad
				}
			}
		}
		counts[part.ID] = drawCount
	}
	if counts[value.EnvironmentMeshKey] == 0 {
		return value, nil, bad
	}
	mappings, err := lifecycleArray(f["prototypeMeshes"], ActorRegistryMaxPrototypes)
	if err != nil || len(mappings) != len(config.catalog) {
		return value, nil, bad
	}
	seen, used := map[string]bool{}, map[string]bool{value.EnvironmentMeshKey: true}
	for _, rawMapping := range mappings {
		var mapping RuntimePrototypeMesh
		fields, err := Object(rawMapping, "prototypeId meshKey", "prototypeId")
		if err != nil || fields["meshKey"] == nil || json.Unmarshal(rawMapping, &mapping) != nil || seen[mapping.PrototypeID] {
			return value, nil, bad
		}
		if _, exists := config.catalog[mapping.PrototypeID]; !exists {
			return value, nil, bad
		}
		seen[mapping.PrototypeID] = true
		if mapping.MeshKey != nil {
			if *mapping.MeshKey == value.EnvironmentMeshKey || counts[*mapping.MeshKey] == 0 {
				return value, nil, bad
			}
			used[*mapping.MeshKey] = true
		}
	}
	if len(used) != len(counts) {
		return value, nil, bad
	}
	return value, counts, nil
}
