package studioapp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestQA03DesktopOBJImportRejectsCorruptFiles(t *testing.T) {
	if os.Getenv("VIBEREAL_QA03_DESKTOP_OBJ") != "1" {
		t.Skip("set VIBEREAL_QA03_DESKTOP_OBJ=1 to run the QA-03 desktop-to-child OBJ check")
	}

	app := &studio{jobSlots: make(chan struct{}, 1)}
	desktop := &desktop{app: app}
	ctx := context.Background()
	sceneRaw, err := json.Marshal(sample())
	if err != nil {
		t.Fatal(err)
	}
	writeOBJ := func(name, text string) string {
		t.Helper()
		path := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}

	validPath := writeOBJ("valid.obj", "v 0 0 0\nv 1 0 0\nv 0 1 0\nf 1 2 3")
	valid, _, err := desktop.importOBJ(ctx, sceneRaw, desktopInput{Type: "assetImport", Path: validPath})
	if err != nil {
		t.Fatalf("valid OBJ failed through the desktop child-process path: %v", err)
	}
	var imported Scene
	if err := json.Unmarshal(valid, &imported); err != nil || len(imported.Assets) != 1 || imported.validate() != nil {
		t.Fatalf("valid desktop import did not return a valid asset library: assets=%d err=%v", len(imported.Assets), err)
	}

	corrupt := map[string]string{
		"empty file":         "",
		"invalid coordinate": "v NaN 0 0\nv 1 0 0\nv 0 1 0\nf 1 2 3",
		"out-of-range face":  "v 0 0 0\nv 1 0 0\nv 0 1 0\nf 1 2 4",
		"unsupported line":   "v 0 0 0\nv 1 0 0\nl 1 2",
		"oversized file":     strings.Repeat("#", 2*1024*1024+1),
	}
	for name, text := range corrupt {
		t.Run(name, func(t *testing.T) {
			path := writeOBJ("corrupt.obj", text)
			result, _, err := desktop.importOBJ(ctx, sceneRaw, desktopInput{Type: "assetImport", Path: path})
			if err == nil {
				t.Fatalf("desktop import accepted damaged OBJ and returned %d bytes", len(result))
			}
			if len(result) != 0 {
				t.Fatalf("failed import returned a partial scene (%d bytes)", len(result))
			}
		})
	}
}
