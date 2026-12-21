package studioapp

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDuplicateProjectBundleCreatesIndependentIdentityAndPreservesContent(t *testing.T) {
	raw := projectBundleFixture(t)
	originalRaw := append([]byte(nil), raw...)
	original, err := parseProject(raw)
	if err != nil {
		t.Fatal(err)
	}

	bundle, name, err := duplicateProjectBundle(raw)
	if err != nil {
		t.Fatal(err)
	}
	duplicatedRaw, err := decodeProjectBundle(bundle)
	if err != nil {
		t.Fatal(err)
	}
	duplicated, err := parseProject(duplicatedRaw)
	if err != nil {
		t.Fatal(err)
	}
	if duplicated.Name != duplicateProjectName(original.Name) || name != duplicated.Name {
		t.Fatalf("duplicate title = %q, name = %q", duplicated.Name, name)
	}
	if duplicated.Identity == nil || original.Identity == nil || duplicated.Identity.GameID == original.Identity.GameID {
		t.Fatalf("duplicate did not receive an independent game ID: source=%+v duplicate=%+v", original.Identity, duplicated.Identity)
	}
	duplicated.Identity = original.Identity
	duplicated.Name = original.Name
	canonical, err := duplicated.portable()
	if err != nil || !bytes.Equal(canonical, raw) {
		t.Fatalf("duplicate changed source project content beyond title and game identity: err=%v", err)
	}
	if !bytes.Equal(raw, originalRaw) {
		t.Fatal("duplicate operation changed source bytes")
	}
}

func TestArchiveProjectBundlePreservesIdentityAndContent(t *testing.T) {
	raw := projectBundleFixture(t)
	bundle, err := archiveProjectBundle(raw)
	if err != nil {
		t.Fatal(err)
	}
	archivedRaw, err := decodeProjectBundle(bundle)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(archivedRaw, raw) {
		t.Fatal("archive did not preserve the portable project document")
	}
}

