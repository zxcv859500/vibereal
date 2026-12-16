package studioapp

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// LogicStateMachine is an authored hierarchical state chart backed by one
// declared string variable. Runtime lowering turns transitions into ordinary
// behavior rules so the interpreter and checkpoint contract stay unchanged.
type LogicStateMachine struct {
	ID          string                 `json:"id"`
	Name        string                 `json:"name"`
	Variable    string                 `json:"variable"`
	Initial     string                 `json:"initial"`
	States      []LogicState           `json:"states"`
	Transitions []LogicStateTransition `json:"transitions"`
}

type LogicState struct {
	ID      string        `json:"id"`
	Name    string        `json:"name"`
	Parent  string        `json:"parentId"`
	OnEnter []LogicAction `json:"onEnter"`
	OnExit  []LogicAction `json:"onExit"`
}

type LogicStateTransition struct {
	ID         string           `json:"id"`
	Name       string           `json:"name"`
	From       string           `json:"from"`
	To         string           `json:"to"`
	Priority   int              `json:"priority"`
	Event      LogicEvent       `json:"event"`
	Conditions []LogicCondition `json:"conditions"`
	Actions    []LogicAction    `json:"actions"`
}

func (v *LogicStateMachine) UnmarshalJSON(b []byte) error {
	type wire LogicStateMachine
	return decodeRequired(b, (*wire)(v), "id", "name", "variable", "initial", "states", "transitions")
}

func (v *LogicState) UnmarshalJSON(b []byte) error {
	type wire LogicState
	if err := rejectNullFields(b, "id", "name", "parentId", "onEnter", "onExit"); err != nil {
		return err
	}
	return decodeRequired(b, (*wire)(v), "id", "name", "parentId", "onEnter", "onExit")
}

func (v *LogicStateTransition) UnmarshalJSON(b []byte) error {
	type wire LogicStateTransition
	return decodeRequired(b, (*wire)(v), "id", "name", "from", "to", "priority", "event", "conditions", "actions")
}

type stateChart struct {
	machine  LogicStateMachine
	variable LogicVariable
	states   map[string]LogicState
	children map[string][]string
	leaves   []string
}

