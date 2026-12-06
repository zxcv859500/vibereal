package studioapp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"vibereal.studio/editor/internal/enginewire"
	"vibereal.studio/editor/internal/gameidentity"
	"vibereal.studio/editor/internal/savegame"
)

const (
	savegameRestoreCandidateInputMaxBytes = 64 << 20
	currentSavegameRuntimeVersion         = uint32(1)
)

// validateSavegameRestoreDocument admits container metadata against the
// current authored game before the checkpoint is sent to a child runtime.
// The child remains responsible for validating the checkpoint's full meaning.
func validateSavegameRestoreDocument(raw json.RawMessage, document savegame.Document, slot string) error {
	if len(raw) == 0 || len(raw) > maxGameFileBytes {
		return errors.New("복원할 원본 프로젝트는 32 MiB까지 지원합니다.")
	}
	project, err := parseProject(raw)
	if err != nil {
		return fmt.Errorf("복원할 원본 프로젝트를 검증할 수 없습니다: %w", err)
	}
	if project.Identity == nil || !project.Identity.SaveEnabled {
		return errors.New("세이브가 활성화된 게임만 복원할 수 있습니다.")
	}
	metadata := document.Metadata
	if err := savegame.ValidateMetadata(metadata); err != nil {
		return fmt.Errorf("저장 파일 메타데이터가 올바르지 않습니다: %w", err)
	}
	if metadata.GameID != project.Identity.GameID {
		return errors.New("다른 게임의 저장 파일입니다.")
	}
	if metadata.Slot != slot {
		return errors.New("저장 파일 슬롯과 요청한 슬롯이 다릅니다.")
	}
	var migration *gameidentity.MigrationPlan
	migratedLevelID := metadata.LevelID
	if metadata.DataVersion != project.Identity.DataVersion {
		if metadata.DataVersion > project.Identity.DataVersion || project.Identity.Migrations == nil {
			return errors.New("저장 파일의 게임 데이터 버전에 적용 가능한 변환 경로가 없습니다.")
		}
		if _, err := project.Identity.Migrations.Path(metadata.DataVersion, project.Identity.DataVersion); err != nil {
			return errors.New("저장 파일의 게임 데이터 버전에 적용 가능한 변환 경로가 없습니다.")
		}
		migration = project.Identity.Migrations
		migratedLevelID, err = migration.MigrateLevelID(metadata.DataVersion, project.Identity.DataVersion, metadata.LevelID)
		if err != nil {
			return errors.New("저장 파일의 레벨 대체 경로를 확인할 수 없습니다.")
		}
	}
	if metadata.RuntimeVersion != currentSavegameRuntimeVersion {
		return errors.New("저장 파일의 실행 상태 버전은 이 개발본에서 복원할 수 없습니다.")
	}
	contentHash, err := savegameContentHash(raw)
	if err != nil {
		return fmt.Errorf("현재 게임 콘텐츠를 검증할 수 없습니다: %w", err)
	}
	if metadata.ContentHash != contentHash && migration == nil {
		return errors.New("저장 이후 게임 콘텐츠가 변경되어 복원할 수 없습니다.")
	}
	if project.level(migratedLevelID) == nil {
		return errors.New("저장 파일의 레벨이 현재 게임에 없습니다.")
	}
	if len(document.Checkpoint) == 0 || len(document.Checkpoint) > enginewire.MaxWorldCheckpointBytes ||
		!bytes.HasPrefix(document.Checkpoint, []byte("VIBE-WORLD-CHECKPOINT/1\n")) {
		return errors.New("저장 파일의 전체 체크포인트 크기 또는 머리글이 잘못되었습니다.")
	}
	for _, value := range document.Checkpoint {
		if value > 0x7f {
			return errors.New("저장 파일의 전체 체크포인트는 ASCII여야 합니다.")
		}
	}
	return nil
}

// prepareSavegameRestoreCandidateInputFromDocument validates persisted
// metadata, extracts the stored active/visited order, binds both to the current
// source, and compiles the candidate for fresh-child preparation.
func prepareSavegameRestoreCandidateInputFromDocument(raw json.RawMessage, document savegame.Document, slot, targetSession string) (*savegameRestoreCandidateInput, error) {
	if err := validateSavegameRestoreDocument(raw, document, slot); err != nil {
		return nil, err
	}
	project, err := parseProject(raw)
	if err != nil || project.Identity == nil {
		return nil, errors.New("복원할 원본 프로젝트의 identity를 확인할 수 없습니다.")
	}
	identity, err := savegameCheckpointIdentity(document.Checkpoint)
	if err != nil {
		return nil, err
	}
	if identity.ContentHash != document.Metadata.ContentHash {
		return nil, errors.New("저장 파일의 콘텐츠 지문과 체크포인트의 원본 지문이 다릅니다.")
	}
	if len(identity.LevelIDs) == 0 || identity.LevelIDs[0] != document.Metadata.LevelID {
		return nil, errors.New("저장 파일의 현재 레벨과 체크포인트의 활성 레벨이 다릅니다.")
	}
	levelIDs := identity.LevelIDs
	var migrationJSON json.RawMessage
	var fromVersion, toVersion uint32
	if document.Metadata.DataVersion != project.Identity.DataVersion {
		fromVersion, toVersion = document.Metadata.DataVersion, project.Identity.DataVersion
		migrationJSON, err = json.Marshal(project.Identity.Migrations)
		if err != nil {
			return nil, errors.New("게임 데이터 변환표를 전달할 수 없습니다.")
		}
		levelIDs, err = migrateSavegameLevelIDs(project, project.Identity.Migrations, fromVersion, toVersion, identity.LevelIDs)
		if err != nil {
			return nil, err
		}
	}
	input, err := prepareSavegameRestoreCandidateInput(raw, string(document.Checkpoint), levelIDs, targetSession)
	if err != nil {
		return nil, err
	}
	if len(migrationJSON) != 0 {
		input.MigrationPlan = migrationJSON
		input.FromDataVersion, input.ToDataVersion = fromVersion, toVersion
	}
	return input, nil
}

