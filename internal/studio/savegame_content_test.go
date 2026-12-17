package studioapp

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"vibereal.studio/editor/internal/gameidentity"
	"vibereal.studio/editor/internal/gamerelease"
)

const savegameContentFixture = `{"version":3,"name":"Game","startLevelId":"a","activeLevelId":"a","levels":[{"id":"a","scene":{"version":1,"name":"Level","theme":"grove","goal":0,"speed":4,"objects":[{"id":"player","type":"player","name":"Player","x":0,"y":0,"z":0,"scale":1},{"id":"exit","type":"gate","name":"Exit","x":1,"y":0,"z":0,"scale":1}]}}]}`

func contentHashForTest(t *testing.T, raw []byte) string {
	t.Helper()
	before := bytes.Clone(raw)
	hash, err := savegameContentHash(raw)
	if err != nil {
		t.Fatal("valid content rejected", err)
	}
	if !bytes.Equal(before, raw) {
		t.Fatal("hashing changed input")
	}
	return hash
}

func contentProjectBytes(t *testing.T, p GameProject) []byte {
	t.Helper()
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestSavegameContentGoldenAndJSONNormalization(t *testing.T) {
	// Independently specified sorted projection and SHA-256(domain || bytes).
	const projection = `{"project":{"levels":[{"id":"a","scene":{"goal":0,"name":"Level","objects":[{"id":"player","name":"Player","scale":1,"type":"player","x":0,"y":0,"z":0},{"id":"exit","name":"Exit","scale":1,"type":"gate","x":1,"y":0,"z":0}],"speed":4,"theme":"grove","version":1}}],"startLevelId":"a","version":3},"sourceSchema":{"levels":[{"levelId":"a","sceneVersion":1}],"projectVersion":3}}`
	const digest = "2023b28ccc4e9df097cc5474c8e5aa6b219ec97df413b20a1899b141e357fede"
	raw := []byte(savegameContentFixture)
	got, err := savegameContentProjection(raw)
	if err != nil || string(got) != projection {
		t.Fatalf("fingerprint v1 projection drift: %s, %v", got, err)
	}
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, raw, "", "  "); err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	reordered, _ := json.Marshal(fields)
	variants := [][]byte{raw, pretty.Bytes(), reordered,
		bytes.ReplaceAll(raw, []byte(`"Level"`), []byte(`"\u004cevel"`)),
		bytes.ReplaceAll(raw, []byte(`"scale":1`), []byte(`"scale":1.0`)),
		bytes.ReplaceAll(raw, []byte(`"scale":1`), []byte(`"scale":1e0`)),
		bytes.Replace(raw, []byte(`"levels":`), []byte(`"assets":[],"levels":`), 1)}
	for i, input := range variants {
		if got := contentHashForTest(t, input); got != digest {
			t.Fatalf("JSON spelling %d changed content: %s", i, got)
		}
	}
	// Returned projection storage is not retained between calls.
	got[0] = '!'
	if contentHashForTest(t, raw) != digest {
		t.Fatal("projection caller changed later hashes")
	}
}

func TestSavegameContentProjectionAcceptsVersionedModeSceneFormat13(t *testing.T) {
	project := gameUITestProject(t)
	project.UI = nil
	scene := sample()
	scene.Version = 13
	version := 1
	scene.Rules = &Rules{Mode: "race", Seconds: 30, PresetVersion: &version}
	project.Levels[0].Scene = scene
	raw := contentProjectBytes(t, project)
	projection, err := savegameContentProjection(raw)
	if err != nil {
		t.Fatal("versioned mode scene was rejected by savegame fingerprinting:", err)
	}
	if !bytes.Contains(projection, []byte(`"sceneVersion":13`)) {
		t.Fatalf("fingerprint source schema omitted format13: %s", projection)
	}
}

