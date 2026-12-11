package studioapp

import (
	"bytes"
	"encoding/json"
	"errors"
)

const gameUIRuntimeUnavailable = "프로젝트 형식 13의 네이티브 게임 UI 지원은 개발 중입니다. 편집기 내 플레이와 네이티브 게임 내보내기는 지원하지 않습니다."

// The authoring version is deliberately ahead of the playable template version.
// Never strip the UI or silently run the underlying world as the entire game.
func (p GameProject) checkGameUIRuntime() error {
	if p.Version >= 13 || p.UI != nil {
		return errors.New(gameUIRuntimeUnavailable)
	}
	return nil
}

func (p GameProject) gameUIState() fields {
	return fields{
		"gameUI": cloneGameUI(p.UI),
		"gameUISupport": fields{
			"authoringFormat": gameUIActionsVersion, "projectVersion": 13,
			"dataEditing": true, "nativeAuthoring": false, "runtime": false,
			"projectionPreview": true,
			"screenEditing":     true, "imageLibrary": true,
			"requestBytes": desktopRequestBytes, "message": gameUIRuntimeUnavailable,
		},
		"nativeExportSupported": p.checkGameUIRuntime() == nil && p.checkSavegameTemplateRuntime() == nil,
		"playSupported":         p.checkGameUIRuntime() == nil && p.checkSavegameRuntime() == nil,
	}
}

// Development IPC transaction, to be used by the native screen editor later.
// It uses the existing request limit. The native screen/image commands avoid
// re-sending the PNG library when editing one screen or importing an image.
func (d *desktop) setGameUI(op desktopInput) error {
	if op.BaseProjectRevision == "" || op.BaseProjectRevision != d.projectRevision {
		return errors.New("프로젝트가 변경되었습니다. 게임 UI 초안을 보관하고 최신 수정 번호로 다시 적용하세요.")
	}
	if len(op.GameUI) == 0 || bytes.Equal(bytes.TrimSpace(op.GameUI), []byte("null")) {
		return errors.New("게임 UI 설계 객체가 필요합니다.")
	}
	var ui GameUI
	if err := json.Unmarshal(op.GameUI, &ui); err != nil {
		return err
	}
	next := d.project.editable()
	next.UI = cloneGameUI(&ui)
	next.promoteVersion()
	if err := next.validate(); err != nil {
		return err
	}
	raw, err := next.portable()
	if err != nil {
		return err
	}
	if bytes.Equal(raw, d.document) {
		d.state("게임 UI 변경 사항이 없습니다.")
		return nil
	}
	return d.commit(next, "게임 UI 설계를 저장했습니다.", "gameUISet")
}

func validateGameUICommandPacket(raw []byte, kind string) error {
	if isGameUIAuthoringCommand(kind) {
		return validateGameUIAuthoringPacket(raw, kind)
	}
	if kind == "gameUIPreview" {
		if err := gameUIObject(raw, "type ipc baseProjectRevision uiRequestId screenId width height variables screen draftRevision uiVersion", "type ipc baseProjectRevision uiRequestId screenId width height variables"); err != nil {
			return err
		}
		var request struct {
			Type                string                     `json:"type"`
			IPC                 desktopMetadata            `json:"ipc"`
			BaseProjectRevision string                     `json:"baseProjectRevision"`
			RequestID           string                     `json:"uiRequestId"`
			ScreenID            string                     `json:"screenId"`
			Width               float64                    `json:"width"`
			Height              float64                    `json:"height"`
			Variables           map[string]json.RawMessage `json:"variables"`
			Screen              *GameUIScreen              `json:"screen"`
			DraftRevision       *string                    `json:"draftRevision"`
			UIVersion           *int                       `json:"uiVersion"`
		}
		if err := decodeRequired(raw, &request, "type", "ipc", "baseProjectRevision", "uiRequestId", "screenId", "width", "height", "variables"); err != nil {
			return err
		}
		if (request.Screen == nil) != (request.DraftRevision == nil) {
			return errors.New("게임 UI 미리보기 초안에는 screen과 draftRevision이 함께 필요합니다.")
		}
		if request.DraftRevision != nil && (!idPattern.MatchString(*request.DraftRevision) || request.Screen.ID != request.ScreenID) {
			return errors.New("게임 UI 미리보기 초안의 화면 ID와 수정 번호를 확인하세요.")
		}
		if request.UIVersion != nil && (!validGameUIVersion(*request.UIVersion) || *request.UIVersion < gameUIActionsVersion || request.Screen == nil) {
			return errors.New("uiVersion:2~5는 화면 초안 미리보기에만 지정할 수 있습니다.")
		}
		return nil
	}
	if kind != "gameUISet" {
		return nil
	}
	var request struct {
		Type                string          `json:"type"`
		IPC                 desktopMetadata `json:"ipc"`
		BaseProjectRevision string          `json:"baseProjectRevision"`
		GameUI              json.RawMessage `json:"gameUI"`
	}
	return decodeRequired(raw, &request, "type", "ipc", "baseProjectRevision", "gameUI")
}
