package studioapp

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
)

func prefabNestedMemberID(instanceID, kind, sourceID string) string {
	digest := sha256.Sum256([]byte(instanceID + "\x00" + kind + "\x00" + sourceID))
	return "nested_" + hex.EncodeToString(digest[:8])
}

func prefabNestedStateMachineID(instanceID, sourceID string) string {
	digest := sha256.Sum256([]byte(instanceID + "\x00machine\x00" + sourceID))
	return "n" + hex.EncodeToString(digest[:7])
}

func prefabNestedVariableKey(instanceID string, source LogicVariable, objectIDs map[string]string) (string, error) {
	local := prefabNestedMemberID(instanceID, "variable", source.ID)
	switch source.Scope {
	case "level":
		return "level:" + local, nil
	case "entity":
		owner := objectIDs[source.Owner]
		if owner == "" {
			return "", fmt.Errorf("중첩 프리팹 변수 %s의 소유 액터를 찾을 수 없습니다.", source.key())
		}
		return "entity:" + owner + ":" + local, nil
	default:
		return "", fmt.Errorf("중첩 프리팹은 %s 범위 변수를 소유할 수 없습니다.", source.Scope)
	}
}

// expandPrefabDefinition resolves the nested composition to the same flat
// identity space used by ordinary prefab instances and exported levels.
func expandPrefabDefinition(id string, definitions map[string]PrefabDefinition, active map[string]bool, depth int) (PrefabDefinition, error) {
	remaining := maxPrefabObjects
	return expandPrefabDefinitionWithBudget(id, definitions, active, depth, &remaining)
}

func expandPrefabDefinitionWithBudget(id string, definitions map[string]PrefabDefinition, active map[string]bool, depth int, remaining *int) (PrefabDefinition, error) {
	d, ok := definitions[id]
	if !ok {
		return PrefabDefinition{}, fmt.Errorf("중첩 프리팹 원본 %q를 찾을 수 없습니다.", id)
	}
	if active[id] {
		return PrefabDefinition{}, fmt.Errorf("프리팹 중첩에 순환 참조가 있습니다 (%s).", id)
	}
	if depth > maxPrefabDepth {
		return PrefabDefinition{}, errors.New("프리팹 중첩 깊이는 8단계까지입니다.")
	}
	if d.VariantOf != "" {
		active[id] = true
		defer delete(active, id)
		parent, err := expandPrefabDefinitionWithBudget(d.VariantOf, definitions, active, depth+1, remaining)
		if err != nil {
			return PrefabDefinition{}, fmt.Errorf("프리팹 변형 %s의 부모 원본: %w", d.Name, err)
		}
		if len(d.Objects) != 0 || d.Logic != nil || len(d.Nested) != 0 || d.RootID != parent.RootID || !reflect.DeepEqual(d.Inputs, parent.Inputs) {
			return PrefabDefinition{}, fmt.Errorf("프리팹 변형 %s에는 부모와 같은 입력·루트만 두고 객체·동작·하위 프리팹을 직접 저장할 수 없습니다.", d.Name)
		}
		out := parent
		out.ID, out.Name = d.ID, d.Name
		out.VariantOf, out.Overrides, out.RuleOrder = "", nil, nil
		patches := d.Overrides
		if patches == nil {
			patches = []PrefabOverride{}
		}
		for _, patch := range patches {
			if patch.Remove && len(patch.Path) == 0 && patch.Kind == "object" && patch.SourceID == parent.RootID {
				return PrefabDefinition{}, errors.New("프리팹 변형에서 루트 객체를 제거할 수 없습니다.")
			}
		}
		objects := clonePrefabScene(Scene{Objects: parent.Objects}).Objects
		logic := cloneLogic(parent.Logic)
		removed, err := applyPrefabOverrides(parent, PrefabInstance{Overrides: patches}, &objects, logic)
		if err != nil {
			return PrefabDefinition{}, fmt.Errorf("프리팹 변형 %s의 재정의: %w", d.Name, err)
		}
		out.Objects = slices.DeleteFunc(objects, func(o Object) bool { return removed["object\x00"+o.ID] })
		if logic != nil {
			logic.Variables = slices.DeleteFunc(logic.Variables, func(v LogicVariable) bool { return removed["variable\x00"+v.key()] })
			logic.Rules = slices.DeleteFunc(logic.Rules, func(v LogicRule) bool { return removed["rule\x00"+v.ID] })
			logic.Functions = slices.DeleteFunc(logic.Functions, func(v LogicFunction) bool { return removed["function\x00"+v.ID] })
			logic.Signals = slices.DeleteFunc(logic.Signals, func(v LogicSignal) bool { return removed["signal\x00"+v.Name] })
			logic.StateMachines = slices.DeleteFunc(logic.StateMachines, func(v LogicStateMachine) bool { return removed["stateMachine\x00"+v.ID] })
			if d.RuleOrder != nil {
				order := reconcilePrefabRuleOrder(d.RuleOrder, PrefabDefinition{Logic: logic})
				byID := make(map[string]LogicRule, len(logic.Rules))
				for _, rule := range logic.Rules {
					byID[rule.ID] = rule
				}
				logic.Rules = make([]LogicRule, 0, len(order))
				for _, ruleID := range order {
					if rule, ok := byID[ruleID]; ok {
						logic.Rules = append(logic.Rules, rule)
					}
				}
			}
			out.Logic = logic
		} else if d.RuleOrder != nil && len(d.RuleOrder) != 0 {
			return PrefabDefinition{}, errors.New("동작이 없는 프리팹 변형에는 규칙 순서를 지정할 수 없습니다.")
		}
		return out, nil
	}
	if len(d.Objects) > *remaining {
		return PrefabDefinition{}, fmt.Errorf("중첩 프리팹의 전체 액터는 %d개까지입니다.", maxPrefabObjects)
	}
	*remaining -= len(d.Objects)
	active[id] = true
	defer delete(active, id)
	out := clonePrefabs([]PrefabDefinition{d})[0]
	out.Nested = nil
	for _, nested := range d.Nested {
		child, err := expandPrefabDefinitionWithBudget(nested.PrefabID, definitions, active, depth+1, remaining)
		if err != nil {
			return PrefabDefinition{}, err
		}
		childIDs, err := prefabIdentityIDs(child)
		if err != nil {
			return PrefabDefinition{}, err
		}
		objectIDs := map[string]string{}
		for source := range childIDs.Objects {
			objectIDs[source] = prefabNestedMemberID(nested.ID, "object", source)
		}
		variableIDs := map[string]string{}
		for _, variable := range child.LogicVariables() {
			key, keyErr := prefabNestedVariableKey(nested.ID, variable, objectIDs)
			if keyErr != nil {
				return PrefabDefinition{}, keyErr
			}
			variableIDs[variable.key()] = key
		}
		ruleIDs, functionIDs, signalIDs, machineIDs := map[string]string{}, map[string]string{}, map[string]string{}, map[string]string{}
		if child.Logic != nil {
			for _, rule := range child.Logic.Rules {
				ruleIDs[rule.ID] = prefabNestedMemberID(nested.ID, "rule", rule.ID)
			}
			for _, function := range child.Logic.Functions {
				functionIDs[function.ID] = prefabNestedMemberID(nested.ID, "function", function.ID)
			}
			for _, signal := range child.Logic.Signals {
				signalIDs[signal.Name] = prefabNestedMemberID(nested.ID, "signal", signal.Name)
			}
			for _, machine := range child.Logic.StateMachines {
				machineIDs[machine.ID] = prefabNestedStateMachineID(nested.ID, machine.ID)
			}
		}
		mapper := PrefabReferenceMapper{
			Actor: func(value string) (string, error) {
				if mapped := objectIDs[value]; mapped != "" {
					return mapped, nil
				}
				if value == nested.ParentID {
					return value, nil
				}
				return "", fmt.Errorf("중첩 프리팹 액터 참조 %q가 내부 원본에 없습니다.", value)
			},
			Variable: func(value string) (string, error) {
				if mapped := variableIDs[value]; mapped != "" {
					return mapped, nil
				}
				return "", fmt.Errorf("중첩 프리팹 변수 참조 %q가 내부 원본에 없습니다.", value)
			},
			Signal: func(value string) (string, error) {
				if mapped := signalIDs[value]; mapped != "" {
					return mapped, nil
				}
				return "", fmt.Errorf("중첩 프리팹 신호 참조 %q가 내부 원본에 없습니다.", value)
			},
			Function: func(value string) (string, error) {
				if mapped := functionIDs[value]; mapped != "" {
					return mapped, nil
				}
				return value, nil // Project-scoped functions keep their project identity.
			},
			StateMachine: func(value string) (string, error) {
				if mapped := machineIDs[value]; mapped != "" {
					return mapped, nil
				}
				return "", fmt.Errorf("중첩 프리팹 상태 머신 %q가 내부 원본에 없습니다.", value)
			},
			Portal: func(portal Portal) (Portal, error) {
				if portal.ActorID != "" {
					if mapped := objectIDs[portal.ActorID]; mapped != "" {
						portal.ActorID = mapped
					} else if portal.ActorID == nested.ParentID {
						// The containing object is the only external actor capability.
					} else {
						return Portal{}, fmt.Errorf("중첩 프리팹 포탈 액터 %q가 내부 원본에 없습니다.", portal.ActorID)
					}
				}
				return portal, nil
			},
		}
		objects := clonePrefabScene(Scene{Objects: child.Objects}).Objects
		for i := range objects {
			if objects[i].ID == child.RootID {
				objects[i].ParentID = nested.ParentID
				objects[i].X, objects[i].Y, objects[i].Z = nested.Placement.X, nested.Placement.Y, nested.Placement.Z
				objects[i].Scale = nested.Placement.Scale
				objects[i].Rotation = nested.Placement.Rotation
				objects[i].Scale3 = nested.Placement.Scale3
			}
		}
		objects, logic, err := remapPrefabReferences(objects, child.Logic, mapper)
		if err != nil {
			return PrefabDefinition{}, err
		}
		for i := range objects {
			objects[i].ID = objectIDs[objects[i].ID]
			if objects[i].ID == "" {
				return PrefabDefinition{}, errors.New("중첩 프리팹 객체 ID를 다시 매핑할 수 없습니다.")
			}
		}
		out.Objects = append(out.Objects, objects...)
		if logic != nil {
			for i := range logic.Variables {
				if err := setPrefabVariableKey(&logic.Variables[i], variableIDs[child.Logic.Variables[i].key()]); err != nil {
					return PrefabDefinition{}, err
				}
			}
			for i := range logic.Rules {
				logic.Rules[i].ID = ruleIDs[child.Logic.Rules[i].ID]
			}
			for i := range logic.Functions {
				logic.Functions[i].ID = functionIDs[child.Logic.Functions[i].ID]
			}
			for i := range logic.Signals {
				logic.Signals[i].Name = signalIDs[child.Logic.Signals[i].Name]
			}
			for i := range logic.StateMachines {
				logic.StateMachines[i].ID = machineIDs[child.Logic.StateMachines[i].ID]
			}
			if out.Logic == nil {
				out.Logic = &GameplayLogic{Version: logic.Version, Variables: []LogicVariable{}, Rules: []LogicRule{}, Functions: []LogicFunction{}, Signals: []LogicSignal{}}
				if logic.Version >= 9 {
					out.Logic.StateMachines = []LogicStateMachine{}
				}
			}
			out.Logic.Version = max(out.Logic.Version, logic.Version)
			out.Logic.Variables = append(out.Logic.Variables, logic.Variables...)
			out.Logic.Rules = append(out.Logic.Rules, logic.Rules...)
			out.Logic.Functions = append(out.Logic.Functions, logic.Functions...)
			out.Logic.Signals = append(out.Logic.Signals, logic.Signals...)
			out.Logic.StateMachines = append(out.Logic.StateMachines, logic.StateMachines...)
		}
	}
	return out, nil
}

