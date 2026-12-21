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

func TestAISoundEffectGenerationSendsOnlyDescriptionAndReturnsValidatedWAV(t *testing.T) {
	pcm := make([]byte, 48)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/realtime" || r.URL.Query().Get("model") != aiAudioGenerationModel || r.Header.Get("Authorization") != "Bearer sound-fixture-key" {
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
		write := func(value any) bool {
			data, err := json.Marshal(value)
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
		instructions, _ := session["instructions"].(string)
		modalities, _ := session["output_modalities"].([]any)
		if session["model"] != aiAudioGenerationModel || len(modalities) != 1 || modalities[0] != "audio" || !strings.Contains(instructions, "Do not speak") {
			t.Errorf("unexpected sound-effect session: %#v", session)
		}
		if !write(map[string]string{"type": "session.updated"}) {
			return
		}
		item := read()
		encoded, _ := json.Marshal(item)
		if item["type"] != "conversation.item.create" || !strings.Contains(string(encoded), "열쇠가 돌바닥에 떨어지는 소리") || strings.Contains(string(encoded), "project-secret") {
			t.Errorf("Realtime input must contain only the authored description: %s", encoded)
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
		return websocket.Dial(ctx, "ws"+strings.TrimPrefix(server.URL, "http")+"/v1/realtime?model="+aiAudioGenerationModel, &websocket.DialOptions{HTTPHeader: header})
	}
	result, err := remote.generateSoundEffect(context.Background(), Settings{Provider: "openai", Endpoint: "https://api.openai.com/v1"}, "sound-fixture-key", " 열쇠가 돌바닥에 떨어지는 소리 ")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(requestedURL, "wss://api.openai.com/v1/realtime?") || result.Model != aiAudioGenerationModel || result.Creator != "OpenAI" || result.DurationMS != 1 || result.SourceURL != "https://api.openai.com/v1/realtime?model="+aiAudioGenerationModel {
		t.Fatalf("generated sound effect provenance is incorrect: endpoint=%q result=%+v", requestedURL, result)
	}
	wav, err := base64.StdEncoding.Strict().DecodeString(result.AudioWAV)
	if err != nil {
		t.Fatalf("decode generated WAV: %v", err)
	}
	info, err := inspectProjectWAV(wav)
	if err != nil || info.SampleRate != aiAudioGenerationSampleRate || info.Channels != 1 || info.BitsPerSample != 16 || info.DurationMS != 1 {
		t.Fatalf("generated sound effect is not a valid project WAV: info=%+v err=%v", info, err)
	}
}

func TestAISoundEffectGenerationRejectsUnsupportedInputBeforeDial(t *testing.T) {
	remote := newRemote()
	dialed := false
	remote.realtimeDial = func(context.Context, string, http.Header) (*websocket.Conn, *http.Response, error) {
		dialed = true
		return nil, nil, nil
	}
	settings := Settings{Provider: "openai", Endpoint: "https://api.openai.com/v1"}
	for _, test := range []struct {
		name, description, key string
		settings               Settings
	}{
		{name: "empty description", description: " ", key: "key", settings: settings},
		{name: "long description", description: strings.Repeat("가", aiSoundEffectGenerationMaxPromptRunes+1), key: "key", settings: settings},
		{name: "missing key", description: "bell", settings: settings},
		{name: "non official endpoint", description: "bell", key: "key", settings: Settings{Provider: "openai", Endpoint: "https://example.org/v1"}},
		{name: "non OpenAI provider", description: "bell", key: "key", settings: Settings{Provider: "mistral", Endpoint: "https://api.mistral.ai/v1"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := remote.generateSoundEffect(context.Background(), test.settings, test.key, test.description); err == nil {
				t.Fatal("invalid sound effect request was accepted")
			}
		})
	}
	if dialed {
		t.Fatal("invalid input reached the external provider")
	}
}

func TestAISoundEffectGenerationRouteAcceptsOnlyDescription(t *testing.T) {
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
		if !strings.Contains(string(encoded), "천둥이 멀리 울리는 소리") || strings.Contains(string(encoded), "project-secret") || strings.Contains(string(encoded), "scene-secret") {
			t.Errorf("project context entered provider request: %s", encoded)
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
	app.settings = &preferences{vault: memoryVault{"sound-ref": "sound-fixture-key"}, value: SavedSettings{Settings: settings, SecretRef: "sound-ref"}}
	app.ai = newRemote()
	app.ai.realtimeDial = func(ctx context.Context, requested string, header http.Header) (*websocket.Conn, *http.Response, error) {
		if !strings.HasPrefix(requested, "wss://api.openai.com/v1/realtime?") {
			t.Errorf("generated request escaped the official endpoint: %q", requested)
		}
		return websocket.Dial(ctx, "ws"+strings.TrimPrefix(server.URL, "http")+"/v1/realtime?model="+aiAudioGenerationModel, &websocket.DialOptions{HTTPHeader: header})
	}
	request := httptest.NewRequest(http.MethodPost, "http://"+app.host+"/api/assets/generate-sound-effect", strings.NewReader(`{"description":"천둥이 멀리 울리는 소리","project":"project-secret","scene":"scene-secret"}`))
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(&http.Cookie{Name: app.cookieName(), Value: app.token})
	response := httptest.NewRecorder()
	app.routes().ServeHTTP(response, request)
	var result aiSoundEffectGenerationResult
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &result) != nil || result.Model != aiAudioGenerationModel || result.Creator != "OpenAI" {
		t.Fatalf("sound effect generation route failed: status=%d body=%s result=%+v", response.Code, response.Body.String(), result)
	}
}
