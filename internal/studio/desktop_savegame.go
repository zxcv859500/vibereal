package studioapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"vibereal.studio/editor/internal/enginewire"
	"vibereal.studio/editor/internal/gamebundle"
	"vibereal.studio/editor/internal/gameidentity"
	"vibereal.studio/editor/internal/savegame"
)

// Native templates are rebuilt from the same player source during release.
// Keep export unavailable while embedded binaries still advertise an older
// runtime contract; never drop identity to make such a build appear to work.
const savegameRuntimeUnavailable = "세이브게임 런타임을 포함한 게임 템플릿을 다시 빌드해야 배포 게임에서 저장 슬롯을 사용할 수 있습니다."

func (p GameProject) checkSavegameRuntime() error {
	if err := gameidentity.ValidateSettings(p.Identity); err != nil {
		return err
	}
	if p.Identity != nil && gamebundle.CurrentContract().SavegameRuntimeVersion < 1 {
		return errors.New("편집기 소스에 지원되는 세이브게임 런타임 계약이 없습니다.")
	}
	return nil
}

func (p GameProject) checkSavegameTemplateRuntime() error {
	if err := p.checkSavegameRuntime(); err != nil {
		return err
	}
	if p.Identity != nil && !gamebundle.SupportsSavegameRuntime() {
		return errors.New(savegameRuntimeUnavailable)
	}
	return nil
}

func (p GameProject) checkHTMLSavegameRuntime() error {
	if p.Identity == nil || !p.Identity.SaveEnabled {
		return nil
	}
	runtimeVersion, err := htmlRuntimeProjectVersion(p)
	if err != nil {
		return err
	}
	if runtimeVersion != 13 {
		return errors.New("브라우저 포털 진행 저장은 프로젝트 형식 13에서 사용할 수 있습니다.")
	}
	if p.Identity.Version != gameidentity.SettingsVersion {
		return errors.New("브라우저 포털 진행 저장은 게임 데이터 변환표를 아직 지원하지 않습니다. 변환 설정을 제거하거나 네이티브 플레이어를 사용하세요.")
	}
	return nil
}

const (
	htmlFormat13GameUITitleUnavailable = "HTML Game UI의 새 게임·타이틀 복귀에는 시작 레벨에 적용되는 title 화면이 필요합니다."
)

// Keep the native player gate independent: a project admitted here is not
// admitted by checkGameUIRuntime or the packaged native player.
func (p GameProject) checkHTMLGameRuntime() error {
	runtimeVersion, err := htmlRuntimeProjectVersion(p)
	if err != nil {
		return err
	}
	if runtimeVersion != 13 {
		if err := p.checkGameUIRuntime(); err != nil {
			return err
		}
		if p.Version >= 12 || projectUsesLifecycle(p) {
			return errors.New("프로젝트 형식 12의 생성·actor 기능은 HTML 출력에서 지원하지 않습니다. 네이티브 게임 내보내기를 사용하세요.")
		}
		return nil
	}
	if p.UI != nil {
		startTitle := false
		titleTransition := false
		for _, screen := range p.UI.Screens {
			if screen.Role == "title" && (len(screen.Levels) == 0 || slices.Contains(screen.Levels, p.StartLevelID)) {
				startTitle = true
			}
			for _, node := range screen.Nodes {
				if node.OnClick != nil && node.OnClick.Kind == "intent" && (node.OnClick.Intent == "newGame" || node.OnClick.Intent == "returnToTitle") {
					titleTransition = true
				}
			}
		}
		if titleTransition && !startTitle {
			return errors.New(htmlFormat13GameUITitleUnavailable)
		}
	}
	if err := p.checkHTMLSavegameRuntime(); err != nil {
		return err
	}
	return nil
}

// Browser HTML export shares the format-13 game runtime with projects whose
// later file-format upgrades add portable mesh data, PNG materials, and PCM WAV
// assets. Strip authoring-only format markers at the export boundary, but keep
// the typed assets that the browser runtime can play in the runtime payload.
func htmlRuntimeProjectVersion(p GameProject) (int, error) {
	switch {
	case p.Version >= gameComponentTypesVersion && p.Version <= gameProjectFormatVersion:
		if len(p.ComponentTypes) != 0 {
			return 0, errors.New("HTML 게임은 사용자 정의 컴포넌트 형식 17–24를 아직 지원하지 않습니다.")
		}
		return 13, nil
	default:
		return p.Version, nil
	}
}

