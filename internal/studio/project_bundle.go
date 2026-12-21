package studioapp

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"vibereal.studio/editor/internal/gameidentity"
	"vibereal.studio/editor/internal/gamerelease"
)

const (
	projectBundleFormatVersion = 1
	projectBundleMaxBytes      = maxGameFileBytes + (2 << 20)
	projectBundleMaxFiles      = 4096
)

type projectBundleEntry struct {
	ID           string   `json:"id"`
	Path         string   `json:"path"`
	Bytes        int64    `json:"bytes"`
	SHA256       string   `json:"sha256"`
	Name         string   `json:"name,omitempty"`
	SourceName   string   `json:"sourceName,omitempty"`
	Tags         []string `json:"tags,omitempty"`
	License      string   `json:"license,omitempty"`
	SourceURL    string   `json:"sourceUrl,omitempty"`
	Creator      string   `json:"creator,omitempty"`
	CreationTool string   `json:"creationTool,omitempty"`
}

type projectBundleManifest struct {
	FormatVersion        int                    `json:"formatVersion"`
	AssetMetadataVersion int                    `json:"assetMetadataVersion,omitempty"`
	Project              json.RawMessage        `json:"project"`
	Identity             *gameidentity.Settings `json:"identity,omitempty"`
	Release              *gamerelease.Settings  `json:"release,omitempty"`
	Levels               []projectBundleEntry   `json:"levels"`
	Assets               []projectBundleEntry   `json:"assets"`
	Sources              []projectBundleEntry   `json:"sources,omitempty"`
}

type projectBundleFile struct {
	name string
	data []byte
}

const (
	projectAssetBundleFolderMaxBytes = 160
	projectAssetBundleFolderMaxDepth = 4
)

func validateProjectAssetBundleFolder(folder string) error {
	if folder == "" {
		return nil
	}
	if len(folder) > projectAssetBundleFolderMaxBytes || strings.Contains(folder, `\`) {
		return errors.New("에셋 저장 폴더는 프로젝트 안의 상대 경로여야 합니다.")
	}
	parts := strings.Split(folder, "/")
	if len(parts) > projectAssetBundleFolderMaxDepth {
		return fmt.Errorf("에셋 저장 폴더는 최대 %d단계까지 지원합니다.", projectAssetBundleFolderMaxDepth)
	}
	for _, part := range parts {
		if part == "" || part == "." || part == ".." || strings.TrimSpace(part) != part || !validName(part) || strings.HasSuffix(part, ".") {
			return errors.New("에셋 저장 폴더의 이름을 확인하세요.")
		}
		for _, r := range part {
			if unicode.IsControl(r) || strings.ContainsRune(`<>:"|?*`, r) {
				return errors.New("에셋 저장 폴더에는 운영체제에서 사용할 수 없는 문자가 있습니다.")
			}
		}
		device := strings.ToUpper(strings.SplitN(part, ".", 2)[0])
		switch device {
		case "CON", "PRN", "AUX", "NUL", "COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9", "LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
			return errors.New("에셋 저장 폴더 이름은 Windows 예약 장치 이름일 수 없습니다.")
		case "COM¹", "COM²", "COM³", "LPT¹", "LPT²", "LPT³":
			return errors.New("에셋 저장 폴더 이름은 Windows 예약 장치 이름일 수 없습니다.")
		}
	}
	return nil
}

func projectAssetBundlePath(asset Asset) string {
	if asset.BundleFolder == "" {
		return "assets/" + asset.ID + ".json"
	}
	return "assets/" + asset.BundleFolder + "/" + asset.ID + ".json"
}

func projectAssetSourceBundlePath(id, folder string) string {
	if folder == "" {
		return "sources/" + id + ".obj"
	}
	return "sources/" + folder + "/" + id + ".obj"
}

func foldedProjectAssetPath(value string) string {
	return norm.NFC.String(foldUnicodeCaseless(norm.NFC.String(value)))
}

