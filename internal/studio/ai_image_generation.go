package studioapp

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"math"
	"net/http"
	"strings"
	"unicode/utf8"
)

const (
	aiImageGenerationModel          = "gpt-image-1"
	aiImageGenerationMaxPromptRunes = 4000
	aiImageGenerationMaxPNGBytes    = 4 << 20
	aiImageGenerationResponseLimit  = aiImageGenerationMaxPNGBytes*4/3 + 1<<20
	aiTextureSeamBlendPixels        = 16
)

const (
	aiTextureMapBaseColor      = "baseColor"
	aiTextureMapNormal         = "normal"
	aiTextureMapMetalRoughness = "metalRoughness"
)

type aiImageGenerationRequest struct {
	Prompt     string `json:"prompt"`
	TextureMap string `json:"textureMap,omitempty"`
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
func (a *remoteAI) generateImage(ctx context.Context, settings Settings, key, rawPrompt, textureMap string) (aiImageGenerationResult, error) {
	if settings.Provider != "openai" {
		return aiImageGenerationResult{}, errors.New("AI 이미지 생성은 현재 OpenAI 연결에서만 사용할 수 있습니다.")
	}
	prompt := strings.TrimSpace(rawPrompt)
	if prompt == "" || utf8.RuneCountInString(prompt) > aiImageGenerationMaxPromptRunes {
		return aiImageGenerationResult{}, fmt.Errorf("이미지 설명을 1~%d자로 입력하세요.", aiImageGenerationMaxPromptRunes)
	}
	if textureMap != "" {
		instruction, ok := aiTextureMapInstruction(textureMap)
		if !ok {
			return aiImageGenerationResult{}, errors.New("지원하지 않는 PBR 텍스처 종류입니다.")
		}
		prompt += "\n\n" + instruction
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
	if textureMap != "" {
		data, err = makeTextureEdgesTileable(data, textureMap)
		if err != nil {
			return aiImageGenerationResult{}, errors.New("PBR 텍스처 경계를 처리하지 못했습니다.")
		}
		if len(data) > aiImageGenerationMaxPNGBytes {
			return aiImageGenerationResult{}, errors.New("처리한 PBR PNG가 파일당 4 MiB 제한을 넘었습니다.")
		}
		encoded = base64.StdEncoding.EncodeToString(data)
	}
	creator := "OpenAI"
	tool := "OpenAI Images API · " + aiImageGenerationModel
	sourceURL := endpoint
	if !isOfficialOpenAIEndpoint(settings.Endpoint) {
		creator = "OpenAI 호환 이미지 서비스"
		tool = "OpenAI 호환 이미지 API · " + aiImageGenerationModel
		sourceURL = ""
	}
	return aiImageGenerationResult{
		PNG: encoded, Model: aiImageGenerationModel, Creator: creator,
		CreationTool: tool,
		SourceURL:    sourceURL, Width: config.Width, Height: config.Height,
	}, nil
}

func aiTextureMapInstruction(textureMap string) (string, bool) {
	switch textureMap {
	case aiTextureMapBaseColor:
		return "Create a square, seamless tileable game material base-color/albedo texture. Show only the flat surface color and fine material detail; do not include lighting, shadows, perspective, borders, text, objects, or a scene. The opposite edges must depict a continuous repeat. Keep the image suitable for sRGB base color.", true
	case aiTextureMapNormal:
		return "Create a square, seamless tileable tangent-space normal map for a game material, encoded in RGB with a neutral flat normal of approximately (128,128,255). Show surface direction data only, with no lighting, shadows, perspective, borders, text, objects, or a scene. The opposite edges must depict a continuous repeat.", true
	case aiTextureMapMetalRoughness:
		return "Create a square, seamless tileable packed metal-roughness data texture for a game material. Encode roughness in the green channel and metallic in the blue channel; red is unused. Treat green and blue as independent data values, not as a lit or shaded color image. Do not include perspective, borders, text, objects, or a scene. The opposite edges must depict a continuous repeat.", true
	default:
		return "", false
	}
}

// makeTextureEdgesTileable blends the opposing 16-pixel edge bands toward
// matching pairs. The outermost pixels become identical, so repeat sampling
// cannot reveal a color seam. Every normal-map pixel is normalized afterward.
func makeTextureEdgesTileable(data []byte, textureMap string) ([]byte, error) {
	if _, ok := aiTextureMapInstruction(textureMap); !ok {
		return nil, errors.New("unsupported texture map")
	}
	source, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	bounds := source.Bounds()
	canvas := image.NewNRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(canvas, canvas.Bounds(), source, bounds.Min, draw.Src)
	width, height := canvas.Bounds().Dx(), canvas.Bounds().Dy()
	widthBand := min(aiTextureSeamBlendPixels, width/2)
	for depth := 0; depth < widthBand; depth++ {
		weight := textureSeamBlendWeight(depth, widthBand)
		for y := 0; y < height; y++ {
			left, right := canvas.NRGBAAt(depth, y), canvas.NRGBAAt(width-1-depth, y)
			canvas.SetNRGBA(depth, y, blendTexturePair(left, right, weight, textureMap))
			canvas.SetNRGBA(width-1-depth, y, blendTexturePair(right, left, weight, textureMap))
		}
	}
	heightBand := min(aiTextureSeamBlendPixels, height/2)
	for depth := 0; depth < heightBand; depth++ {
		weight := textureSeamBlendWeight(depth, heightBand)
		for x := 0; x < width; x++ {
			top, bottom := canvas.NRGBAAt(x, depth), canvas.NRGBAAt(x, height-1-depth)
			canvas.SetNRGBA(x, depth, blendTexturePair(top, bottom, weight, textureMap))
			canvas.SetNRGBA(x, height-1-depth, blendTexturePair(bottom, top, weight, textureMap))
		}
	}
	if textureMap == aiTextureMapNormal {
		for y := 0; y < height; y++ {
			for x := 0; x < width; x++ {
				canvas.SetNRGBA(x, y, normalizeTextureNormal(canvas.NRGBAAt(x, y)))
			}
		}
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, canvas); err != nil {
		return nil, err
	}
	return encoded.Bytes(), nil
}

func textureSeamBlendWeight(depth, bandWidth int) float64 {
	if bandWidth <= 1 {
		return 1
	}
	return 1 - float64(depth)/float64(bandWidth-1)
}

func blendTexturePair(source, opposite color.NRGBA, weight float64, textureMap string) color.NRGBA {
	blend := func(a, b uint8, srgb bool) uint8 {
		av, bv := float64(a)/255, float64(b)/255
		if srgb {
			av, bv = srgbToLinear(av), srgbToLinear(bv)
		}
		value := av*(1-weight) + (av+bv)*0.5*weight
		if srgb {
			value = linearToSRGB(value)
		}
		return uint8(math.Round(value * 255))
	}
	srgb := textureMap == aiTextureMapBaseColor
	result := color.NRGBA{R: blend(source.R, opposite.R, srgb), G: blend(source.G, opposite.G, srgb), B: blend(source.B, opposite.B, srgb), A: blend(source.A, opposite.A, false)}
	if textureMap == aiTextureMapNormal {
		result = normalizeTextureNormal(result)
	}
	return result
}

func normalizeTextureNormal(pixel color.NRGBA) color.NRGBA {
	x, y, z := float64(pixel.R)/127.5-1, float64(pixel.G)/127.5-1, float64(pixel.B)/127.5-1
	length := math.Sqrt(x*x + y*y + z*z)
	if length < 0.05 {
		pixel.R, pixel.G, pixel.B = 128, 128, 255
		return pixel
	}
	pixel.R = uint8(math.Round((x/length + 1) * 127.5))
	pixel.G = uint8(math.Round((y/length + 1) * 127.5))
	pixel.B = uint8(math.Round((z/length + 1) * 127.5))
	return pixel
}

func srgbToLinear(value float64) float64 {
	if value <= 0.04045 {
		return value / 12.92
	}
	return math.Pow((value+0.055)/1.055, 2.4)
}

func linearToSRGB(value float64) float64 {
	if value <= 0.0031308 {
		return value * 12.92
	}
	return 1.055*math.Pow(value, 1/2.4) - 0.055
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
	result, err := a.ai.generateImage(ctx, settings, key, request.Prompt, request.TextureMap)
	if err != nil {
		failure(w, http.StatusUnprocessableEntity, err)
		return
	}
	reply(w, http.StatusOK, result)
}
