package studioapp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"vibereal.studio/editor/internal/enginewire"
)

func TestBoundedJobProcess(t *testing.T) {
	mode := os.Getenv("VIBEREAL_JOB_FIXTURE")
	if mode == "" {
		return
	}
	_, _ = io.Copy(io.Discard, os.Stdin)
	if mode == "progress" || mode == "bad-progress" || mode == "incomplete-error" {
		if mode == "incomplete-error" {
			_, _ = io.WriteString(os.Stderr, `{"version":14,"type":"jobProgress","id":"job_progress","stage":"parse","completed":0,"total":1}`+"\n")
			_, _ = io.WriteString(os.Stdout, `{"version":14,"type":"jobResult","id":"job_progress","error":"OBJ fixture failure"}`)
			os.Exit(0)
		}
		_, _ = io.WriteString(os.Stderr, `{"version":14,"type":"jobProgress","id":"job_progress","stage":"parse","completed":0,"total":1}`+"\n")
		completed := 1
		if mode == "bad-progress" {
			completed = 0
		}
		_, _ = io.WriteString(os.Stderr, `{"version":14,"type":"jobProgress","id":"job_progress","stage":"parse","completed":`+strconv.Itoa(completed)+`,"total":1}`+"\n")
		if mode == "progress" {
			for _, stage := range []string{"normalize", "mesh"} {
				_, _ = io.WriteString(os.Stderr, `{"version":14,"type":"jobProgress","id":"job_progress","stage":"`+stage+`","completed":0,"total":1}`+"\n")
				_, _ = io.WriteString(os.Stderr, `{"version":14,"type":"jobProgress","id":"job_progress","stage":"`+stage+`","completed":1,"total":1}`+"\n")
			}
		}
		_, _ = io.WriteString(os.Stdout, "result")
		return
	}
	if mode == "flood" {
		for i := 0; i < enginewire.MaxJobResponseBytes/1024+2; i++ {
			_, _ = io.WriteString(os.Stdout, strings.Repeat("x", 1024))
		}
	}
	time.Sleep(time.Hour)
}

func TestJobProgressPipeValidatesAndStreamsEvents(t *testing.T) {
	for _, mode := range []string{"progress", "bad-progress"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestBoundedJobProcess$")
			cmd.Env = append(os.Environ(), "VIBEREAL_JOB_FIXTURE="+mode)
			var got []enginewire.JobProgress
			result, err := runEngineJobWithProgress(ctx, cancel, cmd, []byte(`{}`), "job_progress", func(progress enginewire.JobProgress) {
				got = append(got, progress)
			})
			if mode == "bad-progress" {
				if err == nil || cmd.ProcessState == nil || len(got) != 1 {
					t.Fatalf("invalid progress was accepted: result=%q events=%+v err=%v", result, got, err)
				}
				return
			}
			if err != nil || !strings.HasPrefix(string(result), "result") || len(got) != 6 || got[5].Stage != "mesh" || got[5].Completed != 1 {
				t.Fatalf("progress = %+v, result=%q, err=%v", got, result, err)
			}
		})
	}
}

func TestJobProgressDoesNotHideOBJParserErrors(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestBoundedJobProcess$")
	cmd.Env = append(os.Environ(), "VIBEREAL_JOB_FIXTURE=incomplete-error")
	result, err := runEngineJobWithProgress(ctx, cancel, cmd, []byte(`{}`), "job_progress", nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := enginewire.ParseJobResult(result, "job_progress")
	if err != nil || response.Error != "OBJ fixture failure" {
		t.Fatalf("parser failure was not preserved: %#v, %v", response, err)
	}
}

func TestJobProgressStateBoundsEventCount(t *testing.T) {
	state := jobProgressState{}
	for completed := 0; completed < enginewire.MaxJobProgressEvents; completed++ {
		progress := enginewire.JobProgress{Stage: "parse", Completed: completed, Total: enginewire.MaxJobProgressEvents + 1}
		if err := state.accept(progress); err != nil {
			t.Fatalf("progress event %d rejected: %v", completed+1, err)
		}
	}
	if err := state.accept(enginewire.JobProgress{Stage: "parse", Completed: enginewire.MaxJobProgressEvents, Total: enginewire.MaxJobProgressEvents + 1}); err == nil {
		t.Fatal("accepted more than the bounded event count")
	}
}

func TestJobOutputOverflowAndCancellationReapChild(t *testing.T) {
	for _, mode := range []string{"flood", "hang"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestBoundedJobProcess$")
			cmd.Env = append(os.Environ(), "VIBEREAL_JOB_FIXTURE="+mode)
			if mode == "hang" {
				time.AfterFunc(60*time.Millisecond, cancel)
			}
			_, err := runEngineJob(ctx, cancel, cmd, []byte(`{}`))
			if err == nil || cmd.ProcessState == nil {
				t.Fatal("job was not rejected and reaped", err)
			}
			if mode == "flood" && !strings.Contains(err.Error(), "크기") {
				t.Fatal(err)
			}
			if mode == "hang" && !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
		})
	}
}

