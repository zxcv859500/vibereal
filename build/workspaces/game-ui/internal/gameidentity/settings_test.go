package gameidentity

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"testing"
)

func settingsFixture(t *testing.T) Settings {
	t.Helper()
	id, err := Parse("11111111-2222-4333-8444-555555555555")
	if err != nil {
		t.Fatal(err)
	}
	return Settings{Version: SettingsVersion, GameID: id, DataVersion: 1, SaveEnabled: true}
}

func TestSettingsRoundTripAndIndependentClone(t *testing.T) {
	before := settingsFixture(t)
	for _, enabled := range []bool{false, true} {
		for _, version := range []uint32{1, math.MaxUint32} {
			source := before
			source.DataVersion, source.SaveEnabled = version, enabled
			raw, err := json.Marshal(source)
			if err != nil {
				t.Fatal(err)
			}
			var loaded Settings
			if err := json.Unmarshal(raw, &loaded); err != nil || loaded != source {
				t.Fatal("settings changed while reading", err, loaded)
			}
			again, err := json.Marshal(loaded)
			if err != nil || !bytes.Equal(again, raw) {
				t.Fatal("settings serialization is not stable", err)
			}
		}
	}
	copy := CloneSettings(&before)
	copy.SaveEnabled = false
	copy.DataVersion = 42
	if before != settingsFixture(t) || copy.GameID != before.GameID || copy == &before {
		t.Fatal("clone changed or aliased the original")
	}
	if CloneSettings(nil) != nil || ValidateSettings(nil) != nil {
		t.Fatal("legacy absence was not preserved")
	}
	var pointer *Settings
	if err := pointer.UnmarshalJSON([]byte(`{}`)); !errors.Is(err, ErrNilReceiver) {
		t.Fatal("nil receiver was not rejected", err)
	}
}

func TestSettingsStrictReadPreservesReceiver(t *testing.T) {
	before := settingsFixture(t)
	valid, err := json.Marshal(before)
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string][]byte{
		"null": []byte(`null`), "array": []byte(`[]`), "empty": nil,
		"trailing":           append(bytes.Clone(valid), []byte(` {}`)...),
		"truncated":          valid[:len(valid)-1],
		"unknown":            append([]byte(`{"extra":1,`), valid[1:]...),
		"case alias":         bytes.Replace(valid, []byte(`"gameId"`), []byte(`"GameId"`), 1),
		"version zero":       bytes.Replace(valid, []byte(`"version":1`), []byte(`"version":0`), 1),
		"future settings":    bytes.Replace(valid, []byte(`"version":1`), []byte(`"version":2`), 1),
		"version fraction":   bytes.Replace(valid, []byte(`"version":1`), []byte(`"version":1.0`), 1),
		"data zero":          bytes.Replace(valid, []byte(`"dataVersion":1`), []byte(`"dataVersion":0`), 1),
		"data negative":      bytes.Replace(valid, []byte(`"dataVersion":1`), []byte(`"dataVersion":-1`), 1),
		"data overflow":      bytes.Replace(valid, []byte(`"dataVersion":1`), []byte(`"dataVersion":4294967296`), 1),
		"data fraction":      bytes.Replace(valid, []byte(`"dataVersion":1`), []byte(`"dataVersion":1.0`), 1),
		"data exponent":      bytes.Replace(valid, []byte(`"dataVersion":1`), []byte(`"dataVersion":1e0`), 1),
		"enabled number":     bytes.Replace(valid, []byte(`true`), []byte(`1`), 1),
		"enabled string":     bytes.Replace(valid, []byte(`true`), []byte(`"true"`), 1),
		"bad identity":       bytes.Replace(valid, []byte(`11111111-2222-4333-8444-555555555555`), []byte(`11111111-2222-4333-7444-555555555555`), 1),
		"identity uppercase": bytes.Replace(valid, []byte(`11111111-2222-4333-8444-555555555555`), []byte(`AAAAAAAA-2222-4333-8444-555555555555`), 1),
		"identity surrogate": bytes.Replace(valid, []byte(`11111111`), []byte(`\ud800`), 1),
		"key surrogate":      bytes.Replace(valid, []byte(`gameId`), []byte(`gameId\ud800`), 1),
		"invalid utf8":       bytes.Replace(valid, []byte(`11111111`), []byte{0xff}, 1),
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(valid, &fields); err != nil {
		t.Fatal(err)
	}
	for name, value := range fields {
		without := make(map[string]json.RawMessage)
		for key, raw := range fields {
			if key != name {
				without[key] = raw
			}
		}
		cases["missing "+name], _ = json.Marshal(without)
		without[name] = json.RawMessage(`null`)
		cases["null "+name], _ = json.Marshal(without)
		key, _ := json.Marshal(name)
		prefix := append(append(append([]byte{'{'}, key...), ':'), value...)
		cases["duplicate "+name] = append(append(prefix, ','), valid[1:]...)
	}
	cases["escaped duplicate"] = append([]byte(`{"\u0076ersion":1,`), valid[1:]...)
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			receiver := before
			original := bytes.Clone(raw)
			if err := receiver.UnmarshalJSON(raw); err == nil || receiver != before || !bytes.Equal(raw, original) {
				t.Fatal("invalid decode succeeded or changed input/receiver", err)
			}
		})
	}
	// JSON syntax escapes and surrounding syntax whitespace are allowed; the
	// decoded ID itself remains canonical and no replacement/repair is needed.
	escaped := strings.ReplaceAll(string(valid), "gameId", `game\u0049d`)
	escaped = strings.Replace(escaped, "11111111", `\u00311111111`, 1)
	var loaded Settings
	if err := json.Unmarshal([]byte(" \n"+escaped+"\t"), &loaded); err != nil || loaded != before {
		t.Fatal("valid equivalent JSON syntax was rejected", err)
	}
}

func TestSettingsInvalidWriteRejected(t *testing.T) {
	for name, edit := range map[string]func(*Settings){
		"zero ID":      func(s *Settings) { s.GameID = ID{} },
		"version":      func(s *Settings) { s.Version = 2 },
		"data version": func(s *Settings) { s.DataVersion = 0 },
	} {
		t.Run(name, func(t *testing.T) {
			s := settingsFixture(t)
			edit(&s)
			if ValidateSettings(&s) == nil {
				t.Fatal("invalid settings were accepted")
			}
			if _, err := json.Marshal(s); err == nil {
				t.Fatal("invalid settings were written")
			}
		})
	}
}
