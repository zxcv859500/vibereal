package studioapp

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"testing"
	"time"
)

func TestGameUIProjectionStudioUsesActualIsolatedJob(t *testing.T) {
	p := gameUITestProject(t)
	before := gameUITestJSON(t, p)
	a := &studio{jobSlots: make(chan struct{}, 1)}
	t.Cleanup(a.closeJobs)
	variables := map[string]json.RawMessage{"game:coins": json.RawMessage(`23`), "game:canUse": json.RawMessage(`false`), "level:status": json.RawMessage(`"레벨 B"`)}
	varsBefore := gameUITestJSON(t, variables)
	projection, err := a.projectGameUI(t.Context(), p, "hud", 640, 360, variables)
	if err != nil {
		t.Fatal(err)
	}
	if projection.Scale != 0.5 || len(projection.Nodes) != 7 || projection.ScreenID != "hud" {
		t.Fatal("wrong real-child projection", projection)
	}
	var coins struct {
		Text string     `json:"resolvedText"`
		Rect [4]float64 `json:"rect"`
	}
	if json.Unmarshal(projection.Nodes[2], &coins) != nil || coins.Text != "23" || coins.Rect != [4]float64{16, 16, 80, 20} {
		t.Fatal("wrong bound layout", coins)
	}
	if !bytes.Equal(before, gameUITestJSON(t, p)) || !bytes.Equal(varsBefore, gameUITestJSON(t, variables)) {
		t.Fatal("preview changed authoring input")
	}
	projection.Nodes[0][0] = '!'
	if !bytes.Equal(before, gameUITestJSON(t, p)) {
		t.Fatal("result aliased the authored project")
	}
	fallback, err := a.projectGameUI(t.Context(), p, "hud", 1280, 720, nil)
	if err != nil {
		t.Fatal(err)
	}
	if json.Unmarshal(fallback.Nodes[2], &coins) != nil || coins.Text != "0" {
		t.Fatal("missing value fallback changed", coins)
	}
	variables["game:coins"] = json.RawMessage(`"invalid"`)
	if result, err := a.projectGameUI(t.Context(), p, "hud", 1280, 720, variables); err == nil || len(result.Nodes) != 0 {
		t.Fatal("worker binding failure returned partial output", err)
	}
}

func TestGameUIDialogueStarterProjectsAtMultipleViewports(t *testing.T) {
	p := gameUITestProject(t)
	p.UI = newGameUILibrary(GameUIReferenceSize{1280, 720})
	p.UI.Screens = []GameUIScreen{newDialogueStarterScreen(p.UI)}
	a := &studio{jobSlots: make(chan struct{}, 1)}
	t.Cleanup(a.closeJobs)
	for _, viewport := range []struct {
		width, height float64
		scale         float64
	}{{1280, 720, 1}, {960, 540, 0.75}, {1920, 1080, 1.5}} {
		projection, err := a.projectGameUI(t.Context(), p, "dialogue-1", viewport.width, viewport.height, nil)
		if err != nil || projection.ScreenID != "dialogue-1" || !projection.Modal || projection.Scale != viewport.scale || len(projection.Nodes) != 6 {
			t.Fatal("dialogue template projection failed", viewport, projection, err)
		}
		var panel struct {
			ID   string     `json:"id"`
			Rect [4]float64 `json:"rect"`
		}
		var choice struct {
			ID   string     `json:"id"`
			Rect [4]float64 `json:"rect"`
		}
		if err := json.Unmarshal(projection.Nodes[1], &panel); err != nil || panel.ID != "dialogue-panel" || panel.Rect != [4]float64{80 * viewport.scale, 74 * viewport.scale, 1120 * viewport.scale, 572 * viewport.scale} {
			t.Fatal("dialogue panel did not scale from the authored reference size", viewport, panel, err)
		}
		if err := json.Unmarshal(projection.Nodes[4], &choice); err != nil || choice.ID != "dialogue-choice-1" || choice.Rect != [4]float64{128 * viewport.scale, 228 * viewport.scale, 496 * viewport.scale, 64 * viewport.scale} {
			t.Fatal("dialogue choice did not follow its panel transform", viewport, choice, err)
		}
		if panel.Rect[0]+panel.Rect[2] > viewport.width || panel.Rect[1]+panel.Rect[3] > viewport.height {
			t.Fatal("dialogue panel escaped the viewport", viewport, panel)
		}
	}
}