func TestEngineJobQueuePrioritizesUrgentWorkAndKeepsFIFOWithinPriority(t *testing.T) {
	slots := make(chan struct{}, 1)
	slots <- struct{}{}
	var group jobGroup
	type outcome struct {
		name    string
		release func()
		err     error
	}
	started := make(chan outcome, 3)
	enqueue := func(name string, priority int) {
		go func() {
			release, err := group.acquire(t.Context(), slots, priority, 100)
			started <- outcome{name: name, release: release, err: err}
		}()
	}
	waitQueued := func(want int) {
		t.Helper()
		deadline := time.Now().Add(time.Second)
		for {
			group.mu.Lock()
			got := len(group.queue)
			group.mu.Unlock()
			if got == want {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("queued jobs = %d, want %d", got, want)
			}
			time.Sleep(time.Millisecond)
		}
	}
	for index, job := range []struct {
		name     string
		priority int
	}{{"background-1", engineJobPriorityNormal}, {"background-2", engineJobPriorityNormal}, {"preview", engineJobPriorityUrgent}} {
		enqueue(job.name, job.priority)
		waitQueued(index + 1)
	}
	group.releaseSlot(slots)()
	for _, want := range []string{"preview", "background-1", "background-2"} {
		select {
		case got := <-started:
			if got.err != nil || got.name != want || got.release == nil {
				t.Fatalf("next admitted job = %+v, want %q", got, want)
			}
			got.release()
		case <-time.After(time.Second):
			t.Fatalf("timed out waiting for %q", want)
		}
	}
	if len(slots) != 0 {
		t.Fatalf("slot token leaked: %d tokens remain", len(slots))
	}
}

func TestEngineJobQueueBoundsWaitingMemoryAndRemovesCanceledWork(t *testing.T) {
	slots := make(chan struct{}, 1)
	slots <- struct{}{}
	var group jobGroup
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		_, err := group.acquire(ctx, slots, engineJobPriorityUrgent, maxQueuedEngineJobBytes)
		done <- err
	}()
	deadline := time.Now().Add(time.Second)
	for {
		group.mu.Lock()
		queued := len(group.queue)
		group.mu.Unlock()
		if queued == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("job was not queued")
		}
		time.Sleep(time.Millisecond)
	}
	if _, err := group.acquire(t.Context(), slots, engineJobPriorityNormal, 1); !errors.Is(err, errEngineJobQueueFull) {
		t.Fatalf("over-budget job admission = %v", err)
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled queue wait = %v", err)
	}
	group.mu.Lock()
	queued, bytes := len(group.queue), group.queuedBytes
	reserved, active := group.admittedBytes, group.activeBytes
	group.mu.Unlock()
	if queued != 0 || bytes != 0 || reserved != 0 || active != 0 {
		t.Fatalf("cancelled job retained admission budget: jobs=%d queuedBytes=%d reservedBytes=%d activeBytes=%d", queued, bytes, reserved, active)
	}
	group.releaseSlot(slots)()
	if len(slots) != 0 {
		t.Fatal("slot token leaked after queue cancellation")
	}
}

