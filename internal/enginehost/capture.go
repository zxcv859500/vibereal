package enginehost

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"

	"vibereal.studio/editor/internal/enginewire"
)

// Unanswered retired requests are never evicted: their late FIFO responses
// still need validation. At capacity, admission returns busy until one arrives.
// Completed entries retain only a digest, never a second 4 MiB history body.
const maxRetiredCaptures = 8

var errCaptureBusy = errors.New("방문 이력 요청이 아직 처리 중입니다.")

type captureRecord struct {
	request   enginewire.CaptureRequest
	validator enginewire.FrameValidator
	received  bool
	digest    [sha256.Size]byte
}

type pendingCapture struct {
	record *captureRecord
	done   chan captureOutcome
}

type captureOutcome struct {
	result enginewire.CaptureResult
	err    error
}

// Healthy is a same-run check for the desktop owner immediately before a
// queued success/fallback is committed. A removed, stopped or failed run cannot
// turn a prior capture timeout into a usable ordinary transition.
func (h *Host) Healthy(id string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	s := h.runs[id]
	if h.closed || s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ready && !s.finished && s.ctx.Err() == nil
}

// Capture returns one reliable private result. It never enters the display
// stream or assigns a synthetic engine output sequence on cancellation.
// Semantic child rejection is a result with Status=error and nil Go error;
// local admission, cancellation and terminal transport failure return an error.
func (h *Host) Capture(ctx context.Context, id string, purpose string, expected enginewire.CaptureBoundary) (enginewire.CaptureResult, error) {
	return h.capture(ctx, id, purpose, expected, nil)
}

// CaptureWorldCheckpoint requests a bounded private bundle at the active
// child owner's next FIFO capture boundary. identityLevels contains only
// already host-validated visited-level identity sidecars.
func (h *Host) CaptureWorldCheckpoint(ctx context.Context, id string, expected enginewire.CaptureBoundary, identityLevels json.RawMessage) (enginewire.CaptureResult, error) {
	return h.capture(ctx, id, enginewire.WorldCheckpointPurpose, expected, identityLevels)
}

func (h *Host) capture(ctx context.Context, id string, purpose string, expected enginewire.CaptureBoundary, identityLevels json.RawMessage) (enginewire.CaptureResult, error) {
	if err := ctx.Err(); err != nil {
		return enginewire.CaptureResult{}, err
	}
	s := h.get(id)
	if s == nil {
		return enginewire.CaptureResult{}, errClosed
	}
	s.mu.Lock()
	if err := ctx.Err(); err != nil {
		s.mu.Unlock()
		return enginewire.CaptureResult{}, err
	}
	pending, err := s.registerCaptureWithIdentityLocked(purpose, expected, identityLevels)
	s.mu.Unlock()
	if err != nil {
		return enginewire.CaptureResult{}, err
	}
	select {
	case outcome := <-pending.done:
		return outcome.result, outcome.err
	case <-ctx.Done():
		s.mu.Lock()
		// A validated result or terminal failure that already claimed the
		// request wins even if the caller's context is also now canceled.
		s.claimCaptureLocked(pending, captureOutcome{err: ctx.Err()})
		s.mu.Unlock()
		outcome := <-pending.done
		return outcome.result, outcome.err
	}
}

func (s *session) registerCaptureLocked(purpose string, expected enginewire.CaptureBoundary) (*pendingCapture, error) {
	return s.registerCaptureWithIdentityLocked(purpose, expected, nil)
}

