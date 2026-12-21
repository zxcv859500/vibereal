package studioapp

import (
	"encoding/json"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	maxRecentProjects      = 10
	maxRecentProjectsBytes = 64 << 10
)

type recentProject struct {
	Path      string `json:"path"`
	Name      string `json:"name"`
	Directory bool   `json:"directory,omitempty"`
}

type recentProjectsFile struct {
	Projects []recentProject `json:"projects"`
}

func recentProjectsPath(dataDir string) string {
	return filepath.Join(dataDir, "recent-projects.json")
}

func loadRecentProjects(dataDir string) []recentProject {
	raw, err := readSizedFile(recentProjectsPath(dataDir), maxRecentProjectsBytes)
	if err != nil {
		return []recentProject{}
	}
	var stored recentProjectsFile
	if json.Unmarshal(raw, &stored) != nil {
		return []recentProject{}
	}
	projects := make([]recentProject, 0, min(len(stored.Projects), maxRecentProjects))
	seen := make(map[string]struct{}, maxRecentProjects)
	for _, project := range stored.Projects {
		if strings.TrimSpace(project.Path) == "" {
			continue
		}
		path := filepath.Clean(project.Path)
		if path == "." || !filepath.IsAbs(path) {
			continue
		}
		key := recentProjectPathKey(path)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		project.Path = path
		if strings.TrimSpace(project.Name) == "" {
			project.Name = filepath.Base(path)
		}
		projects = append(projects, project)
		if len(projects) == maxRecentProjects {
			break
		}
	}
	return projects
}

func rememberRecentProject(dataDir, path, name string, directory bool) ([]recentProject, error) {
	if strings.TrimSpace(path) == "" {
		return nil, nil
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	absolute = filepath.Clean(absolute)
	if strings.TrimSpace(name) == "" {
		name = filepath.Base(absolute)
	}
	next := []recentProject{{Path: absolute, Name: strings.TrimSpace(name), Directory: directory}}
	for _, prior := range loadRecentProjects(dataDir) {
		if recentProjectPathKey(prior.Path) == recentProjectPathKey(absolute) {
			continue
		}
		next = append(next, prior)
		if len(next) == maxRecentProjects {
			break
		}
	}
	if err := writeJSONFile(recentProjectsPath(dataDir), recentProjectsFile{Projects: next}); err != nil {
		return nil, err
	}
	return next, nil
}

func recentProjectPathKey(path string) string {
	path = filepath.Clean(path)
	if runtime.GOOS == "windows" {
		return strings.ToLower(path)
	}
	return path
}
