package studioapp

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	projectEditHistoryDirectory = "project-edit-history"
	maxProjectEditHistoryCount  = 40
	maxProjectEditHistoryBytes  = 64 << 20
	maxProjectEditHistoryRefs   = 16 << 10
)

func projectEditHistoryPath(dir, id string) (string, error) {
	if !validProjectRecoveryID(id) {
		return "", errors.New("실행 취소 기록 ID가 올바르지 않습니다.")
	}
	return filepath.Join(dir, projectEditHistoryDirectory, id+".vibe"), nil
}

func projectEditHistoryDir(dir string, create bool) (string, error) {
	path := filepath.Join(dir, projectEditHistoryDirectory)
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) && create {
		if err := os.Mkdir(path, 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return "", err
		}
		info, err = os.Lstat(path)
	}
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("실행 취소 기록 경로가 일반 디렉터리가 아닙니다.")
	}
	return path, nil
}

func projectEditHistoryID(raw []byte) string {
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}

func writeProjectEditHistorySnapshot(dir string, raw []byte) (string, error) {
	if len(raw) == 0 || len(raw) > maxGameFileBytes || !json.Valid(raw) {
		return "", errors.New("실행 취소 기록의 프로젝트 스냅샷이 올바르지 않습니다.")
	}
	historyDir, err := projectEditHistoryDir(dir, true)
	if err != nil {
		return "", err
	}
	id := projectEditHistoryID(raw)
	path, err := projectEditHistoryPath(dir, id)
	if err != nil {
		return "", err
	}
	if info, err := os.Lstat(path); err == nil {
		if !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > maxGameFileBytes {
			return "", errors.New("실행 취소 기록 파일이 일반 파일이 아닙니다.")
		}
		stored, readErr := os.ReadFile(path)
		if readErr == nil && projectEditHistoryID(stored) == id {
			return id, nil
		}
		if err := os.Remove(path); err != nil {
			return "", err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	if err := writeAtomicFile(filepath.Join(historyDir, id+".vibe"), raw); err != nil {
		return "", err
	}
	return id, nil
}

func readProjectEditHistorySnapshot(dir, id string) ([]byte, error) {
	historyDir, err := projectEditHistoryDir(dir, false)
	if err != nil {
		return nil, err
	}
	if historyDir == "" {
		return nil, os.ErrNotExist
	}
	path, err := projectEditHistoryPath(dir, id)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > maxGameFileBytes {
		return nil, errors.New("실행 취소 기록 파일 크기나 형식이 올바르지 않습니다.")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if projectEditHistoryID(raw) != id || !json.Valid(raw) {
		return nil, errors.New("실행 취소 기록 무결성 검사를 통과하지 못했습니다.")
	}
	return raw, nil
}

func loadProjectEditHistory(dir string, refs []string) ([]json.RawMessage, bool) {
	warning := false
	if len(refs) > maxProjectEditHistoryCount {
		refs = refs[len(refs)-maxProjectEditHistoryCount:]
		warning = true
	}
	loaded := make([]json.RawMessage, len(refs))
	size := 0
	for i := len(refs) - 1; i >= 0; i-- {
		raw, err := readProjectEditHistorySnapshot(dir, refs[i])
		if err != nil || size+len(raw) > maxProjectEditHistoryBytes {
			warning = true
			continue
		}
		loaded[i] = json.RawMessage(raw)
		size += len(raw)
	}
	result := make([]json.RawMessage, 0, len(loaded))
	for _, raw := range loaded {
		if raw != nil {
			result = append(result, raw)
		}
	}
	return result, warning
}

func decodeProjectEditHistoryRefs(raw json.RawMessage) ([]string, bool) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, false
	}
	if len(raw) > maxProjectEditHistoryRefs {
		return nil, true
	}
	var refs []string
	if err := json.Unmarshal(raw, &refs); err != nil {
		return nil, true
	}
	warning := false
	if len(refs) > maxProjectEditHistoryCount {
		refs = refs[len(refs)-maxProjectEditHistoryCount:]
		warning = true
	}
	valid := make([]string, 0, len(refs))
	for _, id := range refs {
		if !validProjectRecoveryID(id) {
			warning = true
			continue
		}
		valid = append(valid, id)
	}
	return valid, warning
}

func encodeProjectEditHistoryRefs(refs []string) json.RawMessage {
	if len(refs) == 0 {
		return nil
	}
	raw, _ := json.Marshal(refs)
	return raw
}

func storeProjectEditHistory(dir string, undo, redo []json.RawMessage) ([]string, []string, map[string]struct{}, error) {
	store := func(stack []json.RawMessage) ([]string, error) {
		if len(stack) > maxProjectEditHistoryCount {
			return nil, errors.New("실행 취소 기록 개수 제한을 초과했습니다.")
		}
		size := 0
		for _, raw := range stack {
			if len(raw) == 0 || len(raw) > maxGameFileBytes || !json.Valid(raw) || size+len(raw) > maxProjectEditHistoryBytes {
				return nil, errors.New("실행 취소 기록 크기 제한을 초과했거나 스냅샷 형식이 올바르지 않습니다.")
			}
			size += len(raw)
		}
		ids := make([]string, 0, len(stack))
		for _, raw := range stack {
			id, err := writeProjectEditHistorySnapshot(dir, raw)
			if err != nil {
				return nil, err
			}
			ids = append(ids, id)
		}
		return ids, nil
	}

	undoIDs, err := store(undo)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("실행 취소 기록을 저장하지 못했습니다: %w", err)
	}
	redoIDs, err := store(redo)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("다시 실행 기록을 저장하지 못했습니다: %w", err)
	}
	retained := make(map[string]struct{}, len(undoIDs)+len(redoIDs))
	for _, id := range append(undoIDs, redoIDs...) {
		retained[id] = struct{}{}
	}
	return undoIDs, redoIDs, retained, nil
}

