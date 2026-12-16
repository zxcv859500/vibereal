package studioapp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"vibereal.studio/editor/internal/enginewire"
)

const maxProjectFunctionsBytes = enginewire.MaxProjectFunctionsBytes

func validateProjectPlaybackBudget(scene Scene, library []LogicFunction) error {
	raw, err := enginewire.PayloadJSON(scene.forPlayback())
	if err != nil {
		return err
	}
	functions, err := enginewire.PayloadJSON(nonNilProjectFunctions(library))
	if err != nil {
		return err
	}
	return enginewire.ValidateSceneContext(raw, functions)
}

func nonNilProjectFunctions(functions []LogicFunction) []LogicFunction {
	if functions == nil {
		return []LogicFunction{}
	}
	return functions
}

func firstProjectFunctions(lists [][]LogicFunction) []LogicFunction {
	if len(lists) == 0 {
		return nil
	}
	return lists[0]
}

// Shared definitions have no implicit level, event, actor or game-state scope.
// Registering all signatures before bodies allows recursion without recursing
// in the validator. Runtime calls still share the level's depth/tick budget.
func validateProjectFunctions(functions []LogicFunction) (map[string]LogicFunction, error) {
	return validateProjectFunctionsWith(functions, nil)
}

func validateProjectFunctionsWith(functions []LogicFunction, authoring *AuthoringContext) (map[string]LogicFunction, error) {
	if functions == nil {
		return map[string]LogicFunction{}, nil
	}
	raw, err := enginewire.PayloadJSON(functions)
	if err != nil {
		return nil, err
	}
	if len(raw) > maxProjectFunctionsBytes {
		return nil, errors.New("프로젝트 공용 함수는 512 KiB까지입니다.")
	}
	version := 6
	if authoring != nil && authoring.ProjectVersion >= 12 {
		version = 7
	}
	if authoring != nil && authoring.ProjectVersion >= 13 {
		version = 8
	}
	logic := &GameplayLogic{Version: version, Functions: functions}
	result, err := validateFunctionDefinitions(logic, expressionContext{Version: version, Project: true, Variables: map[string]LogicVariable{}, Objects: map[string]Object{}, Signals: map[string]string{}, Authoring: authoring}, nil)
	if err != nil {
		return nil, fmt.Errorf("프로젝트 공용 %w", err)
	}
	return result, nil
}

// marshalProjectCore keeps runtime/authoring versions and their required
// arrays independent from the optional saved-file release envelope.
func (p GameProject) marshalProjectCore() ([]byte, error) {
	return p.marshalProjectCoreWithRuntimeSkeletalAssets(false)
}

// HTML runtime projects carry the validated authoring version separately so
// their simulation core can keep the runtime format while retaining embedded
// skeletal source data and clip metadata.
func (p GameProject) marshalHTMLRuntimeCore() ([]byte, error) {
	return p.marshalProjectCoreWithRuntimeSkeletalAssets(true)
}

