package studioapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"
)

type cancelOnOpenFS struct {
	fs.FS
	cancel   context.CancelFunc
	cancelAt string
	opened   []string
}

func (f *cancelOnOpenFS) Open(name string) (fs.File, error) {
	f.opened = append(f.opened, name)
	if name == f.cancelAt {
		f.cancel()
	}
	return f.FS.Open(name)
}

type blockingOpenFS struct {
	fs.FS
	name    string
	entered chan struct{}
	release chan struct{}
	once    sync.Once
}

func (f *blockingOpenFS) Open(name string) (fs.File, error) {
	if name == f.name {
		f.once.Do(func() {
			close(f.entered)
			<-f.release
		})
	}
	return f.FS.Open(name)
}

type cancelAfterContextChecks struct {
	context.Context
	cancel     context.CancelFunc
	cancelAt   int
	checkCount int
}

func useTemporaryHTMLExportDirectory(t *testing.T) string {
	t.Helper()
	directory := t.TempDir()
	for _, key := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(key, directory)
	}
	return directory
}

func htmlExportMemoryReservedForTest(app *studio) int64 {
	app.htmlExportMu.Lock()
	defer app.htmlExportMu.Unlock()
	return app.htmlExportBytes
}

func (c *cancelAfterContextChecks) Err() error {
	c.checkCount++
	if c.checkCount == c.cancelAt {
		c.cancel()
	}
	return c.Context.Err()
}

func holdEngineJobSlot(t *testing.T, app *studio) (context.CancelFunc, <-chan error) {
	t.Helper()
	app.jobSlots = make(chan struct{}, 1)
	app.jobSlots <- struct{}{}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		_, err := app.jobs.acquire(ctx, app.jobSlots, engineJobPriorityUrgent, maxQueuedEngineJobBytes)
		done <- err
	}()
	deadline := time.Now().Add(time.Second)
	for {
		app.jobs.mu.Lock()
		queued := len(app.jobs.queue)
		app.jobs.mu.Unlock()
		if queued == 1 {
			return cancel, done
		}
		if time.Now().After(deadline) {
			cancel()
			t.Fatal("queue blocker was not admitted")
		}
		time.Sleep(time.Millisecond)
	}
}

func releaseEngineJobSlot(t *testing.T, app *studio, cancel context.CancelFunc, done <-chan error) {
	t.Helper()
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("queue blocker cancellation = %v", err)
	}
	app.jobs.releaseSlot(app.jobSlots)()
}

func TestExportRouteReturnsRetryableWhenQueueIsFullBeforeReadingBody(t *testing.T) {
	app := &studio{}
	cancel, blocker := holdEngineJobSlot(t, app)
	defer releaseEngineJobSlot(t, app, cancel, blocker)
	body := &observedJobRequestBody{reader: strings.NewReader(`{}`)}
	request := httptest.NewRequest(http.MethodPost, "/api/export", strings.NewReader(`{}`))
	request.Body = body
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Vibe-Job-ID", "browser_export_full")
	response := httptest.NewRecorder()
	app.exportRoute(response, request)
	if response.Code != http.StatusTooManyRequests || response.Header().Get("Retry-After") != "1" {
		t.Fatalf("full export queue response = %d Retry-After=%q body=%s", response.Code, response.Header().Get("Retry-After"), response.Body.String())
	}
	if body.reads != 0 {
		t.Fatal("full queue read the export body before admission")
	}
}

