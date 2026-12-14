package savegame

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"vibereal.studio/editor/internal/gameidentity"
)

func testStore(t *testing.T) (*Store, string) {
	t.Helper()
	base := t.TempDir()
	s, err := Open(context.Background(), base, sampleMetadata(t).GameID, ScopePlayer)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s, base
}

func setTestUserConfigDir(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "xdg-config"))
	t.Setenv("APPDATA", filepath.Join(home, "appdata"))
}

func TestOpenDefaultCreatesPlatformRootAndSeparatesScopes(t *testing.T) {
	setTestUserConfigDir(t)
	config, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	wantRoot := filepath.Join(config, "Vibereal", "Savegames", "v1")
	root, err := DefaultRoot()
	if err != nil || root != wantRoot || !filepath.IsAbs(root) {
		t.Fatalf("default root %q, want %q: %v", root, wantRoot, err)
	}
	id := sampleMetadata(t).GameID
	player, err := OpenDefault(context.Background(), id, ScopePlayer)
	if err != nil {
		t.Fatal("open default player store:", err)
	}
	if state, err := player.Inspect(context.Background(), "manual-1"); err != nil || state.Status != "empty" {
		player.Close()
		t.Fatalf("new default player slot: %#v %v", state, err)
	}
	stored := storeSave(t, player, "manual-1", "", "default-root")
	requirePayload(t, player, "manual-1", "default-root")
	if !stored.Committed {
		player.Close()
		t.Fatal("default-root slot write was not committed")
	}
	if err := player.Close(); err != nil {
		t.Fatal(err)
	}
	editor, err := OpenDefault(context.Background(), id, ScopeEditor)
	if err != nil {
		t.Fatal("open default editor store:", err)
	}
	defer editor.Close()
	if state, err := editor.Inspect(context.Background(), "manual-1"); err != nil || state.Status != "empty" {
		t.Fatalf("new default editor slot: %#v %v", state, err)
	}
	if _, err := os.Stat(root); err != nil {
		t.Fatal("default root was not created:", err)
	}
}

func TestOpenAtCreatesSelectedApplicationRootWithoutChangingDefault(t *testing.T) {
	setTestUserConfigDir(t)
	gameFolder := t.TempDir()
	base := filepath.Join(gameFolder, "Vibereal Saves")
	id := sampleMetadata(t).GameID
	store, err := OpenAt(context.Background(), base, id, ScopePlayer)
	if err != nil {
		t.Fatal("open selected root:", err)
	}
	if _, err := store.Save(context.Background(), "manual-1", "", sampleMetadata(t), []byte("portable")); err != nil {
		store.Close()
		t.Fatal(err)
	}
	if doc, err := store.Load(context.Background(), "manual-1"); err != nil || string(doc.Checkpoint) != "portable" {
		store.Close()
		t.Fatalf("selected root did not preserve checkpoint: %#v %v", doc, err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	defaultRoot, err := DefaultRoot()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(defaultRoot); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("selected root also touched the historic user-data root: %v", err)
	}

	linked := filepath.Join(gameFolder, "Linked Saves")
	if err := os.Symlink(base, linked); err != nil {
		t.Skipf("symlink creation unavailable: %v", err)
	}
	if _, err := OpenAt(context.Background(), linked, id, ScopePlayer); !errors.Is(err, ErrUnsafePath) {
		t.Fatalf("selected root symlink accepted: %v", err)
	}
}

func TestOpenDefaultHonorsEarlyContextAndArgumentValidation(t *testing.T) {
	setTestUserConfigDir(t)
	root, err := DefaultRoot()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := OpenDefault(ctx, sampleMetadata(t).GameID, ScopePlayer); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled context: %v", err)
	}
	if _, err := OpenDefault(context.Background(), gameidentity.ID{}, ScopePlayer); !errors.Is(err, ErrUnsafePath) {
		t.Fatalf("invalid identity: %v", err)
	}
	if _, err := os.Stat(root); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("invalid open created default root: %v", err)
	}
}