// Case-insensitive and normalization-insensitive filesystems can merge distinct
// authored folders while saving a project directory. Keep one spelling for
// every shared folder prefix, reject file paths that block new directories, and
// leave legacy default-only file-name handling unchanged.
func validateProjectAssetBundlePathCollisions(assets []Asset, sources map[string]string) error {
	directorySpellings := make(map[string]string)
	type fileSpelling struct {
		path       string
		nonDefault bool
	}
	fileSpellings := make(map[string]fileSpelling, len(assets)+len(sources))
	assetByID := make(map[string]Asset, len(assets))
	addDirectoryPrefixes := func(root, folder string) error {
		if folder == "" {
			return nil
		}
		parts := strings.Split(folder, "/")
		for i := range parts {
			spelling := root + "/" + strings.Join(parts[:i+1], "/")
			key := foldedProjectAssetPath(spelling)
			if previous, exists := directorySpellings[key]; exists && previous != spelling {
				return errors.New("대소문자 또는 Unicode 정규화 차이로 충돌하는 에셋 저장 폴더가 있습니다.")
			}
			directorySpellings[key] = spelling
		}
		return nil
	}
	addFilePath := func(spelling string, nonDefault bool) error {
		key := foldedProjectAssetPath(spelling)
		if previous, exists := fileSpellings[key]; exists && previous.path != spelling && (previous.nonDefault || nonDefault) {
			return errors.New("대소문자 또는 Unicode 정규화 차이로 충돌하는 에셋 파일 경로가 있습니다.")
		}
		if _, exists := fileSpellings[key]; !exists || nonDefault {
			fileSpellings[key] = fileSpelling{path: spelling, nonDefault: nonDefault}
		}
		return nil
	}
	for _, asset := range assets {
		assetByID[asset.ID] = asset
		if err := addDirectoryPrefixes("assets", asset.BundleFolder); err != nil {
			return err
		}
		if err := addFilePath(projectAssetBundlePath(asset), asset.BundleFolder != ""); err != nil {
			return err
		}
	}
	for id := range sources {
		asset, exists := assetByID[id]
		if !exists {
			continue
		}
		if err := addDirectoryPrefixes("sources", asset.BundleFolder); err != nil {
			return err
		}
		if err := addFilePath(projectAssetSourceBundlePath(id, asset.BundleFolder), asset.BundleFolder != ""); err != nil {
			return err
		}
	}
	for key := range directorySpellings {
		if _, exists := fileSpellings[key]; exists {
			return errors.New("에셋 파일 경로가 다른 에셋 저장 폴더와 충돌합니다.")
		}
	}
	return nil
}

