package studioapp

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

func (d *desktop) load() error {
	if d.loading {
		return nil
	}
	file, err := d.app.readProject()
	if err != nil {
		return err
	}
	d.storedRevision = file.Revision
	d.undo, d.redo = nil, nil
	switch {
	case file.Game != nil:
		d.project = *file.Game
	case file.Scene != nil:
		d.project = singleLevel(*file.Scene)
	default:
		// Initial template generation is a worker job too. Do not prevent
		// heartbeat/quit handling while waiting for that child to finish.
		d.loading = true
		d.version++
		version := d.version
		go func() {
			var starter json.RawMessage
			err := d.app.job(d.ctx, fields{"kind": "starter", "template": "grove"}, &starter)
			d.post(taskResult{kind: "loadStarter", version: version, raw: starter, err: err})
		}()
		return nil
	}
	if err := d.prepareProject(d.project); err != nil {
		return err
	}
	undoRefs, undoRefsWarning := decodeProjectEditHistoryRefs(file.UndoSnapshots)
	redoRefs, redoRefsWarning := decodeProjectEditHistoryRefs(file.RedoSnapshots)
	var undoWarning, redoWarning bool
	d.undo, undoWarning = loadProjectEditHistory(d.app.dir, undoRefs)
	d.redo, redoWarning = loadProjectEditHistory(d.app.dir, redoRefs)
	undoWarning = undoWarning || undoRefsWarning
	redoWarning = redoWarning || redoRefsWarning
	retained := make(map[string]struct{}, len(d.undo)+len(d.redo))
	for _, stack := range [][]json.RawMessage{d.undo, d.redo} {
		for _, raw := range stack {
			retained[projectEditHistoryID(raw)] = struct{}{}
		}
	}
	pruneErr := pruneProjectEditHistory(d.app.dir, retained)
	if undoWarning || redoWarning || pruneErr != nil {
		d.state("프로젝트는 열었지만 일부 실행 취소 기록을 복원하지 못했습니다.")
	} else {
		d.state("준비")
	}
	return nil
}

func (d *desktop) prepareProject(project GameProject) error {
	d.project = project
	var err error
	d.document, err = d.project.portable()
	if err != nil {
		return err
	}
	view, err := d.project.view(d.project.ActiveLevelID)
	if err != nil {
		return err
	}
	d.scene, err = json.Marshal(view)
	if err != nil {
		return err
	}
	d.version++
	d.projectRevision = rand.Text()
	d.bake()
	return nil
}

// Bound both edit count and memory, since one undo item now holds all levels.
func boundedHistory(s []json.RawMessage, next json.RawMessage) []json.RawMessage {
	size, start := len(next), len(s)
	for start > 0 && len(s)-start < 39 && size+len(s[start-1]) <= 64<<20 {
		start--
		size += len(s[start])
	}
	if start > 0 {
		s = slices.Clone(s[start:])
	}
	return append(s, next)
}
func (d *desktop) change(raw json.RawMessage, msg, kind string) error {
	return d.changeWithFunctions(raw, msg, kind, nil)
}

func (d *desktop) changeWithFunctions(raw json.RawMessage, msg, kind string, functions *[]LogicFunction, uiEdits ...*GameUIEditPatch) error {
	return d.changeWithAssetSource(raw, msg, kind, functions, nil, uiEdits...)
}

