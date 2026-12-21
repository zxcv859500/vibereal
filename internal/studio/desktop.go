package studioapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"vibereal.studio/editor/internal/enginehost"
	"vibereal.studio/editor/internal/enginewire"
	"vibereal.studio/editor/internal/gameuipng"
)

type fields = map[string]any

type desktopInput struct {
	Type string
	SettingsChange
	Backend, Path, Selection, Prompt, Template, Kind string
	PlanToken                                        string   `json:"planToken"`
	Preview                                          bool     `json:"preview"`
	AssetID                                          string   `json:"assetId"`
	ReplacementAssetID                               string   `json:"replacementAssetId"`
	BundleFolder                                     string   `json:"bundleFolder"`
	Tags                                             []string `json:"tags"`
	License                                          string   `json:"license"`
	SourceURL                                        string   `json:"sourceUrl"`
	Creator                                          string   `json:"creator"`
	CreationTool                                     string   `json:"creationTool"`
	BaseColorImageID                                 string   `json:"baseColorImageId"`
	NormalImageID                                    string   `json:"normalImageId"`
	MetalRoughnessImageID                            string   `json:"metalRoughnessImageId"`
	SourceText                                       string   `json:"sourceText"`
	GenerationID                                     string   `json:"generationId"`
	GenerationKind                                   string   `json:"generationKind"`
	GenerationName                                   string   `json:"generationName"`
	GenerationRequestID                              string   `json:"generationRequestId"`
	Target                                           string   `json:"target"`
	LevelID                                          string   `json:"levelId"`
	TargetLevelID                                    string   `json:"targetLevelId"`
	TargetActorID                                    string   `json:"targetActorId"`
	Object                                           *Object
	Logic                                            *GameplayLogic             `json:"logic"`
	ProjectFunctions                                 json.RawMessage            `json:"projectFunctions"`
	GameUI                                           json.RawMessage            `json:"gameUI"`
	ComponentTypesJSON                               string                     `json:"componentTypesJSON"`
	ComponentsJSON                                   string                     `json:"componentsJSON"`
	UIRequestID                                      string                     `json:"uiRequestId"`
	ScreenID                                         string                     `json:"screenId"`
	UIWidth                                          float64                    `json:"width"`
	UIHeight                                         float64                    `json:"height"`
	UIVariables                                      map[string]json.RawMessage `json:"variables"`
	UIScreen                                         *GameUIScreen              `json:"screen"`
	UIQuestData                                      []gameUIQuestVariable      `json:"questData"`
	UIVersion                                        *int                       `json:"uiVersion"`
	UIViewport                                       *enginewire.GameUIViewport `json:"uiViewport"`
	UIReferenceSize                                  *GameUIReferenceSize       `json:"referenceSize"`
	UIImageID                                        string                     `json:"imageId"`
	UIDraftRevision                                  string                     `json:"draftRevision"`
	BaseProjectRevision                              string                     `json:"baseProjectRevision"`
	SaveRequestID                                    string                     `json:"saveRequestId"`
	SaveSlot                                         string                     `json:"slot"`
	SaveLabel                                        string                     `json:"label"`
	SaveExpectedRevision                             string                     `json:"expectedRevision"`
	SaveBackupRevision                               string                     `json:"backupRevision"`
	SaveEnabled                                      *bool                      `json:"saveEnabled"`
	SaveDataVersion                                  *uint32                    `json:"dataVersion"`
	SaveMigrationsJSON                               string                     `json:"migrationsJSON"`
	ReleaseRequestID                                 string                     `json:"releaseRequestId"`
	ReleaseTitle                                     string                     `json:"title"`
	ReleaseVersionString                             string                     `json:"versionString"`
	ReleaseBuild                                     *int                       `json:"build"`
	ReleaseWindowPreset                              *int                       `json:"windowPreset"`
	ReleaseWindowMode                                *int                       `json:"windowMode"`
	ReleaseGraphicsQuality                           *int                       `json:"graphicsQuality"`
	ReleaseInteractionKey                            *string                    `json:"interactionKey"`
	ReleaseSaveLocation                              string                     `json:"saveLocation"`
	ReleaseIconAction                                string                     `json:"iconAction"`
	ReleaseIconPath                                  string                     `json:"iconPath"`
	PrefabRequestID                                  string                     `json:"prefabRequestId"`
	PrefabID                                         string                     `json:"prefabId"`
	InstanceID                                       string                     `json:"instanceId"`
	PrefabDefinition                                 *PrefabDefinition          `json:"prefabDefinition"`
	PrefabPlacement                                  *PrefabPlacement           `json:"prefabPlacement"`
	PrefabBindings                                   *PrefabBindings            `json:"prefabBindings"`
	PrefabRuleIDs                                    []string                   `json:"prefabRuleIds"`
	PrefabStateMachineIDs                            []string                   `json:"prefabStateMachineIds"`
	PrefabOverrideIndices                            []int                      `json:"prefabOverrideIndices"`
	PrefabInstanceBindings                           []PrefabInstanceBindings   `json:"prefabInstanceBindings"`
	UpgradeLegacyLevels                              []string                   `json:"upgradeLegacyLevels"`
	UnpackInstances                                  bool                       `json:"unpackInstances"`
	Keys                                             []string
	Jump                                             int64
	Interact                                         *int64 `json:"interact"`
	Paused                                           bool
	Debugger                                         *enginewire.DebuggerCommand `json:"debugger"`
	VisitEpoch                                       string                      `json:"visitEpoch"`
	ResourceRevision                                 uint64                      `json:"resourceRevision"`
	OK                                               bool                        `json:"ok"`
	Message                                          string                      `json:"message"`
	Name, Theme, Mode                                string
	Seconds, Goal                                    *int
	Speed, Gravity                                   *float64
}

type meshResult struct {
	Parts     json.RawMessage       `json:"parts"`
	Textures  []desktopMeshTexture  `json:"textures,omitempty"`
	Warnings  []string              `json:"warnings,omitempty"`
	Colliders []enginehost.Collider `json:"colliders"`
}
type desktopMeshTexture struct {
	ID       string `json:"id"`
	ImageID  string `json:"imageId,omitempty"`
	Width    uint32 `json:"width,omitempty"`
	Height   uint32 `json:"height,omitempty"`
	PNG      string `json:"png,omitempty"`
	UVOrigin string `json:"uvOrigin"`
}

