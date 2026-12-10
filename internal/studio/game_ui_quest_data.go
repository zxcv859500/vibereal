package studioapp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"vibereal.studio/editor/internal/enginewire"
)

// gameUIQuestVariable is the small, public subset the native quest/reward
// editor can author. Other game variables remain in the project unchanged.
type gameUIQuestVariable struct {
	ID      string          `json:"id"`
	Name    string          `json:"name"`
	Type    string          `json:"type"`
	Initial json.RawMessage `json:"initial"`
	Options []string        `json:"options,omitempty"`
}

const gameUIQuestDataMaxBytes = 256 * 1024

func editableQuestVariable(variable LogicVariable) (gameUIQuestVariable, bool) {
	if variable.Scope != "game" {
		return gameUIQuestVariable{}, false
	}
	typeName := variable.Type
	if gameUIStringListVariable(variable) {
		typeName = "stringList"
	}
	if !slices.Contains([]string{"boolean", "number", "string", "stringList"}, typeName) {
		return gameUIQuestVariable{}, false
	}
	return gameUIQuestVariable{
		ID: variable.ID, Name: variable.Name, Type: typeName,
		Initial: bytes.Clone(variable.Initial), Options: slices.Clone(variable.Options),
	}, true
}

func (p GameProject) gameUIQuestData() []gameUIQuestVariable {
	definitions, err := p.gameStateCatalog()
	if err != nil {
		return []gameUIQuestVariable{}
	}
	result := make([]gameUIQuestVariable, 0, len(definitions))
	for _, variable := range definitions {
		if editable, ok := editableQuestVariable(variable); ok {
			result = append(result, editable)
		}
	}
	slices.SortFunc(result, func(a, b gameUIQuestVariable) int { return slices.Compare([]byte(a.ID), []byte(b.ID)) })
	return result
}

func normalizeGameUIQuestData(data []gameUIQuestVariable) ([]LogicVariable, error) {
	if len(data) > 128 {
		return nil, errors.New("퀘스트·보상 게임 변수는 128개까지입니다.")
	}
	result := make([]LogicVariable, 0, len(data))
	seen := map[string]bool{}
	for _, item := range data {
		if !idPattern.MatchString(item.ID) || !validName(item.Name) || seen[item.ID] {
			return nil, errors.New("퀘스트·보상 변수의 고유 ID와 이름을 확인하세요.")
		}
		seen[item.ID] = true
		if len(item.Initial) == 0 || len(item.Initial) > gameUIQuestDataMaxBytes || !json.Valid(item.Initial) {
			return nil, fmt.Errorf("%s의 초기 JSON 값이 비어 있거나 256 KiB 한도를 넘었습니다.", item.Name)
		}
		variable := LogicVariable{ID: item.ID, Name: item.Name, Scope: "game", Initial: bytes.Clone(item.Initial)}
		if len(item.Options) != 0 {
			variable.Options = slices.Clone(item.Options)
		}
		switch item.Type {
		case "boolean", "number", "string":
			variable.Type = item.Type
		case "stringList":
			variable.Type = "array"
			variable.TypeSchema = &LogicTypeDescriptor{Version: logicTypeSchemaVersion, Root: LogicValueType{Kind: "array", Items: &LogicValueType{Kind: "string"}}}
		default:
			return nil, fmt.Errorf("%s의 자료형은 참/거짓·숫자·문자열·문자열 목록 중에서 선택하세요.", item.Name)
		}
		if variable.Type != "string" && len(variable.Options) != 0 {
			return nil, fmt.Errorf("%s의 선택지는 문자열 변수에만 지정할 수 있습니다.", item.Name)
		}
		if err := variable.checkInitialValue(variable.Initial, true); err != nil {
			return nil, fmt.Errorf("%s의 초기값: %w", item.Name, err)
		}
		if item.Type == "stringList" {
			if _, err := parseGameUIStringList(variable.Initial); err != nil {
				return nil, fmt.Errorf("%s의 문자열 목록 초기값: %w", item.Name, err)
			}
		}
		result = append(result, variable)
	}
	slices.SortFunc(result, func(a, b LogicVariable) int { return slices.Compare([]byte(a.ID), []byte(b.ID)) })
	return result, nil
}

