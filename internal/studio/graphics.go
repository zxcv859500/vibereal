package studioapp

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"mime"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"vibereal.studio/editor/native/bin"
)

type gpuOption struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}
type gpuSetting struct {
	Backend string `json:"backend"`
}
type gpuState struct {
	gpuSetting
	Platform               string      `json:"platform"`
	Available              []gpuOption `json:"available"`
	Message                string      `json:"message"`
	PreviewProtocolVersion int         `json:"previewProtocolVersion"`
}

const (
	nativeFrameVersion     = float32(2)
	nativeFrameHeaderBytes = 33 * 4
	nativeFrameVertexBytes = 13 * 4
	nativeFrameMaxVertices = 600000
)

func gpuOptions(platform string) []gpuOption {
	options := []gpuOption{{"auto", "자동"}}
	switch platform {
	case "darwin":
		if nativebin.MetalAvailable() {
			options = append(options, gpuOption{"metal", "Metal"})
		}
	case "windows":
		options = append(options, gpuOption{"d3d11", "Direct3D 11"})
	default:
		return options
	}
	return append(options, gpuOption{"opengl", "OpenGL"})
}
func supportsGPU(platform, id string) bool {
	for _, opt := range gpuOptions(platform) {
		if opt.ID == id {
			return true
		}
	}
	return false
}
func readGPU(dir string) string {
	var s gpuSetting
	b, err := os.ReadFile(filepath.Join(dir, "graphics.json"))
	if err != nil || json.Unmarshal(b, &s) != nil || !supportsGPU(runtime.GOOS, s.Backend) {
		return "auto"
	}
	return s.Backend
}
func gpuPublic(dir, message string) gpuState {
	return gpuState{gpuSetting{readGPU(dir)}, runtime.GOOS, gpuOptions(runtime.GOOS), message, nativebin.PreviewProtocolVersion()}
}
func (a *studio) graphicsRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/graphics", func(w http.ResponseWriter, r *http.Request) {
		reply(w, 200, gpuPublic(a.dir, ""))
	})
	mux.HandleFunc("PUT /api/graphics", func(w http.ResponseWriter, r *http.Request) {
		var next gpuSetting
		if !readBody(w, r, &next) {
			return
		}
		if !supportsGPU(runtime.GOOS, next.Backend) {
			failure(w, 400, errors.New("이 플랫폼에서 지원하는 그래픽 API를 선택하세요."))
			return
		}
		a.graphicsMu.Lock()
		defer a.graphicsMu.Unlock()
		if readGPU(a.dir) == next.Backend {
			reply(w, 200, gpuPublic(a.dir, "이미 저장된 그래픽 설정입니다."))
			return
		}
		if err := writeJSONFile(filepath.Join(a.dir, "graphics.json"), next); err != nil {
			failure(w, 500, errors.New("그래픽 설정을 저장할 수 없습니다."))
			return
		}
		msg := "그래픽 설정을 저장했습니다."
		reply(w, 200, gpuPublic(a.dir, msg))
	})
	mux.HandleFunc("POST /api/preview", func(w http.ResponseWriter, r *http.Request) {
		backend := r.URL.Query().Get("backend")
		if !supportsGPU(runtime.GOOS, backend) {
			failure(w, 400, errors.New("네이티브 뷰포트의 그래픽 API를 선택하세요."))
			return
		}
		if t, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); t != "application/octet-stream" {
			failure(w, 415, errors.New("장면 메시 데이터가 필요합니다."))
			return
		}
		select {
		case a.previewSlots <- struct{}{}:
		default:
			failure(w, 429, errors.New("열려 있는 네이티브 뷰포트를 닫은 뒤 다시 시도하세요."))
			return
		}
		b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, nativeFrameHeaderBytes+nativeFrameMaxVertices*nativeFrameVertexBytes))
		if err != nil || !validFrame(b, nativebin.PreviewProtocolVersion()) {
			<-a.previewSlots
			failure(w, 400, errors.New("장면 메시가 비어 있거나 뷰포트 한도(삼각형 200,000개)를 넘었습니다."))
			return
		}
		message, err := a.startPreview(r.Context(), backend, b)
		if err != nil {
			failure(w, 422, err)
			return
		}
		reply(w, 200, map[string]string{"message": message})
	})
}
func validFrame(b []byte, version int) bool {
	if version == 1 {
		return validLegacyFrame(b)
	}
	if version != int(nativeFrameVersion) {
		return false
	}
	if len(b) < nativeFrameHeaderBytes || (len(b)-nativeFrameHeaderBytes)%(3*nativeFrameVertexBytes) != 0 {
		return false
	}
	for i := 0; i < len(b); i += 4 {
		bits := binary.LittleEndian.Uint32(b[i : i+4])
		if bits&0x7f800000 == 0x7f800000 {
			return false
		}
	}
	if math.Float32frombits(binary.LittleEndian.Uint32(b[32*4:33*4])) != nativeFrameVersion {
		return false
	}
	vertexCount := (len(b) - nativeFrameHeaderBytes) / nativeFrameVertexBytes
	if vertexCount < 3 || vertexCount > nativeFrameMaxVertices {
		return false
	}
	for offset := nativeFrameHeaderBytes; offset < len(b); offset += nativeFrameVertexBytes {
		value := func(index int) float32 {
			return math.Float32frombits(binary.LittleEndian.Uint32(b[offset+index*4 : offset+(index+1)*4]))
		}
		roughness, metalness, pbr, fog := value(9), value(10), value(11), value(12)
		if roughness < 0 || roughness > 1 || metalness < 0 || metalness > 1 || (pbr != 0 && pbr != 1) || fog < 0 || fog > 1 {
			return false
		}
		if pbr == 1 {
			normalLengthSq := value(6)*value(6) + value(7)*value(7) + value(8)*value(8)
			if normalLengthSq < 0.8 || normalLengthSq > 1.2 || math.IsInf(float64(normalLengthSq), 0) {
				return false
			}
		}
	}
	return true
}

