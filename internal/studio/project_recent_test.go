package studioapp

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestRecentProjectsMovesToFrontAndLimitsHistory(t *testing.T) {
	dir := t.TempDir()
	spacedPath := filepath.Join(dir, "  project name  .vibereal")
	spaced, err := rememberRecentProject(dir, spacedPath, "공백 프로젝트", false)
	if err != nil || len(spaced) != 1 || spaced[0].Path != filepath.Clean(spacedPath) {
		t.Fatalf("valid path whitespace was changed: projects=%+v err=%v", spaced, err)
	}
	for i := 0; i < maxRecentProjects+3; i++ {
		path := filepath.Join(dir, "프로젝트", string(rune('가'+i))+".vibereal")
		if _, err := rememberRecentProject(dir, path, "프로젝트 "+string(rune('가'+i)), false); err != nil {
			t.Fatal(err)
		}
	}
	recent := loadRecentProjects(dir)
	if len(recent) != maxRecentProjects || recent[0].Name != "프로젝트 "+string(rune('가'+maxRecentProjects+2)) {
		t.Fatalf("recent project limit/order: %+v", recent)
	}
	firstPath := recent[3].Path
	updated, err := rememberRecentProject(dir, firstPath, "가장 최근 프로젝트", true)
	if err != nil {
		t.Fatal(err)
	}
	if len(updated) != maxRecentProjects || updated[0].Path != firstPath || !updated[0].Directory || updated[0].Name != "가장 최근 프로젝트" {
		t.Fatalf("reopening did not move project to front/update kind: %+v", updated)
	}
	for _, item := range updated[1:] {
		if item.Path == firstPath {
			t.Fatal("same project path appeared twice")
		}
	}
}