// encodeProjectBundle writes a portable project archive with independent level,
// imported asset and optional original OBJ source records. The archive excludes editor caches.
func encodeProjectBundle(raw json.RawMessage) ([]byte, error) {
	files, err := encodeProjectBundleFiles(raw)
	if err != nil {
		return nil, err
	}
	var archive bytes.Buffer
	writer := zip.NewWriter(&archive)
	for _, file := range files {
		header := &zip.FileHeader{Name: file.name, Method: zip.Deflate, Modified: time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)}
		entry, err := writer.CreateHeader(header)
		if err != nil {
			_ = writer.Close()
			return nil, err
		}
		if _, err := entry.Write(file.data); err != nil {
			_ = writer.Close()
			return nil, err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	if archive.Len() > projectBundleMaxBytes {
		return nil, fmt.Errorf("휴대용 프로젝트는 %d MiB까지 지원합니다.", projectBundleMaxBytes>>20)
	}
	return archive.Bytes(), nil
}

func encodeProjectBundleFiles(raw json.RawMessage) ([]projectBundleFile, error) {
	if len(raw) == 0 || len(raw) > maxGameFileBytes {
		return nil, errors.New("프로젝트 파일은 32 MiB까지 지원합니다.")
	}
	project, err := parseProject(raw)
	if err != nil {
		return nil, err
	}
	project = project.editable()
	project.Version = max(project.Version, 3)
	project.promoteVersion()
	if err := project.validate(); err != nil {
		return nil, err
	}
	core, err := project.marshalProjectCore()
	if err != nil {
		return nil, err
	}
	fields, err := objectFields(core)
	if err != nil {
		return nil, err
	}
	delete(fields, "levels")
	delete(fields, "assets")
	delete(fields, "assetSources")
	metadata, err := json.Marshal(fields)
	if err != nil {
		return nil, err
	}
	manifest := projectBundleManifest{
		FormatVersion:        projectBundleFormatVersion,
		AssetMetadataVersion: 1,
		Project:              metadata,
		Identity:             gameidentity.CloneSettings(project.Identity),
		Release:              gamerelease.Clone(project.Release),
		Levels:               make([]projectBundleEntry, 0, len(project.Levels)),
		Assets:               make([]projectBundleEntry, 0, len(project.Assets)),
		Sources:              make([]projectBundleEntry, 0, len(project.AssetSources)),
	}
	files := make([]projectBundleFile, 0, len(project.Levels)+len(project.Assets)+len(project.AssetSources)+1)
	for _, level := range project.Levels {
		data, err := json.Marshal(level)
		if err != nil {
			return nil, err
		}
		name := "levels/" + level.ID + ".json"
		manifest.Levels = append(manifest.Levels, projectBundleRecord(level.ID, name, data))
		files = append(files, projectBundleFile{name: name, data: data})
	}
	for _, asset := range project.Assets {
		data, err := json.Marshal(asset)
		if err != nil {
			return nil, err
		}
		name := projectAssetBundlePath(asset)
		record := projectBundleRecord(asset.ID, name, data)
		record.Name = asset.Name
		record.Tags = append([]string(nil), asset.Tags...)
		record.License, record.SourceURL, record.Creator, record.CreationTool = asset.License, asset.SourceURL, asset.Creator, asset.CreationTool
		if asset.assetKind() == "mesh" {
			record.SourceName = asset.Model.Name
		}
		manifest.Assets = append(manifest.Assets, record)
		files = append(files, projectBundleFile{name: name, data: data})
	}
	sourceIDs := make([]string, 0, len(project.AssetSources))
	for id := range project.AssetSources {
		sourceIDs = append(sourceIDs, id)
	}
	sort.Strings(sourceIDs)
	for _, id := range sourceIDs {
		assetIndex := project.assetPosition(id)
		if assetIndex < 0 {
			return nil, errors.New("OBJ 원본을 보관할 프로젝트 에셋을 찾을 수 없습니다.")
		}
		name := projectAssetSourceBundlePath(id, project.Assets[assetIndex].BundleFolder)
		data := []byte(project.AssetSources[id])
		manifest.Sources = append(manifest.Sources, projectBundleRecord(id, name, data))
		files = append(files, projectBundleFile{name: name, data: data})
	}
	if len(files)+1 > projectBundleMaxFiles {
		return nil, errors.New("프로젝트 폴더에 레벨과 에셋 파일이 너무 많습니다.")
	}
	manifestData, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, err
	}
	files = append(files, projectBundleFile{name: "manifest.json", data: manifestData})
	sort.Slice(files, func(i, j int) bool { return files[i].name < files[j].name })
	var total int64
	for _, file := range files {
		if len(file.data) > maxGameFileBytes || total+int64(len(file.data)) > projectBundleMaxBytes {
			return nil, errors.New("휴대용 프로젝트의 파일 크기가 한도를 넘습니다.")
		}
		total += int64(len(file.data))
	}
	return files, nil
}

func projectBundleRecord(id, name string, data []byte) projectBundleEntry {
	digest := sha256.Sum256(data)
	return projectBundleEntry{ID: id, Path: name, Bytes: int64(len(data)), SHA256: hex.EncodeToString(digest[:])}
}

// decodeProjectBundle accepts the new archive format and leaves existing JSON
// projects untouched for backward-compatible opening.
func decodeProjectBundle(data []byte) (json.RawMessage, error) {
	if !isProjectBundle(data) {
		if len(data) > maxGameFileBytes {
			return nil, errors.New("프로젝트 파일은 32 MiB까지 지원합니다.")
		}
		return json.RawMessage(bytes.Clone(data)), nil
	}
	files, err := readProjectBundleArchive(data)
	if err != nil {
		return nil, err
	}
	return decodeProjectBundleFiles(files)
}

