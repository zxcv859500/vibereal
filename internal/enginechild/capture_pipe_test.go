package enginechild

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"testing"
	"time"

	"vibereal.studio/editor/internal/enginewire"
)

// Keep both ends of the actual child pipe available. The older lifecycle helper
// cannot send a capture, and the UI helper treats every non-frame as a UI ACK.
type capturePipeTest struct {
	t         *testing.T
	send      *io.PipeWriter
	lines     chan []byte
	validator *enginewire.FrameValidator
	lastSeq   int64
}

func captureStartFixture(t *testing.T, name string) enginewire.Start {
	t.Helper()
	raw, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	var start enginewire.Start
	if err := json.Unmarshal(raw, &start); err != nil {
		t.Fatal(err)
	}
	start.Version = Version
	start, err = enginewire.ValidateStart(lifecycleJSON(t, start))
	if err != nil {
		t.Fatal(err)
	}
	return start
}

func startCapturePipe(t *testing.T, start enginewire.Start) *capturePipeTest {
	t.Helper()
	validator, err := enginewire.NewFrameValidator(start)
	if err != nil {
		t.Fatal(err)
	}
	in, send := io.Pipe()
	receive, out := io.Pipe()
	p := &capturePipeTest{t: t, send: send, lines: make(chan []byte, 128), validator: validator}
	done, stop := make(chan error, 1), make(chan struct{})
	go func() {
		done <- Run(os.DirFS("../../web"), in, out)
		_ = out.Close()
	}()
	go func() {
		defer close(p.lines)
		reader := bufio.NewReader(receive)
		for {
			line, err := enginewire.ReadLine(reader, enginewire.MaxRuntimePacketBytes)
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
			t.Error("capture child did not stop after EOF")
		}
	})
	if err := enginewire.Write(send, start, enginewire.MaxStartWithHistoryBytes); err != nil {
		t.Fatal(err)
	}
	deadline := time.NewTimer(30 * time.Second)
	defer deadline.Stop()
	if raw := p.line(deadline.C); enginewire.ValidateReady(raw) != nil {
		t.Fatalf("expected capture-capable ready, got %s", raw)
	}
	return p
}

func (p *capturePipeTest) line(deadline <-chan time.Time) []byte {
	p.t.Helper()
	select {
	case raw, ok := <-p.lines:
		if !ok {
			p.t.Fatal("capture child closed before expected output")
		}
		return raw
	case <-deadline:
		p.t.Fatal("capture child output deadline")
		return nil
	}
}

func (p *capturePipeTest) packet(deadline <-chan time.Time) enginewire.Packet {
	p.t.Helper()
	raw := p.line(deadline)
	packet, err := enginewire.ParsePacket(raw)
	if err != nil || packet.Seq <= p.lastSeq {
		p.t.Fatalf("invalid or unordered child packet %s: %v", raw, err)
	}
	p.lastSeq = packet.Seq
	switch packet.Type {
	case "frame":
		err = p.validator.Validate(packet.Frame)
	case "uiAck":
		err = p.validator.ValidateUIAck(packet.Ack)
	case "captureResult", "error":
	default:
		p.t.Fatalf("unexpected child packet %s", raw)
	}
	if err != nil {
		p.t.Fatalf("receiver rejected child packet %s: %v", raw, err)
	}
	return packet
}

func (p *capturePipeTest) frame(until func(map[string]any) bool) map[string]any {
	p.t.Helper()
	return p.frameWithin(10*time.Second, until)
}

func (p *capturePipeTest) frameWithin(limit time.Duration, until func(map[string]any) bool) map[string]any {
	p.t.Helper()
	deadline := time.NewTimer(limit)
	defer deadline.Stop()
	for {
		packet := p.packet(deadline.C)
		if packet.Type != "frame" {
			p.t.Fatalf("expected frame before capture request, got %+v", packet)
		}
		frame := lifecycleDocument(p.t, packet.Frame)
		if until == nil || until(frame) {
			return frame
		}
	}
}

func (p *capturePipeTest) request(id string, after int64) enginewire.CaptureRequest {
	p.t.Helper()
	boundary, err := p.validator.CaptureBoundary()
	if err != nil {
		p.t.Fatal(err)
	}
	return enginewire.CaptureRequest{RequestID: id, Purpose: "visit-history-v1", AfterInputSeq: after, Boundary: boundary}
}

