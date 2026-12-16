package studioapp

import (
	"encoding/json"
	"errors"
	"math"

	"vibereal.studio/editor/internal/enginehost"
	"vibereal.studio/editor/internal/enginewire"
)

// All production entrypoints and real-child host tests share both validators.
func playbackEngineConfig() enginehost.Config {
	return enginehost.Config{ValidateProjectContext: validatePlaybackContextWithVersion, ValidateLifecycle: validatePlaybackLifecycle}
}

// Compiled visit state belongs to its program/registry, not to Scene.Logic.
// The full wire check validates private instances, ownership, typed visit state,
// weak references, restore pairs and budgets. The host additionally validates
// the strict authored scene, arrival gate and the declared game-variable overlay.
// Ordinary Start and lifecycle worlds without compiled behavior retain the
// legacy validator below; recognizing an "instances" field never grants a bypass.
func validatePlaybackLifecycle(raw json.RawMessage) error {
	start, err := enginewire.ValidateStart(raw)
	if err != nil {
		return err
	}
	if len(start.Lifecycle) == 0 {
		return errors.New("수명 시작 문맥이 필요합니다.")
	}
	var lifecycle struct{ Behavior json.RawMessage }
	if err := json.Unmarshal(start.Lifecycle, &lifecycle); err != nil {
		return err
	}
	if len(lifecycle.Behavior) == 0 {
		return validatePlaybackContextWithVersion(start.Scene, start.ProjectFunctions, playbackProjectVersion(start))
	}
	var scene map[string]json.RawMessage
	if err := json.Unmarshal(start.Scene, &scene); err != nil {
		return err
	}
	var game map[string]json.RawMessage
	if raw, exists := scene["gameState"]; exists {
		if err := json.Unmarshal(raw, &game); err != nil {
			return err
		}
	}
	delete(scene, "visit")
	delete(scene, "gameState")
	clean, err := json.Marshal(scene)
	if err != nil {
		return err
	}
	if err := validatePlaybackContextWithVersion(clean, start.ProjectFunctions, playbackProjectVersion(start)); err != nil {
		return err
	}
	// Decode declarations only: internal actions such as spawnProgram are not
	// public authoring syntax. Full compiled semantics are checked in the child.
	var behavior struct {
		Logic struct{ Variables []LogicVariable }
	}
	if err := json.Unmarshal(lifecycle.Behavior, &behavior); err != nil {
		return err
	}
	definitions := map[string]LogicVariable{}
	for _, variable := range behavior.Logic.Variables {
		if variable.Scope == "game" {
			definitions[variable.key()] = variable
		}
	}
	return validateProjectGameState(game, definitions)
}

func playbackProjectVersion(start enginewire.Start) int {
	if start.AuthoringProjectVersion == 0 {
		return enginewire.ProjectVersion
	}
	return start.AuthoringProjectVersion
}

// Playback metadata is host-owned and never a saved Scene property. Validate
// and remove only these fields before strict authoring schema validation.
func validatePlaybackScene(raw json.RawMessage) error {
	return validatePlaybackContext(raw, nil)
}

func validatePlaybackContext(raw, library json.RawMessage) error {
	return validatePlaybackContextWithVersion(raw, library, enginewire.ProjectVersion)
}

func validatePlaybackContextWithVersion(raw, library json.RawMessage, projectVersion int) error {
	var functions []LogicFunction
	if library != nil {
		if err := json.Unmarshal(library, &functions); err != nil {
			return err
		}
		if functions == nil {
			return errors.New("공용 함수 문맥은 배열이어야 합니다.")
		}
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return err
	}
	var arrival *string
	if data, ok := fields["arrivalGateId"]; ok {
		if err := json.Unmarshal(data, &arrival); err != nil || arrival == nil {
			return errors.New("도착 관문 정보를 확인하세요.")
		}
		delete(fields, "arrivalGateId")
	}
	var visit struct {
		Hidden    []string       `json:"hidden"`
		Remaining *float64       `json:"remaining"`
		Logic     *BehaviorState `json:"logic"`
	}
	if data, ok := fields["visit"]; ok {
		if err := json.Unmarshal(data, &visit); err != nil || len(visit.Hidden) > 256 {
			return errors.New("레벨 방문 정보를 확인하세요.")
		}
		if visit.Remaining != nil && (math.IsNaN(*visit.Remaining) || !within(*visit.Remaining, 0, 600)) {
			return errors.New("방문한 레벨의 남은 시간을 확인하세요.")
		}
		delete(fields, "visit")
	}
	var gameState map[string]json.RawMessage
	if data, ok := fields["gameState"]; ok {
		if err := json.Unmarshal(data, &gameState); err != nil || gameState == nil {
			return errors.New("게임 변수 상태를 확인하세요.")
		}
		delete(fields, "gameState")
	}
	clean, err := json.Marshal(fields)
	if err != nil {
		return err
	}
	var s Scene
	if err := json.Unmarshal(clean, &s); err != nil {
		return err
	}
	if projectVersion == 0 {
		projectVersion = enginewire.ProjectVersion
	}
	// Play requests carry a validated level snapshot and its project format.
	// Keep runtime checks aligned with the authoring contract that accepted it.
	authoring := &AuthoringContext{ProjectVersion: projectVersion, Prefabs: []PrefabDefinition{}, ComponentTypes: []ComponentTypeDefinition{}}
	if err := s.validateWithAuthoring(functions, authoring); err != nil {
		return err
	}
	if err := validateGameState(gameState, s); err != nil {
		return err
	}
	if visit.Logic != nil {
		if err := visit.Logic.validate(s); err != nil {
			return err
		}
	}
	if arrival != nil && *arrival != "" {
		found := false
		for _, o := range s.Objects {
			if o.ID == *arrival && o.hasRole("exit") {
				found = true
			}
		}
		if !found {
			return errors.New("도착 관문을 찾을 수 없습니다.")
		}
	}
	return nil
}
