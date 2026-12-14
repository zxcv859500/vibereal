package gamebundle

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"vibereal.studio/editor/internal/gamerelease"
)

func testWindowsPNG(t *testing.T, size int, transparent bool) []byte {
	t.Helper()
	im := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			a := uint8(255)
			if transparent {
				a = 127
			}
			im.SetNRGBA(x, y, color.NRGBA{R: 42, G: 88, B: 173, A: a})
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, im); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func testWindowsICO(t *testing.T) []byte {
	t.Helper()
	sizes := []int{16, 32, 48, 64, 128, 256}
	out := make([]byte, 6+16*len(sizes))
	winLE.PutUint16(out[2:], 1)
	winLE.PutUint16(out[4:], uint16(len(sizes)))
	for i, size := range sizes {
		data := testWindowsPNG(t, size, i%2 == 1)
		p := 6 + 16*i
		out[p], out[p+1] = byte(size), byte(size)
		winLE.PutUint16(out[p+4:], 1)
		winLE.PutUint16(out[p+6:], 32)
		winLE.PutUint32(out[p+8:], uint32(len(data)))
		winLE.PutUint32(out[p+12:], uint32(len(out)))
		out = append(out, data...)
	}
	return out
}

func testWindowsVersion(t *testing.T, build uint16) []byte {
	t.Helper()
	fixed := make([]byte, 52)
	for i, v := range []uint32{0xfeef04bd, 0x10000, 1<<16 | 17, uint32(build), 1<<16 | 17, uint32(build), 0x3f, 0, 0x40004, 1, 0, 0, 0} {
		winLE.PutUint32(fixed[4*i:], v)
	}
	table := winVersionBlock{key: "040904b0", kind: 1}
	values := map[string]string{"FileDescription": "Vibereal Game Player", "FileVersion": fmt.Sprintf("1.17.0.%d", build), "ProductVersion": "1.17.0", "InternalName": "Game", "OriginalFilename": "Game.exe", "ProductName": "Vibereal Studio", "LegalCopyright": "Preserve this value"}
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, key := range keys {
		table.children = append(table.children, winVersionBlock{key: key, kind: 1, value: winUTF16Bytes(values[key] + "\x00")})
	}
	root := winVersionBlock{key: "VS_VERSION_INFO", value: fixed, children: []winVersionBlock{{key: "StringFileInfo", kind: 1, children: []winVersionBlock{table}}, {key: "VarFileInfo", kind: 1, children: []winVersionBlock{{key: "Translation", value: []byte{9, 4, 0xb0, 4}}}}}}
	out, err := encodeWindowsVersion(root)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func testWindowsResources(t *testing.T) map[winResourceKey]winResource {
	t.Helper()
	icon := testWindowsPNG(t, 16, false)
	group := make([]byte, 20)
	winLE.PutUint16(group[2:], 1)
	winLE.PutUint16(group[4:], 1)
	group[6], group[7] = 16, 16
	winLE.PutUint16(group[10:], 1)
	winLE.PutUint16(group[12:], 32)
	winLE.PutUint32(group[14:], uint32(len(icon)))
	winLE.PutUint16(group[18:], 1)
	return map[winResourceKey]winResource{
		{3, 1, 0x409}: {data: icon}, {14, 1, 0x409}: {data: group}, {14, 2, 0x409}: {data: bytes.Clone(group)},
		{16, 1, 0x409}: {data: testWindowsVersion(t, 18)}, {24, 1, 0x409}: {data: []byte("<manifest preserved='true'/>")},
		{10, 11, 0x409}: {data: []byte("font\x00actor\x00arbitrary"), codepage: 1200},
	}
}

func testWindowsPE(t *testing.T, target string, resources map[winResourceKey]winResource) []byte {
	t.Helper()
	const optional = 88
	const resourceRVA = 8192
	raw, err := encodeWindowsResources(resources, resourceRVA)
	if err != nil {
		t.Fatal(err)
	}
	rawSize := (len(raw) + 511) &^ 511
	out := make([]byte, 1024+rawSize)
	copy(out, "MZ")
	winLE.PutUint32(out[60:], 64)
	copy(out[64:], "PE\x00\x00")
	machine := uint16(0x8664)
	if target == "windows-arm64" {
		machine = 0xaa64
	}
	winLE.PutUint16(out[68:], machine)
	winLE.PutUint16(out[70:], 2)
	winLE.PutUint16(out[84:], 240)
	winLE.PutUint16(out[86:], 0x22)
	winLE.PutUint16(out[optional:], 0x20b)
	winLE.PutUint32(out[optional+8:], uint32(rawSize))
	winLE.PutUint32(out[optional+16:], 4096)
	winLE.PutUint64(out[optional+24:], 0x140000000)
	winLE.PutUint32(out[optional+32:], 4096)
	winLE.PutUint32(out[optional+36:], 512)
	winLE.PutUint32(out[optional+56:], uint32((resourceRVA+len(raw)+4095)&^4095))
	winLE.PutUint32(out[optional+60:], 512)
	winLE.PutUint16(out[optional+68:], 2)
	winLE.PutUint32(out[optional+108:], 16)
	winLE.PutUint32(out[optional+128:], resourceRVA)
	winLE.PutUint32(out[optional+132:], uint32(len(raw)))
	for i, s := range []struct {
		name                                  string
		virtual, address, rawSize, raw, flags uint32
	}{{".text", 512, 4096, 512, 512, 0x60000020}, {".rsrc", uint32(len(raw)), resourceRVA, uint32(rawSize), 1024, 0x40000040}} {
		p := optional + 240 + i*40
		copy(out[p:], s.name)
		for j, v := range []uint32{s.virtual, s.address, s.rawSize, s.raw} {
			winLE.PutUint32(out[p+8+j*4:], v)
		}
		winLE.PutUint32(out[p+36:], s.flags)
	}
	for i := 512; i < 1024; i++ {
		out[i] = byte(i*31 + 7)
	}
	copy(out[1024:], raw)
	return out
}

// Independent artifact inspection uses debug/pe for architecture/sections and
// a minimal resource reader, rather than reusing the writer's acceptance code.
func inspectWindowsResources(t *testing.T, raw []byte) map[winResourceKey]winResource {
	t.Helper()
	f, err := pe.NewFile(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	section := f.Section(".rsrc")
	if section == nil {
		t.Fatal("no .rsrc")
	}
	data, err := section.Data()
	if err != nil {
		t.Fatal(err)
	}
	result := map[winResourceKey]winResource{}
	var walk func(uint32, []uint32)
	walk = func(at uint32, path []uint32) {
		if int(at)+16 > len(data) {
			t.Fatal("directory range")
		}
		n := int(binary.LittleEndian.Uint16(data[at+14:]))
		for i := 0; i < n; i++ {
			p := at + 16 + uint32(i)*8
			id, next := binary.LittleEndian.Uint32(data[p:]), binary.LittleEndian.Uint32(data[p+4:])
			keys := append(slices.Clone(path), id)
			if len(keys) < 3 {
				walk(next&0x7fffffff, keys)
			} else {
				rva, size := binary.LittleEndian.Uint32(data[next:]), binary.LittleEndian.Uint32(data[next+4:])
				offset := rva - section.VirtualAddress
				if uint64(offset)+uint64(size) > uint64(len(data)) {
					t.Fatal("leaf range")
				}
				result[winResourceKey{keys[0], keys[1], keys[2]}] = winResource{bytes.Clone(data[offset : offset+size]), binary.LittleEndian.Uint32(data[next+8:])}
			}
		}
	}
	walk(0, nil)
	return result
}

func testChecksum(raw []byte, field int) uint32 {
	copyOf := bytes.Clone(raw)
	clear(copyOf[field : field+4])
	var sum uint64
	for i, b := range copyOf {
		sum += uint64(b) << uint(8*(i%2))
	}
	for sum>>16 != 0 {
		sum = (sum & 0xffff) + (sum >> 16)
	}
	return uint32(sum) + uint32(len(raw))
}

func verifyWindowsBrand(t *testing.T, original []byte, target string, ico []byte, engineVersion string, engineBuild uint16, presets ...int) []byte {
	t.Helper()
	before := bytes.Clone(original)
	title := "별빛 탐험 🚀"
	preset, mode, quality := 0, 0, 0
	if len(presets) > 0 {
		preset = presets[0]
	}
	if len(presets) > 1 {
		mode = presets[1]
	}
	if len(presets) > 2 {
		quality = presets[2]
	}
	out, err := BrandWindowsPlayer(original, target, title, "65535.0.42", 9999, ico, preset, mode, quality)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(original, before) {
		t.Fatal("mutated template")
	}
	second, err := BrandWindowsPlayer(original, target, title, "65535.0.42", 9999, ico, preset, mode, quality)
	if err != nil || !bytes.Equal(out, second) {
		t.Fatal("not deterministic", err)
	}
	f, err := pe.NewFile(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	optional := f.OptionalHeader.(*pe.OptionalHeader64)
	if optional.Subsystem != 2 {
		t.Fatal("subsystem changed")
	}
	wantMachine := uint16(0x8664)
	if target == "windows-arm64" {
		wantMachine = 0xaa64
	}
	if f.Machine != wantMachine {
		t.Fatal("machine changed")
	}
	p := int(binary.LittleEndian.Uint32(out[60:]))
	checksumField := p + 24 + 64
	if optional.CheckSum != testChecksum(out, checksumField) {
		t.Fatal("PE checksum mismatch")
	}
	oldFile, err := pe.NewFile(bytes.NewReader(original))
	if err != nil {
		t.Fatal(err)
	}
	defer oldFile.Close()
	oldOptional := oldFile.OptionalHeader.(*pe.OptionalHeader64)
	for _, s := range oldFile.Sections {
		if s.Name == ".rsrc" {
			continue
		}
		a, e := s.Data()
		if e != nil {
			t.Fatal(e)
		}
		after := f.Section(s.Name)
		if after == nil || after.SectionHeader != s.SectionHeader {
			t.Fatalf("section %s header changed", s.Name)
		}
		b, e := after.Data()
		if e != nil || !bytes.Equal(a, b) {
			t.Fatalf("section %s data changed", s.Name)
		}
	}
	r := f.Section(".rsrc")
	oldr := oldFile.Section(".rsrc")
	if r.Offset != oldr.Offset || r.VirtualAddress != oldr.VirtualAddress || int(r.Offset+r.Size) != len(out) || optional.SizeOfImage != (r.VirtualAddress+r.VirtualSize+4095)&^4095 || int64(optional.SizeOfInitializedData) != int64(oldOptional.SizeOfInitializedData)+int64(r.Size)-int64(oldr.Size) {
		t.Fatal("resource/header size incoherence")
	}
	oldResources, newResources := inspectWindowsResources(t, original), inspectWindowsResources(t, out)
	windowPreset, ok := newResources[winResourceKey{10, 12, 0x409}]
	if !ok || len(windowPreset.data) != 4 || winLE.Uint32(windowPreset.data) != uint32(preset) || windowPreset.codepage != 0 {
		t.Fatal("wrong embedded creator window preset", windowPreset)
	}
	windowMode, ok := newResources[winResourceKey{10, 13, 0x409}]
	if !ok || len(windowMode.data) != 4 || winLE.Uint32(windowMode.data) != uint32(mode) || windowMode.codepage != 0 {
		t.Fatal("wrong embedded creator window mode", windowMode)
	}
	graphicsQuality, ok := newResources[winResourceKey{10, 14, 0x409}]
	if !ok || len(graphicsQuality.data) != 4 || winLE.Uint32(graphicsQuality.data) != uint32(quality) || graphicsQuality.codepage != 0 {
		t.Fatal("wrong embedded creator graphics quality", graphicsQuality)
	}
	interactionKey, ok := newResources[winResourceKey{10, 15, 0x409}]
	if !ok || string(interactionKey.data) != gamerelease.DefaultInteractionKey || interactionKey.codepage != 0 {
		t.Fatal("wrong default embedded creator interaction key", interactionKey)
	}
	for k, v := range oldResources {
		if k.kind == 16 || (ico != nil && (k.kind == 3 || k.kind == 14 && k.id == 1)) {
			continue
		}
		n, ok := newResources[k]
		if !ok || !bytes.Equal(v.data, n.data) || v.codepage != n.codepage {
			t.Fatalf("unrelated resource changed: %+v", k)
		}
	}
	ver, err := readWindowsVersion(newResources[winResourceKey{16, 1, 0x409}].data)
	if err != nil {
		t.Fatal(err)
	}
	if got := []uint32{winLE.Uint32(ver.value[8:]), winLE.Uint32(ver.value[12:]), winLE.Uint32(ver.value[16:]), winLE.Uint32(ver.value[20:])}; !slices.Equal(got, []uint32{65535 << 16, 42<<16 | 9999, 65535 << 16, 42<<16 | 9999}) {
		t.Fatal("fixed version", got)
	}
	values := map[string]string{}
	for _, child := range ver.children {
		if child.key == "StringFileInfo" {
			for _, leaf := range child.children[0].children {
				s, e := winUTF16(leaf.value[:len(leaf.value)-2])
				if e != nil {
					t.Fatal(e)
				}
				values[leaf.key] = s
			}
		}
	}
	for k, v := range map[string]string{"ProductName": title, "FileDescription": title, "FileVersion": "65535.0.42.9999", "ProductVersion": "65535.0.42", "ViberealEngineVersion": engineVersion, "ViberealEngineBuild": fmt.Sprint(engineBuild), "InternalName": "Game", "OriginalFilename": "Game.exe"} {
		if values[k] != v {
			t.Errorf("%s=%q want %q", k, values[k], v)
		}
	}
	return out
}

func TestBrandWindowsPlayerWithCreatorInteractionKey(t *testing.T) {
	original := testWindowsPE(t, "windows-amd64", testWindowsResources(t))
	out, err := BrandWindowsPlayerWithSettings(original, "windows-amd64", "Game", "1.2.3", 4, nil, WindowsPlayerSettings{InteractionKey: "KeyQ"})
	if err != nil {
		t.Fatal(err)
	}
	resource := inspectWindowsResources(t, out)[winResourceKey{10, 15, 0x409}]
	if string(resource.data) != "KeyQ" {
		t.Fatal("Windows player did not embed the configured interaction key", resource)
	}
	for _, invalid := range []string{"", "KeyW", "KeyR", "ArrowUp", "Key?", "keyQ"} {
		if out, err := BrandWindowsPlayerWithSettings(original, "windows-amd64", "Game", "1.2.3", 4, nil, WindowsPlayerSettings{InteractionKey: invalid}); err == nil || out != nil {
			t.Fatalf("accepted invalid interaction key %q", invalid)
		}
	}
}

func TestBrandWindowsPlayerResources(t *testing.T) {
	for _, target := range []string{"windows-amd64", "windows-arm64"} {
		for _, custom := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/custom=%t", target, custom), func(t *testing.T) {
				var ico []byte
				if custom {
					ico = testWindowsICO(t)
				}
				original := testWindowsPE(t, target, testWindowsResources(t))
				out := verifyWindowsBrand(t, original, target, ico, "1.17.0", 18, 2)
				resources := inspectWindowsResources(t, out)
				if custom {
					group := resources[winResourceKey{14, 1, 0x409}].data
					if winLE.Uint16(group[4:]) != 6 {
						t.Fatal("missing six icon frames")
					}
					old := inspectWindowsResources(t, original)
					if !bytes.Equal(resources[winResourceKey{3, 1, 0x409}].data, old[winResourceKey{3, 1, 0x409}].data) {
						t.Fatal("other group's shared image lost")
					}
					frames, _ := parseWindowsICO(ico)
					for i, f := range frames {
						id := winLE.Uint16(group[6+i*14+12:])
						if id == 1 || !bytes.Equal(resources[winResourceKey{3, uint32(id), 0x409}].data, f.data) {
							t.Fatal("custom icon frame differs")
						}
					}
				}
			})
		}
	}
}

