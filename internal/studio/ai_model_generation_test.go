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

const tetrahedronJSON = `{"vertices":[[1,1,1],[-1,-1,1],[-1,1,-1],[1,-1,-1]],"triangles":[[0,2,1],[0,1,3],[0,3,2],[1,2,3]]}`

func TestAIModelGenerationSendsOnlyPromptAndValidatesClosedMesh(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/responses" || r.Header.Get("Authorization") != "Bearer model-fixture-key" {
			t.Fatalf("unexpected model request: method=%s path=%q authorization=%q", r.Method, r.URL.Path, r.Header.Get("Authorization"))
		}
		var body struct {
			Model        string `json:"model"`
			Store        bool   `json:"store"`
			Input        string `json:"input"`
			Instructions string `json:"instructions"`
			Text         struct {
				Format struct {
					Name string `json:"name"`
				} `json:"format"`
			} `json:"text"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body.Model != "fixture-model" || body.Store || body.Text.Format.Name != "low_poly_mesh" || body.Input != "small blue game crystal" || !strings.Contains(body.Instructions, "닫힌 삼각형 표면") {
			t.Fatalf("provider request did not contain only the requested mesh prompt: %+v", body)
		}
		if strings.Contains(body.Input, "project") || strings.Contains(body.Input, "vertices") || strings.Contains(body.Input, "level") {
			t.Fatalf("provider request included project data: %s", body.Input)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"output": []any{map[string]any{"content": []any{map[string]string{"type": "output_text", "text": tetrahedronJSON}}}}})
	}))
	defer provider.Close()
	result, err := newRemote().generateModel(context.Background(), Settings{Provider: "openai", Model: "fixture-model", Endpoint: provider.URL + "/v1"}, "model-fixture-key", " small blue game crystal ")
	if err != nil || result.Mesh.Name != "AI 생성 메시" || len(result.Mesh.Vertices) != 12 || len(result.Mesh.Indices) != 12 || len(result.Mesh.Normals) != 12 {
		t.Fatalf("generated mesh is invalid: result=%+v err=%v", result, err)
	}
	if result.Creator != "OpenAI-compatible provider" || result.CreationTool != "OpenAI Responses API · fixture-model" || result.SourceURL != "" {
		t.Fatalf("provider provenance is missing or exposes a custom endpoint: %+v", result)
	}
}

func TestAIModelGenerationSupportsChatCompletionsAndOllama(t *testing.T) {
	for _, test := range []struct {
		name, provider, protocol, path string
	}{
		{name: "OpenAI Chat Completions", provider: "openai", protocol: "chat_completions", path: "/v1/chat/completions"},
		{name: "Mistral Chat Completions", provider: "mistral", path: "/v1/chat/completions"},
		{name: "Ollama", provider: "ollama", path: "/api/chat"},
	} {
		t.Run(test.name, func(t *testing.T) {
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.URL.Path != test.path {
					t.Fatalf("unexpected model request path: method=%s path=%q", r.Method, r.URL.Path)
				}
				var body map[string]any
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Fatal(err)
				}
				encoded, _ := json.Marshal(body)
				if !strings.Contains(string(encoded), "small copper golem") || strings.Contains(string(encoded), "projectAsset") {
					t.Fatalf("provider request omitted the prompt or included project data: %s", encoded)
				}
				w.Header().Set("Content-Type", "application/json")
				if test.provider == "ollama" {
					_, _ = w.Write([]byte(`{"message":{"content":` + mustJSONString(t, tetrahedronJSON) + `}}`))
					return
				}
				_, _ = w.Write([]byte(`{"choices":[{"message":{"content":` + mustJSONString(t, tetrahedronJSON) + `}}]}`))
			}))
			defer provider.Close()
			endpoint := provider.URL
			if test.provider != "ollama" {
				endpoint += "/v1"
			}
			result, err := newRemote().generateModel(context.Background(), Settings{Provider: test.provider, APIProtocol: test.protocol, Model: "fixture-model", Endpoint: endpoint}, "fixture-key", "small copper golem")
			if err != nil || len(result.Mesh.Indices) != 12 || result.CreationTool == "" {
				t.Fatalf("%s model generation failed: result=%+v err=%v", test.name, result, err)
			}
		})
	}
}

func TestAIModelGenerationRejectsMalformedProviderJSON(t *testing.T) {
	for _, test := range []struct{ name, content string }{
		{name: "duplicate field", content: `{"vertices":[],"vertices":[],"triangles":[]}`},
		{name: "unknown field", content: `{"vertices":[],"triangles":[],"project":{}}`},
		{name: "trailing value", content: `{"vertices":[],"triangles":[]} {}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"output":[{"content":[{"type":"output_text","text":` + mustJSONString(t, test.content) + `}]}]}`))
			}))
			defer provider.Close()
			_, err := newRemote().generateModel(context.Background(), Settings{Provider: "openai", Model: "fixture", Endpoint: provider.URL + "/v1"}, "key", "a closed low-poly model")
			if err == nil {
				t.Fatal("malformed provider JSON was accepted")
			}
		})
	}
}

func mustJSONString(t *testing.T, value string) string {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(encoded)
}

func TestAIModelGenerationRejectsOpenMalformedAndDisconnectedMeshes(t *testing.T) {
	valid := aiGeneratedMesh{
		Vertices:  [][]float64{{1, 1, 1}, {-1, -1, 1}, {-1, 1, -1}, {1, -1, -1}},
		Triangles: [][]int{{0, 2, 1}, {0, 1, 3}, {0, 3, 2}, {1, 2, 3}},
	}
	if _, err := validateAIGeneratedMesh(valid); err != nil {
		t.Fatalf("closed tetrahedron rejected: %v", err)
	}
	cases := map[string]func(*aiGeneratedMesh){
		"open boundary": func(mesh *aiGeneratedMesh) { mesh.Triangles = mesh.Triangles[:3] },
		"bad index":     func(mesh *aiGeneratedMesh) { mesh.Triangles[0][0] = 20 },
		"zero area":     func(mesh *aiGeneratedMesh) { mesh.Vertices[1] = []float64{1, 1, 1} },
		"non finite":    func(mesh *aiGeneratedMesh) { mesh.Vertices[0][0] = 2 },
		"extra vertex":  func(mesh *aiGeneratedMesh) { mesh.Vertices = append(mesh.Vertices, []float64{0, 0, 0}) },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			mesh := aiGeneratedMesh{Vertices: append([][]float64(nil), valid.Vertices...), Triangles: append([][]int(nil), valid.Triangles...)}
			for i := range mesh.Triangles {
				mesh.Triangles[i] = append([]int(nil), mesh.Triangles[i]...)
			}
			mutate(&mesh)
			if _, err := validateAIGeneratedMesh(mesh); err == nil {
				t.Fatal("invalid AI mesh was accepted")
			}
		})
	}
	separate := aiGeneratedMesh{Vertices: [][]float64{{1, 1, 1}, {-1, -1, 1}, {-1, 1, -1}, {1, -1, -1}, {.6, .2, .2}, {.2, -.2, .2}, {.2, .2, -.2}, {.6, -.2, -.2}}, Triangles: [][]int{{0, 2, 1}, {0, 1, 3}, {0, 3, 2}, {1, 2, 3}, {4, 6, 5}, {4, 5, 7}, {4, 7, 6}, {5, 6, 7}}}
	if _, err := validateAIGeneratedMesh(separate); err == nil {
		t.Fatal("disconnected closed surfaces were accepted")
	}
}

func TestAIModelProvenanceKeepsOnlyOfficialURL(t *testing.T) {
	creator, tool, source := aiModelProvenance(Settings{Provider: "openai", Endpoint: "https://api.openai.com/v1?token=hidden#private"})
	if creator != "OpenAI" || tool != "OpenAI Responses API" || source != "https://api.openai.com/v1/responses" || strings.Contains(source, "hidden") {
		t.Fatalf("official provenance is inaccurate: %q %q %q", creator, tool, source)
	}
	creator, tool, source = aiModelProvenance(Settings{Provider: "openai", APIProtocol: "chat_completions", Endpoint: "https://studio.private.example/internal/key-123/v1"})
	if creator != "OpenAI-compatible provider" || tool != "OpenAI-compatible Chat Completions API" || source != "" {
		t.Fatalf("custom endpoint was exposed: %q %q %q", creator, tool, source)
	}
	creator, tool, source = aiModelProvenance(Settings{Provider: "mistral", Endpoint: "https://api.mistral.ai/v1"})
	if creator != "Mistral" || tool != "Mistral Chat Completions API" || source != "https://api.mistral.ai/v1/chat/completions" {
		t.Fatalf("Mistral provenance is inaccurate: %q %q %q", creator, tool, source)
	}
}

func TestAIModelGenerationRouteRequiresTrustedProviderAndForwardsOnlyPrompt(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"output":[{"content":[{"type":"output_text","text":"` + strings.ReplaceAll(tetrahedronJSON, `"`, `\"`) + `"}]}]}`))
	}))
	defer provider.Close()
	app, err := newStudio("127.0.0.1:8123", t.TempDir(), os.DirFS("../../web"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { app.hostEngine.Close() })
	endpoint := provider.URL + "/v1"
	settings, err := normalizeSettings(Settings{Provider: "openai", Model: "fixture-model", Endpoint: endpoint, TrustedEndpoint: endpoint})
	if err != nil {
		t.Fatal(err)
	}
	app.settings = &preferences{vault: memoryVault{"model-ref": "fixture-key"}, value: SavedSettings{Settings: settings, SecretRef: "model-ref"}}
	request := httptest.NewRequest(http.MethodPost, "http://"+app.host+"/api/assets/generate-model", strings.NewReader(`{"prompt":"a stone idol"}`))
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(&http.Cookie{Name: app.cookieName(), Value: app.token})
	response := httptest.NewRecorder()
	app.routes().ServeHTTP(response, request)
	var result aiModelGenerationResult
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &result) != nil || len(result.Mesh.Indices) != 12 || result.SourceURL != "" {
		t.Fatalf("model route failed: status=%d body=%s result=%+v", response.Code, response.Body.String(), result)
	}
	app.settings = &preferences{vault: memoryVault{"model-ref": "fixture-key"}, value: SavedSettings{Settings: func() Settings { untrusted := settings; untrusted.TrustedEndpoint = ""; return untrusted }(), SecretRef: "model-ref"}}
	response = httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodPost, "http://"+app.host+"/api/assets/generate-model", strings.NewReader(`{"prompt":"a stone idol"}`))
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(&http.Cookie{Name: app.cookieName(), Value: app.token})
	app.routes().ServeHTTP(response, request)
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("untrusted provider endpoint was accepted: status=%d body=%s", response.Code, response.Body.String())
	}
}
