package studioapp

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"
)

const (
	playtestRepairReportLimit  = 100
	playtestRepairMaxReportLen = 2 << 20
)

type playtestRepairRequest struct {
	Project          *GameProject    `json:"project,omitempty"`
	Scene            *Scene          `json:"scene,omitempty"`
	ProjectFunctions []LogicFunction `json:"projectFunctions,omitempty"`
	ReportID         string          `json:"reportId"`
}

func (r *playtestRepairRequest) UnmarshalJSON(raw []byte) error {
	if err := rejectNullFields(raw, "project", "scene", "projectFunctions"); err != nil {
		return err
	}
	type wire playtestRepairRequest
	return decodeRequired(raw, (*wire)(r), "reportId")
}

type playtestRepairResult struct {
	Version         int                  `json:"version"`
	ID              string               `json:"id"`
	Status          string               `json:"status"`
	SourceReportID  string               `json:"sourceReportId"`
	SourceSHA256    string               `json:"sourceSHA256"`
	CandidateSHA256 string               `json:"candidateSHA256"`
	Diagnosis       []playtestDiagnostic `json:"diagnosis"`
	Proposal        Plan                 `json:"proposal"`
	Retest          playtestReport       `json:"retest"`
	CreatedAt       string               `json:"createdAt"`
	Error           string               `json:"error,omitempty"`
}

type storedPlaytestRepairResult struct {
	Version         int                  `json:"version"`
	ID              string               `json:"id"`
	Status          string               `json:"status"`
	SourceReportID  string               `json:"sourceReportId"`
	SourceSHA256    string               `json:"sourceSHA256"`
	CandidateSHA256 string               `json:"candidateSHA256"`
	Diagnosis       []playtestDiagnostic `json:"diagnosis"`
	ProposalSummary string               `json:"proposalSummary"`
	RetestReportID  string               `json:"retestReportId"`
	RetestStatus    string               `json:"retestStatus"`
	CreatedAt       string               `json:"createdAt"`
	Error           string               `json:"error,omitempty"`
}

func (a *studio) loadPlaytestReport(id string) (playtestReport, error) {
	if a.dir == "" || !idPattern.MatchString(id) {
		return playtestReport{}, errors.New("자동 플레이 결과 ID를 확인하세요.")
	}
	path := filepath.Join(a.dir, "playtests", id+".json")
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > playtestMaxReportLen {
		return playtestReport{}, errors.New("저장된 자동 플레이 결과를 찾을 수 없습니다.")
	}
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) > playtestMaxReportLen {
		return playtestReport{}, errors.New("저장된 자동 플레이 결과를 읽을 수 없습니다.")
	}
	var report playtestReport
	if err := json.Unmarshal(raw, &report); err != nil {
		return playtestReport{}, fmt.Errorf("저장된 자동 플레이 결과를 읽을 수 없습니다: %w", err)
	}
	if report.ID != id {
		return playtestReport{}, errors.New("저장된 자동 플레이 결과 형식이 올바르지 않습니다.")
	}
	return report, nil
}

func validatePlaytestReportForRepair(report playtestReport, project GameProject) error {
	_, err := playtestReportDiagnostics(report, project)
	return err
}

