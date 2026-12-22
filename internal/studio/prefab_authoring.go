package studioapp

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
)

type PrefabCommand struct {
	Type, LevelID, Selection, Name, PrefabID, InstanceID string
	Definition                                           *PrefabDefinition
	Placement                                            *PrefabPlacement
	Bindings                                             *PrefabBindings
	RuleIDs                                              []string
	StateMachineIDs                                      []string
	OverrideIndices                                      []int
	InstanceBindings                                     []PrefabInstanceBindings
	UpgradeLegacyLevels                                  []string
	UnpackInstances                                      bool
}

func newPrefabID(prefix string) string {
	clean := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-' {
			return r
		}
		return -1
	}, prefix)
	if len(clean) > 24 {
		clean = clean[:24]
	}
	if clean == "" {
		clean = "prefab"
	}
	return clean + "_" + rand.Text()
}

// Allocate only missing member identities. Existing identities are deliberately
// retained even during capture, when their ordinary declarations still exist.
// The final transaction validator, not this draft helper, checks ownership.
func (p GameProject) allocatePrefabIDs(d PrefabDefinition, levelID string, existing PrefabIDs) (PrefabIDs, error) {
	l := p.level(levelID)
	if l == nil {
		return PrefabIDs{}, fmt.Errorf("프리팹을 배치할 레벨 %q가 없습니다.", levelID)
	}
	if expanded, err := p.expandedPrefabDefinition(d.ID); err == nil {
		d = expanded
	} else if p.prefabDefinition(d.ID) != nil {
		return PrefabIDs{}, err
	}
	expected, err := prefabIdentityIDs(d)
	if err != nil {
		return PrefabIDs{}, err
	}
	out := prefabEmptyIDs()
	used := map[string]bool{}
	reserve := func(ids PrefabIDs) {
		for _, group := range []map[string]string{ids.Objects, ids.Variables, ids.Rules, ids.Functions, ids.Signals, ids.StateMachines} {
			for _, value := range group {
				used[value] = true
			}
		}
	}
	for _, o := range l.Scene.Objects {
		used[o.ID] = true
	}
	if logic := l.Scene.Logic; logic != nil {
		for _, v := range logic.Variables {
			used[v.key()] = true
		}
		for _, r := range logic.Rules {
			used[r.ID] = true
		}
		for _, f := range logic.Functions {
			used[f.ID] = true
		}
		for _, machine := range logic.StateMachines {
			used[machine.ID] = true
		}
		refs, e := collectPrefabReferences(nil, logic)
		if e != nil {
			return out, e
		}
		for signal := range refs.Signals {
			used[signal] = true
		}
		for _, signal := range logic.Signals {
			used[signal.Name] = true
		}
	}
	for _, in := range p.PrefabInstances {
		if in.LevelID == levelID {
			reserve(in.IDs)
		}
	}
	reserve(existing)
	fresh := func(kind string, wrap func(string) string) string {
		for {
			value := newPrefabID(kind)
			if wrap != nil {
				value = wrap(value)
			}
			if !used[value] {
				used[value] = true
				return value
			}
		}
	}
	for _, g := range []struct {
		kind            string
		want, old, next map[string]string
	}{{"actor", expected.Objects, existing.Objects, out.Objects}, {"rule", expected.Rules, existing.Rules, out.Rules}, {"function", expected.Functions, existing.Functions, out.Functions}, {"signal", expected.Signals, existing.Signals, out.Signals}, {"state machine", expected.StateMachines, existing.StateMachines, out.StateMachines}} {
		keys := make([]string, 0, len(g.want))
		for key := range g.want {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			if value := g.old[key]; value != "" {
				g.next[key] = value
			} else if g.kind == "state machine" {
				for {
					candidate := newPrefabID("f")
					candidate = strings.TrimPrefix(candidate, "f_")
					if len(candidate) > 15 {
						candidate = candidate[:15]
					}
					candidate = "f" + candidate
					if !used[candidate] {
						used[candidate] = true
						g.next[key] = candidate
						break
					}
				}
			} else {
				g.next[key] = fresh(g.kind, nil)
			}
		}
	}
	if d.Logic != nil {
		for _, v := range d.Logic.Variables {
			key := v.key()
			if value := existing.Variables[key]; value != "" {
				out.Variables[key] = value
				continue
			}
			prefix := "level:"
			if v.Scope == "entity" {
				prefix = "entity:" + out.Objects[v.Owner] + ":"
			}
			out.Variables[key] = fresh("variable", func(id string) string { return prefix + id })
		}
	}
	if err := validatePrefabIDs(d, out); err != nil {
		return PrefabIDs{}, err
	}
	return out, nil
}
func clonePrefabProject(p GameProject) GameProject {
	next := p.editable()
	for i := range next.Levels {
		next.Levels[i].Scene = clonePrefabScene(next.Levels[i].Scene)
	}
	next.Assets = clonePrefabAssets(p.Assets)
	return next
}
func (p *GameProject) upgradePrefabLegacy(levelID string, requested []string) error {
	l := p.level(levelID)
	if l == nil {
		return fmt.Errorf("행동을 전환할 레벨 %q가 없습니다.", levelID)
	}
	if l.Scene.Logic == nil || l.Scene.Logic.Version >= 3 {
		return nil
	}
	if !slices.Contains(requested, levelID) {
		return fmt.Errorf("레벨 %s의 행동 형식 %d는 명시적인 행동 6 전환이 필요합니다. 포탈·승패가 현재 흐름과 남은 이벤트를 종료합니다.", l.Scene.Name, l.Scene.Logic.Version)
	}
	l.Scene.Logic = cloneLogic(l.Scene.Logic)
	l.Scene.Logic.Version = 6
	if l.Scene.Logic.Signals == nil {
		l.Scene.Logic.Signals = []LogicSignal{}
	}
	if l.Scene.Logic.Functions == nil {
		l.Scene.Logic.Functions = []LogicFunction{}
	}
	l.Scene.promoteVersion()
	return nil
}
func (p GameProject) editPrefab(req PrefabCommand) (GameProject, string, error) {
	if p.level(req.LevelID) == nil {
		return GameProject{}, "", fmt.Errorf("프리팹을 편집할 레벨을 선택하세요.")
	}
	if err := p.validate(); err != nil {
		return GameProject{}, "", err
	}
	requested := map[string]bool{}
	for _, id := range req.UpgradeLegacyLevels {
		if requested[id] || p.level(id) == nil {
			return GameProject{}, "", fmt.Errorf("행동 전환 레벨 %q가 중복되거나 존재하지 않습니다.", id)
		}
		requested[id] = true
	}
	next := clonePrefabProject(p)
	selection := ""
	var err error
	switch req.Type {
	case "prefabCreate":
		next, selection, err = next.capturePrefab(req)
	case "prefabPlace":
		selection, err = next.placePrefab(req)
	case "prefabUpdate":
		if req.Definition == nil {
			err = fmt.Errorf("변경할 프리팹 원본이 필요합니다.")
		} else {
			err = next.updatePrefabDefinition(*req.Definition, req.InstanceBindings, req.UpgradeLegacyLevels)
			if err == nil {
				selection = next.prefabSelection(req.Definition.ID, req.LevelID)
			}
		}
	case "prefabBind", "prefabRevert", "prefabApply", "prefabUnpack", "prefabVariantCreate":
		in := next.prefabInstance(req.InstanceID)
		if in == nil || in.LevelID != req.LevelID {
			err = fmt.Errorf("현재 레벨의 프리팹 인스턴스를 선택하세요.")
			break
		}
		d := next.prefabDefinition(in.PrefabID)
		selection = in.IDs.Objects[d.RootID]
		switch req.Type {
		case "prefabBind":
			if req.Bindings == nil {
				err = fmt.Errorf("프리팹 입력 연결이 필요합니다.")
			} else {
				in.Bindings = clonePrefabInstances([]PrefabInstance{{Bindings: *req.Bindings}})[0].Bindings
			}
		case "prefabRevert":
			err = revertPrefabInstance(in, req.OverrideIndices)
		case "prefabApply":
			err = next.applyPrefabInstance(req.InstanceID, req.UpgradeLegacyLevels)
		case "prefabUnpack":
			err = next.unpackPrefabInstance(req.InstanceID)
		case "prefabVariantCreate":
			selection, err = next.createPrefabVariant(req)
		}
	case "prefabDelete":
		err = next.deletePrefabDefinition(req.PrefabID, req.UnpackInstances)
	default:
		err = fmt.Errorf("지원하지 않는 프리팹 명령 %q입니다.", req.Type)
	}
	if err != nil {
		return GameProject{}, "", err
	}
	// Explicit upgrade permissions must concern the definition being changed,
	// never unrelated levels silently altered by a broad request.
	for id := range requested {
		before := p.level(id)
		after := next.level(id)
		if before == nil || after == nil || before.Scene.Logic == nil || before.Scene.Logic.Version >= 3 || after.Scene.Logic == nil || after.Scene.Logic.Version != 6 {
			return GameProject{}, "", fmt.Errorf("레벨 %s는 이번 작업에서 필요한 구형 행동 전환 대상이 아닙니다.", id)
		}
	}
	next.promoteVersion()
	if err = next.repairDestinationsFrom(&p); err != nil {
		return GameProject{}, "", err
	}
	if err = next.validate(); err != nil {
		return GameProject{}, "", err
	}
	raw, err := next.portable()
	if err != nil {
		return GameProject{}, "", err
	}
	if len(raw) > maxGameFileBytes {
		return GameProject{}, "", fmt.Errorf("프로젝트 파일은 32 MiB까지입니다.")
	}
	return next, selection, nil
}
func (p GameProject) prefabSelection(prefabID, levelID string) string {
	d := p.prefabDefinition(prefabID)
	if d == nil {
		return ""
	}
	for _, in := range p.PrefabInstances {
		if in.LevelID == levelID && in.PrefabID == prefabID {
			return in.IDs.Objects[d.RootID]
		}
	}
	return ""
}
func (p *GameProject) placePrefab(req PrefabCommand) (string, error) {
	d := p.prefabDefinition(req.PrefabID)
	if d == nil {
		return "", fmt.Errorf("배치할 프리팹 원본을 찾을 수 없습니다.")
	}
	if req.Placement == nil || req.Bindings == nil {
		return "", fmt.Errorf("프리팹 배치와 모든 입력 연결을 지정하세요.")
	}
	effective, err := p.expandedPrefabDefinition(req.PrefabID)
	if err != nil {
		return "", err
	}
	if effective.Logic != nil {
		if err := p.upgradePrefabLegacy(req.LevelID, req.UpgradeLegacyLevels); err != nil {
			return "", err
		}
	}
	ids, err := p.allocatePrefabIDs(*d, req.LevelID, prefabEmptyIDs())
	if err != nil {
		return "", err
	}
	id := newPrefabID("instance")
	for p.prefabInstance(id) != nil {
		id = newPrefabID("instance")
	}
	in := clonePrefabInstances([]PrefabInstance{{ID: id, LevelID: req.LevelID, PrefabID: d.ID, Placement: *req.Placement, IDs: ids, Bindings: *req.Bindings, Overrides: []PrefabOverride{}}})[0]
	p.PrefabInstances = append(p.PrefabInstances, in)
	p.ensurePrefabRuleSlots(in)
	return ids.Objects[d.RootID], nil
}
func (p *GameProject) ensurePrefabRuleSlots(in PrefabInstance) {
	slots, explicit := p.PrefabRuleOrders[in.LevelID]
	if !explicit || len(in.IDs.Rules) == 0 {
		return
	}
	for _, slot := range slots {
		if slot.InstanceID == in.ID {
			return
		}
	}
	p.PrefabRuleOrders[in.LevelID] = append(slots, PrefabRuleSlot{InstanceID: in.ID})
}
func (p *GameProject) updatePrefabDefinition(definition PrefabDefinition, updates []PrefabInstanceBindings, upgrades []string) error {
	old := p.prefabDefinition(definition.ID)
	if old == nil {
		return fmt.Errorf("수정할 프리팹 원본 %q를 찾을 수 없습니다.", definition.ID)
	}
	if old.VariantOf != "" {
		return fmt.Errorf("상속 변형은 원본 편집 창에서 직접 덮어쓰지 않습니다. 변형을 배치해 원하는 재정의를 만든 뒤 새 변형으로 저장하세요.")
	}
	bindings := map[string]PrefabBindings{}
	for _, change := range updates {
		in := p.prefabInstance(change.InstanceID)
		if _, duplicate := bindings[change.InstanceID]; duplicate || in == nil || !p.prefabDerivesFrom(in.PrefabID, definition.ID) {
			return fmt.Errorf("입력 연결 갱신에 중복되거나 무관한 인스턴스 %q가 있습니다.", change.InstanceID)
		}
		bindings[change.InstanceID] = clonePrefabInstances([]PrefabInstance{{Bindings: change.Bindings}})[0].Bindings
	}
	*old = clonePrefabs([]PrefabDefinition{definition})[0]
	if err := p.syncPrefabVariantHeaders(); err != nil {
		return err
	}
	for i := range p.PrefabInstances {
		in := &p.PrefabInstances[i]
		expanded, err := p.expandedPrefabDefinition(in.PrefabID)
		if err != nil {
			return err
		}
		ids, err := prefabIdentityIDs(expanded)
		if err != nil {
			return err
		}
		members := map[string]map[string]string{"object": ids.Objects, "variable": ids.Variables, "rule": ids.Rules, "function": ids.Functions, "signal": ids.Signals, "stateMachine": ids.StateMachines}
		for _, override := range in.Overrides {
			if _, ok := members[override.Kind][override.SourceID]; !ok {
				return fmt.Errorf("레벨 %s 인스턴스 %s의 %s %s에 재정의가 남아 원본에서 삭제할 수 없습니다.", in.LevelID, in.ID, override.Kind, override.SourceID)
			}
		}
		if expanded.Logic != nil {
			if err := p.upgradePrefabLegacy(in.LevelID, upgrades); err != nil {
				return err
			}
		}
		nextIDs, e := p.allocatePrefabIDs(expanded, in.LevelID, in.IDs)
		if e != nil {
			return e
		}
		in.IDs = nextIDs
		in.RuleOrder = reconcilePrefabRuleOrder(in.RuleOrder, expanded)
		if change, ok := bindings[in.ID]; ok {
			in.Bindings = change
		}
		p.ensurePrefabRuleSlots(*in)
	}
	return nil
}

