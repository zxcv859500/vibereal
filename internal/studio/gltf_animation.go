package studioapp

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"mime"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
)

const (
	maxProjectSkeletalGLTFBytes = 16 << 20
	maxSkeletalGLTFSourceBytes  = 12 << 20
	maxSkeletalAnimationClips   = 32
	maxSkeletalAnimationTracks  = 512
	maxSkeletalAnimationKeys    = 500000
)

type gltfImageReference struct {
	URI        string `json:"uri,omitempty"`
	MIMEType   string `json:"mimeType,omitempty"`
	BufferView *int   `json:"bufferView,omitempty"`
}

type gltfAnimationMetadata struct {
	Name     string `json:"name,omitempty"`
	Samplers []struct {
		Input         int    `json:"input"`
		Output        int    `json:"output"`
		Interpolation string `json:"interpolation,omitempty"`
	} `json:"samplers"`
	Channels []struct {
		Sampler int `json:"sampler"`
		Target  struct {
			Node *int   `json:"node"`
			Path string `json:"path"`
		} `json:"target"`
	} `json:"channels"`
}

type gltfSkinMetadata struct {
	Joints              []int `json:"joints"`
	InverseBindMatrices *int  `json:"inverseBindMatrices"`
}

// importAnimatedGLTFAsset stores a self-contained glTF document and the
// ordinary bind-pose mesh. The latter keeps existing native mesh consumers
// compatible; browser previews and standalone HTML use the preserved skin and
// animation tracks.
func importAnimatedGLTFAsset(ctx context.Context, sourcePath, name string) (Mesh, string, [3]float64, []AnimationClip, error) {
	var center [3]float64
	ext := strings.ToLower(filepath.Ext(sourcePath))
	if ext != ".gltf" && ext != ".glb" {
		return Mesh{}, "", center, nil, errors.New("glTF 또는 GLB 모델을 선택하세요.")
	}
	raw, err := readSizedFile(sourcePath, maxSkeletalGLTFSourceBytes)
	if err != nil {
		return Mesh{}, "", center, nil, err
	}
	documentBytes, binaryChunk := raw, []byte(nil)
	if ext == ".glb" {
		documentBytes, binaryChunk, err = decodeGLB(raw)
		if err != nil {
			return Mesh{}, "", center, nil, err
		}
	}
	var document gltfDocument
	if err := json.Unmarshal(documentBytes, &document); err != nil || document.Asset.Version != "2.0" {
		return Mesh{}, "", center, nil, errors.New("glTF 2.0 스켈레탈 모델을 읽을 수 없습니다.")
	}
	if len(document.Skins) == 0 && len(document.Animations) == 0 {
		mesh, err := importGLTFAsset(ctx, sourcePath, name)
		return mesh, "", center, nil, err
	}
	if len(document.Skins) == 0 || len(document.Animations) == 0 {
		return Mesh{}, "", center, nil, errors.New("애니메이션 glTF에는 스켈레톤과 하나 이상의 애니메이션 클립이 모두 필요합니다.")
	}
	clips, err := gltfAnimationClips(document)
	if err != nil {
		return Mesh{}, "", center, nil, err
	}
	if err := validateSkinnedGLTFDocument(document); err != nil {
		return Mesh{}, "", center, nil, err
	}
	payload, err := makeSelfContainedGLTF(sourcePath, documentBytes, binaryChunk, document, clips)
	if err != nil {
		return Mesh{}, "", center, nil, err
	}
	if len(payload) == 0 || len(payload) > maxProjectSkeletalGLTFBytes {
		return Mesh{}, "", center, nil, errors.New("스켈레탈 glTF와 포함 리소스는 UTF-8 JSON 16 MiB까지 저장할 수 있습니다.")
	}
	stored, err := parseStoredSkeletalGLTF(string(payload))
	if err != nil {
		return Mesh{}, "", center, nil, err
	}
	storedBuffers, err := loadGLTFBuffers("", stored.Buffers, nil)
	if err != nil {
		return Mesh{}, "", center, nil, err
	}
	if err := validateSkeletalAnimationData(ctx, stored, storedBuffers); err != nil {
		return Mesh{}, "", center, nil, err
	}
	mesh, err := importGLTFAssetWithOptions(ctx, sourcePath, name, true, &center)
	if err != nil {
		return Mesh{}, "", center, nil, err
	}
	return mesh, string(payload), center, clips, nil
}