func TestExportRoutePublishesTrackedQueueStatusAndCleansUpCancellation(t *testing.T) {
	app := &studio{}
	app.jobSlots = make(chan struct{}, 1)
	app.jobSlots <- struct{}{}
	defer func() { app.jobs.releaseSlot(app.jobSlots)() }()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	body := &observedJobRequestBody{reader: strings.NewReader(`{}`)}
	request := httptest.NewRequest(http.MethodPost, "/api/export", strings.NewReader(`{}`)).WithContext(ctx)
	request.Body = body
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Vibe-Job-ID", "browser_export_waiting")
	response := httptest.NewRecorder()
	finished := make(chan struct{})
	go func() {
		app.exportRoute(response, request)
		close(finished)
	}()
	deadline := time.Now().Add(time.Second)
	for {
		status, ok := app.jobs.status("browser_export_waiting", app.jobSlots)
		if ok && status.Phase == "queued" {
			if status.Position != 1 || status.Active != 1 || status.Capacity != 1 || status.Queued != 1 {
				t.Fatalf("queued export status = %+v", status)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("export did not enter tracked queue: %+v, %v", status, ok)
		}
		time.Sleep(time.Millisecond)
	}
	statusResponse := httptest.NewRecorder()
	app.jobStatusRoute(statusResponse, httptest.NewRequest(http.MethodGet, "/api/runtime/job/status?id=browser_export_waiting", nil))
	var status engineJobStatus
	if statusResponse.Code != http.StatusOK || json.Unmarshal(statusResponse.Body.Bytes(), &status) != nil || status.Phase != "queued" || status.Position != 1 {
		t.Fatalf("queued export status endpoint = %d %s", statusResponse.Code, statusResponse.Body.String())
	}
	if body.reads != 0 {
		t.Fatal("queued export body was read before admission")
	}
	cancel()
	select {
	case <-finished:
	case <-time.After(time.Second):
		t.Fatal("cancelled queued export did not return")
	}
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("cancelled export response = %d %s", response.Code, response.Body.String())
	}
	if _, ok := app.jobs.status("browser_export_waiting", app.jobSlots); ok {
		t.Fatal("cancelled export left a tracked queue ticket")
	}
}