func playtestReportDiagnostics(report playtestReport, project GameProject) ([]playtestDiagnostic, error) {
	if report.Version != 2 || report.Plan == nil {
		return nil, errors.New("이전 자동 플레이 결과에는 재현 계획이 없습니다. 검사를 다시 실행하세요.")
	}
	if report.Status != "failed" && report.Status != "error" {
		return nil, errors.New("실패한 자동 플레이 결과만 진단·수정할 수 있습니다.")
	}
	digest := sha256.Sum256(mustJSON(project))
	if report.SourceSHA256 != hex.EncodeToString(digest[:]) {
		return nil, errors.New("검사 이후 프로젝트가 변경되었습니다. 현재 프로젝트에서 자동 플레이를 다시 실행하세요.")
	}
	if err := validatePlaytestPlan(*report.Plan, project, report.LevelID); err != nil {
		return nil, fmt.Errorf("저장된 재현 계획을 다시 검증하지 못했습니다: %w", err)
	}
	if len(report.Steps) > len(report.Plan.Steps) || len(report.Diagnostics) > playtestMaxChecks+1 {
		return nil, errors.New("저장된 자동 플레이 결과의 단계·진단 개수가 올바르지 않습니다.")
	}
	seenAssertions := make([]bool, len(report.Plan.Assertions))
	diagnostics := []playtestDiagnostic{}
	failedAssertions := 0
	for index, step := range report.Steps {
		if step.Step != index+1 || step.Step > len(report.Plan.Steps) {
			return nil, errors.New("저장된 자동 플레이 단계 순서가 올바르지 않습니다.")
		}
		planned := report.Plan.Steps[index]
		keys := slices.Clone(planned.Keys)
		slices.Sort(keys)
		uiActionMatches := step.UIAction == nil && planned.UIAction == nil
		if step.UIAction != nil && planned.UIAction != nil {
			uiActionMatches = *step.UIAction == *planned.UIAction
		}
		if step.Name != planned.Name || !slices.Equal(step.Keys, keys) || step.Jump != planned.Jump || step.Interact != planned.Interact || step.Seconds != planned.Seconds || !uiActionMatches {
			return nil, errors.New("저장된 재현 입력이 원래 계획과 다릅니다.")
		}
		if len(step.Assertions) > playtestMaxChecks {
			return nil, errors.New("저장된 assertion 개수가 한도를 넘었습니다.")
		}
		for _, result := range step.Assertions {
			if result.Assertion.Step != step.Step || !json.Valid(result.Actual) {
				return nil, errors.New("저장된 assertion 결과 형식이 올바르지 않습니다.")
			}
			matched := -1
			for assertionIndex, assertion := range report.Plan.Assertions {
				if assertion.Step == result.Assertion.Step && assertion.Kind == result.Assertion.Kind && assertion.Target == result.Assertion.Target && assertion.Operator == result.Assertion.Operator && bytesJSONEqual(assertion.Expected, result.Assertion.Expected) {
					if !seenAssertions[assertionIndex] {
						matched = assertionIndex
						break
					}
				}
			}
			if matched < 0 {
				return nil, errors.New("저장된 assertion이 재현 계획과 일치하지 않습니다.")
			}
			seenAssertions[matched] = true
			assertion := report.Plan.Assertions[matched]
			passed := playtestEqual(result.Actual, assertion.Expected)
			if assertion.Operator == "ne" {
				passed = !passed
			}
			if result.Passed != passed {
				return nil, errors.New("저장된 assertion 결과가 기대값과 일치하지 않습니다.")
			}
			if !result.Passed {
				failedAssertions++
				copy := result
				diagnostics = append(diagnostics, playtestDiagnostic{Step: step.Step, Phase: "assertion", Message: fmt.Sprintf("%s 검사 %q가 실패했습니다. 기대값 %s, 실제값 %s", assertion.Kind, assertion.Target, strings.TrimSpace(string(assertion.Expected)), strings.TrimSpace(string(result.Actual))), Assertion: &copy, Related: playtestRelatedSources(project, report.LevelID, assertion)})
			}
		}
	}
	if report.Status == "failed" {
		if failedAssertions == 0 || len(report.Steps) != len(report.Plan.Steps) {
			return nil, errors.New("저장된 failed 상태에 실제 assertion 실패가 없습니다.")
		}
		for _, seen := range seenAssertions {
			if !seen {
				return nil, errors.New("저장된 실패 결과에서 일부 assertion 실행을 찾지 못했습니다.")
			}
		}
	} else {
		if report.Error == "" {
			return nil, errors.New("저장된 런타임 오류 설명이 없습니다.")
		}
		runtimeErrors := 0
		allowedPhases := []string{"prepare", "startup", "input", "captureBoundary", "captureBarrier", "simulate", "assertion"}
		for _, diagnostic := range report.Diagnostics {
			if diagnostic.Assertion != nil {
				if diagnostic.Phase != "assertion" || diagnostic.Assertion.Passed {
					return nil, errors.New("저장된 assertion 진단을 확인하세요.")
				}
				continue
			}
			if !slices.Contains(allowedPhases, diagnostic.Phase) || diagnostic.Message == "" || diagnostic.Message != report.Error || len([]rune(diagnostic.Message)) > 1000 || diagnostic.Step > len(report.Plan.Steps) {
				return nil, errors.New("저장된 런타임 진단을 확인하세요.")
			}
			related := []playtestSourceLocation{}
			if diagnostic.Step > 0 {
				for _, assertion := range report.Plan.Assertions {
					if assertion.Step == diagnostic.Step {
						related = append(related, playtestRelatedSources(project, report.LevelID, assertion)...)
					}
				}
			}
			slices.SortFunc(related, func(a, b playtestSourceLocation) int { return strings.Compare(a.Path, b.Path) })
			if len(related) > 32 {
				related = related[:32]
			}
			diagnostics = append(diagnostics, playtestDiagnostic{Step: diagnostic.Step, Phase: diagnostic.Phase, Message: diagnostic.Message, Related: related})
			runtimeErrors++
		}
		if runtimeErrors == 0 {
			return nil, errors.New("저장된 런타임 오류 위치가 없습니다.")
		}
	}
	for _, diagnostic := range report.Diagnostics {
		if diagnostic.Step > len(report.Plan.Steps) || len([]rune(diagnostic.Message)) > 1000 || len(diagnostic.Related) > 32 {
			return nil, errors.New("저장된 진단의 단계·문장·출처 한도를 확인하세요.")
		}
	}
	return diagnostics, nil
}