func gltfAnimationClips(document gltfDocument) ([]AnimationClip, error) {
	if len(document.Animations) == 0 || len(document.Animations) > maxSkeletalAnimationClips {
		return nil, errors.New("스켈레탈 glTF에는 애니메이션 클립을 1~32개 포함해야 합니다.")
	}
	clips := make([]AnimationClip, 0, len(document.Animations))
	seen := map[string]bool{}
	trackCount, keyCount := 0, 0
	for index, raw := range document.Animations {
		var animation gltfAnimationMetadata
		if err := json.Unmarshal(raw, &animation); err != nil || len(animation.Channels) == 0 || len(animation.Channels) > maxSkeletalAnimationTracks || len(animation.Samplers) == 0 || len(animation.Samplers) > maxSkeletalAnimationTracks {
			return nil, fmt.Errorf("glTF 애니메이션 %d의 채널 또는 sampler를 확인하세요.", index+1)
		}
		name := strings.TrimSpace(animation.Name)
		if name == "" {
			name = fmt.Sprintf("클립 %d", index+1)
		}
		if !validName(name) || seen[name] {
			return nil, errors.New("glTF 애니메이션 이름은 고유한 1~80자여야 합니다.")
		}
		seen[name] = true
		duration := 0.0
		for _, channel := range animation.Channels {
			trackCount++
			if trackCount > maxSkeletalAnimationTracks {
				return nil, errors.New("스켈레탈 glTF에는 animation track을 총 512개까지 포함할 수 있습니다.")
			}
			if channel.Sampler < 0 || channel.Sampler >= len(animation.Samplers) || channel.Target.Node == nil || *channel.Target.Node < 0 || *channel.Target.Node >= len(document.Nodes) {
				return nil, fmt.Errorf("glTF 애니메이션 ‘%s’의 대상 또는 sampler 인덱스를 확인하세요.", name)
			}
			if channel.Target.Path != "translation" && channel.Target.Path != "rotation" && channel.Target.Path != "scale" {
				return nil, fmt.Errorf("glTF 애니메이션 ‘%s’는 translation·rotation·scale 채널만 지원합니다.", name)
			}
			sampler := animation.Samplers[channel.Sampler]
			if sampler.Input < 0 || sampler.Input >= len(document.Accessors) || sampler.Output < 0 || sampler.Output >= len(document.Accessors) {
				return nil, fmt.Errorf("glTF 애니메이션 ‘%s’의 accessor 인덱스를 확인하세요.", name)
			}
			input := document.Accessors[sampler.Input]
			if input.Type != "SCALAR" || input.ComponentType != 5126 || input.Normalized || input.Sparse != nil || input.Count < 1 || input.Count > 100000 || len(input.Min) != 1 || len(input.Max) != 1 || !within(input.Min[0], 0, 600) || !within(input.Max[0], input.Min[0], 600) {
				return nil, fmt.Errorf("glTF 애니메이션 ‘%s’의 시간 accessor는 0~600초 범위의 FLOAT SCALAR여야 합니다.", name)
			}
			keyCount += input.Count
			if keyCount > maxSkeletalAnimationKeys {
				return nil, errors.New("스켈레탈 glTF에는 animation key를 총 500,000개까지 포함할 수 있습니다.")
			}
			output := document.Accessors[sampler.Output]
			wantType := map[string]string{"translation": "VEC3", "rotation": "VEC4", "scale": "VEC3"}[channel.Target.Path]
			interpolation := sampler.Interpolation
			if interpolation == "" {
				interpolation = "LINEAR"
			}
			wantCount := input.Count
			if interpolation == "CUBICSPLINE" {
				wantCount *= 3
			}
			if output.Type != wantType || output.ComponentType != 5126 || output.Normalized || output.Sparse != nil || output.Count != wantCount || interpolation != "LINEAR" && interpolation != "STEP" && interpolation != "CUBICSPLINE" {
				return nil, fmt.Errorf("glTF 애니메이션 ‘%s’의 output 또는 interpolation 형식이 지원되지 않습니다.", name)
			}
			duration = max(duration, input.Max[0])
		}
		if !within(duration, 0.000001, 600) {
			return nil, fmt.Errorf("glTF 애니메이션 ‘%s’의 길이는 0초 초과, 600초 이하여야 합니다.", name)
		}
		clips = append(clips, AnimationClip{Name: name, Duration: duration})
	}
	return clips, nil
}

func validateSkinnedGLTFDocument(document gltfDocument) error {
	if len(document.Nodes) == 0 || len(document.Skins) == 0 {
		return errors.New("스켈레탈 glTF에 node 또는 skin이 없습니다.")
	}
	usedSkins := 0
	for _, node := range document.Nodes {
		if node.Skin == nil {
			continue
		}
		if *node.Skin < 0 || *node.Skin >= len(document.Skins) || node.Mesh == nil || *node.Mesh < 0 || *node.Mesh >= len(document.Meshes) {
			return errors.New("glTF skin은 유효한 skin과 메시가 있는 node에 연결해야 합니다.")
		}
		usedSkins++
		for _, primitive := range document.Meshes[*node.Mesh].Primitives {
			joints, hasJoints := primitive.Attributes["JOINTS_0"]
			weights, hasWeights := primitive.Attributes["WEIGHTS_0"]
			if !hasJoints || !hasWeights || joints < 0 || joints >= len(document.Accessors) || weights < 0 || weights >= len(document.Accessors) {
				return errors.New("스키닝 메시 primitive마다 JOINTS_0·WEIGHTS_0 accessor가 필요합니다.")
			}
			position, hasPosition := primitive.Attributes["POSITION"]
			if !hasPosition || position < 0 || position >= len(document.Accessors) || document.Accessors[position].Type != "VEC3" || document.Accessors[position].Count != document.Accessors[joints].Count || document.Accessors[position].Count != document.Accessors[weights].Count {
				return errors.New("스키닝 POSITION·JOINTS_0·WEIGHTS_0 정점 수가 일치해야 합니다.")
			}
			jointAccessor, weightAccessor := document.Accessors[joints], document.Accessors[weights]
			if jointAccessor.Type != "VEC4" || jointAccessor.Normalized || jointAccessor.ComponentType != 5121 && jointAccessor.ComponentType != 5123 || weightAccessor.Type != "VEC4" || weightAccessor.ComponentType != 5126 && !(weightAccessor.Normalized && (weightAccessor.ComponentType == 5121 || weightAccessor.ComponentType == 5123)) || weightAccessor.ComponentType == 5126 && weightAccessor.Normalized {
				return errors.New("스키닝 JOINTS_0은 unsigned byte/short, WEIGHTS_0은 FLOAT 또는 normalized unsigned byte/short VEC4여야 합니다.")
			}
			if _, exists := primitive.Attributes["JOINTS_1"]; exists {
				return errors.New("4개를 넘는 joint influence는 아직 지원하지 않습니다.")
			}
			if _, exists := primitive.Attributes["WEIGHTS_1"]; exists {
				return errors.New("4개를 넘는 joint influence는 아직 지원하지 않습니다.")
			}
		}
	}
	if usedSkins == 0 {
		return errors.New("glTF skin이 메시 node에 연결되어 있지 않습니다.")
	}
	for skinIndex, raw := range document.Skins {
		var skin gltfSkinMetadata
		if err := json.Unmarshal(raw, &skin); err != nil || len(skin.Joints) == 0 || len(skin.Joints) > 256 {
			return fmt.Errorf("glTF skin %d의 joint 수는 1~256개여야 합니다.", skinIndex+1)
		}
		seenJoints := make(map[int]bool, len(skin.Joints))
		for _, joint := range skin.Joints {
			if joint < 0 || joint >= len(document.Nodes) {
				return fmt.Errorf("glTF skin %d의 joint node를 찾을 수 없습니다.", skinIndex+1)
			}
			if seenJoints[joint] {
				return fmt.Errorf("glTF skin %d에 중복 joint가 있습니다.", skinIndex+1)
			}
			seenJoints[joint] = true
		}
		if skin.InverseBindMatrices != nil {
			index := *skin.InverseBindMatrices
			if index < 0 || index >= len(document.Accessors) || document.Accessors[index].Type != "MAT4" || document.Accessors[index].ComponentType != 5126 || document.Accessors[index].Normalized || document.Accessors[index].Sparse != nil || document.Accessors[index].Count != len(skin.Joints) {
				return fmt.Errorf("glTF skin %d의 inverse-bind matrix accessor를 확인하세요.", skinIndex+1)
			}
		}
	}
	return nil
}

