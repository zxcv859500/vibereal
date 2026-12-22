package studioapp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Public authoring context is deliberately separate from the private runtime
// program library. It supplies signatures, never executable JavaScript.
type AuthoringContext struct {
	ProjectVersion int                       `json:"projectVersion"`
	Prefabs        []PrefabDefinition        `json:"prefabs"`
	ComponentTypes []ComponentTypeDefinition `json:"componentTypes,omitempty"`
}

func (v AuthoringContext) MarshalJSON() ([]byte, error) {
	if !validGameProjectCoreVersion(v.ProjectVersion) {
		return nil, errors.New("제작 문맥의 프로젝트 버전을 확인하세요.")
	}
	type wire AuthoringContext
	type encoded struct {
		*wire
		ComponentTypes *[]ComponentTypeDefinition `json:"componentTypes,omitempty"`
	}
	var componentTypes *[]ComponentTypeDefinition
	if v.ProjectVersion >= gameComponentTypesVersion {
		componentTypes = &v.ComponentTypes
	}
	return json.Marshal(encoded{wire: (*wire)(&v), ComponentTypes: componentTypes})
}

func (v *AuthoringContext) UnmarshalJSON(b []byte) error {
	type wire AuthoringContext
	props, err := objectFields(b)
	if err != nil {
		return err
	}
	if err := decodeRequired(b, (*wire)(v), "projectVersion", "prefabs"); err != nil {
		return err
	}
	_, componentTypesPresent := props["componentTypes"]
	if v.ProjectVersion >= gameComponentTypesVersion && (!componentTypesPresent || v.ComponentTypes == nil) || v.ProjectVersion < gameComponentTypesVersion && componentTypesPresent {
		return errors.New("사용자 컴포넌트에는 프로젝트 형식 17의 componentTypes 배열이 필요합니다.")
	}
	if !validGameProjectCoreVersion(v.ProjectVersion) || v.Prefabs == nil || len(v.Prefabs) > 64 {
		return errors.New("제작 문맥의 프로젝트 버전·프리팹 목록을 확인하세요.")
	}
	if err := validateComponentTypeDefinitionsForVersion(v.ComponentTypes, v.ProjectVersion); err != nil {
		return err
	}
	return nil
}

func (p GameProject) authoringContext() *AuthoringContext {
	prefabs := p.Prefabs
	if prefabs == nil {
		prefabs = []PrefabDefinition{}
	}
	componentTypes := p.ComponentTypes
	if componentTypes == nil {
		componentTypes = []ComponentTypeDefinition{}
	}
	return &AuthoringContext{ProjectVersion: p.Version, Prefabs: prefabs, ComponentTypes: componentTypes}
}

func (s Scene) withAuthoring(c *AuthoringContext) Scene { s.authoring = c; return s }

func (s Scene) validateWithAuthoring(library []LogicFunction, c *AuthoringContext) error {
	return s.withAuthoring(c).validate(library)
}

type SpawnBindings struct {
	Actors    map[string]json.RawMessage `json:"actors"`
	Variables map[string]string          `json:"variables"`
	Signals   map[string]string          `json:"signals"`
	Portals   map[string]Portal          `json:"portals"`
}

type SpawnTransform struct {
	Position json.RawMessage `json:"position,omitempty"`
	Rotation json.RawMessage `json:"rotation,omitempty"`
	Scale    json.RawMessage `json:"scale,omitempty"`
	Scale3   json.RawMessage `json:"scale3,omitempty"`
}

func (v *SpawnBindings) UnmarshalJSON(b []byte) error {
	type wire SpawnBindings
	if err := decodeRequired(b, (*wire)(v), "actors", "variables", "signals", "portals"); err != nil {
		return err
	}
	props, _ := objectFields(b)
	for _, category := range []string{"actors", "variables", "signals", "portals"} {
		entries, err := objectFields(props[category])
		if err != nil {
			return err
		}
		if category != "actors" {
			for _, raw := range entries {
				if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
					return fmt.Errorf("%s 연결은 null일 수 없습니다.", category)
				}
			}
		}
	}
	return nil
}

