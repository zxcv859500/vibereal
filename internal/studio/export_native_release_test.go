package studioapp

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"debug/pe"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"unicode/utf16"

	"vibereal.studio/editor/internal/gamebundle"
	"vibereal.studio/editor/internal/gameidentity"
	"vibereal.studio/editor/internal/gamerelease"
)

func nativeReleasePNG(t *testing.T) []byte {
	t.Helper()
	im := image.NewNRGBA(image.Rect(0, 0, 256, 256))
	for y := 0; y < 256; y++ {
		for x := 0; x < 256; x++ {
			im.SetNRGBA(x, y, color.NRGBA{R: 30, G: 100, B: 220, A: 128})
		}
	}
	var raw bytes.Buffer
	if err := png.Encode(&raw, im); err != nil {
		t.Fatal(err)
	}
	return raw.Bytes()
}

func nativeReleaseTemplate(t *testing.T, target string) []byte {
	t.Helper()
	r, err := nativeExportRawTemplate(target)
	if err != nil {
		t.Fatal("prepare actual private native-release fixtures or current templates", err)
	}
	defer r.Close()
	raw, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func nativeReleaseArchive(t *testing.T, raw []byte) map[string][]byte {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{}
	for _, f := range z.File {
		if _, duplicate := files[f.Name]; duplicate || !f.Mode().IsRegular() {
			t.Fatal("duplicate or nonregular ZIP member", f.Name)
		}
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		files[f.Name], err = io.ReadAll(r)
		r.Close()
		if err != nil {
			t.Fatal("ZIP size/CRC", f.Name, err)
		}
	}
	return files
}

// Independent plist reader used for Info.plist and nested CodeResources hashes.
func nativeReleasePlist(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	d := xml.NewDecoder(bytes.NewReader(raw))
	var value func(xml.StartElement) any
	next := func() xml.Token {
		t.Helper()
		for {
			token, err := d.Token()
			if err != nil {
				t.Fatal("plist token", err)
			}
			if text, ok := token.(xml.CharData); !ok || strings.TrimSpace(string(text)) != "" {
				return token
			}
		}
	}
	value = func(start xml.StartElement) any {
		if start.Name.Local == "dict" {
			result := map[string]any{}
			for {
				token := next()
				if end, ok := token.(xml.EndElement); ok && end.Name.Local == "dict" {
					return result
				}
				key, ok := token.(xml.StartElement)
				if !ok || key.Name.Local != "key" {
					t.Fatal("plist dictionary key", token)
				}
				var name string
				if err := d.DecodeElement(&name, &key); err != nil {
					t.Fatal(err)
				}
				if _, exists := result[name]; exists {
					t.Fatal("duplicate plist key", name)
				}
				child, ok := next().(xml.StartElement)
				if !ok {
					t.Fatal("plist dictionary value")
				}
				result[name] = value(child)
			}
		}
		var text string
		if err := d.DecodeElement(&text, &start); err != nil {
			t.Fatal(err)
		}
		if start.Name.Local == "data" {
			decoded, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(text), ""))
			if err != nil {
				t.Fatal(err)
			}
			return decoded
		}
		return text
	}
	for {
		token := next()
		if start, ok := token.(xml.StartElement); ok && start.Name.Local == "dict" {
			return value(start).(map[string]any)
		}
	}
}

func TestGameReleaseInfoEmbedsCreatorWindowPreset(t *testing.T) {
	for _, preset := range []int{0, 1, 2, 3} {
		release := gamerelease.Settings{Version: 2, Title: "Window Game", VersionString: "1.2.3", Build: 4, WindowPreset: preset}
		info := nativeReleasePlist(t, gameReleaseInfo("source project", release, gamebundle.EngineIdentity{}))
		if info["ViberealDefaultWindowPreset"] != strconv.Itoa(preset) {
			t.Fatalf("Mac plist creator preset=%v want %d", info["ViberealDefaultWindowPreset"], preset)
		}
	}
}

func TestGameReleaseInfoEmbedsCreatorWindowMode(t *testing.T) {
	for _, mode := range []int{0, 1} {
		release := gamerelease.Settings{Version: 2, Title: "Window Game", VersionString: "1.2.3", Build: 4, WindowMode: mode}
		info := nativeReleasePlist(t, gameReleaseInfo("source project", release, gamebundle.EngineIdentity{}))
		if info["ViberealDefaultWindowMode"] != strconv.Itoa(mode) {
			t.Fatalf("Mac plist creator mode=%v want %d", info["ViberealDefaultWindowMode"], mode)
		}
	}
}

