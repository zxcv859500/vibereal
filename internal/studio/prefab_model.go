package studioapp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
)

const (
	maxPrefabDefinitions     = 64
	maxPrefabInstances       = 128
	maxPrefabLevelInstances  = 64
	maxPrefabObjects         = 64
	maxPrefabInputs          = 32
	maxPrefabOverrides       = 2048
	maxPrefabDefinitionBytes = 1 << 20
	maxPrefabDepth           = 8
)

type PrefabDefinition struct {
	ID        string                 `json:"id"`
	Name      string                 `json:"name"`
	RootID    string                 `json:"rootId"`
	Objects   []Object               `json:"objects"`
	Inputs    PrefabInputs           `json:"inputs"`
	Logic     *GameplayLogic         `json:"logic,omitempty"`
	Nested    []PrefabNestedInstance `json:"nested,omitempty"`
	VariantOf string                 `json:"variantOf,omitempty"`
	Overrides []PrefabOverride       `json:"overrides,omitempty"`
	RuleOrder []string               `json:"ruleOrder,omitempty"`
}

// PrefabNestedInstance composes a zero-input prefab below an object in the
// containing definition. Its source remains shared: editing the child updates
// every parent definition that refers to it.
type PrefabNestedInstance struct {
	ID        string          `json:"id"`
	PrefabID  string          `json:"prefabId"`
	ParentID  string          `json:"parentId"`
	Placement PrefabPlacement `json:"placement"`
}
type PrefabInputs struct {
	Actors    []PrefabActorInput    `json:"actors"`
	Variables []PrefabVariableInput `json:"variables"`
	Signals   []PrefabSignalInput   `json:"signals"`
	Portals   []PrefabPortalInput   `json:"portals"`
}
type PrefabActorInput struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Requires []string `json:"requires,omitempty"`
}
type PrefabVariableInput struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Type    string   `json:"type"`
	Options []string `json:"options,omitempty"`
}
type PrefabSignalInput struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"`
}
type PrefabPortalInput struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
type PrefabPlacement struct {
	X        float64  `json:"x"`
	Y        float64  `json:"y"`
	Z        float64  `json:"z"`
	Scale    float64  `json:"scale"`
	Rotation *Vector3 `json:"rotation,omitempty"`
	Scale3   *Vector3 `json:"scale3,omitempty"`
	ParentID string   `json:"parentId,omitempty"`
}
type PrefabIDs struct {
	Objects       map[string]string `json:"objects"`
	Variables     map[string]string `json:"variables"`
	Rules         map[string]string `json:"rules"`
	Functions     map[string]string `json:"functions"`
	Signals       map[string]string `json:"signals"`
	StateMachines map[string]string `json:"stateMachines,omitempty"`
}
type PrefabBindings struct {
	Actors    map[string]string `json:"actors"`
	Variables map[string]string `json:"variables"`
	Signals   map[string]string `json:"signals"`
	Portals   map[string]Portal `json:"portals"`
}
type PrefabOverride struct {
	Kind     string          `json:"kind"`
	SourceID string          `json:"sourceId"`
	Path     []string        `json:"path"`
	Value    json.RawMessage `json:"value,omitempty"`
	Remove   bool            `json:"remove,omitempty"`
}
type PrefabRuleSlot struct {
	RuleID     string `json:"ruleId,omitempty"`
	InstanceID string `json:"instanceId,omitempty"`
}

type PrefabInstance struct {
	ID        string           `json:"id"`
	LevelID   string           `json:"levelId"`
	PrefabID  string           `json:"prefabId"`
	Placement PrefabPlacement  `json:"placement"`
	IDs       PrefabIDs        `json:"ids"`
	Bindings  PrefabBindings   `json:"bindings"`
	Overrides []PrefabOverride `json:"overrides"`
	RuleOrder []string         `json:"ruleOrder,omitempty"`
}
type PrefabInstanceBindings struct {
	InstanceID string         `json:"instanceId"`
	Bindings   PrefabBindings `json:"bindings"`
}
type PrefabOrigin struct {
	InstanceID string `json:"instanceId"`
	Kind       string `json:"kind"`
	SourceID   string `json:"sourceId"`
}
type PrefabLevelView struct {
	Scene         Scene                   `json:"scene"`
	Objects       map[string]PrefabOrigin `json:"objects"`
	Variables     map[string]PrefabOrigin `json:"variables"`
	Rules         map[string]PrefabOrigin `json:"rules"`
	Functions     map[string]PrefabOrigin `json:"functions"`
	Signals       map[string]PrefabOrigin `json:"signals"`
	StateMachines map[string]PrefabOrigin `json:"stateMachines"`
}

