package studioapp

import (
	"encoding/json"
	"fmt"
	"slices"
)

// IDs and result types are persisted; labels and descriptions are shared by
// native editors and AI. This is a closed API, never an arbitrary JSON path.
type actorProperty struct {
	ID, Label, Type, Unit, Requires, Description string
}

var actorRequirements = []string{"body", "render", "collider", "trigger", "controller", "tween"}

var actorProperties = func() []actorProperty {
	result := []actorProperty{}
	add := func(id, label, typ, unit, required, description string) {
		result = append(result, actorProperty{id, label, typ, unit, required, description})
	}
	axes := func(id, label, unit, required, description string) {
		for _, axis := range []string{"x", "y", "z"} {
			add(id+"."+axis, label+" "+axis+" ("+unit+")", "number", unit, required, description)
		}
	}
	for _, space := range []struct{ id, label string }{{"local", "로컬"}, {"world", "월드"}} {
		axes("transform."+space.id+".position", "현재 "+space.label+" 위치", "m", "", "최종 실행 행렬의 위치. 로컬은 현재 부모 기준입니다.")
		axes("transform."+space.id+".rotation", "현재 "+space.label+" 회전", "도", "", "행렬의 표시 방향을 XYZ Euler로 읽습니다. 기울어짐이 있으면 원래 입력 각도와 다를 수 있습니다.")
		axes("transform."+space.id+".scale", "현재 "+space.label+" 축 길이", "배", "", "균일 크기·축별 배율과 기울어짐을 포함한 행렬 축 길이입니다.")
	}
	add("actor.name", "액터 이름", "string", "", "", "현재 레벨의 대상 이름입니다.")
	add("actor.type", "액터 타입", "string", "", "", "현재 레벨의 저장된 액터 타입입니다.")
	add("visible", "현재 표시 여부", "boolean", "", "", "실제 메시 존재와 행동·수집 숨김을 반영합니다. 부모 숨김은 전파하지 않습니다.")
	labels := []string{"물리 본체", "표시 컴포넌트", "충돌체 컴포넌트", "감지 영역 컴포넌트", "플레이어 조작 컴포넌트"}
	for i, name := range actorRequirements[:5] {
		add("has."+name, labels[i]+" 존재", "boolean", "", "", "body는 실제 물리 본체, 나머지는 명시적 컴포넌트 존재 여부입니다. 분기에서 인자 조건을 자동 변환하지 않습니다.")
	}
	axes("physics.velocity", "현재 본체 월드 속도", "m/s", "body", "물리 본체 중심의 월드 속도이며 액터 원점이나 부모 대비 상대 속도가 아닙니다.")
	add("physics.speed", "현재 본체 속력", "number", "m/s", "body", "물리 본체 중심의 월드 선형 속도 크기입니다.")
	axes("physics.angularVelocity", "현재 본체 월드 각속도", "도/s", "body", "물리 본체의 월드 각속도입니다.")
	add("physics.mass", "현재 본체 질량", "number", "kg", "body", "실제 물리 본체 질량이며 정적 본체는 0입니다.")
	add("physics.friction", "현재 본체 마찰", "number", "", "body", "실제 물리 본체 재질의 마찰입니다.")
	add("physics.bounce", "현재 본체 반발", "number", "", "body", "실제 물리 본체 재질의 반발입니다.")
	add("collision.enabled", "현재 충돌 활성", "boolean", "", "body", "물리 본체의 현재 충돌 마스크가 0이 아닌지 읽습니다.")
	add("navigation.status", "현재 경로 이동 상태", "string", "", "body", "행동 형식 18의 경로 이동 상태입니다. 경로를 시작하지 않았으면 idle, 이동 중이면 moving, 도착하면 arrived, 진행할 수 없는 경로면 blocked입니다.")
	add("controller.speed", "조작 이동 속도 설정", "number", "m/s", "controller", "controller의 제작 설정이며 현재 실제 속도와 다릅니다.")
	add("controller.jump", "조작 점프 속도 설정", "number", "m/s", "controller", "controller의 제작 설정입니다.")
	add("collider.kind", "충돌체 동작 설정", "string", "", "collider", "제작 설정의 static, dynamic 또는 kinematic입니다.")
	add("collider.shape", "충돌체 모양 설정", "string", "", "collider", "제작 설정의 충돌 모양입니다.")
	add("collider.mass", "충돌체 질량 설정", "number", "kg", "collider", "제작 설정의 질량입니다. 정적 본체의 실제 질량 0과 구별합니다.")
	add("collider.friction", "충돌체 마찰 설정", "number", "", "collider", "제작 설정의 마찰입니다.")
	add("collider.bounce", "충돌체 반발 설정", "number", "", "collider", "제작 설정의 반발입니다.")
	for _, name := range []string{"collider", "trigger"} {
		label := "충돌체"
		if name == "trigger" {
			label = "감지 영역"
			add("trigger.shape", "감지 모양 설정", "string", "", "trigger", "제작 설정의 감지 모양입니다.")
		}
		axes(name+".size", label+" 로컬 크기 설정", "m", name, "컴포넌트 제작 설정의 로컬 전체 크기입니다.")
		axes(name+".offset", label+" 로컬 중심 설정", "m", name, "컴포넌트 제작 설정의 로컬 중심 오프셋입니다.")
	}
	add("render.shape", "표시 모양 설정", "string", "", "render", "render 컴포넌트의 제작 설정입니다.")
	return result
}()