func readProjectBundleArchive(data []byte) (map[string][]byte, error) {
	if len(data) > projectBundleMaxBytes {
		return nil, fmt.Errorf("휴대용 프로젝트는 %d MiB까지 지원합니다.", projectBundleMaxBytes>>20)
	}
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, errors.New("휴대용 프로젝트 압축 파일을 읽지 못했습니다.")
	}
	if len(reader.File) == 0 || len(reader.File) > projectBundleMaxFiles {
		return nil, errors.New("휴대용 프로젝트 파일 목록을 확인하세요.")
	}
	files := make(map[string][]byte, len(reader.File))
	var total uint64
	for _, file := range reader.File {
		name := file.Name
		if name == "" || name == "." || name == ".." || strings.Contains(name, "\\") || path.Clean(name) != name || strings.HasPrefix(name, "/") || strings.HasPrefix(name, "../") || strings.HasSuffix(name, "/") {
			return nil, errors.New("휴대용 프로젝트에 잘못된 경로가 있습니다.")
		}
		if _, exists := files[name]; exists {
			return nil, errors.New("휴대용 프로젝트에 중복 파일이 있습니다.")
		}
		if file.UncompressedSize64 > uint64(maxGameFileBytes) || total+file.UncompressedSize64 > uint64(projectBundleMaxBytes) {
			return nil, errors.New("휴대용 프로젝트의 압축 해제 크기가 한도를 넘습니다.")
		}
		total += file.UncompressedSize64
		opened, err := file.Open()
		if err != nil {
			return nil, errors.New("휴대용 프로젝트 파일을 열지 못했습니다.")
		}
		content, readErr := io.ReadAll(io.LimitReader(opened, int64(maxGameFileBytes)+1))
		closeErr := opened.Close()
		if readErr != nil || closeErr != nil || len(content) > maxGameFileBytes || uint64(len(content)) != file.UncompressedSize64 {
			return nil, fmt.Errorf("휴대용 프로젝트의 %s 파일이 손상되었거나 크기가 너무 큽니다.", name)
		}
		files[name] = content
	}
	return files, nil
}

