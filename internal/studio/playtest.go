package studioapp

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"vibereal.studio/editor/internal/enginehost"
	"vibereal.studio/editor/internal/enginewire"
)

const (
	playtestPlanVersion  = 1
	playtestMaxSteps     = 32
	playtestMaxChecks    = 32
	playtestMaxSeconds   = 30.0
	playtestReportLimit  = 100
	playtestMaxReportLen = 1 << 20
)

var playtestKeys = []string{"KeyW", "KeyA", "KeyS", "KeyD", "ArrowUp", "ArrowDown", "ArrowLeft", "ArrowRight", "Space", "KeyR", "KeyE"}

// Playtest plans are deliberately input-only. A generated plan cannot run
// commands, read files, call the network, or mutate the authored project.
type playtestPlan struct {
	Version    int                 `json:"version"`
	Summary    string              `json:"summary"`
	Steps      []playtestStep      `json:"steps"`
	Assertions []playtestAssertion `json:"assertions"`
}

type playtestStep struct {
	Name     string            `json:"name"`
	Keys     []string          `json:"keys"`
	Jump     bool              `json:"jump"`
	Interact bool              `json:"interact"`
	Seconds  float64           `json:"seconds"`
	UIAction *playtestUIAction `json:"uiAction,omitempty"`
}

type playtestUIAction struct {
	ScreenID string `json:"screenId"`
	NodeID   string `json:"nodeId"`
}

func (s *playtestStep) UnmarshalJSON(raw []byte) error {
	type wire playtestStep
	return decodeRequired(raw, (*wire)(s), "name", "keys", "jump", "interact", "seconds")
}

func (a *playtestUIAction) UnmarshalJSON(raw []byte) error {
	type wire playtestUIAction
	return decodeRequired(raw, (*wire)(a), "screenId", "nodeId")
}

type playtestAssertion struct {
	Step     int             `json:"step"`
	Kind     string          `json:"kind"`
	Target   string          `json:"target,omitempty"`
	Operator string          `json:"operator,omitempty"`
	Expected json.RawMessage `json:"expected"`
}

type playtestRequest struct {
	Prompt           string          `json:"prompt,omitempty"`
	Project          *GameProject    `json:"project,omitempty"`
	Scene            *Scene          `json:"scene,omitempty"`
	ProjectFunctions []LogicFunction `json:"projectFunctions,omitempty"`
	LevelID          string          `json:"levelId,omitempty"`
	Plan             *playtestPlan   `json:"plan,omitempty"`
}

func (p *playtestPlan) UnmarshalJSON(raw []byte) error {
	type wire playtestPlan
	return decodeRequired(raw, (*wire)(p), "version", "summary", "steps", "assertions")
}

func (a *playtestAssertion) UnmarshalJSON(raw []byte) error {
	fields, err := objectFields(raw)
	if err != nil {
		return err
	}
	var kind string
	if err := json.Unmarshal(fields["kind"], &kind); err != nil {
		return errors.New("검사 종류가 없습니다.")
	}
	allowed := map[string]bool{"step": true, "kind": true, "expected": true}
	required := []string{"step", "kind", "expected"}
	switch kind {
	case "variable":
		allowed["target"], allowed["operator"] = true, true
		required = append(required, "target", "operator")
	case "actorActive", "actorExists":
		allowed["target"] = true
		required = append(required, "target")
	case "statusMode":
	case "uiPhase":
	case "collected":
		allowed["operator"] = true
		required = append(required, "operator")
	default:
		return errors.New("지원하지 않는 검사 종류입니다.")
	}
	for name := range fields {
		if !allowed[name] {
			return fmt.Errorf("검사 속성 %q는 이 종류에서 사용할 수 없습니다.", name)
		}
	}
	type wire playtestAssertion
	return decodeRequired(raw, (*wire)(a), required...)
}

func (r *playtestRequest) UnmarshalJSON(raw []byte) error {
	if err := rejectNullFields(raw, "project", "scene", "projectFunctions", "plan"); err != nil {
		return err
	}
	type wire playtestRequest
	return decodeRequired(raw, (*wire)(r))
}

type playtestAssertionResult struct {
	Assertion playtestAssertion `json:"assertion"`
	Passed    bool              `json:"passed"`
	Actual    json.RawMessage   `json:"actual"`
}

type playtestStepResult struct {
	Step       int                       `json:"step"`
	Name       string                    `json:"name"`
	Keys       []string                  `json:"keys"`
	Jump       bool                      `json:"jump"`
	Interact   bool                      `json:"interact"`
	Seconds    float64                   `json:"seconds"`
	PlayTime   float64                   `json:"playTime"`
	UIAction   *playtestUIAction         `json:"uiAction,omitempty"`
	Assertions []playtestAssertionResult `json:"assertions"`
}

type playtestSourceLocation struct {
	Path       string `json:"path"`
	Kind       string `json:"kind"`
	ID         string `json:"id"`
	Name       string `json:"name,omitempty"`
	ActionType string `json:"actionType,omitempty"`
}

type playtestDiagnostic struct {
	Step      int                      `json:"step,omitempty"`
	Phase     string                   `json:"phase"`
	Message   string                   `json:"message"`
	Assertion *playtestAssertionResult `json:"assertion,omitempty"`
	Related   []playtestSourceLocation `json:"related"`
}

type playtestReport struct {
	Version      int                  `json:"version"`
	ID           string               `json:"id"`
	Status       string               `json:"status"`
	Summary      string               `json:"summary"`
	LevelID      string               `json:"levelId"`
	SourceSHA256 string               `json:"sourceSHA256"`
	StartedAt    string               `json:"startedAt"`
	FinishedAt   string               `json:"finishedAt"`
	Plan         *playtestPlan        `json:"plan,omitempty"`
	Steps        []playtestStepResult `json:"steps"`
	Diagnostics  []playtestDiagnostic `json:"diagnostics"`
	Usage        *aiUsageSummary      `json:"usage,omitempty"`
	Error        string               `json:"error,omitempty"`
}

func (s *playtestSourceLocation) UnmarshalJSON(raw []byte) error {
	type wire playtestSourceLocation
	return decodeRequired(raw, (*wire)(s), "path", "kind", "id")
}

func (d *playtestDiagnostic) UnmarshalJSON(raw []byte) error {
	type wire playtestDiagnostic
	return decodeRequired(raw, (*wire)(d), "phase", "message", "related")
}

func (r *playtestAssertionResult) UnmarshalJSON(raw []byte) error {
	type wire playtestAssertionResult
	return decodeRequired(raw, (*wire)(r), "assertion", "passed", "actual")
}

