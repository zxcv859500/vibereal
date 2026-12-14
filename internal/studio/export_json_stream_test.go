package studioapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strconv"
	"strings"
	"testing"
)

func TestWriteHTMLProjectJSONMatchesMergedRawMessagePayload(t *testing.T) {
	coreValue := map[string]any{
		"zNested": map[string]any{"items": []any{1, "line\nfeed", map[string]any{"ok": true}}},
		"replace": "core value",
		"escaped": "<>&\u2028\u2029",
	}
	core, err := json.Marshal(coreValue)
	if err != nil {
		t.Fatal("marshal core:", err)
	}
	addedValue := any(map[string]any{"actors": []string{"npc", "player"}, "ok": true})
	replacementValue := any("writer value")
	extra := map[string]htmlJSONFieldWriter{
		"added":   htmlJSONValueWriter(&addedValue),
		"replace": htmlJSONValueWriter(&replacementValue),
		"version": htmlJSONLiteralWriter("17"),
	}
	var output bytes.Buffer
	if err := writeHTMLProjectJSONToContext(context.Background(), &output, core, extra); err != nil {
		t.Fatal("stream project JSON:", err)
	}
	var wantValue map[string]any
	if err := json.Unmarshal(core, &wantValue); err != nil {
		t.Fatal("decode fixture core:", err)
	}
	wantValue["added"] = map[string]any{"actors": []any{"npc", "player"}, "ok": true}
	wantValue["replace"] = "writer value"
	wantValue["version"] = float64(17)
	want, err := json.Marshal(wantValue)
	if err != nil {
		t.Fatal("marshal reference payload:", err)
	}
	if !bytes.Equal(output.Bytes(), want) {
		t.Fatalf("streamed payload differs from merged map marshal\n got: %s\nwant: %s", output.Bytes(), want)
	}
	var decoded map[string]any
	if err := json.Unmarshal(output.Bytes(), &decoded); err != nil {
		t.Fatalf("streamed payload is invalid JSON: %v", err)
	}
	if addedValue != nil || replacementValue != nil {
		t.Fatal("JSON value writers retained their source values")
	}
}

func TestHTMLJSONRuntimeLevelsFileWriterMatchesJSONMarshal(t *testing.T) {
	levels := map[string]htmlRuntimeLevel{
		"level-z": {Behavior: json.RawMessage(`{"rules":[{"enabled":true}]}`), Prototypes: []runtimePrototype{{ID: "z", Object: Object{ID: "z", Type: "box", Name: "Crate", Scale: 1}}}, AssetIDs: []string{"asset-z"}},
		"level-a": {Behavior: json.RawMessage(`null`), Prototypes: []runtimePrototype{}, AssetIDs: []string{}},
	}
	want, err := json.Marshal(levels)
	if err != nil {
		t.Fatal("marshal runtime levels:", err)
	}
	source := bytes.NewReader(want)
	if _, err := source.Read(make([]byte, 1)); err != nil {
		t.Fatal("advance source reader:", err)
	}
	writer := htmlJSONRuntimeLevelsFileWriter(source)
	var output bytes.Buffer
	if err := writer(context.Background(), &output); err != nil {
		t.Fatal("copy staged runtime levels:", err)
	}
	if !bytes.Equal(output.Bytes(), want) {
		t.Fatalf("staged runtime levels = %s, want %s", output.Bytes(), want)
	}
}

func TestStageHTMLJSONValueFileWriterStreamsAndConsumesSource(t *testing.T) {
	value := any(map[string]any{"screens": []string{"title", "hud"}, "text": strings.Repeat("x", htmlExportWriteChunkBytes+3)})
	file, path, err := stageHTMLJSONValueToFile(context.Background(), "vibereal-json-stage-*.json", &value)
	if err != nil {
		t.Fatal("stage JSON value:", err)
	}
	defer func() {
		_ = file.Close()
		_ = os.Remove(path)
	}()
	if value != nil {
		t.Fatal("staging retained its source value")
	}
	var output bytes.Buffer
	if err := htmlJSONStagedFileWriter(file, "staged JSON")(context.Background(), &output); err != nil {
		t.Fatal("stream staged JSON:", err)
	}
	var got map[string]any
	if err := json.Unmarshal(output.Bytes(), &got); err != nil {
		t.Fatal("decode staged JSON:", err)
	}
	if got["text"] != strings.Repeat("x", htmlExportWriteChunkBytes+3) || fileInfoSize(t, path) != int64(output.Len()) {
		t.Fatal("staged JSON changed while streaming")
	}
}

func fileInfoSize(t *testing.T, path string) int64 {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal("stat staged JSON:", err)
	}
	return info.Size()
}

