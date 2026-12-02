package enginehost

import (
	"bytes"
	"encoding/json"
	"errors"

	"vibereal.studio/editor/internal/enginewire"
)

const maxUIQueue = 64

type queuedUIInput struct {
	kind string
	raw  json.RawMessage
}
type reliablePacket struct {
	seq int64
	raw []byte
}

func (s *session) enqueueUIInputLocked(kind string, raw []byte) error {
	if s.finished {
		return errClosed
	}
	item := queuedUIInput{kind, bytes.Clone(raw)}
	// Held input and consecutive resizes are replaceable only within their own
	// adjacent run. Commands are barriers and are never overwritten.
	if n := len(s.uiInputs); n > 0 && (kind == "input" || kind == "uiViewport") && s.uiInputs[n-1].kind == kind {
		s.uiInputs[n-1] = item
		return nil
	}
	if len(s.uiInputs) >= maxUIQueue {
		err := errors.New("UI 입력 대기 한도를 초과해 플레이를 중지했습니다.")
		s.finishLocked(err.Error())
		return err
	}
	s.uiInputs = append(s.uiInputs, item)
	return nil
}

func (h *Host) UICommand(id string, command json.RawMessage) error {
	s := h.get(id)
	if s == nil {
		return errClosed
	}
	raw, err := enginewire.Marshal(enginewire.UICommand{Version: enginewire.Version, Type: "uiCommand", Command: command}, enginewire.MaxInputBytes-1)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.finished {
		return errClosed
	}
	if err == nil {
		_, err = enginewire.ParseUICommand(raw)
	}
	if err == nil && !s.gameUI {
		err = errors.New("이 방문에는 게임 UI가 없습니다.")
	}
	if err == nil {
		err = s.frames.RegisterUICommand(command)
	}
	if err != nil {
		s.finishLocked(enginewire.Message(err))
		return err
	}
	if err = s.enqueueUIInputLocked("uiCommand", raw); err != nil {
		return err
	}
	notify(s.inputReady)
	return nil
}

func (h *Host) UIViewport(id string, value enginewire.UIViewport) error {
	s := h.get(id)
	if s == nil {
		return errClosed
	}
	raw, err := enginewire.Marshal(value, enginewire.MaxInputBytes-1)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.finished {
		return errClosed
	}
	if err == nil {
		_, err = enginewire.ParseUIViewport(raw)
	}
	if err == nil && !s.gameUI {
		err = errors.New("이 방문에는 게임 UI가 없습니다.")
	}
	if err == nil {
		err = s.frames.RegisterUIViewport(value)
	}
	if err != nil {
		s.finishLocked(enginewire.Message(err))
		return err
	}
	if err = s.enqueueUIInputLocked("uiViewport", raw); err != nil {
		return err
	}
	notify(s.inputReady)
	return nil
}