func decodeProjectBundleFiles(files map[string][]byte) (json.RawMessage, error) {
	if len(files) == 0 || len(files) > projectBundleMaxFiles {
		return nil, errors.New("휴대용 프로젝트 파일 목록을 확인하세요.")
	}
	var total int64
	for _, content := range files {
		if len(content) > maxGameFileBytes || total+int64(len(content)) > projectBundleMaxBytes {
			return nil, errors.New("휴대용 프로젝트의 압축 해제 크기가 한도를 넘습니다.")
		}
		total += int64(len(content))
	}
	manifestData, ok := files["manifest.json"]
	if !ok {
		return nil, errors.New("휴대용 프로젝트 manifest.json이 없습니다.")
	}
	manifest, err := parseProjectBundleManifest(manifestData)
	if err != nil {
		return nil, err
	}
	coreFields, err := objectFields(manifest.Project)
	if err != nil {
		return nil, errors.New("휴대용 프로젝트의 프로젝트 설명을 읽지 못했습니다.")
	}
	if _, ok := coreFields["levels"]; ok {
		return nil, errors.New("휴대용 프로젝트 설명에 분리된 레벨이 중복되어 있습니다.")
	}
	if _, ok := coreFields["assets"]; ok {
		return nil, errors.New("휴대용 프로젝트 설명에 분리된 에셋이 중복되어 있습니다.")
	}
	if _, ok := coreFields["assetSources"]; ok {
		return nil, errors.New("휴대용 프로젝트 설명에 분리된 OBJ 원본 인덱스가 중복되어 있습니다.")
	}
	levels, err := readProjectBundleEntries(files, manifest.Levels, "levels")
	if err != nil {
		return nil, err
	}
	assets, err := readProjectBundleEntries(files, manifest.Assets, "assets")
	if err != nil {
		return nil, err
	}
	assetFolders := make(map[string]string, len(assets))
	for i, rawAsset := range assets {
		var asset Asset
		if err := json.Unmarshal(rawAsset, &asset); err != nil || projectAssetBundlePath(asset) != manifest.Assets[i].Path {
			return nil, fmt.Errorf("휴대용 프로젝트의 에셋 %s 경로와 저장 폴더가 일치하지 않습니다.", manifest.Assets[i].ID)
		}
		if !projectBundleAssetTagsMatch(asset, manifest.Assets[i]) || manifest.AssetMetadataVersion > 0 && !projectBundleAssetProvenanceMatches(asset, manifest.Assets[i]) {
			return nil, fmt.Errorf("휴대용 프로젝트의 에셋 %s 메타데이터 인덱스가 저장 데이터와 다릅니다.", manifest.Assets[i].ID)
		}
		assetFolders[asset.ID] = asset.BundleFolder
	}
	sources, err := readProjectBundleSources(files, manifest.Sources)
	if err != nil {
		return nil, err
	}
	for _, source := range manifest.Sources {
		folder, exists := assetFolders[source.ID]
		if !exists || projectAssetSourceBundlePath(source.ID, folder) != source.Path {
			return nil, fmt.Errorf("휴대용 프로젝트의 sources/%s.obj 경로가 에셋과 일치하지 않습니다.", source.ID)
		}
	}
	expected := map[string]bool{"manifest.json": true}
	for _, entry := range manifest.Levels {
		expected[entry.Path] = true
	}
	for _, entry := range manifest.Assets {
		expected[entry.Path] = true
	}
	for _, entry := range manifest.Sources {
		expected[entry.Path] = true
	}
	if len(expected) != len(files) {
		return nil, errors.New("휴대용 프로젝트에 설명되지 않은 파일이 있습니다.")
	}
	for name := range files {
		if !expected[name] {
			return nil, errors.New("휴대용 프로젝트에 설명되지 않은 파일이 있습니다.")
		}
	}
	coreFields["levels"], _ = json.Marshal(levels)
	coreFields["assets"], _ = json.Marshal(assets)
	if len(sources) != 0 {
		coreFields["assetSources"], _ = json.Marshal(sources)
	}
	core, err := json.Marshal(coreFields)
	if err != nil {
		return nil, err
	}
	project := GameProject{}
	if err := json.Unmarshal(core, &project); err != nil {
		return nil, err
	}
	project.Identity = gameidentity.CloneSettings(manifest.Identity)
	project.Release = gamerelease.Clone(manifest.Release)
	if err := project.validate(); err != nil {
		return nil, err
	}
	portable, err := project.portable()
	if err != nil {
		return nil, err
	}
	return portable, nil
}

func isProjectBundle(data []byte) bool {
	return len(data) >= 4 && data[0] == 'P' && data[1] == 'K' && (data[2] == 3 || data[2] == 5 || data[2] == 7)
}

func parseProjectBundleManifest(data []byte) (projectBundleManifest, error) {
	var manifest projectBundleManifest
	fields, err := objectFields(data)
	if err != nil {
		return manifest, errors.New("휴대용 프로젝트 manifest.json을 읽지 못했습니다.")
	}
	for name := range fields {
		switch name {
		case "formatVersion", "assetMetadataVersion", "project", "identity", "release", "levels", "assets", "sources":
		default:
			return manifest, fmt.Errorf("manifest.json의 알 수 없는 속성 %q를 제거하세요.", name)
		}
	}
	if err := decodeRequired(data, &manifest, "formatVersion", "project", "levels", "assets"); err != nil {
		return manifest, errors.New("휴대용 프로젝트 manifest.json 속성을 확인하세요.")
	}
	if rawSources, present := fields["sources"]; present && bytes.Equal(bytes.TrimSpace(rawSources), []byte("null")) {
		return manifest, errors.New("휴대용 프로젝트의 sources 목록은 null일 수 없습니다.")
	}
	if rawMetadataVersion, present := fields["assetMetadataVersion"]; present && bytes.Equal(bytes.TrimSpace(rawMetadataVersion), []byte("null")) {
		return manifest, errors.New("휴대용 프로젝트의 assetMetadataVersion은 null일 수 없습니다.")
	}
	if manifest.FormatVersion != projectBundleFormatVersion || manifest.AssetMetadataVersion < 0 || manifest.AssetMetadataVersion > 1 || len(manifest.Project) == 0 || len(manifest.Levels) == 0 {
		return manifest, errors.New("휴대용 프로젝트 형식 또는 레벨 목록을 확인하세요.")
	}
	if len(manifest.Levels)+len(manifest.Assets)+len(manifest.Sources)+1 > projectBundleMaxFiles {
		return manifest, errors.New("휴대용 프로젝트 파일 목록이 너무 큽니다.")
	}
	return manifest, nil
}

