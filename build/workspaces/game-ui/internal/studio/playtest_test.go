package studioapp

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"vibereal.studio/editor/internal/enginehost"
)

func TestPlaytestStrictJSON(t *testing.T) {
	valid := `{"version":1,"summary":"열기","steps":[{"name":"대기","keys":[],"jump":false,"interact":false,"seconds":0.1}],"assertions":[{"step":1,"kind":"statusMode","expected":"play"}]}`
	var plan playtestPlan
	if err := json.Unmarshal([]byte(valid), &plan); err != nil {
		t.Fatal("valid playtest plan rejected:", err)
	}
	for name, raw := range map[string]string{
		"unknown request field":      `{"prompt":"x","extra":true}`,
		"duplicate request field":    `{"prompt":"x","prompt":"y"}`,
		"unknown plan field":         strings.Replace(valid, `"summary":"열기"`, `"summary":"열기","extra":true`, 1),
		"unknown step field":         strings.Replace(valid, `"seconds":0.1`, `"seconds":0.1,"extra":true`, 1),
		"irrelevant assertion field": strings.Replace(valid, `"kind":"statusMode"`, `"kind":"statusMode","target":"player"`, 1),
		"null assertion value":       strings.Replace(valid, `"expected":"play"`, `"expected":null`, 1),
	} {
		t.Run(name, func(t *testing.T) {
			if name == "unknown request field" || name == "duplicate request field" {
				var request playtestRequest
				if err := json.Unmarshal([]byte(raw), &request); err == nil {
					t.Fatal("invalid request JSON accepted")
				}
				return
			}
			var invalid playtestPlan
			if err := json.Unmarshal([]byte(raw), &invalid); err == nil {
				t.Fatal("invalid plan JSON accepted")
			}
		})
	}
}

func playtestFixture() (GameProject, playtestPlan) {
	project := authoringProject()
	logic := project.Levels[0].Scene.Logic
	logic.Variables = append(logic.Variables, LogicVariable{ID: "ready", Name: "준비", Scope: "level", Type: "boolean", Initial: json.RawMessage(`false`)})
	logic.Rules = append(logic.Rules, authoringRule("mark-ready", LogicAction{Type: "set", Variable: "level:ready", Value: json.RawMessage(`true`)}))
	plan := playtestPlan{Version: playtestPlanVersion, Summary: "시작 행동과 플레이 상태 확인", Steps: []playtestStep{{Name: "시작 대기", Keys: []string{}, Seconds: .1}}, Assertions: []playtestAssertion{
		{Step: 1, Kind: "variable", Target: "level:ready", Operator: "eq", Expected: json.RawMessage(`true`)},
		{Step: 1, Kind: "statusMode", Expected: json.RawMessage(`"play"`)},
		{Step: 1, Kind: "actorExists", Target: "player", Expected: json.RawMessage(`true`)},
	}}
	return project, plan
}

func TestPlaytestPlanValidationBoundsAndTypes(t *testing.T) {
	project, valid := playtestFixture()
	if err := project.validate(); err != nil {
		t.Fatal("fixture project invalid:", err)
	}
	if err := validatePlaytestPlan(valid, project, project.ActiveLevelID); err != nil {
		t.Fatal("valid plan rejected:", err)
	}
	for name, mutate := range map[string]func(*playtestPlan){
		"unavailable key": func(p *playtestPlan) { p.Steps[0].Keys = []string{"KeyQ"} },
		"too long":        func(p *playtestPlan) { p.Steps[0].Seconds = 5.1 },
		"wrong variable type": func(p *playtestPlan) {
			p.Assertions[0].Expected = json.RawMessage(`"true"`)
		},
		"null variable":          func(p *playtestPlan) { p.Assertions[0].Expected = json.RawMessage(`null`) },
		"missing actor":          func(p *playtestPlan) { p.Assertions[2].Target = "missing" },
		"missing assertion step": func(p *playtestPlan) { p.Assertions[0].Step = 2 },
	} {
		t.Run(name, func(t *testing.T) {
			plan := valid
			plan.Steps = append([]playtestStep(nil), valid.Steps...)
			plan.Assertions = append([]playtestAssertion(nil), valid.Assertions...)
			mutate(&plan)
			if err := validatePlaytestPlan(plan, project, project.ActiveLevelID); err == nil {
				t.Fatal("invalid playtest plan accepted")
			}
		})
	}
}

