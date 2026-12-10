package studioapp

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
)

type gameUIBindingOption struct {
	Variable string          `json:"variable"`
	Name     string          `json:"name"`
	Type     string          `json:"type"`
	Initial  json.RawMessage `json:"initial"`
}

// Use authored declarations, never the expanded prefab execution program.
// The designer intersects level choices by key/type for its selected levels;
// validateGameUIBinding remains the authority when a draft is saved/previewed.
func (p GameProject) gameUIBindingOptions() fields {
	game := []gameUIBindingOption{}
	levels := map[string][]gameUIBindingOption{}
	option := func(v LogicVariable) (gameUIBindingOption, bool) {
		typeName := v.Type
		if gameUIStringListVariable(v) {
			typeName = "stringList"
		}
		if typeName == "array" || typeName == "map" || typeName == "record" || v.Options != nil || !slices.Contains([]string{"boolean", "number", "string", "stringList"}, typeName) {
			return gameUIBindingOption{}, false
		}
		if typeName == "stringList" {
			if _, err := parseGameUIStringList(v.Initial); err != nil {
				return gameUIBindingOption{}, false
			}
		}
		return gameUIBindingOption{Variable: v.key(), Name: v.Name, Type: typeName, Initial: bytes.Clone(v.Initial)}, true
	}
	less := func(a, b gameUIBindingOption) int { return strings.Compare(a.Variable, b.Variable) }
	definitions, err := p.gameStateCatalog()
	if err == nil {
		for _, v := range definitions {
			if o, ok := option(v); ok {
				game = append(game, o)
			}
		}
	}
	slices.SortFunc(game, less)
	for _, level := range p.Levels {
		choices := []gameUIBindingOption{}
		if level.Scene.Logic != nil {
			for _, v := range level.Scene.Logic.Variables {
				if v.Scope == "level" {
					if o, ok := option(v); ok {
						choices = append(choices, o)
					}
				}
			}
		}
		slices.SortFunc(choices, less)
		levels[level.ID] = choices
	}
	return fields{"game": game, "levels": levels}
}

// A rejected edit must identify its own pending form, including failures that
// occur before the command handler (packet shape, loading and play guards).
func (d *desktop) commandNotice(raw []byte, message string) {
	var request struct {
		Type                string
		GenerationRequestID string `json:"generationRequestId"`
		SaveRequestID       string `json:"saveRequestId"`
	}
	_ = json.Unmarshal(raw, &request)
	if request.Type == "projectGenerationRestore" {
		d.send(fields{"type": "notice", "projectGenerationRestoreRequestId": request.GenerationRequestID, "message": message})
		return
	}
	if request.Type == "projectGenerationCreate" || request.Type == "projectGenerationDelete" {
		d.send(fields{"type": "notice", "projectGenerationRequestId": request.GenerationRequestID, "message": message})
		return
	}
	if isProjectSaveCommand(request.Type) {
		d.projectSaveNotice(raw, message)
		return
	}
	if request.Type == "checkpointSave" {
		d.savegameSlotNotice(request.SaveRequestID, message)
		return
	}
	if strings.HasPrefix(request.Type, "savegameSlot") {
		d.projectSaveNotice(raw, message)
		return
	}
	if isGameReleaseCommand(request.Type) {
		d.gameReleaseNotice(raw, message)
		return
	}
	if strings.HasPrefix(request.Type, "gameUI") {
		d.gameUINotice(raw, message)
		return
	}
	if request.Type == "componentTypesSet" || request.Type == "componentsSet" {
		d.componentTypeNotice(raw, message)
		return
	}
	d.prefabNotice(raw, message)
}
