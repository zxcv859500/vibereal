package studioapp

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPlanPreviewDiffSummarizesProjectsWithoutLeakingModelOrImageData(t *testing.T) {
	before := []byte(`{"version":13,"name":"게임","levels":[{"id":"room","scene":{"name":"숲","theme":"grove","objects":[{"id":"door","type":"gate","name":"문","x":0,"y":0,"z":1,"model":{"name":"old.obj","vertices":[0,0,0],"indices":[0,0,0]}}]}}],"ui":{"images":[{"id":"logo","name":"로고","png":"PRIVATE_OLD_IMAGE_BYTES"}]}}`)
	after := []byte(`{"version":13,"name":"게임","levels":[{"id":"room","scene":{"name":"숲","theme":"dusk","objects":[{"id":"door","type":"gate","name":"문","x":2,"y":0,"z":1,"model":{"name":"new.obj","vertices":[0,0,0,1,0,0,0,1,0],"indices":[0,1,2]}}]}}],"ui":{"images":[{"id":"logo","name":"로고","png":"PRIVATE_NEW_IMAGE_BYTES"}]}}`)
	changes, err := planPreviewChanges(before, after)
	if err != nil {
		t.Fatal(err)
	}
	var foundTheme, foundPosition, foundModel, foundImage bool
	encoded, _ := json.Marshal(changes)
	for _, change := range changes {
		if strings.HasPrefix(change.Group, "레벨") && strings.Contains(change.Name, "테마") && change.Before == "grove" && change.After == "dusk" {
			foundTheme = true
		}
		if strings.HasPrefix(change.Group, "레벨") && strings.Contains(change.Name, "X") && change.Before == "0" && change.After == "2" {
			foundPosition = true
		}
		if strings.Contains(change.Name, "모델") && strings.Contains(change.After, "정점 3개 · 면 1개") {
			foundModel = true
		}
		if change.Group == "게임 UI" && strings.Contains(change.Name, "PNG") && strings.Contains(change.After, "sha256") {
			foundImage = true
		}
	}
	if !foundTheme || !foundPosition || !foundModel || !foundImage {
		t.Fatalf("semantic preview incomplete: %+v", changes)
	}
	if bytes.Contains(encoded, []byte("PRIVATE_")) || bytes.Contains(encoded, []byte("vertices")) {
		t.Fatal("preview exposed image or model geometry source data", string(encoded))
	}
}

func TestPlanPreviewIdentifiesEachChangedLevelByName(t *testing.T) {
	before := []byte(`{"version":7,"name":"게임","levels":[{"id":"surface","scene":{"name":"지상","theme":"grove"}},{"id":"vault","scene":{"name":"지하","theme":"frost"}}]}`)
	after := []byte(`{"version":7,"name":"게임","levels":[{"id":"surface","scene":{"name":"지상","theme":"dusk"}},{"id":"vault","scene":{"name":"지하","theme":"grove"}}]}`)
	changes, err := planPreviewChanges(before, after)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, change := range changes {
		if strings.Contains(change.Name, "테마") {
			seen[change.Group] = true
		}
	}
	if !seen["레벨 · 지상"] || !seen["레벨 · 지하"] {
		t.Fatalf("project preview did not distinguish same-field edits by level name: %+v", changes)
	}
}

func TestPlanPreviewCapsRowsAndKeepsObjectIdentity(t *testing.T) {
	var before, after []map[string]any
	for i := 0; i < 60; i++ {
		before = append(before, map[string]any{"id": "object_" + string(rune('A'+i)), "type": "tree", "name": "나무", "x": i})
		after = append(after, map[string]any{"id": "object_" + string(rune('A'+i)), "type": "tree", "name": "나무", "x": i + 1})
	}
	oldRaw, _ := json.Marshal(map[string]any{"objects": before})
	newRaw, _ := json.Marshal(map[string]any{"objects": after})
	changes, err := planPreviewChanges(oldRaw, newRaw)
	if err != nil || len(changes) != maxAIPlanPreviewChanges+1 {
		t.Fatalf("preview budget mismatch: changes=%d err=%v", len(changes), err)
	}
	if changes[0].Before != "0" || changes[0].After != "1" || changes[len(changes)-1].Name != "나머지 변경" {
		t.Fatalf("wrong identity/value mapping or omitted-count row: %+v", changes)
	}
}