func (p GameProject) marshalProjectCoreWithRuntimeSkeletalAssets(allow bool) ([]byte, error) {
	type wire GameProject
	if !validGameProjectCoreVersion(p.Version) {
		return nil, errors.New("프로젝트 파일 버전을 확인하세요.")
	}
	if err := validateProjectAssetSources(p.Version, p.Assets, p.AssetSources); err != nil {
		return nil, err
	}
	if !allow && projectHasSkeletalAssets(p) && p.Version < gameProjectSkeletalAnimationVersion {
		return nil, errors.New("스켈레탈 메시와 애니메이션 클립에는 프로젝트 형식 29가 필요합니다.")
	}
	if !allow && projectHasAnimationComponents(p) && p.Version < gameProjectAnimationControllerVersion {
		return nil, errors.New("애니메이션 상태 컨트롤러에는 프로젝트 형식 30이 필요합니다.")
	}
	if !allow && projectHasAnimationEvents(p) && p.Version < gameProjectAnimationEventsVersion {
		return nil, errors.New("공격 애니메이션 이벤트에는 프로젝트 형식 31이 필요합니다.")
	}
	if !allow && projectHasUpperBodyAnimationLayers(p) && p.Version < gameProjectUpperBodyLayersVersion {
		return nil, errors.New("상체 공격 레이어에는 프로젝트 형식 32가 필요합니다.")
	}
	if !allow && projectHasRootMotion(p) && p.Version < gameProjectRootMotionVersion {
		return nil, errors.New("루트 모션에는 프로젝트 형식 33이 필요합니다.")
	}
	if p.Version >= gameComponentTypesVersion {
		return json.Marshal(struct {
			wire
			ProjectFunctions []LogicFunction             `json:"projectFunctions"`
			Prefabs          []PrefabDefinition          `json:"prefabs"`
			PrefabInstances  []PrefabInstance            `json:"prefabInstances"`
			PrefabRuleOrders map[string][]PrefabRuleSlot `json:"prefabRuleOrders"`
			ComponentTypes   []ComponentTypeDefinition   `json:"componentTypes"`
		}{wire(p), p.ProjectFunctions, p.Prefabs, p.PrefabInstances, p.PrefabRuleOrders, p.ComponentTypes})
	}
	if p.Version >= 11 {
		return json.Marshal(struct {
			wire
			ProjectFunctions []LogicFunction             `json:"projectFunctions"`
			Prefabs          []PrefabDefinition          `json:"prefabs"`
			PrefabInstances  []PrefabInstance            `json:"prefabInstances"`
			PrefabRuleOrders map[string][]PrefabRuleSlot `json:"prefabRuleOrders"`
		}{wire(p), p.ProjectFunctions, p.Prefabs, p.PrefabInstances, p.PrefabRuleOrders})
	}
	if p.Version >= 8 {
		return json.Marshal(struct {
			wire
			ProjectFunctions []LogicFunction `json:"projectFunctions"`
		}{wire(p), p.ProjectFunctions})
	}
	return json.Marshal(wire(p))
}

// Both drafts form a single authoring transaction. Validation of all levels
// precedes persistence/history publication in commit; failures keep both intact.
func (d *desktop) setProjectLogic(op desktopInput) error {
	if op.Logic == nil {
		return errors.New("적용할 행동 데이터가 필요합니다.")
	}
	withContext := op.ProjectFunctions != nil || op.BaseProjectRevision != "" || op.LevelID != ""
	if withContext {
		if op.ProjectFunctions == nil || op.BaseProjectRevision == "" || op.LevelID == "" {
			return errors.New("행동 적용에는 공용 함수 목록·프로젝트 수정 번호·편집 레벨을 함께 보내세요.")
		}
		if op.BaseProjectRevision != d.projectRevision || op.LevelID != d.project.ActiveLevelID {
			return errors.New("프로젝트가 변경되었습니다. 초안을 보관하고 행동 창을 다시 열어 최신 내용을 확인하세요.")
		}
	} else if len(d.project.ProjectFunctions) > 0 || op.Logic.Version >= 4 {
		return errors.New("공용 함수를 사용하는 행동에는 프로젝트 수정 번호와 편집 레벨이 필요합니다.")
	}
	p := d.project.editable()
	if withContext {
		// The UI pipe separately bounds the request. Library budget is compact
		// UTF-8 JSON, independent of optional JSON/HTML escaping in that request.
		var functions []LogicFunction
		if err := json.Unmarshal(op.ProjectFunctions, &functions); err != nil {
			return err
		}
		if functions == nil {
			return errors.New("projectFunctions는 null이 아닌 배열이어야 합니다.")
		}
		p.ProjectFunctions = functions
		if p.Version < 8 && len(functions) == 0 {
			p.ProjectFunctions = nil
		}
	}
	level := p.level(p.ActiveLevelID)
	logic := cloneLogic(op.Logic)
	// Native editors use this minimal draft for a level with no authored logic.
	// Applying an untouched draft (including a shared-library-only edit) must
	// preserve that absence and the level's original file version. Limit this
	// normalization to the new contextual transaction and the exact empty v1
	// shape; existing logic, newer versions and invalid nil arrays stay intact.
	if withContext && level.Scene.Logic == nil && logic.Version == 1 &&
		logic.Variables != nil && len(logic.Variables) == 0 &&
		logic.Rules != nil && len(logic.Rules) == 0 &&
		logic.Signals == nil && logic.Functions == nil {
		logic = nil
	}
	view, err := d.project.view(p.ActiveLevelID)
	if err != nil {
		return err
	}
	view.Logic = logic
	next, err := d.project.reconcilePrefabLevelEdit(p.ActiveLevelID, view)
	if err != nil {
		return err
	}
	next.ProjectFunctions = p.ProjectFunctions
	p = next
	p.syncGameDefinitions(logic)
	return d.commit(p, "레벨 행동과 프로젝트 공용 함수를 저장했습니다.", "logicSet")
}

