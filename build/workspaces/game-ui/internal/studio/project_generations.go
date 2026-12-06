package studioapp

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"

	"vibereal.studio/editor/internal/enginewire"
)

const (
	projectGenerationDirectory = "project-generations"
	projectCheckpointDirectory = "project-checkpoints"
	projectGenerationInterval  = 5 * time.Minute
	maxProjectGenerations      = 5
	maxProjectGenerationBytes  = 128 << 20
	maxProjectCheckpoints      = 10
	maxProjectCheckpointBytes  = 256 << 20
	maxProjectCheckpointName   = 80
)

type projectGenerationInfo struct {
	ID        string    `json:"id"`
	Kind      string    `json:"kind"`
	Name      string    `json:"name,omitempty"`
	Label     string    `json:"label,omitempty"`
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
	if !validProjectRecoveryID(id) {
		return "", errors.New("자동 저장 세대 ID를 확인하세요.")
	}
	return filepath.Join(dir, projectGenerationDirectory, id+".vibe"), nil
}

func projectCheckpointPath(dir, id string) (string, error) {
	if !validProjectRecoveryID(id) {
		return "", errors.New("이름 있는 복구 지점 ID를 확인하세요.")
	}
	return filepath.Join(dir, projectCheckpointDirectory, id+".vibe"), nil
}

func projectCheckpointMetadataPath(dir, id string) (string, error) {
	if !validProjectRecoveryID(id) {
		return "", errors.New("이름 있는 복구 지점 ID를 확인하세요.")
	}
	return filepath.Join(dir, projectCheckpointDirectory, id+".json"), nil
}

func validProjectRecoveryID(id string) bool {
	if len(id) != sha256.Size*2 || strings.ToLower(id) != id {
		return false
	}
	decoded, err := hex.DecodeString(id)
	return err == nil && len(decoded) == sha256.Size
}

func projectRecoveryFiles(dir, directory string) ([]projectGenerationFile, error) {
	history := filepath.Join(dir, directory)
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

func projectGenerationFiles(dir string) ([]projectGenerationFile, error) {
	return projectRecoveryFiles(dir, projectGenerationDirectory)
}

func projectCheckpointFiles(dir string) ([]projectGenerationFile, error) {
	return projectRecoveryFiles(dir, projectCheckpointDirectory)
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
		result = append(result, projectGenerationInfo{ID: file.id, Kind: "automatic", Name: project.Name, CreatedAt: file.created, SizeBytes: file.size})
	}
	checkpoints, err := projectCheckpointFiles(dir)
	if err != nil {
		return nil, err
	}
	for _, file := range checkpoints {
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
		label, _ := readProjectCheckpointLabel(dir, file.id)
		result = append(result, projectGenerationInfo{ID: file.id, Kind: "checkpoint", Name: project.Name, Label: label, CreatedAt: file.created, SizeBytes: file.size})
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].CreatedAt.Equal(result[j].CreatedAt) {
			if result[i].Kind == result[j].Kind {
				return result[i].ID > result[j].ID
			}
			return result[i].Kind < result[j].Kind
		}
		return result[i].CreatedAt.After(result[j].CreatedAt)
	})
	return result, nil
}

func summarizeProjectGenerations(dir string) ([]projectGenerationInfo, error) {
	files, err := projectGenerationFiles(dir)
	if err != nil {
		return nil, err
	}
	result := make([]projectGenerationInfo, 0, len(files))
	for _, file := range files {
		result = append(result, projectGenerationInfo{ID: file.id, Kind: "automatic", CreatedAt: file.created, SizeBytes: file.size})
	}
	checkpoints, err := projectCheckpointFiles(dir)
	if err != nil {
		return nil, err
	}
	for _, file := range checkpoints {
		label, _ := readProjectCheckpointLabel(dir, file.id)
		result = append(result, projectGenerationInfo{ID: file.id, Kind: "checkpoint", Label: label, CreatedAt: file.created, SizeBytes: file.size})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].CreatedAt.After(result[j].CreatedAt) })
	return result, nil
}

