package studioapp

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"golang.org/x/text/unicode/norm"
)

func projectWithAssetBundleFolder(t *testing.T) GameProject {
	t.Helper()
	project, err := parseProject(projectBundleFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	project.Assets[0].BundleFolder = "props/wood"
	project.promoteVersion()
	if err := project.validate(); err != nil {
		t.Fatal("project with nested asset folder is invalid:", err)
	}
	return project
}

func TestProjectAssetBundleFolderMovesAssetAndSourceTogether(t *testing.T) {
	project := projectWithAssetBundleFolder(t)
	raw, err := project.portable()
	if err != nil {
		t.Fatal(err)
	}
	archive, err := encodeProjectBundle(raw)
	if err != nil {
		t.Fatal("encode nested asset bundle:", err)
	}
	reader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{
		"assets/props/wood/asset-mesh.json": false,
		"sources/props/wood/asset-mesh.obj": false,
	}
	for _, file := range reader.File {
		if _, ok := want[file.Name]; ok {
			want[file.Name] = true
		}
	}
	for name, present := range want {
		if !present {
			t.Fatalf("nested bundle member %q is missing", name)
		}
	}
	decoded, err := decodeProjectBundle(archive)
	if err != nil {
		t.Fatal("decode nested bundle:", err)
	}
	loaded, err := parseProject(decoded)
	if err != nil || !reflect.DeepEqual(loaded, project) {
		t.Fatalf("bundle round trip changed asset folder, ID, source, or references: err=%v", err)
	}

	directory := filepath.Join(t.TempDir(), "project.vibereal")
	if err := writeProjectDirectory(directory, raw); err != nil {
		t.Fatal("write nested project directory:", err)
	}
	for _, name := range []string{"assets/props/wood/asset-mesh.json", "sources/props/wood/asset-mesh.obj"} {
		if _, err := os.Stat(filepath.Join(directory, filepath.FromSlash(name))); err != nil {
			t.Fatalf("nested project file %q is missing: %v", name, err)
		}
	}
	opened, err := decodeProjectDirectory(directory)
	if err != nil {
		t.Fatal("open nested project directory:", err)
	}
	openedProject, err := parseProject(opened)
	if err != nil || !reflect.DeepEqual(openedProject, project) {
		t.Fatalf("project directory round trip changed asset data: err=%v", err)
	}
	project.Assets[0].BundleFolder = ""
	defaultRaw, err := project.portable()
	if err != nil {
		t.Fatal("marshal project after moving asset back to the default folder:", err)
	}
	if err := writeProjectDirectory(directory, defaultRaw); err != nil {
		t.Fatal("replace nested project directory after moving asset back:", err)
	}
	if _, err := os.Stat(filepath.Join(directory, "assets", "props", "wood", "asset-mesh.json")); !os.IsNotExist(err) {
		t.Fatalf("old nested asset file remained after saving its new location: %v", err)
	}
}

func TestProjectAssetBundleFolderValidationAndNestedRepair(t *testing.T) {
	for _, folder := range []string{"", "props", "props/wood", "환경/소품/바위"} {
		if err := validateProjectAssetBundleFolder(folder); err != nil {
			t.Errorf("valid folder %q rejected: %v", folder, err)
		}
	}
	for _, folder := range []string{"../escape", "/absolute", "props//wood", `props\\wood`, "a/b/c/d/e", "CON", "COM¹", "LPT²", "folder.", " bad", "bad ", "bad:name", string([]byte{'a', 0x7f})} {
		if err := validateProjectAssetBundleFolder(folder); err == nil {
			t.Errorf("invalid folder %q accepted", folder)
		}
	}

	files := projectBundleFileMap(t, mustPortableProject(t, projectWithAssetBundleFolder(t)))
	assetPath := "assets/props/wood/asset-mesh.json"
	delete(files, assetPath)
	opened, repaired, err := decodeProjectBundleFilesWithRepair(files, func(source, name string) (Mesh, error) {
		if source == "" || name != "삼각형.obj" {
			t.Fatalf("nested repair lost the matching OBJ source: name=%q source=%q", name, source)
		}
		return triangleAsset(), nil
	})
	if err != nil || len(repaired) != 1 || repaired[0] != assetPath {
		t.Fatalf("nested asset did not repair at its original bundle path: repaired=%v err=%v", repaired, err)
	}
	project, err := parseProject(opened)
	if err != nil || project.Assets[0].BundleFolder != "props/wood" || project.AssetSources["asset-mesh"] == "" {
		t.Fatalf("nested asset repair lost its folder or source: project=%+v err=%v", project.Assets, err)
	}
}

func TestProjectAssetBundleFoldersRejectFilesystemPathCollisions(t *testing.T) {
	tests := []struct {
		name         string
		firstFolder  string
		secondFolder string
		secondID     string
		addOBJSource bool
	}{
		{name: "case-only folder", firstFolder: "props", secondFolder: "Props", secondID: "asset-other"},
		{name: "nested case-only folder", firstFolder: "props/wood", secondFolder: "props/Wood", secondID: "asset-other"},
		{name: "case-only shared prefix", firstFolder: "props", secondFolder: "Props/wood", secondID: "asset-other"},
		{name: "unicode normalization", firstFolder: "café", secondFolder: "cafe\u0301", secondID: "asset-other"},
		{name: "case-only asset filename", firstFolder: "props", secondFolder: "props", secondID: "ASSET-MESH"},
		{name: "asset file used as folder", firstFolder: "", secondFolder: "asset-mesh.json/child", secondID: "asset-other"},
		{name: "OBJ source file used as folder", firstFolder: "", secondFolder: "asset-mesh.obj/child", secondID: "asset-other", addOBJSource: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			project := projectWithAssetBundleFolder(t)
			project.Assets[0].BundleFolder = tt.firstFolder
			second := project.Assets[0]
			second.ID = tt.secondID
			second.BundleFolder = tt.secondFolder
			project.Assets = append(project.Assets, second)
			if tt.addOBJSource {
				if project.AssetSources == nil {
					project.AssetSources = map[string]string{}
				}
				project.AssetSources[second.ID] = project.AssetSources[project.Assets[0].ID]
			}
			if err := project.validate(); err == nil {
				t.Fatal("case-insensitive filesystem path collision was accepted")
			}
			raw, err := project.marshalProjectCore()
			if err != nil {
				t.Fatal("marshal collision fixture:", err)
			}
			directory := filepath.Join(t.TempDir(), "case-collision.vibereal")
			if err := writeProjectDirectory(directory, raw); err == nil {
				t.Fatal("saved project directory with filesystem path collisions")
			}
			if _, err := os.Stat(directory); !os.IsNotExist(err) {
				t.Fatalf("rejected project directory left output behind: %v", err)
			}
		})
	}

	t.Run("exact shared folder remains valid", func(t *testing.T) {
		project := projectWithAssetBundleFolder(t)
		project.Assets[0].BundleFolder = "props/wood"
		second := project.Assets[0]
		second.ID = "asset-other"
		project.Assets = append(project.Assets, second)
		if err := project.validate(); err != nil {
			t.Fatalf("exactly shared folder was rejected: %v", err)
		}
	})

	t.Run("legacy default paths remain valid", func(t *testing.T) {
		project := projectWithAssetBundleFolder(t)
		project.Version = gameProjectBaseColorAssetsVersion
		project.Assets[0].BundleFolder = ""
		second := project.Assets[0]
		second.ID = "ASSET-MESH"
		project.Assets = append(project.Assets, second)
		if err := project.validate(); err != nil {
			t.Fatalf("legacy case-sensitive bundle with default paths was rejected: %v", err)
		}
	})

	if norm.NFC.String("cafe\u0301") != "café" {
		t.Fatal("test fixture does not form a canonical-equivalent Unicode pair")
	}
}