func TestGameUIProjectionPreflightRejectsBeforeJobAdmission(t *testing.T) {
	for name, mutate := range map[string]func(*GameProject, *string, *float64, map[string]json.RawMessage){
		"missing UI":     func(p *GameProject, s *string, w *float64, v map[string]json.RawMessage) { p.UI = nil },
		"missing screen": func(p *GameProject, s *string, w *float64, v map[string]json.RawMessage) { *s = "missing" },
		"bad PNG": func(p *GameProject, s *string, w *float64, v map[string]json.RawMessage) {
			p.UI.Images[0].PNG = "broken"
		},
		"undeclared binding": func(p *GameProject, s *string, w *float64, v map[string]json.RawMessage) {
			p.UI.Screens[1].Nodes[2].Bindings.Text.Variable = "game:unknown"
		},
		"bad viewport":       func(p *GameProject, s *string, w *float64, v map[string]json.RawMessage) { *w = 0 },
		"nonfinite viewport": func(p *GameProject, s *string, w *float64, v map[string]json.RawMessage) { *w = math.Inf(1) },
		"null value": func(p *GameProject, s *string, w *float64, v map[string]json.RawMessage) {
			v["game:coins"] = json.RawMessage(`null`)
		},
		"invalid variable key": func(p *GameProject, s *string, w *float64, v map[string]json.RawMessage) {
			v["private:coins"] = json.RawMessage(`1`)
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := gameUITestProject(t)
			screen, width := "hud", 1280.0
			vars := map[string]json.RawMessage{}
			mutate(&p, &screen, &width, vars)
			a := &studio{}
			ctx, cancel := context.WithTimeout(t.Context(), 250*time.Millisecond)
			defer cancel()
			if _, err := a.projectGameUI(ctx, p, screen, width, 720, vars); err == nil {
				t.Fatal("invalid preview accepted")
			}
			a.jobs.mu.Lock()
			admitted := a.jobs.next
			a.jobs.mu.Unlock()
			if admitted != 0 {
				t.Fatal("invalid preview was admitted into job queue")
			}
		})
	}
	a := &studio{}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := a.projectGameUI(ctx, gameUITestProject(t), "hud", 1280, 720, nil); err != context.Canceled || a.jobs.next != 0 {
		t.Fatal("canceled preview admitted", err)
	}
}

func TestGameUIAuthoring13ActualPlanAndMeshJobsKeepScene12(t *testing.T) {
	p := gameUITestProject(t)
	before := gameUITestJSON(t, p)
	scene, err := p.view(p.ActiveLevelID)
	if err != nil {
		t.Fatal(err)
	}
	a := &studio{jobSlots: make(chan struct{}, 1)}
	t.Cleanup(a.closeJobs)
	for _, kind := range []string{"mesh", "plan"} {
		t.Run(kind, func(t *testing.T) {
			request := fields{"kind": kind, "scene": scene, "projectFunctions": p.ProjectFunctions, "authoring": p.authoringContext()}
			if kind == "plan" {
				request["prompt"] = "게임 이름을 “UI 미리보기”로 바꿔 줘"
				request["selection"] = ""
			}
			var raw json.RawMessage
			if err := a.job(t.Context(), request, &raw); err != nil {
				t.Fatal("authoring13 rejected by actual job", err)
			}
			if kind == "plan" {
				var result struct {
					Scene Scene `json:"scene"`
				}
				if json.Unmarshal(raw, &result) != nil || result.Scene.Version != 12 || result.Scene.Name != "UI 미리보기" {
					t.Fatal("plan output", string(raw))
				}
			} else {
				var mesh meshResult
				if json.Unmarshal(raw, &mesh) != nil || len(mesh.Parts) == 0 {
					t.Fatal("mesh output", string(raw))
				}
			}
		})
	}
	if !bytes.Equal(before, gameUITestJSON(t, p)) {
		t.Fatal("authoring jobs mutated source/UI")
	}
}
