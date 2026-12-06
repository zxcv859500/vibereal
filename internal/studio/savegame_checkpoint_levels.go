package studioapp

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math"
	"strconv"
	"strings"

	"vibereal.studio/editor/internal/enginewire"
)

const savegameCheckpointMagic = "VIBE-WORLD-CHECKPOINT/1\n"

var errSavegameCheckpointLevels = errors.New("저장 체크포인트의 방문 레벨 identity 형식을 확인할 수 없습니다.")

type savegameCheckpointNode struct {
	tag     string
	number  string
	boolean bool
	text    string
	array   []*savegameCheckpointNode
	object  map[string]*savegameCheckpointNode
}

type savegameCheckpointDecodeBudget struct{ nodes int }

type savegameCheckpointIdentityData struct {
	ContentHash string
	LevelIDs    []string
	Levels      []savegameCheckpointIdentityLevel
}

type savegameCheckpointIdentityLevel struct {
	LevelID     string          `json:"levelId"`
	CatalogHash string          `json:"catalogHash"`
	Registry    json.RawMessage `json:"registry"`
	History     json.RawMessage `json:"history"`
}

// savegameCheckpointLevelIDs reads only the ordered level IDs needed to build
// a host restore basis. The child still validates the full checkpoint against
// the freshly compiled source before it can create a restored world.
func savegameCheckpointLevelIDs(checkpoint []byte) ([]string, error) {
	identity, err := savegameCheckpointIdentity(checkpoint)
	return identity.LevelIDs, err
}

func savegameCheckpointIdentity(checkpoint []byte) (savegameCheckpointIdentityData, error) {
	var result savegameCheckpointIdentityData
	identity, err := savegameCheckpointIdentitySection(checkpoint)
	if err != nil {
		return result, err
	}
	for _, value := range identity {
		if value > 0x7f || value == '\\' {
			return result, errSavegameCheckpointLevels
		}
	}
	decoder := json.NewDecoder(bytes.NewReader(identity))
	decoder.UseNumber()
	budget := &savegameCheckpointDecodeBudget{}
	root, err := decodeSavegameCheckpointNode(decoder, 0, budget)
	if err != nil {
		return result, errSavegameCheckpointLevels
	}
	if _, err := decoder.Token(); err != io.EOF {
		return result, errSavegameCheckpointLevels
	}
	if root.tag != "o" || !savegameCheckpointExactFields(root, "version", "contentHash", "levels") {
		return result, errSavegameCheckpointLevels
	}
	version := root.object[savegameCheckpointKey("version")]
	contentHash := root.object[savegameCheckpointKey("contentHash")]
	levels := root.object[savegameCheckpointKey("levels")]
	if version.tag != "n" || version.number != "1" || contentHash.tag != "s" ||
		len(contentHash.text) != 64*4 || !savegameCheckpointLowerHex(contentHash.text) ||
		levels.tag != "a" || len(levels.array) < 1 || len(levels.array) > 256 {
		return result, errSavegameCheckpointLevels
	}
	result.ContentHash, _ = savegameCheckpointASCII(contentHash.text)
	if !savegameCheckpointHash(result.ContentHash) {
		return savegameCheckpointIdentityData{}, errSavegameCheckpointLevels
	}

	result.LevelIDs = make([]string, 0, len(levels.array))
	result.Levels = make([]savegameCheckpointIdentityLevel, 0, len(levels.array))
	seen := make(map[string]bool, len(levels.array))
	for _, level := range levels.array {
		if level.tag != "o" || !savegameCheckpointExactFields(level, "levelId", "catalogHash", "registry", "history") {
			return savegameCheckpointIdentityData{}, errSavegameCheckpointLevels
		}
		idNode := level.object[savegameCheckpointKey("levelId")]
		if idNode.tag != "s" {
			return savegameCheckpointIdentityData{}, errSavegameCheckpointLevels
		}
		id, ok := savegameCheckpointASCII(idNode.text)
		if !ok || !enginewire.ValidID(id) || seen[id] {
			return savegameCheckpointIdentityData{}, errSavegameCheckpointLevels
		}
		catalogNode := level.object[savegameCheckpointKey("catalogHash")]
		registryNode := level.object[savegameCheckpointKey("registry")]
		historyNode := level.object[savegameCheckpointKey("history")]
		if catalogNode.tag != "s" || registryNode.tag != "o" || historyNode.tag != "o" {
			return savegameCheckpointIdentityData{}, errSavegameCheckpointLevels
		}
		catalogHash, ok := savegameCheckpointASCII(catalogNode.text)
		if !ok || !savegameCheckpointHash(catalogHash) {
			return savegameCheckpointIdentityData{}, errSavegameCheckpointLevels
		}
		registry, err := savegameCheckpointNodeJSON(registryNode)
		if err != nil {
			return savegameCheckpointIdentityData{}, errSavegameCheckpointLevels
		}
		history, err := savegameCheckpointNodeJSON(historyNode)
		if err != nil {
			return savegameCheckpointIdentityData{}, errSavegameCheckpointLevels
		}
		seen[id] = true
		result.LevelIDs = append(result.LevelIDs, id)
		result.Levels = append(result.Levels, savegameCheckpointIdentityLevel{LevelID: id, CatalogHash: catalogHash, Registry: registry, History: history})
	}
	return result, nil
}

