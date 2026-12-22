package studioapp

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Capture transfers ownership without changing the first instance's actor IDs.
// Shared functions are copied; shared state stays explicit through inputs.
func (p GameProject) capturePrefab(req PrefabCommand) (GameProject, string, error) {
	view, err := p.resolvePrefabLevel(req.LevelID)
	if err != nil {
		return GameProject{}, "", err
	}
	name := strings.TrimSpace(req.Name)
	if !validName(name) {
		return GameProject{}, "", errors.New("프리팹 이름은 1~80자로 입력하세요.")
	}
	objects := map[string]Object{}
	for _, o := range view.Scene.Objects {
		objects[o.ID] = o
	}
	root, ok := objects[req.Selection]
	if !ok {
		return GameProject{}, "", errors.New("프리팹으로 저장할 루트 액터를 선택하세요.")
	}
	selected := map[string]bool{root.ID: true}
	for changed := true; changed; {
		changed = false
		for _, o := range view.Scene.Objects {
			if !selected[o.ID] && selected[o.ParentID] {
				selected[o.ID], changed = true, true
			}
		}
	}
	nestedSources := map[string]string{}
	nestedOwnedObjects := map[string]bool{}
	nestedIDs := map[string]bool{}
	nested := []PrefabNestedInstance{}
	for _, instance := range p.PrefabInstances {
		if instance.LevelID != req.LevelID {
			continue
		}
		owned := []string{}
		selectedCount := 0
		for objectID, origin := range view.Objects {
			if origin.InstanceID == instance.ID {
				owned = append(owned, objectID)
				if selected[objectID] {
					selectedCount++
				}
			}
		}
		if selectedCount == 0 {
			continue
		}
		if selectedCount != len(owned) {
			return GameProject{}, "", errors.New("프리팹으로 저장할 때는 기존 프리팹 인스턴스 전체를 포함하세요.")
		}
		if len(instance.Overrides) != 0 || instance.RuleOrder != nil {
			return GameProject{}, "", errors.New("재정의나 실행 순서가 있는 프리팹은 원본으로 적용하거나 복원한 뒤 중첩하세요.")
		}
		child := p.prefabDefinition(instance.PrefabID)
		if child == nil {
			return GameProject{}, "", errors.New("중첩할 프리팹 원본을 찾을 수 없습니다.")
		}
		if instance.IDs.Objects[child.RootID] == root.ID {
			return GameProject{}, "", errors.New("중첩 프리팹을 담는 원본 루트는 일반 액터여야 합니다.")
		}
		if len(child.Inputs.Actors)+len(child.Inputs.Variables)+len(child.Inputs.Signals)+len(child.Inputs.Portals) != 0 {
			return GameProject{}, "", errors.New("외부 입력이 있는 프리팹은 중첩할 수 없습니다.")
		}
		childRootID := instance.IDs.Objects[child.RootID]
		childRoot, ok := objects[childRootID]
		if !ok || !selected[childRoot.ParentID] || childRoot.ID == root.ID {
			return GameProject{}, "", errors.New("하위 프리팹은 선택한 원본 계층 안의 액터에 연결해야 합니다.")
		}
		nestedID := newPrefabID("nested")
		for nestedIDs[nestedID] {
			nestedID = newPrefabID("nested")
		}
		nestedIDs[nestedID] = true
		placement := prefabPlacementFromObject(childRoot)
		placement.ParentID = "" // The containing parent is stored on PrefabNestedInstance, not placement.
		nested = append(nested, PrefabNestedInstance{ID: nestedID, PrefabID: child.ID, ParentID: childRoot.ParentID, Placement: placement})
		nestedSources[instance.ID] = nestedID
		for _, objectID := range owned {
			nestedOwnedObjects[objectID] = true
		}
	}
	for id := range selected {
		if _, owned := view.Objects[id]; owned && !nestedOwnedObjects[id] {
			return GameProject{}, "", errors.New("이미 연결된 프리팹 계층은 먼저 연결을 해제한 뒤 저장하세요.")
		}
	}
	wantedRules := map[string]bool{}
	for _, id := range req.RuleIDs {
		if wantedRules[id] {
			return GameProject{}, "", errors.New("저장할 규칙을 중복 선택했습니다.")
		}
		if _, owned := view.Rules[id]; owned {
			return GameProject{}, "", errors.New("다른 프리팹이 소유한 규칙은 먼저 연결을 해제하세요.")
		}
		wantedRules[id] = true
	}
	wantedStateMachines := map[string]bool{}
	for _, id := range req.StateMachineIDs {
		if wantedStateMachines[id] {
			return GameProject{}, "", errors.New("저장할 상태 머신을 중복 선택했습니다.")
		}
		if _, owned := view.StateMachines[id]; owned {
			return GameProject{}, "", errors.New("다른 프리팹이 소유한 상태 머신은 먼저 연결을 해제하세요.")
		}
		wantedStateMachines[id] = true
	}
	definition := PrefabDefinition{ID: newPrefabID("prefab"), Name: name, RootID: root.ID, Objects: []Object{}, Inputs: PrefabInputs{Actors: []PrefabActorInput{}, Variables: []PrefabVariableInput{}, Signals: []PrefabSignalInput{}, Portals: []PrefabPortalInput{}}, Nested: nested}
	for _, o := range view.Scene.Objects {
		if !selected[o.ID] || nestedOwnedObjects[o.ID] {
			continue
		}
		o = clonePrefabObject(o)
		if o.ID == root.ID {
			o.X, o.Y, o.Z, o.Scale = 0, 0, 0, 1
			o.Rotation, o.Scale3, o.ParentID = nil, nil, ""
		}
		definition.Objects = append(definition.Objects, o)
	}
	logic := &GameplayLogic{Version: 6, Variables: []LogicVariable{}, Signals: []LogicSignal{}, Functions: []LogicFunction{}, Rules: []LogicRule{}}
	functions := map[string]LogicFunction{}
	if view.Scene.Logic != nil {
		logic.Version = max(logic.Version, view.Scene.Logic.Version)
		if logic.Version >= 9 {
			logic.StateMachines = []LogicStateMachine{}
		}
		for _, r := range view.Scene.Logic.Rules {
			if wantedRules[r.ID] {
				logic.Rules = append(logic.Rules, r)
			}
		}
		for _, machine := range view.Scene.Logic.StateMachines {
			if wantedStateMachines[machine.ID] {
				logic.StateMachines = append(logic.StateMachines, machine)
			}
		}
		for _, f := range view.Scene.Logic.Functions {
			functions[f.ID] = f
		}
	}
	if len(logic.Rules) != len(wantedRules) {
		return GameProject{}, "", errors.New("저장할 규칙을 현재 레벨에서 찾을 수 없습니다.")
	}
	if len(logic.StateMachines) != len(wantedStateMachines) {
		return GameProject{}, "", errors.New("저장할 상태 머신을 현재 레벨에서 찾을 수 없습니다.")
	}
	needed, err := prefabFunctionClosure(logic, functions)
	if err != nil {
		return GameProject{}, "", err
	}
	if view.Scene.Logic != nil {
		for _, f := range view.Scene.Logic.Functions {
			if needed[f.ID] {
				logic.Functions = append(logic.Functions, f)
			}
		}
	}
	// Every unselected rule and dormant function remains authored. Follow its
	// closure before deciding which function declarations can be transferred.
	outside := cloneLogic(view.Scene.Logic)
	if outside != nil {
		outside.Rules = slices.DeleteFunc(outside.Rules, func(r LogicRule) bool { return wantedRules[r.ID] })
		outside.StateMachines = slices.DeleteFunc(outside.StateMachines, func(machine LogicStateMachine) bool { return wantedStateMachines[machine.ID] })
		outside.Functions = slices.DeleteFunc(outside.Functions, func(f LogicFunction) bool { return needed[f.ID] })
	}
	shared, err := prefabFunctionClosure(outside, functions)
	if err != nil {
		return GameProject{}, "", err
	}
	for id := range needed {
		if _, owned := view.Functions[id]; owned {
			shared[id] = true
		}
	}
	// References in shared functions count as outside uses of their state.
	if outside != nil && view.Scene.Logic != nil {
		for _, f := range view.Scene.Logic.Functions {
			if needed[f.ID] && shared[f.ID] {
				outside.Functions = append(outside.Functions, f)
			}
		}
	}
	insideRefs, err := collectPrefabReferences(definition.Objects, logic)
	if err != nil {
		return GameProject{}, "", err
	}
	outsideRefs, err := collectPrefabReferences(nil, outside)
	if err != nil {
		return GameProject{}, "", err
	}
	internalVars, internalSignals := map[string]bool{}, map[string]bool{}
	variables := map[string]LogicVariable{}
	signals := map[string]string{}
	if view.Scene.Logic != nil {
		for _, v := range view.Scene.Logic.Variables {
			variables[v.key()] = v
			_, foreign := view.Variables[v.key()]
			if v.Scope == "entity" && selected[v.Owner] && outsideRefs.Variables[v.key()] {
				return GameProject{}, "", fmt.Errorf("선택 액터의 엔티티 변수 %s를 선택하지 않은 행동이나 상태 머신이 사용 중입니다. 참조를 정리한 뒤 프리팹으로 저장하세요.", v.Name)
			}
			if !foreign && (v.Scope == "entity" && selected[v.Owner] || v.Scope == "level" && insideRefs.Variables[v.key()] && !outsideRefs.Variables[v.key()]) {
				internalVars[v.key()] = true
				logic.Variables = append(logic.Variables, v)
			}
		}
		for _, machine := range logic.StateMachines {
			if !internalVars[machine.Variable] {
				return GameProject{}, "", fmt.Errorf("상태 머신 %s는 프리팹 내부의 독립 상태 변수가 필요합니다.", machine.Name)
			}
		}
		for _, s := range view.Scene.Logic.Signals {
			signals[s.Name] = s.Type
		}
		for name := range insideRefs.Signals {
			_, foreign := view.Signals[name]
			if !foreign && !outsideRefs.Signals[name] {
				internalSignals[name] = true
			}
		}
		for _, s := range view.Scene.Logic.Signals {
			if internalSignals[s.Name] {
				logic.Signals = append(logic.Signals, s)
			}
		}
	}
	bindings := prefabEmptyBindings()
	actorInputs, variableInputs, signalInputs := map[string]string{}, map[string]string{}, map[string]string{}
	hingeActorTargets := map[string]bool{}
	for _, object := range definition.Objects {
		if object.Components != nil && object.Components.Hinge != nil && !selected[object.Components.Hinge.ConnectedTo] {
			hingeActorTargets[object.Components.Hinge.ConnectedTo] = true
		}
	}
	portalInputs := map[Portal]string{}
	inputID := func(prefix string, n int) string { return fmt.Sprintf("%s_%d", prefix, n+1) }
	mapper := PrefabReferenceMapper{
		Actor: func(id string) (string, error) {
			if selected[id] {
				return id, nil
			}
			if input := actorInputs[id]; input != "" {
				return "binding:" + input, nil
			}
			o, ok := objects[id]
			if !ok {
				return "", fmt.Errorf("외부 액터 %s를 찾을 수 없습니다.", id)
			}
			input := inputID("actor", len(definition.Inputs.Actors))
			actorInputs[id] = input
			bindings.Actors[input] = id
			requires := []string{}
			if hingeActorTargets[id] && objectActorType(o).Capabilities["body"] {
				requires = append(requires, "body")
			}
			for _, r := range actorRequirements {
				if r == "body" && hingeActorTargets[id] {
					continue
				}
				if objectActorType(o).Capabilities[r] {
					requires = append(requires, r)
				}
			}
			if len(requires) == 0 {
				requires = nil
			}
			definition.Inputs.Actors = append(definition.Inputs.Actors, PrefabActorInput{ID: input, Name: o.Name, Requires: requires})
			return "binding:" + input, nil
		},
		Variable: func(key string) (string, error) {
			if internalVars[key] {
				return key, nil
			}
			if input := variableInputs[key]; input != "" {
				return "binding:" + input, nil
			}
			v, ok := variables[key]
			if !ok {
				return "", fmt.Errorf("외부 변수 %s를 찾을 수 없습니다.", key)
			}
			input := inputID("variable", len(definition.Inputs.Variables))
			variableInputs[key] = input
			bindings.Variables[input] = key
			definition.Inputs.Variables = append(definition.Inputs.Variables, PrefabVariableInput{ID: input, Name: v.Name, Type: v.Type, Options: slices.Clone(v.Options)})
			return "binding:" + input, nil
		},
		Signal: func(name string) (string, error) {
			if internalSignals[name] {
				return name, nil
			}
			if input := signalInputs[name]; input != "" {
				return "binding:" + input, nil
			}
			input := inputID("signal", len(definition.Inputs.Signals))
			signalInputs[name] = input
			bindings.Signals[input] = name
			typ := signals[name]
			if typ == "" {
				typ = "none"
			}
			definition.Inputs.Signals = append(definition.Inputs.Signals, PrefabSignalInput{ID: input, Name: name, Type: typ})
			return "binding:" + input, nil
		},
		Portal: func(portal Portal) (Portal, error) {
			input := portalInputs[portal]
			if input == "" {
				input = inputID("portal", len(definition.Inputs.Portals))
				portalInputs[portal] = input
				bindings.Portals[input] = portal
				label := "목적지 " + portal.LevelID
				if level := p.level(portal.LevelID); level != nil {
					label = level.Scene.Name
				}
				definition.Inputs.Portals = append(definition.Inputs.Portals, PrefabPortalInput{ID: input, Name: label})
			}
			return Portal{LevelID: "binding:" + input}, nil
		},
	}
	definition.Objects, definition.Logic, err = remapPrefabReferences(definition.Objects, logic, mapper)
	if err != nil {
		return GameProject{}, "", err
	}
	if len(logic.Variables)+len(logic.Rules)+len(logic.Functions)+len(logic.Signals)+len(logic.StateMachines) == 0 {
		definition.Logic = nil
	}
	// Derive only capabilities actually required by the captured behavior. Each
	// trial uses the same typed validator as source editing and placement.
	catalog, err := indexAssets(p.Assets)
	if err != nil {
		return GameProject{}, "", err
	}
	if err = validatePrefabDefinition(definition, catalog, p.ProjectFunctions, p.authoringContext()); err != nil {
		return GameProject{}, "", err
	}
	for i := range definition.Inputs.Actors {
		for n := len(definition.Inputs.Actors[i].Requires) - 1; n >= 0; n-- {
			previous := slices.Clone(definition.Inputs.Actors[i].Requires)
			candidate := slices.Delete(slices.Clone(previous), n, n+1)
			if len(candidate) == 0 {
				candidate = nil
			}
			definition.Inputs.Actors[i].Requires = candidate
			if validatePrefabDefinition(definition, catalog, p.ProjectFunctions, p.authoringContext()) != nil {
				definition.Inputs.Actors[i].Requires = previous
			}
		}
	}
	next := p.editable()
	next.Prefabs = append(next.Prefabs, definition)
	if definition.Logic != nil {
		if err = next.upgradePrefabLegacy(req.LevelID, req.UpgradeLegacyLevels); err != nil {
			return GameProject{}, "", err
		}
	}
	level := next.level(req.LevelID)
	level.Scene.Objects = slices.DeleteFunc(level.Scene.Objects, func(o Object) bool { return selected[o.ID] })
	if level.Scene.Logic != nil {
		level.Scene.Logic.Variables = slices.DeleteFunc(level.Scene.Logic.Variables, func(v LogicVariable) bool { return internalVars[v.key()] })
		level.Scene.Logic.Rules = slices.DeleteFunc(level.Scene.Logic.Rules, func(r LogicRule) bool { return wantedRules[r.ID] })
		level.Scene.Logic.Functions = slices.DeleteFunc(level.Scene.Logic.Functions, func(f LogicFunction) bool { return needed[f.ID] && !shared[f.ID] })
		level.Scene.Logic.Signals = slices.DeleteFunc(level.Scene.Logic.Signals, func(s LogicSignal) bool { return internalSignals[s.Name] })
		level.Scene.Logic.StateMachines = slices.DeleteFunc(level.Scene.Logic.StateMachines, func(machine LogicStateMachine) bool { return wantedStateMachines[machine.ID] })
	}
	ids, err := prefabIdentityIDs(definition)
	if err != nil {
		return GameProject{}, "", err
	}
	for id := range shared {
		delete(ids.Functions, id)
	}
	expanded, err := next.expandedPrefabDefinition(definition.ID)
	if err != nil {
		return GameProject{}, "", err
	}
	for instanceID, nestedID := range nestedSources {
		previous := p.prefabInstance(instanceID)
		if previous == nil {
			return GameProject{}, "", errors.New("중첩할 프리팹 인스턴스를 찾을 수 없습니다.")
		}
		child, err := p.expandedPrefabDefinition(previous.PrefabID)
		if err != nil {
			return GameProject{}, "", err
		}
		if err := preserveNestedPrefabIDs(&ids, nestedID, child, *previous); err != nil {
			return GameProject{}, "", err
		}
	}
	ids, err = next.allocatePrefabIDs(expanded, req.LevelID, ids)
	if err != nil {
		return GameProject{}, "", err
	}
	instance := PrefabInstance{ID: newPrefabID("instance"), LevelID: req.LevelID, PrefabID: definition.ID, Placement: prefabPlacementFromObject(root), IDs: ids, Bindings: bindings, Overrides: []PrefabOverride{}}
	next.PrefabInstances = slices.DeleteFunc(next.PrefabInstances, func(instance PrefabInstance) bool { return nestedSources[instance.ID] != "" })
	next.PrefabInstances = append(next.PrefabInstances, instance)
	next.promoteVersion()
	if view.Scene.Logic != nil {
		owners := clonePrefabMap(view.Rules)
		for ruleID, owner := range owners {
			if nestedID := nestedSources[owner.InstanceID]; nestedID != "" {
				owners[ruleID] = PrefabOrigin{InstanceID: instance.ID, Kind: "rule", SourceID: prefabNestedMemberID(nestedID, "rule", owner.SourceID)}
			}
		}
		for _, r := range view.Scene.Logic.Rules {
			if wantedRules[r.ID] {
				owners[r.ID] = PrefabOrigin{InstanceID: instance.ID, Kind: "rule", SourceID: r.ID}
			}
		}
		next.PrefabRuleOrders[req.LevelID] = next.prefabSlotsForRules(req.LevelID, view.Scene.Logic.Rules, owners, p.PrefabRuleOrders[req.LevelID])
	}
	if err = next.validate(); err != nil {
		return GameProject{}, "", err
	}
	return next, root.ID, nil
}