func TestSavegameContentMetadataAndRuntimeBoundary(t *testing.T) {
	p := gameUITestProject(t)
	want := contentHashForTest(t, contentProjectBytes(t, p))
	for name, mutate := range map[string]func(*GameProject){
		"project title":    func(p *GameProject) { p.Name = "다른 게임 제목" },
		"editor selection": func(p *GameProject) { p.ActiveLevelID = "b" },
		"release title version icon": func(p *GameProject) {
			p.Release = releaseSettingsFixture()
			p.Release.Icon = &gamerelease.Icon{PNG: base64.StdEncoding.EncodeToString(gameUITestPNG(t, 256, 256))}
		},
		"identity enabled": func(p *GameProject) { p.Identity = saveIdentityFixture(t) },
		"identity disabled and other namespace": func(p *GameProject) {
			p.Identity = saveIdentityFixture(t)
			p.Identity.GameID, _ = gameidentity.Parse("aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee")
			p.Identity.DataVersion, p.Identity.SaveEnabled = 8, false
		},
	} {
		t.Run(name, func(t *testing.T) {
			next := p.editable()
			mutate(&next)
			if got := contentHashForTest(t, contentProjectBytes(t, next)); got != want {
				t.Fatalf("display/editor/identity metadata changed content: %s", got)
			}
		})
	}
	p.Identity = saveIdentityFixture(t)
	before := contentProjectBytes(t, p)
	_ = contentHashForTest(t, before)
	if p.checkSavegameRuntime() != nil || p.checkGameUIRuntime() == nil || p.checkSavegameTemplateRuntime() == nil || p.projectSaveState()["runtimeSupported"] != false {
		t.Fatal("fingerprinting granted unfinished runtime admission")
	}
	if !bytes.Equal(before, contentProjectBytes(t, p)) {
		t.Fatal("fingerprinting changed the authoring project")
	}
}

func TestSavegameContentIgnoresHTMLPlayerCameraPreference(t *testing.T) {
	project := browserMultiLevelFixture(t)
	project.DefaultCameraMode = "follow"
	follow := contentHashForTest(t, contentProjectBytes(t, project))
	project.DefaultCameraMode = "fixed"
	fixed := contentHashForTest(t, contentProjectBytes(t, project))
	if follow != fixed {
		t.Fatal("changing the HTML player camera preference invalidated saved gameplay progress")
	}
}

func TestSavegameContentIncludesAuthoredDataAndOrder(t *testing.T) {
	ui := gameUITestProject(t)
	uiHash := contentHashForTest(t, contentProjectBytes(t, ui))
	for name, mutate := range map[string]func(*GameProject){
		"start level":      func(p *GameProject) { p.StartLevelID = "b" },
		"level name":       func(p *GameProject) { p.Levels[0].Scene.Name = "다른 레벨" },
		"actor name":       func(p *GameProject) { p.Levels[0].Scene.Objects[0].Name = "다른 액터" },
		"physics":          func(p *GameProject) { p.Levels[0].Scene.Physics = &Physics{Gravity: 3} },
		"variable initial": func(p *GameProject) { p.Levels[0].Scene.Logic.Variables[2].Initial = json.RawMessage(`"진행"`) },
		"levels order":     func(p *GameProject) { slices.Reverse(p.Levels) },
		"UI text":          func(p *GameProject) { *p.UI.Screens[0].Nodes[1].Text = "다른 제목" },
		"UI name":          func(p *GameProject) { p.UI.Screens[0].Name = "다른 화면 이름" },
		"UI binding":       func(p *GameProject) { p.UI.Screens[1].Nodes[2].Bindings.Text.Fallback = json.RawMessage(`1`) },
		"UI image":         func(p *GameProject) { p.UI.Images[0].PNG = base64.StdEncoding.EncodeToString(gameUITestPNG(t, 3, 2)) },
		"UI action": func(p *GameProject) {
			p.UI.Version = gameUIActionsVersion
			p.UI.Screens[0].Nodes[3].OnClick = &GameUIOnClick{Kind: "intent", Intent: "newGame"}
		},
		"mesh UV origin": func(p *GameProject) {
			mesh := triangleAsset()
			mesh.Texcoords = []float64{0, 0, 1, 0, 0, 1}
			p.Assets = []Asset{{ID: "mesh", Name: "fixture.glb", Model: mesh, UVOrigin: "top-left"}}
			p.promoteVersion()
		},
		"unplaced asset": func(p *GameProject) {
			p.Assets = []Asset{{ID: "mesh", Name: "미배치 모델", Model: Mesh{Name: "Triangle", Vertices: []float64{0, 0, 0, 1, 0, 0, 0, 1, 0}, Indices: []int{0, 1, 2}}}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := ui.editable()
			mutate(&p)
			if got := contentHashForTest(t, contentProjectBytes(t, p)); got == uiHash {
				t.Fatal("authored content change disappeared")
			}
		})
	}
	prefab := prefabCoreProject(t)
	prefabHash := contentHashForTest(t, contentProjectBytes(t, prefab))
	for name, mutate := range map[string]func(*GameProject){
		"prefab name":        func(p *GameProject) { p.Prefabs[0].Name = "다른 프리팹" },
		"shared function":    func(p *GameProject) { p.ProjectFunctions[0].Actions[0].Text = json.RawMessage(`"다른 안내"`) },
		"instance placement": func(p *GameProject) { p.PrefabInstances[0].Placement.X++ },
		"instance binding":   func(p *GameProject) { p.PrefabInstances[0].Bindings.Portals["exit"] = Portal{LevelID: "b"} },
		"instance override": func(p *GameProject) {
			p.PrefabInstances[0].Overrides = []PrefabOverride{{Kind: "object", SourceID: "door", Path: []string{"color"}, Value: json.RawMessage(`"#00ff00"`)}}
		},
		"rule order":     func(p *GameProject) { slices.Reverse(p.Prefabs[0].Logic.Rules) },
		"action order":   func(p *GameProject) { slices.Reverse(p.Prefabs[0].Logic.Functions[0].Actions) },
		"instance order": func(p *GameProject) { slices.Reverse(p.PrefabInstances) },
		"explicit rule interleaving": func(p *GameProject) {
			p.PrefabRuleOrders["a"] = []PrefabRuleSlot{{InstanceID: "a1"}, {InstanceID: "a0"}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := prefab.editable()
			mutate(&p)
			if got := contentHashForTest(t, contentProjectBytes(t, p)); got == prefabHash {
				t.Fatal("prefab content/order change disappeared")
			}
		})
	}
	// Expression objects are normalized recursively, including RawMessage fields.
	p := prefab.editable()
	p.Prefabs[0].Logic.Rules[0].Actions[1].Value = json.RawMessage(`{ "variable":"level:count", "k\u0069nd":"variable" }`)
	if contentHashForTest(t, contentProjectBytes(t, p)) != prefabHash {
		t.Fatal("expression key ordering/escaping changed content")
	}
}

