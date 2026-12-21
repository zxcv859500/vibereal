package studioapp

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

func projectBundleFileMap(t *testing.T, raw json.RawMessage) map[string][]byte {
	t.Helper()
	entries, err := encodeProjectBundleFiles(raw)
	if err != nil {
		t.Fatal(err)
	}
	files := make(map[string][]byte, len(entries))
	for _, entry := range entries {
		files[entry.name] = bytes.Clone(entry.data)
	}
	return files
}

func TestProjectBundleRepairsMissingOrCorruptImportedAssets(t *testing.T) {
	for _, test := range []struct {
		name    string
		corrupt func(map[string][]byte)
	}{
		{name: "missing asset file", corrupt: func(files map[string][]byte) { delete(files, "assets/asset-mesh.json") }},
		{name: "hash mismatch", corrupt: func(files map[string][]byte) { files["assets/asset-mesh.json"] = []byte(`{"broken":true}`) }},
	} {
		t.Run(test.name, func(t *testing.T) {
			raw := projectBundleFixture(t)
			files := projectBundleFileMap(t, raw)
			test.corrupt(files)
			original := make(map[string][]byte, len(files))
			for name, data := range files {
				original[name] = bytes.Clone(data)
			}
			calls := 0
			opened, repaired, err := decodeProjectBundleFilesWithRepair(files, func(source, name string) (Mesh, error) {
				calls++
				if source == "" || name != "삼각형.obj" {
					t.Fatalf("OBJ repair did not receive preserved source metadata: name=%q source bytes=%d", name, len(source))
				}
				return triangleAsset(), nil
			})
			if err != nil || calls != 1 || len(repaired) != 1 || repaired[0] != "assets/asset-mesh.json" {
				t.Fatalf("bundle resource repair failed: repaired=%v calls=%d err=%v", repaired, calls, err)
			}
			loaded, err := parseProject(opened)
			if err != nil || len(loaded.Assets) != 1 || loaded.Assets[0].Name != "돌기둥" || loaded.Assets[0].Model.Name != "삼각형.obj" {
				t.Fatalf("repair changed the project asset identity or labels: %#v err=%v", loaded.Assets, err)
			}
			for name, data := range original {
				if !bytes.Equal(files[name], data) {
					t.Fatalf("failed or successful repair mutated the source file map at %q", name)
				}
			}
		})
	}
}

func TestProjectBundleAssetRepairWorksForArchiveAndDirectoryInputs(t *testing.T) {
	raw := projectBundleFixture(t)
	archive, err := encodeProjectBundle(raw)
	if err != nil {
		t.Fatal(err)
	}
	reader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		t.Fatal(err)
	}
	files := make(map[string][]byte)
	for _, entry := range reader.File {
		if entry.Name == "assets/asset-mesh.json" {
			continue
		}
		opened, err := entry.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, readErr := io.ReadAll(opened)
		closeErr := opened.Close()
		if readErr != nil || closeErr != nil {
			t.Fatal(readErr, closeErr)
		}
		files[entry.Name] = data
	}
	if _, repaired, err := decodeProjectBundleWithRepair(encodeTestZip(t, files), func(source, name string) (Mesh, error) {
		return triangleAsset(), nil
	}); err != nil || len(repaired) != 1 {
		t.Fatalf("damaged .vibereal archive did not repair its imported mesh: repaired=%v err=%v", repaired, err)
	}

	directory := filepath.Join(t.TempDir(), "Project")
	if err := writeProjectDirectory(directory, raw); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(directory, "assets", "asset-mesh.json")); err != nil {
		t.Fatal(err)
	}
	directoryFiles, err := readProjectDirectoryFiles(directory)
	if err != nil {
		t.Fatal(err)
	}
	opened, repaired, err := decodeProjectBundleFilesWithRepair(directoryFiles, func(source, name string) (Mesh, error) {
		return triangleAsset(), nil
	})
	if err != nil || len(repaired) != 1 {
		t.Fatalf("damaged project folder did not repair its imported mesh: repaired=%v err=%v", repaired, err)
	}
	loaded, err := parseProject(opened)
	if err != nil || loaded.Name != "이어지는 세계" {
		t.Fatalf("repaired folder did not reopen the project: name=%q err=%v", loaded.Name, err)
	}
}

