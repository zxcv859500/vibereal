package studioapp

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"golang.org/x/text/unicode/norm"
)

func TestProjectAssetProvenanceNormalizeAndValidate(t *testing.T) {
	got, err := normalizeProjectAssetProvenance(projectAssetProvenance{
		License: "  CC-BY-4.0  ", SourceURL: " HTTPS://example.org/assets/rock.obj ",
		Creator: "  " + norm.NFD.String("café") + "  ", CreationTool: " Blender 4.2 ",
	})
	want := projectAssetProvenance{License: "CC-BY-4.0", SourceURL: "https://example.org/assets/rock.obj", Creator: "café", CreationTool: "Blender 4.2"}
	if err != nil || got != want {
		t.Fatalf("provenance was not trimmed and NFC-normalized: got=%+v err=%v", got, err)
	}
	encodedPath, err := normalizeProjectAssetProvenance(projectAssetProvenance{SourceURL: "https://example.org/models/rock file.obj"})
	if err != nil || encodedPath.SourceURL != "https://example.org/models/rock%20file.obj" {
		t.Fatalf("provenance URL path was not serialized canonically: got=%+v err=%v", encodedPath, err)
	}
	preservedAuthority, err := normalizeProjectAssetProvenance(projectAssetProvenance{SourceURL: "HTTPS://EXAMPLE.org:443/rock.obj"})
	if err != nil || preservedAuthority.SourceURL != "https://EXAMPLE.org:443/rock.obj" {
		t.Fatalf("provenance URL authority was not preserved: got=%+v err=%v", preservedAuthority, err)
	}
	rawQueryEscape, err := normalizeProjectAssetProvenance(projectAssetProvenance{SourceURL: "https://example.org/a?x=%"})
	if err != nil || rawQueryEscape.SourceURL != "https://example.org/a?x=%" {
		t.Fatalf("provenance raw query was not preserved: got=%+v err=%v", rawQueryEscape, err)
	}
	emptyQuery, err := normalizeProjectAssetProvenance(projectAssetProvenance{SourceURL: "https://example.org/a?"})
	if err != nil || emptyQuery.SourceURL != "https://example.org/a?" {
		t.Fatalf("provenance empty query marker was not preserved: got=%+v err=%v", emptyQuery, err)
	}
	emptyFragment, err := normalizeProjectAssetProvenance(projectAssetProvenance{SourceURL: "https://example.org/a#"})
	if err != nil || emptyFragment.SourceURL != "https://example.org/a" {
		t.Fatalf("provenance empty fragment was not omitted: got=%+v err=%v", emptyFragment, err)
	}
	for name, value := range map[string]projectAssetProvenance{
		"relative URL":       {SourceURL: "/asset/model.obj"},
		"unsupported scheme": {SourceURL: "file:///tmp/model.obj"},
		"missing host":       {SourceURL: "https:///model.obj"},
		"URL credentials":    {SourceURL: "https://user:secret@example.org/model.obj"},
		"control character":  {Creator: "name\x7f"},
		"license too long":   {License: strings.Repeat("x", 129)},
		"creator too long":   {Creator: strings.Repeat("x", 121)},
		"URL too long":       {SourceURL: "https://example.org/" + strings.Repeat("a", 2048)},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := normalizeProjectAssetProvenance(value); err == nil {
				t.Fatalf("invalid provenance was accepted: %+v", value)
			}
		})
	}
	for _, raw := range []string{`{"id":"asset-mesh","name":"돌기둥","model":{"name":"triangle","vertices":[[0,0,0],[1,0,0],[0,1,0]],"indices":[0,1,2]},"license":null}`, `{"id":"asset-mesh","name":"돌기둥","model":{"name":"triangle","vertices":[[0,0,0],[1,0,0],[0,1,0]],"indices":[0,1,2]},"sourceUrl":null}`} {
		var asset Asset
		if err := json.Unmarshal([]byte(raw), &asset); err == nil {
			t.Fatalf("null provenance field was accepted: %s", raw)
		}
	}
}

