package studioapp

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"runtime"
)

func supportsGPUForDesktop(b string) bool {
	return b == "auto" || b == "opengl" || (b == "metal" && runtime.GOOS == "darwin") || (b == "d3d11" && runtime.GOOS == "windows")
}

func readDesktopGPU(dir string) string {
	var s gpuSetting
	data, err := os.ReadFile(filepath.Join(dir, "graphics.json"))
	if err == nil && json.Unmarshal(data, &s) == nil && supportsGPUForDesktop(s.Backend) {
		return s.Backend
	}
	return "auto"
}

func (d *desktop) editJob(op desktopInput) error {
	if d.cancelEdit != nil {
		return errors.New("이전 편집 요청이 진행 중입니다.")
	}
	if op.Type == "planRefine" && d.pendingPlan == nil {
		return errors.New("추가 요청을 반영할 AI 변경안이 없습니다.")
	}
	ctx, cancel := context.WithCancel(d.ctx)
	d.cancelEdit = cancel
	version, raw := d.version, d.scene
	project := d.project.editable()
	history := append([]Turn(nil), d.history...)
	if op.Type == "planRefine" {
		project = d.pendingPlan.Project.editable()
		history = append([]Turn(nil), d.pendingPlan.History...)
		if view, err := project.view(project.ActiveLevelID); err != nil {
			cancel()
			d.cancelEdit = nil
			return err
		} else if raw, err = json.Marshal(view); err != nil {
			cancel()
			d.cancelEdit = nil
			return err
		}
	}
	var planBaseProject *GameProject
	if op.Type == "plan" || op.Type == "planRefine" {
		base := project.editable()
		planBaseProject = &base
	}
	library := nonNilProjectFunctions(project.ProjectFunctions)
	d.send(fields{"type": "notice", "message": "장면 변경을 준비하고 있습니다…", "pending": true})
	go func() {
		defer cancel()
		var next json.RawMessage
		var nextFunctions *[]LogicFunction
		var nextGameUI *GameUIEditPatch
		var projectCandidate *GameProject
		var sourceUpdate *assetSourceUpdate
		var aiUsage *aiUsageSummary
		var err error
		msg := "장면을 변경했습니다."
		switch op.Type {
		case "new", "levelCreate":
			err = d.app.job(ctx, fields{"kind": "starter", "template": op.Template}, &next)
		case "plan", "planRefine":
			var scene Scene
			err = json.Unmarshal(raw, &scene)
			var plan Plan
			if err == nil {
				var settings Settings
				var key string
				settings, key, err = d.app.settings.forRequest()
				if err == nil {
					if settings.Provider == "local" {
						err = d.app.job(ctx, fields{"kind": "plan", "prompt": op.Prompt, "scene": raw, "selection": op.Selection, "projectFunctions": library, "authoring": project.authoringContext()}, &plan)
					} else {
						var functionUsage []projectFunctionUsage
						functionUsage, err = project.functionUsage()
						if err == nil {
							plan, err = d.app.ai.plan(ctx, settings, key, PlanRequest{Prompt: op.Prompt, Scene: scene, SelectedID: op.Selection, History: history, ProjectFunctions: library, ProjectFunctionUsage: functionUsage, Project: &project, Authoring: project.authoringContext()})
							aiUsage = plan.Usage
						}
					}
				}
			}
			if err == nil {
				next, err = json.Marshal(plan.Scene)
				msg = plan.Summary
				nextFunctions = plan.ProjectFunctions
				nextGameUI = plan.GameUIEdits
				projectCandidate = plan.projectCandidate
			}
		case "obj", "assetImport", "assetReimport":
			next, msg, sourceUpdate, err = d.importModelWithSource(ctx, raw, op)
		case "assetSourceEdit":
			var scene Scene
			err = json.Unmarshal(raw, &scene)
			if err == nil {
				index := scene.assetPosition(op.AssetID)
				if index < 0 {
					err = errors.New("편집할 프로젝트 에셋을 찾을 수 없습니다.")
				} else {
					var mesh Mesh
					err = d.app.job(ctx, fields{"kind": "obj", "text": op.SourceText, "name": scene.Assets[index].Name}, &mesh)
					if err == nil {
						scene.Assets[index].Model = mesh
						scene.Assets[index].UVOrigin = "bottom-left"
						next, err = json.Marshal(scene)
						sourceUpdate = &assetSourceUpdate{AssetID: op.AssetID, Text: op.SourceText}
						msg = "OBJ 원본과 이 에셋을 사용하는 모든 레벨 액터를 갱신했습니다."
					}
				}
			}
		}
		if ctx.Err() == nil {
			d.post(taskResult{kind: op.Type, version: version, raw: next, projectFunctions: nextFunctions, gameUIEdits: nextGameUI, projectCandidate: projectCandidate, planBaseProject: planBaseProject, assetSource: sourceUpdate, usage: aiUsage, message: msg, err: err, prompt: op.Prompt, name: op.Name, preview: op.Preview || op.Type == "planRefine"})
		}
	}()
	return nil
}

