package enginehost

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"vibereal.studio/editor/internal/enginewire"
)

// Transport unit fixtures retain a valid initial registry/catalog. Actual
// engine frames, generation histories and pipes are exercised separately.
func captureHostUnit(t *testing.T, ui bool) (*Host, *session, enginewire.Start, enginewire.CaptureBoundary) {
	t.Helper()
	start := lifecycleFixture(t)
	if ui {
		start = hostUIFixture(t)
	}
	frames, err := enginewire.NewFrameValidator(start)
	if err != nil {
		t.Fatal(err)
	}
	boundary, err := frames.CaptureBoundary()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	s := &session{id: "capture_run", ctx: ctx, cancel: cancel, ready: true, frames: frames, gameUI: ui,
		lastFrame: time.Now(), seq: 1, latestSeq: 1, latest: []byte("owned-frame"), inputReady: make(chan struct{}, 1)}
	h := New(Config{})
	h.runs[s.id] = s
	t.Cleanup(h.Close)
	return h, s, start, boundary
}

func registerHostCapture(t *testing.T, s *session, boundary enginewire.CaptureBoundary) *pendingCapture {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.registerCaptureLocked(enginewire.CapturePurpose, boundary)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func captureHostResult(t *testing.T, p *pendingCapture) enginewire.CaptureResult {
	t.Helper()
	r := p.record.request
	history := map[string]any{"version": 1, "session": r.Boundary.Session, "levelId": r.Boundary.LevelID,
		"initialNextGeneration": 1, "nextGeneration": r.Boundary.NextGeneration,
		"complete": true, "omittedFromGeneration": nil, "generations": []any{}}
	return enginewire.CaptureResult{RequestID: r.RequestID, Purpose: r.Purpose, ProcessedInputSeq: r.AfterInputSeq,
		Boundary: r.Boundary, Status: "ok", Payload: &enginewire.CapturePayload{History: hostUIJSON(t, history)}}
}

func captureHostPacket(t *testing.T, seq int64, result enginewire.CaptureResult) []byte {
	t.Helper()
	return hostUIJSON(t, enginewire.Packet{Version: wireVersion, Type: "captureResult", Seq: seq, Result: hostUIJSON(t, result)})
}

func waitHostCapture(t *testing.T, s *session) *pendingCapture {
	t.Helper()
	deadline := time.NewTimer(3 * time.Second)
	defer deadline.Stop()
	for {
		s.mu.Lock()
		p := s.pendingCapture
		s.mu.Unlock()
		if p != nil {
			return p
		}
		select {
		case <-s.inputReady:
		case <-deadline.C:
			t.Fatal("capture was not registered")
		}
	}
}

func receiveHostCapture(t *testing.T, done <-chan captureOutcome) captureOutcome {
	t.Helper()
	select {
	case value := <-done:
		return value
	case <-time.After(3 * time.Second):
		t.Fatal("capture completion was lost")
	}
	return captureOutcome{}
}

type captureInputRecorder struct {
	mu     sync.Mutex
	lines  [][]byte
	cancel context.CancelFunc
}

func (w *captureInputRecorder) Write(raw []byte) (int, error) {
	w.mu.Lock()
	w.lines = append(w.lines, bytes.Clone(raw))
	n := len(w.lines)
	w.mu.Unlock()
	if n == 4 {
		w.cancel()
	}
	return len(raw), nil
}

func TestCaptureHostOrderedInputBarrierUIAndWorld(t *testing.T) {
	for _, ui := range []bool{false, true} {
		t.Run(fmt.Sprint(ui), func(t *testing.T) {
			h, s, start, boundary := captureHostUnit(t, ui)
			for _, seq := range []int64{1, 2} {
				if err := h.Input(s.id, Input{Seq: seq, Keys: []string{"KeyW"}}); err != nil {
					t.Fatal(err)
				}
			}
			pending := registerHostCapture(t, s, boundary)
			for _, seq := range []int64{3, 4} {
				if err := h.Input(s.id, Input{Seq: seq, Keys: []string{"KeyD"}}); err != nil {
					t.Fatal(err)
				}
			}
			if pending.record.request.AfterInputSeq != 2 || len(s.inputs) != 3 {
				t.Fatal("barrier lost", s.inputs)
			}
			if s.inputs[0].kind != "input" || s.inputs[1].kind != "capture" || s.inputs[2].kind != "input" {
				t.Fatal("input crossed capture")
			}
			s.mu.Lock()
			second, err := s.registerCaptureLocked(enginewire.CapturePurpose, boundary)
			s.mu.Unlock()
			if second != nil || !errors.Is(err, errCaptureBusy) {
				t.Fatal("second pending admitted", err)
			}
			writer := &captureInputRecorder{cancel: s.cancel}
			done := make(chan struct{})
			go func() { defer close(done); s.writeInput(writer, start) }()
			select {
			case <-done:
			case <-time.After(3 * time.Second):
				t.Fatal("writer did not drain")
			}
			writer.mu.Lock()
			defer writer.mu.Unlock()
			if len(writer.lines) != 4 {
				t.Fatal("ordered writer packets", len(writer.lines))
			}
			for index, want := range map[int]int64{1: 2, 3: 4} {
				var in inputMessage
				if json.Unmarshal(writer.lines[index], &in) != nil || in.Seq != want || in.Type != "input" {
					t.Fatal("input coalescing changed", string(writer.lines[index]))
				}
			}
			request, err := enginewire.ParseCaptureInput(bytes.TrimSpace(writer.lines[2]))
			if err != nil || !reflect.DeepEqual(request, pending.record.request) {
				t.Fatal("writer changed capture request", err)
			}
		})
	}
}

func TestCaptureHostReliableResultAndExactRetry(t *testing.T) {
	h, s, _, boundary := captureHostUnit(t, false)
	if err := h.Input(s.id, Input{Seq: 5}); err != nil {
		t.Fatal(err)
	}
	p := registerHostCapture(t, s, boundary)
	result := captureHostResult(t, p)
	if !s.accept(captureHostPacket(t, 2, result)) {
		t.Fatal("valid result rejected")
	}
	out := receiveHostCapture(t, p.done)
	if out.err != nil || out.result.RequestID != result.RequestID || cap(p.done) != 1 {
		t.Fatal("reliable result", out)
	}
	if s.pendingCapture != nil || s.seq != 2 || s.latestSeq != 1 || string(s.latest) != "owned-frame" || len(s.receipts) != 0 {
		t.Fatal("capture escaped into display/receipt stream")
	}
	// Caller ownership must not edit the retired exact-body replay identity.
	out.result.Payload.History[0] = '!'
	if !s.accept(captureHostPacket(t, 3, result)) || !h.Healthy(s.id) {
		t.Fatal("exact retry with fresh output sequence rejected")
	}
	select {
	case <-p.done:
		t.Fatal("retry completed request twice")
	default:
	}
	changed := result
	changed.Status, changed.Payload, changed.Code, changed.Message = "error", nil, "capture-unavailable", "different result"
	if s.accept(captureHostPacket(t, 4, changed)) || h.Healthy(s.id) {
		t.Fatal("same ID different body accepted")
	}
}

func TestCaptureHostRejectsMalformedAndUncorrelatedResult(t *testing.T) {
	for _, kind := range []string{"unknown id", "purpose", "boundary", "future input", "unprocessed barrier", "unknown field", "oversize history", "old output sequence"} {
		t.Run(kind, func(t *testing.T) {
			h, s, _, boundary := captureHostUnit(t, false)
			if err := h.Input(s.id, Input{Seq: 2}); err != nil {
				t.Fatal(err)
			}
			p := registerHostCapture(t, s, boundary)
			result := captureHostResult(t, p)
			seq := int64(2)
			switch kind {
			case "unknown id":
				result.RequestID = "other"
			case "purpose":
				result.Purpose = "full-checkpoint"
			case "boundary":
				result.Boundary.Revision++
			case "future input":
				result.ProcessedInputSeq = 3
			case "unprocessed barrier":
				result.ProcessedInputSeq = 1
			case "oversize history":
				result.Payload.History = hostUIJSON(t, strings.Repeat("x", enginewire.MaxGenerationHistoryBytes+1))
			case "old output sequence":
				seq = 1
			}
			raw := captureHostPacket(t, seq, result)
			if kind == "unknown field" {
				raw = bytes.Replace(raw, []byte(`"status":"ok"`), []byte(`"status":"ok","unknown":true`), 1)
			}
			if s.accept(raw) || h.Healthy(s.id) {
				t.Fatal("malformed result accepted", kind)
			}
			out := receiveHostCapture(t, p.done)
			if out.err == nil || out.result.RequestID != "" || s.pendingCapture != nil {
				t.Fatal("fatal did not claim pending capture")
			}
		})
	}
}

func TestCaptureHostSemanticErrorIsRecoverable(t *testing.T) {
	h, s, _, boundary := captureHostUnit(t, true)
	if err := h.Input(s.id, Input{Seq: 5}); err != nil {
		t.Fatal(err)
	}
	p := registerHostCapture(t, s, boundary)
	result := captureHostResult(t, p)
	result.Status, result.Payload, result.Code, result.Message = "error", nil, "input-sequence", "barrier not yet processed"
	result.ProcessedInputSeq = 0 // Error reports actual state, not fabricated progress.
	if !s.accept(captureHostPacket(t, 2, result)) {
		t.Fatal("semantic failure terminated run")
	}
	out := receiveHostCapture(t, p.done)
	if out.err != nil || out.result.Status != "error" || !h.Healthy(s.id) {
		t.Fatal("semantic failure not returned as result", out)
	}
}

func TestCaptureHostCancellationLateResultAndNewRequest(t *testing.T) {
	h, s, _, boundary := captureHostUnit(t, false)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan captureOutcome, 1)
	go func() {
		result, err := h.Capture(ctx, s.id, enginewire.CapturePurpose, boundary)
		done <- captureOutcome{result, err}
	}()
	old := waitHostCapture(t, s)
	cancel()
	if out := receiveHostCapture(t, done); !errors.Is(out.err, context.Canceled) {
		t.Fatal("cancel result", out)
	}
	if !h.Healthy(s.id) || s.seq != 1 || s.latestSeq != 1 {
		t.Fatal("cancel fabricated output sequence or killed run")
	}
	nextContext, nextCancel := context.WithCancel(t.Context())
	defer nextCancel()
	go func() {
		result, err := h.Capture(nextContext, s.id, enginewire.CapturePurpose, boundary)
		done <- captureOutcome{result, err}
	}()
	current := waitHostCapture(t, s)
	if current.record.request.RequestID == old.record.request.RequestID {
		t.Fatal("distinct call reused identity")
	}
	if !s.accept(captureHostPacket(t, 2, captureHostResult(t, old))) {
		t.Fatal("late valid result poisoned newer request")
	}
	select {
	case <-done:
		t.Fatal("late result claimed newer request")
	default:
	}
	if !s.accept(captureHostPacket(t, 3, captureHostResult(t, current))) {
		t.Fatal("current result rejected")
	}
	if out := receiveHostCapture(t, done); out.err != nil || out.result.RequestID != current.record.request.RequestID {
		t.Fatal("wrong completion", out)
	}
}

