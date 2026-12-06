package studioapp

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode"
)

type Settings struct {
	Provider     string `json:"provider"`
	Model        string `json:"model"`
	Endpoint     string `json:"endpoint"`
	ContextScope string `json:"contextScope"`
	AgentMode    bool   `json:"agentMode"`
}
type ProviderProfile struct {
	Model    string `json:"model"`
	Endpoint string `json:"endpoint"`
}
type SavedSettings struct {
	Settings
	Profiles  map[string]ProviderProfile `json:"profiles,omitempty"`
	SecretRef string                     `json:"secretRef,omitempty"`
}
type PublicSettings struct {
	Settings
	HasKey   bool                       `json:"hasKey"`
	Profiles map[string]ProviderProfile `json:"profiles,omitempty"`
}
type SettingsChange struct {
	Settings
	APIKey   string `json:"apiKey"`
	ClearKey bool   `json:"clearKey"`
}
type vault interface {
	save(string) (string, error)
	read(string) (string, error)
	remove(string) error
}
type preferences struct {
	mu    sync.Mutex
	file  string
	vault vault
	value SavedSettings
}

func loadPreferences(dir string, v vault) (*preferences, error) {
	p := &preferences{file: filepath.Join(dir, "settings.json"), vault: v, value: SavedSettings{Settings: Settings{Provider: "local", ContextScope: aiContextScopeCurrent}, Profiles: map[string]ProviderProfile{}}}
	b, err := os.ReadFile(p.file)
	if errors.Is(err, os.ErrNotExist) {
		return p, nil
	}
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(b, &p.value); err != nil {
		return nil, fmt.Errorf("설정 파일을 읽을 수 없습니다: %w", err)
	}
	if p.value.ContextScope == "" {
		p.value.ContextScope = aiContextScopeCurrent
	}
	if p.value.Profiles == nil {
		p.value.Profiles = map[string]ProviderProfile{}
	}
	if profile, ok := profileFromSettings(p.value.Settings); ok {
		if _, exists := p.value.Profiles[p.value.Provider]; !exists {
			p.value.Profiles[p.value.Provider] = profile
		}
	}
	if _, err := normalizeAIContextScope(p.value.ContextScope); err != nil {
		return nil, fmt.Errorf("설정 파일의 AI 전송 범위를 확인하세요: %w", err)
	}
	return p, nil
}
func (p *preferences) public() PublicSettings {
	p.mu.Lock()
	defer p.mu.Unlock()
	settings := p.value.Settings
	if settings.ContextScope == "" {
		settings.ContextScope = aiContextScopeCurrent
	}
	return PublicSettings{Settings: settings, HasKey: p.value.SecretRef != "", Profiles: cloneProviderProfiles(p.value.Profiles)}
}

func cloneProviderProfiles(profiles map[string]ProviderProfile) map[string]ProviderProfile {
	copy := make(map[string]ProviderProfile, len(profiles))
	for provider, profile := range profiles {
		if provider == "openai" || provider == "ollama" {
			copy[provider] = profile
		}
	}
	return copy
}

