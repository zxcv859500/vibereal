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
	uiPlan := strings.Replace(valid, `"seconds":0.1`, `"seconds":0.1,"uiAction":{"screenId":"title","nodeId":"start"}`, 1)
	uiPlan = strings.Replace(uiPlan, `"kind":"statusMode","expected":"play"`, `"kind":"uiPhase","expected":"playing"`, 1)
	if err := json.Unmarshal([]byte(uiPlan), &plan); err != nil || plan.Steps[0].UIAction == nil || plan.Assertions[0].Kind != "uiPhase" {
		t.Fatal("bounded UI playtest plan rejected:", err)
	}
	nullUIPlan := strings.Replace(uiPlan, `"uiAction":{"screenId":"title","nodeId":"start"}`, `"uiAction":null`, 1)
	if err := json.Unmarshal([]byte(nullUIPlan), &plan); err != nil || plan.Steps[0].UIAction != nil {
		t.Fatal("strict-schema null UI action rejected:", err)
	}
	for name, raw := range map[string]string{
		"unknown request field":      `{"prompt":"x","extra":true}`,
		"duplicate request field":    `{"prompt":"x","prompt":"y"}`,
		"unknown plan field":         strings.Replace(valid, `"summary":"열기"`, `"summary":"열기","extra":true`, 1),
		"unknown step field":         strings.Replace(valid, `"seconds":0.1`, `"seconds":0.1,"extra":true`, 1),
		"unknown UI action field":    strings.Replace(uiPlan, `"nodeId":"start"`, `"nodeId":"start","extra":true`, 1),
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

func playtestRepairAIPatch(t *testing.T, logic *GameplayLogic, projectFunctions []LogicFunction) string {
	t.Helper()
	raw, err := json.Marshal(fields{
		"summary": "현재 장면 규칙을 수정했습니다.", "logic": logic, "name": nil, "theme": nil, "goal": nil, "speed": nil,
		"gravity": nil, "mode": nil, "seconds": nil, "removeIds": []string{}, "upsert": []Object{}, "clearBodies": []string{},
		"componentEdits": []ComponentEdit{}, "transformEdits": []TransformEdit{}, "projectFunctions": nonNilProjectFunctions(projectFunctions), "gameUIEdits": nil,
	})
	if err != nil {
		t.Fatal("encode scene-only repair patch:", err)
	}
	return string(raw)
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
	uiProject, uiPlan := playtestUIFixture(t)
	if err := validatePlaytestPlan(uiPlan, uiProject, "a"); err != nil {
		t.Fatal("valid UI action plan rejected:", err)
	}
	cloned := clonePlaytestPlan(uiPlan)
	cloned.Steps[0].UIAction.NodeID = "changed"
	if uiPlan.Steps[0].UIAction.NodeID != "start" {
		t.Fatal("cloned playtest plan retained a mutable UI action pointer")
	}
	uiPlan.Steps[0].UIAction.NodeID = "missing"
	if err := validatePlaytestPlan(uiPlan, uiProject, "a"); err == nil {
		t.Fatal("unknown UI button accepted")
	}
}

func playtestUIFixture(t *testing.T) (GameProject, playtestPlan) {
	t.Helper()
	project := gameUITestProject(t)
	project.UI.Version = 2
	project.UI.Screens[1].Levels = []string{"a"}
	start := uiActionButton(t, &project.UI.Screens[0])
	start.OnClick = &GameUIOnClick{Kind: "intent", Intent: "newGame"}
	var increment *GameUINode
	for i := range project.UI.Screens[1].Nodes {
		if project.UI.Screens[1].Nodes[i].ID == "increment" {
			increment = &project.UI.Screens[1].Nodes[i]
		}
	}
	if increment == nil {
		t.Fatal("fixture has no HUD increment button")
	}
	increment.OnClick = &GameUIOnClick{Kind: "actions", Actions: []LogicAction{{Type: "add", Variable: "game:coins", Value: json.RawMessage(`10`)}}}
	plan := playtestPlan{Version: playtestPlanVersion, Summary: "타이틀 버튼과 HUD 버튼 확인", Steps: []playtestStep{
		{Name: "게임 시작", Keys: []string{}, Seconds: .1, UIAction: &playtestUIAction{ScreenID: "title", NodeID: "start"}},
		{Name: "코인 버튼", Keys: []string{}, Seconds: .1, UIAction: &playtestUIAction{ScreenID: "hud", NodeID: "increment"}},
	}, Assertions: []playtestAssertion{
		{Step: 1, Kind: "uiPhase", Expected: json.RawMessage(`"playing"`)},
		{Step: 2, Kind: "variable", Target: "game:coins", Operator: "eq", Expected: json.RawMessage(`10`)},
		{Step: 2, Kind: "uiPhase", Expected: json.RawMessage(`"playing"`)},
	}}
	return project, plan
}

func TestPlaytestRunsGameUIButtonsInIsolatedHeadlessChild(t *testing.T) {
	project, plan := playtestUIFixture(t)
	if err := project.validate(); err != nil {
		t.Fatal("UI playtest fixture invalid:", err)
	}
	if err := validatePlaytestPlan(plan, project, "a"); err != nil {
		t.Fatal("UI playtest plan rejected:", err)
	}
	before := mustJSON(project)
	app := &studio{hostEngine: enginehost.New(playbackEngineConfig()), dir: t.TempDir()}
	t.Cleanup(func() { app.hostEngine.Close() })
	prepared, levelID, _, err := app.preparePlaytestProject(playtestRequest{Project: &project})
	if err != nil || prepared.UI == nil || levelID != "a" {
		t.Fatalf("UI project was not prepared for headless playtest: level=%q err=%v", levelID, err)
	}
	report, err := app.runPlaytest(context.Background(), project, levelID, plan)
	if err != nil || report.Status != "passed" || len(report.Steps) != 2 || report.SourceSHA256 == "" {
		t.Fatalf("headless UI playtest failed: report=%+v err=%v", report, err)
	}
	for index, step := range report.Steps {
		if step.UIAction == nil || step.UIAction.NodeID != plan.Steps[index].UIAction.NodeID {
			t.Fatalf("step %d did not preserve its bounded UI action: %+v", index+1, step)
		}
		for _, result := range step.Assertions {
			if !result.Passed {
				t.Fatalf("UI assertion failed: %+v", result)
			}
		}
	}
	if !bytes.Equal(before, mustJSON(project)) {
		t.Fatal("headless UI playtest mutated the authored project")
	}
	plan.Assertions[1].Expected = json.RawMessage(`11`)
	failed, err := app.runPlaytest(context.Background(), project, levelID, plan)
	if err != nil || failed.Status != "failed" || len(failed.Diagnostics) == 0 {
		t.Fatalf("UI action failure was not reported: report=%+v err=%v", failed, err)
	}
	foundUIAction := false
	for _, related := range failed.Diagnostics[0].Related {
		if related.Path == "ui/screens/hud/nodes/increment/onClick/actions/0" {
			foundUIAction = true
		}
	}
	if !foundUIAction {
		t.Fatalf("failed UI variable assertion omitted its authored button action: %+v", failed.Diagnostics[0].Related)
	}
}

func TestPlaytestRouteGeneratesAndRunsPlanFromGameUIButtonCatalog(t *testing.T) {
	project, plan := playtestUIFixture(t)
	planJSON, err := json.Marshal(plan)
	if err != nil {
		t.Fatal("marshal UI plan:", err)
	}
	app := &studio{
		hostEngine: enginehost.New(playbackEngineConfig()), dir: t.TempDir(),
		settings: &preferences{vault: memoryVault{"fixture-ref": "fixture-key"}, value: SavedSettings{Settings: Settings{Provider: "openai", Model: "fixture", Endpoint: "https://fixture.invalid", TrustedEndpoint: "https://fixture.invalid"}, SecretRef: "fixture-ref"}},
		ai: &remoteAI{client: &http.Client{Transport: expressionTransport(func(request *http.Request) (*http.Response, error) {
			if request.URL.Path != "/responses" {
				t.Fatalf("unexpected AI endpoint %q", request.URL.Path)
			}
			var body map[string]any
			if json.NewDecoder(request.Body).Decode(&body) != nil {
				t.Fatal("decode UI plan request")
			}
			input, _ := body["input"].(string)
			textSchema, _ := json.Marshal(body["text"])
			if !strings.Contains(input, `"screenId":"title"`) || !strings.Contains(input, `"nodeId":"start"`) || !bytes.Contains(textSchema, []byte(`"uiAction"`)) || !bytes.Contains(textSchema, []byte(`"uiPhase"`)) {
				t.Fatal("AI plan request omitted the bounded UI button catalog or schema fields")
			}
			return aiUsageResponse(t, "openai", string(planJSON), 19, 6), nil
		})}},
	}
	t.Cleanup(func() { app.hostEngine.Close() })
	body, err := json.Marshal(playtestRequest{Project: &project, Prompt: "시작 버튼을 누른 뒤 게임 화면이 표시되는지 검사해 줘"})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/playtest/run", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	app.playtestRunRoute(response, request)
	var report playtestReport
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &report) != nil || report.Status != "passed" || report.Usage == nil || report.Usage.InputTokens == nil || *report.Usage.InputTokens != 19 {
		t.Fatalf("generated UI playtest failed: status=%d report=%+v body=%s", response.Code, report, response.Body.String())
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
		settings: &preferences{vault: memoryVault{"fixture-ref": "fixture-key"}, value: SavedSettings{Settings: Settings{Provider: "openai", Model: "fixture", Endpoint: "https://fixture.invalid", TrustedEndpoint: "https://fixture.invalid"}, SecretRef: "fixture-ref"}},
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
		settings: &preferences{vault: memoryVault{"fixture-ref": "fixture-key"}, value: SavedSettings{Settings: Settings{Provider: "openai", Model: "fixture", Endpoint: "https://fixture.invalid", TrustedEndpoint: "https://fixture.invalid"}, SecretRef: "fixture-ref"}},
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
	modelPatch := playtestRepairAIPatch(t, logic, project.ProjectFunctions)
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

func TestPlaytestRepairRouteUsesReadOnlyGameUIContext(t *testing.T) {
	project, _ := playtestUIFixture(t)
	logic := cloneLogic(project.Levels[0].Scene.Logic)
	logic.Variables = append(logic.Variables, LogicVariable{ID: "ready", Name: "준비", Scope: "level", Type: "boolean", Initial: json.RawMessage(`false`)})
	logic.Rules = append(logic.Rules, authoringRule("mark-ready", LogicAction{Type: "set", Variable: "level:ready", Value: json.RawMessage(`false`)}))
	project.Levels[0].Scene.Logic = logic
	plan := playtestPlan{Version: playtestPlanVersion, Summary: "시작 버튼으로 준비 상태 확인", Steps: []playtestStep{{Name: "게임 시작", Keys: []string{}, Seconds: .1, UIAction: &playtestUIAction{ScreenID: "title", NodeID: "start"}}}, Assertions: []playtestAssertion{
		{Step: 1, Kind: "variable", Target: "level:ready", Operator: "eq", Expected: json.RawMessage(`true`)},
		{Step: 1, Kind: "uiPhase", Expected: json.RawMessage(`"playing"`)},
	}}
	if err := project.validate(); err != nil {
		t.Fatal("Game UI repair fixture invalid:", err)
	}
	uiBefore := mustJSON(project.UI)
	failedApp := &studio{hostEngine: enginehost.New(playbackEngineConfig()), dir: t.TempDir()}
	t.Cleanup(func() { failedApp.hostEngine.Close() })
	failed, err := failedApp.runPlaytest(context.Background(), project, project.ActiveLevelID, plan)
	if err != nil || failed.Status != "failed" || len(failed.Steps) != 1 || failed.Steps[0].UIAction == nil {
		t.Fatalf("setup did not reproduce a failed UI-button playtest: report=%+v err=%v", failed, err)
	}
	if err := failedApp.savePlaytestReport(failed); err != nil {
		t.Fatal("save failed UI report:", err)
	}
	view, err := project.view(project.ActiveLevelID)
	if err != nil {
		t.Fatal("read UI project scene:", err)
	}
	proposalLogic := cloneLogic(view.Logic)
	proposalLogic.Rules[len(proposalLogic.Rules)-1].Actions[0].Value = json.RawMessage(`true`)
	modelPatch := playtestRepairAIPatch(t, proposalLogic, project.ProjectFunctions)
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
				t.Fatal("UI repair did not use the structured Ollama request")
			}
			input := body.Messages[1].Content
			for _, expected := range []string{"게임 UI 제작 문맥", "title", "start", "UI 버튼: 화면 title, 요소 start (읽기 전용)", "/rules/mark-ready/actions/0"} {
				if !strings.Contains(input, expected) {
					t.Fatalf("UI repair input omitted %q: %s", expected, input)
				}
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
		t.Fatalf("UI repair endpoint failed: status=%d calls=%d body=%s", response.Code, calls, response.Body.String())
	}
	var result playtestRepairResult
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || result.Status != "verified" || result.Retest.Status != "passed" || result.Proposal.GameUIEdits != nil || result.Proposal.ProjectFunctions == nil || !reflect.DeepEqual(nonNilProjectFunctions(*result.Proposal.ProjectFunctions), nonNilProjectFunctions(project.ProjectFunctions)) {
		t.Fatalf("UI repair did not return a scene-only verified candidate: %+v err=%v", result, err)
	}
	if !bytes.Equal(uiBefore, mustJSON(project.UI)) {
		t.Fatal("UI-aware scene repair mutated Game UI")
	}
	if string(project.Levels[0].Scene.Logic.Rules[len(project.Levels[0].Scene.Logic.Rules)-1].Actions[0].Value) != "false" {
		t.Fatal("UI-aware scene repair mutated source project logic")
	}
}

func TestPlaytestRepairRejectsProjectScopeEdits(t *testing.T) {
	version := 2
	project, _ := playtestFixture()
	scene, err := project.view(project.ActiveLevelID)
	if err != nil {
		t.Fatal("read source scene:", err)
	}
	changedFunctions := append([]LogicFunction(nil), project.ProjectFunctions...)
	changedFunctions = append(changedFunctions, LogicFunction{ID: "unexpected"})
	for name, proposal := range map[string]Plan{
		"shared functions":  {Scene: scene, ProjectFunctions: &changedFunctions},
		"game UI version":   {Scene: scene, GameUIEdits: &GameUIEditPatch{UIVersion: &version, Operations: []GameUIEdit{}}},
		"game UI operation": {Scene: scene, GameUIEdits: &GameUIEditPatch{Operations: []GameUIEdit{{Type: "buttonClear", ScreenID: "title", NodeID: "start"}}}},
	} {
		t.Run(name, func(t *testing.T) {
			if err := validatePlaytestRepairProposal(project, proposal); err == nil {
				t.Fatal("project-scope edit was accepted")
			}
		})
	}
	if err := validatePlaytestRepairProposal(project, Plan{Scene: scene, ProjectFunctions: &project.ProjectFunctions, GameUIEdits: &GameUIEditPatch{Operations: []GameUIEdit{}}}); err != nil {
		t.Fatalf("empty UI no-op should preserve the project: %v", err)
	}
}

func TestPlaytestRepairRejectsGameVariableEditsAcrossLevels(t *testing.T) {
	project, _ := playtestFixture()
	shared := LogicVariable{ID: "score", Name: "점수", Scope: "game", Type: "number", Initial: json.RawMessage(`0`)}
	project.Levels[0].Scene.Logic.Variables = append(project.Levels[0].Scene.Logic.Variables, shared)
	second := project.Levels[0]
	second.ID = "next"
	second.Scene = clonePrefabScene(project.Levels[0].Scene)
	second.Scene.Name = "다음 레벨"
	project.Levels = append(project.Levels, second)
	if err := project.validate(); err != nil {
		t.Fatal("multi-level shared-variable fixture invalid:", err)
	}
	scene, err := project.view(project.ActiveLevelID)
	if err != nil {
		t.Fatal("read source scene:", err)
	}
	cases := map[string]func(*GameplayLogic){
		"change": func(logic *GameplayLogic) { logic.Variables[len(logic.Variables)-1].Initial = json.RawMessage(`1`) },
		"remove": func(logic *GameplayLogic) { logic.Variables = logic.Variables[:len(logic.Variables)-1] },
		"add": func(logic *GameplayLogic) {
			logic.Variables = append(logic.Variables, LogicVariable{ID: "lives", Name: "생명", Scope: "game", Type: "number", Initial: json.RawMessage(`3`)})
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			candidate := scene
			candidate.Logic = cloneLogic(scene.Logic)
			mutate(candidate.Logic)
			if err := validatePlaytestRepairProposal(project, Plan{Scene: candidate}); err == nil {
				t.Fatal("repair accepted a shared game-variable edit")
			}
		})
	}
	allowed := scene
	allowed.Logic = cloneLogic(scene.Logic)
	allowed.Logic.Variables[0].Name = "장면 전용 이름 변경"
	if err := validatePlaytestRepairProposal(project, Plan{Scene: allowed}); err != nil {
		t.Fatalf("current-level variable edit should remain available: %v", err)
	}
}

