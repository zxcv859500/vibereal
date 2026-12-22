package studioapp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
)

type prefabReceipt struct {
	RequestID       string `json:"requestId"`
	Type            string `json:"type"`
	ProjectRevision string `json:"projectRevision"`
	Selection       string `json:"selection,omitempty"`
}

var prefabCommandFields = map[string][]string{
	"prefabCreate":        {"selection", "name", "prefabRuleIds", "prefabStateMachineIds", "upgradeLegacyLevels"},
	"prefabPlace":         {"prefabId", "prefabPlacement", "prefabBindings", "upgradeLegacyLevels"},
	"prefabUpdate":        {"prefabDefinition", "prefabInstanceBindings", "upgradeLegacyLevels"},
	"prefabBind":          {"instanceId", "prefabBindings"},
	"prefabRevert":        {"instanceId", "prefabOverrideIndices"},
	"prefabApply":         {"instanceId", "upgradeLegacyLevels"},
	"prefabUnpack":        {"instanceId"},
	"prefabVariantCreate": {"instanceId", "name"},
	"prefabDelete":        {"prefabId", "unpackInstances"},
}

func isPrefabCommand(kind string) bool { _, ok := prefabCommandFields[kind]; return ok }

func validatePrefabCommandPacket(raw []byte, kind string) error {
	fields, err := objectFields(raw)
	if err != nil {
		return err
	}
	allowed := map[string]bool{"type": true, "ipc": true, "baseProjectRevision": true, "levelId": true, "prefabRequestId": true}
	for _, key := range prefabCommandFields[kind] {
		allowed[key] = true
	}
	for key, value := range fields {
		if !allowed[key] {
			return fmt.Errorf("프리팹 명령 %s에는 %s 필드를 사용할 수 없습니다.", kind, key)
		}
		if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("프리팹 명령의 %s에는 null을 사용할 수 없습니다.", key)
		}
	}
	required := []string{"type", "ipc", "baseProjectRevision", "levelId", "prefabRequestId"}
	for _, key := range prefabCommandFields[kind] {
		if key != "upgradeLegacyLevels" && key != "prefabInstanceBindings" && key != "prefabStateMachineIds" && key != "unpackInstances" {
			required = append(required, key)
		}
	}
	for _, key := range required {
		if _, ok := fields[key]; !ok {
			return fmt.Errorf("프리팹 명령에 %s가 필요합니다.", key)
		}
	}
	if raw, ok := fields["prefabStateMachineIds"]; ok {
		var ids []*string
		if err := json.Unmarshal(raw, &ids); err != nil {
			return errors.New("프리팹 상태 머신 선택은 ID 문자열 배열이어야 합니다.")
		}
		for _, id := range ids {
			if id == nil || *id == "" {
				return errors.New("프리팹 상태 머신 ID는 비어 있을 수 없습니다.")
			}
		}
	}
	if raw, ok := fields["prefabOverrideIndices"]; ok {
		// encoding/json otherwise accepts null in []int as zero, turning an
		// invalid request into a real revert of the first override.
		var indices []*int
		if err := json.Unmarshal(raw, &indices); err != nil {
			return errors.New("복원할 재정의 번호는 0 이상의 정수 배열이어야 합니다.")
		}
		for _, index := range indices {
			if index == nil || *index < 0 {
				return errors.New("복원할 재정의 번호에는 null 대신 0 이상의 정수를 입력하세요.")
			}
		}
	}
	return nil
}

func (d *desktop) prefabNotice(raw []byte, message string) {
	var request struct {
		RequestID string `json:"prefabRequestId"`
	}
	_ = json.Unmarshal(raw, &request)
	notice := fields{"type": "notice", "message": message}
	if idPattern.MatchString(request.RequestID) {
		notice["prefabRequestId"] = request.RequestID
	}
	d.send(notice)
}

