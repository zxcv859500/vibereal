package enginewire

import (
	"encoding/json"
)

const maxAudioEventsPerFrame = 128

func audioAssetIDs(scene json.RawMessage) (map[string]bool, error) {
	var value struct {
		Assets []struct {
			ID   string `json:"id"`
			Kind string `json:"kind"`
		} `json:"assets"`
	}
	if err := json.Unmarshal(scene, &value); err != nil {
		return nil, lifecycleError("실행 장면의 오디오 에셋 목록을 읽을 수 없습니다.")
	}
	ids := make(map[string]bool)
	for _, asset := range value.Assets {
		if asset.Kind != "audio" {
			continue
		}
		if !ValidID(asset.ID) || ids[asset.ID] {
			return nil, lifecycleError("오디오 에셋 ID가 올바르지 않거나 중복되었습니다.")
		}
		ids[asset.ID] = true
	}
	return ids, nil
}

func validateAudioEvents(raw json.RawMessage, assets map[string]bool, previous uint64) (uint64, error) {
	if len(raw) == 0 {
		return previous, nil
	}
	var events []json.RawMessage
	if err := json.Unmarshal(raw, &events); err != nil || events == nil || len(events) > maxAudioEventsPerFrame {
		return previous, lifecycleError("오디오 이벤트는 프레임당 128개까지의 배열이어야 합니다.")
	}
	last := previous
	for _, rawEvent := range events {
		fields, err := Object(rawEvent, "seq type assetId loop bus sourceActorId", "seq type")
		if err != nil {
			return previous, err
		}
		var event struct {
			Sequence      uint64  `json:"seq"`
			Type          string  `json:"type"`
			AssetID       string  `json:"assetId"`
			Loop          *bool   `json:"loop"`
			Bus           *string `json:"bus"`
			SourceActorID *string `json:"sourceActorId"`
		}
		if err := json.Unmarshal(rawEvent, &event); err != nil || event.Sequence <= last || event.Sequence > ActorRegistryMaxSafeInteger {
			return previous, lifecycleError("오디오 이벤트 순서는 계속 증가하는 안전한 정수여야 합니다.")
		}
		switch event.Type {
		case "play":
			if len(fields) < 4 || len(fields) > 6 || event.Loop == nil || !ValidID(event.AssetID) || !assets[event.AssetID] {
				return previous, lifecycleError("재생 이벤트는 프로젝트 WAV 에셋 ID와 반복 여부가 필요합니다.")
			}
			if event.Bus != nil && *event.Bus != "music" && *event.Bus != "effects" {
				return previous, lifecycleError("오디오 버스는 music 또는 effects여야 합니다.")
			}
			if event.SourceActorID != nil && !ValidID(*event.SourceActorID) {
				return previous, lifecycleError("공간 효과음 액터 ID가 올바르지 않습니다.")
			}
		case "stop":
			if len(fields) != 2 || event.AssetID != "" || event.Loop != nil {
				return previous, lifecycleError("정지 이벤트에 재생 속성을 지정할 수 없습니다.")
			}
		default:
			return previous, lifecycleError("지원하지 않는 오디오 이벤트입니다.")
		}
		last = event.Sequence
	}
	return last, nil
}