func (p GameProject) prefabDerivesFrom(prefabID, ancestorID string) bool {
	seen := map[string]bool{}
	for depth := 0; prefabID != "" && depth <= maxPrefabDepth; depth++ {
		if prefabID == ancestorID {
			return true
		}
		if seen[prefabID] {
			return false
		}
		seen[prefabID] = true
		definition := p.prefabDefinition(prefabID)
		if definition == nil {
			return false
		}
		prefabID = definition.VariantOf
	}
	return false
}

func (p *GameProject) syncPrefabVariantHeaders() error {
	visiting := map[string]bool{}
	done := map[string]bool{}
	var syncOne func(string) error
	syncOne = func(id string) error {
		if done[id] {
			return nil
		}
		d := p.prefabDefinition(id)
		if d == nil {
			return fmt.Errorf("프리팹 원본 %q가 없습니다.", id)
		}
		if visiting[id] {
			return fmt.Errorf("프리팹 변형 순환 참조가 있습니다 (%s).", id)
		}
		visiting[id] = true
		defer delete(visiting, id)
		if d.VariantOf != "" {
			if err := syncOne(d.VariantOf); err != nil {
				return err
			}
			parent, err := p.expandedPrefabDefinition(d.VariantOf)
			if err != nil {
				return err
			}
			d.RootID = parent.RootID
			d.Inputs = clonePrefabs([]PrefabDefinition{{Inputs: parent.Inputs}})[0].Inputs
		}
		done[id] = true
		return nil
	}
	for _, definition := range p.Prefabs {
		if err := syncOne(definition.ID); err != nil {
			return err
		}
	}
	return nil
}