func TestPlaytestRunsIsolatedHeadlessChildAndSavesReport(t *testing.T) {
	project, plan := playtestFixture()
	if err := project.validate(); err != nil {
		t.Fatal(err)
	}
	before := mustJSON(project)
	app := &studio{hostEngine: enginehost.New(playbackEngineConfig()), dir: t.TempDir()}
	t.Cleanup(func() { app.hostEngine.Close() })
	report, err := app.runPlaytest(context.Background(), project, project.ActiveLevelID, plan)
	if err != nil {
		t.Fatal("headless child run failed:", err, report)
	}
	if report.Status != "passed" || report.ID == "" || report.SourceSHA256 == "" || len(report.Steps) != 1 || len(report.Steps[0].Assertions) != 3 {
		t.Fatalf("unexpected playtest result: %+v", report)
	}
	for _, assertion := range report.Steps[0].Assertions {
		if !assertion.Passed {
			t.Fatalf("playtest assertion failed: %+v", assertion)
		}
	}
	if string(before) != string(mustJSON(project)) {
		t.Fatal("headless playtest mutated the authored project")
	}
	if err := app.savePlaytestReport(report); err != nil {
		t.Fatal("saving report failed:", err)
	}
	entries, err := os.ReadDir(filepath.Join(app.dir, "playtests"))
	if err != nil || len(entries) != 1 {
		t.Fatalf("report directory is not bounded/persisted: entries=%d err=%v", len(entries), err)
	}
	raw, err := os.ReadFile(filepath.Join(app.dir, "playtests", report.ID+".json"))
	if err != nil || len(raw) > playtestMaxReportLen || strings.Contains(string(raw), "적 본체") || !json.Valid(raw) {
		t.Fatalf("report contains unexpected source data or invalid JSON: bytes=%d err=%v", len(raw), err)
	}
}

func TestPlaytestRunRouteReportsProviderTokenUsage(t *testing.T) {
	project, plan := playtestFixture()
	planJSON, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	app := &studio{
		hostEngine: enginehost.New(playbackEngineConfig()), dir: t.TempDir(),
		settings: &preferences{vault: memoryVault{"fixture-ref": "fixture-key"}, value: SavedSettings{Settings: Settings{Provider: "openai", Model: "fixture", Endpoint: "https://fixture.invalid"}, SecretRef: "fixture-ref"}},
		ai: &remoteAI{client: &http.Client{Transport: expressionTransport(func(*http.Request) (*http.Response, error) {
			return aiUsageResponse(t, "openai", string(planJSON), 23, 8), nil
		})}},
	}
	t.Cleanup(func() { app.hostEngine.Close() })
	requestBody, err := json.Marshal(playtestRequest{Project: &project, Prompt: "게임 시작 조건을 확인해 줘"})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/playtest/run", bytes.NewReader(requestBody))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	app.playtestRunRoute(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("playtest route failed: %d %s", response.Code, response.Body.String())
	}
	var report playtestReport
	if err := json.Unmarshal(response.Body.Bytes(), &report); err != nil || report.Status != "passed" || report.Usage == nil || report.Usage.Provider != "openai" || report.Usage.TokenStatus != "reported" || report.Usage.InputTokens == nil || *report.Usage.InputTokens != 23 || report.Usage.OutputTokens == nil || *report.Usage.OutputTokens != 8 {
		t.Fatalf("playtest response omitted provider usage: report=%+v err=%v", report, err)
	}
	loaded, err := app.loadPlaytestReport(report.ID)
	if err != nil || loaded.Usage == nil || loaded.Usage.TotalTokens == nil || *loaded.Usage.TotalTokens != 31 {
		t.Fatalf("saved playtest report omitted provider usage: report=%+v err=%v", loaded.Usage, err)
	}
}

