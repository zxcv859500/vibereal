package studioapp

import (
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
	"strings"
)

const editorCommandHelp = `Usage:
  Vibereal [--data-dir DIR] [--desktop-pipe | --serve [--port PORT] | --native-smoke]
  Vibereal --export-native --project FILE --target TARGET --output NEW_DIRECTORY

Native export reads one saved regular project file (up to 32 MiB), without
opening settings, credentials, an engine, a server or a native window.
TARGET: macos-universal, windows-amd64, windows-arm64, or all (in that order).
Outputs: Game-macOS-Universal.zip, Game-Windows-x64.exe, Game-Windows-ARM64.exe.
The output directory must not exist, including files and symbolic links; its
parent must already exist. There is no overwrite option. A failed attempt keeps
its completed files and export-report.json. Use a new directory when retrying.
Project format 13 remains unsupported for play/export, including projects with
no UI. Export uses the packaged templates and never bypasses their contract.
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
	serve, pipe, smoke, exportNative bool
	dataDir, project, target, output string
	port                             int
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
	var options editorOptions
	flags := flag.NewFlagSet("Vibereal", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.BoolVar(&options.serve, "serve", false, "diagnostic web editor")
	flags.BoolVar(&options.pipe, "desktop-pipe", false, "desktop standard streams")
	flags.StringVar(&options.dataDir, "data-dir", "", "project/settings directory")
	flags.IntVar(&options.port, "port", 0, "diagnostic port")
	flags.BoolVar(&options.smoke, "native-smoke", false, "native window check")
	flags.BoolVar(&options.exportNative, "export-native", false, "export without the editor")
	flags.StringVar(&options.project, "project", "", "saved project")
	flags.StringVar(&options.target, "target", "", "export target")
	flags.StringVar(&options.output, "output", "", "new output directory")
	seen := map[string]bool{}
	flags.VisitAll(func(f *flag.Flag) { f.Value = onceFlag{f.Value, f.Name, seen} })
	if err := flags.Parse(args); err != nil {
		return options, err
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
	for _, name := range []string{"serve", "desktop-pipe", "data-dir", "port", "native-smoke"} {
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
	Target string `json:"target"`
	File   string `json:"file"`
	Status string `json:"status"`
	SHA256 string `json:"sha256,omitempty"`
	Error  string `json:"error,omitempty"`
}

type nativeExportReport struct {
	Version         int                        `json:"version"`
	Status          string                     `json:"status"`
	Project         string                     `json:"project"`
	SourceSHA256    string                     `json:"sourceSHA256,omitempty"`
	RequestedTarget string                     `json:"requestedTarget"`
	Output          string                     `json:"output"`
	Targets         []nativeExportTargetReport `json:"targets"`
	Error           string                     `json:"error,omitempty"`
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
	return nativeExportReport{Version: 1, Status: "running", Project: options.project,
		RequestedTarget: options.target, Output: options.output, Targets: nativeExportTargets(options.target)}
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
		if err := export(ctx, project, entry.Target, path); err != nil {
			entry.Status, entry.Error = "failed", err.Error()
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				entry.Status = "cancelled"
			}
			return fail(err)
		}
		entry.SHA256, err = hashNativeExportFile(ctx, path)
		if err != nil {
			entry.Status, entry.Error = "failed", err.Error()
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				entry.Status = "cancelled"
			}
			return fail(err)
		}
		entry.Status = "succeeded"
		if err := saveNativeExportReport(report); err != nil {
			return fail(fmt.Errorf("대상 완료 보고서를 저장할 수 없습니다: %w", err))
		}
	}
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	return finishNativeExport(stdout, stderr, &report, reserved, nil, 0)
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

func hashNativeExportFile(ctx context.Context, path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, contextReader{ctx, f}); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}
