package gameidentity

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
)

func migrationStepFixture(from uint32) MigrationStep {
	return MigrationStep{
		FromVersion: from, ToVersion: from + 1,
		VariableRenames:    []VariableRename{{From: "game:old_score", To: "game:score"}},
		VariableDefaults:   []VariableDefault{{Key: "game:inventory", Value: json.RawMessage(`[]`)}},
		EnumMappings:       []EnumMapping{{Key: "level:quest", Values: []EnumValueMap{{From: "started", To: "active"}}}},
		LevelFallbacks:     []LevelFallback{{From: "dungeon_old", To: "town"}},
		ContinuationPolicy: "cancel-pending-actions",
	}
}

func migrationPlanFixture() *MigrationPlan {
	return &MigrationPlan{Steps: []MigrationStep{migrationStepFixture(1), migrationStepFixture(2)}}
}

func TestMigrationPlanValidatesAndReturnsDetachedContiguousPaths(t *testing.T) {
	plan := migrationPlanFixture()
	if err := plan.Validate(3); err != nil {
		t.Fatal("valid plan rejected:", err)
	}
	path, err := plan.Path(1, 3)
	if err != nil || len(path) != 2 || path[0].FromVersion != 1 || path[1].ToVersion != 3 {
		t.Fatal("wrong full path", path, err)
	}
	path[0].VariableRenames[0].To = "game:mutated"
	path[0].VariableDefaults[0].Value[0] = '{'
	if plan.Steps[0].VariableRenames[0].To != "game:score" || string(plan.Steps[0].VariableDefaults[0].Value) != "[]" {
		t.Fatal("path aliases the authored migration plan")
	}
	if same, err := plan.Path(2, 2); err != nil || len(same) != 0 {
		t.Fatal("same-version path should be empty", same, err)
	}
	if _, err := plan.Path(0, 3); !errors.Is(err, ErrMigrationPath) {
		t.Fatal("zero source version was accepted", err)
	}
	if _, err := plan.Path(3, 1); !errors.Is(err, ErrMigrationPath) {
		t.Fatal("reverse path was accepted", err)
	}
	if _, err := plan.Path(3, 4); !errors.Is(err, ErrMigrationPath) {
		t.Fatal("future path was accepted", err)
	}
}

func TestMigrationPlanAppliesVariableAndLevelOperationsToDetachedCopies(t *testing.T) {
	plan := migrationPlanFixture()
	plan.Steps[1].VariableRenames = []VariableRename{{From: "game:score", To: "game:points"}}
	plan.Steps[1].EnumMappings = []EnumMapping{{Key: "level:quest", Values: []EnumValueMap{{From: "active", To: "complete"}}}}
	plan.Steps[1].LevelFallbacks = []LevelFallback{{From: "town", To: "hub"}}
	values := map[string]json.RawMessage{
		"game:old_score": json.RawMessage(`42`),
		"level:quest":    json.RawMessage(`"started"`),
		"game:flag":      json.RawMessage(`true`),
	}
	got, err := plan.MigrateVariableValues(1, 3, values)
	if err != nil {
		t.Fatal("valid variable migration failed:", err)
	}
	if string(got["game:points"]) != "42" || string(got["game:inventory"]) != "[]" ||
		string(got["level:quest"]) != `"complete"` || string(got["game:flag"]) != "true" {
		t.Fatalf("unexpected migrated variables: %#v", got)
	}
	if _, exists := got["game:old_score"]; exists || string(values["game:old_score"]) != "42" {
		t.Fatal("migration did not rename a detached copy", got, values)
	}
	got["game:points"][0] = '9'
	if string(values["game:old_score"]) != "42" {
		t.Fatal("migrated bytes alias the source map")
	}
	level, err := plan.MigrateLevelID(1, 3, "dungeon_old")
	if err != nil || level != "hub" {
		t.Fatal("level fallback was not applied:", level, err)
	}
}

