package studioapp

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
)

// Rotation is XYZ Euler in degrees. Scale3 multiplies the legacy uniform scale.
// Arrays are immutable after decoding so project history may share their storage.
type Vector3 [3]float64

func (v *Vector3) UnmarshalJSON(data []byte) error {
	var values []*float64
	if err := json.Unmarshal(data, &values); err != nil || len(values) != 3 {
		return errors.New("회전과 축별 크기에는 숫자 세 개가 필요합니다.")
	}
	for i, value := range values {
		if value == nil {
			return errors.New("회전과 축별 크기에는 null 대신 숫자를 입력하세요.")
		}
		v[i] = *value
	}
	return nil
}

type matrix4 [16]float64 // column-major, right-handed, column vectors

func multiplyMatrix(a, b matrix4) (m matrix4) {
	for col := range 4 {
		for row := range 4 {
			for k := range 4 {
				m[col*4+row] += a[k*4+row] * b[col*4+k]
			}
		}
	}
	return
}

func localMatrix(o Object) matrix4 {
	r := Vector3{}
	if o.Rotation != nil {
		r = *o.Rotation
	}
	x, y, z := r[0]*math.Pi/360, r[1]*math.Pi/360, r[2]*math.Pi/360
	c1, c2, c3 := math.Cos(x), math.Cos(y), math.Cos(z)
	s1, s2, s3 := math.Sin(x), math.Sin(y), math.Sin(z)
	qx := s1*c2*c3 + c1*s2*s3
	qy := c1*s2*c3 - s1*c2*s3
	qz := c1*c2*s3 + s1*s2*c3
	qw := c1*c2*c3 - s1*s2*s3
	s := Vector3{o.Scale, o.Scale, o.Scale}
	if o.Scale3 != nil {
		for i := range 3 {
			s[i] *= o.Scale3[i]
		}
	}
	return matrix4{
		(1 - 2*(qy*qy+qz*qz)) * s[0], 2 * (qx*qy + qz*qw) * s[0], 2 * (qx*qz - qy*qw) * s[0], 0,
		2 * (qx*qy - qz*qw) * s[1], (1 - 2*(qx*qx+qz*qz)) * s[1], 2 * (qy*qz + qx*qw) * s[1], 0,
		2 * (qx*qz + qy*qw) * s[2], 2 * (qy*qz - qx*qw) * s[2], (1 - 2*(qx*qx+qy*qy)) * s[2], 0,
		o.X, o.Y, o.Z, 1,
	}
}

func determinant3(m matrix4) float64 {
	return m[0]*(m[5]*m[10]-m[9]*m[6]) - m[4]*(m[1]*m[10]-m[9]*m[2]) + m[8]*(m[1]*m[6]-m[5]*m[2])
}

func (s *Scene) promoteVersion() {
	if s.Version >= 1 && s.Version < 13 && s.Rules != nil && s.Rules.PresetVersion != nil {
		s.Version = 13
		return
	}
	if s.Version >= 1 && s.Version < 12 && s.Logic != nil && (s.Logic.Version == 7 || s.Logic.Version == 8 || s.Logic.Version == 9 || s.Logic.Version == 10 || s.Logic.Version == 11 || s.Logic.Version == 12 || s.Logic.Version == 13 || s.Logic.Version == 14 || s.Logic.Version == 15 || s.Logic.Version == 16 || s.Logic.Version == 17 || s.Logic.Version == 18) {
		s.Version = 12
		return
	}
	if slices.Contains([]int{1, 2, 4, 5, 6, 7, 8, 9}, s.Version) && s.Logic != nil && s.Logic.Version == 6 {
		s.Version = 10
		return
	}
	if slices.Contains([]int{1, 2, 4, 5, 6, 7, 8}, s.Version) && s.Logic != nil && s.Logic.Version == 5 {
		s.Version = 9
		return
	}
	if slices.Contains([]int{1, 2, 4, 5, 6, 7}, s.Version) && s.Logic != nil && s.Logic.Version == 4 {
		s.Version = 8
		return
	}
	if slices.Contains([]int{1, 2, 4, 5, 6}, s.Version) && s.Logic != nil && s.Logic.Version == 3 {
		s.Version = 7
		return
	}

	if (s.Version == 1 || s.Version == 2 || s.Version == 4 || s.Version == 5) && s.Logic != nil && s.Logic.Version == 2 {
		s.Version = 6
		return
	}
	if s.Version == 1 || s.Version == 2 || s.Version == 4 {
		if s.Logic != nil || s.Rules != nil && s.Rules.Mode == "custom" {
			s.Version = 5
			return
		}
		for _, o := range s.Objects {
			if o.Components != nil || o.Type == "entity" {
				s.Version = 5
				return
			}
		}
	}
	if s.Version != 1 && s.Version != 2 {
		return
	}
	for _, o := range s.Objects {
		if o.Rotation != nil || o.Scale3 != nil || o.ParentID != "" {
			s.Version = 4
			return
		}
	}
}