func TestBrandWindowsPlayerActualTemplates(t *testing.T) {
	for _, target := range []string{"windows-amd64", "windows-arm64"} {
		t.Run(target, func(t *testing.T) {
			path := filepath.Join("testdata", "windows-resources", target+".exe")
			raw, err := os.ReadFile(path)
			if errors.Is(err, os.ErrNotExist) {
				t.Skip("private QA supplies pinned actual player PE fixtures at " + path + "; no executable binaries are committed")
			}
			if err != nil {
				t.Fatal(err)
			}
			// Branding must retain the supplied engine's identity, independently
			// of this test's older synthetic fixture. The QA package verifier
			// separately pins this actual template to the requested release.
			resources := inspectWindowsResources(t, raw)
			version, err := readWindowsVersion(resources[winResourceKey{16, 1, 0x409}].data)
			if err != nil {
				t.Fatal("actual template VERSIONINFO", err)
			}
			if version.key != "VS_VERSION_INFO" || version.kind != 0 || len(version.value) != 52 || winLE.Uint32(version.value) != 0xfeef04bd || winLE.Uint32(version.value[4:]) != 0x10000 {
				t.Fatal("actual template has invalid fixed version metadata")
			}
			majorMinor, patchBuild := winLE.Uint32(version.value[8:]), winLE.Uint32(version.value[12:])
			engineVersion := fmt.Sprintf("%d.%d.%d", majorMinor>>16, majorMinor&0xffff, patchBuild>>16)
			engineBuild := uint16(patchBuild)
			if engineBuild == 0 || winLE.Uint32(version.value[16:]) != majorMinor || winLE.Uint32(version.value[20:]) != patchBuild {
				t.Fatal("actual template has inconsistent engine version metadata")
			}
			verifyWindowsBrand(t, raw, target, nil, engineVersion, engineBuild, 2, 1)
			verifyWindowsBrand(t, raw, target, testWindowsICO(t), engineVersion, engineBuild)
		})
	}
}

