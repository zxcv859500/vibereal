package studioapp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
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