func TestDesktopOpenDirectoryRepairsAssetThroughOBJWorker(t *testing.T) {
	project, err := parseProject(projectBundleFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	project.Assets[0].Tags = []string{"environment", "weathered stone"}
	project.promoteVersion()
	raw, err := project.portable()
	if err != nil {
		t.Fatal("encode project repair fixture:", err)
	}
	d := projectFunctionDesktop(t, singleLevel(sample()))
	ctx, cancel := context.WithCancel(context.Background())
	d.ctx = ctx
	d.app.jobSlots = make(chan struct{}, 4)
	t.Cleanup(cancel)

	directory := filepath.Join(t.TempDir(), "Project")
	if err := writeProjectDirectory(directory, raw); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(directory, "assets", "asset-mesh.json")); err != nil {
		t.Fatal(err)
	}
	if err := d.handle(desktopInput{Type: "openDirectory", Path: directory}); err != nil {
		t.Fatal("desktop did not repair an imported mesh through the real OBJ worker:", err)
	}
	if d.project.Name != project.Name || !reflect.DeepEqual(d.project.Levels, project.Levels) || !reflect.DeepEqual(d.project.AssetSources, project.AssetSources) || len(d.project.Assets) != 1 || d.project.Assets[0].ID != "asset-mesh" || d.project.Assets[0].Name != "돌기둥" || d.project.Assets[0].Model.Name != "삼각형.obj" || !reflect.DeepEqual(d.project.Assets[0].Tags, project.Assets[0].Tags) {
		t.Fatalf("desktop repair changed project data or asset identity: assets=%#v", d.project.Assets)
	}
	if err := d.project.Assets[0].Model.validate(); err != nil {
		t.Fatalf("OBJ worker returned an invalid recovered mesh: %v", err)
	}
	assetPath := filepath.Join(directory, "assets", "asset-mesh.json")
	if _, err := os.Stat(assetPath); !os.IsNotExist(err) {
		t.Fatalf("opening the project changed the source folder before an explicit save: %v", err)
	}
	if err := d.handle(desktopInput{Type: "saveDirectory", Path: directory}); err != nil {
		t.Fatal("repaired folder could not be saved back to its unchanged source path:", err)
	}
	if _, err := decodeProjectDirectory(directory); err != nil {
		t.Fatalf("saved repair did not restore a strictly valid project folder: %v", err)
	}
}

func TestDesktopOpenDirectoryLeavesCurrentProjectWhenAssetCannotBeRepaired(t *testing.T) {
	d := projectFunctionDesktop(t, singleLevel(sample()))
	before := d.project
	directory := filepath.Join(t.TempDir(), "Project")
	if err := writeProjectDirectory(directory, projectBundleFixture(t)); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"assets/asset-mesh.json", "sources/asset-mesh.obj"} {
		if err := os.Remove(filepath.Join(directory, filepath.FromSlash(name))); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.handle(desktopInput{Type: "openDirectory", Path: directory}); err == nil || !strings.Contains(err.Error(), "assets/asset-mesh.json") || !strings.Contains(err.Error(), "sources/asset-mesh.obj") {
		t.Fatalf("failed repair did not identify both resources: %v", err)
	}
	if !reflect.DeepEqual(d.project, before) {
		t.Fatal("unrepairable project partially replaced the currently open project")
	}
}

