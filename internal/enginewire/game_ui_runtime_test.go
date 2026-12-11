package enginewire

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func wireUIStart(t *testing.T) Start {
	t.Helper()
	start := programTestStart(t)
	lifecycle := lifecycleTestMap(t, start.Lifecycle)
	behavior := lifecycle["behavior"].(map[string]any)
	behavior["version"] = 3
	behavior["uiActions"] = map[string]any{"version": 1, "actionVersion": 7, "entries": []any{}}
	start.Lifecycle = registryJSON(t, lifecycle)
	fixture := uiJobFixture(t)
	ui := fixture["ui"].(map[string]any)
	ui["version"] = 2
	screen := ui["screens"].([]any)[0].(map[string]any)
	screen["levels"] = []any{}
	nodes := screen["nodes"].([]any)
	button := nodes[3].(map[string]any)
	button["onClick"] = map[string]any{"kind": "intent", "intent": "newGame"}
	screen["nodes"] = []any{nodes[0], button}
	ui["screens"] = []any{screen}
	start.UI = &GameUIStart{Version: 1, UI: uiJobJSON(t, ui), ImageSizes: map[string]GameUIImageSize{"logo": {2, 1, 74, 8}}, Phase: "title", Viewport: GameUIViewport{1280, 720, 1}, GameState: map[string]json.RawMessage{"game:other_level": json.RawMessage(`"표시 가능"`)}}
	return start
}

func wireUIProjection(t *testing.T, start Start, screenID string, width, height float64) map[string]any {
	t.Helper()
	var ui struct {
		ReferenceSize [2]float64
		Screens       []map[string]any
	}
	_ = json.Unmarshal(start.UI.UI, &ui)
	for _, s := range ui.Screens {
		if s["id"] == screenID {
			projected := []any{}
			for _, source := range s["nodes"].([]any) {
				node := lifecycleTestMap(t, source)
				delete(node, "onClick")
				node["rect"] = []float64{0, 0, width, height}
				node["clip"] = []float64{0, 0, width, height}
				if node["type"] == "button" || node["type"] == "text" {
					node["resolvedText"] = node["text"]
				}
				projected = append(projected, node)
			}
			return map[string]any{"screenId": screenID, "modal": s["modal"], "width": width, "height": height, "scale": min(width/ui.ReferenceSize[0], height/ui.ReferenceSize[1]), "nodes": projected}
		}
	}
	t.Fatal("missing screen")
	return nil
}
func wireUIFrame(t *testing.T, start Start, v *FrameValidator, frame, viewport uint64, processed int64, phase string) map[string]any {
	t.Helper()
	world := lifecycleTestFrame(t, v.previous)
	world["logic"] = programTestState()
	projections := []any{}
	size := v.ui.viewports[viewport]
	if phase == "title" {
		projections = append(projections, wireUIProjection(t, start, "title", size.Width, size.Height))
	}
	world["ui"] = map[string]any{"version": 1, "visitEpoch": start.VisitEpoch, "resourceRevision": start.ResourceRevision, "frame": frame, "viewportRevision": viewport, "phase": phase, "processedSeq": processed, "transition": nil, "failure": nil, "blocksGameplay": phase != "playing", "projections": projections}
	return world
}
func wireUICommand(seq int64, intent string) map[string]any {
	return map[string]any{"seq": seq, "visitEpoch": "visit_one", "resourceRevision": 1, "frame": 1, "viewportRevision": 1, "kind": "intent", "intent": intent}
}
func wireUIAck(seq int64, status, phase string) map[string]any {
	return map[string]any{"seq": seq, "visitEpoch": "visit_one", "status": status, "phase": phase}
}

