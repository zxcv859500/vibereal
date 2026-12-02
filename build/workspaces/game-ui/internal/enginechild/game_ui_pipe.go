package enginechild

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"sync"
	"time"

	"github.com/dop251/goja"
	"vibereal.studio/editor/internal/enginewire"
)

type uiQueuedInput struct {
	kind string
	raw  json.RawMessage
}
type uiInputQueue struct {
	mu    sync.Mutex
	items []uiQueuedInput
	ready chan struct{}
}

func (q *uiInputQueue) push(kind string, raw json.RawMessage) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	item := uiQueuedInput{kind, raw}
	if n := len(q.items); n > 0 && (kind == "input" || kind == "uiViewport") && q.items[n-1].kind == kind {
		q.items[n-1] = item
	} else {
		if len(q.items) >= 64 {
			return errors.New("UI 입력 대기 한도를 초과했습니다.")
		}
		q.items = append(q.items, item)
	}
	select {
	case q.ready <- struct{}{}:
	default:
	}
	return nil
}
func (q *uiInputQueue) pop() (uiQueuedInput, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.items) == 0 {
		return uiQueuedInput{}, false
	}
	item := q.items[0]
	q.items[0] = uiQueuedInput{}
	q.items = q.items[1:]
	return item, true
}

func runUI(ctx context.Context, cancel context.CancelFunc, files fs.FS, start enginewire.Start, reader *bufio.Reader, out *output) error {
	queue := &uiInputQueue{ready: make(chan struct{}, 1)}
	end := make(chan error, 1)
	go func() {
		var last enginewire.InputState
		for {
			raw, err := enginewire.ReadLine(reader, enginewire.MaxInputBytes)
			if err != nil {
				end <- err
				return
			}
			fields, err := enginewire.Object(raw, "", "type")
			if err != nil {
				end <- err
				return
			}
			var kind string
			_ = json.Unmarshal(fields["type"], &kind)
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
			case "uiCommand":
				_, err = enginewire.ParseUICommand(raw)
			case "uiViewport":
				_, err = enginewire.ParseUIViewport(raw)
			default:
				err = errors.New("게임 UI 방문의 입력 종류를 확인하세요.")
			}
			if err == nil {
				err = queue.push(kind, raw)
			}
			if err != nil {
				end <- err
				return
			}
			if ctx.Err() != nil {
				return
			}
		}
	}()
	result := make(chan error, 1)
	go func() { result <- simulateUI(ctx, files, start, queue, out) }()
	select {
	case err := <-result:
		cancel()
		if err != nil && !errors.Is(err, context.Canceled) {
			out.fail(err)
		}
		return err
	case err := <-end:
		cancel()
		if errors.Is(err, io.EOF) {
			return nil
		}
		out.fail(err)
		return err
	}
}

