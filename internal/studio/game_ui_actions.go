package studioapp

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
)

func validateGameUIOnClickShape(click GameUIOnClick) error {
	// Check present-but-empty union members before omitempty could hide them.
	if click.Kind == "intent" && (click.Actions != nil || click.ScreenID != "") ||
		click.Kind == "actions" && (click.Intent != "" || click.ScreenID != "") ||
		click.Kind == "screen" && (click.Intent != "" || click.Actions != nil || click.Variable != "" || click.TrueScreenID != "" || click.FalseScreenID != "") ||
		click.Kind == "branch" && (click.Intent != "" || click.ScreenID != "" || click.Actions != nil) {
		return errors.New("버튼 연결은 전용 동작과 행동 목록을 함께 지정할 수 없습니다.")
	}
	raw, err := json.Marshal(click)
	if err != nil {
		return err
	}
	var checked GameUIOnClick
	return json.Unmarshal(raw, &checked)
}

func validateGameUICompositeArguments(action LogicAction, values expressionContext, levelFunctions, projectFunctions map[string]LogicFunction) error {
	if action.Type != "call" && action.Type != "startTask" {
		return nil
	}
	var function LogicFunction
	var ok bool
	if action.Scope == "project" {
		function, ok = projectFunctions[action.Function]
	} else if action.Scope == "" {
		function, ok = levelFunctions[action.Function]
	}
	if !ok {
		return nil
	}
	for _, parameter := range function.Parameters {
		if parameter.TypeSchema == nil {
			continue
		}
		if action.Scope != "project" {
			return errors.New("UI 복합 함수 인자는 프로젝트 함수 직접 호출에서만 지원합니다.")
		}
		if action.Type != "call" {
			return errors.New("복합 함수 인자는 UI 직접 호출에서만 지원합니다.")
		}
		var argument *LogicArgument
		for i := range action.Arguments {
			if action.Arguments[i].Parameter == parameter.ID {
				argument = &action.Arguments[i]
				break
			}
		}
		if argument == nil {
			continue // The shared action validator reports the missing argument.
		}
		props, err := objectFields(argument.Value)
		if err != nil || props["kind"] == nil {
			return fmt.Errorf("복합 함수 인자 %s는 올바른 literal·변수 또는 복합 get 결과여야 합니다.", parameter.ID)
		}
		var kind string
		if json.Unmarshal(props["kind"], &kind) != nil {
			return fmt.Errorf("복합 함수 인자 %s의 종류를 확인하세요.", parameter.ID)
		}
		if kind == "literal" {
			if len(props) != 2 {
				return fmt.Errorf("복합 함수 인자 %s literal에는 kind와 value만 지정하세요.", parameter.ID)
			}
			if props["value"] == nil {
				return fmt.Errorf("복합 함수 인자 %s의 literal 값을 지정하세요.", parameter.ID)
			}
			if err := parameter.TypeSchema.ValidateValue(props["value"]); err != nil {
				return fmt.Errorf("복합 함수 인자 %s: %w", parameter.ID, err)
			}
			continue
		}
		if kind == "operation" {
			if len(props) != 3 {
				return fmt.Errorf("복합 함수 인자 %s 연산 형식을 확인하세요.", parameter.ID)
			}
			var operation string
			if json.Unmarshal(props["op"], &operation) != nil || operation != "get" {
				return fmt.Errorf("복합 함수 인자 %s에는 복합 값을 반환하는 get 연산만 사용할 수 있습니다.", parameter.ID)
			}
			result, err := values.infer(argument.Value)
			if err != nil {
				return fmt.Errorf("복합 함수 인자 %s: %w", parameter.ID, err)
			}
			if result.Kind != parameter.Type || !reflect.DeepEqual(result.TypeSchema, parameter.TypeSchema) {
				return fmt.Errorf("복합 함수 인자 %s의 get 결과 descriptor가 매개변수와 다릅니다.", parameter.ID)
			}
			continue
		}
		if kind != "variable" || props["variable"] == nil {
			return fmt.Errorf("복합 함수 인자 %s는 literal 또는 직접 변수 참조여야 합니다.", parameter.ID)
		}
		var key string
		if json.Unmarshal(props["variable"], &key) != nil {
			return fmt.Errorf("복합 함수 인자 %s의 변수 참조를 확인하세요.", parameter.ID)
		}
		variable, exists := values.Variables[key]
		if !exists || (variable.Scope != "game" && variable.Scope != "level") || variable.Type != parameter.Type || !reflect.DeepEqual(variable.TypeSchema, parameter.TypeSchema) {
			return fmt.Errorf("복합 함수 인자 %s는 같은 descriptor의 적용 가능한 game 또는 level 변수여야 합니다.", parameter.ID)
		}
	}
	return nil
}