func propertyCatalog() []fields {
	result := make([]fields, 0, len(actorProperties))
	for _, p := range actorProperties {
		entry := fields{"id": p.ID, "label": p.Label, "type": p.Type, "unit": p.Unit, "requires": p.Requires, "description": p.Description}
		if minimum := actorPropertyMinimumVersions[p.ID]; minimum > 0 {
			entry["minimumVersion"] = minimum
		}
		result = append(result, entry)
	}
	return result
}

var actorPropertyMinimumVersions = map[string]int{"navigation.status": 18}

func actorRequirementsCatalog() []fields {
	return []fields{
		{"id": "body", "label": "물리 본체", "description": "현재 물리 상태를 읽을 수 있습니다. 기존 충돌 전환 조건과는 구별합니다."},
		{"id": "render", "label": "표시 컴포넌트", "description": "명시적 render 설정이 필요합니다."},
		{"id": "collider", "label": "충돌체 컴포넌트", "description": "명시적 collider 설정이 필요하며 본체와 충돌 전환도 보장합니다."},
		{"id": "trigger", "label": "감지 영역 컴포넌트", "description": "명시적 trigger 설정이 필요합니다."},
		{"id": "controller", "label": "플레이어 조작 컴포넌트", "description": "명시적 controller 설정이 필요하며 본체와 충돌 전환도 보장합니다."},
		{"id": "tween", "label": "변환 보간 가능", "description": "조작·동적 본체가 없는 tree/rock/lamp/platform/gate/entity입니다. kinematic 본체는 authored 변환을 따라갑니다. 물리 본체나 표시 컴포넌트를 보장하지 않습니다."},
	}
}

func objectActorType(o Object) expressionType {
	requirements := map[string]bool{}
	requirements["tween"] = o.tweenable()
	if profile, ok := actorProfileFor(o.Type); ok && profile.HasBody {
		requirements["body"] = true
	}
	if c := o.Components; c != nil {
		requirements["render"], requirements["collider"] = c.Render != nil, c.Collider != nil
		requirements["trigger"], requirements["controller"] = c.Trigger != nil, c.Controller != nil
		requirements["body"] = requirements["body"] || c.Collider != nil || c.Controller != nil
	}
	return expressionType{Kind: "actor", ActorID: o.ID, Collision: o.collidable(), Capabilities: requirements}
}

func parameterActorType(p LogicParameter) expressionType {
	requirements := map[string]bool{}
	for _, name := range p.Requires {
		requirements[name] = true
	}
	collision := p.Type == "actor" && (p.RequiresCollision != nil && *p.RequiresCollision || requirements["collider"] || requirements["controller"])
	requirements["body"] = requirements["body"] || collision
	return expressionType{Kind: p.Type, TypeSchema: p.TypeSchema, Collision: collision, Capabilities: requirements}
}

func (p LogicParameter) validateRequirements(version int) error {
	if p.Requires == nil {
		return nil
	}
	max := 5
	if version >= 6 {
		max = 6
	}
	if version < 5 || p.Type != "actor" || len(p.Requires) < 1 || len(p.Requires) > max {
		return fmt.Errorf("필요한 기능 목록에는 행동 5 이상의 액터 인자와 1~%d개 기능이 필요합니다.", max)
	}
	seen := map[string]bool{}
	for _, name := range p.Requires {
		if !slices.Contains(actorRequirements[:max], name) || seen[name] {
			return fmt.Errorf("알 수 없거나 중복된 액터 기능 %q입니다.", name)
		}
		seen[name] = true
	}
	return nil
}

// This scanner only chooses the outer project version. The normal validators
// still reject unknown fields, malformed ASTs, and new nodes in old level logic.
func functionsUseProperties(functions []LogicFunction) bool {
	var valueUsesProperty func(any) bool
	valueUsesProperty = func(value any) bool {
		switch v := value.(type) {
		case map[string]any:
			if v["kind"] == "property" {
				return true
			}
			for _, child := range v {
				if valueUsesProperty(child) {
					return true
				}
			}
		case []any:
			for _, child := range v {
				if valueUsesProperty(child) {
					return true
				}
			}
		}
		return false
	}
	for _, f := range functions {
		for _, p := range f.Parameters {
			if p.Requires != nil {
				return true
			}
		}
		var actions any
		raw, err := json.Marshal(f.Actions)
		if err == nil && json.Unmarshal(raw, &actions) == nil && valueUsesProperty(actions) {
			return true
		}
	}
	return false
}
