package studioapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The real editor stream persists authoring identity and correlates commits.
// Initial mesh work is CPU-only; this test does not start playback or native UI.
func TestProjectSaveRealDesktopPipeSaveReopenUndoAndStale(t *testing.T) {
	p := releaseProjectFixture(t, 12)
	a := &studio{dir: t.TempDir(), settings: &preferences{}, files: os.DirFS("../../web"), jobSlots: make(chan struct{}, 2)}
	if err := writeJSONFile(filepath.Join(a.dir, "project.json"), projectFile{Game: &p, Revision: "original"}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	in, requests := io.Pipe()
	responses, output := io.Pipe()
	done := make(chan error, 1)
	packets := make(chan map[string]json.RawMessage, 64)
	decodeErrors := make(chan error, 1)
	go func() { done <- a.desktop(ctx, in, output); _ = output.Close() }()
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
				t.Error("desktop did not stop")
			}
		}
		a.closeJobs()
	})
	encoder := json.NewEncoder(requests)
	if err := encoder.Encode(desktopHello{Type: "hello", Protocol: desktopProtocol, MinVersion: 1, MaxVersion: 1, Role: "editor", Features: desktopFeatures}); err != nil {
		t.Fatal(err)
	}
	session := ""
	var seq, nonce int64
	send := func(packet fields) {
		t.Helper()
		seq++
		packet["ipc"] = fields{"session": session, "seq": seq}
		if err := encoder.Encode(packet); err != nil && !(packet["type"] == "quit" && errors.Is(err, io.ErrClosedPipe)) {
			t.Fatal(err)
		}
	}
	await := func(match func(map[string]json.RawMessage) bool) map[string]json.RawMessage {
		t.Helper()
		timeout := time.NewTimer(15 * time.Second)
		defer timeout.Stop()
		heartbeat := time.NewTicker(time.Second)
		defer heartbeat.Stop()
		for {
			select {
			case packet := <-packets:
				if string(packet["type"]) == `"connectionError"` || string(packet["type"]) == `"fatal"` {
					t.Fatal("desktop connection failed", string(packet["message"]))
				}
				if match(packet) {
					return packet
				}
			case err := <-decodeErrors:
				t.Fatal("desktop stream ended", err)
			case <-heartbeat.C:
				if session != "" {
					nonce++
					send(fields{"type": "ping", "nonce": nonce})
				}
			case <-timeout.C:
				t.Fatal("desktop savegame settings response timed out")
			}
		}
	}
	welcome := await(func(p map[string]json.RawMessage) bool { return string(p["type"]) == `"welcome"` })
	if err := json.Unmarshal(welcome["session"], &session); err != nil || session == "" {
		t.Fatal("missing session", err)
	}
	send(fields{"type": "ready"})
	state := await(func(p map[string]json.RawMessage) bool {
		return string(p["type"]) == `"state"` && len(p["projectRevision"]) != 0
	})
	var revision string
	_ = json.Unmarshal(state["projectRevision"], &revision)
	firstRevision := revision
	apply := func(kind, id string, extras fields) map[string]json.RawMessage {
		t.Helper()
		command := fields{"type": kind, "baseProjectRevision": revision, "saveRequestId": id}
		for k, v := range extras {
			command[k] = v
		}
		send(command)
		result := await(func(p map[string]json.RawMessage) bool {
			var receipt projectSaveReceipt
			_ = json.Unmarshal(p["projectSaveReceipt"], &receipt)
			return receipt.RequestID == id
		})
		var receipt projectSaveReceipt
		_ = json.Unmarshal(result["projectSaveReceipt"], &receipt)
		_ = json.Unmarshal(result["projectRevision"], &revision)
		if receipt.Type != kind || receipt.ProjectRevision != revision {
			t.Fatal("wrong saved receipt")
		}
		return result
	}
	state = apply("projectSaveSet", "pipe_enable", fields{"saveEnabled": true, "dataVersion": 1})
	if revision == firstRevision || !bytes.Contains(state["projectSave"], []byte(`"runtimeSupported":false`)) || string(state["playSupported"]) != "false" || string(state["nativeExportSupported"]) != "false" {
		t.Fatal("savegame state did not expose authoring-only support")
	}
	loaded, err := a.readProject()
	if err != nil || loaded.Game == nil || loaded.Game.Identity == nil || !loaded.Game.Identity.SaveEnabled || loaded.Game.Version != 12 {
		t.Fatal("real pipe did not persist identity", err)
	}
	identity := loaded.Game.Identity.GameID
	before, err := os.ReadFile(filepath.Join(a.dir, "project.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, shape := range []bool{false, true} {
		command := fields{"type": "projectSaveFork", "baseProjectRevision": firstRevision, "saveRequestId": "pipe_rejected"}
		if shape {
			command["baseProjectRevision"], command["unexpected"] = revision, true
		}
		send(command)
		_ = await(func(p map[string]json.RawMessage) bool {
			return string(p["type"]) == `"notice"` && string(p["saveRequestId"]) == `"pipe_rejected"`
		})
		after, err := os.ReadFile(filepath.Join(a.dir, "project.json"))
		if err != nil || !bytes.Equal(before, after) {
			t.Fatal("rejected pipe command changed storage", err)
		}
	}
	file := filepath.Join(t.TempDir(), "저장한 세이브 설정.vibereal.json")
	send(fields{"type": "save", "path": file})
	_ = await(func(p map[string]json.RawMessage) bool {
		return string(p["type"]) == `"notice"` && strings.Contains(string(p["message"]), "프로젝트를 저장")
	})
	saved, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	opened, err := parseProject(saved)
	if err != nil || opened.Identity == nil || opened.Identity.GameID != identity {
		t.Fatal("portable save lost identity", err)
	}
	_ = apply("projectSaveSet", "pipe_disable", fields{"saveEnabled": false, "dataVersion": 1})
	resetRevision := revision
	send(fields{"type": "undo"})
	state = await(func(p map[string]json.RawMessage) bool {
		return string(p["type"]) == `"state"` && string(p["projectRevision"]) != `"`+resetRevision+`"` && bytes.Contains(p["projectSave"], []byte(`"saveEnabled":true`))
	})
	if state["projectSaveReceipt"] != nil {
		t.Fatal("undo repeated an old savegame receipt")
	}
	send(fields{"type": "open", "path": file})
	_ = await(func(p map[string]json.RawMessage) bool {
		return string(p["type"]) == `"state"` && strings.Contains(string(p["message"]), "프로젝트를 열었습니다")
	})
	loaded, err = a.readProject()
	if err != nil || loaded.Game == nil || loaded.Game.Identity == nil || loaded.Game.Identity.GameID != identity {
		t.Fatal("reopening the saved project changed identity", err)
	}
	send(fields{"type": "quit"})
	select {
	case err := <-done:
		ended = true
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("desktop did not quit")
	}
}
