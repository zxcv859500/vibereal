package studioapp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"runtime/debug"
	"runtime/metrics"
	"strconv"
	"strings"
	"sync"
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
