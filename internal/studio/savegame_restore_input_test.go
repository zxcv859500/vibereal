package studioapp

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"vibereal.studio/editor/internal/gameidentity"
	"vibereal.studio/editor/internal/savegame"
)

func TestPrepareSavegameRestoreCandidateInputUsesOrderedHostBasis(t *testing.T) {
	project := visitHistoryJourneyProject(t)
	raw := contentProjectBytes(t, project)
	before := append([]byte(nil), raw...)
	checkpoint := "VIBE-WORLD-CHECKPOINT/1\n"
	input, err := prepareSavegameRestoreCandidateInput(raw, checkpoint, []string{"a", "b"}, "restore_candidate")
	if err != nil {
		t.Fatal("prepare host restore candidate input:", err)
	}
	if string(raw) != string(before) {
		t.Fatal("candidate preparation changed the authored project")
	}
	if input.Checkpoint != checkpoint || input.TargetSession != "restore_candidate" || input.ContentHash == "" || input.CatalogHash == "" {
		t.Fatal("candidate source metadata or private checkpoint changed", input)
	}
	if input.Basis == nil || input.Basis.Identity.ContentHash != input.ContentHash || input.Basis.Declarations.ContentHash != input.ContentHash {
		t.Fatal("candidate basis is not tied to the compiled source", input.Basis)
	}
	if len(input.Basis.Identity.Levels) != 2 || len(input.Basis.Declarations.Levels) != 2 ||
		input.Basis.Identity.Levels[0].LevelID != "a" || input.Basis.Identity.Levels[1].LevelID != "b" ||
		input.Basis.Declarations.Levels[0].LevelID != "a" || input.Basis.Declarations.Levels[1].LevelID != "b" {
		t.Fatal("active/visited candidate basis order changed", input.Basis)
	}
	var config struct {
		Session string `json:"session"`
		LevelID string `json:"levelId"`
	}
	if err := json.Unmarshal(input.Config, &config); err != nil || config.Session != input.TargetSession || config.LevelID != "a" {
		t.Fatal("candidate runtime config is not tied to a fresh active visit", config, err)
	}
	if len(input.PortalCatalog) != 2 || input.PortalCatalog[0].LevelID != "a" || input.PortalCatalog[1].LevelID != "b" ||
		!containsString(input.PortalCatalog[0].GateIDs, "exit") || !containsString(input.PortalCatalog[1].GateIDs, "exit") {
		t.Fatal("candidate portal catalog omitted a source level gate", input.PortalCatalog)
	}
	for name, mutate := range map[string]func(json.RawMessage, *string, *[]string, *string){
		"invalid session":       func(_ json.RawMessage, _ *string, _ *[]string, session *string) { *session = "bad session" },
		"bad checkpoint header": func(_ json.RawMessage, checkpoint *string, _ *[]string, _ *string) { *checkpoint = "bad checkpoint" },
		"duplicate level":       func(_ json.RawMessage, _ *string, levels *[]string, _ *string) { *levels = []string{"a", "a"} },
		"missing level":         func(_ json.RawMessage, _ *string, levels *[]string, _ *string) { *levels = []string{"a", "missing"} },
	} {
		t.Run(name, func(t *testing.T) {
			badCheckpoint, badSession := checkpoint, "restore_candidate"
			badLevels := []string{"a", "b"}
			mutate(raw, &badCheckpoint, &badLevels, &badSession)
			if _, err := prepareSavegameRestoreCandidateInput(raw, badCheckpoint, badLevels, badSession); err == nil {
				t.Fatal("invalid candidate input was accepted")
			}
		})
	}
	if _, err := prepareSavegameRestoreCandidateInput(raw, "x", []string{"a"}, "restore_candidate"); err == nil {
		t.Fatal("malformed private checkpoint was accepted")
	}
}

