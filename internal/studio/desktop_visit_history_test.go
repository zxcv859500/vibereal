package studioapp

import (
	"bytes"
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/dop251/goja"
	"vibereal.studio/editor/internal/enginewire"
)

type visitHistoryTestValue struct {
	Session, LevelID                      string
	InitialNextGeneration, NextGeneration uint64
	Complete                              bool
	OmittedFromGeneration                 *uint64
	Generations                           []struct {
		Generation      uint64
		Kind, ProgramID string
	}
}

func readVisitHistoryTest(t *testing.T, raw json.RawMessage) visitHistoryTestValue {
	t.Helper()
	var value visitHistoryTestValue
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	if !value.Complete || value.InitialNextGeneration != 1 || value.OmittedFromGeneration != nil || value.Generations == nil {
		t.Fatal("actual capture lost its complete original history", string(raw))
	}
	return value
}

func worldCheckpointSectionsTest(t *testing.T, raw string) map[string]string {
	t.Helper()
	const magic = "VIBE-WORLD-CHECKPOINT/1\n"
	names := []string{"metadata", "identity", "simulation", "physics", "behavior", "ui"}
	if !strings.HasPrefix(raw, magic) {
		t.Fatal("world checkpoint magic", raw[:min(len(raw), len(magic))])
	}
	sections, at := make(map[string]string, len(names)), len(magic)
	for _, name := range names {
		colon := strings.IndexByte(raw[at:], ':')
		if colon < 1 {
			t.Fatal("checkpoint section length", name)
		}
		colon += at
		length, err := strconv.Atoi(raw[at:colon])
		if err != nil || length < 0 {
			t.Fatal("checkpoint section length value", name, err)
		}
		start, end := colon+1, colon+1+length
		if end >= len(raw) || raw[end] != '\n' {
			t.Fatal("checkpoint section terminator", name)
		}
		sections[name], at = raw[start:end], end+1
	}
	if at != len(raw) {
		t.Fatal("trailing checkpoint bytes")
	}
	return sections
}

func decodeWorldCheckpointSectionTest(t *testing.T, raw string) map[string]any {
	t.Helper()
	vm := goja.New()
	codec, err := os.ReadFile("../../web/runtime/checkpoint_codec.js")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := vm.RunScript("runtime/checkpoint_codec.js", string(codec)); err != nil {
		t.Fatal(err)
	}
	value, err := vm.RunString("VibeCheckpointCodec.decode(" + strconv.Quote(raw) + ")")
	if err != nil {
		t.Fatal(err)
	}
	decoded, ok := value.Export().(map[string]any)
	if !ok {
		t.Fatalf("checkpoint section was not an encoded object: %T", value.Export())
	}
	return decoded
}

func captureVisitHistoryTest(t *testing.T, d *desktop, frame map[string]json.RawMessage) (json.RawMessage, visitHistoryTestValue) {
	t.Helper()
	return captureVisitHistoryWithinTest(t, d, frame, 5*time.Second)
}

func captureVisitHistoryWithinTest(t *testing.T, d *desktop, frame map[string]json.RawMessage, limit time.Duration) (json.RawMessage, visitHistoryTestValue) {
	t.Helper()
	var registry enginewire.ActorRegistrySnapshot
	if err := json.Unmarshal(frame["registry"], &registry); err != nil {
		t.Fatal(err)
	}
	v := d.runtimeVisit
	expected := enginewire.CaptureBoundary{VisitEpoch: v.epoch, ResourceRevision: v.revision, Session: registry.Session, LevelID: registry.LevelID, Revision: registry.Revision, NextGeneration: registry.NextGeneration}
	v.lastBoundary = &expected
	ctx, cancel := context.WithTimeout(t.Context(), limit)
	defer cancel()
	result, err := d.app.hostEngine.Capture(ctx, d.run, "visit-history-v1", expected)
	if err != nil || result.Status != "ok" || result.Payload == nil {
		t.Fatal("actual child capture", result, err)
	}
	return result.Payload.History, readVisitHistoryTest(t, result.Payload.History)
}