func TestGameUIWireStartPNGCapabilitiesAndPairing(t *testing.T) {
	start := wireUIStart(t)
	raw := registryJSON(t, start)
	if _, err := ValidateStart(raw); err != nil {
		t.Fatal(err)
	}
	if Version != 11 || ProjectVersion != 13 || SceneVersion != 13 || RuntimeUIVersion != 1 || MaxFrameBytes != 512<<10 || MaxPacketBytes != (1<<20)+4096 {
		t.Fatal("contract")
	}
	for _, change := range []func(map[string]any){
		func(m map[string]any) { m["version"] = 5 },
		func(m map[string]any) { delete(m, "ui") },
		func(m map[string]any) { m["ui"] = nil },
		func(m map[string]any) { m["ui"].(map[string]any)["version"] = 2 },
		func(m map[string]any) { m["ui"].(map[string]any)["gameState"] = map[string]any{"level:x": 1} },
		func(m map[string]any) { m["ui"].(map[string]any)["gameState"] = map[string]any{"game:x": nil} },
		func(m map[string]any) { m["ui"].(map[string]any)["viewport"].(map[string]any)["width"] = nil },
		func(m map[string]any) { m["ui"].(map[string]any)["viewport"].(map[string]any)["width"] = 16385 },
		func(m map[string]any) {
			m["ui"].(map[string]any)["imageSizes"].(map[string]any)["logo"].(map[string]any)["width"] = 3
		},
		func(m map[string]any) {
			m["ui"].(map[string]any)["ui"].(map[string]any)["images"].([]any)[0].(map[string]any)["png"] = "AAAA"
		},
		func(m map[string]any) { m["lifecycle"].(map[string]any)["behavior"].(map[string]any)["version"] = 2 },
		func(m map[string]any) { delete(m, "lifecycle") },
	} {
		m := lifecycleTestMap(t, start)
		change(m)
		if _, err := ValidateStart(registryJSON(t, m)); err == nil {
			t.Fatal("accepted malformed UI start", m)
		}
	}
	for _, key := range []string{"sceneVersion", "runtimeUIVersion"} {
		m := lifecycleTestMap(t, ReadyMessage())
		delete(m, key)
		if ValidateReady(registryJSON(t, m)) == nil {
			t.Fatal("missing capability", key)
		}
	}
	old := ReadyMessage()
	old.Version = 5
	if ValidateReady(registryJSON(t, old)) == nil {
		t.Fatal("wire5")
	}
	if _, err := ValidateStart(bytes.Replace(raw, []byte(`"표시 가능"`), []byte(`"\ud800"`), 1)); err == nil {
		t.Fatal("unpaired surrogate")
	}
}

func TestGameUIWireLegacyWorldAndInstances(t *testing.T) {
	for _, version := range []int{1, 2, 7} {
		t.Run(string(rune('0'+version)), func(t *testing.T) {
			start := wireUIStart(t)
			l := lifecycleTestMap(t, start.Lifecycle)
			b := l["behavior"].(map[string]any)
			logic := b["logic"].(map[string]any)
			logic["version"] = version
			if version < 3 {
				delete(logic, "functions")
			}
			if version == 1 {
				delete(logic, "signals")
			}
			b["programs"] = []any{}
			start.Lifecycle = registryJSON(t, l)
			before := bytes.Clone(start.Lifecycle)
			v, err := NewFrameValidator(start)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(before, start.Lifecycle) || v.programs == nil || v.programs.version != 3 {
				t.Fatal("source changed or lost instances mode")
			}
			frame := wireUIFrame(t, start, v, 1, 1, 0, "title")
			if err := v.Validate(registryJSON(t, frame)); err != nil {
				t.Fatal(err)
			}
			delete(frame["logic"].(map[string]any), "instances")
			if v.Validate(registryJSON(t, frame)) == nil {
				t.Fatal("missing instances")
			}
		})
	}
}