func (p GameProject) checkSavegamePlayRuntime(document json.RawMessage, levelID string) error {
	if p.Identity == nil || !p.Identity.SaveEnabled {
		return nil
	}
	if err := gameidentity.ValidateSettings(p.Identity); err != nil {
		return err
	}
	if _, err := compileSavegameRuntime(document, levelID); err != nil {
		return fmt.Errorf("세이브게임 실행 상태를 안전하게 준비할 수 없습니다: %w", err)
	}
	return nil
}

// The editor may start a fresh test-play session for supported save-enabled
// source. The packaged native template must separately advertise this runtime.
func (p GameProject) checkSavegameEditorPlayRuntime(document json.RawMessage, levelID string) error {
	if p.Identity == nil {
		return nil
	}
	return p.checkSavegamePlayRuntime(document, levelID)
}

type projectSaveReceipt struct {
	RequestID       string `json:"requestId"`
	ProjectRevision string `json:"projectRevision"`
	Type            string `json:"type"`
}

type projectSaveSlotSummary struct {
	Slot             string             `json:"slot"`
	Status           string             `json:"status"`
	Revision         string             `json:"revision"`
	CurrentRevision  string             `json:"currentRevision"`
	PreviousRevision string             `json:"previousRevision"`
	Current          *savegame.Metadata `json:"current,omitempty"`
	Previous         *savegame.Metadata `json:"previous,omitempty"`
	Problems         []string           `json:"problems"`
}

type projectSaveSlotsSnapshot struct {
	RequestID string                   `json:"requestId"`
	GameID    string                   `json:"gameId"`
	Slots     []projectSaveSlotSummary `json:"slots"`
	Warnings  []string                 `json:"warnings,omitempty"`
}

type projectSaveSlotReceipt struct {
	RequestID     string   `json:"requestId"`
	Type          string   `json:"type"`
	Slot          string   `json:"slot"`
	IndexRevision string   `json:"indexRevision"`
	Committed     bool     `json:"committed"`
	Durable       bool     `json:"durable"`
	Loaded        bool     `json:"loaded,omitempty"`
	Warnings      []string `json:"warnings"`
}

func (d *desktop) savegameSlotNotice(requestID, message string) {
	if !enginewire.ValidID(requestID) {
		d.notice(message)
		return
	}
	d.send(fields{"type": "notice", "saveRequestId": requestID, "pending": false, "message": message})
}

