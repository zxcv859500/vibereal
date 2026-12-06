package enginewire

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func captureTestHistory(initial, next uint64, omitted any, entries ...any) map[string]any {
	if entries == nil {
		entries = []any{}
	}
	return map[string]any{"version": 1, "session": "game", "levelId": "room", "initialNextGeneration": initial,
		"nextGeneration": next, "complete": initial == 1 && omitted == nil, "omittedFromGeneration": omitted, "generations": entries}
}

func captureTestProgram(generation uint64) map[string]any {
	return map[string]any{"generation": generation, "kind": "program", "programId": "enemy"}
}

func captureTestRaw(generation uint64, count int) map[string]any {
	nodes := make([]any, count)
	for i := range nodes {
		node := map[string]any{"prototypeId": "plain"}
		if i > 0 {
			node["parentIndex"] = 0
		}
		nodes[i] = node
	}
	return map[string]any{"generation": generation, "kind": "raw", "nodes": nodes}
}

func captureTestPad(t *testing.T, raw []byte, size int) []byte {
	t.Helper()
	if len(raw) > size || len(raw) == 0 || raw[len(raw)-1] != '}' {
		t.Fatal("invalid padding fixture", len(raw), size)
	}
	result := append([]byte{}, raw[:len(raw)-1]...)
	result = append(result, bytes.Repeat([]byte(" "), size-len(raw))...)
	return append(result, '}')
}

func captureTestRequest(t *testing.T, v *FrameValidator) CaptureRequest {
	t.Helper()
	boundary, err := v.CaptureBoundary()
	if err != nil {
		t.Fatal(err)
	}
	return CaptureRequest{RequestID: "capture_one", Purpose: CapturePurpose, AfterInputSeq: 7, Boundary: boundary}
}

func captureTestResult(t *testing.T, request CaptureRequest, history any) CaptureResult {
	t.Helper()
	return CaptureResult{RequestID: request.RequestID, Purpose: request.Purpose, ProcessedInputSeq: request.AfterInputSeq,
		Boundary: request.Boundary, Status: "ok", Payload: &CapturePayload{History: registryJSON(t, history)}}
}

func captureTestLiveProgram(t *testing.T) (Start, *FrameValidator, *ActorRegistry, map[string]any) {
	t.Helper()
	start := programTestStart(t)
	v, err := NewFrameValidator(start)
	if err != nil {
		t.Fatal(err)
	}
	registry := programTestRegistry(t, v)
	frame := programTestFrame(t, registry)
	if err := v.Validate(registryJSON(t, frame)); err != nil {
		t.Fatal(err)
	}
	return start, v, registry, frame
}

func captureTestRestored(t *testing.T, start Start, registry *ActorRegistry, frame map[string]any, history any) Start {
	t.Helper()
	context := lifecycleTestMap(t, start.Lifecycle)
	context["visit"] = lifecycleTestVisit(t, registry)
	context["generationHistory"] = history
	start.Lifecycle = registryJSON(t, context)
	scene := lifecycleTestMap(t, start.Scene)
	visit := map[string]any{"hidden": []any{}, "remaining": nil}
	if logic, exists := frame["logic"]; exists {
		visit["logic"] = logic
	}
	scene["visit"] = visit
	start.Scene = registryJSON(t, scene)
	return start
}

