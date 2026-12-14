package studioapp

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"syscall"
	"testing"

	"vibereal.studio/editor/internal/gamebundle"
)

func nativeExportCLIInput(t *testing.T, base string) (string, []byte) {
	t.Helper()
	p := singleLevel(sample())
	p.Name = "명령행 두 레벨"
	p.Assets = []Asset{{ID: "used", Name: "사용 모델", Model: triangleAsset()}, {ID: "unused", Name: "미사용 모델", Model: triangleAsset()}}
	if err := p.create(sample(), "두 번째 레벨"); err != nil {
		t.Fatal(err)
	}
	p.ActiveLevelID = p.Levels[1].ID
	p.Levels[1].Scene.Objects[1].AssetID = "used"
	raw, err := p.portable()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(base, "공백 있는 원본.vibereal.json")
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	return path, raw
}

func nativeExportCLIArgs(project, target, output string) []string {
	return []string{"--export-native", "--project", project, "--target", target, "--output", output}
}

func writeNativeExportCLIProjectFixture(ctx context.Context, project GameProject, target, path string) error {
	deployment, err := project.nativeDeploymentProject()
	if err != nil {
		return err
	}
	deployment.Version = max(deployment.Version, 3)
	deployment.ActiveLevelID = deployment.StartLevelID
	payload, err := marshalNativeGamePayload(deployment)
	if err != nil {
		return err
	}
	return writeNativeExport(ctx, path, target != "macos-universal", func(out io.Writer) error {
		if target == "macos-universal" {
			archive := zip.NewWriter(out)
			file, err := archive.Create("Game.app/Contents/Resources/game.json")
			if err == nil {
				_, err = file.Write(payload)
			}
			return errors.Join(err, archive.Close())
		}
		if _, err := io.WriteString(out, "MZ fixture"); err != nil {
			return err
		}
		prepared, err := gamebundle.PrepareWindowsProjectPayload(payload)
		if err != nil {
			return err
		}
		return prepared.AppendTo(out)
	})
}

func readNativeExportCLIReport(t *testing.T, stdout []byte, output string, saved bool) nativeExportReport {
	t.Helper()
	var report nativeExportReport
	if err := json.Unmarshal(stdout, &report); err != nil || report.Version != 3 {
		t.Fatalf("invalid final report: %s (%v)", stdout, err)
	}
	if saved {
		raw, err := os.ReadFile(filepath.Join(output, "export-report.json"))
		if err != nil || !bytes.Equal(raw, stdout) {
			t.Fatal("stdout differs from the saved final report", err)
		}
	}
	return report
}

func padNativeExportPayload(t *testing.T, plan nativeExportPlan, targetBytes int64) nativeExportPlan {
	t.Helper()
	if targetBytes < int64(len(plan.payload)) {
		t.Fatalf("fixture payload already exceeds requested size: %d > %d", len(plan.payload), targetBytes)
	}
	return nativeExportPlan{project: plan.project, projectName: plan.projectName, release: plan.release, icons: plan.icons,
		payload: append(bytes.Clone(plan.payload), bytes.Repeat([]byte{' '}, int(targetBytes-int64(len(plan.payload))))...)}
}

func TestNativeExportPlanPreparesWindowsPayloadOnlyOnDemand(t *testing.T) {
	project := singleLevel(sample())
	plan, err := prepareNativeExportPlan(project)
	if err != nil {
		t.Fatal(err)
	}
	if plan.windowsPayload.StoredBytes() != 0 {
		t.Fatal("Mac-only plan eagerly prepared a Windows payload")
	}
	if err := plan.prepareWindowsPayload(); err != nil {
		t.Fatal(err)
	}
	storedBytes, compression := plan.windowsPayload.StoredBytes(), plan.windowsPayload.Compression()
	if storedBytes <= 0 || (compression == "gzip" && storedBytes >= int64(len(plan.payload))) {
		t.Fatal("invalid prepared Windows payload", storedBytes, compression)
	}
	if err := plan.prepareWindowsPayload(); err != nil || storedBytes != plan.windowsPayload.StoredBytes() || compression != plan.windowsPayload.Compression() {
		t.Fatal("Windows payload preparation is not idempotent", err)
	}
}

