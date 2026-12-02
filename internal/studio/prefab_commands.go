package studioapp

import (
	"errors"
	"fmt"
	"strings"

	"golang.org/x/text/unicode/norm"
)

// Natural language opens the same native drafts as the content drawer. Rules
// and required external inputs remain explicit choices instead of guesses.
func (p GameProject) prefabCommand(prompt, selection string) (fields, bool, error) {
	text := norm.NFC.String(strings.TrimSpace(prompt))
	if strings.ContainsAny(text, "\r\n") {
		return nil, false, nil
	}
	intent := fields{"type": "prefabPrompt", "selection": selection, "levelId": p.ActiveLevelID}
	if text == "프리팹 저장" || text == "선택 계층을 프리팹으로 저장" {
		intent["action"] = "create"
	} else if name, ok := strings.CutSuffix(text, " 프리팹으로 저장"); ok {
		name = strings.TrimSpace(name)
		if !validName(name) {
			return nil, true, errors.New("프리팹 이름은 1~80자로 입력하세요.")
		}
		intent["action"], intent["name"] = "create", name
	} else if name, ok := strings.CutSuffix(text, " 프리팹 배치"); ok {
		name = strings.TrimSpace(name)
		id := ""
		for _, d := range p.Prefabs {
			if strings.EqualFold(norm.NFC.String(d.Name), name) {
				if id != "" {
					return nil, true, fmt.Errorf("%q 프리팹 이름이 겹칩니다. 콘텐츠 드로어에서 원본을 선택하세요.", name)
				}
				id = d.ID
			}
		}
		if id == "" {
			return nil, true, fmt.Errorf("%q 프리팹을 찾을 수 없습니다.", name)
		}
		intent["action"], intent["prefabId"] = "place", id
		return intent, true, nil
	} else {
		action := map[string]string{"프리팹 원본 적용": "apply", "선택한 프리팹 원본 적용": "apply", "프리팹 재정의 복원": "revert", "선택한 프리팹 재정의 복원": "revert", "프리팹 연결 해제": "unpack", "선택한 프리팹 연결 해제": "unpack"}[text]
		if action == "" {
			return nil, false, nil
		}
		intent["action"] = action
	}
	view, err := p.resolvePrefabLevel(p.ActiveLevelID)
	if err != nil {
		return nil, true, err
	}
	found := false
	for _, o := range view.Scene.Objects {
		if o.ID == selection {
			found = true
			break
		}
	}
	if !found {
		return nil, true, errors.New("프리팹 작업에 사용할 액터를 선택하세요.")
	}
	owner, owned := view.Objects[selection]
	if intent["action"] == "create" {
		if owned {
			return nil, true, errors.New("연결된 프리팹은 먼저 연결을 해제한 뒤 저장하세요.")
		}
	} else {
		if !owned {
			return nil, true, errors.New("프리팹에 연결된 액터를 선택하세요.")
		}
		intent["instanceId"] = owner.InstanceID
	}
	return intent, true, nil
}
