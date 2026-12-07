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

// Keep sustained generation-store churn opt-in so ordinary regression remains
// fast. This exercises repeated atomic writes, retention pruning and verified
// reads; it does not sleep through the production five-minute autosave timer.
func TestQA03ProjectGenerationPersistenceSoak(t *testing.T) {
	if os.Getenv("VIBEREAL_QA03_PROJECT_GENERATION_SOAK") != "1" {
		t.Skip("set VIBEREAL_QA03_PROJECT_GENERATION_SOAK=1 for the five-minute Linux persistence soak")
	}

	const (
		soakDuration = 5 * time.Minute
		writeEvery   = 100 * time.Millisecond
	)

	dir := t.TempDir()
	latest := projectGenerationScene(t, "soak-bootstrap")
	if err := archiveProjectGeneration(dir, latest, time.Now().UTC(), true); err != nil {
		t.Fatal("create initial generation:", err)
	}

	started := time.Now()
	ticker := time.NewTicker(writeEvery)
	timer := time.NewTimer(soakDuration)
	defer ticker.Stop()
	defer timer.Stop()

	cycles := 0
soaking:
	for {
		select {
		case <-timer.C:
			break soaking
		case <-ticker.C:
			cycles++
			name := fmt.Sprintf("soak-%06d", cycles)
			latest = projectGenerationScene(t, name)
			if err := archiveProjectGeneration(dir, latest, time.Now().UTC(), true); err != nil {
				t.Fatalf("cycle %d: archive generation: %v", cycles, err)
			}
			entries, err := listProjectGenerations(dir)
			if err != nil {
				t.Fatalf("cycle %d: list verified generations: %v", cycles, err)
			}
			wantCount := min(cycles+1, maxProjectGenerations)
			if len(entries) != wantCount {
				t.Fatalf("cycle %d: retained %d generations, want %d", cycles, len(entries), wantCount)
			}
			if entries[0].Name != name {
				t.Fatalf("cycle %d: newest generation is %q, want %q", cycles, entries[0].Name, name)
			}
			reopened, err := readProjectGeneration(dir, entries[0].ID)
			if err != nil || !bytes.Equal(reopened, latest) {
				t.Fatalf("cycle %d: newest generation failed checksum/readback: %v", cycles, err)
			}
			files, err := os.ReadDir(filepath.Join(dir, projectGenerationDirectory))
			if err != nil {
				t.Fatalf("cycle %d: inspect generation directory: %v", cycles, err)
			}
			if len(files) != wantCount {
				t.Fatalf("cycle %d: generation directory has %d files, want %d", cycles, len(files), wantCount)
			}
			var bytesOnDisk int64
			for _, file := range files {
				if file.IsDir() || !strings.HasSuffix(file.Name(), ".vibe") {
					t.Fatalf("cycle %d: unexpected generation entry %q", cycles, file.Name())
				}
				info, err := file.Info()
				if err != nil {
					t.Fatalf("cycle %d: stat generation %q: %v", cycles, file.Name(), err)
				}
				bytesOnDisk += info.Size()
			}
			if bytesOnDisk > maxProjectGenerationBytes {
				t.Fatalf("cycle %d: retained generations use %d bytes, above budget %d", cycles, bytesOnDisk, maxProjectGenerationBytes)
			}
		}
	}

	elapsed := time.Since(started)
	if elapsed < soakDuration || cycles < 100 {
		t.Fatalf("soak was too short: elapsed=%s cycles=%d", elapsed, cycles)
	}
	entries, err := listProjectGenerations(dir)
	if err != nil || len(entries) != maxProjectGenerations {
		t.Fatalf("final retention state has %d generations, want %d: %v", len(entries), maxProjectGenerations, err)
	}
	for _, entry := range entries {
		if _, err := readProjectGeneration(dir, entry.ID); err != nil {
			t.Fatalf("final generation %s is not recoverable: %v", entry.ID, err)
		}
	}
	t.Logf("project-generation soak passed: elapsed=%s cycles=%d write_interval=%s retained=%d newest=%s", elapsed.Round(time.Millisecond), cycles, writeEvery, len(entries), entries[0].Name)
}
