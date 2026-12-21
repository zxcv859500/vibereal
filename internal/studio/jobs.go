package studioapp

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"os/exec"
	"sync"
	"time"

	"vibereal.studio/editor/internal/enginechild"
	"vibereal.studio/editor/internal/enginewire"
)

const (
	engineJobTimeout          = 40 * time.Second
	maxQueuedEngineJobs       = 8
	maxQueuedEngineJobBytes   = 32 << 20
	maxQueuedNormalJobs       = maxQueuedEngineJobs - 1
	maxQueuedNormalJobBytes   = 16 << 20
	maxAdmittedEngineJobBytes = maxQueuedEngineJobBytes + maxGameFileBytes
	maxAdmittedNormalJobBytes = maxQueuedNormalJobBytes + maxGameFileBytes
	// Two active children in one Studio/player process can retain at most 64 MiB
	// of response payload at the enginewire per-response limit. This does not
	// bound decoded result objects or other Studio/player processes.
	maxAggregateJobResponseBytes = 64 << 20
	maxEngineJobResponseSlots    = maxAggregateJobResponseBytes / enginewire.MaxJobResponseBytes
	maxUrgentJobBurst            = 3
	engineJobPriorityNormal      = 0
	engineJobPriorityUrgent      = 1
	engineJobEnvelopeBudget      = 256
	maxHTTPJobPayloadBytes       = enginechild.MaxJobBytes - engineJobEnvelopeBudget
)

func newEngineJobSlots() chan struct{} {
	return make(chan struct{}, maxEngineJobResponseSlots)
}

var errEngineJobQueueFull = errors.New("엔진 작업 대기열 또는 요청·응답 용량 한도에 도달했습니다. 잠시 후 다시 시도하세요.")

type queuedEngineJob struct {
	ctx      context.Context
	priority int
	size     int
	tracking string
	ready    chan struct{}
	queued   bool
	granted  bool
}

type engineJobStatus struct {
	Phase    string                   `json:"phase"`
	Position int                      `json:"position,omitempty"`
	Active   int                      `json:"active"`
	Capacity int                      `json:"capacity"`
	Queued   int                      `json:"queued"`
	Progress *engineJobProgressStatus `json:"progress,omitempty"`
}

type engineJobProgressStatus struct {
	Stage     string `json:"stage"`
	Completed int    `json:"completed"`
	Total     int    `json:"total"`
}

type jobGroup struct {
	mu          sync.Mutex
	closed      bool
	wait        sync.WaitGroup
	next        uint64
	cancel      map[uint64]context.CancelFunc
	queue       []*queuedEngineJob
	statuses    map[string]engineJobStatus
	queuedBytes int
	normalJobs  int
	normalBytes int
	// Request-byte budgets stay reserved from admission through response write,
	// so queued work cannot add another full queue-sized payload behind active jobs.
	activeBytes         int
	admittedBytes       int
	normalAdmittedBytes int
	urgentBurst         int
}

func (g *jobGroup) begin(parent context.Context) (context.Context, func(), error) {
	return g.beginTracked(parent, "")
}

func (g *jobGroup) beginTracked(parent context.Context, tracking string) (context.Context, func(), error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.closed {
		return nil, nil, errors.New("엔진 작업 연결이 종료되었습니다.")
	}
	if err := parent.Err(); err != nil {
		return nil, nil, err
	}
	if tracking != "" {
		if g.statuses == nil {
			g.statuses = make(map[string]engineJobStatus)
		}
		if _, exists := g.statuses[tracking]; exists {
			return nil, nil, errors.New("엔진 작업 ID가 이미 사용 중입니다.")
		}
		g.statuses[tracking] = engineJobStatus{Phase: "admitting"}
	}
	ctx, cancel := context.WithCancel(parent)
	if g.cancel == nil {
		g.cancel = make(map[uint64]context.CancelFunc)
	}
	g.next++
	id := g.next
	g.cancel[id] = cancel
	g.wait.Add(1)
	return ctx, func() {
		cancel()
		g.mu.Lock()
		delete(g.cancel, id)
		if tracking != "" {
			delete(g.statuses, tracking)
		}
		g.mu.Unlock()
		g.wait.Done()
	}, nil
}
func (a *studio) closeJobs() {
	a.jobs.mu.Lock()
	a.jobs.closed = true
	for _, cancel := range a.jobs.cancel {
		cancel()
	}
	a.jobs.mu.Unlock()
	a.jobs.wait.Wait()
	a.objConversions.clear()
}

