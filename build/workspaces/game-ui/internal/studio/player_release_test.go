package studioapp

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

func TestPackagedReleaseRejectsAuthoringEnvelope(t *testing.T) {
	for _, version := range []int{1, 3, 12, 13} {
		t.Run(fmt.Sprint(version), func(t *testing.T) {
			p := releaseProjectFixture(t, version)
			p.Release = releaseSettingsFixture()
			raw, err := p.portable()
			if err != nil {
				t.Fatal(err)
			}
			before := bytes.Clone(raw)
			if _, err := parseProject(raw); err != nil {
				t.Fatal("editor must retain saved-file support", err)
			}
			if _, err := parsePackagedProject(raw); err == nil || !strings.Contains(err.Error(), "파일 형식 14") {
				t.Fatal("player admitted authoring-only envelope", err)
			}
			if !bytes.Equal(raw, before) {
				t.Fatal("admission changed input")
			}
		})
	}
}

func TestPackagedReleasePreservesCoreReadersAndUIAdmission(t *testing.T) {
	for version := 1; version <= 13; version++ {
		t.Run(fmt.Sprint(version), func(t *testing.T) {
			p := releaseProjectFixture(t, version)
			raw, err := p.portable()
			if err != nil {
				t.Fatal(err)
			}
			parsed, err := parsePackagedProject(raw)
			if err != nil || parsed.Version != version || parsed.Release != nil {
				t.Fatal("existing core reader changed", version, err)
			}
			if version == 13 && parsed.checkGameUIRuntime() == nil {
				t.Fatal("reader capability lifted UI13 product guard")
			}
		})
	}
	for _, raw := range [][]byte{[]byte(`{"version":15}`), []byte(`{"version":14.0}`), []byte(`{"version":12,"version":14}`), []byte(`null`)} {
		if _, err := parsePackagedProject(raw); err == nil {
			t.Fatal("malformed game admitted", string(raw))
		}
	}
}