func TestBrandWindowsPlayerIdentityValidation(t *testing.T) {
	original := testWindowsPE(t, "windows-amd64", testWindowsResources(t))
	cases := []struct {
		name, title, version string
		build                int
		target               string
	}{{"empty-title", "", "1.0.0", 1, "windows-amd64"}, {"long-title", strings.Repeat("界", 81), "1.0.0", 1, "windows-amd64"}, {"invalid-utf8", string([]byte{0xff}), "1.0.0", 1, "windows-amd64"}, {"nul", "a\x00b", "1.0.0", 1, "windows-amd64"}, {"control", "a\nb", "1.0.0", 1, "windows-amd64"}, {"line-separator", "a\u2028b", "1.0.0", 1, "windows-amd64"}, {"paragraph-separator", "a\u2029b", "1.0.0", 1, "windows-amd64"}, {"leading-zero", "Game", "01.0.0", 1, "windows-amd64"}, {"negative", "Game", "1.-1.0", 1, "windows-amd64"}, {"overflow", "Game", "65536.0.0", 1, "windows-amd64"}, {"plus", "Game", "+1.0.0", 1, "windows-amd64"}, {"four-parts", "Game", "1.0.0.1", 1, "windows-amd64"}, {"zero-build", "Game", "1.0.0", 0, "windows-amd64"}, {"large-build", "Game", "1.0.0", 10000, "windows-amd64"}, {"wrong-arch", "Game", "1.0.0", 1, "windows-arm64"}, {"bad-target", "Game", "1.0.0", 1, "windows-386"}}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if out, err := BrandWindowsPlayer(original, c.target, c.title, c.version, c.build, nil); err == nil || out != nil {
				t.Fatal("accepted invalid identity")
			}
		})
	}
	if _, err := BrandWindowsPlayer(original, "windows-amd64", strings.Repeat("🚀", 80), "0.65535.0", 9999, nil); err != nil {
		t.Fatal(err)
	}
	for _, preset := range []int{-1, 4} {
		if out, err := BrandWindowsPlayer(original, "windows-amd64", "Game", "1.0.0", 1, nil, preset); err == nil || out != nil {
			t.Fatal("accepted invalid creator window preset", preset)
		}
	}
	for _, mode := range []int{-1, 2} {
		if out, err := BrandWindowsPlayer(original, "windows-amd64", "Game", "1.0.0", 1, nil, 0, mode); err == nil || out != nil {
			t.Fatal("accepted invalid creator window mode", mode)
		}
	}
	for _, quality := range []int{-1, 2} {
		if out, err := BrandWindowsPlayer(original, "windows-amd64", "Game", "1.0.0", 1, nil, 0, 0, quality); err == nil || out != nil {
			t.Fatal("accepted invalid creator graphics quality", quality)
		}
	}
	if out, err := BrandWindowsPlayer(original, "windows-amd64", "Game", "1.0.0", 1, nil, 0, 0, 0, 1); err == nil || out != nil {
		t.Fatal("accepted too many window settings")
	}
	r := testWindowsResources(t)
	r[winResourceKey{16, 1, 0x409}] = winResource{data: testWindowsVersion(t, 65535)}
	out, err := BrandWindowsPlayer(testWindowsPE(t, "windows-amd64", r), "windows-amd64", "Game", "1.0.0", 1, nil)
	if err != nil || !bytes.Contains(out, winUTF16Bytes("65535\x00")) {
		t.Fatal("engine build range wrongly narrowed", err)
	}
}

