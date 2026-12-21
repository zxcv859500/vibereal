package studioapp

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	aiSoundEffectGenerationModel          = "eleven_text_to_sound_v2"
	aiSoundEffectGenerationEndpoint       = "https://api.elevenlabs.io/v1/sound-generation?output_format=wav_24000"
	aiSoundEffectGenerationMaxPromptRunes = 2000
	aiSoundEffectGenerationMaxDuration    = 30
)

type aiSoundEffectGenerationRequest struct {
	Description     string  `json:"description"`
	DurationSeconds float64 `json:"durationSeconds,omitempty"`
}

type aiSoundEffectGenerationResult struct {
	AudioWAV     string `json:"audioWav"`
	Model        string `json:"model"`
	Creator      string `json:"creator"`
	CreationTool string `json:"creationTool"`
	SourceURL    string `json:"sourceUrl"`
	DurationMS   uint32 `json:"durationMs"`
}

type elevenLabsSoundGenerationRequest struct {
	Text            string   `json:"text"`
	Loop            bool     `json:"loop"`
	DurationSeconds *float64 `json:"duration_seconds,omitempty"`
	PromptInfluence float64  `json:"prompt_influence"`
	ModelID         string   `json:"model_id"`
}

// generateSoundEffect sends only the user's description to ElevenLabs' official
// text-to-sound-effects API. The returned WAV is bounded and validated with
// the same project audio contract used by imported assets.
func (a *remoteAI) generateSoundEffect(ctx context.Context, key, rawDescription string, durationSeconds float64) (aiSoundEffectGenerationResult, error) {
	description := strings.TrimSpace(rawDescription)
	if description == "" || utf8.RuneCountInString(description) > aiSoundEffectGenerationMaxPromptRunes {
		return aiSoundEffectGenerationResult{}, fmt.Errorf("효과음 설명을 1~%d자로 입력하세요.", aiSoundEffectGenerationMaxPromptRunes)
	}
	if strings.TrimSpace(key) == "" {
		return aiSoundEffectGenerationResult{}, errors.New("AI 효과음 설정에서 ElevenLabs API 키를 저장해 주세요.")
	}
	if durationSeconds != 0 && (durationSeconds < 0.5 || durationSeconds > aiSoundEffectGenerationMaxDuration) {
		return aiSoundEffectGenerationResult{}, fmt.Errorf("효과음 길이는 0.5~%d초 또는 자동으로 설정하세요.", aiSoundEffectGenerationMaxDuration)
	}
	var duration *float64
	if durationSeconds != 0 {
		duration = &durationSeconds
	}
	payload, err := json.Marshal(elevenLabsSoundGenerationRequest{
		Text: description, Loop: false, DurationSeconds: duration, PromptInfluence: 0.3, ModelID: aiSoundEffectGenerationModel,
	})
	if err != nil {
		return aiSoundEffectGenerationResult{}, errors.New("효과음 요청을 만들지 못했습니다.")
	}
	generationContext, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(generationContext, http.MethodPost, aiSoundEffectGenerationEndpoint, bytes.NewReader(payload))
	if err != nil {
		return aiSoundEffectGenerationResult{}, errors.New("ElevenLabs 효과음 주소를 확인하지 못했습니다.")
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "audio/wav")
	request.Header.Set("xi-api-key", key)
	client := a.client
	if client == nil {
		client = newRemote().client
	}
	response, err := client.Do(request)
	if err != nil {
		if generationContext.Err() != nil {
			return aiSoundEffectGenerationResult{}, errors.New("AI 효과음 요청이 시간 초과 또는 취소되었습니다.")
		}
		return aiSoundEffectGenerationResult{}, errors.New("ElevenLabs 효과음 서버에 연결할 수 없습니다.")
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return aiSoundEffectGenerationResult{}, fmt.Errorf("ElevenLabs 효과음 생성이 실패했습니다 (HTTP %d). %s", response.StatusCode, providerStatusHint("/v1/sound-generation", response.StatusCode))
	}
	wav, err := io.ReadAll(io.LimitReader(response.Body, maxProjectAssetWAVFileBytes+1))
	if err != nil {
		return aiSoundEffectGenerationResult{}, errors.New("ElevenLabs 효과음 응답을 읽지 못했습니다.")
	}
	if len(wav) > maxProjectAssetWAVFileBytes {
		return aiSoundEffectGenerationResult{}, errors.New("생성한 효과음이 프로젝트 WAV 8 MiB 제한을 넘었습니다.")
	}
	info, err := inspectProjectWAV(wav)
	if err != nil || info.DurationMS > aiSoundEffectGenerationMaxDuration*1000 {
		return aiSoundEffectGenerationResult{}, errors.New("ElevenLabs WAV가 프로젝트 PCM 오디오 형식이나 30초 길이 제한과 맞지 않습니다.")
	}
	return aiSoundEffectGenerationResult{
		AudioWAV: base64Audio(wav), Model: aiSoundEffectGenerationModel,
		Creator: "ElevenLabs", CreationTool: "ElevenLabs Sound Generation API · " + aiSoundEffectGenerationModel,
		SourceURL: aiSoundEffectGenerationEndpoint, DurationMS: info.DurationMS,
	}, nil
}

func base64Audio(wav []byte) string {
	return base64.StdEncoding.EncodeToString(wav)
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
	key, err := a.settings.soundEffectAPIKey()
	if err != nil {
		failure(w, http.StatusUnprocessableEntity, err)
		return
	}
	result, err := a.ai.generateSoundEffect(ctx, key, request.Description, request.DurationSeconds)
	if err != nil {
		failure(w, http.StatusUnprocessableEntity, err)
		return
	}
	reply(w, http.StatusOK, result)
}