func (a *studio) job(ctx context.Context, request any, result any) error {
	return a.jobWithPriority(ctx, request, result, engineJobPriorityNormal)
}

func (a *studio) jobWithPriority(ctx context.Context, request any, result any, priority int) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	requestJSON, err := json.Marshal(request)
	if err != nil {
		return err
	}
	if len(requestJSON) > maxHTTPJobPayloadBytes {
		return errors.New("엔진 작업 요청 크기 한도를 초과했습니다.")
	}
	ctx, done, release, err := a.admitJob(ctx, priority, len(requestJSON)+engineJobEnvelopeBudget)
	if err != nil {
		return err
	}
	defer done()
	defer release()
	return a.runAdmittedJobJSON(ctx, requestJSON, result, "")
}

func (a *studio) admitJob(parent context.Context, priority, budget int) (context.Context, func(), func(), error) {
	return a.admitTrackedJob(parent, priority, budget, "")
}

func (a *studio) admitTrackedJob(parent context.Context, priority, budget int, tracking string) (context.Context, func(), func(), error) {
	ctx, done, err := a.jobs.beginTracked(parent, tracking)
	if err != nil {
		return nil, nil, nil, err
	}
	release, err := a.jobs.acquireTracked(ctx, a.jobSlots, priority, budget, tracking)
	if err != nil {
		done()
		return nil, nil, nil, err
	}
	return ctx, done, release, nil
}

func (a *studio) runAdmittedJobJSON(ctx context.Context, requestJSON []byte, result any, tracking string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	cacheKey, cacheable := objConversionKey(requestJSON)
	if cacheable {
		if cached, ok := a.objConversions.get(cacheKey); ok {
			return json.Unmarshal(cached, result)
		}
	}
	id := rand.Text()
	body, err := enginewire.Marshal(enginewire.JobRequest{Version: enginewire.Version, Type: "job", ID: id, Request: requestJSON}, enginewire.MaxJobRequestBytes)
	if err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, engineJobTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "--engine-job")
	var onProgress func(enginewire.JobProgress)
	if tracking != "" {
		onProgress = func(progress enginewire.JobProgress) { a.jobs.updateProgress(tracking, progress) }
	}
	wire, err := runEngineJobWithProgress(ctx, cancel, cmd, body, id, onProgress)
	if err != nil {
		return err
	}
	response, err := enginewire.ParseJobResult(wire, id)
	if err != nil {
		return err
	}
	if response.Error != "" {
		return errors.New(response.Error)
	}
	if err := json.Unmarshal(response.Result, result); err != nil {
		return err
	}
	if cacheable && ctx.Err() == nil {
		a.objConversions.put(cacheKey, response.Result)
	}
	return nil
}

func (g *jobGroup) acquire(ctx context.Context, slots chan struct{}, priority, size int) (func(), error) {
	return g.acquireTracked(ctx, slots, priority, size, "")
}

