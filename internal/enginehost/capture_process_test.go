package enginehost

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"
	"time"

	"vibereal.studio/editor/internal/enginewire"
)

func hostCaptureMap(t *testing.T, raw json.RawMessage) map[string]any {
	t.Helper()
	var value map[string]any
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	return value
}

func hostCaptureBoundary(t *testing.T, raw json.RawMessage) enginewire.CaptureBoundary {
	t.Helper()
	var frame struct {
		VisitEpoch       string `json:"visitEpoch"`
		ResourceRevision uint64 `json:"resourceRevision"`
		Registry         struct {
			Session        string `json:"session"`
			LevelID        string `json:"levelId"`
			Revision       uint64 `json:"revision"`
			NextGeneration uint64 `json:"nextGeneration"`
		} `json:"registry"`
	}
	if err := json.Unmarshal(raw, &frame); err != nil {
		t.Fatal(err)
	}
	return enginewire.CaptureBoundary{VisitEpoch: frame.VisitEpoch, ResourceRevision: frame.ResourceRevision,
		Session: frame.Registry.Session, LevelID: frame.Registry.LevelID, Revision: frame.Registry.Revision, NextGeneration: frame.Registry.NextGeneration}
}

func hostCaptureFrame(t *testing.T, ctx context.Context, stream *Stream, ready func(map[string]any) bool) (enginewire.Packet, map[string]any) {
	t.Helper()
	for {
		raw, err := stream.Next(ctx)
		if err != nil {
			t.Fatal(err)
		}
		p, err := enginewire.ParsePacket(raw)
		if err != nil || p.Type == "error" || p.Type == "captureResult" {
			t.Fatalf("display stream packet %s: %v", raw, err)
		}
		if p.Type != "frame" {
			continue
		}
		frame := hostCaptureMap(t, p.Frame)
		if ready == nil || ready(frame) {
			return p, frame
		}
	}
}

func hostCapturePrograms(t *testing.T, result enginewire.CaptureResult, count int) {
	t.Helper()
	if result.Status != "ok" || result.Payload == nil {
		t.Fatal("capture failed", result)
	}
	history := hostCaptureMap(t, result.Payload.History)
	if history["complete"] != true || history["initialNextGeneration"] != float64(1) || history["nextGeneration"] != float64(count+1) || history["omittedFromGeneration"] != nil {
		t.Fatal("incomplete or reset history", history)
	}
	rows := history["generations"].([]any)
	if len(rows) != count {
		t.Fatal("generation history lost deleted witnesses", history)
	}
	for i, row := range rows {
		entry := row.(map[string]any)
		if entry["kind"] != "program" || entry["programId"] != "enemy" || entry["generation"] != float64(i+1) {
			t.Fatal("program witness changed", entry)
		}
	}
}

func TestCaptureHostRealProcessHistoryReturnAndLaterSpawn(t *testing.T) {
	start, _ := privateProgramHostFixture(t)
	lifecycle := hostCaptureMap(t, start.Lifecycle)
	logic := lifecycle["behavior"].(map[string]any)["logic"].(map[string]any)
	rules := logic["rules"].([]any)
	spawn := rules[0].(map[string]any)["actions"].([]any)[0]
	logic["rules"] = append(rules, map[string]any{"id": "capture_later", "name": "capture later", "event": map[string]any{"type": "timer", "seconds": 0.3}, "conditions": []any{}, "actions": []any{spawn}, "once": true})
	start.Lifecycle = hostUIJSON(t, lifecycle)
	h := lifecycleHost(t, "run")
	id, stream := startLifecycle(t, h, start)
	// This full host/child history journey runs under the race detector in CI;
	// allow enough time for the first portal frame and both process starts.
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	packet, frame := hostCaptureFrame(t, ctx, stream, func(f map[string]any) bool { return f["portal"] != nil })
	if err := h.Input(id, Input{Seq: 7}); err != nil {
		t.Fatal(err)
	}
	result, err := h.Capture(ctx, id, enginewire.CapturePurpose, hostCaptureBoundary(t, packet.Frame))
	if err != nil || result.ProcessedInputSeq != 7 {
		t.Fatal("capture input barrier", result, err)
	}
	hostCapturePrograms(t, result, 2)
	if !h.Healthy(id) {
		t.Fatal("capture stopped healthy run")
	}
	// A new display subscriber receives a frame, never the large private result.
	replacement, err := h.Subscribe(id)
	if err != nil {
		t.Fatal(err)
	}
	defer replacement.Close()
	_, latest := hostCaptureFrame(t, ctx, replacement, nil)
	if latest["portal"] == nil {
		t.Fatal("capture resumed the ordinary frozen portal")
	}
	h.Stop(id)
	visit := frame["visit"].(map[string]any)
	lifecycle["visit"] = visit["lifecycle"]
	lifecycle["generationHistory"] = json.RawMessage(bytes.Clone(result.Payload.History))
	start.Lifecycle = hostUIJSON(t, lifecycle)
	scene := hostCaptureMap(t, start.Scene)
	scene["visit"] = map[string]any{"hidden": visit["hidden"], "remaining": visit["remaining"], "logic": visit["logic"]}
	start.Scene = hostUIJSON(t, scene)
	start.VisitEpoch = "host_capture_return"
	start.ResourceRevision++
	id, stream = startLifecycle(t, h, start)
	packet, frame = hostCaptureFrame(t, ctx, stream, func(f map[string]any) bool { return f["registry"].(map[string]any)["nextGeneration"] == float64(4) })
	if frame["portal"] != nil {
		t.Fatal("return replayed completed portal/start")
	}
	result, err = h.Capture(ctx, id, enginewire.CapturePurpose, hostCaptureBoundary(t, packet.Frame))
	if err != nil {
		t.Fatal(err)
	}
	hostCapturePrograms(t, result, 3)
	for _, actor := range frame["registry"].(map[string]any)["actors"].([]any) {
		if actor.(map[string]any)["generation"] == float64(1) {
			t.Fatal("history import resurrected deleted program")
		}
	}
	h.Stop(id)
}