func (p *GameProject) createPrefabVariant(req PrefabCommand) (string, error) {
	in := p.prefabInstance(req.InstanceID)
	if in == nil {
		return "", fmt.Errorf("변형으로 저장할 프리팹 인스턴스를 찾을 수 없습니다.")
	}
	if p.level(in.LevelID) == nil {
		return "", fmt.Errorf("변형을 저장할 레벨이 없습니다.")
	}
	base := p.prefabDefinition(in.PrefabID)
	if base == nil {
		return "", fmt.Errorf("변형의 부모 프리팹 원본을 찾을 수 없습니다.")
	}
	if len(p.Prefabs) >= maxPrefabDefinitions {
		return "", fmt.Errorf("프로젝트 프리팹은 %d개까지입니다.", maxPrefabDefinitions)
	}
	name := strings.TrimSpace(req.Name)
	if !validName(name) {
		return "", fmt.Errorf("프리팹 변형 이름은 1~80자여야 합니다.")
	}
	for _, existing := range p.Prefabs {
		if strings.EqualFold(existing.Name, name) {
			return "", fmt.Errorf("같은 이름의 프리팹이 있습니다: %s", existing.Name)
		}
	}
	effective, err := p.expandedPrefabDefinition(in.PrefabID)
	if err != nil {
		return "", err
	}
	authoring7 := p.Version >= 12 && effective.Logic != nil && effective.Logic.Version >= 7
	converted, err := prefabVariantOverridesFromInstance(effective, *in, authoring7)
	if err != nil {
		return "", err
	}
	id := newPrefabID("prefab_variant")
	for p.prefabDefinition(id) != nil {
		id = newPrefabID("prefab_variant")
	}
	variant := PrefabDefinition{
		ID:        id,
		Name:      name,
		RootID:    effective.RootID,
		Objects:   []Object{},
		Inputs:    clonePrefabs([]PrefabDefinition{{Inputs: effective.Inputs}})[0].Inputs,
		VariantOf: in.PrefabID,
		Overrides: converted,
	}
	if in.RuleOrder != nil {
		variant.RuleOrder = append([]string{}, in.RuleOrder...)
	}
	p.Prefabs = append(p.Prefabs, variant)
	in.PrefabID = variant.ID
	in.Overrides = []PrefabOverride{}
	in.RuleOrder = nil
	if _, err = p.expandedPrefabDefinition(variant.ID); err != nil {
		return "", err
	}
	ids, err := prefabIdentityIDs(effective)
	if err != nil {
		return "", err
	}
	if !equalPrefabIdentityIDs(ids, in.IDs) {
		return "", fmt.Errorf("변형 저장 전 인스턴스 ID가 현재 부모 원본과 일치하지 않습니다.")
	}
	p.ensurePrefabRuleSlots(*in)
	return in.IDs.Objects[variant.RootID], nil
}