// savegameCheckpointNodeJSON converts the already bounded identity section's
// ASCII codec nodes into ordinary JSON. Checkpoint content is never treated as
// executable source.
func savegameCheckpointNodeJSON(node *savegameCheckpointNode) (json.RawMessage, error) {
	value, err := savegameCheckpointNodeValue(node, 0)
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, errSavegameCheckpointLevels
	}
	return encoded, nil
}

func savegameCheckpointNodeValue(node *savegameCheckpointNode, depth int) (any, error) {
	if node == nil || depth > 64 {
		return nil, errSavegameCheckpointLevels
	}
	switch node.tag {
	case "0":
		return nil, nil
	case "b":
		return node.boolean, nil
	case "n":
		if _, err := strconv.ParseFloat(node.number, 64); err != nil {
			return nil, errSavegameCheckpointLevels
		}
		return json.Number(node.number), nil
	case "s":
		value, ok := savegameCheckpointASCII(node.text)
		if !ok {
			return nil, errSavegameCheckpointLevels
		}
		return value, nil
	case "a":
		values := make([]any, 0, len(node.array))
		for _, child := range node.array {
			value, err := savegameCheckpointNodeValue(child, depth+1)
			if err != nil {
				return nil, err
			}
			values = append(values, value)
		}
		return values, nil
	case "o":
		values := make(map[string]any, len(node.object))
		for encodedKey, child := range node.object {
			key, ok := savegameCheckpointASCII(encodedKey)
			if !ok {
				return nil, errSavegameCheckpointLevels
			}
			value, err := savegameCheckpointNodeValue(child, depth+1)
			if err != nil {
				return nil, err
			}
			values[key] = value
		}
		return values, nil
	default:
		return nil, errSavegameCheckpointLevels
	}
}

func savegameCheckpointIdentitySection(checkpoint []byte) ([]byte, error) {
	const (
		metadataMax   = 64 << 10
		identityMax   = 4 << 20
		simulationMax = 2 << 20
		physicsMax    = 4 << 20
		behaviorMax   = 4 << 20
		uiMax         = 1 << 20
		framingMax    = 128
	)
	limits := [...]int{metadataMax, identityMax, simulationMax, physicsMax, behaviorMax, uiMax}
	if len(checkpoint) > enginewire.MaxWorldCheckpointBytes || len(checkpoint) < len(savegameCheckpointMagic) ||
		!bytes.HasPrefix(checkpoint, []byte(savegameCheckpointMagic)) {
		return nil, errSavegameCheckpointLevels
	}
	for _, value := range checkpoint {
		if value > 0x7f {
			return nil, errSavegameCheckpointLevels
		}
	}
	position := len(savegameCheckpointMagic)
	framing := position
	var identity []byte
	for section, max := range limits {
		colon := bytes.IndexByte(checkpoint[position:], ':')
		if colon < 1 || colon > 7 {
			return nil, errSavegameCheckpointLevels
		}
		colon += position
		decimal := checkpoint[position:colon]
		if len(decimal) > 1 && decimal[0] == '0' {
			return nil, errSavegameCheckpointLevels
		}
		for _, digit := range decimal {
			if digit < '0' || digit > '9' {
				return nil, errSavegameCheckpointLevels
			}
		}
		length, err := strconv.ParseUint(string(decimal), 10, 32)
		if err != nil || length > uint64(max) || section != 5 && length == 0 {
			return nil, errSavegameCheckpointLevels
		}
		start := colon + 1
		end := start + int(length)
		if end >= len(checkpoint) || checkpoint[end] != '\n' {
			return nil, errSavegameCheckpointLevels
		}
		if section == 1 {
			identity = checkpoint[start:end]
		}
		framing += len(decimal) + 2
		position = end + 1
	}
	if position != len(checkpoint) || framing > framingMax || len(identity) == 0 {
		return nil, errSavegameCheckpointLevels
	}
	return identity, nil
}