func (d *desktop) changeWithAssetSource(raw json.RawMessage, msg, kind string, functions *[]LogicFunction, sourceUpdate *assetSourceUpdate, uiEdits ...*GameUIEditPatch) error {
	switch kind {
	case "undo", "redo", "open", "new":
		p, err := parseProject(raw)
		if err != nil {
			return err
		}
		return d.commit(p, msg, kind)
	}
	var updated Scene
	if err := json.Unmarshal(raw, &updated); err != nil {
		return err
	}
	if kind == "plan" {
		var ui *GameUIEditPatch
		if len(uiEdits) != 0 {
			ui = uiEdits[0]
		}
		updated.syncMovementSpeed()
		p, err := d.project.projectForPlan(Plan{Scene: updated, ProjectFunctions: functions, GameUIEdits: ui})
		if err != nil {
			return err
		}
		doc, err := p.portable()
		if err != nil {
			return err
		}
		if bytes.Equal(doc, d.document) {
			d.state(msg)
			return nil
		}
		return d.commit(p, msg, kind)
	}
	base := d.project.editable()
	// Asset deletion preserves the displayed model in every source definition
	// and explicit override, before the effective active scene is reconciled.
	if kind == "assetDelete" {
		for _, asset := range base.Assets {
			if updated.assetPosition(asset.ID) < 0 {
				if err := base.inlinePrefabAsset(asset); err != nil {
					return err
				}
			}
		}
		base.Assets = updated.Assets
	}
	updated.syncMovementSpeed()
	p, err := base.reconcilePrefabLevelEdit(base.ActiveLevelID, updated)
	if err != nil {
		return err
	}
	if kind == "convertActor" || kind == "convertPlayer" {
		p.Version = max(p.Version, gameComponentTypesVersion)
		if p.ComponentTypes == nil {
			p.ComponentTypes = []ComponentTypeDefinition{}
		}
	}
	if functions != nil {
		p.ProjectFunctions = cloneFunctions(*functions)
		if p.Version < 8 && len(p.ProjectFunctions) == 0 {
			p.ProjectFunctions = nil
		}
	}
	// Only library commands may alter shared data. A planner that rebuilds
	// a level cannot implicitly discard assets referenced by the other levels.
	switch kind {
	case "assetImport", "assetReimport", "assetSourceEdit", "assetDelete", "assetRename", "assetBaseColorSet", "assetPBRTextureMapsSet", "assetStorageFolderSet", "assetTagsSet", "assetMetadataSet":
		p.Assets = updated.Assets
	}
	if kind == "assetDelete" && len(p.AssetSources) > 0 {
		retained := make(map[string]string, len(p.AssetSources))
		for _, asset := range p.Assets {
			if source, ok := p.AssetSources[asset.ID]; ok {
				retained[asset.ID] = source
			}
		}
		p.AssetSources = retained
	}
	if sourceUpdate != nil {
		if updated.assetPosition(sourceUpdate.AssetID) < 0 {
			return errors.New("OBJ 원본을 연결할 프로젝트 에셋을 찾을 수 없습니다.")
		}
		if sourceUpdate.Remove {
			delete(p.AssetSources, sourceUpdate.AssetID)
		} else {
			if p.AssetSources == nil {
				p.AssetSources = make(map[string]string)
			}
			p.AssetSources[sourceUpdate.AssetID] = sourceUpdate.Text
		}
	}
	p.syncGameDefinitions(updated.Logic)
	if p.Version < 3 {
		p.Name = updated.Name
	}
	if err := p.repairDestinationsFrom(&d.project); err != nil {
		return err
	}
	return d.commit(p, msg, kind)
}

