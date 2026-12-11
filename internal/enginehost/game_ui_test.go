package enginehost

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"testing"
	"time"

	"vibereal.studio/editor/internal/enginewire"
)

func hostUIFixture(t *testing.T) enginewire.Start {
	t.Helper()
	raw, err := os.ReadFile("../enginechild/testdata/game_ui_start.json")
	if err != nil {
		t.Fatal(err)
	}
	start, err := enginewire.ValidateStart(raw)
	if err != nil {
		t.Fatal(err)
	}
	return start
}
func hostUIJSON(t *testing.T, value any) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
func hostUIPacket(t *testing.T, stream *Stream) enginewire.Packet {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	raw, err := stream.Next(ctx)
	if err != nil {
		t.Fatal(err)
	}
	packet, err := enginewire.ParsePacket(raw)
	if err != nil || packet.Type == "error" {
		t.Fatalf("UI stream %s: %v", raw, err)
	}
	return packet
}

func TestGameUIHostRealProcessOrderedReceiptsAndReplacement(t *testing.T) {
	h := lifecycleHost(t, "run")
	start := hostUIFixture(t)
	id, err := h.StartLifecycle(start.Scene, start.Colliders, start.ProjectFunctions, LifecycleOptions{Context: start.Lifecycle, VisitEpoch: start.VisitEpoch, ResourceRevision: start.ResourceRevision, UI: start.UI})
	if err != nil {
		t.Fatal(err)
	}
	stream, err := h.Subscribe(id)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	packet := hostUIPacket(t, stream)
	if packet.Type != "frame" {
		t.Fatal("initial frame", packet.Type)
	}
	var frame struct {
		UI struct {
			Frame, ViewportRevision uint64
			ProcessedSeq            int64
		}
		Logic struct{ Variables map[string]int }
	}
	if err := json.Unmarshal(packet.Frame, &frame); err != nil {
		t.Fatal(err)
	}
	if frame.Logic.Variables["level:n"] != 0 {
		t.Fatal("title world started")
	}
	command := map[string]any{"seq": 1, "visitEpoch": start.VisitEpoch, "resourceRevision": start.ResourceRevision, "frame": frame.UI.Frame, "viewportRevision": frame.UI.ViewportRevision, "kind": "activate", "screenId": "title", "nodeId": "button", "x": 5, "y": 5}
	if err := h.UICommand(id, hostUIJSON(t, command)); err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct {
		seq    int
		intent string
	}{{2, "pause"}, {3, "newGame"}} {
		c := map[string]any{"seq": item.seq, "visitEpoch": start.VisitEpoch, "resourceRevision": start.ResourceRevision, "frame": frame.UI.Frame, "viewportRevision": frame.UI.ViewportRevision, "kind": "intent", "intent": item.intent}
		if err := h.UICommand(id, hostUIJSON(t, c)); err != nil {
			t.Fatal(err)
		}
	}
	// A replacement before the queue is consumed must still see every receipt.
	replacement, err := h.Subscribe(id)
	if err != nil {
		t.Fatal(err)
	}
	defer replacement.Close()
	if _, err := stream.Next(t.Context()); !errors.Is(err, io.EOF) {
		t.Fatal("old reader survived", err)
	}
	acks := 0
	lastOutput := int64(0)
	for acks < 3 {
		packet = hostUIPacket(t, replacement)
		if packet.Seq <= lastOutput {
			t.Fatal("output reordered")
		}
		lastOutput = packet.Seq
		if packet.Type == "uiAck" {
			var ack struct {
				Seq            int
				Status, Reason string
			}
			_ = json.Unmarshal(packet.Ack, &ack)
			acks++
			if ack.Seq != acks {
				t.Fatal("receipt skipped", ack)
			}
			if acks == 1 && ack.Status != "applied" || acks == 2 && ack.Reason != "notPlaying" || acks == 3 && ack.Status != "transition" {
				t.Fatal(ack)
			}
		}
	}
	for {
		packet = hostUIPacket(t, replacement)
		if packet.Type == "frame" {
			_ = json.Unmarshal(packet.Frame, &frame)
			if frame.UI.ProcessedSeq == 3 {
				break
			}
		}
	}
	if frame.Logic.Variables["level:n"] != 1 {
		t.Fatal("UI action not exactly once")
	}
	// Owned startup data was already consumed; caller mutation cannot affect it.
	start.UI.GameState["game:coins"] = json.RawMessage(`false`)
	viewport := enginewire.UIViewport{Version: enginewire.Version, Type: "uiViewport", VisitEpoch: start.VisitEpoch, ResourceRevision: start.ResourceRevision, ViewportRevision: 2, Width: 120.5, Height: 80.25}
	if err := h.UIViewport(id, viewport); err != nil {
		t.Fatal(err)
	}
	for {
		packet = hostUIPacket(t, replacement)
		if packet.Type == "frame" {
			_ = json.Unmarshal(packet.Frame, &frame)
			if frame.UI.ViewportRevision == 2 {
				break
			}
		}
	}
	h.Stop(id)
}

