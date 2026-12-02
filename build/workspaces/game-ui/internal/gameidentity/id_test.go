package gameidentity

import (
	"bytes"
	"encoding"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
)

var (
	_ encoding.TextMarshaler   = ID{}
	_ encoding.TextUnmarshaler = (*ID)(nil)
	_ json.Marshaler           = ID{}
	_ json.Unmarshaler         = (*ID)(nil)
)

const canonical = "00112233-4455-4677-8899-aabbccddeeff"

func parsed(t *testing.T, value string) ID {
	t.Helper()
	id, err := Parse(value)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestCanonicalRoundTrip(t *testing.T) {
	for _, value := range []string{canonical, "00000000-0000-4000-8000-000000000000", "ffffffff-ffff-4fff-bfff-ffffffffffff", "01234567-89ab-4cde-9fab-0123456789ab", "01234567-89ab-4cde-afab-0123456789ab"} {
		t.Run(value, func(t *testing.T) {
			id := parsed(t, value)
			if id.Validate() != nil || Validate(id) != nil {
				t.Fatal("valid identity failed validation")
			}
			text, err := id.String()
			if err != nil || text != value {
				t.Fatalf("String = %q, %v", text, err)
			}
			raw, err := id.MarshalText()
			if err != nil || string(raw) != value {
				t.Fatalf("text = %q, %v", raw, err)
			}
			var restored ID
			if err = restored.UnmarshalText(raw); err != nil || restored != id {
				t.Fatalf("text restore = %v", err)
			}
			raw, err = json.Marshal(id)
			if err != nil || string(raw) != `"`+value+`"` {
				t.Fatalf("JSON = %q, %v", raw, err)
			}
			if err = json.Unmarshal(raw, &restored); err != nil || restored != id {
				t.Fatalf("JSON restore = %v", err)
			}
			// Text marshaling also makes ID a usable comparable map key.
			original := map[ID]int{id: 3}
			raw, err = json.Marshal(original)
			if err != nil {
				t.Fatal(err)
			}
			var table map[ID]int
			if err = json.Unmarshal(raw, &table); err != nil || table[id] != 3 {
				t.Fatalf("map key restore = %v", err)
			}
		})
	}
}

func TestInvalidTextPreservesReceiver(t *testing.T) {
	values := []string{"", "null", " ", "\t", canonical + " ", " " + canonical, canonical + "\n", strings.ToUpper(canonical), strings.ReplaceAll(canonical, "-", ""), "{" + canonical + "}", "urn:uuid:" + canonical, "00112233_4455-4677-8899-aabbccddeeff", "g0112233-4455-4677-8899-aabbccddeeff", "00112233-4455-4677-8899-aabbccddee\x00f", "00112233-4455-4677-8899-aabbccddee\xfff", "00112233-4455-4677-8899-aabbccddeé", "00000000-0000-0000-0000-000000000000"}
	for _, version := range "012356789abcdef" {
		values = append(values, canonical[:14]+string(version)+canonical[15:])
	}
	for _, variant := range "01234567cdef" {
		values = append(values, canonical[:19]+string(variant)+canonical[20:])
	}
	for _, value := range values {
		t.Run(value, func(t *testing.T) {
			id, err := Parse(value)
			if !errors.Is(err, ErrInvalidID) || id != (ID{}) {
				t.Fatalf("Parse accepted invalid input: %v", err)
			}
			before := parsed(t, canonical)
			receiver := before
			if err = receiver.UnmarshalText([]byte(value)); !errors.Is(err, ErrInvalidID) || receiver != before {
				t.Fatalf("invalid text mutated receiver: %v", err)
			}
		})
	}
}

func TestInvalidJSONPreservesReceiver(t *testing.T) {
	values := [][]byte{nil, {}, []byte("null"), []byte(" null "), []byte("1"), []byte("1.0"), []byte("true"), []byte("{}"), []byte("[]"), []byte(`""`), []byte(`" ` + canonical + `"`), []byte(`"` + canonical + `\n"`), []byte(`"` + strings.ToUpper(canonical) + `"`), []byte(`"` + canonical + `" null`), []byte(`"00112233-4455-4677-8899-aabbccdde\ud800"`), []byte(`"00112233-4455-4677-8899-aabbccdde\udc00"`), []byte("\"00112233-4455-4677-8899-aabbccddee\xfff\"")}
	for _, value := range values {
		t.Run(string(value), func(t *testing.T) {
			before := parsed(t, canonical)
			receiver := before
			if err := receiver.UnmarshalJSON(value); !errors.Is(err, ErrInvalidID) || receiver != before {
				t.Fatalf("invalid JSON accepted or mutated receiver: %v", err)
			}
		})
	}
	var id ID
	if err := json.Unmarshal([]byte(" \n\"\\u00300112233-4455-4677-8899-aabbccddeeff\"\t"), &id); err != nil || id != parsed(t, canonical) {
		t.Fatalf("valid JSON syntax whitespace/escape rejected: %v", err)
	}
}

func TestZeroAndMalformedValuesCannotBeSerialized(t *testing.T) {
	badVersion, badVariant := parsed(t, canonical), parsed(t, canonical)
	badVersion.bytes[6] = 0x70
	badVariant.bytes[8] = 0xc0
	for _, id := range []ID{{}, badVersion, badVariant} {
		if !errors.Is(Validate(id), ErrInvalidID) {
			t.Fatal("invalid ID validated")
		}
		if value, err := id.String(); value != "" || !errors.Is(err, ErrInvalidID) {
			t.Fatal("invalid ID formatted")
		}
		if value, err := id.MarshalText(); value != nil || !errors.Is(err, ErrInvalidID) {
			t.Fatal("invalid ID text serialized")
		}
		if value, err := json.Marshal(id); value != nil || !errors.Is(err, ErrInvalidID) {
			t.Fatal("invalid ID JSON serialized")
		}
		if value, err := json.Marshal(struct{ GameID ID }{id}); value != nil || !errors.Is(err, ErrInvalidID) {
			t.Fatal("invalid nested ID JSON serialized")
		}
	}
}

func TestNilReceiversAndDocumentPresenceBoundary(t *testing.T) {
	var nilID *ID
	if err := nilID.UnmarshalText([]byte(canonical)); !errors.Is(err, ErrNilReceiver) {
		t.Fatal("nil text receiver did not fail")
	}
	if err := nilID.UnmarshalJSON([]byte(`"` + canonical + `"`)); !errors.Is(err, ErrNilReceiver) {
		t.Fatal("nil JSON receiver did not fail")
	}
	var value struct {
		GameID ID `json:"gameId"`
	}
	if err := json.Unmarshal([]byte(`{"gameId":null}`), &value); !errors.Is(err, ErrInvalidID) {
		t.Fatal("null value-field identity accepted")
	}
	// The enclosing parser must require the property: absent fields skip methods.
	if err := json.Unmarshal([]byte(`{}`), &value); err != nil || !errors.Is(value.GameID.Validate(), ErrInvalidID) {
		t.Fatal("missing-field boundary changed")
	}
	// encoding/json explicitly bypasses MarshalJSON for nil pointers. Required
	// identity must be a value field plus envelope validation, not a *ID field.
	if raw, err := json.Marshal(nilID); err != nil || string(raw) != "null" {
		t.Fatal("nil pointer standard-library boundary changed")
	}
}

func TestGenerationAndEntropyFailure(t *testing.T) {
	for _, fill := range []byte{0, 0xff, 0x55} {
		id, err := newFromReader(bytes.NewReader(bytes.Repeat([]byte{fill}, 16)))
		if err != nil || id.Validate() != nil {
			t.Fatalf("generation = %v", err)
		}
		for index, value := range id.bytes {
			want := fill
			if index == 6 {
				want = fill&15 | 0x40
			}
			if index == 8 {
				want = fill&63 | 0x80
			}
			if value != want {
				t.Fatal("generation discarded random bits")
			}
		}
	}
	for _, size := range []int{0, 1, 15} {
		id, err := newFromReader(bytes.NewReader(make([]byte, size)))
		if err == nil || id != (ID{}) || !(errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)) {
			t.Fatal("partial entropy did not return zero and error")
		}
	}
	failure := errors.New("entropy unavailable")
	if id, err := newFromReader(errorReader{failure}); id != (ID{}) || !errors.Is(err, failure) {
		t.Fatal("entropy error lost")
	}
	seen := map[ID]bool{}
	for range 32 {
		id, err := New()
		if err != nil || id.Validate() != nil || seen[id] {
			t.Fatalf("cryptographic generation = %v", err)
		}
		seen[id] = true
	}
}

type errorReader struct{ err error }

func (r errorReader) Read([]byte) (int, error) { return 0, r.err }
