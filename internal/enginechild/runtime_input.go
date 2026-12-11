package enginechild

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"sync"

	"vibereal.studio/editor/internal/enginewire"
)

type runtimeQueuedInput struct {
	kind string
	raw  json.RawMessage
}

// Both input paths share the same bounded FIFO. Only adjacent state updates
// coalesce; a capture or UI command is an ordering barrier for prior input.
type runtimeInputQueue struct {
	mu    sync.Mutex
	items []runtimeQueuedInput
	ready chan struct{}
}

func (q *runtimeInputQueue) push(kind string, raw json.RawMessage) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	item := runtimeQueuedInput{kind, append(json.RawMessage(nil), raw...)}
	if n := len(q.items); n > 0 && (kind == "input" || kind == "uiViewport") && q.items[n-1].kind == kind {
		coalesce := kind != "input"
		if kind == "input" {
			var previous, next enginewire.Input
			coalesce = json.Unmarshal(q.items[n-1].raw, &previous) == nil && json.Unmarshal(raw, &next) == nil && previous.Debugger == nil && next.Debugger == nil
		}
		if coalesce {
			q.items[n-1] = item
			select {
			case q.ready <- struct{}{}:
			default:
			}
			return nil
		}
	}
	{
		if len(q.items) >= 64 {
			return errors.New("실행 입력 대기 한도를 초과했습니다.")
		}
		q.items = append(q.items, item)
	}
	select {
	case q.ready <- struct{}{}:
	default:
	}
	return nil
}

func (q *runtimeInputQueue) pop() (runtimeQueuedInput, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.items) == 0 {
		return runtimeQueuedInput{}, false
	}
	item := q.items[0]
	q.items[0] = runtimeQueuedInput{}
	q.items = q.items[1:]
	return item, true
}

func readRuntimeInputs(ctx context.Context, reader *bufio.Reader, queue *runtimeInputQueue, ui bool) error {
	var last enginewire.InputState
	for {
		raw, err := enginewire.ReadLine(reader, enginewire.MaxCaptureInputBytes)
		if err != nil {
			return err
		}
		fields, err := enginewire.Object(raw, "", "type")
		if err != nil {
			return err
		}
		var kind string
		if err := json.Unmarshal(fields["type"], &kind); err != nil {
			return err
		}
		switch kind {
		case "input":
			value, e := enginewire.ParseInput(raw, last)
			err = e
			if err == nil {
				if value.Seq <= last.Seq {
					continue
				}
				last = value.InputState
			}
		case "capture":
			_, err = enginewire.ParseCaptureInput(raw)
		case "uiCommand":
			if !ui {
				return errors.New("게임 UI가 없는 실행의 입력 종류를 확인하세요.")
			}
			_, err = enginewire.ParseUICommand(raw)
		case "uiViewport":
			if !ui {
				return errors.New("게임 UI가 없는 실행의 입력 종류를 확인하세요.")
			}
			_, err = enginewire.ParseUIViewport(raw)
		default:
			return errors.New("실행 입력 종류를 확인하세요.")
		}
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := queue.push(kind, raw); err != nil {
			return err
		}
	}
}

// Called only after the VM has consumed a reader-validated input. The reader's
// own watermark may be ahead of the owner loop and must never be acknowledged.
func processedInputSequence(raw json.RawMessage) int64 {
	var value struct {
		Seq int64 `json:"seq"`
	}
	_ = json.Unmarshal(raw, &value)
	return value.Seq
}