func TestValidateSavegameRestoreDocumentAdmission(t *testing.T) {
	project := visitHistoryJourneyProject(t)
	project.Identity = saveIdentityFixture(t)
	raw, err := project.portable()
	if err != nil {
		t.Fatal("encode save-enabled project:", err)
	}
	contentHash, err := savegameContentHash(raw)
	if err != nil {
		t.Fatal("hash save-enabled project:", err)
	}
	metadata := savegame.Metadata{
		GameID: project.Identity.GameID, Slot: "manual-1", Label: "", SavedAt: "2026-12-04T00:00:00Z",
		PlayTimeMS: 25, LevelID: "a", ContentHash: contentHash,
		DataVersion: project.Identity.DataVersion, RuntimeVersion: currentSavegameRuntimeVersion,
	}
	document := savegame.Document{Metadata: metadata, Checkpoint: []byte("VIBE-WORLD-CHECKPOINT/1\n")}
	if err := validateSavegameRestoreDocument(raw, document, "manual-1"); err != nil {
		t.Fatal("valid save document rejected:", err)
	}
	document.Checkpoint = []byte(savegameCheckpointTestBundleForHash(contentHash, "a", "b"))
	candidate, err := prepareSavegameRestoreCandidateInputFromDocument(raw, document, "manual-1", "saved_candidate")
	if err != nil || candidate.TargetSession != "saved_candidate" || candidate.ContentHash != contentHash {
		t.Fatal("valid save document did not prepare a fresh host candidate:", candidate, err)
	}
	document.Checkpoint = []byte(savegameCheckpointTestBundleForHash(contentHash, "b", "a"))
	if _, err := prepareSavegameRestoreCandidateInputFromDocument(raw, document, "manual-1", "saved_candidate"); err == nil {
		t.Fatal("saved active level was not bound to the first checkpoint identity")
	}
	document.Checkpoint = []byte(savegameCheckpointTestBundleForHash(strings.Repeat("c", 64), "a", "b"))
	if _, err := prepareSavegameRestoreCandidateInputFromDocument(raw, document, "manual-1", "saved_candidate"); err == nil {
		t.Fatal("checkpoint identity with a different content hash was accepted")
	}
	document.Checkpoint = []byte(savegameCheckpointTestBundleForHash(contentHash, "a", "b"))

	otherID, err := gameidentity.Parse("11111111-2222-4333-8444-555555555556")
	if err != nil {
		t.Fatal(err)
	}
	mutations := map[string]func(*savegame.Document){
		"wrong game":             func(value *savegame.Document) { value.Metadata.GameID = otherID },
		"wrong slot":             func(value *savegame.Document) { value.Metadata.Slot = "auto" },
		"different data version": func(value *savegame.Document) { value.Metadata.DataVersion++ },
		"unsupported runtime":    func(value *savegame.Document) { value.Metadata.RuntimeVersion++ },
		"different content":      func(value *savegame.Document) { value.Metadata.ContentHash = strings.Repeat("0", 64) },
		"missing level":          func(value *savegame.Document) { value.Metadata.LevelID = "missing" },
		"bad checkpoint header":  func(value *savegame.Document) { value.Checkpoint = []byte("bad") },
		"non-ASCII checkpoint":   func(value *savegame.Document) { value.Checkpoint = []byte("VIBE-WORLD-CHECKPOINT/1\né") },
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			candidate := document
			candidate.Checkpoint = append([]byte(nil), document.Checkpoint...)
			mutate(&candidate)
			if err := validateSavegameRestoreDocument(raw, candidate, "manual-1"); err == nil {
				t.Fatal("incompatible save document was admitted")
			}
		})
	}
	t.Run("disabled game", func(t *testing.T) {
		candidateProject := project
		settings := *project.Identity
		settings.SaveEnabled = false
		candidateProject.Identity = &settings
		candidateRaw, err := candidateProject.portable()
		if err != nil {
			t.Fatal(err)
		}
		if err := validateSavegameRestoreDocument(candidateRaw, document, "manual-1"); err == nil {
			t.Fatal("save-disabled game was admitted")
		}
	})
	t.Run("legacy game without identity", func(t *testing.T) {
		candidateProject := project
		candidateProject.Identity = nil
		candidateRaw, err := candidateProject.portable()
		if err != nil {
			t.Fatal(err)
		}
		if err := validateSavegameRestoreDocument(candidateRaw, document, "manual-1"); err == nil {
			t.Fatal("game without identity was admitted")
		}
	})
}