func migrateSavegameLevelIDs(project GameProject, plan *gameidentity.MigrationPlan, fromVersion, toVersion uint32, levelIDs []string) ([]string, error) {
	if len(levelIDs) == 0 || len(levelIDs) > 256 || plan == nil {
		return nil, errors.New("저장 체크포인트의 레벨 마이그레이션 기준이 필요합니다.")
	}
	migrated := make([]string, len(levelIDs))
	seen := make(map[string]bool, len(levelIDs))
	for index, oldLevelID := range levelIDs {
		newLevelID, err := plan.MigrateLevelID(fromVersion, toVersion, oldLevelID)
		if err != nil || project.level(newLevelID) == nil || seen[newLevelID] {
			return nil, fmt.Errorf("저장 체크포인트의 레벨 %q를 현재 게임에 연결할 수 없습니다.", oldLevelID)
		}
		seen[newLevelID] = true
		migrated[index] = newLevelID
	}
	return migrated, nil
}

// savegameRestoreCandidateInput is host-owned data for a fresh child runtime.
// It contains no executable source from the checkpoint; a child consumer must
// validate and prepare the candidate against Source, Behavior, and Basis.
type savegameRestoreCandidateInput struct {
	Checkpoint       string                         `json:"checkpoint"`
	Basis            *savegameBasisInputs           `json:"basis"`
	Source           Scene                          `json:"source"`
	Behavior         json.RawMessage                `json:"behavior"`
	Prototypes       []runtimePrototype             `json:"prototypes"`
	Config           json.RawMessage                `json:"config"`
	ProjectFunctions []LogicFunction                `json:"projectFunctions"`
	PortalCatalog    []savegameRestorePortalCatalog `json:"portalCatalog"`
	TargetSession    string                         `json:"targetSession"`
	ContentHash      string                         `json:"contentHash"`
	CatalogHash      string                         `json:"catalogHash"`
	MigrationPlan    json.RawMessage                `json:"migrationPlan,omitempty"`
	FromDataVersion  uint32                         `json:"fromDataVersion,omitempty"`
	ToDataVersion    uint32                         `json:"toDataVersion,omitempty"`
}

type savegameRestorePortalCatalog struct {
	LevelID string   `json:"levelId"`
	GateIDs []string `json:"gateIds"`
}

func (input *savegameRestoreCandidateInput) enginewireCandidate() (*enginewire.RestoreCandidate, error) {
	if input == nil || input.Basis == nil {
		return nil, errors.New("전체 복원 후보의 원본 기준 자료가 필요합니다.")
	}
	basis, err := json.Marshal(struct {
		Version      int                        `json:"version"`
		Identity     savegameIdentityBasisInput `json:"identity"`
		Declarations savegameBindingBasisInput  `json:"declarations"`
	}{input.Basis.Version, input.Basis.Identity, input.Basis.Declarations})
	if err != nil {
		return nil, err
	}
	portals, err := json.Marshal(input.PortalCatalog)
	if err != nil {
		return nil, err
	}
	candidate := &enginewire.RestoreCandidate{
		Version: 1, Checkpoint: input.Checkpoint, Basis: basis,
		PortalCatalog: portals, TargetSession: input.TargetSession,
		MigrationPlan:   bytes.Clone(input.MigrationPlan),
		FromDataVersion: input.FromDataVersion, ToDataVersion: input.ToDataVersion,
	}
	encoded, err := json.Marshal(candidate)
	if err != nil {
		return nil, err
	}
	if len(encoded) > enginewire.MaxRestoreCandidateBytes {
		return nil, errors.New("엔진 자식 복원 후보 입력은 64 MiB까지 지원합니다.")
	}
	return candidate, nil
}