func TestCaptureHostTimeoutFatalSingleClaimAndHealth(t *testing.T) {
	for _, first := range []string{"fatal", "cancel", "timeout"} {
		t.Run(first, func(t *testing.T) {
			h, s, _, boundary := captureHostUnit(t, false)
			ctx, cancel := context.WithCancel(t.Context())
			if first == "timeout" {
				cancel()
				ctx, cancel = context.WithTimeout(t.Context(), time.Second)
			}
			defer cancel()
			done := make(chan captureOutcome, 1)
			go func() {
				result, err := h.Capture(ctx, s.id, enginewire.CapturePurpose, boundary)
				done <- captureOutcome{result, err}
			}()
			_ = waitHostCapture(t, s)
			if first == "fatal" {
				s.finish("fatal capture transport")
			}
			if first != "timeout" {
				cancel()
			}
			out := receiveHostCapture(t, done)
			if first == "fatal" {
				if out.err == nil || !strings.Contains(out.err.Error(), "fatal capture transport") {
					t.Fatal("fatal became cancel", out)
				}
			} else {
				want := context.Canceled
				if first == "timeout" {
					want = context.DeadlineExceeded
				}
				if !errors.Is(out.err, want) || s.seq != 1 {
					t.Fatal("cancellation changed engine sequence", out, s.seq)
				}
				if !h.Healthy(s.id) {
					t.Fatal("recoverable cancellation killed run")
				}
				s.finish("fatal before owner commits fallback")
			}
			if h.Healthy(s.id) {
				t.Fatal("queued fallback could accept already-observed fatal")
			}
			select {
			case <-done:
				t.Fatal("completion delivered twice")
			default:
			}
		})
	}
}