func TestGameReleaseInfoEmbedsCreatorGraphicsQuality(t *testing.T) {
	for _, quality := range []int{0, 1} {
		release := gamerelease.Settings{Version: 3, Title: "Quality Game", VersionString: "1.2.3", Build: 4, GraphicsQuality: quality}
		info := nativeReleasePlist(t, gameReleaseInfo("source project", release, gamebundle.EngineIdentity{}))
		if info["ViberealDefaultGraphicsQuality"] != strconv.Itoa(quality) {
			t.Fatalf("Mac plist creator graphics quality=%v want %d", info["ViberealDefaultGraphicsQuality"], quality)
		}
	}
}

func TestGameReleaseInfoEmbedsCreatorInteractionKey(t *testing.T) {
	for _, key := range []string{"KeyE", "KeyQ", "Digit4"} {
		release := gamerelease.Settings{Version: gamerelease.MetadataVersion, Title: "Input Game", VersionString: "1.2.3", Build: 4, InteractionKey: key}
		info := nativeReleasePlist(t, gameReleaseInfo("source project", release, gamebundle.EngineIdentity{}))
		if info["ViberealDefaultInteractionKey"] != key {
			t.Fatalf("Mac plist creator interaction key=%v want %s", info["ViberealDefaultInteractionKey"], key)
		}
	}
}

type nativeReleaseResourceID [3]uint32

