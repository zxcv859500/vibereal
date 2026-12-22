package studioapp

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestPrefabCommandRejectsInvalidIndicesBeforeMutation(t *testing.T) {
	p := prefabCoreProject(t)
	p.PrefabInstances[0].Overrides = []PrefabOverride{{Kind: "object", SourceID: "door", Path: []string{"color"}, Value: json.RawMessage(`"#00ff00"`)}}
	d := projectFunctionDesktop(t, p)
	before := bytes.Clone(d.document)
	revision, undo, redo := d.projectRevision, len(d.undo), len(d.redo)
	savedPath := filepath.Join(d.app.dir, "project.json")
	saved, err := os.ReadFile(savedPath)
	if err != nil {
		t.Fatal(err)
	}
	submit := func(indices string) error {
		raw, err := json.Marshal(fields{"type": "prefabRevert", "ipc": desktopMetadata{Session: "test", Seq: 1}, "baseProjectRevision": d.projectRevision, "levelId": "a", "prefabRequestId": "index-test", "instanceId": "a0", "prefabOverrideIndices": json.RawMessage(indices)})
		if err != nil {
			return err
		}
		kind, _, _, err := desktopEnvelope(raw, "test", 0)
		if err != nil {
			return err
		}
		if err = validatePrefabCommandPacket(raw, kind); err != nil {
			return err
		}
		var op desktopInput
		if err = json.Unmarshal(raw, &op); err != nil {
			return err
		}
		return d.handle(op)
	}
	for _, input := range []string{`[null]`, `[0,null]`, `["0"]`, `[false]`, `[{}]`, `[0.5]`, `[-1]`, `[18446744073709551616]`, `null`, `{}`, `[0,0]`, `[1]`} {
		t.Run(input, func(t *testing.T) {
			if err := submit(input); err == nil {
				t.Fatal("accepted invalid override indices")
			}
			after, err := os.ReadFile(savedPath)
			if err != nil || !bytes.Equal(saved, after) || !bytes.Equal(before, d.document) || d.projectRevision != revision || len(d.undo) != undo || len(d.redo) != redo {
				t.Fatal("rejected request changed authoring, autosave or history", err)
			}
		})
	}
	if err := submit(`[]`); err != nil || d.projectRevision != revision {
		t.Fatal("empty selection should be an unchanged successful request", err)
	}
	if err := submit(`[0]`); err != nil || d.projectRevision == revision || len(d.project.PrefabInstances[0].Overrides) != 0 {
		t.Fatal("valid index zero must still revert the selected override", err)
	}
}

func TestPrefabBindingChoicesPreserveOrdinarySignalNames(t *testing.T) {
	p := prefabCoreProject(t)
	l := p.level("a").Scene.Logic
	l.Signals = append(l.Signals, LogicSignal{Name: "binding:old-channel", Type: "number"})
	l.Rules = append(l.Rules, LogicRule{ID: "legacy-signal", Name: "기존 신호", Event: LogicEvent{Type: "start"}, Conditions: []LogicCondition{}, Actions: []LogicAction{{Type: "emit", Name: "binding:legacy-none"}}})
	if err := p.validate(); err != nil {
		t.Fatal(err)
	}
	_, views, err := p.resolvePrefabProject()
	if err != nil {
		t.Fatal(err)
	}
	choices := p.prefabState("a", views)["prefabBindingOptions"].(map[string]fields)["a"]["signals"].([]fields)
	types := map[string]string{}
	for _, choice := range choices {
		types[choice["name"].(string)] = choice["type"].(string)
	}
	if types["binding:old-channel"] != "number" || types["binding:legacy-none"] != "none" {
		t.Fatal("valid legacy signal missing or mistyped", types)
	}
	before, _ := p.portable()
	bindings := p.PrefabInstances[0].Bindings
	bindings.Signals = map[string]string{"notify": "binding:old-channel"}
	next, _, err := p.editPrefab(PrefabCommand{Type: "prefabBind", LevelID: "a", InstanceID: "a0", Bindings: &bindings})
	if err != nil {
		t.Fatal(err)
	}
	if action := prefabCoreRule(t, mustProjectView(t, next, "a"), "a0_enter").Actions[3]; action.Name != "binding:old-channel" {
		t.Fatal("binding was interpreted twice", action)
	}
	raw, err := next.portable()
	if err != nil {
		t.Fatal(err)
	}
	reopened, err := parseProject(raw)
	if err != nil || !reflect.DeepEqual(mustProjectView(t, next, "a"), mustProjectView(t, reopened, "a")) {
		t.Fatal("ordinary signal binding changed after reopen", err)
	}
	after, _ := p.portable()
	if !bytes.Equal(before, after) {
		t.Fatal("binding transaction changed input project")
	}
}

