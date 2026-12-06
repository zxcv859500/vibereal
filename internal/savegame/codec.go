// Package savegame provides save containers and host-owned filesystem slots.
// Codec functions encode/decode bounded, checksummed containers; they do not
// open slots, authorize a game, validate checkpoint semantics or decide runtime
// compatibility. In particular, a successfully decoded future RuntimeVersion
// MUST still pass the loader's compatibility and full-world validation before
// replay. Checkpoint bytes are opaque; they need not be JSON.
//
// SHA-256 detects corruption, not forgery. Document.Revision identifies exact
// container bytes; Store uses a separate index revision for compare-and-swap.
package savegame

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"vibereal.studio/editor/internal/gameidentity"
)

const (
	ContainerFormat    = 1
	HeaderBytes        = 64
	MaxMetadataBytes   = 16 << 10
	MaxCheckpointBytes = 16 << 20
	MaxFileBytes       = HeaderBytes + MaxMetadataBytes + MaxCheckpointBytes
	MaxPlayTimeMS      = uint64(1<<53 - 1)
	MaxLabelRunes      = 80

	magic          = "VIBEREAL-SAVE\x00\x00\x00"
	checksumDomain = "ViberealSaveV1\x00"
)

var (
	ErrInvalidContainer = errors.New("invalid save container")
	ErrInvalidMetadata  = errors.New("invalid save metadata")
	ErrChecksum         = errors.New("save checksum mismatch")
)

// Metadata is flat and required in full, including an empty Label. GameID is a
// value so that missing/null identity cannot bypass the enclosing validation.
type Metadata struct {
	GameID         gameidentity.ID `json:"gameId"`
	Slot           string          `json:"slot"`
	Label          string          `json:"label"`
	SavedAt        string          `json:"savedAt"`
	PlayTimeMS     uint64          `json:"playTimeMs"`
	LevelID        string          `json:"levelId"`
	ContentHash    string          `json:"contentHash"`
	DataVersion    uint32          `json:"dataVersion"`
	RuntimeVersion uint32          `json:"runtimeVersion"`
}

// Document owns its Checkpoint slice. Changing a decoded document cannot change
// the caller's encoded input, and changing that input cannot change Document.
type Document struct {
	Metadata   Metadata
	Checkpoint []byte
	Revision   string
}

// ValidateMetadata checks container metadata only. Positive data/runtime
// versions are representable here regardless of the current engine version.
func ValidateMetadata(value Metadata) error {
	invalid := func(field string) error { return fmt.Errorf("%w: %s", ErrInvalidMetadata, field) }
	if value.GameID.Validate() != nil {
		return invalid("gameId")
	}
	if value.Slot != "auto" && value.Slot != "manual-1" && value.Slot != "manual-2" && value.Slot != "manual-3" {
		return invalid("slot")
	}
	if err := ValidateLabel(value.Label); err != nil {
		return err
	}
	timestamp, err := time.Parse(time.RFC3339Nano, value.SavedAt)
	if err != nil || timestamp.UTC().Format(time.RFC3339Nano) != value.SavedAt {
		return invalid("savedAt")
	}
	if value.PlayTimeMS > MaxPlayTimeMS {
		return invalid("playTimeMs")
	}
	// Matches enginewire.ValidID without importing engine or authoring code.
	if len(value.LevelID) < 1 || len(value.LevelID) > 64 {
		return invalid("levelId")
	}
	for _, c := range []byte(value.LevelID) {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-') {
			return invalid("levelId")
		}
	}
	if len(value.ContentHash) != 64 {
		return invalid("contentHash")
	}
	for _, c := range []byte(value.ContentHash) {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return invalid("contentHash")
		}
	}
	if value.DataVersion == 0 || value.RuntimeVersion == 0 {
		return invalid("dataVersion/runtimeVersion")
	}
	return nil
}

