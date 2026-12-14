package studioapp

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"vibereal.studio/editor/internal/enginewire"
	"vibereal.studio/editor/internal/savegame"
)

const savegameSlotOperationTimeout = 60 * time.Second
const savegameRestoreFrameAcceptanceTimeout = 10 * time.Second

// latestPlayerSaveSlot returns the newest intact player-scope slot. Compatibility
// with the current source and checkpoint is still checked by the normal load path.
func latestPlayerSaveSlot(snapshot *projectSaveSlotsSnapshot, dataVersion uint32) (projectSaveSlotSummary, bool) {
	if snapshot == nil || snapshot.GameID == "" || dataVersion == 0 {
		return projectSaveSlotSummary{}, false
	}
	var latest projectSaveSlotSummary
	var latestAt time.Time
	found := false
	for _, slot := range snapshot.Slots {
		if slot.Status != "valid" || slot.Current == nil || slot.Current.Slot != slot.Slot ||
			!validProjectSaveIndexRevision(slot.Revision, false) || slot.Current.RuntimeVersion != currentSavegameRuntimeVersion ||
			slot.Current.DataVersion > dataVersion {
			continue
		}
		gameID, err := slot.Current.GameID.String()
		if err != nil || gameID != snapshot.GameID {
			continue
		}
		savedAt, err := time.Parse(time.RFC3339Nano, slot.Current.SavedAt)
		if err != nil {
			continue
		}
		if !found || savedAt.After(latestAt) {
			latest, latestAt, found = slot, savedAt, true
		}
	}
	return latest, found
}

func (d *desktop) continueLatestPlayerSave() error {
	if d.run != "" || d.wantPlay {
		return errors.New("이어 하기는 플레이를 중지한 상태에서만 시작할 수 있습니다.")
	}
	if d.project.Identity == nil || !d.project.Identity.SaveEnabled {
		return errors.New("이 게임에서는 세이브가 활성화되어 있지 않습니다.")
	}
	snapshot, err := inspectProjectSaveSlotsInScopeWithOpen(d.ctx, d.project, "continue_refresh", savegame.ScopePlayer, d.openSavegameStore)
	if err != nil {
		return err
	}
	d.saveSlotsSnapshot = &snapshot
	slot, ok := latestPlayerSaveSlot(&snapshot, d.project.Identity.DataVersion)
	if !ok {
		d.state("이어 할 수 있는 저장이 없습니다. 새 게임을 시작하거나 세이브 슬롯을 확인하세요.")
		return nil
	}
	requestID := "continue_" + rand.Text()
	if err := d.beginSavegameSlotLoad(desktopInput{Type: "savegameSlotLoad", SaveRequestID: requestID,
		SaveSlot: slot.Slot, SaveExpectedRevision: slot.Revision}); err != nil {
		return err
	}
	d.state("최근 저장 \"" + slot.Current.Label + "\"을 불러오고 있습니다.")
	return nil
}

func playerAutoSaveSlotRevision(snapshot *projectSaveSlotsSnapshot) (string, error) {
	if snapshot == nil || snapshot.GameID == "" {
		return "", errors.New("최신 자동 저장 슬롯 상태를 확인할 수 없습니다.")
	}
	for _, slot := range snapshot.Slots {
		if slot.Slot != "auto" {
			continue
		}
		switch slot.Status {
		case "empty":
			if validProjectSaveIndexRevision(slot.Revision, true) {
				return slot.Revision, nil
			}
		case "valid":
			if slot.Current != nil && slot.Current.Slot == "auto" && validProjectSaveIndexRevision(slot.Revision, false) {
				return slot.Revision, nil
			}
		}
		return "", errors.New("자동 저장 슬롯이 손상되었거나 revision을 확인할 수 없어 덮어쓰지 않았습니다.")
	}
	return "", errors.New("자동 저장 슬롯 정보를 찾을 수 없습니다.")
}