func makeSelfContainedGLTF(sourcePath string, documentBytes, glbBinary []byte, document gltfDocument, clips []AnimationClip) ([]byte, error) {
	var root map[string]json.RawMessage
	if err := json.Unmarshal(documentBytes, &root); err != nil {
		return nil, err
	}
	if len(document.Scenes) == 0 {
		roots, err := gltfRoots(document)
		if err != nil {
			return nil, err
		}
		root["scene"] = json.RawMessage("0")
		root["scenes"], err = json.Marshal([]gltfScene{{Nodes: roots}})
		if err != nil {
			return nil, err
		}
	}
	if len(document.Buffers) == 0 {
		return nil, errors.New("스켈레탈 glTF에는 하나 이상의 버퍼가 필요합니다.")
	}
	buffers, err := loadGLTFBuffers(sourcePath, document.Buffers, glbBinary)
	if err != nil {
		return nil, err
	}
	for index := range document.Buffers {
		document.Buffers[index].URI = "data:application/octet-stream;base64," + base64.StdEncoding.EncodeToString(buffers[index])
	}
	root["buffers"], err = json.Marshal(document.Buffers)
	if err != nil {
		return nil, err
	}
	animations := make([]json.RawMessage, len(document.Animations))
	for index, raw := range document.Animations {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(raw, &fields); err != nil || index >= len(clips) {
			return nil, errors.New("glTF animation 이름을 정규화할 수 없습니다.")
		}
		fields["name"], err = json.Marshal(clips[index].Name)
		if err != nil {
			return nil, err
		}
		animations[index], err = json.Marshal(fields)
		if err != nil {
			return nil, err
		}
	}
	root["animations"], err = json.Marshal(animations)
	if err != nil {
		return nil, err
	}
	if rawImages, exists := root["images"]; exists {
		var images []gltfImageReference
		if err := json.Unmarshal(rawImages, &images); err != nil {
			return nil, errors.New("glTF 이미지 선언을 확인하세요.")
		}
		for index := range images {
			image := &images[index]
			if image.URI == "" || strings.HasPrefix(strings.ToLower(image.URI), "data:") {
				continue
			}
			if image.BufferView != nil {
				return nil, errors.New("glTF 이미지는 URI 또는 bufferView 중 하나만 지정해야 합니다.")
			}
			data, err := readGLTFRelativeBuffer(sourcePath, image.URI)
			if err != nil {
				return nil, fmt.Errorf("glTF 이미지 리소스를 읽을 수 없습니다: %w", err)
			}
			contentType := image.MIMEType
			if contentType == "" {
				contentType = mime.TypeByExtension(filepath.Ext(strings.Split(image.URI, "?")[0]))
			}
			if contentType == "" || !strings.HasPrefix(contentType, "image/") {
				contentType = http.DetectContentType(data)
			}
			contentType = strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))
			if contentType != "image/png" && contentType != "image/jpeg" || !sameImageMIME(contentType, data) {
				return nil, errors.New("glTF 이미지는 MIME과 데이터가 일치하는 PNG 또는 JPEG여야 합니다.")
			}
			image.URI = "data:" + contentType + ";base64," + base64.StdEncoding.EncodeToString(data)
		}
		root["images"], err = json.Marshal(images)
		if err != nil {
			return nil, err
		}
	}
	result, err := json.Marshal(root)
	if err != nil {
		return nil, err
	}
	if len(result) > maxProjectSkeletalGLTFBytes {
		return nil, errors.New("스켈레탈 glTF와 포함 리소스는 UTF-8 JSON 16 MiB까지 저장할 수 있습니다.")
	}
	var portable gltfDocument
	if err := json.Unmarshal(result, &portable); err != nil {
		return nil, errors.New("포함 리소스를 저장한 glTF JSON을 확인할 수 없습니다.")
	}
	if err := validateSelfContainedGLTFResources(portable, buffers); err != nil {
		return nil, err
	}
	return result, nil
}