func TestNativeExportPayloadSizeReportBoundaries(t *testing.T) {
	base := t.TempDir()
	source, _ := nativeExportCLIInput(t, base)
	raw, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	project, err := parseProject(raw)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := prepareNativeExportPlan(project)
	if err != nil {
		t.Fatal(err)
	}
	limit := int64(gamebundle.MaxProjectBytes)
	for _, tc := range []struct {
		name      string
		bytes     int64
		remaining int64
		exceeded  int64
	}{{"one byte below", limit - 1, 1, 0}, {"at limit", limit, 0, 0}, {"one byte above", limit + 1, 0, 1}} {
		t.Run(tc.name, func(t *testing.T) {
			report := newNativeExportReport(editorOptions{})
			if err := applyNativeExportPlanReport(&report, padNativeExportPayload(t, plan, tc.bytes)); err != nil {
				t.Fatal(err)
			}
			if report.ProjectDataBytes != tc.bytes || report.ProjectDataSize == nil || report.ProjectDataSize.LimitBytes != limit || report.ProjectDataSize.RemainingBytes != tc.remaining || report.ProjectDataSize.ExceededBytes != tc.exceeded {
				t.Fatal("payload boundary diagnostics mismatch", report)
			}
			if len(report.Assets) != 1 || report.Assets[0].ID != "used" || len(report.ProjectDataSize.LargestAssets) != 1 || report.ProjectDataSize.LargestAssets[0].ID != "used" {
				t.Fatal("size diagnostics did not use the pruned deployment asset set", report)
			}
		})
	}
}

func TestNativeExportCLIPayloadLimitStopsBeforeTargetArtifact(t *testing.T) {
	base := t.TempDir()
	source, original := nativeExportCLIInput(t, base)
	output := filepath.Join(base, "over-limit-output")
	options, err := parseEditorOptions(nativeExportCLIArgs(source, "all", output))
	if err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	exportCalls := 0
	code := runNativeExportCLIWithPlan(t.Context(), options, &stdout, &stderr,
		func(project GameProject) (nativeExportPlan, error) {
			plan, err := prepareNativeExportPlan(project)
			if err != nil {
				return nativeExportPlan{}, err
			}
			return padNativeExportPayload(t, plan, int64(gamebundle.MaxProjectBytes)+137), nil
		},
		func(context.Context, GameProject, nativeExportPlan, string, string) error {
			exportCalls++
			return errors.New("target writer must not run for an oversized payload")
		})
	report := readNativeExportCLIReport(t, stdout.Bytes(), output, true)
	if code != 1 || exportCalls != 0 || report.Status != "failed" || report.ProjectDataBytes != int64(gamebundle.MaxProjectBytes)+137 || report.ProjectDataSize == nil || report.ProjectDataSize.ExceededBytes != 137 || !strings.Contains(stderr.String(), "137바이트") {
		t.Fatal("oversized deployment payload did not stop before target output", code, exportCalls, report, stderr.String())
	}
	if len(report.Assets) != 1 || report.Assets[0].ID != "used" || len(report.ProjectDataSize.LargestAssets) != 1 || report.ProjectDataSize.LargestAssets[0].ID != "used" {
		t.Fatal("oversize report lost the actual deployment asset contribution", report)
	}
	if report.Targets[0].Status != "failed" || report.Targets[1].Status != "pending" || report.Targets[2].Status != "pending" {
		t.Fatal("preflight failure target state is incorrect", report.Targets)
	}
	if _, err := os.Stat(filepath.Join(output, report.Targets[0].File)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("oversized payload created a target artifact", err)
	}
	if raw, err := os.ReadFile(source); err != nil || !bytes.Equal(raw, original) {
		t.Fatal("preflight diagnostics changed the source project", err)
	}
}

func rejectEditorStartup(t *testing.T) func(fs.FS, bool, string, int, bool, bool, string) error {
	t.Helper()
	return func(fs.FS, bool, string, int, bool, bool, string) error {
		t.Fatal("export entered editor/settings/credential/engine/window initialization")
		return errors.New("unreachable startup")
	}
}