func (m *meshResult) resolveTextures(assets []Asset) error {
	if len(m.Textures) == 0 {
		return nil
	}
	if len(m.Textures) > 128 {
		return errors.New("네이티브 뷰포트 PBR 텍스처는 128개까지입니다.")
	}
	images := make(map[string]Asset, len(assets))
	for _, asset := range assets {
		if asset.assetKind() == "image" {
			images[asset.ID] = asset
		}
	}
	seen := make(map[string]bool, len(m.Textures))
	textureRGBABytes := make(map[string]int64, len(m.Textures))
	var pngBytes int
	var rgbaBytes int64
	for i := range m.Textures {
		texture := &m.Textures[i]
		if !idPattern.MatchString(texture.ID) || seen[texture.ID] || (texture.UVOrigin != "top-left" && texture.UVOrigin != "bottom-left") {
			return errors.New("네이티브 뷰포트 PBR 텍스처 참조가 잘못되었습니다.")
		}
		seen[texture.ID] = true
		image, ok := images[texture.ImageID]
		if !ok || texture.ImageID == "" {
			return errors.New("네이티브 뷰포트 PBR 이미지 에셋을 찾을 수 없습니다.")
		}
		info, err := gameuipng.Inspect(image.PNG)
		if err != nil || info.Width > 2048 || info.Height > 2048 {
			return errors.New("네이티브 뷰포트 PBR PNG의 형식이나 크기를 확인하세요.")
		}
		pngBytes += len(image.PNG)
		rgbaBytes += info.RGBABytes
		if pngBytes > enginewire.MaxRuntimeTexturePNGBytes || rgbaBytes > enginewire.MaxRuntimeTextureRGBABytes {
			return errors.New("네이티브 뷰포트 PBR 텍스처가 메모리 한도를 넘었습니다.")
		}
		texture.Width, texture.Height, texture.PNG = uint32(info.Width), uint32(info.Height), image.PNG
		texture.ImageID = ""
		textureRGBABytes[texture.ID] = info.RGBABytes
	}
	var parts []struct {
		PBR *enginewire.RuntimePBRMaterial `json:"pbr"`
	}
	if len(m.Parts) > 0 && string(m.Parts) != "null" {
		if err := json.Unmarshal(m.Parts, &parts); err != nil {
			return errors.New("네이티브 뷰포트 PBR 메시 자료가 잘못되었습니다.")
		}
	}
	usedResources := make(map[string]bool)
	var residentTextureBytes int64
	for _, part := range parts {
		if part.PBR == nil {
			continue
		}
		for _, texture := range []struct {
			id         string
			colorSpace string
		}{
			{id: part.PBR.BaseColorTextureID, colorSpace: "srgb"},
			{id: part.PBR.NormalTextureID, colorSpace: "linear"},
			{id: part.PBR.MetalRoughnessTextureID, colorSpace: "linear"},
		} {
			if texture.id == "" {
				continue
			}
			bytes, ok := textureRGBABytes[texture.id]
			if !ok {
				return errors.New("네이티브 뷰포트 PBR 텍스처 참조를 찾을 수 없습니다.")
			}
			resourceKey := texture.colorSpace + "\x00" + texture.id
			if !usedResources[resourceKey] {
				residentTextureBytes += bytes
				usedResources[resourceKey] = true
			}
		}
	}
	if residentTextureBytes > enginewire.MaxRuntimeTextureRGBABytes {
		return errors.New("네이티브 뷰포트 PBR 텍스처 업로드가 32 MiB 한도를 넘습니다. 텍스처 해상도나 맵 조합을 줄이세요.")
	}
	return nil
}

type taskResult struct {
	kind                 string
	version              uint64
	run, message, prompt string
	raw                  json.RawMessage
	visitEpoch           string
	resourceRevision     uint64
	captureBoundary      *enginewire.CaptureBoundary
	projectFunctions     *[]LogicFunction
	gameUIEdits          *GameUIEditPatch
	projectCandidate     *GameProject
	planBaseProject      *GameProject
	assetSource          *assetSourceUpdate
	usage                *aiUsageSummary
	name                 string
	preview              bool
	portal               *Portal
	visit                json.RawMessage
	playTime             float64
	mesh                 *meshResult
	runtimeMesh          *runtimeMeshResult
	uiPreview            *gameUIPreviewResult
	portalCapture        *desktopPortalCapture
	captureResult        *enginewire.CaptureResult
	savegameSlotWork     *desktopSavegameSlotWork
	err                  error
}

type desktop struct {
	loading                   bool
	meshFailed                bool
	viewportAlphaSupported    bool
	exporting                 bool
	exports                   sync.WaitGroup
	app                       *studio
	ctx                       context.Context
	wire                      *desktopWriter
	writeErr                  error
	scene                     json.RawMessage
	project                   GameProject
	document                  json.RawMessage
	projectRevision           string
	assetDedupRevision        string
	assetDedupSummaries       map[string]assetDedupSummary
	projectFilePath           string
	folderPath                string
	folderSnapshot            [32]byte
	storedRevision            string
	releaseReceipt            *gameReleaseReceipt
	saveReceipt               *projectSaveReceipt
	saveSlotsSnapshot         *projectSaveSlotsSnapshot
	saveSlotsReceipt          *projectSaveSlotReceipt
	restoreRequestID          string
	savegameSlotBusy          bool
	savegameSlotCancel        context.CancelFunc
	savegameSlotGeneration    uint64
	savegameSlotType          string
	savegameSlotRequestID     string
	savegameContinueAvailable bool
	pendingSavegameRestore    *desktopSavegameRestore
	activeSavegameRestore     *desktopSavegameRestore
	playLevel, playOrigin     string
	playSessionStartedAt      time.Time
	playSessionBaseMS         uint64
	arrival                   *string
	visits                    map[string]json.RawMessage
	visitHistories            map[string]desktopVisitHistory
	pendingPortal             *desktopPortalCapture
	pendingPlan               *desktopPlanPreview
	planRefineReady           bool
	held                      enginehost.Input
	jumpBase                  int64
	interactBase              int64
	lastPointerInteract       int64
	gameState                 map[string]json.RawMessage
	transitions               levelTransitionBudget
	undo, redo                []json.RawMessage
	version                   uint64
	run                       string
	seq                       int64
	debuggerStart             enginewire.DebuggerStart
	debuggerCommandSequence   int64
	wantPlay                  bool
	geometry                  *meshResult
	logicalSession            string
	runtimeVisit              *desktopRuntimeVisit
	runtimeResourceRevision   uint64
	runtimeUIPhase            string
	cancelMesh, cancelEdit    context.CancelFunc
	results                   chan taskResult
	frames                    chan taskResult
	history                   []Turn
	prefabReceipt             *prefabReceipt
	uiReceipt                 *gameUIReceipt
	uiPreviewGeneration       uint64
	cancelUIPreview           context.CancelFunc
	uiPreviewActive           *gameUIPreviewWork
	uiPreviewPending          *gameUIPreviewWork
	uiPreviewWorkers          sync.WaitGroup
}

func canEnableInstanceOpen(readyForProject bool, initialOpenPath string, loading bool) bool {
	return readyForProject && initialOpenPath == "" && !loading
}

