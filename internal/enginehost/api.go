package enginehost

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"sync"
	"vibereal.studio/editor/internal/enginewire"
)

var (
	errClosed   = errors.New("플레이 세션이 종료되었습니다.")
	errCapacity = errors.New("실행 중인 플레이를 중지한 뒤 다시 시도하세요.")
)

func validateColliders(scene json.RawMessage, colliders []Collider) error {
	return enginewire.ValidateColliders(scene, colliders)
}

func (h *Host) Start(scene json.RawMessage, colliders []Collider, libraries ...json.RawMessage) (string, error) {
	var library json.RawMessage
	if len(libraries) > 0 {
		library = libraries[0]
	}
	if err := enginewire.ValidateSceneContext(scene, library); err != nil {
		return "", err
	}
	var err error
	scene, err = enginewire.PayloadJSON(scene)
	if err != nil {
		return "", err
	}
	if library != nil {
		library, err = enginewire.PayloadJSON(library)
		if err != nil {
			return "", err
		}
	}
	if len(scene) > enginewire.MaxSceneBytes || len(colliders) > 256 {
		return "", errors.New("장면의 크기를 확인하세요.")
	}
	if h.config.ValidateContext != nil {
		if err := h.config.ValidateContext(scene, library); err != nil {
			return "", err
		}
	} else if h.config.ValidateScene != nil {
		if library != nil && !bytes.Equal(bytes.TrimSpace(library), []byte("[]")) {
			return "", errors.New("이 호스트 검증기는 프로젝트 공용 함수 문맥을 지원하지 않습니다.")
		}
		if err := h.config.ValidateScene(scene); err != nil {
			return "", err
		}
	}
	if err := validateColliders(scene, colliders); err != nil {
		return "", err
	}
	// The caller can edit the scene or reuse its buffers as soon as Start returns.
	bounds := make([]Collider, len(colliders))
	for i, c := range colliders {
		bounds[i] = Collider{ID: c.ID, Half: slices.Clone(c.Half), Offset: slices.Clone(c.Offset)}
	}
	initial := startMessage{Version: wireVersion, Type: "start", Scene: bytes.Clone(scene), Colliders: bounds, ProjectFunctions: bytes.Clone(library)}
	encoded, err := enginewire.Marshal(initial, enginewire.MaxStartBytes-1)
	if err != nil {
		return "", err
	}
	if _, err = enginewire.ValidateStart(encoded); err != nil {
		return "", err
	}
	s, err := h.start(initial)
	if err != nil {
		return "", err
	}
	return s.id, nil
}

func (h *Host) Input(id string, in Input) error {
	s := h.get(id)
	if s == nil {
		return errClosed
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.finished {
		return errClosed
	}
	if err := enginewire.ValidateInput(in, s.input.InputState); err != nil {
		return err
	}
	if in.Seq <= s.input.Seq {
		return nil
	}
	in.Keys = append([]string{}, in.Keys...)
	s.input = inputMessage{Version: wireVersion, Type: "input", InputState: in}
	notify(s.inputReady)
	return nil
}

type Stream struct {
	session   *session
	sub       *subscription
	closed    chan struct{}
	closeOnce sync.Once
	delivered int64
}

func (h *Host) Subscribe(id string) (*Stream, error) {
	s := h.get(id)
	if s == nil {
		return nil, errClosed
	}
	return &Stream{session: s, sub: s.attach(), closed: make(chan struct{})}, nil
}

// Next returns the newest immutable packet and skips any superseded frames.
// A stream supports one reader. A new subscriber replaces the previous reader.
func (stream *Stream) Next(ctx context.Context) ([]byte, error) {
	s := stream.session
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		s.mu.Lock()
		data, seq, finished, current := s.latest, s.seq, s.finished, s.stream == stream.sub
		s.mu.Unlock()
		if !current {
			return nil, io.EOF
		}
		if seq > stream.delivered && len(data) > 0 {
			stream.delivered = seq
			return data, nil
		}
		if finished {
			return nil, io.EOF
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-stream.closed:
			return nil, io.EOF
		case <-stream.sub.replaced:
			return nil, io.EOF
		case <-stream.sub.ready:
		}
	}
}

func (stream *Stream) Close() {
	stream.closeOnce.Do(func() {
		stream.session.detach(stream.sub)
		close(stream.closed)
	})
}

func (h *Host) Stop(id string) {
	h.remove(id)
}