func TestEditorExportCLIUsageNeverStartsEditor(t *testing.T) {
	base := t.TempDir()
	source, original := nativeExportCLIInput(t, base)
	output := filepath.Join(base, "new")
	valid := nativeExportCLIArgs(source, "all", output)
	cases := map[string][]string{
		"false selector":     {"--export-native=false"},
		"project only":       {"--project", source},
		"target only":        {"--target", "all"},
		"output only":        {"--output", output},
		"missing project":    {"--export-native", "--target", "all", "--output", output},
		"missing target":     {"--export-native", "--project", source, "--output", output},
		"missing output":     {"--export-native", "--project", source, "--target", "all"},
		"unknown target":     nativeExportCLIArgs(source, "windows", output),
		"unknown flag":       append(append([]string{}, valid...), "--secret-unknown"),
		"positional":         append(append([]string{}, valid...), "unwanted"),
		"duplicate selector": append(append([]string{}, valid...), "--export-native=true"),
		"duplicate project":  append(append([]string{}, valid...), "--project", source),
		"duplicate target":   append(append([]string{}, valid...), "--target=all"),
		"duplicate output":   append(append([]string{}, valid...), "--output", output),
	}
	for _, argument := range []string{"--serve=false", "--desktop-pipe=false", "--native-smoke=false", "--data-dir=", "--port=0"} {
		cases[argument] = append(append([]string{}, valid...), argument)
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := runEditorCommandWithStartup(t.Context(), nil, args, &stdout, &stderr, rejectEditorStartup(t))
			report := readNativeExportCLIReport(t, stdout.Bytes(), output, false)
			if code != 2 || report.Status != "failed" || report.Error == "" || stderr.Len() == 0 {
				t.Fatalf("usage error did not fail as JSON: %d %+v %s", code, report, stderr.String())
			}
			if _, err := os.Lstat(output); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("usage error reserved output", err)
			}
		})
	}
	for _, args := range [][]string{{"--help"}, {"--export-native", "--help"}} {
		var stdout, stderr bytes.Buffer
		if code := runEditorCommandWithStartup(t.Context(), nil, args, &stdout, &stderr, rejectEditorStartup(t)); code != 0 || stderr.Len() != 0 {
			t.Fatal("help failed", code, stderr.String())
		}
		for _, text := range []string{"NEW_DIRECTORY", "all", "130", "GUI-subsystem", "Project format 13"} {
			if !strings.Contains(stdout.String(), text) {
				t.Fatal("help omitted an entry constraint", text)
			}
		}
	}
	if data, err := os.ReadFile(source); err != nil || !bytes.Equal(data, original) {
		t.Fatal("usage/help changed the source", err)
	}
}

func TestEditorExportCLIAdmissionBeforeReservation(t *testing.T) {
	base := t.TempDir()
	for _, kind := range []string{"malformed", "invalid", "missing", "directory", "oversized", "ui1", "ui2", "noUI13"} {
		t.Run(kind, func(t *testing.T) {
			source := filepath.Join(base, kind+".json")
			output := filepath.Join(base, kind+"-output")
			var raw []byte
			switch kind {
			case "malformed":
				raw = []byte(`{"version":13`)
			case "invalid":
				raw = []byte(`{"version":13}`)
			case "directory":
				if err := os.Mkdir(source, 0700); err != nil {
					t.Fatal(err)
				}
			case "oversized":
				f, err := os.Create(source)
				if err != nil {
					t.Fatal(err)
				}
				if err := f.Truncate(maxGameFileBytes + 1); err != nil {
					t.Fatal(err)
				}
				if err := f.Close(); err != nil {
					t.Fatal(err)
				}
			case "missing":
			default:
				p := gameUITestProject(t)
				if kind == "noUI13" {
					p.UI = nil
				}
				if kind == "ui2" {
					p.UI.Version = 2
				}
				raw = gameUITestJSON(t, p)
			}
			if raw != nil {
				if err := os.WriteFile(source, raw, 0600); err != nil {
					t.Fatal(err)
				}
			}
			var stdout, stderr bytes.Buffer
			code := runEditorCommandWithStartup(t.Context(), nil, nativeExportCLIArgs(source, "all", output), &stdout, &stderr, rejectEditorStartup(t))
			report := readNativeExportCLIReport(t, stdout.Bytes(), output, false)
			if code != 1 || report.Status != "failed" || report.Error == "" || stderr.Len() == 0 {
				t.Fatal("input rejection failed", code, report, stderr.String())
			}
			if _, err := os.Lstat(output); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("rejected input created attempt", err)
			}
			if kind == "ui1" || kind == "ui2" || kind == "noUI13" {
				if !strings.Contains(report.Error, gameUIRuntimeUnavailable) {
					t.Fatal("missing project13 guard", report.Error)
				}
			}
			if raw != nil {
				if got, err := os.ReadFile(source); err != nil || !bytes.Equal(got, raw) {
					t.Fatal("rejection changed input", err)
				}
			}
		})
	}
}

func TestEditorExportCLIUsesRealTemplateBoundaryWithoutStartup(t *testing.T) {
	base := t.TempDir()
	source, original := nativeExportCLIInput(t, base)
	output := filepath.Join(base, "attempt")
	template, templateError := gamebundle.OpenTemplate("windows-amd64")
	if templateError == nil {
		template.Close()
	}
	var stdout, stderr bytes.Buffer
	code := runEditorCommandWithStartup(t.Context(), nil, nativeExportCLIArgs(source, "windows-amd64", output), &stdout, &stderr, rejectEditorStartup(t))
	report := readNativeExportCLIReport(t, stdout.Bytes(), output, true)
	if templateError != nil {
		if code != 1 || report.Status != "failed" || report.Targets[0].Status != "failed" || !strings.Contains(report.Error, templateError.Error()) {
			t.Fatal("actual entry bypassed incompatible packaged templates", code, report)
		}
	} else {
		if code != 0 || report.Status != "succeeded" {
			t.Fatal("actual packaged export failed", code, report)
		}
		if _, err := gamebundle.ReadExecutableProject(filepath.Join(output, report.Targets[0].File)); err != nil {
			t.Fatal(err)
		}
	}
	if data, err := os.ReadFile(source); err != nil || !bytes.Equal(data, original) {
		t.Fatal("actual export changed source", err)
	}
}