func TestDesktopSaveDirectoryPreservesChangesMadeAfterOpening(t *testing.T) {
	d := projectFunctionDesktop(t, singleLevel(sample()))
	ctx, cancel := context.WithCancel(context.Background())
	d.ctx = ctx
	d.app.jobSlots = make(chan struct{}, 4)
	t.Cleanup(cancel)
	directory := filepath.Join(t.TempDir(), "Project")
	if err := writeProjectDirectory(directory, projectBundleFixture(t)); err != nil {
		t.Fatal(err)
	}
	if err := d.handle(desktopInput{Type: "openDirectory", Path: directory}); err != nil {
		t.Fatal(err)
	}
	extraPath := filepath.Join(directory, "notes.txt")
	if err := os.WriteFile(extraPath, []byte("external change"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := d.handle(desktopInput{Type: "saveDirectory", Path: directory}); err == nil || !strings.Contains(err.Error(), "열 때와 달라") {
		t.Fatalf("save overwrote a folder changed after open: %v", err)
	}
	if contents, err := os.ReadFile(extraPath); err != nil || string(contents) != "external change" {
		t.Fatalf("external file was changed by rejected save: %q %v", contents, err)
	}
}

func TestProjectDirectorySavePreservesChangesDuringReplacement(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "Project")
	raw := projectBundleFixture(t)
	if err := writeProjectDirectory(directory, raw); err != nil {
		t.Fatal(err)
	}
	originalFiles, err := readProjectDirectoryFiles(directory)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := projectDirectoryFingerprint(originalFiles)
	const externalContents = "written while save was staging"
	err = writeProjectDirectoryWithSnapshotAfterBackupRename(directory, raw, snapshot, func(backup string) error {
		return os.WriteFile(filepath.Join(backup, "notes.txt"), []byte(externalContents), 0o600)
	})
	if err == nil || !strings.Contains(err.Error(), "열 때와 달라") || !strings.Contains(err.Error(), "복구했습니다") {
		t.Fatalf("save did not reject and restore a folder changed during replacement: %v", err)
	}
	if contents, err := os.ReadFile(filepath.Join(directory, "notes.txt")); err != nil || string(contents) != externalContents {
		t.Fatalf("external file was lost or changed after rejected save: %q %v", contents, err)
	}
	for name, expected := range originalFiles {
		contents, err := os.ReadFile(filepath.Join(directory, filepath.FromSlash(name)))
		if err != nil || !bytes.Equal(contents, expected) {
			t.Fatalf("original project file %q was not restored: %v", name, err)
		}
	}
}

func TestProjectAssetRepairReportsUnrecoverablePaths(t *testing.T) {
	files := projectBundleFileMap(t, projectBundleFixture(t))
	delete(files, "assets/asset-mesh.json")
	delete(files, "sources/asset-mesh.obj")
	_, _, err := decodeProjectBundleFilesWithRepair(files, func(string, string) (Mesh, error) {
		t.Fatal("repair ran without an OBJ source")
		return Mesh{}, nil
	})
	if err == nil || !strings.Contains(err.Error(), "assets/asset-mesh.json") || !strings.Contains(err.Error(), "sources/asset-mesh.obj") {
		t.Fatalf("missing source did not identify the damaged asset and unavailable backup: %v", err)
	}

	files = projectBundleFileMap(t, projectBundleFixture(t))
	delete(files, "levels/level-start.json")
	_, _, err = decodeProjectBundleFilesWithRepair(files, func(string, string) (Mesh, error) {
		t.Fatal("asset repair ran before the missing level was diagnosed")
		return Mesh{}, nil
	})
	if err == nil || !strings.Contains(err.Error(), "levels/level-start.json") {
		t.Fatalf("missing level diagnostic did not identify its path: %v", err)
	}
}

func TestProjectBundleRepairUsesLegacyNameFallback(t *testing.T) {
	files := projectBundleFileMap(t, projectBundleFixture(t))
	var manifest projectBundleManifest
	if err := json.Unmarshal(files["manifest.json"], &manifest); err != nil {
		t.Fatal(err)
	}
	manifest.Assets[0].Name = ""
	manifest.Assets[0].SourceName = ""
	files["manifest.json"], _ = json.Marshal(manifest)
	delete(files, "assets/asset-mesh.json")
	opened, repaired, err := decodeProjectBundleFilesWithRepair(files, func(source, name string) (Mesh, error) {
		if name != "asset-mesh.obj" {
			t.Fatalf("legacy archive name fallback changed: got %q", name)
		}
		return Mesh{Name: name, Vertices: []float64{0, 0, 0, 1, 0, 0, 0, 1, 0}, Indices: []int{0, 1, 2}}, nil
	})
	if err != nil || len(repaired) != 1 {
		t.Fatalf("legacy bundle was not repaired: %v %v", repaired, err)
	}
	project, err := parseProject(opened)
	if err != nil || project.Assets[0].Name != "asset-mesh" {
		t.Fatalf("legacy repair did not use a valid fallback label: %#v %v", project.Assets, err)
	}
}

func encodeTestZip(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		data := files[name]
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
