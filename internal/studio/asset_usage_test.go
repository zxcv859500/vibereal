package studioapp

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestProjectAssetUsageIncludesLevelsPrefabsAndBaseColor(t *testing.T) {
	project := GameProject{
		Assets: []Asset{
			{ID: "mesh", Name: "벽돌 메시"},
			{ID: "image", Name: "벽돌 무늬", Kind: "image", PNG: "encoded"},
			{ID: "unused", Name: "미사용"},
		},
		Levels: []Level{
			{ID: "level-b", Scene: Scene{Name: "성 안", Objects: []Object{{ID: "placed-b", Name: "벽돌 기둥", AssetID: "mesh"}}}},
			{ID: "level-a", Scene: Scene{Name: "마당", Objects: []Object{{ID: "placed-a", Name: "벽돌 상자", AssetID: "mesh"}}}},
		},
		Prefabs: []PrefabDefinition{{ID: "prefab", Name: "문", Objects: []Object{
			{ID: "prefab-door", Name: "문짝", AssetID: "mesh"},
			{ID: "prefab-handle", Name: "손잡이", AssetID: "mesh"},
		}}},
		PrefabInstances: []PrefabInstance{
			{ID: "instance-a", LevelID: "level-a", PrefabID: "prefab"},
			{ID: "instance-b", LevelID: "level-b", PrefabID: "prefab"},
		},
	}
	project.Assets[0].BaseColorImageID = "image"
	project.Assets[0].NormalImageID = "image"
	project.Assets[0].MetalRoughnessImageID = "image"

	title, meshText, err := project.assetUsageDocument("mesh")
	if err != nil {
		t.Fatal(err)
	}
	if title != "벽돌 메시 · 사용처" || !strings.Contains(meshText, "레벨 직접 배치: 2") || !strings.Contains(meshText, "프리팹 원본 참조: 2") || !strings.Contains(meshText, "해당 프리팹 인스턴스: 2") {
		t.Fatalf("mesh summary is incomplete: %s\n%s", title, meshText)
	}
	if strings.Index(meshText, "레벨 ‘마당’") > strings.Index(meshText, "레벨 ‘성 안’") {
		t.Fatalf("usage details are not deterministically sorted: %s", meshText)
	}

	_, imageText, err := project.assetUsageDocument("image")
	if err != nil || !strings.Contains(imageText, "메시 기본색 연결: 1") || !strings.Contains(imageText, "메시 재질 텍스처 연결: 1") || !strings.Contains(imageText, "기본색, 법선, 금속·거칠기 텍스처") || !strings.Contains(imageText, "메시 ‘벽돌 메시’") || !strings.Contains(imageText, "레벨 직접 배치 2개 (마당, 성 안)") || !strings.Contains(imageText, "프리팹 원본 참조 2개, 인스턴스 2개") {
		t.Fatalf("base-color dependency missing: %s", imageText)
	}
	_, unusedText, err := project.assetUsageDocument("unused")
	if err != nil || !strings.Contains(unusedText, "참조된 위치가 없습니다") {
		t.Fatalf("unused asset should be explained: %s", unusedText)
	}
	if _, _, err := project.assetUsageDocument("missing"); err == nil {
		t.Fatal("unknown asset ID should be rejected")
	}
}

func TestProjectAssetUsageBoundsDetails(t *testing.T) {
	project := GameProject{Assets: []Asset{{ID: "mesh", Name: "메시"}}, Levels: []Level{{
		ID: "level", Scene: Scene{Name: "레벨", Objects: make([]Object, maxAssetUsageDetails+3)},
	}}}
	for i := range project.Levels[0].Scene.Objects {
		project.Levels[0].Scene.Objects[i] = Object{ID: "actor", Name: "사용처", AssetID: "mesh"}
	}
	_, document, err := project.assetUsageDocument("mesh")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(document, "• ") != maxAssetUsageDetails || !strings.Contains(document, "131개 중 128개만 표시했습니다") {
		t.Fatalf("usage list is not bounded or missing its truncation note: %s", document)
	}
}

func TestProjectAssetUsageSanitizesNamesForPlainDocument(t *testing.T) {
	project := GameProject{Assets: []Asset{{ID: "mesh", Name: "메시\n가짜 줄"}}}
	title, document, err := project.assetUsageDocument("mesh")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(title, "\n") || strings.Contains(document, "에셋: 메시\n가짜 줄") || !strings.Contains(document, "에셋: 메시 가짜 줄") {
		t.Fatalf("control characters should not create extra document rows: %q\n%s", title, document)
	}
}

func TestAssetUsageGetSendsNativeDocumentWithoutChangingProject(t *testing.T) {
	var output bytes.Buffer
	wire := newDesktopWriter(&output)
	d := &desktop{app: &studio{}, wire: wire, project: GameProject{Assets: []Asset{{ID: "mesh", Name: "메시"}}}}
	if err := d.handle(desktopInput{Type: "assetUsageGet", AssetID: "mesh"}); err != nil {
		t.Fatal(err)
	}
	if err := wire.finish(time.Second); err != nil {
		t.Fatal(err)
	}
	var packet struct {
		Type  string `json:"type"`
		Title string `json:"title"`
		Text  string `json:"text"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(output.Bytes()), &packet); err != nil {
		t.Fatal(err)
	}
	if packet.Type != "document" || packet.Title != "메시 · 사용처" || !strings.Contains(packet.Text, "참조된 위치가 없습니다") {
		t.Fatalf("unexpected usage response: %+v", packet)
	}
}
