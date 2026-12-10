package studioapp

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"
	"time"

	"vibereal.studio/editor/internal/enginehost"
	"vibereal.studio/editor/internal/enginewire"
)

func runtimeUITestProject(t *testing.T) GameProject {
	t.Helper()
	p := uiCompileProject(t)
	p.Levels[0].Scene.Logic = &GameplayLogic{Version: 1,
		Variables: []LogicVariable{{ID: "coins", Name: "coins", Scope: "game", Type: "number", Initial: json.RawMessage(`0`)}},
		Rules:     []LogicRule{authoringRule("started", LogicAction{Type: "add", Variable: "game:coins", Value: json.RawMessage(`1`)})}}
	uiActionButton(t, &p.UI.Screens[0]).OnClick = &GameUIOnClick{Kind: "actions", Actions: []LogicAction{{Type: "add", Variable: "game:coins", Value: json.RawMessage(`10`)}}}
	return p
}

// The native catalog acknowledgement is simulated. The compiler, mesh worker,
// supervised engine child, VM, pipes and desktop dispatch are the real CPU path.
func runtimeUIWait(t *testing.T, d *desktop, accept func(enginewire.Packet) bool) enginewire.Packet {
	t.Helper()
	deadline := time.NewTimer(40 * time.Second)
	defer deadline.Stop()
	for {
		select {
		case <-deadline.C:
			t.Fatalf("UI runtime made no accepted progress (run=%s want=%v)", d.run, d.wantPlay)
		case r := <-d.results:
			if r.err != nil || r.kind == "exit" && r.run == d.run {
				t.Fatalf("runtime %s: %v %s", r.kind, r.err, r.message)
			}
			var packet enginewire.Packet
			current := r.kind == "runtimeUI" && r.run == d.run
			if current {
				var err error
				packet, err = enginewire.ParsePacket(r.raw)
				if err != nil || packet.Type == "error" {
					t.Fatalf("actual child output: %v %s", err, string(r.raw))
				}
			}
			d.finish(r)
			if r.kind == "runtimeMesh" && d.runtimeVisit != nil && !d.runtimeVisit.ackDeadline.IsZero() {
				v := d.runtimeVisit
				if v.ui == nil {
					t.Fatal("UI compiler output used the legacy world-only path")
				}
				if err := d.runtimePrepared(desktopInput{VisitEpoch: v.epoch, ResourceRevision: v.revision, OK: true, UIViewport: &enginewire.GameUIViewport{Width: 1280, Height: 720, Revision: 1}}); err != nil {
					t.Fatal(err)
				}
			}
			if current && accept(packet) {
				return packet
			}
			if d.run == "" && !d.wantPlay {
				t.Fatalf("desktop stopped during %s", r.kind)
			}
		}
	}
}

func runtimeUIFrame(t *testing.T, d *desktop, phase string, processed int64, revision uint64) map[string]json.RawMessage {
	t.Helper()
	packet := runtimeUIWait(t, d, func(p enginewire.Packet) bool {
		if p.Type != "frame" {
			return false
		}
		var value struct {
			UI struct {
				Phase            string
				ProcessedSeq     int64
				ViewportRevision uint64
			}
		}
		_ = json.Unmarshal(p.Frame, &value)
		return value.UI.Phase == phase && value.UI.ProcessedSeq == processed && value.UI.ViewportRevision == revision
	})
	var frame map[string]json.RawMessage
	_ = json.Unmarshal(packet.Frame, &frame)
	return frame
}

func runtimeUICommandFor(t *testing.T, frame map[string]json.RawMessage, seq int64, intent string) fields {
	t.Helper()
	var ui struct {
		VisitEpoch                                string
		ResourceRevision, Frame, ViewportRevision uint64
	}
	if err := json.Unmarshal(frame["ui"], &ui); err != nil {
		t.Fatal(err)
	}
	return fields{"seq": seq, "visitEpoch": ui.VisitEpoch, "resourceRevision": ui.ResourceRevision, "frame": ui.Frame, "viewportRevision": ui.ViewportRevision, "kind": "intent", "intent": intent}
}

func runtimeUISend(t *testing.T, d *desktop, command fields) {
	t.Helper()
	raw := gameUITestJSON(t, fields{"type": "runtimeUICommand", "command": command, "ipc": fields{"session": "test", "seq": 1}})
	if err := d.receiveRuntimeUI(raw, "runtimeUICommand"); err != nil {
		t.Fatal(err)
	}
}

