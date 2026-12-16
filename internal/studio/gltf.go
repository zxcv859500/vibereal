package studioapp

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const maxGLTFBufferBytes = maxGameFileBytes

type gltfDocument struct {
	Asset struct {
		Version    string          `json:"version"`
		MinVersion json.RawMessage `json:"minVersion"`
	} `json:"asset"`
	Scene              *int              `json:"scene"`
	Scenes             []gltfScene       `json:"scenes"`
	Nodes              []gltfNode        `json:"nodes"`
	Meshes             []gltfMesh        `json:"meshes"`
	Images             []json.RawMessage `json:"images"`
	Animations         []json.RawMessage `json:"animations"`
	Skins              []json.RawMessage `json:"skins"`
	Buffers            []gltfBuffer      `json:"buffers"`
	BufferViews        []gltfView        `json:"bufferViews"`
	Accessors          []gltfAccessor    `json:"accessors"`
	ExtensionsRequired []string          `json:"extensionsRequired"`
}

type gltfScene struct {
	Nodes []int `json:"nodes"`
}
type gltfNode struct {
	Name        string    `json:"name,omitempty"`
	Mesh        *int      `json:"mesh"`
	Skin        *int      `json:"skin"`
	Children    []int     `json:"children"`
	Matrix      []float64 `json:"matrix"`
	Translation []float64 `json:"translation"`
	Rotation    []float64 `json:"rotation"`
	Scale       []float64 `json:"scale"`
}
type gltfMesh struct {
	Primitives []gltfPrimitive `json:"primitives"`
}
type gltfPrimitive struct {
	Attributes map[string]int   `json:"attributes"`
	Indices    *int             `json:"indices"`
	Mode       *int             `json:"mode"`
	Targets    []map[string]int `json:"targets"`
}
type gltfBuffer struct {
	URI        string `json:"uri"`
	ByteLength int    `json:"byteLength"`
}
type gltfView struct {
	Buffer     int `json:"buffer"`
	ByteOffset int `json:"byteOffset"`
	ByteLength int `json:"byteLength"`
	ByteStride int `json:"byteStride"`
}
type gltfAccessor struct {
	BufferView    *int      `json:"bufferView"`
	ByteOffset    int       `json:"byteOffset"`
	ComponentType int       `json:"componentType"`
	Normalized    bool      `json:"normalized"`
	Count         int       `json:"count"`
	Type          string    `json:"type"`
	Sparse        any       `json:"sparse"`
	Min           []float64 `json:"min,omitempty"`
	Max           []float64 `json:"max,omitempty"`
}

type gltfMatrix [16]float64

type gltfImporter struct {
	ctx       context.Context
	doc       gltfDocument
	buffers   [][]byte
	vertices  []float64
	indices   []int
	normals   []float64
	texcoords []float64
	hasNormal bool
	hasUV     bool
	visiting  map[int]bool
	visited   map[int]bool
}

func importGLTFAsset(ctx context.Context, sourcePath, name string) (Mesh, error) {
	return importGLTFAssetWithOptions(ctx, sourcePath, name, false, nil)
}

