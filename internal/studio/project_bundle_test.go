package studioapp

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func projectBundleFixture(t *testing.T) json.RawMessage {
	t.Helper()
	first := sample()
	first.Name = "바람섬"
	first.Objects[0].AssetID = "asset-mesh"
	second := sample()
	second.Name = "서리 유적"
	second.Theme = "frost"
	p := GameProject{
		Version:          gameProjectFormatVersion,
		Name:             "이어지는 세계",
		StartLevelID:     "level-start",
		ActiveLevelID:    "level-ice",
		Assets:           []Asset{{ID: "asset-mesh", Name: "돌기둥", Model: triangleAsset()}},
		AssetSources:     map[string]string{"asset-mesh": "# 원본 메시\nv 0 0 0\nv 1 0 0\nv 0 1 0\nf 1 2 3\n"},
		Levels:           []Level{{ID: "level-start", Scene: first}, {ID: "level-ice", Scene: second}},
		Identity:         saveIdentityFixture(t),
		Release:          releaseSettingsFixture(),
		ProjectFunctions: []LogicFunction{},
		Prefabs:          []PrefabDefinition{},
		PrefabInstances:  []PrefabInstance{},
		PrefabRuleOrders: map[string][]PrefabRuleSlot{},
		ComponentTypes:   []ComponentTypeDefinition{},
	}
	if err := p.validate(); err != nil {
		t.Fatal("invalid bundle fixture", err)
	}
	raw, err := p.portable()
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestProjectBundleSeparatesAndRestoresPortableProjectData(t *testing.T) {
	raw := projectBundleFixture(t)
	first, err := encodeProjectBundle(raw)
	if err != nil {
		t.Fatal(err)
	}
	second, err := encodeProjectBundle(raw)
	if err != nil || !bytes.Equal(first, second) {
		t.Fatal("project archive is not deterministic", err)
	}
	reader, err := zip.NewReader(bytes.NewReader(first), int64(len(first)))
	if err != nil {
		t.Fatal(err)
	}
	wantFiles := map[string]bool{"manifest.json": false, "assets/asset-mesh.json": false, "sources/asset-mesh.obj": false, "levels/level-start.json": false, "levels/level-ice.json": false}
	for _, file := range reader.File {
		if _, ok := wantFiles[file.Name]; !ok {
			t.Fatalf("unexpected archive member %q", file.Name)
		}
		wantFiles[file.Name] = true
	}
	for name, present := range wantFiles {
		if !present {
			t.Fatalf("archive member %q missing", name)
		}
	}
	reopened, err := decodeProjectBundle(first)
	if err != nil {
		t.Fatal(err)
	}
	want, err := parseProject(raw)
	if err != nil {
		t.Fatal(err)
	}
	got, err := parseProject(reopened)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("portable data changed after archive round trip: %v", err)
	}
}

func TestProjectBundleOpensWithoutOriginalSourceRecords(t *testing.T) {
	project, err := parseProject(projectBundleFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	project.Version = gameComponentTypesVersion
	project.AssetSources = nil
	raw, err := project.portable()
	if err != nil {
		t.Fatal(err)
	}
	archive, err := encodeProjectBundle(raw)
	if err != nil {
		t.Fatal(err)
	}
	reopened, err := decodeProjectBundle(archive)
	if err != nil {
		t.Fatal("bundle without optional OBJ sources was rejected:", err)
	}
	loaded, err := parseProject(reopened)
	if err != nil || loaded.Version != gameComponentTypesVersion || len(loaded.AssetSources) != 0 {
		t.Fatalf("source-free bundle changed: version=%d sources=%d err=%v", loaded.Version, len(loaded.AssetSources), err)
	}
}

func TestProjectBundleKeepsLegacyJSONReadable(t *testing.T) {
	raw, err := json.Marshal(sample())
	if err != nil {
		t.Fatal(err)
	}
	got, err := decodeProjectBundle(raw)
	if err != nil || !bytes.Equal(got, raw) {
		t.Fatal("legacy JSON was modified while opening", err)
	}
}

func TestProjectBundleKeepsLegacyJSONSizeLimit(t *testing.T) {
	legacy := make([]byte, maxGameFileBytes+1)
	if _, err := decodeProjectBundle(legacy); err == nil || !strings.Contains(err.Error(), "32 MiB") {
		t.Fatal("legacy JSON larger than the existing limit was accepted", err)
	}
}

func TestProjectDirectoryRoundTripAndOverwrite(t *testing.T) {
	raw := projectBundleFixture(t)
	directory := filepath.Join(t.TempDir(), "바람섬.vibereal")
	if err := writeProjectDirectory(directory, raw); err != nil {
		t.Fatal("project folder save failed:", err)
	}
	for _, name := range []string{"manifest.json", "levels/level-start.json", "levels/level-ice.json", "assets/asset-mesh.json", "sources/asset-mesh.obj"} {
		if _, err := os.Stat(filepath.Join(directory, filepath.FromSlash(name))); err != nil {
			t.Fatalf("project folder file %q missing: %v", name, err)
		}
	}
	opened, err := decodeProjectDirectory(directory)
	if err != nil {
		t.Fatal("project folder open failed:", err)
	}
	want, err := parseProject(raw)
	if err != nil {
		t.Fatal(err)
	}
	got, err := parseProject(opened)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("project folder round trip changed portable data: %v", err)
	}

	want.Name = "새 이름"
	changed, err := want.portable()
	if err != nil {
		t.Fatal(err)
	}
	if err := writeProjectDirectory(directory, changed); err != nil {
		t.Fatal("existing project folder could not be updated:", err)
	}
	opened, err = decodeProjectDirectory(directory)
	if err != nil {
		t.Fatal("updated project folder could not be reopened:", err)
	}
	got, err = parseProject(opened)
	if err != nil || got.Name != "새 이름" {
		t.Fatalf("updated project folder lost the new project name: %q %v", got.Name, err)
	}
	entries, err := os.ReadDir(filepath.Dir(directory))
	if err != nil || len(entries) != 1 || entries[0].Name() != filepath.Base(directory) {
		t.Fatalf("temporary or backup folders were left behind: %v %v", entries, err)
	}
}

