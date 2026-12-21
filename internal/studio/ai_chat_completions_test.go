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

func chatCompletionResponse(content string, input, output int) map[string]any {
	return map[string]any{
		"choices": []any{map[string]any{"message": map[string]any{"content": content}}},
		"usage":   map[string]any{"prompt_tokens": input, "completion_tokens": output, "total_tokens": input + output},
	}
}

func assertChatCompletionRequest(t *testing.T, request *http.Request, name string) map[string]any {
	t.Helper()
	if request.Method != http.MethodPost || request.URL.Path != "/v1/chat/completions" || request.Header.Get("Authorization") != "Bearer fixture-key" {
		t.Fatalf("unexpected chat completion request: method=%s path=%q authorization=%q", request.Method, request.URL.Path, request.Header.Get("Authorization"))
	}
	var body map[string]any
	if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
		t.Fatal("decode chat completion request:", err)
	}
	if body["stream"] != false || body["temperature"] != float64(0) || body["model"] != "fixture-model" {
		t.Fatalf("chat completion request is not deterministic and non-streaming: %#v", body)
	}
	format, ok := body["response_format"].(map[string]any)
	if !ok || format["type"] != "json_schema" {
		t.Fatalf("strict JSON schema response format is missing: %#v", body["response_format"])
	}
	definition, ok := format["json_schema"].(map[string]any)
	if !ok || definition["name"] != name || definition["strict"] != true || definition["schema"] == nil {
		t.Fatalf("unexpected strict schema definition: %#v", format)
	}
	return body
}

func TestOpenAIChatCompletionsEndpointUsesStrictSchemaAndReportsUsage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := assertChatCompletionRequest(t, r, "scene_edit")
		messages := body["messages"].([]any)
		if len(messages) != 2 || messages[0].(map[string]any)["role"] != "system" || messages[1].(map[string]any)["role"] != "user" {
			t.Fatalf("system/user context was not preserved: %#v", messages)
		}
		serialized, _ := json.Marshal(body)
		if strings.Contains(string(serialized), "fixture-key") {
			t.Fatal("API key leaked into the prompt payload")
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(chatCompletionResponse(`{"summary":"속도를 변경했습니다.","speed":8}`, 15, 7))
	}))
	defer server.Close()

	plan, err := newRemote().plan(context.Background(), Settings{
		Provider: "openai", APIProtocol: "chat_completions", Model: "fixture-model", Endpoint: server.URL + "/v1",
	}, "fixture-key", PlanRequest{Prompt: "속도를 8로 바꿔 줘", Scene: sample()})
	if err != nil || plan.Scene.Speed != 8 || plan.Usage == nil || plan.Usage.TokenStatus != "reported" || plan.Usage.InputTokens == nil || *plan.Usage.InputTokens != 15 || plan.Usage.OutputTokens == nil || *plan.Usage.OutputTokens != 7 {
		t.Fatalf("chat completion plan or usage failed: plan=%+v err=%v", plan, err)
	}
}

func TestOpenAIChatCompletionsStructuredOutputProbeIsSyntheticAndBounded(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := assertChatCompletionRequest(t, r, "capability_probe")
		if body["max_completion_tokens"] != float64(32) {
			t.Fatalf("capability probe was not bounded: %#v", body)
		}
		messages := body["messages"].([]any)
		if len(messages) != 2 || messages[1].(map[string]any)["content"] != `Return {"ok":true}.` || strings.Contains(strings.ToLower(messages[0].(map[string]any)["content"].(string)), "project") || strings.Contains(strings.ToLower(messages[0].(map[string]any)["content"].(string)), "scene") {
			t.Fatalf("capability probe was not synthetic: %#v", messages)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(chatCompletionResponse(`{"ok":true}`, 5, 3))
	}))
	defer server.Close()

	usage, err := newRemote().probeStructuredOutput(context.Background(), Settings{
		Provider: "openai", APIProtocol: "chat_completions", Model: "fixture-model", Endpoint: server.URL + "/v1",
	}, "fixture-key")
	if err != nil || usage == nil || usage.TokenStatus != "reported" || usage.InputTokens == nil || *usage.InputTokens != 5 || usage.OutputTokens == nil || *usage.OutputTokens != 3 {
		t.Fatalf("chat completion capability probe failed: usage=%+v err=%v", usage, err)
	}
}

