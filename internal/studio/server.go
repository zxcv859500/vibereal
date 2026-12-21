package studioapp

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"vibereal.studio/editor/internal/enginehost"
)

type studio struct {
	game             *GameProject
	gameDocument     json.RawMessage
	gameBackend      string
	gameExecutable   string
	hostEngine       *enginehost.Host
	jobSlots         chan struct{}
	jobs             jobGroup
	host, token, dir string
	settings         *preferences
	ai               *remoteAI
	files            fs.FS
	openRequests     chan string
	initialOpenPath  string
	projectMu        sync.Mutex
	playtestMu       sync.Mutex
	graphicsMu       sync.Mutex
	htmlExportMu     sync.Mutex
	htmlExportBytes  int64
	previewSlots     chan struct{}
	objConversions   *objConversionCache
}

func newStudio(host, dir string, files fs.FS) (*studio, error) {
	p, err := loadPreferences(dir, systemVault{})
	if err != nil {
		return nil, err
	}
	if files == nil {
		return nil, errors.New("편집기 리소스를 찾을 수 없습니다.")
	}
	engine := enginehost.New(playbackEngineConfig())
	return &studio{hostEngine: engine, jobSlots: newEngineJobSlots(), previewSlots: make(chan struct{}, 4), host: host, dir: dir, token: rand.Text(), settings: p, ai: newRemote(), files: files, objConversions: newObjConversionCache()}, nil
}
func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func failure(w http.ResponseWriter, status int, err error) {
	reply(w, status, map[string]string{"error": err.Error()})
}
func failureWithUsage(w http.ResponseWriter, status int, err error, usage *aiUsageSummary) {
	response := map[string]any{"error": err.Error()}
	if usage != nil {
		response["usage"] = usage
	}
	reply(w, status, response)
}
func readBody(w http.ResponseWriter, r *http.Request, to any) bool {
	return readSizedBody(w, r, to, maxProjectFileBytes)
}
func readSizedBody(w http.ResponseWriter, r *http.Request, to any, limit int64) bool {
	if t, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); t != "application/json" {
		failure(w, 415, errors.New("JSON 요청이 필요합니다."))
		return false
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	var extra any
	if err := d.Decode(to); err != nil || d.Decode(&extra) != io.EOF {
		failure(w, 400, errors.New("요청을 읽을 수 없습니다. 파일 형식과 크기를 확인하세요."))
		return false
	}
	return true
}
func (a *studio) routes() http.Handler {
	mux := http.NewServeMux()
	a.graphicsRoutes(mux)
	a.hostEngine.Register(mux)
	mux.HandleFunc("POST /api/runtime/job", a.jobRoute)
	mux.HandleFunc("GET /api/runtime/job/status", a.jobStatusRoute)
	mux.HandleFunc("POST /api/playtest/run", a.playtestRunRoute)
	mux.HandleFunc("POST /api/playtest/repair", a.playtestRepairRoute)
	mux.HandleFunc("POST /api/assets/generate-image", a.generateImageRoute)
	mux.HandleFunc("POST /api/assets/generate-audio", a.generateAudioRoute)
	mux.HandleFunc("POST /api/assets/generate-sound-effect", a.generateSoundEffectRoute)
	mux.HandleFunc("POST /api/assets/generate-animation", a.generateAnimationRoute)
	mux.HandleFunc("POST /api/assets/generate-model", a.generateModelRoute)
	mux.HandleFunc("GET /api/settings", func(w http.ResponseWriter, r *http.Request) { reply(w, 200, a.settings.public()) })
	mux.HandleFunc("PUT /api/settings", func(w http.ResponseWriter, r *http.Request) {
		var c SettingsChange
		if !readBody(w, r, &c) {
			return
		}
		out, err := a.settings.update(c)
		if err != nil {
			failure(w, 400, err)
			return
		}
		reply(w, 200, out)
	})
	mux.HandleFunc("PUT /api/settings/sound-effects", func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			APIKey   string `json:"apiKey"`
			ClearKey bool   `json:"clearKey"`
		}
		if !readBody(w, r, &request) {
			return
		}
		hasKey, err := a.settings.setSoundEffectAPIKey(request.APIKey, request.ClearKey)
		if err != nil {
			failure(w, http.StatusBadRequest, err)
			return
		}
		reply(w, http.StatusOK, map[string]bool{"hasKey": hasKey})
	})
	mux.HandleFunc("DELETE /api/settings/profile", func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Provider string `json:"provider"`
			Name     string `json:"name"`
		}
		if !readBody(w, r, &request) {
			return
		}
		out, err := a.settings.deleteProfile(request.Provider, request.Name)
		if err != nil {
			failure(w, 400, err)
			return
		}
		reply(w, 200, out)
	})
	mux.HandleFunc("POST /api/test", func(w http.ResponseWriter, r *http.Request) {
		var in struct{}
		if !readBody(w, r, &in) {
			return
		}
		s, key, err := a.settings.forRequest()
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		if err == nil {
			err = a.ai.test(ctx, s, key)
		}
		if err != nil {
			failure(w, 422, err)
			return
		}
		message := "기본 명령 모드를 사용할 수 있습니다."
		diagnostics := map[string]string{"connection": "verified", "model": "not_applicable", "generation": "not_applicable", "structuredOutput": "not_applicable", "tokenUsage": "not_used"}
		if s.Provider != "local" {
			diagnostics["model"] = "verified"
			diagnostics["generation"] = "not_tested"
			diagnostics["structuredOutput"] = "not_tested"
			message = s.Model + " 모델 조회를 확인했습니다. 토큰은 사용하지 않았으며 구조화 출력 지원은 첫 생성 요청에서 확인합니다."
		}
		reply(w, 200, map[string]any{"message": message, "diagnostics": diagnostics})
	})
	mux.HandleFunc("POST /api/test-capabilities", func(w http.ResponseWriter, r *http.Request) {
		var in struct{}
		if !readBody(w, r, &in) {
			return
		}
		s, key, err := a.settings.forRequest()
		if err != nil {
			failure(w, 422, err)
			return
		}
		if s.Provider == "local" {
			reply(w, 200, map[string]any{
				"message":     "로컬 명령은 생성·구조화 출력 시험이 필요하지 않습니다.",
				"diagnostics": map[string]string{"connection": "not_applicable", "generation": "not_applicable", "structuredOutput": "not_applicable", "tokenUsage": "not_used"},
			})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		usage, err := a.ai.probeStructuredOutput(ctx, s, key)
		if err != nil {
			failureWithUsage(w, 422, err, usage)
			return
		}
		reply(w, 200, map[string]any{
			"message":     structuredOutputProbeMessage(usage),
			"diagnostics": map[string]string{"connection": "verified", "generation": "verified", "structuredOutput": "verified", "tokenUsage": usage.TokenStatus},
			"usage":       usage,
		})
	})
	mux.HandleFunc("POST /api/plan", a.planRoute)
	mux.HandleFunc("GET /api/project", func(w http.ResponseWriter, r *http.Request) {
		a.projectMu.Lock()
		defer a.projectMu.Unlock()
		project, err := a.readProject()
		if err != nil {
			failure(w, 500, errors.New("자동 저장 장면을 읽지 못했습니다."))
			return
		}
		response := map[string]any{"revision": project.Revision}
		if project.Game != nil {
			response["game"] = project.Game
			if err := browserProjectCompatibilityError(*project.Game); err != nil {
				response["browserUnsupportedReason"] = err.Error()
			}
		}
		if project.Scene != nil {
			response["scene"] = project.Scene
		}
		reply(w, 200, response)
	})
	mux.HandleFunc("POST /api/project/bundle", func(w http.ResponseWriter, r *http.Request) {
		var raw json.RawMessage
		if !readSizedBody(w, r, &raw, maxGameFileBytes) {
			return
		}
		project, err := parseBrowserProjectDocument(raw)
		if err != nil {
			failure(w, 400, err)
			return
		}
		document, err := project.portable()
		if err != nil {
			failure(w, 400, err)
			return
		}
		bundle, err := encodeProjectBundle(document)
		if err != nil {
			failure(w, 422, err)
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", `attachment; filename="project.vibereal"`)
		_, _ = w.Write(bundle)
	})
	mux.HandleFunc("POST /api/project/unbundle", func(w http.ResponseWriter, r *http.Request) {
		mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if mediaType != "application/zip" && mediaType != "application/octet-stream" {
			failure(w, 415, errors.New("휴대용 프로젝트 압축 파일이 필요합니다."))
			return
		}
		data, err := io.ReadAll(io.LimitReader(http.MaxBytesReader(w, r.Body, projectBundleMaxBytes), projectBundleMaxBytes+1))
		if err != nil || len(data) == 0 || len(data) > projectBundleMaxBytes {
			failure(w, 400, errors.New("휴대용 프로젝트 크기 또는 내용을 확인하세요."))
			return
		}
		raw, err := decodeProjectBundle(data)
		if err != nil {
			failure(w, 422, err)
			return
		}
		project, err := parseProject(raw)
		if err != nil {
			failure(w, 422, err)
			return
		}
		if err := browserProjectCompatibilityError(project); err != nil {
			failure(w, 422, err)
			return
		}
		if len(project.Levels) > 1 || len(project.Assets) > 0 || project.DefaultCameraMode != "" {
			reply(w, 200, project)
			return
		}
		scene, err := browserProjectScene(&project, project.ActiveLevelID)
		if err != nil {
			failure(w, 422, err)
			return
		}
		reply(w, 200, scene)
	})
	mux.HandleFunc("GET /api/components", func(w http.ResponseWriter, r *http.Request) {
		reply(w, 200, map[string]any{"components": browserComponentCatalog()})
	})
	a.projectRecoveryRoutes(mux)
	a.browserProjectLevelRoutes(mux)
	mux.HandleFunc("PUT /api/project", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Scene          *Scene       `json:"scene"`
			Game           *GameProject `json:"game"`
			BaseRevision   *string      `json:"baseRevision"`
			ReplaceProject bool         `json:"replaceProject"`
		}
		var raw json.RawMessage
		if !readSizedBody(w, r, &raw, projectBundleMaxBytes) {
			return
		}
		if err := json.Unmarshal(raw, &in); err != nil || (in.Scene == nil) == (in.Game == nil) {
			failure(w, 400, errors.New("장면 또는 편집 가능한 게임 프로젝트를 하나 지정하세요."))
			return
		}
		if in.Scene != nil && len(raw) > maxProjectFileBytes {
			failure(w, 400, errors.New("단일 장면 요청은 2 MiB까지 지원합니다."))
			return
		}
		var next projectFile
		if in.Scene != nil {
			legacy := singleLevel(*in.Scene)
			if err := legacy.validate(); err != nil {
				failure(w, 400, err)
				return
			}
			next.Scene = in.Scene
		} else {
			if err := browserProjectCompatibilityError(*in.Game); err != nil {
				failure(w, 400, err)
				return
			}
			if active := in.Game.level(in.Game.ActiveLevelID); active != nil {
				in.Game.syncGameDefinitions(active.Scene.Logic)
			}
			if err := in.Game.validate(); err != nil {
				failure(w, 400, err)
				return
			}
			encoded, err := json.Marshal(in.Game)
			if err != nil || len(encoded) > maxGameFileBytes {
				failure(w, 400, errors.New("게임 프로젝트 파일은 32 MiB까지 지원합니다."))
				return
			}
			next.Game = in.Game
		}
		a.projectMu.Lock()
		defer a.projectMu.Unlock()
		old, err := a.readProject()
		if err != nil {
			failure(w, 500, errors.New("기존 프로젝트를 읽지 못했습니다. 편집 중인 장면을 파일로 저장하세요."))
			return
		}
		if in.BaseRevision == nil || *in.BaseRevision != old.Revision {
			failure(w, 409, errors.New("다른 창에서 저장한 장면이 있습니다. 이 창의 프로젝트를 파일로 저장한 뒤 다시 여세요."))
			return
		}
		if old.Game != nil && in.Game != nil && !in.ReplaceProject {
			if !sameProjectFunctions(old.Game.ProjectFunctions, in.Game.ProjectFunctions) {
				failure(w, 409, errors.New("브라우저 편집기는 기존 프로젝트 함수 정의를 변경하지 않습니다. 함수 편집은 데스크톱 앱에서 하세요."))
				return
			}
			// The browser's JSON round-trip may normalize numeric spellings such
			// as 2.0 to 2. Keep the stored definitions byte-for-byte unchanged.
			in.Game.ProjectFunctions = old.Game.ProjectFunctions
		}
		if old.Game != nil && in.Scene != nil && !in.ReplaceProject {
			failure(w, 409, errors.New("기존 멀티레벨 프로젝트를 단일 장면으로 덮어쓰지 않았습니다. 새 프로젝트를 명시적으로 열어 주세요."))
			return
		}
		if old.Game != nil || old.Scene != nil {
			previous, err := browserProjectDocument(old)
			if err != nil {
				failure(w, 500, errors.New("이전 프로젝트를 자동 복구 세대로 보관하지 못해 저장하지 않았습니다."))
				return
			}
			if err := archiveProjectGeneration(a.dir, previous, time.Now().UTC(), false); err != nil {
				failure(w, 500, errors.New("이전 프로젝트를 자동 복구 세대로 보관하지 못해 저장하지 않았습니다."))
				return
			}
		}
		next.Revision = rand.Text()
		if err := writeJSONFile(filepath.Join(a.dir, "project.json"), next); err != nil {
			failure(w, 500, errors.New("프로젝트를 저장하지 못했습니다."))
			return
		}
		reply(w, 200, map[string]any{"saved": true, "revision": next.Revision})
	})
	mux.HandleFunc("POST /api/export", a.exportRoute)
	mux.HandleFunc("GET /api/session", a.session)
	mux.HandleFunc("GET /api/identity", func(w http.ResponseWriter, r *http.Request) {
		reply(w, 200, map[string]string{"app": "vibereal-studio"})
	})
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/")
		if name == "" {
			name = "index.html"
		}
		if name == "player.tmpl" || !fs.ValidPath(name) {
			http.NotFound(w, r)
			return
		}
		b, err := fs.ReadFile(a.files, name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", mime.TypeByExtension(path.Ext(name)))
		_, _ = w.Write(b)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self' data:; connect-src 'self' data:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
		if r.Host != a.host {
			http.Error(w, "Invalid host", 403)
			return
		}
		origin := r.Header.Get("Origin")
		if origin != "" && origin != "http://"+a.host {
			http.Error(w, "Invalid origin", 403)
			return
		}
		if r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/launch/") && subtle.ConstantTimeCompare([]byte(strings.TrimPrefix(r.URL.Path, "/launch/")), []byte(a.token)) == 1 {
			http.SetCookie(w, &http.Cookie{Name: a.cookieName(), Value: a.token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		c, err := r.Cookie(a.cookieName())
		if err != nil || subtle.ConstantTimeCompare([]byte(c.Value), []byte(a.token)) != 1 {
			http.Error(w, "Vibereal Studio 실행 파일을 열어 주세요.", 403)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

type projectFile struct {
	Game          *GameProject    `json:"game,omitempty"`
	Scene         *Scene          `json:"scene,omitempty"`
	Revision      string          `json:"revision"`
	UndoSnapshots json.RawMessage `json:"undoSnapshots,omitempty"`
	RedoSnapshots json.RawMessage `json:"redoSnapshots,omitempty"`
}

func (a *studio) readProject() (projectFile, error) {
	var p projectFile
	b, err := os.ReadFile(filepath.Join(a.dir, "project.json"))
	if errors.Is(err, os.ErrNotExist) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	if err = json.Unmarshal(b, &p); err != nil {
		return p, err
	}
	if p.Game != nil {
		if !validStoredGameProjectCoreVersion(p.Game.Version) {
			return p, errors.New("저장된 게임 프로젝트 형식을 확인하세요.")
		}
		if err := p.Game.validate(); err != nil {
			return p, err
		}
		s, err := p.Game.view(p.Game.ActiveLevelID)
		if err != nil {
			return p, err
		}
		p.Scene = &s
		return p, nil
	}
	if p.Scene == nil {
		return p, errors.New("프로젝트에 장면이 없습니다.")
	}
	legacy := singleLevel(*p.Scene)
	return p, legacy.validate()
}
func (a *studio) cookieName() string { return "vibereal_" + strings.ReplaceAll(a.host, ":", "_") }
func (a *studio) session(w http.ResponseWriter, r *http.Request) {
	f, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "stream unavailable", 500)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	for {
		_, err := io.WriteString(w, ": studio\n\n")
		if err != nil {
			return
		}
		f.Flush()
		select {
		case <-r.Context().Done():
			return
		case <-time.After(20 * time.Second):
		}
	}
}
func (a *studio) entry() string { return fmt.Sprintf("http://%s/launch/%s", a.host, a.token) }
