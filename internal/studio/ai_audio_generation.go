package studioapp

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/coder/websocket"
)

const (
	aiAudioGenerationModel          = "gpt-realtime-2.1-mini"
	aiAudioGenerationMaxTextRunes   = 4000
	aiAudioGenerationMaxResponsePCM = 5_760_000 // 120 s of mono PCM16 at 24 kHz
	aiAudioGenerationSampleRate     = 24000
)

var aiAudioGenerationVoices = map[string]bool{
	"alloy": true, "ash": true, "ballad": true, "coral": true, "echo": true,
	"sage": true, "shimmer": true, "verse": true, "marin": true, "cedar": true,
}

type aiAudioGenerationRequest struct {
	Text  string `json:"text"`
	Voice string `json:"voice"`
}

type aiAudioGenerationResult struct {
	AudioWAV     string `json:"audioWav"`
	Model        string `json:"model"`
	Voice        string `json:"voice"`
	Creator      string `json:"creator"`
	CreationTool string `json:"creationTool"`
	SourceURL    string `json:"sourceUrl"`
	DurationMS   uint32 `json:"durationMs"`
}

// generateSpeech sends only user-authored narration text to OpenAI Realtime.
// The returned PCM16 stream is wrapped in a WAV container and validated with
// the same bounds used by project audio assets before the browser can save it.
func (a *remoteAI) generateSpeech(ctx context.Context, settings Settings, key, rawText, rawVoice string) (aiAudioGenerationResult, error) {
	if settings.Provider != "openai" || !isOfficialOpenAIEndpoint(settings.Endpoint) {
		return aiAudioGenerationResult{}, errors.New("AI 음성 생성은 공식 OpenAI Realtime 연결에서만 사용할 수 있습니다.")
	}
	text := strings.TrimSpace(rawText)
	if text == "" || utf8.RuneCountInString(text) > aiAudioGenerationMaxTextRunes {
		return aiAudioGenerationResult{}, fmt.Errorf("음성으로 만들 글을 1~%d자로 입력하세요.", aiAudioGenerationMaxTextRunes)
	}
	voice := strings.TrimSpace(rawVoice)
	if !aiAudioGenerationVoices[voice] {
		return aiAudioGenerationResult{}, errors.New("지원하는 OpenAI 음성 목소리를 선택하세요.")
	}
	if strings.TrimSpace(key) == "" {
		return aiAudioGenerationResult{}, errors.New("설정에서 OpenAI API 키를 입력해 주세요.")
	}
	endpoint, err := aiAudioRealtimeEndpoint(settings.Endpoint)
	if err != nil {
		return aiAudioGenerationResult{}, err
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
			return aiAudioGenerationResult{}, fmt.Errorf("OpenAI Realtime 서버가 연결을 거부했습니다 (HTTP %d). %s", response.StatusCode, providerStatusHint("/v1/realtime", response.StatusCode))
		}
		if generationContext.Err() != nil {
			return aiAudioGenerationResult{}, errors.New("AI 음성 요청이 시간 초과 또는 취소되었습니다.")
		}
		return aiAudioGenerationResult{}, errors.New("OpenAI Realtime 음성 서버에 연결할 수 없습니다.")
	}
	defer conn.Close(websocket.StatusNormalClosure, "voice generation complete")
	conn.SetReadLimit(1 << 20)

	if err := waitAIRealtimeEvent(generationContext, conn, "session.created"); err != nil {
		return aiAudioGenerationResult{}, err
	}
	if err := writeAIRealtimeEvent(generationContext, conn, map[string]any{
		"type": "session.update",
		"session": map[string]any{
			"type":              "realtime",
			"model":             aiAudioGenerationModel,
			"output_modalities": []string{"audio"},
			"instructions":      "Read the user's supplied text aloud exactly as written. Do not answer, paraphrase, add words, or omit any words. Use a clear natural narration voice.",
			"audio": map[string]any{"output": map[string]any{
				"format": map[string]any{"type": "audio/pcm", "rate": aiAudioGenerationSampleRate},
				"voice":  voice,
			}},
		},
	}); err != nil {
		return aiAudioGenerationResult{}, err
	}
	if err := waitAIRealtimeEvent(generationContext, conn, "session.updated"); err != nil {
		return aiAudioGenerationResult{}, err
	}
	if err := writeAIRealtimeEvent(generationContext, conn, map[string]any{
		"type": "conversation.item.create",
		"item": map[string]any{
			"type": "message", "role": "user",
			"content": []map[string]string{{"type": "input_text", "text": text}},
		},
	}); err != nil {
		return aiAudioGenerationResult{}, err
	}
	if err := writeAIRealtimeEvent(generationContext, conn, map[string]any{
		"type": "response.create", "response": map[string]any{"output_modalities": []string{"audio"}},
	}); err != nil {
		return aiAudioGenerationResult{}, err
	}
	var pcm bytes.Buffer
	for {
		_, raw, err := conn.Read(generationContext)
		if err != nil {
			if generationContext.Err() != nil {
				return aiAudioGenerationResult{}, errors.New("AI 음성 요청이 시간 초과 또는 취소되었습니다.")
			}
			return aiAudioGenerationResult{}, errors.New("OpenAI Realtime 응답을 끝까지 받지 못했습니다.")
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
			return aiAudioGenerationResult{}, errors.New("OpenAI Realtime 응답 형식을 읽지 못했습니다.")
		}
		switch event.Type {
		case "error":
			return aiAudioGenerationResult{}, safeAIRealtimeError(event.Error.Message)
		case "response.output_audio.delta":
			chunk, err := base64.StdEncoding.Strict().DecodeString(event.Delta)
			if err != nil || len(chunk) == 0 || len(chunk)%2 != 0 {
				return aiAudioGenerationResult{}, errors.New("OpenAI Realtime이 유효한 PCM16 오디오 조각을 반환하지 않았습니다.")
			}
			if pcm.Len()+len(chunk) > aiAudioGenerationMaxResponsePCM {
				return aiAudioGenerationResult{}, errors.New("생성된 음성이 WAV 8 MiB 제한을 넘었습니다.")
			}
			_, _ = pcm.Write(chunk)
		case "response.done":
			if event.Response.Status != "completed" {
				return aiAudioGenerationResult{}, errors.New("OpenAI Realtime이 음성 생성을 완료하지 못했습니다.")
			}
			if pcm.Len() == 0 {
				return aiAudioGenerationResult{}, errors.New("OpenAI Realtime이 음성을 반환하지 않았습니다.")
			}
			wav, err := pcm16MonoWAV(pcm.Bytes(), aiAudioGenerationSampleRate)
			if err != nil {
				return aiAudioGenerationResult{}, err
			}
			info, err := inspectProjectWAV(wav)
			if err != nil {
				return aiAudioGenerationResult{}, errors.New("생성한 WAV가 프로젝트 PCM 오디오 제한과 맞지 않습니다.")
			}
			return aiAudioGenerationResult{
				AudioWAV: base64.StdEncoding.EncodeToString(wav), Model: aiAudioGenerationModel, Voice: voice,
				Creator: "OpenAI", CreationTool: "OpenAI Realtime API · " + aiAudioGenerationModel + " · " + voice,
				SourceURL: "https://api.openai.com/v1/realtime?model=" + aiAudioGenerationModel, DurationMS: info.DurationMS,
			}, nil
		}
	}
}

