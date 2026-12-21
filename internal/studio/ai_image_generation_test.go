package studioapp

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func fixtureAIImagePNG(t *testing.T, width, height int) []byte {
	t.Helper()
	canvas := image.NewRGBA(image.Rect(0, 0, width, height))
	canvas.Set(0, 0, color.RGBA{R: 40, G: 120, B: 220, A: 255})
	var raw bytes.Buffer
	if err := png.Encode(&raw, canvas); err != nil {
		t.Fatal("encode fixture PNG:", err)
	}
	return raw.Bytes()
}

func TestAIImageGenerationUsesConfiguredOpenAIEndpointAndReturnsValidatedPNG(t *testing.T) {
	rawPNG := fixtureAIImagePNG(t, 2, 3)
	encoded := base64.StdEncoding.EncodeToString(rawPNG)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/images/generations" || r.Header.Get("Authorization") != "Bearer image-fixture-key" {
			t.Fatalf("unexpected image generation request: method=%s path=%q authorization=%q", r.Method, r.URL.Path, r.Header.Get("Authorization"))
		}
		var request map[string]any
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatal("decode image generation request:", err)
		}
		if request["model"] != aiImageGenerationModel || request["prompt"] != "blue crystal icon" || request["size"] != "1024x1024" || request["quality"] != "medium" || request["output_format"] != "png" || request["n"] != float64(1) {
			t.Fatalf("image generation request changed the configured product contract: %#v", request)
		}
		if strings.Contains(r.URL.RawQuery, "key=") {
			t.Fatal("API key was sent in the image endpoint query")
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]string{"b64_json": encoded}}})
	}))
	defer server.Close()

	result, err := newRemote().generateImage(context.Background(), Settings{Provider: "openai", Endpoint: server.URL + "/v1"}, "image-fixture-key", " blue crystal icon ")
	if err != nil || result.Model != aiImageGenerationModel || result.Width != 2 || result.Height != 3 || result.PNG != encoded || result.Creator != "OpenAI 호환 이미지 서비스" || result.SourceURL != server.URL+"/v1/images/generations" {
		t.Fatalf("generated image result is invalid: result=%+v err=%v", result, err)
	}
}

func TestAIImageGenerationRejectsUnsupportedProviderMalformedPNGAndCanceledRequest(t *testing.T) {
	remote := newRemote()
	if _, err := remote.generateImage(context.Background(), Settings{Provider: "ollama", Endpoint: "http://127.0.0.1:11434"}, "", "tree"); err == nil || !strings.Contains(err.Error(), "OpenAI") {
		t.Fatalf("unsupported provider was not clearly rejected: %v", err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"b64_json":"bm90LWEtcG5n"}]}`))
	}))
	defer server.Close()
	if _, err := remote.generateImage(context.Background(), Settings{Provider: "openai", Endpoint: server.URL}, "fixture-key", "tree"); err == nil || !strings.Contains(err.Error(), "PNG") {
		t.Fatalf("invalid generated PNG was accepted: %v", err)
	}
	oversized := base64.StdEncoding.EncodeToString(make([]byte, aiImageGenerationMaxPNGBytes+1))
	oversizedServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]string{"b64_json": oversized}}})
	}))
	defer oversizedServer.Close()
	if _, err := remote.generateImage(context.Background(), Settings{Provider: "openai", Endpoint: oversizedServer.URL}, "fixture-key", "tree"); err == nil || !strings.Contains(err.Error(), "4 MiB") {
		t.Fatalf("oversized generated PNG was accepted: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := remote.generateImage(ctx, Settings{Provider: "openai", Endpoint: server.URL}, "fixture-key", "tree"); err == nil || !strings.Contains(err.Error(), "중단") {
		t.Fatalf("canceled image request was not reported: %v", err)
	}
}

func TestAIImageGenerationRouteRequiresTrustedOpenAIProfileAndDoesNotSendProject(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if len(body) != 6 || body["prompt"] != "a blue icon" {
			t.Fatalf("server received more than the explicit image prompt: %#v", body)
		}
		encoded := base64.StdEncoding.EncodeToString(fixtureAIImagePNG(t, 1, 1))
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]string{"b64_json": encoded}}})
	}))
	defer server.Close()
	app, err := newStudio("127.0.0.1:8123", t.TempDir(), os.DirFS("../../web"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { app.hostEngine.Close() })
	endpoint := server.URL + "/v1"
	settings, err := normalizeSettings(Settings{Provider: "openai", Model: "fixture-model", Endpoint: endpoint, TrustedEndpoint: endpoint})
	if err != nil {
		t.Fatal(err)
	}
	app.settings = &preferences{vault: memoryVault{"image-ref": "image-fixture-key"}, value: SavedSettings{Settings: settings, SecretRef: "image-ref"}}
	app.ai = newRemote()
	newRequest := func() *http.Request {
		request := httptest.NewRequest(http.MethodPost, "http://"+app.host+"/api/assets/generate-image", strings.NewReader(`{"prompt":"a blue icon"}`))
		request.Header.Set("Content-Type", "application/json")
		request.AddCookie(&http.Cookie{Name: app.cookieName(), Value: app.token})
		return request
	}
	response := httptest.NewRecorder()
	app.routes().ServeHTTP(response, newRequest())
	var result aiImageGenerationResult
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &result) != nil || result.Model != aiImageGenerationModel || result.Width != 1 || result.Height != 1 || result.SourceURL != endpoint+"/images/generations" {
		t.Fatalf("image generation route failed: status=%d body=%s result=%+v", response.Code, response.Body.String(), result)
	}

	app.settings = &preferences{vault: memoryVault{"image-ref": "image-fixture-key"}, value: SavedSettings{Settings: func() Settings { s := settings; s.TrustedEndpoint = ""; return s }(), SecretRef: "image-ref"}}
	response = httptest.NewRecorder()
	app.routes().ServeHTTP(response, newRequest())
	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), "키 전송을 허용") {
		t.Fatalf("untrusted endpoint received an image request: status=%d body=%s", response.Code, response.Body.String())
	}
}
