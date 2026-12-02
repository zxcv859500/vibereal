package studioapp

import (
	"bytes"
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

func TestRuntimeUIStartCarriesOnlyPublicPrimitiveGameValues(t *testing.T) {
	p := runtimeUITestProject(t)
	other := p.Levels[0]
	other.ID = "b"
	p.Levels = append(p.Levels, other)
	p.Levels[1].Scene.Logic = &GameplayLogic{Version: 7, Variables: []LogicVariable{
		{ID: "other", Name: "other", Scope: "game", Type: "string", Initial: json.RawMessage(`"initial"`)},
		{ID: "target", Name: "target", Scope: "game", Type: "actor", Initial: json.RawMessage(`null`)},
		{ID: "enum", Name: "enum", Scope: "game", Type: "string", Initial: json.RawMessage(`"first"`), Options: []string{"first", "second"}},
	}, Rules: []LogicRule{}, Signals: []LogicSignal{}, Functions: []LogicFunction{}}
	d := desktop{project: p, playLevel: "a", gameState: map[string]json.RawMessage{"game:other": json.RawMessage(`"carried"`), "game:target": json.RawMessage(`null`), "game:enum": json.RawMessage(`"second"`)}}
	start, err := d.runtimeUIStart()
	if err != nil {
		t.Fatal(err)
	}
	if len(start.GameState) != 1 || string(start.GameState["game:other"]) != `"carried"` || start.ImageSizes["logo"].Width != 2 {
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
