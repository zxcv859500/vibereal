package studioapp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// Mapper callbacks only see typed reference positions. Literal strings, task
// names, parameter/local IDs and project function IDs are never rewritten.
// A nil callback preserves that category. Item identities are handled separately.
type PrefabReferenceMapper struct {
	Prefab       func(string) (string, error)
	Actor        func(string) (string, error)
	Variable     func(string) (string, error)
	Signal       func(string) (string, error)
	Function     func(string) (string, error)
	StateMachine func(string) (string, error)
	Portal       func(Portal) (Portal, error)
}
type PrefabReferenceSet struct {
	Prefabs   map[string]bool
	Actors    map[string]bool
	Variables map[string]bool
	Signals   map[string]bool
	Functions map[string]bool
	Portals   []Portal
}

func prefabMapRef(value string, fn func(string) (string, error)) (string, error) {
	if value == "" || fn == nil {
		return value, nil
	}
	return fn(value)
}
func remapPrefabReferences(objects []Object, logic *GameplayLogic, m PrefabReferenceMapper) ([]Object, *GameplayLogic, error) {
	s := clonePrefabScene(Scene{Objects: objects, Logic: logic})
	var err error
	for i := range s.Objects {
		o := &s.Objects[i]
		if o.ParentID, err = prefabMapRef(o.ParentID, m.Actor); err != nil {
			return nil, nil, err
		}
		if o.Components != nil && o.Components.Hinge != nil {
			if o.Components.Hinge.ConnectedTo, err = prefabMapRef(o.Components.Hinge.ConnectedTo, m.Actor); err != nil {
				return nil, nil, err
			}
		}
		if o.Portal != nil && m.Portal != nil {
			v, e := m.Portal(*o.Portal)
			if e != nil {
				return nil, nil, e
			}
			o.Portal = &v
		}
	}
	if s.Logic == nil {
		return s.Objects, nil, nil
	}
	for i := range s.Logic.Variables {
		v := &s.Logic.Variables[i]
		if v.Owner, err = prefabMapRef(v.Owner, m.Actor); err != nil {
			return nil, nil, err
		}
	}
	var expression func(json.RawMessage, int) (json.RawMessage, error)
	expression = func(raw json.RawMessage, depth int) (json.RawMessage, error) {
		data := bytes.TrimSpace(raw)
		if len(data) > 0 && data[0] == '[' {
			var values []json.RawMessage
			if err := json.Unmarshal(data, &values); err != nil {
				return nil, err
			}
			for i := range values {
				var err error
				values[i], err = expression(values[i], depth)
				if err != nil {
					return nil, err
				}
			}
			return json.Marshal(values)
		}
		if len(data) == 0 || data[0] != '{' {
			return raw, nil
		}
		if depth > expressionMaxDepth {
			return nil, fmt.Errorf("프리팹 수식 참조 깊이는 %d 이하입니다.", expressionMaxDepth)
		}
		fields, e := objectFields(data)
		if e != nil {
			return nil, fmt.Errorf("프리팹 수식 객체: %w", e)
		}
		var kind string
		if e = json.Unmarshal(fields["kind"], &kind); e != nil {
			return nil, e
		}
		rewrite := func(key string, fn func(string) (string, error)) error {
			var value string
			if e := json.Unmarshal(fields[key], &value); e != nil {
				return e
			}
			mapped, e := prefabMapRef(value, fn)
			if e != nil {
				return e
			}
			fields[key], e = json.Marshal(mapped)
			return e
		}
		switch kind {
		case "actor":
			err = rewrite("actor", m.Actor)
		case "variable":
			err = rewrite("variable", func(v string) (string, error) {
				if strings.HasPrefix(v, "local:") {
					return v, nil
				}
				return prefabMapRef(v, m.Variable)
			})
		case "property":
			fields["target"], err = expression(fields["target"], depth+1)
		case "operation":
			var args []json.RawMessage
			if err = json.Unmarshal(fields["args"], &args); err == nil {
				for i := range args {
					args[i], err = expression(args[i], depth+1)
					if err != nil {
						break
					}
				}
				if err == nil {
					fields["args"], err = json.Marshal(args)
				}
			}
		default:
			return raw, nil
		}
		if err != nil {
			return nil, err
		}
		return json.Marshal(fields)
	}
	var actions func([]LogicAction, int) error
	actions = func(values []LogicAction, depth int) error {
		if depth > 8 {
			return fmt.Errorf("프리팹 행동 참조 깊이는 8 이하입니다.")
		}
		for i := range values {
			a := &values[i]
			if a.PrefabID, err = prefabMapRef(a.PrefabID, m.Prefab); err != nil {
				return err
			}
			variable := func(v string) (string, error) {
				if strings.HasPrefix(v, "local:") {
					return v, nil
				}
				return prefabMapRef(v, m.Variable)
			}
			if a.Variable, err = prefabMapRef(a.Variable, variable); err != nil {
				return err
			}
			if a.Result, err = prefabMapRef(a.Result, variable); err != nil {
				return err
			}
			if a.Type == "emit" {
				if a.Name, err = prefabMapRef(a.Name, m.Signal); err != nil {
					return err
				}
			}
			if (a.Type == "call" || a.Type == "startTask") && a.Scope != "project" {
				if a.Function, err = prefabMapRef(a.Function, m.Function); err != nil {
					return err
				}
			}
			if a.Type == "portal" && m.Portal != nil {
				p, e := m.Portal(Portal{LevelID: a.LevelID, ActorID: a.ActorID})
				if e != nil {
					return e
				}
				a.LevelID, a.ActorID = p.LevelID, p.ActorID
			}
			if len(a.Target) > 0 {
				var target string
				if bytes.TrimSpace(a.Target)[0] == '"' && json.Unmarshal(a.Target, &target) == nil {
					target, err = prefabMapRef(target, m.Actor)
					if err != nil {
						return err
					}
					a.Target, _ = json.Marshal(target)
				} else {
					a.Target, err = expression(a.Target, 1)
					if err != nil {
						return err
					}
				}
			}
			for _, raw := range []*json.RawMessage{&a.Value, &a.Enabled, &a.Seconds, &a.Payload, &a.Text, &a.Condition, &a.Parent, &a.Active} {
				*raw, err = expression(*raw, 1)
				if err != nil {
					return err
				}
			}
			if a.Transform != nil {
				for _, raw := range []*json.RawMessage{&a.Transform.Position, &a.Transform.Rotation, &a.Transform.Scale, &a.Transform.Scale3} {
					*raw, err = expression(*raw, 1)
					if err != nil {
						return err
					}
				}
			}
			if a.Bindings != nil {
				for key, raw := range a.Bindings.Actors {
					a.Bindings.Actors[key], err = expression(raw, 1)
					if err != nil {
						return err
					}
				}
				for key, value := range a.Bindings.Variables {
					a.Bindings.Variables[key], err = prefabMapRef(value, variable)
					if err != nil {
						return err
					}
				}
				for key, value := range a.Bindings.Signals {
					a.Bindings.Signals[key], err = prefabMapRef(value, m.Signal)
					if err != nil {
						return err
					}
				}
				if m.Portal != nil {
					for key, value := range a.Bindings.Portals {
						a.Bindings.Portals[key], err = m.Portal(value)
						if err != nil {
							return err
						}
					}
				}
			}
			for j := range a.Arguments {
				a.Arguments[j].Value, err = expression(a.Arguments[j].Value, 1)
				if err != nil {
					return err
				}
			}
			if a.Then != nil {
				if err = actions(a.Then, depth+1); err != nil {
					return err
				}
			}
			if a.Else != nil {
				if err = actions(a.Else, depth+1); err != nil {
					return err
				}
			}
			if a.Actions != nil {
				if err = actions(a.Actions, depth+1); err != nil {
					return err
				}
			}
		}
		return nil
	}
	for i := range s.Logic.Rules {
		r := &s.Logic.Rules[i]
		if r.Event.Source, err = prefabMapRef(r.Event.Source, m.Actor); err != nil {
			return nil, nil, err
		}
		if r.Event.Variable, err = prefabMapRef(r.Event.Variable, m.Variable); err != nil {
			return nil, nil, err
		}
		if r.Event.Type == "signal" {
			if r.Event.Name, err = prefabMapRef(r.Event.Name, m.Signal); err != nil {
				return nil, nil, err
			}
		}
		for j := range r.Conditions {
			c := &r.Conditions[j]
			if c.Variable, err = prefabMapRef(c.Variable, m.Variable); err != nil {
				return nil, nil, err
			}
			if c.Value, err = expression(c.Value, 1); err != nil {
				return nil, nil, err
			}
		}
		if err = actions(r.Actions, 1); err != nil {
			return nil, nil, err
		}
	}
	for i := range s.Logic.Functions {
		if err = actions(s.Logic.Functions[i].Actions, 1); err != nil {
			return nil, nil, err
		}
	}
	for i := range s.Logic.StateMachines {
		machine := &s.Logic.StateMachines[i]
		if machine.ID, err = prefabMapRef(machine.ID, m.StateMachine); err != nil {
			return nil, nil, err
		}
		if machine.Variable, err = prefabMapRef(machine.Variable, m.Variable); err != nil {
			return nil, nil, err
		}
		for j := range machine.States {
			if err = actions(machine.States[j].OnEnter, 1); err != nil {
				return nil, nil, err
			}
			if err = actions(machine.States[j].OnExit, 1); err != nil {
				return nil, nil, err
			}
		}
		for j := range machine.Transitions {
			transition := &machine.Transitions[j]
			if transition.Event.Source, err = prefabMapRef(transition.Event.Source, m.Actor); err != nil {
				return nil, nil, err
			}
			if transition.Event.Variable, err = prefabMapRef(transition.Event.Variable, m.Variable); err != nil {
				return nil, nil, err
			}
			if transition.Event.Type == "signal" {
				if transition.Event.Name, err = prefabMapRef(transition.Event.Name, m.Signal); err != nil {
					return nil, nil, err
				}
			}
			for k := range transition.Conditions {
				condition := &transition.Conditions[k]
				if condition.Variable, err = prefabMapRef(condition.Variable, m.Variable); err != nil {
					return nil, nil, err
				}
				if condition.Value, err = expression(condition.Value, 1); err != nil {
					return nil, nil, err
				}
			}
			if err = actions(transition.Actions, 1); err != nil {
				return nil, nil, err
			}
		}
	}
	return s.Objects, s.Logic, nil
}
func collectPrefabReferences(objects []Object, logic *GameplayLogic) (PrefabReferenceSet, error) {
	refs := PrefabReferenceSet{Prefabs: map[string]bool{}, Actors: map[string]bool{}, Variables: map[string]bool{}, Signals: map[string]bool{}, Functions: map[string]bool{}, Portals: []Portal{}}
	collect := func(dst map[string]bool) func(string) (string, error) {
		return func(v string) (string, error) { dst[v] = true; return v, nil }
	}
	_, _, err := remapPrefabReferences(objects, logic, PrefabReferenceMapper{Prefab: collect(refs.Prefabs), Actor: collect(refs.Actors), Variable: collect(refs.Variables), Signal: collect(refs.Signals), Function: collect(refs.Functions), Portal: func(p Portal) (Portal, error) { refs.Portals = append(refs.Portals, p); return p, nil }})
	return refs, err
}

