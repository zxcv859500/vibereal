package gamerelease

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
)

func testIcon(t *testing.T, width, height int) string {
	t.Helper()
	image := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			image.SetNRGBA(x, y, color.NRGBA{R: 220, G: 60, B: 120, A: 128})
		}
	}
	var data bytes.Buffer
	if err := png.Encode(&data, image); err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(data.Bytes())
}

func TestSettingsStrictDecodeAndPreserveReceiver(t *testing.T) {
	valid := `{"version":1,"title":"출시 🚀","versionString":"2.3.4","build":7}`
	var settings Settings
	if err := json.Unmarshal([]byte(valid), &settings); err != nil {
		t.Fatal(err)
	}
	before := settings
	for _, raw := range []string{
		`null`, `[]`, `{}`, valid + `{}`,
		strings.Replace(valid, `"version":1`, `"version":1,"version":1`, 1),
		strings.Replace(valid, `"version":1`, `"version":1,"version title":1`, 1),
		strings.Replace(valid, `"version":1`, `"version":1,"unknown":true`, 1),
		strings.Replace(valid, `"version":1`, `"version":6`, 1),
		strings.Replace(valid, `"version":1`, `"version":1,"graphicsQuality":1`, 1),
		strings.Replace(valid, `"version":1`, `"version":1,"interactionKey":"KeyQ"`, 1),
		strings.Replace(valid, `"build":7`, `"build":7,"windowMode":1`, 1),
		strings.Replace(valid, `"build":7`, `"build":null`, 1),
		strings.Replace(valid, `"build":7`, `"build":7.0`, 1),
		strings.Replace(valid, `"build":7`, `"build":true`, 1),
		strings.Replace(valid, `"build":7`, `"build":7,"icon":null`, 1),
		strings.Replace(valid, `"build":7`, `"build":7,"windowPreset":4`, 1),
		strings.Replace(valid, `"build":7`, `"build":7,"windowPreset":true`, 1),
		strings.Replace(valid, `"build":7`, `"build":7,"windowPreset":1.0`, 1),
		strings.Replace(valid, `"출시 🚀"`, `"\uD800"`, 1),
		strings.Replace(valid, `"출시 🚀"`, `"\uDC00"`, 1),
		strings.Replace(valid, `"출시 🚀"`, "\"\xff\"", 1),
		strings.Replace(valid, `"출시 🚀"`, `"line\nname"`, 1),
		strings.Replace(valid, `"출시 🚀"`, `"\u0000"`, 1),
		strings.Replace(valid, `"출시 🚀"`, `" leading"`, 1),
	} {
		t.Run(raw, func(t *testing.T) {
			if err := json.Unmarshal([]byte(raw), &settings); err == nil {
				t.Fatalf("invalid settings accepted: %s", raw)
			}
			if settings != before {
				t.Fatal("failed decoding modified receiver")
			}
		})
	}
	for _, title := range []string{`"\uD83D\uDE80"`, `"a\\b\"c"`, `""`} {
		if err := json.Unmarshal([]byte(strings.Replace(valid, `"출시 🚀"`, title, 1)), &settings); err != nil {
			t.Fatal(title, err)
		}
	}
	var preset Settings
	if err := json.Unmarshal([]byte(`{"version":1,"title":"","versionString":"1.0.0","build":1,"windowPreset":3}`), &preset); err != nil || preset.WindowPreset != 3 {
		t.Fatal("creator window default did not round trip", preset, err)
	}
	var legacy Settings
	if err := json.Unmarshal([]byte(`{"version":1,"title":"","versionString":"1.0.0","build":1}`), &legacy); err != nil || legacy.WindowMode != 0 {
		t.Fatal("legacy release metadata did not default to windowed", legacy, err)
	}
	var mode Settings
	if err := json.Unmarshal([]byte(`{"version":2,"title":"","versionString":"1.0.0","build":1,"windowMode":1}`), &mode); err != nil || mode.WindowMode != 1 {
		t.Fatal("creator default window mode did not round trip", mode, err)
	}
	var quality Settings
	if err := json.Unmarshal([]byte(`{"version":3,"title":"","versionString":"1.0.0","build":1,"graphicsQuality":1}`), &quality); err != nil || quality.GraphicsQuality != 1 {
		t.Fatal("creator default graphics quality did not round trip", quality, err)
	}
	for _, version := range []int{1, 2, 3} {
		raw := fmt.Sprintf(`{"version":%d,"title":"","versionString":"1.0.0","build":1}`, version)
		var legacySettings Settings
		if err := json.Unmarshal([]byte(raw), &legacySettings); err != nil || legacySettings.InteractionKey != "" || Effective(&legacySettings, "Game").InteractionKey != DefaultInteractionKey {
			t.Fatalf("legacy interaction key did not default on export: version=%d settings=%+v err=%v", version, legacySettings, err)
		}
	}
	var input Settings
	if err := json.Unmarshal([]byte(`{"version":4,"title":"","versionString":"1.0.0","build":1,"interactionKey":"KeyQ"}`), &input); err != nil || input.InteractionKey != "KeyQ" {
		t.Fatal("creator interaction key did not round trip", input, err)
	}
	if err := json.Unmarshal([]byte(`{"version":4,"title":"","versionString":"1.0.0","build":1,"saveLocation":"portable"}`), &input); err == nil {
		t.Fatal("legacy metadata accepted a field from version 5")
	}
	if err := json.Unmarshal([]byte(`{"version":5,"title":"","versionString":"1.0.0","build":1,"saveLocation":"portable"}`), &input); err != nil || input.SaveLocation != SaveLocationPortable {
		t.Fatal("creator save location did not round trip", input, err)
	}
	for _, location := range []SaveLocation{"", SaveLocationUserData, SaveLocationPortable} {
		if location != "" && !ValidSaveLocation(location) {
			t.Fatal("valid save location rejected", location)
		}
	}
	if err := json.Unmarshal([]byte(`{"version":5,"title":"","versionString":"1.0.0","build":1,"saveLocation":"../outside"}`), &input); err == nil {
		t.Fatal("arbitrary save path accepted")
	}
}

