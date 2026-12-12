package enginewire

import (
	"encoding/json"
	"testing"
)

func TestRuntimeAudioFrameReferencesAssetsAndPreservesSequenceOnReject(t *testing.T) {
	start := lifecycleTestStart(t)
	var scene map[string]any
	if err := json.Unmarshal(start.Scene, &scene); err != nil {
		t.Fatal("decode lifecycle scene:", err)
	}
	scene["assets"] = []any{map[string]any{"id": "audio_tone", "kind": "audio"}}
	start.Scene = registryJSON(t, scene)
	validator, err := NewFrameValidator(start)
	if err != nil {
		t.Fatal("start audio frame validator:", err)
	}
	frame := func(events ...any) json.RawMessage {
		world := lifecycleTestFrame(t, validator.previous)
		world["audioEvents"] = events
		return registryJSON(t, world)
	}
	play := map[string]any{"seq": 1, "type": "play", "assetId": "audio_tone", "loop": true, "bus": "effects", "sourceActorId": "speaker"}
	if err := validator.Validate(frame(play)); err != nil {
		t.Fatal("known WAV play event rejected:", err)
	}
	if err := validator.Validate(frame(map[string]any{"seq": 2, "type": "play", "assetId": "audio_missing", "loop": false})); err == nil {
		t.Fatal("unknown WAV asset accepted")
	}
	if err := validator.Validate(frame(map[string]any{"seq": 2, "type": "stop"})); err != nil {
		t.Fatal("rejected event advanced sequence:", err)
	}
	for name, event := range map[string]map[string]any{
		"repeat sequence":       {"seq": 2, "type": "stop"},
		"invalid loop":          {"seq": 3, "type": "play", "assetId": "audio_tone", "loop": "yes"},
		"invalid bus":           {"seq": 3, "type": "play", "assetId": "audio_tone", "loop": false, "bus": "ambient"},
		"invalid spatial actor": {"seq": 3, "type": "play", "assetId": "audio_tone", "loop": false, "sourceActorId": "bad actor"},
		"stop payload":          {"seq": 3, "type": "stop", "loop": false},
	} {
		t.Run(name, func(t *testing.T) {
			if err := validator.Validate(frame(event)); err == nil {
				t.Fatalf("invalid audio event accepted: %#v", event)
			}
		})
	}
	if err := validator.Validate(frame(map[string]any{"seq": 3, "type": "play", "assetId": "audio_tone", "loop": false})); err != nil {
		t.Fatal("valid event after rejected frames failed:", err)
	}
}
