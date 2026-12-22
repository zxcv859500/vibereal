package studioapp

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
	"unicode/utf8"
)

// Behavior is declarative data. It never carries executable source or host APIs.
type Components struct {
	Render     *RenderComponent           `json:"render,omitempty"`
	Collider   *ColliderComponent         `json:"collider,omitempty"`
	Trigger    *TriggerComponent          `json:"trigger,omitempty"`
	Controller *ControllerComponent       `json:"controller,omitempty"`
	Gameplay   *GameplayComponent         `json:"gameplay,omitempty"`
	Light      *LightComponent            `json:"light,omitempty"`
	Animation  *AnimationComponent        `json:"animation,omitempty"`
	Hinge      *HingeComponent            `json:"hinge,omitempty"`
	Custom     map[string]json.RawMessage `json:"custom,omitempty"`
}
type RenderComponent struct {
	Shape string `json:"shape"`
}
type ColliderComponent struct {
	Kind           string                  `json:"kind"`
	Shape          string                  `json:"shape"`
	Mass           float64                 `json:"mass"`
	Friction       float64                 `json:"friction"`
	Bounce         float64                 `json:"bounce"`
	Size           Vector3                 `json:"size"`
	Offset         Vector3                 `json:"offset"`
	Parts          []ColliderPartComponent `json:"parts,omitempty"`
	CollisionGroup *float64                `json:"collisionGroup,omitempty"`
	CollisionMask  *float64                `json:"collisionMask,omitempty"`
}

// ColliderPartComponent adds one primitive shape at a collider-local pose.
// Material and filter properties are shared with the owning collider body.
type ColliderPartComponent struct {
	Shape    string  `json:"shape"`
	Size     Vector3 `json:"size"`
	Offset   Vector3 `json:"offset"`
	Rotation Vector3 `json:"rotation,omitempty"`
}
type TriggerComponent struct {
	Shape  string  `json:"shape"`
	Size   Vector3 `json:"size"`
	Offset Vector3 `json:"offset"`
}
type ControllerComponent struct {
	Speed float64 `json:"speed"`
	Jump  float64 `json:"jump"`
}

// GameplayComponent assigns one built-in gameplay role to a generic entity.
// It adds no executable behavior; the runtime routes the role through the
// same bounded collectible, hazard, or exit path used by legacy actors.
type GameplayComponent struct {
	Role string `json:"role"`
}

// LightComponent describes one bounded authored light source. Direction is
// the entity's local -Y axis; shadows are opt-in and the scene validator caps
// shadow-casting lights to keep browser rendering cost predictable.
type LightComponent struct {
	Kind             string  `json:"kind"`
	Color            string  `json:"color"`
	Intensity        float64 `json:"intensity"`
	Distance         float64 `json:"distance"`
	Angle            float64 `json:"angle"`
	Penumbra         float64 `json:"penumbra"`
	Decay            float64 `json:"decay"`
	CastShadow       bool    `json:"castShadow"`
	ShadowResolution int     `json:"shadowResolution"`
}

// AnimationComponent selects clips for the browser skeletal preview/player.
// Input-driven locomotion is authoritative in the simulation snapshot; the
// renderer only crossfades between the authored clips.
type AnimationComponent struct {
	IdleClip       string                 `json:"idleClip"`
	MoveClip       string                 `json:"moveClip"`
	AttackClip     string                 `json:"attackClip"`
	FadeSeconds    float64                `json:"fadeSeconds"`
	Events         []AnimationEventMarker `json:"events,omitempty"`
	UpperBodyRoot  string                 `json:"upperBodyRoot,omitempty"`
	RootMotionNode string                 `json:"rootMotionNode,omitempty"`
}

// AnimationEventMarker emits one no-payload gameplay signal when the attack
// clip crosses the authored time in seconds.
type AnimationEventMarker struct {
	Time   float64 `json:"time"`
	Signal string  `json:"signal"`
}

// HingeComponent connects the owning rigid body to another actor around a
// shared axis. Anchors and axes are authored in their respective actor-local
// spaces and converted to body-local coordinates by the runtime.
type HingeComponent struct {
	ConnectedTo      string  `json:"connectedTo"`
	Anchor           Vector3 `json:"anchor"`
	ConnectedAnchor  Vector3 `json:"connectedAnchor"`
	Axis             Vector3 `json:"axis"`
	ConnectedAxis    Vector3 `json:"connectedAxis"`
	LowerLimit       float64 `json:"lowerLimit"`
	UpperLimit       float64 `json:"upperLimit"`
	MaxForce         float64 `json:"maxForce"`
	CollideConnected bool    `json:"collideConnected"`
}

func (v *AnimationEventMarker) UnmarshalJSON(data []byte) error {
	type wire AnimationEventMarker
	return decodeRequired(data, (*wire)(v), "time", "signal")
}

func (v *AnimationComponent) UnmarshalJSON(data []byte) error {
	if err := rejectNullFields(data, "events", "upperBodyRoot", "rootMotionNode"); err != nil {
		return err
	}
	type wire AnimationComponent
	return decodeRequired(data, (*wire)(v), "idleClip", "moveClip", "attackClip", "fadeSeconds")
}

func capsuleDimensions(shape string, size Vector3) bool {
	return shape != "capsule" || math.Abs(size[0]-size[2]) <= 1e-6 && size[1]+1e-6 >= size[0]
}

func colliderDimensions(shape string, size Vector3) bool {
	return capsuleDimensions(shape, size) && (shape != "cylinder" || math.Abs(size[0]-size[2]) <= 1e-6)
}

