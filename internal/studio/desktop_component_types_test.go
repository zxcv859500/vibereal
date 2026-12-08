package studioapp

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestComponentTypeDesktopCommandIsStrict(t *testing.T) {
	d := projectFunctionDesktop(t, authoringProject())
	valid := gameUITestJSON(t, fields{"type": "componentTypesSet", "ipc": fields{"session": "s", "seq": 1},
		"baseProjectRevision": d.projectRevision, "componentTypesJSON": `[]`})
	if err := validateComponentTypeCommandPacket(valid, "componentTypesSet"); err != nil {
		t.Fatal("valid registry request rejected:", err)
	}
	for name, raw := range map[string][]byte{
		"unknown field":      append([]byte(`{"extra":true,`), valid[1:]...),
		"duplicate revision": bytes.Replace(valid, []byte(`"baseProjectRevision":`), []byte(`"baseProjectRevision":"old","baseProjectRevision":`), 1),
		"missing registry":   gameUITestJSON(t, fields{"type": "componentTypesSet", "ipc": fields{"session": "s", "seq": 1}, "baseProjectRevision": d.projectRevision}),
	} {
		t.Run(name, func(t *testing.T) {
			if err := validateComponentTypeCommandPacket(raw, "componentTypesSet"); err == nil {
				t.Fatal("ambiguous project type command accepted")
			}
		})
	}
	badInner := gameUITestJSON(t, fields{"type": "componentTypesSet", "ipc": fields{"session": "s", "seq": 1},
		"baseProjectRevision": d.projectRevision, "componentTypesJSON": `[{"id":"health","id":"other"}]`})
	if err := validateComponentTypeCommandPacket(badInner, "componentTypesSet"); err != nil {
		t.Fatal("string envelope should be structurally valid before inner JSON validation:", err)
	}
	var op desktopInput
	if err := json.Unmarshal(badInner, &op); err != nil {
		t.Fatal(err)
	}
	if err := d.setComponentTypes(op); err == nil || !strings.Contains(err.Error(), "중복") {
		t.Fatal("duplicate inner JSON key accepted:", err)
	}
	components := gameUITestJSON(t, fields{"type": "componentsSet", "ipc": fields{"session": "s", "seq": 1},
		"baseProjectRevision": d.projectRevision, "selection": "entity", "componentsJSON": `{"custom":{"health":{"current":1,"current":2,"tags":[]}}}`})
	if err := validateComponentTypeCommandPacket(components, "componentsSet"); err != nil {
		t.Fatal("component JSON lives in a string and is checked transactionally by the host:", err)
	}
}

func TestComponentTypeDesktopCommitInstanceAndAtomicRejection(t *testing.T) {
	p := authoringProject()
	p.Levels[0].Scene.Objects = append(p.Levels[0].Scene.Objects, Object{ID: "customEntity", Name: "데이터 엔티티", Type: "entity", X: 2, Scale: 1,
		Components: &Components{Render: &RenderComponent{Shape: "box"}}})
	d := projectFunctionDesktop(t, p)
	definitions, _ := json.Marshal([]ComponentTypeDefinition{componentTypeFixture()})
	if err := d.setComponentTypes(desktopInput{Type: "componentTypesSet", BaseProjectRevision: d.projectRevision, ComponentTypesJSON: string(definitions)}); err != nil {
		t.Fatal("type registry commit failed:", err)
	}
	if d.project.Version != gameComponentTypesVersion || len(d.project.ComponentTypes) != 1 || d.projectRevision == "initial" || len(d.undo) != 1 {
		t.Fatal("type declaration did not commit as a project format-17 transaction")
	}

	validValue := desktopInput{Type: "componentsSet", BaseProjectRevision: d.projectRevision, Selection: "customEntity",
		ComponentsJSON: `{"render":{"shape":"box"},"custom":{"health":{"current":25,"tags":["pickup"]}}}`}
	badCases := []struct {
		name string
		edit func(*desktopInput)
	}{
		{"duplicate value key", func(op *desktopInput) {
			op.ComponentsJSON = `{"render":{"shape":"box"},"custom":{"health":{"current":25,"current":26,"tags":[]}}}`
		}},
		{"wrong descriptor value", func(op *desktopInput) {
			op.ComponentsJSON = `{"render":{"shape":"box"},"custom":{"health":{"current":"many","tags":[]}}}`
		}},
		{"unknown component", func(op *desktopInput) {
			op.ComponentsJSON = `{"render":{"shape":"box"},"custom":{"missing":{"value":1}}}`
		}},
		{"stale revision", func(op *desktopInput) { op.BaseProjectRevision = "old" }},
	}
	for _, test := range badCases {
		t.Run(test.name, func(t *testing.T) {
			op := validValue
			test.edit(&op)
			unchanged := desktopUISnapshot(t, d)
			if err := d.setComponents(op); err == nil {
				t.Fatal("invalid custom component transaction accepted")
			}
			unchanged()
		})
	}
	if err := d.setComponents(validValue); err != nil {
		t.Fatal("valid custom component value rejected:", err)
	}
	var obj *Object
	for i := range d.project.Levels[0].Scene.Objects {
		if d.project.Levels[0].Scene.Objects[i].ID == "customEntity" {
			obj = &d.project.Levels[0].Scene.Objects[i]
			break
		}
	}
	if obj == nil || obj.Components == nil || string(obj.Components.Custom["health"]) != `{"current":25,"tags":["pickup"]}` {
		t.Fatal("custom component value was not committed to the authored entity")
	}
	before := bytes.Clone(d.document)
	unchanged := desktopUISnapshot(t, d)
	if err := d.setComponentTypes(desktopInput{Type: "componentTypesSet", BaseProjectRevision: d.projectRevision, ComponentTypesJSON: `[]`}); err == nil {
		t.Fatal("in-use custom component declaration was removed")
	}
	unchanged()
	if !bytes.Equal(before, d.document) {
		t.Fatal("failed deletion mutated persisted custom component data")
	}
}
