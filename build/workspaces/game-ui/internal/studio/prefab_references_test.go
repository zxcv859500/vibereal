package studioapp

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPrefabCoreReferenceWalkerRewritesOnlyTypedReferences(t *testing.T) {
	p := prefabCoreProject(t)
	d := p.Prefabs[0]
	d.Logic.Functions[0].Locals = []LogicLocal{{ID: "tmp", Name: "지역 값", Type: "number", Initial: json.RawMessage(`0`)}}
	d.Logic.Functions[0].Actions = append(d.Logic.Functions[0].Actions, LogicAction{Type: "set", Variable: "local:tmp", Value: json.RawMessage(`{"kind":"operation","op":"add","args":[{"kind":"variable","variable":"local:tmp"},{"kind":"variable","variable":"level:count"}]}`)}, LogicAction{Type: "message", Text: json.RawMessage(`{"kind":"literal","value":"sensor"}`)}, LogicAction{Type: "message", Text: json.RawMessage(`{"kind":"property","property":"actor.name","target":{"kind":"actor","actor":"sensor"}}`)})
	d.Logic.Rules[0].Conditions = []LogicCondition{{Variable: "level:count", Op: "gte", Value: json.RawMessage(`0`)}}
	d.Logic.Rules[0].Actions = append(d.Logic.Rules[0].Actions, LogicAction{Type: "if", Condition: json.RawMessage(`true`), Then: []LogicAction{{Type: "emit", Name: "pulse"}}, Else: []LogicAction{{Type: "portal", LevelID: "binding:exit"}}})
	refs, err := collectPrefabReferences(d.Objects, d.Logic)
	if err != nil {
		t.Fatal(err)
	}
	if !refs.Actors["sensor"] || !refs.Actors["binding:hero"] || !refs.Variables["level:count"] || refs.Variables["local:tmp"] || refs.Functions["shared"] || !refs.Functions["animate"] || !refs.Signals["pulse"] || refs.Signals["binding:task-name-is-literal"] || len(refs.Portals) != 2 {
		t.Fatalf("incorrect typed refs: %+v", refs)
	}
	objects, logic, err := remapPrefabReferences(d.Objects, d.Logic, prefabReferenceMapper(p.PrefabInstances[0].IDs, p.PrefabInstances[0].Bindings))
	if err != nil {
		t.Fatal(err)
	}
	if objects[1].ID != "sensor" || objects[1].ParentID != "a0_door" {
		t.Fatal("reference mapper must not change item identities")
	}
	actions := logic.Functions[0].Actions
	if actions[4].Variable != "local:tmp" || !strings.Contains(string(actions[4].Value), `"variable":"local:tmp"`) || !strings.Contains(string(actions[4].Value), `"variable":"level:a0_count"`) {
		t.Fatal("local references confused with level references")
	}
	if string(actions[5].Text) != `{"kind":"literal","value":"sensor"}` || !strings.Contains(string(actions[6].Text), `"actor":"a0_sensor"`) {
		t.Fatal("literal/property actor distinction lost")
	}
	if logic.Functions[0].Actions[3].Function != "shared" || logic.Functions[0].Actions[3].Arguments[0].Parameter != "who" {
		t.Fatal("shared function or parameter IDs rewritten")
	}
	nested := logic.Rules[0].Actions[len(logic.Rules[0].Actions)-1]
	if nested.Then[0].Name != "a0_pulse" || nested.Else[0].LevelID != "b" || nested.Else[0].ActorID != "arrival" {
		t.Fatal("nested branch references not rewritten")
	}
}