func simulateUI(ctx context.Context, files fs.FS, start enginewire.Start, queue *uiInputQueue, out *output) error {
	validator, err := enginewire.NewFrameValidator(start)
	if err != nil {
		return err
	}
	vm, err := newVM(ctx, files, "scene/transforms.js", "scene/components.js", "scene/format.js", "scene/runtime_programs.js", "runtime/actors.js", "runtime/simulation_lifecycle.js", "vendor/cannon.min.js", "physics.js", "runtime/behavior.js", "runtime/simulation.js", "game-ui/layout.js", "game-ui/runtime.js")
	if err != nil {
		return err
	}
	init, err := function(vm, `s=>{const r=JSON.parse(s),{arrivalGateId,visit,gameState,...authored}=r.scene;
		const scene=VibeEngine.validate(authored,r.projectFunctions),context=r.lifecycle;
		const compiled=VibeRuntimePrograms.validate(context.behavior,scene.objects,context.prototypes);
		scene.logic=compiled.logic;
		if(Object.hasOwn(r.scene,'arrivalGateId'))scene.arrivalGateId=arrivalGateId;
		if(Object.hasOwn(r.scene,'visit'))scene.visit=visit;
		if(Object.hasOwn(r.scene,'gameState'))scene.gameState=gameState;
		const {behavior,...lifecycle}=context;
		const world=VibeSimulation.create(scene,r.colliders,compiled.projectFunctions,{...lifecycle,programs:compiled.programs},{deferStart:true});
		try{return VibeGameUIRuntime.create({ui:r.ui.ui,imageSizes:r.ui.imageSizes,phase:r.ui.phase,gameState:r.ui.gameState,
			levelId:context.config.levelId,visitEpoch:r.visitEpoch,resourceRevision:r.resourceRevision,compiledActions:compiled.uiActions},world);}
		catch(error){world.dispose();throw error;}}`)
	if err != nil {
		return err
	}
	raw, err := enginewire.Marshal(start, enginewire.MaxStartBytes)
	if err != nil {
		return err
	}
	runtime, err := init(goja.Undefined(), vm.ToValue(string(raw)))
	if err != nil {
		return err
	}
	vm.Set("gameUIRuntime", runtime)
	setInput, err := function(vm, `s=>gameUIRuntime.input(JSON.parse(s))`)
	if err != nil {
		return err
	}
	apply, err := function(vm, `s=>JSON.stringify(gameUIRuntime.apply(JSON.parse(s)))`)
	if err != nil {
		return err
	}
	advance, err := function(vm, `dt=>gameUIRuntime.advance(dt)`)
	if err != nil {
		return err
	}
	snapshot, err := function(vm, `(w,h,revision,epoch,resource)=>{const {world,ui}=gameUIRuntime.snapshot(w,h,revision);return JSON.stringify({...world,visitEpoch:epoch,resourceRevision:resource,ui});}`)
	if err != nil {
		return err
	}
	viewport := start.UI.Viewport
	publish := func() error {
		value, err := snapshot(goja.Undefined(), vm.ToValue(viewport.Width), vm.ToValue(viewport.Height), vm.ToValue(viewport.Revision), vm.ToValue(start.VisitEpoch), vm.ToValue(start.ResourceRevision))
		if err != nil {
			return err
		}
		frame := json.RawMessage(value.String())
		if err := validator.Validate(frame); err != nil {
			return err
		}
		return out.frame(frame)
	}
	if err := out.ready(); err != nil {
		return err
	}
	if err := publish(); err != nil {
		return err
	}
	clock := time.NewTicker(time.Second / 30)
	defer clock.Stop()
	last := time.Now()
	phase := start.UI.Phase
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-clock.C:
			now := time.Now()
			_, err = advance(goja.Undefined(), vm.ToValue(now.Sub(last).Seconds()))
			last = now
			if err == nil {
				err = publish()
			}
			if err != nil {
				return err
			}
		case <-queue.ready:
			// Bound each dispatch batch, allowing cancellation and timer service
			// even when the reader continuously refills the FIFO.
			for count := 0; count < 64; count++ {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				item, ok := queue.pop()
				if !ok {
					break
				}
				switch item.kind {
				case "input":
					_, err = setInput(goja.Undefined(), vm.ToValue(string(item.raw)))
				case "uiViewport":
					var value enginewire.UIViewport
					value, err = enginewire.ParseUIViewport(item.raw)
					if err == nil {
						err = validator.RegisterUIViewport(value)
					}
					if err == nil {
						viewport = enginewire.GameUIViewport{Width: value.Width, Height: value.Height, Revision: value.ViewportRevision}
						err = publish()
					}
				case "uiCommand":
					var value enginewire.UICommand
					value, err = enginewire.ParseUICommand(item.raw)
					if err == nil {
						err = validator.RegisterUICommand(value.Command)
					}
					if err == nil {
						var result goja.Value
						result, err = apply(goja.Undefined(), vm.ToValue(string(value.Command)))
						if err == nil {
							ack := json.RawMessage(result.String())
							err = validator.ValidateUIAck(ack)
							if err == nil {
								err = out.uiAck(ack)
							}
							if err == nil {
								var state struct{ Phase, Status string }
								_ = json.Unmarshal(ack, &state)
								if state.Phase != phase || state.Status == "transition" || state.Status == "failed" {
									last = time.Now()
								}
								phase = state.Phase
								err = publish()
							}
						}
					}
				}
				if err != nil {
					return err
				}
			}
		}
	}
}
