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

const engineJobTimeout = 40 * time.Second

type jobGroup struct {
	mu     sync.Mutex
	closed bool
	wait   sync.WaitGroup
	next   uint64
	cancel map[uint64]context.CancelFunc
}

func (g *jobGroup) begin(parent context.Context) (context.Context, func(), error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.closed {
		return nil, nil, errors.New("엔진 작업 연결이 종료되었습니다.")
	}
	if err := parent.Err(); err != nil {
		return nil, nil, err
	}
	ctx, cancel := context.WithCancel(parent)
	if g.cancel == nil {
		g.cancel = make(map[uint64]context.CancelFunc)
	}
	g.next++
	id := g.next
	g.cancel[id] = cancel
	g.wait.Add(1)
	return ctx, func() { cancel(); g.mu.Lock(); delete(g.cancel, id); g.mu.Unlock(); g.wait.Done() }, nil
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
	ctx, done, err := a.jobs.begin(ctx)
	if err != nil {
		return err
	}
	defer done()
	select {
	case a.jobSlots <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-a.jobSlots }()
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
	if m, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); m != "application/json" {
		failure(w, 415, errors.New("JSON 요청이 필요합니다."))
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, enginechild.MaxJobBytes))
	var envelope struct{ Kind string }
	if err != nil || json.Unmarshal(data, &envelope) != nil || (envelope.Kind != "obj" && envelope.Kind != "plan") {
		failure(w, 400, errors.New("작업의 크기나 종류를 확인하세요."))
		return
	}
	var result json.RawMessage
	if err = a.job(r.Context(), json.RawMessage(data), &result); err != nil {
		failure(w, 422, err)
		return
	}
	reply(w, 200, result)
}