func TestGameUIWireFIFOACKViewportAndAtomicFrame(t *testing.T) {
	start := wireUIStart(t)
	start.UI.Phase = "playing"
	v, err := NewFrameValidator(start)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Validate(registryJSON(t, wireUIFrame(t, start, v, 1, 1, 0, "playing"))); err != nil {
		t.Fatal(err)
	}
	viewport := UIViewport{Version, "uiViewport", start.VisitEpoch, start.ResourceRevision, 2, 640.5, 360.25}
	if err := v.RegisterUIViewport(viewport); err != nil {
		t.Fatal(err)
	}
	if err := v.Validate(registryJSON(t, wireUIFrame(t, start, v, 2, 1, 0, "playing"))); err != nil {
		t.Fatal("old in-flight", err)
	}
	command := wireUICommand(1, "pause")
	if err := v.RegisterUICommand(registryJSON(t, command)); err != nil {
		t.Fatal(err)
	}
	if err := v.RegisterUICommand(registryJSON(t, command)); err != nil {
		t.Fatal("same replay", err)
	}
	wrong := wireUIAck(1, "applied", "playing")
	if v.ValidateUIAck(registryJSON(t, wrong)) == nil {
		t.Fatal("wrong phase")
	}
	ack := wireUIAck(1, "applied", "paused")
	if err := v.ValidateUIAck(registryJSON(t, ack)); err != nil {
		t.Fatal(err)
	}
	if err := v.ValidateUIAck(registryJSON(t, ack)); err != nil {
		t.Fatal("same ACK replay", err)
	}
	frame := wireUIFrame(t, start, v, 3, 2, 1, "paused")
	previous, instances, uiBefore := v.previous, v.instances, *v.ui
	bad := lifecycleTestMap(t, frame)
	bad["ui"].(map[string]any)["blocksGameplay"] = false
	if v.Validate(registryJSON(t, bad)) == nil {
		t.Fatal("wrong blocked")
	}
	if previous != v.previous || !reflect.DeepEqual(instances, v.instances) || !reflect.DeepEqual(uiBefore, *v.ui) {
		t.Fatal("partial state commit")
	}
	if err := v.Validate(registryJSON(t, frame)); err != nil {
		t.Fatal(err)
	}
	old := wireUIFrame(t, start, v, 4, 2, 1, "paused")
	old["ui"].(map[string]any)["viewportRevision"] = 1
	if v.Validate(registryJSON(t, old)) == nil {
		t.Fatal("viewport reversal")
	}
	viewport.Width++
	if v.RegisterUIViewport(viewport) == nil {
		t.Fatal("revision reused")
	}
	changed := wireUICommand(1, "resume")
	if v.RegisterUICommand(registryJSON(t, changed)) == nil {
		t.Fatal("seq reused")
	}
	stale := wireUICommand(2, "resume")
	stale["visitEpoch"] = "old_visit"
	if err := v.RegisterUICommand(registryJSON(t, stale)); err != nil {
		t.Fatal("stale admission", err)
	}
	rejected := wireUIAck(2, "rejected", "paused")
	rejected["reason"] = "staleVisit"
	if err := v.ValidateUIAck(registryJSON(t, rejected)); err != nil {
		t.Fatal(err)
	}
	if v.ValidateUIAck(registryJSON(t, wireUIAck(3, "applied", "playing"))) == nil {
		t.Fatal("unsent ACK")
	}
}