func TestEngineJobRequestBudgetIncludesRunningAndQueuedWork(t *testing.T) {
	slots := make(chan struct{}, 1)
	var group jobGroup

	activeRelease, err := group.acquire(t.Context(), slots, engineJobPriorityUrgent, maxGameFileBytes)
	if err != nil {
		t.Fatal("active request admission", err)
	}
	type outcome struct {
		release func()
		err     error
	}
	queued := make(chan outcome, 1)
	go func() {
		release, err := group.acquire(t.Context(), slots, engineJobPriorityUrgent, maxQueuedEngineJobBytes)
		queued <- outcome{release: release, err: err}
	}()
	deadline := time.Now().Add(time.Second)
	for {
		group.mu.Lock()
		queuedJobs, queuedBytes := len(group.queue), group.queuedBytes
		reservedBytes, activeBytes := group.admittedBytes, group.activeBytes
		group.mu.Unlock()
		if queuedJobs == 1 {
			if queuedBytes != maxQueuedEngineJobBytes || reservedBytes != maxAdmittedEngineJobBytes || activeBytes != maxGameFileBytes {
				t.Fatalf("running + queued request reservations = queued %d/%d, reserved %d, active %d", queuedJobs, queuedBytes, reservedBytes, activeBytes)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("request did not enter the queue")
		}
		time.Sleep(time.Millisecond)
	}
	if _, err := group.acquire(t.Context(), slots, engineJobPriorityUrgent, 1); !errors.Is(err, errEngineJobQueueFull) {
		t.Fatalf("request beyond active + queued reservation cap = %v", err)
	}

	activeRelease()
	var queuedRelease func()
	select {
	case got := <-queued:
		if got.err != nil || got.release == nil {
			t.Fatalf("queued request was not dispatched after the active request released its budget: %+v", got)
		}
		queuedRelease = got.release
	case <-time.After(time.Second):
		t.Fatal("queued request was not dispatched")
	}
	group.mu.Lock()
	queuedJobs, queuedBytes := len(group.queue), group.queuedBytes
	reservedBytes, activeBytes := group.admittedBytes, group.activeBytes
	group.mu.Unlock()
	if queuedJobs != 0 || queuedBytes != 0 || reservedBytes != maxQueuedEngineJobBytes || activeBytes != maxQueuedEngineJobBytes {
		t.Fatalf("dispatched request reservation = queued %d/%d, reserved %d, active %d", queuedJobs, queuedBytes, reservedBytes, activeBytes)
	}

	queuedRelease()
	group.mu.Lock()
	reservedBytes, activeBytes = group.admittedBytes, group.activeBytes
	group.mu.Unlock()
	if reservedBytes != 0 || activeBytes != 0 || len(slots) != 0 {
		t.Fatalf("released request reservation leaked: reserved=%d active=%d slots=%d", reservedBytes, activeBytes, len(slots))
	}
}

func TestNormalJobRequestBudgetIsReservedAcrossActiveWork(t *testing.T) {
	slots := make(chan struct{}, 3)
	var group jobGroup

	normalRelease, err := group.acquire(t.Context(), slots, engineJobPriorityNormal, maxGameFileBytes)
	if err != nil {
		t.Fatal("normal request admission", err)
	}
	secondNormalRelease, err := group.acquire(t.Context(), slots, engineJobPriorityNormal, maxQueuedNormalJobBytes)
	if err != nil {
		t.Fatal("second normal request could not use its active + queued reserve", err)
	}
	if _, err := group.acquire(t.Context(), slots, engineJobPriorityNormal, 1); !errors.Is(err, errEngineJobQueueFull) {
		t.Fatalf("normal request exceeded its active + queued reserve: %v", err)
	}
	urgentRelease, err := group.acquire(t.Context(), slots, engineJobPriorityUrgent, maxQueuedNormalJobBytes)
	if err != nil {
		t.Fatal("urgent request could not use the reserved aggregate capacity", err)
	}
	group.mu.Lock()
	normalAdmitted, admitted, active := group.normalAdmittedBytes, group.admittedBytes, group.activeBytes
	group.mu.Unlock()
	if normalAdmitted != maxAdmittedNormalJobBytes || admitted != maxAdmittedEngineJobBytes || active != maxAdmittedEngineJobBytes {
		t.Fatalf("active request budgets = normal %d admitted %d active %d", normalAdmitted, admitted, active)
	}
	normalRelease()
	secondNormalRelease()
	urgentRelease()
	group.mu.Lock()
	normalAdmitted, admitted, active = group.normalAdmittedBytes, group.admittedBytes, group.activeBytes
	group.mu.Unlock()
	if normalAdmitted != 0 || admitted != 0 || active != 0 || len(slots) != 0 {
		t.Fatalf("released request budget leaked: normal %d admitted %d active %d slots %d", normalAdmitted, admitted, active, len(slots))
	}
}

func TestEngineJobResponseBudgetBoundsConcurrentChildrenAndQueuesTheNext(t *testing.T) {
	if maxAggregateJobResponseBytes != 64<<20 || maxEngineJobResponseSlots != 2 ||
		maxEngineJobResponseSlots*enginewire.MaxJobResponseBytes > maxAggregateJobResponseBytes {
		t.Fatalf("response buffer ceiling = %d bytes across %d child slots of %d bytes", maxAggregateJobResponseBytes, maxEngineJobResponseSlots, enginewire.MaxJobResponseBytes)
	}
	slots := newEngineJobSlots()
	if cap(slots) != maxEngineJobResponseSlots {
		t.Fatalf("engine job capacity = %d, want %d", cap(slots), maxEngineJobResponseSlots)
	}
	var group jobGroup
	group.statuses = make(map[string]engineJobStatus)
	first, err := group.acquireTracked(t.Context(), slots, engineJobPriorityUrgent, 1, "result-1")
	if err != nil {
		t.Fatal("first result-buffer reservation", err)
	}
	second, err := group.acquireTracked(t.Context(), slots, engineJobPriorityUrgent, 1, "result-2")
	if err != nil {
		t.Fatal("second result-buffer reservation", err)
	}
	third := make(chan func(), 1)
	go func() {
		release, err := group.acquireTracked(t.Context(), slots, engineJobPriorityUrgent, 1, "result-3")
		if err != nil {
			third <- nil
			return
		}
		third <- release
	}()
	deadline := time.Now().Add(time.Second)
	for {
		group.mu.Lock()
		queued := len(group.queue)
		group.mu.Unlock()
		if queued == 1 {
			status, ok := group.status("result-3", slots)
			if !ok || status.Phase != "queued" || status.Position != 1 || status.Active != 2 || status.Capacity != 2 {
				t.Fatalf("queued response-budget status = %+v, present=%v", status, ok)
			}
			break
		}
		if time.Now().After(deadline) {
			first()
			second()
			t.Fatal("third job did not wait behind the 64 MiB response-buffer budget")
		}
		time.Sleep(time.Millisecond)
	}
	first()
	var thirdRelease func()
	select {
	case thirdRelease = <-third:
		if thirdRelease == nil {
			t.Fatal("queued job failed after a result buffer was released")
		}
		status, ok := group.status("result-3", slots)
		if !ok || status.Phase != "running" || status.Active != 2 || status.Capacity != 2 {
			t.Fatalf("dispatched response-budget status = %+v, present=%v", status, ok)
		}
	case <-time.After(time.Second):
		t.Fatal("queued job was not dispatched after a result buffer was released")
	}
	second()
	thirdRelease()
	if len(slots) != 0 {
		t.Fatalf("result-buffer slots leaked: %d", len(slots))
	}
}

func TestEngineJobQueueReservesCountAndMemoryForUrgentWork(t *testing.T) {
	slots := make(chan struct{}, 1)
	slots <- struct{}{}
	var group jobGroup
	type waiting struct {
		cancel context.CancelFunc
		done   <-chan error
	}
	start := func(priority, size int) waiting {
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)
		go func() {
			_, err := group.acquire(ctx, slots, priority, size)
			done <- err
		}()
		return waiting{cancel: cancel, done: done}
	}
	waitQueued := func(want int) {
		t.Helper()
		deadline := time.Now().Add(time.Second)
		for {
			group.mu.Lock()
			got := len(group.queue)
			group.mu.Unlock()
			if got == want {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("queued jobs = %d, want %d", got, want)
			}
			time.Sleep(time.Millisecond)
		}
	}
	var normal []waiting
	for i := 0; i < maxQueuedNormalJobs; i++ {
		normal = append(normal, start(engineJobPriorityNormal, 1))
		waitQueued(i + 1)
	}
	if _, err := group.acquire(t.Context(), slots, engineJobPriorityNormal, 1); !errors.Is(err, errEngineJobQueueFull) {
		t.Fatalf("normal job consumed reserved queue slot: %v", err)
	}
	urgent := start(engineJobPriorityUrgent, 14<<20)
	waitQueued(maxQueuedEngineJobs)
	for _, job := range normal {
		job.cancel()
	}
	urgent.cancel()
	for _, job := range append(normal, urgent) {
		if err := <-job.done; !errors.Is(err, context.Canceled) {
			t.Fatalf("cancelled job wait = %v", err)
		}
	}
	group.releaseSlot(slots)()
	group.mu.Lock()
	queued, bytes, normalCount, normalBytes := len(group.queue), group.queuedBytes, group.normalJobs, group.normalBytes
	active, admitted, normalAdmitted := group.activeBytes, group.admittedBytes, group.normalAdmittedBytes
	group.mu.Unlock()
	if queued != 0 || bytes != 0 || normalCount != 0 || normalBytes != 0 || active != 0 || admitted != 0 || normalAdmitted != 0 {
		t.Fatalf("queue budget leaked: jobs=%d bytes=%d normalJobs=%d normalBytes=%d active=%d admitted=%d normalAdmitted=%d", queued, bytes, normalCount, normalBytes, active, admitted, normalAdmitted)
	}
}

