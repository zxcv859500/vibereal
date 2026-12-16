package enginewire

import (
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"
)

func uiJobFixture(t *testing.T) map[string]any {
	t.Helper()
	raw, err := os.ReadFile("../studio/testdata/game-ui-v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var project map[string]any
	if err := json.Unmarshal(raw, &project); err != nil {
		t.Fatal(err)
	}
	return map[string]any{"kind": "gameUIProjection", "ui": project["ui"], "screenId": "title", "width": 1280.0, "height": 720.0, "variables": map[string]any{}, "imageSizes": map[string]any{"logo": map[string]any{"width": 2, "height": 1, "fileBytes": 74, "rgbaBytes": 8}}}
}

func uiJobJSON(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestGameUIProjectionUI2OmitsActionsWithoutWeakeningOtherFields(t *testing.T) {
	v := uiJobFixture(t)
	ui := v["ui"].(map[string]any)
	ui["version"] = 2
	screen := ui["screens"].([]any)[0].(map[string]any)
	nodes := screen["nodes"].([]any)
	root, button := nodes[0].(map[string]any), nodes[3].(map[string]any)
	button["onClick"] = map[string]any{"kind": "intent", "intent": "newGame"}
	screen["nodes"] = []any{root, button}
	ui["screens"] = []any{screen}
	job, err := ParseGameUIProjectionJob(uiJobJSON(t, v))
	if err != nil {
		t.Fatal("UI2 job envelope", err)
	}
	projected := []any{}
	for _, source := range []map[string]any{root, button} {
		var node map[string]any
		_ = json.Unmarshal(uiJobJSON(t, source), &node)
		delete(node, "onClick")
		node["rect"], node["clip"] = []float64{0, 0, 1280, 720}, []float64{0, 0, 1280, 720}
		if node["type"] == "button" {
			node["resolvedText"] = node["text"]
		}
		projected = append(projected, node)
	}
	result := map[string]any{"screenId": "title", "modal": true, "width": 1280, "height": 720, "scale": 1, "nodes": projected}
	if _, err := ParseGameUIProjection(uiJobJSON(t, result), job); err != nil {
		t.Fatal("UI2 projected shape", err)
	}
	projectedButton := projected[1].(map[string]any)
	projectedButton["onClick"] = button["onClick"]
	if _, err := ParseGameUIProjection(uiJobJSON(t, result), job); err == nil {
		t.Fatal("worker action carrier leaked into projection")
	}
	delete(projectedButton, "onClick")
	projectedButton["background"] = "#00000000"
	if _, err := ParseGameUIProjection(uiJobJSON(t, result), job); err == nil {
		t.Fatal("action omission weakened immutable style comparison")
	}
	projectedButton["background"] = button["background"]
	ui["version"] = 6
	button["translations"] = map[string]string{"en": "Play"}
	job, err = ParseGameUIProjectionJob(uiJobJSON(t, v))
	if err != nil {
		t.Fatal("UI6 projection rejected", err)
	}
	if _, err := ParseGameUIProjection(uiJobJSON(t, result), job); err != nil {
		t.Fatal("UI6 authoring translations leaked into or invalidated native projection", err)
	}
	ui["version"] = 7
	if _, err := ParseGameUIProjectionJob(uiJobJSON(t, v)); err == nil {
		t.Fatal("future UI version accepted")
	}
}

func TestGameUIProjectionJobStrictEnvelopeMetadataAndVariables(t *testing.T) {
	for name, mutate := range map[string]func(map[string]any){
		"missing variables": func(v map[string]any) { delete(v, "variables") },
		"null variables":    func(v map[string]any) { v["variables"] = nil },
		"unknown field":     func(v map[string]any) { v["programs"] = []any{} },
		"wrong kind":        func(v map[string]any) { v["kind"] = "other" },
		"screen id":         func(v map[string]any) { v["screenId"] = "title\n" },
		"width zero":        func(v map[string]any) { v["width"] = 0 },
		"height large":      func(v map[string]any) { v["height"] = 16385 },
		"width string":      func(v map[string]any) { v["width"] = "1280" },
		"missing metadata":  func(v map[string]any) { v["imageSizes"] = map[string]any{} },
		"extra metadata": func(v map[string]any) {
			v["imageSizes"].(map[string]any)["other"] = v["imageSizes"].(map[string]any)["logo"]
		},
		"missing fileBytes":     func(v map[string]any) { delete(v["imageSizes"].(map[string]any)["logo"].(map[string]any), "fileBytes") },
		"rgba mismatch":         func(v map[string]any) { v["imageSizes"].(map[string]any)["logo"].(map[string]any)["rgbaBytes"] = 16 },
		"image size fractional": func(v map[string]any) { v["imageSizes"].(map[string]any)["logo"].(map[string]any)["width"] = 2.5 },
		"wrong variable scope":  func(v map[string]any) { v["variables"] = map[string]any{"actor:x": true} },
		"null value":            func(v map[string]any) { v["variables"] = map[string]any{"game:x": nil} },
		"object value":          func(v map[string]any) { v["variables"] = map[string]any{"game:x": map[string]any{}} },
		"long value":            func(v map[string]any) { v["variables"] = map[string]any{"game:x": strings.Repeat("가", 161)} },
		"oversized string list": func(v map[string]any) {
			v["variables"] = map[string]any{"game:questLog": []string{"1", "2", "3", "4", "5", "6", "7", "8", "9"}}
		},
		"nonstring list item": func(v map[string]any) { v["variables"] = map[string]any{"game:questLog": []any{"ok", 1}} },
		"long list item": func(v map[string]any) {
			v["variables"] = map[string]any{"game:questLog": []string{strings.Repeat("가", 121)}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			v := uiJobFixture(t)
			mutate(v)
			raw := uiJobJSON(t, v)
			if _, err := ParseGameUIProjectionJob(raw); err == nil {
				t.Fatal("invalid job accepted")
			}
			if name != "wrong kind" {
				wire := uiJobJSON(t, JobRequest{Version: Version, Type: "job", ID: "ui", Request: raw})
				if _, err := ParseJob(wire); err == nil {
					t.Fatal("invalid UI crossed job envelope")
				}
			}
		})
	}
	valid := uiJobFixture(t)
	valid["variables"] = map[string]any{"game:coins": -math.MaxFloat64, "game:enabled": false, "game:questLog": []string{"열쇠를 찾으세요", "문을 여세요"}, "level:status": strings.Repeat("😀", 160)}
	raw := uiJobJSON(t, valid)
	if _, err := ParseGameUIProjectionJob(raw); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		strings.Replace(string(raw), `"kind":"gameUIProjection"`, `"kind":"gameUIProjection","kind":"gameUIProjection"`, 1),
		strings.Replace(string(raw), `"screenId":"title"`, `"screenId":"\ud800"`, 1),
		strings.Replace(string(raw), `"width":1280`, `"width":1e999`, 1),
		strings.Replace(string(raw), `"width":1280`, `"width":null`, 1),
	} {
		if _, err := ParseGameUIProjectionJob([]byte(bad)); err == nil {
			t.Fatal("malformed JSON accepted")
		}
	}
	if _, err := ParseGameUIProjectionJob([]byte(strings.Repeat(" ", MaxJobRequestBytes+1))); err == nil {
		t.Fatal("oversized job accepted")
	}
}

func TestGameUIProjectionResultRejectsWorkerContractDrift(t *testing.T) {
	v := uiJobFixture(t)
	ui := v["ui"].(map[string]any)
	screens := ui["screens"].([]any)
	screen := screens[0].(map[string]any)
	root := screen["nodes"].([]any)[0].(map[string]any)
	screen["nodes"] = []any{root}
	ui["screens"] = []any{screen}
	job, err := ParseGameUIProjectionJob(uiJobJSON(t, v))
	if err != nil {
		t.Fatal(err)
	}
	projection := func() map[string]any {
		var node map[string]any
		_ = json.Unmarshal(uiJobJSON(t, root), &node)
		node["rect"] = []float64{0, 0, 1280, 720}
		node["clip"] = []float64{0, 0, 1280, 720}
		return map[string]any{"screenId": "title", "modal": true, "width": 1280, "height": 720, "scale": 1, "nodes": []any{node}}
	}
	if _, err := ParseGameUIProjection(uiJobJSON(t, projection()), job); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(map[string]any){
		"wrong screen":          func(v map[string]any) { v["screenId"] = "hud" },
		"wrong scale":           func(v map[string]any) { v["scale"] = 2 },
		"wrong modal":           func(v map[string]any) { v["modal"] = false },
		"missing node":          func(v map[string]any) { v["nodes"] = []any{} },
		"unknown field":         func(v map[string]any) { v["png"] = "x" },
		"unknown node field":    func(v map[string]any) { v["nodes"].([]any)[0].(map[string]any)["png"] = "x" },
		"source style changed":  func(v map[string]any) { v["nodes"].([]any)[0].(map[string]any)["background"] = "#ffffffff" },
		"source name changed":   func(v map[string]any) { v["nodes"].([]any)[0].(map[string]any)["name"] = "other" },
		"root size changed":     func(v map[string]any) { v["nodes"].([]any)[0].(map[string]any)["rect"] = []any{0, 0, 640, 360} },
		"clip outside viewport": func(v map[string]any) { v["nodes"].([]any)[0].(map[string]any)["clip"] = []any{0, 0, 1281, 720} },
		"negative extent":       func(v map[string]any) { v["nodes"].([]any)[0].(map[string]any)["clip"] = []any{0, 0, -1, 720} },
		"null rect coordinate":  func(v map[string]any) { v["nodes"].([]any)[0].(map[string]any)["rect"] = []any{nil, 0, 1280, 720} },
		"null clip coordinate":  func(v map[string]any) { v["nodes"].([]any)[0].(map[string]any)["clip"] = []any{nil, 0, 1280, 720} },
		"null bool":             func(v map[string]any) { v["nodes"].([]any)[0].(map[string]any)["enabled"] = nil },
	} {
		t.Run(name, func(t *testing.T) {
			p := projection()
			mutate(p)
			if _, err := ParseGameUIProjection(uiJobJSON(t, p), job); err == nil {
				t.Fatal("invalid result accepted")
			}
		})
	}
	if _, err := ParseGameUIProjection([]byte(strings.Repeat(" ", MaxJobResponseBytes+1)), job); err == nil {
		t.Fatal("oversized result accepted")
	}
}

func TestGameUIProjectionImageResultRejectsNullAndOutOfBounds(t *testing.T) {
	v := uiJobFixture(t)
	ui := v["ui"].(map[string]any)
	screen := ui["screens"].([]any)[0].(map[string]any)
	nodes := screen["nodes"].([]any)
	screen["nodes"] = []any{nodes[0], nodes[2]}
	ui["screens"] = []any{screen}
	job, err := ParseGameUIProjectionJob(uiJobJSON(t, v))
	if err != nil {
		t.Fatal(err)
	}
	projection := func() map[string]any {
		out := []any{}
		for i, original := range screen["nodes"].([]any) {
			var node map[string]any
			_ = json.Unmarshal(uiJobJSON(t, original), &node)
			node["clip"] = []float64{0, 0, 1280, 720}
			if i == 0 {
				node["rect"] = []float64{0, 0, 1280, 720}
			} else {
				node["rect"] = []float64{72, 120, 240, 120}
				node["imageDest"] = []float64{72, 120, 240, 120}
				node["imageSrc"] = []float64{0, 0, 2, 1}
			}
			out = append(out, node)
		}
		return map[string]any{"screenId": "title", "modal": true, "width": 1280, "height": 720, "scale": 1, "nodes": out}
	}
	if _, err := ParseGameUIProjection(uiJobJSON(t, projection()), job); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"rect", "clip", "imageSrc", "imageDest"} {
		t.Run(field+" null", func(t *testing.T) {
			p := projection()
			node := p["nodes"].([]any)[1].(map[string]any)
			node[field] = []any{nil, 0, 1, 1}
			if _, err := ParseGameUIProjection(uiJobJSON(t, p), job); err == nil {
				t.Fatal("null coordinate accepted")
			}
		})
	}
	p := projection()
	p["nodes"].([]any)[1].(map[string]any)["imageSrc"] = []any{0, 0, 3, 1}
	if _, err := ParseGameUIProjection(uiJobJSON(t, p), job); err == nil {
		t.Fatal("source pixel crop exceeds actual image")
	}
}