// Private QA may supply actual player bytes at testdata/native-release. Mac
// fixture identity is added explicitly by QA preparation, never repaired here.
// Otherwise use the embedded assets as raw fixtures without bypassing or
// modifying production OpenTemplate's contract guard. Export tests below are
// artifact checks; actual current-package admission/execution is separate QA.
func nativeExportRawTemplate(target string) (io.ReadCloser, error) {
	extension := ".exe"
	if target == "macos-universal" {
		extension = ".zip"
	}
	fixture, err := os.Open(filepath.Join("testdata", "native-release", target+extension))
	if err == nil {
		return fixture, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	name := target + ".exe.gz"
	if target == "macos-universal" {
		name = target + ".zip"
	}
	raw, err := os.ReadFile(filepath.Join("..", "gamebundle", "assets", name))
	if err != nil {
		return nil, err
	}
	if target == "macos-universal" {
		return io.NopCloser(bytes.NewReader(raw)), nil
	}
	return gzip.NewReader(bytes.NewReader(raw))
}

func TestNativeExportCLIReportInventoryAndArtifactSizes(t *testing.T) {
	base := t.TempDir()
	source, original := nativeExportCLIInput(t, base)
	output := filepath.Join(base, "새 게임 배포")
	options, err := parseEditorOptions(nativeExportCLIArgs(source, "windows-amd64", output))
	if err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := runNativeExportCLI(t.Context(), options, &stdout, &stderr, func(ctx context.Context, p GameProject, target, path string) error {
		if target != "windows-amd64" {
			t.Fatalf("unexpected target %s", target)
		}
		return writeNativeExportCLIProjectFixture(ctx, p, target, path)
	})
	report := readNativeExportCLIReport(t, stdout.Bytes(), output, true)
	digest := sha256.Sum256(original)
	if code != 0 || report.Status != "succeeded" || stderr.Len() != 0 || report.SourceSHA256 != hex.EncodeToString(digest[:]) || report.Project != source || report.Output != output || len(report.Targets) != 1 {
		t.Fatal("export report mismatch", code, report, stderr.String())
	}
	for i, entry := range report.Targets {
		if entry.Target != []string{"windows-amd64"}[i] || entry.Status != "succeeded" || entry.Error != "" || entry.OutputBytes <= 0 {
			t.Fatal("target order/status", entry)
		}
		file := filepath.Join(output, entry.File)
		hash, size, err := hashNativeExportFile(t.Context(), file)
		if err != nil || hash != entry.SHA256 || size != entry.OutputBytes {
			t.Fatal("artifact hash/size", err, size, entry)
		}
		payload, err := gamebundle.ReadExecutableProject(file)
		if err != nil {
			t.Fatal(err)
		}
		p, err := parseProject(payload)
		assetsJSON, assetsErr := json.Marshal(p.Assets)
		payloadDigest := sha256.Sum256(payload)
		if err != nil || assetsErr != nil || len(p.Levels) != 2 || len(p.Assets) != 1 || p.Assets[0].ID != "used" || p.ActiveLevelID != p.StartLevelID || report.ProjectDataBytes != int64(len(payload)) || report.ProjectDataSHA256 != hex.EncodeToString(payloadDigest[:]) || report.AssetCount != 1 || report.AssetJSONBytes != int64(len(assetsJSON)) {
			t.Fatal("deployment semantics", err)
		}
		_, payloadInfo, err := gamebundle.ReadExecutableProjectWithInfo(file)
		if err != nil || entry.ProjectDataCompression != payloadInfo.Compression || entry.ProjectDataStoredBytes != payloadInfo.StoredBytes || entry.ProjectDataCompression != "gzip" || entry.ProjectDataStoredBytes >= report.ProjectDataBytes {
			t.Fatal("Windows payload compression diagnostics", entry, payloadInfo, err)
		}
	}
	if report.SourceBytes != int64(len(original)) || len(report.Assets) != 1 || report.Assets[0].ID != "used" || report.Assets[0].Name != "사용 모델" || report.Assets[0].Kind != "mesh" || report.Assets[0].JSONBytes <= 0 {
		t.Fatal("asset inventory did not include only the used mesh", report)
	}
	var outputBytes int64
	for _, entry := range report.Targets {
		outputBytes += entry.OutputBytes
	}
	if report.CompletedOutputBytes != outputBytes {
		t.Fatal("completed output byte total mismatch", report.CompletedOutputBytes, outputBytes)
	}
	if raw, err := os.ReadFile(source); err != nil || !bytes.Equal(raw, original) {
		t.Fatal("export rewrote source", err)
	}
	for _, pattern := range []string{".pending-*", ".vibereal-export-*"} {
		if files, err := filepath.Glob(filepath.Join(output, pattern)); err != nil || len(files) != 0 {
			t.Fatal("temporary files remain", files, err)
		}
	}
}

func TestNativeExportProjectPayloadReportsMacZIPStorage(t *testing.T) {
	project := []byte(`{"name":"게임 압축 정보","notes":"` + strings.Repeat("공통 배포 문장 ", 3000) + `"}`)
	path := filepath.Join(t.TempDir(), "game.zip")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	archive := zip.NewWriter(file)
	header := &zip.FileHeader{Name: "Game.app/Contents/Resources/game.json", Method: zip.Deflate}
	entry, err := archive.CreateHeader(header)
	if err == nil {
		_, err = entry.Write(project)
	}
	err = errors.Join(err, archive.Close(), file.Close())
	if err != nil {
		t.Fatal(err)
	}
	loaded, info, err := nativeExportProjectPayload(t.Context(), path, "macos-universal")
	if err != nil || !bytes.Equal(loaded, project) || info.Compression != "deflate" || info.StoredBytes <= 0 || info.StoredBytes >= int64(len(project)) {
		t.Fatal("Mac ZIP payload storage diagnostics", info, err)
	}
}

func TestNativeExportCLIReportEmptyAssetInventory(t *testing.T) {
	base := t.TempDir()
	project := singleLevel(sample())
	project.Name = "기본 에셋 없는 게임"
	if len(project.Assets) != 0 {
		t.Fatal("fixture unexpectedly has project assets")
	}
	raw, err := project.portable()
	if err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(base, "empty-assets.vibereal.json")
	if err := os.WriteFile(source, raw, 0600); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(base, "empty-assets-output")
	options, err := parseEditorOptions(nativeExportCLIArgs(source, "windows-amd64", output))
	if err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := runNativeExportCLI(t.Context(), options, &stdout, &stderr, func(ctx context.Context, p GameProject, target, path string) error {
		return writeNativeExportCLIProjectFixture(ctx, p, target, path)
	})
	report := readNativeExportCLIReport(t, stdout.Bytes(), output, true)
	if code != 0 || report.Status != "succeeded" || report.AssetCount != 0 || len(report.Assets) != 0 || report.AssetJSONBytes != 0 {
		t.Fatal("empty asset inventory reported bytes that are not in the game payload", code, report, stderr.String())
	}
	payload, err := gamebundle.ReadExecutableProject(filepath.Join(output, report.Targets[0].File))
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(payload, &fields); err != nil {
		t.Fatal(err)
	}
	if _, present := fields["assets"]; present {
		t.Fatal("empty asset field was unexpectedly serialized", string(payload))
	}
}

func TestNativeExportCLIRejectsDifferentTargetProjectData(t *testing.T) {
	base := t.TempDir()
	source, _ := nativeExportCLIInput(t, base)
	output := filepath.Join(base, "all targets")
	options, err := parseEditorOptions(nativeExportCLIArgs(source, "all", output))
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	var stdout, stderr bytes.Buffer
	code := runNativeExportCLI(t.Context(), options, &stdout, &stderr, func(ctx context.Context, project GameProject, target, path string) error {
		calls++
		if calls == 2 {
			project.Name += " changed"
		}
		return writeNativeExportCLIProjectFixture(ctx, project, target, path)
	})
	report := readNativeExportCLIReport(t, stdout.Bytes(), output, true)
	if code != 1 || calls != 2 || report.Status != "failed" || report.Targets[0].Status != "succeeded" || report.Targets[1].Status != "failed" || !strings.Contains(report.Targets[1].Error, "대상별 배포 프로젝트 데이터") || report.Targets[2].Status != "pending" {
		t.Fatal("different per-target project data was reported as a successful batch", code, calls, report, stderr.String())
	}
	if report.ProjectDataSHA256 == "" || report.ProjectDataBytes <= 0 || report.CompletedOutputBytes != report.Targets[0].OutputBytes {
		t.Fatal("partial batch report lost the verified first target", report)
	}
}

func TestNativeExportCLIExistingOutputsAndParents(t *testing.T) {
	base := t.TempDir()
	source, original := nativeExportCLIInput(t, base)
	file, directory := filepath.Join(base, "file"), filepath.Join(base, "directory")
	if err := os.WriteFile(file, []byte("old result"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(directory, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "keep"), []byte("old attempt"), 0600); err != nil {
		t.Fatal(err)
	}
	checkRejected := func(t *testing.T, output string) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		options, err := parseEditorOptions(nativeExportCLIArgs(source, "all", output))
		if err != nil {
			t.Fatal(err)
		}
		code := runNativeExportCLI(t.Context(), options, &stdout, &stderr, func(context.Context, GameProject, string, string) error {
			t.Fatal("reserved an existing/invalid output")
			return nil
		})
		report := readNativeExportCLIReport(t, stdout.Bytes(), output, false)
		if code != 1 || report.Status != "failed" {
			t.Fatal("existing output accepted", output, code)
		}
	}
	for _, output := range []string{file, directory, source, filepath.Join(base, "missing-parent", "new"), filepath.Join(file, "new")} {
		checkRejected(t, output)
	}
	for path, want := range map[string][]byte{source: original, file: []byte("old result"), filepath.Join(directory, "keep"): []byte("old attempt")} {
		if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, want) {
			t.Fatal("existing data changed", path, err)
		}
	}
	t.Run("existing symlink", func(t *testing.T) {
		link := filepath.Join(base, "dangling")
		if err := os.Symlink(filepath.Join(base, "missing-target"), link); err != nil {
			// Windows may require developer mode or SeCreateSymbolicLinkPrivilege.
			// 1314=ERROR_PRIVILEGE_NOT_HELD; 50=ERROR_NOT_SUPPORTED;
			// 1=ERROR_INVALID_FUNCTION on a filesystem without link support.
			if runtime.GOOS == "windows" && (os.IsPermission(err) || errors.Is(err, syscall.Errno(1314)) || errors.Is(err, syscall.Errno(50)) || errors.Is(err, syscall.Errno(1))) {
				t.Skipf("Windows symlink permission/support unavailable; other output preservation checks already ran: %v", err)
			}
			t.Fatal(err)
		}
		checkRejected(t, link)
		if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
			t.Fatal("output symlink changed", err)
		}
	})
}

