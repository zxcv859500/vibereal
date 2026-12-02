package enginehost

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"
	"vibereal.studio/editor/internal/enginewire"
)

// TestEngineProcess runs in a real child executable on Darwin and Windows.
// Faults are selected here by fixture name, outside the production protocol.
func TestEngineProcess(t *testing.T) {
	if os.Getenv("VIBEREAL_TEST_ENGINE_PROCESS") == "" {
		return
	}
	dec, enc := json.NewDecoder(os.Stdin), json.NewEncoder(os.Stdout)
	var start startMessage
	if dec.Decode(&start) != nil || start.Version != wireVersion || start.Type != "start" {
		os.Exit(2)
	}
	var scene struct{ Name string }
	_ = json.Unmarshal(start.Scene, &scene)
	if scene.Name == "legacy" {
		fmt.Fprintln(os.Stdout, `{"version":1,"type":"frame","seq":1,"frame":{}}`)
		time.Sleep(time.Hour)
	}
	ready := enginewire.ReadyMessage()
	if scene.Name == "wrong-ready" {
		ready.ProjectVersion = 4
	}
	_ = enc.Encode(ready)
	var seq int64
	var in inputMessage
	frame := func() {
		seq++
		poses := []any{}
		for _, id := range []string{"player", "gate"} {
			poses = append(poses, map[string]any{"id": id, "p": []int{0, 0, 0}, "q": []int{0, 0, 0, 1}, "matrix": []int{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1}})
		}
		_ = enc.Encode(map[string]any{"version": wireVersion, "type": "frame", "seq": seq,
			"frame": map[string]any{"playTime": 0, "status": map[string]any{"mode": "play", "collected": 0, "goal": 0, "remaining": nil, "message": ""}, "poses": poses, "hidden": []string{},
				"logic": map[string]any{"variables": map[string]any{"level:pid": os.Getpid(), "level:input": in.Seq, "level:jump": in.Jump}, "once": []string{}, "visible": map[string]any{}, "collision": map[string]any{}, "transforms": map[string]any{}}}})
	}
	frame()
	switch scene.Name {
	case "hang":
		time.Sleep(time.Hour)
	case "exit":
		os.Exit(19)
	case "broken":
		fmt.Fprintln(os.Stdout, "invalid child message")
		time.Sleep(time.Hour)
	case "oversize":
		fmt.Fprintln(os.Stdout, strings.Repeat("x", enginewire.MaxFrameBytes+1))
		time.Sleep(time.Hour)
	case "bad-frame":
		_ = enc.Encode(packet{Version: wireVersion, Type: "frame", Seq: 2, Frame: json.RawMessage(`{}`)})
		time.Sleep(time.Hour)
	case "out-of-order":
		seq = 0
		frame()
		time.Sleep(time.Hour)
	}
	inputs := make(chan inputMessage)
	go func() {
		defer close(inputs)
		for {
			var next inputMessage
			if dec.Decode(&next) != nil {
				return
			}
			inputs <- next
		}
	}()
	ticker := time.NewTicker(12 * time.Millisecond)
	for {
		select {
		case <-ticker.C:
			frame()
		case next, ok := <-inputs:
			if !ok {
				os.Exit(0)
			}
			if next.Version != wireVersion || next.Type != "input" {
				os.Exit(3)
			}
			in = next
			frame()
		}
	}
}

func fixture(name string) json.RawMessage {
	return json.RawMessage(fmt.Sprintf(`{"name":%q,"objects":[{"id":"player"},{"id":"gate"}]}`, name))
}

func testHost(t *testing.T) *Host {
	t.Helper()
	h := New(Config{
		Command: func(ctx context.Context) (*exec.Cmd, error) {
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestEngineProcess$")
			cmd.Env = append(os.Environ(), "VIBEREAL_TEST_ENGINE_PROCESS=1")
			return cmd, nil
		},
		FrameTimeout: 400 * time.Millisecond, StartupTimeout: 3 * time.Second,
		ReconnectGrace: 160 * time.Millisecond, MaxSessions: 2,
	})
	t.Cleanup(h.Close)
	return h
}

func startFixture(t *testing.T, h *Host, name string) (string, *Stream) {
	t.Helper()
	id, err := h.Start(fixture(name), nil)
	if err != nil {
		t.Fatal(err)
	}
	stream, err := h.Subscribe(id)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stream.Close)
	return id, stream
}