func (s *playtestStepResult) UnmarshalJSON(raw []byte) error {
	type wire playtestStepResult
	return decodeRequired(raw, (*wire)(s), "step", "name", "keys", "jump", "interact", "seconds", "playTime", "assertions")
}

func (r *playtestReport) UnmarshalJSON(raw []byte) error {
	fields, err := objectFields(raw)
	if err != nil {
		return err
	}
	type wire playtestReport
	if err := decodeRequired(raw, (*wire)(r), "version", "id", "status", "summary", "levelId", "sourceSHA256", "startedAt", "finishedAt", "steps"); err != nil {
		return err
	}
	if r.Version >= 2 {
		for _, name := range []string{"plan", "diagnostics"} {
			if value, ok := fields[name]; !ok || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
				return fmt.Errorf("playtest report %q field is required", name)
			}
		}
		if r.Plan == nil || r.Diagnostics == nil {
			return errors.New("playtest report plan/diagnostics shape is invalid")
		}
	}
	return nil
}

func playtestPlanSchema() schema {
	str := schema{"type": "string"}
	boolean := schema{"type": "boolean"}
	uiAction := requiredObject(schema{"screenId": str, "nodeId": str}, "screenId", "nodeId")
	step := requiredObject(schema{
		"name": schema{"type": "string", "minLength": 1, "maxLength": 120},
		"keys": schema{"type": "array", "maxItems": 11, "items": schema{"type": "string", "enum": playtestKeys}},
		"jump": boolean, "interact": boolean,
		"seconds":  schema{"type": "number", "minimum": 0.1, "maximum": 5},
		"uiAction": schema{"anyOf": []schema{uiAction, schema{"type": "null"}}},
	}, "name", "keys", "jump", "interact", "seconds", "uiAction")
	value := schema{"anyOf": []schema{{"type": "boolean"}, {"type": "number"}, str}}
	assertions := []schema{
		requiredObject(schema{"step": schema{"type": "integer", "minimum": 1, "maximum": playtestMaxSteps}, "kind": schema{"type": "string", "enum": []string{"variable"}}, "target": str, "operator": schema{"type": "string", "enum": []string{"eq", "ne"}}, "expected": value}, "step", "kind", "target", "operator", "expected"),
		requiredObject(schema{"step": schema{"type": "integer", "minimum": 1, "maximum": playtestMaxSteps}, "kind": schema{"type": "string", "enum": []string{"actorActive", "actorExists"}}, "target": str, "expected": boolean}, "step", "kind", "target", "expected"),
		requiredObject(schema{"step": schema{"type": "integer", "minimum": 1, "maximum": playtestMaxSteps}, "kind": schema{"type": "string", "enum": []string{"statusMode"}}, "expected": schema{"type": "string", "enum": []string{"play", "won", "lost"}}}, "step", "kind", "expected"),
		requiredObject(schema{"step": schema{"type": "integer", "minimum": 1, "maximum": playtestMaxSteps}, "kind": schema{"type": "string", "enum": []string{"uiPhase"}}, "expected": schema{"type": "string", "enum": []string{"title", "playing", "paused"}}}, "step", "kind", "expected"),
		requiredObject(schema{"step": schema{"type": "integer", "minimum": 1, "maximum": playtestMaxSteps}, "kind": schema{"type": "string", "enum": []string{"collected"}}, "operator": schema{"type": "string", "enum": []string{"eq", "ne"}}, "expected": schema{"type": "integer", "minimum": 0, "maximum": 256}}, "step", "kind", "operator", "expected"),
	}
	return requiredObject(schema{
		"version":    schema{"type": "integer", "const": playtestPlanVersion},
		"summary":    schema{"type": "string", "minLength": 1, "maxLength": 240},
		"steps":      schema{"type": "array", "minItems": 1, "maxItems": playtestMaxSteps, "items": step},
		"assertions": schema{"type": "array", "minItems": 1, "maxItems": playtestMaxChecks, "items": schema{"anyOf": assertions}},
	}, "version", "summary", "steps", "assertions")
}

func (a *remoteAI) playtestPlan(ctx context.Context, settings Settings, key, prompt string, project GameProject, levelID string) (playtestPlan, error) {
	if !supportedRemoteProvider(settings.Provider) {
		return playtestPlan{}, errors.New("자동 플레이 계획에는 OpenAI, Mistral 또는 Ollama 연결이 필요합니다.")
	}
	if strings.TrimSpace(prompt) == "" || len([]rune(prompt)) > 4000 {
		return playtestPlan{}, errors.New("검사 조건을 1~4,000자로 입력하세요.")
	}
	view, err := project.view(levelID)
	if err != nil {
		return playtestPlan{}, err
	}
	actors := make([]fields, 0, len(view.Objects))
	for _, object := range view.Objects {
		actors = append(actors, fields{"id": object.ID, "name": object.Name, "type": object.Type})
	}
	variables := []fields{}
	if view.Logic != nil {
		for _, value := range view.Logic.Variables {
			variables = append(variables, fields{"key": value.key(), "name": value.Name, "type": value.Type})
		}
	}
	uiButtons := playtestUIButtons(project, levelID)
	contextValue := fields{"project": project.Name, "levelId": levelID, "level": view.Name, "actors": actors, "variables": variables,
		"uiButtons": uiButtons, "allowedKeys": playtestKeys, "limit": fields{"steps": playtestMaxSteps, "seconds": playtestMaxSeconds}}
	contextJSON, err := json.Marshal(contextValue)
	if err != nil || len(contextJSON) > 64<<10 {
		return playtestPlan{}, errors.New("검사 계획 문맥이 허용 크기를 넘었습니다.")
	}
	instructions := "Convert the user's natural-language game condition into a bounded playtest plan. Use only actor and variable IDs from the supplied context. A step holds exactly the listed keys and optional one-shot jump/interact for 0.1 to 5 seconds. When needed, uiAction activates one listed screen/node button and uiPhase checks the actual title/playing/paused UI phase. Assertions run after their numbered step and may inspect declared variables, actor existence/activity, mode (play/won/lost), UI phase, or collected count. Never invent IDs, code, commands, file/network access, or project edits. Use JSON matching the schema only."
	format := playtestPlanSchema()
	input := map[string]any{"model": settings.Model, "instructions": instructions, "input": "Condition:\n" + prompt + "\nProject context:\n" + string(contextJSON), "store": false,
		"text": schema{"format": schema{"type": "json_schema", "strict": true, "name": "playtest_plan", "schema": format}}}
	decode := func(raw string) (playtestPlan, error) {
		var plan playtestPlan
		if err := decodeRequired([]byte(raw), &plan, "version", "summary", "steps", "assertions"); err != nil {
			return playtestPlan{}, errors.New("자동 플레이 계획 형식을 읽지 못했습니다.")
		}
		if err := validatePlaytestPlan(plan, project, levelID); err != nil {
			return playtestPlan{}, err
		}
		return plan, nil
	}
	switch settings.Provider {
	case "openai", "mistral":
		if settings.APIProtocol == "chat_completions" {
			text, err := a.chatCompletionsJSON(ctx, settings, key, "playtest_plan", instructions, "Condition:\n"+prompt+"\nProject context:\n"+string(contextJSON), format, 0)
			if err != nil {
				return playtestPlan{}, err
			}
			return decode(text)
		}
		var response struct {
			Output []struct{ Content []struct{ Type, Text string } }
		}
		if err := a.call(ctx, "POST", settings.Endpoint+"/responses", key, input, &response); err != nil {
			return playtestPlan{}, err
		}
		var text strings.Builder
		for _, item := range response.Output {
			for _, content := range item.Content {
				if content.Type == "output_text" {
					text.WriteString(content.Text)
				}
			}
		}
		return decode(text.String())
	case "ollama":
		messages := []Turn{{Role: "system", Content: instructions}, {Role: "user", Content: "Condition:\n" + prompt + "\nProject context:\n" + string(contextJSON)}}
		for attempt := 0; attempt < 2; attempt++ {
			var response struct{ Message Turn }
			request := map[string]any{"model": settings.Model, "messages": messages, "format": format, "stream": false, "options": map[string]any{"temperature": 0, "num_ctx": 8192}}
			if err := a.call(ctx, "POST", settings.Endpoint+"/api/chat", "", request, &response); err != nil {
				return playtestPlan{}, err
			}
			plan, err := decode(response.Message.Content)
			if err == nil || attempt == 1 {
				return plan, err
			}
			messages = append(messages, Turn{Role: "assistant", Content: response.Message.Content}, Turn{Role: "user", Content: "검증 오류: " + err.Error() + ". 조건을 만족하는 유효한 JSON만 다시 작성하세요."})
		}
	}
	return playtestPlan{}, errors.New("자동 플레이 검사에는 OpenAI, Mistral 또는 Ollama 연결이 필요합니다.")
}

