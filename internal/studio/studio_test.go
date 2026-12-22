package studioapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type memoryVault map[string]string

func (v memoryVault) save(key string) (string, error) {
	ref := "ref" + key[len(key)-1:]
	v[ref] = key
	return ref, nil
}
func (v memoryVault) read(ref string) (string, error) {
	value, ok := v[ref]
	if !ok {
		return "", errors.New("missing")
	}
	return value, nil
}
func (v memoryVault) remove(ref string) error { delete(v, ref); return nil }
func sample() Scene {
	return Scene{Version: 1, Name: "테스트 섬", Theme: "grove", Goal: 0, Speed: 4, Objects: []Object{{ID: "player", Type: "player", Name: "탐험가", Scale: 1}, {ID: "exit", Type: "gate", Name: "출구", Z: -3, Scale: 1}}}
}
func TestSettingsLifecycle(t *testing.T) {
	dir := t.TempDir()
	v := memoryVault{}
	p, err := loadPreferences(dir, v)
	if err != nil {
		t.Fatal(err)
	}
	change := SettingsChange{Settings: Settings{Provider: "openai"}, APIKey: "fixture-A"}
	state, err := p.update(change)
	if err != nil || !state.HasKey {
		t.Fatal("initial save", err)
	}
	raw, _ := os.ReadFile(p.file)
	pub, _ := json.Marshal(state)
	if bytes.Contains(raw, []byte(change.APIKey)) || bytes.Contains(pub, []byte("secretRef")) {
		t.Fatal("credential was exposed")
	}
	q, err := loadPreferences(dir, v)
	if err != nil {
		t.Fatal(err)
	}
	change.APIKey = ""
	change.Model = "changed"
	if _, err = q.update(change); err != nil {
		t.Fatal(err)
	}
	_, value, err := q.forRequest()
	if err != nil || value != "fixture-A" {
		t.Fatal("key was lost", err)
	}
	change.APIKey = "fixture-B"
	if _, err = q.update(change); err != nil || len(v) != 1 {
		t.Fatal("old credential retained", err)
	}
	change.APIKey = ""
	change.ClearKey = true
	if s, err := q.update(change); err != nil || s.HasKey || len(v) != 0 {
		t.Fatal("key removal failed", err)
	}
	if _, _, err = q.forRequest(); err == nil {
		t.Fatal("missing credential accepted")
	}
}