func visitHistoryJourneyProject(t *testing.T) GameProject {
	t.Helper()
	p := authoringProject()
	a := p.Levels[0].Scene.Logic
	a.Variables = []LogicVariable{
		{ID: "phase", Name: "phase", Scope: "game", Type: "number", Initial: json.RawMessage(`0`)},
		{ID: "held", Name: "held", Scope: "level", Type: "actor", Initial: json.RawMessage(`null`)},
		{ID: "next", Name: "next", Scope: "level", Type: "actor", Initial: json.RawMessage(`null`)},
	}
	first := authoringRule("first", LogicAction{Type: "spawn", PrefabID: "enemy", Bindings: authoringBindings(), Result: "level:held"}, LogicAction{Type: "destroy", Target: json.RawMessage(`{"kind":"variable","variable":"level:held"}`)})
	first.Once = true
	timer := func(id string, phase string, actions ...LogicAction) LogicRule {
		r := authoringRule(id, actions...)
		r.Event = LogicEvent{Type: "timer", Seconds: .1}
		r.Conditions = []LogicCondition{{Variable: "game:phase", Op: "eq", Value: json.RawMessage(phase)}}
		return r
	}
	a.Rules = []LogicRule{first, timer("leave", "0", LogicAction{Type: "set", Variable: "game:phase", Value: json.RawMessage(`1`)}, LogicAction{Type: "portal", LevelID: "b"}), timer("returned", "1", LogicAction{Type: "spawn", PrefabID: "enemy", Bindings: authoringBindings(), Result: "level:next"}, LogicAction{Type: "set", Variable: "game:phase", Value: json.RawMessage(`2`)})}
	b := sample()
	b.Version = 12
	b.Rules = &Rules{Mode: "custom", Seconds: 60}
	b.Logic = emptyRuntimeLogic()
	b.Logic.Rules = []LogicRule{authoringRule("back", LogicAction{Type: "portal", LevelID: "a"})}
	p.Levels = append(p.Levels, Level{ID: "b", Scene: b})
	return p
}

