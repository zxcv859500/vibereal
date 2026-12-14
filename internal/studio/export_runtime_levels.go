package studioapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
)

// writeHTMLRuntimeLevelsJSONToContext compiles and writes one level at a time.
// The caller stages this JSON on disk so the export does not keep every
// compiled prototype catalog in memory while it builds the core project JSON.
func writeHTMLRuntimeLevelsJSONToContext(ctx context.Context, dst io.Writer, project GameProject, prefabViews map[string]PrefabLevelView, used map[string]bool) (int, error) {
	return writeHTMLRuntimeLevelsJSONWithCheckpointDefaults(ctx, dst, project, prefabViews, used, false)
}

func writeHTMLRuntimeLevelsJSONWithCheckpointDefaults(ctx context.Context, dst io.Writer, project GameProject, prefabViews map[string]PrefabLevelView, used map[string]bool, checkpointDefaults bool) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if used == nil {
		return 0, errors.New("HTML actor 에셋 사용 목록이 없습니다.")
	}
	levelIDs := make([]string, 0, len(project.Levels))
	for _, level := range project.Levels {
		levelIDs = append(levelIDs, level.ID)
	}
	sort.Strings(levelIDs)
	writer := htmlExportContextWriter{ctx: ctx, dst: dst}
	if _, err := writer.WriteString("{"); err != nil {
		return 0, err
	}
	count := 0
	for _, levelID := range levelIDs {
		if err := ctx.Err(); err != nil {
			return count, err
		}
		view, ok := prefabViews[levelID]
		if !ok {
			return count, fmt.Errorf("레벨 %s의 HTML actor 실행 데이터를 찾을 수 없습니다.", levelID)
		}
		if checkpointDefaults && project.UI == nil && view.Scene.Logic == nil && project.Version >= 12 {
			// Keep the runtime catalog identical to the savegame basis compiler.
			// This execution-only default is not included in the authored content hash.
			view.Scene.Logic = emptyRuntimeLogic()
		}
		runtime, err := project.compileRuntimeLevelWithResolved(levelID, view, nil)
		if err != nil {
			return count, fmt.Errorf("레벨 %s의 HTML actor 실행 데이터를 준비할 수 없습니다: %w", levelID, err)
		}
		if err := ctx.Err(); err != nil {
			runtime = nil
			return count, err
		}
		if len(runtime.Behavior) == 0 {
			runtime = nil
			continue
		}
		assetIDs := make([]string, 0, len(runtime.Scene.Assets))
		for _, asset := range runtime.Scene.Assets {
			if err := ctx.Err(); err != nil {
				runtime = nil
				return count, err
			}
			assetIDs = append(assetIDs, asset.ID)
			used[asset.ID] = true
		}
		sort.Strings(assetIDs)
		value := htmlRuntimeLevel{Behavior: runtime.Behavior, Prototypes: runtime.Prototypes, AssetIDs: assetIDs}
		runtime = nil
		encoded, err := json.Marshal(value)
		value = htmlRuntimeLevel{}
		if err != nil {
			return count, err
		}
		if err := ctx.Err(); err != nil {
			return count, err
		}
		if count > 0 {
			if _, err := writer.WriteString(","); err != nil {
				return count, err
			}
		}
		encodedKey, err := json.Marshal(levelID)
		if err != nil {
			return count, err
		}
		if _, err := writer.Write(encodedKey); err != nil {
			return count, err
		}
		if _, err := writer.WriteString(":"); err != nil {
			return count, err
		}
		if _, err := writer.Write(encoded); err != nil {
			return count, err
		}
		encoded = nil
		count++
	}
	if _, err := writer.WriteString("}"); err != nil {
		return count, err
	}
	if err := ctx.Err(); err != nil {
		return count, err
	}
	return count, nil
}