func TestProjectAssetProvenanceRoundTripBundleAndRuntimeBoundary(t *testing.T) {
	project, err := parseProject(projectBundleFixture(t))
	if err != nil {
		t.Fatal("parse asset provenance fixture:", err)
	}
	project.Version = gameProjectAssetTagsVersion
	project.Assets[0].Tags = []string{"environment", "stone"}
	project.Assets[0].License = "CC-BY-4.0"
	project.Assets[0].SourceURL = "https://example.org/rock.obj"
	project.Assets[0].Creator = "Vibereal"
	project.Assets[0].CreationTool = "Blender"
	if err := project.validate(); err == nil {
		t.Fatal("format 35 accepted provenance metadata")
	}
	project.promoteVersion()
	if project.Version != gameProjectAssetProvenanceVersion {
		t.Fatalf("metadata project version = %d, want %d", project.Version, gameProjectAssetProvenanceVersion)
	}
	if err := project.validate(); err != nil {
		t.Fatal("validate provenance project:", err)
	}
	raw, err := project.portable()
	if err != nil {
		t.Fatal("encode provenance project:", err)
	}
	loaded, err := parseProject(raw)
	if err != nil || loaded.Version != gameProjectAssetProvenanceVersion || !reflect.DeepEqual(loaded.Assets, project.Assets) {
		t.Fatalf("project round trip lost provenance: version=%d assets=%+v err=%v", loaded.Version, loaded.Assets, err)
	}
	bundle, err := encodeProjectBundle(raw)
	if err != nil {
		t.Fatal("encode provenance bundle:", err)
	}
	unpacked, err := decodeProjectBundle(bundle)
	if err != nil {
		t.Fatal("decode provenance bundle:", err)
	}
	fromBundle, err := parseProject(unpacked)
	if err != nil || !reflect.DeepEqual(fromBundle.Assets, project.Assets) || fromBundle.AssetSources[project.Assets[0].ID] != project.AssetSources[project.Assets[0].ID] {
		t.Fatalf("portable bundle lost metadata or OBJ source: assets=%+v err=%v", fromBundle.Assets, err)
	}

	files := projectBundleFileMap(t, raw)
	var manifest projectBundleManifest
	if err := json.Unmarshal(files["manifest.json"], &manifest); err != nil || manifest.AssetMetadataVersion != 1 {
		t.Fatalf("portable bundle metadata index version = %d, err=%v", manifest.AssetMetadataVersion, err)
	}
	manifest.Assets[0].Creator = "tampered index"
	files["manifest.json"], err = json.Marshal(manifest)
	if err != nil {
		t.Fatal("marshal mismatched portable metadata index:", err)
	}
	if _, err := decodeProjectBundleFiles(files); err == nil {
		t.Fatal("portable bundle accepted a metadata index that disagrees with the asset record")
	}

	// Bundles written before the optional metadata index marker keep loading;
	// the authoritative asset JSON still carries all its saved metadata.
	files = projectBundleFileMap(t, raw)
	if err := json.Unmarshal(files["manifest.json"], &manifest); err != nil {
		t.Fatal("decode legacy portable bundle fixture:", err)
	}
	manifest.AssetMetadataVersion = 0
	manifest.Assets[0].License, manifest.Assets[0].SourceURL, manifest.Assets[0].Creator, manifest.Assets[0].CreationTool = "", "", "", ""
	files["manifest.json"], err = json.Marshal(manifest)
	if err != nil {
		t.Fatal("marshal legacy portable bundle fixture:", err)
	}
	legacyBundle, err := decodeProjectBundleFiles(files)
	if err != nil {
		t.Fatal("legacy bundle rejected project asset metadata:", err)
	}
	legacyProject, err := parseProject(legacyBundle)
	if err != nil || !reflect.DeepEqual(legacyProject.Assets, project.Assets) {
		t.Fatalf("legacy bundle did not preserve asset metadata from project JSON: err=%v", err)
	}

	// PR #345 manifests indexed tags before the provenance index marker existed.
	// They must still reject a stale tag index while ignoring absent provenance fields.
	files = projectBundleFileMap(t, raw)
	if err := json.Unmarshal(files["manifest.json"], &manifest); err != nil {
		t.Fatal("decode legacy tag manifest fixture:", err)
	}
	manifest.AssetMetadataVersion = 0
	manifest.Assets[0].Tags = []string{"stale-manifest-tag"}
	manifest.Assets[0].License, manifest.Assets[0].SourceURL, manifest.Assets[0].Creator, manifest.Assets[0].CreationTool = "", "", "", ""
	files["manifest.json"], err = json.Marshal(manifest)
	if err != nil {
		t.Fatal("marshal mismatched legacy tag manifest fixture:", err)
	}
	if _, err := decodeProjectBundleFiles(files); err == nil {
		t.Fatal("legacy portable bundle accepted a tag index that disagrees with its asset record")
	}
	dedupBefore, _, err := project.assetDedupFingerprint(project.Assets[0])
	if err != nil {
		t.Fatal("fingerprint asset before metadata edit:", err)
	}
	changedMetadata := project.Assets[0]
	changedMetadata.License, changedMetadata.SourceURL, changedMetadata.Creator, changedMetadata.CreationTool = "MIT", "https://other.example.org/rock", "Another creator", "Another tool"
	dedupAfter, _, err := project.assetDedupFingerprint(changedMetadata)
	if err != nil || !reflect.DeepEqual(dedupAfter, dedupBefore) {
		t.Fatalf("authoring provenance changed asset deduplication content: err=%v", err)
	}

	deployment, err := project.nativeDeploymentProject()
	if err != nil {
		t.Fatal("prepare deployment project:", err)
	}
	if projectHasAssetTags(deployment) || projectHasAssetProvenance(deployment) {
		t.Fatal("authoring tags or provenance leaked into a native deployment")
	}
	baseline := contentHashForTest(t, contentProjectBytes(t, project))
	changed := project.editable()
	changed.Assets[0].License = "MIT"
	changed.Assets[0].SourceURL = "https://another.example.org/source"
	changed.Assets[0].Creator = "Someone else"
	changed.Assets[0].CreationTool = "Other tool"
	if got := contentHashForTest(t, contentProjectBytes(t, changed)); got != baseline {
		t.Fatalf("authoring provenance changed savegame content fingerprint: got=%s want=%s", got, baseline)
	}
	legacy := project.editable()
	legacy.Assets[0].License, legacy.Assets[0].SourceURL, legacy.Assets[0].Creator, legacy.Assets[0].CreationTool = "", "", "", ""
	legacy.Assets[0].Tags = nil
	legacy.Version = gameProjectNavigationVersion
	if got := contentHashForTest(t, contentProjectBytes(t, legacy)); got != baseline {
		t.Fatalf("format 36 authoring metadata changed content relative to format 34: got=%s want=%s", got, baseline)
	}
}