func TestEngineJobQueuePreventsNormalWorkStarvation(t *testing.T) {
	slots := make(chan struct{}, 1)
	slots <- struct{}{}
	var group jobGroup
	type outcome struct {
		name    string
		release func()
		err     error
	}
	started := make(chan outcome, maxUrgentJobBurst+2)
	enqueue := func(name string, priority int) {
		go func() {
			release, err := group.acquire(t.Context(), slots, priority, 1)
			started <- outcome{name: name, release: release, err: err}
		}()
	}
	waitQueued := func(want int) {
		t.Helper()
		deadline := time.Now().Add(time.Second)
		for {
			group.mu.Lock()
			got := len(group.queue)
			group.mu.Unlock()
			if got == want {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("queued jobs = %d, want %d", got, want)
			}
			time.Sleep(time.Millisecond)
		}
	}
	jobs := []struct {
		name     string
		priority int
	}{{"normal", engineJobPriorityNormal}}
	for i := 0; i < maxUrgentJobBurst+1; i++ {
		jobs = append(jobs, struct {
			name     string
			priority int
		}{name: "urgent", priority: engineJobPriorityUrgent})
	}
	for index, job := range jobs {
		enqueue(job.name, job.priority)
		waitQueued(index + 1)
	}
	group.releaseSlot(slots)()
	want := []string{"urgent", "urgent", "urgent", "normal", "urgent"}
	for _, name := range want {
		got := <-started
		if got.err != nil || got.name != name || got.release == nil {
			t.Fatalf("next admitted job = %+v, want %q", got, name)
		}
		got.release()
	}
	group.mu.Lock()
	active, admitted, normalAdmitted := group.activeBytes, group.admittedBytes, group.normalAdmittedBytes
	group.mu.Unlock()
	if active != 0 || admitted != 0 || normalAdmitted != 0 || len(slots) != 0 {
		t.Fatalf("fairness dispatch leaked request budget: active=%d admitted=%d normal=%d slots=%d", active, admitted, normalAdmitted, len(slots))
	}
}