func (d *desktop) savePlayerCheckpoint(op desktopInput) error {
	if d.run == "" || d.wantPlay || d.runtimeVisit == nil || d.runtimeVisit.checkpointBasis == nil || d.runtimeVisit.lastBoundary == nil {
		return errors.New("현재 지점을 저장하려면 세이브게임 플레이가 진행 중이어야 합니다.")
	}
	if d.project.Identity == nil || !d.project.Identity.SaveEnabled || !enginewire.ValidID(op.SaveRequestID) {
		return errors.New("세이브가 활성화된 게임과 저장 요청 번호를 확인하세요.")
	}
	if d.savegameSlotBusy {
		return errors.New("다른 저장 슬롯 작업이 진행 중입니다.")
	}
	snapshot, err := inspectProjectSaveSlotsInScopeWithOpen(d.ctx, d.project, op.SaveRequestID, savegame.ScopePlayer, d.openSavegameStore)
	if err != nil {
		return err
	}
	revision, err := playerAutoSaveSlotRevision(&snapshot)
	if err != nil {
		return err
	}
	return d.beginSavegameSlotSave(desktopInput{Type: "savegameSlotSave", SaveRequestID: op.SaveRequestID,
		SaveSlot: "auto", SaveExpectedRevision: revision, SaveLabel: "현재 지점"})
}

type desktopSavegameRestore struct {
	RequestID             string
	IndexRevision         string
	Slot                  string
	Label                 string
	LevelID               string
	RunID                 string
	TargetSession         string
	PlayTimeMS            uint64
	MigrationPending      bool
	TargetDataVersion     uint32
	Loaded                bool
	HostFrameValidated    bool
	FrameVisitEpoch       string
	FrameResourceRevision uint64
	FrameAckDeadline      time.Time
	Candidate             *enginewire.RestoreCandidate
	Visits                map[string]json.RawMessage
	Histories             map[string]desktopVisitHistory
}

// The host frame must pass validation and the native renderer must accept the
// matching frame before the slot UI receives a successful load receipt.
func (d *desktop) noteSavegameRestoreHostFrame(runID, epoch string, revision uint64) string {
	restore := d.activeSavegameRestore
	visit := d.runtimeVisit
	if restore == nil || restore.Loaded || restore.RunID == "" || restore.RunID != runID || restore.HostFrameValidated ||
		visit == nil || epoch == "" || revision == 0 || visit.epoch != epoch || visit.revision != revision {
		return ""
	}
	restore.HostFrameValidated = true
	restore.FrameVisitEpoch = epoch
	restore.FrameResourceRevision = revision
	restore.FrameAckDeadline = time.Now().Add(savegameRestoreFrameAcceptanceTimeout)
	return restore.RequestID
}

func (d *desktop) savegameRestoreFrameAckExpired(now time.Time) bool {
	restore := d.activeSavegameRestore
	return restore != nil && !restore.Loaded && restore.HostFrameValidated && !restore.FrameAckDeadline.IsZero() && !now.Before(restore.FrameAckDeadline)
}

func (d *desktop) completeSavegameRestoreFrame(ack desktopInput) bool {
	restore := d.activeSavegameRestore
	visit := d.runtimeVisit
	if restore == nil || restore.Loaded || restore.RunID == "" || restore.RunID != d.run || !restore.HostFrameValidated ||
		ack.SaveRequestID != restore.RequestID || ack.VisitEpoch != restore.FrameVisitEpoch || ack.ResourceRevision != restore.FrameResourceRevision ||
		restore.FrameAckDeadline.IsZero() || !time.Now().Before(restore.FrameAckDeadline) ||
		visit == nil || visit.epoch != ack.VisitEpoch || visit.revision != ack.ResourceRevision {
		return false
	}
	restore.Loaded = true
	d.saveSlotsReceipt = &projectSaveSlotReceipt{RequestID: restore.RequestID, Type: "savegameSlotLoad", Slot: restore.Slot,
		IndexRevision: restore.IndexRevision, Loaded: true, Warnings: []string{}}
	d.activeSavegameRestore = nil
	message := "저장 슬롯을 불러왔습니다."
	if restore.MigrationPending {
		if err := d.beginSavegameMigrationCommit(restore); err != nil {
			message += " 현재 게임 버전으로 자동 저장하지 못했습니다: " + err.Error()
		} else {
			message += " 현재 게임 버전으로 저장하고 있습니다."
		}
	}
	d.state(message)
	return true
}