func TestMigrationPlanRejectsVariableConflictsAndUnusablePathsAtomically(t *testing.T) {
	plan := migrationPlanFixture()
	for name, values := range map[string]map[string]json.RawMessage{
		"rename collision":         {"game:old_score": json.RawMessage(`1`), "game:score": json.RawMessage(`2`)},
		"invalid enum source type": {"level:quest": json.RawMessage(`7`)},
		"malformed variable JSON":  {"game:flag": json.RawMessage(`{"x":1,"x":2}`)},
	} {
		t.Run(name, func(t *testing.T) {
			before := make(map[string]string, len(values))
			for key, value := range values {
				before[key] = string(value)
			}
			if _, err := plan.MigrateVariableValues(1, 3, values); err == nil {
				t.Fatal("invalid migration input was accepted")
			}
			for key, value := range values {
				if before[key] != string(value) {
					t.Fatal("failed migration changed its input", key, string(value))
				}
			}
		})
	}
	if _, err := plan.MigrateVariableValues(1, 4, map[string]json.RawMessage{}); !errors.Is(err, ErrMigrationPath) {
		t.Fatal("future migration path was accepted:", err)
	}
	if _, err := plan.MigrateLevelID(3, 1, "town"); !errors.Is(err, ErrMigrationPath) {
		t.Fatal("reverse level migration path was accepted:", err)
	}
	if values, err := (*MigrationPlan)(nil).MigrateVariableValues(4, 4, map[string]json.RawMessage{"game:flag": json.RawMessage(`true`)}); err != nil || string(values["game:flag"]) != "true" {
		t.Fatal("same-version pass-through required a migration plan:", values, err)
	}
}

func TestMigrationPlanRejectsUnsafeOrAmbiguousTables(t *testing.T) {
	cases := map[string]func(*MigrationPlan){
		"version gap":              func(plan *MigrationPlan) { plan.Steps[1].FromVersion = 3; plan.Steps[1].ToVersion = 4 },
		"not current version":      func(plan *MigrationPlan) { plan.Steps = plan.Steps[:1] },
		"unsupported continuation": func(plan *MigrationPlan) { plan.Steps[0].ContinuationPolicy = "reset-start" },
		"missing operation array":  func(plan *MigrationPlan) { plan.Steps[0].EnumMappings = nil },
		"cross scope rename":       func(plan *MigrationPlan) { plan.Steps[0].VariableRenames[0].To = "level:score" },
		"invalid variable key":     func(plan *MigrationPlan) { plan.Steps[0].VariableDefaults[0].Key = "game:bad:key" },
		"duplicate rename source": func(plan *MigrationPlan) {
			plan.Steps[0].VariableRenames = append(plan.Steps[0].VariableRenames, plan.Steps[0].VariableRenames[0])
		},
		"duplicate rename target": func(plan *MigrationPlan) {
			plan.Steps[0].VariableRenames = append(plan.Steps[0].VariableRenames, VariableRename{From: "game:other", To: "game:score"})
		},
		"null default": func(plan *MigrationPlan) { plan.Steps[0].VariableDefaults[0].Value = json.RawMessage(`null`) },
		"oversized default": func(plan *MigrationPlan) {
			plan.Steps[0].VariableDefaults[0].Value = bytes.Repeat([]byte{'x'}, MaxMigrationDefaultBytes+1)
		},
		"duplicate JSON default key":   func(plan *MigrationPlan) { plan.Steps[0].VariableDefaults[0].Value = json.RawMessage(`{"x":1,"x":2}`) },
		"unpaired JSON high surrogate": func(plan *MigrationPlan) { plan.Steps[0].VariableDefaults[0].Value = json.RawMessage(`"\ud800"`) },
		"unpaired JSON low surrogate":  func(plan *MigrationPlan) { plan.Steps[0].VariableDefaults[0].Value = json.RawMessage(`"\udfff"`) },
		"duplicate enum source": func(plan *MigrationPlan) {
			plan.Steps[0].EnumMappings[0].Values = append(plan.Steps[0].EnumMappings[0].Values, plan.Steps[0].EnumMappings[0].Values[0])
		},
		"duplicate level fallback": func(plan *MigrationPlan) {
			plan.Steps[0].LevelFallbacks = append(plan.Steps[0].LevelFallbacks, plan.Steps[0].LevelFallbacks[0])
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			plan := migrationPlanFixture()
			mutate(plan)
			if err := plan.Validate(3); err == nil {
				t.Fatal("invalid migration plan accepted")
			}
		})
	}
	if err := validateUniqueJSON([]byte(`"\ud83d\ude00"`)); err != nil {
		t.Fatal("valid UTF-16 surrogate pair was rejected:", err)
	}
}

