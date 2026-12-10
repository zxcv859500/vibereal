package studioapp

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"unicode/utf8"

	"vibereal.studio/editor/internal/gamebundle"
)

func macTemplate(t *testing.T, extra string) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, name := range []string{"Contents/MacOS/Game", "Contents/MacOS/GameUI", "Contents/Resources/Game.icns", "Contents/Resources/licenses.txt", "Contents/Resources/engine.json", extra} {
		if name == "" {
			continue
		}
		header := zip.FileHeader{Name: name, Method: zip.Deflate}
		mode := os.FileMode(0644)
		if strings.HasPrefix(name, "Contents/MacOS/") {
			mode = 0755
		}
		header.SetMode(mode)
		w, err := z.CreateHeader(&header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = io.WriteString(w, name); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestNativeMacArchiveNamesAndContents(t *testing.T) {
	var out bytes.Buffer
	name := `../두 섬 <관문> & "꿈"`
	project := []byte(`{"version":3}`)
	template, err := gamebundle.OpenTemplate("macos-universal")
	if err != nil {
		t.Skip("native runtime templates have not been built", err)
	}
	defer template.Close()
	data, err := io.ReadAll(template)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeMacGame(context.Background(), &out, name, project, data); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil {
		t.Fatal(err)
	}
	if len(z.File) != 8 {
		t.Fatal("unexpected app resources", len(z.File))
	}
	for _, f := range z.File {
		if f.Flags&0x800 == 0 || f.NonUTF8 {
			t.Fatal("game name must use UTF-8 for every archive entry", f.Name)
		}
		if strings.HasPrefix(f.Name, ".") || strings.Contains(f.Name, "/../") || strings.Contains(f.Name, `\`) {
			t.Fatal("unsafe path", f.Name)
		}
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
		switch {
		case strings.HasSuffix(f.Name, "/Info.plist"):
			decoder := xml.NewDecoder(bytes.NewReader(data))
			for {
				_, err := decoder.Token()
				if err == io.EOF {
					break
				}
				if err != nil {
					t.Fatal("invalid escaped plist", err)
				}
			}
		case strings.HasSuffix(f.Name, "/game.json"):
			if !bytes.Equal(data, project) {
				t.Fatal("project bytes changed")
			}
		case strings.Contains(f.Name, "/MacOS/"):
			if f.Mode().Perm() != 0755 {
				t.Fatal("executable bytes or mode changed")
			}
		}
	}
	long := gameFileName(strings.Repeat("🎮", 80))
	if len(long) > 240 || !utf8.ValidString(long) {
		t.Fatal("generated app name exceeds the filesystem component limit")
	}
	for _, extra := range []string{"../escape", "Contents/MacOS/Game", "/absolute"} {
		if err := writeMacGame(context.Background(), io.Discard, "Game", project, macTemplate(t, extra)); err == nil {
			t.Fatal("invalid template entry accepted", extra)
		}
	}
}

func TestNativeMacBundleSignature(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("system codesign verification runs on macOS")
	}
	template, err := gamebundle.OpenTemplate("macos-universal")
	if err != nil {
		t.Skip("native runtime templates have not been built", err)
	}
	template.Close()
	p := singleLevel(sample())
	p.Name = "코드 서명 시험"
	dir := t.TempDir()
	archive := filepath.Join(dir, "game.zip")
	if err := exportNativeGame(context.Background(), p, "macos-universal", archive); err != nil {
		t.Fatal(err)
	}
	z, err := zip.OpenReader(archive)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, filepath.FromSlash(f.Name))
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, f.Mode().Perm()); err != nil {
			t.Fatal(err)
		}
	}
	app := filepath.Join(dir, gameFileName(p.Name)+".app")
	verify := func() error {
		out, err := exec.Command("/usr/bin/codesign", "--verify", "--all-architectures", "--deep", "--strict", "--verbose=2", app).CombinedOutput()
		if err != nil {
			return fmt.Errorf("%w: %s", err, out)
		}
		return nil
	}
	if err := verify(); err != nil {
		t.Fatal(err)
	}
	projectPath := filepath.Join(app, "Contents", "Resources", "game.json")
	if err := os.WriteFile(projectPath, []byte("changed"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := verify(); err == nil {
		t.Fatal("changing shipped game data did not invalidate the bundle seal")
	}
}

func TestNativeExportFailurePreservesDestination(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Game.exe")
	old := []byte("previous game")
	if err := os.WriteFile(path, old, 0600); err != nil {
		t.Fatal(err)
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	for _, ctx := range []context.Context{context.Background(), canceled} {
		err := writeNativeExport(ctx, path, true, func(w io.Writer) error {
			_, _ = w.Write([]byte("unfinished game"))
			return errors.New("disk write failed")
		})
		if err == nil {
			t.Fatal("export succeeded despite a write failure")
		}
		data, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(data, old) {
			t.Fatal("failed export replaced previous output")
		}
		entries, _ := os.ReadDir(filepath.Dir(path))
		if len(entries) != 1 {
			t.Fatal("temporary export leaked", entries)
		}
	}
}

func TestNativeExportTemplateContractRejectionPreservesDestination(t *testing.T) {
	project := singleLevel(sample())
	original, _ := json.Marshal(project)
	for _, manifest := range []string{
		`{"version":1,"projectVersion":5,"meshVersion":2,"hashes":{}}`,
		`{"version":2,"projectVersion":8,"meshVersion":2,"desktopVersion":1,"engineVersion":1,"hashes":{}}`,
		`{"version":2,"projectVersion":8,"meshVersion":2,"engineVersion":3,"hashes":{}}`,
	} {
		for _, target := range []string{"windows-amd64", "windows-arm64", "macos-universal"} {
			path := filepath.Join(t.TempDir(), "existing-game")
			previous := []byte("previous playable game")
			if err := os.WriteFile(path, previous, 0600); err != nil {
				t.Fatal(err)
			}
			called := false
			err := exportNativeGameWithTemplate(t.Context(), project, target, path, func(gotTarget string) (io.ReadCloser, error) {
				called = true
				if gotTarget != target {
					t.Fatal("export changed target", gotTarget)
				}
				// The same capability validator runs before OpenTemplate reads runtime bytes.
				err := gamebundle.ValidateCapabilities([]byte(manifest))
				if err == nil {
					t.Fatal("accepted old or missing template contract", manifest)
				}
				return nil, err
			})
			if !called || err == nil || !strings.Contains(err.Error(), "통신 계약") {
				t.Fatal("export did not reject incompatible template", err)
			}
			data, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(data, previous) {
				t.Fatal("rejected template replaced existing game", err)
			}
			entries, err := os.ReadDir(filepath.Dir(path))
			if err != nil || len(entries) != 1 {
				t.Fatal("rejected template left a temporary output", entries, err)
			}
		}
	}
	after, _ := json.Marshal(project)
	if !bytes.Equal(original, after) {
		t.Fatal("rejected export mutated the authored project")
	}
}

func TestNativeExportPayloadLimitStopsBeforeTemplateAndOutput(t *testing.T) {
	path := filepath.Join(t.TempDir(), "oversized-game")
	plan := nativeExportPlan{payload: make([]byte, gamebundle.MaxProjectBytes+1)}
	opened := false
	err := exportNativePlanWithTemplate(t.Context(), plan, "windows-amd64", path, func(string) (io.ReadCloser, error) {
		opened = true
		return nil, errors.New("oversized payload must fail before opening a template")
	})
	if err == nil || !strings.Contains(err.Error(), "1바이트") || opened {
		t.Fatal("oversized payload did not fail before the target template", err, opened)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("oversized payload created a target output", err)
	}
}

func TestNativeExportTargets(t *testing.T) {
	p := singleLevel(sample())
	p.Name = "두 섬의 관문"
	p.Assets = []Asset{{ID: "used", Name: "의자", Model: triangleAsset()}, {ID: "unused", Name: "보관 모델", Model: triangleAsset()}}
	if err := p.create(sample(), "유적"); err != nil {
		t.Fatal(err)
	}
	p.Levels[0].Scene.Objects[1].Portal = &Portal{LevelID: p.Levels[1].ID}
	p.Levels[1].Scene.Objects[1].AssetID = "used"
	original, _ := json.Marshal(p)
	for _, target := range []string{"windows-amd64", "windows-arm64", "macos-universal"} {
		t.Run(target, func(t *testing.T) {
			template, err := gamebundle.OpenTemplate(target)
			if err != nil {
				t.Skip("native runtime templates have not been built", err)
			}
			template.Close()
			output := filepath.Join(t.TempDir(), "game")
			if err := exportNativeGame(context.Background(), p, target, output); err != nil {
				t.Fatal(err)
			}
			var data []byte
			if target == "macos-universal" {
				z, err := zip.OpenReader(output)
				if err != nil {
					t.Fatal(err)
				}
				defer z.Close()
				r, err := z.Open("두 섬의 관문.app/Contents/Resources/game.json")
				if err != nil {
					t.Fatal(err)
				}
				data, err = io.ReadAll(r)
				r.Close()
				if err != nil {
					t.Fatal(err)
				}
			} else {
				data, err = gamebundle.ReadExecutableProject(output)
				if err != nil {
					t.Fatal(err)
				}
			}
			game, err := parseProject(data)
			if err != nil || game.Version != 3 || len(game.Levels) != 2 || len(game.Assets) != 1 || game.Assets[0].ID != "used" || game.StartLevelID != p.StartLevelID || game.ActiveLevelID != p.StartLevelID {
				t.Fatal("export changed start/levels/library", err)
			}
		})
	}
	after, _ := json.Marshal(p)
	if !bytes.Equal(after, original) {
		t.Fatal("export mutated authoring project")
	}
	if err := exportNativeGame(context.Background(), p, "../unknown", filepath.Join(t.TempDir(), "game")); err == nil {
		t.Fatal("invalid target accepted")
	}
}