type GameplayLogic struct {
	Version       int                 `json:"version"`
	Variables     []LogicVariable     `json:"variables"`
	Signals       []LogicSignal       `json:"signals,omitempty"`
	Functions     []LogicFunction     `json:"functions,omitempty"`
	StateMachines []LogicStateMachine `json:"stateMachines,omitempty"`
	Rules         []LogicRule         `json:"rules"`
}
type LogicSignal struct {
	Name string `json:"name"`
	Type string `json:"type"`
}
type LogicVariable struct {
	ID         string               `json:"id"`
	Name       string               `json:"name"`
	Scope      string               `json:"scope"`
	Type       string               `json:"type"`
	TypeSchema *LogicTypeDescriptor `json:"typeSchema,omitempty"`
	Initial    json.RawMessage      `json:"initial"`
	Owner      string               `json:"owner,omitempty"`
	Options    []string             `json:"options,omitempty"`
}
type LogicRule struct {
	ID         string           `json:"id"`
	Name       string           `json:"name"`
	Event      LogicEvent       `json:"event"`
	Conditions []LogicCondition `json:"conditions"`
	Actions    []LogicAction    `json:"actions"`
	Once       bool             `json:"once"`
}
type LogicEvent struct {
	Type     string  `json:"type"`
	Source   string  `json:"source,omitempty"`
	Seconds  float64 `json:"seconds,omitempty"`
	Variable string  `json:"variable,omitempty"`
	Name     string  `json:"name,omitempty"`
}
type LogicCondition struct {
	Variable string          `json:"variable"`
	Op       string          `json:"op"`
	Value    json.RawMessage `json:"value"`
}
type LogicAction struct {
	Type          string          `json:"type"`
	AudioAssetID  string          `json:"audioAssetId,omitempty"`
	Loop          bool            `json:"loop,omitempty"`
	Bus           string          `json:"bus,omitempty"`
	PrefabID      string          `json:"prefabId,omitempty"`
	Bindings      *SpawnBindings  `json:"bindings,omitempty"`
	Parent        json.RawMessage `json:"parent,omitempty"`
	Active        json.RawMessage `json:"active,omitempty"`
	Transform     *SpawnTransform `json:"transform,omitempty"`
	Variable      string          `json:"variable,omitempty"`
	Value         json.RawMessage `json:"value,omitempty"`
	Target        json.RawMessage `json:"target,omitempty"`
	Enabled       json.RawMessage `json:"enabled,omitempty"`
	Seconds       json.RawMessage `json:"seconds,omitempty"`
	Easing        string          `json:"easing,omitempty"`
	Name          string          `json:"name,omitempty"`
	Payload       json.RawMessage `json:"payload,omitempty"`
	Text          json.RawMessage `json:"text,omitempty"`
	LevelID       string          `json:"levelId,omitempty"`
	ActorID       string          `json:"actorId,omitempty"`
	Function      string          `json:"function,omitempty"`
	Scope         string          `json:"scope,omitempty"`
	Arguments     []LogicArgument `json:"arguments,omitempty"`
	Result        string          `json:"result,omitempty"`
	Condition     json.RawMessage `json:"condition,omitempty"`
	Then          []LogicAction   `json:"then,omitempty"`
	Else          []LogicAction   `json:"else,omitempty"`
	ItemVariable  string          `json:"itemVariable,omitempty"`
	KeyVariable   string          `json:"keyVariable,omitempty"`
	IndexVariable string          `json:"indexVariable,omitempty"`
	Actions       []LogicAction   `json:"actions,omitempty"`
}

func (v *Components) UnmarshalJSON(b []byte) error {
	type wire Components
	if e := rejectNullFields(b, "render", "collider", "trigger", "controller", "gameplay", "light", "animation", "hinge", "custom"); e != nil {
		return e
	}
	props, err := objectFields(b)
	if err != nil {
		return err
	}
	if raw, present := props["custom"]; present {
		if _, err := objectFields(raw); err != nil {
			return fmt.Errorf("사용자 컴포넌트 값은 객체여야 합니다: %w", err)
		}
	}
	return decodeRequired(b, (*wire)(v))
}
func (v *RenderComponent) UnmarshalJSON(b []byte) error {
	type wire RenderComponent
	return decodeRequired(b, (*wire)(v), "shape")
}
func (v *ColliderComponent) UnmarshalJSON(b []byte) error {
	type wire ColliderComponent
	if e := rejectNullFields(b, "parts"); e != nil {
		return e
	}
	return decodeRequired(b, (*wire)(v), "kind", "shape", "mass", "friction", "bounce", "size", "offset")
}
func (v *ColliderPartComponent) UnmarshalJSON(b []byte) error {
	type wire ColliderPartComponent
	if e := rejectNullFields(b, "rotation"); e != nil {
		return e
	}
	return decodeRequired(b, (*wire)(v), "shape", "size", "offset")
}
func (v *TriggerComponent) UnmarshalJSON(b []byte) error {
	type wire TriggerComponent
	return decodeRequired(b, (*wire)(v), "shape", "size", "offset")
}
func (v *ControllerComponent) UnmarshalJSON(b []byte) error {
	type wire ControllerComponent
	return decodeRequired(b, (*wire)(v), "speed", "jump")
}
func (v *GameplayComponent) UnmarshalJSON(b []byte) error {
	type wire GameplayComponent
	return decodeRequired(b, (*wire)(v), "role")
}
func (v *LightComponent) UnmarshalJSON(b []byte) error {
	type wire LightComponent
	return decodeRequired(b, (*wire)(v), "kind", "color", "intensity", "distance", "angle", "penumbra", "decay", "castShadow", "shadowResolution")
}

