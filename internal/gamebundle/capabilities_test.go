package gamebundle

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"vibereal.studio/editor/internal/enginewire"
)

func validCapabilities() map[string]any {
	return map[string]any{
		"version": 7, "projectVersion": enginewire.ProjectVersion, "sceneVersion": enginewire.SceneVersion,
		"meshVersion": enginewire.MeshVersion, "desktopVersion": 1, "engineVersion": enginewire.Version,
		"compiledBehaviorVersion": enginewire.CompiledBehaviorVersion, "runtimeUIVersion": enginewire.RuntimeUIVersion,
		"gameRuntimeProtocolVersion": GameRuntimeProtocolVersion, "gameReleaseVersion": 1, "savegameRuntimeVersion": 1, "windowsProjectCompressionVersion": 1,
		"hashes": map[string]string{"macos-universal": strings.Repeat("a", 64), "windows-amd64": strings.Repeat("b", 64), "windows-arm64": strings.Repeat("c", 64)},
	}
}

func TestCreateCapabilitiesUsesConsumerContract(t *testing.T) {
	want := TemplateContract{
		Version: 7, ProjectVersion: enginewire.ProjectVersion, SceneVersion: enginewire.SceneVersion,
		MeshVersion: enginewire.MeshVersion, DesktopVersion: desktopProtocolVersion, EngineVersion: enginewire.Version,
		CompiledBehaviorVersion: enginewire.CompiledBehaviorVersion, RuntimeUIVersion: enginewire.RuntimeUIVersion,
		GameRuntimeProtocolVersion: GameRuntimeProtocolVersion, GameReleaseVersion: 1,
		SavegameRuntimeVersion: 1, WindowsProjectCompressionVersion: 1,
	}
	if CurrentContract() != want {
		t.Fatal("producer description differs from consumer constants")
	}
	description := CurrentContract()
	description.EngineVersion++
	if CurrentContract() != want {
		t.Fatal("caller changed the current contract")
	}
	hashes := validCapabilities()["hashes"].(map[string]string)
	raw, err := CreateCapabilities(hashes)
	if err != nil || ValidateCapabilities(raw) != nil {
		t.Fatalf("generated manifest rejected by consumer: %s %v", raw, err)
	}
	var parsed capabilities
	if err := json.Unmarshal(raw, &parsed); err != nil || parsed.TemplateContract != want {
		t.Fatal("generated metadata differs from consumer", err, parsed)
	}
	reversed := map[string]string{"windows-arm64": hashes["windows-arm64"],
		"windows-amd64": hashes["windows-amd64"], "macos-universal": hashes["macos-universal"]}
	again, err := CreateCapabilities(reversed)
	if err != nil || !bytes.Equal(raw, again) {
		t.Fatal("manifest is not deterministic", err)
	}
	for _, bad := range []map[string]string{nil, {}, {"macos-universal": strings.Repeat("a", 64)},
		{"macos-universal": strings.Repeat("a", 64), "windows-amd64": strings.Repeat("b", 64), "windows-arm64": strings.Repeat("C", 64)},
		{"macos-universal": strings.Repeat("a", 64), "windows-amd64": strings.Repeat("b", 64), "unknown": strings.Repeat("c", 64)}} {
		if data, err := CreateCapabilities(bad); err == nil || data != nil {
			t.Fatalf("producer returned an invalid manifest: %s %v", data, err)
		}
	}
}