func (p GameProject) validatePlan(plan Plan) error {
	if plan.projectCandidate != nil {
		if plan.projectCandidate.ActiveLevelID != p.ActiveLevelID {
			return errors.New("AI 변경안이 현재 편집 레벨을 바꾸려고 합니다.")
		}
		return plan.projectCandidate.validate()
	}
	_, err := p.projectForPlan(plan)
	return err
}

// Provider retry validation and the desktop commit use the same complete
// candidate. UI references are checked only after scene, library and UI edits
// are assembled; a button and its new declaration may be added or removed in
// the same transaction.
func (p GameProject) projectForPlan(plan Plan) (GameProject, error) {
	scene := plan.Scene
	next, err := p.reconcilePrefabLevelEdit(p.ActiveLevelID, scene)
	if err != nil {
		return GameProject{}, err
	}
	if plan.ProjectFunctions != nil {
		next.ProjectFunctions = cloneFunctions(*plan.ProjectFunctions)
		if next.Version < 8 && len(next.ProjectFunctions) == 0 {
			next.ProjectFunctions = nil
		}
	}
	next.syncGameDefinitions(scene.Logic)
	if next.Version < 3 {
		next.Name = scene.Name
	}
	if err := applyGameUIEditPatch(&next, plan.GameUIEdits); err != nil {
		return GameProject{}, err
	}
	if err := next.repairDestinationsFrom(&p); err != nil {
		return GameProject{}, err
	}
	next.promoteVersion()
	if err := next.validate(); err != nil {
		return GameProject{}, err
	}
	return next, nil
}

func cloneActions(actions []LogicAction) []LogicAction {
	copy := slices.Clone(actions)
	for i := range copy {
		a := &copy[i]
		a.Value, a.Target, a.Enabled = bytes.Clone(a.Value), bytes.Clone(a.Target), bytes.Clone(a.Enabled)
		a.Payload, a.Text, a.Condition = bytes.Clone(a.Payload), bytes.Clone(a.Text), bytes.Clone(a.Condition)
		a.Seconds = bytes.Clone(a.Seconds)
		a.Parent, a.Active = bytes.Clone(a.Parent), bytes.Clone(a.Active)
		if a.Bindings != nil {
			b := *a.Bindings
			if b.Actors != nil {
				b.Actors = map[string]json.RawMessage{}
			}
			for k, v := range a.Bindings.Actors {
				b.Actors[k] = bytes.Clone(v)
			}
			b.Variables = clonePrefabMap(a.Bindings.Variables)
			b.Signals = clonePrefabMap(a.Bindings.Signals)
			if b.Portals != nil {
				b.Portals = make(map[string]Portal, len(a.Bindings.Portals))
			}
			for k, v := range a.Bindings.Portals {
				b.Portals[k] = v
			}
			a.Bindings = &b
		}
		if a.Transform != nil {
			t := *a.Transform
			t.Position, t.Rotation, t.Scale, t.Scale3 = bytes.Clone(t.Position), bytes.Clone(t.Rotation), bytes.Clone(t.Scale), bytes.Clone(t.Scale3)
			a.Transform = &t
		}
		a.Arguments = slices.Clone(a.Arguments)
		for j := range a.Arguments {
			a.Arguments[j].Value = bytes.Clone(a.Arguments[j].Value)
		}
		a.Then, a.Else, a.Actions = cloneActions(a.Then), cloneActions(a.Else), cloneActions(a.Actions)
	}
	return copy
}

func cloneFunctions(functions []LogicFunction) []LogicFunction {
	copy := slices.Clone(functions)
	for i := range copy {
		f := &copy[i]
		f.Parameters, f.Locals = slices.Clone(f.Parameters), slices.Clone(f.Locals)
		for j := range f.Parameters {
			f.Parameters[j].Requires = slices.Clone(f.Parameters[j].Requires)
			if value := f.Parameters[j].RequiresCollision; value != nil {
				v := *value
				f.Parameters[j].RequiresCollision = &v
			}
		}
		for j := range f.Locals {
			f.Locals[j].Initial = bytes.Clone(f.Locals[j].Initial)
		}
		f.Actions = cloneActions(f.Actions)
	}
	return copy
}

