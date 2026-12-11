package enginechild

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"time"

	"github.com/dop251/goja"
	"vibereal.studio/editor/internal/enginewire"
)

func runUI(ctx context.Context, cancel context.CancelFunc, files fs.FS, start enginewire.Start, reader *bufio.Reader, out *output) error {
	queue := &runtimeInputQueue{ready: make(chan struct{}, 1)}
	end := make(chan error, 1)
	go func() { end <- readRuntimeInputs(ctx, reader, queue, true) }()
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

func simulateUI(ctx context.Context, files fs.FS, start enginewire.Start, queue *runtimeInputQueue, out *output) error {
	validator, err := enginewire.NewFrameValidator(start)
	if err != nil {
		return err
	}
	scripts := []string{"scene/transforms.js", "scene/value_types.js", "scene/components.js", "scene/format.js", "scene/runtime_programs.js", "runtime/actors.js", "runtime/simulation_lifecycle.js", "vendor/cannon.min.js", "physics.js", "runtime/behavior.js", "runtime/simulation.js", "game-ui/layout.js", "game-ui/runtime.js"}
	if start.CheckpointBasis != nil {
		scripts = append(scripts, "runtime/checkpoint_codec.js", "runtime/checkpoint_identity.js", "runtime/checkpoint_bundle.js")
	}
	vm, err := newVM(ctx, files, scripts...)
	if err != nil {
		return err
	}
	init, err := function(vm, `s=>{const r=JSON.parse(s),{arrivalGateId,visit,gameState,...authored}=r.scene;
		const scene=VibeEngine.validate(authored,r.projectFunctions),context=r.lifecycle;
		const compiled=VibeRuntimePrograms.validate(context.behavior,scene.objects,context.prototypes);
		scene.logic=compiled.logic;
		const restoreSource={...scene};delete restoreSource.arrivalGateId;delete restoreSource.visit;delete restoreSource.gameState;
		if(Object.hasOwn(r.scene,'arrivalGateId'))scene.arrivalGateId=arrivalGateId;
		if(Object.hasOwn(r.scene,'visit'))scene.visit=visit;
		if(Object.hasOwn(r.scene,'gameState'))scene.gameState=gameState;
		const {behavior,...lifecycle}=context;
		if(r.restoreCandidate){
			const restore=r.restoreCandidate;
			if(!r.checkpointBasis||restore.targetSession!==context.config.session||restore.basis?.identity?.contentHash!==r.checkpointBasis.contentHash||
				restore.basis?.declarations?.contentHash!==r.checkpointBasis.contentHash||restore.basis.identity.levels?.[0]?.catalogHash!==r.checkpointBasis.catalogHash)
				throw new Error('전체 복원 후보와 새 실행 기준이 다릅니다.');
			const basis=VibeCheckpointIdentity.createBasis(restore.basis.identity);
			const declarations=VibeCheckpointIdentity.createBindingBasis(basis,restore.basis.declarations);
			const runtimeConfig={ui:r.ui.ui,imageSizes:r.ui.imageSizes,phase:r.ui.phase,gameState:r.ui.gameState,
				levelId:context.config.levelId,visitEpoch:r.visitEpoch,resourceRevision:r.resourceRevision,compiledActions:compiled.uiActions};
			const owner={visitEpoch:r.visitEpoch,resourceRevision:r.resourceRevision,viewport:r.ui.viewport};
			const restoreContext={config:lifecycle.config,prototypes:lifecycle.prototypes,programs:compiled.programs,...(lifecycle.renderBudget?{renderBudget:lifecycle.renderBudget}:{})};
			const token=VibeWorldCheckpoint.prepare({checkpoint:restore.checkpoint,source:restoreSource,context:restoreContext,basis,declarations,
				targetSession:restore.targetSession,portalCatalog:restore.portalCatalog,projectFunctions:compiled.projectFunctions,ui:{config:runtimeConfig,owner},debugger:r.debugger,
				...(restore.migrationPlan?{migrationPlan:restore.migrationPlan,fromDataVersion:restore.fromDataVersion,toDataVersion:restore.toDataVersion}:{})});
			try{const restored=VibeWorldCheckpoint.consumeCandidate(token);return {runtime:restored.runtime,world:restored.world,inputBaseline:restored.inputBaseline,phase:restored.runtime.snapshot(r.ui.viewport.width,r.ui.viewport.height,r.ui.viewport.revision).ui.phase};}
			catch(error){VibeWorldCheckpoint.disposeCandidate(token);throw error;}
		}
		const world=VibeSimulation.create(scene,r.colliders,compiled.projectFunctions,{...lifecycle,programs:compiled.programs},{deferStart:true,debugger:r.debugger});
		try{const runtime=VibeGameUIRuntime.create({ui:r.ui.ui,imageSizes:r.ui.imageSizes,phase:r.ui.phase,gameState:r.ui.gameState,
			levelId:context.config.levelId,visitEpoch:r.visitEpoch,resourceRevision:r.resourceRevision,compiledActions:compiled.uiActions},world);return {runtime,world,phase:r.ui.phase};}
		catch(error){world.dispose();throw error;}}`)
	if err != nil {
		return err
	}
	maxStart := enginewire.MaxStartWithHistoryBytes
	if start.RestoreCandidate != nil {
		maxStart = enginewire.MaxStartWithRestoreBytes
	}
	raw, err := enginewire.Marshal(start, maxStart-1)
	if err != nil {
		return err
	}
	initialized, err := init(goja.Undefined(), vm.ToValue(string(raw)))
	if err != nil {
		return err
	}
	// The world stays private to this owner loop; UI frames/projections retain
	// their existing schema and never transport the history ledger.
	bundle := initialized.ToObject(vm)
	vm.Set("gameUIRuntime", bundle.Get("runtime"))
	if start.RestoreCandidate != nil {
		vm.Set("restoreInputBaseline", bundle.Get("inputBaseline"))
	} else {
		vm.Set("restoreInputBaseline", vm.ToValue(nil))
	}
	capture, err := newCaptureProcessor(vm, bundle.Get("world"), start, bundle.Get("runtime"))
	if err != nil {
		return err
	}
	var processedInputSeq int64
	setInput, err := function(vm, `s=>{const input=JSON.parse(s),baseline=restoreInputBaseline;if(baseline){input.jump+=baseline.jump;input.interact+=baseline.interact;}gameUIRuntime.input(input)}`)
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
	phase := bundle.Get("phase").String()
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
					if err == nil {
						processedInputSeq = processedInputSequence(item.raw)
					}
				case "capture":
					err = capture.process(ctx, item.raw, processedInputSeq, out)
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
