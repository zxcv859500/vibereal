package studioapp

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func aiUsageResponse(t *testing.T, provider, text string, input, output int64) *http.Response {
	t.Helper()
	var body map[string]any
	if provider == "openai" {
		body = map[string]any{"output": []any{map[string]any{"content": []any{map[string]any{"type": "output_text", "text": text}}}},
			"usage": map[string]any{"input_tokens": input, "output_tokens": output, "total_tokens": input + output}}
	} else {
		body = map[string]any{"message": map[string]any{"role": "assistant", "content": text}, "prompt_eval_count": input, "eval_count": output}
	}
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(raw))}
}

func TestAIUsageAccumulatorReportsProviderMetricsWithoutInventingCost(t *testing.T) {
	t.Run("OpenAI responses and chat completion fields", func(t *testing.T) {
		tracker := &aiUsageAccumulator{provider: "openai", model: "gpt-fixture"}
		tracker.record([]byte(`{"usage":{"input_tokens":12,"output_tokens":5,"total_tokens":17}}`))
		tracker.record([]byte(`{"usage":{"prompt_tokens":7,"completion_tokens":3,"total_tokens":10}}`))
		got := tracker.snapshot()
		if got == nil || got.TokenStatus != "reported" || got.Calls != 2 || got.ReportedCalls != 2 || got.InputTokens == nil || *got.InputTokens != 19 || got.OutputTokens == nil || *got.OutputTokens != 8 || got.TotalTokens == nil || *got.TotalTokens != 27 || got.CostStatus != "not_reported" {
			t.Fatalf("unexpected OpenAI usage summary: %+v", got)
		}
	})
	t.Run("Ollama counters", func(t *testing.T) {
		tracker := &aiUsageAccumulator{provider: "ollama", model: "local-fixture"}
		tracker.record([]byte(`{"prompt_eval_count":21,"eval_count":9}`))
		got := tracker.snapshot()
		if got == nil || got.TokenStatus != "reported" || got.InputTokens == nil || *got.InputTokens != 21 || got.OutputTokens == nil || *got.OutputTokens != 9 || got.TotalTokens == nil || *got.TotalTokens != 30 {
			t.Fatalf("unexpected Ollama usage summary: %+v", got)
		}
	})
	t.Run("partial and unreported calls", func(t *testing.T) {
		tracker := &aiUsageAccumulator{provider: "openai", model: "fixture"}
		tracker.record([]byte(`{"usage":{"input_tokens":4,"output_tokens":2}}`))
		tracker.record([]byte(`{"output":[]}`))
		got := tracker.snapshot()
		if got == nil || got.TokenStatus != "partial" || got.Calls != 2 || got.ReportedCalls != 1 || got.InputTokens == nil || *got.InputTokens != 4 || got.OutputTokens == nil || *got.OutputTokens != 2 {
			t.Fatalf("partial usage was misreported: %+v", got)
		}
		tracker = &aiUsageAccumulator{provider: "ollama", model: "fixture"}
		tracker.record([]byte(`{"message":{"content":"ok"}}`))
		got = tracker.snapshot()
		if got == nil || got.TokenStatus != "unreported" || got.InputTokens != nil || got.OutputTokens != nil || got.TotalTokens != nil || got.CostStatus != "not_reported" {
			t.Fatalf("missing usage was converted to zero or cost: %+v", got)
		}
		tracker = &aiUsageAccumulator{provider: "openai", model: "fixture"}
		tracker.record([]byte(`{"usage":{"input_tokens":-1,"output_tokens":1000000000001}}`))
		got = tracker.snapshot()
		if got == nil || got.TokenStatus != "unreported" || got.InputTokens != nil || got.OutputTokens != nil {
			t.Fatalf("invalid provider counters were trusted: %+v", got)
		}
	})
}

func TestRemoteAICallCollectsUsageFromResponseBody(t *testing.T) {
	remote := &remoteAI{client: &http.Client{Transport: expressionTransport(func(*http.Request) (*http.Response, error) {
		return aiUsageResponse(t, "ollama", `{"summary":"ok"}`, 13, 4), nil
	})}}
	settings := Settings{Provider: "ollama", Model: "fixture"}
	ctx, tracker := withAIUsage(context.Background(), settings)
	var response struct {
		Message Turn `json:"message"`
	}
	if err := remote.call(ctx, http.MethodPost, "http://fixture/api/chat", "", map[string]any{}, &response); err != nil {
		t.Fatal(err)
	}
	usage := tracker.snapshot()
	if response.Message.Content != `{"summary":"ok"}` || usage == nil || usage.TokenStatus != "reported" || usage.InputTokens == nil || *usage.InputTokens != 13 || usage.OutputTokens == nil || *usage.OutputTokens != 4 {
		t.Fatalf("response usage was not captured: response=%+v usage=%+v", response, usage)
	}
}

func TestRemoteAIPlanRetainsUsageWhenModelOutputIsRejected(t *testing.T) {
	remote := &remoteAI{client: &http.Client{Transport: expressionTransport(func(*http.Request) (*http.Response, error) {
		return aiUsageResponse(t, "openai", `{"summary":"잘못된 변경","speed":999}`, 18, 5), nil
	})}}
	plan, err := remote.plan(context.Background(), Settings{Provider: "openai", Model: "fixture", Endpoint: "https://fixture.invalid"}, "fixture-key", PlanRequest{Prompt: "속도를 바꿔 줘", Scene: sample()})
	if err == nil || plan.Usage == nil || plan.Usage.TokenStatus != "reported" || plan.Usage.InputTokens == nil || *plan.Usage.InputTokens != 18 || plan.Usage.OutputTokens == nil || *plan.Usage.OutputTokens != 5 {
		t.Fatalf("rejected model output discarded provider usage: plan=%+v err=%v", plan, err)
	}
}

func TestPlanRouteReturnsUsageWhenModelOutputIsRejected(t *testing.T) {
	app, err := newStudio("127.0.0.1:8123", t.TempDir(), os.DirFS("../../web"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { app.hostEngine.Close() })
	app.settings = &preferences{vault: memoryVault{"fixture-ref": "fixture-key"}, value: SavedSettings{Settings: Settings{Provider: "openai", Model: "fixture", Endpoint: "https://fixture.invalid", TrustedEndpoint: "https://fixture.invalid"}, SecretRef: "fixture-ref"}}
	app.ai = &remoteAI{client: &http.Client{Transport: expressionTransport(func(*http.Request) (*http.Response, error) {
		return aiUsageResponse(t, "openai", `{"summary":"잘못된 변경","speed":999}`, 22, 4), nil
	})}}
	body, err := json.Marshal(PlanRequest{Prompt: "속도를 바꿔 줘", Scene: sample()})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8123/api/plan", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(&http.Cookie{Name: app.cookieName(), Value: app.token})
	response := httptest.NewRecorder()
	app.routes().ServeHTTP(response, request)
	var result struct {
		Error string          `json:"error"`
		Usage *aiUsageSummary `json:"usage"`
	}
	if response.Code != http.StatusUnprocessableEntity || json.Unmarshal(response.Body.Bytes(), &result) != nil || result.Error == "" || result.Usage == nil || result.Usage.TokenStatus != "reported" || result.Usage.InputTokens == nil || *result.Usage.InputTokens != 22 || result.Usage.OutputTokens == nil || *result.Usage.OutputTokens != 4 {
		t.Fatalf("plan API error dropped provider usage: status=%d result=%+v body=%s", response.Code, result, response.Body.String())
	}
}
