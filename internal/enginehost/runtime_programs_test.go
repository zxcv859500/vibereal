package enginehost

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"reflect"
	"testing"
	"time"

	"vibereal.studio/editor/internal/enginewire"
)

func privateProgramHostFixture(t *testing.T) (enginewire.Start, []byte) {
	t.Helper()
	raw, err := os.ReadFile("../enginechild/testdata/lifecycle_programs_start.json")
	if err != nil {
		t.Fatal(err)
	}
	start, err := enginewire.ValidateStart(raw)
	if err != nil {
		t.Fatal(err)
	}
	return start, raw
}

func privateProgramHostFrame(t *testing.T, ctx context.Context, stream *Stream) map[string]json.RawMessage {
	t.Helper()
	for {
		raw, err := stream.Next(ctx)
		if err != nil {
			t.Fatal(err)
		}
		packet, err := enginewire.ParsePacket(raw)
		if err != nil || packet.Type != "frame" {
			t.Fatal("real process rejected private program", string(raw), err)
		}
		var frame map[string]json.RawMessage
		var logic struct {
			Variables map[string]json.RawMessage
			Instances []json.RawMessage
		}
		_ = json.Unmarshal(packet.Frame, &frame)
		_ = json.Unmarshal(frame["logic"], &logic)
		if bytes.Equal(logic.Variables["level:complete"], []byte("true")) {
			if !bytes.Equal(logic.Variables["level:score"], []byte("2")) || !bytes.Equal(logic.Variables["level:received"], []byte("2")) || len(logic.Instances) != 1 {
				t.Fatal("real process lost private closure/shared alias state", string(packet.Frame))
			}
			return frame
		}
	}
}

func TestPrivateProgramsHostRealProcessRestoreAndReconnect(t *testing.T) {
	start, authoredBefore := privateProgramHostFixture(t)
	h := lifecycleHost(t, "run")
	id, stream := startLifecycle(t, h, start)
	// The host must own a copy before the caller reuses its transport buffers.
	start.Scene[0], start.Lifecycle[0] = '!', '!'
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	frame := privateProgramHostFrame(t, ctx, stream)
	reconnected, err := h.Subscribe(id)
	if err != nil {
		t.Fatal(err)
	}
	defer reconnected.Close()
	latest := privateProgramHostFrame(t, ctx, reconnected)
	if !bytes.Equal(frame["logic"], latest["logic"]) {
		t.Fatal("latest complete snapshot changed private closure state")
	}
	h.Stop(id)
	start, _ = privateProgramHostFixture(t)
	var contextFields, scene, visit map[string]json.RawMessage
	_ = json.Unmarshal(start.Lifecycle, &contextFields)
	_ = json.Unmarshal(start.Scene, &scene)
	_ = json.Unmarshal(latest["visit"], &visit)
	contextFields["visit"] = visit["lifecycle"]
	delete(visit, "lifecycle")
	scene["visit"], _ = json.Marshal(visit)
	start.Scene, _ = json.Marshal(scene)
	start.Lifecycle, _ = json.Marshal(contextFields)
	start.VisitEpoch = "visit_reentered"
	start.ResourceRevision = 2
	secondID, second := startLifecycle(t, h, start)
	restored := privateProgramHostFrame(t, ctx, second)
	var restoredLogic, previousLogic any
	_ = json.Unmarshal(restored["logic"], &restoredLogic)
	_ = json.Unmarshal(latest["logic"], &previousLogic)
	if restored["portal"] != nil || !reflect.DeepEqual(restoredLogic, previousLogic) {
		t.Fatal("real process restore replayed start or changed closure", string(restored["logic"]))
	}
	h.Stop(secondID)
	_, authoredAfter := privateProgramHostFixture(t)
	if !bytes.Equal(authoredBefore, authoredAfter) {
		t.Fatal("real child changed authored source")
	}
}
