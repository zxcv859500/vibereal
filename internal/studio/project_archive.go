package studioapp

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"vibereal.studio/editor/internal/gameidentity"
)

const duplicateProjectNameSuffix = " 복사본"

func archiveProjectBundle(raw json.RawMessage) ([]byte, error) {
	return encodeProjectBundle(raw)
}

func duplicateProjectBundle(raw json.RawMessage) ([]byte, string, error) {
	project, err := parseProject(raw)
	if err != nil {
		return nil, "", err
	}
	project = project.editable()
	project.Name = duplicateProjectName(project.Name)
	if project.Identity != nil {
		id, err := gameidentity.New()
		if err != nil {
			return nil, "", err
		}
		project.Identity.GameID = id
	}
	portable, err := project.portable()
	if err != nil {
		return nil, "", err
	}
	bundle, err := encodeProjectBundle(portable)
	if err != nil {
		return nil, "", err
	}
	return bundle, project.Name, nil
}

func duplicateProjectName(name string) string {
	if strings.TrimSpace(name) == "" {
		name = "프로젝트"
	}
	base := []rune(name)
	suffix := []rune(duplicateProjectNameSuffix)
	if len(base)+len(suffix) > 80 {
		base = base[:80-len(suffix)]
	}
	return string(base) + duplicateProjectNameSuffix
}

func projectArchiveTarget(path, activeFilePath, activeFolderPath string) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", errors.New("프로젝트 파일 위치를 선택하세요.")
	}
	if !strings.EqualFold(filepath.Ext(path), ".vibereal") {
		return "", errors.New("복제본과 보관 파일은 .vibereal 확장자를 사용하세요.")
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	absolute = filepath.Clean(absolute)
	if activeFilePath != "" {
		activeFile, err := filepath.Abs(activeFilePath)
		if err == nil && projectPathsSame(absolute, filepath.Clean(activeFile)) {
			return "", errors.New("현재 프로젝트 파일을 복제본이나 보관 파일로 덮어쓸 수 없습니다.")
		}
	}
	if activeFolderPath != "" {
		activeFolder, err := filepath.Abs(activeFolderPath)
		if err == nil && projectPathWithin(activeFolder, absolute) {
			return "", errors.New("현재 프로젝트 폴더 안에는 복제본이나 보관 파일을 만들 수 없습니다.")
		}
	}
	return absolute, nil
}

func projectPathsSame(left, right string) bool {
	if recentProjectPathKey(filepath.Clean(left)) == recentProjectPathKey(filepath.Clean(right)) {
		return true
	}
	leftInfo, leftErr := os.Stat(left)
	rightInfo, rightErr := os.Stat(right)
	return leftErr == nil && rightErr == nil && os.SameFile(leftInfo, rightInfo)
}

func projectPathWithin(directory, path string) bool {
	if projectPathHasPrefix(directory, path) {
		return true
	}
	resolvedDirectory, err := resolveProjectPath(directory)
	if err != nil {
		return true
	}
	resolvedPath, err := resolveProjectPath(path)
	if err != nil {
		return true
	}
	if projectPathHasPrefix(resolvedDirectory, resolvedPath) {
		return true
	}

	activeInfo, err := os.Stat(resolvedDirectory)
	if err != nil {
		return false
	}
	for current := filepath.Dir(resolvedPath); ; current = filepath.Dir(current) {
		if info, err := os.Stat(current); err == nil && os.SameFile(activeInfo, info) {
			return true
		}
		parent := filepath.Dir(current)
		if parent == current {
			return false
		}
	}
}

func projectPathHasPrefix(directory, path string) bool {
	directory = recentProjectPathKey(filepath.Clean(directory))
	path = recentProjectPathKey(filepath.Clean(path))
	if path == directory {
		return true
	}
	if !strings.HasSuffix(directory, string(filepath.Separator)) {
		directory += string(filepath.Separator)
	}
	return strings.HasPrefix(path, directory)
}

func resolveProjectPath(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	cursor := filepath.Clean(absolute)
	var missing []string
	for {
		resolved, err := filepath.EvalSymlinks(cursor)
		if err == nil {
			for index := len(missing) - 1; index >= 0; index-- {
				resolved = filepath.Join(resolved, missing[index])
			}
			return filepath.Clean(resolved), nil
		}
		if !os.IsNotExist(err) {
			return "", err
		}
		parent := filepath.Dir(cursor)
		if parent == cursor {
			return "", err
		}
		missing = append(missing, filepath.Base(cursor))
		cursor = parent
	}
}
