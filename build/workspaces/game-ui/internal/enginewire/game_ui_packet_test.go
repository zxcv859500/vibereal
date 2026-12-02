package enginewire

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestGameUIFramePacketUTF8Budget(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		count      int
	}{
		{"less_than", strings.Repeat("<", 1024), 96},
		{"greater_than", strings.Repeat(">", 768), 128},
		{"ampersand", strings.Repeat("&", 1000), 96},
		{"line_separator", strings.Repeat("\u2028", 1024), 64},
		{"paragraph_separator", strings.Repeat("\u2029", 900), 72},
		{"mixed", strings.Repeat("<>&\u2028\u2029", 200), 100},
	} {
		t.Run(tc.name, func(t *testing.T) {
			start := wireUIStart(t)
			ui := lifecycleTestMap(t, start.UI.UI)
			screen := ui["screens"].([]any)[0].(map[string]any)
			root := screen["nodes"].([]any)[0]
			fixture := uiJobFixture(t)["ui"].(map[string]any)
			text := fixture["screens"].([]any)[0].(map[string]any)["nodes"].([]any)[1]
			nodes := []any{root}
			for i := 0; i < tc.count; i++ {
				node := lifecycleTestMap(t, text)
				node["id"], node["text"] = fmt.Sprintf("text_%d", i), tc.text
				nodes = append(nodes, node)
			}
			screen["nodes"] = nodes
			start.UI.UI = registryJSON(t, ui)
			validator, err := NewFrameValidator(start)
			if err != nil {
				t.Fatal("authored UI fixture", err)
			}
			frame := wireUIFrame(t, start, validator, 1, 1, 0, "title")
			rawFrame, err := PayloadJSON(frame)
			if err != nil {
				t.Fatal(err)
			}
			rawUI, _ := PayloadJSON(frame["ui"])
			if len(rawUI) > MaxUIFrameBytes {
				t.Fatal("fixture exceeds the producer UI budget", len(rawUI))
			}
			// The frame is valid before transport. A separate receiver validates
			// the exact bytes emitted by Marshal after ParsePacket below.
			if err := validator.Validate(rawFrame); err != nil {
				t.Fatal("producer frame", err)
			}
			packet := Packet{Version: Version, Type: "frame", Seq: MaxSequence, Frame: rawFrame}
			escaped, _ := json.Marshal(packet)
			var escapedPacket Packet
			_ = json.Unmarshal(escaped, &escapedPacket)
			var escapedFrame map[string]json.RawMessage
			_ = json.Unmarshal(escapedPacket.Frame, &escapedFrame)
			if len(escaped) <= MaxPacketBytes-1 && len(escapedFrame["ui"]) <= MaxUIFrameBytes {
				t.Fatal("fixture did not reproduce transport inflation")
			}
			before := bytes.Clone(packet.Frame)
			raw, err := Marshal(packet, MaxPacketBytes-1)
			if err != nil {
				t.Fatal("legal UTF-8 frame rejected by transport", err)
			}
			parsed, err := ParsePacket(raw)
			if err != nil {
				t.Fatal("receiver packet", err)
			}
			var receivedFrame map[string]json.RawMessage
			_ = json.Unmarshal(parsed.Frame, &receivedFrame)
			if len(receivedFrame["ui"]) != len(rawUI) || !uiJSONEqual(parsed.Frame, rawFrame) || parsed.Seq != MaxSequence {
				t.Fatal("UI byte budget, payload, or sequence changed", len(receivedFrame["ui"]), len(rawUI))
			}
			receiver, err := NewFrameValidator(start)
			if err != nil {
				t.Fatal(err)
			}
			if err := receiver.Validate(parsed.Frame); err != nil {
				t.Fatal("receiver frame", err)
			}
			if !bytes.Equal(before, packet.Frame) {
				t.Fatal("source frame mutated")
			}
			pointer, err := Marshal(&packet, len(raw))
			if err != nil || !bytes.Equal(pointer, raw) {
				t.Fatal("pointer packet disagrees", err)
			}
			if _, err := Marshal(packet, len(raw)-1); err == nil {
				t.Fatal("serialized limit plus one accepted")
			}
			var line bytes.Buffer
			if err := Write(&line, packet, len(raw)+1); err != nil || !bytes.Equal(line.Bytes(), append(bytes.Clone(raw), '\n')) {
				t.Fatal("line framing", err)
			}
		})
	}
}

func TestGameUIFramePacketLegacyAndStrictRawData(t *testing.T) {
	for _, packet := range []Packet{
		{Version: Version, Type: "frame", Seq: 1, Frame: json.RawMessage(`{"text":"<>&\u2028\u2029"}`)},
		{Version: 5, Type: "frame", Seq: 1, Frame: json.RawMessage(`{"ui":{"text":"<>&\u2028"}}`)},
		{Version: Version, Type: "uiAck", Seq: 1, Ack: json.RawMessage(`{"message":"<>&\u2028"}`)},
		{Version: Version, Type: "error", Seq: 1, Message: "<>&\u2028\u2029"},
	} {
		expected, _ := json.Marshal(packet)
		for _, value := range []any{packet, &packet} {
			raw, err := Marshal(value, MaxPacketBytes)
			if err != nil || !bytes.Equal(raw, expected) {
				t.Fatal("legacy packet encoding changed", packet.Type, err)
			}
		}
	}
	for _, raw := range []string{
		`{"ui":{"text":"\ud800"}}`,
		`{"ui":{"text":"\udc00"}}`,
		`{"ui":{"text":"a","text":"b"}}`,
		`{"ui":{},"ui":{}}`,
		`{"ui":`,
	} {
		packet := Packet{Version: Version, Type: "frame", Seq: 1, Frame: json.RawMessage(raw)}
		if _, err := Marshal(packet, MaxPacketBytes); err == nil {
			t.Fatal("normalization hid malformed UI frame", raw)
		}
	}
}