func cloneComponents(components *Components) *Components {
	if components == nil {
		return nil
	}
	clone := *components
	if components.Render != nil {
		value := *components.Render
		clone.Render = &value
	}
	if components.Collider != nil {
		value := *components.Collider
		value.Parts = slices.Clone(value.Parts)
		clone.Collider = &value
	}
	if components.Trigger != nil {
		value := *components.Trigger
		clone.Trigger = &value
	}
	if components.Controller != nil {
		value := *components.Controller
		clone.Controller = &value
	}
	if components.Gameplay != nil {
		value := *components.Gameplay
		clone.Gameplay = &value
	}
	if components.Light != nil {
		value := *components.Light
		clone.Light = &value
	}
	if components.Animation != nil {
		value := *components.Animation
		clone.Animation = &value
	}
	if components.Hinge != nil {
		value := *components.Hinge
		clone.Hinge = &value
	}
	if components.Custom != nil {
		clone.Custom = make(map[string]json.RawMessage, len(components.Custom))
		for id, value := range components.Custom {
			clone.Custom[id] = append(json.RawMessage(nil), value...)
		}
	}
	return &clone
}
func (v *GameplayLogic) UnmarshalJSON(b []byte) error {
	type wire GameplayLogic
	var next wire
	if err := decodeRequired(b, &next, "version", "variables", "rules"); err != nil {
		return err
	}
	props, err := objectFields(b)
	if err != nil {
		return err
	}
	_, signalsPresent := props["signals"]
	if next.Version >= 2 && (!signalsPresent || next.Signals == nil) {
		return errors.New("행동 형식 2 이상에는 signals 배열이 필요합니다.")
	}
	if next.Version < 2 && signalsPresent {
		return errors.New("신호 타입 선언에는 행동 형식 2가 필요합니다.")
	}
	_, functionsPresent := props["functions"]
	if next.Version >= 3 && (!functionsPresent || next.Functions == nil) {
		return errors.New("행동 형식 3 이상에는 functions 배열이 필요합니다.")
	}
	if next.Version < 3 && functionsPresent {
		return errors.New("함수에는 행동 형식 3이 필요합니다.")
	}
	_, stateMachinesPresent := props["stateMachines"]
	if next.Version >= 9 && (!stateMachinesPresent || next.StateMachines == nil) {
		return errors.New("행동 형식 9 이상에는 stateMachines 배열이 필요합니다.")
	}
	if next.Version < 9 && stateMachinesPresent {
		return errors.New("상태 머신에는 행동 형식 9가 필요합니다.")
	}
	*v = GameplayLogic(next)
	return nil
}
func (v GameplayLogic) MarshalJSON() ([]byte, error) {
	type wire GameplayLogic
	if v.Version >= 9 {
		if v.Signals == nil || v.Functions == nil || v.StateMachines == nil {
			return nil, errors.New("행동 형식 9에는 signals·functions·stateMachines 배열이 필요합니다.")
		}
		return json.Marshal(struct {
			wire
			Signals       []LogicSignal       `json:"signals"`
			Functions     []LogicFunction     `json:"functions"`
			StateMachines []LogicStateMachine `json:"stateMachines"`
		}{wire(v), v.Signals, v.Functions, v.StateMachines})
	}
	if v.StateMachines != nil {
		return nil, errors.New("상태 머신에는 행동 형식 9가 필요합니다.")
	}
	if v.Version >= 3 {
		return json.Marshal(struct {
			wire
			Signals   []LogicSignal   `json:"signals"`
			Functions []LogicFunction `json:"functions"`
		}{wire(v), v.Signals, v.Functions})
	}
	if v.Functions != nil {
		return nil, errors.New("함수에는 행동 형식 3이 필요합니다.")
	}
	if v.Version == 2 {
		// Empty declarations are required in version 2, absent in version 1.
		return json.Marshal(struct {
			wire
			Signals []LogicSignal `json:"signals"`
		}{wire(v), v.Signals})
	}
	if v.Signals != nil {
		return nil, errors.New("신호 타입 선언에는 행동 형식 2가 필요합니다.")
	}
	return json.Marshal(wire(v))
}
func (v *LogicSignal) UnmarshalJSON(b []byte) error {
	type wire LogicSignal
	return decodeRequired(b, (*wire)(v), "name", "type")
}
func (v *LogicVariable) UnmarshalJSON(b []byte) error {
	type wire LogicVariable
	if e := rejectNullFields(b, "typeSchema", "owner", "options"); e != nil {
		return e
	}
	if err := decodeNullableRequired(b, (*wire)(v), "initial", "id", "name", "scope", "type", "initial"); err != nil {
		return err
	}
	fields, err := objectFields(b)
	if err != nil {
		return err
	}
	if _, present := fields["owner"]; present && v.Scope != "entity" {
		return errors.New("owner는 엔티티 변수에서만 지정합니다.")
	}
	return nil
}
func (v *LogicRule) UnmarshalJSON(b []byte) error {
	type wire LogicRule
	return decodeRequired(b, (*wire)(v), "id", "name", "event", "conditions", "actions", "once")
}
func (v *LogicCondition) UnmarshalJSON(b []byte) error {
	type wire LogicCondition
	return decodeNullableRequired(b, (*wire)(v), "value", "variable", "op", "value")
}

var eventFields = map[string]string{"start": "", "update": "", "enter": "source", "exit": "source", "interact": "source", "contactBegin": "source", "contactEnd": "source", "timer": "seconds", "change": "variable", "signal": "name"}
var actionFields = map[string]string{"set": "variable value", "add": "variable value", "toggle": "variable", "visible": "target enabled", "collision": "target enabled", "move": "target value", "rotate": "target value", "impulse": "target value", "applyForce": "target value", "setVelocity": "target value", "setAngularVelocity": "target value", "navigate": "target value", "respawn": "target", "setRespawnPoint": "target", "emit": "name payload?", "message": "text", "win": "text", "lose": "text", "portal": "levelId actorId?", "call": "function arguments result? scope?", "if": "condition then else", "forEach": "variable itemVariable indexVariable keyVariable? actions", "return": "value?", "wait": "seconds", "startTask": "name target function arguments scope?", "cancelTask": "name target", "tweenMove": "target value seconds easing", "tweenRotate": "target value seconds easing", "playAudio": "audioAssetId loop? bus?", "stopAudio": ""}

