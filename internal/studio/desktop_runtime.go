package studioapp

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"vibereal.studio/editor/internal/enginehost"
	"vibereal.studio/editor/internal/enginewire"
	"vibereal.studio/editor/internal/gameuipng"
)

type runtimePrototype struct {
	ID       string         `json:"id"`
	Object   Object         `json:"object"`
	Collider *runtimeBounds `json:"collider,omitempty"`
}
type runtimeBounds struct {
	Half   []float64 `json:"half"`
	Offset []float64 `json:"offset"`
}
type runtimeMeshResult struct {
	Parts              []enginewire.RuntimePart          `json:"parts"`
	PrototypeMeshes    []enginewire.RuntimePrototypeMesh `json:"prototypeMeshes"`
	EnvironmentMeshKey string                            `json:"environmentMeshKey"`
	Colliders          []struct {
		PrototypeID string    `json:"prototypeId"`
		Half        []float64 `json:"half"`
		Offset      []float64 `json:"offset"`
	} `json:"colliders"`
}

func nativeRuntimeLights(raw json.RawMessage) ([]enginewire.RuntimeLight, error) {
	var scene Scene
	if err := json.Unmarshal(raw, &scene); err != nil {
		return nil, errors.New("실행 장면의 광원 설정을 읽을 수 없습니다.")
	}
	lights := make([]enginewire.RuntimeLight, 0, 8)
	for _, object := range scene.Objects {
		if object.Components == nil || object.Components.Light == nil {
			continue
		}
		component := object.Components.Light
		if component.CastShadow && component.Kind != "directional" {
			return nil, fmt.Errorf("네이티브 실시간 그림자는 현재 방향광만 지원합니다. 광원 ‘%s’의 그림자를 끄거나 방향광으로 바꾸세요.", object.Name)
		}
		lights = append(lights, enginewire.RuntimeLight{
			ObjectID: object.ID, Kind: component.Kind, Color: component.Color,
			Intensity: component.Intensity, Distance: component.Distance, Angle: component.Angle,
			Penumbra: component.Penumbra, Decay: component.Decay, CastShadow: component.CastShadow,
			ShadowResolution: component.ShadowResolution,
		})
	}
	if len(lights) > enginewire.MaxRuntimeLights {
		return nil, errors.New("네이티브 실행은 장면당 광원을 8개까지 지원합니다.")
	}
	return lights, nil
}

type desktopRuntimeVisit struct {
	epoch                            string
	revision                         uint64
	alphaSupported                   bool
	scene, library, config, restored json.RawMessage
	generationHistory                json.RawMessage
	behavior, meshScene              json.RawMessage
	prototypes                       []runtimePrototype
	context                          json.RawMessage
	checkpointBasis                  *enginewire.CheckpointBasis
	restoreCandidate                 *enginewire.RestoreCandidate
	lastBoundary                     *enginewire.CaptureBoundary
	ui                               *enginewire.GameUIStart
	pendingUIViewport                *enginewire.UIViewport
	ackDeadline                      time.Time
	cancel                           context.CancelFunc
}

// A recovered native device requests the current idle scene again. This never
// restarts a game or installs an authoring mesh over an active runtime catalog.
func (d *desktop) restoreReadyGeometry() {
	if d.run == "" && !d.wantPlay && d.geometry != nil {
		d.send(fields{"type": "mesh", "parts": d.geometry.Parts})
	}
}

func (d *desktop) wantRuntime() bool {
	if !d.wantPlay {
		return false
	}
	view, err := d.project.view(d.playLevel)
	return err == nil && (view.Version >= 4 || d.project.UI != nil)
}