func cloneLogic(logic *GameplayLogic) *GameplayLogic {
	if logic == nil {
		return nil
	}
	copy := *logic
	copy.Variables, copy.Signals, copy.Rules = slices.Clone(logic.Variables), slices.Clone(logic.Signals), slices.Clone(logic.Rules)
	copy.StateMachines = slices.Clone(logic.StateMachines)
	for i := range copy.Variables {
		copy.Variables[i].Initial = bytes.Clone(copy.Variables[i].Initial)
		copy.Variables[i].Options = slices.Clone(copy.Variables[i].Options)
	}
	copy.Functions = cloneFunctions(logic.Functions)
	for i := range copy.Rules {
		r := &copy.Rules[i]
		r.Conditions = slices.Clone(r.Conditions)
		for j := range r.Conditions {
			r.Conditions[j].Value = bytes.Clone(r.Conditions[j].Value)
		}
		r.Actions = cloneActions(r.Actions)
	}
	for i := range copy.StateMachines {
		machine := &copy.StateMachines[i]
		machine.States = slices.Clone(machine.States)
		for j := range machine.States {
			machine.States[j].OnEnter = cloneActions(machine.States[j].OnEnter)
			machine.States[j].OnExit = cloneActions(machine.States[j].OnExit)
		}
		machine.Transitions = slices.Clone(machine.Transitions)
		for j := range machine.Transitions {
			transition := &machine.Transitions[j]
			transition.Conditions = slices.Clone(transition.Conditions)
			for k := range transition.Conditions {
				transition.Conditions[k].Value = bytes.Clone(transition.Conditions[k].Value)
			}
			transition.Actions = cloneActions(transition.Actions)
		}
	}
	return &copy
}

type projectFunctionReference struct {
	Scope      string `json:"scope"`
	LevelID    string `json:"levelId"`
	LevelName  string `json:"levelName"`
	OwnerKind  string `json:"ownerKind"`
	OwnerID    string `json:"ownerId"`
	OwnerName  string `json:"ownerName"`
	Path       string `json:"path"`
	PrefabID   string `json:"prefabId,omitempty"`
	PrefabName string `json:"prefabName,omitempty"`
	ScreenID   string `json:"screenId,omitempty"`
	NodeID     string `json:"nodeId,omitempty"`
}
type projectFunctionLevel struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
type projectFunctionUsage struct {
	FunctionID string                     `json:"functionId"`
	References []projectFunctionReference `json:"references"`
	Levels     []projectFunctionLevel     `json:"levels"`
}

// Usage follows authored references (including dormant branches/functions).
// Each level's transitive closure has its own visited set so cycles are finite.
func (p GameProject) functionUsage() ([]projectFunctionUsage, error) {
	compiled, _, err := p.resolvePrefabProject()
	if err != nil {
		return nil, err
	}
	return p.functionUsageFromLevels(compiled.Levels), nil
}