func TestBrandWindowsPlayerRejectReservedWindowPresetResource(t *testing.T) {
	resources := testWindowsResources(t)
	resources[winResourceKey{10, 12, 0x409}] = winResource{data: []byte("template-owned")}
	if out, err := BrandWindowsPlayer(testWindowsPE(t, "windows-amd64", resources), "windows-amd64", "Game", "1.0.0", 1, nil); err == nil || out != nil {
		t.Fatal("overwrote a template-owned reserved window resource")
	}
}

func TestBrandWindowsPlayerRejectReservedWindowModeResource(t *testing.T) {
	resources := testWindowsResources(t)
	resources[winResourceKey{10, 13, 0x409}] = winResource{data: []byte("template-owned")}
	if out, err := BrandWindowsPlayer(testWindowsPE(t, "windows-amd64", resources), "windows-amd64", "Game", "1.0.0", 1, nil); err == nil || out != nil {
		t.Fatal("overwrote a template-owned reserved mode resource")
	}
}

func TestBrandWindowsPlayerRejectReservedGraphicsQualityResource(t *testing.T) {
	resources := testWindowsResources(t)
	resources[winResourceKey{10, 14, 0x409}] = winResource{data: []byte("template-owned")}
	if out, err := BrandWindowsPlayer(testWindowsPE(t, "windows-amd64", resources), "windows-amd64", "Game", "1.0.0", 1, nil); err == nil || out != nil {
		t.Fatal("overwrote a template-owned reserved graphics quality resource")
	}
}