func (d *desktop) receiveRuntimeFrameAccepted(raw []byte) error {
	var ack desktopInput
	if err := enginewire.Decode(raw, &ack, "type saveRequestId visitEpoch resourceRevision ipc", "type saveRequestId visitEpoch resourceRevision ipc"); err != nil ||
		!enginewire.ValidID(ack.SaveRequestID) || !enginewire.ValidID(ack.VisitEpoch) || ack.ResourceRevision == 0 || ack.ResourceRevision > enginewire.ActorRegistryMaxSafeInteger {
		return errors.New("실행 프레임 수용 응답의 형식이 잘못되었습니다.")
	}
	d.completeSavegameRestoreFrame(ack)
	return nil
}

func savegameRestoreFramePacket(raw json.RawMessage, requestID string) (json.RawMessage, error) {
	if !enginewire.ValidID(requestID) {
		return nil, errors.New("저장 슬롯 완료 요청 ID가 잘못되었습니다.")
	}
	var packet map[string]json.RawMessage
	if err := json.Unmarshal(raw, &packet); err != nil || packet == nil {
		return nil, errors.New("저장 슬롯 완료 응답을 프레임에 연결할 수 없습니다.")
	}
	var packetType string
	if json.Unmarshal(packet["type"], &packetType) != nil || packetType != "frame" {
		return nil, errors.New("저장 슬롯 완료 응답은 실행 프레임에만 연결할 수 있습니다.")
	}
	encodedID, err := json.Marshal(requestID)
	if err != nil {
		return nil, err
	}
	packet["saveRequestId"] = encodedID
	encoded, err := json.Marshal(packet)
	if err != nil {
		return nil, err
	}
	return encoded, nil
}

func (d *desktop) failSavegameRestoreRun(runID, message string) bool {
	restore := d.activeSavegameRestore
	if restore == nil || restore.Loaded || restore.RunID == "" || restore.RunID != runID {
		return false
	}
	requestID := restore.RequestID
	d.stop()
	message = "저장 슬롯 복원 실패 · " + message
	d.state(message)
	d.savegameSlotNotice(requestID, message)
	return true
}

type desktopSavegameSlotWork struct {
	Type            string
	RequestID       string
	ProjectRevision string
	Generation      uint64
	Snapshot        *projectSaveSlotsSnapshot
	Receipt         *projectSaveSlotReceipt
	Restore         *desktopSavegameRestore
	Err             error
}

