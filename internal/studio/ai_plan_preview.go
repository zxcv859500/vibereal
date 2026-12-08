package studioapp

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"
)

const (
	maxAIPlanPreviewChanges = 40
	maxAIPlanBatchRequests  = 6
)

type planPreviewChange struct {
	Group  string `json:"group"`
	Name   string `json:"name"`
	Before string `json:"before"`
	After  string `json:"after"`
}

type desktopPlanPreview struct {
	Token               string
	BaseProjectRevision string
	Project             GameProject
	History             []Turn
	RequestCount        int
	Summary             string
}

func (d *desktop) stagePlanPreview(result taskResult) error {
	baseProject := d.project
	baseRevision := d.projectRevision
	history := append([]Turn(nil), d.history...)
	requestCount := 1
	previous := (*desktopPlanPreview)(nil)
	if result.kind == "planRefine" {
		previous = d.pendingPlan
		if previous == nil || previous.BaseProjectRevision != d.projectRevision {
			return errors.New("AI 변경안이 만료되었습니다. 현재 장면에서 다시 요청하세요.")
		}
		if previous.RequestCount >= maxAIPlanBatchRequests {
			return errors.New("한 묶음에는 AI 요청을 최대 6개까지 넣을 수 있습니다.")
		}
		baseRevision = previous.BaseProjectRevision
		requestCount = previous.RequestCount + 1
		history = append([]Turn(nil), previous.History...)
		if result.planBaseProject != nil {
			baseProject = *result.planBaseProject
		} else {
			baseProject = previous.Project
		}
	} else if result.planBaseProject != nil {
		baseProject = *result.planBaseProject
	}
	var scene Scene
	if err := json.Unmarshal(result.raw, &scene); err != nil {
		return fmt.Errorf("AI 변경안을 읽지 못했습니다: %w", err)
	}
	project := GameProject{}
	if result.projectCandidate != nil {
		project = *result.projectCandidate
		if project.ActiveLevelID != d.project.ActiveLevelID {
			return errors.New("AI 변경안이 현재 편집 레벨을 바꾸려고 합니다.")
		}
		if err := project.validate(); err != nil {
			return err
		}
	} else {
		candidate, err := baseProject.projectForPlan(Plan{Scene: scene, ProjectFunctions: result.projectFunctions, GameUIEdits: result.gameUIEdits})
		if err != nil {
			return err
		}
		project = candidate
	}
	before, err := d.project.portable()
	if err != nil {
		return err
	}
	after, err := project.portable()
	if err != nil {
		return err
	}
	changes, err := planPreviewChanges(before, after)
	if err != nil {
		return err
	}
	if previous != nil {
		previousBytes, err := previous.Project.portable()
		if err != nil {
			return err
		}
		if bytes.Equal(after, previousBytes) {
			d.notice("추가 요청으로 변경된 내용이 없어 기존 AI 변경안을 유지했습니다.")
			return d.sendPlanPreview(previous, nil)
		}
	}
	if len(changes) == 0 {
		if previous != nil {
			d.pendingPlan = nil
			d.planRefineReady = false
			d.notice("추가 요청으로 누적 변경이 모두 취소되어 적용할 변경이 없습니다.")
			return nil
		}
		d.notice("제안된 변경이 없습니다.")
		return nil
	}
	summary := truncatePlanPreview(strings.TrimSpace(result.message), 500)
	if summary == "" {
		summary = "AI가 제안한 변경 내용을 검토하세요."
	}
	if strings.TrimSpace(result.prompt) != "" {
		history = append(history, Turn{"user", result.prompt}, Turn{"assistant", summary})
	}
	token := rand.Text()
	d.pendingPlan = &desktopPlanPreview{Token: token, BaseProjectRevision: baseRevision, Project: project, History: history, RequestCount: requestCount, Summary: summary}
	d.planRefineReady = false
	return d.sendPlanPreview(d.pendingPlan, result.usage)
}

func (d *desktop) sendPlanPreview(pending *desktopPlanPreview, usage *aiUsageSummary) error {
	if pending == nil {
		return errors.New("AI 변경안이 만료되었습니다. 현재 장면에서 다시 요청하세요.")
	}
	before, err := d.project.portable()
	if err != nil {
		return err
	}
	after, err := pending.Project.portable()
	if err != nil {
		return err
	}
	changes, err := planPreviewChanges(before, after)
	if err != nil {
		return err
	}
	if len(changes) == 0 {
		return errors.New("제안된 변경이 없습니다.")
	}
	displaySummary := pending.Summary
	if pending.RequestCount > 1 {
		displaySummary = fmt.Sprintf("%d개 AI 요청을 하나의 변경으로 묶었습니다.\n\n최근 요청: %s", pending.RequestCount, displaySummary)
	}
	if usageText := aiUsageSummaryText(usage); usageText != "" {
		if pending.RequestCount > 1 {
			displaySummary += "\n\n마지막 요청 사용량\n" + usageText
		} else {
			displaySummary += "\n\n" + usageText
		}
	}
	d.send(fields{
		"type": "planPreview", "planToken": pending.Token,
		"baseProjectRevision": pending.BaseProjectRevision, "summary": displaySummary,
		"changes": changes, "requestCount": pending.RequestCount,
		"canRefine": pending.RequestCount < maxAIPlanBatchRequests,
	})
	return nil
}