func (a *studio) desktop(ctx context.Context, in io.Reader, out io.Writer) (result error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	wire := newDesktopWriter(out)
	d := &desktop{app: a, ctx: ctx, wire: wire, results: make(chan taskResult, 16)}
	if a.game != nil {
		d.document = append(json.RawMessage(nil), a.gameDocument...)
	}
	defer func() {
		wasCanceled := ctx.Err() != nil
		if result == nil {
			wire.stopPending()
		}
		cancel()
		d.uiPreviewWorkers.Wait()
		d.endRun()
		if a.hostEngine != nil {
			a.hostEngine.Close()
		}
		a.closeJobs()
		d.exports.Wait()
		if result != nil {
			message := result.Error()
			if len(message) > 4096 {
				message = "화면과 엔진 사이의 통신이 종료되었습니다."
			}
			_ = wire.terminal(message)
		}
		if err := wire.finish(desktopWriteTimeout); result == nil && !wasCanceled {
			result = err
		}
		if c, ok := in.(io.Closer); ok {
			_ = c.Close()
		}
	}()
	reader := readDesktop(ctx, in)
	watch := time.NewTicker(100 * time.Millisecond)
	defer watch.Stop()
	openRequests := (<-chan string)(nil)
	initialOpenPath := a.initialOpenPath
	readyForProject := false
	enableOpenRequests := func() {
		// Queue file association requests until the UI handshake and initial
		// project load have completed, so startup cannot overwrite a new request.
		if canEnableInstanceOpen(readyForProject, initialOpenPath, d.loading) {
			openRequests = a.openRequests
		}
	}
	started, lastValid := time.Now(), time.Now()
	session := ""
	var lastSequence, lastNonce int64
	role := "editor"
	if a.game != nil {
		role = "player"
	}
	for d.writeErr == nil {
		select {
		case <-ctx.Done():
			return nil
		case err := <-wire.failed:
			return err
		case projectPath, ok := <-openRequests:
			if !ok {
				openRequests = nil
				continue
			}
			if err := d.handle(desktopInput{Type: "open", Path: projectPath}); err != nil {
				d.notice("연결된 프로젝트를 열지 못했습니다. " + err.Error())
			}
		case now := <-watch.C:
			if pending := d.runtimeVisit; pending != nil && !pending.ackDeadline.IsZero() && now.After(pending.ackDeadline) {
				d.failRuntimeStart("GPU 자원 준비 확인 시간이 초과되었습니다. 다시 플레이하세요.")
			}
			if d.savegameRestoreFrameAckExpired(now) {
				if restore := d.activeSavegameRestore; restore != nil && d.failSavegameRestoreRun(restore.RunID, "화면에서 복원된 첫 프레임을 수용하지 못했습니다.") {
					continue
				}
			}
			if session == "" && now.Sub(started) > desktopHandshakeTimeout {
				return errors.New("편집기의 통신 연결 확인 시간이 초과되었습니다. 같은 버전의 앱을 다시 실행하세요.")
			}
			if session != "" && now.Sub(lastValid) > desktopPeerTimeout {
				return errors.New("화면과의 연결이 10초 동안 응답하지 않았습니다.")
			}
			if reader.partial.Load() && desktopElapsed()-reader.progress.Load() > int64(desktopWriteTimeout) {
				return errors.New("화면에서 보내는 메시지가 5초 동안 완성되지 않았습니다.")
			}
			if wire.writing.Load() && desktopElapsed()-wire.progress.Load() > int64(desktopWriteTimeout) {
				err := errors.New("화면이 전송 데이터를 5초 동안 받지 않았습니다.")
				wire.abort(err)
				return err
			}
		case r := <-d.results:
			d.finish(r)
			enableOpenRequests()
		case r := <-d.frames:
			if r.run == d.run && d.run != "" {
				if d.runtimeVisit != nil && r.captureBoundary != nil {
					boundary := *r.captureBoundary
					d.runtimeVisit.lastBoundary = &boundary
				}
				frame := r.raw
				if requestID := d.noteSavegameRestoreHostFrame(r.run, r.visitEpoch, r.resourceRevision); requestID != "" {
					annotated, err := savegameRestoreFramePacket(frame, requestID)
					if err != nil {
						if d.failSavegameRestoreRun(r.run, err.Error()) {
							continue
						}
					} else {
						frame = annotated
					}
				}
				d.send(frame)
			}
		case packet, ok := <-reader.packets:
			if !ok || errors.Is(packet.err, io.EOF) {
				return errors.New("화면과의 연결이 종료 요청 없이 끊겼습니다.")
			}
			if packet.err != nil {
				return packet.err
			}
			if session == "" {
				welcome, id, viewportAlphaSupported, err := desktopWelcome(packet.raw, role)
				if err != nil {
					return err
				}
				if err = wire.send(welcome); err != nil {
					return err
				}
				session = id
				d.viewportAlphaSupported = viewportAlphaSupported
				wire.activate(id)
				lastValid = time.Now()
				continue
			}
			if !json.Valid(packet.raw) {
				d.notice("입력 값을 확인하세요. JSON 메시지의 형식이 잘못되었습니다.")
				continue
			}
			kind, seq, _, err := desktopEnvelope(packet.raw, session, lastSequence)
			if err != nil {
				return err
			}
			lastSequence = seq
			lastValid = time.Now()
			if kind == "hello" {
				return errors.New("이미 연결된 화면이 다시 통신 협상을 요청했습니다.")
			}
			if kind == "ping" {
				var ping struct {
					Type  string          `json:"type"`
					Nonce int64           `json:"nonce"`
					IPC   desktopMetadata `json:"ipc"`
				}
				if decodeRequired(packet.raw, &ping, "type", "nonce", "ipc") != nil || ping.Nonce <= lastNonce || ping.Nonce > desktopMaxSequence {
					return errors.New("화면의 연결 확인 번호가 잘못되었습니다.")
				}
				lastNonce = ping.Nonce
				d.send(fields{"type": "pong", "nonce": ping.Nonce})
				continue
			}
			if kind == "runtimePrepared" {
				var ack desktopInput
				if err := enginewire.Decode(packet.raw, &ack, "type visitEpoch resourceRevision ok message uiViewport ipc", "type visitEpoch resourceRevision ok ipc"); err != nil || len(ack.Message) > enginewire.MaxMessageBytes || !enginewire.ValidID(ack.VisitEpoch) || ack.ResourceRevision == 0 || ack.ResourceRevision > enginewire.ActorRegistryMaxSafeInteger {
					return errors.New("GPU 자원 준비 응답의 형식이 잘못되었습니다.")
				}
				var source map[string]json.RawMessage
				_ = json.Unmarshal(packet.raw, &source)
				if raw, exists := source["uiViewport"]; exists {
					viewport, err := enginewire.ValidateGameUIViewport(raw)
					if err != nil {
						return err
					}
					ack.UIViewport = &viewport
				}
				if err := d.runtimePrepared(ack); err != nil {
					d.failRuntimeStart("플레이 준비 실패 · " + err.Error())
				}
				continue
			}
			if kind == "runtimeFrameAccepted" {
				if err := d.receiveRuntimeFrameAccepted(packet.raw); err != nil {
					return err
				}
				continue
			}
			if kind == "runtimeUICommand" || kind == "runtimeUIViewport" {
				if err := d.receiveRuntimeUI(packet.raw, kind); err != nil {
					message := "게임 UI 입력 오류 · " + err.Error()
					if d.failSavegameRestoreRun(d.run, message) {
						continue
					}
					d.stop()
					d.state(message)
				}
				continue
			}
			var op desktopInput
			if err := validateProjectSaveCommandPacket(packet.raw, kind); err != nil {
				d.projectSaveNotice(packet.raw, err.Error())
				continue
			}
			if err := validateProjectSaveSlotsCommandPacket(packet.raw, kind); err != nil {
				if kind == "checkpointSave" {
					var request struct {
						SaveRequestID string `json:"saveRequestId"`
					}
					_ = json.Unmarshal(packet.raw, &request)
					d.savegameSlotNotice(request.SaveRequestID, err.Error())
				} else {
					d.projectSaveNotice(packet.raw, err.Error())
				}
				continue
			}
			if err := validateGameReleaseCommandPacket(packet.raw, kind); err != nil {
				d.gameReleaseNotice(packet.raw, err.Error())
				continue
			}
			if isPrefabCommand(kind) {
				if err := validatePrefabCommandPacket(packet.raw, kind); err != nil {
					d.prefabNotice(packet.raw, err.Error())
					continue
				}
			}
			if err := validateGameUICommandPacket(packet.raw, kind); err != nil {
				d.gameUINotice(packet.raw, err.Error())
				continue
			}
			if err := validateComponentTypeCommandPacket(packet.raw, kind); err != nil {
				d.componentTypeNotice(packet.raw, err.Error())
				continue
			}
			if err := json.Unmarshal(packet.raw, &op); err != nil {
				d.commandNotice(packet.raw, "입력 값을 확인하세요. 수집 목표와 제한 시간에는 정수를 입력합니다.")
				continue
			}
			if op.Type == "quit" {
				return nil
			}
			if len(d.scene) == 0 && desktopInputRequiresProject(op.Type) {
				d.commandNotice(packet.raw, "프로젝트를 준비하고 있습니다. 준비된 뒤 다시 시도하세요.")
				continue
			}
			if err := d.handle(op); err != nil {
				d.commandNotice(packet.raw, err.Error())
			}
			if op.Type == "ready" {
				readyForProject = true
			}
			if op.Type == "open" && initialOpenPath != "" && filepath.Clean(op.Path) == filepath.Clean(initialOpenPath) {
				initialOpenPath = ""
			}
			enableOpenRequests()
		}
	}
	return d.writeErr
}