func runtimeUIAck(t *testing.T, d *desktop, seq int64, status string) {
	t.Helper()
	runtimeUIWait(t, d, func(p enginewire.Packet) bool {
		if p.Type != "uiAck" {
			return false
		}
		var ack struct {
			Seq    int64
			Status string
		}
		_ = json.Unmarshal(p.Ack, &ack)
		if ack.Seq != seq || ack.Status != status {
			t.Fatalf("unexpected receipt: %s", p.Ack)
		}
		return true
	})
}

func TestRuntimeUIRestoreLoadReceiptWaitsForFirstAcceptedFrame(t *testing.T) {
	d := authoringRuntimeDesktop(t, runtimeUITestProject(t))
	d.app.game = nil
	d.app.settings = &preferences{}
	d.run, d.wantPlay = "ui_restore_run", true
	d.runtimeVisit = &desktopRuntimeVisit{epoch: "ui_restore", revision: 4, ui: &enginewire.GameUIStart{}}
	d.activeSavegameRestore = &desktopSavegameRestore{RequestID: "ui_restore_load", IndexRevision: "index_revision",
		Slot: "manual-1", RunID: d.run}

	var output bytes.Buffer
	d.wire = newDesktopWriter(&output)
	ack, err := enginewire.Marshal(enginewire.Packet{Version: enginewire.Version, Type: "uiAck", Seq: 1,
		Ack: json.RawMessage(`{"seq":1,"visitEpoch":"ui_restore","status":"applied","phase":"playing"}`)}, enginewire.MaxPacketBytes-1)
	if err != nil {
		t.Fatal("marshal pre-frame UI acknowledgement:", err)
	}
	if _, err := enginewire.ParsePacket(ack); err != nil {
		t.Fatal("parse pre-frame UI acknowledgement:", err)
	}
	d.finishRuntimeUI(taskResult{kind: "runtimeUI", run: d.run, raw: ack})
	if d.activeSavegameRestore == nil || d.saveSlotsReceipt != nil {
		t.Fatal("a UI acknowledgement completed the slot restore before any frame")
	}

	frame, err := enginewire.Marshal(enginewire.Packet{Version: enginewire.Version, Type: "frame", Seq: 1,
		Frame: json.RawMessage(`{"visitEpoch":"ui_restore","resourceRevision":4,"ui":{"phase":"playing"}}`)}, enginewire.MaxPacketBytes-1)
	if err != nil {
		t.Fatal("marshal accepted UI frame:", err)
	}
	if _, err := enginewire.ParsePacket(frame); err != nil {
		t.Fatal("parse accepted UI frame:", err)
	}
	d.finishRuntimeUI(taskResult{kind: "runtimeUI", run: d.run, raw: frame})
	if d.activeSavegameRestore == nil || !d.activeSavegameRestore.HostFrameValidated || d.saveSlotsReceipt != nil {
		t.Fatalf("host validation alone completed the native frame receipt: run=%q restore=%+v output=%s", d.run, d.activeSavegameRestore, output.String())
	}
	if requestID := d.noteSavegameRestoreHostFrame(d.run, "ui_restore", 4); requestID != "" {
		t.Fatalf("first validated frame armed duplicate native acknowledgement %q", requestID)
	}
	if err := d.receiveRuntimeFrameAccepted([]byte(`{"type":"runtimeFrameAccepted","saveRequestId":"ui_restore_load","visitEpoch":"ui_restore","resourceRevision":4}`)); err == nil {
		t.Fatal("accepted native acknowledgement without the IPC envelope")
	}
	if err := d.receiveRuntimeFrameAccepted(gameUITestJSON(t, fields{"type": "runtimeFrameAccepted", "saveRequestId": "stale_load", "visitEpoch": "ui_restore", "resourceRevision": 4, "ipc": fields{"session": "test", "seq": 1}})); err != nil {
		t.Fatal("decode stale native frame acknowledgement:", err)
	}
	if d.activeSavegameRestore == nil {
		t.Fatal("stale native frame acknowledgement completed another restore request")
	}
	if err := d.receiveRuntimeFrameAccepted(gameUITestJSON(t, fields{"type": "runtimeFrameAccepted", "saveRequestId": "ui_restore_load", "visitEpoch": "stale_visit", "resourceRevision": 4, "ipc": fields{"session": "test", "seq": 2}})); err != nil {
		t.Fatal("decode stale visit acknowledgement:", err)
	}
	if d.activeSavegameRestore == nil {
		t.Fatal("stale visit acknowledgement completed a newer visit")
	}
	if err := d.receiveRuntimeFrameAccepted(gameUITestJSON(t, fields{"type": "runtimeFrameAccepted", "saveRequestId": "ui_restore_load", "visitEpoch": "ui_restore", "resourceRevision": 3, "ipc": fields{"session": "test", "seq": 3}})); err != nil {
		t.Fatal("decode stale resource acknowledgement:", err)
	}
	if d.activeSavegameRestore == nil {
		t.Fatal("stale resource acknowledgement completed a newer frame")
	}
	if err := d.receiveRuntimeFrameAccepted(gameUITestJSON(t, fields{"type": "runtimeFrameAccepted", "saveRequestId": "ui_restore_load", "visitEpoch": "ui_restore", "resourceRevision": 4, "ipc": fields{"session": "test", "seq": 4}})); err != nil {
		t.Fatal("accept matching native frame acknowledgement:", err)
	}
	if d.activeSavegameRestore != nil {
		t.Fatalf("matching native frame acknowledgement left restore pending: %+v", d.activeSavegameRestore)
	}
	if err := d.wire.finish(time.Second); err != nil {
		t.Fatal("finish UI restore receipt packets:", err)
	}
	var gotReceipt *projectSaveSlotReceipt
	var frameAckRequested bool
	for _, line := range bytes.Split(bytes.TrimSpace(output.Bytes()), []byte("\n")) {
		var packet struct {
			Type          string                  `json:"type"`
			SaveRequestID string                  `json:"saveRequestId"`
			Receipt       *projectSaveSlotReceipt `json:"savegameSlotReceipt"`
		}
		if err := json.Unmarshal(line, &packet); err != nil {
			t.Fatal("decode UI restore packet:", err)
		}
		if packet.Type == "state" && packet.Receipt != nil && packet.Receipt.RequestID == "ui_restore_load" {
			gotReceipt = packet.Receipt
		}
		if packet.Type == "frame" && packet.SaveRequestID == "ui_restore_load" {
			frameAckRequested = true
		}
	}
	if gotReceipt == nil || !gotReceipt.Loaded || gotReceipt.IndexRevision != "index_revision" || gotReceipt.Slot != "manual-1" {
		t.Fatalf("matching native frame acknowledgement omitted the load receipt: %+v", gotReceipt)
	}
	if !frameAckRequested {
		t.Fatal("first validated UI frame did not request one native acceptance acknowledgement")
	}
}

