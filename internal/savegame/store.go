package savegame

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"vibereal.studio/editor/internal/gameidentity"
)

type Scope string

const (
	ScopeEditor        Scope = "editor"
	ScopePlayer        Scope = "player"
	MaxGenerationFiles       = 16
	MaxDamagedIndexes        = 8
	MaxStoreEntries          = 256
	maxIndexBytes            = 2048
)

var (
	ErrConflict    = errors.New("save slot changed")
	ErrCorruptSlot = errors.New("save slot is corrupt; explicit recovery or deletion is required")
	ErrEmptySlot   = errors.New("save slot is empty")
	ErrUnsafePath  = errors.New("unsafe save store path or file")
	ErrStoreLimit  = errors.New("save store cleanup or entry limit")
	ErrClosedStore = errors.New("save store is closed")
)

// Entry describes a validated container, not playback compatibility. Revision
// here is the container SHA, unlike SlotState.Revision (the index SHA).
type Entry struct {
	Metadata Metadata
	Revision string
}

type SlotState struct {
	Status   string // empty, valid, corrupt; unverified only after committed re-read failure
	Revision string // Exact index bytes SHA; absent index is "". CAS token.
	Current  *Entry
	Previous *Entry // Explicit recovery candidate only; never loaded implicitly.
	Problems []string
}

// Commit distinguishes the irreversible visibility boundary from durability.
// After Committed becomes true, cancellation, directory flush and cleanup
// errors are Warnings, not a retryable failed mutation. Durable only reports a
// successful OS directory flush, not a guarantee against hardware/power loss.
type Commit struct {
	Committed bool
	Durable   bool
	State     SlotState
	Warnings  []string
}

// Store holds directory handles, not an engine or checkpoint validator. All
// operations serialize through a persistent OS lock file. Cooperating processes
// must use this protocol. os.Root confines access but allows internal links;
// additional leaf/handle checks reject observed links/reparse points. This is
// not protection against an adversary with the same account replacing entries
// at arbitrary instants, bind mounts, or unsupported network FS semantics.
type Store struct {
	mu          sync.RWMutex
	root        *os.Root
	id          gameidentity.ID
	scope       Scope
	pathDurable bool
	// Only tests in this package can inject faults. No public bypass or hook.
	fault func(string) error
}

type slotIndex struct {
	Version  int             `json:"version"`
	GameID   gameidentity.ID `json:"gameId"`
	Slot     string          `json:"slot"`
	Deleted  bool            `json:"deleted"`
	Current  string          `json:"current"`
	Previous string          `json:"previous"`
}

type slotView struct {
	state    SlotState
	index    *slotIndex
	indexRaw []byte
	prior    *slotIndex
	priorRaw []byte
	current  *Document
	previous *Document
}

// Open requires an existing absolute base directory supplied by the host.
// Only editor/player and canonical game ID components are created (0700).
// Context is checked between filesystem calls; a blocked kernel call itself
// cannot be interrupted by context. Close waits for in-flight operations.
func Open(ctx context.Context, base string, id gameidentity.ID, scope Scope) (*Store, error) {
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	if !filepath.IsAbs(base) || filepath.Clean(base) != base || id.Validate() != nil || (scope != ScopeEditor && scope != ScopePlayer) {
		return nil, ErrUnsafePath
	}
	before, err := os.Lstat(base)
	if err != nil {
		return nil, err
	}
	if !safeMode(before, true) {
		return nil, ErrUnsafePath
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return nil, err
	}
	defer func() {
		if root != nil {
			root.Close()
		}
	}()
	opened, err := root.Stat(".")
	if err != nil || !os.SameFile(before, opened) {
		return nil, ErrUnsafePath
	}
	f, err := root.Open(".")
	if err != nil {
		return nil, err
	}
	err = checkHandle(f, true)
	f.Close()
	if err != nil {
		return nil, err
	}
	after, err := os.Lstat(base)
	if err != nil || !safeMode(after, true) || !os.SameFile(before, after) {
		return nil, ErrUnsafePath
	}
	text, _ := id.String()
	pathDurable := true
	for _, name := range []string{string(scope), text} {
		if err = contextError(ctx); err != nil {
			return nil, err
		}
		if err = root.Mkdir(name, 0700); err != nil && !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
		parent, syncErr := root.Open(".")
		if syncErr != nil {
			return nil, syncErr
		}
		syncErr = syncDirectory(parent)
		parent.Close()
		if errors.Is(syncErr, errDirectorySyncUnavailable) {
			pathDurable = false
		} else if syncErr != nil {
			return nil, syncErr
		}
		next, openErr := openDirectory(root, name)
		if openErr != nil {
			return nil, openErr
		}
		root.Close()
		root = next
	}
	if err = contextError(ctx); err != nil {
		return nil, err
	}
	store := &Store{root: root, id: id, scope: scope, pathDurable: pathDurable}
	root = nil
	return store, nil
}