func playtestUIButtons(project GameProject, levelID string) []fields {
	buttons := []fields{}
	if project.UI == nil {
		return buttons
	}
	for _, screen := range project.UI.Screens {
		if len(screen.Levels) > 0 && !slices.Contains(screen.Levels, levelID) {
			continue
		}
		for _, node := range screen.Nodes {
			if node.Type != "button" || node.OnClick == nil {
				continue
			}
			label := node.Name
			if node.Text != nil && strings.TrimSpace(*node.Text) != "" {
				label = *node.Text
			}
			button := fields{"screenId": screen.ID, "screen": screen.Name, "nodeId": node.ID, "button": node.Name, "label": label, "action": node.OnClick.Kind}
			if node.OnClick.Kind == "intent" {
				button["intent"] = node.OnClick.Intent
			}
			buttons = append(buttons, button)
		}
	}
	return buttons
}

func validatePlaytestUIAction(project GameProject, levelID string, action playtestUIAction) error {
	if project.UI == nil {
		return errors.New("UI 버튼 동작은 게임 UI가 있는 프로젝트에서만 사용할 수 있습니다.")
	}
	for _, screen := range project.UI.Screens {
		if screen.ID != action.ScreenID || len(screen.Levels) > 0 && !slices.Contains(screen.Levels, levelID) {
			continue
		}
		for _, node := range screen.Nodes {
			if node.ID == action.NodeID && node.Type == "button" && node.OnClick != nil {
				return nil
			}
		}
	}
	return errors.New("자동 플레이 계획의 UI 화면 또는 실행 가능한 버튼을 찾을 수 없습니다.")
}

func validatePlaytestPlan(plan playtestPlan, project GameProject, levelID string) error {
	if plan.Version != playtestPlanVersion || strings.TrimSpace(plan.Summary) == "" || len([]rune(plan.Summary)) > 240 || len(plan.Steps) == 0 || len(plan.Steps) > playtestMaxSteps || len(plan.Assertions) == 0 || len(plan.Assertions) > playtestMaxChecks {
		return errors.New("자동 플레이 계획의 버전, 설명, 단계 또는 검사 개수를 확인하세요.")
	}
	view, err := project.view(levelID)
	if err != nil {
		return err
	}
	actors := make(map[string]bool, len(view.Objects))
	for _, object := range view.Objects {
		actors[object.ID] = true
	}
	variables := map[string]LogicVariable{}
	if view.Logic != nil {
		for _, value := range view.Logic.Variables {
			variables[value.key()] = value
		}
	}
	seconds := 0.0
	for i, step := range plan.Steps {
		if strings.TrimSpace(step.Name) == "" || len([]rune(step.Name)) > 120 || math.IsNaN(step.Seconds) || math.IsInf(step.Seconds, 0) || step.Seconds > 5 || step.Seconds < .1 || len(step.Keys) > 11 {
			return fmt.Errorf("%d단계의 이름·입력·시간을 확인하세요.", i+1)
		}
		seconds += step.Seconds
		seen := map[string]bool{}
		for _, key := range step.Keys {
			if !slices.Contains(playtestKeys, key) || seen[key] {
				return fmt.Errorf("%d단계의 입력 키를 확인하세요.", i+1)
			}
			seen[key] = true
		}
		if step.UIAction != nil {
			if err := validatePlaytestUIAction(project, levelID, *step.UIAction); err != nil {
				return fmt.Errorf("%d단계의 UI 버튼을 확인하세요: %w", i+1, err)
			}
		}
	}
	if seconds > playtestMaxSeconds {
		return errors.New("자동 플레이 총 실행 시간은 30초까지입니다.")
	}
	for i, assertion := range plan.Assertions {
		if assertion.Step < 1 || assertion.Step > len(plan.Steps) {
			return fmt.Errorf("%d번째 검사의 단계 번호가 없습니다.", i+1)
		}
		switch assertion.Kind {
		case "variable":
			variable, ok := variables[assertion.Target]
			if !ok || assertion.Operator != "eq" && assertion.Operator != "ne" {
				return fmt.Errorf("%d번째 검사의 변수 또는 비교 연산자를 확인하세요.", i+1)
			}
			if err := validatePlaytestExpected(assertion.Expected, variable.Type); err != nil {
				return fmt.Errorf("%d번째 검사의 기대 변수 값을 확인하세요: %w", i+1, err)
			}
		case "actorActive", "actorExists":
			if !actors[assertion.Target] || (!bytes.Equal(bytes.TrimSpace(assertion.Expected), []byte("true")) && !bytes.Equal(bytes.TrimSpace(assertion.Expected), []byte("false"))) {
				return fmt.Errorf("%d번째 검사의 액터 또는 기대값을 확인하세요.", i+1)
			}
		case "statusMode":
			var expected string
			if len(bytes.TrimSpace(assertion.Expected)) == 0 || bytes.TrimSpace(assertion.Expected)[0] != '"' || json.Unmarshal(assertion.Expected, &expected) != nil || !slices.Contains([]string{"play", "won", "lost"}, expected) {
				return fmt.Errorf("%d번째 검사의 게임 상태를 확인하세요.", i+1)
			}
		case "uiPhase":
			var expected string
			if project.UI == nil || len(bytes.TrimSpace(assertion.Expected)) == 0 || bytes.TrimSpace(assertion.Expected)[0] != '"' || json.Unmarshal(assertion.Expected, &expected) != nil || !slices.Contains([]string{"title", "playing", "paused"}, expected) {
				return fmt.Errorf("%d번째 검사의 게임 UI 상태를 확인하세요.", i+1)
			}
		case "collected":
			var number json.Number
			decoder := json.NewDecoder(bytes.NewReader(assertion.Expected))
			decoder.UseNumber()
			var raw any
			parseErr := decoder.Decode(&raw)
			if parsed, ok := raw.(json.Number); ok {
				number = parsed
			} else if parseErr == nil {
				parseErr = errors.New("expected integer")
			}
			expected, numberErr := strconv.ParseInt(number.String(), 10, 64)
			if assertion.Operator != "eq" && assertion.Operator != "ne" || parseErr != nil || numberErr != nil || expected < 0 || expected > 256 {
				return fmt.Errorf("%d번째 검사의 수집 개수를 확인하세요.", i+1)
			}
		default:
			return fmt.Errorf("%d번째 검사의 종류를 지원하지 않습니다.", i+1)
		}
	}
	return nil
}