func (s *session) registerCaptureWithIdentityLocked(purpose string, expected enginewire.CaptureBoundary, identityLevels json.RawMessage) (*pendingCapture, error) {
	if s.finished {
		if s.terminalErr != nil {
			return nil, s.terminalErr
		}
		return nil, errClosed
	}
	if !s.ready || s.frames == nil || s.lastFrame.IsZero() {
		return nil, errors.New("방문 이력을 요청할 검증된 엔진 프레임이 없습니다.")
	}
	if s.pendingCapture != nil {
		return nil, errCaptureBusy
	}
	boundary, err := s.frames.CaptureBoundary()
	if err != nil {
		return nil, err
	}
	if boundary != expected {
		return nil, errors.New("방문 이력 요청의 현재 액터 경계가 달라졌습니다.")
	}
	request := enginewire.CaptureRequest{RequestID: rand.Text(), Purpose: purpose, AfterInputSeq: s.input.Seq, Boundary: boundary}
	limit := enginewire.MaxInputBytes
	if purpose == enginewire.WorldCheckpointPurpose {
		request.IdentityLevels = bytes.Clone(identityLevels)
		limit = enginewire.MaxCaptureInputBytes
	} else if purpose != enginewire.CapturePurpose || len(identityLevels) != 0 {
		return nil, errors.New("요청한 캡처 목적 또는 방문 identity 자료를 확인하세요.")
	}
	raw, err := enginewire.Marshal(enginewire.CaptureInput{Version: wireVersion, Type: "capture", Request: request}, limit-1)
	if err != nil {
		return nil, err
	}
	if _, err = enginewire.ParseCaptureInput(raw); err != nil {
		return nil, err
	}
	if len(s.retiredCaptures) >= maxRetiredCaptures {
		index := -1
		for i, old := range s.retiredCaptures {
			if old.received {
				index = i
				break
			}
		}
		if index < 0 {
			return nil, errCaptureBusy
		}
		copy(s.retiredCaptures[index:], s.retiredCaptures[index+1:])
		s.retiredCaptures[len(s.retiredCaptures)-1] = nil
		s.retiredCaptures = s.retiredCaptures[:len(s.retiredCaptures)-1]
	}
	// Capture validation reads immutable context/catalog/accepted registry and
	// instance data. Frame validation replaces those fields; it never edits
	// them in place. The shared UI state is not used by capture validation.
	record := &captureRecord{request: request, validator: *s.frames}
	pending := &pendingCapture{record: record, done: make(chan captureOutcome, 1)}
	if err := s.enqueueInputLocked("capture", raw); err != nil {
		return nil, err
	}
	s.pendingCapture = pending
	notify(s.inputReady)
	return pending, nil
}

// Caller owns session.mu. Sending cannot block: only the pending owner can
// claim, its private channel has capacity one, and no other path sends to it.
func (s *session) claimCaptureLocked(pending *pendingCapture, outcome captureOutcome) bool {
	if s.pendingCapture != pending {
		return false
	}
	s.pendingCapture = nil
	s.retiredCaptures = append(s.retiredCaptures, pending.record)
	pending.done <- outcome
	return true
}

func (s *session) acceptCaptureLocked(raw json.RawMessage) error {
	result, err := enginewire.ParseCaptureResult(raw)
	if err != nil {
		return err
	}
	var record *captureRecord
	if s.pendingCapture != nil && s.pendingCapture.record.request.RequestID == result.RequestID {
		record = s.pendingCapture.record
	} else {
		for _, old := range s.retiredCaptures {
			if old.request.RequestID == result.RequestID {
				record = old
				break
			}
		}
	}
	if record == nil {
		return errors.New("등록하지 않은 방문 이력 응답입니다.")
	}
	if result.ProcessedInputSeq > s.input.Seq {
		return errors.New("방문 이력 응답이 전달하지 않은 입력을 처리했다고 보고했습니다.")
	}
	if err := record.validator.ValidateCaptureResult(record.request, result); err != nil {
		return err
	}
	body, err := json.Marshal(result)
	if err != nil {
		return err
	}
	digest := sha256.Sum256(body)
	if record.received {
		if record.digest != digest {
			return errors.New("같은 방문 이력 요청의 응답 본문이 달라졌습니다.")
		}
		return nil
	}
	record.received, record.digest = true, digest
	if s.pendingCapture != nil && s.pendingCapture.record == record {
		s.claimCaptureLocked(s.pendingCapture, captureOutcome{result: result})
	}
	return nil
}
