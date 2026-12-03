package enginechild

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
	"testing"
	"time"

	"vibereal.studio/editor/internal/enginewire"
)

type uiPipeTest struct {
	t         *testing.T
	send      *io.PipeWriter
	lines     chan []byte
	validator *enginewire.FrameValidator
}

func gameUIStartFixture(t *testing.T) enginewire.Start {
	t.Helper()
	raw, err := os.ReadFile("testdata/game_ui_start.json")
	if err != nil {
		t.Fatal(err)
	}
	start, err := enginewire.ValidateStart(raw)
	if err != nil {
		t.Fatal(err)
	}
	return start
}
func startUIPipe(t *testing.T, start enginewire.Start) *uiPipeTest {
	t.Helper()
	in, send := io.Pipe()
	receive, out := io.Pipe()
	done := make(chan error, 1)
	stop := make(chan struct{})
	validator, err := enginewire.NewFrameValidator(start)
	if err != nil {
		t.Fatal(err)
	}
	p := &uiPipeTest{t, send, make(chan []byte, 128), validator}
	go func() { done <- Run(os.DirFS("../../web"), in, out); _ = out.Close() }()
	go func() {
		defer close(p.lines)
		r := bufio.NewReader(receive)
		for {
			line, err := enginewire.ReadLine(r, enginewire.MaxRuntimePacketBytes)
			if err != nil {
				return
			}
			select {
			case p.lines <- line:
			case <-stop:
				return
			}
		}
	}()
	t.Cleanup(func() {
		close(stop)
		_ = send.Close()
		_ = receive.Close()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("UI child did not stop")
		}
	})
	if err := enginewire.Write(send, start, enginewire.MaxStartWithHistoryBytes); err != nil {
		t.Fatal(err)
	}
	if err := enginewire.ValidateReady(p.line()); err != nil {
		t.Fatal("ready", err)
	}
	return p
}
func (p *uiPipeTest) line() []byte {
	p.t.Helper()
	select {
	case line, ok := <-p.lines:
		if !ok {
			p.t.Fatal("closed UI child")
		}
		return line
	case <-time.After(30 * time.Second):
		p.t.Fatal("UI output timeout")
	}
	return nil
}
func (p *uiPipeTest) packet() enginewire.Packet {
	p.t.Helper()
	raw := p.line()
	packet, err := enginewire.ParsePacket(raw)
	if err != nil || packet.Type == "error" {
		p.t.Fatalf("packet %s: %v", raw, err)
	}
	if packet.Type == "frame" {
		err = p.validator.Validate(packet.Frame)
	} else {
		err = p.validator.ValidateUIAck(packet.Ack)
	}
	if err != nil {
		p.t.Fatalf("receiver rejected %s: %v", raw, err)
	}
	return packet
}
func (p *uiPipeTest) command(c map[string]any) {
	p.t.Helper()
	raw := lifecycleJSON(p.t, c)
	if err := p.validator.RegisterUICommand(raw); err != nil {
		p.t.Fatal(err)
	}
	if err := enginewire.Write(p.send, enginewire.UICommand{Version: Version, Type: "uiCommand", Command: raw}, enginewire.MaxInputBytes); err != nil {
		p.t.Fatal(err)
	}
}
func (p *uiPipeTest) ack() map[string]any {
	p.t.Helper()
	for {
		packet := p.packet()
		if packet.Type == "uiAck" {
			return lifecycleDocument(p.t, packet.Ack)
		}
	}
}
func (p *uiPipeTest) frame() map[string]any {
	p.t.Helper()
	for {
		packet := p.packet()
		if packet.Type == "frame" {
			return lifecycleDocument(p.t, packet.Frame)
		}
	}
}
func uiPipeCommand(start enginewire.Start, frame map[string]any, seq int64, kind, value string) map[string]any {
	ui := frame["ui"].(map[string]any)
	c := map[string]any{"seq": seq, "visitEpoch": start.VisitEpoch, "resourceRevision": start.ResourceRevision, "frame": ui["frame"], "viewportRevision": ui["viewportRevision"], "kind": kind}
	if kind == "intent" {
		c["intent"] = value
	} else {
		c["screenId"] = value
		c["nodeId"] = "button"
		c["x"] = 5
		c["y"] = 5
	}
	return c
}
func uiFrameValue(frame map[string]any) float64 {
	return frame["logic"].(map[string]any)["variables"].(map[string]any)["level:n"].(float64)
}

