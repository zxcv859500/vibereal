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
	Name     string   `json:"name"`
	Keys     []string `json:"keys"`
	Jump     bool     `json:"jump"`
	Interact bool     `json:"interact"`
	Seconds  float64  `json:"seconds"`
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

func (s *playtestStep) UnmarshalJSON(raw []byte) error {
	type wire playtestStep
	return decodeRequired(raw, (*wire)(s), "name", "keys", "jump", "interact", "seconds")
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
	PlayTime   float64                   `json:"playTime"`
	Assertions []playtestAssertionResult `json:"assertions"`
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
	Steps        []playtestStepResult `json:"steps"`
	Error        string               `json:"error,omitempty"`
}

func playtestPlanSchema() schema {
	str := schema{"type": "string"}
	boolean := schema{"type": "boolean"}
	step := requiredObject(schema{
		"name": schema{"type": "string", "minLength": 1, "maxLength": 120},
		"keys": schema{"type": "array", "maxItems": 11, "items": schema{"type": "string", "enum": playtestKeys}},
		"jump": boolean, "interact": boolean,
		"seconds": schema{"type": "number", "minimum": 0.1, "maximum": 5},
	}, "name", "keys", "jump", "interact", "seconds")
	value := schema{"anyOf": []schema{{"type": "boolean"}, {"type": "number"}, str}}
	assertions := []schema{
		requiredObject(schema{"step": schema{"type": "integer", "minimum": 1, "maximum": playtestMaxSteps}, "kind": schema{"type": "string", "enum": []string{"variable"}}, "target": str, "operator": schema{"type": "string", "enum": []string{"eq", "ne"}}, "expected": value}, "step", "kind", "target", "operator", "expected"),
		requiredObject(schema{"step": schema{"type": "integer", "minimum": 1, "maximum": playtestMaxSteps}, "kind": schema{"type": "string", "enum": []string{"actorActive", "actorExists"}}, "target": str, "expected": boolean}, "step", "kind", "target", "expected"),
		requiredObject(schema{"step": schema{"type": "integer", "minimum": 1, "maximum": playtestMaxSteps}, "kind": schema{"type": "string", "enum": []string{"statusMode"}}, "expected": schema{"type": "string", "enum": []string{"play", "won", "lost"}}}, "step", "kind", "expected"),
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
	if settings.Provider != "openai" && settings.Provider != "ollama" {
		return playtestPlan{}, errors.New("자동 플레이 계획에는 OpenAI 또는 Ollama 연결이 필요합니다.")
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
	contextValue := fields{"project": project.Name, "levelId": levelID, "level": view.Name, "actors": actors, "variables": variables,
		"allowedKeys": playtestKeys, "limit": fields{"steps": playtestMaxSteps, "seconds": playtestMaxSeconds}}
	contextJSON, err := json.Marshal(contextValue)
	if err != nil || len(contextJSON) > 64<<10 {
		return playtestPlan{}, errors.New("검사 계획 문맥이 허용 크기를 넘었습니다.")
	}
	instructions := "Convert the user's natural-language game condition into a bounded input-only playtest plan. Use only actor and variable IDs from the supplied context. A step holds exactly the listed keys and optional one-shot jump/interact for 0.1 to 5 seconds. Assertions run after their numbered step and may inspect declared variables, actor existence/activity, mode (play/won/lost), or collected count. Never invent IDs, code, commands, file/network access, or project edits. Use JSON matching the schema only."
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
	case "openai":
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
	return playtestPlan{}, errors.New("자동 플레이 검사에는 OpenAI 또는 Ollama 연결이 필요합니다.")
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
	var status struct {
		Mode      string `json:"mode"`
		Collected int    `json:"collected"`
	}
	if err := json.Unmarshal(frame["status"], &status); err != nil {
		return nil, errors.New("게임 상태 프레임이 없습니다.")
	}
	switch assertion.Kind {
	case "statusMode":
		return json.Marshal(status.Mode)
	case "collected":
		return json.Marshal(status.Collected)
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
	if project.UI != nil {
		return GameProject{}, "", nil, errors.New("현재 headless 자동 플레이는 게임 UI가 없는 프로젝트를 지원합니다.")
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
	compiled, err := project.compileRuntimeLevel(levelID)
	if err != nil {
		return playtestReport{}, err
	}
	sceneRaw, err := json.Marshal(compiled.Scene)
	if err != nil {
		return playtestReport{}, err
	}
	library, err := json.Marshal(nonNilProjectFunctions(compiled.Shared))
	if err != nil {
		return playtestReport{}, err
	}
	visit, err := seedRuntimeVisit(sceneRaw, library, "playtest", levelID, compiled)
	if err != nil {
		return playtestReport{}, err
	}
	lifecycle := fields{"config": json.RawMessage(visit.config), "prototypes": visit.prototypes}
	if len(visit.behavior) > 0 {
		lifecycle["behavior"] = visit.behavior
	}
	contextRaw, err := json.Marshal(lifecycle)
	if err != nil {
		return playtestReport{}, err
	}
	id, err := a.hostEngine.StartLifecycle(visit.scene, []enginehost.Collider{}, library, enginehost.LifecycleOptions{Context: contextRaw, VisitEpoch: visit.epoch, ResourceRevision: 1})
	if err != nil {
		return playtestReport{}, err
	}
	defer a.hostEngine.Stop(id)
	stream, err := a.hostEngine.Subscribe(id)
	if err != nil {
		return playtestReport{}, err
	}
	defer stream.Close()
	started := time.Now().UTC()
	report := playtestReport{Version: 1, ID: rand.Text(), Status: "running", Summary: plan.Summary, LevelID: levelID, StartedAt: started.Format(time.RFC3339Nano), Steps: []playtestStepResult{}}
	digest := sha256.Sum256(mustJSON(project))
	report.SourceSHA256 = hex.EncodeToString(digest[:])
	packet, frame, err := nextPlaytestFrame(ctx, stream)
	if err != nil {
		report.Status, report.Error = "error", err.Error()
		report.FinishedAt = time.Now().UTC().Format(time.RFC3339Nano)
		return report, err
	}
	basePlayTime := playtestFrameTime(frame)
	sequence, jumps, interacts := int64(0), int64(0), int64(0)
	for index, step := range plan.Steps {
		if err := ctx.Err(); err != nil {
			report.Status, report.Error = "cancelled", "요청이 취소되었습니다."
			report.FinishedAt = time.Now().UTC().Format(time.RFC3339Nano)
			return report, err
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
			report.Status, report.Error = "error", err.Error()
			report.FinishedAt = time.Now().UTC().Format(time.RFC3339Nano)
			return report, err
		}
		boundary, err := playtestBoundary(packet.Frame)
		if err != nil {
			report.Status, report.Error = "error", err.Error()
			report.FinishedAt = time.Now().UTC().Format(time.RFC3339Nano)
			return report, err
		}
		ackCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		ack, err := a.hostEngine.Capture(ackCtx, id, enginewire.CapturePurpose, boundary)
		cancel()
		if err != nil || ack.Status != "ok" || ack.ProcessedInputSeq != sequence {
			if err == nil {
				err = errors.New("입력 순서가 엔진에서 확인되지 않았습니다.")
			}
			report.Status, report.Error = "error", err.Error()
			report.FinishedAt = time.Now().UTC().Format(time.RFC3339Nano)
			return report, err
		}
		target := basePlayTime + step.Seconds
		baselineSeq := packet.Seq
		waitCtx, waitCancel := context.WithTimeout(ctx, time.Duration(step.Seconds*float64(time.Second))+5*time.Second)
		for packet.Seq <= baselineSeq || playtestFrameTime(frame) < target {
			packet, frame, err = nextPlaytestFrame(waitCtx, stream)
			if err != nil {
				break
			}
		}
		waitCancel()
		if err != nil {
			report.Status, report.Error = "error", err.Error()
			report.FinishedAt = time.Now().UTC().Format(time.RFC3339Nano)
			return report, err
		}
		basePlayTime = playtestFrameTime(frame)
		result := playtestStepResult{Step: index + 1, Name: step.Name, PlayTime: basePlayTime, Assertions: []playtestAssertionResult{}}
		for _, assertion := range plan.Assertions {
			if assertion.Step == index+1 {
				outcome, checkErr := playtestCheck(assertion, frame)
				if checkErr != nil {
					report.Status, report.Error = "error", checkErr.Error()
					report.FinishedAt = time.Now().UTC().Format(time.RFC3339Nano)
					return report, checkErr
				}
				result.Assertions = append(result.Assertions, outcome)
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
	if plan == nil {
		settings, key, settingsErr := a.settings.forRequest()
		if settingsErr != nil {
			failure(w, 422, settingsErr)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
		defer cancel()
		generated, generateErr := a.ai.playtestPlan(ctx, settings, key, request.Prompt, project, levelID)
		if generateErr != nil {
			failure(w, 422, generateErr)
			return
		}
		plan = &generated
	}
	if err := validatePlaytestPlan(*plan, project, levelID); err != nil {
		failure(w, 422, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 75*time.Second)
	defer cancel()
	report, runErr := a.runPlaytest(ctx, project, levelID, *plan)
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