func init() {
	actionFields["spawn"] = "prefabId bindings parent? active? transform? result?"
	actionFields["destroy"] = "target"
	actionFields["active"] = "target enabled"
}

// Unions reject fields belonging to a different action instead of silently losing them.
func decodeBehaviorUnion(b []byte, dst any, variants map[string]string) error {
	fields, e := objectFields(b)
	if e != nil {
		return e
	}
	var kind string
	if json.Unmarshal(fields["type"], &kind) != nil {
		return errors.New("행동·이벤트 종류가 필요합니다.")
	}
	shape, ok := variants[kind]
	if !ok {
		return fmt.Errorf("지원하지 않는 행동·이벤트 %q입니다.", kind)
	}
	allowed := map[string]bool{"type": true}
	required := []string{"type"}
	for _, key := range strings.Fields(shape) {
		optional := strings.HasSuffix(key, "?")
		key = strings.TrimSuffix(key, "?")
		allowed[key] = true
		if !optional {
			required = append(required, key)
		}
	}
	nullable := ""
	if kind == "set" || kind == "return" {
		nullable = "value"
	}
	if kind == "destroy" {
		nullable = "target"
	}
	if kind == "spawn" {
		nullable = "parent"
	}
	for key, value := range fields {
		if !allowed[key] {
			return fmt.Errorf("%s에서 지원하지 않는 속성 %q입니다.", kind, key)
		}
		if string(value) == "null" && key != nullable {
			return fmt.Errorf("%s는 null일 수 없습니다.", key)
		}
	}
	return decodeNullableRequired(b, dst, nullable, required...)
}
func (v *LogicEvent) UnmarshalJSON(b []byte) error {
	type wire LogicEvent
	return decodeBehaviorUnion(b, (*wire)(v), eventFields)
}
func (v *LogicAction) UnmarshalJSON(b []byte) error {
	type wire LogicAction
	if err := checkActionWireBudget(b); err != nil {
		return err
	}
	if err := decodeBehaviorUnion(b, (*wire)(v), actionFields); err != nil {
		return err
	}
	fields, err := objectFields(b)
	if err != nil {
		return err
	}
	if _, present := fields["scope"]; present && v.Scope != "project" {
		return errors.New("공용 함수 호출의 scope는 project입니다. 레벨 호출은 생략하세요.")
	}
	if _, present := fields["result"]; present && v.Result == "" {
		return errors.New("반환값을 버리려면 result를 생략하세요.")
	}
	if _, present := fields["actorId"]; present && v.ActorID == "" {
		return errors.New("시작점으로 이동하려면 actorId를 생략하세요.")
	}
	return nil
}

