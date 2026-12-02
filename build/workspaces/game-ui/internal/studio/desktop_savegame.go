package studioapp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"vibereal.studio/editor/internal/enginewire"
	"vibereal.studio/editor/internal/gameidentity"
)

// This admission rule is temporary while the complete checkpoint/restore and
// runtime-template capability are being connected. Never drop an authored
// identity to produce an apparently successful game without its saves.
const savegameRuntimeUnavailable = "세이브게임 설정을 포함한 프로젝트는 현재 개발본에서 편집·저장만 할 수 있습니다. 전체 진행 복원과 게임 템플릿 연결이 끝나기 전에는 플레이·게임 내보내기를 지원하지 않습니다."

func (p GameProject) checkSavegameRuntime() error {
	if p.Identity != nil {
		return errors.New(savegameRuntimeUnavailable)
	}
	return nil
}

type projectSaveReceipt struct {
	RequestID       string `json:"requestId"`
	ProjectRevision string `json:"projectRevision"`
	Type            string `json:"type"`
}

func isProjectSaveCommand(kind string) bool {
	return kind == "projectSaveSet" || kind == "projectSaveFork"
}

func (p GameProject) projectSaveState() fields {
	id, enabled, dataVersion := "", false, uint32(1)
	if p.Identity != nil {
		id, _ = p.Identity.GameID.String()
		enabled, dataVersion = p.Identity.SaveEnabled, p.Identity.DataVersion
	}
	return fields{
		"configured": p.Identity != nil, "gameId": id,
		"saveEnabled": enabled, "dataVersion": dataVersion,
		"runtimeSupported": false, "message": savegameRuntimeUnavailable,
		"support": fields{"fileFormat": gameSaveFileVersion, "settingsVersion": 1,
			"manualSlots": 3, "automaticSlots": 1, "maxDataVersion": uint64(1<<32 - 1)},
	}
}

func validateProjectSaveCommandPacket(raw []byte, kind string) error {
	if !isProjectSaveCommand(kind) {
		return nil
	}
	if err := validateGameUIUnicode(raw); err != nil {
		return fmt.Errorf("세이브게임 설정 요청의 문자열을 확인하세요: %w", err)
	}
	if kind == "projectSaveFork" {
		var request struct {
			Type                string          `json:"type"`
			IPC                 desktopMetadata `json:"ipc"`
			BaseProjectRevision string          `json:"baseProjectRevision"`
			SaveRequestID       string          `json:"saveRequestId"`
		}
		return decodeRequired(raw, &request, "type", "ipc", "baseProjectRevision", "saveRequestId")
	}
	var request struct {
		Type                string          `json:"type"`
		IPC                 desktopMetadata `json:"ipc"`
		BaseProjectRevision string          `json:"baseProjectRevision"`
		SaveRequestID       string          `json:"saveRequestId"`
		SaveEnabled         bool            `json:"saveEnabled"`
		DataVersion         uint32          `json:"dataVersion"`
	}
	if err := decodeRequired(raw, &request, "type", "ipc", "baseProjectRevision", "saveRequestId", "saveEnabled", "dataVersion"); err != nil {
		return err
	}
	if request.DataVersion == 0 {
		return errors.New("세이브 데이터 버전은 1~4294967295의 정수여야 합니다.")
	}
	return nil
}

// Only explicit enablement and a distinct-game fork mint an ID here. Opening,
// renaming, ordinary edits and gameplay New Game/restart never call New.
// The candidate ID is not published until the existing project commit succeeds.
func (d *desktop) setProjectSave(op desktopInput) error {
	if !isProjectSaveCommand(op.Type) || !enginewire.ValidID(op.SaveRequestID) || op.BaseProjectRevision == "" {
		return errors.New("세이브게임 설정 요청 번호와 프로젝트 수정 번호가 필요합니다.")
	}
	if op.BaseProjectRevision != d.projectRevision {
		return errors.New("프로젝트가 변경되었습니다. 세이브게임 설정 초안을 보관하고 최신 내용을 다시 확인하세요.")
	}
	if d.app.game != nil {
		return errors.New("배포 게임에서는 프로젝트의 세이브게임 설정을 변경할 수 없습니다.")
	}
	if d.run != "" || d.wantPlay {
		return errors.New("플레이를 중지한 뒤 세이브게임 설정을 변경하세요.")
	}
	next := d.project.editable()
	if op.Type == "projectSaveSet" {
		if op.SaveEnabled == nil || op.SaveDataVersion == nil || *op.SaveDataVersion == 0 {
			return errors.New("세이브 사용 여부와 1~4294967295의 데이터 버전이 필요합니다.")
		}
		if next.Identity == nil && !*op.SaveEnabled {
			// A legacy document stays byte-for-byte legacy until first enablement.
			// A nondefault version cannot silently disappear on this no-op path.
			if *op.SaveDataVersion != 1 {
				return errors.New("세이브를 처음 활성화할 때 데이터 버전을 설정하세요.")
			}
		} else {
			if next.Identity == nil {
				id, err := gameidentity.New()
				if err != nil {
					return fmt.Errorf("게임 식별자를 만들 수 없습니다: %w", err)
				}
				next.Identity = &gameidentity.Settings{Version: 1, GameID: id}
			}
			next.Identity.SaveEnabled = *op.SaveEnabled
			next.Identity.DataVersion = *op.SaveDataVersion
		}
	} else {
		if op.SaveEnabled != nil || op.SaveDataVersion != nil {
			return errors.New("별도 게임 분기 요청에는 세이브 설정 변경을 함께 보낼 수 없습니다.")
		}
		id, err := gameidentity.New()
		if err != nil {
			return fmt.Errorf("별도 게임 식별자를 만들 수 없습니다: %w", err)
		}
		if next.Identity == nil {
			next.Identity = &gameidentity.Settings{Version: 1, DataVersion: 1}
		}
		next.Identity.GameID = id
	}
	next.promoteVersion()
	if err := next.validate(); err != nil {
		return err
	}
	raw, err := next.portable()
	if err != nil {
		return err
	}
	d.saveReceipt = &projectSaveReceipt{RequestID: op.SaveRequestID, Type: op.Type}
	defer func() { d.saveReceipt = nil }()
	if bytes.Equal(raw, d.document) {
		d.state("세이브게임 설정 변경 사항이 없습니다.")
		return nil
	}
	message := "세이브게임 설정을 저장했습니다."
	if op.Type == "projectSaveFork" {
		message = "별도 게임 식별자로 분기했습니다. 기존 게임의 저장 슬롯은 유지됩니다."
	}
	return d.commit(next, message, op.Type)
}

func (d *desktop) projectSaveNotice(raw []byte, message string) {
	notice := fields{"type": "notice", "message": message}
	if props, err := objectFields(raw); err == nil {
		var id string
		if json.Unmarshal(props["saveRequestId"], &id) == nil && enginewire.ValidID(id) {
			notice["saveRequestId"] = id
		}
	}
	d.send(notice)
}

// Resolve only; creating/opening directories belongs to the host-owned store.
// Never derive this from the mutable project title, executable or run scratch.
func defaultGameSaveRoot() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(base) {
		return "", errors.New("운영체제의 사용자 데이터 폴더가 절대 경로가 아닙니다.")
	}
	return filepath.Join(base, "Vibereal", "Savegames", "v1"), nil
}
