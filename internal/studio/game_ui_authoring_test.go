package studioapp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func uiAuthoringOp(d *desktop, kind string) desktopInput {
	return desktopInput{Type: kind, BaseProjectRevision: d.projectRevision, UIRequestID: "ui_request"}
}

func uiAuthoringPacket(t *testing.T, d *desktop, op desktopInput) (fields, error) {
	t.Helper()
	var out bytes.Buffer
	wire := newDesktopWriter(&out)
	old := d.wire
	d.wire = wire
	err := d.handle(op)
	if finish := wire.finish(time.Second); finish != nil {
		t.Fatal(finish)
	}
	d.wire = old
	if d.uiReceipt != nil {
		t.Fatal("receipt escaped accepted-command publication")
	}
	var packet fields
	if out.Len() > 0 {
		if json.Unmarshal(bytes.TrimSpace(out.Bytes()), &packet) != nil {
			t.Fatal("unexpected authoring output", out.String())
		}
	}
	return packet, err
}

func assertUIReceipt(t *testing.T, packet fields, d *desktop, op desktopInput) fields {
	t.Helper()
	receipt, ok := packet["gameUIReceipt"].(map[string]any)
	if packet["type"] != "state" || !ok || receipt["requestId"] != op.UIRequestID || receipt["type"] != op.Type || receipt["projectRevision"] != d.projectRevision {
		t.Fatal("missing accepted command receipt", packet)
	}
	return receipt
}

func TestGameUIAuthoringInitializeReferenceNoopUndoAndReopen(t *testing.T) {
	d, _ := desktopUIFixture(t, false)
	before := bytes.Clone(d.document)
	geometry := d.geometry
	op := uiAuthoringOp(d, "gameUIInitialize")
	size := GameUIReferenceSize{800, 600}
	op.UIReferenceSize = &size
	packet, err := uiAuthoringPacket(t, d, op)
	if err != nil {
		t.Fatal(err)
	}
	assertUIReceipt(t, packet, d, op)
	if d.project.Version != 13 || d.project.UI.ReferenceSize != size || d.project.UI.Images == nil || d.project.UI.Screens == nil || d.geometry != geometry || len(d.undo) != 1 {
		t.Fatal("initialization failed")
	}
	unchanged := desktopUISnapshot(t, d)
	op.BaseProjectRevision = d.projectRevision
	if _, err := uiAuthoringPacket(t, d, op); err == nil {
		t.Fatal("existing library reinitialized")
	}
	unchanged()
	if err := d.handle(desktopInput{Type: "undo"}); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, d.document) || d.project.UI != nil || d.project.Version != 12 {
		t.Fatal("initialization undo lost original")
	}
	if err := d.handle(desktopInput{Type: "redo"}); err != nil {
		t.Fatal(err)
	}
	loaded, err := d.app.readProject()
	if err != nil || loaded.Game == nil || loaded.Game.UI.ReferenceSize != size {
		t.Fatal("initialized project did not reopen", err)
	}
	// Existing multi-screen roots resize atomically; child placement is authored
	// data and is intentionally not silently scaled when the reference changes.
	d, _ = desktopUIFixture(t, true)
	child := gameUITestJSON(t, d.project.UI.Screens[0].Nodes[1])
	rootGeometry := d.geometry
	op = uiAuthoringOp(d, "gameUIReferenceSet")
	size = GameUIReferenceSize{960, 540}
	op.UIReferenceSize = &size
	packet, err = uiAuthoringPacket(t, d, op)
	if err != nil {
		t.Fatal(err)
	}
	assertUIReceipt(t, packet, d, op)
	for _, screen := range d.project.UI.Screens {
		for _, node := range screen.Nodes {
			if node.ID == screen.Root && node.Rect.Size != (GameUIVec2{960, 540}) {
				t.Fatal("root size not updated")
			}
		}
	}
	if !bytes.Equal(child, gameUITestJSON(t, d.project.UI.Screens[0].Nodes[1])) || d.geometry != rootGeometry {
		t.Fatal("reference edit changed children/world")
	}
	unchanged = desktopUISnapshot(t, d)
	op.BaseProjectRevision = d.projectRevision
	packet, err = uiAuthoringPacket(t, d, op)
	if err != nil {
		t.Fatal(err)
	}
	assertUIReceipt(t, packet, d, op)
	unchanged()
}

