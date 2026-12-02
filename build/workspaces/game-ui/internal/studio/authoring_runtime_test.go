package studioapp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"vibereal.studio/editor/internal/enginehost"
	"vibereal.studio/editor/internal/enginewire"
)

func authoringRuntimeDesktop(t *testing.T, p GameProject) *desktop {
	t.Helper()
	if err := p.validate(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	config := playbackEngineConfig()
	config.StartupTimeout, config.FrameTimeout, config.MaxSessions = 20*time.Second, 10*time.Second, 4
	app := &studio{game: &p, gameBackend: "auto", dir: t.TempDir(), files: os.DirFS("../../web"), jobSlots: make(chan struct{}, 4), hostEngine: enginehost.New(config)}
	wire := newDesktopWriter(io.Discard)
	d := &desktop{ctx: ctx, app: app, wire: wire, project: p, projectRevision: "test", results: make(chan taskResult, 32), geometry: &meshResult{}, visits: map[string]json.RawMessage{}}
	d.document, _ = p.portable()
	d.scene, _ = json.Marshal(mustProjectView(t, p, p.ActiveLevelID))
	t.Cleanup(func() { cancel(); d.endRun(); app.hostEngine.Close(); app.closeJobs(); _ = wire.finish(time.Second) })
	return d
}

func authoringWaitFrame(t *testing.T, d *desktop, accept func(map[string]json.RawMessage) bool) map[string]json.RawMessage {
	t.Helper()
	return authoringWaitFrameBudget(t, d, 40*time.Second, 40*time.Second, false, accept)
}

// A multi-visit journey starts several independently bounded CPU child/jobs.
// Race instrumentation makes each launch slower; it must not consume the whole
// journey's allowance while still making progress. Product timeouts stay intact.
func authoringWaitFrameBudget(t *testing.T, d *desktop, journey, idle time.Duration, trace bool, accept func(map[string]json.RawMessage) bool) map[string]json.RawMessage {
	t.Helper()
	logf := func(string, ...any) {}
	if trace {
		logf = t.Logf
	}
	frame, err := waitAuthoringFrame(d, journey, idle, logf, accept)
	if err != nil {
		t.Fatal(err)
	}
	return frame
}

func waitAuthoringFrame(d *desktop, journey, idle time.Duration, logf func(string, ...any), accept func(map[string]json.RawMessage) bool) (map[string]json.RawMessage, error) {
	started := time.Now()
	deadline := time.NewTimer(journey)
	stalled := time.NewTimer(idle)
	defer deadline.Stop()
	defer stalled.Stop()
	frames, lastPlayTime := 0, "none"
	logProgress := func(event string) {
		epoch, revision, awaitingACK := "", uint64(0), false
		if v := d.runtimeVisit; v != nil {
			epoch, revision, awaitingACK = v.epoch, v.revision, !v.ackDeadline.IsZero()
		}
		logf("journey +%s %s level=%s run=%s want=%v geometry=%v epoch=%s revision=%d awaitingACK=%v frames=%d playTime=%s", time.Since(started).Round(time.Millisecond), event, d.playLevel, d.run, d.wantPlay, d.geometry != nil, epoch, revision, awaitingACK, frames, lastPlayTime)
	}
	logProgress("begin")
	frameRun := ""
	for {
		select {
		case <-d.ctx.Done():
			return nil, d.ctx.Err()
		case <-deadline.C:
			logProgress("total deadline")
			return nil, fmt.Errorf("runtime journey exceeded %s (level=%s run=%s want=%v frames=%d playTime=%s)", journey, d.playLevel, d.run, d.wantPlay, frames, lastPlayTime)
		case <-stalled.C:
			logProgress("no-progress deadline")
			return nil, fmt.Errorf("runtime made no observable progress for %s (level=%s run=%s want=%v frames=%d playTime=%s)", idle, d.playLevel, d.run, d.wantPlay, frames, lastPlayTime)
		case result := <-d.results:
			if result.err != nil {
				return nil, fmt.Errorf("%s: %w", result.kind, result.err)
			}
			if result.kind == "exit" && result.run == d.run {
				return nil, fmt.Errorf("actual engine child stopped: %s", result.message)
			}
			logProgress("received " + result.kind)
			d.finish(result)
			stalled.Reset(idle)
			logProgress("finished " + result.kind)
			if result.kind == "runtimeMesh" && d.runtimeVisit != nil && !d.runtimeVisit.ackDeadline.IsZero() {
				v := d.runtimeVisit
				logProgress("sending simulated prepared ACK")
				if err := d.runtimePrepared(desktopInput{VisitEpoch: v.epoch, ResourceRevision: v.revision, OK: true}); err != nil {
					return nil, err
				}
				logProgress("accepted simulated prepared ACK")
				stalled.Reset(idle)
			}
			if d.run == "" && !d.wantPlay {
				return nil, fmt.Errorf("host stopped before a valid frame: %s", result.kind)
			}
		case result := <-d.frames:
			if result.run != d.run {
				continue
			}
			packet, err := enginewire.ParsePacket(result.raw)
			if err != nil {
				return nil, err
			}
			if packet.Type != "frame" {
				return nil, fmt.Errorf("expected host frame: %s", result.raw)
			}
			var frame map[string]json.RawMessage
			if json.Unmarshal(packet.Frame, &frame) != nil {
				return nil, fmt.Errorf("invalid host frame")
			}
			frames++
			lastPlayTime = string(frame["playTime"])
			stalled.Reset(idle)
			if frameRun != d.run {
				frameRun = d.run
				logProgress("first frame")
			}
			if accept(frame) {
				logProgress("accepted final assertion frame")
				return frame, nil
			}
		}
	}
}

func frameLogicValues(t *testing.T, frame map[string]json.RawMessage) map[string]json.RawMessage {
	t.Helper()
	var logic struct{ Variables map[string]json.RawMessage }
	if err := json.Unmarshal(frame["logic"], &logic); err != nil {
		t.Fatal(err)
	}
	return logic.Variables
}

func TestAuthoringFrameWaitRejectsStaleFramesAndBoundsNoProgress(t *testing.T) {
	packet := gameUITestJSON(t, enginewire.Packet{Version: enginewire.Version, Type: "frame", Seq: 1, Frame: json.RawMessage(`{"playTime":0,"marker":"current"}`)})
	t.Run("current-run-only", func(t *testing.T) {
		frames := make(chan taskResult, 2)
		frames <- taskResult{run: "obsolete", raw: []byte(`not a packet`)}
		frames <- taskResult{run: "current", raw: packet}
		d := &desktop{ctx: t.Context(), run: "current", frames: frames}
		calls := 0
		frame, err := waitAuthoringFrame(d, time.Second, time.Second, t.Logf, func(map[string]json.RawMessage) bool { calls++; return true })
		if err != nil || calls != 1 || string(frame["marker"]) != `"current"` {
			t.Fatal("readiness accepted a stale frame or discarded the first current frame", frame, calls, err)
		}
	})
	t.Run("no-progress", func(t *testing.T) {
		d := &desktop{ctx: t.Context(), run: "current"}
		_, err := waitAuthoringFrame(d, time.Second, 20*time.Millisecond, t.Logf, func(map[string]json.RawMessage) bool { t.Fatal("no frame should be accepted"); return true })
		if err == nil || !strings.Contains(err.Error(), "no observable progress") {
			t.Fatal("stalled frame wait did not fail", err)
		}
	})
	t.Run("invalid-current-frame", func(t *testing.T) {
		frames := make(chan taskResult, 1)
		frames <- taskResult{run: "current", raw: []byte(`not a packet`)}
		d := &desktop{ctx: t.Context(), run: "current", frames: frames}
		if _, err := waitAuthoringFrame(d, time.Second, time.Second, t.Logf, func(map[string]json.RawMessage) bool { t.Fatal("invalid frame accepted"); return true }); err == nil {
			t.Fatal("invalid current frame did not fail")
		}
	})
}

func TestAuthoringRuntimeRealHostGameActorRoundTrip(t *testing.T) {
	p := authoringProject()
	a := &p.Levels[0].Scene
	a.Logic.Variables = []LogicVariable{
		{ID: "tracked", Name: "전역 대상", Scope: "game", Type: "actor", Initial: json.RawMessage(`null`)},
		{ID: "phase", Name: "진행", Scope: "game", Type: "number", Initial: json.RawMessage(`0`)},
		{ID: "other", Name: "다른 인스턴스", Scope: "level", Type: "actor", Initial: json.RawMessage(`null`)},
		{ID: "nullable", Name: "없음 반환", Scope: "level", Type: "actor", Initial: json.RawMessage(`null`)},
		{ID: "alive", Name: "왕복 생존", Scope: "level", Type: "boolean", Initial: json.RawMessage(`false`)},
		{ID: "dead", Name: "삭제 후 왕복", Scope: "level", Type: "boolean", Initial: json.RawMessage(`false`)},
		{ID: "score", Name: "외부 변수", Scope: "level", Type: "number", Initial: json.RawMessage(`0`)},
		{ID: "received", Name: "외부 신호", Scope: "level", Type: "number", Initial: json.RawMessage(`0`)},
	}
	p.Prefabs[0].Inputs.Variables = []PrefabVariableInput{{ID: "score", Name: "점수", Type: "number"}}
	p.Prefabs[0].Inputs.Signals = []PrefabSignalInput{{ID: "ping", Name: "시작 알림", Type: "none"}}
	p.Prefabs[0].Logic.Rules[0].Actions = append(p.Prefabs[0].Logic.Rules[0].Actions, LogicAction{Type: "add", Variable: "binding:score", Value: json.RawMessage(`1`)}, LogicAction{Type: "emit", Name: "binding:ping"})
	p.Assets = []Asset{{ID: "spawnOnly", Name: "생성 전용 모델", Model: triangleAsset()}}
	p.Prefabs[0].Objects[0].AssetID = "spawnOnly"
	p.Prefabs[0].Objects[0].Components.Render.Shape = "model"
	bindings := func() *SpawnBindings {
		b := authoringBindings()
		b.Variables["score"] = "level:score"
		b.Signals["ping"] = "channel"
		return b
	}
	p.ProjectFunctions = []LogicFunction{{ID: "empty", Name: "없음 반환", Parameters: []LogicParameter{}, Locals: []LogicLocal{}, ReturnType: "actor", Actions: []LogicAction{{Type: "return", Value: json.RawMessage(`null`)}}}}
	start := authoringRule("initial", LogicAction{Type: "call", Scope: "project", Function: "empty", Arguments: []LogicArgument{}, Result: "level:nullable"}, LogicAction{Type: "spawn", PrefabID: "enemy", Bindings: bindings(), Result: "game:tracked"}, LogicAction{Type: "spawn", PrefabID: "enemy", Bindings: bindings(), Result: "level:other"})
	start.Once = true
	timer := func(id string, phase int, actions ...LogicAction) LogicRule {
		r := authoringRule(id, actions...)
		r.Event = LogicEvent{Type: "timer", Seconds: .1}
		r.Conditions = []LogicCondition{{Variable: "game:phase", Op: "eq", Value: json.RawMessage(string(rune('0' + phase)))}}
		return r
	}
	a.Logic.Rules = []LogicRule{start,
		timer("leaveAlive", 0, LogicAction{Type: "set", Variable: "game:phase", Value: json.RawMessage(`1`)}, LogicAction{Type: "portal", LevelID: "b"}),
		timer("returnedAlive", 1, LogicAction{Type: "set", Variable: "level:alive", Value: json.RawMessage(`{"kind":"property","property":"actor.exists","target":{"kind":"variable","variable":"game:tracked"}}`)}, LogicAction{Type: "set", Variable: "game:phase", Value: json.RawMessage(`2`)}),
		timer("leaveDead", 2, LogicAction{Type: "destroy", Target: json.RawMessage(`{"kind":"variable","variable":"game:tracked"}`)}, LogicAction{Type: "set", Variable: "game:phase", Value: json.RawMessage(`3`)}, LogicAction{Type: "portal", LevelID: "b"}),
		timer("returnedDead", 3, LogicAction{Type: "set", Variable: "level:dead", Value: json.RawMessage(`{"kind":"operation","op":"not","args":[{"kind":"property","property":"actor.exists","target":{"kind":"variable","variable":"game:tracked"}}]}`)}, LogicAction{Type: "set", Variable: "game:phase", Value: json.RawMessage(`4`)}),
	}
	signal := authoringRule("received", LogicAction{Type: "add", Variable: "level:received", Value: json.RawMessage(`1`)})
	signal.Event = LogicEvent{Type: "signal", Name: "channel"}
	a.Logic.Rules = append(a.Logic.Rules, signal)
	b := sample()
	b.Version = 12
	b.Rules = &Rules{Mode: "custom", Seconds: 60}
	b.Logic = emptyRuntimeLogic()
	b.Logic.Rules = []LogicRule{authoringRule("back", LogicAction{Type: "portal", LevelID: "a"})}
	p.Levels = append(p.Levels, Level{ID: "b", Scene: b})
	d := authoringRuntimeDesktop(t, p)
	before := bytes.Clone(d.document)
	if err := d.startPlay("a"); err != nil {
		t.Fatal(err)
	}
	final := authoringWaitFrameBudget(t, d, 3*time.Minute, 45*time.Second, true, func(frame map[string]json.RawMessage) bool {
		return d.playLevel == "a" && string(frameLogicValues(t, frame)["game:phase"]) == "4"
	})
	values := frameLogicValues(t, final)
	for _, key := range []string{"level:alive", "level:dead"} {
		if string(values[key]) != "true" {
			t.Fatal("actor state lost across undeclared level", key, string(values[key]))
		}
	}
	if string(values["level:score"]) != "2" || string(values["level:received"]) != "2" || string(values["level:nullable"]) != "null" {
		t.Fatal("private start/aliases/shared nullable return changed", values)
	}
	ref, err := enginewire.ParseActorRef(values["game:tracked"])
	if err != nil || ref == nil || ref.Generation != 1 || ref.Session != d.logicalSession {
		t.Fatal("dead actor identity lost", ref, err)
	}
	other, err := enginewire.ParseActorRef(values["level:other"])
	if err != nil || other == nil || other.Generation != 2 {
		t.Fatal("second instance identity", other, err)
	}
	var logic struct {
		Instances []struct {
			Root      enginewire.ActorRef
			Variables map[string]json.RawMessage
			Started   bool
		}
	}
	_ = json.Unmarshal(final["logic"], &logic)
	if len(logic.Instances) != 1 || logic.Instances[0].Root.Generation != 2 || !logic.Instances[0].Started || string(logic.Instances[0].Variables["level:health"]) != "9" {
		t.Fatal("private state leaked or restarted", string(final["logic"]))
	}
	if len(d.visits["b"]) == 0 || len(d.gameState) == 0 {
		t.Fatal("host did not preserve visit/global state")
	}
	var bVisit struct {
		Logic struct{ Variables map[string]json.RawMessage }
	}
	_ = json.Unmarshal(d.visits["b"], &bVisit)
	if len(bVisit.Logic.Variables) != 0 {
		t.Fatal("undeclared level consumed global variables", bVisit)
	}
	oldSession := d.logicalSession
	if err := d.startPlay("a"); err != nil {
		t.Fatal(err)
	}
	if d.logicalSession == oldSession || len(d.gameState) != 0 || len(d.visits) != 0 {
		t.Fatal("restart retained execution state")
	}
	fresh := authoringWaitFrameBudget(t, d, 3*time.Minute, 45*time.Second, true, func(frame map[string]json.RawMessage) bool {
		v := frameLogicValues(t, frame)
		r, _ := enginewire.ParseActorRef(v["game:tracked"])
		return d.playLevel == "a" && r != nil && r.Session != oldSession
	})
	if bytes.Equal(frameLogicValues(t, fresh)["game:tracked"], values["game:tracked"]) {
		t.Fatal("restart reused old actor reference")
	}
	after, _ := d.project.portable()
	if !bytes.Equal(before, after) {
		t.Fatal("play/save source mutated")
	}
}

func TestAuthoringRuntimePreservesOlderTerminalSemantics(t *testing.T) {
	for version := 1; version <= 6; version++ {
		t.Run(string(rune('0'+version)), func(t *testing.T) {
			p := authoringProject()
			p.Prefabs = []PrefabDefinition{}
			scene := &p.Levels[0].Scene
			scene.Version = version + 4
			logic := &GameplayLogic{Version: version, Variables: []LogicVariable{{ID: "score", Name: "점수", Scope: "level", Type: "number", Initial: json.RawMessage(`0`)}}, Rules: []LogicRule{authoringRule("terminal", LogicAction{Type: "set", Variable: "level:score", Value: json.RawMessage(`1`)}, LogicAction{Type: "win", Text: json.RawMessage(`"완료"`)}, LogicAction{Type: "set", Variable: "level:score", Value: json.RawMessage(`2`)})}}
			if version >= 2 {
				logic.Signals = []LogicSignal{}
			}
			if version >= 3 {
				logic.Functions = []LogicFunction{}
			}
			scene.Logic = logic
			d := authoringRuntimeDesktop(t, p)
			if err := d.startPlay("a"); err != nil {
				t.Fatal(err)
			}
			frame := authoringWaitFrame(t, d, func(frame map[string]json.RawMessage) bool {
				return string(frameLogicValues(t, frame)["level:score"]) != "0"
			})
			want := "1"
			if version < 3 {
				want = "2"
			}
			if got := string(frameLogicValues(t, frame)["level:score"]); got != want {
				t.Fatalf("behavior%d terminal changed: %s != %s", version, got, want)
			}
			if (len(d.runtimeVisit.behavior) > 0) != (version >= 3) {
				t.Fatal("legacy/internal7 selection is wrong")
			}
		})
	}
}

func TestAuthoringRuntimeInitialControllerAndFailedPreparation(t *testing.T) {
	p := authoringProject()
	scene := &p.Levels[0].Scene
	scene.Objects = []Object{{ID: "spawner", Name: "생성기", Type: "entity", Scale: 1, Components: &Components{}}}
	p.Prefabs[0].Objects[0].Components.Controller = &ControllerComponent{Speed: 4, Jump: 7}
	scene.Logic.Rules[0].Actions = append(scene.Logic.Rules[0].Actions, LogicAction{Type: "active", Target: json.RawMessage(`{"kind":"variable","variable":"level:last"}`), Enabled: json.RawMessage(`false`)}, LogicAction{Type: "active", Target: json.RawMessage(`{"kind":"variable","variable":"level:last"}`), Enabled: json.RawMessage(`true`)})
	d := authoringRuntimeDesktop(t, p)
	if err := d.startPlay("a"); err != nil {
		t.Fatal(err)
	}
	frame := authoringWaitFrame(t, d, func(frame map[string]json.RawMessage) bool {
		ref, err := enginewire.ParseActorRef(frameLogicValues(t, frame)["level:last"])
		return err == nil && ref != nil
	})
	var camera struct{ Controller *enginewire.ActorRef }
	_ = json.Unmarshal(frame["camera"], &camera)
	if camera.Controller == nil || camera.Controller.Generation != 1 {
		t.Fatal("spawned controller not selected", string(frame["camera"]))
	}
	old := d.runtimeVisit
	d.endRun()
	d.wantPlay = true
	d.runtimeVisit = &desktopRuntimeVisit{epoch: "failure", revision: 99}
	d.finishRuntimeMesh(taskResult{kind: "runtimeMesh", run: "obsolete", err: io.ErrUnexpectedEOF})
	if d.runtimeVisit == nil || d.runtimeVisit.epoch != "failure" {
		t.Fatal("obsolete preparation affected visit")
	}
	d.finishRuntimeMesh(taskResult{kind: "runtimeMesh", run: "failure", err: io.ErrUnexpectedEOF})
	if d.runtimeVisit != nil || d.wantPlay || d.run != "" {
		t.Fatal("failed preparation published a visit")
	}
	if len(old.context) == 0 {
		t.Fatal("first accepted context was never validated")
	}
}

func TestAuthoringRuntimeContactOtherDropAndTaskCleanup(t *testing.T) {
	p := authoringProject()
	scene := &p.Levels[0].Scene
	scene.Objects = append(scene.Objects, Object{ID: "target", Name: "표적", Type: "entity", X: 10, Y: 1, Scale: 1, Components: &Components{Collider: &ColliderComponent{Kind: "static", Shape: "box", Mass: 1, Size: Vector3{2, 2, 2}}}})
	scene.Logic.Variables = append(scene.Logic.Variables, LogicVariable{ID: "leaked", Name: "삭제된 작업 실행", Scope: "level", Type: "boolean", Initial: json.RawMessage(`false`)}, LogicVariable{ID: "done", Name: "완료", Scope: "level", Type: "boolean", Initial: json.RawMessage(`false`)})
	bullet := &p.Prefabs[0]
	bullet.ID = "bullet"
	bullet.Name = "탄환"
	bullet.RootID = "bullet"
	bullet.Objects = []Object{{ID: "bullet", Name: "탄환", Type: "entity", Scale: 1, Components: &Components{Render: &RenderComponent{Shape: "sphere"}, Collider: &ColliderComponent{Kind: "dynamic", Shape: "sphere", Mass: 1, Size: Vector3{.5, .5, .5}}}}}
	bullet.Inputs.Actors = []PrefabActorInput{{ID: "target", Name: "표적", Requires: []string{"body"}}}
	bullet.Inputs.Variables = []PrefabVariableInput{{ID: "leaked", Name: "작업 여부", Type: "boolean"}}
	bullet.Logic = emptyRuntimeLogic()
	bullet.Logic.Functions = []LogicFunction{{ID: "late", Name: "늦은 작업", Parameters: []LogicParameter{}, Locals: []LogicLocal{}, ReturnType: "void", Actions: []LogicAction{{Type: "wait", Seconds: json.RawMessage(`0.5`)}, {Type: "set", Variable: "binding:leaked", Value: json.RawMessage(`true`)}}}}
	bullet.Logic.Rules = []LogicRule{authoringRule("start", LogicAction{Type: "startTask", Name: "cleanup", Target: json.RawMessage(`"bullet"`), Function: "late", Arguments: []LogicArgument{}})}
	contact := authoringRule("contact", LogicAction{Type: "if", Condition: json.RawMessage(`{"kind":"operation","op":"eq","args":[{"kind":"event","field":"other"},{"kind":"actor","actor":"binding:target"}]}`), Then: []LogicAction{{Type: "spawn", PrefabID: "drop", Bindings: authoringBindings(), Transform: &SpawnTransform{Position: json.RawMessage(`[10,2,0]`)}}, {Type: "destroy", Target: json.RawMessage(`{"kind":"actor","actor":"bullet"}`)}}, Else: []LogicAction{}})
	contact.Event = LogicEvent{Type: "contactBegin", Source: "bullet"}
	bullet.Logic.Rules = append(bullet.Logic.Rules, contact)
	drop := PrefabDefinition{ID: "drop", Name: "드롭", RootID: "drop", Objects: []Object{{ID: "drop", Name: "드롭", Type: "entity", Scale: 1, Components: &Components{Render: &RenderComponent{Shape: "box"}}}}, Inputs: authoringInputs(), Logic: emptyRuntimeLogic()}
	p.Prefabs = append(p.Prefabs, drop)
	bindings := authoringBindings()
	bindings.Actors["target"] = json.RawMessage(`{"kind":"actor","actor":"target"}`)
	bindings.Variables["leaked"] = "level:leaked"
	scene.Logic.Rules = []LogicRule{authoringRule("spawn", LogicAction{Type: "spawn", PrefabID: "bullet", Bindings: bindings, Result: "level:last", Transform: &SpawnTransform{Position: json.RawMessage(`[10,2.4,0]`)}})}
	done := authoringRule("done", LogicAction{Type: "set", Variable: "level:done", Value: json.RawMessage(`true`)})
	done.Event = LogicEvent{Type: "timer", Seconds: .7}
	done.Once = true
	scene.Logic.Rules = append(scene.Logic.Rules, done)
	d := authoringRuntimeDesktop(t, p)
	if err := d.startPlay("a"); err != nil {
		t.Fatal(err)
	}
	// Preparation runs a supervised mesh job before starting the real engine.
	// Its first validated frame starts this test's simulation phase: racing Goja
	// can spend most of the old combined 40s budget before simulation begins.
	// Both phases remain bounded by 40s; no ACK or heartbeat counts as a frame.
	frame := authoringWaitFrameBudget(t, d, 40*time.Second, 40*time.Second, true, func(map[string]json.RawMessage) bool { return true })
	if d.run == "" || d.runtimeVisit == nil {
		t.Fatal("first contact frame has no attached runtime visit")
	}
	run, level, visit, revision := d.run, d.playLevel, d.runtimeVisit.epoch, d.runtimeVisit.revision
	complete := func(frame map[string]json.RawMessage) bool {
		if d.run != run || d.playLevel != level || d.runtimeVisit == nil || d.runtimeVisit.epoch != visit || d.runtimeVisit.revision != revision {
			t.Fatal("contact simulation unexpectedly changed its run or visit")
		}
		return string(frameLogicValues(t, frame)["level:done"]) == "true"
	}
	// Keep the first frame if it already contains the outcome instead of waiting
	// for another frame and potentially losing the state being asserted below.
	if !complete(frame) {
		frame = authoringWaitFrameBudget(t, d, 40*time.Second, 40*time.Second, true, complete)
	}
	if string(frameLogicValues(t, frame)["level:leaked"]) != "false" {
		t.Fatal("private task completed before observed contact destruction", string(frame["registry"]), string(frame["logic"]))
	}
	var registry struct {
		Actors []enginewire.ActorRegistryActor
	}
	_ = json.Unmarshal(frame["registry"], &registry)
	live := map[uint64]int{}
	for _, actor := range registry.Actors {
		live[actor.Generation]++
	}
	if live[1] != 0 || live[2] != 1 {
		t.Fatal("contact.other did not spawn drop and retire bullet", string(frame["registry"]))
	}
	var logic struct {
		Instances []struct{ Root enginewire.ActorRef }
	}
	_ = json.Unmarshal(frame["logic"], &logic)
	if len(logic.Instances) != 1 || logic.Instances[0].Root.Generation != 2 {
		t.Fatal("dead bullet private closure survived", string(frame["logic"]))
	}
}
