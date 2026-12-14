package studioapp

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newBrowserRecoveryTestServer(t *testing.T) (*studio, func(string, string, any) *httptest.ResponseRecorder) {
	t.Helper()
	app, err := newStudio("127.0.0.1:8123", t.TempDir(), os.DirFS("../../web"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		app.hostEngine.Close()
		app.closeJobs()
	})
	handler := app.routes()
	request := func(method, path string, body any) *httptest.ResponseRecorder {
		t.Helper()
		var raw []byte
		if body != nil {
			raw, err = json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
		}
		req := httptest.NewRequest(method, "http://"+app.host+path, bytes.NewReader(raw))
		req.Host = app.host
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: app.cookieName(), Value: app.token})
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		return response
	}
	return app, request
}

func TestBrowserProjectRecoveryRoutesCreateRestoreAndDelete(t *testing.T) {
	app, request := newBrowserRecoveryTestServer(t)
	state := request(http.MethodGet, "/api/project/recovery", nil)
	if state.Code != http.StatusOK || !strings.Contains(state.Body.String(), `"currentProjectAvailable":false`) || !strings.Contains(state.Body.String(), `"revision":""`) {
		t.Fatalf("empty project recovery state is wrong: %d %s", state.Code, state.Body.String())
	}
	first := sample()
	first.Name = "첫 장면"
	saved := request(http.MethodPut, "/api/project", map[string]any{"scene": first, "baseRevision": ""})
	if saved.Code != http.StatusOK {
		t.Fatalf("save initial browser project: %d %s", saved.Code, saved.Body.String())
	}
	var firstSave struct {
		Revision string `json:"revision"`
	}
	if err := json.Unmarshal(saved.Body.Bytes(), &firstSave); err != nil || firstSave.Revision == "" {
		t.Fatalf("initial save returned no revision: %v %s", err, saved.Body.String())
	}
	second := sample()
	second.Name = "두 번째 장면"
	saved = request(http.MethodPut, "/api/project", map[string]any{"scene": second, "baseRevision": firstSave.Revision})
	if saved.Code != http.StatusOK {
		t.Fatalf("save replacement browser project: %d %s", saved.Code, saved.Body.String())
	}
	var current struct {
		Revision string `json:"revision"`
	}
	state = request(http.MethodGet, "/api/project/recovery", nil)
	if state.Code != http.StatusOK || json.Unmarshal(state.Body.Bytes(), &current) != nil || current.Revision == "" || !strings.Contains(state.Body.String(), `"kind":"automatic"`) || !strings.Contains(state.Body.String(), "첫 장면") {
		t.Fatalf("previous browser project was not listed as an automatic generation: %d %s", state.Code, state.Body.String())
	}
	var recovery struct {
		Revision string                  `json:"revision"`
		Points   []projectGenerationInfo `json:"points"`
	}
	if err := json.Unmarshal(state.Body.Bytes(), &recovery); err != nil || len(recovery.Points) == 0 {
		t.Fatalf("decode recovery list: %v %s", err, state.Body.String())
	}
	created := request(http.MethodPost, "/api/project/recovery/checkpoints", map[string]any{"name": "보스 전", "baseRevision": recovery.Revision})
	if created.Code != http.StatusOK || !strings.Contains(created.Body.String(), `"label":"보스 전"`) {
		t.Fatalf("create named recovery checkpoint: %d %s", created.Code, created.Body.String())
	}
	if stale := request(http.MethodPost, "/api/project/recovery/checkpoints", map[string]any{"name": "stale", "baseRevision": firstSave.Revision}); stale.Code != http.StatusConflict {
		t.Fatalf("stale checkpoint creation was accepted: %d %s", stale.Code, stale.Body.String())
	}
	var checkpoint projectGenerationInfo
	var createdResult struct {
		Point projectGenerationInfo `json:"point"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &createdResult); err != nil || createdResult.Point.ID == "" {
		t.Fatalf("decode created checkpoint: %v %s", err, created.Body.String())
	}
	checkpoint = createdResult.Point
	latest, err := app.readProject()
	if err != nil || latest.Scene == nil || latest.Scene.Name != "두 번째 장면" {
		t.Fatalf("current project changed before restore: %v %+v", err, latest.Scene)
	}
	state = request(http.MethodGet, "/api/project/recovery", nil)
	if err := json.Unmarshal(state.Body.Bytes(), &recovery); err != nil {
		t.Fatal(err)
	}
	restored := request(http.MethodPost, "/api/project/recovery/restore", map[string]any{"id": checkpoint.ID, "kind": checkpoint.Kind, "baseRevision": recovery.Revision})
	if restored.Code != http.StatusOK || !strings.Contains(restored.Body.String(), `"restored":true`) {
		t.Fatalf("restore named recovery point: %d %s", restored.Code, restored.Body.String())
	}
	latest, err = app.readProject()
	if err != nil || latest.Scene == nil || latest.Scene.Name != "두 번째 장면" {
		t.Fatalf("restored checkpoint content differs from saved project: %v %+v", err, latest.Scene)
	}
	points, err := listProjectGenerations(app.dir)
	if err != nil {
		t.Fatal(err)
	}
	foundArchivedCurrent := false
	for _, point := range points {
		if point.Kind == "automatic" && point.Name == "두 번째 장면" {
			foundArchivedCurrent = true
		}
	}
	if !foundArchivedCurrent {
		t.Fatal("restore did not archive the project it replaced")
	}
	state = request(http.MethodGet, "/api/project/recovery", nil)
	if err := json.Unmarshal(state.Body.Bytes(), &recovery); err != nil {
		t.Fatal(err)
	}
	deleted := request(http.MethodDelete, "/api/project/recovery/checkpoints", map[string]any{"id": checkpoint.ID, "baseRevision": recovery.Revision})
	var remaining struct {
		Points []projectGenerationInfo `json:"points"`
	}
	if err := json.Unmarshal(deleted.Body.Bytes(), &remaining); err != nil {
		t.Fatal("decode recovery list after checkpoint deletion:", err)
	}
	foundCheckpoint := false
	for _, point := range remaining.Points {
		foundCheckpoint = foundCheckpoint || point.Kind == "checkpoint"
	}
	if checkpoint.ID == "" || deleted.Code != http.StatusOK || foundCheckpoint {
		t.Fatalf("delete named checkpoint: %d %s", deleted.Code, deleted.Body.String())
	}
}

func TestBrowserProjectRecoveryReplacesCorruptProjectAndUsesExactRevision(t *testing.T) {
	app, request := newBrowserRecoveryTestServer(t)
	document, err := json.Marshal(sample())
	if err != nil {
		t.Fatal(err)
	}
	if err := archiveProjectGeneration(app.dir, document, time.Now().UTC(), true); err != nil {
		t.Fatal(err)
	}
	corrupt := []byte(`{"game":`)
	if err := os.WriteFile(filepath.Join(app.dir, "project.json"), corrupt, 0600); err != nil {
		t.Fatal(err)
	}
	state := request(http.MethodGet, "/api/project/recovery", nil)
	var recovery struct {
		Revision                string                  `json:"revision"`
		CurrentProjectAvailable bool                    `json:"currentProjectAvailable"`
		Points                  []projectGenerationInfo `json:"points"`
	}
	if state.Code != http.StatusOK || json.Unmarshal(state.Body.Bytes(), &recovery) != nil || recovery.CurrentProjectAvailable || len(recovery.Points) != 1 {
		t.Fatalf("corrupt project should remain recoverable: %d %s", state.Code, state.Body.String())
	}
	digest := sha256.Sum256(corrupt)
	wantRevision := projectRecoveryUnavailablePrefix + hex.EncodeToString(digest[:])
	if recovery.Revision != wantRevision {
		t.Fatalf("corrupt-project compare token mismatch: got %q want %q", recovery.Revision, wantRevision)
	}
	stale := request(http.MethodPost, "/api/project/recovery/restore", map[string]any{"id": recovery.Points[0].ID, "kind": recovery.Points[0].Kind, "baseRevision": "unavailable:stale"})
	if stale.Code != http.StatusConflict {
		t.Fatalf("restore accepted a stale corrupt-project token: %d %s", stale.Code, stale.Body.String())
	}
	restored := request(http.MethodPost, "/api/project/recovery/restore", map[string]any{"id": recovery.Points[0].ID, "kind": recovery.Points[0].Kind, "baseRevision": recovery.Revision})
	if restored.Code != http.StatusOK {
		t.Fatalf("restore over corrupt project: %d %s", restored.Code, restored.Body.String())
	}
	project, err := app.readProject()
	if err != nil || project.Scene == nil || project.Scene.Name != sample().Name {
		t.Fatalf("restored corrupt project is not readable: %v %+v", err, project.Scene)
	}
}

func TestBrowserProjectSaveFailsClosedWhenGenerationCannotBeArchived(t *testing.T) {
	app, request := newBrowserRecoveryTestServer(t)
	initial := sample()
	initial.Name = "보존할 프로젝트"
	if response := request(http.MethodPut, "/api/project", map[string]any{"scene": initial, "baseRevision": ""}); response.Code != http.StatusOK {
		t.Fatalf("save initial scene: %d %s", response.Code, response.Body.String())
	}
	current, err := app.readProject()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(app.dir, projectGenerationDirectory), []byte("not a directory"), 0600); err != nil {
		t.Fatal(err)
	}
	next := sample()
	next.Name = "덮어쓰면 안 됨"
	response := request(http.MethodPut, "/api/project", map[string]any{"scene": next, "baseRevision": current.Revision})
	if response.Code != http.StatusInternalServerError {
		t.Fatalf("save should fail if its recovery generation cannot be stored: %d %s", response.Code, response.Body.String())
	}
	after, err := app.readProject()
	if err != nil || after.Revision != current.Revision || after.Scene == nil || after.Scene.Name != initial.Name {
		t.Fatalf("failed archival changed the current project: %v %+v", err, after.Scene)
	}
}

func TestProjectRecoveryRequestRequiresJSONAndRejectsUnknownFields(t *testing.T) {
	app, _ := newBrowserRecoveryTestServer(t)
	handler := app.routes()
	for _, test := range []struct {
		name        string
		contentType string
		body        string
		status      int
	}{
		{name: "wrong content type", contentType: "text/plain", body: `{}`, status: http.StatusUnsupportedMediaType},
		{name: "unknown field", contentType: "application/json", body: `{"name":"checkpoint","baseRevision":"","unexpected":true}`, status: http.StatusBadRequest},
	} {
		t.Run(test.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "http://"+app.host+"/api/project/recovery/checkpoints", strings.NewReader(test.body))
			req.Host = app.host
			req.Header.Set("Content-Type", test.contentType)
			req.AddCookie(&http.Cookie{Name: app.cookieName(), Value: app.token})
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, req)
			if response.Code != test.status {
				t.Fatalf("unexpected request status %d, want %d: %s", response.Code, test.status, response.Body.String())
			}
		})
	}
}

func TestBrowserProjectRecoveryBoundsCorruptProjectHashing(t *testing.T) {
	app, request := newBrowserRecoveryTestServer(t)
	file, err := os.Create(filepath.Join(app.dir, "project.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Truncate(maxProjectRecoveryTokenBytes + 1); err != nil {
		file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	response := request(http.MethodGet, "/api/project/recovery", nil)
	if response.Code != http.StatusInternalServerError || !strings.Contains(response.Body.String(), "프로젝트 복구 상태를 읽지 못했습니다.") {
		t.Fatalf("oversized corrupt project was not bounded: %d %s", response.Code, response.Body.String())
	}
}