func TestProjectAssetProvenanceIsExcludedFromCompiledRuntimeAndCatalogHash(t *testing.T) {
	project, err := parseProject(projectBundleFixture(t))
	if err != nil {
		t.Fatal("parse runtime provenance fixture:", err)
	}
	project.Assets[0].Tags = []string{"environment"}
	project.Assets[0].License = "CC-BY-4.0"
	project.Assets[0].SourceURL = "https://example.org/rock.obj"
	project.Assets[0].Creator = "Maker"
	project.Assets[0].CreationTool = "Blender"
	project.promoteVersion()
	first, err := project.compileRuntimeLevel("level-start")
	if err != nil {
		t.Fatal("compile provenance runtime:", err)
	}
	if len(first.Scene.Assets) != 1 || projectHasAssetTags(GameProject{Assets: first.Scene.Assets}) || projectHasAssetProvenance(GameProject{Assets: first.Scene.Assets}) {
		t.Fatalf("compiled runtime retained authoring metadata: %+v", first.Scene.Assets)
	}
	firstHash, err := savegameRuntimeCatalogHash("level-start", first)
	if err != nil {
		t.Fatal("hash initial runtime catalog:", err)
	}
	project.Assets[0].License = "MIT"
	project.Assets[0].SourceURL = "https://another.example.org/rock.obj"
	project.Assets[0].Creator = "Someone else"
	project.Assets[0].CreationTool = "Other tool"
	second, err := project.compileRuntimeLevel("level-start")
	if err != nil {
		t.Fatal("compile runtime after provenance edit:", err)
	}
	secondHash, err := savegameRuntimeCatalogHash("level-start", second)
	if err != nil {
		t.Fatal("hash runtime after provenance edit:", err)
	}
	if secondHash != firstHash {
		t.Fatalf("authoring metadata changed the savegame runtime catalog hash: got=%s want=%s", secondHash, firstHash)
	}
}

