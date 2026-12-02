package studioapp

import (
	"bytes"
	"testing"

	"golang.org/x/text/unicode/norm"
)

func TestPrefabNaturalCommandsOpenDraftWithoutEditingProject(t *testing.T) {
	p := prefabCoreProject(t)
	before, err := p.portable()
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		prompt, selection, action, prefab, instance, name string
	}{
		{"문 프리팹으로 저장", "arrival", "create", "", "", "문"},
		{"프리팹 저장", "arrival", "create", "", "", ""},
		{norm.NFD.String("문과 감지기 프리팹 배치"), "", "place", "door-kit", "", ""},
		{"프리팹 원본 적용", "a0_sensor", "apply", "", "a0", ""},
		{"프리팹 재정의 복원", "a0_door", "revert", "", "a0", ""},
		{"프리팹 연결 해제", "a0_sensor", "unpack", "", "a0", ""},
	} {
		t.Run(test.prompt, func(t *testing.T) {
			intent, handled, err := p.prefabCommand(test.prompt, test.selection)
			if err != nil || !handled || intent["type"] != "prefabPrompt" || intent["action"] != test.action || intent["levelId"] != "a" || intent["selection"] != test.selection {
				t.Fatal("wrong draft intent", intent, handled, err)
			}
			for key, expected := range map[string]string{"prefabId": test.prefab, "instanceId": test.instance, "name": test.name} {
				if expected != "" && intent[key] != expected || expected == "" && intent[key] != nil {
					t.Fatal("wrong optional draft field", key, intent)
				}
			}
		})
	}
	for _, test := range [][2]string{{"프리팹 저장", "a0_door"}, {"프리팹 원본 적용", "arrival"}, {"프리팹 연결 해제", "missing"}, {"없는 원본 프리팹 배치", ""}} {
		if _, handled, err := p.prefabCommand(test[0], test[1]); !handled || err == nil {
			t.Fatal("invalid prefab request did not return a local error", test)
		}
	}
	for _, prompt := range []string{"문을 파랗게", "프리팹 저장\n다른 작업"} {
		if _, handled, err := p.prefabCommand(prompt, "arrival"); handled || err != nil {
			t.Fatal("unrelated/multiple intent intercepted", prompt)
		}
	}
	after, _ := p.portable()
	if !bytes.Equal(before, after) {
		t.Fatal("opening or rejecting a native draft changed authoring data")
	}
	duplicate := p.Prefabs[0]
	duplicate.ID = "other-kit"
	p.Prefabs = append(p.Prefabs, duplicate)
	if _, handled, err := p.prefabCommand("문과 감지기 프리팹 배치", ""); !handled || err == nil {
		t.Fatal("ambiguous source name silently chose a definition")
	}
}
