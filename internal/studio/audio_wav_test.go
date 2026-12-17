package studioapp

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func projectWAVFixture(sampleRate uint32, channels, bits uint16, data []byte) []byte {
	blockAlign := channels * (bits / 8)
	format := make([]byte, 16)
	binary.LittleEndian.PutUint16(format[0:2], 1)
	binary.LittleEndian.PutUint16(format[2:4], channels)
	binary.LittleEndian.PutUint32(format[4:8], sampleRate)
	binary.LittleEndian.PutUint32(format[8:12], sampleRate*uint32(blockAlign))
	binary.LittleEndian.PutUint16(format[12:14], blockAlign)
	binary.LittleEndian.PutUint16(format[14:16], bits)
	wav := make([]byte, 12+8+len(format)+8+len(data))
	copy(wav[0:4], "RIFF")
	binary.LittleEndian.PutUint32(wav[4:8], uint32(len(wav)-8))
	copy(wav[8:12], "WAVE")
	copy(wav[12:16], "fmt ")
	binary.LittleEndian.PutUint32(wav[16:20], uint32(len(format)))
	copy(wav[20:36], format)
	copy(wav[36:40], "data")
	binary.LittleEndian.PutUint32(wav[40:44], uint32(len(data)))
	copy(wav[44:], data)
	return wav
}

func audioAssetFixture(id, name string, wav []byte) Asset {
	return Asset{ID: id, Name: name, Kind: "audio", AudioWAV: base64.StdEncoding.EncodeToString(wav)}
}