func (d PrefabDefinition) LogicVariables() []LogicVariable {
	if d.Logic == nil {
		return nil
	}
	return d.Logic.Variables
}

func prefabEmptyIDs() PrefabIDs {
	return PrefabIDs{Objects: map[string]string{}, Variables: map[string]string{}, Rules: map[string]string{}, Functions: map[string]string{}, Signals: map[string]string{}, StateMachines: map[string]string{}}
}
func prefabEmptyBindings() PrefabBindings {
	return PrefabBindings{map[string]string{}, map[string]string{}, map[string]string{}, map[string]Portal{}}
}
func prefabIdentityIDs(d PrefabDefinition) (PrefabIDs, error) {
	ids := prefabEmptyIDs()
	for _, o := range d.Objects {
		if _, ok := ids.Objects[o.ID]; ok {
			return ids, fmt.Errorf("중복 프리팹 액터 ID %q입니다.", o.ID)
		}
		ids.Objects[o.ID] = o.ID
	}
	if d.Logic != nil {
		for _, v := range d.Logic.Variables {
			if _, ok := ids.Variables[v.key()]; ok {
				return ids, fmt.Errorf("중복 프리팹 변수 %q입니다.", v.key())
			}
			ids.Variables[v.key()] = v.key()
		}
		for _, r := range d.Logic.Rules {
			if _, ok := ids.Rules[r.ID]; ok {
				return ids, fmt.Errorf("중복 프리팹 규칙 %q입니다.", r.ID)
			}
			ids.Rules[r.ID] = r.ID
		}
		for _, f := range d.Logic.Functions {
			if _, ok := ids.Functions[f.ID]; ok {
				return ids, fmt.Errorf("중복 프리팹 함수 %q입니다.", f.ID)
			}
			ids.Functions[f.ID] = f.ID
		}
		for _, machine := range d.Logic.StateMachines {
			if _, ok := ids.StateMachines[machine.ID]; ok {
				return ids, fmt.Errorf("중복 프리팹 상태 머신 %q입니다.", machine.ID)
			}
			ids.StateMachines[machine.ID] = machine.ID
		}
	}
	names, err := prefabSignalNames(d.Logic)
	if err != nil {
		return ids, err
	}
	for _, name := range names {
		ids.Signals[name] = name
	}
	return ids, nil
}

func (p GameProject) validatePrefabDefinitions() error {
	if p.Version < 11 {
		if p.Prefabs != nil || p.PrefabInstances != nil || p.PrefabRuleOrders != nil {
			return fmt.Errorf("프리팹 저장에는 프로젝트 형식 11이 필요합니다.")
		}
		return nil
	}
	if !validGameProjectCoreVersion(p.Version) || p.Prefabs == nil || p.PrefabInstances == nil || p.PrefabRuleOrders == nil {
		return fmt.Errorf("프로젝트 형식 11에는 prefabs·prefabInstances 배열과 prefabRuleOrders 객체가 필요합니다.")
	}
	if len(p.Prefabs) > maxPrefabDefinitions || len(p.PrefabInstances) > maxPrefabInstances {
		return fmt.Errorf("프리팹 정의는 %d개, 인스턴스는 %d개까지입니다 (현재 %d개, %d개).", maxPrefabDefinitions, maxPrefabInstances, len(p.Prefabs), len(p.PrefabInstances))
	}
	encoded, err := json.Marshal(p.Prefabs)
	if err != nil {
		return err
	}
	if len(encoded) > maxPrefabDefinitionBytes {
		return fmt.Errorf("프리팹 정의 전체는 %d바이트까지입니다 (현재 %d바이트).", maxPrefabDefinitionBytes, len(encoded))
	}
	catalog, err := indexAssets(p.Assets)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	definitions := map[string]PrefabDefinition{}
	for _, d := range p.Prefabs {
		if seen[d.ID] {
			return fmt.Errorf("프리팹 ID %q가 중복되었습니다.", d.ID)
		}
		seen[d.ID] = true
		definitions[d.ID] = d
		if d.VariantOf != "" {
			if err := validatePrefabVariantHeader(d); err != nil {
				return fmt.Errorf("프리팹 변형 %s: %w", d.Name, err)
			}
			continue
		}
		if err := validatePrefabDefinition(d, catalog, p.ProjectFunctions, p.authoringContext()); err != nil {
			return fmt.Errorf("프리팹 %s: %w", d.Name, err)
		}
	}
	if err := validatePrefabComposition(definitions); err != nil {
		return err
	}
	for _, d := range p.Prefabs {
		expanded, err := expandPrefabDefinition(d.ID, definitions, map[string]bool{}, 1)
		if err != nil {
			return fmt.Errorf("프리팹 %s: %w", d.Name, err)
		}
		if err := validatePrefabDefinition(expanded, catalog, p.ProjectFunctions, p.authoringContext()); err != nil {
			return fmt.Errorf("프리팹 %s의 펼친 구성: %w", d.Name, err)
		}
	}
	for levelID, slots := range p.PrefabRuleOrders {
		if p.level(levelID) == nil || slots == nil {
			return fmt.Errorf("프리팹 규칙 순서의 레벨 %q를 찾을 수 없거나 순서 배열이 없습니다.", levelID)
		}
	}
	instances := map[string]bool{}
	levels := map[string]int{}
	for _, in := range p.PrefabInstances {
		if !idPattern.MatchString(in.ID) || instances[in.ID] || !idPattern.MatchString(in.LevelID) || !seen[in.PrefabID] || p.level(in.LevelID) == nil {
			return fmt.Errorf("프리팹 인스턴스 %q의 ID·레벨·원본을 확인하세요.", in.ID)
		}
		instances[in.ID] = true
		levels[in.LevelID]++
		if levels[in.LevelID] > maxPrefabLevelInstances {
			return fmt.Errorf("레벨 %s의 프리팹은 %d개까지입니다 (현재 %d개).", in.LevelID, maxPrefabLevelInstances, levels[in.LevelID])
		}
	}
	return nil
}