func (p *capturePipeTest) write(value any) {
	p.t.Helper()
	if err := enginewire.Write(p.send, value, enginewire.MaxInputBytes); err != nil {
		p.t.Fatal(err)
	}
}

func (p *capturePipeTest) input(seq int64) {
	p.t.Helper()
	p.write(enginewire.Input{Version: Version, Type: "input", InputState: enginewire.InputState{Seq: seq, Keys: []string{}}})
}

func (p *capturePipeTest) capture(request enginewire.CaptureRequest) {
	p.t.Helper()
	p.write(enginewire.CaptureInput{Version: Version, Type: "capture", Request: request})
}

func (p *capturePipeTest) result(request enginewire.CaptureRequest) (enginewire.Packet, enginewire.CaptureResult) {
	p.t.Helper()
	return p.resultWithin(request, 5*time.Second)
}

func (p *capturePipeTest) resultWithin(request enginewire.CaptureRequest, limit time.Duration) (enginewire.Packet, enginewire.CaptureResult) {
	p.t.Helper()
	// A future input cutoff must produce an error without waiting for that input.
	// Frames do not extend this deadline, so a stalled capture cannot hide behind
	// the child's regular frame ticker.
	deadline := time.NewTimer(limit)
	defer deadline.Stop()
	for {
		packet := p.packet(deadline.C)
		if packet.Type == "frame" {
			continue
		}
		if packet.Type != "captureResult" {
			p.t.Fatalf("expected capture result, got %+v", packet)
		}
		result, err := enginewire.ParseCaptureResult(packet.Result)
		if err != nil || result.RequestID != request.RequestID || result.Purpose != request.Purpose || result.Boundary != request.Boundary {
			p.t.Fatalf("capture identity changed: %s (%v)", packet.Result, err)
		}
		if result.Status == "ok" {
			if err := p.validator.ValidateCaptureResult(request, result); err != nil {
				p.t.Fatal("receiver rejected captured history:", err)
			}
		} else if result.Status != "error" || result.Code == "" || result.Payload != nil {
			p.t.Fatalf("invalid semantic error: %s", packet.Result)
		}
		return packet, result
	}
}

func captureProgramHistory(t *testing.T, result enginewire.CaptureResult, count int) map[string]any {
	t.Helper()
	if result.Status != "ok" || result.Payload == nil {
		t.Fatalf("history capture failed: %+v", result)
	}
	history := lifecycleDocument(t, result.Payload.History)
	if history["complete"] != true || history["initialNextGeneration"] != float64(1) || history["nextGeneration"] != float64(count+1) || history["omittedFromGeneration"] != nil {
		t.Fatal("complete generation range changed:", history)
	}
	generations := history["generations"].([]any)
	if len(generations) != count {
		t.Fatal("generation history count:", history)
	}
	for i, value := range generations {
		entry := value.(map[string]any)
		if entry["generation"] != float64(i+1) || entry["kind"] != "program" || entry["programId"] != "enemy" {
			t.Fatal("deleted or live program provenance changed:", entry)
		}
	}
	return history
}

func TestCaptureChildOrderedInputsRetryAndSemanticRecovery(t *testing.T) {
	p := startCapturePipe(t, captureStartFixture(t, "lifecycle_programs_start.json"))
	p.frame(func(frame map[string]any) bool { return frame["portal"] != nil })
	p.input(1)
	first := p.request("first_capture", 1)
	p.capture(first)
	// This input is after the capture barrier even if both arrive before the VM
	// owner loop drains its input queue.
	p.input(2)
	packet, result := p.result(first)
	if result.ProcessedInputSeq != 1 {
		t.Fatal("input after capture barrier overtook it:", result.ProcessedInputSeq)
	}
	captureProgramHistory(t, result, 2)
	p.capture(first)
	retryPacket, retry := p.result(first)
	if retryPacket.Seq <= packet.Seq || !bytes.Equal(packet.Result, retryPacket.Result) || retry.ProcessedInputSeq != 1 {
		t.Fatal("exact retry did not preserve result body with a fresh output sequence")
	}
	stale := p.request("stale_capture", 2)
	stale.Boundary.Revision++
	p.capture(stale)
	_, rejected := p.result(stale)
	if rejected.Status != "error" || rejected.ProcessedInputSeq != 2 {
		t.Fatal("stale boundary did not produce a semantic error:", rejected)
	}
	future := p.request("future_cutoff", 3)
	p.capture(future)
	_, rejected = p.result(future)
	if rejected.Status != "error" || rejected.ProcessedInputSeq != 2 {
		t.Fatal("future cutoff waited or fabricated processed input:", rejected)
	}
	good := p.request("after_errors", 2)
	p.capture(good)
	_, result = p.result(good)
	if result.ProcessedInputSeq != 2 {
		t.Fatal("semantic capture error changed input processing:", result)
	}
	captureProgramHistory(t, result, 2)
}