// DefaultRoot resolves the shared host-owned save store location. Editor and
// player data remain isolated beneath separate scope components.
func DefaultRoot() (string, error) {
	base, err := userConfigDirectory()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "Vibereal", "Savegames", "v1"), nil
}

func userConfigDirectory() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(base) {
		return "", ErrUnsafePath
	}
	return filepath.Clean(base), nil
}

// OpenDefault creates the platform's application data directory before opening
// the store. Open still performs its normal path/handle validation afterward.
func OpenDefault(ctx context.Context, id gameidentity.ID, scope Scope) (*Store, error) {
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	if id.Validate() != nil || (scope != ScopeEditor && scope != ScopePlayer) {
		return nil, ErrUnsafePath
	}
	configRoot, err := userConfigDirectory()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(configRoot, 0700); err != nil {
		return nil, err
	}
	if err := verifyDefaultDirectory(configRoot); err != nil {
		return nil, err
	}
	return OpenAt(ctx, filepath.Join(configRoot, "Vibereal"), id, scope)
}

// OpenAt creates a save store beneath a caller-selected, absolute application
// directory. The caller chooses only a trusted root; game IDs and scopes stay
// constrained below Savegames/v1 and Open applies the normal handle checks.
func OpenAt(ctx context.Context, base string, id gameidentity.ID, scope Scope) (*Store, error) {
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	if !filepath.IsAbs(base) || filepath.Clean(base) != base || id.Validate() != nil || (scope != ScopeEditor && scope != ScopePlayer) {
		return nil, ErrUnsafePath
	}
	if err := os.Mkdir(base, 0700); err != nil && !errors.Is(err, fs.ErrExist) {
		return nil, err
	}
	if err := verifyDefaultDirectory(base); err != nil {
		return nil, err
	}
	root := base
	for _, component := range []string{"Savegames", "v1"} {
		root = filepath.Join(root, component)
		if err := os.Mkdir(root, 0700); err != nil && !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
		if err := verifyDefaultDirectory(root); err != nil {
			return nil, err
		}
	}
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	return Open(ctx, root, id, scope)
}

func verifyDefaultDirectory(path string) error {
	before, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !safeMode(before, true) {
		return ErrUnsafePath
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	opened, statErr := file.Stat()
	handleErr := checkHandle(file, true)
	closeErr := file.Close()
	if statErr != nil {
		return statErr
	}
	if handleErr != nil {
		return handleErr
	}
	if closeErr != nil {
		return closeErr
	}
	if !os.SameFile(before, opened) {
		return ErrUnsafePath
	}
	after, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !safeMode(after, true) || !os.SameFile(before, after) {
		return ErrUnsafePath
	}
	return nil
}

func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.root == nil {
		return nil
	}
	err := s.root.Close()
	s.root = nil
	return err
}

