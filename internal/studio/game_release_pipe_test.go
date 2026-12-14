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

	"vibereal.studio/editor/internal/gamerelease"
)

func TestGameReleaseCommandStrictnessAndErrorCorrelation(t *testing.T) {
	packet := fields{"type": "projectReleaseSet", "ipc": fields{"session": "session", "seq": 1}, "baseProjectRevision": "base", "releaseRequestId": "release_request", "title": "", "versionString": "1.0.0", "build": 1, "windowPreset": 0, "windowMode": 0, "graphicsQuality": 0, "interactionKey": gamerelease.DefaultInteractionKey, "saveLocation": gamerelease.DefaultSaveLocation, "iconAction": "keep"}
	valid := gameUITestJSON(t, packet)
	if err := validateGameReleaseCommandPacket(valid, "projectReleaseSet"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"unknown", "missing title", "null title", "missing build", "null build", "fractional build", "missing window preset", "null window preset", "fractional window preset", "invalid window preset", "missing window mode", "null window mode", "fractional window mode", "invalid window mode", "missing graphics quality", "null graphics quality", "fractional graphics quality", "invalid graphics quality", "missing interaction key", "null interaction key", "invalid interaction key", "reserved interaction key", "missing save location", "null save location", "invalid save location", "duplicate title", "case alias", "keep path", "null path", "import missing path", "unpaired surrogate", "reset extra", "reset null revision"} {
		t.Run(name, func(t *testing.T) {
			var changed fields
			if err := json.Unmarshal(valid, &changed); err != nil {
				t.Fatal(err)
			}
			kind := "projectReleaseSet"
			switch name {
			case "unknown":
				changed["unexpected"] = true
			case "missing title":
				delete(changed, "title")
			case "null title":
				changed["title"] = nil
			case "missing build":
				delete(changed, "build")
			case "null build":
				changed["build"] = nil
			case "fractional build":
				changed["build"] = 1.5
			case "missing window preset":
				delete(changed, "windowPreset")
			case "null window preset":
				changed["windowPreset"] = nil
			case "fractional window preset":
				changed["windowPreset"] = 1.5
			case "invalid window preset":
				changed["windowPreset"] = 4
			case "missing window mode":
				delete(changed, "windowMode")
			case "null window mode":
				changed["windowMode"] = nil
			case "fractional window mode":
				changed["windowMode"] = 1.5
			case "invalid window mode":
				changed["windowMode"] = 2
			case "missing graphics quality":
				delete(changed, "graphicsQuality")
			case "null graphics quality":
				changed["graphicsQuality"] = nil
			case "fractional graphics quality":
				changed["graphicsQuality"] = 0.5
			case "invalid graphics quality":
				changed["graphicsQuality"] = 2
			case "missing interaction key":
				delete(changed, "interactionKey")
			case "null interaction key":
				changed["interactionKey"] = nil
			case "invalid interaction key":
				changed["interactionKey"] = "Key?"
			case "reserved interaction key":
				changed["interactionKey"] = "KeyW"
			case "missing save location":
				delete(changed, "saveLocation")
			case "null save location":
				changed["saveLocation"] = nil
			case "invalid save location":
				changed["saveLocation"] = "arbitrary-path"
			case "case alias":
				changed["Title"] = "alias"
			case "keep path":
				changed["iconPath"] = ""
			case "null path":
				changed["iconAction"], changed["iconPath"] = "import", nil
			case "import missing path":
				changed["iconAction"] = "import"
			case "reset extra":
				changed["type"], kind = "projectReleaseReset", "projectReleaseReset"
			case "reset null revision":
				changed = fields{"type": "projectReleaseReset", "ipc": packet["ipc"], "baseProjectRevision": nil, "releaseRequestId": "release_request"}
				kind = "projectReleaseReset"
			}
			raw := gameUITestJSON(t, changed)
			if name == "duplicate title" {
				raw = append([]byte(`{"title":"",`), raw[1:]...)
			}
			if name == "unpaired surrogate" {
				raw = bytes.Replace(raw, []byte(`"title":""`), []byte(`"title":"\ud800"`), 1)
			}
			if err := validateGameReleaseCommandPacket(raw, kind); err == nil {
				t.Fatal("invalid release packet accepted")
			}
		})
	}
	for _, duplicate := range []bool{false, true} {
		var output bytes.Buffer
		wire := newDesktopWriter(&output)
		d := &desktop{wire: wire}
		raw := valid
		if duplicate {
			raw = append([]byte(`{"releaseRequestId":"other",`), raw[1:]...)
		}
		d.commandNotice(raw, "fixture error")
		if err := wire.finish(time.Second); err != nil {
			t.Fatal(err)
		}
		var notice fields
		if err := json.Unmarshal(output.Bytes(), &notice); err != nil {
			t.Fatal(err)
		}
		if !duplicate && notice["releaseRequestId"] != "release_request" || duplicate && notice["releaseRequestId"] != nil {
			t.Fatal("ambiguous correlation acknowledged a draft", notice)
		}
	}
}

