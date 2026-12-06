package enginechild

import (
	"bytes"
	"strings"
	"testing"

	"vibereal.studio/editor/internal/enginewire"
)

func budgetChildStart(t *testing.T, initialOverflow bool) enginewire.Start {
	t.Helper()
	start := lifecycleStartFixture(t)
	context := lifecycleDocument(t, start.Lifecycle)
	context["renderBudget"] = map[string]any{"environmentVertices": 300000, "prototypeVertices": []any{
		map[string]any{"prototypeId": "p_hero", "vertices": 0}, map[string]any{"prototypeId": "p_bullet", "vertices": 0}, map[string]any{"prototypeId": "p_enemy", "vertices": 0}, map[string]any{"prototypeId": "p_item", "vertices": 300000},
	}}
	logic := context["behavior"].(map[string]any)["logic"].(map[string]any)
	spawn := func() any {
		return map[string]any{"type": "spawn", "nodes": []any{map[string]any{"prototypeId": "p_item"}}, "parent": nil, "result": "level:spawned"}
	}
	actions := []any{spawn(), map[string]any{"type": "wait", "seconds": .2}, spawn()}
	if initialOverflow {
		actions = []any{spawn(), spawn()}
	}
	logic["rules"] = []any{map[string]any{"id": "budget", "name": "budget", "event": map[string]any{"type": "start"}, "conditions": []any{}, "actions": actions, "once": true}}
	start.Lifecycle = lifecycleJSON(t, context)
	return start
}

func TestLifecycleChildRenderBudgetRejectsBeforeReadyOrBeforeAnInvalidFrame(t *testing.T) {
	for _, initial := range []bool{false, true} {
		name := "after ready"
		if initial {
			name = "during initial behavior"
		}
		t.Run(name, func(t *testing.T) {
			start := budgetChildStart(t, initial)
			before := append([]byte(nil), start.Lifecycle...)
			validator, err := enginewire.NewFrameValidator(start)
			if err != nil {
				t.Fatal(err)
			}
			pipe := startLifecyclePipe(t, start)
			frames := 0
			if !initial {
				pipe.ready()
			}
			for {
				raw := pipe.next()
				packet, err := enginewire.ParsePacket(raw)
				if err != nil {
					t.Fatal(err)
				}
				if packet.Type == "error" {
					if !strings.Contains(packet.Message, "600,000") {
						t.Fatalf("wrong failure: %s", raw)
					}
					break
				}
				if initial || packet.Type != "frame" {
					t.Fatalf("unexpected output %s", raw)
				}
				if err := validator.Validate(packet.Frame); err != nil {
					t.Fatal("invalid frame escaped budget gate", err)
				}
				value := lifecycleDocument(t, packet.Frame)
				actors := value["registry"].(map[string]any)["actors"].([]any)
				if len(actors) != 4 {
					t.Fatalf("failed spawn was committed: %s", packet.Frame)
				}
				frames++
			}
			if !initial && frames == 0 {
				t.Fatal("no exact-boundary frame was observed before later rejection")
			}
			if !bytes.Equal(before, start.Lifecycle) {
				t.Fatal("input context changed")
			}
		})
	}
}
