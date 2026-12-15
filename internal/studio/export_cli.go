package studioapp

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"vibereal.studio/editor/internal/gamebundle"
)

const editorCommandHelp = `Usage:
  Vibereal [--data-dir DIR] [--desktop-pipe | --serve [--port PORT] | --native-smoke]
           [--open-project FILE.vibereal (Windows only)]
  Vibereal --export-native --project FILE --target TARGET --output NEW_DIRECTORY

--open-project is a Windows CLI option. On macOS, the app bundle registers
.vibereal with Launch Services; Finder uses the user's selected app for the type.

Native export reads one saved regular project file (up to 32 MiB), without
opening settings, credentials, an engine, a server or a native window.
TARGET: macos-universal, windows-amd64, windows-arm64, or all (in that order).
Outputs: Game-macOS-Universal.zip, Game-Windows-x64.exe, Game-Windows-ARM64.exe.
The output directory must not exist, including files and symbolic links; its
parent must already exist. There is no overwrite option. A failed attempt keeps
its completed files and export-report.json. Use a new directory when retrying.
The shared deployment payload is checked against the 32 MiB limit before any
target file is opened; the report includes exact remaining/overflow bytes and
the five largest included assets.
Project format 13 native play/export remains unsupported. Standalone HTML
supports format 13 Game UI overlays, button actions, screen navigation,
boolean branches, text bindings and PNG images. Title/new-game/title-return
flows, save slots, and dynamic actor lifecycle features remain unsupported.
Export uses the packaged templates and never bypasses their contract.
Final stdout is JSON (also export-report.json after directory reservation);
diagnostics go to stderr. Exit codes: 0 success/help, 1 failure, 2 usage error,
130 cancellation. Help: --help. Export options cannot mix with editor options,
even when an editor flag is explicitly false, empty or zero.
On Windows this editor is a GUI-subsystem executable: automation must explicitly
wait for the process and capture/redirect stdout and stderr, then read its exit
code. Do not assume an interactive shell waits or displays console output.
SIGINT/SIGTERM cancel when delivered by the operating system. Forced process
termination can leave a running report; it is not evidence of success.
`

var errEditorHelp = flag.ErrHelp

type editorOptions struct {
	serve, pipe, smoke, exportNative              bool
	dataDir, project, target, output, openProject string
	port                                          int
}

// Keep flag's familiar --flag=value syntax while rejecting accidental overrides.
type onceFlag struct {
	flag.Value
	name string
	seen map[string]bool
}

func (v onceFlag) Set(value string) error {
	if v.seen[v.name] {
		return fmt.Errorf("--%s 옵션은 한 번만 지정하세요", v.name)
	}
	v.seen[v.name] = true
	return v.Value.Set(value)
}

func (v onceFlag) IsBoolFlag() bool {
	b, ok := v.Value.(interface{ IsBoolFlag() bool })
	return ok && b.IsBoolFlag()
}

func parseEditorOptions(args []string) (editorOptions, error) {
	return parseEditorOptionsForPlatform(args, runtime.GOOS)
}

