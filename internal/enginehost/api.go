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
	return h.startValidated(scene, colliders, library, nil, nil, enginewire.ProjectVersion)
}

// StartWithProjectVersion carries the validated project's format to the child
// so runtime validation uses the same authoring contract as the editor.
func (h *Host) StartWithProjectVersion(scene json.RawMessage, colliders []Collider, library json.RawMessage, projectVersion int) (string, error) {
	return h.startValidated(scene, colliders, library, nil, nil, projectVersion)
}

// StartWithDebugger starts a legacy-compatible world with an editor-only
// transient debugger configuration.
func (h *Host) StartWithDebugger(scene json.RawMessage, colliders []Collider, library json.RawMessage, debugger *enginewire.DebuggerStart) (string, error) {
	return h.startValidated(scene, colliders, library, nil, debugger, enginewire.ProjectVersion)
}

// StartWithDebuggerAndProjectVersion preserves the authoring contract for a
// native play session that also carries the transient debugger settings.
func (h *Host) StartWithDebuggerAndProjectVersion(scene json.RawMessage, colliders []Collider, library json.RawMessage, debugger *enginewire.DebuggerStart, projectVersion int) (string, error) {
	return h.startValidated(scene, colliders, library, nil, debugger, projectVersion)
}

// LifecycleOptions binds a compiled world to one delivery stream. Context owns
// logical actor references; VisitEpoch is fresh for each visit and is never
// restored from a saved world. ResourceRevision identifies its prepared catalog.
type LifecycleOptions struct {
	Context                 json.RawMessage
	AuthoringProjectVersion int
	VisitEpoch              string
	ResourceRevision        uint64
	UI                      *enginewire.GameUIStart
	CheckpointBasis         *enginewire.CheckpointBasis
	RestoreCandidate        *enginewire.RestoreCandidate
	Debugger                *enginewire.DebuggerStart
}

// StartLifecycle uses the same supervised process and immutable latest-frame
// delivery as Start. The isolated child validates compiled behavior before ready;
// callers must prepare its resources before exposing frames to a renderer.
func (h *Host) StartLifecycle(scene json.RawMessage, colliders []Collider, library json.RawMessage, options LifecycleOptions) (string, error) {
	if len(options.Context) == 0 {
		return "", errors.New("실행 중 객체 수명 문맥이 필요합니다.")
	}
	return h.startValidated(scene, colliders, library, &options, options.Debugger, options.AuthoringProjectVersion)
}

func (h *Host) startValidated(scene json.RawMessage, colliders []Collider, library json.RawMessage, lifecycle *LifecycleOptions, debugger *enginewire.DebuggerStart, projectVersion int) (string, error) {
	if projectVersion == 0 {
		projectVersion = enginewire.ProjectVersion
	}
	if projectVersion < 1 || projectVersion > enginewire.MaxAuthoringProjectVersion {
		return "", errors.New("제작 프로젝트 버전을 확인하세요.")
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
	validateLifecycle := lifecycle != nil && h.config.ValidateLifecycle != nil
	if validateLifecycle {
		// The full envelope is constructed and wire-validated below before the
		// lifecycle callback can inspect compiled state or any child is started.
	} else if h.config.ValidateProjectContext != nil {
		if err := h.config.ValidateProjectContext(scene, library, projectVersion); err != nil {
			return "", err
		}
	} else if h.config.ValidateContext != nil {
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
	if lifecycle == nil {
		if err := validateColliders(scene, colliders); err != nil {
			return "", err
		}
	} else if len(colliders) != 0 {
		return "", errors.New("수명 문맥에서는 원본별 충돌 범위만 사용합니다.")
	}
	// The caller can edit the scene or reuse its buffers as soon as Start returns.
	bounds := make([]Collider, len(colliders))
	for i, c := range colliders {
		bounds[i] = Collider{ID: c.ID, Half: slices.Clone(c.Half), Offset: slices.Clone(c.Offset)}
	}
	initial := startMessage{Version: wireVersion, Type: "start", AuthoringProjectVersion: projectVersion, Scene: bytes.Clone(scene), Colliders: bounds, ProjectFunctions: bytes.Clone(library), Debugger: debugger}
	if lifecycle != nil {
		// Check raw base/history budgets before canonical whitespace removal.
		// The sidecar allowance never enlarges the existing world/context cap.
		if err := enginewire.ValidateLifecycleInputBudget(lifecycle.Context); err != nil {
			return "", err
		}
		context, err := enginewire.PayloadJSON(lifecycle.Context)
		if err != nil {
			return "", err
		}
		initial.Lifecycle = context
		initial.VisitEpoch = lifecycle.VisitEpoch
		initial.ResourceRevision = lifecycle.ResourceRevision
		initial.UI = lifecycle.UI
		initial.CheckpointBasis = lifecycle.CheckpointBasis
		initial.RestoreCandidate = lifecycle.RestoreCandidate
	}
	maxStart := enginewire.MaxStartWithHistoryBytes
	if initial.RestoreCandidate != nil {
		maxStart = enginewire.MaxStartWithRestoreBytes
	}
	encoded, err := enginewire.Marshal(initial, maxStart-1)
	if err != nil {
		return "", err
	}
	// Decode the canonical envelope into owned storage, including UI maps and
	// PNG carriers which the caller may reuse as soon as Start returns.
	if initial, err = enginewire.ValidateStart(encoded); err != nil {
		return "", err
	}
	if validateLifecycle {
		if err := h.config.ValidateLifecycle(bytes.Clone(encoded)); err != nil {
			return "", err
		}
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
	if in.Debugger != nil {
		in.Debugger = &enginewire.DebuggerCommand{Sequence: in.Debugger.Sequence, Command: in.Debugger.Command, Breakpoints: slices.Clone(in.Debugger.Breakpoints)}
	}
	next := inputMessage{Version: wireVersion, Type: "input", InputState: in}
	raw, err := enginewire.Marshal(next, enginewire.MaxInputBytes-1)
	if err != nil {
		return err
	}
	if err := s.enqueueInputLocked("input", raw); err != nil {
		return err
	}
	s.input = next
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
		data, seq, finished, current := s.latest, s.latestSeq, s.finished, s.stream == stream.sub
		// Receipts are barriers: choose the oldest reliable packet before a
		// newer coalesced frame or terminal error. Only the current reader may
		// consume a receipt; replacing a subscriber cannot drop unread ACKs.
		if current && len(s.receipts) > 0 && (len(data) == 0 || seq <= stream.delivered || s.receipts[0].seq < seq) {
			item := s.receipts[0]
			data, seq = item.raw, item.seq
			s.receipts[0] = reliablePacket{}
			s.receipts = s.receipts[1:]
		}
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
