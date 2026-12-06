package enginechild

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"

	"github.com/dop251/goja"
	"vibereal.studio/editor/internal/enginewire"
)

// A capture cache belongs to one VM owner loop. Only the result body is cached:
// output.capture assigns a new global output sequence to every exact retry.
type captureProcessor struct {
	vm        *goja.Runtime
	read      goja.Callable
	readWorld goja.Callable
	start     enginewire.Start
	request   enginewire.CaptureRequest
	body      json.RawMessage
}

func newCaptureProcessor(vm *goja.Runtime, world goja.Value, start enginewire.Start, runtime ...goja.Value) (*captureProcessor, error) {
	factory, err := function(vm, `world=>()=>{
		if(typeof world.generationOrigins!=='function')return JSON.stringify({supported:false});
		// One synchronous owner-loop callback; no advance/start/dispatch between
		// the registry and history reads. The registry remains internal here.
		const registry=world.snapshot().registry,history=world.generationOrigins();
		return JSON.stringify({supported:true,registry,history});
	}`)
	if err != nil {
		return nil, err
	}
	value, err := factory(goja.Undefined(), world)
	if err != nil {
		return nil, err
	}
	read, ok := goja.AssertFunction(value)
	if !ok {
		return nil, errors.New("실행 이력 캡처 함수를 준비하지 못했습니다.")
	}
	processor := &captureProcessor{vm: vm, read: read, start: start}
	if start.CheckpointBasis != nil {
		factory, err := function(vm, `(world,runtime,contentHash,catalogHash)=>identityLevels=>{
			if(typeof globalThis.VibeWorldCheckpoint?.capture!=='function')throw Error('world checkpoint unavailable');
			return globalThis.VibeWorldCheckpoint.capture({world,runtime,contentHash,catalogHash,identityLevels:JSON.parse(identityLevels)});
		}`)
		if err != nil {
			return nil, err
		}
		var uiRuntime goja.Value = vm.ToValue(nil)
		if len(runtime) != 0 {
			uiRuntime = runtime[0]
		}
		value, err := factory(goja.Undefined(), world, uiRuntime, vm.ToValue(start.CheckpointBasis.ContentHash), vm.ToValue(start.CheckpointBasis.CatalogHash))
		if err != nil {
			return nil, err
		}
		processor.readWorld, _ = goja.AssertFunction(value)
		if processor.readWorld == nil {
			return nil, errors.New("전체 세계 캡처 함수를 준비하지 못했습니다.")
		}
	}
	return processor, nil
}

func sameCaptureRequest(a, b enginewire.CaptureRequest) bool {
	return a.RequestID == b.RequestID && a.Purpose == b.Purpose && a.AfterInputSeq == b.AfterInputSeq && a.Boundary == b.Boundary && bytes.Equal(a.IdentityLevels, b.IdentityLevels)
}