func (p GameProject) functionUsageFromLevels(levels []Level) []projectFunctionUsage {
	result := make([]projectFunctionUsage, len(p.ProjectFunctions))
	index := map[string]int{}
	for i, f := range p.ProjectFunctions {
		index[f.ID] = i
		result[i] = projectFunctionUsage{f.ID, []projectFunctionReference{}, []projectFunctionLevel{}}
	}
	edges, roots := map[string][]string{}, map[string][]string{}
	var walk func([]LogicAction, string, projectFunctionReference)
	walk = func(actions []LogicAction, path string, owner projectFunctionReference) {
		for i, a := range actions {
			at := fmt.Sprintf("%s[%d]", path, i)
			if (a.Type == "call" || a.Type == "startTask") && a.Scope == "project" {
				if n, ok := index[a.Function]; ok {
					ref := owner
					ref.Path = at
					result[n].References = append(result[n].References, ref)
				}
				if owner.Scope == "project" {
					edges[owner.OwnerID] = append(edges[owner.OwnerID], a.Function)
				} else if owner.LevelID != "" {
					roots[owner.LevelID] = append(roots[owner.LevelID], a.Function)
				}
			}
			if a.Type == "if" {
				walk(a.Then, at+".then", owner)
				walk(a.Else, at+".else", owner)
			}
			if a.Type == "forEach" {
				walk(a.Actions, at+".actions", owner)
			}
		}
	}
	for _, level := range levels {
		for _, root := range p.runtimeUIActionRoots(level.ID) {
			owner := projectFunctionReference{Scope: "ui", LevelID: level.ID, LevelName: level.Scene.Name,
				OwnerKind: "uiButton", OwnerID: root.NodeID, OwnerName: "게임 UI · " + root.ScreenName + " / " + root.NodeName,
				ScreenID: root.ScreenID, NodeID: root.NodeID}
			walk(root.Actions, root.Path, owner)
		}
		// The visible use level must also follow UI -> spawned prefab -> shared
		// function and UI -> shared function -> spawned prefab chains. Definitions
		// keep their existing authored reference rows; only the level roots grow.
		roots[level.ID] = append(roots[level.ID], p.uiProjectFunctionRoots(level.ID, level.Scene.Logic)...)
		logic := level.Scene.Logic
		if logic == nil {
			continue
		}
		owner := projectFunctionReference{Scope: "level", LevelID: level.ID, LevelName: level.Scene.Name}
		for i, rule := range logic.Rules {
			owner.OwnerKind, owner.OwnerID, owner.OwnerName = "rule", rule.ID, rule.Name
			walk(rule.Actions, fmt.Sprintf("rules[%d].actions", i), owner)
		}
		for i, f := range logic.Functions {
			owner.OwnerKind, owner.OwnerID, owner.OwnerName = "function", f.ID, f.Name
			walk(f.Actions, fmt.Sprintf("functions[%d].actions", i), owner)
		}
	}
	for _, definition := range p.Prefabs {
		if definition.Logic == nil {
			continue
		}
		owner := projectFunctionReference{Scope: "prefab", PrefabID: definition.ID, PrefabName: definition.Name}
		for i, rule := range definition.Logic.Rules {
			owner.OwnerKind, owner.OwnerID, owner.OwnerName = "rule", rule.ID, rule.Name
			walk(rule.Actions, fmt.Sprintf("rules[%d].actions", i), owner)
		}
		for i, function := range definition.Logic.Functions {
			owner.OwnerKind, owner.OwnerID, owner.OwnerName = "function", function.ID, function.Name
			walk(function.Actions, fmt.Sprintf("functions[%d].actions", i), owner)
		}
	}
	for i, f := range p.ProjectFunctions {
		walk(f.Actions, fmt.Sprintf("projectFunctions[%d].actions", i), projectFunctionReference{Scope: "project", OwnerKind: "function", OwnerID: f.ID, OwnerName: f.Name})
	}
	for _, level := range levels {
		seen := map[string]bool{}
		var visit func(string)
		visit = func(id string) {
			if seen[id] {
				return
			}
			seen[id] = true
			if n, ok := index[id]; ok {
				result[n].Levels = append(result[n].Levels, projectFunctionLevel{level.ID, level.Scene.Name})
			}
			for _, next := range edges[id] {
				visit(next)
			}
		}
		for _, id := range roots[level.ID] {
			visit(id)
		}
	}
	return result
}

func (p GameProject) uiProjectFunctionRoots(levelID string, logic *GameplayLogic) []string {
	var roots []string
	shared, local := map[string]LogicFunction{}, map[string]LogicFunction{}
	definitions := map[string]PrefabDefinition{}
	for _, f := range p.ProjectFunctions {
		shared[f.ID] = f
	}
	if logic != nil {
		for _, f := range logic.Functions {
			local[f.ID] = f
		}
	}
	for _, d := range p.Prefabs {
		definitions[d.ID] = d
	}
	seenShared, seenLocal, seenPrefab := map[string]bool{}, map[string]bool{}, map[string]bool{}
	var visit func(*GameplayLogic, bool)
	visit = func(source *GameplayLogic, levelContext bool) {
		if source == nil {
			return
		}
		_ = walkLogicActions(source, func(action LogicAction) error {
			switch action.Type {
			case "spawn":
				if !seenPrefab[action.PrefabID] {
					seenPrefab[action.PrefabID] = true
					visit(definitions[action.PrefabID].Logic, false)
				}
			case "call", "startTask":
				if action.Scope == "project" && !seenShared[action.Function] {
					seenShared[action.Function] = true
					roots = append(roots, action.Function)
					visit(&GameplayLogic{Functions: []LogicFunction{shared[action.Function]}}, false)
				} else if action.Scope == "" && levelContext && !seenLocal[action.Function] {
					seenLocal[action.Function] = true
					visit(&GameplayLogic{Functions: []LogicFunction{local[action.Function]}}, true)
				}
			}
			return nil
		})
	}
	for _, root := range p.runtimeUIActionRoots(levelID) {
		visit(&GameplayLogic{Rules: []LogicRule{{Actions: root.Actions}}}, true)
	}
	return roots
}