func (v *SpawnTransform) UnmarshalJSON(b []byte) error {
	type wire SpawnTransform
	if err := rejectNullFields(b, "position", "rotation", "scale", "scale3"); err != nil {
		return err
	}
	return decodeRequired(b, (*wire)(v))
}

// Only value positions accept explicit null. Missing fields remain invalid,
// and scalar/old-version rejection belongs to the enclosing typed validator.
func decodeNullableRequired(b []byte, dst any, nullable string, names ...string) error {
	props, err := objectFields(b)
	if err != nil {
		return err
	}
	strict := []string{}
	for _, name := range names {
		if _, present := props[name]; !present {
			return fmt.Errorf("필수 속성 %q에 값을 입력하세요.", name)
		}
		if !slices.Contains(strings.Fields(nullable), name) {
			strict = append(strict, name)
		}
	}
	return decodeRequired(b, dst, strict...)
}

func publicValueType(t string, version int) bool {
	return scalarLogicType(t) || version >= 7 && t == "actor"
}

func (c expressionContext) actorType(o Object) expressionType {
	t := objectActorType(o)
	// A declaration proves only capabilities, never the future binding's
	// concrete identity or hierarchy depth. Preserve those static guarantees.
	if c.ExternalActors[o.ID] {
		t.ActorID = ""
	}
	return t
}