func desktopInputRequiresProject(kind string) bool {
	switch kind {
	case "ready", "help", "licenses", "projectGenerationsList", "projectGenerationRestore", "projectGenerationDelete":
		return false
	default:
		return true
	}
}

func (d *desktop) send(v any) {
	if d.writeErr == nil {
		d.writeErr = d.wire.send(v)
	}
}
func (d *desktop) notice(msg string) { d.send(fields{"type": "notice", "message": msg}) }
func (d *desktop) visibleLevelID() string {
	if d.playLevel != "" {
		return d.playLevel
	}
	return d.project.ActiveLevelID
}

func (d *desktop) assetDedupState() map[string]assetDedupSummary {
	if d.assetDedupSummaries == nil || d.assetDedupRevision != d.projectRevision {
		d.assetDedupSummaries, _ = d.project.projectAssetDedupSummaries()
		d.assetDedupRevision = d.projectRevision
	}
	if d.assetDedupSummaries == nil {
		return map[string]assetDedupSummary{}
	}
	return d.assetDedupSummaries
}

func (d *desktop) state(msg string) {
	if sceneHasUnsupportedNativeShadow(d.scene) {
		const warning = "네이티브 실시간 그림자는 현재 방향광만 지원합니다. 점·스폿 광원의 그림자를 끄거나 방향광으로 바꾸세요."
		if !strings.Contains(msg, warning) {
			if msg == "" {
				msg = warning
			} else {
				msg += " · " + warning
			}
		}
	}
	transforms := displayTransforms(d.scene)
	if d.app.game != nil {
		state := fields{"type": "state", "player": true, "scene": d.scene, "transforms": transforms, "activeLevelId": d.visibleLevelID(), "projectName": d.project.Name, "playing": d.run != "" || d.wantPlay, "backend": d.app.gameBackend, "message": msg}
		state["projectFilePath"] = d.projectFilePath
		state["projectFolderPath"] = d.folderPath
		state["recentProjects"] = loadRecentProjects(d.app.dir)
		state["savegameContinueAvailable"] = d.savegameContinueAvailable
		if d.project.Identity != nil {
			state["projectSave"] = d.project.projectSaveState()
		}
		if d.saveSlotsSnapshot != nil {
			state["savegameSlotsRequestId"] = d.saveSlotsSnapshot.RequestID
			state["savegameSlotsGameId"] = d.saveSlotsSnapshot.GameID
			state["savegameSlots"] = d.saveSlotsSnapshot.Slots
			dataVersion := uint32(0)
			if d.project.Identity != nil {
				dataVersion = d.project.Identity.DataVersion
			}
			_, d.savegameContinueAvailable = latestPlayerSaveSlot(d.saveSlotsSnapshot, dataVersion)
			state["savegameContinueAvailable"] = d.savegameContinueAvailable
			if len(d.saveSlotsSnapshot.Warnings) != 0 {
				state["savegameSlotsWarnings"] = d.saveSlotsSnapshot.Warnings
			}
		}
		if d.saveSlotsReceipt != nil {
			state["savegameSlotReceipt"] = *d.saveSlotsReceipt
		}
		d.send(state)
		d.saveSlotsSnapshot = nil
		d.saveSlotsReceipt = nil
		return
	}
	compiled, views, err := d.project.resolvePrefabProject()
	if err != nil {
		d.notice("프로젝트 상태를 표시할 수 없습니다. " + err.Error())
		return
	}
	levels, usage := compiled.summary()
	componentTypes := d.project.ComponentTypes
	if componentTypes == nil {
		componentTypes = []ComponentTypeDefinition{}
	}
	state := fields{"type": "state", "scene": d.scene, "transforms": transforms, "componentCatalog": componentCatalog(), "componentTypes": componentTypes, "projectFormat": d.project.Version, "levels": levels, "activeLevelId": d.visibleLevelID(), "editLevelId": d.project.ActiveLevelID, "projectName": d.project.Name, "startLevelId": d.project.StartLevelID, "assetUsage": usage, "assetDedup": d.assetDedupState(), "projectFunctions": nonNilProjectFunctions(d.project.ProjectFunctions), "projectRevision": d.projectRevision, "projectFunctionUsage": d.project.functionUsageFromLevels(compiled.Levels), "settings": d.app.settings.public(), "backend": readDesktopGPU(d.app.dir), "canUndo": len(d.undo) > 0, "canRedo": len(d.redo) > 0, "playing": d.run != "" || d.wantPlay, "message": msg}
	state["projectFilePath"] = d.projectFilePath
	state["projectFolderPath"] = d.folderPath
	state["recentProjects"] = loadRecentProjects(d.app.dir)
	if len(d.project.AssetSources) != 0 {
		sourceIDs := make([]string, 0, len(d.project.AssetSources))
		for id := range d.project.AssetSources {
			sourceIDs = append(sourceIDs, id)
		}
		sort.Strings(sourceIDs)
		state["assetSourceIds"] = sourceIDs
	} else {
		state["assetSourceIds"] = []string{}
	}
	if generations, err := summarizeProjectGenerations(d.app.dir); err == nil {
		state["projectGenerations"] = generations
	}
	for key, value := range d.project.prefabState(d.visibleLevelID(), views) {
		state[key] = value
	}
	state["htmlExportSupported"] = d.project.checkHTMLGameRuntime() == nil && d.project.checkHTMLSavegameRuntime() == nil
	state["projectSave"] = d.project.projectSaveState()
	if d.saveReceipt != nil {
		receipt := *d.saveReceipt
		receipt.ProjectRevision = d.projectRevision
		state["projectSaveReceipt"] = receipt
	}
	if d.saveSlotsSnapshot != nil {
		state["savegameSlotsRequestId"] = d.saveSlotsSnapshot.RequestID
		state["savegameSlotsGameId"] = d.saveSlotsSnapshot.GameID
		state["savegameSlots"] = d.saveSlotsSnapshot.Slots
		if len(d.saveSlotsSnapshot.Warnings) != 0 {
			state["savegameSlotsWarnings"] = d.saveSlotsSnapshot.Warnings
		}
	}
	if d.saveSlotsReceipt != nil {
		state["savegameSlotReceipt"] = *d.saveSlotsReceipt
	}
	state["gameRelease"] = d.project.gameReleaseState()
	if d.releaseReceipt != nil {
		receipt := *d.releaseReceipt
		receipt.ProjectRevision = d.projectRevision
		state["gameReleaseReceipt"] = receipt
	}
	for key, value := range d.project.gameUIState() {
		state[key] = value
	}
	state["playSupported"] = d.project.checkGameUIRuntime() == nil &&
		d.project.checkSavegameEditorPlayRuntime(d.document, d.project.ActiveLevelID) == nil &&
		d.project.checkSavegameEditorPlayRuntime(d.document, d.project.StartLevelID) == nil
	if err := d.project.checkSavegameTemplateRuntime(); err != nil {
		state["message"] = state["message"].(string) + " · " + err.Error()
	}
	state["gameUIBindingOptions"] = d.project.gameUIBindingOptions()
	state["gameUIQuestData"] = d.project.gameUIQuestData()
	state["gameUIActionContext"] = d.project.gameUIActionContext(d.projectRevision)
	if d.uiReceipt != nil {
		receipt := *d.uiReceipt
		receipt.ProjectRevision = d.projectRevision
		state["gameUIReceipt"] = receipt
	}
	if d.prefabReceipt != nil {
		receipt := *d.prefabReceipt
		receipt.ProjectRevision = d.projectRevision
		state["prefabReceipt"] = receipt
		if receipt.Selection != "" {
			state["selection"] = receipt.Selection
		}
	}
	if d.restoreRequestID != "" {
		state["projectGenerationRestoreRequestId"] = d.restoreRequestID
		d.restoreRequestID = ""
	}
	d.send(state)
	d.saveSlotsSnapshot = nil
	d.saveSlotsReceipt = nil
}
func (d *desktop) post(r taskResult) {
	select {
	case d.results <- r:
	case <-d.ctx.Done():
	}
}
func (d *desktop) bake() {
	if d.cancelMesh != nil {
		d.cancelMesh()
	}
	ctx, cancel := context.WithCancel(d.ctx)
	d.cancelMesh = cancel
	d.geometry = nil
	d.meshFailed = false
	version := d.version
	scene, err := d.project.view(d.visibleLevelID())
	if err != nil {
		cancel()
		d.cancelMesh = nil
		d.meshFailed = true
		d.wantPlay = false
		d.notice("장면 준비 실패 · " + err.Error())
		return
	}
	library := cloneFunctions(nonNilProjectFunctions(d.project.ProjectFunctions))
	authoring := d.project.authoringContext()
	playbackScene := scene.forPlayback()
	go func() {
		var mesh meshResult
		err := d.app.job(ctx, fields{"kind": "mesh", "scene": playbackScene, "projectFunctions": library, "authoring": authoring, "viewportAlphaSupported": d.viewportAlphaSupported}, &mesh)
		if err == nil {
			err = mesh.resolveTextures(playbackScene.Assets)
		}
		if ctx.Err() == nil {
			d.post(taskResult{kind: "mesh", version: version, mesh: &mesh, err: err})
		}
	}()
}