func TestCaptureInputStrictBoundary(t *testing.T) {
	_, v, _, _ := captureTestLiveProgram(t)
	request := captureTestRequest(t, v)
	input := CaptureInput{Version: Version, Type: "capture", Request: request}
	raw := registryJSON(t, input)
	got, err := ParseCaptureInput(raw)
	if err != nil || !reflect.DeepEqual(got, request) {
		t.Fatal("capture round trip", got, err)
	}
	for _, scope := range []struct {
		name string
		keys []string
	}{
		{"envelope", []string{"version", "type", "request"}},
		{"request", []string{"requestId", "purpose", "afterInputSeq", "boundary"}},
		{"boundary", []string{"visitEpoch", "resourceRevision", "session", "levelId", "revision", "nextGeneration"}},
	} {
		for _, key := range append(scope.keys, "unknown") {
			for _, mode := range []string{"missing", "null"} {
				if key == "unknown" && mode == "missing" {
					continue
				}
				t.Run(scope.name+"/"+key+"/"+mode, func(t *testing.T) {
					m := lifecycleTestMap(t, input)
					fields := m
					if scope.name != "envelope" {
						fields = m["request"].(map[string]any)
					}
					if scope.name == "boundary" {
						fields = fields["boundary"].(map[string]any)
					}
					if mode == "missing" {
						delete(fields, key)
					} else {
						fields[key] = nil
					}
					if _, err := ParseCaptureInput(registryJSON(t, m)); err == nil {
						t.Fatal("accepted malformed capture input")
					}
				})
			}
		}
	}
	for name, mutate := range map[string]func(*CaptureInput){
		"old wire":             func(i *CaptureInput) { i.Version-- },
		"other packet":         func(i *CaptureInput) { i.Type = "input" },
		"checkpoint purpose":   func(i *CaptureInput) { i.Request.Purpose = "checkpoint" },
		"empty request ID":     func(i *CaptureInput) { i.Request.RequestID = "" },
		"negative barrier":     func(i *CaptureInput) { i.Request.AfterInputSeq = -1 },
		"unsafe barrier":       func(i *CaptureInput) { i.Request.AfterInputSeq = MaxSequence + 1 },
		"zero resource":        func(i *CaptureInput) { i.Request.Boundary.ResourceRevision = 0 },
		"zero next generation": func(i *CaptureInput) { i.Request.Boundary.NextGeneration = 0 },
		"unsafe revision":      func(i *CaptureInput) { i.Request.Boundary.Revision = ActorRegistryMaxSafeInteger + 1 },
	} {
		t.Run(name, func(t *testing.T) {
			bad := input
			mutate(&bad)
			if _, err := ParseCaptureInput(registryJSON(t, bad)); err == nil {
				t.Fatal("accepted invalid typed input")
			}
		})
	}
	for _, bad := range [][]byte{
		bytes.Replace(raw, []byte(`"afterInputSeq":7`), []byte(`"afterInputSeq":7.0`), 1),
		bytes.Replace(raw, []byte(`"afterInputSeq":7`), []byte(`"afterInputSeq":7e0`), 1),
		bytes.Replace(raw, []byte(`"session":"game"`), []byte(`"session":"game","\u0073ession":"game"`), 1),
		append(bytes.Clone(raw), []byte(` {}`)...),
	} {
		if _, err := ParseCaptureInput(bad); err == nil {
			t.Fatal("accepted ambiguous input", string(bad))
		}
	}
	if _, err := ParseCaptureInput(captureTestPad(t, raw, MaxInputBytes)); err != nil {
		t.Fatal("input at byte limit", err)
	}
	if _, err := ParseCaptureInput(captureTestPad(t, raw, MaxInputBytes+1)); err == nil {
		t.Fatal("oversized input")
	}
	for _, v := range []*FrameValidator{nil, {}} {
		if _, err := v.CaptureBoundary(); err == nil {
			t.Fatal("capture without lifecycle")
		}
	}
}

func TestWorldCheckpointCapturePurposeAndSidecarBounds(t *testing.T) {
	_, v, _, _ := captureTestLiveProgram(t)
	request := captureTestRequest(t, v)
	request.Purpose = WorldCheckpointPurpose
	request.IdentityLevels = json.RawMessage(`[]`)
	raw, err := json.Marshal(CaptureInput{Version: Version, Type: "capture", Request: request})
	if err != nil {
		t.Fatal(err)
	}
	got, err := ParseCaptureInput(raw)
	if err != nil || !reflect.DeepEqual(got, request) {
		t.Fatal("world checkpoint request round trip", got, err)
	}
	for name, mutate := range map[string]func(map[string]any){
		"missing sidecar": func(request map[string]any) { delete(request, "identityLevels") },
		"null sidecar":    func(request map[string]any) { request["identityLevels"] = nil },
		"object sidecar":  func(request map[string]any) { request["identityLevels"] = map[string]any{} },
	} {
		t.Run(name, func(t *testing.T) {
			value := lifecycleTestMap(t, CaptureInput{Version: Version, Type: "capture", Request: request})
			mutate(value["request"].(map[string]any))
			if _, err := ParseCaptureInput(registryJSON(t, value)); err == nil {
				t.Fatal("accepted malformed world identity sidecar")
			}
		})
	}
	oversizedRaw, err := json.Marshal(CaptureInput{Version: Version, Type: "capture", Request: request})
	if err != nil {
		t.Fatal(err)
	}
	oversizedSidecar := bytes.Replace(oversizedRaw, []byte(`"identityLevels":[]`), []byte(`"identityLevels":[`+strings.Repeat(" ", MaxCheckpointIdentityBytes)+`]`), 1)
	if bytes.Equal(oversizedSidecar, oversizedRaw) {
		t.Fatal("world identity fixture missing")
	}
	if _, err := ParseCaptureInput(oversizedSidecar); err == nil {
		t.Fatal("accepted oversized world identity sidecar")
	}
	request.Purpose = CapturePurpose
	if _, err := ParseCaptureInput(registryJSON(t, CaptureInput{Version: Version, Type: "capture", Request: request})); err == nil {
		t.Fatal("history-only capture accepted world identity sidecar")
	}
}