func preserveNestedPrefabIDs(target *PrefabIDs, nestedID string, source PrefabDefinition, previous PrefabInstance) error {
	sourceIDs, err := prefabIdentityIDs(source)
	if err != nil {
		return err
	}
	copyIdentity := func(kind, previousID, nextID string, destination, old map[string]string) error {
		runtimeID, ok := old[previousID]
		if !ok || runtimeID == "" || nextID == "" {
			return fmt.Errorf("중첩 프리팹 %s ID %q의 기존 배치를 찾을 수 없습니다.", kind, previousID)
		}
		if current := destination[nextID]; current != "" && current != runtimeID {
			return fmt.Errorf("중첩 프리팹 %s ID %q가 다른 구성원과 충돌합니다.", kind, nextID)
		}
		destination[nextID] = runtimeID
		return nil
	}
	objectIDs := make(map[string]string, len(sourceIDs.Objects))
	for sourceID := range sourceIDs.Objects {
		nestedSourceID := prefabNestedMemberID(nestedID, "object", sourceID)
		objectIDs[sourceID] = nestedSourceID
		if err := copyIdentity("액터", sourceID, nestedSourceID, target.Objects, previous.IDs.Objects); err != nil {
			return err
		}
	}
	if source.Logic == nil {
		return nil
	}
	for _, variable := range source.Logic.Variables {
		nestedSourceID, err := prefabNestedVariableKey(nestedID, variable, objectIDs)
		if err != nil {
			return err
		}
		if err := copyIdentity("변수", variable.key(), nestedSourceID, target.Variables, previous.IDs.Variables); err != nil {
			return err
		}
	}
	for sourceID := range sourceIDs.Rules {
		if err := copyIdentity("규칙", sourceID, prefabNestedMemberID(nestedID, "rule", sourceID), target.Rules, previous.IDs.Rules); err != nil {
			return err
		}
	}
	for sourceID := range sourceIDs.Functions {
		if err := copyIdentity("함수", sourceID, prefabNestedMemberID(nestedID, "function", sourceID), target.Functions, previous.IDs.Functions); err != nil {
			return err
		}
	}
	for sourceID := range sourceIDs.Signals {
		if err := copyIdentity("신호", sourceID, prefabNestedMemberID(nestedID, "signal", sourceID), target.Signals, previous.IDs.Signals); err != nil {
			return err
		}
	}
	for sourceID := range sourceIDs.StateMachines {
		if err := copyIdentity("상태 머신", sourceID, prefabNestedStateMachineID(nestedID, sourceID), target.StateMachines, previous.IDs.StateMachines); err != nil {
			return err
		}
	}
	return nil
}

func prefabFunctionClosure(logic *GameplayLogic, functions map[string]LogicFunction) (map[string]bool, error) {
	result := map[string]bool{}
	refs, err := collectPrefabReferences(nil, logic)
	if err != nil {
		return nil, err
	}
	pending := []string{}
	for id := range refs.Functions {
		pending = append(pending, id)
	}
	for len(pending) > 0 {
		id := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if result[id] {
			continue
		}
		result[id] = true
		function, ok := functions[id]
		if !ok {
			return nil, fmt.Errorf("캡처할 레벨 함수 %s를 찾을 수 없습니다.", id)
		}
		refs, err := collectPrefabReferences(nil, &GameplayLogic{Functions: []LogicFunction{function}})
		if err != nil {
			return nil, err
		}
		for child := range refs.Functions {
			if !result[child] {
				pending = append(pending, child)
			}
		}
	}
	return result, nil
}