func (d *desktop) finish(r taskResult) {
	switch r.kind {
	case "savegameSlotSave", "savegameSlotLoad":
		d.finishSavegameSlotWork(r.savegameSlotWork)
	case "runtimeUI":
		d.finishRuntimeUI(r)
	case "gameUIPreview":
		d.finishGameUIPreview(r.uiPreview)
	case "loadStarter":
		if !d.loading || r.version != d.version {
			return
		}
		d.loading = false
		if r.err != nil {
			d.notice("프로젝트 준비 실패 · " + r.err.Error())
			return
		}
		var starter Scene
		if err := json.Unmarshal(r.raw, &starter); err != nil {
			d.notice(err.Error())
			return
		}
		if err := d.prepareProject(singleLevel(starter)); err != nil {
			d.notice(err.Error())
			return
		}
		d.state("준비")
	case "exportNative":
		d.exporting = false
		if r.err != nil {
			d.notice("게임 내보내기 실패 · " + r.err.Error())
		} else {
			d.notice("네이티브 게임을 내보냈습니다. " + r.name)
		}
	case "portal":
		d.beginPortalCapture(r)
	case "portalCapture":
		d.finishPortalCapture(r)
	case "exit":
		if r.run == d.run {
			if d.failSavegameRestoreRun(r.run, r.message) {
				return
			}
			d.stop()
			d.state(r.message)
		}
	case "mesh":
		if r.version != d.version {
			return
		}
		if r.err != nil {
			d.meshFailed = true
			d.failRuntimeStart("장면 생성 실패 · " + r.err.Error())
			return
		}
		d.geometry = r.mesh
		if !d.wantRuntime() {
			if len(r.mesh.Warnings) > 0 {
				d.notice(strings.Join(r.mesh.Warnings, " "))
			}
			packet := fields{"type": "mesh", "parts": r.mesh.Parts}
			if len(r.mesh.Textures) > 0 {
				packet["textures"] = r.mesh.Textures
			}
			d.send(packet)
		}
		if d.wantPlay {
			if err := d.launchLevel(); err != nil {
				d.failRuntimeStart(err.Error())
			}
		}
	case "runtimeMesh":
		d.finishRuntimeMesh(r)
	case "new", "levelCreate", "plan", "planRefine", "obj", "assetImport", "assetReimport", "assetSourceEdit":
		if r.version != d.version {
			return
		}
		d.cancelEdit = nil
		if r.err != nil {
			message := r.err.Error()
			if r.kind == "plan" || r.kind == "planRefine" {
				if usage := aiUsageSummaryText(r.usage); usage != "" {
					message += "\n" + usage
				}
			}
			d.notice(message)
			if r.kind == "planRefine" && d.pendingPlan != nil {
				if err := d.sendPlanPreview(d.pendingPlan, nil); err != nil {
					d.notice("AI 변경안을 다시 표시하지 못했습니다: " + err.Error())
				}
			}
			return
		}
		if d.run != "" || d.wantPlay {
			d.notice("편집 모드에서 변경을 다시 적용하세요.")
			return
		}
		if (r.kind == "plan" || r.kind == "planRefine") && r.preview {
			if err := d.stagePlanPreview(r); err != nil {
				d.notice(err.Error())
				if r.kind == "planRefine" && d.pendingPlan != nil {
					if previewErr := d.sendPlanPreview(d.pendingPlan, nil); previewErr != nil {
						d.notice("기존 AI 변경안을 다시 표시하지 못했습니다: " + previewErr.Error())
					}
				}
			}
			return
		}
		var err error
		if r.kind == "levelCreate" {
			var scene Scene
			p := d.project.editable()
			if err = json.Unmarshal(r.raw, &scene); err == nil {
				err = p.create(scene, r.name)
			}
			if err == nil {
				err = d.commit(p, "새 레벨을 만들었습니다.", r.kind)
			}
		} else if r.kind == "plan" && r.projectCandidate != nil {
			err = d.commit(*r.projectCandidate, r.message, r.kind)
		} else {
			err = d.changeWithAssetSource(r.raw, r.message, r.kind, r.projectFunctions, r.assetSource, r.gameUIEdits)
		}
		if err != nil {
			d.notice(err.Error())
		} else if r.kind == "assetSourceEdit" && r.assetSource != nil {
			d.send(fields{"type": "assetSourceSaved", "assetId": r.assetSource.AssetID, "projectRevision": d.projectRevision})
		} else if r.prompt != "" {
			d.history = append(d.history, Turn{"user", r.prompt}, Turn{"assistant", r.message})
			if len(d.history) > 6 {
				d.history = append([]Turn(nil), d.history[len(d.history)-6:]...)
			}
		} else {
			d.history = nil
		}
	case "notice":
		d.notice(r.message)
	}
}

