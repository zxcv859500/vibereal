package studioapp

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode"
)

type Settings struct {
	Provider        string `json:"provider"`
	Model           string `json:"model"`
	Endpoint        string `json:"endpoint"`
	APIProtocol     string `json:"apiProtocol,omitempty"`
	TrustedEndpoint string `json:"trustedEndpoint,omitempty"`
	ContextScope    string `json:"contextScope"`
	AgentMode       bool   `json:"agentMode"`
	InteractionKey  string `json:"interactionKey"`
}
type ProviderProfile struct {
	Model           string `json:"model"`
	Endpoint        string `json:"endpoint"`
	APIProtocol     string `json:"apiProtocol,omitempty"`
	TrustedEndpoint string `json:"trustedEndpoint,omitempty"`
}
type SavedSettings struct {
	Settings
	Profiles       map[string]ProviderProfile            `json:"profiles,omitempty"`
	NamedProfiles  map[string]map[string]ProviderProfile `json:"namedProfiles,omitempty"`
	ActiveProfiles map[string]string                     `json:"activeProfiles,omitempty"`
	SecretRef      string                                `json:"secretRef,omitempty"`
}
type PublicSettings struct {
	Settings
	HasKey         bool                                  `json:"hasKey"`
	Profiles       map[string]ProviderProfile            `json:"profiles,omitempty"`
	NamedProfiles  map[string]map[string]ProviderProfile `json:"namedProfiles,omitempty"`
	ActiveProfiles map[string]string                     `json:"activeProfiles,omitempty"`
}
type SettingsChange struct {
	Settings
	ProfileName string `json:"profileName"`
	APIKey      string `json:"apiKey"`
	ClearKey    bool   `json:"clearKey"`
}

const maxNamedProviderProfiles = 20
const maxProviderProfileNameRunes = 40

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
	p := &preferences{file: filepath.Join(dir, "settings.json"), vault: v, value: SavedSettings{Settings: Settings{Provider: "local", ContextScope: aiContextScopeCurrent, InteractionKey: defaultInteractionKey}, Profiles: map[string]ProviderProfile{}, NamedProfiles: map[string]map[string]ProviderProfile{}, ActiveProfiles: map[string]string{}}}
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
	if !isInteractionKey(p.value.InteractionKey) {
		p.value.InteractionKey = defaultInteractionKey
	}
	p.value.Profiles = normalizeProviderProfiles(p.value.Profiles)
	p.value.NamedProfiles = normalizeNamedProviderProfiles(p.value.NamedProfiles)
	p.value.ActiveProfiles = normalizeActiveProviderProfiles(p.value.ActiveProfiles, p.value.NamedProfiles)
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
	if !isInteractionKey(settings.InteractionKey) {
		settings.InteractionKey = defaultInteractionKey
	}
	return PublicSettings{Settings: settings, HasKey: p.value.SecretRef != "", Profiles: cloneProviderProfiles(p.value.Profiles), NamedProfiles: cloneNamedProviderProfiles(p.value.NamedProfiles), ActiveProfiles: cloneActiveProviderProfiles(p.value.ActiveProfiles)}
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

func normalizeProviderProfiles(profiles map[string]ProviderProfile) map[string]ProviderProfile {
	normalized := map[string]ProviderProfile{}
	for provider, profile := range profiles {
		if provider != "openai" && provider != "ollama" {
			continue
		}
		settings, err := normalizeSettings(Settings{
			Provider: provider, Model: profile.Model, Endpoint: profile.Endpoint, APIProtocol: profile.APIProtocol, TrustedEndpoint: profile.TrustedEndpoint,
		})
		if err != nil {
			continue
		}
		normalized[provider] = ProviderProfile{Model: settings.Model, Endpoint: settings.Endpoint, APIProtocol: settings.APIProtocol, TrustedEndpoint: settings.TrustedEndpoint}
	}
	return normalized
}

func cloneNamedProviderProfiles(profiles map[string]map[string]ProviderProfile) map[string]map[string]ProviderProfile {
	copy := make(map[string]map[string]ProviderProfile, len(profiles))
	for provider, named := range profiles {
		if provider != "openai" && provider != "ollama" {
			continue
		}
		copy[provider] = make(map[string]ProviderProfile, len(named))
		for name, profile := range named {
			copy[provider][name] = profile
		}
	}
	return copy
}

func cloneActiveProviderProfiles(profiles map[string]string) map[string]string {
	copy := make(map[string]string, len(profiles))
	for provider, name := range profiles {
		if (provider == "openai" || provider == "ollama") && name != "" {
			copy[provider] = name
		}
	}
	return copy
}

func normalizeProfileName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", nil
	}
	if len([]rune(name)) > maxProviderProfileNameRunes || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return "", errors.New("프로필 이름은 제어 문자를 제외하고 40자 이내로 입력하세요.")
	}
	return name, nil
}