func TestCaptureHostRetiredBoundDoesNotForgetUnansweredRequests(t *testing.T) {
	h, s, _, boundary := captureHostUnit(t, false)
	var first *pendingCapture
	for i := 0; i < maxRetiredCaptures; i++ {
		p := registerHostCapture(t, s, boundary)
		if first == nil {
			first = p
		}
		s.mu.Lock()
		s.claimCaptureLocked(p, captureOutcome{err: context.DeadlineExceeded})
		s.mu.Unlock()
		_ = receiveHostCapture(t, p.done)
	}
	s.mu.Lock()
	p, err := s.registerCaptureLocked(enginewire.CapturePurpose, boundary)
	s.mu.Unlock()
	if p != nil || !errors.Is(err, errCaptureBusy) || !h.Healthy(s.id) || len(s.retiredCaptures) != maxRetiredCaptures {
		t.Fatal("unanswered retired bound", err)
	}
	if !s.accept(captureHostPacket(t, 2, captureHostResult(t, first))) {
		t.Fatal("oldest bounded late result rejected")
	}
	p = registerHostCapture(t, s, boundary)
	if len(s.retiredCaptures) != maxRetiredCaptures-1 {
		t.Fatal("completed retired slot not reclaimed")
	}
	s.mu.Lock()
	s.claimCaptureLocked(p, captureOutcome{err: context.Canceled})
	s.mu.Unlock()
	if len(s.retiredCaptures) != maxRetiredCaptures {
		t.Fatal("retired capacity grew")
	}
}