func TestRuntimeUIRestoreRejectsFrameAcknowledgementAfterTimeout(t *testing.T) {
	now := time.Now()
	d := &desktop{
		run:          "ui_restore_timeout_run",
		runtimeVisit: &desktopRuntimeVisit{epoch: "ui_restore_timeout", revision: 4},
		activeSavegameRestore: &desktopSavegameRestore{
			RequestID: "ui_restore_timeout_load", RunID: "ui_restore_timeout_run",
			HostFrameValidated: true, FrameVisitEpoch: "ui_restore_timeout", FrameResourceRevision: 4,
			FrameAckDeadline: now.Add(-time.Second),
		},
	}
	if !d.savegameRestoreFrameAckExpired(now) {
		t.Fatal("expired native frame acknowledgement deadline was not detected")
	}
	if d.completeSavegameRestoreFrame(desktopInput{SaveRequestID: "ui_restore_timeout_load", VisitEpoch: "ui_restore_timeout", ResourceRevision: 4}) {
		t.Fatal("late native frame acknowledgement completed a timed-out restore")
	}
	if d.activeSavegameRestore == nil || d.saveSlotsReceipt != nil {
		t.Fatalf("late acknowledgement changed pending restore state: restore=%+v receipt=%+v", d.activeSavegameRestore, d.saveSlotsReceipt)
	}
}

