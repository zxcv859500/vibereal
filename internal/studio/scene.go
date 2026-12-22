package studioapp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"reflect"
	"regexp"
	"strings"
	"unicode/utf8"
)

type Rules struct {
	Mode          string `json:"mode"`
	Seconds       int    `json:"seconds"`
	PresetVersion *int   `json:"presetVersion,omitempty"`
}

type Physics struct {
	Gravity float64 `json:"gravity"`
}
type RigidBody struct {
	Kind     string  `json:"kind"`
	Shape    string  `json:"shape"`
	Mass     float64 `json:"mass"`
	Friction float64 `json:"friction"`
	Bounce   float64 `json:"bounce"`
}

func (b RigidBody) validate(t string) error {
	profile, ok := actorProfileFor(t)
	if !ok || !profile.SupportsRigidBody {
		return errors.New("이 오브젝트 종류는 강체를 지원하지 않습니다.")
	}
	if b.Kind != "static" && b.Kind != "dynamic" {
		return errors.New("구형 body 형식은 static 또는 dynamic만 지원합니다.")
	}
	if b.Shape == "cylinder" {
		return errors.New("원통 충돌체는 일반 엔티티의 collider 컴포넌트에서 사용하세요.")
	}
	return b.validateValues()
}

func (b RigidBody) validateValues() error {
	if (b.Kind != "dynamic" && b.Kind != "static" && b.Kind != "kinematic") || (b.Shape != "box" && b.Shape != "sphere" && b.Shape != "capsule" && b.Shape != "cylinder") || !within(b.Mass, .1, 100) || !within(b.Friction, 0, 1) || !within(b.Bounce, 0, 1) {
		return errors.New("강체의 모양·질량·마찰·반발 값을 확인하세요.")
	}
	return nil
}

type Scene struct {
	authoring      *AuthoringContext `json:"-"`
	externalActors map[string]bool   `json:"-"`
	audioAssets    map[string]bool   `json:"-"`
	Logic          *GameplayLogic    `json:"logic,omitempty"`
	Physics        *Physics          `json:"physics,omitempty"`
	Rules          *Rules            `json:"rules,omitempty"`
	Version        int               `json:"version"`
	Name           string            `json:"name"`
	Theme          string            `json:"theme"`
	Goal           int               `json:"goal"`
	Speed          float64           `json:"speed"`
	Objects        []Object          `json:"objects"`
	Assets         []Asset           `json:"assets,omitempty"`
}

// A 1.x reader only understands inline models and ignores new JSON fields.
// Mark the portable asset format before any project, export or IPC serialization
// so that an older editor rejects the scene instead of saving an incomplete copy.
func (s Scene) MarshalJSON() ([]byte, error) {
	type wire Scene
	s.promoteVersion()
	if s.Version == 1 && len(s.Assets) > 0 {
		s.Version = 2
	}
	return json.Marshal(wire(s))
}

type Mesh struct {
	Name      string    `json:"name"`
	Vertices  []float64 `json:"vertices,omitempty"`
	Indices   []int     `json:"indices,omitempty"`
	Normals   []float64 `json:"normals,omitempty"`
	Texcoords []float64 `json:"texcoords,omitempty"`
}

func (m Mesh) validate() error {
	n := len(m.Vertices) / 3
	if !validName(m.Name) || n < 3 || n > 4096 || len(m.Vertices)%3 != 0 || len(m.Indices) < 3 || len(m.Indices)%3 != 0 || len(m.Indices) > 8192*3 {
		return errors.New("가져온 모델의 이름, 정점 또는 면 개수를 확인하세요.")
	}
	for _, v := range m.Vertices {
		if !within(v, -4, 4) {
			return errors.New("모델 정점이 허용 범위를 벗어났습니다.")
		}
	}
	for _, i := range m.Indices {
		if i < 0 || i >= n {
			return errors.New("모델의 면에 잘못된 정점 번호가 있습니다.")
		}
	}
	if m.Normals != nil && len(m.Normals) != n*3 {
		return errors.New("모델 법선 수가 정점 수와 일치하지 않습니다.")
	}
	for _, v := range m.Normals {
		if !within(v, -1.001, 1.001) {
			return errors.New("모델 법선 값이 허용 범위를 벗어났습니다.")
		}
	}
	if m.Texcoords != nil && len(m.Texcoords) != n*2 {
		return errors.New("모델 UV 수가 정점 수와 일치하지 않습니다.")
	}
	for _, v := range m.Texcoords {
		if !within(v, -1e6, 1e6) {
			return errors.New("모델 UV 값이 허용 범위를 벗어났습니다.")
		}
	}
	return nil
}