// This reader uses debug/pe and a separate resource traversal, never the
// production PE rewriter/parser or its private acceptance helpers.
func inspectNativeReleasePE(t *testing.T, raw []byte) (*pe.File, map[nativeReleaseResourceID][]byte) {
	t.Helper()
	f, err := pe.NewFile(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	section := f.Section(".rsrc")
	if section == nil {
		t.Fatal("PE resource section absent")
	}
	data, err := section.Data()
	if err != nil {
		t.Fatal(err)
	}
	word := func(at uint32) uint32 {
		t.Helper()
		if uint64(at)+4 > uint64(len(data)) {
			t.Fatal("PE resource word out of range")
		}
		return binary.LittleEndian.Uint32(data[at:])
	}
	resources := map[nativeReleaseResourceID][]byte{}
	var walk func(uint32, []uint32)
	walk = func(at uint32, path []uint32) {
		if uint64(at)+16 > uint64(len(data)) || len(path) >= 3 {
			t.Fatal("PE resource tree range/depth")
		}
		n := uint32(binary.LittleEndian.Uint16(data[at+14:]))
		for i := uint32(0); i < n; i++ {
			id, target := word(at+16+8*i), word(at+20+8*i)
			key := append(append([]uint32{}, path...), id)
			if len(key) < 3 {
				if target>>31 != 1 {
					t.Fatal("PE resource subtree missing")
				}
				walk(target&0x7fffffff, key)
				continue
			}
			rva, size := word(target), word(target+4)
			offset := uint64(rva) - uint64(section.VirtualAddress)
			if rva < section.VirtualAddress || offset+uint64(size) > uint64(len(data)) {
				t.Fatal("PE resource payload range")
			}
			k := nativeReleaseResourceID{key[0], key[1], key[2]}
			if _, exists := resources[k]; exists {
				t.Fatal("PE resource ID repeated")
			}
			resources[k] = bytes.Clone(data[offset : offset+uint64(size)])
		}
	}
	walk(0, nil)
	return f, resources
}

func nativeReleaseVersion(t *testing.T, raw []byte) (map[string]string, [4]uint32) {
	t.Helper()
	values := map[string]string{}
	var fixed [4]uint32
	var read func(int, int)
	read = func(at, limit int) {
		if at+6 > limit {
			t.Fatal("VERSIONINFO header")
		}
		end := at + int(binary.LittleEndian.Uint16(raw[at:]))
		n := int(binary.LittleEndian.Uint16(raw[at+2:]))
		kind := binary.LittleEndian.Uint16(raw[at+4:])
		if end > limit || end <= at+6 {
			t.Fatal("VERSIONINFO block range")
		}
		cursor := at + 6
		var key []uint16
		for cursor+2 <= end {
			u := binary.LittleEndian.Uint16(raw[cursor:])
			cursor += 2
			if u == 0 {
				break
			}
			key = append(key, u)
		}
		name := string(utf16.Decode(key))
		cursor = (cursor + 3) &^ 3
		if kind == 1 {
			n *= 2
		}
		if cursor+n > end {
			t.Fatal("VERSIONINFO value range")
		}
		if name == "VS_VERSION_INFO" {
			if n != 52 || binary.LittleEndian.Uint32(raw[cursor:]) != 0xfeef04bd {
				t.Fatal("VERSIONINFO fixed data")
			}
			for i := range fixed {
				fixed[i] = binary.LittleEndian.Uint32(raw[cursor+8+4*i:])
			}
		} else if kind == 1 && n > 0 {
			units := make([]uint16, n/2)
			for i := range units {
				units[i] = binary.LittleEndian.Uint16(raw[cursor+2*i:])
			}
			if units[len(units)-1] != 0 {
				t.Fatal("VERSIONINFO string terminator")
			}
			values[name] = string(utf16.Decode(units[:len(units)-1]))
		}
		cursor = (cursor + n + 3) &^ 3
		for cursor < end {
			if cursor+2 > end {
				t.Fatal("VERSIONINFO child")
			}
			length := int(binary.LittleEndian.Uint16(raw[cursor:]))
			if length == 0 {
				t.Fatal("VERSIONINFO zero length child")
			}
			read(cursor, end)
			cursor = (cursor + length + 3) &^ 3
		}
	}
	read(0, len(raw))
	return values, fixed
}

func nativeReleaseCheckPNG(t *testing.T, raw []byte, size int) {
	t.Helper()
	im, err := png.Decode(bytes.NewReader(raw))
	if err != nil || im.Bounds().Dx() != size || im.Bounds().Dy() != size {
		t.Fatal("exported icon PNG", size, err)
	}
	pixel := color.NRGBAModel.Convert(im.At(size/2, size/2)).(color.NRGBA)
	if pixel.A != 128 || pixel.R < 28 || pixel.R > 32 || pixel.G < 98 || pixel.G > 102 || pixel.B < 218 || pixel.B > 222 {
		t.Fatal("exported icon pixels/alpha changed", pixel)
	}
}

func nativeReleaseCheckMac(t *testing.T, raw, template []byte, projectName string, release gamerelease.Settings) []byte {
	t.Helper()
	files, original := nativeReleaseArchive(t, raw), nativeReleaseArchive(t, template)
	if len(files) != 8 || len(original) != 5 {
		t.Fatal("unexpected Mac exported/template file counts", len(files), len(original))
	}
	prefix := gameFileName(release.Title) + ".app/"
	for name := range files {
		if !strings.HasPrefix(name, prefix+"Contents/") || strings.Contains(name, "/../") {
			t.Fatal("wrong/unsafe Mac application prefix", name)
		}
	}
	info := nativeReleasePlist(t, files[prefix+"Contents/Info.plist"])
	var engine gamebundle.EngineIdentity
	if err := json.Unmarshal(original["Contents/Resources/engine.json"], &engine); err != nil {
		t.Fatal(err)
	}
	id := sha256.Sum256([]byte(projectName))
	for key, want := range map[string]string{"CFBundleName": release.Title, "CFBundleDisplayName": release.Title,
		"CFBundleShortVersionString": release.VersionString, "CFBundleVersion": strconv.Itoa(release.Build),
		"CFBundleIdentifier": fmt.Sprintf("studio.vibereal.game.%x", id[:8]), "CFBundleIconFile": "Game.icns",
		"ViberealEngineVersion": engine.EngineVersion, "ViberealEngineBuild": strconv.Itoa(engine.EngineBuild)} {
		if info[key] != want {
			t.Fatalf("Mac %s=%v want %s", key, info[key], want)
		}
	}
	if info["ViberealDefaultWindowPreset"] != strconv.Itoa(release.WindowPreset) {
		t.Fatal("Mac creator window preset mismatch", info["ViberealDefaultWindowPreset"], release.WindowPreset)
	}
	if info["ViberealDefaultWindowMode"] != strconv.Itoa(release.WindowMode) || info["ViberealDefaultGraphicsQuality"] != strconv.Itoa(release.GraphicsQuality) {
		t.Fatal("Mac creator window mode/graphics quality mismatch", info["ViberealDefaultWindowMode"], info["ViberealDefaultGraphicsQuality"])
	}
	for _, name := range []string{"Contents/MacOS/GameUI", "Contents/Resources/licenses.txt", "Contents/Resources/engine.json"} {
		if !bytes.Equal(files[prefix+name], original[name]) {
			t.Fatal("template helper/license/engine identity changed", name)
		}
	}
	icon := files[prefix+"Contents/Resources/Game.icns"]
	if release.Icon == nil {
		if !bytes.Equal(icon, original["Contents/Resources/Game.icns"]) {
			t.Fatal("default template icon was replaced")
		}
	} else {
		if len(icon) < 8 || string(icon[:4]) != "icns" || int(binary.BigEndian.Uint32(icon[4:])) != len(icon) {
			t.Fatal("custom ICNS container")
		}
		wanted := map[string]int{"icp4": 16, "icp5": 32, "icp6": 64, "ic07": 128, "ic08": 256, "ic11": 32, "ic12": 64, "ic13": 256}
		for at := 8; at < len(icon); {
			if at+8 > len(icon) {
				t.Fatal("ICNS chunk header")
			}
			kind, n := string(icon[at:at+4]), int(binary.BigEndian.Uint32(icon[at+4:]))
			size, ok := wanted[kind]
			if !ok || n < 8 || at+n > len(icon) {
				t.Fatal("ICNS chunk type/size")
			}
			nativeReleaseCheckPNG(t, icon[at+8:at+n], size)
			delete(wanted, kind)
			at += n
		}
		if len(wanted) != 0 {
			t.Fatal("missing ICNS frames")
		}
	}
	seal := nativeReleasePlist(t, files[prefix+"Contents/_CodeSignature/CodeResources"])
	hashes := seal["files2"].(map[string]any)
	for _, name := range []string{"game.json", "engine.json", "Game.icns", "licenses.txt"} {
		digest := sha256.Sum256(files[prefix+"Contents/Resources/"+name])
		item := hashes["Resources/"+name].(map[string]any)
		if !bytes.Equal(item["hash2"].([]byte), digest[:]) {
			t.Fatal("Mac resource seal mismatch", name)
		}
	}
	return files[prefix+"Contents/Resources/game.json"]
}

func nativeReleaseCheckWindows(t *testing.T, raw, template []byte, target string, release gamerelease.Settings) {
	t.Helper()
	f, resources := inspectNativeReleasePE(t, raw)
	old, oldResources := inspectNativeReleasePE(t, template)
	if f.Machine != old.Machine || f.OptionalHeader.(*pe.OptionalHeader64).Subsystem != 2 {
		t.Fatal("Windows architecture/subsystem changed", target)
	}
	for i, section := range old.Sections {
		if section.Name == ".rsrc" {
			continue
		}
		data, err := section.Data()
		after, readErr := f.Sections[i].Data()
		if err != nil || readErr != nil || section.SectionHeader != f.Sections[i].SectionHeader || !bytes.Equal(data, after) {
			t.Fatal("nonresource section changed", section.Name, err, readErr)
		}
	}
	peOffset := int(binary.LittleEndian.Uint32(raw[60:]))
	optional := peOffset + 24
	resourceHeader := optional + int(old.SizeOfOptionalHeader) + 40*(len(old.Sections)-1)
	beforePrefix, afterPrefix := bytes.Clone(template[:old.Section(".rsrc").Offset]), bytes.Clone(raw[:old.Section(".rsrc").Offset])
	for _, at := range []int{optional + 8, optional + 56, optional + 64, optional + 132, resourceHeader + 8, resourceHeader + 16} {
		clear(beforePrefix[at : at+4])
		clear(afterPrefix[at : at+4])
	}
	if !bytes.Equal(beforePrefix, afterPrefix) {
		t.Fatal("PE header/code changed outside the six permitted header fields")
	}
	var sum uint64
	for i, b := range raw {
		if i < optional+64 || i >= optional+68 {
			sum += uint64(b) << uint(8*(i%2))
		}
	}
	for sum>>16 != 0 {
		sum = sum&65535 + sum>>16
	}
	if binary.LittleEndian.Uint32(raw[optional+64:]) != uint32(sum)+uint32(len(raw)) {
		t.Fatal("Windows checksum does not cover complete image+payload+footer")
	}
	key := nativeReleaseResourceID{16, 1, 0x409}
	windowPresetKey := nativeReleaseResourceID{10, 12, 0x409}
	windowModeKey := nativeReleaseResourceID{10, 13, 0x409}
	graphicsQualityKey := nativeReleaseResourceID{10, 14, 0x409}
	interactionKeyKey := nativeReleaseResourceID{10, 15, 0x409}
	if _, exists := oldResources[windowPresetKey]; exists {
		t.Fatal("Windows template already owns the reserved creator window preset resource")
	}
	if _, exists := oldResources[windowModeKey]; exists {
		t.Fatal("Windows template already owns the reserved creator window mode resource")
	}
	if _, exists := oldResources[graphicsQualityKey]; exists {
		t.Fatal("Windows template already owns the reserved creator graphics quality resource")
	}
	if _, exists := oldResources[interactionKeyKey]; exists {
		t.Fatal("Windows template already owns the reserved creator interaction key resource")
	}
	wantWindowPreset := make([]byte, 4)
	binary.LittleEndian.PutUint32(wantWindowPreset, uint32(release.WindowPreset))
	if !bytes.Equal(resources[windowPresetKey], wantWindowPreset) {
		t.Fatal("Windows creator window preset mismatch", resources[windowPresetKey], wantWindowPreset)
	}
	wantWindowMode := make([]byte, 4)
	binary.LittleEndian.PutUint32(wantWindowMode, uint32(release.WindowMode))
	if !bytes.Equal(resources[windowModeKey], wantWindowMode) {
		t.Fatal("Windows creator window mode mismatch", resources[windowModeKey], wantWindowMode)
	}
	wantGraphicsQuality := make([]byte, 4)
	binary.LittleEndian.PutUint32(wantGraphicsQuality, uint32(release.GraphicsQuality))
	if !bytes.Equal(resources[graphicsQualityKey], wantGraphicsQuality) {
		t.Fatal("Windows creator graphics quality mismatch", resources[graphicsQualityKey], wantGraphicsQuality)
	}
	wantInteractionKey := release.InteractionKey
	if wantInteractionKey == "" {
		wantInteractionKey = gamerelease.DefaultInteractionKey
	}
	if !bytes.Equal(resources[interactionKeyKey], []byte(wantInteractionKey)) {
		t.Fatal("Windows creator interaction key mismatch", resources[interactionKeyKey], wantInteractionKey)
	}
	values, fixed := nativeReleaseVersion(t, resources[key])
	engine, _ := nativeReleaseVersion(t, oldResources[key])
	for key, want := range map[string]string{"ProductName": release.Title, "FileDescription": release.Title,
		"FileVersion": release.VersionString + "." + strconv.Itoa(release.Build), "ProductVersion": release.VersionString,
		"ViberealEngineVersion": engine["ProductVersion"], "ViberealEngineBuild": strings.Split(engine["FileVersion"], ".")[3],
		"OriginalFilename": "Game.exe", "InternalName": "Game"} {
		if values[key] != want {
			t.Fatal("Windows version identity mismatch", key, values[key], want)
		}
	}
	parts := strings.Split(release.VersionString, ".")
	numbers := [3]uint64{}
	for i, part := range parts {
		numbers[i], _ = strconv.ParseUint(part, 10, 16)
	}
	want := [4]uint32{uint32(numbers[0]<<16 | numbers[1]), uint32(numbers[2]<<16) | uint32(release.Build), uint32(numbers[0]<<16 | numbers[1]), uint32(numbers[2]<<16) | uint32(release.Build)}
	if fixed != want {
		t.Fatal("Windows fixed version mismatch", fixed, want)
	}
	for key, data := range oldResources {
		if key[0] == 16 || release.Icon != nil && (key[0] == 3 || key[0] == 14 && key[1] == 1) {
			continue
		}
		if !bytes.Equal(resources[key], data) {
			t.Fatal("unrelated/default Windows resource changed", key)
		}
	}
	if release.Icon != nil {
		group := resources[nativeReleaseResourceID{14, 1, 0x409}]
		if len(group) != 6+6*14 || binary.LittleEndian.Uint16(group[4:]) != 6 {
			t.Fatal("custom Windows icon group")
		}
		for i, size := range []int{16, 32, 48, 64, 128, 256} {
			at := 6 + i*14
			id := binary.LittleEndian.Uint16(group[at+12:])
			frame := resources[nativeReleaseResourceID{3, uint32(id), 0x409}]
			if uint32(len(frame)) != binary.LittleEndian.Uint32(group[at+8:]) {
				t.Fatal("icon group byte count")
			}
			nativeReleaseCheckPNG(t, frame, size)
		}
	}
}

func TestNativeReleaseAllTargetsSettingsAndPayload(t *testing.T) {
	for _, target := range []string{"macos-universal", "windows-amd64", "windows-arm64"} {
		template := nativeReleaseTemplate(t, target)
		for _, variant := range []string{"defaults", "explicit-defaults", "custom-title", "custom-icon", "inherited-title", "legacy-name-override", "window-default-only", "graphics-quality-only"} {
			t.Run(target+"/"+variant, func(t *testing.T) {
				p := releaseProjectFixture(t, 12)
				p.Name = "원본 프로젝트"
				if variant == "legacy-name-override" {
					p.Name = " 원본\n프로젝트 "
				}
				originalName := p.Name
				p.Assets = []Asset{{ID: "used", Name: "사용 모델", Model: triangleAsset()}, {ID: "unused", Name: "미사용 모델", Model: triangleAsset()}}
				if err := p.create(sample(), "두 번째 레벨"); err != nil {
					t.Fatal(err)
				}
				p.ActiveLevelID = p.Levels[1].ID
				p.Levels[1].Scene.Objects[1].AssetID = "used"
				if variant != "defaults" {
					metadataVersion := 1
					if variant == "graphics-quality-only" {
						metadataVersion = 3
					}
					p.Release = &gamerelease.Settings{Version: metadataVersion, VersionString: "1.0.0", Build: 1}
					if variant != "explicit-defaults" && variant != "window-default-only" {
						p.Release.Title, p.Release.VersionString, p.Release.Build = "출시 <게임> & 🚀", "2.3.4", 7
					}
					if variant == "window-default-only" {
						p.Release.WindowPreset = 3
					} else if variant != "explicit-defaults" {
						p.Release.WindowPreset = 2
					}
					if variant == "graphics-quality-only" {
						p.Release.GraphicsQuality = 1
					}
					if variant == "custom-icon" {
						p.Release.Icon = &gamerelease.Icon{PNG: base64.StdEncoding.EncodeToString(nativeReleasePNG(t))}
					}
					if variant == "inherited-title" {
						p.Release.Title = ""
					}
				}
				before, err := p.portable()
				if err != nil {
					t.Fatal(err)
				}
				output := filepath.Join(t.TempDir(), "export")
				err = exportNativeGameWithTemplate(t.Context(), p, target, output, func(string) (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(template)), nil })
				if err != nil {
					t.Fatal(err)
				}
				raw, err := os.ReadFile(output)
				if err != nil {
					t.Fatal(err)
				}
				release := gamerelease.Effective(p.Release, p.Name)
				var payload []byte
				if target == "macos-universal" {
					payload = nativeReleaseCheckMac(t, raw, template, p.Name, release)
				} else {
					nativeReleaseCheckWindows(t, raw, template, target, release)
					payload, err = gamebundle.ReadExecutableProject(output)
					if err != nil {
						t.Fatal(err)
					}
				}
				var props map[string]json.RawMessage
				if err := json.Unmarshal(payload, &props); err != nil || props["release"] != nil || props["project"] != nil {
					t.Fatal("file envelope14 leaked into runtime payload", err)
				}
				game, err := parseProject(payload)
				if err != nil || game.Version != 12 || game.Release != nil || game.Name != release.Title || game.ActiveLevelID != p.StartLevelID || len(game.Levels) != 2 || len(game.Assets) != 1 || game.Assets[0].ID != "used" {
					t.Fatal("deployment core/name/levels/assets changed", err)
				}
				after, err := p.portable()
				if err != nil || !bytes.Equal(before, after) || p.Name != originalName || p.ActiveLevelID != p.Levels[1].ID {
					t.Fatal("export modified source settings/project", err)
				}
			})
		}
	}
}