// beginSavegameMigrationCommit persists a migrated checkpoint only after the
// native renderer has accepted the first restored frame. Store.Save uses the
// revision the player loaded, so another process's newer slot is never replaced.
func (d *desktop) beginSavegameMigrationCommit(restore *desktopSavegameRestore) error {
	if restore == nil || !restore.MigrationPending {
		return errors.New("변환된 저장 슬롯 정보가 없습니다.")
	}
	if d.savegameSlotBusy {
		return errors.New("다른 저장 슬롯 작업이 진행 중입니다.")
	}
	if d.run == "" || d.run != restore.RunID || d.runtimeVisit == nil || d.runtimeVisit.lastBoundary == nil ||
		d.runtimeVisit.checkpointBasis == nil || d.project.Identity == nil || !d.project.Identity.SaveEnabled {
		return errors.New("복원된 실행의 checkpoint 경계가 준비되지 않았습니다.")
	}
	boundary := *d.runtimeVisit.lastBoundary
	project := d.project
	projectRevision := d.projectRevision
	contentHash := d.runtimeVisit.checkpointBasis.ContentHash
	documentHash, err := savegameContentHash(d.document)
	if err != nil || documentHash != contentHash {
		return errors.New("현재 프로젝트와 복원된 checkpoint 기준이 다릅니다.")
	}
	if d.project.Identity.DataVersion != restore.TargetDataVersion ||
		!validProjectSaveIndexRevision(restore.IndexRevision, false) || savegame.ValidateLabel(restore.Label) != nil {
		return errors.New("저장 슬롯 변환 대상 또는 revision을 확인할 수 없습니다.")
	}
	run := d.run
	playStart, playBaseMS := d.playSessionStartedAt, d.playSessionBaseMS
	generation := d.startSavegameSlotWork("savegameSlotMigration", restore.RequestID)
	ctx, cancel := context.WithTimeout(d.ctx, savegameSlotOperationTimeout)
	d.savegameSlotCancel = cancel
	d.exports.Add(1)
	go func() {
		defer d.exports.Done()
		defer cancel()
		work := &desktopSavegameSlotWork{Type: "savegameSlotMigration", RequestID: restore.RequestID, ProjectRevision: projectRevision, Generation: generation}
		levels, levelErr := d.checkpointIdentityLevels(boundary.LevelID)
		if levelErr != nil {
			work.Err = levelErr
			d.post(taskResult{kind: "savegameSlotMigration", savegameSlotWork: work})
			return
		}
		result, captureErr := d.app.hostEngine.CaptureWorldCheckpoint(ctx, run, boundary, levels)
		if captureErr != nil {
			work.Err = fmt.Errorf("변환된 세계 checkpoint 캡처 실패: %w", captureErr)
			d.post(taskResult{kind: "savegameSlotMigration", savegameSlotWork: work})
			return
		}
		if result.Status != "ok" || result.Payload == nil || result.Purpose != enginewire.WorldCheckpointPurpose || result.Boundary != boundary || len(result.Payload.Checkpoint) == 0 {
			message := result.Message
			if message == "" {
				message = "엔진이 일관된 변환 checkpoint를 반환하지 않았습니다."
			}
			work.Err = errors.New(message)
			d.post(taskResult{kind: "savegameSlotMigration", savegameSlotWork: work})
			return
		}
		playTimeMS := playBaseMS
		if !playStart.IsZero() && time.Now().After(playStart) {
			elapsed := uint64(time.Since(playStart).Milliseconds())
			if elapsed <= savegame.MaxPlayTimeMS && playBaseMS <= savegame.MaxPlayTimeMS-elapsed {
				playTimeMS = playBaseMS + elapsed
			} else {
				playTimeMS = savegame.MaxPlayTimeMS
			}
		}
		metadata := savegame.Metadata{
			GameID: project.Identity.GameID, Slot: restore.Slot, Label: restore.Label,
			SavedAt: time.Now().UTC().Format(time.RFC3339Nano), PlayTimeMS: playTimeMS, LevelID: boundary.LevelID,
			ContentHash: contentHash, DataVersion: project.Identity.DataVersion, RuntimeVersion: currentSavegameRuntimeVersion,
		}
		store, err := d.openSavegameStore(ctx, project.Identity.GameID, d.savegameStoreScope())
		if err != nil {
			work.Err = fmt.Errorf("변환된 저장 슬롯 저장소를 열 수 없습니다: %w", err)
			d.post(taskResult{kind: "savegameSlotMigration", savegameSlotWork: work})
			return
		}
		commit, err := store.Save(ctx, restore.Slot, restore.IndexRevision, metadata, []byte(result.Payload.Checkpoint))
		closeErr := store.Close()
		if err != nil {
			if errors.Is(err, savegame.ErrConflict) {
				work.Err = errors.New("불러온 뒤 저장 슬롯이 변경되어 변환본을 덮어쓰지 않았습니다. 최신 슬롯을 다시 확인하세요.")
				if snapshot, inspectErr := inspectProjectSaveSlotsInScopeWithOpen(ctx, project, restore.RequestID, d.savegameStoreScope(), d.openSavegameStore); inspectErr == nil {
					work.Snapshot = &snapshot
				}
			} else {
				work.Err = fmt.Errorf("변환된 저장 슬롯을 커밋할 수 없습니다: %w", err)
			}
			d.post(taskResult{kind: "savegameSlotMigration", savegameSlotWork: work})
			return
		}
		if !commit.Committed {
			work.Err = errors.New("변환된 저장 슬롯이 커밋되지 않았습니다.")
			d.post(taskResult{kind: "savegameSlotMigration", savegameSlotWork: work})
			return
		}
		work.Receipt = &projectSaveSlotReceipt{RequestID: restore.RequestID, Type: "savegameSlotMigration", Slot: restore.Slot,
			IndexRevision: commit.State.Revision, Committed: true, Durable: commit.Durable, Warnings: append([]string{}, commit.Warnings...)}
		if closeErr != nil {
			work.Receipt.Warnings = append(work.Receipt.Warnings, "store close: "+closeErr.Error())
		}
		snapshot, inspectErr := inspectProjectSaveSlotsInScopeWithOpen(ctx, project, restore.RequestID, d.savegameStoreScope(), d.openSavegameStore)
		if inspectErr != nil {
			warning := "committed migration refresh: " + inspectErr.Error()
			work.Receipt.Warnings = append(work.Receipt.Warnings, warning)
			work.Snapshot = &projectSaveSlotsSnapshot{RequestID: restore.RequestID, Slots: []projectSaveSlotSummary{}, Warnings: []string{warning}}
		} else {
			snapshot.Warnings = append(snapshot.Warnings, work.Receipt.Warnings...)
			work.Snapshot = &snapshot
		}
		d.post(taskResult{kind: "savegameSlotMigration", savegameSlotWork: work})
	}()
	return nil
}

