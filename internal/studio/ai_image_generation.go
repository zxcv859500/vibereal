package studioapp

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"io"
	"net/http"
	"strings"
	"unicode/utf8"
)

const (
	aiImageGenerationModel          = "gpt-image-1"
	aiImageGenerationMaxPromptRunes = 4000
	aiImageGenerationMaxPNGBytes    = 4 << 20
	aiImageGenerationResponseLimit  = aiImageGenerationMaxPNGBytes*4/3 + 1<<20
)

type aiImageGenerationRequest struct {
	Prompt string `json:"prompt"`
}

type aiImageGenerationResult struct {
	PNG          string `json:"png"`
	Model        string `json:"model"`
	Creator      string `json:"creator"`
	CreationTool string `json:"creationTool"`
	SourceURL    string `json:"sourceUrl"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
}

// generateImage uses the configured OpenAI endpoint and key, but does not send
// project data or add the result to the project. The caller can preview it and
// commit it through the ordinary project asset save path.
func (a *remoteAI) generateImage(ctx context.Context, settings Settings, key, rawPrompt string) (aiImageGenerationResult, error) {
	if settings.Provider != "openai" {
		return aiImageGenerationResult{}, errors.New("AI 이미지 생성은 현재 OpenAI 연결에서만 사용할 수 있습니다.")
	}
	prompt := strings.TrimSpace(rawPrompt)
	if prompt == "" || utf8.RuneCountInString(prompt) > aiImageGenerationMaxPromptRunes {
		return aiImageGenerationResult{}, fmt.Errorf("이미지 설명을 1~%d자로 입력하세요.", aiImageGenerationMaxPromptRunes)
	}
	endpoint := strings.TrimRight(settings.Endpoint, "/") + "/images/generations"
	payload := map[string]any{
		"model": aiImageGenerationModel, "prompt": prompt,
		"size": "1024x1024", "quality": "medium", "output_format": "png", "n": 1,
	}
	encoded, err := a.callImageGeneration(ctx, endpoint, key, payload)
	if err != nil {
		return aiImageGenerationResult{}, err
	}
	data, err := base64.StdEncoding.Strict().DecodeString(encoded)
	if err != nil || len(data) == 0 || len(data) > aiImageGenerationMaxPNGBytes {
		return aiImageGenerationResult{}, errors.New("생성된 PNG가 파일당 4 MiB 제한을 넘거나 base64 형식이 잘못되었습니다.")
	}
	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width < 1 || config.Height < 1 || config.Width > 2048 || config.Height > 2048 {
		return aiImageGenerationResult{}, errors.New("생성된 이미지가 유효한 2048×2048 이하 PNG가 아닙니다.")
	}
	if _, err := png.Decode(bytes.NewReader(data)); err != nil {
		return aiImageGenerationResult{}, errors.New("생성된 PNG 픽셀 데이터를 읽지 못했습니다.")
	}
	creator := "OpenAI"
	tool := "OpenAI Images API · " + aiImageGenerationModel
	if !isOfficialOpenAIEndpoint(settings.Endpoint) {
		creator = "OpenAI 호환 이미지 서비스"
		tool = "OpenAI 호환 이미지 API · " + aiImageGenerationModel
	}
	return aiImageGenerationResult{
		PNG: encoded, Model: aiImageGenerationModel, Creator: creator,
		CreationTool: tool,
		SourceURL:    endpoint, Width: config.Width, Height: config.Height,
	}, nil
}

func (a *remoteAI) callImageGeneration(ctx context.Context, endpoint, key string, payload any) (string, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return "", errors.New("이미지 생성 요청을 만들지 못했습니다.")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return "", errors.New("OpenAI 이미지 서버 주소를 확인하세요.")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := a.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return "", errors.New("이미지 생성 요청이 중단되었습니다.")
		}
		return "", errors.New("이미지 서버에 연결할 수 없거나 응답 시간이 초과되었습니다.")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		hint := providerStatusHint(req.URL.Path, resp.StatusCode)
		return "", fmt.Errorf("이미지 서버가 요청을 처리하지 못했습니다 (HTTP %d). %s", resp.StatusCode, hint)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, aiImageGenerationResponseLimit+1))
	if err != nil || len(raw) > aiImageGenerationResponseLimit {
		return "", errors.New("이미지 서버 응답이 프로젝트 이미지 크기 제한을 넘었습니다.")
	}
	var response struct {
		Data []struct {
			B64JSON string `json:"b64_json"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &response); err != nil || len(response.Data) != 1 || response.Data[0].B64JSON == "" {
		return "", errors.New("이미지 서버가 PNG 결과를 반환하지 않았습니다.")
	}
	return response.Data[0].B64JSON, nil
}

func (a *studio) generateImageRoute(w http.ResponseWriter, r *http.Request) {
	ctx, done, release, ok := a.admitHTTPJob(w, r)
	if !ok {
		return
	}
	defer done()
	defer release()
	var request aiImageGenerationRequest
	if !readSizedBody(w, r, &request, 16<<10) {
		return
	}
	settings, key, err := a.settings.forRequest()
	if err != nil {
		failure(w, http.StatusUnprocessableEntity, err)
		return
	}
	result, err := a.ai.generateImage(ctx, settings, key, request.Prompt)
	if err != nil {
		failure(w, http.StatusUnprocessableEntity, err)
		return
	}
	reply(w, http.StatusOK, result)
}