func (c behaviorValidationContext) validatePublicSpawn(a LogicAction) error {
	if c.Values.Version < 7 || c.Values.Authoring == nil || c.Values.Authoring.ProjectVersion < 12 {
		return errors.New("프리팹 생성에는 프로젝트 12의 행동 7과 원본 라이브러리가 필요합니다.")
	}
	var definition *PrefabDefinition
	for i := range c.Values.Authoring.Prefabs {
		if c.Values.Authoring.Prefabs[i].ID == a.PrefabID {
			definition = &c.Values.Authoring.Prefabs[i]
			break
		}
	}
	if definition == nil {
		return fmt.Errorf("생성 프리팹 %q를 찾을 수 없습니다.", a.PrefabID)
	}
	d := definition
	if len(d.Inputs.Actors)+len(d.Inputs.Variables)+len(d.Inputs.Signals)+len(d.Inputs.Portals) > 32 {
		return errors.New("생성 프리팹의 외부 입력은 네 종류 합계 32개까지입니다.")
	}
	b := a.Bindings
	if b == nil || b.Actors == nil || b.Variables == nil || b.Signals == nil || b.Portals == nil || len(b.Actors) != len(d.Inputs.Actors) || len(b.Variables) != len(d.Inputs.Variables) || len(b.Signals) != len(d.Inputs.Signals) || len(b.Portals) != len(d.Inputs.Portals) {
		return errors.New("생성 입력의 네 맵은 원본의 모든 입력과 정확히 대응해야 합니다.")
	}
	for _, input := range d.Inputs.Actors {
		raw, ok := b.Actors[input.ID]
		if !ok {
			return fmt.Errorf("액터 입력 %s 연결이 없습니다.", input.ID)
		}
		t, err := c.Values.infer(raw)
		if err != nil {
			return err
		}
		if t.Kind != "actor" {
			return errors.New("액터 입력에는 actor 수식을 연결하세요.")
		}
		for _, requirement := range input.Requires {
			if !t.UnknownCapabilities && !t.Capabilities[requirement] {
				return fmt.Errorf("액터 입력 %s에는 %s 기능이 필요합니다.", input.ID, requirement)
			}
		}
	}
	for _, input := range d.Inputs.Variables {
		key, ok := b.Variables[input.ID]
		if !ok || strings.HasPrefix(key, "local:") || c.Values.Project {
			return errors.New("생성 변수 입력에는 호출 문맥의 지속 변수 슬롯을 연결하세요.")
		}
		v, err := c.variable(key)
		if err != nil {
			return err
		}
		if v.Type != input.Type || !slices.Equal(v.Options, input.Options) {
			return errors.New("생성 변수 입력의 타입·선택지가 대상과 다릅니다.")
		}
	}
	for _, input := range d.Inputs.Signals {
		name, ok := b.Signals[input.ID]
		if !ok || !validName(name) || c.Values.Project {
			return errors.New("생성 신호 입력을 확인하세요. 공용 함수는 신호를 캡처하지 않습니다.")
		}
		t := c.Values.Signals[name]
		if t == "" {
			t = "none"
		}
		if t != input.Type {
			return errors.New("생성 신호 입력 타입이 다릅니다.")
		}
	}
	for _, input := range d.Inputs.Portals {
		p, ok := b.Portals[input.ID]
		if !ok || c.Values.Project || !idPattern.MatchString(p.LevelID) || p.ActorID != "" && !idPattern.MatchString(p.ActorID) {
			return errors.New("생성 포탈 입력의 목적지를 확인하세요. 공용 함수는 포탈을 캡처하지 않습니다.")
		}
	}
	parentNull := len(a.Parent) == 0
	var parent expressionType
	if !parentNull {
		var err error
		parent, err = c.Values.infer(a.Parent)
		if err != nil {
			return err
		}
		if parent.Kind != "actor" {
			return errors.New("생성 부모에는 actor 수식 또는 null이 필요합니다.")
		}
		parentNull = bytes.Equal(bytes.TrimSpace(parent.Literal), []byte("null"))
	}
	if len(a.Active) > 0 {
		if err := c.boundValue(a.Active, "boolean", 0, 0); err != nil {
			return err
		}
	}
	if a.Result != "" {
		v, err := c.variable(a.Result)
		if err != nil {
			return err
		}
		if v.Type != "actor" {
			return errors.New("생성 결과에는 actor 변수가 필요합니다.")
		}
	}
	if a.Transform != nil {
		for _, item := range []struct {
			name     string
			raw      json.RawMessage
			min, max float64
		}{{"position", a.Transform.Position, -64, 64}, {"rotation", a.Transform.Rotation, -360, 360}, {"scale", a.Transform.Scale, .2, 4}, {"scale3", a.Transform.Scale3, .05, 20}} {
			if len(item.raw) == 0 {
				continue
			}
			var values []json.RawMessage
			if item.name == "scale" {
				values = []json.RawMessage{item.raw}
			} else {
				if json.Unmarshal(item.raw, &values) != nil || len(values) != 3 {
					return errors.New("생성 변환에는 XYZ 수식 세 개가 필요합니다.")
				}
			}
			for axis, raw := range values {
				min, max := item.min, item.max
				if item.name == "position" && axis == 1 && parentNull {
					min, max = 0, 12
				}
				if err := c.boundValue(raw, "number", min, max); err != nil {
					return err
				}
			}
		}
	}
	// Static hierarchy depth can be proved now; dynamic parents are checked by
	// the registry before a generation or resources are committed.
	byID := map[string]Object{}
	for _, o := range d.Objects {
		byID[o.ID] = o
	}
	parentDepth := 0
	for id := parent.ActorID; id != ""; {
		o, ok := c.Values.Objects[id]
		if !ok {
			break
		}
		parentDepth++
		id = o.ParentID
		if parentDepth > 32 {
			return errors.New("생성 계층 깊이는 32까지입니다.")
		}
	}
	for _, o := range d.Objects {
		depth := 1
		id := o.ParentID
		for id != "" {
			depth++
			if depth > 32 {
				return errors.New("생성 계층 깊이는 32까지입니다.")
			}
			p, ok := byID[id]
			if !ok {
				return errors.New("생성 원본의 부모를 찾을 수 없습니다.")
			}
			id = p.ParentID
		}
		if depth+parentDepth > 32 {
			return errors.New("생성 계층 깊이는 32까지입니다.")
		}
	}
	return nil
}

func safePropertyCatalog() []fields {
	return []fields{
		{"id": "actor.exists", "label": "액터 존재", "type": "boolean", "unit": "", "requires": "", "description": "없음·삭제됨·다른 레벨/실행의 참조는 false입니다."},
		{"id": "actor.active", "label": "액터 실제 활성", "type": "boolean", "unit": "", "requires": "", "description": "현재 살아 있는 액터와 모든 부모가 활성일 때 true입니다."},
	}
}