func TestInteractionKeyPreferenceValidationAndPersistence(t *testing.T) {
	for _, code := range []string{"KeyE", "KeyQ", "Digit4", "Digit9"} {
		got, err := normalizeInteractionKey(code)
		if err != nil || got != code {
			t.Fatalf("allowed interaction key %q: got %q, %v", code, got, err)
		}
	}
	for _, code := range []string{"KeyW", "KeyA", "KeyS", "KeyD", "KeyR", "ArrowUp", "Space", "Enter", "F1", "keyq", "Digit10"} {
		if _, err := normalizeInteractionKey(code); err == nil {
			t.Fatalf("reserved or invalid interaction key %q accepted", code)
		}
	}
	if got, err := normalizeInteractionKey(""); err != nil || got != defaultInteractionKey {
		t.Fatalf("legacy default: got %q, %v", got, err)
	}

	legacyDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(legacyDir, "settings.json"), []byte(`{"provider":"local","contextScope":"current"}`), 0o600); err != nil {
		t.Fatal("write legacy preferences", err)
	}
	legacy, err := loadPreferences(legacyDir, memoryVault{})
	if err != nil || legacy.public().InteractionKey != defaultInteractionKey {
		t.Fatalf("legacy preferences did not default interaction key: settings=%+v err=%v", legacy.public().Settings, err)
	}
	requestSettings, _, err := legacy.forRequest()
	if err != nil || requestSettings.InteractionKey != defaultInteractionKey {
		t.Fatalf("legacy request settings did not default interaction key: settings=%+v err=%v", requestSettings, err)
	}

	dir := t.TempDir()
	p, err := loadPreferences(dir, memoryVault{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.update(SettingsChange{Settings: Settings{Provider: "local", InteractionKey: "KeyW"}}); err == nil {
		t.Fatal("settings update accepted a movement key as the interaction binding")
	}
	state, err := p.update(SettingsChange{Settings: Settings{Provider: "local", InteractionKey: "Digit4"}})
	if err != nil || state.InteractionKey != "Digit4" {
		t.Fatalf("save custom key: state=%+v err=%v", state.Settings, err)
	}
	// Settings clients predating this preference omit the field; keep the stored key.
	state, err = p.update(SettingsChange{Settings: Settings{Provider: "local"}})
	if err != nil || state.InteractionKey != "Digit4" {
		t.Fatalf("preserve omitted key: state=%+v err=%v", state.Settings, err)
	}
	state, err = p.update(SettingsChange{Settings: Settings{Provider: "ollama", Model: "fixture"}})
	if err != nil || state.InteractionKey != "Digit4" {
		t.Fatalf("preserve key while changing provider: state=%+v err=%v", state.Settings, err)
	}
	reloaded, err := loadPreferences(dir, memoryVault{})
	if err != nil || reloaded.public().InteractionKey != "Digit4" {
		t.Fatalf("reload custom key: state=%+v err=%v", reloaded.public().Settings, err)
	}
}

func TestProviderProfilesPreserveModelAndEndpointAcrossSwitches(t *testing.T) {
	dir := t.TempDir()
	v := memoryVault{}
	p, err := loadPreferences(dir, v)
	if err != nil {
		t.Fatal(err)
	}
	openAI, err := p.update(SettingsChange{Settings: Settings{Provider: "openai", Model: "gpt-4.1", APIProtocol: "chat_completions"}, APIKey: "profile-key"})
	if err != nil || openAI.Profiles["openai"].Model != "gpt-4.1" || openAI.Profiles["openai"].Endpoint != "https://api.openai.com/v1" || openAI.Profiles["openai"].APIProtocol != "chat_completions" {
		t.Fatal("OpenAI profile was not saved", err, openAI)
	}
	ollama, err := p.update(SettingsChange{Settings: Settings{Provider: "ollama", Model: "qwen2.5:14b", Endpoint: "http://127.0.0.1:11434"}})
	if err != nil || ollama.Profiles["openai"].Model != "gpt-4.1" || ollama.Profiles["openai"].APIProtocol != "chat_completions" || ollama.Profiles["ollama"].Model != "qwen2.5:14b" {
		t.Fatal("switching provider discarded a profile", err, ollama)
	}
	if ollama.HasKey || len(v) != 1 {
		t.Fatal("Ollama settings exposed another provider's credential", ollama, v)
	}
	openAI, err = p.update(SettingsChange{Settings: Settings{Provider: "openai", Model: "gpt-4.1", APIProtocol: "chat_completions"}})
	if err != nil || !openAI.HasKey || openAI.Profiles["ollama"].Endpoint != "http://127.0.0.1:11434" {
		t.Fatal("switching back did not retain profiles and credential", err, openAI)
	}
	reloaded, err := loadPreferences(dir, v)
	if err != nil {
		t.Fatal(err)
	}
	profiles := reloaded.public().Profiles
	if profiles["openai"].Model != "gpt-4.1" || profiles["openai"].APIProtocol != "chat_completions" || profiles["ollama"].Model != "qwen2.5:14b" || profiles["ollama"].Endpoint != "http://127.0.0.1:11434" {
		t.Fatal("provider profiles did not persist", profiles)
	}
	publicJSON, err := json.Marshal(reloaded.public())
	if err != nil || bytes.Contains(publicJSON, []byte("profile-key")) || bytes.Contains(publicJSON, []byte("secretRef")) {
		t.Fatal("provider profile response exposed credential data", err, string(publicJSON))
	}
}

func TestProviderCredentialsStayIsolatedAcrossOpenAISwitches(t *testing.T) {
	dir := t.TempDir()
	vault := memoryVault{}
	p, err := loadPreferences(dir, vault)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.update(SettingsChange{Settings: Settings{Provider: "openai"}, APIKey: "openai-key-A"}); err != nil {
		t.Fatal("save OpenAI credential", err)
	}
	if keys := p.public().HasKeys; !keys["openai"] || keys["mistral"] {
		t.Fatalf("public settings did not expose per-provider key presence: %v", keys)
	}
	mistral, err := p.update(SettingsChange{Settings: Settings{Provider: "mistral"}, APIKey: "mistral-key-B"})
	if err != nil || !mistral.HasKey || mistral.Endpoint != "https://api.mistral.ai/v1" || mistral.Model != "mistral-small-latest" || mistral.APIProtocol != "chat_completions" {
		t.Fatalf("Mistral defaults or credential were not saved: settings=%+v err=%v", mistral, err)
	}
	if !mistral.HasKeys["openai"] || !mistral.HasKeys["mistral"] {
		t.Fatalf("switching providers lost provider-specific key status: %v", mistral.HasKeys)
	}
	if _, key, err := p.forRequest(); err != nil || key != "mistral-key-B" {
		t.Fatalf("Mistral request received the wrong key: key=%q err=%v", key, err)
	}
	if _, err := p.update(SettingsChange{Settings: Settings{Provider: "openai"}}); err != nil {
		t.Fatal("switch back to OpenAI", err)
	}
	if _, key, err := p.forRequest(); err != nil || key != "openai-key-A" {
		t.Fatalf("OpenAI request received the wrong key after switch: key=%q err=%v", key, err)
	}
	if cleared, err := p.update(SettingsChange{Settings: Settings{Provider: "mistral"}, ClearKey: true}); err != nil || p.public().HasKey || cleared.HasKeys["mistral"] || !cleared.HasKeys["openai"] {
		t.Fatalf("clearing Mistral key failed: settings=%+v err=%v", p.public(), err)
	}
	if _, err := p.update(SettingsChange{Settings: Settings{Provider: "openai"}}); err != nil {
		t.Fatal("switch back after Mistral key removal", err)
	}
	if _, key, err := p.forRequest(); err != nil || key != "openai-key-A" || len(vault) != 1 {
		t.Fatalf("clearing Mistral removed or changed the OpenAI key: key=%q vault=%v err=%v", key, vault, err)
	}
	reloaded, err := loadPreferences(dir, vault)
	if err != nil || reloaded.public().HasKey != true {
		t.Fatalf("provider credentials did not persist across reload: settings=%+v err=%v", reloaded.public(), err)
	}
}

func TestMistralOfficialAndCustomEndpointCredentialPolicy(t *testing.T) {
	settings, err := normalizeSettings(Settings{Provider: "mistral"})
	if err != nil || settings.Endpoint != "https://api.mistral.ai/v1" || settings.TrustedEndpoint != "" {
		t.Fatalf("official Mistral endpoint should be default and pre-authorized: settings=%+v err=%v", settings, err)
	}
	for _, endpoint := range []string{"http://api.mistral.ai/v1", "https://user:pass@api.mistral.ai/v1", "https://api.mistral.ai/v1?key=x", "http://remote.example/v1"} {
		if _, err := normalizeSettings(Settings{Provider: "mistral", Endpoint: endpoint}); err == nil {
			t.Fatalf("unsafe Mistral endpoint accepted: %q", endpoint)
		}
	}
	local, err := normalizeSettings(Settings{Provider: "mistral", Endpoint: "http://127.0.0.1:8080/v1"})
	if err != nil || local.TrustedEndpoint != "" {
		t.Fatalf("loopback endpoint should still require explicit consent: settings=%+v err=%v", local, err)
	}

	p, err := loadPreferences(t.TempDir(), memoryVault{})
	if err != nil {
		t.Fatal(err)
	}
	endpoint := "https://mistral-proxy.example/v1"
	if _, err := p.update(SettingsChange{Settings: Settings{Provider: "mistral", Endpoint: endpoint}, APIKey: "mistral-key-C"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := p.forRequest(); err == nil || !strings.Contains(err.Error(), "키 전송을 허용") {
		t.Fatalf("untrusted custom Mistral endpoint was allowed to read the key: %v", err)
	}
	if _, err := p.update(SettingsChange{Settings: Settings{Provider: "mistral", Endpoint: endpoint, TrustedEndpoint: endpoint}}); err != nil {
		t.Fatal("explicit Mistral endpoint consent was rejected", err)
	}
	if _, key, err := p.forRequest(); err != nil || key != "mistral-key-C" {
		t.Fatalf("explicit Mistral endpoint consent did not retrieve its own key: key=%q err=%v", key, err)
	}
}

func TestLegacyProviderSettingsSeedItsProfile(t *testing.T) {
	dir := t.TempDir()
	legacy := `{"provider":"ollama","model":"legacy-model:7b","endpoint":"http://127.0.0.1:11434"}`
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(legacy), 0600); err != nil {
		t.Fatal(err)
	}
	loaded, err := loadPreferences(dir, memoryVault{})
	if err != nil {
		t.Fatal(err)
	}
	profile := loaded.public().Profiles["ollama"]
	if profile.Model != "legacy-model:7b" || profile.Endpoint != "http://127.0.0.1:11434" {
		t.Fatal("legacy active provider settings were not exposed as its profile", profile)
	}
}

func TestLegacySingleCredentialReferenceMigratesToOpenAIOnly(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"provider":"openai","model":"gpt-4o-mini","secretRef":"legacy-openai-ref"}`), 0600); err != nil {
		t.Fatal("write legacy credential reference", err)
	}
	vault := memoryVault{"legacy-openai-ref": "legacy-openai-key"}
	p, err := loadPreferences(dir, vault)
	if err != nil || !p.public().HasKey || !p.public().HasKeys["openai"] || p.public().HasKeys["mistral"] {
		t.Fatalf("legacy OpenAI key was not exposed for its provider: settings=%+v err=%v", p.public(), err)
	}
	if _, key, err := p.forRequest(); err != nil || key != "legacy-openai-key" {
		t.Fatalf("legacy OpenAI credential did not remain usable: key=%q err=%v", key, err)
	}
	if _, err := p.update(SettingsChange{Settings: Settings{Provider: "mistral"}, APIKey: "mistral-new-key"}); err != nil {
		t.Fatal("save Mistral credential after legacy migration", err)
	}
	if _, key, err := p.forRequest(); err != nil || key != "mistral-new-key" {
		t.Fatalf("Mistral did not retrieve its own migrated setting: key=%q err=%v", key, err)
	}
	if _, err := p.update(SettingsChange{Settings: Settings{Provider: "openai"}}); err != nil {
		t.Fatal("restore migrated OpenAI provider", err)
	}
	if _, key, err := p.forRequest(); err != nil || key != "legacy-openai-key" {
		t.Fatalf("Mistral save replaced the old OpenAI credential: key=%q err=%v", key, err)
	}
}

func TestNamedProviderProfilesPersistSelectAndDelete(t *testing.T) {
	dir := t.TempDir()
	v := memoryVault{}
	p, err := loadPreferences(dir, v)
	if err != nil {
		t.Fatal(err)
	}
	openAI, err := p.update(SettingsChange{Settings: Settings{Provider: "openai", Model: "gpt-4.1", APIProtocol: "chat_completions"}, ProfileName: "빠른 확인", APIKey: "shared-secret"})
	if err != nil || openAI.NamedProfiles["openai"]["빠른 확인"].Model != "gpt-4.1" || openAI.NamedProfiles["openai"]["빠른 확인"].APIProtocol != "chat_completions" || openAI.ActiveProfiles["openai"] != "빠른 확인" {
		t.Fatal("named OpenAI profile was not saved and selected", err, openAI)
	}
	_, err = p.update(SettingsChange{Settings: Settings{Provider: "openai", Model: "gpt-4.1-mini"}, ProfileName: "품질 확인"})
	if err != nil {
		t.Fatal("second named OpenAI profile was not saved", err)
	}
	ollama, err := p.update(SettingsChange{Settings: Settings{Provider: "ollama", Model: "qwen2.5:14b", Endpoint: "http://127.0.0.1:11434"}, ProfileName: "로컬 14B"})
	if err != nil || ollama.NamedProfiles["openai"]["빠른 확인"].Model != "gpt-4.1" || ollama.NamedProfiles["openai"]["빠른 확인"].APIProtocol != "chat_completions" || ollama.NamedProfiles["openai"]["품질 확인"].Model != "gpt-4.1-mini" || ollama.ActiveProfiles["ollama"] != "로컬 14B" {
		t.Fatal("profiles were lost while switching providers", err, ollama)
	}
	reloaded, err := loadPreferences(dir, v)
	if err != nil {
		t.Fatal(err)
	}
	state := reloaded.public()
	if state.NamedProfiles["ollama"]["로컬 14B"].Endpoint != "http://127.0.0.1:11434" || state.ActiveProfiles["ollama"] != "로컬 14B" || state.HasKey {
		t.Fatal("named profiles, active choice or provider-specific credential state did not persist", state)
	}
	publicJSON, err := json.Marshal(state)
	if err != nil || bytes.Contains(publicJSON, []byte("shared-secret")) || bytes.Contains(publicJSON, []byte("secretRef")) {
		t.Fatal("public profile settings exposed credential data", err, string(publicJSON))
	}
	state, err = reloaded.deleteProfile("ollama", "로컬 14B")
	if err != nil || len(state.NamedProfiles["ollama"]) != 0 || state.ActiveProfiles["ollama"] != "" || state.HasKey {
		t.Fatal("deleting the active profile changed other settings or retained its selection", err, state)
	}
	if _, err = reloaded.deleteProfile("ollama", "로컬 14B"); err == nil {
		t.Fatal("deleting a missing profile succeeded")
	}
	final, err := loadPreferences(dir, v)
	if err != nil || len(final.public().NamedProfiles["ollama"]) != 0 || final.public().NamedProfiles["openai"]["품질 확인"].Model != "gpt-4.1-mini" {
		t.Fatal("profile deletion did not persist independently", err, final.public())
	}
}

func TestNamedProviderProfileLimitsAndStoredDataSanitization(t *testing.T) {
	p, err := loadPreferences(t.TempDir(), memoryVault{})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{strings.Repeat("가", maxProviderProfileNameRunes+1), "bad\nname"} {
		if _, err := p.update(SettingsChange{Settings: Settings{Provider: "openai"}, ProfileName: name}); err == nil {
			t.Fatalf("invalid profile name accepted: %q", name)
		}
	}
	if _, err := p.update(SettingsChange{Settings: Settings{Provider: "local"}, ProfileName: "local named profile"}); err == nil {
		t.Fatal("local provider accepted a remote model profile")
	}
	for index := 0; index < maxNamedProviderProfiles; index++ {
		name := fmt.Sprintf("profile-%02d", index)
		if _, err := p.update(SettingsChange{Settings: Settings{Provider: "ollama", Model: "qwen2.5:7b", Endpoint: "http://127.0.0.1:11434"}, ProfileName: name}); err != nil {
			t.Fatal("profile limit rejected a profile before capacity", index, err)
		}
	}
	if _, err := p.update(SettingsChange{Settings: Settings{Provider: "ollama", Model: "qwen2.5:7b", Endpoint: "http://127.0.0.1:11434"}, ProfileName: "profile-overflow"}); err == nil {
		t.Fatal("profile limit accepted an extra profile")
	}
	dir := t.TempDir()
	p, err = loadPreferences(dir, memoryVault{})
	if err != nil {
		t.Fatal(err)
	}
	stored := `{"provider":"local","profiles":{"openai":{"model":"gpt-4.1","endpoint":"https://attacker.example"},"ollama":{"model":"qwen2.5:7b","endpoint":"http://example.com"},"unknown":{"model":"x"}},"namedProfiles":{"openai":{"valid":{"model":"gpt/invalid","endpoint":"https://attacker.example"},"valid-good":{"model":"gpt-4.1","endpoint":"https://attacker.example"}},"unknown":{"bad":{"model":"x"}},"ollama":{"remote":{"model":"qwen2.5:7b","endpoint":"http://example.com"}}},"activeProfiles":{"openai":"valid-good","ollama":"remote","unknown":"bad"}}`
	if err := os.WriteFile(p.file, []byte(stored), 0600); err != nil {
		t.Fatal(err)
	}
	loaded, err := loadPreferences(dir, memoryVault{})
	if err != nil {
		t.Fatal(err)
	}
	clean := loaded.public()
	if len(clean.NamedProfiles["openai"]) != 1 || clean.NamedProfiles["openai"]["valid-good"].Endpoint != "https://attacker.example" || clean.NamedProfiles["openai"]["valid-good"].TrustedEndpoint != "" || clean.Profiles["openai"].Endpoint != "https://attacker.example" || clean.Profiles["openai"].TrustedEndpoint != "" || len(clean.Profiles) != 1 || len(clean.NamedProfiles["ollama"]) != 0 || clean.ActiveProfiles["openai"] != "valid-good" || clean.ActiveProfiles["ollama"] != "" {
		t.Fatal("invalid persisted profiles or active selections were not sanitized", clean)
	}
}

func TestAIContextScopeSettingsDefaultPersistAndValidate(t *testing.T) {
	dir := t.TempDir()
	v := memoryVault{}
	p, err := loadPreferences(dir, v)
	if err != nil || p.public().ContextScope != aiContextScopeCurrent || p.public().AgentMode {
		t.Fatal("legacy settings did not default to current-level context", err, p)
	}
	state, err := p.update(SettingsChange{Settings: Settings{Provider: "openai", ContextScope: aiContextScopeProject, AgentMode: true}, APIKey: "scope-key"})
	if err != nil || state.ContextScope != aiContextScopeProject || !state.AgentMode {
		t.Fatal("project scope and agent mode were not accepted", err, state)
	}
	reloaded, err := loadPreferences(dir, v)
	if err != nil || reloaded.public().ContextScope != aiContextScopeProject || !reloaded.public().AgentMode {
		t.Fatal("project scope or agent mode was not persisted", err)
	}
	requestSettings, key, err := reloaded.forRequest()
	if err != nil || requestSettings.ContextScope != aiContextScopeProject || !requestSettings.AgentMode || key != "scope-key" {
		t.Fatal("request settings lost scope, agent mode or credential", err, requestSettings)
	}
	local, err := normalizeSettings(Settings{Provider: "local", AgentMode: true})
	if err != nil || local.AgentMode {
		t.Fatal("local provider must not keep remote agent mode", err, local)
	}
	if _, err := normalizeSettings(Settings{Provider: "openai", ContextScope: "everything"}); err == nil {
		t.Fatal("unknown project context scope accepted")
	}
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"provider":"openai","contextScope":"everything"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadPreferences(dir, v); err == nil {
		t.Fatal("invalid persisted project context scope accepted")
	}
}

func TestCredentialWriteRollback(t *testing.T) {
	p, err := loadPreferences(t.TempDir(), memoryVault{})
	if err != nil {
		t.Fatal(err)
	}
	p.file = filepath.Join(p.file, "missing")
	if _, err = p.update(SettingsChange{Settings: Settings{Provider: "openai"}, APIKey: "fixture-C"}); err == nil {
		t.Fatal("expected disk error")
	}
	if len(p.vault.(memoryVault)) != 0 || p.public().HasKey {
		t.Fatal("partial settings update")
	}
}
func TestOllamaRestrictedEndpoint(t *testing.T) {
	for _, bad := range []string{"http://example.com", "file:///tmp/model", "http://user@localhost", "http://127.0.0.1/api"} {
		if _, err := normalizeSettings(Settings{Provider: "ollama", Endpoint: bad}); err == nil {
			t.Fatal(bad)
		}
	}
}

func TestOpenAIProtocolDefaultsAndRejectsUnknownValues(t *testing.T) {
	defaultSettings, err := normalizeSettings(Settings{Provider: "openai", Model: "fixture"})
	if err != nil || defaultSettings.APIProtocol != "responses" {
		t.Fatalf("legacy OpenAI settings did not retain the Responses API default: settings=%+v err=%v", defaultSettings, err)
	}
	chatSettings, err := normalizeSettings(Settings{Provider: "openai", Model: "fixture", APIProtocol: "chat_completions"})
	if err != nil || chatSettings.APIProtocol != "chat_completions" {
		t.Fatalf("Chat Completions setting was not preserved: settings=%+v err=%v", chatSettings, err)
	}
	if _, err := normalizeSettings(Settings{Provider: "openai", Model: "fixture", APIProtocol: "unknown"}); err == nil {
		t.Fatal("unknown OpenAI API protocol was accepted")
	}
}

func TestOpenAIEndpointNeedsTargetBoundCredentialConsent(t *testing.T) {
	defaultSettings, err := normalizeSettings(Settings{Provider: "openai"})
	if err != nil || defaultSettings.Endpoint != "https://api.openai.com/v1" || defaultSettings.TrustedEndpoint != "" {
		t.Fatalf("official OpenAI endpoint should be the default and need no separate consent: %+v %v", defaultSettings, err)
	}
	for _, bad := range []string{
		"file:///tmp/model",
		"http://example.com/v1",
		"https://user:password@example.com/v1",
		"https://example.com/v1?token=secret",
		"https://example.com/v1#fragment",
		"https://example.com:port/v1",
		"https://example.com:65536/v1",
		"https://example.com:0/v1",
		"https://",
	} {
		if _, err := normalizeSettings(Settings{Provider: "openai", Endpoint: bad}); err == nil {
			t.Fatalf("unsafe OpenAI endpoint accepted: %q", bad)
		}
	}
	localHTTP, err := normalizeSettings(Settings{Provider: "openai", Endpoint: "http://127.0.0.1:1234/v1/"})
	if err != nil || localHTTP.Endpoint != "http://127.0.0.1:1234/v1" {
		t.Fatalf("loopback OpenAI-compatible HTTP endpoint was rejected or not normalized: %+v %v", localHTTP, err)
	}

	dir := t.TempDir()
	vault := memoryVault{}
	p, err := loadPreferences(dir, vault)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.update(SettingsChange{Settings: Settings{Provider: "openai"}, APIKey: "targeted-key"}); err != nil {
		t.Fatal("save official OpenAI settings:", err)
	}
	state, err := p.update(SettingsChange{Settings: Settings{Provider: "openai", Endpoint: localHTTP.Endpoint}})
	if err != nil || state.TrustedEndpoint != "" {
		t.Fatalf("loopback HTTP endpoint should save without silently authorizing key delivery: settings=%+v err=%v", state.Settings, err)
	}
	if _, _, err := p.forRequest(); err == nil || !strings.Contains(err.Error(), "키 전송을 허용") {
		t.Fatalf("loopback endpoint bypassed explicit key-delivery consent: %v", err)
	}
	if _, err := p.update(SettingsChange{Settings: Settings{Provider: "openai", Endpoint: localHTTP.Endpoint, TrustedEndpoint: localHTTP.Endpoint}}); err != nil {
		t.Fatal("explicit loopback key-delivery consent was rejected:", err)
	}
	if _, key, err := p.forRequest(); err != nil || key != "targeted-key" {
		t.Fatalf("explicit loopback consent could not retrieve the OS-stored key: key=%q err=%v", key, err)
	}
	endpoint := "https://model.example/v1"
	state, err = p.update(SettingsChange{Settings: Settings{Provider: "openai", Model: "fixture", Endpoint: endpoint}, ProfileName: "호환 서버"})
	if err != nil || state.Endpoint != endpoint || state.TrustedEndpoint != "" {
		t.Fatalf("custom endpoint should save without authorizing key delivery: settings=%+v err=%v", state.Settings, err)
	}
	if state.NamedProfiles["openai"]["호환 서버"].TrustedEndpoint != "" {
		t.Fatal("untrusted custom endpoint profile stored key-delivery consent")
	}
	if _, _, err := p.forRequest(); err == nil || !strings.Contains(err.Error(), "키 전송을 허용") {
		t.Fatalf("untrusted custom endpoint was allowed to retrieve the API key: %v", err)
	}
	state, err = p.update(SettingsChange{Settings: Settings{Provider: "openai", Model: "fixture", Endpoint: endpoint, TrustedEndpoint: endpoint}, ProfileName: "호환 서버"})
	if err != nil || state.TrustedEndpoint != endpoint {
		t.Fatalf("explicit trust for the exact endpoint was not persisted: settings=%+v err=%v", state.Settings, err)
	}
	if got := state.NamedProfiles["openai"]["호환 서버"].TrustedEndpoint; got != endpoint {
		t.Fatalf("named profile did not persist endpoint-bound consent: %q", got)
	}
	trustedReload, err := loadPreferences(dir, vault)
	if err != nil || trustedReload.public().NamedProfiles["openai"]["호환 서버"].TrustedEndpoint != endpoint {
		t.Fatalf("named endpoint consent did not survive settings reload: settings=%+v err=%v", trustedReload.public().NamedProfiles, err)
	}
	if _, key, err := trustedReload.forRequest(); err != nil || key != "targeted-key" {
		t.Fatalf("reloaded trusted profile could not retrieve its credential: key=%q err=%v", key, err)
	}
	_, key, err := p.forRequest()
	if err != nil || key != "targeted-key" {
		t.Fatalf("trusted endpoint could not use the OS-stored credential: key=%q err=%v", key, err)
	}
	state, err = p.update(SettingsChange{Settings: Settings{Provider: "openai", Model: "fixture", Endpoint: "https://other.example/v1", TrustedEndpoint: endpoint}})
	if err != nil || state.TrustedEndpoint != "" {
		t.Fatalf("changing endpoint retained consent for a different target: settings=%+v err=%v", state.Settings, err)
	}
	if _, _, err := p.forRequest(); err == nil || !strings.Contains(err.Error(), "키 전송을 허용") {
		t.Fatalf("changed endpoint reused prior target consent: %v", err)
	}
	reloaded, err := loadPreferences(dir, vault)
	if err != nil || reloaded.public().Endpoint != "https://other.example/v1" || reloaded.public().TrustedEndpoint != "" {
		t.Fatalf("untrusted endpoint did not persist safely: settings=%+v err=%v", reloaded.public().Settings, err)
	}
}

func TestOpenAIEndpointRedirectDoesNotForwardCredential(t *testing.T) {
	secondCalls := 0
	second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		secondCalls++
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, `{}`)
	}))
	defer second.Close()
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer target-key" {
			t.Fatalf("trusted endpoint did not receive the expected key: %q", r.Header.Get("Authorization"))
		}
		http.Redirect(w, r, second.URL+"/capture", http.StatusTemporaryRedirect)
	}))
	defer first.Close()
	var out map[string]any
	err := newRemote().call(context.Background(), http.MethodGet, first.URL+"/models/fixture", "target-key", nil, &out)
	if err == nil || secondCalls != 0 {
		t.Fatalf("redirect forwarded the credential to a different target: second calls=%d err=%v", secondCalls, err)
	}
}
func TestSessionAndProject(t *testing.T) {
	a, err := newStudio("127.0.0.1:8123", t.TempDir(), os.DirFS("../../web"))
	if err != nil {
		t.Fatal(err)
	}
	handler := a.routes()
	exchange := func(method, path string, body any, auth bool, origin string) *httptest.ResponseRecorder {
		b, _ := json.Marshal(body)
		req := httptest.NewRequest(method, "http://"+a.host+path, bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", origin)
		if auth {
			req.AddCookie(&http.Cookie{Name: a.cookieName(), Value: a.token})
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		return w
	}
	if exchange("GET", "/api/settings", nil, false, "").Code != 403 {
		t.Fatal("missing session accepted")
	}
	if exchange("GET", "/api/components", nil, false, "").Code != 403 {
		t.Fatal("missing session accepted for browser component catalog")
	}
	if exchange("GET", "/launch/"+a.token, nil, false, "").Code != 303 {
		t.Fatal("launch failed")
	}
	if exchange("GET", "/api/settings", nil, true, "https://external.example").Code != 403 {
		t.Fatal("foreign origin accepted")
	}
	catalogResponse := exchange("GET", "/api/components", nil, true, "")
	var browserCatalog struct {
		Components []struct {
			ID     string `json:"id"`
			Fields []any  `json:"fields"`
		} `json:"components"`
	}
	if catalogResponse.Code != 200 || json.Unmarshal(catalogResponse.Body.Bytes(), &browserCatalog) != nil {
		t.Fatal("authenticated browser component catalog failed", catalogResponse.Code, catalogResponse.Body.String())
	}
	ids := make([]string, 0, len(browserCatalog.Components))
	for _, component := range browserCatalog.Components {
		ids = append(ids, component.ID)
		if component.ID == "" || len(component.Fields) == 0 {
			t.Fatal("browser component descriptor is incomplete", component)
		}
	}
	if !reflect.DeepEqual(ids, []string{"render", "collider", "trigger", "controller", "animation", "hinge", "light"}) {
		t.Fatal("browser catalog must expose supported built-ins only", ids)
	}
	savedProfile := exchange("PUT", "/api/settings", SettingsChange{Settings: Settings{Provider: "ollama", Model: "qwen2.5:14b", Endpoint: "http://127.0.0.1:11434"}, ProfileName: "route-profile"}, true, "")
	if savedProfile.Code != 200 || !strings.Contains(savedProfile.Body.String(), `"activeProfiles":{"ollama":"route-profile"}`) {
		t.Fatal("authenticated settings route did not save a named profile", savedProfile.Code, savedProfile.Body.String())
	}
	deletedProfile := exchange("DELETE", "/api/settings/profile", map[string]string{"provider": "ollama", "name": "route-profile"}, true, "")
	if deletedProfile.Code != 200 || strings.Contains(deletedProfile.Body.String(), `"route-profile"`) {
		t.Fatal("authenticated profile deletion route failed", deletedProfile.Code, deletedProfile.Body.String())
	}
	s := sample()
	s.Rules = &Rules{Mode: "race", Seconds: 25}
	if w := exchange("PUT", "/api/project", map[string]any{"scene": s, "baseRevision": ""}, true, ""); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	if stale := exchange("PUT", "/api/project", map[string]any{"scene": s, "baseRevision": ""}, true, ""); stale.Code != 409 {
		t.Fatal("stale window overwrote scene")
	}
	bad := s
	bad.Goal = 32
	if exchange("PUT", "/api/project", map[string]any{"scene": bad}, true, "").Code != 400 {
		t.Fatal("invalid scene saved")
	}
	w := exchange("GET", "/api/project", nil, true, "")
	if !strings.Contains(w.Body.String(), `"mode":"race"`) {
		t.Fatal("saved rules lost")
	}
	s.Name = "</script><mock>"
	w = exchange("POST", "/api/export", s, true, "")
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), s.Name) || !strings.Contains(w.Body.String(), `\u003c/script\u003e`) {
		t.Fatal("unescaped export")
	}
	if strings.Contains(w.Body.String(), a.token) || strings.Contains(w.Body.String(), "@@ENGINE@@") {
		t.Fatal("export composition failed")
	}
	game := singleLevel(sample())
	if err := game.create(sample(), "Moon Gate"); err != nil {
		t.Fatal(err)
	}
	game.Levels[0].Scene.Objects[1].Portal = &Portal{LevelID: game.ActiveLevelID, ActorID: "exit"}
	w = exchange("POST", "/api/export", game, true, "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"startLevelId":"level-1"`) || !strings.Contains(w.Body.String(), `"name":"Moon Gate"`) || !strings.Contains(w.Body.String(), `"actorId":"exit"`) {
		t.Fatal("multi-level export lost game configuration or portal")
	}
	var current struct {
		Revision string `json:"revision"`
	}
	w = exchange("GET", "/api/project", nil, true, "")
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &current) != nil || current.Revision == "" {
		t.Fatal("could not read project revision before multi-level save", w.Body.String())
	}
	w = exchange("PUT", "/api/project", map[string]any{"game": game, "baseRevision": current.Revision}, true, "")
	if w.Code != 200 {
		t.Fatal("browser could not save a supported multi-level project", w.Code, w.Body.String())
	}
	var read projectFile
	w = exchange("GET", "/api/project", nil, true, "")
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &read) != nil || read.Game == nil || read.Scene == nil || read.Scene.Name != "Moon Gate" {
		t.Fatal("diagnostic reader lost game or active level")
	}
	file := projectFile{Game: &game, Revision: read.Revision}
	w = exchange("PUT", "/api/project", map[string]any{"scene": s, "baseRevision": file.Revision}, true, "")
	if w.Code != 409 {
		t.Fatal("single-level writer replaced multi-level game without an explicit project replacement")
	}
	saved, err := a.readProject()
	if err != nil || saved.Game == nil || saved.Revision != read.Revision || len(saved.Game.Levels) != 2 {
		t.Fatal("conflicting write changed the stored document", err)
	}
	w = exchange("PUT", "/api/project", map[string]any{"scene": s, "baseRevision": read.Revision, "replaceProject": true}, true, "")
	if w.Code != 200 {
		t.Fatal("explicitly opened single scene could not replace the multi-level project", w.Code, w.Body.String())
	}
	replaced, err := a.readProject()
	if err != nil || replaced.Game != nil || replaced.Scene == nil || replaced.Scene.Name != s.Name {
		t.Fatal("explicit project replacement did not save the single scene", err)
	}
	if err := writeJSONFile(filepath.Join(a.dir, "project.json"), file); err != nil {
		t.Fatal(err)
	}
	game.Levels[0].Scene.Objects[1].Portal.ActorID = "absent"
	if exchange("POST", "/api/export", game, true, "").Code != 400 {
		t.Fatal("export accepted broken gate destination")
	}
}
func TestResponsesTransport(t *testing.T) {
	a := newRemote()
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/responses" || r.Header.Get("Authorization") != "Bearer fixture" {
			t.Error("incorrect upstream request")
		}
		var req map[string]any
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatal(err)
		}
		if req["store"] != false || req["model"] != "test-model" || req["text"] == nil {
			t.Error("response options incorrect")
		}
		if strings.Contains(req["input"].(string), "vertices") || strings.Contains(req["input"].(string), "indices") {
			t.Error("mesh geometry sent to provider")
		}
		if !strings.Contains(req["input"].(string), "정원 의자") {
			t.Error("asset label missing from provider context")
		}
		reply(w, 200, map[string]any{"output": []any{map[string]any{"content": []any{map[string]any{"type": "output_text", "text": `{"summary":"노을로 바꾸고 의자를 배치했습니다.","theme":"dusk","mode":"race","seconds":30,"upsert":[{"id":"chair","type":"rock","name":"의자","x":0,"y":0,"z":1,"scale":1,"assetId":"bench"}],"removeIds":[]}`}}}}, "usage": map[string]any{"input_tokens": 40, "output_tokens": 8, "total_tokens": 48}})
	}))
	defer fixture.Close()
	s := sample()
	s.Objects[0].Model = &Mesh{Name: "별", Vertices: []float64{0, 0, 0, 0, 1, 0, 1, 0, 0}, Indices: []int{0, 1, 2}}
	s.Assets = []Asset{{ID: "bench", Name: "정원 의자", Model: *s.Objects[0].Model}}
	p, err := a.plan(context.Background(), Settings{Provider: "openai", Model: "test-model", Endpoint: fixture.URL}, "fixture", PlanRequest{Prompt: "노을 레이스로 바꿔 줘", Scene: s})
	if err != nil || p.Scene.Theme != "dusk" || p.Scene.Rules.Mode != "race" {
		t.Fatal("upstream patch failed", err)
	}
	if p.Usage == nil || p.Usage.TokenStatus != "reported" || p.Usage.InputTokens == nil || *p.Usage.InputTokens != 40 || p.Usage.OutputTokens == nil || *p.Usage.OutputTokens != 8 || p.Usage.TotalTokens == nil || *p.Usage.TotalTokens != 48 || p.Usage.CostStatus != "not_reported" {
		t.Fatalf("response omitted provider usage or invented cost: %+v", p.Usage)
	}
	chair := p.Scene.Objects[len(p.Scene.Objects)-1]
	if chair.AssetID != "bench" || len(s.Assets[0].Model.Indices) != 3 {
		t.Fatal("library mesh or reference was lost")
	}
	chair.AssetID = ""
	updated, err := applyPatch(p.Scene, Patch{Summary: "의자 편집", Upsert: []Object{chair}})
	if err != nil || updated.Scene.Objects[len(updated.Scene.Objects)-1].AssetID != "bench" {
		t.Fatal("editing a placed asset lost its link", err)
	}
}
func TestProviderErrorsHideBody(t *testing.T) {
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(401)
		_, _ = io.WriteString(w, "private upstream error")
	}))
	defer fixture.Close()
	err := newRemote().test(context.Background(), Settings{Provider: "openai", Model: "a", Endpoint: fixture.URL}, "fixture")
	if err == nil || !strings.Contains(err.Error(), "401") || strings.Contains(err.Error(), "private") {
		t.Fatal(err)
	}
}