func TestNativeExportCLIPartialFailureAndCancellation(t *testing.T) {
	for _, cancelDuringWrite := range []bool{false, true} {
		t.Run(map[bool]string{false: "write failure", true: "cancel second target"}[cancelDuringWrite], func(t *testing.T) {
			base := t.TempDir()
			source, original := nativeExportCLIInput(t, base)
			output := filepath.Join(base, "attempt")
			options, _ := parseEditorOptions(nativeExportCLIArgs(source, "all", output))
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			calls := 0
			var stdout, stderr bytes.Buffer
			code := runNativeExportCLI(ctx, options, &stdout, &stderr, func(ctx context.Context, p GameProject, target, path string) error {
				calls++
				if calls == 1 {
					return writeNativeExportCLIProjectFixture(ctx, p, target, path)
				}
				return writeNativeExport(ctx, path, true, func(w io.Writer) error {
					if _, err := io.WriteString(w, "controlled target payload"); err != nil {
						return err
					}
					if cancelDuringWrite {
						cancel()
						return nil
					}
					return errors.New("controlled mid-write failure")
				})
			})
			report := readNativeExportCLIReport(t, stdout.Bytes(), output, true)
			wantCode, wantStatus := 1, "failed"
			if cancelDuringWrite {
				wantCode, wantStatus = 130, "cancelled"
			}
			if code != wantCode || report.Status != wantStatus || calls != 2 || report.Targets[0].Status != "succeeded" || report.Targets[1].Status != wantStatus || report.Targets[2].Status != "pending" {
				t.Fatal("partial attempt state", code, report, calls)
			}
			if _, err := os.Stat(filepath.Join(output, report.Targets[0].File)); err != nil {
				t.Fatal("completed output removed", err)
			}
			if _, err := os.Stat(filepath.Join(output, report.Targets[1].File)); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("unfinished target committed", err)
			}
			if tmp, _ := filepath.Glob(filepath.Join(output, ".vibereal-export-*")); len(tmp) != 0 {
				t.Fatal("unfinished temporary output leaked", tmp)
			}
			if raw, err := os.ReadFile(source); err != nil || !bytes.Equal(raw, original) {
				t.Fatal("failure changed source", err)
			}
			var retryOut, retryErr bytes.Buffer
			if retry := runNativeExportCLI(t.Context(), options, &retryOut, &retryErr, func(context.Context, GameProject, string, string) error {
				t.Fatal("retried existing attempt")
				return nil
			}); retry != 1 {
				t.Fatal("retry overwrote attempt")
			}
			if saved, err := os.ReadFile(filepath.Join(output, "export-report.json")); err != nil || !bytes.Equal(saved, stdout.Bytes()) {
				t.Fatal("retry altered prior report", err)
			}
		})
	}
}