func TestGameUIWireStrictCommandReceiptAndTerminal(t *testing.T) {
	command := wireUICommand(1, "newGame")
	packet := UICommand{Version, "uiCommand", registryJSON(t, command)}
	if _, err := ParseUICommand(registryJSON(t, packet)); err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{`{"seq":1,"visitEpoch":"visit_one","resourceRevision":1,"frame":1,"viewportRevision":1,"kind":"intent","intent":"newGame","x":0}`, `{"seq":1,"visitEpoch":"visit_one","resourceRevision":1,"frame":1,"viewportRevision":1,"kind":"activate","screenId":"title","nodeId":"play","x":null,"y":0}`} {
		packet.Command = json.RawMessage(raw)
		if _, err := ParseUICommand(registryJSON(t, packet)); err == nil {
			t.Fatal("invalid command")
		}
	}
	start := wireUIStart(t)
	v, err := NewFrameValidator(start)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.RegisterUICommand(registryJSON(t, command)); err != nil {
		t.Fatal(err)
	}
	ack := wireUIAck(1, "transition", "title")
	ack["transition"] = map[string]any{"intent": "newGame", "seq": 1}
	if err := v.ValidateUIAck(registryJSON(t, ack)); err != nil {
		t.Fatal(err)
	}
	frame := wireUIFrame(t, start, v, 1, 1, 1, "title")
	frame["ui"].(map[string]any)["transition"] = ack["transition"]
	if err := v.Validate(registryJSON(t, frame)); err != nil {
		t.Fatal(err)
	}
	if err := v.RegisterUICommand(registryJSON(t, wireUICommand(2, "pause"))); err != nil {
		t.Fatal(err)
	}
	if v.ValidateUIAck(registryJSON(t, wireUIAck(2, "applied", "paused"))) == nil {
		t.Fatal("terminal transition ignored")
	}
	rejected := wireUIAck(2, "rejected", "title")
	rejected["reason"] = "transitionPending"
	if err := v.ValidateUIAck(registryJSON(t, rejected)); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(map[string]any){func(a map[string]any) { a["message"] = "extra" }, func(a map[string]any) { a["reason"] = "unknown" }, func(a map[string]any) { a["phase"] = nil }, func(a map[string]any) { a["seq"] = 1.5 }} {
		a := lifecycleTestMap(t, rejected)
		change(a)
		if _, err := ParsePacket(registryJSON(t, Packet{Version: Version, Type: "uiAck", Seq: 1, Ack: registryJSON(t, a)})); err == nil {
			t.Fatal("bad ACK")
		}
	}
	failed := wireUIAck(1, "failed", "title")
	failed["message"] = strings.Repeat("😀", 1024)
	if _, err := ParsePacket(registryJSON(t, Packet{Version: Version, Type: "uiAck", Seq: 1, Ack: registryJSON(t, failed)})); err != nil {
		t.Fatal("Unicode limit", err)
	}
	failed["message"] = strings.Repeat("😀", 1025)
	if _, err := parseUIAck(registryJSON(t, failed)); err == nil {
		t.Fatal("message limit")
	}
}

func TestGameUIWireCompiledTableAndRestoredPrograms(t *testing.T) {
	start := wireUIStart(t)
	ui := lifecycleTestMap(t, start.UI.UI)
	screen := ui["screens"].([]any)[0].(map[string]any)
	button := screen["nodes"].([]any)[1].(map[string]any)
	button["onClick"] = map[string]any{"kind": "actions", "actions": []any{map[string]any{"type": "message", "text": "ready"}}}
	start.UI.UI = registryJSON(t, ui)
	lifecycle := lifecycleTestMap(t, start.Lifecycle)
	behavior := lifecycle["behavior"].(map[string]any)
	entry := map[string]any{"screenId": screen["id"], "nodeId": button["id"], "actions": []any{map[string]any{"type": "message", "text": "ready"}}}
	behavior["uiActions"].(map[string]any)["entries"] = []any{entry}
	start.Lifecycle = registryJSON(t, lifecycle)
	v, err := NewFrameValidator(start)
	if err != nil {
		t.Fatal(err)
	}
	spawned := programTestRegistry(t, v)
	frame := programTestFrame(t, spawned)
	frame["ui"] = wireUIFrame(t, start, v, 1, 1, 0, "title")["ui"]
	if err := v.Validate(registryJSON(t, frame)); err != nil {
		t.Fatal("spawned program", err)
	}
	lifecycle["visit"] = lifecycleTestVisit(t, spawned)
	start.Lifecycle = registryJSON(t, lifecycle)
	scene := lifecycleTestMap(t, start.Scene)
	scene["visit"] = map[string]any{"hidden": []any{}, "remaining": nil, "logic": frame["logic"]}
	start.Scene = registryJSON(t, scene)
	restored, err := NewFrameValidator(start)
	if err != nil {
		t.Fatal("restore", err)
	}
	if !reflect.DeepEqual(restored.instances, v.instances) {
		t.Fatal("restore lost programs")
	}
	for _, mutate := range []func(map[string]any){
		func(b map[string]any) { b["uiActions"].(map[string]any)["entries"] = []any{} },
		func(b map[string]any) { b["uiActions"].(map[string]any)["entries"] = []any{entry, entry} },
		func(b map[string]any) { b["uiActions"].(map[string]any)["actionVersion"] = 6 },
		func(b map[string]any) {
			b["uiActions"].(map[string]any)["entries"].([]any)[0].(map[string]any)["nodeId"] = "other"
		},
	} {
		next := lifecycleTestMap(t, start)
		mutate(next["lifecycle"].(map[string]any)["behavior"].(map[string]any))
		if _, err := ValidateStart(registryJSON(t, next)); err == nil {
			t.Fatal("mismatched compiled table")
		}
	}
	bad := lifecycleTestMap(t, start)
	delete(bad["scene"].(map[string]any)["visit"].(map[string]any)["logic"].(map[string]any), "instances")
	if _, err := ValidateStart(registryJSON(t, bad)); err == nil {
		t.Fatal("restored missing instances")
	}
}