func (p *captureProcessor) process(ctx context.Context, raw json.RawMessage, processed int64, out *output) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	request, err := enginewire.ParseCaptureInput(raw)
	if err != nil {
		return err // Malformed protocol remains fatal, not an unavailable capture.
	}
	if len(p.body) > 0 && request.RequestID == p.request.RequestID {
		if !sameCaptureRequest(request, p.request) {
			return errors.New("같은 캡처 요청 ID의 내용이 바뀌었습니다.")
		}
		return out.capture(ctx, p.body)
	}
	result := enginewire.CaptureResult{
		RequestID: request.RequestID, Purpose: request.Purpose,
		ProcessedInputSeq: processed, Boundary: request.Boundary, Status: "error",
	}
	fail := func(code, message string) {
		result.Code, result.Message = code, message
		result.Status, result.Payload = "error", nil
	}
	switch {
	case request.AfterInputSeq > processed:
		// Waiting here would deadlock the FIFO behind the very barrier being
		// serviced. Report the actual watermark without fabricating future input.
		fail("input-sequence", "캡처 기준 입력이 아직 처리되지 않았습니다.")
	case len(p.start.Lifecycle) == 0:
		fail("unsupported-source", "이 실행은 생성 이력 캡처를 지원하지 않습니다.")
	case request.Purpose == enginewire.WorldCheckpointPurpose && (p.start.CheckpointBasis == nil || p.readWorld == nil):
		fail("unsupported-source", "이 실행은 전체 세계 캡처를 지원하지 않습니다.")
	case request.Boundary.VisitEpoch != p.start.VisitEpoch || request.Boundary.ResourceRevision != p.start.ResourceRevision:
		fail("stale-boundary", "캡처 요청이 현재 방문 또는 자원과 다릅니다.")
	case request.Purpose == enginewire.CapturePurpose:
		value, readErr := p.read(goja.Undefined())
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if readErr != nil {
			fail("capture-unavailable", "확정된 실행 이력을 지금 캡처할 수 없습니다.")
		} else {
			var captured struct {
				Supported bool `json:"supported"`
				Registry  struct {
					Session        string `json:"session"`
					LevelID        string `json:"levelId"`
					Revision       uint64 `json:"revision"`
					NextGeneration uint64 `json:"nextGeneration"`
				} `json:"registry"`
				History json.RawMessage `json:"history"`
			}
			if err := json.Unmarshal([]byte(value.String()), &captured); err != nil {
				fail("capture-unavailable", "실행 이력 캡처 결과를 확인할 수 없습니다.")
			} else if !captured.Supported {
				fail("unsupported-source", "이 실행은 생성 이력 캡처를 지원하지 않습니다.")
			} else {
				actual := enginewire.CaptureBoundary{
					VisitEpoch: p.start.VisitEpoch, ResourceRevision: p.start.ResourceRevision,
					Session: captured.Registry.Session, LevelID: captured.Registry.LevelID,
					Revision: captured.Registry.Revision, NextGeneration: captured.Registry.NextGeneration,
				}
				if actual != request.Boundary {
					fail("stale-boundary", "캡처 기준 등록부가 현재 상태와 다릅니다.")
				} else if len(captured.History) == 0 || len(captured.History) > enginewire.MaxGenerationHistoryBytes {
					fail("bounds", "생성 이력 캡처 크기 한도를 초과했습니다.")
				} else {
					result.Status, result.Code, result.Message = "ok", "", ""
					result.Payload = &enginewire.CapturePayload{History: captured.History}
				}
			}
		}
	default:
		value, readErr := p.readWorld(goja.Undefined(), vmString(p, request.IdentityLevels))
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if readErr != nil {
			fail("capture-unavailable", "확정된 전체 세계를 지금 캡처할 수 없습니다.")
		} else {
			checkpoint := value.String()
			if len(checkpoint) == 0 || len(checkpoint) > enginewire.MaxWorldCheckpointBytes {
				fail("bounds", "전체 세계 캡처 크기 한도를 초과했습니다.")
			} else {
				result.Status, result.Code, result.Message = "ok", "", ""
				result.Payload = &enginewire.CapturePayload{Checkpoint: checkpoint}
			}
		}
	}
	body, err := json.Marshal(result)
	if err != nil {
		return err
	}
	if _, err := enginewire.ParseCaptureResult(body); err != nil {
		// Generated history that cannot pass the bounded result schema is not a
		// reason to stop ordinary play or return an apparently complete history.
		fail("bounds", "생성 이력 캡처 결과의 형식 또는 한도를 확인하세요.")
		body, err = json.Marshal(result)
		if err != nil {
			return err
		}
		if _, err := enginewire.ParseCaptureResult(body); err != nil {
			return err
		}
	}
	p.request, p.body = request, body
	return out.capture(ctx, body)
}

func (o *output) capture(ctx context.Context, result json.RawMessage) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if o.terminal {
		return context.Canceled
	}
	if o.seq >= enginewire.MaxSequence {
		return errors.New("엔진 출력 순서 한도를 초과했습니다.")
	}
	o.seq++
	packet := enginewire.Packet{Version: Version, Type: "captureResult", Seq: o.seq, Result: result}
	limit := enginewire.MaxCapturePacketBytes
	if parsed, err := enginewire.ParseCaptureResult(result); err == nil && parsed.Purpose == enginewire.WorldCheckpointPurpose {
		limit = enginewire.MaxWorldCheckpointPacketBytes
	}
	return enginewire.Write(o.writer, packet, limit)
}

// vmString creates a fresh Goja string value through a processor-owned VM
// captured by the world callable. Raw request bytes are data, never source.
func vmString(p *captureProcessor, raw json.RawMessage) goja.Value {
	return p.vm.ToValue(string(raw))
}
