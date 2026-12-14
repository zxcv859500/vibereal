package studioapp

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"vibereal.studio/editor/internal/gamerelease"
)

func releaseSettingsFixture() *gamerelease.Settings {
	return &gamerelease.Settings{Version: 1, Title: "출시 게임", VersionString: "2.3.4", Build: 7, WindowPreset: 2}
}

func releaseProjectFixture(t *testing.T, version int) GameProject {
	t.Helper()
	s := sample()
	s.Version = version
	switch version {
	case 3:
		s.Version = 1
	case 11:
		s.Version = 10
	case 13:
		s.Version = 12
	}
	p := singleLevel(s)
	p.Version = version
	p.promoteVersion()
	if err := p.validate(); err != nil || p.Version != version {
		t.Fatal("invalid release test core", version, err)
	}
	return p
}

func TestGameReleaseLegacyFormatsAndEnvelopeRoundTrip(t *testing.T) {
	for version := 1; version <= 13; version++ {
		t.Run(fmt.Sprint(version), func(t *testing.T) {
			p := releaseProjectFixture(t, version)
			before, err := p.portable()
			if err != nil {
				t.Fatal(err)
			}
			plain, err := parseProject(before)
			if err != nil || plain.Release != nil || plain.Version != version {
				t.Fatal("legacy read changed its format", err)
			}
			p.Release = &gamerelease.Settings{Version: 1, VersionString: "1.0.0", Build: 1}
			defaults, err := p.portable()
			if err != nil || !bytes.Equal(defaults, before) {
				t.Fatal("default-only settings changed the saved format", err)
			}
			p.Release = releaseSettingsFixture()
			raw, err := p.portable()
			if err != nil {
				t.Fatal(err)
			}
			if p.Version != version {
				t.Fatal("serialization mutated source version")
			}
			var envelope gameReleaseFile
			if err := json.Unmarshal(raw, &envelope); err != nil || envelope.Version != 14 {
				t.Fatal("missing saved-file envelope", err)
			}
			props, err := objectFields(envelope.Project)
			if err != nil {
				t.Fatal(err)
			}
			if version >= 8 && props["projectFunctions"] == nil || version >= 11 && (props["prefabs"] == nil || props["prefabInstances"] == nil || props["prefabRuleOrders"] == nil) {
				t.Fatal("required core library arrays were lost")
			}
			got, err := parseProject(raw)
			if err != nil || got.Version != max(version, 3) || !reflect.DeepEqual(got.Release, p.Release) {
				t.Fatal("release roundtrip failed", err)
			}
			again, err := got.portable()
			if err != nil || !bytes.Equal(raw, again) {
				t.Fatal("envelope roundtrip was not stable", err)
			}
			if version == 13 && got.checkGameUIRuntime() == nil {
				t.Fatal("empty UI13 escaped admission through release settings")
			}
			got.Release = nil
			reset, err := got.portable()
			if err != nil {
				t.Fatal(err)
			}
			core, err := parseProject(reset)
			if err != nil || core.Version != max(version, 3) || core.Release != nil || bytes.Contains(reset, []byte(`"release"`)) {
				t.Fatal("reset lowered the core or left an envelope", err)
			}
		})
	}
}