func TestDesktopPlanPreviewStagesAppliesAsOneUndoAndDiscards(t *testing.T) {
	d := projectFunctionDesktop(t, singleLevel(sample()))
	d.geometry = &meshResult{Parts: json.RawMessage(`[]`)}
	originalDocument, originalScene, originalRevision := bytes.Clone(d.document), bytes.Clone(d.scene), d.projectRevision
	updated := sample()
	updated.Theme = "dusk"
	raw, _ := json.Marshal(updated)
	var previewOutput bytes.Buffer
	previewWire := newDesktopWriter(&previewOutput)
	d.wire = previewWire
	inputTokens, outputTokens, totalTokens := int64(24), int64(6), int64(30)
	d.finish(taskResult{kind: "plan", version: d.version, raw: raw, message: "테마를 노을로 바꿉니다.", prompt: "노을로 바꿔", preview: true, usage: &aiUsageSummary{Provider: "openai", Model: "fixture", Calls: 1, ReportedCalls: 1, TokenStatus: "reported", InputTokens: &inputTokens, OutputTokens: &outputTokens, TotalTokens: &totalTokens, CostStatus: "not_reported"}})
	if err := previewWire.finish(time.Second); err != nil {
		t.Fatal(err)
	}
	var packet map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(previewOutput.Bytes()), &packet); err != nil || packet["type"] != "planPreview" {
		t.Fatal("missing staged preview packet", packet, err)
	}
	if summary, ok := packet["summary"].(string); !ok || !strings.Contains(summary, "입력 24") || !strings.Contains(summary, "비용은 공급자 응답에 없어 표시하지 않습니다") || strings.Contains(d.pendingPlan.Summary, "입력 24") {
		t.Fatal("native preview did not show usage separately from conversation summary", packet["summary"], d.pendingPlan.Summary)
	}
	if d.pendingPlan == nil || d.projectRevision != originalRevision || !bytes.Equal(d.document, originalDocument) || !bytes.Equal(d.scene, originalScene) || len(d.undo) != 0 {
		t.Fatal("preview mutated persisted project or undo history")
	}
	var applyOutput bytes.Buffer
	d.wire = newDesktopWriter(&applyOutput)
	if err := d.handle(desktopInput{Type: "applyPlan", PlanToken: d.pendingPlan.Token, BaseProjectRevision: d.pendingPlan.BaseProjectRevision}); err != nil {
		t.Fatal(err)
	}
	if d.pendingPlan != nil || d.projectRevision == originalRevision || d.project.Levels[0].Scene.Theme != "dusk" || len(d.undo) != 1 || len(d.history) != 2 {
		t.Fatal("accepted plan did not create one revision, undo item, and conversation turn")
	}
	if err := d.handle(desktopInput{Type: "undo"}); err != nil || d.project.Levels[0].Scene.Theme != "grove" || len(d.undo) != 0 {
		t.Fatal("accepted plan could not be undone exactly once", err)
	}
	if err := d.wire.finish(time.Second); err != nil {
		t.Fatal(err)
	}
	if d.pendingPlan != nil {
		t.Fatal("undo left an AI plan pending")
	}

	updated.Theme = "frost"
	raw, _ = json.Marshal(updated)
	var discardOutput bytes.Buffer
	d.wire = newDesktopWriter(&discardOutput)
	if err := d.stagePlanPreview(taskResult{raw: raw, message: "설원을 제안합니다.", preview: true}); err != nil {
		t.Fatal(err)
	}
	if d.pendingPlan == nil {
		t.Fatal("second preview was not staged")
	}
	stagedRevision, stagedDocument := d.projectRevision, bytes.Clone(d.document)
	if err := d.handle(desktopInput{Type: "discardPlan", PlanToken: d.pendingPlan.Token}); err != nil {
		t.Fatal(err)
	}
	if err := d.wire.finish(time.Second); err != nil {
		t.Fatal(err)
	}
	if d.pendingPlan != nil || stagedRevision != d.projectRevision || !bytes.Equal(stagedDocument, d.document) || d.project.Levels[0].Scene.Theme != "grove" {
		t.Fatal("discard changed the staged or persisted project")
	}
}