func TestGameUIWireQueueReplayAndByteBudgets(t *testing.T) {
	start := wireUIStart(t)
	start.UI.Phase = "playing"
	v, err := NewFrameValidator(start)
	if err != nil {
		t.Fatal(err)
	}
	for seq := int64(1); seq <= 64; seq++ {
		if err := v.RegisterUICommand(registryJSON(t, wireUICommand(seq, "pause"))); err != nil {
			t.Fatal(err)
		}
	}
	if v.RegisterUICommand(registryJSON(t, wireUICommand(65, "pause"))) == nil {
		t.Fatal("unbounded pending commands")
	}
	for seq := int64(1); seq <= 64; seq++ {
		ack := wireUIAck(seq, "rejected", "playing")
		ack["reason"] = "staleDisplay"
		if err := v.ValidateUIAck(registryJSON(t, ack)); err != nil {
			t.Fatal(err)
		}
	}
	if err := v.RegisterUICommand(registryJSON(t, wireUICommand(65, "pause"))); err != nil {
		t.Fatal(err)
	}
	ack := wireUIAck(65, "rejected", "playing")
	ack["reason"] = "staleDisplay"
	if err := v.ValidateUIAck(registryJSON(t, ack)); err != nil {
		t.Fatal(err)
	}
	if v.RegisterUICommand(registryJSON(t, wireUICommand(1, "pause"))) == nil {
		t.Fatal("expired event replay")
	}
	if len(v.ui.commands) != 64 || len(v.ui.receipts) != 64 {
		t.Fatal("unbounded replay")
	}
	for revision := uint64(2); revision <= 65; revision++ {
		if err := v.RegisterUIViewport(UIViewport{Version, "uiViewport", start.VisitEpoch, 1, revision, 640, 360}); err != nil {
			t.Fatal(err)
		}
	}
	if v.RegisterUIViewport(UIViewport{Version, "uiViewport", start.VisitEpoch, 1, 66, 640, 360}) == nil {
		t.Fatal("unbounded pending viewports")
	}
	frame := registryJSON(t, wireUIFrame(t, start, v, 1, 65, 65, "playing"))
	if err := v.Validate(frame); err != nil {
		t.Fatal(err)
	}
	if len(v.ui.viewports) != 1 {
		t.Fatal("old viewport retained")
	}
	if err := v.RegisterUIViewport(UIViewport{Version, "uiViewport", start.VisitEpoch, 1, 66, 640, 360}); err != nil {
		t.Fatal("viewport recovery", err)
	}
	oversized := append([]byte("{"+strings.Repeat(" ", MaxFrameBytes)), frame[1:]...)
	if v.Validate(oversized) == nil {
		t.Fatal("world raw size widened")
	}
	uiRaw := mustUIField(frame, "ui")
	oversizedUI := append([]byte("{"+strings.Repeat(" ", MaxUIFrameBytes)), uiRaw[1:]...)
	if v.ui.validateFrame(oversizedUI, start.VisitEpoch, 1) == nil {
		t.Fatal("UI frame size")
	}
	world := lifecycleTestFrame(t, v.previous)
	packet := registryJSON(t, Packet{Version: Version, Type: "frame", Seq: 1, Frame: registryJSON(t, world)})
	largePacket := append([]byte("{"+strings.Repeat(" ", MaxFrameBytes)), packet[1:]...)
	if _, err := ParsePacket(largePacket); err == nil {
		t.Fatal("legacy packet widened")
	}
	if _, err := ParsePacket(append([]byte("{"+strings.Repeat(" ", MaxPacketBytes)), packet[1:]...)); err == nil {
		t.Fatal("whole packet bound")
	}
	if _, err := ValidateStart(append([]byte("{"+strings.Repeat(" ", MaxStartBytes)), registryJSON(t, start)[1:]...)); err == nil {
		t.Fatal("start total bound")
	}
}

