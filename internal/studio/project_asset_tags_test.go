package studioapp

import (
	"reflect"
	"testing"

	"golang.org/x/text/unicode/norm"
)

func taggedAssetProjectFixture(t *testing.T) GameProject {
	t.Helper()
	project, err := parseProject(projectBundleFixture(t))
	if err != nil {
		t.Fatal("parse asset tag fixture:", err)
	}
	project.Version = gameProjectNavigationVersion
	project.Assets[0].Tags = []string{"환경", "돌기둥"}
	project.promoteVersion()
	if err := project.validate(); err != nil {
		t.Fatal("validate tagged project:", err)
	}
	return project
}

func TestProjectAssetTagsNormalizeValidateAndRoundTrip(t *testing.T) {
	got, err := normalizeProjectAssetTags([]string{"  " + norm.NFD.String("café") + "  ", "환경"})
	if err != nil || !reflect.DeepEqual(got, []string{"café", "환경"}) {
		t.Fatalf("tags were not trimmed and normalized: got=%q err=%v", got, err)
	}
	for name, tags := range map[string][]string{
		"empty":                           {""},
		"duplicate case":                  {"Stone", "stone"},
		"duplicate Greek sigma case fold": {"ΟΣ", "ος"},
		"duplicate Kelvin case fold":      {"K", "K"},
		"duplicate Angstrom case fold":    {"Å", "Å"},
		"duplicate Cherokee case fold":    {"Ꭰ", "ꭰ"},
		"too many":                        {"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l", "m", "n", "o", "p", "q"},
		"too long":                        {"123456789012345678901234567890123"},
		"comma":                           {"rock, stone"},
		"newline":                         {"rock\nstone"},
		"control character":               {"rock\x7f"},
		"unicode control":                 {"rock\u0085stone"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := normalizeProjectAssetTags(tags); err == nil {
				t.Fatalf("invalid tags were accepted: %q", tags)
			}
		})
	}

	project := taggedAssetProjectFixture(t)
	if project.Version != gameProjectAssetTagsVersion {
		t.Fatalf("tagged project version = %d, want %d", project.Version, gameProjectAssetTagsVersion)
	}
	raw, err := project.portable()
	if err != nil {
		t.Fatal("encode tagged project:", err)
	}
	loaded, err := parseProject(raw)
	if err != nil || loaded.Version != gameProjectAssetTagsVersion || !reflect.DeepEqual(loaded.Assets[0].Tags, project.Assets[0].Tags) {
		t.Fatalf("tagged project round trip lost data: version=%d tags=%q err=%v", loaded.Version, loaded.Assets[0].Tags, err)
	}
	bundle, err := encodeProjectBundle(raw)
	if err != nil {
		t.Fatal("encode tagged portable bundle:", err)
	}
	unpacked, err := decodeProjectBundle(bundle)
	if err != nil {
		t.Fatal("decode tagged portable bundle:", err)
	}
	fromBundle, err := parseProject(unpacked)
	if err != nil || !reflect.DeepEqual(fromBundle.Assets[0].Tags, project.Assets[0].Tags) {
		t.Fatalf("portable bundle lost asset tags: tags=%q err=%v", fromBundle.Assets[0].Tags, err)
	}

	underVersioned := project.editable()
	underVersioned.Version = gameProjectAssetTagsVersion - 1
	oldRaw, err := underVersioned.marshalProjectCore()
	if err != nil {
		t.Fatal("encode under-versioned test fixture:", err)
	}
	if _, err := parseProject(oldRaw); err == nil {
		t.Fatal("format 34 accepted asset tags")
	}
	if promoted, err := underVersioned.portable(); err != nil {
		t.Fatal("portable writer did not promote tagged project:", err)
	} else {
		loaded, err := parseProject(promoted)
		if err != nil || loaded.Version != gameProjectAssetTagsVersion {
			t.Fatalf("portable writer project version = %d, err=%v", loaded.Version, err)
		}
	}
}

func TestProjectAssetTagEditRevisionUndoAndDeployment(t *testing.T) {
	project := taggedAssetProjectFixture(t)
	d := projectFunctionDesktop(t, project)
	assetID := project.Assets[0].ID
	if err := d.handle(desktopInput{Type: "assetTagsSet", AssetID: assetID, Tags: []string{"environment", "stone"}, BaseProjectRevision: d.projectRevision}); err != nil {
		t.Fatal("save asset tags:", err)
	}
	if !reflect.DeepEqual(d.project.Assets[0].Tags, []string{"environment", "stone"}) || d.projectRevision == "initial" {
		t.Fatalf("tag edit did not commit to the project: revision=%q tags=%q", d.projectRevision, d.project.Assets[0].Tags)
	}
	if err := d.handle(desktopInput{Type: "assetTagsSet", AssetID: assetID, Tags: []string{"stale"}, BaseProjectRevision: "initial"}); err == nil {
		t.Fatal("stale tag editor revision was accepted")
	}
	if err := d.handle(desktopInput{Type: "undo"}); err != nil || !reflect.DeepEqual(d.project.Assets[0].Tags, project.Assets[0].Tags) {
		t.Fatalf("undo did not restore asset tags: tags=%q err=%v", d.project.Assets[0].Tags, err)
	}
	if err := d.handle(desktopInput{Type: "redo"}); err != nil || !reflect.DeepEqual(d.project.Assets[0].Tags, []string{"environment", "stone"}) {
		t.Fatalf("redo did not restore asset tags: tags=%q err=%v", d.project.Assets[0].Tags, err)
	}

	before, _, err := project.assetDedupFingerprint(project.Assets[0])
	if err != nil {
		t.Fatal("fingerprint original asset:", err)
	}
	changedMetadata := project.Assets[0]
	changedMetadata.Tags = []string{"different tag"}
	after, _, err := project.assetDedupFingerprint(changedMetadata)
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatalf("tags changed the imported content fingerprint: err=%v", err)
	}

	deployment, err := d.project.nativeDeploymentProject()
	if err != nil {
		t.Fatal("prepare deployment project:", err)
	}
	if projectHasAssetTags(deployment) {
		t.Fatal("authoring tags leaked into a native deployment")
	}

	baseline := contentHashForTest(t, contentProjectBytes(t, d.project))
	metadataOnly := d.project.editable()
	metadataOnly.Assets[0].Tags = []string{"different", "tags"}
	if got := contentHashForTest(t, contentProjectBytes(t, metadataOnly)); got != baseline {
		t.Fatalf("authoring tags changed savegame content fingerprint: got=%s want=%s", got, baseline)
	}
	withoutTags := d.project.editable()
	withoutTags.Assets[0].Tags = nil
	withoutTags.Version = gameProjectNavigationVersion
	if got := contentHashForTest(t, contentProjectBytes(t, withoutTags)); got != baseline {
		t.Fatalf("format 35 tags changed content relative to format 34: got=%s want=%s", got, baseline)
	}
}