func (p *GameProject) promoteVersion() {
	p.promoteIdentityVersion()
	p.promoteReleaseVersion()
	if p.DefaultCameraMode != "" {
		p.Version = max(p.Version, gameProjectCameraModeVersion)
	}
	if projectHasBaseColorTextures(*p) || projectHasUVOrigins(*p) {
		p.Version = max(p.Version, gameProjectBaseColorAssetsVersion)
	}
	if projectHasPBRMaterialSettings(*p) {
		p.Version = max(p.Version, gameProjectPBRMaterialVersion)
	}
	if projectHasPBRTextureMaps(*p) {
		p.Version = max(p.Version, gameProjectPBRTextureMapsVersion)
	}
	if projectHasPBRAlphaMode(*p) {
		p.Version = max(p.Version, gameProjectPBRAlphaModeVersion)
	}
	if projectHasAuthoredLights(*p) {
		p.Version = max(p.Version, gameProjectAuthoredLightsVersion)
	}
	if projectHasSkeletalAssets(*p) {
		p.Version = max(p.Version, gameProjectSkeletalAnimationVersion)
	}
	if projectHasAnimationComponents(*p) {
		p.Version = max(p.Version, gameProjectAnimationControllerVersion)
	}
	if projectHasAnimationEvents(*p) {
		p.Version = max(p.Version, gameProjectAnimationEventsVersion)
	}
	if projectHasUpperBodyAnimationLayers(*p) {
		p.Version = max(p.Version, gameProjectUpperBodyLayersVersion)
	}
	if projectHasRootMotion(*p) {
		p.Version = max(p.Version, gameProjectRootMotionVersion)
	}
	if projectHasAssetBundleFolders(*p) {
		p.Version = max(p.Version, gameProjectAssetBundleFoldersVersion)
	}
	if projectHasAssetTags(*p) {
		p.Version = max(p.Version, gameProjectAssetTagsVersion)
	}
	if projectHasAssetProvenance(*p) {
		p.Version = max(p.Version, gameProjectAssetProvenanceVersion)
	}
	if projectHasHinges(*p) {
		p.Version = max(p.Version, gameProjectHingeVersion)
	}
	if projectHasAudioAssets(*p) {
		p.Version = max(p.Version, gameProjectAudioAssetsVersion)
	}
	if projectUsesAudioActions(*p) {
		p.Version = max(p.Version, gameProjectAudioAssetsVersion)
	}
	if projectUsesNavigationActions(*p) {
		p.Version = max(p.Version, gameProjectNavigationVersion)
	}
	if projectHasTypedAssets(*p) {
		p.Version = max(p.Version, gameProjectTypedAssetsVersion)
	}
	if p.Version >= gameProjectTypedAssetsVersion && projectHasTypedAssets(*p) {
		for i := range p.Assets {
			if p.Assets[i].Kind == "" {
				p.Assets[i].Kind = p.Assets[i].assetKind()
			}
		}
	}
	if projectHasMeshAttributes(*p) {
		p.Version = max(p.Version, gameProjectMeshAttributesVersion)
	}
	if len(p.ComponentTypes) > 0 || projectUsesCustomComponents(*p) || projectUsesGameplayComponents(*p) {
		p.Version = max(p.Version, gameComponentTypesVersion)
	}
	if len(p.AssetSources) > 0 {
		p.Version = max(p.Version, gameProjectAssetSourceVersion)
	}
	if p.Version >= 1 && p.Version < gameUIProjectVersion && p.UI != nil {
		p.Version = gameUIProjectVersion
	}
	if p.Version >= 1 && p.Version < 12 && projectUsesLifecycle(*p) {
		p.Version = 12
	}
	if p.Version >= 1 && p.Version < 11 && (len(p.Prefabs) > 0 || len(p.PrefabInstances) > 0) {
		p.Version = 11
	}
	if p.Version >= 11 {
		if p.Prefabs == nil {
			p.Prefabs = []PrefabDefinition{}
		}
		if p.PrefabInstances == nil {
			p.PrefabInstances = []PrefabInstance{}
		}
		if p.PrefabRuleOrders == nil {
			p.PrefabRuleOrders = map[string][]PrefabRuleSlot{}
		}
	}
	if p.Version >= gameComponentTypesVersion && p.ComponentTypes == nil {
		p.ComponentTypes = []ComponentTypeDefinition{}
	}
	if p.Version >= 1 && p.Version < 10 && functionsUseTimeline(p.ProjectFunctions) {
		p.Version = 10
	}
	if p.Version >= 1 && p.Version < 9 && functionsUseProperties(p.ProjectFunctions) {
		p.Version = 9
	}
	if len(p.ProjectFunctions) > 0 && p.Version >= 1 && p.Version < 8 {
		p.Version = 8
	}
	for i := range p.Levels {
		p.Levels[i].Scene.promoteVersion()
		if p.Levels[i].Scene.Version >= 4 && p.Version >= 1 && p.Version < p.Levels[i].Scene.Version {
			p.Version = p.Levels[i].Scene.Version
		}
	}
	if p.Version >= 1 && p.Version < gameUIProjectVersion {
		for _, level := range p.Levels {
			if level.Scene.Logic != nil && level.Scene.Logic.Version >= 8 {
				p.Version = gameUIProjectVersion
				break
			}
		}
	}
	if p.Version >= 8 && p.ProjectFunctions == nil {
		p.ProjectFunctions = []LogicFunction{}
	}
}

