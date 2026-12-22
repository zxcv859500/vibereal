package studioapp

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"sort"
)

// Generic native forms and AI edit the effective scene. This boundary converts
// only their changes back to level-owned data and explicit instance overrides.
// It never stores the flattened view as the authoring source.
func (p GameProject) reconcilePrefabLevelEdit(levelID string, updated Scene) (GameProject, error) {
	if logic := updated.Logic; logic != nil && (logic.Variables == nil || logic.Rules == nil || logic.Version >= 2 && logic.Signals == nil || logic.Version >= 3 && logic.Functions == nil) {
		return GameProject{}, errors.New("행동 형식에 필요한 변수·규칙·신호·함수 배열을 확인하세요.")
	}
	previous, err := p.resolvePrefabLevel(levelID)
	if err != nil {
		return GameProject{}, err
	}
	next := p.editable()
	level := next.level(levelID)
	if level == nil {
		return GameProject{}, errors.New("변경할 레벨을 찾을 수 없습니다.")
	}
	owners := p.prefabOwnership(levelID)
	before, err := prefabSceneGroups(previous.Scene)
	if err != nil {
		return GameProject{}, err
	}
	after, err := prefabSceneGroups(updated)
	if err != nil {
		return GameProject{}, err
	}
	removedInstances := map[string]bool{}
	for _, instance := range p.PrefabInstances {
		if instance.LevelID != levelID {
			continue
		}
		definition := p.prefabDefinition(instance.PrefabID)
		if definition == nil {
			return GameProject{}, errors.New("인스턴스의 프리팹 원본을 찾을 수 없습니다.")
		}
		rootID := instance.IDs.Objects[definition.RootID]
		if _, exists := after["object"][rootID]; !exists {
			removedInstances[instance.ID] = true
		}
	}
	for kind, entries := range owners {
		for effectiveID, origin := range entries {
			if removedInstances[origin.InstanceID] {
				continue
			}
			oldRaw, wasPresent := before[kind][effectiveID]
			newRaw, isPresent := after[kind][effectiveID]
			if !wasPresent && isPresent {
				return GameProject{}, fmt.Errorf("제거 재정의된 %s %s는 재정의 되돌리기로 복원하세요.", kind, effectiveID)
			}
			if !wasPresent || wasPresent && isPresent && prefabJSONEqual(oldRaw, newRaw) {
				continue
			}
			instance := next.prefabInstance(origin.InstanceID)
			if instance == nil {
				return GameProject{}, errors.New("변경할 프리팹 인스턴스를 찾을 수 없습니다.")
			}
			if !isPresent {
				prefabReplaceEntryOverrides(instance, origin, []PrefabOverride{{Kind: kind, SourceID: origin.SourceID, Path: []string{}, Remove: true}})
				continue
			}
			var oldValue, newValue map[string]any
			if json.Unmarshal(oldRaw, &oldValue) != nil || json.Unmarshal(newRaw, &newValue) != nil {
				return GameProject{}, errors.New("프리팹 항목 형식을 확인하세요.")
			}
			definition := next.prefabDefinition(instance.PrefabID)
			if kind == "object" && definition != nil && definition.RootID == origin.SourceID {
				var object Object
				if err := json.Unmarshal(newRaw, &object); err != nil {
					return GameProject{}, err
				}
				instance.Placement = prefabPlacementFromObject(object)
				for _, key := range prefabPlacementFields {
					delete(oldValue, key)
					delete(newValue, key)
				}
			}
			for _, key := range prefabIdentityFields(kind) {
				if !reflect.DeepEqual(oldValue[key], newValue[key]) {
					return GameProject{}, fmt.Errorf("프리팹 %s의 식별 속성 %s는 바꿀 수 없습니다.", kind, key)
				}
				delete(oldValue, key)
				delete(newValue, key)
			}
			changes := prefabDiffValues(oldValue, newValue, nil)
			for _, change := range changes {
				change.Kind, change.SourceID = kind, origin.SourceID
				if err := prefabMergeOverride(instance, change, newValue); err != nil {
					return GameProject{}, err
				}
			}
		}
	}
	next.PrefabInstances = slices.DeleteFunc(next.PrefabInstances, func(instance PrefabInstance) bool { return removedInstances[instance.ID] })
	if slots, ok := next.PrefabRuleOrders[levelID]; ok {
		next.PrefabRuleOrders[levelID] = slices.DeleteFunc(slots, func(slot PrefabRuleSlot) bool { return removedInstances[slot.InstanceID] })
	}
	ordinary := updated
	ordinary.Assets = nil
	ordinary.Objects = slices.DeleteFunc(slices.Clone(updated.Objects), func(object Object) bool {
		_, owned := owners["object"][object.ID]
		return owned
	})
	ordinary.Logic = prefabLevelOwnedLogic(updated.Logic, owners)
	if len(owners["object"]) > 0 && prefabLogicContentsEqual(ordinary.Logic, level.Scene.Logic) && (updated.Logic == nil || previous.Scene.Logic != nil && updated.Logic.Version == previous.Scene.Logic.Version) {
		ordinary.Logic = cloneLogic(level.Scene.Logic)
	}
	// The effective scene may need a newer format solely because of its prefab.
	// Preserve the base format unless the newly authored base requires more.
	ordinary.Version = level.Scene.Version
	if updated.Version > previous.Scene.Version {
		ordinary.Version = updated.Version
	}
	ordinary.promoteVersion()
	level.Scene = ordinary
	oldRules, newRules := []LogicRule{}, []LogicRule{}
	if previous.Scene.Logic != nil {
		oldRules = previous.Scene.Logic.Rules
	}
	if updated.Logic != nil {
		for _, rule := range updated.Logic.Rules {
			if !removedInstances[owners["rule"][rule.ID].InstanceID] {
				newRules = append(newRules, rule)
			}
		}
	}
	oldIDs, newIDs := []string{}, []string{}
	for _, r := range oldRules {
		oldIDs = append(oldIDs, r.ID)
	}
	for _, r := range newRules {
		newIDs = append(newIDs, r.ID)
	}
	if !slices.Equal(oldIDs, newIDs) {
		for i := range next.PrefabInstances {
			instance := &next.PrefabInstances[i]
			if instance.LevelID != levelID {
				continue
			}
			beforeOrder, afterOrder := []string{}, []string{}
			present := map[string]bool{}
			for _, r := range newRules {
				if o := owners["rule"][r.ID]; o.InstanceID == instance.ID {
					afterOrder = append(afterOrder, o.SourceID)
					present[o.SourceID] = true
				}
			}
			for _, r := range oldRules {
				if o := owners["rule"][r.ID]; o.InstanceID == instance.ID && present[o.SourceID] {
					beforeOrder = append(beforeOrder, o.SourceID)
				}
			}
			if slices.Equal(beforeOrder, afterOrder) {
				continue
			}
			order := slices.Clone(instance.RuleOrder)
			if order == nil {
				if definition := next.prefabDefinition(instance.PrefabID); definition.Logic != nil {
					for _, r := range definition.Logic.Rules {
						order = append(order, r.ID)
					}
				}
			}
			cursor := 0
			for j, id := range order {
				if present[id] {
					order[j] = afterOrder[cursor]
					cursor++
				}
			}
			instance.RuleOrder = order
		}
		if next.PrefabRuleOrders != nil || len(next.PrefabInstances) > 0 {
			if next.PrefabRuleOrders == nil {
				next.PrefabRuleOrders = map[string][]PrefabRuleSlot{}
			}
			oldSlots, explicit := p.PrefabRuleOrders[levelID]
			if !explicit {
				oldSlots = p.prefabSlotsForRules(levelID, oldRules, owners["rule"], nil)
			}
			present := map[string]bool{}
			for _, id := range newIDs {
				present[id] = true
			}
			retained := []string{}
			for _, id := range oldIDs {
				if present[id] {
					retained = append(retained, id)
				}
			}
			if slices.Equal(retained, newIDs) {
				// Deletion is not a reorder. Preserve each consumed source
				// position, including removed override rules, for later revert.
				next.PrefabRuleOrders[levelID] = slices.DeleteFunc(slices.Clone(oldSlots), func(slot PrefabRuleSlot) bool {
					return slot.RuleID != "" && !present[slot.RuleID] || removedInstances[slot.InstanceID]
				})
			} else {
				next.PrefabRuleOrders[levelID] = next.prefabSlotsForRules(levelID, newRules, owners["rule"], oldSlots)
			}
		}
	}
	return next, nil
}