func decodeSavegameCheckpointNode(decoder *json.Decoder, depth int, budget *savegameCheckpointDecodeBudget) (*savegameCheckpointNode, error) {
	if depth > 64 || budget.nodes >= 131072 {
		return nil, errSavegameCheckpointLevels
	}
	budget.nodes++
	if err := savegameCheckpointDelimiter(decoder, '['); err != nil {
		return nil, err
	}
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	tag, ok := token.(string)
	if !ok {
		return nil, errSavegameCheckpointLevels
	}
	node := &savegameCheckpointNode{tag: tag}
	switch tag {
	case "0", "z":
	case "b":
		if token, err = decoder.Token(); err != nil {
			return nil, err
		}
		if node.boolean, ok = token.(bool); !ok {
			return nil, errSavegameCheckpointLevels
		}
	case "n":
		if token, err = decoder.Token(); err != nil {
			return nil, err
		}
		number, ok := token.(json.Number)
		if !ok {
			return nil, errSavegameCheckpointLevels
		}
		value, parseErr := strconv.ParseFloat(string(number), 64)
		if parseErr != nil || math.IsInf(value, 0) || math.IsNaN(value) || value == 0 && math.Signbit(value) {
			return nil, errSavegameCheckpointLevels
		}
		node.number = string(number)
	case "s":
		if token, err = decoder.Token(); err != nil {
			return nil, err
		}
		text, ok := token.(string)
		if !ok || len(text) > 262144*4 || len(text)%4 != 0 || !savegameCheckpointLowerHex(text) {
			return nil, errSavegameCheckpointLevels
		}
		node.text = text
	case "a":
		if err := savegameCheckpointDelimiter(decoder, '['); err != nil {
			return nil, err
		}
		node.array = make([]*savegameCheckpointNode, 0)
		for decoder.More() {
			if len(node.array) >= 16384 {
				return nil, errSavegameCheckpointLevels
			}
			child, err := decodeSavegameCheckpointNode(decoder, depth+1, budget)
			if err != nil {
				return nil, err
			}
			node.array = append(node.array, child)
		}
		if err := savegameCheckpointDelimiter(decoder, ']'); err != nil {
			return nil, err
		}
	case "o":
		if err := savegameCheckpointDelimiter(decoder, '['); err != nil {
			return nil, err
		}
		node.object = make(map[string]*savegameCheckpointNode)
		for decoder.More() {
			if len(node.object) >= 4096 || savegameCheckpointDelimiter(decoder, '[') != nil {
				return nil, errSavegameCheckpointLevels
			}
			key, err := decodeSavegameCheckpointNode(decoder, depth+1, budget)
			if err != nil || key.tag != "s" {
				return nil, errSavegameCheckpointLevels
			}
			value, err := decodeSavegameCheckpointNode(decoder, depth+1, budget)
			if err != nil {
				return nil, err
			}
			if err := savegameCheckpointDelimiter(decoder, ']'); err != nil {
				return nil, err
			}
			if _, exists := node.object[key.text]; exists {
				return nil, errSavegameCheckpointLevels
			}
			node.object[key.text] = value
		}
		if err := savegameCheckpointDelimiter(decoder, ']'); err != nil {
			return nil, err
		}
	default:
		return nil, errSavegameCheckpointLevels
	}
	if err := savegameCheckpointDelimiter(decoder, ']'); err != nil {
		return nil, err
	}
	return node, nil
}

func savegameCheckpointDelimiter(decoder *json.Decoder, want json.Delim) error {
	token, err := decoder.Token()
	if err != nil || token != want {
		return errSavegameCheckpointLevels
	}
	return nil
}

func savegameCheckpointExactFields(node *savegameCheckpointNode, names ...string) bool {
	if node == nil || node.tag != "o" || len(node.object) != len(names) {
		return false
	}
	for _, name := range names {
		if _, exists := node.object[savegameCheckpointKey(name)]; !exists {
			return false
		}
	}
	return true
}

func savegameCheckpointASCII(encoded string) (string, bool) {
	if len(encoded)%4 != 0 {
		return "", false
	}
	var result strings.Builder
	result.Grow(len(encoded) / 4)
	for i := 0; i < len(encoded); i += 4 {
		value, err := strconv.ParseUint(encoded[i:i+4], 16, 16)
		if err != nil || value > 0x7f {
			return "", false
		}
		result.WriteByte(byte(value))
	}
	return result.String(), true
}

func savegameCheckpointKey(value string) string {
	var result strings.Builder
	result.Grow(len(value) * 4)
	for _, unit := range []byte(value) {
		result.WriteString("00")
		result.WriteByte("0123456789abcdef"[unit>>4])
		result.WriteByte("0123456789abcdef"[unit&15])
	}
	return result.String()
}

func savegameCheckpointLowerHex(value string) bool {
	for _, digit := range value {
		if !(digit >= '0' && digit <= '9' || digit >= 'a' && digit <= 'f') {
			return false
		}
	}
	return true
}

func savegameCheckpointHash(value string) bool {
	if len(value) != 64 {
		return false
	}
	for _, digit := range value {
		if !(digit >= '0' && digit <= '9' || digit >= 'a' && digit <= 'f') {
			return false
		}
	}
	return true
}