// ValidateLabel checks the user-visible slot label independently so IPC
// boundaries can reject malformed input before they begin a checkpoint.
func ValidateLabel(value string) error {
	if !utf8.ValidString(value) || strings.TrimSpace(value) != value || utf8.RuneCountInString(value) > MaxLabelRunes {
		return fmt.Errorf("%w: label", ErrInvalidMetadata)
	}
	for _, r := range value {
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			return fmt.Errorf("%w: label", ErrInvalidMetadata)
		}
	}
	return nil
}

// Encode returns new file bytes and never retains or modifies checkpoint.
func Encode(metadata Metadata, checkpoint []byte) ([]byte, error) {
	if err := ValidateMetadata(metadata); err != nil {
		return nil, err
	}
	if len(checkpoint) < 1 || len(checkpoint) > MaxCheckpointBytes {
		return nil, fmt.Errorf("%w: checkpoint length", ErrInvalidContainer)
	}
	meta, err := json.Marshal(metadata)
	if err != nil {
		return nil, fmt.Errorf("%w: JSON encoding", ErrInvalidMetadata)
	}
	if len(meta) > MaxMetadataBytes {
		return nil, fmt.Errorf("%w: metadata length", ErrInvalidContainer)
	}
	result := make([]byte, HeaderBytes+len(meta)+len(checkpoint))
	copy(result, magic)
	binary.LittleEndian.PutUint16(result[16:18], ContainerFormat)
	binary.LittleEndian.PutUint32(result[20:24], uint32(len(meta)))
	binary.LittleEndian.PutUint64(result[24:32], uint64(len(checkpoint)))
	copy(result[HeaderBytes:], meta)
	copy(result[HeaderBytes+len(meta):], checkpoint)
	digest := checksum(result)
	copy(result[32:HeaderBytes], digest[:])
	return result, nil
}

// Decode validates the entire container before returning an independently owned
// checkpoint. It deliberately accepts opaque bytes and future runtime versions.
// A loader must validate their semantics/compatibility before using them.
func Decode(data []byte) (Document, error) {
	metaSize, fileSize, err := parseHeader(data)
	if err != nil {
		return Document{}, err
	}
	if len(data) != fileSize {
		return Document{}, fmt.Errorf("%w: exact file length", ErrInvalidContainer)
	}
	digest := checksum(data)
	if !bytes.Equal(data[32:HeaderBytes], digest[:]) {
		return Document{}, ErrChecksum
	}
	metadata, err := decodeMetadata(data[HeaderBytes : HeaderBytes+metaSize])
	if err != nil {
		return Document{}, err
	}
	revision := sha256.Sum256(data)
	return Document{Metadata: metadata, Checkpoint: bytes.Clone(data[HeaderBytes+metaSize:]), Revision: hex.EncodeToString(revision[:])}, nil
}

// Read requires EOF immediately after one container. It checks the fixed header
// before allocating the declared body, and consumes at most MaxFileBytes+1.
// It does not close the reader or access a filesystem.
func Read(reader io.Reader) (Document, error) {
	if reader == nil {
		return Document{}, fmt.Errorf("%w: nil reader", ErrInvalidContainer)
	}
	var header [HeaderBytes]byte
	if _, err := io.ReadFull(reader, header[:]); err != nil {
		return Document{}, fmt.Errorf("%w: header read: %w", ErrInvalidContainer, err)
	}
	_, fileSize, err := parseHeader(header[:])
	if err != nil {
		return Document{}, err
	}
	data := make([]byte, fileSize)
	copy(data, header[:])
	if _, err := io.ReadFull(reader, data[HeaderBytes:]); err != nil {
		return Document{}, fmt.Errorf("%w: body read: %w", ErrInvalidContainer, err)
	}
	var trailing [1]byte
	if n, err := io.ReadFull(reader, trailing[:]); n != 0 || err != io.EOF {
		if n != 0 {
			return Document{}, fmt.Errorf("%w: trailing bytes", ErrInvalidContainer)
		}
		return Document{}, fmt.Errorf("%w: final read: %w", ErrInvalidContainer, err)
	}
	return Decode(data)
}

