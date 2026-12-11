package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"vibereal.studio/editor/internal/gamebundle"
)

func TestReleaseContractCLIConsumerRoundTrip(t *testing.T) {
	var out bytes.Buffer
	if err := run([]string{"describe"}, nil, &out); err != nil {
		t.Fatal(err)
	}
	var described gamebundle.TemplateContract
	if err := json.Unmarshal(out.Bytes(), &described); err != nil || described != gamebundle.CurrentContract() {
		t.Fatal("description differs from actual consumer", err)
	}
	hashes := map[string]string{"macos-universal": strings.Repeat("0", 64),
		"windows-amd64": strings.Repeat("1", 64), "windows-arm64": strings.Repeat("2", 64)}
	input, _ := json.Marshal(hashes)
	out.Reset()
	if err := run([]string{"create"}, bytes.NewReader(input), &out); err != nil {
		t.Fatal(err)
	}
	created := bytes.Clone(out.Bytes())
	if err := gamebundle.ValidateCapabilities(created); err != nil {
		t.Fatal("CLI generation rejected by consumer", err)
	}
	out.Reset()
	if err := run([]string{"validate"}, bytes.NewReader(created), &out); err != nil || !bytes.Equal(created, out.Bytes()) {
		t.Fatal("CLI validation changed canonical manifest", err)
	}
	var historical map[string]any
	if err := json.Unmarshal(created, &historical); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"version", "projectVersion", "sceneVersion", "meshVersion", "desktopVersion", "engineVersion", "compiledBehaviorVersion", "runtimeUIVersion", "windowsProjectCompressionVersion"} {
		t.Run("reject old "+field, func(t *testing.T) {
			old := historical[field]
			historical[field] = old.(float64) - 1
			bad, _ := json.Marshal(historical)
			historical[field] = old
			out.Reset()
			if err := run([]string{"validate"}, bytes.NewReader(bad), &out); err == nil || out.Len() != 0 {
				t.Fatal("old contract passed CLI consumer", err)
			}
		})
	}
}

func TestReleaseContractCLIStrictInput(t *testing.T) {
	hashes := fmt.Sprintf(`{"macos-universal":%q,"windows-amd64":%q,"windows-arm64":%q}`,
		strings.Repeat("a", 64), strings.Repeat("b", 64), strings.Repeat("c", 64))
	cases := map[string]string{
		"missing": `{}`, "null": `null`, "array": `[]`, "empty": "",
		"duplicate":      `{"macos-universal":"bad",` + hashes[1:],
		"unknown":        `{"unknown":"bad",` + hashes[1:],
		"null hash":      strings.Replace(hashes, `"`+strings.Repeat("a", 64)+`"`, `null`, 1),
		"uppercase hash": strings.Replace(hashes, strings.Repeat("a", 64), strings.Repeat("A", 64), 1),
		"trailing":       hashes + `{}`, "oversized": hashes + strings.Repeat(" ", 4096),
		"invalid UTF8": hashes + string([]byte{0xff}), "UTF8 BOM": "\ufeff" + hashes,
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			var out bytes.Buffer
			if err := run([]string{"create"}, strings.NewReader(raw), &out); err == nil || out.Len() != 0 {
				t.Fatal("invalid input produced a manifest", err, out.String())
			}
		})
	}
	for _, args := range [][]string{nil, {"unknown"}, {"create", "extra"}, {"describe", "extra"}} {
		var out bytes.Buffer
		if err := run(args, strings.NewReader(hashes), &out); err == nil || out.Len() != 0 {
			t.Fatal("invalid command produced stdout", args)
		}
	}
}