func (p GameProject) expandedPrefabDefinition(prefabID string) (PrefabDefinition, error) {
	definitions := make(map[string]PrefabDefinition, len(p.Prefabs))
	for _, definition := range p.Prefabs {
		definitions[definition.ID] = definition
	}
	return expandPrefabDefinition(prefabID, definitions, map[string]bool{}, 1)
}

func validatePrefabVariantHeader(d PrefabDefinition) error {
	if !idPattern.MatchString(d.ID) || !idPattern.MatchString(d.RootID) || !validName(d.Name) {
		return fmt.Errorf("변형 ID·이름·루트를 확인하세요.")
	}
	if d.Objects == nil || len(d.Objects) != 0 || d.Logic != nil || len(d.Nested) != 0 {
		return fmt.Errorf("변형에는 객체·동작·하위 프리팹을 직접 저장할 수 없습니다.")
	}
	if d.Inputs.Actors == nil || d.Inputs.Variables == nil || d.Inputs.Signals == nil || d.Inputs.Portals == nil {
		return fmt.Errorf("변형의 입력 머리글에는 네 종류의 배열이 모두 필요합니다.")
	}
	if len(d.Overrides) > maxPrefabOverrides {
		return fmt.Errorf("프리팹 변형 재정의는 %d개 이하의 배열이어야 합니다.", maxPrefabOverrides)
	}
	if d.RuleOrder != nil {
		seen := map[string]bool{}
		for _, ruleID := range d.RuleOrder {
			if !idPattern.MatchString(ruleID) || seen[ruleID] {
				return fmt.Errorf("규칙 순서에 잘못되거나 중복된 ID가 있습니다.")
			}
			seen[ruleID] = true
		}
	}
	return nil
}

func validatePrefabComposition(definitions map[string]PrefabDefinition) error {
	for _, d := range definitions {
		if d.VariantOf != "" {
			parent, ok := definitions[d.VariantOf]
			if !ok || d.VariantOf == d.ID {
				return fmt.Errorf("프리팹 변형 %s의 부모 원본 %q를 찾을 수 없습니다.", d.Name, d.VariantOf)
			}
			if len(d.Objects) != 0 || d.Logic != nil || len(d.Nested) != 0 {
				return fmt.Errorf("프리팹 변형 %s는 부모 자료를 직접 복사하지 않습니다.", d.Name)
			}
			if d.RootID != parent.RootID || !reflect.DeepEqual(d.Inputs, parent.Inputs) {
				return fmt.Errorf("프리팹 변형 %s의 루트와 입력은 부모 원본을 따라야 합니다.", d.Name)
			}
			if len(d.Overrides) > maxPrefabOverrides {
				return fmt.Errorf("프리팹 변형 재정의는 %d개 이하의 배열이어야 합니다.", maxPrefabOverrides)
			}
			if d.RuleOrder != nil {
				seen := map[string]bool{}
				for _, ruleID := range d.RuleOrder {
					if !idPattern.MatchString(ruleID) || seen[ruleID] {
						return fmt.Errorf("프리팹 변형 %s의 규칙 순서에 잘못되거나 중복된 ID가 있습니다.", d.Name)
					}
					seen[ruleID] = true
				}
			}
		} else if d.Overrides != nil || d.RuleOrder != nil {
			return fmt.Errorf("일반 프리팹 %s에는 변형 재정의나 변형 규칙 순서를 저장할 수 없습니다.", d.Name)
		}
		seen := map[string]bool{}
		for _, nested := range d.Nested {
			if !idPattern.MatchString(nested.ID) || seen[nested.ID] || !idPattern.MatchString(nested.PrefabID) || nested.ParentID == "" {
				return fmt.Errorf("프리팹 %s의 하위 프리팹 ID·부모를 확인하세요.", d.Name)
			}
			if nested.Placement.ParentID != "" {
				return fmt.Errorf("하위 프리팹 인스턴스 %s의 배치에는 parentId를 넣을 수 없습니다.", nested.ID)
			}
			seen[nested.ID] = true
			child, ok := definitions[nested.PrefabID]
			if !ok {
				return fmt.Errorf("프리팹 %s가 참조하는 하위 원본 %q가 없습니다.", d.Name, nested.PrefabID)
			}
			if len(child.Inputs.Actors)+len(child.Inputs.Variables)+len(child.Inputs.Signals)+len(child.Inputs.Portals) != 0 {
				return fmt.Errorf("중첩 프리팹 %s에는 외부 입력이 있는 원본을 연결할 수 없습니다.", child.Name)
			}
			parentExists := false
			for _, object := range d.Objects {
				if object.ID == nested.ParentID {
					parentExists = true
					break
				}
			}
			if !parentExists {
				return fmt.Errorf("프리팹 %s의 하위 인스턴스 %s가 연결할 부모 액터 %q가 없습니다.", d.Name, nested.ID, nested.ParentID)
			}
			placement := Object{ID: "nested", Name: "nested", Type: "entity", X: nested.Placement.X, Y: nested.Placement.Y, Z: nested.Placement.Z, Scale: nested.Placement.Scale, Rotation: nested.Placement.Rotation, Scale3: nested.Placement.Scale3}
			if _, err := (Scene{Objects: []Object{placement}}).worldTransforms(); err != nil {
				return fmt.Errorf("프리팹 %s의 하위 인스턴스 %s 배치: %w", d.Name, nested.ID, err)
			}
		}
	}
	active, heights := map[string]bool{}, map[string]int{}
	var height func(string) (int, error)
	height = func(id string) (int, error) {
		if active[id] {
			return 0, fmt.Errorf("프리팹 중첩에 순환 참조가 있습니다 (%s).", id)
		}
		if value, ok := heights[id]; ok {
			return value, nil
		}
		active[id] = true
		value := 1
		for _, nested := range definitions[id].Nested {
			childHeight, err := height(nested.PrefabID)
			if err != nil {
				return 0, err
			}
			value = max(value, childHeight+1)
		}
		if parentID := definitions[id].VariantOf; parentID != "" {
			parentHeight, err := height(parentID)
			if err != nil {
				return 0, err
			}
			value = max(value, parentHeight+1)
		}
		delete(active, id)
		if value > maxPrefabDepth {
			return 0, errors.New("프리팹 중첩 깊이는 8단계까지입니다.")
		}
		heights[id] = value
		return value, nil
	}
	for id := range definitions {
		if _, err := height(id); err != nil {
			return err
		}
	}
	return nil
}

