package studioapp

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

const projectRecoveryUnavailablePrefix = "unavailable:"
const maxProjectRecoveryTokenBytes = 64 << 20

func browserProjectDocument(file projectFile) ([]byte, error) {
	if file.Game != nil {
		document, err := file.Game.portable()
		return document, err
	}
	if file.Scene != nil {
		return json.Marshal(*file.Scene)
	}
	return nil, errors.New("저장된 프로젝트가 없습니다.")
}

// projectRecoveryState returns a revision token that can also identify a
// damaged project file. That lets the recovery route replace the exact broken
// bytes shown to the user without weakening normal project revision checks.
func (a *studio) projectRecoveryState() (projectFile, string, bool, error) {
	path := filepath.Join(a.dir, "project.json")
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return projectFile{}, "", false, nil
	}
	if err != nil {
		return projectFile{}, "", false, err
	}
	if info.Size() < 0 || info.Size() > maxProjectRecoveryTokenBytes {
		return projectFile{}, "", false, errors.New("저장된 프로젝트가 복구 상태 확인 한도를 초과했습니다.")
	}
	if info.Size() <= maxGameFileBytes+(1<<20) {
		current, err := a.readProject()
		if err == nil && (current.Game != nil || current.Scene != nil) {
			return current, current.Revision, true, nil
		}
	}
	file, err := os.Open(path)
	if err != nil {
		return projectFile{}, "", false, err
	}
	hash := sha256.New()
	readBytes, copyErr := io.Copy(hash, io.LimitReader(file, maxProjectRecoveryTokenBytes+1))
	closeErr := file.Close()
	if copyErr != nil {
		return projectFile{}, "", false, copyErr
	}
	if readBytes > maxProjectRecoveryTokenBytes {
		return projectFile{}, "", false, errors.New("저장된 프로젝트가 복구 상태 확인 한도를 초과했습니다.")
	}
	if closeErr != nil {
		return projectFile{}, "", false, closeErr
	}
	return projectFile{}, projectRecoveryUnavailablePrefix + hex.EncodeToString(hash.Sum(nil)), false, nil
}

func readProjectRecoveryRequest(w http.ResponseWriter, r *http.Request, destination any) bool {
	mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mediaType != "application/json" {
		failure(w, http.StatusUnsupportedMediaType, errors.New("JSON 요청이 필요합니다."))
		return false
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 16<<10))
	if err != nil || len(raw) == 0 || len(raw) > 16<<10 {
		failure(w, http.StatusBadRequest, errors.New("복구 요청 크기를 확인하세요."))
		return false
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		failure(w, http.StatusBadRequest, errors.New("복구 요청 형식을 확인하세요."))
		return false
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		failure(w, http.StatusBadRequest, errors.New("복구 요청 뒤에 추가 자료가 있습니다."))
		return false
	}
	return true
}

