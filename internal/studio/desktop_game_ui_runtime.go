package studioapp

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"math"

	"vibereal.studio/editor/internal/enginehost"
	"vibereal.studio/editor/internal/enginewire"
)

// This is the private runtime connection. Product admission remains in
// checkGameUIRuntime until native authoring, GPU and export acceptance is done.
func (d *desktop) runtimeUIStart() (*enginewire.GameUIStart, error) {
	ui := d.project.UI
	if ui == nil {
		return nil, nil
	}
	metadata, err := gameUIImageMetadata(ui)
	if err != nil {
		return nil, err
	}
	definitions, err := d.project.gameStateCatalog()
	if err != nil {
		return nil, err
	}
	if err := validateProjectGameState(d.gameState, definitions); err != nil {
		return nil, err
	}
	values := map[string]json.RawMessage{}
	for key, raw := range d.gameState {
		// The UI can display a public game variable owned by another level.
		// Actor references, enum state and general collections are not UI bindings.
		if len(definitions[key].Options) > 0 {
			continue
		}
		switch definitions[key].Type {
		case "number", "boolean", "string":
			values[key] = append(json.RawMessage(nil), raw...)
		case "array":
			if gameUIStringListVariable(definitions[key]) {
				if _, err := parseGameUIStringList(raw); err == nil {
					values[key] = append(json.RawMessage(nil), raw...)
				}
			}
		}
	}
	sizes := make(map[string]enginewire.GameUIImageSize, len(metadata))
	for id, info := range metadata {
		sizes[id] = enginewire.GameUIImageSize{Width: info.Width, Height: info.Height, FileBytes: info.FileBytes, RGBABytes: info.RGBABytes}
	}
	phase := d.runtimeUIPhase
	if phase == "" {
		phase = "playing"
		if uiHasTitle(ui, d.playLevel) {
			phase = "title"
		}
	}
	if phase == "title" && !uiHasTitle(ui, d.playLevel) {
		return nil, errors.New("시작 레벨에 적용되는 타이틀 화면이 없습니다.")
	}
	raw, err := json.Marshal(ui)
	if err != nil {
		return nil, err
	}
	return &enginewire.GameUIStart{Version: 1, UI: raw, ImageSizes: sizes, Phase: phase,
		Viewport: enginewire.GameUIViewport{Width: float64(ui.ReferenceSize[0]), Height: float64(ui.ReferenceSize[1]), Revision: 1}, GameState: values}, nil
}

func uiHasTitle(ui *GameUI, level string) bool {
	for _, screen := range ui.Screens {
		if screen.Role != "title" {
			continue
		}
		if len(screen.Levels) == 0 {
			return true
		}
		for _, id := range screen.Levels {
			if id == level {
				return true
			}
		}
	}
	return false
}

func (v *desktopRuntimeVisit) acceptUIViewport(viewport *enginewire.GameUIViewport) error {
	if v.ui == nil {
		if viewport != nil {
			return errors.New("UI가 없는 방문에 UI 화면 크기를 보냈습니다.")
		}
		return nil
	}
	if viewport == nil || viewport.Revision != 1 || math.IsNaN(viewport.Width) || math.IsNaN(viewport.Height) || viewport.Width < 1 || viewport.Height < 1 || viewport.Width > 16384 || viewport.Height > 16384 {
		return errors.New("게임 UI를 준비한 실제 화면 크기와 초기 번호가 필요합니다.")
	}
	v.ui.Viewport = *viewport
	return nil
}

func (d *desktop) receiveRuntimeUI(raw []byte, kind string) error {
	var command json.RawMessage
	var viewport enginewire.UIViewport
	var epoch string
	var revision uint64
	if kind == "runtimeUICommand" {
		var envelope struct{ Command json.RawMessage }
		if err := enginewire.Decode(raw, &envelope, "type command ipc", "type command ipc"); err != nil {
			return err
		}
		encoded, err := enginewire.Marshal(enginewire.UICommand{Version: enginewire.Version, Type: "uiCommand", Command: envelope.Command}, enginewire.MaxInputBytes)
		if err != nil {
			return err
		}
		parsed, err := enginewire.ParseUICommand(encoded)
		if err != nil {
			return err
		}
		command = parsed.Command
		var identity struct {
			VisitEpoch       string
			ResourceRevision uint64
		}
		if err := json.Unmarshal(command, &identity); err != nil {
			return err
		}
		epoch, revision = identity.VisitEpoch, identity.ResourceRevision
	} else if kind == "runtimeUIViewport" {
		var envelope struct {
			VisitEpoch       string `json:"visitEpoch"`
			ResourceRevision uint64 `json:"resourceRevision"`
			ViewportRevision uint64 `json:"viewportRevision"`
			Width, Height    float64
		}
		if err := enginewire.Decode(raw, &envelope, "type visitEpoch resourceRevision viewportRevision width height ipc", "type visitEpoch resourceRevision viewportRevision width height ipc"); err != nil {
			return err
		}
		viewport = enginewire.UIViewport{Version: enginewire.Version, Type: "uiViewport", VisitEpoch: envelope.VisitEpoch, ResourceRevision: envelope.ResourceRevision, ViewportRevision: envelope.ViewportRevision, Width: envelope.Width, Height: envelope.Height}
		encoded, err := enginewire.Marshal(viewport, enginewire.MaxInputBytes)
		if err != nil {
			return err
		}
		if _, err := enginewire.ParseUIViewport(encoded); err != nil {
			return err
		}
		epoch, revision = viewport.VisitEpoch, viewport.ResourceRevision
	} else {
		return errors.New("알 수 없는 게임 UI 입력입니다.")
	}
	v := d.runtimeVisit
	// Obsolete native input must never consume the new visit's sequence.
	if v == nil || v.ui == nil || epoch != v.epoch || revision != v.revision {
		return nil
	}
	if d.run == "" {
		// No button can refer to a displayed engine frame before Start, but
		// resource preparation can overlap a real native window resize.
		if command == nil && d.wantPlay {
			if old := v.pendingUIViewport; old != nil {
				if viewport.ViewportRevision < old.ViewportRevision || viewport.ViewportRevision == old.ViewportRevision && viewport != *old {
					return errors.New("준비 중 게임 UI 화면 크기의 순서가 올바르지 않습니다.")
				}
			}
			v.pendingUIViewport = &viewport
		}
		return nil
	}
	if command != nil {
		return d.app.hostEngine.UICommand(d.run, command)
	}
	return d.app.hostEngine.UIViewport(d.run, viewport)
}