func prefabDecode(data []byte, dst any, required ...string) error {
	fields, err := objectFields(data)
	if err != nil {
		return err
	}
	for key, value := range fields {
		if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("프리팹 속성 %q에는 null을 사용할 수 없습니다.", key)
		}
	}
	return decodeRequired(data, dst, required...)
}
func (v *PrefabDefinition) UnmarshalJSON(b []byte) error {
	type wire PrefabDefinition
	var next wire
	if err := prefabDecode(b, &next, "id", "name", "rootId", "objects", "inputs"); err != nil {
		return err
	}
	*v = PrefabDefinition(next)
	return nil
}
func (v *PrefabNestedInstance) UnmarshalJSON(b []byte) error {
	fields, err := objectFields(b)
	if err != nil {
		return err
	}
	if placement, ok := fields["placement"]; ok {
		placementFields, placementErr := objectFields(placement)
		if placementErr != nil {
			return placementErr
		}
		if _, exists := placementFields["parentId"]; exists {
			return errors.New("하위 프리팹 배치에는 parentId를 넣을 수 없습니다.")
		}
	}
	type wire PrefabNestedInstance
	var next wire
	if err := prefabDecode(b, &next, "id", "prefabId", "parentId", "placement"); err != nil {
		return err
	}
	*v = PrefabNestedInstance(next)
	return nil
}
func (v *PrefabInputs) UnmarshalJSON(b []byte) error {
	type wire PrefabInputs
	var next wire
	if err := prefabDecode(b, &next, "actors", "variables", "signals", "portals"); err != nil {
		return err
	}
	*v = PrefabInputs(next)
	return nil
}
func (v *PrefabActorInput) UnmarshalJSON(b []byte) error {
	type wire PrefabActorInput
	var next wire
	if err := prefabDecode(b, &next, "id", "name"); err != nil {
		return err
	}
	*v = PrefabActorInput(next)
	return nil
}
func (v *PrefabVariableInput) UnmarshalJSON(b []byte) error {
	type wire PrefabVariableInput
	var next wire
	if err := prefabDecode(b, &next, "id", "name", "type"); err != nil {
		return err
	}
	*v = PrefabVariableInput(next)
	return nil
}
func (v *PrefabSignalInput) UnmarshalJSON(b []byte) error {
	type wire PrefabSignalInput
	var next wire
	if err := prefabDecode(b, &next, "id", "name", "type"); err != nil {
		return err
	}
	*v = PrefabSignalInput(next)
	return nil
}
func (v *PrefabPortalInput) UnmarshalJSON(b []byte) error {
	type wire PrefabPortalInput
	var next wire
	if err := prefabDecode(b, &next, "id", "name"); err != nil {
		return err
	}
	*v = PrefabPortalInput(next)
	return nil
}
func (v *PrefabPlacement) UnmarshalJSON(b []byte) error {
	type wire PrefabPlacement
	var next wire
	if err := prefabDecode(b, &next, "x", "y", "z", "scale"); err != nil {
		return err
	}
	*v = PrefabPlacement(next)
	return nil
}
func (v *PrefabIDs) UnmarshalJSON(b []byte) error {
	type wire PrefabIDs
	var next wire
	if err := prefabDecodeMaps(b, &next, "objects", "variables", "rules", "functions", "signals"); err != nil {
		return err
	}
	*v = PrefabIDs(next)
	return nil
}
func (v *PrefabBindings) UnmarshalJSON(b []byte) error {
	type wire PrefabBindings
	var next wire
	if err := prefabDecodeMaps(b, &next, "actors", "variables", "signals", "portals"); err != nil {
		return err
	}
	*v = PrefabBindings(next)
	return nil
}
func prefabDecodeMaps(b []byte, dst any, names ...string) error {
	if err := prefabDecode(b, dst, names...); err != nil {
		return err
	}
	fields, _ := objectFields(b)
	for _, name := range names {
		entries, err := objectFields(fields[name])
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		for key, value := range entries {
			if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
				return fmt.Errorf("%s[%q]에는 null을 사용할 수 없습니다.", name, key)
			}
		}
	}
	return nil
}
func (v *PrefabOverride) UnmarshalJSON(b []byte) error {
	type wire PrefabOverride
	var next wire
	if err := decodeRequired(b, &next, "kind", "sourceId", "path"); err != nil {
		return err
	}
	fields, _ := objectFields(b)
	for key, value := range fields {
		if bytes.Equal(bytes.TrimSpace(value), []byte("null")) && !(key == "value" && next.Kind == "variable" && len(next.Path) == 1 && next.Path[0] == "initial") {
			return fmt.Errorf("프리팹 속성 %q에는 null을 사용할 수 없습니다.", key)
		}
	}
	_, hasValue := fields["value"]
	_, hasRemove := fields["remove"]
	if hasValue == hasRemove || hasRemove && !next.Remove {
		return fmt.Errorf("프리팹 재정의에는 value 또는 remove:true 중 하나가 필요합니다.")
	}
	*v = PrefabOverride(next)
	return nil
}
func (v *PrefabInstance) UnmarshalJSON(b []byte) error {
	type wire PrefabInstance
	var next wire
	if err := prefabDecode(b, &next, "id", "levelId", "prefabId", "placement", "ids", "bindings", "overrides"); err != nil {
		return err
	}
	*v = PrefabInstance(next)
	return nil
}
func (v *PrefabInstanceBindings) UnmarshalJSON(b []byte) error {
	type wire PrefabInstanceBindings
	var next wire
	if err := prefabDecode(b, &next, "instanceId", "bindings"); err != nil {
		return err
	}
	*v = PrefabInstanceBindings(next)
	return nil
}