func parseEditorOptionsForPlatform(args []string, platform string) (editorOptions, error) {
	var options editorOptions
	flags := flag.NewFlagSet("Vibereal", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.BoolVar(&options.serve, "serve", false, "diagnostic web editor")
	flags.BoolVar(&options.pipe, "desktop-pipe", false, "desktop standard streams")
	flags.StringVar(&options.dataDir, "data-dir", "", "project/settings directory")
	flags.IntVar(&options.port, "port", 0, "diagnostic port")
	flags.BoolVar(&options.smoke, "native-smoke", false, "native window check")
	flags.StringVar(&options.openProject, "open-project", "", "open a saved .vibereal project")
	flags.BoolVar(&options.exportNative, "export-native", false, "export without the editor")
	flags.StringVar(&options.project, "project", "", "saved project")
	flags.StringVar(&options.target, "target", "", "export target")
	flags.StringVar(&options.output, "output", "", "new output directory")
	seen := map[string]bool{}
	flags.VisitAll(func(f *flag.Flag) { f.Value = onceFlag{f.Value, f.Name, seen} })
	if err := flags.Parse(args); err != nil {
		return options, err
	}
	if seen["open-project"] {
		if platform != "windows" {
			return options, errors.New("--open-project은 현재 Windows에서만 지원됩니다.")
		}
		if options.openProject == "" || !strings.EqualFold(filepath.Ext(options.openProject), ".vibereal") {
			return options, errors.New("--open-project에는 .vibereal 프로젝트 파일이 필요합니다.")
		}
		if options.serve || options.pipe || options.smoke || options.exportNative {
			return options, errors.New("--open-project은 네이티브 편집기 실행과 함께 사용하세요.")
		}
	}
	if flags.NArg() != 0 {
		return options, errors.New("위치 인수는 지원하지 않습니다. --project와 --output을 사용하세요.")
	}
	exportOptions := seen["export-native"] || seen["project"] || seen["target"] || seen["output"]
	if !exportOptions {
		return options, nil
	}
	if !options.exportNative || options.project == "" || options.output == "" || options.target == "" {
		return options, errors.New("--export-native --project FILE --target TARGET --output NEW_DIRECTORY가 필요합니다.")
	}
	for _, name := range []string{"serve", "desktop-pipe", "data-dir", "port", "native-smoke", "open-project"} {
		if seen[name] {
			return options, fmt.Errorf("명령행 내보내기에 --%s 옵션을 함께 사용할 수 없습니다.", name)
		}
	}
	if len(nativeExportTargets(options.target)) == 0 {
		return options, errors.New("--target은 macos-universal, windows-amd64, windows-arm64 또는 all이어야 합니다.")
	}
	return options, nil
}

func hasExportOptions(args []string) bool {
	for _, arg := range args {
		name, _, _ := strings.Cut(strings.TrimLeft(arg, "-"), "=")
		if strings.HasPrefix(arg, "-") && (name == "export-native" || name == "project" || name == "target" || name == "output") {
			return true
		}
	}
	return false
}

type nativeExportTargetReport struct {
	Target                 string `json:"target"`
	File                   string `json:"file"`
	Status                 string `json:"status"`
	OutputBytes            int64  `json:"outputBytes,omitempty"`
	ProjectDataStoredBytes int64  `json:"projectDataStoredBytes,omitempty"`
	ProjectDataCompression string `json:"projectDataCompression,omitempty"`
	SHA256                 string `json:"sha256,omitempty"`
	Error                  string `json:"error,omitempty"`
}

type nativeExportAssetReport struct {
	ID                    string   `json:"id"`
	Name                  string   `json:"name"`
	Kind                  string   `json:"kind"`
	JSONBytes             int      `json:"jsonBytes"`
	BaseColorImageID      string   `json:"baseColorImageId,omitempty"`
	NormalImageID         string   `json:"normalImageId,omitempty"`
	MetalRoughnessImageID string   `json:"metalRoughnessImageId,omitempty"`
	Roughness             *float64 `json:"roughness,omitempty"`
	Metalness             *float64 `json:"metalness,omitempty"`
	AlphaMode             string   `json:"alphaMode,omitempty"`
	AlphaCutoff           *float64 `json:"alphaCutoff,omitempty"`
}

type nativeExportPayloadSizeReport struct {
	LimitBytes     int64                     `json:"limitBytes"`
	RemainingBytes int64                     `json:"remainingBytes"`
	ExceededBytes  int64                     `json:"exceededBytes"`
	LargestAssets  []nativeExportAssetReport `json:"largestAssets"`
}

type nativeExportReport struct {
	Version              int                            `json:"version"`
	Status               string                         `json:"status"`
	Project              string                         `json:"project"`
	SourceSHA256         string                         `json:"sourceSHA256,omitempty"`
	SourceBytes          int64                          `json:"sourceBytes,omitempty"`
	ProjectDataBytes     int64                          `json:"projectDataBytes,omitempty"`
	ProjectDataSHA256    string                         `json:"projectDataSHA256,omitempty"`
	AssetCount           int                            `json:"assetCount"`
	AssetJSONBytes       int64                          `json:"assetJSONBytes"`
	Assets               []nativeExportAssetReport      `json:"assets"`
	ProjectDataSize      *nativeExportPayloadSizeReport `json:"projectDataSize,omitempty"`
	CompletedOutputBytes int64                          `json:"completedOutputBytes"`
	RequestedTarget      string                         `json:"requestedTarget"`
	Output               string                         `json:"output"`
	Targets              []nativeExportTargetReport     `json:"targets"`
	Error                string                         `json:"error,omitempty"`
}

func nativeExportTargets(target string) []nativeExportTargetReport {
	all := []nativeExportTargetReport{
		{Target: "macos-universal", File: "Game-macOS-Universal.zip", Status: "pending"},
		{Target: "windows-amd64", File: "Game-Windows-x64.exe", Status: "pending"},
		{Target: "windows-arm64", File: "Game-Windows-ARM64.exe", Status: "pending"},
	}
	if target == "all" {
		return all
	}
	for _, entry := range all {
		if entry.Target == target {
			return []nativeExportTargetReport{entry}
		}
	}
	return []nativeExportTargetReport{}
}

func newNativeExportReport(options editorOptions) nativeExportReport {
	return nativeExportReport{Version: 3, Status: "running", Project: options.project,
		RequestedTarget: options.target, Output: options.output, Targets: nativeExportTargets(options.target), Assets: []nativeExportAssetReport{}}
}

func nativeExportInventory(project GameProject) (int64, []nativeExportAssetReport, error) {
	var assetJSONBytes int64
	if len(project.Assets) > 0 {
		assetsJSON, err := json.Marshal(project.Assets)
		if err != nil {
			return 0, nil, err
		}
		assetJSONBytes = int64(len(assetsJSON))
	}
	assets := make([]nativeExportAssetReport, 0, len(project.Assets))
	for _, asset := range project.Assets {
		raw, err := json.Marshal(asset)
		if err != nil {
			return 0, nil, err
		}
		assets = append(assets, nativeExportAssetReport{
			ID: asset.ID, Name: asset.Name, Kind: asset.assetKind(), JSONBytes: len(raw),
			BaseColorImageID: asset.BaseColorImageID, NormalImageID: asset.NormalImageID, MetalRoughnessImageID: asset.MetalRoughnessImageID, Roughness: asset.Roughness, Metalness: asset.Metalness, AlphaMode: asset.AlphaMode, AlphaCutoff: asset.AlphaCutoff,
		})
	}
	return assetJSONBytes, assets, nil
}

func applyNativeExportPlanReport(report *nativeExportReport, plan nativeExportPlan) error {
	payloadBytes := int64(len(plan.payload))
	digest := sha256.Sum256(plan.payload)
	report.ProjectDataBytes = payloadBytes
	report.ProjectDataSHA256 = hex.EncodeToString(digest[:])
	assetJSONBytes, assets, err := nativeExportInventory(plan.project)
	if err != nil {
		return err
	}
	report.AssetJSONBytes, report.Assets = assetJSONBytes, assets
	report.AssetCount = len(report.Assets)
	limit := int64(gamebundle.MaxProjectBytes)
	remaining, exceeded := int64(0), int64(0)
	if payloadBytes <= limit {
		remaining = limit - payloadBytes
	} else {
		exceeded = payloadBytes - limit
	}
	largest := append([]nativeExportAssetReport(nil), report.Assets...)
	sort.SliceStable(largest, func(i, j int) bool { return largest[i].JSONBytes > largest[j].JSONBytes })
	if len(largest) > 5 {
		largest = largest[:5]
	}
	if largest == nil {
		largest = []nativeExportAssetReport{}
	}
	report.ProjectDataSize = &nativeExportPayloadSizeReport{
		LimitBytes: limit, RemainingBytes: remaining, ExceededBytes: exceeded, LargestAssets: largest,
	}
	return nil
}

func nativeExportReportBytes(report nativeExportReport) ([]byte, error) {
	raw, err := json.MarshalIndent(report, "", "  ")
	return append(raw, '\n'), err
}

func saveNativeExportReport(report nativeExportReport) error {
	raw, err := nativeExportReportBytes(report)
	if err != nil {
		return err
	}
	return writeAtomicFile(filepath.Join(report.Output, "export-report.json"), raw)
}

func finishNativeExport(stdout, stderr io.Writer, report *nativeExportReport, reserved bool, failure error, code int) int {
	if failure == nil {
		report.Status = "succeeded"
	} else {
		report.Status = "failed"
		if errors.Is(failure, context.Canceled) || errors.Is(failure, context.DeadlineExceeded) {
			report.Status, code = "cancelled", 130
		}
		report.Error = failure.Error()
	}
	if reserved {
		if err := saveNativeExportReport(*report); err != nil {
			failure = errors.Join(failure, fmt.Errorf("내보내기 보고서를 저장할 수 없습니다: %w", err))
			report.Status, report.Error, code = "failed", failure.Error(), 1
		}
	}
	if failure != nil {
		fmt.Fprintln(stderr, failure)
	}
	raw, err := nativeExportReportBytes(*report)
	if err == nil {
		var n int
		n, err = stdout.Write(raw)
		if err == nil && n != len(raw) {
			err = io.ErrShortWrite
		}
	}
	if err != nil {
		failure = errors.Join(failure, fmt.Errorf("내보내기 결과를 표준 출력에 기록할 수 없습니다: %w", err))
		report.Status, report.Error = "failed", failure.Error()
		fmt.Fprintln(stderr, failure)
		if reserved {
			if saveErr := saveNativeExportReport(*report); saveErr != nil {
				fmt.Fprintln(stderr, "표준 출력 실패를 보고서에 기록할 수 없습니다:", saveErr)
			}
		}
		return 1
	}
	return code
}

// A private seam permits fault injection around the real exporter in CPU tests.
// The product entry always supplies exportNativeGame; there is no template or
// admission bypass flag and no studio/preferences/engine dependency here.
func runNativeExportCLI(ctx context.Context, options editorOptions, stdout, stderr io.Writer,
	export func(context.Context, GameProject, string, string) error) int {
	return runNativeExportCLIWithPlan(ctx, options, stdout, stderr, prepareNativeExportPlan,
		func(ctx context.Context, project GameProject, _ nativeExportPlan, target, path string) error {
			return export(ctx, project, target, path)
		})
}

func runNativeExportCLIWithPlan(ctx context.Context, options editorOptions, stdout, stderr io.Writer,
	prepare func(GameProject) (nativeExportPlan, error),
	export func(context.Context, GameProject, nativeExportPlan, string, string) error) int {
	report := newNativeExportReport(options)
	reserved := false
	fail := func(err error) int { return finishNativeExport(stdout, stderr, &report, reserved, err, 1) }
	var err error
	report.Project, err = filepath.Abs(options.project)
	if err != nil {
		return fail(err)
	}
	report.Output, err = filepath.Abs(options.output)
	if err != nil {
		return fail(err)
	}
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	raw, err := readNativeExportProject(ctx, report.Project)
	if err != nil {
		return fail(fmt.Errorf("프로젝트 파일을 읽을 수 없습니다: %w", err))
	}
	digest := sha256.Sum256(raw)
	report.SourceSHA256 = hex.EncodeToString(digest[:])
	report.SourceBytes = int64(len(raw))
	project, err := parseProject(raw)
	if err != nil {
		return fail(fmt.Errorf("프로젝트를 확인하세요: %w", err))
	}
	if err := project.checkGameUIRuntime(); err != nil {
		return fail(err)
	}
	if err := project.checkSavegameTemplateRuntime(); err != nil {
		return fail(err)
	}
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	parent, err := os.Stat(filepath.Dir(report.Output))
	if err != nil {
		return fail(fmt.Errorf("출력 부모 폴더를 확인하세요: %w", err))
	}
	if !parent.IsDir() {
		return fail(errors.New("출력 경로의 부모는 기존 폴더여야 합니다."))
	}
	// Mkdir is the exclusive reservation. Existing files, directories and even
	// dangling symlinks all fail here; no prior output is opened or removed.
	if err := os.Mkdir(report.Output, 0755); err != nil {
		return fail(fmt.Errorf("새 출력 폴더를 만들 수 없습니다. 존재하지 않는 경로를 지정하세요: %w", err))
	}
	reserved = true
	if err := saveNativeExportReport(report); err != nil {
		return fail(fmt.Errorf("내보내기 시작 보고서를 저장할 수 없습니다: %w", err))
	}
	var plan nativeExportPlan
	prepared := false
	for i := range report.Targets {
		entry := &report.Targets[i]
		if err := ctx.Err(); err != nil {
			entry.Status, entry.Error = "cancelled", err.Error()
			return fail(err)
		}
		entry.Status = "running"
		if err := saveNativeExportReport(report); err != nil {
			err = fmt.Errorf("내보내기 진행 보고서를 저장할 수 없습니다: %w", err)
			entry.Status, entry.Error = "failed", err.Error()
			return fail(err)
		}
		path := filepath.Join(report.Output, entry.File)
		if !prepared {
			plan, err = prepare(project)
			if err != nil {
				entry.Status, entry.Error = "failed", err.Error()
				return fail(err)
			}
			if err := applyNativeExportPlanReport(&report, plan); err != nil {
				entry.Status, entry.Error = "failed", fmt.Errorf("배포할 프로젝트와 에셋을 확인할 수 없습니다: %w", err).Error()
				return fail(errors.New(entry.Error))
			}
			prepared = true
			if err := saveNativeExportReport(report); err != nil {
				err = fmt.Errorf("내보내기 사전 검사 보고서를 저장할 수 없습니다: %w", err)
				entry.Status, entry.Error = "failed", err.Error()
				return fail(err)
			}
			if int64(len(plan.payload)) > int64(gamebundle.MaxProjectBytes) {
				err := nativeExportPayloadTooLarge(int64(len(plan.payload)))
				entry.Status, entry.Error = "failed", err.Error()
				return fail(err)
			}
			needsWindowsPayload := false
			for _, target := range report.Targets {
				if target.Target != "macos-universal" {
					needsWindowsPayload = true
					break
				}
			}
			if needsWindowsPayload {
				if err := plan.prepareWindowsPayload(); err != nil {
					entry.Status, entry.Error = "failed", err.Error()
					return fail(err)
				}
			}
		}
		if err := export(ctx, project, plan, entry.Target, path); err != nil {
			entry.Status, entry.Error = "failed", err.Error()
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				entry.Status = "cancelled"
			}
			return fail(err)
		}
		entry.SHA256, entry.OutputBytes, err = hashNativeExportFile(ctx, path)
		if err != nil {
			entry.Status, entry.Error = "failed", err.Error()
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				entry.Status = "cancelled"
			}
			return fail(err)
		}
		payload, payloadInfo, err := nativeExportProjectPayload(ctx, path, entry.Target)
		if err != nil {
			wrapped := fmt.Errorf("배포 프로젝트를 확인할 수 없습니다: %w", err)
			entry.Status, entry.Error = "failed", wrapped.Error()
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				entry.Status = "cancelled"
			}
			return fail(wrapped)
		}
		payloadDigest := sha256.Sum256(payload)
		payloadSHA256 := hex.EncodeToString(payloadDigest[:])
		if report.ProjectDataSHA256 != payloadSHA256 || report.ProjectDataBytes != int64(len(payload)) {
			entry.Status, entry.Error = "failed", "대상별 배포 프로젝트 데이터가 서로 다릅니다."
			return fail(errors.New(entry.Error))
		}
		entry.ProjectDataStoredBytes = payloadInfo.StoredBytes
		entry.ProjectDataCompression = payloadInfo.Compression
		entry.Status = "succeeded"
		report.CompletedOutputBytes += entry.OutputBytes
		if err := saveNativeExportReport(report); err != nil {
			return fail(fmt.Errorf("대상 완료 보고서를 저장할 수 없습니다: %w", err))
		}
	}
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	return finishNativeExport(stdout, stderr, &report, reserved, nil, 0)
}

