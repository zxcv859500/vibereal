package studioapp

import (
	"encoding/binary"
	"errors"
)

const (
	maxProjectAssetWAVFileBytes = 8 << 20
	maxProjectAssetWAVCount     = 32
	maxProjectAssetWAVBytes     = 16 << 20 // base64-encoded bytes stored in the project
)

type wavAudioInfo struct {
	SampleRate    uint32
	Channels      uint16
	BitsPerSample uint16
	DataBytes     uint32
	DurationMS    uint32
}

// inspectProjectWAV accepts bounded PCM RIFF/WAVE files that the native
// previewers can play without decoding a compressed codec.
func inspectProjectWAV(data []byte) (wavAudioInfo, error) {
	if len(data) < 44 || len(data) > maxProjectAssetWAVFileBytes || string(data[:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		return wavAudioInfo{}, errors.New("WAV 파일은 PCM RIFF/WAVE 형식이며 8 MiB 이하여야 합니다.")
	}
	if uint64(binary.LittleEndian.Uint32(data[4:8]))+8 != uint64(len(data)) {
		return wavAudioInfo{}, errors.New("WAV 파일의 RIFF 크기가 실제 파일과 일치하지 않습니다.")
	}

	var formatSeen, dataSeen bool
	var channels, bits uint16
	var sampleRate, byteRate uint32
	var blockAlign uint16
	var dataBytes uint32
	for offset := 12; offset < len(data); {
		if len(data)-offset < 8 {
			return wavAudioInfo{}, errors.New("WAV 청크 헤더가 잘렸습니다.")
		}
		kind := string(data[offset : offset+4])
		size := uint64(binary.LittleEndian.Uint32(data[offset+4 : offset+8]))
		start := uint64(offset) + 8
		end := start + size
		if end > uint64(len(data)) {
			return wavAudioInfo{}, errors.New("WAV 청크가 파일 범위를 벗어납니다.")
		}
		chunk := data[int(start):int(end)]
		switch kind {
		case "fmt ":
			if formatSeen || len(chunk) < 16 || binary.LittleEndian.Uint16(chunk[0:2]) != 1 {
				return wavAudioInfo{}, errors.New("압축되지 않은 PCM WAV 형식 청크 하나가 필요합니다.")
			}
			formatSeen = true
			channels = binary.LittleEndian.Uint16(chunk[2:4])
			sampleRate = binary.LittleEndian.Uint32(chunk[4:8])
			byteRate = binary.LittleEndian.Uint32(chunk[8:12])
			blockAlign = binary.LittleEndian.Uint16(chunk[12:14])
			bits = binary.LittleEndian.Uint16(chunk[14:16])
			if len(chunk) != 16 {
				if len(chunk) < 18 || int(binary.LittleEndian.Uint16(chunk[16:18])) != len(chunk)-18 {
					return wavAudioInfo{}, errors.New("PCM WAV 확장 형식의 크기가 올바르지 않습니다.")
				}
			}
		case "data":
			if dataSeen {
				return wavAudioInfo{}, errors.New("WAV 데이터 청크는 하나만 지원합니다.")
			}
			dataSeen = true
			dataBytes = uint32(size)
		}
		next := end + (size & 1)
		if next > uint64(len(data)) {
			return wavAudioInfo{}, errors.New("WAV 청크의 패딩 바이트가 없습니다.")
		}
		offset = int(next)
	}
	if !formatSeen || !dataSeen || dataBytes == 0 || channels < 1 || channels > 2 || sampleRate < 8000 || sampleRate > 48000 || (bits != 8 && bits != 16) {
		return wavAudioInfo{}, errors.New("WAV는 8~48 kHz, 1~2채널, 8/16비트 PCM이어야 합니다.")
	}
	bytesPerFrame := uint32(channels) * uint32(bits/8)
	if blockAlign != uint16(bytesPerFrame) || byteRate != sampleRate*bytesPerFrame || dataBytes%bytesPerFrame != 0 {
		return wavAudioInfo{}, errors.New("PCM WAV의 샘플 속도, 정렬 또는 데이터 길이가 일치하지 않습니다.")
	}
	durationMS := uint64(dataBytes/bytesPerFrame) * 1000 / uint64(sampleRate)
	if durationMS == 0 || durationMS > 120_000 {
		return wavAudioInfo{}, errors.New("WAV 재생 길이는 1 ms~120초까지 지원합니다.")
	}
	return wavAudioInfo{SampleRate: sampleRate, Channels: channels, BitsPerSample: bits, DataBytes: dataBytes, DurationMS: uint32(durationMS)}, nil
}