func (s *Store) Inspect(ctx context.Context, slot string) (SlotState, error) {
	unlock, err := s.begin(ctx, slot)
	if err != nil {
		return SlotState{}, err
	}
	defer unlock()
	v, err := s.inspect(ctx, slot)
	return v.state, err
}

func (s *Store) Load(ctx context.Context, slot string) (Document, error) {
	return s.load(ctx, slot, "", false)
}

// LoadAtRevision reads the document only while the displayed slot index still
// has the caller's revision. This binds a restore request to the snapshot the
// user selected instead of allowing an intervening process to change the slot.
func (s *Store) LoadAtRevision(ctx context.Context, slot, expectedRevision string) (Document, error) {
	if !validRevision(expectedRevision, false) {
		return Document{}, ErrConflict
	}
	return s.load(ctx, slot, expectedRevision, true)
}

func (s *Store) load(ctx context.Context, slot, expectedRevision string, compare bool) (Document, error) {
	unlock, err := s.begin(ctx, slot)
	if err != nil {
		return Document{}, err
	}
	defer unlock()
	v, err := s.inspect(ctx, slot)
	if err != nil {
		return Document{}, err
	}
	if compare && v.state.Revision != expectedRevision {
		return Document{}, ErrConflict
	}
	if v.state.Status == "empty" {
		return Document{}, ErrEmptySlot
	}
	if v.current == nil {
		return Document{}, ErrCorruptSlot
	}
	return *v.current, nil
}

func (s *Store) Save(ctx context.Context, slot, expectedRevision string, metadata Metadata, checkpoint []byte) (Commit, error) {
	if err := contextError(ctx); err != nil {
		return Commit{}, err
	}
	if !validRevision(expectedRevision, true) || metadata.GameID != s.id || metadata.Slot != slot {
		return Commit{}, ErrInvalidMetadata
	}
	// Freeze caller-owned data before waiting for the process lock.
	raw, err := Encode(metadata, checkpoint)
	if err != nil {
		return Commit{}, err
	}
	document, err := Decode(raw)
	if err != nil {
		return Commit{}, err
	}
	unlock, err := s.begin(ctx, slot)
	if err != nil {
		return Commit{}, err
	}
	defer unlock()
	v, err := s.inspect(ctx, slot)
	if err != nil {
		return Commit{}, err
	}
	if v.state.Revision != expectedRevision {
		return Commit{}, ErrConflict
	}
	if v.state.Status == "corrupt" {
		return Commit{}, ErrCorruptSlot
	}
	if err = s.cleanup(ctx, slot, v); err != nil {
		return Commit{}, err
	}
	if err = s.ensureGeneration(ctx, slot, document.Revision, raw); err != nil {
		return Commit{}, err
	}
	next := slotIndex{Version: 1, GameID: s.id, Slot: slot, Current: document.Revision}
	if v.current != nil && v.current.Revision != document.Revision {
		next.Previous = v.current.Revision
	} else if v.index != nil {
		next.Previous = v.index.Previous
	}
	return s.commit(ctx, slot, v, next)
}

// Recover requires the exact displayed index and recovery-container revisions.
// A damaged index uses only its saved previous index, never a directory guess.
func (s *Store) Recover(ctx context.Context, slot, expectedRevision, backupRevision string) (Commit, error) {
	if !validRevision(expectedRevision, true) || !validRevision(backupRevision, false) {
		return Commit{}, ErrConflict
	}
	unlock, err := s.begin(ctx, slot)
	if err != nil {
		return Commit{}, err
	}
	defer unlock()
	v, err := s.inspect(ctx, slot)
	if err != nil {
		return Commit{}, err
	}
	if v.state.Revision != expectedRevision {
		return Commit{}, ErrConflict
	}
	if v.previous == nil || v.previous.Revision != backupRevision {
		return Commit{}, ErrConflict
	}
	next := slotIndex{Version: 1, GameID: s.id, Slot: slot, Current: backupRevision}
	if v.current != nil && v.current.Revision != backupRevision {
		next.Previous = v.current.Revision
	}
	return s.commit(ctx, slot, v, next)
}