func nativeExportProjectPayload(ctx context.Context, path, target string) ([]byte, gamebundle.ProjectPayloadInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, gamebundle.ProjectPayloadInfo{}, err
	}
	if target != "macos-universal" {
		payload, info, err := gamebundle.ReadExecutableProjectWithInfo(path)
		if err == nil {
			err = ctx.Err()
		}
		return payload, info, err
	}
	archive, err := zip.OpenReader(path)
	if err != nil {
		return nil, gamebundle.ProjectPayloadInfo{}, err
	}
	defer archive.Close()
	var payloadFile *zip.File
	for _, file := range archive.File {
		if !strings.HasSuffix(file.Name, ".app/Contents/Resources/game.json") {
			continue
		}
		if payloadFile != nil || !file.Mode().IsRegular() {
			return nil, gamebundle.ProjectPayloadInfo{}, errors.New("macOS 게임 데이터의 위치 또는 파일 형식이 올바르지 않습니다.")
		}
		payloadFile = file
	}
	if payloadFile == nil {
		return nil, gamebundle.ProjectPayloadInfo{}, errors.New("macOS 게임에 game.json이 없습니다.")
	}
	file, err := payloadFile.Open()
	if err != nil {
		return nil, gamebundle.ProjectPayloadInfo{}, err
	}
	defer file.Close()
	payload, err := io.ReadAll(io.LimitReader(contextReader{ctx, file}, gamebundle.MaxProjectBytes+1))
	if err != nil {
		return nil, gamebundle.ProjectPayloadInfo{}, err
	}
	if len(payload) == 0 || len(payload) > gamebundle.MaxProjectBytes {
		return nil, gamebundle.ProjectPayloadInfo{}, errors.New("게임 데이터 크기를 확인하세요.")
	}
	if err := ctx.Err(); err != nil {
		return nil, gamebundle.ProjectPayloadInfo{}, err
	}
	return payload, gamebundle.ProjectPayloadInfo{StoredBytes: int64(payloadFile.CompressedSize64), Compression: zipCompressionName(payloadFile.Method)}, nil
}