func projectUsesLifecycle(p GameProject) bool {
	if functionsUseLifecycle(p.ProjectFunctions) {
		return true
	}
	for _, l := range p.Levels {
		if l.Scene.Version >= 12 || l.Scene.Logic != nil && (l.Scene.Logic.Version == 7 || l.Scene.Logic.Version == 8 || l.Scene.Logic.Version == 9 || l.Scene.Logic.Version == 10 || l.Scene.Logic.Version == 11 || l.Scene.Logic.Version == 12 || l.Scene.Logic.Version == 13 || l.Scene.Logic.Version == 14 || l.Scene.Logic.Version == 15 || l.Scene.Logic.Version == 16 || l.Scene.Logic.Version == 17 || l.Scene.Logic.Version == 18) {
			return true
		}
	}
	for _, d := range p.Prefabs {
		if d.Logic != nil && (d.Logic.Version == 7 || d.Logic.Version == 8 || d.Logic.Version == 9 || d.Logic.Version == 10) {
			return true
		}
		for _, v := range d.Inputs.Variables {
			if v.Type == "actor" {
				return true
			}
		}
	}
	return false
}

// Scan an explicit Apply candidate independently from its current version.
// Conditions are typed value positions too; they are never executed here.
func logicUsesLifecycle(logic *GameplayLogic) bool {
	if logic == nil {
		return false
	}
	for _, v := range logic.Variables {
		if v.Type == "actor" || logicTypeDescriptorUsesActor(v.TypeSchema) {
			return true
		}
	}
	functions := append([]LogicFunction{}, logic.Functions...)
	for _, r := range logic.Rules {
		actions := append([]LogicAction{}, r.Actions...)
		for _, c := range r.Conditions {
			actions = append(actions, LogicAction{Type: "set", Value: c.Value})
		}
		functions = append(functions, LogicFunction{Actions: actions})
	}
	return functionsUseLifecycle(functions)
}

// logicUsesDynamicActorActions separates actions that change the live actor
// registry from values that only carry stable references to authored actors.
// The standalone HTML player can persist the latter while its actor world is
// static; spawn, destroy and active still require the native renderer/physics
// transaction path.
func logicUsesDynamicActorActions(logic *GameplayLogic) bool {
	if logic == nil {
		return false
	}
	found := false
	_ = walkLogicActions(logic, func(action LogicAction) error {
		if action.Type == "spawn" || action.Type == "spawnProgram" || action.Type == "destroy" || action.Type == "active" {
			found = true
		}
		return nil
	})
	return found
}

func functionsUseDynamicActorActions(functions []LogicFunction) bool {
	return logicUsesDynamicActorActions(&GameplayLogic{Functions: functions})
}

func (p GameProject) htmlRuntimeLogicViews() ([]*GameplayLogic, error) {
	if len(p.PrefabInstances) == 0 {
		logics := make([]*GameplayLogic, 0, len(p.Levels))
		for _, level := range p.Levels {
			logics = append(logics, level.Scene.Logic)
		}
		return logics, nil
	}
	_, views, err := p.resolvePrefabProject()
	if err != nil {
		return nil, err
	}
	logics := make([]*GameplayLogic, 0, len(p.Levels))
	for _, level := range p.Levels {
		view, ok := views[level.ID]
		if !ok {
			return nil, fmt.Errorf("레벨 %s의 HTML 실행 데이터를 찾을 수 없습니다.", level.ID)
		}
		logics = append(logics, view.Scene.Logic)
	}
	return logics, nil
}

func (p GameProject) htmlUsesActorReferences() (bool, error) {
	if functionsUseLifecycle(p.ProjectFunctions) {
		return true, nil
	}
	logics, err := p.htmlRuntimeLogicViews()
	if err != nil {
		return false, err
	}
	for _, logic := range logics {
		if logicUsesLifecycle(logic) {
			return true, nil
		}
	}
	for _, prefab := range p.Prefabs {
		if logicUsesLifecycle(prefab.Logic) {
			return true, nil
		}
	}
	return false, nil
}