func TestSettingsLimitsDefaultsAndSnapshot(t *testing.T) {
	if !IsDefault(nil) || !IsDefault(&Settings{Version: 1, VersionString: DefaultVersion, Build: 1}) || !IsDefault(&Settings{Version: MetadataVersion, VersionString: DefaultVersion, Build: 1}) {
		t.Fatal("default profile must not require a new document wrapper")
	}
	if IsDefault(&Settings{Version: 1, VersionString: DefaultVersion, Build: 1, WindowPreset: 1}) {
		t.Fatal("a configured native window size must be retained")
	}
	for _, version := range []string{"0.0.0", "1.2.3", "65535.65535.65535"} {
		if _, err := VersionParts(version); err != nil {
			t.Fatal(version, err)
		}
	}
	for _, version := range []string{"1.0", "1.0.0.1", "01.0.0", "+1.0.0", "1.-1.0", "65536.0.0", "1.0.0-beta", " 1.0.0", "1.0.0 "} {
		if _, err := VersionParts(version); err == nil {
			t.Fatal("invalid release version accepted", version)
		}
	}
	for _, build := range []int{0, 10000, -1} {
		if err := Validate(&Settings{Version: 1, VersionString: DefaultVersion, Build: build}); err == nil {
			t.Fatal("invalid build accepted", build)
		}
	}
	for _, preset := range []int{-1, 4} {
		if err := Validate(&Settings{Version: 1, VersionString: DefaultVersion, Build: 1, WindowPreset: preset}); err == nil {
			t.Fatal("invalid native window preset accepted", preset)
		}
	}
	for _, mode := range []int{-1, 2} {
		if err := Validate(&Settings{Version: MetadataVersion, VersionString: DefaultVersion, Build: 1, WindowMode: mode}); err == nil {
			t.Fatal("invalid native window mode accepted", mode)
		}
	}
	if IsDefault(&Settings{Version: MetadataVersion, VersionString: DefaultVersion, Build: 1, WindowMode: 1}) {
		t.Fatal("a configured full-screen default must be retained")
	}
	if IsDefault(&Settings{Version: MetadataVersion, VersionString: DefaultVersion, Build: 1, GraphicsQuality: 1}) {
		t.Fatal("a configured graphics quality must be retained")
	}
	if !IsDefault(&Settings{Version: MetadataVersion, VersionString: DefaultVersion, Build: 1, InteractionKey: DefaultInteractionKey}) || IsDefault(&Settings{Version: MetadataVersion, VersionString: DefaultVersion, Build: 1, InteractionKey: "KeyQ"}) {
		t.Fatal("default and configured interaction keys were not distinguished")
	}
	if err := Validate(&Settings{Version: LegacyMetadataVersion, VersionString: DefaultVersion, Build: 1, WindowMode: 1}); err == nil {
		t.Fatal("a nondefault window mode was encoded with legacy metadata version 1")
	}
	for _, quality := range []int{-1, 2} {
		if err := Validate(&Settings{Version: MetadataVersion, VersionString: DefaultVersion, Build: 1, GraphicsQuality: quality}); err == nil {
			t.Fatal("invalid creator graphics quality accepted", quality)
		}
	}
	if err := Validate(&Settings{Version: WindowModeMetadataVersion, VersionString: DefaultVersion, Build: 1, GraphicsQuality: 1}); err == nil {
		t.Fatal("graphics quality was encoded with pre-quality metadata version 2")
	}
	if err := Validate(&Settings{Version: GraphicsQualityMetadataVersion, VersionString: DefaultVersion, Build: 1, InteractionKey: "KeyQ"}); err == nil {
		t.Fatal("interaction key was encoded with pre-interaction metadata version 3")
	}
	for _, code := range []string{"KeyW", "KeyA", "KeyS", "KeyD", "KeyR", "ArrowUp", "Space", "keyQ", "Key?", "Digit10", "Key😀"} {
		if ValidInteractionKey(code) || Validate(&Settings{Version: MetadataVersion, VersionString: DefaultVersion, Build: 1, InteractionKey: code}) == nil {
			t.Fatalf("invalid interaction key accepted: %q", code)
		}
	}
	for _, code := range []string{"KeyE", "KeyQ", "Digit0", "Digit9"} {
		if !ValidInteractionKey(code) || Validate(&Settings{Version: MetadataVersion, VersionString: DefaultVersion, Build: 1, InteractionKey: code}) != nil {
			t.Fatalf("valid interaction key rejected: %q", code)
		}
	}
	profile := &Settings{Version: 1, Title: strings.Repeat("🚀", 80), VersionString: "0.1.2", Build: 9999, Icon: &Icon{PNG: testIcon(t, 256, 256)}}
	if err := Validate(profile); err != nil {
		t.Fatal(err)
	}
	copy := Clone(profile)
	copy.Title += "a"
	if err := Validate(copy); err == nil {
		t.Fatal("81 code points accepted")
	}
	copy.Icon.PNG = "changed"
	if copy.Icon == profile.Icon || profile.Icon.PNG == "changed" {
		t.Fatal("profile snapshots alias the mutable icon holder")
	}
	value := Effective(nil, "프로젝트 이름")
	if value.Title != "프로젝트 이름" || value.VersionString != DefaultVersion || value.Build != 1 || value.InteractionKey != DefaultInteractionKey || value.SaveLocation != DefaultSaveLocation {
		t.Fatal("default export identity", value)
	}
	profile.Title = ""
	value = Effective(profile, "현재 이름")
	if value.Title != "현재 이름" || profile.Title != "" || value.Icon == profile.Icon {
		t.Fatal("effective name modified the authoring snapshot")
	}
}

