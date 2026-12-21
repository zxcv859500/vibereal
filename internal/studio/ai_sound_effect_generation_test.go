package studioapp

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestAISoundEffectGenerationSendsOnlyDescriptionAndReturnsValidatedWAV(t *testing.T) {
	wav, err := pcm16MonoWAV(make([]byte, 48000), 24000)
	if err != nil {
		t.Fatal(err)
	}
	remote := &remoteAI{client: &http.Client{Transport: expressionTransport(func(r *http.Request) (*http.Response, error) {
		if r.Method != http.MethodPost || r.URL.String() != aiSoundEffectGenerationEndpoint || r.Header.Get("xi-api-key") != "sound-fixture-key" || r.Header.Get("Accept") != "audio/wav" {
			t.Errorf("unexpected sound generation request: method=%s url=%s headers=%v", r.Method, r.URL, r.Header)
		}
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode provider payload: %v", err)
		}
		if len(payload) != 5 || payload["text"] != "열쇠가 돌바닥에 떨어지는 소리" || payload["loop"] != false || payload["duration_seconds"] != 3.5 || payload["model_id"] != aiSoundEffectGenerationModel || payload["prompt_influence"] != 0.3 {
			t.Errorf("provider should receive only the prompt and fixed generation controls: %#v", payload)
		}
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"audio/wav"}}, Body: io.NopCloser(bytes.NewReader(wav)), Request: r}, nil
	})}}
	result, err := remote.generateSoundEffect(context.Background(), "sound-fixture-key", " 열쇠가 돌바닥에 떨어지는 소리 ", 3.5)
	if err != nil {
		t.Fatal(err)
	}
	if result.Model != aiSoundEffectGenerationModel || result.Creator != "ElevenLabs" || result.DurationMS != 1000 || result.SourceURL != aiSoundEffectGenerationEndpoint || !strings.Contains(result.CreationTool, aiSoundEffectGenerationModel) {
		t.Fatalf("generated sound effect provenance is incorrect: %+v", result)
	}
	decoded, err := base64.StdEncoding.Strict().DecodeString(result.AudioWAV)
	if err != nil {
		t.Fatalf("decode generated WAV: %v", err)
	}
	info, err := inspectProjectWAV(decoded)
	if err != nil || info.SampleRate != 24000 || info.Channels != 1 || info.BitsPerSample != 16 || info.DurationMS != 1000 {
		t.Fatalf("generated sound effect is not a valid project WAV: info=%+v err=%v", info, err)
	}
}

func TestAISoundEffectGenerationRejectsInvalidInputAndWAV(t *testing.T) {
	calls := 0
	remote := &remoteAI{client: &http.Client{Transport: expressionTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("not a WAV")), Request: r}, nil
	})}}
	for _, test := range []struct {
		name, description, key string
		duration               float64
	}{
		{name: "empty description", description: " ", key: "key", duration: 5},
		{name: "long description", description: strings.Repeat("가", aiSoundEffectGenerationMaxPromptRunes+1), key: "key", duration: 5},
		{name: "missing key", description: "bell", duration: 5},
		{name: "short duration", description: "bell", key: "key", duration: 0.4},
		{name: "long duration", description: "bell", key: "key", duration: 30.1},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := remote.generateSoundEffect(context.Background(), test.key, test.description, test.duration); err == nil {
				t.Fatal("invalid sound effect request was accepted")
			}
		})
	}
	if calls != 0 {
		t.Fatalf("invalid requests reached provider: %d calls", calls)
	}
	if _, err := remote.generateSoundEffect(context.Background(), "key", "bell", 5); err == nil {
		t.Fatal("provider response that is not a WAV was accepted")
	}
	if calls != 1 {
		t.Fatalf("valid request did not reach provider exactly once: %d calls", calls)
	}
}

func TestAISoundEffectGenerationRouteUsesVaultKeyAndOnlyDescription(t *testing.T) {
	wav, err := pcm16MonoWAV(make([]byte, 48), 24000)
	if err != nil {
		t.Fatal(err)
	}
	var sentText string
	remote := &remoteAI{client: &http.Client{Transport: expressionTransport(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("xi-api-key") != "elevenlabs-fixture-key" {
			t.Errorf("route sent the wrong ElevenLabs credential: %q", r.Header.Get("xi-api-key"))
		}
		var payload struct {
			Text string `json:"text"`
		}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		sentText = payload.Text
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(wav)), Request: r}, nil
	})}}
	app, err := newStudio("127.0.0.1:8123", t.TempDir(), os.DirFS("../../web"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { app.hostEngine.Close(); app.closeJobs() })
	app.settings = &preferences{vault: memoryVault{"sound-ref": "elevenlabs-fixture-key"}, value: SavedSettings{Settings: Settings{Provider: "openai", Endpoint: "https://api.openai.com/v1"}, SecretRefs: map[string]string{"elevenlabs": "sound-ref"}}}
	app.ai = remote
	request := httptest.NewRequest(http.MethodPost, "http://"+app.host+"/api/assets/generate-sound-effect", strings.NewReader(`{"description":"천둥이 멀리 울리는 소리","durationSeconds":5,"project":"project-secret","scene":"scene-secret"}`))
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(&http.Cookie{Name: app.cookieName(), Value: app.token})
	response := httptest.NewRecorder()
	app.routes().ServeHTTP(response, request)
	var result aiSoundEffectGenerationResult
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &result) != nil || result.Model != aiSoundEffectGenerationModel || result.Creator != "ElevenLabs" {
		t.Fatalf("sound effect generation route failed: status=%d body=%s result=%+v", response.Code, response.Body.String(), result)
	}
	if sentText != "천둥이 멀리 울리는 소리" {
		t.Fatalf("project data entered the external provider request: %q", sentText)
	}
}