// UI button actions use the v7 contract, while a one-shot WAV effect is an
// isolated v17 action. Validate the audio fields against the project library,
// then replace audio nodes only for the legacy action validator so the UI does
// not implicitly gain unrelated v8+ behavior.
func gameUIValidationActions(actions []LogicAction, audioAssets map[string]bool) ([]LogicAction, error) {
	checked := append([]LogicAction(nil), actions...)
	for i, action := range checked {
		switch action.Type {
		case "playAudio":
			if !audioAssets[action.AudioAssetID] {
				return nil, errors.New("게임 UI 효과음은 프로젝트에 있는 WAV 에셋이어야 합니다.")
			}
			if action.Loop || action.Bus != "" && action.Bus != "effects" {
				return nil, errors.New("게임 UI 버튼은 한 번 재생하는 effects WAV만 사용할 수 있습니다.")
			}
			checked[i] = LogicAction{Type: "message", Text: json.RawMessage(`"Game UI WAV validation"`)}
		case "stopAudio":
			return nil, errors.New("게임 UI 버튼에서는 전체 오디오를 정지할 수 없습니다.")
		}
		var err error
		if len(action.Then) > 0 {
			checked[i].Then, err = gameUIValidationActions(action.Then, audioAssets)
			if err != nil {
				return nil, err
			}
		}
		if len(action.Else) > 0 {
			checked[i].Else, err = gameUIValidationActions(action.Else, audioAssets)
			if err != nil {
				return nil, err
			}
		}
		if len(action.Actions) > 0 {
			checked[i].Actions, err = gameUIValidationActions(action.Actions, audioAssets)
			if err != nil {
				return nil, err
			}
		}
	}
	return checked, nil
}

// Actions run in each applicable level's real interpreter. Unlike display
// bindings (which may use a fallback), a catalog-only game variable is not a
// runtime slot. Every applicable level must actually declare it. Public authored
// maps deliberately exclude flattened prefab-private objects and symbols.
func validateGameUIOnClicks(project GameProject, screen GameUIScreen, game map[string]LogicVariable, levels map[string]map[string]LogicVariable) error {
	shared := map[string]LogicFunction{}
	for _, function := range project.ProjectFunctions {
		shared[function.ID] = function
	}
	for _, node := range screen.Nodes {
		click := node.OnClick
		if click == nil {
			continue
		}
		if project.UI.Version < gameUIActionsVersion {
			return errors.New("버튼 연결에는 명시적인 UI 형식 2 이상이 필요합니다.")
		}
		if click.Kind == "screen" {
			if project.UI.Version < gameUIScreenNavigationVersion {
				return errors.New("대화 페이지 이동에는 명시적인 UI 형식 4가 필요합니다.")
			}
			if err := validateGameUIPageRoute(project, screen, node.ID, click.ScreenID); err != nil {
				return err
			}
			continue
		}
		if click.Kind == "branch" {
			if project.UI.Version < gameUIConditionalNavigationVersion {
				return errors.New("조건 대화 분기에는 명시적인 UI 형식 5가 필요합니다.")
			}
			scope, _, valid := gameUIVariableKey(click.Variable)
			if !valid {
				return fmt.Errorf("버튼 %s의 조건 변수 참조가 올바르지 않습니다.", node.ID)
			}
			check := func(definition LogicVariable, exists bool) error {
				if !exists || definition.Type != "boolean" || definition.Options != nil || definition.TypeSchema != nil {
					return fmt.Errorf("버튼 %s의 조건 변수 %q는 적용 레벨마다 선언된 boolean이어야 합니다.", node.ID, click.Variable)
				}
				return nil
			}
			if scope == "game" {
				definition, exists := game[click.Variable]
				if err := check(definition, exists); err != nil {
					return err
				}
			} else {
				if len(screen.Levels) == 0 {
					return fmt.Errorf("버튼 %s의 level 조건 변수에는 화면의 명시적 levels가 필요합니다.", node.ID)
				}
				for _, levelID := range screen.Levels {
					definition, exists := levels[levelID][click.Variable]
					if err := check(definition, exists); err != nil {
						return fmt.Errorf("레벨 %s: %w", levelID, err)
					}
				}
			}
			if click.TrueScreenID == click.FalseScreenID {
				return fmt.Errorf("버튼 %s의 참·거짓 조건은 서로 다른 대화 페이지를 선택해야 합니다.", node.ID)
			}
			if err := validateGameUIPageRoute(project, screen, node.ID, click.TrueScreenID); err != nil {
				return err
			}
			if err := validateGameUIPageRoute(project, screen, node.ID, click.FalseScreenID); err != nil {
				return err
			}
			continue
		}
		if click.Kind != "actions" {
			continue
		}
		for _, level := range project.Levels {
			if len(screen.Levels) != 0 && !slices.Contains(screen.Levels, level.ID) {
				continue
			}
			values := expressionContext{Version: 7, AllowCompositeGetResult: true, Variables: map[string]LogicVariable{}, Signals: map[string]string{}, Objects: map[string]Object{}, AudioAssets: projectAudioAssetIDs(project.Assets), Authoring: project.authoringContext()}
			functions := map[string]LogicFunction{}
			if level.Scene.Logic != nil {
				for _, variable := range level.Scene.Logic.Variables {
					if variable.Scope == "game" || len(screen.Levels) != 0 {
						values.Variables[variable.key()] = variable
					}
				}
				if len(screen.Levels) != 0 {
					for _, signal := range level.Scene.Logic.Signals {
						values.Signals[signal.Name] = signal.Type
					}
					for _, function := range level.Scene.Logic.Functions {
						functions[function.ID] = function
					}
				}
			}
			if len(screen.Levels) != 0 {
				for _, object := range level.Scene.Objects {
					values.Objects[object.ID] = object
				}
			}
			context := behaviorValidationContext{Values: values, Functions: functions, ProjectFunctions: shared}
			validationActions, err := gameUIValidationActions(click.Actions, values.AudioAssets)
			if err != nil {
				return fmt.Errorf("버튼 %s, 레벨 %s: %w", node.ID, level.ID, err)
			}
			if _, err := validateBehaviorActions(validationActions, context, false); err != nil {
				return fmt.Errorf("버튼 %s, 레벨 %s: %w (레벨 참조에는 명시적 levels, game 변수에는 적용 레벨마다 선언이 필요합니다.)", node.ID, level.ID, err)
			}
			// Reuse the existing recursive action visitor after its depth/node
			// budget has been validated. UI has no implicit event or local scope.
			logic := &GameplayLogic{Rules: []LogicRule{{Actions: click.Actions}}}
			if err := walkLogicActions(logic, func(action LogicAction) error {
				if err := validateGameUICompositeArguments(action, values, functions, shared); err != nil {
					return err
				}
				checkSignal := func(name string) error {
					if len(screen.Levels) == 0 || values.Signals[name] == "" {
						return fmt.Errorf("UI 신호 %q에는 명시적 levels와 각 레벨의 공개 신호 선언이 필요합니다. 기존 행동의 미선언 신호는 UI 연결에서 지원하지 않습니다.", name)
					}
					return nil
				}
				checkPortal := func(destinationID, actorID string) error {
					if len(screen.Levels) == 0 {
						return errors.New("UI 레벨 이동에는 명시적 levels가 필요합니다.")
					}
					destination := project.level(destinationID)
					if destination == nil || destination.ID == level.ID {
						return errors.New("UI 이동 대상은 다른 실제 레벨이어야 합니다.")
					}
					if actorID != "" && !slices.ContainsFunc(destination.Scene.Objects, func(object Object) bool { return object.ID == actorID && object.hasRole("exit") }) {
						return errors.New("UI 이동의 공개 도착 관문을 찾을 수 없습니다.")
					}
					return nil
				}
				if action.Type == "emit" {
					return checkSignal(action.Name)
				}
				if action.Type == "portal" {
					return checkPortal(action.LevelID, action.ActorID)
				}
				if action.Type == "spawn" && action.Bindings != nil {
					for _, signal := range action.Bindings.Signals {
						if err := checkSignal(signal); err != nil {
							return err
						}
					}
					for _, portal := range action.Bindings.Portals {
						if err := checkPortal(portal.LevelID, portal.ActorID); err != nil {
							return err
						}
					}
				}
				return nil
			}); err != nil {
				return fmt.Errorf("버튼 %s, 레벨 %s: %w", node.ID, level.ID, err)
			}
		}
	}
	return nil
}