// Seed the runtime from one validated compiler result. Public authoring 12 adds
// reachable prefab programs and spawn-only prototypes; older scene grammars
// retain their existing seed catalog and behavior semantics.
func seedRuntimeVisit(scene, library json.RawMessage, session, level string, compiled ...*compiledRuntimeLevel) (*desktopRuntimeVisit, error) {
	var authored Scene
	var raw map[string]json.RawMessage
	if json.Unmarshal(scene, &raw) != nil {
		return nil, errors.New("실행 장면을 읽을 수 없습니다.")
	}
	clean := make(map[string]json.RawMessage, len(raw))
	for name, value := range raw {
		if name != "arrivalGateId" && name != "visit" && name != "gameState" {
			clean[name] = value
		}
	}
	authoredJSON, err := json.Marshal(clean)
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(authoredJSON, &authored); err != nil {
		return nil, err
	}
	for i := range authored.Assets {
		if authored.Assets[i].assetKind() == "audio" {
			authored.Assets[i].AudioWAV = ""
		}
	}
	authoredJSON, err = json.Marshal(authored)
	if err != nil {
		return nil, err
	}
	visit := &desktopRuntimeVisit{epoch: rand.Text(), revision: 1, library: append(json.RawMessage(nil), library...), prototypes: make([]runtimePrototype, 0, len(authored.Objects))}
	catalog, actors := make([]fields, 0, len(authored.Objects)), make([]enginewire.ActorRegistrySeed, 0, len(authored.Objects))
	for i, object := range authored.Objects {
		id := fmt.Sprintf("prototype_%d", i)
		controller := object.controlled()
		catalog = append(catalog, fields{"id": id, "controller": controller})
		actors = append(actors, enginewire.ActorRegistrySeed{ID: object.ID, PrototypeID: id, ParentID: object.ParentID, Active: true})
		visit.prototypes = append(visit.prototypes, runtimePrototype{ID: id, Object: object})
	}
	if len(compiled) > 0 && compiled[0] != nil && len(compiled[0].Behavior) > 0 {
		visit.prototypes = compiled[0].Prototypes
		visit.behavior = compiled[0].Behavior
		catalog = make([]fields, 0, len(visit.prototypes))
		for _, p := range visit.prototypes {
			catalog = append(catalog, fields{"id": p.ID, "controller": p.Object.controlled()})
		}
	}
	visit.meshScene = authoredJSON
	projectVersion := 10
	if len(compiled) > 0 && compiled[0] != nil && compiled[0].ProjectVersion > 0 {
		projectVersion = compiled[0].ProjectVersion
	}
	visit.config, _ = json.Marshal(fields{"session": session, "levelId": level, "projectVersion": projectVersion, "catalog": catalog, "actors": actors})
	if _, err := enginewire.ParseActorRegistryContext(visit.config); err != nil {
		return nil, err
	}
	if state, exists := raw["visit"]; exists {
		var values map[string]json.RawMessage
		if json.Unmarshal(state, &values) != nil {
			return nil, errors.New("방문 상태를 읽을 수 없습니다.")
		}
		visit.restored = values["lifecycle"]
		delete(values, "lifecycle")
		raw["visit"], _ = json.Marshal(values)
	}
	// WAV payloads stay in the native player's project state. The simulation
	// child only needs asset IDs and kinds to validate bounded playback events.
	assets := authored.Assets
	if assets == nil {
		assets = []Asset{}
	}
	raw["assets"], _ = json.Marshal(assets)
	visit.scene, _ = json.Marshal(raw)
	return visit, nil
}