func validatePlaytestExpected(raw json.RawMessage, typ string) error {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return errors.New("기대값이 없습니다.")
	}
	switch typ {
	case "number":
		if trimmed[0] != '-' && (trimmed[0] < '0' || trimmed[0] > '9') {
			return errors.New("숫자 변수가 아닙니다.")
		}
		var value float64
		if json.Unmarshal(raw, &value) != nil || math.IsNaN(value) || math.IsInf(value, 0) {
			return errors.New("숫자 변수가 아닙니다.")
		}
	case "boolean":
		if !bytes.Equal(trimmed, []byte("true")) && !bytes.Equal(trimmed, []byte("false")) {
			return errors.New("논리 변수와 형식이 다릅니다.")
		}
		var value bool
		if json.Unmarshal(raw, &value) != nil {
			return errors.New("논리 변수와 형식이 다릅니다.")
		}
	case "string":
		if trimmed[0] != '"' {
			return errors.New("문자 변수와 형식이 다릅니다.")
		}
		var value string
		if json.Unmarshal(raw, &value) != nil || len([]rune(value)) > 160 {
			return errors.New("문자 변수와 형식이 다릅니다.")
		}
	default:
		return errors.New("이 변수 형식은 검사를 지원하지 않습니다.")
	}
	return nil
}

func playtestEqual(actual, expected json.RawMessage) bool {
	var a, b any
	decode := func(raw json.RawMessage, target any) error {
		d := json.NewDecoder(bytes.NewReader(raw))
		d.UseNumber()
		return d.Decode(target)
	}
	if decode(actual, &a) != nil || decode(expected, &b) != nil {
		return false
	}
	if av, ok := a.(json.Number); ok {
		if bv, ok := b.(json.Number); ok {
			af, e1 := av.Float64()
			bf, e2 := bv.Float64()
			return e1 == nil && e2 == nil && af == bf
		}
	}
	return reflect.DeepEqual(a, b)
}

func playtestBoundary(raw json.RawMessage) (enginewire.CaptureBoundary, error) {
	var frame struct {
		VisitEpoch       string `json:"visitEpoch"`
		ResourceRevision uint64 `json:"resourceRevision"`
		Registry         struct {
			Session        string `json:"session"`
			LevelID        string `json:"levelId"`
			Revision       uint64 `json:"revision"`
			NextGeneration uint64 `json:"nextGeneration"`
		} `json:"registry"`
	}
	if err := json.Unmarshal(raw, &frame); err != nil || frame.VisitEpoch == "" || frame.ResourceRevision == 0 || frame.Registry.Session == "" || frame.Registry.LevelID == "" {
		return enginewire.CaptureBoundary{}, errors.New("실행 프레임 경계를 확인할 수 없습니다.")
	}
	return enginewire.CaptureBoundary{VisitEpoch: frame.VisitEpoch, ResourceRevision: frame.ResourceRevision, Session: frame.Registry.Session, LevelID: frame.Registry.LevelID, Revision: frame.Registry.Revision, NextGeneration: frame.Registry.NextGeneration}, nil
}

func playtestAssertionActual(assertion playtestAssertion, frame map[string]json.RawMessage) (json.RawMessage, error) {
	switch assertion.Kind {
	case "statusMode":
		var status struct {
			Mode string `json:"mode"`
		}
		if err := json.Unmarshal(frame["status"], &status); err != nil {
			return nil, errors.New("게임 상태 프레임이 없습니다.")
		}
		return json.Marshal(status.Mode)
	case "collected":
		var status struct {
			Collected int `json:"collected"`
		}
		if err := json.Unmarshal(frame["status"], &status); err != nil {
			return nil, errors.New("게임 상태 프레임이 없습니다.")
		}
		return json.Marshal(status.Collected)
	case "uiPhase":
		var ui struct {
			Phase string `json:"phase"`
		}
		if err := json.Unmarshal(frame["ui"], &ui); err != nil || ui.Phase == "" {
			return nil, errors.New("게임 UI 프레임이 없습니다.")
		}
		return json.Marshal(ui.Phase)
	case "variable":
		var logic struct {
			Variables map[string]json.RawMessage `json:"variables"`
		}
		if err := json.Unmarshal(frame["logic"], &logic); err != nil {
			return nil, errors.New("행동 변수 프레임이 없습니다.")
		}
		value, ok := logic.Variables[assertion.Target]
		if !ok {
			return nil, errors.New("검사할 변수가 실행 프레임에 없습니다.")
		}
		return value, nil
	case "actorActive", "actorExists":
		var registry struct {
			Actors []struct {
				ID     string `json:"id"`
				Active bool   `json:"active"`
			} `json:"actors"`
		}
		if err := json.Unmarshal(frame["registry"], &registry); err != nil {
			return nil, errors.New("액터 레지스트리 프레임이 없습니다.")
		}
		for _, actor := range registry.Actors {
			if actor.ID == assertion.Target {
				if assertion.Kind == "actorExists" {
					return json.RawMessage("true"), nil
				}
				return json.Marshal(actor.Active)
			}
		}
		return json.RawMessage("false"), nil
	}
	return nil, errors.New("지원하지 않는 검사 종류입니다.")
}

