package gameidentity

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

const (
	MaxMigrationSteps        = 256
	MaxMigrationOpsPerStep   = 128
	MaxMigrationPlanBytes    = 1 << 20
	MaxMigrationDefaultBytes = 64 << 10
)

var ErrMigrationPath = errors.New("game data migration path is unavailable")

// ParseMigrationPlan decodes and validates bounded authored migration JSON.
// It is shared by project-file and restore-candidate protocol boundaries.
func ParseMigrationPlan(raw []byte, currentVersion uint32) (*MigrationPlan, error) {
	if len(raw) == 0 || len(raw) > MaxMigrationPlanBytes || validateUniqueJSON(raw) != nil {
		return nil, errors.New("game migration plan must be bounded strict JSON")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var plan MigrationPlan
	if err := decoder.Decode(&plan); err != nil {
		return nil, fmt.Errorf("invalid game migration plan: %w", err)
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, errors.New("game migration plan contains trailing data")
	}
	if err := plan.Validate(currentVersion); err != nil {
		return nil, err
	}
	return &plan, nil
}

// MigrationPlan is authored data, not executable code. Each step advances one
// data version and contains bounded declarative transforms for a copied save.
type MigrationPlan struct {
	Steps []MigrationStep `json:"steps"`
}

type MigrationStep struct {
	FromVersion        uint32            `json:"fromVersion"`
	ToVersion          uint32            `json:"toVersion"`
	VariableRenames    []VariableRename  `json:"variableRenames"`
	VariableDefaults   []VariableDefault `json:"variableDefaults"`
	EnumMappings       []EnumMapping     `json:"enumMappings"`
	LevelFallbacks     []LevelFallback   `json:"levelFallbacks"`
	ContinuationPolicy string            `json:"continuationPolicy"`
}

type VariableRename struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type VariableDefault struct {
	Key   string          `json:"key"`
	Value json.RawMessage `json:"value"`
}

type EnumMapping struct {
	Key    string         `json:"key"`
	Values []EnumValueMap `json:"values"`
}

type EnumValueMap struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type LevelFallback struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// CloneMigrationPlan returns an independently owned plan.
func CloneMigrationPlan(plan *MigrationPlan) *MigrationPlan {
	if plan == nil {
		return nil
	}
	next := &MigrationPlan{Steps: make([]MigrationStep, len(plan.Steps))}
	for i, step := range plan.Steps {
		next.Steps[i] = step
		if step.VariableRenames != nil {
			next.Steps[i].VariableRenames = make([]VariableRename, len(step.VariableRenames))
			copy(next.Steps[i].VariableRenames, step.VariableRenames)
		}
		if step.VariableDefaults != nil {
			next.Steps[i].VariableDefaults = make([]VariableDefault, len(step.VariableDefaults))
		}
		for j, value := range step.VariableDefaults {
			next.Steps[i].VariableDefaults[j] = VariableDefault{Key: value.Key, Value: bytes.Clone(value.Value)}
		}
		if step.EnumMappings != nil {
			next.Steps[i].EnumMappings = make([]EnumMapping, len(step.EnumMappings))
		}
		for j, mapping := range step.EnumMappings {
			values := append([]EnumValueMap{}, mapping.Values...)
			next.Steps[i].EnumMappings[j] = EnumMapping{Key: mapping.Key, Values: values}
		}
		if step.LevelFallbacks != nil {
			next.Steps[i].LevelFallbacks = make([]LevelFallback, len(step.LevelFallbacks))
			copy(next.Steps[i].LevelFallbacks, step.LevelFallbacks)
		}
	}
	return next
}

// Validate checks strict table shape and requires its final version to match
// the owning game's current dataVersion.
func (plan *MigrationPlan) Validate(currentVersion uint32) error {
	if plan == nil || len(plan.Steps) == 0 || len(plan.Steps) > MaxMigrationSteps || currentVersion == 0 {
		return errors.New("game migration plan must contain 1 to 256 steps")
	}
	previous := uint32(0)
	for i, step := range plan.Steps {
		if step.FromVersion == 0 || step.FromVersion == ^uint32(0) || step.ToVersion != step.FromVersion+1 ||
			(i > 0 && step.FromVersion != previous) || step.ToVersion > currentVersion {
			return fmt.Errorf("invalid or discontinuous game migration version at step %d", i)
		}
		previous = step.ToVersion
		if step.ContinuationPolicy != "preserve-compatible" && step.ContinuationPolicy != "cancel-pending-actions" {
			return fmt.Errorf("invalid continuation policy at game migration step %d", i)
		}
		if step.VariableRenames == nil || step.VariableDefaults == nil || step.EnumMappings == nil || step.LevelFallbacks == nil {
			return fmt.Errorf("game migration step %d requires all operation arrays", i)
		}
		if len(step.VariableRenames) > MaxMigrationOpsPerStep || len(step.VariableDefaults) > MaxMigrationOpsPerStep ||
			len(step.EnumMappings) > MaxMigrationOpsPerStep || len(step.LevelFallbacks) > MaxMigrationOpsPerStep {
			return fmt.Errorf("game migration step %d exceeds the 128-operation limit", i)
		}
		if err := validateMigrationStep(step); err != nil {
			return fmt.Errorf("invalid game migration step %d: %w", i, err)
		}
	}
	if previous != currentVersion {
		return errors.New("game migration plan must end at the current dataVersion")
	}
	if err := validateMigrationPlanSize(plan); err != nil {
		return err
	}
	return nil
}

func validateMigrationPlanSize(plan *MigrationPlan) error {
	// Marshal one bounded step at a time. A caller may construct a plan in
	// memory instead of decoding the already bounded JSON envelope; marshaling
	// the whole plan first could otherwise allocate far beyond the 1 MiB cap.
	size := len(`{"steps":[`) + len(`]}`)
	for index, step := range plan.Steps {
		encoded, err := json.Marshal(step)
		if err != nil || len(encoded) > MaxMigrationPlanBytes || size > MaxMigrationPlanBytes-len(encoded) {
			return errors.New("game migration plan exceeds the 1 MiB limit")
		}
		size += len(encoded)
		if index > 0 {
			size++
		}
		if size > MaxMigrationPlanBytes {
			return errors.New("game migration plan exceeds the 1 MiB limit")
		}
	}
	return nil
}

// Path returns a detached contiguous migration path. A same-version request
// has an empty path; a missing or future path fails without changing the plan.
func (plan *MigrationPlan) Path(fromVersion, toVersion uint32) ([]MigrationStep, error) {
	if fromVersion == toVersion {
		return []MigrationStep{}, nil
	}
	if plan == nil || fromVersion == 0 || toVersion <= fromVersion {
		return nil, ErrMigrationPath
	}
	current := fromVersion
	var path []MigrationStep
	for _, step := range plan.Steps {
		if step.FromVersion != current {
			continue
		}
		copy := CloneMigrationPlan(&MigrationPlan{Steps: []MigrationStep{step}}).Steps[0]
		path = append(path, copy)
		current = step.ToVersion
		if current == toVersion {
			return path, nil
		}
		if current > toVersion {
			break
		}
	}
	return nil, ErrMigrationPath
}

// MigrateVariableValues applies the variable operations on a validated path to
// a detached copy of persistent values. It never mutates values, and any
// collision or malformed source value rejects the whole conversion.
func (plan *MigrationPlan) MigrateVariableValues(fromVersion, toVersion uint32, values map[string]json.RawMessage) (map[string]json.RawMessage, error) {
	result, err := cloneVariableValues(values)
	if err != nil {
		return nil, err
	}
	if fromVersion == toVersion {
		return result, nil
	}
	path, err := plan.validatedPath(fromVersion, toVersion)
	if err != nil {
		return nil, err
	}
	for _, step := range path {
		for _, rename := range step.VariableRenames {
			value, exists := result[rename.From]
			if !exists {
				continue
			}
			if _, collision := result[rename.To]; collision {
				return nil, fmt.Errorf("variable rename %q conflicts with existing key %q", rename.From, rename.To)
			}
			delete(result, rename.From)
			result[rename.To] = bytes.Clone(value)
		}
		for _, value := range step.VariableDefaults {
			if _, exists := result[value.Key]; !exists {
				result[value.Key] = bytes.Clone(value.Value)
			}
		}
		for _, mapping := range step.EnumMappings {
			raw, exists := result[mapping.Key]
			if !exists {
				continue
			}
			var current string
			if err := json.Unmarshal(raw, &current); err != nil {
				return nil, fmt.Errorf("enum migration for %q requires a string value", mapping.Key)
			}
			for _, value := range mapping.Values {
				if current == value.From {
					encoded, err := json.Marshal(value.To)
					if err != nil {
						return nil, fmt.Errorf("encode enum migration for %q: %w", mapping.Key, err)
					}
					result[mapping.Key] = encoded
					break
				}
			}
		}
	}
	return result, nil
}

// MigrateLevelID applies the level fallback operations on a validated path.
func (plan *MigrationPlan) MigrateLevelID(fromVersion, toVersion uint32, levelID string) (string, error) {
	if !validIdentifier(levelID) {
		return "", errors.New("invalid source level ID")
	}
	if fromVersion == toVersion {
		return levelID, nil
	}
	path, err := plan.validatedPath(fromVersion, toVersion)
	if err != nil {
		return "", err
	}
	for _, step := range path {
		for _, fallback := range step.LevelFallbacks {
			if levelID == fallback.From {
				levelID = fallback.To
				break
			}
		}
	}
	return levelID, nil
}

func (plan *MigrationPlan) validatedPath(fromVersion, toVersion uint32) ([]MigrationStep, error) {
	if plan == nil || len(plan.Steps) == 0 || toVersion == 0 {
		return nil, ErrMigrationPath
	}
	currentVersion := plan.Steps[len(plan.Steps)-1].ToVersion
	if err := plan.Validate(currentVersion); err != nil || toVersion > currentVersion {
		return nil, ErrMigrationPath
	}
	return plan.Path(fromVersion, toVersion)
}

func cloneVariableValues(values map[string]json.RawMessage) (map[string]json.RawMessage, error) {
	if len(values) > MaxMigrationOpsPerStep*MaxMigrationSteps {
		return nil, errors.New("persistent variable value count exceeds migration limits")
	}
	result := make(map[string]json.RawMessage, len(values))
	for key, value := range values {
		if !validVariableKey(key) || len(value) == 0 || len(value) > MaxMigrationDefaultBytes ||
			bytes.Equal(bytes.TrimSpace(value), []byte("null")) || !json.Valid(value) || validateUniqueJSON(value) != nil {
			return nil, fmt.Errorf("invalid persistent variable value for %q", key)
		}
		result[key] = bytes.Clone(value)
	}
	return result, nil
}

func validateMigrationStep(step MigrationStep) error {
	renamedFrom, renamedTo := map[string]bool{}, map[string]bool{}
	for _, rename := range step.VariableRenames {
		if !validVariableKey(rename.From) || !validVariableKey(rename.To) || rename.From == rename.To ||
			!sameVariableScope(rename.From, rename.To) || renamedFrom[rename.From] || renamedTo[rename.To] {
			return errors.New("variable rename keys must be unique, valid and stay in the same scope")
		}
		renamedFrom[rename.From], renamedTo[rename.To] = true, true
	}
	defaults := map[string]bool{}
	for _, value := range step.VariableDefaults {
		if !validVariableKey(value.Key) || defaults[value.Key] || len(value.Value) == 0 || len(value.Value) > MaxMigrationDefaultBytes ||
			bytes.Equal(bytes.TrimSpace(value.Value), []byte("null")) || !json.Valid(value.Value) {
			return errors.New("variable defaults require a unique key and a bounded non-null JSON value")
		}
		if err := validateUniqueJSON(value.Value); err != nil {
			return errors.New("variable default must be valid JSON without duplicate keys")
		}
		defaults[value.Key] = true
	}
	enumKeys := map[string]bool{}
	for _, mapping := range step.EnumMappings {
		if !validVariableKey(mapping.Key) || enumKeys[mapping.Key] || mapping.Values == nil || len(mapping.Values) == 0 || len(mapping.Values) > MaxMigrationOpsPerStep {
			return errors.New("enum mapping requires a unique variable key and 1 to 128 values")
		}
		seen := map[string]bool{}
		for _, value := range mapping.Values {
			if !utf8.ValidString(value.From) || !utf8.ValidString(value.To) || len(value.From) > 1024 || len(value.To) > 1024 || seen[value.From] {
				return errors.New("enum mapping values must be valid, bounded and have unique source values")
			}
			seen[value.From] = true
		}
		enumKeys[mapping.Key] = true
	}
	fallbacks := map[string]bool{}
	for _, fallback := range step.LevelFallbacks {
		if !validIdentifier(fallback.From) || !validIdentifier(fallback.To) || fallback.From == fallback.To || fallbacks[fallback.From] {
			return errors.New("level fallback IDs must be valid, distinct and have unique source IDs")
		}
		fallbacks[fallback.From] = true
	}
	return nil
}

func validVariableKey(key string) bool {
	parts := strings.Split(key, ":")
	switch {
	case len(parts) == 2 && (parts[0] == "game" || parts[0] == "level"):
		return validIdentifier(parts[1])
	case len(parts) == 3 && parts[0] == "entity":
		return validIdentifier(parts[1]) && validIdentifier(parts[2])
	default:
		return false
	}
}

func sameVariableScope(a, b string) bool {
	left, right := strings.Split(a, ":"), strings.Split(b, ":")
	if len(left) != len(right) || left[0] != right[0] {
		return false
	}
	return len(left) != 3 || left[1] == right[1]
}

func validIdentifier(value string) bool {
	if len(value) < 1 || len(value) > 64 {
		return false
	}
	for _, c := range []byte(value) {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-') {
			return false
		}
	}
	return true
}