func TestBrandWindowsPlayerRejectReservedInteractionKeyResource(t *testing.T) {
	resources := testWindowsResources(t)
	resources[winResourceKey{10, 15, 0x409}] = winResource{data: []byte("template-owned")}
	if out, err := BrandWindowsPlayer(testWindowsPE(t, "windows-amd64", resources), "windows-amd64", "Game", "1.0.0", 1, nil); err == nil || out != nil {
		t.Fatal("overwrote a template-owned reserved interaction key resource")
	}
}

func TestBrandWindowsPlayerRejectMalformedPE(t *testing.T) {
	original := testWindowsPE(t, "windows-amd64", testWindowsResources(t))
	const o = 88
	const r = 368
	cases := map[string]func([]byte) []byte{
		"overlay": func(b []byte) []byte { return append(b, 1) }, "odd-pe-offset": func(b []byte) []byte { winLE.PutUint32(b[60:], 65); return b }, "bad-magic": func(b []byte) []byte { b[0] = 0; return b }, "dll": func(b []byte) []byte { winLE.PutUint16(b[86:], 0x2002); return b }, "console": func(b []byte) []byte { winLE.PutUint16(b[o+68:], 3); return b },
		"raw-overlap": func(b []byte) []byte { winLE.PutUint32(b[r+20:], 512); return b }, "virtual-overlap": func(b []byte) []byte { winLE.PutUint32(b[r+12:], 4096); return b }, "entry-resource": func(b []byte) []byte { winLE.PutUint32(b[o+16:], 8192); return b }, "resource-directory-outside": func(b []byte) []byte { winLE.PutUint32(b[o+128:], 4096); return b }, "resource-size-overflow": func(b []byte) []byte { winLE.PutUint32(b[r+8:], 0xffffffff); return b }, "security": func(b []byte) []byte { winLE.PutUint32(b[o+144:], 512); winLE.PutUint32(b[o+148:], 32); return b }, "import-in-resource": func(b []byte) []byte { winLE.PutUint32(b[o+120:], 8192); winLE.PutUint32(b[o+124:], 20); return b }, "unsupported-directory": func(b []byte) []byte { winLE.PutUint32(b[o+160:], 4096); winLE.PutUint32(b[o+164:], 20); return b }, "symbols-in-resource": func(b []byte) []byte { winLE.PutUint32(b[76:], 1024); return b }, "resource-cycle": func(b []byte) []byte { winLE.PutUint32(b[1024+20:], 0x80000000); return b }, "named-resource": func(b []byte) []byte { winLE.PutUint16(b[1024+12:], 1); return b }, "unsorted-resource": func(b []byte) []byte { winLE.PutUint32(b[1024+24:], 3); return b }, "resource-data-overlap": func(b []byte) []byte {
			at := winLE.Uint32(b[1024+20:]) & 0x7fffffff
			at = winLE.Uint32(b[1024+at+20:]) & 0x7fffffff
			at = winLE.Uint32(b[1024+at+20:])
			winLE.PutUint32(b[1024+at:], 8192)
			return b
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			bad := mutate(bytes.Clone(original))
			before := bytes.Clone(bad)
			if out, err := BrandWindowsPlayer(bad, "windows-amd64", "Game", "1.0.0", 1, nil); err == nil || out != nil {
				t.Fatal("accepted malformed PE")
			}
			if !bytes.Equal(bad, before) {
				t.Fatal("mutated failure input")
			}
		})
	}
}