func importGLTFAssetWithOptions(ctx context.Context, sourcePath, name string, allowSkeletal bool, center *[3]float64) (Mesh, error) {
	ext := strings.ToLower(filepath.Ext(sourcePath))
	raw, err := readSizedFile(sourcePath, maxGLTFBufferBytes)
	if err != nil {
		return Mesh{}, err
	}
	var documentBytes, glbBinary []byte
	switch ext {
	case ".gltf":
		documentBytes = raw
	case ".glb":
		documentBytes, glbBinary, err = decodeGLB(raw)
		if err != nil {
			return Mesh{}, err
		}
	default:
		return Mesh{}, errors.New("OBJ, glTF 또는 GLB 모델을 선택하세요.")
	}
	if !utf8.Valid(documentBytes) {
		return Mesh{}, errors.New("glTF JSON은 UTF-8이어야 합니다.")
	}
	var doc gltfDocument
	if err := json.Unmarshal(documentBytes, &doc); err != nil {
		return Mesh{}, fmt.Errorf("glTF JSON을 읽을 수 없습니다: %w", err)
	}
	if doc.Asset.Version != "2.0" {
		return Mesh{}, errors.New("glTF 2.0 형식만 지원합니다.")
	}
	if len(doc.Asset.MinVersion) != 0 {
		var minVersion string
		if bytes.Equal(bytes.TrimSpace(doc.Asset.MinVersion), []byte("null")) || json.Unmarshal(doc.Asset.MinVersion, &minVersion) != nil || minVersion != "2.0" {
			return Mesh{}, errors.New("glTF 최소 요구 버전이 지원 범위를 벗어납니다.")
		}
	}
	if len(doc.ExtensionsRequired) != 0 {
		return Mesh{}, fmt.Errorf("필수 glTF 확장 %q은 아직 지원하지 않습니다.", doc.ExtensionsRequired[0])
	}
	if !allowSkeletal && (len(doc.Animations) != 0 || len(doc.Skins) != 0) {
		return Mesh{}, errors.New("스켈레톤과 애니메이션이 있는 glTF는 정적 메시로 가져올 수 없습니다.")
	}
	if !allowSkeletal {
		for _, node := range doc.Nodes {
			if node.Skin == nil {
				continue
			}
			return Mesh{}, errors.New("스켈레톤이 연결된 glTF node는 아직 지원하지 않습니다.")
		}
	}
	if len(doc.Meshes) == 0 || len(doc.Meshes) > 4096 || len(doc.Nodes) > 4096 || len(doc.BufferViews) > 8192 || len(doc.Accessors) > 8192 {
		return Mesh{}, errors.New("glTF 메시 또는 노드 수를 확인하세요.")
	}
	if len(doc.Scenes) == 0 && doc.Scene != nil {
		return Mesh{}, errors.New("glTF scene 인덱스에 연결된 scene이 없습니다.")
	}
	loader := &gltfImporter{ctx: ctx, doc: doc, visiting: map[int]bool{}, visited: map[int]bool{}}
	loader.buffers, err = loadGLTFBuffers(sourcePath, doc.Buffers, glbBinary)
	if err != nil {
		return Mesh{}, err
	}
	if len(doc.Nodes) == 0 {
		for index := range doc.Meshes {
			if err := loader.appendMesh(index, gltfIdentity()); err != nil {
				return Mesh{}, err
			}
		}
	} else {
		roots, err := gltfRoots(doc)
		if err != nil {
			return Mesh{}, err
		}
		for _, root := range roots {
			if err := loader.visitNode(root, gltfIdentity(), 0); err != nil {
				return Mesh{}, err
			}
		}
	}
	if len(loader.indices) == 0 || len(loader.vertices) < 9 {
		return Mesh{}, errors.New("glTF에서 표시할 삼각형 메시를 찾을 수 없습니다.")
	}
	// Keep source units (glTF defines linear distances in meters) and Y-up
	// coordinates. Center the transformed scene so authoring placement starts
	// at a predictable origin; reject geometry beyond the project's mesh bounds.
	minimum := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	maximum := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for i := 0; i < len(loader.vertices); i += 3 {
		for axis := range 3 {
			value := loader.vertices[i+axis]
			minimum[axis] = min(minimum[axis], value)
			maximum[axis] = max(maximum[axis], value)
		}
	}
	for axis := range 3 {
		if maximum[axis]-minimum[axis] > 8 {
			return Mesh{}, errors.New("glTF 모델은 중심 기준 각 축의 크기가 8 m 이하여야 합니다.")
		}
		origin := (minimum[axis] + maximum[axis]) / 2
		if center != nil {
			center[axis] = origin
		}
		for i := axis; i < len(loader.vertices); i += 3 {
			loader.vertices[i] -= origin
		}
	}
	mesh := Mesh{Name: name, Vertices: loader.vertices, Indices: loader.indices}
	if loader.hasNormal {
		mesh.Normals = loader.normals
	}
	if loader.hasUV {
		mesh.Texcoords = loader.texcoords
	}
	if err := mesh.validate(); err != nil {
		return Mesh{}, err
	}
	return mesh, nil
}