func bytesJSONEqual(a, b json.RawMessage) bool {
	return playtestEqual(a, b)
}

func playtestRepairPrompt(report playtestReport) string {
	var builder strings.Builder
	builder.WriteString("실제 headless 플레이 검사 실패를 분석하고 최소 변경안을 작성하세요. 실패한 조건과 관련 동작을 요약하고 변경 이유를 변경안 summary에 한국어로 적으세요. Game UI 프로젝트 문맥과 버튼 동작은 읽기 전용 진단 정보입니다. Game UI, 프로젝트 공용 함수 또는 다른 프로젝트 범위는 수정하지 말고 현재 장면 patch만 반환하세요. 사용자 코드·명령·파일·네트워크 기능을 만들지 마세요. 수정했다고 주장하기 전에 같은 재현 계획으로 검사합니다.\n")
	builder.WriteString("검사 요약: ")
	builder.WriteString(strings.TrimSpace(report.Summary))
	builder.WriteString("\n상태: ")
	builder.WriteString(report.Status)
	for _, diagnostic := range report.Diagnostics {
		if builder.Len() > 3000 {
			break
		}
		builder.WriteString(fmt.Sprintf("\n실패 위치: step %d, phase %s. %s", diagnostic.Step, diagnostic.Phase, strings.TrimSpace(diagnostic.Message)))
		if diagnostic.Step > 0 && report.Plan != nil && diagnostic.Step <= len(report.Plan.Steps) {
			step := report.Plan.Steps[diagnostic.Step-1]
			builder.WriteString(fmt.Sprintf(". 재현 입력: keys=%v jump=%t interact=%t seconds=%.1f", step.Keys, step.Jump, step.Interact, step.Seconds))
			if step.UIAction != nil {
				builder.WriteString(fmt.Sprintf(". UI 버튼: 화면 %s, 요소 %s (읽기 전용)", step.UIAction.ScreenID, step.UIAction.NodeID))
			}
		}
		for _, related := range diagnostic.Related {
			if builder.Len() > 3500 {
				break
			}
			builder.WriteString(fmt.Sprintf(". 관련 출처: %s %q (%s, %s)", related.Path, related.Name, related.Kind, related.ActionType))
		}
	}
	runes := []rune(builder.String())
	if len(runes) > 3900 {
		return string(runes[:3900])
	}
	return builder.String()
}