func TestManualCommitInvalidatesPendingAIPlanAndRejectsStaleApply(t *testing.T) {
	d := projectFunctionDesktop(t, singleLevel(sample()))
	d.geometry = &meshResult{Parts: json.RawMessage(`[]`)}
	updated := sample()
	updated.Theme = "dusk"
	raw, _ := json.Marshal(updated)
	if err := d.stagePlanPreview(taskResult{raw: raw, message: "노을로 변경", preview: true}); err != nil {
		t.Fatal(err)
	}
	token, base := d.pendingPlan.Token, d.pendingPlan.BaseProjectRevision
	manual := d.project.editable()
	manual.Name = "수동 편집"
	if err := d.commit(manual, "이름을 바꿨습니다.", "projectRename"); err != nil {
		t.Fatal(err)
	}
	if d.pendingPlan != nil {
		t.Fatal("manual commit did not invalidate old AI proposal")
	}
	if err := d.handle(desktopInput{Type: "applyPlan", PlanToken: token, BaseProjectRevision: base}); err == nil {
		t.Fatal("stale AI proposal was applied after a manual commit")
	}
	if d.project.Name != "수동 편집" || d.project.Levels[0].Scene.Theme != "grove" {
		t.Fatal("stale AI proposal overwrote the manual edit")
	}
}

func TestAIPlanApplyRejectsExternalStoredRevisionWithoutOverwritingIt(t *testing.T) {
	d := projectFunctionDesktop(t, singleLevel(sample()))
	d.geometry = &meshResult{Parts: json.RawMessage(`[]`)}
	updated := sample()
	updated.Theme = "dusk"
	raw, _ := json.Marshal(updated)
	if err := d.stagePlanPreview(taskResult{raw: raw, message: "노을로 변경", preview: true}); err != nil {
		t.Fatal(err)
	}
	token, base := d.pendingPlan.Token, d.pendingPlan.BaseProjectRevision
	external := d.project.editable()
	external.Name = "다른 창의 프로젝트"
	externalScene, err := external.view(external.ActiveLevelID)
	if err != nil {
		t.Fatal(err)
	}
	externalScene.Theme = "frost"
	if err := writeJSONFile(filepath.Join(d.app.dir, "project.json"), projectFile{Scene: &externalScene, Revision: "external_revision"}); err != nil {
		t.Fatal(err)
	}
	if err := d.handle(desktopInput{Type: "applyPlan", PlanToken: token, BaseProjectRevision: base}); err == nil || !strings.Contains(err.Error(), "다른 창") {
		t.Fatal("apply did not detect external project revision conflict", err)
	}
	file, err := d.app.readProject()
	if err != nil || file.Revision != "external_revision" || file.Scene.Theme != "frost" {
		t.Fatal("stale AI plan overwrote the external project", file, err)
	}
	if d.project.Name == "다른 창의 프로젝트" || d.project.Levels[0].Scene.Theme != "grove" || d.pendingPlan != nil {
		t.Fatalf("conflicting AI plan changed in-memory state or stayed pending: name=%q theme=%q pending=%v", d.project.Name, d.project.Levels[0].Scene.Theme, d.pendingPlan != nil)
	}
}

func TestAIPlanApplyRejectsDeletedStoredProject(t *testing.T) {
	d := projectFunctionDesktop(t, singleLevel(sample()))
	d.geometry = &meshResult{Parts: json.RawMessage(`[]`)}
	updated := sample()
	updated.Theme = "dusk"
	raw, _ := json.Marshal(updated)
	if err := d.stagePlanPreview(taskResult{raw: raw, message: "노을로 변경", preview: true}); err != nil {
		t.Fatal(err)
	}
	token, base := d.pendingPlan.Token, d.pendingPlan.BaseProjectRevision
	if err := os.Remove(filepath.Join(d.app.dir, "project.json")); err != nil {
		t.Fatal(err)
	}
	if err := d.handle(desktopInput{Type: "applyPlan", PlanToken: token, BaseProjectRevision: base}); err == nil || !strings.Contains(err.Error(), "저장된 프로젝트가 없어") {
		t.Fatal("apply recreated or overwrote a project deleted by another window", err)
	}
	if _, err := os.Stat(filepath.Join(d.app.dir, "project.json")); !os.IsNotExist(err) {
		t.Fatalf("deleted project was recreated: %v", err)
	}
	if d.project.Levels[0].Scene.Theme != "grove" || len(d.undo) != 0 {
		t.Fatal("deleted-project conflict mutated the in-memory project")
	}
}