func validateProjectSaveSlotsCommandPacket(raw []byte, kind string) error {
	if kind != "savegameSlots" && kind != "savegameSlotRecover" && kind != "savegameSlotDelete" &&
		kind != "savegameSlotSave" && kind != "savegameSlotLoad" && kind != "checkpointSave" {
		return nil
	}
	if err := validateGameUIUnicode(raw); err != nil {
		return fmt.Errorf("저장 슬롯 요청의 문자열을 확인하세요: %w", err)
	}
	var requestID, slot, expectedRevision, backupRevision string
	switch kind {
	case "checkpointSave":
		var request struct {
			Type          string          `json:"type"`
			IPC           desktopMetadata `json:"ipc"`
			SaveRequestID string          `json:"saveRequestId"`
		}
		if err := decodeRequired(raw, &request, "type", "ipc", "saveRequestId"); err != nil {
			return err
		}
		requestID = request.SaveRequestID
	case "savegameSlots":
		var request struct {
			Type          string          `json:"type"`
			IPC           desktopMetadata `json:"ipc"`
			SaveRequestID string          `json:"saveRequestId"`
		}
		if err := decodeRequired(raw, &request, "type", "ipc", "saveRequestId"); err != nil {
			return err
		}
		requestID = request.SaveRequestID
	case "savegameSlotRecover":
		var request struct {
			Type             string          `json:"type"`
			IPC              desktopMetadata `json:"ipc"`
			SaveRequestID    string          `json:"saveRequestId"`
			Slot             string          `json:"slot"`
			ExpectedRevision string          `json:"expectedRevision"`
			BackupRevision   string          `json:"backupRevision"`
		}
		if err := decodeRequired(raw, &request, "type", "ipc", "saveRequestId", "slot", "expectedRevision", "backupRevision"); err != nil {
			return err
		}
		requestID, slot, expectedRevision, backupRevision = request.SaveRequestID, request.Slot, request.ExpectedRevision, request.BackupRevision
	case "savegameSlotDelete", "savegameSlotLoad":
		var request struct {
			Type             string          `json:"type"`
			IPC              desktopMetadata `json:"ipc"`
			SaveRequestID    string          `json:"saveRequestId"`
			Slot             string          `json:"slot"`
			ExpectedRevision string          `json:"expectedRevision"`
		}
		if err := decodeRequired(raw, &request, "type", "ipc", "saveRequestId", "slot", "expectedRevision"); err != nil {
			return err
		}
		requestID, slot, expectedRevision = request.SaveRequestID, request.Slot, request.ExpectedRevision
	case "savegameSlotSave":
		var request struct {
			Type             string          `json:"type"`
			IPC              desktopMetadata `json:"ipc"`
			SaveRequestID    string          `json:"saveRequestId"`
			Slot             string          `json:"slot"`
			ExpectedRevision string          `json:"expectedRevision"`
			Label            string          `json:"label"`
		}
		if err := decodeRequired(raw, &request, "type", "ipc", "saveRequestId", "slot", "expectedRevision", "label"); err != nil {
			return err
		}
		requestID, slot, expectedRevision = request.SaveRequestID, request.Slot, request.ExpectedRevision
		if err := savegame.ValidateLabel(request.Label); err != nil {
			return errors.New("저장 슬롯 이름을 확인하세요.")
		}
	default:
		var request struct {
			Type             string          `json:"type"`
			IPC              desktopMetadata `json:"ipc"`
			SaveRequestID    string          `json:"saveRequestId"`
			Slot             string          `json:"slot"`
			ExpectedRevision string          `json:"expectedRevision"`
		}
		if err := decodeRequired(raw, &request, "type", "ipc", "saveRequestId", "slot", "expectedRevision"); err != nil {
			return err
		}
		requestID, slot, expectedRevision = request.SaveRequestID, request.Slot, request.ExpectedRevision
	}
	if !enginewire.ValidID(requestID) {
		return errors.New("저장 슬롯 요청 번호가 잘못되었습니다.")
	}
	if kind == "savegameSlots" || kind == "checkpointSave" {
		return nil
	}
	if !validProjectSaveSlot(slot) {
		return errors.New("저장 슬롯 이름이 잘못되었습니다.")
	}
	if kind == "savegameSlotRecover" {
		if !validProjectSaveIndexRevision(expectedRevision, true) || !validProjectSaveIndexRevision(backupRevision, false) {
			return errors.New("복구할 슬롯의 표시된 index revision과 이전 컨테이너 revision이 필요합니다.")
		}
	} else if kind == "savegameSlotSave" {
		if !validProjectSaveIndexRevision(expectedRevision, true) {
			return errors.New("저장할 슬롯의 표시된 index revision이 잘못되었습니다.")
		}
	} else if !validProjectSaveIndexRevision(expectedRevision, false) {
		return errors.New("삭제할 슬롯의 표시된 index revision이 필요합니다.")
	}
	return nil
}

func validProjectSaveSlot(slot string) bool {
	switch slot {
	case "manual-1", "manual-2", "manual-3", "auto":
		return true
	default:
		return false
	}
}