func normalizeNamedProviderProfiles(profiles map[string]map[string]ProviderProfile) map[string]map[string]ProviderProfile {
	normalized := map[string]map[string]ProviderProfile{}
	for provider, named := range profiles {
		if provider != "openai" && provider != "ollama" {
			continue
		}
		names := make([]string, 0, len(named))
		for name := range named {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, rawName := range names {
			name, err := normalizeProfileName(rawName)
			if err != nil || name == "" || len(normalized[provider]) >= maxNamedProviderProfiles {
				continue
			}
			settings, err := normalizeSettings(Settings{Provider: provider, Model: named[rawName].Model, Endpoint: named[rawName].Endpoint, APIProtocol: named[rawName].APIProtocol, TrustedEndpoint: named[rawName].TrustedEndpoint})
			if err != nil {
				continue
			}
			if normalized[provider] == nil {
				normalized[provider] = map[string]ProviderProfile{}
			}
			if _, exists := normalized[provider][name]; exists {
				continue
			}
			normalized[provider][name] = ProviderProfile{Model: settings.Model, Endpoint: settings.Endpoint, APIProtocol: settings.APIProtocol, TrustedEndpoint: settings.TrustedEndpoint}
		}
	}
	return normalized
}

func normalizeActiveProviderProfiles(active map[string]string, named map[string]map[string]ProviderProfile) map[string]string {
	normalized := map[string]string{}
	for provider, rawName := range active {
		if provider != "openai" && provider != "ollama" {
			continue
		}
		name, err := normalizeProfileName(rawName)
		if err != nil || name == "" {
			continue
		}
		if _, ok := named[provider][name]; ok {
			normalized[provider] = name
		}
	}
	return normalized
}

func profileFromSettings(settings Settings) (ProviderProfile, bool) {
	if settings.Provider != "openai" && settings.Provider != "ollama" {
		return ProviderProfile{}, false
	}
	return ProviderProfile{Model: settings.Model, Endpoint: settings.Endpoint, APIProtocol: settings.APIProtocol, TrustedEndpoint: settings.TrustedEndpoint}, true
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
	if !isInteractionKey(settings.InteractionKey) {
		settings.InteractionKey = defaultInteractionKey
	}
	settings, err = normalizeSettings(settings)
	if err != nil {
		return Settings{}, "", err
	}
	if settings.Provider != "openai" {
		return settings, "", nil
	}
	if !isOfficialOpenAIEndpoint(settings.Endpoint) && settings.TrustedEndpoint != settings.Endpoint {
		return Settings{}, "", errors.New("OpenAI 호환 서버 주소로 API 키를 보내려면 해당 주소의 키 전송을 허용하세요.")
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
	s.InteractionKey, err = normalizeInteractionKey(s.InteractionKey)
	if err != nil {
		return Settings{}, err
	}
	s.Model = strings.TrimSpace(s.Model)
	switch s.Provider {
	case "local":
		return Settings{Provider: "local", ContextScope: s.ContextScope, InteractionKey: s.InteractionKey}, nil
	case "openai":
		if s.APIProtocol == "" {
			s.APIProtocol = "responses"
		}
		if s.APIProtocol != "responses" && s.APIProtocol != "chat_completions" {
			return Settings{}, errors.New("OpenAI 호환 API 형식을 선택하세요.")
		}
		endpoint, err := normalizeOpenAIEndpoint(s.Endpoint)
		if err != nil {
			return Settings{}, err
		}
		s.Endpoint = endpoint
		trustedEndpoint := ""
		if s.TrustedEndpoint != "" {
			trustedEndpoint, _ = normalizeOpenAIEndpoint(s.TrustedEndpoint)
		}
		if isOfficialOpenAIEndpoint(endpoint) || trustedEndpoint != endpoint {
			trustedEndpoint = ""
		}
		s.TrustedEndpoint = trustedEndpoint
		if s.Model == "" {
			s.Model = "gpt-4o-mini"
		}
	case "ollama":
		s.APIProtocol = ""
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
		s.TrustedEndpoint = ""
	default:
		return Settings{}, errors.New("연결 방식을 확인하세요.")
	}
	if len(s.Model) > 180 || strings.ContainsAny(s.Model, "/?#") || strings.IndexFunc(s.Model, unicode.IsSpace) >= 0 {
		return Settings{}, errors.New("모델 ID를 확인하세요.")
	}
	return s, nil
}

func normalizeOpenAIEndpoint(raw string) (string, error) {
	endpoint := strings.TrimRight(strings.TrimSpace(raw), "/")
	if endpoint == "" {
		return "https://api.openai.com/v1", nil
	}
	if len(endpoint) > 2048 {
		return "", errors.New("OpenAI 호환 서버 주소는 2048자 이하여야 합니다.")
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Opaque != "" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return "", errors.New("OpenAI 호환 서버 주소는 사용자 정보·쿼리·조각이 없는 절대 주소여야 합니다.")
	}
	u.Scheme = strings.ToLower(u.Scheme)
	if u.Scheme != "https" && u.Scheme != "http" {
		return "", errors.New("OpenAI 호환 서버는 HTTPS를 사용하세요. HTTP는 localhost에만 허용됩니다.")
	}
	if port := u.Port(); port != "" {
		number, err := strconv.Atoi(port)
		if err != nil || number < 1 || number > 65535 {
			return "", errors.New("OpenAI 호환 서버 주소의 포트 번호를 확인하세요.")
		}
	}
	if u.Scheme == "http" && !strings.EqualFold(u.Hostname(), "localhost") && !net.ParseIP(u.Hostname()).IsLoopback() {
		return "", errors.New("API 키를 보호하려면 원격 OpenAI 호환 서버에 HTTPS를 사용하세요.")
	}
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = ""
	return u.String(), nil
}

func isOfficialOpenAIEndpoint(endpoint string) bool {
	u, err := url.Parse(endpoint)
	if err != nil || !strings.EqualFold(u.Scheme, "https") || !strings.EqualFold(u.Hostname(), "api.openai.com") {
		return false
	}
	if port := u.Port(); port != "" && port != "443" {
		return false
	}
	return strings.TrimRight(u.Path, "/") == "/v1" && u.RawQuery == "" && !u.ForceQuery && u.Fragment == "" && u.User == nil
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
	if c.Settings.InteractionKey == "" {
		c.Settings.InteractionKey = p.value.InteractionKey
	}
	s, err := normalizeSettings(c.Settings)
	if err != nil {
		return PublicSettings{}, err
	}
	profileName, err := normalizeProfileName(c.ProfileName)
	if err != nil {
		return PublicSettings{}, err
	}
	if profileName != "" && s.Provider != "openai" && s.Provider != "ollama" {
		return PublicSettings{}, errors.New("원격 AI 공급자를 선택한 뒤 프로필을 저장하세요.")
	}
	if profileName != "" {
		if _, exists := p.value.NamedProfiles[s.Provider][profileName]; !exists && len(p.value.NamedProfiles[s.Provider]) >= maxNamedProviderProfiles {
			return PublicSettings{}, fmt.Errorf("공급자별 프로필은 최대 %d개까지 저장할 수 있습니다. 사용하지 않는 프로필을 삭제하세요.", maxNamedProviderProfiles)
		}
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
	namedProfiles := cloneNamedProviderProfiles(p.value.NamedProfiles)
	activeProfiles := cloneActiveProviderProfiles(p.value.ActiveProfiles)
	if profileName != "" {
		if namedProfiles[s.Provider] == nil {
			namedProfiles[s.Provider] = map[string]ProviderProfile{}
		}
		namedProfiles[s.Provider][profileName] = ProviderProfile{Model: s.Model, Endpoint: s.Endpoint, APIProtocol: s.APIProtocol, TrustedEndpoint: s.TrustedEndpoint}
		activeProfiles[s.Provider] = profileName
	} else {
		delete(activeProfiles, s.Provider)
	}
	next := SavedSettings{Settings: s, Profiles: profiles, NamedProfiles: namedProfiles, ActiveProfiles: activeProfiles, SecretRef: ref}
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
	return PublicSettings{Settings: s, HasKey: ref != "", Profiles: cloneProviderProfiles(profiles), NamedProfiles: cloneNamedProviderProfiles(namedProfiles), ActiveProfiles: cloneActiveProviderProfiles(activeProfiles)}, nil
}

func (p *preferences) deleteProfile(provider, rawName string) (PublicSettings, error) {
	provider = strings.TrimSpace(provider)
	name, err := normalizeProfileName(rawName)
	if err != nil {
		return PublicSettings{}, err
	}
	if (provider != "openai" && provider != "ollama") || name == "" {
		return PublicSettings{}, errors.New("삭제할 공급자 프로필을 확인하세요.")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	namedProfiles := cloneNamedProviderProfiles(p.value.NamedProfiles)
	if _, exists := namedProfiles[provider][name]; !exists {
		return PublicSettings{}, errors.New("저장된 프로필을 찾을 수 없습니다.")
	}
	delete(namedProfiles[provider], name)
	if len(namedProfiles[provider]) == 0 {
		delete(namedProfiles, provider)
	}
	activeProfiles := cloneActiveProviderProfiles(p.value.ActiveProfiles)
	if activeProfiles[provider] == name {
		delete(activeProfiles, provider)
	}
	next := p.value
	next.NamedProfiles = namedProfiles
	next.ActiveProfiles = activeProfiles
	if err := writeJSONFile(p.file, next); err != nil {
		return PublicSettings{}, errors.New("프로필을 저장소에서 삭제하지 못했습니다.")
	}
	p.value = next
	settings := p.value.Settings
	if settings.ContextScope == "" {
		settings.ContextScope = aiContextScopeCurrent
	}
	return PublicSettings{Settings: settings, HasKey: p.value.SecretRef != "", Profiles: cloneProviderProfiles(p.value.Profiles), NamedProfiles: cloneNamedProviderProfiles(namedProfiles), ActiveProfiles: cloneActiveProviderProfiles(activeProfiles)}, nil
}
