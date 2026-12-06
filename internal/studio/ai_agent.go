package studioapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"unicode/utf8"
)

const (
	aiAgentMaxSteps        = 4
	aiAgentMaxStepRunes    = 800
	aiAgentMaxSummaryRunes = 120
)

type aiAgentOutline struct {
	Summary string   `json:"summary"`
	Steps   []string `json:"steps"`
}

func aiAgentOutlineSchema() schema {
	return requiredObject(schema{
		"summary": schema{"type": "string", "minLength": 1, "maxLength": 240},
		"steps":   schema{"type": "array", "minItems": 1, "maxItems": aiAgentMaxSteps, "items": schema{"type": "string", "minLength": 1, "maxLength": aiAgentMaxStepRunes}},
	}, "summary", "steps")
}

func (a *remoteAI) agentPlan(ctx context.Context, s Settings, key string, r PlanRequest) (Plan, error) {
	if s.Provider != "openai" && s.Provider != "ollama" {
		return Plan{}, errors.New("제작 에이전트는 OpenAI 또는 Ollama 연결이 필요합니다.")
	}
	if strings.TrimSpace(r.Prompt) == "" || len([]rune(r.Prompt)) > 4000 {
		return Plan{}, errors.New("요청을 1~4,000자로 입력하세요.")
	}
	sceneOnly := r.Project == nil
	if sceneOnly {
		// The browser editor sends one scene. Give it the same staged validation
		// guarantees as a one-level project without inventing other project data.
		project := singleLevel(r.Scene)
		if r.ProjectFunctions != nil {
			project.ProjectFunctions = cloneFunctions(r.ProjectFunctions)
		}
		if err := project.validate(); err != nil {
			return Plan{}, err
		}
		r.Project = &project
		r.ProjectFunctions = project.ProjectFunctions
	}
	if err := r.Project.validate(); err != nil {
		return Plan{}, err
	}
	outline, err := a.planAgentOutline(ctx, s, key, r.Prompt, sceneOnly)
	if err != nil {
		return Plan{}, err
	}
	staged := *r.Project
	original := *r.Project
	summaries := make([]string, 0, len(outline.Steps))
	for i, step := range outline.Steps {
		if err := ctx.Err(); err != nil {
			return Plan{}, agentStepFailure(i, len(outline.Steps), errors.New("요청이 중단되었습니다"))
		}
		currentScene, err := staged.view(staged.ActiveLevelID)
		if err != nil {
			return Plan{}, agentStepFailure(i, len(outline.Steps), err)
		}
		functions := cloneFunctions(staged.ProjectFunctions)
		usage, err := staged.functionUsage()
		if err != nil {
			return Plan{}, agentStepFailure(i, len(outline.Steps), err)
		}
		stepRequest := r
		stepRequest.Prompt = step
		stepRequest.Scene = currentScene
		stepRequest.Project = &staged
		stepRequest.ProjectFunctions = functions
		stepRequest.ProjectFunctionUsage = usage
		stepRequest.Authoring = staged.authoringContext()
		stepRequest.History = append(append([]Turn(nil), r.History...), Turn{Role: "user", Content: r.Prompt}, Turn{Role: "assistant", Content: fmt.Sprintf("계획 요약: %s. 현재 단계 %d/%d: %s", outline.Summary, i+1, len(outline.Steps), step)})
		stepSettings := s
		stepSettings.AgentMode = false
		plan, err := a.planSingle(ctx, stepSettings, key, stepRequest)
		if err != nil && s.Provider == "openai" && ctx.Err() == nil {
			var invalid invalidAIPlanError
			if errors.As(err, &invalid) {
				stepRequest.History = append(stepRequest.History, Turn{Role: "user", Content: "앞선 변경안의 자동 검증 오류: " + invalid.Error() + ". 현재 임시 상태에서 같은 단계만 다시 작성하세요."})
				plan, err = a.planSingle(ctx, stepSettings, key, stepRequest)
			}
		}
		if err != nil {
			return Plan{}, agentStepFailure(i, len(outline.Steps), err)
		}
		if sceneOnly && (plan.ProjectFunctions != nil || plan.GameUIEdits != nil && (plan.GameUIEdits.UIVersion != nil || len(plan.GameUIEdits.Operations) != 0)) {
			return Plan{}, agentStepFailure(i, len(outline.Steps), errors.New("이 편집기는 현재 장면만 저장할 수 있어 공용 함수·게임 UI 편집을 적용할 수 없습니다"))
		}
		// Tool execution is the in-memory candidate application. It performs the
		// same complete project validation used by the final desktop transaction.
		staged, err = staged.projectForPlan(plan)
		if err != nil {
			return Plan{}, agentStepFailure(i, len(outline.Steps), err)
		}
		summary := strings.TrimSpace(plan.Summary)
		if len([]rune(summary)) > aiAgentMaxSummaryRunes {
			summary = string([]rune(summary)[:aiAgentMaxSummaryRunes]) + "…"
		}
		summaries = append(summaries, fmt.Sprintf("%d단계 %s", i+1, summary))
	}

	finalScene, err := staged.view(staged.ActiveLevelID)
	if err != nil {
		return Plan{}, err
	}
	final := Plan{Scene: finalScene, Summary: fmt.Sprintf("제작 에이전트 %d단계 완료 · %s", len(outline.Steps), strings.Join(summaries, " / "))}
	if !reflect.DeepEqual(original.ProjectFunctions, staged.ProjectFunctions) {
		functions := cloneFunctions(staged.ProjectFunctions)
		final.ProjectFunctions = &functions
	}
	if !reflect.DeepEqual(original.UI, staged.UI) {
		final.GameUIEdits, err = aiAgentGameUIDiff(original.UI, staged.UI)
		if err != nil {
			return Plan{}, fmt.Errorf("제작 에이전트의 UI 변경을 하나로 묶지 못했습니다. 원본은 저장되지 않았습니다: %w", err)
		}
	}
	if err := original.validatePlan(final); err != nil {
		return Plan{}, fmt.Errorf("전체 단계 통합 검증에 실패했습니다. 임시 변경은 저장되지 않았습니다: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return Plan{}, agentStepFailure(len(outline.Steps)-1, len(outline.Steps), errors.New("최종 저장 직전에 요청이 중단되었습니다"))
	}
	return final, nil
}

func agentStepFailure(index, total int, err error) error {
	if err == nil {
		err = errors.New("알 수 없는 오류")
	}
	return fmt.Errorf("제작 에이전트 %d/%d단계 실패 · %w. 앞 단계 변경은 임시 후보라 저장되지 않았고 원본 프로젝트를 유지했습니다.", index+1, total, err)
}

func (a *remoteAI) planAgentOutline(ctx context.Context, s Settings, key, prompt string, sceneOnly bool) (aiAgentOutline, error) {
	instruction := "제작자의 요청을 현재 앱에서 지원하는 편집 단계 1~4개로 나누세요. 각 단계는 단일 장면 또는 기존 공용 함수·게임 UI 변경 하나로 작성하고, 앞 단계 결과가 다음 단계의 전제라면 순서대로 배치하세요. 사용자 코드, 파일·네트워크 접근, 명령 실행, 실제 플레이 검사, 배포는 계획하지 마세요. 지원 범위를 넘으면 그 한계를 summary에 적고 무해한 단일 단계로 답하세요. 모든 단계는 현재 요청만 반영하고 한국어 명령으로 작성하세요. JSON의 summary와 steps 외 필드는 쓰지 마세요."
	if sceneOnly {
		instruction += " 이 요청 경로는 현재 장면만 저장할 수 있으므로 공용 함수, 다른 레벨, 게임 UI를 수정하는 단계를 만들지 마세요."
	}
	format := aiAgentOutlineSchema()
	inputText := "제작자 요청:\n" + prompt
	decode := func(raw string) (aiAgentOutline, error) {
		var outline aiAgentOutline
		if err := json.Unmarshal([]byte(raw), &outline); err != nil {
			return aiAgentOutline{}, errors.New("제작 에이전트 계획 형식을 읽지 못했습니다.")
		}
		if err := outline.validate(); err != nil {
			return aiAgentOutline{}, err
		}
		return outline, nil
	}
	readOpenAI := func() (string, error) {
		input := map[string]any{"model": s.Model, "instructions": instruction, "input": inputText, "store": false, "text": schema{"format": schema{"type": "json_schema", "strict": true, "name": "agent_plan", "schema": format}}}
		var raw struct {
			Output []struct {
				Content []struct {
					Type string
					Text string
				}
			}
		}
		if err := a.call(ctx, "POST", s.Endpoint+"/responses", key, input, &raw); err != nil {
			return "", err
		}
		var result strings.Builder
		for _, message := range raw.Output {
			for _, content := range message.Content {
				if content.Type == "output_text" {
					result.WriteString(content.Text)
				}
			}
		}
		return result.String(), nil
	}
	switch s.Provider {
	case "openai":
		result, err := readOpenAI()
		if err != nil {
			return aiAgentOutline{}, err
		}
		return decode(result)
	case "ollama":
		messages := []Turn{{"system", instruction}, {"user", inputText}}
		for attempt := 0; attempt < 2; attempt++ {
			input := map[string]any{"model": s.Model, "messages": messages, "format": format, "stream": false, "options": map[string]any{"temperature": 0, "num_ctx": 8192}}
			var raw struct{ Message Turn }
			if err := a.call(ctx, "POST", s.Endpoint+"/api/chat", "", input, &raw); err != nil {
				return aiAgentOutline{}, err
			}
			outline, err := decode(raw.Message.Content)
			if err == nil || attempt == 1 {
				return outline, err
			}
			messages = append(messages, Turn{"assistant", raw.Message.Content}, Turn{"user", "계획 JSON 오류: " + err.Error() + ". 1~4개 단계가 있는 올바른 JSON만 다시 작성하세요."})
		}
	}
	return aiAgentOutline{}, errors.New("AI 연결을 선택하세요.")
}

func (p aiAgentOutline) validate() error {
	if strings.TrimSpace(p.Summary) == "" || len([]rune(p.Summary)) > 240 || len(p.Steps) < 1 || len(p.Steps) > aiAgentMaxSteps {
		return errors.New("제작 에이전트 계획은 요약과 1~4개 단계가 필요합니다.")
	}
	for i, step := range p.Steps {
		if strings.TrimSpace(step) == "" || !utf8.ValidString(step) || len([]rune(step)) > aiAgentMaxStepRunes {
			return fmt.Errorf("제작 에이전트 %d단계는 1~%d자로 작성해야 합니다.", i+1, aiAgentMaxStepRunes)
		}
	}
	return nil
}

func aiAgentGameUIDiff(before, after *GameUI) (*GameUIEditPatch, error) {
	if reflect.DeepEqual(before, after) {
		return nil, nil
	}
	if after == nil {
		return nil, errors.New("게임 UI 라이브러리 전체 삭제는 지원하지 않습니다.")
	}
	if before != nil && (!reflect.DeepEqual(before.Images, after.Images) ||
		(before.Version != gameUIVersion && before.Version != gameUIActionsVersion) ||
		(after.Version != gameUIVersion && after.Version != gameUIActionsVersion)) {
		return nil, errors.New("이미지 또는 UI 형식 변경은 이 에이전트 도구에서 지원하지 않습니다.")
	}
	patch := &GameUIEditPatch{}
	if before == nil {
		if after.Version < gameUIVersion {
			return nil, errors.New("게임 UI 형식 버전을 확인하세요.")
		}
		patch.Operations = append(patch.Operations, GameUIEdit{Type: "initialize", ReferenceSize: &after.ReferenceSize})
	} else if before.ReferenceSize != after.ReferenceSize {
		patch.Operations = append(patch.Operations, GameUIEdit{Type: "referenceSize", ReferenceSize: &after.ReferenceSize})
	}
	if before != nil && !sameUIScreenOrder(before.Screens, after.Screens) {
		return nil, errors.New("화면 순서 변경은 이 에이전트 도구에서 지원하지 않습니다.")
	}
	beforeByID := map[string]GameUIScreen{}
	if before != nil {
		for _, screen := range before.Screens {
			beforeByID[screen.ID] = screen
		}
	}
	afterIDs := map[string]bool{}
	for _, screen := range after.Screens {
		afterIDs[screen.ID] = true
		old, exists := beforeByID[screen.ID]
		if !exists {
			copy := screen
			patch.Operations = append(patch.Operations, GameUIEdit{Type: "screenCreate", Screen: &copy})
		} else if !reflect.DeepEqual(old, screen) {
			copy := screen
			patch.Operations = append(patch.Operations, GameUIEdit{Type: "screenReplace", Screen: &copy})
		}
	}
	if before != nil {
		for _, screen := range before.Screens {
			if !afterIDs[screen.ID] {
				patch.Operations = append(patch.Operations, GameUIEdit{Type: "screenDelete", ScreenID: screen.ID})
			}
		}
	}
	if len(patch.Operations) == 0 {
		return nil, errors.New("표현할 수 없는 게임 UI 차이가 있습니다.")
	}
	if len(patch.Operations) > gameUIAIMaxOperations {
		return nil, fmt.Errorf("통합 게임 UI 변경이 %d개 작업 한도를 넘었습니다.", gameUIAIMaxOperations)
	}
	if after.Version == gameUIActionsVersion && (before == nil || before.Version != gameUIActionsVersion) {
		version := gameUIActionsVersion
		patch.UIVersion = &version
	}
	return patch, nil
}

func sameUIScreenOrder(before, after []GameUIScreen) bool {
	beforeIDs := make(map[string]bool, len(before))
	for _, screen := range before {
		beforeIDs[screen.ID] = true
	}
	expected := make([]string, 0, len(after))
	for _, screen := range before {
		if containsUIScreen(after, screen.ID) {
			expected = append(expected, screen.ID)
		}
	}
	for _, screen := range after {
		if !beforeIDs[screen.ID] {
			expected = append(expected, screen.ID)
		}
	}
	if len(expected) != len(after) {
		return false
	}
	for i := range after {
		if expected[i] != after[i].ID {
			return false
		}
	}
	return true
}

func containsUIScreen(screens []GameUIScreen, id string) bool {
	for _, screen := range screens {
		if screen.ID == id {
			return true
		}
	}
	return false
}