func TestWorldCheckpointResultStrictPacketUnion(t *testing.T) {
	_, v, _, _ := captureTestLiveProgram(t)
	request := captureTestRequest(t, v)
	request.Purpose = WorldCheckpointPurpose
	request.IdentityLevels = json.RawMessage(`[]`)
	checkpoint := "VIBE-WORLD-CHECKPOINT/1\n1:m\n1:i\n1:s\n1:p\n1:b\n0:\n"
	result := CaptureResult{RequestID: request.RequestID, Purpose: request.Purpose, ProcessedInputSeq: request.AfterInputSeq,
		Boundary: request.Boundary, Status: "ok", Payload: &CapturePayload{Checkpoint: checkpoint}}
	raw := registryJSON(t, result)
	parsed, err := ParseCaptureResult(raw)
	if err != nil || parsed.Payload == nil || parsed.Payload.Checkpoint != checkpoint || len(parsed.Payload.History) != 0 {
		t.Fatal("world checkpoint result round trip", parsed, err)
	}
	packet, err := json.Marshal(Packet{Version: Version, Type: "captureResult", Seq: 1, Result: raw})
	if err != nil {
		t.Fatal(err)
	}
	if parsed, err := ParsePacket(packet); err != nil || parsed.Type != "captureResult" {
		t.Fatal("world checkpoint result packet", parsed, err)
	}
	for name, mutate := range map[string]func(*CaptureResult){
		"bad magic":     func(r *CaptureResult) { r.Payload.Checkpoint = "other\n" + checkpoint },
		"non ASCII":     func(r *CaptureResult) { r.Payload.Checkpoint = checkpoint + "é" },
		"history union": func(r *CaptureResult) { r.Payload.History = json.RawMessage(`{}`) },
	} {
		t.Run(name, func(t *testing.T) {
			bad := result
			payload := *result.Payload
			bad.Payload = &payload
			mutate(&bad)
			if _, err := ParseCaptureResult(registryJSON(t, bad)); err == nil {
				t.Fatal("accepted malformed checkpoint result")
			}
		})
	}
}

func TestCheckpointBasisStrictAndProgramBound(t *testing.T) {
	start := programTestStart(t)
	start.CheckpointBasis = &CheckpointBasis{Version: 1, ContentHash: strings.Repeat("a", 64), CatalogHash: strings.Repeat("b", 64)}
	raw, err := Marshal(start, MaxStartWithHistoryBytes-1)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ValidateStart(raw)
	if err != nil || parsed.CheckpointBasis == nil || *parsed.CheckpointBasis != *start.CheckpointBasis {
		t.Fatal("valid program checkpoint basis", parsed.CheckpointBasis, err)
	}
	for name, mutate := range map[string]func(*Start){
		"uppercase hash":       func(s *Start) { s.CheckpointBasis.ContentHash = strings.Repeat("A", 64) },
		"wrong hash length":    func(s *Start) { s.CheckpointBasis.CatalogHash = strings.Repeat("c", 63) },
		"no program lifecycle": func(s *Start) { s.Lifecycle = json.RawMessage(`{"config":{},"prototypes":[]}`) },
	} {
		t.Run(name, func(t *testing.T) {
			bad := start
			basis := *start.CheckpointBasis
			bad.CheckpointBasis = &basis
			mutate(&bad)
			raw, err := json.Marshal(bad)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := ValidateStart(raw); err == nil {
				t.Fatal("accepted malformed checkpoint basis")
			}
		})
	}
}