func profileFromSettings(settings Settings) (ProviderProfile, bool) {
	if settings.Provider != "openai" && settings.Provider != "ollama" {
		return ProviderProfile{}, false
	}
	return ProviderProfile{Model: settings.Model, Endpoint: settings.Endpoint}, true
}
func (p *preferences) forRequest() (Settings, string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	scope, err := normalizeAIContextScope(p.value.ContextScope)
	if err != nil {
		return Settings{}, "", err
	}
	settings := p.value.Settings
	settings.ContextScope = scope
	if p.value.Provider != "openai" {
		return settings, "", nil
	}
	if p.value.SecretRef == "" {
		return Settings{}, "", errors.New("설정에서 OpenAI API 키를 입력해 주세요.")
	}
	key, err := p.vault.read(p.value.SecretRef)
	if err != nil {
		return Settings{}, "", errors.New("저장된 키를 열 수 없습니다. 설정에서 키를 다시 저장하세요.")
	}
	return settings, key, nil
}
func normalizeSettings(s Settings) (Settings, error) {
	scope, err := normalizeAIContextScope(s.ContextScope)
	if err != nil {
		return Settings{}, err
	}
	s.ContextScope = scope
	s.Model = strings.TrimSpace(s.Model)
	switch s.Provider {
	case "local":
		return Settings{Provider: "local", ContextScope: s.ContextScope}, nil
	case "openai":
		s.Endpoint = "https://api.openai.com/v1"
		if s.Model == "" {
			s.Model = "gpt-4o-mini"
		}
	case "ollama":
		if s.Model == "" {
			s.Model = "qwen2.5:7b"
		}
		if s.Endpoint == "" {
			s.Endpoint = "http://127.0.0.1:11434"
		}
		u, err := url.Parse(strings.TrimRight(strings.TrimSpace(s.Endpoint), "/"))
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
			return Settings{}, errors.New("Ollama 주소에 이 기기의 HTTP 서버 주소를 입력하세요.")
		}
		if u.Hostname() != "localhost" && !net.ParseIP(u.Hostname()).IsLoopback() {
			return Settings{}, errors.New("이 기기에서 실행 중인 Ollama의 localhost 주소를 입력하세요.")
		}
		s.Endpoint = u.String()
	default:
		return Settings{}, errors.New("연결 방식을 확인하세요.")
	}
	if len(s.Model) > 180 || strings.ContainsAny(s.Model, "/?#") || strings.IndexFunc(s.Model, unicode.IsSpace) >= 0 {
		return Settings{}, errors.New("모델 ID를 확인하세요.")
	}
	return s, nil
}

func normalizeAIContextScope(scope string) (string, error) {
	if scope == "" {
		return aiContextScopeCurrent, nil
	}
	if scope != aiContextScopeCurrent && scope != aiContextScopeProject {
		return "", errors.New("현재 레벨 또는 전체 프로젝트를 선택하세요.")
	}
	return scope, nil
}
func (p *preferences) update(c SettingsChange) (PublicSettings, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	s, err := normalizeSettings(c.Settings)
	if err != nil {
		return PublicSettings{}, err
	}
	if len(c.APIKey) > 4096 || strings.IndexFunc(c.APIKey, unicode.IsControl) >= 0 {
		return PublicSettings{}, errors.New("API 키 형식을 확인하세요.")
	}
	old := p.value.SecretRef
	ref := old
	key := strings.TrimSpace(c.APIKey)
	if c.ClearKey {
		ref = ""
	} else if key != "" {
		if s.Provider != "openai" {
			return PublicSettings{}, errors.New("OpenAI 연결을 선택한 뒤 키를 입력하세요.")
		}
		ref, err = p.vault.save(key)
		if err != nil {
			return PublicSettings{}, errors.New("운영체제의 자격 증명 저장소에 키를 저장하지 못했습니다.")
		}
	}
	profiles := cloneProviderProfiles(p.value.Profiles)
	if profile, ok := profileFromSettings(p.value.Settings); ok {
		profiles[p.value.Provider] = profile
	}
	if profile, ok := profileFromSettings(s); ok {
		profiles[s.Provider] = profile
	}
	next := SavedSettings{Settings: s, Profiles: profiles, SecretRef: ref}
	if err = writeJSONFile(p.file, next); err != nil {
		if ref != "" && ref != old {
			_ = p.vault.remove(ref)
		}
		return PublicSettings{}, errors.New("설정 파일을 저장하지 못했습니다.")
	}
	p.value = next
	if old != "" && old != ref {
		if err := p.vault.remove(old); err != nil {
			return PublicSettings{}, errors.New("설정은 저장했지만 이전 자격 증명을 제거하지 못했습니다. 운영체제 키 저장소를 확인하세요.")
		}
	}
	return PublicSettings{Settings: s, HasKey: ref != "", Profiles: cloneProviderProfiles(profiles)}, nil
}