func zipCompressionName(method uint16) string {
	switch method {
	case zip.Store:
		return "none"
	case zip.Deflate:
		return "deflate"
	default:
		return fmt.Sprintf("zip-%d", method)
	}
}

func readNativeExportProject(ctx context.Context, path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("프로젝트는 일반 파일이어야 합니다.")
	}
	if info.Size() > maxGameFileBytes {
		return nil, errors.New("프로젝트 파일은 32 MiB 이하여야 합니다.")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		return nil, errors.New("읽는 동안 프로젝트 파일이 변경되었습니다. 다시 시도하세요.")
	}
	raw, err := io.ReadAll(io.LimitReader(contextReader{ctx, f}, int64(maxGameFileBytes)+1))
	if err == nil && len(raw) > maxGameFileBytes {
		return nil, errors.New("프로젝트 파일은 32 MiB 이하여야 합니다.")
	}
	return raw, err
}

func hashNativeExportFile(ctx context.Context, path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", 0, err
	}
	if !info.Mode().IsRegular() {
		return "", 0, errors.New("내보낸 산출물이 일반 파일이 아닙니다.")
	}
	hash := sha256.New()
	bytes, err := io.Copy(hash, contextReader{ctx, f})
	if err != nil {
		return "", 0, err
	}
	if bytes != info.Size() {
		return "", 0, errors.New("해시를 계산하는 동안 내보낸 산출물 크기가 변경되었습니다.")
	}
	return hex.EncodeToString(hash.Sum(nil)), bytes, nil
}