func playtestCheck(assertion playtestAssertion, frame map[string]json.RawMessage) (playtestAssertionResult, error) {
	actual, err := playtestAssertionActual(assertion, frame)
	if err != nil {
		return playtestAssertionResult{}, err
	}
	passed := playtestEqual(actual, assertion.Expected)
	if assertion.Operator == "ne" {
		passed = !passed
	}
	return playtestAssertionResult{Assertion: assertion, Passed: passed, Actual: append(json.RawMessage(nil), actual...)}, nil
}

func playtestRelatedSources(project GameProject, levelID string, assertion playtestAssertion) []playtestSourceLocation {
	view, err := project.view(levelID)
	if err != nil {
		return []playtestSourceLocation{}
	}
	locations := []playtestSourceLocation{}
	var collectActions func([]LogicAction, string, string, string)
	collectActions = func(actions []LogicAction, base, sourceID, sourceName string) {
		for index, action := range actions {
			path := fmt.Sprintf("%s/%d", base, index)
			variableChange := assertion.Kind == "variable" && action.Variable == assertion.Target
			actorChange := (assertion.Kind == "actorActive" || assertion.Kind == "actorExists") && playtestTargetReferencesActor(action.Target, assertion.Target)
			if variableChange || actorChange {
				locations = append(locations, playtestSourceLocation{Path: path, Kind: "action", ID: sourceID, Name: sourceName, ActionType: action.Type})
			}
			collectActions(action.Then, path+"/then", sourceID, sourceName)
			collectActions(action.Else, path+"/else", sourceID, sourceName)
			collectActions(action.Actions, path+"/actions", sourceID, sourceName)
		}
	}
	if view.Logic != nil {
		for _, rule := range view.Logic.Rules {
			collectActions(rule.Actions, "levels/"+levelID+"/scene/logic/rules/"+rule.ID+"/actions", rule.ID, rule.Name)
		}
		for _, function := range view.Logic.Functions {
			collectActions(function.Actions, "levels/"+levelID+"/scene/logic/functions/"+function.ID+"/actions", function.ID, function.Name)
		}
		for _, function := range project.ProjectFunctions {
			collectActions(function.Actions, "projectFunctions/"+function.ID+"/actions", function.ID, function.Name)
		}
	}
	if project.UI != nil {
		for _, screen := range project.UI.Screens {
			if len(screen.Levels) > 0 && !slices.Contains(screen.Levels, levelID) {
				continue
			}
			for _, node := range screen.Nodes {
				if node.OnClick != nil && node.OnClick.Kind == "actions" {
					base := fmt.Sprintf("ui/screens/%s/nodes/%s/onClick/actions", screen.ID, node.ID)
					collectActions(node.OnClick.Actions, base, node.ID, node.Name)
				}
			}
		}
	}
	if assertion.Kind == "actorActive" || assertion.Kind == "actorExists" {
		for _, object := range view.Objects {
			if object.ID == assertion.Target {
				locations = append(locations, playtestSourceLocation{Path: "levels/" + levelID + "/resolved/objects/" + object.ID, Kind: "actor", ID: object.ID, Name: object.Name})
			}
		}
	}
	if assertion.Kind == "statusMode" && view.Rules != nil {
		locations = append(locations, playtestSourceLocation{Path: "levels/" + levelID + "/scene/rules", Kind: "mode", ID: view.Rules.Mode, Name: view.Rules.Mode})
	}
	slices.SortFunc(locations, func(a, b playtestSourceLocation) int { return strings.Compare(a.Path, b.Path) })
	if len(locations) > 32 {
		locations = locations[:32]
	}
	return locations
}

func playtestTargetReferencesActor(raw json.RawMessage, target string) bool {
	if len(bytes.TrimSpace(raw)) == 0 {
		return false
	}
	var value any
	if json.Unmarshal(raw, &value) != nil {
		return false
	}
	switch typed := value.(type) {
	case string:
		return typed == target
	case map[string]any:
		if typed["kind"] == "actor" && typed["actor"] == target {
			return true
		}
		if args, ok := typed["args"].([]any); ok {
			for _, item := range args {
				if playtestTargetReferencesActor(mustJSON(item), target) {
					return true
				}
			}
		}
	}
	return false
}

func addPlaytestRuntimeDiagnostic(report *playtestReport, step int, phase string, err error) {
	if err == nil {
		return
	}
	message := boundedPlaytestError(err.Error())
	report.Diagnostics = append(report.Diagnostics, playtestDiagnostic{Step: step, Phase: phase, Message: message, Related: []playtestSourceLocation{}})
}

func boundedPlaytestError(message string) string {
	if len([]rune(message)) > 1000 {
		message = string([]rune(message)[:1000]) + "…"
	}
	return message
}

func finishPlaytestError(report playtestReport, step int, phase string, err error, project GameProject, levelID string) (playtestReport, error) {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		report.Status = "cancelled"
		report.Error = "요청이 취소되었거나 실행 제한 시간을 초과했습니다."
	} else {
		report.Status = "error"
		report.Error = boundedPlaytestError(err.Error())
	}
	addPlaytestRuntimeDiagnostic(&report, step, phase, err)
	if step > 0 && len(report.Diagnostics) > 0 {
		diagnostic := &report.Diagnostics[len(report.Diagnostics)-1]
		if diagnostic.Step == step && diagnostic.Phase == phase {
			for _, assertion := range report.Plan.Assertions {
				if assertion.Step == step {
					diagnostic.Related = append(diagnostic.Related, playtestRelatedSources(project, levelID, assertion)...)
				}
			}
			slices.SortFunc(diagnostic.Related, func(a, b playtestSourceLocation) int { return strings.Compare(a.Path, b.Path) })
			if len(diagnostic.Related) > 32 {
				diagnostic.Related = diagnostic.Related[:32]
			}
		}
	}
	report.FinishedAt = time.Now().UTC().Format(time.RFC3339Nano)
	return report, err
}

func clonePlaytestPlan(plan playtestPlan) *playtestPlan {
	copy := plan
	copy.Steps = append([]playtestStep(nil), plan.Steps...)
	for i := range copy.Steps {
		copy.Steps[i].Keys = append([]string{}, plan.Steps[i].Keys...)
		if plan.Steps[i].UIAction != nil {
			action := *plan.Steps[i].UIAction
			copy.Steps[i].UIAction = &action
		}
	}
	copy.Assertions = append([]playtestAssertion(nil), plan.Assertions...)
	for i := range copy.Assertions {
		copy.Assertions[i].Expected = append(json.RawMessage(nil), plan.Assertions[i].Expected...)
	}
	return &copy
}

