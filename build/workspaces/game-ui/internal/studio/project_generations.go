package studioapp

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"vibereal.studio/editor/internal/enginewire"
)

const (
	projectGenerationDirectory = "project-generations"
	projectGenerationInterval  = 5 * time.Minute
	maxProjectGenerations      = 5
	maxProjectGenerationBytes  = 128 << 20
)

type projectGenerationInfo struct {
	ID        string    `json:"id"`
	Name      string    `json:"name,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	SizeBytes int64     `json:"sizeBytes"`
}

type projectGenerationFile struct {
	id      string
	path    string
	created time.Time
	size    int64
}

func projectGenerationPath(dir, id string) (string, error) {
	if len(id) != sha256.Size*2 {
		return "", errors.New("자동 저장 세대 ID를 확인하세요.")
	}
	decoded, err := hex.DecodeString(id)
	if err != nil || len(decoded) != sha256.Size || strings.ToLower(id) != id {
		return "", errors.New("자동 저장 세대 ID를 확인하세요.")
	}
	return filepath.Join(dir, projectGenerationDirectory, id+".vibe"), nil
}

func projectGenerationFiles(dir string) ([]projectGenerationFile, error) {
	history := filepath.Join(dir, projectGenerationDirectory)
	historyInfo, err := os.Lstat(history)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !historyInfo.IsDir() || historyInfo.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("자동 저장 세대 경로가 일반 디렉터리가 아닙니다.")
	}
	entries, err := os.ReadDir(history)
	if err != nil {
		return nil, err
	}
	files := make([]projectGenerationFile, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".vibe") {
			continue
		}
		id := strings.TrimSuffix(entry.Name(), ".vibe")
		if len(id) != sha256.Size*2 {
			continue
		}
		if _, err := hex.DecodeString(id); err != nil || strings.ToLower(id) != id {
			continue
		}
		path := filepath.Join(history, entry.Name())
		info, err := os.Lstat(path)
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			continue
		}
		files = append(files, projectGenerationFile{id: id, path: path, created: info.ModTime().UTC(), size: info.Size()})
	}
	sort.Slice(files, func(i, j int) bool {
		if files[i].created.Equal(files[j].created) {
			return files[i].id > files[j].id
		}
		return files[i].created.After(files[j].created)
	})
	return files, nil
}

func listProjectGenerations(dir string) ([]projectGenerationInfo, error) {
	files, err := projectGenerationFiles(dir)
	if err != nil {
		return nil, err
	}
	result := make([]projectGenerationInfo, 0, len(files))
	for _, file := range files {
		if file.size < 1 || file.size > maxGameFileBytes {
			continue
		}
		raw, err := os.ReadFile(file.path)
		if err != nil {
			continue
		}
		digest := sha256.Sum256(raw)
		if hex.EncodeToString(digest[:]) != file.id {
			continue
		}
		project, err := parseProject(raw)
		if err != nil {
			continue
		}
		result = append(result, projectGenerationInfo{ID: file.id, Name: project.Name, CreatedAt: file.created, SizeBytes: file.size})
	}
	return result, nil
}

func summarizeProjectGenerations(dir string) ([]projectGenerationInfo, error) {
	files, err := projectGenerationFiles(dir)
	if err != nil {
		return nil, err
	}
	result := make([]projectGenerationInfo, 0, len(files))
	for _, file := range files {
		result = append(result, projectGenerationInfo{ID: file.id, CreatedAt: file.created, SizeBytes: file.size})
	}
	return result, nil
}

func readProjectGeneration(dir, id string) ([]byte, error) {
	path, err := projectGenerationPath(dir, id)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > maxGameFileBytes {
		return nil, errors.New("자동 저장 세대 파일 크기 또는 종류를 확인하세요.")
	}
	raw, err := readSizedFile(path, maxGameFileBytes)
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256(raw)
	if hex.EncodeToString(digest[:]) != id {
		return nil, errors.New("자동 저장 세대가 손상되어 복구할 수 없습니다.")
	}
	if _, err := parseProject(raw); err != nil {
		return nil, fmt.Errorf("자동 저장 세대가 유효하지 않습니다: %w", err)
	}
	return raw, nil
}

func archiveProjectGeneration(dir string, document []byte, now time.Time, force bool) error {
	if len(document) == 0 || len(document) > maxGameFileBytes {
		return errors.New("자동 저장 세대 크기를 확인하세요.")
	}
	files, err := projectGenerationFiles(dir)
	if err != nil {
		return err
	}
	if !force && len(files) != 0 && now.Sub(files[0].created) < projectGenerationInterval {
		return nil
	}
	if _, err := parseProject(document); err != nil {
		return fmt.Errorf("이전 자동 저장 세대를 검증할 수 없습니다: %w", err)
	}
	digest := sha256.Sum256(document)
	id := hex.EncodeToString(digest[:])
	path, err := projectGenerationPath(dir, id)
	if err != nil {
		return err
	}
	info, statErr := os.Lstat(path)
	switch {
	case statErr == nil && !info.Mode().IsRegular():
		if err := os.Remove(path); err != nil {
			return err
		}
	case statErr == nil && info.Mode().IsRegular() && info.Size() == int64(len(document)):
		existing, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if bytes.Equal(existing, document) {
			return nil
		}
	case statErr != nil && !errors.Is(statErr, os.ErrNotExist):
		return statErr
	}
	history := filepath.Dir(path)
	if err := os.MkdirAll(history, 0700); err != nil {
		return err
	}
	if err := os.Chmod(history, 0700); err != nil {
		return err
	}
	if err := writeAtomicFile(path, document); err != nil {
		return err
	}
	if err := os.Chtimes(path, now, now); err != nil {
		return err
	}
	return pruneProjectGenerations(dir)
}

func pruneProjectGenerations(dir string) error {
	return pruneProjectGenerationsWithLimits(dir, maxProjectGenerations, maxProjectGenerationBytes)
}

func pruneProjectGenerationsWithLimits(dir string, maxGenerations int, maxBytes int64) error {
	if maxGenerations < 1 || maxBytes < 1 {
		return errors.New("자동 저장 세대 보관 한도를 확인하세요.")
	}
	files, err := projectGenerationFiles(dir)
	if err != nil {
		return err
	}
	var kept, total int64
	for _, file := range files {
		var raw []byte
		var readErr error
		valid := file.size > 0 && file.size <= maxGameFileBytes
		if valid {
			raw, readErr = os.ReadFile(file.path)
			valid = readErr == nil
		}
		if valid {
			digest := sha256.Sum256(raw)
			_, parseErr := parseProject(raw)
			valid = hex.EncodeToString(digest[:]) == file.id && parseErr == nil
		}
		if !valid || len(files) > maxGenerations && int(kept) >= maxGenerations || total+file.size > maxBytes {
			if err := os.Remove(file.path); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
			continue
		}
		kept++
		total += file.size
	}
	return nil
}

func (d *desktop) restoreProjectGeneration(id, requestID string) error {
	if !enginewire.ValidID(requestID) {
		return errors.New("자동 저장 세대 복구 요청 번호를 확인하세요.")
	}
	raw, err := readProjectGeneration(d.app.dir, id)
	if err != nil {
		return err
	}
	project, err := parseProject(raw)
	if err != nil {
		return err
	}
	d.restoreRequestID = requestID
	if err := d.commit(project, "자동 저장 세대를 복구했습니다.", "projectGenerationRestore"); err != nil {
		d.restoreRequestID = ""
		return err
	}
	return nil
}