func TestGameUIAuthoringScreenCreateReplaceDeleteAndDraftIsolation(t *testing.T) {
	d, ui := desktopUIFixture(t, false)
	screen := ui.Screens[0]
	screen.Nodes = append(screen.Nodes[:2], screen.Nodes[3]) // no image library needed
	op := uiAuthoringOp(d, "gameUIScreenSet")
	op.Mode = "create"
	op.UIScreen = &screen
	packet, err := uiAuthoringPacket(t, d, op)
	if err != nil {
		t.Fatal(err)
	}
	receipt := assertUIReceipt(t, packet, d, op)
	if receipt["screenId"] != "title" || d.project.UI.ReferenceSize != (GameUIReferenceSize{1280, 720}) || len(d.project.UI.Screens) != 1 {
		t.Fatal("create failed", packet)
	}
	*screen.Nodes[1].Text = "caller draft changed"
	if *d.project.UI.Screens[0].Nodes[1].Text == "caller draft changed" {
		t.Fatal("committed screen aliases draft")
	}
	unchanged := desktopUISnapshot(t, d)
	op.BaseProjectRevision = d.projectRevision
	if _, err := uiAuthoringPacket(t, d, op); err == nil {
		t.Fatal("create replaced an existing screen")
	}
	unchanged()
	op.Mode = "replace"
	packet, err = uiAuthoringPacket(t, d, op)
	if err != nil {
		t.Fatal(err)
	}
	assertUIReceipt(t, packet, d, op)
	if *d.project.UI.Screens[0].Nodes[1].Text != "caller draft changed" {
		t.Fatal("replace missing")
	}
	unchanged = desktopUISnapshot(t, d)
	op.BaseProjectRevision = d.projectRevision
	packet, err = uiAuthoringPacket(t, d, op)
	if err != nil {
		t.Fatal(err)
	}
	assertUIReceipt(t, packet, d, op)
	unchanged()
	op = uiAuthoringOp(d, "gameUIScreenDelete")
	op.ScreenID = "title"
	packet, err = uiAuthoringPacket(t, d, op)
	if err != nil {
		t.Fatal(err)
	}
	assertUIReceipt(t, packet, d, op)
	if len(d.project.UI.Screens) != 0 || d.project.UI.Screens == nil || d.project.Version != 13 {
		t.Fatal("delete downgraded or nullified library")
	}
	if err := d.handle(desktopInput{Type: "undo"}); err != nil {
		t.Fatal(err)
	}
	if len(d.project.UI.Screens) != 1 || *d.project.UI.Screens[0].Nodes[1].Text != "caller draft changed" {
		t.Fatal("delete undo lost screen")
	}
}

func TestGameUIDialogueStarterCreateAndReopen(t *testing.T) {
	d, _ := desktopUIFixture(t, false)
	op := uiAuthoringOp(d, "gameUIDialogueCreate")
	packet, err := uiAuthoringPacket(t, d, op)
	if err != nil {
		t.Fatal(err)
	}
	receipt := assertUIReceipt(t, packet, d, op)
	if d.project.Version != 13 || d.project.UI == nil || d.project.UI.Version != gameUIVersion || d.project.UI.ReferenceSize != (GameUIReferenceSize{1280, 720}) || len(d.project.UI.Screens) != 1 {
		t.Fatal("dialogue template did not initialize and save the project UI", d.project.Version, d.project.UI)
	}
	screen := d.project.UI.Screens[0]
	if receipt["screenId"] != screen.ID || screen.ID != "dialogue-1" || screen.Name != "대화 화면" || screen.Role != "pause" || !screen.Modal || len(screen.Levels) != 0 || screen.Root != "dialogue-root" || len(screen.Nodes) != 6 {
		t.Fatal("dialogue template metadata", receipt, screen)
	}
	root, panel := screen.Nodes[0], screen.Nodes[1]
	if root.ID != screen.Root || root.Background != "#00000099" || root.Rect.Size != (GameUIVec2{1280, 720}) || panel.Parent != root.ID || panel.Background != "#182238F2" {
		t.Fatal("dialogue template root or panel", root, panel)
	}
	if screen.Nodes[2].Text == nil || *screen.Nodes[2].Text != "화자 이름" || screen.Nodes[3].Text == nil || *screen.Nodes[3].Text != "대화 내용을 입력하세요." ||
		screen.Nodes[4].Type != "button" || screen.Nodes[4].OnClick != nil || screen.Nodes[5].Type != "button" || screen.Nodes[5].OnClick != nil {
		t.Fatal("dialogue starter fields or unwired choices", screen.Nodes)
	}
	if err := d.project.validate(); err != nil {
		t.Fatal("dialogue template failed project validation", err)
	}
	loaded, err := d.app.readProject()
	if err != nil || loaded.Game == nil || len(loaded.Game.UI.Screens) != 1 || loaded.Game.UI.Screens[0].ID != screen.ID || loaded.Game.UI.Screens[0].Nodes[5].Name != "선택지 2" {
		t.Fatal("dialogue template did not reopen from the saved project", err)
	}
	if err := d.handle(desktopInput{Type: "undo"}); err != nil || d.project.UI != nil || d.project.Version != 12 {
		t.Fatal("dialogue template creation undo failed", err)
	}
	if err := d.handle(desktopInput{Type: "redo"}); err != nil || len(d.project.UI.Screens) != 1 || d.project.UI.Screens[0].ID != screen.ID {
		t.Fatal("dialogue template creation redo failed", err)
	}
}