func compileStateMachineRules(machines []LogicStateMachine, variables map[string]LogicVariable) ([]LogicRule, error) {
	if len(machines) > 16 {
		return nil, errors.New("상태 머신은 16개까지입니다.")
	}
	rules := make([]LogicRule, 0)
	seenMachines := make(map[string]bool, len(machines))
	seenVariables := make(map[string]bool, len(machines))
	for _, machine := range machines {
		if !fsmID.MatchString(machine.ID) || !validName(machine.Name) || seenMachines[machine.ID] {
			return nil, errors.New("상태 머신 ID·이름은 고유해야 합니다.")
		}
		seenMachines[machine.ID] = true
		variable, ok := variables[machine.Variable]
		if !ok || variable.Type != "string" || variable.TypeSchema != nil || len(variable.Options) == 0 || seenVariables[machine.Variable] {
			return nil, fmt.Errorf("상태 머신 %s에는 고유한 문자열 선택 변수 하나가 필요합니다.", machine.Name)
		}
		seenVariables[machine.Variable] = true
		if machine.States == nil || len(machine.States) < 2 || len(machine.States) > 64 || machine.Transitions == nil || len(machine.Transitions) > 128 {
			return nil, fmt.Errorf("상태 머신 %s에는 상태 2~64개와 전이 0~128개가 필요합니다.", machine.Name)
		}
		chart := stateChart{machine: machine, variable: variable, states: make(map[string]LogicState, len(machine.States)), children: make(map[string][]string)}
		for _, state := range machine.States {
			if !fsmID.MatchString(state.ID) || !validName(state.Name) || chart.states[state.ID].ID != "" || state.OnEnter == nil || state.OnExit == nil || len(state.OnEnter) > 32 || len(state.OnExit) > 32 {
				return nil, fmt.Errorf("상태 머신 %s의 상태 ID·이름·행동을 확인하세요.", machine.Name)
			}
			chart.states[state.ID] = state
		}
		for _, state := range machine.States {
			if state.Parent != "" {
				if _, ok := chart.states[state.Parent]; !ok || state.Parent == state.ID {
					return nil, fmt.Errorf("상태 %s의 부모를 찾을 수 없습니다.", state.Name)
				}
				chart.children[state.Parent] = append(chart.children[state.Parent], state.ID)
			}
		}
		for _, state := range machine.States {
			path, err := chart.path(state.ID)
			if err != nil || len(path) > 8 {
				return nil, fmt.Errorf("상태 %s의 계층은 8단계 이하이며 순환할 수 없습니다.", state.Name)
			}
			if len(chart.children[state.ID]) == 0 {
				chart.leaves = append(chart.leaves, state.ID)
			}
		}
		if len(chart.leaves) < 2 || !slices.Contains(chart.leaves, machine.Initial) {
			return nil, fmt.Errorf("상태 머신 %s의 initial은 자식이 없는 상태여야 합니다.", machine.Name)
		}
		var initial string
		if json.Unmarshal(variable.Initial, &initial) != nil || initial != machine.Initial {
			return nil, fmt.Errorf("상태 머신 %s의 변수 초기값은 initial 상태와 같아야 합니다.", machine.Name)
		}
		optionSet := make(map[string]bool, len(variable.Options))
		for _, value := range variable.Options {
			optionSet[value] = true
		}
		if len(optionSet) != len(chart.leaves) {
			return nil, fmt.Errorf("상태 머신 %s의 문자열 선택지는 leaf 상태와 일치해야 합니다.", machine.Name)
		}
		for _, leaf := range chart.leaves {
			if !optionSet[leaf] {
				return nil, fmt.Errorf("상태 머신 %s의 leaf 상태 %s가 변수 선택지에 없습니다.", machine.Name, leaf)
			}
		}
		transitionIDs := map[string]bool{}
		for _, transition := range machine.Transitions {
			if !fsmID.MatchString(transition.ID) || transition.ID == "initial" || !validName(transition.Name) || transitionIDs[transition.ID] || transition.Priority < 0 || transition.Priority > 32767 || transition.Conditions == nil || len(transition.Conditions) > 16 || transition.Actions == nil || len(transition.Actions) > 32 {
				return nil, fmt.Errorf("상태 머신 %s의 전이 ID·우선순위·조건·행동을 확인하세요.", machine.Name)
			}
			transitionIDs[transition.ID] = true
			if _, ok := chart.states[transition.From]; !ok {
				return nil, fmt.Errorf("전이 %s의 from 상태를 찾을 수 없습니다.", transition.Name)
			}
			if _, ok := chart.states[transition.To]; !ok || len(chart.children[transition.To]) != 0 {
				return nil, fmt.Errorf("전이 %s의 to 상태는 leaf 상태여야 합니다.", transition.Name)
			}
		}
		if initial, ok := chart.initialRule(); ok {
			rules = append(rules, initial)
		}
		transitions := append([]LogicStateTransition(nil), machine.Transitions...)
		slices.SortStableFunc(transitions, func(a, b LogicStateTransition) int { return b.Priority - a.Priority })
		for _, transition := range transitions {
			for _, leaf := range chart.leaves {
				if !chart.isWithin(leaf, transition.From) {
					continue
				}
				rules = append(rules, chart.transitionRule(transition, leaf))
			}
		}
	}
	return rules, nil
}

func (c stateChart) path(id string) ([]string, error) {
	path := make([]string, 0, 8)
	seen := map[string]bool{}
	for id != "" {
		if seen[id] {
			return nil, errors.New("cyclic state parent")
		}
		state, ok := c.states[id]
		if !ok {
			return nil, errors.New("unknown state parent")
		}
		seen[id] = true
		path = append(path, id)
		id = state.Parent
	}
	slices.Reverse(path)
	return path, nil
}

func (c stateChart) isWithin(stateID, parentID string) bool {
	state, ok := c.states[stateID]
	for ok {
		if state.ID == parentID {
			return true
		}
		if state.Parent == "" {
			return false
		}
		state, ok = c.states[state.Parent]
	}
	return false
}

