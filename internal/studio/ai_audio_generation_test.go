package studioapp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/coder/websocket"
)

func TestAIAudioGenerationUsesRealtimeAndReturnsValidatedWAV(t *testing.T) {
	pcm := make([]byte, 48) // 1 ms of mono PCM16 at 24 kHz.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/realtime" || r.URL.Query().Get("model") != aiAudioGenerationModel || r.Header.Get("Authorization") != "Bearer audio-fixture-key" {
			t.Errorf("unexpected Realtime handshake: path=%q query=%q authorization=%q", r.URL.Path, r.URL.RawQuery, r.Header.Get("Authorization"))
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Errorf("accept Realtime connection: %v", err)
			return
		}
		defer conn.Close(websocket.StatusNormalClosure, "fixture complete")
		write := func(event any) bool {
			t.Helper()
			data, err := json.Marshal(event)
			if err != nil {
				t.Errorf("marshal fixture event: %v", err)
				return false
			}
			if err := conn.Write(r.Context(), websocket.MessageText, data); err != nil {
				t.Errorf("write fixture event: %v", err)
				return false
			}
			return true
		}
		read := func() map[string]any {
			t.Helper()
			_, raw, err := conn.Read(r.Context())
			if err != nil {
				t.Errorf("read Realtime event: %v", err)
				return nil
			}
			var event map[string]any
			if err := json.Unmarshal(raw, &event); err != nil {
				t.Errorf("decode Realtime event: %v", err)
				return nil
			}
			return event
		}
		if !write(map[string]string{"type": "session.created"}) {
			return
		}
		update := read()
		if update["type"] != "session.update" {
			t.Errorf("first client event = %#v, want session.update", update)
			return
		}
		session, _ := update["session"].(map[string]any)
		audio, _ := session["audio"].(map[string]any)
		output, _ := audio["output"].(map[string]any)
		modalities, _ := session["output_modalities"].([]any)
		if session["model"] != aiAudioGenerationModel || session["type"] != "realtime" || output["voice"] != "coral" || len(modalities) != 1 || modalities[0] != "audio" {
			t.Errorf("unexpected audio session configuration: %#v", session)
		}
		if !write(map[string]string{"type": "session.updated"}) {
			return
		}
		item := read()
		if item["type"] != "conversation.item.create" {
			t.Errorf("second client event = %#v, want conversation.item.create", item)
			return
		}
		encodedItem, _ := json.Marshal(item)
		if !strings.Contains(string(encodedItem), "안녕하세요") {
			t.Errorf("user narration text missing from Realtime item: %s", encodedItem)
		}
		if response := read(); response["type"] != "response.create" {
			t.Errorf("third client event = %#v, want response.create", response)
			return
		}
		if !write(map[string]string{"type": "response.output_audio.delta", "delta": base64.StdEncoding.EncodeToString(pcm)}) {
			return
		}
		_ = write(map[string]any{"type": "response.done", "response": map[string]string{"status": "completed"}})
	}))
	defer server.Close()

	remote := newRemote()
	requestedURL := ""
	remote.realtimeDial = func(ctx context.Context, endpoint string, header http.Header) (*websocket.Conn, *http.Response, error) {
		requestedURL = endpoint
		if header.Get("Authorization") != "Bearer audio-fixture-key" {
			t.Fatalf("Realtime authorization header missing: %v", header)
		}
		return websocket.Dial(ctx, "ws"+strings.TrimPrefix(server.URL, "http")+"/v1/realtime?model="+aiAudioGenerationModel, &websocket.DialOptions{HTTPHeader: header})
	}
	result, err := remote.generateSpeech(context.Background(), Settings{Provider: "openai", Endpoint: "https://api.openai.com/v1"}, "audio-fixture-key", " 안녕하세요 ", "coral")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(requestedURL, "wss://api.openai.com/v1/realtime?") || result.Model != aiAudioGenerationModel || result.Voice != "coral" || result.Creator != "OpenAI" || result.DurationMS != 1 || result.SourceURL != "https://api.openai.com/v1/realtime?model="+aiAudioGenerationModel {
		t.Fatalf("generated audio provenance is incorrect: endpoint=%q result=%+v", requestedURL, result)
	}
	wav, err := base64.StdEncoding.Strict().DecodeString(result.AudioWAV)
	if err != nil {
		t.Fatalf("decode generated WAV: %v", err)
	}
	info, err := inspectProjectWAV(wav)
	if err != nil || info.SampleRate != aiAudioGenerationSampleRate || info.Channels != 1 || info.BitsPerSample != 16 || info.DurationMS != 1 {
		t.Fatalf("generated WAV is not a valid project asset: info=%+v err=%v", info, err)
	}
}

func TestAIAudioGenerationRejectsUnsupportedInputBeforeDial(t *testing.T) {
	remote := newRemote()
	dialed := false
	remote.realtimeDial = func(context.Context, string, http.Header) (*websocket.Conn, *http.Response, error) {
		dialed = true
		return nil, nil, nil
	}
	settings := Settings{Provider: "openai", Endpoint: "https://api.openai.com/v1"}
	for _, test := range []struct {
		name, text, voice, key string
		settings               Settings
	}{
		{name: "empty script", text: " ", voice: "alloy", key: "key", settings: settings},
		{name: "long script", text: strings.Repeat("가", aiAudioGenerationMaxTextRunes+1), voice: "alloy", key: "key", settings: settings},
		{name: "unsupported voice", text: "hello", voice: "not-a-voice", key: "key", settings: settings},
		{name: "missing key", text: "hello", voice: "alloy", settings: settings},
		{name: "non official endpoint", text: "hello", voice: "alloy", key: "key", settings: Settings{Provider: "openai", Endpoint: "https://example.org/v1"}},
		{name: "non OpenAI provider", text: "hello", voice: "alloy", key: "key", settings: Settings{Provider: "mistral", Endpoint: "https://api.mistral.ai/v1"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := remote.generateSpeech(context.Background(), test.settings, test.key, test.text, test.voice); err == nil {
				t.Fatal("invalid generation request was accepted")
			}
		})
	}
	if dialed {
		t.Fatal("invalid inputs reached the external provider")
	}
}

