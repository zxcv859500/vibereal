package studioapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"vibereal.studio/editor/internal/enginewire"
)

const (
	visitHistoryCaptureTimeout = 2 * time.Second
	visitHistoryTotalBytes     = 16 << 20
	visitHistoryTotalWitnesses = 16384
	visitHistoryTotalRawNodes  = 65536
)

// The history is a private companion to an ordinary visit, not part of a
// display frame, authoring scene, or durable save. All changes are owned by the
// desktop event loop; the child result is immutable when posted to that loop.
type desktopVisitHistory struct {
	boundary            enginewire.CaptureBoundary
	catalogHash         string
	history             json.RawMessage
	witnesses, rawNodes int
	unavailable         string
}

type desktopPortalCapture struct {
	run, levelID, session string
	catalogHash           string
	portal                Portal
	visit                 json.RawMessage
	boundary              enginewire.CaptureBoundary
	budget                levelTransitionBudget
	cancel                context.CancelFunc
}

func (d *desktop) beginPortalCapture(r taskResult) {
	if r.run != d.run || r.portal == nil || d.pendingPortal != nil {
		return
	}
	budget := levelTransitionBudget{rapid: d.transitions.rapid, times: append([]time.Time(nil), d.transitions.times...)}
	if err := budget.allow(time.Now(), r.playTime); err != nil {
		message := fmt.Sprintf("레벨 전환 중단 · %s → %s: %s", d.playLevel, r.portal.LevelID, err)
		d.stop()
		d.state(message)
		return
	}
	pending := &desktopPortalCapture{run: r.run, levelID: d.playLevel, session: d.logicalSession, portal: *r.portal, visit: bytes.Clone(r.visit), budget: budget, cancel: func() {}}
	if d.runtimeVisit != nil && d.runtimeVisit.checkpointBasis != nil {
		pending.catalogHash = d.runtimeVisit.checkpointBasis.CatalogHash
	}
	if d.runtimeVisit == nil {
		// Legacy worlds have no actor registry or generation ledger. Keep
		// their existing transition semantics without inventing provenance.
		d.commitPortal(pending, desktopVisitHistory{unavailable: "unsupported-source"})
		return
	}
	boundary, err := portalVisitBoundary(r.visit, d.runtimeVisit.epoch, d.runtimeVisit.revision)
	if err != nil || boundary.Session != d.logicalSession || boundary.LevelID != d.playLevel {
		d.stop()
		d.state("레벨 전환 상태 오류 · 방문 객체의 실행 출처가 다릅니다.")
		return
	}
	pending.boundary = boundary
	ctx, cancel := context.WithTimeout(d.ctx, visitHistoryCaptureTimeout)
	pending.cancel = cancel
	d.pendingPortal = pending
	go func() {
		result, err := d.app.hostEngine.Capture(ctx, pending.run, "visit-history-v1", pending.boundary)
		d.post(taskResult{kind: "portalCapture", run: pending.run, portalCapture: pending, captureResult: &result, err: err})
	}()
}

func portalVisitBoundary(visit json.RawMessage, epoch string, resource uint64) (enginewire.CaptureBoundary, error) {
	var value struct {
		Lifecycle struct {
			Registry *enginewire.ActorRegistrySnapshot
		}
	}
	if err := json.Unmarshal(visit, &value); err != nil || value.Lifecycle.Registry == nil {
		return enginewire.CaptureBoundary{}, errors.New("방문의 실행 객체 등록부가 없습니다.")
	}
	r := value.Lifecycle.Registry
	return enginewire.CaptureBoundary{VisitEpoch: epoch, ResourceRevision: resource, Session: r.Session, LevelID: r.LevelID, Revision: r.Revision, NextGeneration: r.NextGeneration}, nil
}