func validProjectSaveIndexRevision(revision string, empty bool) bool {
	if revision == "" {
		return empty
	}
	if len(revision) != 64 {
		return false
	}
	for _, c := range revision {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

func mutateProjectSaveSlot(ctx context.Context, project GameProject, op desktopInput) (snapshot projectSaveSlotsSnapshot, receipt projectSaveSlotReceipt, err error) {
	return mutateProjectSaveSlotInScope(ctx, project, op, savegame.ScopeEditor)
}

func mutateProjectSaveSlotInScope(ctx context.Context, project GameProject, op desktopInput, scope savegame.Scope) (snapshot projectSaveSlotsSnapshot, receipt projectSaveSlotReceipt, err error) {
	return mutateProjectSaveSlotInScopeWithOpen(ctx, project, op, scope, savegame.OpenDefault)
}

func mutateProjectSaveSlotInScopeWithOpen(ctx context.Context, project GameProject, op desktopInput, scope savegame.Scope,
	openStore func(context.Context, gameidentity.ID, savegame.Scope) (*savegame.Store, error),
) (snapshot projectSaveSlotsSnapshot, receipt projectSaveSlotReceipt, err error) {
	if !enginewire.ValidID(op.SaveRequestID) || !validProjectSaveSlot(op.SaveSlot) ||
		!validProjectSaveIndexRevision(op.SaveExpectedRevision, op.Type == "savegameSlotRecover") {
		return snapshot, receipt, errors.New("저장 슬롯 변경 요청과 표시된 revision을 확인하세요.")
	}
	if op.Type == "savegameSlotRecover" && !validProjectSaveIndexRevision(op.SaveBackupRevision, false) {
		return snapshot, receipt, errors.New("복구할 이전 컨테이너 revision이 잘못되었습니다.")
	}
	if op.Type != "savegameSlotRecover" && op.Type != "savegameSlotDelete" {
		return snapshot, receipt, errors.New("지원하지 않는 저장 슬롯 변경입니다.")
	}
	if project.Identity == nil || !project.Identity.SaveEnabled {
		return snapshot, receipt, errors.New("세이브가 활성화된 게임의 슬롯만 변경할 수 있습니다.")
	}
	gameID, err := project.Identity.GameID.String()
	if err != nil {
		return snapshot, receipt, err
	}
	receipt = projectSaveSlotReceipt{RequestID: op.SaveRequestID, Type: op.Type, Slot: op.SaveSlot, Warnings: []string{}}
	store, err := openStore(ctx, project.Identity.GameID, scope)
	if err != nil {
		return snapshot, receipt, fmt.Errorf("저장 슬롯 저장소를 열 수 없습니다: %w", err)
	}
	var result savegame.Commit
	if op.Type == "savegameSlotRecover" {
		result, err = store.Recover(ctx, op.SaveSlot, op.SaveExpectedRevision, op.SaveBackupRevision)
	} else {
		result, err = store.Delete(ctx, op.SaveSlot, op.SaveExpectedRevision)
	}
	closeErr := store.Close()
	if err != nil {
		if errors.Is(err, savegame.ErrConflict) {
			return snapshot, receipt, errors.New("저장 슬롯이 조회 이후 변경되었습니다. 최신 상태를 다시 조회하세요.")
		}
		return snapshot, receipt, fmt.Errorf("저장 슬롯 변경을 커밋할 수 없습니다: %w", err)
	}
	if !result.Committed {
		return snapshot, receipt, errors.New("저장 슬롯 변경이 커밋되지 않았습니다.")
	}
	receipt.Committed, receipt.Durable, receipt.IndexRevision = true, result.Durable, result.State.Revision
	receipt.Warnings = append(receipt.Warnings, result.Warnings...)
	if closeErr != nil {
		receipt.Warnings = append(receipt.Warnings, "store close: "+closeErr.Error())
	}
	snapshot, err = inspectProjectSaveSlotsInScopeWithOpen(ctx, project, op.SaveRequestID, scope, openStore)
	if err != nil {
		warning := "committed slot refresh: " + err.Error()
		receipt.Warnings = append(receipt.Warnings, warning)
		snapshot = projectSaveSlotsSnapshot{RequestID: op.SaveRequestID, GameID: gameID, Slots: []projectSaveSlotSummary{}, Warnings: []string{warning}}
	} else {
		snapshot.Warnings = append(snapshot.Warnings, receipt.Warnings...)
	}
	return snapshot, receipt, nil
}

func inspectProjectSaveSlots(ctx context.Context, project GameProject, requestID string) (snapshot projectSaveSlotsSnapshot, err error) {
	return inspectProjectSaveSlotsInScope(ctx, project, requestID, savegame.ScopeEditor)
}

func inspectProjectSaveSlotsInScope(ctx context.Context, project GameProject, requestID string, scope savegame.Scope) (snapshot projectSaveSlotsSnapshot, err error) {
	return inspectProjectSaveSlotsInScopeWithOpen(ctx, project, requestID, scope, savegame.OpenDefault)
}

func inspectProjectSaveSlotsInScopeWithOpen(ctx context.Context, project GameProject, requestID string, scope savegame.Scope,
	openStore func(context.Context, gameidentity.ID, savegame.Scope) (*savegame.Store, error),
) (snapshot projectSaveSlotsSnapshot, err error) {
	if !enginewire.ValidID(requestID) {
		return snapshot, errors.New("저장 슬롯 조회 번호가 잘못되었습니다.")
	}
	if project.Identity == nil || !project.Identity.SaveEnabled {
		return snapshot, errors.New("세이브가 활성화된 게임의 슬롯만 조회할 수 있습니다.")
	}
	gameID, err := project.Identity.GameID.String()
	if err != nil {
		return snapshot, err
	}
	store, err := openStore(ctx, project.Identity.GameID, scope)
	if err != nil {
		return snapshot, fmt.Errorf("저장 슬롯 저장소를 열 수 없습니다: %w", err)
	}
	defer func() {
		if closeErr := store.Close(); err == nil && closeErr != nil {
			err = fmt.Errorf("저장 슬롯 저장소를 닫을 수 없습니다: %w", closeErr)
		}
	}()

	snapshot.RequestID = requestID
	snapshot.GameID = gameID
	snapshot.Slots = make([]projectSaveSlotSummary, 0, 4)
	for _, slot := range []string{"manual-1", "manual-2", "manual-3", "auto"} {
		state, inspectErr := store.Inspect(ctx, slot)
		if inspectErr != nil {
			return projectSaveSlotsSnapshot{}, fmt.Errorf("저장 슬롯 %s을 확인할 수 없습니다: %w", slot, inspectErr)
		}
		item := projectSaveSlotSummary{Slot: slot, Status: state.Status, Revision: state.Revision, Problems: append([]string{}, state.Problems...)}
		if state.Current != nil {
			item.CurrentRevision = state.Current.Revision
			metadata := state.Current.Metadata
			item.Current = &metadata
		}
		if state.Previous != nil {
			item.PreviousRevision = state.Previous.Revision
			metadata := state.Previous.Metadata
			item.Previous = &metadata
		}
		snapshot.Slots = append(snapshot.Slots, item)
	}
	return snapshot, nil
}

func isProjectSaveCommand(kind string) bool {
	return kind == "projectSaveSet" || kind == "projectSaveFork"
}

func (p GameProject) projectSaveState() fields {
	id, enabled, dataVersion := "", false, uint32(1)
	var migrations any
	if p.Identity != nil {
		id, _ = p.Identity.GameID.String()
		enabled, dataVersion = p.Identity.SaveEnabled, p.Identity.DataVersion
		migrations = p.Identity.Migrations
	}
	runtimeErr := p.checkSavegameTemplateRuntime()
	if runtimeErr == nil && p.checkGameUIRuntime() != nil {
		runtimeErr = errors.New(gameUIRuntimeUnavailable)
	}
	message := ""
	if runtimeErr != nil {
		message = runtimeErr.Error()
	}
	return fields{
		"configured": p.Identity != nil, "gameId": id,
		"saveEnabled": enabled, "dataVersion": dataVersion, "migrations": migrations,
		"runtimeSupported": runtimeErr == nil, "message": message,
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
		MigrationsJSON      string          `json:"migrationsJSON"`
	}
	if err := decodeRequired(raw, &request, "type", "ipc", "baseProjectRevision", "saveRequestId", "saveEnabled", "dataVersion", "migrationsJSON"); err != nil {
		return err
	}
	if request.DataVersion == 0 {
		return errors.New("세이브 데이터 버전은 1~4294967295의 정수여야 합니다.")
	}
	if _, err := parseProjectSaveMigrationJSON(request.MigrationsJSON, request.DataVersion); err != nil {
		return fmt.Errorf("세이브 변환표를 확인하세요: %w", err)
	}
	return nil
}

func parseProjectSaveMigrationJSON(raw string, dataVersion uint32) (*gameidentity.MigrationPlan, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "null" {
		return nil, nil
	}
	if len(raw) > gameidentity.MaxMigrationPlanBytes {
		return nil, errors.New("변환표는 1 MiB까지 입력할 수 있습니다.")
	}
	return gameidentity.ParseMigrationPlan([]byte(raw), dataVersion)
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
			migrations, err := parseProjectSaveMigrationJSON(op.SaveMigrationsJSON, *op.SaveDataVersion)
			if err != nil {
				return fmt.Errorf("세이브 변환표를 확인하세요: %w", err)
			}
			if next.Identity == nil {
				id, err := gameidentity.New()
				if err != nil {
					return fmt.Errorf("게임 식별자를 만들 수 없습니다: %w", err)
				}
				next.Identity = &gameidentity.Settings{Version: 1, GameID: id}
			}
			next.Identity.SaveEnabled = *op.SaveEnabled
			next.Identity.DataVersion = *op.SaveDataVersion
			next.Identity.Migrations = migrations
			if migrations == nil {
				next.Identity.Version = gameidentity.SettingsVersion
			} else {
				next.Identity.Version = gameidentity.MigrationSettingsVersion
			}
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

// Resolve only; the host-owned store creates and opens this root on demand.
// Never derive this from the mutable project title, executable or run scratch.
func defaultGameSaveRoot() (string, error) {
	return savegame.DefaultRoot()
}
