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

const Version = enginewire.Version
const MaxJobBytes = enginewire.MaxJobRequestBytes

func Job(files fs.FS, in io.Reader, out io.Writer) error {
	return JobWithProgress(files, in, out, nil)
}

func JobWithProgress(files fs.FS, in io.Reader, out io.Writer, progressOut io.Writer) error {
	data, err := enginewire.ReadDocument(in, MaxJobBytes)
	var request enginewire.JobRequest
	if err == nil {
		request, err = enginewire.ParseJob(data)
	}
	response := enginewire.JobResult{Version: Version, Type: "jobResult", ID: request.ID}
	if err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		defer cancel()
		var job struct{ Kind string }
		_ = json.Unmarshal(request.Request, &job)
		var report func(string, int, int) bool
		var progressErr error
		if job.Kind == "obj" && progressOut != nil {
			report = func(stage string, completed, total int) bool {
				message := enginewire.JobProgress{Version: Version, Type: "jobProgress", ID: request.ID, Stage: stage, Completed: completed, Total: total}
				if writeErr := enginewire.Write(progressOut, message, enginewire.MaxJobProgressBytes); writeErr != nil {
					progressErr = writeErr
					return false
				}
				return true
			}
		}
		response.Result, err = runJobWithProgress(ctx, files, request.Request, job.Kind, report)
		if progressErr != nil {
			err = progressErr
		}
	}
	if err != nil {
		response.Error = enginewire.Message(errors.New(message(err)))
		response.Result = nil
	}
	if _, err := enginewire.Marshal(response, enginewire.MaxJobResponseBytes-1); err != nil {
		response.Result = nil
		response.Error = enginewire.Message(err)
	}
	return enginewire.Write(out, response, enginewire.MaxJobResponseBytes)
}

// A single writer serializes ready/frames/errors. Invalid input cannot race a
// frame's encoder; cancellation interrupts script loading and simulation.
type output struct {
	mu       sync.Mutex
	writer   io.Writer
	seq      int64
	terminal bool
}

func (o *output) ready() error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.terminal {
		return context.Canceled
	}
	return enginewire.Write(o.writer, enginewire.ReadyMessage(), enginewire.MaxFrameBytes)
}
func (o *output) frame(frame json.RawMessage) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.terminal {
		return context.Canceled
	}
	if o.seq >= enginewire.MaxSequence {
		return errors.New("엔진 프레임 순서 한도를 초과했습니다.")
	}
	o.seq++
	limit := enginewire.MaxFrameBytes
	var fields map[string]json.RawMessage
	if json.Unmarshal(frame, &fields) == nil && fields["ui"] != nil {
		limit = enginewire.MaxPacketBytes
	}
	return enginewire.Write(o.writer, enginewire.Packet{Version: Version, Type: "frame", Seq: o.seq, Frame: frame}, limit)
}
func (o *output) uiAck(ack json.RawMessage) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.terminal {
		return context.Canceled
	}
	if o.seq >= enginewire.MaxSequence {
		return errors.New("엔진 출력 순서 한도를 초과했습니다.")
	}
	o.seq++
	return enginewire.Write(o.writer, enginewire.Packet{Version: Version, Type: "uiAck", Seq: o.seq, Ack: ack}, enginewire.MaxUIAckBytes)
}
func (o *output) fail(err error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.terminal {
		return
	}
	o.terminal = true
	o.seq++
	_ = enginewire.Write(o.writer, enginewire.Packet{Version: Version, Type: "error", Seq: o.seq, Message: enginewire.Message(errors.New(message(err)))}, enginewire.MaxFrameBytes)
}

// EOF cancels the VM even during script loading or initial scene construction.
// The process owner closes the OS pipes when Run returns. A blocked output does
// not prevent the reader from noticing that the host has gone away.
func Run(files fs.FS, in io.Reader, out io.Writer) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if closer, ok := in.(io.Closer); ok {
		defer closer.Close()
	}
	reader := bufio.NewReaderSize(in, 8192)
	wire := &output{writer: out}
	first, err := enginewire.ReadLine(reader, enginewire.MaxStartWithRestoreBytes)
	if err != nil {
		if !errors.Is(err, io.EOF) {
			wire.fail(err)
		}
		return err
	}
	start, err := enginewire.ValidateStart(first)
	if err != nil {
		wire.fail(err)
		return err
	}
	if start.UI != nil {
		return runUI(ctx, cancel, files, start, reader, wire)
	}
	queue := &runtimeInputQueue{ready: make(chan struct{}, 1)}
	end := make(chan error, 1)
	go func() { end <- readRuntimeInputs(ctx, reader, queue, false) }()
	result := make(chan error, 1)
	go func() { result <- simulate(ctx, files, start, queue, wire) }()
	select {
	case err := <-result:
		cancel()
		if err != nil && !errors.Is(err, context.Canceled) {
			wire.fail(err)
		}
		return err
	case err := <-end:
		cancel()
		if errors.Is(err, io.EOF) {
			return nil
		}
		wire.fail(err)
		return err
	}
}