func TestGameUIRealPipeTitleActionsResizeRetryAndTransition(t *testing.T) {
	start := gameUIStartFixture(t)
	p := startUIPipe(t, start)
	frame := p.frame()
	if frame["playTime"].(float64) != 0 || uiFrameValue(frame) != 0 {
		t.Fatal("title world advanced")
	}
	ui := frame["ui"].(map[string]any)
	node := ui["projections"].([]any)[0].(map[string]any)["nodes"].([]any)[1].(map[string]any)
	if node["resolvedText"] != "42" {
		t.Fatal("carried game value", node)
	}
	command := uiPipeCommand(start, frame, 1, "activate", "title")
	p.command(command)
	if a := p.ack(); a["status"] != "applied" {
		t.Fatal(a)
	}
	frame = p.frame()
	if uiFrameValue(frame) != 1 || frame["playTime"].(float64) != 0 {
		t.Fatal("UI action or title freeze", frame)
	}
	p.command(command)
	if a := p.ack(); a["status"] != "applied" {
		t.Fatal(a)
	}
	frame = p.frame()
	if uiFrameValue(frame) != 1 {
		t.Fatal("duplicate applied")
	}
	viewport := enginewire.UIViewport{Version: Version, Type: "uiViewport", VisitEpoch: start.VisitEpoch, ResourceRevision: start.ResourceRevision, ViewportRevision: 2, Width: 150.5, Height: 100.25}
	if err := p.validator.RegisterUIViewport(viewport); err != nil {
		t.Fatal(err)
	}
	if err := enginewire.Write(p.send, viewport, enginewire.MaxInputBytes); err != nil {
		t.Fatal(err)
	}
	for {
		frame = p.frame()
		if frame["ui"].(map[string]any)["viewportRevision"].(float64) == 2 {
			break
		}
	}
	command["seq"] = 2
	p.command(command)
	if a := p.ack(); a["status"] != "rejected" || a["reason"] != "staleDisplay" {
		t.Fatal(a)
	}
	frame = p.frame()
	if uiFrameValue(frame) != 1 {
		t.Fatal("stale activation applied")
	}
	p.command(uiPipeCommand(start, frame, 3, "intent", "newGame"))
	if a := p.ack(); a["status"] != "transition" {
		t.Fatal(a)
	}
	frame = p.frame()
	if frame["ui"].(map[string]any)["transition"] == nil || uiFrameValue(frame) != 1 {
		t.Fatal("transition did not freeze visit")
	}
	p.command(uiPipeCommand(start, frame, 4, "intent", "pause"))
	if a := p.ack(); a["reason"] != "transitionPending" {
		t.Fatal(a)
	}
}

func TestGameUIRealPipePauseFreezesWorldAndResume(t *testing.T) {
	start := gameUIStartFixture(t)
	start.UI.Phase = "playing"
	p := startUIPipe(t, start)
	frame := p.frame()
	if uiFrameValue(frame) != 10 {
		t.Fatal("world start missing")
	}
	p.command(uiPipeCommand(start, frame, 1, "intent", "pause"))
	if a := p.ack(); a["phase"] != "paused" {
		t.Fatal(a)
	}
	frame = p.frame()
	frozen := frame["playTime"]
	for i := 0; i < 3; i++ {
		frame = p.frame()
		if frame["playTime"] != frozen {
			t.Fatal("paused world advanced")
		}
	}
	p.command(uiPipeCommand(start, frame, 2, "activate", "pause"))
	if a := p.ack(); a["status"] != "applied" {
		t.Fatal(a)
	}
	frame = p.frame()
	if uiFrameValue(frame) != 11 || frame["playTime"] != frozen {
		t.Fatal("paused action changed world clock")
	}
	p.command(uiPipeCommand(start, frame, 3, "intent", "resume"))
	if a := p.ack(); a["phase"] != "playing" {
		t.Fatal(a)
	}
	for i := 0; i < 5; i++ {
		frame = p.frame()
		if frame["playTime"].(float64) > frozen.(float64) {
			return
		}
	}
	t.Fatal("world did not resume")
}

func TestGameUIChildFIFOOnlyCoalescesAdjacentState(t *testing.T) {
	q := &runtimeInputQueue{ready: make(chan struct{}, 1)}
	for _, kind := range []string{"input", "input", "uiViewport", "uiViewport", "uiCommand", "input", "uiCommand"} {
		if err := q.push(kind, json.RawMessage(`{}`)); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{"input", "uiViewport", "uiCommand", "input", "uiCommand"}
	for _, kind := range want {
		item, ok := q.pop()
		if !ok || item.kind != kind {
			t.Fatal("FIFO order")
		}
	}
	for i := 0; i < 64; i++ {
		if err := q.push("uiCommand", json.RawMessage(`{}`)); err != nil {
			t.Fatal(err)
		}
	}
	if q.push("uiCommand", json.RawMessage(`{}`)) == nil {
		t.Fatal("queue overflow")
	}
}