type Object struct {
	Components *Components `json:"components,omitempty"`
	Rotation   *Vector3    `json:"rotation,omitempty"`
	Scale3     *Vector3    `json:"scale3,omitempty"`
	ParentID   string      `json:"parentId,omitempty"`
	Portal     *Portal     `json:"portal,omitempty"`
	Body       *RigidBody  `json:"body,omitempty"`
	Model      *Mesh       `json:"model,omitempty"`
	AssetID    string      `json:"assetId,omitempty"`
	ID         string      `json:"id"`
	Type       string      `json:"type"`
	Name       string      `json:"name"`
	X          float64     `json:"x"`
	Y          float64     `json:"y"`
	Z          float64     `json:"z"`
	Scale      float64     `json:"scale"`
	Color      string      `json:"color,omitempty"`
}

var idPattern = regexp.MustCompile("^[A-Za-z0-9_-]{1,64}$")
var colorPattern = regexp.MustCompile("^#[0-9a-fA-F]{6}$")

func within(n, min, max float64) bool { return !math.IsNaN(n) && n >= min && n <= max }
func validName(s string) bool         { return strings.TrimSpace(s) != "" && utf8.RuneCountInString(s) <= 80 }
func (s Scene) validate(projectFunctions ...[]LogicFunction) error {
	catalog, err := indexAssets(s.Assets)
	if err != nil {
		return err
	}
	return s.validateWith(catalog, projectFunctions...)
}

