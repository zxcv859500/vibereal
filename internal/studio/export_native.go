package studioapp

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"vibereal.studio/editor/internal/gamebundle"
)

const maxRuntimeTemplateBytes = 128 << 20

func exportNativeGame(ctx context.Context, p GameProject, target, destination string) error {
	return exportNativeGameWithTemplate(ctx, p, target, destination, gamebundle.OpenTemplate)
}

func exportNativeGameWithTemplate(ctx context.Context, p GameProject, target, destination string, openTemplate func(string) (io.ReadCloser, error)) error {
	p = p.editable()
	p.promoteVersion()
	if err := p.validate(); err != nil {
		return err
	}
	compiled, _, err := p.resolvePrefabProject()
	if err != nil {
		return err
	}
	p = compiled
	used := make(map[string]bool)
	for _, level := range p.Levels {
		usedInLevel(used, level.Scene)
	}
	p.Assets = referencedAssets(p.Assets, used)
	p.Version = max(p.Version, 3)
	p.ActiveLevelID = p.StartLevelID
	payload, err := json.Marshal(p)
	if err != nil {
		return err
	}
	if len(payload) > gamebundle.MaxProjectBytes {
		return errors.New("게임 데이터는 32 MiB까지 내보낼 수 있습니다.")
	}
	template, err := openTemplate(target)
	if err != nil {
		return err
	}
	defer template.Close()
	return writeNativeExport(ctx, destination, target != "macos-universal", func(out io.Writer) error {
		if target == "macos-universal" {
			data, err := io.ReadAll(io.LimitReader(contextReader{ctx, template}, maxRuntimeTemplateBytes+1))
			if err != nil {
				return err
			}
			if len(data) > maxRuntimeTemplateBytes {
				return errors.New("게임 실행 파일 템플릿이 너무 큽니다.")
			}
			return writeMacGame(ctx, out, p.Name, payload, data)
		}
		n, err := io.Copy(out, io.LimitReader(contextReader{ctx, template}, maxRuntimeTemplateBytes+1))
		if err != nil {
			return err
		}
		if n > maxRuntimeTemplateBytes {
			return errors.New("게임 실행 파일 템플릿이 너무 큽니다.")
		}
		return gamebundle.AppendProject(out, payload)
	})
}

// Work in the destination directory, then replace the finished file in one step.
func writeNativeExport(ctx context.Context, destination string, executable bool, write func(io.Writer) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(destination), ".vibereal-export-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	mode := os.FileMode(0644)
	if executable {
		mode = 0755
	}
	err = write(f)
	if err == nil {
		err = ctx.Err()
	}
	if err == nil {
		err = f.Chmod(mode)
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.Rename(f.Name(), destination)
}

type contextReader struct {
	ctx context.Context
	io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.Reader.Read(p)
}

func gameFileName(name string) string {
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, name)
	name = strings.Trim(name, " .")
	for len(name) > 240 {
		_, size := utf8.DecodeLastRuneInString(name)
		name = name[:len(name)-size]
	}
	if name == "" {
		return "Game"
	}
	return name
}

func writeMacGame(ctx context.Context, out io.Writer, name string, payload, template []byte) error {
	reader, err := zip.NewReader(bytes.NewReader(template), int64(len(template)))
	if err != nil {
		return err
	}
	required := map[string]bool{
		"Contents/MacOS/Game": false, "Contents/MacOS/GameUI": false,
		"Contents/Resources/Game.icns": false, "Contents/Resources/licenses.txt": false,
	}
	var expanded uint64
	for _, f := range reader.File {
		seen, ok := required[f.Name]
		if !ok || seen || !f.Mode().IsRegular() {
			return errors.New("macOS 게임 템플릿의 파일 구성이 올바르지 않습니다.")
		}
		required[f.Name] = true
		if f.UncompressedSize64 > maxRuntimeTemplateBytes-expanded {
			return errors.New("macOS 게임 템플릿의 파일 크기를 확인하세요.")
		}
		expanded += f.UncompressedSize64
	}
	for _, found := range required {
		if !found {
			return errors.New("macOS 게임 템플릿에 필수 파일이 없습니다.")
		}
	}
	contents := make(map[string][]byte, len(reader.File))
	for _, f := range reader.File {
		r, err := f.Open()
		if err != nil {
			return err
		}
		data, readErr := io.ReadAll(contextReader{ctx, r})
		r.Close()
		if readErr != nil {
			return readErr
		}
		contents[f.Name] = data
	}
	info := gameInfo(name)
	signed, seal, err := gamebundle.SignMacApp(contents["Contents/MacOS/Game"], info, contents["Contents/MacOS/GameUI"], map[string][]byte{
		"Resources/game.json":    payload,
		"Resources/Game.icns":    contents["Contents/Resources/Game.icns"],
		"Resources/licenses.txt": contents["Contents/Resources/licenses.txt"],
	})
	if err != nil {
		return err
	}
	archive := zip.NewWriter(out)
	prefix := gameFileName(name) + ".app/"
	for _, f := range reader.File {
		header := f.FileHeader
		header.Name = prefix + f.Name
		header.NonUTF8 = false
		header.Flags |= 0x800
		if f.Name == "Contents/MacOS/Game" {
			file, err := archive.CreateHeader(&header)
			if err != nil {
				return err
			}
			if _, err = file.Write(signed); err != nil {
				return err
			}
			continue
		}
		// Copy the already compressed, signed executables without rewriting them.
		file, err := archive.CreateRaw(&header)
		if err != nil {
			return err
		}
		raw, err := f.OpenRaw()
		if err != nil {
			return err
		}
		if _, err = io.Copy(file, contextReader{ctx, raw}); err != nil {
			return err
		}
	}
	for _, file := range []struct {
		name string
		data []byte
	}{
		{"Contents/Info.plist", info},
		{"Contents/Resources/game.json", payload},
		{"Contents/_CodeSignature/CodeResources", seal},
	} {
		header := zip.FileHeader{Name: prefix + file.name, Method: zip.Deflate}
		header.SetMode(0644)
		entry, err := archive.CreateHeader(&header)
		if err != nil {
			return err
		}
		if _, err = entry.Write(file.data); err != nil {
			return err
		}
	}
	return archive.Close()
}

func gameInfo(name string) []byte {
	var escaped bytes.Buffer
	_ = xml.EscapeText(&escaped, []byte(name))
	id := sha256.Sum256([]byte(name))
	return []byte(fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleIdentifier</key><string>studio.vibereal.game.%x</string>
<key>CFBundleName</key><string>%s</string>
<key>CFBundleDisplayName</key><string>%s</string>
<key>CFBundleExecutable</key><string>Game</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleIconFile</key><string>Game.icns</string>
<key>CFBundleVersion</key><string>1</string>
<key>CFBundleShortVersionString</key><string>1.0</string>
<key>LSMinimumSystemVersion</key><string>12.0</string>
<key>LSUIElement</key><true/>
<key>NSHighResolutionCapable</key><true/>
</dict></plist>
`, id[:8], escaped.String(), escaped.String()))
}