func TestNativeExportCLICancelBeforeReservation(t *testing.T) {
	base := t.TempDir()
	source, _ := nativeExportCLIInput(t, base)
	output := filepath.Join(base, "attempt")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	var stdout, stderr bytes.Buffer
	code := runEditorCommandWithStartup(ctx, nil, nativeExportCLIArgs(source, "all", output), &stdout, &stderr, rejectEditorStartup(t))
	report := readNativeExportCLIReport(t, stdout.Bytes(), output, false)
	if code != 130 || report.Status != "cancelled" {
		t.Fatal("pre-cancel not honored", code, report)
	}
	if _, err := os.Stat(output); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("pre-cancel reserved output", err)
	}
}

// Cancel when the durable progress report proves that the last artifact is
// complete. This models a termination arriving between the last target and the
// final success acknowledgement without scheduler timing or a sleeping process.
type nativeExportCompletedContext struct {
	context.Context
	reportPath string
}

func (ctx nativeExportCompletedContext) Err() error {
	if err := ctx.Context.Err(); err != nil {
		return err
	}
	raw, err := os.ReadFile(ctx.reportPath)
	if err != nil {
		return nil
	}
	var report nativeExportReport
	if json.Unmarshal(raw, &report) == nil && len(report.Targets) == 1 && report.Targets[0].Status == "succeeded" {
		return context.Canceled
	}
	return nil
}