func (a *studio) preparePlaytestProject(request playtestRequest) (GameProject, string, []byte, error) {
	if (request.Project == nil) == (request.Scene == nil) {
		return GameProject{}, "", nil, errors.New("project 또는 scene 하나가 필요합니다.")
	}
	var project GameProject
	if request.Project != nil {
		if request.ProjectFunctions != nil {
			return GameProject{}, "", nil, errors.New("projectFunctions는 scene 입력과 함께 전달하세요.")
		}
		project = *request.Project
	} else {
		project = singleLevel(*request.Scene)
		if request.ProjectFunctions != nil {
			project.ProjectFunctions = cloneFunctions(request.ProjectFunctions)
		}
	}
	if err := project.validate(); err != nil {
		return GameProject{}, "", nil, err
	}
	levelID := request.LevelID
	if levelID == "" {
		levelID = project.ActiveLevelID
	}
	if _, err := project.view(levelID); err != nil {
		return GameProject{}, "", nil, err
	}
	raw, err := json.Marshal(project)
	if err != nil {
		return GameProject{}, "", nil, err
	}
	return project, levelID, raw, nil
}

func (a *studio) runPlaytest(ctx context.Context, project GameProject, levelID string, plan playtestPlan) (playtestReport, error) {
	if err := validatePlaytestPlan(plan, project, levelID); err != nil {
		return playtestReport{}, err
	}
	started := time.Now().UTC()
	report := playtestReport{Version: 2, ID: rand.Text(), Status: "running", Summary: plan.Summary, LevelID: levelID, StartedAt: started.Format(time.RFC3339Nano), Plan: clonePlaytestPlan(plan), Steps: []playtestStepResult{}, Diagnostics: []playtestDiagnostic{}}
	digest := sha256.Sum256(mustJSON(project))
	report.SourceSHA256 = hex.EncodeToString(digest[:])
	compiled, err := project.compileRuntimeLevel(levelID)
	if err != nil {
		return finishPlaytestError(report, 0, "prepare", err, project, levelID)
	}
	sceneRaw, err := json.Marshal(compiled.Scene)
	if err != nil {
		return finishPlaytestError(report, 0, "prepare", err, project, levelID)
	}
	library, err := json.Marshal(nonNilProjectFunctions(compiled.Shared))
	if err != nil {
		return finishPlaytestError(report, 0, "prepare", err, project, levelID)
	}
	var uiStart *enginewire.GameUIStart
	if project.UI != nil {
		uiStart, err = (&desktop{project: project, playLevel: levelID}).runtimeUIStart()
		if err != nil {
			return finishPlaytestError(report, 0, "prepareUI", err, project, levelID)
		}
	}
	var id string
	var stream *enginehost.Stream
	stopRun := func() {
		if stream != nil {
			stream.Close()
			stream = nil
		}
		if id != "" {
			a.hostEngine.Stop(id)
			id = ""
		}
	}
	defer stopRun()
	var packet enginewire.Packet
	var frame map[string]json.RawMessage
	startRun := func(phase string) error {
		stopRun()
		runVisit, err := seedRuntimeVisit(sceneRaw, library, "playtest", levelID, compiled)
		if err != nil {
			return err
		}
		lifecycle := fields{"config": json.RawMessage(runVisit.config), "prototypes": runVisit.prototypes}
		if len(runVisit.behavior) > 0 {
			lifecycle["behavior"] = runVisit.behavior
		}
		contextRaw, err := json.Marshal(lifecycle)
		if err != nil {
			return err
		}
		var startUI *enginewire.GameUIStart
		if uiStart != nil {
			copy := *uiStart
			if phase != "" {
				copy.Phase = phase
			}
			startUI = &copy
		}
		id, err = a.hostEngine.StartLifecycle(runVisit.scene, []enginehost.Collider{}, library, enginehost.LifecycleOptions{Context: contextRaw, AuthoringProjectVersion: project.Version, VisitEpoch: runVisit.epoch, ResourceRevision: 1, UI: startUI})
		if err != nil {
			return err
		}
		stream, err = a.hostEngine.Subscribe(id)
		if err != nil {
			stopRun()
			return err
		}
		packet, frame, err = nextPlaytestFrame(ctx, stream)
		return err
	}
	if err := startRun(""); err != nil {
		return finishPlaytestError(report, 0, "startup", err, project, levelID)
	}
	basePlayTime := playtestFrameTime(frame)
	sequence, jumps, interacts, uiSequence := int64(0), int64(0), int64(0), int64(0)
	for index, step := range plan.Steps {
		if err := ctx.Err(); err != nil {
			return finishPlaytestError(report, index+1, "input", err, project, levelID)
		}
		if step.UIAction != nil {
			uiSequence++
			transition, nextPacket, nextFrame, err := a.activatePlaytestUI(ctx, id, stream, packet, frame, uiSequence, *step.UIAction)
			if err != nil {
				return finishPlaytestError(report, index+1, "uiAction", err, project, levelID)
			}
			if transition != "" {
				phase := ""
				switch transition {
				case "newGame", "restart":
					phase = "playing"
				case "returnToTitle":
					phase = "title"
				default:
					return finishPlaytestError(report, index+1, "uiAction", errors.New("headless 자동 플레이는 레벨 포털 전환을 지원하지 않습니다."), project, levelID)
				}
				if err := startRun(phase); err != nil {
					return finishPlaytestError(report, index+1, "uiTransition", err, project, levelID)
				}
				sequence, jumps, interacts, uiSequence = 0, 0, 0, 0
				basePlayTime = playtestFrameTime(frame)
			} else {
				packet, frame = nextPacket, nextFrame
			}
		}
		sequence++
		if step.Jump {
			jumps++
		}
		if step.Interact {
			interacts++
		}
		keys := append([]string(nil), step.Keys...)
		slices.Sort(keys)
		if err := a.hostEngine.Input(id, enginehost.Input{Seq: sequence, Keys: keys, Jump: jumps, Interact: interacts}); err != nil {
			return finishPlaytestError(report, index+1, "input", err, project, levelID)
		}
		boundary, err := playtestBoundary(packet.Frame)
		if err != nil {
			return finishPlaytestError(report, index+1, "captureBoundary", err, project, levelID)
		}
		ackCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		ack, err := a.hostEngine.Capture(ackCtx, id, enginewire.CapturePurpose, boundary)
		cancel()
		if err != nil || ack.Status != "ok" || ack.ProcessedInputSeq != sequence {
			if err == nil {
				err = errors.New("입력 순서가 엔진에서 확인되지 않았습니다.")
			}
			return finishPlaytestError(report, index+1, "captureBarrier", err, project, levelID)
		}
		target := basePlayTime + step.Seconds
		baselineSeq := packet.Seq
		if playtestFrameUIPhase(frame) == "playing" {
			waitCtx, waitCancel := context.WithTimeout(ctx, time.Duration(step.Seconds*float64(time.Second))+5*time.Second)
			for packet.Seq <= baselineSeq || playtestFrameTime(frame) < target {
				packet, frame, err = nextPlaytestFrame(waitCtx, stream)
				if err != nil {
					break
				}
			}
			waitCancel()
			if err != nil {
				return finishPlaytestError(report, index+1, "simulate", err, project, levelID)
			}
		} else {
			waitCtx, waitCancel := context.WithTimeout(ctx, time.Duration(step.Seconds*float64(time.Second)))
			for waitCtx.Err() == nil {
				packet, frame, err = nextPlaytestFrame(waitCtx, stream)
				if err != nil {
					break
				}
			}
			timedOut := errors.Is(waitCtx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded)
			waitCancel()
			if ctx.Err() != nil {
				return finishPlaytestError(report, index+1, "simulate", ctx.Err(), project, levelID)
			}
			if err != nil && !timedOut {
				return finishPlaytestError(report, index+1, "simulate", err, project, levelID)
			}
			err = nil
		}
		basePlayTime = playtestFrameTime(frame)
		var uiAction *playtestUIAction
		if step.UIAction != nil {
			copy := *step.UIAction
			uiAction = &copy
		}
		result := playtestStepResult{Step: index + 1, Name: step.Name, Keys: append([]string{}, keys...), Jump: step.Jump, Interact: step.Interact, Seconds: step.Seconds, PlayTime: basePlayTime, UIAction: uiAction, Assertions: []playtestAssertionResult{}}
		for _, assertion := range plan.Assertions {
			if assertion.Step == index+1 {
				outcome, checkErr := playtestCheck(assertion, frame)
				if checkErr != nil {
					return finishPlaytestError(report, index+1, "assertion", checkErr, project, levelID)
				}
				result.Assertions = append(result.Assertions, outcome)
				if !outcome.Passed {
					message := fmt.Sprintf("%s 검사 %q가 실패했습니다. 기대값 %s, 실제값 %s", assertion.Kind, assertion.Target, strings.TrimSpace(string(assertion.Expected)), strings.TrimSpace(string(outcome.Actual)))
					copy := outcome
					report.Diagnostics = append(report.Diagnostics, playtestDiagnostic{Step: index + 1, Phase: "assertion", Message: message, Assertion: &copy, Related: playtestRelatedSources(project, levelID, assertion)})
				}
			}
		}
		report.Steps = append(report.Steps, result)
	}
	report.Status = "passed"
	for _, step := range report.Steps {
		for _, assertion := range step.Assertions {
			if !assertion.Passed {
				report.Status = "failed"
			}
		}
	}
	report.FinishedAt = time.Now().UTC().Format(time.RFC3339Nano)
	return report, nil
}