func TestEngineJobQueueStatusPositionMatchesFairnessDispatch(t *testing.T) {
	queue := []*queuedEngineJob{
		{ctx: t.Context(), priority: engineJobPriorityUrgent, tracking: "urgent-a"},
		{ctx: t.Context(), priority: engineJobPriorityUrgent, tracking: "urgent-b"},
		{ctx: t.Context(), priority: engineJobPriorityNormal, tracking: "normal-a"},
	}
	for _, test := range []struct {
		name        string
		urgentBurst int
		want        map[string]int
	}{
		{name: "urgent burst not exhausted", urgentBurst: 0, want: map[string]int{"urgent-a": 1, "urgent-b": 2, "normal-a": 3}},
		{name: "normal work is next after burst", urgentBurst: maxUrgentJobBurst, want: map[string]int{"normal-a": 1, "urgent-a": 2, "urgent-b": 3}},
	} {
		t.Run(test.name, func(t *testing.T) {
			group := jobGroup{
				queue:       append([]*queuedEngineJob(nil), queue...),
				statuses:    map[string]engineJobStatus{"urgent-a": {Phase: "queued"}, "urgent-b": {Phase: "queued"}, "normal-a": {Phase: "queued"}},
				urgentBurst: test.urgentBurst,
			}
			slots := make(chan struct{}, 1)
			slots <- struct{}{}
			for tracking, want := range test.want {
				status, ok := group.status(tracking, slots)
				if !ok || status.Position != want {
					t.Errorf("%s status = %+v, ok=%t; want position %d", tracking, status, ok, want)
				}
			}
		})
	}
}