func (d *desktop) finishPortalCapture(r taskResult) {
	p := d.pendingPortal
	if p == nil || p != r.portalCapture || r.run != d.run || p.run != d.run || p.session != d.logicalSession || p.levelID != d.playLevel {
		return
	}
	p.cancel()
	d.pendingPortal = nil
	// A fatal can be observed after the request has timed out but before its
	// queued owner-loop result is processed. Such a failure must win over
	// the ordinary-play fallback, even when the exit event is queued later.
	if !d.app.hostEngine.Healthy(p.run) {
		d.stop()
		d.state("레벨 전환 중 엔진 연결이 종료되었습니다. 다시 플레이할 수 있습니다.")
		return
	}
	record := desktopVisitHistory{boundary: p.boundary, unavailable: "capture-unavailable"}
	if errors.Is(r.err, context.DeadlineExceeded) {
		record.unavailable = "capture-timeout"
	} else if r.err == nil && r.captureResult != nil {
		result := r.captureResult
		if result.Boundary != p.boundary || result.Purpose != "visit-history-v1" {
			d.stop()
			d.state("레벨 전환 상태 오류 · 생성 이력의 실행 출처가 다릅니다.")
			return
		}
		if result.Status == "ok" && result.Payload != nil {
			var err error
			record, err = visitHistoryRecord(p.boundary, result.Payload.History)
			if err != nil {
				d.stop()
				d.state("레벨 전환 상태 오류 · " + err.Error())
				return
			}
			record.catalogHash = p.catalogHash
		} else {
			record.unavailable = result.Code
		}
	}
	d.commitPortal(p, record)
}

// Enginewire has already validated the complete semantic history at the exact
// capture boundary. This only owns the result and counts host retention cost;
// it is not a third history validator or a durable checkpoint validator.
func visitHistoryRecord(boundary enginewire.CaptureBoundary, history json.RawMessage) (desktopVisitHistory, error) {
	var count struct {
		Generations []struct {
			Kind  string
			Nodes []json.RawMessage
		}
	}
	if err := json.Unmarshal(history, &count); err != nil || count.Generations == nil {
		return desktopVisitHistory{}, errors.New("생성 이력의 보관 크기를 확인할 수 없습니다.")
	}
	record := desktopVisitHistory{boundary: boundary, history: bytes.Clone(history), witnesses: len(count.Generations)}
	for _, generation := range count.Generations {
		if generation.Kind == "raw" {
			record.rawNodes += len(generation.Nodes)
		}
	}
	return record, nil
}

func (d *desktop) retainVisitHistory(levelID string, record desktopVisitHistory) desktopVisitHistory {
	bytesCount, witnesses, nodes := len(record.history), record.witnesses, record.rawNodes
	for id, previous := range d.visitHistories {
		if id == levelID {
			continue
		} // Replacement releases the old visit.
		bytesCount += len(previous.history)
		witnesses += previous.witnesses
		nodes += previous.rawNodes
	}
	if bytesCount > visitHistoryTotalBytes || witnesses > visitHistoryTotalWitnesses || nodes > visitHistoryTotalRawNodes {
		return desktopVisitHistory{boundary: record.boundary, unavailable: "history-retention-budget"}
	}
	return record
}

func (d *desktop) commitPortal(p *desktopPortalCapture, history desktopVisitHistory) {
	if p.run != d.run || p.levelID != d.playLevel || p.session != d.logicalSession {
		return
	}
	if err := d.captureGameState(p.visit); err != nil {
		d.stop()
		d.state("레벨 전환 상태 오류 · " + err.Error())
		return
	}
	if d.visits == nil {
		d.visits = make(map[string]json.RawMessage)
	}
	if d.visitHistories == nil {
		d.visitHistories = make(map[string]desktopVisitHistory)
	}
	// One owner-loop turn commits the matching visit and companion before
	// retiring the engine. A failed future full-save load will need its own
	// candidate-world swap; this retains ordinary portal behavior today.
	d.visits[p.levelID] = p.visit
	d.visitHistories[p.levelID] = d.retainVisitHistory(p.levelID, history)
	d.transitions = p.budget
	if err := d.enterLevel(p.portal.LevelID, &p.portal.ActorID); err != nil {
		d.stop()
		d.state("레벨 전환 실패 · " + err.Error())
	}
}