func TestBrandWindowsPlayerRejectResourceReferences(t *testing.T) {
	for _, name := range []string{"relocation-location", "relocation-value", "import-name", "import-thunk", "unwind-record", "unwind-handler"} {
		t.Run(name, func(t *testing.T) {
			b := testWindowsPE(t, "windows-amd64", testWindowsResources(t))
			const o = 88
			switch name {
			case "relocation-location", "relocation-value":
				winLE.PutUint32(b[o+152:], 4096)
				winLE.PutUint32(b[o+156:], 12)
				winLE.PutUint32(b[512:], 4096)
				winLE.PutUint32(b[516:], 12)
				winLE.PutUint16(b[520:], 0xa010)
				if name == "relocation-location" {
					winLE.PutUint32(b[512:], 8192)
				} else {
					winLE.PutUint64(b[528:], 0x140000000+8192)
				}
			case "import-name", "import-thunk":
				clear(b[512:1024])
				winLE.PutUint32(b[o+120:], 4096)
				winLE.PutUint32(b[o+124:], 40)
				winLE.PutUint32(b[o+208:], 4192)
				winLE.PutUint32(b[o+212:], 16)
				winLE.PutUint32(b[512:], 4160)
				winLE.PutUint32(b[524:], 4224)
				winLE.PutUint32(b[528:], 4192)
				copy(b[640:], "kernel32.dll\x00")
				winLE.PutUint64(b[576:], 4256)
				winLE.PutUint64(b[608:], 4256)
				copy(b[674:], "ExitProcess\x00")
				if name == "import-name" {
					winLE.PutUint32(b[524:], 8192)
				} else {
					winLE.PutUint64(b[576:], 8192)
					winLE.PutUint64(b[608:], 8192)
				}
			case "unwind-record", "unwind-handler":
				clear(b[512:1024])
				winLE.PutUint32(b[o+136:], 4096)
				winLE.PutUint32(b[o+140:], 12)
				winLE.PutUint32(b[512:], 4096)
				winLE.PutUint32(b[516:], 4100)
				winLE.PutUint32(b[520:], 4160)
				b[576] = 9
				winLE.PutUint32(b[580:], 8192)
				if name == "unwind-record" {
					winLE.PutUint32(b[520:], 8192)
				}
			}
			if _, err := BrandWindowsPlayer(b, "windows-amd64", "Game", "1.0.0", 1, nil); err == nil {
				t.Fatal("accepted reference to rewritten resource")
			}
		})
	}
}