func TestHTMLTokenWriterReplacementPreservesRepeatedTokenSemantics(t *testing.T) {
	calls := 0
	replacement := htmlTokenReplacement{
		token: "@@JSON@@",
		write: func(ctx context.Context, dst io.Writer) error {
			calls++
			if err := ctx.Err(); err != nil {
				return err
			}
			_, err := io.WriteString(dst, `{"same":true}`)
			return err
		},
	}
	var output bytes.Buffer
	if err := replaceHTMLTokenSourcesToContext(context.Background(), "@@JSON@@|@@JSON@@", []htmlTokenReplacement{replacement}, nil, &output); err != nil {
		t.Fatal("replace repeated JSON token:", err)
	}
	if got, want := output.String(), `{"same":true}|{"same":true}`; got != want {
		t.Fatalf("repeated token replacement = %q, want %q", got, want)
	}
	if calls != 1 {
		t.Fatalf("writer calls = %d, want one materialization", calls)
	}
	// The replacement slice itself is updated by the streaming pass and drops
	// the callback after the final occurrence.
	updated := []htmlTokenReplacement{{token: "@@JSON@@", write: func(context.Context, io.Writer) error { return nil }}}
	if err := replaceHTMLTokenSourcesToContext(context.Background(), "@@JSON@@", updated, nil, io.Discard); err != nil {
		t.Fatal("replace single JSON token:", err)
	}
	if updated[0].write != nil {
		t.Fatal("completed writer replacement retained its callback")
	}
}

func TestHTMLTokenWriterReplacementStopsAfterCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	replacements := []htmlTokenReplacement{{
		token: "@@JSON@@",
		write: func(context.Context, io.Writer) error {
			cancel()
			return nil
		},
	}}
	var output bytes.Buffer
	err := replaceHTMLTokenSourcesToContext(ctx, "@@JSON@@tail", replacements, nil, &output)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled writer replacement error = %v, want context.Canceled", err)
	}
	if output.String() != "" {
		t.Fatalf("writer emitted template suffix after cancellation: %q", output.String())
	}
}

func TestHTMLJSONWritersRejectInvalidProjectJSON(t *testing.T) {
	for _, input := range []string{`null`, `[]`, `{"value":oops}`} {
		t.Run(strings.ReplaceAll(input, "/", "_"), func(t *testing.T) {
			var output bytes.Buffer
			err := writeHTMLProjectJSONToContext(context.Background(), &output, []byte(input), nil)
			if err == nil {
				t.Fatal("invalid/non-object project JSON unexpectedly succeeded")
			}
		})
	}
}

func TestHTMLJSONValueWriterClearsUnsupportedValueAfterError(t *testing.T) {
	value := any(make(chan struct{}))
	writer := htmlJSONValueWriter(&value)
	err := writer(context.Background(), io.Discard)
	if err == nil {
		t.Fatal("unsupported channel value unexpectedly marshalled")
	}
	if value != nil {
		t.Fatal("value writer retained an unsupported source after marshal error")
	}
	if !errors.As(err, new(*json.UnsupportedTypeError)) {
		t.Fatalf("marshal error = %T %v, want UnsupportedTypeError", err, err)
	}
}

func BenchmarkHTMLProjectJSONSerializationMemory(b *testing.B) {
	const fieldCount = 128
	const bytesPerField = 64 << 10
	coreValue := make(map[string]string, fieldCount)
	fieldValue := strings.Repeat("x", bytesPerField)
	for index := 0; index < fieldCount; index++ {
		coreValue["field-"+strconv.Itoa(index)] = fieldValue
	}
	core, err := json.Marshal(coreValue)
	if err != nil {
		b.Fatal("marshal benchmark core:", err)
	}
	b.SetBytes(int64(len(core)))
	b.ReportAllocs()
	b.Run("streamed", func(b *testing.B) {
		b.ResetTimer()
		for index := 0; index < b.N; index++ {
			if err := writeHTMLProjectJSONToContext(context.Background(), io.Discard, core, nil); err != nil {
				b.Fatal("stream project JSON:", err)
			}
		}
	})
	b.Run("RawMessage-map-marshal", func(b *testing.B) {
		b.ResetTimer()
		for index := 0; index < b.N; index++ {
			var payload map[string]json.RawMessage
			if err := json.Unmarshal(core, &payload); err != nil {
				b.Fatal("decode RawMessage map:", err)
			}
			encoded, err := json.Marshal(payload)
			if err != nil {
				b.Fatal("marshal RawMessage map:", err)
			}
			if _, err := io.Discard.Write(encoded); err != nil {
				b.Fatal("discard encoded payload:", err)
			}
		}
	})
}
