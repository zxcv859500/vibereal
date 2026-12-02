package studioapp

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"vibereal.studio/editor/internal/gamebundle"
)

// This checks the export data boundary. The injected Windows template is a
// payload carrier, not a runnable PE; native game execution is separate QA.
func TestPrefabExportsCompileAuthoringWithoutChangingSource(t *testing.T) {
	p := prefabCoreProject(t)
	p.ActiveLevelID = "b"
	p.Assets = []Asset{{ID: "used", Name: "사용 모델", Model: triangleAsset()}, {ID: "unused", Name: "미사용 모델", Model: triangleAsset()}}
	p.Prefabs[0].Objects[0].AssetID = "used"
	p.PrefabInstances[1].Overrides = []PrefabOverride{{Kind: "object", SourceID: "door", Path: []string{"color"}, Value: json.RawMessage(`"#00ff00"`)}}
	before, err := p.portable()
	if err != nil {
		t.Fatal(err)
	}
	verify := func(t *testing.T, raw []byte) {
		t.Helper()
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(raw, &fields); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"prefabs", "prefabInstances", "prefabRuleOrders"} {
			if _, exists := fields[name]; exists {
				t.Fatal("export retained authoring metadata", name)
			}
		}
		compiled, err := parseProject(raw)
		if err != nil || compiled.Version != 10 || compiled.StartLevelID != "a" {
			t.Fatal("invalid compiled project", err)
		}
		if len(compiled.Assets) != 1 || compiled.Assets[0].ID != "used" {
			t.Fatal("used prefab model missing or unused library asset included")
		}
		for _, level := range p.Levels {
			expected := mustProjectView(t, p, level.ID)
			expected.Assets = referencedAssets(expected.Assets, map[string]bool{"used": true})
			if actual := mustProjectView(t, compiled, level.ID); !reflect.DeepEqual(actual, expected) {
				t.Fatal("export changed effective instances, bindings or rule order", level.ID)
			}
		}
	}
	a := &studio{files: os.DirFS("../../web")}
	page, err := a.exportGame(p)
	if err != nil {
		t.Fatal(err)
	}
	_, data, found := strings.Cut(page, "\nconst scene=")
	if !found {
		t.Fatal("exported page lacks project payload")
	}
	var payload json.RawMessage
	if err := json.NewDecoder(strings.NewReader(data)).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	verify(t, payload)
	for _, target := range []string{"windows-amd64", "windows-arm64"} {
		t.Run(target, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "Game.exe")
			err := exportNativeGameWithTemplate(t.Context(), p, target, file, func(got string) (io.ReadCloser, error) {
				if got != target {
					t.Fatal("wrong export target", got)
				}
				return io.NopCloser(strings.NewReader("payload-only-template")), nil
			})
			if err != nil {
				t.Fatal(err)
			}
			raw, err := gamebundle.ReadExecutableProject(file)
			if err != nil {
				t.Fatal(err)
			}
			verify(t, raw)
		})
	}
	after, _ := p.portable()
	if !bytes.Equal(before, after) {
		t.Fatal("export replaced canonical prefab authoring with compiled data")
	}
}