func aiAudioRealtimeEndpoint(configured string) (string, error) {
	if !isOfficialOpenAIEndpoint(configured) {
		return "", errors.New("AI 음성 생성에는 공식 OpenAI Realtime 주소가 필요합니다.")
	}
	u, err := url.Parse(configured)
	if err != nil {
		return "", errors.New("OpenAI Realtime 주소를 확인하세요.")
	}
	u.Scheme = "wss"
	u.Path = strings.TrimRight(u.Path, "/") + "/realtime"
	query := u.Query()
	query.Set("model", aiAudioGenerationModel)
	u.RawQuery = query.Encode()
	return u.String(), nil
}

func writeAIRealtimeEvent(ctx context.Context, conn *websocket.Conn, event any) error {
	data, err := json.Marshal(event)
	if err != nil {
		return errors.New("OpenAI Realtime 요청을 만들지 못했습니다.")
	}
	if err := conn.Write(ctx, websocket.MessageText, data); err != nil {
		if ctx.Err() != nil {
			return errors.New("AI 음성 요청이 시간 초과 또는 취소되었습니다.")
		}
		return errors.New("OpenAI Realtime 요청을 보내지 못했습니다.")
	}
	return nil
}

func waitAIRealtimeEvent(ctx context.Context, conn *websocket.Conn, expected string) error {
	for {
		_, raw, err := conn.Read(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return errors.New("AI 음성 요청이 시간 초과 또는 취소되었습니다.")
			}
			return errors.New("OpenAI Realtime 세션을 준비하지 못했습니다.")
		}
		var event struct {
			Type  string `json:"type"`
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal(raw, &event); err != nil {
			return errors.New("OpenAI Realtime 세션 응답 형식을 읽지 못했습니다.")
		}
		if event.Type == "error" {
			return safeAIRealtimeError(event.Error.Message)
		}
		if event.Type == expected {
			return nil
		}
	}
}

