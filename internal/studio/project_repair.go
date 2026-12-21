package studioapp

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

type projectOBJRebuilder func(source, name string) (Mesh, error)

func (d *desktop) rebuildProjectOBJ(source, name string) (Mesh, error) {
	var mesh Mesh
	if err := d.app.job(d.ctx, fields{"kind": "obj", "text": source, "name": name}, &mesh); err != nil {
		return Mesh{}, err
	}
	return mesh, nil
}

func projectOpenedMessage(label string, repaired []string) string {
	if len(repaired) == 0 {
		return label + "를 열었습니다."
	}
	return fmt.Sprintf("%s를 열고 OBJ 원본에서 손상된 에셋 %d개를 복구했습니다. 복구를 보존하려면 프로젝트를 다시 저장하세요.", label, len(repaired))
}

func decodeProjectBundleFilesWithRepair(files map[string][]byte, rebuild projectOBJRebuilder) (json.RawMessage, []string, error) {
	repairedFiles, repairedPaths, err := repairProjectBundleAssets(files, rebuild)
	if err != nil {
		return nil, nil, err
	}
	raw, err := decodeProjectBundleFiles(repairedFiles)
	if err != nil {
		return nil, nil, err
	}
	return raw, repairedPaths, nil
}

func decodeProjectBundleWithRepair(data []byte, rebuild projectOBJRebuilder) (json.RawMessage, []string, error) {
	if !isProjectBundle(data) {
		raw, err := decodeProjectBundle(data)
		return raw, nil, err
	}
	files, err := readProjectBundleArchive(data)
	if err != nil {
		return nil, nil, err
	}
	return decodeProjectBundleFilesWithRepair(files, rebuild)
}

