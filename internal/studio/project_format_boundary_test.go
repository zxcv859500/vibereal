package studioapp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"testing"
)

func TestProjectCoreVersionBoundaryRejectsReservedAndFutureFormats(t *testing.T) {
	project := componentTypesProjectFixture()
	project.Version = gameProjectFormatVersion
	project.DefaultCameraMode = "fixed"
	raw, err := json.Marshal(project)
	if err != nil {
		t.Fatal("marshal current format:", err)
	}
	loaded, err := parseProject(raw)
	if err != nil || loaded.Version != gameProjectFormatVersion || loaded.DefaultCameraMode != "fixed" {
		t.Fatalf("current format %d camera mode was not accepted: version=%d mode=%q err=%v", gameProjectFormatVersion, loaded.Version, loaded.DefaultCameraMode, err)
	}

	legacy17 := componentTypesProjectFixture()
	legacy17.Version = gameComponentTypesVersion
	legacyRaw, err := json.Marshal(legacy17)
	if err != nil {
		t.Fatal("marshal supported format 17:", err)
	}
	legacyLoaded, err := parseProject(legacyRaw)
	if err != nil || legacyLoaded.Version != gameComponentTypesVersion || len(legacyLoaded.ComponentTypes) != 1 {
		t.Fatalf("supported format 17 was not preserved: version=%d err=%v", legacyLoaded.Version, err)
	}

	for _, version := range []int{0, gameReleaseFileVersion, gameSaveFileVersion, gameRuntimeFileVersion, gameProjectFormatVersion + 1, 100} {
		t.Run(fmt.Sprintf("version_%d", version), func(t *testing.T) {
			unsupported := bytes.Replace(raw, []byte(fmt.Sprintf(`"version":%d`, gameProjectFormatVersion)), []byte(fmt.Sprintf(`"version":%d`, version)), 1)
			originalUnsupported := append([]byte(nil), unsupported...)
			if bytes.Equal(unsupported, raw) {
				t.Fatal("test fixture did not replace the top-level project version")
			}
			if _, err := parseProject(unsupported); err == nil {
				t.Fatalf("unsupported project/envelope version %d was accepted", version)
			}
			if !bytes.Equal(unsupported, originalUnsupported) {
				t.Fatal("rejecting an unsupported format mutated its input")
			}
		})
	}
}

func TestParseProjectHeaderMatchesLegacyStructFieldMatching(t *testing.T) {
	for _, raw := range [][]byte{
		[]byte(`{"version":24,"objects":[],"levels":[]}`),
		[]byte(`{"Version":24,"Objects":[],"Levels":[]}`),
		[]byte(`{"version":1,"VERSION":2,"Version":3,"objects":null,"Objects":[],"levels":null,"Levels":[]}`),
		[]byte(`{"version":24,"Version":null,"objects":[],"levels":[]}`),
	} {
		t.Run(string(raw), func(t *testing.T) {
			var legacy struct {
				Version int
				Objects json.RawMessage
				Levels  json.RawMessage
			}
			if err := json.Unmarshal(raw, &legacy); err != nil {
				t.Fatal("decode legacy header fixture:", err)
			}
			version, hasObjects, hasLevels, err := parseProjectHeader(raw)
			if err != nil {
				t.Fatal("scan header spans:", err)
			}
			if version != legacy.Version || hasObjects != (len(legacy.Objects) > 0) || hasLevels != (len(legacy.Levels) > 0) {
				t.Fatalf("span header = (%d, %t, %t), legacy header = (%d, %t, %t)", version, hasObjects, hasLevels, legacy.Version, len(legacy.Objects) > 0, len(legacy.Levels) > 0)
			}
		})
	}
}

func TestProjectCameraModeRequiresFormat24AndUsesKnownValues(t *testing.T) {
	for _, test := range []struct {
		name    string
		version int
		mode    string
		valid   bool
	}{
		{name: "follow", version: gameProjectCameraModeVersion, mode: "follow", valid: true},
		{name: "first person", version: gameProjectCameraModeVersion, mode: "firstPerson", valid: true},
		{name: "top down", version: gameProjectCameraModeVersion, mode: "topDown", valid: true},
		{name: "fixed", version: gameProjectCameraModeVersion, mode: "fixed", valid: true},
		{name: "old format", version: gameProjectAudioAssetsVersion, mode: "fixed"},
		{name: "unknown mode", version: gameProjectCameraModeVersion, mode: "orbit"},
	} {
		t.Run(test.name, func(t *testing.T) {
			project := componentTypesProjectFixture()
			project.Version = test.version
			project.DefaultCameraMode = test.mode
			raw, err := json.Marshal(project)
			if err != nil {
				t.Fatal("marshal project:", err)
			}
			_, err = parseProject(raw)
			if test.valid && err != nil {
				t.Fatal("valid camera mode rejected:", err)
			}
			if !test.valid && err == nil {
				t.Fatal("invalid camera mode project accepted")
			}
		})
	}
}

func TestProjectOBJSourceRequiresFormat18AndSurvivesCoreRoundTrip(t *testing.T) {
	project := componentTypesProjectFixture()
	project.Assets = []Asset{{ID: "asset-mesh", Name: "삼각형", Model: triangleAsset()}}
	project.AssetSources = map[string]string{"asset-mesh": "v 0 0 0\nv 1 0 0\nv 0 1 0\nf 1 2 3\n"}
	project.Version = gameProjectAssetSourceVersion
	if err := project.validate(); err != nil {
		t.Fatal("valid format-18 OBJ source rejected:", err)
	}
	raw, err := project.marshalProjectCore()
	if err != nil {
		t.Fatal("marshal source project:", err)
	}
	loaded, err := parseProject(raw)
	if err != nil || loaded.Version != gameProjectAssetSourceVersion || loaded.AssetSources["asset-mesh"] != project.AssetSources["asset-mesh"] {
		t.Fatalf("OBJ source did not survive core round trip: version=%d source=%q err=%v", loaded.Version, loaded.AssetSources["asset-mesh"], err)
	}
	underVersioned := project.editable()
	underVersioned.Version = gameComponentTypesVersion
	if err := underVersioned.validate(); err == nil {
		t.Fatal("format-17 project accepted an OBJ source map")
	}
	for name, source := range map[string]string{"unknown asset": "missing", "nul": "\x00", "invalid utf8": string([]byte{0xff})} {
		t.Run(name, func(t *testing.T) {
			candidate := project.editable()
			candidate.AssetSources["asset-mesh"] = source
			if name == "unknown asset" {
				candidate.AssetSources = map[string]string{source: "v 0 0 0"}
			}
			if err := candidate.validate(); err == nil {
				t.Fatal("invalid source data accepted")
			}
		})
	}
}