func (g *jobGroup) acquireTracked(ctx context.Context, slots chan struct{}, priority, size int, tracking string) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if slots == nil || cap(slots) == 0 {
		return nil, errors.New("엔진 작업 슬롯을 사용할 수 없습니다.")
	}
	g.mu.Lock()
	if g.closed {
		g.mu.Unlock()
		return nil, errors.New("엔진 작업 연결이 종료되었습니다.")
	}
	normal := priority < engineJobPriorityUrgent
	if len(g.queue) == 0 && g.canReserveLocked(size, normal) {
		select {
		case slots <- struct{}{}:
			if err := ctx.Err(); err != nil {
				<-slots
				g.mu.Unlock()
				return nil, err
			}
			g.reserveLocked(size, normal)
			g.activeBytes += size
			g.setStatusLocked(tracking, "running")
			g.mu.Unlock()
			return g.releaseActiveSlot(slots, size, normal), nil
		default:
		}
	}
	if len(g.queue) >= maxQueuedEngineJobs || size < 0 || size > maxQueuedEngineJobBytes-g.queuedBytes ||
		normal && (g.normalJobs >= maxQueuedNormalJobs || size > maxQueuedNormalJobBytes-g.normalBytes) ||
		!g.canReserveLocked(size, normal) {
		g.mu.Unlock()
		return nil, errEngineJobQueueFull
	}
	waiter := &queuedEngineJob{ctx: ctx, priority: priority, size: size, tracking: tracking, ready: make(chan struct{}), queued: true}
	index := len(g.queue)
	for index > 0 && g.queue[index-1].priority < priority {
		index--
	}
	g.queue = append(g.queue, nil)
	copy(g.queue[index+1:], g.queue[index:])
	g.queue[index] = waiter
	g.setStatusLocked(tracking, "queued")
	g.queuedBytes += size
	if normal {
		g.normalJobs++
		g.normalBytes += size
	}
	g.reserveLocked(size, normal)
	g.mu.Unlock()

	select {
	case <-waiter.ready:
		if err := ctx.Err(); err != nil {
			g.releaseActiveSlot(slots, size, normal)()
			return nil, err
		}
		return g.releaseActiveSlot(slots, size, normal), nil
	case <-ctx.Done():
		g.mu.Lock()
		granted := waiter.granted
		if waiter.queued {
			g.removeQueuedLocked(waiter)
			g.releaseReservationLocked(size, normal)
		}
		g.mu.Unlock()
		if granted {
			g.releaseActiveSlot(slots, size, normal)()
		}
		return nil, ctx.Err()
	}
}

func (g *jobGroup) canReserveLocked(size int, normal bool) bool {
	if size < 0 || size > maxAdmittedEngineJobBytes-g.admittedBytes {
		return false
	}
	return !normal || size <= maxAdmittedNormalJobBytes-g.normalAdmittedBytes
}

func (g *jobGroup) reserveLocked(size int, normal bool) {
	g.admittedBytes += size
	if normal {
		g.normalAdmittedBytes += size
	}
}

func (g *jobGroup) releaseReservationLocked(size int, normal bool) {
	g.admittedBytes -= size
	if normal {
		g.normalAdmittedBytes -= size
	}
}

func (g *jobGroup) setStatusLocked(tracking, phase string) {
	if tracking != "" {
		status := g.statuses[tracking]
		status.Phase = phase
		g.statuses[tracking] = status
	}
}