func TestProjectWAVAssetImportReimportAndPortableRoundTrip(t *testing.T) {
	first := projectWAVFixture(8000, 1, 8, bytes.Repeat([]byte{128}, 800))
	second := projectWAVFixture(16000, 2, 16, bytes.Repeat([]byte{0, 0}, 1600))
	path := filepath.Join(t.TempDir(), "효과음.wav")
	if err := os.WriteFile(path, first, 0600); err != nil {
		t.Fatal(err)
	}
	scene := sample()
	rawScene, err := json.Marshal(scene)
	if err != nil {
		t.Fatal(err)
	}
	d := &desktop{}
	importedRaw, _, source, err := d.importModelWithSource(context.Background(), rawScene, desktopInput{Type: "assetImport", Path: path})
	if err != nil || source != nil {
		t.Fatalf("WAV import failed: source=%+v err=%v", source, err)
	}
	if err := json.Unmarshal(importedRaw, &scene); err != nil || len(scene.Assets) != 1 {
		t.Fatalf("WAV import did not return one asset: assets=%d err=%v", len(scene.Assets), err)
	}
	asset := scene.Assets[0]
	if asset.Kind != "audio" || !strings.HasPrefix(asset.ID, "audio_") || asset.Name != "효과음" || asset.AudioWAV != base64.StdEncoding.EncodeToString(first) {
		t.Fatalf("WAV import lost asset data: %+v", asset)
	}
	if bytes.Contains(importedRaw, []byte(path)) {
		t.Fatal("source WAV path was persisted")
	}
	if _, err := scene.editAsset(desktopInput{Type: "assetPlace", AssetID: asset.ID}); err == nil {
		t.Fatal("audio asset was accepted as a placeable mesh")
	}

	if err := os.WriteFile(path, second, 0600); err != nil {
		t.Fatal(err)
	}
	reimportedRaw, _, source, err := d.importModelWithSource(context.Background(), importedRaw, desktopInput{Type: "assetReimport", AssetID: asset.ID, Path: path})
	if err != nil || source != nil {
		t.Fatalf("WAV reimport failed: source=%+v err=%v", source, err)
	}
	if err := json.Unmarshal(reimportedRaw, &scene); err != nil || len(scene.Assets) != 1 || scene.Assets[0].ID != asset.ID || scene.Assets[0].AudioWAV != base64.StdEncoding.EncodeToString(second) {
		t.Fatalf("WAV reimport did not preserve identity and replace bytes: %+v err=%v", scene.Assets, err)
	}

	project := singleLevel(scene)
	project.Version = gameProjectAssetBundleFoldersVersion
	if err := project.validate(); err == nil {
		t.Fatal("format 22 accepted an audio asset")
	}
	project.promoteVersion()
	if project.Version != gameProjectAudioAssetsVersion {
		t.Fatalf("audio asset did not promote to format 23: %d", project.Version)
	}
	if err := project.validate(); err != nil {
		t.Fatal("valid WAV project rejected:", err)
	}
	if err := browserProjectCompatibilityError(project); err != nil {
		t.Fatalf("browser editor rejected a supported WAV project: %v", err)
	}
	browserRaw, err := project.portable()
	if err != nil {
		t.Fatal("marshal browser WAV project:", err)
	}
	browserProject, err := parseBrowserProjectDocument(browserRaw)
	if err != nil || len(browserProject.Assets) != 1 || browserProject.Assets[0].AudioWAV != project.Assets[0].AudioWAV {
		t.Fatalf("browser WAV project round trip failed: assets=%+v err=%v", browserProject.Assets, err)
	}
	core, err := project.marshalProjectCore()
	if err != nil {
		t.Fatal("marshal audio project:", err)
	}
	loaded, err := parseProject(core)
	if err != nil || loaded.Version != gameProjectAudioAssetsVersion || loaded.Assets[0].AudioWAV != project.Assets[0].AudioWAV {
		t.Fatalf("audio project core round trip failed: version=%d err=%v", loaded.Version, err)
	}
	bundle, err := encodeProjectBundle(core)
	if err != nil {
		t.Fatal("encode audio project bundle:", err)
	}
	portable, err := decodeProjectBundle(bundle)
	if err != nil {
		t.Fatal("decode audio project bundle:", err)
	}
	loaded, err = parseProject(portable)
	if err != nil || loaded.Assets[0].AudioWAV != project.Assets[0].AudioWAV {
		t.Fatalf("audio bundle round trip failed: assets=%+v err=%v", loaded.Assets, err)
	}
	deployed, err := project.nativeDeploymentProject()
	if err != nil || len(deployed.Assets) != 0 || deployed.Version != gameProjectBaseColorAssetsVersion {
		t.Fatalf("unreferenced authoring WAV leaked into game deployment: version=%d assets=%d err=%v", deployed.Version, len(deployed.Assets), err)
	}

	project.Identity = saveIdentityFixture(t)
	runtime, err := marshalGameRuntimeProject(project)
	if err != nil {
		t.Fatal("marshal runtime project:", err)
	}
	withoutAudio := project.editable()
	withoutAudio.Assets = nil
	withoutAudio.Version = gameProjectAssetBundleFoldersVersion
	withoutAudioRuntime, err := marshalGameRuntimeProject(withoutAudio)
	if err != nil || !bytes.Equal(runtime, withoutAudioRuntime) {
		t.Fatalf("authoring WAV changed packaged runtime data: equal=%v err=%v", bytes.Equal(runtime, withoutAudioRuntime), err)
	}
	var runtimeFile gameRuntimeFile
	if err := json.Unmarshal(runtime, &runtimeFile); err != nil {
		t.Fatal("decode runtime envelope:", err)
	}
	runtimeProject, err := parseProject(runtimeFile.Project)
	if err != nil || len(runtimeProject.Assets) != 0 || runtimeProject.Version != gameProjectBaseColorAssetsVersion {
		t.Fatalf("authoring WAV leaked into runtime envelope: version=%d assets=%d err=%v", runtimeProject.Version, len(runtimeProject.Assets), err)
	}

	changed := project.editable()
	changed.Assets[0].AudioWAV = base64.StdEncoding.EncodeToString(projectWAVFixture(8000, 1, 8, bytes.Repeat([]byte{64}, 800)))
	firstHash, err := savegameContentHash(core)
	if err != nil {
		t.Fatal("hash audio project:", err)
	}
	changedRaw, err := changed.marshalProjectCore()
	if err != nil {
		t.Fatal("marshal changed audio project:", err)
	}
	secondHash, err := savegameContentHash(changedRaw)
	if err != nil || firstHash != secondHash {
		t.Fatalf("authoring-only WAV changed runtime save content: %s != %s (err %v)", firstHash, secondHash, err)
	}
	context, err := aiProjectContext(&project)
	if err != nil {
		t.Fatal("build AI context:", err)
	}
	contextJSON, _ := json.Marshal(context)
	if bytes.Contains(contextJSON, []byte("audioWav")) || bytes.Contains(contextJSON, []byte(project.Assets[0].AudioWAV)) {
		t.Fatal("WAV bytes leaked into the remote AI project context")
	}
}

