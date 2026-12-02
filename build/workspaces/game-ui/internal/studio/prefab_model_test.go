package studioapp

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestPrefabCoreStrictSourceDecoding(t *testing.T) {
	p := prefabCoreProject(t)
	definition, _ := json.Marshal(p.Prefabs[0])
	instance, _ := json.Marshal(p.PrefabInstances[0])
	for name, raw := range map[string]string{
		"unknown":          strings.Replace(string(definition), `"rootId":`, `"unknown":true,"rootId":`, 1),
		"case alias":       strings.Replace(string(definition), `"rootId":`, `"RootId":`, 1),
		"duplicate field":  strings.Replace(string(definition), `"name":`, `"name":"dup","name":`, 1),
		"missing inputs":   strings.Replace(string(definition), `"inputs":`, `"extra":`, 1),
		"null logic":       strings.Replace(string(definition), `"logic":{`, `"logic":null,"ignored":{`, 1),
		"null input array": strings.Replace(string(definition), `"portals":[`, `"portals":null,"unknown":[`, 1),
	} {
		t.Run(name, func(t *testing.T) {
			var got PrefabDefinition
			if json.Unmarshal([]byte(raw), &got) == nil {
				t.Fatal("malformed source decoded")
			}
		})
	}
	for name, raw := range map[string]string{
		"duplicate object map key":  strings.Replace(string(instance), `"door":"a0_door"`, `"door":"bad","door":"a0_door"`, 1),
		"duplicate binding map key": strings.Replace(string(instance), `"hero":"player"`, `"hero":"arrival","hero":"player"`, 1),
		"null IDs":                  strings.Replace(string(instance), `"objects":{`, `"objects":null,"extra":{`, 1),
		"null map value":            strings.Replace(string(instance), `"door":"a0_door"`, `"door":null`, 1),
		"null overrides":            strings.Replace(string(instance), `"overrides":[]`, `"overrides":null`, 1),
		"null rule order":           strings.Replace(string(instance), `"overrides":[]`, `"overrides":[],"ruleOrder":null`, 1),
		"placement omitted zero":    strings.Replace(string(instance), `"x":0,`, ``, 1),
	} {
		t.Run(name, func(t *testing.T) {
			var got PrefabInstance
			if json.Unmarshal([]byte(raw), &got) == nil {
				t.Fatal("malformed instance decoded")
			}
		})
	}
	for _, raw := range []string{`{"kind":"object","sourceId":"sensor","path":[],"remove":false}`, `{"kind":"object","sourceId":"sensor","path":[],"remove":true,"value":1}`, `{"kind":"object","sourceId":"sensor","path":[],"value":null}`, `{"kind":"object","sourceId":"sensor","path":[],"value":1,"value":2}`, `{"kind":"object","sourceId":"sensor","path":null,"remove":true}`} {
		var got PrefabOverride
		if json.Unmarshal([]byte(raw), &got) == nil {
			t.Fatalf("invalid override decoded: %s", raw)
		}
	}
	for _, raw := range []string{`{}`, `{"ruleId":"x","instanceId":"y"}`, `{"ruleId":null}`, `{"ruleId":""}`, `{"ruleId":"x","ruleId":"x"}`, `{"RuleId":"x"}`} {
		var got PrefabRuleSlot
		if json.Unmarshal([]byte(raw), &got) == nil {
			t.Fatalf("invalid slot decoded: %s", raw)
		}
	}
}
func TestPrefabCoreRuleOrderInheritsSourceAndPreservesInterleaving(t *testing.T) {
	p := prefabCoreProject(t)
	ordinary := func(id string) LogicRule {
		return LogicRule{ID: id, Name: id, Event: LogicEvent{Type: "start"}, Conditions: []LogicCondition{}, Actions: []LogicAction{{Type: "message", Text: json.RawMessage(`"ordinary"`)}}}
	}
	p.Levels[0].Scene.Logic.Rules = []LogicRule{ordinary("before"), ordinary("between"), ordinary("after")}
	p.PrefabRuleOrders["a"] = []PrefabRuleSlot{{RuleID: "before"}, {InstanceID: "a0"}, {RuleID: "between"}, {InstanceID: "a1"}, {InstanceID: "a0"}, {RuleID: "after"}, {InstanceID: "a1"}}
	ids := func() []string {
		_, views, err := p.resolvePrefabProject()
		if err != nil {
			t.Fatal(err)
		}
		out := []string{}
		for _, r := range views["a"].Scene.Logic.Rules {
			out = append(out, r.ID)
		}
		return out
	}
	want := []string{"before", "a0_enter", "between", "a1_enter", "a0_pulse", "after", "a1_pulse"}
	if !reflect.DeepEqual(ids(), want) {
		t.Fatal("capture interleaving not preserved", ids())
	}
	p.Prefabs[0].Logic.Rules[0], p.Prefabs[0].Logic.Rules[1] = p.Prefabs[0].Logic.Rules[1], p.Prefabs[0].Logic.Rules[0]
	want = []string{"before", "a0_pulse", "between", "a1_pulse", "a0_enter", "after", "a1_enter"}
	if !reflect.DeepEqual(ids(), want) {
		t.Fatal("source order did not propagate", ids())
	}
	p.PrefabInstances[0].RuleOrder = []string{"enter", "pulse"}
	want = []string{"before", "a0_enter", "between", "a1_pulse", "a0_pulse", "after", "a1_enter"}
	if !reflect.DeepEqual(ids(), want) {
		t.Fatal("local order override did not remain local", ids())
	}
	p.Prefabs[0].Logic.Rules = append(p.Prefabs[0].Logic.Rules, ordinary("new"))
	for i := range p.PrefabInstances {
		in := &p.PrefabInstances[i]
		in.IDs.Rules["new"] = in.ID + "_new"
		in.RuleOrder = reconcilePrefabRuleOrder(in.RuleOrder, p.Prefabs[0])
	}
	want = []string{"before", "a0_enter", "between", "a1_pulse", "a0_new", "a0_pulse", "after", "a1_enter", "a1_new"}
	if !reflect.DeepEqual(ids(), want) {
		t.Fatal("new rule lost or misplaced", ids())
	}
	p.PrefabInstances[1].Overrides = []PrefabOverride{{Kind: "rule", SourceID: "pulse", Path: []string{}, Remove: true}}
	want = []string{"before", "a0_enter", "between", "a0_new", "a0_pulse", "after", "a1_enter", "a1_new"}
	if !reflect.DeepEqual(ids(), want) {
		t.Fatal("removed inherited rule broke slots", ids())
	}
}
func TestPrefabCoreRuleOrderRejectsMissingDuplicateAndForeignSlots(t *testing.T) {
	for name, edit := range map[string]func(*GameProject){
		"missing instance": func(p *GameProject) { p.PrefabRuleOrders["a"] = []PrefabRuleSlot{{InstanceID: "a0"}} },
		"foreign instance": func(p *GameProject) {
			p.PrefabRuleOrders["a"] = []PrefabRuleSlot{{InstanceID: "a0"}, {InstanceID: "a1"}, {InstanceID: "b0"}}
		},
		"owned rule as ordinary": func(p *GameProject) {
			p.PrefabRuleOrders["a"] = []PrefabRuleSlot{{InstanceID: "a0"}, {InstanceID: "a1"}, {RuleID: "a0_enter"}}
		},
		"missing level":         func(p *GameProject) { p.PrefabRuleOrders["missing"] = []PrefabRuleSlot{} },
		"null slots":            func(p *GameProject) { p.PrefabRuleOrders["a"] = nil },
		"duplicate local order": func(p *GameProject) { p.PrefabInstances[0].RuleOrder = []string{"enter", "enter"} },
		"missing local order":   func(p *GameProject) { p.PrefabInstances[0].RuleOrder = []string{"enter"} },
		"unknown local order":   func(p *GameProject) { p.PrefabInstances[0].RuleOrder = []string{"enter", "unknown"} },
	} {
		t.Run(name, func(t *testing.T) {
			p := prefabCoreProject(t)
			edit(&p)
			if _, _, err := p.resolvePrefabProject(); err == nil {
				t.Fatal("invalid execution order accepted")
			}
		})
	}
}