func (d *desktop) armPlanRefinement(op desktopInput) error {
	pending := d.pendingPlan
	if pending == nil || op.PlanToken == "" || op.PlanToken != pending.Token {
		return errors.New("AI 변경안이 만료되었습니다. 현재 장면에서 다시 요청하세요.")
	}
	if op.BaseProjectRevision != pending.BaseProjectRevision || pending.BaseProjectRevision != d.projectRevision {
		d.pendingPlan = nil
		d.planRefineReady = false
		return errors.New("요청한 뒤 프로젝트가 변경되어 오래된 AI 변경안을 이어 가지 않았습니다.")
	}
	if d.cancelEdit != nil {
		return errors.New("추가 AI 요청이 이미 진행 중입니다.")
	}
	if d.run != "" || d.wantPlay {
		return errors.New("플레이 중에는 AI 변경안을 이어서 편집할 수 없습니다.")
	}
	if pending.RequestCount >= maxAIPlanBatchRequests {
		return errors.New("한 묶음에는 AI 요청을 최대 6개까지 넣을 수 있습니다.")
	}
	d.planRefineReady = true
	d.notice("추가 요청을 입력한 뒤 AI 변경을 누르면 기존 미리보기에 묶입니다. 적용을 누를 때까지 저장되지 않습니다.")
	return nil
}

func (d *desktop) applyPlanPreview(op desktopInput) error {
	pending := d.pendingPlan
	if pending == nil || op.PlanToken == "" || op.PlanToken != pending.Token {
		return errors.New("AI 변경안이 만료되었습니다. 현재 장면에서 다시 요청하세요.")
	}
	if op.BaseProjectRevision != pending.BaseProjectRevision {
		return errors.New("AI 변경안의 기준 revision이 다릅니다. 현재 장면에서 다시 요청하세요.")
	}
	if pending.BaseProjectRevision != d.projectRevision {
		d.pendingPlan = nil
		d.planRefineReady = false
		return errors.New("요청한 뒤 프로젝트가 변경되어 오래된 AI 변경안을 적용하지 않았습니다.")
	}
	if d.cancelEdit != nil {
		return errors.New("추가 AI 요청이 진행 중이므로 결과를 기다린 뒤 변경안을 적용하세요.")
	}
	if d.run != "" || d.wantPlay {
		return errors.New("플레이 중에는 AI 변경안을 적용할 수 없습니다.")
	}
	d.pendingPlan = nil
	d.planRefineReady = false
	if err := d.commit(pending.Project, pending.Summary, "plan"); err != nil {
		return err
	}
	d.history = boundedPlanHistory(pending.History)
	return nil
}

func (d *desktop) discardPlanPreview(op desktopInput) error {
	if d.pendingPlan == nil || op.PlanToken == "" || op.PlanToken != d.pendingPlan.Token {
		return errors.New("AI 변경안이 이미 만료되었습니다.")
	}
	if d.cancelEdit != nil {
		return errors.New("추가 AI 요청이 진행 중이므로 결과를 기다린 뒤 변경안을 폐기하세요.")
	}
	d.pendingPlan = nil
	d.planRefineReady = false
	d.state("AI 변경안을 적용하지 않았습니다.")
	return nil
}

func boundedPlanHistory(history []Turn) []Turn {
	if len(history) > 6 {
		history = history[len(history)-6:]
	}
	return append([]Turn(nil), history...)
}

