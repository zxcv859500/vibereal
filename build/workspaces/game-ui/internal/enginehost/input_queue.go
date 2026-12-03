package enginehost

import (
	"bytes"
	"encoding/json"
	"errors"
)

const maxInputQueue = 64

type queuedInput struct {
	kind string
	raw  json.RawMessage
}

// Both ordinary and UI visits use this queue. Capture/command barriers must
// never be crossed by held-input or viewport coalescing.
func (s *session) enqueueInputLocked(kind string, raw []byte) error {
	if s.finished {
		return errClosed
	}
	item := queuedInput{kind, bytes.Clone(raw)}
	if n := len(s.inputs); n > 0 && (kind == "input" || kind == "uiViewport") && s.inputs[n-1].kind == kind {
		s.inputs[n-1] = item
		return nil
	}
	if len(s.inputs) >= maxInputQueue {
		err := errors.New("엔진 입력 대기 한도를 초과해 플레이를 중지했습니다.")
		s.finishLocked(err.Error())
		return err
	}
	s.inputs = append(s.inputs, item)
	return nil
}
