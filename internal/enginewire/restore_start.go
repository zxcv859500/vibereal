package enginewire

import (
	"encoding/hex"
	"encoding/json"
	"errors"

	"vibereal.studio/editor/internal/gameidentity"
)

func validRestoreHash(value string) bool {
	if len(value) != 64 {
		return false
	}
	decoded, err := hex.DecodeString(value)
	return err == nil && hex.EncodeToString(decoded) == value
}

func validateRestoreCandidate(raw json.RawMessage, start Start) (*RestoreCandidate, error) {
	if len(raw) == 0 || len(raw) > MaxRestoreCandidateBytes {
		return nil, errors.New("전체 복원 후보 크기 한도를 초과했습니다.")
	}
	fields, err := Object(raw, "version checkpoint basis portalCatalog targetSession migrationPlan fromDataVersion toDataVersion", "version checkpoint basis portalCatalog targetSession")
	if err != nil {
		return nil, err
	}
	var candidate RestoreCandidate
	if json.Unmarshal(raw, &candidate) != nil || candidate.Version != 1 || !ValidID(candidate.TargetSession) {
		return nil, errors.New("전체 복원 후보의 버전 또는 새 실행 ID를 확인하세요.")
	}
	_, hasPlan := fields["migrationPlan"]
	_, hasFromVersion := fields["fromDataVersion"]
	_, hasToVersion := fields["toDataVersion"]
	if hasPlan != hasFromVersion || hasPlan != hasToVersion {
		return nil, errors.New("전체 복원 후보의 게임 데이터 변환 경로를 확인하세요.")
	}
	if hasPlan {
		plan, err := gameidentity.ParseMigrationPlan(candidate.MigrationPlan, candidate.ToDataVersion)
		if err != nil || candidate.FromDataVersion == 0 || candidate.ToDataVersion <= candidate.FromDataVersion {
			return nil, errors.New("전체 복원 후보의 게임 데이터 변환표 또는 버전 범위를 확인하세요.")
		}
		if _, err := plan.Path(candidate.FromDataVersion, candidate.ToDataVersion); err != nil {
			return nil, errors.New("전체 복원 후보의 게임 데이터 변환 경로를 찾을 수 없습니다.")
		}
	}
	if len(candidate.Checkpoint) == 0 || len(candidate.Checkpoint) > MaxWorldCheckpointBytes || len(candidate.Checkpoint) < len("VIBE-WORLD-CHECKPOINT/1\n") || candidate.Checkpoint[:len("VIBE-WORLD-CHECKPOINT/1\n")] != "VIBE-WORLD-CHECKPOINT/1\n" {
		return nil, errors.New("전체 복원 후보 체크포인트의 크기 또는 머리글을 확인하세요.")
	}
	for i := range candidate.Checkpoint {
		if candidate.Checkpoint[i] > 0x7f {
			return nil, errors.New("전체 복원 후보 체크포인트는 ASCII여야 합니다.")
		}
	}
	if start.CheckpointBasis == nil {
		return nil, errors.New("전체 복원 후보의 활성 세계 컴파일 기준이 필요합니다.")
	}
	basisFields, err := Object(fields["basis"], "version identity declarations", "version identity declarations")
	if err != nil {
		return nil, err
	}
	var basisVersion int
	if json.Unmarshal(basisFields["version"], &basisVersion) != nil || basisVersion != 1 {
		return nil, errors.New("전체 복원 후보의 원본 기준 버전을 확인하세요.")
	}
	if _, err := Object(basisFields["identity"], "contentHash levels", "contentHash levels"); err != nil {
		return nil, err
	}
	if _, err := Object(basisFields["declarations"], "version contentHash levels", "version contentHash levels"); err != nil {
		return nil, err
	}
	var identity struct {
		ContentHash string `json:"contentHash"`
		Levels      []struct {
			LevelID     string `json:"levelId"`
			CatalogHash string `json:"catalogHash"`
		} `json:"levels"`
	}
	var declarations struct {
		Version     int    `json:"version"`
		ContentHash string `json:"contentHash"`
		Levels      []struct {
			LevelID     string `json:"levelId"`
			CatalogHash string `json:"catalogHash"`
		} `json:"levels"`
	}
	if json.Unmarshal(basisFields["identity"], &identity) != nil || json.Unmarshal(basisFields["declarations"], &declarations) != nil ||
		declarations.Version != 1 || identity.ContentHash != start.CheckpointBasis.ContentHash || declarations.ContentHash != identity.ContentHash ||
		len(identity.Levels) == 0 || len(identity.Levels) > 256 || len(declarations.Levels) != len(identity.Levels) {
		return nil, errors.New("전체 복원 후보의 원본 지문 또는 레벨 목록을 확인하세요.")
	}
	var config struct {
		Session string `json:"session"`
		LevelID string `json:"levelId"`
	}
	var lifecycle struct {
		Config json.RawMessage `json:"config"`
	}
	if json.Unmarshal(start.Lifecycle, &lifecycle) != nil || json.Unmarshal(lifecycle.Config, &config) != nil ||
		config.Session != candidate.TargetSession || !ValidID(config.LevelID) {
		return nil, errors.New("전체 복원 후보와 새 실행 문맥이 다릅니다.")
	}
	seenLevels := make(map[string]bool, len(identity.Levels))
	for i, level := range identity.Levels {
		if !ValidID(level.LevelID) || seenLevels[level.LevelID] || !validRestoreHash(level.CatalogHash) ||
			level.LevelID != declarations.Levels[i].LevelID || level.CatalogHash != declarations.Levels[i].CatalogHash {
			return nil, errors.New("전체 복원 후보의 identity·선언 레벨 순서가 다릅니다.")
		}
		seenLevels[level.LevelID] = true
	}
	if identity.Levels[0].LevelID != config.LevelID || identity.Levels[0].CatalogHash != start.CheckpointBasis.CatalogHash {
		return nil, errors.New("전체 복원 후보의 활성 레벨과 컴파일 기준이 다릅니다.")
	}
	var portalCatalog []struct {
		LevelID string   `json:"levelId"`
		GateIDs []string `json:"gateIds"`
	}
	if json.Unmarshal(fields["portalCatalog"], &portalCatalog) != nil || len(portalCatalog) == 0 || len(portalCatalog) > 256 {
		return nil, errors.New("전체 복원 후보의 포탈 원본 목록을 확인하세요.")
	}
	seenPortals := make(map[string]bool, len(portalCatalog))
	for _, level := range portalCatalog {
		if !ValidID(level.LevelID) || seenPortals[level.LevelID] || len(level.GateIDs) > 256 {
			return nil, errors.New("전체 복원 후보의 포탈 원본 레벨을 확인하세요.")
		}
		seenPortals[level.LevelID] = true
		gates := make(map[string]bool, len(level.GateIDs))
		for _, id := range level.GateIDs {
			if !ValidID(id) || gates[id] {
				return nil, errors.New("전체 복원 후보의 포탈 원본 관문 ID를 확인하세요.")
			}
			gates[id] = true
		}
	}
	return &candidate, nil
}