func (d *desktop) prepareRuntime(scene, library json.RawMessage, compiled ...*compiledRuntimeLevel) error {
	if d.runtimeVisit != nil {
		return errors.New("실행 자원을 이미 준비하고 있습니다.")
	}
	visit, err := seedRuntimeVisit(scene, library, d.logicalSession, d.playLevel, compiled...)
	if err != nil {
		return err
	}
	visit.alphaSupported = d.viewportAlphaSupported
	if len(d.document) > 0 && len(compiled) > 0 && compiled[0] != nil {
		if savegameRuntime, savegameErr := compileSavegameRuntime(d.document, d.playLevel); savegameErr == nil {
			visit.checkpointBasis = &enginewire.CheckpointBasis{Version: 1, ContentHash: savegameRuntime.ContentHash, CatalogHash: savegameRuntime.Origins.CatalogHash}
		}
	}
	if d.activeSavegameRestore != nil {
		visit.restoreCandidate = d.activeSavegameRestore.Candidate
	}
	if err := d.restoreVisitHistory(visit, d.playLevel); err != nil {
		return err
	}
	if d.runtimeResourceRevision >= enginewire.ActorRegistryMaxSafeInteger {
		return errors.New("실행 자원 번호를 모두 사용했습니다. 앱을 다시 실행하세요.")
	}
	d.runtimeResourceRevision++
	visit.revision = d.runtimeResourceRevision
	if d.project.UI != nil {
		visit.ui, err = d.runtimeUIStart()
		if err != nil {
			return err
		}
	}
	ctx, cancel := context.WithCancel(d.ctx)
	visit.cancel = cancel
	d.runtimeVisit = visit
	d.state("GPU 자원을 준비하고 있습니다.")
	// The mesh worker validates the authoring scene, excluding host-only state.
	prototypes := make([]fields, 0, len(visit.prototypes))
	for _, prototype := range visit.prototypes {
		prototypes = append(prototypes, fields{"id": prototype.ID, "object": prototype.Object})
	}
	request := fields{"kind": "runtimeMesh", "scene": visit.meshScene, "projectFunctions": json.RawMessage(library), "prototypes": prototypes, "alphaSupported": visit.alphaSupported}
	go func() {
		var result runtimeMeshResult
		err := d.app.jobWithPriority(ctx, request, &result, engineJobPriorityUrgent)
		if ctx.Err() == nil {
			d.post(taskResult{kind: "runtimeMesh", run: visit.epoch, runtimeMesh: &result, err: err})
		}
	}()
	return nil
}

func (v *desktopRuntimeVisit) installMesh(mesh *runtimeMeshResult) (enginewire.RuntimePrepare, error) {
	var scene struct{ Theme string }
	_ = json.Unmarshal(v.scene, &scene)
	lights, err := nativeRuntimeLights(v.meshScene)
	if err != nil {
		return enginewire.RuntimePrepare{}, err
	}
	parts := append([]enginewire.RuntimePart(nil), mesh.Parts...)
	textures, err := runtimePBRTextures(parts, v.meshScene)
	if err != nil {
		return enginewire.RuntimePrepare{}, err
	}
	prepare := enginewire.RuntimePrepare{Type: "runtimePrepare", VisitEpoch: v.epoch, ResourceRevision: v.revision, RegistryConfig: v.config, Theme: scene.Theme, EnvironmentMeshKey: mesh.EnvironmentMeshKey, Parts: parts, Textures: textures, PrototypeMeshes: mesh.PrototypeMeshes, Lights: lights}
	if v.ui != nil {
		var library struct {
			Images        json.RawMessage `json:"images"`
			ReferenceSize [2]int          `json:"referenceSize"`
		}
		if err := json.Unmarshal(v.ui.UI, &library); err != nil {
			return prepare, err
		}
		prepare.UI = &enginewire.RuntimeUICatalog{Version: 1, Images: library.Images, ReferenceSize: library.ReferenceSize}
	}
	raw, err := json.Marshal(prepare)
	if err != nil {
		return prepare, err
	}
	_, counts, err := enginewire.ValidateRuntimePrepare(raw)
	if err != nil {
		return prepare, err
	}
	bounds := map[string]*runtimeBounds{}
	for _, c := range mesh.Colliders {
		if bounds[c.PrototypeID] != nil {
			return prepare, errors.New("원본 충돌 범위가 중복됐습니다.")
		}
		bounds[c.PrototypeID] = &runtimeBounds{Half: c.Half, Offset: c.Offset}
	}
	prototypes := append([]runtimePrototype(nil), v.prototypes...)
	for i := range prototypes {
		p := &prototypes[i]
		if p.Object.Body != nil {
			if bounds[p.ID] == nil {
				return prepare, errors.New("원본의 충돌 범위가 없습니다.")
			}
			p.Collider = bounds[p.ID]
			delete(bounds, p.ID)
		}
	}
	if len(bounds) != 0 {
		return prepare, errors.New("알 수 없는 원본의 충돌 범위입니다.")
	}
	vertices := make([]fields, 0, len(mesh.PrototypeMeshes))
	for _, mapping := range mesh.PrototypeMeshes {
		count := 0
		if mapping.MeshKey != nil {
			count = counts[*mapping.MeshKey]
		}
		vertices = append(vertices, fields{"prototypeId": mapping.PrototypeID, "vertices": count})
	}
	lifecycle := fields{"config": json.RawMessage(v.config), "prototypes": prototypes, "renderBudget": fields{"environmentVertices": counts[mesh.EnvironmentMeshKey], "prototypeVertices": vertices}}
	if len(v.behavior) > 0 {
		lifecycle["behavior"] = v.behavior
	}
	if len(v.restored) > 0 {
		lifecycle["visit"] = json.RawMessage(v.restored)
	}
	if len(v.generationHistory) > 0 {
		lifecycle["generationHistory"] = json.RawMessage(v.generationHistory)
	}
	context, err := json.Marshal(lifecycle)
	if err != nil {
		return prepare, err
	}
	start := enginewire.Start{Version: enginewire.Version, Type: "start", Scene: v.scene, Colliders: []enginewire.Collider{}, ProjectFunctions: v.library, Lifecycle: context, VisitEpoch: v.epoch, ResourceRevision: v.revision, UI: v.ui, CheckpointBasis: v.checkpointBasis}
	encoded, err := enginewire.Marshal(start, enginewire.MaxStartWithHistoryBytes-1)
	if err == nil {
		_, err = enginewire.ValidateStart(encoded)
	}
	if err != nil {
		return prepare, err
	}
	v.context = context
	return prepare, nil
}