func vectorRange(v Vector3, min, max float64) bool {
	for _, n := range v {
		if !within(n, min, max) {
			return false
		}
	}
	return true
}
func (o Object) hasRole(role string) bool {
	return actorHasRole(o.Type, role) || o.Components != nil && o.Components.Gameplay != nil && o.Components.Gameplay.Role == role
}
func (o Object) controlled() bool {
	return o.hasRole("controller") || o.Components != nil && o.Components.Controller != nil
}
func (o Object) collidable() bool {
	return o.controlled() || o.Body != nil || o.Components != nil && o.Components.Collider != nil
}
func (o Object) validateComponents(definitions []ComponentTypeDefinition, projectVersion ...int) error {
	c := o.Components
	if c == nil {
		if o.Type == "entity" {
			return errors.New("일반 엔티티에는 components 객체가 필요합니다.")
		}
		return nil
	}
	if o.Type != "entity" || o.Body != nil {
		return errors.New("컴포넌트는 일반 엔티티에서 사용하며 기존 body와 혼용하지 않습니다.")
	}
	version := 0
	if len(projectVersion) > 0 {
		version = projectVersion[0]
	}
	if c.Gameplay != nil {
		if version < gameComponentTypesVersion {
			return errors.New("게임 역할 컴포넌트에는 프로젝트 형식 17이 필요합니다.")
		}
		if !slices.Contains([]string{"collectible", "hazard", "exit"}, c.Gameplay.Role) {
			return errors.New("게임 역할은 collectible, hazard, exit 중 하나여야 합니다.")
		}
	}
	if c.Light != nil {
		light := c.Light
		if version < gameProjectAuthoredLightsVersion {
			return errors.New("광원 컴포넌트에는 프로젝트 형식 28이 필요합니다.")
		}
		if !slices.Contains([]string{"directional", "point", "spot"}, light.Kind) || !colorPattern.MatchString(light.Color) ||
			!within(light.Intensity, 0, 50) || !within(light.Distance, 0, 100) || !within(light.Angle, .01, 1.55) ||
			!within(light.Penumbra, 0, 1) || !within(light.Decay, 0, 2) || !slices.Contains([]int{256, 512, 1024, 2048}, light.ShadowResolution) {
			return errors.New("광원의 종류·색·밝기·범위·원뿔·그림자 설정을 확인하세요.")
		}
	}
	if c.Hinge != nil {
		hinge := c.Hinge
		if version < gameProjectHingeVersion {
			return errors.New("경첩 관절에는 프로젝트 형식 37이 필요합니다.")
		}
		axisUnit := func(axis Vector3) bool {
			length := math.Sqrt(axis[0]*axis[0] + axis[1]*axis[1] + axis[2]*axis[2])
			return within(length, .999, 1.001)
		}
		connectedToValid := idPattern.MatchString(hinge.ConnectedTo)
		if strings.HasPrefix(hinge.ConnectedTo, "binding:") {
			connectedToValid = idPattern.MatchString(strings.TrimPrefix(hinge.ConnectedTo, "binding:"))
		}
		if c.Collider == nil || c.Controller != nil || !connectedToValid || hinge.ConnectedTo == o.ID ||
			!vectorRange(hinge.Anchor, -20, 20) || !vectorRange(hinge.ConnectedAnchor, -20, 20) ||
			!axisUnit(hinge.Axis) || !axisUnit(hinge.ConnectedAxis) ||
			!within(hinge.LowerLimit, -180, 180) || !within(hinge.UpperLimit, -180, 180) || hinge.LowerLimit > hinge.UpperLimit ||
			!within(hinge.MaxForce, 1, 1e6) {
			return errors.New("경첩은 충돌체가 있는 비조작 액터, 다른 액터 ID, 단위 회전축, -180~180도 한계와 1~1,000,000 힘이 필요합니다.")
		}
	}
	if c.Animation != nil {
		a := c.Animation
		if version < gameProjectAnimationControllerVersion {
			return errors.New("애니메이션 상태 컨트롤러에는 프로젝트 형식 30이 필요합니다.")
		}
		if !validName(a.IdleClip) || !validName(a.MoveClip) || !validName(a.AttackClip) || a.IdleClip == a.MoveClip || a.AttackClip == a.IdleClip || a.AttackClip == a.MoveClip || !within(a.FadeSeconds, 0, 2) {
			return errors.New("애니메이션 Idle·이동·공격 클립과 전환 시간을 확인하세요.")
		}
		if len(a.Events) > maxAnimationEventMarkers {
			return fmt.Errorf("공격 애니메이션 이벤트 마커는 %d개까지입니다.", maxAnimationEventMarkers)
		}
		if len(a.Events) > 0 && version < gameProjectAnimationEventsVersion {
			return errors.New("공격 애니메이션 이벤트에는 프로젝트 형식 31이 필요합니다.")
		}
		if a.UpperBodyRoot != "" {
			if version < gameProjectUpperBodyLayersVersion {
				return errors.New("상체 공격 레이어에는 프로젝트 형식 32가 필요합니다.")
			}
			if strings.TrimSpace(a.UpperBodyRoot) != a.UpperBodyRoot || !validName(a.UpperBodyRoot) {
				return errors.New("상체 루트 본 이름을 확인하세요.")
			}
		}
		if a.RootMotionNode != "" {
			if version < gameProjectRootMotionVersion {
				return errors.New("루트 모션에는 프로젝트 형식 33이 필요합니다.")
			}
			if strings.TrimSpace(a.RootMotionNode) != a.RootMotionNode || !validName(a.RootMotionNode) {
				return errors.New("루트 모션 본 이름을 확인하세요.")
			}
		}
		previousTime := -1.0
		for _, event := range a.Events {
			if !within(event.Time, 0, 600) || event.Time < previousTime || !validName(event.Signal) {
				return errors.New("공격 애니메이션 이벤트는 시간순 0~600초 마커와 신호 이름이 필요합니다.")
			}
			previousTime = event.Time
		}
		if o.AssetID == "" {
			return errors.New("애니메이션 상태 컨트롤러에는 스켈레탈 에셋이 필요합니다.")
		}
		if !o.controlled() {
			return errors.New("애니메이션 상태 컨트롤러는 플레이어 조작 컴포넌트가 있는 엔티티에 추가하세요.")
		}
	}
	if o.Portal != nil && !o.hasRole("exit") {
		return errors.New("포탈 연결은 출구 역할에서만 사용할 수 있습니다.")
	}
	if _, err := validateCustomComponentValues(c, definitions); err != nil {
		return err
	}
	if c.Render != nil {
		if !actorRenderShape(c.Render.Shape) {
			return errors.New("표시 컴포넌트의 모양을 확인하세요.")
		}
		if c.Render.Shape == "model" && o.Model == nil && o.AssetID == "" {
			return errors.New("모델 표시에 모델 또는 에셋 참조가 필요합니다.")
		}
	}
	if b := c.Collider; b != nil {
		if b.Shape == "mesh" {
			if len(b.Parts) > 0 || b.Kind != "static" && b.Kind != "kinematic" || !within(b.Mass, .1, 100) || !within(b.Friction, 0, 1) || !within(b.Bounce, 0, 1) || o.Model == nil && o.AssetID == "" {
				return errors.New("메시 충돌체에는 모델이 있는 정적 또는 키네마틱 엔티티가 필요합니다.")
			}
		} else if e := (RigidBody{b.Kind, b.Shape, b.Mass, b.Friction, b.Bounce}).validateValues(); e != nil {
			return e
		}
		if !vectorRange(b.Size, .05, 20) || !vectorRange(b.Offset, -20, 20) {
			return errors.New("충돌체 크기는 0.05~20, 중심은 -20~20입니다.")
		}
		if !colliderDimensions(b.Shape, b.Size) {
			if b.Shape == "cylinder" {
				return errors.New("원통 collider는 X/Z 지름이 같아야 합니다.")
			}
			return errors.New("캡슐은 X/Z 지름이 같고 Y 전체 크기가 그 지름 이상이어야 합니다.")
		}
		if len(b.Parts) > 7 {
			return errors.New("추가 충돌 형상은 7개까지 지정할 수 있습니다.")
		}
		for _, part := range b.Parts {
			if !slices.Contains([]string{"box", "sphere", "capsule", "cylinder"}, part.Shape) || !vectorRange(part.Size, .05, 20) || !vectorRange(part.Offset, -20, 20) || !vectorRange(part.Rotation, -360, 360) {
				return errors.New("추가 충돌 형상의 모양·크기·중심·회전을 확인하세요.")
			}
			if !colliderDimensions(part.Shape, part.Size) {
				if part.Shape == "cylinder" {
					return errors.New("추가 원통은 X/Z 지름이 같아야 합니다.")
				}
				return errors.New("추가 캡슐은 X/Z 지름이 같고 Y 전체 크기가 그 지름 이상이어야 합니다.")
			}
		}
		for _, value := range []*float64{b.CollisionGroup, b.CollisionMask} {
			if value != nil && (math.IsNaN(*value) || math.IsInf(*value, 0) || math.Trunc(*value) != *value || *value < -2147483648 || *value > 2147483647) {
				return errors.New("충돌 그룹·마스크는 32비트 정수여야 합니다.")
			}
		}
	}
	if t := c.Trigger; t != nil {
		if (t.Shape != "box" && t.Shape != "sphere" && t.Shape != "capsule") || !vectorRange(t.Size, .05, 20) || !vectorRange(t.Offset, -20, 20) {
			return errors.New("감지 영역 모양·크기·중심을 확인하세요.")
		}
		if !capsuleDimensions(t.Shape, t.Size) {
			return errors.New("캡슐은 X/Z 지름이 같고 Y 전체 크기가 그 지름 이상이어야 합니다.")
		}
	}
	if p := c.Controller; p != nil {
		if !within(p.Speed, 1, 15) || !within(p.Jump, 0, 20) {
			return errors.New("조작 컴포넌트의 속도는 1~15, 점프는 0~20입니다.")
		}
		if c.Collider != nil && c.Collider.Kind != "dynamic" {
			return errors.New("조작 컴포넌트와 함께 사용하는 충돌체는 동적이어야 합니다.")
		}
	}
	return nil
}
func (v LogicVariable) key() string {
	if v.Scope == "entity" {
		return "entity:" + v.Owner + ":" + v.ID
	}
	return v.Scope + ":" + v.ID
}
func logicText(s string, max int) bool {
	return strings.TrimSpace(s) != "" && utf8.RuneCountInString(s) <= max
}
func (v LogicVariable) checkValue(raw json.RawMessage, options bool) error {
	if v.TypeSchema != nil {
		if !slices.Contains([]string{"array", "map", "record"}, v.Type) || v.TypeSchema.Root.Kind != v.Type || options && v.Options != nil {
			return fmt.Errorf("%s 변수의 복합 타입 선언을 확인하세요.", v.Name)
		}
		if err := v.TypeSchema.ValidateValue(raw); err != nil {
			return fmt.Errorf("%s 변수 값: %w", v.Name, err)
		}
		return nil
	}
	var value any
	if json.Unmarshal(raw, &value) != nil {
		return errors.New("변수 값 형식을 확인하세요.")
	}
	ok := false
	switch v.Type {
	case "actor":
		ok = value == nil && strings.TrimSpace(string(raw)) == "null"
	case "boolean":
		_, ok = value.(bool)
	case "number":
		n, isNumber := value.(float64)
		ok = isNumber && within(n, -1e6, 1e6)
	case "string":
		s, isString := value.(string)
		ok = isString && utf8.RuneCountInString(s) <= 160
		if ok && options && v.Options != nil {
			ok = slices.Contains(v.Options, s)
		}
	}
	if !ok {
		return fmt.Errorf("%s 변수의 타입·범위·상태 값을 확인하세요.", v.Name)
	}
	return nil
}