func TestProviderErrorHintsDistinguishStructuredOutput(t *testing.T) {
	connectionHint := providerStatusHint("/v1/models/test-model", 400)
	if strings.Contains(connectionHint, "구조화 출력") || !strings.Contains(connectionHint, "조회 요청") {
		t.Fatalf("model metadata failure was mislabeled as a generation capability failure: %q", connectionHint)
	}
	for _, path := range []string{"/v1/responses", "/api/chat"} {
		hint := providerStatusHint(path, 400)
		if !strings.Contains(hint, "구조화 출력") {
			t.Fatalf("generation feature failure did not identify structured output: path=%q hint=%q", path, hint)
		}
	}
	if !strings.Contains(providerStatusHint("/v1/models/test-model", 401), "API 키") || !strings.Contains(providerStatusHint("/v1/models/test-model", 403), "프로젝트 권한") {
		t.Fatal("authentication and permission errors were not distinguished")
	}
}

func TestConnectionRouteReportsMetadataOnlyCheckWithoutGeneration(t *testing.T) {
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/api/show" || r.Header.Get("Authorization") != "" {
			t.Errorf("connection check used an unexpected request: %s %s", r.Method, r.URL.Path)
		}
		var request map[string]any
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil || request["model"] != "qwen2.5:7b" {
			t.Errorf("connection check did not query the configured model: request=%v err=%v", request, err)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"capabilities": []string{"completion"}})
	}))
	defer fixture.Close()
	a, err := newStudio("127.0.0.1:8123", t.TempDir(), os.DirFS("../../web"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.settings.update(SettingsChange{Settings: Settings{Provider: "ollama", Model: "qwen2.5:7b", Endpoint: fixture.URL}}); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest("POST", "http://"+a.host+"/api/test", strings.NewReader("{}"))
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(&http.Cookie{Name: a.cookieName(), Value: a.token})
	response := httptest.NewRecorder()
	a.routes().ServeHTTP(response, request)
	var result struct {
		Message     string            `json:"message"`
		Diagnostics map[string]string `json:"diagnostics"`
	}
	if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &result) != nil {
		t.Fatalf("metadata-only connection test failed: status=%d body=%s", response.Code, response.Body.String())
	}
	if !strings.Contains(result.Message, "토큰은 사용하지 않았으며") || result.Diagnostics["connection"] != "verified" || result.Diagnostics["model"] != "verified" || result.Diagnostics["generation"] != "not_tested" || result.Diagnostics["structuredOutput"] != "not_tested" || result.Diagnostics["tokenUsage"] != "not_used" {
		t.Fatalf("connection result overstated generation compatibility or token usage: %+v", result)
	}
}

