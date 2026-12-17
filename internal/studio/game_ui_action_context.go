package studioapp

import (
	"bytes"
	"slices"
)

// The native action editors need real declarations from every applicable
// level. Display binding options are unsuitable: their game-variable union
// may describe a fallback without a runtime slot in a particular level.
// This is authoring metadata, never an expanded prefab or executable program.
func (p GameProject) gameUIActionContext(revision string) fields {
	audioAssets := make([]fields, 0)
	for _, asset := range p.Assets {
		if asset.Kind == "audio" {
			audioAssets = append(audioAssets, fields{"id": asset.ID, "name": asset.Name, "kind": "audio"})
		}
	}
	levels := make([]fields, 0, len(p.Levels))
	for _, level := range p.Levels {
		objects := make([]Object, 0, len(level.Scene.Objects))
		gates := []fields{}
		for _, object := range level.Scene.Objects {
			// Geometry is neither a selector nor a capability requirement.
			// Strip it before cloning, including large legacy inline models.
			object.Model = nil
			objects = append(objects, clonePrefabObject(object))
			if object.hasRole("exit") {
				gates = append(gates, fields{"id": object.ID, "name": object.Name})
			}
		}
		variables := []LogicVariable{}
		signals := []LogicSignal{}
		functions := []LogicFunction{}
		if logic := level.Scene.Logic; logic != nil {
			for _, variable := range logic.Variables {
				variable.Initial = bytes.Clone(variable.Initial)
				variable.Options = slices.Clone(variable.Options)
				variables = append(variables, variable)
			}
			signals = append(signals, logic.Signals...)
			functions = gameUIActionSignatures(logic.Functions)
		}
		levels = append(levels, fields{
			"id": level.ID, "name": level.Scene.Name,
			"scene": fields{"objects": objects},
			"logic": fields{"version": 7, "variables": variables, "signals": signals, "functions": functions},
			"gates": gates,
		})
	}
	uiScreens := make([]fields, 0)
	if p.UI != nil {
		uiScreens = make([]fields, 0, len(p.UI.Screens))
		for _, screen := range p.UI.Screens {
			uiScreens = append(uiScreens, fields{
				"id": screen.ID, "name": screen.Name, "role": screen.Role,
				"modal": screen.Modal, "levels": append([]string{}, screen.Levels...),
			})
		}
	}
	prefabs := make([]fields, 0, len(p.Prefabs))
	for _, prefab := range p.Prefabs {
		inputs := prefab.Inputs
		inputs.Actors = append([]PrefabActorInput{}, inputs.Actors...)
		for i := range inputs.Actors {
			inputs.Actors[i].Requires = slices.Clone(inputs.Actors[i].Requires)
		}
		inputs.Variables = append([]PrefabVariableInput{}, inputs.Variables...)
		for i := range inputs.Variables {
			inputs.Variables[i].Options = slices.Clone(inputs.Variables[i].Options)
		}
		inputs.Signals = append([]PrefabSignalInput{}, inputs.Signals...)
		inputs.Portals = append([]PrefabPortalInput{}, inputs.Portals...)
		prefabs = append(prefabs, fields{"id": prefab.ID, "name": prefab.Name, "inputs": inputs, "objectCount": len(prefab.Objects)})
	}
	return fields{
		"version": 1, "actionVersion": 7, "projectRevision": revision, "uiScreens": uiScreens,
		"catalog": componentCatalog(), "projectFunctions": gameUIActionSignatures(p.ProjectFunctions),
		"prefabs": prefabs, "levels": levels, "audioAssets": audioAssets,
	}
}

func gameUIActionSignatures(functions []LogicFunction) []LogicFunction {
	result := make([]LogicFunction, 0, len(functions))
	for _, function := range functions {
		parameters := append([]LogicParameter{}, function.Parameters...)
		for i := range parameters {
			parameters[i].Requires = slices.Clone(parameters[i].Requires)
			parameters[i].RequiresCollision = cloneGameUIPointer(parameters[i].RequiresCollision)
		}
		result = append(result, LogicFunction{
			ID: function.ID, Name: function.Name, Parameters: parameters, ReturnType: function.ReturnType,
			Locals: []LogicLocal{}, Actions: []LogicAction{},
		})
	}
	return result
}
