package enginehost

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"sync"
	"time"
	"vibereal.studio/editor/internal/enginewire"
)

const wireVersion = enginewire.Version

type Collider = enginewire.Collider
type startMessage = enginewire.Start
type inputMessage = enginewire.Input
type Input = enginewire.InputState
type packet = enginewire.Packet

type subscription struct {
	ready    chan struct{}
	replaced chan struct{}
}

type session struct {
	id     string
	ctx    context.Context
	cancel context.CancelFunc
	config Config
	expiry *time.Timer // guarded by Host.mu

	mu              sync.Mutex
	started         time.Time
	lastFrame       time.Time
	disconnected    time.Time
	stream          *subscription
	finished        bool
	terminalErr     error
	seq             int64
	latest          []byte
	latestSeq       int64
	input           inputMessage
	inputReady      chan struct{}
	ready           bool
	frames          *enginewire.FrameValidator
	gameUI          bool
	inputs          []queuedInput
	receipts        []reliablePacket
	pendingCapture  *pendingCapture
	retiredCaptures []*captureRecord
}

func notify(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}

func (s *session) finish(message string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.finishLocked(message)
}

func (s *session) finishLocked(message string) {
	if s.finished {
		return
	}
	s.finished = true
	s.terminalErr = errClosed
	if message != "" {
		s.terminalErr = errors.New(message)
	}
	if s.pendingCapture != nil {
		s.claimCaptureLocked(s.pendingCapture, captureOutcome{err: s.terminalErr})
	}
	s.seq++
	s.latest = nil
	s.latestSeq = s.seq
	if message != "" {
		s.latest, _ = json.Marshal(packet{Version: wireVersion, Type: "error", Seq: s.seq, Message: message})
	}
	if s.stream != nil {
		notify(s.stream.ready)
	}
	s.cancel()
}

func (s *session) run(initial startMessage) {
	go s.watch()
	cmd, err := s.config.Command(s.ctx)
	if err != nil {
		s.finish("엔진 실행 파일을 찾지 못했습니다.")
		return
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		s.finish("엔진 입력 채널을 열 수 없습니다.")
		return
	}
	defer stdin.Close()
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		s.finish("엔진 출력 채널을 열 수 없습니다.")
		return
	}
	defer stdout.Close()
	if err := cmd.Start(); err != nil {
		s.finish("엔진 프로세스를 시작할 수 없습니다.")
		return
	}
	// A full OS pipe may block the writer. It never owns session state while writing.
	written := make(chan struct{})
	go func() {
		defer close(written)
		s.writeInput(stdin, initial)
	}()
	reader := bufio.NewReaderSize(stdout, 32<<10)
	for {
		line, err := enginewire.ReadLine(reader, enginewire.MaxRuntimePacketBytes)
		if err != nil {
			if !errors.Is(err, io.EOF) {
				s.finish("엔진 출력 읽기 실패 · " + enginewire.Message(err))
			}
			break
		}
		if !s.accept(line) {
			break
		}
	}
	s.finish("엔진 프로세스와의 연결이 끊겼습니다. 다시 플레이할 수 있습니다.")
	// Cancel kills the child, including one that is stopped or blocked in simulation.
	// Wait also releases the pipe handles and reaps the process on both platforms.
	_ = cmd.Wait()
	<-written
}

func (s *session) writeInput(stdin io.Writer, initial startMessage) {
	maxStart := enginewire.MaxStartWithHistoryBytes
	if initial.RestoreCandidate != nil {
		maxStart = enginewire.MaxStartWithRestoreBytes
	}
	if err := enginewire.Write(stdin, initial, maxStart); err != nil {
		s.finish("엔진에 장면을 전송하지 못했습니다.")
		return
	}
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-s.inputReady:
			for {
				s.mu.Lock()
				if len(s.inputs) == 0 || s.finished {
					s.mu.Unlock()
					break
				}
				input := s.inputs[0]
				s.inputs[0] = queuedInput{}
				s.inputs = s.inputs[1:]
				s.mu.Unlock()
				limit := enginewire.MaxInputBytes
				if input.kind == "capture" {
					limit = enginewire.MaxCaptureInputBytes
				}
				if err := enginewire.Write(stdin, input.raw, limit); err != nil {
					s.finish("엔진 입력 연결이 끊겼습니다.")
					return
				}
			}
		}
	}
}