func TestCaptureResultStrictUnionAndOwnership(t *testing.T) {
	_, v, _, _ := captureTestLiveProgram(t)
	request := captureTestRequest(t, v)
	result := captureTestResult(t, request, captureTestHistory(1, 2, nil, captureTestProgram(1)))
	raw := registryJSON(t, result)
	parsed, err := ParseCaptureResult(raw)
	if err != nil {
		t.Fatal(err)
	}
	owned := bytes.Clone(parsed.Payload.History)
	for i := range raw {
		raw[i] = ' '
	}
	if !bytes.Equal(owned, parsed.Payload.History) {
		t.Fatal("parsed history aliases input buffer")
	}
	for name, mutate := range map[string]func(map[string]any){
		"missing payload":    func(m map[string]any) { delete(m, "payload") },
		"null payload":       func(m map[string]any) { m["payload"] = nil },
		"null history":       func(m map[string]any) { m["payload"].(map[string]any)["history"] = nil },
		"second registry":    func(m map[string]any) { m["payload"].(map[string]any)["registry"] = map[string]any{} },
		"ok with error":      func(m map[string]any) { m["code"] = "bounds"; m["message"] = "too large" },
		"error with payload": func(m map[string]any) { m["status"] = "error"; m["code"] = "bounds"; m["message"] = "too large" },
		"unknown status":     func(m map[string]any) { m["status"] = "partial" },
		"wrong purpose":      func(m map[string]any) { m["purpose"] = "checkpoint" },
		"null boundary":      func(m map[string]any) { m["boundary"] = nil },
		"negative processed": func(m map[string]any) { m["processedInputSeq"] = -1 },
		"extra result":       func(m map[string]any) { m["unknown"] = true },
	} {
		t.Run(name, func(t *testing.T) {
			m := lifecycleTestMap(t, result)
			mutate(m)
			if _, err := ParseCaptureResult(registryJSON(t, m)); err == nil {
				t.Fatal("accepted invalid result union")
			}
		})
	}
	for _, code := range []string{"unsupported-source", "stale-boundary", "input-sequence", "capture-unavailable", "bounds"} {
		failure := CaptureResult{RequestID: request.RequestID, Purpose: request.Purpose, Boundary: request.Boundary, Status: "error", Code: code, Message: strings.Repeat("é", 256)}
		if err := v.ValidateCaptureResult(request, failure); err != nil {
			t.Fatal("bounded error may report actual sequence below barrier", code, err)
		}
		failure.Message += "x"
		if _, err := ParseCaptureResult(registryJSON(t, failure)); err == nil {
			t.Fatal("error message limit counts bytes")
		}
		failure.Message = ""
		if _, err := ParseCaptureResult(registryJSON(t, failure)); err == nil {
			t.Fatal("empty error message")
		}
	}
	badCode := CaptureResult{RequestID: request.RequestID, Purpose: request.Purpose, Boundary: request.Boundary, Status: "error", Code: "unknown", Message: "failed"}
	if _, err := ParseCaptureResult(registryJSON(t, badCode)); err == nil {
		t.Fatal("unknown semantic code")
	}
	// Typed callers must be bounded before json.Marshal compacts RawMessage.
	oversized := result
	oversized.Payload = &CapturePayload{History: captureTestPad(t, result.Payload.History, MaxGenerationHistoryBytes+1)}
	if err := v.ValidateCaptureResult(request, oversized); err == nil {
		t.Fatal("typed result compacted away oversized raw history")
	}
}

func TestCaptureResultBoundaryAndAtomicValidation(t *testing.T) {
	_, v, _, _ := captureTestLiveProgram(t)
	request := captureTestRequest(t, v)
	result := captureTestResult(t, request, captureTestHistory(1, 2, nil, captureTestProgram(1)))
	before := v.previous.Snapshot()
	if err := v.ValidateCaptureResult(request, result); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*CaptureResult){
		"request ID":               func(r *CaptureResult) { r.RequestID = "other" },
		"visit epoch":              func(r *CaptureResult) { r.Boundary.VisitEpoch = "next_visit" },
		"resource revision":        func(r *CaptureResult) { r.Boundary.ResourceRevision++ },
		"session":                  func(r *CaptureResult) { r.Boundary.Session = "other" },
		"level":                    func(r *CaptureResult) { r.Boundary.LevelID = "other" },
		"registry revision":        func(r *CaptureResult) { r.Boundary.Revision++ },
		"next generation":          func(r *CaptureResult) { r.Boundary.NextGeneration++ },
		"before barrier":           func(r *CaptureResult) { r.ProcessedInputSeq-- },
		"typed negative processed": func(r *CaptureResult) { r.ProcessedInputSeq = -1 },
		"typed wrong purpose":      func(r *CaptureResult) { r.Purpose = "checkpoint" },
		"typed no payload":         func(r *CaptureResult) { r.Payload = nil },
	} {
		t.Run(name, func(t *testing.T) {
			bad := result
			change(&bad)
			if err := v.ValidateCaptureResult(request, bad); err == nil {
				t.Fatal("accepted unrelated or malformed result")
			}
		})
	}
	stale := request
	stale.Boundary.Revision++
	staleResult := result
	staleResult.Boundary = stale.Boundary
	if err := v.ValidateCaptureResult(stale, staleResult); err == nil {
		t.Fatal("mutually matching stale request/result bypassed current boundary")
	}
	badRequest := request
	badRequest.Purpose = "checkpoint"
	if err := v.ValidateCaptureResult(badRequest, result); err == nil {
		t.Fatal("typed request bypassed input validation")
	}
	if !reflect.DeepEqual(before, v.previous.Snapshot()) {
		t.Fatal("capture validation changed accepted registry")
	}
	if err := v.ValidateCaptureResult(request, result); err != nil {
		t.Fatal("rejected results poisoned valid retry", err)
	}
}