func decodeGLB(data []byte) ([]byte, []byte, error) {
	if len(data) < 20 || binary.LittleEndian.Uint32(data[:4]) != 0x46546c67 || binary.LittleEndian.Uint32(data[4:8]) != 2 || int(binary.LittleEndian.Uint32(data[8:12])) != len(data) {
		return nil, nil, errors.New("GLB 헤더·버전·파일 크기가 올바르지 않습니다.")
	}
	var document, binaryChunk []byte
	for offset := 12; offset < len(data); {
		if offset+8 > len(data) {
			return nil, nil, errors.New("GLB 청크 헤더가 잘렸습니다.")
		}
		length := int(binary.LittleEndian.Uint32(data[offset : offset+4]))
		kind := binary.LittleEndian.Uint32(data[offset+4 : offset+8])
		offset += 8
		if length < 0 || length%4 != 0 || length > len(data)-offset {
			return nil, nil, errors.New("GLB 청크 길이가 올바르지 않습니다.")
		}
		chunk := data[offset : offset+length]
		offset += length
		switch kind {
		case 0x4e4f534a:
			if document != nil || binaryChunk != nil {
				return nil, nil, errors.New("GLB JSON 청크 위치 또는 개수가 올바르지 않습니다.")
			}
			document = bytes.TrimRight(chunk, " \t\r\n\x00")
		case 0x004e4942:
			if document == nil || binaryChunk != nil {
				return nil, nil, errors.New("GLB BIN 청크 위치 또는 개수가 올바르지 않습니다.")
			}
			binaryChunk = chunk
		default:
			if document == nil {
				return nil, nil, errors.New("GLB JSON 청크가 첫 번째가 아닙니다.")
			}
		}
	}
	if len(document) == 0 {
		return nil, nil, errors.New("GLB에 JSON 청크가 없습니다.")
	}
	return document, binaryChunk, nil
}

func loadGLTFBuffers(sourcePath string, declarations []gltfBuffer, glbBinary []byte) ([][]byte, error) {
	if len(declarations) > 16 {
		return nil, errors.New("glTF 버퍼는 16개까지 지원합니다.")
	}
	buffers := make([][]byte, len(declarations))
	total := 0
	for index, declaration := range declarations {
		if declaration.ByteLength <= 0 || declaration.ByteLength > maxGLTFBufferBytes {
			return nil, errors.New("glTF 버퍼는 1~32 MiB여야 합니다.")
		}
		var data []byte
		var err error
		switch {
		case strings.HasPrefix(declaration.URI, "data:"):
			data, err = decodeGLTFDataURI(declaration.URI)
		case declaration.URI == "" && index == 0 && len(glbBinary) != 0:
			data = glbBinary
		case declaration.URI == "":
			return nil, errors.New("glTF 버퍼 URI가 없고 GLB BIN 청크도 없습니다.")
		default:
			data, err = readGLTFRelativeBuffer(sourcePath, declaration.URI)
		}
		if err != nil {
			return nil, err
		}
		if len(data) < declaration.ByteLength || len(data)-declaration.ByteLength > 3 {
			return nil, errors.New("glTF 버퍼 길이와 선언한 byteLength가 다릅니다.")
		}
		data = data[:declaration.ByteLength]
		total += len(data)
		if total > maxGLTFBufferBytes {
			return nil, errors.New("glTF 버퍼 전체는 32 MiB까지 지원합니다.")
		}
		buffers[index] = data
	}
	if len(declarations) == 0 && len(glbBinary) != 0 {
		return nil, errors.New("GLB BIN 청크에 연결된 버퍼 선언이 없습니다.")
	}
	return buffers, nil
}

func decodeGLTFDataURI(uri string) ([]byte, error) {
	comma := strings.IndexByte(uri, ',')
	if comma < 0 || len(uri) < 5 || !strings.EqualFold(uri[:5], "data:") {
		return nil, errors.New("glTF data URI는 base64 형식이어야 합니다.")
	}
	header := strings.Split(strings.ToLower(uri[5:comma]), ";")
	if len(header) != 2 || header[1] != "base64" || header[0] != "application/octet-stream" && header[0] != "application/gltf-buffer" {
		return nil, errors.New("glTF 버퍼 data URI는 application/octet-stream 또는 application/gltf-buffer base64여야 합니다.")
	}
	data, err := base64.StdEncoding.Strict().DecodeString(uri[comma+1:])
	if err != nil || len(data) > maxGLTFBufferBytes {
		return nil, errors.New("glTF data URI의 base64 버퍼가 올바르지 않습니다.")
	}
	return data, nil
}