func planPreviewChanges(before, after []byte) ([]planPreviewChange, error) {
	decode := func(raw []byte) (any, error) {
		var value any
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.UseNumber()
		if err := decoder.Decode(&value); err != nil {
			return nil, err
		}
		return value, nil
	}
	old, err := decode(before)
	if err != nil {
		return nil, err
	}
	next, err := decode(after)
	if err != nil {
		return nil, err
	}
	levelNames := planPreviewLevelNames(old, next)
	changes := make([]planPreviewChange, 0, 12)
	omitted := 0
	add := func(path string, a, b any) {
		if len(changes) >= maxAIPlanPreviewChanges {
			omitted++
			return
		}
		group := planChangeGroup(path)
		if levelID := planPreviewLevelID(path); levelID != "" && levelNames[levelID] != "" {
			group = "레벨 · " + levelNames[levelID]
		}
		changes = append(changes, planPreviewChange{Group: group, Name: planChangeName(path), Before: planChangeBrief(path, a), After: planChangeBrief(path, b)})
	}
	var walk func(string, any, any, int)
	walk = func(path string, a, b any, depth int) {
		if reflect.DeepEqual(a, b) {
			return
		}
		if path == "" {
			add(path, a, b)
			return
		}
		if strings.HasSuffix(path, ".model") {
			add(path, a, b)
			return
		}
		if depth >= 7 {
			add(path, a, b)
			return
		}
		left, leftOK := a.(map[string]any)
		right, rightOK := b.(map[string]any)
		if leftOK || rightOK {
			if !leftOK {
				left = map[string]any{}
			}
			if !rightOK {
				right = map[string]any{}
			}
			keys := make([]string, 0, len(left)+len(right))
			seen := map[string]bool{}
			for key := range left {
				if key != "version" {
					keys = append(keys, key)
					seen[key] = true
				}
			}
			for key := range right {
				if key != "version" && !seen[key] {
					keys = append(keys, key)
				}
			}
			sort.Strings(keys)
			for _, key := range keys {
				before, after := left[key], right[key]
				field := path + "." + key
				if key == "png" && strings.Contains(path, ".images[") && !reflect.DeepEqual(before, after) {
					add(field, planImageDigest(before), planImageDigest(after))
					continue
				}
				walk(field, before, after, depth+1)
			}
			return
		}
		leftArray, leftOK := a.([]any)
		rightArray, rightOK := b.([]any)
		if leftOK || rightOK {
			if !leftOK {
				leftArray = []any{}
			}
			if !rightOK {
				rightArray = []any{}
			}
			if planHasIDs(leftArray, rightArray) {
				oldItems, newItems := map[string]any{}, map[string]any{}
				oldOrder, newOrder := []string{}, []string{}
				for _, item := range leftArray {
					entry := item.(map[string]any)
					id := entry["id"].(string)
					oldItems[id], oldOrder = item, append(oldOrder, id)
				}
				for _, item := range rightArray {
					entry := item.(map[string]any)
					id := entry["id"].(string)
					newItems[id], newOrder = item, append(newOrder, id)
				}
				for _, id := range newOrder {
					item := newItems[id]
					if old, exists := oldItems[id]; exists {
						walk(fmt.Sprintf("%s[%s]", path, id), old, item, depth+1)
					} else {
						add(fmt.Sprintf("%s[%s]", path, id), nil, item)
					}
				}
				for _, id := range oldOrder {
					if _, exists := newItems[id]; !exists {
						add(fmt.Sprintf("%s[%s]", path, id), oldItems[id], nil)
					}
				}
				oldCommon, newCommon := []string{}, []string{}
				for _, id := range oldOrder {
					if _, exists := newItems[id]; exists {
						oldCommon = append(oldCommon, id)
					}
				}
				for _, id := range newOrder {
					if _, exists := oldItems[id]; exists {
						newCommon = append(newCommon, id)
					}
				}
				if !reflect.DeepEqual(oldCommon, newCommon) {
					add(path+".order", oldCommon, newCommon)
				}
				return
			}
			if len(leftArray) != len(rightArray) {
				add(path+".count", len(leftArray), len(rightArray))
			}
			for i := 0; i < min(len(leftArray), len(rightArray)); i++ {
				walk(fmt.Sprintf("%s[%d]", path, i), leftArray[i], rightArray[i], depth+1)
			}
			return
		}
		add(path, a, b)
	}
	walk("project", old, next, 0)
	if omitted > 0 {
		changes = append(changes, planPreviewChange{Group: "기타", Name: "나머지 변경", After: fmt.Sprintf("%d개 변경은 이 미리보기에서 접었습니다.", omitted)})
	}
	return changes, nil
}

func planPreviewLevelNames(values ...any) map[string]string {
	result := make(map[string]string)
	for _, value := range values {
		root, ok := value.(map[string]any)
		if !ok {
			continue
		}
		levels, _ := root["levels"].([]any)
		for _, item := range levels {
			level, ok := item.(map[string]any)
			if !ok {
				continue
			}
			id, _ := level["id"].(string)
			scene, _ := level["scene"].(map[string]any)
			name, _ := scene["name"].(string)
			if id != "" && name != "" {
				result[id] = name
			}
		}
	}
	return result
}

func planPreviewLevelID(path string) string {
	const prefix = "project.levels["
	if !strings.HasPrefix(path, prefix) {
		return ""
	}
	end := strings.IndexByte(path[len(prefix):], ']')
	if end <= 0 {
		return ""
	}
	return path[len(prefix) : len(prefix)+end]
}