func TestCaptureHostAdmissionAndPinnedValidator(t *testing.T) {
	h, s, start, boundary := captureHostUnit(t, false)
	for _, purpose := range []string{"", "full-checkpoint"} {
		if _, err := h.Capture(t.Context(), s.id, purpose, boundary); err == nil || !h.Healthy(s.id) {
			t.Fatal("invalid purpose admission", err)
		}
	}
	wrong := boundary
	wrong.Revision++
	if _, err := h.Capture(t.Context(), s.id, enginewire.CapturePurpose, wrong); err == nil || len(s.inputs) != 0 {
		t.Fatal("stale caller boundary queued")
	}
	p := registerHostCapture(t, s, boundary)
	// A later validator assignment must not change the request's accepted
	// context. Its UI pointer is deliberately irrelevant to history validation.
	start.VisitEpoch = "other_validated_visit"
	later, err := enginewire.NewFrameValidator(start)
	if err != nil {
		t.Fatal(err)
	}
	*s.frames = *later
	if !s.accept(captureHostPacket(t, 2, captureHostResult(t, p))) {
		t.Fatal("pending validator followed later state")
	}
	if out := receiveHostCapture(t, p.done); out.err != nil {
		t.Fatal(out.err)
	}
	h.Stop(s.id)
	if h.Healthy(s.id) {
		t.Fatal("removed run is healthy")
	}
	if _, err := h.Capture(t.Context(), s.id, enginewire.CapturePurpose, boundary); err == nil {
		t.Fatal("removed run accepted capture")
	}
}

func TestCaptureHostStrictReadyCapabilities(t *testing.T) {
	for _, field := range []string{"captureVersion", "capturePurpose", "worldPurpose", "captureHistory", "capturePacket", "captureInput", "worldCheckpoint", "worldPacket", "startWithHistory"} {
		t.Run(field, func(t *testing.T) {
			h, s, _, _ := captureHostUnit(t, false)
			s.ready = false
			var ready map[string]any
			_ = json.Unmarshal(hostUIJSON(t, enginewire.ReadyMessage()), &ready)
			if field == "captureVersion" || field == "capturePurpose" || field == "worldPurpose" {
				delete(ready, field)
			} else {
				delete(ready["limits"].(map[string]any), field)
			}
			if s.accept(hostUIJSON(t, ready)) || h.Healthy(s.id) {
				t.Fatal("incompatible ready accepted")
			}
		})
	}
}

func TestCaptureHostStartRejectsRawBaseBudgetBeforeCanonicalization(t *testing.T) {
	start := lifecycleFixture(t)
	launches := 0
	h := New(Config{Command: func(context.Context) (*exec.Cmd, error) {
		launches++
		return nil, errors.New("oversize source must never launch")
	}})
	defer h.Close()
	// The JSON remains well-formed and would become a small valid lifecycle
	// after whitespace removal. It cannot borrow the new history allowance.
	padded := append([]byte("{"+strings.Repeat(" ", enginewire.MaxLifecycleBytes)), start.Lifecycle[1:]...)
	before := bytes.Clone(padded)
	id, err := h.StartLifecycle(start.Scene, start.Colliders, start.ProjectFunctions, LifecycleOptions{
		Context: padded, VisitEpoch: start.VisitEpoch, ResourceRevision: start.ResourceRevision})
	if err == nil || id != "" || launches != 0 || !bytes.Equal(padded, before) {
		t.Fatal("raw base budget was normalized away", id, err, launches)
	}
}