func TestJobRouteReturnsRetryableStatusWhenQueueBudgetIsFull(t *testing.T) {
	slots := make(chan struct{}, 1)
	slots <- struct{}{}
	app := &studio{jobSlots: slots}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		_, err := app.jobs.acquire(ctx, slots, engineJobPriorityUrgent, maxQueuedEngineJobBytes)
		done <- err
	}()
	deadline := time.Now().Add(time.Second)
	for {
		app.jobs.mu.Lock()
		queued := len(app.jobs.queue)
		app.jobs.mu.Unlock()
		if queued == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("job was not queued")
		}
		time.Sleep(time.Millisecond)
	}
	body := &observedJobRequestBody{reader: strings.NewReader(`{"kind":"obj"}`)}
	request := httptest.NewRequest("POST", "/api/runtime/job", strings.NewReader(`{"kind":"obj"}`))
	request.Body = body
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	app.jobRoute(response, request)
	if response.Code != 429 || response.Header().Get("Retry-After") != "1" {
		t.Fatalf("full queue response = %d Retry-After=%q body=%s", response.Code, response.Header().Get("Retry-After"), response.Body.String())
	}
	if body.reads != 0 {
		t.Fatal("rejected request body was read before queue admission")
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled queued job = %v", err)
	}
	app.jobs.releaseSlot(slots)()
}

func TestJobRouteRejectsPayloadWhenRunningAndQueuedBudgetIsFull(t *testing.T) {
	slots := make(chan struct{}, 1)
	app := &studio{jobSlots: slots}
	activeSize := maxGameFileBytes + engineJobEnvelopeBudget
	activeRelease, err := app.jobs.acquire(t.Context(), slots, engineJobPriorityNormal, activeSize)
	if err != nil {
		t.Fatal("active request admission", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	queued := make(chan error, 1)
	go func() {
		_, err := app.jobs.acquire(ctx, slots, engineJobPriorityUrgent, maxAdmittedEngineJobBytes-activeSize)
		queued <- err
	}()
	deadline := time.Now().Add(time.Second)
	for {
		app.jobs.mu.Lock()
		queuedJobs, admitted := len(app.jobs.queue), app.jobs.admittedBytes
		app.jobs.mu.Unlock()
		if queuedJobs == 1 {
			if admitted != maxAdmittedEngineJobBytes {
				t.Fatalf("active + queued bytes = %d, want %d", admitted, maxAdmittedEngineJobBytes)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("urgent request did not enter the queue")
		}
		time.Sleep(time.Millisecond)
	}
	body := &observedJobRequestBody{reader: strings.NewReader(`{"kind":"obj"}`)}
	request := httptest.NewRequest("POST", "/api/runtime/job", strings.NewReader(`{"kind":"obj"}`))
	request.Body = body
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	app.jobRoute(response, request)
	if response.Code != http.StatusTooManyRequests || response.Header().Get("Retry-After") != "1" {
		t.Fatalf("active payload budget response = %d Retry-After=%q body=%s", response.Code, response.Header().Get("Retry-After"), response.Body.String())
	}
	if body.reads != 0 {
		t.Fatal("rejected payload was read before request-budget admission")
	}
	cancel()
	if err := <-queued; !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled urgent queue wait = %v", err)
	}
	activeRelease()
}

func TestPlanRouteReturnsRetryableStatusWhenQueueBudgetIsFull(t *testing.T) {
	slots := make(chan struct{}, 1)
	slots <- struct{}{}
	app := &studio{jobSlots: slots}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		_, err := app.jobs.acquire(ctx, slots, engineJobPriorityUrgent, maxQueuedEngineJobBytes)
		done <- err
	}()
	deadline := time.Now().Add(time.Second)
	for {
		app.jobs.mu.Lock()
		queued := len(app.jobs.queue)
		app.jobs.mu.Unlock()
		if queued == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("blocking job was not queued")
		}
		time.Sleep(time.Millisecond)
	}
	body := &observedJobRequestBody{reader: strings.NewReader(`{"prompt":"속도를 바꿔 줘"}`)}
	request := httptest.NewRequest("POST", "/api/plan", strings.NewReader(`{"prompt":"속도를 바꿔 줘"}`))
	request.Body = body
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Vibe-Job-ID", "browser_plan_1")
	response := httptest.NewRecorder()
	app.planRoute(response, request)
	if response.Code != http.StatusTooManyRequests || response.Header().Get("Retry-After") != "1" {
		t.Fatalf("full queue response = %d Retry-After=%q body=%s", response.Code, response.Header().Get("Retry-After"), response.Body.String())
	}
	if body.reads != 0 {
		t.Fatal("rejected plan body was read before queue admission")
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled blocking job = %v", err)
	}
	app.jobs.releaseSlot(slots)()
}