func projectBundleAssetTagsMatch(asset Asset, entry projectBundleEntry) bool {
	return slices.Equal(asset.Tags, entry.Tags)
}

func projectBundleAssetProvenanceMatches(asset Asset, entry projectBundleEntry) bool {
	return asset.License == entry.License && asset.SourceURL == entry.SourceURL && asset.Creator == entry.Creator && asset.CreationTool == entry.CreationTool
}

func readProjectBundleEntries(files map[string][]byte, entries []projectBundleEntry, folder string) ([]json.RawMessage, error) {
	if err := validateProjectBundleEntries(entries, folder); err != nil {
		return nil, err
	}
	result := make([]json.RawMessage, 0, len(entries))
	for _, entry := range entries {
		content, ok := files[entry.Path]
		if !ok {
			return nil, fmt.Errorf("휴대용 프로젝트의 %s 파일이 없습니다.", entry.Path)
		}
		if int64(len(content)) != entry.Bytes {
			return nil, fmt.Errorf("휴대용 프로젝트의 %s 파일 크기가 달라 손상되었습니다.", entry.Path)
		}
		digest := sha256.Sum256(content)
		if hex.EncodeToString(digest[:]) != entry.SHA256 {
			return nil, fmt.Errorf("휴대용 프로젝트의 %s 파일이 손상되었습니다.", entry.Path)
		}
		var value any
		if err := json.Unmarshal(content, &value); err != nil {
			return nil, fmt.Errorf("휴대용 프로젝트의 %s JSON을 읽지 못했습니다.", entry.Path)
		}
		result = append(result, json.RawMessage(bytes.Clone(content)))
	}
	return result, nil
}

func validateProjectBundleEntries(entries []projectBundleEntry, folder string) error {
	ids := make(map[string]bool, len(entries))
	paths := make(map[string]bool, len(entries))
	for _, entry := range entries {
		if !idPattern.MatchString(entry.ID) || ids[entry.ID] || paths[entry.Path] || !validProjectBundleEntryPath(entry.Path, folder, entry.ID, ".json") || entry.Bytes < 1 || len(entry.SHA256) != sha256.Size*2 || (entry.Name != "" && !validName(entry.Name)) || (entry.SourceName != "" && !validName(entry.SourceName)) {
			return errors.New("휴대용 프로젝트의 레벨·에셋 인덱스를 확인하세요.")
		}
		if tags, err := normalizeProjectAssetTags(entry.Tags); err != nil || !slices.Equal(tags, entry.Tags) {
			return errors.New("휴대용 프로젝트의 에셋 태그 인덱스를 확인하세요.")
		}
		metadata, err := normalizeProjectAssetProvenance(projectAssetProvenance{License: entry.License, SourceURL: entry.SourceURL, Creator: entry.Creator, CreationTool: entry.CreationTool})
		if err != nil || metadata.License != entry.License || metadata.SourceURL != entry.SourceURL || metadata.Creator != entry.Creator || metadata.CreationTool != entry.CreationTool {
			return errors.New("휴대용 프로젝트의 에셋 출처 메타데이터 인덱스를 확인하세요.")
		}
		if _, err := hex.DecodeString(entry.SHA256); err != nil || strings.ToLower(entry.SHA256) != entry.SHA256 {
			return errors.New("휴대용 프로젝트의 파일 해시를 확인하세요.")
		}
		ids[entry.ID], paths[entry.Path] = true, true
	}
	return nil
}

