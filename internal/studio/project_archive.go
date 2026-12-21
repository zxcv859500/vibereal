package studioapp

import (
	"encoding/json"
	"errors"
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
	key := recentProjectPathKey(absolute)
	for _, active := range []string{activeFilePath, activeFolderPath} {
		if active == "" {
			continue
		}
		activeAbs, err := filepath.Abs(active)
		if err == nil && recentProjectPathKey(filepath.Clean(activeAbs)) == key {
			return "", errors.New("현재 프로젝트 위치에는 복제본이나 보관 파일을 덮어쓸 수 없습니다.")
		}
	}
	return absolute, nil
}