func TestCapturePacketBudgetsRemainTypeSpecific(t *testing.T) {
	_, v, _, _ := captureTestLiveProgram(t)
	request := captureTestRequest(t, v)
	history := registryJSON(t, captureTestHistory(1, 2, nil, captureTestProgram(1)))
	result := captureTestResult(t, request, json.RawMessage(history))
	packet := registryJSON(t, Packet{Version: Version, Type: "captureResult", Seq: 1, Result: registryJSON(t, result)})
	fullHistory := captureTestPad(t, history, MaxGenerationHistoryBytes)
	packet = bytes.Replace(packet, history, fullHistory, 1)
	packet = captureTestPad(t, packet, MaxCapturePacketBytes-1)
	if _, err := ParsePacket(packet); err != nil {
		t.Fatal("capture packet at limit including LF", err)
	}
	if _, err := ParsePacket(captureTestPad(t, packet, MaxCapturePacketBytes)); err == nil {
		t.Fatal("capture packet forgot LF budget")
	}
	tooMuchHistory := bytes.Replace(packet, fullHistory, captureTestPad(t, history, MaxGenerationHistoryBytes+1), 1)
	if _, err := ParsePacket(tooMuchHistory); err == nil {
		t.Fatal("oversized history")
	}
	compactResult := registryJSON(t, result)
	atEnvelope := captureTestPad(t, compactResult, len(history)+MaxCaptureEnvelopeBytes)
	if _, err := ParseCaptureResult(atEnvelope); err != nil {
		t.Fatal("result envelope boundary", err)
	}
	if _, err := ParseCaptureResult(captureTestPad(t, atEnvelope, len(atEnvelope)+1)); err == nil {
		t.Fatal("envelope borrowed unused history budget")
	}
	for _, tc := range []struct {
		name   string
		packet Packet
		limit  int
	}{
		{"world frame", Packet{Version: Version, Type: "frame", Seq: 1, Frame: json.RawMessage(`{}`)}, MaxFrameBytes},
		{"UI frame", Packet{Version: Version, Type: "frame", Seq: 1, Frame: json.RawMessage(`{"ui":{}}`)}, MaxPacketBytes},
		{"UI receipt", Packet{Version: Version, Type: "uiAck", Seq: 1, Ack: registryJSON(t, wireUIAck(1, "applied", "title"))}, MaxUIAckBytes},
		{"error", Packet{Version: Version, Type: "error", Seq: MaxSequence + 1, Message: "failed"}, MaxFrameBytes},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := captureTestPad(t, registryJSON(t, tc.packet), tc.limit)
			if _, err := ParsePacket(raw); err != nil {
				t.Fatal("existing packet limit changed", err)
			}
			if _, err := ParsePacket(captureTestPad(t, raw, tc.limit+1)); err == nil {
				t.Fatal("ordinary packet borrowed capture allowance")
			}
		})
	}
	for _, change := range []func(map[string]any){
		func(m map[string]any) { m["seq"] = MaxSequence + 1 },
		func(m map[string]any) { m["frame"] = map[string]any{} },
		func(m map[string]any) { m["result"] = nil },
	} {
		m := lifecycleTestMap(t, Packet{Version: Version, Type: "captureResult", Seq: 1, Result: registryJSON(t, result)})
		change(m)
		if _, err := ParsePacket(registryJSON(t, m)); err == nil {
			t.Fatal("invalid capture packet union")
		}
	}
}