func TestGameUIDialogueStarterCommandPacketAndScreenLimit(t *testing.T) {
	valid := []byte(`{"type":"gameUIDialogueCreate","ipc":{"session":"s","seq":1},"baseProjectRevision":"r1","uiRequestId":"dialogue_request"}`)
	if err := validateGameUIAuthoringPacket(valid, "gameUIDialogueCreate"); err != nil {
		t.Fatal("valid dialogue template command rejected", err)
	}
	for _, packet := range [][]byte{
		[]byte(`{"type":"gameUIDialogueCreate","ipc":{"session":"s","seq":1},"baseProjectRevision":"r1","uiRequestId":"dialogue_request","screen":{}}`),
		[]byte(`{"type":"gameUIDialogueCreate","ipc":{"session":"s","seq":1},"baseProjectRevision":"r1"}`),
	} {
		if err := validateGameUIAuthoringPacket(packet, "gameUIDialogueCreate"); err == nil {
			t.Fatal("malformed dialogue template command accepted", string(packet))
		}
	}

	d, _ := desktopUIFixture(t, true)
	d.project.UI.Screens = make([]GameUIScreen, gameUIMaxScreens)
	unchanged := desktopUISnapshot(t, d)
	op := uiAuthoringOp(d, "gameUIDialogueCreate")
	if _, err := uiAuthoringPacket(t, d, op); err == nil {
		t.Fatal("template creation exceeded the project screen limit")
	}
	unchanged()
	ui := newGameUILibrary(GameUIReferenceSize{1280, 720})
	ui.Screens = []GameUIScreen{{ID: "dialogue-1"}, {ID: "dialogue-3"}}
	if got := newDialogueStarterScreen(ui).ID; got != "dialogue-2" {
		t.Fatal("dialogue screen ID collided with an existing screen", got)
	}
}

func TestGameUIDialogueStarterChoiceCanUseExistingUIAction(t *testing.T) {
	d, _ := desktopUIFixture(t, false)
	create := uiAuthoringOp(d, "gameUIDialogueCreate")
	if _, err := uiAuthoringPacket(t, d, create); err != nil {
		t.Fatal("create dialogue screen", err)
	}
	screen := d.project.UI.Screens[0]
	version := 2
	screen.Nodes[4].OnClick = &GameUIOnClick{Kind: "intent", Intent: "resume"}
	op := uiAuthoringOp(d, "gameUIScreenSet")
	op.Mode, op.UIScreen, op.UIVersion = "replace", &screen, &version
	packet, err := uiAuthoringPacket(t, d, op)
	if err != nil {
		t.Fatal("connect an existing UI intent to a template choice", err)
	}
	assertUIReceipt(t, packet, d, op)
	if d.project.UI.Version != 2 || d.project.UI.Screens[0].Nodes[4].OnClick == nil || d.project.UI.Screens[0].Nodes[4].OnClick.Intent != "resume" {
		t.Fatal("dialogue choice action or explicit UI2 promotion was lost")
	}
}

