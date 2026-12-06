package gamebundle

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestReadEngineIdentityBoundaries(t *testing.T) {
	for _, version := range []string{"0.0.0", "1.17.0", "65535.65535.65535"} {
		for _, build := range []int{1, 9999, 10000, 65535} {
			t.Run(fmt.Sprintf("%s/%d", version, build), func(t *testing.T) {
				want := EngineIdentity{Format: 1, EngineVersion: version, EngineBuild: build}
				raw, err := json.Marshal(want)
				if err != nil {
					t.Fatal(err)
				}
				before := bytes.Clone(raw)
				got, err := ReadEngineIdentity(raw)
				if err != nil || got != want || !bytes.Equal(before, raw) {
					t.Fatalf("engine identity changed, game build limit leaked, or input mutated: %+v %v", got, err)
				}
			})
		}
	}
}

func TestReadEngineIdentityRejectsMalformed(t *testing.T) {
	valid := []byte(`{"format":1,"engineVersion":"1.17.0","engineBuild":18}`)
	check := func(name string, raw []byte) {
		t.Helper()
		t.Run(name, func(t *testing.T) {
			if _, err := ReadEngineIdentity(raw); err == nil {
				t.Fatalf("accepted %s", raw)
			}
		})
	}
	for _, field := range []string{"format", "engineVersion", "engineBuild"} {
		for _, bad := range []any{nil, true, []any{}, map[string]any{}} {
			value := map[string]any{"format": 1, "engineVersion": "1.17.0", "engineBuild": 18}
			value[field] = bad
			raw, _ := json.Marshal(value)
			check(fmt.Sprintf("bad-%s-%v", field, bad), raw)
		}
		var value map[string]any
		json.Unmarshal(valid, &value)
		delete(value, field)
		raw, _ := json.Marshal(value)
		check("missing-"+field, raw)
	}
	for _, version := range []string{"", "1.0", "1.0.0.1", "01.0.0", "+1.0.0", "1.-1.0", "1.0.0 ", "65536.0.0", "1.0.\u2028"} {
		raw, _ := json.Marshal(EngineIdentity{1, version, 18})
		check("version-"+version, raw)
	}
	for _, build := range []int{-1, 0, 65536} {
		raw, _ := json.Marshal(EngineIdentity{1, "1.17.0", build})
		check(fmt.Sprintf("build-%d", build), raw)
	}
	check("format0", bytes.Replace(valid, []byte(`"format":1`), []byte(`"format":0`), 1))
	check("futureformat2", bytes.Replace(valid, []byte(`"format":1`), []byte(`"format":2`), 1))
	check("formatfloat", bytes.Replace(valid, []byte(`"format":1`), []byte(`"format":1.0`), 1))
	check("buildfloat", bytes.Replace(valid, []byte(`"engineBuild":18`), []byte(`"engineBuild":18.0`), 1))
	check("buildexponent", bytes.Replace(valid, []byte(`"engineBuild":18`), []byte(`"engineBuild":18e0`), 1))
	check("buildstring", bytes.Replace(valid, []byte(`"engineBuild":18`), []byte(`"engineBuild":"18"`), 1))
	check("unknown", append([]byte(`{"gameVersion":"9.9.9",`), valid[1:]...))
	check("case", bytes.Replace(valid, []byte(`"format"`), []byte(`"Format"`), 1))
	check("duplicate", append([]byte(`{"format":1,`), valid[1:]...))
	check("trailing", append(bytes.Clone(valid), []byte(`{}`)...))
	check("invalid-utf8", append(bytes.Clone(valid), 0xff))
	check("bom", append([]byte{0xef, 0xbb, 0xbf}, valid...))
	check("oversized", append(bytes.Clone(valid), []byte(strings.Repeat(" ", 4096))...))
	check("nonobject", []byte(`[]`))
}
