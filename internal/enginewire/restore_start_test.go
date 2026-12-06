package enginewire

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func restoreStartFixture(t *testing.T) (Start, *RestoreCandidate) {
	t.Helper()
	raw, err := os.ReadFile("../enginechild/testdata/lifecycle_programs_start.json")
	if err != nil {
		t.Fatal(err)
	}
	var start Start
	if err := json.Unmarshal(raw, &start); err != nil {
		t.Fatal(err)
	}
	start.Version = Version
	contentHash, catalogHash := strings.Repeat("a", 64), strings.Repeat("b", 64)
	start.CheckpointBasis = &CheckpointBasis{Version: 1, ContentHash: contentHash, CatalogHash: catalogHash}
	basis, err := json.Marshal(map[string]any{
		"version": 1,
		"identity": map[string]any{"contentHash": contentHash, "levels": []any{map[string]any{
			"levelId": "arena", "catalogHash": catalogHash, "prototypes": []any{}, "seeds": []any{}, "programs": []any{},
		}}},
		"declarations": map[string]any{"version": 1, "contentHash": contentHash, "levels": []any{map[string]any{
			"levelId": "arena", "catalogHash": catalogHash, "world": map[string]any{"variables": []any{}, "signals": []any{}, "implicitSignals": []any{}}, "programs": []any{},
		}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	portals, err := json.Marshal([]any{map[string]any{"levelId": "arena", "gateIds": []string{}}})
	if err != nil {
		t.Fatal(err)
	}
	candidate := &RestoreCandidate{Version: 1, Checkpoint: "VIBE-WORLD-CHECKPOINT/1\nplaceholder", Basis: basis, PortalCatalog: portals, TargetSession: "logical_game"}
	return start, candidate
}

func marshalRestoreStart(t *testing.T, start Start) []byte {
	t.Helper()
	raw, err := Marshal(start, MaxStartWithRestoreBytes-1)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestValidateStartRestoreCandidateRequiresMatchingFreshContext(t *testing.T) {
	start, candidate := restoreStartFixture(t)
	start.RestoreCandidate = candidate
	raw := marshalRestoreStart(t, start)
	parsed, err := ValidateStart(raw)
	if err != nil || parsed.RestoreCandidate == nil || parsed.RestoreCandidate.TargetSession != "logical_game" {
		t.Fatalf("valid bounded restore start rejected: candidate=%+v err=%v", parsed.RestoreCandidate, err)
	}
	cases := map[string]func(*Start){
		"wrong target session":     func(value *Start) { value.RestoreCandidate.TargetSession = "other" },
		"missing checkpoint basis": func(value *Start) { value.CheckpointBasis = nil },
		"wrong content hash": func(value *Start) {
			var basis map[string]any
			_ = json.Unmarshal(value.RestoreCandidate.Basis, &basis)
			basis["identity"].(map[string]any)["contentHash"] = strings.Repeat("c", 64)
			value.RestoreCandidate.Basis, _ = json.Marshal(basis)
		},
		"wrong active catalog": func(value *Start) {
			var basis map[string]any
			_ = json.Unmarshal(value.RestoreCandidate.Basis, &basis)
			basis["identity"].(map[string]any)["levels"].([]any)[0].(map[string]any)["catalogHash"] = strings.Repeat("c", 64)
			value.RestoreCandidate.Basis, _ = json.Marshal(basis)
		},
		"non ASCII checkpoint":    func(value *Start) { value.RestoreCandidate.Checkpoint += "한글" },
		"wrong checkpoint header": func(value *Start) { value.RestoreCandidate.Checkpoint = "other" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			bad := start
			candidateCopy := *candidate
			bad.RestoreCandidate = &candidateCopy
			mutate(&bad)
			if _, err := ValidateStart(marshalRestoreStart(t, bad)); err == nil {
				t.Fatal("invalid restore candidate accepted")
			}
		})
	}
}

func TestValidateStartRestoreCandidateAcceptsOnlyCompleteValidatedMigrationPath(t *testing.T) {
	start, candidate := restoreStartFixture(t)
	candidate.MigrationPlan = json.RawMessage(`{"steps":[{"fromVersion":1,"toVersion":2,"variableRenames":[],"variableDefaults":[],"enumMappings":[],"levelFallbacks":[],"continuationPolicy":"preserve-compatible"}]}`)
	candidate.FromDataVersion, candidate.ToDataVersion = 1, 2
	start.RestoreCandidate = candidate
	if _, err := ValidateStart(marshalRestoreStart(t, start)); err != nil {
		t.Fatal("valid migration path was rejected:", err)
	}
	for name, mutate := range map[string]func(*RestoreCandidate){
		"missing from version": func(value *RestoreCandidate) { value.FromDataVersion = 0 },
		"future path":          func(value *RestoreCandidate) { value.ToDataVersion = 3 },
		"unknown plan field": func(value *RestoreCandidate) {
			value.MigrationPlan = json.RawMessage(`{"steps":[{"fromVersion":1,"toVersion":2,"variableRenames":[],"variableDefaults":[],"enumMappings":[],"levelFallbacks":[],"continuationPolicy":"preserve-compatible","future":1}]}`)
		},
	} {
		t.Run(name, func(t *testing.T) {
			copyStart, copyCandidate := restoreStartFixture(t)
			copyCandidate.MigrationPlan = append(json.RawMessage(nil), candidate.MigrationPlan...)
			copyCandidate.FromDataVersion, copyCandidate.ToDataVersion = candidate.FromDataVersion, candidate.ToDataVersion
			mutate(copyCandidate)
			copyStart.RestoreCandidate = copyCandidate
			if _, err := ValidateStart(marshalRestoreStart(t, copyStart)); err == nil {
				t.Fatal("invalid migration candidate was accepted")
			}
		})
	}
	raw := marshalRestoreStart(t, start)
	raw = bytes.Replace(raw, []byte(`"fromVersion":1`), []byte(`"fromVersion":1,"fromVersion":1`), 1)
	if _, err := ValidateStart(raw); err == nil {
		t.Fatal("duplicate migration plan key was accepted")
	}
	start.RestoreCandidate = candidate
	start.RestoreCandidate.FromDataVersion = 0
	if _, err := ValidateStart(marshalRestoreStart(t, start)); err == nil {
		t.Fatal("partial migration metadata was accepted")
	}
}

func TestValidateStartRestoreCandidateKeepsBaseBudgetSeparate(t *testing.T) {
	start, candidate := restoreStartFixture(t)
	start.RestoreCandidate = candidate
	start.Scene = json.RawMessage(`{"objects":[],"padding":"` + strings.Repeat("x", MaxStartBytes) + `"}`)
	raw, err := Marshal(start, MaxStartWithRestoreBytes-1)
	if err != nil {
		t.Fatal("encode deliberately oversized base start:", err)
	}
	if _, err := ValidateStart(raw); err == nil {
		t.Fatal("restore candidate borrowed the standard start budget")
	}
}