func TestCaptureHostRealProcessUITitlePortalAndACKs(t *testing.T) {
	start := hostUIFixture(t)
	actions := []any{map[string]any{"type": "add", "variable": "level:n", "value": 1}, map[string]any{"type": "portal", "levelId": "next"}, map[string]any{"type": "add", "variable": "level:n", "value": 100}}
	lifecycle := hostCaptureMap(t, start.Lifecycle)
	lifecycle["behavior"].(map[string]any)["uiActions"].(map[string]any)["entries"].([]any)[0].(map[string]any)["actions"] = actions
	start.Lifecycle = hostUIJSON(t, lifecycle)
	ui := hostCaptureMap(t, start.UI.UI)
	ui["screens"].([]any)[0].(map[string]any)["nodes"].([]any)[1].(map[string]any)["onClick"].(map[string]any)["actions"] = actions
	start.UI.UI = hostUIJSON(t, ui)
	h := lifecycleHost(t, "run")
	id, err := h.StartLifecycle(start.Scene, start.Colliders, start.ProjectFunctions, LifecycleOptions{Context: start.Lifecycle, VisitEpoch: start.VisitEpoch, ResourceRevision: start.ResourceRevision, UI: start.UI})
	if err != nil {
		t.Fatal(err)
	}
	stream, err := h.Subscribe(id)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	packet, frame := hostCaptureFrame(t, ctx, stream, nil)
	result, err := h.Capture(ctx, id, enginewire.CapturePurpose, hostCaptureBoundary(t, packet.Frame))
	if err != nil || result.Status != "ok" {
		t.Fatal("title capture", err, result)
	}
	history := hostCaptureMap(t, result.Payload.History)
	if history["complete"] != true || history["nextGeneration"] != float64(1) || len(history["generations"].([]any)) != 0 {
		t.Fatal("title capture started simulation", history)
	}
	projection := frame["ui"].(map[string]any)
	command := hostUIJSON(t, map[string]any{"seq": 1, "visitEpoch": start.VisitEpoch, "resourceRevision": start.ResourceRevision, "frame": projection["frame"], "viewportRevision": projection["viewportRevision"], "kind": "activate", "screenId": "title", "nodeId": "button", "x": 5, "y": 5})
	if err := h.UICommand(id, command); err != nil {
		t.Fatal(err)
	}
	ackSeq := int64(0)
	for {
		raw, err := stream.Next(ctx)
		if err != nil {
			t.Fatal(err)
		}
		packet, err = enginewire.ParsePacket(raw)
		if err != nil || packet.Type == "error" || packet.Type == "captureResult" {
			t.Fatal("unexpected display packet", string(raw), err)
		}
		if packet.Type == "uiAck" {
			ack := hostCaptureMap(t, packet.Ack)
			if ack["seq"] != float64(1) || ack["status"] != "transition" {
				t.Fatal("portal ACK changed", ack)
			}
			ackSeq = packet.Seq
		}
		if packet.Type == "frame" {
			frame = hostCaptureMap(t, packet.Frame)
			if frame["portal"] != nil {
				break
			}
		}
	}
	if ackSeq == 0 || ackSeq >= packet.Seq {
		t.Fatal("capture disrupted reliable ACK/display order")
	}
	if frame["playTime"] != float64(0) || frame["logic"].(map[string]any)["variables"].(map[string]any)["level:n"] != float64(1) {
		t.Fatal("capture replayed start or trailing action", frame)
	}
	if err := h.Input(id, Input{Seq: 9}); err != nil {
		t.Fatal(err)
	}
	result, err = h.Capture(ctx, id, enginewire.CapturePurpose, hostCaptureBoundary(t, packet.Frame))
	if err != nil || result.Status != "ok" || result.ProcessedInputSeq != 9 {
		t.Fatal("UI capture barrier", err, result)
	}
	_, after := hostCaptureFrame(t, ctx, stream, nil)
	if after["portal"] == nil || after["playTime"] != float64(0) || after["logic"].(map[string]any)["variables"].(map[string]any)["level:n"] != float64(1) {
		t.Fatal("portal capture advanced title simulation")
	}
	h.Stop(id)
}
