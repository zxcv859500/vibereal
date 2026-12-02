package studioapp

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/text/unicode/norm"
)

type Asset struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Model Mesh   `json:"model"`
}

func (a *Asset) UnmarshalJSON(data []byte) error {
	type wire Asset
	return decodeRequired(data, (*wire)(a), "id", "name", "model")
}

func (d *desktop) importOBJ(ctx context.Context, raw json.RawMessage, op desktopInput) (json.RawMessage, string, error) {
	var scene Scene
	if err := json.Unmarshal(raw, &scene); err != nil {
		return nil, "", err
	}
	var replacing *Asset
	if op.Type == "assetReimport" {
		i := scene.assetPosition(op.AssetID)
		if i < 0 {
			return nil, "", errors.New("다시 가져올 프로젝트 에셋을 선택하세요.")
		}
		replacing = &scene.Assets[i]
	}
	text, err := readAsset(op.Path)
	if err != nil {
		return nil, "", err
	}
	name := []rune(norm.NFC.String(filepath.Base(op.Path)))
	if len(name) > 80 {
		ext := filepath.Ext(op.Path)
		name = name[:80]
		if strings.EqualFold(ext, ".obj") {
			copy(name[76:], []rune(ext))
		}
	}
	var mesh Mesh
	if err := d.app.job(ctx, fields{"kind": "obj", "text": string(text), "name": string(name)}, &mesh); err != nil {
		return nil, "", err
	}
	msg := "프로젝트에 에셋을 가져왔습니다."
	switch op.Type {
	case "assetImport":
		scene.addAsset(mesh)
	case "assetReimport":
		replacing.Model = mesh
		msg = "에셋과 이 에셋을 사용하는 레벨 액터를 갱신했습니다."
	case "obj":
		var target *Object
		for i := range scene.Objects {
			if scene.Objects[i].ID == op.Selection {
				target = &scene.Objects[i]
				break
			}
		}
		if target == nil {
			return nil, "", errors.New("모델을 적용할 오브젝트를 선택하세요.")
		}
		target.Model, target.AssetID = &mesh, ""
		// Replacing the selected actor's appearance explicitly enables the
		// imported mesh. Library reimports leave per-entity render choices alone.
		if target.Type == "entity" {
			components := *target.Components
			components.Render = &RenderComponent{Shape: "model"}
			target.Components = &components
		}
		msg = "모델 외형을 교체했습니다."
	}
	next, err := json.Marshal(scene)
	return next, msg, err
}

func (s *Scene) assetPosition(id string) int {
	return slices.IndexFunc(s.Assets, func(a Asset) bool { return a.ID == id })
}

type assetCatalog struct {
	byID              map[string]*Asset
	vertices, indices int
}

func indexAssets(library []Asset) (assetCatalog, error) {
	catalog := assetCatalog{byID: make(map[string]*Asset, len(library))}
	for i := range library {
		a := &library[i]
		if !idPattern.MatchString(a.ID) || catalog.byID[a.ID] != nil || !validName(a.Name) {
			return assetCatalog{}, errors.New("에셋의 이름 또는 ID를 확인하세요. 에셋 ID는 고유해야 합니다.")
		}
		if err := a.Model.validate(); err != nil {
			return assetCatalog{}, fmt.Errorf("에셋 %s: %w", a.Name, err)
		}
		catalog.byID[a.ID] = a
		catalog.vertices += len(a.Model.Vertices)
		catalog.indices += len(a.Model.Indices)
	}
	return catalog, nil
}

func (s *Scene) addAsset(mesh Mesh) {
	name := norm.NFC.String(strings.TrimSpace(strings.TrimSuffix(mesh.Name, filepath.Ext(mesh.Name))))
	if name == "" {
		name = "모델"
	}
	used := make(map[string]bool, len(s.Assets))
	for _, asset := range s.Assets {
		used[strings.ToLower(norm.NFC.String(asset.Name))] = true
	}
	name = availableAssetName(name, used)
	s.Assets = append(s.Assets, Asset{ID: "asset_" + rand.Text(), Name: name, Model: mesh})
}

func availableAssetName(name string, used map[string]bool) string {
	base := []rune(name)
	for i := 2; used[strings.ToLower(name)]; i++ {
		suffix := " " + strconv.Itoa(i)
		name = string(base[:min(len(base), 80-len(suffix))]) + suffix
	}
	return name
}

func (s *Scene) editAsset(op desktopInput) (string, error) {
	i := s.assetPosition(op.AssetID)
	if i >= 0 {
		a := &s.Assets[i]
		switch op.Type {
		case "assetPlace":
			used := make(map[string]bool, len(s.Objects))
			for _, obj := range s.Objects {
				used[strings.ToLower(norm.NFC.String(obj.Name))] = true
			}
			o := s.addObject("rock", availableAssetName(norm.NFC.String(a.Name), used))
			o.AssetID = a.ID
			return "레벨에 에셋을 배치했습니다.", nil
		case "assetRename":
			name := norm.NFC.String(strings.TrimSpace(op.Name))
			if !validName(name) {
				return "", errors.New("에셋 이름은 1~80자로 입력하세요.")
			}
			a.Name = name
			return "에셋 이름을 변경했습니다.", nil
		case "assetDelete":
			// Take a value copy before removing the array element. Removing a
			// middle entry may reuse the slot occupied by the original asset.
			model := a.Model
			for j := range s.Objects {
				o := &s.Objects[j]
				if o.AssetID == a.ID {
					o.AssetID, o.Model = "", &model
				}
			}
			s.Assets = append(s.Assets[:i], s.Assets[i+1:]...)
			return "라이브러리에서 에셋을 삭제했습니다. 배치한 모델은 유지됩니다.", nil
		}
	}
	return "", errors.New("관리할 프로젝트 에셋을 선택하세요.")
}

func usedInLevel(used map[string]bool, s Scene) {
	for _, o := range s.Objects {
		if o.AssetID != "" {
			used[o.AssetID] = true
		}
	}
}

func referencedAssets(library []Asset, used map[string]bool) []Asset {
	var result []Asset
	for _, asset := range library {
		if used[asset.ID] {
			result = append(result, asset)
		}
	}
	return result
}

// The editor needs the entire library, while rendering and simulation only
// need meshes placed in this level. This also bounds the child IPC packet as
// authors add unused assets or place them exclusively in another level.
func (s Scene) forPlayback() Scene {
	used := make(map[string]bool)
	usedInLevel(used, s)
	s.Assets = referencedAssets(s.Assets, used)
	return s
}