// runtimePBRTextures resolves only maps referenced by the prepared mesh
// catalog. Image bytes stay PNG-compressed across IPC and are decoded at the
// native GPU staging boundary. Each image/origin pair gets one resident slot.
func runtimePBRTextures(parts []enginewire.RuntimePart, rawScene []byte) ([]enginewire.RuntimeTexture, error) {
	var scene struct {
		Assets []Asset `json:"assets"`
	}
	if err := json.Unmarshal(rawScene, &scene); err != nil {
		return nil, errors.New("실행 메시의 PBR 이미지를 읽을 수 없습니다.")
	}
	assets := make(map[string]Asset, len(scene.Assets))
	for _, asset := range scene.Assets {
		if asset.ID == "" || assets[asset.ID].ID != "" {
			return nil, errors.New("실행 메시의 에셋 ID가 중복되었습니다.")
		}
		assets[asset.ID] = asset
	}
	type sourceKey struct{ imageID, uvOrigin string }
	textureIDs := make(map[sourceKey]string)
	textures := make([]enginewire.RuntimeTexture, 0)
	for i := range parts {
		if parts[i].PBR == nil {
			continue
		}
		pbr := *parts[i].PBR
		origin := pbr.UVOrigin
		if origin == "" {
			origin = "bottom-left"
		}
		if origin != "top-left" && origin != "bottom-left" {
			return nil, errors.New("실행 메시의 PBR UV 원점을 확인하세요.")
		}
		resolve := func(role, imageID string) (string, error) {
			if imageID == "" {
				return "", nil
			}
			key := sourceKey{imageID: imageID, uvOrigin: origin}
			textureID := textureIDs[key]
			if textureID != "" {
				return textureID, nil
			}
			image, exists := assets[key.imageID]
			context := fmt.Sprintf("실행 메시 파트 ID ‘%s’의 %s PBR 텍스처", parts[i].ID, role)
			if !exists {
				return "", fmt.Errorf("%s 이미지 ID ‘%s’를 찾을 수 없습니다.", context, imageID)
			}
			if image.assetKind() != "image" {
				return "", fmt.Errorf("%s 참조 ID ‘%s’가 PNG 이미지 에셋을 가리키지 않습니다.", context, imageID)
			}
			info, err := gameuipng.Inspect(image.PNG)
			if err != nil {
				return "", fmt.Errorf("%s PNG 이미지 ID ‘%s’의 데이터가 잘못되었습니다.", context, imageID)
			}
			textureID = fmt.Sprintf("texture_%d", len(textures))
			textureIDs[key] = textureID
			textures = append(textures, enginewire.RuntimeTexture{ID: textureID, Width: info.Width, Height: info.Height, PNG: image.PNG, UVOrigin: origin})
			return textureID, nil
		}
		var err error
		if pbr.BaseColorTextureID, err = resolve("기본색", pbr.BaseColorImageID); err != nil {
			return nil, err
		}
		if pbr.NormalTextureID, err = resolve("법선", pbr.NormalImageID); err != nil {
			return nil, err
		}
		if pbr.MetalRoughnessTextureID, err = resolve("금속·거칠기", pbr.MetalRoughnessImageID); err != nil {
			return nil, err
		}
		pbr.BaseColorImageID, pbr.NormalImageID, pbr.MetalRoughnessImageID = "", "", ""
		pbr.UVOrigin = ""
		parts[i].PBR = &pbr
	}
	return textures, nil
}

