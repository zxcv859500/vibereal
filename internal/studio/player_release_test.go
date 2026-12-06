package studioapp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"vibereal.studio/editor/internal/gameidentity"
)

func TestPackagedReleaseRejectsAuthoringEnvelope(t *testing.T) {
	for _, version := range []int{1, 3, 12, 13} {
		t.Run(fmt.Sprint(version), func(t *testing.T) {
			p := releaseProjectFixture(t, version)
			p.Release = releaseSettingsFixture()
			raw, err := p.portable()
			if err != nil {
				t.Fatal(err)
			}
			before := bytes.Clone(raw)
			if _, err := parseProject(raw); err != nil {
				t.Fatal("editor must retain saved-file support", err)
			}
			if _, err := parsePackagedProject(raw); err == nil || !strings.Contains(err.Error(), "파일 형식 14") {
				t.Fatal("player admitted authoring-only envelope", err)
			}
			if !bytes.Equal(raw, before) {
				t.Fatal("admission changed input")
			}
		})
	}
}

func TestPackagedReleasePreservesCoreReadersAndUIAdmission(t *testing.T) {
	for version := 1; version <= 13; version++ {
		t.Run(fmt.Sprint(version), func(t *testing.T) {
			p := releaseProjectFixture(t, version)
			raw, err := p.portable()
			if err != nil {
				t.Fatal(err)
			}
			parsed, err := parsePackagedProject(raw)
			if err != nil || parsed.Version != version || parsed.Release != nil {
				t.Fatal("existing core reader changed", version, err)
			}
			if version == 13 && parsed.checkGameUIRuntime() == nil {
				t.Fatal("reader capability lifted UI13 product guard")
			}
		})
	}
	for _, raw := range [][]byte{[]byte(`{"version":14}`), []byte(`{"version":15}`), []byte(`{"version":14.0}`), []byte(`{"version":12,"version":14}`), []byte(`null`)} {
		if _, err := parsePackagedProject(raw); err == nil {
			t.Fatal("malformed game admitted", string(raw))
		}
	}
}

func TestPackagedRuntimeEnvelopeCarriesIdentityWithoutEditorMetadata(t *testing.T) {
	for _, version := range []int{3, 12} {
		t.Run(fmt.Sprint(version), func(t *testing.T) {
			project := releaseProjectFixture(t, version)
			project.Release = releaseSettingsFixture()
			project.Identity = saveIdentityFixture(t)
			project.Identity.Version = 2
			project.Identity.DataVersion = 2
			project.Identity.Migrations = &gameidentity.MigrationPlan{Steps: []gameidentity.MigrationStep{{
				FromVersion: 1, ToVersion: 2,
				VariableRenames: []gameidentity.VariableRename{}, VariableDefaults: []gameidentity.VariableDefault{},
				EnumMappings: []gameidentity.EnumMapping{}, LevelFallbacks: []gameidentity.LevelFallback{},
				ContinuationPolicy: "cancel-pending-actions",
			}}}
			deployed, err := project.nativeDeploymentProject()
			if err != nil {
				t.Fatal("save-enabled deployment rejected", err)
			}
			if deployed.Identity == nil || deployed.Release != nil {
				t.Fatal("deployment dropped identity or carried editor release settings")
			}
			raw, err := marshalGameRuntimeProject(deployed)
			if err != nil {
				t.Fatal("runtime envelope encode failed", err)
			}
			var envelope gameRuntimeFile
			if err := json.Unmarshal(raw, &envelope); err != nil || envelope.Version != gameRuntimeFileVersion || envelope.RuntimeVersion != gameRuntimeProtocolVersion {
				t.Fatal("runtime envelope header mismatch", err, envelope)
			}
			coreFields, err := objectFields(envelope.Project)
			if err != nil {
				t.Fatal("runtime core is not an object", err)
			}
			if _, exists := coreFields["identity"]; exists {
				t.Fatal("identity leaked into the runtime core")
			}
			loaded, err := parsePackagedProject(raw)
			if err != nil || loaded.Version != max(version, 3) || !reflect.DeepEqual(loaded.Identity, project.Identity) || loaded.Release != nil {
				t.Fatal("player runtime envelope lost project metadata", err, loaded.Identity)
			}
		})
	}
}

func TestPackagedRuntimeEnvelopeRejectsMalformedOrUnsupportedMetadata(t *testing.T) {
	project := releaseProjectFixture(t, 12)
	project.Identity = saveIdentityFixture(t)
	raw, err := marshalGameRuntimeProject(project)
	if err != nil {
		t.Fatal(err)
	}
	bad := map[string][]byte{
		"wrong runtime version": bytes.Replace(raw, []byte(`"runtimeVersion":1`), []byte(`"runtimeVersion":2`), 1),
		"unknown outer key":     append([]byte(`{"unknown":true,`), raw[1:]...),
		"duplicate version":     append([]byte(`{"version":16,`), raw[1:]...),
		"missing identity":      bytes.Replace(raw, []byte(`,"identity":`), nil, 1),
		"nested editor file":    bytes.Replace(raw, []byte(`"project":`), []byte(`"project":{"version":15,"project":`), 1),
	}
	for name, input := range bad {
		t.Run(name, func(t *testing.T) {
			if _, err := parsePackagedProject(input); err == nil {
				t.Fatalf("accepted malformed runtime envelope: %s", input)
			}
		})
	}
}