func (d *desktop) handle(op desktopInput) error {
	if d.app.game != nil {
		return d.handleGame(op)
	}
	switch op.Type {
	case "assetUsageGet":
		title, document, err := d.project.assetUsageDocument(op.AssetID)
		if err != nil {
			return err
		}
		d.send(fields{"type": "document", "title": title, "text": document})
		return nil
	case "help", "licenses":
		name, title := "native-help.ko.txt", "사용 설명서"
		if op.Type == "licenses" {
			name, title = "licenses.txt", "오픈소스 라이선스"
		}
		b, err := fs.ReadFile(d.app.files, name)
		if err != nil {
			return err
		}
		d.send(fields{"type": "document", "title": title, "text": string(b)})
		return nil
	case "ready":
		if len(d.scene) == 0 {
			if err := d.load(); err != nil {
				// A corrupt current project must still surface recoverable
				// generations to native clients before the error notice arrives.
				if generations, listErr := listProjectGenerations(d.app.dir); listErr == nil && len(generations) != 0 {
					d.send(fields{"type": "projectGenerations", "generations": generations, "currentProjectUnavailable": true})
				}
				return err
			}
			return nil
		}
		d.state("준비")
		d.restoreReadyGeometry()
		return nil
	case "projectGenerationsList":
		// An explicit recovery list only exposes verified project documents.
		// The state packet keeps a stat-only summary so normal edits do not
		// repeatedly parse up to five full project files.
		generations, err := listProjectGenerations(d.app.dir)
		if err != nil {
			return err
		}
		d.send(fields{"type": "projectGenerations", "generations": generations, "currentProjectUnavailable": len(d.scene) == 0})
		return nil
	case "projectGenerationCreate":
		if d.run != "" || d.wantPlay || d.savegameSlotBusy {
			return errors.New("현재 실행이나 저장 작업을 마친 뒤 복구 지점을 저장하세요.")
		}
		if !enginewire.ValidID(op.GenerationRequestID) {
			return errors.New("복구 지점 요청 번호를 확인하세요.")
		}
		if len(d.document) == 0 {
			return errors.New("복구할 프로젝트가 준비되지 않았습니다.")
		}
		if _, err := createProjectCheckpoint(d.app.dir, d.document, op.GenerationName, time.Now().UTC()); err != nil {
			return err
		}
		generations, err := listProjectGenerations(d.app.dir)
		if err != nil {
			return err
		}
		d.send(fields{"type": "projectGenerations", "generations": generations, "currentProjectUnavailable": false, "projectGenerationRequestId": op.GenerationRequestID})
		return nil
	case "projectGenerationDelete":
		if !enginewire.ValidID(op.GenerationRequestID) {
			return errors.New("복구 지점 요청 번호를 확인하세요.")
		}
		if op.GenerationKind != "checkpoint" {
			return errors.New("자동 저장 세대는 삭제할 수 없습니다.")
		}
		if err := deleteProjectCheckpoint(d.app.dir, op.GenerationID); err != nil {
			return err
		}
		generations, err := listProjectGenerations(d.app.dir)
		if err != nil {
			return err
		}
		d.send(fields{"type": "projectGenerations", "generations": generations, "currentProjectUnavailable": len(d.scene) == 0, "projectGenerationRequestId": op.GenerationRequestID})
		return nil
	case "projectGenerationRestore":
		if d.run != "" || d.wantPlay || d.savegameSlotBusy {
			return errors.New("현재 실행이나 저장 작업을 마친 뒤 자동 저장 세대를 복구하세요.")
		}
		return d.restoreProjectGeneration(op.GenerationID, op.GenerationRequestID, op.GenerationKind)
	case "stop":
		requestID := ""
		if d.savegameSlotBusy && d.savegameSlotType == "savegameSlotLoad" {
			requestID = d.savegameSlotRequestID
		} else if restore := d.activeSavegameRestore; restore != nil && !restore.Loaded {
			requestID = restore.RequestID
		}
		d.stop()
		d.state("편집 모드")
		if requestID != "" {
			d.savegameSlotNotice(requestID, "저장 슬롯 불러오기를 취소했습니다.")
		}
		return nil
	case "settings":
		if op.Backend == "" {
			op.Backend = readDesktopGPU(d.app.dir)
		}
		if !supportsGPUForDesktop(op.Backend) {
			return errors.New("이 플랫폼에서 사용할 수 없는 그래픽 API입니다.")
		}
		if (d.run != "" || d.wantPlay) && op.Backend != readDesktopGPU(d.app.dir) {
			return errors.New("플레이를 중지한 뒤 그래픽 API를 변경하세요.")
		}
		if _, err := d.app.settings.update(op.SettingsChange); err != nil {
			return err
		}
		if err := writeJSONFile(filepath.Join(d.app.dir, "graphics.json"), gpuSetting{op.Backend}); err != nil {
			return err
		}
		d.state("설정을 저장했습니다.")
		return nil
	case "testSettings":
		go func() {
			s, key, err := d.app.settings.forRequest()
			if err == nil {
				err = d.app.ai.test(d.ctx, s, key)
			}
			msg := "연결을 확인했습니다."
			if err != nil {
				msg = err.Error()
			}
			d.post(taskResult{kind: "notice", message: msg})
		}()
		return nil
	case "probeSettings":
		go func() {
			s, key, err := d.app.settings.forRequest()
			message := ""
			if err != nil {
				message = err.Error()
			} else if s.Provider == "local" {
				message = "로컬 명령은 생성·구조화 출력 시험이 필요하지 않습니다."
			} else {
				ctx, cancel := context.WithTimeout(d.ctx, 20*time.Second)
				usage, probeErr := d.app.ai.probeStructuredOutput(ctx, s, key)
				cancel()
				if probeErr != nil {
					message = probeErr.Error()
					if summary := aiUsageSummaryText(usage); summary != "" {
						message += "\n" + summary
					}
				} else {
					message = structuredOutputProbeMessage(usage)
				}
			}
			d.post(taskResult{kind: "notice", message: message})
		}()
		return nil
	}
	if len(d.scene) == 0 {
		return errors.New("장면을 먼저 열어 주세요.")
	}
	if d.savegameSlotBusy && op.Type != "input" && op.Type != "stop" {
		return errors.New("저장 슬롯 작업이 끝날 때까지 플레이·프로젝트 변경을 기다려 주세요.")
	}
	switch op.Type {
	case "exportNative":
		if err := d.project.checkGameUIRuntime(); err != nil {
			return err
		}
		if err := d.project.checkSavegameTemplateRuntime(); err != nil {
			return err
		}
		if op.Path == "" {
			return nil
		}
		if d.exporting {
			return errors.New("게임 내보내기가 진행 중입니다.")
		}
		d.exporting = true
		project := d.project
		d.send(fields{"type": "notice", "pending": true, "message": "네이티브 게임을 만들고 있습니다…"})
		d.exports.Add(1)
		go func() {
			defer d.exports.Done()
			err := exportNativeGame(d.ctx, project, op.Target, op.Path)
			d.post(taskResult{kind: "exportNative", name: op.Path, err: err})
		}()
		return nil
	case "save", "export":
		if op.Type == "save" {
			path := op.Path
			if strings.TrimSpace(path) == "" {
				path = ""
			}
			if path == "" {
				path = d.projectFilePath
			}
			if path == "" && d.folderPath != "" {
				return d.handle(desktopInput{Type: "saveDirectory", Path: d.folderPath})
			}
			if path == "" {
				return errors.New("아직 프로젝트 파일 경로가 없습니다. ‘다른 이름으로 저장’을 선택하세요.")
			}
			absolute, err := filepath.Abs(path)
			if err != nil {
				return err
			}
			path = filepath.Clean(absolute)
			data := d.document
			if strings.EqualFold(filepath.Ext(path), ".vibereal") {
				bundle, err := encodeProjectBundle(d.document)
				if err != nil {
					return err
				}
				data = bundle
			}
			if err := writeAtomicFile(path, data); err != nil {
				return err
			}
			d.projectFilePath = path
			d.folderPath = ""
			d.folderSnapshot = [32]byte{}
			message := "프로젝트를 저장했습니다."
			if strings.EqualFold(filepath.Ext(path), ".vibereal") {
				message = "레벨과 에셋을 분리한 휴대용 프로젝트를 저장했습니다."
			}
			_, recentErr := rememberRecentProject(d.app.dir, path, d.project.Name, false)
			d.state(message)
			if recentErr != nil {
				d.notice("프로젝트는 저장했지만 최근 항목을 기록하지 못했습니다. " + recentErr.Error())
			}
			return nil
		}
		if op.Path == "" {
			return nil
		}
		project := d.project
		if err := writeAtomicHTMLExport(op.Path, maxHTMLExportBytes, func(dst io.Writer) error {
			return d.app.exportGameToContext(context.Background(), &project, dst)
		}); err != nil {
			return err
		}
		d.notice("게임을 내보냈습니다.")
		return nil
	case "saveDirectory":
		if op.Path == "" {
			op.Path = d.folderPath
			if op.Path == "" {
				return errors.New("프로젝트 폴더 경로가 없습니다. ‘프로젝트 폴더로 저장’을 선택하세요.")
			}
		}
		absolute, err := filepath.Abs(op.Path)
		if err != nil {
			return err
		}
		var expectedSnapshot [32]byte
		if d.folderPath == filepath.Clean(absolute) {
			expectedSnapshot = d.folderSnapshot
		}
		if err := writeProjectDirectoryWithSnapshot(op.Path, d.document, expectedSnapshot); err != nil {
			return err
		}
		d.folderPath = filepath.Clean(absolute)
		d.projectFilePath = ""
		if files, err := readProjectDirectoryFiles(d.folderPath); err == nil {
			d.folderSnapshot = projectDirectoryFingerprint(files)
		} else {
			d.folderSnapshot = [32]byte{}
		}
		_, recentErr := rememberRecentProject(d.app.dir, d.folderPath, d.project.Name, true)
		d.state("레벨과 에셋을 분리한 프로젝트 폴더에 저장했습니다.")
		if recentErr != nil {
			d.notice("프로젝트 폴더는 저장했지만 최근 항목을 기록하지 못했습니다. " + recentErr.Error())
		}
		return nil
	case "duplicateProject", "archiveProject":
		if d.app.game != nil || d.run != "" || d.wantPlay {
			return errors.New("플레이를 중지한 뒤 프로젝트 복제나 보관 파일을 만드세요.")
		}
		path, err := projectArchiveTarget(op.Path, d.projectFilePath, d.folderPath)
		if err != nil {
			return err
		}
		var data []byte
		name := d.project.Name + " 보관본"
		message := "프로젝트 보관 파일을 만들었습니다."
		if op.Type == "duplicateProject" {
			data, name, err = duplicateProjectBundle(d.document)
			message = "독립 프로젝트 복제본을 만들었습니다. 원본 프로젝트는 그대로 유지됩니다."
		} else {
			data, err = archiveProjectBundle(d.document)
		}
		if err != nil {
			return err
		}
		if err := writeAtomicFile(path, data); err != nil {
			return err
		}
		_, recentErr := rememberRecentProject(d.app.dir, path, name, false)
		d.state(message)
		if recentErr != nil {
			d.notice("프로젝트 파일은 만들었지만 최근 항목을 기록하지 못했습니다. " + recentErr.Error())
		}
		return nil
	case "play", "playGame":
		id := d.project.ActiveLevelID
		if d.playOrigin != "" {
			id = d.playOrigin
		}
		if op.Type == "playGame" {
			id = d.project.StartLevelID
		}
		if err := d.startPlay(id); err != nil {
			d.stop()
			d.state("편집 모드")
			return err
		}
		return nil
	case "input":
		if op.Interact != nil && (*op.Interact < d.lastPointerInteract || *op.Interact < 0 || *op.Interact > enginewire.MaxSequence) {
			return errors.New("포인터 상호작용 입력 순서와 누계를 확인하세요.")
		}
		if op.Debugger != nil {
			if err := enginewire.ValidateDebuggerCommand(*op.Debugger); err != nil {
				return err
			}
			if op.Debugger.Sequence <= d.debuggerCommandSequence {
				return errors.New("디버거 명령 순서가 이전 명령과 겹칩니다.")
			}
			d.debuggerCommandSequence = op.Debugger.Sequence
		}
		d.receiveInput(op)
		if d.run != "" || d.wantPlay {
			return d.forwardInput()
		}
		return nil
	}
	if d.run != "" || d.wantPlay {
		return errors.New("플레이를 중지하면 장면을 편집할 수 있습니다.")
	}
	if op.Type == "assetSourceGet" {
		if op.BaseProjectRevision == "" || op.BaseProjectRevision != d.projectRevision {
			return errors.New("프로젝트가 변경되었습니다. 최신 에셋을 다시 선택하세요.")
		}
		index := d.project.assetPosition(op.AssetID)
		if index < 0 {
			return errors.New("원본을 편집할 프로젝트 에셋을 선택하세요.")
		}
		source, ok := d.project.AssetSources[op.AssetID]
		if !ok {
			return errors.New("이 에셋에는 저장된 OBJ 원본이 없습니다. OBJ 파일을 다시 가져오면 원본 편집을 사용할 수 있습니다.")
		}
		d.send(fields{"type": "assetSourceEditor", "assetId": op.AssetID, "name": d.project.Assets[index].Name, "sourceText": source, "baseProjectRevision": d.projectRevision})
		return nil
	}
	if op.Type == "assetSourceEdit" {
		if op.BaseProjectRevision == "" || op.BaseProjectRevision != d.projectRevision {
			return errors.New("프로젝트가 변경되었습니다. 초안은 유지했으니 최신 프로젝트에서 다시 적용하세요.")
		}
		if d.project.assetPosition(op.AssetID) < 0 {
			return errors.New("원본을 편집할 프로젝트 에셋을 찾을 수 없습니다.")
		}
		if _, ok := d.project.AssetSources[op.AssetID]; !ok {
			return errors.New("이 에셋에는 저장된 OBJ 원본이 없습니다.")
		}
		if len(op.SourceText) == 0 || len(op.SourceText) > maxProjectFileBytes || !utf8.ValidString(op.SourceText) || strings.ContainsRune(op.SourceText, '\x00') {
			return errors.New("OBJ 원본은 UTF-8 텍스트 1~2 MiB여야 합니다.")
		}
		if op.SourceText == d.project.AssetSources[op.AssetID] {
			d.state("OBJ 원본에 변경 사항이 없습니다.")
			d.send(fields{"type": "assetSourceSaved", "assetId": op.AssetID, "projectRevision": d.projectRevision})
			return nil
		}
		op.Type = "assetSourceEdit"
		return d.editJob(op)
	}
	if op.Type == "assetStorageFolderSet" {
		if op.BaseProjectRevision == "" || op.BaseProjectRevision != d.projectRevision {
			return errors.New("프로젝트가 변경되었습니다. 최신 에셋 목록에서 다시 시도하세요.")
		}
		return d.editObject(op)
	}
	if op.Type == "assetTagsSet" || op.Type == "assetMetadataSet" {
		if op.BaseProjectRevision == "" || op.BaseProjectRevision != d.projectRevision {
			return errors.New("프로젝트가 변경되었습니다. 최신 에셋 목록에서 다시 시도하세요.")
		}
		return d.editObject(op)
	}
	if op.Type == "assetDeduplicate" {
		if op.BaseProjectRevision == "" || op.BaseProjectRevision != d.projectRevision {
			return errors.New("프로젝트가 변경되었습니다. 최신 에셋 목록에서 다시 선택하세요.")
		}
		candidate := d.project.editable()
		message, err := candidate.deduplicateProjectAssets(op.AssetID)
		if err != nil {
			return err
		}
		return d.commit(candidate, message, op.Type)
	}
	if op.Type == "assetReplaceAndDelete" {
		if d.run != "" || d.wantPlay {
			return errors.New("편집 모드에서 프로젝트 에셋을 정리하세요.")
		}
		if op.BaseProjectRevision == "" || op.BaseProjectRevision != d.projectRevision {
			return errors.New("프로젝트가 변경되었습니다. 최신 에셋 목록에서 다시 선택하세요.")
		}
		candidate := d.project.editable()
		message, err := candidate.replaceAndDeleteProjectAsset(op.AssetID, op.ReplacementAssetID)
		if err != nil {
			return err
		}
		return d.commit(candidate, message, op.Type)
	}
	if isPrefabCommand(op.Type) {
		return d.handlePrefab(op)
	}
	if isGameUIAuthoringCommand(op.Type) {
		return d.handleGameUIAuthoring(op)
	}
	if isGameReleaseCommand(op.Type) {
		return d.setGameRelease(op)
	}
	if isProjectSaveCommand(op.Type) {
		return d.setProjectSave(op)
	}
	if op.Type == "savegameSlots" {
		if !enginewire.ValidID(op.SaveRequestID) {
			return errors.New("저장 슬롯 조회 번호가 잘못되었습니다.")
		}
		snapshot, err := inspectProjectSaveSlots(d.ctx, d.project, op.SaveRequestID)
		if err != nil {
			return err
		}
		d.saveSlotsSnapshot = &snapshot
		d.state("저장 슬롯 정보를 확인했습니다.")
		return nil
	}
	if op.Type == "savegameSlotRecover" || op.Type == "savegameSlotDelete" {
		snapshot, receipt, err := mutateProjectSaveSlot(d.ctx, d.project, op)
		if err != nil {
			return err
		}
		d.saveSlotsSnapshot = &snapshot
		d.saveSlotsReceipt = &receipt
		message := "저장 슬롯 복구를 완료했습니다."
		if op.Type == "savegameSlotDelete" {
			message = "저장 슬롯 삭제를 완료했습니다."
		}
		if len(receipt.Warnings) != 0 || len(snapshot.Warnings) != 0 {
			message += " 저장소 상태에서 확인이 필요한 경고가 있습니다."
		}
		d.state(message)
		return nil
	}
	if op.Type == "savegameSlotSave" {
		return d.beginSavegameSlotSave(op)
	}
	if op.Type == "savegameSlotLoad" {
		return d.beginSavegameSlotLoad(op)
	}
	switch op.Type {
	case "componentTypesSet":
		return d.setComponentTypes(op)
	case "componentsSet":
		return d.setComponents(op)
	case "gameUISet":
		return d.setGameUI(op)
	case "gameUIPreview":
		return d.previewGameUI(op)
	case "undo":
		if len(d.undo) > 0 {
			return d.change(d.undo[len(d.undo)-1], "실행 취소", "undo")
		}
		return nil
	case "applyPlan":
		return d.applyPlanPreview(op)
	case "discardPlan":
		return d.discardPlanPreview(op)
	case "refinePlanReady":
		return d.armPlanRefinement(op)
	case "redo":
		if len(d.redo) > 0 {
			return d.change(d.redo[len(d.redo)-1], "다시 실행", "redo")
		}
		return nil
	case "open":
		absolute, err := filepath.Abs(op.Path)
		if err != nil {
			return err
		}
		data, err := readSizedFile(op.Path, projectBundleMaxBytes)
		if err != nil {
			return err
		}
		raw, repaired, err := decodeProjectBundleWithRepair(data, d.rebuildProjectOBJ)
		if err != nil {
			return err
		}
		if err := d.change(raw, projectOpenedMessage("프로젝트", repaired), "open"); err != nil {
			return err
		}
		d.projectFilePath = filepath.Clean(absolute)
		_, recentErr := rememberRecentProject(d.app.dir, d.projectFilePath, d.project.Name, false)
		d.state(projectOpenedMessage("프로젝트", repaired))
		if recentErr != nil {
			d.notice("프로젝트는 열었지만 최근 항목을 기록하지 못했습니다. " + recentErr.Error())
		}
		return nil
	case "openDirectory":
		files, err := readProjectDirectoryFiles(op.Path)
		if err != nil {
			return err
		}
		raw, repaired, err := decodeProjectBundleFilesWithRepair(files, d.rebuildProjectOBJ)
		if err != nil {
			return err
		}
		absolute, err := filepath.Abs(op.Path)
		if err != nil {
			return err
		}
		if err := d.change(raw, projectOpenedMessage("프로젝트 폴더", repaired), "open"); err != nil {
			return err
		}
		d.folderPath = filepath.Clean(absolute)
		d.projectFilePath = ""
		d.folderSnapshot = projectDirectoryFingerprint(files)
		_, recentErr := rememberRecentProject(d.app.dir, d.folderPath, d.project.Name, true)
		d.state(projectOpenedMessage("프로젝트 폴더", repaired))
		if recentErr != nil {
			d.notice("프로젝트 폴더는 열었지만 최근 항목을 기록하지 못했습니다. " + recentErr.Error())
		}
		return nil
	case "levelSelect", "levelDuplicate", "levelRename", "levelStart", "levelDelete", "projectRename", "portalSet", "portalClear":
		return d.changeLevel(op)
	case "plan":
		if d.pendingPlan != nil {
			if !d.planRefineReady {
				return errors.New("AI 미리보기에서 ‘추가 요청’을 선택한 뒤 다음 지시를 입력하세요.")
			}
			if strings.TrimSpace(op.Prompt) == "" || len([]rune(op.Prompt)) > 4000 {
				return errors.New("추가 요청을 1~4,000자로 입력하세요.")
			}
			if d.pendingPlan.BaseProjectRevision != d.projectRevision {
				d.pendingPlan = nil
				d.planRefineReady = false
				return errors.New("프로젝트가 변경되어 대기 중인 AI 변경안을 폐기했습니다.")
			}
			if d.pendingPlan.RequestCount >= maxAIPlanBatchRequests {
				d.planRefineReady = false
				return errors.New("한 묶음에는 AI 요청을 최대 6개까지 넣을 수 있습니다.")
			}
			d.planRefineReady = false
			op.Type = "planRefine"
			if err := d.editJob(op); err != nil {
				d.planRefineReady = true
				return err
			}
			return nil
		}
		intent, matched, err := d.project.prefabCommand(op.Prompt, op.Selection)
		if err != nil {
			return err
		}
		if matched {
			intent["projectRevision"] = d.projectRevision
			d.send(intent)
			return nil
		}
		cmd, matched, err := d.project.levelCommand(op.Prompt, op.Selection)
		if err != nil {
			return err
		}
		if !matched {
			return d.editJob(op)
		}
		if cmd.Type == "levelCreate" {
			return d.editJob(cmd)
		}
		return d.changeLevel(cmd)
	case "new", "levelCreate", "obj", "assetImport", "assetReimport":
		return d.editJob(op)
	case "update", "project", "add", "delete", "resetModel", "assetPlace", "assetRename", "assetDelete", "assetBaseColorSet", "assetPBRTextureMapsSet", "assetStorageFolderSet", "assetTagsSet", "assetMetadataSet", "logicSet", "convertPlayer", "convertActor":
		return d.editObject(op)
	default:
		return errors.New("지원하지 않는 편집기 작업입니다.")
	}
}

const maxProjectFileBytes = 2 << 20
const maxGameFileBytes = 32 << 20

func readAsset(path string) ([]byte, error) { return readSizedFile(path, maxGameFileBytes) }
func readSizedFile(path string, maximum int) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, int64(maximum)+1))
	if err == nil && len(b) > maximum {
		return nil, fmt.Errorf("파일은 %d MiB 이하여야 합니다.", maximum>>20)
	}
	return b, err
}