func validateUniqueJSON(raw []byte) error {
	if err := validateJSONUnicode(raw); err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	nodes := 0
	var value func(int) error
	value = func(depth int) error {
		nodes++
		if depth > 64 || nodes > 131072 {
			return errors.New("JSON nesting or node limit")
		}
		token, err := decoder.Token()
		if err != nil {
			return err
		}
		delimiter, ok := token.(json.Delim)
		if !ok {
			return nil
		}
		switch delimiter {
		case '{':
			seen := map[string]bool{}
			for decoder.More() {
				key, err := decoder.Token()
				if err != nil {
					return err
				}
				name, ok := key.(string)
				if !ok || seen[name] {
					return errors.New("duplicate JSON object key")
				}
				seen[name] = true
				if err := value(depth + 1); err != nil {
					return err
				}
			}
			end, err := decoder.Token()
			if err != nil || end != json.Delim('}') {
				return errors.New("invalid JSON object")
			}
		case '[':
			for decoder.More() {
				if err := value(depth + 1); err != nil {
					return err
				}
			}
			end, err := decoder.Token()
			if err != nil || end != json.Delim(']') {
				return errors.New("invalid JSON array")
			}
		default:
			return errors.New("unexpected JSON delimiter")
		}
		return nil
	}
	if err := value(0); err != nil {
		return err
	}
	if _, err := decoder.Token(); err != io.EOF {
		return errors.New("trailing JSON data")
	}
	return nil
}

