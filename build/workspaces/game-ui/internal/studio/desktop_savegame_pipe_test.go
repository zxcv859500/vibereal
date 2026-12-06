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

	"vibereal.studio/editor/internal/gameidentity"
	"vibereal.studio/editor/internal/savegame"
)

// The real editor stream persists authoring identity and correlates commits.
// Initial mesh work is CPU-only; this test does not start playback or native UI.
func TestProjectSaveRealDesktopPipeSaveReopenUndoAndStale(t *testing.T) {
	setStudioTestUserConfigDir(t)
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
	state = apply("projectSaveSet", "pipe_enable", fields{"saveEnabled": true, "dataVersion": 1, "migrationsJSON": ""})
	if revision == firstRevision || !bytes.Contains(state["projectSave"], []byte(`"runtimeSupported":false`)) || string(state["playSupported"]) != "false" || string(state["nativeExportSupported"]) != "false" {
		t.Fatal("savegame state did not expose authoring-only support")
	}
	send(fields{"type": "savegameSlots", "saveRequestId": "pipe_slots"})
	slotsState := await(func(p map[string]json.RawMessage) bool {
		return string(p["type"]) == `"state"` && string(p["savegameSlotsRequestId"]) == `"pipe_slots"`
	})
	var slots []projectSaveSlotSummary
	if err := json.Unmarshal(slotsState["savegameSlots"], &slots); err != nil || len(slots) != 4 || slots[0].Slot != "manual-1" || slots[0].Status != "empty" || slots[3].Slot != "auto" || slotsState["savegameSlotsGameId"] == nil {
		t.Fatal("real desktop pipe did not return the four scoped slot summaries", string(slotsState["savegameSlots"]), err)
	}
	var saveState struct {
		GameID string `json:"gameId"`
	}
	if err := json.Unmarshal(state["projectSave"], &saveState); err != nil {
		t.Fatal("enabled project state omitted its game ID", err)
	}
	id, err := gameidentity.Parse(saveState.GameID)
	if err != nil {
		t.Fatal("enabled project state returned an invalid game ID", err)
	}
	store, err := savegame.OpenDefault(ctx, id, savegame.ScopeEditor)
	if err != nil {
		t.Fatal("could not seed the editor test slot", err)
	}
	metadata := savegame.Metadata{GameID: id, Slot: "manual-1", Label: "first", SavedAt: "2026-12-04T12:00:00Z", LevelID: "level_one", ContentHash: strings.Repeat("a", 64), DataVersion: 1, RuntimeVersion: 1}
	first, err := store.Save(ctx, "manual-1", "", metadata, []byte("first checkpoint"))
	if err != nil || !first.Committed {
		t.Fatal("could not seed first slot generation", err, first)
	}
	metadata.Label, metadata.SavedAt = "second", "2026-12-04T12:01:00Z"
	second, err := store.Save(ctx, "manual-1", first.State.Revision, metadata, []byte("second checkpoint"))
	if err != nil || !second.Committed || second.State.Previous == nil {
		t.Fatal("could not seed previous slot generation", err, second)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	send(fields{"type": "savegameSlots", "saveRequestId": "pipe_seeded_slots"})
	seededState := await(func(p map[string]json.RawMessage) bool {
		return string(p["type"]) == `"state"` && string(p["savegameSlotsRequestId"]) == `"pipe_seeded_slots"`
	})
	var seeded []projectSaveSlotSummary
	if err := json.Unmarshal(seededState["savegameSlots"], &seeded); err != nil || len(seeded) != 4 || seeded[0].Status != "valid" || seeded[0].PreviousRevision == "" {
		t.Fatal("seeded slot did not expose the displayed index and backup revisions", err, string(seededState["savegameSlots"]))
	}
	send(fields{"type": "savegameSlotRecover", "saveRequestId": "pipe_recover", "slot": "manual-1", "expectedRevision": seeded[0].Revision, "backupRevision": seeded[0].PreviousRevision})
	recoveredState := await(func(p map[string]json.RawMessage) bool {
		var receipt projectSaveSlotReceipt
		_ = json.Unmarshal(p["savegameSlotReceipt"], &receipt)
		return string(p["type"]) == `"state"` && receipt.RequestID == "pipe_recover"
	})
	var recoveredReceipt projectSaveSlotReceipt
	var recoveredSlots []projectSaveSlotSummary
	if err := json.Unmarshal(recoveredState["savegameSlotReceipt"], &recoveredReceipt); err != nil || !recoveredReceipt.Committed || recoveredReceipt.IndexRevision == "" {
		t.Fatal("real pipe did not return a committed recovery receipt", err, string(recoveredState["savegameSlotReceipt"]))
	}
	if err := json.Unmarshal(recoveredState["savegameSlots"], &recoveredSlots); err != nil || recoveredSlots[0].Current == nil || recoveredSlots[0].Current.Label != "first" {
		t.Fatal("real pipe did not publish the recovered previous generation", err, string(recoveredState["savegameSlots"]))
	}
	send(fields{"type": "savegameSlotDelete", "saveRequestId": "pipe_delete", "slot": "manual-1", "expectedRevision": recoveredReceipt.IndexRevision})
	deletedState := await(func(p map[string]json.RawMessage) bool {
		var receipt projectSaveSlotReceipt
		_ = json.Unmarshal(p["savegameSlotReceipt"], &receipt)
		return string(p["type"]) == `"state"` && receipt.RequestID == "pipe_delete"
	})
	var deletedReceipt projectSaveSlotReceipt
	var deletedSlots []projectSaveSlotSummary
	if err := json.Unmarshal(deletedState["savegameSlotReceipt"], &deletedReceipt); err != nil || !deletedReceipt.Committed {
		t.Fatal("real pipe did not return a committed deletion receipt", err)
	}
	if err := json.Unmarshal(deletedState["savegameSlots"], &deletedSlots); err != nil || deletedSlots[0].Status != "empty" || deletedSlots[0].Revision == "" {
		t.Fatal("real pipe did not publish the explicit deleted-slot tombstone", err, string(deletedState["savegameSlots"]))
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
	_ = apply("projectSaveSet", "pipe_disable", fields{"saveEnabled": false, "dataVersion": 1, "migrationsJSON": ""})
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