func TestMigrationPlanBoundsAggregateSizeBeforeMarshalingTheWholePlan(t *testing.T) {
	plan := &MigrationPlan{Steps: []MigrationStep{migrationStepFixture(1)}}
	largeDefault := append([]byte{'"'}, bytes.Repeat([]byte{'a'}, MaxMigrationDefaultBytes-2)...)
	largeDefault = append(largeDefault, '"')
	plan.Steps[0].VariableDefaults = make([]VariableDefault, 16)
	for index := range plan.Steps[0].VariableDefaults {
		plan.Steps[0].VariableDefaults[index] = VariableDefault{
			Key:   "game:large_" + string(rune('a'+index)),
			Value: json.RawMessage(bytes.Clone(largeDefault)),
		}
	}
	if err := plan.Validate(2); err == nil {
		t.Fatal("plan over the 1 MiB aggregate limit was accepted")
	}
}

func TestMigrationSettingsVersionTwoRoundTripsAndClonesDeeply(t *testing.T) {
	settings := settingsFixture(t)
	settings.Version = MigrationSettingsVersion
	settings.DataVersion = 3
	settings.Migrations = migrationPlanFixture()
	raw, err := json.Marshal(settings)
	if err != nil {
		t.Fatal("valid migration settings did not marshal:", err)
	}
	var loaded Settings
	if err := json.Unmarshal(raw, &loaded); err != nil || !reflect.DeepEqual(loaded, settings) {
		t.Fatal("settings round trip changed migration plan", err, loaded)
	}
	clone := CloneSettings(&settings)
	clone.Migrations.Steps[0].VariableDefaults[0].Value[0] = '{'
	if string(settings.Migrations.Steps[0].VariableDefaults[0].Value) != "[]" {
		t.Fatal("settings clone aliases migration defaults")
	}
	if _, err := json.Marshal(Settings{Version: SettingsVersion, GameID: settings.GameID, DataVersion: 3, Migrations: migrationPlanFixture()}); err == nil {
		t.Fatal("version 1 accepted a migration plan")
	}
	if _, err := json.Marshal(Settings{Version: MigrationSettingsVersion, GameID: settings.GameID, DataVersion: 3}); err == nil {
		t.Fatal("version 2 omitted its migration plan")
	}
}

func TestMigrationSettingsRejectUnknownDuplicateAndVersionMismatchedPlan(t *testing.T) {
	settings := settingsFixture(t)
	settings.Version = MigrationSettingsVersion
	settings.DataVersion = 3
	settings.Migrations = migrationPlanFixture()
	valid, err := json.Marshal(settings)
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string][]byte{
		"unknown step field":          bytes.Replace(valid, []byte(`"continuationPolicy":"cancel-pending-actions"`), []byte(`"continuationPolicy":"cancel-pending-actions","future":1`), 1),
		"duplicate nested field":      bytes.Replace(valid, []byte(`"toVersion":2`), []byte(`"toVersion":2,"toVersion":2`), 1),
		"version one with migrations": bytes.Replace(valid, []byte(`"version":2`), []byte(`"version":1`), 1),
		"duplicate migrations":        append(bytes.Clone(valid[:len(valid)-1]), []byte(`,"migrations":{"steps":[]}}`)...),
	}
	// Build the missing/null variants directly because the valid table is large.
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(valid, &fields); err != nil {
		t.Fatal(err)
	}
	without := make(map[string]json.RawMessage, len(fields)-1)
	for key, value := range fields {
		if key != "migrations" {
			without[key] = value
		}
	}
	cases["missing migrations"], _ = json.Marshal(without)
	fields["migrations"] = json.RawMessage(`null`)
	cases["null migrations"], _ = json.Marshal(fields)
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			before := settingsFixture(t)
			receiver := before
			if err := receiver.UnmarshalJSON(raw); err == nil || !reflect.DeepEqual(receiver, before) {
				t.Fatal("invalid migration settings succeeded or changed receiver", err)
			}
		})
	}
}