func TestTemplateCapabilitiesRejectIncompatibleAndMalformed(t *testing.T) {
	valid, _ := json.Marshal(validCapabilities())
	if err := ValidateCapabilities(valid); err != nil {
		t.Fatal(err)
	}
	check := func(name string, raw []byte) {
		t.Helper()
		t.Run(name, func(t *testing.T) {
			if err := ValidateCapabilities(raw); err == nil {
				t.Fatalf("accepted invalid template contract: %s", raw)
			}
		})
	}
	for _, key := range []string{"version", "projectVersion", "sceneVersion", "meshVersion", "desktopVersion", "engineVersion", "compiledBehaviorVersion", "runtimeUIVersion", "gameRuntimeProtocolVersion", "gameReleaseVersion", "savegameRuntimeVersion", "windowsProjectCompressionVersion", "hashes"} {
		contract := validCapabilities()
		delete(contract, key)
		raw, _ := json.Marshal(contract)
		check("missing "+key, raw)
		contract = validCapabilities()
		for _, bad := range []any{nil, true, "1", 0, 99, 1.5} {
			contract[key] = bad
			raw, _ := json.Marshal(contract)
			check(fmt.Sprintf("wrong %s=%v", key, bad), raw)
		}
	}
	legacy := validCapabilities()
	legacy["version"] = 1
	delete(legacy, "desktopVersion")
	delete(legacy, "engineVersion")
	raw, _ := json.Marshal(legacy)
	check("legacy manifest v1", raw)
	legacy = validCapabilities()
	legacy["version"], legacy["projectVersion"], legacy["engineVersion"] = 2, 12, 5
	for _, key := range []string{"sceneVersion", "compiledBehaviorVersion", "runtimeUIVersion", "gameRuntimeProtocolVersion", "gameReleaseVersion", "savegameRuntimeVersion", "windowsProjectCompressionVersion"} {
		delete(legacy, key)
	}
	raw, _ = json.Marshal(legacy)
	check("legacy v2 manifest lacks UI capabilities", raw)
	legacy = validCapabilities()
	legacy["version"] = 3
	delete(legacy, "gameRuntimeProtocolVersion")
	delete(legacy, "gameReleaseVersion")
	raw, _ = json.Marshal(legacy)
	check("previous v3 manifest lacks runtime envelope support", raw)
	future := validCapabilities()
	future["version"] = 8
	raw, _ = json.Marshal(future)
	check("future v8 manifest", raw)
	previous := validCapabilities()
	previous["projectVersion"] = enginewire.ProjectVersion - 1
	raw, _ = json.Marshal(previous)
	check("previous project capability", raw)
	previous = validCapabilities()
	previous["engineVersion"] = enginewire.Version - 1
	raw, _ = json.Marshal(previous)
	check("previous engine capability", raw)
	for i, hashes := range []map[string]string{
		{},
		{"macos-universal": strings.Repeat("a", 64), "windows-amd64": strings.Repeat("b", 64)},
		{"macos-universal": strings.Repeat("A", 64), "windows-amd64": strings.Repeat("b", 64), "windows-arm64": strings.Repeat("c", 64)},
		{"macos-universal": strings.Repeat("g", 64), "windows-amd64": strings.Repeat("b", 64), "windows-arm64": strings.Repeat("c", 64)},
		{"macos-universal": strings.Repeat("a", 63), "windows-amd64": strings.Repeat("b", 64), "windows-arm64": strings.Repeat("c", 64)},
		{"macos-universal": strings.Repeat("a", 64), "windows-amd64": strings.Repeat("b", 64), "windows-arm64": strings.Repeat("c", 64), "unknown": strings.Repeat("d", 64)},
	} {
		contract := validCapabilities()
		contract["hashes"] = hashes
		raw, _ := json.Marshal(contract)
		check(fmt.Sprintf("invalid hashes %d", i), raw)
	}
	check("unknown field", append([]byte(`{"unknown":1,`), valid[1:]...))
	check("wrong case", bytes.Replace(valid, []byte(`"desktopVersion"`), []byte(`"DesktopVersion"`), 1))
	check("duplicate", append([]byte(`{"version":7,`), valid[1:]...))
	check("nested duplicate", bytes.Replace(valid, []byte(`"hashes":{`), []byte(`"hashes":{"macos-universal":"bad",`), 1))
	check("trailing JSON", append(bytes.Clone(valid), []byte(`{}`)...))
	check("fraction version spelling", bytes.Replace(valid, []byte(`"version":7`), []byte(`"version":7.0`), 1))
	check("invalid UTF-8", append(bytes.Clone(valid), 0xff))
	check("oversized", append(bytes.Clone(valid), bytes.Repeat([]byte(" "), 4096)...))
}
