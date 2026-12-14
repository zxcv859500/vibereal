package studioapp

import (
	"bytes"
	"context"
	"io/fs"
	"testing"
)

func TestEditorOpenProjectOption(t *testing.T) {
	for _, args := range [][]string{
		{"--open-project", `C:\Users\Creator\문 프로젝트.vibereal`},
		{"--open-project=/tmp/project.VIBEREAL"},
	} {
		options, err := parseEditorOptions(args)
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
		if options, err := parseEditorOptions(args); err == nil {
			t.Fatalf("accepted invalid open-project args %q: %+v", args, options)
		}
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
	code := runEditorCommandWithStartup(context.Background(), nil,
		[]string{"--open-project", project, "--data-dir", "C:/Users/Creator/AppData"},
		&stdout, &stderr, startup)
	if code != 0 || got != project || stderr.Len() != 0 {
		t.Fatalf("startup did not receive project: code=%d path=%q stderr=%q", code, got, stderr.String())
	}
}