// repairProjectBundleAssets repairs only imported mesh records whose matching
// original OBJ is still present and passes the bundle's size/hash checks. The
// input map is copied so a failed open never changes the caller's files.
func repairProjectBundleAssets(files map[string][]byte, rebuild projectOBJRebuilder) (map[string][]byte, []string, error) {
	if len(files) == 0 || len(files) > projectBundleMaxFiles {
		return nil, nil, errors.New("휴대용 프로젝트 파일 목록을 확인하세요.")
	}
	copyFiles := make(map[string][]byte, len(files))
	var total int64
	for name, data := range files {
		if len(data) > maxGameFileBytes || total+int64(len(data)) > projectBundleMaxBytes {
			return nil, nil, errors.New("휴대용 프로젝트의 파일 크기가 한도를 넘습니다.")
		}
		total += int64(len(data))
		copyFiles[name] = append([]byte(nil), data...)
	}
	manifestData, ok := copyFiles["manifest.json"]
	if !ok {
		return nil, nil, errors.New("휴대용 프로젝트 manifest.json이 없습니다.")
	}
	manifest, err := parseProjectBundleManifest(manifestData)
	if err != nil {
		return nil, nil, err
	}
	if err := validateProjectBundleEntries(manifest.Assets, "assets"); err != nil {
		return nil, nil, err
	}
	assetFolders := make(map[string]string, len(manifest.Assets))
	for _, entry := range manifest.Assets {
		folder, ok := projectBundleFolderFromEntryPath(entry.Path, "assets", entry.ID, ".json")
		if !ok {
			return nil, nil, errors.New("휴대용 프로젝트의 에셋 저장 경로를 확인하세요.")
		}
		assetFolders[entry.ID] = folder
	}
	if _, err := readProjectBundleEntries(copyFiles, manifest.Levels, "levels"); err != nil {
		return nil, nil, err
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
	for name := range copyFiles {
		if !expected[name] {
			return nil, nil, fmt.Errorf("휴대용 프로젝트에 설명되지 않은 파일 %q가 있습니다.", name)
		}
	}
	damagedAssets := make(map[string]projectBundleEntry)
	for _, entry := range manifest.Assets {
		content, present := copyFiles[entry.Path]
		var asset Asset
		readable := present && int64(len(content)) == entry.Bytes
		if readable {
			digest := sha256.Sum256(content)
			readable = hex.EncodeToString(digest[:]) == entry.SHA256 && json.Unmarshal(content, &asset) == nil
		}
		if !readable || !validProjectBundleAsset(asset, entry, manifest.AssetMetadataVersion) {
			damagedAssets[entry.ID] = entry
		}
	}
	sources, sourceIssues := readProjectBundleSourcesDetailed(copyFiles, manifest.Sources)
	for _, entry := range manifest.Sources {
		folder, exists := assetFolders[entry.ID]
		if !exists || projectAssetSourceBundlePath(entry.ID, folder) != entry.Path {
			return nil, nil, fmt.Errorf("휴대용 프로젝트의 %s 원본 경로가 에셋 저장 폴더와 일치하지 않습니다.", entry.Path)
		}
	}
	issuesByID := make(map[string]string, len(sourceIssues))
	for _, issue := range sourceIssues {
		issuesByID[issue.id] = issue.message
	}
	var sourceDiagnostics []string
	for _, entry := range manifest.Assets {
		if _, damaged := damagedAssets[entry.ID]; !damaged {
			continue
		}
		sourcePath := projectAssetSourceBundlePath(entry.ID, assetFolders[entry.ID])
		if issue, listed := issuesByID[entry.ID]; listed {
			sourceDiagnostics = append(sourceDiagnostics, fmt.Sprintf("%s가 손상되었고 OBJ 원본도 사용할 수 없습니다: %s", entry.Path, issue))
			continue
		}
		if _, declared := sources[entry.ID]; declared {
			continue
		}
		sourceDiagnostics = append(sourceDiagnostics, fmt.Sprintf("%s가 없거나 손상되었고 %s 원본이 목록에 없어 복구할 수 없습니다.", entry.Path, sourcePath))
	}
	for _, issue := range sourceIssues {
		if _, related := damagedAssets[issue.id]; !related {
			sourceDiagnostics = append(sourceDiagnostics, issue.message)
		}
	}
	if len(sourceDiagnostics) != 0 {
		return nil, nil, projectResourceRepairError(sourceDiagnostics)
	}

	updated := append([]projectBundleEntry(nil), manifest.Assets...)
	repaired := make([]string, 0)
	diagnostics := make([]string, 0)
	for i, entry := range manifest.Assets {
		content, present := copyFiles[entry.Path]
		var asset Asset
		assetReadable := present && int64(len(content)) == entry.Bytes
		if assetReadable {
			digest := sha256.Sum256(content)
			assetReadable = hex.EncodeToString(digest[:]) == entry.SHA256 && json.Unmarshal(content, &asset) == nil
		}
		assetReadable = assetReadable && validProjectBundleAsset(asset, entry, manifest.AssetMetadataVersion)
		if assetReadable {
			continue
		}

		source, hasSource := sources[entry.ID]
		if !hasSource {
			diagnostics = append(diagnostics, fmt.Sprintf("%s가 없거나 손상되었고 sources/%s.obj 원본이 없어 복구할 수 없습니다.", entry.Path, entry.ID))
			continue
		}
		if rebuild == nil {
			diagnostics = append(diagnostics, fmt.Sprintf("%s가 없거나 손상되었습니다. OBJ 원본은 있지만 복구 작업을 실행할 수 없습니다.", entry.Path))
			continue
		}

		name := entry.SourceName
		if name == "" && asset.assetKind() == "mesh" && validName(asset.Model.Name) {
			name = asset.Model.Name
		}
		if name == "" {
			name = entry.Name
		}
		if name == "" {
			name = entry.ID + ".obj"
		}
		mesh, rebuildErr := rebuild(source, name)
		if rebuildErr != nil {
			diagnostics = append(diagnostics, fmt.Sprintf("%s를 sources/%s.obj 원본에서 다시 만들지 못했습니다: %s", entry.Path, entry.ID, rebuildErr))
			continue
		}
		if err := mesh.validate(); err != nil {
			diagnostics = append(diagnostics, fmt.Sprintf("%s를 sources/%s.obj 원본에서 다시 만들었지만 메시가 유효하지 않습니다.", entry.Path, entry.ID))
			continue
		}
		assetName := entry.Name
		if assetName == "" && validName(asset.Name) {
			assetName = asset.Name
		}
		if assetName == "" {
			assetName = strings.TrimSuffix(name, filepath.Ext(name))
		}
		if assetName == "" {
			assetName = "복구한 에셋"
		}
		recovered := Asset{ID: entry.ID, Name: assetName, Model: mesh, BundleFolder: assetFolders[entry.ID], Tags: slices.Clone(entry.Tags), License: entry.License, SourceURL: entry.SourceURL, Creator: entry.Creator, CreationTool: entry.CreationTool}
		if _, err := indexAssets([]Asset{recovered}); err != nil {
			diagnostics = append(diagnostics, fmt.Sprintf("%s 복구 결과가 프로젝트 에셋 규칙을 만족하지 않습니다.", entry.Path))
			continue
		}
		encoded, err := json.Marshal(recovered)
		if err != nil {
			diagnostics = append(diagnostics, fmt.Sprintf("%s 복구 결과를 저장할 수 없습니다.", entry.Path))
			continue
		}
		copyFiles[entry.Path] = encoded
		updated[i].Bytes = int64(len(encoded))
		digest := sha256.Sum256(encoded)
		updated[i].SHA256 = hex.EncodeToString(digest[:])
		updated[i].Name = recovered.Name
		updated[i].SourceName = recovered.Model.Name
		repaired = append(repaired, entry.Path)
	}
	if len(diagnostics) != 0 {
		return nil, nil, projectResourceRepairError(diagnostics)
	}
	if len(repaired) == 0 {
		return copyFiles, nil, nil
	}
	manifest.Assets = updated
	manifestData, err = json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, nil, err
	}
	copyFiles["manifest.json"] = manifestData
	return copyFiles, repaired, nil
}

func validProjectBundleAsset(asset Asset, entry projectBundleEntry, metadataVersion int) bool {
	if asset.ID != entry.ID || projectAssetBundlePath(asset) != entry.Path || asset.validateStructure() != nil || !projectBundleAssetTagsMatch(asset, entry) || metadataVersion > 0 && !projectBundleAssetProvenanceMatches(asset, entry) {
		return false
	}
	if entry.Name != "" && asset.Name != entry.Name {
		return false
	}
	if entry.SourceName != "" && (asset.assetKind() != "mesh" || asset.Model.Name != entry.SourceName) {
		return false
	}
	// Project validation decodes the complete image library with aggregate
	// limits after all bundle records have been assembled.
	return true
}

func projectResourceRepairError(items []string) error {
	const shown = 8
	if len(items) > shown {
		items = append(append([]string(nil), items[:shown]...), fmt.Sprintf("추가 %d개 항목", len(items)-shown))
	}
	return fmt.Errorf("프로젝트 리소스를 열 수 없습니다. 다음 파일을 확인하세요:\n- %s", strings.Join(items, "\n- "))
}