func TestCaptureChildConflictingRetryIsFatal(t *testing.T) {
	p := startCapturePipe(t, captureStartFixture(t, "lifecycle_programs_start.json"))
	p.frame(func(frame map[string]any) bool { return frame["portal"] != nil })
	request := p.request("same_request_id", 0)
	p.capture(request)
	_, result := p.result(request)
	captureProgramHistory(t, result, 2)
	request.Boundary.NextGeneration++
	p.capture(request)
	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	for {
		packet := p.packet(deadline.C)
		if packet.Type == "frame" {
			continue
		}
		if packet.Type != "error" || packet.Message == "" {
			t.Fatalf("conflicting request ID was not fatal: %+v", packet)
		}
		break
	}
}

func TestCaptureChildUITitleAndPortalACKOrder(t *testing.T) {
	start := captureStartFixture(t, "game_ui_start.json")
	actions := []any{map[string]any{"type": "add", "variable": "level:n", "value": 1}, map[string]any{"type": "portal", "levelId": "next"}, map[string]any{"type": "add", "variable": "level:n", "value": 100}}
	context := lifecycleDocument(t, start.Lifecycle)
	behavior := context["behavior"].(map[string]any)
	behavior["uiActions"].(map[string]any)["entries"].([]any)[0].(map[string]any)["actions"] = actions
	start.Lifecycle = lifecycleJSON(t, context)
	ui := lifecycleDocument(t, start.UI.UI)
	ui["screens"].([]any)[0].(map[string]any)["nodes"].([]any)[1].(map[string]any)["onClick"].(map[string]any)["actions"] = actions
	start.UI.UI = lifecycleJSON(t, ui)
	p := startCapturePipe(t, start)
	frame := p.frame(nil)
	if uiFrameValue(frame) != 0 || frame["playTime"] != float64(0) {
		t.Fatal("title unexpectedly started world")
	}
	title := p.request("title_capture", 0)
	p.capture(title)
	_, result := p.result(title)
	if result.Status != "ok" || result.Payload == nil {
		t.Fatal("title capture failed:", result)
	}
	history := lifecycleDocument(t, result.Payload.History)
	if history["complete"] != true || history["nextGeneration"] != float64(1) || len(history["generations"].([]any)) != 0 {
		t.Fatal("title capture changed generation state:", history)
	}
	frame = p.frame(nil)
	if uiFrameValue(frame) != 0 || frame["playTime"] != float64(0) {
		t.Fatal("title capture ran a world start or advanced simulation time:", frame)
	}
	command := lifecycleJSON(t, uiPipeCommand(start, frame, 1, "activate", "title"))
	if err := p.validator.RegisterUICommand(command); err != nil {
		t.Fatal(err)
	}
	p.write(enginewire.UICommand{Version: Version, Type: "uiCommand", Command: command})
	deadline := time.NewTimer(10 * time.Second)
	defer deadline.Stop()
	var ackSeq, portalSeq int64
	for portalSeq == 0 {
		packet := p.packet(deadline.C)
		switch packet.Type {
		case "uiAck":
			ack := lifecycleDocument(t, packet.Ack)
			if ack["status"] != "transition" || ack["seq"] != float64(1) {
				t.Fatal("portal command acknowledgement:", ack)
			}
			ackSeq = packet.Seq
		case "frame":
			frame = lifecycleDocument(t, packet.Frame)
			if frame["portal"] != nil {
				portalSeq = packet.Seq
				if ackSeq == 0 || ackSeq >= portalSeq {
					t.Fatal("portal frame preceded its reliable UI ACK")
				}
			}
		default:
			t.Fatalf("unexpected portal output: %+v", packet)
		}
	}
	if uiFrameValue(frame) != 1 || frame["playTime"] != float64(0) {
		t.Fatal("title capture replayed start reward or portal trailing action:", frame)
	}
	p.input(1)
	portal := p.request("portal_capture", 1)
	p.capture(portal)
	packet, result := p.result(portal)
	if result.Status != "ok" || result.ProcessedInputSeq != 1 || packet.Seq <= portalSeq {
		t.Fatal("UI portal capture ordering or input barrier:", result)
	}
	frame = p.frame(nil)
	if uiFrameValue(frame) != 1 || frame["playTime"] != float64(0) || frame["portal"] == nil {
		t.Fatal("capture advanced or replayed the frozen title portal:", frame)
	}
}

