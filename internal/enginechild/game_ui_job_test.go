package enginechild

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"reflect"
	"testing"
	"testing/fstest"
	"time"

	"vibereal.studio/editor/internal/enginewire"
)

func childUIJob(t *testing.T, screen string, width, height float64) enginewire.GameUIProjectionJob {
	t.Helper()
	raw, err := os.ReadFile("../studio/testdata/game-ui-v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var p struct {
		UI json.RawMessage `json:"ui"`
	}
	if json.Unmarshal(raw, &p) != nil {
		t.Fatal("fixture")
	}
	return enginewire.GameUIProjectionJob{Kind: "gameUIProjection", UI: p.UI, ScreenID: screen, Width: width, Height: height, Variables: map[string]json.RawMessage{"game:coins": json.RawMessage(`23`), "game:canUse": json.RawMessage(`false`), "level:status": json.RawMessage(`"레벨 B"`)}, ImageSizes: map[string]enginewire.GameUIImageSize{"logo": {Width: 2, Height: 1, FileBytes: 74, RGBABytes: 8}}}
}

func TestGameUIProjectionActualGojaJobAndViewportParity(t *testing.T) {
	for _, screen := range []string{"title", "hud"} {
		for _, size := range [][2]float64{{1280, 720}, {640, 360}, {1920, 720}, {333.3, 71.1}} {
			job := childUIJob(t, screen, size[0], size[1])
			body, _ := json.Marshal(job)
			envelope, _ := json.Marshal(enginewire.JobRequest{Version: Version, Type: "job", ID: "ui", Request: body})
			var output bytes.Buffer
			if err := Job(os.DirFS("../../web"), bytes.NewReader(envelope), &output); err != nil {
				t.Fatal(err)
			}
			response, err := enginewire.ParseJobResult(output.Bytes(), "ui")
			if err != nil || response.Error != "" {
				t.Fatal(err, response.Error)
			}
			projection, err := enginewire.ParseGameUIProjection(response.Result, job)
			if err != nil {
				t.Fatal(screen, size, err)
			}
			if bytes.Contains(response.Result, []byte(`"png"`)) || bytes.Contains(response.Result, []byte(`"imageSizes"`)) {
				t.Fatal("image payload leaked into result")
			}
			for _, raw := range projection.Nodes {
				var node struct {
					ID      string    `json:"id"`
					Rect    []float64 `json:"rect"`
					Text    string    `json:"resolvedText"`
					Enabled bool      `json:"enabled"`
				}
				_ = json.Unmarshal(raw, &node)
				if node.ID == "root" && !reflect.DeepEqual(node.Rect, []float64{0, 0, size[0], size[1]}) {
					t.Fatal("viewport", node.Rect)
				}
				if screen == "hud" && node.ID == "coins" && node.Text != "23" {
					t.Fatal("number binding", node.Text)
				}
				if screen == "hud" && node.ID == "status" && node.Text != "레벨 B" {
					t.Fatal("unicode binding", node.Text)
				}
				if screen == "hud" && node.ID == "increment" && node.Enabled {
					t.Fatal("bool binding")
				}
			}
		}
	}
}

func TestGameUIProjectionJobRejectsRuntimeBindingErrors(t *testing.T) {
	job := childUIJob(t, "hud", 1280, 720)
	job.Variables["game:coins"] = json.RawMessage(`"wrong"`)
	body, _ := json.Marshal(job)
	envelope, _ := json.Marshal(enginewire.JobRequest{Version: Version, Type: "job", ID: "ui", Request: body})
	var output bytes.Buffer
	if err := Job(os.DirFS("../../web"), bytes.NewReader(envelope), &output); err != nil {
		t.Fatal(err)
	}
	result, err := enginewire.ParseJobResult(output.Bytes(), "ui")
	if err != nil || result.Error == "" || len(result.Result) != 0 {
		t.Fatal("typed binding error hidden", err, output.String())
	}
}

func TestGameUIProjectionWorkerCancellationInterruptsVM(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	job := childUIJob(t, "title", 1280, 720)
	raw, _ := json.Marshal(job)
	start := time.Now()
	result, err := runJob(ctx, fstest.MapFS{"game-ui/layout.js": &fstest.MapFile{Data: []byte(`while(true){}`)}}, raw, "gameUIProjection")
	if err == nil || len(result) != 0 || ctx.Err() == nil || time.Since(start) > time.Second {
		t.Fatal("VM cancellation did not bound work", err)
	}
}

func TestGameUIProjectionFractionalRightEdgeClipsPassActualWorker(t *testing.T) {
	seed := uint32(1729)
	rand := func() float64 { seed = 1664525*seed + 1013904223; return float64(seed) / 4294967296 }
	for i := 0; i < 128; i++ {
		job := childUIJob(t, "title", 1+rand()*16383, 1+rand()*16383)
		var ui map[string]any
		_ = json.Unmarshal(job.UI, &ui)
		rw, rh := 1+int(rand()*4096), 1+int(rand()*4096)
		ui["referenceSize"] = []int{rw, rh}
		for _, entry := range ui["screens"].([]any) {
			root := entry.(map[string]any)["nodes"].([]any)[0].(map[string]any)
			root["rect"].(map[string]any)["size"] = []int{rw, rh}
			root["clip"] = true
			// Right/bottom padding zero makes these ancestor clips end exactly
			// at the viewport after the final fractional scale/intersection.
			root["padding"] = []float64{rand() * 1024, rand() * 1024, 0, 0}
		}
		job.UI, _ = json.Marshal(ui)
		raw, _ := json.Marshal(job)
		ctx, cancel := context.WithCancel(t.Context())
		result, err := runJob(ctx, os.DirFS("../../web"), raw, "gameUIProjection")
		cancel()
		if err != nil {
			t.Fatal(i, err)
		}
		if _, err := enginewire.ParseGameUIProjection(result, job); err != nil {
			t.Fatal(i, job.Width, job.Height, rw, rh, err)
		}
	}
}
