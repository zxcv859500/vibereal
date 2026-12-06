package studioapp

// BuiltinModePreset is the stable semantic contract for a built-in game mode.
// Rules without presetVersion use version 1 as a compatibility alias; new
// authoring paths write the version explicitly so future behavior can evolve
// without silently changing existing projects.
type BuiltinModePreset struct {
	Mode             string  `json:"mode"`
	Version          int     `json:"version"`
	Objective        string  `json:"objective"`
	Countdown        bool    `json:"countdown"`
	GatePolicy       string  `json:"gatePolicy"`
	HazardMotion     string  `json:"hazardMotion"`
	HazardContact    string  `json:"hazardContact"`
	TimeoutOutcome   string  `json:"timeoutOutcome"`
	HazardSpeedScale float64 `json:"hazardSpeedScale"`
	HazardMinSpeed   float64 `json:"hazardMinSpeed"`
	HazardMaxSpeed   float64 `json:"hazardMaxSpeed"`
}

var builtinModePresets = []BuiltinModePreset{
	{Mode: "collect", Version: 1, Objective: "collectThenExit", Countdown: false, GatePolicy: "afterGoal", HazardMotion: "static", HazardContact: "respawn", TimeoutOutcome: "none"},
	{Mode: "race", Version: 1, Objective: "reachExit", Countdown: true, GatePolicy: "always", HazardMotion: "static", HazardContact: "respawn", TimeoutOutcome: "lost"},
	{Mode: "survive", Version: 1, Objective: "surviveTimer", Countdown: true, GatePolicy: "editOnly", HazardMotion: "pursue", HazardContact: "lost", TimeoutOutcome: "won", HazardSpeedScale: .46, HazardMinSpeed: .45, HazardMaxSpeed: 2},
}

func modePresetFor(mode string, version int) (BuiltinModePreset, bool) {
	if version == 0 {
		version = 1 // Legacy rules have exactly the v1 behavior.
	}
	for _, preset := range builtinModePresets {
		if preset.Mode == mode && preset.Version == version {
			return preset, true
		}
	}
	return BuiltinModePreset{}, false
}

func currentModePresetVersion(mode string) int {
	for _, preset := range builtinModePresets {
		if preset.Mode == mode {
			return preset.Version
		}
	}
	return 0
}

func rulesForMode(mode string, seconds int) *Rules {
	rules := &Rules{Mode: mode, Seconds: seconds}
	if version := currentModePresetVersion(mode); version > 0 {
		rules.PresetVersion = &version
	}
	return rules
}

func builtinModePresetCatalog() []BuiltinModePreset {
	return append([]BuiltinModePreset(nil), builtinModePresets...)
}
