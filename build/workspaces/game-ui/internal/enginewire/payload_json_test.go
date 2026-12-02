package enginewire

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestPayloadJSONUnicodeEscapesAndStrictRawData(t *testing.T) {
	input := map[string]any{"text": "<>&/가😀\u2028\u2029\n\r\t\b\f\x00\"\\u2028", "seq": float64(MaxSequence)}
	raw, err := PayloadJSON(input)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte(`\u003c`)) || !bytes.Contains(raw, []byte("<>&/가😀\u2028\u2029")) {
		t.Fatal("HTML/script escaping changed UTF-8 budget", string(raw))
	}
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil || !reflect.DeepEqual(input, got) {
		t.Fatal("payload value changed", err, got)
	}
	for _, bad := range []json.RawMessage{json.RawMessage(`{"x":1,"x":2}`), json.RawMessage(`{"a":{"x":1,"x":2}}`), json.RawMessage(`{} {}`)} {
		if _, err := PayloadJSON(bad); err == nil {
			t.Fatal("normalization hid malformed data", string(bad))
		}
	}
	for _, bad := range []json.RawMessage{json.RawMessage("{\"x\":\"\xff\"}"), json.RawMessage(`{"x":"\ud800"}`), json.RawMessage(`{"x":"\udc00"}`), json.RawMessage(`{"x":"\ud800\u0061"}`)} {
		if _, err := PayloadJSON(bad); err == nil {
			t.Fatal("malformed Unicode normalized", string(bad))
		}
	}
	for _, valid := range []string{`{"version":7.0}`, `{"n":9007199254740993}`, `{"n":1.00000000001}`, `{"x":"\\ud800"}`} {
		out, err := PayloadJSON(json.RawMessage(valid))
		if err != nil || string(out) != valid {
			t.Fatal("raw number/string changed", valid, string(out), err)
		}
	}
	pair, err := PayloadJSON(json.RawMessage(`{"x":"\ud83d\ude00"}`))
	if err != nil || string(pair) != `{"x":"😀"}` {
		t.Fatal("valid Unicode pair", string(pair), err)
	}
}

func TestSharedContextBudgetAndProtocolVersion(t *testing.T) {
	library := json.RawMessage(`[{"id":"f","name":"<>&","parameters":[],"locals":[],"returnType":"void","actions":[{"type":"return"}]}]`)
	canonical, _ := PayloadJSON(library)
	scene := json.RawMessage(`{"padding":"` + strings.Repeat("a", MaxSceneBytes-len(canonical)-len(`{"padding":""}`)) + `"}`)
	if err := ValidateSceneContext(scene, library); err != nil {
		t.Fatal("exact aggregate boundary", err)
	}
	oversize := bytes.Replace(scene, []byte(`"padding":"`), []byte(`"padding":"a`), 1)
	if ValidateSceneContext(oversize, library) == nil {
		t.Fatal("aggregate plus one accepted")
	}
	for _, bad := range []json.RawMessage{json.RawMessage(`null`), json.RawMessage(`{}`), json.RawMessage(`[null]`), json.RawMessage(`[{"id":"f"}]`)} {
		if ValidateSceneContext(json.RawMessage(`{}`), bad) == nil {
			t.Fatal("invalid context accepted", string(bad))
		}
	}
	start := Start{Version: Version, Type: "start", Scene: json.RawMessage(`{"objects":[{"id":"hero"}]}`), Colliders: []Collider{}, ProjectFunctions: library}
	raw, err := Marshal(start, MaxStartBytes)
	if err != nil || bytes.Contains(raw, []byte(`\u003c`)) {
		t.Fatal("start encoding", err)
	}
	if _, err := ValidateStart(raw); err != nil {
		t.Fatal(err)
	}
	start.Version = 3
	old, err := Marshal(start, MaxStartBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ValidateStart(old); err == nil {
		t.Fatal("old engine protocol accepted")
	}
}