func (d *desktop) finishRuntimeMesh(result taskResult) {
	v := d.runtimeVisit
	if v == nil || v.epoch != result.run || !d.wantPlay {
		return
	}
	if result.err == nil && result.runtimeMesh == nil {
		result.err = errors.New("실행 메시 응답이 없습니다.")
	}
	var prepare enginewire.RuntimePrepare
	if result.err == nil {
		prepare, result.err = v.installMesh(result.runtimeMesh)
	}
	if result.err != nil {
		d.failRuntimeStart("게임 실행 준비 실패 · " + result.err.Error())
		return
	}
	v.ackDeadline = time.Now().Add(10 * time.Second)
	d.send(prepare)
}

func (d *desktop) failRuntimeStart(message string) {
	restore := d.activeSavegameRestore
	d.stop()
	d.state(message)
	if restore != nil && !restore.Loaded {
		d.savegameSlotNotice(restore.RequestID, message)
	}
}

func (d *desktop) runtimePrepared(ack desktopInput) error {
	v := d.runtimeVisit
	if v == nil || ack.VisitEpoch != v.epoch || ack.ResourceRevision != v.revision {
		return nil
	}
	if !ack.OK {
		return errors.New("화면이 GPU 자원을 준비하지 못했습니다. " + ack.Message)
	}
	if v.ackDeadline.IsZero() {
		return nil
	} // Duplicate successful ACK after an already started visit.
	if time.Now().After(v.ackDeadline) {
		return errors.New("GPU 자원 준비 확인 시간이 초과되었습니다.")
	}
	if err := v.acceptUIViewport(ack.UIViewport); err != nil {
		return err
	}
	id, err := d.app.hostEngine.StartLifecycle(v.scene, []enginehost.Collider{}, v.library, enginehost.LifecycleOptions{Context: v.context, AuthoringProjectVersion: d.project.Version, VisitEpoch: v.epoch, ResourceRevision: v.revision, UI: v.ui, CheckpointBasis: v.checkpointBasis, RestoreCandidate: v.restoreCandidate, Debugger: d.debuggerConfiguration()})
	if err != nil {
		return err
	}
	// Resize can arrive while native resource preparation is still pending.
	// Start is bound to the original revision-1 ACK; replay its newest queued
	// viewport before publishing the run so the renderer is not stranded on 1.
	if v.pendingUIViewport != nil {
		if err := d.app.hostEngine.UIViewport(id, *v.pendingUIViewport); err != nil {
			d.app.hostEngine.Stop(id)
			return err
		}
		v.pendingUIViewport = nil
	}
	v.ackDeadline = time.Time{}
	restore := d.activeSavegameRestore
	if err := d.attachRun(id); err != nil {
		return err
	}
	if restore != nil {
		restore.RunID = id
		if restore.Candidate != nil && len(restore.Candidate.MigrationPlan) != 0 {
			restore.MigrationPending = true
			restore.TargetDataVersion = restore.Candidate.ToDataVersion
		}
		// The candidate is consumed by the first fresh host only. Keep the load
		// receipt pending until the native view accepts a frame, but never replay
		// the candidate when that run crosses a portal.
		restore.Candidate = nil
		restore.HostFrameValidated = false
		restore.FrameVisitEpoch = ""
		restore.FrameResourceRevision = 0
	}
	return nil
}