func (v LogicVariable) checkInitialValue(raw json.RawMessage, options bool) error {
	if err := v.checkValue(raw, options); err != nil {
		return err
	}
	if v.TypeSchema != nil {
		if err := v.TypeSchema.ValidateInitialValue(raw); err != nil {
			return fmt.Errorf("%s 변수 초기값: %w", v.Name, err)
		}
	}
	return nil
}
func (s Scene) validateLogic(projectFunctions ...[]LogicFunction) error {
	return s.validateLogicWithLimits(128, 32, projectFunctions...)
}

// Prefab definitions validate their declared members against normal limits,
// then add synthetic external inputs only for type/reference checking. Actual
// resolved levels always use validateLogic and its unchanged production limits.
func (s Scene) validateLogicWithLimits(maxVariables, maxSignals int, projectFunctions ...[]LogicFunction) error {
	shared, err := validateProjectFunctionsWith(firstProjectFunctions(projectFunctions), s.authoring)
	if err != nil {
		return err
	}
	objects := map[string]Object{}
	authoredLights, shadowLights := 0, 0
	for _, o := range s.Objects {
		objects[o.ID] = o
		var definitions []ComponentTypeDefinition
		projectVersion := 0
		if s.authoring != nil {
			definitions = s.authoring.ComponentTypes
			projectVersion = s.authoring.ProjectVersion
		}
		if e := o.validateComponents(definitions, projectVersion); e != nil {
			return fmt.Errorf("%s: %w", o.Name, e)
		}
		if o.Components != nil && o.Components.Light != nil {
			authoredLights++
			if o.Components.Light.CastShadow {
				shadowLights++
			}
		}
	}
	for _, o := range s.Objects {
		if o.Components == nil || o.Components.Hinge == nil {
			continue
		}
		connected, ok := objects[o.Components.Hinge.ConnectedTo]
		if !ok || connected.Components == nil && connected.Body == nil || connected.Components != nil && connected.Components.Collider == nil && connected.Body == nil || connected.controlled() {
			return fmt.Errorf("%s: 경첩 연결 액터를 찾을 수 없거나 조작 액터입니다.", o.Name)
		}
		kind := func(actor Object) string {
			if actor.Components != nil && actor.Components.Collider != nil {
				return actor.Components.Collider.Kind
			}
			if actor.Body != nil {
				return actor.Body.Kind
			}
			return ""
		}
		if kind(o) != "dynamic" && kind(connected) != "dynamic" {
			return fmt.Errorf("%s: 경첩의 한쪽 강체는 dynamic이어야 합니다.", o.Name)
		}
	}
	if authoredLights > 8 {
		return errors.New("한 레벨에는 광원을 8개까지 추가할 수 있습니다.")
	}
	if shadowLights > 1 {
		return errors.New("그림자 투사 광원은 한 레벨에 하나까지 설정할 수 있습니다.")
	}
	l := s.Logic
	if l == nil {
		return nil
	}
	if (l.Version < 1 || l.Version > 18) || len(l.Variables) > maxVariables || len(l.Rules) > 128 || l.Variables == nil || l.Rules == nil {
		return errors.New("행동 형식은 1~17이며 변수·규칙은 각각 128개 이하의 배열입니다.")
	}
	if l.Version >= 17 && (s.authoring == nil || s.authoring.ProjectVersion < gameProjectAudioAssetsVersion || s.Version < 12) {
		return errors.New("게임 오디오 행동 17에는 프로젝트 형식 23과 장면 형식 12 이상이 필요합니다.")
	}
	if l.Version >= 18 && (s.authoring == nil || s.authoring.ProjectVersion < gameProjectNavigationVersion || s.Version < 12) {
		return errors.New("경로 이동 행동 18에는 프로젝트 형식 34와 장면 형식 12 이상이 필요합니다.")
	}
	if l.Version >= 8 && (s.authoring == nil || s.authoring.ProjectVersion < 13 || s.Version < 12) {
		return errors.New("복합 행동 8 이상에는 프로젝트 형식 13과 장면 형식 12 이상이 필요합니다.")
	}
	if l.Version >= 9 && l.StateMachines == nil || l.Version < 9 && l.StateMachines != nil {
		return errors.New("stateMachines 배열에는 행동 형식 9가 필요합니다.")
	}
	if l.Version == 1 && l.Signals != nil || l.Version >= 2 && l.Signals == nil || len(l.Signals) > maxSignals {
		return errors.New("행동 형식 2에는 신호 선언 32개 이하의 배열이 필요합니다.")
	}
	signals := map[string]string{}
	for _, signal := range l.Signals {
		if !validName(signal.Name) || !slices.Contains([]string{"boolean", "number", "string"}, signal.Type) || signals[signal.Name] != "" {
			return errors.New("신호 선언에는 고유한 이름(1~80자)과 참/거짓·숫자·문자열 타입을 지정하세요.")
		}
		signals[signal.Name] = signal.Type
	}
	vars := map[string]LogicVariable{}
	for _, v := range l.Variables {
		if !idPattern.MatchString(v.ID) || !validName(v.Name) || !slices.Contains([]string{"game", "level", "entity"}, v.Scope) || !(publicValueType(v.Type, l.Version) || l.Version >= 8 && logicCompositeType(v.Type) && v.TypeSchema != nil && v.TypeSchema.Root.Kind == v.Type) {
			return errors.New("변수 ID·이름·범위·타입을 확인하세요.")
		}
		if v.TypeSchema != nil {
			if l.Version < 8 || !logicCompositeType(v.Type) || v.TypeSchema.Root.Kind != v.Type {
				return errors.New("복합 변수에는 행동 형식 8의 같은 종류 typeSchema가 필요합니다.")
			}
			if err := v.TypeSchema.Validate(); err != nil {
				return fmt.Errorf("%s 변수 typeSchema: %w", v.Name, err)
			}
		} else if logicCompositeType(v.Type) {
			return errors.New("복합 변수에는 typeSchema가 필요합니다.")
		}
		_, owner := objects[v.Owner]
		if v.Scope == "entity" && !owner || v.Scope != "entity" && v.Owner != "" {
			return errors.New("엔티티 변수에만 해당 레벨의 소유 액터를 지정하세요.")
		}
		if _, duplicate := vars[v.key()]; duplicate {
			return errors.New("같은 범위의 변수 ID가 중복되었습니다.")
		}
		if v.Options != nil {
			if v.Type != "string" || len(v.Options) == 0 || len(v.Options) > 32 {
				return errors.New("상태 선택지는 문자열 변수의 1~32개 값입니다.")
			}
			seen := map[string]bool{}
			for _, value := range v.Options {
				if !logicText(value, 160) || seen[value] {
					return errors.New("상태 값은 비어 있지 않은 고유 문자열이어야 합니다.")
				}
				seen[value] = true
			}
		}
		if e := v.checkInitialValue(v.Initial, true); e != nil {
			return e
		}
		vars[v.key()] = v
	}
	baseValues := expressionContext{Version: l.Version, Variables: vars, Signals: signals, Objects: objects, AudioAssets: s.audioAssets, Authoring: s.authoring, ExternalActors: s.externalActors}
	functions, err := validateFunctionDefinitions(l, baseValues, shared)
	if err != nil {
		return err
	}
	rules := l.Rules
	if l.Version >= 9 {
		for _, rule := range l.Rules {
			if strings.HasPrefix(rule.ID, "fsm_") {
				return errors.New("fsm_ 접두사는 상태 머신이 예약합니다.")
			}
		}
		stateRules, err := compileStateMachineRules(l.StateMachines, vars)
		if err != nil {
			return err
		}
		if len(stateRules)+len(rules) > 128 {
			return errors.New("상태 머신 전개 후 규칙은 128개까지입니다.")
		}
		rules = append(append([]LogicRule(nil), stateRules...), rules...)
	}
	lookup := func(key string) (LogicVariable, error) {
		v, ok := vars[key]
		if !ok {
			return v, fmt.Errorf("변수 %q를 찾을 수 없습니다.", key)
		}
		return v, nil
	}
	seen := map[string]bool{}
	for _, r := range rules {
		if !idPattern.MatchString(r.ID) || !validName(r.Name) || seen[r.ID] || r.Conditions == nil || r.Actions == nil || len(r.Conditions) > 16 || len(r.Actions) < 1 || len(r.Actions) > 32 {
			return errors.New("규칙 ID·이름·조건(0~16)·행동(1~32)을 확인하세요.")
		}
		seen[r.ID] = true
		e := r.Event
		values := baseValues
		values.Event = e
		switch e.Type {
		case "start":
		case "update":
			if l.Version < 14 {
				return errors.New("물리 업데이트 이벤트에는 행동 형식 14가 필요합니다.")
			}
		case "enter", "exit", "interact":
			o, ok := objects[e.Source]
			if !ok || o.Components == nil || o.Components.Trigger == nil {
				return fmt.Errorf("%s 이벤트에는 감지 영역을 가진 액터가 필요합니다.", e.Type)
			}
		case "contactBegin", "contactEnd":
			o, ok := objects[e.Source]
			if !ok || !o.collidable() {
				return errors.New("접촉 이벤트에는 충돌체가 있는 액터가 필요합니다.")
			}
		case "timer":
			if !within(e.Seconds, .05, 600) {
				return errors.New("타이머 간격은 0.05~600초입니다.")
			}
		case "change":
			if _, err := lookup(e.Variable); err != nil {
				return err
			}
		case "signal":
			if !validName(e.Name) {
				return errors.New("신호 이름은 1~80자입니다.")
			}
		default:
			return errors.New("지원하지 않는 이벤트입니다.")
		}
		for _, c := range r.Conditions {
			v, err := lookup(c.Variable)
			if err != nil {
				return err
			}
			if !slices.Contains([]string{"eq", "ne", "lt", "lte", "gt", "gte"}, c.Op) || (c.Op != "eq" && c.Op != "ne" && v.Type != "number") {
				return errors.New("조건 비교 연산자를 확인하세요.")
			}
			if err = values.check(c.Value, v, true); err != nil {
				return err
			}
		}
		if _, err := validateBehaviorActions(r.Actions, behaviorValidationContext{Values: values, Functions: functions, ProjectFunctions: shared}, false); err != nil {
			return fmt.Errorf("규칙 %s: %w", r.ID, err)
		}
	}
	return nil
}