func (d *desktop) savegameStoreScope() savegame.Scope {
	if d != nil && d.app != nil && d.app.game != nil {
		return savegame.ScopePlayer
	}
	return savegame.ScopeEditor
}

func (d *desktop) inspectRuntimeSaveSlots(ctx context.Context, project GameProject, requestID string) (projectSaveSlotsSnapshot, error) {
	return inspectProjectSaveSlotsInScopeWithOpen(ctx, project, requestID, d.savegameStoreScope(), d.openSavegameStore)
}

func cloneRawMessageMap(source map[string]json.RawMessage) map[string]json.RawMessage {
	result := make(map[string]json.RawMessage, len(source))
	for key, value := range source {
		result[key] = bytes.Clone(value)
	}
	return result
}

func cloneDesktopVisitHistoryMap(source map[string]desktopVisitHistory) map[string]desktopVisitHistory {
	result := make(map[string]desktopVisitHistory, len(source))
	for key, value := range source {
		value.history = bytes.Clone(value.history)
		result[key] = value
	}
	return result
}

func (d *desktop) cancelSavegameSlotWork() {
	if d.savegameSlotCancel != nil {
		d.savegameSlotCancel()
		d.savegameSlotCancel = nil
	}
	if d.savegameSlotType == "savegameSlotLoad" {
		d.savegameSlotGeneration++
		if d.savegameSlotGeneration == 0 {
			d.savegameSlotGeneration++
		}
		d.savegameSlotType = ""
		d.savegameSlotBusy = false
		d.savegameSlotRequestID = ""
	}
}

func (d *desktop) startSavegameSlotWork(kind, requestID string) uint64 {
	d.savegameSlotGeneration++
	if d.savegameSlotGeneration == 0 {
		d.savegameSlotGeneration++
	}
	d.savegameSlotType = kind
	d.savegameSlotBusy = true
	d.savegameSlotRequestID = requestID
	return d.savegameSlotGeneration
}

