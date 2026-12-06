package enginewire

import (
	"bytes"
	"encoding/json"
	"testing"
)

func renderBudgetStart(t *testing.T, environment, vertices int) Start {
	t.Helper()
	start := lifecycleTestStart(t)
	scene := lifecycleTestMap(t, start.Scene)
	scene["objects"].([]any)[1].(map[string]any)["components"] = map[string]any{"render": map[string]any{"shape": "box"}}
	context := lifecycleTestMap(t, start.Lifecycle)
	context["prototypes"].([]any)[1].(map[string]any)["object"].(map[string]any)["components"] = map[string]any{"render": map[string]any{"shape": "box"}}
	context["renderBudget"] = map[string]any{"environmentVertices": environment, "prototypeVertices": []any{
		map[string]any{"prototypeId": "hero_proto", "vertices": 0}, map[string]any{"prototypeId": "plain", "vertices": vertices},
	}}
	start.Scene = registryJSON(t, scene)
	start.Lifecycle = registryJSON(t, context)
	return start
}

func TestLifecycleRenderBudgetStrictMetadata(t *testing.T) {
	start := renderBudgetStart(t, 300000, 300000)
	if _, err := NewFrameValidator(start); err != nil {
		t.Fatal(err)
	}
	changes := map[string]func(map[string]any){
		"null":                func(m map[string]any) { m["renderBudget"] = nil },
		"unknown":             func(m map[string]any) { m["renderBudget"].(map[string]any)["extra"] = true },
		"missing environment": func(m map[string]any) { delete(m["renderBudget"].(map[string]any), "environmentVertices") },
		"null entries":        func(m map[string]any) { m["renderBudget"].(map[string]any)["prototypeVertices"] = nil },
		"missing prototype":   func(m map[string]any) { m["renderBudget"].(map[string]any)["prototypeVertices"] = []any{} },
		"duplicate prototype": func(m map[string]any) {
			a := m["renderBudget"].(map[string]any)["prototypeVertices"].([]any)
			a[1] = a[0]
		},
		"unknown prototype": func(m map[string]any) {
			m["renderBudget"].(map[string]any)["prototypeVertices"].([]any)[1].(map[string]any)["prototypeId"] = "unknown"
		},
		"unknown entry": func(m map[string]any) {
			m["renderBudget"].(map[string]any)["prototypeVertices"].([]any)[1].(map[string]any)["extra"] = true
		},
		"renderless nonzero": func(m map[string]any) {
			m["renderBudget"].(map[string]any)["prototypeVertices"].([]any)[0].(map[string]any)["vertices"] = 3
		},
		"rendered zero": func(m map[string]any) {
			m["renderBudget"].(map[string]any)["prototypeVertices"].([]any)[1].(map[string]any)["vertices"] = 0
		},
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			next := start
			m := lifecycleTestMap(t, start.Lifecycle)
			change(m)
			next.Lifecycle = registryJSON(t, m)
			if _, err := NewFrameValidator(next); err == nil {
				t.Fatal("bad metadata accepted")
			}
		})
	}
	for _, field := range []string{"environmentVertices", "vertices"} {
		for _, number := range []string{"null", "true", `"300000"`, "-3", "1", "1.5", "300000.0", "3e5", "600003", "9007199254740992"} {
			t.Run(field+" "+number, func(t *testing.T) {
				next := start
				next.Lifecycle = bytes.Replace(start.Lifecycle, []byte(`"`+field+`":300000`), []byte(`"`+field+`":`+number), 1)
				if bytes.Equal(next.Lifecycle, start.Lifecycle) {
					t.Fatal("fixture replacement failed")
				}
				if _, err := NewFrameValidator(next); err == nil {
					t.Fatal("noncanonical or invalid count accepted")
				}
			})
		}
	}
	for _, replacement := range []string{`"environmentVertices":300000,"environmentVertices":300000`, `"EnvironmentVertices":300000`} {
		next := start
		next.Lifecycle = bytes.Replace(start.Lifecycle, []byte(`"environmentVertices":300000`), []byte(replacement), 1)
		if _, err := NewFrameValidator(next); err == nil {
			t.Fatal("duplicate/alias metadata accepted")
		}
	}
	if _, err := NewFrameValidator(renderBudgetStart(t, 300003, 300000)); err == nil {
		t.Fatal("600003 initial draw accepted")
	}
	if _, err := NewFrameValidator(lifecycleTestStart(t)); err != nil {
		t.Fatal("optional headless compatibility", err)
	}
}