func TestPlaytestRunRouteReturnsUsageWhenGeneratedPlanIsRejected(t *testing.T) {
	project, _ := playtestFixture()
	app := &studio{
		dir:      t.TempDir(),
		settings: &preferences{vault: memoryVault{"fixture-ref": "fixture-key"}, value: SavedSettings{Settings: Settings{Provider: "openai", Model: "fixture", Endpoint: "https://fixture.invalid"}, SecretRef: "fixture-ref"}},
		ai: &remoteAI{client: &http.Client{Transport: expressionTransport(func(*http.Request) (*http.Response, error) {
			return aiUsageResponse(t, "openai", `{"summary":"invalid playtest plan"}`, 16, 3), nil
		})}},
	}
	requestBody, err := json.Marshal(playtestRequest{Project: &project, Prompt: "게임 시작 조건을 확인해 줘"})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/playtest/run", bytes.NewReader(requestBody))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	app.playtestRunRoute(response, request)
	var result struct {
		Error string          `json:"error"`
		Usage *aiUsageSummary `json:"usage"`
	}
	if response.Code != http.StatusUnprocessableEntity || json.Unmarshal(response.Body.Bytes(), &result) != nil || result.Error == "" || result.Usage == nil || result.Usage.TokenStatus != "reported" || result.Usage.InputTokens == nil || *result.Usage.InputTokens != 16 || result.Usage.OutputTokens == nil || *result.Usage.OutputTokens != 3 {
		t.Fatalf("rejected generated plan lost its token usage: status=%d result=%+v body=%s", response.Code, result, response.Body.String())
	}
}

func TestPlaytestRepairExplainsFailureAndRetestsSamePlan(t *testing.T) {
	project, plan := playtestFixture()
	project.Levels[0].Scene.Logic.Rules[1].Actions[0].Value = json.RawMessage(`false`)
	if err := project.validate(); err != nil {
		t.Fatal("failing fixture project invalid:", err)
	}
	app := &studio{hostEngine: enginehost.New(playbackEngineConfig()), dir: t.TempDir()}
	t.Cleanup(func() { app.hostEngine.Close() })
	failed, err := app.runPlaytest(context.Background(), project, project.ActiveLevelID, plan)
	if err != nil || failed.Status != "failed" || failed.Version != 2 || failed.Plan == nil || len(failed.Diagnostics) != 1 {
		t.Fatal("expected a replayable assertion failure:", failed, err)
	}
	if len(failed.Diagnostics[0].Related) != 1 || !strings.Contains(failed.Diagnostics[0].Related[0].Path, "/rules/mark-ready/actions/0") {
		t.Fatal("failed variable assertion did not point to its authored action:", failed.Diagnostics)
	}
	if err := app.savePlaytestReport(failed); err != nil {
		t.Fatal("save failing report:", err)
	}
	loaded, err := app.loadPlaytestReport(failed.ID)
	if err != nil || validatePlaytestReportForRepair(loaded, project) != nil {
		t.Fatal("saved failure was not safe to replay:", err)
	}
	view, err := project.view(project.ActiveLevelID)
	if err != nil {
		t.Fatal(err)
	}
	view.Logic.Rules[1].Actions[0].Value = json.RawMessage(`true`)
	proposal := Plan{Scene: view, Summary: "준비 변수를 참으로 설정합니다."}
	result, err := app.runPlaytestRepair(context.Background(), project, loaded, proposal)
	if err != nil || result.Status != "verified" || result.Retest.Status != "passed" || result.SourceReportID != failed.ID {
		t.Fatal("repair candidate did not pass the same plan:", result, err)
	}
	if !reflect.DeepEqual(*result.Retest.Plan, plan) {
		t.Fatal("repair did not replay the original input/assertion plan:", result.Retest.Plan)
	}
	if err := app.savePlaytestReport(result.Retest); err != nil {
		t.Fatal("save retest report:", err)
	}
	if err := app.savePlaytestRepairResult(result); err != nil {
		t.Fatal("save repair proposal and diagnosis:", err)
	}
	if string(project.Levels[0].Scene.Logic.Rules[1].Actions[0].Value) != "false" {
		t.Fatal("repair candidate modified the source project")
	}
}

