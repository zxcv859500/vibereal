package studioapp

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"runtime/metrics"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type run02SinkResponse struct {
	header http.Header
	status int
}

func (w *run02SinkResponse) Header() http.Header    { return w.header }
func (w *run02SinkResponse) WriteHeader(status int) { w.status = status }
func (w *run02SinkResponse) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return len(p), nil
}

func run02LargeProjectJSON(t testing.TB) []byte {
	t.Helper()
	const levelCount, objectsPerLevel = 256, 256
	template := sample()
	template.Version = 13
	template.Name = "RUN-02 concurrent export memory fixture"
	template.Logic = emptyRuntimeLogic()
	for i := len(template.Objects); i < objectsPerLevel; i++ {
		template.Objects = append(template.Objects, Object{ID: fmt.Sprintf("platform_%03d", i), Type: "platform", Name: strings.Repeat("P", 80), Scale: 1})
	}
	project := GameProject{Version: gameProjectFormatVersion, Name: template.Name, StartLevelID: "level_000", ActiveLevelID: "level_000", ProjectFunctions: []LogicFunction{}, Prefabs: []PrefabDefinition{}, PrefabInstances: []PrefabInstance{}, PrefabRuleOrders: map[string][]PrefabRuleSlot{}, ComponentTypes: []ComponentTypeDefinition{}, Levels: make([]Level, 0, levelCount)}
	for i := 0; i < levelCount; i++ {
		levelScene := template
		levelScene.Name = fmt.Sprintf("Large export level %03d", i)
		levelScene.Objects = append([]Object(nil), template.Objects...)
		levelScene.Logic = cloneLogic(template.Logic)
		project.Levels = append(project.Levels, Level{ID: fmt.Sprintf("level_%03d", i), Scene: levelScene})
	}
	if err := project.validate(); err != nil {
		t.Fatal("maximum-level/object fixture did not validate:", err)
	}
	raw, err := project.portable()
	if err != nil {
		t.Fatal("serialize maximum project:", err)
	}
	if len(raw) > maxGameFileBytes {
		t.Fatalf("maximum project fixture exceeds limit: %d", len(raw))
	}
	return raw
}

func run02RSSBytes() int64 {
	data, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "VmRSS:") {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				kb, _ := strconv.ParseInt(fields[1], 10, 64)
				return kb * 1024
			}
		}
	}
	return 0
}

func run02RSSHighWaterBytes() int64 {
	data, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "VmHWM:") {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				kb, _ := strconv.ParseInt(fields[1], 10, 64)
				return kb * 1024
			}
		}
	}
	return 0
}

func TestRUN02MeasureConcurrentHTMLExportWorkingSet(t *testing.T) {
	if os.Getenv("VIBEREAL_RUN02_MEASURE") != "1" {
		t.Skip("set VIBEREAL_RUN02_MEASURE=1 to measure concurrent maximum-structure HTML export RSS")
	}
	raw := run02LargeProjectJSON(t)
	body := string(raw)
	raw = nil
	run02MeasureConcurrentHTMLExportWorkingSet(t, "maximum-structure", body)
}

func run02LargeDynamicActorProjectJSON(t *testing.T) []byte {
	t.Helper()
	raw := run02LargeProjectJSON(t)
	project, err := parseProject(raw)
	if err != nil {
		t.Fatal("parse maximum project fixture:", err)
	}
	dynamic := dynamicActorsHTMLProject(t)
	project.Prefabs = dynamic.Prefabs
	project.Identity = dynamic.Identity
	project.UI = nil
	for i := range project.Levels {
		project.Levels[i].Scene.Logic = &GameplayLogic{
			Version:   8,
			Variables: []LogicVariable{{ID: "last", Name: "마지막 액터", Scope: "level", Type: "actor", Initial: json.RawMessage(`null`)}},
			Signals:   []LogicSignal{},
			Functions: []LogicFunction{},
			Rules:     []LogicRule{authoringRule("spawn", LogicAction{Type: "spawn", PrefabID: "enemy", Bindings: authoringBindings(), Result: "level:last"})},
		}
	}
	if err := project.validate(); err != nil {
		t.Fatal("maximum dynamic actor project fixture did not validate:", err)
	}
	raw, err = project.portable()
	if err != nil {
		t.Fatal("serialize maximum dynamic actor project:", err)
	}
	if len(raw) > maxGameFileBytes {
		t.Fatalf("maximum dynamic actor project fixture exceeds limit: %d", len(raw))
	}
	return raw
}