func TestBrandWindowsPlayerRejectVersionMetadata(t *testing.T) {
	for _, name := range []string{"missing", "extra-language", "wrong-role", "numeric-mismatch", "engine-keys", "duplicate-string", "invalid-utf16"} {
		t.Run(name, func(t *testing.T) {
			r := testWindowsResources(t)
			key := winResourceKey{16, 1, 0x409}
			v := r[key]
			switch name {
			case "missing":
				delete(r, key)
			case "extra-language":
				r[winResourceKey{16, 1, 1042}] = v
			default:
				node, err := readWindowsVersion(v.data)
				if err != nil {
					t.Fatal(err)
				}
				table := &node.children[0].children[0]
				switch name {
				case "numeric-mismatch":
					winLE.PutUint32(node.value[8:], 2<<16)
				case "duplicate-string":
					table.children = append(table.children, table.children[0])
				case "engine-keys":
					table.children = append(table.children, winVersionBlock{key: "ViberealEngineBuild", kind: 1, value: winUTF16Bytes("18\x00")})
				default:
					for i := range table.children {
						if table.children[i].key == "FileDescription" {
							if name == "wrong-role" {
								table.children[i].value = winUTF16Bytes("Vibereal Studio\x00")
							} else {
								table.children[i].value = []byte{0, 0xd8, 0, 0}
							}
						}
					}
				}
				v.data, err = encodeWindowsVersion(node)
				if err != nil {
					t.Fatal(err)
				}
				r[key] = v
			}
			if _, err := BrandWindowsPlayer(testWindowsPE(t, "windows-amd64", r), "windows-amd64", "Game", "1.0.0", 1, nil); err == nil {
				t.Fatal("accepted invalid engine metadata")
			}
		})
	}
}

func TestBrandWindowsPlayerRejectICO(t *testing.T) {
	original := testWindowsPE(t, "windows-amd64", testWindowsResources(t))
	ico := testWindowsICO(t)
	cases := map[string]func([]byte) []byte{"empty": func([]byte) []byte { return []byte{} }, "count": func(b []byte) []byte { winLE.PutUint16(b[4:], 17); return b }, "duplicate-size": func(b []byte) []byte { b[22], b[23] = 16, 16; return b }, "overlap": func(b []byte) []byte { winLE.PutUint32(b[18:], 6); return b }, "overflow": func(b []byte) []byte { winLE.PutUint32(b[14:], 0xffffffff); return b }, "crc": func(b []byte) []byte { at := winLE.Uint32(b[18:]); b[at+29] ^= 1; return b }, "dimensions": func(b []byte) []byte { b[6], b[7] = 32, 32; return b }, "trailing": func(b []byte) []byte { return append(b, 1) }, "too-large": func([]byte) []byte { return make([]byte, windowsIconLimit+1) }}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := BrandWindowsPlayer(original, "windows-amd64", "Game", "1.0.0", 1, mutate(bytes.Clone(ico))); err == nil {
				t.Fatal("accepted malformed icon")
			}
		})
	}
	r := testWindowsResources(t)
	group := r[winResourceKey{14, 2, 0x409}]
	group.data = bytes.Clone(group.data)
	winLE.PutUint16(group.data[18:], 99)
	r[winResourceKey{14, 2, 0x409}] = group
	if _, err := BrandWindowsPlayer(testWindowsPE(t, "windows-amd64", r), "windows-amd64", "Game", "1.0.0", 1, ico); err == nil {
		t.Fatal("accepted broken other icon group")
	}
}

