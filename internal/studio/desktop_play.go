package studioapp

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"vibereal.studio/editor/internal/enginehost"
	"vibereal.studio/editor/internal/enginewire"
)

func (d *desktop) endRun() {
	if pending := d.pendingPortal; pending != nil {
		pending.cancel()
		d.pendingPortal = nil
	}
	if pending := d.runtimeVisit; pending != nil {
		if pending.cancel != nil {
			pending.cancel()
		}
		d.send(fields{"type": "runtimeCancel", "visitEpoch": pending.epoch, "resourceRevision": pending.revision})
		d.runtimeVisit = nil
	}
	d.wantPlay = false
	d.frames = nil
	if d.run != "" {
		d.app.hostEngine.Stop(d.run)
		d.run = ""
	}
}

// A play visit never changes the authoring level or its on-disk scene.
func (d *desktop) stop() {
	d.cancelSavegameSlotWork()
	hadRuntime := d.runtimeVisit != nil
	d.endRun()
	restore := d.playLevel != "" && d.playLevel != d.project.ActiveLevelID
	d.playLevel, d.playOrigin, d.arrival, d.visits, d.held = "", "", nil, nil, enginehost.Input{}
	d.playSessionStartedAt, d.playSessionBaseMS = time.Time{}, 0
	d.visitHistories = nil
	d.pendingSavegameRestore = nil
	d.activeSavegameRestore = nil
	d.jumpBase = 0
	d.interactBase = 0
	d.gameState = nil
	d.logicalSession = ""
	d.runtimeUIPhase = ""
	d.transitions = levelTransitionBudget{}
	if restore {
		view, err := d.project.view(d.project.ActiveLevelID)
		if err != nil {
			d.notice("편집 장면 복원 실패 · " + err.Error())
			return
		}
		d.scene, err = json.Marshal(view)
		if err != nil {
			d.notice("편집 장면 복원 실패 · " + err.Error())
			return
		}
		d.version++
		d.bake()
	} else if hadRuntime && d.geometry != nil {
		d.send(fields{"type": "mesh", "parts": d.geometry.Parts})
	}
}

func (d *desktop) startPlay(id string) error {
	if d.pendingPlan != nil {
		if d.cancelEdit != nil {
			return errors.New("추가 AI 요청을 마친 뒤 AI 변경안을 적용하거나 폐기하세요.")
		}
		d.planRefineReady = false
		if err := d.sendPlanPreview(d.pendingPlan, nil); err != nil {
			return err
		}
		return errors.New("AI 변경안을 적용하거나 폐기한 뒤 플레이하세요.")
	}
	if err := d.project.checkGameUIRuntime(); err != nil {
		return err
	}
	restore := d.pendingSavegameRestore
	if restore == nil {
		if err := d.project.checkSavegameEditorPlayRuntime(d.document, id); err != nil {
			return err
		}
	} else if err := d.project.checkSavegamePlayRuntime(d.document, restore.LevelID); err != nil {
		return err
	}
	if restore != nil {
		id = restore.LevelID
		d.pendingSavegameRestore = nil
	}
	wasPlaying := d.run != "" || d.wantPlay
	d.stop()
	if d.cancelEdit != nil {
		d.cancelEdit()
		d.cancelEdit = nil
		d.version++
		if d.geometry == nil {
			d.bake()
		}
	}
	if wasPlaying {
		d.state("다시 시작합니다.")
	}
	d.lastPointerInteract = 0
	d.playOrigin = id
	d.activeSavegameRestore = restore
	d.logicalSession = rand.Text()
	d.visits = make(map[string]json.RawMessage)
	d.visitHistories = make(map[string]desktopVisitHistory)
	d.playSessionStartedAt = time.Now()
	if restore != nil {
		d.logicalSession = restore.TargetSession
		d.visits = cloneRawMessageMap(restore.Visits)
		d.visitHistories = cloneDesktopVisitHistoryMap(restore.Histories)
		d.playSessionBaseMS = restore.PlayTimeMS
	}
	return d.enterLevel(id, nil)
}
func (d *desktop) enterLevel(id string, arrival *string) error {
	if d.project.level(id) == nil {
		return errors.New("포탈의 목적지 레벨을 찾을 수 없습니다.")
	}
	view, err := d.project.view(id)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(view)
	if err != nil {
		return err
	}
	previous := d.playLevel
	if previous == "" {
		previous = d.project.ActiveLevelID
	}
	d.endRun()
	d.playLevel, d.arrival, d.wantPlay = id, arrival, true
	d.jumpBase = d.held.Jump
	d.interactBase = d.held.Interact
	if id != previous || d.meshFailed {
		d.scene = raw
		d.version++
		d.bake()
	}
	if d.geometry == nil {
		d.state("레벨을 준비하고 있습니다.")
		return nil
	}
	return d.launchLevel()
}
func (d *desktop) launchLevel() error {
	compiled, err := d.project.compileRuntimeLevel(d.playLevel)
	if err != nil {
		return err
	}
	view := compiled.Scene
	gameState, err := d.gameStateForLevel(d.playLevel)
	if err != nil {
		return err
	}
	scene, err := json.Marshal(view)
	if err != nil {
		return err
	}
	if d.arrival != nil || len(gameState) > 0 || len(d.visits[d.playLevel]) > 0 {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(scene, &fields); err != nil {
			return err
		}
		if d.arrival != nil {
			fields["arrivalGateId"], _ = json.Marshal(*d.arrival)
		}
		if visit := d.visits[d.playLevel]; len(visit) > 0 {
			fields["visit"] = visit
		}
		if len(gameState) > 0 {
			fields["gameState"], _ = json.Marshal(gameState)
		}
		scene, _ = json.Marshal(fields)
	}
	library, err := json.Marshal(nonNilProjectFunctions(compiled.Shared))
	if err != nil {
		return err
	}
	if view.Version >= 4 || d.project.UI != nil || d.project.Identity != nil && d.project.Identity.SaveEnabled {
		return d.prepareRuntime(scene, library, compiled)
	}
	id, err := d.app.hostEngine.StartWithDebuggerAndProjectVersion(scene, d.geometry.Colliders, library, d.debuggerConfiguration(), d.project.Version)
	if err != nil {
		return err
	}
	return d.attachRun(id)
}