func (p GameProject) validateGameLogic() error {
	variables := map[string]LogicVariable{}
	for _, level := range p.Levels {
		if level.Scene.Logic == nil {
			continue
		}
		for _, v := range level.Scene.Logic.Variables {
			if v.Scope != "game" {
				continue
			}
			if old, ok := variables[v.ID]; ok {
				var a, b any
				_ = json.Unmarshal(old.Initial, &a)
				_ = json.Unmarshal(v.Initial, &b)
				if old.Type != v.Type || !reflect.DeepEqual(old.TypeSchema, v.TypeSchema) || !reflect.DeepEqual(a, b) || !slices.Equal(old.Options, v.Options) {
					return fmt.Errorf("게임 변수 %s의 타입·descriptor·초기값·상태 선택지가 레벨마다 다릅니다.", v.ID)
				}
			}
			variables[v.ID] = v
		}
		if err := walkLogicActions(level.Scene.Logic, func(action LogicAction) error {
			if action.Type == "spawn" && action.Bindings != nil {
				for _, portal := range action.Bindings.Portals {
					destination := p.level(portal.LevelID)
					if destination == nil || destination.ID == level.ID {
						return errors.New("생성 포탈 입력의 대상은 다른 실제 레벨이어야 합니다.")
					}
					if portal.ActorID != "" {
						found := false
						for _, o := range destination.Scene.Objects {
							if o.ID == portal.ActorID && o.hasRole("exit") {
								found = true
							}
						}
						if !found {
							return errors.New("생성 포탈 입력의 도착 관문을 찾을 수 없습니다.")
						}
					}
				}
				return nil
			}
			if action.Type != "portal" {
				return nil
			}
			destination := p.level(action.LevelID)
			if destination == nil || destination.ID == level.ID {
				return errors.New("행동의 이동 대상은 다른 레벨이어야 합니다.")
			}
			if action.ActorID != "" {
				found := false
				for _, o := range destination.Scene.Objects {
					if o.ID == action.ActorID && o.hasRole("exit") {
						found = true
					}
				}
				if !found {
					return errors.New("행동의 도착 관문을 찾을 수 없습니다.")
				}
			}
			return nil
		}); err != nil {
			return err
		}
	}
	if len(variables) > 128 {
		return errors.New("프로젝트 전체의 게임 변수는 128개까지 지원합니다.")
	}
	return nil
}