func TestGameReleaseEnvelopeRejectsLossyOrAmbiguousFiles(t *testing.T) {
	p := releaseProjectFixture(t, 12)
	core, _ := p.portable()
	release, _ := json.Marshal(releaseSettingsFixture())
	wrap := func(project, settings []byte) []byte {
		return []byte(fmt.Sprintf(`{"version":14,"project":%s,"release":%s}`, project, settings))
	}
	valid := wrap(core, release)
	cases := map[string][]byte{
		"nested envelope":          wrap(valid, release),
		"missing release":          []byte(fmt.Sprintf(`{"version":14,"project":%s}`, core)),
		"null release":             wrap(core, []byte(`null`)),
		"null core":                wrap([]byte(`null`), release),
		"missing core":             []byte(fmt.Sprintf(`{"version":14,"release":%s}`, release)),
		"duplicate outer":          append([]byte(`{"version":14,`), valid[1:]...),
		"unknown outer":            append([]byte(`{"unexpected":true,`), valid[1:]...),
		"case alias":               bytes.Replace(valid, []byte(`"project"`), []byte(`"Project"`), 1),
		"trailing":                 append(bytes.Clone(valid), []byte(` {}`)...),
		"under-version core":       wrap(bytes.Replace(core, []byte(`"version":12`), []byte(`"version":2`), 1), release),
		"scene as core":            wrap(gameUITestJSON(t, sample()), release),
		"core unknown":             wrap(append([]byte(`{"release":{},`), core[1:]...), release),
		"core duplicate":           wrap(append([]byte(`{"version":12,`), core[1:]...), release),
		"core libraries absent":    wrap(bytes.Replace(core, []byte(`"projectFunctions":[],`), nil, 1), release),
		"unknown release":          wrap(core, append([]byte(`{"path":"bad",`), release[1:]...)),
		"duplicate release":        wrap(core, append([]byte(`{"build":7,`), release[1:]...)),
		"null icon":                wrap(core, append([]byte(`{"icon":null,`), release[1:]...)),
		"null build":               wrap(core, bytes.Replace(release, []byte(`"build":7`), []byte(`"build":null`), 1)),
		"invalid metadata version": wrap(core, bytes.Replace(release, []byte(`"version":1`), []byte(`"version":2`), 1)),
		"lone surrogate":           wrap(core, bytes.Replace(release, []byte(`"출시 게임"`), []byte(`"\ud800"`), 1)),
		"invalid utf8":             wrap(core, bytes.Replace(release, []byte(`"출시 게임"`), []byte{'"', 0xff, '"'}, 1)),
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := parseProject(raw); err == nil {
				t.Fatal("ambiguous file was accepted")
			}
			original := p.editable()
			original.Release = releaseSettingsFixture()
			before := gameUITestJSON(t, original)
			if err := json.Unmarshal(raw, &original); err == nil || !bytes.Equal(before, gameUITestJSON(t, original)) {
				t.Fatal("failed file decode changed receiver", err)
			}
		})
	}
}

func TestGameReleaseDefaultEnvelopeAndFileByteLimit(t *testing.T) {
	p := releaseProjectFixture(t, 3)
	core, _ := p.portable()
	defaults := &gamerelease.Settings{Version: 1, VersionString: "1.0.0", Build: 1}
	raw := gameUITestJSON(t, gameReleaseFile{14, core, defaults})
	parsed, err := parseProject(raw)
	if err != nil || parsed.Release != nil || parsed.Version != 3 {
		t.Fatal("default envelope did not normalize", err)
	}
	padded := append(bytes.Clone(raw), bytes.Repeat([]byte{' '}, maxGameFileBytes-len(raw))...)
	if _, err := parseProject(padded); err != nil {
		t.Fatal("exact 32MiB file rejected", err)
	}
	if _, err := parseProject(append(padded, ' ')); err == nil {
		t.Fatal("over-limit release file accepted")
	}
}

func TestGameReleaseCopiesAndAIChangesPreserveMetadata(t *testing.T) {
	p := gameUITestProject(t)
	p.Release = releaseSettingsFixture()
	p.Release.Icon = &gamerelease.Icon{PNG: base64.StdEncoding.EncodeToString(gameUITestPNG(t, 256, 256))}
	before := gameUITestJSON(t, p)
	for _, copy := range []GameProject{p.editable(), clonePrefabProject(p)} {
		copy.Release.Title = "independent"
		copy.Release.Icon.PNG = "invalid"
	}
	if !bytes.Equal(before, gameUITestJSON(t, p)) {
		t.Fatal("mutable release pointers alias source")
	}
	updated := mustProjectView(t, p, p.ActiveLevelID)
	updated.Name = "AI가 수정한 레벨"
	functions := cloneFunctions(p.ProjectFunctions)
	next, err := p.projectForPlan(Plan{Scene: updated, ProjectFunctions: &functions})
	if err != nil || !reflect.DeepEqual(next.Release, p.Release) || next.Release == p.Release || next.Release.Icon == p.Release.Icon {
		t.Fatal("AI candidate lost or aliased release metadata", err)
	}
	if !bytes.Equal(before, gameUITestJSON(t, p)) || next.checkGameUIRuntime() == nil {
		t.Fatal("AI changed original or enabled UI13")
	}
	request := PlanRequest{Project: &p, Scene: updated}
	encoded := string(gameUITestJSON(t, request))
	if strings.Contains(encoded, p.Release.Icon.PNG) || strings.Contains(encoded, "versionString") {
		t.Fatal("authoring release settings leaked into provider request")
	}
}