func TestVisitHistoryStrictShapeAndCounts(t *testing.T) {
	base := captureTestHistory(1, 2, nil, captureTestRaw(1, 2))
	if _, err := parseGenerationHistory(registryJSON(t, base)); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(map[string]any){
		"null complete":             func(h map[string]any) { h["complete"] = nil },
		"false complete":            func(h map[string]any) { h["complete"] = false },
		"future version":            func(h map[string]any) { h["version"] = 2 },
		"missing omission":          func(h map[string]any) { delete(h, "omittedFromGeneration") },
		"unknown field":             func(h map[string]any) { h["registry"] = map[string]any{} },
		"null entries":              func(h map[string]any) { h["generations"] = nil },
		"initial after next":        func(h map[string]any) { h["initialNextGeneration"] = 3 },
		"omission at next":          func(h map[string]any) { h["complete"] = false; h["omittedFromGeneration"] = 2 },
		"witness in omitted suffix": func(h map[string]any) { h["complete"] = false; h["omittedFromGeneration"] = 1 },
		"duplicate generation":      func(h map[string]any) { h["generations"] = []any{captureTestRaw(1, 1), captureTestRaw(1, 1)} },
		"unordered generation": func(h map[string]any) {
			h["nextGeneration"] = 3
			h["generations"] = []any{captureTestRaw(2, 1), captureTestRaw(1, 1)}
		},
		"mixed witness union": func(h map[string]any) { h["generations"].([]any)[0].(map[string]any)["programId"] = "enemy" },
		"empty raw tree":      func(h map[string]any) { h["generations"] = []any{captureTestRaw(1, 0)} },
		"root parent": func(h map[string]any) {
			h["generations"].([]any)[0].(map[string]any)["nodes"].([]any)[0].(map[string]any)["parentIndex"] = 1
		},
		"missing parent": func(h map[string]any) {
			delete(h["generations"].([]any)[0].(map[string]any)["nodes"].([]any)[1].(map[string]any), "parentIndex")
		},
		"self parent": func(h map[string]any) {
			h["generations"].([]any)[0].(map[string]any)["nodes"].([]any)[1].(map[string]any)["parentIndex"] = 1
		},
	} {
		t.Run(name, func(t *testing.T) {
			h := lifecycleTestMap(t, base)
			mutate(h)
			if _, err := parseGenerationHistory(registryJSON(t, h)); err == nil {
				t.Fatal("accepted malformed history")
			}
		})
	}
	cycle := captureTestRaw(1, 3)
	nodes := cycle["nodes"].([]any)
	nodes[1].(map[string]any)["parentIndex"], nodes[2].(map[string]any)["parentIndex"] = 2, 1
	if _, err := parseGenerationHistory(registryJSON(t, captureTestHistory(1, 2, nil, cycle))); err == nil {
		t.Fatal("accepted forward parent cycle")
	}
	for _, count := range []int{ActorRegistryMaxDepth, ActorRegistryMaxDepth + 1} {
		entry := captureTestRaw(1, count)
		for i := 1; i < count; i++ {
			entry["nodes"].([]any)[i].(map[string]any)["parentIndex"] = i - 1
		}
		_, err := parseGenerationHistory(registryJSON(t, captureTestHistory(1, 2, nil, entry)))
		if (err == nil) != (count == ActorRegistryMaxDepth) {
			t.Fatal("tree depth boundary", count, err)
		}
	}
	for _, tc := range []struct {
		name             string
		witnesses, nodes int
		wantOK           bool
	}{
		{"witness limit", MaxGenerationHistoryWitnesses, 0, true},
		{"witness overflow", MaxGenerationHistoryWitnesses + 1, 0, false},
		{"per tree limit", 1, ActorRegistryMaxActors, true},
		{"per tree overflow", 1, ActorRegistryMaxActors + 1, false},
		{"aggregate nodes limit", MaxGenerationHistoryRawNodes / ActorRegistryMaxActors, ActorRegistryMaxActors, true},
		{"aggregate nodes overflow", MaxGenerationHistoryRawNodes/ActorRegistryMaxActors + 1, ActorRegistryMaxActors, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			entries := make([]any, tc.witnesses)
			for i := range entries {
				if tc.nodes == 0 {
					entries[i] = captureTestProgram(uint64(i + 1))
				} else {
					entries[i] = captureTestRaw(uint64(i+1), tc.nodes)
				}
			}
			_, err := parseGenerationHistory(registryJSON(t, captureTestHistory(1, uint64(tc.witnesses+1), nil, entries...)))
			if (err == nil) != tc.wantOK {
				t.Fatal("history count boundary", err)
			}
		})
	}
}

