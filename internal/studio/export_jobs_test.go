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
	"strings"
	"testing"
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

type cancelAfterContextChecks struct {
	context.Context
	cancel     context.CancelFunc
	cancelAt   int
	checkCount int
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

func TestExportRouteStopsAssemblyAfterRequestCancellation(t *testing.T) {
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
