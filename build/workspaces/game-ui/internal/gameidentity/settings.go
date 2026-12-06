package gameidentity

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"unicode/utf8"
)

const (
	SettingsVersion          = 1
	MigrationSettingsVersion = 2
)

// Settings is authored metadata, independent of scene, release and checkpoint
// versions. Disabling saves retains GameID and DataVersion. Constructing or
// decoding settings never generates an ID; the explicit authoring transaction
// must call New only when the project does not yet have one or is being forked.
type Settings struct {
	Version     int            `json:"version"`
	GameID      ID             `json:"gameId"`
	DataVersion uint32         `json:"dataVersion"`
	SaveEnabled bool           `json:"saveEnabled"`
	Migrations  *MigrationPlan `json:"migrations,omitempty"`
}

// ValidateSettings accepts nil for a legacy project without authored identity.
// A file format that requires identity must separately reject absent/null fields.
func ValidateSettings(settings *Settings) error {
	if settings == nil {
		return nil
	}
	switch settings.Version {
	case SettingsVersion:
		if settings.Migrations != nil {
			return errors.New("version 1 game identity settings cannot contain migrations")
		}
	case MigrationSettingsVersion:
		if settings.Migrations == nil {
			return errors.New("version 2 game identity settings require a migration plan")
		}
		if err := settings.Migrations.Validate(settings.DataVersion); err != nil {
			return err
		}
	default:
		return errors.New("unsupported game identity settings version")
	}
	if err := settings.GameID.Validate(); err != nil {
		return err
	}
	if settings.DataVersion == 0 {
		return errors.New("game data version must be a positive uint32")
	}
	return nil
}

func CloneSettings(settings *Settings) *Settings {
	if settings == nil {
		return nil
	}
	next := *settings
	next.Migrations = CloneMigrationPlan(settings.Migrations)
	return &next
}

func (settings Settings) MarshalJSON() ([]byte, error) {
	if err := ValidateSettings(&settings); err != nil {
		return nil, err
	}
	type wire Settings
	return json.Marshal(wire(settings))
}

// UnmarshalJSON commits a complete, valid candidate only. All keys and the ID
// are ASCII by contract: exact key matching and ID parsing also reject escaped
// lone surrogates instead of accepting encoding/json's replacement character.
func (settings *Settings) UnmarshalJSON(data []byte) error {
	if settings == nil {
		return ErrNilReceiver
	}
	if !utf8.Valid(data) {
		return errors.New("game identity settings must contain valid UTF-8")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	start, err := decoder.Token()
	if err != nil || start != json.Delim('{') {
		return errors.New("game identity settings must be an object")
	}
	fields := make(map[string]json.RawMessage, 5)
	for decoder.More() {
		token, err := decoder.Token()
		name, ok := token.(string)
		if err != nil || !ok {
			return errors.New("invalid game identity settings key")
		}
		switch name {
		case "version", "gameId", "dataVersion", "saveEnabled", "migrations":
		default:
			return fmt.Errorf("unknown game identity settings key %q", name)
		}
		if _, exists := fields[name]; exists {
			return fmt.Errorf("duplicate game identity settings key %q", name)
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return err
		}
		if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("game identity settings key %q cannot be null", name)
		}
		fields[name] = value
	}
	if end, err := decoder.Token(); err != nil || end != json.Delim('}') {
		return errors.New("incomplete game identity settings object")
	}
	if _, err := decoder.Token(); err != io.EOF {
		return errors.New("trailing game identity settings data")
	}
	versionRaw, exists := fields["version"]
	if !exists {
		return errors.New("game identity settings require version, gameId, dataVersion and saveEnabled")
	}
	var version int
	if err := json.Unmarshal(versionRaw, &version); err != nil {
		return err
	}
	wantFields := 0
	switch version {
	case SettingsVersion:
		wantFields = 4
	case MigrationSettingsVersion:
		wantFields = 5
	default:
		return errors.New("unsupported game identity settings version")
	}
	if len(fields) != wantFields {
		return errors.New("game identity settings fields do not match their version")
	}
	type wire Settings
	var next wire
	if err := json.Unmarshal(data, &next); err != nil {
		return err
	}
	if migrationRaw, exists := fields["migrations"]; exists {
		if len(migrationRaw) > MaxMigrationPlanBytes {
			return errors.New("game migration plan exceeds the 1 MiB limit")
		}
		if bytes.Equal(bytes.TrimSpace(migrationRaw), []byte("null")) || validateUniqueJSON(migrationRaw) != nil {
			return errors.New("game migration plan must be non-null strict JSON")
		}
		decoder := json.NewDecoder(bytes.NewReader(migrationRaw))
		decoder.DisallowUnknownFields()
		var plan MigrationPlan
		if err := decoder.Decode(&plan); err != nil {
			return fmt.Errorf("invalid game migration plan: %w", err)
		}
		if _, err := decoder.Token(); err != io.EOF {
			return errors.New("trailing game migration plan data")
		}
		next.Migrations = &plan
	}
	if err := ValidateSettings((*Settings)(&next)); err != nil {
		return err
	}
	*settings = Settings(next)
	return nil
}