func TestGameUIProjectionJobAggregateBudgetsAndPlayableContract(t *testing.T) {
	if Version != 14 || ProjectVersion != 13 || SceneVersion != 13 || AuthoringProjectVersion != 13 || ReadyMessage().ProjectVersion != 13 {
		t.Fatal("authoring extension changed playable contract")
	}
	for _, rgba := range []bool{false, true} {
		v := uiJobFixture(t)
		ui := v["ui"].(map[string]any)
		images := []any{}
		sizes := map[string]any{}
		original := ui["images"].([]any)[0].(map[string]any)
		for _, id := range []string{"a", "b", "c"} {
			images = append(images, map[string]any{"id": id, "name": id, "png": original["png"]})
			if rgba {
				sizes[id] = map[string]any{"width": 2048, "height": 2048, "fileBytes": 74, "rgbaBytes": 16777216}
			} else {
				sizes[id] = map[string]any{"width": 2, "height": 1, "fileBytes": 2 << 20, "rgbaBytes": 8}
			}
		}
		ui["images"] = images
		v["imageSizes"] = sizes
		if _, err := ParseGameUIProjectionJob(uiJobJSON(t, v)); err == nil {
			t.Fatal("aggregate image budget accepted", rgba)
		}
	}
	v := uiJobFixture(t)
	values := map[string]any{}
	for i := 0; i < 257; i++ {
		values["game:v"+string(rune('A'+i/26))+string(rune('A'+i%26))] = true
	}
	v["variables"] = values
	if _, err := ParseGameUIProjectionJob(uiJobJSON(t, v)); err == nil {
		t.Fatal("257 variables accepted")
	}
}