func TestPlanRoutePublishesTrackedQueueStatusBeforeBodyReadAndCleansUp(t *testing.T) {
	slots := make(chan struct{}, 1)
	slots <- struct{}{}
	app := &studio{jobSlots: slots}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	body := &observedJobRequestBody{reader: strings.NewReader(`{"prompt":"속도를 바꿔 줘"}`)}
	request := httptest.NewRequest("POST", "/api/plan", strings.NewReader(`{"prompt":"속도를 바꿔 줘"}`)).WithContext(ctx)
	request.Body = body
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Vibe-Job-ID", "browser_plan_queued")
	response := httptest.NewRecorder()
	finished := make(chan struct{})
	go func() {
		app.planRoute(response, request)
		close(finished)
	}()
	deadline := time.Now().Add(time.Second)
	for {
		status, ok := app.jobs.status("browser_plan_queued", slots)
		if ok && status.Phase == "queued" && status.Position == 1 {
			if status.Active != 1 || status.Capacity != 1 || status.Queued != 1 {
				t.Fatalf("queued plan status = %+v", status)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("plan request did not enter the tracked queue: %+v, %t", status, ok)
		}
		time.Sleep(time.Millisecond)
	}
	statusRequest := httptest.NewRequest("GET", "/api/runtime/job/status?id=browser_plan_queued", nil)
	statusResponse := httptest.NewRecorder()
	app.jobStatusRoute(statusResponse, statusRequest)
	var tracked engineJobStatus
	if statusResponse.Code != http.StatusOK || json.Unmarshal(statusResponse.Body.Bytes(), &tracked) != nil || tracked.Phase != "queued" || tracked.Position != 1 {
		t.Fatalf("plan status endpoint = %d %s", statusResponse.Code, statusResponse.Body.String())
	}
	if body.reads != 0 {
		t.Fatal("queued plan body was read before admission")
	}
	cancel()
	select {
	case <-finished:
	case <-time.After(time.Second):
		t.Fatal("cancelled plan request did not finish")
	}
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("cancelled plan response = %d %s", response.Code, response.Body.String())
	}
	if _, ok := app.jobs.status("browser_plan_queued", slots); ok {
		t.Fatal("cancelled plan left a tracked queue status")
	}
	app.jobs.releaseSlot(slots)()
}

func TestTrackedEngineJobStatusFollowsQueueAdmissionAndCleanup(t *testing.T) {
	slots := make(chan struct{}, 1)
	slots <- struct{}{}
	a := &studio{jobSlots: slots}
	type admission struct {
		release func()
		done    func()
		err     error
	}
	started := make(chan admission, 1)
	go func() {
		_, done, release, err := a.admitTrackedJob(t.Context(), engineJobPriorityNormal, 1, "browser_job_1")
		started <- admission{release: release, done: done, err: err}
	}()
	deadline := time.Now().Add(time.Second)
	for {
		status, ok := a.jobs.status("browser_job_1", slots)
		if ok && status.Phase == "queued" && status.Position == 1 {
			if status.Active != 1 || status.Capacity != 1 || status.Queued != 1 {
				t.Fatalf("queued status = %+v", status)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("job did not become queued: %+v, %v", status, ok)
		}
		time.Sleep(time.Millisecond)
	}
	request := httptest.NewRequest("GET", "/api/runtime/job/status?id=browser_job_1", nil)
	response := httptest.NewRecorder()
	a.jobStatusRoute(response, request)
	var queued engineJobStatus
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &queued) != nil || queued.Phase != "queued" || queued.Position != 1 {
		t.Fatalf("queued status endpoint = %d %s", response.Code, response.Body.String())
	}
	a.jobs.releaseSlot(slots)()
	var job admission
	select {
	case job = <-started:
	case <-time.After(time.Second):
		t.Fatal("queued job was not admitted")
	}
	if job.err != nil || job.release == nil || job.done == nil {
		t.Fatalf("admission = %+v", job)
	}
	if status, ok := a.jobs.status("browser_job_1", slots); !ok || status.Phase != "running" || status.Queued != 0 {
		t.Fatalf("running status = %+v, %v", status, ok)
	}
	job.release()
	job.done()
	if status, ok := a.jobs.status("browser_job_1", slots); ok {
		t.Fatalf("completed job status was retained: %+v", status)
	}

	request = httptest.NewRequest("GET", "/api/runtime/job/status?id=browser_job_1", nil)
	response = httptest.NewRecorder()
	a.jobStatusRoute(response, request)
	if response.Code != http.StatusNotFound {
		t.Fatalf("completed job status endpoint = %d %s", response.Code, response.Body.String())
	}
}