func TestDesktopProjectDuplicateAndArchiveKeepActiveLocationAndRememberCopies(t *testing.T) {
	original, err := parseProject(projectBundleFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	d := projectFunctionDesktop(t, original)
	sourcePath := filepath.Join(t.TempDir(), "현재 프로젝트.vibereal")
	sourceBundle, err := archiveProjectBundle(d.document)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeAtomicFile(sourcePath, sourceBundle); err != nil {
		t.Fatal(err)
	}
	d.projectFilePath = sourcePath
	originalDocument := append([]byte(nil), d.document...)
	originalID := d.project.Identity.GameID
	if err := d.handle(desktopInput{Type: "archiveProject", Path: sourcePath}); err == nil {
		t.Fatal("archive was allowed to overwrite the active project")
	}

	duplicatePath := filepath.Join(t.TempDir(), "복사 프로젝트.vibereal")
	if err := d.handle(desktopInput{Type: "duplicateProject", Path: duplicatePath}); err != nil {
		t.Fatal("project duplicate failed:", err)
	}
	if d.projectFilePath != sourcePath || d.folderPath != "" || !bytes.Equal(d.document, originalDocument) || d.project.Identity.GameID != originalID {
		t.Fatal("duplicate changed the active project or its identity")
	}
	duplicateData, err := os.ReadFile(duplicatePath)
	if err != nil {
		t.Fatal(err)
	}
	duplicateRaw, err := decodeProjectBundle(duplicateData)
	if err != nil {
		t.Fatal(err)
	}
	duplicate, err := parseProject(duplicateRaw)
	if err != nil || duplicate.Identity == nil || duplicate.Identity.GameID == originalID || duplicate.Name != original.Name+duplicateProjectNameSuffix {
		t.Fatalf("duplicate project has wrong identity or name: project=%+v err=%v", duplicate.Identity, err)
	}

	archivePath := filepath.Join(t.TempDir(), "보관 프로젝트.vibereal")
	if err := d.handle(desktopInput{Type: "archiveProject", Path: archivePath}); err != nil {
		t.Fatal("project archive failed:", err)
	}
	if d.projectFilePath != sourcePath || d.folderPath != "" || !bytes.Equal(d.document, originalDocument) || d.project.Identity.GameID != originalID {
		t.Fatal("archive changed the active project or its identity")
	}
	archiveData, err := os.ReadFile(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	archiveRaw, err := decodeProjectBundle(archiveData)
	if err != nil {
		t.Fatal(err)
	}
	archived, err := parseProject(archiveRaw)
	if err != nil || archived.Identity == nil || archived.Identity.GameID != originalID {
		t.Fatalf("archive did not preserve the source game ID: project=%+v err=%v", archived.Identity, err)
	}
	recent := loadRecentProjects(d.app.dir)
	if len(recent) != 2 || recent[0].Path != archivePath || recent[0].Directory || recent[1].Path != duplicatePath || recent[1].Directory {
		t.Fatalf("duplicate and archive were not remembered in newest-first order: %+v", recent)
	}
}

func TestDesktopProjectArchiveKeepsActiveFolderLocation(t *testing.T) {
	project, err := parseProject(projectBundleFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	d := projectFunctionDesktop(t, project)
	folderPath := filepath.Join(t.TempDir(), "열린 프로젝트 폴더")
	d.folderPath = folderPath
	d.folderSnapshot = [32]byte{1}
	insideArchivePath := filepath.Join(folderPath, "보관본.vibereal")
	if err := d.handle(desktopInput{Type: "archiveProject", Path: insideArchivePath}); err == nil {
		t.Fatal("archive inside the active project folder was accepted")
	}
	if _, err := os.Stat(insideArchivePath); !os.IsNotExist(err) {
		t.Fatalf("archive inside the active project folder was written: stat err=%v", err)
	}
	archivePath := filepath.Join(t.TempDir(), "폴더 보관본.vibereal")
	if err := d.handle(desktopInput{Type: "archiveProject", Path: archivePath}); err != nil {
		t.Fatal("folder project archive failed:", err)
	}
	if d.folderPath != folderPath || d.projectFilePath != "" || d.folderSnapshot != [32]byte{1} {
		t.Fatal("archiving a project folder changed its active location or snapshot")
	}
	archive, err := os.ReadFile(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := decodeProjectBundle(archive)
	if err != nil || !bytes.Equal(decoded, d.document) {
		t.Fatalf("folder archive did not contain the active project: err=%v", err)
	}
}

func TestDesktopProjectCopyCommandsRejectPlayState(t *testing.T) {
	d := projectFunctionDesktop(t, singleLevel(sample()))
	d.run = "playing"
	for _, kind := range []string{"duplicateProject", "archiveProject"} {
		path := filepath.Join(t.TempDir(), kind+".vibereal")
		if err := d.handle(desktopInput{Type: kind, Path: path}); err == nil {
			t.Errorf("%s was allowed during play", kind)
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("%s created a file during play: stat err=%v", kind, err)
		}
	}
}

func TestProjectArchiveTargetRejectsCurrentLocationAndWrongExtension(t *testing.T) {
	activeFile := filepath.Join(t.TempDir(), "active.vibereal")
	activeFolder := filepath.Join(t.TempDir(), "active-project.vibereal")
	for name, input := range map[string]struct {
		path, activeFile, activeFolder string
	}{
		"same active file":           {activeFile, activeFile, ""},
		"same active folder":         {activeFolder, "", activeFolder},
		"inside active folder":       {filepath.Join(activeFolder, "copy.vibereal"), "", activeFolder},
		"nested active folder":       {filepath.Join(activeFolder, "nested", "copy.vibereal"), "", activeFolder},
		"wrong extension":            {filepath.Join(t.TempDir(), "copy.json"), "", ""},
		"empty":                      {"  ", "", ""},
		"outside active folder okay": {filepath.Join(filepath.Dir(activeFolder), "external.vibereal"), "", activeFolder},
	} {
		t.Run(name, func(t *testing.T) {
			path, err := projectArchiveTarget(input.path, input.activeFile, input.activeFolder)
			if name == "outside active folder okay" {
				if err != nil || path != input.path {
					t.Fatalf("external target rejected: path=%q err=%v", path, err)
				}
				return
			}
			if err == nil {
				t.Fatalf("unsafe archive target was accepted: %q", path)
			}
		})
	}
}

func TestProjectArchiveTargetRejectsSymlinkedFolderAlias(t *testing.T) {
	root := t.TempDir()
	activeFolder := filepath.Join(root, "Active Project")
	if err := os.Mkdir(activeFolder, 0o700); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(root, "folder-alias")
	if err := os.Symlink(activeFolder, alias); err != nil {
		t.Skipf("symlink creation is unavailable: %v", err)
	}
	target := filepath.Join(alias, "archive.vibereal")
	if path, err := projectArchiveTarget(target, "", activeFolder); err == nil {
		t.Fatalf("symlink alias to active folder was accepted: %q", path)
	}
}

func TestProjectArchiveTargetRejectsActiveFileAlias(t *testing.T) {
	root := t.TempDir()
	activeFile := filepath.Join(root, "active.vibereal")
	if err := os.WriteFile(activeFile, []byte("project"), 0o600); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(root, "active-alias.vibereal")
	if err := os.Symlink(activeFile, alias); err != nil {
		t.Skipf("symlink creation is unavailable: %v", err)
	}
	if path, err := projectArchiveTarget(alias, activeFile, ""); err == nil {
		t.Fatalf("symlink alias to active file was accepted: %q", path)
	}
}

func TestProjectArchiveTargetRejectsCaseAliasOnCaseInsensitiveVolume(t *testing.T) {
	root := t.TempDir()
	activeFolder := filepath.Join(root, "CaseSensitiveProject")
	if err := os.Mkdir(activeFolder, 0o700); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(root, strings.ToLower(filepath.Base(activeFolder)))
	activeInfo, err := os.Stat(activeFolder)
	if err != nil {
		t.Fatal(err)
	}
	aliasInfo, err := os.Stat(alias)
	if err != nil || !os.SameFile(activeInfo, aliasInfo) {
		t.Skip("temporary volume is case-sensitive")
	}
	target := filepath.Join(alias, "archive.vibereal")
	if path, err := projectArchiveTarget(target, "", activeFolder); err == nil {
		t.Fatalf("case alias to active folder was accepted: %q", path)
	}
}

func TestDuplicateProjectNameFitsProjectNameLimit(t *testing.T) {
	name := duplicateProjectName(strings.Repeat("가", 80))
	if !validName(name) || len([]rune(name)) != 80 || !strings.HasSuffix(name, duplicateProjectNameSuffix) {
		t.Fatalf("duplicate name is invalid or too long: %q (%d runes)", name, len([]rune(name)))
	}
	if got := duplicateProjectName("  "); got != "프로젝트"+duplicateProjectNameSuffix {
		t.Fatalf("empty project name fallback = %q", got)
	}
}

func TestNativeProjectDuplicateAndArchiveMenusUseHostCommands(t *testing.T) {
	cases := map[string][]string{
		"../../native/desktop/macos/Studio.m": {
			"duplicateProject:", "archiveProject:", "picker:@\"duplicateProject\"", "picker:@\"archiveProject\"", "[type isEqual:@\"duplicateProject\"] || [type isEqual:@\"archiveProject\"]) && _playing",
		},
		"../../native/desktop/windows/main.cpp": {
			"DuplicateProject", "ArchiveProject", "chooseFile(\"duplicateProject\")", "chooseFile(\"archiveProject\")", "action == \"archiveProject\") && isPlaying", "Vibereal 프로젝트 파일 (*.vibereal)",
		},
	}
	for path, markers := range cases {
		source, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, marker := range markers {
			if !strings.Contains(string(source), marker) {
				t.Errorf("%s is missing native copy/archive wiring %q", path, marker)
			}
		}
	}
}