func TestGameUIAuthoringRejectedScreenTransactionsPreserveAllState(t *testing.T) {
	for _, name := range []string{"stale", "request id", "mode", "missing replace", "missing delete", "bad root", "unknown binding", "reference bounds", "disk failure", "playing"} {
		t.Run(name, func(t *testing.T) {
			d, ui := desktopUIFixture(t, true)
			screen := ui.Screens[0]
			screen.Name = "modified"
			op := uiAuthoringOp(d, "gameUIScreenSet")
			op.Mode = "replace"
			op.UIScreen = &screen
			unchanged := desktopUISnapshot(t, d)
			switch name {
			case "stale":
				op.BaseProjectRevision = "stale"
			case "request id":
				op.UIRequestID = "bad id"
			case "mode":
				op.Mode = "upsert"
			case "missing replace":
				screen.ID = "other"
			case "missing delete":
				op.Type = "gameUIScreenDelete"
				op.ScreenID = "other"
			case "bad root":
				screen.Root = "missing"
			case "unknown binding":
				screen.Nodes[1].Bindings = &GameUIBindings{Text: &GameUIBinding{Variable: "game:unknown", Type: "number", Fallback: json.RawMessage(`0`)}}
			case "reference bounds":
				op.Type = "gameUIReferenceSet"
				size := GameUIReferenceSize{0, 720}
				op.UIReferenceSize = &size
			case "disk failure":
				blocked := filepath.Join(t.TempDir(), "regular-file")
				if err := os.WriteFile(blocked, []byte("source preserved"), 0600); err != nil {
					t.Fatal(err)
				}
				d.app.dir = blocked
			case "playing":
				d.wantPlay = true
			}
			if _, err := uiAuthoringPacket(t, d, op); err == nil {
				t.Fatal("invalid edit accepted")
			}
			unchanged()
		})
	}
}

func TestGameUIAuthoringOneScreen256EscapedNodesFitsCommandAndRejects257(t *testing.T) {
	d, ui := desktopUIFixture(t, false)
	screen := ui.Screens[0]
	screen.Levels = []string{"a", "b"}
	screen.Nodes = screen.Nodes[:1]
	text := ui.Screens[1].Nodes[2]
	for i := 0; i < 255; i++ {
		node := cloneGameUI(&GameUI{Screens: []GameUIScreen{{Nodes: []GameUINode{text}}}}).Screens[0].Nodes[0]
		node.ID = fmt.Sprintf("node_%d", i)
		node.Name = strings.Repeat("\x01", 80)
		node.Parent = screen.Root
		node.Text = gameUITestPointer(strings.Repeat("\x00", 1024))
		node.Bindings = &GameUIBindings{Text: &GameUIBinding{Variable: "level:status", Type: "string", Fallback: gameUITestJSON(t, strings.Repeat("\x02", 160))}}
		screen.Nodes = append(screen.Nodes, node)
	}
	op := uiAuthoringOp(d, "gameUIScreenSet")
	op.Mode = "create"
	op.UIScreen = &screen
	raw := gameUITestJSON(t, fields{"type": op.Type, "ipc": fields{"session": "s", "seq": 1}, "baseProjectRevision": op.BaseProjectRevision, "uiRequestId": op.UIRequestID, "mode": op.Mode, "screen": screen})
	if len(raw) > desktopRequestBytes {
		t.Fatal("a valid maximum escaped screen no longer fits the command", len(raw))
	}
	if err := validateGameUICommandPacket(raw, op.Type); err != nil {
		t.Fatal(err)
	}
	if _, err := uiAuthoringPacket(t, d, op); err != nil {
		t.Fatal(err)
	}
	if len(d.project.UI.Screens[0].Nodes) != 256 {
		t.Fatal("screen truncated")
	}
	unchanged := desktopUISnapshot(t, d)
	extra := screen.Nodes[1]
	extra.ID = "node_257"
	screen.Nodes = append(screen.Nodes, extra)
	op.Mode = "replace"
	op.BaseProjectRevision = d.projectRevision
	if _, err := uiAuthoringPacket(t, d, op); err == nil {
		t.Fatal("257 nodes accepted")
	}
	unchanged()
}

