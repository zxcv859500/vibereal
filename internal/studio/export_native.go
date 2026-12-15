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
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"vibereal.studio/editor/internal/gamebundle"
	"vibereal.studio/editor/internal/gamerelease"
)

const maxRuntimeTemplateBytes = 128 << 20

func exportNativeGame(ctx context.Context, p GameProject, target, destination string) error {
	return exportNativeGameWithTemplate(ctx, p, target, destination, gamebundle.OpenTemplate)
}

func exportNativePreparedGame(ctx context.Context, plan nativeExportPlan, target, destination string) error {
	return exportNativePlanWithTemplate(ctx, plan, target, destination, gamebundle.OpenTemplate)
}

func exportNativeGameWithTemplate(ctx context.Context, p GameProject, target, destination string, openTemplate func(string) (io.ReadCloser, error)) error {
	plan, err := prepareNativeExportPlan(p)
	if err != nil {
		return err
	}
	return exportNativePlanWithTemplate(ctx, plan, target, destination, openTemplate)
}

type nativeExportPlan struct {
	project        GameProject
	projectName    string
	release        gamerelease.Settings
	icons          gamerelease.Icons
	payload        []byte
	windowsPayload gamebundle.WindowsProjectPayload
}

// Prepare the exact deployment payload once so CLI size diagnostics and each
// target writer use the same pruned project snapshot and bytes.
func prepareNativeExportPlan(p GameProject) (nativeExportPlan, error) {
	if projectHasUnsupportedNativeShadowLights(p) {
		return nativeExportPlan{}, errors.New("네이티브 실시간 그림자는 현재 방향광만 지원합니다. 점·스폿 광원의 그림자 설정을 끄거나 방향광으로 바꾸세요.")
	}
	if err := p.checkGameUIRuntime(); err != nil {
		return nativeExportPlan{}, err
	}
	if err := p.checkSavegameRuntime(); err != nil {
		return nativeExportPlan{}, err
	}
	p = p.editable()
	p.promoteVersion()
	if err := p.validate(); err != nil {
		return nativeExportPlan{}, err
	}
	projectName := p.Name
	release := gamerelease.Effective(p.Release, projectName)
	if err := gamerelease.Validate(&release); err != nil {
		return nativeExportPlan{}, fmt.Errorf("게임 배포 설정의 출시 이름·버전·아이콘을 확인하세요. 프로젝트 이름을 그대로 사용할 수 없다면 별도 출시 이름을 입력하세요. %w", err)
	}
	icons, err := gamerelease.BuildIcons(release.Icon)
	if err != nil {
		return nativeExportPlan{}, err
	}
	compiled, err := p.nativeDeploymentProject()
	if err != nil {
		return nativeExportPlan{}, err
	}
	p = compiled
	p.Version = max(p.Version, 3)
	p.ActiveLevelID = p.StartLevelID
	payload, err := marshalNativeGamePayload(p)
	if err != nil {
		return nativeExportPlan{}, err
	}
	return nativeExportPlan{project: p, projectName: projectName, release: release, icons: icons, payload: payload}, nil
}

func (plan *nativeExportPlan) prepareWindowsPayload() error {
	if plan.windowsPayload.StoredBytes() != 0 {
		return nil
	}
	payload, err := gamebundle.PrepareWindowsProjectPayload(plan.payload)
	if err != nil {
		return err
	}
	plan.windowsPayload = payload
	return nil
}

func nativeExportPayloadTooLarge(payloadBytes int64) error {
	limit := int64(gamebundle.MaxProjectBytes)
	return fmt.Errorf("배포 게임 데이터가 한도보다 %d바이트 큽니다 (실제 %d바이트, 한도 %d바이트). 보고서의 projectDataSize.largestAssets를 확인해 포함 에셋을 줄이거나 최적화하세요.", payloadBytes-limit, payloadBytes, limit)
}

func exportNativePlanWithTemplate(ctx context.Context, plan nativeExportPlan, target, destination string, openTemplate func(string) (io.ReadCloser, error)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if int64(len(plan.payload)) > int64(gamebundle.MaxProjectBytes) {
		return nativeExportPayloadTooLarge(int64(len(plan.payload)))
	}
	if target != "macos-universal" && plan.windowsPayload.StoredBytes() == 0 {
		if err := plan.prepareWindowsPayload(); err != nil {
			return err
		}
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
			return writeMacGameRelease(ctx, out, plan.projectName, plan.release, plan.icons.ICNS, plan.payload, data)
		}
		data, err := io.ReadAll(io.LimitReader(contextReader{ctx, template}, maxRuntimeTemplateBytes+1))
		if err != nil {
			return err
		}
		if len(data) > maxRuntimeTemplateBytes {
			return errors.New("게임 실행 파일 템플릿이 너무 큽니다.")
		}
		data, err = gamebundle.BrandWindowsPlayerWithSettings(data, target, plan.release.Title, plan.release.VersionString, plan.release.Build, plan.icons.ICO, gamebundle.WindowsPlayerSettings{
			WindowPreset: plan.release.WindowPreset, WindowMode: plan.release.WindowMode,
			GraphicsQuality: plan.release.GraphicsQuality, InteractionKey: plan.release.InteractionKey,
		})
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if _, err := out.Write(data); err != nil {
			return err
		}
		if err := plan.windowsPayload.AppendTo(out); err != nil {
			return err
		}
		file, ok := out.(io.ReadWriteSeeker)
		if !ok {
			return errors.New("게임 내보내기 임시 파일의 체크섬을 갱신할 수 없습니다.")
		}
		return gamebundle.FinalizeWindowsChecksum(contextReadWriteSeeker{ctx, file})
	})
}