func TestNativeExportCLICancelAfterLastCompletedTarget(t *testing.T) {
	base := t.TempDir()
	source, _ := nativeExportCLIInput(t, base)
	output := filepath.Join(base, "attempt")
	options, err := parseEditorOptions(nativeExportCLIArgs(source, "windows-amd64", output))
	if err != nil {
		t.Fatal(err)
	}
	ctx := nativeExportCompletedContext{t.Context(), filepath.Join(output, "export-report.json")}
	var stdout, stderr bytes.Buffer
	code := runNativeExportCLI(ctx, options, &stdout, &stderr, func(ctx context.Context, p GameProject, target, path string) error {
		return writeNativeExportCLIProjectFixture(ctx, p, target, path)
	})
	report := readNativeExportCLIReport(t, stdout.Bytes(), output, true)
	if code != 130 || report.Status != "cancelled" || report.Targets[0].Status != "succeeded" || report.Targets[0].SHA256 == "" {
		t.Fatal("late cancellation lost completion or claimed success", code, report)
	}
}

type nativeExportBrokenWriter struct{}

func (nativeExportBrokenWriter) Write([]byte) (int, error) {
	return 0, errors.New("controlled stdout failure")
}

// Inject only after the initial durable report and before the first export.
// This uses an existing context checkpoint, without a production hook or race.
type nativeExportProgressFailureContext struct {
	context.Context
	reportPath    string
	initialReport []byte
	injected      bool
}