func (d *desktop) editObject(op desktopInput) error {
	if op.Type == "logicSet" {
		return d.setProjectLogic(op)
	}
	var s Scene
	if err := json.Unmarshal(d.scene, &s); err != nil {
		return err
	}
	found := false
	msg := "변경 사항을 저장했습니다."
	switch op.Type {
	case "convertPlayer", "convertActor":
		selection := op.Selection
		if op.Type == "convertPlayer" && selection == "" {
			for _, object := range s.Objects {
				if object.hasRole("controller") {
					selection = object.ID
					break
				}
			}
		}
		if selection != "" && d.project.prefabOwnership(d.project.ActiveLevelID)["object"][selection].InstanceID != "" {
			return errors.New("프리팹 인스턴스 액터는 연결을 해제한 뒤 일반 엔티티로 변환하세요.")
		}
		for i, object := range s.Objects {
			if object.ID != selection {
				continue
			}
			if op.Type == "convertPlayer" && !object.hasRole("controller") {
				return errors.New("플레이어 액터를 선택하세요.")
			}
			converted, err := convertLegacyActorObject(object, s.Speed)
			if err != nil {
				return err
			}
			s.Objects[i] = converted
			found = true
			msg = "선택한 내장 액터를 일반 엔티티와 컴포넌트로 변환했습니다."
			break
		}
		if !found {
			return errors.New("변환할 내장 액터를 선택하세요.")
		}
	case "project":
		s.Name = op.Name
		s.Theme = op.Theme
		if op.Speed != nil {
			s.setMovementSpeed(*op.Speed)
		}
		if op.Goal != nil {
			s.Goal = *op.Goal
		}
		if op.Mode != "" {
			seconds := 60
			if op.Seconds != nil {
				seconds = *op.Seconds
			}
			s.Rules = rulesForMode(op.Mode, seconds)
			if s.Rules.PresetVersion != nil && s.Version < 13 {
				s.Version = 13
			} else if s.Rules.Mode == "custom" && s.Version < 12 {
				s.Version = 12
			}
		}
		if op.Gravity != nil {
			s.Physics = &Physics{*op.Gravity}
		} else {
			s.Physics = nil
		}
		found = true
	case "add":
		names := map[string]string{"crystal": "수정", "tree": "나무", "rock": "바위", "gate": "관문", "platform": "단상", "hazard": "가시", "lamp": "등불", "entity": "일반 엔티티"}
		name, ok := names[op.Kind]
		if !ok {
			return errors.New("추가할 오브젝트 종류를 확인하세요.")
		}
		added := s.addObject(op.Kind, name)
		if op.Kind == "entity" {
			added.Components = &Components{Render: &RenderComponent{Shape: "box"}}
		}
		found = true
	case "assetPlace", "assetRename", "assetDelete", "assetBaseColorSet", "assetPBRTextureMapsSet", "assetStorageFolderSet", "assetTagsSet", "assetMetadataSet":
		var err error
		msg, err = s.editAsset(op)
		if err != nil {
			return err
		}
		found = true
	case "update", "delete", "resetModel":
		for i, o := range s.Objects {
			if op.Type == "update" && op.Object != nil && op.Object.ID == o.ID {
				updated := *op.Object
				updated.Portal = o.Portal
				if updated.AssetID == "" && updated.Model == nil {
					updated.AssetID = o.AssetID
				}
				s.Objects[i] = updated
				found = true
				break
			}
			if op.Type == "resetModel" && op.Selection == o.ID {
				s.Objects[i].Model, s.Objects[i].AssetID = nil, ""
				if o.Components != nil && o.Components.Render != nil && o.Components.Render.Shape == "model" {
					components := *o.Components
					components.Render = &RenderComponent{Shape: "box"}
					s.Objects[i].Components = &components
					msg = "일반 엔티티의 모델을 기본 상자로 복원했습니다."
				}
				found = true
				break
			}
			if op.Type == "delete" && op.Selection == o.ID {
				if s.Rules != nil && s.Rules.Mode == "custom" && o.controlled() && s.Version < 12 {
					s.Version = 12
				}
				s.Objects = append(s.Objects[:i], s.Objects[i+1:]...)
				if o.hasRole("collectible") {
					count := 0
					for _, other := range s.Objects {
						if other.hasRole("collectible") {
							count++
						}
					}
					s.Goal = min(s.Goal, count)
				}
				found = true
				break
			}
		}
	}
	if !found {
		return errors.New("변경할 오브젝트를 선택하세요.")
	}
	raw, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return d.change(raw, msg, op.Type)
}

func (s *Scene) addObject(kind, name string) *Object {
	x, z := 0., 0.
	for i := 0; i < 64; i++ {
		r := .9 + math.Sqrt(float64(i))*.65
		x = math.Round(10*r*math.Cos(float64(i)*2.4)) / 10
		z = math.Round(10*r*math.Sin(float64(i)*2.4)) / 10
		free := true
		for _, o := range s.Objects {
			if math.Hypot(o.X-x, o.Z-z) < 1.1*o.Scale {
				free = false
				break
			}
		}
		if free {
			break
		}
	}
	s.Objects = append(s.Objects, Object{ID: kind + "_" + rand.Text(), Type: kind, Name: name, X: x, Z: z, Scale: 1})
	return &s.Objects[len(s.Objects)-1]
}