// Slots consume source positions, including removed-override rules. When the
// user deliberately reorders surviving rules, place those empty positions next
// to the next surviving member; deletion alone preserves the original slots.
func (p GameProject) prefabSlotsForRules(levelID string, rules []LogicRule, owners map[string]PrefabOrigin, old []PrefabRuleSlot) []PrefabRuleSlot {
	slots := []PrefabRuleSlot{}
	orders := map[string][]string{}
	cursors := map[string]int{}
	for _, in := range p.PrefabInstances {
		if in.LevelID != levelID {
			continue
		}
		order := slices.Clone(in.RuleOrder)
		if order == nil {
			if d, err := p.expandedPrefabDefinition(in.PrefabID); err == nil && d.Logic != nil {
				for _, r := range d.Logic.Rules {
					order = append(order, r.ID)
				}
			}
		}
		orders[in.ID] = order
	}
	for _, r := range rules {
		owner, owned := owners[r.ID]
		if !owned {
			slots = append(slots, PrefabRuleSlot{RuleID: r.ID})
			continue
		}
		order, live := orders[owner.InstanceID]
		if !live {
			continue
		}
		for cursors[owner.InstanceID] < len(order) {
			id := order[cursors[owner.InstanceID]]
			cursors[owner.InstanceID]++
			slots = append(slots, PrefabRuleSlot{InstanceID: owner.InstanceID})
			if id == owner.SourceID {
				break
			}
		}
	}
	for _, in := range p.PrefabInstances {
		order, live := orders[in.ID]
		if !live || len(order) == cursors[in.ID] {
			continue
		}
		position := -1
		for i, slot := range slots {
			if slot.InstanceID == in.ID {
				position = i + 1
			}
		}
		if position < 0 {
			position = len(slots)
			after := false
			for _, anchor := range old {
				if anchor.InstanceID == in.ID {
					after = true
					continue
				}
				if !after {
					continue
				}
				found := false
				for i, slot := range slots {
					if slot == anchor {
						position = i
						found = true
						break
					}
				}
				if found {
					break
				}
			}
		}
		empty := make([]PrefabRuleSlot, len(order)-cursors[in.ID])
		for i := range empty {
			empty[i].InstanceID = in.ID
		}
		slots = slices.Insert(slots, position, empty...)
	}
	return slots
}