func readGLTFRelativeBuffer(sourcePath, uri string) ([]byte, error) {
	parsed, err := url.Parse(uri)
	if err != nil || parsed.IsAbs() || parsed.Host != "" || parsed.RawQuery != "" || parsed.Fragment != "" || strings.Contains(parsed.Path, "\\") || strings.ContainsRune(parsed.Path, '\x00') {
		return nil, errors.New("glTF 버퍼는 선택한 파일 폴더 안의 상대 경로여야 합니다.")
	}
	path := filepath.Clean(filepath.FromSlash(parsed.Path))
	if path == "." || filepath.IsAbs(path) || path == ".." || strings.HasPrefix(path, ".."+string(filepath.Separator)) {
		return nil, errors.New("glTF 버퍼 경로가 선택한 파일 폴더를 벗어납니다.")
	}
	root, err := filepath.EvalSymlinks(filepath.Dir(sourcePath))
	if err != nil {
		return nil, err
	}
	resolved, err := filepath.EvalSymlinks(filepath.Join(filepath.Dir(sourcePath), path))
	if err != nil {
		return nil, err
	}
	relative, err := filepath.Rel(root, resolved)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return nil, errors.New("glTF 버퍼 심볼릭 링크가 선택한 파일 폴더를 벗어납니다.")
	}
	return readSizedFile(resolved, maxGLTFBufferBytes)
}

func gltfRoots(doc gltfDocument) ([]int, error) {
	if len(doc.Scenes) != 0 {
		index := 0
		if doc.Scene != nil {
			index = *doc.Scene
		}
		if index < 0 || index >= len(doc.Scenes) {
			return nil, errors.New("glTF 기본 scene 인덱스가 올바르지 않습니다.")
		}
		return doc.Scenes[index].Nodes, nil
	}
	children := make([]bool, len(doc.Nodes))
	for _, node := range doc.Nodes {
		for _, child := range node.Children {
			if child < 0 || child >= len(doc.Nodes) {
				return nil, errors.New("glTF 자식 node 인덱스가 올바르지 않습니다.")
			}
			children[child] = true
		}
	}
	var roots []int
	for index := range doc.Nodes {
		if !children[index] {
			roots = append(roots, index)
		}
	}
	if len(roots) == 0 {
		return nil, errors.New("glTF node 계층에 순환이 있거나 scene root가 없습니다.")
	}
	return roots, nil
}

func gltfIdentity() gltfMatrix {
	return gltfMatrix{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1}
}

func gltfMultiply(a, b gltfMatrix) gltfMatrix {
	var result gltfMatrix
	for column := range 4 {
		for row := range 4 {
			for k := range 4 {
				result[column*4+row] += a[k*4+row] * b[column*4+k]
			}
		}
	}
	return result
}

func gltfLocalMatrix(node gltfNode) (gltfMatrix, error) {
	if len(node.Matrix) != 0 {
		if len(node.Matrix) != 16 || len(node.Translation) != 0 || len(node.Rotation) != 0 || len(node.Scale) != 0 {
			return gltfMatrix{}, errors.New("glTF node matrix와 TRS 속성을 함께 쓰거나 잘못된 matrix 크기입니다.")
		}
		var matrix gltfMatrix
		copy(matrix[:], node.Matrix)
		for _, value := range matrix {
			if !finite(value) {
				return gltfMatrix{}, errors.New("glTF node matrix에 유한하지 않은 값이 있습니다.")
			}
		}
		if math.Abs(matrix[3])+math.Abs(matrix[7])+math.Abs(matrix[11])+math.Abs(matrix[15]-1) > 1e-12 {
			return gltfMatrix{}, errors.New("glTF node matrix는 affine 변환이어야 합니다.")
		}
		return matrix, nil
	}
	translation := [3]float64{}
	scale := [3]float64{1, 1, 1}
	rotation := [4]float64{0, 0, 0, 1}
	if len(node.Translation) != 0 {
		if len(node.Translation) != 3 {
			return gltfMatrix{}, errors.New("glTF node translation은 세 값이어야 합니다.")
		}
		copy(translation[:], node.Translation)
	}
	if len(node.Scale) != 0 {
		if len(node.Scale) != 3 {
			return gltfMatrix{}, errors.New("glTF node scale은 세 값이어야 합니다.")
		}
		copy(scale[:], node.Scale)
	}
	if len(node.Rotation) != 0 {
		if len(node.Rotation) != 4 {
			return gltfMatrix{}, errors.New("glTF node rotation은 네 값이어야 합니다.")
		}
		copy(rotation[:], node.Rotation)
	}
	for _, value := range translation {
		if !finite(value) {
			return gltfMatrix{}, errors.New("glTF node translation에 유한하지 않은 값이 있습니다.")
		}
	}
	for _, value := range scale {
		if !finite(value) || value == 0 {
			return gltfMatrix{}, errors.New("glTF node scale은 0이 아닌 유한한 값이어야 합니다.")
		}
	}
	length := math.Sqrt(rotation[0]*rotation[0] + rotation[1]*rotation[1] + rotation[2]*rotation[2] + rotation[3]*rotation[3])
	if !finite(length) || length == 0 {
		return gltfMatrix{}, errors.New("glTF node rotation quaternion이 올바르지 않습니다.")
	}
	x, y, z, w := rotation[0]/length, rotation[1]/length, rotation[2]/length, rotation[3]/length
	matrix := gltfIdentity()
	matrix[0], matrix[1], matrix[2] = (1-2*y*y-2*z*z)*scale[0], (2*x*y+2*z*w)*scale[0], (2*x*z-2*y*w)*scale[0]
	matrix[4], matrix[5], matrix[6] = (2*x*y-2*z*w)*scale[1], (1-2*x*x-2*z*z)*scale[1], (2*y*z+2*x*w)*scale[1]
	matrix[8], matrix[9], matrix[10] = (2*x*z+2*y*w)*scale[2], (2*y*z-2*x*w)*scale[2], (1-2*x*x-2*y*y)*scale[2]
	matrix[12], matrix[13], matrix[14] = translation[0], translation[1], translation[2]
	return matrix, nil
}

