package studioapp

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestGameUIQuestDataSaveAndReopenAcrossLevels(t *testing.T) {
	d, _ := desktopUIFixture(t, true)
	before := d.project.gameUIQuestData()
	data := append([]gameUIQuestVariable(nil), before...)
	data = append(data,
		gameUIQuestVariable{ID: "questStatus", Name: "퀘스트 상태", Type: "string", Initial: json.RawMessage(`"미수락"`), Options: []string{"미수락", "진행", "완료", "거절"}},
		gameUIQuestVariable{ID: "questLog", Name: "퀘스트 일지", Type: "stringList", Initial: json.RawMessage(`[]`)},
	)
	op := uiAuthoringOp(d, "gameUIQuestDataSet")
	op.UIQuestData = data
	packet, err := uiAuthoringPacket(t, d, op)
	if err != nil {
		t.Fatal("quest data save rejected", err)
	}
	assertUIReceipt(t, packet, d, op)
	if d.project.Version != 13 || len(d.undo) != 1 || len(d.project.gameUIQuestData()) != len(data) {
		t.Fatal("quest data was not persisted as one authoring transaction")
	}
	for _, level := range d.project.Levels {
		var quest, journal, local bool
		for _, variable := range level.Scene.Logic.Variables {
			switch variable.ID {
			case "questStatus":
				quest = variable.Scope == "game" && variable.Type == "string" && string(variable.Initial) == `"미수락"` && reflect.DeepEqual(variable.Options, []string{"미수락", "진행", "완료", "거절"})
			case "questLog":
				journal = gameUIStringListVariable(variable) && string(variable.Initial) == `[]`
			case "status":
				local = variable.Scope == "level"
			}
		}
		if !quest || !journal || !local || level.Scene.Version < 12 || level.Scene.Logic.Version < 8 {
			t.Fatalf("shared quest data or existing local data did not survive in level %s: %+v", level.ID, level.Scene)
		}
	}
	if choices := d.project.gameUIBindingOptions()["game"].([]gameUIBindingOption); len(choices) == 0 {
		t.Fatal("quest variable bindings disappeared")
	} else {
		found := false
		for _, choice := range choices {
			found = found || choice.Variable == "game:questLog" && choice.Type == "stringList"
		}
		if !found {
			t.Fatal("new journal variable is unavailable to screen bindings", choices)
		}
	}
	var reopened bool
	for _, variable := range d.project.gameUIQuestData() {
		reopened = reopened || variable.ID == "questLog" && variable.Type == "stringList"
	}
	if !reopened {
		t.Fatal("quest data was not available from the persisted project state")
	}
	if err := d.handle(desktopInput{Type: "undo"}); err != nil {
		t.Fatal(err)
	}
	for _, variable := range d.project.gameUIQuestData() {
		if variable.ID == "questLog" || variable.ID == "questStatus" {
			t.Fatal("project undo did not restore the prior quest data")
		}
	}
}

func TestGameUIQuestDataRejectsInvalidAndReferencedDeletionWithoutMutation(t *testing.T) {
	d, _ := desktopUIFixture(t, true)
	base := d.project.gameUIQuestData()
	valid := append([]gameUIQuestVariable(nil), base...)
	valid = append(valid, gameUIQuestVariable{ID: "questLog", Name: "퀘스트 일지", Type: "stringList", Initial: json.RawMessage(`[]`)})
	for _, test := range []struct {
		name string
		edit func([]gameUIQuestVariable) []gameUIQuestVariable
	}{
		{name: "duplicate ID", edit: func(data []gameUIQuestVariable) []gameUIQuestVariable { return append(data, data[0]) }},
		{name: "invalid id", edit: func(data []gameUIQuestVariable) []gameUIQuestVariable { data[0].ID = "bad:id"; return data }},
		{name: "bad JSON", edit: func(data []gameUIQuestVariable) []gameUIQuestVariable {
			data[0].Initial = json.RawMessage(`not-json`)
			return data
		}},
		{name: "wrong string list item", edit: func(data []gameUIQuestVariable) []gameUIQuestVariable {
			for i := range data {
				if data[i].ID == "questLog" {
					data[i].Initial = json.RawMessage(`[1]`)
				}
			}
			return data
		}},
		{name: "too many string list entries", edit: func(data []gameUIQuestVariable) []gameUIQuestVariable {
			for i := range data {
				if data[i].ID == "questLog" {
					data[i].Initial = json.RawMessage(`["1","2","3","4","5","6","7","8","9"]`)
				}
			}
			return data
		}},
		{name: "overlong string list entry", edit: func(data []gameUIQuestVariable) []gameUIQuestVariable {
			for i := range data {
				if data[i].ID == "questLog" {
					data[i].Initial = json.RawMessage(`[` + `"` + strings.Repeat("a", gameUIStringListMaxItemRunes+1) + `"` + `]`)
				}
			}
			return data
		}},
		{name: "unsupported type", edit: func(data []gameUIQuestVariable) []gameUIQuestVariable {
			for i := range data {
				if data[i].ID == "questLog" {
					data[i].Type = "actor"
					data[i].Initial = json.RawMessage(`null`)
				}
			}
			return data
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			unchanged := desktopUISnapshot(t, d)
			op := uiAuthoringOp(d, "gameUIQuestDataSet")
			op.UIQuestData = test.edit(append([]gameUIQuestVariable(nil), valid...))
			if _, err := uiAuthoringPacket(t, d, op); err == nil {
				t.Fatal("invalid quest data accepted")
			}
			unchanged()
		})
	}
	unchanged := desktopUISnapshot(t, d)
	op := uiAuthoringOp(d, "gameUIQuestDataSet")
	for _, variable := range base {
		if variable.ID != "coins" {
			op.UIQuestData = append(op.UIQuestData, variable)
		}
	}
	if _, err := uiAuthoringPacket(t, d, op); err == nil {
		t.Fatal("removed variable still used by a screen binding was deleted")
	}
	unchanged()
}

func TestGameUIQuestDataPacketIsStrictAndStaleProtected(t *testing.T) {
	d, _ := desktopUIFixture(t, true)
	packet := fields{"type": "gameUIQuestDataSet", "ipc": fields{"session": "s", "seq": 1}, "baseProjectRevision": d.projectRevision, "uiRequestId": "quest_data", "questData": []gameUIQuestVariable{{ID: "questLog", Name: "퀘스트 일지", Type: "stringList", Initial: json.RawMessage(`[]`)}}}
	if err := validateGameUICommandPacket(gameUITestJSON(t, packet), "gameUIQuestDataSet"); err != nil {
		t.Fatal("valid quest data packet rejected", err)
	}
	unknown := fields{}
	for key, value := range packet {
		unknown[key] = value
	}
	unknown["questData"] = []fields{{"id": "questLog", "name": "일지", "type": "stringList", "initial": []string{}, "extra": true}}
	if validateGameUICommandPacket(gameUITestJSON(t, unknown), "gameUIQuestDataSet") == nil {
		t.Fatal("unknown nested quest data field accepted")
	}
	unchanged := desktopUISnapshot(t, d)
	op := uiAuthoringOp(d, "gameUIQuestDataSet")
	op.BaseProjectRevision = "stale"
	op.UIQuestData = d.project.gameUIQuestData()
	if _, err := uiAuthoringPacket(t, d, op); err == nil {
		t.Fatal("stale quest data edit accepted")
	}
	unchanged()
}
