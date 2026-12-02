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
		"version": 2, "projectVersion": enginewire.ProjectVersion, "meshVersion": 2, "desktopVersion": 1, "engineVersion": 3,
		"hashes": map[string]string{"macos-universal": strings.Repeat("a", 64), "windows-amd64": strings.Repeat("b", 64), "windows-arm64": strings.Repeat("c", 64)},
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
	for _, key := range []string{"version", "projectVersion", "meshVersion", "desktopVersion", "engineVersion", "hashes"} {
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
	previous := validCapabilities()
	previous["projectVersion"] = enginewire.ProjectVersion - 1
	raw, _ = json.Marshal(previous)
	check("previous project capability", raw)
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
	check("duplicate", append([]byte(`{"version":2,`), valid[1:]...))
	check("nested duplicate", bytes.Replace(valid, []byte(`"hashes":{`), []byte(`"hashes":{"macos-universal":"bad",`), 1))
	check("trailing JSON", append(bytes.Clone(valid), []byte(`{}`)...))
	check("fraction version spelling", bytes.Replace(valid, []byte(`"version":2`), []byte(`"version":2.0`), 1))
	check("invalid UTF-8", append(bytes.Clone(valid), 0xff))
	check("oversized", append(bytes.Clone(valid), bytes.Repeat([]byte(" "), 4096)...))
}