func (s Scene) validateWith(catalog assetCatalog, projectFunctions ...[]LogicFunction) error {
	s.audioAssets = projectAudioAssetIDsFromCatalog(catalog)
	if (s.Version != 1 && s.Version != 2 && s.Version != 4 && s.Version != 5 && s.Version != 6 && s.Version != 7 && s.Version != 8 && s.Version != 9 && s.Version != 10 && s.Version != 12 && s.Version != 13) || !validName(s.Name) {
		return errors.New("프로젝트 형식 또는 장면 이름을 확인하세요.")
	}
	if s.Physics != nil && !within(s.Physics.Gravity, 0, 30) {
		return errors.New("중력은 0~30 사이여야 합니다.")
	}
	if r := s.Rules; r != nil {
		if (r.Mode != "collect" && r.Mode != "race" && r.Mode != "survive" && r.Mode != "custom") || r.Seconds < 5 || r.Seconds > 600 {
			return errors.New("게임 모드나 제한 시간(5~600초)을 확인하세요.")
		}
		if r.PresetVersion != nil {
			if r.Mode == "custom" || *r.PresetVersion < 1 {
				return errors.New("사용자 모드에는 기본 모드 프리셋 버전을 지정할 수 없습니다.")
			}
			if _, ok := modePresetFor(r.Mode, *r.PresetVersion); !ok {
				return errors.New("지원하지 않는 기본 모드 프리셋 버전입니다.")
			}
		}
		if r.Mode != "custom" {
			version := 0
			if r.PresetVersion != nil {
				version = *r.PresetVersion
			}
			if _, ok := modePresetFor(r.Mode, version); !ok {
				return errors.New("지원하지 않는 기본 모드 프리셋 버전입니다.")
			}
		}
		if r.PresetVersion != nil && s.Version < 13 {
			return errors.New("버전이 지정된 기본 모드 프리셋에는 장면 형식 13이 필요합니다.")
		}
	}
	if s.Theme != "grove" && s.Theme != "dusk" && s.Theme != "frost" {
		return errors.New("지원하지 않는 테마입니다.")
	}
	minimum := 2
	if s.Rules != nil && s.Rules.Mode == "custom" {
		minimum = 1
	}
	if !within(s.Speed, 1, 15) || len(s.Objects) < minimum || len(s.Objects) > 256 {
		return fmt.Errorf("이동 속도(1~15)와 오브젝트 수(%d~256)를 확인하세요.", minimum)
	}
	ids := map[string]bool{}
	roleCounts := map[string]int{}
	// Unplaced assets count once toward the project geometry budget. Only
	// additional placements contribute a second copy of the same geometry.
	placed := make(map[string]bool)
	vertices, indices := catalog.vertices, catalog.indices
	for _, o := range s.Objects {
		if o.Body != nil {
			if err := o.Body.validate(o.Type); err != nil {
				return err
			}
		}
		if o.AssetID != "" {
			a := catalog.byID[o.AssetID]
			if a == nil || a.assetKind() != "mesh" || o.Model != nil {
				return fmt.Errorf("오브젝트의 에셋 참조가 올바르지 않습니다 (%s).", o.Name)
			}
			if placed[o.AssetID] {
				vertices += len(a.Model.Vertices)
				indices += len(a.Model.Indices)
			}
			placed[o.AssetID] = true
			if o.Components != nil && o.Components.Animation != nil {
				animation := o.Components.Animation
				if a.SkeletalGLTF == "" {
					return fmt.Errorf("애니메이션 상태 컨트롤러의 에셋은 스켈레탈 glTF여야 합니다 (%s).", o.Name)
				}
				attackDuration := 0.0
				for _, name := range []string{animation.IdleClip, animation.MoveClip, animation.AttackClip} {
					found := false
					for _, clip := range a.AnimationClips {
						if clip.Name == name {
							found = true
							if name == animation.AttackClip {
								attackDuration = clip.Duration
							}
							break
						}
					}
					if !found {
						return fmt.Errorf("애니메이션 상태 컨트롤러가 에셋에 없는 클립을 참조합니다 (%s: %s).", o.Name, name)
					}
				}
				for _, marker := range animation.Events {
					if marker.Time > attackDuration+1e-12 {
						return fmt.Errorf("공격 애니메이션 이벤트 시간은 공격 클립 길이를 넘을 수 없습니다 (%s: %s).", o.Name, marker.Signal)
					}
					if s.Logic != nil {
						for _, signal := range s.Logic.Signals {
							if signal.Name == marker.Signal {
								return fmt.Errorf("공격 애니메이션 이벤트는 payload 없는 신호를 사용하므로 선언된 typed signal과 이름이 겹칠 수 없습니다 (%s: %s).", o.Name, marker.Signal)
							}
						}
					}
				}
				if animation.UpperBodyRoot != "" {
					if err := validateUpperBodyAnimationLayer(*a, animation); err != nil {
						return fmt.Errorf("상체 공격 레이어를 확인하세요 (%s): %w", o.Name, err)
					}
				}
				if animation.RootMotionNode != "" {
					if err := validateRootMotionAnimation(*a, animation); err != nil {
						return fmt.Errorf("루트 모션 설정을 확인하세요 (%s): %w", o.Name, err)
					}
				}
			}
		} else if o.Model != nil {
			if err := o.Model.validate(); err != nil {
				return err
			}
			vertices += len(o.Model.Vertices)
			indices += len(o.Model.Indices)
		}
		profile, ok := actorProfileFor(o.Type)
		if !ok || ids[o.ID] || !idPattern.MatchString(o.ID) || !validName(o.Name) {
			return fmt.Errorf("오브젝트의 종류, 이름 또는 ID를 확인하세요 (%s).", o.ID)
		}
		yMin, yMax := 0., 12.
		if o.ParentID != "" {
			yMin, yMax = -64, 64
		}
		if !within(o.X, -64, 64) || !within(o.Y, yMin, yMax) || !within(o.Z, -64, 64) || !within(o.Scale, .2, 4) || (o.Color != "" && !colorPattern.MatchString(o.Color)) {
			return fmt.Errorf("오브젝트 위치, 크기 또는 색상이 범위를 벗어났습니다 (%s).", o.Name)
		}
		roleCounts[profile.Role]++
		if o.Components != nil && o.Components.Gameplay != nil {
			roleCounts[o.Components.Gameplay.Role]++
		}
		ids[o.ID] = true
	}
	if vertices > 60000 || indices > 60000 {
		return errors.New("장면에 포함된 모델 정점 또는 면의 합계가 너무 많습니다.")
	}
	controllers := 0
	for _, o := range s.Objects {
		if o.controlled() {
			controllers++
		}
	}
	custom := s.Rules != nil && s.Rules.Mode == "custom"
	if (controllers != 1 && !(s.Version >= 12 && custom && controllers == 0)) || (!custom && roleCounts["exit"] < 1) {
		return errors.New("플레이어 한 명과 출구 게이트 하나 이상이 필요합니다.")
	}
	if s.Goal < 0 || s.Goal > 256 || (!custom && s.Goal > roleCounts["collectible"]) {
		return errors.New("수집 목표는 장면에 있는 수정 개수 이하여야 합니다.")
	}
	if err := s.validateLogic(projectFunctions...); err != nil {
		return err
	}
	_, err := s.worldTransforms()
	return err
}