func TestOpenAIChatCompletionsRefusalReportsProbeUsage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := assertChatCompletionRequest(t, r, "capability_probe")
		if body["max_completion_tokens"] != float64(32) {
			t.Fatalf("capability probe was not bounded: %#v", body)
		}
		response := chatCompletionResponse("", 11, 4)
		choices := response["choices"].([]any)
		message := choices[0].(map[string]any)["message"].(map[string]any)
		message["refusal"] = "I cannot provide this response."
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(response)
	}))
	defer server.Close()

	a, err := newStudio("127.0.0.1:8123", t.TempDir(), os.DirFS("../../web"))
	if err != nil {
		t.Fatal(err)
	}
	endpoint := server.URL + "/v1"
	vault := memoryVault{"fixture-ref": "fixture-key"}
	settings, err := normalizeSettings(Settings{
		Provider: "openai", APIProtocol: "chat_completions", Model: "fixture-model",
		Endpoint: endpoint, TrustedEndpoint: endpoint,
	})
	if err != nil {
		t.Fatal(err)
	}
	a.settings = &preferences{vault: vault, value: SavedSettings{Settings: settings, SecretRef: "fixture-ref"}}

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
		t.Fatalf("refused probe did not return a structured error: status=%d body=%s", response.Code, response.Body.String())
	}
	if !strings.Contains(result.Error, "요청을 거절했습니다") || result.Usage.TokenStatus != "reported" || result.Usage.InputTokens == nil || *result.Usage.InputTokens != 11 || result.Usage.OutputTokens == nil || *result.Usage.OutputTokens != 4 || result.Usage.TotalTokens == nil || *result.Usage.TotalTokens != 15 {
		t.Fatalf("refused probe omitted reported token usage: %+v", result)
	}
}

func TestOpenAIChatCompletionsSupportsAgentAndPlaytestPlans(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != http.MethodPost || r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer fixture-key" {
			t.Fatalf("unexpected agent/playtest request: method=%s path=%q authorization=%q", r.Method, r.URL.Path, r.Header.Get("Authorization"))
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		definition := body["response_format"].(map[string]any)["json_schema"].(map[string]any)
		var content string
		switch definition["name"] {
		case "agent_plan":
			project := sharedFunctionProject(t)
			content = aiAgentText(t, aiAgentOutline{Summary: "속도를 조정합니다.", Steps: aiAgentSteps(project.ActiveLevelID, "속도를 8로 바꾸기")})
		case "scene_edit":
			content = aiAgentEdit("속도를 변경했습니다.", nil, 8)
		case "playtest_plan":
			content = `{"version":1,"summary":"현재 플레이를 확인합니다.","steps":[{"name":"대기","keys":[],"jump":false,"interact":false,"seconds":0.1}],"assertions":[{"step":1,"kind":"statusMode","expected":"play"}]}`
		default:
			t.Fatalf("unexpected schema name: %v", definition["name"])
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(chatCompletionResponse(content, 9, 4))
	}))
	defer server.Close()
	settings := Settings{Provider: "openai", APIProtocol: "chat_completions", Model: "fixture-model", Endpoint: server.URL + "/v1"}

	project := sharedFunctionProject(t)
	scene := mustProjectView(t, project, project.ActiveLevelID)
	plan, err := newRemote().plan(context.Background(), func() Settings { s := settings; s.AgentMode = true; return s }(), "fixture-key", PlanRequest{
		Prompt: "속도를 8로 바꿔 줘", Scene: scene, Project: &project, ProjectFunctions: project.ProjectFunctions,
	})
	if err != nil || plan.Scene.Speed != 8 || plan.Usage == nil || plan.Usage.Calls != 2 {
		t.Fatalf("chat completion agent plan failed: plan=%+v err=%v", plan, err)
	}

	playProject := singleLevel(sample())
	playtest, err := newRemote().playtestPlan(context.Background(), settings, "fixture-key", "게임이 시작되는지 확인해 줘", playProject, playProject.ActiveLevelID)
	if err != nil || len(playtest.Steps) != 1 || calls != 3 {
		t.Fatalf("chat completion playtest plan failed: plan=%+v calls=%d err=%v", playtest, calls, err)
	}
}

