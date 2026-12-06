// Package gameidentity defines the permanent identity of a game independently
// of its name, location and release version. Only New generates an identity;
// parsing, validation and serialization never repair or generate one.
//
// Persist ID as a required value field and validate the enclosing document.
// encoding/json bypasses methods for nil pointers and absent fields, so a
// pointer field cannot enforce required/non-null identity through this package.
package gameidentity

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"unicode/utf8"
)

var (
	ErrInvalidID   = errors.New("game identity must be a canonical lowercase UUIDv4")
	ErrNilReceiver = errors.New("game identity receiver is nil")
)

// ID is a comparable UUIDv4 with no exported mutable representation. Its zero
// value is invalid and cannot be serialized as an empty or all-zero identity.
type ID struct {
	bytes [16]byte
}

// New uses the operating system's cryptographic random source. Call it only
// when creating or explicitly forking an authored game project, or enabling
// saves for a project that has no identity. Persist only if that transaction
// commits. Reading, playing "new game", restarting, or updating a game must
// retain its existing identity rather than generate another one.
func New() (ID, error) {
	return newFromReader(rand.Reader)
}

func newFromReader(source io.Reader) (ID, error) {
	var id ID
	if _, err := io.ReadFull(source, id.bytes[:]); err != nil {
		return ID{}, fmt.Errorf("generate game identity: %w", err)
	}
	id.bytes[6] = id.bytes[6]&0x0f | 0x40
	id.bytes[8] = id.bytes[8]&0x3f | 0x80
	return id, nil
}

// Parse accepts exactly the canonical 8-4-4-4-12 lowercase hexadecimal form,
// version 4 and the RFC variant (10xx). It does not trim or normalize input.
func Parse(value string) (ID, error) {
	if len(value) != 36 || !utf8.ValidString(value) {
		return ID{}, ErrInvalidID
	}
	var id ID
	for index, position := 0, 0; position < len(value); {
		if position == 8 || position == 13 || position == 18 || position == 23 {
			if value[position] != '-' {
				return ID{}, ErrInvalidID
			}
			position++
			continue
		}
		hi, ok := hexDigit(value[position])
		if !ok {
			return ID{}, ErrInvalidID
		}
		lo, ok := hexDigit(value[position+1])
		if !ok {
			return ID{}, ErrInvalidID
		}
		id.bytes[index] = hi<<4 | lo
		index++
		position += 2
	}
	if err := id.Validate(); err != nil {
		return ID{}, err
	}
	return id, nil
}

func hexDigit(value byte) (byte, bool) {
	switch {
	case value >= '0' && value <= '9':
		return value - '0', true
	case value >= 'a' && value <= 'f':
		return value - 'a' + 10, true
	default:
		return 0, false
	}
}

// Validate rejects zero and any value with the wrong UUID version or variant.
func Validate(id ID) error {
	return id.Validate()
}

func (id ID) Validate() error {
	if id.bytes[6]>>4 != 4 || id.bytes[8]>>6 != 2 {
		return ErrInvalidID
	}
	return nil
}

// String returns the canonical identity, or an error for an invalid ID. The
// error-returning signature intentionally does not implement fmt.Stringer.
func (id ID) String() (string, error) {
	if err := id.Validate(); err != nil {
		return "", err
	}
	const digits = "0123456789abcdef"
	var text [36]byte
	position := 0
	for index, value := range id.bytes {
		if index == 4 || index == 6 || index == 8 || index == 10 {
			text[position] = '-'
			position++
		}
		text[position], text[position+1] = digits[value>>4], digits[value&15]
		position += 2
	}
	return string(text[:]), nil
}

func (id ID) MarshalText() ([]byte, error) {
	value, err := id.String()
	if err != nil {
		return nil, err
	}
	return []byte(value), nil
}

// UnmarshalText commits only a valid complete identity. Failure leaves the
// previous value unchanged, including when decoding into an existing slot.
func (id *ID) UnmarshalText(data []byte) error {
	if id == nil {
		return ErrNilReceiver
	}
	next, err := Parse(string(data))
	if err != nil {
		return err
	}
	*id = next
	return nil
}

func (id ID) MarshalJSON() ([]byte, error) {
	value, err := id.String()
	if err != nil {
		return nil, err
	}
	return json.Marshal(value)
}

// UnmarshalJSON accepts a JSON string containing a canonical identity. JSON
// syntax whitespace and escapes are permitted; whitespace or repaired Unicode
// inside the decoded ID is not. null and non-string JSON values are rejected.
func (id *ID) UnmarshalJSON(data []byte) error {
	if id == nil {
		return ErrNilReceiver
	}
	if !utf8.Valid(data) {
		return ErrInvalidID
	}
	var value string
	if err := json.Unmarshal(data, &value); err != nil {
		return fmt.Errorf("decode game identity: %w", ErrInvalidID)
	}
	return id.UnmarshalText([]byte(value))
}
