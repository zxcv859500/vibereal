package studioapp

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"
	"time"
)

func TestGameUIDraftPreviewUsesSnapshotWithoutSaving(t *testing.T) {
	for _, existing := range []bool{false, true} {
		name := "firstScreen"
		if existing {
			name = "replaceSavedScreen"
		}
		t.Run(name, func(t *testing.T) {
			d, source := desktopUIFixture(t, existing)
			var cancel context.CancelFunc
			d.ctx, cancel = context.WithCancel(t.Context())
			d.app.jobSlots = make(chan struct{}, 1)
			buffer := &bytes.Buffer{}
			d.wire = newDesktopWriter(buffer)
			t.Cleanup(func() { cancel(); d.uiPreviewWorkers.Wait(); _ = d.wire.finish(time.Second) })
			unchanged := desktopUISnapshot(t, d)
			draft := source.Screens[0]
			// The first draft has no shared image library yet. Keep a real root
			// and text, so this also exercises project12's in-memory promotion.
			draft.Nodes = draft.Nodes[:2]
			*draft.Nodes[1].Text = "아직 저장하지 않은 제목"
			op := desktopInput{Type: "gameUIPreview", BaseProjectRevision: d.projectRevision,
				UIRequestID: "draft-request", ScreenID: draft.ID, UIDraftRevision: "draft-1", UIScreen: &draft,
				UIWidth: 960, UIHeight: 540, UIVariables: map[string]json.RawMessage{}}
			if err := d.handle(op); err != nil {
				t.Fatal(err)
			}
			*draft.Nodes[1].Text = "호출자가 재사용한 버퍼"
			result := waitDesktopUIPreview(t, d)
			if result.uiPreview.err != nil || result.uiPreview.draftRevision != "draft-1" || len(result.uiPreview.projection.Nodes) != 2 {
				t.Fatal("draft did not pass through the actual isolated worker", result.uiPreview)
			}
			var text struct {
				ResolvedText string `json:"resolvedText"`
			}
			if err := json.Unmarshal(result.uiPreview.projection.Nodes[1], &text); err != nil || text.ResolvedText != "아직 저장하지 않은 제목" {
				t.Fatal("draft was not isolated from the caller", text, err)
			}
			// A completion with the right request but wrong draft identity must
			// neither publish nor release the active slot.
			wrong := *result.uiPreview
			wrong.draftRevision = "different-draft"
			d.finishGameUIPreview(&wrong)
			if d.uiPreviewActive == nil {
				t.Fatal("mismatched draft released active work")
			}
			d.finish(result)
			if err := d.wire.finish(time.Second); err != nil {
				t.Fatal(err)
			}
			var packet map[string]json.RawMessage
			if err := json.Unmarshal(bytes.TrimSpace(buffer.Bytes()), &packet); err != nil || string(packet["draftRevision"]) != `"draft-1"` || packet["projection"] == nil || packet["error"] != nil {
				t.Fatal("draft response lost correlation", buffer.String(), err)
			}
			unchanged()
		})
	}
}

func TestGameUIDraftPreviewInvalidIdentityAndReferences(t *testing.T) {
	d, buffer := desktopUIPreviewFixture(t)
	unchanged := desktopUISnapshot(t, d)
	draft := cloneGameUI(d.project.UI).Screens[0]
	op := desktopUIPreviewRequest(d, "draft-errors")
	op.ScreenID, op.UIScreen, op.UIDraftRevision = draft.ID, &draft, "draft-errors-1"
	for _, bad := range []desktopInput{
		func() desktopInput { r := op; r.UIDraftRevision = ""; return r }(),
		func() desktopInput { r := op; r.UIScreen = nil; return r }(),
		func() desktopInput { r := op; r.ScreenID = "different"; return r }(),
	} {
		if err := d.handle(bad); err == nil || d.uiPreviewActive != nil {
			t.Fatal("invalid draft identity reached the job queue", err)
		}
	}
	draft.Nodes[2].ImageID = "missing-shared-image"
	if err := d.handle(op); err != nil {
		t.Fatal("well-formed draft should reach asynchronous project validation", err)
	}
	result := waitDesktopUIPreview(t, d)
	if result.uiPreview.err == nil {
		t.Fatal("draft bypassed shared image reference validation")
	}
	d.finish(result)
	if err := d.wire.finish(time.Second); err != nil {
		t.Fatal(err)
	}
	lines := bytes.Split(bytes.TrimSpace(buffer.Bytes()), []byte{'\n'})
	var last map[string]json.RawMessage
	if err := json.Unmarshal(lines[len(lines)-1], &last); err != nil || last["error"] == nil || string(last["draftRevision"]) != `"draft-errors-1"` {
		t.Fatal("validation error did not retain draft identity", err)
	}
	unchanged()
}
