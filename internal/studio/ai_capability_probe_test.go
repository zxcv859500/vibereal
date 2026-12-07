package studioapp

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestOpenAIStructuredOutputProbeIsSyntheticAndBounded(t *testing.T) {
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/responses" || r.Header.Get("Authorization") != "Bearer fixture-key" {
			t.Errorf("unexpected probe request: %s %s authorization=%q", r.Method, r.URL.Path, r.Header.Get("Authorization"))
		}
		var request map[string]any
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatal(err)
		}
		if request["model"] != "fixture-model" || request["input"] != "Return {\"ok\":true}." || request["store"] != false || request["max_output_tokens"] != float64(32) {
			t.Fatalf("probe payload was not fixed and bounded: %#v", request)
		}
		if strings.Contains(string(mustJSON(request)), "project") || strings.Contains(string(mustJSON(request)), "scene") {
			t.Fatalf("project/editor content was included in the probe: %#v", request)
		}
		text := request["text"].(map[string]any)
		format := text["format"].(map[string]any)
		if format["type"] != "json_schema" || format["strict"] != true || format["name"] != "capability_probe" {
			t.Fatalf("strict JSON schema probe missing: %#v", format)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"output":[{"content":[{"type":"output_text","text":"{\"ok\":true}"}]}],"usage":{"input_tokens":5,"output_tokens":3,"total_tokens":8}}`)
	}))
	defer fixture.Close()

	usage, err := newRemote().probeStructuredOutput(context.Background(), Settings{Provider: "openai", Model: "fixture-model", Endpoint: fixture.URL}, "fixture-key")
	if err != nil || usage == nil || usage.TokenStatus != "reported" || usage.InputTokens == nil || *usage.InputTokens != 5 || usage.OutputTokens == nil || *usage.OutputTokens != 3 || usage.CostStatus != "not_reported" {
		t.Fatalf("OpenAI capability probe or usage summary failed: usage=%+v err=%v", usage, err)
	}
}

func TestOllamaStructuredOutputProbeIsSyntheticAndBounded(t *testing.T) {
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/chat" || r.Header.Get("Authorization") != "" {
			t.Errorf("unexpected Ollama probe request: %s %s authorization=%q", r.Method, r.URL.Path, r.Header.Get("Authorization"))
		}
		var request map[string]any
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatal(err)
		}
		options := request["options"].(map[string]any)
		if request["model"] != "fixture-model" || request["stream"] != false || options["num_predict"] != float64(16) {
			t.Fatalf("Ollama probe was not bounded: %#v", request)
		}
		if strings.Contains(string(mustJSON(request)), "project") || strings.Contains(string(mustJSON(request)), "scene") {
			t.Fatalf("project/editor content was included in the Ollama probe: %#v", request)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"message":{"role":"assistant","content":"{\"ok\":true}"},"prompt_eval_count":7,"eval_count":2}`)
	}))
	defer fixture.Close()

	usage, err := newRemote().probeStructuredOutput(context.Background(), Settings{Provider: "ollama", Model: "fixture-model", Endpoint: fixture.URL}, "ignored")
	if err != nil || usage == nil || usage.TokenStatus != "reported" || usage.InputTokens == nil || *usage.InputTokens != 7 || usage.OutputTokens == nil || *usage.OutputTokens != 2 {
		t.Fatalf("Ollama capability probe or usage summary failed: usage=%+v err=%v", usage, err)
	}
}

func TestStructuredOutputProbeRejectsMalformedProviderResult(t *testing.T) {
	for _, result := range []string{`{"ok":false}`, `{"ok":true,"extra":1}`, `{"ok":false,"ok":true}`, `{"ok":true,"ok":true}`, `not json`, `{"ok":true} trailing`} {
		t.Run(result, func(t *testing.T) {
			if err := validateStructuredOutputProbe(result); err == nil {
				t.Fatalf("malformed structured probe result accepted: %q", result)
			}
		})
	}
}