func TestRuntimeUIRestoreMalformedFrameSendsCorrelatedFailure(t *testing.T) {
	d := authoringRuntimeDesktop(t, runtimeUITestProject(t))
	d.app.game = nil
	d.app.settings = &preferences{}
	d.run, d.wantPlay = "ui_restore_failed_run", true
	d.runtimeVisit = &desktopRuntimeVisit{epoch: "ui_restore_failed", revision: 5, ui: &enginewire.GameUIStart{}}
	d.activeSavegameRestore = &desktopSavegameRestore{RequestID: "ui_restore_failed_load", Slot: "manual-2", RunID: d.run}

	var output bytes.Buffer
	d.wire = newDesktopWriter(&output)
	d.finishRuntimeUI(taskResult{kind: "runtimeUI", run: d.run, raw: json.RawMessage(`{invalid frame`)})
	if d.run != "" || d.activeSavegameRestore != nil || d.saveSlotsReceipt != nil {
		t.Fatalf("malformed UI frame retained a runtime or published success: run=%q restore=%+v receipt=%+v", d.run, d.activeSavegameRestore, d.saveSlotsReceipt)
	}
	if err := d.wire.finish(time.Second); err != nil {
		t.Fatal("finish UI restore failure packets:", err)
	}
	found := false
	for _, line := range bytes.Split(bytes.TrimSpace(output.Bytes()), []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		var packet map[string]json.RawMessage
		if err := json.Unmarshal(line, &packet); err != nil {
			t.Fatal("decode UI restore failure packet:", err)
		}
		var typ, requestID string
		var pending bool
		_ = json.Unmarshal(packet["type"], &typ)
		_ = json.Unmarshal(packet["saveRequestId"], &requestID)
		_ = json.Unmarshal(packet["pending"], &pending)
		if typ == "notice" && requestID == "ui_restore_failed_load" && !pending {
			found = true
		}
	}
	if !found {
		t.Fatalf("malformed UI frame did not produce the matching final failure notice: %s", output.String())
	}
}