func run02FullDynamicUIProjectJSON(t *testing.T) []byte {
	t.Helper()
	raw := run02LargeDynamicActorProjectJSON(t)
	project, err := parseProject(raw)
	if err != nil {
		t.Fatal("parse full dynamic/UI project:", err)
	}
	raw = nil
	pixels := image.NewNRGBA(image.Rect(0, 0, 512, 512))
	state := uint32(0x9e3779b9)
	for offset := 0; offset < len(pixels.Pix); offset += 4 {
		state ^= state << 13
		state ^= state >> 17
		state ^= state << 5
		pixels.Pix[offset] = byte(state)
		pixels.Pix[offset+1] = byte(state >> 8)
		pixels.Pix[offset+2] = byte(state >> 16)
		pixels.Pix[offset+3] = 0xff
	}
	var pngBytes bytes.Buffer
	if err := png.Encode(&pngBytes, pixels); err != nil {
		t.Fatal("encode large UI image fixture:", err)
	}
	png := pngBytes.Bytes()
	if len(png) > gameUIMaxImageBytes {
		t.Fatalf("large UI image fixture is %d bytes, limit is %d", len(png), gameUIMaxImageBytes)
	}
	t.Logf("large authored UI image: 512x512 RGBA, %d PNG bytes", len(png))
	ui := &GameUI{
		Version:       gameUILocalizationVersion,
		ReferenceSize: GameUIReferenceSize{1280, 720},
		Images:        []GameUIImage{{ID: "large_ui_image", Name: "대형 UI 이미지", PNG: base64.StdEncoding.EncodeToString(png)}},
		Screens:       make([]GameUIScreen, 0, gameUIMaxScreens),
	}
	locales := []string{"de", "en", "es", "fr", "it", "ja", "ko", "pt"}
	for screenIndex := 0; screenIndex < gameUIMaxScreens; screenIndex++ {
		screenID := fmt.Sprintf("screen_%02d", screenIndex)
		rootID := fmt.Sprintf("root_%02d", screenIndex)
		gap, padding, clip := 8.0, GameUIPadding{8, 8, 8, 8}, true
		screen := GameUIScreen{
			ID: screenID, Name: fmt.Sprintf("Screen %02d", screenIndex), Role: "overlay",
			Levels: []string{project.Levels[screenIndex].ID}, Root: rootID,
			Nodes: []GameUINode{{
				ID: rootID, Name: rootID, Type: "container", Parent: "",
				Rect: GameUIRect{Size: GameUIVec2{1280, 720}}, Visible: true, Enabled: true, HitTest: "none",
				Layout: "canvas", Gap: &gap, Padding: &padding, Clip: &clip, Background: "#10203080",
			}},
		}
		for nodeIndex := 0; nodeIndex < 8; nodeIndex++ {
			text, fontSize, wrap := "fallback", 18, true
			translations := make(GameUITranslations, len(locales))
			for _, locale := range locales {
				translations[locale] = strings.Repeat("x", gameUITranslationsMaxNodeRunes)
			}
			nodeID := fmt.Sprintf("text_%02d_%02d", screenIndex, nodeIndex)
			screen.Nodes = append(screen.Nodes, GameUINode{
				ID: nodeID, Name: nodeID, Type: "text", Parent: rootID,
				Rect: GameUIRect{Size: GameUIVec2{200, 40}}, Visible: true, Enabled: true, HitTest: "none",
				Text: &text, FontSize: &fontSize, Color: "#ffffffff", Align: "left", Wrap: &wrap, Translations: translations,
			})
		}
		if screenIndex == 0 {
			screen.Nodes = append(screen.Nodes, GameUINode{
				ID: "large_ui_image_node", Name: "Large UI image", Type: "image", Parent: rootID,
				Rect: GameUIRect{Size: GameUIVec2{512, 512}}, Visible: true, Enabled: true, HitTest: "none",
				ImageID: "large_ui_image", Fit: "contain", Tint: "#ffffffff",
			})
		}
		ui.Screens = append(ui.Screens, screen)
	}
	project.UI = ui
	if err := project.validate(); err != nil {
		t.Fatal("maximum dynamic/UI fixture did not validate:", err)
	}
	raw, err = project.portable()
	if err != nil {
		t.Fatal("serialize maximum dynamic/UI project:", err)
	}
	if len(raw) > maxGameFileBytes {
		t.Fatalf("maximum dynamic/UI project fixture exceeds input limit: %d", len(raw))
	}
	return raw
}