func TestMistralChatCompletionsSupportsConnectionProbeEditAgentAndPlaytest(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer mistral-fixture-key" {
			t.Fatalf("Mistral API key was not sent as bearer auth: %q", r.Header.Get("Authorization"))
		}
		if strings.Contains(r.URL.RawQuery, "key=") {
			t.Fatal("Mistral API key appeared in the URL")
		}
		if r.Method == http.MethodGet {
			if r.URL.Path != "/v1/models/mistral-small-latest" {
				t.Fatalf("unexpected Mistral model lookup: %s", r.URL.Path)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"id":"mistral-small-latest"}`)
			return
		}
		calls++
		if r.Method != http.MethodPost || r.URL.Path != "/v1/chat/completions" {
			t.Fatalf("unexpected Mistral chat endpoint: method=%s path=%s", r.Method, r.URL.Path)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal("decode Mistral request", err)
		}
		if body["model"] != "mistral-small-latest" || body["stream"] != false {
			t.Fatalf("Mistral request model or stream setting is wrong: %#v", body)
		}
		format, ok := body["response_format"].(map[string]any)
		definition, defOK := format["json_schema"].(map[string]any)
		if !ok || !defOK || format["type"] != "json_schema" || definition["strict"] != true || definition["schema"] == nil {
			t.Fatalf("strict JSON Schema was not sent to Mistral: %#v", body["response_format"])
		}
		serialized, _ := json.Marshal(body)
		if strings.Contains(string(serialized), "mistral-fixture-key") {
			t.Fatal("Mistral API key leaked into the request body")
		}
		var content string
		switch definition["name"] {
		case "capability_probe":
			content = `{"ok":true}`
		case "scene_edit":
			content = `{"summary":"속도를 변경했습니다.","speed":8}`
		case "agent_plan":
			project := sharedFunctionProject(t)
			content = aiAgentText(t, aiAgentOutline{Summary: "속도를 조정합니다.", Steps: aiAgentSteps(project.ActiveLevelID, "속도를 8로 바꾸기")})
		case "playtest_plan":
			content = `{"version":1,"summary":"현재 플레이를 확인합니다.","steps":[{"name":"대기","keys":[],"jump":false,"interact":false,"seconds":0.1}],"assertions":[{"step":1,"kind":"statusMode","expected":"play"}]}`
		default:
			t.Fatalf("unexpected Mistral schema name: %#v", definition["name"])
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(chatCompletionResponse(content, 17, 6))
	}))
	defer server.Close()
	settings, err := normalizeSettings(Settings{Provider: "mistral", Endpoint: server.URL + "/v1"})
	if err != nil {
		t.Fatal("normalize Mistral fixture settings", err)
	}
	settings.TrustedEndpoint = settings.Endpoint
	remote := newRemote()
	if err := remote.test(context.Background(), settings, "mistral-fixture-key"); err != nil {
		t.Fatal("Mistral connection test failed", err)
	}
	usage, err := remote.probeStructuredOutput(context.Background(), settings, "mistral-fixture-key")
	if err != nil || usage == nil || usage.Provider != "mistral" || usage.TokenStatus != "reported" || usage.InputTokens == nil || *usage.InputTokens != 17 || usage.OutputTokens == nil || *usage.OutputTokens != 6 {
		t.Fatalf("Mistral synthetic schema probe failed: usage=%+v err=%v", usage, err)
	}

	plan, err := remote.plan(context.Background(), settings, "mistral-fixture-key", PlanRequest{Prompt: "속도를 8로 바꿔 줘", Scene: sample()})
	if err != nil || plan.Scene.Speed != 8 || plan.Usage == nil || plan.Usage.Calls != 1 {
		t.Fatalf("Mistral single edit failed: plan=%+v err=%v", plan, err)
	}
	project := sharedFunctionProject(t)
	agentSettings := settings
	agentSettings.AgentMode = true
	agent, err := remote.plan(context.Background(), agentSettings, "mistral-fixture-key", PlanRequest{
		Prompt: "속도를 8로 바꿔 줘", Scene: mustProjectView(t, project, project.ActiveLevelID), Project: &project, ProjectFunctions: project.ProjectFunctions,
	})
	if err != nil || agent.Scene.Speed != 8 || agent.Usage == nil || agent.Usage.Calls != 2 {
		t.Fatalf("Mistral staged agent failed: plan=%+v err=%v", agent, err)
	}
	playtest, err := remote.playtestPlan(context.Background(), settings, "mistral-fixture-key", "게임이 시작되는지 확인해 줘", singleLevel(sample()), "level-1")
	if err != nil || len(playtest.Steps) != 1 || calls != 5 {
		t.Fatalf("Mistral playtest planning failed: plan=%+v calls=%d err=%v", playtest, calls, err)
	}
}