// Distinguish an explicit zero (valid gravity, friction, bounce or coordinate)
// from an omitted numeric property in an imported scene or model-generated patch.
func decodeRequired(data []byte, dst any, names ...string) error {
	fields, err := objectFields(data)
	if err != nil {
		return err
	}
	allowed := map[string]bool{}
	t := reflect.TypeOf(dst).Elem()
	for i := range t.NumField() {
		field := t.Field(i)
		name := strings.Split(field.Tag.Get("json"), ",")[0]
		if name == "" {
			name = field.Name
		}
		if name != "-" {
			allowed[name] = true
		}
	}
	for name := range fields {
		if !allowed[name] {
			return fmt.Errorf("json: unknown field %q", name)
		}
	}
	for _, name := range names {
		if v, ok := fields[name]; !ok || bytes.Equal(v, []byte("null")) {
			return fmt.Errorf("필수 속성 %q에 값을 입력하세요.", name)
		}
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	return decoder.Decode(dst)
}

// Unlike decoding into a map alone, this rejects duplicate keys before any
// value can overwrite another. Exact JSON tag checking also rejects case aliases.
func objectFields(data []byte) (map[string]json.RawMessage, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	start, err := decoder.Token()
	if err != nil || start != json.Delim('{') {
		return nil, errors.New("프로젝트 속성은 JSON 객체여야 합니다.")
	}
	fields := map[string]json.RawMessage{}
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		name, ok := token.(string)
		if !ok {
			return nil, errors.New("프로젝트 속성 이름을 확인하세요.")
		}
		if _, duplicate := fields[name]; duplicate {
			return nil, fmt.Errorf("중복된 프로젝트 속성 %q를 제거하세요.", name)
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return nil, err
		}
		fields[name] = value
	}
	if _, err := decoder.Token(); err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, errors.New("JSON 객체 뒤에 다른 데이터가 있습니다.")
	}
	return fields, nil
}