func contentNumberProject(t *testing.T, token string) GameProject {
	t.Helper()
	p := releaseProjectFixture(t, 5)
	p.Levels[0].Scene.Logic = &GameplayLogic{Version: 1,
		Variables: []LogicVariable{{ID: "n", Name: "Number", Scope: "level", Type: "number", Initial: json.RawMessage(token)}},
		Rules:     []LogicRule{}}
	return p
}

func TestSavegameContentNumbersAndUnicodeRemainConservative(t *testing.T) {
	seen := map[string]string{}
	for _, token := range []string{"0", "-0", "1", "1.0", "1e0", "0.1", "0.1000000000000000000001", "1e-9999"} {
		t.Run(token, func(t *testing.T) {
			hash := contentHashForTest(t, contentProjectBytes(t, contentNumberProject(t, token)))
			if prior, exists := seen[hash]; exists {
				t.Fatalf("raw number tokens %s and %s collapsed", prior, token)
			}
			seen[hash] = token
		})
	}
	positive := contentHashForTest(t, []byte(savegameContentFixture))
	negative := bytes.Replace([]byte(savegameContentFixture), []byte(`"x":0`), []byte(`"x":-0`), 1)
	if contentHashForTest(t, negative) == positive {
		t.Fatal("typed signed zero collapsed")
	}
	p := contentNumberProject(t, "0")
	p.Levels[0].Scene.Logic.Variables[0].Type = "string"
	var hashes []string
	for _, token := range []string{`"é"`, `"\u00e9"`, `"e\u0301"`} {
		p.Levels[0].Scene.Logic.Variables[0].Initial = json.RawMessage(token)
		hashes = append(hashes, contentHashForTest(t, contentProjectBytes(t, p)))
	}
	if hashes[0] != hashes[1] || hashes[0] == hashes[2] {
		t.Fatal("string escaping or Unicode normalization policy changed")
	}
}