func TestGameUIAuthoringCommandPacketsAndDraftPreviewStrict(t *testing.T) {
	ui := gameUITestProject(t).UI
	for kind, extra := range gameUIAuthoringFields {
		packet := fields{"type": kind, "ipc": fields{"session": "s", "seq": 1}, "baseProjectRevision": "revision", "uiRequestId": "request"}
		values := fields{"referenceSize": []int{1280, 720}, "screen": ui.Screens[0], "screenId": "title", "mode": "create", "path": "/tmp/image.png", "name": "Image", "imageId": "logo", "questData": []gameUIQuestVariable{{ID: "questStatus", Name: "퀘스트 상태", Type: "string", Initial: json.RawMessage(`"미수락"`)}}}
		for _, key := range strings.Fields(extra) {
			packet[key] = values[key]
		}
		raw := gameUITestJSON(t, packet)
		if err := validateGameUICommandPacket(raw, kind); err != nil {
			t.Fatal(kind, err)
		}
		for _, key := range strings.Fields("type ipc baseProjectRevision uiRequestId " + extra) {
			copy := fields{}
			for k, v := range packet {
				copy[k] = v
			}
			delete(copy, key)
			if validateGameUICommandPacket(gameUITestJSON(t, copy), kind) == nil {
				t.Fatal("missing field accepted", kind, key)
			}
			copy[key] = nil
			if validateGameUICommandPacket(gameUITestJSON(t, copy), kind) == nil {
				t.Fatal("null field accepted", kind, key)
			}
		}
		packet["unexpected"] = true
		if validateGameUICommandPacket(gameUITestJSON(t, packet), kind) == nil {
			t.Fatal("unknown field accepted", kind)
		}
		bad := bytes.Replace(raw, []byte(`"uiRequestId":"request"`), []byte(`"uiRequestId":"\ud800"`), 1)
		if validateGameUICommandPacket(bad, kind) == nil {
			t.Fatal("surrogate accepted", kind)
		}
		bad = append([]byte(`{"uiRequestId":"request",`), raw[1:]...)
		if validateGameUICommandPacket(bad, kind) == nil {
			t.Fatal("duplicate accepted", kind)
		}
	}
	preview := fields{"type": "gameUIPreview", "ipc": fields{"session": "s", "seq": 1}, "baseProjectRevision": "revision", "uiRequestId": "request", "screenId": "title", "width": 1280, "height": 720, "variables": fields{}, "screen": ui.Screens[0], "draftRevision": "draft_1"}
	if err := validateGameUICommandPacket(gameUITestJSON(t, preview), "gameUIPreview"); err != nil {
		t.Fatal(err)
	}
	delete(preview, "draftRevision")
	if validateGameUICommandPacket(gameUITestJSON(t, preview), "gameUIPreview") == nil {
		t.Fatal("half draft pair accepted")
	}
	preview["draftRevision"] = nil
	if validateGameUICommandPacket(gameUITestJSON(t, preview), "gameUIPreview") == nil {
		t.Fatal("null draft accepted")
	}
	preview["draftRevision"] = "draft_1"
	preview["screenId"] = "other"
	if validateGameUICommandPacket(gameUITestJSON(t, preview), "gameUIPreview") == nil {
		t.Fatal("mismatched draft screen accepted")
	}
}

func TestGameUIAuthoringErrorNoticeCorrelatesOnlyUnambiguousRequest(t *testing.T) {
	for _, raw := range []string{`{"uiRequestId":"req","other":null}`, `{"uiRequestId":"req","uiRequestId":"other"}`, `{"uiRequestId":"invalid id"}`} {
		d, _ := desktopUIFixture(t, true)
		var out bytes.Buffer
		wire := newDesktopWriter(&out)
		old := d.wire
		d.wire = wire
		d.gameUINotice([]byte(raw), "rejected")
		if err := wire.finish(time.Second); err != nil {
			t.Fatal(err)
		}
		d.wire = old
		var packet fields
		if json.Unmarshal(out.Bytes(), &packet) != nil {
			t.Fatal(out.String())
		}
		_, present := packet["uiRequestId"]
		if present != strings.Contains(raw, `"other":null`) {
			t.Fatal("ambiguous receipt", raw, packet)
		}
	}
	if !reflect.DeepEqual(newGameUILibrary(GameUIReferenceSize{1, 2}), &GameUI{Version: 1, ReferenceSize: GameUIReferenceSize{1, 2}, Images: []GameUIImage{}, Screens: []GameUIScreen{}}) {
		t.Fatal("new library defaults drifted")
	}
}
