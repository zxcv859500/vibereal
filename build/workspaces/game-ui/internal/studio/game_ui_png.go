package studioapp

import (
	"fmt"
	"unicode/utf8"
	"vibereal.studio/editor/internal/gameuipng"
)

type gameUIImageInfo = gameuipng.Info

func inspectGameUIPNG(encoded string) (gameUIImageInfo, error) { return gameuipng.Inspect(encoded) }

func gameUIImageMetadata(ui *GameUI) (map[string]gameUIImageInfo, error) {
	result := map[string]gameUIImageInfo{}
	if ui == nil {
		return result, nil
	}
	if ui.Images == nil || len(ui.Images) > gameUIMaxImages {
		return nil, fmt.Errorf("게임 UI 이미지에는 64개 이하의 배열이 필요합니다.")
	}
	var totalFile, totalRGBA int64
	for _, image := range ui.Images {
		if !idPattern.MatchString(image.ID) || !utf8.ValidString(image.Name) || !validName(image.Name) {
			return nil, fmt.Errorf("게임 UI 이미지 %q의 ID와 이름을 확인하세요.", image.ID)
		}
		if _, exists := result[image.ID]; exists {
			return nil, fmt.Errorf("게임 UI 이미지 ID %q가 중복됩니다.", image.ID)
		}
		info, err := inspectGameUIPNG(image.PNG)
		if err != nil {
			return nil, fmt.Errorf("게임 UI 이미지 %s: %w", image.ID, err)
		}
		totalFile += int64(info.FileBytes)
		totalRGBA += info.RGBABytes
		if totalFile > gameUIMaxImageBytes || totalRGBA > gameUIMaxRGBABytes {
			return nil, fmt.Errorf("게임 UI 이미지는 PNG 원본 합계 4 MiB, 디코딩한 RGBA 합계 32 MiB까지입니다.")
		}
		result[image.ID] = info
	}
	return result, nil
}