func planHasIDs(a, b []any) bool {
	for _, items := range [][]any{a, b} {
		for _, item := range items {
			entry, ok := item.(map[string]any)
			if !ok {
				return false
			}
			if _, ok := entry["id"].(string); !ok {
				return false
			}
		}
	}
	return len(a)+len(b) > 0
}

func planChangeGroup(path string) string {
	switch {
	case strings.HasPrefix(path, "project.levels"):
		return "레벨"
	case strings.Contains(path, ".projectFunctions"):
		return "공용 함수"
	case strings.Contains(path, ".assets"):
		return "에셋"
	case strings.Contains(path, ".prefabs") || strings.Contains(path, ".prefabInstances"):
		return "프리팹"
	case strings.Contains(path, ".ui"):
		return "게임 UI"
	case strings.Contains(path, ".componentTypes"):
		return "컴포넌트"
	default:
		return "프로젝트"
	}
}

func planChangeName(path string) string {
	labels := map[string]string{
		"project": "프로젝트", "levels": "레벨", "scene": "장면", "objects": "오브젝트", "assets": "에셋", "images": "이미지",
		"projectFunctions": "공용 함수", "prefabs": "프리팹", "prefabInstances": "프리팹 인스턴스", "ui": "게임 UI",
		"screens": "화면", "nodes": "요소", "logic": "행동", "variables": "변수", "rules": "규칙",
		"functions": "함수", "signals": "신호", "actions": "동작", "name": "이름", "type": "종류", "theme": "테마",
		"goal": "목표", "speed": "이동 속도", "mode": "모드", "seconds": "제한 시간", "physics": "물리",
		"gravity": "중력", "x": "X", "y": "Y", "z": "Z", "scale": "크기", "components": "구성",
		"body": "강체", "portal": "포탈 연결", "role": "역할", "order": "순서", "count": "개수", "png": "PNG 이미지", "model": "모델",
		"startLevelId": "시작 레벨", "activeLevelId": "현재 레벨", "parentId": "부모", "color": "색상",
	}
	parts := strings.Split(path, ".")
	if len(parts) > 1 && parts[0] == "project" {
		parts = parts[1:]
	}
	for i, part := range parts {
		if open := strings.IndexByte(part, '['); open >= 0 && strings.HasSuffix(part, "]") {
			field, id := part[:open], part[open+1:len(part)-1]
			if title := labels[field]; title != "" {
				parts[i] = fmt.Sprintf("%s (%s)", title, id)
			}
		} else if title := labels[part]; title != "" {
			parts[i] = title
		}
	}
	return strings.Join(parts, " · ")
}

func planChangeBrief(path string, value any) string {
	if value == nil {
		return "없음"
	}
	if strings.HasSuffix(path, ".model") {
		if model, ok := value.(map[string]any); ok {
			vertices, _ := model["vertices"].([]any)
			indices, _ := model["indices"].([]any)
			name, _ := model["name"].(string)
			return truncatePlanPreview(fmt.Sprintf("%s · 정점 %d개 · 면 %d개", name, len(vertices)/3, len(indices)/3), 160)
		}
	}
	if strings.HasSuffix(path, ".png") {
		return planImageDigest(value)
	}
	if text, ok := value.(string); ok {
		return truncatePlanPreview(text, 160)
	}
	if entries, ok := value.(map[string]any); ok {
		if name, ok := entries["name"].(string); ok {
			if kind, ok := entries["type"].(string); ok {
				position := ""
				if x, xOK := entries["x"].(json.Number); xOK {
					if y, yOK := entries["y"].(json.Number); yOK {
						if z, zOK := entries["z"].(json.Number); zOK {
							position = fmt.Sprintf(" · 위치 %s, %s, %s", x, y, z)
						}
					}
				}
				return truncatePlanPreview(fmt.Sprintf("%s · %s%s", kind, name, position), 160)
			}
			return truncatePlanPreview(name, 160)
		}
		if model, ok := entries["model"].(map[string]any); ok {
			return planChangeBrief(path+".model", model)
		}
	}
	if items, ok := value.([]any); ok {
		return fmt.Sprintf("%d개 항목", len(items))
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return "변경됨"
	}
	return truncatePlanPreview(string(encoded), 160)
}

func planImageDigest(value any) string {
	data, ok := value.(string)
	if !ok {
		return planChangeBrief("", value)
	}
	digest := sha256.Sum256([]byte(data))
	return fmt.Sprintf("이미지 데이터 · %d자 · sha256 %s", len([]rune(data)), hex.EncodeToString(digest[:6]))
}

func truncatePlanPreview(value string, length int) string {
	runes := []rune(value)
	if len(runes) <= length {
		return value
	}
	return string(runes[:length-1]) + "…"
}