func validProjectBundleEntryPath(entryPath, root, id, extension string) bool {
	if root == "levels" {
		return entryPath == root+"/"+id+extension
	}
	prefix := root + "/"
	if !strings.HasPrefix(entryPath, prefix) || strings.Contains(entryPath, `\`) || path.Clean(entryPath) != entryPath || strings.HasPrefix(entryPath, "/") {
		return false
	}
	if path.Base(entryPath) != id+extension {
		return false
	}
	folder := strings.TrimPrefix(path.Dir(entryPath), root)
	folder = strings.TrimPrefix(folder, "/")
	return validateProjectAssetBundleFolder(folder) == nil
}

func projectBundleFolderFromEntryPath(entryPath, root, id, extension string) (string, bool) {
	if !validProjectBundleEntryPath(entryPath, root, id, extension) {
		return "", false
	}
	folder := strings.TrimPrefix(path.Dir(entryPath), root)
	return strings.TrimPrefix(folder, "/"), true
}

func readProjectBundleSources(files map[string][]byte, entries []projectBundleEntry) (map[string]string, error) {
	result, issues := readProjectBundleSourcesDetailed(files, entries)
	if len(issues) != 0 {
		return nil, errors.New(issues[0].message)
	}
	return result, nil
}

type projectBundleSourceIssue struct {
	id      string
	message string
}

func readProjectBundleSourcesDetailed(files map[string][]byte, entries []projectBundleEntry) (map[string]string, []projectBundleSourceIssue) {
	result := make(map[string]string, len(entries))
	issues := make([]projectBundleSourceIssue, 0)
	paths := make(map[string]bool, len(entries))
	ids := make(map[string]bool, len(entries))
	var total int
	for _, entry := range entries {
		if !idPattern.MatchString(entry.ID) || ids[entry.ID] || paths[entry.Path] || !validProjectBundleEntryPath(entry.Path, "sources", entry.ID, ".obj") || entry.Bytes < 1 || entry.Bytes > maxProjectFileBytes || len(entry.SHA256) != sha256.Size*2 {
			issues = append(issues, projectBundleSourceIssue{id: entry.ID, message: fmt.Sprintf("휴대용 프로젝트의 %s OBJ 원본 인덱스를 확인하세요.", entry.Path)})
			continue
		}
		if _, err := hex.DecodeString(entry.SHA256); err != nil || strings.ToLower(entry.SHA256) != entry.SHA256 {
			issues = append(issues, projectBundleSourceIssue{id: entry.ID, message: fmt.Sprintf("휴대용 프로젝트의 %s OBJ 원본 해시를 확인하세요.", entry.Path)})
			continue
		}
		ids[entry.ID], paths[entry.Path] = true, true
		content, ok := files[entry.Path]
		if !ok {
			issues = append(issues, projectBundleSourceIssue{id: entry.ID, message: fmt.Sprintf("휴대용 프로젝트의 %s OBJ 원본 파일이 없습니다.", entry.Path)})
			continue
		}
		if int64(len(content)) != entry.Bytes {
			issues = append(issues, projectBundleSourceIssue{id: entry.ID, message: fmt.Sprintf("휴대용 프로젝트의 %s OBJ 원본 크기가 달라 손상되었습니다.", entry.Path)})
			continue
		}
		digest := sha256.Sum256(content)
		if hex.EncodeToString(digest[:]) != entry.SHA256 {
			issues = append(issues, projectBundleSourceIssue{id: entry.ID, message: fmt.Sprintf("휴대용 프로젝트의 %s OBJ 원본이 손상되었습니다.", entry.Path)})
			continue
		}
		if !utf8.Valid(content) || bytes.ContainsRune(content, '\x00') {
			issues = append(issues, projectBundleSourceIssue{id: entry.ID, message: fmt.Sprintf("휴대용 프로젝트의 %s OBJ 원본이 UTF-8 텍스트가 아닙니다.", entry.Path)})
			continue
		}
		total += len(content)
		if total > maxGameFileBytes {
			issues = append(issues, projectBundleSourceIssue{id: entry.ID, message: fmt.Sprintf("휴대용 프로젝트의 %s OBJ 원본으로 인해 전체 32 MiB 제한을 넘습니다.", entry.Path)})
			continue
		}
		result[entry.ID] = string(content)
	}
	return result, issues
}