var prefabPlacementFields = []string{"x", "y", "z", "scale", "rotation", "scale3", "parentId"}

func prefabPlacementFromObject(object Object) PrefabPlacement {
	placement := PrefabPlacement{X: object.X, Y: object.Y, Z: object.Z, Scale: object.Scale, ParentID: object.ParentID}
	if object.Rotation != nil {
		value := *object.Rotation
		placement.Rotation = &value
	}
	if object.Scale3 != nil {
		value := *object.Scale3
		placement.Scale3 = &value
	}
	return placement
}

func (p *GameProject) prefabDefinition(id string) *PrefabDefinition {
	for i := range p.Prefabs {
		if p.Prefabs[i].ID == id {
			return &p.Prefabs[i]
		}
	}
	return nil
}

func (p *GameProject) prefabInstance(id string) *PrefabInstance {
	for i := range p.PrefabInstances {
		if p.PrefabInstances[i].ID == id {
			return &p.PrefabInstances[i]
		}
	}
	return nil
}

// Include removed members too: their IDs remain reserved until unpack/removal.
func (p GameProject) prefabOwnership(levelID string) map[string]map[string]PrefabOrigin {
	result := map[string]map[string]PrefabOrigin{}
	for _, kind := range []string{"object", "variable", "rule", "function", "signal", "stateMachine"} {
		result[kind] = map[string]PrefabOrigin{}
	}
	for _, instance := range p.PrefabInstances {
		if instance.LevelID != levelID {
			continue
		}
		for kind, ids := range map[string]map[string]string{"object": instance.IDs.Objects, "variable": instance.IDs.Variables, "rule": instance.IDs.Rules, "function": instance.IDs.Functions, "signal": instance.IDs.Signals, "stateMachine": instance.IDs.StateMachines} {
			for local, effective := range ids {
				result[kind][effective] = PrefabOrigin{InstanceID: instance.ID, Kind: kind, SourceID: local}
			}
		}
	}
	return result
}