func validatePlaytestRepairProposal(project GameProject, proposal Plan) error {
	if proposal.ProjectFunctions != nil && !reflect.DeepEqual(nonNilProjectFunctions(*proposal.ProjectFunctions), nonNilProjectFunctions(project.ProjectFunctions)) {
		return errors.New("자동 플레이 수정 후보는 프로젝트 공용 함수를 변경할 수 없습니다.")
	}
	sourceScene, err := project.view(project.ActiveLevelID)
	if err != nil {
		return fmt.Errorf("원본 장면의 게임 변수를 확인하지 못했습니다: %w", err)
	}
	if !reflect.DeepEqual(gameScopedPlaytestVariables(sourceScene.Logic), gameScopedPlaytestVariables(proposal.Scene.Logic)) {
		return errors.New("자동 플레이 수정 후보는 프로젝트 공용 게임 변수를 변경할 수 없습니다.")
	}
	if proposal.GameUIEdits != nil && (proposal.GameUIEdits.UIVersion != nil || len(proposal.GameUIEdits.Operations) != 0) {
		return errors.New("자동 플레이 수정 후보는 Game UI를 변경할 수 없습니다.")
	}
	return nil
}

func gameScopedPlaytestVariables(logic *GameplayLogic) []LogicVariable {
	if logic == nil {
		return []LogicVariable{}
	}
	variables := make([]LogicVariable, 0, len(logic.Variables))
	for _, variable := range logic.Variables {
		if variable.Scope == "game" {
			variables = append(variables, variable)
		}
	}
	return variables
}

func (a *studio) runPlaytestRepair(ctx context.Context, project GameProject, report playtestReport, proposal Plan) (playtestRepairResult, error) {
	diagnosis, err := playtestReportDiagnostics(report, project)
	if err != nil {
		return playtestRepairResult{}, err
	}
	if err := validatePlaytestRepairProposal(project, proposal); err != nil {
		return playtestRepairResult{}, err
	}
	candidate, err := project.projectForPlan(proposal)
	if err != nil {
		return playtestRepairResult{}, fmt.Errorf("자동 수정안을 전체 프로젝트에 적용·검증하지 못했습니다: %w", err)
	}
	digest := sha256.Sum256(mustJSON(candidate))
	result := playtestRepairResult{Version: 1, ID: rand.Text(), Status: "retesting", SourceReportID: report.ID, SourceSHA256: report.SourceSHA256, CandidateSHA256: hex.EncodeToString(digest[:]), Diagnosis: diagnosis, Proposal: proposal, CreatedAt: time.Now().UTC().Format(time.RFC3339Nano)}
	retest, runErr := a.runPlaytest(ctx, candidate, report.LevelID, *clonePlaytestPlan(*report.Plan))
	if retest.ID == "" {
		return result, fmt.Errorf("수정안을 같은 계획으로 다시 실행하지 못했습니다: %w", runErr)
	}
	result.Retest = retest
	if runErr != nil {
		result.Status, result.Error = "retest-error", runErr.Error()
	} else if retest.Status == "passed" {
		result.Status = "verified"
	} else {
		result.Status = "still-failing"
	}
	return result, nil
}

