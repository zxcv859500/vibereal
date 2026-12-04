package enginewire

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
)

const (
	CaptureVersion            = 1
	CapturePurpose            = "visit-history-v1"
	MaxGenerationHistoryBytes = 4 << 20
	MaxCaptureEnvelopeBytes   = 4 << 10
	MaxCaptureMessageBytes    = 512
	// Packet/read limits include the terminating LF, as do existing pipe limits.
	MaxCapturePacketBytes       = MaxGenerationHistoryBytes + MaxCaptureEnvelopeBytes
	MaxRuntimePacketBytes       = MaxCapturePacketBytes
	GenerationHistoryFieldBytes = 21 // ,"generationHistory": in a nonempty lifecycle object
	MaxStartWithHistoryBytes    = MaxStartBytes + MaxGenerationHistoryBytes + GenerationHistoryFieldBytes
)

type CaptureBoundary struct {
	VisitEpoch       string `json:"visitEpoch"`
	ResourceRevision uint64 `json:"resourceRevision"`
	Session          string `json:"session"`
	LevelID          string `json:"levelId"`
	Revision         uint64 `json:"revision"`
	NextGeneration   uint64 `json:"nextGeneration"`
}

type CaptureRequest struct {
	RequestID     string          `json:"requestId"`
	Purpose       string          `json:"purpose"`
	AfterInputSeq int64           `json:"afterInputSeq"`
	Boundary      CaptureBoundary `json:"boundary"`
}

type CaptureInput struct {
	Version int            `json:"version"`
	Type    string         `json:"type"`
	Request CaptureRequest `json:"request"`
}

type CapturePayload struct {
	History json.RawMessage `json:"history"`
}

type CaptureResult struct {
	RequestID         string          `json:"requestId"`
	Purpose           string          `json:"purpose"`
	ProcessedInputSeq int64           `json:"processedInputSeq"`
	Boundary          CaptureBoundary `json:"boundary"`
	Status            string          `json:"status"`
	Payload           *CapturePayload `json:"payload,omitempty"`
	Code              string          `json:"code,omitempty"`
	Message           string          `json:"message,omitempty"`
}

func captureError() error {
	return errors.New("방문 이력 캡처의 형식·경계·한도를 확인하세요.")
}

func parseCaptureBoundary(raw json.RawMessage) (CaptureBoundary, error) {
	var value CaptureBoundary
	f, err := Object(raw, "visitEpoch resourceRevision session levelId revision nextGeneration", "visitEpoch resourceRevision session levelId revision nextGeneration")
	if err != nil {
		return value, err
	}
	for _, key := range []string{"visitEpoch", "session", "levelId"} {
		if _, err := registryID(f[key]); err != nil {
			return value, err
		}
	}
	for _, key := range []string{"resourceRevision", "revision", "nextGeneration"} {
		min := uint64(1)
		if key == "revision" {
			min = 0
		}
		if _, err := registryInteger(f[key], min, ActorRegistryMaxSafeInteger); err != nil {
			return value, err
		}
	}
	if json.Unmarshal(raw, &value) != nil {
		return value, captureError()
	}
	return value, nil
}

func ParseCaptureInput(raw []byte) (CaptureRequest, error) {
	var input CaptureInput
	if len(raw) > MaxInputBytes {
		return input.Request, captureError()
	}
	f, err := Object(raw, "version type request", "version type request")
	if err != nil {
		return input.Request, err
	}
	r, err := Object(f["request"], "requestId purpose afterInputSeq boundary", "requestId purpose afterInputSeq boundary")
	if err != nil {
		return input.Request, err
	}
	if _, err := registryID(r["requestId"]); err != nil {
		return input.Request, err
	}
	if _, err := registryInteger(r["afterInputSeq"], 0, uint64(MaxSequence)); err != nil {
		return input.Request, err
	}
	if _, err := parseCaptureBoundary(r["boundary"]); err != nil {
		return input.Request, err
	}
	if json.Unmarshal(raw, &input) != nil || input.Version != Version || input.Type != "capture" || input.Request.Purpose != CapturePurpose {
		return CaptureRequest{}, captureError()
	}
	return input.Request, nil
}