func prefabVariantOverridesFromInstance(definition PrefabDefinition, in PrefabInstance, authoring7 bool) ([]PrefabOverride, error) {
	if in.Overrides == nil || len(in.Overrides) > maxPrefabOverrides {
		return nil, fmt.Errorf("인스턴스 재정의 배열이 잘못되었습니다.")
	}
	objects, logic, err := remapPrefabReferences(definition.Objects, definition.Logic, prefabReferenceMapper(in.IDs, in.Bindings))
	if err != nil {
		return nil, err
	}
	for i := range objects {
		objects[i].ID = in.IDs.Objects[definition.Objects[i].ID]
	}
	if logic != nil {
		for i := range logic.Variables {
			if err := setPrefabVariableKey(&logic.Variables[i], in.IDs.Variables[definition.Logic.Variables[i].key()]); err != nil {
				return nil, err
			}
		}
		for i := range logic.Rules {
			logic.Rules[i].ID = in.IDs.Rules[definition.Logic.Rules[i].ID]
		}
		for i := range logic.Functions {
			logic.Functions[i].ID = in.IDs.Functions[definition.Logic.Functions[i].ID]
		}
		for i := range logic.Signals {
			logic.Signals[i].Name = in.IDs.Signals[definition.Logic.Signals[i].Name]
		}
		for i := range logic.StateMachines {
			logic.StateMachines[i].ID = in.IDs.StateMachines[definition.Logic.StateMachines[i].ID]
		}
	}
	if _, err := applyPrefabOverrides(definition, in, &objects, logic, authoring7); err != nil {
		return nil, err
	}
	objects, logic, err = remapPrefabReferences(objects, logic, prefabInverseMapper(in))
	if err != nil {
		return nil, err
	}
	for i := range objects {
		objects[i].ID = definition.Objects[i].ID
	}
	if logic != nil {
		for i := range logic.Variables {
			if err := setPrefabVariableKey(&logic.Variables[i], definition.Logic.Variables[i].key()); err != nil {
				return nil, err
			}
		}
		for i := range logic.Rules {
			logic.Rules[i].ID = definition.Logic.Rules[i].ID
		}
		for i := range logic.Functions {
			logic.Functions[i].ID = definition.Logic.Functions[i].ID
		}
		for i := range logic.Signals {
			logic.Signals[i].Name = definition.Logic.Signals[i].Name
		}
		for i := range logic.StateMachines {
			logic.StateMachines[i].ID = definition.Logic.StateMachines[i].ID
		}
	}
	groups, err := prefabSceneGroups(Scene{Objects: objects, Logic: logic})
	if err != nil {
		return nil, err
	}
	result := make([]PrefabOverride, len(in.Overrides))
	for i, patch := range in.Overrides {
		result[i] = patch
		result[i].Path = append([]string{}, patch.Path...)
		if patch.Remove {
			continue
		}
		raw := groups[patch.Kind][patch.SourceID]
		for _, key := range patch.Path {
			fields, err := objectFields(raw)
			if err != nil {
				return nil, err
			}
			raw = fields[key]
		}
		if len(raw) == 0 {
			return nil, fmt.Errorf("변형 값으로 바꿀 재정의 경로를 찾을 수 없습니다.")
		}
		result[i].Value = append(json.RawMessage(nil), raw...)
	}
	return result, nil
}