// Clone directly, rather than decoding again: callers may be building an incomplete
// draft and a clone must neither validate nor normalize its authored values.
func clonePrefabObject(o Object) Object {
	if o.Rotation != nil {
		v := *o.Rotation
		o.Rotation = &v
	}
	if o.Scale3 != nil {
		v := *o.Scale3
		o.Scale3 = &v
	}
	if o.Portal != nil {
		v := *o.Portal
		o.Portal = &v
	}
	if o.Body != nil {
		v := *o.Body
		o.Body = &v
	}
	if o.Model != nil {
		v := *o.Model
		v.Vertices = append([]float64(nil), v.Vertices...)
		v.Indices = append([]int(nil), v.Indices...)
		v.Normals = append([]float64(nil), v.Normals...)
		v.Texcoords = append([]float64(nil), v.Texcoords...)
		o.Model = &v
	}
	if o.Components != nil {
		o.Components = cloneComponents(o.Components)
	}
	return o
}
func clonePrefabScene(s Scene) Scene {
	if s.Objects != nil {
		objects := make([]Object, len(s.Objects))
		for i, o := range s.Objects {
			objects[i] = clonePrefabObject(o)
		}
		s.Objects = objects
	}
	s.Logic = cloneLogic(s.Logic)
	if s.Physics != nil {
		v := *s.Physics
		s.Physics = &v
	}
	if s.Rules != nil {
		v := *s.Rules
		s.Rules = &v
	}
	s.Assets = clonePrefabAssets(s.Assets)
	return s
}
func clonePrefabs(values []PrefabDefinition) []PrefabDefinition {
	if values == nil {
		return nil
	}
	out := make([]PrefabDefinition, len(values))
	for i, v := range values {
		v.Objects = clonePrefabScene(Scene{Objects: v.Objects}).Objects
		v.Logic = cloneLogic(v.Logic)
		if v.Overrides != nil {
			v.Overrides = append([]PrefabOverride{}, v.Overrides...)
			for j := range v.Overrides {
				v.Overrides[j].Path = append([]string{}, v.Overrides[j].Path...)
				v.Overrides[j].Value = append(json.RawMessage(nil), v.Overrides[j].Value...)
			}
		}
		if v.RuleOrder != nil {
			v.RuleOrder = append([]string{}, v.RuleOrder...)
		}
		if v.Nested != nil {
			v.Nested = append([]PrefabNestedInstance{}, v.Nested...)
			for j := range v.Nested {
				v.Nested[j].Placement = clonePrefabPlacement(v.Nested[j].Placement)
			}
		}
		if v.Inputs.Actors != nil {
			v.Inputs.Actors = append([]PrefabActorInput{}, v.Inputs.Actors...)
			for j := range v.Inputs.Actors {
				if v.Inputs.Actors[j].Requires != nil {
					v.Inputs.Actors[j].Requires = append([]string{}, v.Inputs.Actors[j].Requires...)
				}
			}
		}
		if v.Inputs.Variables != nil {
			v.Inputs.Variables = append([]PrefabVariableInput{}, v.Inputs.Variables...)
			for j := range v.Inputs.Variables {
				if v.Inputs.Variables[j].Options != nil {
					v.Inputs.Variables[j].Options = append([]string{}, v.Inputs.Variables[j].Options...)
				}
			}
		}
		if v.Inputs.Signals != nil {
			v.Inputs.Signals = append([]PrefabSignalInput{}, v.Inputs.Signals...)
		}
		if v.Inputs.Portals != nil {
			v.Inputs.Portals = append([]PrefabPortalInput{}, v.Inputs.Portals...)
		}
		out[i] = v
	}
	return out
}