func TestLifecycleRenderBudgetRestoredHiddenAndEffectiveActivity(t *testing.T) {
	start := renderBudgetStart(t, 3, 600000)
	for _, mode := range []string{"visible", "collected", "inactive parent"} {
		t.Run(mode, func(t *testing.T) {
			next := start
			scene := lifecycleTestMap(t, next.Scene)
			context := lifecycleTestMap(t, next.Lifecycle)
			if mode == "inactive parent" {
				scene["objects"].([]any)[1].(map[string]any)["parentId"] = "hero"
				seeds := context["config"].(map[string]any)["actors"].([]any)
				seeds[0].(map[string]any)["active"] = false
				seeds[1].(map[string]any)["parentId"] = "hero"
			} else {
				visit := map[string]any{"hidden": []any{}, "remaining": nil}
				if mode == "collected" {
					visit["hidden"] = []string{"anchor"}
				} else {
					visit["logic"] = map[string]any{"variables": map[string]any{}, "once": []any{}, "visible": map[string]any{"anchor": false}, "collision": map[string]any{}, "transforms": map[string]any{}}
				}
				scene["visit"] = visit
			}
			next.Scene = registryJSON(t, scene)
			next.Lifecycle = registryJSON(t, context)
			validator, err := NewFrameValidator(next)
			if err != nil {
				t.Fatal(err)
			}
			frame := lifecycleTestFrame(t, validator.previous)
			frame["hidden"] = []string{"anchor"}
			if mode == "inactive parent" {
				frame["hidden"] = []string{"hero", "anchor"}
			}
			if err := validator.Validate(registryJSON(t, frame)); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestLifecycleRenderBudgetFrameCountsInstancesAndRejectsAtomically(t *testing.T) {
	start := renderBudgetStart(t, 0, 300000)
	v, err := NewFrameValidator(start)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := v.previous.Snapshot()
	snapshot.Revision = 1
	snapshot.NextGeneration = 2
	snapshot.Actors = append(snapshot.Actors, ActorRegistryActor{ID: "rt_1_0", Generation: 1, PrototypeID: "plain", Active: true})
	two := registryParse(t, v.context, snapshot)
	if err := v.Validate(registryJSON(t, lifecycleTestFrame(t, two))); err != nil {
		t.Fatal("exact 600000", err)
	}
	snapshot.Revision = 2
	snapshot.NextGeneration = 3
	snapshot.Actors = append(snapshot.Actors, ActorRegistryActor{ID: "rt_2_0", Generation: 2, PrototypeID: "plain", Active: true})
	three := registryParse(t, v.context, snapshot)
	frame := lifecycleTestFrame(t, three)
	before := v.previous
	if err := v.Validate(registryJSON(t, frame)); err == nil {
		t.Fatal("same prototype counted only once")
	}
	if v.previous != before {
		t.Fatal("over-budget frame advanced accepted state")
	}
	frame["hidden"] = []string{"rt_1_0"}
	if err := v.Validate(registryJSON(t, frame)); err != nil {
		t.Fatal("hidden instance did not release draw capacity", err)
	}
	frame["hidden"] = []string{}
	before = v.previous
	if err := v.Validate(registryJSON(t, frame)); err == nil || v.previous != before {
		t.Fatal("visibility-only over-budget frame accepted or changed state")
	}
	// NewFrameValidator owns metadata even if the caller mutates Start buffers.
	for i := range start.Lifecycle {
		start.Lifecycle[i] = ' '
	}
	frame["hidden"] = []string{"anchor"}
	if err := v.Validate(registryJSON(t, frame)); err != nil {
		t.Fatal(err)
	}
}

func TestLifecycleRenderBudgetInitialRestoredRegistryControlsMembership(t *testing.T) {
	start := renderBudgetStart(t, 600000, 3)
	context := lifecycleTestMap(t, start.Lifecycle)
	plain := lifecycleTestStart(t)
	base, err := NewFrameValidator(plain)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := base.previous.Snapshot()
	snapshot.Revision = 1
	snapshot.Actors = []ActorRegistryActor{}
	restored := registryParse(t, base.context, snapshot)
	context["visit"] = lifecycleTestVisit(t, restored)
	start.Lifecycle = registryJSON(t, context)
	v, err := NewFrameValidator(start)
	if err != nil {
		t.Fatal("removed authored rendered seed was counted", err)
	}
	if err := v.Validate(registryJSON(t, lifecycleTestFrame(t, v.previous))); err != nil {
		t.Fatal(err)
	}
	// The budget is optional only for internal/headless starts; GPU preparation supplies it.
	var copied Start
	if err := json.Unmarshal(registryJSON(t, start), &copied); err != nil {
		t.Fatal(err)
	}
	if len(copied.Lifecycle) == 0 {
		t.Fatal("fixture lost context")
	}
}