func (d *desktop) handleGameUIQuestData(op desktopInput) error {
	if !enginewire.ValidID(op.UIRequestID) || op.BaseProjectRevision == "" {
		return errors.New("요청 번호와 프로젝트 수정 번호가 필요합니다.")
	}
	if op.BaseProjectRevision != d.projectRevision {
		return errors.New("프로젝트가 변경되었습니다. 퀘스트·보상 초안을 보관하고 최신 수정 번호로 다시 적용하세요.")
	}
	if d.app.game != nil {
		return errors.New("배포 게임에서는 퀘스트·보상 데이터를 편집할 수 없습니다.")
	}
	if d.run != "" || d.wantPlay {
		return errors.New("플레이를 중지하면 퀘스트·보상 데이터를 편집할 수 있습니다.")
	}
	if d.project.UI == nil || d.project.Version < 13 {
		return errors.New("게임 UI를 먼저 만들면 퀘스트·보상 데이터를 편집할 수 있습니다.")
	}
	edited, err := normalizeGameUIQuestData(op.UIQuestData)
	if err != nil {
		return err
	}
	next := d.project.editable()
	current, err := next.gameStateCatalog()
	if err != nil {
		return err
	}
	byID := make(map[string]LogicVariable, len(edited)+len(current))
	for _, variable := range edited {
		byID[variable.ID] = variable
	}
	for _, variable := range current {
		if _, editable := editableQuestVariable(variable); editable {
			continue
		}
		if _, collision := byID[variable.ID]; collision {
			return fmt.Errorf("%s ID는 편집할 수 없는 기존 게임 변수에서 사용 중입니다.", variable.ID)
		}
		byID[variable.ID] = variable
	}
	if len(byID) > 128 {
		return errors.New("프로젝트 전체의 게임 변수는 128개까지입니다.")
	}
	shared := make([]LogicVariable, 0, len(byID))
	needsStringList := false
	for _, variable := range byID {
		shared = append(shared, variable)
		needsStringList = needsStringList || gameUIStringListVariable(variable)
	}
	slices.SortFunc(shared, func(a, b LogicVariable) int { return slices.Compare([]byte(a.ID), []byte(b.ID)) })
	for i := range next.Levels {
		level := &next.Levels[i]
		logic := level.Scene.Logic
		if logic == nil {
			logic = &GameplayLogic{Version: 6, Variables: []LogicVariable{}, Signals: []LogicSignal{}, Functions: []LogicFunction{}, Rules: []LogicRule{}}
		} else {
			logic = cloneLogic(logic)
		}
		variables := make([]LogicVariable, 0, len(logic.Variables)+len(shared))
		for _, variable := range logic.Variables {
			if variable.Scope != "game" {
				variables = append(variables, variable)
			}
		}
		variables = append(variables, shared...)
		logic.Variables = variables
		if needsStringList {
			level.Scene.Version = max(level.Scene.Version, 12)
			logic.Version = max(logic.Version, 8)
		}
		level.Scene.Logic = logic
	}
	if err := next.validate(); err != nil {
		return err
	}
	raw, err := next.portable()
	if err != nil {
		return err
	}
	d.uiReceipt = &gameUIReceipt{RequestID: op.UIRequestID, Type: op.Type}
	defer func() { d.uiReceipt = nil }()
	if bytes.Equal(raw, d.document) {
		d.state("퀘스트·보상 데이터 변경 사항이 없습니다.")
		return nil
	}
	return d.commit(next, "퀘스트·보상 데이터를 저장했습니다.", op.Type)
}