func pruneProjectEditHistory(dir string, retained map[string]struct{}) error {
	historyDir, err := projectEditHistoryDir(dir, false)
	if err != nil || historyDir == "" {
		return err
	}
	entries, err := os.ReadDir(historyDir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".vibe") {
			continue
		}
		id := strings.TrimSuffix(entry.Name(), ".vibe")
		if _, err := hex.DecodeString(id); err != nil || strings.ToLower(id) != id || len(id) != sha256.Size*2 {
			continue
		}
		if _, keep := retained[id]; keep {
			continue
		}
		path := filepath.Join(historyDir, entry.Name())
		info, err := os.Lstat(path)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return err
		}
		if !info.Mode().IsRegular() {
			continue
		}
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func cloneProjectEditHistory(stack []json.RawMessage) []json.RawMessage {
	if len(stack) == 0 {
		return nil
	}
	result := make([]json.RawMessage, len(stack))
	for i, raw := range stack {
		result[i] = append(json.RawMessage(nil), raw...)
	}
	return result
}

func nextProjectEditHistory(undo, redo []json.RawMessage, current json.RawMessage, kind string) ([]json.RawMessage, []json.RawMessage, error) {
	nextUndo := cloneProjectEditHistory(undo)
	nextRedo := cloneProjectEditHistory(redo)
	switch kind {
	case "undo":
		if len(nextUndo) == 0 {
			return nil, nil, errors.New("되돌릴 변경이 없습니다.")
		}
		nextRedo = boundedHistory(nextRedo, current)
		nextUndo = nextUndo[:len(nextUndo)-1]
	case "redo":
		if len(nextRedo) == 0 {
			return nil, nil, errors.New("다시 실행할 변경이 없습니다.")
		}
		nextUndo = boundedHistory(nextUndo, current)
		nextRedo = nextRedo[:len(nextRedo)-1]
	case "projectGenerationRestore":
		nextUndo, nextRedo = nil, nil
	case "levelSelect":
		// Navigation saves the active level without changing edit history.
	default:
		if len(current) != 0 {
			nextUndo = boundedHistory(nextUndo, current)
		}
		nextRedo = nil
	}
	return nextUndo, nextRedo, nil
}
