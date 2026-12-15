package studioapp

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"
)

func helloFixture() fields {
	return fields{"type": "hello", "protocol": desktopProtocol, "minVersion": 1, "maxVersion": 1, "role": "editor", "features": desktopFeatures}
}

func TestDesktopHandshakeRejectsIncompatiblePeers(t *testing.T) {
	for _, name := range []string{"normal", "future compatible", "wrong role", "missing feature", "duplicate feature", "null features", "wrong version", "reversed version", "wrong protocol", "extra field", "case alias", "duplicate field"} {
		t.Run(name, func(t *testing.T) {
			hello := helloFixture()
			switch name {
			case "future compatible":
				hello["maxVersion"] = 2
			case "wrong role":
				hello["role"] = "player"
			case "missing feature":
				hello["features"] = desktopFeatures[:4]
			case "duplicate feature":
				hello["features"] = append(append([]string{}, desktopFeatures...), desktopFeatures[0])
			case "null features":
				hello["features"] = nil
			case "wrong version":
				hello["minVersion"] = 2
				hello["maxVersion"] = 2
			case "reversed version":
				hello["maxVersion"] = 0
			case "wrong protocol":
				hello["protocol"] = "vibereal.other"
			case "extra field":
				hello["surprise"] = true
			case "case alias":
				hello["Role"] = "editor"
			}
			raw, _ := json.Marshal(hello)
			if name == "duplicate field" {
				raw = append([]byte(`{"role":"editor",`), raw[1:]...)
			}
			welcome, session, alphaSupported, err := desktopWelcome(raw, "editor")
			good := name == "normal" || name == "future compatible"
			if good {
				if err != nil || len(session) != 26 || welcome["session"] != session {
					t.Fatalf("welcome: %v %q %v", welcome, session, err)
				}
				if alphaSupported || containsDesktopFeature(desktopFeatureList(welcome), desktopViewportAlphaFeature) {
					t.Fatal("legacy peer unexpectedly negotiated viewport alpha")
				}
			} else if err == nil {
				t.Fatal("incompatible handshake accepted")
			}
		})
	}
}

func TestDesktopHandshakeNegotiatesOptionalViewportAlphaFeature(t *testing.T) {
	hello := helloFixture()
	hello["features"] = append(append([]string{}, desktopFeatures...), desktopViewportAlphaFeature)
	raw, _ := json.Marshal(hello)
	welcome, session, alphaSupported, err := desktopWelcome(raw, "editor")
	if err != nil || session == "" || !alphaSupported || !containsDesktopFeature(desktopFeatureList(welcome), desktopViewportAlphaFeature) {
		t.Fatalf("optional alpha negotiation: welcome=%v session=%q supported=%v err=%v", welcome, session, alphaSupported, err)
	}
}

func desktopFeatureList(welcome fields) []string {
	values, _ := welcome["features"].([]string)
	return values
}

