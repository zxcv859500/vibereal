package studioapp

import (
	"context"
	"encoding/json"
	"errors"

	"vibereal.studio/editor/internal/enginewire"
)

type gameUIPreviewResult struct {
	generation                                          uint64
	requestID, projectRevision, screenID, draftRevision string
	projection                                          enginewire.GameUIProjection
	err                                                 error
}

type gameUIPreviewWork struct {
	generation                                          uint64
	requestID, projectRevision, screenID, draftRevision string
	width, height                                       float64
	project                                             GameProject
	variables                                           map[string]json.RawMessage
}

// Preview never edits the document or starts the gameplay engine. Validation,
// PNG inspection and the supervised layout job run outside the host event loop.
func (d *desktop) previewGameUI(op desktopInput) (err error) {
	defer func() {
		if err != nil && enginewire.ValidID(op.UIRequestID) {
			packet := fields{"type": "gameUIPreview", "uiRequestId": op.UIRequestID, "projectRevision": op.BaseProjectRevision, "screenId": op.ScreenID, "error": enginewire.Message(err)}
			if enginewire.ValidID(op.UIDraftRevision) {
				packet["draftRevision"] = op.UIDraftRevision
			}
			d.send(packet)
		}
	}()
	if op.BaseProjectRevision == "" || op.BaseProjectRevision != d.projectRevision {
		return errors.New("프로젝트가 변경되었습니다. 최신 수정 번호로 게임 UI 미리보기를 다시 요청하세요.")
	}
	if !enginewire.ValidID(op.UIRequestID) || !enginewire.ValidID(op.ScreenID) ||
		!within(op.UIWidth, 1, 16384) || !within(op.UIHeight, 1, 16384) || op.UIVariables == nil {
		return errors.New("게임 UI 미리보기의 요청 번호·화면·크기·변수 값을 확인하세요.")
	}
	if err := enginewire.ValidateGameUIProjectionVariables(op.UIVariables); err != nil {
		return err
	}
	if op.UIScreen != nil && (!enginewire.ValidID(op.UIDraftRevision) || op.UIScreen.ID != op.ScreenID) || op.UIScreen == nil && op.UIDraftRevision != "" {
		return errors.New("게임 UI 초안에는 같은 화면 ID와 유효한 초안 수정 번호가 필요합니다.")
	}
	if op.UIVersion != nil && (!validGameUIVersion(*op.UIVersion) || *op.UIVersion < gameUIActionsVersion || op.UIScreen == nil) {
		return errors.New("uiVersion:2, 3 또는 4는 화면 초안 미리보기에만 지정할 수 있습니다.")
	}
	project := d.project.editable()
	if op.UIScreen != nil {
		// A new screen can be previewed before the first save. This promotion
		// affects only the worker snapshot, not the document or undo history.
		if project.UI == nil {
			project.UI = newGameUILibrary(GameUIReferenceSize{1280, 720})
		}
		if err := applyGameUIAuthoringVersion(project.UI, op.UIVersion); err != nil {
			return err
		}
		draft := cloneGameUI(&GameUI{Screens: []GameUIScreen{*op.UIScreen}}).Screens[0]
		position := -1
		for i, screen := range project.UI.Screens {
			if screen.ID == op.ScreenID {
				position = i
				break
			}
		}
		if position < 0 {
			project.UI.Screens = append(project.UI.Screens, draft)
		} else {
			project.UI.Screens[position] = draft
		}
		project.promoteVersion()
	} else {
		found := false
		if project.UI != nil {
			for _, screen := range project.UI.Screens {
				if screen.ID == op.ScreenID {
					found = true
					break
				}
			}
		}
		if !found {
			return errors.New("미리 볼 게임 UI 화면을 찾을 수 없습니다.")
		}
	}
	if d.uiPreviewGeneration >= enginewire.ActorRegistryMaxSafeInteger {
		return errors.New("게임 UI 미리보기 요청 한도를 초과했습니다. 프로젝트를 저장하고 앱을 다시 실행하세요.")
	}
	if d.cancelUIPreview != nil {
		d.cancelUIPreview()
	}
	d.uiPreviewGeneration++
	variables := make(map[string]json.RawMessage, len(op.UIVariables))
	for name, value := range op.UIVariables {
		variables[name] = append(json.RawMessage(nil), value...)
	}
	work := &gameUIPreviewWork{generation: d.uiPreviewGeneration, requestID: op.UIRequestID, projectRevision: d.projectRevision,
		screenID: op.ScreenID, draftRevision: op.UIDraftRevision, width: op.UIWidth, height: op.UIHeight, project: project, variables: variables}
	if d.uiPreviewActive != nil {
		// Preview requests may be coalesced. The active validation/PNG decode must
		// finish before the newest waiting request starts, even after cancel.
		d.uiPreviewPending = work
	} else {
		d.launchGameUIPreview(work)
	}
	return nil
}

func (d *desktop) launchGameUIPreview(work *gameUIPreviewWork) {
	ctx, cancel := context.WithCancel(d.ctx)
	d.cancelUIPreview = cancel
	d.uiPreviewActive = work
	d.uiPreviewWorkers.Add(1)
	result := gameUIPreviewResult{generation: work.generation, requestID: work.requestID, projectRevision: work.projectRevision, screenID: work.screenID, draftRevision: work.draftRevision}
	go func() {
		defer d.uiPreviewWorkers.Done()
		defer cancel()
		result.projection, result.err = d.app.projectGameUI(ctx, work.project, work.screenID, work.width, work.height, work.variables)
		// Canceled work also signals completion so the single waiting slot can
		// advance. post exits without publication when the desktop is closing.
		d.post(taskResult{kind: "gameUIPreview", uiPreview: &result})
	}()
}

func (d *desktop) finishGameUIPreview(result *gameUIPreviewResult) {
	active := d.uiPreviewActive
	if result == nil || active == nil || result.generation != active.generation || result.requestID != active.requestID || result.projectRevision != active.projectRevision || result.screenID != active.screenID || result.draftRevision != active.draftRevision {
		return
	}
	d.uiPreviewActive = nil
	d.cancelUIPreview = nil
	if result.generation == d.uiPreviewGeneration && result.projectRevision == d.projectRevision {
		packet := fields{"type": "gameUIPreview", "uiRequestId": result.requestID, "projectRevision": result.projectRevision, "screenId": result.screenID}
		if result.draftRevision != "" {
			packet["draftRevision"] = result.draftRevision
		}
		if result.err != nil {
			packet["error"] = enginewire.Message(result.err)
		} else {
			packet["projection"] = result.projection
		}
		d.send(packet)
	}
	if pending := d.uiPreviewPending; pending != nil {
		d.uiPreviewPending = nil
		if pending.projectRevision == d.projectRevision && d.ctx.Err() == nil {
			d.launchGameUIPreview(pending)
		}
	}
}