func normalizeProjectCheckpointName(name string) (string, error) {
	name = strings.TrimSpace(name)
	runes := []rune(name)
	if len(runes) == 0 || len(runes) > maxProjectCheckpointName || len(name) > maxProjectCheckpointName*4 {
		return "", fmt.Errorf("복구 지점 이름은 1~%d자여야 합니다.", maxProjectCheckpointName)
	}
	for _, r := range runes {
		if unicode.IsControl(r) {
			return "", errors.New("복구 지점 이름에 제어 문자를 넣을 수 없습니다.")
		}
	}
	return name, nil
}

func readProjectCheckpointLabel(dir, id string) (string, error) {
	path, err := projectCheckpointMetadataPath(dir, id)
	if err != nil {
		return "", err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > 1024 {
		return "", errors.New("복구 지점 이름 자료를 확인하세요.")
	}
	raw, err := readSizedFile(path, 1024)
	if err != nil {
		return "", err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var metadata struct {
		Name string `json:"name"`
	}
	if err := decoder.Decode(&metadata); err != nil {
		return "", err
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return "", errors.New("복구 지점 이름 자료가 끝나지 않았습니다.")
	}
	name, err := normalizeProjectCheckpointName(metadata.Name)
	if err != nil {
		return "", err
	}
	return name, nil
}

func readProjectCheckpoint(dir, id string) ([]byte, error) {
	path, err := projectCheckpointPath(dir, id)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > maxGameFileBytes {
		return nil, errors.New("이름 있는 복구 지점 파일 크기 또는 종류를 확인하세요.")
	}
	raw, err := readSizedFile(path, maxGameFileBytes)
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256(raw)
	if hex.EncodeToString(digest[:]) != id {
		return nil, errors.New("이름 있는 복구 지점이 손상되어 복구할 수 없습니다.")
	}
	if _, err := parseProject(raw); err != nil {
		return nil, fmt.Errorf("이름 있는 복구 지점이 유효하지 않습니다: %w", err)
	}
	return raw, nil
}

func createProjectCheckpoint(dir string, document []byte, rawName string, now time.Time) (projectGenerationInfo, error) {
	return createProjectCheckpointWithLimits(dir, document, rawName, now, maxProjectCheckpoints, maxProjectCheckpointBytes)
}

func createProjectCheckpointWithLimits(dir string, document []byte, rawName string, now time.Time, maxCount int, maxBytes int64) (projectGenerationInfo, error) {
	if maxCount < 1 || maxBytes < 1 {
		return projectGenerationInfo{}, errors.New("복구 지점 보관 한도를 확인하세요.")
	}
	name, err := normalizeProjectCheckpointName(rawName)
	if err != nil {
		return projectGenerationInfo{}, err
	}
	if len(document) == 0 || len(document) > maxGameFileBytes {
		return projectGenerationInfo{}, errors.New("복구 지점 크기를 확인하세요.")
	}
	project, err := parseProject(document)
	if err != nil {
		return projectGenerationInfo{}, fmt.Errorf("현재 프로젝트를 복구 지점으로 저장할 수 없습니다: %w", err)
	}
	files, err := projectCheckpointFiles(dir)
	if err != nil {
		return projectGenerationInfo{}, err
	}
	digest := sha256.Sum256(document)
	id := hex.EncodeToString(digest[:])
	var total int64
	exists := false
	validFiles := 0
	for _, file := range files {
		existing, readErr := readProjectCheckpoint(dir, file.id)
		if readErr != nil {
			// A checkpoint with invalid content cannot be restored. Reclaim it
			// when the owner explicitly creates another checkpoint.
			if err := os.Remove(file.path); err != nil && !errors.Is(err, os.ErrNotExist) {
				return projectGenerationInfo{}, err
			}
			metadataPath, err := projectCheckpointMetadataPath(dir, file.id)
			if err != nil {
				return projectGenerationInfo{}, err
			}
			if err := os.Remove(metadataPath); err != nil && !errors.Is(err, os.ErrNotExist) {
				return projectGenerationInfo{}, err
			}
			continue
		}
		validFiles++
		if file.id == id {
			if !bytes.Equal(existing, document) {
				return projectGenerationInfo{}, errors.New("같은 내용의 기존 복구 지점을 확인할 수 없습니다.")
			}
			exists = true
			continue
		}
		if file.size > 0 && file.size <= maxGameFileBytes {
			total += file.size
		}
	}
	if !exists && validFiles >= maxCount {
		return projectGenerationInfo{}, fmt.Errorf("이름 있는 복구 지점은 최대 %d개입니다. 기존 지점을 삭제한 뒤 다시 저장하세요.", maxCount)
	}
	if !exists && total+int64(len(document)) > maxBytes {
		return projectGenerationInfo{}, errors.New("이름 있는 복구 지점의 총 크기 한도에 도달했습니다. 기존 지점을 삭제한 뒤 다시 저장하세요.")
	}
	path, err := projectCheckpointPath(dir, id)
	if err != nil {
		return projectGenerationInfo{}, err
	}
	metadataPath, err := projectCheckpointMetadataPath(dir, id)
	if err != nil {
		return projectGenerationInfo{}, err
	}
	history := filepath.Dir(path)
	if err := os.MkdirAll(history, 0700); err != nil {
		return projectGenerationInfo{}, err
	}
	if err := os.Chmod(history, 0700); err != nil {
		return projectGenerationInfo{}, err
	}
	if !exists {
		if err := writeAtomicFile(path, document); err != nil {
			return projectGenerationInfo{}, err
		}
		if err := os.Chtimes(path, now, now); err != nil {
			_ = os.Remove(path)
			return projectGenerationInfo{}, err
		}
	} else if err := os.Chtimes(path, now, now); err != nil {
		return projectGenerationInfo{}, err
	}
	metadata, err := json.Marshal(struct {
		Name string `json:"name"`
	}{Name: name})
	if err != nil {
		if !exists {
			_ = os.Remove(path)
		}
		return projectGenerationInfo{}, err
	}
	if err := writeAtomicFile(metadataPath, metadata); err != nil {
		if !exists {
			_ = os.Remove(path)
		}
		return projectGenerationInfo{}, err
	}
	return projectGenerationInfo{ID: id, Kind: "checkpoint", Name: project.Name, Label: name, CreatedAt: now.UTC(), SizeBytes: int64(len(document))}, nil
}

func deleteProjectCheckpoint(dir, id string) error {
	path, err := projectCheckpointPath(dir, id)
	if err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("복구 지점 파일 종류를 확인하세요.")
	}
	if err := os.Remove(path); err != nil {
		return err
	}
	metadataPath, err := projectCheckpointMetadataPath(dir, id)
	if err != nil {
		return err
	}
	if err := os.Remove(metadataPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func readProjectRecoveryPoint(dir, kind, id string) ([]byte, error) {
	switch kind {
	case "automatic":
		return readProjectGeneration(dir, id)
	case "checkpoint":
		return readProjectCheckpoint(dir, id)
	default:
		return nil, errors.New("복구 지점 종류를 확인하세요.")
	}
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

func (d *desktop) restoreProjectGeneration(id, requestID, kind string) error {
	if !enginewire.ValidID(requestID) {
		return errors.New("자동 저장 세대 복구 요청 번호를 확인하세요.")
	}
	if kind == "" {
		kind = "automatic"
	}
	raw, err := readProjectRecoveryPoint(d.app.dir, kind, id)
	if err != nil {
		return err
	}
	project, err := parseProject(raw)
	if err != nil {
		return err
	}
	d.restoreRequestID = requestID
	message := "자동 저장 세대를 복구했습니다."
	if kind == "checkpoint" {
		message = "이름 있는 복구 지점을 복구했습니다."
	}
	if err := d.commit(project, message, "projectGenerationRestore"); err != nil {
		d.restoreRequestID = ""
		return err
	}
	return nil
}
