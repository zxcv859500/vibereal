package enginehost

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"time"
	"vibereal.studio/editor/internal/enginewire"
)

const diagnosticVersion = 1

func (h *Host) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/runtime/start", h.handleStart)
	mux.HandleFunc("POST /api/runtime/input", h.handleInput)
	mux.HandleFunc("GET /api/runtime/events", h.handleEvents)
	mux.HandleFunc("POST /api/runtime/stop", h.handleStop)
}

func respond(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func fail(w http.ResponseWriter, status int, message string) {
	respond(w, status, map[string]string{"error": message})
}

func read(w http.ResponseWriter, r *http.Request, limit int64, value any) bool {
	if media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); media != "application/json" {
		fail(w, http.StatusUnsupportedMediaType, "JSON 요청이 필요합니다.")
		return false
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	if d.Decode(value) != nil || d.Decode(new(json.RawMessage)) != io.EOF {
		fail(w, http.StatusBadRequest, "요청의 형식과 크기를 확인하세요.")
		return false
	}
	return true
}

func (h *Host) handleStart(w http.ResponseWriter, r *http.Request) {
	var in startMessage
	if !read(w, r, enginewire.MaxStartBytes, &in) {
		return
	}
	if in.Version != diagnosticVersion || len(in.Scene) == 0 || in.Scene[0] != '{' {
		fail(w, http.StatusBadRequest, "엔진 버전과 장면 데이터를 확인하세요.")
		return
	}
	id, err := h.StartWithProjectVersion(in.Scene, in.Colliders, in.ProjectFunctions, in.AuthoringProjectVersion)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, errCapacity) {
			status = http.StatusServiceUnavailable
		}
		fail(w, status, err.Error())
		return
	}
	respond(w, http.StatusCreated, map[string]any{"version": diagnosticVersion, "id": id})
}

func (h *Host) handleInput(w http.ResponseWriter, r *http.Request) {
	var in Input
	if !read(w, r, enginewire.MaxInputBytes, &in) {
		return
	}
	if err := h.Input(r.URL.Query().Get("id"), in); err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, errClosed) {
			status = http.StatusNotFound
		}
		fail(w, status, err.Error())
		return
	}
	respond(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *Host) handleEvents(w http.ResponseWriter, r *http.Request) {
	stream, err := h.Subscribe(r.URL.Query().Get("id"))
	if err != nil {
		fail(w, http.StatusNotFound, err.Error())
		return
	}
	defer stream.Close()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	controller := http.NewResponseController(w)
	if _, err := io.WriteString(w, ": connected\n\n"); err != nil || controller.Flush() != nil {
		return
	}
	for {
		data, err := stream.Next(r.Context())
		if err != nil {
			return
		}
		var legacy packet
		if json.Unmarshal(data, &legacy) != nil {
			return
		}
		legacy.Version = diagnosticVersion
		data, err = json.Marshal(legacy)
		if err != nil {
			return
		}
		_ = controller.SetWriteDeadline(time.Now().Add(3 * time.Second))
		if _, err := io.WriteString(w, "data: "); err != nil {
			return
		}
		if _, err := w.Write(data); err != nil {
			return
		}
		if _, err := io.WriteString(w, "\n\n"); err != nil || controller.Flush() != nil {
			return
		}
		_ = controller.SetWriteDeadline(time.Time{})
	}
}

func (h *Host) handleStop(w http.ResponseWriter, r *http.Request) {
	var in struct{}
	if !read(w, r, 2048, &in) {
		return
	}
	h.Stop(r.URL.Query().Get("id"))
	respond(w, http.StatusOK, map[string]bool{"ok": true})
}