func TestTrackedEngineJobStatusPublishesSanitizedWorkerProgress(t *testing.T) {
	slots := make(chan struct{}, 1)
	app := &studio{jobSlots: slots}
	ctx, done, err := app.jobs.beginTracked(t.Context(), "browser_obj_progress")
	if err != nil {
		t.Fatal(err)
	}
	defer done()
	release, err := app.jobs.acquireTracked(ctx, slots, engineJobPriorityNormal, 1, "browser_obj_progress")
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	app.jobs.updateProgress("browser_obj_progress", enginewire.JobProgress{Version: enginewire.Version, Type: "jobProgress", ID: "private-child-id", Stage: "mesh", Completed: 64, Total: 192})
	request := httptest.NewRequest("GET", "/api/runtime/job/status?id=browser_obj_progress", nil)
	response := httptest.NewRecorder()
	app.jobStatusRoute(response, request)
	var status engineJobStatus
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &status) != nil {
		t.Fatalf("status endpoint = %d %s", response.Code, response.Body.String())
	}
	if status.Progress == nil || status.Progress.Stage != "mesh" || status.Progress.Completed != 64 || status.Progress.Total != 192 {
		t.Fatalf("progress status = %+v", status)
	}
	if strings.Contains(response.Body.String(), "private-child-id") || strings.Contains(response.Body.String(), "\"version\"") || strings.Contains(response.Body.String(), "\"id\"") {
		t.Fatalf("internal progress envelope leaked through status API: %s", response.Body.String())
	}
}

func TestEngineJobTrackingIDValidation(t *testing.T) {
	for _, test := range []struct {
		value string
		valid bool
	}{{"browser_job-1", true}, {"", false}, {"../job", false}, {"job id", false}, {strings.Repeat("a", 65), false}} {
		if got := validEngineJobTrackingID(test.value); got != test.valid {
			t.Errorf("validEngineJobTrackingID(%q) = %v, want %v", test.value, got, test.valid)
		}
	}
}

func TestJobRoutePublishesTrackedQueueStatusBeforeReadingBody(t *testing.T) {
	slots := make(chan struct{}, 1)
	slots <- struct{}{}
	a := &studio{jobSlots: slots}
	ctx, cancel := context.WithCancel(t.Context())
	body := &observedJobRequestBody{reader: strings.NewReader(`{"kind":"obj"}`)}
	request := httptest.NewRequest("POST", "/api/runtime/job", nil).WithContext(ctx)
	request.Body = body
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Vibe-Job-ID", "browser_job_2")
	response := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		a.jobRoute(response, request)
		close(done)
	}()
	deadline := time.Now().Add(time.Second)
	for {
		if status, ok := a.jobs.status("browser_job_2", slots); ok && status.Phase == "queued" {
			if status.Position != 1 || status.Queued != 1 || status.Active != 1 {
				t.Fatalf("tracked route status = %+v", status)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("tracked route did not publish its queued status")
		}
		time.Sleep(time.Millisecond)
	}
	if body.reads != 0 {
		t.Fatal("queued request body was read before a slot became available")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("canceled queued request did not return")
	}
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("canceled job response = %d %s", response.Code, response.Body.String())
	}
	if status, ok := a.jobs.status("browser_job_2", slots); ok {
		t.Fatalf("canceled job status was retained: %+v", status)
	}
	a.jobs.releaseSlot(slots)()
}

type observedJobRequestBody struct {
	reader io.Reader
	reads  int
}

func (b *observedJobRequestBody) Read(p []byte) (int, error) {
	b.reads++
	return b.reader.Read(p)
}

func (*observedJobRequestBody) Close() error { return nil }

func TestJobShutdownCancelsQueuedWorkAndRejectsNewAdmission(t *testing.T) {
	a := &studio{jobSlots: make(chan struct{}, 1)}
	a.jobSlots <- struct{}{}
	done := make(chan error, 1)
	go func() { var result json.RawMessage; done <- a.job(t.Context(), fields{"kind": "starter"}, &result) }()
	deadline := time.Now().Add(time.Second)
	for {
		a.jobs.mu.Lock()
		count := len(a.jobs.cancel)
		a.jobs.mu.Unlock()
		if count == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("job not registered")
		}
		time.Sleep(time.Millisecond)
	}
	a.closeJobs()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, _, err := a.jobs.begin(t.Context()); err == nil {
		t.Fatal("new job admitted after shutdown")
	}
}