func validatePrefabDefinition(d PrefabDefinition, catalog assetCatalog, functions []LogicFunction, contexts ...*AuthoringContext) error {
	var authoring *AuthoringContext
	if len(contexts) > 0 {
		authoring = contexts[0]
	}
	encoded, err := json.Marshal(d)
	if err != nil {
		return err
	}
	var strict PrefabDefinition
	if err := json.Unmarshal(encoded, &strict); err != nil {
		return err
	}
	if !idPattern.MatchString(d.ID) || !idPattern.MatchString(d.RootID) || !validName(d.Name) || len(d.Objects) < 1 || len(d.Objects) > maxPrefabObjects {
		return fmt.Errorf("원본 ID·이름·루트와 액터 수(1~%d)를 확인하세요.", maxPrefabObjects)
	}
	if d.Logic != nil && d.Logic.Version != 6 && !(authoring != nil && authoring.ProjectVersion >= 12 && d.Logic.Version == 7) && !(authoring != nil && authoring.ProjectVersion >= 13 && d.Logic.Version >= 8 && d.Logic.Version <= 18) {
		return fmt.Errorf("프리팹 동작은 행동 형식 6~17이어야 합니다.")
	}
	if d.Logic != nil && (len(d.Logic.Variables) > 128 || len(d.Logic.Signals) > 32) {
		return fmt.Errorf("프리팹 원본의 변수는 128개, 타입 신호 선언은 32개까지입니다.")
	}

	if d.Inputs.Actors == nil || d.Inputs.Variables == nil || d.Inputs.Signals == nil || d.Inputs.Portals == nil {
		return fmt.Errorf("액터·변수·신호·포탈 입력 배열이 모두 필요합니다.")
	}
	if len(d.Inputs.Actors) > maxPrefabInputs || len(d.Inputs.Variables) > maxPrefabInputs || len(d.Inputs.Signals) > maxPrefabInputs || len(d.Inputs.Portals) > maxPrefabInputs {
		return fmt.Errorf("입력은 종류별 %d개까지입니다.", maxPrefabInputs)
	}
	ids, err := prefabIdentityIDs(d)
	if err != nil {
		return err
	}
	if _, ok := ids.Objects[d.RootID]; !ok {
		return fmt.Errorf("프리팹 루트 %q를 찾을 수 없습니다.", d.RootID)
	}
	roots := 0
	for _, o := range d.Objects {
		if o.ParentID == "" {
			roots++
			if o.ID != d.RootID {
				return fmt.Errorf("프리팹의 모든 액터는 지정한 루트의 자손이어야 합니다.")
			}
		}
		if o.ID == d.RootID && (o.ParentID != "" || o.X != 0 || o.Y != 0 || o.Z != 0 || o.Scale != 1 || o.Rotation != nil || o.Scale3 != nil) {
			return fmt.Errorf("프리팹 루트 배치는 인스턴스가 소유합니다. 원본 루트는 항등 변환이어야 합니다.")
		}
		if err := validatePrefabObject(o, catalog, authoring); err != nil {
			return err
		}
	}
	if roots != 1 {
		return fmt.Errorf("프리팹에는 루트가 정확히 하나 필요합니다.")
	}
	if len(d.Nested) > maxPrefabObjects {
		return fmt.Errorf("프리팹 하위 인스턴스는 %d개까지입니다.", maxPrefabObjects)
	}
	nestedIDs := map[string]bool{}
	for _, nested := range d.Nested {
		if !idPattern.MatchString(nested.ID) || nestedIDs[nested.ID] || !idPattern.MatchString(nested.ParentID) || !idPattern.MatchString(nested.PrefabID) {
			return fmt.Errorf("하위 프리팹 ID·부모를 확인하세요.")
		}
		nestedIDs[nested.ID] = true
		if _, ok := ids.Objects[nested.ParentID]; !ok {
			return fmt.Errorf("하위 프리팹 부모 액터 %q가 원본에 없습니다.", nested.ParentID)
		}
	}
	if _, err := (Scene{Objects: d.Objects}).worldTransforms(); err != nil {
		return err
	}
	if d.Logic != nil {
		ownedVariables := map[string]bool{}
		for _, v := range d.Logic.Variables {
			if v.Scope != "level" && v.Scope != "entity" {
				return fmt.Errorf("프리팹은 레벨·엔티티 변수만 소유합니다. 게임 변수는 입력으로 연결하세요.")
			}
			if v.Scope == "entity" {
				if _, ok := ids.Objects[v.Owner]; !ok {
					return fmt.Errorf("프리팹 엔티티 변수 %q의 소유자는 내부 액터여야 합니다.", v.key())
				}
			}
			ownedVariables[v.key()] = true
		}
		for _, machine := range d.Logic.StateMachines {
			if !ownedVariables[machine.Variable] {
				return fmt.Errorf("상태 머신 %s는 프리팹이 소유한 독립 변수에 연결해야 합니다.", machine.Name)
			}
		}
		for _, s := range d.Logic.Signals {
			if strings.HasPrefix(s.Name, "binding:") {
				return fmt.Errorf("내부 신호 이름에는 binding: 접두사를 사용할 수 없습니다.")
			}
		}
	}
	for name := range ids.Signals {
		if !validName(name) {
			return fmt.Errorf("프리팹 신호 이름 %q를 확인하세요.", name)
		}
	}
	// Validate an unplaced definition too. Witnesses supply only declared input
	// capabilities; actual bindings are checked again against the complete level.
	bindings := prefabEmptyBindings()
	inputIDs := map[string]bool{}
	witnesses := []Object{}
	hingeActorInputs := map[string]bool{}
	for _, object := range d.Objects {
		if hinge := object.Components; hinge != nil && hinge.Hinge != nil && strings.HasPrefix(hinge.Hinge.ConnectedTo, "binding:") {
			hingeActorInputs[strings.TrimPrefix(hinge.Hinge.ConnectedTo, "binding:")] = true
		}
	}
	variables := []LogicVariable{}
	signals := []LogicSignal{}
	checkInput := func(id, name string) error {
		if !idPattern.MatchString(id) || !validName(name) || inputIDs[id] {
			return fmt.Errorf("프리팹 입력 ID·이름은 유효하고 고유해야 합니다 (%s).", id)
		}
		inputIDs[id] = true
		return nil
	}
	used := clonePrefabMap(ids.Objects)
	witnessID := func(prefix string, n int) string {
		value := fmt.Sprintf("_prefab_%s_%d", prefix, n)
		for used[value] != "" {
			value = "_" + value
		}
		used[value] = value
		return value
	}
	for i, input := range d.Inputs.Actors {
		if err := checkInput(input.ID, input.Name); err != nil {
			return err
		}
		if err := (LogicParameter{Type: "actor", Requires: input.Requires}).validateRequirements(6); err != nil {
			return err
		}
		req := map[string]bool{}
		for _, r := range input.Requires {
			req[r] = true
		}
		if hingeActorInputs[input.ID] && !req["body"] {
			return fmt.Errorf("경첩 관절의 외부 액터 입력 %s에는 body 기능이 필요합니다.", input.Name)
		}
		if req["controller"] && req["tween"] {
			return fmt.Errorf("액터 입력 %s는 조작과 변환 보간을 동시에 요구할 수 없습니다.", input.Name)
		}
		id := witnessID("actor", i)
		o := Object{ID: id, Name: input.Name, Type: "entity", Scale: 1, ParentID: "_prefab_external_parent", Components: &Components{}}
		if req["render"] {
			o.Components.Render = &RenderComponent{Shape: "box"}
		}
		if req["collider"] || req["body"] {
			kind := "static"
			if hingeActorInputs[input.ID] {
				kind = "dynamic"
			}
			o.Components.Collider = &ColliderComponent{Kind: kind, Shape: "box", Mass: 1, Size: Vector3{1, 1, 1}}
		}
		if req["trigger"] {
			o.Components.Trigger = &TriggerComponent{Shape: "box", Size: Vector3{1, 1, 1}}
		}
		if req["controller"] {
			o.Components.Controller = &ControllerComponent{Speed: 5, Jump: 1}
			if o.Components.Collider != nil {
				o.Components.Collider.Kind = "dynamic"
			}
		}
		bindings.Actors[input.ID] = id
		witnesses = append(witnesses, o)
	}
	for i, input := range d.Inputs.Variables {
		if err := checkInput(input.ID, input.Name); err != nil {
			return err
		}
		if !scalarLogicType(input.Type) && !(authoring != nil && authoring.ProjectVersion >= 12 && input.Type == "actor") {
			return fmt.Errorf("변수 입력 %s의 타입을 확인하세요.", input.Name)
		}
		raw := json.RawMessage("0")
		if input.Type == "actor" {
			raw = json.RawMessage("null")
		}
		if input.Type == "boolean" {
			raw = json.RawMessage("false")
		}
		if input.Type == "string" {
			raw = json.RawMessage(`""`)
			if len(input.Options) > 0 {
				raw, _ = json.Marshal(input.Options[0])
			}
		}
		v := LogicVariable{ID: fmt.Sprintf("_prefab_input_%d", i), Name: input.Name, Scope: "game", Type: input.Type, Initial: raw, Options: input.Options}
		variables = append(variables, v)
		bindings.Variables[input.ID] = v.key()
	}
	for i, input := range d.Inputs.Signals {
		if err := checkInput(input.ID, input.Name); err != nil {
			return err
		}
		if input.Type != "none" && !scalarLogicType(input.Type) {
			return fmt.Errorf("신호 입력 %s의 타입을 확인하세요.", input.Name)
		}
		name := fmt.Sprintf("_prefab_signal_%d", i)
		for ids.Signals[name] != "" {
			name = "_" + name
		}
		bindings.Signals[input.ID] = name
		if input.Type != "none" {
			signals = append(signals, LogicSignal{Name: name, Type: input.Type})
		}
	}
	for i, input := range d.Inputs.Portals {
		if err := checkInput(input.ID, input.Name); err != nil {
			return err
		}
		bindings.Portals[input.ID] = Portal{LevelID: fmt.Sprintf("_prefab_destination_%d", i)}
	}
	objects, logic, err := remapPrefabReferences(d.Objects, d.Logic, prefabReferenceMapper(ids, bindings))
	if err != nil {
		return err
	}
	// The root's actual parent belongs to placement, so behavior targeting it
	// must permit the child-coordinate range during unplaced validation too.
	for i := range objects {
		if objects[i].ID == d.RootID {
			objects[i].ParentID = "_prefab_external_parent"
		}
	}

	if logic == nil {
		logic = &GameplayLogic{Version: 6, Variables: []LogicVariable{}, Signals: []LogicSignal{}, Functions: []LogicFunction{}, Rules: []LogicRule{}}
		for _, v := range variables {
			if v.Type == "actor" {
				logic.Version = 7
			}
		}
	}
	logic.Variables = append(logic.Variables, variables...)
	logic.Signals = append(logic.Signals, signals...)
	externalActors := map[string]bool{}
	for _, o := range witnesses {
		externalActors[o.ID] = true
	}
	sceneVersion := 10
	if authoring != nil && authoring.ProjectVersion >= 13 {
		sceneVersion = 12
	}
	return (Scene{Version: sceneVersion, Objects: append(objects, witnesses...), Logic: logic, authoring: authoring, externalActors: externalActors, audioAssets: projectAudioAssetIDsFromCatalog(catalog)}).validateLogicWithLimits(128+len(variables), 32+len(signals), functions)
}