func (g *gltfImporter) visitNode(index int, parent gltfMatrix, depth int) error {
	if err := g.ctx.Err(); err != nil {
		return err
	}
	if index < 0 || index >= len(g.doc.Nodes) || depth > 64 || g.visiting[index] || g.visited[index] {
		return errors.New("glTF node 인덱스 또는 계층 깊이가 올바르지 않습니다.")
	}
	g.visiting[index] = true
	node := g.doc.Nodes[index]
	local, err := gltfLocalMatrix(node)
	if err != nil {
		return err
	}
	world := gltfMultiply(parent, local)
	if node.Mesh != nil {
		if err := g.appendMesh(*node.Mesh, world); err != nil {
			return err
		}
	}
	for _, child := range node.Children {
		if err := g.visitNode(child, world, depth+1); err != nil {
			return err
		}
	}
	delete(g.visiting, index)
	g.visited[index] = true
	return nil
}

func (g *gltfImporter) appendMesh(index int, transform gltfMatrix) error {
	if index < 0 || index >= len(g.doc.Meshes) {
		return errors.New("glTF mesh 인덱스가 올바르지 않습니다.")
	}
	mesh := g.doc.Meshes[index]
	if len(mesh.Primitives) == 0 {
		return errors.New("glTF mesh에 primitive가 없습니다.")
	}
	for _, primitive := range mesh.Primitives {
		if err := g.ctx.Err(); err != nil {
			return err
		}
		if err := g.appendPrimitive(primitive, transform); err != nil {
			return err
		}
	}
	return nil
}