// Delete commits a tombstone. Load will never auto-recover a deleted slot.
// The previous index is retained for an explicit, revision-checked recovery.
func (s *Store) Delete(ctx context.Context, slot, expectedRevision string) (Commit, error) {
	if !validRevision(expectedRevision, true) {
		return Commit{}, ErrConflict
	}
	unlock, err := s.begin(ctx, slot)
	if err != nil {
		return Commit{}, err
	}
	defer unlock()
	v, err := s.inspect(ctx, slot)
	if err != nil {
		return Commit{}, err
	}
	if v.state.Revision != expectedRevision {
		return Commit{}, ErrConflict
	}
	return s.commit(ctx, slot, v, slotIndex{Version: 1, GameID: s.id, Slot: slot, Deleted: true})
}

func (s *Store) begin(ctx context.Context, slot string) (func(), error) {
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	if !validSlot(slot) {
		return nil, ErrInvalidMetadata
	}
	// A pending Close owns the writer side; waiting for it must remain
	// cancellable just like waiting for the cross-process file lock.
	for !s.mu.TryRLock() {
		timer := time.NewTimer(10 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
	if s.root == nil {
		s.mu.RUnlock()
		return nil, ErrClosedStore
	}
	file, err := s.openLock()
	if err != nil {
		s.mu.RUnlock()
		return nil, err
	}
	for {
		if err = contextError(ctx); err != nil {
			file.Close()
			s.mu.RUnlock()
			return nil, err
		}
		locked, lockErr := tryLock(file)
		if lockErr != nil {
			file.Close()
			s.mu.RUnlock()
			return nil, lockErr
		}
		if locked {
			break
		}
		timer := time.NewTimer(10 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			file.Close()
			s.mu.RUnlock()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
	if err = verifyLeaf(s.root, ".lock", file, false); err != nil {
		unlockFile(file)
		file.Close()
		s.mu.RUnlock()
		return nil, err
	}
	return func() { unlockFile(file); file.Close(); s.mu.RUnlock() }, nil
}

func (s *Store) openLock() (*os.File, error) {
	f, err := s.root.OpenFile(".lock", os.O_RDWR|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(err, fs.ErrExist) {
		return openRegular(s.root, ".lock", os.O_RDWR)
	}
	if err != nil {
		return nil, err
	}
	if err = verifyLeaf(s.root, ".lock", f, false); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

func (s *Store) inspect(ctx context.Context, slot string) (slotView, error) {
	v := slotView{state: SlotState{Status: "empty"}}
	raw, err := s.readFile(ctx, indexName(slot), maxIndexBytes)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return v, err
	}
	if err == nil {
		v.indexRaw = raw
		v.state.Revision = hashBytes(raw)
		index, decodeErr := s.decodeIndex(raw, slot)
		if decodeErr != nil {
			v.state.Status = "corrupt"
			v.state.Problems = append(v.state.Problems, "index")
		} else {
			v.index = &index
		}
	}
	priorRaw, priorErr := s.readFile(ctx, priorName(slot), maxIndexBytes)
	if priorErr == nil {
		v.priorRaw = priorRaw
		index, e := s.decodeIndex(priorRaw, slot)
		if e == nil {
			v.prior = &index
		} else {
			v.state.Problems = append(v.state.Problems, "previous index")
		}
	} else if !errors.Is(priorErr, fs.ErrNotExist) {
		return v, priorErr
	}
	if v.index != nil && !v.index.Deleted {
		v.state.Status = "corrupt"
		doc, e := s.readGeneration(ctx, slot, v.index.Current)
		if e == nil {
			v.current = &doc
			v.state.Current = entry(doc)
			v.state.Status = "valid"
		} else if !corruptionRead(e) {
			return v, e
		} else {
			v.state.Problems = append(v.state.Problems, "current container")
		}
	}
	var backups []string
	if v.index != nil && !v.index.Deleted {
		backups = []string{v.index.Previous}
	} else if v.prior != nil && !v.prior.Deleted {
		backups = []string{v.prior.Current, v.prior.Previous}
	}
	for _, backup := range backups {
		if backup == "" {
			continue
		}
		doc, e := s.readGeneration(ctx, slot, backup)
		if e == nil {
			v.previous = &doc
			v.state.Previous = entry(doc)
			break
		} else if !corruptionRead(e) {
			return v, e
		} else {
			v.state.Problems = append(v.state.Problems, "previous container")
		}
	}
	return v, nil
}

func corruptionRead(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, ErrInvalidContainer) || errors.Is(err, ErrInvalidMetadata) || errors.Is(err, ErrChecksum) || errors.Is(err, ErrCorruptSlot)
}
func entry(d Document) *Entry { return &Entry{Metadata: d.Metadata, Revision: d.Revision} }
func (s *Store) readGeneration(ctx context.Context, slot, revision string) (Document, error) {
	raw, err := s.readFile(ctx, generationName(slot, revision), MaxFileBytes)
	if err != nil {
		return Document{}, err
	}
	d, err := Decode(raw)
	if err != nil {
		return Document{}, err
	}
	if d.Revision != revision || d.Metadata.GameID != s.id || d.Metadata.Slot != slot {
		return Document{}, ErrCorruptSlot
	}
	return d, nil
}

func (s *Store) commit(ctx context.Context, slot string, old slotView, next slotIndex) (Commit, error) {
	raw, err := json.Marshal(next)
	if err != nil {
		return Commit{}, err
	}
	// Explicit recovery/deletion may repair unusable records, but preserves their
	// exact original bytes in a bounded evidence namespace before replacement.
	{
		if old.index == nil && old.state.Revision != "" {
			if err = s.archiveDamagedIndex(ctx, slot, old.indexRaw); err != nil {
				return Commit{}, err
			}
		}
		if old.prior == nil && old.priorRaw != nil {
			if err = s.archiveDamagedIndex(ctx, slot, old.priorRaw); err != nil {
				return Commit{}, err
			}
			if next.Deleted && (old.index == nil || old.index.Deleted) {
				if err = s.replace(ctx, priorName(slot), raw, false); err != nil {
					return Commit{}, err
				}
				if err = s.flushDirectory(); err != nil && !errors.Is(err, errDirectorySyncUnavailable) {
					return Commit{}, err
				}
			}
		}
	}
	// Publish only a validated previous index. Never replace it with damage.
	if old.index != nil && !old.index.Deleted {
		if err = s.replace(ctx, priorName(slot), old.indexRaw, false); err != nil {
			return Commit{}, err
		}
		if err = s.flushDirectory(); err != nil && !errors.Is(err, errDirectorySyncUnavailable) {
			return Commit{}, err
		}
	}
	if err = s.replace(ctx, indexName(slot), raw, true); err != nil {
		return Commit{}, err
	}
	result := Commit{Committed: true, State: SlotState{Revision: hashBytes(raw), Status: "unverified"}}
	// No context check after the rename: the visible mutation has committed.
	if err = s.flushDirectory(); err != nil {
		result.Warnings = append(result.Warnings, "directory flush: "+err.Error())
	} else {
		result.Durable = true
	}
	if !s.pathDurable {
		result.Durable = false
		result.Warnings = append(result.Warnings, "namespace directory flush was unavailable")
	}
	view, e := s.inspect(context.Background(), slot)
	if e != nil {
		result.Warnings = append(result.Warnings, "committed slot inspection: "+e.Error())
	} else {
		result.State = view.state
		if e = s.cleanup(context.Background(), slot, view); e != nil {
			result.Warnings = append(result.Warnings, "cleanup: "+e.Error())
		}
	}
	return result, nil
}

func (s *Store) archiveDamagedIndex(ctx context.Context, slot string, raw []byte) error {
	name := slot + ".damaged-index." + hashBytes(raw)
	if existing, err := s.readFile(ctx, name, maxIndexBytes); err == nil {
		if !bytes.Equal(existing, raw) {
			return ErrCorruptSlot
		}
		return nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	f, err := s.root.Open(".")
	if err != nil {
		return err
	}
	names, readErr := f.Readdirnames(MaxStoreEntries + 1)
	f.Close()
	if readErr != nil && readErr != io.EOF {
		return readErr
	}
	if len(names) > MaxStoreEntries {
		return ErrStoreLimit
	}
	count := 0
	for _, item := range names {
		if strings.HasPrefix(item, slot+".damaged-index.") {
			count++
		}
	}
	if count >= MaxDamagedIndexes {
		return ErrStoreLimit
	}
	if err = s.replace(ctx, name, raw, false); err != nil {
		return err
	}
	if err = s.flushDirectory(); err != nil && !errors.Is(err, errDirectorySyncUnavailable) {
		return err
	}
	return nil
}

func (s *Store) ensureGeneration(ctx context.Context, slot, revision string, raw []byte) error {
	name := generationName(slot, revision)
	if existing, err := s.readFile(ctx, name, MaxFileBytes); err == nil {
		if !bytes.Equal(existing, raw) {
			return ErrCorruptSlot
		}
		return nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return s.replace(ctx, name, raw, false)
}

func (s *Store) replace(ctx context.Context, name string, raw []byte, commit bool) error {
	if err := contextError(ctx); err != nil {
		return err
	}
	var token [16]byte
	if _, err := rand.Read(token[:]); err != nil {
		return err
	}
	temp := ".tmp-" + hex.EncodeToString(token[:])
	f, err := s.root.OpenFile(temp, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer func() { f.Close(); s.root.Remove(temp) }()
	if err = verifyLeaf(s.root, temp, f, false); err != nil {
		return err
	}
	for at := 0; at < len(raw); {
		if err = contextError(ctx); err != nil {
			return err
		}
		if err = s.inject("write"); err != nil {
			return err
		}
		end := min(at+32*1024, len(raw))
		n, e := f.Write(raw[at:end])
		at += n
		if e != nil {
			return e
		}
		if n == 0 {
			return io.ErrShortWrite
		}
	}
	if err = s.inject("fileSync"); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if _, err = f.Seek(0, 0); err != nil {
		return err
	}
	check, err := io.ReadAll(&contextReader{ctx: ctx, reader: io.LimitReader(f, int64(len(raw))+1), fault: s.fault})
	if err != nil {
		return err
	}
	if !bytes.Equal(check, raw) {
		return ErrCorruptSlot
	}
	if err = verifyLeaf(s.root, temp, f, false); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if info, e := s.root.Lstat(name); e == nil {
		if !safeMode(info, false) {
			return ErrUnsafePath
		}
		existing, e := openRegular(s.root, name, os.O_RDONLY)
		if e != nil {
			return e
		}
		existing.Close()
	} else if !errors.Is(e, fs.ErrNotExist) {
		return e
	}
	phase := "replace"
	if commit {
		phase = "commit"
	}
	if err = s.inject(phase); err != nil {
		return err
	}
	if err = contextError(ctx); err != nil {
		return err
	}
	if err = s.root.Rename(temp, name); err != nil {
		return err
	}
	if commit {
		_ = s.inject("afterCommit")
	}
	return nil
}

func (s *Store) readFile(ctx context.Context, name string, limit int) ([]byte, error) {
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	f, err := openRegular(s.root, name, os.O_RDONLY)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if info.Size() < 0 || info.Size() > int64(limit) {
		return nil, ErrUnsafePath
	}
	raw, err := io.ReadAll(&contextReader{ctx: ctx, reader: io.LimitReader(f, int64(limit)+1), fault: s.fault})
	if err != nil {
		return nil, err
	}
	if len(raw) > limit {
		return nil, ErrUnsafePath
	}
	if err = verifyLeaf(s.root, name, f, false); err != nil {
		return nil, err
	}
	return raw, nil
}

type contextReader struct {
	ctx    context.Context
	reader io.Reader
	fault  func(string) error
}

func (r *contextReader) Read(p []byte) (int, error) {
	if err := contextError(r.ctx); err != nil {
		return 0, err
	}
	if r.fault != nil {
		if err := r.fault("readChunk"); err != nil {
			return 0, err
		}
	}
	if err := contextError(r.ctx); err != nil {
		return 0, err
	}
	return r.reader.Read(p[:min(len(p), 32*1024)])
}
func (s *Store) inject(phase string) error {
	if s.fault != nil {
		return s.fault(phase)
	}
	return nil
}
func (s *Store) flushDirectory() error {
	if err := s.inject("directorySync"); err != nil {
		return err
	}
	f, err := s.root.Open(".")
	if err != nil {
		return err
	}
	defer f.Close()
	if err = checkHandle(f, true); err != nil {
		return err
	}
	return syncDirectory(f)
}

func (s *Store) cleanup(ctx context.Context, slot string, view slotView) error {
	// An invalid index may be the only evidence linking generations. Do not
	// guess or collect them until the caller explicitly recovers/deletes it.
	if view.state.Status == "corrupt" {
		return ErrCorruptSlot
	}
	for _, problem := range view.state.Problems {
		if problem == "previous index" {
			return ErrCorruptSlot
		}
	}
	keep := map[string]bool{}
	for _, index := range []*slotIndex{view.index, view.prior} {
		if index != nil {
			for _, rev := range []string{index.Current, index.Previous} {
				if rev != "" {
					keep[generationName(slot, rev)] = true
				}
			}
		}
	}
	f, err := s.root.Open(".")
	if err != nil {
		return err
	}
	names, readErr := f.Readdirnames(MaxStoreEntries + 1)
	f.Close()
	if readErr != nil && readErr != io.EOF {
		return readErr
	}
	if len(names) > MaxStoreEntries {
		return ErrStoreLimit
	}
	count := 0
	for _, name := range names {
		if err = contextError(ctx); err != nil {
			return err
		}
		if strings.HasPrefix(name, ".tmp-") && len(name) == 37 && validHex(name[5:]) {
			file, e := openRegular(s.root, name, os.O_RDONLY)
			if e != nil {
				return e
			}
			file.Close()
			if e = s.inject("remove"); e != nil {
				return e
			}
			if e = s.root.Remove(name); e != nil {
				return e
			}
			continue
		}
		prefix := slot + "."
		if !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, ".save") {
			continue
		}
		revision := strings.TrimSuffix(strings.TrimPrefix(name, prefix), ".save")
		if !validRevision(revision, false) {
			continue
		}
		count++
		if keep[name] {
			continue
		}
		if _, e := s.readGeneration(ctx, slot, revision); e != nil {
			if !corruptionRead(e) {
				return e
			}
			continue
		}
		if e := s.inject("remove"); e != nil {
			return e
		}
		if e := s.root.Remove(name); e != nil {
			return e
		}
		count--
	}
	if count >= MaxGenerationFiles {
		return ErrStoreLimit
	}
	return nil
}

func (s *Store) decodeIndex(raw []byte, slot string) (slotIndex, error) {
	var value slotIndex
	if len(raw) > maxIndexBytes || !utf8.Valid(raw) || !json.Valid(raw) || !validUnicodeEscapes(raw) {
		return value, ErrCorruptSlot
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return value, ErrCorruptSlot
	}
	fields := map[string]bool{"version": false, "gameId": false, "slot": false, "deleted": false, "current": false, "previous": false}
	for d.More() {
		key, e := d.Token()
		name, ok := key.(string)
		seen, exists := fields[name]
		if e != nil || !ok || !exists || seen {
			return value, ErrCorruptSlot
		}
		var x json.RawMessage
		if d.Decode(&x) != nil || bytes.Equal(bytes.TrimSpace(x), []byte("null")) {
			return value, ErrCorruptSlot
		}
		fields[name] = true
	}
	if _, err = d.Token(); err != nil {
		return value, ErrCorruptSlot
	}
	if _, err = d.Token(); err != io.EOF {
		return value, ErrCorruptSlot
	}
	for _, yes := range fields {
		if !yes {
			return value, ErrCorruptSlot
		}
	}
	if json.Unmarshal(raw, &value) != nil || value.Version != 1 || value.GameID != s.id || value.Slot != slot || !validRevision(value.Current, true) || !validRevision(value.Previous, true) {
		return slotIndex{}, ErrCorruptSlot
	}
	if value.Deleted {
		if value.Current != "" || value.Previous != "" {
			return slotIndex{}, ErrCorruptSlot
		}
	} else if value.Current == "" || value.Current == value.Previous {
		return slotIndex{}, ErrCorruptSlot
	}
	return value, nil
}

func openDirectory(root *os.Root, name string) (*os.Root, error) {
	before, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !safeMode(before, true) {
		return nil, ErrUnsafePath
	}
	next, err := root.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	fail := func() (*os.Root, error) { next.Close(); return nil, ErrUnsafePath }
	f, err := next.Open(".")
	if err != nil {
		next.Close()
		return nil, err
	}
	opened, e := f.Stat()
	handleErr := checkHandle(f, true)
	f.Close()
	if e != nil || handleErr != nil || !os.SameFile(before, opened) {
		return fail()
	}
	after, err := root.Lstat(name)
	if err != nil || !safeMode(after, true) || !os.SameFile(before, after) {
		return fail()
	}
	return next, nil
}
func openRegular(root *os.Root, name string, flags int) (*os.File, error) {
	before, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !safeMode(before, false) {
		return nil, ErrUnsafePath
	}
	f, err := root.OpenFile(name, flags|nonblockFlag(), 0600)
	if err != nil {
		return nil, err
	}
	opened, err := f.Stat()
	if err != nil || !os.SameFile(before, opened) {
		f.Close()
		return nil, ErrUnsafePath
	}
	if err = verifyLeaf(root, name, f, false); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}
func verifyLeaf(root *os.Root, name string, f *os.File, directory bool) error {
	if err := checkHandle(f, directory); err != nil {
		return err
	}
	opened, err := f.Stat()
	if err != nil {
		return err
	}
	leaf, err := root.Lstat(name)
	if err != nil {
		return err
	}
	if !safeMode(leaf, directory) || !os.SameFile(opened, leaf) {
		return ErrUnsafePath
	}
	return nil
}
func safeMode(info fs.FileInfo, directory bool) bool {
	if info == nil || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		return false
	}
	if directory {
		return info.IsDir()
	}
	return info.Mode().IsRegular()
}
func contextError(ctx context.Context) error {
	if ctx == nil {
		return errors.New("save store requires context")
	}
	return ctx.Err()
}
func validSlot(s string) bool {
	return s == "auto" || s == "manual-1" || s == "manual-2" || s == "manual-3"
}
func validRevision(s string, empty bool) bool { return empty && s == "" || len(s) == 64 && validHex(s) }
func validHex(s string) bool {
	for _, c := range []byte(s) {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}
func hashBytes(raw []byte) string                 { sum := sha256.Sum256(raw); return hex.EncodeToString(sum[:]) }
func indexName(slot string) string                { return slot + ".index" }
func priorName(slot string) string                { return slot + ".index.previous" }
func generationName(slot, revision string) string { return slot + "." + revision + ".save" }

var errDirectorySyncUnavailable = errors.New("directory flush is unavailable on this filesystem; power-loss durability is unconfirmed")