func TestGameUIHostStreamReceiptsAfterDeliveredFrame(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	s := &session{ctx: ctx, cancel: cancel, seq: 3, latestSeq: 1, latest: []byte("frame1"), receipts: []reliablePacket{{2, []byte("ack2")}, {3, []byte("ack3")}}}
	stream := &Stream{session: s, sub: s.attach(), closed: make(chan struct{})}
	defer stream.Close()
	for _, want := range []string{"frame1", "ack2", "ack3"} {
		raw, err := stream.Next(t.Context())
		if err != nil || string(raw) != want {
			t.Fatal("barrier", string(raw), err, want)
		}
	}
	s.mu.Lock()
	s.seq = 5
	s.latestSeq = 5
	s.latest = []byte("frame5")
	s.receipts = append(s.receipts, reliablePacket{4, []byte("ack4")})
	notify(s.stream.ready)
	s.mu.Unlock()
	for _, want := range []string{"ack4", "frame5"} {
		raw, err := stream.Next(t.Context())
		if err != nil || string(raw) != want {
			t.Fatal("coalesced barrier", string(raw), err, want)
		}
	}
}

func TestGameUIHostFIFOCoalescingAndOverflow(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	s := &session{ctx: ctx, cancel: cancel}
	inputSequence := int64(0)
	for _, kind := range []string{"input", "input", "uiViewport", "uiViewport", "uiCommand", "input", "uiCommand"} {
		raw := []byte(kind)
		if kind == "input" {
			inputSequence++
			value := enginewire.Input{Version: enginewire.Version, Type: "input", InputState: enginewire.InputState{Seq: inputSequence, Keys: []string{}, Jump: 0, Interact: 0}}
			raw, _ = json.Marshal(value)
		}
		if err := s.enqueueInputLocked(kind, raw); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{"input", "uiViewport", "uiCommand", "input", "uiCommand"}
	if len(s.inputs) != len(want) {
		t.Fatal("adjacent state not coalesced")
	}
	for i, item := range s.inputs {
		if item.kind != want[i] {
			t.Fatal("command barrier lost")
		}
	}
	debugSession := &session{ctx: ctx, cancel: cancel}
	debug := enginewire.Input{Version: enginewire.Version, Type: "input", InputState: enginewire.InputState{Seq: 1, Keys: []string{}, Debugger: &enginewire.DebuggerCommand{Sequence: 1, Command: "step", Breakpoints: []string{}}}}
	plain := enginewire.Input{Version: enginewire.Version, Type: "input", InputState: enginewire.InputState{Seq: 2, Keys: []string{}}}
	debugRaw, _ := json.Marshal(debug)
	plainRaw, _ := json.Marshal(plain)
	if err := debugSession.enqueueInputLocked("input", debugRaw); err != nil {
		t.Fatal(err)
	}
	if err := debugSession.enqueueInputLocked("input", plainRaw); err != nil || len(debugSession.inputs) != 2 {
		t.Fatal("debugger command barrier coalesced", len(debugSession.inputs), err)
	}
	for len(s.inputs) < maxInputQueue {
		if err := s.enqueueInputLocked("uiCommand", []byte("x")); err != nil {
			t.Fatal(err)
		}
	}
	if s.enqueueInputLocked("uiCommand", []byte("x")) == nil || !s.finished {
		t.Fatal("overflow not terminal")
	}
}
