package studioapp

import (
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
	engineJobTimeout        = 40 * time.Second
	maxQueuedEngineJobs     = 8
	maxQueuedEngineJobBytes = 32 << 20
	maxQueuedNormalJobs     = maxQueuedEngineJobs - 1
	maxQueuedNormalJobBytes = 16 << 20
	maxUrgentJobBurst       = 3
	engineJobPriorityNormal = 0
	engineJobPriorityUrgent = 1
	maxHTTPJobPayloadBytes  = enginechild.MaxJobBytes - 256
)

var errEngineJobQueueFull = errors.New("엔진 작업 대기열이 가득 찼습니다. 잠시 후 다시 시도하세요.")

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
	Phase    string `json:"phase"`
	Position int    `json:"position,omitempty"`
	Active   int    `json:"active"`
	Capacity int    `json:"capacity"`
	Queued   int    `json:"queued"`
}

type jobGroup struct {
	mu          sync.Mutex
	closed      bool
	wait        sync.WaitGroup
	next        uint64
	cancel      map[uint64]context.CancelFunc
	queue       []*queuedEngineJob
	statuses    map[string]string
	queuedBytes int
	normalJobs  int
	normalBytes int
	urgentBurst int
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
			g.statuses = make(map[string]string)
		}
		if _, exists := g.statuses[tracking]; exists {
			return nil, nil, errors.New("엔진 작업 ID가 이미 사용 중입니다.")
		}
		g.statuses[tracking] = "admitting"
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
}

func (a *studio) job(ctx context.Context, request any, result any) error {
	return a.jobWithPriorityAndBudget(ctx, request, result, engineJobPriorityNormal, enginewire.MaxJobRequestBytes)
}

func (a *studio) jobWithPriority(ctx context.Context, request any, result any, priority int) error {
	return a.jobWithPriorityAndBudget(ctx, request, result, priority, enginewire.MaxJobRequestBytes)
}

func (a *studio) jobWithPriorityAndBudget(ctx context.Context, request any, result any, priority, budget int) error {
	ctx, done, release, err := a.admitJob(ctx, priority, budget)
	if err != nil {
		return err
	}
	defer done()
	defer release()
	return a.runAdmittedJob(ctx, request, result)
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

func (a *studio) runAdmittedJob(ctx context.Context, request any, result any) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	body, err := json.Marshal(request)
	if err != nil {
		return err
	}
	id := rand.Text()
	body, err = enginewire.Marshal(enginewire.JobRequest{Version: enginewire.Version, Type: "job", ID: id, Request: body}, enginewire.MaxJobRequestBytes)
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
	wire, err := runEngineJob(ctx, cancel, cmd, body)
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
	return json.Unmarshal(response.Result, result)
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
	if len(g.queue) == 0 {
		select {
		case slots <- struct{}{}:
			if err := ctx.Err(); err != nil {
				<-slots
				g.mu.Unlock()
				return nil, err
			}
			g.setStatusLocked(tracking, "running")
			g.mu.Unlock()
			return g.releaseSlot(slots), nil
		default:
		}
	}
	normal := priority < engineJobPriorityUrgent
	if len(g.queue) >= maxQueuedEngineJobs || size < 0 || size > maxQueuedEngineJobBytes-g.queuedBytes ||
		normal && (g.normalJobs >= maxQueuedNormalJobs || size > maxQueuedNormalJobBytes-g.normalBytes) {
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
	g.mu.Unlock()

	select {
	case <-waiter.ready:
		if err := ctx.Err(); err != nil {
			g.releaseSlot(slots)()
			return nil, err
		}
		return g.releaseSlot(slots), nil
	case <-ctx.Done():
		g.mu.Lock()
		granted := waiter.granted
		if waiter.queued {
			g.removeQueuedLocked(waiter)
		}
		g.mu.Unlock()
		if granted {
			g.releaseSlot(slots)()
		}
		return nil, ctx.Err()
	}
}

func (g *jobGroup) setStatusLocked(tracking, phase string) {
	if tracking != "" {
		g.statuses[tracking] = phase
	}
}

func (g *jobGroup) status(tracking string, slots chan struct{}) (engineJobStatus, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	phase, ok := g.statuses[tracking]
	if !ok {
		return engineJobStatus{}, false
	}
	status := engineJobStatus{Phase: phase, Active: len(slots), Capacity: cap(slots), Queued: len(g.queue)}
	if phase == "queued" {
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

func (g *jobGroup) releaseSlot(slots chan struct{}) func() {
	var once sync.Once
	return func() {
		once.Do(func() {
			g.mu.Lock()
			defer g.mu.Unlock()
			for len(g.queue) > 0 {
				index := engineJobDispatchIndex(g.queue, g.urgentBurst)
				waiter := g.queue[index]
				g.removeQueuedLocked(waiter)
				if waiter.ctx.Err() != nil {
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
				g.setStatusLocked(waiter.tracking, "running")
				close(waiter.ready)
				return
			}
			<-slots
		})
	}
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
	cmd.Stdin = bytes.NewReader(body)
	output := &enginewire.Buffer{Limit: enginewire.MaxJobResponseBytes, Cancel: cancel}
	cmd.Stdout = output
	cmd.WaitDelay = 2 * time.Second
	err := cmd.Run()
	if output.Overflow {
		return nil, errors.New("엔진 작업 응답 크기 한도를 초과했습니다.")
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, errors.New("엔진 작업이 종료되었습니다. 다시 시도하세요.")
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
	if err = a.runAdmittedJob(ctx, json.RawMessage(data), &result); err != nil {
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
