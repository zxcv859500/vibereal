package studioapp

import (
	"encoding/json"
	"testing"

	"golang.org/x/text/unicode/norm"
)

func triangleAsset() Mesh {
	return Mesh{Name: "삼각형.obj", Vertices: []float64{0, 0, 0, 1, 0, 0, 0, 1, 0}, Indices: []int{0, 1, 2}}
}

func TestAssetSceneVersion(t *testing.T) {
	s := sample()
	assertEnvelope := func(scene Scene, expected int) {
		t.Helper()
		data, err := json.Marshal(scene)
		if err != nil {
			t.Fatal(err)
		}
		var saved Scene
		if err := json.Unmarshal(data, &saved); err != nil {
			t.Fatal(err)
		}
		if saved.Version != expected || saved.validate() != nil {
			t.Fatalf("scene was written with unsupported version %d (wanted %d)", saved.Version, expected)
		}
	}
	assertEnvelope(s, 1)
	s.Objects[0].Model = new(Mesh)
	*s.Objects[0].Model = triangleAsset()
	assertEnvelope(s, 1)
	s.addAsset(triangleAsset())
	assertEnvelope(s, 2)
	s.Assets, s.Version = nil, 2
	assertEnvelope(s, 2)
	s.Version = 3
	if s.validate() == nil {
		t.Fatal("future project was accepted")
	}
}

func TestPortableKoreanAssetNames(t *testing.T) {
	s := sample()
	mesh := triangleAsset()
	s.addAsset(mesh)
	mesh.Name = norm.NFD.String(mesh.Name)
	s.addAsset(mesh)
	if s.Assets[0].Name != "삼각형" || s.Assets[1].Name != "삼각형 2" {
		t.Fatal("canonically equivalent filenames did not share a display name base")
	}
	_, err := s.editAsset(desktopInput{Type: "assetRename", AssetID: s.Assets[1].ID, Name: norm.NFD.String("도서관")})
	if err != nil || s.Assets[1].Name != "도서관" {
		t.Fatal("renamed asset has a nonportable display name", err)
	}
}

func TestProjectAssetValidation(t *testing.T) {
	cases := map[string]func(*Scene){
		"missing link": func(s *Scene) { s.Objects[0].AssetID = "missing" },
		"ambiguous geometry": func(s *Scene) {
			s.Objects[0].Model = &s.Assets[0].Model
		},
		"bad index":    func(s *Scene) { s.Assets[0].Model.Indices[1] = 3 },
		"invalid name": func(s *Scene) { s.Assets[0].Name = " " },
		"invalid ID":   func(s *Scene) { s.Assets[0].ID = "bad /" },
		"duplicate ID": func(s *Scene) { s.Assets = append(s.Assets, s.Assets[0]) },
	}
	for name, invalid := range cases {
		t.Run(name, func(t *testing.T) {
			s := sample()
			s.addAsset(triangleAsset())
			s.Objects[0].AssetID = s.Assets[0].ID
			if err := s.validate(); err != nil {
				t.Fatal("valid reference rejected", err)
			}
			invalid(&s)
			if err := s.validate(); err == nil {
				t.Fatal("invalid asset project accepted")
			}
		})
	}
}

func TestLibraryGeometryBudget(t *testing.T) {
	s := sample()
	mesh := triangleAsset()
	mesh.Indices = make([]int, 21_000)
	for i := range mesh.Indices {
		mesh.Indices[i] = i % 3
	}
	s.addAsset(mesh)
	place := desktopInput{Type: "assetPlace", AssetID: s.Assets[0].ID}
	for i := 0; i < 2; i++ {
		if _, err := s.editAsset(place); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.validate(); err != nil {
		t.Fatal("placed asset counted once too often", err)
	}
	s.addAsset(mesh)
	if err := s.validate(); err == nil {
		t.Fatal("unplaced asset must contribute to project geometry size")
	}
	s.Assets = s.Assets[:1]
	if _, err := s.editAsset(place); err != nil {
		t.Fatal(err)
	}
	if err := s.validate(); err == nil {
		t.Fatal("placed copies must contribute to scene geometry size")
	}
}