func prefabIdentityFields(kind string) []string {
	switch kind {
	case "signal":
		return []string{"name"}
	case "variable":
		return []string{"id", "scope", "owner"}
	default:
		return []string{"id"}
	}
}

func prefabSceneGroups(scene Scene) (map[string]map[string]json.RawMessage, error) {
	groups := map[string]map[string]json.RawMessage{}
	for _, kind := range []string{"object", "variable", "rule", "function", "signal", "stateMachine"} {
		groups[kind] = map[string]json.RawMessage{}
	}
	put := func(kind, id string, value any) error {
		if _, exists := groups[kind][id]; exists {
			return fmt.Errorf("%s ID가 중복되었습니다 (%s).", kind, id)
		}
		raw, err := json.Marshal(value)
		if err == nil {
			groups[kind][id] = raw
		}
		return err
	}
	for _, object := range scene.Objects {
		if err := put("object", object.ID, object); err != nil {
			return nil, err
		}
	}
	if scene.Logic != nil {
		for _, value := range scene.Logic.Variables {
			if err := put("variable", value.key(), value); err != nil {
				return nil, err
			}
		}
		for _, value := range scene.Logic.Rules {
			if err := put("rule", value.ID, value); err != nil {
				return nil, err
			}
		}
		for _, value := range scene.Logic.Functions {
			if err := put("function", value.ID, value); err != nil {
				return nil, err
			}
		}
		for _, value := range scene.Logic.Signals {
			if err := put("signal", value.Name, value); err != nil {
				return nil, err
			}
		}
		for _, value := range scene.Logic.StateMachines {
			if err := put("stateMachine", value.ID, value); err != nil {
				return nil, err
			}
		}
	}
	return groups, nil
}

func prefabLevelOwnedLogic(logic *GameplayLogic, owners map[string]map[string]PrefabOrigin) *GameplayLogic {
	copy := cloneLogic(logic)
	if copy == nil {
		return nil
	}
	copy.Variables = slices.DeleteFunc(copy.Variables, func(v LogicVariable) bool { _, ok := owners["variable"][v.key()]; return ok })
	copy.Rules = slices.DeleteFunc(copy.Rules, func(v LogicRule) bool { _, ok := owners["rule"][v.ID]; return ok })
	copy.Functions = slices.DeleteFunc(copy.Functions, func(v LogicFunction) bool { _, ok := owners["function"][v.ID]; return ok })
	copy.Signals = slices.DeleteFunc(copy.Signals, func(v LogicSignal) bool { _, ok := owners["signal"][v.Name]; return ok })
	copy.StateMachines = slices.DeleteFunc(copy.StateMachines, func(v LogicStateMachine) bool { _, ok := owners["stateMachine"][v.ID]; return ok })
	return copy
}

