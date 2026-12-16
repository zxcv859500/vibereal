package enginewire

import (
	"encoding/json"
	"testing"
)

func animationTestFrame(animations any) json.RawMessage {
	data, _ := json.Marshal(map[string]any{
		"status": map[string]any{"mode": "play", "collected": 0, "goal": 0, "remaining": nil, "message": ""},
		"poses":  []any{map[string]any{"id": "hero", "p": []int{0, 0, 0}, "q": []int{0, 0, 0, 1}, "matrix": []int{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1}}},
		"hidden": []string{}, "playTime": 0, "animations": animations,
	})
	return data
}

func TestAnimationStateFramesAreStrictAndBounded(t *testing.T) {
	ids := map[string]bool{"hero": true}
	valid := []any{
		map[string]any{"id": "hero", "state": "idle", "attackSequence": 0},
		map[string]any{"id": "hero", "state": "move", "attackSequence": 0},
		map[string]any{"id": "hero", "state": "attack", "attackSequence": 3},
		map[string]any{"id": "hero", "state": "attack", "locomotionState": "move", "attackSequence": 3},
		map[string]any{"id": "hero", "state": "attack", "locomotionState": "idle", "attackSequence": 3},
		map[string]any{"id": "hero", "state": "move", "locomotionState": "move", "rootMotionTime": 1.25, "attackSequence": 0},
	}
	for _, entry := range valid {
		if err := ValidateFrame(animationTestFrame([]any{entry}), ids); err != nil {
			t.Fatalf("valid animation state rejected (%v): %v", entry, err)
		}
	}
	for name, entries := range map[string]any{
		"unknown actor":                []any{map[string]any{"id": "other", "state": "idle", "attackSequence": 0}},
		"unknown state":                []any{map[string]any{"id": "hero", "state": "run", "attackSequence": 0}},
		"negative attack sequence":     []any{map[string]any{"id": "hero", "state": "attack", "attackSequence": -1}},
		"fractional attack sequence":   []any{map[string]any{"id": "hero", "state": "attack", "attackSequence": 1.5}},
		"unknown locomotion state":     []any{map[string]any{"id": "hero", "state": "attack", "locomotionState": "run", "attackSequence": 1}},
		"inconsistent idle locomotion": []any{map[string]any{"id": "hero", "state": "idle", "locomotionState": "move", "attackSequence": 0}},
		"negative root-motion time":    []any{map[string]any{"id": "hero", "state": "move", "rootMotionTime": -0.1, "attackSequence": 0}},
		"non-finite root-motion time":  []any{map[string]any{"id": "hero", "state": "move", "rootMotionTime": 1e20, "attackSequence": 0}},
		"duplicate actor": []any{
			map[string]any{"id": "hero", "state": "idle", "attackSequence": 0},
			map[string]any{"id": "hero", "state": "move", "attackSequence": 0},
		},
		"missing state": []any{map[string]any{"id": "hero", "attackSequence": 0}},
		"null list":     nil,
	} {
		t.Run(name, func(t *testing.T) {
			if err := ValidateFrame(animationTestFrame(entries), ids); err == nil {
				t.Fatalf("invalid animation state accepted: %v", entries)
			}
		})
	}
}