func (m *Mesh) UnmarshalJSON(data []byte) error {
	fields, err := objectFields(data)
	if err != nil {
		return err
	}
	for _, name := range []string{"normals", "texcoords"} {
		if value, exists := fields[name]; exists && bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("모델 %s에는 null 대신 배열이 필요합니다.", name)
		}
	}
	var checked struct {
		Name      string     `json:"name"`
		Vertices  []*float64 `json:"vertices"`
		Indices   []*int     `json:"indices"`
		Normals   []*float64 `json:"normals,omitempty"`
		Texcoords []*float64 `json:"texcoords,omitempty"`
	}
	if err := decodeRequired(data, &checked, "name", "vertices", "indices"); err != nil {
		return err
	}
	m.Name = checked.Name
	m.Vertices = make([]float64, len(checked.Vertices))
	m.Indices = make([]int, len(checked.Indices))
	for i, value := range checked.Vertices {
		if value == nil {
			return errors.New("모델 정점에는 null 대신 숫자가 필요합니다.")
		}
		m.Vertices[i] = *value
	}
	for i, value := range checked.Indices {
		if value == nil {
			return errors.New("모델 면에는 null 대신 정수 인덱스가 필요합니다.")
		}
		m.Indices[i] = *value
	}
	if checked.Normals != nil {
		m.Normals = make([]float64, len(checked.Normals))
		for i, value := range checked.Normals {
			if value == nil {
				return errors.New("모델 법선에는 null 대신 숫자가 필요합니다.")
			}
			m.Normals[i] = *value
		}
	}
	if checked.Texcoords != nil {
		m.Texcoords = make([]float64, len(checked.Texcoords))
		for i, value := range checked.Texcoords {
			if value == nil {
				return errors.New("모델 UV에는 null 대신 숫자가 필요합니다.")
			}
			m.Texcoords[i] = *value
		}
	}
	return m.validate()
}

func (r *Rules) UnmarshalJSON(data []byte) error {
	type wire Rules
	fields, err := objectFields(data)
	if err != nil {
		return err
	}
	if value, ok := fields["presetVersion"]; ok && bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
		return errors.New("기본 모드 프리셋 버전은 null일 수 없습니다. 레거시 규칙은 속성을 생략하세요.")
	}
	return decodeRequired(data, (*wire)(r), "mode", "seconds")
}
func (p *Physics) UnmarshalJSON(data []byte) error {
	type wire Physics
	return decodeRequired(data, (*wire)(p), "gravity")
}
func (b *RigidBody) UnmarshalJSON(data []byte) error {
	type wire RigidBody
	return decodeRequired(data, (*wire)(b), "kind", "shape", "mass", "friction", "bounce")
}
func (o *Object) UnmarshalJSON(data []byte) error {
	type wire Object
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	for _, name := range []string{"rotation", "scale3", "parentId", "components"} {
		if v, ok := fields[name]; ok && bytes.Equal(v, []byte("null")) {
			return fmt.Errorf("%s는 null일 수 없습니다. 기본값을 사용하려면 속성을 생략하세요.", name)
		}
	}
	return decodeRequired(data, (*wire)(o), "id", "type", "name", "x", "y", "z", "scale")
}
func (s *Scene) UnmarshalJSON(data []byte) error {
	type wire Scene
	if err := rejectNullFields(data, "physics", "rules", "assets", "logic"); err != nil {
		return err
	}
	var projection struct {
		Objects []json.RawMessage `json:"objects"`
	}
	if err := json.Unmarshal(data, &projection); err != nil {
		return err
	}
	for _, object := range projection.Objects {
		if err := rejectNullFields(object, "body", "portal", "model", "assetId", "color", "rotation", "scale3", "parentId", "components"); err != nil {
			return err
		}
		fields, err := objectFields(object)
		if err != nil {
			return err
		}
		for _, name := range []string{"assetId", "color"} {
			if raw, present := fields[name]; present {
				var value string
				if json.Unmarshal(raw, &value) != nil || value == "" {
					return fmt.Errorf("%s가 비어 있습니다. 기본값은 속성을 생략하세요.", name)
				}
			}
		}
	}
	if err := decodeRequired(data, (*wire)(s), "version", "name", "theme", "goal", "speed", "objects"); err != nil {
		return err
	}
	if s.Version < 12 && s.Logic != nil && s.Logic.Version >= 7 {
		return errors.New("행동 7에는 장면 형식 12가 필요합니다.")
	}
	s.promoteVersion()
	return nil
}

func rejectNullFields(data []byte, names ...string) error {
	fields, err := objectFields(data)
	if err != nil {
		return err
	}
	for _, name := range names {
		if value, ok := fields[name]; ok && bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("%s에 null을 저장할 수 없습니다. 기본값은 속성을 생략하세요.", name)
		}
	}
	return nil
}
