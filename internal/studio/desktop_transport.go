package studioapp

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

const (
	desktopProtocol         = "vibereal.desktop"
	desktopRequestBytes     = 24 << 20
	desktopMessageBytes     = 64 << 20
	desktopPendingMessages  = 64
	desktopPendingBytes     = 96 << 20
	desktopSendPendingBytes = 64 << 20
	desktopMaxSequence      = int64(1<<53 - 1)
	desktopHandshakeTimeout = 5 * time.Second
	desktopPeerTimeout      = 10 * time.Second
	desktopWriteTimeout     = 5 * time.Second
)

var desktopFeatures = []string{"scene.v12", "mesh.v2", "mesh.indexed.v1", "mesh.pbr.textureMaps.v1", "behavior.v7", "input.edges.v1", "heartbeat.v1", "prefabs.v1", "runtime.registry.v1", "mesh.catalog.v1", "runtime.pbr.v1", "runtime.pbr.baseColorTexture.v1", "runtime.pbr.normalMap.v1", "runtime.pbr.metalRoughnessMap.v1", "game.ui.runtime.v1", "runtime.debugger.v1"}

const desktopViewportAlphaFeature = "mesh.pbr.alphaMode.v1"

var desktopClock = time.Now()

func desktopElapsed() int64 { return time.Since(desktopClock).Nanoseconds() }

type desktopHello struct {
	Type       string   `json:"type"`
	Protocol   string   `json:"protocol"`
	MinVersion int      `json:"minVersion"`
	MaxVersion int      `json:"maxVersion"`
	Role       string   `json:"role"`
	Features   []string `json:"features"`
}

type desktopMetadata struct {
	Session string `json:"session"`
	Seq     int64  `json:"seq"`
}

func desktopWelcome(raw []byte, role string) (fields, string, bool, error) {
	var hello desktopHello
	if !utf8.Valid(raw) || decodeRequired(raw, &hello, "type", "protocol", "minVersion", "maxVersion", "role", "features") != nil ||
		hello.Type != "hello" || hello.Protocol != desktopProtocol || hello.Role != role ||
		hello.MinVersion < 1 || hello.MinVersion > 1 || hello.MaxVersion < 1 || hello.MaxVersion > 65535 {
		return nil, "", false, errors.New("편집기와 호스트의 통신 버전 또는 실행 역할이 맞지 않습니다. 같은 버전의 앱을 다시 실행하세요.")
	}
	if len(hello.Features) < len(desktopFeatures) || len(hello.Features) > 32 {
		return nil, "", false, errors.New("편집기의 필수 통신 기능을 확인할 수 없습니다.")
	}
	seen := map[string]bool{}
	for _, feature := range hello.Features {
		if len(feature) == 0 || len(feature) > 64 || seen[feature] {
			return nil, "", false, errors.New("편집기의 통신 기능 목록이 잘못되었습니다.")
		}
		for _, c := range feature {
			if c < 33 || c > 126 {
				return nil, "", false, errors.New("편집기의 통신 기능 이름이 잘못되었습니다.")
			}
		}
		seen[feature] = true
	}
	for _, feature := range desktopFeatures {
		if !seen[feature] {
			return nil, "", false, errors.New("편집기에 필요한 통신 기능이 없습니다. 같은 버전의 앱을 다시 실행하세요.")
		}
	}
	viewportAlpha := seen[desktopViewportAlphaFeature]
	features := append([]string(nil), desktopFeatures...)
	if viewportAlpha {
		features = append(features, desktopViewportAlphaFeature)
	}
	session := rand.Text()
	return fields{"type": "welcome", "protocol": desktopProtocol, "version": 1, "role": role, "session": session,
		"features": features, "limits": fields{
			"requestBytes": desktopRequestBytes, "messageBytes": desktopMessageBytes,
			"pendingMessages": desktopPendingMessages, "pendingBytes": desktopPendingBytes,
			"sendPendingBytes": desktopSendPendingBytes, "heartbeatMs": 2000, "timeoutMs": 10000,
			"handshakeMs": 5000, "writeTimeoutMs": 5000,
		}}, session, viewportAlpha, nil
}