func (p GameProject) htmlUsesDynamicActorActions() (bool, error) {
	if functionsUseDynamicActorActions(p.ProjectFunctions) {
		return true, nil
	}
	for _, level := range p.Levels {
		for _, root := range p.runtimeUIActionRoots(level.ID) {
			if functionsUseDynamicActorActions([]LogicFunction{{Actions: root.Actions}}) {
				return true, nil
			}
		}
	}
	logics, err := p.htmlRuntimeLogicViews()
	if err != nil {
		return false, err
	}
	for _, logic := range logics {
		if logicUsesDynamicActorActions(logic) {
			return true, nil
		}
	}
	for _, prefab := range p.Prefabs {
		if logicUsesDynamicActorActions(prefab.Logic) {
			return true, nil
		}
	}
	return false, nil
}

// Version promotion examines typed authoring fields. In particular, existing
// actor parameters alone remain version 3; comparing two of them is new in 7.
func functionsUseLifecycle(functions []LogicFunction) bool {
	for _, f := range functions {
		if f.ReturnType == "actor" || logicTypeDescriptorUsesActor(f.ReturnSchema) {
			return true
		}
		actors := map[string]bool{}
		for _, p := range f.Parameters {
			if p.Type == "actor" {
				actors[p.ID] = true
			}
			if logicTypeDescriptorUsesActor(p.TypeSchema) {
				return true
			}
		}
		for _, v := range f.Locals {
			if v.Type == "actor" || logicTypeDescriptorUsesActor(v.TypeSchema) {
				return true
			}
		}
		var actor func(any) bool
		actor = func(v any) bool {
			if v == nil {
				return true
			}
			m, ok := v.(map[string]any)
			if !ok {
				return false
			}
			switch m["kind"] {
			case "parameter":
				id, _ := m["parameter"].(string)
				return actors[id]
			case "actor":
				return true
			case "literal":
				return m["value"] == nil
			case "event":
				return m["field"] == "actor" || m["field"] == "other"
			}
			return false
		}
		var scan func(any) bool
		scan = func(v any) bool {
			switch n := v.(type) {
			case map[string]any:
				if n["type"] == "spawn" || n["type"] == "destroy" || n["type"] == "active" || n["kind"] == "property" && (n["property"] == "actor.exists" || n["property"] == "actor.active") || n["kind"] == "event" && n["field"] == "other" {
					return true
				}
				if n["kind"] == "operation" && (n["op"] == "eq" || n["op"] == "ne") {
					if args, ok := n["args"].([]any); ok && len(args) == 2 && (actor(args[0]) || actor(args[1])) {
						return true
					}
				}
				for k, child := range n {
					if child == nil && (k == "value" || k == "target" || k == "parent") {
						return true
					}
					if scan(child) {
						return true
					}
				}
			case []any:
				for _, child := range n {
					if scan(child) {
						return true
					}
				}
			}
			return false
		}
		var value any
		raw, err := json.Marshal(f.Actions)
		if err == nil && json.Unmarshal(raw, &value) == nil && scan(value) {
			return true
		}
	}
	return false
}

func logicTypeDescriptorUsesActor(descriptor *LogicTypeDescriptor) bool {
	if descriptor == nil {
		return false
	}
	var usesActor func(LogicValueType) bool
	usesActor = func(value LogicValueType) bool {
		if value.Kind == "actor" {
			return true
		}
		if value.Items != nil && usesActor(*value.Items) || value.Values != nil && usesActor(*value.Values) {
			return true
		}
		for _, field := range value.Fields {
			if usesActor(field.Type) {
				return true
			}
		}
		return false
	}
	return usesActor(descriptor.Root)
}