func TestRecentProjectsIgnoresCorruptAndNonAbsoluteEntries(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(recentProjectsPath(dir), []byte(`{"projects":[{"path":"relative.vibereal","name":"bad"},`+`{"path":"/not-used.vibereal","name":"good"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got := loadRecentProjects(dir)
	if len(got) != 1 || got[0].Path != filepath.Clean("/not-used.vibereal") {
		t.Fatalf("invalid recent entries were retained: %+v", got)
	}
	if err := os.WriteFile(recentProjectsPath(dir), []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := loadRecentProjects(dir); len(got) != 0 {
		t.Fatalf("corrupt recent store was not ignored: %+v", got)
	}
	if err := os.WriteFile(recentProjectsPath(dir), []byte(strings.Repeat(" ", maxRecentProjectsBytes+1)), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := loadRecentProjects(dir); len(got) != 0 {
		t.Fatalf("oversized recent store was not ignored: %+v", got)
	}
}

func TestRecentProjectDesktopOpenSaveAndSwitchBetweenFileAndFolder(t *testing.T) {
	d := projectFunctionDesktop(t, singleLevel(sample()))
	if err := d.handle(desktopInput{Type: "save"}); err == nil || !strings.Contains(err.Error(), "다른 이름으로 저장") {
		t.Fatalf("save without an established project path should request Save As: %v", err)
	}
	filePath := filepath.Join(t.TempDir(), "휴일 프로젝트.vibereal")
	if err := d.handle(desktopInput{Type: "save", Path: filePath}); err != nil {
		t.Fatal("Save As failed:", err)
	}
	absoluteFilePath, err := filepath.Abs(filePath)
	if err != nil {
		t.Fatal(err)
	}
	if d.projectFilePath != absoluteFilePath || d.folderPath != "" {
		t.Fatalf("Save As did not establish the file location: file=%q folder=%q", d.projectFilePath, d.folderPath)
	}
	copyPath := filepath.Join(t.TempDir(), "복사본.vibereal")
	if err := d.handle(desktopInput{Type: "save", Path: copyPath}); err != nil {
		t.Fatal("Save As did not create a copy:", err)
	}
	absoluteCopyPath, err := filepath.Abs(copyPath)
	if err != nil {
		t.Fatal(err)
	}
	if d.projectFilePath != absoluteCopyPath {
		t.Fatalf("Save As did not switch the active file path: %q", d.projectFilePath)
	}
	if runtime.GOOS != "windows" {
		spacedPath := filepath.Join(t.TempDir(), "trailing-space.vibereal ")
		spacedDesktop := projectFunctionDesktop(t, singleLevel(sample()))
		if err := spacedDesktop.handle(desktopInput{Type: "save", Path: spacedPath}); err != nil {
			t.Fatal("Save As changed a valid trailing-space path:", err)
		}
		absoluteSpacedPath, err := filepath.Abs(spacedPath)
		if err != nil {
			t.Fatal(err)
		}
		absoluteSpacedPath = filepath.Clean(absoluteSpacedPath)
		if spacedDesktop.projectFilePath != absoluteSpacedPath {
			t.Fatalf("Save As trimmed a valid filename: got %q, want %q", spacedDesktop.projectFilePath, absoluteSpacedPath)
		}
		if _, err := os.Stat(absoluteSpacedPath); err != nil {
			t.Fatalf("Save As did not create the exact trailing-space path: %v", err)
		}
		if _, err := os.Stat(strings.TrimSpace(absoluteSpacedPath)); !os.IsNotExist(err) {
			t.Fatalf("Save As also created a path with trailing whitespace removed: stat err=%v", err)
		}
	}
	recent := loadRecentProjects(d.app.dir)
	if len(recent) != 2 || recent[0].Path != absoluteCopyPath || recent[0].Directory || recent[1].Path != absoluteFilePath {
		t.Fatalf("saved project not remembered: %+v", recent)
	}
	if err := d.handle(desktopInput{Type: "projectRename", Name: "저장 경로 유지"}); err != nil {
		t.Fatal(err)
	}
	if err := d.handle(desktopInput{Type: "save"}); err != nil {
		t.Fatal("Ctrl+S style save did not reuse the active project path:", err)
	}
	data, err := os.ReadFile(absoluteCopyPath)
	if err != nil {
		t.Fatal("save did not update the established project file:", err)
	}
	raw, err := decodeProjectBundle(data)
	if err != nil {
		t.Fatal(err)
	}
	project, err := parseProject(raw)
	if err != nil || project.Name != "저장 경로 유지" {
		t.Fatalf("saved project did not preserve the edited project: name=%q err=%v", project.Name, err)
	}
	originalData, err := os.ReadFile(absoluteFilePath)
	if err != nil {
		t.Fatal("Save As changed or removed its source project:", err)
	}
	originalRaw, err := decodeProjectBundle(originalData)
	originalProject, parseErr := parseProject(originalRaw)
	if err != nil || parseErr != nil || originalProject.Name == "저장 경로 유지" {
		t.Fatalf("Save As modified the source project: name=%q decode=%v parse=%v", originalProject.Name, err, parseErr)
	}

	opened := projectFunctionDesktop(t, singleLevel(sample()))
	if err := opened.handle(desktopInput{Type: "open", Path: absoluteCopyPath}); err != nil {
		t.Fatal("saved project could not be reopened:", err)
	}
	if opened.projectFilePath != absoluteCopyPath || opened.folderPath != "" {
		t.Fatalf("opened file path not retained: file=%q folder=%q", opened.projectFilePath, opened.folderPath)
	}
	if err := opened.handle(desktopInput{Type: "open", Path: filepath.Join(t.TempDir(), "missing.vibereal")}); err == nil {
		t.Fatal("missing recent file unexpectedly opened")
	}
	if opened.projectFilePath != absoluteCopyPath {
		t.Fatal("failed open changed the active project path")
	}

	directory := filepath.Join(t.TempDir(), "폴더 프로젝트")
	if err := opened.handle(desktopInput{Type: "saveDirectory", Path: directory}); err != nil {
		t.Fatal("folder Save As failed:", err)
	}
	if opened.projectFilePath != "" || opened.folderPath != directory {
		t.Fatalf("folder Save As did not switch path kind: file=%q folder=%q", opened.projectFilePath, opened.folderPath)
	}
	recent = loadRecentProjects(opened.app.dir)
	if len(recent) != 2 || recent[0].Path != directory || !recent[0].Directory || recent[1].Path != absoluteCopyPath {
		t.Fatalf("file and folder recent entries were not independent: %+v", recent)
	}
	if err := opened.handle(desktopInput{Type: "projectRename", Name: "폴더 경로 유지"}); err != nil {
		t.Fatal(err)
	}
	if err := opened.handle(desktopInput{Type: "save"}); err != nil {
		t.Fatal("Save did not reuse the active project folder:", err)
	}
	folderRaw, err := decodeProjectDirectory(directory)
	if err != nil {
		t.Fatal("Save did not update the active project folder:", err)
	}
	folderProject, err := parseProject(folderRaw)
	if err != nil || folderProject.Name != "폴더 경로 유지" {
		t.Fatalf("saved folder did not retain the edit: name=%q err=%v", folderProject.Name, err)
	}
	if err := opened.commit(opened.project, "새 프로젝트 경로 초기화", "new"); err != nil {
		t.Fatal("new project commit failed:", err)
	}
	if opened.projectFilePath != "" || opened.folderPath != "" {
		t.Fatalf("new project retained a previous external path: file=%q folder=%q", opened.projectFilePath, opened.folderPath)
	}
}

type recentStateWriter struct {
	messages chan []byte
	buffer   bytes.Buffer
}

func (w *recentStateWriter) Write(data []byte) (int, error) {
	_, _ = w.buffer.Write(data)
	if bytes.Contains(data, []byte{'\n'}) {
		w.messages <- bytes.Clone(w.buffer.Bytes())
		w.buffer.Reset()
	}
	return len(data), nil
}

func TestRecentProjectStatePublishesPathAndHistory(t *testing.T) {
	d := projectFunctionDesktop(t, singleLevel(sample()))
	path := filepath.Join(t.TempDir(), "최근.vibereal")
	if _, err := rememberRecentProject(d.app.dir, path, "최근", false); err != nil {
		t.Fatal(err)
	}
	d.projectFilePath, _ = filepath.Abs(path)
	messages := make(chan []byte, 1)
	d.wire = newDesktopWriter(&recentStateWriter{messages: messages})
	t.Cleanup(func() {
		d.wire.mu.Lock()
		d.wire.stopping = true
		d.wire.mu.Unlock()
		d.wire.signal()
		<-d.wire.done
	})
	d.state("")
	raw := <-messages
	var packet fields
	if err := json.Unmarshal(raw, &packet); err != nil {
		t.Fatalf("state JSON %q: %v", raw, err)
	}
	encoded, err := json.Marshal(packet["recentProjects"])
	var recent []recentProject
	if err == nil {
		err = json.Unmarshal(encoded, &recent)
	}
	if err != nil || packet["projectFilePath"] != d.projectFilePath || !reflect.DeepEqual(recent, loadRecentProjects(d.app.dir)) {
		t.Fatalf("state did not expose current and recent project locations: %+v", packet)
	}
}

func TestNativeRecentProjectMenusUseHostProjectPaths(t *testing.T) {
	cases := map[string][]string{
		"../../native/desktop/macos/Studio.m": {
			"saveProjectAs:", "openRecentProject:", "@\"type\" : @\"save\"", "@\"projectFilePath\"",
			"@\"recentProjects\"", "@\"openDirectory\"",
		},
		"../../native/desktop/windows/main.cpp": {
			"SaveAs", "RecentProjectFirst", "refreshRecentProjectsMenu()", "projectFilePath", "recentProjects",
			"\"openDirectory\" : \"open\"",
		},
	}
	for path, markers := range cases {
		source, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, marker := range markers {
			if !strings.Contains(string(source), marker) {
				t.Errorf("%s is missing native project path wiring %q", path, marker)
			}
		}
	}
}