// Includes undeclared, payload-free signals, which remain legal in behavior 6.
func prefabSignalNames(logic *GameplayLogic) ([]string, error) {
	refs, err := collectPrefabReferences(nil, logic)
	if err != nil {
		return nil, err
	}
	if logic != nil {
		for _, s := range logic.Signals {
			refs.Signals[s.Name] = true
		}
	}
	out := []string{}
	for name := range refs.Signals {
		if !strings.HasPrefix(name, "binding:") {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out, nil
}
func prefabReferenceMapper(ids PrefabIDs, bindings PrefabBindings) PrefabReferenceMapper {
	lookup := func(kind string, local, external map[string]string) func(string) (string, error) {
		return func(value string) (string, error) {
			if strings.HasPrefix(value, "binding:") {
				if next, ok := external[strings.TrimPrefix(value, "binding:")]; ok && next != "" {
					return next, nil
				}
			} else if next, ok := local[value]; ok && next != "" {
				return next, nil
			}
			return "", fmt.Errorf("프리팹 %s 참조 %q에 내부 ID 또는 입력 연결이 없습니다.", kind, value)
		}
	}
	return PrefabReferenceMapper{Actor: lookup("액터", ids.Objects, bindings.Actors), Variable: lookup("변수", ids.Variables, bindings.Variables), Signal: lookup("신호", ids.Signals, bindings.Signals), Function: lookup("함수", ids.Functions, nil), StateMachine: lookup("상태 머신", ids.StateMachines, nil), Portal: func(p Portal) (Portal, error) {
		if !strings.HasPrefix(p.LevelID, "binding:") || p.ActorID != "" {
			return Portal{}, fmt.Errorf("프리팹의 외부 포탈에는 binding:<입력 ID>와 생략한 actorId가 필요합니다.")
		}
		v, ok := bindings.Portals[strings.TrimPrefix(p.LevelID, "binding:")]
		if !ok {
			return Portal{}, fmt.Errorf("프리팹 포탈 입력 %q에 연결이 없습니다.", p.LevelID)
		}
		return v, nil
	}}
}