func ParseCaptureResult(raw json.RawMessage) (CaptureResult, error) {
	var result CaptureResult
	if len(raw) > MaxCapturePacketBytes-1 {
		return result, captureError()
	}
	f, err := Object(raw, "requestId purpose processedInputSeq boundary status payload code message", "requestId purpose processedInputSeq boundary status")
	if err != nil {
		return result, err
	}
	if _, err := registryID(f["requestId"]); err != nil {
		return result, err
	}
	if _, err := registryInteger(f["processedInputSeq"], 0, uint64(MaxSequence)); err != nil {
		return result, err
	}
	if _, err := parseCaptureBoundary(f["boundary"]); err != nil {
		return result, err
	}
	if json.Unmarshal(raw, &result) != nil || result.Purpose != CapturePurpose {
		return result, captureError()
	}
	switch result.Status {
	case "ok":
		if len(f) != 6 || f["payload"] == nil {
			return result, captureError()
		}
		payload, err := Object(f["payload"], "history", "history")
		if err != nil {
			return result, err
		}
		if _, err := parseGenerationHistory(payload["history"]); err != nil {
			return result, err
		}
		if len(raw)-len(payload["history"]) > MaxCaptureEnvelopeBytes {
			return result, captureError()
		}
		result.Payload = &CapturePayload{History: bytes.Clone(payload["history"])}
	case "error":
		if len(f) != 7 || f["code"] == nil || f["message"] == nil || len(raw) > MaxCaptureEnvelopeBytes ||
			!slices.Contains([]string{"unsupported-source", "stale-boundary", "input-sequence", "capture-unavailable", "bounds"}, result.Code) ||
			result.Message == "" || len(result.Message) > MaxCaptureMessageBytes {
			return result, captureError()
		}
	default:
		return result, captureError()
	}
	return result, nil
}

func (v *FrameValidator) CaptureBoundary() (CaptureBoundary, error) {
	if v == nil || v.context == nil || v.previous == nil {
		return CaptureBoundary{}, captureError()
	}
	s := v.previous.snapshot
	return CaptureBoundary{v.visitEpoch, v.resourceRevision, s.Session, s.LevelID, s.Revision, s.NextGeneration}, nil
}

// Validation is side-effect free. A pending/retired request may retain a value
// copy of FrameValidator to bind a late result to its original accepted frame.
// The host separately checks ProcessedInputSeq against its admitted input upper
// bound: that host-owned value is deliberately not invented by this validator.
func (v *FrameValidator) ValidateCaptureResult(request CaptureRequest, result CaptureResult) error {
	// Preserve the caller's raw history bound before json.Marshal compacts a
	// RawMessage. The packet parser applies the same check to received bytes.
	if result.Payload != nil && len(result.Payload.History) > MaxGenerationHistoryBytes {
		return captureError()
	}
	raw, err := json.Marshal(CaptureInput{Version: Version, Type: "capture", Request: request})
	if err != nil {
		return err
	}
	if _, err := ParseCaptureInput(raw); err != nil {
		return err
	}
	raw, err = json.Marshal(result)
	if err != nil {
		return err
	}
	result, err = ParseCaptureResult(raw)
	if err != nil {
		return err
	}
	boundary, err := v.CaptureBoundary()
	if err != nil || boundary != request.Boundary || result.Boundary != request.Boundary || result.RequestID != request.RequestID || result.Purpose != request.Purpose {
		return captureError()
	}
	if result.Status == "error" {
		return nil
	}
	if result.ProcessedInputSeq < request.AfterInputSeq {
		return captureError()
	}
	return validateGenerationHistory(result.Payload.History, v.previous, v.programs, v.instances)
}