func TestOpenDefaultRejectsLinkedApplicationDirectory(t *testing.T) {
	setTestUserConfigDir(t)
	configRoot, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(configRoot, 0700); err != nil {
		t.Fatal(err)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(home, "linked-save-root")
	if err := os.Mkdir(outside, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(configRoot, "Vibereal")); err != nil {
		t.Skipf("symlink creation is unavailable: %v", err)
	}
	if _, err := OpenDefault(context.Background(), sampleMetadata(t).GameID, ScopePlayer); !errors.Is(err, ErrUnsafePath) {
		t.Fatalf("linked application directory accepted: %v", err)
	}
	if _, err := os.Stat(filepath.Join(outside, "Savegames")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("linked target was modified: %v", err)
	}
}

func storeSave(t *testing.T, s *Store, slot, revision, text string) Commit {
	t.Helper()
	m := sampleMetadata(t)
	m.GameID = s.id
	m.Slot = slot
	m.Label = text
	r, err := s.Save(context.Background(), slot, revision, m, []byte(text))
	if err != nil || !r.Committed || r.State.Status != "valid" {
		t.Fatalf("save %s: %#v %v", text, r, err)
	}
	return r
}
func storeState(t *testing.T, s *Store, slot string) SlotState {
	t.Helper()
	v, err := s.Inspect(context.Background(), slot)
	if err != nil {
		t.Fatal(err)
	}
	return v
}
func requirePayload(t *testing.T, s *Store, slot, text string) {
	t.Helper()
	d, err := s.Load(context.Background(), slot)
	if err != nil || string(d.Checkpoint) != text {
		t.Fatalf("payload %q: %q %v", text, d.Checkpoint, err)
	}
}

func TestStoreCRUDScopeAndReopen(t *testing.T) {
	s, base := testStore(t)
	ctx := context.Background()
	for _, slot := range []string{"manual-1", "manual-2", "manual-3", "auto"} {
		t.Run(slot, func(t *testing.T) {
			if state := storeState(t, s, slot); state.Status != "empty" || state.Revision != "" {
				t.Fatal(state)
			}
			if _, err := s.Load(ctx, slot); !errors.Is(err, ErrEmptySlot) {
				t.Fatal(err)
			}
			a := storeSave(t, s, slot, "", "first")
			b := storeSave(t, s, slot, a.State.Revision, "second")
			if b.State.Previous == nil || b.State.Previous.Revision != a.State.Current.Revision || b.State.Revision == b.State.Current.Revision {
				t.Fatal("index/container revisions or previous generation lost")
			}
			loaded, err := s.LoadAtRevision(ctx, slot, b.State.Revision)
			if err != nil || string(loaded.Checkpoint) != "second" {
				t.Fatal("revision-bound load did not return the displayed container", err)
			}
			if _, err := s.LoadAtRevision(ctx, slot, a.State.Revision); !errors.Is(err, ErrConflict) {
				t.Fatal("revision-bound load accepted a stale displayed index", err)
			}
			if _, err := s.Delete(ctx, slot, a.State.Revision); !errors.Is(err, ErrConflict) {
				t.Fatal("stale delete accepted", err)
			}
			r, err := s.Recover(ctx, slot, b.State.Revision, a.State.Current.Revision)
			if err != nil || !r.Committed {
				t.Fatal(err)
			}
			requirePayload(t, s, slot, "first")
			d, err := s.Delete(ctx, slot, r.State.Revision)
			if err != nil || !d.Committed || d.State.Status != "empty" || d.State.Revision == "" {
				t.Fatalf("tombstone: %#v %v", d, err)
			}
			if _, err = s.Load(ctx, slot); !errors.Is(err, ErrEmptySlot) {
				t.Fatal("deleted slot auto-recovered", err)
			}
			if d.State.Previous == nil {
				t.Fatal("explicit deleted-slot recovery candidate missing")
			}
			r, err = s.Recover(ctx, slot, d.State.Revision, d.State.Previous.Revision)
			if err != nil || !r.Committed {
				t.Fatal(err)
			}
			requirePayload(t, s, slot, "first")
		})
	}
	editor, err := Open(ctx, base, s.id, ScopeEditor)
	if err != nil {
		t.Fatal(err)
	}
	defer editor.Close()
	if state := storeState(t, editor, "manual-1"); state.Status != "empty" {
		t.Fatal("editor/player storage mixed")
	}
	otherID, err := gameidentity.Parse("12345678-1234-4234-8234-123456789abd")
	if err != nil {
		t.Fatal(err)
	}
	other, err := Open(ctx, base, otherID, ScopePlayer)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	if storeState(t, other, "manual-1").Status != "empty" {
		t.Fatal("game IDs mixed")
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Load(ctx, "manual-1"); !errors.Is(err, ErrClosedStore) {
		t.Fatal(err)
	}
	s, err = Open(ctx, base, s.id, ScopePlayer)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	requirePayload(t, s, "manual-1", "first")
	if _, err = os.Stat(filepath.Join(s.root.Name(), ".lock")); err != nil {
		t.Fatal("lock inode must persist", err)
	}
}

func TestStoreValidationAndCAS(t *testing.T) {
	s, base := testStore(t)
	ctx := context.Background()
	m := sampleMetadata(t)
	for _, slot := range []string{"", "../manual-1", "manual-4", "manual-01", "AUTO"} {
		if _, err := s.Inspect(ctx, slot); err == nil {
			t.Fatal("invalid slot", slot)
		}
	}
	for _, scope := range []Scope{"", "../player", "PLAYER"} {
		if opened, err := Open(ctx, base, s.id, scope); err == nil {
			opened.Close()
			t.Fatal("invalid scope", scope)
		}
	}
	if opened, err := Open(ctx, ".", s.id, ScopePlayer); err == nil {
		opened.Close()
		t.Fatal("relative base accepted")
	}
	if opened, err := Open(ctx, base, gameidentity.ID{}, ScopePlayer); err == nil {
		opened.Close()
		t.Fatal("zero ID accepted")
	}
	m.Slot = "auto"
	if _, err := s.Save(ctx, "manual-1", "", m, []byte{1}); !errors.Is(err, ErrInvalidMetadata) {
		t.Fatal("slot metadata mismatch", err)
	}
	m = sampleMetadata(t)
	m.GameID, _ = gameidentity.Parse("12345678-1234-4234-8234-123456789abd")
	if _, err := s.Save(ctx, "manual-1", "", m, []byte{1}); !errors.Is(err, ErrInvalidMetadata) {
		t.Fatal("game metadata mismatch", err)
	}
	second, err := Open(ctx, base, s.id, ScopePlayer)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	start := make(chan struct{})
	results := make(chan error, 2)
	for i, store := range []*Store{s, second} {
		go func(i int, store *Store) {
			<-start
			meta := sampleMetadata(t)
			meta.Label = fmt.Sprint(i)
			_, err := store.Save(ctx, "manual-1", "", meta, []byte{byte(i)})
			results <- err
		}(i, store)
	}
	close(start)
	passed, conflicts := 0, 0
	for range 2 {
		err := <-results
		if err == nil {
			passed++
		} else if errors.Is(err, ErrConflict) {
			conflicts++
		} else {
			t.Fatal(err)
		}
	}
	if passed != 1 || conflicts != 1 {
		t.Fatalf("CAS successes=%d conflicts=%d", passed, conflicts)
	}
	state := storeState(t, s, "manual-1")
	if _, err = s.Save(ctx, "manual-1", "", sampleMetadata(t), []byte{7}); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	if got := storeState(t, s, "manual-1"); !reflect.DeepEqual(got, state) {
		t.Fatal("conflict mutated state")
	}
}

func TestStoreDamagedIndexAndContainerRecovery(t *testing.T) {
	for _, kind := range []string{"truncatedIndex", "duplicateIndex", "currentChecksum", "otherGameContainer"} {
		t.Run(kind, func(t *testing.T) {
			s, _ := testStore(t)
			a := storeSave(t, s, "manual-1", "", "one")
			b := storeSave(t, s, "manual-1", a.State.Revision, "two")
			dir := s.root.Name()
			switch kind {
			case "truncatedIndex":
				if err := os.WriteFile(filepath.Join(dir, indexName("manual-1")), []byte(`{"version":`), 0600); err != nil {
					t.Fatal(err)
				}
			case "duplicateIndex":
				p := filepath.Join(dir, indexName("manual-1"))
				raw, err := os.ReadFile(p)
				if err != nil {
					t.Fatal(err)
				}
				raw = append(raw[:len(raw)-1], []byte(`,"version":1}`)...)
				if err = os.WriteFile(p, raw, 0600); err != nil {
					t.Fatal(err)
				}
			case "currentChecksum":
				p := filepath.Join(dir, generationName("manual-1", b.State.Current.Revision))
				raw, err := os.ReadFile(p)
				if err != nil {
					t.Fatal(err)
				}
				raw[len(raw)-1] ^= 1
				if err = os.WriteFile(p, raw, 0600); err != nil {
					t.Fatal(err)
				}
			case "otherGameContainer":
				m := sampleMetadata(t)
				m.GameID, _ = gameidentity.Parse("12345678-1234-4234-8234-123456789abd")
				raw, err := Encode(m, []byte("foreign"))
				if err != nil {
					t.Fatal(err)
				}
				rev := hashBytes(raw)
				if err = os.WriteFile(filepath.Join(dir, generationName("manual-1", rev)), raw, 0600); err != nil {
					t.Fatal(err)
				}
				index := slotIndex{Version: 1, GameID: s.id, Slot: "manual-1", Current: rev, Previous: a.State.Current.Revision}
				raw, _ = json.Marshal(index)
				if err = os.WriteFile(filepath.Join(dir, indexName("manual-1")), raw, 0600); err != nil {
					t.Fatal(err)
				}
			}
			state := storeState(t, s, "manual-1")
			if state.Status != "corrupt" || state.Previous == nil {
				t.Fatal(state)
			}
			before, err := os.ReadFile(filepath.Join(dir, indexName("manual-1")))
			if err != nil {
				t.Fatal(err)
			}
			if _, err = s.Load(context.Background(), "manual-1"); !errors.Is(err, ErrCorruptSlot) {
				t.Fatal("implicit recovery", err)
			}
			if _, err = s.Save(context.Background(), "manual-1", state.Revision, sampleMetadata(t), []byte("overwrite")); !errors.Is(err, ErrCorruptSlot) {
				t.Fatal("corrupt slot overwritten", err)
			}
			if _, err = s.Recover(context.Background(), "manual-1", state.Revision, strings.Repeat("0", 64)); !errors.Is(err, ErrConflict) {
				t.Fatal(err)
			}
			after, _ := os.ReadFile(filepath.Join(dir, indexName("manual-1")))
			if !bytes.Equal(before, after) {
				t.Fatal("failure changed index")
			}
			r, err := s.Recover(context.Background(), "manual-1", state.Revision, state.Previous.Revision)
			if err != nil || !r.Committed {
				t.Fatal(err)
			}
			requirePayload(t, s, "manual-1", "one")
		})
	}
}

func TestStoreDeleteCorruptIndexesReusesSlot(t *testing.T) {
	for _, mode := range []string{"bothCorrupt", "missingCurrent"} {
		t.Run(mode, func(t *testing.T) {
			s, _ := testStore(t)
			a := storeSave(t, s, "manual-1", "", "one")
			storeSave(t, s, "manual-1", a.State.Revision, "two")
			currentBad, priorBad := []byte(`{"version":broken-current`), []byte(`{"version":broken-prior`)
			current := filepath.Join(s.root.Name(), indexName("manual-1"))
			if mode == "bothCorrupt" {
				if err := os.WriteFile(current, currentBad, 0600); err != nil {
					t.Fatal(err)
				}
			} else if err := os.Remove(current); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(s.root.Name(), priorName("manual-1")), priorBad, 0600); err != nil {
				t.Fatal(err)
			}
			state := storeState(t, s, "manual-1")
			deleted, err := s.Delete(context.Background(), "manual-1", state.Revision)
			if err != nil || !deleted.Committed || deleted.State.Status != "empty" {
				t.Fatal(deleted, err)
			}
			m := sampleMetadata(t)
			saved, err := s.Save(context.Background(), "manual-1", deleted.State.Revision, m, []byte("reused"))
			if err != nil || !saved.Committed {
				t.Fatalf("explicitly deleted slot cannot be reused: %#v %v", saved, err)
			}
			requirePayload(t, s, "manual-1", "reused")
			entries, err := os.ReadDir(s.root.Name())
			if err != nil {
				t.Fatal(err)
			}
			foundCurrent, foundPrior := mode == "missingCurrent", false
			for _, item := range entries {
				if item.IsDir() || !strings.HasPrefix(item.Name(), "manual-1.damaged-index.") {
					continue
				}
				raw, e := os.ReadFile(filepath.Join(s.root.Name(), item.Name()))
				if e != nil {
					t.Fatal(e)
				}
				foundCurrent = foundCurrent || bytes.Equal(raw, currentBad)
				foundPrior = foundPrior || bytes.Equal(raw, priorBad)
			}
			if !foundCurrent || !foundPrior {
				t.Fatal("explicit repair discarded damaged-index evidence")
			}
		})
	}
}

func TestStoreGenerationIOErrorPreserved(t *testing.T) {
	s, _ := testStore(t)
	storeSave(t, s, "manual-1", "", "preserved")
	// The small index consumes two Read calls (data then EOF); fail the first
	// generation read, without changing any on-disk bytes.
	for _, failure := range []error{os.ErrPermission, syscall.EIO} {
		calls := 0
		s.fault = func(phase string) error {
			if phase == "readChunk" {
				calls++
				if calls == 3 {
					return failure
				}
			}
			return nil
		}
		doc, err := s.Load(context.Background(), "manual-1")
		s.fault = nil
		if !errors.Is(err, failure) || errors.Is(err, ErrCorruptSlot) || !reflect.DeepEqual(doc, Document{}) {
			t.Fatalf("generation IO error was reclassified: %v", err)
		}
		requirePayload(t, s, "manual-1", "preserved")
	}
}

func capturedSlot(t *testing.T, s *Store) map[string][]byte {
	t.Helper()
	v := storeState(t, s, "manual-1")
	names := []string{indexName("manual-1")}
	for _, entry := range []*Entry{v.Current, v.Previous} {
		if entry != nil {
			names = append(names, generationName("manual-1", entry.Revision))
		}
	}
	result := map[string][]byte{}
	for _, name := range names {
		raw, err := os.ReadFile(filepath.Join(s.root.Name(), name))
		if err != nil {
			t.Fatal(err)
		}
		result[name] = raw
	}
	return result
}
func unchangedSlot(t *testing.T, s *Store, before map[string][]byte) {
	t.Helper()
	for name, want := range before {
		got, err := os.ReadFile(filepath.Join(s.root.Name(), name))
		if err != nil || !bytes.Equal(got, want) {
			t.Fatal("current/previous original changed", name, err)
		}
	}
}

func TestStorePreCommitFailuresAndRetry(t *testing.T) {
	for _, phase := range []string{"write", "fileSync", "replace", "commit", "directorySync"} {
		t.Run(phase, func(t *testing.T) {
			s, _ := testStore(t)
			a := storeSave(t, s, "manual-1", "", "one")
			b := storeSave(t, s, "manual-1", a.State.Revision, "two")
			before := capturedSlot(t, s)
			failure := errors.New("injected " + phase)
			s.fault = func(at string) error {
				if at == phase {
					return failure
				}
				return nil
			}
			r, err := s.Save(context.Background(), "manual-1", b.State.Revision, sampleMetadata(t), []byte("three"))
			s.fault = nil
			if !errors.Is(err, failure) || r.Committed {
				t.Fatalf("precommit result %#v %v", r, err)
			}
			unchangedSlot(t, s, before)
			requirePayload(t, s, "manual-1", "two")
			storeSave(t, s, "manual-1", b.State.Revision, "retry")
			requirePayload(t, s, "manual-1", "retry")
		})
	}
}

func TestStorePostCommitOutcomes(t *testing.T) {
	for _, mode := range []string{"cancel", "directorySync", "unverifiedRead"} {
		t.Run(mode, func(t *testing.T) {
			s, _ := testStore(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			committed := false
			s.fault = func(at string) error {
				if at == "afterCommit" {
					committed = true
					if mode == "cancel" {
						cancel()
					}
				}
				if committed && (mode == "directorySync" && at == "directorySync" || mode == "unverifiedRead" && at == "readChunk") {
					return errors.New("postcommit fault")
				}
				return nil
			}
			r, err := s.Save(ctx, "manual-1", "", sampleMetadata(t), []byte("committed"))
			s.fault = nil
			if err != nil || !r.Committed || r.State.Revision == "" {
				t.Fatalf("committed mutation reported failure: %#v %v", r, err)
			}
			if mode == "directorySync" && (r.Durable || len(r.Warnings) == 0) {
				t.Fatal("flush failure hidden")
			}
			if mode == "unverifiedRead" && (r.State.Status != "unverified" || len(r.Warnings) == 0) {
				t.Fatal("published save falsely reported empty", r)
			}
			requirePayload(t, s, "manual-1", "committed")
			if _, err = s.Save(context.Background(), "manual-1", "", sampleMetadata(t), []byte("duplicate")); !errors.Is(err, ErrConflict) {
				t.Fatal("retry with old CAS was accepted", err)
			}
		})
	}
}

func TestStoreReadCancellationAndEntryBounds(t *testing.T) {
	s, _ := testStore(t)
	payload := bytes.Repeat([]byte{3}, 256*1024)
	r, err := s.Save(context.Background(), "manual-1", "", sampleMetadata(t), payload)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	chunks := 0
	s.fault = func(phase string) error {
		if phase == "readChunk" {
			chunks++
			if chunks == 4 {
				cancel()
			}
		}
		return nil
	}
	doc, err := s.Load(ctx, "manual-1")
	s.fault = nil
	if !errors.Is(err, context.Canceled) || !reflect.DeepEqual(doc, Document{}) {
		t.Fatal("partial cancelled document", err)
	}
	if storeState(t, s, "manual-1").Revision != r.State.Revision {
		t.Fatal("cancel changed slot")
	}
	for i := 0; i <= MaxStoreEntries; i++ {
		if err = os.WriteFile(filepath.Join(s.root.Name(), fmt.Sprintf("unrecognized-%03d", i)), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = s.Save(context.Background(), "manual-1", r.State.Revision, sampleMetadata(t), []byte{1}); !errors.Is(err, ErrStoreLimit) {
		t.Fatal("directory budget ignored", err)
	}
}

func TestStoreLocalCloseWaitIsCancellable(t *testing.T) {
	s, _ := testStore(t)
	s.mu.Lock()
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	_, err := s.Inspect(ctx, "manual-1")
	cancel()
	s.mu.Unlock()
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("local close lock ignored cancellation", err)
	}
}

func TestStoreGCNormalOrphansAndFailure(t *testing.T) {
	s, _ := testStore(t)
	revision := ""
	for i := 0; i < 24; i++ {
		r := storeSave(t, s, "manual-1", revision, fmt.Sprintf("generation-%d", i))
		revision = r.State.Revision
	}
	files, err := os.ReadDir(s.root.Name())
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, f := range files {
		if strings.HasSuffix(f.Name(), ".save") {
			count++
		}
	}
	if count > 3 {
		t.Fatal("generations grew without bound", count)
	}
	m := sampleMetadata(t)
	raw, err := Encode(m, []byte("uncommitted orphan"))
	if err != nil {
		t.Fatal(err)
	}
	name := generationName("manual-1", hashBytes(raw))
	if err = os.WriteFile(filepath.Join(s.root.Name(), name), raw, 0600); err != nil {
		t.Fatal(err)
	}
	before := capturedSlot(t, s)
	failure := errors.New("delete blocked")
	s.fault = func(phase string) error {
		if phase == "remove" {
			return failure
		}
		return nil
	}
	if r, err := s.Save(context.Background(), "manual-1", revision, m, []byte("fail")); !errors.Is(err, failure) || r.Committed {
		t.Fatal("cleanup failure ignored", r, err)
	}
	s.fault = nil
	unchangedSlot(t, s, before)
	storeSave(t, s, "manual-1", revision, "after cleanup")
	if _, err = os.Stat(filepath.Join(s.root.Name(), name)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("orphan remained", err)
	}
}

func TestStoreCorruptOrphanBudgetAndStrictIndex(t *testing.T) {
	t.Run("corruptOrphansArePreservedAndBounded", func(t *testing.T) {
		s, _ := testStore(t)
		r := storeSave(t, s, "manual-1", "", "current")
		for i := 0; i < MaxGenerationFiles; i++ {
			revision := fmt.Sprintf("%064x", i)
			if err := os.WriteFile(filepath.Join(s.root.Name(), generationName("manual-1", revision)), []byte("damaged original"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		before := capturedSlot(t, s)
		if result, err := s.Save(context.Background(), "manual-1", r.State.Revision, sampleMetadata(t), []byte("blocked")); !errors.Is(err, ErrStoreLimit) || result.Committed {
			t.Fatal(result, err)
		}
		unchangedSlot(t, s, before)
		for i := 0; i < MaxGenerationFiles; i++ {
			value, err := os.ReadFile(filepath.Join(s.root.Name(), generationName("manual-1", fmt.Sprintf("%064x", i))))
			if err != nil || string(value) != "damaged original" {
				t.Fatal("corrupt orphan silently deleted", err)
			}
		}
	})
	t.Run("indexValidation", func(t *testing.T) {
		s, _ := testStore(t)
		index := slotIndex{Version: 1, GameID: s.id, Slot: "manual-1", Current: strings.Repeat("a", 64)}
		raw, err := json.Marshal(index)
		if err != nil {
			t.Fatal(err)
		}
		cases := map[string][]byte{
			"unknown":            changeJSON(t, raw, "extra", "1"),
			"nullIdentity":       changeJSON(t, raw, "gameId", "null"),
			"missingDeleted":     changeJSON(t, raw, "deleted", ""),
			"case":               changeJSON(t, raw, "Version", "1"),
			"path":               changeJSON(t, raw, "current", `"../../outside"`),
			"sameGeneration":     changeJSON(t, raw, "previous", `"`+strings.Repeat("a", 64)+`"`),
			"deletedWithCurrent": changeJSON(t, raw, "deleted", "true"),
			"future":             changeJSON(t, raw, "version", "2"),
			"wrongSlot":          changeJSON(t, raw, "slot", `"auto"`),
		}
		for name, value := range cases {
			t.Run(name, func(t *testing.T) {
				if _, err := s.decodeIndex(value, "manual-1"); !errors.Is(err, ErrCorruptSlot) {
					t.Fatal(err)
				}
			})
		}
	})
}

func TestStoreUnsafeSizeAndExplicitCancellation(t *testing.T) {
	for _, kind := range []string{"oversizedIndex", "oversizedContainer", "directoryAsIndex"} {
		t.Run(kind, func(t *testing.T) {
			s, _ := testStore(t)
			r := storeSave(t, s, "manual-1", "", "original")
			path := filepath.Join(s.root.Name(), indexName("manual-1"))
			size := int64(maxIndexBytes + 1)
			if kind == "oversizedContainer" {
				path = filepath.Join(s.root.Name(), generationName("manual-1", r.State.Current.Revision))
				size = MaxFileBytes + 1
			}
			if kind == "directoryAsIndex" {
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(path, 0700); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := os.Truncate(path, size); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := s.Load(context.Background(), "manual-1"); !errors.Is(err, ErrUnsafePath) {
				t.Fatal("unsafe storage file accepted", err)
			}
		})
	}
	s, base := testStore(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Open(ctx, base, s.id, ScopePlayer); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := s.Save(ctx, "manual-1", "", sampleMetadata(t), []byte{1}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := s.Delete(ctx, "manual-1", ""); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := s.Inspect(nil, "manual-1"); err == nil {
		t.Fatal("nil context accepted")
	}
	if storeState(t, s, "manual-1").Status != "empty" {
		t.Fatal("cancel created a slot")
	}
}

func TestStoreSymlinkAndHardlinkRejection(t *testing.T) {
	for _, kind := range []string{"base", "scope", "game", "lock", "index", "container", "hardlink"} {
		t.Run(kind, func(t *testing.T) {
			s, base := testStore(t)
			r := storeSave(t, s, "manual-1", "", "kept")
			dir := s.root.Name()
			ctx := context.Background()
			sentinel := filepath.Join(t.TempDir(), "sentinel")
			if err := os.WriteFile(sentinel, []byte("do not modify"), 0600); err != nil {
				t.Fatal(err)
			}
			if kind == "base" || kind == "scope" || kind == "game" {
				s.Close()
				path := base
				if kind == "scope" {
					path = filepath.Join(base, string(ScopePlayer))
				}
				if kind == "game" {
					path = dir
				}
				moved := path + "-original"
				if err := os.Rename(path, moved); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(moved, path); err != nil {
					if unavailableLink(err) {
						t.Skipf("Windows symlink permission/support unavailable: %v", err)
					}
					t.Fatal(err)
				}
				opened, err := Open(ctx, base, s.id, ScopePlayer)
				if err == nil {
					opened.Close()
					t.Fatal("directory symlink accepted")
				}
				return
			}
			name := indexName("manual-1")
			if kind == "lock" {
				name = ".lock"
			}
			if kind == "container" || kind == "hardlink" {
				name = generationName("manual-1", r.State.Current.Revision)
			}
			path := filepath.Join(dir, name)
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			var err error
			if kind == "hardlink" {
				err = os.Link(sentinel, path)
			} else {
				err = os.Symlink(sentinel, path)
			}
			if err != nil {
				if unavailableLink(err) {
					t.Skipf("Windows %s permission/support unavailable: %v", kind, err)
				}
				t.Fatal(err)
			}
			if _, err = s.Load(ctx, "manual-1"); !errors.Is(err, ErrUnsafePath) {
				t.Fatal("unsafe leaf accepted", kind, err)
			}
			raw, err := os.ReadFile(sentinel)
			if err != nil || string(raw) != "do not modify" {
				t.Fatal("outside original changed", err)
			}
		})
	}
}

func unavailableLink(err error) bool {
	if runtime.GOOS != "windows" {
		return false
	}
	var link *os.LinkError
	var code syscall.Errno
	return errors.As(err, &link) && errors.As(link.Err, &code) && (code == 5 || code == 50 || code == 1314 || code == 1)
}

// The child only runs in this test binary; no product flag/environment bypass.
func TestStoreProcessHelper(t *testing.T) {
	mode := os.Getenv("VIBEREAL_STORE_HELPER")
	if mode == "" {
		return
	}
	s, err := Open(context.Background(), os.Getenv("VIBEREAL_STORE_BASE"), sampleMetadata(t).GameID, ScopePlayer)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	block := func() { fmt.Fprintln(os.Stdout, "LOCKED"); var b [1]byte; _, _ = os.Stdin.Read(b[:]) }
	if mode == "lock" {
		unlock, err := s.begin(context.Background(), "manual-1")
		if err != nil {
			t.Fatal(err)
		}
		defer unlock()
		block()
		return
	}
	state := storeState(t, s, "manual-1")
	s.fault = func(phase string) error {
		if mode == phase {
			block()
		}
		return nil
	}
	if _, err = s.Save(context.Background(), "manual-1", state.Revision, sampleMetadata(t), []byte("child committed")); err != nil {
		t.Fatal(err)
	}
}

func startStoreChild(t *testing.T, base, mode string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestStoreProcessHelper$", "-test.timeout=15s")
	cmd.Env = append(os.Environ(), "VIBEREAL_STORE_HELPER="+mode, "VIBEREAL_STORE_BASE="+base)
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); in.Close(); cmd.Wait() })
	ready := make(chan error, 1)
	go func() {
		line, e := bufio.NewReader(out).ReadString('\n')
		if e == nil && line != "LOCKED\n" {
			e = fmt.Errorf("unexpected helper output %q", line)
		}
		ready <- e
	}()
	select {
	case err = <-ready:
		if err != nil {
			t.Fatalf("child not ready: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("child lock deadline")
	}
	return cmd
}

func TestStoreProcessLockCancellationAndCrash(t *testing.T) {
	s, base := testStore(t)
	storeSave(t, s, "manual-1", "", "parent original")
	child := startStoreChild(t, base, "lock")
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := s.Inspect(ctx, "manual-1"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("cross-process lock not respected", err)
	}
	if err := child.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = child.Wait()
	requirePayload(t, s, "manual-1", "parent original")
	for _, phase := range []string{"commit", "afterCommit"} {
		t.Run(phase, func(t *testing.T) {
			before := storeState(t, s, "manual-1")
			child := startStoreChild(t, base, phase)
			if err := child.Process.Kill(); err != nil {
				t.Fatal(err)
			}
			_ = child.Wait()
			if phase == "commit" {
				requirePayload(t, s, "manual-1", "parent original")
				if storeState(t, s, "manual-1").Revision != before.Revision {
					t.Fatal("precommit crash changed index")
				}
			} else {
				requirePayload(t, s, "manual-1", "child committed")
			}
		})
	}
}