func TestSavegameContentPreservesOriginalSchema(t *testing.T) {
	seen := map[string]bool{}
	for version := 3; version <= 13; version++ {
		t.Run(fmt.Sprint(version), func(t *testing.T) {
			raw := contentProjectBytes(t, releaseProjectFixture(t, version))
			hash := contentHashForTest(t, raw)
			if seen[hash] {
				t.Fatal("core schema version disappeared")
			}
			seen[hash] = true
		})
	}
	// Both inputs are accepted by the existing reader and promoted to the same
	// effective core. Their original project and scene schemas must still differ.
	p := contentNumberProject(t, "0")
	canonical := contentProjectBytes(t, p)
	oldCore := bytes.Replace(canonical, []byte(`"version":5`), []byte(`"version":3`), 1)
	// Scene fields are emitted after logic; replace its version separately.
	sceneStart := bytes.Index(canonical, []byte(`"scene":`))
	oldScene := append(bytes.Clone(canonical[:sceneStart]), bytes.Replace(canonical[sceneStart:], []byte(`"version":5,"name"`), []byte(`"version":1,"name"`), 1)...)
	for name, raw := range map[string][]byte{"project promotion": oldCore, "scene promotion": oldScene} {
		t.Run(name, func(t *testing.T) {
			opened, err := parseProject(raw)
			if err != nil {
				t.Fatal("promotion fixture rejected", err)
			}
			core, err := opened.marshalProjectCore()
			if err != nil || !bytes.Equal(core, canonical) {
				t.Fatal("fixture did not reach the same effective core", err)
			}
			if contentHashForTest(t, raw) == contentHashForTest(t, canonical) {
				t.Fatal("original schema lost through promotion")
			}
		})
	}
}

func TestSavegameContentRejectsInvalidInputWithoutMutation(t *testing.T) {
	raw := []byte(savegameContentFixture)
	withIdentity := releaseProjectFixture(t, 3)
	withIdentity.Identity = saveIdentityFixture(t)
	identity := contentProjectBytes(t, withIdentity)
	var identityFields map[string]json.RawMessage
	if err := json.Unmarshal(identity, &identityFields); err != nil {
		t.Fatal(err)
	}
	identityFields["identity"] = json.RawMessage(`null`)
	nullIdentity, _ := json.Marshal(identityFields)
	withRelease := releaseProjectFixture(t, 3)
	withRelease.Release = releaseSettingsFixture()
	release := contentProjectBytes(t, withRelease)
	invalid := map[string][]byte{
		"empty":                         nil,
		"array":                         []byte(`[]`),
		"truncated":                     raw[:len(raw)-1],
		"trailing JSON":                 append(bytes.Clone(raw), []byte(`{}`)...),
		"trailing garbage":              append(bytes.Clone(raw), '!'),
		"excessive nesting":             []byte(`{"nested":` + strings.Repeat("[", 10001) + "0" + strings.Repeat("]", 10001) + `}`),
		"invalid excluded UTF8":         bytes.Replace(raw, []byte(`Game`), []byte{0xff}, 1),
		"high surrogate":                bytes.Replace(raw, []byte(`Game`), []byte(`\ud800`), 1),
		"low surrogate":                 bytes.Replace(raw, []byte(`Level`), []byte(`\udc00`), 1),
		"root duplicate":                bytes.Replace(raw, []byte(`"name":"Game"`), []byte(`"name":"Game","name":"Other"`), 1),
		"escaped duplicate":             bytes.Replace(raw, []byte(`"name":"Game"`), []byte(`"name":"Game","n\u0061me":"Other"`), 1),
		"nested duplicate":              bytes.Replace(raw, []byte(`"x":0`), []byte(`"x":0,"x":1`), 1),
		"unknown root":                  bytes.Replace(raw, []byte(`"version":3`), []byte(`"version":3,"unknown":true`), 1),
		"unknown nested":                bytes.Replace(raw, []byte(`"theme":"grove"`), []byte(`"theme":"grove","unknown":true`), 1),
		"case alias":                    bytes.Replace(raw, []byte(`"version":3`), []byte(`"Version":3`), 1),
		"missing excluded name":         bytes.Replace(raw, []byte(`"name":"Game",`), nil, 1),
		"invalid excluded name":         bytes.Replace(raw, []byte(`"name":"Game"`), []byte(`"name":" "`), 1),
		"invalid excluded active level": bytes.Replace(raw, []byte(`"activeLevelId":"a"`), []byte(`"activeLevelId":"missing"`), 1),
		"unknown start level":           bytes.Replace(raw, []byte(`"startLevelId":"a"`), []byte(`"startLevelId":"missing"`), 1),
		"null assets":                   bytes.Replace(raw, []byte(`"levels":`), []byte(`"assets":null,"levels":`), 1),
		"missing scene version":         bytes.Replace(raw, []byte(`"version":1,`), nil, 1),
		"unsupported scene version":     bytes.Replace(raw, []byte(`"version":1,`), []byte(`"version":11,`), 1),
		"future core":                   bytes.Replace(raw, []byte(`"version":3`), []byte(`"version":16`), 1),
		"invalid excluded identity":     bytes.Replace(identity, []byte(`"dataVersion":7`), []byte(`"dataVersion":0`), 1),
		"null excluded identity":        nullIdentity,
		"invalid excluded release":      bytes.Replace(release, []byte(`"build":7`), []byte(`"build":0`), 1),
		"unknown excluded release":      bytes.Replace(release, []byte(`"build":7`), []byte(`"build":7,"unknown":true`), 1),
		"nested envelope":               []byte(`{"version":14,"project":` + string(release) + `,"release":{"version":1,"versionString":"1.0.0","build":1}}`),
	}
	for _, version := range []int{1, 2, 4, 12} {
		p := releaseProjectFixture(t, version)
		invalid[fmt.Sprintf("standalone scene %d", version)], _ = json.Marshal(p.Levels[0].Scene)
	}
	for _, token := range []string{"1e9999", "9007199254740993"} {
		invalid["out of range raw "+token] = contentProjectBytes(t, contentNumberProject(t, token))
	}
	prefab := prefabCoreProject(t)
	prefab.Prefabs[0].Logic.Rules[0].Actions[1].Value = json.RawMessage(`{"kind":"variable","kind":"variable","variable":"level:count"}`)
	invalid["duplicate expression"] = contentProjectBytes(t, prefab)
	for name, input := range invalid {
		t.Run(name, func(t *testing.T) {
			before := bytes.Clone(input)
			if hash, err := savegameContentHash(input); err == nil || hash != "" {
				t.Fatal("invalid project got fingerprint", hash, err)
			}
			if !bytes.Equal(input, before) {
				t.Fatal("failed fingerprint changed original input")
			}
		})
	}
}