func TestNativeSavegamePayloadUsesExecutableRuntimeEnvelope(t *testing.T) {
	p := releaseProjectFixture(t, 12)
	p.Identity = saveIdentityFixture(t)
	p.Identity.Version = gameidentity.MigrationSettingsVersion
	p.Identity.DataVersion = 2
	p.Identity.Migrations = &gameidentity.MigrationPlan{Steps: []gameidentity.MigrationStep{{
		FromVersion: 1, ToVersion: 2,
		VariableRenames: []gameidentity.VariableRename{}, VariableDefaults: []gameidentity.VariableDefault{},
		EnumMappings: []gameidentity.EnumMapping{}, LevelFallbacks: []gameidentity.LevelFallback{},
		ContinuationPolicy: "cancel-pending-actions",
	}}}
	deployed, err := p.nativeDeploymentProject()
	if err != nil {
		t.Fatal("save-enabled deployment failed", err)
	}
	payload, err := marshalNativeGamePayload(deployed)
	if err != nil {
		t.Fatal("save-enabled runtime payload failed", err)
	}
	var header struct {
		Version        int `json:"version"`
		RuntimeVersion int `json:"runtimeVersion"`
	}
	if err := json.Unmarshal(payload, &header); err != nil || header.Version != gameRuntimeFileVersion || header.RuntimeVersion != gameRuntimeProtocolVersion {
		t.Fatal("export did not write the player runtime envelope", err, header)
	}
	loaded, err := parsePackagedProject(payload)
	if err != nil || loaded.Version != 12 || loaded.Identity == nil || !reflect.DeepEqual(loaded.Identity, p.Identity) {
		t.Fatal("player did not read the exported save settings and migration plan", err, loaded.Identity)
	}
}