func equalPrefabIdentityIDs(a, b PrefabIDs) bool {
	return samePrefabIdentityKeys(a.Objects, b.Objects) && samePrefabIdentityKeys(a.Variables, b.Variables) &&
		samePrefabIdentityKeys(a.Rules, b.Rules) && samePrefabIdentityKeys(a.Functions, b.Functions) &&
		samePrefabIdentityKeys(a.Signals, b.Signals) && samePrefabIdentityKeys(a.StateMachines, b.StateMachines)
}

func samePrefabIdentityKeys(source, instance map[string]string) bool {
	if len(source) != len(instance) {
		return false
	}
	for id := range source {
		if instance[id] == "" {
			return false
		}
	}
	return true
}

func revertPrefabInstance(in *PrefabInstance, indices []int) error {
	if indices == nil {
		return fmt.Errorf("복원할 재정의 목록이 필요합니다.")
	}
	selected := map[int]bool{}
	for _, i := range indices {
		if i < 0 || i > len(in.Overrides) || i == len(in.Overrides) && in.RuleOrder == nil || selected[i] {
			return fmt.Errorf("복원할 재정의 번호 %d가 중복되거나 존재하지 않습니다.", i)
		}
		selected[i] = true
	}
	if selected[len(in.Overrides)] {
		in.RuleOrder = nil
	}
	next := []PrefabOverride{}
	for i, override := range in.Overrides {
		if !selected[i] {
			next = append(next, override)
		}
	}
	in.Overrides = next
	return nil
}
func (p *GameProject) unpackPrefabInstance(instanceID string) error {
	in := p.prefabInstance(instanceID)
	if in == nil {
		return fmt.Errorf("연결 해제할 인스턴스를 찾을 수 없습니다.")
	}
	effective, err := p.expandedPrefabDefinition(in.PrefabID)
	if err != nil {
		return err
	}
	view, err := p.resolvePrefabLevel(in.LevelID)
	if err != nil {
		return err
	}
	level := p.level(in.LevelID)
	for _, o := range view.Scene.Objects {
		if view.Objects[o.ID].InstanceID == instanceID {
			level.Scene.Objects = append(level.Scene.Objects, clonePrefabObject(o))
		}
	}
	hasLogic := effective.Logic != nil
	for _, group := range []map[string]PrefabOrigin{view.Variables, view.Rules, view.Functions, view.Signals} {
		for _, owner := range group {
			if owner.InstanceID == instanceID {
				hasLogic = true
			}
		}
	}
	if hasLogic {
		if level.Scene.Logic == nil {
			level.Scene.Logic = &GameplayLogic{Version: 6, Variables: []LogicVariable{}, Signals: []LogicSignal{}, Functions: []LogicFunction{}, Rules: []LogicRule{}}
		}
		base := level.Scene.Logic
		base.Version = max(base.Version, view.Scene.Logic.Version, 6)
		if base.Signals == nil {
			base.Signals = []LogicSignal{}
		}
		if base.Functions == nil {
			base.Functions = []LogicFunction{}
		}
		effective := cloneLogic(view.Scene.Logic)
		for _, v := range effective.Variables {
			if view.Variables[v.key()].InstanceID == instanceID {
				base.Variables = append(base.Variables, v)
			}
		}
		for _, r := range effective.Rules {
			if view.Rules[r.ID].InstanceID == instanceID {
				base.Rules = append(base.Rules, r)
			}
		}
		for _, f := range effective.Functions {
			if view.Functions[f.ID].InstanceID == instanceID {
				base.Functions = append(base.Functions, f)
			}
		}
		for _, s := range effective.Signals {
			if view.Signals[s.Name].InstanceID == instanceID {
				base.Signals = append(base.Signals, s)
			}
		}
	}
	p.PrefabRuleOrders[in.LevelID] = p.materializePrefabRuleSlots(*in, view, true)

	level.Scene.promoteVersion()
	p.PrefabInstances = slices.DeleteFunc(p.PrefabInstances, func(v PrefabInstance) bool { return v.ID == instanceID })
	return nil
}
func (s Scene) LogicRules() []LogicRule {
	if s.Logic == nil {
		return nil
	}
	return s.Logic.Rules
}
func (p *GameProject) deletePrefabDefinition(prefabID string, unpack bool) error {
	if p.prefabDefinition(prefabID) == nil {
		return fmt.Errorf("삭제할 프리팹 원본을 찾을 수 없습니다.")
	}
	for _, owner := range p.spawnReferenceOwners(prefabID) {
		return fmt.Errorf("프리팹 생성 행동이 %s에서 이 원본을 사용합니다. 먼저 생성 사용처를 수정하세요.", owner)
	}
	for _, definition := range p.Prefabs {
		if definition.ID == prefabID {
			continue
		}
		if definition.VariantOf == prefabID {
			return fmt.Errorf("프리팹 %s를 바탕으로 만든 변형 %s가 있습니다. 하위 변형부터 삭제하세요.", p.prefabDefinition(prefabID).Name, definition.Name)
		}
		for _, nested := range definition.Nested {
			if nested.PrefabID == prefabID {
				return fmt.Errorf("프리팹 %s가 하위 원본으로 사용 중입니다. 먼저 부모 원본에서 연결을 제거하세요.", definition.Name)
			}
		}
	}
	instances := []string{}
	for _, in := range p.PrefabInstances {
		if in.PrefabID == prefabID {
			instances = append(instances, in.ID)
		}
	}
	if len(instances) > 0 && !unpack {
		return fmt.Errorf("프리팹을 사용하는 인스턴스 %d개가 있습니다. 연결 해제 후 원본 삭제를 선택하세요.", len(instances))
	}
	for _, id := range instances {
		if err := p.unpackPrefabInstance(id); err != nil {
			return err
		}
	}
	p.Prefabs = slices.DeleteFunc(p.Prefabs, func(d PrefabDefinition) bool { return d.ID == prefabID })
	return nil
}