func marshalNativeGamePayload(project GameProject) ([]byte, error) {
	if project.Identity != nil {
		return marshalGameRuntimeProject(project)
	}
	return json.Marshal(project)
}

type contextReadWriteSeeker struct {
	ctx context.Context
	io.ReadWriteSeeker
}

func (r contextReadWriteSeeker) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.ReadWriteSeeker.Read(p)
}

func (r contextReadWriteSeeker) Write(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.ReadWriteSeeker.Write(p)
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
	return writeMacGameRelease(ctx, out, name, gamerelease.Effective(nil, name), nil, payload, template)
}

func writeMacGameRelease(ctx context.Context, out io.Writer, projectName string, release gamerelease.Settings, icon, payload, template []byte) error {
	reader, err := zip.NewReader(bytes.NewReader(template), int64(len(template)))
	if err != nil {
		return err
	}
	required := map[string]bool{
		"Contents/MacOS/Game": false, "Contents/MacOS/GameUI": false,
		"Contents/Resources/Game.icns": false, "Contents/Resources/licenses.txt": false,
		"Contents/Resources/engine.json": false,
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
	engine, err := gamebundle.ReadEngineIdentity(contents["Contents/Resources/engine.json"])
	if err != nil {
		return err
	}
	if len(icon) != 0 {
		contents["Contents/Resources/Game.icns"] = icon
	}
	info := gameReleaseInfo(projectName, release, engine)
	signed, seal, err := gamebundle.SignMacApp(contents["Contents/MacOS/Game"], info, contents["Contents/MacOS/GameUI"], map[string][]byte{
		"Resources/game.json":    payload,
		"Resources/Game.icns":    contents["Contents/Resources/Game.icns"],
		"Resources/licenses.txt": contents["Contents/Resources/licenses.txt"],
		"Resources/engine.json":  contents["Contents/Resources/engine.json"],
	})
	if err != nil {
		return err
	}
	archive := zip.NewWriter(out)
	prefix := gameFileName(release.Title) + ".app/"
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
		if f.Name == "Contents/Resources/Game.icns" && len(icon) != 0 {
			// CreateHeader replaces sizes/CRC for the authored icon; the template
			// header's compressed bytes and checksum no longer describe this file.
			header.CRC32, header.CompressedSize64, header.UncompressedSize64 = 0, 0, 0
			header.CompressedSize, header.UncompressedSize = 0, 0
			file, err := archive.CreateHeader(&header)
			if err != nil {
				return err
			}
			if _, err := file.Write(icon); err != nil {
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
	return gameReleaseInfo(name, gamerelease.Effective(nil, name), gamebundle.EngineIdentity{})
}

func gameReleaseInfo(projectName string, release gamerelease.Settings, engine gamebundle.EngineIdentity) []byte {
	var escaped bytes.Buffer
	_ = xml.EscapeText(&escaped, []byte(release.Title))
	id := sha256.Sum256([]byte(projectName))
	var version bytes.Buffer
	_ = xml.EscapeText(&version, []byte(release.VersionString))
	var engineInfo string
	if engine.Format == 1 {
		var escapedEngine bytes.Buffer
		_ = xml.EscapeText(&escapedEngine, []byte(engine.EngineVersion))
		engineInfo = "<key>ViberealEngineVersion</key><string>" + escapedEngine.String() + "</string>\n<key>ViberealEngineBuild</key><string>" + strconv.Itoa(engine.EngineBuild) + "</string>\n"
	}
	interactionKey := release.InteractionKey
	if !gamerelease.ValidInteractionKey(interactionKey) {
		interactionKey = gamerelease.DefaultInteractionKey
	}
	return []byte(fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleIdentifier</key><string>studio.vibereal.game.%x</string>
<key>CFBundleName</key><string>%s</string>
<key>CFBundleDisplayName</key><string>%s</string>
<key>CFBundleExecutable</key><string>Game</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleIconFile</key><string>Game.icns</string>
<key>CFBundleVersion</key><string>%d</string>
<key>CFBundleShortVersionString</key><string>%s</string>
<key>ViberealDefaultWindowPreset</key><integer>%d</integer>
<key>ViberealDefaultWindowMode</key><integer>%d</integer>
<key>ViberealDefaultGraphicsQuality</key><integer>%d</integer>
<key>ViberealDefaultInteractionKey</key><string>%s</string>
%s<key>LSMinimumSystemVersion</key><string>12.0</string>
<key>LSUIElement</key><true/>
<key>NSHighResolutionCapable</key><true/>
</dict></plist>
`, id[:8], escaped.String(), escaped.String(), release.Build, version.String(), release.WindowPreset, release.WindowMode, release.GraphicsQuality, interactionKey, engineInfo))
}
