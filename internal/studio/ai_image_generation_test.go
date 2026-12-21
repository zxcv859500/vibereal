package studioapp

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math"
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

	result, err := newRemote().generateImage(context.Background(), Settings{Provider: "openai", Endpoint: server.URL + "/v1"}, "image-fixture-key", " blue crystal icon ", "")
	if err != nil || result.Model != aiImageGenerationModel || result.Width != 2 || result.Height != 3 || result.PNG != encoded || result.Creator != "OpenAI 호환 이미지 서비스" || result.SourceURL != "" {
		t.Fatalf("generated image result is invalid: result=%+v err=%v", result, err)
	}
}

func TestAIImageGenerationRejectsUnsupportedProviderMalformedPNGAndCanceledRequest(t *testing.T) {
	remote := newRemote()
	if _, err := remote.generateImage(context.Background(), Settings{Provider: "ollama", Endpoint: "http://127.0.0.1:11434"}, "", "tree", ""); err == nil || !strings.Contains(err.Error(), "OpenAI") {
		t.Fatalf("unsupported provider was not clearly rejected: %v", err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"b64_json":"bm90LWEtcG5n"}]}`))
	}))
	defer server.Close()
	if _, err := remote.generateImage(context.Background(), Settings{Provider: "openai", Endpoint: server.URL}, "fixture-key", "tree", ""); err == nil || !strings.Contains(err.Error(), "PNG") {
		t.Fatalf("invalid generated PNG was accepted: %v", err)
	}
	oversized := base64.StdEncoding.EncodeToString(make([]byte, aiImageGenerationMaxPNGBytes+1))
	oversizedServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]string{"b64_json": oversized}}})
	}))
	defer oversizedServer.Close()
	if _, err := remote.generateImage(context.Background(), Settings{Provider: "openai", Endpoint: oversizedServer.URL}, "fixture-key", "tree", ""); err == nil || !strings.Contains(err.Error(), "4 MiB") {
		t.Fatalf("oversized generated PNG was accepted: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := remote.generateImage(ctx, Settings{Provider: "openai", Endpoint: server.URL}, "fixture-key", "tree", ""); err == nil || !strings.Contains(err.Error(), "중단") {
		t.Fatalf("canceled image request was not reported: %v", err)
	}
	if _, err := remote.generateImage(context.Background(), Settings{Provider: "openai", Endpoint: "http://127.0.0.1:1"}, "fixture-key", "tree", "unknown-map"); err == nil || !strings.Contains(err.Error(), "텍스처 종류") {
		t.Fatalf("unknown PBR map type was not rejected before provider access: %v", err)
	}
}

func TestAITextureGenerationAddsMapInstructionsAndMakesEdgesRepeatable(t *testing.T) {
	canvas := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			canvas.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 7), G: uint8(y * 7), B: 180, A: 255})
		}
	}
	var raw bytes.Buffer
	if err := png.Encode(&raw, canvas); err != nil {
		t.Fatal("encode texture PNG:", err)
	}
	encoded := base64.StdEncoding.EncodeToString(raw.Bytes())
	for _, test := range []struct {
		name, mapType, requiredInstruction string
	}{
		{"base color", aiTextureMapBaseColor, "sRGB base color"},
		{"normal", aiTextureMapNormal, "tangent-space normal"},
		{"packed metal roughness", aiTextureMapMetalRoughness, "roughness in the green channel"},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var request map[string]any
				if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
					t.Fatal("decode provider prompt:", err)
				}
				prompt, _ := request["prompt"].(string)
				if !strings.Contains(prompt, "user surface prompt") || !strings.Contains(prompt, test.requiredInstruction) || strings.Contains(prompt, "project files") {
					t.Fatalf("provider prompt did not contain only the requested map instructions: %q", prompt)
				}
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]string{"b64_json": encoded}}})
			}))
			defer server.Close()
			result, err := newRemote().generateImage(context.Background(), Settings{Provider: "openai", Endpoint: server.URL}, "fixture-key", "user surface prompt", test.mapType)
			if err != nil {
				t.Fatal("generate texture:", err)
			}
			decoded, err := base64.StdEncoding.Strict().DecodeString(result.PNG)
			if err != nil {
				t.Fatal("decode processed texture:", err)
			}
			processed, err := png.Decode(bytes.NewReader(decoded))
			if err != nil {
				t.Fatal("decode processed PNG:", err)
			}
			for y := 0; y < processed.Bounds().Dy(); y++ {
				if left, right := color.NRGBAModel.Convert(processed.At(0, y)), color.NRGBAModel.Convert(processed.At(processed.Bounds().Dx()-1, y)); left != right {
					t.Fatalf("horizontal repeat edge differs at row %d: left=%v right=%v", y, left, right)
				}
			}
			for x := 0; x < processed.Bounds().Dx(); x++ {
				if top, bottom := color.NRGBAModel.Convert(processed.At(x, 0)), color.NRGBAModel.Convert(processed.At(x, processed.Bounds().Dy()-1)); top != bottom {
					t.Fatalf("vertical repeat edge differs at column %d: top=%v bottom=%v", x, top, bottom)
				}
			}
			if test.mapType == aiTextureMapNormal {
				for y := 0; y < processed.Bounds().Dy(); y++ {
					for x := 0; x < processed.Bounds().Dx(); x++ {
						pixel := color.NRGBAModel.Convert(processed.At(x, y)).(color.NRGBA)
						nx, ny, nz := float64(pixel.R)/127.5-1, float64(pixel.G)/127.5-1, float64(pixel.B)/127.5-1
						length := math.Sqrt(nx*nx + ny*ny + nz*nz)
						if length < 0.95 || length > 1.05 {
							t.Fatalf("normal vector is not normalized at (%d,%d): %v length=%f", x, y, pixel, length)
						}
					}
				}
				flat := normalizeTextureNormal(color.NRGBA{R: 128, G: 128, B: 128, A: 255})
				if flat.R != 128 || flat.G != 128 || flat.B != 255 {
					t.Fatalf("degenerate normal vector was not made flat: %v", flat)
				}
			}
		})
	}
	if _, ok := aiTextureMapInstruction("unknown"); ok {
		t.Fatal("unknown texture map instruction was accepted")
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
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &result) != nil || result.Model != aiImageGenerationModel || result.Width != 1 || result.Height != 1 || result.SourceURL != "" {
		t.Fatalf("image generation route failed: status=%d body=%s result=%+v", response.Code, response.Body.String(), result)
	}

	app.settings = &preferences{vault: memoryVault{"image-ref": "image-fixture-key"}, value: SavedSettings{Settings: func() Settings { s := settings; s.TrustedEndpoint = ""; return s }(), SecretRef: "image-ref"}}
	response = httptest.NewRecorder()
	app.routes().ServeHTTP(response, newRequest())
	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), "키 전송을 허용") {
		t.Fatalf("untrusted endpoint received an image request: status=%d body=%s", response.Code, response.Body.String())
	}
}