func TestCapabilityProbeRouteReportsSuccessfulGenerationAndUsage(t *testing.T) {
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/chat" || r.Header.Get("Authorization") != "" {
			t.Errorf("unexpected route probe request: %s authorization=%q", r.URL.Path, r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"message":{"role":"assistant","content":"{\"ok\":true}"},"prompt_eval_count":5,"eval_count":3}`)
	}))
	defer fixture.Close()
	a, err := newStudio("127.0.0.1:8123", t.TempDir(), os.DirFS("../../web"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.settings.update(SettingsChange{Settings: Settings{Provider: "ollama", Model: "fixture-model", Endpoint: fixture.URL}}); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "http://"+a.host+"/api/test-capabilities", strings.NewReader("{}"))
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(&http.Cookie{Name: a.cookieName(), Value: a.token})
	response := httptest.NewRecorder()
	a.routes().ServeHTTP(response, request)
	var result struct {
		Message     string            `json:"message"`
		Diagnostics map[string]string `json:"diagnostics"`
		Usage       aiUsageSummary    `json:"usage"`
	}
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &result) != nil {
		t.Fatalf("capability probe route failed: status=%d body=%s", response.Code, response.Body.String())
	}
	if result.Diagnostics["generation"] != "verified" || result.Diagnostics["structuredOutput"] != "verified" || result.Diagnostics["tokenUsage"] != "reported" || result.Usage.TotalTokens == nil || *result.Usage.TotalTokens != 8 {
		t.Fatalf("capability probe route did not report result and usage: %+v", result)
	}
	if !strings.Contains(result.Message, "프로젝트 내용은 보내지 않았습니다") || !strings.Contains(result.Message, "요금이 발생할 수 있습니다") {
		t.Fatalf("capability probe did not describe its data and billing boundary: %q", result.Message)
	}
}

func TestCapabilityProbeRouteSkipsLocalProvider(t *testing.T) {
	a, err := newStudio("127.0.0.1:8123", t.TempDir(), os.DirFS("../../web"))
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "http://"+a.host+"/api/test-capabilities", strings.NewReader("{}"))
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(&http.Cookie{Name: a.cookieName(), Value: a.token})
	response := httptest.NewRecorder()
	a.routes().ServeHTTP(response, request)
	var result struct {
		Message     string            `json:"message"`
		Diagnostics map[string]string `json:"diagnostics"`
	}
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &result) != nil {
		t.Fatalf("local capability probe route failed: status=%d body=%s", response.Code, response.Body.String())
	}
	if result.Diagnostics["generation"] != "not_applicable" || result.Diagnostics["structuredOutput"] != "not_applicable" || result.Diagnostics["tokenUsage"] != "not_used" || !strings.Contains(result.Message, "필요하지 않습니다") {
		t.Fatalf("local provider incorrectly entered the remote probe path: %+v", result)
	}
}

func TestCapabilityProbeRouteReturnsUsageWhenStructuredOutputFails(t *testing.T) {
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"message":{"role":"assistant","content":"{\"ok\":false}"},"prompt_eval_count":6,"eval_count":2}`)
	}))
	defer fixture.Close()
	a, err := newStudio("127.0.0.1:8123", t.TempDir(), os.DirFS("../../web"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.settings.update(SettingsChange{Settings: Settings{Provider: "ollama", Model: "fixture-model", Endpoint: fixture.URL}}); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "http://"+a.host+"/api/test-capabilities", strings.NewReader("{}"))
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(&http.Cookie{Name: a.cookieName(), Value: a.token})
	response := httptest.NewRecorder()
	a.routes().ServeHTTP(response, request)
	var result struct {
		Error string         `json:"error"`
		Usage aiUsageSummary `json:"usage"`
	}
	if response.Code != http.StatusUnprocessableEntity || json.Unmarshal(response.Body.Bytes(), &result) != nil {
		t.Fatalf("failed probe route did not return a structured error: status=%d body=%s", response.Code, response.Body.String())
	}
	if !strings.Contains(result.Error, "형식과 일치하지 않습니다") || result.Usage.TokenStatus != "reported" || result.Usage.TotalTokens == nil || *result.Usage.TotalTokens != 8 {
		t.Fatalf("failed probe route omitted error or reported usage: %+v", result)
	}
}
