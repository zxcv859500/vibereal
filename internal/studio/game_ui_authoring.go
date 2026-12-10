package studioapp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"vibereal.studio/editor/internal/enginewire"
)

type gameUIReceipt struct {
	RequestID       string `json:"requestId"`
	Type            string `json:"type"`
	ProjectRevision string `json:"projectRevision"`
	ScreenID        string `json:"screenId,omitempty"`
	ImageID         string `json:"imageId,omitempty"`
}

var gameUIAuthoringFields = map[string]string{
	"gameUIInitialize":   "referenceSize",
	"gameUIReferenceSet": "referenceSize",
	"gameUIScreenSet":    "screen mode",
	"gameUIScreenDelete": "screenId",
	"gameUIImageImport":  "path name",
	"gameUIImageReplace": "imageId path",
	"gameUIImageRename":  "imageId name",
	"gameUIImageDelete":  "imageId",
	"gameUIImageGet":     "imageId",
}

func isGameUIAuthoringCommand(kind string) bool { _, ok := gameUIAuthoringFields[kind]; return ok }

func newGameUILibrary(reference GameUIReferenceSize) *GameUI {
	return &GameUI{Version: gameUIVersion, ReferenceSize: reference, Images: []GameUIImage{}, Screens: []GameUIScreen{}}
}

// Only the accepted command's state carries its receipt. The host fills the
// newly persisted project revision while constructing that state packet.
func (d *desktop) handleGameUIAuthoring(op desktopInput) error {
	if !isGameUIAuthoringCommand(op.Type) {
		return errors.New("지원하지 않는 게임 UI 작성 명령입니다.")
	}
	if !enginewire.ValidID(op.UIRequestID) || op.BaseProjectRevision == "" {
		return errors.New("게임 UI 요청 번호와 프로젝트 수정 번호가 필요합니다.")
	}
	if op.BaseProjectRevision != d.projectRevision {
		return errors.New("프로젝트가 변경되었습니다. 게임 UI 초안을 보관하고 최신 수정 번호로 다시 적용하세요.")
	}
	if d.app.game != nil {
		return errors.New("배포 게임에서는 게임 UI 제작 명령을 사용할 수 없습니다.")
	}
	if op.Type == "gameUIImageGet" {
		return d.getGameUIImage(op)
	}
	if d.run != "" || d.wantPlay {
		return errors.New("플레이를 중지하면 게임 UI를 편집할 수 있습니다.")
	}
	next := d.project.editable()
	receipt := &gameUIReceipt{RequestID: op.UIRequestID, Type: op.Type}
	switch op.Type {
	case "gameUIInitialize":
		if next.UI != nil {
			return errors.New("게임 UI 라이브러리가 이미 있습니다.")
		}
		if op.UIReferenceSize == nil {
			return errors.New("게임 UI 기준 화면 크기가 필요합니다.")
		}
		next.UI = newGameUILibrary(*op.UIReferenceSize)
	case "gameUIReferenceSet":
		if next.UI == nil || op.UIReferenceSize == nil {
			return errors.New("게임 UI 라이브러리와 기준 화면 크기가 필요합니다.")
		}
		next.UI.ReferenceSize = *op.UIReferenceSize
		for i := range next.UI.Screens {
			for j := range next.UI.Screens[i].Nodes {
				if next.UI.Screens[i].Nodes[j].ID == next.UI.Screens[i].Root {
					next.UI.Screens[i].Nodes[j].Rect.Size = GameUIVec2{float64((*op.UIReferenceSize)[0]), float64((*op.UIReferenceSize)[1])}
				}
			}
		}
	case "gameUIScreenSet":
		if op.UIScreen == nil || !enginewire.ValidID(op.UIScreen.ID) || op.Mode != "create" && op.Mode != "replace" {
			return errors.New("게임 UI 화면과 create 또는 replace 모드가 필요합니다.")
		}
		if next.UI == nil {
			if op.Mode != "create" {
				return errors.New("수정할 게임 UI 화면이 없습니다.")
			}
			next.UI = newGameUILibrary(GameUIReferenceSize{1280, 720})
		}
		if err := applyGameUIAuthoringVersion(next.UI, op.UIVersion); err != nil {
			return err
		}
		index := slices.IndexFunc(next.UI.Screens, func(screen GameUIScreen) bool { return screen.ID == op.UIScreen.ID })
		if op.Mode == "create" && index >= 0 {
			return errors.New("같은 ID의 게임 UI 화면이 이미 있습니다.")
		}
		if op.Mode == "replace" && index < 0 {
			return errors.New("수정할 게임 UI 화면을 찾을 수 없습니다.")
		}
		// Native drafts are caller-owned, so even nested bindings/rect/style
		// pointers must be copied before a successful commit publishes them.
		copy := cloneGameUI(&GameUI{Screens: []GameUIScreen{*op.UIScreen}}).Screens[0]
		if index < 0 {
			next.UI.Screens = append(next.UI.Screens, copy)
		} else {
			next.UI.Screens[index] = copy
		}
		receipt.ScreenID = copy.ID
	case "gameUIScreenDelete":
		if next.UI == nil || !enginewire.ValidID(op.ScreenID) {
			return errors.New("삭제할 게임 UI 화면을 선택하세요.")
		}
		index := slices.IndexFunc(next.UI.Screens, func(screen GameUIScreen) bool { return screen.ID == op.ScreenID })
		if index < 0 {
			return errors.New("삭제할 게임 UI 화면을 찾을 수 없습니다.")
		}
		next.UI.Screens = append(next.UI.Screens[:index], next.UI.Screens[index+1:]...)
		receipt.ScreenID = op.ScreenID
	default:
		id, err := editGameUIImage(&next, op)
		if err != nil {
			return err
		}
		receipt.ImageID = id
	}
	next.promoteVersion()
	if err := next.validate(); err != nil {
		return err
	}
	raw, err := next.portable()
	if err != nil {
		return err
	}
	d.uiReceipt = receipt
	defer func() { d.uiReceipt = nil }()
	if bytes.Equal(raw, d.document) {
		d.state("게임 UI 변경 사항이 없습니다.")
		return nil
	}
	return d.commit(next, "게임 UI 변경 사항을 저장했습니다.", op.Type)
}