// All bounds are checked in uint64 before addition/conversion. The fixed upper
// bound is representable even on 32-bit hosts. No declared body is allocated.
func parseHeader(data []byte) (metadataSize, fileSize int, err error) {
	invalid := func(field string) (int, int, error) {
		return 0, 0, fmt.Errorf("%w: %s", ErrInvalidContainer, field)
	}
	if len(data) < HeaderBytes {
		return invalid("header length")
	}
	if string(data[:16]) != magic {
		return invalid("magic")
	}
	if binary.LittleEndian.Uint16(data[16:18]) != ContainerFormat || binary.LittleEndian.Uint16(data[18:20]) != 0 {
		return invalid("format/flags")
	}
	meta := uint64(binary.LittleEndian.Uint32(data[20:24]))
	payload := binary.LittleEndian.Uint64(data[24:32])
	if meta < 1 || meta > MaxMetadataBytes || payload < 1 || payload > MaxCheckpointBytes {
		return invalid("declared lengths")
	}
	return int(meta), int(HeaderBytes + meta + payload), nil
}

func checksum(data []byte) [sha256.Size]byte {
	hash := sha256.New()
	hash.Write([]byte(checksumDomain))
	hash.Write(data[:32])
	hash.Write(data[HeaderBytes:])
	var result [sha256.Size]byte
	copy(result[:], hash.Sum(nil))
	return result
}

func decodeMetadata(data []byte) (Metadata, error) {
	invalid := func() (Metadata, error) { return Metadata{}, ErrInvalidMetadata }
	if !utf8.Valid(data) || !json.Valid(data) || !validUnicodeEscapes(data) {
		return invalid()
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	start, err := decoder.Token()
	if err != nil || start != json.Delim('{') {
		return invalid()
	}
	required := map[string]bool{"gameId": false, "slot": false, "label": false, "savedAt": false, "playTimeMs": false, "levelId": false, "contentHash": false, "dataVersion": false, "runtimeVersion": false}
	for decoder.More() {
		token, err := decoder.Token()
		key, isString := token.(string)
		seen, allowed := required[key]
		if err != nil || !isString || !allowed || seen {
			return invalid()
		}
		var raw json.RawMessage
		if decoder.Decode(&raw) != nil || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
			return invalid()
		}
		required[key] = true
	}
	if end, err := decoder.Token(); err != nil || end != json.Delim('}') {
		return invalid()
	}
	if _, err := decoder.Token(); err != io.EOF {
		return invalid()
	}
	for _, present := range required {
		if !present {
			return invalid()
		}
	}
	var result Metadata
	if json.Unmarshal(data, &result) != nil {
		return invalid()
	}
	if err := ValidateMetadata(result); err != nil {
		return Metadata{}, err
	}
	return result, nil
}

// encoding/json replaces lone UTF-16 surrogates with U+FFFD. Reject them before
// decoding any keys or strings instead of silently repairing stored metadata.
// json.Valid and utf8.Valid have already checked syntax and literal bytes.
func validUnicodeEscapes(data []byte) bool {
	quoted := false
	for i := 0; i < len(data); i++ {
		switch data[i] {
		case '"':
			quoted = !quoted
		case '\\':
			if !quoted {
				continue
			}
			i++
			if data[i] != 'u' {
				continue
			}
			value := unicodeHex(data[i+1 : i+5])
			i += 4
			if value >= 0xdc00 && value <= 0xdfff {
				return false
			}
			if value >= 0xd800 && value <= 0xdbff {
				if i+6 >= len(data) || data[i+1] != '\\' || data[i+2] != 'u' {
					return false
				}
				low := unicodeHex(data[i+3 : i+7])
				if low < 0xdc00 || low > 0xdfff {
					return false
				}
				i += 6
			}
		}
	}
	return true
}

func unicodeHex(data []byte) uint16 {
	var value uint16
	for _, c := range data {
		value <<= 4
		switch {
		case c >= '0' && c <= '9':
			value += uint16(c - '0')
		case c >= 'a' && c <= 'f':
			value += uint16(c-'a') + 10
		default:
			value += uint16(c-'A') + 10
		}
	}
	return value
}