func TestVisitHistoryCaptureAndRestoredStartShareSemantics(t *testing.T) {
	start, v, registry, frame := captureTestLiveProgram(t)
	request := captureTestRequest(t, v)
	for _, tc := range []struct {
		name    string
		history map[string]any
		wantOK  bool
	}{
		{"live program", captureTestHistory(1, 2, nil, captureTestProgram(1)), true},
		{"unknown prefix", captureTestHistory(2, 2, nil), true},
		{"omitted suffix", captureTestHistory(1, 2, uint64(1)), true},
		{"missing known witness", captureTestHistory(1, 2, nil), false},
		{"program disguised as raw", captureTestHistory(1, 2, nil, captureTestRaw(1, 2)), false},
		{"unknown program", captureTestHistory(1, 2, nil, map[string]any{"generation": 1, "kind": "program", "programId": "missing"}), false},
		{"wrong next generation", captureTestHistory(1, 3, nil, captureTestProgram(1), captureTestProgram(2)), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := v.ValidateCaptureResult(request, captureTestResult(t, request, tc.history)); (err == nil) != tc.wantOK {
				t.Fatal("capture semantic outcome", err)
			}
			restored := captureTestRestored(t, start, registry, frame, tc.history)
			if _, err := ValidateStart(registryJSON(t, restored)); (err == nil) != tc.wantOK {
				t.Fatal("restored start semantic outcome", err)
			}
			if _, err := NewFrameValidator(restored); (err == nil) != tc.wantOK {
				t.Fatal("typed restored start semantic outcome", err)
			}
		})
	}
	for _, field := range []string{"session", "levelId"} {
		history := captureTestHistory(1, 2, nil, captureTestProgram(1))
		history[field] = "foreign"
		if err := v.ValidateCaptureResult(request, captureTestResult(t, request, history)); err == nil {
			t.Fatal("foreign capture history", field)
		}
		if _, err := ValidateStart(registryJSON(t, captureTestRestored(t, start, registry, frame, history))); err == nil {
			t.Fatal("foreign restored history", field)
		}
	}
	context := lifecycleTestMap(t, start.Lifecycle)
	context["generationHistory"] = captureTestHistory(1, 1, nil)
	start.Lifecycle = registryJSON(t, context)
	if _, err := ValidateStart(registryJSON(t, start)); err == nil {
		t.Fatal("history accepted without restored visit")
	}
}

func TestVisitHistoryRawProvenanceAndDeletedGenerations(t *testing.T) {
	start := lifecycleTestStart(t)
	v, err := NewFrameValidator(start)
	if err != nil {
		t.Fatal(err)
	}
	registry := programTestRegistry(t, v)
	if err := v.Validate(registryJSON(t, lifecycleTestFrame(t, registry))); err != nil {
		t.Fatal(err)
	}
	request := captureTestRequest(t, v)
	for _, tc := range []struct {
		name   string
		entry  map[string]any
		wantOK bool
	}{
		{"raw tree", captureTestRaw(1, 2), true},
		{"incomplete live tree", captureTestRaw(1, 1), false},
		{"program without instance or catalog", captureTestProgram(1), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := v.ValidateCaptureResult(request, captureTestResult(t, request, captureTestHistory(1, 2, nil, tc.entry)))
			if (err == nil) != tc.wantOK {
				t.Fatal(err)
			}
		})
	}
	wrongPrototype := captureTestRaw(1, 2)
	wrongPrototype["nodes"].([]any)[1].(map[string]any)["prototypeId"] = "hero_proto"
	if err := v.ValidateCaptureResult(request, captureTestResult(t, request, captureTestHistory(1, 2, nil, wrongPrototype))); err == nil {
		t.Fatal("live actor prototype mismatch")
	}
	wrongPrototype["nodes"].([]any)[1].(map[string]any)["prototypeId"] = "absent"
	if err := v.ValidateCaptureResult(request, captureTestResult(t, request, captureTestHistory(1, 2, nil, wrongPrototype))); err == nil {
		t.Fatal("unknown raw prototype")
	}
	// Deleted allocations remain witnessed even though neither their actors nor
	// their private program instances appear in the current frame.
	programStart := programTestStart(t)
	deleted, err := NewFrameValidator(programStart)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := deleted.previous.Snapshot()
	snapshot.Revision, snapshot.NextGeneration = 1, 3
	deletedRegistry := registryParse(t, deleted.context, snapshot)
	deletedFrame := lifecycleTestFrame(t, deletedRegistry)
	deletedFrame["logic"] = programTestState()
	if err := deleted.Validate(registryJSON(t, deletedFrame)); err != nil {
		t.Fatal(err)
	}
	deletedRequest := captureTestRequest(t, deleted)
	mixed := captureTestHistory(1, 3, nil, captureTestProgram(1), captureTestRaw(2, 2))
	if err := deleted.ValidateCaptureResult(deletedRequest, captureTestResult(t, deletedRequest, mixed)); err != nil {
		t.Fatal("deleted mixed allocations", err)
	}
	if _, err := ValidateStart(registryJSON(t, captureTestRestored(t, programStart, deletedRegistry, deletedFrame, mixed))); err != nil {
		t.Fatal("deleted allocations on restore", err)
	}
	// No shape survives for the first omitted allocation; the final gap to it
	// must not be guessed from the preceding retained raw witness's node count.
	snapshot.Revision, snapshot.NextGeneration = 2, 5
	gapRegistry := registryParse(t, deleted.context, snapshot)
	gapFrame := lifecycleTestFrame(t, gapRegistry)
	gapFrame["logic"] = programTestState()
	if err := deleted.Validate(registryJSON(t, gapFrame)); err != nil {
		t.Fatal(err)
	}
	gapRequest := captureTestRequest(t, deleted)
	partial := captureTestHistory(1, 5, uint64(4), captureTestRaw(1, 1))
	if err := deleted.ValidateCaptureResult(gapRequest, captureTestResult(t, gapRequest, partial)); err != nil {
		t.Fatal("unknown omitted-allocation gap", err)
	}
	for _, history := range []map[string]any{
		captureTestHistory(1, 5, nil, captureTestRaw(1, 1)),
		captureTestHistory(1, 5, uint64(4), captureTestRaw(1, 1), captureTestRaw(3, 1)),
	} {
		if err := deleted.ValidateCaptureResult(gapRequest, captureTestResult(t, gapRequest, history)); err == nil {
			t.Fatal("unjustified known generation gap")
		}
	}
}