func (g *gltfImporter) appendPrimitive(primitive gltfPrimitive, transform gltfMatrix) error {
	if len(primitive.Targets) != 0 {
		return errors.New("glTF morph target은 아직 지원하지 않습니다.")
	}
	positionIndex, ok := primitive.Attributes["POSITION"]
	if !ok {
		return errors.New("glTF primitive에 POSITION 속성이 없습니다.")
	}
	positions, err := g.readVectorAccessor(positionIndex, 3, false)
	if err != nil {
		return fmt.Errorf("glTF POSITION: %w", err)
	}
	var normals, texcoords [][]float64
	if index, exists := primitive.Attributes["NORMAL"]; exists {
		normals, err = g.readVectorAccessor(index, 3, false)
		if err != nil || len(normals) != len(positions) {
			return errors.New("glTF NORMAL 속성이 POSITION과 맞지 않습니다.")
		}
	}
	if index, exists := primitive.Attributes["TEXCOORD_0"]; exists {
		texcoords, err = g.readVectorAccessor(index, 2, true)
		if err != nil || len(texcoords) != len(positions) {
			return errors.New("glTF TEXCOORD_0 속성이 POSITION과 맞지 않습니다.")
		}
	}
	indices, err := g.primitiveIndices(primitive, len(positions))
	if err != nil {
		return err
	}
	mode := 4
	if primitive.Mode != nil {
		mode = *primitive.Mode
	}
	triangles, err := gltfTriangles(mode, indices)
	if err != nil {
		return err
	}
	if len(triangles) == 0 {
		return errors.New("glTF primitive에 삼각형이 없습니다.")
	}
	baseVertices, baseTriangles := len(g.vertices)/3, len(g.indices)/3
	remap := make(map[int]int, min(len(triangles), len(positions)))
	primitiveVertices, primitiveIndices := []float64{}, []int{}
	primitiveNormals, primitiveUV := []float64{}, []float64{}
	normalMatrix, err := gltfNormalMatrix(transform)
	if err != nil && len(normals) > 0 {
		return err
	}
	vertexIndex := func(source int) (int, error) {
		if source < 0 || source >= len(positions) {
			return 0, errors.New("glTF index가 POSITION 범위를 벗어납니다.")
		}
		if found, exists := remap[source]; exists {
			return found, nil
		}
		point := gltfTransformPoint(transform, positions[source])
		if !finite(point[0]) || !finite(point[1]) || !finite(point[2]) {
			return 0, errors.New("glTF 정점 변환 결과가 올바르지 않습니다.")
		}
		local := len(primitiveVertices) / 3
		remap[source] = local
		primitiveVertices = append(primitiveVertices, point[:]...)
		if len(normals) > 0 {
			normal := gltfTransformNormal(normalMatrix, normals[source])
			if !finite(normal[0]) || !finite(normal[1]) || !finite(normal[2]) {
				return 0, errors.New("glTF 법선 변환 결과가 올바르지 않습니다.")
			}
			primitiveNormals = append(primitiveNormals, normal[:]...)
		}
		if len(texcoords) > 0 {
			primitiveUV = append(primitiveUV, texcoords[source]...)
		}
		return local, nil
	}
	for i := 0; i < len(triangles); i += 3 {
		if (baseTriangles + len(primitiveIndices)/3) >= 8192 {
			return errors.New("glTF 모델은 삼각형 8,192개까지 지원합니다.")
		}
		var tri [3]int
		for corner := range 3 {
			local, err := vertexIndex(triangles[i+corner])
			if err != nil {
				return err
			}
			tri[corner] = local
		}
		a, b, c := tri[0]*3, tri[1]*3, tri[2]*3
		if gltfTriangleArea(primitiveVertices[a:a+3], primitiveVertices[b:b+3], primitiveVertices[c:c+3]) <= 1e-14 {
			continue
		}
		primitiveIndices = append(primitiveIndices, tri[:]...)
	}
	if baseVertices+len(primitiveVertices)/3 > 4096 {
		return errors.New("glTF 모델은 정점 4,096개까지 지원합니다.")
	}
	if len(primitiveIndices) == 0 {
		return nil
	}
	g.vertices = append(g.vertices, primitiveVertices...)
	for _, index := range primitiveIndices {
		g.indices = append(g.indices, baseVertices+index)
	}
	if len(normals) > 0 {
		if !g.hasNormal {
			g.normals = make([]float64, baseVertices*3)
			g.hasNormal = true
		}
		g.normals = append(g.normals, primitiveNormals...)
	} else if g.hasNormal {
		g.normals = append(g.normals, make([]float64, len(primitiveVertices))...)
	}
	if len(texcoords) > 0 {
		if !g.hasUV {
			g.texcoords = make([]float64, baseVertices*2)
			g.hasUV = true
		}
		g.texcoords = append(g.texcoords, primitiveUV...)
	} else if g.hasUV {
		g.texcoords = append(g.texcoords, make([]float64, len(primitiveVertices)/3*2)...)
	}
	return nil
}

func (g *gltfImporter) primitiveIndices(primitive gltfPrimitive, vertexCount int) ([]int, error) {
	if primitive.Indices == nil {
		indices := make([]int, vertexCount)
		for i := range indices {
			indices[i] = i
		}
		return indices, nil
	}
	accessorIndex := *primitive.Indices
	if accessorIndex < 0 || accessorIndex >= len(g.doc.Accessors) {
		return nil, errors.New("glTF index accessor 인덱스가 올바르지 않습니다.")
	}
	accessor := g.doc.Accessors[accessorIndex]
	if accessor.Type != "SCALAR" || accessor.Normalized || accessor.Count < 3 || accessor.Count > 8192*3 || accessor.Sparse != nil {
		return nil, errors.New("glTF index accessor는 sparse가 아닌 SCALAR 정수여야 합니다.")
	}
	componentSize := gltfComponentSize(accessor.ComponentType)
	if accessor.ComponentType != 5121 && accessor.ComponentType != 5123 && accessor.ComponentType != 5125 || componentSize == 0 {
		return nil, errors.New("glTF index는 unsigned byte, short 또는 int여야 합니다.")
	}
	data, stride, err := g.accessorBytes(accessorIndex, 1, componentSize)
	if err != nil {
		return nil, err
	}
	indices := make([]int, accessor.Count)
	for i := range indices {
		if err := g.ctx.Err(); err != nil {
			return nil, err
		}
		value, err := gltfUnsigned(data[i*stride:], accessor.ComponentType)
		if err != nil || value >= uint64(vertexCount) {
			return nil, errors.New("glTF face index가 POSITION 범위를 벗어납니다.")
		}
		indices[i] = int(value)
	}
	return indices, nil
}