func mustPortableProject(t *testing.T, project GameProject) json.RawMessage {
	t.Helper()
	raw, err := project.portable()
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestProjectAssetBundleFolderRequiresFormat22AndRoundTrips(t *testing.T) {
	project, err := parseProject(projectBundleFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	project.Assets[0].BundleFolder = "props/wood"
	project.Version = gameProjectBaseColorAssetsVersion
	if err := project.validate(); err == nil {
		t.Fatal("format 21 accepted asset storage-folder metadata")
	}
	project.Version = gameProjectAssetBundleFoldersVersion
	if err := project.validate(); err != nil {
		t.Fatal("format 22 rejected asset storage-folder metadata:", err)
	}
	raw, err := project.marshalProjectCore()
	if err != nil {
		t.Fatal("marshal format 22 asset folder:", err)
	}
	loaded, err := parseProject(raw)
	if err != nil || loaded.Version != gameProjectAssetBundleFoldersVersion || loaded.Assets[0].BundleFolder != "props/wood" {
		t.Fatalf("format 22 core round trip changed storage folder: version=%d folder=%q err=%v", loaded.Version, loaded.Assets[0].BundleFolder, err)
	}
	if err := json.Unmarshal([]byte(`{"id":"asset-mesh","name":"mesh","model":{"name":"m","vertices":[0,0,0,1,0,0,0,1,0],"indices":[0,1,2]},"bundleFolder":null}`), &loaded.Assets[0]); err == nil {
		t.Fatal("null bundle folder was accepted")
	}
}

func TestProjectAssetBundleFolderCommandValidatesAndSupportsUndoRedo(t *testing.T) {
	project, err := parseProject(projectBundleFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	d := projectFunctionDesktop(t, project)
	assetID := d.project.Assets[0].ID
	baseVersion := d.project.Version
	levelRefs := make([]string, len(d.project.Levels))
	for i, level := range d.project.Levels {
		for _, object := range level.Scene.Objects {
			if object.AssetID != "" {
				levelRefs[i] = object.AssetID
			}
		}
	}
	source := d.project.AssetSources[assetID]
	if err := d.handle(desktopInput{Type: "assetStorageFolderSet", AssetID: assetID, BundleFolder: "props/wood", BaseProjectRevision: d.projectRevision}); err != nil {
		t.Fatal("set asset storage folder:", err)
	}
	assertFolder := func(want string) {
		t.Helper()
		wantVersion := baseVersion
		if want != "" {
			wantVersion = gameProjectAssetBundleFoldersVersion
			if wantVersion < baseVersion {
				wantVersion = baseVersion
			}
		}
		if d.project.Assets[0].BundleFolder != want || d.project.AssetSources[assetID] != source || d.project.Version != wantVersion {
			t.Fatalf("asset move changed folder/source/version unexpectedly: folder=%q sourceMatch=%v version=%d wantVersion=%d", d.project.Assets[0].BundleFolder, d.project.AssetSources[assetID] == source, d.project.Version, wantVersion)
		}
		for i, level := range d.project.Levels {
			got := ""
			for _, object := range level.Scene.Objects {
				if object.AssetID != "" {
					got = object.AssetID
				}
			}
			if got != levelRefs[i] {
				t.Fatalf("level %q asset reference changed to %q", level.ID, got)
			}
		}
	}
	assertFolder("props/wood")
	if err := d.handle(desktopInput{Type: "assetStorageFolderSet", AssetID: assetID, BundleFolder: "../escape", BaseProjectRevision: d.projectRevision}); err == nil {
		t.Fatal("path traversal was accepted")
	}
	if err := d.handle(desktopInput{Type: "assetStorageFolderSet", AssetID: assetID, BundleFolder: " folder", BaseProjectRevision: d.projectRevision}); err == nil {
		t.Fatal("edge whitespace was silently normalized instead of rejected")
	}
	if err := d.handle(desktopInput{Type: "assetStorageFolderSet", AssetID: assetID, BundleFolder: "other", BaseProjectRevision: "stale"}); err == nil {
		t.Fatal("stale asset-folder command was accepted")
	}
	assertFolder("props/wood")
	if err := d.handle(desktopInput{Type: "undo"}); err != nil {
		t.Fatal("undo asset-folder change:", err)
	}
	assertFolder("")
	if err := d.handle(desktopInput{Type: "redo"}); err != nil {
		t.Fatal("redo asset-folder change:", err)
	}
	assertFolder("props/wood")

	saved, err := d.app.readProject()
	if err != nil || saved.Game == nil {
		t.Fatal("moved asset folder was not saved as a project:", err)
	}
	if _, err := json.Marshal(saved.Game); err != nil {
		t.Fatal("saved project cannot be serialized:", err)
	}
	directory := filepath.Join(t.TempDir(), "command-project.vibereal")
	if err := d.handle(desktopInput{Type: "saveDirectory", Path: directory}); err != nil {
		t.Fatal("save relocated asset to project directory:", err)
	}
	opened, err := decodeProjectDirectory(directory)
	if err != nil {
		t.Fatal("reopen project after asset relocation:", err)
	}
	loaded, err := parseProject(opened)
	if err != nil || loaded.Assets[0].BundleFolder != "props/wood" || loaded.AssetSources[assetID] != source {
		t.Fatalf("desktop folder move did not persist across save and reopen: folder=%q err=%v", loaded.Assets[0].BundleFolder, err)
	}
}