func prefabLogicContentsEqual(a, b *GameplayLogic) bool {
	normalize := func(logic *GameplayLogic) any {
		if logic == nil || len(logic.Variables)+len(logic.Rules)+len(logic.Signals)+len(logic.Functions)+len(logic.StateMachines) == 0 {
			return nil
		}
		copy := cloneLogic(logic)
		copy.Version = max(copy.Version, 6)
		if copy.Variables == nil {
			copy.Variables = []LogicVariable{}
		}
		if copy.Rules == nil {
			copy.Rules = []LogicRule{}
		}
		if copy.Functions == nil {
			copy.Functions = []LogicFunction{}
		}
		if copy.Signals == nil {
			copy.Signals = []LogicSignal{}
		}
		return copy
	}
	return reflect.DeepEqual(normalize(a), normalize(b))
}

func prefabJSONEqual(a, b json.RawMessage) bool {
	var left, right any
	return json.Unmarshal(a, &left) == nil && json.Unmarshal(b, &right) == nil && reflect.DeepEqual(left, right)
}

// Object keys are leaf paths; an array has no persistent element identity and
// therefore forms one property. Missing maps can be created by leaf overrides.
func prefabDiffValues(before, after map[string]any, path []string) []PrefabOverride {
	keys := map[string]bool{}
	for key := range before {
		keys[key] = true
	}
	for key := range after {
		keys[key] = true
	}
	ordered := make([]string, 0, len(keys))
	for key := range keys {
		ordered = append(ordered, key)
	}
	sort.Strings(ordered)
	var changes []PrefabOverride
	for _, key := range ordered {
		old, had := before[key]
		value, has := after[key]
		if had == has && reflect.DeepEqual(old, value) {
			continue
		}
		nextPath := append(slices.Clone(path), key)
		if !has {
			changes = append(changes, PrefabOverride{Path: nextPath, Remove: true})
			continue
		}
		newMap, isMap := value.(map[string]any)
		oldMap, wasMap := old.(map[string]any)
		if isMap && (wasMap || !had) && len(newMap) > 0 {
			changes = append(changes, prefabDiffValues(oldMap, newMap, nextPath)...)
			continue
		}
		raw, _ := json.Marshal(value)
		changes = append(changes, PrefabOverride{Path: nextPath, Value: raw})
	}
	return changes
}

func prefabPathPrefix(a, b []string) bool { return len(a) <= len(b) && slices.Equal(a, b[:len(a)]) }

func prefabAtPath(value map[string]any, path []string) (any, bool) {
	var current any = value
	for _, key := range path {
		object, ok := current.(map[string]any)
		if !ok {
			return nil, false
		}
		current, ok = object[key]
		if !ok {
			return nil, false
		}
	}
	return current, true
}

func prefabReplaceEntryOverrides(instance *PrefabInstance, origin PrefabOrigin, changes []PrefabOverride) {
	instance.Overrides = slices.DeleteFunc(instance.Overrides, func(existing PrefabOverride) bool {
		return existing.Kind == origin.Kind && existing.SourceID == origin.SourceID
	})
	instance.Overrides = append(instance.Overrides, changes...)
}

func prefabMergeOverride(instance *PrefabInstance, change PrefabOverride, updated map[string]any) error {
	for _, existing := range instance.Overrides {
		if existing.Kind == change.Kind && existing.SourceID == change.SourceID && prefabPathPrefix(existing.Path, change.Path) {
			change.Path = slices.Clone(existing.Path)
			value, exists := prefabAtPath(updated, change.Path)
			change.Remove = !exists
			change.Value = nil
			if exists {
				change.Value, _ = json.Marshal(value)
			}
			break
		}
	}
	instance.Overrides = slices.DeleteFunc(instance.Overrides, func(existing PrefabOverride) bool {
		return existing.Kind == change.Kind && existing.SourceID == change.SourceID && prefabPathPrefix(change.Path, existing.Path)
	})
	instance.Overrides = append(instance.Overrides, change)
	if len(instance.Overrides) > maxPrefabOverrides {
		return fmt.Errorf("인스턴스 재정의는 %d개까지입니다 (현재 %d개).", maxPrefabOverrides, len(instance.Overrides))
	}
	return nil
}