func (g *jobGroup) updateProgress(tracking string, progress enginewire.JobProgress) {
	if tracking == "" {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	status, ok := g.statuses[tracking]
	if !ok || status.Phase != "running" {
		return
	}
	status.Progress = &engineJobProgressStatus{Stage: progress.Stage, Completed: progress.Completed, Total: progress.Total}
	g.statuses[tracking] = status
}

func (g *jobGroup) status(tracking string, slots chan struct{}) (engineJobStatus, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	status, ok := g.statuses[tracking]
	if !ok {
		return engineJobStatus{}, false
	}
	status.Active, status.Capacity, status.Queued = len(slots), cap(slots), len(g.queue)
	if status.Phase == "queued" {
		status.Position = g.queuedPositionLocked(tracking)
	}
	return status, true
}

func (g *jobGroup) queuedPositionLocked(tracking string) int {
	queue := append([]*queuedEngineJob(nil), g.queue...)
	urgentBurst := g.urgentBurst
	position := 0
	for len(queue) > 0 {
		index := engineJobDispatchIndex(queue, urgentBurst)
		waiter := queue[index]
		queue = append(queue[:index], queue[index+1:]...)
		if waiter.ctx.Err() != nil {
			continue
		}
		position++
		if waiter.tracking == tracking {
			return position
		}
		if waiter.priority >= engineJobPriorityUrgent {
			if urgentBurst < maxUrgentJobBurst {
				urgentBurst++
			}
		} else {
			urgentBurst = 0
		}
	}
	return 0
}

func engineJobDispatchIndex(queue []*queuedEngineJob, urgentBurst int) int {
	if urgentBurst >= maxUrgentJobBurst {
		for index, queued := range queue {
			if queued.priority < engineJobPriorityUrgent {
				return index
			}
		}
	}
	return 0
}

func (g *jobGroup) releaseActiveSlot(slots chan struct{}, size int, normal bool) func() {
	var once sync.Once
	return func() {
		once.Do(func() {
			g.mu.Lock()
			g.activeBytes -= size
			g.releaseReservationLocked(size, normal)
			g.dispatchNextLocked(slots)
			g.mu.Unlock()
		})
	}
}

func (g *jobGroup) releaseSlot(slots chan struct{}) func() {
	return g.releaseActiveSlot(slots, 0, false)
}

// dispatchNextLocked transfers a queued request's existing reservation into
// the running set without temporarily dropping the aggregate byte budget.
func (g *jobGroup) dispatchNextLocked(slots chan struct{}) {
	for len(g.queue) > 0 {
		index := engineJobDispatchIndex(g.queue, g.urgentBurst)
		waiter := g.queue[index]
		g.removeQueuedLocked(waiter)
		if waiter.ctx.Err() != nil {
			g.releaseReservationLocked(waiter.size, waiter.priority < engineJobPriorityUrgent)
			continue
		}
		if waiter.priority >= engineJobPriorityUrgent {
			if g.urgentBurst < maxUrgentJobBurst {
				g.urgentBurst++
			}
		} else {
			g.urgentBurst = 0
		}
		waiter.granted = true
		g.activeBytes += waiter.size
		g.setStatusLocked(waiter.tracking, "running")
		close(waiter.ready)
		return
	}
	<-slots
}

func (g *jobGroup) removeQueuedLocked(waiter *queuedEngineJob) {
	for index, queued := range g.queue {
		if queued != waiter {
			continue
		}
		copy(g.queue[index:], g.queue[index+1:])
		g.queue[len(g.queue)-1] = nil
		g.queue = g.queue[:len(g.queue)-1]
		g.queuedBytes -= waiter.size
		if waiter.priority < engineJobPriorityUrgent {
			g.normalJobs--
			g.normalBytes -= waiter.size
		}
		waiter.queued = false
		return
	}
}

func runEngineJob(ctx context.Context, cancel context.CancelFunc, cmd *exec.Cmd, body []byte) ([]byte, error) {
	return runEngineJobWithProgress(ctx, cancel, cmd, body, "", nil)
}

type jobProgressState struct {
	stage     int
	completed int
	total     int
	events    int
	seen      bool
}

func (s *jobProgressState) accept(progress enginewire.JobProgress) error {
	s.events++
	if s.events > enginewire.MaxJobProgressEvents {
		return errors.New("엔진 작업 진행 이벤트 한도를 초과했습니다.")
	}
	var stage int
	switch progress.Stage {
	case "parse":
		stage = 0
	case "normalize":
		stage = 1
	case "mesh":
		stage = 2
	default:
		return errors.New("엔진 작업 진행 단계가 올바르지 않습니다.")
	}
	if !s.seen {
		if stage != 0 || progress.Completed != 0 {
			return errors.New("엔진 작업 진행 단계의 순서를 확인하세요.")
		}
		s.stage, s.completed, s.total, s.seen = stage, progress.Completed, progress.Total, true
		return nil
	}
	if stage == s.stage {
		if progress.Total != s.total || progress.Completed <= s.completed {
			return errors.New("엔진 작업 진행 횟수의 순서를 확인하세요.")
		}
	} else if stage != s.stage+1 || s.completed != s.total || progress.Completed != 0 {
		return errors.New("엔진 작업 진행 단계의 순서를 확인하세요.")
	}
	s.stage, s.completed, s.total = stage, progress.Completed, progress.Total
	return nil
}

func runEngineJobWithProgress(ctx context.Context, cancel context.CancelFunc, cmd *exec.Cmd, body []byte, id string, onProgress func(enginewire.JobProgress)) ([]byte, error) {
	cmd.Stdin = bytes.NewReader(body)
	output := &enginewire.Buffer{Limit: enginewire.MaxJobResponseBytes, Cancel: cancel}
	cmd.Stdout = output
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, errors.New("엔진 작업을 시작하지 못했습니다.")
	}
	cmd.WaitDelay = 2 * time.Second
	if err = cmd.Start(); err != nil {
		return nil, errors.New("엔진 작업을 시작하지 못했습니다.")
	}
	reader := bufio.NewReaderSize(stderr, 256)
	progressState := jobProgressState{}
	var progressErr error
	for {
		line, readErr := enginewire.ReadLine(reader, enginewire.MaxJobProgressBytes)
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			progressErr = readErr
			cancel()
			_, _ = io.Copy(io.Discard, stderr)
			break
		}
		progress, parseErr := enginewire.ParseJobProgress(line, id)
		if parseErr == nil && id == "" {
			parseErr = errors.New("추적되지 않은 작업에서 진행 메시지를 받았습니다.")
		}
		if parseErr == nil {
			parseErr = progressState.accept(progress)
		}
		if parseErr != nil {
			progressErr = parseErr
			cancel()
			_, _ = io.Copy(io.Discard, stderr)
			break
		}
		if onProgress != nil {
			onProgress(progress)
		}
	}
	err = cmd.Wait()
	if progressErr != nil {
		return nil, errors.New("엔진 작업 진행 상태를 확인할 수 없습니다.")
	}
	if output.Overflow {
		return nil, errors.New("엔진 작업 응답 크기 한도를 초과했습니다.")
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, errors.New("엔진 작업이 종료되었습니다. 다시 시도하세요.")
	}
	if progressState.seen && (progressState.stage != 2 || progressState.completed != progressState.total) {
		response, parseErr := enginewire.ParseJobResult(output.Bytes(), id)
		if parseErr != nil || response.Error == "" {
			return nil, errors.New("엔진 작업 진행이 완료되기 전에 종료되었습니다.")
		}
	}
	return output.Bytes(), nil
}

