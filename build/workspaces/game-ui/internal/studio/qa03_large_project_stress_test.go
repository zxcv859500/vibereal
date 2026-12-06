package studioapp

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// This near-limit integration check is opt-in so the ordinary regression suite
// does not pay for repeatedly validating tens of thousands of authored objects.
func TestQA03LargeProjectRoundTripStress(t *testing.T) {
	if os.Getenv("VIBEREAL_QA03_LARGE_PROJECT") != "1" {
		t.Skip("set VIBEREAL_QA03_LARGE_PROJECT=1 to run the Linux large-project stress check")
	}

	const (
		levelCount      = 256
		objectsPerLevel = 256
		roundTrips      = 3
	)

	template := sample()
	template.Version = 13
	template.Name = "QA-03 large project scene"
	template.Logic = emptyRuntimeLogic()
	template.Objects = append([]Object(nil), template.Objects...)
	for i := len(template.Objects); i < objectsPerLevel; i++ {
		template.Objects = append(template.Objects, Object{
			ID:    fmt.Sprintf("platform_%03d", i),
			Type:  "platform",
			Name:  strings.Repeat("P", 80),
			Scale: 1,
		})
	}

	project := GameProject{
		Version:          gameProjectFormatVersion,
		Name:             "QA-03 256-level large project",
		StartLevelID:     "level_000",
		ActiveLevelID:    "level_000",
		ProjectFunctions: []LogicFunction{},
		Prefabs:          []PrefabDefinition{},
		PrefabInstances:  []PrefabInstance{},
		PrefabRuleOrders: map[string][]PrefabRuleSlot{},
		ComponentTypes:   []ComponentTypeDefinition{},
		Levels:           make([]Level, 0, levelCount),
	}
	for i := 0; i < levelCount; i++ {
		levelScene := template
		levelScene.Name = fmt.Sprintf("Large project level %03d", i)
		levelScene.Objects = append([]Object(nil), template.Objects...)
		levelScene.Logic = cloneLogic(template.Logic)
		project.Levels = append(project.Levels, Level{ID: fmt.Sprintf("level_%03d", i), Scene: levelScene})
	}
	if err := project.validate(); err != nil {
		t.Fatal("maximum-level/object project did not validate:", err)
	}

	raw, err := project.portable()
	if err != nil {
		t.Fatal("large project did not serialize:", err)
	}
	if len(raw) < 8<<20 || len(raw) > maxGameFileBytes {
		t.Fatalf("stress fixture size is outside the expected 8..32 MiB range: %d", len(raw))
	}
	original := bytes.Clone(raw)
	path := filepath.Join(t.TempDir(), "large-project.vibe")
	started := time.Now()
	for i := 0; i < roundTrips; i++ {
		if err := os.WriteFile(path, raw, 0o600); err != nil {
			t.Fatalf("cycle %d: save large project: %v", i+1, err)
		}
		written, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("cycle %d: reopen large project: %v", i+1, err)
		}
		loaded, err := parseProject(written)
		if err != nil {
			t.Fatalf("cycle %d: validate reopened project: %v", i+1, err)
		}
		if len(loaded.Levels) != levelCount || len(loaded.Levels[levelCount-1].Scene.Objects) != objectsPerLevel {
			t.Fatalf("cycle %d: large project lost level/object data", i+1)
		}
		raw, err = loaded.portable()
		if err != nil || !bytes.Equal(raw, original) {
			t.Fatalf("cycle %d: reopened project was not byte-stable: %v", i+1, err)
		}
	}
	t.Logf("large-project stress passed: levels=%d objectsPerLevel=%d totalObjects=%d bytes=%d cycles=%d elapsed=%s",
		levelCount, objectsPerLevel, levelCount*objectsPerLevel, len(original), roundTrips, time.Since(started).Round(time.Millisecond))
}
