package studioapp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSoundEffectAPIKeyUsesOSVaultAndSurvivesAIProviderChanges(t *testing.T) {
	dir := t.TempDir()
	vault := memoryVault{}
	p, err := loadPreferences(dir, vault)
	if err != nil {
		t.Fatal(err)
	}
	openAI, err := p.update(SettingsChange{Settings: Settings{Provider: "openai"}, APIKey: "openai-key"})
	if err != nil || !openAI.HasKeys["openai"] {
		t.Fatalf("save the standard AI credential: settings=%+v err=%v", openAI, err)
	}
	hasKey, err := p.setSoundEffectAPIKey("elevenlabs-sfx", false)
	if err != nil || !hasKey || !p.public().HasKeys["openai"] || !p.public().HasKeys["elevenlabs"] {
		t.Fatalf("save the separate sound-effect credential: settings=%+v err=%v", p.public(), err)
	}
	if data, err := os.ReadFile(filepath.Join(dir, "settings.json")); err != nil || strings.Contains(string(data), "elevenlabs-sfx") || strings.Contains(string(data), "openai-key") {
		t.Fatalf("settings file persisted a raw API key: data=%s err=%v", data, err)
	}
	if _, err := p.update(SettingsChange{Settings: Settings{Provider: "mistral"}, APIKey: "mistral-key"}); err != nil {
		t.Fatal("switch standard provider without dropping sound-effect key:", err)
	}
	if key, err := p.soundEffectAPIKey(); err != nil || key != "elevenlabs-sfx" {
		t.Fatalf("sound-effect route did not read its isolated key: key=%q err=%v", key, err)
	}
	publicJSON, err := json.Marshal(p.public())
	if err != nil || strings.Contains(string(publicJSON), "elevenlabs-sfx") || strings.Contains(string(publicJSON), "openai-key") || strings.Contains(string(publicJSON), "mistral-key") {
		t.Fatalf("public settings exposed credential content: %s err=%v", publicJSON, err)
	}
	reloaded, err := loadPreferences(dir, vault)
	if err != nil {
		t.Fatal(err)
	}
	if key, err := reloaded.soundEffectAPIKey(); err != nil || key != "elevenlabs-sfx" {
		t.Fatalf("sound-effect key did not survive settings reload: key=%q err=%v", key, err)
	}
	if hasKey, err = reloaded.setSoundEffectAPIKey("", true); err != nil || hasKey || reloaded.public().HasKeys["elevenlabs"] || !reloaded.public().HasKeys["openai"] || !reloaded.public().HasKeys["mistral"] {
		t.Fatalf("clearing the sound-effect key affected other credentials: settings=%+v err=%v", reloaded.public(), err)
	}
	if _, err := reloaded.setSoundEffectAPIKey("not-allowed-with-clear", true); err == nil {
		t.Fatal("simultaneous key save and clear were accepted")
	}
}

func TestSoundEffectSettingsRouteStoresOnlyCredentialPresence(t *testing.T) {
	dir := t.TempDir()
	vault := memoryVault{}
	prefs, err := loadPreferences(dir, vault)
	if err != nil {
		t.Fatal(err)
	}
	app, err := newStudio("127.0.0.1:8123", dir, os.DirFS("../../web"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { app.hostEngine.Close(); app.closeJobs() })
	app.settings = prefs
	handler := app.routes()
	exchange := func(body string, auth bool) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodPut, "http://"+app.host+"/api/settings/sound-effects", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		if auth {
			request.AddCookie(&http.Cookie{Name: app.cookieName(), Value: app.token})
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response
	}
	if response := exchange(`{"apiKey":"elevenlabs-route-key"}`, false); response.Code != http.StatusForbidden {
		t.Fatalf("unauthenticated key save was allowed: status=%d body=%s", response.Code, response.Body.String())
	}
	if response := exchange(`{"apiKey":"elevenlabs-route-key"}`, true); response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"hasKey":true`) || strings.Contains(response.Body.String(), "elevenlabs-route-key") {
		t.Fatalf("authenticated key save returned an unsafe response: status=%d body=%s", response.Code, response.Body.String())
	}
	if stored, err := os.ReadFile(filepath.Join(dir, "settings.json")); err != nil || strings.Contains(string(stored), "elevenlabs-route-key") {
		t.Fatalf("route persisted the raw key in settings.json: data=%s err=%v", stored, err)
	}
	if response := exchange(`{"clearKey":true}`, true); response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"hasKey":false`) {
		t.Fatalf("authenticated key clear failed: status=%d body=%s", response.Code, response.Body.String())
	}
}