func gltfTriangles(mode int, indices []int) ([]int, error) {
	if len(indices) > 8192*3 {
		return nil, errors.New("glTF primitive 인덱스 수가 한도를 넘습니다.")
	}
	var triangles []int
	switch mode {
	case 4:
		if len(indices)%3 != 0 {
			return nil, errors.New("glTF TRIANGLES 인덱스 수는 3의 배수여야 합니다.")
		}
		triangles = append(triangles, indices...)
	case 5:
		for i := 2; i < len(indices); i++ {
			if i%2 == 0 {
				triangles = append(triangles, indices[i-2], indices[i-1], indices[i])
			} else {
				triangles = append(triangles, indices[i-1], indices[i-2], indices[i])
			}
		}
	case 6:
		for i := 2; i < len(indices); i++ {
			triangles = append(triangles, indices[0], indices[i-1], indices[i])
		}
	default:
		return nil, errors.New("glTF 점·선 primitive는 지원하지 않습니다.")
	}
	if len(triangles)/3 > 8192 {
		return nil, errors.New("glTF 모델은 삼각형 8,192개까지 지원합니다.")
	}
	return triangles, nil
}

func (g *gltfImporter) readVectorAccessor(index, components int, allowNormalizedInteger bool) ([][]float64, error) {
	if index < 0 || index >= len(g.doc.Accessors) {
		return nil, errors.New("accessor 인덱스가 올바르지 않습니다.")
	}
	accessor := g.doc.Accessors[index]
	if accessor.Count < 1 || accessor.Count > 4096 || accessor.Sparse != nil || accessor.Normalized && (!allowNormalizedInteger || accessor.ComponentType == 5126) {
		return nil, errors.New("accessor count·sparse·normalized 속성이 지원 범위를 벗어납니다.")
	}
	expectedType := map[int]string{2: "VEC2", 3: "VEC3"}[components]
	if accessor.Type != expectedType {
		return nil, fmt.Errorf("%s accessor가 필요합니다.", expectedType)
	}
	componentSize := gltfComponentSize(accessor.ComponentType)
	if componentSize == 0 || accessor.ComponentType != 5126 && !(allowNormalizedInteger && accessor.Normalized && (accessor.ComponentType == 5121 || accessor.ComponentType == 5123)) {
		return nil, errors.New("accessor componentType이 지원 범위를 벗어납니다.")
	}
	data, stride, err := g.accessorBytes(index, components, componentSize)
	if err != nil {
		return nil, err
	}
	values := make([][]float64, accessor.Count)
	for i := range values {
		if err := g.ctx.Err(); err != nil {
			return nil, err
		}
		values[i] = make([]float64, components)
		for c := range components {
			switch accessor.ComponentType {
			case 5126:
				bits := binary.LittleEndian.Uint32(data[i*stride+c*4:])
				values[i][c] = float64(math.Float32frombits(bits))
			case 5121:
				values[i][c] = float64(data[i*stride+c]) / 255
			case 5123:
				values[i][c] = float64(binary.LittleEndian.Uint16(data[i*stride+c*2:])) / 65535
			}
			if !finite(values[i][c]) {
				return nil, errors.New("accessor에 유한하지 않은 값이 있습니다.")
			}
		}
	}
	return values, nil
}

