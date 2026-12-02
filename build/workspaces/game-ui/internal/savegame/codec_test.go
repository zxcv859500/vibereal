package savegame

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math"
	"reflect"
	"strings"
	"testing"

	"vibereal.studio/editor/internal/gameidentity"
)

func sampleMetadata(t *testing.T) Metadata {
	t.Helper()
	id, err := gameidentity.Parse("12345678-1234-4234-8234-123456789abc")
	if err != nil {
		t.Fatal(err)
	}
	return Metadata{GameID: id, Slot: "manual-1", Label: "첫 번째 저장 🦊", SavedAt: "2026-12-02T03:04:05.123456789Z", PlayTimeMS: 12345, LevelID: "level_A-2", ContentHash: strings.Repeat("ab", 32), DataVersion: 1, RuntimeVersion: 1}
}

func metadataBytes(t *testing.T, metadata Metadata) []byte {
	t.Helper()
	raw, err := json.Marshal(metadata)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// An independent test-side writer permits noncanonical JSON and corrupt
// metadata with a correct checksum. It never uses Encode or checksum.
func fixtureContainer(metadata, payload []byte) []byte {
	var result bytes.Buffer
	result.WriteString("VIBEREAL-SAVE\x00\x00\x00")
	_ = binary.Write(&result, binary.LittleEndian, uint16(1))
	_ = binary.Write(&result, binary.LittleEndian, uint16(0))
	_ = binary.Write(&result, binary.LittleEndian, uint32(len(metadata)))
	_ = binary.Write(&result, binary.LittleEndian, uint64(len(payload)))
	signed := append([]byte("ViberealSaveV1\x00"), result.Bytes()...)
	signed = append(signed, metadata...)
	signed = append(signed, payload...)
	digest := sha256.Sum256(signed)
	result.Write(digest[:])
	result.Write(metadata)
	result.Write(payload)
	return result.Bytes()
}

func changeJSON(t *testing.T, original []byte, key, raw string) []byte {
	t.Helper()
	var value map[string]json.RawMessage
	if err := json.Unmarshal(original, &value); err != nil {
		t.Fatal(err)
	}
	if raw == "" {
		delete(value, key)
	} else {
		value[key] = json.RawMessage(raw)
	}
	result, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func rejected(t *testing.T, raw []byte, want error) {
	t.Helper()
	before := bytes.Clone(raw)
	got, err := Decode(raw)
	if !errors.Is(err, want) || !reflect.DeepEqual(got, Document{}) {
		t.Fatalf("Decode error=%v document=%#v; want %v and empty result", err, got, want)
	}
	if !bytes.Equal(raw, before) {
		t.Fatal("failed decode changed original bytes")
	}
}

func TestCodecWireContractAndOwnership(t *testing.T) {
	metadata := sampleMetadata(t)
	payload := []byte{0, 255, '{', 0, 1, 2, 3} // Deliberately not JSON.
	before := bytes.Clone(payload)
	raw, err := Encode(metadata, payload)
	if err != nil {
		t.Fatal(err)
	}
	meta := metadataBytes(t, metadata)
	want := fixtureContainer(meta, payload)
	if !bytes.Equal(raw, want) {
		t.Fatal("wire format differs from independent fixed-header/domain writer")
	}
	if len(raw) != 64+len(meta)+len(payload) || string(raw[:16]) != "VIBEREAL-SAVE\x00\x00\x00" || !bytes.Equal(raw[16:20], []byte{1, 0, 0, 0}) {
		t.Fatal("header layout is not format1/flags0/64 bytes")
	}
	if !bytes.Equal(before, payload) {
		t.Fatal("encode changed source payload")
	}
	payload[0] = 99
	if !bytes.Equal(raw, want) {
		t.Fatal("encoded output aliases payload")
	}
	decoded, err := Decode(raw)
	if err != nil || decoded.Metadata != metadata || !bytes.Equal(decoded.Checkpoint, before) {
		t.Fatalf("round trip: %#v, %v", decoded, err)
	}
	revision := sha256.Sum256(raw)
	if decoded.Revision != hex.EncodeToString(revision[:]) {
		t.Fatal("revision must hash the entire encoded file")
	}
	raw[len(raw)-1] ^= 1
	if !bytes.Equal(decoded.Checkpoint, before) {
		t.Fatal("decoded payload aliases encoded input")
	}
	raw[len(raw)-1] ^= 1
	decoded.Checkpoint[0] = 88
	if !bytes.Equal(raw, want) {
		t.Fatal("changing decoded payload changed input")
	}
	read, err := Read(bytes.NewReader(raw))
	if err != nil || read.Metadata != metadata || !bytes.Equal(read.Checkpoint, before) || read.Revision != decoded.Revision {
		t.Fatalf("Read differs from Decode: %v", err)
	}
}

func TestCodecMetadataValueBoundaries(t *testing.T) {
	valid := []struct {
		name string
		edit func(*Metadata)
	}{
		{"emptyLabel", func(m *Metadata) { m.Label = "" }},
		{"unicode80", func(m *Metadata) { m.Label = strings.Repeat("🦊", 80) }},
		{"interiorSpace", func(m *Metadata) { m.Label = "한 글" }},
		{"literalReplacementRune", func(m *Metadata) { m.Label = "a�b" }},
		{"auto", func(m *Metadata) { m.Slot = "auto" }},
		{"manual2", func(m *Metadata) { m.Slot = "manual-2" }},
		{"manual3", func(m *Metadata) { m.Slot = "manual-3" }},
		{"wholeSecond", func(m *Metadata) { m.SavedAt = "2026-12-02T03:04:05Z" }},
		{"millisecond", func(m *Metadata) { m.SavedAt = "2026-12-02T03:04:05.001Z" }},
		{"maxSafePlayTime", func(m *Metadata) { m.PlayTimeMS = MaxPlayTimeMS }},
		{"zeroPlayTime", func(m *Metadata) { m.PlayTimeMS = 0 }},
		{"maxLevelID", func(m *Metadata) { m.LevelID = strings.Repeat("A", 64) }},
		{"futureVersionsNotPlaybackApproval", func(m *Metadata) { m.DataVersion = math.MaxUint32; m.RuntimeVersion = math.MaxUint32 }},
	}
	for _, test := range valid {
		t.Run(test.name, func(t *testing.T) {
			metadata := sampleMetadata(t)
			test.edit(&metadata)
			raw, err := Encode(metadata, []byte{255})
			if err != nil {
				t.Fatal(err)
			}
			doc, err := Decode(raw)
			if err != nil || doc.Metadata != metadata {
				t.Fatalf("metadata changed: %v", err)
			}
		})
	}
	invalid := []struct {
		name string
		edit func(*Metadata)
	}{
		{"zeroID", func(m *Metadata) { m.GameID = gameidentity.ID{} }},
		{"manual0", func(m *Metadata) { m.Slot = "manual-0" }},
		{"manual4", func(m *Metadata) { m.Slot = "manual-4" }},
		{"slotWhitespace", func(m *Metadata) { m.Slot = "auto " }},
		{"slotPath", func(m *Metadata) { m.Slot = "../auto" }},
		{"unicode81", func(m *Metadata) { m.Label = strings.Repeat("🦊", 81) }},
		{"leadingSpace", func(m *Metadata) { m.Label = " hello" }},
		{"trailingUnicodeSpace", func(m *Metadata) { m.Label = "hello\u00a0" }},
		{"labelInvalidUTF8", func(m *Metadata) { m.Label = string([]byte{0xff}) }},
		{"labelNUL", func(m *Metadata) { m.Label = "a\x00b" }},
		{"labelC0", func(m *Metadata) { m.Label = "a\x1fb" }},
		{"labelDEL", func(m *Metadata) { m.Label = "a\x7fb" }},
		{"labelC1", func(m *Metadata) { m.Label = "a\u0085b" }},
		{"labelLineSeparator", func(m *Metadata) { m.Label = "a\u2028b" }},
		{"labelParagraphSeparator", func(m *Metadata) { m.Label = "a\u2029b" }},
		{"offsetUTC", func(m *Metadata) { m.SavedAt = "2026-12-02T03:04:05+00:00" }},
		{"offsetOther", func(m *Metadata) { m.SavedAt = "2026-12-02T03:04:05+09:00" }},
		{"trailingFractionZero", func(m *Metadata) { m.SavedAt = "2026-12-02T03:04:05.120Z" }},
		{"zeroFraction", func(m *Metadata) { m.SavedAt = "2026-12-02T03:04:05.0Z" }},
		{"commaFraction", func(m *Metadata) { m.SavedAt = "2026-12-02T03:04:05,1Z" }},
		{"tooPrecise", func(m *Metadata) { m.SavedAt = "2026-12-02T03:04:05.1234567891Z" }},
		{"badCalendar", func(m *Metadata) { m.SavedAt = "2026-02-30T00:00:00Z" }},
		{"nonCanonicalHour", func(m *Metadata) { m.SavedAt = "2026-12-02T3:04:05Z" }},
		{"unsafePlayTime", func(m *Metadata) { m.PlayTimeMS = MaxPlayTimeMS + 1 }},
		{"emptyLevel", func(m *Metadata) { m.LevelID = "" }},
		{"longLevel", func(m *Metadata) { m.LevelID = strings.Repeat("a", 65) }},
		{"unicodeLevel", func(m *Metadata) { m.LevelID = "레벨" }},
		{"pathLevel", func(m *Metadata) { m.LevelID = "a/b" }},
		{"uppercaseHash", func(m *Metadata) { m.ContentHash = strings.Repeat("AB", 32) }},
		{"shortHash", func(m *Metadata) { m.ContentHash = strings.Repeat("a", 63) }},
		{"nonhexHash", func(m *Metadata) { m.ContentHash = strings.Repeat("g", 64) }},
		{"zeroDataVersion", func(m *Metadata) { m.DataVersion = 0 }},
		{"zeroRuntimeVersion", func(m *Metadata) { m.RuntimeVersion = 0 }},
	}
	for _, test := range invalid {
		t.Run(test.name, func(t *testing.T) {
			metadata := sampleMetadata(t)
			test.edit(&metadata)
			before := metadata
			payload := []byte{1, 2, 3}
			raw, err := Encode(metadata, payload)
			if !errors.Is(err, ErrInvalidMetadata) || raw != nil || metadata != before || !bytes.Equal(payload, []byte{1, 2, 3}) {
				t.Fatalf("invalid metadata accepted or repaired: %v", err)
			}
			// Invalid UTF-8 would be repaired by json.Marshal; wire tests below
			// inject it directly. Zero ID itself cannot be marshaled.
			if test.name != "zeroID" && test.name != "labelInvalidUTF8" {
				rejected(t, fixtureContainer(metadataBytes(t, metadata), payload), ErrInvalidMetadata)
			}
		})
	}
}

func TestCodecStrictMetadataJSON(t *testing.T) {
	meta := metadataBytes(t, sampleMetadata(t))
	fields := []string{"gameId", "slot", "label", "savedAt", "playTimeMs", "levelId", "contentHash", "dataVersion", "runtimeVersion"}
	for _, key := range fields {
		t.Run("missing_"+key, func(t *testing.T) {
			rejected(t, fixtureContainer(changeJSON(t, meta, key, ""), []byte{1}), ErrInvalidMetadata)
		})
		t.Run("null_"+key, func(t *testing.T) {
			rejected(t, fixtureContainer(changeJSON(t, meta, key, "null"), []byte{1}), ErrInvalidMetadata)
		})
	}
	for name, raw := range map[string][]byte{
		"unknown":              changeJSON(t, meta, "extra", "true"),
		"caseAlias":            changeJSON(t, meta, "GameId", `"12345678-1234-4234-8234-123456789abc"`),
		"duplicate":            append(append([]byte{}, meta[:len(meta)-1]...), []byte(`,"slot":"auto"}`)...),
		"escapedDuplicate":     append(append([]byte{}, meta[:len(meta)-1]...), []byte(`,"\u0073lot":"auto"}`)...),
		"nestedObject":         changeJSON(t, meta, "label", `{"a":1,"a":2}`),
		"array":                changeJSON(t, meta, "label", `[]`),
		"bool":                 changeJSON(t, meta, "label", `false`),
		"numericString":        changeJSON(t, meta, "playTimeMs", `"1"`),
		"float":                changeJSON(t, meta, "playTimeMs", `1.0`),
		"exponent":             changeJSON(t, meta, "playTimeMs", `1e0`),
		"negative":             changeJSON(t, meta, "playTimeMs", `-1`),
		"uint64Overflow":       changeJSON(t, meta, "playTimeMs", `18446744073709551616`),
		"uint32Overflow":       changeJSON(t, meta, "runtimeVersion", `4294967296`),
		"negativeVersion":      changeJSON(t, meta, "dataVersion", `-1`),
		"uppercaseID":          changeJSON(t, meta, "gameId", `"12345678-1234-4234-8234-123456789ABC"`),
		"wrongUUIDVersion":     changeJSON(t, meta, "gameId", `"12345678-1234-1234-8234-123456789abc"`),
		"trailingDocument":     append(bytes.Clone(meta), []byte(` {}`)...),
		"trailingGarbage":      append(bytes.Clone(meta), 'x'),
		"outerArray":           append(append([]byte{'['}, meta...), ']'),
		"outerNull":            []byte(`null`),
		"unpairedHigh":         bytes.Replace(meta, []byte(`"label":"`), []byte(`"label":"\ud800`), 1),
		"unpairedLow":          bytes.Replace(meta, []byte(`"label":"`), []byte(`"label":"\udfff`), 1),
		"highFollowedByNonLow": bytes.Replace(meta, []byte(`"label":"`), []byte(`"label":"\ud800\u0041`), 1),
		"invalidUTF8":          bytes.Replace(meta, []byte(`"label":"`), []byte{'"', 'l', 'a', 'b', 'e', 'l', '"', ':', '"', 0xff}, 1),
	} {
		t.Run(name, func(t *testing.T) { rejected(t, fixtureContainer(raw, []byte{1}), ErrInvalidMetadata) })
	}
	t.Run("permittedEscapesWhitespaceAndOrder", func(t *testing.T) {
		raw := changeJSON(t, meta, "label", `"\ud83e\udd8a \\ud800 \"ok\""`)
		raw = bytes.Replace(raw, []byte(`"gameId"`), []byte(`"\u0067ameId"`), 1)
		raw = append(append([]byte(" \n\t"), raw...), []byte("\r\n ")...)
		doc, err := Decode(fixtureContainer(raw, []byte{1}))
		if err != nil || doc.Metadata.Label != "🦊 \\ud800 \"ok\"" {
			t.Fatalf("valid string escapes rejected or repaired: %q %v", doc.Metadata.Label, err)
		}
	})
}

func TestCodecHeaderChecksumAndLengths(t *testing.T) {
	meta := metadataBytes(t, sampleMetadata(t))
	base := fixtureContainer(meta, []byte{0, 1, 2, 3})
	for n := 0; n < 64; n++ {
		rejected(t, base[:n], ErrInvalidContainer)
	}
	for name, edit := range map[string]func([]byte){
		"magic":              func(b []byte) { b[0] ^= 1 },
		"magicPadding":       func(b []byte) { b[15] = 1 },
		"format0":            func(b []byte) { binary.LittleEndian.PutUint16(b[16:18], 0) },
		"futureFormat":       func(b []byte) { binary.LittleEndian.PutUint16(b[16:18], 2) },
		"flags":              func(b []byte) { b[18] = 1 },
		"metadata0":          func(b []byte) { binary.LittleEndian.PutUint32(b[20:24], 0) },
		"metadataTooLarge":   func(b []byte) { binary.LittleEndian.PutUint32(b[20:24], MaxMetadataBytes+1) },
		"metadataMaxUint":    func(b []byte) { binary.LittleEndian.PutUint32(b[20:24], math.MaxUint32) },
		"payload0":           func(b []byte) { binary.LittleEndian.PutUint64(b[24:32], 0) },
		"payloadTooLarge":    func(b []byte) { binary.LittleEndian.PutUint64(b[24:32], MaxCheckpointBytes+1) },
		"payloadOverflow":    func(b []byte) { binary.LittleEndian.PutUint64(b[24:32], math.MaxUint64) },
		"wrongSmallerLength": func(b []byte) { binary.LittleEndian.PutUint64(b[24:32], 3) },
		"wrongLargerLength":  func(b []byte) { binary.LittleEndian.PutUint64(b[24:32], 5) },
	} {
		t.Run(name, func(t *testing.T) { raw := bytes.Clone(base); edit(raw); rejected(t, raw, ErrInvalidContainer) })
	}
	t.Run("truncatedBody", func(t *testing.T) { rejected(t, base[:len(base)-1], ErrInvalidContainer) })
	t.Run("trailingByte", func(t *testing.T) { rejected(t, append(bytes.Clone(base), 0), ErrInvalidContainer) })
	for name, index := range map[string]int{"digest": 32, "metadata": 65, "payload": len(base) - 1} {
		t.Run(name, func(t *testing.T) { raw := bytes.Clone(base); raw[index] ^= 1; rejected(t, raw, ErrChecksum) })
	}
	t.Run("digestIsNotRevision", func(t *testing.T) {
		doc, err := Decode(base)
		if err != nil || doc.Revision == hex.EncodeToString(base[32:64]) {
			t.Fatal("revision incorrectly uses the domain checksum")
		}
		padded := fixtureContainer(append(bytes.Clone(meta), ' '), []byte{0, 1, 2, 3})
		other, err := Decode(padded)
		if err != nil || doc.Metadata != other.Metadata || doc.Revision == other.Revision {
			t.Fatal("CAS revision must distinguish exact file bytes")
		}
	})
	t.Run("maximumSizes", func(t *testing.T) {
		padded := append(bytes.Clone(meta), bytes.Repeat([]byte{' '}, MaxMetadataBytes-len(meta))...)
		payload := bytes.Repeat([]byte{0xa5}, MaxCheckpointBytes)
		raw := fixtureContainer(padded, payload)
		if len(raw) != MaxFileBytes {
			t.Fatal("maximum fixture size")
		}
		doc, err := Read(bytes.NewReader(raw))
		if err != nil || len(doc.Checkpoint) != MaxCheckpointBytes || !bytes.Equal(doc.Checkpoint, payload) {
			t.Fatalf("max-sized valid container: %v", err)
		}
		encoded, err := Encode(sampleMetadata(t), payload)
		if err != nil || len(encoded) != 64+len(meta)+MaxCheckpointBytes {
			t.Fatalf("encode maximum checkpoint: %v", err)
		}
	})
	for _, size := range []int{0, MaxCheckpointBytes + 1} {
		payload := make([]byte, size)
		raw, err := Encode(sampleMetadata(t), payload)
		if !errors.Is(err, ErrInvalidContainer) || raw != nil {
			t.Fatalf("checkpoint size %d: %v", size, err)
		}
	}
}

type observedReader struct {
	data   []byte
	read   int
	failAt int
	err    error
}

func (r *observedReader) Read(p []byte) (int, error) {
	if r.err != nil && r.read >= r.failAt {
		return 0, r.err
	}
	if r.read == len(r.data) {
		return 0, io.EOF
	}
	end := len(r.data)
	if r.err != nil && r.failAt < end {
		end = r.failAt
	}
	n := copy(p, r.data[r.read:end])
	r.read += n
	return n, nil
}

func TestCodecReadBoundsAndIOFailures(t *testing.T) {
	base := fixtureContainer(metadataBytes(t, sampleMetadata(t)), []byte{1, 2, 3})
	t.Run("oversizedHeaderDoesNotReadBody", func(t *testing.T) {
		raw := bytes.Clone(base)
		binary.LittleEndian.PutUint64(raw[24:32], math.MaxUint64)
		reader := &observedReader{data: raw}
		if _, err := Read(reader); !errors.Is(err, ErrInvalidContainer) || reader.read != 64 {
			t.Fatalf("unbounded or successful read: %d %v", reader.read, err)
		}
	})
	t.Run("oneTrailingByteOnly", func(t *testing.T) {
		reader := &observedReader{data: append(bytes.Clone(base), bytes.Repeat([]byte{1}, 4096)...)}
		if _, err := Read(reader); !errors.Is(err, ErrInvalidContainer) || reader.read != len(base)+1 {
			t.Fatalf("trailing read: %d %v", reader.read, err)
		}
	})
	for _, at := range []int{0, 20, 64, 69, len(base)} {
		failure := errors.New("injected reader failure")
		reader := &observedReader{data: base, failAt: at, err: failure}
		doc, err := Read(reader)
		if !errors.Is(err, ErrInvalidContainer) || !errors.Is(err, failure) || !reflect.DeepEqual(doc, Document{}) || reader.read != at {
			t.Fatalf("failure at %d: consumed=%d error=%v", at, reader.read, err)
		}
	}
	for _, length := range []int{0, 63, 64, len(base) - 1} {
		if doc, err := Read(bytes.NewReader(base[:length])); !errors.Is(err, ErrInvalidContainer) || !reflect.DeepEqual(doc, Document{}) {
			t.Fatalf("short read %d: %v", length, err)
		}
	}
	if _, err := Read(nil); !errors.Is(err, ErrInvalidContainer) {
		t.Fatal("nil reader accepted")
	}
	corrupt := bytes.Clone(base)
	corrupt[len(corrupt)-1] ^= 1
	if _, err := Read(bytes.NewReader(corrupt)); !errors.Is(err, ErrChecksum) {
		t.Fatal("Read bypassed integrity validation")
	}
}