func simulate(ctx context.Context, files fs.FS, start enginewire.Start, queue *runtimeInputQueue, out *output) error {
	validator, err := enginewire.NewFrameValidator(start)
	if err != nil {
		return err
	}
	scripts := []string{"scene/transforms.js", "scene/value_types.js", "scene/components.js", "scene/format.js"}
	if len(start.Lifecycle) > 0 {
		scripts = append(scripts, "scene/runtime_programs.js", "runtime/actors.js", "runtime/simulation_lifecycle.js")
	}
	scripts = append(scripts, "vendor/cannon.min.js", "physics.js", "runtime/behavior.js", "runtime/simulation.js")
	if start.CheckpointBasis != nil {
		scripts = append(scripts, "runtime/checkpoint_codec.js", "runtime/checkpoint_identity.js", "runtime/checkpoint_bundle.js")
	}
	vm, err := newVM(ctx, files, scripts...)
	if err != nil {
		return err
	}
	init, err := function(vm, `s=>{const r=JSON.parse(s),{arrivalGateId,visit,gameState,...authored}=r.scene;
		// Authoring validation always runs before the separately validated compiled program.
		const projectVersion=r.authoringProjectVersion||13,authoring={projectVersion};
		if(projectVersion>=17)authoring.componentTypes=[];
		const scene=VibeEngine.validate(authored,r.projectFunctions,authoring);
		let projectFunctions=r.projectFunctions,lifecycle=r.lifecycle;
		if(lifecycle&&Object.hasOwn(lifecycle,'behavior')){
			const program=lifecycle.behavior.version===2
				?VibeRuntimePrograms.validate(lifecycle.behavior,scene.objects,lifecycle.prototypes)
				:VibeComponents.runtimeLogic(lifecycle.behavior.logic,scene.objects,lifecycle.behavior.projectFunctions,lifecycle.prototypes);
			scene.logic=program.logic;projectFunctions=program.projectFunctions;
			const {behavior,...context}=lifecycle;lifecycle={...context,...(behavior.version===2?{programs:program.programs}:{})};
		}
		const restoreSource={...scene};delete restoreSource.arrivalGateId;delete restoreSource.visit;delete restoreSource.gameState;
		if(Object.hasOwn(r.scene,'arrivalGateId'))scene.arrivalGateId=arrivalGateId;
		if(Object.hasOwn(r.scene,'visit'))scene.visit=visit;
		if(Object.hasOwn(r.scene,'gameState'))scene.gameState=gameState;
		if(r.restoreCandidate){
			const restore=r.restoreCandidate;
			if(!r.checkpointBasis||restore.targetSession!==lifecycle.config.session||restore.basis?.identity?.contentHash!==r.checkpointBasis.contentHash||
				restore.basis?.declarations?.contentHash!==r.checkpointBasis.contentHash||restore.basis.identity.levels?.[0]?.catalogHash!==r.checkpointBasis.catalogHash)
				throw new Error('전체 복원 후보와 새 실행 기준이 다릅니다.');
			const basis=VibeCheckpointIdentity.createBasis(restore.basis.identity);
			const declarations=VibeCheckpointIdentity.createBindingBasis(basis,restore.basis.declarations);
			const context={config:lifecycle.config,prototypes:lifecycle.prototypes,programs:lifecycle.programs,...(lifecycle.renderBudget?{renderBudget:lifecycle.renderBudget}:{})};
			const token=VibeWorldCheckpoint.prepare({checkpoint:restore.checkpoint,source:restoreSource,context,basis,declarations,
				targetSession:restore.targetSession,portalCatalog:restore.portalCatalog,projectFunctions,debugger:r.debugger,
				...(restore.migrationPlan?{migrationPlan:restore.migrationPlan,fromDataVersion:restore.fromDataVersion,toDataVersion:restore.toDataVersion}:{})});
			try{const candidate=VibeWorldCheckpoint.consumeCandidate(token);return {world:candidate.world,inputBaseline:candidate.inputBaseline};}
			catch(error){VibeWorldCheckpoint.disposeCandidate(token);throw error;}
		}
		return VibeSimulation.create(scene,r.colliders,projectFunctions,lifecycle,{debugger:r.debugger})}`)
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
	sim := initialized
	inputBaseline := vm.ToValue(nil)
	if start.RestoreCandidate != nil {
		candidate := initialized.ToObject(vm)
		sim = candidate.Get("world")
		inputBaseline = candidate.Get("inputBaseline")
	}
	vm.Set("simulation", sim)
	vm.Set("restoreInputBaseline", inputBaseline)
	capture, err := newCaptureProcessor(vm, sim, start)
	if err != nil {
		return err
	}
	var processedInputSeq int64
	setInput, err := function(vm, `s=>{const input=JSON.parse(s),baseline=restoreInputBaseline;if(baseline){input.jump+=baseline.jump;input.interact+=baseline.interact;}simulation.input(input)}`)
	if err != nil {
		return err
	}
	tick, err := function(vm, `(dt,visitEpoch,resourceRevision)=>{simulation.advance(dt);const frame=simulation.snapshot();
		if(visitEpoch){frame.visitEpoch=visitEpoch;frame.resourceRevision=resourceRevision;}
		return JSON.stringify(frame)}`)
	if err != nil {
		return err
	}
	if err = out.ready(); err != nil {
		return err
	}
	clock := time.NewTicker(time.Second / 30)
	defer clock.Stop()
	last := time.Now()
	for {
		now := time.Now()
		snap, err := tick(goja.Undefined(), vm.ToValue(now.Sub(last).Seconds()), vm.ToValue(start.VisitEpoch), vm.ToValue(start.ResourceRevision))
		last = now
		if err != nil {
			return err
		}
		frame := json.RawMessage(snap.String())
		if len(frame) > enginewire.MaxFrameBytes {
			return errors.New("엔진 프레임 크기 한도를 초과했습니다.")
		}
		if err = validator.Validate(frame); err != nil {
			return err
		}
		if err = out.frame(frame); err != nil {
			return err
		}
	wait:
		for {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-queue.ready:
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
					}
					if err != nil {
						return err
					}
				}
			case <-clock.C:
				break wait
			}
		}
	}
}