func nextPacket(t *testing.T, s *Stream) packet {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	raw, err := s.Next(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var p packet
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestHungChildManualStopDoesNotWaitForEngine(t *testing.T) {
	h := testHost(t)
	id, stream := startFixture(t, h, "hang")
	p := nextPacket(t, stream)
	var frame struct {
		Logic struct{ Variables map[string]int }
	}
	if json.Unmarshal(p.Frame, &frame) != nil || frame.Logic.Variables["level:pid"] == 0 || frame.Logic.Variables["level:pid"] == os.Getpid() {
		t.Fatalf("invalid engine process frame: %s", p.Frame)
	}

	var clients sync.WaitGroup
	for i := 1; i <= 128; i++ {
		clients.Add(1)
		go func(seq int) {
			defer clients.Done()
			if err := h.Input(id, Input{Seq: int64(seq), Keys: []string{"KeyD"}}); err != nil {
				t.Errorf("input: %v", err)
			}
		}(i)
	}
	clients.Wait()
	h.Stop(id)
	if _, err := stream.Next(t.Context()); !errors.Is(err, io.EOF) {
		t.Fatalf("stopped stream: %v", err)
	}
	newID, restarted := startFixture(t, h, "run")
	p = nextPacket(t, restarted)
	if newID == id || p.Type != "frame" {
		t.Fatalf("restart: %s %s", newID, p.Type)
	}
}

func TestChildFaultsEndStreamAndReleaseSlot(t *testing.T) {
	for _, fault := range []string{"hang", "exit", "broken", "oversize", "bad-frame", "out-of-order", "legacy", "wrong-ready"} {
		t.Run(fault, func(t *testing.T) {
			h := testHost(t)
			id, stream := startFixture(t, h, fault)
			p := nextPacket(t, stream)
			if p.Type == "frame" {
				p = nextPacket(t, stream)
			}
			if p.Type != "error" || p.Message == "" || p.Seq < 1 {
				t.Fatalf("terminal diagnostic: %+v", p)
			}
			if _, err := stream.Next(t.Context()); !errors.Is(err, io.EOF) {
				t.Fatalf("terminal stream: %v", err)
			}
			if err := h.Input(id, Input{Seq: 1}); err == nil {
				t.Fatal("ended session accepted input")
			}
			// Existing sessions never touch the new process or its message stream.
			_, other := startFixture(t, h, "run")
			if p := nextPacket(t, other); p.Type != "frame" {
				t.Fatal(p)
			}
		})
	}
}

func TestReplacementAndOrphanCleanup(t *testing.T) {
	h := testHost(t)
	id, old := startFixture(t, h, "run")
	_ = nextPacket(t, old)
	reconnected, err := h.Subscribe(id)
	if err != nil {
		t.Fatal(err)
	}
	old.Close() // stale disconnect cannot cancel the replacement subscription
	if _, err := old.Next(t.Context()); !errors.Is(err, io.EOF) {
		t.Fatalf("old subscription: %v", err)
	}
	time.Sleep(2 * h.config.ReconnectGrace)
	if p := nextPacket(t, reconnected); p.Type != "frame" || p.Seq < 3 {
		t.Fatalf("late subscriber did not receive latest full frame: %+v", p)
	}
	// Newest full input wins even if an older key release arrives afterwards.
	if err := h.Input(id, Input{Seq: 8, Jump: 2}); err != nil {
		t.Fatal(err)
	}
	if err := h.Input(id, Input{Seq: 7, Jump: 1}); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(time.Second)
	for {
		p := nextPacket(t, reconnected)
		var f struct {
			Logic struct{ Variables map[string]int64 }
		}
		if err := json.Unmarshal(p.Frame, &f); err != nil {
			t.Fatal(err)
		}
		if f.Logic.Variables["level:input"] == 8 && f.Logic.Variables["level:jump"] == 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("new input did not reach child")
		}
	}
	s := h.get(id)
	reconnected.Close()
	select {
	case <-s.ctx.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("orphaned child is still running")
	}
}

func TestDiagnosticsHTTP(t *testing.T) {
	h := testHost(t)
	mux := http.NewServeMux()
	h.Register(mux)
	mux.HandleFunc("GET /editor", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })
	request := func(method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	startBody := fmt.Sprintf(`{"version":1,"scene":%s,"colliders":[]}`, fixture("hang"))
	w := request("POST", "/api/runtime/start", startBody)
	var result struct{ ID string }
	if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &result) != nil || result.ID == "" {
		t.Fatalf("start: %d %s", w.Code, w.Body)
	}
	if w := request("GET", "/editor", ""); w.Code != 200 {
		t.Fatal(w.Code)
	}
	if w := request("POST", "/api/runtime/input?id="+result.ID, `{"seq":1,"keys":["KeyW"]}`); w.Code != 200 {
		t.Fatal(w.Code)
	}
	w = request("GET", "/api/runtime/events?id="+result.ID, "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"type":"error"`) {
		t.Fatalf("SSE: %s", w.Body)
	}
	if !strings.Contains(w.Body.String(), `"version":1`) || strings.Contains(w.Body.String(), `"version":2`) {
		t.Fatal("internal version leaked through HTTP adapter", w.Body.String())
	}
	if w := request("POST", "/api/runtime/stop?id="+result.ID, "{}"); w.Code != 200 {
		t.Fatal(w.Code)
	}
	if w := request("POST", "/api/runtime/start", strings.Replace(startBody, `"version":1`, `"version":2`, 1)); w.Code != 400 {
		t.Fatal(w.Code)
	}
}
