package enginehost

import (
	"encoding/json"
	"errors"

	"vibereal.studio/editor/internal/enginewire"
)

const maxUIQueue = 64 // Reliable UI receipt capacity, independent of input FIFO.
type reliablePacket struct {
	seq int64
	raw []byte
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
	if err = s.enqueueInputLocked("uiCommand", raw); err != nil {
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
	if err = s.enqueueInputLocked("uiViewport", raw); err != nil {
		return err
	}
	notify(s.inputReady)
	return nil
}
