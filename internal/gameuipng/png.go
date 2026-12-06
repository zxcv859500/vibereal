package gameuipng

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"image/png"
)

const MaxImageBytes = 4 << 20

// Package gameuipng owns strict, bounded PNG ingress shared by project and wire validation.
// Inspect validates compressed structure and actual pixels before returning immutable metadata.
type Info struct {
	Width     int   `json:"width"`
	Height    int   `json:"height"`
	FileBytes int   `json:"fileBytes"`
	RGBABytes int64 `json:"rgbaBytes"`
}

func Inspect(encoded string) (Info, error) {
	var info Info
	if len(encoded) == 0 || len(encoded) > base64.StdEncoding.EncodedLen(MaxImageBytes) {
		return info, fmt.Errorf("UI PNG 원본 파일은 4 MiB까지입니다.")
	}
	data, err := base64.StdEncoding.Strict().DecodeString(encoded)
	if err != nil || base64.StdEncoding.EncodeToString(data) != encoded || len(data) > MaxImageBytes {
		return info, fmt.Errorf("UI 이미지는 표준 base64 PNG여야 합니다.")
	}
	if len(data) < 8 || !bytes.Equal(data[:8], []byte("\x89PNG\r\n\x1a\n")) {
		return info, fmt.Errorf("UI 이미지의 PNG 서명을 확인하세요.")
	}
	ended, paletteSeen, idatSeen, idatEnded := false, false, false, false
	for offset := 8; offset < len(data); {
		if len(data)-offset < 12 {
			return info, fmt.Errorf("UI PNG 청크가 잘렸습니다.")
		}
		length := uint64(binary.BigEndian.Uint32(data[offset : offset+4]))
		// Compare before converting/adding a hostile uint32 chunk length.
		if length > uint64(len(data)-offset-12) {
			return info, fmt.Errorf("UI PNG 청크 길이가 파일 범위를 벗어났습니다.")
		}
		end := offset + 8 + int(length)
		kind := string(data[offset+4 : offset+8])
		for _, ch := range data[offset+4 : offset+8] {
			if !(ch >= 'A' && ch <= 'Z') && !(ch >= 'a' && ch <= 'z') {
				return info, fmt.Errorf("UI PNG 청크 종류를 확인하세요.")
			}
		}
		if data[offset+6] >= 'a' && data[offset+6] <= 'z' {
			return info, fmt.Errorf("UI PNG 청크의 예약 비트가 잘못되었습니다.")
		}
		if data[offset+4] >= 'A' && data[offset+4] <= 'Z' && kind != "IHDR" && kind != "PLTE" && kind != "IDAT" && kind != "IEND" {
			return info, fmt.Errorf("지원하지 않는 UI PNG 필수 청크 %s입니다.", kind)
		}
		if crc32.ChecksumIEEE(data[offset+4:end]) != binary.BigEndian.Uint32(data[end:end+4]) {
			return info, fmt.Errorf("UI PNG 청크 CRC가 일치하지 않습니다.")
		}
		if kind == "acTL" || kind == "fcTL" || kind == "fdAT" {
			return info, fmt.Errorf("애니메이션 PNG는 게임 UI 이미지로 지원하지 않습니다.")
		}
		if offset == 8 && (kind != "IHDR" || length != 13) {
			return info, fmt.Errorf("UI PNG 첫 청크는 IHDR이어야 합니다.")
		}
		if offset != 8 && kind == "IHDR" || kind == "PLTE" && (paletteSeen || idatSeen) || kind == "IDAT" && idatEnded {
			return info, fmt.Errorf("UI PNG 청크의 순서·중복을 확인하세요.")
		}
		if kind == "PLTE" {
			paletteSeen = true
		}
		if kind == "IDAT" {
			idatSeen = true
		} else if idatSeen {
			idatEnded = true
		}
		offset = end + 4
		if kind == "IEND" {
			if !idatSeen || length != 0 || offset != len(data) {
				return info, fmt.Errorf("UI PNG IEND와 뒤붙인 데이터를 확인하세요.")
			}
			ended = true
			break
		}
	}
	if !ended {
		return info, fmt.Errorf("UI PNG 끝 청크가 없습니다.")
	}
	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width < 1 || config.Width > 2048 || config.Height < 1 || config.Height > 2048 {
		return info, fmt.Errorf("UI PNG 크기는 각 변 1~2048 픽셀이어야 합니다.")
	}
	decoded, err := png.Decode(bytes.NewReader(data))
	if err != nil || decoded.Bounds().Dx() != config.Width || decoded.Bounds().Dy() != config.Height {
		return info, fmt.Errorf("UI PNG 실제 픽셀 데이터를 디코딩하지 못했습니다.")
	}
	return Info{Width: config.Width, Height: config.Height, FileBytes: len(data), RGBABytes: int64(config.Width) * int64(config.Height) * 4}, nil
}
