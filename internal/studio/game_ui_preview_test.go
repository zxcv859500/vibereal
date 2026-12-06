package studioapp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func desktopUIPreviewFixture(t *testing.T) (*desktop, *bytes.Buffer) {
	t.Helper()
	d, _ := desktopUIFixture(t, true)
	var cancel context.CancelFunc
	d.ctx, cancel = context.WithCancel(t.Context())
	d.app.jobSlots = make(chan struct{}, 1)
	buffer := &bytes.Buffer{}
	d.wire = newDesktopWriter(buffer)
	t.Cleanup(func() { cancel(); d.uiPreviewWorkers.Wait(); _ = d.wire.finish(time.Second) })
	return d, buffer
}

func desktopUIPreviewRequest(d *desktop, request string) desktopInput {
	return desktopInput{Type: "gameUIPreview", UIRequestID: request, ScreenID: "hud", UIWidth: 1280, UIHeight: 720,
		BaseProjectRevision: d.projectRevision, UIVariables: map[string]json.RawMessage{"game:coins": json.RawMessage(`9`), "level:status": json.RawMessage(`"작업 프로세스"`)}}
}

func waitDesktopUIPreview(t *testing.T, d *desktop) taskResult {
	t.Helper()
	select {
	case result := <-d.results:
		if result.kind != "gameUIPreview" || result.uiPreview == nil {
			t.Fatal("unexpected async task", result.kind)
		}
		return result
	case <-time.After(15 * time.Second):
		t.Fatal("isolated UI preview did not finish")
		return taskResult{}
	}
}

func TestGameUIPreviewActualWorkerPreservesAuthoring(t *testing.T) {
	d, buffer := desktopUIPreviewFixture(t)
	unchanged := desktopUISnapshot(t, d)
	op := desktopUIPreviewRequest(d, "preview-1")
	if err := d.handle(op); err != nil {
		t.Fatal(err)
	}
	// A caller may discard or reuse its request after the asynchronous dispatch.
	op.UIVariables["game:coins"][0] = '1'
	result := waitDesktopUIPreview(t, d)
	if result.uiPreview.err != nil {
		t.Fatal("actual supervised engine job rejected UI", result.uiPreview.err)
	}
	if result.uiPreview.projection.ScreenID != "hud" || len(result.uiPreview.projection.Nodes) != 7 {
		t.Fatal("wrong projected screen")
	}
	var coin struct {
		ResolvedText string `json:"resolvedText"`
	}
	if err := json.Unmarshal(result.uiPreview.projection.Nodes[2], &coin); err != nil || coin.ResolvedText != "9" {
		t.Fatal("request snapshot or variable binding changed", coin, err)
	}
	d.finish(result)
	if err := d.wire.finish(time.Second); err != nil {
		t.Fatal(err)
	}
	var packet map[string]json.RawMessage
	if err := json.Unmarshal(bytes.TrimSpace(buffer.Bytes()), &packet); err != nil || string(packet["type"]) != `"gameUIPreview"` || string(packet["uiRequestId"]) != `"preview-1"` || len(packet["projection"]) == 0 || packet["error"] != nil {
		t.Fatal("correlated preview response missing", err, buffer.String())
	}
	unchanged()
}