func TestAIAudioGenerationRejectsMalformedOrIncompleteRealtimeAudio(t *testing.T) {
	for _, test := range []struct {
		name  string
		event map[string]any
	}{
		{name: "malformed base64", event: map[string]any{"type": "response.output_audio.delta", "delta": "not base64!"}},
		{name: "odd PCM16 byte count", event: map[string]any{"type": "response.output_audio.delta", "delta": base64.StdEncoding.EncodeToString([]byte{1})}},
		{name: "incomplete response", event: map[string]any{"type": "response.done", "response": map[string]string{"status": "failed"}}},
		{name: "provider error", event: map[string]any{"type": "error", "error": map[string]string{"message": "request rejected"}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				conn, err := websocket.Accept(w, r, nil)
				if err != nil {
					t.Errorf("accept Realtime connection: %v", err)
					return
				}
				defer conn.Close(websocket.StatusNormalClosure, "fixture complete")
				write := func(value any) {
					data, _ := json.Marshal(value)
					_ = conn.Write(r.Context(), websocket.MessageText, data)
				}
				read := func() {
					_, _, err := conn.Read(r.Context())
					if err != nil {
						t.Errorf("read Realtime request: %v", err)
					}
				}
				write(map[string]string{"type": "session.created"})
				read()
				write(map[string]string{"type": "session.updated"})
				read()
				read()
				write(test.event)
			}))
			defer server.Close()
			remote := newRemote()
			remote.realtimeDial = func(ctx context.Context, _ string, header http.Header) (*websocket.Conn, *http.Response, error) {
				return websocket.Dial(ctx, "ws"+strings.TrimPrefix(server.URL, "http")+"/v1/realtime?model="+aiAudioGenerationModel, &websocket.DialOptions{HTTPHeader: header})
			}
			if _, err := remote.generateSpeech(context.Background(), Settings{Provider: "openai", Endpoint: "https://api.openai.com/v1"}, "fixture-key", "hello", "alloy"); err == nil {
				t.Fatal("invalid Realtime output was accepted")
			}
		})
	}
}

func TestAIAudioGenerationRouteSendsOnlyExplicitScriptAndVoice(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Errorf("accept Realtime connection: %v", err)
			return
		}
		defer conn.Close(websocket.StatusNormalClosure, "fixture complete")
		write := func(value any) {
			data, _ := json.Marshal(value)
			_ = conn.Write(r.Context(), websocket.MessageText, data)
		}
		read := func() map[string]any {
			_, raw, err := conn.Read(r.Context())
			if err != nil {
				t.Errorf("read Realtime request: %v", err)
				return nil
			}
			var value map[string]any
			_ = json.Unmarshal(raw, &value)
			return value
		}
		write(map[string]string{"type": "session.created"})
		_ = read()
		write(map[string]string{"type": "session.updated"})
		item := read()
		encoded, _ := json.Marshal(item)
		if strings.Contains(string(encoded), "project-secret") || strings.Contains(string(encoded), "scene-secret") {
			t.Errorf("project content leaked into narration text: %s", encoded)
		}
		_ = read()
		write(map[string]string{"type": "response.output_audio.delta", "delta": base64.StdEncoding.EncodeToString(make([]byte, 48))})
		write(map[string]any{"type": "response.done", "response": map[string]string{"status": "completed"}})
	}))
	defer server.Close()

	app, err := newStudio("127.0.0.1:8123", t.TempDir(), os.DirFS("../../web"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { app.hostEngine.Close() })
	endpoint := "https://api.openai.com/v1"
	settings, err := normalizeSettings(Settings{Provider: "openai", Model: "fixture-model", Endpoint: endpoint, TrustedEndpoint: endpoint})
	if err != nil {
		t.Fatal(err)
	}
	app.settings = &preferences{vault: memoryVault{"audio-ref": "audio-fixture-key"}, value: SavedSettings{Settings: settings, SecretRef: "audio-ref"}}
	app.ai = newRemote()
	app.ai.realtimeDial = func(ctx context.Context, requested string, header http.Header) (*websocket.Conn, *http.Response, error) {
		if !strings.HasPrefix(requested, "wss://api.openai.com/v1/realtime?") {
			t.Errorf("generated request escaped the official endpoint: %q", requested)
		}
		return websocket.Dial(ctx, "ws"+strings.TrimPrefix(server.URL, "http")+"/v1/realtime?model="+aiAudioGenerationModel, &websocket.DialOptions{HTTPHeader: header})
	}
	request := httptest.NewRequest(http.MethodPost, "http://"+app.host+"/api/assets/generate-audio", strings.NewReader(`{"text":"안녕하세요","voice":"coral"}`))
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(&http.Cookie{Name: app.cookieName(), Value: app.token})
	response := httptest.NewRecorder()
	app.routes().ServeHTTP(response, request)
	var result aiAudioGenerationResult
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &result) != nil || result.Model != aiAudioGenerationModel || result.Voice != "coral" {
		t.Fatalf("audio generation route failed: status=%d body=%s result=%+v", response.Code, response.Body.String(), result)
	}
}