// Persist the entire document before publishing to either UI or history.
func (d *desktop) commit(p GameProject, msg, kind string) error {
	p.promoteVersion()
	if err := p.validate(); err != nil {
		return err
	}
	doc, err := p.portable()
	if err != nil {
		return err
	}
	if len(doc) > maxGameFileBytes {
		return errors.New("프로젝트 파일은 32 MiB까지 지원합니다. 모델이나 레벨 수를 줄이세요.")
	}
	// A generated starter may exist only in memory before the first commit. A
	// missing project file is a conflict only when this host had a stored revision.
	if len(d.document) != 0 {
		current, err := d.app.readProject()
		if err != nil && kind != "projectGenerationRestore" {
			return fmt.Errorf("현재 저장된 프로젝트를 확인하지 못해 변경을 저장하지 않았습니다: %w", err)
		}
		if err == nil && current.Game == nil && current.Scene == nil && kind != "projectGenerationRestore" {
			if d.storedRevision != "" {
				return errors.New("저장된 프로젝트가 없어 변경을 저장하지 않았습니다. 프로젝트를 다시 연 뒤 변경하세요.")
			}
		}
		if err == nil && (current.Game != nil || current.Scene != nil) && current.Revision != d.storedRevision {
			return errors.New("다른 창에서 프로젝트가 변경되었습니다. 최신 프로젝트를 다시 연 뒤 변경하세요.")
		}
	}
	scene, err := p.view(p.ActiveLevelID)
	if err != nil {
		return err
	}
	current, err := json.Marshal(scene)
	if err != nil {
		return err
	}
	nextUndo, nextRedo, err := nextProjectEditHistory(d.undo, d.redo, d.document, kind)
	if err != nil {
		return err
	}
	undoSnapshots, redoSnapshots, retainedHistory, err := storeProjectEditHistory(d.app.dir, nextUndo, nextRedo)
	if err != nil {
		return err
	}
	saved := projectFile{
		Revision:      rand.Text(),
		UndoSnapshots: encodeProjectEditHistoryRefs(undoSnapshots),
		RedoSnapshots: encodeProjectEditHistoryRefs(redoSnapshots),
	}
	if p.Version >= 3 {
		saved.Game = &p
	} else {
		saved.Scene = &scene
	}
	if len(d.document) != 0 && d.storedRevision != "" {
		if err := archiveProjectGeneration(d.app.dir, d.document, time.Now().UTC(), kind == "projectGenerationRestore"); err != nil {
			return fmt.Errorf("이전 자동 저장 세대를 보존하지 못해 변경을 저장하지 않았습니다: %w", err)
		}
	}
	if err = writeJSONFile(filepath.Join(d.app.dir, "project.json"), saved); err != nil {
		return err
	}
	if d.pendingPlan != nil {
		d.pendingPlan = nil
		d.planRefineReady = false
		d.notice("프로젝트 변경이 저장되어 대기 중인 AI 변경안을 폐기했습니다.")
	}
	d.undo, d.redo = nextUndo, nextRedo
	if d.cancelEdit != nil {
		d.cancelEdit()
		d.cancelEdit = nil
	}
	if kind == "new" || kind == "open" {
		d.projectFilePath = ""
		d.folderPath = ""
		d.folderSnapshot = [32]byte{}
	}
	if p.ActiveLevelID != d.project.ActiveLevelID || kind == "new" || kind == "open" {
		d.history = nil
	}
	if kind == "projectGenerationRestore" {
		d.history = nil
	}
	d.document, d.project, d.scene = doc, p, current
	d.projectRevision = saved.Revision
	d.storedRevision = saved.Revision
	_ = pruneProjectEditHistory(d.app.dir, retainedHistory)
	if d.cancelUIPreview != nil {
		d.cancelUIPreview()
		d.cancelUIPreview = nil
	}
	d.uiPreviewPending = nil
	d.version++
	d.state(msg)
	libraryOnly := kind == "gameUISet" || kind == "componentTypesSet" || isGameUIAuthoringCommand(kind) || isGameReleaseCommand(kind) || isProjectSaveCommand(kind) || kind == "assetImport" || kind == "assetRename" || kind == "assetDelete" || kind == "assetDeduplicate" || kind == "assetStorageFolderSet" || kind == "assetTagsSet" || kind == "assetMetadataSet" || kind == "levelStart" || kind == "projectRename" || kind == "levelRename"
	if !libraryOnly || d.geometry == nil {
		d.bake()
	}
	return nil
}

func (d *desktop) changeLevel(op desktopInput) error {
	p := d.project.editable()
	p.Version = max(p.Version, 3)
	var msg string
	switch op.Type {
	case "projectRename":
		n := strings.TrimSpace(op.Name)
		if !validName(n) {
			return errors.New("프로젝트 이름은 1~80자로 입력하세요.")
		}
		p.Name = n
		msg = "프로젝트 이름을 변경했습니다."
	case "portalSet", "portalClear":
		scene, err := p.view(p.ActiveLevelID)
		if err != nil {
			return err
		}
		found := false
		for i, o := range scene.Objects {
			if o.ID == op.Selection && o.hasRole("exit") {
				found = true
				if op.Type == "portalClear" {
					scene.Objects[i].Portal = nil
				} else {
					scene.Objects[i].Portal = &Portal{op.TargetLevelID, op.TargetActorID}
				}
				break
			}
		}
		if !found {
			return errors.New("연결할 관문 액터를 선택하세요.")
		}
		p, err = p.reconcilePrefabLevelEdit(p.ActiveLevelID, scene)
		if err != nil {
			return err
		}
		msg = "관문의 목적지를 변경했습니다."
	default:
		var err error
		msg, err = p.editLevel(op)
		if err != nil {
			return err
		}
	}
	return d.commit(p, msg, op.Type)
}
