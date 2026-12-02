package studioapp

import (
	"encoding/json"
	"html"
	"io/fs"
	"strings"
)

func (a *studio) exportGame(p GameProject) (string, error) {
	if p.Version >= 3 {
		return a.gameProjectHTML(p)
	}
	scene, err := p.view(p.ActiveLevelID)
	if err != nil {
		return "", err
	}
	return a.gameHTML(scene)
}

func (a *studio) gameHTML(s Scene) (string, error) {
	return a.playerHTML(s.Name, s.forPlayback())
}

func (a *studio) gameProjectHTML(p GameProject) (string, error) {
	if err := p.validate(); err != nil {
		return "", err
	}
	compiled, _, err := p.resolvePrefabProject()
	if err != nil {
		return "", err
	}
	p = compiled
	used := make(map[string]bool)
	for _, level := range p.Levels {
		usedInLevel(used, level.Scene)
	}
	p.Assets = referencedAssets(p.Assets, used)
	return a.playerHTML(p.Name, p)
}

func (a *studio) playerHTML(name string, payload any) (string, error) {
	tmpl, err := fs.ReadFile(a.files, "player.tmpl")
	if err != nil {
		return "", err
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	tokens := []string{"@@NAME@@", html.EscapeString(name), "@@DATA@@", string(data)}
	for _, pair := range [][2]string{
		{"@@TRANSFORMS@@", "scene/transforms.js"},
		{"@@COMPONENTS@@", "scene/components.js"}, {"@@BEHAVIOR@@", "runtime/behavior.js"},
		{"@@THREE@@", "vendor/three.min.js"}, {"@@ENGINE@@", "engine.js"}, {"@@CANNON@@", "vendor/cannon.min.js"}, {"@@PHYSICS@@", "physics.js"},
		{"@@SIMULATION@@", "runtime/simulation.js"}, {"@@RUNTIME_CLIENT@@", "runtime/client.js"}, {"@@RUNTIME_WORKER@@", "runtime/worker.js"},
		{"@@SCENE_FORMAT@@", "scene/format.js"}, {"@@LEVELS@@", "runtime/levels.js"}, {"@@RENDER_ART@@", "render/art.js"},
	} {
		content, err := fs.ReadFile(a.files, pair[1])
		if err != nil {
			return "", err
		}
		tokens = append(tokens, pair[0], string(content))
	}
	var notices []string
	for _, n := range []string{"vendor/three-LICENSE.txt", "vendor/cannon-LICENSE.txt"} {
		content, err := fs.ReadFile(a.files, n)
		if err != nil {
			return "", err
		}
		notices = append(notices, string(content))
	}
	tokens = append(tokens, "@@LICENSE@@", html.EscapeString(strings.Join(notices, "\n\n")))
	return strings.NewReplacer(tokens...).Replace(string(tmpl)), nil
}