func (ctx *nativeExportProgressFailureContext) Err() error {
	if err := ctx.Context.Err(); err != nil {
		return err
	}
	if ctx.injected {
		return nil
	}
	raw, err := os.ReadFile(ctx.reportPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var report nativeExportReport
	if err := json.Unmarshal(raw, &report); err != nil {
		return err
	}
	if report.Status != "running" || len(report.Targets) == 0 || report.Targets[0].Status != "pending" {
		return nil
	}
	ctx.initialReport = bytes.Clone(raw)
	if err := os.Remove(ctx.reportPath); err != nil {
		return err
	}
	if err := os.Mkdir(ctx.reportPath, 0700); err != nil {
		return err
	}
	ctx.injected = true
	return nil
}

func TestNativeExportCLIProgressReportFailureStopsTarget(t *testing.T) {
	base := t.TempDir()
	source, original := nativeExportCLIInput(t, base)
	output := filepath.Join(base, "attempt")
	options, err := parseEditorOptions(nativeExportCLIArgs(source, "all", output))
	if err != nil {
		t.Fatal(err)
	}
	ctx := &nativeExportProgressFailureContext{Context: t.Context(), reportPath: filepath.Join(output, "export-report.json")}
	calls := 0
	var stdout, stderr bytes.Buffer
	code := runNativeExportCLI(ctx, options, &stdout, &stderr, func(context.Context, GameProject, string, string) error {
		calls++
		return errors.New("export must not run after its progress report fails")
	})
	report := readNativeExportCLIReport(t, stdout.Bytes(), output, false)
	if !ctx.injected || len(ctx.initialReport) == 0 || calls != 0 || code != 1 || report.Status != "failed" || stderr.Len() == 0 || len(report.Targets) != 3 {
		t.Fatal("progress failure did not stop before export", code, report, calls, ctx.injected)
	}
	entry := report.Targets[0]
	if entry.Status != "failed" || !strings.Contains(entry.Error, "내보내기 진행 보고서를 저장할 수 없습니다:") || !strings.HasPrefix(report.Error, entry.Error) || entry.SHA256 != "" {
		t.Fatal("terminal progress failure left target running or lost its error", report)
	}
	for _, pending := range report.Targets[1:] {
		if pending.Status != "pending" || pending.Error != "" || pending.SHA256 != "" {
			t.Fatal("progress failure changed a later target", pending)
		}
	}
	digest := sha256.Sum256(original)
	if report.SourceSHA256 != hex.EncodeToString(digest[:]) {
		t.Fatal("progress failure lost source provenance", report)
	}
	if raw, err := os.ReadFile(source); err != nil || !bytes.Equal(raw, original) {
		t.Fatal("progress failure changed source", err)
	}
	entries, err := os.ReadDir(output)
	if err != nil || len(entries) != 1 || entries[0].Name() != "export-report.json" || !entries[0].IsDir() {
		t.Fatal("progress failure created an artifact or leaked temporary output", entries, err)
	}
}

func TestNativeExportCLIReportAndStdoutFailures(t *testing.T) {
	for _, breakReport := range []bool{true, false} {
		t.Run(map[bool]string{true: "report write", false: "stdout write"}[breakReport], func(t *testing.T) {
			base := t.TempDir()
			source, _ := nativeExportCLIInput(t, base)
			output := filepath.Join(base, "attempt")
			options, _ := parseEditorOptions(nativeExportCLIArgs(source, "windows-amd64", output))
			var stdout, stderr bytes.Buffer
			var destination io.Writer = &stdout
			if !breakReport {
				destination = nativeExportBrokenWriter{}
			}
			code := runNativeExportCLI(t.Context(), options, destination, &stderr, func(ctx context.Context, p GameProject, target, path string) error {
				if breakReport {
					reportPath := filepath.Join(output, "export-report.json")
					if err := os.Remove(reportPath); err != nil {
						return err
					}
					if err := os.Mkdir(reportPath, 0700); err != nil {
						return err
					}
				}
				return writeNativeExportCLIProjectFixture(ctx, p, target, path)
			})
			if code != 1 || stderr.Len() == 0 {
				t.Fatal("report/output failure claimed success", code)
			}
			var report nativeExportReport
			if breakReport {
				report = readNativeExportCLIReport(t, stdout.Bytes(), output, false)
			} else {
				raw, err := os.ReadFile(filepath.Join(output, "export-report.json"))
				if err != nil {
					t.Fatal(err)
				}
				report = readNativeExportCLIReport(t, raw, output, true)
			}
			if report.Status != "failed" || report.Error == "" || report.Targets[0].Status != "succeeded" {
				t.Fatal("report lost completed artifact or failure", report)
			}
			if _, err := os.Stat(filepath.Join(output, report.Targets[0].File)); err != nil {
				t.Fatal("diagnostic failure removed artifact", err)
			}
		})
	}
}

func TestNativeExportCLIReadsOneSourceSnapshot(t *testing.T) {
	base := t.TempDir()
	source, original := nativeExportCLIInput(t, base)
	output := filepath.Join(base, "attempt")
	options, _ := parseEditorOptions(nativeExportCLIArgs(source, "all", output))
	initial, err := parseProject(original)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	var stdout, stderr bytes.Buffer
	code := runNativeExportCLI(t.Context(), options, &stdout, &stderr, func(ctx context.Context, p GameProject, target, path string) error {
		calls++
		if !reflect.DeepEqual(p, initial) {
			t.Fatal("batch reread or changed its project snapshot")
		}
		if calls == 1 {
			if err := os.WriteFile(source, []byte("external edit after snapshot"), 0600); err != nil {
				return err
			}
		}
		return writeNativeExportCLIProjectFixture(ctx, p, target, path)
	})
	report := readNativeExportCLIReport(t, stdout.Bytes(), output, true)
	digest := sha256.Sum256(original)
	if code != 0 || calls != 3 || report.SourceSHA256 != hex.EncodeToString(digest[:]) {
		t.Fatal("snapshot provenance changed", code, report, calls)
	}
	// The callback models an external author changing the source, not an export
	// write. The exporter must neither re-read nor restore over that newer file.
	if raw, err := os.ReadFile(source); err != nil || string(raw) != "external edit after snapshot" {
		t.Fatal("export overwrote the external edit", err)
	}
}