func (a *studio) savePlaytestRepairResult(result playtestRepairResult) error {
	if a.dir == "" {
		return errors.New("자동 수정 결과 저장 위치가 없습니다.")
	}
	a.playtestMu.Lock()
	defer a.playtestMu.Unlock()
	directory := filepath.Join(a.dir, "playtest-repairs")
	if err := os.MkdirAll(directory, 0700); err != nil {
		return err
	}
	entries, err := os.ReadDir(directory)
	if err != nil {
		return err
	}
	count := 0
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".json") {
			count++
		}
	}
	if count >= playtestRepairReportLimit {
		return errors.New("저장된 자동 수정 결과가 100개입니다. 결과 파일을 정리한 뒤 다시 실행하세요.")
	}
	proposalSummary := result.Proposal.Summary
	if len([]rune(proposalSummary)) > 1000 {
		proposalSummary = string([]rune(proposalSummary)[:1000]) + "…"
	}
	stored := storedPlaytestRepairResult{Version: result.Version, ID: result.ID, Status: result.Status, SourceReportID: result.SourceReportID, SourceSHA256: result.SourceSHA256, CandidateSHA256: result.CandidateSHA256, Diagnosis: result.Diagnosis, ProposalSummary: proposalSummary, RetestReportID: result.Retest.ID, RetestStatus: result.Retest.Status, CreatedAt: result.CreatedAt, Error: result.Error}
	raw, err := json.MarshalIndent(stored, "", "  ")
	if err != nil {
		return err
	}
	if len(raw) > playtestRepairMaxReportLen {
		return errors.New("자동 수정 결과 크기가 한도를 넘었습니다.")
	}
	return writeAtomicFile(filepath.Join(directory, result.ID+".json"), append(raw, '\n'))
}

func (a *studio) playtestRepairRoute(w http.ResponseWriter, r *http.Request) {
	var request playtestRepairRequest
	if !readSizedBody(w, r, &request, maxProjectFileBytes) {
		return
	}
	report, err := a.loadPlaytestReport(request.ReportID)
	if err != nil {
		failure(w, http.StatusNotFound, err)
		return
	}
	project, levelID, _, err := a.preparePlaytestProject(playtestRequest{Project: request.Project, Scene: request.Scene, ProjectFunctions: request.ProjectFunctions, LevelID: report.LevelID})
	if err != nil {
		failure(w, http.StatusUnprocessableEntity, err)
		return
	}
	if levelID != report.LevelID {
		failure(w, http.StatusUnprocessableEntity, errors.New("검사 결과의 레벨을 찾을 수 없습니다."))
		return
	}
	diagnosis, err := playtestReportDiagnostics(report, project)
	if err != nil {
		failure(w, http.StatusConflict, err)
		return
	}
	report.Diagnostics = diagnosis
	view, err := project.view(levelID)
	if err != nil {
		failure(w, http.StatusUnprocessableEntity, err)
		return
	}
	settings, key, err := a.settings.forRequest()
	if err != nil {
		failure(w, http.StatusUnprocessableEntity, err)
		return
	}
	settings.AgentMode = false
	ctx, cancel := context.WithTimeout(r.Context(), 120*time.Second)
	defer cancel()
	ctx, usageTracker := withAIUsage(ctx, settings)
	proposal, err := a.ai.planSingle(ctx, settings, key, PlanRequest{Prompt: playtestRepairPrompt(report), Scene: view, Project: &project, ProjectFunctions: cloneFunctions(project.ProjectFunctions)})
	proposal.Usage = usageTracker.snapshot()
	if err != nil {
		failureWithUsage(w, http.StatusUnprocessableEntity, err, proposal.Usage)
		return
	}
	result, err := a.runPlaytestRepair(ctx, project, report, proposal)
	if err != nil {
		failure(w, http.StatusUnprocessableEntity, err)
		return
	}
	if result.Retest.ID != "" {
		if err := a.savePlaytestReport(result.Retest); err != nil {
			failure(w, http.StatusInternalServerError, fmt.Errorf("재검사 결과를 저장하지 못했습니다: %w", err))
			return
		}
	}
	if err := a.savePlaytestRepairResult(result); err != nil {
		failure(w, http.StatusInternalServerError, fmt.Errorf("수정 검토 결과를 저장하지 못했습니다: %w", err))
		return
	}
	reply(w, http.StatusOK, result)
}