func TestReferencedWAVAudioActionsPromoteAndPackageRuntimeAsset(t *testing.T) {
	wav := projectWAVFixture(8000, 1, 8, bytes.Repeat([]byte{128}, 800))
	scene := behaviorScene(t)
	scene.Version = 12
	scene.Logic.Version = 17
	scene.Logic.Signals = []LogicSignal{}
	scene.Logic.Functions = []LogicFunction{}
	scene.Logic.StateMachines = []LogicStateMachine{}
	scene.Logic.Rules[0].Actions = append(scene.Logic.Rules[0].Actions,
		LogicAction{Type: "playAudio", AudioAssetID: "audio_tone", Loop: true, Bus: "music"},
		LogicAction{Type: "stopAudio"},
		LogicAction{Type: "set", Variable: "level:audioCount", Value: json.RawMessage(`{"kind":"literal","value":1}`)})
	scene.Logic.Variables = append(scene.Logic.Variables, LogicVariable{ID: "audioCount", Name: "오디오 실행 수", Scope: "level", Type: "number", Initial: json.RawMessage(`0`)})
	scene.Assets = []Asset{audioAssetFixture("audio_tone", "효과음", wav)}
	project := singleLevel(scene)
	project.promoteVersion()
	if project.Version != gameProjectAudioAssetsVersion {
		t.Fatalf("audio behavior did not promote project format 23: %d", project.Version)
	}
	if err := project.validate(); err != nil {
		t.Fatal("valid project-local audio actions rejected:", err)
	}
	invalidBus := project.editable()
	invalidBus.Levels[0].Scene.Logic.Rules[0].Actions[2].Bus = "ambient"
	if err := invalidBus.validate(); err == nil {
		t.Fatal("audio action accepted an unknown mixer bus")
	}
	missing := project.editable()
	missing.Levels[0].Scene.Logic.Rules[0].Actions[2].AudioAssetID = "audio_missing"
	if err := missing.validate(); err == nil {
		t.Fatal("audio action accepted a missing WAV asset")
	}
	projectFunction := project.editable()
	projectFunction.ProjectFunctions = []LogicFunction{{ID: "shared", Name: "공용", Parameters: []LogicParameter{}, Locals: []LogicLocal{}, ReturnType: "void", Actions: []LogicAction{{Type: "playAudio", AudioAssetID: "audio_tone"}}}}
	if err := projectFunction.validate(); err == nil {
		t.Fatal("project-wide function accepted level-local audio playback")
	}
	deployed, err := project.nativeDeploymentProject()
	if err != nil || len(deployed.Assets) != 1 || deployed.Assets[0].ID != "audio_tone" {
		t.Fatalf("referenced WAV missing from native deployment: assets=%+v err=%v", deployed.Assets, err)
	}
	compiled, err := project.compileRuntimeLevel("level-1")
	if err != nil {
		t.Fatal("compile audio runtime level:", err)
	}
	if !bytes.Contains(compiled.Behavior, []byte(`"bus":"music"`)) {
		t.Fatal("compiled HTML/native runtime level lost the selected music bus")
	}
	visit, err := seedRuntimeVisit(playbackJSON(t, compiled.Scene), playbackJSON(t, compiled.Shared), "audio_test", "level-1", compiled)
	if err != nil {
		t.Fatal("seed audio runtime visit:", err)
	}
	var runtimeScene struct {
		Assets []map[string]any `json:"assets"`
	}
	if err := json.Unmarshal(visit.scene, &runtimeScene); err != nil || len(runtimeScene.Assets) != 1 || runtimeScene.Assets[0]["id"] != "audio_tone" || runtimeScene.Assets[0]["kind"] != "audio" {
		t.Fatalf("runtime scene lost audio asset identity: %+v err=%v", runtimeScene.Assets, err)
	}
	if _, present := runtimeScene.Assets[0]["audioWav"]; present {
		t.Fatal("WAV bytes were copied into the simulation child scene")
	}
}

func TestPrefabWAVActionsRetainRuntimeAsset(t *testing.T) {
	project := prefabCoreProject(t)
	project.Assets = []Asset{audioAssetFixture("audio_prefab", "문 효과음", projectWAVFixture(8000, 1, 8, bytes.Repeat([]byte{128}, 800)))}
	project.Prefabs[0].Logic.Version = 17
	project.Prefabs[0].Logic.StateMachines = []LogicStateMachine{}
	project.Prefabs[0].Logic.Rules[0].Actions = append(project.Prefabs[0].Logic.Rules[0].Actions,
		LogicAction{Type: "playAudio", AudioAssetID: "audio_prefab", Loop: true})
	project.promoteVersion()
	if project.Version != gameProjectAudioAssetsVersion {
		t.Fatalf("prefab WAV action did not promote project format 23: %d", project.Version)
	}
	if err := project.validate(); err != nil {
		t.Fatal("valid prefab WAV action rejected:", err)
	}
	deployed, err := project.nativeDeploymentProject()
	if err != nil || len(deployed.Assets) != 1 || deployed.Assets[0].ID != "audio_prefab" {
		t.Fatalf("prefab WAV missing from native deployment: assets=%+v err=%v", deployed.Assets, err)
	}
	project.Identity = saveIdentityFixture(t)
	runtime, err := marshalGameRuntimeProject(project)
	if err != nil {
		t.Fatal("marshal prefab audio runtime project:", err)
	}
	runtimeProject, err := unmarshalGameRuntimeProject(runtime)
	if err != nil || len(runtimeProject.Assets) != 1 || runtimeProject.Assets[0].ID != "audio_prefab" {
		t.Fatalf("prefab WAV missing from packaged runtime project: assets=%+v err=%v", runtimeProject.Assets, err)
	}
}