func (d *desktop) handlePrefab(op desktopInput) error {
	if !idPattern.MatchString(op.PrefabRequestID) || op.BaseProjectRevision == "" || op.LevelID == "" {
		return errors.New("프리팹 요청 ID·프로젝트 수정 번호·편집 레벨이 필요합니다.")
	}
	if op.BaseProjectRevision != d.projectRevision || op.LevelID != d.project.ActiveLevelID {
		return errors.New("프로젝트가 변경되었습니다. 초안을 보관하고 프리팹 창을 다시 열어 최신 내용을 확인하세요.")
	}
	next, selection, err := d.project.editPrefab(PrefabCommand{Type: op.Type, LevelID: op.LevelID, Selection: op.Selection, Name: op.Name, PrefabID: op.PrefabID, InstanceID: op.InstanceID, Definition: op.PrefabDefinition, Placement: op.PrefabPlacement, Bindings: op.PrefabBindings, RuleIDs: op.PrefabRuleIDs, StateMachineIDs: op.PrefabStateMachineIDs, OverrideIndices: op.PrefabOverrideIndices, InstanceBindings: op.PrefabInstanceBindings, UpgradeLegacyLevels: op.UpgradeLegacyLevels, UnpackInstances: op.UnpackInstances})
	if err != nil {
		return err
	}
	raw, err := next.portable()
	if err != nil {
		return err
	}
	d.prefabReceipt = &prefabReceipt{RequestID: op.PrefabRequestID, Type: op.Type, Selection: selection}
	defer func() { d.prefabReceipt = nil }()
	if bytes.Equal(raw, d.document) {
		d.state("프리팹 변경 사항이 없습니다.")
		return nil
	}
	return d.commit(next, "프리팹 변경 사항을 저장했습니다.", op.Type)
}

func (p GameProject) prefabState(levelID string, views map[string]PrefabLevelView) fields {
	definitions, instances := p.Prefabs, p.PrefabInstances
	if definitions == nil {
		definitions = []PrefabDefinition{}
	}
	if instances == nil {
		instances = []PrefabInstance{}
	}
	usage := []fields{}
	options := map[string]fields{}
	for _, level := range p.Levels {
		view := views[level.ID]
		actors, variables, signals := []fields{}, []fields{}, []fields{}
		for _, object := range view.Scene.Objects {
			capabilities := []string{}
			for _, name := range actorRequirements {
				if objectActorType(object).Capabilities[name] {
					capabilities = append(capabilities, name)
				}
			}
			actors = append(actors, fields{"id": object.ID, "name": object.Name, "capabilities": capabilities})
		}
		if logic := view.Scene.Logic; logic != nil {
			for _, v := range logic.Variables {
				choices := v.Options
				if choices == nil {
					choices = []string{}
				}
				variables = append(variables, fields{"key": v.key(), "name": v.Name, "type": v.Type, "options": choices})
			}
			types := map[string]string{}
			for _, s := range logic.Signals {
				types[s.Name] = s.Type
			}
			// This is a resolved level, not a prefab definition. Its ordinary
			// signals can legally start with "binding:"; do not interpret their
			// names as definition-local input placeholders.
			refs, _ := collectPrefabReferences(nil, logic)
			for name := range refs.Signals {
				if _, declared := types[name]; !declared {
					types[name] = "none"
				}
			}
			names := make([]string, 0, len(types))
			for name := range types {
				names = append(names, name)
			}
			sort.Strings(names)
			for _, name := range names {
				signals = append(signals, fields{"name": name, "type": types[name]})
			}
		}
		options[level.ID] = fields{"actors": actors, "variables": variables, "signals": signals}
	}
	for _, in := range instances {
		definition := p.prefabDefinition(in.PrefabID)
		level := p.level(in.LevelID)
		if definition == nil || level == nil {
			continue
		}
		rootID := in.IDs.Objects[definition.RootID]
		rootName := rootID
		for _, o := range views[in.LevelID].Scene.Objects {
			if o.ID == rootID {
				rootName = o.Name
				break
			}
		}
		count := len(in.Overrides)
		if in.RuleOrder != nil {
			count++
		}
		legacy := level.Scene.Logic != nil && level.Scene.Logic.Version < 3
		usage = append(usage, fields{"prefabId": in.PrefabID, "instanceId": in.ID, "levelId": in.LevelID, "levelName": level.Scene.Name, "rootId": rootID, "rootName": rootName, "overrideCount": count, "legacyLogic": legacy})
	}
	view := views[levelID]
	return fields{"prefabs": definitions, "prefabInstances": instances, "prefabUsage": usage, "prefabSpawnUsage": p.prefabSpawnUsage(), "prefabBindingOptions": options, "prefabOwners": fields{"objects": view.Objects, "variables": view.Variables, "rules": view.Rules, "functions": view.Functions, "signals": view.Signals}}
}