func TestGameUIProjectionVariablesPreflightStrictRawValues(t *testing.T) {
	for _, value := range []json.RawMessage{json.RawMessage(`null`), json.RawMessage(`1e999`), json.RawMessage(`"\ud800"`), json.RawMessage(`{"x":1,"x":2}`), json.RawMessage{34, 255, 34}} {
		if err := ValidateGameUIProjectionVariables(map[string]json.RawMessage{"game:value": value}); err == nil {
			t.Fatal("invalid preflight raw value accepted", string(value))
		}
	}
	if ValidateGameUIProjectionVariables(nil) == nil {
		t.Fatal("nil variables accepted")
	}
	if err := ValidateGameUIProjectionVariables(map[string]json.RawMessage{}); err != nil {
		t.Fatal("empty variables must retain missing fallback semantics", err)
	}
}

func TestGameUIProjectionVariablesAcceptBoundedStringLists(t *testing.T) {
	valid := map[string]json.RawMessage{"game:questLog": json.RawMessage(`["열쇠를 찾으세요","금고로 돌아오세요"]`)}
	if err := ValidateGameUIProjectionVariables(valid); err != nil {
		t.Fatal("bounded UTF-8 string array rejected", err)
	}
	for _, value := range []json.RawMessage{
		json.RawMessage(`[1]`),
		json.RawMessage(`["` + strings.Repeat("가", 121) + `"]`),
		json.RawMessage(`["1","2","3","4","5","6","7","8","9"]`),
	} {
		if err := ValidateGameUIProjectionVariables(map[string]json.RawMessage{"game:questLog": value}); err == nil {
			t.Fatal("invalid string list crossed the worker input boundary", string(value))
		}
	}
	job := uiJobFixture(t)
	job["variables"] = map[string]any{"game:questLog": []any{"열쇠를 찾으세요", "금고로 돌아오세요"}}
	if _, err := ParseGameUIProjectionJob(uiJobJSON(t, job)); err != nil {
		t.Fatal("projection job rejected a string-list binding value", err)
	}
}