func validateGameUIPageRoute(project GameProject, screen GameUIScreen, nodeID, targetID string) error {
	var target *GameUIScreen
	for i := range project.UI.Screens {
		if project.UI.Screens[i].ID == targetID {
			target = &project.UI.Screens[i]
			break
		}
	}
	if target == nil || target.Role != "pause" || !target.Modal {
		return fmt.Errorf("버튼 %s의 대화 페이지 대상은 존재하는 모달 일시 정지 화면이어야 합니다.", nodeID)
	}
	if len(screen.Levels) == 0 && len(target.Levels) != 0 {
		return fmt.Errorf("버튼 %s의 모든 레벨 화면은 모든 레벨에서 사용할 수 있는 대화 페이지를 선택해야 합니다.", nodeID)
	}
	for _, level := range project.Levels {
		sourceApplies := len(screen.Levels) == 0 || slices.Contains(screen.Levels, level.ID)
		targetApplies := len(target.Levels) == 0 || slices.Contains(target.Levels, level.ID)
		if sourceApplies && !targetApplies {
			return fmt.Errorf("버튼 %s의 대화 페이지 대상은 적용 레벨 %s에서도 사용할 수 있어야 합니다.", nodeID, level.ID)
		}
	}
	return nil
}

// uiVersion is an explicit authoring choice, never an importer repair. Existing
// UI2–UI6 screens keep their version when older clients submit a normal edit.
func applyGameUIAuthoringVersion(ui *GameUI, version *int) error {
	if version == nil {
		return nil
	}
	if !validGameUIVersion(*version) || *version < gameUIActionsVersion || *version < ui.Version {
		return errors.New("화면 작성의 uiVersion은 명시적 UI 형식 2~6으로 올려야 합니다. 기존 형식을 낮추지 않습니다.")
	}
	ui.Version = *version
	return nil
}