// A bad edit can be rejected without losing the connection. Invalid connection
// metadata must never reach command dispatch, including case aliases/duplicates.
func desktopEnvelope(raw []byte, session string, last int64) (string, int64, map[string]json.RawMessage, error) {
	if !utf8.Valid(raw) {
		return "", last, nil, errors.New("통신 메시지가 UTF-8 형식이 아닙니다.")
	}
	values, err := objectFields(raw)
	if err != nil {
		return "", last, nil, errors.New("통신 메시지 객체의 형식이 잘못되었습니다.")
	}
	var kind string
	if json.Unmarshal(values["type"], &kind) != nil || kind == "" || len(kind) > 64 {
		return "", last, nil, errors.New("통신 메시지 종류가 잘못되었습니다.")
	}
	var meta desktopMetadata
	if decodeRequired(values["ipc"], &meta, "session", "seq") != nil || meta.Session != session ||
		meta.Seq <= last || meta.Seq > desktopMaxSequence {
		return "", last, nil, errors.New("통신 연결 또는 메시지 순서가 맞지 않습니다. 앱을 다시 실행하세요.")
	}
	// encoding/json accepts case-insensitive aliases. Reject aliases of protocol
	// fields before decoding a legacy command, whose own fields remain compatible.
	for name := range values {
		if (name != "type" && bytes.EqualFold([]byte(name), []byte("type"))) ||
			(name != "ipc" && bytes.EqualFold([]byte(name), []byte("ipc"))) {
			return "", last, nil, errors.New("통신 필드의 대소문자가 잘못되었습니다.")
		}
	}
	return kind, meta.Seq, values, nil
}

type desktopRead struct {
	raw []byte
	err error
}

type desktopReader struct {
	packets  chan desktopRead
	progress atomic.Int64
	partial  atomic.Bool
}

func readDesktop(ctx context.Context, in io.Reader) *desktopReader {
	r := &desktopReader{packets: make(chan desktopRead, 8)}
	go func() {
		defer close(r.packets)
		post := func(p desktopRead) bool {
			select {
			case r.packets <- p:
				return true
			case <-ctx.Done():
				return false
			}
		}
		block := make([]byte, 64<<10)
		var line []byte
		for {
			n, err := in.Read(block)
			if n > 0 {
				r.progress.Store(desktopElapsed())
				remaining := block[:n]
				for len(remaining) > 0 {
					end := bytes.IndexByte(remaining, '\n')
					length := len(remaining)
					if end >= 0 {
						length = end
					}
					if len(line)+length > desktopRequestBytes {
						post(desktopRead{err: errors.New("통신 요청이 24 MiB 한도를 넘었습니다.")})
						return
					}
					line = append(line, remaining[:length]...)
					r.partial.Store(end < 0 && len(line) > 0)
					if end < 0 {
						break
					}
					if !post(desktopRead{raw: line}) {
						return
					}
					line = nil
					r.partial.Store(false)
					remaining = remaining[end+1:]
				}
			}
			if err != nil {
				if len(line) > 0 {
					err = errors.New("통신 메시지가 완성되기 전에 연결이 끊겼습니다.")
				}
				post(desktopRead{err: err})
				return
			}
			select {
			case <-ctx.Done():
				return
			default:
			}
		}
	}()
	return r
}

type desktopWireMessage struct {
	kind string
	data []byte
}

// The only goroutine that writes the pipe owns no project/engine state while
// blocked. Queue accounting includes the in-flight message. Closing the pipe
// interrupts an OS write, including when its peer has stopped reading.
type desktopWriter struct {
	out          io.Writer
	mu           sync.Mutex
	queue        []desktopWireMessage
	bytes, count int
	stopping     bool
	err          error
	session      string
	seq          int64
	wake         chan struct{}
	failed       chan error
	done         chan struct{}
	progress     atomic.Int64
	writing      atomic.Bool
	closeOnce    sync.Once
}

func newDesktopWriter(out io.Writer) *desktopWriter {
	w := &desktopWriter{out: out, wake: make(chan struct{}, 1), failed: make(chan error, 1), done: make(chan struct{})}
	go w.run()
	return w
}