func TestProjectAssetMetadataEditRevisionUndoRedo(t *testing.T) {
	project, err := parseProject(projectBundleFixture(t))
	if err != nil {
		t.Fatal("parse asset metadata fixture:", err)
	}
	d := projectFunctionDesktop(t, project)
	assetID := project.Assets[0].ID
	command := desktopInput{Type: "assetMetadataSet", AssetID: assetID, Tags: []string{"environment", "stone"}, License: " CC-BY-4.0 ", SourceURL: " https://example.org/rock.obj ", Creator: "Maker", CreationTool: "Blender", BaseProjectRevision: d.projectRevision}
	if err := d.handle(command); err != nil {
		t.Fatal("save asset metadata:", err)
	}
	want := Asset{ID: assetID, Tags: []string{"environment", "stone"}, License: "CC-BY-4.0", SourceURL: "https://example.org/rock.obj", Creator: "Maker", CreationTool: "Blender"}
	got := d.project.Assets[0]
	if d.projectRevision == "initial" || !reflect.DeepEqual(got.Tags, want.Tags) || got.License != want.License || got.SourceURL != want.SourceURL || got.Creator != want.Creator || got.CreationTool != want.CreationTool {
		t.Fatalf("metadata edit did not atomically commit: revision=%q asset=%+v", d.projectRevision, got)
	}
	committedRevision := d.projectRevision
	invalid := command
	invalid.BaseProjectRevision = committedRevision
	invalid.SourceURL = "file:///private/asset.obj"
	invalid.Creator = "must not be applied"
	if err := d.handle(invalid); err == nil || d.projectRevision != committedRevision || d.project.Assets[0].Creator != want.Creator {
		t.Fatalf("invalid metadata partially changed the project: revision=%q asset=%+v err=%v", d.projectRevision, d.project.Assets[0], err)
	}
	command.BaseProjectRevision = "initial"
	if err := d.handle(command); err == nil {
		t.Fatal("stale metadata editor revision was accepted")
	}
	if err := d.handle(desktopInput{Type: "undo"}); err != nil || projectHasAssetProvenance(d.project) || projectHasAssetTags(d.project) {
		t.Fatalf("undo did not restore metadata: project=%+v err=%v", d.project.Assets[0], err)
	}
	if err := d.handle(desktopInput{Type: "redo"}); err != nil || d.project.Assets[0].License != want.License || d.project.Assets[0].SourceURL != want.SourceURL {
		t.Fatalf("redo did not restore metadata: project=%+v err=%v", d.project.Assets[0], err)
	}
}

func TestProjectAssetRepairRestoresProvenanceFromPortableManifest(t *testing.T) {
	project, err := parseProject(projectBundleFixture(t))
	if err != nil {
		t.Fatal("parse asset repair fixture:", err)
	}
	project.Assets[0].Tags = []string{"environment"}
	project.Assets[0].License = "CC-BY-4.0"
	project.Assets[0].SourceURL = "https://example.org/rock.obj"
	project.Assets[0].Creator = "Maker"
	project.Assets[0].CreationTool = "Blender"
	project.promoteVersion()
	raw := mustPortableProject(t, project)
	files := projectBundleFileMap(t, raw)
	delete(files, "assets/asset-mesh.json")
	opened, repaired, err := decodeProjectBundleFilesWithRepair(files, func(source, name string) (Mesh, error) {
		if source == "" || name != "삼각형.obj" {
			t.Fatalf("repair did not receive the saved OBJ source/name: name=%q source bytes=%d", name, len(source))
		}
		return triangleAsset(), nil
	})
	if err != nil || !reflect.DeepEqual(repaired, []string{"assets/asset-mesh.json"}) {
		t.Fatalf("asset repair failed: repaired=%v err=%v", repaired, err)
	}
	recovered, err := parseProject(opened)
	if err != nil {
		t.Fatal("parse repaired provenance project:", err)
	}
	asset := recovered.Assets[0]
	if !reflect.DeepEqual(asset.Tags, project.Assets[0].Tags) || asset.License != project.Assets[0].License || asset.SourceURL != project.Assets[0].SourceURL || asset.Creator != project.Assets[0].Creator || asset.CreationTool != project.Assets[0].CreationTool {
		t.Fatalf("OBJ repair lost asset metadata: recovered=%+v want=%+v", asset, project.Assets[0])
	}
}