func TestVisitHistoryRealHostRoundTripAndNextGeneration(t *testing.T) {
	p := visitHistoryJourneyProject(t)
	d := authoringRuntimeDesktop(t, p)
	before := bytes.Clone(d.document)
	if err := d.startPlay("a"); err != nil {
		t.Fatal(err)
	}
	frame := authoringWaitFrameBudget(t, d, 3*time.Minute, 45*time.Second, true, func(frame map[string]json.RawMessage) bool {
		return d.playLevel == "a" && string(frameLogicValues(t, frame)["game:phase"]) == "2"
	})
	// Both authored portals happen before 0.25 simulation seconds. The rapid
	// count therefore proves exactly two commits without assuming that slow
	// instrumented CPU preparation fits the separate ten-second wall-clock window.
	if d.transitions.rapid != 2 || len(d.transitions.times) < 1 || len(d.transitions.times) > 2 {
		t.Fatal("portal transition budget was not charged exactly once per visit", d.transitions.rapid, len(d.transitions.times))
	}
	a := readVisitHistoryTest(t, d.visitHistories["a"].history)
	b := readVisitHistoryTest(t, d.visitHistories["b"].history)
	if a.NextGeneration != 2 || len(a.Generations) != 1 || a.Generations[0].Generation != 1 || b.NextGeneration != 1 || len(b.Generations) != 0 {
		t.Fatal("portal companions lost actual generation allocations", a, b)
	}
	// This post-return capture waits for a live physics tick under -race. The
	// production portal capture remains frozen and keeps its two-second limit.
	raw, current := captureVisitHistoryWithinTest(t, d, frame, 30*time.Second)
	if current.NextGeneration != 3 || len(current.Generations) != 2 || current.Generations[0].Generation != 1 || current.Generations[1].Generation != 2 {
		t.Fatal("return initialized an unknown prefix or reused a generation", current)
	}
	values := frameLogicValues(t, frame)
	dead, err := enginewire.ParseActorRef(values["level:held"])
	if err != nil || dead == nil || dead.Generation != 1 {
		t.Fatal("deleted reference identity", dead, err)
	}
	live, err := enginewire.ParseActorRef(values["level:next"])
	if err != nil || live == nil || live.Generation != 2 {
		t.Fatal("next allocation identity", live, err)
	}
	assertCapturedVisitIdentityTest(t, p, d, frame, raw, *dead, *live)
	if d.runtimeVisit.checkpointBasis == nil {
		t.Fatal("active runtime did not receive source/catalog hashes")
	}
	identityLevels, err := d.checkpointIdentityLevels("a")
	if err != nil {
		t.Fatal("visited identity collection", err)
	}
	var visited []struct {
		LevelID string `json:"levelId"`
	}
	if json.Unmarshal(identityLevels, &visited) != nil || len(visited) != 1 || visited[0].LevelID != "b" {
		t.Fatal("visited identity list", string(identityLevels))
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	result, err := d.captureActiveWorldCheckpoint(ctx)
	cancel()
	if err != nil || result.Status != "ok" || result.Purpose != enginewire.WorldCheckpointPurpose || result.Payload == nil || !bytes.HasPrefix([]byte(result.Payload.Checkpoint), []byte("VIBE-WORLD-CHECKPOINT/1\n")) {
		t.Fatal("actual active-world child/host capture", result.Status, result.Code, err)
	}
	sections := worldCheckpointSectionsTest(t, result.Payload.Checkpoint)
	metadata := decodeWorldCheckpointSectionTest(t, sections["metadata"])
	identity := decodeWorldCheckpointSectionTest(t, sections["identity"])
	levels, ok := identity["levels"].([]any)
	if !ok || metadata["contentHash"] != d.runtimeVisit.checkpointBasis.ContentHash || metadata["catalogHash"] != d.runtimeVisit.checkpointBasis.CatalogHash || metadata["levelId"] != "a" ||
		len(levels) != 2 || levels[0].(map[string]any)["levelId"] != "a" || levels[1].(map[string]any)["levelId"] != "b" {
		t.Fatal("active/visited checkpoint identity was not carried through IPC", metadata, identity)
	}
	visits, histories, err := restoreSavegameVisitSidecars([]byte(result.Payload.Checkpoint), "resumed_session")
	if err != nil || len(visits) != 1 || len(histories) != 1 || histories["b"].catalogHash != d.visitHistories["b"].catalogHash {
		t.Fatal("saved visited-level sidecars were not rebound for a fresh session", visits, histories, err)
	}
	var resumedVisit struct {
		Lifecycle struct {
			Registry enginewire.ActorRegistrySnapshot `json:"registry"`
		} `json:"lifecycle"`
	}
	var resumedHistory struct {
		Session string `json:"session"`
		LevelID string `json:"levelId"`
	}
	if json.Unmarshal(visits["b"], &resumedVisit) != nil || json.Unmarshal(histories["b"].history, &resumedHistory) != nil ||
		resumedVisit.Lifecycle.Registry.Session != "resumed_session" || resumedVisit.Lifecycle.Registry.LevelID != "b" ||
		resumedHistory.Session != "resumed_session" || resumedHistory.LevelID != "b" {
		t.Fatal("restored visit and generation ledger did not share the new session", resumedVisit, resumedHistory)
	}
	if bytes.Contains(frame["registry"], []byte("generationHistory")) || bytes.Contains(d.visits["a"], []byte("generationHistory")) {
		t.Fatal("private history leaked into display/ordinary visit")
	}
	assertCapturedWorldCheckpointFreshGojaTest(t, p, result.Payload.Checkpoint)
	after, _ := d.project.portable()
	if !bytes.Equal(before, after) {
		t.Fatal("play changed original project")
	}
	d.stop()
	if d.pendingPortal != nil || len(d.visitHistories) != 0 {
		t.Fatal("stop retained old history")
	}
}

// Compile the original basis and feed the real hosted A/B captures to the
// existing identity consumer. This is still a visit-history check, not a full
// behavior/physics checkpoint or an app-restart restore.
func assertCapturedVisitIdentityTest(t *testing.T, p GameProject, d *desktop, frame map[string]json.RawMessage, history json.RawMessage, dead, live enginewire.ActorRef) {
	t.Helper()
	raw := contentProjectBytes(t, p)
	identities := []savegameIdentityLevelInput{}
	levels := []fields{}
	contentHash := ""
	for _, id := range []string{"a", "b"} {
		basis, err := compileSavegameBasisInputs(raw, id)
		if err != nil {
			t.Fatal(err)
		}
		contentHash = basis.Identity.ContentHash
		identities = append(identities, basis.Identity.Levels[0])
		registry := frame["registry"]
		h := history
		if id == "b" {
			var visit struct {
				Lifecycle struct{ Registry json.RawMessage }
			}
			if err := json.Unmarshal(d.visits[id], &visit); err != nil {
				t.Fatal(err)
			}
			registry = visit.Lifecycle.Registry
			h = d.visitHistories[id].history
		}
		levels = append(levels, fields{"levelId": id, "catalogHash": basis.Identity.Levels[0].CatalogHash, "registry": registry, "history": h})
	}
	vm := gameUICompileVM(t)
	helper, err := fs.ReadFile(d.app.files, "runtime/checkpoint_identity.js")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = vm.RunScript("runtime/checkpoint_identity.js", string(helper)); err != nil {
		t.Fatal(err)
	}
	input := gameUITestJSON(t, fields{"basis": fields{"contentHash": contentHash, "levels": identities}, "capture": fields{"version": 1, "contentHash": contentHash, "levels": levels}, "dead": dead, "live": live})
	vm.Set("visitCaptureJSON", string(input))
	if _, err = vm.RunString(`(()=>{const d=JSON.parse(visitCaptureJSON),a=VibeCheckpointIdentity,c=a.prepareCaptured(a.createBasis(d.basis),d.capture,'after_visit');if(c.classifyReference(d.dead)!=='dead'||c.classifyReference(d.live)!=='live'||c.remapReference(d.dead).session!=='after_visit')throw Error('actual portal histories do not prove deleted/live generations');})()`); err != nil {
		t.Fatal(err)
	}
}

func TestVisitHistoryRealUIHostACKRoundTripAndNextGeneration(t *testing.T) {
	p := authoringProject()
	p.Version = 13
	p.UI = cloneGameUI(uiCompileProject(t).UI)
	a := p.Levels[0].Scene.Logic
	a.Variables = []LogicVariable{{ID: "coins", Name: "coins", Scope: "game", Type: "number", Initial: json.RawMessage(`0`)}, {ID: "held", Name: "held", Scope: "level", Type: "actor", Initial: json.RawMessage(`null`)}, {ID: "next", Name: "next", Scope: "level", Type: "actor", Initial: json.RawMessage(`null`)}}
	a.Rules = []LogicRule{authoringRule("started", LogicAction{Type: "add", Variable: "game:coins", Value: json.RawMessage(`1`)})}
	b := clonePrefabScene(p.Levels[0].Scene)
	b.Logic = emptyRuntimeLogic()
	b.Logic.Variables = []LogicVariable{a.Variables[0]}
	p.Levels = append(p.Levels, Level{ID: "b", Scene: b})
	title := &p.UI.Screens[0]
	title.Levels = []string{"a"}
	uiActionButton(t, title).OnClick = &GameUIOnClick{Kind: "actions", Actions: []LogicAction{{Type: "spawn", PrefabID: "enemy", Bindings: authoringBindings(), Result: "level:held"}, {Type: "destroy", Target: json.RawMessage(`{"kind":"variable","variable":"level:held"}`)}, {Type: "add", Variable: "game:coins", Value: json.RawMessage(`10`)}, {Type: "portal", LevelID: "b"}}}
	var back, again GameUIScreen
	if err := json.Unmarshal(gameUITestJSON(t, title), &back); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(gameUITestJSON(t, title), &again); err != nil {
		t.Fatal(err)
	}
	back.ID, back.Role, back.Modal, back.Levels = "return", "hud", false, []string{"b"}
	uiActionButton(t, &back).OnClick.Actions = []LogicAction{{Type: "portal", LevelID: "a"}}
	again.ID, again.Role, again.Modal, again.Levels = "again", "hud", false, []string{"a"}
	uiActionButton(t, &again).OnClick.Actions = []LogicAction{{Type: "spawn", PrefabID: "enemy", Bindings: authoringBindings(), Result: "level:next"}}
	p.UI.Screens = append(p.UI.Screens, back, again)
	d := authoringRuntimeDesktop(t, p)
	d.logicalSession, d.playOrigin = "history-ui", "a"
	if err := d.enterLevel("a", nil); err != nil {
		t.Fatal(err)
	}
	first := runtimeUIFrame(t, d, "title", 0, 1)
	runtimeUISend(t, d, runtimeUIActivate(t, first, 1, "title"))
	runtimeUIAck(t, d, 1, "transition")
	if d.playLevel != "a" {
		t.Fatal("history capture retired portal before ACK")
	}
	second := runtimeUIFrame(t, d, "playing", 0, 1)
	if d.playLevel != "b" || string(frameLogicValues(t, second)["game:coins"]) != "10" {
		t.Fatal("title capture replayed world start or lost globals")
	}
	runtimeUISend(t, d, runtimeUIActivate(t, second, 1, "return"))
	runtimeUIAck(t, d, 1, "transition")
	if d.playLevel != "b" {
		t.Fatal("return retired portal before ACK")
	}
	returned := runtimeUIFrame(t, d, "playing", 0, 1)
	if d.playLevel != "a" || string(frameLogicValues(t, returned)["game:coins"]) != "11" {
		t.Fatal("existing deferred first start/reward semantics changed")
	}
	readVisitHistoryTest(t, d.visitHistories["a"].history)
	readVisitHistoryTest(t, d.visitHistories["b"].history)
	runtimeUISend(t, d, runtimeUIActivate(t, returned, 1, "again"))
	runtimeUIAck(t, d, 1, "applied")
	final := runtimeUIFrame(t, d, "playing", 1, 1)
	// Finish the live physics tick through the real FIFO/ACK path before the
	// history assertion. The short capture deadline measures a stable boundary,
	// not the cost of instrumented physics under -race.
	runtimeUISend(t, d, runtimeUICommandFor(t, final, 2, "pause"))
	runtimeUIAck(t, d, 2, "applied")
	paused := runtimeUIFrame(t, d, "paused", 2, 1)
	if !bytes.Equal(final["registry"], paused["registry"]) {
		t.Fatal("pausing changed the completed UI generation boundary")
	}
	_, current := captureVisitHistoryTest(t, d, paused)
	if current.NextGeneration != 3 || len(current.Generations) != 2 || current.Generations[0].Generation != 1 || current.Generations[1].Generation != 2 {
		t.Fatal("UI revisit lost or reused a deleted generation", current)
	}
	values := frameLogicValues(t, final)
	dead, _ := enginewire.ParseActorRef(values["level:held"])
	live, _ := enginewire.ParseActorRef(values["level:next"])
	if dead == nil || live == nil || dead.Generation != 1 || live.Generation != 2 {
		t.Fatal("UI actor provenance changed", dead, live)
	}
}

func TestVisitHistoryRetentionReplacementAndStaleCancellation(t *testing.T) {
	d := desktop{visitHistories: map[string]desktopVisitHistory{"a": {history: make([]byte, visitHistoryTotalBytes), witnesses: visitHistoryTotalWitnesses, rawNodes: visitHistoryTotalRawNodes}}}
	replacement := desktopVisitHistory{history: json.RawMessage(`{}`), witnesses: 1, rawNodes: 1}
	if result := d.retainVisitHistory("a", replacement); result.unavailable != "" || len(result.history) != 2 {
		t.Fatal("replacement charged retired history")
	}
	if result := d.retainVisitHistory("b", replacement); result.unavailable != "history-retention-budget" || len(result.history) != 0 {
		t.Fatal("aggregate overflow retained a false complete history")
	}
	called := false
	d.pendingPortal = &desktopPortalCapture{cancel: func() { called = true }}
	pending := d.pendingPortal
	d.run = "pending"
	d.beginPortalCapture(taskResult{run: "pending", portal: &Portal{LevelID: "b"}})
	if d.pendingPortal != pending || d.transitions.rapid != 0 || len(d.transitions.times) != 0 {
		t.Fatal("duplicate portal charged a transition or replaced its capture")
	}
	d.run = ""
	d.endRun()
	if !called || d.pendingPortal != nil {
		t.Fatal("run retirement did not cancel pending capture")
	}
	d.finishPortalCapture(taskResult{kind: "portalCapture", portalCapture: &desktopPortalCapture{}})
	if len(d.visitHistories) != 1 {
		t.Fatal("stale result altered retained visits")
	}
}

func TestVisitHistoryObservedFatalWinsOverQueuedFallback(t *testing.T) {
	d := authoringRuntimeDesktop(t, authoringProject())
	if err := d.startPlay("a"); err != nil {
		t.Fatal(err)
	}
	authoringWaitFrame(t, d, func(map[string]json.RawMessage) bool { return true })
	run := d.run
	ctx, cancel := context.WithCancel(d.ctx)
	_ = ctx
	pending := &desktopPortalCapture{run: run, levelID: d.playLevel, session: d.logicalSession, portal: Portal{LevelID: "b"}, cancel: cancel}
	d.pendingPortal = pending
	// The session has already recorded termination, while an earlier timeout
	// completion is still waiting in the desktop owner queue.
	d.app.hostEngine.Stop(run)
	d.finishPortalCapture(taskResult{kind: "portalCapture", run: run, portalCapture: pending, err: context.DeadlineExceeded})
	if d.run != "" || d.wantPlay || d.playLevel != "" || d.pendingPortal != nil || len(d.visits) != 0 || len(d.visitHistories) != 0 {
		t.Fatal("queued fallback masked an observed terminal engine")
	}
}
