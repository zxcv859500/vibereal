package studioapp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestAIAnimationGenerationSendsOnlyPromptAndRigSummary(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/responses" || r.Header.Get("Authorization") != "Bearer animation-fixture-key" {
			t.Fatalf("unexpected animation request: method=%s path=%q authorization=%q", r.Method, r.URL.Path, r.Header.Get("Authorization"))
		}
		var body struct {
			Model string `json:"model"`
			Store bool   `json:"store"`
			Input string `json:"input"`
			Text  struct {
				Format struct {
					Name string `json:"name"`
				} `json:"format"`
			} `json:"text"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body.Model != "fixture-animation-model" || body.Store || body.Text.Format.Name != "skeletal_animation" || !strings.Contains(body.Input, "천천히 손을 들어 인사") || !strings.Contains(body.Input, `"name":"hand"`) {
			t.Fatalf("provider request did not contain the bounded animation intent and rig: %+v", body)
		}
		if strings.Contains(body.Input, "vertices") || strings.Contains(body.Input, "skeletalGltf") || strings.Contains(body.Input, "data:application/octet-stream") || strings.Contains(body.Input, "textures") {
			t.Fatalf("provider request included mesh, project, or texture data: %s", body.Input)
		}
		w.Header().Set("Content-Type", "application/json")
		outputText := `{"tracks":[{"node":4,"path":"rotation","times":[0,2],"values":[[0,0,0,1],[0,0.7071068,0,0.7071068]]}]}`
		_ = json.NewEncoder(w).Encode(map[string]any{"output": []any{map[string]any{"content": []any{map[string]string{"type": "output_text", "text": outputText}}}}})
	}))
	defer server.Close()
	parent := 3
	request := aiAnimationGenerationRequest{Prompt: "천천히 손을 들어 인사", Name: "Wave", Duration: 2, Joints: []aiAnimationJoint{{Index: 3, Name: "joint", RestRotation: [4]float64{0, 0, 0, 1}}, {Index: 4, Name: "hand", Parent: &parent, RestRotation: [4]float64{0, 0, 0, 1}}}}
	result, err := newRemote().generateAnimation(context.Background(), Settings{Provider: "openai", Model: "fixture-animation-model", Endpoint: server.URL + "/v1"}, "animation-fixture-key", request)
	if err != nil || result.Name != "Wave" || len(result.Tracks) != 1 || result.Tracks[0].Node != 4 || result.Tracks[0].Path != "rotation" {
		t.Fatalf("generated animation is invalid: result=%+v err=%v", result, err)
	}
	if result.Creator != "OpenAI-compatible provider" || result.CreationTool != "OpenAI Responses API · fixture-animation-model" || result.SourceURL != "" {
		t.Fatalf("provider provenance is missing or inaccurate: %+v", result)
	}
	if result.Tracks[0].Values[1][1] == 0 {
		t.Fatal("the generated quaternion was not preserved")
	}
}

func TestAIAnimationGenerationProvenanceStripsEndpointCredentialsAndQuery(t *testing.T) {
	settings := Settings{Provider: "openai", Endpoint: "https://api.openai.com/v1?token=do-not-store#secret"}
	creator, tool, source := aiAnimationProvenance(settings)
	if creator != "OpenAI" || tool != "OpenAI Responses API" || source != "https://api.openai.com/v1/responses" || strings.Contains(source, "secret") || strings.Contains(source, "token") {
		t.Fatalf("source provenance leaked endpoint credentials or query data: creator=%q tool=%q source=%q", creator, tool, source)
	}
}

func TestAIAnimationGenerationProvenanceOmitsCustomEndpoint(t *testing.T) {
	settings := Settings{Provider: "openai", APIProtocol: "chat_completions", Endpoint: "https://studio.private.example/internal/keys/secret-token/v1"}
	creator, tool, source := aiAnimationProvenance(settings)
	if creator != "OpenAI-compatible provider" || tool != "OpenAI-compatible Chat Completions API" || source != "" {
		t.Fatalf("custom endpoint details should not be persisted in a shareable project: creator=%q tool=%q source=%q", creator, tool, source)
	}
}

func TestAIAnimationGenerationRouteRequiresTrustedProviderAndForwardsOnlyRig(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request map[string]any
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatal(err)
		}
		encoded, _ := json.Marshal(request)
		if strings.Contains(string(encoded), "vertices") || strings.Contains(string(encoded), "skeletalGltf") || strings.Contains(string(encoded), "project") {
			t.Fatalf("route sent project or mesh data to provider: %s", encoded)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"output":[{"content":[{"type":"output_text","text":"{\"tracks\":[{\"node\":4,\"path\":\"translation\",\"times\":[0,2],\"values\":[[0,0,0],[0,0.4,0]]}]}"}]}]}`))
	}))
	defer provider.Close()
	app, err := newStudio("127.0.0.1:8123", t.TempDir(), os.DirFS("../../web"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { app.hostEngine.Close() })
	endpoint := provider.URL + "/v1"
	settings, err := normalizeSettings(Settings{Provider: "openai", Model: "fixture-animation-model", Endpoint: endpoint, TrustedEndpoint: endpoint})
	if err != nil {
		t.Fatal(err)
	}
	app.settings = &preferences{vault: memoryVault{"animation-ref": "fixture-key"}, value: SavedSettings{Settings: settings, SecretRef: "animation-ref"}}
	body := `{"prompt":"wave","name":"Wave","duration":2,"joints":[{"index":3,"name":"joint","parent":null,"restTranslation":[0,0,0],"restRotation":[0,0,0,1]},{"index":4,"name":"hand","parent":3,"restTranslation":[0,0,0],"restRotation":[0,0,0,1]}]}`
	newRequest := func() *http.Request {
		request := httptest.NewRequest(http.MethodPost, "http://"+app.host+"/api/assets/generate-animation", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		request.AddCookie(&http.Cookie{Name: app.cookieName(), Value: app.token})
		return request
	}
	response := httptest.NewRecorder()
	app.routes().ServeHTTP(response, newRequest())
	var result aiAnimationGenerationResult
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &result) != nil || result.Name != "Wave" || len(result.Tracks) != 1 || result.Creator != "OpenAI-compatible provider" || result.SourceURL != "" {
		t.Fatalf("animation route failed: status=%d body=%s result=%+v", response.Code, response.Body.String(), result)
	}
	app.settings = &preferences{vault: memoryVault{"animation-ref": "fixture-key"}, value: SavedSettings{Settings: func() Settings { untrusted := settings; untrusted.TrustedEndpoint = ""; return untrusted }(), SecretRef: "animation-ref"}}
	response = httptest.NewRecorder()
	app.routes().ServeHTTP(response, newRequest())
	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), "키 전송을 허용") {
		t.Fatalf("untrusted endpoint received animation data: status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestAIAnimationGenerationRejectsUnboundedOrMalformedOutput(t *testing.T) {
	remote := newRemote()
	base := aiAnimationGenerationRequest{Prompt: "wave", Name: "Wave", Duration: 2, Joints: []aiAnimationJoint{{Index: 1, Name: "hand", RestRotation: [4]float64{0, 0, 0, 1}}}}
	if _, err := remote.generateAnimation(context.Background(), Settings{Provider: "local"}, "", base); err == nil {
		t.Fatal("local provider was accepted")
	}
	tooLong := base
	tooLong.Prompt = strings.Repeat("x", aiAnimationMaxPromptRunes+1)
	if _, err := remote.generateAnimation(context.Background(), Settings{Provider: "openai"}, "", tooLong); err == nil {
		t.Fatal("overlong prompt was accepted")
	}
	invalidServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"output":[{"content":[{"type":"output_text","text":"{\"tracks\":[{\"node\":99,\"path\":\"translation\",\"times\":[0,2],\"values\":[[0,0,0],[0,1,0]]}]}"}]}]}`))
	}))
	defer invalidServer.Close()
	if _, err := remote.generateAnimation(context.Background(), Settings{Provider: "openai", Model: "fixture", Endpoint: invalidServer.URL}, "key", base); err == nil || !strings.Contains(err.Error(), "track 대상") {
		t.Fatalf("track targeting a node outside the rig was accepted: %v", err)
	}
}