func TestGameUIPreviewSupersededAndEditedResultsAreDiscarded(t *testing.T) {
	d, buffer := desktopUIPreviewFixture(t)
	// Keep jobs queued so replacing an admitted request has a deterministic
	// cancellation boundary, independent of process launch timing.
	d.app.jobSlots <- struct{}{}
	if err := d.handle(desktopUIPreviewRequest(d, "old")); err != nil {
		t.Fatal(err)
	}
	first := d.uiPreviewActive
	for i := 1; i <= 30; i++ {
		if err := d.handle(desktopUIPreviewRequest(d, fmt.Sprintf("new-%d", i))); err != nil {
			t.Fatal(err)
		}
		if d.uiPreviewActive != first || d.uiPreviewPending == nil || d.uiPreviewPending.requestID != fmt.Sprintf("new-%d", i) {
			t.Fatal("preview burst was not bounded to one active and one latest pending job")
		}
	}
	old := waitDesktopUIPreview(t, d)
	d.finish(old)
	d.finish(old) // A duplicate old completion must not finish the newly active job.
	<-d.app.jobSlots
	latest := waitDesktopUIPreview(t, d)
	if latest.uiPreview.requestID != "new-30" || latest.uiPreview.err != nil {
		t.Fatal("superseded worker was published", latest.uiPreview)
	}
	ui := cloneGameUI(d.project.UI)
	*ui.Screens[0].Nodes[1].Text = "새 프로젝트 수정"
	if err := d.handle(desktopInput{Type: "gameUISet", BaseProjectRevision: d.projectRevision, GameUI: gameUITestJSON(t, ui)}); err != nil {
		t.Fatal(err)
	}
	d.finish(latest) // same request generation, but no longer the same project.
	if err := d.wire.finish(time.Second); err != nil {
		t.Fatal(err)
	}
	for _, line := range bytes.Split(bytes.TrimSpace(buffer.Bytes()), []byte{'\n'}) {
		var packet map[string]json.RawMessage
		if err := json.Unmarshal(line, &packet); err != nil {
			t.Fatal(err)
		}
		if string(packet["type"]) == `"gameUIPreview"` {
			t.Fatal("obsolete preview response reached the UI", string(line))
		}
	}
}

func TestGameUIPreviewErrorsAndStrictRequestDoNotEdit(t *testing.T) {
	d, buffer := desktopUIPreviewFixture(t)
	unchanged := desktopUISnapshot(t, d)
	op := desktopUIPreviewRequest(d, "typed-error")
	op.UIVariables["game:coins"] = json.RawMessage(`"wrong type"`)
	if err := d.handle(op); err != nil {
		t.Fatal("well-formed request did not reach async validation", err)
	}
	result := waitDesktopUIPreview(t, d)
	if result.uiPreview.err == nil {
		t.Fatal("wrong-type present binding was treated as absent")
	}
	d.finish(result)
	if err := d.wire.finish(time.Second); err != nil {
		t.Fatal(err)
	}
	var packet map[string]json.RawMessage
	if err := json.Unmarshal(bytes.TrimSpace(buffer.Bytes()), &packet); err != nil || len(packet["error"]) == 0 || packet["projection"] != nil {
		t.Fatal("invalid variables did not produce a correlated error", err)
	}
	unchanged()
	valid := fields{"type": "gameUIPreview", "ipc": fields{"session": "s", "seq": 1}, "baseProjectRevision": d.projectRevision,
		"uiRequestId": "request", "screenId": "hud", "width": 1280, "height": 720, "variables": fields{}}
	if err := validateGameUICommandPacket(gameUITestJSON(t, valid), "gameUIPreview"); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"variables", "width", "uiRequestId"} {
		copy := make(fields, len(valid))
		for k, v := range valid {
			copy[k] = v
		}
		copy[field] = nil
		if err := validateGameUICommandPacket(gameUITestJSON(t, copy), "gameUIPreview"); err == nil {
			t.Fatal("null preview field accepted", field)
		}
	}
	valid["unexpected"] = true
	if err := validateGameUICommandPacket(gameUITestJSON(t, valid), "gameUIPreview"); err == nil {
		t.Fatal("unknown preview field accepted")
	}
	op = desktopUIPreviewRequest(d, "stale")
	op.BaseProjectRevision = "old"
	if err := d.handle(op); err == nil {
		t.Fatal("stale preview accepted")
	}
	unchanged()
}

