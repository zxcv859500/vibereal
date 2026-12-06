package studioapp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
)

const maxAIUsageTokensPerCall = int64(1_000_000_000_000)

type aiUsageSummary struct {
	Provider      string `json:"provider"`
	Model         string `json:"model"`
	Calls         int    `json:"calls"`
	ReportedCalls int    `json:"reportedCalls"`
	TokenStatus   string `json:"tokenStatus"`
	InputTokens   *int64 `json:"inputTokens"`
	OutputTokens  *int64 `json:"outputTokens"`
	TotalTokens   *int64 `json:"totalTokens"`
	CostStatus    string `json:"costStatus"`
}

type aiUsageContextKey struct{}

type aiUsageAccumulator struct {
	mu            sync.Mutex
	provider      string
	model         string
	calls         int
	reportedCalls int
	completeCalls int
	inputTokens   int64
	outputTokens  int64
	totalTokens   int64
	inputSeen     bool
	outputSeen    bool
	totalSeen     bool
}

func withAIUsage(ctx context.Context, settings Settings) (context.Context, *aiUsageAccumulator) {
	if tracker, ok := ctx.Value(aiUsageContextKey{}).(*aiUsageAccumulator); ok && tracker != nil {
		return ctx, tracker
	}
	tracker := &aiUsageAccumulator{provider: settings.Provider, model: settings.Model}
	return context.WithValue(ctx, aiUsageContextKey{}, tracker), tracker
}

func aiUsageFromContext(ctx context.Context) *aiUsageAccumulator {
	tracker, _ := ctx.Value(aiUsageContextKey{}).(*aiUsageAccumulator)
	return tracker
}

func (u *aiUsageAccumulator) record(raw []byte) {
	if u == nil {
		return
	}
	var response struct {
		Usage struct {
			InputTokens      *int64 `json:"input_tokens"`
			OutputTokens     *int64 `json:"output_tokens"`
			TotalTokens      *int64 `json:"total_tokens"`
			PromptTokens     *int64 `json:"prompt_tokens"`
			CompletionTokens *int64 `json:"completion_tokens"`
		} `json:"usage"`
		PromptEvalCount *int64 `json:"prompt_eval_count"`
		EvalCount       *int64 `json:"eval_count"`
	}
	if json.Unmarshal(raw, &response) != nil {
		return
	}
	input := response.Usage.InputTokens
	if input == nil {
		input = response.Usage.PromptTokens
	}
	output := response.Usage.OutputTokens
	if output == nil {
		output = response.Usage.CompletionTokens
	}
	if input == nil {
		input = response.PromptEvalCount
	}
	if output == nil {
		output = response.EvalCount
	}
	valid := func(value *int64) *int64 {
		if value == nil || *value < 0 || *value > maxAIUsageTokensPerCall {
			return nil
		}
		return value
	}
	input, output = valid(input), valid(output)
	total := valid(response.Usage.TotalTokens)
	if total == nil && input != nil && output != nil {
		sum := *input + *output
		if sum <= maxAIUsageTokensPerCall {
			total = &sum
		}
	}

	u.mu.Lock()
	defer u.mu.Unlock()
	u.calls++
	if input != nil || output != nil || total != nil {
		u.reportedCalls++
	}
	if input != nil && output != nil {
		u.completeCalls++
	}
	if input != nil {
		u.inputTokens += *input
		u.inputSeen = true
	}
	if output != nil {
		u.outputTokens += *output
		u.outputSeen = true
	}
	if total != nil {
		u.totalTokens += *total
		u.totalSeen = true
	}
}

func (u *aiUsageAccumulator) snapshot() *aiUsageSummary {
	if u == nil {
		return nil
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.calls == 0 {
		return nil
	}
	status := "unreported"
	if u.reportedCalls > 0 {
		status = "partial"
		if u.completeCalls == u.calls {
			status = "reported"
		}
	}
	summary := &aiUsageSummary{
		Provider: u.provider, Model: u.model, Calls: u.calls, ReportedCalls: u.reportedCalls,
		TokenStatus: status, CostStatus: "not_reported",
	}
	if u.inputSeen {
		value := u.inputTokens
		summary.InputTokens = &value
	}
	if u.outputSeen {
		value := u.outputTokens
		summary.OutputTokens = &value
	}
	if u.totalSeen {
		value := u.totalTokens
		summary.TotalTokens = &value
	}
	return summary
}

func aiUsageSummaryText(usage *aiUsageSummary) string {
	if usage == nil {
		return ""
	}
	labels := []string{}
	if usage.Provider != "" {
		labels = append(labels, usage.Provider)
	}
	if usage.Model != "" {
		labels = append(labels, usage.Model)
	}
	label := ""
	if len(labels) != 0 {
		label = " (" + strings.Join(labels, " · ") + ")"
	}
	line := fmt.Sprintf("AI 사용량%s · %d회 요청", label, usage.Calls)
	if usage.TokenStatus == "reported" || usage.TokenStatus == "partial" {
		tokens := []string{}
		if usage.InputTokens != nil {
			tokens = append(tokens, fmt.Sprintf("입력 %d", *usage.InputTokens))
		}
		if usage.OutputTokens != nil {
			tokens = append(tokens, fmt.Sprintf("출력 %d", *usage.OutputTokens))
		}
		if usage.TotalTokens != nil {
			tokens = append(tokens, fmt.Sprintf("합계 %d", *usage.TotalTokens))
		}
		qualifier := "공급자 보고"
		if usage.TokenStatus == "partial" {
			qualifier = "일부 응답의"
		}
		tokenText := " 수치 없음"
		if len(tokens) != 0 {
			tokenText = " · " + strings.Join(tokens, " / ")
		}
		line += "\n" + qualifier + " 토큰" + tokenText
	} else {
		line += "\n공급자가 토큰 수를 보고하지 않았습니다."
	}
	if usage.CostStatus == "not_reported" {
		line += "\n비용은 공급자 응답에 없어 표시하지 않습니다."
	}
	return line
}