func TestFinalizeWindowsChecksumPayload(t *testing.T) {
	for _, target := range []string{"windows-amd64", "windows-arm64"} {
		t.Run(target, func(t *testing.T) {
			raw, err := BrandWindowsPlayer(testWindowsPE(t, target, testWindowsResources(t)), target, "Checksum Game", "1.2.3", 9, nil)
			if err != nil {
				t.Fatal(err)
			}
			file, err := os.CreateTemp(t.TempDir(), "game-*.exe")
			if err != nil {
				t.Fatal(err)
			}
			defer file.Close()
			if _, err = file.Write(raw); err != nil {
				t.Fatal(err)
			}
			project := []byte(`{"version":12,"name":"odd"}`)
			if err = AppendProject(file, project); err != nil {
				t.Fatal(err)
			}
			if _, err = file.Seek(7, io.SeekStart); err != nil {
				t.Fatal(err)
			}
			if err = FinalizeWindowsChecksum(file); err != nil {
				t.Fatal(err)
			}
			position, err := file.Seek(0, io.SeekCurrent)
			if err != nil || position != 7 {
				t.Fatal("position not restored")
			}
			out, err := os.ReadFile(file.Name())
			if err != nil {
				t.Fatal(err)
			}
			field := int(winLE.Uint32(out[60:])) + 24 + 64
			if winLE.Uint32(out[field:]) != testChecksum(out, field) {
				t.Fatal("whole-file checksum incorrect")
			}
			got, err := ReadExecutableProject(file.Name())
			if err != nil || !bytes.Equal(got, project) {
				t.Fatal("payload footer damaged", err)
			}
			if err = FinalizeWindowsChecksum(file); err != nil {
				t.Fatal(err)
			}
			again, err := os.ReadFile(file.Name())
			if err != nil || !bytes.Equal(again, out) {
				t.Fatal("checksum not idempotent")
			}
		})
	}
}

type checksumFaultFile struct {
	data          []byte
	pos           int64
	mode          string
	reads, writes int
}

var checksumFault = errors.New("injected I/O failure")

func (f *checksumFaultFile) Read(p []byte) (int, error) {
	f.reads++
	if f.mode == "read" && f.reads >= 3 {
		return 0, checksumFault
	}
	if f.mode == "short-read" && f.reads >= 3 {
		return 0, io.EOF
	}
	if f.pos >= int64(len(f.data)) {
		return 0, io.EOF
	}
	n := copy(p, f.data[f.pos:])
	f.pos += int64(n)
	return n, nil
}
func (f *checksumFaultFile) Write(p []byte) (int, error) {
	f.writes++
	if f.mode == "write" {
		return 0, checksumFault
	}
	if f.mode == "short-write" {
		return 2, nil
	}
	n := copy(f.data[f.pos:], p)
	f.pos += int64(n)
	return n, nil
}
func (f *checksumFaultFile) Seek(offset int64, whence int) (int64, error) {
	if f.mode == "initial-seek" && whence == io.SeekCurrent {
		return 0, checksumFault
	}
	if f.mode == "seek-end" && whence == io.SeekEnd {
		return 0, checksumFault
	}
	if f.mode == "restore" && whence == io.SeekStart && offset == 7 {
		return 0, checksumFault
	}
	p := offset
	switch whence {
	case io.SeekCurrent:
		p += f.pos
	case io.SeekEnd:
		p += int64(len(f.data))
	}
	if f.mode == "oversize" && whence == io.SeekEnd {
		p = windowsExportLimit + 1
	}
	if f.mode == "changed-length" && whence == io.SeekEnd && f.reads >= 3 {
		p++
	}
	if p < 0 {
		return 0, checksumFault
	}
	f.pos = p
	return p, nil
}

func TestFinalizeWindowsChecksumFailures(t *testing.T) {
	if err := FinalizeWindowsChecksum(nil); err == nil {
		t.Fatal("accepted nil")
	}
	raw := testWindowsPE(t, "windows-amd64", testWindowsResources(t))
	for _, mode := range []string{"initial-seek", "seek-end", "read", "short-read", "write", "short-write", "restore", "oversize", "changed-length"} {
		t.Run(mode, func(t *testing.T) {
			file := &checksumFaultFile{data: bytes.Clone(raw), pos: 7, mode: mode}
			if err := FinalizeWindowsChecksum(file); err == nil {
				t.Fatal("ignored injected failure")
			}
			if mode != "initial-seek" && mode != "restore" && file.pos != 7 {
				t.Fatal("failed to restore position", file.pos)
			}
		})
	}
	for _, mode := range []string{"small", "magic", "odd-pe", "large-optional"} {
		t.Run(mode, func(t *testing.T) {
			data := bytes.Clone(raw)
			switch mode {
			case "small":
				data = data[:63]
			case "magic":
				data[0] = 0
			case "odd-pe":
				winLE.PutUint32(data[60:], 65)
			case "large-optional":
				winLE.PutUint16(data[84:], 0xffff)
			}
			file := &checksumFaultFile{data: data, pos: 7}
			if err := FinalizeWindowsChecksum(file); err == nil || file.pos != 7 {
				t.Fatal("malformed header/restore", err, file.pos)
			}
		})
	}
}