func (a *studio) jobRoute(w http.ResponseWriter, r *http.Request) {
	ctx, done, release, ok := a.admitHTTPJob(w, r)
	if !ok {
		return
	}
	defer done()
	defer release()
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxHTTPJobPayloadBytes))
	var envelope struct{ Kind string }
	if err != nil || json.Unmarshal(data, &envelope) != nil || (envelope.Kind != "obj" && envelope.Kind != "plan") {
		failure(w, 400, errors.New("작업의 크기나 종류를 확인하세요."))
		return
	}
	var result json.RawMessage
	if err = a.runAdmittedJobJSON(ctx, data, &result, r.Header.Get("X-Vibe-Job-ID")); err != nil {
		failure(w, 422, err)
		return
	}
	reply(w, 200, result)
}

func (a *studio) admitHTTPJob(w http.ResponseWriter, r *http.Request) (context.Context, func(), func(), bool) {
	return a.admitHTTPJobWithPayloadLimit(w, r, int64(maxHTTPJobPayloadBytes))
}

func (a *studio) admitHTTPJobWithPayloadLimit(w http.ResponseWriter, r *http.Request, maxPayloadBytes int64) (context.Context, func(), func(), bool) {
	if m, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); m != "application/json" {
		failure(w, 415, errors.New("JSON 요청이 필요합니다."))
		return nil, nil, nil, false
	}
	if r.ContentLength > maxPayloadBytes {
		failure(w, 400, errors.New("작업의 크기나 종류를 확인하세요."))
		return nil, nil, nil, false
	}
	tracking := r.Header.Get("X-Vibe-Job-ID")
	if tracking != "" && !validEngineJobTrackingID(tracking) {
		failure(w, 400, errors.New("작업 ID 형식을 확인하세요."))
		return nil, nil, nil, false
	}
	budget := int(maxPayloadBytes) + 256
	if r.ContentLength >= 0 {
		budget = int(r.ContentLength) + 256
	}
	ctx, done, release, err := a.admitTrackedJob(r.Context(), engineJobPriorityNormal, budget, tracking)
	if err != nil {
		if errors.Is(err, errEngineJobQueueFull) {
			w.Header().Set("Retry-After", "1")
			failure(w, http.StatusTooManyRequests, err)
			return nil, nil, nil, false
		}
		failure(w, 422, err)
		return nil, nil, nil, false
	}
	return ctx, done, release, true
}

func validEngineJobTrackingID(value string) bool {
	if len(value) == 0 || len(value) > 64 {
		return false
	}
	for _, c := range value {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

func (a *studio) jobStatusRoute(w http.ResponseWriter, r *http.Request) {
	tracking := r.URL.Query().Get("id")
	if !validEngineJobTrackingID(tracking) {
		failure(w, 400, errors.New("작업 ID 형식을 확인하세요."))
		return
	}
	status, ok := a.jobs.status(tracking, a.jobSlots)
	if !ok {
		failure(w, http.StatusNotFound, errors.New("작업 상태를 찾을 수 없습니다."))
		return
	}
	reply(w, http.StatusOK, status)
}