// A reference can be promoted only through an unambiguous owned identity or
// declared binding. Invalid sentinels survive only in changed override paths;
// unchanged source paths are never reconstructed from the effective scene.
func prefabInverseMapper(in PrefabInstance) PrefabReferenceMapper {
	reverse := func(ids, bindings map[string]string) func(string) (string, error) {
		return func(value string) (string, error) {
			for source, effective := range ids {
				if effective == value {
					return source, nil
				}
			}
			matches := []string{}
			for id, effective := range bindings {
				if effective == value {
					matches = append(matches, id)
				}
			}
			if len(matches) == 1 {
				return "binding:" + matches[0], nil
			}
			return "binding:!프리팹_미연결_또는_모호한_참조!", nil
		}
	}
	return PrefabReferenceMapper{Actor: reverse(in.IDs.Objects, in.Bindings.Actors), Variable: reverse(in.IDs.Variables, in.Bindings.Variables), Signal: reverse(in.IDs.Signals, in.Bindings.Signals), Function: reverse(in.IDs.Functions, nil), StateMachine: reverse(in.IDs.StateMachines, nil), Portal: func(portal Portal) (Portal, error) {
		matches := []string{}
		for id, value := range in.Bindings.Portals {
			if value == portal {
				matches = append(matches, id)
			}
		}
		if len(matches) == 1 {
			return Portal{LevelID: "binding:" + matches[0]}, nil
		}
		return Portal{LevelID: "binding:!프리팹_미연결_또는_모호한_포탈!"}, nil
	}}
}
func (p *GameProject) applyPrefabInstance(instanceID string, upgrades []string) error {
	in := p.prefabInstance(instanceID)
	if in == nil {
		return fmt.Errorf("원본에 적용할 인스턴스를 찾을 수 없습니다.")
	}
	definitionSource := p.prefabDefinition(in.PrefabID)
	if definitionSource != nil && definitionSource.VariantOf != "" {
		return fmt.Errorf("상속 변형에는 재정의를 직접 적용할 수 없습니다. 현재 인스턴스 값을 새 변형으로 저장하세요.")
	}
	if len(in.Overrides) == 0 && in.RuleOrder == nil {
		return nil
	}
	if definitionSource != nil && len(definitionSource.Nested) > 0 {
		direct, err := prefabIdentityIDs(*definitionSource)
		if err != nil {
			return err
		}
		for _, patch := range in.Overrides {
			members := map[string]map[string]string{"object": direct.Objects, "variable": direct.Variables, "rule": direct.Rules, "function": direct.Functions, "signal": direct.Signals, "stateMachine": direct.StateMachines}
			if _, ok := members[patch.Kind][patch.SourceID]; !ok {
				return fmt.Errorf("하위 프리팹 원본의 재정의는 하위 원본을 편집한 뒤 인스턴스에서 복원하세요.")
			}
		}
	}

	view, err := p.resolvePrefabLevel(in.LevelID)
	if err != nil {
		return err
	}
	// Promotion must preserve this instance's current interleaving even when
	// a removed inherited rule becomes a real source-member deletion.
	appliedSlots := p.materializePrefabRuleSlots(*in, view, false)
	definition := clonePrefabs([]PrefabDefinition{*p.prefabDefinition(in.PrefabID)})[0]
	// The effective level validates new typed override values. Promote the source
	// only if the applied behavior actually requires 7, not for an object edit.
	authoring7 := p.Version >= 12 && view.Scene.Logic != nil && view.Scene.Logic.Version >= 7
	objects, logic, err := remapPrefabReferences(definition.Objects, definition.Logic, prefabReferenceMapper(in.IDs, in.Bindings))
	if err != nil {
		return err
	}
	for i := range objects {
		objects[i].ID = in.IDs.Objects[definition.Objects[i].ID]
	}
	if logic != nil {
		for i := range logic.Variables {
			if err := setPrefabVariableKey(&logic.Variables[i], in.IDs.Variables[definition.Logic.Variables[i].key()]); err != nil {
				return err
			}
		}
		for i := range logic.Rules {
			logic.Rules[i].ID = in.IDs.Rules[definition.Logic.Rules[i].ID]
		}
		for i := range logic.Functions {
			logic.Functions[i].ID = in.IDs.Functions[definition.Logic.Functions[i].ID]
		}
		for i := range logic.Signals {
			logic.Signals[i].Name = in.IDs.Signals[definition.Logic.Signals[i].Name]
		}
	}
	_, err = applyPrefabOverrides(definition, *in, &objects, logic, authoring7)
	if err != nil {
		return err
	}
	objects, logic, err = remapPrefabReferences(objects, logic, prefabInverseMapper(*in))
	if err != nil {
		return err
	}
	for i := range objects {
		objects[i].ID = definition.Objects[i].ID
	}
	if logic != nil {
		for i := range logic.Variables {
			if err := setPrefabVariableKey(&logic.Variables[i], definition.Logic.Variables[i].key()); err != nil {
				return err
			}
		}
		for i := range logic.Rules {
			logic.Rules[i].ID = definition.Logic.Rules[i].ID
		}
		for i := range logic.Functions {
			logic.Functions[i].ID = definition.Logic.Functions[i].ID
		}
		for i := range logic.Signals {
			logic.Signals[i].Name = definition.Logic.Signals[i].Name
		}
	}
	groups, err := prefabSceneGroups(Scene{Objects: objects, Logic: logic})
	if err != nil {
		return err
	}
	localOverrides := []PrefabOverride{}
	for _, patch := range in.Overrides {
		next := patch
		if !patch.Remove {
			raw := groups[patch.Kind][patch.SourceID]
			for _, key := range patch.Path {
				fields, e := objectFields(raw)
				if e != nil {
					return e
				}
				raw = fields[key]
			}
			if len(raw) == 0 {
				return fmt.Errorf("재정의 경로의 원본 적용 값을 찾을 수 없습니다.")
			}
			next.Value = append(json.RawMessage(nil), raw...)
		}
		localOverrides = append(localOverrides, next)
	}
	local := PrefabInstance{Overrides: localOverrides}
	removed, err := applyPrefabOverrides(definition, local, &definition.Objects, definition.Logic, authoring7)
	if err != nil {
		return err
	}
	definition.Objects = slices.DeleteFunc(definition.Objects, func(o Object) bool { return removed["object\x00"+o.ID] })
	if definition.Logic != nil {
		l := definition.Logic
		l.Variables = slices.DeleteFunc(l.Variables, func(v LogicVariable) bool { return removed["variable\x00"+v.key()] })
		l.Rules = slices.DeleteFunc(l.Rules, func(r LogicRule) bool { return removed["rule\x00"+r.ID] })
		l.Functions = slices.DeleteFunc(l.Functions, func(f LogicFunction) bool { return removed["function\x00"+f.ID] })
		l.Signals = slices.DeleteFunc(l.Signals, func(s LogicSignal) bool { return removed["signal\x00"+s.Name] })
		if in.RuleOrder != nil {
			byID := map[string]LogicRule{}
			for _, rule := range l.Rules {
				byID[rule.ID] = rule
			}
			l.Rules = []LogicRule{}
			for _, id := range in.RuleOrder {
				if rule, ok := byID[id]; ok {
					l.Rules = append(l.Rules, rule)
				}
			}
		}
	}
	if authoring7 && logicUsesLifecycle(definition.Logic) {
		definition.Logic.Version = 7
	}
	levelID := in.LevelID
	in.Overrides = []PrefabOverride{}
	in.RuleOrder = nil
	if err := p.updatePrefabDefinition(definition, nil, upgrades); err != nil {
		return err
	}
	p.PrefabRuleOrders[levelID] = appliedSlots
	return nil
}