// A game-scoped definition is shared. Change matching declarations in one
// transaction, then validate every dependent rule before committing history.
func (p *GameProject) syncGameDefinitions(logic *GameplayLogic) {
	if logic == nil {
		return
	}
	shared := map[string]LogicVariable{}
	for _, v := range logic.Variables {
		if v.Scope == "game" {
			shared[v.ID] = v
		}
	}
	for i := range p.Levels {
		level := &p.Levels[i]
		if level.ID == p.ActiveLevelID || level.Scene.Logic == nil {
			continue
		}
		copy := *level.Scene.Logic
		copy.Variables = slices.Clone(copy.Variables)
		for j, v := range copy.Variables {
			if v.Scope == "game" {
				if next, ok := shared[v.ID]; ok {
					copy.Variables[j] = next
				}
			}
		}
		level.Scene.Logic = &copy
	}
}

func (s *Scene) setMovementSpeed(speed float64) {
	s.Speed = speed
	s.Objects = slices.Clone(s.Objects)
	for i, o := range s.Objects {
		if o.Components != nil && o.Components.Controller != nil {
			c := *o.Components
			p := *c.Controller
			p.Speed = speed
			c.Controller = &p
			s.Objects[i].Components = &c
		}
	}
}
func (s *Scene) syncMovementSpeed() {
	for _, o := range s.Objects {
		if o.Components != nil && o.Components.Controller != nil {
			s.Speed = o.Components.Controller.Speed
			return
		}
	}
}