func TestSavegameContentCompleteFileBudget(t *testing.T) {
	raw := []byte(savegameContentFixture)
	atLimit := append(bytes.Clone(raw), bytes.Repeat([]byte(" "), maxGameFileBytes-len(raw))...)
	if contentHashForTest(t, atLimit) != contentHashForTest(t, raw) {
		t.Fatal("valid full-budget surrounding whitespace changed content")
	}
	over := append(atLimit, ' ')
	if hash, err := savegameContentHash(over); err == nil || hash != "" || !strings.Contains(err.Error(), "32 MiB") {
		t.Fatal("full input budget was measured after trimming", hash, err)
	}
}

func TestSavegameContentIncludesGameUIReferencedAudio(t *testing.T) {
	p := uiActionProject(t, LogicAction{Type: "playAudio", AudioAssetID: "audio_ui", Bus: "effects"})
	p.Version = gameProjectAudioAssetsVersion
	p.ComponentTypes = []ComponentTypeDefinition{}
	p.Assets = []Asset{
		audioAssetFixture("audio_ui", "UI click", projectWAVFixture(8000, 1, 8, bytes.Repeat([]byte{128}, 8))),
		audioAssetFixture("audio_unused", "Unused", projectWAVFixture(8000, 1, 8, bytes.Repeat([]byte{128}, 8))),
	}
	baseline := contentHashForTest(t, contentProjectBytes(t, p))

	changedUIAudio := p.editable()
	changedUIAudio.Assets[0].AudioWAV = base64.StdEncoding.EncodeToString(
		projectWAVFixture(8000, 1, 8, bytes.Repeat([]byte{64}, 8)),
	)
	if got := contentHashForTest(t, contentProjectBytes(t, changedUIAudio)); got == baseline {
		t.Fatal("changing WAV bytes referenced only by a Game UI button did not invalidate saved content")
	}

	changedUnusedAudio := p.editable()
	changedUnusedAudio.Assets[1].AudioWAV = base64.StdEncoding.EncodeToString(
		projectWAVFixture(8000, 1, 8, bytes.Repeat([]byte{32}, 8)),
	)
	if got := contentHashForTest(t, contentProjectBytes(t, changedUnusedAudio)); got != baseline {
		t.Fatal("changing unused WAV bytes invalidated saved content")
	}
}