// normalizeStoredSkeletalGLTFDefaultScene upgrades old self-contained
// animation payloads when a project is reopened. Before scenes were
// normalized on import, valid format-29 projects could store node hierarchies
// without a default scene; GLTFLoader then returned no render scene at runtime.
// Leave malformed payloads unchanged so normal asset validation reports them.
func normalizeStoredSkeletalGLTFDefaultScene(payload string) string {
	var document gltfDocument
	if err := json.Unmarshal([]byte(payload), &document); err != nil || document.Asset.Version != "2.0" || len(document.Scenes) != 0 || document.Scene != nil {
		return payload
	}
	roots, err := gltfRoots(document)
	if err != nil {
		return payload
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal([]byte(payload), &root); err != nil {
		return payload
	}
	root["scene"] = json.RawMessage("0")
	root["scenes"], err = json.Marshal([]gltfScene{{Nodes: roots}})
	if err != nil {
		return payload
	}
	normalized, err := json.Marshal(root)
	if err != nil {
		return payload
	}
	return string(normalized)
}

func validateSkeletalAsset(asset Asset) error {
	if asset.SkeletalGLTF == "" {
		if len(asset.SkeletalCenter) != 0 || len(asset.AnimationClips) != 0 || asset.AnimationClip != "" {
			return errors.New("스켈레탈 glTF payload·클립·중심 자료가 함께 필요합니다.")
		}
		return nil
	}
	if len(asset.SkeletalGLTF) > maxProjectSkeletalGLTFBytes || len(asset.SkeletalCenter) != 3 || len(asset.AnimationClips) == 0 || len(asset.AnimationClips) > maxSkeletalAnimationClips {
		return errors.New("스켈레탈 에셋 payload·중심·클립 수를 확인하세요.")
	}
	for _, value := range asset.SkeletalCenter {
		if !within(value, -1e6, 1e6) {
			return errors.New("스켈레탈 메시 중심 좌표는 유한한 범위여야 합니다.")
		}
	}
	document, err := parseStoredSkeletalGLTF(asset.SkeletalGLTF)
	if err != nil {
		return err
	}
	clips, err := gltfAnimationClips(document)
	if err != nil || !slices.Equal(clips, asset.AnimationClips) {
		return errors.New("스켈레탈 에셋의 클립 이름·길이가 glTF 자료와 일치하지 않습니다.")
	}
	if asset.AnimationClip != "" && !slices.ContainsFunc(clips, func(clip AnimationClip) bool { return clip.Name == asset.AnimationClip }) {
		return errors.New("선택한 스켈레탈 애니메이션 클립이 에셋에 없습니다.")
	}
	return nil
}

func parseStoredSkeletalGLTF(payload string) (gltfDocument, error) {
	var document gltfDocument
	if len(payload) == 0 || len(payload) > maxProjectSkeletalGLTFBytes || !json.Valid([]byte(payload)) {
		return document, errors.New("스켈레탈 glTF payload는 올바른 JSON 16 MiB 이하여야 합니다.")
	}
	if err := json.Unmarshal([]byte(payload), &document); err != nil || document.Asset.Version != "2.0" {
		return gltfDocument{}, errors.New("스켈레탈 glTF 2.0 payload를 확인하세요.")
	}
	buffers, err := loadGLTFBuffers("", document.Buffers, nil)
	if err != nil {
		return gltfDocument{}, fmt.Errorf("프로젝트 스켈레탈 glTF buffer를 읽을 수 없습니다: %w", err)
	}
	if err := validateSelfContainedGLTFResources(document, buffers); err != nil {
		return gltfDocument{}, err
	}
	if err := validateSkinnedGLTFDocument(document); err != nil {
		return gltfDocument{}, err
	}
	if err := validateSkeletalAnimationData(context.Background(), document, buffers); err != nil {
		return gltfDocument{}, err
	}
	return document, nil
}

// validateUpperBodyAnimationLayer resolves the authored bone name against the
// embedded glTF skeleton and confirms that the attack clip animates that
// subtree while both locomotion clips retain at least one track outside it.
func validateUpperBodyAnimationLayer(asset Asset, animation *AnimationComponent) error {
	if animation == nil || animation.UpperBodyRoot == "" {
		return nil
	}
	document, err := parseStoredSkeletalGLTF(asset.SkeletalGLTF)
	if err != nil {
		return err
	}
	usedJointNodes := make(map[int]bool)
	roots, err := gltfRoots(document)
	if err != nil {
		return err
	}
	activeSceneNodes := make(map[int]bool)
	var visitActiveScene func(int) error
	visitActiveScene = func(index int) error {
		if index < 0 || index >= len(document.Nodes) {
			return errors.New("glTF 기본 scene node 인덱스가 올바르지 않습니다.")
		}
		if activeSceneNodes[index] {
			return nil
		}
		activeSceneNodes[index] = true
		for _, child := range document.Nodes[index].Children {
			if err := visitActiveScene(child); err != nil {
				return err
			}
		}
		return nil
	}
	for _, root := range roots {
		if err := visitActiveScene(root); err != nil {
			return err
		}
	}
	for index, node := range document.Nodes {
		if !activeSceneNodes[index] || node.Skin == nil || node.Mesh == nil {
			continue
		}
		if *node.Skin < 0 || *node.Skin >= len(document.Skins) {
			return errors.New("기본 scene의 스켈레탈 skin 인덱스가 올바르지 않습니다.")
		}
		var skin gltfSkinMetadata
		if err := json.Unmarshal(document.Skins[*node.Skin], &skin); err != nil {
			return errors.New("스켈레탈 skin을 읽을 수 없습니다.")
		}
		for _, node := range skin.Joints {
			if activeSceneNodes[node] {
				usedJointNodes[node] = true
			}
		}
	}
	animationNodes := make(map[int]bool, len(usedJointNodes))
	for joint := range usedJointNodes {
		animationNodes[joint] = true
	}
	parents := make(map[int]int, len(document.Nodes))
	for parent, node := range document.Nodes {
		for _, child := range node.Children {
			parents[child] = parent
		}
	}
	for joint := range usedJointNodes {
		seen := map[int]bool{joint: true}
		for current := joint; ; {
			parent, exists := parents[current]
			if !exists || seen[parent] {
				break
			}
			seen[parent] = true
			animationNodes[parent] = true
			current = parent
		}
	}
	rootIndex := -1
	for index, node := range document.Nodes {
		if node.Name != animation.UpperBodyRoot {
			continue
		}
		if rootIndex >= 0 || !usedJointNodes[index] {
			return fmt.Errorf("상체 루트 본 이름은 실제 스키닝 메시가 사용하는 joint 하나와 정확히 일치해야 합니다 (%s).", animation.UpperBodyRoot)
		}
		rootIndex = index
	}
	if rootIndex < 0 {
		return fmt.Errorf("상체 루트 본을 glTF 스켈레톤에서 찾을 수 없습니다 (%s).", animation.UpperBodyRoot)
	}
	rootMotionIndex := -1
	if animation.RootMotionNode != "" {
		for index, node := range document.Nodes {
			if node.Name == animation.RootMotionNode {
				rootMotionIndex = index
				break
			}
		}
	}
	upperBodyNodes := map[int]bool{}
	var visit func(int)
	visit = func(index int) {
		if index < 0 || index >= len(document.Nodes) || upperBodyNodes[index] {
			return
		}
		upperBodyNodes[index] = true
		for _, child := range document.Nodes[index].Children {
			visit(child)
		}
	}
	visit(rootIndex)
	clipByName := make(map[string]gltfAnimationMetadata, len(document.Animations))
	for _, raw := range document.Animations {
		var clip gltfAnimationMetadata
		if err := json.Unmarshal(raw, &clip); err != nil {
			return errors.New("스켈레탈 애니메이션 채널을 읽을 수 없습니다.")
		}
		clipByName[clip.Name] = clip
	}
	for _, name := range []string{animation.IdleClip, animation.MoveClip, animation.AttackClip} {
		clip, exists := clipByName[name]
		if !exists {
			return fmt.Errorf("상체 레이어가 참조하는 애니메이션 클립을 glTF에서 찾을 수 없습니다 (%s).", name)
		}
		upper, lower := false, false
		for _, channel := range clip.Channels {
			if channel.Target.Node == nil {
				continue
			}
			if *channel.Target.Node == rootMotionIndex && channel.Target.Path == "translation" {
				continue
			}
			if !animationNodes[*channel.Target.Node] {
				continue
			}
			if upperBodyNodes[*channel.Target.Node] {
				upper = true
			} else {
				lower = true
			}
		}
		if name == animation.AttackClip && !upper {
			return fmt.Errorf("공격 클립에 상체 루트 본 하위의 애니메이션 트랙이 없습니다 (%s).", animation.UpperBodyRoot)
		}
		if (name == animation.IdleClip || name == animation.MoveClip) && !lower {
			return fmt.Errorf("대기·이동 클립에는 상체 루트 본 바깥의 트랙이 필요합니다 (%s).", name)
		}
	}
	return nil
}

// validateRootMotionAnimation binds a planar locomotion curve to one active
// skin joint. The selected translation is sampled by the fixed-step worker and
// removed from Browser animation clips so collision-resolved actor poses remain
// the sole visual root transform.
func validateRootMotionAnimation(asset Asset, animation *AnimationComponent) error {
	if animation == nil || animation.RootMotionNode == "" {
		return nil
	}
	document, err := parseStoredSkeletalGLTF(asset.SkeletalGLTF)
	if err != nil {
		return err
	}
	roots, err := gltfRoots(document)
	if err != nil {
		return err
	}
	active := make(map[int]bool)
	var visit func(int) error
	visit = func(index int) error {
		if index < 0 || index >= len(document.Nodes) {
			return errors.New("glTF 기본 scene node 인덱스가 올바르지 않습니다.")
		}
		if active[index] {
			return nil
		}
		active[index] = true
		for _, child := range document.Nodes[index].Children {
			if err := visit(child); err != nil {
				return err
			}
		}
		return nil
	}
	for _, root := range roots {
		if err := visit(root); err != nil {
			return err
		}
	}
	usedJoints := make(map[int]bool)
	for index, node := range document.Nodes {
		if !active[index] || node.Mesh == nil || node.Skin == nil {
			continue
		}
		if *node.Skin < 0 || *node.Skin >= len(document.Skins) {
			return errors.New("기본 scene의 스켈레탈 skin 인덱스가 올바르지 않습니다.")
		}
		var skin gltfSkinMetadata
		if err := json.Unmarshal(document.Skins[*node.Skin], &skin); err != nil {
			return errors.New("스켈레탈 skin을 읽을 수 없습니다.")
		}
		for _, joint := range skin.Joints {
			if active[joint] {
				usedJoints[joint] = true
			}
		}
	}
	parents := make(map[int]int)
	for parent, node := range document.Nodes {
		for _, child := range node.Children {
			parents[child] = parent
		}
	}
	rootIndex := -1
	for index, node := range document.Nodes {
		if node.Name != animation.RootMotionNode {
			continue
		}
		if rootIndex >= 0 || !active[index] || !usedJoints[index] {
			return fmt.Errorf("루트 모션 본 이름은 기본 scene의 스키닝 메시가 사용하는 고유 joint여야 합니다 (%s).", animation.RootMotionNode)
		}
		rootIndex = index
	}
	if rootIndex < 0 {
		return fmt.Errorf("루트 모션 본을 기본 scene의 스켈레톤에서 찾을 수 없습니다 (%s).", animation.RootMotionNode)
	}
	if !gltfNodeHasIdentityBasis(document.Nodes[rootIndex]) {
		return errors.New("루트 모션 본은 회전·크기 변환이 없어야 합니다.")
	}
	seenAncestors := map[int]bool{rootIndex: true}
	for current := rootIndex; ; {
		parent, exists := parents[current]
		if !exists {
			break
		}
		if seenAncestors[parent] {
			return errors.New("루트 모션 본의 상위 node 계층에 순환 참조가 있습니다.")
		}
		seenAncestors[parent] = true
		if !gltfNodeHasIdentityBasis(document.Nodes[parent]) {
			return errors.New("루트 모션 본의 상위 node는 회전·크기 변환이 없어야 합니다.")
		}
		current = parent
	}

	var move gltfAnimationMetadata
	foundMove := false
	for _, raw := range document.Animations {
		var clip gltfAnimationMetadata
		if err := json.Unmarshal(raw, &clip); err != nil {
			return errors.New("스켈레탈 애니메이션 채널을 읽을 수 없습니다.")
		}
		if clip.Name == animation.MoveClip {
			move, foundMove = clip, true
			break
		}
	}
	if !foundMove {
		return fmt.Errorf("루트 모션 이동 클립을 찾을 수 없습니다 (%s).", animation.MoveClip)
	}
	track := -1
	for index, channel := range move.Channels {
		if channel.Target.Node == nil || *channel.Target.Node != rootIndex || channel.Target.Path != "translation" {
			continue
		}
		if track >= 0 {
			return errors.New("이동 클립의 루트 모션 translation 트랙은 하나여야 합니다.")
		}
		track = index
	}
	if track < 0 {
		return fmt.Errorf("이동 클립에 루트 모션 본의 translation 트랙이 없습니다 (%s).", animation.RootMotionNode)
	}
	sampler := move.Samplers[move.Channels[track].Sampler]
	interpolation := sampler.Interpolation
	if interpolation == "" {
		interpolation = "LINEAR"
	}
	buffers, err := loadGLTFBuffers("", document.Buffers, nil)
	if err != nil {
		return err
	}
	loader := gltfImporter{ctx: context.Background(), doc: document, buffers: buffers}
	values, stride, err := loader.accessorBytes(sampler.Output, 3, 4)
	if err != nil {
		return fmt.Errorf("루트 모션 translation을 읽을 수 없습니다: %w", err)
	}
	baseY := math.NaN()
	for key := 0; key < document.Accessors[sampler.Input].Count; key++ {
		valueKey := key
		if interpolation == "CUBICSPLINE" {
			valueKey = key*3 + 1
		}
		y := float64(math.Float32frombits(binary.LittleEndian.Uint32(values[valueKey*stride+4:])))
		if math.IsNaN(baseY) {
			baseY = y
		} else if math.Abs(y-baseY) > 1e-5 {
			return errors.New("루트 모션 이동 트랙은 수평 translation만 포함해야 합니다.")
		}
		if interpolation == "CUBICSPLINE" {
			for _, tangent := range []int{key * 3, key*3 + 2} {
				value := float64(math.Float32frombits(binary.LittleEndian.Uint32(values[tangent*stride+4:])))
				if math.Abs(value) > 1e-5 {
					return errors.New("루트 모션 이동 트랙의 수직 cubic tangent는 0이어야 합니다.")
				}
			}
		}
	}
	return nil
}

func gltfNodeHasIdentityBasis(node gltfNode) bool {
	const epsilon = 1e-6
	if len(node.Matrix) != 0 {
		if len(node.Matrix) != 16 {
			return false
		}
		for index, value := range node.Matrix {
			want := 0.0
			if index == 0 || index == 5 || index == 10 || index == 15 {
				want = 1
			}
			if index == 12 || index == 13 || index == 14 {
				continue
			}
			if math.Abs(value-want) > epsilon {
				return false
			}
		}
		return true
	}
	if len(node.Rotation) != 0 && (len(node.Rotation) != 4 || math.Abs(node.Rotation[0]) > epsilon || math.Abs(node.Rotation[1]) > epsilon || math.Abs(node.Rotation[2]) > epsilon || math.Abs(math.Abs(node.Rotation[3])-1) > epsilon) {
		return false
	}
	if len(node.Scale) != 0 && (len(node.Scale) != 3 || math.Abs(node.Scale[0]-1) > epsilon || math.Abs(node.Scale[1]-1) > epsilon || math.Abs(node.Scale[2]-1) > epsilon) {
		return false
	}
	return true
}

func validateSelfContainedGLTFResources(document gltfDocument, buffers [][]byte) error {
	if len(document.Buffers) == 0 || len(document.Buffers) != len(buffers) {
		return errors.New("프로젝트 스켈레탈 glTF에는 self-contained 버퍼가 필요합니다.")
	}
	for index, buffer := range document.Buffers {
		if !strings.HasPrefix(strings.ToLower(buffer.URI), "data:") {
			return errors.New("프로젝트 스켈레탈 glTF에는 외부 버퍼가 남을 수 없습니다.")
		}
		decoded, err := decodeGLTFDataURI(buffer.URI)
		if err != nil || len(decoded) < buffer.ByteLength || !slices.Equal(decoded[:buffer.ByteLength], buffers[index]) {
			return errors.New("프로젝트 스켈레탈 glTF의 포함 버퍼가 선언과 일치하지 않습니다.")
		}
	}
	for _, raw := range document.Images {
		var image gltfImageReference
		if json.Unmarshal(raw, &image) != nil || image.URI != "" && image.BufferView != nil || image.URI == "" && image.BufferView == nil {
			return errors.New("프로젝트 스켈레탈 glTF 이미지에는 URI 또는 bufferView 하나만 필요합니다.")
		}
		var contentType string
		var data []byte
		if image.URI != "" {
			if !strings.HasPrefix(strings.ToLower(image.URI), "data:") {
				return errors.New("프로젝트 스켈레탈 glTF에는 외부 이미지가 남을 수 없습니다.")
			}
			var err error
			contentType, data, err = decodeGLTFImageDataURI(image.URI)
			if err != nil {
				return err
			}
		} else {
			if image.MIMEType != "image/png" && image.MIMEType != "image/jpeg" || *image.BufferView < 0 || *image.BufferView >= len(document.BufferViews) {
				return errors.New("프로젝트 스켈레탈 glTF bufferView 이미지 MIME 또는 인덱스가 잘못되었습니다.")
			}
			view := document.BufferViews[*image.BufferView]
			if view.Buffer < 0 || view.Buffer >= len(buffers) || view.ByteOffset < 0 || view.ByteLength <= 0 || view.ByteOffset > len(buffers[view.Buffer]) || view.ByteLength > len(buffers[view.Buffer])-view.ByteOffset {
				return errors.New("프로젝트 스켈레탈 glTF bufferView 이미지 범위가 잘못되었습니다.")
			}
			contentType = image.MIMEType
			data = buffers[view.Buffer][view.ByteOffset : view.ByteOffset+view.ByteLength]
		}
		if !sameImageMIME(contentType, data) {
			return errors.New("프로젝트 스켈레탈 glTF 이미지 MIME과 PNG/JPEG 데이터가 일치하지 않습니다.")
		}
	}
	return nil
}

func decodeGLTFImageDataURI(uri string) (string, []byte, error) {
	comma := strings.IndexByte(uri, ',')
	if comma < 0 || len(uri) < 5 || !strings.EqualFold(uri[:5], "data:") {
		return "", nil, errors.New("glTF 이미지 data URI는 base64 PNG 또는 JPEG여야 합니다.")
	}
	header := strings.Split(strings.ToLower(uri[5:comma]), ";")
	if len(header) != 2 || header[1] != "base64" || header[0] != "image/png" && header[0] != "image/jpeg" {
		return "", nil, errors.New("glTF 이미지 data URI는 PNG/JPEG base64여야 합니다.")
	}
	data, err := base64.StdEncoding.Strict().DecodeString(uri[comma+1:])
	if err != nil || len(data) == 0 || len(data) > maxProjectSkeletalGLTFBytes {
		return "", nil, errors.New("glTF 이미지 data URI의 base64 payload가 잘못되었습니다.")
	}
	return header[0], data, nil
}

func sameImageMIME(contentType string, data []byte) bool {
	detected := strings.ToLower(strings.Split(http.DetectContentType(data), ";")[0])
	return contentType == detected && (contentType == "image/png" || contentType == "image/jpeg")
}

func validateSkeletalAnimationData(ctx context.Context, document gltfDocument, buffers [][]byte) error {
	loader := gltfImporter{ctx: ctx, doc: document, buffers: buffers}
	if err := validateSkeletalSkinData(ctx, document, &loader); err != nil {
		return err
	}
	for animationIndex, raw := range document.Animations {
		var animation gltfAnimationMetadata
		if err := json.Unmarshal(raw, &animation); err != nil {
			return fmt.Errorf("glTF animation %d를 읽을 수 없습니다.", animationIndex+1)
		}
		for _, channel := range animation.Channels {
			sampler := animation.Samplers[channel.Sampler]
			input := document.Accessors[sampler.Input]
			inputBytes, inputStride, err := loader.accessorBytes(sampler.Input, 1, 4)
			if err != nil {
				return fmt.Errorf("애니메이션 ‘%s’ 시간 accessor를 읽을 수 없습니다: %w", animation.Name, err)
			}
			first, previous := 0.0, -1.0
			for key := 0; key < input.Count; key++ {
				if err := ctx.Err(); err != nil {
					return err
				}
				value := float64(math.Float32frombits(binary.LittleEndian.Uint32(inputBytes[key*inputStride:])))
				if !within(value, 0, 600) || value <= previous && key > 0 {
					return fmt.Errorf("애니메이션 ‘%s’ 시간 key는 0~600초에서 엄격히 증가해야 합니다.", animation.Name)
				}
				if key == 0 {
					first = value
				}
				previous = value
			}
			if !within(first, input.Min[0]-1e-6, input.Min[0]+1e-6) || !within(previous, input.Max[0]-1e-6, input.Max[0]+1e-6) {
				return fmt.Errorf("애니메이션 ‘%s’의 시간 min/max metadata가 실제 key와 다릅니다.", animation.Name)
			}
			output := document.Accessors[sampler.Output]
			components := 3
			if channel.Target.Path == "rotation" {
				components = 4
			}
			outputBytes, outputStride, err := loader.accessorBytes(sampler.Output, components, 4)
			if err != nil {
				return fmt.Errorf("애니메이션 ‘%s’ output accessor를 읽을 수 없습니다: %w", animation.Name, err)
			}
			for key := 0; key < output.Count; key++ {
				for component := 0; component < components; component++ {
					value := float64(math.Float32frombits(binary.LittleEndian.Uint32(outputBytes[key*outputStride+component*4:])))
					if !within(value, -1e6, 1e6) {
						return fmt.Errorf("애니메이션 ‘%s’ output 값이 유한한 지원 범위를 벗어납니다.", animation.Name)
					}
				}
			}
		}
	}
	return nil
}

func validateSkeletalSkinData(ctx context.Context, document gltfDocument, loader *gltfImporter) error {
	for nodeIndex, node := range document.Nodes {
		if node.Skin == nil || node.Mesh == nil {
			continue
		}
		skinRaw := document.Skins[*node.Skin]
		var skin gltfSkinMetadata
		if err := json.Unmarshal(skinRaw, &skin); err != nil {
			return errors.New("glTF skin 자료를 읽을 수 없습니다.")
		}
		for _, primitive := range document.Meshes[*node.Mesh].Primitives {
			jointIndex, jointSize := primitive.Attributes["JOINTS_0"], gltfComponentSize(document.Accessors[primitive.Attributes["JOINTS_0"]].ComponentType)
			jointAccessor := document.Accessors[jointIndex]
			jointBytes, jointStride, err := loader.accessorBytes(jointIndex, 4, jointSize)
			if err != nil {
				return fmt.Errorf("glTF node %d JOINTS_0: %w", nodeIndex, err)
			}
			weightIndex, weightAccessor := primitive.Attributes["WEIGHTS_0"], document.Accessors[primitive.Attributes["WEIGHTS_0"]]
			weightSize := gltfComponentSize(weightAccessor.ComponentType)
			weightBytes, weightStride, err := loader.accessorBytes(weightIndex, 4, weightSize)
			if err != nil {
				return fmt.Errorf("glTF node %d WEIGHTS_0: %w", nodeIndex, err)
			}
			for vertex := 0; vertex < jointAccessor.Count; vertex++ {
				if err := ctx.Err(); err != nil {
					return err
				}
				weightTotal := 0.0
				for component := 0; component < 4; component++ {
					var joint uint64
					switch jointAccessor.ComponentType {
					case 5121:
						joint = uint64(jointBytes[vertex*jointStride+component])
					case 5123:
						joint = uint64(binary.LittleEndian.Uint16(jointBytes[vertex*jointStride+component*2:]))
					}
					weight, err := gltfWeightValue(weightBytes[vertex*weightStride+component*weightSize:], weightAccessor.ComponentType)
					if err != nil || !within(weight, 0, 1) || weight > 0 && joint >= uint64(len(skin.Joints)) {
						return fmt.Errorf("glTF node %d의 joint index 또는 weight가 지원 범위를 벗어납니다.", nodeIndex)
					}
					weightTotal += weight
				}
				if !within(weightTotal, .99, 1.01) {
					return fmt.Errorf("glTF node %d vertex %d의 skin weight 합은 1이어야 합니다.", nodeIndex, vertex)
				}
			}
		}
		if skin.InverseBindMatrices != nil {
			index := *skin.InverseBindMatrices
			matrices, stride, err := loader.accessorBytes(index, 16, 4)
			if err != nil {
				return fmt.Errorf("glTF node %d inverse-bind matrix: %w", nodeIndex, err)
			}
			for offset := 0; offset < len(matrices); offset += stride {
				for component := 0; component < 16; component++ {
					value := float64(math.Float32frombits(binary.LittleEndian.Uint32(matrices[offset+component*4:])))
					if !within(value, -1e6, 1e6) {
						return fmt.Errorf("glTF node %d inverse-bind matrix에 비정상 값이 있습니다.", nodeIndex)
					}
				}
			}
		}
	}
	return nil
}

func gltfWeightValue(data []byte, componentType int) (float64, error) {
	switch componentType {
	case 5126:
		return float64(math.Float32frombits(binary.LittleEndian.Uint32(data))), nil
	case 5121:
		return float64(data[0]) / 255, nil
	case 5123:
		return float64(binary.LittleEndian.Uint16(data)) / 65535, nil
	default:
		return 0, errors.New("unsupported weight component type")
	}
}