func validLegacyFrame(b []byte) bool {
	if len(b) < 64 {
		return false
	}
	n := len(b) - 64
	if n%72 == 12 {
		n -= 12
	}
	if n < 72 || n%72 != 0 || n > nativeFrameMaxVertices*24 {
		return false
	}
	for i := 0; i < len(b); i += 4 {
		bits := binary.LittleEndian.Uint32(b[i : i+4])
		if bits&0x7f800000 == 0x7f800000 {
			return false
		}
	}
	return true
}
func nativeBackend(request string) string {
	if request != "auto" {
		return request
	}
	if runtime.GOOS == "windows" {
		return "d3d11"
	}
	if nativebin.MetalAvailable() {
		return "metal"
	}
	return "opengl"
}

// The child receives renderer-owned geometry. The app never accepts an executable path from a client.
func (a *studio) startPreview(ctx context.Context, selection string, data []byte) (string, error) {
	backend := nativeBackend(selection)
	dir, err := os.MkdirTemp(a.dir, "viewport-*")
	if err != nil {
		<-a.previewSlots
		return "", errors.New("뷰포트 작업 폴더를 만들 수 없습니다.")
	}
	binName := backend
	if runtime.GOOS == "windows" {
		binName += ".exe"
	}
	viewer, err := nativebin.Read(binName)
	binaryPath := filepath.Join(dir, binName)
	if err == nil {
		err = os.WriteFile(binaryPath, viewer, 0700)
	}
	if err == nil {
		err = os.WriteFile(filepath.Join(dir, "frame.bin"), data, 0600)
	}
	if err != nil {
		os.RemoveAll(dir)
		<-a.previewSlots
		return "", errors.New("내장 네이티브 렌더러를 준비하지 못했습니다.")
	}
	// The scratch directory belongs exclusively to the newly created viewer.
	cmd := exec.Command(binaryPath)
	cmd.Dir = dir
	if err := cmd.Start(); err != nil {
		os.RemoveAll(dir)
		<-a.previewSlots
		return "", errors.New("네이티브 렌더러를 시작하지 못했습니다.")
	}
	done := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		os.RemoveAll(dir)
		<-a.previewSlots
		close(done)
	}()
	ticker := time.NewTicker(80 * time.Millisecond)
	defer ticker.Stop()
	deadline := time.NewTimer(25 * time.Second)
	defer deadline.Stop()
	for {
		select {
		case <-ctx.Done():
			_ = cmd.Process.Kill()
			return "", ctx.Err()
		case <-deadline.C:
			_ = cmd.Process.Kill()
			return "", errors.New("네이티브 뷰포트가 시간 안에 첫 프레임을 그리지 못했습니다.")
		case <-done:
			return "", errors.New("그래픽 장치 또는 셰이더를 초기화하지 못했습니다. 다른 API를 선택하세요.")
		case <-ticker.C:
			if b, err := os.ReadFile(filepath.Join(dir, "ready")); err == nil {
				fields := strings.Split(strings.TrimSpace(string(b)), "\n")
				if len(fields) == 2 {
					return fmt.Sprintf("%s 네이티브 뷰포트에서 삼각형 %s개를 그렸습니다.", fields[0], fields[1]), nil
				}
			}
		}
	}
}