func TestNativeReleaseMacRequiresEngineIdentity(t *testing.T) {
	// This test targets the engine.json admission gate and atomic output
	// preservation. Use a tiny, structurally complete template so race runs do
	// not repeatedly decompress and recompress the 16 MiB packaged Mac binary.
	// Actual packaged-template acceptance is covered by the platform artifact
	// tests when a same-tree native QA package is available.
	base := map[string][]byte{
		"Contents/MacOS/Game":             []byte("game"),
		"Contents/MacOS/GameUI":           []byte("ui"),
		"Contents/Resources/Game.icns":    []byte("icon"),
		"Contents/Resources/licenses.txt": []byte("license"),
		"Contents/Resources/engine.json":  []byte(`{"format":1,"engineVersion":"1.17.0","engineBuild":18}`),
	}
	for _, variant := range []string{"missing", "null", "old-format", "duplicate", "invalid-version"} {
		t.Run(variant, func(t *testing.T) {
			var buf bytes.Buffer
			z := zip.NewWriter(&buf)
			for _, name := range []string{"Contents/MacOS/Game", "Contents/MacOS/GameUI", "Contents/Resources/Game.icns", "Contents/Resources/licenses.txt", "Contents/Resources/engine.json"} {
				data := base[name]
				if strings.HasSuffix(name, "engine.json") {
					switch variant {
					case "missing":
						continue
					case "null":
						data = []byte("null")
					case "old-format":
						data = []byte(`{"format":0,"engineVersion":"1.17.0","engineBuild":18}`)
					case "duplicate":
						data = []byte(`{"format":1,"engineVersion":"1.17.0","engineBuild":18,"engineBuild":19}`)
					case "invalid-version":
						data = []byte(`{"format":1,"engineVersion":"1.017.0","engineBuild":18}`)
					}
				}
				header := zip.FileHeader{Name: name, Method: zip.Deflate}
				header.SetMode(0644)
				w, err := z.CreateHeader(&header)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := w.Write(data); err != nil {
					t.Fatal(err)
				}
			}
			if err := z.Close(); err != nil {
				t.Fatal(err)
			}
			p := releaseProjectFixture(t, 12)
			output := filepath.Join(t.TempDir(), "old.zip")
			if err := os.WriteFile(output, []byte("previous bundle"), 0600); err != nil {
				t.Fatal(err)
			}
			err := exportNativeGameWithTemplate(t.Context(), p, "macos-universal", output, func(string) (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(buf.Bytes())), nil })
			data, readErr := os.ReadFile(output)
			entries, dirErr := os.ReadDir(filepath.Dir(output))
			if err == nil || readErr != nil || dirErr != nil || string(data) != "previous bundle" || len(entries) != 1 {
				t.Fatal("invalid engine identity accepted or replaced existing bundle", err, readErr, dirErr)
			}
		})
	}
}