func TestRUN02MeasureConcurrentFullHTMLExportPeakRSS(t *testing.T) {
	if os.Getenv("VIBEREAL_RUN02_FULL_MEASURE") != "1" {
		t.Skip("set VIBEREAL_RUN02_FULL_MEASURE=1 to measure peak RSS for concurrent full HTML exports")
	}
	workDir := t.TempDir()
	projectPath := filepath.Join(workDir, "maximum-dynamic-ui-project.json")
	raw := run02FullDynamicUIProjectJSON(t)
	if err := os.WriteFile(projectPath, raw, 0600); err != nil {
		t.Fatal("write full-project RSS fixture:", err)
	}
	raw = nil
	runtime.GC()
	debug.FreeOSMemory()
	command := exec.Command(os.Args[0], "-test.run=^TestRUN02MeasureConcurrentFullHTMLExportPeakRSSWorker$", "-test.v")
	command.Env = make([]string, 0, len(os.Environ())+2)
	for _, variable := range os.Environ() {
		if strings.HasPrefix(variable, "VIBEREAL_RUN02_FULL_CHILD=") || strings.HasPrefix(variable, "VIBEREAL_RUN02_FULL_MEASURE=") || strings.HasPrefix(variable, "TMPDIR=") {
			continue
		}
		command.Env = append(command.Env, variable)
	}
	command.Env = append(command.Env, "VIBEREAL_RUN02_FULL_CHILD="+projectPath, "TMPDIR="+workDir)
	output, err := command.CombinedOutput()
	t.Logf("isolated full-export worker:\n%s", output)
	if err != nil {
		t.Fatalf("isolated full-export memory worker failed: %v", err)
	}
	entries, err := os.ReadDir(workDir)
	if err != nil {
		t.Fatal("read memory fixture directory:", err)
	}
	if len(entries) != 1 || entries[0].Name() != filepath.Base(projectPath) {
		t.Fatalf("full export left temporary files: %v", entries)
	}
}

func TestRUN02MeasureConcurrentFullHTMLExportPeakRSSWorker(t *testing.T) {
	projectPath := os.Getenv("VIBEREAL_RUN02_FULL_CHILD")
	if projectPath == "" {
		t.Skip("worker is invoked only by TestRUN02MeasureConcurrentFullHTMLExportPeakRSS")
	}
	info, err := os.Stat(projectPath)
	if err != nil {
		t.Fatal("stat full-project fixture:", err)
	}
	app := &studio{files: os.DirFS("../../web"), jobSlots: newEngineJobSlots()}
	baselineRSS, baselineHWM := run02RSSBytes(), run02RSSHighWaterBytes()
	start := make(chan struct{})
	var workers sync.WaitGroup
	statuses := make(chan int, 2)
	stopSampling := make(chan struct{})
	samplerDone := make(chan struct{})
	var maximumReservation atomic.Int64
	go func() {
		defer close(samplerDone)
		ticker := time.NewTicker(time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-stopSampling:
				return
			case <-ticker.C:
				current := htmlExportMemoryReservedForTest(app)
				for previous := maximumReservation.Load(); current > previous; previous = maximumReservation.Load() {
					if maximumReservation.CompareAndSwap(previous, current) {
						break
					}
				}
			}
		}
	}()
	for i := 0; i < 2; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			file, err := os.Open(projectPath)
			if err != nil {
				statuses <- http.StatusInternalServerError
				return
			}
			defer file.Close()
			<-start
			request := httptest.NewRequest(http.MethodPost, "/api/export", file)
			request.ContentLength = info.Size()
			request.Header.Set("Content-Type", "application/json")
			response := &run02SinkResponse{header: make(http.Header)}
			app.exportRoute(response, request)
			statuses <- response.status
		}()
	}
	close(start)
	workers.Wait()
	close(stopSampling)
	<-samplerDone
	close(statuses)
	for status := range statuses {
		if status != http.StatusOK {
			t.Fatalf("full concurrent HTML export status = %d", status)
		}
	}
	peakHWM := run02RSSHighWaterBytes()
	reserved := 2 * htmlExportMemoryReservationBytes(info.Size())
	observedReservation := maximumReservation.Load()
	peakDelta := peakHWM - baselineHWM
	t.Logf("fixture=maximum-structure-dynamic-ui input_bytes=%d baseline_rss=%d baseline_hwm=%d peak_hwm=%d peak_delta_from_baseline_hwm=%d max_concurrent_reservation=%d aggregate_reservation=%d", info.Size(), baselineRSS, baselineHWM, peakHWM, peakDelta, observedReservation, reserved)
	if baselineRSS == 0 || baselineHWM == 0 || peakHWM < baselineHWM {
		t.Fatal("could not sample isolated Linux VmRSS/VmHWM")
	}
	if reserved > maxAggregateHTMLExportMemoryBytes {
		t.Fatalf("test fixture reservation %d does not fit aggregate admission budget %d", reserved, maxAggregateHTMLExportMemoryBytes)
	}
	if observedReservation != reserved {
		t.Fatalf("observed maximum concurrent reservation %d, want both exports admitted at %d", observedReservation, reserved)
	}
	if peakDelta > reserved {
		t.Fatalf("observed full concurrent export peak delta %d exceeded aggregate reservation %d", peakDelta, reserved)
	}
}