func TestRuntimeUIRealHostResetPauseFocusAndViewport(t *testing.T) {
	p := runtimeUITestProject(t)
	d := authoringRuntimeDesktop(t, p)
	before := gameUITestJSON(t, d.project)
	if err := d.startPlay("a"); err == nil {
		t.Fatal("product guard removed before native acceptance")
	}
	d.logicalSession, d.playOrigin = "ui-integration", "a"
	if err := d.enterLevel("a", nil); err != nil {
		t.Fatal(err)
	}
	title := runtimeUIFrame(t, d, "title", 0, 1)
	if string(frameLogicValues(t, title)["game:coins"]) != "0" || string(title["playTime"]) != "0" {
		t.Fatal("title advanced world start or time")
	}
	initialEpoch := d.runtimeVisit.epoch
	runtimeUISend(t, d, runtimeUICommandFor(t, title, 1, "newGame"))
	runtimeUIAck(t, d, 1, "transition")
	playing := runtimeUIFrame(t, d, "playing", 0, 1)
	if d.runtimeVisit.epoch == initialEpoch || string(frameLogicValues(t, playing)["game:coins"]) != "1" {
		t.Fatal("new game did not create one fresh logical game")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	checkpoint, err := d.captureActiveWorldCheckpoint(ctx)
	cancel()
	if err != nil || checkpoint.Status != "ok" || checkpoint.Purpose != enginewire.WorldCheckpointPurpose || checkpoint.Payload == nil || !bytes.HasPrefix([]byte(checkpoint.Payload.Checkpoint), []byte("VIBE-WORLD-CHECKPOINT/1\n")) {
		t.Fatal("actual UI world capture through host/child IPC", checkpoint.Status, checkpoint.Code, err)
	}
	sections := worldCheckpointSectionsTest(t, checkpoint.Payload.Checkpoint)
	metadata := decodeWorldCheckpointSectionTest(t, sections["metadata"])
	identity := decodeWorldCheckpointSectionTest(t, sections["identity"])
	levels, ok := identity["levels"].([]any)
	activeLevel := ""
	if ok && len(levels) == 1 {
		if level, valid := levels[0].(map[string]any); valid {
			activeLevel, _ = level["levelId"].(string)
		}
	}
	basis := d.runtimeVisit.checkpointBasis
	if !ok || basis == nil || metadata["hasUI"] != true || metadata["levelId"] != "a" || metadata["contentHash"] != basis.ContentHash ||
		metadata["catalogHash"] != basis.CatalogHash || len(sections["ui"]) == 0 || activeLevel != "a" {
		t.Fatal("actual UI capture lost its UI state or active source basis", metadata, identity, len(sections["ui"]))
	}
	d.held = enginehost.Input{Keys: []string{"KeyW"}, Paused: true}
	if err := d.forwardInput(); err != nil {
		t.Fatal(err)
	}
	runtimeUISend(t, d, runtimeUICommandFor(t, playing, 1, "pause"))
	runtimeUIAck(t, d, 1, "applied")
	paused := runtimeUIFrame(t, d, "paused", 1, 1)
	runtimeUISend(t, d, runtimeUICommandFor(t, paused, 2, "resume"))
	runtimeUIAck(t, d, 2, "applied")
	resumed := runtimeUIFrame(t, d, "playing", 2, 1)
	if !bytes.Equal(paused["playTime"], resumed["playTime"]) {
		t.Fatal("manual Resume cleared independent focus suspension")
	}
	v := d.runtimeVisit
	resize := gameUITestJSON(t, fields{"type": "runtimeUIViewport", "visitEpoch": v.epoch, "resourceRevision": v.revision, "viewportRevision": 3, "width": 800, "height": 600, "ipc": fields{"session": "test", "seq": 2}})
	if err := d.receiveRuntimeUI(resize, "runtimeUIViewport"); err != nil {
		t.Fatal(err)
	}
	resized := runtimeUIFrame(t, d, "playing", 2, 3)
	runtimeUISend(t, d, runtimeUICommandFor(t, resumed, 3, "pause"))
	runtimeUIAck(t, d, 3, "rejected")
	command := runtimeUICommandFor(t, resized, 4, "pause")
	runtimeUISend(t, d, command)
	runtimeUIAck(t, d, 4, "applied")
	runtimeUISend(t, d, command)
	runtimeUIAck(t, d, 4, "applied")
	paused = runtimeUIFrame(t, d, "paused", 4, 3)
	oldSession := d.logicalSession
	runtimeUISend(t, d, runtimeUICommandFor(t, paused, 5, "restart"))
	runtimeUIAck(t, d, 5, "transition")
	playing = runtimeUIFrame(t, d, "playing", 0, 1)
	if oldSession == d.logicalSession || string(frameLogicValues(t, playing)["game:coins"]) != "1" || !d.held.Paused {
		t.Fatal("restart failed to reset globals or preserve focus suspension")
	}
	// An old renderer event cannot take sequence 1 from the fresh engine.
	runtimeUISend(t, d, command)
	runtimeUISend(t, d, runtimeUICommandFor(t, playing, 1, "returnToTitle"))
	runtimeUIAck(t, d, 1, "transition")
	title = runtimeUIFrame(t, d, "title", 0, 1)
	if string(title["playTime"]) != "0" || string(frameLogicValues(t, title)["game:coins"]) != "0" || !bytes.Equal(before, gameUITestJSON(t, d.project)) {
		t.Fatal("return to title advanced or modified authoring state")
	}
}

func TestRuntimeUIStartCarriesPublicPrimitiveAndStringListValues(t *testing.T) {
	p := runtimeUITestProject(t)
	other := p.Levels[0]
	other.ID = "b"
	p.Levels = append(p.Levels, other)
	p.Version = 13
	p.UI.Version = gameUIStringListVersion
	listType := LogicTypeDescriptor{Version: logicTypeSchemaVersion, Root: LogicValueType{Kind: "array", Items: &LogicValueType{Kind: "string"}}}
	for i := range p.Levels {
		p.Levels[i].Scene.Version = 12
		p.Levels[i].Scene.Logic.Version = 8
		p.Levels[i].Scene.Logic.Variables = append(p.Levels[i].Scene.Logic.Variables,
			LogicVariable{ID: "questLog", Name: "퀘스트 일지", Scope: "game", Type: "array", TypeSchema: &listType, Initial: json.RawMessage(`[]`)})
	}
	for i := range p.UI.Screens[0].Nodes {
		if p.UI.Screens[0].Nodes[i].Type == "text" {
			p.UI.Screens[0].Nodes[i].Bindings = &GameUIBindings{Text: &GameUIBinding{Variable: "game:questLog", Type: "stringList", Fallback: json.RawMessage(`[]`)}}
			break
		}
	}
	p.Levels[1].Scene.Logic = &GameplayLogic{Version: 8, Variables: []LogicVariable{
		{ID: "other", Name: "other", Scope: "game", Type: "string", Initial: json.RawMessage(`"initial"`)},
		{ID: "target", Name: "target", Scope: "game", Type: "actor", Initial: json.RawMessage(`null`)},
		{ID: "enum", Name: "enum", Scope: "game", Type: "string", Initial: json.RawMessage(`"first"`), Options: []string{"first", "second"}},
		{ID: "questLog", Name: "퀘스트 일지", Scope: "game", Type: "array", TypeSchema: &listType, Initial: json.RawMessage(`[]`)},
	}, Rules: []LogicRule{}, Signals: []LogicSignal{}, Functions: []LogicFunction{}}
	p.Levels[1].Scene.Version = 12
	d := desktop{project: p, playLevel: "a", gameState: map[string]json.RawMessage{"game:other": json.RawMessage(`"carried"`), "game:target": json.RawMessage(`null`), "game:enum": json.RawMessage(`"second"`), "game:questLog": json.RawMessage(`["열쇠를 찾으세요"]`)}}
	start, err := d.runtimeUIStart()
	if err != nil {
		t.Fatal(err)
	}
	if len(start.GameState) != 2 || string(start.GameState["game:other"]) != `"carried"` || string(start.GameState["game:questLog"]) != `["열쇠를 찾으세요"]` || start.ImageSizes["logo"].Width != 2 {
		t.Fatal("UI lost shared values from another level or PNG metadata", start)
	}
	d.gameState["game:other"][1] = 'x'
	if string(start.GameState["game:other"]) != `"carried"` {
		t.Fatal("start aliased caller values")
	}
	visit := desktopRuntimeVisit{ui: start}
	for _, bad := range []*enginewire.GameUIViewport{nil, {Width: 1, Height: 1, Revision: 2}, {Width: 0, Height: 1, Revision: 1}} {
		if err := visit.acceptUIViewport(bad); err == nil {
			t.Fatal("invalid native viewport accepted")
		}
	}
	if err := visit.acceptUIViewport(&enginewire.GameUIViewport{Width: 800.5, Height: 600, Revision: 1}); err != nil {
		t.Fatal(err)
	}
	if start.Viewport.Width != 800.5 {
		t.Fatal("drawable dimensions not installed")
	}
}

func runtimeUIActivate(t *testing.T, frame map[string]json.RawMessage, seq int64, screenID string) fields {
	t.Helper()
	var value struct {
		Projections []struct {
			ScreenID string
			Nodes    []struct {
				ID, Type string
				Rect     []float64
			}
		}
	}
	if err := json.Unmarshal(frame["ui"], &value); err != nil {
		t.Fatal(err)
	}
	for _, screen := range value.Projections {
		if screen.ScreenID != screenID {
			continue
		}
		for _, node := range screen.Nodes {
			if node.Type != "button" {
				continue
			}
			command := runtimeUICommandFor(t, frame, seq, "")
			delete(command, "intent")
			command["kind"], command["screenId"], command["nodeId"] = "activate", screenID, node.ID
			command["x"], command["y"] = node.Rect[0]+1, node.Rect[1]+1
			return command
		}
	}
	t.Fatal("expected projected button")
	return nil
}

func TestRuntimeUIRealHostPortalACKBeforeRetirementAndPausedReturn(t *testing.T) {
	p := runtimeUITestProject(t)
	other := p.Levels[0]
	other.ID = "b"
	other.Scene.Logic = &GameplayLogic{Version: 1, Variables: append([]LogicVariable{}, p.Levels[0].Scene.Logic.Variables...), Rules: []LogicRule{}}
	p.Levels = append(p.Levels, other)
	a := &p.UI.Screens[0]
	a.Levels = []string{"a"}
	uiActionButton(t, a).OnClick.Actions = []LogicAction{{Type: "add", Variable: "game:coins", Value: json.RawMessage(`10`)}, {Type: "portal", LevelID: "b"}, {Type: "add", Variable: "game:coins", Value: json.RawMessage(`100`)}}
	var hud GameUIScreen
	_ = json.Unmarshal(gameUITestJSON(t, a), &hud)
	hud.ID, hud.Role, hud.Modal, hud.Levels = "return", "hud", false, []string{"b"}
	uiActionButton(t, &hud).OnClick.Actions = []LogicAction{{Type: "portal", LevelID: "a"}}
	p.UI.Screens = append(p.UI.Screens, hud)
	d := authoringRuntimeDesktop(t, p)
	d.logicalSession, d.playOrigin = "ui-portal", "a"
	if err := d.enterLevel("a", nil); err != nil {
		t.Fatal(err)
	}
	first := runtimeUIFrame(t, d, "title", 0, 1)
	runtimeUISend(t, d, runtimeUIActivate(t, first, 1, "title"))
	runtimeUIAck(t, d, 1, "transition")
	if d.playLevel != "a" {
		t.Fatal("portal retired before reliable ACK dispatch")
	}
	second := runtimeUIFrame(t, d, "playing", 0, 1)
	if d.playLevel != "b" || len(d.visits["a"]) == 0 || string(frameLogicValues(t, second)["game:coins"]) != "10" {
		t.Fatal("UI portal lost carried state, or executed trailing action")
	}
	runtimeUISend(t, d, runtimeUICommandFor(t, second, 1, "pause"))
	runtimeUIAck(t, d, 1, "applied")
	paused := runtimeUIFrame(t, d, "paused", 1, 1)
	runtimeUISend(t, d, runtimeUIActivate(t, paused, 2, "return"))
	runtimeUIAck(t, d, 2, "transition")
	if d.playLevel != "b" {
		t.Fatal("return retired before ACK")
	}
	returned := runtimeUIFrame(t, d, "paused", 0, 1)
	if d.playLevel != "a" || string(frameLogicValues(t, returned)["game:coins"]) != "11" || len(d.visits["b"]) == 0 {
		t.Fatal("paused return lost visit state or deferred first start", string(returned["logic"]))
	}
}

func TestRuntimeUIRealHostResizeBeforePrepared(t *testing.T) {
	d := authoringRuntimeDesktop(t, runtimeUITestProject(t))
	d.logicalSession, d.playOrigin = "ui-pending-resize", "a"
	if err := d.enterLevel("a", nil); err != nil {
		t.Fatal(err)
	}
	deadline := time.NewTimer(30 * time.Second)
	defer deadline.Stop()
	for {
		select {
		case <-deadline.C:
			t.Fatal("no real mesh preparation result")
		case result := <-d.results:
			if result.err != nil {
				t.Fatal(result.err)
			}
			d.finish(result)
			if result.kind != "runtimeMesh" {
				continue
			}
			v := d.runtimeVisit
			if v == nil || v.ackDeadline.IsZero() || d.run != "" {
				t.Fatal("expected pending native resource ACK")
			}
			resize := func(revision uint64, width float64) error {
				return d.receiveRuntimeUI(gameUITestJSON(t, fields{"type": "runtimeUIViewport", "visitEpoch": v.epoch, "resourceRevision": v.revision, "viewportRevision": revision, "width": width, "height": 600, "ipc": fields{"session": "test", "seq": 1}}), "runtimeUIViewport")
			}
			if err := resize(2, 800); err != nil {
				t.Fatal(err)
			}
			if err := resize(3, 900); err != nil {
				t.Fatal(err)
			}
			if err := resize(3, 900); err != nil {
				t.Fatal("same resize retry", err)
			}
			stale := fields{"type": "runtimeUIViewport", "visitEpoch": "old-visit", "resourceRevision": v.revision, "viewportRevision": 99, "width": 777, "height": 600, "ipc": fields{"session": "test", "seq": 1}}
			if err := d.receiveRuntimeUI(gameUITestJSON(t, stale), "runtimeUIViewport"); err != nil {
				t.Fatal("stale native resize should be ignored", err)
			}
			if err := resize(2, 800); err == nil {
				t.Fatal("pending viewport regression accepted")
			}
			if err := resize(3, 901); err == nil {
				t.Fatal("changed same viewport accepted")
			}
			if v.pendingUIViewport == nil || v.pendingUIViewport.ViewportRevision != 3 {
				t.Fatal("pending resize lost")
			}
			if err := d.runtimePrepared(desktopInput{VisitEpoch: v.epoch, ResourceRevision: v.revision, OK: true, UIViewport: &enginewire.GameUIViewport{Width: 1280, Height: 720, Revision: 1}}); err != nil {
				t.Fatal(err)
			}
			frame := runtimeUIFrame(t, d, "title", 0, 3)
			var ui struct {
				Projections []struct{ Width, Height float64 }
			}
			if err := json.Unmarshal(frame["ui"], &ui); err != nil {
				t.Fatal(err)
			}
			if len(ui.Projections) == 0 || ui.Projections[0].Width != 900 || ui.Projections[0].Height != 600 || v.pendingUIViewport != nil {
				t.Fatal("initial ACK stranded actual renderer at viewport1", string(frame["ui"]))
			}
			return
		}
	}
}