func TestNativeReleaseLegacyCorePromotionAndUI13Rejection(t *testing.T) {
	for _, version := range []int{1, 2, 3, 10, 12} {
		t.Run(strconv.Itoa(version), func(t *testing.T) {
			p := releaseProjectFixture(t, version)
			p.Release = releaseSettingsFixture()
			before := gameUITestJSON(t, p)
			compiled, err := p.nativeDeploymentProject()
			if err != nil || compiled.Release != nil || compiled.Name != p.Release.Title || compiled.Version != version {
				t.Fatal("release metadata changed core compiler version", err)
			}
			if !bytes.Equal(before, gameUITestJSON(t, p)) {
				t.Fatal("compile changed source")
			}
		})
	}
	for _, variant := range []string{"absent", "ui1", "ui2"} {
		p := gameUITestProject(t)
		p.Release = releaseSettingsFixture()
		if variant == "absent" {
			p.UI = nil
		} else if variant == "ui2" {
			p.UI.Version = 2
		}
		raw, err := p.portable()
		if err != nil {
			t.Fatal(err)
		}
		loaded, err := parseProject(raw)
		if err != nil || loaded.Version != 13 {
			t.Fatal(err)
		}
		for _, target := range []string{"macos-universal", "windows-amd64", "windows-arm64"} {
			t.Run(variant+"/"+target, func(t *testing.T) {
				called := false
				output := filepath.Join(t.TempDir(), "must-not-exist")
				err := exportNativeGameWithTemplate(t.Context(), loaded, target, output, func(string) (io.ReadCloser, error) { called = true; return nil, errors.New("unexpected template") })
				if err == nil || !strings.Contains(err.Error(), "형식 13") || called {
					t.Fatal("release envelope bypassed UI13 admission", err)
				}
				if _, err := os.Stat(output); !errors.Is(err, os.ErrNotExist) {
					t.Fatal("UI13 created output")
				}
			})
		}
	}
}