func (d *desktop) gameUINotice(raw []byte, message string) {
	notice := fields{"type": "notice", "message": message}
	// A duplicate/ambiguous ID must not acknowledge an unrelated draft. Other
	// rejected fields may still carry one valid request ID for native recovery.
	if props, err := enginewire.Object(raw, "", ""); err == nil {
		var id string
		if json.Unmarshal(props["uiRequestId"], &id) == nil && enginewire.ValidID(id) {
			notice["uiRequestId"] = id
		}
	}
	d.send(notice)
}

func validateGameUIAuthoringPacket(raw []byte, kind string) error {
	extra, ok := gameUIAuthoringFields[kind]
	if !ok {
		return fmt.Errorf("지원하지 않는 게임 UI 명령 %s입니다.", kind)
	}
	if err := validateGameUIUnicode(raw); err != nil {
		return err
	}
	names := "type ipc baseProjectRevision uiRequestId " + extra
	allowed := names
	if kind == "gameUIScreenSet" {
		allowed += " uiVersion"
	}
	if err := gameUIObject(raw, allowed, names); err != nil {
		return err
	}
	var request struct {
		Type      string               `json:"type"`
		IPC       desktopMetadata      `json:"ipc"`
		Revision  string               `json:"baseProjectRevision"`
		RequestID string               `json:"uiRequestId"`
		Screen    *GameUIScreen        `json:"screen"`
		Mode      string               `json:"mode"`
		ScreenID  string               `json:"screenId"`
		Reference *GameUIReferenceSize `json:"referenceSize"`
		ImageID   string               `json:"imageId"`
		Path      string               `json:"path"`
		Name      string               `json:"name"`
		UIVersion *int                 `json:"uiVersion"`
	}
	if err := json.Unmarshal(raw, &request); err != nil {
		return err
	}
	if request.Type != kind || !enginewire.ValidID(request.RequestID) || request.Revision == "" {
		return errors.New("게임 UI 작성 명령의 종류·요청 번호·프로젝트 수정 번호를 확인하세요.")
	}
	if request.UIVersion != nil && (!validGameUIVersion(*request.UIVersion) || *request.UIVersion < gameUIActionsVersion) {
		return errors.New("화면 작성의 uiVersion은 명시적 UI 형식 2 또는 3이어야 합니다.")
	}
	return nil
}