func (a *studio) projectRecoveryRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/project/recovery", func(w http.ResponseWriter, r *http.Request) {
		a.projectMu.Lock()
		defer a.projectMu.Unlock()
		_, revision, available, err := a.projectRecoveryState()
		if err != nil {
			failure(w, http.StatusInternalServerError, errors.New("프로젝트 복구 상태를 읽지 못했습니다."))
			return
		}
		points, err := listProjectGenerations(a.dir)
		if err != nil {
			failure(w, http.StatusInternalServerError, errors.New("프로젝트 복구 지점 목록을 읽지 못했습니다."))
			return
		}
		reply(w, http.StatusOK, map[string]any{
			"revision":                revision,
			"currentProjectAvailable": available,
			"points":                  points,
			"limits": map[string]any{
				"automaticCount":           maxProjectGenerations,
				"automaticBytes":           maxProjectGenerationBytes,
				"checkpointCount":          maxProjectCheckpoints,
				"checkpointBytes":          maxProjectCheckpointBytes,
				"checkpointNameCharacters": maxProjectCheckpointName,
			},
		})
	})

	mux.HandleFunc("POST /api/project/recovery/checkpoints", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			BaseRevision string `json:"baseRevision"`
			Name         string `json:"name"`
		}
		if !readProjectRecoveryRequest(w, r, &input) {
			return
		}
		a.projectMu.Lock()
		defer a.projectMu.Unlock()
		current, revision, available, err := a.projectRecoveryState()
		if err != nil {
			failure(w, http.StatusInternalServerError, errors.New("현재 프로젝트를 확인하지 못했습니다."))
			return
		}
		if !available || revision != input.BaseRevision {
			failure(w, http.StatusConflict, errors.New("프로젝트가 바뀌었거나 복구할 프로젝트가 없습니다. 복구 목록을 새로 고치세요."))
			return
		}
		document, err := browserProjectDocument(current)
		if err != nil {
			failure(w, http.StatusUnprocessableEntity, err)
			return
		}
		point, err := createProjectCheckpoint(a.dir, document, input.Name, time.Now().UTC())
		if err != nil {
			failure(w, http.StatusUnprocessableEntity, err)
			return
		}
		points, err := listProjectGenerations(a.dir)
		if err != nil {
			failure(w, http.StatusInternalServerError, errors.New("복구 지점을 저장했지만 목록을 다시 읽지 못했습니다."))
			return
		}
		reply(w, http.StatusOK, map[string]any{"point": point, "points": points})
	})

	mux.HandleFunc("DELETE /api/project/recovery/checkpoints", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			BaseRevision string `json:"baseRevision"`
			ID           string `json:"id"`
		}
		if !readProjectRecoveryRequest(w, r, &input) {
			return
		}
		a.projectMu.Lock()
		defer a.projectMu.Unlock()
		_, revision, _, err := a.projectRecoveryState()
		if err != nil {
			failure(w, http.StatusInternalServerError, errors.New("현재 프로젝트를 확인하지 못했습니다."))
			return
		}
		if revision != input.BaseRevision {
			failure(w, http.StatusConflict, errors.New("프로젝트가 바뀌었습니다. 복구 목록을 새로 고치세요."))
			return
		}
		if err := deleteProjectCheckpoint(a.dir, input.ID); err != nil {
			failure(w, http.StatusUnprocessableEntity, err)
			return
		}
		points, err := listProjectGenerations(a.dir)
		if err != nil {
			failure(w, http.StatusInternalServerError, errors.New("복구 지점을 삭제했지만 목록을 다시 읽지 못했습니다."))
			return
		}
		reply(w, http.StatusOK, map[string]any{"points": points})
	})

	mux.HandleFunc("POST /api/project/recovery/restore", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			BaseRevision string `json:"baseRevision"`
			ID           string `json:"id"`
			Kind         string `json:"kind"`
		}
		if !readProjectRecoveryRequest(w, r, &input) {
			return
		}
		a.projectMu.Lock()
		defer a.projectMu.Unlock()
		current, revision, available, err := a.projectRecoveryState()
		if err != nil {
			failure(w, http.StatusInternalServerError, errors.New("현재 프로젝트를 확인하지 못했습니다."))
			return
		}
		if revision != input.BaseRevision {
			failure(w, http.StatusConflict, errors.New("프로젝트가 목록을 연 뒤 바뀌었습니다. 복구 목록을 새로 고치세요."))
			return
		}
		restored, err := readProjectRecoveryPoint(a.dir, input.Kind, input.ID)
		if err != nil {
			failure(w, http.StatusUnprocessableEntity, err)
			return
		}
		project, err := parseProject(restored)
		if err != nil {
			failure(w, http.StatusUnprocessableEntity, errors.New("선택한 복구 지점의 프로젝트 형식을 확인할 수 없습니다."))
			return
		}
		if err := browserProjectCompatibilityError(project); err != nil {
			failure(w, http.StatusUnprocessableEntity, err)
			return
		}
		if available {
			previous, err := browserProjectDocument(current)
			if err != nil {
				failure(w, http.StatusInternalServerError, errors.New("현재 프로젝트를 복구 지점으로 보관하지 못했습니다."))
				return
			}
			if err := archiveProjectGeneration(a.dir, previous, time.Now().UTC(), true); err != nil {
				failure(w, http.StatusInternalServerError, errors.New("현재 프로젝트를 보관하지 못해 복구하지 않았습니다."))
				return
			}
		}
		next := projectFile{Revision: rand.Text()}
		if project.Version < 3 && project.UI == nil {
			scene, err := project.view(project.ActiveLevelID)
			if err != nil {
				failure(w, http.StatusUnprocessableEntity, errors.New("복구할 장면을 준비하지 못했습니다."))
				return
			}
			next.Scene = &scene
		} else {
			next.Game = &project
		}
		if err := writeJSONFile(filepath.Join(a.dir, "project.json"), next); err != nil {
			failure(w, http.StatusInternalServerError, errors.New("복구한 프로젝트를 저장하지 못했습니다."))
			return
		}
		reply(w, http.StatusOK, map[string]any{"restored": true, "revision": next.Revision, "name": project.Name})
	})
}