func (g *gltfImporter) accessorBytes(index, components, componentSize int) ([]byte, int, error) {
	accessor := g.doc.Accessors[index]
	if accessor.BufferView == nil || accessor.ByteOffset < 0 || *accessor.BufferView < 0 || *accessor.BufferView >= len(g.doc.BufferViews) {
		return nil, 0, errors.New("accessor에는 유효한 bufferView와 byteOffset이 필요합니다.")
	}
	view := g.doc.BufferViews[*accessor.BufferView]
	if view.Buffer < 0 || view.Buffer >= len(g.buffers) || view.ByteOffset < 0 || view.ByteLength < 0 || view.ByteStride < 0 {
		return nil, 0, errors.New("bufferView 인덱스 또는 범위가 올바르지 않습니다.")
	}
	buffer := g.buffers[view.Buffer]
	if view.ByteOffset > len(buffer) || view.ByteLength > len(buffer)-view.ByteOffset {
		return nil, 0, errors.New("bufferView가 버퍼 범위를 벗어납니다.")
	}
	elementSize := components * componentSize
	stride := view.ByteStride
	if stride == 0 {
		stride = elementSize
	}
	if stride < elementSize || stride > 252 || stride%componentSize != 0 || view.ByteStride != 0 && stride%4 != 0 || (view.ByteOffset+accessor.ByteOffset)%componentSize != 0 {
		return nil, 0, errors.New("bufferView stride 또는 accessor 정렬이 올바르지 않습니다.")
	}
	maxInt := int(^uint(0) >> 1)
	if accessor.Count < 1 || accessor.ByteOffset > maxInt-elementSize || accessor.Count-1 > (maxInt-accessor.ByteOffset-elementSize)/stride {
		return nil, 0, errors.New("accessor 크기가 올바르지 않습니다.")
	}
	end := accessor.ByteOffset + (accessor.Count-1)*stride + elementSize
	if end > view.ByteLength {
		return nil, 0, errors.New("accessor가 bufferView 범위를 벗어납니다.")
	}
	start := view.ByteOffset + accessor.ByteOffset
	return buffer[start : view.ByteOffset+end], stride, nil
}

func gltfComponentSize(componentType int) int {
	switch componentType {
	case 5121:
		return 1
	case 5123:
		return 2
	case 5125, 5126:
		return 4
	default:
		return 0
	}
}

func gltfUnsigned(data []byte, componentType int) (uint64, error) {
	switch componentType {
	case 5121:
		return uint64(data[0]), nil
	case 5123:
		return uint64(binary.LittleEndian.Uint16(data)), nil
	case 5125:
		return uint64(binary.LittleEndian.Uint32(data)), nil
	default:
		return 0, errors.New("지원하지 않는 unsigned componentType입니다.")
	}
}

func gltfTransformPoint(matrix gltfMatrix, position []float64) [3]float64 {
	return [3]float64{
		matrix[0]*position[0] + matrix[4]*position[1] + matrix[8]*position[2] + matrix[12],
		matrix[1]*position[0] + matrix[5]*position[1] + matrix[9]*position[2] + matrix[13],
		matrix[2]*position[0] + matrix[6]*position[1] + matrix[10]*position[2] + matrix[14],
	}
}

func gltfNormalMatrix(matrix gltfMatrix) ([9]float64, error) {
	a, b, c := matrix[0], matrix[4], matrix[8]
	d, e, f := matrix[1], matrix[5], matrix[9]
	g, h, i := matrix[2], matrix[6], matrix[10]
	determinant := a*(e*i-f*h) - b*(d*i-f*g) + c*(d*h-e*g)
	if !finite(determinant) || math.Abs(determinant) < 1e-15 {
		return [9]float64{}, errors.New("법선이 있는 glTF node에는 역행렬 가능한 변환이 필요합니다.")
	}
	return [9]float64{
		(e*i - f*h) / determinant, (f*g - d*i) / determinant, (d*h - e*g) / determinant,
		(c*h - b*i) / determinant, (a*i - c*g) / determinant, (b*g - a*h) / determinant,
		(b*f - c*e) / determinant, (c*d - a*f) / determinant, (a*e - b*d) / determinant,
	}, nil
}

func gltfTransformNormal(matrix [9]float64, normal []float64) [3]float64 {
	x := matrix[0]*normal[0] + matrix[1]*normal[1] + matrix[2]*normal[2]
	y := matrix[3]*normal[0] + matrix[4]*normal[1] + matrix[5]*normal[2]
	z := matrix[6]*normal[0] + matrix[7]*normal[1] + matrix[8]*normal[2]
	length := math.Sqrt(x*x + y*y + z*z)
	if length == 0 {
		return [3]float64{math.NaN(), 0, 0}
	}
	return [3]float64{x / length, y / length, z / length}
}

func gltfTriangleArea(a, b, c []float64) float64 {
	ax, ay, az := b[0]-a[0], b[1]-a[1], b[2]-a[2]
	bx, by, bz := c[0]-a[0], c[1]-a[1], c[2]-a[2]
	return math.Hypot(math.Hypot(ay*bz-az*by, az*bx-ax*bz), ax*by-ay*bx)
}

func finite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}