func (d *desktop) debuggerConfiguration() *enginewire.DebuggerStart {
	value := d.debuggerStart
	if value.Breakpoints == nil {
		value.Breakpoints = []string{}
	}
	return &value
}

func (d *desktop) attachRun(id string) error {
	stream, err := d.app.hostEngine.Subscribe(id)
	if err != nil {
		d.app.hostEngine.Stop(id)
		return err
	}
	d.run = id
	d.seq = 0
	d.wantPlay = false
	if len(d.held.Keys) > 0 || d.held.Paused || d.held.Debugger != nil || d.held.Jump > d.jumpBase || d.held.Interact > d.interactBase {
		if err := d.forwardInput(); err != nil {
			stream.Close()
			return err
		}
	}
	d.state("플레이")
	if d.runtimeVisit != nil && d.runtimeVisit.ui != nil {
		// One ordered path for both reliable ACKs and frames. Separate frame
		// and result channels could retire a portal before delivering its ACK.
		d.frames = nil
		go d.readRuntimeUI(id, stream)
		return nil
	}
	frames := make(chan taskResult, 1)
	d.frames = frames
	visit := d.runtimeVisit
	go func() {
		defer stream.Close()
		portalPending := false
		for {
			raw, err := stream.Next(d.ctx)
			if err != nil {
				d.post(taskResult{kind: "exit", run: id, message: "엔진 프로세스가 종료되었습니다."})
				return
			}
			var head struct {
				Type, Message string
				Frame         struct {
					Portal           *Portal
					Visit            json.RawMessage
					PlayTime         float64
					Registry         *enginewire.ActorRegistrySnapshot
					VisitEpoch       string
					ResourceRevision uint64
				}
			}
			if json.Unmarshal(raw, &head) != nil {
				continue
			}
			if head.Type == "error" {
				d.post(taskResult{kind: "exit", run: id, message: head.Message})
				return
			}
			if head.Frame.Portal != nil {
				if !portalPending {
					portalPending = true
					d.post(taskResult{kind: "portal", run: id, portal: head.Frame.Portal, visit: head.Frame.Visit, playTime: head.Frame.PlayTime})
				}
				// Keep the subscription alive while history is captured. A
				// protocol/process failure must still reach the owner loop.
				continue
			}
			r := taskResult{run: id, raw: raw, visitEpoch: head.Frame.VisitEpoch, resourceRevision: head.Frame.ResourceRevision}
			if visit != nil && head.Frame.Registry != nil {
				registry := head.Frame.Registry
				boundary := enginewire.CaptureBoundary{VisitEpoch: visit.epoch, ResourceRevision: visit.revision, Session: registry.Session, LevelID: registry.LevelID, Revision: registry.Revision, NextGeneration: registry.NextGeneration}
				r.captureBoundary = &boundary
			}
			select {
			case <-frames:
			default:
			}
			select {
			case frames <- r:
			case <-d.ctx.Done():
				return
			}
		}
	}()
	return nil
}

func (d *desktop) forwardInput() error {
	if d.run == "" {
		return nil
	}
	d.seq++
	input := d.held
	input.Seq = d.seq
	input.Jump = max(0, input.Jump-d.jumpBase)
	input.Interact = max(0, input.Interact-d.interactBase)
	err := d.app.hostEngine.Input(d.run, input)
	if input.Debugger != nil {
		d.held.Debugger = nil
	}
	return err
}

func (d *desktop) receiveInput(op desktopInput) {
	if op.Debugger != nil {
		d.debuggerStart.Breakpoints = slices.Clone(op.Debugger.Breakpoints)
		switch op.Debugger.Command {
		case "pause", "step":
			d.debuggerStart.Paused = true
		case "resume":
			d.debuggerStart.Paused = false
		}
	}
	interact := d.held.Interact
	if op.Interact != nil {
		if !op.Paused {
			interact += *op.Interact - d.lastPointerInteract
		}
		d.lastPointerInteract = *op.Interact
	}
	if !op.Paused && slices.Contains(op.Keys, "KeyE") && !slices.Contains(d.held.Keys, "KeyE") {
		interact++
	}
	d.held = enginehost.Input{Keys: op.Keys, Jump: op.Jump, Interact: interact, Paused: op.Paused, Debugger: op.Debugger}
}