func TestIconIngressAndContainerPixels(t *testing.T) {
	encoded := testIcon(t, 256, 256)
	info, err := InspectIcon(encoded)
	if err != nil || info.Width != 256 || info.Height != 256 || info.Bytes == 0 || len(info.SHA256) != 64 {
		t.Fatal(info, err)
	}
	for _, invalid := range []string{"", encoded + "\n", testIcon(t, 255, 255), testIcon(t, 256, 257), testIcon(t, 1025, 1025)} {
		if _, err := InspectIcon(invalid); err == nil {
			t.Fatal("invalid icon accepted")
		}
	}
	raw, _ := base64.StdEncoding.DecodeString(encoded)
	corrupt := append([]byte(nil), raw...)
	corrupt[len(corrupt)-1] ^= 1
	for _, bad := range [][]byte{corrupt, append(append([]byte(nil), raw...), 0)} {
		if _, err := InspectIcon(base64.StdEncoding.EncodeToString(bad)); err == nil {
			t.Fatal("corrupt/trailing PNG accepted")
		}
	}
	icons, err := BuildIcons(&Icon{PNG: encoded})
	if err != nil {
		t.Fatal(err)
	}
	checkPNG := func(raw []byte, size int) {
		t.Helper()
		picture, err := png.Decode(bytes.NewReader(raw))
		if err != nil || picture.Bounds().Dx() != size || picture.Bounds().Dy() != size {
			t.Fatal("icon image dimensions", size, err)
		}
		pixel := color.NRGBAModel.Convert(picture.At(size/2, size/2)).(color.NRGBA)
		if pixel.A != 128 || pixel.R < 218 || pixel.R > 222 || pixel.G < 58 || pixel.G > 62 || pixel.B < 118 || pixel.B > 122 {
			t.Fatal("alpha/color changed", pixel)
		}
	}
	if binary.LittleEndian.Uint16(icons.ICO[2:]) != 1 || binary.LittleEndian.Uint16(icons.ICO[4:]) != 6 {
		t.Fatal("ICO directory")
	}
	next := 6 + 6*16
	for index, size := range []int{16, 32, 48, 64, 128, 256} {
		entry := icons.ICO[6+index*16:]
		length := int(binary.LittleEndian.Uint32(entry[8:]))
		offset := int(binary.LittleEndian.Uint32(entry[12:]))
		if offset != next || entry[0] != byte(size) || entry[1] != byte(size) {
			t.Fatal("ICO resource offset/dimensions")
		}
		checkPNG(icons.ICO[offset:offset+length], size)
		next += length
	}
	if next != len(icons.ICO) || string(icons.ICNS[:4]) != "icns" || int(binary.BigEndian.Uint32(icons.ICNS[4:])) != len(icons.ICNS) {
		t.Fatal("icon container size")
	}
	wanted := map[string]int{"icp4": 16, "icp5": 32, "icp6": 64, "ic07": 128, "ic08": 256, "ic11": 32, "ic12": 64, "ic13": 256}
	for offset := 8; offset < len(icons.ICNS); {
		kind := string(icons.ICNS[offset : offset+4])
		length := int(binary.BigEndian.Uint32(icons.ICNS[offset+4:]))
		size, exists := wanted[kind]
		if !exists || length < 8 || length > len(icons.ICNS)-offset {
			t.Fatal("ICNS chunk", kind, length)
		}
		checkPNG(icons.ICNS[offset+8:offset+length], size)
		delete(wanted, kind)
		offset += length
	}
	if len(wanted) != 0 {
		t.Fatal("missing icon resolutions", wanted)
	}
	if empty, err := BuildIcons(nil); err != nil || empty.ICO != nil || empty.ICNS != nil {
		t.Fatal("missing custom icon should preserve the template", err)
	}
}

func TestTransparentColorsDoNotBleed(t *testing.T) {
	source := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	source.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 0})
	source.SetNRGBA(1, 0, color.NRGBA{B: 255, A: 255})
	pixel := resizeIcon(source, 1).RGBAAt(0, 0)
	if pixel.R != 0 || pixel.G != 0 || pixel.B != 128 || pixel.A != 128 {
		t.Fatal("transparent RGB contaminated the visible icon", pixel)
	}
}