func TestExportRouteKeepsConcurrentExportInTrackedQueue(t *testing.T) {
	temporaryDirectory := useTemporaryHTMLExportDirectory(t)
	files := &blockingOpenFS{
		FS:      os.DirFS("../../web"),
		name:    "player.tmpl",
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	var releaseOnce sync.Once
	resumeHTMLAssembly := func() { releaseOnce.Do(func() { close(files.release) }) }
	defer resumeHTMLAssembly()
	app := &studio{files: files, jobSlots: make(chan struct{}, 1)}
	project := releaseProjectFixture(t, 13)
	raw, err := project.portable()
	if err != nil {
		t.Fatal("portable export fixture", err)
	}

	firstRequest := httptest.NewRequest(http.MethodPost, "/api/export", strings.NewReader(string(raw)))
	firstRequest.Header.Set("Content-Type", "application/json")
	firstRequest.Header.Set("X-Vibe-Job-ID", "browser_export_first")
	firstResponse := httptest.NewRecorder()
	firstDone := make(chan struct{})
	go func() {
		app.exportRoute(firstResponse, firstRequest)
		close(firstDone)
	}()
	select {
	case <-files.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("first export did not reach HTML assembly")
	}

	secondContext, cancelSecond := context.WithCancel(t.Context())
	defer cancelSecond()
	secondBody := &observedJobRequestBody{reader: strings.NewReader(string(raw))}
	secondRequest := httptest.NewRequest(http.MethodPost, "/api/export", strings.NewReader(string(raw))).WithContext(secondContext)
	secondRequest.Body = secondBody
	secondRequest.Header.Set("Content-Type", "application/json")
	secondRequest.Header.Set("X-Vibe-Job-ID", "browser_export_second")
	secondResponse := httptest.NewRecorder()
	secondDone := make(chan struct{})
	go func() {
		app.exportRoute(secondResponse, secondRequest)
		close(secondDone)
	}()

	deadline := time.Now().Add(time.Second)
	for {
		status, ok := app.jobs.status("browser_export_second", app.jobSlots)
		if ok && status.Phase == "queued" {
			if status.Position != 1 || status.Active != 1 || status.Capacity != 1 || status.Queued != 1 {
				t.Fatalf("overlapping export queue status = %+v", status)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("overlapping export did not enter the tracked queue: %+v, %v", status, ok)
		}
		time.Sleep(time.Millisecond)
	}
	if secondBody.reads != 0 {
		t.Fatal("overlapping queued export body was read before admission")
	}
	cancelSecond()
	select {
	case <-secondDone:
	case <-time.After(10 * time.Second):
		t.Fatal("cancelled overlapping export did not leave the queue")
	}
	if secondResponse.Code != http.StatusUnprocessableEntity {
		t.Fatalf("cancelled overlapping export response = %d %s", secondResponse.Code, secondResponse.Body.String())
	}
	if _, ok := app.jobs.status("browser_export_second", app.jobSlots); ok {
		t.Fatal("cancelled overlapping export retained a tracked status")
	}
	resumeHTMLAssembly()
	select {
	case <-firstDone:
	case <-time.After(10 * time.Second):
		t.Fatal("first export did not finish after HTML assembly resumed")
	}
	if firstResponse.Code != http.StatusOK {
		t.Fatalf("first export response = %d %s", firstResponse.Code, firstResponse.Body.String())
	}
	if entries, err := os.ReadDir(temporaryDirectory); err != nil || len(entries) != 0 {
		t.Fatalf("overlapping exports left temporary files: %v, err=%v", entries, err)
	}
}

func TestExportRouteStopsAssemblyAfterRequestCancellation(t *testing.T) {
	temporaryDirectory := useTemporaryHTMLExportDirectory(t)
	ctx, cancel := context.WithCancel(context.Background())
	files := &cancelOnOpenFS{
		FS:       os.DirFS("../../web"),
		cancel:   cancel,
		cancelAt: "scene/transforms.js",
	}
	app := &studio{files: files, jobSlots: make(chan struct{}, 1)}
	project := releaseProjectFixture(t, 13)
	raw, err := project.portable()
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/export", strings.NewReader(string(raw))).WithContext(ctx)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Vibe-Job-ID", "browser_export_cancelled")
	response := httptest.NewRecorder()
	app.exportRoute(response, request)
	cancel()

	if response.Body.Len() != 0 || response.Header().Get("Content-Type") != "" {
		t.Fatalf("cancelled export returned a response: headers=%v body=%d bytes", response.Header(), response.Body.Len())
	}
	for _, name := range files.opened {
		if name == "scene/value_types.js" || name == "scene/components.js" {
			t.Fatalf("export continued embedding runtime resources after cancellation: opened %s", name)
		}
	}
	if _, ok := app.jobs.status("browser_export_cancelled", app.jobSlots); ok {
		t.Fatal("cancelled export retained its tracked job status")
	}
	if entries, err := os.ReadDir(temporaryDirectory); err != nil || len(entries) != 0 {
		t.Fatalf("cancelled export left temporary files: %v, err=%v", entries, err)
	}
}

func TestExportRouteStreamsRuntimeResourcesBeforeOpeningNextResource(t *testing.T) {
	temporaryDirectory := useTemporaryHTMLExportDirectory(t)
	files := &blockingOpenFS{
		FS:      os.DirFS("../../web"),
		name:    "game-ui/layout.js",
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	var releaseOnce sync.Once
	resumeHTMLAssembly := func() { releaseOnce.Do(func() { close(files.release) }) }
	defer resumeHTMLAssembly()
	app := &studio{files: files, jobSlots: newEngineJobSlots()}
	project := releaseProjectFixture(t, 13)
	raw, err := project.portable()
	if err != nil {
		t.Fatal("portable export fixture", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	request := httptest.NewRequest(http.MethodPost, "/api/export", strings.NewReader(string(raw))).WithContext(ctx)
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		app.exportRoute(response, request)
		close(done)
	}()
	select {
	case <-files.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("export did not reach the embedded runtime resource")
	}
	entries, err := os.ReadDir(temporaryDirectory)
	if err != nil || len(entries) != 1 {
		t.Fatalf("blocked runtime resource temporary files = %v, err=%v", entries, err)
	}
	info, err := os.Stat(filepath.Join(temporaryDirectory, entries[0].Name()))
	if err != nil {
		t.Fatal("stat staged HTML prefix", err)
	}
	if info.Size() == 0 {
		t.Fatal("HTML prefix was not written before opening the runtime resource")
	}
	cancel()
	resumeHTMLAssembly()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("cancelled streamed resource export did not return")
	}
	if response.Body.Len() != 0 || response.Header().Get("Content-Type") != "" {
		t.Fatalf("cancelled streamed resource export returned a response: headers=%v body=%d bytes", response.Header(), response.Body.Len())
	}
	if remaining, err := os.ReadDir(temporaryDirectory); err != nil || len(remaining) != 0 {
		t.Fatalf("cancelled runtime resource export left temporary files: %v, err=%v", remaining, err)
	}
}

func TestExportGameReleasesProjectBeforeOpeningRuntimeResource(t *testing.T) {
	for _, test := range []struct {
		name    string
		version int
	}{
		{name: "legacy_single_scene", version: 1},
		{name: "compiled_project_and_game_ui", version: 13},
	} {
		t.Run(test.name, func(t *testing.T) {
			temporaryDirectory := useTemporaryHTMLExportDirectory(t)
			files := &blockingOpenFS{
				FS:      os.DirFS("../../web"),
				name:    "game-ui/layout.js",
				entered: make(chan struct{}),
				release: make(chan struct{}),
			}
			var releaseOnce sync.Once
			resume := func() { releaseOnce.Do(func() { close(files.release) }) }
			defer resume()

			app := &studio{files: files}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			project := releaseProjectFixture(t, test.version)
			var wantUI *GameUI
			if test.version == 13 {
				project = gameUITestProject(t)
				wantUI = project.UI
				project.ProjectFunctions = []LogicFunction{{
					ID: "remove_actor", Name: "Remove Actor",
					Parameters: []LogicParameter{{ID: "target", Name: "Target", Type: "actor"}},
					Locals:     []LogicLocal{}, ReturnType: "void",
					Actions: []LogicAction{{Type: "destroy", Target: json.RawMessage(`{"kind":"parameter","parameter":"target"}`)}},
				}}
			}
			var output bytes.Buffer
			done := make(chan error, 1)
			go func() { done <- app.exportGameToContext(ctx, &project, &output) }()
			select {
			case <-files.entered:
			case <-time.After(10 * time.Second):
				t.Fatal("export did not reach the embedded runtime resource")
			}
			if !reflect.DeepEqual(project, GameProject{}) {
				t.Fatal("export retained the project source graph while streaming runtime resources")
			}
			if output.Len() == 0 {
				t.Fatal("HTML prefix was not written before opening the runtime resource")
			}
			entries, err := os.ReadDir(temporaryDirectory)
			if err != nil {
				t.Fatal("read staged HTML files:", err)
			}
			if test.version == 13 {
				foundGameUI, foundRuntimeLevels := false, false
				for _, entry := range entries {
					info, err := entry.Info()
					if err != nil || info.Size() == 0 {
						t.Fatalf("staged HTML file %q has size %v, info error = %v", entry.Name(), info, err)
					}
					switch {
					case strings.HasPrefix(entry.Name(), "vibereal-game-ui-"):
						foundGameUI = true
					case strings.HasPrefix(entry.Name(), "vibereal-runtime-levels-"):
						foundRuntimeLevels = true
					default:
						t.Fatalf("compiled project staged unexpected file %q", entry.Name())
					}
				}
				if len(entries) != 2 || !foundGameUI || !foundRuntimeLevels {
					t.Fatalf("compiled project staged files = %v, want Game UI and dynamic runtime catalogs", entries)
				}
			} else if len(entries) != 0 {
				t.Fatalf("legacy project unexpectedly staged files: %v", entries)
			}
			resume()
			select {
			case err := <-done:
				if err != nil {
					t.Fatalf("export error = %v", err)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("runtime resource export did not return")
			}
			if test.version == 13 {
				payload := htmlReleasePayload(t, output.String())
				if !bytes.Contains(payload, []byte(`"runtimeLevels"`)) {
					t.Fatal("dynamic actor runtime data was lost while releasing source project graphs")
				}
				var gameUI struct {
					UI         *GameUI                    `json:"ui"`
					ImageSizes map[string]gameUIImageInfo `json:"imageSizes"`
				}
				uiPayload := htmlGameUIPayload(t, output.String())
				if err := json.Unmarshal(uiPayload, &gameUI); err != nil || !reflect.DeepEqual(gameUI.UI, wantUI) {
					t.Fatal("Game UI runtime data was lost while releasing source project graphs", err)
				}
				wantImageSizes, err := gameUIImageMetadata(wantUI)
				if err != nil {
					t.Fatal("measure expected Game UI image metadata:", err)
				}
				expectedUIPayload, err := json.Marshal(struct {
					UI         *GameUI                    `json:"ui"`
					ImageSizes map[string]gameUIImageInfo `json:"imageSizes"`
				}{UI: wantUI, ImageSizes: wantImageSizes})
				if err != nil || !bytes.Equal(uiPayload, expectedUIPayload) {
					t.Fatalf("staged Game UI catalog differs from json.Marshal: marshal error = %v", err)
				}
			}
			if entries, err := os.ReadDir(temporaryDirectory); err != nil || len(entries) != 0 {
				t.Fatalf("completed export left staged files: %v, err=%v", entries, err)
			}
		})
	}
}

func TestExportGameRemovesStagedUIWhenRuntimeTemplateIsCanceled(t *testing.T) {
	temporaryDirectory := useTemporaryHTMLExportDirectory(t)
	files := &blockingOpenFS{
		FS:      os.DirFS("../../web"),
		name:    "game-ui/layout.js",
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	var releaseOnce sync.Once
	resume := func() { releaseOnce.Do(func() { close(files.release) }) }
	defer resume()

	app := &studio{files: files}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	project := gameUITestProject(t)
	done := make(chan error, 1)
	go func() {
		var output bytes.Buffer
		done <- app.exportGameToContext(ctx, &project, &output)
	}()
	select {
	case <-files.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("export did not reach the embedded runtime resource")
	}
	entries, err := os.ReadDir(temporaryDirectory)
	if err != nil || len(entries) != 1 || !strings.HasPrefix(entries[0].Name(), "vibereal-game-ui-") {
		t.Fatalf("staged Game UI files before cancellation = %v, err=%v", entries, err)
	}
	cancel()
	resume()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("canceled HTML export error = %v, want context canceled", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("canceled Game UI export did not return")
	}
	if entries, err := os.ReadDir(temporaryDirectory); err != nil || len(entries) != 0 {
		t.Fatalf("canceled export left staged Game UI files: %v, err=%v", entries, err)
	}
}

func TestGameHTMLReleasesSceneBeforeOpeningRuntimeResource(t *testing.T) {
	files := &blockingOpenFS{
		FS:      os.DirFS("../../web"),
		name:    "game-ui/layout.js",
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	var releaseOnce sync.Once
	resume := func() { releaseOnce.Do(func() { close(files.release) }) }
	defer resume()

	app := &studio{files: files}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	project := releaseProjectFixture(t, 1)
	scene := project.Levels[0].Scene
	var output bytes.Buffer
	done := make(chan error, 1)
	go func() { done <- app.gameHTMLToContext(ctx, &scene, &output) }()
	select {
	case <-files.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("export did not reach the embedded runtime resource")
	}
	if !reflect.DeepEqual(scene, Scene{}) {
		t.Fatal("export retained the source scene while streaming runtime resources")
	}
	if output.Len() == 0 {
		t.Fatal("HTML prefix was not written before opening the runtime resource")
	}
	cancel()
	resume()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("cancelled export error = %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("cancelled runtime resource export did not return")
	}
}

func TestHTMLTokenSourceReplacementMatchesSinglePassReplacement(t *testing.T) {
	files := fstest.MapFS{
		"runtime.js": &fstest.MapFile{Data: []byte("runtime: @@NAME@@")},
	}
	jsonPayload := []byte(`{"text":"@@NAME@@"}`)
	template := "@@NAME@@|@@RUNTIME@@|@@RUNTIME@@|@@JSON@@|@@JSON@@|@@MISSING@@"
	replacements := []htmlTokenReplacement{
		{token: "@@NAME@@", value: "<studio>"},
		{token: "@@RUNTIME@@", path: "runtime.js"},
		{token: "@@JSON@@", content: jsonPayload},
		{token: "@@MISSING@@", value: ""},
	}
	legacy := strings.NewReplacer(
		"@@NAME@@", "<studio>",
		"@@RUNTIME@@", "runtime: @@NAME@@",
		"@@JSON@@", string(jsonPayload),
		"@@MISSING@@", "",
	).Replace(template)
	var streamed strings.Builder
	if err := replaceHTMLTokenSourcesToContext(context.Background(), template, replacements, files, &streamed); err != nil {
		t.Fatal("stream replacement:", err)
	}
	if streamed.String() != legacy {
		t.Fatalf("streamed replacement = %q, want one-pass output %q", streamed.String(), legacy)
	}
	if replacements[2].content != nil {
		t.Fatal("streamed JSON replacement retained its input buffer")
	}
}

func TestHTMLTokenSourceReplacementReleasesJSONBeforeRuntimeResource(t *testing.T) {
	files := &blockingOpenFS{
		FS:      fstest.MapFS{"runtime.js": &fstest.MapFile{Data: []byte("runtime")}},
		name:    "runtime.js",
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	var releaseOnce sync.Once
	resume := func() { releaseOnce.Do(func() { close(files.release) }) }
	defer resume()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	input := []byte(`{"large":"payload"}`)
	replacements := []htmlTokenReplacement{
		{token: "@@JSON@@", content: input},
		{token: "@@RUNTIME@@", path: "runtime.js"},
	}
	input = nil
	var output bytes.Buffer
	done := make(chan error, 1)
	go func() {
		done <- replaceHTMLTokenSourcesToContext(ctx, "@@JSON@@@@RUNTIME@@", replacements, files, &output)
	}()
	select {
	case <-files.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("replacement did not reach the embedded runtime resource")
	}
	if replacements[0].content != nil {
		t.Fatal("JSON replacement buffer was still retained before runtime resource streaming")
	}
	if output.String() != `{"large":"payload"}` {
		t.Fatalf("written JSON prefix = %q", output.String())
	}
	cancel()
	resume()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("cancelled replacement error = %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("cancelled replacement did not return")
	}
}

func TestHTMLExportTemplateReplacementStopsAtCancellation(t *testing.T) {
	base, cancel := context.WithCancel(context.Background())
	ctx := &cancelAfterContextChecks{Context: base, cancel: cancel, cancelAt: 3}
	var captured bytes.Buffer
	writer := htmlExportContextWriter{ctx: ctx, dst: &captured}
	_, err := strings.NewReplacer("@@TOKEN@@", "value").WriteString(writer, strings.Repeat("x", 3*htmlExportWriteChunkBytes))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("template replacement error = %v, want context cancellation", err)
	}
	if captured.Len() != 2*htmlExportWriteChunkBytes {
		t.Fatalf("template replacement wrote %d bytes after cancellation; want two chunks (%d)", captured.Len(), 2*htmlExportWriteChunkBytes)
	}
}

func TestHTMLExportLimitWriterDoesNotWritePastLimit(t *testing.T) {
	var captured bytes.Buffer
	writer := htmlExportLimitWriter{dst: &captured, remaining: 5}
	if count, err := writer.Write([]byte("1234")); err != nil || count != 4 {
		t.Fatalf("write below HTML limit = %d, %v", count, err)
	}
	if count, err := writer.Write([]byte("56")); count != 0 || !errors.Is(err, errHTMLExportTooLarge) {
		t.Fatalf("write above HTML limit = %d, %v", count, err)
	}
	if captured.String() != "1234" || writer.remaining != 1 {
		t.Fatalf("limited output = %q with %d bytes left", captured.String(), writer.remaining)
	}
}

func TestExportRouteStreamsCompleteHTMLAndRemovesTemporaryFile(t *testing.T) {
	temporaryDirectory := useTemporaryHTMLExportDirectory(t)
	app := &studio{files: os.DirFS("../../web"), jobSlots: newEngineJobSlots()}
	project := releaseProjectFixture(t, 13)
	original := project
	want, err := app.exportGame(project)
	if err != nil {
		t.Fatal("string export fixture", err)
	}
	if !reflect.DeepEqual(project, original) {
		t.Fatal("string export mutated its caller's project")
	}
	raw, err := project.portable()
	if err != nil {
		t.Fatal("portable export fixture", err)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/export", strings.NewReader(string(raw)))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	app.exportRoute(response, request)
	if response.Code != http.StatusOK || response.Body.String() != want {
		t.Fatalf("streamed export = %d bytes=%d, want 200 and %d bytes", response.Code, response.Body.Len(), len(want))
	}
	if entries, err := os.ReadDir(temporaryDirectory); err != nil || len(entries) != 0 {
		t.Fatalf("successful export left temporary files: %v, err=%v", entries, err)
	}
	if reserved := htmlExportMemoryReservedForTest(app); reserved != 0 {
		t.Fatalf("successful export retained %d bytes of memory reservation", reserved)
	}
}

func TestExportRouteRejectsOversizedHTMLWithoutStartingDownload(t *testing.T) {
	temporaryDirectory := useTemporaryHTMLExportDirectory(t)
	app := &studio{files: os.DirFS("../../web"), jobSlots: newEngineJobSlots()}
	project := releaseProjectFixture(t, 13)
	raw, err := project.portable()
	if err != nil {
		t.Fatal("portable export fixture", err)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/export", strings.NewReader(string(raw)))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	app.exportRouteWithOutputLimit(response, request, 8)
	if response.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized export response = %d %s", response.Code, response.Body.String())
	}
	if strings.Contains(response.Header().Get("Content-Type"), "text/html") || response.Header().Get("Content-Disposition") != "" {
		t.Fatalf("oversized export started an HTML download: headers=%v", response.Header())
	}
	if strings.Contains(strings.ToLower(response.Body.String()), "<html") {
		t.Fatal("oversized export returned a partial HTML document")
	}
	if entries, err := os.ReadDir(temporaryDirectory); err != nil || len(entries) != 0 {
		t.Fatalf("oversized export left temporary files: %v, err=%v", entries, err)
	}
	if reserved := htmlExportMemoryReservedForTest(app); reserved != 0 {
		t.Fatalf("failed export retained %d bytes of memory reservation", reserved)
	}
}

func TestExportRouteRejectsProjectsThatCannotFitInQueuedNormalBudgetBeforeReadingBody(t *testing.T) {
	for _, test := range []struct {
		name          string
		contentLength int64
	}{
		{name: "known project at normal queue budget", contentLength: maxQueuedNormalJobBytes},
		{name: "known project above normal queue budget", contentLength: maxQueuedNormalJobBytes + 1},
		{name: "known maximum HTML project", contentLength: maxGameFileBytes},
		{name: "unknown project length reserves maximum HTML input", contentLength: -1},
	} {
		t.Run(test.name, func(t *testing.T) {
			app := &studio{jobSlots: make(chan struct{}, 1)}
			app.jobSlots <- struct{}{}
			defer func() { app.jobs.releaseSlot(app.jobSlots)() }()
			body := &observedJobRequestBody{reader: strings.NewReader(`{}`)}
			request := httptest.NewRequest(http.MethodPost, "/api/export", strings.NewReader(`{}`))
			request.Body = body
			request.ContentLength = test.contentLength
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("X-Vibe-Job-ID", "browser_export_budget")
			response := httptest.NewRecorder()
			app.exportRoute(response, request)
			if response.Code != http.StatusTooManyRequests || response.Header().Get("Retry-After") != "1" {
				t.Fatalf("unreservable queued export = %d Retry-After=%q body=%s", response.Code, response.Header().Get("Retry-After"), response.Body.String())
			}
			if body.reads != 0 {
				t.Fatal("unreservable export body was read before queue admission")
			}
			if _, ok := app.jobs.status("browser_export_budget", app.jobSlots); ok {
				t.Fatal("rejected export retained a tracked status")
			}
		})
	}
}

func TestExportRouteRejectsAggregateMemoryReservationBeforeReadingBody(t *testing.T) {
	app := &studio{jobSlots: make(chan struct{}, 1)}
	largeExportReservation := htmlExportMemoryReservationBytes(maxGameFileBytes)
	if largeExportReservation != 512<<20 {
		t.Fatalf("maximum-project HTML export reservation = %d, want 512 MiB", largeExportReservation)
	}
	if 2*largeExportReservation <= maxAggregateHTMLExportMemoryBytes {
		t.Fatal("two maximum-project exports should exceed the aggregate HTML export budget")
	}
	release, reserved := app.reserveHTMLExportMemory(largeExportReservation)
	if !reserved {
		t.Fatal("first maximum-project export should fit the aggregate budget")
	}
	defer release()

	body := &observedJobRequestBody{reader: strings.NewReader(`{}`)}
	request := httptest.NewRequest(http.MethodPost, "/api/export", strings.NewReader(`{}`))
	request.Body = body
	request.ContentLength = maxGameFileBytes
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Vibe-Job-ID", "browser_export_memory")
	response := httptest.NewRecorder()
	app.exportRoute(response, request)
	if response.Code != http.StatusTooManyRequests || response.Header().Get("Retry-After") != "1" {
		t.Fatalf("aggregate memory rejection = %d Retry-After=%q body=%s", response.Code, response.Header().Get("Retry-After"), response.Body.String())
	}
	if !strings.Contains(response.Body.String(), errHTMLExportMemoryReserved.Error()) {
		t.Fatalf("aggregate memory response did not explain the retry: %s", response.Body.String())
	}
	if body.reads != 0 {
		t.Fatal("aggregate memory rejection read the export body")
	}
	if _, ok := app.jobs.status("browser_export_memory", app.jobSlots); ok {
		t.Fatal("rejected export retained a tracked status")
	}
	reservedAfterRejection := htmlExportMemoryReservedForTest(app)
	if reservedAfterRejection != largeExportReservation {
		t.Fatalf("rejected export changed the existing memory reservation: %d", reservedAfterRejection)
	}
	release()
	release()
	fullRelease, reserved := app.reserveHTMLExportMemory(maxAggregateHTMLExportMemoryBytes)
	if !reserved {
		t.Fatal("released reservation did not restore the full aggregate budget")
	}
	fullRelease()
}

func TestExportRouteKeepsLargeProjectBodyLimitWhenSlotIsFree(t *testing.T) {
	app := &studio{files: os.DirFS("../../web"), jobSlots: make(chan struct{}, 1)}
	scene, err := json.Marshal(sample())
	if err != nil {
		t.Fatal(err)
	}
	if len(scene) > maxHTTPJobPayloadBytes {
		t.Fatal("fixture unexpectedly exceeds the engine job payload limit")
	}
	raw := append(scene, strings.Repeat(" ", maxQueuedNormalJobBytes+1-len(scene))...)
	request := httptest.NewRequest(http.MethodPost, "/api/export", strings.NewReader(string(raw)))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Vibe-Job-ID", "browser_export_large")
	response := httptest.NewRecorder()
	app.exportRoute(response, request)
	if response.Code != http.StatusOK || !strings.HasPrefix(response.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("large HTML export = %d %q %s", response.Code, response.Header().Get("Content-Type"), response.Body.String())
	}
	if !strings.Contains(response.Body.String(), "<!doctype html>") {
		t.Fatal("large export did not produce the playable HTML page")
	}
	if _, ok := app.jobs.status("browser_export_large", app.jobSlots); ok {
		t.Fatal("completed export retained its tracked job status")
	}
}