func TestVisitHistoryBudgetsDoNotExpandExistingBase(t *testing.T) {
	start, _, registry, frame := captureTestLiveProgram(t)
	history := registryJSON(t, captureTestHistory(1, 2, nil, captureTestProgram(1)))
	restored := captureTestRestored(t, start, registry, frame, json.RawMessage(history))
	context := lifecycleTestMap(t, restored.Lifecycle)
	delete(context, "generationHistory")
	base := captureTestPad(t, registryJSON(t, context), MaxLifecycleBytes)
	fullHistory := captureTestPad(t, history, MaxGenerationHistoryBytes)
	withHistory := append(bytes.Clone(base[:len(base)-1]), []byte(`,"generationHistory":`)...)
	withHistory = append(withHistory, fullHistory...)
	withHistory = append(withHistory, '}')
	if len(withHistory) != MaxLifecycleBytes+MaxGenerationHistoryBytes+21 {
		t.Fatal("fixture field overhead changed")
	}
	if err := ValidateLifecycleInputBudget(withHistory); err != nil {
		t.Fatal("separate exact base/history limits", err)
	}
	restored.Lifecycle = withHistory
	if _, err := NewFrameValidator(restored); err != nil {
		t.Fatal("typed start with raw history sidecar", err)
	}
	for name, raw := range map[string][]byte{
		"base overflow":                   captureTestPad(t, withHistory, len(withHistory)+1),
		"escaped key overhead":            bytes.Replace(withHistory, []byte(`"generationHistory"`), []byte(`"generation\u0048istory"`), 1),
		"history overflow":                bytes.Replace(withHistory, fullHistory, captureTestPad(t, history, MaxGenerationHistoryBytes+1), 1),
		"old context whitespace overflow": captureTestPad(t, base, MaxLifecycleBytes+1),
	} {
		t.Run(name, func(t *testing.T) {
			if err := ValidateLifecycleInputBudget(raw); err == nil {
				t.Fatal("raw base/history budget bypass")
			}
			bad := restored
			bad.Lifecycle = raw
			if _, err := NewFrameValidator(bad); err == nil {
				t.Fatal("typed caller canonicalized oversized lifecycle before checking")
			}
		})
	}
	// The outer world-start budget remains 8 MiB, independent of the history.
	compact := captureTestRestored(t, start, registry, frame, json.RawMessage(history))
	raw := registryJSON(t, compact)
	raw = bytes.Replace(raw, history, fullHistory, 1)
	atWorldLimit := captureTestPad(t, raw, MaxWorldStartBytes+len(fullHistory)+21)
	if _, err := ValidateStart(atWorldLimit); err != nil {
		t.Fatal("world base plus independent sidecar boundary", err)
	}
	if _, err := ValidateStart(captureTestPad(t, atWorldLimit, len(atWorldLimit)+1)); err == nil {
		t.Fatal("world base borrowed history capacity")
	}
	noHistory := compact
	noHistory.Lifecycle = registryJSON(t, context)
	if _, err := ValidateStart(captureTestPad(t, registryJSON(t, noHistory), MaxWorldStartBytes+1)); err == nil {
		t.Fatal("ordinary world start inherited capture allowance")
	}
}