func (p GameProject) spawnReferenceOwners(id string) []string {
	owners := []string{}
	check := func(logic *GameplayLogic, name string) {
		if logic == nil {
			return
		}
		_ = walkLogicActions(logic, func(a LogicAction) error {
			if a.Type == "spawn" && a.PrefabID == id && !slices.Contains(owners, name) {
				owners = append(owners, name)
			}
			return nil
		})
	}
	for _, l := range p.Levels {
		logic := l.Scene.Logic
		if view, err := p.resolvePrefabLevel(l.ID); err == nil {
			logic = view.Scene.Logic
		}
		check(logic, "레벨 "+l.Scene.Name)
	}
	for _, d := range p.Prefabs {
		if d.ID != id {
			if effective, err := p.expandedPrefabDefinition(d.ID); err == nil {
				check(effective.Logic, "프리팹 "+d.Name)
			}
		}
	}
	check(&GameplayLogic{Functions: p.ProjectFunctions}, "공용 함수")
	return owners
}

func (p GameProject) prefabSpawnUsage() []fields {
	usage := []fields{}
	var walk func([]LogicAction, string, fields)
	walk = func(actions []LogicAction, path string, owner fields) {
		for i, a := range actions {
			at := fmt.Sprintf("%s[%d]", path, i)
			if a.Type == "spawn" {
				row := fields{}
				for k, v := range owner {
					row[k] = v
				}
				row["prefabId"], row["path"] = a.PrefabID, at
				usage = append(usage, row)
			}
			if a.Then != nil {
				walk(a.Then, at+".then", owner)
			}
			if a.Else != nil {
				walk(a.Else, at+".else", owner)
			}
			if a.Actions != nil {
				walk(a.Actions, at+".actions", owner)
			}
		}
	}
	logic := func(l *GameplayLogic, base fields) {
		if l == nil {
			return
		}
		for _, r := range l.Rules {
			owner := fields{}
			for k, v := range base {
				owner[k] = v
			}
			owner["ownerKind"], owner["ownerId"], owner["ownerName"] = "rule", r.ID, r.Name
			walk(r.Actions, "actions", owner)
		}
		for _, f := range l.Functions {
			owner := fields{}
			for k, v := range base {
				owner[k] = v
			}
			owner["ownerKind"], owner["ownerId"], owner["ownerName"] = "function", f.ID, f.Name
			walk(f.Actions, "actions", owner)
		}
	}
	for _, l := range p.Levels {
		logic(l.Scene.Logic, fields{"scope": "level", "levelId": l.ID})
		view, err := p.resolvePrefabLevel(l.ID)
		if err != nil || view.Scene.Logic == nil {
			continue
		}
		for _, in := range p.PrefabInstances {
			if in.LevelID != l.ID {
				continue
			}
			seen := map[string]bool{}
			for _, patch := range in.Overrides {
				// Inherited bodies are already listed once under their source.
				// An actions override replaces a whole block and has its own usage.
				if patch.Remove || len(patch.Path) != 1 || patch.Path[0] != "actions" || (patch.Kind != "rule" && patch.Kind != "function") {
					continue
				}
				key := patch.Kind + "\x00" + patch.SourceID
				if seen[key] {
					continue
				}
				seen[key] = true
				owned := &GameplayLogic{}
				if patch.Kind == "rule" {
					for _, r := range view.Scene.Logic.Rules {
						if r.ID == in.IDs.Rules[patch.SourceID] {
							owned.Rules = append(owned.Rules, r)
						}
					}
				}
				if patch.Kind == "function" {
					for _, f := range view.Scene.Logic.Functions {
						if f.ID == in.IDs.Functions[patch.SourceID] {
							owned.Functions = append(owned.Functions, f)
						}
					}
				}
				logic(owned, fields{"scope": "level", "levelId": l.ID, "instanceId": in.ID, "ownerPrefabId": in.PrefabID, "sourceId": patch.SourceID})
			}
		}
	}
	for _, d := range p.Prefabs {
		if effective, err := p.expandedPrefabDefinition(d.ID); err == nil {
			logic(effective.Logic, fields{"scope": "prefab", "ownerPrefabId": d.ID})
		}
	}
	logic(&GameplayLogic{Functions: p.ProjectFunctions}, fields{"scope": "project"})
	return usage
}