func safeAIRealtimeError(message string) error {
	message = strings.TrimSpace(strings.Join(strings.Fields(message), " "))
	if message == "" {
		return errors.New("OpenAI Realtime이 음성을 생성하지 못했습니다. 요청과 제공자 상태를 확인하세요.")
	}
	runes := []rune(message)
	if len(runes) > 240 {
		message = string(runes[:240]) + "…"
	}
	return fmt.Errorf("OpenAI Realtime 음성 생성 실패: %s", message)
}

func pcm16MonoWAV(pcm []byte, sampleRate uint32) ([]byte, error) {
	if len(pcm) == 0 || len(pcm)%2 != 0 || sampleRate < 8000 || sampleRate > 48000 || len(pcm) > maxProjectAssetWAVFileBytes-44 {
		return nil, errors.New("생성된 PCM16 음성이 비어 있거나 WAV 한도를 넘었습니다.")
	}
	wav := make([]byte, 44+len(pcm))
	copy(wav[0:4], "RIFF")
	binary.LittleEndian.PutUint32(wav[4:8], uint32(len(wav)-8))
	copy(wav[8:16], "WAVEfmt ")
	binary.LittleEndian.PutUint32(wav[16:20], 16)
	binary.LittleEndian.PutUint16(wav[20:22], 1)
	binary.LittleEndian.PutUint16(wav[22:24], 1)
	binary.LittleEndian.PutUint32(wav[24:28], sampleRate)
	binary.LittleEndian.PutUint32(wav[28:32], sampleRate*2)
	binary.LittleEndian.PutUint16(wav[32:34], 2)
	binary.LittleEndian.PutUint16(wav[34:36], 16)
	copy(wav[36:40], "data")
	binary.LittleEndian.PutUint32(wav[40:44], uint32(len(pcm)))
	copy(wav[44:], pcm)
	return wav, nil
}

func (a *studio) generateAudioRoute(w http.ResponseWriter, r *http.Request) {
	ctx, done, release, ok := a.admitHTTPJob(w, r)
	if !ok {
		return
	}
	defer done()
	defer release()
	var request aiAudioGenerationRequest
	if !readSizedBody(w, r, &request, 16<<10) {
		return
	}
	settings, key, err := a.settings.forRequest()
	if err != nil {
		failure(w, http.StatusUnprocessableEntity, err)
		return
	}
	result, err := a.ai.generateSpeech(ctx, settings, key, request.Text, request.Voice)
	if err != nil {
		failure(w, http.StatusUnprocessableEntity, err)
		return
	}
	reply(w, http.StatusOK, result)
}
