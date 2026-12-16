// Package enginehost supervises isolated play sessions for the desktop editor.
package enginehost

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"os"
	"os/exec"
	"sync"
	"time"

	"vibereal.studio/editor/internal/enginewire"
)

type Config struct {
	ValidateScene          func(json.RawMessage) error
	ValidateContext        func(json.RawMessage, json.RawMessage) error
	ValidateProjectContext func(json.RawMessage, json.RawMessage, int) error
	// ValidateLifecycle receives the complete canonical Start after wire checks.
	// It replaces the legacy scene callback only for StartLifecycle; when nil,
	// that path retains ValidateContext/ValidateScene for existing callers.
	ValidateLifecycle func(json.RawMessage) error
	Command           func(context.Context) (*exec.Cmd, error)
	MaxSessions       int
	StartupTimeout    time.Duration
	FrameTimeout      time.Duration
	ReconnectGrace    time.Duration
}

type Host struct {
	config Config
	mu     sync.Mutex
	runs   map[string]*session
	active int
	closed bool
	jobs   sync.WaitGroup
}

func New(config Config) *Host {
	if config.Command == nil {
		config.Command = func(ctx context.Context) (*exec.Cmd, error) {
			executable, err := os.Executable()
			if err != nil {
				return nil, err
			}
			return exec.CommandContext(ctx, executable, "--engine-child"), nil
		}
	}
	if config.MaxSessions <= 0 {
		config.MaxSessions = 4
	}
	if config.StartupTimeout <= 0 {
		config.StartupTimeout = 10 * time.Second
	}
	if config.FrameTimeout <= 0 {
		config.FrameTimeout = 3 * time.Second
	}
	if config.ReconnectGrace <= 0 {
		config.ReconnectGrace = 3 * time.Second
	}
	return &Host{config: config, runs: make(map[string]*session)}
}

func (h *Host) start(initial startMessage) (*session, error) {
	// Register input, UI and capture against one validator before publishing
	// the run ID. Its accepted state is subsequently owned by session.mu.
	frames, err := enginewire.NewFrameValidator(initial)
	if err != nil {
		return nil, err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed || h.active >= h.config.MaxSessions {
		return nil, errCapacity
	}
	// Failed runs retain their diagnostic briefly so a late EventSource can read it.
	// Bound those cached entries independently of the number of live children.
	if len(h.runs) >= 2*h.config.MaxSessions {
		for id, s := range h.runs {
			if s.ctx.Err() != nil {
				delete(h.runs, id)
				if s.expiry != nil {
					s.expiry.Stop()
				}
				break
			}
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &session{
		id: rand.Text(), ctx: ctx, cancel: cancel, config: h.config,
		inputReady: make(chan struct{}, 1), started: time.Now(),
		gameUI: initial.UI != nil, frames: frames,
	}
	h.runs[s.id] = s
	h.active++
	h.jobs.Add(1)
	go func() {
		defer h.jobs.Done()
		s.run(initial)
		h.mu.Lock()
		h.active--
		if !h.closed && h.runs[s.id] == s {
			s.expiry = time.AfterFunc(h.config.StartupTimeout, func() { h.remove(s.id) })
		}
		h.mu.Unlock()
	}()
	return s, nil
}

func (h *Host) get(id string) *session {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.runs[id]
}

func (h *Host) remove(id string) {
	h.mu.Lock()
	s := h.runs[id]
	if s != nil {
		delete(h.runs, id)
		if s.expiry != nil {
			s.expiry.Stop()
		}
	}
	h.mu.Unlock()
	if s != nil {
		s.finish("")
	}
}

func (h *Host) Close() {
	h.mu.Lock()
	h.closed = true
	runs := h.runs
	h.runs = make(map[string]*session)
	for _, s := range runs {
		if s.expiry != nil {
			s.expiry.Stop()
		}
	}
	h.mu.Unlock()
	for _, s := range runs {
		s.finish("")
	}
	h.jobs.Wait()
}