func TestProjectDirectoryRelocationPreservesAssetReferencesAndSave(t *testing.T) {
	root := t.TempDir()
	oldPath := filepath.Join(root, "old-location", "portable-project")
	newPath := filepath.Join(root, "new-location", "portable-project")
	if err := os.MkdirAll(filepath.Dir(oldPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(newPath), 0o755); err != nil {
		t.Fatal(err)
	}
	raw := projectBundleFixture(t)
	if err := writeProjectDirectory(oldPath, raw); err != nil {
		t.Fatal("project folder save failed:", err)
	}
	if err := os.Rename(oldPath, newPath); err != nil {
		t.Fatal("project folder could not be moved:", err)
	}
	if _, err := os.Stat(filepath.Join(oldPath, "manifest.json")); !os.IsNotExist(err) {
		t.Fatalf("old project location still exists: %v", err)
	}

	project, err := parseProject(raw)
	if err != nil {
		t.Fatal(err)
	}
	opener := projectFunctionDesktop(t, singleLevel(sample()))
	if err := opener.handle(desktopInput{Type: "openDirectory", Path: newPath}); err != nil {
		t.Fatal("moved project folder could not be opened:", err)
	}
	if !reflect.DeepEqual(opener.project, project) {
		t.Fatal("relocating the project folder changed levels, asset references, or OBJ source")
	}
	if err := opener.handle(desktopInput{Type: "projectRename", Name: "이동한 프로젝트"}); err != nil {
		t.Fatal("moved project could not be edited:", err)
	}
	if err := opener.handle(desktopInput{Type: "saveDirectory", Path: newPath}); err != nil {
		t.Fatal("moved project could not be saved at its new location:", err)
	}

	opened, err := decodeProjectDirectory(newPath)
	if err != nil {
		t.Fatal("saved project at its new location could not be reopened:", err)
	}
	got, err := parseProject(opened)
	if err != nil || got.Name != "이동한 프로젝트" || len(got.Assets) != 1 || got.Levels[0].Scene.Objects[0].AssetID != "asset-mesh" || got.AssetSources["asset-mesh"] == "" {
		t.Fatalf("move-save-reopen lost the asset dependency: project=%+v err=%v", got, err)
	}
}

func TestProjectDirectoryDesktopCommands(t *testing.T) {
	project, err := parseProject(projectBundleFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	saver := projectFunctionDesktop(t, project)
	directory := filepath.Join(t.TempDir(), "portable-project")
	if err := saver.handle(desktopInput{Type: "saveDirectory", Path: directory}); err != nil {
		t.Fatal("desktop folder-save command failed:", err)
	}
	opener := projectFunctionDesktop(t, singleLevel(sample()))
	if err := opener.handle(desktopInput{Type: "openDirectory", Path: directory}); err != nil {
		t.Fatal("desktop folder-open command failed:", err)
	}
	if !reflect.DeepEqual(opener.project, project) {
		t.Fatal("desktop folder-open command did not load the project")
	}
}

func TestProjectDirectoryRejectsUnexpectedOrCorruptFilesWithoutOverwriting(t *testing.T) {
	raw := projectBundleFixture(t)
	directory := filepath.Join(t.TempDir(), "Project")
	if err := writeProjectDirectory(directory, raw); err != nil {
		t.Fatal(err)
	}
	unexpected := filepath.Join(directory, "notes.txt")
	if err := os.WriteFile(unexpected, []byte("user data"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := decodeProjectDirectory(directory); err == nil || !strings.Contains(err.Error(), "설명되지 않은") {
		t.Fatal("unlisted project-folder file was accepted", err)
	}
	if err := writeProjectDirectory(directory, raw); err == nil {
		t.Fatal("save replaced a folder containing unrelated user data")
	}
	if data, err := os.ReadFile(unexpected); err != nil || string(data) != "user data" {
		t.Fatal("unrelated folder data was changed", err)
	}
	if err := os.Remove(unexpected); err != nil {
		t.Fatal(err)
	}

	levelPath := filepath.Join(directory, "levels", "level-start.json")
	if err := os.WriteFile(levelPath, []byte(`{"corrupt":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := decodeProjectDirectory(directory); err == nil || !strings.Contains(err.Error(), "손상") {
		t.Fatal("project folder accepted a file with a mismatched hash", err)
	}
}

func TestProjectDirectoryRejectsSymbolicLinks(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "Project")
	if err := writeProjectDirectory(directory, projectBundleFixture(t)); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(directory, "levels", "linked.json")
	if err := os.Symlink(filepath.Join(directory, "levels", "level-start.json"), link); err != nil {
		t.Skipf("symlink creation is unavailable: %v", err)
	}
	if _, err := decodeProjectDirectory(directory); err == nil || !strings.Contains(err.Error(), "심볼릭 링크") {
		t.Fatal("project folder followed a symbolic link", err)
	}
}

func TestProjectBundleRejectsCorruptAndUnlistedFiles(t *testing.T) {
	archive, err := encodeProjectBundle(projectBundleFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	readZip := func(t *testing.T) map[string][]byte {
		t.Helper()
		reader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
		if err != nil {
			t.Fatal(err)
		}
		result := map[string][]byte{}
		for _, file := range reader.File {
			opened, err := file.Open()
			if err != nil {
				t.Fatal(err)
			}
			data, readErr := io.ReadAll(opened)
			closeErr := opened.Close()
			if readErr != nil || closeErr != nil {
				t.Fatal(readErr, closeErr)
			}
			result[file.Name] = data
		}
		return result
	}
	writeZip := func(t *testing.T, files map[string][]byte) []byte {
		t.Helper()
		var buffer bytes.Buffer
		writer := zip.NewWriter(&buffer)
		for name, data := range files {
			entry, err := writer.Create(name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := entry.Write(data); err != nil {
				t.Fatal(err)
			}
		}
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
		return buffer.Bytes()
	}
	corrupt := readZip(t)
	corrupt["levels/level-ice.json"][0] = ' '
	if _, err := decodeProjectBundle(writeZip(t, corrupt)); err == nil || !strings.Contains(err.Error(), "손상") {
		t.Fatal("edited level file did not fail its hash check", err)
	}
	corruptSource := readZip(t)
	corruptSource["sources/asset-mesh.obj"][0] ^= 1
	if _, err := decodeProjectBundle(writeZip(t, corruptSource)); err == nil || !strings.Contains(err.Error(), "손상") {
		t.Fatal("edited OBJ source did not fail its hash check", err)
	}
	unlisted := readZip(t)
	unlisted["../outside.json"] = []byte(`{}`)
	if _, err := decodeProjectBundle(writeZip(t, unlisted)); err == nil || !strings.Contains(err.Error(), "경로") {
		t.Fatal("archive traversal path was accepted", err)
	}
}

func TestBrowserPortableProjectBundleEndpoints(t *testing.T) {
	a, err := newStudio("127.0.0.1:8123", t.TempDir(), os.DirFS("../../web"))
	if err != nil {
		t.Fatal(err)
	}
	defer a.hostEngine.Close()
	defer a.closeJobs()
	handler := a.routes()
	request := func(method, path, contentType string, body []byte) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "http://"+a.host+path, bytes.NewReader(body))
		req.Host = a.host
		req.Header.Set("Content-Type", contentType)
		req.AddCookie(&http.Cookie{Name: a.cookieName(), Value: a.token})
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		return response
	}
	scene, err := json.Marshal(sample())
	if err != nil {
		t.Fatal(err)
	}
	encoded := request(http.MethodPost, "/api/project/bundle", "application/json", scene)
	if encoded.Code != http.StatusOK || encoded.Header().Get("Content-Type") != "application/zip" {
		t.Fatalf("bundle endpoint returned %d: %s", encoded.Code, encoded.Body.String())
	}
	decoded := request(http.MethodPost, "/api/project/unbundle", "application/zip", encoded.Body.Bytes())
	if decoded.Code != http.StatusOK {
		t.Fatalf("unbundle endpoint returned %d: %s", decoded.Code, decoded.Body.String())
	}
	var got Scene
	if err := json.Unmarshal(decoded.Body.Bytes(), &got); err != nil || !reflect.DeepEqual(got, sample()) {
		t.Fatalf("browser archive round trip changed the scene: %v", err)
	}

	texturedMesh, image := texturedMeshAssetFixture(t)
	texturedProject := baseColorProjectFixture(t, gameProjectBaseColorAssetsVersion)
	texturedProject.Assets = []Asset{texturedMesh, image}
	texturedProject.Levels[0].Scene.Objects = append(texturedProject.Levels[0].Scene.Objects, Object{
		ID: "textured_rock", Name: "바위", Type: "rock", Scale: 1, AssetID: texturedMesh.ID,
	})
	texturedProject.ProjectFunctions = []LogicFunction{{
		ID: "browser_bonus", Name: "브라우저 보너스", Parameters: []LogicParameter{{ID: "amount", Name: "수량", Type: "number"}},
		Locals: []LogicLocal{}, ReturnType: "number", Actions: []LogicAction{{Type: "return", Value: json.RawMessage(`{"kind":"operation","op":"add","args":[{"kind":"parameter","parameter":"amount"},2.0]}`)}},
	}}
	texturedProject.promoteVersion()
	texturedRaw, err := json.Marshal(texturedProject)
	if err != nil {
		t.Fatal("marshal single-level textured project:", err)
	}
	texturedArchive := request(http.MethodPost, "/api/project/bundle", "application/json", texturedRaw)
	if texturedArchive.Code != http.StatusOK {
		t.Fatalf("single-level textured project bundle returned %d: %s", texturedArchive.Code, texturedArchive.Body.String())
	}
	texturedDecoded := request(http.MethodPost, "/api/project/unbundle", "application/zip", texturedArchive.Body.Bytes())
	var reopenedTextureProject GameProject
	if texturedDecoded.Code != http.StatusOK {
		t.Fatalf("single-level textured bundle unbundle returned %d: %s", texturedDecoded.Code, texturedDecoded.Body.String())
	}
	if err := json.Unmarshal(texturedDecoded.Body.Bytes(), &reopenedTextureProject); err != nil {
		t.Fatal("unmarshal single-level textured project envelope:", err)
	}
	if len(reopenedTextureProject.Levels) != 1 || len(reopenedTextureProject.Assets) != 2 || reopenedTextureProject.Assets[0].BaseColorImageID != image.ID || reopenedTextureProject.Assets[0].UVOrigin != "top-left" {
		t.Fatalf("single-level textured bundle did not preserve the project envelope: project=%+v", reopenedTextureProject)
	}
	if len(reopenedTextureProject.ProjectFunctions) != 1 || reopenedTextureProject.ProjectFunctions[0].ID != "browser_bonus" {
		t.Fatalf("portable browser project did not preserve the shared function signature: %+v", reopenedTextureProject.ProjectFunctions)
	}
	current, err := a.readProject()
	if err != nil {
		t.Fatal("read initial autosave project:", err)
	}
	projectSave, err := json.Marshal(map[string]any{"game": reopenedTextureProject, "baseRevision": current.Revision})
	if err != nil {
		t.Fatal("marshal browser project autosave:", err)
	}
	autosaved := request(http.MethodPut, "/api/project", "application/json", projectSave)
	if autosaved.Code != http.StatusOK {
		t.Fatalf("single-level textured browser project autosave returned %d: %s", autosaved.Code, autosaved.Body.String())
	}
	loaded, err := a.readProject()
	if err != nil || loaded.Game == nil || len(loaded.Game.ProjectFunctions) != 1 || loaded.Game.ProjectFunctions[0].Name != "브라우저 보너스" {
		t.Fatalf("browser autosave lost project function definitions: game=%+v err=%v", loaded.Game, err)
	}
	unchanged := *loaded.Game
	unchanged.Name = "브라우저 편집"
	unchanged.ProjectFunctions = cloneFunctions(loaded.Game.ProjectFunctions)
	unchanged.ProjectFunctions[0].Actions[0].Value = json.RawMessage(`{"kind":"operation","op":"add","args":[{"kind":"parameter","parameter":"amount"},2]}`)
	unchangedSave, err := json.Marshal(map[string]any{"game": unchanged, "baseRevision": loaded.Revision})
	if err != nil {
		t.Fatal("marshal browser edit with preserved function:", err)
	}
	unchangedResponse := request(http.MethodPut, "/api/project", "application/json", unchangedSave)
	if unchangedResponse.Code != http.StatusOK {
		t.Fatalf("browser project edit rejected preserved shared function: %d %s", unchangedResponse.Code, unchangedResponse.Body.String())
	}
	loaded, err = a.readProject()
	if err != nil || loaded.Game == nil || len(loaded.Game.ProjectFunctions) != 1 || len(loaded.Game.ProjectFunctions[0].Actions) != 1 || !bytes.Contains(loaded.Game.ProjectFunctions[0].Actions[0].Value, []byte("2.0")) {
		t.Fatalf("read preserved browser project: game=%+v err=%v", loaded.Game, err)
	}
	loaded.Game.ProjectFunctions[0].Name = "변조 시도"
	changedFunctions, err := json.Marshal(map[string]any{"game": loaded.Game, "baseRevision": loaded.Revision})
	if err != nil {
		t.Fatal("marshal modified function request:", err)
	}
	changedResponse := request(http.MethodPut, "/api/project", "application/json", changedFunctions)
	if changedResponse.Code != http.StatusConflict || !strings.Contains(changedResponse.Body.String(), "프로젝트 함수 정의") {
		t.Fatalf("browser save allowed a project-function edit: %d %s", changedResponse.Code, changedResponse.Body.String())
	}

	multiLevelProject := browserMultiLevelFixture(t)
	multiLevelRaw, err := json.Marshal(multiLevelProject)
	if err != nil {
		t.Fatal(err)
	}
	multiLevelArchive := request(http.MethodPost, "/api/project/bundle", "application/json", multiLevelRaw)
	if multiLevelArchive.Code != http.StatusOK || multiLevelArchive.Header().Get("Content-Type") != "application/zip" {
		t.Fatalf("multi-level bundle endpoint returned %d: %s", multiLevelArchive.Code, multiLevelArchive.Body.String())
	}
	multiLevelDecoded := request(http.MethodPost, "/api/project/unbundle", "application/zip", multiLevelArchive.Body.Bytes())
	var multiLevelGot GameProject
	if multiLevelDecoded.Code != http.StatusOK || json.Unmarshal(multiLevelDecoded.Body.Bytes(), &multiLevelGot) != nil || !reflect.DeepEqual(multiLevelGot, multiLevelProject) {
		t.Fatalf("browser archive round trip changed multi-level project: code=%d body=%s", multiLevelDecoded.Code, multiLevelDecoded.Body.String())
	}

	fullProject := projectBundleFixture(t)
	fullArchive, err := encodeProjectBundle(fullProject)
	if err != nil {
		t.Fatal(err)
	}
	rejected := request(http.MethodPost, "/api/project/unbundle", "application/zip", fullArchive)
	if rejected.Code != http.StatusUnprocessableEntity || !strings.Contains(rejected.Body.String(), "OBJ 원본") {
		t.Fatalf("browser editor did not explain why advanced multi-level project is unsupported: %d %s", rejected.Code, rejected.Body.String())
	}

	sourceProject := singleLevel(sample())
	sourceProject.Assets = []Asset{{ID: "asset-mesh", Name: "메시", Model: triangleAsset()}}
	sourceProject.AssetSources = map[string]string{"asset-mesh": "v 0 0 0\nv 1 0 0\nv 0 1 0\nf 1 2 3\n"}
	sourceProject.Version = gameProjectAssetSourceVersion
	sourceRaw, err := sourceProject.portable()
	if err != nil {
		t.Fatal("source-bearing single-scene project failed to serialize:", err)
	}
	sourceArchive, err := encodeProjectBundle(sourceRaw)
	if err != nil {
		t.Fatal("source-bearing single-scene bundle failed to encode:", err)
	}
	sourceRejected := request(http.MethodPost, "/api/project/unbundle", "application/zip", sourceArchive)
	if sourceRejected.Code != http.StatusUnprocessableEntity || !strings.Contains(sourceRejected.Body.String(), "OBJ 원본") {
		t.Fatalf("browser editor silently discarded source OBJ data: code=%d body=%s", sourceRejected.Code, sourceRejected.Body.String())
	}
}