func validatePrefabObject(o Object, catalog assetCatalog, authoring *AuthoringContext) error {
	if !idPattern.MatchString(o.ID) || !validName(o.Name) || !slices.Contains(objectTypes, o.Type) {
		return fmt.Errorf("프리팹 액터 %q의 ID·이름·종류를 확인하세요.", o.ID)
	}
	if o.Components != nil && o.Components.Animation != nil {
		return errors.New("애니메이션 상태 컨트롤러는 생성 프리팹 액터에서 아직 지원하지 않습니다.")
	}
	if o.Components != nil && o.Components.Light != nil {
		return errors.New("광원은 생성 횟수와 렌더링 비용을 제한할 수 있도록 레벨 엔티티에 직접 추가하세요.")
	}
	ymin, ymax := 0., 12.
	if o.ParentID != "" {
		ymin, ymax = -64, 64
	}
	if !within(o.X, -64, 64) || !within(o.Y, ymin, ymax) || !within(o.Z, -64, 64) || !within(o.Scale, .2, 4) || o.Color != "" && !colorPattern.MatchString(o.Color) {
		return fmt.Errorf("프리팹 액터 %s의 위치·크기·색상을 확인하세요.", o.Name)
	}
	if o.Body != nil {
		if err := o.Body.validate(o.Type); err != nil {
			return err
		}
	}
	if o.AssetID != "" {
		asset := catalog.byID[o.AssetID]
		if asset == nil || asset.assetKind() != "mesh" || o.Model != nil {
			return fmt.Errorf("프리팹 액터 %s의 에셋 참조를 찾을 수 없습니다.", o.Name)
		}
	} else if o.Model != nil {
		if err := o.Model.validate(); err != nil {
			return err
		}
	}
	if o.Portal != nil && !o.hasRole("exit") {
		return fmt.Errorf("포탈 연결은 출구 역할에서만 사용합니다.")
	}
	var definitions []ComponentTypeDefinition
	projectVersion := 0
	if authoring != nil {
		definitions = authoring.ComponentTypes
		projectVersion = authoring.ProjectVersion
	}
	return o.validateComponents(definitions, projectVersion)
}

func (p GameProject) resolvePrefabLevel(levelID string) (PrefabLevelView, error) {
	if p.level(levelID) == nil {
		return PrefabLevelView{}, fmt.Errorf("레벨 %q를 찾을 수 없습니다.", levelID)
	}
	_, views, err := p.resolvePrefabProject()
	if err != nil {
		return PrefabLevelView{}, err
	}
	return views[levelID], nil
}
func (p GameProject) resolvePrefabProject() (GameProject, map[string]PrefabLevelView, error) {
	if err := p.validatePrefabDefinitions(); err != nil {
		return GameProject{}, nil, err
	}
	result := p
	result.Prefabs = nil
	result.PrefabInstances = nil
	result.PrefabRuleOrders = nil
	result.Levels = make([]Level, len(p.Levels))
	result.ProjectFunctions = cloneFunctions(p.ProjectFunctions)
	result.Assets = clonePrefabAssets(p.Assets)
	if result.Version == 11 {
		result.Version = 10
	} else if result.Version >= 11 {
		// Compiled format 12+ payloads still require the versioned prefab
		// library envelope, even after every authored prefab is expanded.
		result.Prefabs = []PrefabDefinition{}
		result.PrefabInstances = []PrefabInstance{}
		result.PrefabRuleOrders = map[string][]PrefabRuleSlot{}
	}
	views := map[string]PrefabLevelView{}
	definitions := map[string]PrefabDefinition{}
	for _, source := range p.Prefabs {
		d, err := p.expandedPrefabDefinition(source.ID)
		if err != nil {
			return GameProject{}, nil, err
		}
		definitions[d.ID] = d
	}
	catalog, err := indexAssets(p.Assets)
	if err != nil {
		return GameProject{}, nil, err
	}
	for i, l := range p.Levels {
		if !idPattern.MatchString(l.ID) || len(l.Scene.Assets) != 0 {
			return GameProject{}, nil, fmt.Errorf("레벨 ID는 유효해야 하며 에셋은 프로젝트 라이브러리에 보관해야 합니다 (%s).", l.ID)
		}
		if _, duplicate := views[l.ID]; duplicate {
			return GameProject{}, nil, fmt.Errorf("중복 레벨 ID %q입니다.", l.ID)
		}
		view, err := p.resolvePrefabLevelData(l, definitions)
		if err != nil {
			return GameProject{}, nil, fmt.Errorf("레벨 %s: %w", l.Scene.Name, err)
		}
		if err := view.Scene.withAuthoring(p.authoringContext()).validateWith(catalog, p.ProjectFunctions); err != nil {
			return GameProject{}, nil, fmt.Errorf("레벨 %s의 프리팹 해결 결과: %w", l.Scene.Name, err)
		}
		if p.Version == 11 {
			if err := validateProjectPlaybackBudget(view.Scene, p.ProjectFunctions); err != nil {
				return GameProject{}, nil, fmt.Errorf("레벨 %s의 프리팹 실행 데이터: %w", l.Scene.Name, err)
			}
		}
		views[l.ID] = view
		scene := clonePrefabScene(view.Scene)
		scene.Assets = nil
		result.Levels[i] = Level{ID: l.ID, Scene: scene}
	}
	for _, in := range p.PrefabInstances {
		if err := validatePrefabBindings(definitions[in.PrefabID], in, views); err != nil {
			return GameProject{}, nil, fmt.Errorf("프리팹 인스턴스 %s: %w", in.ID, err)
		}
	}
	// Cross-level portals are checked after every destination has been expanded.
	for _, l := range result.Levels {
		for _, o := range l.Scene.Objects {
			if o.Portal != nil {
				if err := validatePrefabPortal(*o.Portal, l.ID, views); err != nil {
					return GameProject{}, nil, err
				}
			}
		}
	}
	if err := result.validateGameLogic(); err != nil {
		return GameProject{}, nil, err
	}
	if p.Version == 11 {
		encoded, err := json.Marshal(result)
		if err != nil {
			return GameProject{}, nil, err
		}
		if len(encoded) > maxGameFileBytes {
			return GameProject{}, nil, fmt.Errorf("펼친 프리팹 프로젝트는 %d바이트까지입니다 (현재 %d바이트).", maxGameFileBytes, len(encoded))
		}
	}
	return result, views, nil
}
func newPrefabLevelView(scene Scene) PrefabLevelView {
	return PrefabLevelView{Scene: scene, Objects: map[string]PrefabOrigin{}, Variables: map[string]PrefabOrigin{}, Rules: map[string]PrefabOrigin{}, Functions: map[string]PrefabOrigin{}, Signals: map[string]PrefabOrigin{}, StateMachines: map[string]PrefabOrigin{}}
}
func (p GameProject) resolvePrefabLevelData(level Level, definitions map[string]PrefabDefinition) (PrefabLevelView, error) {
	view := newPrefabLevelView(clonePrefabScene(level.Scene))
	view.Scene.Assets = clonePrefabAssets(p.Assets)
	occupied := prefabEmptyIDs()
	for _, o := range view.Scene.Objects {
		occupied.Objects[o.ID] = o.ID
	}
	if l := view.Scene.Logic; l != nil {
		for _, v := range l.Variables {
			occupied.Variables[v.key()] = v.key()
		}
		for _, r := range l.Rules {
			occupied.Rules[r.ID] = r.ID
		}
		for _, machine := range l.StateMachines {
			occupied.StateMachines[machine.ID] = machine.ID
		}
		for _, f := range l.Functions {
			occupied.Functions[f.ID] = f.ID
		}
		// Uses are references, not declarations. Ordinary rules may listen to
		// a private signal owned by an instance, just as they may target its actor.
		for _, signal := range l.Signals {
			occupied.Signals[signal.Name] = signal.Name
		}
	}
	for _, in := range p.PrefabInstances {
		if in.LevelID != level.ID {
			continue
		}
		d, err := expandPrefabDefinition(in.PrefabID, definitions, map[string]bool{}, 1)
		if err != nil {
			return view, err
		}
		if err := validatePrefabInstanceRuleOrder(d, in.RuleOrder); err != nil {
			return view, err
		}
		if err := validatePrefabIDs(d, in.IDs); err != nil {
			return view, fmt.Errorf("인스턴스 %s: %w", in.ID, err)
		}
		for _, group := range []struct {
			kind      string
			ids, used map[string]string
		}{{"object", in.IDs.Objects, occupied.Objects}, {"variable", in.IDs.Variables, occupied.Variables}, {"rule", in.IDs.Rules, occupied.Rules}, {"function", in.IDs.Functions, occupied.Functions}, {"signal", in.IDs.Signals, occupied.Signals}, {"state machine", in.IDs.StateMachines, occupied.StateMachines}} {
			for _, id := range group.ids {
				if _, found := group.used[id]; found {
					return view, fmt.Errorf("인스턴스 %s의 %s ID %q가 레벨 또는 다른 인스턴스와 충돌합니다.", in.ID, group.kind, id)
				}
				group.used[id] = id
			}
		}
		if err := validatePrefabBindingKeys(d, in.Bindings); err != nil {
			return view, err
		}
		objects, logic, err := remapPrefabReferences(d.Objects, d.Logic, prefabReferenceMapper(in.IDs, in.Bindings))
		if err != nil {
			return view, err
		}
		for i := range objects {
			objects[i].ID = in.IDs.Objects[d.Objects[i].ID]
		}
		if logic != nil {
			if view.Scene.Logic != nil && view.Scene.Logic.Version < 3 {
				return view, fmt.Errorf("레벨 %s의 행동 형식 %d는 동작 프리팹과 합치기 전에 명시적으로 행동 6으로 전환해야 합니다.", level.ID, view.Scene.Logic.Version)
			}
			for i := range logic.Variables {
				key := in.IDs.Variables[d.Logic.Variables[i].key()]
				if err := setPrefabVariableKey(&logic.Variables[i], key); err != nil {
					return view, err
				}
			}
			for i := range logic.Rules {
				logic.Rules[i].ID = in.IDs.Rules[d.Logic.Rules[i].ID]
			}
			for i := range logic.Functions {
				logic.Functions[i].ID = in.IDs.Functions[d.Logic.Functions[i].ID]
			}
			for i := range logic.Signals {
				logic.Signals[i].Name = in.IDs.Signals[d.Logic.Signals[i].Name]
			}
			for i := range logic.StateMachines {
				logic.StateMachines[i].ID = in.IDs.StateMachines[d.Logic.StateMachines[i].ID]
			}
		}
		removed, err := applyPrefabOverrides(d, in, &objects, logic, p.Version >= 12 && view.Scene.Logic != nil && view.Scene.Logic.Version >= 7)
		if err != nil {
			return view, fmt.Errorf("인스턴스 %s 재정의: %w", in.ID, err)
		}
		for i := range objects {
			localID := d.Objects[i].ID
			if removed["object\x00"+localID] {
				continue
			}
			o := objects[i]
			if localID == d.RootID {
				o.X, o.Y, o.Z, o.Scale = in.Placement.X, in.Placement.Y, in.Placement.Z, in.Placement.Scale
				o.Rotation, o.Scale3, o.ParentID = in.Placement.Rotation, in.Placement.Scale3, in.Placement.ParentID
				o = clonePrefabObject(o)
			}
			view.Scene.Objects = append(view.Scene.Objects, o)
			view.Objects[o.ID] = PrefabOrigin{in.ID, "object", localID}
		}
		if logic != nil {
			if view.Scene.Logic == nil {
				view.Scene.Logic = &GameplayLogic{Version: 6, Variables: []LogicVariable{}, Rules: []LogicRule{}, Functions: []LogicFunction{}, Signals: []LogicSignal{}}
			}
			view.Scene.Logic.Version = max(view.Scene.Logic.Version, logic.Version, 6)
			if view.Scene.Logic.Signals == nil {
				view.Scene.Logic.Signals = []LogicSignal{}
			}
			if view.Scene.Logic.Functions == nil {
				view.Scene.Logic.Functions = []LogicFunction{}
			}
			if view.Scene.Logic.Version >= 9 && view.Scene.Logic.StateMachines == nil {
				view.Scene.Logic.StateMachines = []LogicStateMachine{}
			}
			for i, v := range logic.Variables {
				local := d.Logic.Variables[i].key()
				if !removed["variable\x00"+local] {
					view.Scene.Logic.Variables = append(view.Scene.Logic.Variables, v)
					view.Variables[v.key()] = PrefabOrigin{in.ID, "variable", local}
				}
			}
			for i, r := range logic.Rules {
				local := d.Logic.Rules[i].ID
				if !removed["rule\x00"+local] {
					view.Scene.Logic.Rules = append(view.Scene.Logic.Rules, r)
					view.Rules[r.ID] = PrefabOrigin{in.ID, "rule", local}
				}
			}
			for i, f := range logic.Functions {
				local := d.Logic.Functions[i].ID
				if !removed["function\x00"+local] {
					view.Scene.Logic.Functions = append(view.Scene.Logic.Functions, f)
					view.Functions[f.ID] = PrefabOrigin{in.ID, "function", local}
				}
			}
			for i, machine := range logic.StateMachines {
				if !removed["stateMachine\x00"+d.Logic.StateMachines[i].ID] {
					view.Scene.Logic.StateMachines = append(view.Scene.Logic.StateMachines, machine)
					view.StateMachines[machine.ID] = PrefabOrigin{in.ID, "stateMachine", d.Logic.StateMachines[i].ID}
				}
			}
			for i, s := range logic.Signals {
				local := d.Logic.Signals[i].Name
				if !removed["signal\x00"+local] {
					view.Scene.Logic.Signals = append(view.Scene.Logic.Signals, s)
				}
			}
		}
		for source, id := range in.IDs.Signals {
			if !removed["signal\x00"+source] {
				view.Signals[id] = PrefabOrigin{in.ID, "signal", source}
			}
		}
	}
	if err := p.resolvePrefabRuleOrder(level.ID, &view); err != nil {
		return view, err
	}
	view.Scene.promoteVersion()
	return view, nil
}