type nativeReleaseCancelReader struct {
	*bytes.Reader
	cancel context.CancelFunc
}

func (r nativeReleaseCancelReader) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	r.cancel()
	return n, err
}

func TestNativeReleaseFailuresAndCancellationPreserveOutput(t *testing.T) {
	for _, target := range []string{"macos-universal", "windows-amd64", "windows-arm64"} {
		for _, failure := range []string{"invalid-release", "invalid-inherited-name", "bad-template", "cancel-before", "cancel-during-read"} {
			t.Run(target+"/"+failure, func(t *testing.T) {
				p := releaseProjectFixture(t, 12)
				p.Release = releaseSettingsFixture()
				if failure == "invalid-release" {
					p.Release.Build = 0
				} else if failure == "invalid-inherited-name" {
					p.Name, p.Release.Title = "원본\n이름", ""
				}
				before := p.editable()
				output := filepath.Join(t.TempDir(), "existing")
				if err := os.WriteFile(output, []byte("existing game"), 0600); err != nil {
					t.Fatal(err)
				}
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				if failure == "cancel-before" {
					cancel()
				}
				opened := false
				err := exportNativeGameWithTemplate(ctx, p, target, output, func(string) (io.ReadCloser, error) {
					opened = true
					if failure == "bad-template" {
						return io.NopCloser(strings.NewReader("corrupt template")), nil
					}
					data := nativeReleaseTemplate(t, target)
					if failure == "cancel-during-read" {
						return io.NopCloser(nativeReleaseCancelReader{bytes.NewReader(data), cancel}), nil
					}
					return io.NopCloser(bytes.NewReader(data)), nil
				})
				if err == nil || strings.HasPrefix(failure, "cancel-") && !errors.Is(err, context.Canceled) {
					t.Fatal("failed/cancelled export succeeded", err)
				}
				if strings.HasPrefix(failure, "invalid-") && opened {
					t.Fatal("invalid metadata read a template")
				}
				if !reflect.DeepEqual(p, before) {
					t.Fatal("failed export changed source")
				}
				data, readErr := os.ReadFile(output)
				entries, dirErr := os.ReadDir(filepath.Dir(output))
				if readErr != nil || dirErr != nil || string(data) != "existing game" || len(entries) != 1 {
					t.Fatal("failed export changed existing file or left temp", readErr, dirErr)
				}
			})
		}
	}
}