// prepareSavegameRestoreCandidateInput builds the bounded host side of a
// restore candidate from the current authored project and a private IPC
// checkpoint. It does not write a slot, start a child, or replace live state.
func prepareSavegameRestoreCandidateInput(raw json.RawMessage, checkpoint string, levelIDs []string, targetSession string) (*savegameRestoreCandidateInput, error) {
	if len(raw) == 0 || len(raw) > maxGameFileBytes {
		return nil, errors.New("복원 후보 원본 프로젝트는 32 MiB까지 지원합니다.")
	}
	if len(checkpoint) == 0 || len(checkpoint) > enginewire.MaxWorldCheckpointBytes || !strings.HasPrefix(checkpoint, "VIBE-WORLD-CHECKPOINT/1\n") ||
		strings.IndexFunc(checkpoint, func(r rune) bool { return r > 0x7f }) >= 0 {
		return nil, errors.New("복원 후보 전체 세계 체크포인트 크기 또는 머리글을 확인하세요.")
	}
	if !enginewire.ValidID(targetSession) {
		return nil, errors.New("복원 후보의 새 실행 세션 ID를 확인하세요.")
	}
	if len(levelIDs) == 0 || len(levelIDs) > 256 {
		return nil, errors.New("복원 후보의 active/visited 레벨 목록은 1~256개여야 합니다.")
	}

	compiled, err := compileSavegameRuntime(raw, levelIDs[0])
	if err != nil {
		return nil, fmt.Errorf("복원 후보 원본을 컴파일할 수 없습니다: %w", err)
	}
	basis, err := compileSavegameWorldBasisInputs(raw, levelIDs)
	if err != nil {
		return nil, fmt.Errorf("복원 후보 원본 기준 자료를 만들 수 없습니다: %w", err)
	}
	if basis.Identity.ContentHash != compiled.ContentHash || basis.Declarations.ContentHash != compiled.ContentHash ||
		len(basis.Identity.Levels) != len(levelIDs) || len(basis.Declarations.Levels) != len(levelIDs) ||
		basis.Identity.Levels[0].CatalogHash != compiled.Origins.CatalogHash ||
		basis.Declarations.Levels[0].CatalogHash != compiled.Origins.CatalogHash {
		return nil, errors.New("복원 후보의 active/visited 기준이 같은 원본 프로젝트에 연결되지 않았습니다.")
	}
	for i, levelID := range levelIDs {
		if basis.Identity.Levels[i].LevelID != levelID || basis.Declarations.Levels[i].LevelID != levelID {
			return nil, errors.New("복원 후보 레벨 순서가 체크포인트와 다릅니다.")
		}
	}

	portalCatalog, err := savegameRestorePortalCatalogForProject(compiled.Project)
	if err != nil {
		return nil, err
	}
	scene, err := json.Marshal(compiled.Compiled.Scene)
	if err != nil {
		return nil, err
	}
	projectFunctions := nonNilProjectFunctions(compiled.Compiled.Shared)
	library, err := json.Marshal(projectFunctions)
	if err != nil {
		return nil, err
	}
	visit, err := seedRuntimeVisit(scene, library, targetSession, levelIDs[0], compiled.Compiled)
	if err != nil {
		return nil, fmt.Errorf("복원 후보 실행 문맥을 준비할 수 없습니다: %w", err)
	}
	input := &savegameRestoreCandidateInput{
		Checkpoint: checkpoint, Basis: basis, Source: compiled.Compiled.Scene,
		Behavior: slices.Clone(compiled.Compiled.Behavior), Prototypes: slices.Clone(compiled.Compiled.Prototypes),
		Config: slices.Clone(visit.config), ProjectFunctions: projectFunctions,
		PortalCatalog: portalCatalog, TargetSession: targetSession,
		ContentHash: compiled.ContentHash, CatalogHash: compiled.Origins.CatalogHash,
	}
	encoded, err := json.Marshal(input)
	if err != nil {
		return nil, err
	}
	if len(encoded) > savegameRestoreCandidateInputMaxBytes {
		return nil, errors.New("복원 후보 전체 입력은 64 MiB까지 지원합니다.")
	}
	return input, nil
}

func savegameRestorePortalCatalogForProject(project GameProject) ([]savegameRestorePortalCatalog, error) {
	if len(project.Levels) == 0 || len(project.Levels) > 256 {
		return nil, errors.New("복원 후보 원본 레벨 수는 1~256개여야 합니다.")
	}
	catalog := make([]savegameRestorePortalCatalog, 0, len(project.Levels))
	for _, level := range project.Levels {
		scene, err := project.view(level.ID)
		if err != nil {
			return nil, fmt.Errorf("복원 후보 포탈 기준 레벨 %q를 준비할 수 없습니다: %w", level.ID, err)
		}
		gates := make([]string, 0)
		for _, object := range scene.Objects {
			if object.hasRole("exit") {
				gates = append(gates, object.ID)
			}
		}
		if len(gates) > 256 {
			return nil, fmt.Errorf("복원 후보 포탈 기준 레벨 %q의 관문 수 한도를 초과했습니다.", level.ID)
		}
		catalog = append(catalog, savegameRestorePortalCatalog{LevelID: level.ID, GateIDs: gates})
	}
	return catalog, nil
}
