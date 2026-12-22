package studioapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"io/fs"
	"net/http"
	"os"
	"strings"
	"sync"

	"vibereal.studio/editor/internal/gamerelease"
)

type htmlRuntimeLevel struct {
	Behavior   json.RawMessage    `json:"behavior"`
	Prototypes []runtimePrototype `json:"prototypes"`
	AssetIDs   []string           `json:"assetIds"`
}

type htmlJSONFieldWriter func(context.Context, io.Writer) error

// stageHTMLJSONValueToFile releases a large JSON source value before the
// rest of the export builds its project payload. The encoded bytes live only
// long enough to write the bounded catalog to disk; the returned file writer
// streams that catalog into the final HTML later.
func stageHTMLJSONValueToFile(ctx context.Context, pattern string, value *any) (*os.File, string, error) {
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	file, err := os.CreateTemp("", pattern)
	if err != nil {
		return nil, "", err
	}
	path := file.Name()
	remove := func() {
		_ = file.Close()
		_ = os.Remove(path)
	}
	var source any
	if value != nil {
		source, *value = *value, nil
	}
	encoded, err := json.Marshal(source)
	source = nil
	if err != nil {
		remove()
		return nil, "", err
	}
	if err := ctx.Err(); err != nil {
		encoded = nil
		remove()
		return nil, "", err
	}
	writer := htmlExportContextWriter{ctx: ctx, dst: file}
	_, err = writer.Write(encoded)
	encoded = nil
	if err != nil {
		remove()
		return nil, "", err
	}
	return file, path, nil
}

// Browser Studio HTML export reservations use a 32x estimate calibrated from
// the full dynamic actor, savegame checkpoint, and authored UI fixture. The
// 1 GiB aggregate is per Studio server instance and is not a hard process RSS
// limit.
const (
	maxHTMLExportBytes                        = 256 << 20
	htmlExportMemoryBytesPerInputByte         = 32
	minHTMLExportMemoryReservationBytes       = 8 << 20
	maxAggregateHTMLExportMemoryBytes   int64 = 1 << 30
)

var (
	errHTMLExportTooLarge       = errors.New("생성된 HTML 게임이 256 MiB 한도를 초과했습니다. 프로젝트 에셋을 줄여 다시 시도하세요.")
	errHTMLExportMemoryReserved = errors.New("동시에 내보내는 HTML 프로젝트가 메모리 예약 한도에 도달했습니다. 진행 중인 작업이 끝난 뒤 다시 시도하세요.")
)

func (a *studio) exportRoute(w http.ResponseWriter, r *http.Request) {
	a.exportRouteWithOutputLimit(w, r, maxHTMLExportBytes)
}

