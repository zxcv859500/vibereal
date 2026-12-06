package studioapp

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"vibereal.studio/editor/internal/gamebundle"
)

func playerProjectFixture(t *testing.T, directory string, raw []byte) string {
	t.Helper()
	executable := filepath.Join(directory, "Game.app", "Contents", "MacOS", "Game")
	if err := os.MkdirAll(filepath.Dir(executable), 0700); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		var image bytes.Buffer
		image.WriteString("MZ fixture; never execute")
		if err := gamebundle.AppendProject(&image, raw); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(executable, image.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
		return executable
	}
	resource := filepath.Join(directory, "Game.app", "Contents", "Resources", "game.json")
	if err := os.MkdirAll(filepath.Dir(resource), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(resource, raw, 0600); err != nil {
		t.Fatal(err)
	}
	return executable
}

func TestPlayerProjectAdmissionBeforeInitialization(t *testing.T) {
	directory := t.TempDir()
	blockedScratch := filepath.Join(directory, "not-a-directory")
	if err := os.WriteFile(blockedScratch, []byte("preserved"), 0600); err != nil {
		t.Fatal(err)
	}
	// Reaching scratch creation must fail before any signal/engine/native work.
	// This also makes a missing admission check fail deterministically and safely.
	for _, key := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(key, blockedScratch)
	}
	for _, kind := range []string{"project13WithUI", "project13WithoutUI", "legacy12"} {
		p := gameUITestProject(t)
		if kind != "project13WithUI" {
			p.UI = nil
		}
		if kind == "legacy12" {
			p.Version = 12
		}
		raw := gameUITestJSON(t, p)
		executable := playerProjectFixture(t, filepath.Join(directory, kind), raw)
		for _, mode := range []string{"native", "pipe", "smoke"} {
			t.Run(kind+"/"+mode, func(t *testing.T) {
				err := runPackagedPlayer(nil, executable, "auto", mode == "pipe", mode == "smoke")
				if kind == "legacy12" {
					var pathErr *os.PathError
					if !errors.As(err, &pathErr) || pathErr.Op != "mkdir" || !strings.HasPrefix(pathErr.Path, blockedScratch+string(os.PathSeparator)) {
						t.Fatal("supported project did not reach the unchanged initialization boundary", err)
					}
				} else if err == nil || !strings.Contains(err.Error(), gameUIRuntimeUnavailable) {
					t.Fatal("unsupported project was not rejected before initialization", err)
				}
				loaded, loadErr := gamebundle.ReadProject(executable)
				if loadErr != nil || !bytes.Equal(loaded, raw) {
					t.Fatal("admission changed packaged project data", loadErr)
				}
			})
		}
	}
	if got, err := os.ReadFile(blockedScratch); err != nil || string(got) != "preserved" {
		t.Fatal("initialization guard changed the scratch sentinel", err)
	}
}

func TestPlayerProjectLoadErrorsPrecedeInitialization(t *testing.T) {
	directory := t.TempDir()
	for _, tc := range []struct {
		name string
		raw  []byte
		want string
	}{
		{"missing", nil, "게임 데이터를 열 수 없습니다."},
		{"malformedJSON", []byte(`{"version":13`), "게임 프로젝트를 읽을 수 없습니다."},
		{"invalidProject", []byte(`{"version":13}`), "게임 프로젝트를 읽을 수 없습니다."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			executable := filepath.Join(directory, tc.name, "missing")
			if tc.raw != nil {
				executable = playerProjectFixture(t, filepath.Join(directory, tc.name), tc.raw)
			}
			err := runPackagedPlayer(nil, executable, "auto", true, false)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatal("package loading error boundary changed", err)
			}
		})
	}
}