func TestRUN02MeasureConcurrentDynamicHTMLExportWorkingSet(t *testing.T) {
	if os.Getenv("VIBEREAL_RUN02_DYNAMIC_MEASURE") != "1" {
		t.Skip("set VIBEREAL_RUN02_DYNAMIC_MEASURE=1 to measure concurrent dynamic actor HTML export RSS")
	}
	raw := run02LargeDynamicActorProjectJSON(t)
	body := string(raw)
	raw = nil
	run02MeasureConcurrentHTMLExportWorkingSet(t, "maximum-structure-dynamic-actors", body)
}

func run02MeasureConcurrentHTMLExportWorkingSet(t *testing.T, fixture string, body string) {
	runtime.GC()
	debug.FreeOSMemory()
	baseline := run02RSSBytes()
	var heapSamples [1]metrics.Sample
	heapSamples[0].Name = "/memory/classes/heap/objects:bytes"
	metrics.Read(heapSamples[:])
	heapBaseline := int64(heapSamples[0].Value.Uint64())
	heapPeak := heapBaseline
	app := &studio{files: os.DirFS("../../web"), jobSlots: newEngineJobSlots()}
	start := make(chan struct{})
	var workers sync.WaitGroup
	results := make(chan int, 2)
	for i := 0; i < 2; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			<-start
			request := httptest.NewRequest(http.MethodPost, "/api/export", strings.NewReader(body))
			request.Header.Set("Content-Type", "application/json")
			response := &run02SinkResponse{header: make(http.Header)}
			app.exportRoute(response, request)
			results <- response.status
		}()
	}
	close(start)
	peak := baseline
	finished := make(chan struct{})
	go func() { workers.Wait(); close(finished) }()
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
measuring:
	for {
		select {
		case <-finished:
			if current := run02RSSBytes(); current > peak {
				peak = current
			}
			metrics.Read(heapSamples[:])
			if current := int64(heapSamples[0].Value.Uint64()); current > heapPeak {
				heapPeak = current
			}
			break measuring
		case <-ticker.C:
			if current := run02RSSBytes(); current > peak {
				peak = current
			}
			metrics.Read(heapSamples[:])
			if current := int64(heapSamples[0].Value.Uint64()); current > heapPeak {
				heapPeak = current
			}
		}
	}
	close(results)
	for status := range results {
		if status != http.StatusOK {
			t.Errorf("HTML export status = %d", status)
		}
	}
	var after runtime.MemStats
	runtime.ReadMemStats(&after)
	reserved := 2 * htmlExportMemoryReservationBytes(int64(len(body)))
	t.Logf("fixture=%s rss baseline=%d peak=%d delta=%d bytes_per_project=%d reservation=%d heap_objects_baseline=%d heap_objects_peak=%d heap_objects_delta=%d heap_alloc_after=%d total_alloc=%d fixture_bytes=%d", fixture, baseline, peak, peak-baseline, (peak-baseline)/2, reserved, heapBaseline, heapPeak, heapPeak-heapBaseline, after.HeapAlloc, after.TotalAlloc, len(body))
	if baseline == 0 || peak < baseline {
		t.Fatal("could not sample Linux process RSS")
	}
	if peak-baseline > reserved {
		t.Fatalf("observed concurrent export RSS delta %d exceeded estimated reservation %d", peak-baseline, reserved)
	}
}

func BenchmarkRUN02ProjectHeaderAllocation(b *testing.B) {
	raw := run02LargeProjectJSON(b)
	b.SetBytes(int64(len(raw)))
	b.ReportAllocs()
	b.Run("legacy RawMessage fields", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			var header struct {
				Version int
				Objects json.RawMessage
				Levels  json.RawMessage
			}
			if err := json.Unmarshal(raw, &header); err != nil {
				b.Fatal(err)
			}
			if header.Version != gameProjectFormatVersion || len(header.Levels) == 0 {
				b.Fatal("legacy header did not read the project level data")
			}
		}
	})
	b.Run("source spans", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			version, hasObjects, hasLevels, err := parseProjectHeader(raw)
			if err != nil {
				b.Fatal(err)
			}
			if version != gameProjectFormatVersion || hasObjects || !hasLevels {
				b.Fatal("span header did not read the project level data")
			}
		}
	})
}