func TestCaptureChildImportedHistoryRetainsDeletedGenerationAndAppends(t *testing.T) {
	start := captureStartFixture(t, "lifecycle_programs_start.json")
	context := lifecycleDocument(t, start.Lifecycle)
	logic := context["behavior"].(map[string]any)["logic"].(map[string]any)
	rules := logic["rules"].([]any)
	spawn := rules[0].(map[string]any)["actions"].([]any)[0]
	// The first visit portals at 0.1s. This same source rule can run only after
	// returning, when the existing visit policy starts a fresh timer phase.
	logic["rules"] = append(rules, map[string]any{"id": "later_spawn", "name": "later spawn", "event": map[string]any{"type": "timer", "seconds": 0.3}, "conditions": []any{}, "actions": []any{spawn}, "once": true})
	start.Lifecycle = lifecycleJSON(t, context)
	first := startCapturePipe(t, start)
	frame := first.frame(func(frame map[string]any) bool { return frame["portal"] != nil })
	request := first.request("before_return", 0)
	first.capture(request)
	_, result := first.result(request)
	captureProgramHistory(t, result, 2)
	visit := frame["visit"].(map[string]any)
	context["visit"] = visit["lifecycle"]
	context["generationHistory"] = json.RawMessage(result.Payload.History)
	start.Lifecycle = lifecycleJSON(t, context)
	scene := lifecycleDocument(t, start.Scene)
	scene["visit"] = map[string]any{"hidden": visit["hidden"], "remaining": visit["remaining"], "logic": visit["logic"]}
	start.Scene = lifecycleJSON(t, scene)
	start.VisitEpoch = "capture_return"
	start.ResourceRevision++
	second := startCapturePipe(t, start)
	var lastReturned map[string]any
	t.Cleanup(func() {
		if t.Failed() && lastReturned != nil {
			t.Logf("last return frame: playTime=%v portal=%v registry=%v logic=%v", lastReturned["playTime"], lastReturned["portal"], lastReturned["registry"], lastReturned["logic"])
		}
	})
	// The race-instrumented Goja/physics loop may need more than ten wall-clock
	// seconds to advance 0.3 simulation seconds. Keep the generation and timer
	// assertions exact, with a bounded wait only for this returning world.
	returned := second.frameWithin(30*time.Second, func(frame map[string]any) bool {
		lastReturned = frame
		return frame["registry"].(map[string]any)["nextGeneration"] == float64(4)
	})
	if returned["portal"] != nil {
		t.Fatal("return replayed the already completed initial portal")
	}
	request = second.request("after_return_spawn", 0)
	second.capture(request)
	// Unlike the first portal, this world is still running physics. A capture
	// must reach its owner-loop boundary before replying, including under -race.
	_, result = second.resultWithin(request, 30*time.Second)
	captureProgramHistory(t, result, 3)
	registry := returned["registry"].(map[string]any)
	for _, value := range registry["actors"].([]any) {
		if value.(map[string]any)["generation"] == float64(1) {
			t.Fatal("imported provenance resurrected a destroyed generation")
		}
	}
}