func (s *session) accept(line []byte) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.finished {
		return false
	}
	if !s.ready {
		if enginewire.ValidateReady(line) == nil {
			s.ready = true
			return true
		}
		// Startup failures can precede the capability acknowledgement.
		if p, err := enginewire.ParsePacket(line); err == nil && p.Type == "error" {
			s.finishLocked(p.Message)
		} else {
			s.finishLocked("엔진 시작 협상에 실패했습니다. 버전·기능·메시지 한도를 확인하세요.")
		}
		return false
	}
	out, err := enginewire.ParsePacket(line)
	if err != nil {
		s.finishLocked("엔진 통신 규격 오류 · " + enginewire.Message(err))
		return false
	}
	if out.Seq <= s.seq {
		s.finishLocked("엔진 프레임 순서가 올바르지 않습니다.")
		return false
	}
	if out.Type == "error" {
		s.finishLocked(out.Message)
		return false
	}
	// Registration and acceptance share this lock. In particular a viewport or
	// command admitted by the writer cannot race frame/ACK validation.
	if out.Type == "frame" {
		err = s.frames.Validate(out.Frame)
	} else if out.Type == "uiAck" {
		if !s.gameUI || len(s.receipts) >= maxUIQueue {
			err = errors.New("UI 처리 확인 대기 한도를 초과했습니다.")
		} else {
			err = s.frames.ValidateUIAck(out.Ack)
		}
	} else if out.Type == "captureResult" {
		err = s.acceptCaptureLocked(out.Result)
	}
	if err != nil {
		s.finishLocked(enginewire.Message(err))
		return false
	}
	s.lastFrame = time.Now()
	s.seq = out.Seq
	if out.Type == "uiAck" {
		s.receipts = append(s.receipts, reliablePacket{seq: out.Seq, raw: bytes.Clone(line)})
	} else if out.Type != "captureResult" {
		s.latest = bytes.Clone(line) // immutable; a reader may still hold the previous frame
		s.latestSeq = out.Seq
	}
	if s.stream != nil {
		notify(s.stream.ready)
	}
	return true
}

func (s *session) watch() {
	d := min(250*time.Millisecond, s.config.StartupTimeout/2, s.config.FrameTimeout/2, s.config.ReconnectGrace/2)
	ticker := time.NewTicker(max(d, time.Millisecond))
	defer ticker.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case now := <-ticker.C:
			s.mu.Lock()
			late := s.lastFrame.IsZero() && now.Sub(s.started) > s.config.StartupTimeout ||
				!s.lastFrame.IsZero() && now.Sub(s.lastFrame) > s.config.FrameTimeout
			orphaned := s.stream == nil && (s.disconnected.IsZero() && now.Sub(s.started) > s.config.StartupTimeout ||
				!s.disconnected.IsZero() && now.Sub(s.disconnected) > s.config.ReconnectGrace)
			if late {
				s.finishLocked("엔진 응답이 지연되어 플레이를 중지했습니다. 다시 플레이할 수 있습니다.")
			} else if orphaned {
				s.finishLocked("플레이 화면과의 연결이 종료되었습니다.")
			}
			s.mu.Unlock()
		}
	}
}

func (s *session) attach() *subscription {
	sub := &subscription{ready: make(chan struct{}, 1), replaced: make(chan struct{})}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stream != nil {
		close(s.stream.replaced)
	}
	s.stream = sub
	s.disconnected = time.Time{}
	notify(sub.ready)
	return sub
}

func (s *session) detach(sub *subscription) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stream == sub {
		s.stream = nil
		s.disconnected = time.Now()
	}
}