func setPrefabVariableKey(v *LogicVariable, key string) error {
	pieces := strings.Split(key, ":")
	if len(pieces) == 2 && (pieces[0] == "level" || pieces[0] == "game") && idPattern.MatchString(pieces[1]) {
		v.Scope, v.ID, v.Owner = pieces[0], pieces[1], ""
		return nil
	}
	if len(pieces) == 3 && pieces[0] == "entity" && idPattern.MatchString(pieces[1]) && idPattern.MatchString(pieces[2]) {
		v.Scope, v.Owner, v.ID = pieces[0], pieces[1], pieces[2]
		return nil
	}
	return fmt.Errorf("프리팹 변수 키 %q가 올바르지 않습니다.", key)
}
func validatePrefabIDs(d PrefabDefinition, ids PrefabIDs) error {
	expected, err := prefabIdentityIDs(d)
	if err != nil {
		return err
	}
	for _, g := range []struct {
		kind         string
		want, actual map[string]string
		optional     bool
	}{{"object", expected.Objects, ids.Objects, false}, {"variable", expected.Variables, ids.Variables, false}, {"rule", expected.Rules, ids.Rules, false}, {"function", expected.Functions, ids.Functions, false}, {"signal", expected.Signals, ids.Signals, false}, {"state machine", expected.StateMachines, ids.StateMachines, true}} {
		if (!g.optional && g.actual == nil) || len(g.want) != len(g.actual) {
			return fmt.Errorf("프리팹 %s ID 맵은 모든 원본 항목을 정확히 한 번 포함해야 합니다.", g.kind)
		}
		seen := map[string]bool{}
		for key, value := range g.actual {
			if _, ok := g.want[key]; !ok || seen[value] {
				return fmt.Errorf("프리팹 %s ID 맵의 알 수 없거나 중복된 항목 %q입니다.", g.kind, key)
			}
			seen[value] = true
			valid := idPattern.MatchString(value)
			if g.kind == "state machine" {
				valid = fsmID.MatchString(value)
			}
			if g.kind == "signal" {
				valid = validName(value) && !strings.HasPrefix(value, "binding:")
			}
			if g.kind == "variable" {
				var v LogicVariable
				if err := setPrefabVariableKey(&v, value); err != nil {
					return err
				}
				valid = v.Scope != "game"
			}
			if !valid {
				return fmt.Errorf("프리팹 %s ID %q의 형식을 확인하세요.", g.kind, value)
			}
		}
	}
	if d.Logic != nil {
		for _, v := range d.Logic.Variables {
			var mapped LogicVariable
			_ = setPrefabVariableKey(&mapped, ids.Variables[v.key()])
			if mapped.Scope != v.Scope || v.Scope == "entity" && mapped.Owner != ids.Objects[v.Owner] {
				return fmt.Errorf("프리팹 변수 %s의 범위 또는 인스턴스 소유자가 ID 맵과 다릅니다.", v.key())
			}
		}
	}
	return nil
}
func validatePrefabBindingKeys(d PrefabDefinition, b PrefabBindings) error {
	expected := prefabEmptyBindings()
	for _, v := range d.Inputs.Actors {
		expected.Actors[v.ID] = ""
	}
	for _, v := range d.Inputs.Variables {
		expected.Variables[v.ID] = ""
	}
	for _, v := range d.Inputs.Signals {
		expected.Signals[v.ID] = ""
	}
	for _, v := range d.Inputs.Portals {
		expected.Portals[v.ID] = Portal{}
	}
	for _, g := range []struct {
		kind         string
		want, actual map[string]string
	}{{"액터", expected.Actors, b.Actors}, {"변수", expected.Variables, b.Variables}, {"신호", expected.Signals, b.Signals}} {
		if g.actual == nil || len(g.want) != len(g.actual) {
			return fmt.Errorf("프리팹 %s 입력 연결 수가 원본과 다릅니다.", g.kind)
		}
		for key, value := range g.actual {
			if _, ok := g.want[key]; !ok || value == "" {
				return fmt.Errorf("프리팹 %s 입력 %q에 유효한 연결이 필요합니다.", g.kind, key)
			}
		}
	}
	if b.Portals == nil || len(expected.Portals) != len(b.Portals) {
		return fmt.Errorf("프리팹 포탈 입력 연결 수가 원본과 다릅니다.")
	}
	for key, value := range b.Portals {
		if _, ok := expected.Portals[key]; !ok || !idPattern.MatchString(value.LevelID) || value.ActorID != "" && !idPattern.MatchString(value.ActorID) {
			return fmt.Errorf("프리팹 포탈 입력 %q에 유효한 연결이 필요합니다.", key)
		}
	}
	return nil
}
func validatePrefabBindings(d PrefabDefinition, in PrefabInstance, views map[string]PrefabLevelView) error {
	if err := validatePrefabBindingKeys(d, in.Bindings); err != nil {
		return err
	}
	s := views[in.LevelID].Scene
	objects := map[string]Object{}
	variables := map[string]LogicVariable{}
	signals := map[string]string{}
	for _, o := range s.Objects {
		objects[o.ID] = o
	}
	if s.Logic != nil {
		for _, v := range s.Logic.Variables {
			variables[v.key()] = v
		}
		refs, err := collectPrefabReferences(nil, s.Logic)
		if err != nil {
			return err
		}
		for name := range refs.Signals {
			signals[name] = "none"
		}
		for _, signal := range s.Logic.Signals {
			signals[signal.Name] = signal.Type
		}
	}
	for _, input := range d.Inputs.Actors {
		o, ok := objects[in.Bindings.Actors[input.ID]]
		if !ok {
			return fmt.Errorf("액터 입력 %s의 대상을 찾을 수 없습니다.", input.Name)
		}
		caps := objectActorType(o).Capabilities
		for _, name := range input.Requires {
			if !caps[name] {
				return fmt.Errorf("액터 입력 %s에는 %s 기능이 필요합니다.", input.Name, name)
			}
		}
	}
	for _, input := range d.Inputs.Variables {
		v, ok := variables[in.Bindings.Variables[input.ID]]
		if !ok || v.Type != input.Type || !slices.Equal(v.Options, input.Options) {
			return fmt.Errorf("변수 입력 %s의 대상·타입·상태 선택지가 일치하지 않습니다.", input.Name)
		}
	}
	for _, input := range d.Inputs.Signals {
		typ, ok := signals[in.Bindings.Signals[input.ID]]
		if !ok || typ != input.Type {
			return fmt.Errorf("신호 입력 %s의 대상·타입이 일치하지 않습니다.", input.Name)
		}
	}
	for _, input := range d.Inputs.Portals {
		if err := validatePrefabPortal(in.Bindings.Portals[input.ID], in.LevelID, views); err != nil {
			return fmt.Errorf("포탈 입력 %s: %w", input.Name, err)
		}
	}
	return nil
}
func validatePrefabPortal(portal Portal, sourceLevel string, views map[string]PrefabLevelView) error {
	dest, ok := views[portal.LevelID]
	if !ok || portal.LevelID == sourceLevel {
		return fmt.Errorf("프리팹 포탈의 대상은 존재하는 다른 레벨이어야 합니다 (%s).", portal.LevelID)
	}
	if portal.ActorID != "" {
		for _, o := range dest.Scene.Objects {
			if o.ID == portal.ActorID && o.hasRole("exit") {
				return nil
			}
		}
		return fmt.Errorf("포탈 도착 관문 %q를 찾을 수 없습니다.", portal.ActorID)
	}
	return nil
}

