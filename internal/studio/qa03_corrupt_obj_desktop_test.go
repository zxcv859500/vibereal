package studioapp

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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
	valid, _, sourceUpdate, err := desktop.importOBJWithSource(ctx, sceneRaw, desktopInput{Type: "assetImport", Path: validPath})
	if err != nil {
		t.Fatalf("valid OBJ failed through the desktop child-process path: %v", err)
	}
	var imported Scene
	if err := json.Unmarshal(valid, &imported); err != nil || len(imported.Assets) != 1 || imported.validate() != nil || sourceUpdate == nil || sourceUpdate.AssetID != imported.Assets[0].ID || sourceUpdate.Text != "v 0 0 0\nv 1 0 0\nv 0 1 0\nf 1 2 3" {
		t.Fatalf("valid desktop import did not return a valid asset library: assets=%d err=%v", len(imported.Assets), err)
	}
	reimported, _, reimportSource, err := desktop.importOBJWithSource(ctx, valid, desktopInput{Type: "assetReimport", AssetID: sourceUpdate.AssetID, Path: validPath})
	if err != nil || reimportSource == nil || reimportSource.AssetID != sourceUpdate.AssetID || reimportSource.Text != sourceUpdate.Text {
		t.Fatal("valid desktop reimport did not retain its source under the original asset ID:", err)
	}
	if err := json.Unmarshal(reimported, &imported); err != nil || len(imported.Assets) != 1 || imported.Assets[0].ID != sourceUpdate.AssetID {
		t.Fatal("reimport changed its shared asset identity:", err)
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

func TestQA03DesktopOBJImportRecoversAfterChildExitOrCancellation(t *testing.T) {
	if os.Getenv("VIBEREAL_QA03_DESKTOP_OBJ_INTERRUPTION") != "1" {
		t.Skip("set VIBEREAL_QA03_DESKTOP_OBJ_INTERRUPTION=1 to run the QA-03 desktop OBJ interruption check")
	}

	app := &studio{jobSlots: make(chan struct{}, 1)}
	t.Cleanup(app.closeJobs)
	desktop := &desktop{app: app}
	sceneRaw, err := json.Marshal(sample())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "valid.obj")
	if err := os.WriteFile(path, []byte("v 0 0 0\nv 1 0 0\nv 0 1 0\nf 1 2 3"), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, mode := range []string{"crash", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			startedPath := filepath.Join(t.TempDir(), "worker-started")
			fixture := "crash"
			if mode == "cancel" {
				fixture = "hang"
			}
			t.Setenv("VIBEREAL_QA03_ENGINE_JOB_FIXTURE", fixture)
			t.Setenv("VIBEREAL_QA03_ENGINE_JOB_STARTED_FILE", startedPath)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			type importResult struct {
				scene json.RawMessage
				err   error
			}
			done := make(chan importResult, 1)
			go func() {
				result, _, err := desktop.importOBJ(ctx, sceneRaw, desktopInput{Type: "assetImport", Path: path})
				done <- importResult{scene: result, err: err}
			}()
			deadline := time.Now().Add(2 * time.Second)
			for {
				if _, err := os.Stat(startedPath); err == nil {
					if mode == "cancel" {
						cancel()
					}
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("OBJ worker did not start before interruption")
				}
				time.Sleep(5 * time.Millisecond)
			}
			outcome := <-done
			result, err := outcome.scene, outcome.err
			if err == nil {
				t.Fatal("interrupted import did not return an error")
			}
			if mode == "crash" && !strings.Contains(err.Error(), "엔진 작업이 종료되었습니다") {
				t.Fatalf("child exit was not returned as a recoverable import error: %v", err)
			}
			if mode == "cancel" && !errors.Is(err, context.Canceled) {
				t.Fatalf("cancellation returned the wrong error: %v", err)
			}
			if len(result) != 0 {
				t.Fatalf("interrupted import returned a partial scene (%d bytes)", len(result))
			}
		})
	}

	// A later import must get a fresh worker and still apply normally.
	t.Setenv("VIBEREAL_QA03_ENGINE_JOB_FIXTURE", "")
	t.Setenv("VIBEREAL_QA03_ENGINE_JOB_STARTED_FILE", "")
	result, _, err := desktop.importOBJ(context.Background(), sceneRaw, desktopInput{Type: "assetImport", Path: path})
	if err != nil {
		t.Fatalf("valid OBJ import did not recover after child exit: %v", err)
	}
	var imported Scene
	if err := json.Unmarshal(result, &imported); err != nil || len(imported.Assets) != 1 || imported.validate() != nil {
		t.Fatalf("recovered import did not return a valid asset library: assets=%d err=%v", len(imported.Assets), err)
	}
}

func TestQA03DesktopOBJImportRecoversAfterParserInternalFault(t *testing.T) {
	if os.Getenv("VIBEREAL_QA03_DESKTOP_OBJ_PARSER_FAULT") != "1" {
		t.Skip("set VIBEREAL_QA03_DESKTOP_OBJ_PARSER_FAULT=1 to run the QA-03 OBJ parser fault check")
	}

	app := &studio{jobSlots: make(chan struct{}, 1)}
	t.Cleanup(app.closeJobs)
	desktop := &desktop{app: app}
	sceneRaw, err := json.Marshal(sample())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "quad.obj")
	if err := os.WriteFile(path, []byte("v 0 0 0\nv 1 0 0\nv 1 1 0\nv 0 1 0\nf 1 2 3 4"), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("VIBEREAL_QA03_ENGINE_JOB_FIXTURE", "obj-parser-fault")
	result, _, err := desktop.importOBJ(context.Background(), sceneRaw, desktopInput{Type: "assetImport", Path: path})
	if err == nil || !strings.Contains(err.Error(), "QA-03 injected OBJ parser fault") {
		t.Fatalf("internal parser fault was not returned through the desktop import path: result=%s err=%v", result, err)
	}
	if len(result) != 0 {
		t.Fatalf("failed parser job returned a partial scene (%d bytes)", len(result))
	}

	t.Setenv("VIBEREAL_QA03_ENGINE_JOB_FIXTURE", "")
	validPath := filepath.Join(t.TempDir(), "valid.obj")
	if err := os.WriteFile(validPath, []byte("v 0 0 0\nv 1 0 0\nv 0 1 0\nf 1 2 3"), 0o600); err != nil {
		t.Fatal(err)
	}
	result, _, err = desktop.importOBJ(context.Background(), sceneRaw, desktopInput{Type: "assetImport", Path: validPath})
	if err != nil {
		t.Fatalf("valid OBJ import did not recover after the parser fault: %v", err)
	}
	var imported Scene
	if err := json.Unmarshal(result, &imported); err != nil || len(imported.Assets) != 1 || imported.validate() != nil {
		t.Fatalf("recovered import did not return a valid asset library: assets=%d err=%v", len(imported.Assets), err)
	}
}