func TestGameUIPreviewRealDesktopPipeOpenCommitUndo(t *testing.T) {
	p := gameUITestProject(t)
	a := &studio{dir: t.TempDir(), settings: &preferences{}, files: os.DirFS("../../web"), jobSlots: make(chan struct{}, 2)}
	if err := writeJSONFile(filepath.Join(a.dir, "project.json"), projectFile{Game: &p, Revision: "saved"}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	in, requests := io.Pipe()
	responses, out := io.Pipe()
	done := make(chan error, 1)
	packets := make(chan map[string]json.RawMessage, 32)
	decodeErrors := make(chan error, 1)
	go func() { done <- a.desktop(ctx, in, out); _ = out.Close() }()
	go func() {
		decoder := json.NewDecoder(responses)
		for {
			var packet map[string]json.RawMessage
			if err := decoder.Decode(&packet); err != nil {
				decodeErrors <- err
				return
			}
			select {
			case packets <- packet:
			case <-ctx.Done():
				return
			}
		}
	}()
	ended := false
	t.Cleanup(func() {
		cancel()
		_ = requests.Close()
		_ = responses.Close()
		if !ended {
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Error("desktop did not reap UI workers")
			}
		}
	})
	encoder := json.NewEncoder(requests)
	if err := encoder.Encode(desktopHello{Type: "hello", Protocol: desktopProtocol, MinVersion: 1, MaxVersion: 1, Role: "editor", Features: desktopFeatures}); err != nil {
		t.Fatal(err)
	}
	session := ""
	var seq, nonce int64
	sendPacket := func(packet fields) error {
		seq++
		packet["ipc"] = fields{"session": session, "seq": seq}
		if err := encoder.Encode(packet); err != nil {
			if packet["type"] == "quit" && errors.Is(err, io.ErrClosedPipe) {
				// The receiver may consume quit and close the pipe before the
				// writer resumes. The host's nil return below proves normal quit.
				t.Log("quit write observed pipe closure; checking host exit result")
				return nil
			}
			return err
		}
		return nil
	}
	send := func(packet fields) {
		t.Helper()
		if err := sendPacket(packet); err != nil {
			t.Fatal(err)
		}
	}
	peer := desktopTestPeer{packets: packets, decodeErrors: decodeErrors,
		interrupt: func(err error) { _ = requests.CloseWithError(err) },
		heartbeat: func() error {
			if session == "" {
				return nil
			}
			nonce++
			return sendPacket(fields{"type": "ping", "nonce": nonce})
		}}
	wait := func(kind string, budget time.Duration, cpuOperation bool) map[string]json.RawMessage {
		t.Helper()
		started := time.Now()
		packet, err := peer.await(ctx, kind, budget, time.Second, cpuOperation)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("desktop %s after %s (CPU operation=%v)", kind, time.Since(started).Round(time.Millisecond), cpuOperation)
		return packet
	}
	await := func(kind string) map[string]json.RawMessage {
		t.Helper()
		return wait(kind, desktopTestReplyTimeout, false)
	}
	// These explicit CPU operations run with free job slots. Their real child
	// may use the product's 40s execution allowance before its 5s transport;
	// ordinary replies and synchronous rejected previews retain the 15s bound.
	awaitJob := func(kind string) map[string]json.RawMessage {
		t.Helper()
		return wait(kind, desktopTestJobReplyTimeout, true)
	}
	welcome := await("welcome")
	if err := json.Unmarshal(welcome["session"], &session); err != nil || session == "" {
		t.Fatal("no session", err)
	}
	send(fields{"type": "ready"})
	state := await("state")
	var revision string
	_ = json.Unmarshal(state["projectRevision"], &revision)
	if revision == "" || string(state["playSupported"]) != "false" {
		t.Fatal("project13 state missing")
	}
	_ = awaitJob("mesh") // Actual authoring13 -> isolated mesh job -> Goja -> desktop.
	send(fields{"type": "gameUIPreview", "baseProjectRevision": revision, "uiRequestId": "pipe-first", "screenId": "hud", "width": 1280, "height": 720, "variables": fields{"game:coins": 8}})
	preview := awaitJob("gameUIPreview")
	if preview["error"] != nil || len(preview["projection"]) == 0 {
		t.Fatal("actual desktop preview failed", string(preview["error"]))
	}
	ui := cloneGameUI(p.UI)
	*ui.Screens[0].Nodes[1].Text = "파이프에서 수정"
	send(fields{"type": "gameUISet", "baseProjectRevision": revision, "gameUI": ui})
	state = await("state")
	var changed string
	_ = json.Unmarshal(state["projectRevision"], &changed)
	if changed == revision || string(state["canUndo"]) != "true" {
		t.Fatal("pipe edit was not committed")
	}
	send(fields{"type": "undo"})
	state = await("state")
	var restored string
	_ = json.Unmarshal(state["projectRevision"], &restored)
	var restoredUI GameUI
	if err := json.Unmarshal(state["gameUI"], &restoredUI); err != nil || !bytes.Equal(gameUITestJSON(t, restoredUI), gameUITestJSON(t, p.UI)) {
		t.Fatal("pipe undo lost UI", err)
	}
	_ = awaitJob("mesh") // Undo also rebakes; wait before occupying all job slots.
	send(fields{"type": "gameUIPreview", "baseProjectRevision": changed, "uiRequestId": "pipe-stale", "screenId": "hud", "width": 1280, "height": 720, "variables": fields{}})
	stale := await("gameUIPreview")
	if stale["error"] == nil || string(stale["uiRequestId"]) != `"pipe-stale"` {
		t.Fatal("stale request lost its error correlation")
	}
	staleNotice := await("notice")
	if string(staleNotice["uiRequestId"]) != `"pipe-stale"` {
		t.Fatal("stale preview notice lost its error correlation", staleNotice)
	}
	send(fields{"type": "gameUIPreview", "baseProjectRevision": restored, "uiRequestId": "pipe-current", "screenId": "title", "width": 960, "height": 540, "variables": fields{}})
	preview = awaitJob("gameUIPreview")
	if preview["error"] != nil || string(preview["uiRequestId"]) != `"pipe-current"` {
		t.Fatal("connection did not recover after a rejected preview")
	}
	// The native designer's actual screen transactions share this transport,
	// including strict packet errors and persistence receipts.
	draft := cloneGameUI(p.UI).Screens[0]
	*draft.Nodes[1].Text = "저장 전 파이프 초안"
	send(fields{"type": "gameUIPreview", "baseProjectRevision": restored, "uiRequestId": "pipe-draft", "screenId": draft.ID, "width": 960, "height": 540, "variables": fields{}, "screen": draft, "draftRevision": "pipe-draft-1"})
	preview = awaitJob("gameUIPreview")
	if preview["error"] != nil || string(preview["draftRevision"]) != `"pipe-draft-1"` {
		t.Fatal("draft preview did not preserve identity", preview)
	}
	apply := func(packet fields) {
		t.Helper()
		packet["baseProjectRevision"] = restored
		send(packet)
		state = await("state")
		var receipt gameUIReceipt
		if err := json.Unmarshal(state["gameUIReceipt"], &receipt); err != nil || receipt.RequestID != packet["uiRequestId"] || receipt.Type != packet["type"] {
			t.Fatal("screen/image commit did not return its own receipt", receipt, err)
		}
		_ = json.Unmarshal(state["projectRevision"], &restored)
		if receipt.ProjectRevision != restored {
			t.Fatal("receipt acknowledged a different project")
		}
	}
	apply(fields{"type": "gameUIScreenSet", "uiRequestId": "pipe-screen-save", "screen": draft, "mode": "replace"})
	var savedUI GameUI
	if err := json.Unmarshal(state["gameUI"], &savedUI); err != nil || *savedUI.Screens[0].Nodes[1].Text != *draft.Nodes[1].Text {
		t.Fatal("partial screen was not saved", err)
	}
	// An unknown body field must release only this request's pending form.
	send(fields{"type": "gameUIScreenDelete", "baseProjectRevision": restored, "uiRequestId": "pipe-shape-error", "screenId": draft.ID, "unexpected": true})
	shape := await("notice")
	if string(shape["uiRequestId"]) != `"pipe-shape-error"` {
		t.Fatal("strict error lost request ID", shape)
	}
	send(fields{"type": "gameUIScreenDelete", "baseProjectRevision": revision, "uiRequestId": "pipe-stale-delete", "screenId": draft.ID})
	staleDelete := await("notice")
	if string(staleDelete["uiRequestId"]) != `"pipe-stale-delete"` {
		t.Fatal("stale edit error lost request ID", staleDelete)
	}
	send(fields{"type": "undo"})
	state = await("state")
	_ = json.Unmarshal(state["projectRevision"], &restored)
	_ = awaitJob("mesh")
	pngBytes, err := base64.StdEncoding.DecodeString(p.UI.Images[0].PNG)
	if err != nil {
		t.Fatal(err)
	}
	pngPath := filepath.Join(t.TempDir(), "shared-logo.png")
	if err := os.WriteFile(pngPath, pngBytes, 0600); err != nil {
		t.Fatal(err)
	}
	apply(fields{"type": "gameUIImageImport", "uiRequestId": "pipe-image-import", "path": pngPath, "name": "가져온 로고"})
	var imported gameUIReceipt
	_ = json.Unmarshal(state["gameUIReceipt"], &imported)
	if imported.ImageID == "" {
		t.Fatal("import receipt omitted stable image ID")
	}
	send(fields{"type": "gameUIImageGet", "baseProjectRevision": restored, "uiRequestId": "pipe-image-get", "imageId": imported.ImageID})
	image := await("gameUIImage")
	var data, hash string
	_ = json.Unmarshal(image["png"], &data)
	_ = json.Unmarshal(image["sha256"], &hash)
	if data != p.UI.Images[0].PNG || hash != fmt.Sprintf("%x", sha256.Sum256(pngBytes)) || string(image["uiRequestId"]) != `"pipe-image-get"` {
		t.Fatal("image fetch changed content or identity", image)
	}
	send(fields{"type": "gameUIImageDelete", "baseProjectRevision": restored, "uiRequestId": "pipe-image-used", "imageId": p.UI.Images[0].ID})
	used := await("notice")
	if string(used["uiRequestId"]) != `"pipe-image-used"` {
		t.Fatal("used-image error lost request ID", used)
	}
	apply(fields{"type": "gameUIImageDelete", "uiRequestId": "pipe-image-delete", "imageId": imported.ImageID})
	original, err := os.ReadFile(pngPath)
	if err != nil || !bytes.Equal(original, pngBytes) {
		t.Fatal("import changed original PNG", err)
	}
	loaded, err := a.readProject()
	if err != nil || loaded.Game == nil || loaded.Revision != restored || !bytes.Equal(gameUITestJSON(t, loaded.Game.UI), gameUITestJSON(t, p.UI)) {
		t.Fatal("preview changed persisted state", err)
	}
	// Quit must cancel and join an admitted preview even when no job slot is
	// available. A queued preview must not keep the desktop process alive.
	for range 2 {
		select {
		case a.jobSlots <- struct{}{}:
		default:
			t.Fatal("shutdown fixture expected idle job slots")
		}
	}
	send(fields{"type": "gameUIPreview", "baseProjectRevision": restored, "uiRequestId": "pipe-shutdown", "screenId": "hud", "width": 1280, "height": 720, "variables": fields{}})
	send(fields{"type": "quit"})
	select {
	case err := <-done:
		ended = true
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("desktop normal quit did not finish")
	}
}