func applyPrefabOverrides(d PrefabDefinition, in PrefabInstance, objects *[]Object, logic *GameplayLogic, authoring7 ...bool) (map[string]bool, error) {
	removed := map[string]bool{}
	if in.Overrides == nil || len(in.Overrides) > maxPrefabOverrides {
		return nil, fmt.Errorf("재정의는 %d개 이하의 배열이어야 합니다 (현재 %d개).", maxPrefabOverrides, len(in.Overrides))
	}
	items := map[string]any{}
	for i, o := range d.Objects {
		items["object\x00"+o.ID] = &(*objects)[i]
	}
	if logic != nil {
		for i, v := range d.Logic.Variables {
			items["variable\x00"+v.key()] = &logic.Variables[i]
		}
		for i, r := range d.Logic.Rules {
			items["rule\x00"+r.ID] = &logic.Rules[i]
		}
		for i, f := range d.Logic.Functions {
			items["function\x00"+f.ID] = &logic.Functions[i]
		}
		for i, s := range d.Logic.Signals {
			items["signal\x00"+s.Name] = &logic.Signals[i]
		}
		for i, machine := range d.Logic.StateMachines {
			items["stateMachine\x00"+machine.ID] = &logic.StateMachines[i]
		}
	}
	paths := map[string][]string{}
	for _, patch := range in.Overrides {
		key := patch.Kind + "\x00" + patch.SourceID
		item, ok := items[key]
		if !ok {
			return nil, fmt.Errorf("재정의 원본 %s %q를 찾을 수 없습니다.", patch.Kind, patch.SourceID)
		}
		if patch.Path == nil || patch.Remove == (len(patch.Value) > 0) {
			return nil, fmt.Errorf("재정의는 path 배열과 value 또는 remove:true 중 하나가 필요합니다.")
		}
		if len(patch.Path) == 0 {
			if !patch.Remove || patch.Kind == "object" && patch.SourceID == d.RootID {
				return nil, fmt.Errorf("빈 재정의 경로는 루트를 제외한 항목 제거에만 사용합니다.")
			}
		} else {
			protected := map[string]bool{"id": true}
			switch patch.Kind {
			case "variable":
				protected["scope"], protected["owner"] = true, true
			case "signal":
				protected["name"] = true
			}
			if patch.Kind == "object" && patch.SourceID == d.RootID {
				for _, field := range []string{"x", "y", "z", "scale", "rotation", "scale3", "parentId"} {
					protected[field] = true
				}
			}
			if protected[patch.Path[0]] {
				return nil, fmt.Errorf("식별자 또는 루트 배치 %q는 재정의할 수 없습니다.", patch.Path[0])
			}
			if err := validatePrefabPatchPath(reflect.TypeOf(item), patch.Path); err != nil {
				return nil, err
			}
		}
		// JSON-encoded segments preserve arbitrary signal/input names without delimiter ambiguities.
		encoded, _ := json.Marshal(patch.Path)
		paths[key] = append(paths[key], string(encoded))
	}
	for key, group := range paths {
		seen := map[string]bool{}
		for _, encoded := range group {
			if seen[encoded] {
				return nil, fmt.Errorf("재정의 %s의 경로가 중복됩니다.", key)
			}
			seen[encoded] = true
		}
		for _, encoded := range group {
			var path []string
			_ = json.Unmarshal([]byte(encoded), &path)
			for n := 0; n < len(path); n++ {
				prefix, _ := json.Marshal(path[:n])
				if seen[string(prefix)] {
					return nil, fmt.Errorf("재정의 %s의 경로가 겹칩니다.", key)
				}
			}
		}
	}

	// Apply all patches to an item's wire object before strict decoding. Changing
	// a tagged union's type and its fields can therefore be one atomic edit.
	documents := map[string]map[string]json.RawMessage{}
	for _, patch := range in.Overrides {
		key := patch.Kind + "\x00" + patch.SourceID
		if len(patch.Path) == 0 {
			removed[key] = true
			continue
		}
		doc := documents[key]
		if doc == nil {
			raw, err := json.Marshal(items[key])
			if err != nil {
				return nil, err
			}
			doc, err = objectFields(raw)
			if err != nil {
				return nil, err
			}
			documents[key] = doc
		}
		if err := applyPrefabPatch(doc, patch.Path, patch.Value, patch.Remove, logic != nil && logic.Version >= 7 || len(authoring7) > 0 && authoring7[0]); err != nil {
			return nil, err
		}
	}
	for key, doc := range documents {
		raw, err := json.Marshal(doc)
		if err != nil {
			return nil, err
		}
		// Decode into a fresh item. Reusing a rule/function's action slice can
		// retain fields from its previous tagged-union action kind.
		target := reflect.ValueOf(items[key])
		fresh := reflect.New(target.Type().Elem())
		if err = json.Unmarshal(raw, fresh.Interface()); err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}
		target.Elem().Set(fresh.Elem())
	}
	return removed, nil
}
func validatePrefabPatchPath(t reflect.Type, path []string) error {
	if len(path) > 12 {
		return fmt.Errorf("프리팹 재정의 경로는 12단계까지입니다.")
	}
	for _, name := range path {
		if name == "" {
			return fmt.Errorf("재정의 경로 속성 이름이 비어 있습니다.")
		}
		for t.Kind() == reflect.Pointer {
			t = t.Elem()
		}
		if t.Kind() != reflect.Struct {
			return fmt.Errorf("재정의는 객체 속성만 따라갑니다. 배열·상수는 전체 값으로 바꾸세요 (%s).", name)
		}
		found := false
		for i := range t.NumField() {
			field := t.Field(i)
			if strings.Split(field.Tag.Get("json"), ",")[0] == name {
				t = field.Type
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("알 수 없는 프리팹 재정의 속성 %q입니다.", name)
		}
	}
	return nil
}
func applyPrefabPatch(doc map[string]json.RawMessage, path []string, value json.RawMessage, remove bool, nullable ...bool) error {
	if len(path) == 1 {
		if remove {
			delete(doc, path[0])
			return nil
		}
		if err := prefabPatchValue(value, nullable...); err != nil {
			return err
		}
		doc[path[0]] = append(json.RawMessage(nil), value...)
		return nil
	}
	child := map[string]json.RawMessage{}
	if raw, ok := doc[path[0]]; ok {
		var err error
		child, err = objectFields(raw)
		if err != nil {
			return err
		}
	} else if remove {
		return nil
	}
	if err := applyPrefabPatch(child, path[1:], value, remove, nullable...); err != nil {
		return err
	}
	encoded, err := json.Marshal(child)
	if err != nil {
		return err
	}
	doc[path[0]] = encoded
	return nil
}
func prefabPatchValue(raw json.RawMessage, nullable ...bool) error {
	if !json.Valid(raw) {
		return fmt.Errorf("재정의 값은 올바른 JSON이어야 합니다.")
	}
	var visit func(json.RawMessage, int) error
	visit = func(raw json.RawMessage, depth int) error {
		raw = bytes.TrimSpace(raw)
		if depth > 32 {
			return fmt.Errorf("재정의 값의 중첩 깊이가 너무 큽니다.")
		}
		if bytes.Equal(raw, []byte("null")) {
			// Behavior 7 value positions are nullable. The fully patched item and
			// resolved level still undergo strict typed validation below.
			if len(nullable) > 0 && nullable[0] {
				return nil
			}
			return fmt.Errorf("재정의 값에는 null을 사용할 수 없습니다. 속성을 제거하려면 remove를 사용하세요.")
		}
		if raw[0] == '{' {
			fields, err := objectFields(raw)
			if err != nil {
				return err
			}
			for _, v := range fields {
				if err := visit(v, depth+1); err != nil {
					return err
				}
			}
		} else if raw[0] == '[' {
			var values []json.RawMessage
			if err := json.Unmarshal(raw, &values); err != nil {
				return err
			}
			for _, v := range values {
				if err := visit(v, depth+1); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return visit(raw, 0)
}

func validatePrefabInstanceRuleOrder(d PrefabDefinition, order []string) error {
	if order == nil {
		return nil
	}
	expected := map[string]bool{}
	if d.Logic != nil {
		for _, rule := range d.Logic.Rules {
			expected[rule.ID] = true
		}
	}
	if len(order) != len(expected) {
		return fmt.Errorf("인스턴스 규칙 순서는 원본의 모든 규칙 ID를 정확히 한 번 포함해야 합니다.")
	}
	for _, id := range order {
		if !expected[id] {
			return fmt.Errorf("인스턴스 규칙 순서에 중복되거나 알 수 없는 원본 규칙 %q가 있습니다.", id)
		}
		delete(expected, id)
	}
	return nil
}

// Slots retain ordinary/prefab interleaving without freezing the source order.
// Each instance slot consumes one rule; its final slot emits any newly added
// remainder. A removed inherited rule leaves a harmless empty slot.
func (p GameProject) resolvePrefabRuleOrder(levelID string, view *PrefabLevelView) error {
	ordinary := map[string]LogicRule{}
	instanceRules := map[string]map[string]LogicRule{}
	ordered := map[string][]LogicRule{}
	if view.Scene.Logic != nil {
		for _, rule := range view.Scene.Logic.Rules {
			if owner, ok := view.Rules[rule.ID]; ok {
				if instanceRules[owner.InstanceID] == nil {
					instanceRules[owner.InstanceID] = map[string]LogicRule{}
				}
				instanceRules[owner.InstanceID][owner.SourceID] = rule
			} else {
				ordinary[rule.ID] = rule
			}
		}
	}
	instances := map[string]bool{}
	for _, in := range p.PrefabInstances {
		if in.LevelID != levelID {
			continue
		}
		instances[in.ID] = true
		order := in.RuleOrder
		if order == nil {
			definition, err := p.expandedPrefabDefinition(in.PrefabID)
			if err != nil {
				return err
			}
			if definition.Logic != nil {
				for _, rule := range definition.Logic.Rules {
					order = append(order, rule.ID)
				}
			}
		}
		ordered[in.ID] = []LogicRule{}
		for _, source := range order {
			// A removal override reserves its inherited slot. It must not pull
			// a later rule in front of interleaved ordinary/other-instance rules.
			ordered[in.ID] = append(ordered[in.ID], instanceRules[in.ID][source])
		}
	}
	slots, explicit := p.PrefabRuleOrders[levelID]
	if !explicit {
		if view.Scene.Logic == nil {
			return nil
		}
		result := []LogicRule{}
		for _, rule := range view.Scene.Logic.Rules {
			if _, owned := view.Rules[rule.ID]; !owned {
				result = append(result, rule)
			}
		}
		for _, in := range p.PrefabInstances {
			if in.LevelID == levelID {
				for _, rule := range ordered[in.ID] {
					if rule.ID != "" {
						result = append(result, rule)
					}
				}
			}
		}
		view.Scene.Logic.Rules = result
		return nil
	}
	last := map[string]int{}
	for i, slot := range slots {
		if (slot.RuleID == "") == (slot.InstanceID == "") {
			return fmt.Errorf("규칙 순서 칸에는 일반 규칙 또는 프리팹 인스턴스 중 하나만 지정하세요.")
		}
		if slot.InstanceID != "" {
			if !instances[slot.InstanceID] {
				return fmt.Errorf("규칙 순서의 인스턴스 %q가 이 레벨에 없습니다.", slot.InstanceID)
			}
			last[slot.InstanceID] = i
		}
	}
	for _, in := range p.PrefabInstances {
		if in.LevelID != levelID || len(in.IDs.Rules) == 0 {
			continue
		}
		if _, exists := last[in.ID]; !exists {
			return fmt.Errorf("인스턴스 %s의 규칙 실행 위치가 없습니다.", in.ID)
		}
	}
	result := []LogicRule{}
	used := map[string]bool{}
	cursors := map[string]int{}
	for i, slot := range slots {
		if slot.RuleID != "" {
			rule, ok := ordinary[slot.RuleID]
			if !ok || used[slot.RuleID] {
				return fmt.Errorf("일반 규칙 %q의 순서가 중복되거나 잘못되었습니다.", slot.RuleID)
			}
			result = append(result, rule)
			used[slot.RuleID] = true
			continue
		}
		id := slot.InstanceID
		cursor := cursors[id]
		count := len(ordered[id])
		if cursor < count {
			end := cursor + 1
			if last[id] == i {
				end = count
			}
			for _, rule := range ordered[id][cursor:end] {
				if rule.ID != "" {
					result = append(result, rule)
				}
			}
			cursors[id] = end
		}
	}
	if len(used) != len(ordinary) {
		return fmt.Errorf("일반 규칙은 레벨 규칙 순서에 정확히 한 번 나타나야 합니다.")
	}
	if view.Scene.Logic == nil {
		if len(result) != 0 {
			return fmt.Errorf("행동이 없는 레벨에 규칙 순서가 있습니다.")
		}
		return nil
	}
	view.Scene.Logic.Rules = result
	return nil
}

// Preserve explicit order for surviving rules, then insert newly authored rules
// immediately after their nearest predecessor in the new definition. A nil
// override remains nil so that all later source ordering changes are inherited.
func reconcilePrefabRuleOrder(order []string, definition PrefabDefinition) []string {
	if order == nil {
		return nil
	}
	source := []string{}
	exists := map[string]bool{}
	if definition.Logic != nil {
		for _, rule := range definition.Logic.Rules {
			source = append(source, rule.ID)
			exists[rule.ID] = true
		}
	}
	out := []string{}
	placed := map[string]bool{}
	for _, id := range order {
		if exists[id] && !placed[id] {
			out = append(out, id)
			placed[id] = true
		}
	}
	for i, id := range source {
		if placed[id] {
			continue
		}
		index := 0
		for n := i - 1; n >= 0; n-- {
			if at := slices.Index(out, source[n]); at >= 0 {
				index = at + 1
				break
			}
		}
		out = slices.Insert(out, index, id)
		placed[id] = true
	}
	return out
}