func mustJSON(value any) []byte { raw, _ := json.Marshal(value); return raw }

func nextPlaytestFrame(ctx context.Context, stream *enginehost.Stream) (enginewire.Packet, map[string]json.RawMessage, error) {
	for {
		raw, err := stream.Next(ctx)
		if err != nil {
			return enginewire.Packet{}, nil, err
		}
		packet, err := enginewire.ParsePacket(raw)
		if err != nil {
			return enginewire.Packet{}, nil, err
		}
		if packet.Type == "error" {
			return packet, nil, errors.New(packet.Message)
		}
		if packet.Type != "frame" {
			continue
		}
		var frame map[string]json.RawMessage
		if err := json.Unmarshal(packet.Frame, &frame); err != nil {
			return packet, nil, err
		}
		return packet, frame, nil
	}
}

type playtestUIFrame struct {
	VisitEpoch       string `json:"visitEpoch"`
	ResourceRevision uint64 `json:"resourceRevision"`
	Frame            uint64 `json:"frame"`
	ViewportRevision uint64 `json:"viewportRevision"`
	ProcessedSeq     int64  `json:"processedSeq"`
	Phase            string `json:"phase"`
	Projections      []struct {
		ScreenID string `json:"screenId"`
		Nodes    []struct {
			ID      string     `json:"id"`
			Type    string     `json:"type"`
			Rect    [4]float64 `json:"rect"`
			Clip    [4]float64 `json:"clip"`
			Visible bool       `json:"visible"`
			Enabled bool       `json:"enabled"`
			HitTest string     `json:"hitTest"`
		} `json:"nodes"`
	} `json:"projections"`
}

func playtestUIFrameFor(frame map[string]json.RawMessage) (playtestUIFrame, error) {
	var value playtestUIFrame
	if len(frame["ui"]) == 0 || json.Unmarshal(frame["ui"], &value) != nil || value.VisitEpoch == "" || value.ResourceRevision == 0 || value.Frame == 0 || value.ViewportRevision == 0 {
		return value, errors.New("게임 UI 표시 프레임이 없습니다.")
	}
	return value, nil
}

func playtestFrameUIPhase(frame map[string]json.RawMessage) string {
	if len(frame["ui"]) == 0 {
		return "playing"
	}
	var value struct {
		Phase string `json:"phase"`
	}
	if json.Unmarshal(frame["ui"], &value) != nil {
		return ""
	}
	return value.Phase
}

func playtestActivationPoint(ui playtestUIFrame, action playtestUIAction) (float64, float64, error) {
	for _, projection := range ui.Projections {
		if projection.ScreenID != action.ScreenID {
			continue
		}
		for _, node := range projection.Nodes {
			if node.ID != action.NodeID {
				continue
			}
			if node.Type != "button" || !node.Visible || !node.Enabled || node.HitTest != "auto" {
				return 0, 0, errors.New("계획한 UI 버튼은 현재 표시되거나 활성화되어 있지 않습니다.")
			}
			left := math.Max(node.Rect[0], node.Clip[0])
			top := math.Max(node.Rect[1], node.Clip[1])
			right := math.Min(node.Rect[0]+node.Rect[2], node.Clip[0]+node.Clip[2])
			bottom := math.Min(node.Rect[1]+node.Rect[3], node.Clip[1]+node.Clip[3])
			if right <= left || bottom <= top {
				return 0, 0, errors.New("계획한 UI 버튼이 화면에 표시되지 않습니다.")
			}
			return left + (right-left)/2, top + (bottom-top)/2, nil
		}
	}
	return 0, 0, errors.New("계획한 UI 버튼이 현재 화면에 없습니다.")
}

