package studioapp

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/coder/websocket"
)

const aiSoundEffectGenerationMaxPromptRunes = 2000

type aiSoundEffectGenerationRequest struct {
	Description string `json:"description"`
}

type aiSoundEffectGenerationResult struct {
	AudioWAV     string `json:"audioWav"`
	Model        string `json:"model"`
	Creator      string `json:"creator"`
	CreationTool string `json:"creationTool"`
	SourceURL    string `json:"sourceUrl"`
	DurationMS   uint32 `json:"durationMs"`
}

// generateSoundEffect sends only the user-authored sound description to the
// official OpenAI Realtime endpoint. Project and scene data never enter this
// request. The bounded PCM output is wrapped and validated as a project WAV.
func (a *remoteAI) generateSoundEffect(ctx context.Context, settings Settings, key, rawDescription string) (aiSoundEffectGenerationResult, error) {
	if settings.Provider != "openai" || !isOfficialOpenAIEndpoint(settings.Endpoint) {
		return aiSoundEffectGenerationResult{}, errors.New("AI 효과음 생성은 공식 OpenAI Realtime 연결에서만 사용할 수 있습니다.")
	}
	description := strings.TrimSpace(rawDescription)
	if description == "" || utf8.RuneCountInString(description) > aiSoundEffectGenerationMaxPromptRunes {
		return aiSoundEffectGenerationResult{}, fmt.Errorf("효과음 설명을 1~%d자로 입력하세요.", aiSoundEffectGenerationMaxPromptRunes)
	}
	if strings.TrimSpace(key) == "" {
		return aiSoundEffectGenerationResult{}, errors.New("설정에서 OpenAI API 키를 입력해 주세요.")
	}
	endpoint, err := aiAudioRealtimeEndpoint(settings.Endpoint)
	if err != nil {
		return aiSoundEffectGenerationResult{}, err
	}
	generationContext, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	header := http.Header{"Authorization": []string{"Bearer " + key}}
	dial := a.realtimeDial
	if dial == nil {
		dial = func(ctx context.Context, endpoint string, header http.Header) (*websocket.Conn, *http.Response, error) {
			return websocket.Dial(ctx, endpoint, &websocket.DialOptions{HTTPHeader: header})
		}
	}
	conn, response, err := dial(generationContext, endpoint, header)
	if err != nil {
		if response != nil && response.StatusCode >= 400 {
			return aiSoundEffectGenerationResult{}, fmt.Errorf("OpenAI Realtime 서버가 연결을 거부했습니다 (HTTP %d). %s", response.StatusCode, providerStatusHint("/v1/realtime", response.StatusCode))
		}
		if generationContext.Err() != nil {
			return aiSoundEffectGenerationResult{}, errors.New("AI 효과음 요청이 시간 초과 또는 취소되었습니다.")
		}
		return aiSoundEffectGenerationResult{}, errors.New("OpenAI Realtime 효과음 서버에 연결할 수 없습니다.")
	}
	defer conn.Close(websocket.StatusNormalClosure, "sound effect generation complete")
	conn.SetReadLimit(1 << 20)

	if err := waitAIRealtimeEvent(generationContext, conn, "session.created"); err != nil {
		return aiSoundEffectGenerationResult{}, err
	}
	if err := writeAIRealtimeEvent(generationContext, conn, map[string]any{
		"type": "session.update",
		"session": map[string]any{
			"type":              "realtime",
			"model":             aiAudioGenerationModel,
			"output_modalities": []string{"audio"},
			"instructions":      "Generate only one game sound effect matching the user's description. Do not speak, narrate, sing, or add music. Output the sound effect only.",
			"audio": map[string]any{"output": map[string]any{
				"format": map[string]any{"type": "audio/pcm", "rate": aiAudioGenerationSampleRate},
				"voice":  "marin",
			}},
		},
	}); err != nil {
		return aiSoundEffectGenerationResult{}, err
	}
	if err := waitAIRealtimeEvent(generationContext, conn, "session.updated"); err != nil {
		return aiSoundEffectGenerationResult{}, err
	}
	if err := writeAIRealtimeEvent(generationContext, conn, map[string]any{
		"type": "conversation.item.create",
		"item": map[string]any{
			"type": "message", "role": "user",
			"content": []map[string]string{{"type": "input_text", "text": description}},
		},
	}); err != nil {
		return aiSoundEffectGenerationResult{}, err
	}
	if err := writeAIRealtimeEvent(generationContext, conn, map[string]any{
		"type": "response.create", "response": map[string]any{"output_modalities": []string{"audio"}},
	}); err != nil {
		return aiSoundEffectGenerationResult{}, err
	}
	var pcm bytes.Buffer
	for {
		_, raw, err := conn.Read(generationContext)
		if err != nil {
			if generationContext.Err() != nil {
				return aiSoundEffectGenerationResult{}, errors.New("AI 효과음 요청이 시간 초과 또는 취소되었습니다.")
			}
			return aiSoundEffectGenerationResult{}, errors.New("OpenAI Realtime 효과음 응답을 끝까지 받지 못했습니다.")
		}
		var event struct {
			Type  string `json:"type"`
			Delta string `json:"delta"`
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
			Response struct {
				Status string `json:"status"`
			} `json:"response"`
		}
		if err := json.Unmarshal(raw, &event); err != nil {
			return aiSoundEffectGenerationResult{}, errors.New("OpenAI Realtime 효과음 응답 형식을 읽지 못했습니다.")
		}
		switch event.Type {
		case "error":
			return aiSoundEffectGenerationResult{}, safeAIRealtimeError(event.Error.Message)
		case "response.output_audio.delta":
			chunk, err := base64.StdEncoding.Strict().DecodeString(event.Delta)
			if err != nil || len(chunk) == 0 || len(chunk)%2 != 0 {
				return aiSoundEffectGenerationResult{}, errors.New("OpenAI Realtime이 유효한 PCM16 효과음을 반환하지 않았습니다.")
			}
			if pcm.Len()+len(chunk) > aiAudioGenerationMaxResponsePCM {
				return aiSoundEffectGenerationResult{}, errors.New("생성한 효과음이 WAV 8 MiB 제한을 넘었습니다.")
			}
			_, _ = pcm.Write(chunk)
		case "response.done":
			if event.Response.Status != "completed" {
				return aiSoundEffectGenerationResult{}, errors.New("OpenAI Realtime이 효과음 생성을 완료하지 못했습니다.")
			}
			if pcm.Len() == 0 {
				return aiSoundEffectGenerationResult{}, errors.New("OpenAI Realtime이 효과음을 반환하지 않았습니다.")
			}
			wav, err := pcm16MonoWAV(pcm.Bytes(), aiAudioGenerationSampleRate)
			if err != nil {
				return aiSoundEffectGenerationResult{}, err
			}
			info, err := inspectProjectWAV(wav)
			if err != nil {
				return aiSoundEffectGenerationResult{}, errors.New("생성한 WAV가 프로젝트 PCM 오디오 제한과 맞지 않습니다.")
			}
			return aiSoundEffectGenerationResult{
				AudioWAV: base64.StdEncoding.EncodeToString(wav), Model: aiAudioGenerationModel,
				Creator: "OpenAI", CreationTool: "OpenAI Realtime API · " + aiAudioGenerationModel + " · sound effect generation",
				SourceURL: "https://api.openai.com/v1/realtime?model=" + aiAudioGenerationModel, DurationMS: info.DurationMS,
			}, nil
		}
	}
}

func (a *studio) generateSoundEffectRoute(w http.ResponseWriter, r *http.Request) {
	ctx, done, release, ok := a.admitHTTPJob(w, r)
	if !ok {
		return
	}
	defer done()
	defer release()
	var request aiSoundEffectGenerationRequest
	if !readSizedBody(w, r, &request, 16<<10) {
		return
	}
	settings, key, err := a.settings.forRequest()
	if err != nil {
		failure(w, http.StatusUnprocessableEntity, err)
		return
	}
	result, err := a.ai.generateSoundEffect(ctx, settings, key, request.Description)
	if err != nil {
		failure(w, http.StatusUnprocessableEntity, err)
		return
	}
	reply(w, http.StatusOK, result)
}
