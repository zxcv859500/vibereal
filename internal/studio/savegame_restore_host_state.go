package studioapp

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"

	"vibereal.studio/editor/internal/enginewire"
)

// restoreSavegameVisitSidecars rebuilds host-owned visited-level companions
// from the bounded checkpoint identity section. The checkpoint consumer in
// the child validates the full identity against freshly compiled source before
// the new runtime becomes ready; this bridge only rebinds the session-owned
// registry/history pair needed for later portal transitions and captures.
func restoreSavegameVisitSidecars(checkpoint []byte, targetSession string) (map[string]json.RawMessage, map[string]desktopVisitHistory, error) {
	identity, err := savegameCheckpointIdentity(checkpoint)
	if err != nil {
		return nil, nil, err
	}
	if !enginewire.ValidID(targetSession) || len(identity.Levels) == 0 || identity.Levels[0].LevelID == "" {
		return nil, nil, errors.New("복원할 세계의 활성 레벨 또는 새 세션이 잘못되었습니다.")
	}
	visits := make(map[string]json.RawMessage, len(identity.Levels)-1)
	histories := make(map[string]desktopVisitHistory, len(identity.Levels)-1)
	totalBytes, totalWitnesses, totalNodes := 0, 0, 0
	for i, level := range identity.Levels {
		if i == 0 {
			continue // The active level is owned by the restored child candidate.
		}
		var registry enginewire.ActorRegistrySnapshot
		if err := json.Unmarshal(level.Registry, &registry); err != nil || !enginewire.ValidID(registry.Session) || registry.LevelID != level.LevelID || registry.Actors == nil ||
			registry.Revision > enginewire.ActorRegistryMaxSafeInteger || registry.NextGeneration == 0 || registry.NextGeneration > enginewire.ActorRegistryMaxSafeInteger {
			return nil, nil, fmt.Errorf("복원 방문 레벨 %q의 객체 등록부가 잘못되었습니다.", level.LevelID)
		}
		var history map[string]json.RawMessage
		if err := json.Unmarshal(level.History, &history); err != nil || history == nil || len(history) != 8 {
			return nil, nil, fmt.Errorf("복원 방문 레벨 %q의 생성 이력을 읽을 수 없습니다.", level.LevelID)
		}
		for _, field := range []string{"version", "session", "levelId", "initialNextGeneration", "nextGeneration", "complete", "omittedFromGeneration", "generations"} {
			if _, exists := history[field]; !exists {
				return nil, nil, fmt.Errorf("복원 방문 레벨 %q의 생성 이력 필드가 누락되었습니다.", level.LevelID)
			}
		}
		var ledger struct {
			Version               int     `json:"version"`
			Session               string  `json:"session"`
			LevelID               string  `json:"levelId"`
			InitialNextGeneration uint64  `json:"initialNextGeneration"`
			NextGeneration        uint64  `json:"nextGeneration"`
			Complete              bool    `json:"complete"`
			OmittedFromGeneration *uint64 `json:"omittedFromGeneration"`
			Generations           []struct {
				Kind  string            `json:"kind"`
				Nodes []json.RawMessage `json:"nodes"`
			} `json:"generations"`
		}
		if err := json.Unmarshal(level.History, &ledger); err != nil || ledger.Version != 1 || ledger.Session != registry.Session || ledger.LevelID != level.LevelID ||
			ledger.NextGeneration != registry.NextGeneration || ledger.InitialNextGeneration != 1 || !ledger.Complete || ledger.OmittedFromGeneration != nil || ledger.Generations == nil {
			return nil, nil, fmt.Errorf("복원 방문 레벨 %q의 생성 이력 경계가 등록부와 다릅니다.", level.LevelID)
		}
		if len(level.CatalogHash) != 64 {
			return nil, nil, fmt.Errorf("복원 방문 레벨 %q의 컴파일 지문이 잘못되었습니다.", level.LevelID)
		}
		registry.Session = targetSession
		registryJSON, err := json.Marshal(registry)
		if err != nil {
			return nil, nil, err
		}
		visits[level.LevelID], err = json.Marshal(fields{"lifecycle": fields{"registry": json.RawMessage(registryJSON)}})
		if err != nil {
			return nil, nil, err
		}
		history["session"], _ = json.Marshal(targetSession)
		historyJSON, err := json.Marshal(history)
		if err != nil {
			return nil, nil, err
		}
		boundary := enginewire.CaptureBoundary{
			VisitEpoch: rand.Text(), ResourceRevision: 1, Session: targetSession,
			LevelID: level.LevelID, Revision: registry.Revision, NextGeneration: registry.NextGeneration,
		}
		record, err := visitHistoryRecord(boundary, historyJSON)
		if err != nil {
			return nil, nil, fmt.Errorf("복원 방문 레벨 %q의 생성 이력을 보관할 수 없습니다: %w", level.LevelID, err)
		}
		record.catalogHash = level.CatalogHash
		totalBytes += len(record.history)
		totalWitnesses += record.witnesses
		totalNodes += record.rawNodes
		if totalBytes > visitHistoryTotalBytes || totalWitnesses > visitHistoryTotalWitnesses || totalNodes > visitHistoryTotalRawNodes {
			return nil, nil, errors.New("복원 방문 이력이 편집기 보관 한도를 초과했습니다.")
		}
		histories[level.LevelID] = record
	}
	return visits, histories, nil
}