func TestPlaytestRepairFromMultiLevelBrowserSceneKeepsFailureHash(t *testing.T) {
	browserProject := browserMultiLevelFixture(t)
	browserProject.Levels[0].Scene.Logic = emptyRuntimeLogic()
	browserProject.Levels[0].Scene.Logic.Variables = []LogicVariable{{ID: "ready", Name: "준비", Scope: "level", Type: "boolean", Initial: json.RawMessage(`false`)}}
	secondLevel := browserProject.Levels[0]
	secondLevel.ID = "level-next"
	secondLevel.Scene.Name = "다음 레벨"
	browserProject.Levels = append(browserProject.Levels, secondLevel)
	plan := playtestPlan{Version: playtestPlanVersion, Summary: "준비 상태 확인", Steps: []playtestStep{{Name: "시작 대기", Keys: []string{}, Seconds: .1}}, Assertions: []playtestAssertion{
		{Step: 1, Kind: "variable", Target: "level:ready", Operator: "eq", Expected: json.RawMessage(`true`)},
		{Step: 1, Kind: "statusMode", Expected: json.RawMessage(`"play"`)},
	}}
	if err := browserProject.validate(); err != nil {
		t.Fatal("multi-level browser fixture invalid:", err)
	}
	app := &studio{hostEngine: enginehost.New(playbackEngineConfig()), dir: t.TempDir()}
	t.Cleanup(func() { app.hostEngine.Close() })
	fullReport, err := app.runPlaytest(context.Background(), browserProject, browserProject.ActiveLevelID, plan)
	if err != nil || fullReport.Status != "failed" {
		t.Fatalf("full-project failure was not reproduced: report=%+v err=%v", fullReport, err)
	}
	activeScene, err := browserProject.view(browserProject.ActiveLevelID)
	if err != nil {
		t.Fatal("read active browser scene:", err)
	}
	sceneProject, levelID, _, err := app.preparePlaytestProject(playtestRequest{Scene: &activeScene})
	if err != nil {
		t.Fatal("prepare scene-only browser request:", err)
	}
	if _, err := playtestReportDiagnostics(fullReport, sceneProject); err == nil || !strings.Contains(err.Error(), "프로젝트가 변경") {
		t.Fatalf("full-project report should reproduce the old scene-only repair hash mismatch: %v", err)
	}
	sceneReport, err := app.runPlaytest(context.Background(), sceneProject, levelID, plan)
	if err != nil || sceneReport.Status != "failed" {
		t.Fatalf("scene-only browser failure was not reproduced: report=%+v err=%v", sceneReport, err)
	}
	if _, err := playtestReportDiagnostics(sceneReport, sceneProject); err != nil {
		t.Fatalf("scene-only repair context did not match its failed multi-level browser scene: %v", err)
	}
}

func TestPlaytestRepairRejectsMismatchedReportedUIAction(t *testing.T) {
	project, plan := playtestUIFixture(t)
	plan.Assertions[1].Expected = json.RawMessage(`11`)
	app := &studio{hostEngine: enginehost.New(playbackEngineConfig()), dir: t.TempDir()}
	t.Cleanup(func() { app.hostEngine.Close() })
	report, err := app.runPlaytest(context.Background(), project, project.ActiveLevelID, plan)
	if err != nil || report.Status != "failed" || len(report.Steps) != 2 || report.Steps[0].UIAction == nil || report.Steps[1].UIAction == nil {
		t.Fatalf("expected failed UI playtest with both button actions: report=%+v err=%v", report, err)
	}
	if _, err := playtestReportDiagnostics(report, project); err != nil {
		t.Fatalf("unaltered failed UI report should be safe to replay: %v", err)
	}
	wrongAction := *report.Steps[1].UIAction
	report.Steps[0].UIAction = &wrongAction
	if err := validatePlaytestReportForRepair(report, project); err == nil || !strings.Contains(err.Error(), "재현 입력") {
		t.Fatalf("repair accepted a reported UI button that differs from the executed plan: %v", err)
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