func containsDesktopFeature(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func TestDesktopEnvelopeRejectsReplayAndAliases(t *testing.T) {
	for _, raw := range []string{
		`{"type":"ready"}`,
		`{"type":"ready","ipc":{"session":"s","seq":4}}`,
		`{"type":"ready","ipc":{"session":"old","seq":6}}`,
		`{"type":"ready","ipc":{"session":"s","seq":9007199254740992}}`,
		`{"type":"ready","ipc":{"session":"s","seq":6.0}}`,
		`{"type":"ready","ipc":{"session":"s","seq":null}}`,
		`{"type":"ready","ipc":{"session":"s","Seq":6}}`,
		`{"type":"ready","ipc":{"session":"s","seq":6,"seq":7}}`,
		`{"type":"ready","Type":"quit","ipc":{"session":"s","seq":6}}`,
		`{"type":"ready","ipc":{"session":"s","seq":6},"IPC":{"session":"s","seq":7}}`,
		`{"type":"ready","ipc":{"session":"s","seq":6}}{}`,
	} {
		if _, _, _, err := desktopEnvelope([]byte(raw), "s", 4); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
	kind, seq, _, err := desktopEnvelope([]byte(`{"type":"input","seq":999,"ipc":{"session":"s","seq":6}}`), "s", 4)
	if err != nil || kind != "input" || seq != 6 {
		t.Fatalf("independent sequence: %s %d %v", kind, seq, err)
	}
}

func nextDesktopRead(t *testing.T, r *desktopReader) desktopRead {
	t.Helper()
	select {
	case p := <-r.packets:
		return p
	case <-time.After(time.Second):
		t.Fatal("reader blocked")
		return desktopRead{}
	}
}

func TestDesktopReaderBoundsUnterminatedLine(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r, w := io.Pipe()
	defer r.Close()
	defer w.Close()
	reader := readDesktop(ctx, r)
	done := make(chan struct{})
	go func() { _, _ = w.Write(bytes.Repeat([]byte{'x'}, desktopRequestBytes+1)); close(done) }()
	p := nextDesktopRead(t, reader)
	if p.err == nil || !strings.Contains(p.err.Error(), "24 MiB") {
		t.Fatalf("unbounded partial line: %v", p.err)
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("writer not consumed")
	}
}

func TestDesktopReaderNeverExecutesUnterminatedJSON(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := readDesktop(ctx, strings.NewReader("{\"type\":\"ready\"}\n{\"type\":\"quit\"}"))
	if p := nextDesktopRead(t, r); p.err != nil || string(p.raw) != `{"type":"ready"}` {
		t.Fatalf("first packet: %s %v", p.raw, p.err)
	}
	if p := nextDesktopRead(t, r); p.err == nil || p.raw != nil {
		t.Fatal("unterminated command accepted")
	}
}

func waitDesktopWrite(t *testing.T, w *desktopWriter) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for !w.writing.Load() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if !w.writing.Load() {
		t.Fatal("writer did not start")
	}
}

func TestDesktopWriterPreservesBarriersAndAccountsInflight(t *testing.T) {
	r, out := io.Pipe()
	defer r.Close()
	w := newDesktopWriter(out)
	w.activate("session")
	if err := w.send(fields{"type": "frame", "value": 1}); err != nil {
		t.Fatal(err)
	}
	waitDesktopWrite(t, w)
	for _, p := range []fields{{"type": "frame", "value": 2}, {"type": "frame", "value": 3}, {"type": "state"}, {"type": "frame", "value": 4}, {"type": "frame", "value": 5}} {
		if err := w.send(p); err != nil {
			t.Fatal(err)
		}
	}
	w.mu.Lock()
	count := w.count
	w.mu.Unlock()
	if count != 4 {
		t.Fatalf("inflight + coalesced queue: %d", count)
	}
	read := make(chan []byte, 1)
	go func() { data, _ := io.ReadAll(r); read <- data }()
	if err := w.finish(time.Second); err != nil {
		t.Fatal(err)
	}
	data := <-read
	lines := bytes.Split(bytes.TrimSpace(data), []byte{'\n'})
	if len(lines) != 4 {
		t.Fatalf("barriers: %s", data)
	}
	for i, want := range []int{1, 3, 0, 5} {
		var p struct {
			Type  string
			Value int
			IPC   desktopMetadata
		}
		if err := json.Unmarshal(lines[i], &p); err != nil {
			t.Fatal(err)
		}
		if p.Value != want || p.IPC.Session != "session" {
			t.Fatalf("packet %d: %s", i, lines[i])
		}
	}
}

func TestDesktopWriterBlockedPipeIsCancelled(t *testing.T) {
	r, out := io.Pipe()
	defer r.Close()
	w := newDesktopWriter(out)
	if err := w.send(fields{"type": "notice", "message": "blocked"}); err != nil {
		t.Fatal(err)
	}
	waitDesktopWrite(t, w)
	for i := 1; i < desktopPendingMessages; i++ {
		if err := w.send(fields{"type": "notice"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.send(fields{"type": "notice"}); err == nil {
		t.Fatal("queue count ignored in-flight packet")
	}
	started := time.Now()
	if err := w.finish(40 * time.Millisecond); err == nil {
		t.Fatal("blocked pipe reported success")
	}
	if time.Since(started) > time.Second {
		t.Fatal("close failed to interrupt write")
	}
	select {
	case <-w.done:
	default:
		t.Fatal("writer goroutine remains")
	}
}

func TestDesktopWriterPayloadBudgetIncludesInflight(t *testing.T) {
	r, out := io.Pipe()
	defer r.Close()
	w := newDesktopWriter(out)
	defer w.finish(40 * time.Millisecond)
	payload := strings.Repeat("x", 33<<20)
	if err := w.send(fields{"type": "document", "text": payload}); err != nil {
		t.Fatal(err)
	}
	waitDesktopWrite(t, w)
	if err := w.send(fields{"type": "document", "text": payload}); err != nil {
		t.Fatal(err)
	}
	if err := w.send(fields{"type": "document", "text": payload}); err == nil {
		t.Fatal("three 33 MiB packets exceeded the 96 MiB payload budget")
	}
}

func TestDesktopWriterFullQueueStillDeliversFailureReason(t *testing.T) {
	r, out := io.Pipe()
	defer r.Close()
	w := newDesktopWriter(out)
	w.activate("session")
	if err := w.send(fields{"type": "state"}); err != nil {
		t.Fatal(err)
	}
	waitDesktopWrite(t, w)
	for i := 1; i < desktopPendingMessages; i++ {
		if err := w.send(fields{"type": "notice"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.terminal("queue limit"); err != nil {
		t.Fatal(err)
	}
	if err := w.send(fields{"type": "state"}); err == nil {
		t.Fatal("accepted state after terminal error")
	}
	read := make(chan []byte, 1)
	go func() { data, _ := io.ReadAll(r); read <- data }()
	if err := w.finish(time.Second); err != nil {
		t.Fatal(err)
	}
	lines := bytes.Split(bytes.TrimSpace(<-read), []byte{'\n'})
	if len(lines) != 2 {
		t.Fatalf("expected in-flight state then terminal, got %d", len(lines))
	}
	var p struct {
		Type, Message string
		IPC           desktopMetadata
	}
	if err := json.Unmarshal(lines[1], &p); err != nil {
		t.Fatal(err)
	}
	if p.Type != "connectionError" || p.Message != "queue limit" || p.IPC.Seq != 65 {
		t.Fatalf("lost reason/sequence: %s", lines[1])
	}
}

func TestDesktopWriterQuitFinishesOnlyStartedLine(t *testing.T) {
	r, out := io.Pipe()
	defer r.Close()
	w := newDesktopWriter(out)
	if err := w.send(fields{"type": "state", "message": "already writing"}); err != nil {
		t.Fatal(err)
	}
	waitDesktopWrite(t, w)
	if err := w.send(fields{"type": "mesh", "parts": []any{}}); err != nil {
		t.Fatal(err)
	}
	w.stopPending()
	read := make(chan []byte, 1)
	go func() { data, _ := io.ReadAll(r); read <- data }()
	if err := w.finish(time.Second); err != nil {
		t.Fatal(err)
	}
	data := <-read
	if bytes.Count(data, []byte{'\n'}) != 1 || !json.Valid(bytes.TrimSpace(data)) || !bytes.Contains(data, []byte("already writing")) {
		t.Fatalf("quit truncated a line or drained stale output: %s", data)
	}
}