func (a *studio) exportRouteWithOutputLimit(w http.ResponseWriter, r *http.Request, outputLimit int64) {
	ctx, done, release, ok := a.admitHTTPJobWithPayloadLimit(w, r, maxGameFileBytes)
	if !ok {
		return
	}
	reservationSize := int64(maxGameFileBytes)
	if r.ContentLength >= 0 {
		reservationSize = r.ContentLength
	}
	reservedBytes := htmlExportMemoryReservationBytes(reservationSize)
	releaseHTMLMemory, reserved := a.reserveHTMLExportMemory(reservedBytes)
	if !reserved {
		done()
		release()
		w.Header().Set("Retry-After", "1")
		failure(w, http.StatusTooManyRequests, errHTMLExportMemoryReserved)
		return
	}
	defer done()
	defer release()
	defer releaseHTMLMemory()

	var raw json.RawMessage
	if !readSizedBody(w, r, &raw, maxGameFileBytes) {
		return
	}
	if ctx.Err() != nil {
		return
	}
	p, err := parseProject(raw)
	raw = nil
	if ctx.Err() != nil {
		return
	}
	if err != nil {
		failure(w, http.StatusBadRequest, err)
		return
	}
	temporary, err := os.CreateTemp("", "vibereal-html-export-*.html")
	if err != nil {
		failure(w, http.StatusInternalServerError, errors.New("임시 HTML 내보내기 파일을 만들지 못했습니다."))
		return
	}
	temporaryPath := temporary.Name()
	defer func() {
		_ = temporary.Close()
		_ = os.Remove(temporaryPath)
	}()
	limited := htmlExportLimitWriter{dst: temporary, remaining: outputLimit}
	err = a.exportGameToContext(ctx, &p, &limited)
	if err != nil {
		if ctx.Err() != nil {
			return
		}
		if errors.Is(err, errHTMLExportTooLarge) {
			failure(w, http.StatusRequestEntityTooLarge, errHTMLExportTooLarge)
			return
		}
		failure(w, http.StatusInternalServerError, errors.New("게임 리소스를 읽지 못했습니다."))
		return
	}
	if ctx.Err() != nil {
		return
	}
	if _, err := temporary.Seek(0, io.SeekStart); err != nil {
		failure(w, http.StatusInternalServerError, errors.New("임시 HTML 내보내기 파일을 읽지 못했습니다."))
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="game.html"`)
	_ = writeHTMLExportFile(ctx, w, temporary)
}

func htmlExportMemoryReservationBytes(inputBytes int64) int64 {
	if inputBytes < 0 {
		inputBytes = maxGameFileBytes
	}
	reservation := inputBytes * htmlExportMemoryBytesPerInputByte
	if reservation < minHTMLExportMemoryReservationBytes {
		return minHTMLExportMemoryReservationBytes
	}
	return reservation
}

func (a *studio) reserveHTMLExportMemory(bytes int64) (func(), bool) {
	if bytes <= 0 || bytes > maxAggregateHTMLExportMemoryBytes {
		return nil, false
	}
	a.htmlExportMu.Lock()
	if bytes > maxAggregateHTMLExportMemoryBytes-a.htmlExportBytes {
		a.htmlExportMu.Unlock()
		return nil, false
	}
	a.htmlExportBytes += bytes
	a.htmlExportMu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			a.htmlExportMu.Lock()
			a.htmlExportBytes -= bytes
			a.htmlExportMu.Unlock()
		})
	}, true
}

func writeHTMLExportFile(ctx context.Context, dst io.Writer, src io.Reader) error {
	writer := htmlExportContextWriter{ctx: ctx, dst: dst}
	buffer := make([]byte, htmlExportWriteChunkBytes)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		count, err := src.Read(buffer)
		if count > 0 {
			if _, writeErr := writer.Write(buffer[:count]); writeErr != nil {
				return writeErr
			}
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

type htmlExportLimitWriter struct {
	dst       io.Writer
	remaining int64
}

func (w *htmlExportLimitWriter) Write(data []byte) (int, error) {
	if int64(len(data)) > w.remaining {
		return 0, errHTMLExportTooLarge
	}
	written, err := w.dst.Write(data)
	w.remaining -= int64(written)
	return written, err
}

func writeAtomicHTMLExport(path string, outputLimit int64, write func(io.Writer) error) error {
	return writeAtomicFileFromWriter(path, func(dst io.Writer) error {
		limited := htmlExportLimitWriter{dst: dst, remaining: outputLimit}
		return write(&limited)
	})
}

func (a *studio) exportGame(p GameProject) (string, error) {
	return a.exportGameContext(context.Background(), &p)
}

func (a *studio) exportGameContext(ctx context.Context, p *GameProject) (string, error) {
	var output strings.Builder
	if err := a.exportGameToContext(ctx, p, &output); err != nil {
		return "", err
	}
	return output.String(), nil
}

func (a *studio) exportGameToContext(ctx context.Context, p *GameProject, dst io.Writer) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := p.checkHTMLGameRuntime(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := p.checkHTMLSavegameRuntime(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if p.Version >= 3 || !gamerelease.IsDefault(p.Release) {
		return a.gameProjectHTMLToContext(ctx, p, dst)
	}
	scene, err := p.view(p.ActiveLevelID)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	*p = GameProject{}
	return a.gameHTMLToContext(ctx, &scene, dst)
}

func (a *studio) gameHTML(s Scene) (string, error) {
	return a.gameHTMLContext(context.Background(), &s)
}

func (a *studio) gameHTMLContext(ctx context.Context, s *Scene) (string, error) {
	var output strings.Builder
	if err := a.gameHTMLToContext(ctx, s, &output); err != nil {
		return "", err
	}
	return output.String(), nil
}

func (a *studio) gameHTMLToContext(ctx context.Context, s *Scene, dst io.Writer) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.Version >= 12 || s.Logic != nil && s.Logic.Version >= 7 {
		return errors.New("장면 12는 HTML 출력에서 지원하지 않습니다. 네이티브 게임 내보내기를 사용하세요.")
	}
	name := s.Name
	var payload any = s.forPlayback()
	*s = Scene{}
	if err := ctx.Err(); err != nil {
		return err
	}
	var gameUI any
	return a.playerHTMLWithGameUIToContext(ctx, name, &payload, nil, &gameUI, dst)
}

func (a *studio) gameProjectHTML(p GameProject) (string, error) {
	return a.gameProjectHTMLContext(context.Background(), &p)
}

func (a *studio) gameProjectHTMLContext(ctx context.Context, p *GameProject) (string, error) {
	var output strings.Builder
	if err := a.gameProjectHTMLToContext(ctx, p, &output); err != nil {
		return "", err
	}
	return output.String(), nil
}

func (a *studio) gameProjectHTMLToContext(ctx context.Context, p *GameProject, dst io.Writer) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := p.checkHTMLGameRuntime(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := p.checkHTMLSavegameRuntime(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	p.promoteReleaseVersion()
	actorReferencesEnabled, err := p.htmlUsesActorReferences()
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := p.validate(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	release := gamerelease.Effective(p.Release, p.Name)
	if err := gamerelease.Validate(&release); err != nil {
		return fmt.Errorf("게임 배포 설정을 확인하세요. 프로젝트 이름을 그대로 사용할 수 없다면 별도 출시 이름을 입력하세요. %w", err)
	}
	authoredProject := *p
	compiled, prefabViews, err := p.resolvePrefabProject()
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	*p = compiled
	compiled = GameProject{}
	usesDynamicActors, err := authoredProject.htmlUsesDynamicActorActions()
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	used := make(map[string]bool)
	for _, level := range p.Levels {
		if err := ctx.Err(); err != nil {
			return err
		}
		usedInLevel(used, level.Scene)
	}
	usedInGameUI(used, p.UI)
	var runtimeLevelsFile *os.File
	var runtimeLevelsFilePath string
	var savegameBasisFile *os.File
	var savegameBasisFilePath string
	var gameUIFile *os.File
	var gameUIFilePath string
	defer func() {
		if runtimeLevelsFile != nil {
			_ = runtimeLevelsFile.Close()
		}
		if runtimeLevelsFilePath != "" {
			_ = os.Remove(runtimeLevelsFilePath)
		}
		if savegameBasisFile != nil {
			_ = savegameBasisFile.Close()
		}
		if savegameBasisFilePath != "" {
			_ = os.Remove(savegameBasisFilePath)
		}
		if gameUIFile != nil {
			_ = gameUIFile.Close()
		}
		if gameUIFilePath != "" {
			_ = os.Remove(gameUIFilePath)
		}
	}()
	if authoredProject.Identity != nil && authoredProject.Identity.SaveEnabled {
		if err := ctx.Err(); err != nil {
			return err
		}
		raw, err := json.Marshal(authoredProject)
		if err != nil {
			return fmt.Errorf("HTML 저장 원본을 준비할 수 없습니다: %w", err)
		}
		levelIDs := make([]string, 0, len(authoredProject.Levels))
		for _, level := range authoredProject.Levels {
			levelIDs = append(levelIDs, level.ID)
		}
		if len(levelIDs) == 0 {
			levelIDs = append(levelIDs, "main")
		}
		basis, err := compileSavegameWorldBasisInputs(raw, levelIDs)
		raw = nil
		if err != nil && !errors.Is(err, errSavegameRuntimeOriginsUnsupported) {
			return fmt.Errorf("HTML 저장 체크포인트 기준 자료를 만들 수 없습니다: %w", err)
		}
		if basis != nil {
			var value any = basis
			basis = nil
			savegameBasisFile, savegameBasisFilePath, err = stageHTMLJSONValueToFile(ctx, "vibereal-savegame-basis-*.json", &value)
			if err != nil {
				return fmt.Errorf("HTML 저장 체크포인트 기준 자료를 보관할 수 없습니다: %w", err)
			}
		}
	}
	if usesDynamicActors || savegameBasisFile != nil {
		file, err := os.CreateTemp("", "vibereal-runtime-levels-*.json")
		if err != nil {
			return errors.New("임시 HTML 실행 데이터를 만들지 못했습니다.")
		}
		runtimeLevelsFile, runtimeLevelsFilePath = file, file.Name()
		limited := htmlExportLimitWriter{dst: runtimeLevelsFile, remaining: maxHTMLExportBytes}
		count, err := writeHTMLRuntimeLevelsJSONWithCheckpointDefaults(ctx, &limited, authoredProject, prefabViews, used, savegameBasisFile != nil)
		if err != nil {
			return err
		}
		if count == 0 {
			_ = runtimeLevelsFile.Close()
			_ = os.Remove(runtimeLevelsFilePath)
			runtimeLevelsFile = nil
			runtimeLevelsFilePath = ""
		}
	}
	authoredCameraMode := authoredProject.DefaultCameraMode
	authoredProject = GameProject{}
	prefabViews = nil
	authoringVersion := p.Version
	runtimeVersion, err := htmlRuntimeProjectVersion(*p)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	p.Version = runtimeVersion
	p.Assets = referencedAssets(p.Assets, used)
	used = nil
	clearProjectAssetBundleFolders(p)
	clearProjectAssetAuthoringMetadata(p)
	if err := ctx.Err(); err != nil {
		return err
	}
	// Original OBJ files are authoring data and are never part of a game build.
	p.AssetSources = nil
	// File format 14 is an authoring envelope, not a browser runtime format.
	// Keep branding out of the simulation data and retain the compiled core.
	p.Name, p.Release = release.Title, nil
	var gameUI any
	if p.UI != nil {
		imageSizes, err := gameUIImageMetadata(p.UI)
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		gameUI = struct {
			UI         *GameUI                    `json:"ui"`
			ImageSizes map[string]gameUIImageInfo `json:"imageSizes"`
		}{UI: p.UI, ImageSizes: imageSizes}
		p.UI = nil
		gameUIFile, gameUIFilePath, err = stageHTMLJSONValueToFile(ctx, "vibereal-game-ui-*.json", &gameUI)
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		// The validated UI catalog now lives in a temporary JSON file instead of
		// overlapping its source graph with the marshaled project core.
	}
	p.DefaultCameraMode = ""
	core, err := p.marshalHTMLRuntimeCore()
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	fields := make(map[string]htmlJSONFieldWriter, 6)
	if authoringVersion >= gameComponentTypesVersion && authoringVersion <= gameProjectFormatVersion {
		// The core payload runs as format 13, but its scenes may contain the
		// built-in gameplay components and WAV actions introduced in later
		// authoring formats. Carry only their validation capability across the
		// downgrade; the simulation worker continues to receive format 13.
		validationVersion := gameComponentTypesVersion
		if authoringVersion >= gameProjectHingeVersion {
			validationVersion = gameProjectHingeVersion
		} else if authoringVersion >= gameProjectRootMotionVersion {
			validationVersion = gameProjectRootMotionVersion
		} else if authoringVersion >= gameProjectUpperBodyLayersVersion {
			validationVersion = gameProjectUpperBodyLayersVersion
		} else if authoringVersion >= gameProjectAnimationEventsVersion {
			validationVersion = gameProjectAnimationEventsVersion
		} else if authoringVersion >= gameProjectAnimationControllerVersion {
			validationVersion = gameProjectAnimationControllerVersion
		} else if authoringVersion >= gameProjectSkeletalAnimationVersion {
			validationVersion = gameProjectSkeletalAnimationVersion
		} else if authoringVersion >= gameProjectAuthoredLightsVersion {
			validationVersion = gameProjectAuthoredLightsVersion
		}
		fields["authoringProjectVersion"] = htmlJSONLiteralWriter(fmt.Sprint(validationVersion))
	}
	if p.Identity != nil {
		identity := any(p.Identity)
		fields["identity"] = htmlJSONValueWriter(&identity)
	}
	if actorReferencesEnabled {
		fields["actorReferencesEnabled"] = htmlJSONLiteralWriter("true")
	}
	if runtimeLevelsFile != nil {
		fields["runtimeLevels"] = htmlJSONRuntimeLevelsFileWriter(runtimeLevelsFile)
	}
	if savegameBasisFile != nil {
		fields["savegameBasis"] = htmlJSONStagedFileWriter(savegameBasisFile, "HTML 저장 체크포인트 기준 자료 임시 파일")
	}
	if authoredCameraMode != "" {
		cameraMode := any(authoredCameraMode)
		fields["defaultPlayerCameraMode"] = htmlJSONValueWriter(&cameraMode)
	}
	name, icon := p.Name, release.Icon
	*p = GameProject{}
	templateText, err := a.readPlayerHTMLTemplate(ctx)
	if err != nil {
		return err
	}
	dataWriter := func(ctx context.Context, dst io.Writer) error {
		defer func() {
			core = nil
			fields = nil
		}()
		return writeHTMLProjectJSONToContext(ctx, dst, core, fields)
	}
	uiWriter := htmlJSONLiteralWriter("null")
	if gameUIFile != nil {
		uiWriter = htmlJSONStagedFileWriter(gameUIFile, "HTML 게임 UI 임시 파일")
	}
	return a.playerHTMLWithGameUIWritersToContext(ctx, name, templateText, dataWriter, uiWriter, icon, dst)
}

func (a *studio) playerHTML(name string, payload any) (string, error) {
	return a.playerHTMLWithIcon(name, payload, nil)
}

func (a *studio) playerHTMLWithIcon(name string, payload any, icon *gamerelease.Icon) (string, error) {
	return a.playerHTMLWithGameUI(name, payload, icon, nil)
}

func (a *studio) playerHTMLWithGameUI(name string, payload any, icon *gamerelease.Icon, gameUI any) (string, error) {
	return a.playerHTMLWithGameUIContext(context.Background(), name, payload, icon, gameUI)
}

func (a *studio) playerHTMLWithGameUIContext(ctx context.Context, name string, payload any, icon *gamerelease.Icon, gameUI any) (string, error) {
	var output strings.Builder
	payloadValue, gameUIValue := payload, gameUI
	payload, gameUI = nil, nil
	if err := a.playerHTMLWithGameUIToContext(ctx, name, &payloadValue, icon, &gameUIValue, &output); err != nil {
		return "", err
	}
	return output.String(), nil
}

func (a *studio) playerHTMLWithGameUIToContext(ctx context.Context, name string, payload *any, icon *gamerelease.Icon, gameUI *any, dst io.Writer) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	templateText, err := a.readPlayerHTMLTemplate(ctx)
	if err != nil {
		return err
	}
	payloadValue, gameUIValue := *payload, *gameUI
	*payload = nil
	*gameUI = nil
	dataWriter := htmlJSONValueWriter(&payloadValue)
	uiWriter := htmlJSONValueWriter(&gameUIValue)
	return a.playerHTMLWithGameUIWritersToContext(ctx, name, templateText, dataWriter, uiWriter, icon, dst)
}

func (a *studio) readPlayerHTMLTemplate(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	tmpl, err := fs.ReadFile(a.files, "player.tmpl")
	if err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	templateText := string(tmpl)
	tmpl = nil
	return templateText, nil
}

func (a *studio) playerHTMLWithGameUIWritersToContext(ctx context.Context, name, templateText string, dataWriter, uiWriter htmlJSONFieldWriter, icon *gamerelease.Icon, dst io.Writer) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	favicon := ""
	if icon != nil {
		// The release profile was validated before this point. Escape the
		// attribute as well so this rendering boundary never emits markup.
		favicon = `<link rel="icon" type="image/png" href="data:image/png;base64,` + html.EscapeString(icon.PNG) + `">`
	}
	tokens := []htmlTokenReplacement{
		{token: "@@NAME@@", value: html.EscapeString(name)},
		{token: "@@DATA@@", write: dataWriter},
		{token: "@@GAME_UI@@", write: uiWriter},
		{token: "@@GAME_ICON@@", value: favicon},
	}
	for _, pair := range [][2]string{
		{"@@GAME_UI_LAYOUT@@", "game-ui/layout.js"}, {"@@GAME_UI_RUNTIME@@", "game-ui/runtime.js"},
		{"@@GAME_UI_LAYOUT_PLAYER@@", "game-ui/layout.js"},
		{"@@GAME_UI_PLAYER@@", "game-ui/player.js"},
		{"@@RUNTIME_AUDIO@@", "runtime/audio.js"},
		{"@@HTML_PROGRESS@@", "runtime/html-progress.js"},
		{"@@HTML_SAVEGAME@@", "runtime/html-savegame.js"},
		{"@@TRANSFORMS@@", "scene/transforms.js"}, {"@@VALUE_TYPES@@", "scene/value_types.js"},
		{"@@COMPONENTS@@", "scene/components.js"}, {"@@AUDIO_ASSETS@@", "scene/audio_assets.js"}, {"@@BEHAVIOR@@", "runtime/behavior.js"},
		{"@@ACTORS@@", "runtime/actors.js"}, {"@@SIMULATION_LIFECYCLE@@", "runtime/simulation_lifecycle.js"},
		{"@@CHECKPOINT_CODEC@@", "runtime/checkpoint_codec.js"},
		{"@@CHECKPOINT_IDENTITY@@", "runtime/checkpoint_identity.js"},
		{"@@CHECKPOINT_BUNDLE@@", "runtime/checkpoint_bundle.js"},
		{"@@RUNTIME_PROGRAMS@@", "scene/runtime_programs.js"},
		{"@@PLAYER_CONTROLS@@", "player-controls.js"},
		{"@@THREE@@", "vendor/three.min.js"}, {"@@GLTF_LOADER@@", "vendor/gltf-loader.min.js"}, {"@@ENGINE@@", "engine.js"}, {"@@CANNON@@", "vendor/cannon.min.js"}, {"@@PHYSICS@@", "physics.js"},
		{"@@SIMULATION@@", "runtime/simulation.js"}, {"@@RUNTIME_CLIENT@@", "runtime/client.js"}, {"@@RUNTIME_WORKER@@", "runtime/worker.js"},
		{"@@SCENE_FORMAT@@", "scene/format.js"}, {"@@LEVELS@@", "runtime/levels.js"}, {"@@RENDER_ART@@", "render/art.js"},
	} {
		tokens = append(tokens, htmlTokenReplacement{token: pair[0], path: pair[1]})
	}
	var notices []string
	for _, n := range []string{"vendor/three-LICENSE.txt", "vendor/three-addons-NOTICE.txt", "vendor/cannon-LICENSE.txt"} {
		if err := ctx.Err(); err != nil {
			return err
		}
		content, err := fs.ReadFile(a.files, n)
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		notices = append(notices, string(content))
	}
	tokens = append(tokens, htmlTokenReplacement{token: "@@LICENSE@@", value: html.EscapeString(strings.Join(notices, "\n\n"))})
	return replaceHTMLTokenSourcesToContext(ctx, templateText, tokens, a.files, dst)
}

const htmlExportWriteChunkBytes = 64 << 10

type htmlTokenReplacement struct {
	token   string
	value   string
	path    string
	content []byte
	write   htmlJSONFieldWriter
}

type htmlExportContextWriter struct {
	ctx context.Context
	dst io.Writer
}

func (w htmlExportContextWriter) Write(value []byte) (int, error) {
	total := 0
	for len(value) > 0 {
		if err := w.ctx.Err(); err != nil {
			return total, err
		}
		size := min(len(value), htmlExportWriteChunkBytes)
		written, err := w.dst.Write(value[:size])
		total += written
		value = value[written:]
		if err != nil {
			return total, err
		}
		if written != size {
			return total, io.ErrShortWrite
		}
	}
	return total, nil
}

func (w htmlExportContextWriter) WriteString(value string) (int, error) {
	total := 0
	for len(value) > 0 {
		if err := w.ctx.Err(); err != nil {
			return total, err
		}
		size := min(len(value), htmlExportWriteChunkBytes)
		var written int
		var err error
		if output, ok := w.dst.(io.StringWriter); ok {
			written, err = output.WriteString(value[:size])
		} else {
			written, err = w.dst.Write([]byte(value[:size]))
		}
		total += written
		value = value[written:]
		if err != nil {
			return total, err
		}
		if written != size {
			return total, io.ErrShortWrite
		}
	}
	return total, nil
}

func replaceHTMLTokensContext(ctx context.Context, template string, tokens []string) (string, error) {
	var output strings.Builder
	if err := replaceHTMLTokensToContext(ctx, template, tokens, &output); err != nil {
		return "", err
	}
	return output.String(), nil
}

func replaceHTMLTokensToContext(ctx context.Context, template string, tokens []string, dst io.Writer) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	writer := htmlExportContextWriter{ctx: ctx, dst: dst}
	if _, err := strings.NewReplacer(tokens...).WriteString(writer, template); err != nil {
		return err
	}
	return ctx.Err()
}

func replaceHTMLTokenSourcesToContext(ctx context.Context, template string, replacements []htmlTokenReplacement, files fs.FS, dst io.Writer) error {
	writer := htmlExportContextWriter{ctx: ctx, dst: dst}
	for _, replacement := range replacements {
		if replacement.token == "" {
			return errors.New("HTML 템플릿 토큰이 비어 있습니다.")
		}
	}
	defer func() {
		for index := range replacements {
			replacements[index].content = nil
			replacements[index].write = nil
		}
	}()
	remainingContentTokens := make([]int, len(replacements))
	remainingWriteTokens := make([]int, len(replacements))
	cachedWriteContents := make([][]byte, len(replacements))
	for index, replacement := range replacements {
		if replacement.content != nil {
			remainingContentTokens[index] = strings.Count(template, replacement.token)
			if remainingContentTokens[index] == 0 {
				replacements[index].content = nil
			}
		}
		if replacement.write != nil {
			remainingWriteTokens[index] = strings.Count(template, replacement.token)
			if remainingWriteTokens[index] == 0 {
				replacements[index].write = nil
			}
		}
	}
	defer func() {
		for index := range cachedWriteContents {
			cachedWriteContents[index] = nil
		}
	}()
	position := 0
	for position < len(template) {
		if err := ctx.Err(); err != nil {
			return err
		}
		next, replacementIndex := -1, -1
		for index, replacement := range replacements {
			if offset := strings.Index(template[position:], replacement.token); offset >= 0 && (next < 0 || offset < next) {
				next, replacementIndex = offset, index
			}
		}
		if next < 0 {
			if _, err := writer.WriteString(template[position:]); err != nil {
				return err
			}
			return ctx.Err()
		}
		match := position + next
		if match > position {
			if _, err := writer.WriteString(template[position:match]); err != nil {
				return err
			}
		}
		replacement := replacements[replacementIndex]
		if replacement.path != "" {
			if err := writeHTMLRuntimeResource(ctx, writer, files, replacement.path); err != nil {
				return err
			}
		} else if replacement.write != nil {
			if remainingWriteTokens[replacementIndex] > 1 || cachedWriteContents[replacementIndex] != nil {
				if cachedWriteContents[replacementIndex] == nil {
					var cache bytes.Buffer
					cacheWriter := htmlExportContextWriter{ctx: ctx, dst: &cache}
					if err := replacement.write(ctx, cacheWriter); err != nil {
						return err
					}
					cachedWriteContents[replacementIndex] = cache.Bytes()
				}
				if _, err := writer.Write(cachedWriteContents[replacementIndex]); err != nil {
					return err
				}
			} else if err := replacement.write(ctx, writer); err != nil {
				return err
			}
			remainingWriteTokens[replacementIndex]--
			if remainingWriteTokens[replacementIndex] == 0 {
				replacements[replacementIndex].write = nil
				cachedWriteContents[replacementIndex] = nil
			}
			replacement.write = nil
		} else if replacement.content != nil {
			if _, err := writer.Write(replacement.content); err != nil {
				return err
			}
			remainingContentTokens[replacementIndex]--
			if remainingContentTokens[replacementIndex] == 0 {
				replacements[replacementIndex].content = nil
			}
		} else if _, err := writer.WriteString(replacement.value); err != nil {
			return err
		}
		position = match + len(replacement.token)
	}
	return ctx.Err()
}

func writeHTMLRuntimeResource(ctx context.Context, dst io.Writer, files fs.FS, path string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	resource, err := files.Open(path)
	if err != nil {
		return err
	}
	defer resource.Close()
	if _, err := io.Copy(dst, resource); err != nil {
		return err
	}
	return ctx.Err()
}