func projectHasHinges(project GameProject) bool {
	for _, level := range project.Levels {
		for _, object := range level.Scene.Objects {
			if object.Components != nil && object.Components.Hinge != nil {
				return true
			}
		}
	}
	return false
}

func projectUsesAudioActions(p GameProject) bool {
	for _, level := range p.Levels {
		if level.Scene.Logic != nil && level.Scene.Logic.Version >= 17 {
			return true
		}
	}
	for _, prefab := range p.Prefabs {
		if prefab.Logic != nil && prefab.Logic.Version >= 17 {
			return true
		}
	}
	return false
}

func projectUsesNavigationActions(p GameProject) bool {
	for _, level := range p.Levels {
		if level.Scene.Logic != nil && level.Scene.Logic.Version >= 18 {
			return true
		}
	}
	for _, prefab := range p.Prefabs {
		if prefab.Logic != nil && prefab.Logic.Version >= 18 {
			return true
		}
	}
	return false
}

func (s Scene) worldTransforms() (map[string]matrix4, error) {
	byID := make(map[string]Object, len(s.Objects))
	for _, o := range s.Objects {
		if _, exists := byID[o.ID]; exists {
			return nil, errors.New("오브젝트 ID가 중복되었습니다.")
		}
		byID[o.ID] = o
		if o.Rotation != nil {
			for _, n := range *o.Rotation {
				if !within(n, -360, 360) {
					return nil, fmt.Errorf("%s의 회전은 각 축 -360~360도입니다.", o.Name)
				}
			}
		}
		if o.Scale3 != nil {
			for _, n := range *o.Scale3 {
				if !within(n, .05, 20) {
					return nil, fmt.Errorf("%s의 축별 크기 배율은 0.05~20입니다.", o.Name)
				}
			}
		}
	}
	result := make(map[string]matrix4, len(byID))
	visiting := make(map[string]bool, len(byID))
	depths := make(map[string]int, len(byID))
	var resolve func(string) (matrix4, error)
	resolve = func(id string) (matrix4, error) {
		if m, ok := result[id]; ok {
			return m, nil
		}
		o, ok := byID[id]
		if !ok {
			return matrix4{}, fmt.Errorf("부모 오브젝트 %q를 찾을 수 없습니다. 부모를 해제하거나 먼저 자식을 옮기세요.", id)
		}
		if visiting[id] {
			return matrix4{}, errors.New("부모자식 관계가 순환합니다. 자기 자신이나 자손을 부모로 지정할 수 없습니다.")
		}
		visiting[id] = true
		m, depth := localMatrix(o), 1
		if o.ParentID != "" {
			parent, err := resolve(o.ParentID)
			if err != nil {
				return matrix4{}, err
			}
			depth += depths[o.ParentID]
			m = multiplyMatrix(parent, m)
		}
		if depth > 32 {
			return matrix4{}, errors.New("부모자식 계층은 루트를 포함해 32단계까지 지원합니다.")
		}
		for _, n := range m {
			if !within(n, -1e6, 1e6) {
				return matrix4{}, fmt.Errorf("%s의 합성 변환이 너무 큽니다. 부모나 축별 크기를 줄이세요.", o.Name)
			}
		}
		if math.Abs(determinant3(m)) < 1e-12 {
			return matrix4{}, fmt.Errorf("%s의 합성 크기가 너무 작습니다. 부모나 축별 크기를 늘리세요.", o.Name)
		}
		result[id], depths[id] = m, depth
		visiting[id] = false
		return m, nil
	}
	for _, o := range s.Objects {
		if _, err := resolve(o.ID); err != nil {
			return nil, err
		}
	}
	return result, nil
}

// The derived matrices are display-only. They never enter the saved document or
// AI input, and the simulation independently evaluates the same authored data.
func displayTransforms(raw json.RawMessage) []fields {
	var s Scene
	if json.Unmarshal(raw, &s) != nil {
		return nil
	}
	matrices, err := s.worldTransforms()
	if err != nil {
		return nil
	}
	transforms := make([]fields, 0, len(s.Objects))
	for _, o := range s.Objects {
		m := matrices[o.ID]
		if s.Version < 4 && o.Type == "player" {
			m = multiplyMatrix(m, localMatrix(Object{Scale: 1, Rotation: &Vector3{0, .65 * 180 / math.Pi, 0}}))
		}
		transforms = append(transforms, fields{"id": o.ID, "p": Vector3{m[12], m[13], m[14]}, "q": [4]float64{0, 0, 0, 1}, "matrix": m})
	}
	return transforms
}