func (d *desktop) beginSavegameSlotSave(op desktopInput) error {
	if d.savegameSlotBusy {
		return errors.New("다른 저장 슬롯 작업이 진행 중입니다.")
	}
	if d.run == "" || d.runtimeVisit == nil || d.runtimeVisit.checkpointBasis == nil || d.runtimeVisit.lastBoundary == nil {
		return errors.New("저장하려면 세이브게임 실행 상태가 준비된 뒤 플레이 중이어야 합니다.")
	}
	if d.project.Identity == nil || !d.project.Identity.SaveEnabled || !validProjectSaveSlot(op.SaveSlot) ||
		!enginewire.ValidID(op.SaveRequestID) || !validProjectSaveIndexRevision(op.SaveExpectedRevision, true) {
		return errors.New("세이브가 활성화된 게임과 표시된 슬롯 revision을 확인하세요.")
	}
	levels, err := d.checkpointIdentityLevels(d.runtimeVisit.lastBoundary.LevelID)
	if err != nil {
		return err
	}
	if err := savegame.ValidateLabel(op.SaveLabel); err != nil {
		return errors.New("저장 슬롯 이름을 확인하세요.")
	}
	boundary := *d.runtimeVisit.lastBoundary
	run := d.run
	project := d.project
	contentHash := d.runtimeVisit.checkpointBasis.ContentHash
	documentHash, err := savegameContentHash(d.document)
	if err != nil || documentHash != contentHash {
		return errors.New("현재 프로젝트와 플레이 중인 checkpoint 기준이 다릅니다.")
	}
	dataVersion := d.project.Identity.DataVersion
	projectRevision := d.projectRevision
	playStart, playBaseMS := d.playSessionStartedAt, d.playSessionBaseMS
	generation := d.startSavegameSlotWork("savegameSlotSave", op.SaveRequestID)
	ctx, cancel := context.WithTimeout(d.ctx, savegameSlotOperationTimeout)
	d.savegameSlotCancel = cancel
	d.exports.Add(1)
	go func() {
		defer d.exports.Done()
		defer cancel()
		work := &desktopSavegameSlotWork{Type: "savegameSlotSave", RequestID: op.SaveRequestID, ProjectRevision: projectRevision, Generation: generation}
		result, captureErr := d.app.hostEngine.CaptureWorldCheckpoint(ctx, run, boundary, levels)
		if captureErr != nil {
			work.Err = fmt.Errorf("전체 세계 checkpoint 캡처 실패: %w", captureErr)
			d.post(taskResult{kind: "savegameSlotSave", savegameSlotWork: work})
			return
		}
		if result.Status != "ok" || result.Payload == nil || result.Purpose != enginewire.WorldCheckpointPurpose || result.Boundary != boundary || len(result.Payload.Checkpoint) == 0 {
			message := result.Message
			if message == "" {
				message = "엔진이 일관된 전체 세계 checkpoint를 반환하지 않았습니다."
			}
			work.Err = errors.New(message)
			d.post(taskResult{kind: "savegameSlotSave", savegameSlotWork: work})
			return
		}
		var playTimeMS uint64
		if !playStart.IsZero() && time.Now().After(playStart) {
			elapsed := uint64(time.Since(playStart).Milliseconds())
			if elapsed <= savegame.MaxPlayTimeMS && playBaseMS <= savegame.MaxPlayTimeMS-elapsed {
				playTimeMS = playBaseMS + elapsed
			} else {
				playTimeMS = savegame.MaxPlayTimeMS
			}
		}
		metadata := savegame.Metadata{
			GameID: project.Identity.GameID, Slot: op.SaveSlot, Label: op.SaveLabel,
			SavedAt: time.Now().UTC().Format(time.RFC3339Nano), PlayTimeMS: playTimeMS, LevelID: boundary.LevelID,
			ContentHash: contentHash, DataVersion: dataVersion, RuntimeVersion: currentSavegameRuntimeVersion,
		}
		store, err := d.openSavegameStore(ctx, project.Identity.GameID, d.savegameStoreScope())
		if err != nil {
			work.Err = fmt.Errorf("저장 슬롯 저장소를 열 수 없습니다: %w", err)
			d.post(taskResult{kind: "savegameSlotSave", savegameSlotWork: work})
			return
		}
		commit, err := store.Save(ctx, op.SaveSlot, op.SaveExpectedRevision, metadata, []byte(result.Payload.Checkpoint))
		closeErr := store.Close()
		if err != nil {
			if errors.Is(err, savegame.ErrConflict) {
				work.Err = errors.New("저장 슬롯이 조회 이후 변경되었습니다. 최신 슬롯 상태를 다시 확인하세요.")
			} else {
				work.Err = fmt.Errorf("저장 슬롯을 커밋할 수 없습니다: %w", err)
			}
			d.post(taskResult{kind: "savegameSlotSave", savegameSlotWork: work})
			return
		}
		if !commit.Committed {
			work.Err = errors.New("저장 슬롯 변경이 커밋되지 않았습니다.")
			d.post(taskResult{kind: "savegameSlotSave", savegameSlotWork: work})
			return
		}
		receipt := projectSaveSlotReceipt{RequestID: op.SaveRequestID, Type: op.Type, Slot: op.SaveSlot,
			IndexRevision: commit.State.Revision, Committed: true, Durable: commit.Durable, Warnings: append([]string{}, commit.Warnings...)}
		if closeErr != nil {
			receipt.Warnings = append(receipt.Warnings, "store close: "+closeErr.Error())
		}
		work.Receipt = &receipt
		snapshot, inspectErr := d.inspectRuntimeSaveSlots(ctx, project, op.SaveRequestID)
		if inspectErr != nil {
			warning := "committed slot refresh: " + inspectErr.Error()
			receipt.Warnings = append(receipt.Warnings, warning)
			work.Snapshot = &projectSaveSlotsSnapshot{RequestID: op.SaveRequestID, Slots: []projectSaveSlotSummary{}, Warnings: []string{warning}}
		} else {
			snapshot.Warnings = append(snapshot.Warnings, receipt.Warnings...)
			work.Snapshot = &snapshot
		}
		d.post(taskResult{kind: "savegameSlotSave", savegameSlotWork: work})
	}()
	return nil
}