func TestPlaytestRepairRouteUsesBoundedAIPlanAndStoresCandidate(t *testing.T) {
	project, plan := playtestFixture()
	project.Levels[0].Scene.Logic.Rules[1].Actions[0].Value = json.RawMessage(`false`)
	failedApp := &studio{hostEngine: enginehost.New(playbackEngineConfig()), dir: t.TempDir()}
	t.Cleanup(func() { failedApp.hostEngine.Close() })
	failed, err := failedApp.runPlaytest(context.Background(), project, project.ActiveLevelID, plan)
	if err != nil || failed.Status != "failed" {
		t.Fatal("setup failure was not reproduced:", failed, err)
	}
	if err := failedApp.savePlaytestReport(failed); err != nil {
		t.Fatal(err)
	}
	view, err := project.view(project.ActiveLevelID)
	if err != nil {
		t.Fatal(err)
	}
	logic := cloneLogic(view.Logic)
	logic.Rules[1].Actions[0].Value = json.RawMessage(`true`)
	modelPatch := projectFunctionAIPatch(t, logic, project.ProjectFunctions)
	calls := 0
	app := &studio{hostEngine: enginehost.New(playbackEngineConfig()), dir: failedApp.dir,
		settings: &preferences{value: SavedSettings{Settings: Settings{Provider: "ollama", Model: "fixture", Endpoint: "http://127.0.0.1:11434", ContextScope: aiContextScopeCurrent}}},
		ai: &remoteAI{client: &http.Client{Transport: expressionTransport(func(request *http.Request) (*http.Response, error) {
			calls++
			var body struct {
				Messages []Turn `json:"messages"`
				Format   any    `json:"format"`
			}
			if request.URL.Path != "/api/chat" || json.NewDecoder(request.Body).Decode(&body) != nil || len(body.Messages) != 2 || body.Format == nil {
				t.Fatal("repair did not use the structured Ollama scene-edit request")
			}
			if !strings.Contains(body.Messages[1].Content, "level:ready") || !strings.Contains(body.Messages[1].Content, "/rules/mark-ready/actions/0") {
				t.Fatal("repair prompt omitted failed value and authored source location", body.Messages[1].Content)
			}
			return aiUsageResponse(t, "ollama", modelPatch, 31, 7), nil
		})}},
	}
	t.Cleanup(func() { app.hostEngine.Close() })
	requestBody, err := json.Marshal(playtestRepairRequest{Project: &project, ReportID: failed.ID})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/playtest/repair", bytes.NewReader(requestBody))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	app.playtestRepairRoute(response, request)
	if response.Code != http.StatusOK || calls != 1 {
		t.Fatalf("repair endpoint failed: status=%d calls=%d body=%s", response.Code, calls, response.Body.String())
	}
	var result playtestRepairResult
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || result.Status != "verified" || result.Retest.Status != "passed" || result.SourceReportID != failed.ID {
		t.Fatalf("repair endpoint did not return a verified, reviewable candidate: %+v err=%v", result, err)
	}
	if result.Proposal.Usage == nil || result.Proposal.Usage.Provider != "ollama" || result.Proposal.Usage.TokenStatus != "reported" || result.Proposal.Usage.InputTokens == nil || *result.Proposal.Usage.InputTokens != 31 || result.Proposal.Usage.OutputTokens == nil || *result.Proposal.Usage.OutputTokens != 7 {
		t.Fatalf("repair result omitted local provider usage: %+v", result.Proposal.Usage)
	}
	if string(project.Levels[0].Scene.Logic.Rules[1].Actions[0].Value) != "false" {
		t.Fatal("repair endpoint modified the source project")
	}
}

func TestPreparePlaytestSceneKeepsEmptyProjectFunctionLibrary(t *testing.T) {
	app := &studio{}
	scene := sample()
	scene.Version = 12
	scene.Logic = emptyRuntimeLogic()
	project, _, _, err := app.preparePlaytestProject(playtestRequest{Scene: &scene})
	if err != nil {
		t.Fatal("scene-only playtest should retain the empty shared library:", err)
	}
	if project.ProjectFunctions == nil {
		t.Fatal("scene-only playtest lost its format-required projectFunctions array")
	}
}