func TestNativeReleaseMacCustomIconResourceSeal(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("system codesign validation requires macOS; artifact checks run on all hosts")
	}
	p := releaseProjectFixture(t, 12)
	p.Release = releaseSettingsFixture()
	p.Release.Icon = &gamerelease.Icon{PNG: base64.StdEncoding.EncodeToString(nativeReleasePNG(t))}
	dir := t.TempDir()
	output := filepath.Join(dir, "game.zip")
	if err := exportNativeGameWithTemplate(t.Context(), p, "macos-universal", output, nativeExportRawTemplate); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	files := nativeReleaseArchive(t, raw)
	for name, data := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		mode := os.FileMode(0644)
		if strings.Contains(name, "/MacOS/") {
			mode = 0755
		}
		if err := os.WriteFile(path, data, mode); err != nil {
			t.Fatal(err)
		}
	}
	app := filepath.Join(dir, gameFileName(p.Release.Title)+".app")
	verify := func() error {
		out, err := exec.CommandContext(t.Context(), "/usr/bin/codesign", "--verify", "--all-architectures", "--deep", "--strict", app).CombinedOutput()
		if err != nil {
			return fmt.Errorf("%w: %s", err, out)
		}
		return nil
	}
	if err := verify(); err != nil {
		t.Fatal("custom icon bundle seal", err)
	}
	for _, name := range []string{"Game.icns", "engine.json", "game.json"} {
		path := filepath.Join(app, "Contents", "Resources", name)
		original, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("tampered"), 0644); err != nil {
			t.Fatal(err)
		}
		if err := verify(); err == nil {
			t.Fatal("tampered resource passed seal", name)
		}
		if err := os.WriteFile(path, original, 0644); err != nil {
			t.Fatal(err)
		}
		if err := verify(); err != nil {
			t.Fatal("restored resource did not restore seal", name, err)
		}
	}
}