func TestPrefabCreateCommandAcceptsStateMachineSelection(t *testing.T) {
	base := fields{"type": "prefabCreate", "ipc": desktopMetadata{Session: "test", Seq: 1}, "baseProjectRevision": "rev1", "levelId": "a", "prefabRequestId": "capture-test", "selection": "player", "name": "플레이어", "prefabRuleIds": json.RawMessage(`[]`)}
	legacy, err := json.Marshal(base)
	if err != nil {
		t.Fatal(err)
	}
	if err = validatePrefabCommandPacket(legacy, "prefabCreate"); err != nil {
		t.Fatal("legacy capture packet should remain valid", err)
	}
	base["prefabStateMachineIds"] = json.RawMessage(` ["player-fsm"] `)
	raw, err := json.Marshal(base)
	if err != nil {
		t.Fatal(err)
	}
	if err = validatePrefabCommandPacket(raw, "prefabCreate"); err != nil {
		t.Fatalf("state-machine selection packet rejected: %v", err)
	}
	var request desktopInput
	if err = json.Unmarshal(raw, &request); err != nil || len(request.PrefabStateMachineIDs) != 1 || request.PrefabStateMachineIDs[0] != "player-fsm" {
		t.Fatalf("state-machine selection did not reach the desktop request: %#v (%v)", request.PrefabStateMachineIDs, err)
	}
	base["prefabStateMachineIds"] = json.RawMessage(`[null]`)
	raw, err = json.Marshal(base)
	if err != nil {
		t.Fatal(err)
	}
	if err = validatePrefabCommandPacket(raw, "prefabCreate"); err == nil {
		t.Fatal("invalid state-machine selection packet accepted")
	}
}

func TestPrefabVariantCommandRequiresAndDecodesName(t *testing.T) {
	base := fields{"type": "prefabVariantCreate", "ipc": desktopMetadata{Session: "test", Seq: 1}, "baseProjectRevision": "rev1", "levelId": "a", "prefabRequestId": "variant-test", "instanceId": "a0", "name": "파란 문"}
	raw, err := json.Marshal(base)
	if err != nil {
		t.Fatal(err)
	}
	if err = validatePrefabCommandPacket(raw, "prefabVariantCreate"); err != nil {
		t.Fatalf("valid prefab variant command rejected: %v", err)
	}
	var request desktopInput
	if err = json.Unmarshal(raw, &request); err != nil || request.Name != "파란 문" || request.InstanceID != "a0" {
		t.Fatalf("variant command did not reach desktop input: name=%q instance=%q err=%v", request.Name, request.InstanceID, err)
	}
	for _, invalid := range []fields{
		{"type": "prefabVariantCreate", "ipc": desktopMetadata{Session: "test", Seq: 1}, "baseProjectRevision": "rev1", "levelId": "a", "prefabRequestId": "variant-test", "instanceId": "a0"},
		{"type": "prefabVariantCreate", "ipc": desktopMetadata{Session: "test", Seq: 1}, "baseProjectRevision": "rev1", "levelId": "a", "prefabRequestId": "variant-test", "instanceId": "a0", "name": nil},
		{"type": "prefabVariantCreate", "ipc": desktopMetadata{Session: "test", Seq: 1}, "baseProjectRevision": "rev1", "levelId": "a", "prefabRequestId": "variant-test", "instanceId": "a0", "name": "파란 문", "prefabId": "door-kit"},
	} {
		bad, err := json.Marshal(invalid)
		if err != nil {
			t.Fatal(err)
		}
		if err = validatePrefabCommandPacket(bad, "prefabVariantCreate"); err == nil {
			t.Fatalf("invalid variant command accepted: %s", bad)
		}
	}
}
