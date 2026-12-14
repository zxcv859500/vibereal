package studioapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"
)

// A test peer must distinguish a supervised CPU operation from an ordinary
// protocol reply. Only the caller knows which operation a packet answers: a
// synchronous rejected preview has the same kind as a real projection result.
const desktopTestReplyTimeout = 15 * time.Second
const desktopTestJobReplyTimeout = engineJobTimeout + desktopWriteTimeout

type desktopTestPeer struct {
	packets      <-chan map[string]json.RawMessage
	decodeErrors <-chan error
	heartbeat    func() error
	interrupt    func(error)
}

func (peer desktopTestPeer) await(parent context.Context, kind string, budget, heartbeatInterval time.Duration, cpuOperation bool) (map[string]json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(parent, budget)
	// A synchronous heartbeat can be blocked writing to the peer. Closing the
	// request pipe at this same deadline also interrupts that write; no second
	// unbounded writer goroutine or heartbeat-based deadline extension is needed.
	stop := context.AfterFunc(ctx, func() {
		if peer.interrupt != nil {
			peer.interrupt(ctx.Err())
		}
	})
	defer func() { stop(); cancel() }()
	ping := time.NewTicker(heartbeatInterval)
	defer ping.Stop()
	last, pongs := "none", 0
	failure := func(err error) error {
		return fmt.Errorf("await desktop %s within %s: %w (last=%s pongs=%d)", kind, budget, err, last, pongs)
	}
	for {
		select {
		case <-ctx.Done():
			return nil, failure(ctx.Err())
		case packet, ok := <-peer.packets:
			if err := ctx.Err(); err != nil {
				return nil, failure(err)
			}
			if !ok {
				return nil, failure(io.EOF)
			}
			var got string
			if err := json.Unmarshal(packet["type"], &got); err != nil {
				return nil, failure(fmt.Errorf("invalid packet type: %w", err))
			}
			last = fmt.Sprintf("%s message=%s request=%s", got, packet["message"], packet["uiRequestId"])
			if got == kind {
				return packet, nil
			}
			if got == "fatal" || cpuOperation && (got == "notice" || kind == "mesh" && got == "state" && desktopTestMeshFailed(packet)) {
				return nil, failure(fmt.Errorf("unexpected %s while awaiting %s", got, kind))
			}
			if got == "pong" {
				pongs++
			}
		case err, ok := <-peer.decodeErrors:
			if !ok || err == nil {
				err = io.EOF
			}
			return nil, failure(fmt.Errorf("desktop output ended: %w", err))
		case <-ping.C:
			if peer.heartbeat != nil {
				if err := peer.heartbeat(); err != nil {
					if ctx.Err() != nil {
						err = ctx.Err()
					}
					return nil, failure(fmt.Errorf("heartbeat write: %w", err))
				}
			}
		}
	}
}

func desktopTestMeshFailed(packet map[string]json.RawMessage) bool {
	var message string
	if json.Unmarshal(packet["message"], &message) != nil {
		return false
	}
	return strings.HasPrefix(message, "장면 생성 실패 ·")
}

func TestDesktopPacketWaitReportsErrorsAndKeepsFixedDeadline(t *testing.T) {
	for _, test := range []struct {
		name, kind, packet string
		cpu, wantError     bool
	}{
		{"expected-notice", "notice", "notice", false, false},
		{"unexpected-notice", "mesh", "notice", true, true},
		{"mesh-failed-state", "mesh", "state", true, true},
		{"fatal", "state", "fatal", false, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			packets := make(chan map[string]json.RawMessage, 1)
			message := `"original failure"`
			if test.name == "mesh-failed-state" {
				message = `"장면 생성 실패 · original failure"`
			}
			packets <- map[string]json.RawMessage{"type": json.RawMessage(fmt.Sprintf("%q", test.packet)), "message": json.RawMessage(message)}
			_, err := (desktopTestPeer{packets: packets}).await(t.Context(), test.kind, time.Second, time.Second, test.cpu)
			if (err != nil) != test.wantError || err != nil && !strings.Contains(err.Error(), "original failure") {
				t.Fatal("packet failure or diagnostic was lost", err)
			}
		})
	}
	t.Run("mesh-progress-state", func(t *testing.T) {
		packets := make(chan map[string]json.RawMessage, 2)
		packets <- map[string]json.RawMessage{"type": json.RawMessage(`"state"`), "message": json.RawMessage(`"준비 · 프로젝트 형식 13의 게임 UI 지원은 개발 중입니다."`)}
		packets <- map[string]json.RawMessage{"type": json.RawMessage(`"mesh"`)}
		packet, err := (desktopTestPeer{packets: packets}).await(t.Context(), "mesh", time.Second, time.Second, true)
		if err != nil || string(packet["type"]) != `"mesh"` {
			t.Fatal("ordinary state blocked a completed mesh reply", err, packet)
		}
	})
	t.Run("decode-error", func(t *testing.T) {
		errorsOut := make(chan error, 1)
		errorsOut <- io.ErrUnexpectedEOF
		_, err := (desktopTestPeer{decodeErrors: errorsOut}).await(t.Context(), "mesh", time.Second, time.Second, true)
		if !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatal("decode error was lost", err)
		}
	})
	t.Run("pongs-do-not-extend-deadline", func(t *testing.T) {
		packets := make(chan map[string]json.RawMessage, 1)
		pings := 0
		peer := desktopTestPeer{packets: packets, heartbeat: func() error {
			pings++
			select {
			case packets <- map[string]json.RawMessage{"type": json.RawMessage(`"pong"`)}:
			default:
			}
			return nil
		}}
		parent, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		_, err := peer.await(parent, "mesh", 50*time.Millisecond, time.Millisecond, true)
		if !errors.Is(err, context.DeadlineExceeded) || parent.Err() != nil || pings == 0 {
			t.Fatal("heartbeats extended the operation deadline", pings, err)
		}
	})
	t.Run("blocked-heartbeat-is-interrupted", func(t *testing.T) {
		reader, writer := io.Pipe()
		defer reader.Close()
		defer writer.Close()
		peer := desktopTestPeer{heartbeat: func() error { _, err := writer.Write([]byte("ping")); return err }, interrupt: func(err error) { _ = writer.CloseWithError(err) }}
		parent, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		_, err := peer.await(parent, "mesh", 30*time.Millisecond, time.Millisecond, true)
		if !errors.Is(err, context.DeadlineExceeded) || parent.Err() != nil {
			t.Fatal("blocked heartbeat escaped the operation deadline", err)
		}
	})
}
