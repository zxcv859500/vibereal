package studioapp

import "encoding/json"

// Detaching a library model must also detach source/override references. Work
// against the old resolved view so a different instance model stays different.
func (p *GameProject) inlinePrefabAsset(asset Asset) error {
	_, before, err := p.resolvePrefabProject()
	if err != nil {
		return err
	}
	inline := func(objects []Object) {
		for i := range objects {
			if objects[i].AssetID == asset.ID {
				objects[i].AssetID = ""
				model := asset.Model
				objects[i].Model = &model
			}
		}
	}
	for i := range p.Levels {
		inline(p.Levels[i].Scene.Objects)
	}
	for i := range p.Prefabs {
		inline(p.Prefabs[i].Objects)
	}
	for i := range p.Prefabs {
		definition := &p.Prefabs[i]
		if definition.VariantOf == "" {
			continue
		}
		effective, err := p.expandedPrefabDefinition(definition.ID)
		if err != nil {
			return err
		}
		variant := PrefabInstance{Overrides: definition.Overrides}
		for _, source := range effective.Objects {
			if source.AssetID != asset.ID {
				continue
			}
			desired := clonePrefabObject(source)
			desired.AssetID = ""
			model := asset.Model
			desired.Model = &model
			currentRaw, err := json.Marshal(source)
			if err != nil {
				return err
			}
			desiredRaw, err := json.Marshal(desired)
			if err != nil {
				return err
			}
			var currentValue, desiredValue map[string]any
			if err = json.Unmarshal(currentRaw, &currentValue); err != nil {
				return err
			}
			if err = json.Unmarshal(desiredRaw, &desiredValue); err != nil {
				return err
			}
			from, to := map[string]any{}, map[string]any{}
			for _, key := range []string{"assetId", "model"} {
				if value, ok := currentValue[key]; ok {
					from[key] = value
				}
				if value, ok := desiredValue[key]; ok {
					to[key] = value
				}
			}
			for _, change := range prefabDiffValues(from, to, nil) {
				change.Kind, change.SourceID = "object", source.ID
				if err = prefabMergeOverride(&variant, change, desiredValue); err != nil {
					return err
				}
			}
		}
		definition.Overrides = variant.Overrides
	}
	for i := range p.PrefabInstances {
		instance := &p.PrefabInstances[i]
		definition, err := p.expandedPrefabDefinition(instance.PrefabID)
		if err != nil {
			return err
		}
		old := map[string]Object{}
		for _, object := range before[instance.LevelID].Scene.Objects {
			old[object.ID] = object
		}
		for _, source := range definition.Objects {
			desired, exists := old[instance.IDs.Objects[source.ID]]
			if !exists {
				continue
			}
			if desired.AssetID == asset.ID {
				desired.AssetID = ""
				model := asset.Model
				desired.Model = &model
			}
			raw, err := json.Marshal(source)
			if err != nil {
				return err
			}
			current, err := objectFields(raw)
			if err != nil {
				return err
			}
			for _, override := range instance.Overrides {
				if override.Kind != "object" || override.SourceID != source.ID || len(override.Path) == 0 {
					continue
				}
				if override.Path[0] != "assetId" && override.Path[0] != "model" {
					continue
				}
				if err = applyPrefabPatch(current, override.Path, override.Value, override.Remove); err != nil {
					return err
				}
			}
			currentRaw, err := json.Marshal(current)
			if err != nil {
				return err
			}
			desiredRaw, err := json.Marshal(desired)
			if err != nil {
				return err
			}
			var currentValue, desiredValue map[string]any
			if err = json.Unmarshal(currentRaw, &currentValue); err != nil {
				return err
			}
			if err = json.Unmarshal(desiredRaw, &desiredValue); err != nil {
				return err
			}
			from, to := map[string]any{}, map[string]any{}
			for _, key := range []string{"assetId", "model"} {
				if v, ok := currentValue[key]; ok {
					from[key] = v
				}
				if v, ok := desiredValue[key]; ok {
					to[key] = v
				}
			}
			for _, change := range prefabDiffValues(from, to, nil) {
				change.Kind, change.SourceID = "object", source.ID
				if err = prefabMergeOverride(instance, change, desiredValue); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