func (w *desktopWriter) signal() {
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

func (w *desktopWriter) send(v any) error {
	return w.sendMessage(v, false)
}

func (w *desktopWriter) terminal(message string) error {
	return w.sendMessage(fields{"type": "connectionError", "message": message}, true)
}

func (w *desktopWriter) sendMessage(v any, terminal bool) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	// The host sends objects only. Extracting just type avoids copying a whole
	// project or mesh through an additional map[string]RawMessage.
	var head struct {
		Type string `json:"type"`
	}
	if len(data) < 2 || data[0] != '{' || json.Unmarshal(data, &head) != nil || head.Type == "" {
		return errors.New("보낼 통신 메시지의 형식이 잘못되었습니다.")
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.err != nil {
		return w.err
	}
	if w.stopping {
		return errors.New("통신 연결이 종료 중입니다.")
	}
	if w.session != "" {
		maximum := desktopMaxSequence - 1
		if terminal {
			maximum = desktopMaxSequence
		}
		if w.seq >= maximum {
			return errors.New("통신 메시지 순서 한도에 도달했습니다.")
		}
		w.seq++
		prefix, _ := json.Marshal(struct {
			IPC desktopMetadata `json:"ipc"`
		}{desktopMetadata{w.session, w.seq}})
		wire := make([]byte, 0, len(prefix)+len(data))
		wire = append(wire, prefix[:len(prefix)-1]...)
		wire = append(wire, ',')
		data = append(wire, data[1:]...)
	}
	if len(data) > desktopMessageBytes {
		return errors.New("통신 응답이 64 MiB 한도를 넘었습니다.")
	}
	data = append(data, '\n')
	if terminal {
		// A full normal queue must not conceal its own failure reason. Keep an
		// in-flight line intact, discard unsent state, then send one final error.
		for i, item := range w.queue {
			w.bytes -= len(item.data)
			w.count--
			w.queue[i] = desktopWireMessage{}
		}
		w.queue = nil
		w.stopping = true
	}
	replace := len(w.queue) > 0 && head.Type == "frame" && w.queue[len(w.queue)-1].kind == "frame"
	oldBytes, oldCount := 0, 0
	if replace {
		oldBytes = len(w.queue[len(w.queue)-1].data)
		oldCount = 1
	}
	if w.bytes-oldBytes+len(data) > desktopPendingBytes || w.count-oldCount+1 > desktopPendingMessages {
		return errors.New("화면 통신 대기열이 가득 찼습니다. 연결을 종료합니다.")
	}
	item := desktopWireMessage{head.Type, data}
	if replace {
		w.queue[len(w.queue)-1] = item
	} else {
		w.queue = append(w.queue, item)
	}
	w.bytes += len(data) - oldBytes
	w.count += 1 - oldCount
	w.signal()
	return nil
}

func (w *desktopWriter) activate(session string) { w.mu.Lock(); w.session = session; w.mu.Unlock() }

// Once quit has been received the UI needs EOF, not stale snapshots. Finish
// only an already-started line so the reader never sees a truncated JSON object.
func (w *desktopWriter) stopPending() {
	w.mu.Lock()
	for i, item := range w.queue {
		w.bytes -= len(item.data)
		w.count--
		w.queue[i] = desktopWireMessage{}
	}
	w.queue = nil
	w.stopping = true
	w.mu.Unlock()
	w.signal()
}

func (w *desktopWriter) closePipe() {
	w.closeOnce.Do(func() {
		if c, ok := w.out.(io.Closer); ok {
			_ = c.Close()
		}
	})
}

func (w *desktopWriter) abort(err error) {
	w.mu.Lock()
	if w.err == nil {
		w.err = err
		w.queue = nil
		w.failed <- err
	}
	w.stopping = true
	w.mu.Unlock()
	w.closePipe()
	w.signal()
}

func (w *desktopWriter) run() {
	defer close(w.done)
	for {
		w.mu.Lock()
		if w.err != nil || (w.stopping && len(w.queue) == 0) {
			w.mu.Unlock()
			return
		}
		if len(w.queue) == 0 {
			w.mu.Unlock()
			<-w.wake
			continue
		}
		item := w.queue[0]
		w.queue[0] = desktopWireMessage{}
		w.queue = w.queue[1:]
		w.mu.Unlock()
		w.progress.Store(desktopElapsed())
		w.writing.Store(true)
		for offset := 0; offset < len(item.data); {
			end := min(offset+(64<<10), len(item.data))
			n, err := w.out.Write(item.data[offset:end])
			if n > 0 {
				offset += n
				w.progress.Store(desktopElapsed())
			}
			if err != nil || n == 0 {
				w.writing.Store(false)
				w.abort(errors.New("화면으로 전송하는 연결이 끊겼습니다."))
				return
			}
		}
		w.writing.Store(false)
		w.mu.Lock()
		w.count--
		w.bytes -= len(item.data)
		w.mu.Unlock()
	}
}

func (w *desktopWriter) finish(timeout time.Duration) error {
	w.mu.Lock()
	w.stopping = true
	w.mu.Unlock()
	w.signal()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-w.done:
	case <-timer.C:
		w.abort(errors.New("화면으로 보내는 통신이 응답하지 않습니다."))
		// Production pipe closers interrupt Write. Do not wait indefinitely for a
		// foreign io.Writer that violates that lifetime contract.
		select {
		case <-w.done:
		case <-time.After(100 * time.Millisecond):
		}
	}
	w.closePipe()
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.err
}