func (d *desktop) beginSavegameSlotLoad(op desktopInput) error {
	if d.savegameSlotBusy {
		return errors.New("다른 저장 슬롯 작업이 진행 중입니다.")
	}
	if d.run != "" || d.wantPlay {
		return errors.New("저장 슬롯을 불러오기 전에 플레이를 중지하세요.")
	}
	if d.project.Identity == nil || !d.project.Identity.SaveEnabled || !validProjectSaveSlot(op.SaveSlot) ||
		!enginewire.ValidID(op.SaveRequestID) || !validProjectSaveIndexRevision(op.SaveExpectedRevision, false) {
		return errors.New("세이브가 활성화된 게임과 표시된 슬롯 revision을 확인하세요.")
	}
	project := d.project
	document := bytes.Clone(d.document)
	projectRevision := d.projectRevision
	generation := d.startSavegameSlotWork("savegameSlotLoad", op.SaveRequestID)
	ctx, cancel := context.WithTimeout(d.ctx, savegameSlotOperationTimeout)
	d.savegameSlotCancel = cancel
	d.exports.Add(1)
	go func() {
		defer d.exports.Done()
		defer cancel()
		work := &desktopSavegameSlotWork{Type: "savegameSlotLoad", RequestID: op.SaveRequestID, ProjectRevision: projectRevision, Generation: generation}
		store, err := d.openSavegameStore(ctx, project.Identity.GameID, d.savegameStoreScope())
		if err != nil {
			work.Err = fmt.Errorf("저장 슬롯 저장소를 열 수 없습니다: %w", err)
			d.post(taskResult{kind: "savegameSlotLoad", savegameSlotWork: work})
			return
		}
		documentToLoad, err := store.LoadAtRevision(ctx, op.SaveSlot, op.SaveExpectedRevision)
		closeErr := store.Close()
		if err != nil {
			if errors.Is(err, savegame.ErrConflict) {
				work.Err = errors.New("저장 슬롯이 조회 이후 변경되었습니다. 최신 슬롯 상태를 다시 확인하세요.")
			} else {
				work.Err = fmt.Errorf("저장 슬롯을 읽을 수 없습니다: %w", err)
			}
			d.post(taskResult{kind: "savegameSlotLoad", savegameSlotWork: work})
			return
		}
		if closeErr != nil {
			work.Err = fmt.Errorf("저장 슬롯 저장소를 닫을 수 없습니다: %w", closeErr)
			d.post(taskResult{kind: "savegameSlotLoad", savegameSlotWork: work})
			return
		}
		targetSession := rand.Text()
		input, err := prepareSavegameRestoreCandidateInputFromDocument(document, documentToLoad, op.SaveSlot, targetSession)
		if err == nil {
			err = project.checkSavegamePlayRuntime(document, documentToLoad.Metadata.LevelID)
		}
		var candidate *enginewire.RestoreCandidate
		var visits map[string]json.RawMessage
		var histories map[string]desktopVisitHistory
		if err == nil {
			candidate, err = input.enginewireCandidate()
		}
		if err == nil {
			visits, histories, err = restoreSavegameVisitSidecars(documentToLoad.Checkpoint, targetSession)
		}
		if err != nil {
			work.Err = fmt.Errorf("저장 슬롯 복원을 준비할 수 없습니다: %w", err)
		} else {
			work.Restore = &desktopSavegameRestore{RequestID: op.SaveRequestID, IndexRevision: op.SaveExpectedRevision,
				Slot: op.SaveSlot, Label: documentToLoad.Metadata.Label, LevelID: documentToLoad.Metadata.LevelID, TargetSession: targetSession, PlayTimeMS: documentToLoad.Metadata.PlayTimeMS,
				Candidate: candidate, Visits: visits, Histories: histories}
		}
		d.post(taskResult{kind: "savegameSlotLoad", savegameSlotWork: work})
	}()
	return nil
}