func TestGameReleaseCommitCancelsOldAIResponse(t *testing.T) {
	d := releaseDesktopFixture(t, 12)
	oldVersion := d.version
	updated := mustProjectView(t, d.project, d.project.ActiveLevelID)
	updated.Name = "stale generated scene"
	cancelled := false
	d.cancelEdit = func() { cancelled = true }
	if err := d.handle(releaseSetOp(d)); err != nil || !cancelled || d.cancelEdit != nil || d.version == oldVersion {
		t.Fatal("release commit did not invalidate prior work", err)
	}
	unchanged := desktopUISnapshot(t, d)
	d.finish(taskResult{kind: "plan", version: oldVersion, raw: gameUITestJSON(t, updated), message: "late AI", prompt: "stale"})
	unchanged()
}

// This exercises the actual desktop stream decoder/dispatcher and durable
// project storage. Initial mesh jobs use the existing isolated CPU TestMain
// route; the test never waits for GPU readiness or starts a native helper.
func TestGameReleaseRealDesktopPipeSaveReopenUndoAndStale(t *testing.T) {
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
				t.Fatal("desktop release response timed out")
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
	icon := gameUITestPNG(t, 256, 256)
	iconPath := filepath.Join(t.TempDir(), "출시 아이콘.png")
	if err := os.WriteFile(iconPath, icon, 0600); err != nil {
		t.Fatal(err)
	}
	apply := func(kind, id string, extras fields) map[string]json.RawMessage {
		t.Helper()
		command := fields{"type": kind, "baseProjectRevision": revision, "releaseRequestId": id}
		for k, v := range extras {
			command[k] = v
		}
		send(command)
		result := await(func(p map[string]json.RawMessage) bool {
			var receipt gameReleaseReceipt
			_ = json.Unmarshal(p["gameReleaseReceipt"], &receipt)
			return receipt.RequestID == id
		})
		var receipt gameReleaseReceipt
		_ = json.Unmarshal(result["gameReleaseReceipt"], &receipt)
		_ = json.Unmarshal(result["projectRevision"], &revision)
		if receipt.Type != kind || receipt.ProjectRevision != revision {
			t.Fatal("wrong saved receipt")
		}
		return result
	}
	state = apply("projectReleaseSet", "pipe_set", fields{"title": "배포용 이름", "versionString": "3.2.1", "build": 9, "windowPreset": 0, "windowMode": 0, "graphicsQuality": 0, "interactionKey": "Digit4", "saveLocation": gamerelease.SaveLocationPortable, "iconAction": "import", "iconPath": iconPath})
	if revision == firstRevision || bytes.Contains(state["gameRelease"], []byte(`"png"`)) || bytes.Contains(state["gameRelease"], []byte(iconPath)) {
		t.Fatal("bad release state")
	}
	loaded, err := a.readProject()
	if err != nil || loaded.Game == nil || loaded.Game.Release == nil || loaded.Game.Release.Title != "배포용 이름" || loaded.Game.Release.SaveLocation != gamerelease.SaveLocationPortable || loaded.Game.Version != 12 {
		t.Fatal("real pipe did not persist core+release", err)
	}
	before, err := os.ReadFile(filepath.Join(a.dir, "project.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, shape := range []bool{false, true} {
		command := fields{"type": "projectReleaseReset", "baseProjectRevision": firstRevision, "releaseRequestId": "pipe_rejected"}
		if shape {
			command["baseProjectRevision"], command["unexpected"] = revision, true
		}
		send(command)
		_ = await(func(p map[string]json.RawMessage) bool {
			return string(p["type"]) == `"notice"` && string(p["releaseRequestId"]) == `"pipe_rejected"`
		})
		after, err := os.ReadFile(filepath.Join(a.dir, "project.json"))
		if err != nil || !bytes.Equal(before, after) {
			t.Fatal("rejected pipe command changed storage", err)
		}
	}
	file := filepath.Join(t.TempDir(), "저장한 출시 설정.vibereal.json")
	send(fields{"type": "save", "path": file})
	_ = await(func(p map[string]json.RawMessage) bool {
		return string(p["type"]) == `"notice"` && strings.Contains(string(p["message"]), "프로젝트를 저장")
	})
	saved, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	opened, err := parseProject(saved)
	if err != nil || opened.Release == nil || opened.Release.Title != "배포용 이름" {
		t.Fatal("portable save lost metadata", err)
	}
	_ = apply("projectReleaseReset", "pipe_reset", nil)
	resetRevision := revision
	send(fields{"type": "undo"})
	state = await(func(p map[string]json.RawMessage) bool {
		return string(p["type"]) == `"state"` && string(p["projectRevision"]) != `"`+resetRevision+`"` && bytes.Contains(p["gameRelease"], []byte(`"configured":true`))
	})
	if state["gameReleaseReceipt"] != nil {
		t.Fatal("undo repeated an old release receipt")
	}
	send(fields{"type": "open", "path": file})
	_ = await(func(p map[string]json.RawMessage) bool {
		return string(p["type"]) == `"state"` && strings.Contains(string(p["message"]), "프로젝트를 열었습니다")
	})
	if original, err := os.ReadFile(iconPath); err != nil || !bytes.Equal(original, icon) {
		t.Fatal("source icon changed", err)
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