func (d *desktop) restoreVisitHistory(visit *desktopRuntimeVisit, levelID string) error {
	record, exists := d.visitHistories[levelID]
	if !exists || len(record.history) == 0 {
		return nil
	}
	if len(visit.restored) == 0 {
		return errors.New("생성 이력에 대응하는 방문 객체가 없습니다.")
	}
	var state struct {
		Registry *enginewire.ActorRegistrySnapshot
	}
	if json.Unmarshal(visit.restored, &state) != nil || state.Registry == nil {
		return errors.New("생성 이력에 대응하는 등록부를 확인하세요.")
	}
	r := state.Registry
	if r.Session != d.logicalSession || r.LevelID != levelID || r.Session != record.boundary.Session || r.LevelID != record.boundary.LevelID || r.Revision != record.boundary.Revision || r.NextGeneration != record.boundary.NextGeneration {
		return errors.New("방문 상태와 생성 이력의 실행 출처가 다릅니다.")
	}
	visit.generationHistory = bytes.Clone(record.history)
	return nil
}

// checkpointIdentityLevels assembles only complete, already captured visit
// sidecars. A missing registry/history/catalog binding blocks a world capture
// instead of silently producing an incomplete identity map.
func (d *desktop) checkpointIdentityLevels(activeLevel string) (json.RawMessage, error) {
	levels := make([]fields, 0, len(d.visitHistories))
	ids := make([]string, 0, len(d.visitHistories))
	for id := range d.visitHistories {
		if id != activeLevel {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	for _, id := range ids {
		record := d.visitHistories[id]
		if record.unavailable != "" || len(record.history) == 0 || len(record.catalogHash) != 64 {
			return nil, errors.New("전체 세계 캡처에는 모든 방문의 완전한 생성 이력과 컴파일 지문이 필요합니다.")
		}
		var saved struct {
			Lifecycle struct {
				Registry json.RawMessage `json:"registry"`
			} `json:"lifecycle"`
		}
		if len(d.visits[id]) == 0 || json.Unmarshal(d.visits[id], &saved) != nil || len(saved.Lifecycle.Registry) == 0 {
			return nil, errors.New("전체 세계 캡처에 방문 객체 등록부가 없습니다.")
		}
		var registry enginewire.ActorRegistrySnapshot
		if json.Unmarshal(saved.Lifecycle.Registry, &registry) != nil || registry.Session != d.logicalSession || registry.LevelID != id ||
			registry.Session != record.boundary.Session || registry.LevelID != record.boundary.LevelID || registry.Revision != record.boundary.Revision || registry.NextGeneration != record.boundary.NextGeneration {
			return nil, errors.New("전체 세계 캡처의 방문 등록부와 생성 이력이 다릅니다.")
		}
		levels = append(levels, fields{"levelId": id, "catalogHash": record.catalogHash, "registry": saved.Lifecycle.Registry, "history": record.history})
	}
	raw, err := json.Marshal(levels)
	if err != nil || len(raw) > enginewire.MaxCheckpointIdentityBytes {
		return nil, errors.New("전체 세계 캡처의 방문 identity 목록이 4 MiB 한도를 초과했습니다.")
	}
	return raw, nil
}

// captureActiveWorldCheckpoint is the desktop's private bridge to the child
// engine. The F4 slot UI/storage path may consume this result after its own
// source and target preparation; this method does not publish or persist it.
func (d *desktop) captureActiveWorldCheckpoint(ctx context.Context) (enginewire.CaptureResult, error) {
	v := d.runtimeVisit
	if d.run == "" || v == nil || v.checkpointBasis == nil || v.lastBoundary == nil {
		return enginewire.CaptureResult{}, errors.New("전체 세계 캡처에 검증된 활성 방문이 없습니다.")
	}
	levels, err := d.checkpointIdentityLevels(v.lastBoundary.LevelID)
	if err != nil {
		return enginewire.CaptureResult{}, err
	}
	return d.app.hostEngine.CaptureWorldCheckpoint(ctx, d.run, *v.lastBoundary, levels)
}
