package studioapp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"testing"
)

func TestProjectCoreVersionBoundaryRejectsReservedAndFutureFormats(t *testing.T) {
	project := componentTypesProjectFixture()
	raw, err := json.Marshal(project)
	if err != nil {
		t.Fatal("marshal current format:", err)
	}
	loaded, err := parseProject(raw)
	if err != nil || loaded.Version != gameProjectFormatVersion {
		t.Fatalf("current format %d was not accepted: version=%d err=%v", gameProjectFormatVersion, loaded.Version, err)
	}

	for _, version := range []int{0, gameReleaseFileVersion, gameSaveFileVersion, gameRuntimeFileVersion, gameProjectFormatVersion + 1, 100} {
		t.Run(fmt.Sprintf("version_%d", version), func(t *testing.T) {
			unsupported := bytes.Replace(raw, []byte(fmt.Sprintf(`"version":%d`, gameProjectFormatVersion)), []byte(fmt.Sprintf(`"version":%d`, version)), 1)
			originalUnsupported := append([]byte(nil), unsupported...)
			if bytes.Equal(unsupported, raw) {
				t.Fatal("test fixture did not replace the top-level project version")
			}
			if _, err := parseProject(unsupported); err == nil {
				t.Fatalf("unsupported project/envelope version %d was accepted", version)
			}
			if !bytes.Equal(unsupported, originalUnsupported) {
				t.Fatal("rejecting an unsupported format mutated its input")
			}
		})
	}
}