func nextPlaytestUIAck(ctx context.Context, stream *enginehost.Stream, sequence int64) (json.RawMessage, error) {
	for {
		raw, err := stream.Next(ctx)
		if err != nil {
			return nil, err
		}
		packet, err := enginewire.ParsePacket(raw)
		if err != nil {
			return nil, err
		}
		if packet.Type == "error" {
			return nil, errors.New(packet.Message)
		}
		if packet.Type == "uiAck" {
			var ack struct {
				Seq int64 `json:"seq"`
			}
			if json.Unmarshal(packet.Ack, &ack) == nil && ack.Seq == sequence {
				return packet.Ack, nil
			}
		}
	}
}

func nextPlaytestUIFrame(ctx context.Context, stream *enginehost.Stream, afterFrame uint64, processedSequence int64) (enginewire.Packet, map[string]json.RawMessage, error) {
	for {
		packet, frame, err := nextPlaytestFrame(ctx, stream)
		if err != nil {
			return packet, frame, err
		}
		if len(frame["ui"]) == 0 {
			return packet, frame, errors.New("게임 UI 버튼 응답 뒤 UI 프레임이 없습니다.")
		}
		ui, err := playtestUIFrameFor(frame)
		if err != nil {
			return packet, frame, err
		}
		if ui.Frame > afterFrame && ui.ProcessedSeq >= processedSequence {
			return packet, frame, nil
		}
	}
}

func (a *studio) activatePlaytestUI(ctx context.Context, id string, stream *enginehost.Stream, packet enginewire.Packet, frame map[string]json.RawMessage, sequence int64, action playtestUIAction) (string, enginewire.Packet, map[string]json.RawMessage, error) {
	ui, err := playtestUIFrameFor(frame)
	if err != nil {
		return "", packet, frame, err
	}
	x, y, err := playtestActivationPoint(ui, action)
	if err != nil {
		return "", packet, frame, err
	}
	command, err := json.Marshal(fields{"seq": sequence, "visitEpoch": ui.VisitEpoch, "resourceRevision": ui.ResourceRevision, "frame": ui.Frame, "viewportRevision": ui.ViewportRevision,
		"kind": "activate", "screenId": action.ScreenID, "nodeId": action.NodeID, "x": x, "y": y})
	if err != nil {
		return "", packet, frame, err
	}
	if err := a.hostEngine.UICommand(id, command); err != nil {
		return "", packet, frame, err
	}
	ackRaw, err := nextPlaytestUIAck(ctx, stream, sequence)
	if err != nil {
		return "", packet, frame, err
	}
	var ack struct {
		Status     string          `json:"status"`
		Phase      string          `json:"phase"`
		Reason     string          `json:"reason"`
		Transition json.RawMessage `json:"transition"`
	}
	if json.Unmarshal(ackRaw, &ack) != nil {
		return "", packet, frame, errors.New("게임 UI 버튼 응답을 읽을 수 없습니다.")
	}
	if ack.Status == "transition" {
		var transition struct {
			Intent string `json:"intent"`
		}
		if json.Unmarshal(ack.Transition, &transition) != nil || !slices.Contains([]string{"newGame", "restart", "returnToTitle"}, transition.Intent) {
			return "", packet, frame, errors.New("headless 자동 플레이는 UI 포털 전환을 지원하지 않습니다.")
		}
		return transition.Intent, packet, frame, nil
	}
	if ack.Status != "applied" {
		return "", packet, frame, fmt.Errorf("게임 UI 버튼 동작을 적용하지 못했습니다: %s", ack.Reason)
	}
	returnPacket, returnFrame, err := nextPlaytestUIFrame(ctx, stream, ui.Frame, sequence)
	if err != nil {
		return "", packet, frame, err
	}
	return "", returnPacket, returnFrame, nil
}

func playtestFrameTime(frame map[string]json.RawMessage) float64 {
	var value float64
	_ = json.Unmarshal(frame["playTime"], &value)
	return value
}

func (a *studio) savePlaytestReport(report playtestReport) error {
	if a.dir == "" {
		return errors.New("검사 결과 저장 위치가 없습니다.")
	}
	a.playtestMu.Lock()
	defer a.playtestMu.Unlock()
	directory := filepath.Join(a.dir, "playtests")
	if err := os.MkdirAll(directory, 0700); err != nil {
		return err
	}
	entries, err := os.ReadDir(directory)
	if err != nil {
		return err
	}
	count := 0
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".json") {
			count++
		}
	}
	if count >= playtestReportLimit {
		return errors.New("저장된 자동 플레이 결과가 100개입니다. 결과 파일을 정리한 뒤 다시 실행하세요.")
	}
	raw, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	if len(raw) > playtestMaxReportLen {
		return errors.New("자동 플레이 결과 크기가 한도를 넘었습니다.")
	}
	return writeAtomicFile(filepath.Join(directory, report.ID+".json"), append(raw, '\n'))
}

func (a *studio) playtestRunRoute(w http.ResponseWriter, r *http.Request) {
	var request playtestRequest
	if !readSizedBody(w, r, &request, maxProjectFileBytes) {
		return
	}
	project, levelID, _, err := a.preparePlaytestProject(request)
	if err != nil {
		failure(w, 422, err)
		return
	}
	plan := request.Plan
	var usage *aiUsageSummary
	if plan == nil {
		settings, key, settingsErr := a.settings.forRequest()
		if settingsErr != nil {
			failure(w, 422, settingsErr)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
		defer cancel()
		ctx, usageTracker := withAIUsage(ctx, settings)
		generated, generateErr := a.ai.playtestPlan(ctx, settings, key, request.Prompt, project, levelID)
		if generateErr != nil {
			failureWithUsage(w, 422, generateErr, usageTracker.snapshot())
			return
		}
		usage = usageTracker.snapshot()
		plan = &generated
	}
	if err := validatePlaytestPlan(*plan, project, levelID); err != nil {
		failureWithUsage(w, 422, err, usage)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 75*time.Second)
	defer cancel()
	report, runErr := a.runPlaytest(ctx, project, levelID, *plan)
	report.Usage = usage
	if runErr != nil && report.ID == "" {
		failure(w, 422, runErr)
		return
	}
	if errors.Is(runErr, context.Canceled) || errors.Is(runErr, context.DeadlineExceeded) {
		report.Status = "cancelled"
		report.Error = "요청이 취소되었거나 실행 제한 시간을 초과했습니다."
	}
	if err := a.savePlaytestReport(report); err != nil {
		failure(w, 500, fmt.Errorf("검사 결과를 저장하지 못했습니다: %w", err))
		return
	}
	status := http.StatusOK
	if report.Status == "error" {
		status = http.StatusInternalServerError
	} else if report.Status == "cancelled" {
		status = http.StatusRequestTimeout
	}
	reply(w, status, report)
}