func TestGameUIWireFailureIsTerminalAndFrameIsAtomic(t *testing.T) {
	start := wireUIStart(t)
	v, err := NewFrameValidator(start)
	if err != nil {
		t.Fatal(err)
	}
	command := wireUICommand(1, "newGame")
	if err := v.RegisterUICommand(registryJSON(t, command)); err != nil {
		t.Fatal(err)
	}
	ack := wireUIAck(1, "failed", "title")
	ack["message"] = "실행 실패 😀"
	if err := v.ValidateUIAck(registryJSON(t, ack)); err != nil {
		t.Fatal(err)
	}
	frame := wireUIFrame(t, start, v, 1, 1, 1, "title")
	frame["ui"].(map[string]any)["failure"] = ack["message"]
	before := v.previous
	bad := lifecycleTestMap(t, frame)
	bad["registry"].(map[string]any)["revision"] = 1
	bad["ui"].(map[string]any)["failure"] = "different"
	if v.Validate(registryJSON(t, bad)) == nil || v.previous != before || v.ui.frame != 0 {
		t.Fatal("partial commit after UI rejection")
	}
	if err := v.Validate(registryJSON(t, frame)); err != nil {
		t.Fatal(err)
	}
	if err := v.RegisterUICommand(registryJSON(t, wireUICommand(2, "newGame"))); err != nil {
		t.Fatal(err)
	}
	rejected := wireUIAck(2, "rejected", "title")
	rejected["reason"] = "failedVisit"
	if err := v.ValidateUIAck(registryJSON(t, rejected)); err != nil {
		t.Fatal(err)
	}
	frame = wireUIFrame(t, start, v, 2, 1, 2, "title")
	frame["ui"].(map[string]any)["failure"] = ack["message"]
	if err := v.Validate(registryJSON(t, frame)); err != nil {
		t.Fatal(err)
	}
}

func TestGameUIRuntimeResourceCatalogAndPreparedViewport(t *testing.T) {
	start := wireUIStart(t)
	var ui map[string]json.RawMessage
	_ = json.Unmarshal(start.UI.UI, &ui)
	catalog := RuntimeUICatalog{Version: 1, Images: ui["images"], ReferenceSize: [2]int{1280, 720}}
	if _, err := ValidateRuntimeUICatalog(registryJSON(t, catalog)); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(map[string]any){
		func(c map[string]any) { c["version"] = 2 }, func(c map[string]any) { c["referenceSize"] = []any{1280, 720, 1} }, func(c map[string]any) { c["referenceSize"] = []any{nil, 720} }, func(c map[string]any) { c["images"] = nil }, func(c map[string]any) { c["images"].([]any)[0].(map[string]any)["png"] = "AAAA" }, func(c map[string]any) { c["images"].([]any)[0].(map[string]any)["width"] = 2 },
	} {
		c := lifecycleTestMap(t, catalog)
		change(c)
		if _, err := ValidateRuntimeUICatalog(registryJSON(t, c)); err == nil {
			t.Fatal("bad runtime image catalog")
		}
	}
	for _, raw := range []string{`{"width":100.25,"height":80.5,"revision":1}`, `{"width":null,"height":80,"revision":1}`, `{"width":100,"height":80,"revision":1,"extra":0}`, `{"width":100,"height":80,"revision":0}`, `{"width":100,"height":80,"revision":1,"width":200}`} {
		_, err := ValidateGameUIViewport(json.RawMessage(raw))
		if (err == nil) != (raw == `{"width":100.25,"height":80.5,"revision":1}`) {
			t.Fatal("viewport", raw, err)
		}
	}
}