func TestSavegameCheckpointLevelIDsAreStrictAndOrdered(t *testing.T) {
	checkpoint := savegameCheckpointTestBundle("world-a", "visited_b", "visited-c")
	levels, err := savegameCheckpointLevelIDs([]byte(checkpoint))
	if err != nil || len(levels) != 3 || levels[0] != "world-a" || levels[1] != "visited_b" || levels[2] != "visited-c" {
		t.Fatal("failed to extract ordered checkpoint levels:", levels, err)
	}
	colon := strings.IndexByte(checkpoint[len(savegameCheckpointMagic):], ':') + len(savegameCheckpointMagic)
	badSectionLength := checkpoint[:len(savegameCheckpointMagic)] + "0" + checkpoint[len(savegameCheckpointMagic):]
	if colon < len(savegameCheckpointMagic) {
		t.Fatal("checkpoint test bundle has no section length")
	}
	for name, value := range map[string][]byte{
		"bad magic": []byte("bad"),
		"non-ascii": []byte(savegameCheckpointTestBundle("world-a", "é")),
		"escaped encoded json": []byte(savegameCheckpointTestBundleWithIdentity(strings.Replace(
			savegameCheckpointTestIdentityForHash(strings.Repeat("b", 64), "world-a", "visited_b", "visited-c"), "[", `\[`, 1))),
		"duplicate level":          []byte(savegameCheckpointTestBundle("world-a", "world-a")),
		"invalid level id":         []byte(savegameCheckpointTestBundle("world-a", "bad id")),
		"malformed section length": []byte(badSectionLength),
		"trailing bytes":           append([]byte(checkpoint), 'x'),
		"empty identity section":   []byte(savegameCheckpointTestBundleWithIdentity("")),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := savegameCheckpointLevelIDs(value); err == nil {
				t.Fatal("accepted malformed checkpoint identity section")
			}
		})
	}
}

func savegameCheckpointTestBundle(levelIDs ...string) string {
	return savegameCheckpointTestBundleForHash(strings.Repeat("b", 64), levelIDs...)
}

func savegameCheckpointTestBundleForHash(contentHash string, levelIDs ...string) string {
	return savegameCheckpointTestBundleWithIdentity(savegameCheckpointTestIdentityForHash(contentHash, levelIDs...))
}

func savegameCheckpointTestIdentityForHash(contentHash string, levelIDs ...string) string {
	levels := make([]string, 0, len(levelIDs))
	for _, id := range levelIDs {
		levels = append(levels, savegameCheckpointTestObject(
			"levelId", savegameCheckpointTestString(id),
			"catalogHash", savegameCheckpointTestString(strings.Repeat("a", 64)),
			"registry", savegameCheckpointTestObject(),
			"history", savegameCheckpointTestObject(),
		))
	}
	identity := savegameCheckpointTestObject(
		"version", `["n",1]`,
		"contentHash", savegameCheckpointTestString(contentHash),
		"levels", savegameCheckpointTestArray(levels...),
	)
	return identity
}

func savegameCheckpointTestBundleWithIdentity(identity string) string {
	sections := []string{savegameCheckpointTestString("meta"), identity, savegameCheckpointTestString("sim"), savegameCheckpointTestString("physics"), savegameCheckpointTestString("behavior"), ""}
	var result strings.Builder
	result.WriteString(savegameCheckpointMagic)
	for _, section := range sections {
		_, _ = fmt.Fprintf(&result, "%d:%s\n", len(section), section)
	}
	return result.String()
}

func savegameCheckpointTestObject(pairs ...string) string {
	entries := make([]string, 0, len(pairs)/2)
	for i := 0; i+1 < len(pairs); i += 2 {
		entries = append(entries, "["+savegameCheckpointTestString(pairs[i])+","+pairs[i+1]+"]")
	}
	return `["o",[` + strings.Join(entries, ",") + `]]`
}

func savegameCheckpointTestArray(values ...string) string {
	return `["a",[` + strings.Join(values, ",") + `]]`
}

func savegameCheckpointTestString(value string) string {
	var encoded strings.Builder
	for _, code := range []byte(value) {
		_, _ = fmt.Fprintf(&encoded, "%04x", code)
	}
	return `["s","` + encoded.String() + `"]`
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
