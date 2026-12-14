package studioapp

import (
	"bytes"
	"context"
	"encoding/json"
	"io/fs"
	"strings"
	"testing"
)

func TestEditorOpenProjectOption(t *testing.T) {
	for _, args := range [][]string{
		{"--open-project", `C:\Users\Creator\문 프로젝트.vibereal`},
		{"--open-project=/tmp/project.VIBEREAL"},
	} {
		options, err := parseEditorOptionsForPlatform(args, "windows")
		if err != nil || options.openProject == "" {
			t.Fatalf("parse %q: options=%+v err=%v", args, options, err)
		}
	}
	for _, args := range [][]string{
		{"--open-project"},
		{"--open-project="},
		{"--open-project", "project.json"},
		{"--open-project", "project.vibereal", "--open-project", "other.vibereal"},
		{"--open-project", "project.vibereal", "--serve"},
		{"--open-project", "project.vibereal", "--desktop-pipe"},
		{"--open-project", "project.vibereal", "--native-smoke"},
	} {
		if options, err := parseEditorOptionsForPlatform(args, "windows"); err == nil {
			t.Fatalf("accepted invalid open-project args %q: %+v", args, options)
		}
	}
}

func TestEditorOpenProjectRejectedOutsideWindows(t *testing.T) {
	args := []string{"--open-project", "project.vibereal"}
	for _, platform := range []string{"darwin", "linux"} {
		if options, err := parseEditorOptionsForPlatform(args, platform); err == nil || !strings.Contains(err.Error(), "Windows") {
			t.Fatalf("platform %q did not clearly reject --open-project: options=%+v err=%v", platform, options, err)
		}
	}
	var stdout, stderr bytes.Buffer
	started := false
	code := runEditorCommandWithStartupForPlatform(context.Background(), nil, args, &stdout, &stderr, "darwin",
		func(fs.FS, bool, string, int, bool, bool, string) error { started = true; return nil })
	if code != 2 || started || !strings.Contains(stderr.String(), "Windows") {
		t.Fatalf("macOS request was not rejected before startup: code=%d started=%v stderr=%q", code, started, stderr.String())
	}
}

func TestEditorOpenProjectReachesNativeStartup(t *testing.T) {
	const project = `C:\Users\Creator\Door & Key.vibereal`
	var got string
	startup := func(_ fs.FS, serve bool, _ string, _ int, pipe, smoke bool, openProject string) error {
		if serve || pipe || smoke {
			t.Fatalf("unexpected editor mode: serve=%v pipe=%v smoke=%v", serve, pipe, smoke)
		}
		got = openProject
		return nil
	}
	var stdout, stderr bytes.Buffer
	code := runEditorCommandWithStartupForPlatform(context.Background(), nil,
		[]string{"--open-project", project, "--data-dir", "C:/Users/Creator/AppData"},
		&stdout, &stderr, "windows", startup)
	if code != 0 || got != project || stderr.Len() != 0 {
		t.Fatalf("startup did not receive project: code=%d path=%q stderr=%q", code, got, stderr.String())
	}
}

func TestMacDocumentOpenPacketCarriesProjectPath(t *testing.T) {
	const project = "/Users/Creator/Projects/문 프로젝트.vibereal"
	var request desktopInput
	if err := json.Unmarshal([]byte(`{"type":"open","path":"`+project+`"}`), &request); err != nil {
		t.Fatal(err)
	}
	if request.Type != "open" || request.Path != project {
		t.Fatalf("document-open packet decoded incorrectly: %+v", request)
	}
}