// encoding/json replaces escaped lone UTF-16 surrogates with U+FFFD. Migration
// data must reject those escapes before decoding so authored values cannot be
// silently changed while being carried into a checkpoint.
func validateJSONUnicode(raw []byte) error {
	if !utf8.Valid(raw) {
		return errors.New("migration JSON must contain valid UTF-8")
	}
	readHex := func(start int) (uint16, bool) {
		if start+4 > len(raw) {
			return 0, false
		}
		var value uint16
		for _, b := range raw[start : start+4] {
			value <<= 4
			switch {
			case b >= '0' && b <= '9':
				value |= uint16(b - '0')
			case b >= 'a' && b <= 'f':
				value |= uint16(b - 'a' + 10)
			case b >= 'A' && b <= 'F':
				value |= uint16(b - 'A' + 10)
			default:
				return 0, false
			}
		}
		return value, true
	}
	quoted := false
	for i := 0; i < len(raw); i++ {
		if raw[i] == '"' {
			quoted = !quoted
			continue
		}
		if !quoted || raw[i] != '\\' {
			continue
		}
		i++
		if i >= len(raw) || raw[i] != 'u' {
			continue
		}
		value, ok := readHex(i + 1)
		if !ok {
			return errors.New("invalid migration JSON Unicode escape")
		}
		i += 4
		if value >= 0xd800 && value <= 0xdbff {
			if i+6 >= len(raw) || raw[i+1] != '\\' || raw[i+2] != 'u' {
				return errors.New("unpaired migration JSON high surrogate")
			}
			low, ok := readHex(i + 3)
			if !ok || low < 0xdc00 || low > 0xdfff {
				return errors.New("unpaired migration JSON high surrogate")
			}
			i += 6
		} else if value >= 0xdc00 && value <= 0xdfff {
			return errors.New("unpaired migration JSON low surrogate")
		}
	}
	return nil
}