// Replace only one instance's slots, retaining every other instance's slots and
// their empty inherited positions. unpack writes ordinary IDs; apply writes one
// slot per currently effective rule, dropping only the promoted removal holes.
func (p GameProject) materializePrefabRuleSlots(in PrefabInstance, view PrefabLevelView, unpack bool) []PrefabRuleSlot {
	slots, explicit := p.PrefabRuleOrders[in.LevelID]
	if !explicit {
		slots = []PrefabRuleSlot{}
		for _, rule := range view.Scene.LogicRules() {
			if view.Rules[rule.ID].InstanceID == "" {
				slots = append(slots, PrefabRuleSlot{RuleID: rule.ID})
			}
		}
		for _, other := range p.PrefabInstances {
			if other.LevelID == in.LevelID && len(other.IDs.Rules) > 0 {
				slots = append(slots, PrefabRuleSlot{InstanceID: other.ID})
			}
		}
	}
	order := in.RuleOrder
	if order == nil {
		if d, err := p.expandedPrefabDefinition(in.PrefabID); err == nil && d.Logic != nil {
			for _, rule := range d.Logic.Rules {
				order = append(order, rule.ID)
			}
		}
	}
	rules := make([]string, len(order))
	for i, sourceID := range order {
		id := in.IDs.Rules[sourceID]
		if view.Rules[id].InstanceID == in.ID {
			rules[i] = id
		}
	}
	last := -1
	for i, slot := range slots {
		if slot.InstanceID == in.ID {
			last = i
		}
	}
	result := []PrefabRuleSlot{}
	cursor := 0
	for i, slot := range slots {
		if slot.InstanceID != in.ID {
			result = append(result, slot)
			continue
		}
		end := min(cursor+1, len(rules))
		if i == last {
			end = len(rules)
		}
		for cursor < end {
			id := rules[cursor]
			cursor++
			if id == "" {
				continue
			}
			if unpack {
				result = append(result, PrefabRuleSlot{RuleID: id})
			} else {
				result = append(result, PrefabRuleSlot{InstanceID: in.ID})
			}
		}
	}
	return result
}