func TestGameUIWirePortalMatchesWorldBeforeAtomicCommit(t *testing.T) {
	start := wireUIStart(t)
	ui := lifecycleTestMap(t, start.UI.UI)
	screen := ui["screens"].([]any)[0].(map[string]any)
	button := screen["nodes"].([]any)[1].(map[string]any)
	actions := []any{map[string]any{"type": "portal", "levelId": "next"}}
	button["onClick"] = map[string]any{"kind": "actions", "actions": actions}
	start.UI.UI = registryJSON(t, ui)
	lifecycle := lifecycleTestMap(t, start.Lifecycle)
	lifecycle["behavior"].(map[string]any)["uiActions"].(map[string]any)["entries"] = []any{map[string]any{"screenId": screen["id"], "nodeId": button["id"], "actions": actions}}
	start.Lifecycle = registryJSON(t, lifecycle)
	v, err := NewFrameValidator(start)
	if err != nil {
		t.Fatal(err)
	}
	command := map[string]any{"seq": 1, "visitEpoch": start.VisitEpoch, "resourceRevision": 1, "frame": 1, "viewportRevision": 1, "kind": "activate", "screenId": screen["id"], "nodeId": button["id"], "x": 5, "y": 5}
	if err := v.RegisterUICommand(registryJSON(t, command)); err != nil {
		t.Fatal(err)
	}
	portal := map[string]any{"levelId": "next"}
	transition := map[string]any{"intent": "portal", "seq": 1, "portal": portal}
	ack := wireUIAck(1, "transition", "title")
	ack["transition"] = transition
	if err := v.ValidateUIAck(registryJSON(t, ack)); err != nil {
		t.Fatal(err)
	}
	snapshot := v.previous.Snapshot()
	snapshot.Revision++
	registry := registryParse(t, v.context, snapshot)
	frame := lifecycleTestFrame(t, registry)
	frame["logic"] = programTestState()
	frame["ui"] = wireUIFrame(t, start, v, 1, 1, 1, "title")["ui"]
	frame["ui"].(map[string]any)["transition"] = transition
	frame["portal"] = portal
	frame["visit"] = map[string]any{"hidden": []any{}, "remaining": nil, "logic": frame["logic"], "lifecycle": lifecycleTestVisit(t, registry)}
	for _, change := range []func(map[string]any){func(f map[string]any) { f["portal"] = map[string]any{"levelId": "wrong"} }, func(f map[string]any) { f["portal"] = map[string]any{"levelId": "next", "actorId": "hero"} }, func(f map[string]any) { delete(f, "portal"); delete(f, "visit") }} {
		bad := lifecycleTestMap(t, frame)
		change(bad)
		before := v.previous
		if v.Validate(registryJSON(t, bad)) == nil || v.previous != before || v.ui.frame != 0 {
			t.Fatal("portal mismatch accepted or partially committed")
		}
	}
	if err := v.Validate(registryJSON(t, frame)); err != nil {
		t.Fatal("matching portal", err)
	}
	ordinary, err := NewFrameValidator(start)
	if err != nil {
		t.Fatal(err)
	}
	plain := lifecycleTestMap(t, frame)
	plain["ui"].(map[string]any)["processedSeq"] = 0
	plain["ui"].(map[string]any)["transition"] = nil
	if err := ordinary.Validate(registryJSON(t, plain)); err != nil {
		t.Fatal("ordinary world portal", err)
	}
}