func clonePrefabPlacement(value PrefabPlacement) PrefabPlacement {
	if value.Rotation != nil {
		rotation := *value.Rotation
		value.Rotation = &rotation
	}
	if value.Scale3 != nil {
		scale := *value.Scale3
		value.Scale3 = &scale
	}
	return value
}
func clonePrefabMap[V any](values map[string]V) map[string]V {
	if values == nil {
		return nil
	}
	out := make(map[string]V, len(values))
	for k, v := range values {
		out[k] = v
	}
	return out
}
func clonePrefabInstances(values []PrefabInstance) []PrefabInstance {
	if values == nil {
		return nil
	}
	out := make([]PrefabInstance, len(values))
	for i, v := range values {
		v.IDs = PrefabIDs{Objects: clonePrefabMap(v.IDs.Objects), Variables: clonePrefabMap(v.IDs.Variables), Rules: clonePrefabMap(v.IDs.Rules), Functions: clonePrefabMap(v.IDs.Functions), Signals: clonePrefabMap(v.IDs.Signals), StateMachines: clonePrefabMap(v.IDs.StateMachines)}
		if v.RuleOrder != nil {
			v.RuleOrder = append([]string{}, v.RuleOrder...)
		}
		v.Bindings = PrefabBindings{clonePrefabMap(v.Bindings.Actors), clonePrefabMap(v.Bindings.Variables), clonePrefabMap(v.Bindings.Signals), clonePrefabMap(v.Bindings.Portals)}
		if v.Placement.Rotation != nil {
			x := *v.Placement.Rotation
			v.Placement.Rotation = &x
		}
		if v.Placement.Scale3 != nil {
			x := *v.Placement.Scale3
			v.Placement.Scale3 = &x
		}
		if v.Overrides != nil {
			v.Overrides = append([]PrefabOverride{}, v.Overrides...)
			for j := range v.Overrides {
				v.Overrides[j].Path = append([]string{}, v.Overrides[j].Path...)
				v.Overrides[j].Value = append(json.RawMessage(nil), v.Overrides[j].Value...)
			}
		}
		out[i] = v
	}
	return out
}

func (v *PrefabRuleSlot) UnmarshalJSON(b []byte) error {
	type wire PrefabRuleSlot
	var next wire
	if err := prefabDecode(b, &next); err != nil {
		return err
	}
	fields, _ := objectFields(b)
	_, rule := fields["ruleId"]
	_, instance := fields["instanceId"]
	if rule == instance || rule && !idPattern.MatchString(next.RuleID) || instance && !idPattern.MatchString(next.InstanceID) {
		return fmt.Errorf("프리팹 규칙 순서 칸에는 ruleId 또는 instanceId 중 하나가 필요합니다.")
	}
	*v = PrefabRuleSlot(next)
	return nil
}
func clonePrefabRuleOrders(values map[string][]PrefabRuleSlot) map[string][]PrefabRuleSlot {
	if values == nil {
		return nil
	}
	result := make(map[string][]PrefabRuleSlot, len(values))
	for key, value := range values {
		if value == nil {
			result[key] = nil
		} else {
			result[key] = append([]PrefabRuleSlot{}, value...)
		}
	}
	return result
}

func clonePrefabAssets(values []Asset) []Asset {
	if values == nil {
		return nil
	}
	result := append([]Asset{}, values...)
	for i := range result {
		result[i].Model.Vertices = append([]float64(nil), result[i].Model.Vertices...)
		result[i].Model.Indices = append([]int(nil), result[i].Model.Indices...)
		result[i].Model.Normals = append([]float64(nil), result[i].Model.Normals...)
		result[i].Model.Texcoords = append([]float64(nil), result[i].Model.Texcoords...)
	}
	return result
}