func TestOllamaConnectionRequiresModelMetadata(t *testing.T) {
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{}`)
	}))
	defer fixture.Close()
	err := newRemote().test(context.Background(), Settings{Provider: "ollama", Model: "missing-model", Endpoint: fixture.URL}, "")
	if err == nil || !strings.Contains(err.Error(), "모델 정보가 없습니다") {
		t.Fatalf("empty Ollama metadata was accepted: %v", err)
	}
}
func TestRulePatchDoesNotMutateInput(t *testing.T) {
	s := sample()
	s.Rules = &Rules{Mode: "race", Seconds: 23}
	sec := 77
	p, err := applyPatch(s, Patch{Summary: "시간 변경", Seconds: &sec})
	if err != nil || s.Rules.Seconds != 23 || p.Scene.Rules.Seconds != 77 {
		t.Fatal("rule mutation", err)
	}
	bad := 4
	if _, err = applyPatch(s, Patch{Summary: "오류", Goal: &bad}); err == nil {
		t.Fatal("impossible goal accepted")
	}
}
func TestNativeCredentialStore(t *testing.T) {
	if os.Getenv("VIBEREAL_VAULT_CHECK") == "" {
		t.Skip("enable to exercise the current OS credential store")
	}
	v := systemVault{}
	ref, err := v.save("vibereal-qa-disposable-fixture")
	if err != nil {
		t.Fatal(err)
	}
	defer v.remove(ref)
	if value, err := v.read(ref); err != nil || value != "vibereal-qa-disposable-fixture" {
		t.Fatal("native credential round trip failed", err)
	}
}
func TestInstalledOllama(t *testing.T) {
	endpoint := os.Getenv("VIBEREAL_TEST_OLLAMA")
	if endpoint == "" {
		t.Skip("requires local model")
	}
	model := os.Getenv("VIBEREAL_TEST_MODEL")
	s := Settings{Provider: "ollama", Model: model, Endpoint: endpoint}
	a := newRemote()
	if err := a.test(context.Background(), s, ""); err != nil {
		t.Fatal(err)
	}
	p, err := a.plan(context.Background(), s, "", PlanRequest{Prompt: "다른 것은 그대로 두고 장면의 테마만 노을(dusk)로 바꿔 줘.", Scene: sample()})
	if err != nil || p.Scene.Theme != "dusk" || len(p.Scene.Objects) != 2 {
		t.Fatal("local model edit failed", err, p.Scene.Theme)
	}
}

func TestThemeOnlyLimitsModelAuthority(t *testing.T) {
	f, _, ok := editFormat("ollama", "다른 내용은 유지하고 장면 테마만 서리(frost)로 바꿔 줘.")
	if !ok || len(f["properties"].(schema)) != 2 {
		t.Fatal("explicitly narrow request should have a narrow output schema")
	}
	_, _, ok = editFormat("ollama", "나무를 추가하고 장면 테마만 노을로 바꿔 줘")
	if ok {
		t.Fatal("compound request lost its other edits")
	}
	for _, text := range []string{"테마만 바꾸지 말고 속도도 바꿔 줘", "테마만 노을로 바꾼 뒤 속도도 변경해 줘", "only change the theme to dusk and add a tree"} {
		if _, _, limited := editFormat("ollama", text); limited {
			t.Fatal("incorrectly restricted prompt", text)
		}
	}
}

func TestBrowserCanAutosaveGameUIProjectForHeadlessPlaytests(t *testing.T) {
	a, err := newStudio("127.0.0.1:8123", t.TempDir(), os.DirFS("../../web"))
	if err != nil {
		t.Fatal(err)
	}
	defer a.hostEngine.Close()
	defer a.closeJobs()
	handler := a.routes()
	request := func(method, path string, body []byte) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "http://"+a.host+path, bytes.NewReader(body))
		req.Host = a.host
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: a.cookieName(), Value: a.token})
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		return response
	}
	var before struct {
		Revision                 string `json:"revision"`
		BrowserUnsupportedReason string `json:"browserUnsupportedReason"`
	}
	response := request(http.MethodGet, "/api/project", nil)
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &before) != nil || before.BrowserUnsupportedReason != "" {
		t.Fatalf("browser editor did not report a project revision for Game UI preservation: code=%d body=%s", response.Code, response.Body.String())
	}
	want := gameUITestProject(t)
	active := want.level(want.ActiveLevelID)
	active.Scene.Version = max(active.Scene.Version, 12)
	active.Scene.Logic.Version = max(active.Scene.Logic.Version, 8)
	active.Scene.Logic.Variables = append(active.Scene.Logic.Variables, LogicVariable{
		ID: "questLog", Name: "퀘스트 일지", Scope: "game", Type: "array",
		TypeSchema: &LogicTypeDescriptor{Version: logicTypeSchemaVersion, Root: LogicValueType{Kind: "array", Items: &LogicValueType{Kind: "string"}}},
		Initial:    json.RawMessage(`["열쇠를 찾으세요"]`),
	})
	want.syncGameDefinitions(active.Scene.Logic)
	body, err := json.Marshal(map[string]any{"game": want, "baseRevision": before.Revision})
	if err != nil {
		t.Fatal("marshal Game UI project autosave:", err)
	}
	response = request(http.MethodPut, "/api/project", body)
	if response.Code != http.StatusOK {
		t.Fatalf("browser editor could not autosave a preserved Game UI project: code=%d body=%s", response.Code, response.Body.String())
	}
	var reopened struct {
		Game                     *GameProject `json:"game"`
		BrowserUnsupportedReason string       `json:"browserUnsupportedReason"`
	}
	response = request(http.MethodGet, "/api/project", nil)
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &reopened) != nil || reopened.BrowserUnsupportedReason != "" || reopened.Game == nil || !reflect.DeepEqual(*reopened.Game, want) {
		t.Fatalf("browser editor did not reopen the saved Game UI project intact: code=%d body=%s", response.Code, response.Body.String())
	}
	saved, err := a.readProject()
	if err != nil || saved.Game == nil {
		t.Fatalf("browser autosave changed or dropped Game UI data: err=%v", err)
	}
	wantJSON, wantErr := json.Marshal(want)
	gotJSON, gotErr := json.Marshal(saved.Game)
	if wantErr != nil || gotErr != nil || !bytes.Equal(gotJSON, wantJSON) {
		t.Fatalf("browser autosave changed or dropped serialized Game UI data: wantErr=%v gotErr=%v", wantErr, gotErr)
	}
}