func (d *desktop) readRuntimeUI(id string, stream *enginehost.Stream) {
	defer stream.Close()
	for {
		raw, err := stream.Next(d.ctx)
		if err != nil {
			d.post(taskResult{kind: "exit", run: id, message: "엔진 프로세스가 종료되었습니다."})
			return
		}
		d.post(taskResult{kind: "runtimeUI", run: id, raw: raw})
	}
}

func (d *desktop) finishRuntimeUI(result taskResult) {
	if result.run != d.run || d.runtimeVisit == nil || d.runtimeVisit.ui == nil {
		return
	}
	packet, err := enginewire.ParsePacket(result.raw)
	if err != nil {
		if d.failSavegameRestoreRun(result.run, "게임 UI 출력 오류 · "+err.Error()) {
			return
		}
		d.stop()
		d.state("게임 UI 출력 오류 · " + err.Error())
		return
	}
	if packet.Type == "error" {
		if d.failSavegameRestoreRun(result.run, packet.Message) {
			return
		}
		d.stop()
		d.state(packet.Message)
		return
	}
	v := d.runtimeVisit
	if packet.Type == "uiAck" {
		d.send(fields{"type": "runtimeUIAck", "visitEpoch": v.epoch, "resourceRevision": v.revision, "ack": packet.Ack})
		var receipt struct{ Status, Message string }
		_ = json.Unmarshal(packet.Ack, &receipt)
		if receipt.Status == "failed" {
			if d.failSavegameRestoreRun(result.run, "게임 UI 행동 실패 · "+receipt.Message) {
				return
			}
			d.stop()
			d.state("게임 UI 행동 실패 · " + receipt.Message)
		}
		return
	}
	var frame struct {
		Portal           *Portal
		Visit            json.RawMessage
		PlayTime         float64
		Registry         *enginewire.ActorRegistrySnapshot
		VisitEpoch       string
		ResourceRevision uint64
		UI               struct {
			Phase      string
			Transition *struct{ Intent string }
		}
	}
	if err := json.Unmarshal(packet.Frame, &frame); err != nil {
		if d.failSavegameRestoreRun(result.run, "게임 UI 프레임을 읽을 수 없습니다.") {
			return
		}
		d.stop()
		d.state("게임 UI 프레임을 읽을 수 없습니다.")
		return
	}
	if frame.Registry != nil {
		boundary := enginewire.CaptureBoundary{VisitEpoch: v.epoch, ResourceRevision: v.revision, Session: frame.Registry.Session, LevelID: frame.Registry.LevelID, Revision: frame.Registry.Revision, NextGeneration: frame.Registry.NextGeneration}
		v.lastBoundary = &boundary
	}
	d.runtimeUIPhase = frame.UI.Phase
	if frame.UI.Transition != nil && frame.UI.Transition.Intent != "portal" {
		if err := d.resetRuntimeUI(frame.UI.Transition.Intent); err != nil {
			d.stop()
			d.state("게임 UI 전환 실패 · " + err.Error())
		}
		return
	}
	if frame.Portal != nil {
		// A title action may request a portal before the first world start.
		// Enter gameplay there; manual pause survives ordinary level changes.
		if d.runtimeUIPhase == "title" {
			d.runtimeUIPhase = "playing"
		}
		d.finish(taskResult{kind: "portal", run: result.run, portal: frame.Portal, visit: frame.Visit, playTime: frame.PlayTime})
		return
	}
	outgoing := result.raw
	if requestID := d.noteSavegameRestoreHostFrame(result.run, frame.VisitEpoch, frame.ResourceRevision); requestID != "" {
		annotated, err := savegameRestoreFramePacket(outgoing, requestID)
		if err != nil {
			if d.failSavegameRestoreRun(result.run, err.Error()) {
				return
			}
		} else {
			outgoing = annotated
		}
	}
	d.send(outgoing)
}

func (d *desktop) resetRuntimeUI(intent string) error {
	phase := "playing"
	switch intent {
	case "newGame", "restart":
	case "returnToTitle":
		phase = "title"
		if d.project.UI == nil || !uiHasTitle(d.project.UI, d.project.StartLevelID) {
			return errors.New("시작 레벨에 적용되는 타이틀 화면이 없습니다.")
		}
	default:
		return errors.New("지원하지 않는 게임 UI 전환입니다.")
	}
	// ACK has already crossed the same ordered desktop queue before this
	// cancellation. A new logical game discards all prior visits and globals.
	focusPaused := d.held.Paused
	d.stop()
	d.held.Paused = focusPaused
	d.runtimeUIPhase = phase
	d.playOrigin = d.project.StartLevelID
	d.logicalSession = rand.Text()
	d.visits = make(map[string]json.RawMessage)
	return d.enterLevel(d.project.StartLevelID, nil)
}