func (c stateChart) initialRule() (LogicRule, bool) {
	actions := make([]LogicAction, 0)
	for _, id := range c.statePath(c.machine.Initial) {
		actions = append(actions, c.states[id].OnEnter...)
	}
	if len(actions) == 0 {
		return LogicRule{}, false
	}
	return LogicRule{
		ID: stateMachineRuleID(c.machine.ID, "initial", c.machine.Initial), Name: fmt.Sprintf("%s · %s", c.machine.Name, c.states[c.machine.Initial].Name),
		Event: LogicEvent{Type: "start"}, Conditions: []LogicCondition{c.stateCondition(c.machine.Initial)},
		Actions: actions, Once: true,
	}, true
}

func (c stateChart) transitionRule(transition LogicStateTransition, fromLeaf string) LogicRule {
	fromPath, toPath := c.statePath(fromLeaf), c.statePath(transition.To)
	common := 0
	for common < len(fromPath) && common < len(toPath) && fromPath[common] == toPath[common] {
		common++
	}
	if fromLeaf == transition.To && common > 0 {
		common--
	}
	actions := make([]LogicAction, 0, 8)
	for i := len(fromPath) - 1; i >= common; i-- {
		actions = append(actions, c.states[fromPath[i]].OnExit...)
	}
	actions = append(actions, transition.Actions...)
	stateValue, _ := json.Marshal(map[string]any{"kind": "literal", "value": transition.To})
	actions = append(actions, LogicAction{Type: "set", Variable: c.machine.Variable, Value: stateValue})
	for i := common; i < len(toPath); i++ {
		actions = append(actions, c.states[toPath[i]].OnEnter...)
	}
	conditions := make([]LogicCondition, 0, len(transition.Conditions)+1)
	conditions = append(conditions, c.stateCondition(fromLeaf))
	conditions = append(conditions, transition.Conditions...)
	return LogicRule{
		ID: stateMachineRuleID(c.machine.ID, transition.ID, fromLeaf), Name: fmt.Sprintf("%s · %s", c.machine.Name, transition.Name),
		Event: transition.Event, Conditions: conditions, Actions: actions,
	}
}

func (c stateChart) statePath(id string) []string {
	path, _ := c.path(id)
	return path
}

func (c stateChart) stateCondition(id string) LogicCondition {
	value, _ := json.Marshal(map[string]any{"kind": "literal", "value": id})
	return LogicCondition{Variable: c.machine.Variable, Op: "eq", Value: value}
}

func stateMachineRuleID(machineID, actionID, stateID string) string {
	return fmt.Sprintf("fsm_%02d_%s_%02d_%s_%02d_%s", len(machineID), machineID, len(actionID), actionID, len(stateID), stateID)
}

var fsmID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,16}$`)

func parseStateMachineRuleID(id string) (machineID, actionID, stateID string, ok bool) {
	if !strings.HasPrefix(id, "fsm_") {
		return "", "", "", false
	}
	position := 4
	read := func() (string, bool) {
		if position+3 > len(id) || id[position] < '0' || id[position] > '9' || id[position+1] < '0' || id[position+1] > '9' || id[position+2] != '_' {
			return "", false
		}
		length := int(id[position]-'0')*10 + int(id[position+1]-'0')
		position += 3
		if length < 1 || length > 16 || position+length > len(id) {
			return "", false
		}
		value := id[position : position+length]
		position += length
		if !fsmID.MatchString(value) {
			return "", false
		}
		return value, true
	}
	var valid bool
	if machineID, valid = read(); !valid {
		return "", "", "", false
	}
	if position >= len(id) || id[position] != '_' {
		return "", "", "", false
	}
	position++
	if actionID, valid = read(); !valid {
		return "", "", "", false
	}
	if position >= len(id) || id[position] != '_' {
		return "", "", "", false
	}
	position++
	if stateID, valid = read(); !valid || position != len(id) {
		return "", "", "", false
	}
	return machineID, actionID, stateID, true
}