func (d *desktop) finishSavegameSlotWork(work *desktopSavegameSlotWork) {
	if work == nil {
		d.savegameSlotBusy = false
		d.savegameSlotType = ""
		d.savegameSlotCancel = nil
		d.savegameSlotRequestID = ""
		d.notice("저장 슬롯 작업 결과가 없습니다.")
		return
	}
	if work.Generation != d.savegameSlotGeneration || work.Type != d.savegameSlotType {
		return
	}
	d.savegameSlotBusy = false
	d.savegameSlotType = ""
	d.savegameSlotCancel = nil
	d.savegameSlotRequestID = ""
	if work.Err != nil {
		if work.Type == "savegameSlotMigration" {
			if work.Snapshot != nil {
				d.saveSlotsSnapshot = work.Snapshot
			}
			d.state("저장 슬롯은 불러왔지만 현재 버전으로 자동 저장하지 못했습니다: " + work.Err.Error())
			return
		}
		d.savegameSlotNotice(work.RequestID, work.Err.Error())
		return
	}
	if d.projectRevision != work.ProjectRevision {
		if work.Type == "savegameSlotMigration" {
			d.state("저장 슬롯 변환 작업 뒤 프로젝트가 바뀌었습니다. 슬롯 최신 상태를 다시 확인하세요.")
			return
		}
		d.savegameSlotNotice(work.RequestID, "작업 중 프로젝트가 변경되어 저장 슬롯 결과를 적용하지 않았습니다. 최신 상태에서 다시 시도하세요.")
		return
	}
	if work.Type == "savegameSlotSave" {
		if work.Snapshot != nil {
			d.saveSlotsSnapshot = work.Snapshot
		}
		if work.Receipt != nil {
			d.saveSlotsReceipt = work.Receipt
		}
		message := "저장 슬롯을 기록했습니다."
		if work.Receipt != nil && work.Receipt.Slot == "auto" {
			message = "현재 지점을 자동 저장했습니다."
		}
		if work.Receipt != nil && len(work.Receipt.Warnings) > 0 {
			message += " 저장소 경고를 확인하세요."
		}
		d.state(message)
		return
	}
	if work.Type == "savegameSlotMigration" {
		if work.Snapshot != nil {
			d.saveSlotsSnapshot = work.Snapshot
		}
		message := "저장 슬롯을 현재 게임 버전으로 변환해 기록했습니다."
		if work.Receipt != nil && len(work.Receipt.Warnings) > 0 {
			message += " 저장소 경고를 확인하세요."
		}
		d.state(message)
		return
	}
	if work.Type != "savegameSlotLoad" || work.Restore == nil {
		d.savegameSlotNotice(work.RequestID, "지원하지 않는 저장 슬롯 결과입니다.")
		return
	}
	if d.run != "" || d.wantPlay {
		d.savegameSlotNotice(work.RequestID, "작업 중 플레이가 시작되어 저장 슬롯을 적용하지 않았습니다. 플레이를 중지한 뒤 다시 시도하세요.")
		return
	}
	d.pendingSavegameRestore = work.Restore
	if err := d.startPlay(work.Restore.LevelID); err != nil {
		d.stop()
		d.state("저장 슬롯 복원 실패 · " + err.Error())
		d.savegameSlotNotice(work.RequestID, "저장 슬롯 복원 실패 · "+err.Error())
		return
	}
}