func TestProjectWAVParserRejectsUnsupportedAndMalformedFiles(t *testing.T) {
	valid := projectWAVFixture(8000, 1, 8, bytes.Repeat([]byte{128}, 800))
	info, err := inspectProjectWAV(valid)
	if err != nil || info.SampleRate != 8000 || info.Channels != 1 || info.BitsPerSample != 8 || info.DurationMS != 100 {
		t.Fatalf("valid PCM WAV rejected or misread: info=%+v err=%v", info, err)
	}
	stereo := projectWAVFixture(48000, 2, 16, bytes.Repeat([]byte{0, 0}, 19200))
	if info, err := inspectProjectWAV(stereo); err != nil || info.DurationMS != 200 {
		t.Fatalf("valid stereo PCM WAV rejected: info=%+v err=%v", info, err)
	}

	cases := map[string]func([]byte){
		"bad riff size": func(wav []byte) { wav[4]++ },
		"not wave":      func(wav []byte) { copy(wav[8:12], "AVI ") },
		"compressed":    func(wav []byte) { binary.LittleEndian.PutUint16(wav[20:22], 3) },
		"three channels": func(wav []byte) {
			binary.LittleEndian.PutUint16(wav[22:24], 3)
		},
		"low sample rate": func(wav []byte) { binary.LittleEndian.PutUint32(wav[24:28], 7999) },
		"unsupported bit depth": func(wav []byte) {
			binary.LittleEndian.PutUint16(wav[34:36], 24)
		},
		"bad alignment":   func(wav []byte) { binary.LittleEndian.PutUint16(wav[32:34], 2) },
		"bad byte rate":   func(wav []byte) { binary.LittleEndian.PutUint32(wav[28:32], 1) },
		"misaligned data": func(wav []byte) { wav = append(wav, 1) },
		"truncated":       func(wav []byte) {},
		"over limit":      func(wav []byte) {},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			candidate := bytes.Clone(valid)
			mutate(candidate)
			switch name {
			case "misaligned data":
				candidate = projectWAVFixture(8000, 2, 16, []byte{1, 2, 3})
			case "truncated":
				candidate = candidate[:len(candidate)-1]
			case "over limit":
				candidate = projectWAVFixture(48000, 2, 16, make([]byte, maxProjectAssetWAVFileBytes))
			}
			if _, err := inspectProjectWAV(candidate); err == nil {
				t.Fatal("invalid WAV was accepted")
			}
		})
	}
}

func TestProjectWAVAssetContractAndBudgets(t *testing.T) {
	wav := projectWAVFixture(8000, 1, 8, bytes.Repeat([]byte{128}, 800))
	asset := audioAssetFixture("audio_test", "효과음", wav)
	project := componentTypesProjectFixture()
	project.Version = gameProjectAudioAssetsVersion
	project.Assets = []Asset{asset}
	project.promoteVersion()
	if err := project.validate(); err != nil {
		t.Fatal("valid audio asset rejected:", err)
	}

	tooMany := make([]Asset, 0, maxProjectAssetWAVCount+1)
	for i := 0; i < maxProjectAssetWAVCount+1; i++ {
		tooMany = append(tooMany, audioAssetFixture(fmt.Sprintf("audio_test_%d", i), "효과음", wav))
	}
	if _, err := indexAssets(tooMany); err == nil || !strings.Contains(err.Error(), "WAV 오디오") {
		t.Fatalf("too many WAV assets were accepted: %v", err)
	}
	oversized := base64.StdEncoding.EncodeToString(projectWAVFixture(48000, 2, 16, make([]byte, 6_300_000)))
	if _, err := indexAssets([]Asset{
		{ID: "audio_large_1", Name: "A", Kind: "audio", AudioWAV: oversized},
		{ID: "audio_large_2", Name: "B", Kind: "audio", AudioWAV: oversized},
	}); err == nil || !strings.Contains(err.Error(), "base64 합계") {
		t.Fatalf("project aggregate WAV budget was not enforced: %v", err)
	}
	for _, raw := range []string{
		`{"id":"audio_bad","name":"효과음","kind":"audio","audioWav":"%%%"}`,
		`{"id":"audio_bad","name":"효과음","kind":"audio","audioWav":null}`,
		`{"id":"audio_bad","name":"효과음","kind":"audio","audioWav":"` + base64.StdEncoding.EncodeToString(wav) + `","png":"x"}`,
	} {
		var decoded Asset
		if err := json.Unmarshal([]byte(raw), &decoded); err == nil && decoded.validate() == nil {
			t.Fatalf("invalid audio asset accepted: %s", raw[:min(len(raw), 80)])
		}
	}
}
